// File: "provider_resume_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestProviderResumeWireForms(t *testing.T) {
	for _, tt := range []struct {
		name, input string
		ok          bool
	}{
		{"defaults.yaml", "provider-auto-resume: {disable: true, delay: 0, max-delay: '0s'}", true},
		{"valid.json", `{"provider-auto-resume":{"delay":"1.5m","max-delay":"0"}}`, true},
		{"merge.yaml", "strict-config: true\nprovider-auto-resume: {<<: &a {delay: &d 0}, max-delay: *d}", true},
		{"alias.yaml", "provider-auto-resume: {delay: &d -0, max-delay: *d}", false},
		{"badmerge.yaml", "provider-auto-resume: {<<: &a {delay: 0x0}}", false},
		{"float.yaml", "provider-auto-resume: {delay: 0.0}", false},
		{"space.yaml", "provider-auto-resume: {delay: ' 1m'}", false},
		{"null.yaml", "provider-auto-resume:", false},
		{"null-bool.yaml", "provider-auto-resume: {disable: null}", false},
		{"unknown.yaml", "provider-auto-resume: {delya: 0}", false},
		{"overflow.yaml", "provider-auto-resume: {delay: 99999999999h}", false},
		{"exp.json", `{"provider-auto-resume":{"delay":0e0}}`, false},
		{"duplicate.json", `{"provider-auto-resume":{"delay":null,"delay":"1m"}}`, false},
		{"duplicate-section.json", "{\"provider-auto-resume\":null,\"provider-auto-resume\":{}}", false},
		{"order.json", `{"provider-auto-resume":{"delay":"6m"}}`, false},
	} {
		t.Run(tt.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), tt.name)
			if err := os.WriteFile(path, []byte(tt.input), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := LoadWorkspace(path, "", false)
			if (err == nil) != tt.ok {
				t.Fatalf("load error=%v want success=%v", err, tt.ok)
			}
			if !tt.ok {
				return
			}
			d, cap := cfg.ProviderAutoResume.Delays()
			if cap != 5*time.Minute || d < time.Minute {
				t.Fatalf("delays=%v/%v", d, cap)
			}
			for _, comments := range []bool{false, true} {
				if err := SaveSettings(path, cfg, !comments); err != nil {
					t.Fatal(err)
				}
				data, err := os.ReadFile(path)
				if err != nil || !strings.Contains(string(data), "5m0s") {
					t.Fatalf("serialized duration missing: %v", err)
				}
				if _, err = LoadWorkspace(path, "", false); err != nil {
					t.Fatal(err)
				}
			}
		})
	}
}

func TestProviderResumeProjectAndAtomicReset(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	workspace := t.TempDir()
	proj := filepath.Join(workspace, ".we", "config.yaml")
	if err := os.MkdirAll(filepath.Dir(proj), 0700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(proj, []byte("provider-auto-resume: {disable: true}"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspace(path, workspace, true); err == nil {
		t.Fatal("trusted overlay admitted user-only setting")
	}
	if _, err := LoadWorkspace(path, workspace, false); err != nil {
		t.Fatal(err)
	}
	// An unrelated project edit must not materialize user-only defaults.
	if err := os.Remove(proj); err != nil {
		t.Fatal(err)
	}
	projectSource := NewMenuSource(&Service{Path: proj})
	projectSource.Workspace = workspace
	if err := projectSource.Set("config:provider-auto-resume.disable", "true"); err == nil || !strings.Contains(err.Error(), "user-only") {
		t.Fatalf("creating project config with user-only policy: %v", err)
	}
	if entries, err := os.ReadDir(filepath.Dir(proj)); err != nil || len(entries) != 0 {
		t.Fatalf("rejected creation touched project directory: %v, %v", entries, err)
	}
	if err := projectSource.Set("config:theme", "gost"); err != nil {
		t.Fatal(err)
	}
	if _, err := LoadWorkspace(path, workspace, true); err != nil {
		t.Fatalf("ordinary project edit introduced user-only config: %v", err)
	}

	source := NewMenuSource(&Service{Path: path})
	if err := source.Set("config:provider-auto-resume.delay", "1s"); err != nil {
		t.Fatal(err)
	}
	if err := source.Set("config:provider-auto-resume.max-delay", "2s"); err != nil {
		t.Fatal(err)
	}
	old, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if err := source.Unset("config:provider-auto-resume.delay"); err == nil {
		t.Fatal("reset would invert range")
	}
	if err := source.Set("config:provider-auto-resume.delay", " 2s"); err == nil {
		t.Fatal("whitespace accepted")
	}
	got, err := os.ReadFile(path)
	if err != nil || string(old) != string(got) {
		t.Fatalf("invalid edit wrote config: %v", err)
	}
}

// EOF: "provider_resume_test.go"
