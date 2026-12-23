// File: "export_test.go"

package cmd

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
)

func TestWriteSessionJSONLRecordsAndWriteErrors(t *testing.T) {
	sess := &session.Session{
		Header:   session.Header{Type: "header", ID: "export-records"},
		Messages: []llm.Message{{Role: "user", Content: "hello"}},
		Custom: []session.CustomEntry{{
			CustomType: "test-state", Data: json.RawMessage(`{"enabled":true}`), Index: 1,
		}},
	}
	writeErr := errors.New("export destination stopped accepting records")
	for _, tc := range []struct {
		name string
		fail int
	}{
		{name: "complete"},
		{name: "header failure", fail: 1},
		{name: "message failure", fail: 2},
		{name: "custom record failure", fail: 3},
	} {
		t.Run(tc.name, func(t *testing.T) {
			w := &sessionRecordWriter{fail: tc.fail, err: writeErr}
			err := writeSessionJSONL(sess, w)
			if tc.fail != 0 {
				if !errors.Is(err, writeErr) || w.calls != tc.fail || bytes.Count(w.Bytes(), []byte("\n")) != tc.fail-1 {
					t.Fatalf("write error=%v, calls=%d, output=%q; want failure at record %d with no later writes", err, w.calls, w.String(), tc.fail)
				}
				return
			}
			if err != nil {
				t.Fatal(err)
			}
			lines := strings.Split(w.String(), "\n")
			if len(lines) != 4 || lines[3] != "" {
				t.Fatalf("JSONL = %q, want three newline-terminated records", w.String())
			}
			var header session.Header
			if err := json.Unmarshal([]byte(lines[0]), &header); err != nil || header != sess.Header {
				t.Fatalf("header = %+v, error = %v, want %+v", header, err, sess.Header)
			}
			var msg llm.Message
			if err := json.Unmarshal([]byte(lines[1]), &msg); err != nil || !reflect.DeepEqual(msg, sess.Messages[0]) {
				t.Fatalf("message = %+v, error = %v, want %+v", msg, err, sess.Messages[0])
			}
			var custom session.CustomEntry
			want := sess.Custom[0]
			want.Type = "custom"
			if err := json.Unmarshal([]byte(lines[2]), &custom); err != nil || !reflect.DeepEqual(custom, want) {
				t.Fatalf("custom record = %+v, error = %v, want %+v", custom, err, want)
			}
			if got := sess.Custom[0].Type; got != "" {
				t.Fatalf("export changed the source custom record type to %q", got)
			}
		})
	}
}

type sessionRecordWriter struct {
	bytes.Buffer
	calls int
	fail  int
	err   error
}

func (w *sessionRecordWriter) Write(p []byte) (int, error) {
	w.calls++
	if w.calls == w.fail {
		return 0, w.err
	}
	return w.Buffer.Write(p)
}

func Test_Main_ExportSessionHTMLAndJSONL(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	t.Chdir(ws)
	storeDir := filepath.Join(agentDir, "sessions")
	t.Setenv("WE_SESSION_DIR", storeDir)
	store := session.NewFileStore(storeDir)
	sess := &session.Session{
		Header: session.Header{ID: "exp-sess", Cwd: ws, Model: "p1/m1", Name: "export demo"},
		Messages: []llm.Message{
			{Role: "user", Content: "hello export"},
			{Role: "assistant", Content: "exported reply"},
		},
	}
	if err := store.Save(context.Background(), sess); err != nil {
		t.Fatal(err)
	}

	htmlOut := filepath.Join(ws, "by-id.html")
	code, out, errOut := runMain(t, "--export", "exp-sess", htmlOut)
	if code != 0 || !strings.Contains(out, "exported: "+htmlOut) {
		t.Fatalf("export by id: code=%d out=%q err=%q", code, out, errOut)
	}
	htmlData, err := os.ReadFile(htmlOut)
	if err != nil {
		t.Fatal(err)
	}
	text := string(htmlData)
	if !strings.Contains(strings.ToLower(text), "<html") || !strings.Contains(text, "hello export") || !strings.Contains(text, "exported reply") {
		t.Errorf("HTML export missing content: %q", text)
	}

	// Export by relative session file path with derived output.
	if err := store.Export(context.Background(), "exp-sess", mustCreate(t, filepath.Join(ws, "session.jsonl"))); err != nil {
		t.Fatal(err)
	}
	code, out, errOut = runMain(t, "--export", "session.jsonl")
	if code != 0 || !strings.Contains(out, "exported: session.html") {
		t.Fatalf("derived html export: code=%d out=%q err=%q", code, out, errOut)
	}
	if data, err := os.ReadFile(filepath.Join(ws, "session.html")); err != nil || !strings.Contains(string(data), "hello export") {
		t.Errorf("derived session.html missing/empty: err=%v data=%q", err, data)
	}

	jsonOut := filepath.Join(ws, "export.jsonl")
	code, out, errOut = runMain(t, "--export=session.jsonl", jsonOut)
	if code != 0 || !strings.Contains(out, "exported: "+jsonOut) {
		t.Fatalf("jsonl export: code=%d out=%q err=%q", code, out, errOut)
	}
	raw, err := os.ReadFile(jsonOut)
	if err != nil {
		t.Fatal(err)
	}
	lines := strings.Split(strings.TrimSpace(string(raw)), "\n")
	if len(lines) != 3 {
		t.Fatalf("jsonl lines = %d, want 3: %q", len(lines), raw)
	}
	var h session.Header
	if err := json.Unmarshal([]byte(lines[0]), &h); err != nil || h.ID != "exp-sess" {
		t.Errorf("jsonl header = %+v err=%v", h, err)
	}
}

func mustCreate(t *testing.T, path string) *os.File {
	t.Helper()
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func Test_Main_ExportErrors(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	code, out, errOut := runMain(t, "--export")
	if code != 2 || out != "" || !strings.Contains(errOut, "usage: we --export") {
		t.Errorf("export no args: code=%d out=%q err=%q", code, out, errOut)
	}
	code, out, errOut = runMain(t, "--export", "missing-session.jsonl")
	if code != 1 || out != "" || !strings.Contains(errOut, "we --export:") {
		t.Errorf("export missing: code=%d out=%q err=%q", code, out, errOut)
	}
}

func Test_Main_ExportDestinationBoundaries(t *testing.T) {
	dir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", dir)
	t.Chdir(t.TempDir())
	storeDir := filepath.Join(dir, "sessions")
	t.Setenv("WE_SESSION_DIR", storeDir)
	sess := &session.Session{
		Header:   session.Header{ID: "export-destination"},
		Messages: []llm.Message{{Role: "user", Content: "destination test message"}},
	}
	if err := session.NewFileStore(storeDir).Save(t.Context(), sess); err != nil {
		t.Fatal(err)
	}

	for _, tc := range []struct {
		name   string
		input  string
		output string
		code   int
		stderr string
	}{
		{name: "blank input", input: " \t", output: "-", code: 2, stderr: "input file is required"},
		{name: "blank output", input: sess.Header.ID, output: " \t", code: 2, stderr: "output path is empty"},
		{name: "directory output", input: sess.Header.ID, output: dir, code: 1, stderr: dir},
	} {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := runMain(t, "--export", tc.input, tc.output)
			if code != tc.code || out != "" || !strings.HasPrefix(errOut, "we --export: ") || !strings.Contains(errOut, tc.stderr) {
				t.Fatalf("export: exit=%d stdout=%q stderr=%q; want exit=%d, no stdout and stderr containing %q", code, out, errOut, tc.code, tc.stderr)
			}
		})
	}

	code, out, errOut := runMain(t, "--export", sess.Header.ID, "-")
	if code != 0 || errOut != "" || !strings.Contains(out, "<!DOCTYPE html>") || !strings.Contains(out, "destination test message") || strings.Contains(out, "exported:") {
		t.Fatalf("export to stdout: exit=%d stdout=%q stderr=%q", code, out, errOut)
	}
}

// EOF: "export_test.go"
