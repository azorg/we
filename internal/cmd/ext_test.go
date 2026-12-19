// File: "ext_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func Test_Main_ExtNewLintList(t *testing.T) {
	dir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Setenv("WE_PROVIDER", "")
	t.Setenv("WE_MODEL", "")
	code, out, errOut := runMainWithIO(t, "", "ext", "new", "hello", "--runtime", "skill")
	if code != 0 || !strings.Contains(out, "extension created:") {
		t.Fatalf("ext new: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "lint", dir+"/ext/hello")
	if code != 0 || !strings.Contains(out, "ext ok: hello 0.1.0 (skill)") {
		t.Fatalf("ext lint: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "list", "--json")
	if code != 0 {
		t.Fatalf("ext list json: code=%d err=%q", code, errOut)
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(out), &items); err != nil || len(items) != 1 || items[0]["name"] != "hello" {
		t.Errorf("ext list json = %q err=%v", out, err)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "test", dir+"/ext/hello")
	if code != 0 || !strings.Contains(out, "ext ok") {
		t.Errorf("ext test: code=%d out=%q err=%q", code, out, errOut)
	}
	code, _, errOut = runMainWithIO(t, "", "ext", "new", "Bad Name")
	if code != 1 || !strings.Contains(errOut, "invalid extension name") {
		t.Errorf("bad name: code=%d err=%q", code, errOut)
	}
	packPath := filepath.Join(t.TempDir(), "hello.we-pack")
	code, out, errOut = runMainWithIO(t, "", "ext", "pack", dir+"/ext/hello", "--out", packPath)
	if code != 0 || !strings.Contains(out, "extension packed") {
		t.Fatalf("ext pack: code=%d out=%q err=%q", code, out, errOut)
	}
	installRoot := t.TempDir()
	code, _, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", installRoot)
	if code != 2 || !strings.Contains(errOut, "--yes") {
		t.Errorf("install without --yes: code=%d err=%q", code, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "install", packPath, "--dir", installRoot, "--yes")
	if code != 0 || !strings.Contains(out, "extension installed: hello") {
		t.Errorf("install: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "list", "--dir", installRoot)
	if code != 0 || !strings.Contains(out, "hello") {
		t.Errorf("list installed: code=%d out=%q err=%q", code, out, errOut)
	}
	// Invalid manifest diagnostics JSON
	if err := writeBadManifest(dir + "/ext/hello/manifest.yaml"); err != nil {
		t.Fatal(err)
	}
	code, out, _ = runMainWithIO(t, "", "ext", "lint", dir+"/ext/hello", "--json")
	if code != 1 || !strings.Contains(out, `"ok": false`) {
		t.Errorf("invalid lint json: code=%d out=%q", code, out)
	}
	_ = ws
}

func writeBadManifest(path string) error {
	return os.WriteFile(path, []byte("name: hello\nversion: bad\napi_version: \"2\"\nruntime: prompt\ndescription: \"\"\nentry: prompt.md\npermissions:\n  net: \"*\"\n"), 0o644)
}

// EOF: "ext_test.go"
