// File: "footer_test.go"

package tui

import (
	"os"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
)

func renderColoredSession(t *testing.T, themeName string) string {
	t.Helper()
	th, ok := LookupTheme(themeName)
	if !ok {
		t.Fatalf("theme %q not found", themeName)
	}
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "m", themeName: themeName, theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp"}, colors: true,
	}
	s.renderRawAt(f, nil, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

// TestFooterSemanticColors verifies the footer uses multiple semantic theme
// colors (not one flat footer color) while keeping plain output unchanged.
func TestFooterSemanticColors(t *testing.T) {
	th, _ := LookupTheme("dark")
	colored := renderColoredSession(t, "dark")
	for _, code := range []string{
		"38;5;244;38;5;39;1m", // dir value -> header
		"38;5;244;38;5;78m",   // git/rules values -> success
		"38;5;244;38;5;45;1m", // model value -> prompt
		"38;5;244;38;5;214m",  // sess/mode values -> accent
	} {
		if !strings.Contains(colored, code) {
			t.Errorf("footer missing semantic color %q", code)
		}
	}
	// The two editor rules are highlighted with the theme Rule color.
	rule := strings.Repeat("─", 80)
	if !strings.Contains(colored, "\x1b["+th.Rule+"m"+rule+"\x1b[0m") {
		t.Errorf("editor rules not painted with theme rule color %q", th.Rule)
	}
	// Every built-in theme has an explicit rule color distinct from muted.
	for _, name := range BuiltinThemeNames {
		th, ok := LookupTheme(name)
		if !ok {
			t.Errorf("theme %s missing", name)
			continue
		}
		if strings.TrimSpace(th.Rule) == "" {
			t.Errorf("%s has empty rule color", name)
		}
		if th.Rule == th.Muted {
			t.Errorf("%s rule color equals muted", name)
		}
	}
}

// TestCompactFooterColored checks small-terminal footer styling stays within
// width and keeps the semantic colors.
func TestCompactFooterColored(t *testing.T) {
	th, _ := LookupTheme("dark")
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s := &session{
		out: f, mode: core.PermissionChat, modelRef: "local/m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/project"}, colors: true,
	}
	s.renderRawAt(f, nil, 40, 10)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	if !strings.Contains(text, "38;5;39;1m") || !strings.Contains(text, "38;5;45;1m") {
		t.Errorf("compact footer lacks semantic colors: %q", text)
	}
}

func TestFooterHidesModelUntilSetupComplete(t *testing.T) {
	th, _ := LookupTheme("dark")
	s := &session{
		mode: core.PermissionChat, modelRef: "cloud/model",
		setupIncomplete: true, theme: th, opts: Options{WorkDir: "/tmp/project"},
	}
	full := strings.Join(s.fullFooterLines(200), "\n")
	if !strings.Contains(full, "/tmp/project not configured 0.0%/128K") || strings.Contains(full, "cloud/model") {
		t.Errorf("incomplete setup footer must not show built-in model: %q", full)
	}
	compact := s.compactFooterLine(120, 24)
	if !strings.Contains(compact, "/tmp/project not configured chat") || strings.Contains(compact, "cloud/model") {
		t.Errorf("incomplete compact footer must not show built-in model: %q", compact)
	}
	s.setupIncomplete = false
	full = strings.Join(s.fullFooterLines(200), "\n")
	if !strings.Contains(full, "/tmp/project cloud/model 0.0%/128K") {
		t.Errorf("configured footer missing model: %q", full)
	}
	if strings.Contains(full, "model:") || strings.Contains(full, "ctx:") || strings.Contains(full, "dir:") {
		t.Errorf("configured footer still has removed labels: %q", full)
	}
}

func TestBusyFooterShowsSessionCostOnLine2Only(t *testing.T) {
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m": {InputCost: 1, OutputCost: 2, Currency: "USD", ContextWindow: 128000},
		}},
	}
	cfg.DefaultModel = "p/m"
	s := &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: th,
		opts: Options{WorkDir: "/tmp/project"}, busy: true,
		usage:      core.Usage{CostKnown: true, Cost: 0.0123, Currency: "USD"},
		iterRXToks: 1500, iterTXToks: 2000, iterRXBytes: 1048576, iterTXBytes: 1536,
	}
	base := "/tmp/project p/m 0.0%/128K"
	costSeg := " $0.0173"
	lines := s.fullFooterLines(200)
	if len(lines) != 2 {
		t.Fatalf("busy full footer lines = %d, want 2: %q", len(lines), lines)
	}
	// Line 1 never carries the cost (REQ-TUI-029, D-243).
	if lines[0] != base {
		t.Errorf("busy footer line 1 = %q, want %q (no cost)", lines[0], base)
	}
	// Line 2 carries the live session cost before [Esc abort].
	if !strings.Contains(lines[1], "Working") || !strings.Contains(lines[1], "$0.0173") || strings.Contains(lines[1], "cost:") {
		t.Errorf("busy footer line 2 must show Working with live session cost: %q", lines[1])
	}
	if strings.Index(lines[1], "$0.0173") > strings.Index(lines[1], "[Esc abort]") {
		t.Errorf("busy cost must precede [Esc abort]: %q", lines[1])
	}
	// Fit-or-drop on line 2: the cost drops when the line cannot fit it,
	// never wraps or truncates. The fit check in fullFooterLines compares
	// the segments without the trailing abort hint.
	busyNoCostNoAbort := strings.Replace(strings.Replace(lines[1], costSeg, "", 1), " [Esc abort]", "", 1)
	lines = s.fullFooterLines(markdown.VisibleWidth(busyNoCostNoAbort))
	if len(lines) < 2 || lines[0] != base || strings.Contains(lines[1], "$0.0173") {
		t.Errorf("fit-width busy footer must drop cost from line 2: lines=%q", lines)
	}
	// At the exact width where the cost fits it is still shown.
	lines = s.fullFooterLines(markdown.VisibleWidth(busyNoCostNoAbort) + markdown.VisibleWidth(costSeg))
	if len(lines) < 2 || lines[0] != base || !strings.Contains(lines[1], "$0.0173") {
		t.Errorf("exact-width busy footer must keep cost on line 2: lines=%q", lines)
	}
	// When idle, line 1 stays model-only and cost remains on footer line 2.
	s.busy = false
	lines = s.fullFooterLines(200)
	if len(lines) != 2 || lines[0] != base {
		t.Errorf("idle footer line 1 = %q, want %q (lines=%q)", lines[0], base, lines)
	}
	if !strings.Contains(lines[1], " $0.0123 ") {
		t.Errorf("idle footer line 2 missing bare cost: %q", lines[1])
	}
	if strings.Contains(lines[1], "cost:") {
		t.Errorf("idle footer line 2 still uses cost: label: %q", lines[1])
	}
	// Without a configured tariff there is no cost field while busy.
	s.busy = true
	s.cfg = config.Default()
	lines = s.fullFooterLines(200)
	if strings.Contains(strings.Join(lines, "\n"), "$0.0173") || strings.Contains(strings.Join(lines, "\n"), "cost:") {
		t.Errorf("busy footer showed cost without tariff: %q", lines)
	}
	// Compact layout keeps its single-line Working status (no model/cost line).
	compact := s.compactFooterLines(80, 24)[0]
	if strings.Contains(compact, "model:") || strings.Contains(compact, "cost:") || strings.Contains(compact, "$0.0173") {
		t.Errorf("compact busy footer must not append model/cost: %q", compact)
	}
}

// TestFooterCtxAlwaysVisibleAndUnified checks that the bare context fill
// (<used>%/<total>) is on footer line 1 right after the model in every footer
// state (input, busy, picker, approval, redaction) and is appended in compact
// footer states.
func TestFooterCtxAlwaysVisibleAndUnified(t *testing.T) {
	th, _ := LookupTheme("dark")
	newSession := func() *session {
		s := &session{
			cfg: config.Default(), mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: th,
			redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/project"},
		}
		s.history = []llm.Message{{Role: "user", Content: strings.Repeat("x", 400)}}
		return s
	}
	ctxWant := " 0.1%/128K"
	states := []struct {
		name  string
		apply func(*session)
	}{
		{"input", func(s *session) {}},
		{"busy", func(s *session) { s.busy = true }},
		{"picker", func(s *session) { s.picker = "model" }},
		{"pendingApproval", func(s *session) { s.pendingApproval = &approvalCall{req: core.ApprovalRequest{Tool: "bash"}} }},
		{"pendingRedaction", func(s *session) { s.pendingRedaction = &redactionCall{} }},
	}
	for _, st := range states {
		s := newSession()
		st.apply(s)
		lines := s.fullFooterLines(200)
		if len(lines) < 1 || !strings.Contains(lines[0], "p/m"+ctxWant) || strings.Contains(lines[0], "ctx:") {
			t.Errorf("%s: footer line 1 missing unified bare ctx after model: %q", st.name, lines)
		}
		compact := s.compactFooterLines(120, 24)[0]
		if !strings.Contains(compact, "0.1%/128K") || strings.Contains(compact, "ctx:") {
			t.Errorf("%s: compact footer missing bare ctx: %q", st.name, compact)
		}
		// Narrow compact footer drops ctx (fit-or-drop), never overflows.
		if got := s.compactFooterLines(40, 10)[0]; markdown.VisibleWidth(got) > 40 {
			t.Errorf("%s: compact footer exceeds cols: %q", st.name, got)
		}
	}
}

// TestBusyFooterUsageLabelsUseMutedColor pins REQ-TUI-004/SPEC-T §2.1.6:
// footer labels (↑, ↓, tx:, rx:) are muted and values are text in both idle
// and busy modes (full and compact footers).
func TestBusyFooterUsageLabelsUseMutedColor(t *testing.T) {
	th, _ := LookupTheme("dark")
	newSession := func(busy bool) *session {
		return &session{
			cfg: config.Default(), mode: core.PermissionChat, modelRef: "p/m",
			themeName: "dark", theme: th, colors: true,
			opts: Options{WorkDir: "/tmp/w"}, busy: busy,
			usage: core.Usage{
				InputTokens: 2000, OutputTokens: 1500,
				RequestBytes: 1536, ResponseBytes: 700,
			},
		}
	}
	muted := "\x1b[" + th.Muted + ";" + th.Muted + "m"
	text := "\x1b[" + th.Muted + ";" + th.Text + "m"
	wants := []string{
		muted + " ↑" + text + "2K",
		muted + " ↓" + text + "1.5K",
		muted + " tx:" + text + "1.50K",
		muted + " rx:" + text + "700B",
	}
	check := func(name, line string, wants []string) {
		t.Helper()
		for _, want := range wants {
			if !strings.Contains(line, want) {
				t.Errorf("%s: missing muted-label/text-value %q in %q", name, want, line)
			}
		}
	}
	idle := newSession(false).fullFooterLines(200)
	if len(idle) < 2 {
		t.Fatalf("idle full footer lines = %d, want 2", len(idle))
	}
	check("idle full", idle[1], wants)
	busy := newSession(true).fullFooterLines(200)
	if len(busy) < 2 {
		t.Fatalf("busy full footer lines = %d, want 2", len(busy))
	}
	check("busy full", busy[1], wants)
	compact := newSession(true).compactFooterLines(80, 24)
	if len(compact) != 1 {
		t.Fatalf("busy compact footer lines = %d, want 1", len(compact))
	}
	// Compact busy shows only ↑/↓ tokens (SPEC-T §2.1.6), not tx:/rx:.
	check("busy compact", compact[0], wants[:2])
}

// EOF: "footer_test.go"

func TestBusyCostUpdatesFromUsageEventsAndStreamEstimate(t *testing.T) {
	th, _ := LookupTheme("dark")
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m": {InputCost: 1, OutputCost: 2, Currency: "USD", ContextWindow: 128000},
		}},
	}
	cfg.DefaultModel = "p/m"
	s := &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: th,
		opts: Options{WorkDir: "/tmp/project"}, busy: true,
		usage:      core.Usage{CostKnown: true, Cost: 0.01, Currency: "USD"},
		iterTXToks: 1000, iterRXToks: 500,
	}
	// Before exact usage arrives, the streaming iteration provides a live estimate.
	if got, ok := s.costText(); !ok || got != "$0.0120" {
		t.Fatalf("streaming estimate cost = %q ok=%v, want $0.0120", got, ok)
	}
	// Exact usage event from the current Run replaces the estimate.
	s.handleStreamEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{
		CostKnown: true, Cost: 0.004, Currency: "USD",
		InputTokens: 1000, OutputTokens: 500, TotalTokens: 1500,
	}})
	if got, _ := s.costText(); got != "$0.0140" {
		t.Fatalf("usage event cost = %q, want $0.0140", got)
	}
	if s.liveUsage.TotalTokens != 1500 {
		t.Fatalf("liveUsage = %+v", s.liveUsage)
	}
	// Idle footer after completion uses completed usage, not stale live usage.
	s.busy = false
	s.liveUsage = core.Usage{}
	s.accountUsage(core.Usage{CostKnown: true, Cost: 0.004, Currency: "USD"})
	if got, _ := s.costText(); got != "$0.0140" {
		t.Fatalf("completed cost = %q, want $0.0140", got)
	}
}
