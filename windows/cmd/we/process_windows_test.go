// File: "process_windows_test.go"

package main

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"testing"
	"time"

	"github.com/azorg/we/pkg/ext"
)

func TestWindowsProcessFixture(t *testing.T) {
	if len(os.Args) < 3 || os.Args[2] != "we-process-fixture" {
		t.Skip("child process only")
	}
	if !slices.Equal(os.Args[3:], []string{"два слова", "", `a"b`, `end slash\`}) {
		t.Fatalf("unexpected arguments: %q", os.Args[3:])
	}
	cwd, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	fmt.Fprint(os.Stdout, "Вывод: ", cwd)
	fmt.Fprint(os.Stderr, "Ошибка 世界")
	os.Exit(17)
}

func TestWindowsProcessCapture(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	base := t.TempDir()
	cwd := filepath.Join(base, "Рабочий каталог")
	if err := os.Mkdir(cwd, 0o700); err != nil {
		t.Fatal(err)
	}
	dir, err := ext.New(base, "processprobe", "lua")
	if err != nil {
		t.Fatal(err)
	}
	m, err := ext.LoadManifest(ext.ManifestPath(dir))
	if err != nil {
		t.Fatal(err)
	}
	m.Permissions = map[string]any{"exec": []string{exe}}
	const script = `function invoke(name, args)
  local r = we.exec.capture(args.exe, {
    "-test.run=^TestWindowsProcessFixture$", "we-process-fixture",
    "два слова", "", 'a"b', "end slash" .. string.char(92)
  })
  assert(r.exit_code == 17, "unexpected exit: " .. r.exit_code .. " " .. r.stdout .. r.stderr)
  assert(r.stdout == "Вывод: " .. args.cwd, "unexpected stdout: " .. r.stdout)
  assert(r.stderr == "Ошибка 世界", "unexpected stderr: " .. r.stderr)
  return true
end`
	if err := os.WriteFile(filepath.Join(dir, m.Entry), []byte(script), 0o600); err != nil {
		t.Fatal(err)
	}
	rt, err := ext.StartLua(dir, m, ext.LuaOptions{WorkDir: cwd, Timeout: 15 * time.Second})
	if err != nil {
		t.Fatal(err)
	}
	defer rt.Close()
	if _, err := rt.Invoke(t.Context(), "probe", map[string]any{"exe": exe, "cwd": cwd}); err != nil {
		t.Fatal(err)
	}
}

// EOF: "process_windows_test.go"
