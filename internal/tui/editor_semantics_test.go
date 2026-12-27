// File: "editor_semantics_test.go"

package tui

import (
	"bufio"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func editorTestSession() *session {
	return &session{
		opts:     Options{WorkDir: "."},
		cfg:      config.Default(),
		bindings: LoadKeybindings(""),
		mode:     core.PermissionChat,
	}
}

func TestBracketedPasteNormalizationSmall(t *testing.T) {
	s := editorTestSession()
	s.rawReader = bufio.NewReader(strings.NewReader("[200~a\tb\r\nc\x01d \x1b[31mred\x1b[0m\x1b[201~"))
	s.handleRawKey(context.Background(), 27, 0, nil)
	want := "a    b\ncd red"
	if got := string(s.editBuffer); got != want {
		t.Fatalf("small paste buffer = %q, want %q", got, want)
	}
	if s.cursor != len([]rune(want)) {
		t.Errorf("cursor = %d, want %d", s.cursor, len([]rune(want)))
	}
	if len(s.pastes) != 0 {
		t.Errorf("small paste should not create markers: %v", s.pastes)
	}
}

func TestLargePasteMarkerExpandedOnSubmit(t *testing.T) {
	s := editorTestSession()
	var gotPrompt string
	s.opts.Executor = func(ctx context.Context, prompt string, _ []llm.ContentBlock, _ []llm.Message, _ core.PermissionMode, _ string, _ core.Approver, _ func(core.Event)) (core.Result, error) {
		gotPrompt = prompt
		return core.Result{}, nil
	}
	lines := make([]string, 11)
	for i := range lines {
		lines[i] = "line" + string(rune('a'+i))
	}
	raw := strings.Join(lines, "\r\n") + "\r\n"
	s.insertPaste(raw)
	marker := "[paste #1 11 lines]"
	if got := string(s.editBuffer); got != marker {
		t.Fatalf("large paste buffer = %q, want marker %q", got, marker)
	}
	norm := strings.Join(lines, "\n") + "\n"
	if s.pastes[1] != norm {
		t.Fatalf("stored paste = %q, want %q", s.pastes[1], norm)
	}
	// Atomic marker deletion with Backspace removes the entire marker.
	s.handleKeyName(context.Background(), "backspace", 0, nil)
	if len(s.editBuffer) != 0 || s.cursor != 0 {
		t.Fatalf("backspace after paste marker = %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	// Reinsert and submit via Enter: marker expands to original normalized text.
	s.editBuffer = []rune(marker)
	s.cursor = len(s.editBuffer)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if gotPrompt != norm {
		t.Fatalf("submitted prompt = %q, want %q", gotPrompt, norm)
	}
	if len(s.editBuffer) != 0 {
		t.Errorf("editor not cleared after submit: %q", string(s.editBuffer))
	}

	// >1000 runes on one line also becomes an atomic marker.
	big := strings.Repeat("x", 1001)
	s.insertPaste(big)
	if got := string(s.editBuffer); got != "[paste #2 1 lines]" {
		t.Fatalf("long single-line paste marker = %q", got)
	}
	if got := s.expandPastes(string(s.editBuffer)); got != big {
		t.Fatalf("long paste expansion len = %d, want %d", len(got), len(big))
	}
}

func TestKillRingAndYankCycle(t *testing.T) {
	s := editorTestSession()
	ctx := context.Background()
	s.insertText("one two")
	s.handleKeyName(ctx, "ctrl+w", 0, nil)
	if string(s.editBuffer) != "one " || s.yank != "two" {
		t.Fatalf("ctrl+w buffer=%q yank=%q", string(s.editBuffer), s.yank)
	}
	s.handleKeyName(ctx, "ctrl+u", 0, nil)
	if string(s.editBuffer) != "" || s.yank != "one " {
		t.Fatalf("ctrl+u buffer=%q yank=%q", string(s.editBuffer), s.yank)
	}
	s.handleKeyName(ctx, "ctrl+y", 0, nil)
	if string(s.editBuffer) != "one " {
		t.Fatalf("first yank = %q, want %q", string(s.editBuffer), "one ")
	}
	s.handleKeyName(ctx, "ctrl+y", 0, nil)
	if string(s.editBuffer) != "two" {
		t.Fatalf("second yank should replace with older entry: %q", string(s.editBuffer))
	}
	if s.cursor != 3 {
		t.Errorf("cursor after cycle = %d, want 3", s.cursor)
	}
	s.handleKeyName(ctx, "alt+y", 0, nil)
	if string(s.editBuffer) != "one " {
		t.Fatalf("alt+y should cycle again: %q", string(s.editBuffer))
	}

	// Every deletion kind pushes to the kill ring.
	s.editBuffer = []rune("alpha beta gamma")
	s.cursor = len([]rune("alpha beta "))
	s.killRing = nil
	s.resetYankCycle()
	s.handleKeyName(ctx, "alt+d", 0, nil)
	if len(s.killRing) == 0 || s.killRing[len(s.killRing)-1] != "gamma" {
		t.Fatalf("alt+d kill ring = %v", s.killRing)
	}
	s.editBuffer = []rune("left right")
	s.cursor = 4
	s.handleKeyName(ctx, "ctrl+k", 0, nil)
	if s.killRing[len(s.killRing)-1] != " right" {
		t.Fatalf("ctrl+k kill ring = %v", s.killRing)
	}
	s.handleKeyName(ctx, "backspace", 0, nil)
	if s.killRing[len(s.killRing)-1] != "t" {
		t.Fatalf("backspace kill ring = %v", s.killRing)
	}

	// Moving the cursor resets cycling so the next yank starts with the latest.
	s.editBuffer = []rune("abc")
	s.cursor = 0
	s.handleKeyName(ctx, "ctrl+y", 0, nil)
	if got := string(s.editBuffer); got != "tabc" {
		t.Fatalf("fresh yank after move = %q", got)
	}
}

func TestCtrlGExternalEditorSuccessAndFailure(t *testing.T) {
	ctx := context.Background()
	dir := t.TempDir()
	capture := filepath.Join(dir, "captured.txt")
	editor := filepath.Join(dir, "editor.sh")
	script := "#!/bin/sh\ncp \"$1\" " + shellQuote(capture) + "\nprintf 'new\\r\\ncontent' > \"$1\"\n"
	if err := os.WriteFile(editor, []byte(script), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", editor)
	s := editorTestSession()
	s.insertText("old buffer")
	s.cursor = 3
	s.handleKeyName(ctx, "ctrl+g", 0, nil)
	if got := string(s.editBuffer); got != "new\ncontent" {
		t.Fatalf("external editor buffer = %q, want %q", got, "new\ncontent")
	}
	if s.cursor != len([]rune("new\ncontent")) {
		t.Errorf("external editor cursor = %d", s.cursor)
	}
	orig, err := os.ReadFile(capture)
	if err != nil {
		t.Fatal(err)
	}
	if string(orig) != "old buffer" {
		t.Errorf("editor saw %q, want old buffer", string(orig))
	}
	if joined := strings.Join(s.transcript, "\n"); strings.Contains(joined, "error:") {
		t.Errorf("unexpected error transcript: %q", joined)
	}
	if !s.undoEdit() || string(s.editBuffer) != "old buffer" {
		t.Errorf("undo after external editor = %q", string(s.editBuffer))
	}

	// Failing editor keeps the current buffer and reports a clear error.
	failEditor := filepath.Join(dir, "fail.sh")
	if err := os.WriteFile(failEditor, []byte("#!/bin/sh\nexit 1\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", failEditor)
	s.editBuffer = []rune("keep me")
	s.cursor = len(s.editBuffer)
	s.transcript = nil
	s.handleKeyName(ctx, "ctrl+g", 0, nil)
	if got := string(s.editBuffer); got != "keep me" {
		t.Fatalf("failed editor changed buffer: %q", got)
	}
	if joined := strings.Join(s.transcript, "\n"); !strings.Contains(joined, "error: external editor:") {
		t.Errorf("missing external editor error: %q", joined)
	}

	// Missing editor binary is an error and preserves the buffer.
	t.Setenv("EDITOR", filepath.Join(dir, "missing-editor"))
	s.transcript = nil
	s.handleKeyName(ctx, "ctrl+g", 0, nil)
	if got := string(s.editBuffer); got != "keep me" {
		t.Fatalf("missing editor changed buffer: %q", got)
	}
	if joined := strings.Join(s.transcript, "\n"); !strings.Contains(joined, "error: external editor:") {
		t.Errorf("missing editor error: %q", joined)
	}

	// No explicit editor and no TTY reports a clear error without launching vi.
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", "")
	s.transcript = nil
	s.handleKeyName(ctx, "ctrl+g", 0, nil)
	if got := string(s.editBuffer); got != "keep me" {
		t.Fatalf("no-tty editor changed buffer: %q", got)
	}
	if joined := strings.Join(s.transcript, "\n"); !strings.Contains(joined, "no terminal available") {
		t.Errorf("no-terminal error: %q", joined)
	}
}

func TestCtrlGExternalEditorRestoresFullFrame(t *testing.T) {
	dir := t.TempDir()
	editor := filepath.Join(dir, "editor.sh")
	if err := os.WriteFile(editor, []byte("#!/bin/sh\nprintf 'updated' > \"$1\"\n"), 0o700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("VISUAL", "")
	t.Setenv("EDITOR", editor)
	out, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = out.Close() }()
	theme, _ := LookupTheme("dark")
	s := &session{
		out: out, rawMode: true, rawOut: out, mode: core.PermissionChat,
		modelRef: "m", themeName: "dark", theme: theme,
		redaction: redact.NewDefault(), bindings: LoadKeybindings(""),
		opts: Options{WorkDir: "/tmp"}, transcript: []string{"prior frame content"},
	}
	s.renderRawAt(out, []rune("old"), 80, 24)
	if err := out.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := out.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.editBuffer = []rune("old")
	s.cursor = len(s.editBuffer)
	s.handleKeyName(context.Background(), "ctrl+g", 0, nil)
	if got := string(s.editBuffer); got != "updated" {
		t.Fatalf("external editor buffer = %q, want updated", got)
	}
	s.renderRawAt(out, s.editBuffer, 80, 24)
	data, err := os.ReadFile(out.Name())
	if err != nil {
		t.Fatal(err)
	}
	got := string(data)
	if !strings.Contains(got, "\x1b[2J") {
		t.Errorf("next frame after external editor did not redraw full screen: %q", got)
	}
	if !strings.Contains(got, "prior frame content") {
		t.Errorf("next frame after external editor lost prior layout: %q", got)
	}
}

func shellQuote(s string) string {
	return "'" + strings.ReplaceAll(s, "'", "'\"'\"'") + "'"
}

func TestTabClosedCompletionAndCommandArgumentCompletion(t *testing.T) {
	s := registryTestSession(t)
	ctx := context.Background()
	cases := []struct {
		name   string
		input  string
		expect string
		values []string
	}{
		{name: "command", input: "/mo", expect: "/model", values: []string{"/model", "/models"}},
		{name: "provider", input: "/model p1/", expect: "/model p1/m", values: []string{"p1/m1", "p1/m2"}},
		{name: "model", input: "/model ", expect: "/model ", values: []string{"list", "p1/m1", "p1/m2"}},
		{name: "model prefix", input: "/model p1/m", expect: "/model p1/m", values: []string{"p1/m1", "p1/m2"}},
		{name: "thinking", input: "/thinking hi", expect: "/thinking high", values: []string{"high"}},
		{name: "config values", input: "/config theme ", expect: "/config theme ", values: []string{"dark", "gost", "pi"}},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			s.editBuffer = []rune(tc.input)
			s.cursor = len(s.editBuffer)
			s.completionKey = ""
			s.completionDismissed = false
			s.completionIdx = 0
			items := s.syncCompletions()
			if len(items) == 0 {
				t.Fatalf("%q produced no completions", tc.input)
			}
			got := map[string]bool{}
			for _, it := range items {
				got[it.Value] = true
			}
			for _, v := range tc.values {
				if !got[v] {
					t.Errorf("%q completion missing %q: %v", tc.input, v, got)
				}
			}
			// Esc closes the menu without clearing input; Tab re-opens/accepts.
			s.handleKeyName(ctx, "escape", 0, nil)
			if string(s.editBuffer) != tc.input || !s.completionDismissed {
				t.Fatalf("escape: buffer=%q dismissed=%v", string(s.editBuffer), s.completionDismissed)
			}
			s.handleKeyName(ctx, "tab", 0, nil)
			if string(s.editBuffer) != tc.expect {
				t.Errorf("tab after closed menu = %q, want %q", string(s.editBuffer), tc.expect)
			}
			if s.cursor != len([]rune(tc.expect)) {
				t.Errorf("cursor = %d, want %d", s.cursor, len([]rune(tc.expect)))
			}
			if s.completionDismissed {
				t.Errorf("tab must keep the completion menu open for navigation")
			}
			s.handleKeyName(ctx, "tab", 0, nil)
			if string(s.editBuffer) != tc.expect {
				t.Fatalf("repeated Tab crossed branch: %q", string(s.editBuffer))
			}
			if strings.HasSuffix(string(s.editBuffer), " ") && !strings.HasSuffix(tc.input, " ") {
				t.Errorf("tab must not force a trailing space: %q", string(s.editBuffer))
			}
		})
	}
}

// TestCtrlEnterInsertsNewline covers the Ctrl+Enter newline binding: the
// Kitty (CSI 13;5u) and modifyOtherKeys (CSI 27;5;13~) encodings both decode
// to "ctrl+enter" and insert a newline with the default keybindings.
func TestCtrlEnterInsertsNewline(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	ctx := context.Background()
	for _, seq := range []string{"13;5u", "27;5;13~"} {
		s := editorTestSession()
		s.editBuffer = []rune("ab")
		s.cursor = 2
		s.dispatchEscape(ctx, seq, 0, nil)
		if got := string(s.editBuffer); got != "ab\n" {
			t.Fatalf("seq %q: buffer = %q, want %q", seq, got, "ab\n")
		}
	}
	s := editorTestSession()
	s.editBuffer = []rune("ab")
	s.cursor = 2
	s.handleKeyName(ctx, "ctrl+enter", 0, nil)
	if got := string(s.editBuffer); got != "ab\n" {
		t.Fatalf("ctrl+enter key name: buffer = %q, want %q", got, "ab\n")
	}
}

// TestBackslashEnterContinuesLine covers the "\"+Enter line continuation: a
// backslash that ends the current line is replaced by a newline instead of
// submitting the prompt, while an inner backslash keeps Enter semantics.
func TestBackslashEnterContinuesLine(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	ctx := context.Background()
	s := editorTestSession()
	s.editBuffer = []rune(`ab\`)
	s.cursor = len(s.editBuffer)
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := string(s.editBuffer); got != "ab\n" {
		t.Fatalf("buffer = %q, want %q", got, "ab\n")
	}
	if s.cursor != 3 {
		t.Errorf("cursor = %d, want 3", s.cursor)
	}
	s.insertText("cd")
	s.handleKeyName(ctx, "enter", 0, nil)
	if got := string(s.editBuffer); got != "" {
		t.Fatalf("enter after continued line must submit, buffer = %q", got)
	}
	s2 := editorTestSession()
	s2.editBuffer = []rune(`ab\cd`)
	s2.cursor = 3
	s2.handleKeyName(ctx, "enter", 0, nil)
	if got := string(s2.editBuffer); got != "" {
		t.Fatalf("inner backslash must keep Enter submit, buffer = %q", got)
	}
}

// EOF: "editor_semantics_test.go"
