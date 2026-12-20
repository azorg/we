// File: "redaction_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestConfigRedactionStatusPreviewAndLeaves(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "config", "redaction", "status")
	if code != 0 || !strings.Contains(out, "redaction: enabled") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "mail alice@example.com at /home/alice/project/file.txt")
	if code != 0 || strings.Contains(out, "alice@example.com") || strings.Contains(out, "/home/alice/project") || !strings.Contains(out, "__WE_") {
		t.Fatalf("preview text: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "--json", "mail alice@example.com")
	if code != 0 {
		t.Fatalf("preview json: code=%d err=%q", code, errOut)
	}
	var payload struct {
		Enabled  bool   `json:"enabled"`
		Masked   string `json:"masked"`
		Entities []struct {
			Type  string `json:"type"`
			Token string `json:"token"`
		} `json:"entities"`
	}
	if err := json.Unmarshal([]byte(out), &payload); err != nil || !payload.Enabled || strings.Contains(payload.Masked, "alice@example.com") {
		t.Errorf("preview json = %q err=%v", out, err)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.disable", "true")
	if code != 0 || !strings.Contains(out, "true") || !strings.Contains(errOut, "warning") {
		t.Fatalf("disable leaf: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "alice@example.com")
	if code != 0 || !strings.Contains(out, "alice@example.com") {
		t.Errorf("preview while disabled = %q err=%q", out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.disable", "false")
	if code != 0 || !strings.Contains(out, "false") {
		t.Errorf("enable leaf: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview")
	if code != 2 || !strings.Contains(errOut, "text is required") {
		t.Errorf("preview empty: code=%d err=%q", code, errOut)
	}
	// Old top-level and mutating redaction operations are rejected with hints.
	code, _, errOut = runMainWithIO(t, "", "redaction", "status")
	if code != 2 || !strings.Contains(errOut, "we config config redaction") {
		t.Errorf("top-level redaction status: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "config", "redaction", "off")
	if code != 2 || !strings.Contains(errOut, "config:redaction") {
		t.Errorf("redaction off branch: code=%d err=%q", code, errOut)
	}
}

func TestConfigRedactionMarkersStyleAndEscaping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "config", "redaction", "status")
	if code != 0 || !strings.Contains(out, "style: placeholder") || !strings.Contains(out, "markers: enabled prefix=\"#hide[\"") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "use #hide[my-login] and #hide[+7 (926) 123-45-67]")
	if code != 0 || strings.Contains(out, "my-login") || strings.Contains(out, "+7 (926) 123-45-67") {
		t.Fatalf("marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", `literal \#hide[my-login]`)
	if code != 0 || !strings.Contains(out, "#hide[my-login]") || strings.Contains(out, `\#hide`) {
		t.Fatalf("escaped marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.markers.prefix", "#[")
	if code != 0 || !strings.Contains(out, "#[") || !strings.Contains(errOut, "Rust") {
		t.Fatalf("markers prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "#[my-login]")
	if code != 0 || strings.Contains(out, "my-login") {
		t.Fatalf("custom marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.markers.enabled", "false")
	if code != 0 || !strings.Contains(out, "false") {
		t.Fatalf("markers disable: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "#[my-login]")
	if code != 0 || !strings.Contains(out, "#[my-login]") {
		t.Fatalf("disabled marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.markers.enabled", "true")
	if code != 0 {
		t.Fatalf("markers enable: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.style", "surrogate")
	if code != 0 || !strings.Contains(out, "surrogate") {
		t.Fatalf("style surrogate: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "config", "redaction", "preview", "mail alice@example.com")
	if code != 0 || !strings.Contains(out, "redacted-") || strings.Contains(out, "alice@example.com") {
		t.Fatalf("surrogate preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.style", "placeholder")
	if code != 0 || !strings.Contains(out, "placeholder") {
		t.Fatalf("style placeholder: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "config:redaction.style", "bogus")
	if code == 0 || !strings.Contains(errOut, "placeholder, surrogate") {
		t.Fatalf("style bogus: code=%d err=%q", code, errOut)
	}
}

// EOF: "redaction_test.go"
