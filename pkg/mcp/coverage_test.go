// File: "coverage_test.go"

package mcp

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"testing"
)

func TestLoadConfigBoundaries(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name, file, data, diagnostic string
	}{
		{name: "missing", file: "missing.yaml"},
		{name: "blank", file: "blank.yaml", data: " \n\t"},
		{name: "null servers", file: "empty.JSON", data: `{"servers":null}`},
		{name: "bad JSON", file: "broken.json", data: "{", diagnostic: "unexpected end of JSON input"},
		{name: "bad YAML", file: "broken.yaml", data: "servers: ["},
		{name: "unreadable directory"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.file)
			if tc.data != "" {
				if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
					t.Fatal(err)
				}
			}
			got, err := Load(path)
			if got.Servers == nil || len(got.Servers) != 0 {
				t.Errorf("Load(%q) config = %#v; want an initialized empty server map", path, got)
			}
			switch tc.name {
			case "unreadable directory":
				var pe *os.PathError
				if !errors.As(err, &pe) || pe.Op != "read" || pe.Path != path || errors.Is(err, os.ErrNotExist) {
					t.Errorf("Load(%q) error = %v; want a read error for the directory", path, err)
				}
			case "bad JSON":
				var syntax *json.SyntaxError
				if !errors.As(err, &syntax) || err.Error() != fmt.Sprintf("mcp: decode %s: %s", path, tc.diagnostic) {
					t.Errorf("Load(%q) error = %v; want wrapped JSON syntax error", path, err)
				}
			case "bad YAML":
				if err == nil || errors.Unwrap(err) == nil || err.Error() != fmt.Sprintf("mcp: decode %s: %v", path, errors.Unwrap(err)) {
					t.Errorf("Load(%q) error = %v; want wrapped YAML parse error", path, err)
				}
			default:
				if err != nil {
					t.Errorf("Load(%q): %v", path, err)
				}
			}
		})
	}
}

func TestEffectiveConfigFilePrecedence(t *testing.T) {
	dir, workspace := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", " "+dir+" ")
	user := Config{Servers: map[string]Server{"shared": {Command: "user"}, "z-last": {Command: "local"}}}
	project := Config{Servers: map[string]Server{"shared": {Command: "project"}, "a-first": {URL: "https://example.test/mcp"}}}
	userPath := filepath.Join(dir, configAltYAMLFile)
	projectPath := filepath.Join(workspace, projectDirName, configJSONFile)
	if err := Save(userPath, user); err != nil {
		t.Fatal(err)
	}
	if err := Save(projectPath, project); err != nil {
		t.Fatal(err)
	}
	if err := Save(filepath.Join(dir, configJSONFile), Config{}); err != nil {
		t.Fatal(err)
	}
	if got := GlobalPath(" "); got != userPath {
		t.Errorf("GlobalPath = %q; want %q", got, userPath)
	}
	if got := ProjectPath(workspace); got != projectPath {
		t.Errorf("ProjectPath = %q; want %q", got, projectPath)
	}
	want := Config{Servers: map[string]Server{
		"shared": {Command: "project"}, "z-last": {Command: "local"}, "a-first": {URL: "https://example.test/mcp"},
	}}
	got, err := Effective("", workspace)
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Fatalf("Effective = %#v, %v; want %#v, nil", got, err, want)
	}
	if names := got.Names(); !slices.Equal(names, []string{"a-first", "shared", "z-last"}) {
		t.Errorf("Names = %q; want [a-first shared z-last]", names)
	}
	if err := os.WriteFile(projectPath, []byte("{"), 0o600); err != nil {
		t.Fatal(err)
	}
	got, err = Effective("", workspace)
	var syntax *json.SyntaxError
	if !reflect.DeepEqual(got, Config{}) || !errors.As(err, &syntax) ||
		err.Error() != fmt.Sprintf("mcp: decode %s: unexpected end of JSON input", projectPath) {
		t.Errorf("Effective with invalid project = %#v, %v; want zero config and project decode error", got, err)
	}
}

func TestStartClientToolCallBoundaries(t *testing.T) {
	if c, err := StartStdio(Server{}); c != nil || err == nil || err.Error() != "mcp: stdio server requires command" {
		t.Errorf("StartStdio with no command = %v, %v; want nil and missing command error", c, err)
	}
	if c, err := StartHTTP(Server{URL: " ws://example.test "}); c != nil || err == nil || err.Error() != `mcp: invalid http url "ws://example.test"` {
		t.Errorf("StartHTTP with invalid URL = %v, %v; want nil and invalid URL error", c, err)
	}
	requests := make(chan string, 2)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      int             `json:"id"`
			Method  string          `json:"method"`
			Params  json.RawMessage `json:"params"`
		}
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			t.Errorf("decode request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case requests <- fmt.Sprintf("%s %s %s %s %d %s %s", r.Method, r.URL.Path, r.Header.Get("Content-Type"), req.JSONRPC, req.ID, req.Method, req.Params):
		default:
			t.Error("unexpected extra HTTP request")
		}
		w.Header().Set("Content-Type", "application/json")
		reply := `{"jsonrpc":"2.0","id":1,"result":{"content":[{"type":"text","text":"pong"}],"isError":false}}`
		if req.ID != 1 {
			reply = `{"jsonrpc":"2.0","id":2,"error":{"code":-32602,"message":"invalid argument"}}`
		}
		if _, err := fmt.Fprint(w, reply); err != nil {
			t.Errorf("write reply: %v", err)
		}
	}))
	defer srv.Close()
	c, err := StartClient(Server{URL: " " + srv.URL + "/mcp "})
	if err != nil || c == nil {
		t.Fatalf("StartClient: %v, %v", c, err)
	}
	t.Cleanup(func() {
		if err := c.Close(); err != nil {
			t.Error(err)
		}
	})
	checkError := func(name, want string) {
		t.Helper()
		got, err := c.CallTool(t.Context(), name, nil)
		if !reflect.DeepEqual(got, CallResult{}) || err == nil || err.Error() != want {
			t.Errorf("CallTool(%q) = %#v, %v; want zero result and %q", name, got, err, want)
		}
	}
	checkError("  ", "mcp: tool name is required")
	got, err := c.CallTool(t.Context(), "ping", nil)
	want := CallResult{Content: []ContentItem{{Type: "text", Text: "pong"}}}
	if err != nil || !reflect.DeepEqual(got, want) {
		t.Errorf("CallTool(ping) = %#v, %v; want %#v, nil", got, err, want)
	}
	checkError("ping", "mcp: tools/call: mcp: server error -32602: invalid argument")
	if err := c.Close(); err != nil {
		t.Fatal(err)
	}
	checkError("ping", "mcp: tools/call: mcp: client closed")
	for id := 1; id <= 2; id++ {
		want := fmt.Sprintf(`POST /mcp application/json 2.0 %d tools/call {"arguments":{},"name":"ping"}`, id)
		select {
		case got := <-requests:
			if got != want {
				t.Errorf("request = %q; want %q", got, want)
			}
		default:
			t.Errorf("missing request %d", id)
		}
	}
	if len(requests) != 0 {
		t.Errorf("unexpected requests: %d", len(requests))
	}
}

// EOF: "coverage_test.go"
