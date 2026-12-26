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
	env := append(os.Environ(), "WINEDEBUG=-all", "WINEPREFIX="+filepath.Join(tmp, "wineprefix"))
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

	// Exercise the log package outside the CLI's startup path.
	logTest := filepath.Join(tmp, "log.test.exe")
	compile := exec.CommandContext(t.Context(), "go", "test", "-c", "-o", logTest, "./internal/log")
	compile.Dir, compile.Env = root, build.Env
	if out, err := compile.CombinedOutput(); err != nil {
		t.Fatalf("Windows log test build: %v\n%s", err, out)
	}
	const testName = "TestRotatingWriterRotationAndPrune"
	out := runWine(logTest, "-test.run=^"+testName+"$", "-test.v")
	if !strings.Contains(out, "--- PASS"+": "+testName) {
		t.Fatalf("Windows log rotation did not run: %s", out)
	}
}

// EOF: "wine_smoke_test.go"
