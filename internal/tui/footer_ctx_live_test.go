// File: "footer_ctx_live_test.go"

package tui

import (
	"context"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/markdown"
)

// newLiveCtxSession builds a session with a 128K model window and a committed
// history that estimates to 1000 tokens (0.8%/128K).
func newLiveCtxSession(t *testing.T) *session {
	t.Helper()
	s := setupTestSession(t)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m": {ContextWindow: 128000},
		}},
	}
	cfg.DefaultModel = "p/m"
	s.cfg = cfg
	s.opts.Config = cfg
	s.modelRef = "p/m"
	s.execDone = make(chan execOutcome, 1)
	s.history = []llm.Message{{Role: "user", Content: strings.Repeat("h", 4000)}}
	return s
}

func TestFooterBaseContext(t *testing.T) {
	s := newLiveCtxSession(t)
	calls := 0
	s.opts.BaseContextTokens = func(string, bool, string, string) int { calls++; return 6400 }
	check := func(want string) {
		t.Helper()
		if got := s.contextUsageText(); got != want {
			t.Fatalf("context = %q, want %q", got, want)
		}
	}
	check("~5.8%/128K")
	check("~5.8%/128K")
	if calls != 1 || s.usage.InputTokens != 0 || s.usage.RequestBytes != 0 {
		t.Fatal("estimate was not cached or changed accounting")
	}
	s.busy = true
	s.noteLiveUsage(core.Usage{InputTokens: 640})
	check("0.5%/128K")
	s.handleStreamEvent(core.Event{Type: core.EventSubagentEnd, Subagent: &core.SubagentInfo{
		ID: "s1", Depth: 1, Usage: core.Usage{InputTokens: 10000},
	}})
	s.noteLiveUsage(core.Usage{InputTokens: 11280})
	check("0.5%/128K")
	s.finishExec(context.Background(), execOutcome{res: core.Result{Messages: s.history}})
	check("0.5%/128K")
	s.handleNewSession()
	check("~5.0%/128K")
	s.setWebTools(true)
	check("~5.0%/128K")
	s.modelRef = "p/other"
	check("~5.0%/128K")
	if calls < 3 {
		t.Fatal("stale base after web or model change")
	}
}

// TestFooterCtxUpdatesWhileBusyFromUsageEvents is the BUG 0076 regression:
// The context fill (<used>%/<total>) used to stay frozen for the whole Run because it only
// read the committed history. It must follow the latest provider call as
// cumulative core.EventUsage events arrive, without summing earlier steps.
func TestFooterCtxUpdatesWhileBusyFromUsageEvents(t *testing.T) {
	s := newLiveCtxSession(t)
	ctx := context.Background()
	release := make(chan struct{})
	s.opts.Executor = func(_ context.Context, _ string, _ []llm.ContentBlock, _ []llm.Message, _ core.PermissionMode, _ string, _ core.Approver, onEvent func(core.Event)) (core.Result, error) {
		onEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{InputTokens: 4000, OutputTokens: 1000, TotalTokens: 5000}})
		<-release
		onEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{InputTokens: 12000, OutputTokens: 2000, TotalTokens: 14000}})
		return core.Result{Text: "done", Messages: []llm.Message{
			{Role: "user", Content: strings.Repeat("h", 4000)},
			{Role: "assistant", Content: strings.Repeat("a", 32000)},
		}}, nil
	}
	waitForCtx := func(want string) {
		t.Helper()
		deadline := time.Now().Add(5 * time.Second)
		for {
			s.drainExecEvents()
			if s.contextUsageText() == want {
				return
			}
			if time.Now().After(deadline) {
				t.Fatalf("busy ctx = %q, want %q", s.contextUsageText(), want)
			}
			time.Sleep(time.Millisecond)
		}
	}
	s.startExec(ctx, "task")
	if !s.busy || s.execDone == nil {
		t.Fatalf("startExec left busy=%v execDone=%v", s.busy, s.execDone)
	}
	// Before the first provider call of the Run the committed history is shown.
	if got := s.contextUsageText(); got != "0.8%/128K" {
		t.Fatalf("busy ctx before first usage = %q, want history estimate 0.8%%/128K", got)
	}
	waitForCtx("3.9%/128K")
	line1 := s.fullFooterLines(200)[0]
	if !strings.Contains(line1, "p/m 3.9%/128K") {
		t.Errorf("busy footer line 1 = %q, want 3.9%%/128K right after model:", line1)
	}
	if strings.Contains(line1, "ctx:") {
		t.Errorf("busy footer line 1 still uses ctx: label: %q", line1)
	}
	if compact := s.compactFooterLines(80, 24)[0]; !strings.Contains(compact, " 3.9%/128K") {
		t.Errorf("busy compact footer = %q, want 3.9%%/128K", compact)
	}
	if narrow := s.compactFooterLines(40, 10)[0]; markdown.VisibleWidth(narrow) > 40 {
		t.Errorf("narrow busy compact footer exceeds cols: %q", narrow)
	}
	close(release)
	waitForCtx("7.0%/128K")
	out := <-s.execDone
	if out.err != nil {
		t.Fatalf("executor error: %v", out.err)
	}
	s.finishExec(ctx, out)
	if s.busy || s.liveContext != 0 {
		t.Fatalf("finishExec left busy=%v liveContext=%d", s.busy, s.liveContext)
	}
	if got := s.contextUsageText(); got != "7.0%/128K" {
		t.Errorf("ctx after completion = %q, want final 7.0%%/128K", got)
	}
}

// TestContextFillTokensUsesLatestCallDelta checks that cumulative Run usage
// yields the latest provider call context (input plus output), never the sum
// of all steps.
func TestContextFillTokensUsesLatestCallDelta(t *testing.T) {
	cases := []struct {
		name       string
		prev, cur  core.Usage
		wantTokens int
	}{
		{"first call", core.Usage{}, core.Usage{InputTokens: 4000, OutputTokens: 1000, TotalTokens: 5000}, 5000},
		{"second call delta", core.Usage{InputTokens: 4000, OutputTokens: 1000, TotalTokens: 5000},
			core.Usage{InputTokens: 12000, OutputTokens: 2000, TotalTokens: 14000}, 9000},
		{"total fallback", core.Usage{TotalTokens: 100}, core.Usage{TotalTokens: 900}, 800},
		{"no increase", core.Usage{InputTokens: 10, OutputTokens: 2}, core.Usage{InputTokens: 10, OutputTokens: 2}, 0},
	}
	for _, tc := range cases {
		if got := contextFillTokens(tc.prev, tc.cur); got != tc.wantTokens {
			t.Errorf("%s: contextFillTokens = %d, want %d", tc.name, got, tc.wantTokens)
		}
	}
}

// TestFooterCtxIdleAndPromptStatesIgnoreLiveValue keeps the idle, picker,
// approval and redaction footer states on the committed history: only a busy
// Run uses the live provider-reported context fill.
func TestFooterCtxIdleAndPromptStatesIgnoreLiveValue(t *testing.T) {
	s := newLiveCtxSession(t)
	s.liveContext = 9000
	states := []struct {
		name  string
		apply func(*session)
	}{
		{"idle", func(s *session) { s.busy, s.picker, s.pendingApproval, s.pendingRedaction = false, "", nil, nil }},
		{"picker", func(s *session) { s.busy, s.picker, s.pendingApproval, s.pendingRedaction = false, "model", nil, nil }},
		{"approval", func(s *session) {
			s.busy, s.picker = false, ""
			s.pendingApproval = &approvalCall{req: core.ApprovalRequest{Tool: "bash"}}
		}},
		{"redaction", func(s *session) {
			s.busy, s.picker = false, ""
			s.pendingApproval = nil
			s.pendingRedaction = &redactionCall{}
		}},
	}
	for _, st := range states {
		st.apply(s)
		if got := s.contextUsageText(); got != "0.8%/128K" {
			t.Errorf("%s: ctx = %q, want committed history 0.8%%/128K", st.name, got)
		}
	}
	// Inside a Run an approval prompt keeps the live context fill on line 1.
	s.busy = true
	s.pendingRedaction = nil
	s.pendingApproval = &approvalCall{req: core.ApprovalRequest{Tool: "bash"}}
	if line1 := s.fullFooterLines(200)[0]; !strings.Contains(line1, "m 7.0%/128K") {
		t.Errorf("busy approval footer line 1 = %q, want live 7.0%%/128K", line1)
	}
}

// EOF: "footer_ctx_live_test.go"

// TestFooterCtxResetsOnAutoCompaction is the BUG 0119 regression: automatic
// compaction replaces the measured history, so the footer must drop the stale
// pre-compaction fill (which can exceed 100%) and show the local estimate until
// the next usage event arrives, and keep the estimate when the turn ends
// without usage after compaction.
func TestFooterCtxResetsOnAutoCompaction(t *testing.T) {
	s := newLiveCtxSession(t)
	s.opts.BaseContextTokens = func(string, bool, string, string) int { return 6400 }
	s.busy = true
	s.handleStreamEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{
		InputTokens: 1400000, OutputTokens: 1000, TotalTokens: 1401000,
	}})
	if got := s.contextUsageText(); got != "1094.5%/128K" {
		t.Fatalf("pre-compaction ctx = %q, want 1094.5%%/128K", got)
	}
	s.handleStreamEvent(core.Event{Type: core.EventCompact, Delta: "auto", ContextTokens: 1000})
	if got := s.contextUsageText(); got != "~5.8%/128K" {
		t.Fatalf("ctx after compaction = %q, want local estimate ~5.8%%/128K", got)
	}
	if line := s.fullFooterLines(200)[0]; !strings.Contains(line, " ~5.8%/128K") {
		t.Errorf("busy footer after compaction = %q, want estimate", line)
	}
	s.handleStreamEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{
		InputTokens: 1408000, OutputTokens: 1500, TotalTokens: 1409500,
	}})
	if got := s.contextUsageText(); got != "6.6%/128K" {
		t.Fatalf("ctx after post-compaction usage = %q, want 6.6%%/128K", got)
	}
	s.finishExec(context.Background(), execOutcome{res: core.Result{
		Messages: []llm.Message{{Role: "user", Content: strings.Repeat("h", 4000)}},
		Outcome:  core.Outcome{Compactions: 1},
	}})
	if got := s.contextUsageText(); got != "6.6%/128K" {
		t.Errorf("ctx after compacted turn = %q, want measured 6.6%%/128K", got)
	}
}

// TestFooterCtxCompactedTurnWithoutUsageFallsBackToEstimate covers a turn that
// auto-compacted and then ended without a usage event (abort/provider error):
// the committed history is compacted, so the footer must use the estimate
// instead of the stale pre-compaction measurement.
func TestFooterCtxCompactedTurnWithoutUsageFallsBackToEstimate(t *testing.T) {
	s := newLiveCtxSession(t)
	s.opts.BaseContextTokens = func(string, bool, string, string) int { return 6400 }
	compacted := []llm.Message{{Role: "user", Content: strings.Repeat("h", 4000)}}
	s.busy = true
	s.handleStreamEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{
		InputTokens: 1400000, OutputTokens: 1000, TotalTokens: 1401000,
	}})
	s.finishExec(context.Background(), execOutcome{
		err: context.Canceled,
		res: core.Result{Messages: compacted, Outcome: core.Outcome{Compactions: 1}},
	})
	if got := s.contextUsageText(); got != "~5.8%/128K" {
		t.Fatalf("ctx after compacted error = %q, want estimate ~5.8%%/128K", got)
	}

	s2 := newLiveCtxSession(t)
	s2.opts.BaseContextTokens = func(string, bool, string, string) int { return 6400 }
	s2.busy = true
	s2.handleStreamEvent(core.Event{Type: core.EventUsage, Usage: core.Usage{
		InputTokens: 1400000, OutputTokens: 1000, TotalTokens: 1401000,
	}})
	s2.handleStreamEvent(core.Event{Type: core.EventCompact, Delta: "auto", ContextTokens: 1000})
	s2.finishExec(context.Background(), execOutcome{res: core.Result{
		Messages: compacted, Outcome: core.Outcome{Compactions: 1},
	}})
	if got := s2.contextUsageText(); got != "~5.8%/128K" {
		t.Fatalf("ctx after compacted turn without usage = %q, want estimate ~5.8%%/128K", got)
	}
}
