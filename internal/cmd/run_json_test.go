// File: "run_json_test.go"

package cmd

import (
	"bufio"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func Test_Main_RunModeJSON(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"id":"m","type":"message","role":"assistant","content":[{"type":"text","text":"json ok"}]}`))
	}))
	defer srv.Close()
	var out, errOut strings.Builder
	code := Main([]string{"we", "run", "--mode", "json", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session", "hello"}, IO{Stdout: &out, Stderr: &errOut})
	if code != 0 {
		t.Fatalf("code=%d stderr=%q", code, errOut.String())
	}
	var types []string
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
		types = append(types, rec["type"].(string))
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
	code := Main([]string{"we", "run", "--mode", "json", "--api-key", "k", "--base-url", srv.URL, "--model", "m1", "--no-session", "hello"}, IO{Stdout: &out, Stderr: &errOut})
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

// EOF: "run_json_test.go"
