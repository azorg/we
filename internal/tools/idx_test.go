// File: "idx_test.go"

package tools

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

// cancelOnPoll cancels a synchronous scan at a deterministic checkpoint.
type cancelOnPoll struct {
	context.Context
	cancel    context.CancelFunc
	remaining int
}

func (c *cancelOnPoll) Err() error {
	c.remaining--
	if c.remaining == 0 {
		c.cancel()
	}
	return c.Context.Err()
}

func TestIdxAbortDuringRefresh(t *testing.T) {
	root := writeIdxFixture(t)
	cache := t.TempDir()
	t.Setenv("WEIDX_CACHE", cache)
	base, cancel := context.WithCancel(context.Background())
	defer cancel()
	ctx := &cancelOnPoll{base, cancel, 5}
	_, err := handleIdx(ctx, root, json.RawMessage(`{"action":"map"}`), Policy{})
	if err != context.Canceled {
		t.Fatalf("refresh ignored cancellation: %v", err)
	}
	if files, err := os.ReadDir(cache); err != nil || len(files) != 0 {
		t.Fatalf("unexpected cache after cancellation: %v, %v", files, err)
	}
}

// writeIdxFixture creates a tiny workspace for the idx tool tests.
func writeIdxFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	files := map[string]string{
		"go.mod": "module example.com/toolfixture\n\ngo 1.27.0\n",
		"pkg/util/util.go": `package util

// Helper returns a normalized value.
func Helper(v string) string { return v }

// Token doc mentions api_key = supersecretvalue and sk-abcdefghijklmnopqrstuvwx.
func Token() string { return "" }
`,
		"docs/guide.md": "# Guide\n\n## Section\n\nText.\n",
	}
	for rel, content := range files {
		path := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

// TestBuiltinIdxTool verifies registration, queries, auto-refresh and errors.
func TestBuiltinIdxTool(t *testing.T) {
	root := writeIdxFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	reg := NewBuiltins()
	tool, ok := reg.Get("idx")
	if !ok {
		t.Fatalf("idx tool not registered: %v", reg.Names())
	}
	if tool.Schema["type"] != "object" {
		t.Errorf("idx schema = %+v", tool.Schema)
	}
	props, _ := tool.Schema["properties"].(map[string]any)
	for _, key := range []string{"action", "query", "limit"} {
		if _, ok := props[key]; !ok {
			t.Errorf("idx schema missing property %q", key)
		}
	}
	ctx := context.Background()
	res, err := reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"search","query":"Helper"}`))
	if err != nil || res.IsError {
		t.Fatalf("idx search: %+v err=%v", res, err)
	}
	if !strings.Contains(res.Output, "pkg/util/util.go:") || !strings.Contains(res.Output, "func Helper") {
		t.Errorf("idx search output = %q", res.Output)
	}
	// Output uses compact path:start-end prefixes.
	for _, line := range strings.Split(strings.TrimSpace(res.Output), "\n") {
		if !strings.Contains(line, "pkg/util/util.go:") {
			continue
		}
		if strings.Count(line, ":") < 2 {
			t.Errorf("line is not path:start-end: %q", line)
		}
	}
	// Secret-like doc text is redacted.
	res, err = reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"search","query":"Token"}`))
	if err != nil || res.IsError {
		t.Fatalf("idx search token: %+v err=%v", res, err)
	}
	if strings.Contains(res.Output, "supersecretvalue") || !strings.Contains(res.Output, "[redacted]") {
		t.Errorf("idx secret redaction = %q", res.Output)
	}
	// A file edit is auto-refreshed on the next query.
	path := filepath.Join(root, "pkg", "util", "util.go")
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	data = append(data, []byte("\n// NewFunc is added later.\nfunc NewFunc() int { return 1 }\n")...)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatal(err)
	}
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(path, future, future)
	res, err = reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"sym","query":"NewFunc"}`))
	if err != nil || res.IsError || !strings.Contains(res.Output, "func NewFunc") {
		t.Errorf("idx auto refresh = %+v err=%v", res, err)
	}
	// Stats, file, map and docs actions work through the same dispatcher.
	for _, input := range []string{
		`{"action":"stats"}`,
		`{"action":"file","query":"guide"}`,
		`{"action":"map"}`,
		`{"action":"docs"}`,
		`{"action":"refs","query":"Helper"}`,
	} {
		res, err = reg.Execute(ctx, root, "idx", json.RawMessage(input))
		if err != nil || res.IsError || strings.TrimSpace(res.Output) == "" {
			t.Errorf("idx %s = %+v err=%v", input, res, err)
		}
	}
	// Zero hits is not an error.
	res, _ = reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"sym","query":"NoSuchSymbol"}`))
	if res.IsError || res.Output != "no matches" {
		t.Errorf("zero hits = %+v", res)
	}
	// Invalid actions and missing queries are tool errors.
	res, _ = reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"bogus"}`))
	if !res.IsError {
		t.Errorf("unknown action must be an error: %+v", res)
	}
	res, _ = reg.Execute(ctx, root, "idx", json.RawMessage(`{"action":"search"}`))
	if !res.IsError {
		t.Errorf("missing query must be an error: %+v", res)
	}
	res, _ = reg.Execute(ctx, root, "idx", json.RawMessage(`not json`))
	if !res.IsError {
		t.Errorf("invalid JSON must be an error: %+v", res)
	}
}

// TestBuiltinIdxToolDefaultRegistry checks the default tool registry and
// resource extraction.
func TestBuiltinIdxToolDefaultRegistry(t *testing.T) {
	reg := NewDefaultBuiltins()
	if _, ok := reg.Get("idx"); !ok {
		t.Errorf("idx missing from default builtins: %v", reg.SortedNames())
	}
	if got := CallResource("idx", json.RawMessage(`{"action":"search","query":"x"}`)); got != "." {
		t.Errorf("idx resource = %q, want .", got)
	}
}

// EOF: "idx_test.go"
