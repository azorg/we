// File: "proxy_test.go"

package calibrate

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"net"
	"net/http"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/azorg/we/internal/config"
)

func TestRunUsesResolvedProxyAndNoPasswordLeak(t *testing.T) {
	dir := t.TempDir()
	const pass = "CalibrateProxySecret-123"
	var mu sync.Mutex
	var auths, urls []string
	proxySrv := &http.Server{Handler: http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		mu.Lock()
		auths = append(auths, r.Header.Get("Proxy-Authorization"))
		urls = append(urls, r.URL.String())
		mu.Unlock()
		var req struct {
			Messages []struct {
				Content string `json:"content"`
			} `json:"messages"`
		}
		_ = json.NewDecoder(r.Body).Decode(&req)
		if len(req.Messages) == 0 || !strings.Contains(req.Messages[0].Content, NeedleCode) {
			t.Errorf("calibration prompt missing needle code")
		}
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"id":"cal","model":"q","choices":[{"message":{"role":"assistant","content":" ` + NeedleCode + ` "},"finish_reason":"stop"}],"usage":{"prompt_tokens":100,"completion_tokens":20,"total_tokens":120}}`))
	})}
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	go func() { _ = proxySrv.Serve(ln) }()
	defer func() { _ = proxySrv.Close() }()
	proxyURL := "http://puser:" + pass + "@" + ln.Addr().String()

	cfg := config.Default()
	cfg.Providers = map[string]config.Provider{
		"local": {
			API: "openai-completions", BaseURL: "http://cal-target.invalid/v1", Proxy: proxyURL,
			Models: map[string]config.Model{"q": {Name: "Q", ContextWindow: 8192, MaxTokens: 512}},
		},
	}
	cfg.DefaultModel = "local/q"
	cfg.Normalize()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("seed config: %v", err)
	}
	svc := &config.Service{Dir: dir}
	if _, err := svc.Update(func(c *config.Config) error {
		c.Providers = cfg.Providers
		c.DefaultModel = cfg.DefaultModel
		return nil
	}); err != nil {
		t.Fatalf("save config: %v", err)
	}
	resolved, err := cfg.Resolve("local/q")
	if err != nil || resolved.Proxy != proxyURL {
		t.Fatalf("resolved proxy = %q err=%v", resolved.Proxy, err)
	}
	res, err := Run(context.Background(), Options{
		Cfg: cfg, Resolved: resolved, Dir: dir,
		PowerWatts: 100, PowerWattsSet: true, Currency: "usd",
		ContextTokens: 128, Runs: 1, Timeout: 5 * time.Second,
	})
	if err != nil {
		t.Fatalf("calibrate via proxy: %v", err)
	}
	if res.EnergyJPerToken <= 0 {
		t.Fatalf("energy result = %+v", res)
	}
	wantAuth := "Basic " + base64.StdEncoding.EncodeToString([]byte("puser:"+pass))
	mu.Lock()
	defer mu.Unlock()
	if len(auths) != 1 || auths[0] != wantAuth {
		t.Errorf("proxy auth headers = %v, want %q", auths, wantAuth)
	}
	if len(urls) != 1 || !strings.HasSuffix(urls[0], "/v1/chat/completions") {
		t.Errorf("proxy urls = %v", urls)
	}
	if strings.Contains(urls[0], pass) {
		t.Errorf("proxy request URL leaked password: %q", urls[0])
	}
}

// EOF: "proxy_test.go"
