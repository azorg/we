// File: "db_test.go"

package ext

import (
	"context"
	"errors"
	"strings"
	"testing"
)

// fakeDBHandle implements DBHandle for Lua binding tests.
type fakeDBHandle struct {
	execQueries  []string
	execArgs     [][]any
	queryQueries []string
	queryMaxRows []int
	rows         []map[string]any
	changes      int64
	lastID       int64
	userVersion  int64
	begins       int
	commits      int
	rollbacks    int
	closed       bool
	beginErr     error
	execErr      error
	queryErr     error
	versionErr   error
	inTx         bool
}

func (f *fakeDBHandle) Exec(ctx context.Context, query string, args []any) (int64, int64, error) {
	if f.closed {
		return 0, 0, errors.New("handle is closed")
	}
	f.execQueries = append(f.execQueries, query)
	f.execArgs = append(f.execArgs, args)
	return f.changes, f.lastID, f.execErr
}

func (f *fakeDBHandle) Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error) {
	if f.closed {
		return nil, errors.New("handle is closed")
	}
	f.queryQueries = append(f.queryQueries, query)
	f.queryMaxRows = append(f.queryMaxRows, maxRows)
	return f.rows, f.queryErr
}

func (f *fakeDBHandle) Begin(ctx context.Context) error {
	if f.beginErr != nil {
		return f.beginErr
	}
	if f.inTx {
		return errors.New("transaction already active")
	}
	f.inTx = true
	f.begins++
	return nil
}

func (f *fakeDBHandle) Commit(ctx context.Context) error {
	if !f.inTx {
		return errors.New("no active transaction")
	}
	f.inTx = false
	f.commits++
	return nil
}

func (f *fakeDBHandle) Rollback(ctx context.Context) error {
	if !f.inTx {
		return errors.New("no active transaction")
	}
	f.inTx = false
	f.rollbacks++
	return nil
}

func (f *fakeDBHandle) UserVersion(ctx context.Context) (int64, error) {
	if f.versionErr != nil {
		return 0, f.versionErr
	}
	return f.userVersion, nil
}

func (f *fakeDBHandle) SetUserVersion(ctx context.Context, version int64) error {
	if f.versionErr != nil {
		return f.versionErr
	}
	f.userVersion = version
	return nil
}

func (f *fakeDBHandle) Close() error {
	f.closed = true
	return nil
}

// TestLuaDB_PermissionsAndUnavailable checks manifest permission gating and
// missing host capability errors.
func TestLuaDB_PermissionsAndUnavailable(t *testing.T) {
	script := `
function invoke(name, args)
  return {
    open = not pcall(function() return we.db.open("notes") end),
    list = not pcall(function() return we.db.list() end),
  }
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{}
	rt, err := StartLua(dir, m, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"open":true`) || !strings.Contains(string(raw), `"list":true`) {
		t.Fatalf("permission denial = %s", raw)
	}
	dir2, m2 := makeLuaExt(t, script)
	m2.Permissions = map[string]any{"db": true}
	rt2, err := StartLua(dir2, m2, LuaOptions{})
	if err != nil {
		t.Fatal(err)
	}
	defer rt2.Close()
	raw, err = rt2.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(raw), `"open":true`) || !strings.Contains(string(raw), `"list":true`) {
		t.Fatalf("unavailable errors = %s", raw)
	}
}

// TestLuaDB_ManifestValidation checks permissions.db and limits.db-max-mb.
func TestLuaDB_ManifestValidation(t *testing.T) {
	base := Manifest{Name: "dbdemo", Version: "0.1.0", APIVersion: "1", Runtime: "lua", Description: "db"}
	for _, tc := range []struct {
		name string
		perm map[string]any
		ok   bool
	}{
		{"absent", map[string]any{}, true},
		{"enabled", map[string]any{"db": true}, true},
		{"disabled", map[string]any{"db": false}, true},
		{"non-bool", map[string]any{"db": "yes"}, false},
		{"limit-default", map[string]any{"db": true, "limits": map[string]any{}}, true},
		{"limit-ok", map[string]any{"db": true, "limits": map[string]any{"db-max-mb": 256}}, true},
		{"limit-zero", map[string]any{"db": true, "limits": map[string]any{"db-max-mb": 0}}, false},
		{"limit-big", map[string]any{"db": true, "limits": map[string]any{"db-max-mb": 257}}, false},
		{"limit-string", map[string]any{"db": true, "limits": map[string]any{"db-max-mb": "32"}}, false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			m := base
			m.Permissions = tc.perm
			ds := Validate(m)
			if tc.ok && len(ds) != 0 {
				t.Fatalf("unexpected diagnostics: %v", ds)
			}
			if !tc.ok && len(ds) == 0 {
				t.Fatalf("expected diagnostic")
			}
		})
	}
	if mb, ok := ManifestDBMaxMB(Manifest{Permissions: map[string]any{"limits": map[string]any{"db-max-mb": 1.0}}}); !ok || mb != 1 {
		t.Errorf("YAML float db-max-mb = %d ok=%v", mb, ok)
	}
}

// TestLuaDB_OpenExecQuery checks open caching, params, results and limits.
func TestLuaDB_OpenExecQuery(t *testing.T) {
	handle := &fakeDBHandle{
		changes: 3, lastID: 1, userVersion: 2,
		rows: []map[string]any{{
			"i":     int64(7),
			"big":   int64(9007199254740993),
			"f":     1.5,
			"s":     "text",
			"b":     []byte{0, 'a'},
			"empty": nil,
		}},
	}
	script := `
function invoke(name, args)
  local db = we.db.open("notes")
  local again = we.db.open("notes")
  local info = db:exec("INSERT INTO t(x) VALUES(?,?,?)", {true, 2, "three"})
  local rows = db:query("SELECT * FROM t WHERE i > ?", {0})
  local limited = db:query("SELECT 1", nil, 3)
  local before = db:user_version()
  db:set_user_version(9)
  local after = db:user_version()
  local tx = db:transaction(function(tx)
    tx:exec("UPDATE t SET x = 1")
    return "tx-ok"
  end)
  local names = we.db.list()
  db:close()
  local closed = not pcall(function() db:exec("SELECT 1") end)
  local reopened = we.db.open("notes")
  local row = rows[1]
  return {
    same = again == db,
    changes = info.changes, last = info.last_insert_id,
    row_count = #rows, i = row.i, big = row.big, big_type = type(row.big),
    f = row.f, s = row.s, blob = row.b, miss = row.empty == nil,
    names = names,
    before = before, after = after,
    closed = closed, tx = tx, reopened = reopened ~= nil,
    limited = #limited,
  }
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"db": true}
	capCalls := 0
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		DBOpen: func(ctx context.Context, name string) (DBHandle, error) {
			capCalls++
			if name != "notes" {
				return nil, errors.New("unexpected name")
			}
			return handle, nil
		},
		DBList: func(ctx context.Context) ([]string, error) {
			return []string{"notes", "other"}, nil
		},
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v out=%s", err, raw)
	}
	out := string(raw)
	for _, want := range []string{
		`"same":true`, `"changes":3`, `"last":1`, `"row_count":1`,
		`"i":7`, `"big":"9007199254740993"`, `"big_type":"string"`, `"f":1.5`,
		`"s":"text"`, `"miss":true`, `"before":2`, `"after":9`, `"closed":true`,
		`"tx":"tx-ok"`, `"reopened":true`, `"limited":1`,
		`"notes"`, `"other"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %s: %s", want, out)
		}
	}
	if len(handle.execArgs) != 2 {
		t.Fatalf("exec calls = %v", handle.execArgs)
	}
	args := handle.execArgs[0]
	if len(args) != 3 || args[0] != true || args[1] != float64(2) || args[2] != "three" {
		t.Errorf("exec args = %#v", args)
	}
	if len(handle.queryMaxRows) < 2 || handle.queryMaxRows[0] != 500 || handle.queryMaxRows[1] != 3 {
		t.Errorf("query max rows = %v", handle.queryMaxRows)
	}
	if handle.commits != 1 || handle.rollbacks != 0 {
		t.Errorf("transaction counts = commits %d rollbacks %d", handle.commits, handle.rollbacks)
	}
	if capCalls != 2 {
		t.Errorf("DBOpen calls = %d, want 2 (closed handle reopened)", capCalls)
	}
}

// TestLuaDB_ErrorsAndRollback checks validation errors and transaction rollback.
func TestLuaDB_ErrorsAndRollback(t *testing.T) {
	handle := &fakeDBHandle{}
	script := `
local function expect_error(fn)
  local ok, err = pcall(fn)
  if not ok then
    return tostring(err)
  end
  return "NOERROR"
end
function invoke(name, args)
  local db = we.db.open("notes")
  local out = {}
  out.bad_params = expect_error(function() db:exec("SELECT ?", {foo = 1}) end)
  out.bad_param_type = expect_error(function() db:exec("SELECT ?", {{}}) end)
  out.bad_rows = expect_error(function() db:query("SELECT 1", nil, 0) end)
  out.bad_rows_big = expect_error(function() db:query("SELECT 1", nil, 5001) end)
  out.bad_version = expect_error(function() db:set_user_version(-1) end)
  out.rollback = expect_error(function()
    return db:transaction(function(tx)
      tx:exec("UPDATE t SET x = 1")
      error("boom")
    end)
  end)
  out.tx_commit = db:transaction(function(tx)
    tx:exec("UPDATE t SET x = 2")
    return "ok"
  end)
  return out
end
`
	dir, m := makeLuaExt(t, script)
	m.Permissions = map[string]any{"db": true}
	rt, err := StartLua(dir, m, LuaOptions{Capabilities: LuaCapabilities{
		DBOpen: func(ctx context.Context, name string) (DBHandle, error) { return handle, nil },
		DBList: func(ctx context.Context) ([]string, error) { return []string{"notes"}, nil },
	}})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	raw, err := rt.Invoke(context.Background(), "x", nil)
	if err != nil {
		t.Fatalf("invoke: %v out=%s", err, raw)
	}
	out := string(raw)
	for _, want := range []string{
		"db.exec: params must be an array",
		"db.exec: params must contain only nil, boolean, number or string",
		"db.query: max_rows must be a whole number 1..5000",
		"db.set_user_version: version must be a whole number 0..2147483647",
		`"tx_commit":"ok"`,
	} {
		if !strings.Contains(out, want) {
			t.Errorf("output missing %s: %s", want, out)
		}
	}
	if !strings.Contains(out, "db.transaction: ") || !strings.Contains(out, "boom") {
		t.Errorf("rollback error output = %s", out)
	}
	if handle.rollbacks != 1 || handle.commits != 1 {
		t.Errorf("rollbacks=%d commits=%d, want 1/1", handle.rollbacks, handle.commits)
	}
}

// EOF: "db_test.go"
