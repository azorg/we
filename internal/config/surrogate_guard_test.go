// File: "surrogate_guard_test.go"

package config

import (
	"strings"
	"testing"
)

func TestRedactionSurrogateGuardValidation(t *testing.T) {
	for _, value := range []string{"", "off", "warn", "reject"} {
		cfg := Default()
		cfg.Redaction.SurrogateGuard = value
		if err := cfg.Validate(); err != nil {
			t.Errorf("surrogate-guard %q rejected: %v", value, err)
		}
	}
	cfg := Default()
	cfg.Redaction.SurrogateGuard = "bogus"
	if err := cfg.Validate(); err == nil || !strings.Contains(err.Error(), "redaction.surrogate-guard") {
		t.Errorf("bogus surrogate-guard accepted: %v", err)
	}
}
