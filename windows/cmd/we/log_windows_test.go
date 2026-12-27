// File: "log_windows_test.go"

//go:build windows

package main

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
	"time"

	"github.com/azorg/we/internal/log"
)

const recordsPerProcess = 100

func TestWindowsLogWriterHelper(t *testing.T) {
	if flag.NArg() != 2 || flag.Arg(0) != "log-writer" {
		t.Skip("subprocess only")
	}
	id := flag.Arg(1)
	if id != "a" && id != "b" {
		t.Fatal("invalid writer ID")
	}
	w, err := log.NewRotatingWriter("logs", "shared.log", log.RotationConfig{MaxSizeMB: 1})
	if err != nil {
		t.Fatal(err)
	}

	// Both processes must reach the barrier before either starts writing.
	if err := os.Mkdir(id, 0o700); err != nil {
		t.Fatal(err)
	}
	peer := "a"
	if id == peer {
		peer = "b"
	}
	deadline := time.Now().Add(15 * time.Second)
	for {
		if _, err := os.Stat(peer); err == nil {
			break
		} else if !os.IsNotExist(err) {
			t.Fatal(err)
		}
		if time.Now().After(deadline) {
			t.Fatal("peer did not reach the barrier")
		}
		time.Sleep(time.Millisecond)
	}
	for i := range recordsPerProcess {
		record := fmt.Appendf(nil, "%s:%03d\n", id, i)
		if n, err := w.Write(record); err != nil || n != len(record) {
			t.Fatalf("record %d: wrote %d bytes: %v", i, n, err)
		}
	}
}

func TestWindowsLogConcurrentProcesses(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithTimeout(t.Context(), 45*time.Second)
	defer cancel()
	var children []*exec.Cmd
	want := make(map[string]bool)
	for _, id := range []string{"a", "b"} {
		cmd := exec.CommandContext(ctx, exe, "-test.run=^TestWindowsLogWriterHelper$", "-test.timeout=40s", "--", "log-writer", id)
		cmd.Dir = dir
		cmd.Stdout, cmd.Stderr = os.Stdout, os.Stderr
		if err := cmd.Start(); err != nil {
			cancel()
			t.Errorf("start writer %s: %v", id, err)
			break
		}
		children = append(children, cmd)
		for i := range recordsPerProcess {
			want[fmt.Sprintf("%s:%03d\n", id, i)] = true
		}
	}
	for _, cmd := range children {
		if err := cmd.Wait(); err != nil {
			cancel()
			t.Errorf("writer failed: %v", err)
		}
	}
	if t.Failed() {
		return
	}

	// The entire workload fits below the rotation threshold in the active file.
	f, err := os.Open(filepath.Join(dir, "logs", "shared.log"))
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		t.Fatal(err)
	}
	var record [len("a:000\n")]byte
	if !info.Mode().IsRegular() || info.Size() != int64(len(want)*len(record)) {
		t.Fatalf("unexpected log mode or size: %v, %d bytes", info.Mode(), info.Size())
	}
	for len(want) > 0 {
		if _, err := io.ReadFull(f, record[:]); err != nil {
			t.Fatal(err)
		}
		if !want[string(record[:])] {
			t.Fatalf("duplicate or corrupt record: %q", record[:])
		}
		delete(want, string(record[:]))
	}
}

// EOF: "log_windows_test.go"
