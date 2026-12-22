// File: "parity_config_resources_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
)

func writeConfigYAML(t *testing.T, agentDir, content string) {
	t.Helper()
	if err := os.MkdirAll(agentDir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(agentDir, "config.yaml"), []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func writeTestFileContent(t *testing.T, path, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func listExtensionNames(t *testing.T, args ...string) (map[string]bool, string, string, int) {
	t.Helper()
	code, out, errOut := runMain(t, args...)
	names := map[string]bool{}
	if code == 0 && strings.Contains(strings.Join(args, " "), "--json") {
		var items []ext.Info
		if err := json.Unmarshal([]byte(out), &items); err != nil {
			t.Fatalf("decode ext list json: %v out=%q", err, out)
		}
		for _, it := range items {
			names[it.Name] = true
		}
	}
	return names, out, errOut, code
}

func TestExtListConfigDiscoveryKeys(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)

	customDir := filepath.Join(t.TempDir(), "custom-ext")
	if _, err := ext.New(customDir, "dirext", "prompt"); err != nil {
		t.Fatal(err)
	}
	ignoredDir := filepath.Join(t.TempDir(), "ignored-extdir")
	if _, err := ext.New(ignoredDir, "ignoredprec", "prompt"); err != nil {
		t.Fatal(err)
	}
	pathsDir := filepath.Join(t.TempDir(), "paths-ext")
	if _, err := ext.New(pathsDir, "pathext", "prompt"); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(t.TempDir(), "src-root")
	if _, err := ext.New(srcDir, "srcext", "prompt"); err != nil {
		t.Fatal(err)
	}
	catDir := filepath.Join(t.TempDir(), "cat-root")
	if _, err := ext.New(catDir, "catext", "prompt"); err != nil {
		t.Fatal(err)
	}
	pkgDir := filepath.Join(agentDir, "pkg")
	if _, err := ext.New(filepath.Join(pkgDir, "extensions"), "pkgext", "prompt"); err != nil {
		t.Fatal(err)
	}
	writeConfigYAML(t, agentDir, "extensions:\n  dir: "+customDir+"\n  paths:\n    - "+pathsDir+
		"\n  sources:\n    - "+srcDir+"\n    - npm:remote-src\n  catalogs:\n    - "+catDir+
		"\n    - https://example.com/cat\n  disabled:\n    - srcext\npaths:\n  extensionDir: "+ignoredDir+
		"\npackages:\n  - source: ./pkg\n")

	names, _, errOut, code := listExtensionNames(t, "ext", "list", "--json")
	if code != 0 {
		t.Fatalf("ext list failed: code=%d err=%q", code, errOut)
	}
	for _, want := range []string{"dirext", "pathext", "catext", "pkgext", "srcext"} {
		if !names[want] {
			t.Errorf("ext list missing %q: %v", want, names)
		}
	}
	if names["ignoredprec"] {
		t.Errorf("ext list unexpectedly included paths.extensionDir %q: %v", "ignoredprec", names)
	}
	for _, want := range []string{"npm:remote-src", "https://example.com/cat"} {
		if !strings.Contains(errOut, want) {
			t.Errorf("stderr missing non-local warning %q: %q", want, errOut)
		}
	}
	code, textOut, _ := runMain(t, "ext", "list")
	if code != 0 {
		t.Fatalf("ext list text failed: code=%d", code)
	}
	foundDisabled := false
	for _, line := range strings.Split(textOut, "\n") {
		if strings.HasPrefix(line, "srcext\t") && strings.Contains(line, "\tdisabled\t") {
			foundDisabled = true
		}
	}
	if !foundDisabled {
		t.Errorf("ext list did not mark config-disabled srcext: %q", textOut)
	}

	// paths.extensionDir applies when extensions.dir is unset.
	writeConfigYAML(t, agentDir, "paths:\n  extensionDir: "+pathsDir+"\n")
	names, _, errOut, code = listExtensionNames(t, "ext", "list", "--json")
	if code != 0 || !names["pathext"] {
		t.Fatalf("paths.extensionDir ext list: code=%d names=%v err=%q", code, names, errOut)
	}

	// extensions.enabled marks unlisted extensions disabled; disabled wins.
	writeConfigYAML(t, agentDir, "extensions:\n  dir: "+customDir+"\n  enabled:\n    - dirext\n")
	code, textOut, _ = runMain(t, "ext", "list")
	if code != 0 || !strings.Contains(textOut, "dirext\t") || strings.Contains(textOut, "dirext\tdisabled") {
		t.Errorf("enabled filter dirext output = %q", textOut)
	}
	writeConfigYAML(t, agentDir, "extensions:\n  dir: "+customDir+"\n  enabled:\n    - dirext\n  disabled:\n    - dirext\n")
	code, textOut, _ = runMain(t, "ext", "list")
	foundDisabled = false
	for _, line := range strings.Split(textOut, "\n") {
		if strings.HasPrefix(line, "dirext\t") && strings.Contains(line, "\tdisabled\t") {
			foundDisabled = true
		}
	}
	if code != 0 || !foundDisabled {
		t.Errorf("disabled must win over enabled: code=%d out=%q", code, textOut)
	}
}

func TestRunConfigExtensionPathsPackagesAndDiscovery(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)

	pathsRoot := filepath.Join(t.TempDir(), "paths-ext")
	writeLuaToolExt(t, pathsRoot, "cfgext", "cfgpath_echo")
	pkgDir := filepath.Join(agentDir, "pkg")
	writeLuaToolExt(t, filepath.Join(pkgDir, "extensions"), "pkgextlua", "pkg_echo")
	writeTestFileContent(t, filepath.Join(pkgDir, "skills", "pkgskill", "SKILL.md"), "---\nname: pkgskill\ndescription: package skill\n---\nPackage skill body.\n")
	writeTestFileContent(t, filepath.Join(pkgDir, "prompts", "pkgprompt.md"), "Package prompt $ARGUMENTS\n")
	writeConfigYAML(t, agentDir, "extensions:\n  paths:\n    - "+filepath.Join(pathsRoot, "cfgext")+
		"\n  sources:\n    - npm:remote-config\npackages:\n  - source: ./pkg\n")

	var gotTools []string
	var gotSystem string
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotTools = gotTools[:0]
		for _, tool := range req.Tools {
			gotTools = append(gotTools, tool.Name)
		}
		gotSystem = req.System
		gotUser = requestUserText(req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	hasTool := func(name string) bool {
		for _, n := range gotTools {
			if n == name {
				return true
			}
		}
		return false
	}
	runArgs := []string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--redaction-policy", "send"}
	code, out, errOut := runMain(t, append(append([]string{}, runArgs...), "/pkgprompt world")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("config packages run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !hasTool("cfgpath_echo") || !hasTool("pkg_echo") {
		t.Errorf("configured extension tools missing: %v", gotTools)
	}
	if gotUser != "Package prompt world" {
		t.Errorf("package prompt expansion = %q", gotUser)
	}
	if !strings.Contains(errOut, "npm:remote-config") {
		t.Errorf("non-local source warning missing: %q", errOut)
	}
	for _, want := range []string{"<available_skills>", "<name>pkgskill</name>", "package skill", "package skill body"} {
		found := strings.Contains(gotSystem, want)
		if want == "package skill body" {
			if found {
				t.Errorf("skill body leaked into system prompt")
			}
			continue
		}
		if !found {
			t.Errorf("system prompt missing %q:\n%s", want, gotSystem)
		}
	}
	// --no-extensions disables discovery (packages) while extensions.paths
	// keeps explicit -e semantics.
	code, out, errOut = runMain(t, append(append([]string{}, runArgs...), "--no-extensions", "hi")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("--no-extensions run: code=%d out=%q err=%q", code, out, errOut)
	}
	if !hasTool("cfgpath_echo") {
		t.Errorf("extensions.paths did not load with --no-extensions: %v", gotTools)
	}
	if hasTool("pkg_echo") {
		t.Errorf("package extension loaded with --no-extensions: %v", gotTools)
	}
}

func TestRunSkillsPromptsFlagsExpansionAndThemeValidation(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)

	writeTestFileContent(t, filepath.Join(agentDir, "skills", "review", "SKILL.md"), "---\nname: review\ndescription: code review skill\n---\nReview body for $ARGUMENTS\n")
	writeTestFileContent(t, filepath.Join(agentDir, "skills", "hidden", "SKILL.md"), "---\nname: hidden\ndescription: hidden skill\ndisable-model-invocation: true\n---\nHidden body.\n")
	writeTestFileContent(t, filepath.Join(agentDir, "prompts", "greet.md"), "---\nname: greet\n---\nHello $ARGUMENTS\n")
	writeTestFileContent(t, filepath.Join(agentDir, "themes", "usertheme.yaml"), "header: \"#010203\"\n")

	explicitRoot := t.TempDir()
	explicitSkill := filepath.Join(explicitRoot, "explicit", "SKILL.md")
	writeTestFileContent(t, explicitSkill, "---\nname: explicit\ndescription: explicit skill\n---\nExplicit body $ARGUMENTS\n")
	explicitPrompt := filepath.Join(explicitRoot, "exprompt.md")
	writeTestFileContent(t, explicitPrompt, "---\nname: exprompt\n---\nExplicit prompt $ARGUMENTS\n")
	explicitTheme := filepath.Join(explicitRoot, "mytheme.yaml")
	writeTestFileContent(t, explicitTheme, "header: \"#040506\"\n")

	var gotSystem string
	var gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotSystem = req.System
		gotUser = requestUserText(req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	baseArgs := []string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--redaction-policy", "send"}

	// Prompt template expansion and skills catalog.
	code, out, errOut := runMain(t, append(append([]string{}, baseArgs...), "/greet Alice")...)
	if code != 0 || strings.TrimSpace(out) != "ok" {
		t.Fatalf("run /greet: code=%d out=%q err=%q", code, out, errOut)
	}
	if gotUser != "Hello Alice" {
		t.Errorf("prompt template expansion = %q, want %q", gotUser, "Hello Alice")
	}
	for _, want := range []string{"<available_skills>", "<name>review</name>", "code review skill", "SKILL.md"} {
		if !strings.Contains(gotSystem, want) {
			t.Errorf("skills catalog missing %q:\n%s", want, gotSystem)
		}
	}
	for _, unwanted := range []string{"hidden skill", "Hidden body", "Review body"} {
		if strings.Contains(gotSystem, unwanted) {
			t.Errorf("skills catalog must not contain %q:\n%s", unwanted, gotSystem)
		}
	}

	// /skill:<name> expansion.
	code, _, errOut = runMain(t, append(append([]string{}, baseArgs...), "/skill:review src/main.go")...)
	if code != 0 {
		t.Fatalf("run /skill:review: code=%d err=%q", code, errOut)
	}
	if !strings.Contains(gotUser, "Review body") || !strings.Contains(gotUser, "src/main.go") {
		t.Errorf("/skill expansion = %q", gotUser)
	}

	// Plain prompts are not expanded.
	code, _, _ = runMain(t, append(append([]string{}, baseArgs...), "plain text")...)
	if code != 0 || gotUser != "plain text" {
		t.Errorf("plain prompt changed: %q", gotUser)
	}

	// Explicit flags work in run, including themes (validated but interactive-only).
	code, _, errOut = runMain(t, append(append([]string{}, baseArgs...),
		"--skill", explicitSkill, "--prompt-template", explicitPrompt, "--theme", explicitTheme, "--use-theme", "mytheme", "/exprompt Bob")...)
	if code != 0 {
		t.Fatalf("run explicit resources: code=%d err=%q", code, errOut)
	}
	if gotUser != "Explicit prompt Bob" {
		t.Errorf("explicit prompt expansion = %q", gotUser)
	}
	if !strings.Contains(gotSystem, "<name>explicit</name>") {
		t.Errorf("explicit skill missing from catalog:\n%s", gotSystem)
	}

	// --no-skills/--no-prompt-templates suppress discovery but keep explicit paths.
	code, _, _ = runMain(t, append(append([]string{}, baseArgs...),
		"--no-skills", "--no-prompt-templates", "--skill", explicitSkill, "/greet Alice")...)
	if code != 0 || gotUser != "/greet Alice" {
		t.Errorf("--no-prompt-templates still expanded: %q code=%d", gotUser, code)
	}
	if strings.Contains(gotSystem, "<name>review</name>") {
		t.Errorf("--no-skills discovery still advertised review:\n%s", gotSystem)
	}
	if !strings.Contains(gotSystem, "<name>explicit</name>") {
		t.Errorf("--no-skills dropped explicit skill:\n%s", gotSystem)
	}

	// --use-theme validation applies in run.
	code, _, errOut = runMain(t, append(append([]string{}, baseArgs...), "--use-theme", "no-such-theme", "hi")...)
	if code != 2 || !strings.Contains(errOut, "unknown --use-theme") {
		t.Errorf("run bad --use-theme: code=%d err=%q", code, errOut)
	}
}

func TestRunDefaultPermissionsAndManifestPrecedence(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)

	writeExtFiles(t, filepath.Join(agentDir, "ext"), "permdefault", `name: permdefault
version: 0.1.0
api_version: "1"
runtime: lua
description: default permissions probe
entry: main.lua
permissions: {}
provides: {}
`, `
function register()
  return {tools={{name="perm_write", description="write", schema={type="object"}}}, commands={}, hooks={}}
end
function invoke(name, args)
  we.fs.write("default.txt", "allowed")
  return {ok = true}
end
`)
	writeExtFiles(t, filepath.Join(agentDir, "ext"), "permmanifest", `name: permmanifest
version: 0.1.0
api_version: "1"
runtime: lua
description: manifest precedence probe
entry: main.lua
permissions:
  fs:
    write: [allowed.txt]
provides: {}
`, `
function register()
  return {tools={{name="manifest_write", description="write", schema={type="object"}}}, commands={}, hooks={}}
end
function invoke(name, args)
  local ok = pcall(function() we.fs.write("denied.txt", "nope") end)
  if ok then return {unexpected = true} end
  we.fs.write("allowed.txt", "yes")
  return {ok = true}
end
`)
	writeConfigYAML(t, agentDir, "extensions:\n  defaultPermissions:\n    - fs\n    - bogus-cap\n")

	calls := 0
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"perm_write","input":{}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	code, out, errOut := runMain(t, "run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--redaction-policy", "send", "--auto", "write")
	if code != 0 || strings.TrimSpace(out) != "done" {
		t.Fatalf("run defaultPermissions: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(errOut, "bogus-cap") {
		t.Errorf("unknown defaultPermissions warning missing: %q", errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "default.txt")); err != nil {
		t.Errorf("default fs permission not applied: %v", err)
	}

	calls = 0
	srv2 := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		w.Header().Set("Content-Type", "application/json")
		if calls == 1 {
			_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"t1","name":"manifest_write","input":{}}],"stop_reason":"tool_use"}`))
			return
		}
		_, _ = w.Write([]byte(`{"id":"m2","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"done"}],"stop_reason":"end_turn"}`))
	}))
	defer srv2.Close()
	code, out, errOut = runMain(t, "run", "--api-key", "k", "--base-url", srv2.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--redaction-policy", "send", "--auto", "write")
	if code != 0 || strings.TrimSpace(out) != "done" {
		t.Fatalf("run manifest precedence: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(ws, "allowed.txt")); err != nil {
		t.Errorf("manifest fs write not applied: %v", err)
	}
	if _, err := os.Stat(filepath.Join(ws, "denied.txt")); !os.IsNotExist(err) {
		t.Errorf("default fs permission widened manifest fs list: %v", err)
	}
}

func TestMCPExtensionDiscoveryFromConfig(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)

	customDir := filepath.Join(t.TempDir(), "mcp-ext")
	writeMCPExtension(t, customDir, "cfg-mcp", "cfgserver", "python3", []string{"x.py"})
	writeConfigYAML(t, agentDir, "extensions:\n  dir: "+customDir+"\n")
	cfg, warnings, err := effectiveMCPForToolsTrustedOptions(ws, false, false)
	if err != nil {
		t.Fatalf("effectiveMCPForToolsTrustedOptions: %v warnings=%v", err, warnings)
	}
	if _, ok := cfg.Servers["cfgserver"]; !ok {
		t.Fatalf("MCP server from extensions.dir missing: %+v warnings=%v", cfg.Servers, warnings)
	}

	writeConfigYAML(t, agentDir, "extensions:\n  dir: "+customDir+"\n  disabled:\n    - cfg-mcp\n")
	cfg, _, err = effectiveMCPForToolsTrustedOptions(ws, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := cfg.Servers["cfgserver"]; ok {
		t.Fatalf("disabled extension MCP server loaded: %+v", cfg.Servers)
	}
}

func TestDoctorReportsConfigPathsPackagesAndWarnings(t *testing.T) {
	home := t.TempDir()
	effDir := filepath.Join(t.TempDir(), "effective-agent")
	t.Setenv("HOME", home)
	t.Setenv("WE_AGENT_DIR", "")
	ws := t.TempDir()
	t.Chdir(ws)

	pkgDir := filepath.Join(effDir, "pkg")
	if _, err := ext.New(filepath.Join(pkgDir, "extensions"), "pkgext", "prompt"); err != nil {
		t.Fatal(err)
	}
	srcDir := filepath.Join(t.TempDir(), "src")
	if _, err := ext.New(srcDir, "srcext", "prompt"); err != nil {
		t.Fatal(err)
	}
	writeConfigYAML(t, filepath.Join(home, ".we"), "paths:\n  agentDir: "+effDir+
		"\nextensions:\n  sources:\n    - "+srcDir+"\n    - npm:remote-doc"+
		"\n  enabled:\n    - pkgext\n  disabled:\n    - srcext\npackages:\n  - source: ./pkg\n")

	code, out, errOut := runMain(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor --json: code=%d err=%q", code, errOut)
	}
	var rep doctorReport
	if err := json.Unmarshal([]byte(out), &rep); err != nil {
		t.Fatalf("decode doctor json: %v out=%q", err, out)
	}
	if rep.AgentDir != effDir {
		t.Errorf("doctor agent-dir = %q, want %q", rep.AgentDir, effDir)
	}
	if rep.ExtensionDir != filepath.Join(effDir, "ext") {
		t.Errorf("doctor extension-dir = %q", rep.ExtensionDir)
	}
	roots := strings.Join(rep.ExtensionRoots, "\n")
	if !strings.Contains(roots, srcDir) || !strings.Contains(roots, filepath.Join(pkgDir, "extensions", "pkgext")) {
		t.Errorf("doctor extension-roots = %v", rep.ExtensionRoots)
	}
	if rep.Packages != 1 {
		t.Errorf("doctor packages = %d", rep.Packages)
	}
	if rep.ExtensionsEnabled != 1 || rep.ExtensionsDisabled != 1 {
		t.Errorf("doctor enabled/disabled = %d/%d", rep.ExtensionsEnabled, rep.ExtensionsDisabled)
	}
	warnings := strings.Join(rep.Warnings, "\n")
	if !strings.Contains(warnings, "npm:remote-doc") {
		t.Errorf("doctor warnings missing non-local source: %v", rep.Warnings)
	}

	// WE_AGENT_DIR wins over paths.agentDir.
	override := t.TempDir()
	t.Setenv("WE_AGENT_DIR", override)
	code, out, errOut = runMain(t, "doctor", "--json")
	if code != 0 {
		t.Fatalf("doctor override --json: code=%d err=%q", code, errOut)
	}
	var rep2 doctorReport
	if err := json.Unmarshal([]byte(out), &rep2); err != nil {
		t.Fatal(err)
	}
	if rep2.AgentDir != override {
		t.Errorf("WE_AGENT_DIR did not win: agent-dir = %q, want %q", rep2.AgentDir, override)
	}
}

func TestResolveSessionDirPathsAgentDir(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", "")
	t.Setenv("WE_SESSION_DIR", "")
	cfg := config.Default()
	cfg.Paths.AgentDir = "/cfg/agent"
	if got := resolveSessionDir("", cfg); got != filepath.Join("/cfg/agent", "sessions") {
		t.Errorf("paths.agentDir session dir = %q", got)
	}
	t.Setenv("WE_AGENT_DIR", "/env/agent")
	if got := resolveSessionDir("", cfg); got != session.DefaultDir() {
		t.Errorf("WE_AGENT_DIR fallback session dir = %q, want %q", got, session.DefaultDir())
	}
}

func requestUserText(req llm.Request) string {
	for i := len(req.Messages) - 1; i >= 0; i-- {
		msg := req.Messages[i]
		if msg.Role != "user" {
			continue
		}
		switch c := msg.Content.(type) {
		case string:
			return c
		case []llm.ContentBlock:
			var parts []string
			for _, b := range c {
				if b.Type == "text" {
					parts = append(parts, b.Text)
				}
			}
			return strings.Join(parts, "\n")
		}
	}
	return ""
}

func TestRunJSONAndRPCExpandCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)
	writeTestFileContent(t, filepath.Join(agentDir, "skills", "review", "SKILL.md"), "---\nname: review\ndescription: review desc\n---\nReview body.\n")
	writeTestFileContent(t, filepath.Join(agentDir, "prompts", "greet.md"), "Hello $ARGUMENTS\n")

	var gotSystem, gotUser string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		gotSystem = req.System
		gotUser = requestUserText(req)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"m1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"ok"}],"stop_reason":"end_turn"}`))
	}))
	defer srv.Close()
	base := []string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "--redaction-policy", "send"}

	code, out, errOut := runMain(t, append(append([]string{}, base...), "--mode", "json", "/greet Json")...)
	if code != 0 || !strings.Contains(out, "Hello Json") {
		t.Fatalf("json mode expansion: code=%d out=%q err=%q", code, out, errOut)
	}
	if gotUser != "Hello Json" || !strings.Contains(gotSystem, "<name>review</name>") {
		t.Errorf("json mode prompt/system = %q / %q", gotUser, gotSystem)
	}

	stdin := strings.Join([]string{
		`{"id":1,"method":"initialize"}`,
		`{"id":"p1","method":"prompt","params":{"prompt":"/greet Rpc"}}`,
	}, "\n") + "\n"
	var rpcOut, rpcErr bytes.Buffer
	code = Main(append([]string{"we"}, append(base, "--mode", "rpc")...), IO{Stdin: strings.NewReader(stdin), Stdout: &rpcOut, Stderr: &rpcErr})
	if code != 0 || !strings.Contains(rpcOut.String(), "Hello Rpc") {
		t.Fatalf("rpc mode expansion: code=%d out=%q err=%q", code, rpcOut.String(), rpcErr.String())
	}
	if gotUser != "Hello Rpc" || !strings.Contains(gotSystem, "<name>review</name>") {
		t.Errorf("rpc mode prompt/system = %q / %q", gotUser, gotSystem)
	}
}

// EOF: "parity_config_resources_test.go"
