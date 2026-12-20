// File: "trust_test.go"

package trust

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestTrustStoreYAMLDefaultAndDecisions(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	if d, err := Get(dir, ws); err != nil || d != Ask {
		t.Fatalf("default decision = %q err=%v", d, err)
	}
	if err := Set(dir, ws, Trusted); err != nil {
		t.Fatal(err)
	}
	if d, err := Get(dir, ws); err != nil || d != Trusted {
		t.Errorf("after set = %q err=%v", d, err)
	}
	if filepath.Base(Path(dir)) != "trust.yaml" {
		t.Errorf("path = %s", Path(dir))
	}
	data, _ := os.ReadFile(Path(dir))
	if !strings.Contains(string(data), "decisions:") {
		t.Errorf("trust.yaml = %q", data)
	}
	info, _ := os.Stat(Path(dir))
	if info.Mode().Perm() != 0o600 {
		t.Errorf("mode = %v", info.Mode().Perm())
	}
	if err := Set(dir, ws, Denied); err != nil {
		t.Fatal(err)
	}
	if d, _ := Get(dir, ws); d != Denied {
		t.Errorf("denied = %q", d)
	}
	entries, err := List(dir)
	if err != nil || len(entries) != 1 || entries[0].Decision != Denied {
		t.Errorf("list = %+v err=%v", entries, err)
	}
	if err := Reset(dir, ws); err != nil {
		t.Fatal(err)
	}
	if d, _ := Get(dir, ws); d != Ask {
		t.Errorf("after reset = %q", d)
	}
	if err := Set(dir, ws, "maybe"); err == nil {
		t.Errorf("invalid decision accepted")
	}
}

// EOF: "trust_test.go"
