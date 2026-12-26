// File: "browser.go"

package mcpbrowser

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	defaultBrowserTimeout = 30 * time.Second
	maxEvalOutputBytes    = 64 << 10
	maxScreenshotBytes    = 24 << 20
	maxURLBytes           = 2 << 20
)

// Browser drives one browser engine through a Driver: it launches or attaches
// to the browser, tracks tabs and snapshot refs, and implements the shared
// browser_* tool behaviour.
type Browser struct {
	cfg    Config
	driver Driver

	// lifeCtx bounds a launched browser process and is canceled on Close.
	lifeCtx    context.Context
	lifeCancel context.CancelFunc

	mu       sync.Mutex
	closed   bool
	sess     Session
	cmd      *exec.Cmd
	procDone chan struct{}
	stderr   *tailBuffer
	owned    bool
	attached bool
	port     int
	binary   string
	active   string
	refs     map[string]map[string]string
	nextRef  int
}

// NewBrowser returns a lazy browser controller for the given driver; no
// process is started or connection attempted until Ensure or the first
// browser action.
func NewBrowser(cfg Config, driver Driver) *Browser {
	if cfg.Timeout <= 0 {
		cfg.Timeout = defaultBrowserTimeout
	}
	if strings.TrimSpace(cfg.ProfileDir) == "" {
		cfg.ProfileDir = filepath.Join(os.TempDir(), "we-"+driver.Name()+"-profile")
	}
	if strings.TrimSpace(cfg.ScreenshotDir) == "" {
		cfg.ScreenshotDir = driver.DefaultScreenshotDir()
	}
	lifeCtx, lifeCancel := context.WithCancel(context.Background())
	return &Browser{cfg: cfg, driver: driver, refs: map[string]map[string]string{}, lifeCtx: lifeCtx, lifeCancel: lifeCancel}
}

func (b *Browser) engine() string { return b.driver.Name() }

// Ensure starts the browser (or attaches to a listening endpoint) and
// establishes a session.
func (b *Browser) Ensure(ctx context.Context) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.ensureLocked(ctx)
}

func (b *Browser) ensureLocked(ctx context.Context) error {
	if b.closed {
		return fmt.Errorf("%s: browser is closed", b.engine())
	}
	if b.sess != nil {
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
			s, err := b.driver.Connect(ctx, port)
			if err != nil {
				return fmt.Errorf("%s: attach to 127.0.0.1:%d: %w", b.engine(), port, err)
			}
			b.installSessionLocked(s, port, true)
			return nil
		}
		if err := b.launchLocked(ctx, port); err != nil {
			return err
		}
		return nil
	}
	port, err := freePort()
	if err != nil {
		return fmt.Errorf("%s: pick local port: %w", b.engine(), err)
	}
	if err := b.launchLocked(ctx, port); err != nil {
		return err
	}
	return nil
}

func (b *Browser) installSessionLocked(s Session, port int, attached bool) {
	b.sess = s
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
		return fmt.Errorf("%s: create profile dir: %w", b.engine(), err)
	}
	args := b.driver.LaunchArgs(b.cfg.ProfileDir, port, b.cfg.Headless)
	// #nosec G204 -- browser binary resolved from config/PATH and launched with fixed args
	cmd := exec.CommandContext(b.lifeCtx, binary, args...)
	cmd.Stdin = nil
	// Never let browser output leak into the MCP stdout protocol stream.
	cmd.Stdout = io.Discard
	b.stderr = newTailBuffer(8192)
	cmd.Stderr = b.stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%s: start %s: %w", b.engine(), binary, err)
	}
	done := make(chan struct{}, 1)
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		done <- struct{}{}
	}()
	b.cmd = cmd
	b.procDone = done
	b.binary = binary
	b.owned = true
	b.port = port

	deadline := time.Now().Add(b.cfg.Timeout)
	var lastErr error
	for {
		select {
		case <-done:
			b.procDone = nil
			b.cmd = nil
			msg := strings.TrimSpace(b.stderr.String())
			if msg != "" {
				msg = "; stderr: " + truncateUTF8(msg, 600)
			}
			return fmt.Errorf("%s: exited during startup (%v)%s", b.engine(), waitErr, msg)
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
			return fmt.Errorf("%s: remote debugging did not become ready on 127.0.0.1:%d: %w", b.engine(), port, lastErr)
		}
		s, cerr := b.driver.Connect(ctx, port)
		if cerr == nil {
			b.installSessionLocked(s, port, false)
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
			return "", fmt.Errorf("%s: executable not found: %s", b.engine(), path)
		}
		return path, nil
	}
	if env := strings.TrimSpace(os.Getenv(b.driver.BinaryEnv())); env != "" {
		// #nosec G703 -- browser binary environment path is explicit user configuration
		if info, err := os.Stat(env); err != nil || info.IsDir() {
			return "", fmt.Errorf("%s: %s not found: %s", b.engine(), b.driver.BinaryEnv(), env)
		}
		return env, nil
	}
	for _, name := range b.driver.BinaryNames() {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", fmt.Errorf("%s: executable not found (install the browser or set %s)", b.engine(), b.driver.BinaryEnv())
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

// Close ends the browser session, closes the transport and stops the browser
// process when it was launched by this controller.
func (b *Browser) Close() error {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return nil
	}
	b.closed = true
	sess := b.sess
	owned := b.owned
	b.sess = nil
	b.refs = map[string]map[string]string{}
	cmd := b.cmd
	done := b.procDone
	b.cmd = nil
	b.procDone = nil
	b.mu.Unlock()

	var firstErr error
	if sess != nil {
		ectx, cancel := context.WithTimeout(context.Background(), time.Second)
		_ = sess.Close(ectx)
		cancel()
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
	return firstErr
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
		BrowserVersion: b.sess.Version(),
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
	tabs, err := b.sess.Tabs(ctx)
	if err != nil {
		return nil, err
	}
	if b.active == "" && len(tabs) > 0 {
		b.active = tabs[0].Context
	}
	for i := range tabs {
		tabs[i].Active = tabs[i].Context == b.active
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
			return Tab{}, fmt.Errorf("%s: %w", b.engine(), err)
		}
		target = u
	}
	cid, err := b.sess.NewTab(ctx)
	if err != nil {
		return Tab{}, err
	}
	b.active = cid
	delete(b.refs, cid)
	tab := Tab{Context: cid, URL: "about:blank", Active: true}
	if target != "" {
		if err := b.sess.Navigate(ctx, cid, target); err != nil {
			return Tab{}, err
		}
		tab.URL = target
	}
	if raw, err := b.sess.EvalJSON(ctx, cid, "document.title"); err == nil {
		_ = json.Unmarshal(raw, &tab.Title)
	}
	return tab, nil
}

// SwitchTab makes the tab matching target (id, unique prefix or 1-based
// index) active.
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
	tab, err := resolveTab(tabs, target, b.engine())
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
	tab, err := resolveTab(tabs, target, b.engine())
	if err != nil {
		return err
	}
	if len(tabs) <= 1 {
		return fmt.Errorf("%s: cannot close the last tab", b.engine())
	}
	if err := b.sess.CloseTab(ctx, tab.Context); err != nil {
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
		return Page{}, fmt.Errorf("%s: %w", b.engine(), err)
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return Page{}, err
	}
	delete(b.refs, cid)
	if err := b.sess.Navigate(ctx, cid, u); err != nil {
		return Page{}, err
	}
	page := Page{URL: u, Context: cid}
	if raw, err := b.sess.EvalJSON(ctx, cid, "document.title"); err == nil {
		_ = json.Unmarshal(raw, &page.Title)
	}
	return page, nil
}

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
	raw, err := b.sess.EvalJSON(ctx, cid, snapshotJS)
	if err != nil {
		return Snapshot{}, err
	}
	var snap Snapshot
	if err := json.Unmarshal(raw, &snap); err != nil {
		return Snapshot{}, fmt.Errorf("%s: decode snapshot: %w", b.engine(), err)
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
		return fmt.Errorf("%s: %w", b.engine(), err)
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return err
	}
	sel, err := b.resolveSelectorLocked(cid, ref, selector)
	if err != nil {
		return err
	}
	if _, err := b.sess.EvalJSON(ctx, cid, clickExpr(sel)); err != nil {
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
		return fmt.Errorf("%s: %w", b.engine(), err)
	}
	if len(text) > 1<<20 {
		return fmt.Errorf("%s: text is too large (limit 1 MiB)", b.engine())
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return err
	}
	sel, err := b.resolveSelectorLocked(cid, ref, selector)
	if err != nil {
		return err
	}
	if _, err := b.sess.EvalJSON(ctx, cid, typeExpr(sel, text, clear, submit)); err != nil {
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
		return "", fmt.Errorf("%s: expression is required", b.engine())
	}
	if len(expr) > 1<<20 {
		return "", fmt.Errorf("%s: expression is too large (limit 1 MiB)", b.engine())
	}
	cid, err := b.ensureActiveLocked(ctx)
	if err != nil {
		return "", err
	}
	raw, err := b.sess.EvalJSON(ctx, cid, expr)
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
	sess := b.sess
	dir := b.cfg.ScreenshotDir
	b.mu.Unlock()

	data64, err := sess.Screenshot(ctx, cid)
	if err != nil {
		return "", 0, err
	}
	if data64 == "" {
		return "", 0, fmt.Errorf("%s: screenshot returned no data", b.engine())
	}
	data, err := base64.StdEncoding.DecodeString(data64)
	if err != nil {
		return "", 0, fmt.Errorf("%s: decode screenshot: %w", b.engine(), err)
	}
	if len(data) > maxScreenshotBytes {
		return "", 0, fmt.Errorf("%s: screenshot too large (%d bytes)", b.engine(), len(data))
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
		return fmt.Errorf("%s: specify either ms or selector, not both", b.engine())
	}
	if ms <= 0 && selector == "" {
		return fmt.Errorf("%s: ms or selector is required", b.engine())
	}
	if ms > 0 {
		if ms > 60000 {
			return fmt.Errorf("%s: ms must be between 1 and 60000", b.engine())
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
		return fmt.Errorf("%s: timeout_ms must be between 100 and 60000", b.engine())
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
	sess := b.sess
	b.mu.Unlock()

	expr := waitSelectorExpr(selector)
	deadline := time.Now().Add(time.Duration(timeoutMS) * time.Millisecond)
	for {
		raw, err := sess.EvalJSON(ctx, cid, expr)
		if err != nil {
			return err
		}
		var ok bool
		if json.Unmarshal(raw, &ok) == nil && ok {
			return nil
		}
		if time.Now().After(deadline) {
			return fmt.Errorf("%s: timeout waiting for selector %q", b.engine(), selector)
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
	tabs, err := b.sess.Tabs(ctx)
	if err != nil {
		return "", err
	}
	if len(tabs) == 0 {
		cid, err := b.sess.NewTab(ctx)
		if err != nil {
			return "", err
		}
		b.active = cid
		return cid, nil
	}
	b.active = tabs[0].Context
	return b.active, nil
}

func (b *Browser) resolveSelectorLocked(contextID, ref, selector string) (string, error) {
	ref = strings.TrimSpace(ref)
	selector = strings.TrimSpace(selector)
	if ref != "" && selector != "" {
		return "", fmt.Errorf("%s: specify either ref or selector, not both", b.engine())
	}
	if ref == "" && selector == "" {
		return "", fmt.Errorf("%s: ref or selector is required", b.engine())
	}
	if selector != "" {
		return selector, nil
	}
	if sel, ok := b.refs[contextID][ref]; ok {
		return sel, nil
	}
	return "", fmt.Errorf("%s: unknown ref %q; take a new browser_snapshot", b.engine(), ref)
}

func resolveTab(tabs []Tab, target, engine string) (Tab, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return Tab{}, fmt.Errorf("%s: tab is required", engine)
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
		return Tab{}, fmt.Errorf("%s: tab prefix %q is ambiguous", engine, target)
	}
	if idx, err := strconv.Atoi(target); err == nil && idx >= 1 && idx <= len(tabs) {
		return tabs[idx-1], nil
	}
	return Tab{}, fmt.Errorf("%s: unknown tab %q (use browser_tabs to list tabs)", engine, target)
}

func containsContext(tabs []Tab, contextID string) bool {
	for _, t := range tabs {
		if t.Context == contextID {
			return true
		}
	}
	return false
}

func freePort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer func() { _ = ln.Close() }()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, errors.New("mcpbrowser: unexpected listener address")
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

// EOF: "browser.go"
