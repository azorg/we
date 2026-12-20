// File: "harness_test.go"

package e2e

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"
)

var (
	e2eBin     string
	e2eOutDir  string
	e2eResults []caseResult
	e2eMu      sync.Mutex
)

type caseResult struct {
	ID       string      `json:"id"`
	Status   string      `json:"status"`
	Detail   string      `json:"detail,omitempty"`
	Duration int64       `json:"duration_ms"`
	Runs     []runRecord `json:"runs,omitempty"`
}

type runRecord struct {
	Args     []string `json:"args"`
	Dir      string   `json:"dir,omitempty"`
	ExitCode int      `json:"exit_code"`
	Stdout   string   `json:"stdout,omitempty"`
	Stderr   string   `json:"stderr,omitempty"`
	Duration int64    `json:"duration_ms"`
}

type skipErr struct{ reason string }

func (e skipErr) Error() string { return e.reason }

func TestMain(m *testing.M) {
	cleanup := func() {}
	if bin := strings.TrimSpace(os.Getenv("WE_E2E_BIN")); bin != "" {
		abs, err := filepath.Abs(bin)
		if err != nil {
			fmt.Fprintln(os.Stderr, "e2e: resolve WE_E2E_BIN:", err)
			os.Exit(1)
		}
		e2eBin = abs
	} else {
		dir, err := os.MkdirTemp("", "we-e2e-bin-")
		if err != nil {
			fmt.Fprintln(os.Stderr, "e2e: temp dir:", err)
			os.Exit(1)
		}
		cleanup = func() { _ = os.RemoveAll(dir) }
		e2eBin = filepath.Join(dir, "we")
		ver := "0.0.1"
		if data, err := os.ReadFile(filepath.Join("..", "VERSION.txt")); err == nil {
			if v := strings.TrimSpace(string(data)); v != "" {
				ver = v
			}
		}
		ldflags := "-X github.com/azorg/we/version.Version=" + ver
		gitHash := ""
		if out, err := exec.Command("git", "-C", "..", "rev-parse", "--short=7", "HEAD").Output(); err == nil {
			gitHash = strings.TrimSpace(string(out))
		}
		if gitHash != "" {
			ldflags += " -X github.com/azorg/we/version.GitHash=" + gitHash
		}
		cmd := exec.Command("go", "build", "-ldflags", ldflags, "-o", e2eBin, "github.com/azorg/we/cmd/we")
		cmd.Dir = ".."
		if out, err := cmd.CombinedOutput(); err != nil {
			fmt.Fprintf(os.Stderr, "e2e: build binary: %v\n%s", err, out)
			cleanup()
			os.Exit(1)
		}
	}
	e2eOutDir = strings.TrimSpace(os.Getenv("WE_E2E_OUT"))
	if e2eOutDir == "" {
		e2eOutDir = filepath.Join("..", "build", "e2e")
	}
	if abs, err := filepath.Abs(e2eOutDir); err == nil {
		e2eOutDir = abs
	}
	if err := os.MkdirAll(e2eOutDir, 0o755); err != nil {
		fmt.Fprintln(os.Stderr, "e2e: artifacts dir:", err)
		cleanup()
		os.Exit(1)
	}
	code := m.Run()
	writeReport()
	cleanup()
	os.Exit(code)
}

func writeReport() {
	e2eMu.Lock()
	defer e2eMu.Unlock()
	payload := map[string]any{
		"binary":  e2eBin,
		"cases":   e2eResults,
		"passed":  countStatus("PASS"),
		"failed":  countStatus("FAIL"),
		"skipped": countStatus("SKIP"),
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return
	}
	data = append(data, '\n')
	_ = os.WriteFile(filepath.Join(e2eOutDir, "report.json"), data, 0o644)
}

func countStatus(status string) int {
	n := 0
	for _, r := range e2eResults {
		if r.Status == status {
			n++
		}
	}
	return n
}

// runner isolates one scenario in its own HOME/agent/workspace directories.
type runner struct {
	t       *testing.T
	bin     string
	root    string
	home    string
	agent   string
	ws      string
	session string
	env     []string
	runs    []runRecord
}

var blockedEnvPrefixes = []string{
	"WE_", "OPENCODE_", "ANTHROPIC_", "OPENAI_", "GEMINI_", "GOOGLE_", "OLLAMA_",
}

func newRunner(t *testing.T) *runner {
	t.Helper()
	root := t.TempDir()
	r := &runner{
		t: t, bin: e2eBin, root: root,
		home: filepath.Join(root, "home"), agent: filepath.Join(root, "agent"),
		ws: filepath.Join(root, "ws"), session: filepath.Join(root, "sessions"),
	}
	for _, d := range []string{r.home, r.agent, r.ws, r.session} {
		if err := os.MkdirAll(d, 0o755); err != nil {
			t.Fatalf("mkdir %s: %v", d, err)
		}
	}
	for _, kv := range os.Environ() {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		blocked := false
		for _, p := range blockedEnvPrefixes {
			if strings.HasPrefix(k, p) {
				blocked = true
				break
			}
		}
		if blocked {
			continue
		}
		r.env = append(r.env, kv)
	}
	r.env = append(r.env,
		"HOME="+r.home,
		"WE_AGENT_DIR="+r.agent,
		"WE_SESSION_DIR="+r.session,
		"TERM=dumb",
		"NO_COLOR=1",
		"LANG=C.UTF-8",
		"E2E_KEY=e2e-key",
	)
	return r
}

func (r *runner) envWith(extra map[string]string) []string {
	if len(extra) == 0 {
		return r.env
	}
	out := make([]string, 0, len(r.env)+len(extra))
	for _, kv := range r.env {
		k := kv
		if i := strings.IndexByte(kv, '='); i >= 0 {
			k = kv[:i]
		}
		if _, ok := extra[k]; ok {
			continue
		}
		out = append(out, kv)
	}
	for k, v := range extra {
		out = append(out, k+"="+v)
	}
	return out
}

type runResult struct {
	Code   int
	Stdout string
	Stderr string
}

func (r *runner) runIn(dir, stdin string, extra map[string]string, args ...string) runResult {
	r.t.Helper()
	return r.runRaw(dir, stdin, extra, args...)
}

func (r *runner) run(stdin string, args ...string) runResult {
	r.t.Helper()
	return r.runRaw(r.ws, stdin, nil, args...)
}

func (r *runner) runRaw(dir, stdin string, extra map[string]string, args ...string) runResult {
	r.t.Helper()
	if dir == "" {
		dir = r.ws
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		r.t.Fatalf("mkdir run dir: %v", err)
	}
	cmd := exec.Command(r.bin, args...)
	cmd.Dir = dir
	cmd.Env = r.envWith(extra)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	var out, errOut bytes.Buffer
	cmd.Stdout = &out
	cmd.Stderr = &errOut
	start := time.Now()
	err := cmd.Run()
	code := 0
	if err != nil {
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		} else {
			r.t.Fatalf("exec %s: %v", strings.Join(args, " "), err)
		}
	}
	rec := runRecord{
		Args: append([]string(nil), args...), Dir: dir, ExitCode: code,
		Stdout: out.String(), Stderr: errOut.String(),
		Duration: time.Since(start).Milliseconds(),
	}
	r.runs = append(r.runs, rec)
	return runResult{Code: code, Stdout: rec.Stdout, Stderr: rec.Stderr}
}

func (r *runner) writeWorkspace(rel, content string, mode os.FileMode) {
	r.t.Helper()
	path := filepath.Join(r.ws, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *runner) writeAgent(rel, content string, mode os.FileMode) {
	r.t.Helper()
	path := filepath.Join(r.agent, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		r.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(content), mode); err != nil {
		r.t.Fatal(err)
	}
}

func (r *runner) readFile(path string) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", err
	}
	return string(data), nil
}

func runCase(t *testing.T, id string, fn func(r *runner) (string, error)) {
	t.Helper()
	start := time.Now()
	r := newRunner(t)
	detail, err := fn(r)
	res := caseResult{ID: id, Duration: time.Since(start).Milliseconds(), Runs: r.runs}
	if err != nil {
		var se skipErr
		if errors.As(err, &se) {
			res.Status = "SKIP"
			res.Detail = se.reason
			t.Logf("%s SKIP: %s", id, se.reason)
		} else {
			res.Status = "FAIL"
			res.Detail = err.Error()
			t.Errorf("%s: %v", id, err)
		}
	} else {
		res.Status = "PASS"
		res.Detail = detail
		t.Logf("%s PASS %s", id, detail)
	}
	if data, merr := json.MarshalIndent(res, "", "  "); merr == nil {
		_ = os.WriteFile(filepath.Join(e2eOutDir, id+".json"), append(data, '\n'), 0o644)
	}
	e2eMu.Lock()
	e2eResults = append(e2eResults, res)
	e2eMu.Unlock()
}

// registryIDs reads the e2e scenario registry (tab-separated rows with ID first).
func registryIDs() (map[string]bool, error) {
	path := filepath.Join("..", "doc", "ai", "qa", "E2E-MATRIX.tsv")
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	out := map[string]bool{}
	for i, line := range strings.Split(string(data), "\n") {
		if i == 0 || strings.TrimSpace(line) == "" {
			continue
		}
		parts := strings.Split(line, "\t")
		if len(parts) < 7 {
			return nil, fmt.Errorf("bad registry row %d: %q", i+1, line)
		}
		out[parts[0]] = true
	}
	return out, nil
}

// mockHTTP captures requests and lets cases install a handler.
type mockHTTP struct {
	srv      *httptest.Server
	mu       sync.Mutex
	requests []mockRequest
	handler  func(req mockRequest, w http.ResponseWriter, r *http.Request)
}

type mockRequest struct {
	Method string
	Path   string
	Header http.Header
	Body   string
}

func newMockHTTP(t *testing.T, handler func(req mockRequest, w http.ResponseWriter, r *http.Request)) *mockHTTP {
	t.Helper()
	m := &mockHTTP{handler: handler}
	m.srv = httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, _ := io.ReadAll(io.LimitReader(r.Body, 8<<20))
		req := mockRequest{Method: r.Method, Path: r.URL.Path, Header: r.Header.Clone(), Body: string(body)}
		m.mu.Lock()
		m.requests = append(m.requests, req)
		m.mu.Unlock()
		m.handler(req, w, r)
	}))
	t.Cleanup(m.srv.Close)
	return m
}

func (m *mockHTTP) reqs() []mockRequest {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]mockRequest(nil), m.requests...)
}

func (m *mockHTTP) reset() {
	m.mu.Lock()
	m.requests = nil
	m.mu.Unlock()
}

func sse(w http.ResponseWriter, events ...string) {
	w.Header().Set("Content-Type", "text/event-stream")
	for _, e := range events {
		_, _ = io.WriteString(w, e+"\n\n")
	}
}

func anthropicText(w http.ResponseWriter, text string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"id":"msg_e2e","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":`+jsonString(text)+`}]}`)
}

func anthropicTool(w http.ResponseWriter, name, input string) {
	w.Header().Set("Content-Type", "application/json")
	_, _ = io.WriteString(w, `{"id":"msg_e2e","type":"message","role":"assistant","model":"m1","content":[{"type":"tool_use","id":"tool_1","name":`+jsonString(name)+`,"input":`+input+`}],"stop_reason":"tool_use"}`)
}

func jsonString(s string) string {
	data, _ := json.Marshal(s)
	return string(data)
}

func modelsYAML(defaultModel string, providers string) string {
	return "default-model: " + defaultModel + "\nproviders:\n" + providers
}

func anthropicProviderYAML(name, baseURL, keyEnv string, models ...string) string {
	var b strings.Builder
	b.WriteString("  " + name + ":\n")
	b.WriteString("    api: anthropic-messages\n")
	b.WriteString("    base-url: " + baseURL + "\n")
	if keyEnv != "" {
		b.WriteString("    api-key-env: " + keyEnv + "\n")
	}
	b.WriteString("    models:\n")
	for _, m := range models {
		b.WriteString("      " + m + ": {}\n")
	}
	return b.String()
}

func formatPath(parts ...string) string { return filepath.Join(parts...) }

// EOF: "harness_test.go"
