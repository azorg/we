// File: "policy_test.go"

package redact

import (
	"strings"
	"testing"
)

func TestPolicyCandidatesAndExemptions(t *testing.T) {
	ws := t.TempDir()
	e := New(Options{
		Enabled:   true,
		Policy:    PolicyAsk,
		Workspace: ws,
		Tags:      map[string]string{"tag-value": "CUSTOM"},
	})
	input := strings.Join([]string{
		"workspace: " + ws + "/internal/main.go",
		"public: https://yandex.ru/pogoda/moscow",
		"domain: sub.example.com",
		"email: alice@example.com",
		"secret: sk-ant-abcdefghijklmnop1234567890",
		"secret-url: https://example.com/path?token=abc",
		"home: /home/alice/.ssh/id_rsa",
		"explicit: #hide[my-login]",
		"tag: tag-value",
	}, "\n")
	// Explicit masking handles markers/tags only and leaves auto candidates.
	explicit := e.MaskExplicitForProvider(input)
	if strings.Contains(explicit, "my-login") || strings.Contains(explicit, "tag-value") {
		t.Fatalf("explicit values not masked: %q", explicit)
	}
	if !strings.Contains(explicit, "alice@example.com") {
		t.Fatalf("explicit masking touched automatic candidate: %q", explicit)
	}
	cands := e.ScanCandidates(explicit)
	kinds := map[string]bool{}
	for _, c := range cands {
		kinds[c.Kind] = true
		if c.Value == "my-login" || c.Value == "tag-value" {
			t.Errorf("explicit value reported as candidate: %+v", c)
		}
	}
	for _, want := range []string{"EMAIL", "SECRET", "URL", "PATH"} {
		if !kinds[want] {
			t.Errorf("missing candidate kind %s in %+v", want, cands)
		}
	}
	for _, c := range cands {
		if strings.Contains(c.Value, ws+"/internal/main.go") {
			t.Errorf("workspace path reported as candidate: %+v", c)
		}
		if c.Value == "https://yandex.ru/pogoda/moscow" || c.Value == "sub.example.com" {
			t.Errorf("public URL/domain reported as candidate: %+v", c)
		}
	}
	masked := e.MaskCandidates(explicit)
	for _, raw := range []string{"alice@example.com", "sk-ant-abcdefghijklmnop1234567890", "https://example.com/path?token=abc", "/home/alice/.ssh/id_rsa"} {
		if strings.Contains(masked, raw) {
			t.Errorf("masked text still contains %q: %q", raw, masked)
		}
	}
	for _, keep := range []string{ws + "/internal/main.go", "https://yandex.ru/pogoda/moscow", "sub.example.com"} {
		if !strings.Contains(masked, keep) {
			t.Errorf("operational context %q was masked: %q", keep, masked)
		}
	}
	want := strings.Replace(input, "#hide[my-login]", "my-login", 1)
	if got := e.Unmask(masked); got != want {
		t.Errorf("Unmask(MaskCandidates) != expected:\n got: %q\nwant: %q", got, want)
	}
}

func TestPolicySessionStateAndDecisions(t *testing.T) {
	e := NewDefault()
	if e.EffectivePolicy() != PolicyAsk {
		t.Fatalf("default policy = %q, want ask", e.EffectivePolicy())
	}
	if e.SessionPolicy() != "" {
		t.Fatalf("initial session policy = %q", e.SessionPolicy())
	}
	e.SetSessionPolicy(PolicyMask)
	if e.EffectivePolicy() != PolicyMask || e.SessionPolicy() != PolicyMask {
		t.Fatalf("session policy = %q/%q", e.EffectivePolicy(), e.SessionPolicy())
	}
	e.SetSessionPolicy("")
	if e.EffectivePolicy() != PolicyAsk {
		t.Fatalf("cleared session policy = %q", e.EffectivePolicy())
	}
	e.SetPolicy(PolicySend)
	if e.EffectivePolicy() != PolicySend {
		t.Fatalf("base policy = %q", e.EffectivePolicy())
	}
	e.RememberDecision("alice@example.com", "mask")
	if got := e.Decision("alice@example.com"); got != "mask" {
		t.Fatalf("remembered decision = %q", got)
	}
	e.RememberDecision("bob@example.com", "send")
	if got := e.Decision("bob@example.com"); got != "send" {
		t.Fatalf("remembered send = %q", got)
	}
}

// EOF: "policy_test.go"
