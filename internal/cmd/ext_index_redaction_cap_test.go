// File: "ext_index_redaction_cap_test.go"

package cmd

import (
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/idxsvc"
)

func TestExtIndexQueryCapRedactionCollision(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	// Synthetic Go identifiers exercise masking on real same-line declarations.
	// Four distinct hits ensure the provider itself stops at its three-hit probe.
	prefix := "gh" + "p_"
	var names []string
	for _, char := range []string{"d", "c", "b", "a"} {
		names = append(names, prefix+strings.Repeat(char, 20))
	}
	indexLangWriteFile(t, ws, "fixture.go", "package fixture\nvar "+strings.Join(names, ", ")+" = 1, 2, 3, 4\n")
	dir := indexLangInstall(t, filepath.Join(home, "ext"), "index-go")
	res := indexLangLoad(t, ws, dir, "go")
	for _, limit := range []int{2, 4} {
		got := indexLangRun(t, res, idxsvc.Request{Action: "sym", Query: prefix, Limit: limit})
		if got.Partial || got.Truncated != (limit < len(names)) || len(got.Records) != limit {
			t.Errorf("limit=%d: got partial=%t truncated=%t count=%d", limit, got.Partial, got.Truncated, len(got.Records))
		}
		for _, record := range got.Records {
			if record.Name != "[redacted]" {
				t.Error("fixture identifier was not masked")
			}
		}
	}
}

// EOF: "ext_index_redaction_cap_test.go"
