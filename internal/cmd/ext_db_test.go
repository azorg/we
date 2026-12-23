// File: "ext_db_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

func openTestDB(t *testing.T, quotaMB int) (*extDBManager, ext.DBHandle, string) {
	t.Helper()
	agentDir := t.TempDir()
	m := newExtDBManager(agentDir, "dbdemo", quotaMB)
	h, err := m.Open(context.Background(), "notes")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	return m, h, filepath.Join(agentDir, "ext-db", "dbdemo", "notes.sqlite")
}

// TestExtDB_OpenAndPaths checks directory/file permissions, name validation,
// listing and close behavior.
func TestExtDB_OpenAndPaths(t *testing.T) {
	ctx := context.Background()
	agentDir := t.TempDir()
	m := newExtDBManager(agentDir, "dbdemo", 0)
	for _, bad := range []string{"", "..", "a/b", "Bad", "a.b", "-x", strings.Repeat("a", 33)} {
		if _, err := m.Open(ctx, bad); err == nil {
			t.Fatalf("open accepted invalid name %q", bad)
		}
	}
	h, err := m.Open(ctx, "notes")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	path := filepath.Join(agentDir, "ext-db", "dbdemo", "notes.sqlite")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("database file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("database mode = %o, want 0600", info.Mode().Perm())
	}
	dirInfo, err := os.Stat(filepath.Dir(path))
	if err != nil || dirInfo.Mode().Perm() != 0o700 {
		t.Errorf("database dir mode = %v err=%v, want 0700", dirInfo, err)
	}
	same, err := m.Open(ctx, "notes")
	if err != nil || same != h {
		t.Errorf("second open = %v err=%v, want same handle", same, err)
	}
	names, err := m.List()
	if err != nil || len(names) != 1 || names[0] != "notes" {
		t.Errorf("list = %v err=%v", names, err)
	}
	if err := h.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if _, _, err := h.Exec(ctx, "CREATE TABLE x(id INTEGER)", nil); err == nil {
		t.Errorf("exec after close must fail")
	}
	reopened, err := m.Open(ctx, "notes")
	if err != nil || reopened == h {
		t.Errorf("reopen after close = %v err=%v", reopened, err)
	}
	m.Close()
}

// TestExtDB_ExecQueryAndTypes checks parameters, row conversion and NULL.
func TestExtDB_ExecQueryAndTypes(t *testing.T) {
	ctx := context.Background()
	_, h, _ := openTestDB(t, 0)
	steps := []struct {
		query string
		args  []any
	}{
		{"CREATE TABLE t(id INTEGER PRIMARY KEY, name TEXT, score REAL, data BLOB)", nil},
		{"INSERT INTO t(name, score, data) VALUES(?, ?, ?)", []any{"alpha", 1.5, string([]byte{'a', 0, 'b'})}},
	}
	for _, step := range steps {
		if _, _, err := h.Exec(ctx, step.query, step.args); err != nil {
			t.Fatalf("exec %q: %v", step.query, err)
		}
	}
	rows, err := h.Query(ctx, "SELECT id, name, score, data, NULL AS missing FROM t WHERE name = ?", []any{"alpha"}, 0)
	if err != nil || len(rows) != 1 {
		t.Fatalf("query rows=%v err=%v", rows, err)
	}
	row := rows[0]
	if row["id"] != int64(1) || row["name"] != "alpha" || row["score"] != 1.5 {
		t.Errorf("row = %#v", row)
	}
	blob, _ := row["data"].(string)
	if blob != string([]byte{'a', 0, 'b'}) {
		t.Errorf("blob = %q", blob)
	}
	if _, present := row["missing"]; present {
		t.Errorf("NULL column must be omitted: %#v", row)
	}
	if _, _, err := h.Exec(ctx, "INSERT INTO t(name) VALUES(?)", nil); err == nil {
		t.Errorf("parameter count mismatch must fail")
	}
	if _, _, err := h.Exec(ctx, "INSERT INTO t(name) VALUES(?)", []any{"x", "extra"}); err == nil {
		t.Errorf("extra parameter must fail")
	}
	if _, err := h.Query(ctx, "SELECT * FROM t", nil, 0); err != nil {
		t.Errorf("select all: %v", err)
	}
	if _, err := h.Query(ctx, "SELECT * FROM t", nil, 0); err != nil {
		t.Errorf("repeat select: %v", err)
	}
	// Row limit is reported without partial rows.
	for i := 0; i < 4; i++ {
		if _, _, err := h.Exec(ctx, "INSERT INTO t(name) VALUES(?)", []any{"x"}); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := h.Query(ctx, "SELECT id FROM t", nil, 2); err == nil || !strings.Contains(err.Error(), "row limit") {
		t.Errorf("row limit error = %v", err)
	}
}

// TestExtDB_SQLIsolation checks forbidden statements, PRAGMA and ATTACH.
func TestExtDB_SQLIsolation(t *testing.T) {
	ctx := context.Background()
	_, h, _ := openTestDB(t, 0)
	if _, _, err := h.Exec(ctx, "CREATE TABLE t(id INTEGER)", nil); err != nil {
		t.Fatal(err)
	}
	outside := filepath.Join(t.TempDir(), "outside.db")
	for _, query := range []string{
		"ATTACH DATABASE '" + outside + "' AS other",
		"PRAGMA journal_mode=DELETE",
		"VACUUM",
		"VACUUM INTO '" + outside + "'",
		"SELECT load_extension('nope')",
		"SELECT writefile('/tmp/ext-db-write-nope', 'x')",
		"SELECT readfile('/etc/hostname')",
		"CREATE TABLE x(id INTEGER); DROP TABLE t",
		"CREATE VIRTUAL TABLE v USING dbstat",
	} {
		if _, _, err := h.Exec(ctx, query, nil); err == nil {
			t.Errorf("query must be rejected: %s", query)
		}
	}
	if _, err := os.Stat(outside); err == nil {
		t.Errorf("outside database file was created")
	}
	// ATTACH via query returns rows; still rejected by the SQL validator.
	if _, err := h.Query(ctx, "SELECT 1; SELECT 2", nil, 0); err == nil {
		t.Errorf("multi-statement query must fail")
	}
	if _, err := h.Query(ctx, "SELECT * FROM pragma_table_info('t')", nil, 0); err == nil {
		t.Errorf("pragma table function must fail")
	}
}

// TestExtDB_FTS5AndTransactions checks FTS5 queries, rollback and commit.
func TestExtDB_FTS5AndTransactions(t *testing.T) {
	ctx := context.Background()
	_, h, _ := openTestDB(t, 0)
	if _, _, err := h.Exec(ctx, "CREATE VIRTUAL TABLE docs USING fts5(body)", nil); err != nil {
		t.Fatalf("create fts5: %v", err)
	}
	if _, _, err := h.Exec(ctx, "INSERT INTO docs(body) VALUES(?)", []any{"alpha beta"}); err != nil {
		t.Fatalf("insert fts5: %v", err)
	}
	rows, err := h.Query(ctx, "SELECT body FROM docs WHERE docs MATCH ?", []any{"alpha"}, 0)
	if err != nil || len(rows) != 1 || rows[0]["body"] != "alpha beta" {
		t.Fatalf("fts5 query rows=%v err=%v", rows, err)
	}
	if _, _, err := h.Exec(ctx, "CREATE TABLE items(id INTEGER PRIMARY KEY, value TEXT)", nil); err != nil {
		t.Fatal(err)
	}
	if err := h.Begin(ctx); err != nil {
		t.Fatalf("begin: %v", err)
	}
	if _, _, err := h.Exec(ctx, "INSERT INTO items(value) VALUES(?)", []any{"rolled back"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Rollback(ctx); err != nil {
		t.Fatalf("rollback: %v", err)
	}
	rows, err = h.Query(ctx, "SELECT count(*) AS n FROM items", nil, 0)
	if err != nil || len(rows) != 1 || rows[0]["n"] != int64(0) {
		t.Errorf("rollback count rows=%v err=%v", rows, err)
	}
	if err := h.Begin(ctx); err != nil {
		t.Fatal(err)
	}
	if _, _, err := h.Exec(ctx, "INSERT INTO items(value) VALUES(?)", []any{"committed"}); err != nil {
		t.Fatal(err)
	}
	if err := h.Commit(ctx); err != nil {
		t.Fatal(err)
	}
	rows, err = h.Query(ctx, "SELECT value FROM items", nil, 0)
	if err != nil || len(rows) != 1 || rows[0]["value"] != "committed" {
		t.Errorf("commit rows=%v err=%v", rows, err)
	}
	if err := h.Rollback(ctx); err == nil {
		t.Errorf("rollback without transaction must fail")
	}
	if err := h.Begin(ctx); err != nil {
		t.Fatal(err)
	}
	if err := h.Begin(ctx); err == nil {
		t.Errorf("nested begin must fail")
	}
	if err := h.Rollback(ctx); err != nil {
		t.Fatal(err)
	}
}

// TestExtDB_UserVersionAndQuota checks migrations state and quota limits.
func TestExtDB_UserVersionAndQuota(t *testing.T) {
	ctx := context.Background()
	_, h, _ := openTestDB(t, 1)
	if v, err := h.UserVersion(ctx); err != nil || v != 0 {
		t.Fatalf("initial user_version = %d err=%v", v, err)
	}
	if err := h.SetUserVersion(ctx, 7); err != nil {
		t.Fatalf("set user_version: %v", err)
	}
	if v, err := h.UserVersion(ctx); err != nil || v != 7 {
		t.Fatalf("user_version = %d err=%v", v, err)
	}
	if err := h.SetUserVersion(ctx, -1); err == nil {
		t.Errorf("negative user_version must fail")
	}
	if _, _, err := h.Exec(ctx, "CREATE TABLE big(id INTEGER PRIMARY KEY, body TEXT)", nil); err != nil {
		t.Fatal(err)
	}
	payload := strings.Repeat("x", 150000)
	var quotaErr error
	for i := 0; i < 20; i++ {
		if _, _, quotaErr = h.Exec(ctx, "INSERT INTO big(body) VALUES(?)", []any{payload}); quotaErr != nil {
			break
		}
	}
	if quotaErr == nil {
		t.Fatalf("inserts over 1 MiB quota all succeeded")
	}
	if !strings.Contains(quotaErr.Error(), "quota") && !strings.Contains(quotaErr.Error(), "full") {
		t.Errorf("quota error = %v", quotaErr)
	}
	// Existing data remains queryable after the quota error.
	rows, err := h.Query(ctx, "SELECT count(*) AS n FROM big", nil, 0)
	if err != nil || len(rows) != 1 {
		t.Errorf("query after quota error rows=%v err=%v", rows, err)
	}
}

// TestExtDB_SymlinkAndCancel checks symlink rejection and context cancel.
func TestExtDB_SymlinkAndCancel(t *testing.T) {
	ctx := context.Background()
	agentDir := t.TempDir()
	dir := filepath.Join(agentDir, "ext-db", "dbdemo")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target.txt")
	if err := os.WriteFile(target, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(target, filepath.Join(dir, "evil.sqlite")); err != nil {
		t.Fatal(err)
	}
	m := newExtDBManager(agentDir, "dbdemo", 0)
	if _, err := m.Open(ctx, "evil"); err == nil {
		t.Errorf("symlink database must be rejected")
	}
	h, err := m.Open(ctx, "notes")
	if err != nil {
		t.Fatal(err)
	}
	cancelCtx, cancel := context.WithCancel(ctx)
	cancel()
	if _, _, err := h.Exec(cancelCtx, "CREATE TABLE x(id INTEGER)", nil); err == nil {
		t.Errorf("cancelled exec must fail")
	}
	m.Close()
}

// TestExtDB_LuaExtension checks the we.db capability through the real host
// with an installed Lua extension: migration, transactions, isolation and
// permission denial.
func TestExtDB_LuaExtension(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	root := filepath.Join(agentDir, "ext")
	dbDir := writeExtFiles(t, root, "dbdemo", `name: dbdemo
version: 0.1.0
api_version: "1"
runtime: lua
description: SQLite capability test
entry: main.lua
permissions:
  db: true
`, `
function register()
  return {tools={{name="db_probe", description="probe", schema={type="object", properties={}}}}, hooks={}}
end
function invoke(name, args)
  local db = we.db.open("notes")
  db:exec("CREATE TABLE IF NOT EXISTS t(id INTEGER PRIMARY KEY, body TEXT)")
  db:exec("INSERT INTO t(body) VALUES(?)", {"hello"})
  db:transaction(function(tx)
    tx:exec("INSERT INTO t(body) VALUES(?)", {"tx"})
  end)
  local rows = db:query("SELECT body FROM t ORDER BY id")
  local version = db:user_version()
  db:set_user_version(version + 1)
  local attach = not pcall(function() db:exec("ATTACH DATABASE '/tmp/db-attach-nope.db' AS other") end)
  local vacuum = not pcall(function() db:exec("VACUUM") end)
  local pragma = not pcall(function() db:exec("PRAGMA journal_mode=DELETE") end)
  local names = we.db.list()
  return {rows=rows, version=version, attach=attach, vacuum=vacuum, pragma=pragma, names=names}
end
`)
	deniedDir := writeExtFiles(t, root, "dbdenied", `name: dbdenied
version: 0.1.0
api_version: "1"
runtime: lua
description: SQLite denied capability test
entry: main.lua
permissions: {}
`, `
function register()
  return {tools={{name="db_denied", description="denied probe", schema={type="object", properties={}}}}, hooks={}}
end
function invoke(name, args)
  local ok, err = pcall(function() return we.db.open("notes") end)
  return {ok=ok, err=tostring(err)}
end
`)
	host := newExtHost(ws, false, 2*time.Second, nil)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{dbDir, deniedDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatalf("register: %v", err)
	}
	defer res.cleanup()
	for _, w := range res.warnings {
		t.Errorf("unexpected warning: %s", w)
	}
	call := func(name string) map[string]any {
		t.Helper()
		tool, ok := reg.Get(name)
		if !ok {
			t.Fatalf("tool %s missing: %v", name, reg.SortedNames())
		}
		result, err := tool.Handler(context.Background(), ws, json.RawMessage(`{}`), tools.StrictPolicy())
		if err != nil || result.IsError {
			t.Fatalf("%s = %+v err=%v", name, result, err)
		}
		var out map[string]any
		if err := json.Unmarshal([]byte(result.Output), &out); err != nil {
			t.Fatalf("%s output = %q: %v", name, result.Output, err)
		}
		return out
	}
	out := call("db_probe")
	rows, _ := out["rows"].([]any)
	if len(rows) != 2 {
		t.Fatalf("rows = %#v", out["rows"])
	}
	first, _ := rows[0].(map[string]any)
	second, _ := rows[1].(map[string]any)
	if first["body"] != "hello" || second["body"] != "tx" {
		t.Errorf("rows = %#v", rows)
	}
	if out["version"] != float64(0) {
		t.Errorf("version = %v", out["version"])
	}
	for _, key := range []string{"attach", "vacuum", "pragma"} {
		if out[key] != true {
			t.Errorf("%s blocked = %v, want true", key, out[key])
		}
	}
	names, _ := out["names"].([]any)
	if len(names) != 1 || names[0] != "notes" {
		t.Errorf("names = %#v", names)
	}
	path := filepath.Join(agentDir, "ext-db", "dbdemo", "notes.sqlite")
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("database file missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("database mode = %o, want 0600", info.Mode().Perm())
	}
	if _, err := os.Stat(filepath.Join(agentDir, "ext-db", "dbdenied", "notes.sqlite")); !os.IsNotExist(err) {
		t.Errorf("denied extension created a database file: %v", err)
	}
	denied := call("db_denied")
	if denied["ok"] != false || !strings.Contains(fmt.Sprint(denied["err"]), "permission denied: db.open") {
		t.Errorf("denied result = %#v", denied)
	}
}

// EOF: "ext_db_test.go"
