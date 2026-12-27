// File: "main_test.go"

package main

import (
	"bytes"
	"errors"
	"fmt"
	"go/token"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"testing"
)

const glued = "package sample\n// Glued does work.\nfunc Glued() {}\n"

func TestMain(m *testing.M) {
	// Re-execute this instrumented binary to exercise main's real exit paths.
	if os.Getenv("WE_TEST_BLANKLINES_MAIN") == "1" {
		main()
		os.Exit(0)
	}
	os.Exit(m.Run())
}

func finding(path string, line int, kind string) string {
	return fmt.Sprintf("%s:%d: CODING-STANDARD §17: %s doc comment needs a preceding blank line", path, line, kind)
}

func TestCheckFileBlankLines(t *testing.T) {
	const path = "sample.go"
	cases := []struct {
		name string
		src  string
		want []string
	}{
		{
			name: "adjacent declarations and members",
			src: `package sample
// T is a struct.
type T struct {
	// A is first.
	A int
	// B is second.
	B int
}

// Runner runs.
type Runner interface {
	// Start runs first.
	Start()
	// Stop runs second.
	Stop()
}

// First does work.
func First() {}
// Second does work.
func Second() {}
`,
			want: []string{
				finding(path, 2, "top-level declaration"),
				finding(path, 20, "top-level declaration"),
				finding(path, 6, "struct field"),
				finding(path, 14, "interface method"),
			},
		},
		{
			name: "documented group members",
			src: "package sample\nconst (\n// A is first.\nA = iota\n// B follows.\nB\n)\n" +
				"var (\nx, y int\n// Z follows.\nZ int\n)\n" +
				"type (\nT int\n// U follows.\nU = T\n)\n",
			want: []string{
				finding(path, 5, "const element"),
				finding(path, 10, "var element"),
				finding(path, 15, "type element"),
			},
		},
		{
			name: "imports and local groups",
			src: "package sample\nimport (\n\"a\"\n// B follows.\n\"b\"\n)\n" +
				"func f() { var (\nx int\n// Y follows.\ny int\n) }\n",
		},
		{
			name: "whitespace and grouped declarations",
			src: "package sample\n\t\n// Values are grouped.\nconst (\n" +
				"// A is first.\nA = 1\n\n// B is second.\nB = 2\n)\n\n" +
				"type T struct {\nA int\n\t\n// B is second.\nB int\n}\n" +
				"type Runner interface {\nStart()\n\n// Stop runs second.\nStop()\n}\n",
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := checkFile(token.NewFileSet(), path, []byte(tc.src))
			if err != nil || !slices.Equal(got, tc.want) {
				t.Fatalf("checkFile = (%q, %v), want (%q, nil)", got, err, tc.want)
			}
		})
	}
}

func writeFixture(t *testing.T, root, name, src string) string {
	t.Helper()
	path := filepath.Join(root, name)
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestCheckTree(t *testing.T) {
	root := t.TempDir()
	for _, name := range []string{".git", "bin", "build", "dist"} {
		writeFixture(t, root, filepath.Join("nested", name, "ignored.go"), "not Go")
	}
	writeFixture(t, root, "ignored.txt", "not Go")
	writeFixture(t, root, "clean.go", "package sample\n")
	path := writeFixture(t, root, "nested/issues.go", "package sample\n\n"+
		"type T struct {\nA int\n// B is second.\nB int\n}\n"+
		"// Glued does work.\nfunc Glued() {}\n")
	want := []string{finding(path, 5, "struct field"), finding(path, 8, "top-level declaration")}
	got, files, err := checkTree(root)
	if err != nil || files != 2 || !slices.Equal(got, want) {
		t.Fatalf("checkTree = (%q, %d, %v), want (%q, 2, nil)", got, files, err, want)
	}

	t.Run("parse failure preserves earlier results", func(t *testing.T) {
		bad := writeFixture(t, root, "z.go", "")
		parseErr := bad + ":1:1: expected 'package', found 'EOF'"
		findings, err := checkFile(token.NewFileSet(), bad, nil)
		if findings != nil || err == nil || err.Error() != parseErr {
			t.Fatalf("checkFile = (%q, %v), want (nil, %q)", findings, err, parseErr)
		}
		got, files, err := checkTree(root)
		if files != 2 || !slices.Equal(got, want) || err == nil || err.Error() != parseErr {
			t.Fatalf("checkTree = (%q, %d, %v), want (%q, 2, %q)", got, files, err, want, parseErr)
		}
	})

	t.Run("missing root", func(t *testing.T) {
		missing := filepath.Join(root, "missing")
		got, files, err := checkTree(missing)
		var pathErr *os.PathError
		if got != nil || files != 0 || !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) || pathErr.Path != missing {
			t.Fatalf("checkTree = (%q, %d, %v), want (nil, 0, missing-root error for %q)", got, files, err, missing)
		}
	})

	t.Run("unreadable Go entry", func(t *testing.T) {
		root := t.TempDir()
		link := filepath.Join(root, "dangling.go")
		if err := os.Symlink(filepath.Join(root, "missing"), link); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
		got, files, err := checkTree(root)
		var pathErr *os.PathError
		if got != nil || files != 0 || !errors.Is(err, os.ErrNotExist) || !errors.As(err, &pathErr) || pathErr.Path != link || pathErr.Op != "open" {
			t.Fatalf("checkTree = (%q, %d, %v), want (nil, 0, open error for %q)", got, files, err, link)
		}
	})
}

func TestCommand(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	root := t.TempDir()
	path := writeFixture(t, root, "sample.go", glued)
	badRoot := t.TempDir()
	bad := writeFixture(t, badRoot, "invalid.go", "")
	cases := []struct {
		name, root, stdout, stderr string
		code                       int
	}{
		{name: "empty tree", root: t.TempDir(), stdout: "blanklines-check: ok (0 files)\n"},
		{name: "finding", root: root, stdout: finding(path, 2, "top-level declaration") + "\n", stderr: "blanklines-check: 1 finding(s)\n", code: 1},
		{name: "invalid Go", root: badRoot, stderr: "blanklines-check: " + bad + ":1:1: expected 'package', found 'EOF'\n", code: 2},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			cmd := exec.CommandContext(t.Context(), exe, "-root", tc.root)
			cmd.Env = append(os.Environ(), "WE_TEST_BLANKLINES_MAIN=1")
			var stdout, stderr bytes.Buffer
			cmd.Stdout, cmd.Stderr = &stdout, &stderr
			err := cmd.Run()
			code := 0
			if err != nil {
				var exit *exec.ExitError
				if !errors.As(err, &exit) {
					t.Fatal(err)
				}
				code = exit.ExitCode()
			}
			if code != tc.code || stdout.String() != tc.stdout || stderr.String() != tc.stderr {
				t.Fatalf("(exit, stdout, stderr) = (%d, %q, %q), want (%d, %q, %q)", code, &stdout, &stderr, tc.code, tc.stdout, tc.stderr)
			}
		})
	}
}

// EOF: "main_test.go"
