// File: "uihost.go"

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"
	"unicode"
	"unicode/utf8"
)

type uiDialogResult struct {
	value string
	ok    bool
	err   error
}

type uiDialog struct {
	kind    string
	title   string
	message string
	options []string
	def     string
	idx     int
	input   []rune
	resp    chan uiDialogResult
}

type uiDialogView struct {
	kind    string
	title   string
	message string
	options []string
	idx     int
	input   string
}

type uiNotification struct {
	text string
	log  bool
}

// editorTextRequest is one verified text queued for the input owner.
type editorTextRequest struct {
	id    uint64
	text  string
	valid func(submit bool) bool
}

const maxEditorTextStatuses = 16

type uiSnapshot struct {
	notifications      []uiNotification
	status             string
	widgetAbove        string
	widgetBelow        string
	header             string
	footer             string
	workingMessage     string
	workingIndicator   string
	hiddenThinkingText string
	dialog             *uiDialogView
	overlays           []OverlaySpec
}

// emitExtension delivers a lifecycle event to extension hooks when the
// frontend wired tui.Options.ExtensionEvent. Payloads never include secrets.
func (s *session) emitExtension(name string, payload map[string]any) {
	if s == nil || s.opts.ExtensionEvent == nil {
		return
	}
	s.opts.ExtensionEvent(name, payload)
}

// Renderer is one registered extension renderer callback (message, entry or
// tool). The TUI renderer consumes these registrations in the visual layer.
type Renderer struct {
	Kind        string
	Name        string
	Description string
	Render      func(ctx context.Context, input any) (string, error)
}

// UIHost is the thread-safe bridge used by extensions to call the TUI UI API
// (notify/status/widgets/header/footer/working indicators and dialogs).
type UIHost struct {
	mu            sync.Mutex
	renderers     []Renderer
	overlays      *OverlayRegistry
	interactive   bool
	notifications []uiNotification
	status        string
	statusAt      time.Time
	statusTTL     time.Duration
	widgetAbove   string
	widgetBelow   string
	widgetDirty   bool
	header        string
	footer        string
	workingMsg    string
	workingInd    string
	hiddenThink   string
	dialog        *uiDialog
	nextText      uint64
	pendingText   *editorTextRequest
	textStatus    map[uint64]string
}

// NewUIHost returns an empty UI host.
func NewUIHost() *UIHost {
	return &UIHost{overlays: NewOverlayRegistry(), statusTTL: defaultExtensionStatusTimeout}
}

// SetInteractive enables blocking dialogs (raw TUI mode).
func (h *UIHost) SetInteractive(v bool) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.interactive = v
	h.mu.Unlock()
}

// Notify queues a notification line for the transcript.
func (h *UIHost) Notify(text string) {
	h.notify(text, false)
}

// NotifyLog queues a formatted core log record for the transcript.
func (h *UIHost) NotifyLog(text string) {
	h.notify(text, true)
}

func (h *UIHost) notify(text string, log bool) {
	if h == nil || strings.TrimSpace(text) == "" {
		return
	}
	h.mu.Lock()
	if len(h.notifications) < maxNotifications {
		h.notifications = append(h.notifications, uiNotification{text: text, log: log})
	}
	h.mu.Unlock()
}

func (h *UIHost) SetStatus(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if strings.TrimSpace(text) == "" {
		h.status = ""
		h.statusAt = time.Time{}
	} else {
		h.status = text
		h.statusAt = time.Now()
	}
	h.mu.Unlock()
}

// setStatusTimeout sets the auto-hide delay for extension status lines. A
// zero timeout disables auto-hide; negative values are clamped to zero.
func (h *UIHost) setStatusTimeout(timeout time.Duration) {
	if h == nil {
		return
	}
	if timeout < 0 {
		timeout = 0
	}
	h.mu.Lock()
	h.statusTTL = timeout
	h.mu.Unlock()
}

// statusExpired reports whether the current extension status has outlived
// its auto-hide delay and should be cleared by the next render.
func (h *UIHost) statusExpired(now time.Time) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.status != "" && h.statusTTL > 0 && !h.statusAt.IsZero() && now.Sub(h.statusAt) >= h.statusTTL
}

func (h *UIHost) SetWidget(position, text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	slot := &h.widgetBelow
	switch strings.ToLower(strings.TrimSpace(position)) {
	case "above", "aboveeditor", "above-editor":
		slot = &h.widgetAbove
	}
	if *slot != text {
		*slot = text
		h.widgetDirty = true
	}
	h.mu.Unlock()
}

func (h *UIHost) SetHeader(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.header = text
	h.mu.Unlock()
}

func (h *UIHost) SetFooter(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.footer = text
	h.mu.Unlock()
}

func (h *UIHost) SetWorkingMessage(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.workingMsg = text
	h.mu.Unlock()
}

func (h *UIHost) SetWorkingIndicator(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.workingInd = text
	h.mu.Unlock()
}

func (h *UIHost) SetHiddenThinkingLabel(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.hiddenThink = text
	h.mu.Unlock()
}

// RequestEditorText queues one verified text for the TUI input owner. The
// input owner submits it when the editor is empty and inserts it at the
// cursor when a draft already exists. It returns 0 when a request is already
// pending or the text is unusable.
func (h *UIHost) RequestEditorText(text string, valid func(submit bool) bool) uint64 {
	if h == nil || valid == nil || len(text) == 0 || len(text) > 64<<10 || strings.TrimSpace(text) == "" || !utf8.ValidString(text) {
		return 0
	}
	for _, r := range text {
		if r != '\n' && unicode.IsControl(r) {
			return 0
		}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pendingText != nil {
		return 0
	}
	h.nextText++
	id := h.nextText
	h.pendingText = &editorTextRequest{id: id, text: text, valid: valid}
	h.recordTextStatus(id, "pending")
	return id
}

// EditorTextStatus reports the terminal or current state of one request.
func (h *UIHost) EditorTextStatus(id uint64) string {
	if h == nil || id == 0 {
		return "unknown"
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if status, ok := h.textStatus[id]; ok {
		return status
	}
	return "unknown"
}

// CancelEditorText withdraws one pending request before the input owner
// consumes it.
func (h *UIHost) CancelEditorText(id uint64) bool {
	if h == nil || id == 0 {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pendingText == nil || h.pendingText.id != id {
		return false
	}
	h.pendingText = nil
	h.recordTextStatus(id, "cancelled")
	return true
}

// editorTextPending reports whether the input owner has a queued delivery.
func (h *UIHost) editorTextPending() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.pendingText != nil
}

// editorTextRequestSnapshot copies the current request without holding locks.
func (h *UIHost) editorTextRequestSnapshot() (editorTextRequest, bool) {
	if h == nil {
		return editorTextRequest{}, false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pendingText == nil {
		return editorTextRequest{}, false
	}
	return *h.pendingText, true
}

// finishEditorText records the terminal result and clears a matching request.
func (h *UIHost) finishEditorText(id uint64, status string) {
	if h == nil || id == 0 {
		return
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pendingText != nil && h.pendingText.id == id {
		h.pendingText = nil
	}
	h.recordTextStatus(id, status)
}

// cancelPendingEditorText withdraws any queued delivery on user input.
func (h *UIHost) cancelPendingEditorText() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	if h.pendingText == nil {
		return false
	}
	h.recordTextStatus(h.pendingText.id, "cancelled")
	h.pendingText = nil
	return true
}

// recordTextStatus keeps a bounded history of request terminal states.
func (h *UIHost) recordTextStatus(id uint64, status string) {
	if h.textStatus == nil {
		h.textStatus = make(map[uint64]string)
	}
	if len(h.textStatus) >= maxEditorTextStatuses {
		for key := range h.textStatus {
			delete(h.textStatus, key)
			break
		}
	}
	h.textStatus[id] = status
}

// RegisterRenderer stores an extension renderer callback. Unknown kinds,
// empty names and duplicate kind/name pairs fail closed with an error.
func (h *UIHost) RegisterRenderer(kind, name, description string, fn func(ctx context.Context, input any) (string, error)) error {
	if h == nil {
		return errors.New("renderer host unavailable")
	}
	switch strings.ToLower(strings.TrimSpace(kind)) {
	case "message", "entry", "tool":
		kind = strings.ToLower(strings.TrimSpace(kind))
	default:
		return fmt.Errorf("unknown renderer kind %q (want message|entry|tool)", kind)
	}
	name = strings.TrimPrefix(strings.TrimSpace(name), "/")
	if name == "" {
		return errors.New("renderer name is required")
	}
	if fn == nil {
		return errors.New("renderer callback is required")
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.renderers {
		if r.Kind == kind && r.Name == name {
			return fmt.Errorf("duplicate %s renderer %q", kind, name)
		}
	}
	h.renderers = append(h.renderers, Renderer{
		Kind: kind, Name: name, Description: strings.TrimSpace(description), Render: fn,
	})
	return nil
}

// RegisterMessageRenderer stores a message renderer callback.
func (h *UIHost) RegisterMessageRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error {
	return h.RegisterRenderer("message", name, description, fn)
}

// RegisterEntryRenderer stores an entry renderer callback.
func (h *UIHost) RegisterEntryRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error {
	return h.RegisterRenderer("entry", name, description, fn)
}

// RegisterToolRenderer stores a tool renderer callback.
func (h *UIHost) RegisterToolRenderer(name, description string, fn func(ctx context.Context, input any) (string, error)) error {
	return h.RegisterRenderer("tool", name, description, fn)
}

// Renderers returns a copy of the registered extension renderers.
func (h *UIHost) Renderers() []Renderer {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]Renderer(nil), h.renderers...)
}

// LookupRenderer returns the renderer registered for kind and name.
func (h *UIHost) LookupRenderer(kind, name string) (Renderer, bool) {
	if h == nil {
		return Renderer{}, false
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	name = strings.TrimPrefix(strings.TrimSpace(name), "/")
	h.mu.Lock()
	defer h.mu.Unlock()
	for _, r := range h.renderers {
		if r.Kind == kind && r.Name == name {
			return r, true
		}
	}
	return Renderer{}, false
}

func (h *UIHost) widgetPending() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.widgetDirty
}

func (h *UIHost) snapshot() uiSnapshot {
	if h == nil {
		return uiSnapshot{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.widgetDirty = false
	if h.status != "" && h.statusTTL > 0 && !h.statusAt.IsZero() && time.Since(h.statusAt) >= h.statusTTL {
		h.status = ""
		h.statusAt = time.Time{}
	}
	snap := uiSnapshot{
		status:             h.status,
		widgetAbove:        h.widgetAbove,
		widgetBelow:        h.widgetBelow,
		header:             h.header,
		footer:             h.footer,
		workingMessage:     h.workingMsg,
		workingIndicator:   h.workingInd,
		hiddenThinkingText: h.hiddenThink,
	}
	if h.overlays != nil {
		snap.overlays = h.overlays.Active()
	}
	if len(h.notifications) > 0 {
		snap.notifications = h.notifications
		h.notifications = nil
	}
	if h.dialog != nil {
		snap.dialog = &uiDialogView{
			kind: h.dialog.kind, title: h.dialog.title, message: h.dialog.message,
			options: append([]string(nil), h.dialog.options...), idx: h.dialog.idx, input: string(h.dialog.input),
		}
	}
	return snap
}

func (h *UIHost) hasDialog() bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.dialog != nil
}

func (h *UIHost) runDialog(ctx context.Context, d uiDialog) (uiDialogResult, error) {
	if h == nil {
		return uiDialogResult{}, errors.New("ui unavailable")
	}
	h.mu.Lock()
	if !h.interactive {
		h.mu.Unlock()
		return uiDialogResult{}, errors.New("interactive dialog requires raw TUI mode")
	}
	if h.dialog != nil {
		h.mu.Unlock()
		return uiDialogResult{}, errors.New("another dialog is already open")
	}
	d.resp = make(chan uiDialogResult, 1)
	h.dialog = &d
	h.mu.Unlock()
	select {
	case res := <-d.resp:
		if res.err != nil {
			return res, res.err
		}
		return res, nil
	case <-ctx.Done():
		h.mu.Lock()
		if h.dialog == &d {
			h.dialog = nil
		}
		h.mu.Unlock()
		return uiDialogResult{}, ctx.Err()
	}
}

// Select opens a blocking select dialog and returns the chosen option.
func (h *UIHost) Select(ctx context.Context, title string, options []string) (string, error) {
	res, err := h.runDialog(ctx, uiDialog{kind: "select", title: title, options: options})
	if err != nil {
		return "", err
	}
	if !res.ok {
		return "", errors.New("dialog cancelled")
	}
	return res.value, nil
}

// Confirm opens a blocking yes/no dialog.
func (h *UIHost) Confirm(ctx context.Context, title string) (bool, error) {
	res, err := h.runDialog(ctx, uiDialog{kind: "confirm", title: title})
	if err != nil {
		return false, err
	}
	return res.ok, nil
}

// Input opens a blocking text input dialog.
func (h *UIHost) Input(ctx context.Context, title, defaultValue string) (string, error) {
	res, err := h.runDialog(ctx, uiDialog{kind: "input", title: title, def: defaultValue})
	if err != nil {
		return "", err
	}
	if !res.ok {
		return "", errors.New("dialog cancelled")
	}
	return res.value, nil
}

// Editor opens a multiline text editor dialog (Enter submits, Shift+Enter or
// Ctrl+J inserts a newline, Esc cancels).
func (h *UIHost) Editor(ctx context.Context, title, defaultValue string) (string, error) {
	res, err := h.runDialog(ctx, uiDialog{kind: "editor", title: title, def: defaultValue, input: []rune(defaultValue)})
	if err != nil {
		return "", err
	}
	if !res.ok {
		return "", errors.New("dialog cancelled")
	}
	return res.value, nil
}

// SetCustomOverlay stores or replaces a custom extension overlay. The spec
// accepts anchor, width, height, margin, visible, blocked and content/lines.
func (h *UIHost) SetCustomOverlay(spec map[string]any) error {
	if h == nil {
		return errors.New("ui unavailable")
	}
	if h.overlays == nil {
		h.overlays = NewOverlayRegistry()
	}
	id := ""
	if v, ok := spec["id"]; ok && v != nil {
		id = fmt.Sprint(v)
	}
	if id == "" {
		return errors.New("overlay id is required")
	}
	ov := OverlaySpec{
		ID:      id,
		Anchor:  mapString(spec, "anchor"),
		Visible: mapBoolDefault(spec, "visible", true),
		Blocked: mapBoolDefault(spec, "blocked", false),
	}
	if w, ok := mapInt(spec, "width"); ok {
		ov.Width = w
	}
	if hgt, ok := mapInt(spec, "height"); ok {
		ov.Height = hgt
	}
	if margin, ok := mapInt(spec, "margin"); ok {
		ov.Margin = margin
	}
	switch v := spec["content"].(type) {
	case []string:
		ov.Content = append([]string(nil), v...)
	case []any:
		for _, item := range v {
			ov.Content = append(ov.Content, fmt.Sprint(item))
		}
	case string:
		ov.Content = strings.Split(v, "\n")
	}
	if len(ov.Content) == 0 {
		switch v := spec["lines"].(type) {
		case []string:
			ov.Content = append([]string(nil), v...)
		case []any:
			for _, item := range v {
				ov.Content = append(ov.Content, fmt.Sprint(item))
			}
		}
	}
	if text := mapString(spec, "text"); text != "" && len(ov.Content) == 0 {
		ov.Content = strings.Split(text, "\n")
	}
	h.overlays.Set(ov)
	return nil
}

// RemoveCustomOverlay deletes one custom overlay by ID.
func (h *UIHost) RemoveCustomOverlay(id string) {
	if h == nil || h.overlays == nil {
		return
	}
	h.overlays.Remove(id)
}

// Overlays returns active overlays for compositing.
func (h *UIHost) Overlays() []OverlaySpec {
	if h == nil || h.overlays == nil {
		return nil
	}
	return h.overlays.Active()
}

// OverlayBlocking reports whether a visible blocking overlay is active.
func (h *UIHost) OverlayBlocking() bool {
	if h == nil || h.overlays == nil {
		return false
	}
	return h.overlays.Blocking()
}

func mapString(m map[string]any, key string) string {
	if v, ok := m[key]; ok && v != nil {
		return strings.TrimSpace(fmt.Sprint(v))
	}
	return ""
}

func mapInt(m map[string]any, key string) (int, bool) {
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch x := v.(type) {
	case int:
		return x, true
	case int64:
		return int(x), true
	case float64:
		return int(x), true
	default:
		var n int
		if _, err := fmt.Sscanf(fmt.Sprint(v), "%d", &n); err == nil {
			return n, true
		}
	}
	return 0, false
}

func mapBoolDefault(m map[string]any, key string, def bool) bool {
	v, ok := m[key]
	if !ok || v == nil {
		return def
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.EqualFold(strings.TrimSpace(x), "true") || x == "1"
	default:
		return def
	}
}

func (h *UIHost) resolveDialog(res uiDialogResult) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	d := h.dialog
	h.dialog = nil
	h.mu.Unlock()
	if d == nil {
		return false
	}
	select {
	case d.resp <- res:
	default:
	}
	return true
}

func (h *UIHost) handleDialogKey(key string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	d := h.dialog
	if d == nil {
		h.mu.Unlock()
		return false
	}
	switch d.kind {
	case "select":
		switch key {
		case "up", "k":
			if d.idx > 0 {
				d.idx--
			}
		case "down", "j":
			if d.idx < len(d.options)-1 {
				d.idx++
			}
		case "enter":
			val := ""
			if d.idx >= 0 && d.idx < len(d.options) {
				val = d.options[d.idx]
			}
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{value: val, ok: true})
			return true
		case "escape", "ctrl+c":
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{err: errors.New("dialog cancelled")})
			return true
		default:
			if len(key) == 1 && key[0] >= '1' && key[0] <= '9' {
				idx := int(key[0] - '1')
				if idx < len(d.options) {
					val := d.options[idx]
					h.mu.Unlock()
					h.resolveDialog(uiDialogResult{value: val, ok: true})
					return true
				}
			}
		}
	case "confirm":
		switch strings.ToLower(key) {
		case "y", "enter":
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{ok: true})
			return true
		case "n", "escape", "ctrl+c":
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{ok: false})
			return true
		}
	case "input":
		switch key {
		case "enter":
			val := strings.TrimSpace(string(d.input))
			if val == "" {
				val = d.def
			}
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{value: val, ok: true})
			return true
		case "escape", "ctrl+c":
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{err: errors.New("dialog cancelled")})
			return true
		case "backspace":
			if len(d.input) > 0 {
				d.input = d.input[:len(d.input)-1]
			}
		default:
			if len([]rune(key)) == 1 && key != " " || key == " " {
				d.input = append(d.input, []rune(key)...)
			} else if strings.HasPrefix(key, "alt+") || strings.HasPrefix(key, "ctrl+") || strings.HasPrefix(key, "shift+") || len(key) > 1 {
				// ignore special keys other than handled above
			} else if key != "" {
				d.input = append(d.input, []rune(key)...)
			}
		}
	case "editor":
		switch key {
		case "enter":
			val := string(d.input)
			if val == "" {
				val = d.def
			}
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{value: val, ok: true})
			return true
		case "shift+enter", "ctrl+j":
			d.input = append(d.input, '\n')
		case "escape", "ctrl+c":
			h.mu.Unlock()
			h.resolveDialog(uiDialogResult{err: errors.New("dialog cancelled")})
			return true
		case "backspace":
			if len(d.input) > 0 {
				d.input = d.input[:len(d.input)-1]
			}
		default:
			if len([]rune(key)) == 1 {
				d.input = append(d.input, []rune(key)...)
			} else if key != "" && !strings.Contains(key, "+") {
				d.input = append(d.input, []rune(key)...)
			}
		}
	}
	h.mu.Unlock()
	return true
}

func (h *UIHost) handleDialogLine(line string) bool {
	if h == nil {
		return false
	}
	h.mu.Lock()
	d := h.dialog
	if d == nil {
		h.mu.Unlock()
		return false
	}
	line = strings.TrimSpace(line)
	h.mu.Unlock()
	switch d.kind {
	case "select":
		if line == "" || line == "q" || strings.EqualFold(line, "cancel") {
			h.resolveDialog(uiDialogResult{err: errors.New("dialog cancelled")})
			return true
		}
		var idx int
		if _, err := fmt.Sscanf(line, "%d", &idx); err == nil && idx >= 1 && idx <= len(d.options) {
			h.resolveDialog(uiDialogResult{value: d.options[idx-1], ok: true})
			return true
		}
		for _, o := range d.options {
			if strings.EqualFold(o, line) {
				h.resolveDialog(uiDialogResult{value: o, ok: true})
				return true
			}
		}
		h.resolveDialog(uiDialogResult{err: errors.New("invalid selection")})
		return true
	case "confirm":
		switch strings.ToLower(line) {
		case "y", "yes":
			h.resolveDialog(uiDialogResult{ok: true})
		case "n", "no":
			h.resolveDialog(uiDialogResult{ok: false})
		default:
			h.resolveDialog(uiDialogResult{err: errors.New("answer y or n")})
		}
		return true
	case "input":
		if line == "" {
			line = d.def
		}
		h.resolveDialog(uiDialogResult{value: line, ok: true})
		return true
	case "editor":
		h.resolveDialog(uiDialogResult{value: line, ok: true})
		return true
	}
	return false
}

func (v *uiDialogView) lines() []string {
	if v == nil {
		return nil
	}
	var lines []string
	title := strings.TrimSpace(v.title)
	if title == "" {
		title = v.kind
	}
	lines = append(lines, title)
	if strings.TrimSpace(v.message) != "" {
		lines = append(lines, v.message)
	}
	switch v.kind {
	case "select":
		for i, o := range v.options {
			mark := "  "
			if i == v.idx {
				mark = "→ "
			}
			lines = append(lines, mark+o)
		}
	case "confirm":
		lines = append(lines, "[y] yes  [n] no")
	case "input":
		lines = append(lines, "> "+v.input)
	case "editor":
		parts := strings.Split(v.input, "\n")
		for i, p := range parts {
			if i == 0 {
				lines = append(lines, "> "+p)
			} else {
				lines = append(lines, "  "+p)
			}
		}
	}
	return lines
}

// EOF: "uihost.go"
