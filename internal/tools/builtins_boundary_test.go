// File: "builtins_boundary_test.go"

package tools

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func checkBuiltinResult(t *testing.T, reg *Registry, ctx context.Context, work, tool, input string, want Result) {
	t.Helper()
	got, err := reg.Execute(ctx, work, tool, json.RawMessage(input))
	if got != want || err != nil {
		t.Fatalf("%s %s = %+v, %v; want %+v, nil", tool, input, got, err, want)
	}
}

func TestBuiltinInputAndFileBoundaries(t *testing.T) {
	reg := NewDefaultBuiltins()
	work := t.TempDir()
	if err := os.Mkdir(filepath.Join(work, "empty"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeToolFixture(t, filepath.Join(work, "notes.txt"), "one\ntwo\nthree\n")
	writeToolFixture(t, filepath.Join(work, "bin.txt"), "two\x00")
	ctx := context.Background()
	for _, tc := range []struct {
		name, tool, input, output string
		fail                      bool
	}{
		{"offset beyond file", "read", `{"path":"notes.txt","offset":99}`, "", false},
		{"negative offset with limit", "read", `{"path":"notes.txt","offset":-1,"limit":1}`, "one", false},
		{"missing path", "read", `{}`, "path is required", true},
		{"empty old text", "edit", `{"path":"notes.txt","new":"updated"}`, "old text is empty", true},
		{"missing edit path", "edit", `{"old":"two"}`, "path is required", true},
		{"no grep matches", "grep", `{"pattern":"absent"}`, "no matches", false},
		{"grep ignores binary", "grep", `{"pattern":"two"}`, "notes.txt:2:two", false},
		{"missing pattern", "find", `{}`, "pattern is required", true},
		{"glob matches files", "find", `{"pattern":"notes.?xt","path":"."}`, "notes.txt", false},
		{"glob matches nothing", "find", `{"pattern":"*.md"}`, "no matches", false},
		{"empty directory", "ls", `{"path":"empty"}`, "(empty directory)", false},
		{"default directory", "ls", ``, "bin.txt\nempty/\nnotes.txt", false},
		{"unknown tool", "unregistered", `{}`, "unknown tool: unregistered", true},
	} {
		t.Run(tc.name, func(t *testing.T) {
			checkBuiltinResult(t, reg, ctx, work, tc.tool, tc.input, Result{Output: tc.output, IsError: tc.fail})
		})
	}
	for _, tool := range []string{"read", "write", "edit", "grep", "find", "ls"} {
		t.Run("invalid JSON/"+tool, func(t *testing.T) {
			checkBuiltinResult(t, reg, ctx, work, tool, "{", Result{Output: "invalid input: unexpected end of JSON input", IsError: true})
		})
	}
	for _, tc := range []struct{ tool, input, prefix string }{
		{"read", `{"path":"missing.txt"}`, "read missing.txt:"},
		{"edit", `{"path":"missing.txt","old":"old"}`, "read missing.txt:"},
		{"ls", `{"path":"missing"}`, "ls " + filepath.Join(work, "missing") + ":"},
		{"write", `{"path":"notes.txt/child","content":"new"}`, "mkdir notes.txt/child:"},
		{"write", `{"path":"empty","content":"new"}`, "write empty:"},
	} {
		t.Run(tc.tool+"/"+tc.prefix, func(t *testing.T) {
			got, err := reg.Execute(ctx, work, tc.tool, json.RawMessage(tc.input))
			if err != nil || !got.IsError || !strings.HasPrefix(got.Output, tc.prefix+" ") || len(got.Output) <= len(tc.prefix)+1 {
				t.Errorf("result = %+v, %v; want %q and filesystem cause", got, err, tc.prefix)
			}
		})
	}
	ctx = WithLimits(ctx, Limits{MaxReadBytes: 4, MaxSearchLines: 1})
	checkBuiltinResult(t, reg, ctx, work, "read", `{"path":"notes.txt"}`, Result{Output: "one\n\n...[truncated]"})
	checkBuiltinResult(t, reg, ctx, work, "grep", `{"pattern":".","path":"."}`, Result{Output: "notes.txt:1:one\n...[truncated]"})
	checkToolFile(t, filepath.Join(work, "notes.txt"), "one\ntwo\nthree\n")
}

func TestWriteAndEditStopWhenSnapshotFails(t *testing.T) {
	work := t.TempDir()
	path := filepath.Join(work, "notes.txt")
	writeToolFixture(t, path, "before")
	blocker := filepath.Join(work, "not-a-directory")
	writeToolFixture(t, blocker, "keep")
	ctx := WithLimits(context.Background(), Limits{SnapshotDir: blocker})
	reg := NewDefaultBuiltins()
	for _, tc := range []struct{ tool, input string }{
		{"write", `{"path":"notes.txt","content":"after"}`},
		{"edit", `{"path":"notes.txt","old":"before","new":"after"}`},
	} {
		t.Run(tc.tool, func(t *testing.T) {
			got, err := reg.Execute(ctx, work, tc.tool, json.RawMessage(tc.input))
			if err != nil || !got.IsError || !strings.HasPrefix(got.Output, "snapshot notes.txt: ") || !strings.Contains(got.Output, blocker) {
				t.Errorf("result = %+v, %v; want snapshot failure at %q", got, err, blocker)
			}
			checkToolFile(t, path, "before")
			checkToolFile(t, blocker, "keep")
		})
	}
}

func TestCallResourceUsesToolSpecificField(t *testing.T) {
	const input = `{"path":" notes.txt ","command":" echo hello ","query":" sample query ","url":" https://example.org/ "}`
	for _, tc := range []struct{ tool, raw, want string }{
		{"read", input, "notes.txt"}, {"write", input, "notes.txt"}, {"edit", input, "notes.txt"},
		{"bash", input, "echo hello"},
		{"grep", input, "notes.txt"}, {"find", `{}`, "."}, {"ls", `{"path":"  "}`, "."}, {"idx", `{}`, "."},
		{WebSearchToolName, input, "sample query"}, {WebFetchToolName, input, "https://example.org/"},
		{"unknown", input, ""}, {"read", `{`, ""},
	} {
		t.Run(fmt.Sprintf("%s/%s", tc.tool, tc.want), func(t *testing.T) {
			if got := CallResource(tc.tool, json.RawMessage(tc.raw)); got != tc.want {
				t.Errorf("resource = %q, want %q", got, tc.want)
			}
		})
	}
}

// EOF: "builtins_boundary_test.go"
