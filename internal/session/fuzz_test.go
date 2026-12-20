// File: "fuzz_test.go"

package session

import (
	"context"
	"os"
	"path/filepath"
	"testing"
)

func FuzzSessionImport(f *testing.F) {
	f.Add([]byte("{\"type\":\"header\",\"version\":1,\"id\":\"s1\",\"cwd\":\"/tmp\",\"created\":\"2026-01-01T00:00:00Z\"}\n"))
	f.Add([]byte("{\"type\":\"header\",\"version\":1,\"id\":\"s2\",\"cwd\":\"/tmp\"}\n{\"role\":\"user\",\"content\":\"hi\"}\n"))
	f.Add([]byte("not-json\n"))
	f.Fuzz(func(t *testing.T, data []byte) {
		dir := t.TempDir()
		path := filepath.Join(dir, "in.jsonl")
		if err := os.WriteFile(path, data, 0o600); err != nil {
			t.Fatal(err)
		}
		store := NewFileStore(filepath.Join(dir, "sessions"))
		_, _ = store.Import(context.Background(), path, true)
	})
}

// EOF: "fuzz_test.go"
