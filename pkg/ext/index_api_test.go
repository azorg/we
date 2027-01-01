// File: "index_api_test.go"

package ext

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
	"time"
)

// startIndexAPI starts a Lua runtime for workspace and index database tests.
func startIndexAPI(t *testing.T, script string, perms map[string]any, opts LuaOptions) *LuaRuntime {
	t.Helper()
	if opts.Timeout <= 0 {
		opts.Timeout = time.Second
	}
	dir, m := makeLuaExt(t, script)
	m.Permissions = perms
	rt, err := StartLua(dir, m, opts)
	if err != nil {
		t.Fatal(err)
	}
	return rt
}

// TestIndexWorkspaceHappyPath checks scan, read and fingerprint bindings.
func TestIndexWorkspaceHappyPath(t *testing.T) {
	script := `
function invoke(name, args)
  local scanned = we.index.workspace.scan({extensions = {"go", "md"}, limit = 5})
  local text = we.index.workspace.read("a.go")
  local prints = we.index.workspace.fingerprint({"a.go", "b.md"})
  local first = scanned.files[1]
  local print = prints.files[1]
  return {
    paths = {first.path, scanned.files[2].path},
    truncated = scanned.truncated,
    count = #scanned.files,
    text = text,
    sha = print.sha256,
    psize = print.size,
    pcount = #prints.files,
  }
end
`
	var gotExts []string
	gotLimit := 0
	var gotRead string
	var gotPrints []string
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		IndexGrant: func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexScan: func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error) {
				gotExts = append([]string(nil), extensions...)
				gotLimit = limit
				return []IndexFileInfo{
					{Path: "a.go", Size: 10, ModTime: 100},
					{Path: "b.md", Size: 20, ModTime: 200},
				}, true, nil
			},
			IndexRead: func(ctx context.Context, path string) (string, error) {
				gotRead = path
				return "package a", nil
			},
			IndexFingerprint: func(ctx context.Context, paths []string) ([]IndexFingerprint, error) {
				gotPrints = append([]string(nil), paths...)
				return []IndexFingerprint{
					{Path: "a.go", SHA256: "abc123", Size: 10, ModTime: 100},
				}, nil
			},
		},
	})
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	var out struct {
		Paths     []string `json:"paths"`
		Truncated bool     `json:"truncated"`
		Count     int      `json:"count"`
		Text      string   `json:"text"`
		SHA       string   `json:"sha"`
		PSize     int64    `json:"psize"`
		PCount    int      `json:"pcount"`
	}
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("result %s: %v", raw, err)
	}
	if len(out.Paths) != 2 || out.Paths[0] != "a.go" || out.Paths[1] != "b.md" ||
		!out.Truncated || out.Count != 2 || out.Text != "package a" ||
		out.SHA != "abc123" || out.PSize != 10 || out.PCount != 1 {
		t.Fatalf("result = %+v raw=%s", out, raw)
	}
	if strings.Join(gotExts, ",") != "go,md" || gotLimit != 5 || gotRead != "a.go" ||
		strings.Join(gotPrints, ",") != "a.go,b.md" {
		t.Fatalf("host calls = exts=%v limit=%d read=%q prints=%v", gotExts, gotLimit, gotRead, gotPrints)
	}
}

// TestIndexWorkspaceArgumentValidation checks Lua-side type checks.
func TestIndexWorkspaceArgumentValidation(t *testing.T) {
	script := `
local function err(fn)
  local ok, e = pcall(fn)
  if ok then return "NOERROR" end
  return tostring(e)
end
function invoke(name, args)
  return {
    opts_type = err(function() we.index.workspace.scan("bad") end),
    ext_type = err(function() we.index.workspace.scan({extensions = "go"}) end),
    ext_value = err(function() we.index.workspace.scan({extensions = {1}}) end),
    limit_type = err(function() we.index.workspace.scan({limit = "5"}) end),
    limit_neg = err(function() we.index.workspace.scan({limit = -1}) end),
    limit_frac = err(function() we.index.workspace.scan({limit = 1.5}) end),
    read_type = err(function() we.index.workspace.read(12) end),
    print_type = err(function() we.index.workspace.fingerprint("a.go") end),
    print_value = err(function() we.index.workspace.fingerprint({"a.go", 2}) end),
  }
end
`
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		IndexGrant: func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexScan:        func(context.Context, []string, int) ([]IndexFileInfo, bool, error) { return nil, false, nil },
			IndexRead:        func(context.Context, string) (string, error) { return "", nil },
			IndexFingerprint: func(context.Context, []string) ([]IndexFingerprint, error) { return nil, nil },
		},
	})
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	var out map[string]string
	if err := json.Unmarshal(raw, &out); err != nil {
		t.Fatalf("result %s: %v", raw, err)
	}
	want := map[string]string{
		"opts_type":   "opts must be a table",
		"ext_type":    "extensions must be a list of strings",
		"ext_value":   "extensions must contain only strings",
		"limit_type":  "limit must be a non-negative whole number",
		"limit_neg":   "limit must be a non-negative whole number",
		"limit_frac":  "limit must be a non-negative whole number",
		"read_type":   "path must be a string",
		"print_type":  "paths must be a list of strings",
		"print_value": "paths must contain only strings",
	}
	for key, fragment := range want {
		if !strings.Contains(out[key], fragment) {
			t.Errorf("%s = %q, want %q", key, out[key], fragment)
		}
	}
}

// TestIndexWorkspacePermissionGrantUnavailable checks fail-closed gating.
func TestIndexWorkspacePermissionGrantUnavailable(t *testing.T) {
	script := `
local function err(fn)
  local ok, e = pcall(fn)
  if ok then return "NOERROR" end
  return tostring(e)
end
function invoke(name, args)
  return {
    scan = err(function() we.index.workspace.scan() end),
    read = err(function() we.index.workspace.read("a.go") end),
    fingerprint = err(function() we.index.workspace.fingerprint({"a.go"}) end),
  }
end
`
	run := func(t *testing.T, perms map[string]any, opts LuaOptions) map[string]string {
		t.Helper()
		rt := startIndexAPI(t, script, perms, opts)
		defer rt.Close()
		raw, err := rt.Invoke(context.Background(), "x", nil)
		if err != nil {
			t.Fatalf("invoke: %v", err)
		}
		var out map[string]string
		if err := json.Unmarshal(raw, &out); err != nil {
			t.Fatalf("result %s: %v", raw, err)
		}
		return out
	}
	caps := func() LuaCapabilities {
		return LuaCapabilities{
			IndexScan:        func(context.Context, []string, int) ([]IndexFileInfo, bool, error) { return nil, false, nil },
			IndexRead:        func(context.Context, string) (string, error) { return "", nil },
			IndexFingerprint: func(context.Context, []string) ([]IndexFingerprint, error) { return nil, nil },
		}
	}
	assertAll := func(t *testing.T, out map[string]string, fragment string) {
		t.Helper()
		for _, key := range []string{"scan", "read", "fingerprint"} {
			if !strings.Contains(out[key], fragment) {
				t.Errorf("%s = %q, want %q", key, out[key], fragment)
			}
		}
	}
	t.Run("no permission", func(t *testing.T) {
		out := run(t, map[string]any{}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: caps()})
		assertAll(t, out, "permission index is required")
	})
	t.Run("nil grant", func(t *testing.T) {
		out := run(t, map[string]any{"index": true}, LuaOptions{Capabilities: caps()})
		assertAll(t, out, "permission denied")
	})
	t.Run("false grant", func(t *testing.T) {
		out := run(t, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return false }, Capabilities: caps()})
		assertAll(t, out, "permission denied")
	})
	t.Run("unavailable", func(t *testing.T) {
		out := run(t, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }})
		want := map[string]string{
			"scan":        "index.workspace.scan: unavailable",
			"read":        "index.workspace.read: unavailable",
			"fingerprint": "index.workspace.fingerprint: unavailable",
		}
		for key, fragment := range want {
			if !strings.Contains(out[key], fragment) {
				t.Errorf("%s = %q, want %q", key, out[key], fragment)
			}
		}
	})
	t.Run("host errors", func(t *testing.T) {
		hostCaps := LuaCapabilities{
			IndexScan: func(context.Context, []string, int) ([]IndexFileInfo, bool, error) {
				return nil, false, errors.New("scan failed")
			},
			IndexRead:        func(context.Context, string) (string, error) { return "", errors.New("read failed") },
			IndexFingerprint: func(context.Context, []string) ([]IndexFingerprint, error) { return nil, errors.New("print failed") },
		}
		out := run(t, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: hostCaps})
		for key, fragment := range map[string]string{
			"scan":        "index.workspace.scan: scan failed",
			"read":        "index.workspace.read: read failed",
			"fingerprint": "index.workspace.fingerprint: print failed",
		} {
			if !strings.Contains(out[key], fragment) {
				t.Errorf("%s = %q, want %q", key, out[key], fragment)
			}
		}
	})
}

// TestIndexDBOpenRequiresRegistrationAndPermission checks index.db.open gating.
func TestIndexDBOpenRequiresRegistrationAndPermission(t *testing.T) {
	unregistered := `
function invoke(name, args)
  local ok, e = pcall(function() return we.index.db.open() end)
  if ok then return "NOERROR" end
  return tostring(e)
end
`
	rt := startIndexAPI(t, unregistered, map[string]any{"index": true}, LuaOptions{
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{IndexDBOpen: func(context.Context, string) (DBHandle, error) { return &fakeDBHandle{}, nil }},
	})
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !strings.Contains(string(raw), "index.db.open: index provider is not registered") {
		t.Fatalf("result = %s", raw)
	}
	rt.Close()

	script := `
we.index.register({id = "demo-index", query = function() return {status = "complete"} end})
function invoke(name, args)
  local ok, e = pcall(function() return we.index.db.open() end)
  if ok then return "OPENED" end
  return tostring(e)
end
`
	check := func(t *testing.T, script string, perms map[string]any, opts LuaOptions, want string) {
		t.Helper()
		rt := startIndexAPI(t, script, perms, opts)
		defer rt.Close()
		raw, err := rt.Invoke(context.Background(), "x", nil)
		if err != nil {
			t.Fatalf("invoke: %v", err)
		}
		if !strings.Contains(string(raw), want) {
			t.Fatalf("result = %s, want %q", raw, want)
		}
	}
	check(t, unregistered, map[string]any{}, LuaOptions{
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{IndexDBOpen: func(context.Context, string) (DBHandle, error) { return &fakeDBHandle{}, nil }},
	}, "index.db.open: permission index is required")
	check(t, unregistered, map[string]any{"index": true}, LuaOptions{
		Capabilities: LuaCapabilities{IndexDBOpen: func(context.Context, string) (DBHandle, error) { return &fakeDBHandle{}, nil }},
	}, "index.db.open: permission denied")
	check(t, unregistered, map[string]any{"index": true}, LuaOptions{
		IndexGrant:   func() bool { return false },
		Capabilities: LuaCapabilities{IndexDBOpen: func(context.Context, string) (DBHandle, error) { return &fakeDBHandle{}, nil }},
	}, "index.db.open: permission denied")
	check(t, script, map[string]any{"index": true}, LuaOptions{
		IndexGrant: func() bool { return true },
	}, "index.db.open: unavailable")
	check(t, script, map[string]any{"index": true}, LuaOptions{
		IndexGrant: func() bool { return true },
		Capabilities: LuaCapabilities{IndexDBOpen: func(context.Context, string) (DBHandle, error) {
			return nil, errors.New("open failed")
		}},
	}, "index.db.open: open failed")
}

// TestIndexDBOpenCachesAndCloses checks handle reuse and runtime cleanup.
func TestIndexDBOpenCachesAndCloses(t *testing.T) {
	script := `
we.index.register({id = "demo-index", query = function() return {status = "complete"} end})
function invoke(name, args)
  local first = we.index.db.open()
  local second = we.index.db.open()
  local info = first:exec("CREATE TABLE t(x)", {})
  local tx = first:transaction(function(tx)
    tx:exec("INSERT INTO t(x) VALUES(?)", {"one"})
    return "ok"
  end)
  return {same = first == second, changes = info.changes, tx = tx}
end
`
	handle := &fakeDBHandle{changes: 2}
	calls := 0
	var gotID string
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		IndexGrant: func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexDBOpen: func(ctx context.Context, providerID string) (DBHandle, error) {
				calls++
				gotID = providerID
				return handle, nil
			},
		},
	})
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !strings.Contains(string(raw), `"same":true`) || !strings.Contains(string(raw), `"changes":2`) ||
		!strings.Contains(string(raw), `"tx":"ok"`) {
		t.Fatalf("result = %s", raw)
	}
	if calls != 1 || gotID != "demo-index" {
		t.Fatalf("IndexDBOpen calls=%d id=%q, want 1 demo-index", calls, gotID)
	}
	if handle.closed {
		t.Fatal("handle closed before runtime close")
	}
	rt.Close()
	if !handle.closed {
		t.Fatal("handle not closed by runtime Close")
	}
	if len(handle.execQueries) == 0 || handle.commits != 1 {
		t.Fatalf("exec=%v commits=%d", handle.execQueries, handle.commits)
	}
}

// TestLuaIndexInvokeRequiresGrant checks the per-call grant on index operations.
func TestLuaIndexInvokeRequiresGrant(t *testing.T) {
	script := `
we.index.register({
  id = "demo-index",
  query = function(args) return {status = "complete", query = tostring(args.query or "")} end,
})
`
	allowed := false
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		Timeout:    time.Second,
		IndexGrant: func() bool { return allowed },
	})
	defer rt.Close()
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("denied invoke err=%v", err)
	}
	allowed = true
	raw, err := rt.Invoke(context.Background(), "index:query", map[string]any{"query": "Probe"})
	if err != nil || !strings.Contains(string(raw), `"query":"Probe"`) {
		t.Fatalf("allowed invoke raw=%s err=%v", raw, err)
	}
	allowed = false
	if _, err := rt.Invoke(context.Background(), "index:query", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("revoked invoke err=%v", err)
	}

	nilGrant := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{Timeout: time.Second})
	defer nilGrant.Close()
	if _, err := nilGrant.Invoke(context.Background(), "index:query", map[string]any{}); err == nil ||
		!strings.Contains(err.Error(), "permission denied") {
		t.Fatalf("nil grant err=%v", err)
	}
}

// TestIndexDBBytes checks we.index.db.size gating, value shapes and errors.
func TestIndexDBBytes(t *testing.T) {
	unregistered := `
function invoke(name, args)
  local ok, e = pcall(function() return we.index.db.size() end)
  if ok then return "NOERROR" end
  return tostring(e)
end
`
	registered := `
we.index.register({id = "demo-index", query = function() return {status = "complete"} end})
function invoke(name, args)
  local ok, e = pcall(function() return we.index.db.size() end)
  if ok then return {kind = type(e), value = e} end
  return {err = tostring(e)}
end
`
	call := func(t *testing.T, script string, perms map[string]any, opts LuaOptions) string {
		t.Helper()
		rt := startIndexAPI(t, script, perms, opts)
		defer rt.Close()
		raw, err := rt.Invoke(context.Background(), "x", nil)
		if err != nil {
			t.Fatalf("invoke: %v", err)
		}
		return string(raw)
	}
	caps := LuaCapabilities{IndexDBBytes: func(ctx context.Context, providerID string) (int64, error) {
		if providerID != "demo-index" {
			return 0, errors.New("wrong id")
		}
		return 4096, nil
	}}
	if got := call(t, registered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: caps}); !strings.Contains(got, `"kind":"number"`) || !strings.Contains(got, `"value":4096`) {
		t.Fatalf("happy = %s", got)
	}
	large := LuaCapabilities{IndexDBBytes: func(context.Context, string) (int64, error) { return 1 << 60, nil }}
	if got := call(t, registered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: large}); !strings.Contains(got, `"kind":"string"`) || !strings.Contains(got, `"value":"1152921504606846976"`) {
		t.Fatalf("large = %s", got)
	}
	if got := call(t, unregistered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: caps}); !strings.Contains(got, "index.db.size: index provider is not registered") {
		t.Fatalf("unregistered = %s", got)
	}
	if got := call(t, unregistered, map[string]any{}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: caps}); !strings.Contains(got, "index.db.size: permission index is required") {
		t.Fatalf("no permission = %s", got)
	}
	if got := call(t, unregistered, map[string]any{"index": true}, LuaOptions{Capabilities: caps}); !strings.Contains(got, "index.db.size: permission denied") {
		t.Fatalf("nil grant = %s", got)
	}
	if got := call(t, unregistered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return false }, Capabilities: caps}); !strings.Contains(got, "index.db.size: permission denied") {
		t.Fatalf("false grant = %s", got)
	}
	if got := call(t, registered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }}); !strings.Contains(got, "index.db.size: unavailable") {
		t.Fatalf("unavailable = %s", got)
	}
	failing := LuaCapabilities{IndexDBBytes: func(context.Context, string) (int64, error) { return 0, errors.New("size failed") }}
	if got := call(t, registered, map[string]any{"index": true}, LuaOptions{IndexGrant: func() bool { return true }, Capabilities: failing}); !strings.Contains(got, "index.db.size: size failed") {
		t.Fatalf("error = %s", got)
	}
}

// TestLuaIndexInvokeLongBudget checks an index handler may exceed the default
// invocation timeout when IndexTimeout is configured.
func TestLuaIndexInvokeLongBudget(t *testing.T) {
	script := `
we.index.register({
  id = "demo-index",
  query = function(args)
    local scanned = we.index.workspace.scan({})
    return {status = "complete", files = #scanned.files}
  end,
})
`
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		Timeout:      50 * time.Millisecond,
		IndexTimeout: 5 * time.Second,
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexScan: func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error) {
				select {
				case <-time.After(200 * time.Millisecond):
				case <-ctx.Done():
					return nil, false, ctx.Err()
				}
				return []IndexFileInfo{{Path: "a.go", Size: 1, ModTime: 1}}, false, nil
			},
		},
	})
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "index:query", map[string]any{"query": "Probe"})
	if err != nil || !strings.Contains(string(raw), `"files":1`) {
		t.Fatalf("long index invoke raw=%s err=%v", raw, err)
	}
}

// TestLuaIndexInvokeParentCancel checks parent context cancellation aborts a
// long-budget index handler.
func TestLuaIndexInvokeParentCancel(t *testing.T) {
	script := `
we.index.register({
  id = "demo-index",
  query = function(args)
    we.index.workspace.scan({})
    return {status = "complete"}
  end,
})
`
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		Timeout:      50 * time.Millisecond,
		IndexTimeout: time.Hour,
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexScan: func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error) {
				<-ctx.Done()
				return nil, false, ctx.Err()
			},
		},
	})
	defer rt.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Millisecond)
	defer cancel()
	if _, err := rt.Invoke(ctx, "index:query", map[string]any{"query": "Probe"}); err == nil ||
		!strings.Contains(err.Error(), "context deadline exceeded") && !strings.Contains(err.Error(), "context canceled") {
		t.Fatalf("canceled index invoke err=%v", err)
	}
}

// TestIndexAPITimeout checks workspace calls use the capped index API budget
// rather than the default invocation timeout.
func TestIndexAPITimeout(t *testing.T) {
	script := `
function invoke(name, args)
  local ok, e = pcall(function() return we.index.workspace.scan({}) end)
  if ok then return "NOERROR" end
  return tostring(e)
end
`
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		Timeout:      time.Second,
		IndexTimeout: 30 * time.Millisecond,
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexScan: func(ctx context.Context, extensions []string, limit int) ([]IndexFileInfo, bool, error) {
				<-ctx.Done()
				return nil, false, ctx.Err()
			},
		},
	})
	defer rt.Close()
	start := time.Now()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	elapsed := time.Since(start)
	if err != nil {
		t.Fatalf("invoke: %v", err)
	}
	if !strings.Contains(string(raw), "deadline exceeded") {
		t.Fatalf("result = %s, want deadline exceeded", raw)
	}
	if elapsed > 500*time.Millisecond {
		t.Fatalf("api call bounded at %v, want index API timeout", elapsed)
	}
}

// slowIndexDBHandle delays queries and writes so tests can observe their timeouts.
type slowIndexDBHandle struct {
	*fakeDBHandle
	delay time.Duration
}

func (s *slowIndexDBHandle) wait(ctx context.Context) error {
	select {
	case <-time.After(s.delay):
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

// Query blocks for the configured delay or until the context ends.
func (s *slowIndexDBHandle) Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error) {
	if err := s.wait(ctx); err != nil {
		return nil, err
	}
	return s.fakeDBHandle.Query(ctx, query, args, maxRows)
}

// Exec blocks for the configured delay or until the context ends.
func (s *slowIndexDBHandle) Exec(ctx context.Context, query string, args []any) (int64, int64, error) {
	if err := s.wait(ctx); err != nil {
		return 0, 0, err
	}
	return s.fakeDBHandle.Exec(ctx, query, args)
}

// TestIndexDBHandleUsesIndexTimeout checks that both the private index database
// handle and its transaction handle apply the index budget.
func TestIndexDBHandleUsesIndexTimeout(t *testing.T) {
	script := `
we.index.register({
  id = "demo-index",
  contract = 1,
  query = function(req)
    local db = we.index.db.open()
    local rows = db:query("SELECT 1 AS one", {}, 5)
    db:transaction(function(tx)
      tx:exec("INSERT INTO t(x) VALUES(?)", {1})
    end)
    return {status = "complete", records = {{path = "a.go", start = 1, ["end"] = 1, kind = "func", name = tostring(rows[1].one)}}}
  end,
})
function invoke(name, args) return {ok = true} end
`
	rt := startIndexAPI(t, script, map[string]any{"index": true}, LuaOptions{
		Timeout:      20 * time.Millisecond,
		IndexTimeout: 5 * time.Second,
		IndexGrant:   func() bool { return true },
		Capabilities: LuaCapabilities{
			IndexDBOpen: func(ctx context.Context, providerID string) (DBHandle, error) {
				return &slowIndexDBHandle{fakeDBHandle: &fakeDBHandle{rows: []map[string]any{{"one": int64(7)}}}, delay: 60 * time.Millisecond}, nil
			},
		},
	})
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "index:query", map[string]any{"action": "search", "query": "x"})
	if err != nil {
		t.Fatalf("index query failed under the short extension timeout: %v", err)
	}
	if !strings.Contains(string(raw), `"one"`) && !strings.Contains(string(raw), "a.go") {
		t.Fatalf("unexpected reply: %s", raw)
	}
}

// EOF: "index_api_test.go"
