// File: "subagent_ctx_test.go"

package tui

import (
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/markdown"
)

// newSubagentCtxSession builds a session whose main model has a 128K window
// and whose subagent model has its own 200K window, so the subagent footer
// can be checked against the subagent model, not the main one.
func newSubagentCtxSession(t *testing.T) *session {
	t.Helper()
	s := newSubagentTestSession(t)
	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"p": {API: "openai-completions", BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{
			"m":   {ContextWindow: 128000},
			"sub": {ContextWindow: 200000},
		}},
	}
	cfg.DefaultModel = "p/m"
	s.cfg = cfg
	s.opts.Config = cfg
	s.modelRef = "p/m"
	return s
}

// TestSubagentObservationFooterCtxLiveAndFinal is the REQ-TUI-032 regression
// for the subagent ctx: field (SPEC-T §2.1.9): the observation footer shows
// the context fill of the subagent's own agent — updated by its cumulative
// usage events without summing earlier steps, kept final after the run ends,
// bounded by the context window of the subagent model — while the main
// footer keeps its own ctx:.
func TestSubagentObservationFooterCtxLiveAndFinal(t *testing.T) {
	s := newSubagentCtxSession(t)
	startSubagent(t, s, core.SubagentInfo{ID: "s1", Role: "helper", Model: "p/sub", Step: 1, MaxSteps: 5})
	st := s.subagentByID("s1")
	st.startedAt = time.Now().Add(-5 * time.Second)
	s.selectSubagentTab("s1")

	// Before any usage event the subagent footer still shows ctx: with the
	// subagent model window (fit-or-drop never drops it).
	line1 := s.fullObservationFooterLine1(st, 200)
	if !strings.Contains(line1, "model:p/sub  ctx:0.0%/200K  status:running") {
		t.Fatalf("observation footer line1 = %q, want ctx:0.0%%/200K right after model:", line1)
	}

	// First provider call: 4000 input + 1000 output of 200K.
	s.handleStreamEvent(core.Event{
		Type: core.EventUsage, AgentID: "s1",
		Usage: core.Usage{InputTokens: 4000, OutputTokens: 1000, TotalTokens: 5000},
	})
	if got := s.fullObservationFooterLine1(st, 200); !strings.Contains(got, "ctx:2.5%/200K") {
		t.Errorf("observation footer line1 after first usage = %q, want ctx:2.5%%/200K", got)
	}
	// The main footer keeps the main agent context (empty history -> 0.0%).
	if got := s.fullFooterLines(200)[0]; !strings.Contains(got, "ctx:0.0%/128K") {
		t.Errorf("main footer ctx changed by subagent usage: %q", got)
	}

	// Second provider call: the delta (9000 tokens) is the new context fill,
	// not the cumulative 14000 of both calls.
	s.handleStreamEvent(core.Event{
		Type: core.EventUsage, AgentID: "s1",
		Usage: core.Usage{InputTokens: 12000, OutputTokens: 2000, TotalTokens: 14000},
	})
	if got := s.fullObservationFooterLine1(st, 200); !strings.Contains(got, "ctx:4.5%/200K") {
		t.Errorf("observation footer line1 after second usage = %q, want ctx:4.5%%/200K", got)
	}
	compact := s.compactObservationFooterLine(st, 200)
	if !strings.Contains(compact, "sub:s1 helper running ctx:4.5%/200K") {
		t.Errorf("compact observation footer = %q, want ctx:4.5%%/200K after status", compact)
	}

	// The final status keeps the last provider call context.
	s.handleStreamEvent(core.Event{
		Type: core.EventSubagentEnd, AgentID: "s1",
		Subagent: &core.SubagentInfo{
			ID: "s1", Role: "helper", Model: "p/sub", Depth: 1, Status: "done", Step: 2, MaxSteps: 5,
			Usage: core.Usage{InputTokens: 12000, OutputTokens: 2000, TotalTokens: 14000},
		},
	})
	if got := s.fullObservationFooterLine1(st, 200); !strings.Contains(got, "ctx:4.5%/200K") ||
		!strings.Contains(got, "status:done") {
		t.Errorf("finished observation footer line1 = %q, want final ctx:4.5%%/200K and status:done", got)
	}

	// ctx: is mandatory: at the width of the minimal mandatory line the
	// optional fields drop, ctx: stays.
	mandatory := "sub:s1  model:p/sub  ctx:4.5%/200K  status:done"
	if got := s.fullObservationFooterLine1(st, markdown.VisibleWidth(mandatory)); got != mandatory {
		t.Errorf("narrow observation footer line1 = %q, want %q", got, mandatory)
	}

	// A subagent model without a configured window falls back to the default
	// 128K denominator, like the main footer.
	startSubagent(t, s, core.SubagentInfo{ID: "s2", Role: "reviewer", Model: "p/unknown", Step: 1, MaxSteps: 5})
	st2 := s.subagentByID("s2")
	s.handleStreamEvent(core.Event{
		Type: core.EventUsage, AgentID: "s2",
		Usage: core.Usage{InputTokens: 3200, OutputTokens: 3200, TotalTokens: 6400},
	})
	if got := s.fullObservationFooterLine1(st2, 200); !strings.Contains(got, "ctx:5.0%/128K") {
		t.Errorf("fallback observation footer line1 = %q, want ctx:5.0%%/128K", got)
	}
}

// EOF: "subagent_ctx_test.go"
