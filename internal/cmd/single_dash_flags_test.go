// File: "single_dash_flags_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

// TestCLISessionExportSingleDashHTML checks the cited export flag spelling.
func TestCLISessionExportSingleDashHTML(t *testing.T) {
	dir := t.TempDir()
	store := session.NewFileStore(dir)
	sess := &session.Session{
		Header:   session.Header{ID: "cli-html", Cwd: "/tmp", Model: "m1"},
		Messages: []llm.Message{{Role: "user", Content: "hello"}},
	}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "session", "export", "--session-dir", dir, "-html", "cli-html")
	if code != 0 || errOut != "" || !strings.Contains(out, "<!DOCTYPE html>") {
		t.Fatalf("session export -html: code=%d err=%q out=%q", code, errOut, out[:min(200, len(out))])
	}
}

// TestHandbookSingleDashFlags checks handbook options with one dash.
func TestHandbookSingleDashFlags(t *testing.T) {
	code, out, errOut := runHandbook(t, "-lang", "en", "-json", "-limit", "2")
	if code != 0 || errOut != "" {
		t.Fatalf("handbook -json: code=%d err=%q", code, errOut)
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) == 0 {
		t.Fatalf("handbook -json output = %q err=%v", out, err)
	}
	code, out, errOut = runHandbook(t, "-lang", "en", "-json", "-limit", "2", "search", "model")
	if code != 0 || errOut != "" {
		t.Fatalf("handbook -limit search: code=%d err=%q", code, errOut)
	}
	entries = nil
	if err := json.Unmarshal([]byte(out), &entries); err != nil || len(entries) > 2 {
		t.Fatalf("handbook -limit search output = %q err=%v", out, err)
	}
	code, out, errOut = runHandbook(t, "-lang", "en", "-format", "txt", "overview")
	if code != 0 || errOut != "" || out == "" {
		t.Fatalf("handbook -format: code=%d err=%q", code, errOut)
	}
}

// TestConfigSingleDashFlags covers top-level config flags and helpers.
func TestConfigSingleDashFlags(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	code, out, errOut := runMainWithIO(t, "", "-genconf")
	if code != 0 || errOut != "" || out == "" {
		t.Fatalf("-genconf: code=%d err=%q out=%q", code, errOut, out)
	}
	target := filepath.Join(t.TempDir(), "config.yaml")
	code, out, errOut = runMainWithIO(t, "", "-genconf-yaml="+target, "-no-comments")
	if code != 0 || errOut != "" || !strings.Contains(out, "config template written: "+target) {
		t.Fatalf("-genconf-yaml: code=%d err=%q out=%q", code, errOut, out)
	}
	if _, err := os.Stat(target); err != nil {
		t.Fatalf("-genconf-yaml target: %v", err)
	}

	rest, path, noComments, err := extractCommonConfigFlags([]string{"-path", "cfg.yaml", "-no-comments", "show"})
	if err != nil || path != "cfg.yaml" || !noComments || len(rest) != 1 || rest[0] != "show" {
		t.Fatalf("extractCommonConfigFlags = %v %q %v %v", rest, path, noComments, err)
	}
	rest, flags, err := extractMCPScopeFlags([]string{"-scope", "project", "-project=/ws", "list"})
	if err != nil || flags.scope != "project" || flags.project != "/ws" || len(rest) != 1 || rest[0] != "list" {
		t.Fatalf("extractMCPScopeFlags = %v %+v %v", rest, flags, err)
	}
	if code, _, errOut := runMainWithIO(t, "", "-agent-dir", t.TempDir(), "keys", "-defaults"); code != 0 || errOut != "" {
		t.Fatalf("keys -defaults: code=%d err=%q", code, errOut)
	}
	var outBuf, errBuf bytes.Buffer
	if code := runConfigModelsBranch(context.Background(), IO{Stdout: &outBuf, Stderr: &errBuf}, []string{"-interactive", "extra"}, "", false); code != 2 || !strings.Contains(errBuf.String(), "cannot be combined") {
		t.Fatalf("models -interactive: code=%d err=%q", code, errBuf.String())
	}
}

// TestGlobalSingleDashFlags checks global flags and the priv-guard toggle.
func TestGlobalSingleDashFlags(t *testing.T) {
	if matched, off, err := parseGlobalPrivGuard("-priv-guard-off"); !matched || !off || err != nil {
		t.Fatalf("parseGlobalPrivGuard -priv-guard-off = %v %v %v", matched, off, err)
	}
	if matched, off, err := parseGlobalPrivGuard("-priv-guard-off=false"); !matched || off || err != nil {
		t.Fatalf("parseGlobalPrivGuard -priv-guard-off=false = %v %v %v", matched, off, err)
	}
	if matched, _, err := parseGlobalPrivGuard("-priv-guard-off=oops"); !matched || err == nil {
		t.Fatalf("parseGlobalPrivGuard invalid = %v %v", matched, err)
	}
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("WE_LOG_LEVEL", "")
	code, out, errOut := runMainWithIO(t, "", "-offline", "-log-level", "warn", "version")
	if code != 0 || errOut != "" || !strings.HasPrefix(out, "we ") {
		t.Fatalf("global single-dash flags: code=%d err=%q out=%q", code, errOut, out)
	}
	if os.Getenv("WE_OFFLINE") != "1" || os.Getenv("WE_LOG_LEVEL") != "warn" {
		t.Fatalf("global env = WE_OFFLINE=%q WE_LOG_LEVEL=%q", os.Getenv("WE_OFFLINE"), os.Getenv("WE_LOG_LEVEL"))
	}
	if code, out, errOut := runMainWithIO(t, "", "-version"); code != 0 || errOut != "" || !strings.HasPrefix(out, "we ") {
		t.Fatalf("-version: code=%d err=%q out=%q", code, errOut, out)
	}
}

// TestExtSettingsSingleDashUnset checks /ext config option parsing.
func TestExtSettingsSingleDashUnset(t *testing.T) {
	home := t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, home)
	writeExtFiles(t, filepath.Join(home, "ext"), "demo", settingsFixture, `error("must not run")`)
	if _, err := extensionSettings([]string{"demo", "flag", "true"}); err != nil {
		t.Fatal(err)
	}
	out, err := extensionSettings([]string{"demo", "-unset", "flag"})
	if err != nil || out != "false" {
		t.Fatalf("extensionSettings -unset = %q, %v", out, err)
	}
}

// TestExtensionFlagsSingleDashLongName checks extension flag extraction.
func TestExtensionFlagsSingleDashLongName(t *testing.T) {
	fs := flag.NewFlagSet("test", flag.ContinueOnError)
	fs.Bool("auto", false, "")
	remaining, deferred, err := extractExtensionFlags(fs, []string{"-demo-flag", "-demo-value=hello"}, false)
	if err != nil || len(remaining) != 0 || len(deferred) != 2 {
		t.Fatalf("extractExtensionFlags = %v %+v %v", remaining, deferred, err)
	}
	if deferred[0].Name != "--demo-flag" || deferred[1].Name != "--demo-value" || deferred[1].Raw != "hello" || !deferred[1].HasEq {
		t.Fatalf("deferred = %+v", deferred)
	}
	if _, _, err := extractExtensionFlags(fs, []string{"-x"}, false); err == nil {
		t.Fatal("unknown single-dash short flag accepted")
	}
}

// EOF: "single_dash_flags_test.go"
