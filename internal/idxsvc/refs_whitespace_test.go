// File: "refs_whitespace_test.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// refsQueryRecorder records the request that reaches the provider boundary.
type refsQueryRecorder struct {
	queries []string
}

func (*refsQueryRecorder) Decl() Decl {
	return Decl{ID: "refs-test", Contract: ContractVersion, Languages: map[string][]string{"go": {"go"}},
		Kinds: []string{"ref"}, Actions: []string{"query"}}
}

func (p *refsQueryRecorder) Call(_ context.Context, _ string, params map[string]any) (json.RawMessage, error) {
	query, _ := params["query"].(string)
	p.queries = append(p.queries, query)
	return json.RawMessage(`{"status":"complete","records":[]}`), nil
}

func newRefsQueryRegistry(t *testing.T) (*Registry, *refsQueryRecorder) {
	t.Helper()
	r, p := NewRegistry(Options{}), &refsQueryRecorder{}
	if err := r.Add(p); err != nil {
		t.Fatal(err)
	}
	return r, p
}

func TestRunRefsPreservesLiteralWhitespace(t *testing.T) {
	r, p := newRefsQueryRegistry(t)
	for _, tc := range []struct{ action, input, want string }{
		{"refs", " \tProbe  ", " \tProbe  "},
		{"search", " Probe ", "Probe"},
		{"sym", " Probe ", "Probe"},
		{"file", " Probe.go ", "Probe.go"},
	} {
		p.queries = nil
		if _, err := r.Run(context.Background(), Request{Action: tc.action, Query: tc.input}); err != nil {
			t.Fatal(err)
		}
		if len(p.queries) != 1 || p.queries[0] != tc.want {
			t.Errorf("%s provider queries = %q, want [%q]", tc.action, p.queries, tc.want)
		}
	}
}

func TestMCPRefsPreservesLiteralWhitespace(t *testing.T) {
	r, p := newRefsQueryRegistry(t)
	for _, tc := range []struct{ tool, args, want string }{
		{"refs", `{"name":" Probe  ","query":"ignored"}`, " Probe  "},
		{"refs", `{"name":"\t ","query":"\tProbe "}`, "\tProbe "},
		{"search", `{"query":" Probe ","name":"ignored"}`, "Probe"},
		{"symbol", `{"name":" Probe ","query":"ignored"}`, "Probe"},
	} {
		p.queries = nil
		if text, isErr := callMCPTool(context.Background(), r, tc.tool, json.RawMessage(tc.args)); isErr {
			t.Fatalf("%s: %s", tc.tool, text)
		}
		if len(p.queries) != 1 || p.queries[0] != tc.want {
			t.Errorf("%s %s: provider queries = %q, want [%q]", tc.tool, tc.args, p.queries, tc.want)
		}
	}
}

func TestRefsRejectsBlankQuery(t *testing.T) {
	r, p := newRefsQueryRegistry(t)
	ctx := context.Background()
	for _, blank := range []string{"", " \t\u00a0"} {
		if _, err := r.Run(ctx, Request{Action: "refs", Query: blank}); !errors.Is(err, ErrInvalidArgument) {
			t.Errorf("refs %q: error = %v, want ErrInvalidArgument", blank, err)
		}
	}
	for _, args := range []string{`{}`, `{"name":" \t\u00a0","query":"  "}`} {
		text, isErr := callMCPTool(ctx, r, "refs", json.RawMessage(args))
		if !isErr || !strings.Contains(text, "requires a query") {
			t.Errorf("MCP refs %s: output=%q error=%t, want missing-query error", args, text, isErr)
		}
	}
	if len(p.queries) != 0 {
		t.Errorf("blank refs called provider with %q", p.queries)
	}
}

// EOF: "refs_whitespace_test.go"
