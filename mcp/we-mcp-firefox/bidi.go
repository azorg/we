// File: "bidi.go"

package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/pkg/mcpbrowser"
)

const bidiDialTimeout = 2 * time.Second

// bidiDriver implements mcpbrowser.Driver for Firefox over WebDriver BiDi.
type bidiDriver struct{}

// NewDriver returns the Firefox WebDriver BiDi driver.
func NewDriver() mcpbrowser.Driver { return bidiDriver{} }

func (bidiDriver) Name() string { return "firefox" }

func (bidiDriver) BinaryEnv() string { return "WE_FIREFOX_BIN" }

func (bidiDriver) BinaryNames() []string { return []string{"firefox", "firefox-esr"} }

func (bidiDriver) DefaultProfileName() string { return "firefox-profile" }

func (bidiDriver) DefaultScreenshotDir() string { return filepath.Join("build", "firefox") }

func (bidiDriver) LaunchArgs(profileDir string, port int, headless bool) []string {
	args := []string{"--no-remote", "--profile", profileDir, "--remote-debugging-port", strconv.Itoa(port)}
	if headless {
		args = append(args, "--headless")
	}
	return append(args, "about:blank")
}

func (bidiDriver) Connect(ctx context.Context, port int) (mcpbrowser.Session, error) {
	ws, err := mcpbrowser.DialWS(ctx, "ws://127.0.0.1:"+strconv.Itoa(port)+"/session", bidiDialTimeout)
	if err != nil {
		return nil, err
	}
	c := &bidiClient{ws: ws}
	var result struct {
		Capabilities map[string]any `json:"capabilities"`
	}
	if err := c.call(ctx, "session.new", map[string]any{"capabilities": map[string]any{}}, &result); err != nil {
		_ = ws.Close()
		if strings.Contains(strings.ToLower(err.Error()), "maximum number of active sessions") {
			return nil, fmt.Errorf("%w (another WebDriver BiDi session is active on this Firefox; close it or use a separate --port)", err)
		}
		return nil, err
	}
	if v, ok := result.Capabilities["browserVersion"].(string); ok {
		c.version = v
	}
	return c, nil
}

type bidiClient struct {
	ws      *mcpbrowser.WSConn
	mu      sync.Mutex
	nextID  int64
	version string
}

type bidiResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	Type    string          `json:"type"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   string          `json:"error"`
	Message string          `json:"message"`
}

type bidiError struct {
	Code    string
	Message string
}

func (e *bidiError) Error() string {
	if e.Message == "" {
		return e.Code
	}
	if e.Code == "" {
		return e.Message
	}
	return e.Code + ": " + e.Message
}

type bidiContext struct {
	Context string  `json:"context"`
	URL     string  `json:"url"`
	Parent  *string `json:"parent"`
}

func (c *bidiClient) Version() string { return c.version }

func (c *bidiClient) call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	c.nextID++
	id := c.nextID
	req := map[string]any{"id": id, "method": method}
	if params != nil {
		req["params"] = params
	}
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	if err := c.ws.WriteText(data); err != nil {
		return fmt.Errorf("firefox: write %s: %w", method, err)
	}
	for {
		raw, err := c.ws.ReadMessage(ctx, 0)
		if err != nil {
			return fmt.Errorf("firefox: read %s: %w", method, err)
		}
		var resp bidiResponse
		if err := json.Unmarshal(raw, &resp); err != nil {
			return fmt.Errorf("firefox: decode %s response: %w", method, err)
		}
		if len(resp.ID) == 0 || string(resp.ID) == "null" {
			continue
		}
		var got int64
		if err := json.Unmarshal(resp.ID, &got); err != nil || got != id {
			continue
		}
		if resp.Type == "error" || resp.Error != "" {
			return &bidiError{Code: resp.Error, Message: resp.Message}
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("firefox: decode %s result: %w", method, err)
			}
		}
		return nil
	}
}

func (c *bidiClient) getTree(ctx context.Context) ([]bidiContext, error) {
	var result struct {
		Contexts []bidiContext `json:"contexts"`
	}
	if err := c.call(ctx, "browsingContext.getTree", map[string]any{"maxDepth": 1}, &result); err != nil {
		return nil, err
	}
	out := make([]bidiContext, 0, len(result.Contexts))
	for _, item := range result.Contexts {
		if item.Parent != nil && *item.Parent != "" {
			continue
		}
		out = append(out, item)
	}
	return out, nil
}

func (c *bidiClient) evalJSON(ctx context.Context, contextID, expr string) (json.RawMessage, error) {
	var result struct {
		Result struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := c.call(ctx, "script.evaluate", map[string]any{
		"expression":      mcpbrowser.EvalScript(expr),
		"target":          map[string]any{"context": contextID},
		"awaitPromise":    true,
		"resultOwnership": "none",
	}, &result); err != nil {
		return nil, err
	}
	if result.Result.Type != "string" {
		return nil, fmt.Errorf("firefox: script result type %q (want string)", result.Result.Type)
	}
	return mcpbrowser.EvalEnvelope(result.Result.Value)
}

func (c *bidiClient) Tabs(ctx context.Context) ([]mcpbrowser.Tab, error) {
	tree, err := c.getTree(ctx)
	if err != nil {
		return nil, err
	}
	tabs := make([]mcpbrowser.Tab, 0, len(tree))
	for _, item := range tree {
		title := ""
		if raw, terr := c.evalJSON(ctx, item.Context, "document.title"); terr == nil {
			_ = json.Unmarshal(raw, &title)
		}
		tabs = append(tabs, mcpbrowser.Tab{Context: item.Context, URL: item.URL, Title: title})
	}
	return tabs, nil
}

func (c *bidiClient) NewTab(ctx context.Context) (string, error) {
	var result struct {
		Context string `json:"context"`
	}
	if err := c.call(ctx, "browsingContext.create", map[string]any{"type": "tab"}, &result); err != nil {
		return "", err
	}
	if strings.TrimSpace(result.Context) == "" {
		return "", errors.New("firefox: browsingContext.create returned an empty context")
	}
	return result.Context, nil
}

func (c *bidiClient) CloseTab(ctx context.Context, id string) error {
	return c.call(ctx, "browsingContext.close", map[string]any{"context": id, "promptUnload": false}, nil)
}

func (c *bidiClient) Navigate(ctx context.Context, id, rawURL string) error {
	return c.call(ctx, "browsingContext.navigate", map[string]any{
		"context": id,
		"url":     rawURL,
		"wait":    "complete",
	}, nil)
}

func (c *bidiClient) EvalJSON(ctx context.Context, id, expr string) (json.RawMessage, error) {
	return c.evalJSON(ctx, id, expr)
}

func (c *bidiClient) Screenshot(ctx context.Context, id string) (string, error) {
	var result struct {
		Data string `json:"data"`
	}
	if err := c.call(ctx, "browsingContext.captureScreenshot", map[string]any{"context": id}, &result); err != nil {
		return "", err
	}
	return result.Data, nil
}

func (c *bidiClient) Close(ctx context.Context) error {
	err := c.call(ctx, "session.end", map[string]any{}, nil)
	if cerr := c.ws.Close(); cerr != nil && err == nil && !errors.Is(cerr, mcpbrowser.ErrWSClosed) {
		err = cerr
	}
	if errors.Is(err, mcpbrowser.ErrWSClosed) {
		return nil
	}
	return err
}

// EOF: "bidi.go"
