// File: "ext_net_client_test.go"

package cmd

import (
	"context"
	"encoding/base64"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
)

func TestNetRequestClientOptions(t *testing.T) {
	t.Setenv("WE_AGENT_DIR", t.TempDir())
	t.Setenv("WE_OFFLINE", "")
	binaryBody := []byte{0x00, 0x01, 0x02, 0xff, 'A'}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/ping":
			_, _ = w.Write([]byte("pong"))
		case "/slow":
			time.Sleep(200 * time.Millisecond)
			_, _ = w.Write([]byte("slow"))
		case "/bytes":
			_, _ = w.Write(binaryBody)
		case "/big":
			_, _ = w.Write([]byte(strings.Repeat("x", 100)))
		case "/echo":
			w.Header().Set("X-Echo", "yes")
			data := make([]byte, 0, 16)
			buf := make([]byte, 16)
			for {
				n, err := r.Body.Read(buf)
				data = append(data, buf[:n]...)
				if err != nil {
					break
				}
			}
			_, _ = w.Write(data)
		case "/redirect":
			http.Redirect(w, r, "/ping", http.StatusFound)
		default:
			http.NotFound(w, r)
		}
	}))
	defer srv.Close()
	host := newExtHost("", false, 2*time.Second, nil)
	call := func(method, path string, opts map[string]any) (map[string]any, error) {
		t.Helper()
		out, err := host.netRequest(context.Background(), method, srv.URL+path, opts)
		if err != nil {
			return nil, err
		}
		m, ok := out.(map[string]any)
		if !ok {
			t.Fatalf("result type %T", out)
		}
		return m, nil
	}

	out, err := call("GET", "/bytes", map[string]any{"encoding": "base64"})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err := base64.StdEncoding.DecodeString(out["body"].(string))
	if err != nil || string(decoded) != string(binaryBody) || out["truncated"] != false {
		t.Fatalf("base64 response = %#v decoded=%v err=%v", out, decoded, err)
	}

	out, err = call("POST", "/echo", map[string]any{
		"body_base64": base64.StdEncoding.EncodeToString(binaryBody),
		"encoding":    "base64",
	})
	if err != nil {
		t.Fatal(err)
	}
	decoded, err = base64.StdEncoding.DecodeString(out["body"].(string))
	if err != nil || string(decoded) != string(binaryBody) {
		t.Fatalf("echo = %#v decoded=%v err=%v", out, decoded, err)
	}
	if headers, _ := out["headers"].(map[string]string); headers["X-Echo"] != "yes" {
		t.Fatalf("echo headers = %#v", out["headers"])
	}

	out, err = call("GET", "/big", map[string]any{"max_bytes": 10})
	if err != nil {
		t.Fatal(err)
	}
	if out["body"] != "xxxxxxxxxx" || out["truncated"] != true {
		t.Fatalf("max_bytes = %#v", out)
	}

	out, err = call("GET", "/redirect", nil)
	if err != nil || out["status"] != http.StatusOK || out["body"] != "pong" {
		t.Fatalf("follow redirect = %#v err=%v", out, err)
	}
	out, err = call("GET", "/redirect", map[string]any{"follow_redirects": false})
	if err != nil || out["status"] != http.StatusFound {
		t.Fatalf("no-follow redirect = %#v err=%v", out, err)
	}

	if _, err := call("GET", "/slow", map[string]any{"timeout_ms": 20}); err == nil {
		t.Fatal("timeout_ms was not enforced")
	}
	if out, err := call("GET", "/slow", map[string]any{"timeout_ms": 1500}); err != nil || out["body"] != "slow" {
		t.Fatalf("generous timeout = %#v err=%v", out, err)
	}

	invalid := []map[string]any{
		{"max_bytes": 0},
		{"max_bytes": DefaultExtensionMaxResponseBytes + 1},
		{"max_bytes": 1.5},
		{"max_bytes": "10"},
		{"timeout_ms": 0},
		{"timeout_ms": -1},
		{"encoding": "hex"},
		{"follow_redirects": "yes"},
		{"body": "text", "body_base64": "dGV4dA=="},
		{"body_base64": "!!!"},
	}
	for _, opts := range invalid {
		if _, err := call("GET", "/ping", opts); err == nil {
			t.Errorf("opts %#v accepted", opts)
		}
	}
}

// EOF: "ext_net_client_test.go"
