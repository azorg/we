// File: "fuzz_test.go"

package config

import (
	"os"
	"path/filepath"
	"testing"
)

func FuzzConfigLoad(f *testing.F) {
	f.Add([]byte("theme: dark\ndefault-model: mock/m1\n"))
	f.Add([]byte("provider: anthropic-messages\nmodel: test-model\n"))
	f.Add([]byte("{\"theme\":\"light\",\"permission-mode\":\"chat\"}"))
	f.Add([]byte("redaction:\n  disable: false\n  tags:\n    x: CUSTOM\n"))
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

func FuzzWizardSubmit(f *testing.F) {
	for _, s := range []string{
		"", "local", "ollama", "http://127.0.0.1:1/v1", "m1", "32768",
		"true", "false", "3", "1", "2", "-", "none", "unset",
		"http://user:pass@proxy.example:3128", "socks5://[::1]:1080",
		"YYYY", "cancel", "bad", "\x00", "тест",
	} {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, raw string) {
		st := NewWizardState(WizardDefaults(Default(), ""))
		for i := 0; i < 32; i++ {
			step, ok := st.Current()
			if !ok || st.Step >= len(st.Steps) {
				break
			}
			in := raw
			switch step.Key {
			case "provider":
				in = "fuzzp"
			case "model":
				in = "m"
			case "api":
				in = "ollama"
			case "base-url":
				in = "http://127.0.0.1:1"
			}
			before := st.Step
			if _, _, err := st.Submit(in); err != nil {
				if st.Step != before {
					t.Fatalf("Submit(%q) failed at %s but advanced %d->%d: %v", in, step.Key, before, st.Step, err)
				}
				break
			}
			if st.Step == before {
				break
			}
		}
	})
}

// EOF: "fuzz_test.go"
