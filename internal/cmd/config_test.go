// File: "config_test.go"

package cmd

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
)

func Test_Main_ConfigFlagsZeroConfig(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	var out, errOut bytes.Buffer
	code := Main([]string{"we", "--genconf"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || strings.Contains(out.String(), "opencode-go") || strings.Contains(out.String(), "deepseek") {
		t.Fatalf("--genconf must not hardcode provider/model: code=%d out=%q err=%q", code, out.String(), errOut.String())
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
	if code != 0 || strings.Contains(out.String(), "opencode-go") || strings.Contains(out.String(), "deepseek") {
		t.Fatalf("--showconf must not hardcode provider/model: code=%d out=%q err=%q", code, out.String(), errOut.String())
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
	code = Main([]string{"we", "auth", "set", "--provider", "anthropic", "--api-key-stdin"}, IO{Stdin: strings.NewReader("test-key\n"), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("auth set: code=%d err=%q", code, errOut.String())
	}
	if strings.Contains(out.String(), "test-key") {
		t.Errorf("auth set leaked key in output: %q", out.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "auth", "status", "--provider", "anthropic"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 || !strings.Contains(out.String(), "stored: yes") || strings.Contains(out.String(), "test-key") {
		t.Fatalf("auth status: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	out.Reset()
	errOut.Reset()
	code = Main([]string{"we", "auth", "logout", "--provider", "anthropic"}, IO{Stdout: &out, Stderr: &errOut})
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
	code, out, errOut = runMainWithIO(t, "", "config", "set", "fullscreen-scrollbar", "hidden")
	if code != 0 || !strings.Contains(out, "hidden") {
		t.Fatalf("set scrollbar: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "fullscreen-scrollbar")
	if code != 0 || strings.TrimSpace(out) != "hidden" {
		t.Errorf("get scrollbar = %q", out)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "fullscreen-scrollbar", "bogus")
	if code != 1 || !strings.Contains(errOut, "must be auto") {
		t.Errorf("set bad scrollbar: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "unset", "fullscreen-scrollbar")
	if code != 0 || !strings.Contains(out, "reset: fullscreen-scrollbar") {
		t.Errorf("unset scrollbar = %q", out)
	}
	code, out, errOut = runMainWithIO(t, "", "config", "set", "double-escape-action", "fork")
	if code != 0 || !strings.Contains(out, "fork") {
		t.Fatalf("set double-escape: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "get", "double-escape-action")
	if code != 0 || strings.TrimSpace(out) != "fork" {
		t.Errorf("get double-escape = %q", out)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "set", "double-escape-action", "bogus")
	if code != 1 || !strings.Contains(errOut, "must be tree") {
		t.Errorf("set bad double-escape: code=%d err=%q", code, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "config", "unset", "double-escape-action")
	if code != 0 || !strings.Contains(out, "reset: double-escape-action") {
		t.Errorf("unset double-escape = %q", out)
	}
}

func Test_Main_ConfigEdit(t *testing.T) {
	dir := t.TempDir()
	scripts := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("VISUAL", "")
	code, _, errOut := runMainWithIO(t, "", "config", "edit")
	if code != 1 || !strings.Contains(errOut, "not found") {
		t.Fatalf("edit missing: code=%d err=%q", code, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "config", "init")
	if code != 0 {
		t.Fatalf("init: code=%d err=%q", code, errOut)
	}
	good := filepath.Join(scripts, "good-editor.sh")
	if err := os.WriteFile(good, []byte("#!/bin/sh\nprintf 'theme: gost\\nmax-tokens: 2048\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", good)
	code, out, errOut := runMainWithIO(t, "", "config", "edit")
	if code != 0 || !strings.Contains(out, "config valid:") {
		t.Fatalf("edit good: code=%d out=%q err=%q", code, out, errOut)
	}
	cfg, err := config.LoadFile(filepath.Join(dir, "config.yaml"))
	if err != nil || cfg.Theme != "gost" || cfg.MaxTokens != 2048 {
		t.Fatalf("edited config = %+v err=%v", cfg, err)
	}
	bad := filepath.Join(scripts, "bad-editor.sh")
	if err := os.WriteFile(bad, []byte("#!/bin/sh\nprintf 'permission-mode: bogus\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", bad)
	code, _, errOut = runMainWithIO(t, "", "config", "edit")
	if code != 1 || !strings.Contains(errOut, "validation failed") {
		t.Fatalf("edit invalid: code=%d err=%q", code, errOut)
	}
	custom := filepath.Join(dir, "custom.yaml")
	if err := os.WriteFile(custom, []byte("theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(good, []byte("#!/bin/sh\nprintf 'theme: nord\\n' > \"$1\"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	t.Setenv("EDITOR", good)
	code, out, errOut = runMainWithIO(t, "", "config", "edit", "--path", custom)
	if code != 0 || !strings.Contains(out, custom) {
		t.Fatalf("edit custom: code=%d out=%q err=%q", code, out, errOut)
	}
	if cfg, err := config.LoadFile(custom); err != nil || cfg.Theme != "nord" {
		t.Fatalf("custom config = %+v err=%v", cfg, err)
	}
}
