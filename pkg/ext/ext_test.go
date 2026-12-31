// File: "ext_test.go"

package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestNewLintList(t *testing.T) {
	base := t.TempDir()
	for _, rt := range []string{"prompt", "skill", "lua", "go", "python", "mcp"} {
		dir, err := New(base, "demo-"+rt, rt)
		if err != nil {
			t.Fatalf("New %s: %v", rt, err)
		}
		m, ds, err := Lint(dir)
		if err != nil || len(ds) != 0 || m.Runtime != rt {
			t.Errorf("Lint %s = manifest=%+v ds=%+v err=%v", rt, m, ds, err)
		}
	}
	if _, err := New(base, "BadName", "prompt"); err == nil {
		t.Errorf("invalid name accepted")
	}
	if _, err := New(base, "demo-prompt", "prompt"); err == nil {
		t.Errorf("existing dir accepted")
	}
	items := List(base)
	if len(items) != 6 {
		t.Fatalf("List = %d, want 6", len(items))
	}
	for _, it := range items {
		if !it.Valid {
			t.Errorf("listed invalid: %+v", it)
		}
	}
}

func TestValidateDenyWildcardAndBadFields(t *testing.T) {
	m := Manifest{Name: "ok", Version: "0.1.0", APIVersion: "1", Runtime: "lua", Description: "desc", Entry: "main.lua", Permissions: map[string]any{"net": "*", "exec": []any{"*"}}}
	ds := Validate(m)
	joined := ""
	for _, d := range ds {
		joined += d.Field + ":" + d.Message + "\n"
	}
	if !strings.Contains(joined, "permissions.net") || !strings.Contains(joined, "permissions.exec") {
		t.Errorf("wildcards not rejected: %s", joined)
	}
	bad := Manifest{Name: "Bad", Version: "1", APIVersion: "2", Runtime: "x"}
	ds = Validate(bad)
	if len(ds) < 4 {
		t.Errorf("bad manifest diagnostics = %+v", ds)
	}
}

func TestLintMissingEntryAndJSONManifest(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(filepath.Join(dir, "manifest.json"), []byte(`{"name":"j","version":"0.1.0","api_version":"1","runtime":"prompt","description":"d","entry":"missing.md"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	_, ds, err := Lint(dir)
	if err != nil || len(ds) == 0 || ds[0].Field != "entry" {
		t.Errorf("Lint missing entry ds=%+v err=%v", ds, err)
	}
}

// EOF: "ext_test.go"

func TestValidateProvidesAndFlags(t *testing.T) {
	m := Manifest{Name: "ok", Version: "0.1.0", APIVersion: "1", Runtime: "lua", Description: "ok", Permissions: map[string]any{},
		Provides: map[string]any{"tools": []any{"a"}, "providers": []any{"p"}, "renderers": []any{"r"}},
		Flags:    []string{"--demo", "--verbose"}}
	if ds := Validate(m); len(ds) != 0 {
		t.Fatalf("valid manifest diagnostics = %+v", ds)
	}
	m.Provides["unknown"] = []any{"x"}
	m.Provides["commands"] = []any{""}
	m.Flags = []string{"short", "--demo", "--demo"}
	ds := Validate(m)
	if len(ds) < 4 {
		t.Fatalf("invalid manifest diagnostics = %+v", ds)
	}
}

func TestListDeduplicatesSymlinkAlias(t *testing.T) {
	real := t.TempDir()
	if _, err := New(real, "alias-demo", "lua"); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(t.TempDir(), "alias")
	if err := os.Symlink(real, link); err != nil {
		t.Fatal(err)
	}
	items := List(real, link)
	if len(items) != 1 || items[0].Name != "alias-demo" {
		t.Fatalf("List across symlink aliases = %+v, want one alias-demo", items)
	}
}
