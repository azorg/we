//go:build we_firefox_mcp

// File: "bidi.go"

package firefox

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

const (
	defaultBrowserTimeout = 30 * time.Second
	maxEvalOutputBytes    = 64 << 10
	maxScreenshotBytes    = 24 << 20
	maxURLBytes           = 2 << 20
)

// Config controls how the Firefox browser is located and launched.
type Config struct {
	// Port is the WebDriver BiDi port (0 picks a free local port and
	// launches Firefox there; a non-zero listening port is attached to).
	Port int

	// ProfileDir is the Firefox profile directory (created with 0700).
	ProfileDir string

	// Binary is an explicit Firefox executable path.
	Binary string

	// Headless launches Firefox without a window.
	Headless bool

	// Timeout bounds startup and each WebDriver BiDi command.
	Timeout time.Duration

	// ScreenshotDir is the default directory for browser_screenshot.
	ScreenshotDir string
}

// Tab describes one top-level Firefox tab.
type Tab struct {
	Context string `json:"context"`
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Active  bool   `json:"active"`
}

// Status describes the browser connection and current tabs.
type Status struct {
	Attached       bool   `json:"attached"`
	Headless       bool   `json:"headless"`
	Port           int    `json:"port"`
	ProfileDir     string `json:"profile-dir"`
	Binary         string `json:"binary,omitempty"`
	BrowserVersion string `json:"browser-version,omitempty"`
	ActiveContext  string `json:"active-context,omitempty"`
	Tabs           []Tab  `json:"tabs"`
}

// Page is the result of a navigation.
type Page struct {
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Context string `json:"context"`
}

// Element is one interactive element found by a snapshot.
type Element struct {
	Tag      string `json:"tag"`
	Role     string `json:"role,omitempty"`
	Name     string `json:"name,omitempty"`
	Selector string `json:"selector"`
	Type     string `json:"type,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}

// Snapshot is a compact view of the active tab for the agent.
type Snapshot struct {
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Elements  []Element `json:"elements"`
	Truncated bool      `json:"truncated,omitempty"`
}

type bidiClient struct {
	ws      *wsConn
	mu      sync.Mutex
	nextID  int64
	timeout time.Duration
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

type evalEnvelope struct {
	OK    bool            `json:"ok"`
	Value json.RawMessage `json:"value"`
	Error string          `json:"error"`
}

// Browser drives Firefox through WebDriver BiDi or launches it on demand.
type Browser struct {
	cfg Config

	// lifeCtx bounds a launched Firefox process and is canceled on Close.
	lifeCtx    context.Context
	lifeCancel context.CancelFunc

	mu       sync.Mutex
	closed   bool
	client   *bidiClient
	cmd      *exec.Cmd
	procDone chan error
	stderr   *tailBuffer
	owned    bool
	attached bool
	port     int
	binary   string
	version  string
	active   string
	refs     map[string]map[string]string
	nextRef  int

	screenshotMu sync.Mutex
}

// NewBrowser returns a lazy browser controller; no process is started or
// connection attempted until Ensure or the first browser action.
func NewBrowser(cfg Config) *Browser {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultBrowserTimeout
	}
	if strings.TrimSpace(cfg.ProfileDir) == "" {
		cfg.ProfileDir = filepath.Join(os.TempDir(), "we-firefox-profile")
	}
	if strings.TrimSpace(cfg.ScreenshotDir) == "" {
		cfg.ScreenshotDir = filepath.Join("build", "firefox")
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &Browser{cfg: cfg, refs: map[string]map[string]string{}, lifeCtx: lifeCtx, lifeCancel: lifeCancel}
}

// Ensure starts Firefox (or attaches to a listening BiDi endpoint) and
// establishes a WebDriver BiDi session.
func (b *Browser) Ensure(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ensureLocked(ctx)
}

func (b *Browser) ensureLocked(ctx context.Context) error {
	if b.closed {
		return errors.New("firefox: browser is closed")
	}
	if b.client != nil {
		return nil
	}
	timeout := b.cfg.Timeout
	if timeout <= 0 {
		timeout = defaultBrowserTimeout
	}
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	if b.cfg.Port > 0 {
		port := b.cfg.Port
		if portOpen(port) {
			c, err := b.connect(ctx, port)
			if err != nil {
				return fmt.Errorf("firefox: attach to 127.0.0.1:%d: %w", port, err)
			}
			b.installClientLocked(c, port, true)
			return nil
		}
		if err := b.launchLocked(ctx, port); err != nil {
			return err
		}
		return nil
	}
	port, err := freePort()
	if err != nil {
		return fmt.Errorf("firefox: pick local port: %w", err)
	}
	if err := b.launchLocked(ctx, port); err != nil {
		return err
	}
	return nil
}

func (b *Browser) installClientLocked(c *bidiClient, port int, attached bool) {
	b.client = c
	b.port = port
	b.attached = attached
	b.owned = !attached
	b.refs = map[string]map[string]string{}
	b.nextRef = 0
}

func (b *Browser) launchLocked(ctx context.Context, port int) error {
	binary, err := b.findBinary()
	if err != nil {
		return err
	}
	if err := os.MkdirAll(b.cfg.ProfileDir, 0o700); err != nil {
		return fmt.Errorf("firefox: create profile dir: %w", err)
	}
	args := []string{"--no-remote", "--profile", b.cfg.ProfileDir, "--remote-debugging-port", strconv.Itoa(port)}
	if b.cfg.Headless {
		args = append(args, "--headless")
	}
	args = append(args, "about:blank")
	cmd := exec.CommandContext(b.lifeCtx, binary, args...)
	cmd.Stdin = nil
	// Never let browser output leak into the MCP stdout protocol stream.
	cmd.Stdout = io.Discard
	b.stderr = newTailBuffer(8192)
	cmd.Stderr = b.stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("firefox: start %s: %w", binary, err)
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	b.cmd = cmd
	b.procDone = done
	b.binary = binary
	b.owned = true
	b.port = port

	deadline := time.Now().Add(b.cfg.Timeout)
	var lastErr error
	for {
		select {
		case werr := <-done:
			b.procDone = nil
			b.cmd = nil
			msg := strings.TrimSpace(b.stderr.String())
			if msg != "" {
				msg = "; stderr: " + truncateUTF8(msg, 600)
			}
			return fmt.Errorf("firefox: exited during startup (%v)%s", werr, msg)
		default:
		}
		if ctx.Err() != nil {
			b.killOwnedLocked()
			return ctx.Err()
		}
		if time.Now().After(deadline) {
			b.killOwnedLocked()
			if lastErr == nil {
				lastErr = errors.New("startup timed out")
			}
			return fmt.Errorf("firefox: WebDriver BiDi did not become ready on 127.0.0.1:%d: %w", port, lastErr)
		}
		c, cerr := b.connect(ctx, port)
		if cerr == nil {
			b.installClientLocked(c, port, false)
			return nil
		}
		lastErr = cerr
		if !sleepCtx(ctx, 100*time.Millisecond) {
			b.killOwnedLocked()
			return ctx.Err()
		}
	}
}

func (b *Browser) findBinary() (string, error) {
	if strings.TrimSpace(b.cfg.Binary) != "" {
		path := strings.TrimSpace(b.cfg.Binary)
		if info, err := os.Stat(path); err != nil || info.IsDir() {
			return "", fmt.Errorf("firefox: executable not found: %s", path)
		}
		return path, nil
	}
	if env := strings.TrimSpace(os.Getenv("WE_FIREFOX_BIN")); env != "" {
		if info, err := os.Stat(env); err != nil || info.IsDir() {
			return "", fmt.Errorf("firefox: WE_FIREFOX_BIN not found: %s", env)
		}
		return env, nil
	}
	for _, name := range []string{"firefox", "firefox-esr"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("firefox: executable not found (install Firefox or set WE_FIREFOX_BIN)")
}

func (b *Browser) killOwnedLocked() {
	if !b.owned || b.cmd == nil {
		return
	}
	cmd := b.cmd
	done := b.procDone
	_ = cmd.Process.Signal(os.Interrupt)
	if done != nil {
		select {
		case <-done:
		case <-time.After(2 * time.Second):
			_ = cmd.Process.Kill()
			select {
			case <-done:
			case <-time.After(time.Second):
			}
		}
	}
	b.cmd = nil
	b.procDone = nil
}

// Close ends the BiDi session, closes the socket and stops Firefox when it
// was launched by this browser controller.
func (b *Browser) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	client := b.client
	owned := b.owned
	b.client = nil
	b.refs = map[string]map[string]string{}
	cmd := b.cmd
	done := b.procDone
	b.cmd = nil
	b.procDone = nil
	b.mu.Unlock()

	var firstErr error
	if client != nil {
		ectx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = client.call(ectx, "session.end", map[string]any{}, nil)
		cancel()
		if err := client.ws.close(); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	if owned && cmd != nil {
		_ = cmd.Process.Signal(os.Interrupt)
		if done != nil {
			select {
			case <-done:
			case <-time.After(2 * time.Second):
				_ = cmd.Process.Kill()
				select {
				case <-done:
				case <-time.After(time.Second):
				}
			}
		}
	}
	if b.lifeCancel != nil {
		b.lifeCancel()
	}
	if firstErr == errWSClosed {
		return nil
	}
	return firstErr
}

func (b *Browser) connect(ctx context.Context, port int) (*bidiClient, error) {
	ws, err := dialWS(ctx, "ws://127.0.0.1:"+strconv.Itoa(port)+"/session", minDuration(b.cfg.Timeout, 2*time.Second))
	if err != nil {
		return nil, err
	}
	c := &bidiClient{ws: ws, timeout: b.cfg.Timeout}
	var result struct {
		Capabilities map[string]any `json:"capabilities"`
	}
	if err := c.call(ctx, "session.new", map[string]any{"capabilities": map[string]any{}}, &result); err != nil {
		_ = ws.close()
		if strings.Contains(strings.ToLower(err.Error()), "maximum number of active sessions") {
			return nil, fmt.Errorf("%w (another WebDriver BiDi session is active on this Firefox; close it or use a separate --port)", err)
		}
		return nil, err
	}
	if v, ok := result.Capabilities["browserVersion"].(string); ok {
		b.version = v
	}
	return c, nil
}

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
	if err := c.ws.writeText(data); err != nil {
		return fmt.Errorf("firefox: write %s: %w", method, err)
	}
	for {
		raw, err := c.ws.readMessage(ctx, c.timeout)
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

func (c *bidiClient) createTab(ctx context.Context) (string, error) {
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

func (c *bidiClient) navigate(ctx context.Context, contextID, rawURL string) error {
	return c.call(ctx, "browsingContext.navigate", map[string]any{
		"context": contextID,
		"url":     rawURL,
		"wait":    "complete",
	}, nil)
}

func (c *bidiClient) evalJSON(ctx context.Context, contextID, expr string) (json.RawMessage, error) {
	// The IIFE shape keeps expression semantics and converts exceptions
	// into a structured result without crashing the MCP server.
	script := "(async () => { try { const __v = await (" + expr + "); " +
		"return JSON.stringify({ok:true, value: __v === undefined ? null : __v}); " +
		"} catch (e) { return JSON.stringify({ok:false, error: String((e && e.stack) || e)}); } })()"
	var result struct {
		Result struct {
			Type  string `json:"type"`
			Value string `json:"value"`
		} `json:"result"`
	}
	if err := c.call(ctx, "script.evaluate", map[string]any{
		"expression":      script,
		"target":          map[string]any{"context": contextID},
		"awaitPromise":    true,
		"resultOwnership": "none",
	}, &result); err != nil {
		return nil, err
	}
	if result.Result.Type != "string" {
		return nil, fmt.Errorf("firefox: script result type %q (want string)", result.Result.Type)
	}
	var env evalEnvelope
	if err := json.Unmarshal([]byte(result.Result.Value), &env); err != nil {
		return nil, fmt.Errorf("firefox: decode script envelope: %w", err)
	}
	if !env.OK {
		return nil, errors.New(env.Error)
	}
	return env.Value, nil
}

// Status ensures the browser is connected and returns connection and tab data.
func (b *Browser) Status(ctx context.Context) (Status, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return Status{}, err
	}
	tabs, err := b.tabsLocked(ctx)
	if err != nil {
		return Status{}, err
	}
	return Status{
		Attached:       b.attached,
		Headless:       b.cfg.Headless,
		Port:           b.port,
		ProfileDir:     b.cfg.ProfileDir,
		Binary:         b.binary,
		BrowserVersion: b.version,
		ActiveContext:  b.active,
		Tabs:           tabs,
	}, nil
}

// Tabs returns the current top-level tabs.
func (b *Browser) Tabs(ctx context.Context) ([]Tab, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return nil, err
	}
	return b.tabsLocked(ctx)
}

func (b *Browser) tabsLocked(ctx context.Context) ([]Tab, error) {
	c := b.client
	tree, err := c.getTree(ctx)
	if err != nil {
		return nil, err
	}
	if b.active == "" && len(tree) > 0 {
		b.active = tree[0].Context
	}
	tabs := make([]Tab, 0, len(tree))
	for _, item := range tree {
		title := ""
		if raw, terr := c.evalJSON(ctx, item.Context, "document.title"); terr == nil {
			var s string
			if json.Unmarshal(raw, &s) == nil {
				title = s
			}
		}
		tabs = append(tabs, Tab{Context: item.Context, URL: item.URL, Title: title, Active: item.Context == b.active})
	}
	if b.active != "" && !containsContext(tabs, b.active) {
		b.active = ""
		if len(tabs) > 0 {
			b.active = tabs[0].Context
			tabs[0].Active = true
		}
	}
	return tabs, nil
}

// NewTab opens a new tab, optionally navigates to rawURL and makes it active.
func (b *Browser) NewTab(ctx context.Context, rawURL string) (Tab, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return Tab{}, err
	}
	target := ""
	if strings.TrimSpace(rawURL) != "" {
		u, err := normalizeURL(rawURL)
		if err != nil {
			return Tab{}, err
		}
		target = u
	}
	cid, err := b.client.createTab(ctx)
	if err != nil {
		return Tab{}, err
	}
	b.active = cid
	delete(b.refs, cid)
	tab := Tab{Context: cid, URL: "about:blank", Active: true}
	if target != "" {
		if err := b.client.navigate(ctx, cid, target); err != nil {
			return Tab{}, err
		}
		tab.URL = target
	}
	if raw, err := b.client.evalJSON(ctx, cid, "document.title"); err == nil {
		_ = json.Unmarshal(raw, &tab.Title)
	}
	return tab, nil
}

// SwitchTab makes the tab matching target (context id, unique prefix or
// 1-based index) active.
func (b *Browser) SwitchTab(ctx context.Context, target string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return err
	}
	tabs, err := b.tabsLocked(ctx)
	if err != nil {
		return err
	}
	tab, err := resolveTab(tabs, target)
	if err != nil {
		return err
	}
	b.active = tab.Context
	return nil
}

// CloseTab closes the tab matching target and activates another tab.
func (b *Browser) CloseTab(ctx context.Context, target string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return err
	}
	tabs, err := b.tabsLocked(ctx)
	if err != nil {
		return err
	}
	tab, err := resolveTab(tabs, target)
	if err != nil {
		return err
	}
	if len(tabs) <= 1 {
		return errors.New("firefox: cannot close the last tab")
	}
	if err := b.client.call(ctx, "browsingContext.close", map[string]any{"context": tab.Context, "promptUnload": false}, nil); err != nil {
		return err
	}
	delete(b.refs, tab.Context)
	if b.active == tab.Context {
		b.active = ""
		for _, t := range tabs {
			if t.Context != tab.Context {
				b.active = t.Context
				break
			}
		}
	}
	return nil
}

// Navigate loads rawURL in the active tab and waits for the load event.
func (b *Browser) Navigate(ctx context.Context, rawURL string) (Page, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return Page{}, err
	}
	u, err := normalizeURL(rawURL)
	if err != nil {
		return Page{}, err
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return Page{}, err
	}
	delete(b.refs, cid)
	if err := b.client.navigate(ctx, cid, u); err != nil {
		return Page{}, err
	}
	page := Page{URL: u, Context: cid}
	if raw, err := b.client.evalJSON(ctx, cid, "document.title"); err == nil {
		_ = json.Unmarshal(raw, &page.Title)
	}
	return page, nil
}

const snapshotJS = `(() => {
  const maxElements = 150;
  const maxText = 12000;
  const cssPath = (el) => {
    if (el.id) {
      try {
        const idSel = '#' + CSS.escape(el.id);
        if (document.querySelectorAll(idSel).length === 1) return idSel;
      } catch (e) {}
    }
    const parts = [];
    let node = el;
    while (node && node.nodeType === 1 && node !== document.documentElement) {
      let index = 1;
      let sib = node;
      while ((sib = sib.previousElementSibling)) {
        if (sib.tagName === node.tagName) index++;
      }
      parts.unshift(node.tagName.toLowerCase() + ':nth-of-type(' + index + ')');
      node = node.parentElement;
    }
    return parts.join(' > ');
  };
  const visible = (el) => {
    const r = el.getBoundingClientRect();
    if (r.width <= 0 || r.height <= 0) return false;
    const s = getComputedStyle(el);
    return s.visibility !== 'hidden' && s.display !== 'none';
  };
  const nameOf = (el) => {
    const v = el.getAttribute('aria-label') || el.getAttribute('placeholder') || el.getAttribute('alt') || el.getAttribute('title') || el.innerText || el.value || '';
    return String(v).replace(/\s+/g, ' ').trim().slice(0, 120);
  };
  const roleOf = (el) => {
    const r = el.getAttribute('role');
    if (r) return r;
    const t = el.tagName.toLowerCase();
    if (t === 'a') return 'link';
    if (t === 'button' || t === 'summary') return 'button';
    if (t === 'textarea') return 'textbox';
    if (t === 'select') return 'combobox';
    if (t === 'input') {
      const ty = (el.getAttribute('type') || 'text').toLowerCase();
      if (ty === 'submit' || ty === 'button' || ty === 'reset') return 'button';
      if (ty === 'checkbox') return 'checkbox';
      if (ty === 'radio') return 'radio';
      return 'textbox';
    }
    return t;
  };
  const sel = 'a[href],button,input,textarea,select,summary,[role="button"],[role="link"],[role="textbox"],[role="checkbox"],[role="radio"],[role="menuitem"],[role="tab"],[contenteditable="true"],[onclick]';
  const seen = new Set();
  const elements = [];
  for (const el of document.querySelectorAll(sel)) {
    if (seen.has(el)) continue;
    seen.add(el);
    if (!visible(el)) continue;
    const item = {tag: el.tagName.toLowerCase(), role: roleOf(el), name: nameOf(el), selector: cssPath(el), disabled: !!el.disabled};
    const ty = el.getAttribute('type');
    if (ty) item.type = ty;
    elements.push(item);
    if (elements.length >= maxElements) break;
  }
  let text = '';
  try { text = (document.body && document.body.innerText) ? document.body.innerText : ''; } catch (e) {}
  text = String(text).replace(/\n{3,}/g, '\n\n').trim();
  const truncated = text.length > maxText;
  if (truncated) text = text.slice(0, maxText) + '\n...[truncated]';
  return {title: document.title || '', url: location.href, text: text, elements: elements, truncated: truncated};
})()`

// Snapshot returns title, URL, visible text and interactive elements with
// short refs usable by Click and Type.
func (b *Browser) Snapshot(ctx context.Context) (Snapshot, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return Snapshot{}, err
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return Snapshot{}, err
	}
	raw, err := b.client.evalJSON(ctx, cid, snapshotJS)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("firefox: decode snapshot: %w", err)
	}
	refs := map[string]string{}
	b.nextRef = 0
	for i := range snap.Elements {
		b.nextRef++
		ref := "e" + strconv.Itoa(b.nextRef)
		refs[ref] = snap.Elements[i].Selector
		snap.Elements[i].Selector = ref
	}
	b.refs[cid] = refs
	return snap, nil
}

// Click selects and clicks an element by snapshot ref or CSS selector.
func (b *Browser) Click(ctx context.Context, ref, selector string, waitMS int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return err
	}
	if err := validateWaitMS(waitMS, 10000); err != nil {
		return err
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return err
	}
	sel, err := b.resolveSelectorLocked(cid, ref, selector)
	if err != nil {
		return err
	}
	literal, _ := json.Marshal(sel)
	expr := "(() => { const el = document.querySelector(" + string(literal) + "); " +
		"if (!el) throw new Error('element not found: ' + " + string(literal) + "); " +
		"if (el.disabled) throw new Error('element is disabled: ' + " + string(literal) + "); " +
		"try { el.scrollIntoView({block:'center', inline:'center'}); } catch (e) {} " +
		"if (el.focus) el.focus(); el.click(); return true; })()"
	if _, err := b.client.evalJSON(ctx, cid, expr); err != nil {
		return err
	}
	// The click may re-render or navigate; old refs are no longer trusted.
	delete(b.refs, cid)
	if waitMS > 0 {
		_ = sleepCtx(ctx, time.Duration(waitMS)*time.Millisecond)
	}
	return nil
}

// Type focuses an element and enters text. clear replaces the current value;
// submit requests form submission or presses Enter on the focused element.
func (b *Browser) Type(ctx context.Context, ref, selector, text string, clear, submit bool, waitMS int) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return err
	}
	if err := validateWaitMS(waitMS, 10000); err != nil {
		return err
	}
	if len(text) > 1<<20 {
		return errors.New("firefox: text is too large (limit 1 MiB)")
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return err
	}
	sel, err := b.resolveSelectorLocked(cid, ref, selector)
	if err != nil {
		return err
	}
	selLit, _ := json.Marshal(sel)
	textLit, _ := json.Marshal(text)
	expr := `(() => {
  const el = document.querySelector(` + string(selLit) + `);
  if (!el) throw new Error('element not found: ' + ` + string(selLit) + `);
  if (el.disabled) throw new Error('element is disabled: ' + ` + string(selLit) + `);
  const clear = ` + strconv.FormatBool(clear) + `;
  const text = ` + string(textLit) + `;
  if (el.focus) el.focus();
  if (el instanceof HTMLSelectElement) {
    el.value = text;
    el.dispatchEvent(new Event('input', {bubbles:true}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else if (el instanceof HTMLInputElement || el instanceof HTMLTextAreaElement) {
    const proto = el instanceof HTMLTextAreaElement ? HTMLTextAreaElement.prototype : HTMLInputElement.prototype;
    const desc = Object.getOwnPropertyDescriptor(proto, 'value');
    const next = (clear ? '' : String(el.value || '')) + text;
    if (desc && desc.set) desc.set.call(el, next); else el.value = next;
    el.dispatchEvent(new Event('input', {bubbles:true}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else if (el.isContentEditable) {
    el.textContent = (clear ? '' : (el.textContent || '')) + text;
    el.dispatchEvent(new InputEvent('input', {bubbles:true, inputType:'insertText', data:text}));
    el.dispatchEvent(new Event('change', {bubbles:true}));
  } else {
    el.textContent = (clear ? '' : (el.textContent || '')) + text;
    el.dispatchEvent(new Event('input', {bubbles:true}));
  }
  if (` + strconv.FormatBool(submit) + `) {
    const form = (el.form || (el.closest && el.closest('form')));
    if (form && typeof form.requestSubmit === 'function') {
      form.requestSubmit();
    } else {
      const opts = {key:'Enter', code:'Enter', keyCode:13, which:13, bubbles:true, cancelable:true};
      el.dispatchEvent(new KeyboardEvent('keydown', opts));
      el.dispatchEvent(new KeyboardEvent('keyup', opts));
    }
  }
  return true;
})()`
	if _, err := b.client.evalJSON(ctx, cid, expr); err != nil {
		return err
	}
	if submit {
		delete(b.refs, cid)
	}
	if waitMS > 0 {
		_ = sleepCtx(ctx, time.Duration(waitMS)*time.Millisecond)
	}
	return nil
}

// Evaluate executes a JavaScript expression in the active tab and returns its
// string value or compact JSON encoding.
func (b *Browser) Evaluate(ctx context.Context, expr string) (string, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if err := b.ensureLocked(ctx); err != nil {
		return "", err
	}
	if strings.TrimSpace(expr) == "" {
		return "", errors.New("firefox: expression is required")
	}
	if len(expr) > 1<<20 {
		return "", errors.New("firefox: expression is too large (limit 1 MiB)")
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return "", err
	}
	raw, err := b.client.evalJSON(ctx, cid, expr)
	if err != nil {
		return "", err
	}
	return formatEvalValue(raw), nil
}

// Screenshot captures the active tab as PNG and returns the saved path. An
// empty path writes into ScreenshotDir.
func (b *Browser) Screenshot(ctx context.Context, path string) (string, int, error) {
	b.mu.Lock()
	if err := b.ensureLocked(ctx); err != nil {
		b.mu.Unlock()
		return "", 0, err
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		b.mu.Unlock()
		return "", 0, err
	}
	c := b.client
	dir := b.cfg.ScreenshotDir
	b.mu.Unlock()

	var result struct {
		Data string `json:"data"`
	}
	if err := c.call(ctx, "browsingContext.captureScreenshot", map[string]any{"context": cid}, &result); err != nil {
		return "", 0, err
	}
	if result.Data == "" {
		return "", 0, errors.New("firefox: screenshot returned no data")
	}
	data, err := base64.StdEncoding.DecodeString(result.Data)
	if err != nil {
		return "", 0, fmt.Errorf("firefox: decode screenshot: %w", err)
	}
	if len(data) > maxScreenshotBytes {
		return "", 0, fmt.Errorf("firefox: screenshot too large (%d bytes)", len(data))
	}
	target := strings.TrimSpace(path)
	if target == "" {
		target = filepath.Join(dir, "screenshot-"+time.Now().UTC().Format("20060102-150405.000")+".png")
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(filepath.Dir(abs), 0o700); err != nil {
		return "", 0, err
	}
	if err := os.WriteFile(abs, data, 0o600); err != nil {
		return "", 0, err
	}
	return abs, len(data), nil
}

// Wait pauses for ms milliseconds or waits until selector matches.
func (b *Browser) Wait(ctx context.Context, ms int, selector string, timeoutMS int) error {
	selector = strings.TrimSpace(selector)
	if ms > 0 && selector != "" {
		return errors.New("firefox: specify either ms or selector, not both")
	}
	if ms <= 0 && selector == "" {
		return errors.New("firefox: ms or selector is required")
	}
	if ms > 0 {
		if ms > 60000 {
			return errors.New("firefox: ms must be between 1 and 60000")
		}
		if !sleepCtx(ctx, time.Duration(ms)*time.Millisecond) {
			return ctx.Err()
		}
		return nil
	}
	if timeoutMS <= 0 {
		timeoutMS = 10000
	}
	if timeoutMS < 100 || timeoutMS > 60000 {
		return errors.New("firefox: timeout_ms must be between 100 and 60000")
	}
	b.mu.Lock()
	if err := b.ensureLocked(ctx); err != nil {
		b.mu.Unlock()
		return err
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		b.mu.Unlock()
		return err
	}
	c := b.client
	b.mu.Unlock()

	literal, _ := json.Marshal(selector)
	expr := "!!document.querySelector(" + string(literal) + ")"
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		raw, err := c.evalJSON(ctx, cid, expr)
		if err != nil {
			return err
		}
		var ok bool
		if json.Unmarshal(raw, &ok) == nil && ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("firefox: timeout waiting for selector %q", selector)
		}
		if !sleepCtx(ctx, 100*time.Millisecond) {
			return ctx.Err()
		}
	}
}

func (b *Browser) ensureActiveLocked(ctx context.Context) (string, error) {
	if b.active != "" {
		return b.active, nil
	}
	tree, err := b.client.getTree(ctx)
	if err != nil {
		return "", err
	}
	if len(tree) == 0 {
		cid, err := b.client.createTab(ctx)
		if err != nil {
			return "", err
		}
		b.active = cid
		return cid, nil
	}
	b.active = tree[0].Context
	return b.active, nil
}

func (b *Browser) resolveSelectorLocked(contextID, ref, selector string) (string, error) {
	ref = strings.TrimSpace(ref)
	selector = strings.TrimSpace(selector)
	if ref != "" && selector != "" {
		return "", errors.New("firefox: specify either ref or selector, not both")
	}
	if ref == "" && selector == "" {
		return "", errors.New("firefox: ref or selector is required")
	}
	if selector != "" {
		return selector, nil
	}
	if sel, ok := b.refs[contextID][ref]; ok {
		return sel, nil
	}
	return "", fmt.Errorf("firefox: unknown ref %q; take a new browser_snapshot", ref)
}

func resolveTab(tabs []Tab, target string) (Tab, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Tab{}, errors.New("firefox: tab is required")
	}
	var matches []Tab
	for _, t := range tabs {
		if t.Context == target {
			return t, nil
		}
		if strings.HasPrefix(t.Context, target) {
			matches = append(matches, t)
		}
	}
	if len(matches) == 1 {
		return matches[0], nil
	}
	if len(matches) > 1 {
		return Tab{}, fmt.Errorf("firefox: tab prefix %q is ambiguous", target)
	}
	if idx, err := strconv.Atoi(target); err == nil && idx >= 1 && idx <= len(tabs) {
		return tabs[idx-1], nil
	}
	return Tab{}, fmt.Errorf("firefox: unknown tab %q (use browser_tabs to list tabs)", target)
}

func containsContext(tabs []Tab, contextID string) bool {
	for _, t := range tabs {
		if t.Context == contextID {
			return true
		}
	}
	return false
}

func normalizeURL(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", errors.New("firefox: url is required")
	}
	if len(raw) > maxURLBytes {
		return "", errors.New("firefox: url is too long")
	}
	for _, r := range raw {
		if r < 0x20 || r == 0x7f {
			return "", errors.New("firefox: url contains control characters")
		}
	}
	u, err := url.Parse(raw)
	if err != nil {
		return "", fmt.Errorf("firefox: invalid url: %w", err)
	}
	scheme := strings.ToLower(u.Scheme)
	switch scheme {
	case "http", "https":
		if strings.TrimSpace(u.Host) == "" {
			return "", fmt.Errorf("firefox: %s url requires a host", scheme)
		}
	case "file":
		if u.Path == "" {
			return "", errors.New("firefox: file url requires a path")
		}
	case "data", "about":
	default:
		return "", fmt.Errorf("firefox: unsupported url scheme %q (use http, https, file, data or about)", u.Scheme)
	}
	return raw, nil
}

func formatEvalValue(raw json.RawMessage) string {
	if len(raw) == 0 || string(raw) == "null" {
		return "null"
	}
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return truncateUTF8(s, maxEvalOutputBytes)
	}
	return truncateUTF8(string(raw), maxEvalOutputBytes)
}

func truncateUTF8(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8.RuneStart(s[cut]) {
		cut--
	}
	return s[:cut] + "...[truncated]"
}

func validateWaitMS(ms, max int) error {
	if ms < 0 || ms > max {
		return fmt.Errorf("firefox: wait_ms must be between 0 and %d", max)
	}
	return nil
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("firefox: unexpected listener address")
	}
	return addr.Port, nil
}

func portOpen(port int) bool {
	conn, err := net.DialTimeout("tcp", "127.0.0.1:"+strconv.Itoa(port), 250*time.Millisecond)
	if err != nil {
		return false
	}
	_ = conn.Close()
	return true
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

func minDuration(a, b time.Duration) time.Duration {
	if a <= 0 || a > b {
		return b
	}
	return a
}

type tailBuffer struct {
	mu  sync.Mutex
	max int
	buf []byte
}

func newTailBuffer(max int) *tailBuffer {
	if max <= 0 {
		max = 4096
	}
	return &tailBuffer{max: max}
}

func (t *tailBuffer) Write(p []byte) (int, error) {
	t.mu.Lock()
	defer t.mu.Unlock()
	t.buf = append(t.buf, p...)
	if len(t.buf) > t.max {
		t.buf = append([]byte(nil), t.buf[len(t.buf)-t.max:]...)
	}
	return len(p), nil
}

func (t *tailBuffer) String() string {
	t.mu.Lock()
	defer t.mu.Unlock()
	return string(t.buf)
}

// EOF: "bidi.go"
