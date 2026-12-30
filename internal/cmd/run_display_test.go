// File: "run_display_test.go"

package cmd

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/perm"
)

func TestRenderCLIMarkdownAppliesMermaidAndWidth(t *testing.T) {
	src := "before\n\n```mermaid\ngraph TD\nA-->B\n```\n\nafter"
	got := renderCLIMarkdown(src, 80, false, "streaming")
	if !strings.Contains(got, "│ A │") || strings.Contains(got, "[mermaid text fallback]") {
		t.Fatalf("streaming mermaid not rendered:\n%s", got)
	}
	off := renderCLIMarkdown(src, 80, false, "off")
	if !strings.Contains(off, "[mermaid text fallback]") || strings.Contains(off, "│ A │") {
		t.Fatalf("mermaid off mode = %q", off)
	}
	if renderCLIMarkdown("  \n", 80, false, "streaming") != "  \n" {
		t.Fatal("blank text changed")
	}
}

func TestRenderCLIAnswerLeavesNonTerminalUnchanged(t *testing.T) {
	src := "before\n\n```mermaid\ngraph TD\nA-->B\n```"
	var buf bytes.Buffer
	if got := renderCLIAnswer(&buf, src, "streaming"); got != src {
		t.Fatalf("non-terminal output rendered: %q", got)
	}
}

func TestRenderAssistantMarkdownRendererContract(t *testing.T) {
	host := &extHost{timeout: time.Second}
	host.renderers = []extRendererSpec{{
		Kind: "message", Name: "assistant_markdown",
		Invoke: func(_ context.Context, input any) (any, error) {
			text := input.(map[string]any)["text"].(string)
			return strings.ReplaceAll(text, "HIDE ", ""), nil
		},
	}}
	if got := host.renderAssistantMarkdown(context.Background(), "keep HIDE text"); got != "keep text" {
		t.Fatalf("renderer result = %q", got)
	}
	host.renderers[0].Invoke = func(context.Context, any) (any, error) { return nil, errors.New("boom") }
	if got := host.renderAssistantMarkdown(context.Background(), "original"); got != "original" {
		t.Fatalf("error fallback = %q", got)
	}
	host.renderers[0].Invoke = func(context.Context, any) (any, error) { return "bad\x07display", nil }
	if got := host.renderAssistantMarkdown(context.Background(), "original"); got != "original" {
		t.Fatalf("control fallback = %q", got)
	}
	if got := (*extHost)(nil).renderAssistantMarkdown(context.Background(), "original"); got != "original" {
		t.Fatalf("nil host = %q", got)
	}
}

func TestCLIRunWaitsForPresentationTask(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux process fixture")
	}
	home, ws := t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", home)
	t.Setenv("WE_SESSION_DIR", filepath.Join(home, "sessions"))
	t.Setenv("WE_MANAGED_POLICY", filepath.Join(home, "managed.yaml"))
	t.Chdir(ws)
	path := writeExtFiles(t, filepath.Join(home, "ext"), "presentwait", `name: presentwait
version: 1.0.0
api-version: '1'
runtime: lua
entry: main.lua
description: Presentation wait fixture
permissions:
  session-tasks: true
  exec: [sleep]
provides:
  hooks: [response_presented]
`, `function event(name, p)
 if name == "response_presented" then
  we.exec.start("sleep", {"0.4"}, {timeout_ms = 5000})
 end
end`)
	svc, err := perm.NewService(home, ws)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := svc.Grant(perm.Project, "session-tasks", path, perm.Allow); err != nil {
		t.Fatal(err)
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"done"},"finish_reason":"stop"}]}`)
	}))
	defer srv.Close()
	var out, errOut bytes.Buffer
	start := time.Now()
	code := Main([]string{
		"we", "run", "--approve", "--provider", "openai-completions", "--model", "m",
		"--base-url", srv.URL, "--session-id", "present-wait", "hi",
	}, IO{Stdout: &out, Stderr: &errOut})
	elapsed := time.Since(start)
	if code != 0 || strings.TrimSpace(out.String()) != "done" {
		t.Fatalf("run: code=%d out=%q err=%q", code, out.String(), errOut.String())
	}
	if elapsed < 300*time.Millisecond {
		t.Fatalf("CLI exited before presentation task finished: %s", elapsed)
	}
}

// EOF: "run_display_test.go"
