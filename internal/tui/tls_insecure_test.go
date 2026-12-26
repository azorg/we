// File: "tls_insecure_test.go"

package tui

import (
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
)

func TestTUIWizardTLSInsecurePromptsDefaultsAndSave(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc := &config.Service{Dir: agentDir}
	if _, err := svc.Wizard(config.WizardOptions{
		Provider: "gw", API: "openai-completions", BaseURL: "https://gw.example/v1", Model: "m1",
		ProviderTLSInsecureSet: true, ProviderTLSInsecure: true,
		TLSInsecureSet: true, TLSInsecure: true,
		SetDefault: true,
	}); err != nil {
		t.Fatal(err)
	}
	cfg, err := config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	s := &session{cfg: cfg, mode: core.PermissionChat, modelRef: "gw/m1", opts: Options{WorkDir: ws}}
	s.startWizard()
	for key, want := range map[string]string{
		"provider-tls-insecure": "Provider TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [true]:",
		"tls-insecure":          "Model TLS insecure (true|false; disable certificate verification for a self-signed gateway; default false) [true]:",
	} {
		st, idx := wizardStepByKey(s.wizardSteps, key)
		if idx < 0 {
			t.Fatalf("wizard step %s missing", key)
		}
		if st.Prompt != want {
			t.Errorf("%s prompt = %q, want %q", key, st.Prompt, want)
		}
		if wizardStepIsSecret(key) {
			t.Errorf("%s must not be a secret step", key)
		}
	}
	if isSensitiveConfigPath("models:providers.gw.tls-insecure") || isSensitiveConfigPath("models:providers.gw.models.m1.tls-insecure") {
		t.Errorf("tls-insecure config paths must not be sensitive")
	}
	// Enter-only edit preserves the opt-in flags.
	for i := 0; i < 30 && s.wizard; i++ {
		s.handleWizardInput("")
	}
	if s.wizard {
		t.Fatal("wizard did not finish on Enter-only update")
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if !cfg.Providers["gw"].TLSInsecure || !cfg.Providers["gw"].Models["m1"].TLSInsecure {
		t.Fatalf("Enter-only edit cleared tls-insecure: %+v", cfg.Providers["gw"])
	}
	// Explicit false clears both flags through the wizard.
	s = &session{cfg: cfg, mode: core.PermissionChat, modelRef: "gw/m1", opts: Options{WorkDir: ws}}
	s.startWizard()
	for i := 0; i < 30 && s.wizard; i++ {
		step, ok := s.wizardSteps[s.wizardStep], s.wizardStep < len(s.wizardSteps)
		if ok && (step.Key == "provider-tls-insecure" || step.Key == "tls-insecure") {
			s.handleWizardInput("false")
			continue
		}
		s.handleWizardInput("")
	}
	if s.wizard {
		t.Fatal("wizard did not finish after clearing tls-insecure")
	}
	cfg, err = config.Load("")
	if err != nil {
		t.Fatal(err)
	}
	if cfg.Providers["gw"].TLSInsecure || cfg.Providers["gw"].Models["m1"].TLSInsecure {
		t.Fatalf("wizard did not clear tls-insecure: %+v", cfg.Providers["gw"])
	}
	// The wizard echo reports the answered value.
	if echo := wizardEcho("P:", "tls-insecure", "true"); !strings.Contains(echo, "true") {
		t.Errorf("wizardEcho tls-insecure = %q", echo)
	}
}

// EOF: "tls_insecure_test.go"
