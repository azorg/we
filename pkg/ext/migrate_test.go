// File: "migrate_test.go"

package ext

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestManifestLegacyAndCanonicalAPIKeyAndMigration(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "manifest.yaml")
	if err := os.WriteFile(path, []byte("# manifest comment\nname: demo\nversion: 0.1.0\napi_version: \"1\"\nruntime: prompt\ndescription: demo\nentry: prompt.md\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	m, err := LoadManifest(path)
	if err != nil || m.APIVersion != "1" {
		t.Fatalf("legacy manifest = %+v err=%v", m, err)
	}
	changed, err := MigrateManifestFile(path)
	if err != nil || !changed {
		t.Fatalf("MigrateManifestFile = %v, %v", changed, err)
	}
	data, _ := os.ReadFile(path)
	if strings.Contains(string(data), "api_version") || !strings.Contains(string(data), "api-version: \"1\"") || !strings.Contains(string(data), "# manifest comment") {
		t.Fatalf("migrated manifest = %q", data)
	}
	m, err = LoadManifest(path)
	if err != nil || m.APIVersion != "1" {
		t.Fatalf("canonical manifest = %+v err=%v", m, err)
	}
}

// EOF: "migrate_test.go"
