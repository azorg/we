// File: "source_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

func newTestMenuSource(t *testing.T) (*MenuSource, string) {
	t.Helper()
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	svc := NewService(dir)
	return NewMenuSource(svc), dir
}

func readTestFile(t *testing.T, path string) string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read %s: %v", path, err)
	}
	return string(data)
}

func TestMenuSourceConfigGetSetUnsetChoicesFailClosedAndScope(t *testing.T) {
	src, dir := newTestMenuSource(t)
	configPath := filepath.Join(dir, "config.yaml")
	modelsPath := filepath.Join(dir, "models.yaml")
	if err := os.WriteFile(configPath, []byte("# keep this comment\ntheme: dark\npermission-mode: chat\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	modelsBefore := []byte("# models comment\ndefault-model: local/m1\nproviders:\n  local:\n    api: ollama\n    models:\n      m1: {}\n")
	if err := os.WriteFile(modelsPath, modelsBefore, 0o640); err != nil {
		t.Fatal(err)
	}

	if got, err := src.Get("config:theme"); err != nil || got != "dark" {
		t.Fatalf("get theme = %q err=%v", got, err)
	}
	if err := src.Set("config:theme", "light"); err != nil {
		t.Fatalf("set theme: %v", err)
	}
	if got, err := src.Get("config:theme"); err != nil || got != "light" {
		t.Fatalf("get theme after set = %q err=%v", got, err)
	}
	raw := readTestFile(t, configPath)
	if !strings.Contains(raw, "# keep this comment") || !strings.Contains(raw, "theme: light") {
		t.Fatalf("config.yaml lost comment or theme:\n%s", raw)
	}
	if string(modelsBefore) != readTestFile(t, modelsPath) {
		t.Fatalf("settings update touched models.yaml")
	}

	for _, tc := range []struct{ path, value, want string }{
		{"config:ui.lang", "ru", "ru"},
		{"config:tui-mode", "regular", "regular"},
		{"config:quiet-startup", "header", "header"},
		{"config:limits.bash-timeout-ms", "45000", "45000"},
		{"config:limits.session-max-cost", "1.5", "1.5"},
		{"config:permission-mode", "ask", "ask"},
		{"config:log-level", "warn", "warn"},
		{"config:redaction.policy", "send", "send"},
		{"config:redaction.entities", "EMAIL,URL", "EMAIL,URL"},
		{"config:redaction.style", "surrogate", "surrogate"},
		{"config:redaction.markers.enabled", "false", "false"},
		{"config:redaction.markers.prefix", "#tag[", "#tag["},
		{"config:redaction.markers.as-is-prefix", "#keep[", "#keep["},
		{"config:redaction.markers.close", "]", "]"},
		{"config:redaction.markers.escape", "~", "~"},
	} {
		if err := src.Set(tc.path, tc.value); err != nil {
			t.Fatalf("set %s=%s: %v", tc.path, tc.value, err)
		}
		if got, err := src.Get(tc.path); err != nil || got != tc.want {
			t.Fatalf("get %s = %q err=%v want %q", tc.path, got, err, tc.want)
		}
	}
	for _, path := range []string{"config:theme", "config:ui.lang", "config:permission-mode", "config:log-level", "config:tui-mode"} {
		if choices, err := src.Choices(path); err != nil || len(choices) == 0 {
			t.Fatalf("choices %s = %v err=%v", path, choices, err)
		}
	}
	themeChoices, _ := src.Choices("config:theme")
	foundLight := false
	for _, c := range themeChoices {
		if c.Value == "light" {
			foundLight = true
		}
	}
	if !foundLight {
		t.Fatalf("theme choices missing light: %v", themeChoices)
	}

	// Invalid values are fail-closed and leave files untouched.
	beforeConfig := readTestFile(t, configPath)
	for _, bad := range []struct{ path, value string }{
		{"config:theme", "bogus"},
		{"config:permission-mode", "bogus"},
		{"config:limits.bash-timeout-ms", "0"},
		{"config:limits.bash-timeout-ms", "abc"},
		{"config:redaction.markers.prefix", ""},
		{"config:unknown-key", "x"},
	} {
		if err := src.Set(bad.path, bad.value); err == nil {
			t.Errorf("set %s=%q unexpectedly succeeded", bad.path, bad.value)
		}
	}
	if after := readTestFile(t, configPath); after != beforeConfig {
		t.Fatalf("failed sets modified config.yaml:\nbefore=%s\nafter=%s", beforeConfig, after)
	}

	// Unset resets to built-in defaults (including redaction markers).
	if err := src.Unset("config:theme"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:theme"); got != DefaultTheme {
		t.Fatalf("theme after unset = %q", got)
	}
	if err := src.Unset("config:ui.lang"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:ui.lang"); got != DefaultLang {
		t.Fatalf("lang after unset = %q", got)
	}
	if err := src.Unset("config:permission-mode"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:permission-mode"); got != DefaultPermissionMode {
		t.Fatalf("permission-mode after unset = %q", got)
	}
	if err := src.Unset("config:limits.bash-timeout-ms"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:limits.bash-timeout-ms"); got != "30000" {
		t.Fatalf("bash timeout after unset = %q", got)
	}
	for _, path := range []string{
		"config:redaction.markers.prefix", "config:redaction.markers.as-is-prefix", "config:redaction.markers.close",
		"config:redaction.markers.escape", "config:redaction.markers.enabled",
	} {
		if err := src.Unset(path); err != nil {
			t.Fatalf("unset %s: %v", path, err)
		}
	}
	prefix, asIsPrefix, closeSeq, escape := DefaultRedactionMarkerPrefix, DefaultRedactionMarkerAsIsPrefix, DefaultRedactionMarkerClose, DefaultRedactionMarkerEscape
	if got, _ := src.Get("config:redaction.markers.enabled"); got != "true" {
		t.Fatalf("markers enabled after unset = %q", got)
	}
	if got, _ := src.Get("config:redaction.markers.prefix"); got != prefix {
		t.Fatalf("markers prefix after unset = %q", got)
	}
	if got, _ := src.Get("config:redaction.markers.as-is-prefix"); got != asIsPrefix {
		t.Fatalf("markers as-is-prefix after unset = %q", got)
	}
	if got, _ := src.Get("config:redaction.markers.close"); got != closeSeq {
		t.Fatalf("markers close after unset = %q", got)
	}
	if got, _ := src.Get("config:redaction.markers.escape"); got != escape {
		t.Fatalf("markers escape after unset = %q", got)
	}
	cfg, err := LoadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Redaction.Markers != nil {
		t.Fatalf("markers not cleared after unset: %+v", cfg.Redaction.Markers)
	}
	if err := src.Unset("config:redaction.style"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("config:redaction.style"); got != "surrogate" {
		t.Fatalf("redaction style after unset = %q", got)
	}

	// Branch operations.
	if out, err := src.RunAction("config:show"); err != nil || !strings.Contains(out, "theme:") {
		t.Fatalf("config show = %q err=%v", out, err)
	}
	if out, err := src.RunAction("config:validate"); err != nil || !strings.Contains(out, "valid") {
		t.Fatalf("config validate = %q err=%v", out, err)
	}
}

func TestMenuSourceModelsFieldsChoicesOperationsAndWriteScope(t *testing.T) {
	src, dir := newTestMenuSource(t)
	configPath := filepath.Join(dir, "config.yaml")
	configBefore := []byte("# config comment\npermission-mode: chat\n")
	if err := os.WriteFile(configPath, configBefore, 0o640); err != nil {
		t.Fatal(err)
	}
	if out, err := src.RunActionArgs("models:add", []string{
		"--provider", "local", "--model", "m1", "--api", "ollama",
		"--base-url", "http://127.0.0.1:1", "--display-name", "Local M1",
	}); err != nil || !strings.Contains(out, "model saved") {
		t.Fatalf("models add = %q err=%v", out, err)
	}
	if got, err := src.Get("models:default-model"); err != nil || got != "local/m1" {
		t.Fatalf("default-model = %q err=%v", got, err)
	}
	if got, err := src.Get("models:providers.local.api"); err != nil || got != "ollama" {
		t.Fatalf("provider api = %q err=%v", got, err)
	}
	if got, err := src.Get("models:providers.local.models.m1.name"); err != nil || got != "Local M1" {
		t.Fatalf("model name = %q err=%v", got, err)
	}
	if got, err := src.Get("models:providers.local.base-url"); err != nil || got != "http://127.0.0.1:1" {
		t.Fatalf("provider base-url = %q err=%v", got, err)
	}

	for _, tc := range []struct{ path, value, want string }{
		{"models:providers.local.base-url", "http://127.0.0.1:2", "http://127.0.0.1:2"},
		{"models:providers.local.auth-ref", "local-auth", "local-auth"},
		{"models:providers.local.api-key-env", "LOCAL_KEY", "LOCAL_KEY"},
		{"models:providers.local.models.m1.context-window", "130K", "130000"},
		{"models:providers.local.models.m1.max-tokens", "4096", "4096"},
		{"models:providers.local.models.m1.thinking", "true", "true"},
		{"models:providers.local.models.m1.tools", "true", "true"},
		{"models:providers.local.models.m1.input", "text,image", "text,image"},
		{"models:providers.local.models.m1.output", "text", "text"},
		{"models:providers.local.models.m1.compat", "supportsStore=false", "supportsStore=false"},
		{"models:providers.local.models.m1.input-cost", "0.5", "0.5"},
		{"models:providers.local.models.m1.currency", "eur", "EUR"},
		{"models:providers.local.models.m1.power-watts", "120", "120"},
		{"models:providers.local.models.m1.energy-j-per-token", "0.25", "0.25"},
	} {
		if err := src.Set(tc.path, tc.value); err != nil {
			t.Fatalf("set %s=%s: %v", tc.path, tc.value, err)
		}
		if got, err := src.Get(tc.path); err != nil || got != tc.want {
			t.Fatalf("get %s = %q err=%v want %q", tc.path, got, err, tc.want)
		}
	}

	// Header secrets are stored but never returned by get/list.
	if err := src.Set("models:providers.local.headers", "Authorization=Bearer provider-secret"); err != nil {
		t.Fatal(err)
	}
	if err := src.Set("models:providers.local.models.m1.headers", "X-Api-Key=model-secret"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{"models:providers.local.headers", "models:providers.local.models.m1.headers"} {
		if got, err := src.Get(path); err != nil || strings.Contains(got, "secret") {
			t.Fatalf("get %s leaked or failed: %q err=%v", path, got, err)
		}
	}
	if out, err := src.RunAction("models:list"); err != nil || strings.Contains(out, "secret") || !strings.Contains(out, "local/m1") {
		t.Fatalf("models list = %q err=%v", out, err)
	}
	if out, err := src.RunActionArgs("models:list", []string{"--json"}); err != nil || strings.Contains(out, "secret") {
		t.Fatalf("models list json = %q err=%v", out, err)
	}
	if choices, err := src.Choices("models:default-model"); err != nil || len(choices) < 4 {
		t.Fatalf("default-model choices = %v err=%v", choices, err)
	}
	apiChoices, err := src.Choices("models:providers.local.api")
	if err != nil || len(apiChoices) == 0 {
		t.Fatalf("api choices = %v err=%v", apiChoices, err)
	}

	// Invalid model/provider values are fail-closed.
	modelsBefore := readTestFile(t, filepath.Join(dir, "models.yaml"))
	for _, bad := range []struct{ path, value string }{
		{"models:providers.local.api", "bogus"},
		{"models:providers.local.base-url", "not-a-url"},
		{"models:providers.local.models.m1.context-window", "bad"},
		{"models:providers.local.models.m1.input-cost", "-1"},
		{"models:providers.local.models.missing.name", "x"},
		{"models:providers.local.models.m1.currency", "bad currency"},
		{"models:default-model", "missing/model"},
		{"models:default-ref", "local/m1"},
		{"models:last-model", "local/m1"},
	} {
		if err := src.Set(bad.path, bad.value); err == nil {
			t.Errorf("set %s=%q unexpectedly succeeded", bad.path, bad.value)
		}
	}
	if after := readTestFile(t, filepath.Join(dir, "models.yaml")); after != modelsBefore {
		t.Fatalf("failed model sets modified models.yaml")
	}

	// Model updates write only models.yaml, never config.yaml.
	if after := readTestFile(t, configPath); after != string(configBefore) {
		t.Fatalf("model updates touched config.yaml:\n%s", after)
	}
	if raw := readTestFile(t, filepath.Join(dir, "models.yaml")); !strings.Contains(raw, "#") && len(raw) == 0 {
		t.Fatalf("models.yaml missing")
	}

	if err := src.Unset("models:providers.local.models.m1.context-window"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("models:providers.local.models.m1.context-window"); got != "0" {
		t.Fatalf("context-window after unset = %q", got)
	}
	if err := src.Unset("models:providers.local.models.m1.headers"); err != nil {
		t.Fatal(err)
	}
	// Add a second model and remove it via operation.
	if _, err := src.RunActionArgs("models:add", []string{
		"--provider", "local", "--model", "m2", "--api", "ollama",
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Get("models:providers.local.models.m2.name"); err != nil {
		t.Fatalf("m2 missing: %v", err)
	}
	if _, err := src.RunActionArgs("models:remove", []string{"--provider", "local", "--model", "m2"}); err != nil {
		t.Fatalf("remove m2: %v", err)
	}
	if _, err := src.Get("models:providers.local.models.m2.name"); err == nil {
		t.Fatal("m2 still present after remove")
	}
}

func TestMenuSourceKeysActionsChoicesAndFailClosed(t *testing.T) {
	src, dir := newTestMenuSource(t)
	if got, err := src.Get("keys:app.model.select"); err != nil || got != "ctrl+l" {
		t.Fatalf("default app.model.select = %q err=%v", got, err)
	}
	if err := src.Set("keys:app.model.select", "Ctrl+Shift+X, alt+x"); err != nil {
		t.Fatal(err)
	}
	if got, err := src.Get("keys:app.model.select"); err != nil || got != "ctrl+shift+x, alt+x" {
		t.Fatalf("set keybinding get = %q err=%v", got, err)
	}
	kbPath := filepath.Join(dir, "keybindings.yaml")
	raw, err := os.ReadFile(kbPath)
	if err != nil {
		t.Fatalf("keybindings.yaml missing: %v", err)
	}
	if err := src.Set("keys:app.model.select", "hyper+k"); err == nil {
		t.Fatal("invalid keybinding accepted")
	}
	if after, _ := os.ReadFile(kbPath); string(after) != string(raw) {
		t.Fatal("invalid keybinding modified file")
	}
	choices, err := src.Choices("keys:app.model.select")
	if err != nil || len(choices) != 2 || orChoiceValueMissing(choices, "default") || orChoiceValueMissing(choices, "disable") {
		t.Fatalf("key choices = %v err=%v", choices, err)
	}
	if err := src.Unset("keys:app.model.select"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("keys:app.model.select"); got != "ctrl+l" {
		t.Fatalf("after unset = %q", got)
	}
	if err := src.Set("keys:app.model.select", "disable"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("keys:app.model.select"); got != "" {
		t.Fatalf("disabled keybinding get = %q", got)
	}
	if out, err := src.RunAction("keys:list"); err != nil || !strings.Contains(out, "app.model.select") {
		t.Fatalf("keys list = %q err=%v", out, err)
	}
	if _, err := src.RunAction("keys:reset"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("keys:app.model.select"); got != "ctrl+l" {
		t.Fatalf("reset keybinding get = %q", got)
	}
	if _, err := os.Stat(filepath.Join(dir, "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("keybindings created config.yaml (err=%v)", err)
	}
}

func orChoiceValueMissing(choices []menu.Choice, want string) bool {
	for _, c := range choices {
		if c.Value == want {
			return false
		}
	}
	return true
}

func TestMenuSourceMCPFieldsSecretsChoicesAndOperations(t *testing.T) {
	src, dir := newTestMenuSource(t)
	if _, err := src.RunActionArgs("mcp:add", []string{
		"--name", "demo", "--url", "https://example.com/mcp",
		"--header", "Authorization=Bearer header-secret",
		"--env", "API_TOKEN=env-secret",
	}); err != nil {
		t.Fatalf("mcp add: %v", err)
	}
	if got, err := src.Get("mcp:servers.demo.url"); err != nil || got != "https://example.com/mcp" {
		t.Fatalf("mcp url = %q err=%v", got, err)
	}
	if got, err := src.Get("mcp:servers.demo.enabled"); err != nil || got != "true" {
		t.Fatalf("mcp enabled default = %q err=%v", got, err)
	}
	if got, err := src.Get("mcp:servers.demo.exposure"); err != nil || got != "direct" {
		t.Fatalf("mcp exposure default = %q err=%v", got, err)
	}
	if err := src.Set("mcp:servers.demo.exposure", "deferred"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("mcp:servers.demo.exposure"); got != "deferred" {
		t.Fatalf("mcp exposure after set = %q", got)
	}
	if err := src.Set("mcp:servers.demo.enabled", "false"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("mcp:servers.demo.enabled"); got != "false" {
		t.Fatalf("mcp enabled after set = %q", got)
	}
	if err := src.Unset("mcp:servers.demo.enabled"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("mcp:servers.demo.enabled"); got != "true" {
		t.Fatalf("mcp enabled after unset = %q", got)
	}
	if err := src.Set("mcp:servers.demo.oauth.scope", "read:tools"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("mcp:servers.demo.oauth.scope"); got != "read:tools" {
		t.Fatalf("mcp oauth scope = %q", got)
	}
	if err := src.Set("mcp:servers.demo.oauth.client-secret", "oauth-secret"); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{
		"mcp:servers.demo.env", "mcp:servers.demo.headers",
		"mcp:servers.demo.oauth.client-secret",
	} {
		if got, err := src.Get(path); err != nil || got != "" {
			t.Fatalf("sensitive get %s = %q err=%v", path, got, err)
		}
	}
	if out, err := src.RunAction("mcp:list"); err != nil || strings.Contains(out, "secret") || !strings.Contains(out, "demo") {
		t.Fatalf("mcp list = %q err=%v", out, err)
	}
	if out, err := src.RunActionArgs("mcp:list", []string{"--json"}); err != nil || strings.Contains(out, "secret") {
		t.Fatalf("mcp list json = %q err=%v", out, err)
	}
	choices, err := src.Choices("mcp:servers.demo.exposure")
	if err != nil || orChoiceValueMissing(choices, "codemode") {
		t.Fatalf("mcp exposure choices = %v err=%v", choices, err)
	}
	rawBefore := readTestFile(t, filepath.Join(dir, "mcp.yaml"))
	for _, bad := range []struct{ path, value string }{
		{"mcp:servers.demo.exposure", "bogus"},
		{"mcp:servers.demo.enabled", "maybe"},
		{"mcp:servers.demo.oauth.callback-port", "-1"},
		{"mcp:servers.demo.command", "also-command"},
	} {
		if err := src.Set(bad.path, bad.value); err == nil {
			t.Errorf("set %s=%q unexpectedly succeeded", bad.path, bad.value)
		}
	}
	if after := readTestFile(t, filepath.Join(dir, "mcp.yaml")); after != rawBefore {
		t.Fatal("invalid mcp set modified mcp.yaml")
	}
	if _, err := src.RunActionArgs("mcp:remove", []string{"demo"}); err != nil {
		t.Fatal(err)
	}
	if _, err := src.Get("mcp:servers.demo.url"); err == nil {
		t.Fatal("removed mcp server still readable")
	}
}

// TestMenuSourceMCPPathOverrideAndProjectScope pins W-REQ-15 at the source
// layer: Service.Path addresses another mcp.yaml and MCPTargetPath/MCPConfig
// resolve --path/--scope/--project.
func TestMenuSourceMCPPathOverrideAndProjectScope(t *testing.T) {
	src, dir := newTestMenuSource(t)
	ws := t.TempDir()
	projectFile := filepath.Join(ws, ".we", "mcp.yaml")
	if got := MCPTargetPath(dir, "", "project", ws); got != projectFile {
		t.Fatalf("MCPTargetPath project = %q, want %q", got, projectFile)
	}
	if got := MCPTargetPath(dir, "/tmp/explicit.yaml", "project", ws); got != "/tmp/explicit.yaml" {
		t.Fatalf("MCPTargetPath explicit = %q", got)
	}
	if got := MCPTargetPath(dir, "", "", ws); got != filepath.Join(dir, "mcp.yaml") {
		t.Fatalf("MCPTargetPath default = %q", got)
	}
	if _, err := src.RunActionArgs("mcp:add", []string{"--name", "proj", "--command", "/bin/echo"}); err != nil {
		t.Fatalf("mcp add: %v", err)
	}
	// The project scope reads and writes the project overlay file only.
	scoped := NewMenuSource(&Service{Dir: dir, Path: projectFile})
	if _, err := scoped.RunActionArgs("mcp:add", []string{"--name", "proj2", "--command", "/bin/echo"}); err != nil {
		t.Fatalf("mcp add project: %v", err)
	}
	if got, err := scoped.Get("mcp:servers.proj2.command"); err != nil || got != "/bin/echo" {
		t.Fatalf("project mcp get = %q err=%v", got, err)
	}
	if _, err := scoped.Get("mcp:servers.proj.command"); err == nil {
		t.Fatal("project scope read the user mcp.yaml server")
	}
	if err := scoped.Set("mcp:servers.proj2.exposure", "deferred"); err != nil {
		t.Fatalf("project mcp set: %v", err)
	}
	if !strings.Contains(readTestFile(t, projectFile), "deferred") {
		t.Fatalf("project mcp.yaml not updated: %q", readTestFile(t, projectFile))
	}
	if strings.Contains(readTestFile(t, filepath.Join(dir, "mcp.yaml")), "proj2") {
		t.Fatal("project scope wrote the user mcp.yaml")
	}
	cfg, err := MCPConfig(dir, "", "project", ws)
	if err != nil {
		t.Fatalf("MCPConfig project: %v", err)
	}
	if _, ok := cfg.Servers["proj2"]; !ok {
		t.Fatalf("MCPConfig project servers = %v", cfg.Names())
	}
	if _, ok := cfg.Servers["proj"]; ok {
		t.Fatalf("MCPConfig project leaked the user file server: %v", cfg.Names())
	}
}

func TestMenuSourcePermissionsTrustAndAuthSecrets(t *testing.T) {
	src, dir := newTestMenuSource(t)
	ws := t.TempDir()
	src.Workspace = ws

	// permissions: domain operations + rule listing + concrete field reads.
	if out, err := src.RunActionArgs("permissions:allow", []string{"bash", "echo *", "--scope", "user"}); err != nil || !strings.Contains(out, "rule added") {
		t.Fatalf("permissions allow = %q err=%v", out, err)
	}
	if got, err := src.Get("permissions:user.rules"); err != nil || !strings.Contains(got, "bash") {
		t.Fatalf("permissions user rules = %q err=%v", got, err)
	}
	if got, err := src.Get("permissions:user.rules[0].effect"); err != nil || got != "allow" {
		t.Fatalf("permissions field read = %q err=%v", got, err)
	}
	if out, err := src.RunAction("permissions:list"); err != nil || !strings.Contains(out, "bash") {
		t.Fatalf("permissions list = %q err=%v", out, err)
	}
	if choices, err := src.Choices("permissions:user.rules[].effect"); err != nil || orChoiceValueMissing(choices, "deny") {
		t.Fatalf("permissions effect choices = %v err=%v", choices, err)
	}
	if err := src.Set("permissions:user.rules[].effect", "deny"); err == nil {
		t.Fatal("direct permission rule set accepted")
	}
	if out, err := src.RunActionArgs("permissions:allow", []string{"read", "--scope", "project"}); err != nil || !strings.Contains(out, "rule added") {
		t.Fatalf("permissions project allow = %q err=%v", out, err)
	}
	if got, err := src.Get("permissions:projects." + ws + ".rules"); err != nil || !strings.Contains(got, "read") {
		t.Fatalf("permissions project rules = %q err=%v", got, err)
	}
	if out, err := src.RunActionArgs("permissions:read-all", []string{"--scope", "user"}); err != nil || !strings.Contains(out, "rule added") {
		t.Fatalf("permissions read-all = %q err=%v", out, err)
	}
	if out, err := src.RunActionArgs("permissions:revoke", []string{"--tool", "bash", "--scope", "user"}); err != nil || !strings.Contains(out, "rules removed") {
		t.Fatalf("permissions revoke = %q err=%v", out, err)
	}
	if out, err := src.RunActionArgs("permissions:reset", []string{"--scope", "user"}); err != nil || !strings.Contains(out, "rules reset") {
		t.Fatalf("permissions reset = %q err=%v", out, err)
	}
	if _, err := src.RunActionArgs("permissions:revoke", []string{}); err == nil {
		t.Fatal("permissions revoke without target accepted")
	}
	if _, err := src.RunActionArgs("permissions:allow", []string{"bash", "--scope", "bogus"}); err == nil {
		t.Fatal("permissions invalid scope accepted")
	}

	// trust: decisions set/get/unset/operations/choices/fail-closed.
	if out, err := src.RunAction("trust:status"); err != nil || !strings.Contains(out, "ask") {
		t.Fatalf("trust status default = %q err=%v", out, err)
	}
	if err := src.Set("trust:decisions."+ws+".decision", "trusted"); err != nil {
		t.Fatalf("trust set decision: %v", err)
	}
	if got, err := src.Get("trust:decisions." + ws + ".decision"); err != nil || got != "trusted" {
		t.Fatalf("trust decision = %q err=%v", got, err)
	}
	if got, err := src.Get("trust:decisions." + ws + ".updated"); err != nil || got == "" {
		t.Fatalf("trust updated = %q err=%v", got, err)
	}
	if choices, err := src.Choices("trust:decisions." + ws + ".decision"); err != nil || orChoiceValueMissing(choices, "denied") {
		t.Fatalf("trust choices = %v err=%v", choices, err)
	}
	if err := src.Set("trust:decisions."+ws+".decision", "maybe"); err == nil {
		t.Fatal("invalid trust decision accepted")
	}
	if err := src.Set("trust:decisions."+ws+".updated", "now"); err == nil {
		t.Fatal("direct trust updated set accepted")
	}
	if out, err := src.RunActionArgs("trust:deny", []string{ws}); err != nil || !strings.Contains(out, "denied") {
		t.Fatalf("trust deny = %q err=%v", out, err)
	}
	if out, err := src.RunAction("trust:list"); err != nil || !strings.Contains(out, "denied") {
		t.Fatalf("trust list = %q err=%v", out, err)
	}
	if err := src.Unset("trust:decisions." + ws + ".decision"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("trust:decisions." + ws + ".decision"); got != "ask" {
		t.Fatalf("trust after unset = %q", got)
	}
	if src.Workspace != ws {
		t.Fatal("workspace changed")
	}

	// auth: secrets are stored with 0600 and never exposed by get/status.
	if err := src.Set("auth:entries.openai.key", "sk-super-secret"); err != nil {
		t.Fatalf("auth set key: %v", err)
	}
	if got, err := src.Get("auth:entries.openai.key"); err != nil || got != "" || strings.Contains(got, "secret") {
		t.Fatalf("auth key get leaked: %q err=%v", got, err)
	}
	if got, err := src.Get("auth:entries.openai.type"); err != nil || got != "api_key" {
		t.Fatalf("auth type = %q err=%v", got, err)
	}
	entries, err := src.Get("auth:entries")
	if err != nil || !strings.Contains(entries, "openai") || strings.Contains(entries, "sk-super-secret") {
		t.Fatalf("auth entries = %q err=%v", entries, err)
	}
	status, err := src.RunAction("auth:status")
	if err != nil || !strings.Contains(status, "openai") || strings.Contains(status, "sk-super-secret") {
		t.Fatalf("auth status = %q err=%v", status, err)
	}
	statusProvider, err := src.RunActionArgs("auth:status", []string{"--provider", "openai"})
	if err != nil || !strings.Contains(statusProvider, "api_key") || strings.Contains(statusProvider, "sk-super-secret") {
		t.Fatalf("auth status provider = %q err=%v", statusProvider, err)
	}
	check, err := src.RunAction("auth:check")
	if err != nil || strings.Contains(check, "sk-super-secret") {
		t.Fatalf("auth check = %q err=%v", check, err)
	}
	info, err := os.Stat(filepath.Join(dir, "auth.yaml"))
	if err != nil {
		t.Fatalf("auth.yaml missing: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("auth.yaml mode = %o, want 0600", info.Mode().Perm())
	}
	if err := src.Set("auth:entries.openai.key", "   "); err == nil {
		t.Fatal("empty auth secret accepted")
	}
	if err := src.Set("auth:entries.mcp.token", "oauth-secret"); err != nil {
		t.Fatal(err)
	}
	if got, _ := src.Get("auth:entries.mcp.type"); got != "oauth" {
		t.Fatalf("oauth type = %q", got)
	}
	if got, _ := src.Get("auth:entries.mcp.token"); got != "" {
		t.Fatalf("oauth token get leaked = %q", got)
	}
	if got, err := src.RunActionArgs("auth:print-bearer-token", []string{"mcp"}); err != nil || got != "oauth-secret" {
		t.Fatalf("explicit print-bearer-token = %q err=%v", got, err)
	}
	if out, err := src.RunActionArgs("auth:logout", []string{"openai"}); err != nil || !strings.Contains(out, "removed") {
		t.Fatalf("auth logout = %q err=%v", out, err)
	}
	if got, _ := src.Get("auth:entries.openai.type"); got != "" {
		t.Fatalf("logged out provider type = %q", got)
	}
	choices, err := src.Choices("auth:entries.mcp.type")
	if err != nil || orChoiceValueMissing(choices, "oauth") {
		t.Fatalf("auth type choices = %v err=%v", choices, err)
	}
}

func TestMenuSessionTreeAndSourceIntegration(t *testing.T) {
	src, dir := newTestMenuSource(t)
	tree := BuildMenuTree()
	if err := os.WriteFile(filepath.Join(dir, "config.yaml"), []byte("theme: dark\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	session, err := menu.NewSession(tree, src)
	if err != nil {
		t.Fatal(err)
	}
	view := session.Root()
	if len(view.Items) != 7 {
		t.Fatalf("root items = %+v", view.Items)
	}
	view = session.Cycle(true)
	view = session.Cycle(true)
	if view.Selected != 1 || view.Position != "(2/7)" {
		t.Fatalf("cycle root = %+v", view)
	}
	if _, err := session.Goto("config:theme"); err != nil {
		t.Fatal(err)
	}
	view, err = session.Enter()
	if err != nil || !view.Editing || len(view.Items) == 0 {
		t.Fatalf("enter theme = %+v err=%v", view, err)
	}
	session.Input("light")
	if view, err = session.Submit(); err != nil {
		t.Fatalf("submit theme = %+v err=%v", view, err)
	}
	if got, _ := src.Get("config:theme"); got != "light" {
		t.Fatalf("theme after session submit = %q", got)
	}
}

// EOF: "source_test.go"
