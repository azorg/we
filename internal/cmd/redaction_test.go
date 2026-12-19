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

// EOF: "redaction_test.go"
