// File: "rotating_test.go"

package log

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

func TestRotatingWriterLazyAndMode(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs", "ext")
	w, err := NewRotatingWriter(dir, "demo.log", RotationConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(dir); !os.IsNotExist(err) {
		t.Fatalf("dir created before write: %v", err)
	}
	if _, err := w.Write([]byte("line-one\n")); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "demo.log")
	fi, err := os.Stat(path)
	if err != nil {
		t.Fatal(err)
	}
	if fi.Mode().Perm() != 0o600 {
		t.Fatalf("log file mode = %o", fi.Mode().Perm())
	}
	di, err := os.Stat(dir)
	if err != nil || di.Mode().Perm() != 0o700 {
		t.Fatalf("log dir mode = %v %v", di, err)
	}
	data, _ := os.ReadFile(path)
	if string(data) != "line-one\n" {
		t.Fatalf("content = %q", data)
	}
}

func TestRotatingWriterRotationAndPrune(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	w, err := NewRotatingWriter(dir, "app.log", RotationConfig{MaxSizeMB: 1, MaxAgeDays: 10, MaxBackups: 2})
	if err != nil {
		t.Fatal(err)
	}
	w.maxBytes = 20
	base := time.Date(2026, 12, 23, 1, 2, 3, 0, time.UTC)
	step := 0
	w.now = func() time.Time {
		step++
		return base.Add(time.Duration(step) * time.Second)
	}
	for i := 0; i < 10; i++ {
		if _, err := w.Write([]byte(fmt.Sprintf("record-%02d\n", i))); err != nil {
			t.Fatal(err)
		}
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	var backups []string
	for _, e := range entries {
		if strings.HasPrefix(e.Name(), "app.log.") && e.Name() != "app.log.lock" {
			backups = append(backups, e.Name())
		}
	}
	if len(backups) != 2 {
		t.Fatalf("backups = %v, want 2 (MaxBackups)", backups)
	}
	data, _ := os.ReadFile(filepath.Join(dir, "app.log"))
	if !strings.Contains(string(data), "record-09") || len(data) > int(w.maxBytes) {
		t.Fatalf("current log = %q", data)
	}
}

func TestRotatingWriterPrunesAge(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	old := filepath.Join(dir, "app.log.20200101-000000.000000000")
	if err := os.WriteFile(old, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	past := time.Now().Add(-72 * time.Hour)
	if err := os.Chtimes(old, past, past); err != nil {
		t.Fatal(err)
	}
	w, err := NewRotatingWriter(dir, "app.log", RotationConfig{MaxSizeMB: 1, MaxAgeDays: 1, MaxBackups: 5})
	if err != nil {
		t.Fatal(err)
	}
	w.maxBytes = 5
	if _, err := w.Write([]byte("first\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("second\n")); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(old); !os.IsNotExist(err) {
		t.Fatalf("old backup not pruned: %v", err)
	}
}

func TestRotatingWriterRejectsSymlink(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		t.Fatal(err)
	}
	target := filepath.Join(t.TempDir(), "target")
	if err := os.WriteFile(target, nil, 0o600); err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(dir, "app.log")
	if err := os.Symlink(target, path); err != nil {
		t.Skip(err)
	}
	w, err := NewRotatingWriter(dir, "app.log", RotationConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x\n")); err == nil {
		t.Fatal("followed symlink log file")
	}
	if data, _ := os.ReadFile(target); len(data) != 0 {
		t.Fatalf("wrote through symlink: %q", data)
	}
}

func TestRotatingWriterRejectsSymlinkDir(t *testing.T) {
	base := t.TempDir()
	realDir := filepath.Join(base, "real")
	if err := os.MkdirAll(realDir, 0o700); err != nil {
		t.Fatal(err)
	}
	linkDir := filepath.Join(base, "logs")
	if err := os.Symlink(realDir, linkDir); err != nil {
		t.Skip(err)
	}
	w, err := NewRotatingWriter(linkDir, "app.log", RotationConfig{})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write([]byte("x\n")); err == nil {
		t.Fatal("wrote into symlink log dir")
	}
	if entries, _ := os.ReadDir(realDir); len(entries) != 0 {
		t.Fatalf("files written through symlink dir: %v", entries)
	}
}

func TestRotatingWriterConcurrentRecords(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "logs")
	rot := RotationConfig{MaxSizeMB: 1, MaxAgeDays: 10, MaxBackups: 5}
	w1, err := NewRotatingWriter(dir, "app.log", rot)
	if err != nil {
		t.Fatal(err)
	}
	w2, err := NewRotatingWriter(dir, "app.log", rot)
	if err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 2; i++ {
		wg.Add(1)
		w := w1
		if i == 1 {
			w = w2
		}
		go func(idx int, w *RotatingWriter) {
			defer wg.Done()
			for j := 0; j < 100; j++ {
				if _, err := w.Write([]byte(fmt.Sprintf("writer-%d-record-%03d\n", idx, j))); err != nil {
					t.Errorf("write: %v", err)
					return
				}
			}
		}(i, w)
	}
	wg.Wait()
	data, err := os.ReadFile(filepath.Join(dir, "app.log"))
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(data)), "\n")
	if len(lines) != 200 {
		t.Fatalf("lines = %d, want 200", len(lines))
	}
	seen := map[string]bool{}
	for _, line := range lines {
		if !strings.HasPrefix(line, "writer-") || !strings.Contains(line, "-record-") {
			t.Fatalf("torn record: %q", line)
		}
		seen[line] = true
	}
	if len(seen) != 200 {
		t.Fatalf("unique lines = %d, want 200", len(seen))
	}
}

func TestNewWriterLoggerFormatsAndMulti(t *testing.T) {
	var jsonBuf, textBuf strings.Builder
	jl := NewWriterLogger("debug", "json", &jsonBuf)
	jl.Debug("json-marker", "key", "value")
	if !strings.Contains(jsonBuf.String(), `"msg":"json-marker"`) {
		t.Fatalf("json output = %q", jsonBuf.String())
	}
	tl := NewWriterLogger("warn", "logfmt", &textBuf)
	tl.Info("filtered-info")
	if textBuf.Len() != 0 {
		t.Fatalf("info not filtered at warn level: %q", textBuf.String())
	}
	tl.Warn("warn-marker", "k", 1)
	if !strings.Contains(textBuf.String(), "warn-marker") || !strings.Contains(textBuf.String(), "k=1") {
		t.Fatalf("logfmt output = %q", textBuf.String())
	}
	var multiDebug, multiWarn strings.Builder
	m := Multi(New("debug", &multiDebug), New("warn", &multiWarn))
	m.Debug("d-marker")
	m.Warn("w-marker")
	if !strings.Contains(multiDebug.String(), "d-marker") || !strings.Contains(multiDebug.String(), "w-marker") {
		t.Fatalf("multi debug = %q", multiDebug.String())
	}
	if strings.Contains(multiWarn.String(), "d-marker") || !strings.Contains(multiWarn.String(), "w-marker") {
		t.Fatalf("multi warn = %q", multiWarn.String())
	}
}

func TestRotatingWriterGlobalBudget(t *testing.T) {
	root := filepath.Join(t.TempDir(), "logs")
	ext := filepath.Join(root, "ext")
	if err := os.MkdirAll(ext, 0o700); err != nil {
		t.Fatal(err)
	}
	chunk := func(n int) []byte { return []byte(strings.Repeat("x", n)) }
	write := func(path string, data []byte) {
		t.Helper()
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write(filepath.Join(root, "we.log"), chunk(100*1024))
	write(filepath.Join(ext, "a.log"), chunk(400*1024))
	backup := filepath.Join(ext, "a.log.20260101-000000.000000000")
	write(backup, chunk(400*1024))
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(backup, past, past); err != nil {
		t.Fatal(err)
	}
	w, err := NewRotatingWriterBudget(ext, "b.log", RotationConfig{MaxSizeMB: 10, MaxTotalMB: 1}, root)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := w.Write(chunk(200 * 1024)); err != nil {
		t.Fatalf("write under budget after prune: %v", err)
	}
	if _, err := os.Stat(backup); !os.IsNotExist(err) {
		t.Fatalf("old backup not pruned: %v", err)
	}
	if _, err := w.Write(chunk(400 * 1024)); err == nil {
		t.Fatal("write over global budget succeeded")
	}
	fi, err := os.Stat(filepath.Join(ext, "b.log"))
	if err != nil || fi.Size() != 200*1024 {
		t.Fatalf("b.log size = %v %v, want 200 KiB", fi, err)
	}
}

// EOF: "rotating_test.go"
