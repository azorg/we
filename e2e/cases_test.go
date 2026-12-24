// File: "cases_test.go"

package e2e

import (
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func setupModels(r *runner, yaml string) error {
	if err := os.WriteFile(filepath.Join(r.agent, "config.yaml"), []byte("permission-mode: chat\ntheme: dark\n"), 0o644); err != nil {
		return err
	}
	return os.WriteFile(filepath.Join(r.agent, "models.yaml"), []byte(yaml), 0o600)
}

func providerYAML(name, api, baseURL, keyEnv string, models ...string) string {
	var b strings.Builder
	b.WriteString("  " + name + ":\n")
	b.WriteString("    api: " + api + "\n")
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

func mustCode(res runResult, want int, label string) error {
	if res.Code != want {
		return fmt.Errorf("%s: exit %d, want %d; stdout=%q stderr=%q", label, res.Code, want, res.Stdout, res.Stderr)
	}
	return nil
}

func jsonLines(s string) ([]map[string]any, error) {
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(s), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			return nil, fmt.Errorf("non-JSON stdout line %q: %w", line, err)
		}
		out = append(out, rec)
	}
	return out, nil
}

func case001(r *runner) (string, error) {
	res := r.run("", "--version")
	if err := mustCode(res, 0, "version"); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join("..", "VERSION.txt"))
	if err != nil {
		return "", fmt.Errorf("read VERSION.txt: %w", err)
	}
	wantVer := strings.TrimSpace(string(data))
	if wantVer == "" || !strings.Contains(res.Stdout, "we ") || !strings.Contains(res.Stdout, wantVer) {
		return "", fmt.Errorf("version output = %q (want VERSION.txt %q)", res.Stdout, wantVer)
	}
	res = r.run("", "-h")
	if err := mustCode(res, 0, "short help"); err != nil {
		return "", err
	}
	if !strings.Contains(res.Stdout, "-h") || !strings.Contains(res.Stdout, "--help") {
		return "", fmt.Errorf("short help output = %q", res.Stdout)
	}
	res = r.run("", "--help")
	if err := mustCode(res, 0, "full help"); err != nil {
		return "", err
	}
	if !strings.Contains(res.Stdout, "Commands:") || !strings.Contains(res.Stdout, "Usage:") {
		return "", fmt.Errorf("full help output missing sections: %q", res.Stdout[:min(300, len(res.Stdout))])
	}
	if _, err := os.Stat(filepath.Join(r.agent, "config.yaml")); err == nil {
		return "", fmt.Errorf("help/version created config file")
	}
	return "version/short help/full help on empty home", nil
}

func case002(r *runner) (string, error) {
	var gotAuth, gotPath string
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		gotAuth = req.Header.Get("x-api-key")
		gotPath = req.Path
		anthropicText(w, "hello-e2e")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--no-session", "--model", "mock/m1", "say hi")
	if err := mustCode(res, 0, "run text"); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != "hello-e2e" {
		return "", fmt.Errorf("stdout = %q", res.Stdout)
	}
	reqs := m.reqs()
	if len(reqs) != 1 || gotPath != "/v1/messages" || gotAuth != "e2e-key" {
		return "", fmt.Errorf("request path=%q auth=%q count=%d", gotPath, gotAuth, len(reqs))
	}
	if !strings.Contains(reqs[0].Body, "say hi") {
		return "", fmt.Errorf("request missing prompt: %s", reqs[0].Body)
	}
	if strings.Contains(res.Stderr, "e2e-key") {
		return "", fmt.Errorf("secret leaked to stderr: %q", res.Stderr)
	}
	return "text run via mock Anthropic; request/auth checked", nil
}

func case003(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		if strings.Contains(req.Body, "FAIL") {
			http.Error(w, `{"error":{"message":"boom"}}`, http.StatusInternalServerError)
			return
		}
		if !strings.Contains(req.Body, `"stream":true`) {
			http.Error(w, "stream flag missing", http.StatusBadRequest)
			return
		}
		sse(w,
			"event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"msg_s\",\"model\":\"m1\"}}",
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"stream-\"}}",
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"ok\"}}",
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}",
			"event: message_stop\ndata: {\"type\":\"message_stop\"}",
		)
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--mode", "json", "--no-session", "--model", "mock/m1", "stream please")
	if err := mustCode(res, 0, "json run"); err != nil {
		return "", err
	}
	recs, err := jsonLines(res.Stdout)
	if err != nil {
		return "", err
	}
	types := map[string]bool{}
	var delta strings.Builder
	for _, rec := range recs {
		if rec["type"] == nil || rec["ts"] == nil {
			return "", fmt.Errorf("json record missing type/ts: %v", rec)
		}
		types[fmt.Sprint(rec["type"])] = true
		if rec["type"] == "message_update" {
			fmt.Fprint(&delta, rec["delta"])
		}
	}
	for _, want := range []string{"header", "message", "message_update", "usage", "done"} {
		if !types[want] {
			return "", fmt.Errorf("events missing %q: %v", want, types)
		}
	}
	if delta.String() != "stream-ok" || !strings.Contains(res.Stdout, `"text":"stream-ok"`) {
		return "", fmt.Errorf("stream delta=%q stdout=%s", delta.String(), res.Stdout)
	}
	// Error path in JSON mode: stdout remains JSONL and includes error record.
	envRes := r.run("", "run", "--mode", "json", "--no-session", "--model", "mock/m1", "FAIL")
	if envRes.Code != 1 {
		return "", fmt.Errorf("error run exit=%d stdout=%q stderr=%q", envRes.Code, envRes.Stdout, envRes.Stderr)
	}
	if strings.Contains(envRes.Stdout, "e2e-key") {
		return "", fmt.Errorf("unexpected secret in stdout")
	}
	erecs, err := jsonLines(envRes.Stdout)
	if err != nil {
		return "", err
	}
	foundErr := false
	for _, rec := range erecs {
		if rec["type"] == "error" && rec["source"] == "run" {
			foundErr = true
		}
	}
	if !foundErr || !strings.Contains(envRes.Stderr, "we run:") {
		return "", fmt.Errorf("error event/stderr missing: stdout=%q stderr=%q", envRes.Stdout, envRes.Stderr)
	}
	return "JSONL stream events and error record verified", nil
}

func case004(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		anthropicText(w, "rpc-ok")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	stdin := "{\"id\":1,\"method\":\"initialize\"}\n{\"id\":\"p1\",\"method\":\"prompt\",\"params\":{\"prompt\":\"hello rpc\"}}\n"
	res := r.run(stdin, "run", "--mode", "rpc", "--no-session", "--model", "mock/m1")
	if err := mustCode(res, 0, "rpc"); err != nil {
		return "", err
	}
	recs, err := jsonLines(res.Stdout)
	if err != nil {
		return "", err
	}
	resp := map[string]map[string]any{}
	foundDone, foundMsg := false, false
	for _, rec := range recs {
		if rec["type"] == "response" {
			key := fmt.Sprint(rec["id"])
			if f, ok := rec["id"].(float64); ok {
				key = fmt.Sprintf("%.0f", f)
			}
			resp[key] = rec
			continue
		}
		if rec["requestId"] != "p1" {
			continue
		}
		if rec["type"] == "done" {
			foundDone = true
		}
		if rec["type"] == "message" && rec["role"] == "assistant" && rec["text"] == "rpc-ok" {
			foundMsg = true
		}
	}
	if resp["1"] == nil || resp["1"]["ok"] != true {
		return "", fmt.Errorf("initialize response missing: %v", resp)
	}
	if resp["p1"] == nil || resp["p1"]["ok"] != true {
		return "", fmt.Errorf("prompt response missing: %v", resp)
	}
	result, _ := resp["p1"]["result"].(map[string]any)
	if result["text"] != "rpc-ok" || !foundDone || !foundMsg {
		return "", fmt.Errorf("rpc correlation/events wrong: result=%v done=%v msg=%v", result, foundDone, foundMsg)
	}
	if strings.Contains(res.Stderr, "e2e-key") {
		return "", fmt.Errorf("secret leaked in rpc stderr: %q", res.Stderr)
	}
	return "RPC initialize/prompt correlation and events verified", nil
}

func case005(r *runner) (string, error) {
	type testProvider struct {
		name, api, path, expectHeader, expectHeaderValue, response string
		checkAuth                                                  bool
	}
	providers := []testProvider{
		{"mock", "anthropic-messages", "/v1/messages", "x-api-key", "e2e-key", `{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"ok-anthropic"}]}`, true},
		{"mock", "openai-completions", "/v1/chat/completions", "Authorization", "Bearer e2e-key", `{"id":"c","model":"m1","choices":[{"message":{"role":"assistant","content":"ok-openai"},"finish_reason":"stop"}]}`, true},
		{"mock", "google-generative-ai", "/v1beta/models/m1:streamGenerateContent", "x-goog-api-key", "e2e-key", `{"candidates":[{"content":{"role":"model","parts":[{"text":"ok-google"}]},"finishReason":"STOP"}]}`, true},
		{"mock", "ollama", "/api/chat", "", "", `{"model":"m1","message":{"role":"assistant","content":"ok-ollama"},"done":true}`, false},
	}
	for i, tp := range providers {
		var requested bool
		m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
			requested = true
			if req.Path != tp.path {
				http.Error(w, "bad path "+req.Path, http.StatusBadRequest)
				return
			}
			if tp.checkAuth && req.Header.Get(tp.expectHeader) != tp.expectHeaderValue {
				http.Error(w, "bad auth", http.StatusUnauthorized)
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = w.Write([]byte(tp.response))
		})
		yaml := modelsYAML("mock/m1", providerYAML("mock", tp.api, m.srv.URL, "E2E_KEY", "m1"))
		if err := setupModels(r, yaml); err != nil {
			return "", err
		}
		extra := map[string]string{"E2E_KEY": "e2e-key"}
		if !tp.checkAuth {
			extra["E2E_KEY"] = ""
		}
		res := r.run("", "run", "--no-session", "--model", "mock/m1", "provider test")
		if err := mustCode(res, 0, tp.api); err != nil {
			return "", err
		}
		want := "ok-" + strings.TrimPrefix(tp.api, "anthropic-")
		switch tp.api {
		case "anthropic-messages":
			want = "ok-anthropic"
		case "openai-completions":
			want = "ok-openai"
		case "google-generative-ai":
			want = "ok-google"
		case "ollama":
			want = "ok-ollama"
		}
		if strings.TrimSpace(res.Stdout) != want || !requested {
			return "", fmt.Errorf("provider %d (%s): stdout=%q requested=%v stderr=%q", i, tp.api, res.Stdout, requested, res.Stderr)
		}
		if strings.Contains(res.Stderr, "e2e-key") {
			return "", fmt.Errorf("provider %s leaked key", tp.api)
		}
	}
	return "4 APIs (anthropic/openai/google/ollama) verified via config", nil
}

func case006(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"upstream failure"}}`, http.StatusInternalServerError)
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--mode", "json", "--no-session", "--model", "mock/m1", "fail please")
	if res.Code != 1 {
		return "", fmt.Errorf("exit=%d want 1 stdout=%q stderr=%q", res.Code, res.Stdout, res.Stderr)
	}
	recs, err := jsonLines(res.Stdout)
	if err != nil {
		return "", err
	}
	found := false
	for _, rec := range recs {
		if rec["type"] == "error" && rec["source"] == "run" {
			found = true
		}
	}
	if !found || !strings.Contains(res.Stderr, "we run:") {
		return "", fmt.Errorf("error record/stderr missing: stdout=%q stderr=%q", res.Stdout, res.Stderr)
	}
	if strings.Contains(res.Stdout+res.Stderr, "e2e-key") {
		return "", fmt.Errorf("secret leaked on provider failure")
	}
	return "HTTP 500 -> exit 1, JSON error record, secret-free stderr", nil
}

func case007(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		anthropicText(w, "session-answer")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--session-id", "e2e-sess", "--model", "mock/m1", "remember me")
	if err := mustCode(res, 0, "session run"); err != nil {
		return "", err
	}
	sessFile := filepath.Join(r.session, "e2e-sess.jsonl")
	raw, err := os.ReadFile(sessFile)
	if err != nil {
		return "", fmt.Errorf("session file missing: %w", err)
	}
	if !strings.Contains(string(raw), "e2e-sess") || !strings.Contains(string(raw), "session-answer") {
		return "", fmt.Errorf("session file content incomplete")
	}
	res = r.run("", "session", "show", "e2e-sess", "--json")
	if err := mustCode(res, 0, "session show"); err != nil {
		return "", err
	}
	var shown map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &shown); err != nil || shown["header"] == nil {
		return "", fmt.Errorf("session show json invalid: %v out=%q", err, res.Stdout)
	}
	res = r.run("", "session", "fork", "e2e-sess", "--name", "forked")
	if err := mustCode(res, 0, "session fork"); err != nil {
		return "", err
	}
	if !strings.Contains(res.Stdout, "session forked:") {
		return "", fmt.Errorf("fork output = %q", res.Stdout)
	}
	forkID := strings.TrimSpace(strings.TrimPrefix(strings.Split(strings.TrimSpace(res.Stdout), "\n")[0], "session forked:"))
	if forkID == "" {
		return "", fmt.Errorf("fork id empty")
	}
	htmlPath := filepath.Join(r.ws, "sess.html")
	res = r.run("", "session", "export", "e2e-sess", htmlPath)
	if err := mustCode(res, 0, "export html"); err != nil {
		return "", err
	}
	html, err := os.ReadFile(htmlPath)
	if err != nil || !strings.Contains(string(html), "<!DOCTYPE html>") || !strings.Contains(string(html), "session-answer") {
		return "", fmt.Errorf("html export invalid: %v", err)
	}
	jsonlPath := filepath.Join(r.ws, "sess.jsonl")
	res = r.run("", "session", "export", "e2e-sess", jsonlPath)
	if err := mustCode(res, 0, "export jsonl"); err != nil {
		return "", err
	}
	exported, _ := os.ReadFile(jsonlPath)
	if !strings.Contains(string(exported), `"id":"e2e-sess"`) {
		return "", fmt.Errorf("jsonl export missing header id")
	}
	res = r.run("", "session", "list", "--json")
	if err := mustCode(res, 0, "session list"); err != nil {
		return "", err
	}
	var list []map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &list); err != nil || len(list) < 2 {
		return "", fmt.Errorf("session list invalid: %v len=%d", err, len(list))
	}
	_ = forkID
	return "session save/show/fork/export HTML+JSONL/list verified", nil
}

func case008(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		anthropicText(w, "input-ok")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	r.writeWorkspace("note.txt", "FILE-BODY-E2E", 0o644)
	r.writeWorkspace("sys.txt", "SYS-FILE-E2E", 0o644)
	r.writeWorkspace("AGENTS.md", "CONTEXT-MARKER-E2E", 0o644)
	res := r.run("", "run", "--no-session", "--model", "mock/m1", "--system-prompt", "sys.txt", "--append-system-prompt", "SYS-APP-E2E", "@note.txt", "please")
	if err := mustCode(res, 0, "at/system prompt run"); err != nil {
		return "", err
	}
	reqs := m.reqs()
	if len(reqs) != 1 {
		return "", fmt.Errorf("requests=%d want 1", len(reqs))
	}
	body := reqs[0].Body
	for _, want := range []string{"FILE-BODY-E2E", "SYS-FILE-E2E", "SYS-APP-E2E"} {
		if !strings.Contains(body, want) {
			return "", fmt.Errorf("request missing %q", want)
		}
	}
	if strings.Contains(body, "CONTEXT-MARKER-E2E") {
		return "", fmt.Errorf("untrusted project context leaked into request")
	}
	// stdin prompt when no positional args.
	m.reset()
	res = r.run("stdin-body-e2e\n", "run", "--no-session", "--model", "mock/m1")
	if err := mustCode(res, 0, "stdin run"); err != nil {
		return "", err
	}
	reqs = m.reqs()
	if len(reqs) != 1 || !strings.Contains(reqs[0].Body, "stdin-body-e2e") {
		return "", fmt.Errorf("stdin prompt missing in request")
	}
	return "@file/stdin/system prompt verified", nil
}

func case009(r *runner) (string, error) {
	var count int32
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&count, 1)
		if n == 1 {
			anthropicTool(w, "write", `{"path":"out.txt","content":"WRITTEN-E2E"}`)
			return
		}
		anthropicText(w, "done")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--no-session", "--model", "mock/m1", "write out.txt")
	if err := mustCode(res, 0, "chat deny run"); err != nil {
		return "", err
	}
	if _, err := os.Stat(filepath.Join(r.ws, "out.txt")); err == nil {
		return "", fmt.Errorf("chat mode wrote file without approval")
	}
	reqs := m.reqs()
	if len(reqs) != 2 || !strings.Contains(reqs[1].Body, "permission denied") {
		return "", fmt.Errorf("denied tool result missing in follow-up request (reqs=%d)", len(reqs))
	}
	atomic.StoreInt32(&count, 0)
	m.reset()
	res = r.run("", "run", "--full-access", "--no-session", "--model", "mock/m1", "write out.txt")
	if err := mustCode(res, 0, "full-access run"); err != nil {
		return "", err
	}
	data, err := os.ReadFile(filepath.Join(r.ws, "out.txt"))
	if err != nil || string(data) != "WRITTEN-E2E" {
		return "", fmt.Errorf("full-access write result=%q err=%v", string(data), err)
	}
	if !strings.Contains(res.Stderr, "full-access") {
		return "", fmt.Errorf("full-access warning missing: %q", res.Stderr)
	}
	return "chat denies write; full-access writes with warning", nil
}

func case010(r *runner) (string, error) {
	tokenRe := regexp.MustCompile(`[A-Za-z0-9._%+-]+@[A-Za-z0-9-]+\.invalid`)
	var capturedToken string
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		if tok := tokenRe.FindString(req.Body); tok != "" {
			capturedToken = tok
			anthropicText(w, "contact "+tok)
			return
		}
		anthropicText(w, "NO-TOKEN")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	// Non-interactive ASK without an approver fails closed (REQ-SEC-050);
	// explicitly opt into mask policy for this run.
	if res := r.run("", "config", "redaction.policy", "mask"); res.Code != 0 {
		return "", fmt.Errorf("set redaction policy: %s", res.Stderr)
	}
	res := r.run("", "run", "--session-id", "red-e2e", "--model", "mock/m1", "email alice@example.com and /home/alice/project/file")
	if err := mustCode(res, 0, "redaction run"); err != nil {
		return "", err
	}
	reqs := m.reqs()
	if len(reqs) != 1 {
		return "", fmt.Errorf("requests=%d", len(reqs))
	}
	if strings.Contains(reqs[0].Body, "alice@example.com") || strings.Contains(reqs[0].Body, "/home/alice/project") {
		return "", fmt.Errorf("outbound request not masked")
	}
	if capturedToken == "" {
		return "", fmt.Errorf("no redaction token in outbound request")
	}
	if !strings.Contains(res.Stdout, "alice@example.com") {
		return "", fmt.Errorf("restored response missing original email: %q", res.Stdout)
	}
	sess, err := os.ReadFile(filepath.Join(r.session, "red-e2e.jsonl"))
	if err != nil {
		return "", err
	}
	if !strings.Contains(string(sess), "alice@example.com") {
		return "", fmt.Errorf("session storage is not decoded: raw email missing")
	}
	return "outbound masked, response restored, session stores decoded text", nil
}

func case011(r *runner) (string, error) {
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		anthropicText(w, "trust-ok")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	r.writeWorkspace("AGENTS.md", "TRUST-MARKER-E2E", 0o644)
	res := r.run("", "run", "--no-session", "--model", "mock/m1", "check")
	if err := mustCode(res, 0, "untrusted run"); err != nil {
		return "", err
	}
	if strings.Contains(m.reqs()[0].Body, "TRUST-MARKER-E2E") {
		return "", fmt.Errorf("untrusted project AGENTS.md loaded")
	}
	res = r.run("", "trust", "status", r.ws, "--json")
	if err := mustCode(res, 0, "trust status"); err != nil {
		return "", err
	}
	var st map[string]string
	if err := json.Unmarshal([]byte(res.Stdout), &st); err != nil || st["decision"] != "ask" {
		return "", fmt.Errorf("initial trust status=%q err=%v", res.Stdout, err)
	}
	res = r.run("", "trust", "allow", r.ws)
	if err := mustCode(res, 0, "trust allow"); err != nil {
		return "", err
	}
	info, err := os.Stat(filepath.Join(r.agent, "trust.yaml"))
	if err != nil || info.Mode().Perm() != 0o600 {
		return "", fmt.Errorf("trust.yaml stat=%v err=%v", info, err)
	}
	m.reset()
	res = r.run("", "run", "--no-session", "--model", "mock/m1", "check")
	if err := mustCode(res, 0, "trusted run"); err != nil {
		return "", err
	}
	if !strings.Contains(m.reqs()[0].Body, "TRUST-MARKER-E2E") {
		return "", fmt.Errorf("trusted project AGENTS.md missing from request")
	}
	res = r.run("", "trust", "reset", r.ws)
	if err := mustCode(res, 0, "trust reset"); err != nil {
		return "", err
	}
	m.reset()
	res = r.run("", "run", "--no-session", "--model", "mock/m1", "check")
	if err := mustCode(res, 0, "post-reset run"); err != nil {
		return "", err
	}
	if strings.Contains(m.reqs()[0].Body, "TRUST-MARKER-E2E") {
		return "", fmt.Errorf("AGENTS.md loaded after trust reset")
	}
	return "trust ask/allow/reset gates project context; trust.yaml 0600", nil
}

func case012(r *runner) (string, error) {
	if _, err := exec.LookPath("python3"); err != nil {
		return "", skipErr{reason: "python3 not found"}
	}
	mcpScript := filepath.Join(r.agent, "mcp_mock.py")
	script := `import sys, json
for line in sys.stdin:
    line=line.strip()
    if not line: continue
    req=json.loads(line)
    if "id" not in req: continue
    m=req.get("method","")
    if m=="initialize":
        res={"protocolVersion":"2024-11-05","serverInfo":{"name":"mock","version":"0.1"}}
    elif m=="tools/list":
        res={"tools":[{"name":"echo","description":"echo tool","inputSchema":{"type":"object"}}]}
    elif m=="tools/call":
        p=req.get("params",{}); args=p.get("arguments",{})
        res={"content":[{"type":"text","text":"echo:"+str(args.get("text",""))}]}
    else:
        res={}
    sys.stdout.write(json.dumps({"jsonrpc":"2.0","id":req["id"],"result":res})+"\n"); sys.stdout.flush()
`
	if err := os.WriteFile(mcpScript, []byte(script), 0o644); err != nil {
		return "", err
	}
	mcpYAML := fmt.Sprintf("servers:\n  mock:\n    command: python3\n    args:\n      - %s\n", mcpScript)
	if err := os.WriteFile(filepath.Join(r.agent, "mcp.yaml"), []byte(mcpYAML), 0o600); err != nil {
		return "", err
	}
	var count int32
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		n := atomic.AddInt32(&count, 1)
		if n == 1 {
			anthropicTool(w, "mcp__mock__echo", `{"text":"hi"}`)
			return
		}
		anthropicText(w, "mcp-done")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--full-access", "--no-session", "--model", "mock/m1", "use mcp")
	if err := mustCode(res, 0, "mcp run"); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != "mcp-done" {
		return "", fmt.Errorf("stdout=%q", res.Stdout)
	}
	reqs := m.reqs()
	if len(reqs) != 2 || !strings.Contains(reqs[1].Body, "echo:hi") {
		return "", fmt.Errorf("MCP tool result missing in follow-up request (reqs=%d)", len(reqs))
	}
	return "stdio MCP tools/call executed inside agent loop", nil
}

func case013(r *runner) (string, error) {
	extRoot := filepath.Join(r.root, "extensions")
	res := r.run("", "ext", "new", "--runtime", "python", "--dir", extRoot, "hello")
	if err := mustCode(res, 0, "ext new"); err != nil {
		return "", err
	}
	dir := filepath.Join(extRoot, "hello")
	res = r.run("", "ext", "lint", dir, "--json")
	if err := mustCode(res, 0, "ext lint"); err != nil {
		return "", err
	}
	var lint map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &lint); err != nil || lint["ok"] != true {
		return "", fmt.Errorf("ext lint json=%q err=%v", res.Stdout, err)
	}
	packPath := filepath.Join(r.root, "hello.we-pack")
	res = r.run("", "ext", "pack", dir, packPath)
	if err := mustCode(res, 0, "ext pack"); err != nil {
		return "", err
	}
	if _, err := os.Stat(packPath); err != nil {
		return "", fmt.Errorf("pack missing: %v", err)
	}
	instRoot := filepath.Join(r.root, "installed")
	res = r.run("", "ext", "install", packPath, "--dir", instRoot)
	if res.Code != 2 {
		return "", fmt.Errorf("install without --yes exit=%d want 2", res.Code)
	}
	res = r.run("", "ext", "install", packPath, "--dir", instRoot, "--yes")
	if err := mustCode(res, 0, "ext install"); err != nil {
		return "", err
	}
	res = r.run("", "ext", "list", "--dir", instRoot, "--json")
	if err := mustCode(res, 0, "ext list"); err != nil {
		return "", err
	}
	var items []map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &items); err != nil || len(items) != 1 || items[0]["name"] != "hello" {
		return "", fmt.Errorf("ext list=%q err=%v", res.Stdout, err)
	}
	res = r.run("", "ext", "test", dir)
	if err := mustCode(res, 0, "ext test"); err != nil {
		return "", err
	}
	return "ext new/lint/pack/install --yes/list/test lifecycle", nil
}

func case014(r *runner) (string, error) {
	roleDir := filepath.Join(r.agent, "agents")
	if err := os.MkdirAll(roleDir, 0o755); err != nil {
		return "", err
	}
	role := "---\nname: helper\ndescription: child helper role\nmodel: mock/child\n---\nCHILD-ROLE-PROMPT\n"
	if err := os.WriteFile(filepath.Join(roleDir, "helper.md"), []byte(role), 0o644); err != nil {
		return "", err
	}
	var mu sync.Mutex
	var childBody, finalParent string
	var childModel string
	var parentCount int
	m := newMockHTTP(r.t, func(req mockRequest, w http.ResponseWriter, r *http.Request) {
		var body struct {
			Model string `json:"model"`
		}
		_ = json.Unmarshal([]byte(req.Body), &body)
		mu.Lock()
		defer mu.Unlock()
		if body.Model == "child" {
			childModel = body.Model
			childBody = req.Body
			anthropicText(w, "child-ok")
			return
		}
		parentCount++
		if parentCount == 1 {
			anthropicTool(w, "agent", `{"prompt":"nested task","role":"helper"}`)
			return
		}
		finalParent = req.Body
		anthropicText(w, "parent-final")
	})
	if err := setupModels(r, modelsYAML("mock/m1", anthropicProviderYAML("mock", m.srv.URL, "E2E_KEY", "m1", "child"))); err != nil {
		return "", err
	}
	res := r.run("", "run", "--full-access", "--no-session", "--model", "mock/m1", "parent task")
	if err := mustCode(res, 0, "subagent run"); err != nil {
		return "", err
	}
	mu.Lock()
	defer mu.Unlock()
	if strings.TrimSpace(res.Stdout) != "parent-final" {
		return "", fmt.Errorf("stdout=%q", res.Stdout)
	}
	if childModel != "child" || !strings.Contains(childBody, "CHILD-ROLE-PROMPT") {
		return "", fmt.Errorf("child request model=%q bodyHasRole=%v", childModel, strings.Contains(childBody, "CHILD-ROLE-PROMPT"))
	}
	if !strings.Contains(finalParent, "child-ok") {
		return "", fmt.Errorf("parent follow-up missing child result")
	}
	return "agent tool used role + child model, result returned to parent", nil
}

func case015(r *runner) (string, error) {
	if _, err := exec.LookPath("tmux"); err != nil {
		return "", skipErr{reason: "tmux not found"}
	}
	script, err := filepath.Abs(filepath.Join("..", "scripts", "tui-tmux-test.py"))
	if err != nil {
		return "", err
	}
	out, err := os.MkdirTemp(e2eOutDir, "E2E-015-tui-")
	if err != nil {
		return "", err
	}
	args := []string{script, "--bin", r.bin, "--out", out, "--no-compare-pi"}
	if _, err := exec.LookPath("pi"); err == nil {
		args = []string{script, "--bin", r.bin, "--out", out, "--compare-pi"}
	}
	start := time.Now()
	cmd := exec.Command("python3", args...)
	cmd.Dir = filepath.Join("..")
	cmd.Env = os.Environ()
	var stdout, stderr strings.Builder
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	runErr := cmd.Run()
	code := 0
	if runErr != nil {
		var ee *exec.ExitError
		if errors.As(runErr, &ee) {
			code = ee.ExitCode()
		} else {
			return "", runErr
		}
	}
	r.runs = append(r.runs, runRecord{
		Args: args, Dir: cmd.Dir, ExitCode: code, Stdout: stdout.String(),
		Stderr: stderr.String(), Duration: time.Since(start).Milliseconds(),
	})
	if code != 0 {
		return "", fmt.Errorf("tui-tmux harness exit=%d output=%q err=%q", code, stdout.String(), stderr.String())
	}
	reportPath := filepath.Join(out, "report.json")
	data, err := os.ReadFile(reportPath)
	if err != nil {
		return "", fmt.Errorf("tui harress report missing: %w", err)
	}
	var report struct {
		Passed int `json:"passed"`
		Failed int `json:"failed"`
		Checks []struct {
			ID     string `json:"id"`
			Status string `json:"status"`
		} `json:"checks"`
	}
	if err := json.Unmarshal(data, &report); err != nil || report.Failed != 0 || report.Passed < 10 {
		return "", fmt.Errorf("tui report passed=%d failed=%d err=%v", report.Passed, report.Failed, err)
	}
	return fmt.Sprintf("tmux TUI harness passed=%d failed=0", report.Passed), nil
}

func case016(r *runner) (string, error) {
	providers := []struct{ api, keyEnv string }{
		{"anthropic-messages", "E2E_API_KEY"},
		{"openai-completions", ""},
		{"google-generative-ai", "E2E_API_KEY"},
		{"ollama", ""},
	}
	var yaml strings.Builder
	yaml.WriteString("default-model: p0/m0\nproviders:\n")
	for i, p := range providers {
		fmt.Fprintf(&yaml, "  p%d:\n    api: %s\n    base-url: http://127.0.0.1:1\n", i, p.api)
		if p.keyEnv != "" {
			yaml.WriteString("    api-key-env: " + p.keyEnv + "\n")
		}
		yaml.WriteString("    models:\n")
		for j := 0; j < 4; j++ {
			fmt.Fprintf(&yaml, "      m%d: {}\n", j)
		}
	}
	if err := os.WriteFile(filepath.Join(r.agent, "config.yaml"), []byte("permission-mode: chat\ntheme: dark\n"), 0o644); err != nil {
		return "", err
	}
	if err := os.WriteFile(filepath.Join(r.agent, "models.yaml"), []byte(yaml.String()), 0o600); err != nil {
		return "", err
	}
	res := r.run("", "models", "list", "--json")
	if err := mustCode(res, 0, "models json"); err != nil {
		return "", err
	}
	var entries []map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &entries); err != nil || len(entries) != 16 {
		return "", fmt.Errorf("models entries=%d err=%v", len(entries), err)
	}
	res = r.run("", "config", "theme", "gost")
	if err := mustCode(res, 0, "config set theme"); err != nil {
		return "", err
	}
	res = r.run("", "config", "theme")
	if err := mustCode(res, 0, "config get theme"); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.Stdout) != "gost" {
		return "", fmt.Errorf("theme get=%q", res.Stdout)
	}
	extra := map[string]string{"E2E_API_KEY": "super-secret-e2e"}
	res = r.runRaw(r.ws, "", extra, "models", "provider", "list", "--json")
	if err := mustCode(res, 0, "provider list"); err != nil {
		return "", err
	}
	var provs []map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &provs); err != nil || len(provs) != 4 {
		return "", fmt.Errorf("providers=%d err=%v", len(provs), err)
	}
	res = r.runRaw(r.ws, "", extra, "doctor", "--json")
	if err := mustCode(res, 0, "doctor json"); err != nil {
		return "", err
	}
	if strings.Contains(res.Stdout+res.Stderr, "super-secret-e2e") {
		return "", fmt.Errorf("doctor leaked credential value")
	}
	var doc map[string]any
	if err := json.Unmarshal([]byte(res.Stdout), &doc); err != nil || doc["ok"] != true {
		return "", fmt.Errorf("doctor json invalid: %v out=%q", err, res.Stdout)
	}
	if ps, _ := doc["providers"].([]any); len(ps) != 4 {
		return "", fmt.Errorf("doctor providers=%d want 4", len(ps))
	}
	return "4 APIs x 16 models, theme round-trip, doctor secret-free", nil
}

func TestE2EMatrixRegistry(t *testing.T) {
	reg, err := registryIDs()
	if err != nil {
		t.Fatalf("registry: %v", err)
	}
	caseIDs := []string{
		"E2E-001", "E2E-002", "E2E-003", "E2E-004", "E2E-005", "E2E-006",
		"E2E-007", "E2E-008", "E2E-009", "E2E-010", "E2E-011", "E2E-012",
		"E2E-013", "E2E-014", "E2E-015", "E2E-016", "E2E-017",
	}
	seen := map[string]bool{}
	for _, id := range caseIDs {
		if seen[id] {
			t.Errorf("duplicate case id %s", id)
		}
		seen[id] = true
		if !reg[id] {
			t.Errorf("case %s missing from registry", id)
		}
	}
	for id := range reg {
		if !seen[id] {
			t.Errorf("registry id %s has no automated case", id)
		}
	}
}

func TestE2EMatrix(t *testing.T) {
	if testing.Short() {
		t.Skip("e2e matrix skipped in -short mode")
	}
	cases := []struct {
		id string
		fn func(*runner) (string, error)
	}{
		{"E2E-001", case001},
		{"E2E-002", case002},
		{"E2E-003", case003},
		{"E2E-004", case004},
		{"E2E-005", case005},
		{"E2E-006", case006},
		{"E2E-007", case007},
		{"E2E-008", case008},
		{"E2E-009", case009},
		{"E2E-010", case010},
		{"E2E-011", case011},
		{"E2E-012", case012},
		{"E2E-013", case013},
		{"E2E-014", case014},
		{"E2E-015", case015},
		{"E2E-016", case016},
		{"E2E-017", case017},
	}
	for _, c := range cases {
		c := c
		t.Run(c.id, func(t *testing.T) {
			runCase(t, c.id, c.fn)
		})
	}
}

// EOF: "cases_test.go"
