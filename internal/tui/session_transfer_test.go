// File: "session_transfer_test.go"

package tui

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
)

func TestSessionTransferRoundTrip(t *testing.T) {
	ctx := context.Background()
	ws := t.TempDir()
	store := sessionpkg.NewFileStore(t.TempDir())
	msgs := []llm.Message{{Role: "user", Content: "<b>hello</b>"}, {Role: "assistant", Content: "world"}}
	s := &session{
		store: store, opts: Options{WorkDir: ws}, modelRef: "p/source", history: msgs,
		sess: &sessionpkg.Session{Header: sessionpkg.Header{ID: "transfer", Name: "Round trip"}},
	}
	_ = s.sess.SetWebToolsEnabled(true)
	path := filepath.Join(ws, "transfer.jsonl")
	if got := s.handleExport(nil); got != "session exported: "+path {
		t.Fatalf("default export = %q", got)
	}
	if got := s.handleExport([]string{"copy.jsonl"}); got != "session exported: "+filepath.Join(ws, "copy.jsonl") {
		t.Fatalf("relative export = %q", got)
	}
	defaultHTML := filepath.Join(ws, "transfer.html")
	if got := s.handleExport([]string{"--html"}); got != "session exported (html): "+defaultHTML {
		t.Fatalf("default HTML export = %q", got)
	}
	if raw, err := os.ReadFile(defaultHTML); err != nil || !strings.Contains(string(raw), "<!DOCTYPE html>") {
		t.Errorf("default HTML export = %q, err=%v", raw, err)
	}
	html := filepath.Join(ws, "session.HTM")
	if got := s.handleExport([]string{html}); got != "session exported (html): "+html {
		t.Fatalf("HTML export = %q", got)
	}
	data, err := os.ReadFile(html)
	if err != nil {
		t.Fatal(err)
	}
	if !strings.Contains(string(data), "&lt;b&gt;hello&lt;/b&gt;") || !strings.Contains(string(data), "Round trip") || strings.Contains(string(data), "<b>hello</b>") {
		t.Errorf("HTML did not escape the exported transcript or preserve the title: %s", data)
	}
	type event struct {
		name    string
		payload map[string]any
	}
	var events []event
	dst := &session{
		store: store, modelRef: "p/old", history: []llm.Message{{Role: "user", Content: "old"}},
		opts: Options{WorkDir: ws, ExtensionEvent: func(name string, payload map[string]any) {
			events = append(events, event{name, payload})
		}},
	}
	if got := dst.handleImport([]string{"copy.jsonl"}); dst.sess == nil || dst.sess.Header.ID == "" || dst.sess.Header.ID == "transfer" || got != "session imported: "+dst.sess.Header.ID+" (messages: 2)" {
		t.Fatalf("import did not report a new session ID: %q, session = %+v", got, dst.sess)
	}
	id := dst.sess.Header.ID
	wantEvents := []event{
		{"session_before_switch", map[string]any{"import": filepath.Join(ws, "copy.jsonl"), "workdir": ws}},
		{"session_info_changed", map[string]any{"session_id": id, "name": "Round trip", "cwd": ws, "model": "p/source"}},
	}
	if !reflect.DeepEqual(events, wantEvents) || dst.modelRef != "p/source" || !reflect.DeepEqual(dst.history, msgs) {
		t.Errorf("imported model/history/events = %q / %+v / %+v", dst.modelRef, dst.history, events)
	}
	for _, key := range []string{"transfer", id} {
		saved, err := store.Load(ctx, key)
		if err != nil {
			t.Fatal(err)
		}
		if saved.Header.ID != key || saved.Header.Cwd != ws || saved.Header.Model != "p/source" || saved.Header.Name != "Round trip" || !saved.WebToolsEnabled() || !reflect.DeepEqual(saved.Messages, msgs) {
			t.Errorf("persisted session %q = %+v", key, saved)
		}
	}
}

func TestSessionHTMLImportRoundTrip(t *testing.T) {
	ctx := context.Background()
	ws := t.TempDir()
	store := sessionpkg.NewFileStore(t.TempDir())
	source := &sessionpkg.Session{
		Header: sessionpkg.Header{Type: "header", Version: 1, ID: "html-src", Name: "HTML source", Cwd: ws, Model: "p/source"},
		Messages: []llm.Message{
			{Role: "user", Content: "hello"},
			{Role: "assistant", Content: "world"},
		},
	}
	if err := source.SetWebToolsEnabled(true); err != nil {
		t.Fatal(err)
	}
	if err := store.Save(ctx, source); err != nil {
		t.Fatal(err)
	}
	htmlPath := filepath.Join(ws, "export.HTM")
	f, err := os.OpenFile(htmlPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		t.Fatal(err)
	}
	if err := sessionpkg.ExportHTML(source, f); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
	dst := &session{store: store, opts: Options{WorkDir: ws}}
	got := dst.handleImport([]string{"export.HTM"})
	if dst.sess == nil || dst.sess.Header.ID == "" || dst.sess.Header.ID == "html-src" ||
		got != "session imported: "+dst.sess.Header.ID+" (messages: 2)" {
		t.Fatalf("HTML import = %q, session = %+v", got, dst.sess)
	}
	if dst.sess.Header.Name != "HTML source" || dst.modelRef != "p/source" || !dst.sess.WebToolsEnabled() ||
		!reflect.DeepEqual(dst.history, source.Messages) {
		t.Fatalf("HTML imported state = %+v / %q / %+v", dst.sess, dst.modelRef, dst.history)
	}

	// --html forces HTML even for a .jsonl path, while exporting --html overrides a non-HTML extension.
	rawHTML, err := os.ReadFile(htmlPath)
	if err != nil {
		t.Fatal(err)
	}
	forcedJSONL := filepath.Join(ws, "forced.jsonl")
	if err := os.WriteFile(forcedJSONL, rawHTML, 0o600); err != nil {
		t.Fatal(err)
	}
	forced := &session{store: store, opts: Options{WorkDir: ws}}
	if got := forced.handleImport([]string{"--html", "forced.jsonl"}); forced.sess == nil ||
		dst.sess.Header.ID == "" || !strings.HasPrefix(got, "session imported: ") || !strings.Contains(got, "(messages: 2)") {
		t.Fatalf("forced HTML import = %q, session = %+v", got, forced.sess)
	}
	auto := &session{store: store, opts: Options{WorkDir: ws}}
	if got := auto.handleImport([]string{"forced.jsonl"}); !strings.HasPrefix(got, "error: ") || auto.sess != nil {
		t.Fatalf("auto JSONL import of HTML = %q, session = %+v", got, auto.sess)
	}
	forcedOut := filepath.Join(ws, "forced.data")
	exporter := &session{store: store, opts: Options{WorkDir: ws}, modelRef: "p/source", history: source.Messages, sess: source}
	if got := exporter.handleExport([]string{"--html", "forced.data"}); got != "session exported (html): "+forcedOut {
		t.Fatalf("forced HTML export = %q", got)
	}
	rawOut, err := os.ReadFile(forcedOut)
	if err != nil || !strings.Contains(string(rawOut), "<!DOCTYPE html>") {
		t.Fatalf("forced HTML output = %q, err=%v", rawOut, err)
	}
}

func TestSessionTransferFailuresKeepActiveSession(t *testing.T) {
	ws := t.TempDir()
	active := &sessionpkg.Session{Header: sessionpkg.Header{ID: "active"}}
	s := &session{opts: Options{WorkDir: ws}, sess: active, modelRef: "p/active"}
	if got := s.handleImport(nil); got != "usage: /import [--html] <path>" {
		t.Errorf("import usage = %q", got)
	}
	if got := s.handleImport([]string{"--html"}); got != "usage: /import [--html] <path>" {
		t.Errorf("import flag-only usage = %q", got)
	}
	if got := s.handleImport([]string{"missing.jsonl"}); got != "error: session store not configured" {
		t.Errorf("import without store = %q", got)
	}
	if got := s.handleExport(nil); got != "error: session store not configured" {
		t.Errorf("export without store = %q", got)
	}
	s.store = sessionpkg.NewFileStore(t.TempDir())
	for _, transfer := range []struct {
		name string
		run  func([]string) string
	}{
		{"import", s.handleImport}, {"export", s.handleExport},
	} {
		t.Run(transfer.name, func(t *testing.T) {
			path := filepath.Join(ws, "missing", "session.jsonl")
			if got := transfer.run([]string{path}); !strings.HasPrefix(got, "error: ") || !strings.Contains(got, path) {
				t.Errorf("%s missing path = %q, want error naming %s", transfer.name, got, path)
			}
			if _, err := os.Stat(path); !errors.Is(err, os.ErrNotExist) {
				t.Errorf("failed transfer left a file at %s: %v", path, err)
			}
			if s.sess != active || s.modelRef != "p/active" || len(s.history) != 0 {
				t.Errorf("failed transfer changed active session: %+v", s.sess)
			}
		})
	}
}

func TestPreviewRequestUsesExpandedPromptAndPropagatesErrors(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "notes.txt"), []byte("sample notes"), 0o600); err != nil {
		t.Fatal(err)
	}
	history := []llm.Message{{Role: "user", Content: "previous"}}
	s := &session{opts: Options{WorkDir: ws}, modelRef: "p/active", thinking: "low", history: history}
	if got := s.handlePreviewRequest([]string{" "}); got != "usage: /preview-request <prompt...>" {
		t.Errorf("preview usage = %q", got)
	}
	if got := s.handlePreviewRequest([]string{"test"}); got != "error: request preview is not configured" {
		t.Errorf("unconfigured preview = %q", got)
	}
	calls := 0
	s.opts.Previewer = func(_ context.Context, prompt string, attachments []llm.ContentBlock, prior []llm.Message, model string) (string, error) {
		calls++
		if prompt != "inspect \n\n--- file: notes.txt ---\nsample notes\n--- end file: notes.txt ---" || len(attachments) != 0 || !reflect.DeepEqual(prior, history) || model != "p/active:low" {
			t.Errorf("preview input = %q / %+v / %+v / %q", prompt, attachments, prior, model)
		}
		if calls == 2 {
			return "discarded", errors.New("provider refused preview")
		}
		return "masked preview", nil
	}
	if got := s.handlePreviewRequest([]string{"inspect", "@missing.txt"}); !strings.HasPrefix(got, "error: ") || !strings.Contains(got, "missing.txt") || calls != 0 {
		t.Errorf("missing attachment preview = %q, calls = %d", got, calls)
	}
	for _, want := range []string{"masked preview", "error: provider refused preview"} {
		if got := s.handlePreviewRequest([]string{"inspect", "@notes.txt"}); got != want {
			t.Errorf("preview = %q, want %q", got, want)
		}
	}
	if calls != 2 || !reflect.DeepEqual(s.history, history) {
		t.Errorf("preview calls = %d, history = %+v", calls, s.history)
	}
}

// EOF: "session_transfer_test.go"
