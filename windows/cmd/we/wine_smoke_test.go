// File: "wine_smoke_test.go"

package main

import (
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"
)

// TestWindowsWineSmoke cross-builds windows/cmd/we for Windows and runs basic CLI
// checks under Wine when Wine is installed. Without Wine it is SKIP.
func TestWindowsWineSmoke(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("wine smoke runs only on Linux hosts")
	}
	if os.Getenv("WE_WINE_SMOKE") != "1" {
		t.Skip("wine smoke disabled by default; run make wine-smoke or set WE_WINE_SMOKE=1")
	}
	wine := ""
	for _, name := range []string{"wine", "wine64"} {
		if p, err := exec.LookPath(name); err == nil {
			wine = p
			break
		}
	}
	if wine == "" {
		t.Skip("wine not installed: SKIP Windows smoke test")
	}
	if _, err := exec.LookPath("go"); err != nil {
		t.Skip("go tool not found")
	}
	root, err := filepath.Abs(filepath.Join("..", "..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	tmp := t.TempDir()
	exe := filepath.Join(tmp, "we.exe")
	build := exec.Command("go", "build", "-trimpath", "-o", exe, "./windows/cmd/we")
	build.Dir = root
	build.Env = append(os.Environ(), "GOOS=windows", "GOARCH=amd64", "CGO_ENABLED=0")
	if out, err := build.CombinedOutput(); err != nil {
		t.Fatalf("windows cross build failed: %v\n%s", err, out)
	}
	// Wine needs a UTF-8 host locale to map Unicode paths to the Unix filesystem.
	env := append(os.Environ(), "LC_ALL=C.UTF-8", "WINEDEBUG=-all", "WINEPREFIX="+filepath.Join(tmp, "wineprefix"))
	runWine := func(exe string, args ...string) string {
		ctxCmd := exec.Command(wine, append([]string{exe}, args...)...)
		ctxCmd.Env = env
		type result struct {
			out []byte
			err error
		}
		ch := make(chan result, 1)
		go func() {
			out, err := ctxCmd.CombinedOutput()
			ch <- result{out, err}
		}()
		select {
		case r := <-ch:
			if r.err != nil {
				t.Fatalf("wine %v failed: %v\n%s", args, r.err, r.out)
			}
			return string(r.out)
		case <-time.After(120 * time.Second):
			_ = ctxCmd.Process.Kill()
			t.Fatalf("wine %v timed out", args)
			return ""
		}
	}
	ver := runWine(exe, "--version")
	foundVersion := false
	for _, line := range strings.Split(ver, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "we ") {
			foundVersion = true
		}
	}
	if !foundVersion {
		t.Errorf("windows --version = %q", ver)
	}
	help := runWine(exe, "-h")
	if !strings.Contains(help, "Usage:") || !strings.Contains(help, "version") {
		t.Errorf("windows -h output missing Usage/version: %q", help)
	}

	// Exercise the packages outside the CLI's startup path.
	for _, suite := range []struct {
		pkg   string
		tests []string
	}{
		{"./internal/log", []string{"TestRotatingWriterRotationAndPrune"}},
		{"./windows/cmd/we", []string{
			"TestWindowsSettingsLockedReplacement",
			"TestWindowsSettingsUTF8CRLF",
			"TestWindowsLogConcurrentProcesses",
			"TestWindowsSessionReopen",
			"TestWindowsIndexRoundTrip",
			"TestWindowsAgentPaths",
			"TestWindowsWorkspaceBoundary",
			"TestWindowsModelsFileCase",
			"TestWindowsProcessCapture",
			"TestWindowsCancelTree",
			"TestWindowsCommandInterpreter",
			"TestWindowsLuaExtension",
			"TestWindowsMCPStdio",
		}},
	} {
		testExe := filepath.Join(tmp, filepath.Base(suite.pkg)+".test.exe")
		compile := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", testExe, suite.pkg)
		compile.Dir, compile.Env = root, build.Env
		if out, err := compile.CombinedOutput(); err != nil {
			t.Fatalf("Windows test build %s: %v\n%s", suite.pkg, err, out)
		}
		out := runWine(testExe, "-test.run=^("+strings.Join(suite.tests, "|")+")$", "-test.v")
		for _, name := range suite.tests {
			if !strings.Contains(out, "--- PASS"+": "+name+" ") {
				t.Fatalf("Windows test %s did not pass: %s", name, out)
			}
			t.Logf("Wine executed %s", name)
		}
	}
}

// EOF: "wine_smoke_test.go"
