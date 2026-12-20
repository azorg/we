// File: "uihost.go"

package tui

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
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

type uiSnapshot struct {
	notifications      []string
	status             string
	widgetAbove        string
	widgetBelow        string
	header             string
	footer             string
	workingMessage     string
	workingIndicator   string
	hiddenThinkingText string
	dialog             *uiDialogView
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
	interactive   bool
	notifications []string
	status        string
	widgetAbove   string
	widgetBelow   string
	header        string
	footer        string
	workingMsg    string
	workingInd    string
	hiddenThink   string
	dialog        *uiDialog
}

// NewUIHost returns an empty UI host.
func NewUIHost() *UIHost { return &UIHost{} }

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
	if h == nil || strings.TrimSpace(text) == "" {
		return
	}
	h.mu.Lock()
	if len(h.notifications) < maxNotifications {
		h.notifications = append(h.notifications, text)
	}
	h.mu.Unlock()
}

func (h *UIHost) SetStatus(text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.status = text
	h.mu.Unlock()
}

func (h *UIHost) SetWidget(position, text string) {
	if h == nil {
		return
	}
	h.mu.Lock()
	switch strings.ToLower(strings.TrimSpace(position)) {
	case "above", "aboveeditor", "above-editor":
		h.widgetAbove = text
	default:
		h.widgetBelow = text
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

func (h *UIHost) snapshot() uiSnapshot {
	if h == nil {
		return uiSnapshot{}
	}
	h.mu.Lock()
	defer h.mu.Unlock()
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
	if len(h.notifications) > 0 {
		snap.notifications = append([]string(nil), h.notifications...)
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
	}
	return lines
}

// EOF: "uihost.go"
