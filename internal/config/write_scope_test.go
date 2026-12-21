// File: "write_scope_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestWizardDoesNotTouchConfigYAML(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	minimal := []byte("theme: dark\n")
	if err := os.WriteFile(path, minimal, 0o640); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Dir: dir}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "local", API: "ollama", BaseURL: "http://127.0.0.1:1",
		Model: "m1", SetDefault: true,
	}); err != nil {
		t.Fatalf("Wizard: %v", err)
	}
	got, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(got) != string(minimal) {
		t.Fatalf("wizard modified config.yaml:\n%s", got)
	}
	if _, err := os.Stat(ModelsPathFor(path)); err != nil {
		t.Fatalf("models file missing: %v", err)
	}

	empty := t.TempDir()
	svcEmpty := &Service{Dir: empty}
	if _, err := svcEmpty.Wizard(WizardOptions{
		Provider: "local", API: "ollama", BaseURL: "http://127.0.0.1:1",
		Model: "m1", SetDefault: true,
	}); err != nil {
		t.Fatalf("Wizard empty dir: %v", err)
	}
	if _, err := os.Stat(filepath.Join(empty, "config.yaml")); !os.IsNotExist(err) {
		t.Fatalf("wizard created config.yaml in empty dir (err=%v)", err)
	}
	if _, err := os.Stat(filepath.Join(empty, "models.yaml")); err != nil {
		t.Fatalf("models.yaml missing in empty dir: %v", err)
	}
}

func TestUpdateWritesOnlyChangedFileScope(t *testing.T) {
	dir := t.TempDir()
	configPath := filepath.Join(dir, "config.yaml")
	modelsPath := filepath.Join(dir, "models.yaml")
	if err := os.WriteFile(configPath, []byte("theme: dark\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(modelsPath, []byte(
		"default-model: local/m1\nproviders:\n  local:\n    api: ollama\n    models:\n      m1: {}\n",
	), 0o640); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Dir: dir}
	cfgBefore, err := os.ReadFile(configPath)
	if err != nil {
		t.Fatal(err)
	}
	modelsBefore, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}

	if _, err := svc.Update(func(c *Config) error {
		return c.AddModel("local", "m2", Model{Name: "M2"})
	}); err != nil {
		t.Fatalf("model update: %v", err)
	}
	cfgAfterModel, _ := os.ReadFile(configPath)
	if string(cfgAfterModel) != string(cfgBefore) {
		t.Fatalf("model update touched config.yaml:\n%s", cfgAfterModel)
	}
	modelsAfterModel, _ := os.ReadFile(modelsPath)
	if string(modelsAfterModel) == string(modelsBefore) || !strings.Contains(string(modelsAfterModel), "m2:") {
		t.Fatalf("model update did not rewrite models.yaml:\n%s", modelsAfterModel)
	}

	if _, err := svc.Update(func(c *Config) error {
		c.Theme = "pi"
		return nil
	}); err != nil {
		t.Fatalf("settings update: %v", err)
	}
	modelsAfterSettings, _ := os.ReadFile(modelsPath)
	if string(modelsAfterSettings) != string(modelsAfterModel) {
		t.Fatalf("settings update touched models.yaml:\n%s", modelsAfterSettings)
	}
	cfgAfterSettings, _ := os.ReadFile(configPath)
	if !strings.Contains(string(cfgAfterSettings), "theme: pi") {
		t.Fatalf("settings update did not rewrite config.yaml:\n%s", cfgAfterSettings)
	}
}

func TestSaveModelsAndSettingsTargets(t *testing.T) {
	dirModels := t.TempDir()
	pathModels := filepath.Join(dirModels, "config.yaml")
	if err := SaveModels(pathModels, Default(), false); err != nil {
		t.Fatalf("SaveModels: %v", err)
	}
	if _, err := os.Stat(ModelsPathFor(pathModels)); err != nil {
		t.Fatalf("SaveModels did not create models file: %v", err)
	}
	if _, err := os.Stat(pathModels); !os.IsNotExist(err) {
		t.Fatalf("SaveModels created config.yaml (err=%v)", err)
	}

	dirSettings := t.TempDir()
	pathSettings := filepath.Join(dirSettings, "config.yaml")
	if err := SaveSettings(pathSettings, Default(), false); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	if _, err := os.Stat(pathSettings); err != nil {
		t.Fatalf("SaveSettings did not create config.yaml: %v", err)
	}
	if _, err := os.Stat(ModelsPathFor(pathSettings)); !os.IsNotExist(err) {
		t.Fatalf("SaveSettings created models.yaml (err=%v)", err)
	}
}

func TestSettingsUpdateDoesNotRewriteModelsYAML(t *testing.T) {
	dir := t.TempDir()
	svc := &Service{Dir: dir}
	if _, err := svc.Wizard(WizardOptions{
		Provider: "local", API: "ollama", BaseURL: "http://127.0.0.1:1",
		Model: "m1", SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	modelsPath := ModelsPathFor(filepath.Join(dir, "config.yaml"))
	before, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Update(func(c *Config) error { c.Theme = "dark"; return nil }); err != nil {
		t.Fatal(err)
	}
	after, err := os.ReadFile(modelsPath)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatalf("settings update modified models.yaml:\n%s", after)
	}
}

func TestSettingsSaveStripsLegacyModelKeys(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	legacy := "provider: anthropic-messages\nmodel: claude-test\nbase-url: https://example.invalid\npermission-mode: ask\ntheme: dark\n"
	if err := os.WriteFile(path, []byte(legacy), 0o640); err != nil {
		t.Fatal(err)
	}
	svc := &Service{Dir: dir}
	if _, err := svc.Update(func(c *Config) error { c.Theme = "light"; return nil }); err != nil {
		t.Fatalf("settings update: %v", err)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	text := "\n" + string(raw)
	for _, key := range []string{"provider:", "model:", "base-url:"} {
		if strings.Contains(text, "\n"+key) {
			t.Errorf("config.yaml still contains legacy key %q after settings save:\n%s", key, raw)
		}
	}
	if !strings.Contains(string(raw), "theme: light") {
		t.Errorf("config.yaml missing updated theme:\n%s", raw)
	}
	if _, err := os.Stat(ModelsPathFor(path)); !os.IsNotExist(err) {
		t.Errorf("settings update created models.yaml (err=%v)", err)
	}
}

// EOF: "write_scope_test.go"
