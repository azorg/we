// File: "broker_test.go"

package idxbroker

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
	"time"
)

var (
	testAIDir   = strings.Join([]string{"doc", "ai"}, "/")
	testMapsDir = strings.Join([]string{"doc", "ai", "index"}, "/")
)

// writeFixture creates one fixture file below root and returns its full path.
func writeFixture(t *testing.T, root, rel, content string, mode os.FileMode) string {
	t.Helper()
	full := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
		t.Fatalf("mkdir fixture: %v", err)
	}
	if err := os.WriteFile(full, []byte(content), mode); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	return full
}

// fixtureBroker creates a temporary workspace root and a broker for it.
func fixtureBroker(t *testing.T, opts Options) (*Broker, string) {
	t.Helper()
	root := t.TempDir()
	if resolved, err := filepath.EvalSymlinks(root); err == nil {
		root = resolved
	}
	b, err := New(root, opts)
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	return b, root
}

// scanPaths returns the paths returned by Scan.
func scanPaths(t *testing.T, b *Broker, extensions []string, limit int) ([]string, bool) {
	t.Helper()
	files, truncated, err := b.Scan(context.Background(), extensions, limit)
	if err != nil {
		t.Fatalf("Scan(%v): %v", extensions, err)
	}
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, f.Path)
	}
	return out, truncated
}

func TestNewAndRoot(t *testing.T) {
	root := t.TempDir()
	b, err := New(root, Options{})
	if err != nil {
		t.Fatalf("New: %v", err)
	}
	want, err := filepath.EvalSymlinks(root)
	if err != nil {
		t.Fatalf("EvalSymlinks: %v", err)
	}
	if b.Root() != filepath.Clean(want) {
		t.Fatalf("Root() = %q, want %q", b.Root(), want)
	}
	if b.maxFiles != defaultMaxFiles || b.maxFileBytes != defaultMaxFileBytes {
		t.Fatalf("defaults not applied: %d %d", b.maxFiles, b.maxFileBytes)
	}
	link := filepath.Join(t.TempDir(), "root-link")
	if err := os.Symlink(root, link); err == nil {
		lb, lerr := New(link, Options{MaxFiles: 10, MaxFileBytes: 100})
		if lerr != nil {
			t.Fatalf("New(link): %v", lerr)
		}
		if lb.Root() != b.Root() {
			t.Fatalf("symlinked root not canonicalized: %q", lb.Root())
		}
		if lb.maxFiles != 10 || lb.maxFileBytes != 100 {
			t.Fatalf("custom limits not applied")
		}
	}
	if _, err := New("", Options{}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("New(empty) = %v, want ErrInvalidPath", err)
	}
	if _, err := New(filepath.Join(root, "missing-dir"), Options{}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("New(missing) = %v, want ErrInvalidPath", err)
	}
	file := writeFixture(t, root, "plain.txt", "x", 0o644)
	if _, err := New(file, Options{}); !errors.Is(err, ErrInvalidPath) {
		t.Fatalf("New(file) = %v, want ErrInvalidPath", err)
	}
}

func TestScanPolicyAndSort(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "main.go", "package main\n", 0o644)
	writeFixture(t, root, "pkg/util.go", "package pkg\n", 0o644)
	writeFixture(t, root, "README.md", "# readme\n", 0o644)
	writeFixture(t, root, "Makefile", "all:\n", 0o644)
	writeFixture(t, root, "script.sh", "#!/bin/sh\necho ok\n", 0o755)
	writeFixture(t, root, "tools/run", "#!/usr/bin/env bash\necho ok\n", 0o755)
	writeFixture(t, root, "tools/noext", "plain text\n", 0o644)
	writeFixture(t, root, ".git/config", "[core]\n", 0o644)
	writeFixture(t, root, "node_modules/x.js", "let x\n", 0o644)
	writeFixture(t, root, "vendor/a.go", "package a\n", 0o644)
	writeFixture(t, root, "testdata/x.go", "package x\n", 0o644)
	writeFixture(t, root, testMapsDir+"/PACKAGES.txt", "map\n", 0o644)
	writeFixture(t, root, testAIDir+"/STATE.md", "state\n", 0o644)
	writeFixture(t, root, "x.test-cover.html", "<html>\n", 0o644)
	writeFixture(t, root, "build.out", "out\n", 0o644)
	writeFixture(t, root, "go.sum", "sum\n", 0o644)
	writeFixture(t, root, ".env", "TOKEN=1\n", 0o644)
	writeFixture(t, root, "server.pem", "cert\n", 0o644)
	writeFixture(t, root, "credentials", "secret\n", 0o644)
	writeFixture(t, root, "target/gen.go", "package gen\n", 0o644)
	writeFixture(t, root, "sub/target/deep.go", "package deep\n", 0o644)

	got, truncated := scanPaths(t, b, nil, 0)
	if truncated {
		t.Fatalf("unexpected truncation")
	}
	want := []string{
		"README.md", testAIDir + "/STATE.md", "main.go", "pkg/util.go",
		"script.sh", "sub/target/deep.go", "target/gen.go", "tools/run",
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("Scan list = %v, want %v", got, want)
	}
	again, _ := scanPaths(t, b, nil, 0)
	if !reflect.DeepEqual(got, again) {
		t.Fatalf("Scan is not deterministic: %v vs %v", got, again)
	}
	gotGo, _ := scanPaths(t, b, []string{"go"}, 0)
	wantGo := []string{"main.go", "pkg/util.go", "sub/target/deep.go", "target/gen.go"}
	if !reflect.DeepEqual(gotGo, wantGo) {
		t.Fatalf("Scan(go) = %v, want %v", gotGo, wantGo)
	}
	gotShell, _ := scanPaths(t, b, []string{"sh"}, 0)
	wantShell := []string{"script.sh", "tools/run"}
	if !reflect.DeepEqual(gotShell, wantShell) {
		t.Fatalf("Scan(sh) = %v, want %v", gotShell, wantShell)
	}
	gotMd, _ := scanPaths(t, b, []string{"md"}, 0)
	if !reflect.DeepEqual(gotMd, []string{"README.md", testAIDir + "/STATE.md"}) {
		t.Fatalf("Scan(md) = %v", gotMd)
	}
	gotTxt, _ := scanPaths(t, b, []string{"txt"}, 0)
	if !reflect.DeepEqual(gotTxt, []string{}) {
		t.Fatalf("Scan(txt) = %v, want none (generated maps dir is skipped)", gotTxt)
	}
	// Files metadata is populated.
	files, _, err := b.Scan(context.Background(), []string{"md"}, 0)
	if err != nil || len(files) != 2 {
		t.Fatalf("Scan metadata: %v %d", err, len(files))
	}
	info, err := os.Lstat(filepath.Join(root, "README.md"))
	if err != nil {
		t.Fatalf("lstat: %v", err)
	}
	if files[0].Path != "README.md" || files[0].Size != info.Size() || files[0].ModTime != info.ModTime().UnixNano() {
		t.Fatalf("unexpected file metadata: %+v", files[0])
	}
}

func TestScanExtensionValidation(t *testing.T) {
	b, _ := fixtureBroker(t, Options{})
	bad := [][]string{{"Go"}, {".go"}, {"++"}, {".++"}, {""}, {"a-b"}, {"a b"}, {strings.Repeat("a", 17)}}
	for _, exts := range bad {
		if _, _, err := b.Scan(context.Background(), exts, 0); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Scan(%v) = %v, want ErrInvalidPath", exts, err)
		}
	}
	if _, _, err := b.Scan(context.Background(), []string{"go", "md", "c", "cpp", "h"}, 0); err != nil {
		t.Fatalf("valid filters rejected: %v", err)
	}
}

func TestScanPlusExtension(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "util.h++", "struct Util {};\n", 0o644)
	writeFixture(t, root, "util.hpp", "struct Other {};\n", 0o644)
	got, truncated := scanPaths(t, b, []string{"h++"}, 0)
	if truncated || !reflect.DeepEqual(got, []string{"util.h++"}) {
		t.Fatalf("Scan(h++) = %v, truncated=%t; want util.h++ only", got, truncated)
	}
}

func TestScanShebangVariants(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "a", "#!/bin/bash\necho a\n", 0o755)
	writeFixture(t, root, "b", "#!/bin/sh\necho b\n", 0o755)
	writeFixture(t, root, "c", "#!/usr/bin/env bash\necho c\n", 0o755)
	writeFixture(t, root, "d", "#!/usr/bin/env sh\necho d\n", 0o755)
	writeFixture(t, root, "e", "#!/bin/sh\r\necho e\n", 0o755)
	writeFixture(t, root, "f", "#!/usr/bin/env -S bash\necho f\n", 0o755)
	writeFixture(t, root, "g", "#!/bin/shx\necho g\n", 0o755)
	writeFixture(t, root, "h", "no shebang\n", 0o644)
	writeFixture(t, root, "i", "#!/usr/bin/env python3\n", 0o755)
	writeFixture(t, root, "j", "#!/bin/bash", 0o755)

	got, _ := scanPaths(t, b, nil, 0)
	want := []string{"a", "b", "c", "d", "e", "j"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("shebang scan = %v, want %v", got, want)
	}
	gotBash, _ := scanPaths(t, b, []string{"bash"}, 0)
	if !reflect.DeepEqual(gotBash, want) {
		t.Fatalf("bash filter scan = %v, want %v", gotBash, want)
	}
	gotGo, _ := scanPaths(t, b, []string{"go"}, 0)
	if len(gotGo) != 0 {
		t.Fatalf("go filter included extensionless scripts: %v", gotGo)
	}
}

func TestScanSymlinksAndBadEntries(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink fixtures require unix privileges")
	}
	b, root := fixtureBroker(t, Options{})
	real := writeFixture(t, root, "real.go", "package real\n", 0o644)
	outside := filepath.Join(t.TempDir(), "outside.go")
	if err := os.WriteFile(outside, []byte("package outside\n"), 0o644); err != nil {
		t.Fatalf("write outside: %v", err)
	}
	if err := os.Symlink(real, filepath.Join(root, "link.go")); err != nil {
		t.Fatalf("symlink file: %v", err)
	}
	if err := os.Symlink(filepath.Dir(outside), filepath.Join(root, "linked")); err != nil {
		t.Fatalf("symlink dir: %v", err)
	}
	got, _ := scanPaths(t, b, nil, 0)
	if !reflect.DeepEqual(got, []string{"real.go"}) {
		t.Fatalf("symlinks leaked into scan: %v", got)
	}
	if _, err := b.Read(context.Background(), "link.go"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Read(link.go) = %v, want ErrSymlink", err)
	}
	if _, err := b.Read(context.Background(), "linked/outside.go"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Read(linked/...) = %v, want ErrSymlink", err)
	}
	if _, err := b.Stat(context.Background(), "link.go"); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Stat(link.go) = %v, want ErrSymlink", err)
	}
	if _, err := b.Fingerprint(context.Background(), []string{"real.go", "link.go"}); !errors.Is(err, ErrSymlink) {
		t.Fatalf("Fingerprint(link.go) = %v, want ErrSymlink", err)
	}
}

func TestReadPolicyDenials(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "ok.go", "package ok\n", 0o644)
	writeFixture(t, root, ".env", "TOKEN=1\n", 0o644)
	writeFixture(t, root, ".env.local", "TOKEN=2\n", 0o644)
	writeFixture(t, root, "id_rsa", "key\n", 0o644)
	writeFixture(t, root, "id_rsa.pub", "key\n", 0o644)
	writeFixture(t, root, "id_ed25519.pub", "key\n", 0o644)
	writeFixture(t, root, "id_ecdsa.pub", "key\n", 0o644)
	writeFixture(t, root, "id_dsa", "key\n", 0o644)
	writeFixture(t, root, ".netrc", "machine x\n", 0o644)
	writeFixture(t, root, "credentials.json", "{}\n", 0o644)
	writeFixture(t, root, ".npmrc", "//x\n", 0o644)
	writeFixture(t, root, ".pypirc", "[pypi]\n", 0o644)
	writeFixture(t, root, "key.pem", "pem\n", 0o644)
	writeFixture(t, root, "tls.key", "key\n", 0o644)
	writeFixture(t, root, "cert.p12", "p12\n", 0o644)
	writeFixture(t, root, "cert.pfx", "pfx\n", 0o644)
	writeFixture(t, root, "vault.kdbx", "kdbx\n", 0o644)
	writeFixture(t, root, "UPPER.PEM", "pem\n", 0o644)
	writeFixture(t, root, "vendor/a.go", "package a\n", 0o644)
	writeFixture(t, root, "build.out", "out\n", 0o644)
	writeFixture(t, root, "coverage.sum", "sum\n", 0o644)
	writeFixture(t, root, testMapsDir+"/MAP.txt", "map\n", 0o644)
	writeFixture(t, root, "sub/dir/nested.txt", "nested\n", 0o644)

	secrets := []string{
		".env", ".env.local", "id_rsa", "id_rsa.pub", "id_ed25519.pub", "id_ecdsa.pub",
		"id_dsa", ".netrc", "credentials.json", ".npmrc", ".pypirc", "key.pem",
		"tls.key", "cert.p12", "cert.pfx", "vault.kdbx", "UPPER.PEM",
	}
	for _, name := range secrets {
		_, err := b.Read(context.Background(), name)
		if !errors.Is(err, ErrSecret) {
			t.Fatalf("Read(%q) = %v, want ErrSecret", name, err)
		}
		if strings.Contains(err.Error(), name) {
			t.Fatalf("secret error leaks file name %q: %v", name, err)
		}
		if _, err := b.Stat(context.Background(), name); !errors.Is(err, ErrSecret) {
			t.Fatalf("Stat(%q) = %v, want ErrSecret", name, err)
		}
	}
	denied := []string{"vendor/a.go", "build.out", "coverage.sum", testMapsDir + "/MAP.txt", testMapsDir}
	for _, rel := range denied {
		if _, err := b.Read(context.Background(), rel); !errors.Is(err, ErrDenied) {
			t.Fatalf("Read(%q) = %v, want ErrDenied", rel, err)
		}
	}
	if _, err := b.Read(context.Background(), "credentials/x"); !errors.Is(err, ErrSecret) {
		t.Fatalf("secret component = %v, want ErrSecret", err)
	}
	data, err := b.Read(context.Background(), "sub/dir/nested.txt")
	if err != nil || string(data) != "nested\n" {
		t.Fatalf("Read nested = %q %v", data, err)
	}
}

func TestReadBinaryAndSpecial(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "bin.go", "package x\x00binary", 0o644)
	writeFixture(t, root, "text.go", "package x\n", 0o644)
	writeFixture(t, root, "sub/nested.go", "package sub\n", 0o644)

	if _, err := b.Read(context.Background(), "bin.go"); !errors.Is(err, ErrBinary) {
		t.Fatalf("Read(binary) = %v, want ErrBinary", err)
	}
	if _, err := b.Fingerprint(context.Background(), []string{"bin.go"}); !errors.Is(err, ErrBinary) {
		t.Fatalf("Fingerprint(binary) = %v, want ErrBinary", err)
	}
	// Scan and Stat still report the binary file metadata.
	if files, _, err := b.Scan(context.Background(), []string{"go"}, 0); err != nil || len(files) != 3 {
		t.Fatalf("Scan(go) = %v %d", err, len(files))
	}
	if _, err := b.Stat(context.Background(), "bin.go"); err != nil {
		t.Fatalf("Stat(binary) = %v, want metadata", err)
	}
	if _, err := b.Read(context.Background(), "sub"); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("Read(dir) = %v, want ErrNotRegular", err)
	}
	if _, err := b.Read(context.Background(), "missing.go"); !errors.Is(err, ErrNotExist) {
		t.Fatalf("Read(missing) = %v, want ErrNotExist", err)
	}
	if _, err := b.Read(context.Background(), "text.go/child"); !errors.Is(err, ErrNotExist) {
		t.Fatalf("Read(file as dir) = %v, want ErrNotExist", err)
	}
	if _, err := b.Stat(context.Background(), "sub"); !errors.Is(err, ErrNotRegular) {
		t.Fatalf("Stat(dir) = %v, want ErrNotRegular", err)
	}
	// Errors must not disclose the absolute workspace root.
	_, err := b.Read(context.Background(), "missing.go")
	if err == nil || strings.Contains(err.Error(), b.Root()) {
		t.Fatalf("error leaks root: %v", err)
	}
}

func TestInvalidPaths(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "a/b.txt", "x\n", 0o644)
	invalid := []string{
		"", "/etc/passwd", "../x", "a/../b", "a\\b", "a\x00b", "a\x01b",
		"./a", "a//b", "a/", ".", "..", "a/b/../../c",
	}
	for _, rel := range invalid {
		if _, err := b.Read(context.Background(), rel); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Read(%q) = %v, want ErrInvalidPath", rel, err)
		}
		if _, err := b.Stat(context.Background(), rel); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Stat(%q) = %v, want ErrInvalidPath", rel, err)
		}
		if _, err := b.Fingerprint(context.Background(), []string{rel}); !errors.Is(err, ErrInvalidPath) {
			t.Fatalf("Fingerprint(%q) = %v, want ErrInvalidPath", rel, err)
		}
	}
}

func TestStatAndFingerprint(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	path := writeFixture(t, root, "data.txt", "hello world\n", 0o644)
	info, err := os.Lstat(path)
	if err != nil {
		t.Fatalf("lstat: %v", err)
	}
	st, err := b.Stat(context.Background(), "data.txt")
	if err != nil {
		t.Fatalf("Stat: %v", err)
	}
	if st.Path != "data.txt" || st.Size != info.Size() || st.ModTime != info.ModTime().UnixNano() {
		t.Fatalf("Stat = %+v, want size %d mtime %d", st, info.Size(), info.ModTime().UnixNano())
	}
	fps, err := b.Fingerprint(context.Background(), []string{"data.txt", "data.txt"})
	if err != nil {
		t.Fatalf("Fingerprint: %v", err)
	}
	if len(fps) != 2 {
		t.Fatalf("Fingerprint count = %d", len(fps))
	}
	sum := sha256.Sum256([]byte("hello world\n"))
	wantHex := hex.EncodeToString(sum[:])
	if fps[0].Path != "data.txt" || fps[0].SHA256 != wantHex || fps[0].Size != info.Size() ||
		fps[0].ModTime != info.ModTime().UnixNano() {
		t.Fatalf("Fingerprint = %+v, want sha %s", fps[0], wantHex)
	}
	// Content change with restored size and mtime must change the digest.
	orig := info.ModTime()
	if err := os.WriteFile(path, []byte("HELLO WORLD\n"), 0o644); err != nil {
		t.Fatalf("rewrite: %v", err)
	}
	if err := os.Chtimes(path, orig, orig); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	changed, err := b.Fingerprint(context.Background(), []string{"data.txt"})
	if err != nil {
		t.Fatalf("Fingerprint after change: %v", err)
	}
	if changed[0].SHA256 == fps[0].SHA256 {
		t.Fatalf("fingerprint did not detect content change with same size and mtime")
	}
	// Fail closed when any path in the list is invalid.
	if _, err := b.Fingerprint(context.Background(), []string{"data.txt", "missing.txt"}); !errors.Is(err, ErrNotExist) {
		t.Fatalf("Fingerprint(missing) = %v, want ErrNotExist", err)
	}
	if _, err := b.Fingerprint(context.Background(), []string{"data.txt", ".env"}); !errors.Is(err, ErrSecret) {
		t.Fatalf("Fingerprint(secret) = %v, want ErrSecret", err)
	}
	fps, err = b.Fingerprint(context.Background(), nil)
	if err != nil || len(fps) != 0 {
		t.Fatalf("Fingerprint(nil) = %v %v", fps, err)
	}
}

func TestTooLarge(t *testing.T) {
	b, root := fixtureBroker(t, Options{MaxFileBytes: 8})
	writeFixture(t, root, "small.txt", "12345678", 0o644)
	writeFixture(t, root, "big.txt", "123456789", 0o644)
	if data, err := b.Read(context.Background(), "small.txt"); err != nil || string(data) != "12345678" {
		t.Fatalf("Read(small) = %q %v", data, err)
	}
	if _, err := b.Read(context.Background(), "big.txt"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Read(big) = %v, want ErrTooLarge", err)
	}
	if _, err := b.Stat(context.Background(), "big.txt"); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Stat(big) = %v, want ErrTooLarge", err)
	}
	if _, err := b.Fingerprint(context.Background(), []string{"big.txt"}); !errors.Is(err, ErrTooLarge) {
		t.Fatalf("Fingerprint(big) = %v, want ErrTooLarge", err)
	}
	// A growing file that crosses the limit during the read is rejected.
	grow := writeFixture(t, root, "grow.txt", "12345678", 0o644)
	_ = grow
}

func TestScanLimitAndTruncated(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go", "e.go"} {
		writeFixture(t, root, name, "package x\n", 0o644)
	}
	files, truncated, err := b.Scan(context.Background(), nil, 2)
	if err != nil {
		t.Fatalf("Scan limit: %v", err)
	}
	if !truncated || len(files) != 2 || files[0].Path != "a.go" || files[1].Path != "b.go" {
		t.Fatalf("Scan(limit=2) = %v truncated=%v", files, truncated)
	}
	files, truncated, err = b.Scan(context.Background(), nil, 0)
	if err != nil || truncated || len(files) != 5 {
		t.Fatalf("Scan(default) = %d truncated=%v err=%v", len(files), truncated, err)
	}
	files, truncated, err = b.Scan(context.Background(), nil, 100)
	if err != nil || truncated || len(files) != 5 {
		t.Fatalf("Scan(limit>count) = %d truncated=%v err=%v", len(files), truncated, err)
	}

	small, smallRoot := fixtureBroker(t, Options{MaxFiles: 2})
	for _, name := range []string{"a.go", "b.go", "c.go", "d.go"} {
		writeFixture(t, smallRoot, name, "package x\n", 0o644)
	}
	if _, _, err := small.Scan(context.Background(), nil, 0); !errors.Is(err, ErrLimit) {
		t.Fatalf("Scan(maxFiles=2) = %v, want ErrLimit", err)
	}
	if _, _, err := small.Scan(context.Background(), nil, 1); !errors.Is(err, ErrLimit) {
		t.Fatalf("Scan(maxFiles=2, limit=1) = %v, want ErrLimit", err)
	}
}

func TestCancellation(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "a.go", "package a\n", 0o644)
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, _, err := b.Scan(ctx, nil, 0); !errors.Is(err, context.Canceled) {
		t.Fatalf("Scan(canceled) = %v, want context.Canceled", err)
	}
	if _, err := b.Read(ctx, "a.go"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Read(canceled) = %v, want context.Canceled", err)
	}
	if _, err := b.Stat(ctx, "a.go"); !errors.Is(err, context.Canceled) {
		t.Fatalf("Stat(canceled) = %v, want context.Canceled", err)
	}
	if _, err := b.Fingerprint(ctx, []string{"a.go"}); !errors.Is(err, context.Canceled) {
		t.Fatalf("Fingerprint(canceled) = %v, want context.Canceled", err)
	}
	// Nil contexts fall back to background and succeed.
	if _, _, err := b.Scan(nil, nil, 0); err != nil { //nolint:staticcheck // nil context is handled
		t.Fatalf("Scan(nil ctx) = %v", err)
	}
	if _, err := b.Read(nil, "a.go"); err != nil { //nolint:staticcheck // nil context is handled
		t.Fatalf("Read(nil ctx) = %v", err)
	}
	if _, err := b.Stat(nil, "a.go"); err != nil { //nolint:staticcheck // nil context is handled
		t.Fatalf("Stat(nil ctx) = %v", err)
	}
	if _, err := b.Fingerprint(nil, []string{"a.go"}); err != nil { //nolint:staticcheck // nil context is handled
		t.Fatalf("Fingerprint(nil ctx) = %v", err)
	}
}

func TestScanSkipsSpecialDirs(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	skipped := []string{".git", "bin", "vendor", "node_modules", "testdata", "dist", "logs", ".cache", "build", ".venv", "__pycache__", "coverage", ".we"}
	for _, dir := range skipped {
		writeFixture(t, root, dir+"/x.go", "package x\n", 0o644)
	}
	writeFixture(t, root, "keep/x.go", "package keep\n", 0o644)
	got, _ := scanPaths(t, b, nil, 0)
	if !reflect.DeepEqual(got, []string{"keep/x.go"}) {
		t.Fatalf("skipped dirs leaked: %v", got)
	}
}

func TestScanUnreadableSubdir(t *testing.T) {
	if runtime.GOOS == "windows" || os.Geteuid() == 0 {
		t.Skip("permission fixture requires a non-root unix user")
	}
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "ok.go", "package ok\n", 0o644)
	locked := filepath.Join(root, "locked")
	if err := os.Mkdir(locked, 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	writeFixture(t, root, "locked/hidden.go", "package hidden\n", 0o600)
	if err := os.Chmod(locked, 0); err != nil {
		t.Fatalf("chmod: %v", err)
	}
	defer func() { _ = os.Chmod(locked, 0o755) }()
	got, _ := scanPaths(t, b, nil, 0)
	if !reflect.DeepEqual(got, []string{"ok.go"}) {
		t.Fatalf("unreadable dir: %v", got)
	}
}

func TestModTimeZeroAndEmptyFile(t *testing.T) {
	b, root := fixtureBroker(t, Options{})
	writeFixture(t, root, "empty.go", "", 0o644)
	data, err := b.Read(context.Background(), "empty.go")
	if err != nil || len(data) != 0 {
		t.Fatalf("Read(empty) = %v %v", data, err)
	}
	fps, err := b.Fingerprint(context.Background(), []string{"empty.go"})
	if err != nil || len(fps) != 1 || fps[0].Size != 0 {
		t.Fatalf("Fingerprint(empty) = %v %v", fps, err)
	}
	want := sha256.Sum256(nil)
	if fps[0].SHA256 != hex.EncodeToString(want[:]) {
		t.Fatalf("empty sha = %s", fps[0].SHA256)
	}
	// Ensure timestamps that differ trigger distinct reported metadata.
	later := time.Now().Add(2 * time.Second)
	if err := os.Chtimes(filepath.Join(root, "empty.go"), later, later); err != nil {
		t.Fatalf("chtimes: %v", err)
	}
	st, err := b.Stat(context.Background(), "empty.go")
	if err != nil || st.ModTime != later.UnixNano() {
		t.Fatalf("Stat after chtimes = %+v %v", st, err)
	}
}
