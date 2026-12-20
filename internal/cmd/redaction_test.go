// File: "redaction_test.go"

package cmd

import (
	"encoding/json"
	"strings"
	"testing"
)

func Test_Main_RedactionStatusPreviewToggle(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "redaction: enabled") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com at /home/alice/project/file.txt")
	if code != 0 || strings.Contains(out, "alice@example.com") || strings.Contains(out, "/home/alice/project") || !strings.Contains(out, "__WE_") {
		t.Fatalf("preview text: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "--json", "mail alice@example.com")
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
	code, out, errOut = runMainWithIO(t, "", "redaction", "off")
	if code != 0 || !strings.Contains(out, "redaction: disabled") || !strings.Contains(errOut, "warning") {
		t.Fatalf("off: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "alice@example.com")
	if code != 0 || !strings.Contains(out, "alice@example.com") {
		t.Errorf("preview while disabled = %q err=%q", out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "on")
	if code != 0 || !strings.Contains(out, "redaction: enabled") {
		t.Errorf("on: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "redaction", "preview")
	if code != 2 || !strings.Contains(errOut, "text is required") {
		t.Errorf("preview empty: code=%d err=%q", code, errOut)
	}
}

func Test_Main_RedactionMarkersStyleAndEscaping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "style: placeholder") || !strings.Contains(out, "markers: enabled prefix=\"#hide[\"") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "use #hide[my-login] and #hide[+7 (926) 123-45-67]")
	if code != 0 || strings.Contains(out, "my-login") || strings.Contains(out, "+7 (926) 123-45-67") {
		t.Fatalf("marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", `literal \#hide[my-login]`)
	if code != 0 || !strings.Contains(out, "#hide[my-login]") || strings.Contains(out, `\#hide`) {
		t.Fatalf("escaped marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "markers")
	if code != 0 || !strings.Contains(out, "prefix: #hide[") || !strings.Contains(out, "close: ]") {
		t.Fatalf("markers show: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "markers", "prefix", "#[")
	if code != 0 || !strings.Contains(out, "prefix: #[") || !strings.Contains(errOut, "Rust") {
		t.Fatalf("markers prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "#[my-login]")
	if code != 0 || strings.Contains(out, "my-login") {
		t.Fatalf("custom marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "markers", "off")
	if code != 0 || !strings.Contains(out, "markers: disabled") {
		t.Fatalf("markers off: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "#[my-login]")
	if code != 0 || !strings.Contains(out, "#[my-login]") {
		t.Fatalf("disabled marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "markers", "on")
	if code != 0 || !strings.Contains(out, "markers: enabled") {
		t.Fatalf("markers on: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "style", "surrogate")
	if code != 0 || !strings.Contains(out, "redaction.style: surrogate") {
		t.Fatalf("style surrogate: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code != 0 || !strings.Contains(out, "redacted-") || strings.Contains(out, "alice@example.com") {
		t.Fatalf("surrogate preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "style", "placeholder")
	if code != 0 || !strings.Contains(out, "redaction.style: placeholder") {
		t.Fatalf("style placeholder: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "redaction", "style", "bogus")
	if code != 2 || !strings.Contains(errOut, "placeholder or surrogate") {
		t.Fatalf("style bogus: code=%d err=%q", code, errOut)
	}
}

// EOF: "redaction_test.go"
