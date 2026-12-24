// File: "td030_tui_test.go"

package cmd

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func TestTUIWorkspaceSwitchUsesNewWorkspaceModel(t *testing.T) {
	agent, old, target, sessions := t.TempDir(), t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_SESSION_DIR", sessions)
	t.Setenv("WE_MANAGED_POLICY", "")
	t.Setenv("WE_OFFLINE", "")
	t.Setenv("WE_VERBOSE", "")
	t.Setenv("WE_LOG_LEVEL", "error")
	t.Chdir(old)
	type request struct {
		Path string
		Body llm.Request
	}
	requests := make(chan request, 2)
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body llm.Request
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		select {
		case requests <- request{r.URL.Path, body}:
		default:
			t.Error("unexpected extra request")
		}
		w.Header().Set("Content-Type", "application/json")
		if _, err := io.WriteString(w, `{"message":{"role":"assistant","content":"The notebook is blue."},"done":true}`+"\n"); err != nil {
			t.Error(err)
		}
	}))
	defer server.Close()
	writeKeylessLocalModels(t, agent)
	if err := os.Mkdir(filepath.Join(target, ".we"), 0o700); err != nil {
		t.Fatal(err)
	}
	writeCLIFixture(t, filepath.Join(target, ".we", "models.yaml"), "providers:\n  local:\n    api: ollama\n    base-url: "+server.URL+"\n    models:\n      m: {}\n")
	canonical, err := filepath.EvalSymlinks(target)
	if err != nil {
		t.Fatal(err)
	}
	code, out, stderr := runMainWithIO(t, "/cd \""+target+"\"\nWhat color is the notebook?\n/quit\n", "tui", "--approve", "--no-tools", "--no-extensions", "--no-context-files", "--session-id", "workspace", "--system-prompt", "Answer briefly.")
	if code != 0 || stderr != "" || !strings.Contains(out, "cwd: "+canonical+"\n") || !strings.Contains(out, "The notebook is blue.\n") {
		t.Fatalf("TUI = %d, %q, %q", code, out, stderr)
	}
	select {
	case got := <-requests:
		if got.Path != "/api/chat" || got.Body.Model != "m" || len(got.Body.Messages) == 0 || got.Body.Messages[len(got.Body.Messages)-1].Content != "What color is the notebook?" {
			t.Fatalf("request = %#v", got)
		}
	default:
		t.Fatal("TUI did not call workspace provider")
	}
	if len(requests) != 0 {
		t.Fatalf("unexpected second model request: %#v", <-requests)
	}
	saved, err := session.NewFileStore(sessions).Load(t.Context(), "workspace")
	want := []llm.Message{
		{Role: "user", Content: "What color is the notebook?"},
		{Role: "assistant", Content: []llm.ContentBlock{{Type: "text", Text: "The notebook is blue."}}},
	}
	if err != nil || saved.Header.Cwd != canonical || saved.Header.Model != "local/m" || !reflect.DeepEqual(saved.Messages, want) {
		t.Fatalf("saved session = %#v, %v", saved, err)
	}
}

func TestRunAndTUIRejectInvalidStartupOptions(t *testing.T) {
	agent := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_SESSION_DIR", t.TempDir())
	t.Setenv("WE_MANAGED_POLICY", "")
	t.Setenv("WE_VERBOSE", "")
	t.Chdir(t.TempDir())
	writeKeylessLocalModels(t, agent)
	for _, tc := range []struct {
		app   string
		flags []string
		why   string
	}{
		{"tui", []string{"--resume", " "}, "--resume requires a session id"},
		{"tui", []string{"--approve", "--no-approve"}, "--approve and --no-approve cannot be combined"},
		{"tui", []string{"--tui-mode", "floating"}, `invalid --tui-mode "floating" (fullscreen|regular)`},
		{"tui", []string{"--thinking", "extra"}, `invalid --thinking "extra" (off|minimal|low|medium|high|xhigh|max)`},
		{"tui", []string{"--permission-mode", "bogus"}, `invalid --permission-mode "bogus" (chat|ask|read-all|accept-edits|full-access|all)`},
		{"tui", []string{"--no-tools=bad"}, `invalid boolean value "bad" for -no-tools: parse error`},
		{"tui", []string{"--tools", "nonexistent", "--no-mcp", "--no-extensions"}, `unknown tool in --tools: nonexistent`},
		{"tui", []string{"--session", "one", "--continue"}, `--session cannot be combined with --continue`},
		{"tui", []string{"--use-theme", "nonexistent", "--no-themes"}, `unknown --use-theme "nonexistent"`},
		{"run", []string{"--approve", "--no-approve"}, "--approve and --no-approve cannot be combined"},
		{"run", []string{"--tui-mode", "floating"}, `invalid --tui-mode "floating" (fullscreen|regular)`},
		{"run", []string{"--permission-mode", "bogus"}, `invalid --permission-mode "bogus" (chat|ask|read-all|accept-edits|full-access|all)`},
		{"run", []string{"--no-tools=bad"}, `invalid boolean value "bad" for -no-tools: parse error (try --help)`},
		{"run", []string{"--no-tools", "--thinking", "extra", "Question"}, `invalid --thinking "extra" (off|minimal|low|medium|high|xhigh|max)`},
		{"run", []string{"--no-session", "--no-extensions", "--no-mcp", "--tools", "nonexistent", "Question"}, `unknown tool in --tools: nonexistent`},
	} {
		t.Run(tc.app+"/"+tc.flags[0], func(t *testing.T) {
			code, out, stderr := runMainWithIO(t, "", append([]string{tc.app}, tc.flags...)...)
			assertCLIResult(t, code, out, stderr, 2, "", "we "+tc.app+": "+tc.why+"\n")
		})
	}
	var out, stderr bytes.Buffer
	code := (tuiApp{}).Run(t.Context(), IO{Stdin: cliFault{errors.New("input stopped")}, Stdout: &out, Stderr: &stderr}, []string{"--no-tools", "--no-session", "--no-approve"})
	if code != 1 || stderr.String() != "we tui: input stopped\n" || !strings.HasSuffix(out.String(), "> ") {
		t.Fatalf("TUI read failure = %d, %q, %q", code, out.String(), stderr.String())
	}
}

func TestRunModelReferenceSelection(t *testing.T) {
	for _, tc := range []struct {
		name                           string
		cfg                            config.Config
		provider, model, want, wantErr string
	}{
		{"explicit reference wins", config.Config{}, "other", " local/m:high ", "local/m:high", ""},
		{"model uses configured provider", config.Config{DefaultProvider: "local"}, "", "m", "local/m", ""},
		{"model uses legacy default", config.Config{DefaultRef: "local/default"}, "", "m", "local/m", ""},
		{"missing provider", config.Config{}, "", "m", "", "cannot determine provider for --model m"},
		{"provider uses selected default", config.Config{DefaultModel: "local/selected"}, "local", "", "local/selected", ""},
		{"provider uses legacy default", config.Config{DefaultRef: "local/selected"}, "local", "", "local/selected", ""},
		{"provider has one model", config.Config{Providers: map[string]config.Provider{"local": {Models: map[string]config.Model{"solo": {}}}}}, "local", "", "local/solo", ""},
		{"provider has ambiguous models", config.Config{Providers: map[string]config.Provider{"local": {Models: map[string]config.Model{"m1": {}, "m2": {}}}}}, "local", "", "", `provider "local" selected without --model`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ref, err := resolveRunRef(tc.cfg, tc.provider, tc.model)
			if ref != tc.want || tc.wantErr == "" && err != nil || tc.wantErr != "" && (err == nil || err.Error() != tc.wantErr) {
				t.Fatalf("resolveRunRef = (%q, %v), want (%q, %q)", ref, err, tc.want, tc.wantErr)
			}
		})
	}
}

func TestGlobalResumeDispatch(t *testing.T) {
	agent, dir, ws := t.TempDir(), t.TempDir(), t.TempDir()
	t.Setenv("WE_AGENT_DIR", agent)
	t.Setenv("WE_SESSION_DIR", dir)
	t.Setenv("WE_MANAGED_POLICY", "")
	t.Setenv("WE_VERBOSE", "")
	t.Chdir(ws)
	writeKeylessLocalModels(t, agent)
	store := session.NewFileStore(dir)
	if err := store.Save(t.Context(), &session.Session{Header: session.Header{ID: "notebook", Model: "local/m", Cwd: ws}, Messages: []llm.Message{{Role: "user", Content: "Notebook"}}}); err != nil {
		t.Fatal(err)
	}
	for _, args := range [][]string{{"--resume=notebook"}, {"--resume", "notebook", "--tui-mode=regular", "tui", "--no-tools"}} {
		code, out, stderr := runMainWithIO(t, "/session\n/quit\n", args...)
		if code != 0 || stderr != "" || !strings.Contains(out, "session: notebook\n") || !strings.Contains(out, "messages: 1\n") {
			t.Fatalf("resume %v = %d, %q, %q", args, code, out, stderr)
		}
	}
	for _, command := range []string{"ls", "diag"} {
		code, out, stderr := runMainWithIO(t, "", "--resume=notebook", command)
		assertCLIResult(t, code, out, stderr, 2, "", "we: --resume cannot be combined with "+command+"\n")
	}
	for _, flag := range []string{"--resume", "--resume= "} {
		code, out, stderr := runMainWithIO(t, "", flag)
		assertCLIResult(t, code, out, stderr, 2, "", "we: --resume requires a session id\n")
	}
}

// EOF: "td030_tui_test.go"
