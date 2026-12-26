// File: "fuzz_test.go"

package detect

import "testing"

// FuzzLoadLibrary checks that parsing untrusted library bytes never panics
// and that every successfully loaded library compiles or fails cleanly.
func FuzzLoadLibrary(f *testing.F) {
	f.Add([]byte("version: 1\ntemplates:\n  - id: a\n    kind: SECRET\n    pattern: 'x'\n"), "yaml")
	f.Add([]byte(`{"version":1,"templates":[{"id":"a","kind":"EMAIL","pattern":"x"}]}`), "json")
	f.Add([]byte("SECRET\tliteral\n"), "txt")
	f.Add([]byte("a:\n\tb: 1\n"), "yaml")
	f.Fuzz(func(t *testing.T, data []byte, format string) {
		if len(data) > 64<<10 {
			t.Skip()
		}
		switch format {
		case "yaml", "json", "txt", "":
		default:
			return
		}
		lib, err := Load(data, format)
		if err != nil {
			return
		}
		if _, err := Compile(lib, nil); err != nil {
			return
		}
	})
}

// EOF: "fuzz_test.go"
