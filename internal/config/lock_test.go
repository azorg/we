// File: "lock_test.go"

package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func assertNoEntryWithSuffix(t *testing.T, dir, suffix string) {
	t.Helper()
	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read dir %s: %v", dir, err)
	}
	for _, entry := range entries {
		if strings.HasSuffix(entry.Name(), suffix) {
			t.Errorf("unexpected %s entry in %s: %s", suffix, dir, entry.Name())
		}
	}
}

func assertNoWorkEntries(t *testing.T, lockDir string) {
	t.Helper()
	entries, err := os.ReadDir(lockDir)
	if err != nil {
		t.Fatalf("read lock dir %s: %v", lockDir, err)
	}
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".work-") {
			t.Errorf("leftover work entry in lock dir %s: %s", lockDir, entry.Name())
		}
	}
}

func TestConfigLockFilesUseLockDir(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := Save(path, Default(), false); err != nil {
		t.Fatalf("Save: %v", err)
	}
	lockDir := filepath.Join(dir, "lock")
	info, err := os.Stat(lockDir)
	if err != nil || !info.IsDir() {
		t.Fatalf("lock dir missing: %v", err)
	}
	if info.Mode().Perm() != AgentDirPerm {
		t.Errorf("lock dir mode = %v, want %v", info.Mode().Perm(), AgentDirPerm)
	}
	for _, name := range []string{"config.yaml.lock", "models.yaml.lock"} {
		fi, err := os.Stat(filepath.Join(lockDir, name))
		if err != nil {
			t.Fatalf("missing lock file %s: %v", name, err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Errorf("%s mode = %v, want 0600", name, fi.Mode().Perm())
		}
	}
	assertNoEntryWithSuffix(t, dir, ".lock")
	assertNoWorkEntries(t, lockDir)

	// JSON configuration files use the same lock directory layout.
	jsonPath := filepath.Join(dir, "sub", "config.json")
	if err := Save(jsonPath, Default(), true); err != nil {
		t.Fatalf("Save JSON: %v", err)
	}
	jsonLockDir := filepath.Join(dir, "sub", "lock")
	for _, name := range []string{"config.json.lock", "models.json.lock"} {
		if _, err := os.Stat(filepath.Join(jsonLockDir, name)); err != nil {
			t.Fatalf("missing JSON lock file %s: %v", name, err)
		}
	}
	assertNoEntryWithSuffix(t, filepath.Dir(jsonPath), ".lock")
	assertNoWorkEntries(t, jsonLockDir)

	// RecordLastModel and Migrate also keep lock markers in lock/.
	recDir := t.TempDir()
	if err := RecordLastModel(recDir, "local/m1"); err != nil {
		t.Fatalf("RecordLastModel: %v", err)
	}
	if _, err := os.Stat(filepath.Join(recDir, "lock", "models.yaml.lock")); err != nil {
		t.Fatalf("missing models lock after RecordLastModel: %v", err)
	}
	assertNoEntryWithSuffix(t, recDir, ".lock")

	migDir := t.TempDir()
	migPath := filepath.Join(migDir, "config.yaml")
	if err := os.WriteFile(migPath, []byte("theme: dark\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(migPath, false, false); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	for _, name := range []string{"config.yaml.lock", "models.yaml.lock"} {
		if _, err := os.Stat(filepath.Join(migDir, "lock", name)); err != nil {
			t.Fatalf("missing lock after Migrate %s: %v", name, err)
		}
	}
	assertNoEntryWithSuffix(t, migDir, ".lock")
	assertNoWorkEntries(t, filepath.Join(migDir, "lock"))
}

func TestLegacyConfigLocksRemovedOnWrite(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	if err := os.WriteFile(path, []byte("theme: dark\n"), 0o640); err != nil {
		t.Fatal(err)
	}
	legacy := []string{
		filepath.Join(dir, "config.yaml.lock"),
		filepath.Join(dir, "config.yaml.lock.held"),
		filepath.Join(dir, "models.yaml.lock"),
		filepath.Join(dir, "models.yaml.lock.held"),
	}
	for _, p := range legacy {
		if err := os.WriteFile(p, nil, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	cfg, err := LoadFile(path)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	cfg.Theme = "pi"
	if err := SaveSettings(path, cfg, false); err != nil {
		t.Fatalf("SaveSettings: %v", err)
	}
	for _, p := range legacy {
		if _, err := os.Stat(p); !os.IsNotExist(err) {
			t.Errorf("legacy lock %s still exists (err=%v)", p, err)
		}
	}
	if _, err := os.Stat(filepath.Join(dir, "lock", "config.yaml.lock")); err != nil {
		t.Errorf("new config lock missing: %v", err)
	}
	assertNoEntryWithSuffix(t, dir, ".lock")
	assertNoEntryWithSuffix(t, dir, ".held")
}

func TestConfigLockMigrationBackupStaysBesideConfig(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	original := []byte("theme: dark\n")
	if err := os.WriteFile(path, original, 0o640); err != nil {
		t.Fatal(err)
	}
	if err := Migrate(path, true, false); err != nil {
		t.Fatalf("Migrate: %v", err)
	}
	backup, err := os.ReadFile(path + ".bak")
	if err != nil {
		t.Fatalf("backup beside configuration file missing: %v", err)
	}
	if string(backup) != string(original) {
		t.Errorf("backup content = %q, want %q", backup, original)
	}
	info, err := os.Stat(path + ".bak")
	if err != nil || info.Mode().Perm() != 0o640 {
		t.Errorf("backup mode = %v err=%v, want 0640", info.Mode().Perm(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "lock", "config.yaml.bak")); !os.IsNotExist(err) {
		t.Errorf("unexpected backup inside lock dir (err=%v)", err)
	}
	assertNoWorkEntries(t, filepath.Join(dir, "lock"))
}

func TestConfigLockPreservesSymlinkAndMode(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "real.yaml")
	if err := os.WriteFile(target, []byte("theme: dark\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "config.yaml")
	if err := os.Symlink("real.yaml", link); err != nil {
		t.Fatal(err)
	}
	cfg, err := LoadFile(link)
	if err != nil {
		t.Fatalf("LoadFile: %v", err)
	}
	cfg.Theme = "pi"
	if err := SaveSettings(link, cfg, false); err != nil {
		t.Fatalf("SaveSettings symlink: %v", err)
	}
	fi, err := os.Lstat(link)
	if err != nil {
		t.Fatalf("Lstat link: %v", err)
	}
	if fi.Mode()&os.ModeSymlink == 0 {
		t.Errorf("configuration symlink was replaced by a regular file")
	}
	data, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("read target: %v", err)
	}
	if !strings.Contains(string(data), "theme: pi") {
		t.Errorf("target was not updated:\n%s", data)
	}
	if fi, err := os.Stat(target); err != nil || fi.Mode().Perm() != 0o600 {
		t.Errorf("target mode = %v err=%v, want 0600", fi.Mode().Perm(), err)
	}
	if _, err := os.Stat(filepath.Join(dir, "lock", "config.yaml.lock")); err != nil {
		t.Errorf("symlink lock missing in lock dir: %v", err)
	}
	assertNoEntryWithSuffix(t, dir, ".lock")

	dirTarget := filepath.Join(dir, "asdir.yaml")
	if err := os.Mkdir(dirTarget, 0o700); err != nil {
		t.Fatal(err)
	}
	if err := SaveSettings(dirTarget, cfg, false); err == nil {
		t.Errorf("SaveSettings on directory path succeeded")
	}
	if fi, err := os.Stat(dirTarget); err != nil || !fi.IsDir() {
		t.Errorf("directory path changed: %v", err)
	}
}

// EOF: "lock_test.go"
