// File: "cdp.go"

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/pkg/mcpbrowser"
)

const (
	cdpHTTPTimeout = 2 * time.Second
	cdpLoadTimeout = 20 * time.Second
)

// chromiumDriver implements mcpbrowser.Driver for Chromium (and other
// Chromium-based browsers) over the DevTools Protocol (CDP).
type chromiumDriver struct{}

// NewDriver returns the Chromium DevTools Protocol driver.
func NewDriver() mcpbrowser.Driver { return chromiumDriver{} }

func (chromiumDriver) Name() string { return "chromium" }

func (chromiumDriver) BinaryEnv() string { return "WE_CHROMIUM_BIN" }

func (chromiumDriver) BinaryNames() []string {
	return []string{"chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome"}
}

func (chromiumDriver) DefaultProfileName() string { return "chromium-profile" }

func (chromiumDriver) DefaultScreenshotDir() string { return filepath.Join("build", "chromium") }

func (chromiumDriver) LaunchArgs(profileDir string, port int, headless bool) []string {
	args := []string{
		"--remote-debugging-port=" + strconv.Itoa(port),
		"--user-data-dir=" + profileDir,
		"--no-first-run",
		"--no-default-browser-check",
	}
	if headless {
		args = append(args, "--headless=new")
	}
	return append(args, "about:blank")
}

func (chromiumDriver) Connect(ctx context.Context, port int) (mcpbrowser.Session, error) {
	endpoint := "http://127.0.0.1:" + strconv.Itoa(port) + "/json/version"
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	resp, err := (&http.Client{Timeout: cdpHTTPTimeout}).Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("chromium: %s HTTP %d", endpoint, resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return nil, fmt.Errorf("chromium: read /json/version: %w", err)
	}
	var info struct {
		Browser              string `json:"Browser"`
		WebSocketDebuggerURL string `json:"webSocketDebuggerUrl"`
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return nil, fmt.Errorf("chromium: decode /json/version: %w", err)
	}
	if strings.TrimSpace(info.WebSocketDebuggerURL) == "" {
		return nil, errors.New("chromium: /json/version returned no webSocketDebuggerUrl")
	}
	ws, err := mcpbrowser.DialWS(ctx, info.WebSocketDebuggerURL, cdpHTTPTimeout)
	if err != nil {
		return nil, err
	}
	return &cdpSession{
		ws:       ws,
		version:  info.Browser,
		sessions: map[string]string{},
		enabled:  map[string]bool{},
		loads:    map[string]int{},
	}, nil
}

type cdpSession struct {
	ws      *mcpbrowser.WSConn
	mu      sync.Mutex
	nextID  int64
	version string

	sessions map[string]string // target id -> CDP session id
	enabled  map[string]bool   // session id -> Page.enable sent
	loads    map[string]int    // session id -> Page.loadEventFired count
}

type cdpResponse struct {
	ID        int64           `json:"id"`
	Method    string          `json:"method"`
	SessionID string          `json:"sessionId"`
	Result    json.RawMessage `json:"result"`
	Error     *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
}

type cdpTarget struct {
	TargetID string `json:"targetId"`
	Type     string `json:"type"`
	Title    string `json:"title"`
	URL      string `json:"url"`
	Attached bool   `json:"attached"`
}

func (c *cdpSession) Version() string { return c.version }

// call sends one CDP command (browser-level when sessionID is empty) and
// waits for the matching response, skipping and accounting for events.
func (c *cdpSession) call(ctx context.Context, sessionID, method string, params any, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.callLocked(ctx, sessionID, method, params, out)
}

func (c *cdpSession) callLocked(ctx context.Context, sessionID, method string, params any, out any) error {
	c.nextID++
	id := c.nextID
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	if sessionID != "" {
		req["sessionId"] = sessionID
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if err := c.ws.WriteText(data); err != nil {
		return fmt.Errorf("chromium: write %s: %w", method, err)
	}
	for {
		raw, err := c.ws.ReadMessage(ctx, 0)
		if err != nil {
			return fmt.Errorf("chromium: read %s: %w", method, err)
		}
		var resp cdpResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return fmt.Errorf("chromium: decode %s response: %w", method, err)
		}
		if resp.ID == 0 {
			// Event notification (for example Page.loadEventFired).
			if resp.Method == "Page.loadEventFired" && resp.SessionID != "" {
				c.loads[resp.SessionID]++
			}
			continue
		}
		if resp.ID != id {
			continue
		}
		if resp.Error != nil {
			return fmt.Errorf("chromium: %s: %s", method, resp.Error.Message)
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("chromium: decode %s result: %w", method, err)
			}
		}
		return nil
	}
}

// sessionFor returns the CDP session for targetID, attaching and enabling
// page events on first use.
func (c *cdpSession) sessionFor(ctx context.Context, targetID string) (string, error) {
	c.mu.Lock()
	sid := c.sessions[targetID]
	c.mu.Unlock()
	if sid != "" {
		return sid, nil
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if sid = c.sessions[targetID]; sid != "" {
		return sid, nil
	}
	var res struct {
		SessionID string `json:"sessionId"`
	}
	if err := c.callLocked(ctx, "", "Target.attachToTarget", map[string]any{"targetId": targetID, "flatten": true}, &res); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.SessionID) == "" {
		return "", errors.New("chromium: Target.attachToTarget returned no sessionId")
	}
	c.sessions[targetID] = res.SessionID
	if !c.enabled[res.SessionID] {
		if err := c.callLocked(ctx, res.SessionID, "Page.enable", nil, nil); err != nil {
			return "", err
		}
		c.enabled[res.SessionID] = true
	}
	return res.SessionID, nil
}

func (c *cdpSession) evalRaw(ctx context.Context, sessionID, expr string) (json.RawMessage, error) {
	var res struct {
		Result struct {
			Type  string          `json:"type"`
			Value json.RawMessage `json:"value"`
		} `json:"result"`
		ExceptionDetails *struct {
			Text      string `json:"text"`
			Exception *struct {
				Description string `json:"description"`
			} `json:"exception"`
		} `json:"exceptionDetails"`
	}
	if err := c.call(ctx, sessionID, "Runtime.evaluate", map[string]any{
		"expression":    mcpbrowser.EvalScript(expr),
		"awaitPromise":  true,
		"returnByValue": true,
	}, &res); err != nil {
		return nil, err
	}
	if res.ExceptionDetails != nil {
		msg := res.ExceptionDetails.Text
		if res.ExceptionDetails.Exception != nil && res.ExceptionDetails.Exception.Description != "" {
			msg = res.ExceptionDetails.Exception.Description
		}
		if msg == "" {
			msg = "script exception"
		}
		return nil, errors.New(msg)
	}
	if res.Result.Type != "string" {
		return nil, fmt.Errorf("chromium: script result type %q (want string)", res.Result.Type)
	}
	var envelope string
	if err := json.Unmarshal(res.Result.Value, &envelope); err != nil {
		return nil, fmt.Errorf("chromium: decode script result: %w", err)
	}
	return mcpbrowser.EvalEnvelope(envelope)
}

func (c *cdpSession) Tabs(ctx context.Context) ([]mcpbrowser.Tab, error) {
	var res struct {
		TargetInfos []cdpTarget `json:"targetInfos"`
	}
	if err := c.call(ctx, "", "Target.getTargets", nil, &res); err != nil {
		return nil, err
	}
	tabs := make([]mcpbrowser.Tab, 0, len(res.TargetInfos))
	for _, target := range res.TargetInfos {
		if target.Type != "page" {
			continue
		}
		tabs = append(tabs, mcpbrowser.Tab{Context: target.TargetID, URL: target.URL, Title: target.Title})
	}
	return tabs, nil
}

func (c *cdpSession) NewTab(ctx context.Context) (string, error) {
	var res struct {
		TargetID string `json:"targetId"`
	}
	if err := c.call(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank"}, &res); err != nil {
		return "", err
	}
	if strings.TrimSpace(res.TargetID) == "" {
		return "", errors.New("chromium: Target.createTarget returned no targetId")
	}
	return res.TargetID, nil
}

func (c *cdpSession) CloseTab(ctx context.Context, id string) error {
	var res struct {
		Success bool `json:"success"`
	}
	if err := c.call(ctx, "", "Target.closeTarget", map[string]any{"targetId": id}, &res); err != nil {
		return err
	}
	c.mu.Lock()
	delete(c.sessions, id)
	c.mu.Unlock()
	return nil
}

func (c *cdpSession) Navigate(ctx context.Context, targetID, rawURL string) error {
	sid, err := c.sessionFor(ctx, targetID)
	if err != nil {
		return err
	}
	c.mu.Lock()
	before := c.loads[sid]
	c.mu.Unlock()
	var res struct {
		FrameID   string `json:"frameId"`
		ErrorText string `json:"errorText"`
	}
	if err := c.call(ctx, sid, "Page.navigate", map[string]any{"url": rawURL}, &res); err != nil {
		return err
	}
	if res.ErrorText != "" {
		return fmt.Errorf("chromium: navigate %s: %s", rawURL, res.ErrorText)
	}
	deadline := time.Now().Add(cdpLoadTimeout)
	var completeSince time.Time
	for {
		// Runtime.evaluate reads pending events too, so the load counter
		// advances when Page.loadEventFired arrives.
		raw, evalErr := c.evalRaw(ctx, sid, "({r: document.readyState, u: location.href})")
		var state struct {
			R string `json:"r"`
			U string `json:"u"`
		}
		complete := evalErr == nil && json.Unmarshal(raw, &state) == nil && state.R == "complete"
		c.mu.Lock()
		loaded := c.loads[sid] > before
		c.mu.Unlock()
		if complete && loaded {
			return nil
		}
		if complete {
			if completeSince.IsZero() {
				completeSince = time.Now()
			}
			// Same-document or no-op navigations (about:blank, same URL)
			// may not emit a load event; accept a stable complete document.
			if strings.TrimRight(state.U, "/") == strings.TrimRight(rawURL, "/") && time.Since(completeSince) >= 250*time.Millisecond {
				return nil
			}
		} else {
			completeSince = time.Time{}
		}
		if ctx.Err() != nil {
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("chromium: timeout waiting for load of %s", rawURL)
		}
		if !sleepCtx(ctx, 50*time.Millisecond) {
			return ctx.Err()
		}
	}
}

func (c *cdpSession) EvalJSON(ctx context.Context, targetID, expr string) (json.RawMessage, error) {
	sid, err := c.sessionFor(ctx, targetID)
	if err != nil {
		return nil, err
	}
	return c.evalRaw(ctx, sid, expr)
}

func (c *cdpSession) Screenshot(ctx context.Context, targetID string) (string, error) {
	sid, err := c.sessionFor(ctx, targetID)
	if err != nil {
		return "", err
	}
	var res struct {
		Data string `json:"data"`
	}
	if err := c.call(ctx, sid, "Page.captureScreenshot", map[string]any{"format": "png"}, &res); err != nil {
		return "", err
	}
	return res.Data, nil
}

func (c *cdpSession) Close(ctx context.Context) error {
	if err := c.ws.Close(); err != nil && !errors.Is(err, mcpbrowser.ErrWSClosed) {
		return err
	}
	return nil
}

func sleepCtx(ctx context.Context, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return false
	case <-t.C:
		return true
	}
}

// EOF: "cdp.go"
