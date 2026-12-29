// File: "idx_user_analyzers_test.go"

package cmd

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/azorg/we/internal/idx"
)

func TestMain_IdxUserAnalyzerCLI(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	userDir := filepath.Join(agent, "ext-idx")
	if err := os.MkdirAll(userDir, 0o700); err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(filepath.Join("..", "..", "ext-idx", "idx-kotlin.lua"))
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(userDir, "idx-kotlin.lua"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "Main.kt"), []byte("class Probe {\n    fun run() {}\n}\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	code, out, errOut := runMainWithIO(t, "", "idx", "sym", "Probe", "--root", root, "--json")
	if code != 0 || errOut != "" {
		t.Fatalf("idx sym: code=%d out=%q err=%q", code, out, errOut)
	}
	var resp idx.Response
	if err := json.Unmarshal([]byte(out), &resp); err != nil {
		t.Fatalf("decode sym JSON: %v; out=%q", err, out)
	}
	if resp.Count != 1 || len(resp.Hits) != 1 || resp.Hits[0].Path != "Main.kt" ||
		resp.Hits[0].Kind != "class" || resp.Hits[0].Name != "Probe" {
		t.Fatalf("sym = %+v", resp)
	}
}

// EOF: "idx_user_analyzers_test.go"
