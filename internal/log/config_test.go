// File: "config_test.go"

package log

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/xlog"
)

func writeFile(t *testing.T, dir, name, content string) {
	t.Helper()
	if err := os.WriteFile(filepath.Join(dir, name), []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func TestNativeCoreConfigAndSeparatePolicy(t *testing.T) {
	for _, tc := range []struct{ name, body string }{
		{"logger.yaml", "level: trace\ncolor-off: false\nrotate: {max-size: 3, compress: false}\n"},
		{"logger.json", `{"level":"trace","color-off":false,"rotate":{"max-size":3,"compress":false}}`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, tc.name, tc.body)
			writeFile(t, dir, "logger-policy.json", `{"rotation":{"max-total-mb":42},"extensions":{"overrides":{"beep":{"enabled":false}}}}`)
			cfg, colorSet, legacy, err := LoadCoreConfig(dir, xlog.DefaultConfig())
			if err != nil || legacy != nil || !colorSet || cfg.ColorOff || cfg.Level != "trace" || !cfg.Rotate.Enable || cfg.Rotate.MaxSize != 3 || cfg.Rotate.Compress {
				t.Fatalf("core: %+v, explicit color=%v, legacy=%v, err=%v", cfg, colorSet, legacy != nil, err)
			}
			policy, found, err := LoadConfig(dir)
			if err != nil || !found || policy.ResolveExtension("beep", "", "").Enabled {
				t.Fatalf("policy: found=%v, err=%v", found, err)
			}
			if budget, err := DiskBudget(dir, nil); err != nil || budget != 42 {
				t.Fatalf("budget: %d, err=%v", budget, err)
			}
		})
	}
}

func TestLoadConfig(t *testing.T) {
	dir := t.TempDir()
	if _, found, err := LoadConfig(dir); err != nil || found {
		t.Fatalf("empty dir: found=%v err=%v", found, err)
	}
	yamlCfg := `core:
  stderr: warn
  file: {enabled: true, level: flood, format: json}
rotation: {max-size-mb: 20, max-age-days: 7, max-backups: 3, max-total-mb: 50}
extensions:
  defaults: {level: info, format: logfmt}
  overrides:
    webhook: {level: debug, format: json, rotation: {max-size-mb: 5, max-total-mb: 500}}
    beep: {enabled: false}
`
	writeFile(t, dir, "logger.yaml", yamlCfg)
	cfg, found, err := LoadConfig(dir)
	if err != nil || !found {
		t.Fatalf("load yaml: found=%v err=%v", found, err)
	}
	core := cfg.ResolveCore()
	if core.StderrLevel != "warn" || !core.FileEnabled || core.FileLevel != "flood" || core.FileFormat != "json" {
		t.Fatalf("core = %+v", core)
	}
	if core.Rotation.MaxSizeMB != 20 || core.Rotation.MaxAgeDays != 7 || core.Rotation.MaxBackups != 3 || core.Rotation.MaxTotalMB != 50 {
		t.Fatalf("core rotation = %+v", core.Rotation)
	}
	webhook := cfg.ResolveExtension("webhook", "warn", "logfmt")
	if !webhook.Enabled || webhook.Level != "debug" || webhook.Format != "json" || webhook.Rotation.MaxSizeMB != 5 || webhook.Rotation.MaxAgeDays != 7 || webhook.Rotation.MaxTotalMB != 50 {
		t.Fatalf("webhook = %+v", webhook)
	}
	beep := cfg.ResolveExtension("beep", "", "")
	if beep.Enabled {
		t.Fatalf("beep should be disabled: %+v", beep)
	}
	// Manifest hint applies before user defaults: defaults level=info overrides hint warn.
	hinted := cfg.ResolveExtension("other", "warn", "json")
	if hinted.Level != "info" || hinted.Format != "logfmt" {
		t.Fatalf("defaults did not override hint: %+v", hinted)
	}
	// Without user defaults the manifest hint applies; debug hint is rejected.
	noDefaults := cfg
	noDefaults.Extensions.Defaults = ExtensionConfig{}
	if got := noDefaults.ResolveExtension("other", "warn", "json"); got.Level != "warn" || got.Format != "json" {
		t.Fatalf("hint not applied: %+v", got)
	}
	if got := noDefaults.ResolveExtension("other", "debug", "xml"); got.Level != "info" || got.Format != "logfmt" {
		t.Fatalf("unsafe hint accepted: %+v", got)
	}

	// JSON variant.
	dir2 := t.TempDir()
	writeFile(t, dir2, "logger.json", `{"core":{"stderr":"error","file":{"enabled":true}},"extensions":{"overrides":{"x":{"level":"trace"}}}}`)
	cfg2, found, err := LoadConfig(dir2)
	if err != nil || !found {
		t.Fatalf("load json: found=%v err=%v", found, err)
	}
	if core2 := cfg2.ResolveCore(); core2.StderrLevel != "error" || !core2.FileEnabled || core2.FileLevel != "info" || core2.FileFormat != "logfmt" {
		t.Fatalf("json core = %+v", core2)
	}
	if got := cfg2.ResolveExtension("x", "", ""); got.Level != "trace" || got.Rotation.MaxSizeMB != DefaultRotateMaxSize {
		t.Fatalf("json ext = %+v", got)
	}
}

func TestLoadConfigRejectsInvalid(t *testing.T) {
	cases := map[string]string{
		"unknown key":    "core:\n  stderr: warn\n  unknown: 1\n",
		"bad stderr":     "core: {stderr: verbose}\n",
		"bad level":      "core: {file: {level: verbose}}\n",
		"bad format":     "extensions: {defaults: {format: xml}}\n",
		"negative rot":   "rotation: {max-size-mb: -1}\n",
		"negative total": "rotation: {max-total-mb: -1}\n",
		"bad override":   "extensions: {overrides: {Bad: {level: debug}}}\n",
		"bad ext format": "extensions: {overrides: {x: {format: yaml}}}\n",
		"not map":        "- a\n- b\n",
	}
	for name, body := range cases {
		t.Run(name, func(t *testing.T) {
			dir := t.TempDir()
			writeFile(t, dir, "logger.yaml", body)
			if _, _, err := LoadConfig(dir); err == nil {
				t.Fatalf("accepted invalid config: %s", body)
			}
		})
	}
	dir := t.TempDir()
	writeFile(t, dir, "logger.json", `{"core":{"stderr":"warn"},"core":{"stderr":"error"}}`)
	if _, _, err := LoadConfig(dir); err == nil || !strings.Contains(err.Error(), "duplicate") {
		t.Fatalf("duplicate JSON key: %v", err)
	}
	dir = t.TempDir()
	writeFile(t, dir, "logger.yaml", "core: {stderr: warn}\n")
	writeFile(t, dir, "logger.json", `{"core":{"stderr":"error"}}`)
	if _, _, err := LoadConfig(dir); err == nil {
		t.Fatal("accepted ambiguous logger.yaml+logger.json")
	}
	dir = t.TempDir()
	if err := os.Symlink(filepath.Join(dir, "missing"), filepath.Join(dir, "logger.yaml")); err != nil {
		t.Skip(err)
	}
	if _, _, err := LoadConfig(dir); err == nil {
		t.Fatal("accepted symlink logger.yaml")
	}
}

// EOF: "config_test.go"
