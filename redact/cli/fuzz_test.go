// File: "fuzz_test.go"

package redactcli

import (
	"strings"
	"testing"
)

func FuzzDictionaryParse(f *testing.F) {
	f.Add([]byte("version: 1\nentries:\n  - source: alice@example.com\n    token: user@example.org\n    kind: EMAIL\n"), "yaml")
	f.Add([]byte(`{"version":1,"entries":[{"source":"a","token":"b","kind":"CUSTOM"}]}`), "json")
	f.Add([]byte("version: ["), "yaml")
	f.Add([]byte("null"), "json")
	f.Fuzz(func(t *testing.T, data []byte, format string) {
		if format != "json" {
			format = "yaml"
		}
		if len(data) > 1<<20 {
			return
		}
		entries, err := parseDictionary(data, format)
		if err != nil {
			return
		}
		for _, e := range entries {
			if e.Source == "" || e.Token == "" || e.Source == e.Token {
				t.Fatalf("accepted invalid entry: %+v", e)
			}
		}
	})
}

func FuzzParseArgs(f *testing.F) {
	f.Add("mask -d map.yaml in.txt")
	f.Add("restore --strict --render --color=always --width=80")
	f.Add("help mask")
	f.Add("-- restore")
	f.Fuzz(func(t *testing.T, line string) {
		if len(line) > 4096 {
			return
		}
		_, _ = parseArgs(strings.Fields(line))
	})
}

// EOF: "fuzz_test.go"
