// File: "run_json_test.go"

package cmd

import (
	"bufio"
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func Test_Main_RunModeJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"json ok"}]}`))
	}))
	defer srv.Close()
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "json", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	var types []string
	var doneOutcome map[string]any
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("stdout line is not JSONL: %q (%v)", line, err)
		}
		if rec["type"] == nil || rec["ts"] == nil {
			t.Errorf("record missing type/ts: %s", line)
		}
		if rec["type"] == "done" {
			doneOutcome, _ = rec["outcome"].(map[string]any)
		}
		types = append(types, rec["type"].(string))
	}
	if doneOutcome == nil || doneOutcome["reason"] != "completed" || doneOutcome["steps"] != float64(1) || doneOutcome["windows"] != float64(1) {
		t.Errorf("done outcome = %+v, want completed steps=1 windows=1", doneOutcome)
	}
	joined := strings.Join(types, ",")
	for _, want := range []string{"header", "message", "usage", "done"} {
		if !strings.Contains(joined, want) {
			t.Errorf("event types = %v, missing %s", types, want)
		}
	}
	if !strings.Contains(out.String(), `"text":"json ok"`) {
		t.Errorf("assistant text missing in JSONL: %s", out.String())
	}
}

func Test_Main_RunModeJSONError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Error(w, `{"error":{"message":"boom"}}`, http.StatusInternalServerError)
	}))
	defer srv.Close()
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "json", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 1 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	if !strings.Contains(errOut.String(), "we run:") {
		t.Errorf("stderr missing human error: %q", errOut.String())
	}
	lines := strings.Split(strings.TrimSpace(out.String()), "\n")
	if len(lines) == 0 {
		t.Fatal("empty stdout")
	}
	foundError := false
	for _, line := range lines {
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("stdout line not JSON: %q", line)
		}
		if rec["type"] == "error" && rec["source"] == "run" {
			foundError = true
		}
	}
	if !foundError {
		t.Errorf("no run error event in %s", out.String())
	}
}

func Test_Main_RunModeUnknown(t *testing.T) {
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "xml", "hi"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 2 || !strings.Contains(errOut.String(), "unsupported --mode") {
		t.Errorf("unknown mode: code=%d err=%q", code, errOut.String())
	}
}

func Test_Main_RunModeRPC(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"rpc ok"}]}`))
	}))
	defer srv.Close()
	stdin := strings.Join([]string{
		`{"id":1,"method":"initialize"}`,
		`{"id":"p1","method":"prompt","params":{"prompt":"hello"}}`,
	}, "\n") + "\n"
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "rpc", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, IO{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	responses := map[string]map[string]any{}
	events := []map[string]any{}
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var rec map[string]any
		if err := json.Unmarshal([]byte(line), &rec); err != nil {
			t.Fatalf("stdout line not JSON: %q", line)
		}
		if rec["type"] == "response" {
			key := jsonIDKey(rec["id"])
			responses[key] = rec
		} else {
			events = append(events, rec)
		}
	}
	if responses["1"] == nil || responses["1"]["ok"] != true {
		t.Errorf("initialize response missing: %v", responses)
	}
	if responses["p1"] == nil || responses["p1"]["ok"] != true {
		t.Errorf("prompt response missing: %v", responses)
	} else if res, _ := responses["p1"]["result"].(map[string]any); res["text"] != "rpc ok" {
		t.Errorf("prompt result = %v", responses["p1"]["result"])
	}
	foundDone, foundAssistant := false, false
	for _, ev := range events {
		if ev["requestId"] != "p1" {
			continue
		}
		switch ev["type"] {
		case "message":
			if ev["role"] == "assistant" && ev["text"] == "rpc ok" {
				foundAssistant = true
			}
		case "done":
			foundDone = true
		}
	}
	if !foundAssistant || !foundDone {
		t.Errorf("prompt events missing correlation or done: %v", events)
	}
}

func Test_Main_RunModeRPCErrors(t *testing.T) {
	stdin := strings.Join([]string{
		`not-json`,
		`{"id":"u","method":"nope"}`,
		`{"id":"p","method":"prompt","params":{}}`,
		`{"id":"a","method":"abort"}`,
		`{"id":"s","method":"shutdown"}`,
	}, "\n") + "\n"
	var out, errOut bytesBuilder
	code := Main([]string{"we", "run", "--mode", "rpc", "--api-key", "k", "--base-url", "http://127.0.0.1:1", "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, IO{Stdin: strings.NewReader(stdin), Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	got := map[string]string{}
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("line not JSON: %q", sc.Text())
		}
		if rec["type"] != "response" {
			continue
		}
		key := jsonIDKey(rec["id"])
		if rec["ok"] == false {
			errObj, _ := rec["error"].(map[string]any)
			got[key], _ = errObj["code"].(string)
		} else {
			got[key] = "ok"
		}
	}
	if got["u"] != "unknown_method" || got["p"] != "invalid_params" || got["a"] != "ok" || got["s"] != "ok" {
		t.Errorf("responses = %v", got)
	}
	if !strings.Contains(out.String(), `"code":"bad_request"`) {
		t.Errorf("missing bad_request for invalid JSON: %s", out.String())
	}
}

func jsonIDKey(v any) string {
	if str, ok := v.(string); ok {
		return str
	}
	b, _ := json.Marshal(v)
	return string(b)
}

type bytesBuilder struct{ strings.Builder }

func Test_Main_RunModeRPCAbort(t *testing.T) {
	started := make(chan struct{}, 1)
	unblock := make(chan struct{})
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case started <- struct{}{}:
		default:
		}
		select {
		case <-r.Context().Done():
		case <-unblock:
		}
	}))
	defer srv.Close()
	defer close(unblock)
	pr, pw := io.Pipe()
	var out, errOut bytes.Buffer
	done := make(chan int, 1)
	go func() {
		done <- Main([]string{"we", "run", "--mode", "rpc", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session"}, IO{Stdin: pr, Stdout: &out, Stderr: &errOut})
	}()
	_, _ = pw.Write([]byte(`{"id":1,"method":"prompt","params":{"prompt":"block"}}` + "\n"))
	select {
	case <-started:
	case <-time.After(3 * time.Second):
		t.Fatal("prompt request did not reach server")
	}
	_, _ = pw.Write([]byte(`{"id":2,"method":"abort"}` + "\n"))
	_, _ = pw.Write([]byte(`{"id":3,"method":"shutdown"}` + "\n"))
	_ = pw.Close()
	select {
	case code := <-done:
		if code != 0 {
			t.Fatalf("code=%d stderr=%q", code, errOut.String())
		}
	case <-time.After(3 * time.Second):
		t.Fatal("rpc did not finish after abort/shutdown")
	}
	foundAborted, foundPromptAborted, foundShutdown := false, false, false
	sc := bufio.NewScanner(bytes.NewReader(out.Bytes()))
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("line not JSON: %q", sc.Text())
		}
		if rec["type"] != "response" {
			continue
		}
		id := jsonIDKey(rec["id"])
		switch id {
		case "1":
			if errObj, _ := rec["error"].(map[string]any); errObj != nil && errObj["code"] == "aborted" {
				foundPromptAborted = true
			}
		case "2":
			if res, _ := rec["result"].(map[string]any); res != nil && res["aborted"] == true {
				foundAborted = true
			}
		case "3":
			if res, _ := rec["result"].(map[string]any); res != nil && res["shutdown"] == true {
				foundShutdown = true
			}
		}
	}
	if !foundAborted || !foundPromptAborted || !foundShutdown {
		t.Errorf("abort flow: aborted=%v promptAborted=%v shutdown=%v out=%s", foundAborted, foundPromptAborted, foundShutdown, out.String())
	}
}

// EOF: "run_json_test.go"

func Test_Main_RunModeJSONStreaming(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/event-stream")
		_, _ = w.Write([]byte("event: message_start\ndata: {\"type\":\"message_start\",\"message\":{\"id\":\"m1\",\"model\":\"m1\"}}\n\n" +
			"event: content_block_start\ndata: {\"type\":\"content_block_start\",\"index\":0,\"content_block\":{\"type\":\"text\"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"Hi \"}}\n\n" +
			"event: content_block_delta\ndata: {\"type\":\"content_block_delta\",\"index\":0,\"delta\":{\"type\":\"text_delta\",\"text\":\"there\"}}\n\n" +
			"event: message_delta\ndata: {\"type\":\"message_delta\",\"delta\":{\"stop_reason\":\"end_turn\"}}\n\n" +
			"event: message_stop\ndata: {\"type\":\"message_stop\"}\n\n"))
	}))
	defer srv.Close()
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "json", "--api-key", "k", "--base-url", srv.URL, "--provider", "anthropic-messages", "--model", "m1", "--no-session", "hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	var deltas strings.Builder
	foundMessage := false
	sc := bufio.NewScanner(strings.NewReader(out.String()))
	for sc.Scan() {
		var rec map[string]any
		if err := json.Unmarshal(sc.Bytes(), &rec); err != nil {
			t.Fatalf("line not JSON: %q", sc.Text())
		}
		if rec["type"] == "message_update" {
			if s, ok := rec["delta"].(string); ok {
				deltas.WriteString(s)
			}
		}
		if rec["type"] == "message" && rec["role"] == "assistant" && rec["text"] == "Hi there" {
			foundMessage = true
		}
	}
	if deltas.String() != "Hi there" {
		t.Errorf("streamed deltas = %q, want Hi there", deltas.String())
	}
	if !foundMessage {
		t.Errorf("final assistant message missing: %s", out.String())
	}
}
