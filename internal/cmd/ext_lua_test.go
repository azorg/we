// File: "ext_lua_test.go"

package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestExtLuaRuntimeSmoke(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	root := filepath.Join(agent, "ext")
	code, _, errOut := runMainWithIO(t, "", "ext", "new", "--runtime", "lua", "--dir", root, "luademo")
	if code != 0 {
		t.Fatalf("ext new: code=%d err=%q", code, errOut)
	}
	dir := filepath.Join(root, "luademo")
	code, out, errOut := runMainWithIO(t, "", "ext", "test", dir)
	if code != 0 || !strings.Contains(out, "ext ok: luademo") {
		t.Fatalf("ext test lua: code=%d out=%q err=%q", code, out, errOut)
	}
	if err := os.WriteFile(filepath.Join(dir, "main.lua"), []byte("function invoke(\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMainWithIO(t, "", "ext", "test", dir)
	if code == 0 {
		t.Fatalf("invalid lua script passed ext test: out=%q", out)
	}
	if !strings.Contains(errOut, "lua") {
		t.Errorf("invalid lua diagnostic missing: %q", errOut)
	}
}

// EOF: "ext_lua_test.go"
