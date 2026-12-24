// File: "diag_test.go"

package cmd

import (
	"archive/tar"
	"compress/gzip"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestDiagBundleSanitized(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("ANTHROPIC_API_KEY", "SECRET-DIAG-KEY")
	out := filepath.Join(t.TempDir(), "diag.tar.gz")
	code, stdout, stderr := runMainWithIO(t, "", "diag", "--output", out)
	if code != 0 || !strings.Contains(stdout, "diagnostic bundle written") || !strings.Contains(stderr, "warning:") {
		t.Fatalf("diag: code=%d out=%q err=%q", code, stdout, stderr)
	}
	info, err := os.Stat(out)
	if err != nil || info.Mode().Perm() != 0o600 {
		t.Fatalf("bundle stat = %v err=%v", info, err)
	}
	f, err := os.Open(out)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	gz, err := gzip.NewReader(f)
	if err != nil {
		t.Fatal(err)
	}
	tr := tar.NewReader(gz)
	seen := map[string]string{}
	for {
		hdr, err := tr.Next()
		if err == io.EOF {
			break
		}
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(tr)
		if err != nil {
			t.Fatal(err)
		}
		seen[hdr.Name] = string(data)
	}
	for _, name := range []string{"README.txt", "report.json", "audit.json"} {
		if seen[name] == "" {
			t.Errorf("bundle missing %s", name)
		}
	}
	all := seen["README.txt"] + seen["report.json"] + seen["audit.json"]
	if strings.Contains(all, "SECRET-DIAG-KEY") {
		t.Errorf("bundle leaked API key: %s", all)
	}
	if !strings.Contains(seen["report.json"], `"version"`) || !strings.Contains(seen["report.json"], `"sandbox"`) {
		t.Errorf("report.json = %s", seen["report.json"])
	}
}

// EOF: "diag_test.go"
