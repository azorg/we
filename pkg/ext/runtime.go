// File: "runtime.go"

package ext

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"time"
)

// Registration is the normalized register response from a process extension.
type Registration struct {
	// Tools are tool definitions advertised by the extension.
	Tools []any `json:"tools,omitempty"`

	// Commands are command definitions advertised by the extension.
	Commands []any `json:"commands,omitempty"`

	// Hooks are hook names advertised by the extension.
	Hooks []any `json:"hooks,omitempty"`

	// Shortcuts are shortcut registrations advertised by the extension.
	Shortcuts []any `json:"shortcuts,omitempty"`

	// Flags are long-flag registrations advertised by the extension.
	Flags []any `json:"flags,omitempty"`
}

// RuntimeClient is a JSON-RPC 2.0 stdio client for process extensions
// (Go and Python runtimes per SPEC-D 5.9). Every call is line-delimited JSON.
type RuntimeClient struct {
	cmd     *exec.Cmd
	stdin   io.WriteCloser
	stdout  *bufio.Reader
	timeout time.Duration
	dir     string

	mu     sync.Mutex
	nextID int
	closed bool
}

type runtimeRequest struct {
	JSONRPC string `json:"jsonrpc"`
	ID      int    `json:"id,omitempty"`
	Method  string `json:"method"`
	Params  any    `json:"params,omitempty"`
}

type runtimeResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  json.RawMessage `json:"result"`
	Error   *struct {
		Code    int    `json:"code"`
		Message string `json:"message"`
	} `json:"error"`
	Method string `json:"method"`
}

// RuntimeUnavailableError reports a missing or unsupported runtime.
type RuntimeUnavailableError struct {
	Runtime string
	Reason  string
}

func (e *RuntimeUnavailableError) Error() string {
	return fmt.Sprintf("runtime unavailable: %s (%s)", e.Runtime, e.Reason)
}

// StartRuntime validates and launches a Go or Python process extension.
//
// Go extensions must provide an executable entry (a built binary, not a .go
// source file); Python extensions run with the system python3. Lua and other
// runtimes return a RuntimeUnavailableError. No permissions are granted
// implicitly: permissions remain deny-by-default and callers must enforce
// the declared manifest permissions before invoking the process.
func StartRuntime(dir string, m Manifest) (*RuntimeClient, error) {
	if ds := Validate(m); len(ds) > 0 {
		return nil, fmt.Errorf("ext: invalid manifest: %s: %s", ds[0].Field, ds[0].Message)
	}
	if strings.TrimSpace(m.Entry) == "" {
		return nil, errors.New("ext: runtime entry is required")
	}
	entry := filepath.Join(dir, filepath.FromSlash(m.Entry))
	info, err := os.Stat(entry)
	if err != nil || info.IsDir() {
		return nil, fmt.Errorf("ext: entry not found: %s", m.Entry)
	}
	runtimeName := strings.ToLower(strings.TrimSpace(m.Runtime))
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, err
	}
	absEntry := filepath.Join(absDir, filepath.FromSlash(m.Entry))
	var execName string
	var execArgs []string
	switch runtimeName {
	case "go":
		if info.Mode()&0o111 == 0 {
			// Go scaffolds keep entry: main.go; once built with
			// `go build -o main main.go` the sibling executable is used.
			fallback := filepath.Join(absDir, "main")
			if strings.HasSuffix(strings.ToLower(m.Entry), ".go") {
				if finfo, ferr := os.Stat(fallback); ferr == nil && !finfo.IsDir() && finfo.Mode()&0o111 != 0 {
					absEntry = fallback
					info = finfo
				}
			}
			if info.Mode()&0o111 == 0 {
				return nil, fmt.Errorf("ext: go runtime entry is not executable: %s (build the extension binary first, e.g. go build -o main main.go)", m.Entry)
			}
		}
		execName = absEntry
	case "python":
		py, err := exec.LookPath("python3")
		if err != nil {
			return nil, &RuntimeUnavailableError{Runtime: "python", Reason: "python3 not found in PATH"}
		}
		execName = py
		execArgs = []string{absEntry}
	case "lua":
		return nil, &RuntimeUnavailableError{Runtime: "lua", Reason: "in-process lua runtime not enabled in this build"}
	default:
		return nil, &RuntimeUnavailableError{Runtime: runtimeName, Reason: "not a process runtime"}
	}
	var cmd *exec.Cmd
	if runtime.GOOS != "linux" {
		return nil, &RuntimeUnavailableError{Runtime: runtimeName, Reason: "extension process sandbox requires Linux bubblewrap (D-36)"}
	}
	bwrap, err := findBwrap()
	if err != nil {
		return nil, &RuntimeUnavailableError{Runtime: runtimeName, Reason: "no OS sandbox (bubblewrap) available: " + err.Error()}
	}
	args := extensionSandboxArgs(absDir, m, execName, execArgs)
	cmd = exec.Command(bwrap, args...)
	cmd.Dir = absDir
	cmd.Env = runtimeEnvWithSecrets(m)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		_ = stdin.Close()
		return nil, err
	}
	// Extension diagnostics must not leak into protocol stdout.
	cmd.Stderr = io.Discard
	if err := cmd.Start(); err != nil {
		return nil, fmt.Errorf("ext: start runtime: %w", err)
	}
	return &RuntimeClient{
		cmd: cmd, stdin: stdin, stdout: bufio.NewReaderSize(stdout, DefaultScannerInitialBytes),
		timeout: DefaultProcessTimeout, dir: dir,
	}, nil
}

func findBwrap() (string, error) {
	if path := os.Getenv("WE_BWRAP"); path != "" {
		if info, err := os.Stat(path); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return path, nil
		}
	}
	for _, p := range []string{"/usr/bin/bwrap", "/bin/bwrap"} {
		if info, err := os.Stat(p); err == nil && !info.IsDir() && info.Mode()&0o111 != 0 {
			return p, nil
		}
	}
	path, err := exec.LookPath("bwrap")
	if err != nil {
		return "", errors.New("bwrap not found in PATH")
	}
	return path, nil
}

func runtimeEnvWithSecrets(m Manifest) []string {
	env := sanitizedRuntimeEnv()
	v, ok := m.Permissions["secrets"]
	if !ok || v == nil {
		return env
	}
	var names []string
	switch x := v.(type) {
	case string:
		names = []string{x}
	case []any:
		for _, item := range x {
			names = append(names, fmt.Sprint(item))
		}
	case []string:
		names = append(names, x...)
	}
	for _, name := range names {
		name = strings.TrimSpace(name)
		if name == "" {
			continue
		}
		if val, ok := os.LookupEnv(name); ok {
			env = append(env, name+"="+val)
		}
	}
	return env
}

func sanitizedRuntimeEnv() []string {
	path := os.Getenv("PATH")
	if path == "" {
		path = "/usr/local/bin:/usr/bin:/bin"
	}
	return []string{
		"PATH=" + path,
		"HOME=/tmp/we-home",
		"TMPDIR=/tmp",
		"LANG=C.UTF-8",
		"WE_EXTENSION_SANDBOX=1",
	}
}

func extensionSandboxArgs(absDir string, m Manifest, execName string, execArgs []string) []string {
	args := []string{
		"--unshare-all", "--die-with-parent",
		"--ro-bind", "/", "/",
		"--dev", "/dev", "--proc", "/proc", "--tmpfs", "/tmp",
		"--dir", "/tmp/we-home",
		"--setenv", "HOME", "/tmp/we-home",
		"--setenv", "TMPDIR", "/tmp",
		"--ro-bind", absDir, absDir,
		"--chdir", absDir,
	}
	if permissionPresent(m.Permissions, "net") {
		args = append(args, "--share-net")
	}
	// Mask known host credentials and the agent store while keeping the
	// extension directory readable above.
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		for _, rel := range []string{".ssh", ".aws", ".gnupg", ".kube", ".config/gcloud"} {
			p := filepath.Join(home, rel)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				args = append(args, "--tmpfs", p)
			}
		}
	}
	if agent := os.Getenv("WE_AGENT_DIR"); agent != "" {
		for _, name := range []string{"auth.yaml", "auth.json", "permissions.yaml", "permissions.json", "trust.yaml", "trust.json", "extensions.yaml", "extensions.json", "config.yaml", "config.json", "models.yaml", "models.json"} {
			p := filepath.Join(agent, name)
			if info, err := os.Stat(p); err == nil && !info.IsDir() {
				args = append(args, "--ro-bind", "/dev/null", p)
			}
		}
		for _, name := range []string{"sessions"} {
			p := filepath.Join(agent, name)
			if info, err := os.Stat(p); err == nil && info.IsDir() {
				args = append(args, "--tmpfs", p)
			}
		}
	}
	args = append(args, "--", execName)
	args = append(args, execArgs...)
	return args
}

func permissionPresent(perms map[string]any, name string) bool {
	v, ok := perms[name]
	if !ok || v == nil {
		return false
	}
	switch x := v.(type) {
	case bool:
		return x
	case string:
		return strings.TrimSpace(x) != ""
	case []any:
		return len(x) > 0
	case []string:
		return len(x) > 0
	case map[string]any:
		return len(x) > 0
	default:
		return true
	}
}

// File returns the extension directory associated with the client.
func (c *RuntimeClient) File() string { return c.dir }

// Close terminates the extension process and closes pipes.
func (c *RuntimeClient) Close() error {
	c.mu.Lock()
	if c.closed {
		c.mu.Unlock()
		return nil
	}
	c.closed = true
	_ = c.stdin.Close()
	c.mu.Unlock()
	done := make(chan error, 1)
	go func() { done <- c.cmd.Wait() }()
	select {
	case err := <-done:
		return err
	case <-time.After(DefaultCloseTimeout):
		_ = c.cmd.Process.Kill()
		<-done
		return nil
	}
}

func (c *RuntimeClient) write(req runtimeRequest) error {
	data, err := json.Marshal(req)
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("ext: runtime client closed")
	}
	_, err = c.stdin.Write(data)
	return err
}

func (c *RuntimeClient) readLine(ctx context.Context) ([]byte, error) {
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
		timeout = DefaultProcessTimeout
	}
	select {
	case <-ctx.Done():
		return nil, ctx.Err()
	case <-time.After(timeout):
		return nil, errors.New("ext: timeout waiting for runtime response")
	case res := <-ch:
		return res.data, res.err
	}
}

func (c *RuntimeClient) call(ctx context.Context, method string, params any, out any) error {
	c.mu.Lock()
	c.nextID++
	id := c.nextID
	c.mu.Unlock()
	req := runtimeRequest{JSONRPC: "2.0", ID: id, Method: method, Params: params}
	if err := c.write(req); err != nil {
		return fmt.Errorf("ext: write %s: %w", method, err)
	}
	for {
		line, err := c.readLine(ctx)
		if err != nil {
			return fmt.Errorf("ext: read %s: %w", method, err)
		}
		line = []byte(strings.TrimSpace(string(line)))
		if len(line) == 0 {
			continue
		}
		var resp runtimeResponse
		if err := json.Unmarshal(line, &resp); err != nil {
			return fmt.Errorf("ext: decode response: %w", err)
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
			return fmt.Errorf("ext: runtime error %d: %s", resp.Error.Code, resp.Error.Message)
		}
		if out != nil && len(resp.Result) > 0 {
			if err := json.Unmarshal(resp.Result, out); err != nil {
				return fmt.Errorf("ext: decode result: %w", err)
			}
		}
		return nil
	}
}

// Initialize performs the initialize handshake with manifest and permissions.
func (c *RuntimeClient) Initialize(ctx context.Context) (map[string]any, error) {
	var out map[string]any
	params := map[string]any{
		"manifest":    c.manifestParams(),
		"permissions": nil,
	}
	if err := c.call(ctx, "initialize", params, &out); err != nil {
		return nil, err
	}
	return out, nil
}

func (c *RuntimeClient) manifestParams() map[string]any {
	// Re-read the manifest to keep Initialize independent from callers.
	if m, err := LoadManifest(ManifestPath(c.dir)); err == nil {
		return map[string]any{
			"name": m.Name, "version": m.Version, "api_version": m.APIVersion,
			"runtime": m.Runtime, "permissions": m.Permissions, "provides": m.Provides,
		}
	}
	return nil
}

// Register calls register and returns advertised tools/commands/hooks.
func (c *RuntimeClient) Register(ctx context.Context) (Registration, error) {
	var reg Registration
	if err := c.call(ctx, "register", map[string]any{}, &reg); err != nil {
		return Registration{}, err
	}
	return reg, nil
}

// Invoke calls one registered tool/command by name with arguments.
func (c *RuntimeClient) Invoke(ctx context.Context, name string, args map[string]any) (json.RawMessage, error) {
	if strings.TrimSpace(name) == "" {
		return nil, errors.New("ext: invoke name is required")
	}
	if args == nil {
		args = map[string]any{}
	}
	var out json.RawMessage
	if err := c.call(ctx, "invoke", map[string]any{"name": name, "arguments": args}, &out); err != nil {
		return nil, err
	}
	return out, nil
}

// Event sends a lifecycle notification event to the extension.
func (c *RuntimeClient) Event(ctx context.Context, name string, payload any) error {
	if strings.TrimSpace(name) == "" {
		return errors.New("ext: event name is required")
	}
	params := map[string]any{"event": name, "payload": payload}
	// Notifications have no id; still write through the same lock path.
	data, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "method": "event", "params": params})
	if err != nil {
		return err
	}
	data = append(data, '\n')
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.closed {
		return errors.New("ext: runtime client closed")
	}
	_, err = c.stdin.Write(data)
	return err
}

// Shutdown calls shutdown, closes the process, and waits for exit.
func (c *RuntimeClient) Shutdown(ctx context.Context) error {
	err := c.call(ctx, "shutdown", map[string]any{}, nil)
	closeErr := c.Close()
	if err != nil {
		return err
	}
	return closeErr
}

// EOF: "runtime.go"
