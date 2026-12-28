// File: "store_linux_test.go"

//go:build linux

package idx

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// writeStoreFixture creates a minimal workspace for store security tests.
func writeStoreFixture(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeFile(t, root, "go.mod", "module example.com/sec\n\ngo 1.27.0\n")
	writeFile(t, root, "main.go", "package sec\n\nfunc Probe() {}\n")
	return root
}

// TestStoreLinuxCreationAndRefusals checks private layout and fail-closed boundaries.
func TestStoreLinuxCreationAndRefusals(t *testing.T) {
	root := writeStoreFixture(t)
	t.Run("private_layout_and_missing_read_only", func(t *testing.T) {
		base := t.TempDir()
		t.Setenv("WEIDX_CACHE", base)
		if ok, msg, err := Check(root); err != nil || ok || !strings.HasPrefix(msg, "index missing") {
			t.Fatalf("Check missing = %v, %q, %v", ok, msg, err)
		}
		if entries, err := os.ReadDir(base); err != nil || len(entries) != 0 {
			t.Fatalf("read-only check created artifacts: %v, %v", entries, err)
		}
		if _, err := Load(root); err == nil {
			t.Fatal("Load on missing store succeeded")
		}
		if _, err := Build(root); err != nil {
			t.Fatal(err)
		}
		cache, err := CachePath(root)
		if err != nil {
			t.Fatal(err)
		}
		dirInfo, err := os.Lstat(filepath.Dir(cache))
		if err != nil || dirInfo.Mode().Perm() != 0o700 {
			t.Fatalf("store dir = %v, %v; want 0700", dirInfo, err)
		}
		fileInfo, err := os.Lstat(cache)
		if err != nil || !fileInfo.Mode().IsRegular() || fileInfo.Mode().Perm() != 0o600 {
			t.Fatalf("store file = %v, %v; want regular 0600", fileInfo, err)
		}
	})
	t.Run("symlink_ancestor", func(t *testing.T) {
		base := t.TempDir()
		target := t.TempDir()
		link := filepath.Join(base, "cache-link")
		if err := os.Symlink(target, link); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEIDX_CACHE", link)
		if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "boundary") {
			t.Fatalf("symlink ancestor Build = %v, want boundary error", err)
		}
		if _, err := os.Stat(filepath.Join(target, storeDirName)); !os.IsNotExist(err) {
			t.Fatalf("wrote through symlink ancestor: %v", err)
		}
	})
	t.Run("final_dir_wrong_mode", func(t *testing.T) {
		base := t.TempDir()
		t.Setenv("WEIDX_CACHE", base)
		cache, err := CachePath(root)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(cache)
		if err := os.MkdirAll(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(dir, 0o755); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "0700") {
			t.Fatalf("store dir 0755 Build = %v, want mode error", err)
		}
		if entries, err := os.ReadDir(dir); err != nil || len(entries) != 0 {
			t.Fatalf("wrote into insecure dir: %v, %v", entries, err)
		}
	})
	t.Run("final_dir_symlink", func(t *testing.T) {
		base := t.TempDir()
		target := t.TempDir()
		t.Setenv("WEIDX_CACHE", base)
		cache, err := CachePath(root)
		if err != nil {
			t.Fatal(err)
		}
		dir := filepath.Dir(cache)
		if err := os.Symlink(target, dir); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "symlink") {
			t.Fatalf("store dir symlink Build = %v, want boundary error", err)
		}
		if entries, err := os.ReadDir(target); err != nil || len(entries) != 0 {
			t.Fatalf("wrote through symlink dir: %v, %v", entries, err)
		}
	})
}

// TestStoreLinuxFilePolicy refuses wrong modes, links, owners and sidecars.
func TestStoreLinuxFilePolicy(t *testing.T) {
	root := writeStoreFixture(t)
	base := t.TempDir()
	t.Setenv("WEIDX_CACHE", base)
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	resetDB := func(t *testing.T) {
		t.Helper()
		if err := os.RemoveAll(filepath.Dir(cache)); err != nil {
			t.Fatal(err)
		}
		if _, err := Build(root); err != nil {
			t.Fatal(err)
		}
		if data, err := os.ReadFile(cache); err != nil || len(data) == 0 {
			t.Fatalf("reset fixture failed: %v", err)
		}
	}
	t.Run("db_wrong_mode", func(t *testing.T) {
		if err := os.Chmod(cache, 0o644); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Chmod(cache, 0o600) }()
		if _, _, err := Check(root); err == nil {
			t.Error("Check accepted 0644 database")
		}
		if _, err := Load(root); err == nil {
			t.Error("Load accepted 0644 database")
		}
		if _, err := Run(root, "sym", "Probe", 10); err == nil {
			t.Error("Run accepted 0644 database")
		}
		info, err := os.Lstat(cache)
		if err != nil || info.Mode().Perm() != 0o644 {
			t.Fatalf("database was silently repaired: %v, %v", info, err)
		}
	})
	t.Run("db_hardlink", func(t *testing.T) {
		link := filepath.Join(t.TempDir(), "hardlink.db")
		if err := os.Link(cache, link); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(link) }()
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "link count") {
			t.Fatalf("Load hardlinked db = %v, want link count error", err)
		}
		if _, err := Run(root, "sym", "Probe", 10); err == nil {
			t.Error("Run accepted hardlinked database")
		}
	})
	t.Run("db_symlink_read_refused_writer_replaces", func(t *testing.T) {
		victim := filepath.Join(t.TempDir(), "victim.db")
		const sentinel = "victim-data"
		if err := os.WriteFile(victim, []byte(sentinel), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(cache); err != nil {
			t.Fatal(err)
		}
		if err := os.Symlink(victim, cache); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root); err == nil {
			t.Error("Load followed database symlink")
		}
		if _, _, err := Check(root); err == nil {
			t.Error("Check accepted database symlink")
		}
		if _, err := LoadFresh(root); err != nil {
			t.Fatalf("refresh via symlink: %v", err)
		}
		if data, err := os.ReadFile(victim); err != nil || string(data) != sentinel {
			t.Fatalf("symlink victim changed: %q, %v", data, err)
		}
		info, err := os.Lstat(cache)
		if err != nil || !info.Mode().IsRegular() || info.Mode().Perm() != 0o600 {
			t.Fatalf("replaced store = %v, %v", info, err)
		}
		resetDB(t)
	})
	for _, suffix := range []string{"-journal", "-wal", "-shm"} {
		t.Run("sidecar_"+suffix, func(t *testing.T) {
			victim := filepath.Join(t.TempDir(), "victim")
			const sentinel = "sidecar-victim"
			if err := os.WriteFile(victim, []byte(sentinel), 0o600); err != nil {
				t.Fatal(err)
			}
			side := cache + suffix
			if err := os.Symlink(victim, side); err != nil {
				t.Fatal(err)
			}
			defer func() { _ = os.Remove(side) }()
			if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "boundary") {
				t.Fatalf("Load with %s symlink = %v, want boundary", suffix, err)
			}
			if _, err := Run(root, "sym", "Probe", 10); err == nil {
				t.Fatalf("Run with %s symlink succeeded", suffix)
			}
			if data, err := os.ReadFile(victim); err != nil || string(data) != sentinel {
				t.Fatalf("sidecar victim changed: %q, %v", data, err)
			}
		})
	}
	t.Run("sidecar_wrong_mode", func(t *testing.T) {
		side := cache + "-journal"
		if err := os.WriteFile(side, []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(side) }()
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "mode") {
			t.Fatalf("Load with 0644 journal = %v, want mode error", err)
		}
	})
	t.Run("wal_regular_rejected", func(t *testing.T) {
		side := cache + "-wal"
		if err := os.WriteFile(side, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		defer func() { _ = os.Remove(side) }()
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "WAL") {
			t.Fatalf("Load with WAL sidecar = %v, want refusal", err)
		}
	})
}

// TestStoreLinuxSizeLimit enforces combined database and journal limits.
func TestStoreLinuxSizeLimit(t *testing.T) {
	root := writeStoreFixture(t)
	t.Setenv("WEIDX_CACHE", t.TempDir())
	if _, err := Build(root); err != nil {
		t.Fatal(err)
	}
	cache, err := CachePath(root)
	if err != nil {
		t.Fatal(err)
	}
	info, err := os.Lstat(cache)
	if err != nil {
		t.Fatal(err)
	}
	oldLimit := storeMaxBytes
	defer func() { storeMaxBytes = oldLimit }()
	storeMaxBytes = info.Size() - 1
	if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "exceeds limit") {
		t.Fatalf("Load over limit = %v, want limit error", err)
	}
	if _, err := Run(root, "sym", "Probe", 10); err == nil {
		t.Fatal("Run over limit succeeded")
	}
	// A failed build must not publish a successful snapshot over the limit.
	storeMaxBytes = 64
	if _, err := Build(root); err == nil {
		t.Fatal("Build over limit succeeded")
	}
	storeMaxBytes = oldLimit
	resp, err := Run(root, "sym", "Probe", 10)
	if err != nil || resp.Count != 1 {
		t.Fatalf("store not usable after restoring limit: %+v, %v", resp, err)
	}
}

// TestStoreLinuxHelperBranches covers boundary and limit error branches.
func TestStoreLinuxHelperBranches(t *testing.T) {
	t.Run("relative_cache_base", func(t *testing.T) {
		root := writeStoreFixture(t)
		t.Setenv("WEIDX_CACHE", "relative-cache")
		if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "absolute") {
			t.Fatalf("relative base Build = %v, want boundary error", err)
		}
	})
	t.Run("cache_base_is_file", func(t *testing.T) {
		root := writeStoreFixture(t)
		base := t.TempDir()
		file := filepath.Join(base, "cache")
		if err := os.WriteFile(file, []byte("blocker"), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEIDX_CACHE", file)
		_, err := Build(root)
		if err == nil {
			t.Fatal("Build with file base succeeded")
		}
		var pe *os.PathError
		if !errors.As(err, &pe) || pe.Op != "mkdir" {
			t.Fatalf("Build with file base = %v, want mkdir PathError", err)
		}
		if data, rerr := os.ReadFile(file); rerr != nil || string(data) != "blocker" {
			t.Fatalf("blocker changed: %q, %v", data, rerr)
		}
	})
	t.Run("world_writable_ancestor", func(t *testing.T) {
		root := writeStoreFixture(t)
		base := t.TempDir()
		parent := filepath.Join(base, "open")
		if err := os.Mkdir(parent, 0o777); err != nil {
			t.Fatal(err)
		}
		if err := os.Chmod(parent, 0o777); err != nil {
			t.Fatal(err)
		}
		t.Setenv("WEIDX_CACHE", filepath.Join(parent, "cache"))
		if _, err := Build(root); err == nil || !strings.Contains(err.Error(), "world-writable") {
			t.Fatalf("world-writable ancestor Build = %v, want boundary error", err)
		}
	})
	t.Run("database_path_is_directory", func(t *testing.T) {
		root := writeStoreFixture(t)
		t.Setenv("WEIDX_CACHE", t.TempDir())
		if _, err := Build(root); err != nil {
			t.Fatal(err)
		}
		cache, err := CachePath(root)
		if err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(cache); err != nil {
			t.Fatal(err)
		}
		if err := os.Mkdir(cache, 0o700); err != nil {
			t.Fatal(err)
		}
		if _, err := Load(root); err == nil || !strings.Contains(err.Error(), "regular file") {
			t.Fatalf("Load directory = %v, want type error", err)
		}
		if _, err := Run(root, "sym", "Probe", 10); err == nil {
			t.Fatal("Run accepted directory database")
		}
	})
	t.Run("check_limits_branches", func(t *testing.T) {
		root := writeStoreFixture(t)
		t.Setenv("WEIDX_CACHE", t.TempDir())
		if _, err := Build(root); err != nil {
			t.Fatal(err)
		}
		cache, err := CachePath(root)
		if err != nil {
			t.Fatal(err)
		}
		abs := canonicalMust(t, root)
		h, err := openStoreHandle(abs, storeWrite)
		if err != nil {
			t.Fatal(err)
		}
		defer func() { _ = h.Close() }()
		if err := h.CheckLimits(); err != nil {
			t.Fatalf("baseline CheckLimits: %v", err)
		}
		if err := os.Chmod(cache, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := h.CheckLimits(); err == nil {
			t.Error("CheckLimits accepted 0644 database")
		}
		if err := os.Chmod(cache, 0o600); err != nil {
			t.Fatal(err)
		}
		wal := cache + "-wal"
		if err := os.WriteFile(wal, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := h.CheckLimits(); err == nil {
			t.Error("CheckLimits accepted WAL sidecar")
		}
		if err := os.Remove(wal); err != nil {
			t.Fatal(err)
		}
		journal := cache + "-journal"
		if err := os.WriteFile(journal, []byte("x"), 0o600); err != nil {
			t.Fatal(err)
		}
		if err := h.CheckLimits(); err != nil {
			t.Fatalf("CheckLimits valid journal: %v", err)
		}
		if err := os.Chmod(journal, 0o644); err != nil {
			t.Fatal(err)
		}
		if err := h.CheckLimits(); err == nil {
			t.Error("CheckLimits accepted 0644 journal")
		}
		if err := os.Remove(journal); err != nil {
			t.Fatal(err)
		}
		if err := os.Remove(cache); err != nil {
			t.Fatal(err)
		}
		if err := h.CheckLimits(); err == nil {
			t.Error("CheckLimits accepted missing database")
		}
	})
}

// EOF: "store_linux_test.go"
