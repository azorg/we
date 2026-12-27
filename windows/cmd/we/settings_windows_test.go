// File: "settings_windows_test.go"

package main

import (
	"bytes"
	"errors"
	"os"
	"path/filepath"
	"syscall"
	"testing"

	"github.com/azorg/we/internal/config"
)

func TestWindowsSettingsLockedReplacement(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "Мои настройки")
	path := filepath.Join(dir, "config.yaml")
	cfg := config.Default()
	if err := config.SaveSettings(path, cfg, true); err != nil {
		t.Fatal(err)
	}
	original, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	name, err := syscall.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	// Allow ordinary reads and writes but deny replacement until close.
	h, err := syscall.CreateFile(name, syscall.GENERIC_READ, syscall.FILE_SHARE_READ|syscall.FILE_SHARE_WRITE,
		nil, syscall.OPEN_EXISTING, syscall.FILE_ATTRIBUTE_NORMAL, 0)
	if err != nil {
		t.Fatal(err)
	}
	cfg.QuietStartup = "header"
	saveErr := config.SaveSettings(path, cfg, true)
	if err := syscall.CloseHandle(h); err != nil {
		t.Fatal(err)
	}
	var renameErr *os.LinkError
	if !errors.As(saveErr, &renameErr) || renameErr.Op != "rename" {
		t.Fatalf("expected blocked replacement at rename, got %v", saveErr)
	}
	after, err := os.ReadFile(path)
	if err != nil || !bytes.Equal(after, original) {
		t.Fatalf("original settings not preserved: %v", err)
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatal(err)
	}
	for _, entry := range entries {
		if filepath.Ext(entry.Name()) == ".tmp" {
			t.Errorf("temporary file left after failure: %s", entry.Name())
		}
	}
	if err := config.SaveSettings(path, cfg, true); err != nil {
		t.Fatal(err)
	}
	got, err := config.LoadFile(path)
	if err != nil || got.QuietStartup != cfg.QuietStartup {
		t.Fatalf("settings not updated after close: %v", err)
	}
	if _, err := os.Stat(config.ModelsPathFor(path)); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("unexpected models file or stat error: %v", err)
	}
}

// EOF: "settings_windows_test.go"
