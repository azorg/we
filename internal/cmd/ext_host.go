// File: "ext_host.go"

package cmd

import (
	"bytes"
	"context"
	"crypto/tls"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"net"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/coder/websocket"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/proxy"
	"github.com/azorg/we/pkg/redact"
)

// extHost bridges extension runtimes to host capabilities. Callbacks are
// checked per extension by the runtime (manifest permissions), validated by
// the host (config schema, provider resolution, roles), and isolated so an
// extension error cannot crash the core.
type extHost struct {
	workspace    string
	trusted      bool
	timeout      time.Duration
	ui           ext.UI
	redaction    *redact.Engine
	modelRef     string
	modelState   func() extensionModelState
	session      func() *session.Session
	sessionState func() extensionSessionState
	subagents    core.SubagentRunner
	roles        []agent.Role
	mode         core.PermissionMode
	perms        *perm.Service
	logger       extLogger
	audit        *audit.Recorder
	timers       *ext.LuaTimerHost
	recovery     *ext.LuaRecoveryHost

	mu       sync.Mutex
	dispatch func(context.Context, string, any)
	pending  []pendingExtEvent
	flushing bool
	warnings []string

	storageMu sync.Mutex
	storage   map[string]map[string]any

	netMu      sync.Mutex
	netAllowed map[string]map[string]bool
	openURL    func(string) error
	oauthMu    sync.Mutex
	oauthFlows map[string]*oauthAuthFlow

	providersMu    sync.Mutex
	providers      map[string]config.Provider
	providerOwners map[string]string

	renderersMu sync.Mutex
	renderers   []extRendererSpec

	dbMu       sync.Mutex
	dbManagers map[string]*extDBManager
}

type extLogger interface {
	Debug(msg string, args ...any)
	Info(msg string, args ...any)
	Warn(msg string, args ...any)
	Error(msg string, args ...any)
}

type pendingExtEvent struct {
	name    string
	payload any
}

type extRendererSpec struct {
	Kind        string
	Name        string
	Description string
	Extension   string
	Invoke      func(ctx context.Context, input any) (any, error)
}

func newExtHost(workspace string, trusted bool, timeout time.Duration, ui ext.UI) *extHost {
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	return &extHost{
		workspace: workspace, trusted: trusted, timeout: timeout, ui: ui,
		storage:    map[string]map[string]any{},
		providers:  map[string]config.Provider{},
		openURL:    openBrowserURL,
		oauthFlows: map[string]*oauthAuthFlow{},
		mode:       core.PermissionChat,
	}
}

func (h *extHost) addWarning(format string, args ...any) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.warnings = append(h.warnings, fmt.Sprintf(format, args...))
	h.mu.Unlock()
}

func (h *extHost) takeWarnings() []string {
	if h == nil {
		return nil
	}
	h.mu.Lock()
	defer h.mu.Unlock()
	out := h.warnings
	h.warnings = nil
	return out
}

func (h *extHost) setDispatch(fn func(context.Context, string, any)) {
	if h == nil {
		return
	}
	h.mu.Lock()
	h.dispatch = fn
	h.mu.Unlock()
}

// enqueueEvent records an internal event emitted by an extension. Delivery is
// deferred until the current runtime call returns so a Lua handler never
// recursively re-enters its own mutex-held runtime.
func (h *extHost) enqueueEvent(name string, payload any) error {
	if h == nil {
		return errors.New("events.emit: unavailable")
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("events.emit: event name is required")
	}
	if name == ext.ResponsePresentedHook {
		return errors.New("events.emit: reserved frontend event")
	}
	if payload != nil {
		data, err := json.Marshal(payload)
		if err != nil {
			return fmt.Errorf("events.emit: encode payload: %w", err)
		}
		if len(data) > DefaultStdinReadLimit {
			return errors.New("events.emit: payload too large")
		}
	}
	h.mu.Lock()
	if len(h.pending) >= DefaultExtensionEventQueue {
		h.mu.Unlock()
		return errors.New("events.emit: queue overflow")
	}
	h.pending = append(h.pending, pendingExtEvent{name: name, payload: payload})
	h.mu.Unlock()
	return nil
}

// flushEvents delivers queued extension-emitted events to hook targets. It is
// bounded and never re-enters itself, so event loops cannot hang the host.
func (h *extHost) flushEvents(ctx context.Context) {
	if h == nil {
		return
	}
	h.mu.Lock()
	if h.flushing || h.dispatch == nil {
		h.mu.Unlock()
		return
	}
	h.flushing = true
	h.mu.Unlock()
	defer func() {
		h.mu.Lock()
		h.flushing = false
		h.mu.Unlock()
	}()
	for i := 0; i < DefaultExtensionEventQueue; i++ {
		h.mu.Lock()
		if len(h.pending) == 0 {
			h.mu.Unlock()
			return
		}
		ev := h.pending[0]
		h.pending = h.pending[1:]
		dispatch := h.dispatch
		h.mu.Unlock()
		if dispatch != nil {
			dispatch(ctx, ev.name, ev.payload)
		}
	}
}

func (h *extHost) loadConfig() (config.Config, error) {
	return config.LoadWorkspace("", h.workspace, h.trusted)
}

func (h *extHost) redactionEngine(cfg config.Config) *redact.Engine {
	if h != nil && h.redaction != nil {
		return h.redaction
	}
	return redact.New(redactionOptions(cfg))
}

// capabilities builds the host capability contract for one extension.
func (h *extHost) capabilities(name string, man ext.Manifest, src extToolRuntime) ext.LuaCapabilities {
	_ = src
	caps := ext.LuaCapabilities{
		ConfigGet: func(key string) (any, error) {
			canonical, _, sensitive, err := h.validateConfigCapability(key)
			if err != nil {
				return nil, err
			}
			if sensitive {
				return config.WizardMaskedSecret, nil
			}
			svc := config.NewService(config.DefaultDir())
			src := config.NewMenuSource(svc)
			value, err := src.Get(canonical)
			if err != nil {
				return nil, err
			}
			return value, nil
		},
		ConfigSet: func(key string, value any) error {
			canonical, _, _, err := h.validateConfigCapability(key)
			if err != nil {
				return err
			}
			raw, err := capabilityConfigValue(value)
			if err != nil {
				return err
			}
			svc := config.NewService(config.DefaultDir())
			src := config.NewMenuSource(svc)
			return src.Set(canonical, raw)
		},
		ConfigSchema: func() (any, error) {
			return configSchemaValue()
		},
		NetRequest: func(ctx context.Context, method, rawURL string, opts map[string]any) (any, error) {
			return h.netRequest(ctx, method, rawURL, opts)
		},
		WSDial: func(ctx context.Context, rawURL string, opts map[string]any) (ext.WSConn, error) {
			return h.wsDial(ctx, rawURL, opts)
		},
		OAuthPostForm: func(ctx context.Context, endpoint string, form map[string]string) (map[string]any, error) {
			return h.oauthPostForm(ctx, name, man.Permissions, endpoint, form)
		},
		OAuthAuthorizeStart: func(ctx context.Context, opts map[string]any) (map[string]any, error) {
			return h.oauthAuthorizeStart(ctx, name, man.Permissions, opts)
		},
		OAuthAuthorizePoll: func(ctx context.Context, handle string) (map[string]any, error) {
			return h.oauthAuthorizePoll(ctx, name, man.Permissions, handle)
		},
		OAuthAuthorizeCancel: func(handle string) error {
			return h.oauthAuthorizeCancel(handle)
		},
		ProviderRegister: func(spec map[string]any) error {
			return h.providerRegisterDynamic(name, spec)
		},
		ProviderRemove: func(providerName string) error {
			return h.providerRemoveDynamic(name, providerName)
		},
		AuthSet: func(provider, typ, secret string) error {
			return h.authSet(provider, typ, secret)
		},
		AuthStatus: func(provider string) (map[string]any, error) {
			return h.authStatus(provider)
		},
		AuthDelete: func(provider string) error {
			return h.authDelete(provider)
		},
		ModelStream: h.modelRequest,
		ModelComplete: func(ctx context.Context, messages []any, opts map[string]any) (any, error) {
			return h.modelComplete(ctx, messages, opts)
		},
		ModelList: func() (any, error) {
			return h.modelList()
		},
		ModelCurrent: func() (string, error) {
			return h.modelCurrent()
		},
		ModelSelect: func(ref string) error {
			return h.modelSelect(ref)
		},
		AgentSpawn: func(ctx context.Context, role, prompt string, opts map[string]any) (any, error) {
			return h.agentSpawn(ctx, role, prompt, opts)
		},
		SessionMessages: func() (any, error) {
			return h.sessionMessages()
		},
		SessionStateGet: func(key string) (any, bool, error) {
			return h.sessionStateGet(name, key)
		},
		SessionStateSet: func(key string, value any) error {
			return h.sessionStateSet(name, key, value)
		},
		SessionStateDelete: func(key string) (bool, error) {
			return h.sessionStateDelete(name, key)
		},
		SessionStateList: func() ([]string, error) {
			return h.sessionStateList(name)
		},
		Context: func() (string, string) {
			return h.sessionID(), h.workspace
		},
		StorageGet: func(key string) (any, bool, error) {
			return h.storageGet(name, key)
		},
		StorageSet: func(key string, value any) error {
			return h.storageSet(name, key, value)
		},
		StorageDelete: func(key string) (bool, error) {
			return h.storageDelete(name, key)
		},
		StorageList: func(prefix string) ([]string, error) {
			return h.storageList(name, prefix)
		},
		EmitEvent: func(eventName string, payload any) error {
			return h.enqueueEvent(eventName, payload)
		},
	}
	if man.Permissions["net-ask"] == true {
		caps.NetRequestUnlisted = func(ctx context.Context, method, rawURL string, opts map[string]any) (any, error) {
			return h.netRequestAsk(ctx, name, method, rawURL, opts)
		}
		caps.WSDialUnlisted = func(ctx context.Context, rawURL string, opts map[string]any) (ext.WSConn, error) {
			return h.wsDialAsk(ctx, name, rawURL, opts)
		}
	}
	if man.Permissions["db"] == true {
		quotaMB, ok := ext.ManifestDBMaxMB(man)
		if !ok {
			quotaMB = ext.ManifestDBMaxMBDefault
		}
		manager := h.dbManager(name, quotaMB)
		caps.DBOpen = func(ctx context.Context, dbName string) (ext.DBHandle, error) {
			return manager.Open(ctx, dbName)
		}
		caps.DBList = func(ctx context.Context) ([]string, error) {
			if err := ctx.Err(); err != nil {
				return nil, err
			}
			return manager.List()
		}
	}
	return caps
}

// dbManager returns the per-extension SQLite manager, creating it on demand.
func (h *extHost) dbManager(extName string, quotaMB int) *extDBManager {
	h.dbMu.Lock()
	defer h.dbMu.Unlock()
	if h.dbManagers == nil {
		h.dbManagers = map[string]*extDBManager{}
	}
	if manager, ok := h.dbManagers[extName]; ok {
		return manager
	}
	agentDir := config.DefaultDir()
	if cfg, err := h.loadConfig(); err == nil {
		agentDir = cfg.EffectiveAgentDir()
	}
	manager := newExtDBManager(agentDir, extName, quotaMB)
	h.dbManagers[extName] = manager
	return manager
}

// closeDBs closes all extension SQLite handles owned by the host.
func (h *extHost) closeDBs() {
	h.dbMu.Lock()
	managers := make([]*extDBManager, 0, len(h.dbManagers))
	for _, manager := range h.dbManagers {
		managers = append(managers, manager)
	}
	h.dbManagers = map[string]*extDBManager{}
	h.dbMu.Unlock()
	for _, manager := range managers {
		manager.Close()
	}
}

func normalizeConfigCapabilityKey(raw string) (string, string, error) {
	key := strings.TrimSpace(raw)
	if key == "" {
		return "", "", errors.New("config: key is required")
	}
	if !strings.Contains(key, ":") {
		key = config.BranchConfig + ":" + key
	}
	key = strings.TrimPrefix(key, "/")
	branch, rest, ok := strings.Cut(key, ":")
	branch = strings.ToLower(strings.TrimSpace(branch))
	rest = strings.TrimSpace(rest)
	if !ok || branch == "" || rest == "" {
		return "", "", fmt.Errorf("config: invalid path %q (want config:<key>)", raw)
	}
	if branch != config.BranchConfig {
		return "", "", fmt.Errorf("permission denied: config path branch %q is not allowed (want config)", branch)
	}
	return config.BranchConfig + ":" + rest, rest, nil
}

func (h *extHost) validateConfigCapability(raw string) (canonical, leaf string, sensitive bool, err error) {
	canonical, leaf, err = normalizeConfigCapabilityKey(raw)
	if err != nil {
		return "", "", false, err
	}
	tree := config.BuildMenuTree()
	node, rerr := tree.Resolve(canonical)
	if rerr != nil {
		return "", "", false, fmt.Errorf("config: unknown configuration option %q", raw)
	}
	if node.Kind != menu.KindOption {
		return "", "", false, fmt.Errorf("config: path %q is a %s, not an option", canonical, node.Kind)
	}
	if node.Sensitive || node.ValueKind == menu.ValueSecret {
		sensitive = true
	}
	if leaf == "http-proxy" {
		return canonical, leaf, true, nil
	}
	svc := config.NewService(config.DefaultDir())
	src := config.NewMenuSource(svc)
	canonical2, sensitive2, err := validateConfigPath(src, canonical)
	if err != nil {
		return "", "", false, err
	}
	return canonical2, leaf, sensitive || sensitive2, nil
}

func capabilityConfigValue(value any) (string, error) {
	switch x := value.(type) {
	case nil:
		return "", nil
	case string:
		return x, nil
	case bool:
		return strconv.FormatBool(x), nil
	case float64:
		if math.IsNaN(x) || math.IsInf(x, 0) {
			return "", errors.New("config.set: invalid numeric value")
		}
		if x == math.Trunc(x) {
			return strconv.FormatInt(int64(x), 10), nil
		}
		return strconv.FormatFloat(x, 'f', -1, 64), nil
	case int:
		return strconv.Itoa(x), nil
	case int64:
		return strconv.FormatInt(x, 10), nil
	case []any:
		parts := make([]string, 0, len(x))
		for _, item := range x {
			part, err := capabilityConfigValue(item)
			if err != nil {
				return "", err
			}
			parts = append(parts, part)
		}
		return strings.Join(parts, ","), nil
	case []string:
		return strings.Join(x, ","), nil
	default:
		return "", fmt.Errorf("config.set: unsupported value type %T (want string, bool, number or list)", value)
	}
}

func configSchemaValue() (any, error) {
	tree := config.BuildMenuTree()
	options := make([]map[string]any, 0, 64)
	paths := make([]string, 0, 64)
	for _, path := range tree.Paths() {
		if !strings.HasPrefix(path, config.BranchConfig+":") {
			continue
		}
		node, err := tree.Resolve(path)
		if err != nil || node.Kind != menu.KindOption {
			continue
		}
		paths = append(paths, path)
		entry := map[string]any{
			"path":        path,
			"type":        string(node.ValueKind),
			"title":       node.Title,
			"description": node.Description,
			"live":        node.Live,
			"restart":     node.RestartRequired,
			"sensitive":   node.Sensitive,
		}
		options = append(options, entry)
	}
	sort.Strings(paths)
	return map[string]any{
		"type":    "object",
		"branch":  config.BranchConfig,
		"paths":   paths,
		"options": options,
	}, nil
}

func redactedURL(raw string) string {
	u, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return "<invalid url>"
	}
	u.User = nil
	return u.String()
}

func isLoopbackHost(host string) bool {
	host = strings.Trim(strings.ToLower(strings.TrimSpace(host)), "[]")
	if host == "" {
		return false
	}
	if host == "localhost" || strings.HasSuffix(host, ".localhost") {
		return true
	}
	return false
}

type extOfflineTransport struct {
	base    http.RoundTripper
	offline bool
}

func (t extOfflineTransport) RoundTrip(req *http.Request) (*http.Response, error) {
	if t.offline && !isLoopbackHost(req.URL.Hostname()) && !isLoopbackIP(req.URL.Hostname()) {
		return nil, fmt.Errorf("net.request: offline mode blocks %s", req.URL.Host)
	}
	base := t.base
	if base == nil {
		base = http.DefaultTransport
	}
	return base.RoundTrip(req)
}

func isLoopbackIP(host string) bool {
	ip := parseIP(host)
	return ip != nil && ip.IsLoopback()
}

func safeExtRedirect(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("net.request: too many redirects")
	}
	if len(via) == 0 {
		return nil
	}
	orig := via[0].URL
	if !strings.EqualFold(orig.Scheme, req.URL.Scheme) || !strings.EqualFold(orig.Host, req.URL.Host) {
		return fmt.Errorf("net.request: cross-host redirect refused (%s -> %s)", orig.Host, req.URL.Host)
	}
	return nil
}

// netRequestAsk confirms one unlisted host through the interactive UI and
// remembers the approval for this extension process.
func (h *extHost) allowDynamicNet(ctx context.Context, extName, api string, u *url.URL) error {
	host := strings.ToLower(u.Hostname())
	h.netMu.Lock()
	allowed := h.netAllowed[extName][host]
	h.netMu.Unlock()
	if allowed {
		return nil
	}
	if h.ui == nil {
		return fmt.Errorf("%s: host %s requires confirmation (no interactive UI)", api, host)
	}
	ok, cerr := h.ui.Confirm(ctx, fmt.Sprintf("Allow extension %q to access %s://%s?", extName, u.Scheme, u.Host))
	if cerr != nil {
		return fmt.Errorf("%s: confirmation failed: %w", api, cerr)
	}
	if !ok {
		return fmt.Errorf("%s: access to %s denied", api, host)
	}
	h.netMu.Lock()
	if h.netAllowed == nil {
		h.netAllowed = map[string]map[string]bool{}
	}
	if h.netAllowed[extName] == nil {
		h.netAllowed[extName] = map[string]bool{}
	}
	h.netAllowed[extName][host] = true
	h.netMu.Unlock()
	return nil
}

func (h *extHost) netRequestAsk(ctx context.Context, extName, method, rawURL string, opts map[string]any) (any, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("net.request: invalid http/https URL")
	}
	if err := h.allowDynamicNet(ctx, extName, "net.request", u); err != nil {
		return nil, err
	}
	return h.netRequest(ctx, method, rawURL, opts)
}

type hostWSConn struct {
	c *websocket.Conn
}

func (w hostWSConn) Read(ctx context.Context) (bool, []byte, error) {
	typ, data, err := w.c.Read(ctx)
	return typ == websocket.MessageText, data, err
}

func (w hostWSConn) Write(ctx context.Context, text bool, data []byte) error {
	typ := websocket.MessageBinary
	if text {
		typ = websocket.MessageText
	}
	return w.c.Write(ctx, typ, data)
}

func (w hostWSConn) Close(code int, reason string) error {
	return w.c.Close(websocket.StatusCode(code), reason)
}

func (w hostWSConn) CloseNow() error { return w.c.CloseNow() }

func (w hostWSConn) Subprotocol() string { return w.c.Subprotocol() }

func (h *extHost) wsDialAsk(ctx context.Context, extName, rawURL string, opts map[string]any) (ext.WSConn, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, errors.New("ws.connect: invalid ws/wss URL")
	}
	if err := h.allowDynamicNet(ctx, extName, "ws.connect", u); err != nil {
		return nil, err
	}
	return h.wsDial(ctx, rawURL, opts)
}

func (h *extHost) oauthPostForm(ctx context.Context, extName string, perms map[string]any, endpoint string, form map[string]string) (map[string]any, error) {
	u, err := url.Parse(strings.TrimSpace(endpoint))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("oauth: invalid http/https endpoint")
	}
	if err := h.oauthAllowHost(ctx, extName, perms, u, "oauth"); err != nil {
		return nil, err
	}
	cfg, _ := h.loadConfig()
	offline := offlineMode() || cfg.Offline
	if offline && !isLoopbackHost(u.Hostname()) && !isLoopbackIP(u.Hostname()) {
		return nil, fmt.Errorf("oauth: offline mode blocks %s", u.Host)
	}
	if len(form) > 32 {
		return nil, errors.New("oauth: too many form fields")
	}
	values := url.Values{}
	for k, v := range form {
		name := strings.TrimSpace(k)
		if name == "" || len(name) > 128 || strings.ContainsAny(name, " \t\r\n") {
			return nil, errors.New("oauth: invalid form field name")
		}
		if len(v) > 8192 || strings.ContainsAny(v, "\x00\r\n") {
			return nil, errors.New("oauth: invalid form field value")
		}
		values.Set(name, v)
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, u.String(), strings.NewReader(values.Encode()))
	if err != nil {
		return nil, fmt.Errorf("oauth: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	var base = http.DefaultTransport
	if rawProxy := strings.TrimSpace(cfg.HTTPProxy); rawProxy != "" {
		transport, perr := proxy.NewTransport(rawProxy)
		if perr != nil {
			return nil, fmt.Errorf("oauth: invalid proxy configuration: %w", perr)
		}
		base = transport
	} else if bt, ok := http.DefaultTransport.(*http.Transport); ok && bt != nil {
		base = bt.Clone()
	}
	timeout := h.timeout
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	client := &http.Client{Timeout: timeout, Transport: base, CheckRedirect: safeExtRedirect}
	resp, err := client.Do(req)
	if err != nil {
		red := h.redactionEngine(cfg)
		msg := err.Error()
		if red != nil {
			msg = red.Mask(msg)
		}
		return nil, fmt.Errorf("oauth: %s: %s", redactedURL(endpoint), msg)
	}
	defer func() { _ = resp.Body.Close() }()
	const maxOAuthFormBytes = 64 << 10
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, maxOAuthFormBytes+1))
	if rerr != nil {
		return nil, fmt.Errorf("oauth: read response: %w", rerr)
	}
	if len(data) > maxOAuthFormBytes {
		return nil, errors.New("oauth: response too large")
	}
	var parsed map[string]any
	if len(data) > 0 {
		if jerr := json.Unmarshal(data, &parsed); jerr != nil {
			if resp.StatusCode >= http.StatusBadRequest {
				return nil, fmt.Errorf("oauth: HTTP %d from %s", resp.StatusCode, redactedURL(endpoint))
			}
			return nil, errors.New("oauth: invalid JSON response")
		}
	}
	if resp.StatusCode >= http.StatusBadRequest {
		if code, ok := parsed["error"].(string); ok && code != "" && len(code) <= 128 && !strings.ContainsAny(code, "\r\n\x00") {
			return map[string]any{"error": code}, nil
		}
		return nil, fmt.Errorf("oauth: HTTP %d from %s", resp.StatusCode, redactedURL(endpoint))
	}
	if parsed == nil {
		return nil, errors.New("oauth: invalid JSON response")
	}
	return parsed, nil
}

func (h *extHost) wsDial(ctx context.Context, rawURL string, opts map[string]any) (ext.WSConn, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || (u.Scheme != "ws" && u.Scheme != "wss") {
		return nil, errors.New("ws.connect: invalid ws/wss URL")
	}
	cfg, _ := h.loadConfig()
	offline := offlineMode() || cfg.Offline
	if offline && !isLoopbackHost(u.Hostname()) && !isLoopbackIP(u.Hostname()) {
		return nil, fmt.Errorf("ws.connect: offline mode blocks %s", u.Host)
	}
	timeout := h.timeout
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	if ms, present, err := optRequestInt(opts, "timeout_ms"); err != nil {
		return nil, fmt.Errorf("ws.connect: timeout_ms: %w", err)
	} else if present {
		if ms < 1 {
			return nil, errors.New("ws.connect: timeout_ms must be positive")
		}
		if d := time.Duration(ms) * time.Millisecond; d < timeout {
			timeout = d
		}
	}
	limit := ext.DefaultMaxResultBytes
	if n, present, err := optRequestInt(opts, "max_bytes"); err != nil {
		return nil, fmt.Errorf("ws.connect: max_bytes: %w", err)
	} else if present {
		if n < 1 || n > ext.DefaultMaxResultBytes {
			return nil, fmt.Errorf("ws.connect: max_bytes must be 1..%d", ext.DefaultMaxResultBytes)
		}
		limit = n
	}
	var tlsConfig *tls.Config
	if raw, ok := opts["tls"]; ok && raw != nil {
		if u.Scheme != "wss" {
			return nil, errors.New("ws.connect: tls options require wss://")
		}
		tm, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("ws.connect: tls must be a table")
		}
		tlsConfig = &tls.Config{MinVersion: tls.VersionTLS12}
		if insecure, ok := tm["insecure"]; ok && insecure != nil {
			b, ok := insecure.(bool)
			if !ok {
				return nil, errors.New("ws.connect: tls.insecure must be a boolean")
			}
			// #nosec G402 -- explicit ws.connect tls.insecure option; callers opt in
			tlsConfig.InsecureSkipVerify = b
		}
		if rawName, ok := tm["server_name"]; ok && rawName != nil {
			name, ok := rawName.(string)
			if !ok || strings.ContainsAny(name, " \t\r\n") {
				return nil, errors.New("ws.connect: invalid tls.server_name")
			}
			tlsConfig.ServerName = strings.TrimSpace(name)
		}
		if rawCA, ok := tm["ca"]; ok && rawCA != nil {
			ca, ok := rawCA.(string)
			if !ok || strings.TrimSpace(ca) == "" {
				return nil, errors.New("ws.connect: invalid tls.ca")
			}
			pool, err := x509.SystemCertPool()
			if err != nil || pool == nil {
				pool = x509.NewCertPool()
			}
			if !pool.AppendCertsFromPEM([]byte(ca)) {
				return nil, errors.New("ws.connect: invalid tls.ca")
			}
			tlsConfig.RootCAs = pool
		}
		_, hasCert := tm["cert"]
		_, hasKey := tm["key"]
		if hasCert || hasKey {
			cert, _ := tm["cert"].(string)
			key, _ := tm["key"].(string)
			if strings.TrimSpace(cert) == "" || strings.TrimSpace(key) == "" {
				return nil, errors.New("ws.connect: tls.cert and tls.key are required together")
			}
			pair, err := tls.X509KeyPair([]byte(cert), []byte(key))
			if err != nil {
				return nil, errors.New("ws.connect: invalid tls certificate or key")
			}
			tlsConfig.Certificates = []tls.Certificate{pair}
		}
	}
	headers := http.Header{}
	if raw, ok := opts["headers"]; ok && raw != nil {
		hm, ok := raw.(map[string]any)
		if !ok {
			return nil, errors.New("ws.connect: headers must be a table")
		}
		if len(hm) > 32 {
			return nil, errors.New("ws.connect: too many headers")
		}
		for k, v := range hm {
			name := strings.TrimSpace(k)
			value, ok := v.(string)
			if name == "" || !validWSHeader(name, value) || !ok {
				return nil, errors.New("ws.connect: invalid header")
			}
			headers.Set(name, value)
		}
	}
	var subprotocols []string
	if raw, ok := opts["subprotocols"]; ok && raw != nil {
		list, ok := raw.([]any)
		if !ok {
			return nil, errors.New("ws.connect: subprotocols must be an array")
		}
		if len(list) > 16 {
			return nil, errors.New("ws.connect: too many subprotocols")
		}
		for _, item := range list {
			s, ok := item.(string)
			if !ok || strings.TrimSpace(s) == "" || len(s) > 64 || strings.ContainsAny(s, " \t\r\n,") {
				return nil, errors.New("ws.connect: invalid subprotocol")
			}
			subprotocols = append(subprotocols, strings.TrimSpace(s))
		}
	}
	compression := websocket.CompressionDisabled
	if raw, ok := opts["compression"]; ok && raw != nil {
		cs, ok := raw.(string)
		if !ok {
			return nil, errors.New("ws.connect: invalid compression")
		}
		switch strings.ToLower(strings.TrimSpace(cs)) {
		case "", "off":
		case "context":
			compression = websocket.CompressionContextTakeover
		case "no-context":
			compression = websocket.CompressionNoContextTakeover
		default:
			return nil, errors.New("ws.connect: compression must be off, context or no-context")
		}
	}
	var transport *http.Transport
	if rawProxy := strings.TrimSpace(cfg.HTTPProxy); rawProxy != "" {
		t, perr := proxy.NewTransport(rawProxy)
		if perr != nil {
			return nil, fmt.Errorf("ws.connect: invalid proxy configuration: %w", perr)
		}
		transport = t
	} else if base, ok := http.DefaultTransport.(*http.Transport); ok && base != nil {
		transport = base.Clone()
	} else {
		transport = &http.Transport{}
	}
	transport.TLSClientConfig = tlsConfig
	client := &http.Client{Transport: transport, CheckRedirect: func(*http.Request, []*http.Request) error {
		return http.ErrUseLastResponse
	}}
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	wsConn, _, err := websocket.Dial(dialCtx, rawURL, &websocket.DialOptions{
		HTTPClient: client, HTTPHeader: headers, Subprotocols: subprotocols,
		CompressionMode: compression,
	})
	if err != nil {
		red := h.redactionEngine(cfg)
		msg := err.Error()
		if red != nil {
			msg = red.Mask(msg)
		}
		return nil, fmt.Errorf("ws.connect: %s: %s", redactedURL(rawURL), msg)
	}
	wsConn.SetReadLimit(int64(limit))
	return hostWSConn{c: wsConn}, nil
}

func validWSHeader(name, value string) bool {
	if name == "" || len(name) > 128 || len(value) > 8192 {
		return false
	}
	for _, r := range name {
		if r >= 'a' && r <= 'z' || r >= 'A' && r <= 'Z' || r >= '0' && r <= '9' {
			continue
		}
		switch r {
		case '!', '#', '$', '%', '&', '\'', '*', '+', '-', '.', '^', '_', '`', '|', '~':
			continue
		}
		return false
	}
	for _, r := range value {
		if r == '\t' {
			continue
		}
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func optRequestInt(opts map[string]any, key string) (int, bool, error) {
	raw, ok := opts[key]
	if !ok || raw == nil {
		return 0, false, nil
	}
	switch v := raw.(type) {
	case float64:
		if math.IsNaN(v) || math.IsInf(v, 0) || v != math.Trunc(v) || v > math.MaxInt32 {
			return 0, false, errors.New("must be a whole number")
		}
		return int(v), true, nil
	case int:
		return v, true, nil
	case int64:
		if v > math.MaxInt32 || v < math.MinInt32 {
			return 0, false, errors.New("must be a whole number")
		}
		return int(v), true, nil
	case json.Number:
		n, err := v.Int64()
		if err != nil || n > math.MaxInt32 || n < math.MinInt32 {
			return 0, false, errors.New("must be a whole number")
		}
		return int(n), true, nil
	default:
		return 0, false, errors.New("must be a whole number")
	}
}

func (h *extHost) netRequest(ctx context.Context, method, rawURL string, opts map[string]any) (any, error) {
	u, err := url.Parse(strings.TrimSpace(rawURL))
	if err != nil || u.Hostname() == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, errors.New("net.request: invalid http/https URL")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if method == "" {
		method = http.MethodGet
	}
	cfg, _ := h.loadConfig()
	offline := offlineMode() || cfg.Offline
	if offline && !isLoopbackHost(u.Hostname()) && !isLoopbackIP(u.Hostname()) {
		return nil, fmt.Errorf("net.request: offline mode blocks %s", u.Host)
	}
	responseEncoding := "text"
	if raw, ok := opts["encoding"]; ok && raw != nil {
		enc, ok := raw.(string)
		if !ok {
			return nil, errors.New("net.request: encoding must be text or base64")
		}
		responseEncoding = strings.ToLower(strings.TrimSpace(enc))
		if responseEncoding != "text" && responseEncoding != "base64" {
			return nil, errors.New("net.request: encoding must be text or base64")
		}
	}
	followRedirects := true
	if raw, ok := opts["follow_redirects"]; ok && raw != nil {
		b, ok := raw.(bool)
		if !ok {
			return nil, errors.New("net.request: follow_redirects must be a boolean")
		}
		followRedirects = b
	}
	limit := int64(DefaultExtensionMaxResponseBytes)
	if n, present, err := optRequestInt(opts, "max_bytes"); err != nil {
		return nil, fmt.Errorf("net.request: max_bytes: %w", err)
	} else if present {
		if n < 1 || n > DefaultExtensionMaxResponseBytes {
			return nil, fmt.Errorf("net.request: max_bytes must be 1..%d", DefaultExtensionMaxResponseBytes)
		}
		limit = int64(n)
	}
	reqTimeout := h.timeout
	if reqTimeout <= 0 {
		reqTimeout = DefaultExtensionTimeout
	}
	if ms, present, err := optRequestInt(opts, "timeout_ms"); err != nil {
		return nil, fmt.Errorf("net.request: timeout_ms: %w", err)
	} else if present {
		if ms < 1 {
			return nil, errors.New("net.request: timeout_ms must be positive")
		}
		if d := time.Duration(ms) * time.Millisecond; d < reqTimeout {
			reqTimeout = d
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, reqTimeout)
	defer cancel()
	var body io.Reader
	rawBody, hasBody := opts["body"]
	rawB64, hasB64 := opts["body_base64"]
	if hasBody && rawBody != nil && hasB64 && rawB64 != nil {
		return nil, errors.New("net.request: body and body_base64 are mutually exclusive")
	}
	if hasB64 && rawB64 != nil {
		encoded, ok := rawB64.(string)
		if !ok {
			return nil, errors.New("net.request: body_base64 must be a string")
		}
		data, derr := base64.StdEncoding.DecodeString(encoded)
		if derr != nil {
			return nil, errors.New("net.request: invalid body_base64")
		}
		body = bytes.NewReader(data)
	} else {
		switch b := rawBody.(type) {
		case nil:
		case string:
			body = strings.NewReader(b)
		case []byte:
			body = bytes.NewReader(b)
		default:
			data, jerr := json.Marshal(b)
			if jerr != nil {
				return nil, fmt.Errorf("net.request: encode body: %w", jerr)
			}
			body = bytes.NewReader(data)
		}
	}
	req, err := http.NewRequestWithContext(reqCtx, method, rawURL, body)
	if err != nil {
		return nil, fmt.Errorf("net.request: %v", err)
	}
	headers := map[string]any{}
	switch hv := opts["headers"].(type) {
	case map[string]any:
		headers = hv
	case map[string]string:
		for k, v := range hv {
			headers[k] = v
		}
	}
	for k, v := range headers {
		key := strings.TrimSpace(k)
		if key == "" {
			continue
		}
		req.Header.Set(key, fmt.Sprint(v))
	}
	var base = http.DefaultTransport
	if rawProxy := strings.TrimSpace(cfg.HTTPProxy); rawProxy != "" {
		transport, perr := proxy.NewTransport(rawProxy)
		if perr != nil {
			return nil, fmt.Errorf("net.request: invalid proxy configuration: %w", perr)
		}
		base = transport
	} else if baseTransport, ok := http.DefaultTransport.(*http.Transport); ok && baseTransport != nil {
		base = baseTransport.Clone()
	}
	client := &http.Client{
		Timeout:   reqTimeout,
		Transport: extOfflineTransport{base: base, offline: offline},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if !followRedirects {
				return http.ErrUseLastResponse
			}
			return safeExtRedirect(req, via)
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		red := h.redactionEngine(cfg)
		msg := err.Error()
		if red != nil {
			msg = red.Mask(msg)
		}
		return nil, fmt.Errorf("net.request: %s %s: %s", method, redactedURL(rawURL), msg)
	}
	defer func() { _ = resp.Body.Close() }()
	data, rerr := io.ReadAll(io.LimitReader(resp.Body, limit+1))
	if rerr != nil {
		return nil, fmt.Errorf("net.request: read response: %w", rerr)
	}
	truncated := false
	if int64(len(data)) > limit {
		data = data[:limit]
		truncated = true
	}
	var text string
	if responseEncoding == "base64" {
		text = base64.StdEncoding.EncodeToString(data)
	} else {
		text = string(data)
		if red := h.redactionEngine(cfg); red != nil {
			text = red.Mask(text)
		}
	}
	outHeaders := map[string]string{}
	for k, values := range resp.Header {
		v := strings.Join(values, ", ")
		if red := h.redactionEngine(cfg); red != nil {
			v = red.Mask(v)
		}
		outHeaders[k] = v
	}
	return map[string]any{
		"status":    resp.StatusCode,
		"headers":   outHeaders,
		"body":      text,
		"truncated": truncated,
	}, nil
}

func (h *extHost) modelComplete(ctx context.Context, messages []any, opts map[string]any) (any, error) {
	return h.modelRequest(ctx, messages, opts, nil)
}

func (h *extHost) modelRequest(ctx context.Context, messages []any, opts map[string]any, emit func(string)) (any, error) {
	if len(messages) == 0 {
		return nil, errors.New("model.complete: messages are required")
	}
	data, err := json.Marshal(messages)
	if err != nil {
		return nil, fmt.Errorf("model.complete: encode messages: %w", err)
	}
	var decoded []llm.Message
	if err := json.Unmarshal(data, &decoded); err != nil {
		return nil, fmt.Errorf("model.complete: invalid messages: %w", err)
	}
	if len(decoded) == 0 {
		return nil, errors.New("model.complete: messages are required")
	}
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, fmt.Errorf("model.complete: %w", err)
	}
	h.applyProvidersToConfig(&cfg)
	ref := strings.TrimSpace(h.getModelRef())
	if raw := optString(opts, "model"); raw != "" {
		ref = raw
	}
	resolved, err := cfg.Resolve(ref)
	if err != nil {
		return nil, fmt.Errorf("model.complete: %w", err)
	}
	key, err := config.ResolveAPIKey(resolved, cfg.EffectiveAgentDir())
	if err != nil {
		return nil, fmt.Errorf("model.complete: resolve credentials: %w", err)
	}
	if key == "" && llm.APIRequiresKey(resolved.API) {
		return nil, fmt.Errorf("model.complete: missing API key for %s", resolved.Ref)
	}
	client, err := newProviderClient(cfg, llm.ProviderSpec{
		API: resolved.API, BaseURL: resolved.BaseURL, APIKey: key, Headers: resolved.Headers,
		Proxy: resolved.Proxy, TLSInsecure: resolved.TLSInsecure, Timeout: llmTimeoutFromConfig(cfg),
	}, resolved.Model)
	if err != nil {
		return nil, fmt.Errorf("model.complete: %w", err)
	}
	maxTokens := cfg.MaxTokens
	if resolved.MaxTokens > 0 {
		maxTokens = resolved.MaxTokens
	}
	if raw, ok := opts["max_tokens"].(float64); ok && raw > 0 {
		maxTokens = int(raw)
	}
	if raw, ok := opts["maxTokens"].(float64); ok && raw > 0 {
		maxTokens = int(raw)
	}
	thinking := llm.NormalizeThinking(optString(opts, "thinking"))
	if thinking == "" {
		thinking = resolved.Thinking
	}
	engine := h.redactionEngine(cfg)
	for i := range decoded {
		if engine == nil {
			break
		}
		if s, ok := decoded[i].Content.(string); ok {
			decoded[i].Content = engine.Mask(s)
		}
	}
	reqCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	req := llm.Request{
		Model:     resolved.Model,
		MaxTokens: maxTokens,
		System:    optString(opts, "system"),
		Messages:  decoded,
		Thinking:  thinking,
	}
	var resp *llm.Response
	if stream, ok := client.(llm.StreamingClient); ok && emit != nil {
		decoder := engine.StreamDecoder()
		resp, err = stream.MessagesStream(reqCtx, req, func(delta llm.Delta) {
			if delta.Type == "text" && reqCtx.Err() == nil {
				emit(decoder.Write(delta.Text))
			}
		})
		if err == nil && reqCtx.Err() == nil {
			emit(decoder.Flush())
		}
	} else {
		resp, err = client.Messages(reqCtx, req)
	}
	if err != nil {
		msg := err.Error()
		if engine != nil {
			msg = engine.Mask(msg)
		}
		return nil, errors.New(msg)
	}
	text := resp.Text()
	if engine != nil {
		text = engine.Unmask(text)
	}
	return map[string]any{
		"text":        text,
		"model":       resolved.Ref,
		"stop_reason": resp.StopReason,
		"usage":       resp.Usage,
	}, nil
}

func (h *extHost) agentSpawn(ctx context.Context, role, prompt string, opts map[string]any) (any, error) {
	role = strings.TrimSpace(role)
	prompt = strings.TrimSpace(prompt)
	if role == "" {
		return nil, errors.New("agent.spawn: role is required")
	}
	if prompt == "" {
		return nil, errors.New("agent.spawn: prompt is required")
	}
	runner := h.subagents
	if runner == nil {
		cfg, err := h.loadConfig()
		if err != nil {
			return nil, fmt.Errorf("agent.spawn: %w", err)
		}
		roles := loadAgentRolesWithTrust(h.workspace, h.trusted)
		perms, err := perm.NewService(cfg.EffectiveAgentDir(), h.workspace)
		if err != nil {
			return nil, fmt.Errorf("agent.spawn: permissions: %w", err)
		}
		engine := h.redactionEngine(cfg)
		logger := h.logger
		if logger == nil {
			logger = newStderrLogger(cfg, io.Discard)
		}
		runner = makeSubagentRunner(cfg, h.workspace, h.mode, perms, engine, nil, roles, false, h.trusted, logger, h.audit, h.recoverySource())
	}
	model := optString(opts, "model")
	req := core.SubagentRequest{
		Role: role, Prompt: prompt, Model: model, ParentModel: h.getModelRef(),
		ReportUsage: func(core.Usage) {},
		Emit:        func(core.Event) {},
	}
	runCtx, cancel := context.WithTimeout(ctx, h.timeout)
	defer cancel()
	out, err := runner(runCtx, req)
	if err != nil {
		return nil, fmt.Errorf("agent.spawn: %w", err)
	}
	return map[string]any{"role": role, "result": out}, nil
}

// sessionID returns the active session identifier (empty when unavailable).
func (h *extHost) sessionID() string {
	if h == nil || h.session == nil {
		return ""
	}
	if s := h.session(); s != nil {
		return s.Header.ID
	}
	return ""
}

// extensionModelState is implemented by the interactive frontend to read and
// switch the active model for model-router extensions.
type extensionModelState interface {
	ModelCurrent() string
	ModelSelect(ref string) error
}

func (h *extHost) modelList() (any, error) {
	cfg, err := h.loadConfig()
	if err != nil {
		return nil, fmt.Errorf("model.list: %w", err)
	}
	h.applyProvidersToConfig(&cfg)
	entries := cfg.ListModels()
	out := make([]any, 0, len(entries))
	for _, m := range entries {
		out = append(out, map[string]any{
			"ref":            m.Ref,
			"provider":       m.Provider,
			"model":          m.Model,
			"name":           m.Name,
			"api":            m.API,
			"context_window": m.ContextWindow,
			"max_tokens":     m.MaxTokens,
			"thinking":       m.Thinking,
			"tools":          m.Tools,
			"input":          append([]string(nil), m.Input...),
			"default":        m.Default,
		})
	}
	return out, nil
}

func (h *extHost) modelCurrent() (string, error) {
	if h != nil && h.modelState != nil {
		if st := h.modelState(); st != nil {
			return st.ModelCurrent(), nil
		}
	}
	if h != nil {
		return h.getModelRef(), nil
	}
	return "", errors.New("model.current: unavailable")
}

func (h *extHost) modelSelect(ref string) error {
	ref = strings.TrimSpace(ref)
	if ref == "" {
		return errors.New("model.select: ref is required")
	}
	if h == nil || h.modelState == nil {
		return errors.New("model.select: unavailable outside interactive TUI")
	}
	st := h.modelState()
	if st == nil {
		return errors.New("model.select: unavailable")
	}
	if err := st.ModelSelect(ref); err != nil {
		return err
	}
	if cur := st.ModelCurrent(); cur != "" {
		h.setModelRef(cur)
	}
	return nil
}

// extensionSessionState is implemented by the active session (or a frontend
// bridge) to store branch-aware custom state entries.
type extensionSessionState interface {
	StateGet(extName, key string) (any, bool, error)
	StateSet(extName, key string, value any) error
	StateDelete(extName, key string) (bool, error)
	StateList(extName string) ([]string, error)
}

type hostSessionState struct {
	sess *session.Session
}

func (s hostSessionState) StateGet(extName, key string) (any, bool, error) {
	raw, ok := s.sess.CustomState(session.ExtensionStateType(extName, key))
	if !ok {
		return nil, false, nil
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		return nil, false, err
	}
	return value, true, nil
}

func (s hostSessionState) StateSet(extName, key string, value any) error {
	return s.sess.SetCustomState(session.ExtensionStateType(extName, key), value)
}

func (s hostSessionState) StateDelete(extName, key string) (bool, error) {
	return s.sess.DeleteCustomState(session.ExtensionStateType(extName, key))
}

func (s hostSessionState) StateList(extName string) ([]string, error) {
	return s.sess.CustomStateKeys(session.ExtensionStateExtPrefix(extName)), nil
}

func (h *extHost) sessionStateAccess() (extensionSessionState, error) {
	if h != nil && h.sessionState != nil {
		if st := h.sessionState(); st != nil {
			return st, nil
		}
	}
	if h != nil {
		if sess := h.session(); sess != nil {
			return hostSessionState{sess: sess}, nil
		}
	}
	return nil, errors.New("session state unavailable")
}

func validExtensionStateKey(key string) bool {
	if key == "" || len(key) > ext.DefaultSessionStateKeyBytes {
		return false
	}
	for _, r := range key {
		if r < 0x20 || r == 0x7f {
			return false
		}
	}
	return true
}

func (h *extHost) sessionStateGet(extName, key string) (any, bool, error) {
	key = strings.TrimSpace(key)
	if !validExtensionStateKey(key) {
		return nil, false, errors.New("session.state.get: invalid key")
	}
	st, err := h.sessionStateAccess()
	if err != nil {
		return nil, false, err
	}
	return st.StateGet(extName, key)
}

func (h *extHost) sessionStateSet(extName, key string, value any) error {
	key = strings.TrimSpace(key)
	if !validExtensionStateKey(key) {
		return errors.New("session.state.set: invalid key")
	}
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	if len(raw) > ext.DefaultSessionStateValueBytes {
		return errors.New("session.state.set: value is too large")
	}
	st, err := h.sessionStateAccess()
	if err != nil {
		return err
	}
	return st.StateSet(extName, key, value)
}

func (h *extHost) sessionStateDelete(extName string, key string) (bool, error) {
	key = strings.TrimSpace(key)
	if !validExtensionStateKey(key) {
		return false, errors.New("session.state.delete: invalid key")
	}
	st, err := h.sessionStateAccess()
	if err != nil {
		return false, err
	}
	return st.StateDelete(extName, key)
}

func (h *extHost) sessionStateList(extName string) ([]string, error) {
	st, err := h.sessionStateAccess()
	if err != nil {
		return nil, err
	}
	keys, err := st.StateList(extName)
	if err != nil {
		return nil, err
	}
	sort.Strings(keys)
	return keys, nil
}

func (h *extHost) sessionMessages() (any, error) {
	if h == nil || h.session == nil {
		return []any{}, nil
	}
	sess := h.session()
	if sess == nil {
		return []any{}, nil
	}
	data, err := json.Marshal(sess.Messages)
	if err != nil {
		return nil, fmt.Errorf("session.messages: %w", err)
	}
	var out []any
	if err := json.Unmarshal(data, &out); err != nil {
		return nil, fmt.Errorf("session.messages: %w", err)
	}
	if out == nil {
		out = []any{}
	}
	return out, nil
}

func (h *extHost) storagePath(extName string) (string, error) {
	if err := ext.ValidateName(extName); err != nil {
		return "", err
	}
	agentDir := config.DefaultDir()
	if cfg, err := h.loadConfig(); err == nil {
		agentDir = cfg.EffectiveAgentDir()
	}
	return filepath.Join(agentDir, "ext-state", extName+".json"), nil
}

func (h *extHost) loadStorage(extName string) (map[string]any, error) {
	path, err := h.storagePath(extName)
	if err != nil {
		return nil, err
	}
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	if cached, ok := h.storage[extName]; ok {
		return cached, nil
	}
	values := map[string]any{}
	// #nosec G304 -- extension host reads an explicit path provided by CLI/extension resource
	data, err := os.ReadFile(path)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return nil, fmt.Errorf("storage: read: %w", err)
	}
	if len(data) > 0 {
		if err := json.Unmarshal(data, &values); err != nil {
			return nil, fmt.Errorf("storage: decode: %w", err)
		}
		if values == nil {
			values = map[string]any{}
		}
	}
	h.storage[extName] = values
	return values, nil
}

func (h *extHost) saveStorage(extName string, values map[string]any) error {
	path, err := h.storagePath(extName)
	if err != nil {
		return err
	}
	data, err := json.MarshalIndent(values, "", "  ")
	if err != nil {
		return fmt.Errorf("storage: encode: %w", err)
	}
	data = append(data, '\n')
	if len(data) > DefaultExtensionMaxResponseBytes {
		return errors.New("storage: data too large")
	}
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return fmt.Errorf("storage: mkdir: %w", err)
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0o600); err != nil {
		return fmt.Errorf("storage: write: %w", err)
	}
	if err := os.Chmod(tmp, 0o600); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("storage: chmod: %w", err)
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return fmt.Errorf("storage: save: %w", err)
	}
	return nil
}

func (h *extHost) storageGet(extName, key string) (any, bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return nil, false, errors.New("storage.get: key is required")
	}
	values, err := h.loadStorage(extName)
	if err != nil {
		return nil, false, err
	}
	h.storageMu.Lock()
	v, ok := values[key]
	h.storageMu.Unlock()
	return v, ok, nil
}

func (h *extHost) storageSet(extName, key string, value any) error {
	key = strings.TrimSpace(key)
	if key == "" {
		return errors.New("storage.set: key is required")
	}
	values, err := h.loadStorage(extName)
	if err != nil {
		return err
	}
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	values[key] = value
	return h.saveStorage(extName, values)
}

func (h *extHost) storageDelete(extName, key string) (bool, error) {
	key = strings.TrimSpace(key)
	if key == "" {
		return false, errors.New("storage.delete: key is required")
	}
	values, err := h.loadStorage(extName)
	if err != nil {
		return false, err
	}
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	old, ok := values[key]
	if !ok {
		return false, nil
	}
	delete(values, key)
	if err := h.saveStorage(extName, values); err != nil {
		values[key] = old
		return false, err
	}
	return true, nil
}

func (h *extHost) storageList(extName, prefix string) ([]string, error) {
	values, err := h.loadStorage(extName)
	if err != nil {
		return nil, err
	}
	h.storageMu.Lock()
	defer h.storageMu.Unlock()
	keys := make([]string, 0, len(values))
	for key := range values {
		if prefix == "" || strings.HasPrefix(key, prefix) {
			keys = append(keys, key)
		}
	}
	sort.Strings(keys)
	return keys, nil
}

func (h *extHost) registerProvider(extensionName string, raw any, cfg *config.Config) error {
	name, p, warnings, ok := parseExtensionProvider(extensionName, raw)
	for _, w := range warnings {
		h.addWarning("%s", w)
	}
	if !ok {
		return nil
	}
	h.providersMu.Lock()
	defer h.providersMu.Unlock()
	if existing, exists := h.providers[name]; exists {
		_ = existing
		h.addWarning("extension %q: duplicate provider %q skipped", extensionName, name)
		return nil
	}
	if cfg != nil {
		if _, exists := cfg.Providers[name]; exists {
			h.addWarning("extension %q: provider %q conflicts with configured provider; skipped", extensionName, name)
			return nil
		}
		cfg.ProvidersMap()[name] = p
	}
	if h.providers == nil {
		h.providers = map[string]config.Provider{}
	}
	if h.providerOwners == nil {
		h.providerOwners = map[string]string{}
	}
	h.providers[name] = p
	h.providerOwners[name] = extensionName
	return nil
}

func (h *extHost) providerRegisterDynamic(extensionName string, spec map[string]any) error {
	name, p, warnings, ok := parseExtensionProvider(extensionName, spec)
	if !ok {
		if len(warnings) > 0 {
			return errors.New(strings.Join(warnings, "; "))
		}
		return errors.New("invalid provider spec")
	}
	if len(warnings) > 0 {
		return errors.New(strings.Join(warnings, "; "))
	}
	cfg, _ := h.loadConfig()
	if _, exists := cfg.Providers[name]; exists {
		return fmt.Errorf("provider %q conflicts with configured provider", name)
	}
	h.providersMu.Lock()
	defer h.providersMu.Unlock()
	if h.providers == nil {
		h.providers = map[string]config.Provider{}
	}
	if h.providerOwners == nil {
		h.providerOwners = map[string]string{}
	}
	if owner, exists := h.providerOwners[name]; exists && owner != extensionName {
		return fmt.Errorf("provider %q is registered by another extension", name)
	}
	h.providers[name] = p
	h.providerOwners[name] = extensionName
	return nil
}

func (h *extHost) providerRemoveDynamic(extensionName, name string) error {
	name = strings.TrimSpace(name)
	if name == "" {
		return errors.New("name is required")
	}
	h.providersMu.Lock()
	defer h.providersMu.Unlock()
	owner, exists := h.providerOwners[name]
	if !exists || owner != extensionName {
		return fmt.Errorf("provider %q is not registered by this extension", name)
	}
	delete(h.providers, name)
	delete(h.providerOwners, name)
	return nil
}

func (h *extHost) authDir() string {
	if cfg, err := h.loadConfig(); err == nil {
		if dir := strings.TrimSpace(cfg.EffectiveAgentDir()); dir != "" {
			return dir
		}
	}
	return config.DefaultDir()
}

func (h *extHost) authSet(provider, typ, secret string) error {
	return config.SaveAuthEntry(h.authDir(), provider, typ, secret)
}

func (h *extHost) authStatus(provider string) (map[string]any, error) {
	row, ok, err := config.GetAuthStatus(h.authDir(), provider)
	if err != nil {
		return nil, err
	}
	out := map[string]any{"provider": provider, "stored": false}
	if ok {
		out["stored"] = row.Present
		out["type"] = row.Type
	}
	return out, nil
}

func (h *extHost) authDelete(provider string) error {
	return config.DeleteAPIKey(h.authDir(), provider)
}

func (h *extHost) registerRenderer(extensionName string, raw any, rt extToolRuntime) {
	name, kind, desc, ok, warning := parseExtensionRenderer(raw)
	if warning != "" {
		h.addWarning("%s", warning)
	}
	if !ok {
		return
	}
	h.renderersMu.Lock()
	for _, existing := range h.renderers {
		if existing.Kind == kind && existing.Name == name {
			h.renderersMu.Unlock()
			h.addWarning("extension %q: duplicate %s renderer %q skipped", extensionName, kind, name)
			return
		}
	}
	spec := extRendererSpec{
		Kind: kind, Name: name, Description: desc, Extension: extensionName,
		Invoke: func(ctx context.Context, input any) (any, error) {
			if rt == nil {
				return nil, errors.New("renderer unavailable")
			}
			callCtx, cancel := context.WithTimeout(ctx, h.timeout)
			defer cancel()
			rawOut, err := rt.Invoke(callCtx, "renderer:"+kind+":"+name, map[string]any{"kind": kind, "name": name, "input": input})
			if err != nil {
				return nil, err
			}
			var s string
			if json.Unmarshal(rawOut, &s) == nil {
				return s, nil
			}
			var v any
			if json.Unmarshal(rawOut, &v) == nil {
				return v, nil
			}
			return string(rawOut), nil
		},
	}
	h.renderers = append(h.renderers, spec)
	h.renderersMu.Unlock()
	if host, ok := h.ui.(interface {
		RegisterRenderer(kind, name, description string, fn func(context.Context, any) (string, error)) error
	}); ok {
		cb := func(ctx context.Context, input any) (string, error) {
			out, err := spec.Invoke(ctx, input)
			if err != nil {
				return "", err
			}
			if kind == "message" && name == "assistant_markdown" {
				if text, ok := out.(string); ok {
					return text, nil
				}
				return "", errors.New("renderer: expected Markdown string")
			}
			switch v := out.(type) {
			case string:
				return v, nil
			default:
				data, jerr := json.Marshal(v)
				if jerr != nil {
					return "", jerr
				}
				return string(data), nil
			}
		}
		if err := host.RegisterRenderer(kind, name, desc, cb); err != nil {
			h.addWarning("extension %q: %s renderer %q skipped: %v", extensionName, kind, name, err)
		}
	}
}

func parseExtensionRenderer(raw any) (name, kind, desc string, ok bool, warning string) {
	m, isMap := raw.(map[string]any)
	if !isMap {
		if s, isStr := raw.(string); isStr && strings.TrimSpace(s) != "" {
			parts := strings.SplitN(strings.TrimSpace(s), ":", 2)
			if len(parts) == 2 {
				kind, name = normalizeRendererKind(parts[0]), strings.TrimSpace(parts[1])
			} else {
				kind, name = "message", strings.TrimPrefix(strings.TrimSpace(s), "/")
			}
		} else {
			return "", "", "", false, "extension renderer entry must be a name, map or kind:name"
		}
	} else {
		name, _ = m["name"].(string)
		name = strings.TrimPrefix(strings.TrimSpace(name), "/")
		kindRaw, _ := m["kind"].(string)
		if strings.TrimSpace(kindRaw) == "" {
			switch {
			case m["renderer"] != nil:
				kindRaw = fmt.Sprint(m["renderer"])
			case m["message"] != nil:
				kindRaw = "message"
			case m["entry"] != nil:
				kindRaw = "entry"
			case m["tool"] != nil:
				kindRaw = "tool"
			default:
				kindRaw = "message"
			}
		}
		kind = normalizeRendererKind(kindRaw)
		desc, _ = m["description"].(string)
	}
	if name == "" {
		return "", "", "", false, "extension renderer missing name"
	}
	if kind == "" {
		return "", "", "", false, fmt.Sprintf("extension renderer %q has unknown kind", name)
	}
	return name, kind, strings.TrimSpace(desc), true, ""
}

func normalizeRendererKind(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "message", "message_renderer", "messagerenderer":
		return "message"
	case "entry", "entry_renderer", "entryrenderer":
		return "entry"
	case "tool", "tool_renderer", "toolrenderer":
		return "tool"
	default:
		return ""
	}
}

func parseExtensionProvider(extensionName string, raw any) (string, config.Provider, []string, bool) {
	var warnings []string
	m, ok := raw.(map[string]any)
	if !ok {
		if s, isStr := raw.(string); isStr && strings.TrimSpace(s) != "" {
			m = map[string]any{"name": strings.TrimSpace(s)}
		} else {
			return "", config.Provider{}, []string{fmt.Sprintf("extension %q: provider entry must be a map", extensionName)}, false
		}
	}
	name := strings.TrimSpace(fmt.Sprint(m["name"]))
	if name == "" || name == "<nil>" {
		warnings = append(warnings, fmt.Sprintf("extension %q: provider missing name skipped", extensionName))
		return "", config.Provider{}, warnings, false
	}
	if strings.ContainsAny(name, "/ \t\r\n") {
		warnings = append(warnings, fmt.Sprintf("extension %q: invalid provider name %q skipped", extensionName, name))
		return "", config.Provider{}, warnings, false
	}
	allowed := map[string]bool{
		"name": true, "api": true, "base-url": true, "baseUrl": true, "baseURL": true,
		"api-key-env": true, "apiKeyEnv": true, "auth-ref": true, "authRef": true,
		"proxy": true, "headers": true, "models": true,
	}
	for k := range m {
		if !allowed[k] {
			warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: unknown key %q ignored", extensionName, name, k))
		}
	}
	rawAPI := firstString(m, "api")
	if rawAPI == "" {
		warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: api is required skipped", extensionName, name))
		return "", config.Provider{}, warnings, false
	}
	api, ok := llm.NormalizeAPI(rawAPI)
	if !ok {
		warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: unsupported api %q skipped", extensionName, name, rawAPI))
		return "", config.Provider{}, warnings, false
	}
	p := config.Provider{
		API:       api,
		BaseURL:   firstString(m, "base-url", "baseUrl", "baseURL"),
		APIKeyEnv: firstString(m, "api-key-env", "apiKeyEnv"),
		AuthRef:   firstString(m, "auth-ref", "authRef"),
		Proxy:     firstString(m, "proxy"),
	}
	if raw := strings.TrimSpace(p.BaseURL); raw != "" {
		u, err := url.Parse(raw)
		if err != nil || u.Scheme == "" || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
			warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: invalid base-url skipped", extensionName, name))
			return "", config.Provider{}, warnings, false
		}
	}
	if raw := strings.TrimSpace(p.Proxy); raw != "" {
		if _, err := proxy.Parse(raw); err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: invalid proxy skipped", extensionName, name))
			return "", config.Provider{}, warnings, false
		}
	}
	p.Headers = parseStringHeaders(m["headers"])
	p.Models = map[string]config.Model{}
	switch models := m["models"].(type) {
	case nil:
		warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: models missing; provider has no models", extensionName, name))
	case []any:
		for _, item := range models {
			id := strings.TrimSpace(fmt.Sprint(item))
			if id == "" || id == "<nil>" {
				continue
			}
			p.Models[id] = config.Model{}
		}
	case []string:
		for _, id := range models {
			if id = strings.TrimSpace(id); id != "" {
				p.Models[id] = config.Model{}
			}
		}
	case map[string]any:
		for id, value := range models {
			id = strings.TrimSpace(id)
			if id == "" {
				continue
			}
			var model config.Model
			switch mv := value.(type) {
			case nil:
			case map[string]any:
				data, err := json.Marshal(mv)
				if err == nil {
					if err := json.Unmarshal(data, &model); err != nil {
						warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: model %q invalid metadata ignored: %v", extensionName, name, id, err))
						model = config.Model{}
					}
				}
			default:
				warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: model %q metadata must be a map", extensionName, name, id))
			}
			p.Models[id] = model
		}
	default:
		warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: models must be a list or map skipped", extensionName, name))
		return "", config.Provider{}, warnings, false
	}
	if len(p.Models) == 0 {
		warnings = append(warnings, fmt.Sprintf("extension %q: provider %q: no models declared skipped", extensionName, name))
		return "", config.Provider{}, warnings, false
	}
	return name, p, warnings, true
}

func optString(m map[string]any, key string) string {
	if m == nil {
		return ""
	}
	v, ok := m[key]
	if !ok || v == nil {
		return ""
	}
	s, ok := v.(string)
	if !ok {
		return ""
	}
	return strings.TrimSpace(s)
}

func firstString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		if v, ok := m[k]; ok && v != nil {
			if s, ok := v.(string); ok {
				if s = strings.TrimSpace(s); s != "" {
					return s
				}
			}
		}
	}
	return ""
}

func parseStringHeaders(raw any) map[string]string {
	if raw == nil {
		return nil
	}
	out := map[string]string{}
	switch hv := raw.(type) {
	case map[string]any:
		for k, v := range hv {
			if k = strings.TrimSpace(k); k != "" && v != nil {
				out[k] = fmt.Sprint(v)
			}
		}
	case map[string]string:
		for k, v := range hv {
			if k = strings.TrimSpace(k); k != "" {
				out[k] = v
			}
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}

func parseIP(host string) net.IP {
	return net.ParseIP(strings.Trim(host, "[]"))
}

// EOF: "ext_host.go"
