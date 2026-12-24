// File: "mcp.go"

package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"runtime"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/mcp"
)

type mcpApp struct{}

func (mcpApp) Name() string { return "mcp" }
func (mcpApp) Description() string {
	return "manage MCP servers configuration (add/remove/list/enable/disable/expose)"
}

type stringList []string

func (s *stringList) String() string { return strings.Join(*s, ",") }
func (s *stringList) Set(v string) error {
	*s = append(*s, v)
	return nil
}

type mcpListEntry struct {
	Name       string   `json:"name"`
	Transport  string   `json:"transport"`
	Command    string   `json:"command,omitempty"`
	Args       []string `json:"args,omitempty"`
	URL        string   `json:"url,omitempty"`
	Cwd        string   `json:"cwd,omitempty"`
	Enabled    bool     `json:"enabled"`
	Exposure   string   `json:"exposure"`
	EnvKeys    []string `json:"env-keys,omitempty"`
	HeaderKeys []string `json:"header-keys,omitempty"`
}

// mcpTargetPath resolves the mcp.yaml file the --path, --scope and --project
// options address (W-REQ-15): an explicit path wins, then the project overlay
// of the workspace, then the user file.
func mcpTargetPath(path, scope, projectFlag string) string {
	ws := projectFlag
	if ws == "" {
		ws, _ = os.Getwd()
	}
	return config.MCPTargetPath("", path, scope, ws)
}

func (mcpApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "config mcp", args); handled {
		return code
	}
	if len(args) == 0 {
		outWriteln(streams.Stderr, "usage: we mcp <list|add|remove|enable|disable|expose|probe|call|login|logout> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "list":
		return runMCPList(streams, args[1:])
	case "add":
		return runMCPAdd(streams, args[1:])
	case "remove":
		return runMCPRemove(streams, args[1:])
	case "enable", "disable":
		return runMCPEnable(streams, sub, args[1:])
	case "expose":
		return runMCPExpose(streams, args[1:])
	case "probe":
		return runMCPProbe(streams, args[1:])
	case "call":
		return runMCPCall(streams, args[1:])
	case "login":
		return runMCPLogin(streams, args[1:])
	case "logout":
		return runMCPLogout(streams, args[1:])
	default:
		outWritef(streams.Stderr, "we mcp: unknown subcommand %q\n", sub)
		return 2
	}
}

func runMCPList(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, path string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path for project overlay")
	fs.StringVar(&scope, "scope", "", "configuration scope: global|project")
	fs.StringVar(&path, "path", "", "configuration file path")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp list: %v\n", err)
		return 2
	}
	if project == "" {
		project, _ = os.Getwd()
	}
	cfg, err := config.MCPConfig(loadDefaultConfig().EffectiveAgentDir(), path, scope, project)
	if err != nil {
		outWritef(streams.Stderr, "we mcp list: %v\n", err)
		return 1
	}
	names := cfg.Names()
	var entries []mcpListEntry
	for _, name := range names {
		s := cfg.Servers[name]
		transport := "stdio"
		if s.URL != "" {
			transport = "http"
		}
		exp := s.Exposure
		if exp == "" {
			exp = "direct"
		}
		envKeys := make([]string, 0, len(s.Env))
		for k := range s.Env {
			envKeys = append(envKeys, k)
		}
		sort.Strings(envKeys)
		headerKeys := make([]string, 0, len(s.Headers))
		for k := range s.Headers {
			headerKeys = append(headerKeys, k)
		}
		sort.Strings(headerKeys)
		entries = append(entries, mcpListEntry{
			Name: name, Transport: transport, Command: s.Command, Args: s.Args,
			URL: s.URL, Cwd: s.Cwd, Enabled: s.IsEnabled(), Exposure: exp,
			EnvKeys: envKeys, HeaderKeys: headerKeys,
		})
	}
	if asJSON {
		return writeJSON(streams, entries)
	}
	if len(entries) == 0 {
		outWriteln(streams.Stdout, "no MCP servers configured")
		return 0
	}
	for _, e := range entries {
		state := "enabled"
		if !e.Enabled {
			state = "disabled"
		}
		endpoint := e.Command
		if e.Transport == "http" {
			endpoint = e.URL
		}
		if len(e.Args) > 0 {
			endpoint += " " + strings.Join(e.Args, " ")
		}
		outWritef(streams.Stdout, "%s\t%s\t%s\t%s\t%s\n", e.Name, e.Transport, endpoint, state, e.Exposure)
	}
	return 0
}

func runMCPAdd(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp add", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var name, command, cwd, url, exposure, scope, project, path string
	var oauthClientID, oauthSecret, oauthMeta, oauthScope string
	var oauthPort int
	var argList, envList, headerList stringList
	var disabled bool
	fs.StringVar(&name, "name", "", "server name")
	fs.StringVar(&command, "command", "", "stdio executable")
	fs.Var(&argList, "arg", "stdio argument (repeatable)")
	fs.Var(&envList, "env", "environment variable KEY=VALUE (repeatable)")
	fs.StringVar(&cwd, "cwd", "", "stdio working directory")
	fs.StringVar(&url, "url", "", "HTTP/SSE endpoint")
	fs.Var(&headerList, "header", "HTTP header KEY=VALUE (repeatable)")
	fs.StringVar(&exposure, "exposure", "direct", "tool exposure: direct|codemode|deferred")
	fs.StringVar(&oauthClientID, "oauth-client-id", "", "OAuth client id (optional; dynamic registration when empty)")
	fs.StringVar(&oauthSecret, "oauth-client-secret", "", "OAuth client secret (optional)")
	fs.IntVar(&oauthPort, "oauth-callback-port", 0, "fixed OAuth callback port (0=free port)")
	fs.StringVar(&oauthMeta, "oauth-auth-server-metadata-url", "", "OAuth authorization server metadata URL")
	fs.StringVar(&oauthScope, "oauth-scope", "", "OAuth scope")
	fs.BoolVar(&disabled, "disabled", false, "create disabled")
	fs.StringVar(&scope, "scope", "global", "configuration scope: global|project")
	fs.StringVar(&project, "project", "", "workspace path for --scope project")
	fs.StringVar(&path, "path", "", "configuration file path")
	fs.StringVar(&name, "server", "", "server name (alias)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 2
	}
	if name == "" && len(fs.Args()) > 0 {
		name = fs.Args()[0]
	}
	env, err := parsePairs(envList)
	if err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 2
	}
	headers, err := parsePairs(headerList)
	if err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 2
	}
	srv := mcp.Server{Command: command, Args: argList, Env: env, Cwd: cwd, URL: url, Headers: headers, Exposure: strings.ToLower(strings.TrimSpace(exposure))}
	if oauthClientID != "" || oauthSecret != "" || oauthPort != 0 || oauthMeta != "" || oauthScope != "" {
		srv.OAuth = &mcp.OAuthConfig{ClientID: oauthClientID, ClientSecret: oauthSecret, CallbackPort: oauthPort, AuthServerMetadataURL: oauthMeta, Scope: oauthScope}
	}
	if disabled {
		f := false
		srv.Enabled = &f
	}
	if err := mcp.Validate(name, srv); err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 2
	}
	path = mcpTargetPath(path, scope, project)
	cfg, err := mcp.Load(path)
	if err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 1
	}
	cfg.Servers[name] = srv
	if err := mcp.Save(path, cfg); err != nil {
		outWritef(streams.Stderr, "we mcp add: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "mcp server added: %s (%s)\n", name, path)
	return 0
}

func loadMCPTarget(streams IO, cmd, name, filePath, scope, project string) (string, mcp.Config, int) {
	if strings.TrimSpace(name) == "" {
		outWritef(streams.Stderr, "%s: server name is required\n", cmd)
		return "", mcp.Config{}, 2
	}
	path := mcpTargetPath(filePath, scope, project)
	cfg, err := mcp.Load(path)
	if err != nil {
		outWritef(streams.Stderr, "%s: %v\n", cmd, err)
		return "", mcp.Config{}, 1
	}
	if _, ok := cfg.Servers[name]; !ok {
		outWritef(streams.Stderr, "%s: unknown server %q\n", cmd, name)
		return "", mcp.Config{}, 1
	}
	return path, cfg, 0
}

func mcpNameAndScope(fs *flag.FlagSet, args []string) (string, string, string, string) {
	var name, scope, project, path string
	fs.StringVar(&name, "name", "", "server name")
	fs.StringVar(&scope, "scope", "global", "configuration scope: global|project")
	fs.StringVar(&project, "project", "", "workspace path for --scope project")
	fs.StringVar(&path, "path", "", "configuration file path")
	if err := parseInterspersed(fs, args); err != nil {
		return "", "", "", err.Error()
	}
	if name == "" && len(fs.Args()) > 0 {
		name = fs.Args()[0]
	}
	return name, path, scope, project
}

func runMCPRemove(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp remove", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name, filePath, scope, project := mcpNameAndScope(fs, args)
	path, cfg, code := loadMCPTarget(streams, "we mcp remove", name, filePath, scope, project)
	if code != 0 {
		return code
	}
	delete(cfg.Servers, name)
	if err := mcp.Save(path, cfg); err != nil {
		outWritef(streams.Stderr, "we mcp remove: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "mcp server removed: %s\n", name)
	return 0
}

func runMCPEnable(streams IO, sub string, args []string) int {
	fs := flag.NewFlagSet("mcp "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name, filePath, scope, project := mcpNameAndScope(fs, args)
	path, cfg, code := loadMCPTarget(streams, "we mcp "+sub, name, filePath, scope, project)
	if code != 0 {
		return code
	}
	s := cfg.Servers[name]
	v := sub == "enable"
	s.Enabled = &v
	cfg.Servers[name] = s
	if err := mcp.Save(path, cfg); err != nil {
		outWritef(streams.Stderr, "we mcp %s: %v\n", sub, err)
		return 1
	}
	outWritef(streams.Stdout, "mcp server %s: %s\n", name, map[bool]string{true: "enabled", false: "disabled"}[v])
	return 0
}

func runMCPExpose(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp expose", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	name, filePath, scope, project := mcpNameAndScope(fs, args)
	rest := fs.Args()
	if name == "" || len(rest) < 2 {
		outWriteln(streams.Stderr, "we mcp expose: usage: we mcp expose <name> <direct|codemode|deferred>")
		return 2
	}
	exposure := strings.ToLower(strings.TrimSpace(rest[1]))
	path, cfg, code := loadMCPTarget(streams, "we mcp expose", name, filePath, scope, project)
	if code != 0 {
		return code
	}
	s := cfg.Servers[name]
	s.Exposure = exposure
	if err := mcp.Validate(name, s); err != nil {
		outWritef(streams.Stderr, "we mcp expose: %v\n", err)
		return 2
	}
	cfg.Servers[name] = s
	if err := mcp.Save(path, cfg); err != nil {
		outWritef(streams.Stderr, "we mcp expose: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "mcp server %s exposure: %s\n", name, exposure)
	return 0
}

func parsePairs(items []string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		if !ok || strings.TrimSpace(k) == "" {
			return nil, fmt.Errorf("expected KEY=VALUE, got %q", item)
		}
		out[strings.TrimSpace(k)] = v
	}
	return out, nil
}

func runMCPProbe(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp probe", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, path string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path for project overlay")
	fs.StringVar(&scope, "scope", "", "configuration scope: global|project")
	fs.StringVar(&path, "path", "", "configuration file path")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp probe: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we mcp probe: server name is required")
		return 2
	}
	name := rest[0]
	if project == "" {
		project, _ = os.Getwd()
	}
	cfg, err := config.MCPConfig(loadDefaultConfig().EffectiveAgentDir(), path, scope, project)
	if err != nil {
		outWritef(streams.Stderr, "we mcp probe: %v\n", err)
		return 1
	}
	cfg = attachMCPTokensFor(loadDefaultConfig().EffectiveAgentDir(), cfg)
	srv, ok := cfg.Servers[name]
	if !ok {
		outWritef(streams.Stderr, "we mcp probe: unknown server %q\n", name)
		return 1
	}
	if !srv.IsEnabled() {
		outWritef(streams.Stderr, "we mcp probe: server %q is disabled\n", name)
		return 1
	}
	c, err := mcp.StartClient(srv)
	if err != nil {
		outWritef(streams.Stderr, "we mcp probe: %v\n", err)
		return 1
	}
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), DefaultMCPCallTimeout)
	defer cancel()
	info, err := c.Initialize(ctx)
	if err != nil {
		outWritef(streams.Stderr, "we mcp probe: initialize: %v\n", err)
		return 1
	}
	tools, err := c.ListTools(ctx)
	if err != nil {
		outWritef(streams.Stderr, "we mcp probe: tools/list: %v\n", err)
		return 1
	}
	if asJSON {
		return writeJSON(streams, map[string]any{"server": name, "info": info, "tools": tools})
	}
	outWritef(streams.Stdout, "server: %s protocol=%s name=%s version=%s tools=%d\n",
		name, info.ProtocolVersion, info.ServerName, info.ServerVersion, len(tools))
	for _, t := range tools {
		outWritef(streams.Stdout, "  %s\t%s\n", t.Name, t.Description)
	}
	return 0
}

func runMCPCall(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp call", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, path string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path for project overlay")
	fs.StringVar(&scope, "scope", "", "configuration scope: global|project")
	fs.StringVar(&path, "path", "", "configuration file path")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp call: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		outWriteln(streams.Stderr, "we mcp call: usage: we mcp call <server> <tool> [json-args]")
		return 2
	}
	name, toolName := rest[0], rest[1]
	rawArgs := "{}"
	if len(rest) > 2 {
		rawArgs = strings.Join(rest[2:], " ")
	}
	argsMap := map[string]any{}
	if err := json.Unmarshal([]byte(rawArgs), &argsMap); err != nil {
		outWritef(streams.Stderr, "we mcp call: invalid json arguments: %v\n", err)
		return 2
	}
	if project == "" {
		project, _ = os.Getwd()
	}
	cfg, err := config.MCPConfig(loadDefaultConfig().EffectiveAgentDir(), path, scope, project)
	if err != nil {
		outWritef(streams.Stderr, "we mcp call: %v\n", err)
		return 1
	}
	cfg = attachMCPTokensFor(loadDefaultConfig().EffectiveAgentDir(), cfg)
	srv, ok := cfg.Servers[name]
	if !ok {
		outWritef(streams.Stderr, "we mcp call: unknown server %q\n", name)
		return 1
	}
	if !srv.IsEnabled() {
		outWritef(streams.Stderr, "we mcp call: server %q is disabled\n", name)
		return 1
	}
	c, err := mcp.StartClient(srv)
	if err != nil {
		outWritef(streams.Stderr, "we mcp call: %v\n", err)
		return 1
	}
	defer func() { _ = c.Close() }()
	ctx, cancel := context.WithTimeout(context.Background(), DefaultMCPCallTimeout)
	defer cancel()
	if _, err := c.Initialize(ctx); err != nil {
		outWritef(streams.Stderr, "we mcp call: initialize: %v\n", err)
		return 1
	}
	res, err := c.CallTool(ctx, toolName, argsMap)
	if err != nil {
		outWritef(streams.Stderr, "we mcp call: %v\n", err)
		return 1
	}
	if asJSON {
		return writeJSON(streams, res)
	}
	outWriteln(streams.Stdout, res.Text())
	if res.IsError {
		return 1
	}
	return 0
}

func openBrowserURL(raw string) error {
	if b := strings.TrimSpace(os.Getenv("BROWSER")); b != "" {
		parts := strings.Fields(b)
		if len(parts) > 0 {
			// #nosec G204 G702 -- explicit user-configured BROWSER command, no shell
			cmd := exec.CommandContext(context.Background(), parts[0], append(parts[1:], raw)...)
			return cmd.Run()
		}
	}
	var cmd *exec.Cmd
	switch runtime.GOOS {
	case "darwin":
		// #nosec G204 -- platform browser launcher with a validated URL
		cmd = exec.CommandContext(context.Background(), "open", raw)
	case "windows":
		// #nosec G204 -- platform browser launcher with a validated URL
		cmd = exec.CommandContext(context.Background(), "rundll32", "url.dll,FileProtocolHandler", raw)
	default:
		// #nosec G204 -- platform browser launcher with a validated URL
		cmd = exec.CommandContext(context.Background(), "xdg-open", raw)
	}
	return cmd.Run()
}

func runMCPLogin(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp login", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, path string
	var timeout int
	fs.StringVar(&project, "project", "", "workspace path for project overlay")
	fs.StringVar(&scope, "scope", "", "configuration scope: global|project")
	fs.StringVar(&path, "path", "", "configuration file path")
	fs.IntVar(&timeout, "timeout", int(DefaultOAuthTimeout/time.Second), "OAuth sign-in timeout in seconds")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp login: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we mcp login: server name is required")
		return 2
	}
	name := rest[0]
	if project == "" {
		project, _ = os.Getwd()
	}
	cfg, err := config.MCPConfig(loadDefaultConfig().EffectiveAgentDir(), path, scope, project)
	if err != nil {
		outWritef(streams.Stderr, "we mcp login: %v\n", err)
		return 1
	}
	srv, ok := cfg.Servers[name]
	if !ok {
		outWritef(streams.Stderr, "we mcp login: unknown server %q\n", name)
		return 1
	}
	if strings.TrimSpace(srv.URL) == "" {
		outWritef(streams.Stderr, "we mcp login: server %q uses stdio transport; OAuth requires an HTTP url\n", name)
		return 1
	}
	if srv.OAuth == nil {
		srv.OAuth = &mcp.OAuthConfig{}
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Duration(timeout)*time.Second)
	defer cancel()
	outWritef(streams.Stderr, "we mcp login: opening browser for %q (OAuth client credentials are generated/registered when absent)\n", name)
	tok, err := mcp.LoginOAuth(ctx, srv, mcp.OAuthLoginOptions{OpenURL: openBrowserURL, Timeout: time.Duration(timeout) * time.Second})
	if err != nil {
		outWritef(streams.Stderr, "we mcp login: %v\n", err)
		return 1
	}
	if err := config.SaveOAuthToken(loadDefaultConfig().EffectiveAgentDir(), "mcp:"+name, tok.AccessToken); err != nil {
		outWritef(streams.Stderr, "we mcp login: store token: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "mcp login: stored OAuth token for %s in auth store (0600; token not printed)\n", name)
	return 0
}

func runMCPLogout(streams IO, args []string) int {
	fs := flag.NewFlagSet("mcp logout", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, path string
	fs.StringVar(&project, "project", "", "workspace path for project overlay")
	fs.StringVar(&scope, "scope", "", "configuration scope: global|project")
	fs.StringVar(&path, "path", "", "configuration file path")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we mcp logout: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		outWriteln(streams.Stderr, "we mcp logout: server name is required")
		return 2
	}
	name := rest[0]
	_, ok, err := config.LoadOAuthToken(loadDefaultConfig().EffectiveAgentDir(), "mcp:"+name)
	if err != nil {
		outWritef(streams.Stderr, "we mcp logout: %v\n", err)
		return 1
	}
	if !ok {
		outWritef(streams.Stdout, "mcp logout: no stored OAuth tokens for %s (nothing to remove)\n", name)
		return 0
	}
	if err := config.DeleteAPIKey(loadDefaultConfig().EffectiveAgentDir(), "mcp:"+name); err != nil {
		outWritef(streams.Stderr, "we mcp logout: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "mcp logout: removed stored OAuth credentials for %s\n", name)
	return 0
}

// EOF: "mcp.go"
