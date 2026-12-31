// File: "ext_index_host_test.go"

package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// extIndexHostScript registers a provider that exercises the workspace broker
// and the private index database from the query handler.
const extIndexHostScript = `
local function err(fn)
  local ok, e = pcall(fn)
  if ok then return "NOERROR" end
  return tostring(e)
end

we.index.register({
  id = "host-index",
  contract = 1,
  query = function(req)
    local scanned = we.index.workspace.scan({extensions = {"lua"}})
    local first = scanned.files[1]
    if not first then
      return {status = "error", message = "no files"}
    end
    local text = we.index.workspace.read(first.path)
    local prints = we.index.workspace.fingerprint({first.path})
    local db = we.index.db.open()
    db:exec("CREATE TABLE IF NOT EXISTS recs(path TEXT, name TEXT, sha TEXT, body TEXT)", {})
    db:exec("DELETE FROM recs", {})
    local tx = db:transaction(function(tx)
      tx:exec("INSERT INTO recs(path, name, sha, body) VALUES(?, ?, ?, ?)",
        {first.path, req.query or "", prints.files[1].sha256, text})
      return "ok"
    end)
    local rows = db:query("SELECT path, name, sha, body FROM recs ORDER BY path", {}, 10)
    local size = we.index.db.size()
    local records = {}
    for _, row in ipairs(rows) do
      table.insert(records, {
        path = row.path, start = 1, ["end"] = 1, line = 1,
        kind = "func", name = row.body, language = "lua", provider = "host-index",
      })
    end
    local envErr = err(function() return we.index.workspace.read(".env") end)
    local linkErr = err(function() return we.index.workspace.read("link.lua") end)
    return {
      status = "complete",
      records = records,
      warnings = {
        "sha=" .. (rows[1] and rows[1].sha or ""),
        "tx=" .. tostring(tx),
        "size=" .. tostring(size),
        "env=" .. envErr,
        "link=" .. linkErr,
      },
    }
  end,
})

function register() return {tools = {}, hooks = {}} end
`

// extIndexHostManifest returns the installed-provider index manifest.
func extIndexHostManifest() string {
	return `name: idxhost
version: 0.1.0
api-version: "1"
runtime: lua
description: index host fixture
entry: main.lua
permissions: {index: true}
provides:
  index:
    id: host-index
    contract: 1
    languages:
      lua: [lua]
    kinds: [func]
    actions: [query]
`
}

// setupIndexHostFixture prepares a hermetic agent dir, workspace and store dir.
func setupIndexHostFixture(t *testing.T) (string, string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	body := []byte("return 1\n")
	if err := os.WriteFile(filepath.Join(ws, "a.lua"), body, 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".env"), []byte("SECRET=topsecret\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixture requires a Unix host")
	}
	if err := os.Symlink(filepath.Join(ws, "a.lua"), filepath.Join(ws, "link.lua")); err != nil {
		t.Fatal(err)
	}
	sum := sha256.Sum256(body)
	return home, ws, hex.EncodeToString(sum[:])
}

// TestExtIndexHostWorkspaceAndDB checks broker and private DB wiring.
func TestExtIndexHostWorkspaceAndDB(t *testing.T) {
	home, ws, wantSHA := setupIndexHostFixture(t)
	dir := writeExtFiles(t, filepath.Join(home, "ext"), "idxhost", extIndexHostManifest(), extIndexHostScript)
	res, _ := loadIndexTestExtensions(t, ws, dir)
	if res.indexRegistry == nil || !res.indexRegistry.HasActive() {
		t.Fatalf("provider not registered: ids=%v warnings=%v", res.indexRegistry.IDs(), res.warnings)
	}
	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
	if err != nil {
		t.Fatalf("search: %v warnings=%v", err, res.warnings)
	}
	if out.Partial || len(out.Providers) != 1 || out.Providers[0].Status != idxsvc.StatusComplete {
		t.Fatalf("providers = %+v diagnostics = %+v", out.Providers, out.Diagnostics)
	}
	if len(out.Records) != 1 {
		t.Fatalf("records = %+v, want 1", out.Records)
	}
	rec := out.Records[0]
	if rec.Path != "a.lua" || strings.TrimSpace(rec.Name) != "return 1" || rec.Kind != "func" ||
		rec.Language != "lua" || rec.Provider != "host-index" {
		t.Fatalf("record = %+v", rec)
	}
	warnings := strings.Join(out.Providers[0].Warnings, "\n")
	if !strings.Contains(warnings, "sha="+wantSHA) {
		t.Fatalf("fingerprint sha missing: %q", warnings)
	}
	if !strings.Contains(warnings, "tx=ok") {
		t.Fatalf("db transaction did not commit: %q", warnings)
	}
	size := int64(-1)
	for _, line := range strings.Split(warnings, "\n") {
		if raw, ok := strings.CutPrefix(line, "size="); ok {
			parsed, parseErr := strconv.ParseInt(strings.TrimSpace(raw), 10, 64)
			if parseErr != nil {
				t.Fatalf("index.db.size returned non-numeric %q: %v", line, parseErr)
			}
			size = parsed
		}
	}
	if size <= 0 {
		t.Fatalf("index.db.size = %d, want > 0: %q", size, warnings)
	}
	if !strings.Contains(warnings, "env=") || !strings.Contains(warnings, "secret file denied") {
		t.Fatalf("secret read not denied safely: %q", warnings)
	}
	if strings.Contains(warnings, ".env") || strings.Contains(warnings, "topsecret") {
		t.Fatalf("secret name or content leaked: %q", warnings)
	}
	if !strings.Contains(warnings, "index.workspace.read: symlink not allowed") {
		t.Fatalf("symlink read not denied: %q", warnings)
	}
}

// TestExtIndexHostGrantDeniedFailsClosed checks a non-installed copy cannot
// reach the workspace broker even when the manifest declares permissions.index.
func TestExtIndexHostGrantDeniedFailsClosed(t *testing.T) {
	home, ws, _ := setupIndexHostFixture(t)
	other := t.TempDir()
	dir := writeExtFiles(t, filepath.Join(other, "ext"), "idxhost", extIndexHostManifest(), extIndexHostScript)
	res, _ := loadIndexTestExtensions(t, ws, dir)
	if res.indexRegistry == nil || !res.indexRegistry.HasActive() {
		t.Fatalf("provider not registered: ids=%v warnings=%v", res.indexRegistry.IDs(), res.warnings)
	}
	out, err := res.indexRegistry.Run(context.Background(), idxsvc.Request{Action: "search", Query: "Probe", Limit: 10})
	if err != nil {
		t.Fatalf("search: %v", err)
	}
	if !out.Partial || len(out.Providers) != 1 || out.Providers[0].Status != idxsvc.StatusError {
		t.Fatalf("providers = %+v", out.Providers)
	}
	if !strings.Contains(out.Providers[0].Message, "permission denied") {
		t.Fatalf("provider message = %q, want permission denied", out.Providers[0].Message)
	}
	if strings.Contains(out.Providers[0].Message, "a.lua") {
		t.Fatalf("denied grant leaked workspace paths: %q", out.Providers[0].Message)
	}
	_ = home
}

// EOF: "ext_index_host_test.go"
