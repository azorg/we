// File: "cancel_windows_test.go"

package main

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

// TestMain doubles as a local shell fixture. No installed shell is required.
func TestMain(m *testing.M) {
	exe, err := os.Executable()
	if err == nil && filepath.Base(exe) == "bash.exe" {
		if len(os.Args) == 3 && os.Args[1] == "-lc" && os.Args[2] == "success" {
			fmt.Println("shell completed")
			os.Exit(0)
		}
		if len(os.Args) == 3 && os.Args[1] == "-lc" && os.Args[2] == "fixture" {
			child := exec.Command(exe, "child")
			child.Stdout, child.Stderr = os.Stdout, os.Stderr
			if err := child.Run(); err != nil {
				os.Exit(2)
			}
			os.Exit(0)
		}
		if len(os.Args) == 2 && os.Args[1] == "child" {
			if err := os.WriteFile("child.pid", []byte(strconv.Itoa(os.Getpid())), 0o600); err != nil {
				os.Exit(3)
			}
			fmt.Println("child started")
			time.Sleep(15 * time.Second)
			os.Exit(0)
		}
		os.Exit(4)
	}
	installPlatform()
	os.Exit(m.Run())
}

func TestWindowsCancelTree(t *testing.T) {
	dir := t.TempDir()
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	data, err := os.ReadFile(exe)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "bash.exe"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	registry := tools.NewBuiltins()
	cmd := json.RawMessage(`{"command":"success"}`)
	result, err := registry.Execute(t.Context(), dir, "bash", cmd)
	if err != nil || result.IsError || strings.TrimSpace(result.Output) != "shell completed" {
		t.Fatalf("normal shell completion: %+v, %v", result, err)
	}
	early, stop := context.WithCancel(t.Context())
	stop()
	result, err = registry.Execute(early, dir, "bash", cmd)
	if err == nil && (!result.IsError || strings.Contains(result.Output, "shell completed")) {
		t.Fatalf("pre-cancelled command ran: %+v", result)
	}
	t.Run("cancel", func(t *testing.T) { checkTree(t, false) })
	t.Run("timeout", func(t *testing.T) { checkTree(t, true) })
}

func checkTree(t *testing.T, timeout bool) {
	dir := t.TempDir()
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	defer cancel()
	input := json.RawMessage(`{"command":"fixture"}`)
	cause := "cause: context canceled"
	if timeout {
		input = json.RawMessage(`{"command":"fixture","timeout_ms":1500}`)
		cause = "cause: context deadline exceeded"
	}
	done := make(chan tools.Result, 1)
	go func() {
		result, err := tools.NewBuiltins().Execute(ctx, dir, "bash", input)
		if err != nil {
			result.Output = err.Error()
		}
		done <- result
	}()
	var pid uint64
	for pid == 0 {
		select {
		case r := <-done:
			t.Fatalf("command exited before child startup: %s", r.Output)
		case <-ctx.Done():
			t.Fatal("child startup timed out")
		case <-time.After(20 * time.Millisecond):
			b, _ := os.ReadFile(filepath.Join(dir, "child.pid"))
			pid, _ = strconv.ParseUint(string(b), 10, 32)
		}
	}
	h, err := syscall.OpenProcess(syscall.SYNCHRONIZE|syscall.PROCESS_TERMINATE, false, uint32(pid))
	if err != nil {
		t.Fatal(err)
	}
	defer syscall.CloseHandle(h)
	defer syscall.TerminateProcess(h, 1)
	if !timeout {
		cancel()
	}
	select {
	case r := <-done:
		if !r.IsError || !strings.Contains(r.Output, cause) {
			t.Fatalf("wrong cancellation result: %s", r.Output)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("command did not release inherited streams")
	}
	if status, err := syscall.WaitForSingleObject(h, 1500); err != nil || status != syscall.WAIT_OBJECT_0 {
		t.Fatalf("child survived cancellation: status=%d err=%v", status, err)
	}
}

// EOF: "cancel_windows_test.go"
