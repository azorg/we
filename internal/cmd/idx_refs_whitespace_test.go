// File: "idx_refs_whitespace_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
)

func setupRefsWhitespaceFixture(t *testing.T) string {
	t.Helper()
	_, ws := setupIdxFacadeFixture(t)
	writeIdxFacadeFile(t, ws, "refs.go", "package fixture\n//xProbe\n// Probe\n//Probe x\n// Probe  x\n//\tProbe\tx\n")
	return ws
}

func TestIdxCLIRefsPreservesLiteralWhitespace(t *testing.T) {
	ws := setupRefsWhitespaceFixture(t)
	for _, tc := range []struct {
		query, want string
		code        int
	}{
		{"Probe", "refs.go:2\nrefs.go:3\nrefs.go:4\nrefs.go:5\nrefs.go:6", 0},
		{" Probe", "refs.go:3\nrefs.go:5", 0},
		{"Probe ", "refs.go:4\nrefs.go:5", 0},
		{"Probe  ", "refs.go:5", 0},
		{"\tProbe\t", "refs.go:6", 0},
		{"Probe   ", "no matches", 1},
	} {
		code, out, errOut := runIdxFacade(t, "", "refs", tc.query, "--root", ws, "--provider", "go")
		if code != tc.code || out != tc.want+"\n" || errOut != "" {
			t.Errorf("refs %q: code=%d out=%q err=%q, want code=%d out=%q", tc.query, code, out, errOut, tc.code, tc.want+"\n")
		}
	}
}

func TestIdxToolRefsPreservesLiteralWhitespace(t *testing.T) {
	ws := setupRefsWhitespaceFixture(t)
	reg, _ := loadIndexToolRegistry(t, ws)
	for _, tc := range []struct{ input, want string }{
		{`{"action":"refs","query":"Probe  ","name":"ignored","provider":"go"}`, "refs.go:5"},
		{`{"action":"refs","query":" \t","name":" Probe","path":"ignored.go","provider":"go"}`, "refs.go:3\nrefs.go:5"},
		{`{"action":"refs","name":" \t","path":" Probe","provider":"go"}`, "refs.go:3\nrefs.go:5"},
		{`{"action":"sym","name":" Helper ","provider":"go"}`, "pkg/util/util.go:4-4"},
	} {
		got, err := reg.Execute(context.Background(), ws, "idx", json.RawMessage(tc.input))
		if err != nil || got.IsError || got.Output != tc.want {
			t.Errorf("idx %s: output=%q error=%t err=%v, want %q", tc.input, got.Output, got.IsError, err, tc.want)
		}
	}
}

func TestIdxAdaptersRejectBlankRefsQuery(t *testing.T) {
	ws := setupRefsWhitespaceFixture(t)
	for _, args := range [][]string{nil, {" \t\u00a0"}} {
		code, out, errOut := runIdxFacade(t, "", append([]string{"refs", "--root", ws}, args...)...)
		if code != 2 || out != "" || !strings.Contains(errOut, "query is required") {
			t.Errorf("CLI refs %q: code=%d out=%q err=%q, want usage error", args, code, out, errOut)
		}
	}
	reg, _ := loadIndexToolRegistry(t, ws)
	for _, input := range []string{`{"action":"refs"}`, `{"action":"refs","query":" \t\u00a0","name":" ","path":"\t"}`} {
		got, err := reg.Execute(context.Background(), ws, "idx", json.RawMessage(input))
		if err != nil || !got.IsError || !strings.Contains(got.Output, "requires a query") {
			t.Errorf("idx %s: output=%q error=%t err=%v, want missing-query error", input, got.Output, got.IsError, err)
		}
	}
}

// EOF: "idx_refs_whitespace_test.go"
