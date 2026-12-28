// File: "idx_polyglot_test.go"

package tools

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestBuiltinIdxPolyglotAndPartial(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	for rel, content := range map[string]string{
		"a.py": "def Probe(): pass\n",
		"a.c":  "int Probe(void) { return 0; }\n",
	} {
		if err := os.WriteFile(filepath.Join(root, rel), []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	reg := NewBuiltins()
	res, err := reg.Execute(t.Context(), root, "idx", json.RawMessage(`{"action":"sym","query":"Probe"}`))
	if err != nil || res.IsError {
		t.Fatalf("idx sym polyglot: res=%+v err=%v", res, err)
	}
	if !strings.Contains(res.Output, "a.py:1-1: func Probe") || !strings.Contains(res.Output, "a.c:1-1: func Probe") {
		t.Errorf("idx sym output = %q", res.Output)
	}
	if err := os.WriteFile(filepath.Join(root, "broken.py"), []byte("def Probe(value"), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err = reg.Execute(t.Context(), root, "idx", json.RawMessage(`{"action":"sym","query":"Probe"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Output, "partial") || strings.Contains(res.Output, "broken.py") {
		t.Errorf("idx sym partial: res=%+v err=%v", res, err)
	}
	res, err = reg.Execute(t.Context(), root, "idx", json.RawMessage(`{"action":"refs","query":"Probe"}`))
	if err != nil || res.IsError || !strings.Contains(res.Output, "broken.py:1:") {
		t.Errorf("idx refs partial: res=%+v err=%v", res, err)
	}
	res, err = reg.Execute(t.Context(), root, "idx", json.RawMessage(`{"action":"stats"}`))
	if err != nil || !res.IsError || !strings.Contains(res.Output, "partial") {
		t.Errorf("idx stats partial: res=%+v err=%v", res, err)
	}
}

// EOF: "idx_polyglot_test.go"
