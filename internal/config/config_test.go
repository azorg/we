// File: "config_test.go"

package config

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

func Test_DefaultAndLoadMissing(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load empty: %v", err)
	}
	if cfg.DefaultModel != "" || cfg.DefaultRef != "" || cfg.LastModel != "" || cfg.MaxTokens != 32768 || cfg.MaxSteps != 100 {
		t.Errorf("defaults must have empty model config, MaxTokens=32768, MaxSteps=100: %+v", cfg)
	}
	if got := cfg.Redaction.EffectivePolicy(); got != RedactionPolicyAsk {
		t.Errorf("redaction policy must default to ask: %q (%+v)", got, cfg.Redaction)
	}
}

func Test_DefaultMaxTokens(t *testing.T) {
	if DefaultMaxTokens != 32768 || Default().MaxTokens != DefaultMaxTokens {
		t.Fatalf("default max-tokens = %d / %d, want %d aligned with wizard", DefaultMaxTokens, Default().MaxTokens, DefaultWizardMaxTokens)
	}
}

func Test_SaveLoadYAMLCommentsAndReset(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.yaml")
	if err := Save(path, Default(), false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatalf("read saved: %v", err)
	}
	if !strings.Contains(string(data), "PermissionMode") {
		t.Errorf("YAML comments missing:\n%s", data)
	}
	cfg, err := Load(path)
	if err != nil || cfg.DefaultModel != "" || cfg.DefaultRef != "" {
		t.Fatalf("Load saved = %+v err=%v", cfg, err)
	}
	if err := Migrate(path, true, false); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	removed, err := Reset(dir)
	if err != nil || len(removed) == 0 {
		t.Fatalf("Reset removed=%v err=%v", removed, err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("config still exists after reset")
	}
}

func Test_EnvOverrides(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "anthropic-messages")
	t.Setenv("WE_MODEL", "custom-model")
	t.Setenv("WE_MAX_STEPS", "7")
	cfg, err := Load("")
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if cfg.DefaultModel != "anthropic-messages/custom-model" || cfg.MaxSteps != 7 {
		t.Errorf("env overrides = %+v", cfg)
	}
}

func Test_AuthRoundTrip(t *testing.T) {
	dir := t.TempDir()
	if err := SaveAPIKey(dir, "anthropic", "secret-key"); err != nil {
		t.Fatalf("SaveAPIKey: %v", err)
	}
	key, err := LoadAPIKey(dir, "anthropic")
	if err != nil || key != "secret-key" {
		t.Fatalf("LoadAPIKey = %q err=%v", key, err)
	}
	info, err := os.Stat(AuthPath(dir))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Errorf("auth mode = %v err=%v", info.Mode().Perm(), err)
	}
	if err := DeleteAPIKey(dir, "anthropic"); err != nil {
		t.Fatalf("DeleteAPIKey: %v", err)
	}
	if ok, err := HasAPIKey(dir, "anthropic"); err != nil || ok {
		t.Errorf("HasAPIKey after delete = %v err=%v", ok, err)
	}
}

func Test_RenderJSON(t *testing.T) {
	data, err := Render(Default(), "json", true)
	if err != nil || !strings.Contains(string(data), "\"permission-mode\"") {
		t.Errorf("Render JSON = %q err=%v", data, err)
	}
	if strings.Contains(string(data), "anthropic") || strings.Contains(string(data), "deepseek") {
		t.Errorf("Render JSON must not hardcode provider/model: %q", data)
	}
}

func Test_PermissionModeDirectiveAliases(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("theme: dark\npermission-mode: read-all\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(path)
	if err != nil || cfg.PermissionMode != "ask" {
		t.Fatalf("read-all load = %q err=%v", cfg.PermissionMode, err)
	}
	if err := os.WriteFile(path, []byte("theme: dark\npermission-mode: all\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadFile(path)
	if err != nil || cfg.PermissionMode != "full-access" {
		t.Fatalf("all load = %q err=%v", cfg.PermissionMode, err)
	}
	raw := Default()
	raw.PermissionMode = "read-all"
	if err := raw.Validate(); err != nil {
		t.Errorf("Validate read-all: %v", err)
	}
	raw.PermissionMode = "all"
	if err := raw.Validate(); err != nil {
		t.Errorf("Validate all: %v", err)
	}
	// Project overlay using directives may only narrow.
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	userPath := filepath.Join(agent, "config.yaml")
	if err := os.WriteFile(userPath, []byte("theme: dark\npermission-mode: chat\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, ".we"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, ".we", "config.yaml"), []byte("permission-mode: read-all\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eff, err := LoadWorkspace("", ws, true)
	if err != nil || eff.PermissionMode != "chat" {
		t.Fatalf("project read-all escalated chat: mode=%q err=%v", eff.PermissionMode, err)
	}
	if err := os.WriteFile(userPath, []byte("theme: dark\npermission-mode: full-access\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	eff, err = LoadWorkspace("", ws, true)
	if err != nil || eff.PermissionMode != "ask" {
		t.Fatalf("project read-all narrowing = %q err=%v", eff.PermissionMode, err)
	}
}

// EOF: "config_test.go"

func Test_AuthYAMLDefaultAndJSONSecond(t *testing.T) {
	dir := t.TempDir()
	if err := SaveAPIKey(dir, "p1", "key-yaml"); err != nil {
		t.Fatalf("SaveAPIKey: %v", err)
	}
	yamlPath := filepath.Join(dir, "auth.yaml")
	if _, err := os.Stat(yamlPath); err != nil {
		t.Fatalf("default auth store not YAML: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "auth.json")); !os.IsNotExist(err) {
		t.Errorf("unexpected auth.json created by default")
	}
	data, _ := os.ReadFile(yamlPath)
	if !strings.Contains(string(data), "key-yaml") && !strings.Contains(string(data), "p1:") {
		t.Errorf("auth.yaml content = %q", data)
	}
	// Legacy/explicit JSON auth file is read and keeps its format on update.
	dir2 := t.TempDir()
	legacy := `{"p1":{"type":"api_key","key":"key-json"}}`
	if err := os.WriteFile(filepath.Join(dir2, "auth.json"), []byte(legacy), 0o600); err != nil {
		t.Fatal(err)
	}
	if key, err := LoadAPIKey(dir2, "p1"); err != nil || key != "key-json" {
		t.Fatalf("legacy JSON load = %q err=%v", key, err)
	}
	if err := SaveAPIKey(dir2, "p2", "key2"); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "auth.json")); err != nil {
		t.Errorf("existing auth.json format was not preserved: %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir2, "auth.yaml")); !os.IsNotExist(err) {
		t.Errorf("unexpected auth.yaml alongside existing auth.json")
	}
	if key, err := LoadAPIKey(dir2, "p2"); err != nil || key != "key2" {
		t.Errorf("JSON update load = %q err=%v", key, err)
	}
}

func Test_FullscreenScrollbarConfigValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg, err := Load("")
	if err != nil || cfg.FullscreenScrollbar != "always" {
		t.Fatalf("default scrollbar=%q err=%v", cfg.FullscreenScrollbar, err)
	}
	for _, mode := range []string{"auto", "always", "hidden"} {
		cfg.FullscreenScrollbar = mode
		if err := cfg.Validate(); err != nil {
			t.Errorf("mode %q rejected: %v", mode, err)
		}
	}
	cfg.FullscreenScrollbar = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid fullscreen-scrollbar accepted")
	}
}

func Test_ScrollLinesConfigValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg, err := Load("")
	if err != nil || cfg.ScrollLines != 2 {
		t.Fatalf("default scroll-lines=%d err=%v", cfg.ScrollLines, err)
	}
	for n := 1; n <= 8; n++ {
		cfg.ScrollLines = n
		if err := cfg.Validate(); err != nil {
			t.Errorf("scroll-lines %d rejected: %v", n, err)
		}
	}
	for _, n := range []int{0, 9, -1} {
		cfg.ScrollLines = n
		if err := cfg.Validate(); err == nil {
			t.Errorf("scroll-lines %d accepted", n)
		}
	}
}

func Test_TpsWindowSecondsConfigValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_TPS_WINDOW_SECONDS", "")
	cfg, err := Load("")
	if err != nil || cfg.TpsWindowSeconds != DefaultTpsWindowSeconds {
		t.Fatalf("default tps-window-seconds=%d err=%v", cfg.TpsWindowSeconds, err)
	}
	for n := MinTpsWindowSeconds; n <= MaxTpsWindowSeconds; n++ {
		cfg.TpsWindowSeconds = n
		if err := cfg.Validate(); err != nil {
			t.Errorf("tps-window-seconds %d rejected: %v", n, err)
		}
	}
	for _, n := range []int{0, MaxTpsWindowSeconds + 1, -1} {
		cfg.TpsWindowSeconds = n
		if err := cfg.Validate(); err == nil {
			t.Errorf("tps-window-seconds %d accepted", n)
		}
	}
	t.Setenv("WE_TPS_WINDOW_SECONDS", "12")
	cfg, err = Load("")
	if err != nil || cfg.TpsWindowSeconds != 12 {
		t.Fatalf("env tps-window-seconds=%d err=%v", cfg.TpsWindowSeconds, err)
	}
}

func Test_UIStatusTimeoutConfigValidation(t *testing.T) {
	t.Setenv("WE_UI_STATUS_TIMEOUT_SECONDS", "")
	cfg := Default()
	if cfg.UI.StatusTimeoutSeconds != DefaultUIStatusTimeoutSeconds {
		t.Fatalf("default ui.status-timeout-seconds=%d", cfg.UI.StatusTimeoutSeconds)
	}
	for _, n := range []int{MinUIStatusTimeoutSeconds, DefaultUIStatusTimeoutSeconds, MaxUIStatusTimeoutSeconds} {
		cfg.UI.StatusTimeoutSeconds = n
		if err := cfg.Validate(); err != nil {
			t.Errorf("ui.status-timeout-seconds %d rejected: %v", n, err)
		}
	}
	for _, n := range []int{-1, MaxUIStatusTimeoutSeconds + 1} {
		cfg.UI.StatusTimeoutSeconds = n
		if err := cfg.Validate(); err == nil {
			t.Errorf("ui.status-timeout-seconds %d accepted", n)
		}
	}
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_UI_STATUS_TIMEOUT_SECONDS", "12")
	loaded, err := Load("")
	if err != nil || loaded.UI.StatusTimeoutSeconds != 12 {
		t.Fatalf("env ui.status-timeout-seconds=%d err=%v", loaded.UI.StatusTimeoutSeconds, err)
	}
}

func Test_DoubleEscapeActionConfigValidation(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg, err := Load("")
	if err != nil || cfg.DoubleEscapeAction != "tree" {
		t.Fatalf("default double-escape=%q err=%v", cfg.DoubleEscapeAction, err)
	}
	for _, action := range []string{"tree", "fork", "none"} {
		cfg.DoubleEscapeAction = action
		if err := cfg.Validate(); err != nil {
			t.Errorf("action %q rejected: %v", action, err)
		}
	}
	cfg.DoubleEscapeAction = "bogus"
	if err := cfg.Validate(); err == nil {
		t.Fatal("invalid double-escape-action accepted")
	}
}

func TestLoadWorkspaceProjectOverlayTrustAndNarrowing(t *testing.T) {
	agent := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	userPath := filepath.Join(agent, "config.yaml")
	user := Default()
	user.Theme = "dark"
	user.MaxTokens = 1000
	user.PermissionMode = "full-access"
	if err := Save(userPath, user, false); err != nil {
		t.Fatalf("save user: %v", err)
	}
	projDir := filepath.Join(ws, ".we")
	if err := os.MkdirAll(projDir, 0o755); err != nil {
		t.Fatal(err)
	}
	proj := "theme: gost\nmax-tokens: 2000\npermission-mode: ask\nredaction:\n  policy: send\n"
	if err := os.WriteFile(filepath.Join(projDir, "config.yaml"), []byte(proj), 0o644); err != nil {
		t.Fatal(err)
	}
	models := "default-model: proj/m1\nproviders:\n  proj:\n    api: openai-completions\n    base-url: http://127.0.0.1:1\n    models:\n      m1: {}\n"
	if err := os.WriteFile(filepath.Join(projDir, "models.yaml"), []byte(models), 0o644); err != nil {
		t.Fatal(err)
	}
	// Untrusted: project files are ignored.
	cfg, err := LoadWorkspace("", ws, false)
	if err != nil {
		t.Fatalf("untrusted load: %v", err)
	}
	if cfg.Theme != "dark" || cfg.MaxTokens != 1000 || cfg.PermissionMode != "full-access" || cfg.DefaultModel != "" {
		t.Errorf("untrusted config = %+v", cfg)
	}
	// Trusted: non-security settings apply, permission mode narrows, redaction
	// cannot be disabled by the project.
	cfg, err = LoadWorkspace("", ws, true)
	if err != nil {
		t.Fatalf("trusted load: %v", err)
	}
	if cfg.Theme != "gost" || cfg.MaxTokens != 2000 || cfg.PermissionMode != "ask" || cfg.Redaction.EffectivePolicy() != RedactionPolicyAsk || cfg.DefaultModel != "proj/m1" {
		t.Errorf("trusted config = %+v", cfg)
	}
	// Project cannot escalate a stricter user permission mode.
	user.PermissionMode = "chat"
	if err := Save(userPath, user, false); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(projDir, "config.yaml"), []byte("permission-mode: full-access\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadWorkspace("", ws, true)
	if err != nil {
		t.Fatalf("escalation load: %v", err)
	}
	if cfg.PermissionMode != "chat" {
		t.Errorf("project escalated permission mode to %q", cfg.PermissionMode)
	}
	// Environment has priority over project settings.
	t.Setenv("WE_THEME", "nord")
	if err := os.WriteFile(filepath.Join(projDir, "config.yaml"), []byte("theme: gost\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfg, err = LoadWorkspace("", ws, true)
	if err != nil {
		t.Fatalf("env load: %v", err)
	}
	if cfg.Theme != "nord" {
		t.Errorf("env theme = %q, want nord", cfg.Theme)
	}
}

func Test_IndexConfigDefaultsValidationAndRoundTrip(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	cfg := Default()
	if cfg.Index.QuotaMB != DefaultIndexQuotaMB || len(cfg.Index.Priority) != 0 || len(cfg.Index.Disabled) != 0 {
		t.Fatalf("default index config = %+v", cfg.Index)
	}
	for _, n := range []int{MinIndexQuotaMB, DefaultIndexQuotaMB, MaxIndexQuotaMB} {
		cfg.Index.QuotaMB = n
		if err := cfg.Validate(); err != nil {
			t.Errorf("index.quota-mb %d rejected: %v", n, err)
		}
	}
	for _, n := range []int{0, -1, MaxIndexQuotaMB + 1} {
		cfg.Index.QuotaMB = n
		if err := cfg.Validate(); err == nil {
			t.Errorf("index.quota-mb %d accepted", n)
		}
	}
	cfg = Default()
	cfg.Index.Priority = []string{"idx-a", "idx-b"}
	cfg.Index.Disabled = []string{"idx-c"}
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid index provider lists rejected: %v", err)
	}
	for _, id := range []string{"", "Idx", "1a", "a_b", "a b", strings.Repeat("a", 65)} {
		bad := Default()
		bad.Index.Priority = []string{id}
		if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "index.priority") {
			t.Errorf("invalid priority id %q err = %v", id, err)
		}
		bad = Default()
		bad.Index.Disabled = []string{id}
		if err := bad.Validate(); err == nil || !strings.Contains(err.Error(), "index.disabled") {
			t.Errorf("invalid disabled id %q err = %v", id, err)
		}
	}
	dup := Default()
	dup.Index.Priority = []string{"idx-a", "idx-a"}
	if err := dup.Validate(); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Errorf("duplicate priority err = %v", err)
	}
	overlap := Default()
	overlap.Index.Priority = []string{"idx-a"}
	overlap.Index.Disabled = []string{"idx-a"}
	if err := overlap.Validate(); err == nil || !strings.Contains(err.Error(), "index.priority") {
		t.Errorf("overlap priority/disabled err = %v", err)
	}
	many := Default()
	for i := 0; i <= MaxIndexProviderList; i++ {
		many.Index.Priority = append(many.Index.Priority, "idx-"+strconv.Itoa(i))
	}
	if err := many.Validate(); err == nil || !strings.Contains(err.Error(), "at most") {
		t.Errorf("provider list cap err = %v", err)
	}

	cfg = Default()
	cfg.Index = IndexConfig{QuotaMB: 32, Priority: []string{"idx-b", "idx-a"}, Disabled: []string{"idx-c"}}
	ypath := filepath.Join(dir, "config.yaml")
	if err := Save(ypath, cfg, false); err != nil {
		t.Fatalf("Save YAML: %v", err)
	}
	loaded, err := LoadFile(ypath)
	if err != nil || loaded.Index.QuotaMB != 32 || strings.Join(loaded.Index.Priority, ",") != "idx-b,idx-a" || strings.Join(loaded.Index.Disabled, ",") != "idx-c" {
		t.Fatalf("YAML round-trip index = %+v err=%v", loaded.Index, err)
	}
	jpath := filepath.Join(dir, "config.json")
	data, err := Render(cfg, "json", true)
	if err != nil {
		t.Fatalf("Render JSON: %v", err)
	}
	if !strings.Contains(string(data), `"quota-mb": 32`) || !strings.Contains(string(data), `"priority"`) {
		t.Fatalf("JSON render missing index keys: %s", data)
	}
	if err := os.WriteFile(jpath, data, 0o600); err != nil {
		t.Fatal(err)
	}
	loadedJSON, err := LoadFile(jpath)
	if err != nil || loadedJSON.Index.QuotaMB != 32 || strings.Join(loadedJSON.Index.Disabled, ",") != "idx-c" {
		t.Fatalf("JSON round-trip index = %+v err=%v", loadedJSON.Index, err)
	}

	if got := CanonicalConfigKey("index.quotaMb"); got != "index.quota-mb" {
		t.Errorf("CanonicalConfigKey(index.quotaMb) = %q", got)
	}
	if got := CanonicalConfigKey("config:index.quotaMb"); got != "config:index.quota-mb" {
		t.Errorf("CanonicalConfigKey(config:index.quotaMb) = %q", got)
	}
	bogus := writeTestConfig(t, dir, "bogus.yaml", "index:\n  bogus: 1\n")
	loaded, err = LoadFile(bogus)
	if err != nil || len(loaded.Warnings) != 1 || !strings.Contains(loaded.Warnings[0], "index.bogus") {
		t.Fatalf("unknown index key warnings = %v err=%v", loaded.Warnings, err)
	}
}
