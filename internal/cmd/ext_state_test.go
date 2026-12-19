// File: "ext_state_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtEnableDisableUninstall(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "ext")
	code, out, errOut := runMainWithIO(t, "", "ext", "new", "--runtime", "python", "--dir", root, "hello")
	if code != 0 {
		t.Fatalf("ext new: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "disable", "hello")
	if code != 0 || !strings.Contains(out, "extension disabled: hello") {
		t.Fatalf("disable: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, _ = runMainWithIO(t, "", "ext", "list", "--dir", root)
	if code != 0 || !strings.Contains(out, "disabled") || strings.Contains(out, "ok") {
		t.Fatalf("list disabled: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "ext", "enable", "hello")
	if code != 0 || !strings.Contains(out, "extension enabled: hello") {
		t.Fatalf("enable: code=%d out=%q", code, out)
	}
	code, out, _ = runMainWithIO(t, "", "ext", "list", "--dir", root)
	if code != 0 || !strings.Contains(out, "ok") {
		t.Fatalf("list enabled: code=%d out=%q", code, out)
	}
	code, _, _ = runMainWithIO(t, "", "ext", "uninstall", "hello", "--dir", root)
	if code != 2 {
		t.Fatalf("uninstall without --yes code=%d", code)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "uninstall", "hello", "--dir", root, "--yes")
	if code != 0 || !strings.Contains(out, "extension uninstalled: hello") {
		t.Fatalf("uninstall: code=%d out=%q err=%q", code, out, errOut)
	}
	if _, err := os.Stat(filepath.Join(root, "hello")); !os.IsNotExist(err) {
		t.Fatalf("extension dir not removed: %v", err)
	}
}

// EOF: "ext_state_test.go"
