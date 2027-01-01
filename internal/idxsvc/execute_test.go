// File: "execute_test.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"sync"
	"testing"
	"time"
)

// fakeCall records one provider call.
type fakeCall struct {
	op     string
	params map[string]any
}

// fakeProvider is a scripted index provider used by the facade tests.
type fakeProvider struct {
	decl  Decl
	mu    sync.Mutex
	calls []fakeCall
	reply map[string]json.RawMessage
	errs  map[string]error
	fn    func(ctx context.Context, op string, params map[string]any) (json.RawMessage, error)
}

// Decl returns the scripted declaration.
func (f *fakeProvider) Decl() Decl { return f.decl }

// Call records the call and returns the scripted reply or error.
func (f *fakeProvider) Call(ctx context.Context, op string, params map[string]any) (json.RawMessage, error) {
	f.mu.Lock()
	f.calls = append(f.calls, fakeCall{op: op, params: params})
	fn := f.fn
	reply := f.reply[op]
	err := f.errs[op]
	f.mu.Unlock()
	if fn != nil {
		return fn(ctx, op, params)
	}
	if err != nil {
		return nil, err
	}
	if reply != nil {
		return reply, nil
	}
	return json.RawMessage(`{"status":"complete"}`), nil
}

// callCount reports the number of recorded calls.
func (f *fakeProvider) callCount() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	return len(f.calls)
}

// lastCall returns the last recorded call.
func (f *fakeProvider) lastCall() fakeCall {
	f.mu.Lock()
	defer f.mu.Unlock()
	if len(f.calls) == 0 {
		return fakeCall{}
	}
	return f.calls[len(f.calls)-1]
}

// testDecl builds a valid provider declaration.
func testDecl(id string, langs map[string][]string) Decl {
	return Decl{
		ID:        id,
		Contract:  1,
		Languages: langs,
		Kinds:     []string{"function", "doc"},
		Actions:   []string{"build", "query", "status"},
	}
}

// goDecl is a declaration owning Go files.
func goDecl(id string) Decl { return testDecl(id, map[string][]string{"go": {"go"}}) }

// luaDecl is a declaration owning Lua files.
func luaDecl(id string) Decl { return testDecl(id, map[string][]string{"lua": {"lua"}}) }

// rawJSON marshals v into a raw JSON message.
func rawJSON(t *testing.T, v any) json.RawMessage {
	t.Helper()
	b, err := json.Marshal(v)
	if err != nil {
		t.Fatalf("marshal: %v", err)
	}
	return b
}

// queryReply builds a query reply message.
func queryReply(t *testing.T, status Status, recs []Record, truncated bool, warnings ...string) json.RawMessage {
	t.Helper()
	return rawJSON(t, map[string]any{
		"status":    status,
		"records":   recs,
		"truncated": truncated,
		"warnings":  warnings,
	})
}

// newTestRegistry registers the providers and fails on error.
func newTestRegistry(t *testing.T, providers ...Provider) *Registry {
	t.Helper()
	reg := NewRegistry(Options{})
	for _, p := range providers {
		if err := reg.Add(p); err != nil {
			t.Fatalf("Add(%s): %v", p.Decl().ID, err)
		}
	}
	reg.SetRoot("/work")
	return reg
}

// TestRunSingleProviderSearch checks the basic query path.
func TestRunSingleProviderSearch(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "b.go", Start: 5, End: 6, Kind: "function", Name: "Beta"},
				{Path: "a.go", Start: 1, End: 3, Kind: "function", Name: "Alpha"},
			}, false, "ok"),
		},
	}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "a"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Action != "search" || res.Partial || res.Truncated {
		t.Fatalf("unexpected result flags: %+v", res)
	}
	if got, want := res.Text, "a.go:1-3\nb.go:5-6"; got != want {
		t.Fatalf("text = %q, want %q", got, want)
	}
	if len(res.Records) != 2 || res.Records[0].Path != "a.go" {
		t.Fatalf("records not ordered: %+v", res.Records)
	}
	if res.Records[0].Provider != "go-idx" || res.Records[0].Language != "go" {
		t.Fatalf("record not enriched: %+v", res.Records[0])
	}
	var env queryEnvelope
	if err := json.Unmarshal(res.JSON, &env); err != nil {
		t.Fatalf("unmarshal envelope: %v", err)
	}
	if env.Status != StatusComplete || len(env.Records) != 2 || len(env.Warnings) != 1 {
		t.Fatalf("unexpected envelope: %+v", env)
	}
	if len(res.Providers) != 1 || res.Providers[0].ID != "go-idx" || res.Providers[0].Records != 2 {
		t.Fatalf("unexpected providers: %+v", res.Providers)
	}
	call := p.lastCall()
	if call.op != "query" || call.params["action"] != "search" || call.params["query"] != "a" || call.params["root"] != "/work" {
		t.Fatalf("unexpected call: %+v", call)
	}
}

// TestRunMergeDedupOrder merges two providers, drops duplicates and orders records.
func TestRunMergeDedupOrder(t *testing.T) {
	goP := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.go", Start: 10, End: 12, Kind: "function", Name: "A"},
				{Path: "a.go", Start: 10, End: 12, Kind: "function", Name: "A"},
			}, false),
		},
	}
	luaP := &fakeProvider{
		decl: luaDecl("lua-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "b.lua", Start: 1, End: 2, Kind: "function", Name: "B"},
				{Path: "a.lua", Line: 7, Kind: "ref", Name: "A"},
			}, false),
		},
	}
	reg := newTestRegistry(t, luaP, goP)
	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "a"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Records) != 3 {
		t.Fatalf("records = %d, want 3: %+v", len(res.Records), res.Records)
	}
	if res.Records[0].Path != "a.go" || res.Records[1].Path != "a.lua" || res.Records[2].Path != "b.lua" {
		t.Fatalf("records not ordered: %+v", res.Records)
	}
	if res.Text != "a.go:10-12\na.lua:7\nb.lua:1-2" {
		t.Fatalf("text = %q", res.Text)
	}
}

// TestRunRefsFormatAsLine checks refs records use path:line.
func TestRunRefsFormatAsLine(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.go", Line: 9, Kind: "ref", Name: "Alpha"},
			}, false),
		},
	}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "Alpha"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if res.Text != "a.go:9" {
		t.Fatalf("text = %q", res.Text)
	}
}

// TestRunNoProvider checks that an empty selection fails without calls.
func TestRunNoProvider(t *testing.T) {
	reg := newTestRegistry(t)
	if _, err := reg.Run(context.Background(), Request{Action: "search", Query: "a"}); !errors.Is(err, ErrNoProvider) {
		t.Fatalf("err = %v, want ErrNoProvider", err)
	}
	p := &fakeProvider{decl: goDecl("go-idx")}
	reg = newTestRegistry(t, p)
	_, err := reg.Run(context.Background(), Request{Action: "search", Query: "a", Language: "rust"})
	if !errors.Is(err, ErrNoProvider) {
		t.Fatalf("err = %v, want ErrNoProvider", err)
	}
	if p.callCount() != 0 {
		t.Fatalf("provider called %d times, want 0", p.callCount())
	}
}

// TestRunUnknownAction rejects unknown actions.
func TestRunUnknownAction(t *testing.T) {
	reg := newTestRegistry(t)
	if _, err := reg.Run(context.Background(), Request{Action: "bogus"}); !errors.Is(err, ErrInvalidAction) {
		t.Fatalf("err = %v, want ErrInvalidAction", err)
	}
}

// TestRunArgumentValidation checks action-specific argument checks and limit clamping.
func TestRunArgumentValidation(t *testing.T) {
	p := &fakeProvider{decl: goDecl("go-idx")}
	reg := newTestRegistry(t, p)
	for _, req := range []Request{
		{Action: "search"},
		{Action: "sym", Query: "  "},
		{Action: "refs"},
		{Action: "file"},
		{Action: "search", Query: "a", Limit: -1},
	} {
		if _, err := reg.Run(context.Background(), req); !errors.Is(err, ErrInvalidArgument) {
			t.Fatalf("Run(%+v) = %v, want ErrInvalidArgument", req, err)
		}
	}
	if _, err := reg.Run(context.Background(), Request{Action: "file", Path: "a.go"}); err != nil {
		t.Fatalf("file with path: %v", err)
	}
	if p.lastCall().params["query"] != "a.go" {
		t.Fatalf("file query fallback missing: %+v", p.lastCall().params)
	}
}

// TestRunLimitTruncation checks limit defaults, clamp and the truncation marker.
func TestRunLimitTruncation(t *testing.T) {
	var recs []Record
	for i := 0; i < 600; i++ {
		recs = append(recs, Record{
			Path: fmt.Sprintf("f%03d.go", i), Start: 1, End: 2,
			Kind: "function", Name: fmt.Sprintf("F%d", i),
		})
	}
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, recs, false),
		},
	}
	reg := newTestRegistry(t, p)

	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "F", Limit: 2})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if !res.Truncated || len(res.Records) != 2 {
		t.Fatalf("limit 2: truncated=%t records=%d", res.Truncated, len(res.Records))
	}
	if !strings.HasSuffix(res.Text, "...[truncated]") {
		t.Fatalf("text missing truncation marker: %q", res.Text)
	}
	if res.Partial {
		t.Fatalf("limit truncation must not mark partial")
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "F"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Records) != DefaultLimit || !res.Truncated {
		t.Fatalf("default limit: records=%d truncated=%t", len(res.Records), res.Truncated)
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "F", Limit: 9999})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(res.Records) != MaxLimit || !res.Truncated {
		t.Fatalf("max limit: records=%d truncated=%t", len(res.Records), res.Truncated)
	}
}

// TestRunProviderErrorMatrix checks the completeness matrix for provider failures.
func TestRunProviderErrorMatrix(t *testing.T) {
	good := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.go", Start: 1, End: 2, Line: 1, Kind: "function", Name: "A"},
			}, false),
		},
	}
	bad := &fakeProvider{
		decl: luaDecl("lua-idx"),
		errs: map[string]error{"query": errors.New("boom")},
	}
	reg := newTestRegistry(t, good, bad)

	res, err := reg.Run(context.Background(), Request{Action: "sym", Query: "A"})
	if !errors.Is(err, ErrPartial) || !errors.Is(err, ErrProviderFailed) {
		t.Fatalf("sym err = %v, want ErrPartial and ErrProviderFailed", err)
	}
	if !strings.Contains(err.Error(), "lua-idx") {
		t.Fatalf("sym err does not name provider: %v", err)
	}
	if !res.Partial {
		t.Fatalf("structural failure must flag partial")
	}
	for _, d := range res.Diagnostics {
		if d.Provider == "lua-idx" && d.Code == "provider-error" && strings.Contains(d.Message, "boom") {
			goto refs
		}
	}
	t.Fatalf("missing provider-error diagnostic: %+v", res.Diagnostics)
refs:
	res, err = reg.Run(context.Background(), Request{Action: "refs", Query: "A"})
	if err != nil {
		t.Fatalf("refs err = %v", err)
	}
	if !res.Partial {
		t.Fatalf("refs must be marked partial")
	}
	if !strings.Contains(res.Text, "partial: lua-idx: boom") {
		t.Fatalf("refs text missing partial footer: %q", res.Text)
	}
	if !strings.HasPrefix(res.Text, "a.go:1\n") {
		t.Fatalf("refs text missing complete provider records: %q", res.Text)
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "A"})
	if err != nil || !res.Partial {
		t.Fatalf("search = %+v, %v", res, err)
	}
}

// TestRunStructuralFailClosed covers structural actions against a failing provider.
func TestRunStructuralFailClosed(t *testing.T) {
	bad := &fakeProvider{
		decl: goDecl("go-idx"),
		errs: map[string]error{
			"query":  errors.New("query failed"),
			"build":  errors.New("build failed"),
			"status": errors.New("status failed"),
		},
	}
	for _, action := range []string{"sym", "file", "map", "docs", "build", "export"} {
		reg := newTestRegistry(t, bad)
		req := Request{Action: action, Query: "x"}
		if action == "map" || action == "docs" || action == "build" || action == "export" {
			req.Query = ""
		}
		res, err := reg.Run(context.Background(), req)
		if !errors.Is(err, ErrPartial) || !errors.Is(err, ErrProviderFailed) {
			t.Fatalf("%s: err = %v, want partial provider failure", action, err)
		}
		if !strings.Contains(err.Error(), "go-idx") {
			t.Fatalf("%s: err does not name provider: %v", action, err)
		}
		if !res.Partial {
			t.Fatalf("%s: result must be partial", action)
		}
	}
}

// TestRunPermissionDenied checks the permission-denied diagnostic.
func TestRunPermissionDenied(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		errs: map[string]error{"query": fmt.Errorf("workspace grant missing: %w", ErrPermissionDenied)},
	}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "x"})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !res.Partial || !strings.Contains(res.Text, "partial: go-idx:") {
		t.Fatalf("refs result = %+v", res)
	}
	found := false
	for _, d := range res.Diagnostics {
		if d.Code == "permission-denied" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing permission-denied diagnostic: %+v", res.Diagnostics)
	}
	if _, err := reg.Run(context.Background(), Request{Action: "sym", Query: "x"}); !errors.Is(err, ErrProviderFailed) {
		t.Fatalf("sym err = %v, want provider failure", err)
	}
}

// TestRunPartialProviderStatus checks provider-level partial replies.
func TestRunPartialProviderStatus(t *testing.T) {
	reply := rawJSON(t, map[string]any{
		"status":   "partial",
		"message":  "unfinished parse",
		"records":  []Record{{Path: "a.go", Start: 1, End: 2, Line: 1, Kind: "function", Name: "A"}},
		"warnings": []string{"skipped binary"},
	})
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "A"})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !res.Partial || !strings.Contains(res.Text, "partial: go-idx: unfinished parse") {
		t.Fatalf("refs result = %+v", res)
	}
	if _, err := reg.Run(context.Background(), Request{Action: "sym", Query: "A"}); !errors.Is(err, ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
}

// TestRunPerRecordPartial checks record-level partial status.
func TestRunPerRecordPartial(t *testing.T) {
	reply := queryReply(t, StatusComplete, []Record{
		{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A", Status: StatusPartial},
	}, false)
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "A"})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !res.Partial || !strings.Contains(res.Text, "partial: go-idx: record incomplete") {
		t.Fatalf("search result = %+v", res)
	}
	if _, err := reg.Run(context.Background(), Request{Action: "file", Query: "a.go"}); !errors.Is(err, ErrPartial) {
		t.Fatalf("file err = %v, want ErrPartial", err)
	}
}

// TestRunTruncatedProviderReply checks provider truncation flags.
func TestRunTruncatedProviderReply(t *testing.T) {
	reply := queryReply(t, StatusComplete, []Record{
		{Path: "a.go", Start: 1, End: 2, Line: 1, Kind: "function", Name: "A"},
	}, true)
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "A"})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !res.Partial || !res.Truncated || !strings.Contains(res.Text, "partial: go-idx: truncated") {
		t.Fatalf("refs result = %+v", res)
	}
	if _, err := reg.Run(context.Background(), Request{Action: "sym", Query: "A"}); !errors.Is(err, ErrPartial) {
		t.Fatalf("sym err = %v, want ErrPartial", err)
	}
}

// TestRunRecordTruncated checks per-record truncation flags.
func TestRunRecordTruncated(t *testing.T) {
	reply := queryReply(t, StatusComplete, []Record{
		{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A", Truncated: true},
	}, false)
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	if _, err := reg.Run(context.Background(), Request{Action: "docs", Query: "A"}); !errors.Is(err, ErrPartial) {
		t.Fatalf("docs err = %v, want ErrPartial", err)
	}
	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "A"})
	if err != nil || !res.Partial || !res.Truncated {
		t.Fatalf("search = %+v, %v", res, err)
	}
}

// TestRunInvalidRecords checks that malformed replies fail closed without panic.
func TestRunInvalidRecords(t *testing.T) {
	long := strings.Repeat("a", 5000)
	cases := []struct {
		name    string
		reply   json.RawMessage
		action  string
		wantErr error
	}{
		{"abs path", queryReply(t, StatusComplete, []Record{{Path: "/abs.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"dotdot path", queryReply(t, StatusComplete, []Record{{Path: "a/../b.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"unclean path", queryReply(t, StatusComplete, []Record{{Path: "a//b.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"backslash path", queryReply(t, StatusComplete, []Record{{Path: "a\\b.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"control path", queryReply(t, StatusComplete, []Record{{Path: "a\u0001b.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"empty path", queryReply(t, StatusComplete, []Record{{Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"drive path", queryReply(t, StatusComplete, []Record{{Path: "c:foo.go", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"secret env", queryReply(t, StatusComplete, []Record{{Path: "dir/.env", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"secret pem", queryReply(t, StatusComplete, []Record{{Path: "keys/server.pem", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"secret key", queryReply(t, StatusComplete, []Record{{Path: "id_rsa", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"secret creds", queryReply(t, StatusComplete, []Record{{Path: "credentials.json", Start: 1, End: 2}}, false), "sym", ErrProviderFailed},
		{"bad range", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 0, End: 3}}, false), "sym", ErrProviderFailed},
		{"reversed range", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 5, End: 3}}, false), "sym", ErrProviderFailed},
		{"negative range", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: -1, Line: -3}}, false), "sym", ErrProviderFailed},
		{"refs no line", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 1, End: 2}}, false), "refs", nil},
		{"unknown status", rawJSON(t, map[string]any{"status": "weird"}), "sym", ErrProviderFailed},
		{"bad record status", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 1, Status: "weird"}}, false), "sym", ErrProviderFailed},
		{"provider mismatch", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 1, Provider: "other"}}, false), "sym", ErrProviderFailed},
		{"name too long", queryReply(t, StatusComplete, []Record{{Path: "a.go", Start: 1, Name: long}}, false), "sym", ErrProviderFailed},
		{"malformed", json.RawMessage(`{"status":`), "sym", ErrProviderFailed},
		{"empty reply", json.RawMessage(``), "sym", ErrProviderFailed},
		{"records object", json.RawMessage(`{"status":"complete","records":{}}`), "sym", ErrProviderFailed},
		{"records number", json.RawMessage(`{"status":"complete","records":5}`), "sym", ErrProviderFailed},
		{"missing status", json.RawMessage(`{"records":[{"path":"a.go","start":1,"end":2}]}`), "sym", ErrPartial},
		{"too many warns", rawJSON(t, map[string]any{"status": "complete", "warnings": repeatStrings(65)}), "sym", ErrProviderFailed},
		{"unknown fields ok", json.RawMessage(`{"status":"complete","extra":1}`), "sym", nil},
		{"negative counts ok", rawJSON(t, map[string]any{"status": "complete", "files": -4, "db-bytes": -9}), "sym", nil},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": tc.reply}}
			reg := newTestRegistry(t, p)
			res, err := reg.Run(context.Background(), Request{Action: tc.action, Query: "x"})
			if tc.wantErr == nil {
				if err != nil {
					t.Fatalf("unexpected error: %v", err)
				}
				if tc.name == "refs no line" {
					if !res.Partial {
						t.Fatalf("refs without line must be partial")
					}
					assertDiag(t, res.Diagnostics, "invalid-response", "go-idx")
				}
				return
			}
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("err = %v, want %v", err, tc.wantErr)
			}
			if !res.Partial {
				t.Fatalf("result must be partial")
			}
			if tc.action == "refs" {
				assertDiag(t, res.Diagnostics, "invalid-response", "go-idx")
			}
		})
	}
}

// repeatStrings returns n identical strings.
func repeatStrings(n int) []string {
	out := make([]string, n)
	for i := range out {
		out[i] = "w"
	}
	return out
}

// assertDiag checks that a diagnostic with a code and provider exists.
func assertDiag(t *testing.T, diags []Diagnostic, code, provider string) {
	t.Helper()
	for _, d := range diags {
		if d.Code == code && (provider == "" || d.Provider == provider) {
			return
		}
	}
	t.Fatalf("missing diagnostic %s/%s in %+v", provider, code, diags)
}

// TestRunSecretPathNotEchoed checks secret-like names never reach diagnostics.
func TestRunSecretPathNotEchoed(t *testing.T) {
	reply := queryReply(t, StatusComplete, []Record{{Path: "deploy/.env", Start: 1, End: 2}}, false)
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "x"})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !res.Partial {
		t.Fatalf("secret path must be rejected: %+v", res)
	}
	assertDiag(t, res.Diagnostics, "invalid-response", "go-idx")
	for _, d := range res.Diagnostics {
		if strings.Contains(d.Message, ".env") {
			t.Fatalf("diagnostic echoes secret name: %+v", d)
		}
	}
}

// TestRunOversizedReply checks the reply size cap.
func TestRunOversizedReply(t *testing.T) {
	big := json.RawMessage(`{"status":"complete","message":"` + strings.Repeat("x", 16<<20) + `"}`)
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": big}}
	reg := newTestRegistry(t, p)
	_, err := reg.Run(context.Background(), Request{Action: "sym", Query: "x"})
	if !errors.Is(err, ErrProviderFailed) {
		t.Fatalf("err = %v, want provider failure", err)
	}
	res, _ := reg.Run(context.Background(), Request{Action: "refs", Query: "x"})
	assertDiag(t, res.Diagnostics, "invalid-response", "go-idx")
}

// TestRunTooManyRecords checks the per-provider record cap.
func TestRunTooManyRecords(t *testing.T) {
	recs := make([]Record, 0, 5)
	for i := 0; i < 5; i++ {
		recs = append(recs, Record{Path: "a.go", Start: i + 1, End: i + 2, Kind: "function"})
	}
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": queryReply(t, StatusComplete, recs, false)}}
	reg := NewRegistry(Options{MaxRecordsPerProvider: 3})
	if err := reg.Add(p); err != nil {
		t.Fatalf("Add: %v", err)
	}
	_, err := reg.Run(context.Background(), Request{Action: "sym", Query: "x"})
	if !errors.Is(err, ErrProviderFailed) || !strings.Contains(err.Error(), "too many records") {
		t.Fatalf("err = %v", err)
	}
}

// TestRunRedaction checks redaction of names, warnings, messages and diagnostics.
func TestRunRedaction(t *testing.T) {
	reply := rawJSON(t, map[string]any{
		"status":  "complete",
		"message": "password=hunter2",
		"records": []Record{
			{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "token=abc123 secret"},
		},
		"warnings": []string{"Bearer abcdef1234567890", "sk-1234567890abcdefghij"},
	})
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{"query": reply}}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "x"})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	for _, leak := range []string{"hunter2", "abc123", "abcdef1234567890", "sk-1234567890abcdefghij"} {
		if strings.Contains(res.Text, leak) {
			t.Fatalf("text leaks %q: %q", leak, res.Text)
		}
		if strings.Contains(string(res.JSON), leak) {
			t.Fatalf("json leaks %q", leak)
		}
		for _, d := range res.Diagnostics {
			if strings.Contains(d.Message, leak) {
				t.Fatalf("diagnostic leaks %q: %+v", leak, d)
			}
		}
	}
	// The facade redacts record names before publishing the record.
	if !strings.Contains(res.Records[0].Name, "[redacted]") {
		t.Fatalf("record name not redacted: %q", res.Records[0].Name)
	}
	if res.Text != "a.go:1-2" {
		t.Fatalf("unexpected text: %q", res.Text)
	}
}

// TestRunCancelBefore checks that a cancelled context stops before provider calls.
func TestRunCancelBefore(t *testing.T) {
	p := &fakeProvider{decl: goDecl("go-idx")}
	reg := newTestRegistry(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := reg.Run(ctx, Request{Action: "search", Query: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
	if p.callCount() != 0 {
		t.Fatalf("provider called after cancel")
	}
}

// TestRunCancelDuring checks cancellation propagation during fan-out.
func TestRunCancelDuring(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		fn: func(ctx context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
			<-ctx.Done()
			return nil, ctx.Err()
		},
	}
	reg := newTestRegistry(t, p)
	ctx, cancel := context.WithCancel(context.Background())
	go func() {
		time.Sleep(20 * time.Millisecond)
		cancel()
	}()
	if _, err := reg.Run(ctx, Request{Action: "search", Query: "x"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("err = %v, want context.Canceled", err)
	}
}

// TestRunTimeouts checks provider and total budget timeouts.
func TestRunTimeouts(t *testing.T) {
	block := func(ctx context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}
	p := &fakeProvider{decl: goDecl("go-idx"), fn: block}
	reg := NewRegistry(Options{ProviderTimeout: 20 * time.Millisecond, TotalTimeout: time.Second})
	if err := reg.Add(p); err != nil {
		t.Fatalf("Add: %v", err)
	}
	res, err := reg.Run(context.Background(), Request{Action: "refs", Query: "x"})
	if err != nil {
		t.Fatalf("refs: %v", err)
	}
	if !res.Partial {
		t.Fatalf("timeout must mark partial: %+v", res)
	}
	assertDiag(t, res.Diagnostics, "timeout", "go-idx")

	p2 := &fakeProvider{decl: goDecl("go-idx"), fn: block}
	reg2 := NewRegistry(Options{ProviderTimeout: time.Second, TotalTimeout: 20 * time.Millisecond})
	if err := reg2.Add(p2); err != nil {
		t.Fatalf("Add: %v", err)
	}
	res, err = reg2.Run(context.Background(), Request{Action: "search", Query: "x"})
	if err != nil || !res.Partial {
		t.Fatalf("total timeout: res=%+v err=%v", res, err)
	}
	assertDiag(t, res.Diagnostics, "timeout", "go-idx")
}

// TestRunBuildBudgets checks the build action does not inherit the default
// interactive timeouts and honours explicitly configured build budgets.
func TestRunBuildBudgets(t *testing.T) {
	complete := json.RawMessage(`{"status":"complete","files":1,"records":0,"contract-version":1}`)
	hasDeadline := func(t *testing.T, opts Options, action string) bool {
		t.Helper()
		got := make(chan bool, 1)
		p := &fakeProvider{decl: goDecl("go-idx"), fn: func(ctx context.Context, op string, _ map[string]any) (json.RawMessage, error) {
			_, ok := ctx.Deadline()
			got <- ok
			return complete, nil
		}}
		reg := NewRegistry(opts)
		if err := reg.Add(p); err != nil {
			t.Fatalf("Add: %v", err)
		}
		req := Request{Action: action}
		if action != "build" {
			req.Query = "x"
		}
		if _, err := reg.Run(context.Background(), req); err != nil {
			t.Fatalf("%s: %v", action, err)
		}
		return <-got
	}
	if hasDeadline(t, Options{}, "build") {
		t.Fatal("build got a facade-imposed deadline without explicit budgets")
	}
	if !hasDeadline(t, Options{BuildTimeout: time.Second}, "build") {
		t.Fatal("build ignored explicit BuildTimeout")
	}
	if !hasDeadline(t, Options{ProviderTimeout: time.Second}, "build") {
		t.Fatal("build ignored explicit ProviderTimeout")
	}
	if !hasDeadline(t, Options{TotalTimeout: time.Second}, "build") {
		t.Fatal("build ignored explicit TotalTimeout")
	}
	if !hasDeadline(t, Options{}, "refs") {
		t.Fatal("non-build action lost default budget")
	}

	p := &fakeProvider{decl: goDecl("go-idx"), fn: func(ctx context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
		<-ctx.Done()
		return nil, ctx.Err()
	}}
	reg := NewRegistry(Options{BuildTimeout: 10 * time.Millisecond})
	if err := reg.Add(p); err != nil {
		t.Fatalf("Add: %v", err)
	}
	res, err := reg.Run(context.Background(), Request{Action: "build"})
	if err == nil || !res.Partial {
		t.Fatalf("short build budget: res=%+v err=%v", res, err)
	}
	assertDiag(t, res.Diagnostics, "timeout", "go-idx")
}

// TestRunFilters checks language, provider and path filters.
func TestRunFilters(t *testing.T) {
	goP := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
			}, false),
		},
	}
	luaP := &fakeProvider{
		decl: luaDecl("lua-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.lua", Start: 1, End: 2, Kind: "function", Name: "A"},
			}, false),
		},
	}
	reg := newTestRegistry(t, goP, luaP)

	res, err := reg.Run(context.Background(), Request{Action: "search", Query: "A", Language: "lua"})
	if err != nil {
		t.Fatalf("language filter: %v", err)
	}
	if len(res.Providers) != 1 || res.Providers[0].ID != "lua-idx" {
		t.Fatalf("language filter selected %+v", res.Providers)
	}
	if goP.callCount() != 0 {
		t.Fatalf("go provider should not be called")
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "A", Provider: "go-idx"})
	if err != nil || len(res.Providers) != 1 || res.Providers[0].ID != "go-idx" {
		t.Fatalf("provider filter: %+v %v", res, err)
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "A", Path: "x/a.lua"})
	if err != nil || len(res.Providers) != 1 || res.Providers[0].ID != "lua-idx" {
		t.Fatalf("path filter: %+v %v", res, err)
	}

	res, err = reg.Run(context.Background(), Request{Action: "search", Query: "A", Path: "Makefile"})
	if err != nil || len(res.Providers) != 2 {
		t.Fatalf("extensionless path must match all: %+v %v", res, err)
	}

	_, err = reg.Run(context.Background(), Request{Action: "search", Query: "A", Path: "x/a.rs"})
	if !errors.Is(err, ErrNoProvider) {
		t.Fatalf("unsupported extension err = %v", err)
	}

	_, err = reg.Run(context.Background(), Request{Action: "search", Query: "A", Provider: "nope"})
	if !errors.Is(err, ErrNoProvider) {
		t.Fatalf("unknown provider err = %v", err)
	}
}

// TestRunBuildCheckStats checks the build, check and stats summaries.
func TestRunBuildCheckStats(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"build": rawJSON(t, map[string]any{
				"status": "complete", "files": 4, "records": 9, "db-bytes": int64(2048), "warnings": []string{"slow"},
			}),
			"status": rawJSON(t, map[string]any{
				"status": "complete", "state": "fresh", "files": 4, "records": 9,
				"db-bytes": int64(2048), "contract-version": 1,
			}),
		},
	}
	reg := newTestRegistry(t, p)

	res, err := reg.Run(context.Background(), Request{Action: "build"})
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	var sum BuildSummary
	if err := json.Unmarshal(res.JSON, &sum); err != nil {
		t.Fatalf("unmarshal build summary: %v", err)
	}
	if sum.Files != 4 || sum.Records != 9 || sum.DBBytes != 2048 || len(sum.Warnings) != 1 {
		t.Fatalf("build summary = %+v", sum)
	}
	if !strings.Contains(res.Text, "build: providers=1 files=4 records=9 db-bytes=2048") {
		t.Fatalf("build text = %q", res.Text)
	}
	if p.lastCall().op != "build" {
		t.Fatalf("build op = %q", p.lastCall().op)
	}

	res, err = reg.Run(context.Background(), Request{Action: "check"})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	sum = BuildSummary{}
	if err := json.Unmarshal(res.JSON, &sum); err != nil {
		t.Fatalf("unmarshal check summary: %v", err)
	}
	if sum.Stale || sum.Providers[0].State != "fresh" {
		t.Fatalf("check summary = %+v", sum)
	}
	if !strings.Contains(res.Text, "check: providers=1 stale=false") {
		t.Fatalf("check text = %q", res.Text)
	}

	res, err = reg.Run(context.Background(), Request{Action: "stats"})
	if err != nil {
		t.Fatalf("stats: %v", err)
	}
	sum = BuildSummary{}
	if err := json.Unmarshal(res.JSON, &sum); err != nil {
		t.Fatalf("unmarshal stats summary: %v", err)
	}
	if sum.Files != 4 || sum.Records != 9 || sum.DBBytes != 2048 || sum.Contract != 1 {
		t.Fatalf("stats summary = %+v", sum)
	}
	if !strings.Contains(res.Text, "stats: providers=1") || !strings.Contains(res.Text, "contract=1") {
		t.Fatalf("stats text = %q", res.Text)
	}
}

// TestRunCheckStale checks stale detection for non-fresh and failed providers.
func TestRunCheckStale(t *testing.T) {
	stale := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"status": rawJSON(t, map[string]any{"status": "complete", "state": "stale"}),
		},
	}
	reg := newTestRegistry(t, stale)
	res, err := reg.Run(context.Background(), Request{Action: "check"})
	if err != nil {
		t.Fatalf("check: %v", err)
	}
	var sum BuildSummary
	if err := json.Unmarshal(res.JSON, &sum); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !sum.Stale {
		t.Fatalf("stale provider must set stale: %+v", sum)
	}

	failing := &fakeProvider{decl: goDecl("go-idx"), errs: map[string]error{"status": errors.New("no index")}}
	reg2 := newTestRegistry(t, failing)
	res, err = reg2.Run(context.Background(), Request{Action: "check"})
	if err != nil {
		t.Fatalf("check failing: %v", err)
	}
	if !res.Partial {
		t.Fatalf("failing check must be partial")
	}
	sum = BuildSummary{}
	if err := json.Unmarshal(res.JSON, &sum); err != nil {
		t.Fatalf("unmarshal: %v", err)
	}
	if !sum.Stale {
		t.Fatalf("failed provider must set stale: %+v", sum)
	}
}

// TestIdxRecordsExposeOwner checks owner identity, redaction and optional JSON output.
func TestIdxRecordsExposeOwner(t *testing.T) {
	p := &fakeProvider{decl: goDecl("go-idx"), reply: map[string]json.RawMessage{
		"query": json.RawMessage(`{"status":"complete","records":[
			{"path":"a.go","start":1,"end":1,"kind":"method","name":"run","owner":"Worker"},
			{"path":"a.go","start":1,"end":1,"kind":"method","name":"run","owner":"Service"},
			{"path":"a.go","start":1,"end":1,"kind":"method","name":"run","owner":"Service"},
			{"path":"a.go","start":2,"end":2,"kind":"function","name":"main"},
			{"path":"a.go","start":3,"end":3,"kind":"method","name":"other","owner":"token=fixture-value"}
		]}`),
	}}
	reg := newTestRegistry(t, p)
	for _, action := range []string{"search", "export"} {
		t.Run(action, func(t *testing.T) {
			res, err := reg.Run(context.Background(), Request{Action: action, Query: "run"})
			if err != nil {
				t.Fatal(err)
			}
			if len(res.Records) != 4 {
				t.Fatalf("merged records = %+v, want four", res.Records)
			}
			var envelope struct {
				Records   []map[string]any `json:"records"`
				Providers []struct {
					Items []map[string]any `json:"items"`
				} `json:"providers"`
			}
			if err := json.Unmarshal(res.JSON, &envelope); err != nil {
				t.Fatal(err)
			}
			items := envelope.Records
			if action == "export" {
				if len(envelope.Providers) != 1 {
					t.Fatalf("export providers = %+v", envelope.Providers)
				}
				items = envelope.Providers[0].Items
			}
			owners := map[string]bool{}
			var omitted, redacted bool
			for _, item := range items {
				owner, present := item["owner"]
				switch item["name"] {
				case "main":
					if present {
						t.Fatalf("ownerless record includes owner: %+v", item)
					}
					omitted = true
				case "other":
					if owner != "token=[redacted]" {
						t.Fatalf("redacted owner = %q", owner)
					}
					redacted = true
				case "run":
					if name, ok := owner.(string); ok {
						owners[name] = true
					}
				}
			}
			if !omitted || !redacted {
				t.Fatalf("missing ownerless or redacted record: %+v", items)
			}
			if len(owners) != 2 || !owners["Service"] || !owners["Worker"] {
				t.Fatalf("owners = %v, want Service and Worker", owners)
			}
		})
	}

	res, err := reg.Run(context.Background(), Request{Action: "sym", Query: "run", Limit: 1})
	if err != nil || !res.Truncated || len(res.Records) != 1 || !strings.Contains(string(res.JSON), `"owner":"Service"`) {
		t.Fatalf("limited result = %s, truncated=%t, err=%v", res.JSON, res.Truncated, err)
	}
	text, isErr := callMCPTool(context.Background(), reg, "symbol", json.RawMessage(`{"name":"run"}`))
	if isErr || !strings.Contains(text, `a.go:1-1 owner="Service"`) ||
		!strings.Contains(text, `a.go:1-1 owner="Worker"`) || !strings.Contains(text, `owner="token=[redacted]"`) ||
		strings.Contains(text, "fixture-value") || strings.Contains(text, "a.go:2-2 owner=") {
		t.Fatalf("MCP owner output = %q, isError=%t", text, isErr)
	}
}

// TestRunExport checks the export snapshot document.
func TestRunExport(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "b.go", Start: 5, End: 6, Kind: "function", Name: "B"},
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
			}, false),
		},
	}
	reg := newTestRegistry(t, p)
	res, err := reg.Run(context.Background(), Request{Action: "export"})
	if err != nil {
		t.Fatalf("export: %v", err)
	}
	var doc exportDoc
	if err := json.Unmarshal(res.JSON, &doc); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if doc.SchemaVersion != 1 || doc.Root != "/work" || doc.Partial {
		t.Fatalf("export doc header = %+v", doc)
	}
	if len(doc.Providers) != 1 || doc.Providers[0].ID != "go-idx" || len(doc.Providers[0].Items) != 2 {
		t.Fatalf("export providers = %+v", doc.Providers)
	}
	if doc.Providers[0].Items[0].Path != "a.go" {
		t.Fatalf("export items not sorted: %+v", doc.Providers[0].Items)
	}
	if len(res.Records) != 2 || res.Text != string(res.JSON) {
		t.Fatalf("export result = %+v", res)
	}
	if p.lastCall().op != "query" || p.lastCall().params["action"] != "export" {
		t.Fatalf("export call = %+v", p.lastCall())
	}

	partial := &fakeProvider{decl: goDecl("go-idx"), errs: map[string]error{"query": errors.New("partial")}}
	reg2 := newTestRegistry(t, partial)
	if _, err := reg2.Run(context.Background(), Request{Action: "export"}); !errors.Is(err, ErrPartial) {
		t.Fatalf("export partial err = %v", err)
	}
}

// TestRunExportTruncated checks that provider truncation sets the export
// truncated flags without failing the snapshot, while partial replies still
// fail closed.
func TestRunExportTruncated(t *testing.T) {
	p := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusPartial, []Record{
				{Path: "b.go", Start: 3, End: 4, Kind: "function", Name: "B"},
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
			}, true),
		},
	}
	// A partial reply status still fails closed for export.
	regPartial := newTestRegistry(t, p)
	if _, err := regPartial.Run(context.Background(), Request{Action: "export", Limit: 2}); !errors.Is(err, ErrPartial) {
		t.Fatalf("export partial status err = %v, want ErrPartial", err)
	}

	complete := &fakeProvider{
		decl: goDecl("go-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "b.go", Start: 3, End: 4, Kind: "function", Name: "B"},
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
				{Path: "a.go", Start: 1, End: 2, Kind: "function", Name: "A"},
			}, true),
		},
	}
	lua := &fakeProvider{
		decl: luaDecl("lua-idx"),
		reply: map[string]json.RawMessage{
			"query": queryReply(t, StatusComplete, []Record{
				{Path: "a.lua", Start: 1, End: 1, Kind: "function", Name: "C"},
			}, false),
		},
	}
	reg := newTestRegistry(t, complete, lua)
	res, err := reg.Run(context.Background(), Request{Action: "export", Limit: 2})
	if err != nil {
		t.Fatalf("export truncated: %v", err)
	}
	if !res.Truncated || res.Partial {
		t.Fatalf("export truncated result = partial:%t truncated:%t", res.Partial, res.Truncated)
	}
	if !strings.Contains(string(res.JSON), `"truncated":true`) {
		t.Fatalf("export json lacks truncated: %s", res.JSON)
	}
	var doc exportDoc
	if err := json.Unmarshal(res.JSON, &doc); err != nil {
		t.Fatalf("unmarshal export: %v", err)
	}
	if !doc.Truncated || len(doc.Providers) != 2 || !doc.Providers[0].Truncated || doc.Providers[1].Truncated {
		t.Fatalf("export doc truncation = %+v", doc)
	}
	if len(doc.Providers[0].Items) != 3 || doc.Providers[0].Items[0].Path != "a.go" ||
		doc.Providers[0].Items[2].Path != "b.go" {
		t.Fatalf("export provider items = %+v", doc.Providers[0].Items)
	}
	if doc.Providers[0].Records != 3 {
		t.Fatalf("export provider records = %d, want 3 returned items", doc.Providers[0].Records)
	}
	wantPaths := []string{"a.go", "a.lua", "b.go"}
	if len(res.Records) != len(wantPaths) {
		t.Fatalf("export merged records = %+v, want %d deduplicated", res.Records, len(wantPaths))
	}
	for i, want := range wantPaths {
		if res.Records[i].Path != want {
			t.Fatalf("export record %d path = %q, want %q", i, res.Records[i].Path, want)
		}
	}
}

// TestRunMapDocsActionMapChecks contract operation mapping per action.
func TestRunMapDocsActionMapChecks(t *testing.T) {
	want := map[string]string{
		"build": "build", "check": "status", "stats": "status", "search": "query", "sym": "query",
		"refs": "query", "file": "query", "map": "query", "docs": "query", "export": "query",
	}
	for action, op := range want {
		if got := actionOps[action]; got != op {
			t.Fatalf("actionOps[%q] = %q, want %q", action, got, op)
		}
	}
}

// EOF: "execute_test.go"
