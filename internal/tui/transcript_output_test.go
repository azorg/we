// File: "transcript_output_test.go"

package tui

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/redact"
)

func newTranscriptTestSession(t *testing.T) *session {
	t.Helper()
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.ShowHardwareCursor = true
	return &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: t.TempDir()}, rawMode: true,
	}
}

func renderTestScreen(t *testing.T, s *session, cols, rows int) string {
	t.Helper()
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.out = f
	s.lastFrame = nil
	s.renderRawAt(f, s.editBuffer, cols, rows)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	out := ansiAnyRE.ReplaceAllString(string(data), "")
	out = strings.ReplaceAll(out, "\r\n", "\n")
	return strings.ReplaceAll(out, "\r", "\n")
}

func TestTranscriptOrderThinkingIntermediateFinal(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginUserGroup("solve")
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "plan-one\nplan-two"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "intermediate note"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "intermediate note", HasToolCalls: true})
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "read", Input: `{"path":"note.txt"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "read", Output: "body line", DurationMs: 15})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, Delta: "FINAL-ANSWER"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "FINAL-ANSWER", Final: true})
	joined := strings.Join(s.transcript, "\n")
	order := []string{"You:", "> solve", "Intermediate:", "thinking: plan-one", "intermediate note", "[tool] read (ok)", "body line", "Assistant:", "FINAL-ANSWER"}
	last := -1
	for _, want := range order {
		idx := strings.Index(joined, want)
		if idx < 0 {
			t.Fatalf("transcript missing %q:\n%s", want, joined)
		}
		if idx <= last {
			t.Fatalf("order wrong around %q:\n%s", want, joined)
		}
		last = idx
	}
	if n := strings.Count(joined, "Assistant:"); n != 1 {
		t.Fatalf("Assistant: must label only final answer, count=%d:\n%s", n, joined)
	}
	intIdx := strings.Index(joined, "intermediate note")
	assIdx := strings.Index(joined, "Assistant:")
	if intIdx > assIdx {
		t.Fatalf("intermediate text after Assistant:\n%s", joined)
	}
	// Thinking persists after turn_end and renders preview + expansion hint.
	out := renderTestScreen(t, s, 80, 24)
	if !strings.Contains(out, "thinking: plan-one") {
		t.Fatalf("persisted thinking missing after turn_end:\n%s", out)
	}
}

func TestThinkingHistoryHeadHiddenAndCtrlT(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginUserGroup("think")
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "t1\nt2\nt3\nt4\nt5\nt6"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "", Final: true})
	out := renderTestScreen(t, s, 80, 24)
	if !strings.Contains(out, "thinking: t1") || !strings.Contains(out, "2 more lines (Ctrl+T to expand)") {
		t.Fatalf("thinking head preview missing:\n%s", out)
	}
	if strings.Contains(out, "t6") {
		t.Fatalf("collapsed thinking leaked tail:\n%s", out)
	}
	s.bindings = LoadKeybindings("")
	s.handleKeyName(context.Background(), "ctrl+t", 0, nil)
	out = renderTestScreen(t, s, 80, 24)
	if !strings.Contains(out, "t6") {
		t.Fatalf("Ctrl+T did not expand history thinking:\n%s", out)
	}
	// Explicit hidden mode keeps marker and reveals with Ctrl+T.
	s2 := newTranscriptTestSession(t)
	s2.cfg.Output.Thinking = "hidden"
	s2.beginUserGroup("hide")
	s2.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "secret-thought\nsecond"})
	s2.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "", Final: true})
	out = renderTestScreen(t, s2, 80, 24)
	if !strings.Contains(out, "thinking: hidden (Ctrl+T to show)") || strings.Contains(out, "secret-thought") {
		t.Fatalf("hidden thinking marker/body wrong:\n%s", out)
	}
	s2.bindings = LoadKeybindings("")
	s2.handleKeyName(context.Background(), "ctrl+t", 0, nil)
	out = renderTestScreen(t, s2, 80, 24)
	if !strings.Contains(out, "secret-thought") {
		t.Fatalf("Ctrl+T did not reveal hidden thinking:\n%s", out)
	}
	// Legacy hide-thinking-block behaves like hidden at inherit.
	s3 := newTranscriptTestSession(t)
	s3.cfg.HideThinkingBlock = true
	s3.hideThinking = true
	s3.beginUserGroup("legacy")
	s3.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "legacy-thought"})
	s3.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "", Final: true})
	out = renderTestScreen(t, s3, 80, 24)
	if !strings.Contains(out, "thinking: hidden (Ctrl+T to show)") || strings.Contains(out, "legacy-thought") {
		t.Fatalf("legacy hidden thinking wrong:\n%s", out)
	}
}

func TestPerToolRenderers(t *testing.T) {
	s := newTranscriptTestSession(t)
	output10 := strings.Join([]string{"l1", "l2", "l3", "l4", "l5", "l6", "l7", "l8", "l9", "l10"}, "\n")
	cases := []struct {
		name    string
		e       toolEntry
		want    []string
		notWant []string
	}{
		{"read", toolEntry{Name: "read", Input: `{"path":"a.txt","offset":2,"limit":5}`, Output: output10, Running: false, Duration: 1500 * time.Millisecond}, []string{"[tool] read (ok)", "1.5s", "a.txt offset=2 limit=5", "l1", "... 2 more lines (Ctrl+O to expand)"}, []string{`{"path"`}},
		{"write", toolEntry{Name: "write", Input: `{"path":"out.txt","content":"hello\nworld"}`, Output: "wrote 11 bytes to out.txt", Running: false, Duration: 3 * time.Millisecond}, []string{"[tool] write (ok) 3ms", "out.txt", "hello", "world", "11 bytes"}, []string{`{"path"`}},
		{"edit", toolEntry{Name: "edit", Input: `{"path":"f.txt","old":"old-line","new":"new-line"}`, Output: "edited f.txt", Running: false, Duration: 2 * time.Millisecond}, []string{"[tool] edit (ok)", "f.txt", "--- a/f.txt", "-old-line", "+new-line"}, []string{`{"path"`}},
		{"bash", toolEntry{Name: "bash", Input: `{"command":"echo hi"}`, Output: "hi", Running: false, Duration: 4 * time.Millisecond}, []string{"[tool] bash (ok) 4ms", "echo hi", "hi"}, nil},
		{"bash-error", toolEntry{Name: "bash", Input: `{"command":"false"}`, Output: "exit code 3\nboom", IsError: true, Running: false, Duration: 9 * time.Millisecond}, []string{"[tool] bash (error) 9ms", "exit code 3", "boom"}, nil},
		{"grep", toolEntry{Name: "grep", Input: `{"pattern":"needle","path":"dir"}`, Output: "dir/x:1:needle", Running: false}, []string{"[tool] grep (ok)", "needle in dir"}, nil},
		{"find", toolEntry{Name: "find", Input: `{"pattern":"*.go","path":"pkg"}`, Output: "pkg/a.go", Running: false}, []string{"[tool] find (ok)", "*.go in pkg"}, nil},
		{"ls", toolEntry{Name: "ls", Input: `{"path":"sub"}`, Output: "a.txt", Running: false}, []string{"[tool] ls (ok)", "sub"}, nil},
		{"mcp", toolEntry{Name: "mcp__docs__search", Input: `{"query":"hello"}`, Output: "hit", Running: false}, []string{"[tool] mcp__docs__search (ok)", "hello", "hit"}, []string{`{"query"`}},
		{"agent", toolEntry{Name: "agent", Input: `{"role":"reviewer","prompt":"check code"}`, Output: "ok", Running: false}, []string{"[tool] agent (ok)", "reviewer: check code"}, []string{`{"role"`}},
		{"generic", toolEntry{Name: "custom", Input: `{"a":1,"b":"line1\nline2"}`, Output: "done", Running: false}, []string{"[tool] custom (ok)", `{"a":1,"b":"line1\nline2"}`, "done"}, nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got := strings.Join(s.renderToolEntry(tc.e), "\n")
			for _, want := range tc.want {
				if !strings.Contains(got, want) {
					t.Errorf("tool output missing %q:\n%s", want, got)
				}
			}
			for _, nw := range tc.notWant {
				if strings.Contains(got, nw) {
					t.Errorf("tool output leaked %q:\n%s", nw, got)
				}
			}
		})
	}
	// Hidden tools keep header/status; errors remain visible with cause.
	s.cfg.Output.Tools = "hidden"
	okLines := strings.Join(s.renderToolEntry(toolEntry{Name: "bash", Input: `{"command":"echo hi"}`, Output: "hi", Running: false}), "\n")
	if strings.Contains(okLines, "\n  hi") {
		t.Errorf("hidden tool body leaked:\n%s", okLines)
	}
	if !strings.Contains(okLines, "[tool] bash (ok)") {
		t.Errorf("hidden tool header missing:\n%s", okLines)
	}
	errLines := strings.Join(s.renderToolEntry(toolEntry{Name: "bash", Input: `{"command":"false"}`, Output: "exit code 7\nboom", IsError: true, Running: false}), "\n")
	if !strings.Contains(errLines, "(error)") || !strings.Contains(errLines, "exit code 7") || !strings.Contains(errLines, "boom") {
		t.Errorf("hidden tool error missing cause:\n%s", errLines)
	}
}

func TestDurationFormatHumanReadable(t *testing.T) {
	cases := map[time.Duration]string{
		0:                       "0ms",
		999 * time.Millisecond:  "999ms",
		1500 * time.Millisecond: "1.5s",
		65 * time.Second:        "1m 05s",
	}
	for d, want := range cases {
		if got := formatDuration(d); got != want {
			t.Errorf("formatDuration(%v)=%q, want %q", d, got, want)
		}
	}
}

func TestOutputPolicyLevelsAndExpandAll(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginUserGroup("policy")
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "a\nb\nc\nd\ne\nf"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "", Final: true})
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"seq 12"}`})
	body := strings.Join([]string{"1", "2", "3", "4", "5", "6", "7", "8", "9", "10", "11", "12"}, "\n")
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: body, DurationMs: 20})

	s.cfg.Output.Level = "normal"
	out := renderTestScreen(t, s, 80, 40)
	if !strings.Contains(out, "e more lines") && !strings.Contains(out, "2 more lines (Ctrl+T") {
		t.Errorf("normal thinking head hint missing:\n%s", out)
	}
	if strings.Contains(out, "a\nb\nc\nd\ne\nf") || !strings.Contains(out, "... 4 more lines (Ctrl+O to expand)") {
		t.Errorf("normal tool head preview wrong:\n%s", out)
	}
	s.cfg.Output.Level = "quiet"
	out = renderTestScreen(t, s, 80, 40)
	if strings.Contains(out, "thinking: a") || !strings.Contains(out, "thinking: hidden (Ctrl+T to show)") {
		t.Errorf("quiet thinking not hidden marker:\n%s", out)
	}
	if strings.Contains(out, "  1\n") || !strings.Contains(out, "[tool] bash (ok)") {
		t.Errorf("quiet tool body should be hidden:\n%s", out)
	}
	s.cfg.Output.Level = "verbose"
	out = renderTestScreen(t, s, 80, 40)
	if !strings.Contains(out, "  f") {
		t.Errorf("verbose thinking head (12) should include f:\n%s", out)
	}
	if !strings.Contains(out, "  12") {
		t.Errorf("verbose tool head (20) should include 12:\n%s", out)
	}
	s.cfg.Output.Level = "debug"
	out = renderTestScreen(t, s, 80, 40)
	if !strings.Contains(out, "  f") || !strings.Contains(out, "  12") {
		t.Errorf("debug should show full bodies:\n%s", out)
	}
	s.cfg.Output.Level = "normal"
	s.cfg.Output.ExpandAll = true
	out = renderTestScreen(t, s, 80, 40)
	if !strings.Contains(out, "  f") || !strings.Contains(out, "  12") {
		t.Errorf("expand-all did not expand blocks:\n%s", out)
	}
}

func TestOutputTimingsModes(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.beginUserGroup("time")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"true"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: "", DurationMs: 42})
	out := strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if !strings.Contains(out, "42ms") {
		t.Fatalf("default steps+tools must show tool duration: %s", out)
	}
	s.cfg.Output.Timings = "off"
	out = strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if strings.Contains(out, "42ms") {
		t.Fatalf("timings off showed duration: %s", out)
	}
	s.cfg.Output.Timings = "steps"
	s.cfg.Output.Level = "verbose"
	out = strings.Join(s.renderToolEntry(s.toolEntries[0]), "\n")
	if strings.Contains(out, "42ms") {
		t.Fatalf("timings steps showed tool duration: %s", out)
	}
	s.cfg.Output.Timings = "full"
	if !s.timingsShowSteps() {
		t.Fatalf("timings full must enable per-step lines")
	}
}

func TestRegularAppendOnlyFullHistory(t *testing.T) {
	s := newTranscriptTestSession(t)
	s.regularMode = true
	for i := 0; i < 40; i++ {
		s.say("line-" + itoa3(i))
	}
	s.beginUserGroup("long")
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, Tool: "bash", Input: `{"command":"seq 12"}`})
	body := strings.Join([]string{"b1", "b2", "b3", "b4", "b5", "b6", "b7", "b8", "b9", "b10", "b11", "b12"}, "\n")
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, Tool: "bash", Output: body, DurationMs: 5})
	f, err := os.CreateTemp(t.TempDir(), "regular-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.out = f
	s.renderRawAt(f, nil, 80, 24)
	first, _ := os.ReadFile(f.Name())
	firstText := ansiAnyRE.ReplaceAllString(string(first), "")
	for i := 0; i < 40; i++ {
		if !strings.Contains(firstText, "line-"+itoa3(i)) {
			t.Fatalf("regular history missing line-%03d:\n%s", i, firstText)
		}
	}
	if strings.Contains(firstText, "more lines (Ctrl+O") || !strings.Contains(firstText, "  b12") {
		t.Fatalf("regular tool body must be complete:\n%s", firstText)
	}
	if strings.Contains(firstText, strings.Repeat("─", 80)) {
		t.Fatalf("regular mode must not draw fullscreen rules")
	}
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.say("new-line-after")
	s.renderRawAt(f, nil, 80, 24)
	second, _ := os.ReadFile(f.Name())
	secondText := ansiAnyRE.ReplaceAllString(string(second), "")
	if !strings.Contains(secondText, "new-line-after") {
		t.Fatalf("regular append missing new line:\n%s", secondText)
	}
	if strings.Contains(secondText, "line-000") {
		t.Fatalf("regular append reprinted old history:\n%s", secondText)
	}
	// quiet/hidden keeps marker without body in regular.
	s.cfg.Output.Level = "quiet"
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, Delta: "quiet-thought\nline2"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, Delta: "", Final: true})
	if err := f.Truncate(0); err != nil {
		t.Fatal(err)
	}
	if _, err := f.Seek(0, 0); err != nil {
		t.Fatal(err)
	}
	s.renderRawAt(f, nil, 80, 24)
	third, _ := os.ReadFile(f.Name())
	thirdText := ansiAnyRE.ReplaceAllString(string(third), "")
	if !strings.Contains(thirdText, "thinking: hidden (Ctrl+T to show)") || strings.Contains(thirdText, "quiet-thought") {
		t.Fatalf("regular quiet thinking wrong:\n%s", thirdText)
	}
}

// EOF: "transcript_output_test.go"
