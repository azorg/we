// File: "redaction_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestConfigRedactionStatusPreviewAndLeaves(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "redaction: enabled") {
		t.Fatalf("status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com at /home/alice/project/file.txt")
	if code != 0 || strings.Contains(out, "alice@example.com") || strings.Contains(out, "/home/alice/project") || !strings.Contains(out, "@") || !strings.Contains(out, "/redacted-") {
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
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.policy", "send")
	if code != 0 || !strings.Contains(out, "send") || !strings.Contains(errOut, "warning") {
		t.Fatalf("policy send leaf: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "alice@example.com")
	if code != 0 || !strings.Contains(out, "alice@example.com") {
		t.Errorf("preview under policy send = %q err=%q", out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.policy", "ask")
	if code != 0 || !strings.Contains(out, "ask") {
		t.Errorf("policy ask leaf: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "redaction", "preview")
	if code != 2 || !strings.Contains(errOut, "text is required") {
		t.Errorf("preview empty: code=%d err=%q", code, errOut)
	}
	// Removed mutating sub-operations and the old `we config redaction ...`
	// spelling return a hint and do not execute (ADR-0034).
	code, _, errOut = runMainWithIO(t, "", "redaction", "off")
	if code != 2 || !strings.Contains(errOut, "unknown operation") || strings.Contains(errOut, "config config") {
		t.Errorf("redaction off: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "redaction", "status")
	if code != 2 || !strings.Contains(errOut, "we redaction") {
		t.Errorf("we config redaction status: code=%d err=%q", code, errOut)
	}
}

func TestConfigBranchImplicitRemovedHint(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	// Removed `we config <branch>` spellings (ADR-0034) return a hint and do
	// not execute; the canonical spelling is the top-level command.
	for _, tc := range []struct {
		args []string
		want string
	}{
		{[]string{"config", "models"}, "we models"},
		{[]string{"config", "models", "list"}, "we models"},
		{[]string{"config", "keys", "list"}, "we keys"},
		{[]string{"config", "permissions", "list"}, "we permissions"},
		{[]string{"config", "trust", "status"}, "we trust"},
		{[]string{"config", "auth", "status"}, "we auth"},
		{[]string{"config", "mcp", "list"}, "we mcp"},
		{[]string{"config", "redaction", "status"}, "we redaction"},
		{[]string{"config", "config"}, "we config"},
	} {
		code, out, errOut := runMainWithIO(t, "", tc.args...)
		if code != 2 || out != "" || !strings.Contains(errOut, tc.want) || !strings.Contains(errOut, "removed") {
			t.Errorf("we %s: code=%d out=%q err=%q want %q", strings.Join(tc.args, " "), code, out, errOut, tc.want)
		}
	}
	// Positive canonical forms.
	code, out, errOut := runMainWithIO(t, "", "config", "show")
	if code != 0 || !strings.Contains(out, "theme:") {
		t.Fatalf("we config show: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "validate")
	if code != 0 || !strings.Contains(out, "config: ok") {
		t.Fatalf("we config validate: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "reload")
	if code != 0 || strings.TrimSpace(out) == "" {
		t.Fatalf("we config reload: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "redaction: enabled") {
		t.Fatalf("we redaction status: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code != 0 || strings.Contains(out, "alice@example.com") || !strings.Contains(out, "@") {
		t.Fatalf("we redaction preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "models", "list")
	if code != 0 {
		t.Fatalf("we models list: code=%d out=%q err=%q", code, out, errOut)
	}
	// Non-TTY usage names the canonical operations only.
	code, _, errOut = runMainWithIO(t, "", "models")
	if code != 2 || !strings.Contains(errOut, "requires a TTY") {
		t.Errorf("we models non-tty: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "redaction")
	if code != 2 || !strings.Contains(errOut, "status|policy|reset|preview") || strings.Contains(errOut, "config config") {
		t.Errorf("we redaction usage: code=%d err=%q", code, errOut)
	}
}

func TestRedactionTemplatesCommandDumpsLoadableLibrary(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "templates")
	if code != 0 || errOut != "" {
		t.Fatalf("redaction templates: code=%d err=%q", code, errOut)
	}
	if !strings.Contains(out, "version: 1") || !strings.Contains(out, "templates:") || !strings.Contains(out, "- id: \"email\"") {
		head := out
		if len(head) > 200 {
			head = head[:200]
		}
		t.Fatalf("templates output is not the YAML library: %q", head)
	}
	path := filepath.Join(dir, "templates.yaml")
	if err := os.WriteFile(path, []byte(out), 0o600); err != nil {
		t.Fatal(err)
	}
	cfgPath := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(cfgPath, []byte("redaction:\n  libraries:\n    - "+path+"\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code != 0 || !strings.Contains(out, "@") || strings.Contains(out, "alice@example.com") {
		t.Fatalf("preview with external library: code=%d out=%q err=%q", code, out, errOut)
	}
	// A broken external library is reported, not silently ignored.
	if err := os.WriteFile(path, []byte("templates:\n  - id: bad\n    kind: SECRET\n    pattern: '('\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, _, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code == 0 || !strings.Contains(errOut, "redaction") {
		t.Fatalf("broken library must be reported: code=%d err=%q", code, errOut)
	}
}

func TestConfigRedactionMarkersStyleAndEscaping(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "status")
	if code != 0 || !strings.Contains(out, "style: surrogate") || !strings.Contains(out, "markers: enabled prefix=\"#hide[\"") {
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
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.markers.prefix", "#[")
	if code != 0 || !strings.Contains(out, "#[") || !strings.Contains(errOut, "Rust") {
		t.Fatalf("markers prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "#[my-login]")
	if code != 0 || strings.Contains(out, "my-login") {
		t.Fatalf("custom marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.markers.enabled", "false")
	if code != 0 || !strings.Contains(out, "false") {
		t.Fatalf("markers disable: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "#[my-login]")
	if code != 0 || !strings.Contains(out, "#[my-login]") {
		t.Fatalf("disabled marker preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.markers.enabled", "true")
	if code != 0 {
		t.Fatalf("markers enable: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.style", "surrogate")
	if code != 0 || !strings.Contains(out, "surrogate") {
		t.Fatalf("style surrogate: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "mail alice@example.com")
	if code != 0 || !strings.Contains(out, ".invalid") || strings.Contains(out, "alice@example.com") {
		t.Fatalf("surrogate preview: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "redaction.style", "placeholder")
	if code != 0 || !strings.Contains(out, "placeholder") {
		t.Fatalf("style placeholder: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "redaction.style", "bogus")
	if code == 0 || !strings.Contains(errOut, "placeholder, surrogate") {
		t.Fatalf("style bogus: code=%d err=%q", code, errOut)
	}
}

// TestRedactionTreeInteractive covers the redaction.yaml tree (W-REQ-02,
// D-130 5.2): bare "we redaction" opens the tree on a TTY, Enter on the
// workspace policy leaf applies a value and Enter on an operation runs it.
func TestRedactionTreeInteractive(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	t.Chdir(ws)

	var out, errOut bytes.Buffer
	// Root: operations then the projects section; typing filters to it, then
	// Enter descends into the workspace and the policy leaf.
	kr := &scriptConfigKeys{keys: []string{"p", "r", "o", "j", "enter", "enter", "enter", "tab", "tab", "enter", "ctrl+c"}}
	code := runRedactionTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, kr)
	if code != 0 {
		t.Fatalf("redaction tree: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	text := out.String()
	if !strings.Contains(text, "Redaction  [redaction]") {
		t.Fatalf("redaction tree root missing: %q", text)
	}
	got, err := config.ProjectRedactionPolicy(dir, ws)
	if err != nil || got != "mask" {
		t.Fatalf("tree policy = %q err=%v, want mask", got, err)
	}
	if !strings.Contains(text, "applied: redaction:projects."+ws+".policy") {
		t.Errorf("tree apply output missing: %q", text)
	}

	// Enter on the status operation runs the command operation.
	out.Reset()
	errOut.Reset()
	kr = &scriptConfigKeys{keys: []string{"s", "t", "a", "t", "enter", "enter", "ctrl+c"}}
	if code := runRedactionTreeWithKeys(IO{Stdout: &out, Stderr: &errOut}, kr); code != 0 {
		t.Fatalf("redaction status operation: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if !strings.Contains(out.String(), "redaction: enabled") {
		t.Errorf("tree status operation output = %q", out.String())
	}
}

func TestRedactionPreviewAsIsMarker(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "redaction", "preview",
		"keep #as-is[alice@example.com] and bob@example.com")
	if code != 0 {
		t.Fatalf("preview as-is: code=%d out=%q err=%q", code, out, errOut)
	}
	if !strings.Contains(out, "keep alice@example.com and ") || strings.Contains(out, "#as-is[") || strings.Contains(out, "bob@example.com") {
		t.Fatalf("preview as-is output = %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", `literal \#as-is[alice@example.com]`)
	if code != 0 || strings.Contains(out, "alice@example.com") || !strings.Contains(out, `#as-is[`) || strings.Contains(out, `\#as-is`) {
		t.Fatalf("preview escaped as-is: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut = runMainWithIO(t, "", "config", "redaction.markers.enabled", "false"); code != 0 {
		t.Fatalf("disable markers: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "#as-is[alice@example.com]")
	if code != 0 || !strings.Contains(out, "#as-is[") || strings.Contains(out, "alice@example.com") {
		t.Fatalf("preview disabled markers: code=%d out=%q err=%q", code, out, errOut)
	}
}

func TestRedactionPreviewCustomAsIsPrefix(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "redaction.markers.as-is-prefix", "#keep[")
	if code != 0 || !strings.Contains(out, "config:redaction.markers.as-is-prefix: #keep[") {
		t.Fatalf("set as-is prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "keep #keep[alice@example.com] and hide bob@example.com")
	if code != 0 || !strings.Contains(out, "keep alice@example.com and hide ") || strings.Contains(out, "#keep[") || strings.Contains(out, "bob@example.com") {
		t.Fatalf("preview custom as-is: code=%d out=%q err=%q", code, out, errOut)
	}
	if code, out, errOut = runMainWithIO(t, "", "config", "unset", "redaction.markers.as-is-prefix"); code != 0 || !strings.Contains(out, "reset: config:redaction.markers.as-is-prefix") {
		t.Fatalf("unset as-is prefix: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "redaction", "preview", "keep #keep[alice@example.com]")
	if code != 0 || strings.Contains(out, "alice@example.com") {
		t.Fatalf("preview after unset: code=%d out=%q err=%q", code, out, errOut)
	}
}

// EOF: "redaction_test.go"
