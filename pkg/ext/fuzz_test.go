// File: "fuzz_test.go"

package ext

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzManifestAndFrontmatter(f *testing.F) {
	f.Add([]byte("name: demo\nversion: 1.0.0\napi_version: \"1\"\nruntime: lua\ndescription: demo\nentry: main.lua\n"))
	f.Add([]byte("{\"name\":\"demo\",\"version\":\"1.0.0\",\"api_version\":\"1\",\"runtime\":\"go\",\"description\":\"d\",\"entry\":\"main.go\"}"))
	f.Add([]byte("name: \"\x00\"\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		path := filepath.Join(dir, "manifest.yaml")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		m, err := LoadManifest(path)
		if err == nil {
			_ = Validate(m)
		}
		_, _, _ = ParseFrontmatter(string(data))
	})
}

// EOF: "fuzz_test.go"
