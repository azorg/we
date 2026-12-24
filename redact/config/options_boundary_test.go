// File: "options_boundary_test.go"

package redactcfg_test

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
	redactcfg "github.com/azorg/we/redact/config"
)

func TestOptionsMapsDefaultsAndConfiguredValues(t *testing.T) {
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	wantDefaults := redact.Options{
		Enabled: true,
		Policy:  redact.PolicyAsk,
		Markers: &redact.Markers{
			Enabled:    config.DefaultRedactionMarkersEnabled,
			Prefix:     config.DefaultRedactionMarkerPrefix,
			AsIsPrefix: config.DefaultRedactionMarkerAsIsPrefix,
			Close:      config.DefaultRedactionMarkerClose,
			Escape:     config.DefaultRedactionMarkerEscape,
		},
	}
	if got := redactcfg.Options(config.Config{}); !reflect.DeepEqual(got, wantDefaults) {
		t.Fatalf("default options = %#v (markers %+v), want %#v (markers %+v)", got, got.Markers, wantDefaults, wantDefaults.Markers)
	}

	enabled := false
	baseLibrary := filepath.Join(agentDir, "redaction-templates.yaml")
	if err := os.WriteFile(baseLibrary, []byte("version: 1\ntemplates: []\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	cfg := config.Config{Redaction: config.RedactionConfig{
		Policy:         " MASK ",
		Entities:       []string{"EMAIL", "PHONE"},
		Allowlist:      []string{"keep@example.test"},
		Tags:           map[string]string{"sample": "CUSTOM"},
		Markers:        &config.RedactionMarkersConfig{Enabled: &enabled, Prefix: "<<", AsIsPrefix: "[[", Close: ">>", Escape: "!"},
		Style:          "placeholder",
		Libraries:      []string{"team.yaml", "local.yaml"},
		Dictionaries:   map[string][]string{"labels": {"alpha", "beta"}},
		SurrogateGuard: "reject",
	}}
	want := redact.Options{
		Enabled:         true,
		Entities:        []string{"EMAIL", "PHONE"},
		Allowlist:       []string{"keep@example.test"},
		Tags:            map[string]string{"sample": "CUSTOM"},
		Markers:         &redact.Markers{Enabled: false, Prefix: "<<", AsIsPrefix: "[[", Close: ">>", Escape: "!"},
		Style:           "placeholder",
		Policy:          redact.PolicyMask,
		Libraries:       []string{baseLibrary, "team.yaml", "local.yaml"},
		Dictionaries:    map[string][]string{"labels": {"alpha", "beta"}},
		DisableEmbedded: true,
		SurrogateGuard:  "reject",
	}
	if got := redactcfg.Options(cfg); !reflect.DeepEqual(got, want) {
		t.Fatalf("configured options = %#v (markers %+v), want %#v (markers %+v)", got, got.Markers, want, want.Markers)
	}
}

func TestOptionsForWorkspaceUsesOnlyMatchingPolicyOverride(t *testing.T) {
	agentDir, workspace, other := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Config{Redaction: config.RedactionConfig{Policy: "send", Style: "placeholder"}}
	if err := config.SetProjectRedactionPolicy(agentDir, workspace, "mask"); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, dir string
		policy    redact.Policy
	}{
		{"matching", workspace, redact.PolicyMask},
		{"unrelated", other, redact.PolicySend},
		{"no workspace", "", redact.PolicySend},
	} {
		t.Run(tc.name, func(t *testing.T) {
			want := redactcfg.Options(cfg)
			want.Workspace, want.Policy = tc.dir, tc.policy
			if got := redactcfg.OptionsForWorkspace(cfg, tc.dir); !reflect.DeepEqual(got, want) {
				t.Fatalf("workspace options = %#v, want %#v", got, want)
			}
			if cfg.Redaction.Policy != "send" {
				t.Fatalf("base policy changed to %q", cfg.Redaction.Policy)
			}
		})
	}
}

// EOF: "options_boundary_test.go"
