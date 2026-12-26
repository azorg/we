// File: "client.go"

package mcp

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/version"
)

// StdioClient is a minimal MCP client over line-delimited JSON-RPC 2.0 stdio.
type StdioClient struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	timeout time.Duration

	mu     sync.Mutex
	nextID int
	closed bool
}

type rpcRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *rpcError       `json:"error"`
	Method  string          `json:"method"`
}

var _ Client = (*StdioClient)(nil)

// StartClient launches a stdio or HTTP MCP client based on the server entry.
func StartClient(server Server) (Client, error) {
	if strings.TrimSpace(server.URL) != "" {
		client, err := StartHTTP(server)
		if err != nil {
			return nil, err
		}
		return client, nil
	}
	client, err := StartStdio(server)
	if err != nil {
		return nil, err
	}
	return client, nil
}

// StartStdio launches a configured stdio MCP server.
func StartStdio(server Server) (*StdioClient, error) {
	if strings.TrimSpace(server.Command) == "" {
		return nil, errors.New("mcp: stdio server requires command")
	}
	// #nosec G204 -- MCP stdio server command comes from trusted config and runs without a shell
	cmd := exec.CommandContext(context.Background(), ResolveCommand(server.Command), server.Args...)
	if server.Cwd != "" {
		cmd.Dir = server.Cwd
	}
	env := append([]string(nil), os.Environ()...)
	for k, v := range server.Env {
		env = append(env, k+"="+v)
	}
	cmd.Env = env
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	// MCP diagnostics may go to stderr; do not leak into protocol stdout.
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("mcp: start %s: %w", server.Command, err)
	}
	return &StdioClient{
		cmd: cmd, stdin: stdin, stdout: bufio.NewReaderSize(stdout, bufioReaderBytes), timeout: DefaultTimeout,
	}, nil
}

// Close shuts down the server process and closes pipes.
func (c *StdioClient) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	_ = c.stdin.Close()
	c.mu.Unlock()
	done := make(chan struct{}, 1)
	var waitErr error
	go func() {
		waitErr = c.cmd.Wait()
		done <- struct{}{}
	}()
	select {
	case <-done:
		return waitErr
	case <-time.After(DefaultCloseTimeout):
		_ = c.cmd.Process.Kill()
		<-done
		return nil
	}
}

func (c *StdioClient) writeRequest(req rpcRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("mcp: client closed")
	}
	_, err = c.stdin.Write(data)
	return err
}

func (c *StdioClient) readLine(ctx context.Context) ([]byte, error) {
	type lineResult struct {
		data []byte
		err  error
	}
	ch := make(chan lineResult, 1)
	go func() {
		line, err := c.stdout.ReadBytes('\n')
		if err != nil && len(line) == 0 {
			ch <- lineResult{err: err}
			return
		}
		ch <- lineResult{data: line}
	}()
	timeout := c.timeout
	if timeout <= 0 {
		timeout = DefaultTimeout
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(timeout):
		return nil, fmt.Errorf("mcp: timeout waiting for server response")
	case res := <-ch:
		return res.data, res.err
	}
}

func (c *StdioClient) call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	req := rpcRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	if err := c.writeRequest(req); err != nil {
		return fmt.Errorf("mcp: write %s: %w", method, err)
	}
	for {
		line, err := c.readLine(ctx)
		if err != nil {
			return fmt.Errorf("mcp: read %s: %w", method, err)
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		var resp rpcResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			return fmt.Errorf("mcp: decode response: %w", err)
		}
		if resp.Method != "" && len(resp.ID) == 0 {
			continue // server notification
		}
		var gotID int
		if len(resp.ID) > 0 {
			_ = json.Unmarshal(resp.ID, &gotID)
		}
		if gotID != id {
			continue
		}
		if resp.Error != nil {
			return fmt.Errorf("mcp: server error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("mcp: decode result: %w", err)
			}
		}
		return nil
	}
}

// Initialize performs the MCP initialize handshake and returns server info.
func (c *StdioClient) Initialize(ctx context.Context) (ServerInfo, error) {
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
	_ = c.writeRequest(rpcRequest{JSONRPC: "2.0", Method: "notifications/initialized"})
	return info, nil
}

// ListTools calls tools/list.
func (c *StdioClient) ListTools(ctx context.Context) ([]Tool, error) {
	var result struct {
		Tools []Tool `json:"tools"`
	}
	if err := c.call(ctx, "tools/list", map[string]any{}, &result); err != nil {
		return nil, err
	}
	return result.Tools, nil
}

// CallTool calls tools/call with arguments.
func (c *StdioClient) CallTool(ctx context.Context, name string, args map[string]any) (CallResult, error) {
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

// EOF: "client.go"
