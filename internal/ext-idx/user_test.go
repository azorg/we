// File: "user_test.go"

package idxlua

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func readKotlinExample(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("..", "..", "ext-idx", "idx-kotlin.lua"))
	if err != nil {
		t.Fatal(err)
	}
	return string(data)
}

func decodeRows(t *testing.T, raw []byte) (string, [][5]any) {
	t.Helper()
	var reply struct {
		Version int      `json:"version"`
		Status  string   `json:"status"`
		Rows    [][5]any `json:"rows"`
	}
	if err := json.Unmarshal(raw, &reply); err != nil || reply.Version != 1 || reply.Rows == nil {
		t.Fatalf("invalid reply %q: %v", raw, err)
	}
	return reply.Status, reply.Rows
}

func TestUserKotlinAnalyzer(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "idx-kotlin.lua"), []byte(readKotlinExample(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewWithUserDir(dir)
	if got := reg.ClassifyExtension("kt"); got != "kotlin" {
		t.Fatalf("kt classification = %q, want kotlin", got)
	}
	if got := reg.ClassifyExtension("kts"); got != "kotlin" {
		t.Fatalf("kts classification = %q, want kotlin", got)
	}
	source := `package demo

// class FakeComment
/* class FakeBlock /* nested */ */
class Probe(val x: Int) {
    fun run(): Int { return 1 }
    val name = "class FakeString"
}
val raw = """class FakeRaw {}"""
fun top() = 1
typealias Alias = Probe
`
	raw, err := reg.Analyze(t.Context(), "kotlin", source)
	if err != nil {
		t.Fatalf("Analyze: %v", err)
	}
	status, rows := decodeRows(t, raw)
	if status != "complete" || len(rows) != 6 {
		t.Fatalf("status=%s rows=%v", status, rows)
	}
	want := [][5]any{
		{"class", "Probe", "", float64(5), float64(8)},
		{"func", "run", "Probe", float64(6), float64(6)},
		{"property", "name", "Probe", float64(7), float64(7)},
		{"property", "raw", "", float64(9), float64(9)},
		{"func", "top", "", float64(10), float64(10)},
		{"typealias", "Alias", "", float64(11), float64(11)},
	}
	for i := range want {
		if len(rows[i]) != 5 || rows[i][0] != want[i][0] || rows[i][1] != want[i][1] ||
			rows[i][2] != want[i][2] || rows[i][3] != want[i][3] || rows[i][4] != want[i][4] {
			t.Errorf("row %d = %v, want %v", i, rows[i], want[i])
		}
	}
	raw, err = reg.Analyze(t.Context(), "kotlin", "class Open {\n    fun kept() {}\n")
	if err != nil {
		t.Fatalf("partial Analyze: %v", err)
	}
	status, rows = decodeRows(t, raw)
	if status != "partial" || len(rows) != 1 || rows[0][1] != "kept" {
		t.Fatalf("partial status=%s rows=%v", status, rows)
	}
	raw, err = reg.Analyze(t.Context(), "kotlin", "fun Probe(value")
	if err != nil {
		t.Fatalf("partial function Analyze: %v", err)
	}
	status, rows = decodeRows(t, raw)
	if status != "partial" || len(rows) != 0 {
		t.Fatalf("partial function status=%s rows=%v", status, rows)
	}
}

func TestUserOverrideFallbackAndVersion(t *testing.T) {
	dir := t.TempDir()
	userSource := `return {
  contract = 1,
  id = "python",
  version = 1,
  languages = { python = { extensions = { "py" }, kinds = { "func" } } },
  analyze = function(language, src, max_rows)
    return "complete", { { "func", "UserProbe", "", 1, 1 } }
  end,
}
`
	path := filepath.Join(dir, "idx-python.lua")
	if err := os.WriteFile(path, []byte(userSource), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewWithUserDir(dir)
	if got := reg.ClassifyExtension("py"); got != "python" {
		t.Fatalf("py classification = %q", got)
	}
	version1 := reg.AnalyzerVersion()
	if version1 == embeddedAnalyzerVersion {
		t.Fatal("user analyzer did not change the analyzer version")
	}
	raw, err := reg.Analyze(t.Context(), "python", "def Probe(): pass\n")
	if err != nil {
		t.Fatal(err)
	}
	if _, rows := decodeRows(t, raw); len(rows) != 1 || rows[0][1] != "UserProbe" {
		t.Fatalf("override rows = %v", rows)
	}

	failingSource := strings.Replace(userSource, `return "complete", { { "func", "UserProbe", "", 1, 1 } }`,
		`error("boom")`, 1)
	if err := os.WriteFile(path, []byte(failingSource), 0o600); err != nil {
		t.Fatal(err)
	}
	if version2 := reg.AnalyzerVersion(); version2 == version1 {
		t.Fatal("user analyzer content change did not change the version")
	}
	raw, err = reg.Analyze(t.Context(), "python", "def Probe(): pass\n")
	if err != nil {
		t.Fatalf("fallback Analyze: %v", err)
	}
	if status, rows := decodeRows(t, raw); status != "complete" || len(rows) != 1 || rows[0][1] != "Probe" {
		t.Fatalf("fallback status=%s rows=%v", status, rows)
	}

	if err := os.WriteFile(path, []byte("return {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	raw, err = reg.Analyze(t.Context(), "python", "def Probe(): pass\n")
	if err != nil {
		t.Fatalf("invalid descriptor fallback: %v", err)
	}
	if _, rows := decodeRows(t, raw); len(rows) != 1 || rows[0][1] != "Probe" {
		t.Fatalf("invalid descriptor rows = %v", rows)
	}
	if diagnostics := reg.Diagnostics(); len(diagnostics) == 0 {
		t.Fatal("invalid user analyzer did not produce a diagnostic")
	}
}

func TestUserDirectorySeparateFromExtensions(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_IDX_ANALYZERS_DIR", "")
	androidDir := filepath.Join(agent, "ext-idx")
	extensionsDir := filepath.Join(agent, "ext")
	if err := os.MkdirAll(androidDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(extensionsDir, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(androidDir, "idx-kotlin.lua"), []byte(readKotlinExample(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	ordinary := strings.Replace(readKotlinExample(t), `id = "kotlin"`, `id = "haskell"`, 1)
	ordinary = strings.Replace(ordinary, `extensions = { "kt", "kts" }`, `extensions = { "hs" }`, 1)
	if err := os.WriteFile(filepath.Join(extensionsDir, "idx-haskell.lua"), []byte(ordinary), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewBuiltin()
	if got := reg.ClassifyExtension("kt"); got != "kotlin" {
		t.Fatalf("ext-idx kt classification = %q", got)
	}
	if got := reg.ClassifyExtension("hs"); got != "" {
		t.Fatalf("ordinary ~/.we/ext must not be loaded for index analyzers: got %q", got)
	}
}

func TestEmbeddedFileWorksAsUserOverride(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "idx-bash.lua"), []byte(bashSource), 0o600); err != nil {
		t.Fatal(err)
	}
	user := NewWithUserDir(dir)
	embedded := NewEmbedded()
	source := "Probe() { :; }\n"
	userRaw, err := user.Analyze(t.Context(), "bash", source)
	if err != nil {
		t.Fatal(err)
	}
	embeddedRaw, err := embedded.Analyze(t.Context(), "bash", source)
	if err != nil {
		t.Fatal(err)
	}
	if string(userRaw) != string(embeddedRaw) {
		t.Fatalf("same file differs between user and embedded: %s vs %s", userRaw, embeddedRaw)
	}
}

func TestRegistryCatalogAndDiagnostics(t *testing.T) {
	embedded := NewEmbedded()
	if got := embedded.AnalysisKinds("python"); !strings.Contains(got, " func ") || !strings.Contains(got, " class ") {
		t.Fatalf("python kinds = %q", got)
	}
	if got := embedded.Formats(); got != embeddedFormatList {
		t.Fatalf("embedded formats = %q", got)
	}
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "idx-kotlin.lua"), []byte(readKotlinExample(t)), 0o600); err != nil {
		t.Fatal(err)
	}
	one := `return { contract = 1, id = "one", version = 1,
  languages = { one = { extensions = { "x" }, kinds = { "func" } } },
  analyze = function() return "complete", {} end }`
	two := `return { contract = 1, id = "two", version = 1,
  languages = { two = { extensions = { "x" }, kinds = { "func" } } },
  analyze = function() return "complete", {} end }`
	if err := os.WriteFile(filepath.Join(dir, "idx-one.lua"), []byte(one), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "idx-two.lua"), []byte(two), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "idx-bad.lua"), []byte("return {}"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(filepath.Join(dir, "idx-kotlin.lua"), filepath.Join(dir, "idx-link.lua")); err != nil {
		t.Fatal(err)
	}
	reg := NewWithUserDir(dir)
	if got := reg.ClassifyExtension("x"); got != "one" {
		t.Fatalf("first user analyzer must win extension conflict: %q", got)
	}
	if got := reg.ClassifyExtension("kt"); got != "kotlin" {
		t.Fatalf("kt classification = %q", got)
	}
	if kinds := reg.AnalysisKinds("kotlin"); !strings.Contains(kinds, " object ") || !strings.Contains(kinds, " typealias ") {
		t.Fatalf("kotlin kinds = %q", kinds)
	}
	if formats := reg.Formats(); !strings.Contains(formats, ",kotlin") || !strings.Contains(formats, ",one") {
		t.Fatalf("formats = %q", formats)
	}
	if diagnostics := reg.Diagnostics(); len(diagnostics) < 3 {
		t.Fatalf("diagnostics = %v", diagnostics)
	}
	var nilRegistry *Builtin
	if nilRegistry.ClassifyExtension("kt") != "" || nilRegistry.AnalysisKinds("kotlin") != "" ||
		nilRegistry.AnalyzerVersion() != embeddedAnalyzerVersion || nilRegistry.Formats() != embeddedFormatList {
		t.Fatal("nil registry catalog methods are not safe defaults")
	}
}

func TestDefaultUserDirAndUnreadableDirectory(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	t.Setenv("WE_IDX_ANALYZERS_DIR", "")
	t.Setenv("WE_AGENT_DIR", "")
	if got := defaultUserDir(); got != filepath.Join(home, ".we", "ext-idx") {
		t.Fatalf("default user dir = %q", got)
	}
	t.Setenv("WE_AGENT_DIR", "~/agent")
	if got := defaultUserDir(); got != filepath.Join(home, "agent", "ext-idx") {
		t.Fatalf("tilde agent user dir = %q", got)
	}
	override := filepath.Join(t.TempDir(), "custom")
	t.Setenv("WE_IDX_ANALYZERS_DIR", override)
	if got := defaultUserDir(); got != override {
		t.Fatalf("override user dir = %q", got)
	}
	notDir := filepath.Join(t.TempDir(), "file")
	if err := os.WriteFile(notDir, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewWithUserDir(notDir)
	if diagnostics := reg.Diagnostics(); len(diagnostics) == 0 {
		t.Fatal("unreadable user analyzer directory did not produce a diagnostic")
	}
}

func TestUserAnalyzerInvalidReplyFallsBack(t *testing.T) {
	dir := t.TempDir()
	source := `return {
  contract = 1,
  id = "python",
  version = 1,
  languages = { python = { extensions = { "py" }, kinds = { "func" } } },
  analyze = function()
    return "complete", { { "func", "Bad", "", 1, 50 } }
  end,
}
`
	if err := os.WriteFile(filepath.Join(dir, "idx-python.lua"), []byte(source), 0o600); err != nil {
		t.Fatal(err)
	}
	reg := NewWithUserDir(dir)
	raw, err := reg.Analyze(t.Context(), "python", "def Probe(): pass\n")
	if err != nil {
		t.Fatalf("fallback after invalid reply: %v", err)
	}
	if _, rows := decodeRows(t, raw); len(rows) != 1 || rows[0][1] != "Probe" {
		t.Fatalf("rows = %v", rows)
	}
}

func TestDescriptorRejections(t *testing.T) {
	cases := []string{
		`return function(src, max_rows) return "complete", {} end`,
		`return { contract = 2, id = "bad", version = 1, languages = { bad = { extensions = { "x" }, kinds = { "func" } } }, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "wrong", version = 1, languages = { bad = { extensions = { "x" }, kinds = { "func" } } }, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "bad", version = 0, languages = { bad = { extensions = { "x" }, kinds = { "func" } } }, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "bad", version = 1, languages = {}, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "bad", version = 1, languages = { bad = { extensions = { "go" }, kinds = { "func" } } }, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "bad", version = 1, languages = { bad = { extensions = { "x" }, kinds = { "unknown" } } }, analyze = function() return "complete", {} end }`,
		`return { contract = 1, id = "bad", version = 1, languages = { bad = { extensions = { "x" }, kinds = { "func" } } }, analyze = 1 }`,
	}
	for i, source := range cases {
		proto, err := compileProto(source, "idx-bad")
		if err != nil {
			t.Logf("case %d compile error: %v", i, err)
			continue
		}
		if desc, err := inspectDescriptor(proto, "idx-bad.lua", sourceFingerprint(source)); err == nil || desc != nil {
			t.Fatalf("case %d accepted invalid descriptor", i)
		}
	}
	if _, err := analyzerFileID("bad.lua"); err == nil {
		t.Fatal("analyzerFileID accepted a non idx-* file")
	}
}

// EOF: "user_test.go"
