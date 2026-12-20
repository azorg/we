// File: "fuzz_test.go"

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzConfigLoad(f *testing.F) {
	f.Add([]byte("theme: dark\ndefault-model: mock/m1\n"))
	f.Add([]byte("provider: opencode-go\nmodel: deepseek-v4.1-flash\n"))
	f.Add([]byte("{\"theme\":\"light\",\"permission-mode\":\"chat\"}"))
	f.Add([]byte("redaction:\n  enabled: true\n  tags:\n    x: CUSTOM\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		for _, name := range []string{"config.yaml", "config.json"} {
			path := filepath.Join(dir, name)
			if err := os.WriteFile(path, data, 0o600); err != nil {
				t.Fatal(err)
			}
			_, _ = Load(path)
		}
		_, _, _, _ = ParseModelRef(string(data))
	})
}

// EOF: "fuzz_test.go"
