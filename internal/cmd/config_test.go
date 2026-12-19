// File: "config_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_Main_ConfigFlagsZeroConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "--genconf"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "provider: opencode-go") {
		t.Fatalf("--genconf: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "--mkconf"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("--mkconf: code=%d err=%q", code, errOut.String())
	}
	path := filepath.Join(dir, "config.yaml")
	if _, err := os.Stat(path); err != nil {
		t.Fatalf("config not created: %v", err)
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "--showconf"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "provider: opencode-go") {
		t.Fatalf("--showconf: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "--updateconf", "--backup"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("--updateconf: code=%d err=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "--reset"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "removed:") {
		t.Fatalf("--reset: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Errorf("config still exists after --reset")
	}
}

func Test_Main_ConfigAndAuthCommands(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	path := filepath.Join(dir, "config.json")
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "config", "init", "--format", "json", "--path", path}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("config init: code=%d err=%q", code, errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "config", "validate", "--path", path}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "config: ok") {
		t.Fatalf("config validate: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "auth", "set", "--provider", "opencode-go", "--api-key-stdin"}, IO{Stdin: strings.NewReader("test-key\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("auth set: code=%d err=%q", code, errOut.String())
	}
	if strings.Contains(out.String(), "test-key") {
		t.Errorf("auth set leaked key in output: %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "auth", "status"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "stored: yes") || strings.Contains(out.String(), "test-key") {
		t.Fatalf("auth status: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "auth", "logout"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("auth logout: code=%d err=%q", code, errOut.String())
	}
}

// EOF: "config_test.go"

func Test_Main_ConfigGetSetUnsetAndTheme(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "config", "get", "theme")
	if code != 0 || strings.TrimSpace(out) != "dark" {
		t.Fatalf("get theme: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "theme", "gost")
	if code != 0 || !strings.Contains(out, "theme: gost") {
		t.Fatalf("set theme: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "theme")
	if code != 0 || strings.TrimSpace(out) != "gost" {
		t.Errorf("get theme after set = %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "theme", "list")
	if code != 0 || !strings.Contains(out, "cyberpunk") || !strings.Contains(out, "gost") {
		t.Errorf("theme list = %q err=%q", out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "theme", "show")
	if code != 0 || strings.TrimSpace(out) != "gost" {
		t.Errorf("theme show = %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "theme", "set", "nord")
	if code != 0 || !strings.Contains(out, "theme: nord") {
		t.Fatalf("theme set subcommand: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "theme", "bogus")
	if code != 1 || !strings.Contains(errOut, "unknown theme") {
		t.Errorf("bad theme: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "set", "permission-mode", "accept-edits")
	if code != 0 || !strings.Contains(out, "permission-mode: accept-edits") {
		t.Errorf("set permission-mode = %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "permission-mode")
	if code != 0 || strings.TrimSpace(out) != "accept-edits" {
		t.Errorf("get permission-mode = %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "redaction.enabled", "false")
	if code != 0 || !strings.Contains(errOut, "warning") {
		t.Errorf("set redaction false: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "redaction.enabled")
	if code != 0 || strings.TrimSpace(out) != "false" {
		t.Errorf("get redaction.enabled = %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "unset", "theme")
	if code != 0 || !strings.Contains(out, "reset: theme") {
		t.Errorf("unset theme = %q", out)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "theme")
	if code != 0 || strings.TrimSpace(out) != "dark" {
		t.Errorf("theme after unset = %q", out)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "get", "bogus")
	if code != 2 || !strings.Contains(errOut, "unknown key") {
		t.Errorf("get bogus: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "max-tokens", "nope")
	if code != 1 || !strings.Contains(errOut, "integer") {
		t.Errorf("set max-tokens nope: code=%d err=%q", code, errOut)
	}
}
