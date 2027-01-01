// File: "idx_facade_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

// idxFacadeGoSource is the small Go fixture indexed by the real go provider.
const idxFacadeGoSource = `package util

// Helper returns the input unchanged.
func Helper(v string) string { return v }

// SecretDoc mentions api_key = supersecretvalue.
func SecretDoc() string { return "" }
`

// copyIdxFacadeExtension installs one real repository extension under root.
func copyIdxFacadeExtension(t *testing.T, root, name string) {
	t.Helper()
	src := filepath.Join("..", "..", "extensions", name)
	dst := filepath.Join(root, name)
	copyExtensionDir(t, src, dst)
}

// writeIdxFacadeFile writes one workspace fixture file and creates parents.
func writeIdxFacadeFile(t *testing.T, root, rel, content string) {
	t.Helper()
	path := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

// setupIdxFacadeFixture prepares a hermetic agent dir with the real go and
// docs reference providers, a small workspace and a private store dir.
func setupIdxFacadeFixture(t *testing.T) (string, string) {
	t.Helper()
	home := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", filepath.Join(home, "idxstore"))
	extRoot := filepath.Join(home, "ext")
	copyIdxFacadeExtension(t, extRoot, "index-go")
	copyIdxFacadeExtension(t, extRoot, "index-docs")
	writeIdxFacadeFile(t, ws, "go.mod", "module example.com/facadefixture\n\ngo 1.27.0\n")
	writeIdxFacadeFile(t, ws, "pkg/util/util.go", idxFacadeGoSource)
	writeIdxFacadeFile(t, ws, "README.md", "# Fixture Guide\n\n## Usage\n\nBody text.\n")
	writeIdxFacadeFile(t, ws, ".env", "SECRET=topsecret\n")
	return home, ws
}

// runIdxFacade runs the idx applet directly with captured streams.
func runIdxFacade(t *testing.T, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var out, errOut strings.Builder
	code := idxApp{}.Run(context.Background(), IO{
		Stdin:  strings.NewReader(stdin),
		Stdout: &out,
		Stderr: &errOut,
	}, args)
	return code, out.String(), errOut.String()
}

// buildIdxFacade builds the fixture index and requires success.
func buildIdxFacade(t *testing.T, ws string) {
	t.Helper()
	code, out, errOut := runIdxFacade(t, "", "build", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("idx build: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestIdxFacadeCLIAndQueries covers build/check/stats/query/export and the
// freshness transitions through the facade backed by real providers.
func TestIdxFacadeCLIAndQueries(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)

	// check before build is stale (missing) and exits 1.
	code, out, errOut := runIdxFacade(t, "", "check", "--root", ws)
	if code != 1 || errOut != "" || !strings.Contains(out, "stale=true") || !strings.Contains(out, "state=missing") {
		t.Fatalf("check before build: code=%d out=%q err=%q", code, out, errOut)
	}

	// build prints the per-provider summary.
	code, out, errOut = runIdxFacade(t, "", "build", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, "build: providers=2 files=") ||
		!strings.Contains(out, "records=") || !strings.Contains(out, "go: status=complete") ||
		!strings.Contains(out, "docs: status=complete") {
		t.Fatalf("build: code=%d out=%q err=%q", code, out, errOut)
	}

	// build --json prints a valid summary JSON object.
	code, out, errOut = runIdxFacade(t, "", "build", "--root", ws, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("build --json: code=%d out=%q err=%q", code, out, errOut)
	}
	var build idxsvc.BuildSummary
	if err := json.Unmarshal([]byte(out), &build); err != nil {
		t.Fatalf("build json: %v out=%q", err, out)
	}
	if build.Action != "build" || build.Root != ws || build.Files < 2 || build.Records < 2 ||
		len(build.Providers) != 2 || build.Contract != 1 || build.Partial {
		t.Fatalf("build summary = %+v", build)
	}

	// check after build is fresh.
	code, out, errOut = runIdxFacade(t, "", "check", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, "stale=false") {
		t.Fatalf("check fresh: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "check", "--root", ws, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("check --json fresh: code=%d out=%q err=%q", code, out, errOut)
	}
	var check idxsvc.BuildSummary
	if err := json.Unmarshal([]byte(out), &check); err != nil {
		t.Fatalf("check json: %v out=%q", err, out)
	}
	if check.Action != "check" || check.Stale {
		t.Fatalf("check summary = %+v", check)
	}

	// stats text and JSON.
	code, out, errOut = runIdxFacade(t, "", "stats", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, "stats: providers=2") || !strings.Contains(out, "state=fresh") {
		t.Fatalf("stats: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "stats", "--root", ws, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("stats --json: code=%d out=%q err=%q", code, out, errOut)
	}
	var stats idxsvc.BuildSummary
	if err := json.Unmarshal([]byte(out), &stats); err != nil {
		t.Fatalf("stats json: %v out=%q", err, out)
	}
	if stats.Action != "stats" || stats.Contract != 1 || stats.Files < 2 || stats.Records < 2 || len(stats.Providers) != 2 {
		t.Fatalf("stats summary = %+v", stats)
	}

	// Structural queries return compact path:range hits.
	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"sym", []string{"sym", "Helper"}, "pkg/util/util.go:"},
		{"search", []string{"search", "Helper"}, "pkg/util/util.go:"},
		{"file", []string{"file", "pkg/util/util.go"}, "pkg/util/util.go:"},
		{"map", []string{"map", "pkg"}, "pkg/util"},
		{"docs", []string{"docs", "Fixture"}, "README.md:1-"},
		{"refs", []string{"refs", "Helper"}, "pkg/util/util.go:"},
	} {
		args := append(append([]string{}, tc.args...), "--root", ws)
		code, out, errOut := runIdxFacade(t, "", args...)
		if code != 0 || errOut != "" || !strings.Contains(out, tc.want) {
			t.Errorf("%s: code=%d out=%q err=%q, want %q", tc.name, code, out, errOut, tc.want)
		}
	}

	// No hits exit 1 with the explicit "no matches" text.
	for _, args := range [][]string{
		{"sym", "DoesNotExist", "--root", ws},
		{"refs", "NoSuchNeedle", "--root", ws},
	} {
		code, out, errOut := runIdxFacade(t, "", args...)
		if code != 1 || out != "no matches\n" || errOut != "" {
			t.Errorf("%v: code=%d out=%q err=%q, want exit 1 no matches", args, code, out, errOut)
		}
	}

	// Query --json prints a valid query envelope.
	code, out, errOut = runIdxFacade(t, "", "search", "Helper", "--root", ws, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("search --json: code=%d out=%q err=%q", code, out, errOut)
	}
	var env struct {
		Status    string          `json:"status"`
		Records   []idxsvc.Record `json:"records"`
		Truncated bool            `json:"truncated"`
	}
	if err := json.Unmarshal([]byte(out), &env); err != nil {
		t.Fatalf("search json: %v out=%q", err, out)
	}
	if env.Status != "complete" || env.Truncated || len(env.Records) == 0 || env.Records[0].Path != "pkg/util/util.go" {
		t.Fatalf("search envelope = %+v", env)
	}
	if strings.Contains(out, "supersecretvalue") {
		t.Errorf("search json leaked secret: %q", out)
	}

	// export prints a JSON snapshot with schema-version 1 and no secrets.
	code, out, errOut = runIdxFacade(t, "", "export", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("export: code=%d out=%q err=%q", code, out, errOut)
	}
	var doc struct {
		SchemaVersion int    `json:"schema-version"`
		Root          string `json:"root"`
		Partial       bool   `json:"partial"`
		Providers     []struct {
			ID string `json:"id"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("export json: %v out=%q", err, out)
	}
	if doc.SchemaVersion != 1 || doc.Root != ws || doc.Partial || len(doc.Providers) != 2 {
		t.Fatalf("export document = %+v", doc)
	}
	for _, bad := range []string{"topsecret", ".env", "supersecretvalue"} {
		if strings.Contains(out, bad) {
			t.Errorf("export leaked %q: %q", bad, out)
		}
	}
	code, out, errOut = runIdxFacade(t, "", "export", "--root", ws, "--json")
	if code != 0 || errOut != "" || !strings.Contains(out, `"schema-version":1`) {
		t.Fatalf("export --json: code=%d out=%q err=%q", code, out, errOut)
	}

	// Editing a file makes check stale (exit 1); the next query refreshes
	// the provider index and check turns fresh again without a manual build.
	writeIdxFacadeFile(t, ws, "pkg/util/util.go", idxFacadeGoSource+"\n// Added marks a new declaration.\nfunc Added() {}\n")
	code, out, errOut = runIdxFacade(t, "", "check", "--root", ws)
	if code != 1 || errOut != "" || !strings.Contains(out, "stale=true") {
		t.Fatalf("check stale: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "sym", "Added", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, "pkg/util/util.go:") {
		t.Fatalf("sym Added after edit: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "check", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, "stale=false") {
		t.Fatalf("check after refresh: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestIdxFacadeExportLimit checks the export snapshot limit and truncation
// flags through the CLI with the real reference providers.
func TestIdxFacadeExportLimit(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	buildIdxFacade(t, ws)

	code, out, errOut := runIdxFacade(t, "", "export", "--root", ws, "--json", "--limit", "1")
	if code != 0 || errOut != "" {
		t.Fatalf("export --json --limit 1: code=%d out=%q err=%q", code, out, errOut)
	}
	var doc struct {
		SchemaVersion int    `json:"schema-version"`
		Root          string `json:"root"`
		Truncated     bool   `json:"truncated"`
		Providers     []struct {
			ID        string          `json:"id"`
			Truncated bool            `json:"truncated"`
			Items     []idxsvc.Record `json:"items"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("export json: %v out=%q", err, out)
	}
	if doc.SchemaVersion != 1 || doc.Root != ws || !doc.Truncated || len(doc.Providers) != 2 {
		t.Fatalf("export document = %+v", doc)
	}
	for _, prov := range doc.Providers {
		if len(prov.Items) != 1 || !prov.Truncated {
			t.Fatalf("export provider %s = %+v", prov.ID, prov)
		}
	}

	code, out, errOut = runIdxFacade(t, "", "export", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("export default: code=%d out=%q err=%q", code, out, errOut)
	}
	var full struct {
		SchemaVersion int  `json:"schema-version"`
		Truncated     bool `json:"truncated"`
		Providers     []struct {
			ID    string          `json:"id"`
			Items []idxsvc.Record `json:"items"`
		} `json:"providers"`
	}
	if err := json.Unmarshal([]byte(out), &full); err != nil {
		t.Fatalf("default export json: %v out=%q", err, out)
	}
	if full.SchemaVersion != 1 || full.Truncated || len(full.Providers) != 2 {
		t.Fatalf("default export document = %+v", full)
	}
	for _, prov := range full.Providers {
		if len(prov.Items) == 0 {
			t.Fatalf("default export provider %s has no items", prov.ID)
		}
	}
}

// TestIdxFacadeBuildMaps verifies that build --maps regenerates the static
// index maps through the separate idxmaps generator.
func TestIdxFacadeBuildMaps(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	code, out, errOut := runIdxFacade(t, "", "build", "--maps", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("build --maps: code=%d out=%q err=%q", code, out, errOut)
	}
	mapsDir := filepath.Join(ws, "doc", "ai", "index")
	if !strings.Contains(out, "maps: "+mapsDir) {
		t.Errorf("build --maps output missing maps path: %q", out)
	}
	for _, name := range []string{"PACKAGES.txt", "DOCS.txt", "README.txt"} {
		data, err := os.ReadFile(filepath.Join(mapsDir, name))
		if err != nil || len(data) == 0 {
			t.Errorf("generated map %s: len=%d err=%v", name, len(data), err)
		}
	}
}

// TestIdxFacadeFilters covers --language, --provider, --path and limit
// handling through the facade provider selection.
func TestIdxFacadeFilters(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	buildIdxFacade(t, ws)

	// --provider narrows stats to one provider.
	code, out, errOut := runIdxFacade(t, "", "stats", "--root", ws, "--provider", "go", "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("stats --provider go: code=%d out=%q err=%q", code, out, errOut)
	}
	var summary idxsvc.BuildSummary
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatalf("stats json: %v out=%q", err, out)
	}
	if len(summary.Providers) != 1 || summary.Providers[0].ID != "go" {
		t.Fatalf("stats --provider go providers = %+v", summary.Providers)
	}

	// --path selects providers owning the file extension.
	code, out, errOut = runIdxFacade(t, "", "stats", "--root", ws, "--path", "README.md", "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("stats --path README.md: code=%d out=%q err=%q", code, out, errOut)
	}
	summary = idxsvc.BuildSummary{}
	if err := json.Unmarshal([]byte(out), &summary); err != nil {
		t.Fatalf("stats path json: %v out=%q", err, out)
	}
	if len(summary.Providers) != 1 || summary.Providers[0].ID != "docs" {
		t.Fatalf("stats --path README.md providers = %+v", summary.Providers)
	}

	// --language filters docs by language.
	code, out, errOut = runIdxFacade(t, "", "docs", "--root", ws, "--language", "markdown")
	if code != 0 || errOut != "" || !strings.Contains(out, "README.md") {
		t.Fatalf("docs --language markdown: code=%d out=%q err=%q", code, out, errOut)
	}

	// --provider selects which provider answers the query.
	code, out, errOut = runIdxFacade(t, "", "search", "Helper", "--root", ws, "--provider", "go")
	if code != 0 || errOut != "" || !strings.Contains(out, "pkg/util/util.go:") {
		t.Fatalf("search --provider go: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "search", "Helper", "--root", ws, "--provider", "docs")
	if code != 1 || out != "no matches\n" || errOut != "" {
		t.Fatalf("search --provider docs: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "search", "Fixture", "--root", ws, "--provider", "docs")
	if code != 0 || errOut != "" || !strings.Contains(out, "README.md") {
		t.Fatalf("search Fixture --provider docs: code=%d out=%q err=%q", code, out, errOut)
	}

	// --path works as a filter on record queries too.
	code, out, errOut = runIdxFacade(t, "", "docs", "--root", ws, "--path", "README.md")
	if code != 0 || errOut != "" || !strings.Contains(out, "README.md") {
		t.Fatalf("docs --path README.md: code=%d out=%q err=%q", code, out, errOut)
	}

	// Limits default to 200 and clamp instead of failing.
	for _, limit := range []string{"0", "999"} {
		code, out, errOut := runIdxFacade(t, "", "search", "Helper", "--root", ws, "--limit", limit)
		if code != 0 || errOut != "" || !strings.Contains(out, "pkg/util/util.go:") {
			t.Errorf("search --limit %s: code=%d out=%q err=%q", limit, code, out, errOut)
		}
	}
}

// TestIdxFacadeUsageAndErrors covers usage errors (exit 2) and execution
// errors (exit 1) of the idx CLI.
func TestIdxFacadeUsageAndErrors(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)

	for _, tc := range []struct {
		name string
		args []string
		want string
	}{
		{"no subcommand", nil, idxUsage},
		{"unknown subcommand", []string{"bogus"}, "unknown subcommand"},
		{"missing sym query", []string{"sym"}, "query is required"},
		{"missing search query", []string{"search"}, "query is required"},
		{"missing file path", []string{"file"}, "path is required"},
		{"unexpected build arg", []string{"build", "extra"}, `unexpected argument "extra"`},
		{"unexpected export arg", []string{"export", "extra"}, `unexpected argument "extra"`},
		{"bad flag", []string{"search", "Helper", "--bad"}, "flag provided but not defined"},
		{"negative limit", []string{"sym", "Helper", "--limit", "-1"}, "limit must not be negative"},
	} {
		code, out, errOut := runIdxFacade(t, "", tc.args...)
		if code != 2 || out != "" || !strings.Contains(errOut, tc.want) {
			t.Errorf("%s: code=%d out=%q err=%q, want exit 2 with %q", tc.name, code, out, errOut, tc.want)
		}
	}

	// Unknown provider and unsupported language are execution errors (exit 1).
	code, out, errOut := runIdxFacade(t, "", "stats", "--root", ws, "--provider", "unknown")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "we idx stats: ") || !strings.Contains(errOut, "unknown-provider") {
		t.Errorf("stats unknown provider: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runIdxFacade(t, "", "docs", "--root", ws, "--language", "nosuch")
	if code != 1 || out != "" || !strings.HasPrefix(errOut, "we idx docs: ") || !strings.Contains(errOut, "unsupported-language") {
		t.Errorf("docs unsupported language: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestIdxFacadeNoProvider verifies the explicit no-provider diagnostic and
// that no scan, model or cache is touched without an index provider.
func TestIdxFacadeNoProvider(t *testing.T) {
	home := t.TempDir()
	storeDir := filepath.Join(home, "idxstore")
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", storeDir)
	ws := t.TempDir()
	writeIdxFacadeFile(t, ws, "go.mod", "module example.com/nop\n\ngo 1.27.0\n")
	writeIdxFacadeFile(t, ws, "main.go", "package main\n\nfunc main() {}\n")

	wantErr := "we idx: " + idxsvc.NoProviderDiagnostic + "\n"
	for _, args := range [][]string{
		{"build", "--root", ws},
		{"check", "--root", ws},
		{"stats", "--root", ws},
		{"search", "main", "--root", ws},
		{"search", "main", "--root", ws, "--json"},
		{"sym", "main", "--root", ws},
		{"refs", "main", "--root", ws},
		{"file", "main.go", "--root", ws},
		{"map", "--root", ws},
		{"docs", "--root", ws},
		{"export", "--root", ws},
	} {
		code, out, errOut := runIdxFacade(t, "", args...)
		if code != 1 || out != "" || errOut != wantErr {
			t.Errorf("%v: code=%d out=%q err=%q, want exit 1 with explicit diagnostic", args, code, out, errOut)
		}
	}
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Errorf("no-provider calls touched the index store: %v", err)
	}
}

// TestIdxFacadeOwner checks the real Go provider through CLI JSON and MCP.
func TestIdxFacadeOwner(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	writeIdxFacadeFile(t, ws, "pkg/util/owners.go", `package util

type Service struct{}
func (Service) Run() {}

type Worker struct{}
func (Worker) Run() {}
`)
	buildIdxFacade(t, ws)
	for _, action := range [][]string{{"sym", "Run"}, {"export"}} {
		args := append(action, "--root", ws, "--json")
		code, out, errOut := runIdxFacade(t, "", args...)
		if code != 0 || errOut != "" {
			t.Fatalf("idx %s: code=%d out=%q err=%q", action[0], code, out, errOut)
		}
		var result struct {
			Records   []map[string]any `json:"records"`
			Providers []struct {
				Items []map[string]any `json:"items"`
			} `json:"providers"`
		}
		if err := json.Unmarshal([]byte(out), &result); err != nil {
			t.Fatal(err)
		}
		records := result.Records
		for _, p := range result.Providers {
			records = append(records, p.Items...)
		}
		owners := map[string]int{}
		for _, rec := range records {
			if rec["name"] == "Run" && rec["kind"] == "method" && rec["path"] == "pkg/util/owners.go" {
				owner, _ := rec["owner"].(string)
				owners[owner]++
			} else if rec["name"] == "Helper" || rec["kind"] == "doc" {
				if _, ok := rec["owner"]; ok {
					t.Fatalf("idx %s: ownerless record has owner: %v", action[0], rec)
				}
			}
		}
		if len(owners) != 2 || owners["Service"] != 1 || owners["Worker"] != 1 {
			t.Fatalf("idx %s: Run owners = %v, want Service and Worker", action[0], owners)
		}
	}

	code, out, errOut := runIdxFacade(t, "", "sym", "Run", "--root", ws)
	if code != 0 || errOut != "" || out != "pkg/util/owners.go:4-4\npkg/util/owners.go:7-7\n" {
		t.Fatalf("idx sym text: code=%d out=%q err=%q", code, out, errOut)
	}
	input := `{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"symbol","arguments":{"name":"Run"}}}` + "\n"
	code, out, errOut = runIdxFacade(t, input, "mcp", "--root", ws)
	if code != 0 || errOut != "" || !strings.Contains(out, `"isError":false`) ||
		!strings.Contains(out, "Service") || !strings.Contains(out, "Worker") {
		t.Fatalf("MCP symbol: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestIdxFacadeMCP runs the stdio MCP bridge through the CLI with real
// providers.
func TestIdxFacadeMCP(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	buildIdxFacade(t, ws)

	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26","clientInfo":{"name":"cli","version":"1.2"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/list"}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"search","arguments":{"query":"Helper"}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"stats","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"bogus","arguments":{}}}`,
		"",
	}, "\n")
	code, out, errOut := runIdxFacade(t, input, "mcp", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("idx mcp: code=%d out=%q err=%q", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 6 {
		t.Fatalf("mcp responses = %d, want 6: %q", len(lines), out)
	}
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("mcp line is not JSON: %q: %v", line, err)
		}
	}
	var initResp struct {
		Result struct {
			ProtocolVersion string `json:"protocolVersion"`
			ServerInfo      struct {
				Name    string `json:"name"`
				Version string `json:"version"`
			} `json:"serverInfo"`
		} `json:"result"`
	}
	if err := json.Unmarshal([]byte(lines[0]), &initResp); err != nil {
		t.Fatal(err)
	}
	if initResp.Result.ProtocolVersion != "2025-03-26" || initResp.Result.ServerInfo.Name != "we-idx" {
		t.Errorf("initialize result = %+v", initResp.Result)
	}
	if !strings.Contains(lines[2], `"tools"`) || !strings.Contains(lines[2], `"symbol"`) {
		t.Errorf("tools/list = %q", lines[2])
	}
	if !strings.Contains(lines[3], `"isError":false`) || !strings.Contains(lines[3], "pkg/util/util.go:") {
		t.Errorf("tools/call search = %q", lines[3])
	}
	if !strings.Contains(lines[4], `"isError":false`) || !strings.Contains(lines[4], "stats: providers=2") {
		t.Errorf("tools/call stats = %q", lines[4])
	}
	if !strings.Contains(lines[5], `"isError":true`) {
		t.Errorf("tools/call unknown = %q", lines[5])
	}
}

// TestIdxFacadeMCPNoProvider verifies that `we idx mcp` still serves the
// protocol without providers and fails tool calls with the explicit message.
func TestIdxFacadeMCPNoProvider(t *testing.T) {
	home := t.TempDir()
	storeDir := filepath.Join(home, "idxstore")
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", storeDir)
	ws := t.TempDir()
	writeIdxFacadeFile(t, ws, "go.mod", "module example.com/nop\n\ngo 1.27.0\n")
	input := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2025-03-26"}}`,
		`{"jsonrpc":"2.0","id":2,"method":"ping"}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"search","arguments":{"query":"main"}}}`,
		"",
	}, "\n")
	code, out, errOut := runIdxFacade(t, input, "mcp", "--root", ws)
	if code != 0 || errOut != "" {
		t.Fatalf("idx mcp no provider: code=%d out=%q err=%q", code, out, errOut)
	}
	lines := strings.Split(strings.TrimSpace(out), "\n")
	if len(lines) != 3 {
		t.Fatalf("mcp responses = %d, want 3: %q", len(lines), out)
	}
	for _, line := range lines {
		var obj map[string]any
		if err := json.Unmarshal([]byte(line), &obj); err != nil {
			t.Fatalf("mcp line is not JSON: %q: %v", line, err)
		}
	}
	if !strings.Contains(lines[0], `"protocolVersion":"2025-03-26"`) || !strings.Contains(lines[0], `"name":"we-idx"`) {
		t.Errorf("initialize = %q", lines[0])
	}
	if !strings.Contains(lines[1], `"result":{}`) {
		t.Errorf("ping = %q", lines[1])
	}
	if !strings.Contains(lines[2], `"isError":true`) || !strings.Contains(lines[2], idxsvc.NoProviderDiagnostic) {
		t.Errorf("tools/call no provider = %q", lines[2])
	}
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Errorf("no-provider mcp touched the index store: %v", err)
	}
}

// TestIdxFacadeHelp verifies the idx help entries mention the new options.
func TestIdxFacadeHelp(t *testing.T) {
	for _, args := range [][]string{{"idx", "--help"}, {"help", "idx"}, {"idx", "-h"}} {
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 || errOut != "" {
			t.Errorf("%v: code=%d err=%q", args, code, errOut)
			continue
		}
		for _, want := range []string{"we idx", "Usage:", "build", "search", "mcp", "-language", "-provider", "-path"} {
			if !strings.Contains(out, want) {
				t.Errorf("%v: missing %q in:\n%s", args, want, out)
			}
		}
		if len(args) > 1 && args[1] != "-h" && !strings.Contains(out, "index-go") {
			t.Errorf("%v: missing description text in:\n%s", args, out)
		}
	}
}

// TestIdxFacadeDoctor verifies the doctor index section reports each
// provider state through the facade before and after a build.
func TestIdxFacadeDoctor(t *testing.T) {
	_, ws := setupIdxFacadeFixture(t)
	t.Chdir(ws)

	code, out, errOut := runMainWithIO(t, "", "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor --json: code=%d err=%q", code, errOut)
	}
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json: %v out=%q", err, out)
	}
	if !rep.Idx.Available || len(rep.Idx.Providers) != 2 {
		t.Fatalf("doctor idx before build = %+v", rep.Idx)
	}
	for _, p := range rep.Idx.Providers {
		if p.Status != idxsvc.StatusComplete || p.State != "missing" || p.Files != 0 || p.Records != 0 {
			t.Errorf("doctor provider before build = %+v, want missing", p)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "idx:") ||
		!strings.Contains(out, "docs: status=complete state=missing files=0 records=0 db-bytes=") ||
		!strings.Contains(out, "go: status=complete state=missing files=0 records=0 db-bytes=") {
		t.Errorf("doctor text before build: code=%d out=%q err=%q", code, out, errOut)
	}

	buildIdxFacade(t, ws)

	code, out, errOut = runMainWithIO(t, "", "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor --json after build: code=%d err=%q", code, errOut)
	}
	rep = doctorReport{}
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json after build: %v out=%q", err, out)
	}
	if !rep.Idx.Available || len(rep.Idx.Providers) != 2 {
		t.Fatalf("doctor idx after build = %+v", rep.Idx)
	}
	for _, p := range rep.Idx.Providers {
		if p.Status != idxsvc.StatusComplete || p.State != "fresh" || p.Files == 0 || p.Records == 0 {
			t.Errorf("doctor provider after build = %+v, want fresh with counters", p)
		}
	}
	code, out, errOut = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "state=fresh") || !strings.Contains(out, "go: status=complete state=fresh files=") {
		t.Errorf("doctor text after build: code=%d out=%q err=%q", code, out, errOut)
	}
}

// TestIdxFacadeDoctorNoProvider verifies that doctor prints the explicit
// no-provider diagnostic without an enabled index provider.
func TestIdxFacadeDoctorNoProvider(t *testing.T) {
	home := t.TempDir()
	storeDir := filepath.Join(home, "idxstore")
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Setenv("WEIDX_STORE_DIR", storeDir)
	ws := t.TempDir()
	writeIdxFacadeFile(t, ws, "go.mod", "module example.com/nop\n\ngo 1.27.0\n")
	t.Chdir(ws)

	code, out, errOut := runMainWithIO(t, "", "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor --json: code=%d err=%q", code, errOut)
	}
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("doctor json: %v out=%q", err, out)
	}
	if rep.Idx.Available || rep.Idx.Message != idxsvc.NoProviderDiagnostic || len(rep.Idx.Providers) != 0 {
		t.Fatalf("doctor no-provider idx = %+v", rep.Idx)
	}
	code, out, errOut = runMainWithIO(t, "", "doctor")
	if code != 0 || !strings.Contains(out, "idx: "+idxsvc.NoProviderDiagnostic) {
		t.Errorf("doctor text no provider: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(storeDir); !os.IsNotExist(err) {
		t.Errorf("doctor touched the index store without a provider: %v", err)
	}
}

// EOF: "idx_facade_test.go"
