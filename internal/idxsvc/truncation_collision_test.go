// File: "truncation_collision_test.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"strings"
	"testing"
)

type collisionProvider struct {
	id, language string
	reply        string
}

func (p collisionProvider) Decl() Decl {
	return Decl{ID: p.id, Contract: ContractVersion, Languages: map[string][]string{p.language: {p.language}},
		Kinds: []string{"func"}, Actions: []string{"query"}}
}

func (p collisionProvider) Call(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	return json.RawMessage(p.reply), nil
}

func TestRunTruncationRedactionCollision(t *testing.T) {
	// These are synthetic labels, not credentials. Redaction reverses the
	// order of the shorter label and collapses the other two labels.
	const records = `{"status":"complete","records":[
		{"path":"b.go","start":1,"kind":"func","name":"Bearer synthetic-z"},
		{"path":"b.go","start":1,"kind":"func","name":"Bearer a"},
		{"path":"b.go","start":1,"kind":"func","name":"Bearer synthetic-a"},
		{"path":"b.go","start":1,"kind":"func","name":"Bearer synthetic-a"}]}`
	r := NewRegistry(Options{})
	for _, p := range []collisionProvider{
		{"fixture-go", "go", records},
		{"fixture-rs", "rs", `{"status":"complete","records":[{"path":"a.rs","start":1,"kind":"func","name":"Plain"}]}`},
	} {
		if err := r.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	for _, tc := range []struct {
		name, provider string
		limit          int
		truncated      bool
		names          []string
	}{
		{"bounded", "fixture-go", 2, true, []string{"Bearer a", "Bearer [redacted]"}},
		{"exact raw count", "fixture-go", 3, false, []string{"Bearer a", "Bearer [redacted]", "Bearer [redacted]"}},
		{"mixed raw prefix", "", 3, true, []string{"Plain", "Bearer a", "Bearer [redacted]"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			res, err := r.Run(t.Context(), Request{Action: "sym", Query: "probe", Limit: tc.limit, Provider: tc.provider})
			if err != nil {
				t.Fatal(err)
			}
			if cap(res.Records) != len(res.Records) {
				t.Errorf("public records cap=%d, want len=%d", cap(res.Records), len(res.Records))
			}
			var env queryEnvelope
			if err := json.Unmarshal(res.JSON, &env); err != nil {
				t.Fatal(err)
			}
			if res.Partial || res.Truncated != tc.truncated || env.Truncated != tc.truncated ||
				strings.HasSuffix(res.Text, "...[truncated]") != tc.truncated {
				t.Errorf("partial=%t, result/JSON/text truncation=%t/%t/%t, want complete with truncated=%t", res.Partial,
					res.Truncated, env.Truncated, strings.HasSuffix(res.Text, "...[truncated]"), tc.truncated)
			}
			for _, records := range [][]Record{res.Records, env.Records} {
				var names []string
				for _, rec := range records {
					names = append(names, rec.Name)
				}
				if !slices.Equal(names, tc.names) {
					t.Error("masked result does not match the raw ordered prefix")
				}
			}
		})
	}
	t.Run("structural error", func(t *testing.T) {
		r := NewRegistry(Options{})
		p := collisionProvider{"fixture-go", "go", strings.Replace(records, `"complete"`, `"partial"`, 1)}
		if err := r.Add(p); err != nil {
			t.Fatal(err)
		}
		res, err := r.Run(t.Context(), Request{Action: "sym", Query: "probe", Limit: 2})
		if !errors.Is(err, ErrPartial) || !res.Partial || !res.Truncated {
			t.Fatalf("structural result = partial %t, truncated %t, err %v", res.Partial, res.Truncated, err)
		}
		if cap(res.Records) != len(res.Records) {
			t.Errorf("public records cap=%d, want len=%d", cap(res.Records), len(res.Records))
		}
		if len(res.Records) != 2 || res.Records[0].Name != "Bearer a" || res.Records[1].Name != "Bearer [redacted]" {
			t.Error("masked result does not match the raw ordered prefix")
		}
	})
}

func TestRunTruncationExplicitProviderCut(t *testing.T) {
	r := NewRegistry(Options{})
	p := collisionProvider{"fixture-go", "go", `{"status":"complete","truncated":true,"records":[]}`}
	if err := r.Add(p); err != nil {
		t.Fatal(err)
	}
	res, err := r.Run(t.Context(), Request{Action: "sym", Query: "probe", Limit: 2})
	if !errors.Is(err, ErrPartial) || !res.Partial || !res.Truncated {
		t.Errorf("structural provider cut = partial %t, truncated %t, err %v", res.Partial, res.Truncated, err)
	}
	res, err = r.Run(t.Context(), Request{Action: "search", Query: "probe", Limit: 2})
	if err != nil || !res.Partial || !res.Truncated || !strings.Contains(res.Text, "partial: fixture-go: truncated") {
		t.Errorf("search provider cut = partial %t, truncated %t, err %v", res.Partial, res.Truncated, err)
	}
}

// EOF: "truncation_collision_test.go"
