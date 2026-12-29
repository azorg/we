// File: "idx_test.go"

package idx

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/pkg/mcp"
)

func TestCanceledIndexOperationsPreserveCache(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	index, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := RunContext(ctx, root, "map", "", 1); err != context.Canceled {
		t.Fatalf("cached query: %v", err)
	}
	if _, err := refs(ctx, root, index, "Server", 1); err != context.Canceled {
		t.Fatalf("reference scan: %v", err)
	}
	if _, err := rebuild(ctx, root, index); err != context.Canceled {
		t.Fatalf("incremental rebuild: %v", err)
	}
	if err := saveIndex(ctx, cache, &Index{}); err != context.Canceled {
		t.Fatalf("cache publication: %v", err)
	}
	if loaded, err := Load(root); err != nil || !loaded.Built.Equal(index.Built) {
		t.Fatalf("original cache not preserved: %v", err)
	}
}

func TestRefsLiveLiteralAndSymlink(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "a.txt", "  café.X\r\nCAFÉ.X\ncaféYX\n")
	writeFile(t, root, "b.txt", "before\nmiss\n  café.X")
	ix, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	check := func(query, want string, limit int) {
		t.Helper()
		hits, err := Refs(root, ix, query, limit)
		if err != nil || FormatHits(hits) != want {
			t.Fatalf("refs %q: got %q, err %v; want %q", query, FormatHits(hits), err, want)
		}
	}
	check("  café.X  ", "a.txt:1: café.X\nb.txt:3: café.X", 10)
	check("café.X", "a.txt:1: café.X", 1)
	check("absent", "", 10)
	check("caféYX\nCAFÉ.X", "", 10)
	check("CAFÉ.X\ncaféYX", "", 10) // Present across lines, not within a line.

	writeFile(t, root, "a.txt", "  other!\r\nCAFÉ.X\ncaféYX\n") // Same size, same Index.
	check("café.X", "b.txt:3: café.X", 10)
	b := filepath.Join(root, "b.txt")
	if err := os.Remove(b); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "a.txt"), b); err != nil {
		t.Fatal(err)
	}
	check("café.X", "", 10)
	check("other!", "a.txt:1: other!", 10) // Not the symlink to a.txt.
}

func TestRefsReadPermissionRevoked(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "a.txt", "live needle\n")
	ix, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	if hits, err := Refs(root, ix, "needle", 10); err != nil || len(hits) != 1 {
		t.Fatalf("readable file: %d hits, err %v", len(hits), err)
	}
	path := filepath.Join(root, "a.txt")
	if err := os.Chmod(path, 0); err != nil {
		t.Fatal(err)
	}
	if _, err := os.ReadFile(path); err == nil {
		t.Skip("process can still read a mode-000 file")
	} else if !os.IsPermission(err) {
		t.Fatal(err)
	}
	if hits, err := Refs(root, ix, "needle", 10); err != nil || len(hits) != 0 {
		t.Fatalf("unreadable file: %d hits, err %v", len(hits), err)
	}
}

// writeFixture creates a small Go+Markdown workspace for index tests.
func writeFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/fixture\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", `package main

// Server serves requests.
type Server struct {
	// Name is the server name.
	Name string
}

// Serve handles one request.
func (s *Server) Serve() string { return s.Name }

// main runs the program.
func main() { _ = Server{}.Serve() }

const MaxItems = 10

var defaultName = "fixture"
`)
	writeFile(t, root, "pkg/util/util.go", `package util

import "strings"

// Helper returns a normalized value.
func Helper(v string) string {
	return strings.TrimSpace(v)
}

// Thing is a value holder.
type Thing struct {
	// Value is stored data.
	Value string
}

// NewThing builds a Thing.
func NewThing(v string) *Thing { return &Thing{Value: Helper(v)} }
`)
	writeFile(t, root, "pkg/util/token.go", `package util

// Token doc mentions api_key = supersecretvalue and sk-abcdefghijklmnopqrstuvwx.
func Token() string { return "" }
`)
	writeFile(t, root, "pkg/util/util_test.go", `package util

import "testing"

func TestHelper(t *testing.T) {
	if Helper(" x ") != "x" {
		t.Fatal("trim")
	}
}
`)
	writeFile(t, root, "docs/guide.md", `# Guide Title

Intro text.

## Section A

Alpha line.

`+"```go"+`
# not a heading
func insideFence() {}
`+"```"+`

## Section B

Beta line.
`)
	writeFile(t, root, "notes.txt", "Plain title\n===========\n\npassword = supersecretvalue\napi_key: sk-abcdefghijklmnopqrstuvwx\n")
	writeFile(t, root, ".env", "API_KEY=should-not-be-indexed\n")
	writeFile(t, root, "secret.pem", "-----BEGIN PRIVATE KEY-----\nabc\n")
	if err := os.WriteFile(filepath.Join(root, "blob.txt"), []byte("abc\x00def\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink("main.go", filepath.Join(root, "link.go")); err != nil {
		t.Fatal(err)
	}
	return root
}

// writeFile writes one fixture file.
func writeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// TestBuildAndQuery verifies AST declarations, sections, cache permissions
// and package metadata.
func TestBuildAndQuery(t *testing.T) {
	root := writeFixture(t)
	cacheBase := t.TempDir()
	t.Setenv("WEIDX_CACHE", "")
	t.Setenv("XDG_CACHE_HOME", cacheBase)
	idx, err := Build(root)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	if idx.SchemaVersion != SchemaVersion {
		t.Errorf("schema_version = %d, want %d", idx.SchemaVersion, SchemaVersion)
	}
	if idx.Module != "example.com/fixture" {
		t.Errorf("module = %q", idx.Module)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.HasPrefix(cache, cacheBase) {
		t.Errorf("cache path %q is not under XDG_CACHE_HOME %q", cache, cacheBase)
	}
	info, err := os.Stat(cache)
	if err != nil {
		t.Fatalf("stat cache: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("cache mode = %o, want 600", info.Mode().Perm())
	}
	if dirInfo, err := os.Stat(filepath.Dir(cache)); err == nil {
		if dirInfo.Mode().Perm() != 0o700 {
			t.Errorf("cache dir mode = %o, want 700", dirInfo.Mode().Perm())
		}
	}
	// Symlink, secret files and binaries must not produce declarations/docs.
	for _, f := range idx.Files {
		if f.Path == "link.go" || f.Path == ".env" || f.Path == "secret.pem" {
			t.Errorf("unexpected indexed file %q", f.Path)
		}
		if f.Path == "blob.txt" && f.Kind != "binary" {
			t.Errorf("blob.txt kind = %q, want binary", f.Kind)
		}
	}
	hits := Sym(idx, "Serve", 10)
	if len(hits) != 1 || hits[0].Kind != "method" || hits[0].Recv != "Server" ||
		!strings.HasPrefix(hits[0].Path, "main.go:") && hits[0].Path != "main.go" {
		t.Errorf("Sym Serve = %+v", hits)
	}
	search := Search(idx, "Helper", 10)
	if len(search) == 0 {
		t.Fatalf("Search Helper: no hits")
	}
	out := FormatHits(search)
	if !strings.Contains(out, "pkg/util/util.go:") || !strings.Contains(out, "func Helper") {
		t.Errorf("search output = %q", out)
	}
	// Section headings exclude fenced code and close ranges correctly.
	var secA, secB *Section
	for i := range idx.Sections {
		s := &idx.Sections[i]
		switch s.Title {
		case "Section A":
			secA = s
		case "Section B":
			secB = s
		case "not a heading":
			t.Errorf("fenced code heading was indexed: %+v", s)
		}
	}
	if secA == nil || secB == nil {
		t.Fatalf("sections missing: %+v", idx.Sections)
	}
	if secA.Start >= secA.End || secB.Start <= secA.Start {
		t.Errorf("section ranges invalid: A=%+v B=%+v", secA, secB)
	}
	// Package map counts tests separately and sums lines.
	found := false
	for _, p := range idx.Pkgs {
		if p.Path == "example.com/fixture/pkg/util" {
			found = true
			if p.Files != 2 || p.Tests != 1 || p.Lines == 0 {
				t.Errorf("util package = %+v", p)
			}
		}
	}
	if !found {
		t.Errorf("package map missing util: %+v", idx.Pkgs)
	}
	// Static maps are regenerated on demand.
	if err := WriteMaps(root, idx); err != nil {
		t.Fatalf("WriteMaps: %v", err)
	}
	for _, name := range []string{"PACKAGES.txt", "DOCS.txt", "README.txt"} {
		data, rerr := os.ReadFile(filepath.Join(root, "doc", "ai", "index", name))
		if rerr != nil || len(data) == 0 {
			t.Errorf("map %s: %v", name, rerr)
		}
	}
	readme, _ := os.ReadFile(filepath.Join(root, "doc", "ai", "index", "README.txt"))
	if !strings.Contains(string(readme), "we idx search") {
		t.Errorf("README.txt missing we idx instructions: %q", string(readme))
	}
}

// TestFreshnessAndAutoRebuild checks automatic refresh on edits and new files.
func TestFreshnessAndAutoRebuild(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	fresh, msg, err := Check(root)
	if err != nil || !fresh {
		t.Fatalf("Check after build: fresh=%v msg=%q err=%v", fresh, msg, err)
	}
	writeFile(t, root, "pkg/util/util.go", `package util

// NewFunc is added later.
func NewFunc() string { return "new" }
`)
	writeFile(t, root, "pkg/util/extra.go", `package util

// Extra is a new file function.
func Extra() int { return 1 }
`)
	// Bump mtime explicitly for filesystems with coarse timestamp resolution.
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(filepath.Join(root, "pkg/util/util.go"), future, future)
	_ = os.Chtimes(filepath.Join(root, "pkg/util/extra.go"), future, future)
	fresh, msg, err = Check(root)
	if err != nil || fresh {
		t.Fatalf("Check after edit: fresh=%v msg=%q err=%v, want stale", fresh, msg, err)
	}
	if !strings.Contains(msg, "stale") {
		t.Errorf("stale message = %q", msg)
	}
	resp, err := Run(root, "sym", "NewFunc", 10)
	if err != nil {
		t.Fatalf("Run after edit: %v", err)
	}
	if resp.Count != 1 || !strings.Contains(resp.Text(), "pkg/util/util.go:") {
		t.Errorf("auto-refreshed Sym NewFunc = %+v text=%q", resp, resp.Text())
	}
	resp, err = Run(root, "sym", "Extra", 10)
	if err != nil || resp.Count != 1 {
		t.Errorf("auto-refreshed Sym Extra = %+v err=%v", resp, err)
	}
	fresh, msg, _ = Check(root)
	if !fresh {
		t.Errorf("Check after auto refresh: fresh=%v msg=%q", fresh, msg)
	}
	// A deletion is also detected and refreshed.
	if err := os.Remove(filepath.Join(root, "pkg/util/extra.go")); err != nil {
		t.Fatal(err)
	}
	resp, err = Run(root, "sym", "Extra", 10)
	if err != nil || resp.Count != 0 {
		t.Errorf("removed symbol still found: %+v err=%v", resp, err)
	}
}

// TestFreshnessGitHead checks git HEAD changes mark the cache stale.
func TestFreshnessGitHead(t *testing.T) {
	if _, err := exec.LookPath("git"); err != nil {
		t.Skip("git unavailable")
	}
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	runGit(t, root, "init", "-q")
	runGit(t, root, "config", "user.email", "test@example.invalid")
	runGit(t, root, "config", "user.name", "test")
	runGit(t, root, "add", ".")
	runGit(t, root, "commit", "-q", "-m", "init")
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	first := gitCommit(root)
	if first == "" {
		t.Fatal("git commit is empty")
	}
	writeFile(t, root, "data.bin", "not indexed\n")
	runGit(t, root, "add", "data.bin")
	runGit(t, root, "commit", "-q", "-m", "second")
	fresh, msg, err := Check(root)
	if err != nil {
		t.Fatal(err)
	}
	if fresh {
		t.Fatalf("Check after new commit unexpectedly fresh: %s", msg)
	}
	idx, err := LoadFresh(root)
	if err != nil {
		t.Fatal(err)
	}
	if idx.Commit == first || idx.Commit != gitCommit(root) {
		t.Errorf("commit not refreshed: got %q want %q", idx.Commit, gitCommit(root))
	}
}

// runGit executes one git command in root.
func runGit(t *testing.T, root string, args ...string) {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

// TestCacheSymlinkSafety verifies O_NOFOLLOW and atomic replacement.
func TestCacheSymlinkSafety(t *testing.T) {
	root := writeFixture(t)
	cacheDir := t.TempDir()
	t.Setenv("WEIDX_CACHE", cacheDir)
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	victim := filepath.Join(cacheDir, "victim.json")
	if err := os.WriteFile(victim, []byte(`{"schema_version":1,"root":"/victim"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Remove(cache); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(victim, cache); err != nil {
		t.Fatal(err)
	}
	if _, err := loadIndex(cache); err == nil {
		t.Fatal("loadIndex followed a symlink")
	}
	idx, err := LoadFresh(root)
	if err != nil {
		t.Fatalf("LoadFresh via symlink: %v", err)
	}
	if want, cerr := canonicalRoot(root); cerr != nil || idx.Root != want {
		t.Errorf("index root = %q, want %q err=%v", idx.Root, want, cerr)
	}
	info, err := os.Lstat(cache)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode()&os.ModeSymlink != 0 {
		t.Error("cache path is still a symlink after refresh")
	}
	if info.Mode().Perm() != 0o600 {
		t.Errorf("cache mode = %o, want 600", info.Mode().Perm())
	}
	// The original victim file must stay untouched.
	vdata, err := os.ReadFile(victim)
	if err != nil || string(vdata) != `{"schema_version":1,"root":"/victim"}` {
		t.Errorf("victim file changed: %q err=%v", string(vdata), err)
	}
}

// TestSecretRedaction verifies redacted output and skipped secret files.
func TestSecretRedaction(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	resp, err := Run(root, "search", "Token", 10)
	if err != nil {
		t.Fatal(err)
	}
	text := resp.Text()
	if strings.Contains(text, "supersecretvalue") || strings.Contains(text, "sk-abcdefghijklmnopqrstuvwx") {
		t.Errorf("secret leaked in search output: %q", text)
	}
	if !strings.Contains(text, "[redacted]") {
		t.Errorf("search output not redacted: %q", text)
	}
	resp, err = Run(root, "refs", "password", 10)
	if err != nil {
		t.Fatal(err)
	}
	text = resp.Text()
	if strings.Contains(text, "supersecretvalue") || !strings.Contains(text, "[redacted]") {
		t.Errorf("refs output redaction = %q", text)
	}
	// A PEM marker in a normal .txt file is redacted in output too.
	writeFile(t, root, "notes2.txt", "-----BEGIN RSA PRIVATE KEY-----\n")
	resp, err = Run(root, "refs", "BEGIN RSA PRIVATE KEY", 10)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(resp.Text(), "BEGIN RSA PRIVATE KEY") || !strings.Contains(resp.Text(), "[redacted private key]") {
		t.Errorf("PEM redaction output = %q", resp.Text())
	}
	// Secret files are not indexed at all.
	all, _ := Run(root, "docs", "secret", 10)
	if strings.Contains(all.Text(), "secret.pem") {
		t.Errorf("secret.pem was indexed: %q", all.Text())
	}
}

// TestQueryActionsAndLimits covers every query action and error cases.
func TestQueryActionsAndLimits(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	if _, err := Run(root, "bogus", "x", 10); err == nil {
		t.Error("unknown action accepted")
	}
	if _, err := Run(root, "search", " ", 10); err == nil {
		t.Error("empty search accepted")
	}
	if _, err := Run(root, "sym", "", 10); err == nil {
		t.Error("empty sym accepted")
	}
	resp, err := Run(root, "search", "Helper", 1)
	if err != nil {
		t.Fatal(err)
	}
	if len(resp.Hits) != 1 {
		t.Errorf("limit not applied: %d hits", len(resp.Hits))
	}
	resp, err = Run(root, "file", "pkg/util/util.go", 50)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Count == 0 || !strings.Contains(resp.Text(), "func Helper") {
		t.Errorf("file query = %q", resp.Text())
	}
	resp, err = Run(root, "map", "util", 50)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Count != 1 || !strings.Contains(resp.Text(), "example.com/fixture/pkg/util") &&
		!strings.Contains(resp.Text(), "pkg/util") {
		t.Errorf("map query = %q", resp.Text())
	}
	resp, err = Run(root, "docs", "guide", 50)
	if err != nil {
		t.Fatal(err)
	}
	if resp.Count != 1 || !strings.Contains(resp.Text(), "Guide Title") {
		t.Errorf("docs query = %q", resp.Text())
	}
	resp, err = Run(root, "stats", "", 10)
	if err != nil || resp.Stats == nil || resp.Stats.State != "fresh" {
		t.Errorf("stats = %+v err=%v", resp.Stats, err)
	}
	if !strings.Contains(resp.Text(), "schema:") {
		t.Errorf("stats text = %q", resp.Text())
	}
	// Missing query returns no matches with exit semantics in callers.
	resp, err = Run(root, "sym", "DoesNotExist", 10)
	if err != nil || resp.Count != 0 || resp.Text() != "no matches" {
		t.Errorf("missing sym = %+v err=%v", resp, err)
	}
	if got := TruncateOutput("abcdefghij", 4); got != "abcd\n...[truncated]" {
		t.Errorf("TruncateOutput = %q", got)
	}
}

// TestInspectStates covers cache state reporting without rebuilding.
func TestInspectStates(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	st := Inspect(root)
	if st.State != "missing" {
		t.Errorf("initial state = %q, want missing", st.State)
	}
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	st = Inspect(root)
	if st.State != "fresh" || st.Files == 0 || st.Decls == 0 || st.CacheBytes == 0 {
		t.Errorf("fresh status = %+v", st)
	}
	if st.SchemaVersion != SchemaVersion {
		t.Errorf("schema = %d", st.SchemaVersion)
	}
}

// TestServeMCPProtocol exercises JSON-RPC methods and error handling.
func TestServeMCPProtocol(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"test","version":"9.9"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Serve"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"stats","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"unknown/method"}`,
		`not json`,
		"",
	}, "\n")
	var out strings.Builder
	if err := ServeMCP(context.Background(), root, "test-version", strings.NewReader(input), &out); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) != 9 {
		t.Fatalf("responses = %d, want 9 (notification omitted): %q", len(lines), out.String())
	}
	var initResp struct {
		Result struct {
			ProtocolVersion string         `json:"protocolVersion"`
			ServerInfo      map[string]any `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != "2025-03-26" {
		t.Errorf("protocol echo = %q", initResp.Result.ProtocolVersion)
	}
	if initResp.Result.ServerInfo["name"] != "we-idx" || initResp.Result.ServerInfo["version"] != "test-version" {
		t.Errorf("serverInfo = %+v", initResp.Result.ServerInfo)
	}
	if !strings.Contains(lines[1], `"result":{}`) {
		t.Errorf("ping response = %q", lines[1])
	}
	var listResp struct {
		Result struct {
			Tools []struct {
				Name string `json:"name"`
			} `json:"tools"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[2]), &listResp); err != nil {
		t.Fatal(err)
	}
	names := map[string]bool{}
	for _, tool := range listResp.Result.Tools {
		names[tool.Name] = true
	}
	for _, want := range []string{"search", "symbol", "refs", "file", "map", "docs", "stats"} {
		if !names[want] {
			t.Errorf("tools/list missing %q: %+v", want, names)
		}
	}
	if len(listResp.Result.Tools) != 7 {
		t.Errorf("tools count = %d, want 7", len(listResp.Result.Tools))
	}
	var callResp struct {
		Result struct {
			Content []struct {
				Type string `json:"type"`
				Text string `json:"text"`
			} `json:"content"`
			IsError bool `json:"isError"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[3]), &callResp); err != nil {
		t.Fatal(err)
	}
	if callResp.Result.IsError || !strings.Contains(callResp.Result.Content[0].Text, "pkg/util/util.go:") {
		t.Errorf("search tool call = %+v", callResp.Result)
	}
	if err := json.Unmarshal([]byte(lines[4]), &callResp); err != nil {
		t.Fatal(err)
	}
	if callResp.Result.IsError || !strings.Contains(callResp.Result.Content[0].Text, "Serve") {
		t.Errorf("symbol tool call = %+v", callResp.Result)
	}
	if err := json.Unmarshal([]byte(lines[5]), &callResp); err != nil {
		t.Fatal(err)
	}
	if !callResp.Result.IsError {
		t.Errorf("unknown tool must set isError: %+v", callResp.Result)
	}
	if err := json.Unmarshal([]byte(lines[6]), &callResp); err != nil {
		t.Fatal(err)
	}
	if callResp.Result.IsError || !strings.Contains(callResp.Result.Content[0].Text, "schema:") {
		t.Errorf("stats tool call = %+v", callResp.Result)
	}
	if !strings.Contains(lines[7], `-32601`) {
		t.Errorf("unknown method response = %q", lines[7])
	}
	if !strings.Contains(lines[8], `-32700`) {
		t.Errorf("parse error response = %q", lines[8])
	}
}

// TestMCPWithClient verifies the stdio bridge through the pkg/mcp client.
func TestMCPWithClient(t *testing.T) {
	root := writeFixture(t)
	cacheDir := t.TempDir()
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	// Ensure the helper child process uses the same cache directory.
	t.Setenv("WEIDX_CACHE", cacheDir)
	client, err := mcp.StartStdio(mcp.Server{
		Command: os.Args[0],
		Args:    []string{"-test.run=TestIdxMCPHelperProcess", "--"},
		Env: map[string]string{
			"WE_IDX_MCP_HELPER": "1",
			"WE_IDX_MCP_ROOT":   root,
			"WEIDX_CACHE":       cacheDir,
		},
	})
	if err != nil {
		t.Fatalf("StartStdio: %v", err)
	}
	defer func() { _ = client.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	info, err := client.Initialize(ctx)
	if err != nil {
		t.Fatalf("Initialize: %v", err)
	}
	if info.ProtocolVersion == "" || info.ServerName != "we-idx" || info.ServerVersion != "test-version" {
		t.Errorf("Initialize info = %+v", info)
	}
	tools, err := client.ListTools(ctx)
	if err != nil || len(tools) != 7 {
		t.Fatalf("ListTools = %d err=%v", len(tools), err)
	}
	res, err := client.CallTool(ctx, "search", map[string]any{"query": "Helper"})
	if err != nil || res.IsError || !strings.Contains(res.Text(), "pkg/util/util.go:") {
		t.Errorf("CallTool search = %+v err=%v", res, err)
	}
	res, err = client.CallTool(ctx, "stats", map[string]any{})
	if err != nil || res.IsError || !strings.Contains(res.Text(), "state:") {
		t.Errorf("CallTool stats = %+v err=%v", res, err)
	}
}

// TestIdxMCPHelperProcess is the child process entry point for the MCP client test.
func TestIdxMCPHelperProcess(t *testing.T) {
	if os.Getenv("WE_IDX_MCP_HELPER") != "1" {
		return
	}
	root := os.Getenv("WE_IDX_MCP_ROOT")
	if err := ServeMCP(context.Background(), root, "test-version", os.Stdin, os.Stdout); err != nil {
		os.Exit(1)
	}
	os.Exit(0)
}

// TestCheckMapsDetectsDrift verifies that CheckMaps reports missing and
// out-of-date static maps and ignores the volatile commit/build header.
func TestCheckMapsDetectsDrift(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	ind, err := Build(root)
	if err != nil {
		t.Fatalf("Build: %v", err)
	}
	drift, err := CheckMaps(root, ind)
	if err != nil {
		t.Fatalf("CheckMaps: %v", err)
	}
	if len(drift) != 3 {
		t.Fatalf("fresh workspace: drift = %v, want 3 missing maps", drift)
	}
	for _, d := range drift {
		if !strings.HasSuffix(d, ": missing") {
			t.Errorf("expected missing map, got %q", d)
		}
	}
	if err := WriteMaps(root, ind); err != nil {
		t.Fatalf("WriteMaps: %v", err)
	}
	drift, err = CheckMaps(root, ind)
	if err != nil || len(drift) != 0 {
		t.Fatalf("after WriteMaps: drift = %v err=%v, want none", drift, err)
	}
	// A different commit/build header must not count as map drift.
	docsPath := filepath.Join(root, "doc", "ai", "index", "DOCS.txt")
	data, rerr := os.ReadFile(docsPath)
	if rerr != nil {
		t.Fatalf("read DOCS.txt: %v", rerr)
	}
	stamped := strings.Replace(string(data), "# commit: ", "# commit: other, built: 1999.01.01 00:00 #", 1)
	if serr := os.WriteFile(docsPath, []byte(stamped), 0o644); serr != nil {
		t.Fatalf("write DOCS.txt: %v", serr)
	}
	if drift, err = CheckMaps(root, ind); err != nil || len(drift) != 0 {
		t.Fatalf("header-only change: drift = %v err=%v, want none", drift, err)
	}
	// A new document drifts the document map only.
	writeFile(t, root, "docs/added.md", "# Added Title\n\nBody.\n")
	ind, err = Build(root)
	if err != nil {
		t.Fatalf("Build after add: %v", err)
	}
	drift, err = CheckMaps(root, ind)
	if err != nil {
		t.Fatalf("CheckMaps after add: %v", err)
	}
	if len(drift) != 1 || drift[0] != filepath.Join("doc", "ai", "index", "DOCS.txt")+": out of date" {
		t.Fatalf("after adding a doc: drift = %v, want only DOCS.txt out of date", drift)
	}
	if err := WriteMaps(root, ind); err != nil {
		t.Fatalf("WriteMaps after add: %v", err)
	}
	if drift, err = CheckMaps(root, ind); err != nil || len(drift) != 0 {
		t.Fatalf("after refresh: drift = %v err=%v, want none", drift, err)
	}
	// RenderMaps is deterministic for the same index.
	rendered := RenderMaps(ind)
	if rendered != RenderMaps(ind) {
		t.Error("RenderMaps is not deterministic")
	}
}

// TestFrontMatterTitle verifies that a leading YAML front matter block is
// skipped when the document title is picked.
func TestFrontMatterTitle(t *testing.T) {
	data := []byte("---\nname: safe-go\ndescription: 'safe'\n---\n\n# Safe Go development\n\nBody.\n")
	doc, _ := parseDocFile("skills/safe-go/SKILL.md", data, countLines(data))
	if doc.Title != "Safe Go development" {
		t.Errorf("front matter title = %q, want %q", doc.Title, "Safe Go development")
	}
	plain := []byte("# Guide Title\n\nBody.\n")
	if doc, _ := parseDocFile("docs/guide.md", plain, countLines(plain)); doc.Title != "Guide Title" {
		t.Errorf("plain title = %q, want %q", doc.Title, "Guide Title")
	}
}

// TestLoadIndexRefreshesDecodedCache verifies that a cached decoded index is
// reused only while the cache file identity matches the one that was read.
func TestLoadIndexRefreshesDecodedCache(t *testing.T) {
	root := writeFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	legacy, err := LegacyCachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	first, err := rebuild(context.Background(), canonicalRootMust(t, root), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveIndex(context.Background(), legacy, first); err != nil {
		t.Fatal(err)
	}
	loaded, err := loadIndex(legacy)
	if err != nil || len(loaded.Files) != len(first.Files) {
		t.Fatalf("initial load: %v", err)
	}
	writeFile(t, root, "extra.txt", "Needle inside\n")
	second, err := rebuild(context.Background(), canonicalRootMust(t, root), nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := saveIndex(context.Background(), legacy, second); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadIndex(legacy)
	if err != nil || len(loaded.Files) != len(second.Files) || len(loaded.Files) == len(first.Files) {
		t.Fatalf("stale decoded cache after rebuild: %v", err)
	}
	raw, err := os.ReadFile(legacy)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(legacy)
	if err != nil {
		t.Fatal(err)
	}
	updated := strings.Replace(string(raw), `"module":"example.com/fixture"`, `"module":"example.com/fixturX"`, 1)
	if updated == string(raw) || len(updated) != len(raw) {
		t.Fatalf("cache fixture must change bytes without changing size")
	}
	if err := os.WriteFile(legacy, []byte(updated), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Chtimes(legacy, info.ModTime(), info.ModTime()); err != nil {
		t.Fatal(err)
	}
	loaded, err = loadIndex(legacy)
	if err != nil || loaded.Module != "example.com/fixturX" {
		t.Fatalf("in-place cache rewrite not re-read: module=%q err=%v", loadedModule(loaded), err)
	}
	if err := os.Remove(legacy); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(root, "extra.txt"), legacy); err != nil {
		t.Fatal(err)
	}
	if _, err := loadIndex(legacy); err == nil {
		t.Fatal("loadIndex served a memoized index through a symlink")
	}
}

// canonicalRootMust resolves a temporary root for legacy cache tests.
func canonicalRootMust(t *testing.T, root string) string {
	t.Helper()
	abs, err := canonicalRoot(root)
	if err != nil {
		t.Fatal(err)
	}
	return abs
}

// loadedModule returns the module of a loaded index for failure messages.
func loadedModule(idx *Index) string {
	if idx == nil {
		return ""
	}
	return idx.Module
}

// TestReadRegularFileLimits verifies size limits, empty files and symlink
// refusal of readRegularFile.
func TestReadRegularFileLimits(t *testing.T) {
	root := t.TempDir()
	writeFile(t, root, "ok.txt", "0123456789")
	path := filepath.Join(root, "ok.txt")
	data, err := readRegularFile(path, 10)
	if err != nil || string(data) != "0123456789" {
		t.Fatalf("exact limit read: %q err=%v", string(data), err)
	}
	if _, err := readRegularFile(path, 9); err == nil {
		t.Fatal("oversized file accepted")
	}
	writeFile(t, root, "empty.txt", "")
	data, err = readRegularFile(filepath.Join(root, "empty.txt"), 10)
	if err != nil || len(data) != 0 {
		t.Fatalf("empty file read: %q err=%v", string(data), err)
	}
	big := filepath.Join(root, "big.txt")
	if werr := os.WriteFile(big, []byte(strings.Repeat("x", 600)), 0o644); werr != nil {
		t.Fatal(werr)
	}
	if _, err := readRegularFile(big, 512); err == nil {
		t.Fatal("600-byte file accepted with a 512-byte limit")
	}
	link := filepath.Join(root, "link.txt")
	if serr := os.Symlink(path, link); serr != nil {
		t.Fatal(serr)
	}
	if _, err := readRegularFile(link, 10); err == nil {
		t.Fatal("symlink accepted")
	}
	if _, err := readRegularFile(filepath.Join(root, "missing.txt"), 10); err == nil {
		t.Fatal("missing file accepted")
	}
	if _, err := readRegularFile(root, 10); err == nil {
		t.Fatal("directory accepted")
	}
}

// TestRefsOrderLimitAcrossChunks verifies that the parallel reference scan
// keeps index order, exact limits and unreadable-file skipping.
func TestRefsOrderLimitAcrossChunks(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	const total = refsChunkFiles*2 + 7
	var want []string
	for i := 0; i < total; i++ {
		content := fmt.Sprintf("line %d\n", i)
		if i%3 == 0 {
			content += "needle here\n"
		}
		if i%6 == 0 {
			content += "needle again\n"
		}
		name := fmt.Sprintf("f%03d.txt", i)
		writeFile(t, root, name, content)
	}
	ix, err := Build(root)
	if err != nil {
		t.Fatal(err)
	}
	for _, f := range ix.Files {
		data, rerr := os.ReadFile(filepath.Join(root, f.Path))
		if rerr != nil {
			t.Fatal(rerr)
		}
		for i, line := range strings.Split(string(data), "\n") {
			if strings.Contains(line, "needle") {
				want = append(want, fmt.Sprintf("%s:%d: %s", f.Path, i+1, line))
			}
		}
	}
	hits, err := Refs(root, ix, "needle", 1000)
	if err != nil {
		t.Fatal(err)
	}
	if got := FormatHits(hits); got != strings.Join(want, "\n") {
		t.Fatalf("parallel refs mismatch:\ngot  %q\nwant %q", got, strings.Join(want, "\n"))
	}
	for _, limit := range []int{1, 5, refsChunkFiles, refsChunkFiles + 1} {
		limited, lerr := Refs(root, ix, "needle", limit)
		if lerr != nil {
			t.Fatal(lerr)
		}
		if len(limited) != limit || FormatHits(limited) != strings.Join(want[:limit], "\n") {
			t.Fatalf("limit %d: got %d hits %q", limit, len(limited), FormatHits(limited))
		}
	}
}

// EOF: "idx_test.go"
