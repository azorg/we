//go:build we_firefox_mcp

// File: "bidi_test.go"

package firefox

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestBrowserAttachAndActions(t *testing.T) {
	fake := startFakeBiDi(t)
	b := NewBrowser(Config{
		Port:          fake.port(),
		ProfileDir:    t.TempDir(),
		Headless:      true,
		Timeout:       5 * time.Second,
		ScreenshotDir: t.TempDir(),
	})
	defer b.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	st, err := b.Status(ctx)
	if err != nil {
		t.Fatalf("Status: %v", err)
	}
	if !st.Attached || !st.Headless || st.BrowserVersion != "153.0-fake" || len(st.Tabs) != 1 || !st.Tabs[0].Active {
		t.Fatalf("unexpected status: %+v", st)
	}
	page, err := b.Navigate(ctx, "https://example.test/page")
	if err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if page.Title != "Example" || page.Context != "tab-1" {
		t.Fatalf("unexpected page: %+v", page)
	}
	snap, err := b.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if len(snap.Elements) != 2 || snap.Elements[0].Selector != "e1" || snap.Elements[1].Selector != "e2" {
		t.Fatalf("snapshot elements = %+v", snap.Elements)
	}
	if snap.Text != "Hello world" {
		t.Fatalf("snapshot text = %q", snap.Text)
	}
	if err := b.Click(ctx, "e1", "", 0); err != nil {
		t.Fatalf("Click ref: %v", err)
	}
	fake.mu.Lock()
	clicked := fake.clicked
	fake.mu.Unlock()
	if clicked != "button" {
		t.Fatalf("fake click = %q", clicked)
	}
	if err := b.Click(ctx, "e1", "", 0); err == nil || !strings.Contains(err.Error(), "unknown ref") {
		t.Fatalf("stale ref click error = %v", err)
	}
	if _, err := b.Snapshot(ctx); err != nil {
		t.Fatalf("Snapshot after click: %v", err)
	}
	if err := b.Type(ctx, "e2", "", "abc", true, false, 0); err != nil {
		t.Fatalf("Type: %v", err)
	}
	fake.mu.Lock()
	typed := fake.typed
	fake.mu.Unlock()
	if typed != "typed" {
		t.Fatalf("fake type = %q", typed)
	}
	if got, err := b.Evaluate(ctx, "document.title"); err != nil || got != "Example" {
		t.Fatalf("Evaluate title = %q err=%v", got, err)
	}
	if got, err := b.Evaluate(ctx, "1+1"); err != nil || got != "2" {
		t.Fatalf("Evaluate number = %q err=%v", got, err)
	}
	shot, n, err := b.Screenshot(ctx, filepath.Join(t.TempDir(), "shot.png"))
	if err != nil {
		t.Fatalf("Screenshot: %v", err)
	}
	data, err := os.ReadFile(shot)
	if err != nil || n != len(data) || !bytes.HasPrefix(data, []byte("\x89PNG")) {
		t.Fatalf("screenshot file = %d bytes err=%v", len(data), err)
	}
	tab, err := b.NewTab(ctx, "https://example.test/new")
	if err != nil || tab.Context != "tab-2" {
		t.Fatalf("NewTab = %+v err=%v", tab, err)
	}
	tabs, err := b.Tabs(ctx)
	if err != nil || len(tabs) != 2 || !tabs[1].Active {
		t.Fatalf("Tabs after new = %+v err=%v", tabs, err)
	}
	if err := b.SwitchTab(ctx, "1"); err != nil {
		t.Fatalf("SwitchTab: %v", err)
	}
	tabs, _ = b.Tabs(ctx)
	if len(tabs) != 2 || !tabs[0].Active || tabs[1].Active {
		t.Fatalf("Tabs after switch = %+v", tabs)
	}
	if err := b.CloseTab(ctx, "tab-2"); err != nil {
		t.Fatalf("CloseTab: %v", err)
	}
	tabs, _ = b.Tabs(ctx)
	if len(tabs) != 1 || tabs[0].Context != "tab-1" {
		t.Fatalf("Tabs after close = %+v", tabs)
	}
	if err := b.CloseTab(ctx, "tab-1"); err == nil || !strings.Contains(err.Error(), "last tab") {
		t.Fatalf("close last tab error = %v", err)
	}
	if err := b.Wait(ctx, 1, "", 0); err != nil {
		t.Fatalf("Wait ms: %v", err)
	}
	if err := b.Wait(ctx, 0, "#btn", 500); err != nil {
		t.Fatalf("Wait selector: %v", err)
	}
}

func TestBrowserAttachActiveSessionError(t *testing.T) {
	fake := startFakeBiDi(t)
	fake.sessionErr = "Maximum number of active sessions"
	b := NewBrowser(Config{Port: fake.port(), Timeout: 2 * time.Second, Headless: true})
	err := b.Ensure(context.Background())
	if err == nil || !strings.Contains(err.Error(), "another WebDriver BiDi session") {
		t.Fatalf("Ensure error = %v", err)
	}
}

func TestNormalizeURL(t *testing.T) {
	for _, u := range []string{"https://example.test", "http://127.0.0.1:8080/x", "about:blank", "data:text/html,hi", "file:///tmp/x.html"} {
		if _, err := normalizeURL(u); err != nil {
			t.Errorf("normalizeURL(%q) = %v", u, err)
		}
	}
	for _, u := range []string{"", "javascript:alert(1)", "chrome://settings", "https://", "ftp://example.test"} {
		if _, err := normalizeURL(u); err == nil {
			t.Errorf("normalizeURL(%q) unexpectedly succeeded", u)
		}
	}
}

func TestFormatEvalValue(t *testing.T) {
	if got := formatEvalValue(json.RawMessage(`"hello"`)); got != "hello" {
		t.Errorf("string = %q", got)
	}
	if got := formatEvalValue(json.RawMessage(`{"a":1}`)); got != `{"a":1}` {
		t.Errorf("object = %q", got)
	}
	if got := formatEvalValue(nil); got != "null" {
		t.Errorf("nil = %q", got)
	}
}

func TestLiveFirefoxNavigateAndInteract(t *testing.T) {
	if testing.Short() {
		t.Skip("live Firefox test skipped in -short mode")
	}
	if _, err := exec.LookPath("firefox"); err != nil {
		if _, err2 := exec.LookPath("firefox-esr"); err2 != nil {
			t.Skip("firefox unavailable")
		}
	}
	profile := filepath.Join(t.TempDir(), "profile")
	b := NewBrowser(Config{
		ProfileDir:    profile,
		Headless:      true,
		Timeout:       45 * time.Second,
		ScreenshotDir: t.TempDir(),
	})
	defer b.Close()
	ctx, cancel := context.WithTimeout(context.Background(), 90*time.Second)
	defer cancel()

	html := `<title>We FF</title><h1 id="h">Hello</h1>` +
		`<button id="b" onclick="document.getElementById('out').textContent='clicked'">Click me</button>` +
		`<input id="i"><div id="out">none</div>`
	pageURL := "data:text/html;charset=utf-8," + url.PathEscape(html)
	page, err := b.Navigate(ctx, pageURL)
	if err != nil {
		t.Fatalf("Navigate: %v", err)
	}
	if page.Title != "We FF" {
		t.Fatalf("title = %q", page.Title)
	}
	snap, err := b.Snapshot(ctx)
	if err != nil {
		t.Fatalf("Snapshot: %v", err)
	}
	if !strings.Contains(snap.Text, "Hello") {
		t.Fatalf("snapshot text missing Hello: %q", snap.Text)
	}
	buttonRef, inputRef := "", ""
	for _, el := range snap.Elements {
		if el.Tag == "button" && strings.Contains(el.Name, "Click me") {
			buttonRef = el.Selector
		}
		if el.Tag == "input" {
			inputRef = el.Selector
		}
	}
	if buttonRef == "" || inputRef == "" {
		t.Fatalf("missing refs in snapshot: %+v", snap.Elements)
	}
	if err := b.Click(ctx, buttonRef, "", 250); err != nil {
		t.Fatalf("Click: %v", err)
	}
	if got, err := b.Evaluate(ctx, "document.getElementById('out').textContent"); err != nil || got != "clicked" {
		t.Fatalf("out = %q err=%v", got, err)
	}
	if _, err := b.Snapshot(ctx); err != nil {
		t.Fatalf("Snapshot after click: %v", err)
	}
	if err := b.Type(ctx, "", "#i", "abc", true, false, 50); err != nil {
		t.Fatalf("Type: %v", err)
	}
	if got, err := b.Evaluate(ctx, "document.getElementById('i').value"); err != nil || got != "abc" {
		t.Fatalf("input value = %q err=%v", got, err)
	}
	shotPath := filepath.Join(t.TempDir(), "live.png")
	shot, n, err := b.Screenshot(ctx, shotPath)
	if err != nil {
		t.Fatalf("Screenshot: %v", err)
	}
	raw, err := os.ReadFile(shot)
	if err != nil || n != len(raw) || !bytes.HasPrefix(raw, []byte("\x89PNG\r\n\x1a\n")) {
		t.Fatalf("screenshot = %q n=%d err=%v", shot, n, err)
	}
	st, err := b.Status(ctx)
	if err != nil || !st.Headless || st.BrowserVersion == "" || len(st.Tabs) != 1 {
		t.Fatalf("status = %+v err=%v", st, err)
	}
	if _, err := b.NewTab(ctx, "about:blank"); err != nil {
		t.Fatalf("NewTab: %v", err)
	}
	tabs, err := b.Tabs(ctx)
	if err != nil || len(tabs) != 2 {
		t.Fatalf("tabs = %+v err=%v", tabs, err)
	}
	if err := b.CloseTab(ctx, tabs[1].Context); err != nil {
		t.Fatalf("CloseTab: %v", err)
	}
	if err := b.Close(); err != nil {
		t.Fatalf("Close: %v", err)
	}
}

func decodeMCPLines(t *testing.T, data []byte) []map[string]any {
	t.Helper()
	var out []map[string]any
	for _, line := range strings.Split(strings.TrimSpace(string(data)), "\n") {
		if strings.TrimSpace(line) == "" {
			continue
		}
		var msg map[string]any
		if err := json.Unmarshal([]byte(line), &msg); err != nil {
			t.Fatalf("decode MCP line %q: %v", line, err)
		}
		out = append(out, msg)
	}
	return out
}

func TestServeMCPProtocol(t *testing.T) {
	fake := startFakeBiDi(t)
	cfg := Config{
		Port:          fake.port(),
		ProfileDir:    t.TempDir(),
		Headless:      true,
		Timeout:       5 * time.Second,
		ScreenshotDir: t.TempDir(),
	}
	reqs := strings.Join([]string{
		`{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"test","version":"1"}}}`,
		`{"jsonrpc":"2.0","method":"notifications/initialized"}`,
		`{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}`,
		`{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"browser_status","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":4,"method":"tools/call","params":{"name":"browser_snapshot","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":5,"method":"tools/call","params":{"name":"browser_evaluate","arguments":{"expression":"document.title"}}}`,
		`{"jsonrpc":"2.0","id":6,"method":"tools/call","params":{"name":"browser_click","arguments":{"ref":"e1"}}}`,
		`{"jsonrpc":"2.0","id":7,"method":"tools/call","params":{"name":"browser_wait","arguments":{"ms":1}}}`,
		`{"jsonrpc":"2.0","id":8,"method":"tools/call","params":{"name":"browser_screenshot","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":9,"method":"tools/call","params":{"name":"browser_click","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":10,"method":"tools/call","params":{"name":"nope","arguments":{}}}`,
		`{"jsonrpc":"2.0","id":11,"method":"ping"}`,
	}, "\n") + "\n"
	var out bytes.Buffer
	if err := ServeMCP(context.Background(), cfg, strings.NewReader(reqs), &out); err != nil {
		t.Fatalf("ServeMCP: %v", err)
	}
	msgs := decodeMCPLines(t, out.Bytes())
	if len(msgs) != 11 {
		t.Fatalf("got %d responses, want 11: %s", len(msgs), out.String())
	}
	initRes := msgs[0]["result"].(map[string]any)
	if initRes["protocolVersion"] != "2024-11-05" {
		t.Fatalf("initialize protocolVersion = %v", initRes["protocolVersion"])
	}
	tools := msgs[1]["result"].(map[string]any)["tools"].([]any)
	if len(tools) != 9 {
		t.Fatalf("tools = %d, want 9", len(tools))
	}
	textOf := func(msg map[string]any) string {
		res := msg["result"].(map[string]any)
		content := res["content"].([]any)
		return content[0].(map[string]any)["text"].(string)
	}
	if !strings.Contains(textOf(msgs[2]), "attached") || !strings.Contains(textOf(msgs[2]), "153.0-fake") {
		t.Fatalf("status = %q", textOf(msgs[2]))
	}
	snapText := textOf(msgs[3])
	if !strings.Contains(snapText, "[e1] button \"Run\"") || !strings.Contains(snapText, "Hello world") {
		t.Fatalf("snapshot = %q", snapText)
	}
	if got := textOf(msgs[4]); got != "Example" {
		t.Fatalf("evaluate = %q", got)
	}
	if res := msgs[5]["result"].(map[string]any); res["isError"] != false {
		t.Fatalf("click isError = %v", res["isError"])
	}
	if res := msgs[8]["result"].(map[string]any); res["isError"] != true {
		t.Fatalf("empty click isError = %v", res["isError"])
	}
	if errObj, ok := msgs[9]["error"].(map[string]any); !ok || errObj["code"].(float64) != -32602 {
		t.Fatalf("unknown tool error = %+v", msgs[9])
	}
	fake.mu.Lock()
	closed := fake.closed
	fake.mu.Unlock()
	if !closed {
		t.Errorf("session.end was not sent on EOF")
	}
	_ = base64.StdEncoding
}

// EOF: "bidi_test.go"
