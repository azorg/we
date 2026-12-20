// File: "tools_filter_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
)

func TestFilterToolRegistry(t *testing.T) {
	base := tools.NewBuiltins()
	base.Register(tools.Tool{Name: "mcp__srv__echo", Description: "mcp", Handler: func(ctx context.Context, workDir string, input json.RawMessage, pol tools.Policy) (tools.Result, error) {
		return tools.Result{Output: "ok"}, nil
	}})
	builtins := builtinToolNames()
	names := func(r *tools.Registry) string { return strings.Join(r.SortedNames(), ",") }

	r, err := filterToolRegistry(base, builtins, []string{"read"}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	got := names(r)
	if !strings.Contains(got, "read") || strings.Contains(got, "bash") || !strings.Contains(got, "mcp__srv__echo") {
		t.Errorf("allowlist+preserve mcp = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, []string{"read,mcp__srv__echo"}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); got != "mcp__srv__echo,read" {
		t.Errorf("explicit mcp allowlist = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, []string{"-bash"}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	got = names(r)
	if strings.Contains(got, "bash") || !strings.Contains(got, "read") || !strings.Contains(got, "write") {
		t.Errorf("minus bash = %s", got)
	}
	if strings.Contains(got, "web_search") || strings.Contains(got, "web_fetch") {
		t.Errorf("default tool set exposed optional web tools: %s", got)
	}
	if _, err := filterToolRegistry(base, builtins, []string{"+nope"}, nil, false, false); err == nil {
		t.Errorf("unknown +tool should error")
	}
	r, err = filterToolRegistry(base, builtins, nil, []string{"bash", "mcp__*"}, false, false)
	if err != nil {
		t.Fatal(err)
	}
	got = names(r)
	if strings.Contains(got, "bash") || strings.Contains(got, "mcp__srv__echo") || !strings.Contains(got, "read") {
		t.Errorf("exclude = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, nil, nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); got != "mcp__srv__echo" {
		t.Errorf("no-builtin = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, nil, nil, true, false)
	if err != nil {
		t.Fatal(err)
	}
	if len(r.Names()) != 0 {
		t.Errorf("no-tools = %v", r.Names())
	}
	r, err = filterToolRegistry(base, builtins, []string{"+web_search,+web_fetch"}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !strings.Contains(got, "web_search") || !strings.Contains(got, "web_fetch") || !strings.Contains(got, "read") {
		t.Errorf("explicit web tools = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, []string{"web_fetch"}, nil, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); !strings.Contains(got, "web_fetch") || strings.Contains(got, "web_search") || strings.Contains(got, "read") {
		t.Errorf("plain web allowlist = %s", got)
	}
	r, err = filterToolRegistry(base, builtins, []string{"+web_search,+web_fetch"}, nil, false, true)
	if err != nil {
		t.Fatal(err)
	}
	if got := names(r); strings.Contains(got, "web_search") || strings.Contains(got, "web_fetch") {
		t.Errorf("no-builtin-tools must remove web tools: %s", got)
	}
}

func TestRunToolFilterFlags(t *testing.T) {
	var toolSets [][]string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var req llm.Request
		_ = json.NewDecoder(r.Body).Decode(&req)
		var names []string
		for _, tl := range req.Tools {
			names = append(names, tl.Name)
		}
		toolSets = append(toolSets, names)
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok"}]}`))
	}))
	defer srv.Close()
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	run := func(extra ...string) {
		args := append([]string{"run", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, extra...)
		args = append(args, "hi")
		code, out, errOut := runMainWithIO(t, "", args...)
		if code != 0 || strings.TrimSpace(out) != "ok" {
			t.Fatalf("run %v: code=%d out=%q err=%q", extra, code, out, errOut)
		}
	}
	run("--no-tools")
	run("--tools", "read")
	run("--tools", "-bash")
	run("--no-builtin-tools")
	if len(toolSets) != 4 {
		t.Fatalf("requests = %d", len(toolSets))
	}
	if len(toolSets[0]) != 0 {
		t.Errorf("--no-tools = %v", toolSets[0])
	}
	if strings.Contains(strings.Join(toolSets[1], ","), "bash") || !strings.Contains(strings.Join(toolSets[1], ","), "read") {
		t.Errorf("--tools read = %v", toolSets[1])
	}
	if strings.Contains(strings.Join(toolSets[2], ","), "bash") || !strings.Contains(strings.Join(toolSets[2], ","), "write") {
		t.Errorf("--tools -bash = %v", toolSets[2])
	}
	for _, n := range toolSets[3] {
		if !strings.HasPrefix(n, "mcp__") && n != "agent" {
			t.Errorf("--no-builtin-tools includes %q: %v", n, toolSets[3])
		}
	}
}

// EOF: "tools_filter_test.go"
