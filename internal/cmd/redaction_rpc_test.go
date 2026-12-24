// File: "redaction_rpc_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
)

func TestRPCApproveRedactionEmitsReplacements(t *testing.T) {
	var out bytes.Buffer
	s := &rpcSession{out: newJSONEventWriter(&out)}
	req := core.RedactionRequest{
		Candidates: []core.RedactionCandidateSummary{{
			Kind:  "PASSWORD",
			Count: 2,
			Replacements: []core.RedactionReplacement{
				{Value: "test-value-1", Replacement: "replacement-value-1"},
				{Value: "test-value-2", Replacement: "replacement-value-2"},
			},
		}},
		Total: 2,
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	dec, err := s.approveRedaction(ctx, req)
	if err != nil {
		t.Fatalf("approveRedaction: %v", err)
	}
	if dec.Action != core.RedactionActionCancel || dec.Scope != core.RedactionScopeOnce {
		t.Fatalf("cancelled decision = %+v", dec)
	}
	line := strings.TrimSpace(out.String())
	var event struct {
		Type       string `json:"type"`
		Total      int    `json:"total"`
		Candidates []struct {
			Kind         string `json:"kind"`
			Count        int    `json:"count"`
			Replacements []struct {
				Value       string `json:"value"`
				Replacement string `json:"replacement"`
			} `json:"replacements"`
		} `json:"candidates"`
	}
	if err := json.Unmarshal([]byte(line), &event); err != nil {
		t.Fatalf("event %q: %v", line, err)
	}
	if event.Type != "redaction_ask" || event.Total != 2 || len(event.Candidates) != 1 {
		t.Fatalf("event = %+v", event)
	}
	c := event.Candidates[0]
	if c.Kind != "PASSWORD" || c.Count != 2 || len(c.Replacements) != 2 {
		t.Fatalf("candidate = %+v", c)
	}
	if c.Replacements[0].Value != "test-value-1" || c.Replacements[0].Replacement != "replacement-value-1" ||
		c.Replacements[1].Value != "test-value-2" || c.Replacements[1].Replacement != "replacement-value-2" {
		t.Fatalf("replacements = %+v", c.Replacements)
	}
}

// EOF: "redaction_rpc_test.go"
