// File: "editor_boundary_test.go"

package tui

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"slices"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestEditorKillsYankCycleAndUndoRedo(t *testing.T) {
	s := &session{editBuffer: []rune("one two\n界 e\u0301!"), cursor: 4}
	check := func(want string, cursor int, kill string) {
		t.Helper()
		if got := string(s.editBuffer); got != want || s.cursor != cursor || s.yank != kill {
			t.Fatalf("editor = (%q, %d, %q), want (%q, %d, %q)", got, s.cursor, s.yank, want, cursor, kill)
		}
	}
	s.deleteWordBack()
	check("two\n界 e\u0301!", 0, "one ")
	s.deleteToStart()
	s.deleteBack()
	s.deleteWordBack()
	check("two\n界 e\u0301!", 0, "one ")
	if len(s.undoStack) != 1 || !slices.Equal(s.killRing, []string{"one "}) {
		t.Fatalf("noop changed undo or kill ring: %v / %q", s.undoStack, s.killRing)
	}
	s.deleteWordForward()
	check("\n界 e\u0301!", 0, "two")
	s.deleteToEnd()
	check("\n界 e\u0301!", 0, "two")
	s.cursor = 3
	s.deleteForward()
	check("\n界 !", 3, "e\u0301")
	s.deleteToStart()
	check("\n!", 1, "界 ")
	s.deleteToEnd()
	s.deleteForward()
	s.deleteWordForward()
	check("\n", 1, "!")
	if want := []string{"one ", "two", "e\u0301", "界 ", "!"}; !slices.Equal(s.killRing, want) {
		t.Fatalf("kill ring = %q, want %q", s.killRing, want)
	}
	for _, want := range []struct {
		text, kill string
		cursor     int
	}{
		{"\n!", "!", 2}, {"\n界 ", "界 ", 3}, {"\ne\u0301", "e\u0301", 3},
		{"\ntwo", "two", 4}, {"\none ", "one ", 5}, {"\n!", "!", 2},
	} {
		s.yankFromRing()
		check(want.text, want.cursor, want.kill)
	}
	if !s.undoEdit() || s.yankActive {
		t.Fatal("undo did not reset yank cycling")
	}
	check("\none ", 5, "!")
	if !s.redoEdit() || s.redoEdit() {
		t.Fatal("redo did not restore the edit exactly once")
	}
	check("\n!", 2, "!")
}

func TestExternalEditorCommandPrecedence(t *testing.T) {
	t.Setenv("VISUAL", " visual --visual ")
	t.Setenv("EDITOR", " editor --editor ")
	check := func(override string, want []string, wantExplicit bool) {
		t.Helper()
		got, explicit, err := externalEditorCommandWith(override)
		if err != nil || explicit != wantExplicit || !slices.Equal(got, want) {
			t.Errorf("externalEditorCommandWith(%q) = %q, %t, %v; want %q, %t, nil", override, got, explicit, err, want, wantExplicit)
		}
	}
	check(" configured --override ", []string{"configured", "--override"}, true)
	check(" ", []string{"visual", "--visual"}, true)
	t.Setenv("VISUAL", "")
	check("", []string{"editor", "--editor"}, true)
	t.Setenv("EDITOR", "")
	check("", []string{"vi"}, false)
	if err := (&session{}).editExternally(); boundaryErrorText(err) != "no terminal available (set $VISUAL or $EDITOR)" {
		t.Errorf("implicit editor without terminal = %v", err)
	}
}

func TestExternalEditorRestoresTerminalAndKeepsDraftOnFailure(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("fixture uses a POSIX executable script")
	}
	// PATH points only at the fixture, so no user editor or shell startup is run.
	dir := t.TempDir()
	t.Setenv("PATH", dir)
	for _, tc := range []struct {
		name, script, want string
		cursor, exit       int
	}{
		{"success", "printf 'α\\r\\nb\\rc' > \"$1\"", "α\nb\nc", 5, 0},
		{"failure", "printf 'discard me' > \"$1\"; exit 7", "draft", 2, 7},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(filepath.Join(dir, "fixture-editor"), []byte("#!/bin/sh\nIFS= read -r draft < \"$1\"\n[ \"$draft\" = draft ] || exit 9\n"+tc.script+"\n"), 0o700); err != nil {
				t.Fatal(err)
			}
			out, err := os.CreateTemp(t.TempDir(), "tty-*")
			if err != nil {
				t.Fatal(err)
			}
			defer func() { _ = out.Close() }()
			restored := 0
			s := &session{
				cfg: config.Config{ExternalEditor: "fixture-editor"}, editBuffer: []rune("draft"), cursor: 2,
				rawMode: true, mouse: true, rawOut: out, restoreTerminal: func() { restored++ },
				lastFrame: []string{"stale"}, lastFrameCols: 80, lastFrameRows: 24,
				completionKey: "old", completionDismissed: true, yankActive: true,
			}
			err = s.editExternally()
			var exitErr *exec.ExitError
			if tc.exit == 0 && err != nil || tc.exit != 0 && (!errors.As(err, &exitErr) || exitErr.ExitCode() != tc.exit) {
				t.Errorf("external editor error = %v, want exit %d", err, tc.exit)
			}
			if got := string(s.editBuffer); got != tc.want || s.cursor != tc.cursor {
				t.Errorf("editor = %q at %d, want %q at %d", got, s.cursor, tc.want, tc.cursor)
			}
			if restored != 1 || s.lastFrame != nil || s.lastFrameCols != 0 || s.lastFrameRows != 0 {
				t.Error("terminal or differential frame was not reset after returning from the editor")
			}
			got, err := os.ReadFile(out.Name())
			want := "\x1b[?2004l\x1b[?1006l\x1b[?1000l\x1b[?25h\x1b[?1049l\x1b[?1049h\x1b[?25h\x1b[?2004h\x1b[?1000h\x1b[?1006h"
			if err != nil || string(got) != want {
				t.Errorf("terminal transitions = %q, %v; want %q", got, err, want)
			}
			if tc.exit == 0 {
				if s.completionKey != "" || s.completionDismissed || s.yankActive || !s.undoEdit() || string(s.editBuffer) != "draft" || s.cursor != 2 {
					t.Error("successful edit did not reset completions/yank or preserve the draft for undo")
				}
			} else if s.completionKey != "old" || !s.completionDismissed || !s.yankActive || s.undoEdit() {
				t.Error("failed edit changed editor interaction state or added an undo entry")
			}
		})
	}
}

// EOF: "editor_boundary_test.go"
