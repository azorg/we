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
