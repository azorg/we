// File: "config_models_remove_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

func TestModelsRemoveBoundaries(t *testing.T) {
	for _, tc := range []struct {
		name     string
		args     []string
		code     int
		stdout   string
		stderr   string
		provider bool
		model    bool
	}{
		{name: "surplus positional arguments", args: []string{"remove", "other", "spare", "extra"}, code: 2, stderr: "we models remove <provider> [model]"},
		{name: "model flag without provider", args: []string{"remove", "--model", "spare"}, code: 1, stderr: "--provider is required"},
		{name: "unknown model", args: []string{"remove", "other", "unknown"}, code: 1, stderr: `unknown model "unknown" in provider "other"`},
		{name: "protected default model", args: []string{"remove", "--provider", "primary", "--model", "main"}, code: 1, stderr: `cannot remove model "primary/main": it is the default model`},
		{name: "protected default provider", args: []string{"remove", "primary"}, code: 1, stderr: `cannot remove provider "primary": it is the default model provider`},
		{name: "unknown provider", args: []string{"remove", "unknown"}, code: 1, stderr: `unknown provider "unknown"`},
		{name: "flag model", args: []string{"remove", "--provider", "other", "--model", "spare"}, stdout: "model removed: other/spare\n", model: true},
		{name: "flag provider", args: []string{"remove", "--provider", "other"}, stdout: "provider removed: other\n", provider: true},
		{name: "positional model", args: []string{"remove", "other", "spare"}, stdout: "model removed: other/spare\n", model: true},
		{name: "positional provider", args: []string{"remove", "other"}, stdout: "provider removed: other\n", provider: true},
		{name: "nested model", args: []string{"model", "remove", "other", "spare"}, stdout: "model removed: other/spare\n", model: true},
		{name: "nested provider", args: []string{"provider", "remove", "other"}, stdout: "provider removed: other\n", provider: true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			t.Setenv("WE_AGENT_DIR", dir)
			t.Chdir(t.TempDir())
			path := filepath.Join(dir, "config.yaml")
			cfg := config.Default()
			cfg.DefaultModel = "primary/main"
			cfg.Providers = map[string]config.Provider{
				"primary": {API: llm.APIOllama, BaseURL: "http://127.0.0.1:1", Models: map[string]config.Model{"main": {}}},
				"other":   {API: llm.APIOllama, BaseURL: "http://127.0.0.1:2", Models: map[string]config.Model{"spare": {}, "keep": {}}},
			}
			if err := config.Save(path, cfg, false); err != nil {
				t.Fatal(err)
			}
			modelsPath := config.ModelsPathFor(path)
			before, err := os.ReadFile(modelsPath)
			if err != nil {
				t.Fatal(err)
			}

			settingsBefore, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}

			code, out, errOut := runMain(t, append([]string{"models"}, tc.args...)...)
			if code != tc.code || out != tc.stdout || (tc.stderr == "" && errOut != "") || !strings.Contains(errOut, tc.stderr) {
				t.Fatalf("remove: exit=%d stdout=%q stderr=%q; want exit=%d stdout=%q stderr containing %q", code, out, errOut, tc.code, tc.stdout, tc.stderr)
			}
			settingsAfter, err := os.ReadFile(path)
			if err != nil {
				t.Fatal(err)
			}
			if !bytes.Equal(settingsAfter, settingsBefore) {
				t.Fatalf("removal changed %s", path)
			}
			if tc.code != 0 {
				after, err := os.ReadFile(modelsPath)
				if err != nil {
					t.Fatal(err)
				}
				if !bytes.Equal(after, before) {
					t.Fatalf("failed removal changed %s", modelsPath)
				}
				return
			}
			got, err := loadConfigForCLI(path)
			if err != nil {
				t.Fatal(err)
			}
			if _, ok := got.Providers["primary"].Models["main"]; !ok || got.DefaultModel != "primary/main" {
				t.Fatalf("remove changed the default model: default=%q models=%v", got.DefaultModel, got.Providers["primary"].Models)
			}
			other, exists := got.Providers["other"]
			if exists == tc.provider {
				t.Fatalf("other provider exists=%t, want %t", exists, !tc.provider)
			}
			if tc.model {
				_, removed := other.Models["spare"]
				_, kept := other.Models["keep"]
				if removed || !kept {
					t.Fatalf("other models after removing spare = %v, want only keep", other.Models)
				}
			}
		})
	}
}

// EOF: "config_models_remove_test.go"
