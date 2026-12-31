// File: "subagent_test.go"

package tui

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/bytesize"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
)

func newSubagentTestSession(t *testing.T) *session {
	t.Helper()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	th, ok := LookupTheme("dark")
	if !ok {
		t.Fatal("dark theme missing")
	}
	cfg := config.Default()
	return &session{
		cfg: cfg, mode: core.PermissionChat, modelRef: "p/m", themeName: "dark", theme: th,
		redaction: redact.NewDefault(), opts: Options{WorkDir: "/tmp/project"},
		bindings: LoadKeybindings(""), rawMode: true, rawReader: bufio.NewReader(strings.NewReader("")),
	}
}

func startSubagent(t *testing.T, s *session, info core.SubagentInfo) {
	t.Helper()
	if info.Status == "" {
		info.Status = "running"
	}
	if info.Role == "" {
		info.Role = "helper"
	}
	if info.Model == "" {
		info.Model = "p/m"
	}
	if info.MaxSteps == 0 {
		info.MaxSteps = 10
	}
	if info.Depth == 0 {
		info.Depth = 1
	}
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentStart, AgentID: info.ID, AgentRole: info.Role, Subagent: &info,
	})
}

func TestFooterSubagentBadgeBusyInputAndFit(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: "s2",
		Subagent: &core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", Depth: 1, Status: "done", MaxSteps: 10},
	})
	s.busy = true
	lines := s.fullFooterLines(200)
	if len(lines) != 2 {
		t.Fatalf("busy footer lines = %d, want 2: %q", len(lines), lines)
	}
	if !strings.Contains(lines[1], " sub:1/2") || strings.Index(lines[1], "sub:1/2") > strings.Index(lines[1], "[Esc abort]") {
		t.Errorf("busy footer badge missing or misplaced: %q", lines[1])
	}
	// Running > 0 uses the accent color for the badge value.
	s.colors = true
	th, _ := LookupTheme("dark")
	coloredBusy := s.fullFooterLines(200)[1]
	if !strings.Contains(coloredBusy, th.Accent+"m1/2") {
		t.Errorf("busy badge value is not accent-colored: %q", coloredBusy)
	}
	s.colors = false

	s.busy = false
	lines = s.fullFooterLines(200)
	if !strings.Contains(lines[1], "perm:0 sub:2") {
		t.Errorf("input footer badge missing after perm: %q", lines[1])
	}
	if strings.Contains(strings.Join(lines, "\n"), "sub:2/2") {
		t.Errorf("input footer must show total only: %q", lines)
	}

	// Without subagents the badge is absent (zero noise).
	empty := newSubagentTestSession(t)
	empty.busy = true
	if strings.Contains(strings.Join(empty.fullFooterLines(200), "\n"), "sub:") {
		t.Errorf("footer shows sub: without subagents")
	}
	empty.busy = false
	if strings.Contains(strings.Join(empty.fullFooterLines(200), "\n"), "sub:") {
		t.Errorf("idle footer shows sub: without subagents")
	}

	// Fit-or-drop: base line fits exactly, badge would overflow -> omitted.
	noBadge := newSubagentTestSession(t)
	noBadge.busy = true
	baseBusyLine := strings.Split(strings.Join(noBadge.fullFooterLines(200), "\n"), "\n")[1]
	widthBusy := markdown.VisibleWidth(baseBusyLine)
	full := s.fullFooterLines(widthBusy)
	if strings.Contains(strings.Join(full, "\n"), "sub:") {
		t.Errorf("busy badge did not drop at exact base width %d: %q", widthBusy, full)
	}
	noBadge.busy = false
	baseInputLine := strings.Split(strings.Join(noBadge.fullFooterLines(200), "\n"), "\n")[1]
	widthInput := markdown.VisibleWidth(baseInputLine)
	full = s.fullFooterLines(widthInput)
	if strings.Contains(strings.Join(full, "\n"), "sub:") {
		t.Errorf("input badge did not drop at exact base width %d: %q", widthInput, full)
	}

	// Compact footer omits the badge.
	s.busy = true
	if strings.Contains(s.compactFooterLines(40, 10)[0], "sub:") {
		t.Errorf("compact footer must omit sub: badge")
	}
}

func TestSubagentResetOnNewTurn(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1"})
	s.observing = "s1"
	called := false
	s.opts.Executor = func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, ref string, approver core.Approver, onEvent func(core.Event)) (core.Result, error) {
		called = true
		return core.Result{Text: "ok"}, nil
	}
	s.runPrompt(context.Background(), "new prompt")
	if !called {
		t.Fatal("executor not called")
	}
	if len(s.subagentOrder) != 0 || s.observing != "" || s.subagents != nil {
		t.Errorf("new main turn did not reset subagents: order=%v observing=%q", s.subagentOrder, s.observing)
	}
}

func TestSubagentTabBarAndObservationFooter(t *testing.T) {
	s := newSubagentTestSession(t)
	now := time.Now()
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 2, MaxSteps: 5, Depth: 1})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", Depth: 1})
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: "s2",
		Subagent: &core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", Depth: 1, Status: "done", Step: 4, MaxSteps: 5},
	})
	st1 := s.subagentByID("s1")
	st1.startedAt = now.Add(-65 * time.Second)
	st1.usage = core.Usage{InputTokens: 1234, OutputTokens: 567, RequestBytes: 2048, ResponseBytes: 1024, Cost: 0.0012, CostKnown: true, Currency: "USD"}
	st1.tps.samples = []tokenRateSample{{at: now.Add(-2 * time.Second), tokens: 20}}

	line, zones := s.buildSubagentTabBar(200)
	if line != "1 main | 2 s1 helper ● | 3 s2 reviewer ✓" {
		t.Errorf("tab bar = %q", line)
	}
	if len(zones) != 3 || zones[0].ID != "" || zones[1].ID != "s1" || zones[2].ID != "s2" {
		t.Errorf("tab hit zones = %+v", zones)
	}
	s.selectSubagentTab("s1")
	if s.observing != "s1" {
		t.Fatalf("observing = %q", s.observing)
	}
	line, _ = s.buildSubagentTabBar(200)
	if line != "1 main | 2 s1 helper ● | 3 s2 reviewer ✓" {
		t.Errorf("tab bar after select = %q", line)
	}
	// Active tab is accent+bold in colored mode.
	s.colors = true
	th, _ := LookupTheme("dark")
	colored, _ := s.buildSubagentTabBar(200)
	if !strings.Contains(colored, joinSGR(th.Accent, "1")+"m2 s1 helper") {
		t.Errorf("active tab is not accent+bold: %q", colored)
	}
	s.colors = false

	// Narrow tab bar keeps active and neighbors, collapses the rest, <= cols.
	narrow, nz := s.buildSubagentTabBar(24)
	if markdown.VisibleWidth(narrow) > 24 {
		t.Errorf("narrow tab bar width %d > 24: %q", markdown.VisibleWidth(narrow), narrow)
	}
	if !strings.Contains(narrow, "s1 helper") {
		t.Errorf("narrow tab bar lost active tab: %q", narrow)
	}
	for _, z := range nz {
		if z.Col+z.Width-1 > 24 {
			t.Errorf("tab hit zone exceeds width: %+v", z)
		}
	}

	// Full observation footer line 1 has the fixed order and all fields; the
	// bare model and context follow role and are always present (REQ-TUI-032).
	line1 := s.fullObservationFooterLine1(st1, 200)
	want1 := "sub:s1 role:helper p/m 0.0%/128K status:running step:2/5 time:1:05"
	if line1 != want1 {
		t.Errorf("observation footer line1 = %q, want %q", line1, want1)
	}
	// Dropping order time -> step -> role; sub/model/context/status stay.
	baseNoExtra := "sub:s1 p/m 0.0%/128K status:running"
	if got := s.fullObservationFooterLine1(st1, markdown.VisibleWidth(baseNoExtra)); got != baseNoExtra {
		t.Errorf("observation footer line1 drop-all = %q, want %q", got, baseNoExtra)
	}
	withoutTime := "sub:s1 role:helper p/m 0.0%/128K status:running step:2/5"
	if got := s.fullObservationFooterLine1(st1, markdown.VisibleWidth(withoutTime)); got != withoutTime {
		t.Errorf("observation footer line1 drop-time = %q, want %q", got, withoutTime)
	}

	line2 := s.fullObservationFooterLine2(st1, 200)
	for _, want := range []string{
		"↑1.2K", "↓567", "tx:" + bytesize.Format(2048), "rx:" + bytesize.Format(1024),
		"tok/s", "$0.0012", "read-only Esc:back Tab:next Alt+W:close",
	} {
		if !strings.Contains(line2, want) {
			t.Errorf("observation footer line2 missing %q: %q", want, line2)
		}
	}
	idx := func(sub string) int { return strings.Index(line2, sub) }
	// Metric order matches the main footer and picker (SPEC-T §2.1.9):
	// tok/s first, then ↑ input, ↓ output, TX, RX, cost.
	if idx("tok/s") >= idx("↑1.2K") || idx("↑1.2K") >= idx("↓567") ||
		idx("↓567") >= idx("tx:") || idx("tx:") >= idx("rx:") ||
		idx("rx:") >= idx("$0.0012") || idx("$0.0012") >= idx("read-only") {
		t.Errorf("observation footer line2 field order wrong: %q", line2)
	}
	if strings.Contains(line2, "cost:") {
		t.Errorf("observation footer line2 still uses cost: label: %q", line2)
	}
	// Narrow full footer drops optional tail fields but keeps the hint.
	hint := " read-only Esc:back Tab:next Alt+W:close"
	minWithTokens := "↑1.2K ↓567" + hint
	if got := s.fullObservationFooterLine2(st1, markdown.VisibleWidth(minWithTokens)); got != minWithTokens {
		t.Errorf("narrow observation line2 = %q, want %q", got, minWithTokens)
	}
	// Compact footer keeps identity, the subagent context and the ordered
	// metrics (tok/s, ↑ input, ↓ output), drops metrics from the tail by
	// width, never shows the hint.
	compact := s.observationFooterLines(80, 20)
	if len(compact) != 1 || !strings.Contains(compact[0], "sub:s1 helper running 0.0%/128K") {
		t.Errorf("compact observation footer = %q", compact)
	}
	if strings.Contains(compact[0], "ctx:") {
		t.Errorf("compact observation footer still uses ctx: label: %q", compact[0])
	}
	if strings.Contains(compact[0], "read-only") || !strings.Contains(compact[0], "tok/s") ||
		!strings.Contains(compact[0], "↑1.2K") || !strings.Contains(compact[0], "↓567") {
		t.Errorf("compact observation footer content wrong: %q", compact[0])
	}
	compactNarrow := s.compactObservationFooterLine(st1, markdown.VisibleWidth("sub:s1 helper running 0.0%/128K 10.0tok/s"))
	if compactNarrow != "sub:s1 helper running 0.0%/128K 10.0tok/s" {
		t.Errorf("compact drop tokens = %q", compactNarrow)
	}
	compactTiny := s.compactObservationFooterLine(st1, markdown.VisibleWidth("sub:s1 helper running 0.0%/128K"))
	if compactTiny != "sub:s1 helper running 0.0%/128K" {
		t.Errorf("compact drop all metrics = %q", compactTiny)
	}
	// Finished subagent: status/time final and no rate.
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: "s1",
		Subagent: &core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Depth: 1, Status: "done", Step: 3, MaxSteps: 5, Usage: st1.usage},
	})
	st1.finishedAt = st1.startedAt.Add(70 * time.Second)
	line1 = s.fullObservationFooterLine1(st1, 200)
	if !strings.Contains(line1, "status:done") || !strings.Contains(line1, "time:1:10") {
		t.Errorf("finished observation line1 = %q", line1)
	}
	line2 = s.fullObservationFooterLine2(st1, 200)
	if strings.Contains(line2, "tok/s") {
		t.Errorf("finished observation line2 still shows rate: %q", line2)
	}
}

func TestMetricOrderUniformAcrossFootersAndPicker(t *testing.T) {
	s := newSubagentTestSession(t)
	now := time.Now()
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 1, MaxSteps: 5, Depth: 1})
	st := s.subagentByID("s1")
	st.usage = core.Usage{InputTokens: 1234, OutputTokens: 567, RequestBytes: 2048, ResponseBytes: 1024, Cost: 0.0012, CostKnown: true, Currency: "USD"}
	st.tps.samples = []tokenRateSample{{at: now.Add(-2 * time.Second), tokens: 20}}

	assertOrder := func(name, text string, fields []string) {
		t.Helper()
		prev := -1
		for _, f := range fields {
			at := strings.Index(text, f)
			if at < 0 {
				t.Fatalf("%s missing %q: %q", name, f, text)
			}
			if at <= prev {
				t.Fatalf("%s order wrong at %q: %q", name, f, text)
			}
			prev = at
		}
	}

	// Main busy footer (full and compact): rate precedes the session totals.
	s.busy = true
	s.tps.AddBytes(now.Add(-2*time.Second), 16, s.tpsWindow())
	s.tps.AddBytes(now.Add(-time.Second), 16, s.tpsWindow())
	s.usage = core.Usage{InputTokens: 2000, OutputTokens: 1500, RequestBytes: 1536, ResponseBytes: 1048576}
	s.iterRXToks, s.iterTXToks, s.iterRXBytes, s.iterTXBytes = 1500, 2000, 1048576, 1536
	fullMain := s.fullFooterLines(240)[1]
	assertOrder("main busy full", fullMain, []string{"Working", "tok/s", "↑2K", "↓1.5K", "tx:", "rx:"})
	compactMain := s.compactFooterLines(40, 10)[0]
	assertOrder("main busy compact", compactMain, []string{"Working", "tok/s", "↑2K", "↓1.5K"})

	// Subagent surfaces share the same metric order.
	obsFull := s.fullObservationFooterLine2(st, 240)
	assertOrder("observation full", obsFull, []string{"tok/s", "↑1.2K", "↓567", "tx:", "rx:", "$0.0012", "read-only"})
	obsCompact := s.compactObservationFooterLine(st, 200)
	assertOrder("observation compact", obsCompact, []string{"sub:s1", "tok/s", "↑1.2K", "↓567"})
	picker := s.subagentPickerItem(st, time.Now())
	assertOrder("picker", picker, []string{"s1 helper", "tok/s", "↑1.2K", "↓567", "tx:", "rx:", "$0.0012", "depth:"})

	// Main input footer uses the same counter order (without a rate).
	s.busy = false
	s.usage = core.Usage{InputTokens: 1234, OutputTokens: 567, RequestBytes: 2048, ResponseBytes: 1024}
	inputFull := s.fullFooterLines(240)[1]
	assertOrder("main input full", inputFull, []string{"↑1.2K", "↓567", "tx:", "rx:", "chat", "think:", "perm:"})
	if strings.Contains(inputFull, "mode:") || strings.Contains(inputFull, "cost:") {
		t.Fatalf("main input footer still uses removed labels: %q", inputFull)
	}
}

func TestSubagentTranscriptViewReadOnlyAndMouse(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", MaxSteps: 5})
	s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, AgentID: "s1", AgentRole: "helper", Delta: "plan step"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, AgentID: "s1", AgentRole: "helper", Delta: "working"})
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, AgentID: "s1", AgentRole: "helper", Tool: "read", Input: `{"path":"a.txt"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, AgentID: "s1", AgentRole: "helper", Tool: "read", Output: "content-ok", DurationMs: 12})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s1", AgentRole: "helper", Delta: "sub text"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, AgentID: "s1", AgentRole: "helper", Delta: "sub text"})
	st := s.subagentByID("s1")
	joined := strings.Join(st.lines, "\n")
	for _, want := range []string{"thinking: plan step", "[tool] read (ok)", "content-ok", "sub text"} {
		if !strings.Contains(joined, want) {
			t.Errorf("subagent transcript missing %q: %q", want, joined)
		}
	}
	if st.info.Step == 0 {
		t.Errorf("subagent step did not advance on turn_end")
	}

	// Selecting tab and rendering in raw mode shows subagent view, tab bar,
	// observation footer, hidden cursor, and no editor.
	s.selectSubagentTab("s1")
	s.editBuffer = []rune("main draft")
	s.cursor = len(s.editBuffer)
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.out = f
	s.renderRawAt(f, s.editBuffer, 80, 24)
	data, err := os.ReadFile(f.Name())
	if err != nil {
		t.Fatal(err)
	}
	screen := string(data)
	for _, want := range []string{"1 main | 2 s1 helper", "sub:s1 role:helper", "read-only Esc:back Tab:next Alt+W:close", "sub text"} {
		if !strings.Contains(screen, want) {
			t.Errorf("observation render missing %q: %q", want, screen)
		}
	}
	if strings.Contains(screen, "main draft") {
		t.Errorf("observation view rendered the hidden editor: %q", screen)
	}
	if !strings.Contains(screen, "\x1b[?25l") {
		t.Errorf("observation view did not hide the cursor")
	}
	if len(s.tabHits) < 2 {
		t.Errorf("tab hit zones not recorded: %+v", s.tabHits)
	}
	// Bounded buffer keeps the newest 2000 lines.
	st.appendLines(func() []string {
		out := make([]string, 2100)
		for i := range out {
			out[i] = "line"
		}
		return out
	}()...)
	if len(st.lines) != maxSubagentTranscriptLines {
		t.Errorf("subagent transcript lines = %d, want %d", len(st.lines), maxSubagentTranscriptLines)
	}
	// Restore a small transcript for the next render.
	st.lines = []string{"sub text"}

	// Clicking a tab switches observation; clicking the sub: badge opens the picker.
	s.editBuffer = []rune("draft")
	s.cursor = 5
	s.selectSubagentTab("")
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", MaxSteps: 5})
	s.busy = true
	s.renderRawAt(f, s.editBuffer, 80, 24)
	if s.subBadgeWidth <= 0 || s.subBadgeRow <= 0 {
		t.Fatalf("badge hit zone not recorded: row=%d col=%d w=%d", s.subBadgeRow, s.subBadgeCol, s.subBadgeWidth)
	}
	s.handleMouse(0, s.subBadgeCol, s.subBadgeRow, true, nil)
	if s.picker != "subagents" {
		t.Errorf("badge click did not open subagent picker: picker=%q", s.picker)
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.picker != "" {
		t.Errorf("Esc did not close picker")
	}
	s.renderRawAt(f, s.editBuffer, 80, 24)
	var target *tabHitZone
	for i := range s.tabHits {
		if s.tabHits[i].ID == "s2" {
			target = &s.tabHits[i]
		}
	}
	if target == nil {
		t.Fatalf("no hit zone for s2: %+v", s.tabHits)
	}
	s.handleMouse(0, target.Col, target.Row, true, nil)
	if s.observing != "s2" {
		t.Errorf("tab click observing = %q, want s2", s.observing)
	}

	// Read-only: typing, Enter, paste and completion never reach the editor or executor.
	executed := false
	s.opts.Executor = func(ctx context.Context, prompt string, _ []llm.ContentBlock, history []llm.Message, mode core.PermissionMode, ref string, approver core.Approver, onEvent func(core.Event)) (core.Result, error) {
		executed = true
		return core.Result{}, nil
	}
	s.editBuffer = []rune("draft")
	s.cursor = len(s.editBuffer)
	s.handleRawKey(context.Background(), 'x', 0, nil)
	s.handleRawKey(context.Background(), '1', 0, nil)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if string(s.editBuffer) != "draft" || s.cursor != len([]rune("draft")) {
		t.Errorf("observation input changed editor: %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	if executed {
		t.Errorf("observation input reached the executor")
	}
	s.handleKeyName(context.Background(), "ctrl+o", 0, nil)
	if !s.toolExpanded {
		t.Errorf("Ctrl+O did not toggle tool expansion in observation")
	}
	s.handleKeyName(context.Background(), "alt+1", 0, nil)
	if s.observing != "" {
		t.Errorf("alt+1 did not return to main: observing=%q", s.observing)
	}
	// Tab cycling keys.
	s.handleKeyName(context.Background(), "alt+]", 0, nil)
	if s.observing != "s1" {
		t.Errorf("alt+] observing=%q, want s1", s.observing)
	}
	s.handleKeyName(context.Background(), "alt+]", 0, nil)
	if s.observing != "s2" {
		t.Errorf("second alt+] observing=%q, want s2", s.observing)
	}
	s.handleKeyName(context.Background(), "alt+[", 0, nil)
	if s.observing != "s1" {
		t.Errorf("alt+[ observing=%q, want s1", s.observing)
	}
	// In read-only observation plain Tab/Shift+Tab cycle tabs (REQ-TUI-032).
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if s.observing != "s2" {
		t.Errorf("tab observing=%q, want s2", s.observing)
	}
	s.handleKeyName(context.Background(), "shift+tab", 0, nil)
	if s.observing != "s1" {
		t.Errorf("shift+tab observing=%q, want s1", s.observing)
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.observing != "" {
		t.Errorf("Esc did not return to main: observing=%q", s.observing)
	}
}

func TestSubagentPickerLiveAndEmpty(t *testing.T) {
	s := newSubagentTestSession(t)
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" {
		t.Fatalf("alt+a did not open subagent picker: %q", s.picker)
	}
	panel := strings.Join(s.pickerPanelLines(80, 24), "\n")
	for _, want := range []string{"subagents> ", "no subagents", "select subagent (type number or 0 cancel):"} {
		if !strings.Contains(panel, want) {
			t.Errorf("empty subagent picker missing %q: %q", want, panel)
		}
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.picker != "" {
		t.Errorf("Esc did not close empty picker")
	}

	// Items expose the fixed fields and omit optional ones when absent.
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Step: 1, MaxSteps: 4, Depth: 1})
	st1 := s.subagentByID("s1")
	st1.startedAt = time.Now().Add(-3 * time.Second)
	st1.usage = core.Usage{InputTokens: 1000, OutputTokens: 200}
	item := s.subagentPickerItem(st1, time.Now())
	for _, want := range []string{"s1 helper running step:1/4 ", "↑1K ↓200", " depth:1"} {
		if !strings.Contains(item, want) {
			t.Errorf("picker item missing %q: %q", want, item)
		}
	}
	for _, unwanted := range []string{"tok/s", "tx:", "rx:", "cost:", "tool:"} {
		if strings.Contains(item, unwanted) {
			t.Errorf("picker item has unexpected optional %q: %q", unwanted, item)
		}
	}
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Step: 0, MaxSteps: 4, Depth: 1})
	s.openSubagentPicker()
	s.pickerIdx = 0
	// Live updates keep the selection on the same subagent id.
	s.handleStreamEvent(core.Event{Type: core.EventUsage, AgentID: "s2", AgentRole: "reviewer", Usage: core.Usage{InputTokens: 50, OutputTokens: 10}})
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, AgentID: "s2", AgentRole: "reviewer", Tool: "bash", Input: `{"command":"ls"}`})
	if s.pickerIdx != 0 || len(s.pickerSubagentIDs) != 2 || s.pickerSubagentIDs[0] != "s1" {
		t.Errorf("live picker update changed selection: idx=%d ids=%v", s.pickerIdx, s.pickerSubagentIDs)
	}
	if !strings.Contains(s.pickerItems[1], "tool:bash") {
		t.Errorf("live picker item not updated: %q", s.pickerItems[1])
	}
	// Down selects s2, Enter opens read-only observation.
	s.handleKeyName(context.Background(), "down", 0, nil)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if s.picker != "" || s.observing != "s2" {
		t.Errorf("picker Enter picker=%q observing=%q", s.picker, s.observing)
	}
	// Picker in observation: Esc returns to main.
	startSubagent(t, s, core.SubagentInfo{ID: "s3", Role: "helper"})
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" {
		t.Fatalf("picker did not open in observation")
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.picker != "" || s.observing != "" {
		t.Errorf("Esc in observation picker picker=%q observing=%q", s.picker, s.observing)
	}
	// Line-mode number selection and cancel/main.
	s.openSubagentPicker()
	if out := s.handlePickerInput("2"); out != "" {
		t.Errorf("line picker select message = %q", out)
	}
	if s.observing != "s2" {
		t.Errorf("line picker selected observing=%q, want s2", s.observing)
	}
	s.openSubagentPicker()
	if out := s.handlePickerInput("main"); out != "" {
		t.Errorf("line picker main message = %q", out)
	}
	if s.observing != "" {
		t.Errorf("line picker main observing=%q", s.observing)
	}
	s.openSubagentPicker()
	panel = strings.Join(s.pickerPanelLines(30, 24), "\n")
	for _, line := range strings.Split(panel, "\n") {
		if markdown.VisibleWidth(line) > 30 {
			t.Errorf("picker line wider than 30: %q", line)
		}
	}
	_ = s.handlePickerInput("0")
	if s.picker != "" {
		t.Errorf("line picker cancel left picker=%q", s.picker)
	}
}

func TestSubagentKeybindingDefaults(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	kb := LoadKeybindings("")
	for key, action := range map[string]string{
		"alt+a":    "app.subagent.picker",
		"alt+]":    "app.subagent.next",
		"alt+[":    "app.subagent.prev",
		"alt+1":    "app.subagent.tab1",
		"alt+2":    "app.subagent.tab2",
		"alt+9":    "app.subagent.tab9",
		"alt+down": "app.subagent.prompt",
		"alt+w":    "app.subagent.close",
		"alt+c":    "app.subagent.copyPrompt",
	} {
		if got := kb.Action(key); got != action {
			t.Errorf("%s = %q, want %q", key, got, action)
		}
	}
	for _, action := range keyActions {
		if strings.HasPrefix(action, "app.subagent.") {
			if strings.TrimSpace(keyActionDesc[action]) == "" {
				t.Errorf("action %q has no description", action)
			}
		}
	}
}

func TestSubagentStreamingBuffersStayBounded(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1"})
	st := s.subagentByID("s1")
	chunk := strings.Repeat("x", 2048) + "\n"
	for i := 0; i < 200; i++ {
		s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s1", Delta: chunk})
		if len(st.streamText) > maxSubagentStreamBytes {
			t.Fatalf("streamText grew past cap: %d > %d", len(st.streamText), maxSubagentStreamBytes)
		}
	}
	for i := 0; i < 200; i++ {
		s.handleStreamEvent(core.Event{Type: core.EventThinkingDelta, AgentID: "s1", Delta: chunk})
		if len(st.streamThinking) > maxSubagentStreamBytes {
			t.Fatalf("streamThinking grew past cap: %d > %d", len(st.streamThinking), maxSubagentStreamBytes)
		}
	}
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, AgentID: "s1", Delta: ""})
	if len(st.lines) > maxSubagentTranscriptLines {
		t.Errorf("bounded transcript lines = %d, want <= %d", len(st.lines), maxSubagentTranscriptLines)
	}
	if st.streamText != "" || st.streamThinking != "" {
		t.Errorf("turn_end did not flush streams: text=%d thinking=%d", len(st.streamText), len(st.streamThinking))
	}
}

func TestSubagentObservationFooterSeparatorLine(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 1, MaxSteps: 3})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", Step: 1, MaxSteps: 3})
	s.colors = false
	// Check the logical frame grid (s.lastFrame), not the differential
	// escape-code stream: the bottom-docked block must be identical on
	// every tab, with the tab bar at a fixed row from the bottom.
	prevTabRow := -1
	for _, tab := range []string{"", "s1", "s2"} {
		s.selectSubagentTab(tab)
		f, err := os.CreateTemp(t.TempDir(), "sep-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		s.renderRawAt(f, s.editBuffer, 80, 24)
		frame := s.lastFrame
		if len(frame) == 0 {
			t.Fatalf("tab %q: empty frame", tab)
		}
		var tabIdx = -1
		for i, ln := range frame {
			if strings.Contains(ln, "1 main") && strings.Contains(ln, "s1") {
				tabIdx = i
			}
		}
		if tabIdx < 0 {
			t.Errorf("tab %q: missing tab bar in frame: %q", tab, frame)
			continue
		}
		// SEPARATOR: full-width rule directly above the tab bar on a
		// subagent observation tab only (REQ-TUI-034). Main has exactly the
		// two editor rules (SPEC-T §2.1.4) and no extra separator rule.
		rules := subagentRuleRows(frame, 80)
		if tab == "" {
			if len(rules) != 2 {
				t.Errorf("main tab: want only the two editor rules, got rows %v: %q", rules, frame)
			}
		} else if len(rules) != 1 || rules[0] != tabIdx-1 {
			t.Errorf("tab %q: observation tab must show the separator rule directly above the tab bar (rules=%v, tab=%d)", tab, rules, tabIdx)
		}
		// Fixed position from the bottom: tab bar is third from the last
		// row (two footer lines below it in the full 80x24 layout).
		fromBottom := len(frame) - 1 - tabIdx
		if fromBottom != 2 {
			t.Errorf("tab %q: tab bar must be 3rd row from bottom (index %d of %d, fromBottom=%d)", tab, tabIdx, len(frame), fromBottom)
		}
		if prevTabRow >= 0 && tabIdx != prevTabRow {
			t.Errorf("tab %q: tab bar moved (row %d, was %d): position must be fixed across tabs", tab, tabIdx, prevTabRow)
		}
		prevTabRow = tabIdx
	}
}

// subagentRuleRows returns frame rows that are full-width rules: plain editor
// rules or the labeled prompt panel rules ("─ expand Alt+Down ─…",
// "─ hide Alt+Down ─…", "─ prompt ─…").
func subagentRuleRows(lines []string, cols int) []int {
	var rows []int
	plain := strings.Repeat("─", cols)
	for i, ln := range lines {
		if markdown.VisibleWidth(ln) != cols {
			continue
		}
		if ln == plain {
			rows = append(rows, i)
			continue
		}
		if !strings.HasPrefix(ln, "─ ") {
			continue
		}
		rest := ln[len("─ "):]
		matched := false
		for _, base := range []string{promptPanelLabelPrompt, promptPanelLabelExpand, promptPanelLabelHide} {
			for _, label := range []string{base, promptPanelToggleLabel(base, "Alt+Down")} {
				prefix := label + " "
				if strings.HasPrefix(rest, prefix) && strings.Trim(rest[len(prefix):], "─") == "" {
					matched = true
					break
				}
			}
			if matched {
				break
			}
		}
		if matched {
			rows = append(rows, i)
		}
	}
	return rows
}

func TestSubagentTabBarStaysDockedWhenFooterWraps(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 1, MaxSteps: 3})
	s.colors = false
	s.busy = true
	// A wrapped main footer (long counters + rate + cost) must not push the
	// tab bar up: it stays the third row from the bottom on main and on the
	// subagent tab alike (SPEC-T §2.1.9).
	s.usage = core.Usage{InputTokens: 1200000, OutputTokens: 900000, RequestBytes: 4 << 20, ResponseBytes: 3 << 20}
	s.iterRXToks, s.iterTXToks = 900000, 1200000
	s.iterTXBytes, s.iterRXBytes = 4<<20, 3<<20
	s.tps.samples = []tokenRateSample{{at: time.Now().Add(-time.Second), tokens: 40}}
	rows := []int{}
	for _, tab := range []string{"", "s1"} {
		s.selectSubagentTab(tab)
		f, err := os.CreateTemp(t.TempDir(), "dock-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		s.renderRawAt(f, s.editBuffer, 80, 24)
		frame := s.lastFrame
		tabIdx := -1
		for i, ln := range frame {
			if strings.Contains(ln, "1 main") && strings.Contains(ln, "s1") {
				tabIdx = i
			}
		}
		if tabIdx < 0 {
			t.Fatalf("tab %q: missing tab bar in frame: %q", tab, frame)
		}
		rows = append(rows, tabIdx)
	}
	if rows[0] != rows[1] {
		t.Errorf("tab bar row differs between main (%d) and subagent tab (%d)", rows[0], rows[1])
	}
	if rows[0] != 21 {
		t.Errorf("tab bar row = %d, want 21 (3rd from bottom of 24 rows)", rows[0])
	}
}

func TestSubagentTabBarDockedInCompactLayout(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 1, MaxSteps: 3})
	s.colors = false
	const cols, rows = 60, 20
	prevTabRow := -1
	for _, tab := range []string{"", "s1"} {
		s.selectSubagentTab(tab)
		f, err := os.CreateTemp(t.TempDir(), "compact-dock-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		s.renderRawAt(f, s.editBuffer, cols, rows)
		frame := s.lastFrame
		tabIdx := -1
		for i, ln := range frame {
			if strings.Contains(ln, "1 main") && strings.Contains(ln, "s1") {
				tabIdx = i
			}
		}
		if tabIdx < 0 {
			t.Fatalf("tab %q: missing tab bar in compact frame: %q", tab, frame)
		}
		// Compact footer has one row below the docked tab bar, so the tab
		// bar is the second row from the bottom on every tab.
		if tabIdx != rows-2 {
			t.Errorf("tab %q: tab bar row = %d, want %d (2nd from bottom of %d rows)", tab, tabIdx, rows-2, rows)
		}
		if prevTabRow >= 0 && tabIdx != prevTabRow {
			t.Errorf("tab %q: tab bar moved (row %d, was %d) in compact layout", tab, tabIdx, prevTabRow)
		}
		prevTabRow = tabIdx
		rules := subagentRuleRows(frame, cols)
		if tab == "" {
			if len(rules) != 2 {
				t.Errorf("main compact tab: want only the two editor rules, got rows %v: %q", rules, frame)
			}
		} else if len(rules) != 1 || rules[0] != tabIdx-1 {
			t.Errorf("compact tab %q: observation tab must show the separator rule directly above the tab bar (rules=%v, tab=%d)", tab, rules, tabIdx)
		}
	}
}

func TestSubagentDockKeepsLayoutWithExtensionStatus(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Step: 1, MaxSteps: 3})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/m", Step: 2, MaxSteps: 3})
	s.ui = NewUIHost()
	s.ui.SetStatus("Voice reading: off")
	s.colors = false
	layouts := []struct {
		name       string
		cols, rows int
		full       bool
	}{
		{"full", 80, 24, true},
		{"compact", 60, 20, false},
	}
	for _, layout := range layouts {
		t.Run(layout.name, func(t *testing.T) {
			for _, tab := range []string{"", "s2"} {
				s.selectSubagentTab(tab)
				f, err := os.CreateTemp(t.TempDir(), "status-dock-*")
				if err != nil {
					t.Fatal(err)
				}
				defer func() { _ = f.Close() }()
				s.renderRawAt(f, s.editBuffer, layout.cols, layout.rows)
				frame := s.lastFrame
				tabIdx := -1
				for i, ln := range frame {
					if strings.Contains(ln, "1 main") && strings.Contains(ln, "s2") {
						tabIdx = i
					}
				}
				wantTab := layout.rows - 2
				if layout.full {
					wantTab = layout.rows - 3
				}
				if tabIdx != wantTab {
					t.Fatalf("tab %q: tab bar row = %d, want %d: %q", tab, tabIdx, wantTab, frame)
				}
				statusIdx := -1
				for i, ln := range frame {
					if strings.Contains(ln, "Voice reading: off") {
						statusIdx = i
					}
				}
				if statusIdx < 0 {
					t.Fatalf("tab %q: status line missing: %q", tab, frame)
				}
				wantStatus := tabIdx - 1
				if tab == "s2" {
					wantStatus = tabIdx - 2
				}
				if statusIdx != wantStatus {
					t.Errorf("tab %q: status line row = %d, want %d (above tab bar/separator): %q", tab, statusIdx, wantStatus, frame)
				}
				if tab == "s2" {
					if !strings.HasPrefix(frame[tabIdx+1], "sub:s2 ") {
						t.Errorf("observation footer line 1 = %q, want sub:s2 immediately below tab bar: %q", frame[tabIdx+1], frame)
					}
					if layout.full && !strings.Contains(frame[tabIdx+2], "read-only") {
						t.Errorf("observation footer line 2 = %q, want read-only hint directly below line 1: %q", frame[tabIdx+2], frame)
					}
				}
			}
		})
	}
}

func TestSubagentPromptPanelToggleMouseAndLayout(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "inspect the repository\nand report findings"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Prompt: "second task prompt"})
	s.colors = false
	render := func(tab string, cols, rows int) []string {
		t.Helper()
		s.selectSubagentTab(tab)
		f, err := os.CreateTemp(t.TempDir(), "prompt-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		s.renderRawAt(f, s.editBuffer, cols, rows)
		return append([]string(nil), s.lastFrame...)
	}
	findTab := func(frame []string) int {
		for i, ln := range frame {
			if strings.Contains(ln, "1 main") && strings.Contains(ln, "s1") {
				return i
			}
		}
		t.Fatalf("tab bar missing in frame: %q", frame)
		return -1
	}

	frame := render("s1", 80, 24)
	tabIdx := findTab(frame)
	if tabIdx != 21 {
		t.Fatalf("tab bar row = %d, want 21", tabIdx)
	}
	if !strings.HasPrefix(frame[tabIdx-1], "─ expand ") {
		t.Errorf("collapsed prompt rule = %q, want labeled expand rule directly above tab bar", frame[tabIdx-1])
	}
	if s.subPrompt.ruleRow != tabIdx {
		t.Errorf("prompt rule hit row = %d, want %d", s.subPrompt.ruleRow, tabIdx)
	}
	if joined := strings.Join(frame, "\n"); strings.Contains(joined, "inspect the repository") {
		t.Errorf("collapsed prompt panel rendered prompt text: %q", frame)
	}

	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.subPrompt.expanded {
		t.Fatal("Alt+Down did not expand the prompt panel")
	}
	frame = render("s1", 80, 24)
	tabIdx = findTab(frame)
	if tabIdx != 21 {
		t.Errorf("expanded prompt moved tab bar to row %d, want 21", tabIdx)
	}
	if !strings.HasPrefix(frame[tabIdx-1], "─ hide ") {
		t.Errorf("expanded bottom rule = %q, want labeled hide rule directly above tab bar", frame[tabIdx-1])
	}
	topIdx := -1
	for i := tabIdx - 2; i >= 0; i-- {
		if strings.HasPrefix(frame[i], "─ prompt ") {
			topIdx = i
			break
		}
	}
	if topIdx < 0 {
		t.Fatalf("expanded prompt top rule missing above tab bar: %q", frame)
	}
	rules := subagentRuleRows(frame, 80)
	if len(rules) != 2 || rules[0] != topIdx || rules[1] != tabIdx-1 {
		t.Errorf("expanded prompt rules = %v, want [%d %d]", rules, topIdx, tabIdx-1)
	}
	between := strings.Join(frame[topIdx+1:tabIdx-1], "\n")
	for _, want := range []string{"inspect the repository", "and report findings"} {
		if !strings.Contains(between, want) {
			t.Errorf("expanded prompt missing %q between rules: %q", want, between)
		}
	}
	if s.subPrompt.ruleRow != tabIdx {
		t.Errorf("expanded prompt rule hit row = %d, want %d", s.subPrompt.ruleRow, tabIdx)
	}

	// Mouse click on the lower rule collapses the prompt.
	s.handleMouse(0, 1, s.subPrompt.ruleRow, true, nil)
	if s.subPrompt.expanded {
		t.Errorf("mouse click on lower rule did not collapse prompt")
	}
	frame = render("s1", 80, 24)
	if !strings.HasPrefix(frame[findTab(frame)-1], "─ expand ") {
		t.Errorf("collapsed after click rule = %q", frame[findTab(frame)-1])
	}

	// Expanded state persists across subagent tabs and shows each prompt.
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	frame = render("s2", 80, 24)
	if strings.Join(frame, "\n") == "" || !strings.Contains(strings.Join(frame, "\n"), "second task prompt") {
		t.Errorf("expanded prompt on s2 missing task text: %q", frame)
	}
	if !strings.HasPrefix(frame[findTab(frame)-1], "─ hide ") {
		t.Errorf("s2 expanded bottom rule = %q", frame[findTab(frame)-1])
	}

	s.resetSubagents()
	if s.subPrompt.expanded {
		t.Errorf("resetSubagents did not collapse prompt panel")
	}
}

// TestSubagentSeparatorRuleUsesEditorRuleColor pins REQ-TUI-004: the
// observation separator and prompt panel rules use the same rule theme token
// as the main window editor rules, not the footer token.
func TestSubagentSeparatorRuleUsesEditorRuleColor(t *testing.T) {
	s := newSubagentTestSession(t)
	th, _ := LookupTheme("dark")
	th.Rule = "38;5;214;1"
	th.Footer = "38;5;250;48;5;235"
	th.Muted = "38;5;244"
	s.theme = th
	s.colors = true
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "inspect the repository"})
	render := func(tab string) []string {
		t.Helper()
		s.selectSubagentTab(tab)
		f, err := os.CreateTemp(t.TempDir(), "rule-color-*")
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = f.Close() }()
		s.renderRawAt(f, s.editBuffer, 80, 24)
		return append([]string(nil), s.lastFrame...)
	}
	findRow := func(frame []string, want string) string {
		t.Helper()
		for _, ln := range frame {
			if strings.Contains(ln, want) {
				return ln
			}
		}
		t.Fatalf("row containing %q missing in frame: %q", want, frame)
		return ""
	}
	rulePaint := "\x1b[" + th.Rule + "m"
	footerPaint := "\x1b[" + th.Footer + "m"
	mainRule := findRow(render(""), "────")
	if !strings.Contains(mainRule, rulePaint) {
		t.Errorf("main editor rule is not painted with rule color %q: %q", th.Rule, mainRule)
	}
	collapsed := findRow(render("s1"), "─ expand ")
	if !strings.Contains(collapsed, rulePaint) {
		t.Errorf("observation separator does not use rule color %q: %q", th.Rule, collapsed)
	}
	if strings.Contains(collapsed, footerPaint) {
		t.Errorf("observation separator still uses footer color %q: %q", th.Footer, collapsed)
	}
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.subPrompt.expanded {
		t.Fatal("Alt+Down did not expand the prompt panel")
	}
	expanded := render("s1")
	for _, label := range []string{"─ prompt ", "─ hide "} {
		row := findRow(expanded, label)
		if !strings.Contains(row, rulePaint) {
			t.Errorf("prompt panel rule %q does not use rule color %q: %q", label, th.Rule, row)
		}
		if strings.Contains(row, footerPaint) {
			t.Errorf("prompt panel rule %q still uses footer color %q: %q", label, th.Footer, row)
		}
	}
}

// TestSubagentRuleRowsRedrawnInDifferentialFrames pins BUG 0074: every rule
// row of the frame — the editor rules, the observation separator and the
// prompt panel rule — is rewritten in differential frames even when its text
// is unchanged, so terminal-side residue (auto-wrap spill, reflow) cannot
// stick to a rule row forever (BUG 0050 covered only the editor rules).
func TestSubagentRuleRowsRedrawnInDifferentialFrames(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "inspect the repository"})
	s.colors = false
	const cols, rows = 80, 24
	render := func() (string, []string) {
		t.Helper()
		f, err := os.CreateTemp(t.TempDir(), "rule-rows-*")
		if err != nil {
			t.Fatal(err)
		}
		s.renderRawAt(f, s.editBuffer, cols, rows)
		_ = f.Close()
		data, err := os.ReadFile(f.Name())
		if err != nil {
			t.Fatal(err)
		}
		return string(data), append([]string(nil), s.lastFrame...)
	}
	check := func(state string, wantRules int) {
		t.Helper()
		render() // first frame: full redraw, primes the differential cache
		diff, frame := render()
		rules := subagentRuleRows(frame, cols)
		if len(rules) != wantRules {
			t.Fatalf("%s: rule rows = %v, want %d: %q", state, rules, wantRules, frame)
		}
		for _, row := range rules {
			marker := "\x1b[" + fmt.Sprint(row+1) + ";1H\x1b[2K"
			if !strings.Contains(diff, marker) {
				t.Errorf("%s: rule row %d (%q) was skipped in the differential frame: %q", state, row, frame[row], diff)
			}
		}
	}
	s.selectSubagentTab("")
	check("main tab", 2)
	s.selectSubagentTab("s1")
	check("observation tab (collapsed prompt)", 1)
	if !s.subPrompt.expanded {
		s.togglePromptPanel()
	}
	check("observation tab (expanded prompt)", 2)
}

func TestSubagentCloseFinishedTabs(t *testing.T) {
	s := newSubagentTestSession(t)
	finish := func(id, role, status string) {
		s.handleStreamEvent(core.Event{
			Type: core.EventSubagentEnd, AgentID: id, AgentRole: role,
			Subagent: &core.SubagentInfo{ID: id, Role: role, Model: "p/m", Depth: 1, Status: status, MaxSteps: 5},
		})
	}
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "one"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Prompt: "two"})
	finish("s1", "helper", "done")

	// Active finished tab closes (kept as closed in-session history) and
	// returns to main (option C', D-160).
	s.selectSubagentTab("s1")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Errorf("closing observed finished tab left observing=%q", s.observing)
	}
	if st := s.subagentByID("s1"); st == nil || !st.closed {
		t.Errorf("closed subagent s1 not kept as closed history: %+v", st)
	}
	if active := s.activeSubagentIDs(); len(active) != 1 || active[0] != "s2" {
		t.Errorf("active subagent tabs after closing s1 = %v, want [s2]", active)
	}
	if len(s.subagentOrder) != 2 || s.subagentOrder[0] != "s1" || s.subagentOrder[1] != "s2" {
		t.Errorf("subagent order after closing s1 = %v, want [s1 s2]", s.subagentOrder)
	}
	if line, _ := s.buildSubagentTabBar(200); strings.Contains(line, "s1") {
		t.Errorf("closed s1 still rendered in the tab bar: %q", line)
	}

	// A running subagent tab cannot be closed.
	s.selectSubagentTab("s2")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "s2" || s.subagentByID("s2") == nil || s.subagentByID("s2").closed {
		t.Errorf("running subagent tab was closed: observing=%q order=%v", s.observing, s.subagentOrder)
	}

	// On main, the action closes all finished subagent tabs.
	finish("s2", "reviewer", "error")
	s.selectSubagentTab("")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("main close finished left active=%v", active)
	}
	if st := s.subagentByID("s2"); st == nil || !st.closed {
		t.Errorf("s2 not kept as closed history: %+v", st)
	}
	if tab, _ := s.buildSubagentTabBar(200); tab != "" {
		t.Errorf("tab bar not hidden with only closed history: %q", tab)
	}
	if s.subPrompt.expanded {
		t.Errorf("closing all tabs did not collapse prompt panel")
	}

	// A parent with a running nested child is not fully finished and stays.
	startSubagent(t, s, core.SubagentInfo{ID: "s3", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s3.1", Role: "reviewer"})
	finish("s3", "helper", "done")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 2 {
		t.Errorf("parent with running child was closed: active=%v", active)
	}
	finish("s3.1", "reviewer", "done")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("finished nested tabs not closed: active=%v", active)
	}
	if st := s.subagentByID("s3.1"); st == nil || !st.closed {
		t.Errorf("nested s3.1 not kept as closed history: %+v", st)
	}
}

func TestSubagentPickerObservationDock(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "unique task"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	finishSubagentForTest(s, "s1", "helper", "done")
	key := func(k string) { s.handleKeyName(context.Background(), k, 0, nil) }
	s.selectSubagentTab("s2")
	s.openSubagentPicker()
	key("alt+w")
	if s.observing != "s2" || s.picker != "subagents" || s.subagentByID("s1").closed {
		t.Fatal("close on a running tab must leave the picker and tabs unchanged")
	}
	s.selectSubagentTab("s1")
	s.subPrompt.expanded = true
	s.openSubagentPicker()
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, s.editBuffer, 80, 24)
	frame := strings.Join(s.lastFrame, "\n")
	if !strings.Contains(frame, "subagents>") || strings.Contains(frame, "unique task") || s.subPrompt.ruleRow != 0 {
		t.Errorf("picker must replace the prompt and its rule:\n%s", frame)
	}
	key("alt+down")
	s.renderRawAt(f, s.editBuffer, 80, 24)
	if s.picker != "" || s.observing != "s1" || !strings.Contains(strings.Join(s.lastFrame, "\n"), "unique task") {
		t.Error("Alt+Down did not replace the picker with the observed task")
	}
	s.openSubagentPicker()
	key("down")
	key("alt+w")
	if s.picker != "" || s.observing != "" || !s.subagentByID("s1").closed || s.subagentByID("s2").closed {
		t.Error("Alt+W did not close only the finished observed tab and return to main")
	}
}

func TestSubagentObservationTabKeyHintAndMouseClose(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: "s1", AgentRole: "helper",
		Subagent: &core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/m", Depth: 1, Status: "done", MaxSteps: 5},
	})
	s.selectSubagentTab("s1")

	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.renderRawAt(f, s.editBuffer, 80, 24)
	if s.subCloseHintRow <= 0 || s.subCloseHintCol <= 0 || s.subCloseHintWidth <= 0 {
		t.Fatalf("close hint hit zone not recorded: row=%d col=%d w=%d", s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth)
	}
	if !strings.Contains(s.lastFrame[s.subCloseHintRow-1], "Alt+W:close") {
		t.Errorf("close hint row %d missing Alt+W:close: %q", s.subCloseHintRow, s.lastFrame[s.subCloseHintRow-1])
	}

	// Plain Tab/Shift+Tab cycle subagent tabs while observing.
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if s.observing != "s2" {
		t.Errorf("tab observing=%q, want s2", s.observing)
	}
	s.handleKeyName(context.Background(), "shift+tab", 0, nil)
	if s.observing != "s1" {
		t.Errorf("shift+tab observing=%q, want s1", s.observing)
	}
	s.renderRawAt(f, s.editBuffer, 80, 24)

	// Clicking the Alt+W hint closes a finished tab (kept as closed history)
	// and returns to main.
	s.handleMouse(0, s.subCloseHintCol+s.subCloseHintWidth-1, s.subCloseHintRow, true, nil)
	if s.observing != "" || s.subagentByID("s1") == nil || !s.subagentByID("s1").closed {
		t.Errorf("hint click did not close finished s1: observing=%q order=%v hit=(%d,%d,%d) frame=%q", s.observing, s.subagentOrder, s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth, s.lastFrame)
	}
	if active := s.activeSubagentIDs(); len(active) != 1 || active[0] != "s2" {
		t.Errorf("active tabs after hint close = %v, want [s2]", active)
	}

	// Clicking the hint on a running tab is a no-op, like Alt+W.
	s.selectSubagentTab("s2")
	s.renderRawAt(f, s.editBuffer, 80, 24)
	if s.subCloseHintWidth <= 0 {
		t.Fatalf("close hint hit zone missing on running tab")
	}
	s.handleMouse(0, s.subCloseHintCol, s.subCloseHintRow, true, nil)
	if s.observing != "s2" || s.subagentByID("s2") == nil {
		t.Errorf("running tab closed by hint click: observing=%q order=%v", s.observing, s.subagentOrder)
	}
}

func TestSubagentObservationFooterMandatoryFieldsAndOptionalFit(t *testing.T) {
	s := newSubagentTestSession(t)
	longModel := "provider-with-a-very-long-name/model-with-a-very-long-name"
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: longModel, Step: 1, MaxSteps: 3})
	st := s.subagentByID("s1")
	st.startedAt = time.Now().Add(-5 * time.Second)
	lines := s.fullObservationFooterLine1(st, 60)
	if markdown.VisibleWidth(lines) > 60 {
		t.Errorf("observation line1 width %d > 60: %q", markdown.VisibleWidth(lines), lines)
	}
	for _, want := range []string{"sub:s1", "provider-with-a-very-long-n…", "0.0%/128K", "status:running"} {
		if !strings.Contains(lines, want) {
			t.Errorf("narrow observation line1 dropped mandatory %q: %q", want, lines)
		}
	}
	if strings.Contains(lines, "model:") || strings.Contains(lines, "ctx:") {
		t.Errorf("narrow observation line1 still uses removed labels: %q", lines)
	}
	// Optional tail fields drop first, while the read-only hint stays.
	st.usage = core.Usage{InputTokens: 1200, OutputTokens: 800, RequestBytes: 2048, ResponseBytes: 4096, Cost: 0.01, CostKnown: true, Currency: "USD"}
	st.tps.samples = []tokenRateSample{{at: time.Now().Add(-time.Second), tokens: 20}}
	requiredHint := "↑1.2K ↓800 read-only Esc:back Tab:next Alt+W:close"
	minLine := s.fullObservationFooterLine2(st, markdown.VisibleWidth(requiredHint))
	if minLine != requiredHint {
		t.Errorf("minimal observation line2 = %q, want %q", minLine, requiredHint)
	}
	fullLine := s.fullObservationFooterLine2(st, 240)
	for _, want := range []string{" tx:", " rx:", "tok/s", " $0.0100", "read-only Esc:back Tab:next Alt+W:close"} {
		if !strings.Contains(fullLine, want) {
			t.Errorf("full observation line2 missing %q: %q", want, fullLine)
		}
	}
	if strings.Contains(fullLine, "cost:") {
		t.Errorf("full observation line2 still uses cost: label: %q", fullLine)
	}
}

func TestSubagentNestedIDsStatusesAndFormats(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Depth: 1})
	startSubagent(t, s, core.SubagentInfo{ID: "s1.1", Role: "reviewer", Depth: 2})
	s.handleStreamEvent(core.Event{Type: core.EventSubagentEnd, AgentID: "s1.1", Subagent: &core.SubagentInfo{
		ID: "s1.1", Role: "reviewer", Model: "p/m", Depth: 2, Status: "timeout", Step: 2, MaxSteps: 3,
	}})
	if got := s.subagentOrder; len(got) != 2 || got[0] != "s1" || got[1] != "s1.1" {
		t.Fatalf("subagent order = %v", got)
	}
	item := s.subagentPickerItem(s.subagentByID("s1.1"), time.Now())
	if !strings.Contains(item, "s1.1 reviewer timeout step:2/3") || !strings.Contains(item, " depth:2") {
		t.Errorf("nested picker item = %q", item)
	}
	for status, glyph := range map[string]string{
		"running": "●", "done": "✓", "error": "✗", "timeout": "✗", "aborted": "○",
	} {
		if got := subagentGlyph(status); got != glyph {
			t.Errorf("glyph(%s) = %q, want %q", status, got, glyph)
		}
	}
	th, _ := LookupTheme("dark")
	cases := map[string]string{
		"running": th.Accent, "done": th.Success, "error": th.Error, "timeout": th.Error, "aborted": th.Muted,
	}
	for status, want := range cases {
		if got := s.subagentStatusColor(status); got != want {
			t.Errorf("status color(%s) = %q, want %q", status, got, want)
		}
	}
	if got := formatSubagentElapsed(65 * time.Second); got != "1:05" {
		t.Errorf("elapsed 65s = %q", got)
	}
	if got := formatSubagentElapsed(3661 * time.Second); got != "1:01:01" {
		t.Errorf("elapsed 3661s = %q", got)
	}
}

func TestSubagentTabBarCollapseKeepsActiveAndNeighbors(t *testing.T) {
	s := newSubagentTestSession(t)
	for _, id := range []string{"s1", "s2", "s3", "s4", "s5"} {
		startSubagent(t, s, core.SubagentInfo{ID: id, Role: "helper"})
	}
	s.observing = "s3"
	line, zones := s.buildSubagentTabBar(30)
	if markdown.VisibleWidth(line) > 30 {
		t.Errorf("narrow tab bar width %d > 30: %q", markdown.VisibleWidth(line), line)
	}
	if !strings.Contains(line, "4 s3 helper") {
		t.Errorf("narrow tab bar lost active tab: %q", line)
	}
	if !strings.Contains(line, "…") && !strings.Contains(line, "+") {
		t.Errorf("narrow tab bar did not collapse hidden tabs: %q", line)
	}
	for _, z := range zones {
		if z.Col < 1 || z.Col+z.Width-1 > 30 {
			t.Errorf("tab zone out of bounds: %+v", z)
		}
	}
	// Very small width still never emits a line wider than cols.
	tiny, _ := s.buildSubagentTabBar(8)
	if markdown.VisibleWidth(tiny) > 8 {
		t.Errorf("tiny tab bar width %d > 8: %q", markdown.VisibleWidth(tiny), tiny)
	}
}

func TestSubagentObservationSearchAndPasteReadOnly(t *testing.T) {
	s := newSubagentTestSession(t)
	s.transcript = []string{"needle main"}
	startSubagent(t, s, core.SubagentInfo{ID: "s1"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s1", Delta: "needle sub"})
	s.handleStreamEvent(core.Event{Type: core.EventTurnEnd, AgentID: "s1", Delta: "needle sub"})
	s.selectSubagentTab("s1")

	s.handleKeyName(context.Background(), "alt+s", 0, nil)
	if !s.searchOpen {
		t.Fatal("alt+s did not open transcript search")
	}
	for _, ch := range "needle" {
		s.handleRawKey(context.Background(), byte(ch), 0, nil)
	}
	if s.searchQuery != "needle" {
		t.Fatalf("search query = %q", s.searchQuery)
	}
	if len(s.searchMatches) != 1 || s.searchMatches[0] != 1 {
		t.Errorf("observation search matches = %v, want only subagent line 1", s.searchMatches)
	}
	// Esc closes search first, keeping observation active.
	s.handleRawKey(context.Background(), 27, 0, nil)
	if s.searchOpen || s.observing != "s1" {
		t.Errorf("Esc in search: open=%v observing=%q", s.searchOpen, s.observing)
	}
	// Bracketed paste is consumed but never buffered in read-only observation.
	s.editBuffer = []rune("draft")
	s.cursor = len(s.editBuffer)
	s.rawReader = bufio.NewReader(strings.NewReader("PASTED\x1b[201~"))
	s.dispatchEscape(context.Background(), "200~", 0, nil)
	if string(s.editBuffer) != "draft" || s.cursor != len([]rune("draft")) {
		t.Errorf("observation paste changed editor: %q cursor=%d", string(s.editBuffer), s.cursor)
	}
	// Switching tabs while search is open refreshes the match set.
	s.handleRawKey(context.Background(), 27, 0, nil)
	if s.observing != "" {
		t.Errorf("second Esc did not return to main: observing=%q", s.observing)
	}
}

func TestSubagentResetClearsStateAndBadge(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1"})
	s.busy = true
	lines := s.fullFooterLines(200)
	if !strings.Contains(strings.Join(lines, "\n"), "sub:") {
		t.Fatalf("badge missing before reset: %q", lines)
	}
	s.selectSubagentTab("s1")
	s.openSubagentPicker()
	s.resetSubagents()
	if s.subagents != nil || len(s.subagentOrder) != 0 || s.observing != "" || s.picker != "" {
		t.Errorf("reset left state: subagents=%v order=%v observing=%q picker=%q", s.subagents, s.subagentOrder, s.observing, s.picker)
	}
	if s.subBadgeWidth != 0 || s.subBadgeRow != 0 || s.tabHits != nil {
		t.Errorf("reset left badge/tab hit state: w=%d row=%d tabs=%v", s.subBadgeWidth, s.subBadgeRow, s.tabHits)
	}
	lines = s.fullFooterLines(200)
	if strings.Contains(strings.Join(lines, "\n"), "sub:") {
		t.Errorf("badge remained after reset: %q", lines)
	}
}

func TestSubagentOrderStableAcrossParallelArrival(t *testing.T) {
	s := newSubagentTestSession(t)
	// Parallel workers may deliver start events out of tool-call order.
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	startSubagent(t, s, core.SubagentInfo{ID: "s10", Role: "reviewer"})
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s1.1", Role: "helper", Depth: 2})
	want := []string{"s1", "s1.1", "s2", "s10"}
	if len(s.subagentOrder) != len(want) {
		t.Fatalf("subagent order = %v, want %v", s.subagentOrder, want)
	}
	for i := range want {
		if s.subagentOrder[i] != want[i] {
			t.Fatalf("subagent order = %v, want %v", s.subagentOrder, want)
		}
	}
	line, zones := s.buildSubagentTabBar(240)
	if !strings.Contains(line, "2 s1 helper ●") || !strings.Contains(line, "5 s10 reviewer ●") {
		t.Errorf("tab bar order/ids wrong: %q", line)
	}
	if len(zones) != 5 {
		t.Errorf("tab zones = %d, want 5", len(zones))
	}
}

func TestSubagentParallelInterleavedEvents(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	s.busy = true
	lines := s.fullFooterLines(200)
	if !strings.Contains(strings.Join(lines, "\n"), "sub:2/2") {
		t.Fatalf("parallel badge missing: %q", lines)
	}
	tabLine, _ := s.buildSubagentTabBar(200)
	if tabLine != "1 main | 2 s1 helper ● | 3 s2 reviewer ●" {
		t.Errorf("parallel tab bar = %q", tabLine)
	}
	s.openSubagentPicker()
	s.pickerIdx = 0
	// Interleaved events for both workers keep independent state and picker selection.
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s2", AgentRole: "reviewer", Delta: "two"})
	s.handleStreamEvent(core.Event{Type: core.EventUsage, AgentID: "s2", AgentRole: "reviewer", Usage: core.Usage{InputTokens: 10, OutputTokens: 4}})
	s.handleStreamEvent(core.Event{Type: core.EventToolStart, AgentID: "s1", AgentRole: "helper", Tool: "read", Input: `{"path":"a"}`})
	s.handleStreamEvent(core.Event{Type: core.EventToolEnd, AgentID: "s1", AgentRole: "helper", Tool: "read", Output: "ok"})
	s.handleStreamEvent(core.Event{Type: core.EventSubagentEnd, AgentID: "s1", AgentRole: "helper", Subagent: &core.SubagentInfo{
		ID: "s1", Role: "helper", Model: "p/m", Depth: 1, Status: "done", Step: 2, MaxSteps: 10,
		Usage: core.Usage{InputTokens: 3, OutputTokens: 2},
	}})
	if s.pickerIdx != 0 || s.pickerSubagentIDs[0] != "s1" {
		t.Errorf("live parallel update lost picker selection: idx=%d ids=%v", s.pickerIdx, s.pickerSubagentIDs)
	}
	if !strings.Contains(s.pickerItems[1], "↑10") || !strings.Contains(s.pickerItems[1], "↓4") {
		t.Errorf("s2 live metrics missing: %q", s.pickerItems[1])
	}
	s.closePicker()
	lines = s.fullFooterLines(200)
	if !strings.Contains(strings.Join(lines, "\n"), "sub:1/2") {
		t.Errorf("badge after s1 done = %q", lines)
	}
	tabLine, _ = s.buildSubagentTabBar(200)
	if tabLine != "1 main | 2 s1 helper ✓ | 3 s2 reviewer ●" {
		t.Errorf("tab bar after s1 done = %q", tabLine)
	}
	if s.subagentByID("s1").info.Step != 2 || s.subagentByID("s2").info.Step != 0 {
		t.Errorf("independent steps wrong: s1=%d s2=%d", s.subagentByID("s1").info.Step, s.subagentByID("s2").info.Step)
	}
}

func TestSubagentTabBarKeepsMainCursorInEditor(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	f, err := os.CreateTemp(t.TempDir(), "render-*")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	s.out = f
	s.editBuffer = []rune("abc")
	s.cursor = 3
	s.renderRawAt(f, s.editBuffer, 80, 24)
	data, _ := os.ReadFile(f.Name())
	screen := string(data)
	// The tab bar is bottom-docked under the editor (tab bar + footer, no
	// separator rule on main), so the editor sits one row higher than with a
	// docked tab bar above it.
	if s.editorRow != 20 || s.editorCol != 4 {
		t.Errorf("main tab with subagent tab bar cursor row/col = %d/%d, want 20/4", s.editorRow, s.editorCol)
	}
	if !strings.Contains(screen, "\x1b[20;4H") {
		t.Errorf("rendered cursor not on editor row 20 col 4 with tab bar: %q", screen)
	}
	// Observing hides the cursor and removes the editor row entirely.
	s.selectSubagentTab("s1")
	s.renderRawAt(f, s.editBuffer, 80, 24)
	if s.editorRow != 0 || !strings.Contains(func() string { b, _ := os.ReadFile(f.Name()); return string(b) }(), "\x1b[?25l") {
		t.Errorf("observation cursor state row=%d not hidden", s.editorRow)
	}
}

func TestFooterSubagentBadgeInputValueColorWhenAllDone(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1"})
	s.handleStreamEvent(core.Event{Type: core.EventSubagentEnd, AgentID: "s1", Subagent: &core.SubagentInfo{ID: "s1", Status: "done", Role: "helper", Model: "p/m", Depth: 1}})
	s.colors = true
	th, _ := LookupTheme("dark")
	line := s.fullFooterLines(200)[1]
	if !strings.Contains(line, "sub:") || !strings.Contains(line, "1") {
		t.Fatalf("input badge missing: %q", line)
	}
	if !strings.Contains(line, th.Muted+"m1") && !strings.Contains(line, th.Text+"m1") {
		t.Errorf("input badge value has wrong color when running=0: %q", line)
	}
	if strings.Contains(line, th.Accent+"m1") {
		t.Errorf("input badge must not use accent when no subagent is running: %q", line)
	}
}

func TestSubagentPickerPanelLinesFitEditorWrap(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "a-very-long-role-name-that-overflows-narrow-terminals"})
	st := s.subagentByID("s2")
	st.lastTool = "mcp__workspace__very_long_tool_name"
	s.openSubagentPicker()
	// Panel rows are rendered as editor input, which soft-wraps at
	// editorWrapWidthFor(cols): a wider row becomes an orphan wrapped row and
	// breaks the dock layout (REQ-TUI-031, REQ-TUI-015).
	for _, cols := range []int{60, 80, 120} {
		panel := s.pickerPanelLines(cols, 24)
		joined := []rune(strings.Join(panel, "\n"))
		rows, _, _ := wrapEditorInput(joined, len(joined), editorWrapWidthFor(cols))
		if len(rows) != len(panel) {
			t.Errorf("cols=%d: picker panel %d rows wrapped into %d editor rows: %q", cols, len(panel), len(rows), panel)
		}
		for _, line := range panel {
			if w := markdown.VisibleWidth(line); w > editorWrapWidthFor(cols) {
				t.Errorf("cols=%d: picker row wider than editor wrap (%d > %d): %q", cols, w, editorWrapWidthFor(cols), line)
			}
		}
	}
	// The header carries the position counter the "type number" hint refers to.
	panel := s.pickerPanelLines(80, 24)
	if panel[0] != "subagents> 1/2" {
		t.Errorf("picker header = %q, want %q", panel[0], "subagents> 1/2")
	}
	// Empty list keeps the bare header (no counter) and the no-subagents row.
	empty := newSubagentTestSession(t)
	empty.openSubagentPicker()
	if got := empty.pickerPanelLines(80, 24); got[0] != "subagents> " || got[1] != "no subagents" {
		t.Errorf("empty picker panel = %q", got)
	}
}

func TestSubagentPickerRawNumberAndCancelKeys(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	// The hint promises "type number or 0 cancel" (REQ-TUI-031): digits move
	// the selection, Enter opens the selected subagent tab.
	s.openSubagentPicker()
	s.handlePickerRawKey('2')
	if s.pickerIdx != 1 {
		t.Fatalf("digit 2 did not select the second item: idx=%d", s.pickerIdx)
	}
	if hdr := s.pickerPanelLines(80, 24)[0]; hdr != "subagents> 2/2" {
		t.Errorf("header after digit = %q, want %q", hdr, "subagents> 2/2")
	}
	// Out-of-range digits are ignored, the selection stays.
	s.handlePickerRawKey('9')
	if s.pickerIdx != 1 {
		t.Errorf("out-of-range digit changed selection: idx=%d", s.pickerIdx)
	}
	s.handlePickerRawKey('\r')
	if s.picker != "" || s.observing != "s2" {
		t.Errorf("Enter after digit: picker=%q observing=%q", s.picker, s.observing)
	}
	// Cancel from the observation tab returns to the main tab (SPEC-T
	// §2.1.9 в): "0" and Ctrl+C both close the picker.
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" {
		t.Fatalf("picker did not open in observation: %q", s.picker)
	}
	s.handlePickerRawKey('0')
	if s.picker != "" || s.observing != "" {
		t.Errorf("0 cancel in observation: picker=%q observing=%q", s.picker, s.observing)
	}
	// Ctrl+C closes the picker without side effects (REQ-TUI-015).
	s.openSubagentPicker()
	s.handlePickerRawKey(3)
	if s.picker != "" {
		t.Errorf("Ctrl+C byte did not close the picker: %q", s.picker)
	}
	s.openSubagentPicker()
	s.handleKeyName(context.Background(), "ctrl+c", 0, nil)
	if s.picker != "" {
		t.Errorf("ctrl+c key name did not close the picker: %q", s.picker)
	}
	// Esc closes the picker and keeps the current tab when it was opened
	// from the main tab.
	s.openSubagentPicker()
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.picker != "" || s.observing != "" {
		t.Errorf("Esc on main-tab picker: picker=%q observing=%q", s.picker, s.observing)
	}
}

func finishSubagentForTest(s *session, id, role, status string) {
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: id, AgentRole: role,
		Subagent: &core.SubagentInfo{ID: id, Role: role, Model: "p/m", Depth: 1, Status: status, MaxSteps: 5},
	})
}

func transcriptText(s *session) string {
	return strings.Join(s.transcript, "\n")
}

func TestSubagentCopyPromptAction(t *testing.T) {
	s := newSubagentTestSession(t)
	var copied string
	stub := &clipStub{handle: func(argv []string, stdin []byte, _ int) (string, bool) {
		if matchClipCommand(argv, "xclip -selection clipboard") {
			copied = string(stdin)
			return "", true
		}
		return "", false
	}}
	s.clipboard = clipPlatformWith("linux", map[string]string{"DISPLAY": ":0"}, t.TempDir(), stub)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "inspect the repository"})

	// On main with no selected subagent the action reports a no-op.
	if got := s.handleCopySubagentPrompt(); got != "copy: no subagent selected" {
		t.Errorf("copy without target = %q", got)
	}

	// Running subagent observed tab copies its task prompt.
	s.selectSubagentTab("s1")
	s.handleKeyName(context.Background(), "alt+c", 0, nil)
	if copied != "inspect the repository" {
		t.Errorf("copied prompt = %q, want inspect the repository", copied)
	}
	if !strings.Contains(transcriptText(s), "copied subagent prompt") {
		t.Errorf("copy confirmation missing from transcript: %q", transcriptText(s))
	}

	// Completed subagent (and closed history entry) still copies its prompt.
	finishSubagentForTest(s, "s1", "helper", "done")
	copied = ""
	s.handleKeyName(context.Background(), "alt+c", 0, nil)
	if copied != "inspect the repository" {
		t.Errorf("copied finished prompt = %q", copied)
	}

	// From the picker, the selected (closed) entry is copied and the panel
	// shows the confirmation notice.
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Fatalf("close left observing=%q", s.observing)
	}
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" || len(s.pickerSubagentIDs) != 1 || s.pickerSubagentIDs[0] != "s1" {
		t.Fatalf("picker state after close: picker=%q ids=%v", s.picker, s.pickerSubagentIDs)
	}
	if !strings.Contains(s.pickerItems[0], "closed") {
		t.Errorf("closed picker item missing closed status: %q", s.pickerItems[0])
	}
	copied = ""
	s.handleKeyName(context.Background(), "alt+c", 0, nil)
	if copied != "inspect the repository" {
		t.Errorf("copied picker-selected prompt = %q", copied)
	}
	if !strings.Contains(s.pickerNotice, "copied subagent prompt") {
		t.Errorf("picker notice = %q", s.pickerNotice)
	}
	if panel := strings.Join(s.pickerPanelLines(80, 24), "\n"); !strings.Contains(panel, "copied subagent prompt") {
		t.Errorf("picker panel missing copy notice: %q", panel)
	}

	// OSC 52 fallback on a headless session.
	h := newSubagentTestSession(t)
	var out bytes.Buffer
	h.out = &out
	h.clipboard = clipPlatformWith("linux", map[string]string{}, t.TempDir(), &clipStub{})
	startSubagent(t, h, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "headless task"})
	h.selectSubagentTab("s1")
	h.handleKeyName(context.Background(), "alt+c", 0, nil)
	if got := transcriptText(h); !strings.Contains(got, "copied subagent prompt (OSC 52)") {
		t.Errorf("OSC 52 confirmation missing: %q", got)
	}
	if !strings.Contains(out.String(), string(rune(27))+"]52;c;") {
		t.Errorf("OSC 52 not emitted: %q", out.String())
	}

	// Empty prompt and non-raw mode are reported without copying.
	e := newSubagentTestSession(t)
	startSubagent(t, e, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: ""})
	e.selectSubagentTab("s1")
	if got := e.handleCopySubagentPrompt(); got != "copy: subagent prompt is empty" {
		t.Errorf("empty prompt message = %q", got)
	}
	e.rawMode = false
	e.subagentByID("s1").info.Prompt = "task"
	if got := e.handleCopySubagentPrompt(); got != "copy: clipboard copy is available in TUI raw mode; use /export in line mode" {
		t.Errorf("line mode message = %q", got)
	}
}

func TestSubagentClosedTabHistory(t *testing.T) {
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "first task"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Prompt: "second task"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s1", Delta: "SUB1-FINAL"})
	finishSubagentForTest(s, "s1", "helper", "done")

	// Close the finished tab: entry stays as closed history, hidden from the
	// tab bar/badge, visible in the picker with status closed.
	s.selectSubagentTab("s1")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Errorf("closing observed tab left observing=%q", s.observing)
	}
	st1 := s.subagentByID("s1")
	if st1 == nil || !st1.closed {
		t.Fatalf("closed s1 history missing: %+v", st1)
	}
	if active := s.activeSubagentIDs(); len(active) != 1 || active[0] != "s2" {
		t.Errorf("active after close = %v, want [s2]", active)
	}
	if tab, _ := s.buildSubagentTabBar(200); tab != "1 main | 2 s2 reviewer ●" {
		t.Errorf("tab bar after close = %q", tab)
	}
	if footer := strings.Join(s.fullFooterLines(200), "\n"); strings.Contains(footer, "sub:") && !strings.Contains(footer, "sub:1") {
		t.Errorf("badge total includes closed history: %q", footer)
	}

	// Picker shows closed entries in stable order with closed status.
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" || len(s.pickerSubagentIDs) != 2 {
		t.Fatalf("picker ids = %v", s.pickerSubagentIDs)
	}
	if s.pickerSubagentIDs[0] != "s1" || s.pickerSubagentIDs[1] != "s2" {
		t.Errorf("picker order = %v, want [s1 s2]", s.pickerSubagentIDs)
	}
	if !strings.Contains(s.pickerItems[0], "s1 helper closed") {
		t.Errorf("closed picker item = %q", s.pickerItems[0])
	}
	if !strings.Contains(s.pickerItems[1], "s2 reviewer running") {
		t.Errorf("open picker item = %q", s.pickerItems[1])
	}
	// Enter opens the read-only view of the closed entry.
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if s.picker != "" || s.observing != "s1" {
		t.Fatalf("closed entry Enter: picker=%q observing=%q", s.picker, s.observing)
	}
	if footer := strings.Join(s.observationFooterLines(200, 24), "\n"); !strings.Contains(footer, "status:closed") {
		t.Errorf("closed observation footer missing status:closed: %q", footer)
	}
	if lines := s.subagentTranscriptLines(st1, ""); len(lines) == 0 {
		t.Errorf("closed view lost retained transcript")
	}
	// The task prompt panel still works on the closed view.
	s.handleKeyName(context.Background(), "alt+down", 0, nil)
	if !s.subPrompt.expanded {
		t.Errorf("prompt panel did not expand on closed entry")
	}
	// Esc returns to main.
	s.handleKeyName(context.Background(), "escape", 0, nil)
	if s.observing != "" {
		t.Errorf("Esc on closed view left observing=%q", s.observing)
	}

	// Re-open the closed entry and drop it with app.subagent.close.
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	s.handleKeyName(context.Background(), "enter", 0, nil)
	if s.observing != "s1" {
		t.Fatalf("reopen closed entry observing=%q", s.observing)
	}
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.subagentByID("s1") != nil {
		t.Errorf("closed entry not dropped by Alt+W")
	}
	if s.observing != "" {
		t.Errorf("dropping closed entry left observing=%q", s.observing)
	}
	if active := s.activeSubagentIDs(); len(active) != 1 || active[0] != "s2" {
		t.Errorf("active after dropping closed history = %v", active)
	}

	// New main turn/session reset clears closed history too.
	finishSubagentForTest(s, "s2", "reviewer", "done")
	s.closeSubagentTab("s2")
	if s.closedSubagentCount() != 1 {
		t.Fatalf("closed history before reset = %d", s.closedSubagentCount())
	}
	s.resetSubagents()
	if s.subagents != nil || len(s.subagentOrder) != 0 || s.closedSubagentCount() != 0 {
		t.Errorf("reset did not clear closed history: order=%v", s.subagentOrder)
	}
}

func TestSubagentClosedHistoryCap(t *testing.T) {
	s := newSubagentTestSession(t)
	total := maxClosedSubagentHistory + 8
	for i := 1; i <= total; i++ {
		id := fmt.Sprintf("s%d", i)
		startSubagent(t, s, core.SubagentInfo{ID: id, Role: "helper", Prompt: "task"})
		finishSubagentForTest(s, id, "helper", "done")
		if !s.closeSubagentTab(id) {
			t.Fatalf("closeSubagentTab(%s) failed", id)
		}
	}
	if got := s.closedSubagentCount(); got != maxClosedSubagentHistory {
		t.Errorf("closed history = %d, want cap %d", got, maxClosedSubagentHistory)
	}
	for i := 1; i <= total-maxClosedSubagentHistory; i++ {
		if s.subagentByID(fmt.Sprintf("s%d", i)) != nil {
			t.Errorf("oldest closed s%d was not dropped", i)
		}
	}
	for i := total - maxClosedSubagentHistory + 1; i <= total; i++ {
		st := s.subagentByID(fmt.Sprintf("s%d", i))
		if st == nil || !st.closed {
			t.Errorf("newest closed s%d missing", i)
		}
	}
	if tab, _ := s.buildSubagentTabBar(200); tab != "" {
		t.Errorf("tab bar shown with only closed history: %q", tab)
	}
}

// TestSubagentMainCloseAllFinishedTabs exercises the main-tab branch of
// app.subagent.close exhaustively: one press closes every open finished tab
// (done/error/timeout/aborted) at once, leaves running tabs and parents with
// running descendants, keeps closed history, preserves the main draft,
// transcript, prompt history and usage, and is a no-op when nothing finished
// is open (REQ-TUI-036, SPEC-T §2.1.9 е).
func TestSubagentMainCloseAllFinishedTabs(t *testing.T) {
	s := newSubagentTestSession(t)
	finish := func(id, role, status string) {
		s.handleStreamEvent(core.Event{
			Type: core.EventSubagentEnd, AgentID: id, AgentRole: role,
			Subagent: &core.SubagentInfo{ID: id, Role: role, Model: "p/m", Depth: 1, Status: status, MaxSteps: 5},
		})
	}

	// Main with no subagents: a no-op.
	if s.closeActiveSubagentTab() {
		t.Fatal("closeActiveSubagentTab reported a close with no subagents")
	}
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" || len(s.subagentOrder) != 0 || s.closedSubagentCount() != 0 {
		t.Fatalf("main close with no subagents changed state: observing=%q order=%v closed=%d", s.observing, s.subagentOrder, s.closedSubagentCount())
	}

	// Main state that must survive the close action unchanged.
	s.recordPrompt("first main prompt")
	s.transcript = append(s.transcript, "main transcript line")
	s.editBuffer = []rune("unsent draft")
	s.cursor = len("unsent")
	s.liveUsage = core.Usage{InputTokens: 10, OutputTokens: 20, TotalTokens: 30}
	s.childUsage = core.Usage{InputTokens: 40, OutputTokens: 50, TotalTokens: 90}
	transcriptBefore := append([]string(nil), s.transcript...)
	promptHistoryBefore := append([]string(nil), s.promptHistory...)
	liveUsageBefore := s.liveUsage
	childUsageBefore := s.childUsage

	// Close one finished tab from its observation tab first, so the main
	// batch close has an existing closed-history entry to preserve.
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "one"})
	s.handleStreamEvent(core.Event{Type: core.EventTextDelta, AgentID: "s1", Delta: "s1 retained output"})
	finish("s1", "helper", "done")
	s.selectSubagentTab("s1")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Fatalf("closing observed s1 left observing=%q", s.observing)
	}
	if st := s.subagentByID("s1"); st == nil || !st.closed {
		t.Fatalf("s1 not kept as closed history: %+v", st)
	}

	// Three more finished tabs with every terminal status plus two running
	// tabs; all finished ones must close in a single main-tab Alt+W.
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	startSubagent(t, s, core.SubagentInfo{ID: "s3", Role: "worker"})
	startSubagent(t, s, core.SubagentInfo{ID: "s4", Role: "tester"})
	startSubagent(t, s, core.SubagentInfo{ID: "s5", Role: "writer"})
	startSubagent(t, s, core.SubagentInfo{ID: "s6", Role: "runner"})
	finish("s2", "reviewer", "error")
	finish("s3", "worker", "timeout")
	finish("s4", "tester", "aborted")

	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Errorf("main batch close left observing=%q", s.observing)
	}
	if active := s.activeSubagentIDs(); len(active) != 2 || active[0] != "s5" || active[1] != "s6" {
		t.Errorf("active after main batch close = %v, want [s5 s6]", active)
	}
	for _, id := range []string{"s1", "s2", "s3", "s4"} {
		st := s.subagentByID(id)
		if st == nil || !st.closed {
			t.Errorf("%s not kept as closed history after main batch close: %+v", id, st)
		}
	}
	for _, id := range []string{"s5", "s6"} {
		st := s.subagentByID(id)
		if st == nil || st.closed {
			t.Errorf("running %s was closed by main batch close: %+v", id, st)
		}
	}
	wantOrder := []string{"s1", "s2", "s3", "s4", "s5", "s6"}
	if strings.Join(s.subagentOrder, ",") != strings.Join(wantOrder, ",") {
		t.Errorf("subagent order after main batch close = %v, want %v", s.subagentOrder, wantOrder)
	}
	if tab, _ := s.buildSubagentTabBar(200); tab != "1 main | 2 s5 writer ● | 3 s6 runner ●" {
		t.Errorf("tab bar after main batch close = %q", tab)
	}
	footer := strings.Join(s.fullFooterLines(200), "\n")
	if !strings.Contains(footer, "sub:2") || strings.Contains(footer, "sub:6") {
		t.Errorf("main badge after batch close = %q, want active-only sub:2", footer)
	}
	if string(s.editBuffer) != "unsent draft" || s.cursor != len("unsent") {
		t.Errorf("main editor draft changed: buffer=%q cursor=%d", s.editBuffer, s.cursor)
	}
	if strings.Join(s.transcript, "\n") != strings.Join(transcriptBefore, "\n") {
		t.Errorf("main transcript changed by batch close: %v", s.transcript)
	}
	if strings.Join(s.promptHistory, "\n") != strings.Join(promptHistoryBefore, "\n") {
		t.Errorf("main prompt history changed by batch close: %v", s.promptHistory)
	}
	if s.liveUsage != liveUsageBefore || s.childUsage != childUsageBefore {
		t.Errorf("main usage changed by batch close: live=%+v child=%+v", s.liveUsage, s.childUsage)
	}
	if !s.subagentTabClosable("s5") && s.subagentByID("s5").closed {
		t.Errorf("running s5 reported closed")
	}

	// The picker keeps the fixed order and shows finished entries as closed
	// and the remaining running tabs as running.
	s.handleKeyName(context.Background(), "alt+a", 0, nil)
	if s.picker != "subagents" || strings.Join(s.pickerSubagentIDs, ",") != strings.Join(wantOrder, ",") {
		t.Fatalf("picker after batch close: picker=%q ids=%v", s.picker, s.pickerSubagentIDs)
	}
	for i, id := range wantOrder {
		switch {
		case i < 4:
			if !strings.Contains(s.pickerItems[i], id+" ") || !strings.Contains(s.pickerItems[i], " closed ") {
				t.Errorf("picker item for closed %s = %q", id, s.pickerItems[i])
			}
		default:
			if !strings.Contains(s.pickerItems[i], " running ") {
				t.Errorf("picker item for running %s = %q", id, s.pickerItems[i])
			}
		}
	}
	s.handleKeyName(context.Background(), "escape", 0, nil)

	// Nothing finished is open now: another main Alt+W is a no-op and does
	// not drop closed history or touch the running tabs.
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 2 || active[0] != "s5" || active[1] != "s6" {
		t.Errorf("no-op main close changed active tabs: %v", active)
	}
	if s.closedSubagentCount() != 4 || len(s.subagentOrder) != 6 {
		t.Errorf("no-op main close changed closed history: closed=%d order=%v", s.closedSubagentCount(), s.subagentOrder)
	}

	// Finishing the remaining tabs and pressing Alt+W on main closes them
	// too: no active tabs, hidden tab bar, collapsed task prompt panel.
	finish("s5", "writer", "done")
	finish("s6", "runner", "done")
	s.subPrompt.expanded = true
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("active after closing remaining finished tabs = %v, want none", active)
	}
	if s.closedSubagentCount() != 6 {
		t.Errorf("closed history after closing all = %d, want 6", s.closedSubagentCount())
	}
	if tab, _ := s.buildSubagentTabBar(200); tab != "" {
		t.Errorf("tab bar remained with only closed history: %q", tab)
	}
	if s.subPrompt.expanded {
		t.Errorf("task prompt panel remained expanded after closing all tabs")
	}
	if string(s.editBuffer) != "unsent draft" {
		t.Errorf("main editor draft lost after closing all: %q", s.editBuffer)
	}
	if strings.Join(s.transcript, "\n") != strings.Join(transcriptBefore, "\n") {
		t.Errorf("main transcript changed after closing all: %v", s.transcript)
	}

	// A final main Alt+W with only closed history is a no-op (history stays).
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.closedSubagentCount() != 6 || len(s.subagentOrder) != 6 {
		t.Errorf("main Alt+W dropped closed history: closed=%d order=%v", s.closedSubagentCount(), s.subagentOrder)
	}

	// Nested tabs: a finished leaf closes, while its finished parent with a
	// running child stays; once the child finishes, both close together.
	startSubagent(t, s, core.SubagentInfo{ID: "s7", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s7.1", Role: "reviewer"})
	startSubagent(t, s, core.SubagentInfo{ID: "s7.2", Role: "tester"})
	finish("s7", "helper", "done")
	finish("s7.2", "tester", "done")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 2 || active[0] != "s7" || active[1] != "s7.1" {
		t.Errorf("active after nested main close = %v, want [s7 s7.1]", active)
	}
	if st := s.subagentByID("s7"); st == nil || st.closed {
		t.Errorf("finished parent with running child was closed: %+v", st)
	}
	if st := s.subagentByID("s7.2"); st == nil || !st.closed {
		t.Errorf("finished nested leaf s7.2 was not closed: %+v", st)
	}
	finish("s7.1", "reviewer", "done")
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("active after nested child finished and main close = %v, want none", active)
	}
	for _, id := range []string{"s7", "s7.1"} {
		if st := s.subagentByID(id); st == nil || !st.closed {
			t.Errorf("nested finished %s was not closed: %+v", id, st)
		}
	}
}

// TestSubagentMainCloseAllFinishedTabsHistoryCap checks that closing more
// finished tabs in one main-tab action enforces the closed-history cap (32)
// by dropping the oldest closed entries first (REQ-TUI-036).
func TestSubagentMainCloseAllFinishedTabsHistoryCap(t *testing.T) {
	s := newSubagentTestSession(t)
	total := maxClosedSubagentHistory + 8
	for i := 1; i <= total; i++ {
		id := fmt.Sprintf("s%d", i)
		startSubagent(t, s, core.SubagentInfo{ID: id, Role: "helper"})
		finishSubagentForTest(s, id, "helper", "done")
	}
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("active after batch close cap = %v, want none", active)
	}
	if got := s.closedSubagentCount(); got != maxClosedSubagentHistory {
		t.Errorf("closed history after batch close = %d, want %d", got, maxClosedSubagentHistory)
	}
	// The oldest 8 closed entries must be dropped; the newest 32 survive in
	// their original order.
	for i := 1; i <= total-maxClosedSubagentHistory; i++ {
		if st := s.subagentByID(fmt.Sprintf("s%d", i)); st != nil {
			t.Errorf("oldest closed entry s%d not dropped: %+v", i, st)
		}
	}
	want := make([]string, 0, maxClosedSubagentHistory)
	for i := total - maxClosedSubagentHistory + 1; i <= total; i++ {
		id := fmt.Sprintf("s%d", i)
		want = append(want, id)
		st := s.subagentByID(id)
		if st == nil || !st.closed {
			t.Errorf("newest closed entry %s missing/not closed: %+v", id, st)
		}
	}
	if strings.Join(s.subagentOrder, ",") != strings.Join(want, ",") {
		t.Errorf("order after batch close cap = %v, want %v", s.subagentOrder, want)
	}
}

// TestSubagentMainCloseKeybindingRemapAndDisable pins that app.subagent.close
// follows the configured keybinding: the default Alt+W stops acting after a
// remap, a remapped combination closes all finished tabs on main, an empty
// binding list disables the action entirely, and an expanded main prompt
// panel does not block the action (REQ-TUI-002, REQ-TUI-036).
func TestSubagentMainCloseKeybindingRemapAndDisable(t *testing.T) {
	s := newSubagentTestSession(t)
	finish := func(id, role string) {
		finishSubagentForTest(s, id, role, "done")
	}
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer"})
	finish("s1", "helper")
	finish("s2", "reviewer")

	// Remap to Alt+Q: Alt+W must no longer close; Alt+Q closes all finished
	// tabs on main even while the main prompt panel is expanded.
	s.bindings.Bindings["app.subagent.close"] = []string{"alt+q"}
	if got := s.keyAction("alt+w"); got != "" {
		t.Fatalf("remapped action still bound to old Alt+W: %q", got)
	}
	if got := s.keyAction("alt+q"); got != "app.subagent.close" {
		t.Fatalf("remapped Alt+Q action = %q, want app.subagent.close", got)
	}
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 2 {
		t.Fatalf("old Alt+W still closed tabs after remap: active=%v", active)
	}
	s.mainPrompt.expanded = true
	s.handleKeyName(context.Background(), "alt+q", 0, nil)
	if active := s.activeSubagentIDs(); len(active) != 0 {
		t.Errorf("remapped Alt+Q did not close all finished tabs: active=%v", active)
	}
	if !s.mainPrompt.expanded {
		t.Errorf("closing finished tabs collapsed the expanded main prompt panel")
	}
	s.mainPrompt.expanded = false

	// Disable the action: neither the old default nor the remapped key acts.
	startSubagent(t, s, core.SubagentInfo{ID: "s3", Role: "worker"})
	startSubagent(t, s, core.SubagentInfo{ID: "s4", Role: "tester"})
	finish("s3", "worker")
	finish("s4", "tester")
	s.bindings.Bindings["app.subagent.close"] = []string{}
	for _, key := range []string{"alt+w", "alt+q"} {
		if got := s.keyAction(key); got != "" {
			t.Errorf("disabled action still bound to %s: %q", key, got)
		}
		s.handleKeyName(context.Background(), key, 0, nil)
		if active := s.activeSubagentIDs(); len(active) != 2 {
			t.Errorf("disabled action key %s closed tabs: active=%v", key, active)
		}
	}
}

// TestSubagentTabSelectionHelpers covers tab navigation, stale observation
// cleanup and search/picker interactions around closing subagent tabs
// (REQ-TUI-030..032, REQ-TUI-036).
func TestSubagentTabSelectionHelpers(t *testing.T) {
	if got := subagentStatus(&subagentState{}); got != "running" {
		t.Errorf("empty subagent status = %q, want running", got)
	}
	if got := subagentRole(&subagentState{}); got != "-" {
		t.Errorf("empty subagent role = %q, want -", got)
	}
	s := newSubagentTestSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Prompt: "first"})
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Prompt: "second"})

	// Invalid direct selection is ignored; number selection covers main,
	// both tabs and out-of-range numbers.
	s.selectSubagentTab("missing")
	if s.observing != "" {
		t.Errorf("invalid tab selection set observing=%q", s.observing)
	}
	s.selectSubagentTabNumber(1)
	if s.observing != "" {
		t.Errorf("Alt+1/tab1 observing=%q, want main", s.observing)
	}
	s.selectSubagentTabNumber(2)
	if s.observing != "s1" {
		t.Errorf("tab2 observing=%q, want s1", s.observing)
	}
	s.selectSubagentTabNumber(3)
	if s.observing != "s2" {
		t.Errorf("tab3 observing=%q, want s2", s.observing)
	}
	s.selectSubagentTabNumber(9)
	if s.observing != "s2" {
		t.Errorf("out-of-range tab9 changed observing=%q", s.observing)
	}
	s.selectSubagentTabNumber(0)
	if s.observing != "" {
		t.Errorf("tab0 observing=%q, want main", s.observing)
	}

	// Tab cycling includes main and wraps in both directions.
	s.cycleSubagentTab(-1)
	if s.observing != "s2" {
		t.Errorf("cycle -1 from main observing=%q, want s2", s.observing)
	}
	s.cycleSubagentTab(1)
	if s.observing != "" {
		t.Errorf("cycle +1 from s2 observing=%q, want main", s.observing)
	}

	// Selecting a tab closes an open subagent picker.
	s.openSubagentPicker()
	s.selectSubagentTab("s1")
	if s.observing != "s1" || s.picker != "" || len(s.pickerItems) != 0 {
		t.Errorf("select tab with picker open: observing=%q picker=%q items=%v", s.observing, s.picker, s.pickerItems)
	}

	// A stale observation id is cleared; a valid one stays.
	s.observing = "ghost"
	if s.openSubagentObservation() {
		t.Errorf("stale observation reported open")
	}
	if s.observing != "" {
		t.Errorf("stale observation left observing=%q", s.observing)
	}
	s.selectSubagentTab("s1")
	if !s.openSubagentObservation() {
		t.Errorf("valid observation not detected")
	}

	// Closing an observed tab while the transcript search overlay is open
	// resets search state and returns to main.
	s.searchOpen = true
	s.searchQuery = "output"
	s.searchIdx = 3
	finishSubagentForTest(s, "s1", "helper", "done")
	s.selectSubagentTab("s1") // selection refreshes matches while search is open
	s.handleKeyName(context.Background(), "alt+w", 0, nil)
	if s.observing != "" {
		t.Errorf("closing searched observed tab left observing=%q", s.observing)
	}
	if s.searchIdx != 0 || len(s.searchMatches) != 0 {
		t.Errorf("closing searched observed tab left search state idx=%d matches=%v", s.searchIdx, s.searchMatches)
	}
}

// EOF: "subagent_test.go"
