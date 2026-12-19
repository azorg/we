// File: "state_test.go"

package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtensionStateAndUninstall(t *testing.T) {
	agent := t.TempDir()
	root := filepath.Join(agent, "ext")
	dir, err := New(root, "hello", "python")
	if err != nil {
		t.Fatal(err)
	}
	if !IsEnabled(agent, "hello") {
		t.Fatalf("default state should be enabled")
	}
	if err := SetEnabled(agent, "hello", false); err != nil {
		t.Fatal(err)
	}
	info, err := os.Stat(filepath.Join(agent, "extensions.yaml"))
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("state file info=%v err=%v", info, err)
	}
	if IsEnabled(agent, "hello") {
		t.Fatalf("disabled state not persisted")
	}
	if err := SetEnabled(agent, "hello", true); err != nil || !IsEnabled(agent, "hello") {
		t.Fatalf("reenable err=%v enabled=%v", err, IsEnabled(agent, "hello"))
	}
	if err := ValidateName("Bad Name"); err == nil {
		t.Errorf("invalid name accepted")
	}
	if err := SetEnabled(agent, "../evil", false); err == nil {
		t.Errorf("invalid extension name accepted in state")
	}
	// Refuse symlink uninstall.
	linkRoot := t.TempDir()
	link := filepath.Join(linkRoot, "linky")
	if err := os.Symlink(dir, link); err != nil {
		t.Fatal(err)
	}
	if err := Uninstall(linkRoot, "linky"); err == nil || !strings.Contains(err.Error(), "symlink") {
		t.Errorf("symlink uninstall = %v", err)
	}
	if err := Uninstall(root, "missing"); err == nil {
		t.Errorf("missing uninstall accepted")
	}
	if err := Uninstall(root, "hello"); err != nil {
		t.Fatalf("uninstall: %v", err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Errorf("extension dir still exists after uninstall: %v", err)
	}
}

func TestExtensionStateJSONLegacy(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "extensions.json"), []byte(`{"extensions":{"x":false}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if StatePath(dir) != filepath.Join(dir, "extensions.json") {
		t.Fatalf("StatePath = %s", StatePath(dir))
	}
	if IsEnabled(dir, "x") {
		t.Errorf("JSON legacy disabled state ignored")
	}
	if err := SetEnabled(dir, "x", true); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(filepath.Join(dir, "extensions.json"))
	if !strings.Contains(string(raw), `"x": true`) {
		t.Errorf("JSON state not preserved: %s", raw)
	}
}

// EOF: "state_test.go"
