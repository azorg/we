// File: "single_dash_flags_test.go"

package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	sessionpkg "github.com/azorg/we/internal/session"
)

// TestSessionTransferSingleDashHTMLFlag is the regression for the export bug:
// the -html flag must be parsed as a flag, not as an output file argument.
func TestSessionTransferSingleDashHTMLFlag(t *testing.T) {
	s := setupTestSession(t)
	s.store = sessionpkg.NewFileStore(t.TempDir())
	s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "dash-export"}}
	defaultHTML := filepath.Join(s.opts.WorkDir, "dash-export.html")
	if got := s.handleExport([]string{"-html"}); got != "session exported (html): "+defaultHTML {
		t.Fatalf("-html export = %q, want %q", got, "session exported (html): "+defaultHTML)
	}
	if raw, err := os.ReadFile(defaultHTML); err != nil || !strings.Contains(string(raw), "<!DOCTYPE html>") {
		t.Fatalf("-html export file = %q, err=%v", raw, err)
	}
	if _, err := os.Stat(filepath.Join(s.opts.WorkDir, "-html")); !os.IsNotExist(err) {
		t.Fatalf("-html was treated as a file path (stat err=%v)", err)
	}
	fresh := filepath.Join(s.opts.WorkDir, "dash.data")
	if got := s.handleExport([]string{fresh, "-html"}); got != "session exported (html): "+fresh {
		t.Fatalf("export after path -html = %q", got)
	}
	dst := setupTestSession(t)
	dst.store = s.store
	if got := dst.handleImport([]string{"-html", defaultHTML}); !strings.HasPrefix(got, "session imported: ") {
		t.Fatalf("-html import = %q", got)
	}
}

// TestTUICommandSingleDashFlags checks the slash-command flag surface with
// one leading dash (Go flag package convention).
func TestTUICommandSingleDashFlags(t *testing.T) {
	s := setupTestSession(t)
	s.store = sessionpkg.NewFileStore(t.TempDir())
	s.sess = &sessionpkg.Session{Header: sessionpkg.Header{ID: "dash-command"}}
	if got := s.handleCommand("/export -html"); got != "session exported (html): "+filepath.Join(s.opts.WorkDir, "dash-command.html") {
		t.Fatalf("/export -html = %q", got)
	}

	target := filepath.Join(s.opts.WorkDir, ".we", "config.yaml")
	if got := s.handleCommand("/config -path " + target + " theme gost"); strings.Contains(got, "error:") {
		t.Fatalf("/config -path set = %q", got)
	}
	if got := s.handleCommand("/config -path " + target + " theme"); !strings.Contains(got, "config:theme=gost") {
		t.Fatalf("/config -path get = %q", got)
	}
	if got := s.handleCommand("/keys -defaults"); strings.Contains(got, "error:") {
		t.Fatalf("/keys -defaults = %q", got)
	}
	for _, line := range []string{"/keys list -json", "/models list -json", "/trust list -json", "/auth status -json"} {
		if got := s.handleCommand(line); strings.Contains(got, "error:") {
			t.Errorf("%s = %q", line, got)
		}
	}
	if got := s.handleCommand("/trust list -json"); !strings.HasPrefix(strings.TrimSpace(got), "[") {
		t.Errorf("/trust list -json = %q, want JSON array", got)
	}
	if got := s.handleCommand("/permissions allow read README.md -scope project"); strings.Contains(got, "error:") {
		t.Errorf("/permissions -scope = %q", got)
	}
}

// TestParseEnergyFlagsSingleDashLongOptions verifies single-dash spellings
// for /models energy and /models calibrate options.
func TestParseEnergyFlagsSingleDashLongOptions(t *testing.T) {
	pos, values, err := parseEnergyFlags([]string{
		"local/q", "-power-watts", "220", "-energy-price-kwh=0.15", "-currency", "usd",
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(pos) != 1 || pos[0] != "local/q" || values["power-watts"] != "220" ||
		values["energy-price-kwh"] != "0.15" || values["currency"] != "usd" {
		t.Fatalf("parseEnergyFlags = %v %v", pos, values)
	}
	if _, _, err := parseEnergyFlags([]string{"-bogus"}); err == nil {
		t.Fatal("unknown single-dash option accepted")
	}
}

// TestFileTargetSingleDashOptions checks addressing options and completion
// parsing with one dash.
func TestFileTargetSingleDashOptions(t *testing.T) {
	rest, target, err := extractConfigFileTarget(config.BranchMCP, []string{"-path", "mcp.yaml", "-scope", "project", "-project", "/ws", "add", "x"})
	if err != nil {
		t.Fatal(err)
	}
	if target.path != "mcp.yaml" || target.scope != "project" || target.project != "/ws" || len(rest) != 2 {
		t.Fatalf("extractConfigFileTarget = %v %+v", rest, target)
	}
	rest, target, err = extractConfigFileTarget(config.BranchConfig, []string{"-path=project.yaml", "theme"})
	if err != nil || target.path != "project.yaml" || len(rest) != 1 {
		t.Fatalf("extractConfigFileTarget =value: %v %+v err=%v", rest, target, err)
	}
	if got := fileTargetFromArgs(config.BranchConfig, []string{"-path", "cfg.yaml"}); got.path != "cfg.yaml" {
		t.Fatalf("fileTargetFromArgs = %+v", got)
	}
	if got := stripFileTargetArgs(config.BranchMCP, []string{"-scope", "project", "-project=/ws", "add", "x"}); len(got) != 2 || got[0] != "add" {
		t.Fatalf("stripFileTargetArgs = %v", got)
	}
}

// TestTUISingleDashHelpAndConfirmationFlags covers auxiliary flag handling.
func TestTUISingleDashHelpAndConfirmationFlags(t *testing.T) {
	if !hasHelpFlag([]string{"-help"}) || hasHelpFlag([]string{"-html"}) || hasHelpFlag([]string{"--", "-help"}) {
		t.Fatal("hasHelpFlag single-dash parsing mismatch")
	}
	store := sessionpkg.NewFileStore(t.TempDir())
	sess := &sessionpkg.Session{Header: sessionpkg.Header{ID: "del-me"}}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}
	s := &session{store: store, opts: Options{WorkDir: t.TempDir()}}
	if got := s.handleResume([]string{"delete", "del-me", "-yes"}); got != "deleted session: del-me" {
		t.Fatalf("/resume delete -yes = %q", got)
	}
	s.opts.AppletOperation = func(command, op string, args []string) (string, error) {
		return "ok", nil
	}
	if got := s.handleExtCommand([]string{"uninstall", "demo", "-yes"}); got != "ok (applies on next TUI start)" {
		t.Fatalf("/ext uninstall -yes = %q", got)
	}
}

// EOF: "single_dash_flags_test.go"
