// File: "pack_test.go"

package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestPackInstallRoundTrip(t *testing.T) {
	base := t.TempDir()
	dir, err := New(base, "packdemo", "prompt")
	if err != nil {
		t.Fatal(err)
	}
	packPath, m, err := Pack(dir, filepath.Join(t.TempDir(), "packdemo.we-pack"))
	if err != nil || m.Name != "packdemo" {
		t.Fatalf("Pack: %v m=%+v", err, m)
	}
	dest := t.TempDir()
	info, _, err := Install(packPath, dest, false)
	if err != nil || !info.Valid {
		t.Fatalf("Install: %v info=%+v", err, info)
	}
	if _, err := os.Stat(filepath.Join(dest, "packdemo", "manifest.yaml")); err != nil {
		t.Errorf("installed manifest missing: %v", err)
	}
	if _, _, err := Install(packPath, dest, false); err == nil {
		t.Errorf("duplicate install without overwrite succeeded")
	}
	if _, _, err := Install(packPath, dest, true); err != nil {
		t.Errorf("overwrite install failed: %v", err)
	}
}

func TestPackRejectsSecrets(t *testing.T) {
	base := t.TempDir()
	dir, _ := New(base, "secretdemo", "prompt")
	if err := os.WriteFile(filepath.Join(dir, ".env"), []byte("A=1"), 0o644); err != nil {
		t.Fatal(err)
	}
	if _, _, err := Pack(dir, filepath.Join(t.TempDir(), "x.we-pack")); err == nil || !strings.Contains(err.Error(), "secret-like") {
		t.Errorf("secret file pack error = %v", err)
	}
}

// EOF: "pack_test.go"
