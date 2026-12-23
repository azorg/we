// File: "http.go"

package mcp

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/azorg/we/version"
)

// HTTPClient is a Streamable HTTP MCP client using JSON-RPC 2.0 over POST
// with application/json or text/event-stream responses.
type HTTPClient struct {
	endpoint    string
	headers     map[string]string
	accessToken string
	http        *http.Client
	timeout     time.Duration
	mu          sync.Mutex
	nextID      int
	sessionID   string
	closed      bool
}

// drainBody discards up to maxHTTPErrorDrainBytes of an unused response body
// so the connection can be reused. The drain is best-effort: the caller
// returns the status error or nil result regardless of a read failure.
func drainBody(body io.Reader) {
	if _, err := io.Copy(io.Discard, io.LimitReader(body, maxHTTPErrorDrainBytes)); err != nil {
		return
	}
}

// StartHTTP creates an HTTP MCP client for server.
func StartHTTP(server Server) (*HTTPClient, error) {
	return startHTTPWithTimeout(server, DefaultTimeout)
}

// startHTTPWithTimeout creates an HTTP MCP client with an explicit header/idle
// budget (tests use a short value).
func startHTTPWithTimeout(server Server, timeout time.Duration) (*HTTPClient, error) {
	raw := strings.TrimSpace(server.URL)
	if raw == "" {
		return nil, errors.New("mcp: http server requires url")
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return nil, fmt.Errorf("mcp: invalid http url %q", raw)
	}
	headers := make(map[string]string, len(server.Headers))
	for k, v := range server.Headers {
		headers[k] = v
	}
	tr := http.DefaultTransport.(*http.Transport).Clone()
	if timeout > 0 {
		tr.ResponseHeaderTimeout = timeout
	}
	// No total client timeout: responses may be text/event-stream and stay
	// open longer than DefaultTimeout. The header phase is bounded by
	// ResponseHeaderTimeout; JSON bodies by a total timer and SSE streams by
	// an idle timeout (see do).
	return &HTTPClient{
		endpoint:    raw,
		headers:     headers,
		accessToken: strings.TrimSpace(server.AccessToken),
		http:        &http.Client{Transport: tr},
		timeout:     timeout,
	}, nil
}

// requestTimeout traps a timer that cancels the request context after the
// total response budget (JSON bodies) and records whether it fired.
type requestTimeout struct {
	timer *time.Timer
	fired atomic.Bool
}

func armRequestTimeout(timeout time.Duration, cancel context.CancelFunc) *requestTimeout {
	rt := &requestTimeout{}
	if timeout > 0 {
		rt.timer = time.AfterFunc(timeout, func() {
			rt.fired.Store(true)
			cancel()
		})
	}
	return rt
}

func (rt *requestTimeout) stop() {
	if rt != nil && rt.timer != nil {
		rt.timer.Stop()
	}
}

func (rt *requestTimeout) expired() bool {
	return rt != nil && rt.fired.Load()
}

// idleTimeoutReader cancels the request context when no bytes arrive within
// timeout, so a long SSE stream is never cut by a total timeout while a
// stalled stream fails fast.
type idleTimeoutReader struct {
	r       io.Reader
	timeout time.Duration
	cancel  context.CancelFunc
	timer   *time.Timer
	fired   atomic.Bool
}

func newIdleTimeoutReader(r io.Reader, timeout time.Duration, cancel context.CancelFunc) *idleTimeoutReader {
	it := &idleTimeoutReader{r: r, timeout: timeout, cancel: cancel}
	if timeout > 0 {
		it.timer = time.AfterFunc(timeout, func() {
			it.fired.Store(true)
			cancel()
		})
	}
	return it
}

func (it *idleTimeoutReader) Read(p []byte) (int, error) {
	n, err := it.r.Read(p)
	if it.timer != nil {
		it.timer.Reset(it.timeout)
	}
	if err != nil && it.fired.Load() {
		return n, fmt.Errorf("mcp: http stream idle timeout after %s", it.timeout)
	}
	return n, err
}

func (it *idleTimeoutReader) Close() {
	if it.timer != nil {
		it.timer.Stop()
	}
}

// Close marks the client closed. Streamable HTTP servers keep no local process.
func (c *HTTPClient) Close() error {
	c.mu.Lock()
	c.closed = true
	c.mu.Unlock()
	return nil
}

func (c *HTTPClient) do(ctx context.Context, payload any, wantID int, expectResponse bool) (json.RawMessage, error) {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil, errors.New("mcp: client closed")
	}
	session := c.sessionID
	c.mu.Unlock()
	data, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	reqCtx, cancelReq := context.WithCancel(ctx)
	defer cancelReq()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, c.endpoint, bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("Accept", "application/json, text/event-stream")
	req.Header.Set("MCP-Protocol-Version", protocolVersion)
	for k, v := range c.headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("Authorization") == "" && c.accessToken != "" {
		req.Header.Set("Authorization", "Bearer "+c.accessToken)
	}
	if session != "" {
		req.Header.Set("Mcp-Session-Id", session)
	}
	resp, err := c.http.Do(req)
	if err != nil {
		return nil, fmt.Errorf("mcp: http request: %w", err)
	}
	defer func() { _ = resp.Body.Close() }()
	if sid := strings.TrimSpace(resp.Header.Get("Mcp-Session-Id")); sid != "" {
		c.mu.Lock()
		if c.sessionID == "" {
			c.sessionID = sid
		}
		c.mu.Unlock()
	}
	if resp.StatusCode < httpStatusMin || resp.StatusCode >= httpStatusMax {
		drainBody(resp.Body)
		return nil, fmt.Errorf("mcp: http status %d", resp.StatusCode)
	}
	if !expectResponse {
		drainBody(resp.Body)
		return nil, nil
	}
	ctype := strings.ToLower(resp.Header.Get("Content-Type"))
	if strings.Contains(ctype, "text/event-stream") {
		idle := newIdleTimeoutReader(resp.Body, c.timeout, cancelReq)
		defer idle.Close()
		return readSSEResponse(idle, wantID)
	}
	guard := armRequestTimeout(c.timeout, cancelReq)
	defer guard.stop()
	body, err := io.ReadAll(io.LimitReader(resp.Body, maxHTTPBodyBytes))
	if err != nil {
		if guard.expired() {
			return nil, fmt.Errorf("mcp: http response timeout after %s", c.timeout)
		}
		return nil, err
	}
	if len(bytes.TrimSpace(body)) == 0 {
		return nil, errors.New("mcp: empty http response")
	}
	var rpc rpcResponse
	if err := json.Unmarshal(body, &rpc); err != nil {
		return nil, fmt.Errorf("mcp: decode response: %w", err)
	}
	return responseResult(rpc, wantID)
}

func responseResult(rpc rpcResponse, wantID int) (json.RawMessage, error) {
	var gotID int
	if len(rpc.ID) > 0 {
		_ = json.Unmarshal(rpc.ID, &gotID)
	}
	if gotID != wantID {
		return nil, fmt.Errorf("mcp: response id %d does not match request %d", gotID, wantID)
	}
	if rpc.Error != nil {
		return nil, fmt.Errorf("mcp: server error %d: %s", rpc.Error.Code, rpc.Error.Message)
	}
	return rpc.Result, nil
}

func readSSEResponse(r io.Reader, wantID int) (json.RawMessage, error) {
	sc := bufio.NewScanner(io.LimitReader(r, maxHTTPBodyBytes))
	sc.Buffer(make([]byte, 0, sseInitialBuffer), sseMaxBuffer)
	var dataLines []string
	flush := func() (json.RawMessage, bool, error) {
		if len(dataLines) == 0 {
			return nil, false, nil
		}
		payload := strings.Join(dataLines, "\n")
		dataLines = nil
		var rpc rpcResponse
		if err := json.Unmarshal([]byte(payload), &rpc); err != nil {
			return nil, false, fmt.Errorf("mcp: decode event: %w", err)
		}
		if rpc.Method != "" && len(rpc.ID) == 0 {
			return nil, false, nil // notification
		}
		res, err := responseResult(rpc, wantID)
		return res, err == nil, err
	}
	for sc.Scan() {
		line := strings.TrimRight(sc.Text(), "\r")
		if line == "" {
			res, ok, err := flush()
			if err != nil {
				return nil, err
			}
			if ok {
				return res, nil
			}
			continue
		}
		if strings.HasPrefix(line, "data:") {
			dataLines = append(dataLines, strings.TrimSpace(strings.TrimPrefix(line, "data:")))
		}
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	res, ok, err := flush()
	if err != nil {
		return nil, err
	}
	if ok {
		return res, nil
	}
	return nil, errors.New("mcp: no matching response in event stream")
}

func (c *HTTPClient) call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	req := rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	result, err := c.do(ctx, req, id, true)
	if err != nil {
		return fmt.Errorf("mcp: %s: %w", method, err)
	}
	if out != nil && len(result) > 0 {
		if err := json.Unmarshal(result, out); err != nil {
			return fmt.Errorf("mcp: decode %s result: %w", method, err)
		}
	}
	return nil
}

func (c *HTTPClient) notify(ctx context.Context, method string, params any) error {
	req := rpcRequest{JSONRPC: "2.0", Method: method, Params: params}
	if _, err := c.do(ctx, req, 0, false); err != nil {
		return fmt.Errorf("mcp: %s: %w", method, err)
	}
	return nil
}

// Initialize performs the MCP initialize handshake and returns server info.
func (c *HTTPClient) Initialize(ctx context.Context) (ServerInfo, error) {
	params := map[string]any{
		"protocolVersion": protocolVersion,
		"capabilities":    map[string]any{},
		"clientInfo": map[string]any{
			"name":    "we",
			"version": version.BuildInfo(),
		},
	}
	var result struct {
		ProtocolVersion string         `json:"protocolVersion"`
		ServerInfo      map[string]any `json:"serverInfo"`
	}
	if err := c.call(ctx, "initialize", params, &result); err != nil {
		return ServerInfo{}, err
	}
	info := ServerInfo{ProtocolVersion: result.ProtocolVersion}
	if result.ServerInfo != nil {
		info.ServerName, _ = result.ServerInfo["name"].(string)
		info.ServerVersion, _ = result.ServerInfo["version"].(string)
	}
	if err := c.notify(ctx, "notifications/initialized", nil); err != nil {
		return ServerInfo{}, err
	}
	return info, nil
}

// ListTools calls tools/list.
func (c *HTTPClient) ListTools(ctx context.Context) ([]Tool, error) {
	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := c.call(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

// CallTool calls tools/call with arguments.
func (c *HTTPClient) CallTool(ctx context.Context, name string, args map[string]any) (CallResult, error) {
	if strings.TrimSpace(name) == "" {
		return CallResult{}, errors.New("mcp: tool name is required")
	}
	if args == nil {
		args = map[string]any{}
	}
	var result CallResult
	if err := c.call(ctx, "tools/call", map[string]any{"name": name, "arguments": args}, &result); err != nil {
		return CallResult{}, err
	}
	return result, nil
}

// EOF: "http.go"
