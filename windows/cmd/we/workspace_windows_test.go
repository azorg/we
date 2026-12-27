// File: "workspace_windows_test.go"

package main

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"syscall"
	"testing"

	"github.com/azorg/we/internal/tools"
)

func workspaceWrite(t *testing.T, root, path, content string) tools.Result {
	t.Helper()
	raw, err := json.Marshal(map[string]string{"path": path, "content": content})
	if err != nil {
		t.Fatal(err)
	}
	result, err := tools.NewBuiltins().Execute(t.Context(), root, "write", raw)
	if err != nil {
		t.Fatal(err)
	}
	return result
}

func checkContent(t *testing.T, path, want string) {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil || string(data) != want {
		t.Fatalf("unexpected contents at %q: %q, %v", path, data, err)
	}
}

func TestWindowsWorkspaceBoundary(t *testing.T) {
	base := t.TempDir()
	root := filepath.Join(base, "Рабочая папка")
	if err := os.Mkdir(root, 0o700); err != nil {
		t.Fatal(err)
	}
	if r := workspaceWrite(t, root, `docs\пример.txt`, "Пример\r\n"); r.IsError {
		t.Fatal(r.Output)
	}
	checkContent(t, filepath.Join(root, "docs", "пример.txt"), "Пример\r\n")
	outside := filepath.Join(base, "control.txt")
	if err := os.WriteFile(outside, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	for _, path := range []string{`..\control.txt`, outside} {
		r := workspaceWrite(t, root, path, "changed")
		if !r.IsError || !strings.Contains(r.Output, "path escapes working directory") {
			t.Fatalf("expected workspace denial: %+v", r)
		}
		checkContent(t, outside, "original")
	}
}

// Native filesystem cases use only disposable directories on an NTFS volume.
func nativeTool(t *testing.T, dir, name string, args ...string) {
	t.Helper()
	cmd := exec.CommandContext(t.Context(), filepath.Join(os.Getenv("SystemRoot"), "System32", name), args...)
	cmd.Dir = dir
	if out, err := cmd.CombinedOutput(); err != nil {
		t.Fatalf("%s: %v: %s", name, err, out)
	}
}

func TestWindowsNativeJunction(t *testing.T) {
	if os.Getenv("WE_TEST_NATIVE_NTFS") != "1" {
		t.Skip("requires a disposable native NTFS test volume")
	}
	base := t.TempDir()
	root := filepath.Join(base, "workspace")
	for _, dir := range []string{filepath.Join(root, "local"), filepath.Join(base, "peer")} {
		if err := os.MkdirAll(dir, 0o700); err != nil {
			t.Fatal(err)
		}
	}
	nativeTool(t, base, "cmd.exe", "/d", "/c", "mklink", "/J", `workspace\inlink`, `workspace\local`)
	nativeTool(t, base, "cmd.exe", "/d", "/c", "mklink", "/J", `workspace\outlink`, `peer`)
	if r := workspaceWrite(t, root, `inlink\file.txt`, "inside"); r.IsError {
		t.Fatal(r.Output)
	}
	checkContent(t, filepath.Join(root, "local", "file.txt"), "inside")
	target := filepath.Join(base, "peer", "file.txt")
	if err := os.WriteFile(target, []byte("original"), 0o600); err != nil {
		t.Fatal(err)
	}
	r := workspaceWrite(t, root, `outlink\file.txt`, "changed")
	if !r.IsError || !strings.Contains(r.Output, "path escapes working directory") {
		t.Fatalf("expected junction denial: %+v", r)
	}
	checkContent(t, target, "original")
}

func TestWindowsNativeACL(t *testing.T) {
	if os.Getenv("WE_TEST_NATIVE_NTFS") != "1" {
		t.Skip("requires a disposable native NTFS test volume")
	}
	root := t.TempDir()
	const name = "test.txt"
	if r := workspaceWrite(t, root, name, "original"); r.IsError {
		t.Fatal(r.Output)
	}
	token, err := syscall.OpenCurrentProcessToken()
	if err != nil {
		t.Fatal(err)
	}
	defer token.Close()
	user, err := token.GetTokenUser()
	if err != nil {
		t.Fatal(err)
	}
	sid, err := user.User.Sid.String()
	if err != nil {
		t.Fatal(err)
	}
	func() {
		nativeTool(t, root, "icacls.exe", name, "/deny", "*"+sid+":(WD)")
		defer nativeTool(t, root, "icacls.exe", name, "/remove:d", "*"+sid)
		if r := workspaceWrite(t, root, name, "changed"); !r.IsError {
			t.Fatal("expected ACL denial")
		}
		checkContent(t, filepath.Join(root, name), "original")
	}()
	if r := workspaceWrite(t, root, name, "restored"); r.IsError {
		t.Fatal(r.Output)
	}
	checkContent(t, filepath.Join(root, name), "restored")
}

// EOF: "workspace_windows_test.go"
