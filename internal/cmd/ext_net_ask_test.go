// File: "ext_net_ask_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we/internal/tools"
)

type netAskUI struct {
	recordingExtUI
	mu     sync.Mutex
	allow  bool
	titles []string
}

func (u *netAskUI) Confirm(_ context.Context, title string) (bool, error) {
	u.mu.Lock()
	u.titles = append(u.titles, title)
	u.mu.Unlock()
	return u.allow, nil
}

func TestExtensionNetAskConfirmation(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	manifest := `name: netask
version: 0.1.0
api_version: "1"
runtime: lua
description: network confirmation test
entry: main.lua
permissions:
  net-ask: true
`
	script := `
function register()
  return {tools={{name="probe", description="probe", schema={type="object"}}}, hooks={}}
end
function invoke(name, args)
  local out = we.net.request("GET", args.url)
  return {status = out.status, body = out.body}
end
`
	extDir := writeExtFiles(t, t.TempDir(), "netask", manifest, script)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	ui := &netAskUI{allow: true}
	host := newExtHost(ws, false, 2*time.Second, ui)
	reg := tools.NewRegistry()
	res, err := registerExtensionToolsFullHost(reg, ws, false, []string{extDir}, true, 2*time.Second, host)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	tool, ok := reg.Get("probe")
	if !ok {
		t.Fatal("probe missing")
	}
	call := func(argURL string) (map[string]any, string) {
		raw, _ := json.Marshal(map[string]any{"url": argURL})
		r, err := tool.Handler(context.Background(), ws, raw, tools.StrictPolicy())
		if err != nil {
			t.Fatal(err)
		}
		var out map[string]any
		_ = json.Unmarshal([]byte(r.Output), &out)
		return out, r.Output
	}
	out, text := call(srv.URL)
	if out["status"] != float64(200) || out["body"] != "ok" {
		t.Fatalf("first call = %s", text)
	}
	if _, text := call(srv.URL); !strings.Contains(text, `"status":200`) {
		t.Fatalf("second call = %s", text)
	}
	ui.mu.Lock()
	prompts := len(ui.titles)
	title := ui.titles[0]
	ui.mu.Unlock()
	if prompts != 1 || !strings.Contains(title, "netask") || !strings.Contains(title, "127.0.0.1") {
		t.Fatalf("prompts=%d title=%q", prompts, title)
	}

	denyUI := &netAskUI{allow: false}
	host2 := newExtHost(ws, false, 2*time.Second, denyUI)
	reg2 := tools.NewRegistry()
	res2, err := registerExtensionToolsFullHost(reg2, ws, false, []string{extDir}, true, 2*time.Second, host2)
	if err != nil {
		t.Fatal(err)
	}
	defer res2.cleanup()
	tool2, _ := reg2.Get("probe")
	raw, _ := json.Marshal(map[string]any{"url": srv.URL})
	denied, _ := tool2.Handler(context.Background(), ws, raw, tools.StrictPolicy())
	if !denied.IsError || !strings.Contains(denied.Output, "denied") {
		t.Fatalf("denied = %+v", denied)
	}

	noUI := newExtHost(ws, false, 2*time.Second, nil)
	reg3 := tools.NewRegistry()
	res3, err := registerExtensionToolsFullHost(reg3, ws, false, []string{extDir}, true, 2*time.Second, noUI)
	if err != nil {
		t.Fatal(err)
	}
	defer res3.cleanup()
	tool3, _ := reg3.Get("probe")
	noUIDenied, _ := tool3.Handler(context.Background(), ws, raw, tools.StrictPolicy())
	if !noUIDenied.IsError || !strings.Contains(noUIDenied.Output, "no interactive UI") {
		t.Fatalf("no-ui = %+v", noUIDenied)
	}
}

// EOF: "ext_net_ask_test.go"
