// File: "ext_request_jobs_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
)

func TestProductionRequestTasks(t *testing.T) {
	resume := make(chan struct{})
	started, stopped := make(chan struct{}), make(chan struct{})
	ctx, cancel := context.WithTimeout(t.Context(), 10*time.Second)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		switch req.URL.Path {
		case "/slow":
			w.WriteHeader(http.StatusOK)
			w.(http.Flusher).Flush()
			close(started)
			select {
			case <-req.Context().Done():
				close(stopped)
			case <-ctx.Done():
			}
		case "/short":
			w.WriteHeader(http.StatusNotFound)
			_, _ = io.WriteString(w, "abcdef")
		default:
			var request struct {
				Model  string `json:"model"`
				Stream bool   `json:"stream"`
			}
			if err := json.NewDecoder(req.Body).Decode(&request); err != nil || request.Model != "m" {
				t.Errorf("unexpected model %q: %v", request.Model, err)
			}
			if request.Stream {
				w.Header().Set("Content-Type", "text/event-stream")
				_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"reasoning_content":"hidden"}}]}`+"\n\n"+`data: {"choices":[{"delta":{"content":"первая"}}]}`+"\n\n")
				w.(http.Flusher).Flush()
				select {
				case <-resume:
				case <-ctx.Done():
					return
				case <-req.Context().Done():
					return
				}
				_, _ = io.WriteString(w, `data: {"choices":[{"delta":{"content":" часть"},"finish_reason":"stop"}]}`+"\n\ndata: [DONE]\n\n")
				return
			}
			w.Header().Set("Content-Type", "application/json")
			_, _ = io.WriteString(w, `{"choices":[{"message":{"role":"assistant","content":"готово"},"finish_reason":"stop"}]}`)
		}
	}))
	defer srv.Close()
	defer cancel()
	u, err := url.Parse(srv.URL)
	if err != nil {
		t.Fatal(err)
	}
	home, path, svc := timerGrantFixture(t, strings.ReplaceAll(`
local jobs = {}
local function save(key, id, err)
 jobs[key]=id
 return id and "started" or err.code
end
registerCommand("slow", {handler=function() return save("slow",we.net.requestAsync({url="BASE/slow"})) end})
registerCommand("short", {handler=function() return save("short",we.net.requestAsync({url="BASE/short",max_bytes=3})) end})
registerCommand("fast", {handler=function() return save("fast",we.model.completeAsync({{role="user",content="hello"}},{model="mock/m"})) end})
registerCommand("stream-test", {handler=function() return save("stream",we.model.stream({{role="user",content="hello"}},{model="mock/m"})) end})
registerCommand("read-test", {handler=function()
 local item, err = we.task.read(jobs.stream)
 if not item then return err.code end
 if item.truncated then return "truncated" end
 return item.text
end})
registerCommand("stop", {handler=function() return tostring(we.task.cancel(jobs.slow)) end})
registerCommand("collect", {handler=function(args)
 local result,err=we.task.result(jobs[args.args[1]])
 if not result then return err.code end
 if not result.value then return result.status end
 local v=result.value
 return v.text or (v.status..":"..v.body..":"..tostring(v.truncated))
end})`, "BASE", srv.URL))
	file := filepath.Join(path, "manifest.yaml")
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatal(err)
	}
	data = []byte(strings.Replace(string(data), "session-timers: true", "session-tasks: true, model: true, net: [\""+u.Hostname()+"\"]", 1))
	if err = os.WriteFile(file, data, 0600); err != nil {
		t.Fatal(err)
	}
	models := "default-model: mock/m\nproviders:\n  mock:\n    api: openai-completions\n    base-url: " + srv.URL + "\n    models: {m: {}}\n"
	if err = os.WriteFile(filepath.Join(home, "models.yaml"), []byte(models), 0600); err != nil {
		t.Fatal(err)
	}
	if _, err = svc.Grant(perm.Project, "session-tasks", path, perm.Allow); err != nil {
		t.Fatal(err)
	}
	h := newExtHost(svc.Workspace, true, 0, nil)
	h.enableSessionTimers()
	defer h.stopSessionTimers()
	res, err := registerExtensionToolsFullHost(tools.NewBuiltins(), svc.Workspace, true, nil, false, 0, h)
	if err != nil {
		t.Fatal(err)
	}
	defer res.cleanup()
	h.setTimerSession("requests")
	call := func(name string, args ...string) string {
		t.Helper()
		for _, c := range res.commands {
			if c.Name == name {
				v, err := c.Run(args)
				if err != nil {
					t.Fatal(err)
				}
				return v
			}
		}
		t.Fatalf("missing command %s", name)
		return ""
	}
	collect := func(name, want string) {
		t.Helper()
		for {
			got := call("collect", name)
			if got == want {
				return
			}
			if got != "pending" || ctx.Err() != nil {
				t.Fatalf("%s: got %q want %q", name, got, want)
			}
			time.Sleep(5 * time.Millisecond)
		}
	}
	if got := call("slow"); got != "started" {
		t.Fatal(got)
	}
	select {
	case <-started:
	case <-ctx.Done():
		t.Fatal("slow request did not start")
	}
	h.setModelRef("other/unknown")
	for _, name := range []string{"fast", "short"} {
		if got := call(name); got != "started" {
			t.Fatal(got)
		}
	}
	collect("fast", "готово")
	collect("short", "404:abc:true")
	if call("collect", "slow") != "pending" || call("stop") != "true" {
		t.Fatal("slow request should still be running")
	}
	select {
	case <-stopped:
	case <-ctx.Done():
		t.Fatal("transport missed cancellation")
	}
	collect("slow", "cancelled")
	if got := call("stream-test"); got != "started" {
		t.Fatal(got)
	}
	for {
		got := call("read-test")
		if got == "первая" {
			break
		}
		if got != "" || ctx.Err() != nil {
			t.Fatalf("unexpected preview: %q", got)
		}
		time.Sleep(time.Millisecond)
	}
	if call("read-test") != "" || call("collect", "stream") != "pending" {
		t.Fatal("preview duplicated or blocked until end")
	}
	close(resume)
	collect("stream", "первая часть")
	if call("read-test") != "not_found" {
		t.Fatal("consumed stream still readable")
	}
}

// EOF: "ext_request_jobs_test.go"
