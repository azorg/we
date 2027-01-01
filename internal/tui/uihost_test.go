// File: "uihost_test.go"

package tui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/redact"
)

func TestShortcutDeliveryPriority(t *testing.T) {
	s := &session{rawMode: true}
	editor := s.shortcutEditor(t.Context())
	done := make(chan struct{})
	cancelled := 0
	d := ext.TaskDelivery{Done: done, Method: "insertEditorText", Cancel: func() { cancelled++ }, Take: func(context.Context) (string, bool) { return "draft", true }}
	editor.Schedule(d)
	if editor.Reserve() || s.prepareDelivery(t.Context()) != nil {
		t.Fatal("pending delivery not isolated")
	}
	close(done)
	s.busy = true
	if s.prepareDelivery(t.Context()) != nil || cancelled != 1 {
		t.Fatal("busy editor accepted delivery")
	}
	s.busy = false
	editor.Schedule(d)
	s.clearExtensionSessionScope()
	if s.delivery != nil || cancelled != 2 {
		t.Fatal("delivery survived session transition")
	}
	editor.Schedule(d)
	s.insertText("user")
	if s.prepareDelivery(t.Context()) != nil || cancelled != 3 || editor.Read() != "user" {
		t.Fatal("lost user draft")
	}
	s.undoEdit()
	editor.Schedule(d)
	commit := s.prepareDelivery(t.Context())
	if commit == nil {
		t.Fatal("missing delivery")
	}
	commit()
	if editor.Read() != "draft" || !s.undoEdit() || editor.Read() != "" {
		t.Fatal("delivery undo")
	}
}

func TestAsyncEditorTextHostAndSession(t *testing.T) {
	h := NewUIHost()
	validSubmit, validInsert := true, true
	id := h.RequestEditorText("send this prompt", func(submit bool) bool {
		if submit {
			return validSubmit
		}
		return validInsert
	})
	if id == 0 || !h.editorTextPending() || h.EditorTextStatus(id) != "pending" {
		t.Fatal("request not queued")
	}
	if h.RequestEditorText("second", func(bool) bool { return true }) != 0 {
		t.Fatal("accepted second pending request")
	}
	s := &session{ui: h, rawMode: true, execDone: make(chan execOutcome, 1)}
	var got string
	s.opts.Executor = func(_ context.Context, prompt string, _ []llm.ContentBlock, _ []llm.Message, _ core.PermissionMode, _ string, _ core.Approver, _ func(core.Event)) (core.Result, error) {
		got = prompt
		return core.Result{}, nil
	}
	s.busy = true
	if _, _, _, ok := s.prepareAsyncEditorText(t.Context()); ok {
		t.Fatal("accepted busy session")
	}
	s.busy = false
	validSubmit = false
	if _, _, _, ok := s.prepareAsyncEditorText(t.Context()); ok {
		t.Fatal("accepted revoked submit grant")
	}
	validSubmit = true
	commit, gotID, submit, ok := s.prepareAsyncEditorText(t.Context())
	if !ok || commit == nil || gotID != id || !submit {
		t.Fatal("missing prepared submit")
	}
	commit()
	h.finishEditorText(id, "submitted")
	if h.EditorTextStatus(id) != "submitted" || h.editorTextPending() {
		t.Fatal("submission not finalized")
	}
	defer s.execCancel()
	select {
	case out := <-s.execDone:
		if out.line != "send this prompt" || got != "send this prompt" {
			t.Fatal("submitted prompt mismatch")
		}
	case <-time.After(time.Second):
		t.Fatal("missing execution")
	}
	s.busy = false

	// Non-empty draft inserts at the cursor with separating spaces.
	s.editBuffer, s.cursor = []rune("prefix"), 6
	id = h.RequestEditorText("dictated words", func(submit bool) bool { return !submit })
	commit, gotID, submit, ok = s.prepareAsyncEditorText(t.Context())
	if !ok || submit || gotID != id {
		t.Fatal("missing insert commit")
	}
	commit()
	h.finishEditorText(id, "inserted")
	if string(s.editBuffer) != "prefix dictated words" || h.EditorTextStatus(id) != "inserted" {
		t.Fatalf("insert result = %q", string(s.editBuffer))
	}
	s.editBuffer, s.cursor = []rune("headtail"), 4
	h.RequestEditorText("middle", func(submit bool) bool { return !submit })
	commit, gotID, submit, ok = s.prepareAsyncEditorText(t.Context())
	if !ok || submit {
		t.Fatal("missing middle insert")
	}
	commit()
	h.finishEditorText(gotID, "inserted")
	if string(s.editBuffer) != "head middle tail" {
		t.Fatalf("middle insert = %q", string(s.editBuffer))
	}

	// Full editor fails closed and never overwrites the draft.
	s.editBuffer, s.cursor = []rune(strings.Repeat("x", 64<<10+1)), 0
	id = h.RequestEditorText("blocked", func(bool) bool { return true })
	if _, _, _, ok := s.prepareAsyncEditorText(t.Context()); ok {
		t.Fatal("accepted oversized draft")
	}
	h.finishEditorText(id, "failed")
	if h.EditorTextStatus(id) != "failed" {
		t.Fatal("failure not recorded")
	}

	// Any input or session transition cancels a queued request.
	s.editBuffer, s.cursor = nil, 0
	id2 := h.RequestEditorText("cancelled", func(bool) bool { return true })
	s.cancelPendingEditorText()
	if h.EditorTextStatus(id2) != "cancelled" || h.editorTextPending() {
		t.Fatal("input did not cancel request")
	}
	id3 := h.RequestEditorText("scope", func(bool) bool { return true })
	s.clearExtensionSessionScope()
	if h.EditorTextStatus(id3) != "cancelled" || h.editorTextPending() {
		t.Fatal("scope change did not cancel request")
	}
}

func TestSmartInsertTextSpacing(t *testing.T) {
	for _, tc := range []struct {
		draft  string
		cursor int
		text   string
		want   string
	}{
		{"", 0, "hello", "hello"},
		{"abc", 3, "def", "abc def"},
		{"abc", 0, "def", "def abc"},
		{"abc ", 4, "def", "abc def"},
		{"headtail", 4, "middle", "head middle tail"},
		{"hello.", 6, "world", "hello. world"},
		{"(", 1, "word", "(word"},
		{"abc", 3, " world", "abc world"},
		{"(text)", 1, "new", "(new text)"},
		{"foo", 3, ", bar", "foo, bar"},
	} {
		runes := []rune(tc.draft)
		got := smartInsertText(runes, tc.cursor, tc.text)
		inserted := string(runes[:tc.cursor]) + got + string(runes[tc.cursor:])
		if inserted != tc.want {
			t.Fatalf("draft=%q cursor=%d text=%q => %q, want %q", tc.draft, tc.cursor, tc.text, inserted, tc.want)
		}
	}
}

func TestShortcutEditorLiteral(t *testing.T) {
	s := &session{editBuffer: []rune("draft"), cursor: 2, rawMode: true, execDone: make(chan execOutcome, 1)}
	editor := s.shortcutEditor(t.Context())
	if editor.Prepare("submitText", "new") != nil {
		t.Fatal("overwrote draft")
	}
	for _, bad := range []string{" /help", "\n!echo", "foo @file", "[paste #1]", "\x00", "\xff", strings.Repeat("x", 65537)} {
		if editor.Prepare("setEditorText", bad) != nil {
			t.Fatal("accepted unsafe draft")
		}
	}
	editor.Prepare("insertEditorText", "Я")()
	if editor.Read() != "drЯaft" || !s.undoEdit() || editor.Read() != "draft" {
		t.Fatal("insert or undo")
	}
	editor.Prepare("setEditorText", "")()
	const literal = "/help @missing\n!echo [paste #1]"
	s.opts.Executor = func(_ context.Context, prompt string, attachments []llm.ContentBlock, _ []llm.Message, _ core.PermissionMode, _ string, _ core.Approver, _ func(core.Event)) (core.Result, error) {
		if prompt != literal || len(attachments) != 0 {
			t.Error("nonliteral submission")
		}
		return core.Result{}, nil
	}
	commit := editor.Prepare("submitText", literal)
	if commit == nil {
		t.Fatal("rejected prompt")
	}
	commit()
	defer s.execCancel()
	select {
	case out := <-s.execDone:
		if out.line != literal || len(s.promptHistory) != 1 {
			t.Fatal("prompt history")
		}
	case <-time.After(time.Second):
		t.Fatal("missing execution")
	}
}

func TestExtensionShortcutEditorScope(t *testing.T) {
	calls := 0
	hit := func(context.Context, ext.ShortcutEditor) (bool, error) { calls++; return true, nil }
	s := &session{ui: NewUIHost(), editBuffer: []rune("draft"), cursor: 3}
	s.opts.ExtensionShortcuts = map[string]func(context.Context, ext.ShortcutEditor) (bool, error){"ctrl+q": hit, "ctrl+a": hit, "left": hit}
	press := func(key string) { s.handleKeyName(t.Context(), key, 0, nil) }
	press("ctrl+q")
	if calls != 1 || string(s.editBuffer) != "draft" || s.cursor != 3 {
		t.Fatal("shortcut changed draft or was not delivered")
	}
	s.busy = true
	press("ctrl+q")
	s.busy = false
	s.wizard = true
	press("ctrl+q")
	s.wizard = false
	press("left")
	press("ctrl+a")
	if calls != 1 || s.cursor != 0 {
		t.Fatal("shortcut displaced a built-in action or ran outside editor scope")
	}
}

func TestBusyVoiceReadShortcut(t *testing.T) {
	for _, key := range []string{"alt+r", "alt+j"} {
		s := &session{ui: NewUIHost(), busy: true, editBuffer: []rune("draft"), cursor: 2}
		s.opts.VoiceReadShortcut = key
		calls := 0
		s.opts.ExtensionShortcuts = map[string]func(context.Context, ext.ShortcutEditor) (bool, error){
			key: func(_ context.Context, editor ext.ShortcutEditor) (bool, error) {
				calls++
				if editor.Read != nil || editor.Prepare != nil || editor.Schedule != nil || editor.Reserve != nil {
					t.Fatal("busy handler received editor access")
				}
				return true, nil
			},
		}
		s.handleKeyName(t.Context(), key, 0, nil)
		s.wizard = true
		s.handleKeyName(t.Context(), key, 0, nil)
		if calls != 1 || !s.busy || string(s.editBuffer) != "draft" || s.cursor != 2 {
			t.Fatalf("%s: calls=%d busy=%v draft=%q cursor=%d", key, calls, s.busy, string(s.editBuffer), s.cursor)
		}
	}
}

func TestExtensionEscapeShortcutClaim(t *testing.T) {
	claimed := 0
	s := &session{ui: NewUIHost(), editBuffer: []rune("draft"), cursor: 5}
	s.opts.ExtensionShortcuts = map[string]func(context.Context, ext.ShortcutEditor) (bool, error){
		"escape": func(context.Context, ext.ShortcutEditor) (bool, error) { claimed++; return true, nil },
	}
	s.handleKeyName(t.Context(), "escape", 0, nil)
	if claimed != 1 || string(s.editBuffer) != "draft" {
		t.Fatal("claimed escape did not preserve the draft")
	}
	s.opts.ExtensionShortcuts["escape"] = func(context.Context, ext.ShortcutEditor) (bool, error) { claimed++; return false, nil }
	s.handleKeyName(t.Context(), "escape", 0, nil)
	if claimed != 2 || len(s.editBuffer) != 0 {
		t.Fatal("unclaimed escape did not fall through to the built-in interrupt")
	}
	s.editBuffer, s.cursor = []rune("draft"), 5
	s.opts.ExtensionShortcuts["escape"] = func(context.Context, ext.ShortcutEditor) (bool, error) { claimed++; return false, context.Canceled }
	s.handleKeyName(t.Context(), "escape", 0, nil)
	if claimed != 3 || len(s.editBuffer) != 0 {
		t.Fatal("failed escape handler did not fall through to the built-in interrupt")
	}
}

func TestIdleWidgetInvalidation(t *testing.T) {
	h := NewUIHost()
	for _, slot := range []string{"above", "below"} {
		for _, text := range []string{"level 1", "level 2", ""} {
			h.SetWidget(slot, text)
			if !h.widgetPending() {
				t.Fatalf("%s %q: widget change not scheduled", slot, text)
			}
			if !h.widgetPending() {
				t.Fatalf("%s %q: widget change lost before render", slot, text)
			}
			h.snapshot()
			h.SetWidget(slot, text)
			if h.widgetPending() {
				t.Fatalf("%s %q: unchanged widget requested a frame", slot, text)
			}
		}
	}
}

func TestLogTranscriptColors(t *testing.T) {
	for _, colors := range []bool{true, false} {
		h := NewUIHost()
		h.Notify("\x1b[31mextension notification")
		h.NotifyLog("\x1b[92mINFO\x1b[0m log\x1b[2J\x1b]0;bad\a")
		snap := h.snapshot()
		if len(snap.notifications) != 2 || snap.notifications[0].log || !snap.notifications[1].log {
			t.Fatalf("incorrect notification types: %+v", snap.notifications)
		}
		s := &session{colors: colors}
		for _, n := range snap.notifications {
			s.appendNotification(n)
		}
		full, _, _, _ := s.buildTranscriptData(80, false)
		for _, rows := range []string{strings.Join(full, "\n"), strings.Join(s.regularNewHistory(80), "\n")} {
			if !strings.Contains(rows, "INFO") || !strings.Contains(rows, "log") ||
				strings.Contains(rows, "\x1b[92m") != colors || strings.Contains(rows, "\x1b[31m") ||
				strings.Contains(rows, "\x1b[2J") || strings.Contains(rows, "bad") {
				t.Fatalf("colors=%v: unexpected transcript %q", colors, rows)
			}
		}
		if strings.Contains(strings.Join(s.transcript, "\n"), "\x1b") {
			t.Fatalf("flat transcript contains ANSI: %q", s.transcript)
		}
	}
}

func TestUIHostStatusAutoHide(t *testing.T) {
	h := NewUIHost()
	h.SetStatus("extension notice")
	if h.statusExpired(time.Now()) {
		t.Fatal("fresh status reported expired")
	}
	if snap := h.snapshot(); snap.status != "extension notice" {
		t.Fatalf("snapshot status = %q", snap.status)
	}
	h.statusAt = time.Now().Add(-defaultExtensionStatusTimeout - time.Second)
	if !h.statusExpired(time.Now()) {
		t.Fatal("expired status not reported")
	}
	if snap := h.snapshot(); snap.status != "" {
		t.Fatalf("expired status remained in snapshot: %q", snap.status)
	}
	if snap := h.snapshot(); snap.status != "" {
		t.Fatalf("expired status reappeared: %q", snap.status)
	}
	h.SetStatus("persistent")
	h.setStatusTimeout(0)
	h.statusAt = time.Now().Add(-time.Hour)
	if h.statusExpired(time.Now()) {
		t.Fatal("zero timeout still expired status")
	}
	if snap := h.snapshot(); snap.status != "persistent" {
		t.Fatalf("zero timeout status = %q", snap.status)
	}
}

func TestUIHostStatusExpiredRemovedFromFooter(t *testing.T) {
	h := NewUIHost()
	h.SetStatus("Voice reading: off")
	h.statusAt = time.Now().Add(-defaultExtensionStatusTimeout - time.Second)
	theme, _ := LookupTheme("dark")
	s := &session{ui: h, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{"hello"}}
	f, err := os.CreateTemp(t.TempDir(), "expired-status-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, []rune("a"), 80, 24)
	if joined := strings.Join(s.lastFrame, "\n"); strings.Contains(joined, "Voice reading: off") {
		t.Fatalf("expired status still rendered: %q", s.lastFrame)
	}
}

func TestStatusTimeoutFromConfig(t *testing.T) {
	if got := statusTimeoutFromConfig(config.Default()); got != defaultExtensionStatusTimeout {
		t.Fatalf("default timeout = %v", got)
	}
	cfg := config.Default()
	cfg.UI.StatusTimeoutSeconds = 0
	if got := statusTimeoutFromConfig(cfg); got != 0 {
		t.Fatalf("disabled timeout = %v", got)
	}
	cfg.UI.StatusTimeoutSeconds = 12
	if got := statusTimeoutFromConfig(cfg); got != 12*time.Second {
		t.Fatalf("configured timeout = %v", got)
	}
}

func TestUIHostNonBlockingState(t *testing.T) {
	h := NewUIHost()
	h.Notify("note1")
	h.SetStatus("busy")
	h.SetWidget("above", "above-widget")
	h.SetWidget("below", "below-widget")
	h.SetHeader("custom header")
	h.SetFooter("custom footer")
	h.SetWorkingMessage("work")
	h.SetWorkingIndicator("spin")
	h.SetHiddenThinkingLabel("think")
	snap := h.snapshot()
	if len(snap.notifications) != 1 || snap.notifications[0] != (uiNotification{text: "note1"}) || snap.status != "busy" ||
		snap.widgetAbove != "above-widget" || snap.widgetBelow != "below-widget" || snap.header != "custom header" ||
		snap.footer != "custom footer" || snap.workingMessage != "work" || snap.workingIndicator != "spin" || snap.hiddenThinkingText != "think" {
		t.Fatalf("snapshot = %+v", snap)
	}
	if len(h.snapshot().notifications) != 0 {
		t.Errorf("notifications not drained")
	}
}

func TestUIHostDialogsAndRender(t *testing.T) {
	h := NewUIHost()
	h.SetInteractive(true)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	selCh := make(chan string, 1)
	go func() {
		v, err := h.Select(ctx, "pick one", []string{"a", "b"})
		if err == nil {
			selCh <- v
		}
	}()
	deadline := time.Now().Add(time.Second)
	for !h.hasDialog() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	if !h.hasDialog() {
		t.Fatal("select dialog not opened")
	}
	h.handleDialogKey("down")
	h.handleDialogKey("enter")
	if got := <-selCh; got != "b" {
		t.Errorf("selected = %q", got)
	}
	confCh := make(chan bool, 1)
	go func() {
		ok, _ := h.Confirm(ctx, "sure?")
		confCh <- ok
	}()
	for !h.hasDialog() {
		time.Sleep(time.Millisecond)
	}
	h.handleDialogKey("y")
	if !<-confCh {
		t.Errorf("confirm = false")
	}
	inCh := make(chan string, 1)
	go func() {
		v, _ := h.Input(ctx, "name", "def")
		inCh <- v
	}()
	for !h.hasDialog() {
		time.Sleep(time.Millisecond)
	}
	for _, k := range []string{"x", "y"} {
		h.handleDialogKey(k)
	}
	h.handleDialogKey("enter")
	if got := <-inCh; got != "xy" {
		t.Errorf("input = %q", got)
	}
	// Rendering honors UI state, widgets, footer and dialog overlays.
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{out: f, ui: h, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{"hello"}}
	h.SetStatus("status-line")
	h.SetWidget("above", "above-widget")
	h.SetWidget("below", "below-widget")
	h.SetFooter("custom-footer")
	h.SetHeader("custom-header")
	s.renderRawAt(f, []rune("a"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	text := string(data)
	for _, want := range []string{"custom-header", "above-widget", "below-widget", "custom-footer", "status-line"} {
		if !strings.Contains(text, want) {
			t.Errorf("render missing %q: %q", want, text)
		}
	}
}

func TestUIHostEditorDialogMultiline(t *testing.T) {
	h := NewUIHost()
	h.SetInteractive(true)
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	ch := make(chan string, 1)
	go func() {
		v, err := h.Editor(ctx, "notes", "")
		if err == nil {
			ch <- v
		}
	}()
	deadline := time.Now().Add(time.Second)
	for !h.hasDialog() && time.Now().Before(deadline) {
		time.Sleep(time.Millisecond)
	}
	for _, k := range []string{"x", "shift+enter", "y", "enter"} {
		h.handleDialogKey(k)
	}
	if got := <-ch; got != "x\ny" {
		t.Errorf("editor dialog = %q, want x\\ny", got)
	}
}

func TestUIHostCustomOverlayRenderAndBlocking(t *testing.T) {
	h := NewUIHost()
	if err := h.SetCustomOverlay(map[string]any{
		"id": "panel", "anchor": "top-left", "width": 16, "height": 4, "margin": 1,
		"visible": true, "blocked": true, "content": []any{"overlay-line"},
	}); err != nil {
		t.Fatal(err)
	}
	if !h.OverlayBlocking() || len(h.Overlays()) != 1 {
		t.Fatalf("overlay state = %+v blocking=%v", h.Overlays(), h.OverlayBlocking())
	}
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{out: f, ui: h, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, transcript: []string{"hello"}}
	s.renderRawAt(f, []rune("a"), 80, 24)
	data, _ := os.ReadFile(f.Name())
	if !strings.Contains(string(data), "overlay-line") {
		t.Errorf("custom overlay not composited: %q", string(data))
	}
	h.RemoveCustomOverlay("panel")
	if h.OverlayBlocking() || len(h.Overlays()) != 0 {
		t.Errorf("overlay not removed")
	}
}

func TestExtensionRenderersUsedByTUI(t *testing.T) {
	h := NewUIHost()
	if err := h.RegisterToolRenderer("bash", "custom bash", func(_ context.Context, input any) (string, error) {
		m, _ := input.(map[string]any)
		return "custom-tool:" + m["tool"].(string), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterMessageRenderer("assistant", "custom assistant", func(_ context.Context, input any) (string, error) {
		m, _ := input.(map[string]any)
		return "custom-message:" + m["text"].(string), nil
	}); err != nil {
		t.Fatal(err)
	}
	if err := h.RegisterEntryRenderer("label", "custom entry", func(_ context.Context, input any) (string, error) {
		return "entry", nil
	}); err != nil {
		t.Fatal(err)
	}
	s := &session{ui: h}
	lines := s.renderToolEntry(toolEntry{Name: "bash", Input: "echo hi", Output: "hi"})
	if len(lines) != 1 || lines[0] != "custom-tool:bash" {
		t.Errorf("tool renderer lines = %v", lines)
	}
	s.sayMarkdown("hello")
	if len(s.transcript) != 1 || s.transcript[0] != "custom-message:hello" {
		t.Errorf("message renderer transcript = %v", s.transcript)
	}
	if _, ok := h.LookupRenderer("entry", "label"); !ok {
		t.Errorf("entry renderer missing")
	}
}

// EOF: "uihost_test.go"
