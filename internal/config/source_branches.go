// File: "source_branches.go"

package config

import (
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/mcp"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/trust"
)

var mcpFieldKinds = map[string]string{
	"command": "string", "args": "list", "env": "map", "cwd": "string",
	"url": "string", "headers": "map", "enabled": "bool", "exposure": "enum",
	"oauth.client-id": "string", "oauth.client-secret": "secret",
	"oauth.callback-port": "int", "oauth.auth-server-metadata-url": "string",
	"oauth.scope": "string",
}

func parseMCPFieldPath(rest string) (server, field string, ok bool) {
	if !strings.HasPrefix(rest, "servers.") {
		return "", "", false
	}
	tail := strings.TrimPrefix(rest, "servers.")
	return matchKnownSuffix(tail, mcpFieldKinds)
}

// MCPTargetPath resolves the MCP configuration file addressed by the
// --path/--scope/--project options (W-REQ-15): an explicit path wins, then
// the project scope overlay (.we/mcp.yaml of the workspace), then the user
// file in dir.
func MCPTargetPath(dir, path, scope, workspace string) string {
	if strings.TrimSpace(path) != "" {
		return path
	}
	if strings.EqualFold(strings.TrimSpace(scope), "project") {
		return mcp.ProjectPath(workspace)
	}
	return mcp.GlobalPath(dir)
}

// MCPConfig loads the MCP configuration addressed by the --path/--scope/
// --project options (W-REQ-15): an explicit path or a scope selects one file;
// the default merges the user file with the project overlay.
func MCPConfig(dir, path, scope, workspace string) (mcp.Config, error) {
	switch {
	case strings.TrimSpace(path) != "":
		return mcp.Load(path)
	case strings.EqualFold(strings.TrimSpace(scope), "project"):
		return mcp.Load(mcp.ProjectPath(workspace))
	case strings.EqualFold(strings.TrimSpace(scope), "global"):
		return mcp.Load(mcp.GlobalPath(dir))
	default:
		return mcp.Effective(dir, workspace)
	}
}

// mcpPath returns the mcp.yaml file the source reads and writes: the
// Service.Path override (--path FILE or a resolved --scope project) wins over
// the user file in the agent directory (W-REQ-15).
func (s *MenuSource) mcpPath() string {
	return MCPTargetPath(s.dir(), s.service().Path, "", s.effectiveWorkspace())
}

func (s *MenuSource) mcpConfig() (mcp.Config, error) {
	return mcp.Load(s.mcpPath())
}

func (s *MenuSource) getMCP(rest string) (string, error) {
	if rest == "servers" {
		cfg, err := s.mcpConfig()
		if err != nil {
			return "", err
		}
		return strings.Join(cfg.Names(), ", "), nil
	}
	if server, field, ok := parseMCPFieldPath(rest); ok {
		cfg, err := s.mcpConfig()
		if err != nil {
			return "", err
		}
		srv, exists := cfg.Servers[server]
		if !exists {
			return "", fmt.Errorf("config: unknown mcp server %q", server)
		}
		return getMCPField(srv, field)
	}
	if strings.HasPrefix(rest, "servers.") {
		tail := strings.TrimPrefix(rest, "servers.")
		name := tail
		if idx := strings.Index(tail, ".oauth"); idx >= 0 {
			name = tail[:idx]
		}
		cfg, err := s.mcpConfig()
		if err != nil {
			return "", err
		}
		srv, exists := cfg.Servers[name]
		if !exists {
			return "", fmt.Errorf("config: unknown mcp server %q", name)
		}
		return mcpServerSummary(name, srv), nil
	}
	return "", fmt.Errorf("config: unknown mcp path %q", rest)
}

func getMCPField(srv mcp.Server, field string) (string, error) {
	switch field {
	case "command":
		return srv.Command, nil
	case "args":
		return strings.Join(srv.Args, ","), nil
	case "env", "headers", "oauth.client-secret":
		return "", nil
	case "cwd":
		return srv.Cwd, nil
	case "url":
		return srv.URL, nil
	case "enabled":
		return strconv.FormatBool(srv.IsEnabled()), nil
	case "exposure":
		if strings.TrimSpace(srv.Exposure) == "" {
			return "direct", nil
		}
		return srv.Exposure, nil
	case "oauth.client-id":
		if srv.OAuth == nil {
			return "", nil
		}
		return srv.OAuth.ClientID, nil
	case "oauth.callback-port":
		if srv.OAuth == nil {
			return "0", nil
		}
		return strconv.Itoa(srv.OAuth.CallbackPort), nil
	case "oauth.auth-server-metadata-url":
		if srv.OAuth == nil {
			return "", nil
		}
		return srv.OAuth.AuthServerMetadataURL, nil
	case "oauth.scope":
		if srv.OAuth == nil {
			return "", nil
		}
		return srv.OAuth.Scope, nil
	default:
		return "", fmt.Errorf("config: unknown mcp field %q", field)
	}
}

func mcpServerSummary(name string, srv mcp.Server) string {
	transport := "stdio"
	target := srv.Command
	if strings.TrimSpace(srv.URL) != "" {
		transport = "http"
		target = srv.URL
	}
	exposure := srv.Exposure
	if exposure == "" {
		exposure = "direct"
	}
	state := "enabled"
	if !srv.IsEnabled() {
		state = "disabled"
	}
	return fmt.Sprintf("%s transport=%s target=%s state=%s exposure=%s", name, transport, target, state, exposure)
}

func (s *MenuSource) setMCP(rest, value string) error {
	server, field, ok := parseMCPFieldPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable mcp path %q", rest)
	}
	value = strings.TrimSpace(value)
	cfg, err := s.mcpConfig()
	if err != nil {
		return err
	}
	srv, exists := cfg.Servers[server]
	if !exists {
		return fmt.Errorf("config: unknown mcp server %q", server)
	}
	if err := applyMCPField(&srv, field, value); err != nil {
		return err
	}
	if err := mcp.Validate(server, srv); err != nil {
		return err
	}
	cfg.Servers[server] = srv
	return mcp.Save(s.mcpPath(), cfg)
}

func applyMCPField(srv *mcp.Server, field, value string) error {
	switch field {
	case "command":
		srv.Command = value
	case "args":
		srv.Args = SplitList(value)
	case "env":
		m, err := parseStringMap(value)
		if err != nil {
			return err
		}
		srv.Env = m
	case "cwd":
		srv.Cwd = value
	case "url":
		srv.URL = value
	case "headers":
		m, err := parseStringMap(value)
		if err != nil {
			return err
		}
		srv.Headers = m
	case "enabled":
		b, err := ParseBool(field, value)
		if err != nil {
			return err
		}
		srv.Enabled = &b
	case "exposure":
		v, err := ParseEnum(field, value, []string{"direct", "codemode", "deferred"})
		if err != nil {
			return err
		}
		srv.Exposure = v
	case "oauth.client-id":
		ensureMCPOAuth(srv)
		srv.OAuth.ClientID = value
	case "oauth.client-secret":
		if value == "" {
			return errors.New("config: oauth.client-secret must be non-empty")
		}
		ensureMCPOAuth(srv)
		srv.OAuth.ClientSecret = value
	case "oauth.callback-port":
		n, err := ParseInt(field, value, 0, true)
		if err != nil {
			return err
		}
		ensureMCPOAuth(srv)
		srv.OAuth.CallbackPort = n
	case "oauth.auth-server-metadata-url":
		ensureMCPOAuth(srv)
		srv.OAuth.AuthServerMetadataURL = value
	case "oauth.scope":
		ensureMCPOAuth(srv)
		srv.OAuth.Scope = value
	default:
		return fmt.Errorf("config: unknown mcp field %q", field)
	}
	return nil
}

func ensureMCPOAuth(srv *mcp.Server) {
	if srv.OAuth == nil {
		srv.OAuth = &mcp.OAuthConfig{}
	}
}

func (s *MenuSource) unsetMCP(rest string) error {
	server, field, ok := parseMCPFieldPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable mcp path %q", rest)
	}
	cfg, err := s.mcpConfig()
	if err != nil {
		return err
	}
	srv, exists := cfg.Servers[server]
	if !exists {
		return fmt.Errorf("config: unknown mcp server %q", server)
	}
	switch field {
	case "command":
		srv.Command = ""
	case "args":
		srv.Args = nil
	case "env":
		srv.Env = nil
	case "cwd":
		srv.Cwd = ""
	case "url":
		srv.URL = ""
	case "headers":
		srv.Headers = nil
	case "enabled":
		srv.Enabled = nil
	case "exposure":
		srv.Exposure = ""
	case "oauth.client-id":
		if srv.OAuth != nil {
			srv.OAuth.ClientID = ""
		}
	case "oauth.client-secret":
		if srv.OAuth != nil {
			srv.OAuth.ClientSecret = ""
		}
	case "oauth.callback-port":
		if srv.OAuth != nil {
			srv.OAuth.CallbackPort = 0
		}
	case "oauth.auth-server-metadata-url":
		if srv.OAuth != nil {
			srv.OAuth.AuthServerMetadataURL = ""
		}
	case "oauth.scope":
		if srv.OAuth != nil {
			srv.OAuth.Scope = ""
		}
	default:
		return fmt.Errorf("config: unknown mcp field %q", field)
	}
	if srv.OAuth != nil && srv.OAuth.ClientID == "" && srv.OAuth.ClientSecret == "" &&
		srv.OAuth.CallbackPort == 0 && srv.OAuth.AuthServerMetadataURL == "" && srv.OAuth.Scope == "" {
		srv.OAuth = nil
	}
	if err := mcp.Validate(server, srv); err != nil {
		return err
	}
	cfg.Servers[server] = srv
	return mcp.Save(s.mcpPath(), cfg)
}

func (s *MenuSource) mcpChoices(rest string) ([]menu.Choice, error) {
	if rest == "servers" {
		cfg, err := s.mcpConfig()
		if err != nil {
			return nil, err
		}
		return choiceValues(cfg.Names()), nil
	}
	if _, field, ok := parseMCPFieldPath(rest); ok {
		switch field {
		case "exposure":
			return choiceValues([]string{"direct", "codemode", "deferred"}), nil
		case "enabled":
			return choiceValues([]string{"true", "false"}), nil
		}
	}
	return nil, nil
}

func (s *MenuSource) runMCPAction(op string, args []string) (string, error) {
	switch op {
	case "list":
		return s.mcpList(args)
	case "add", "edit":
		return s.mcpAddEdit(op, args)
	case "remove":
		return s.mcpRemove(args)
	default:
		return "", fmt.Errorf("config: unknown mcp operation %q", op)
	}
}

type mcpListRow struct {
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

func sortedMapKeys(m map[string]string) []string {
	out := make([]string, 0, len(m))
	for k := range m {
		out = append(out, k)
	}
	sort.Strings(out)
	return out
}

func (s *MenuSource) mcpList(args []string) (string, error) {
	fs := flag.NewFlagSet("mcp list", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	var project string
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.StringVar(&project, "project", "", "workspace path")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	if len(fs.Args()) > 0 {
		return "", fmt.Errorf("mcp list: unexpected argument %q", fs.Args()[0])
	}
	ws := project
	if ws == "" {
		ws = s.effectiveWorkspace()
	}
	cfg, err := MCPConfig(s.dir(), s.service().Path, "", ws)
	if err != nil {
		return "", err
	}
	rows := make([]mcpListRow, 0, len(cfg.Servers))
	for _, name := range cfg.Names() {
		srv := cfg.Servers[name]
		transport := "stdio"
		if strings.TrimSpace(srv.URL) != "" {
			transport = "http"
		}
		exp := srv.Exposure
		if exp == "" {
			exp = "direct"
		}
		rows = append(rows, mcpListRow{
			Name: name, Transport: transport, Command: srv.Command, Args: srv.Args,
			URL: srv.URL, Cwd: srv.Cwd, Enabled: srv.IsEnabled(), Exposure: exp,
			EnvKeys: sortedMapKeys(srv.Env), HeaderKeys: sortedMapKeys(srv.Headers),
		})
	}
	if asJSON {
		data, err := jsonMarshalIndent(rows)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	if len(rows) == 0 {
		return "no MCP servers configured", nil
	}
	var b strings.Builder
	for i, row := range rows {
		if i > 0 {
			b.WriteString("\n")
		}
		state := "enabled"
		if !row.Enabled {
			state = "disabled"
		}
		endpoint := row.Command
		if row.Transport == "http" {
			endpoint = row.URL
		}
		if len(row.Args) > 0 {
			endpoint += " " + strings.Join(row.Args, " ")
		}
		fmt.Fprintf(&b, "%s\t%s\t%s\t%s\t%s", row.Name, row.Transport, endpoint, state, row.Exposure)
	}
	return b.String(), nil
}

type stringListFlag []string

func (s *stringListFlag) String() string { return strings.Join(*s, ",") }
func (s *stringListFlag) Set(v string) error {
	*s = append(*s, v)
	return nil
}

func parsePairs(items []string) (map[string]string, error) {
	if len(items) == 0 {
		return nil, nil
	}
	out := map[string]string{}
	for _, item := range items {
		k, v, ok := strings.Cut(item, "=")
		k = strings.TrimSpace(k)
		if !ok || k == "" {
			return nil, fmt.Errorf("expected key=value, got %q", item)
		}
		out[k] = strings.TrimSpace(v)
	}
	return out, nil
}

func (s *MenuSource) mcpAddEdit(op string, args []string) (string, error) {
	fs := flag.NewFlagSet("mcp "+op, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var name, server, command, cwd, url, exposure string
	var oauthClientID, oauthSecret, oauthMeta, oauthScope string
	var oauthPort int
	var argList, envList, headerList stringListFlag
	var disabled bool
	fs.StringVar(&name, "name", "", "server name")
	fs.StringVar(&server, "server", "", "server name alias")
	fs.StringVar(&command, "command", "", "stdio executable")
	fs.Var(&argList, "arg", "stdio argument")
	fs.Var(&envList, "env", "environment KEY=VALUE")
	fs.StringVar(&cwd, "cwd", "", "working directory")
	fs.StringVar(&url, "url", "", "HTTP endpoint")
	fs.Var(&headerList, "header", "HTTP header KEY=VALUE")
	fs.StringVar(&exposure, "exposure", "direct", "tool exposure")
	fs.StringVar(&oauthClientID, "oauth-client-id", "", "OAuth client id")
	fs.StringVar(&oauthSecret, "oauth-client-secret", "", "OAuth client secret")
	fs.IntVar(&oauthPort, "oauth-callback-port", 0, "OAuth callback port")
	fs.StringVar(&oauthMeta, "oauth-auth-server-metadata-url", "", "OAuth metadata URL")
	fs.StringVar(&oauthScope, "oauth-scope", "", "OAuth scope")
	fs.BoolVar(&disabled, "disabled", false, "create disabled")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	if name == "" {
		name = server
	}
	if name == "" && len(fs.Args()) > 0 {
		name = fs.Args()[0]
	}
	if strings.TrimSpace(name) == "" {
		return "", fmt.Errorf("mcp %s: server name is required", op)
	}
	visited := map[string]bool{}
	fs.Visit(func(f *flag.Flag) { visited[f.Name] = true })
	cfg, err := s.mcpConfig()
	if err != nil {
		return "", err
	}
	var srv mcp.Server
	if op == "edit" {
		existing, ok := cfg.Servers[name]
		if !ok {
			return "", fmt.Errorf("mcp edit: unknown server %q", name)
		}
		srv = existing
	}
	env, err := parsePairs(envList)
	if err != nil {
		return "", fmt.Errorf("mcp %s: %w", op, err)
	}
	headers, err := parsePairs(headerList)
	if err != nil {
		return "", fmt.Errorf("mcp %s: %w", op, err)
	}
	if visited["command"] || op == "add" {
		srv.Command = command
	}
	if len(argList) > 0 {
		srv.Args = append([]string(nil), argList...)
	}
	if len(env) > 0 {
		srv.Env = env
	}
	if visited["cwd"] || op == "add" {
		srv.Cwd = cwd
	}
	if visited["url"] || op == "add" {
		srv.URL = url
	}
	if len(headers) > 0 {
		srv.Headers = headers
	}
	if visited["exposure"] || op == "add" {
		srv.Exposure = strings.ToLower(strings.TrimSpace(exposure))
	}
	if visited["disabled"] || op == "add" {
		if disabled {
			f := false
			srv.Enabled = &f
		} else {
			srv.Enabled = nil
		}
	}
	if visited["oauth-client-id"] || visited["oauth-client-secret"] || visited["oauth-callback-port"] ||
		visited["oauth-auth-server-metadata-url"] || visited["oauth-scope"] {
		ensureMCPOAuth(&srv)
		if visited["oauth-client-id"] {
			srv.OAuth.ClientID = oauthClientID
		}
		if visited["oauth-client-secret"] {
			srv.OAuth.ClientSecret = oauthSecret
		}
		if visited["oauth-callback-port"] {
			srv.OAuth.CallbackPort = oauthPort
		}
		if visited["oauth-auth-server-metadata-url"] {
			srv.OAuth.AuthServerMetadataURL = oauthMeta
		}
		if visited["oauth-scope"] {
			srv.OAuth.Scope = oauthScope
		}
	}
	if err := mcp.Validate(name, srv); err != nil {
		return "", err
	}
	cfg.Servers[name] = srv
	if err := mcp.Save(s.mcpPath(), cfg); err != nil {
		return "", err
	}
	if op == "add" {
		return "mcp server added: " + name, nil
	}
	return "mcp server updated: " + name, nil
}

func (s *MenuSource) mcpRemove(args []string) (string, error) {
	fs := flag.NewFlagSet("mcp remove", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var name string
	fs.StringVar(&name, "name", "", "server name")
	fs.StringVar(&name, "server", "", "server name alias")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	if name == "" && len(fs.Args()) > 0 {
		name = fs.Args()[0]
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return "", errors.New("mcp remove: server name is required")
	}
	cfg, err := s.mcpConfig()
	if err != nil {
		return "", err
	}
	if _, ok := cfg.Servers[name]; !ok {
		return "", fmt.Errorf("mcp remove: unknown server %q", name)
	}
	delete(cfg.Servers, name)
	if err := mcp.Save(s.mcpPath(), cfg); err != nil {
		return "", err
	}
	return "mcp server removed: " + name, nil
}

// ---- permissions.yaml ----

func (s *MenuSource) permService(workspace string) (*perm.Service, error) {
	return perm.NewService(s.dir(), workspace)
}

func (s *MenuSource) effectiveWorkspace() string {
	if ws := s.workspace(); ws != "" {
		return ws
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

func formatRuleEntries(entries []perm.ListEntry) string {
	if len(entries) == 0 {
		return "rules: none"
	}
	var b strings.Builder
	b.WriteString("rules:")
	for _, e := range entries {
		fmt.Fprintf(&b, "\n  [%s] %s %s %q id=%s", e.Source, e.Effect, e.Tool, e.Resource, e.ID)
	}
	return b.String()
}

func parseRuleFieldPath(rest string) (workspace string, user bool, idx int, field string, ok bool) {
	if strings.HasPrefix(rest, "user.rules[") {
		user = true
		rest = strings.TrimPrefix(rest, "user.rules[")
	} else if strings.HasPrefix(rest, "projects.") {
		head := strings.TrimPrefix(rest, "projects.")
		marker := ".rules["
		pos := strings.Index(head, marker)
		if pos < 0 {
			return "", false, 0, "", false
		}
		workspace = head[:pos]
		rest = head[pos+len(marker):]
	} else {
		return "", false, 0, "", false
	}
	closeIdx := strings.Index(rest, "].")
	if closeIdx < 0 {
		return "", false, 0, "", false
	}
	idx, err := strconv.Atoi(rest[:closeIdx])
	if err != nil || idx < 0 {
		return "", false, 0, "", false
	}
	field = rest[closeIdx+2:]
	if _, known := permissionRuleFieldKinds()[field]; !known {
		return "", false, 0, "", false
	}
	return workspace, user, idx, field, true
}

func permissionRuleFieldKinds() map[string]bool {
	return map[string]bool{
		"id": true, "tool": true, "resource": true, "effect": true,
		"scope": true, "created": true, "source": true, "workspace": true,
	}
}

func ruleFieldValue(e perm.ListEntry, field string) string {
	switch field {
	case "id":
		return e.ID
	case "tool":
		return e.Tool
	case "resource":
		return e.Resource
	case "effect":
		return string(e.Effect)
	case "scope":
		return string(e.Scope)
	case "created":
		return e.Created
	case "source":
		return e.Source
	case "workspace":
		return e.Workspace
	default:
		return ""
	}
}

func (s *MenuSource) getPermissions(rest string) (string, error) {
	if rest == "version" {
		return "1", nil
	}
	if rest == "user.rules" || strings.HasSuffix(rest, ".rules") {
		allUser := rest == "user.rules"
		workspace := ""
		if !allUser {
			if !strings.HasPrefix(rest, "projects.") {
				return "", fmt.Errorf("config: unknown permissions path %q", rest)
			}
			workspace = strings.TrimSuffix(strings.TrimPrefix(rest, "projects."), ".rules")
			if workspace == "" {
				return "", fmt.Errorf("config: unknown permissions path %q", rest)
			}
		}
		svc, err := s.permService(workspace)
		if err != nil {
			return "", err
		}
		entries, err := svc.List()
		if err != nil {
			return "", err
		}
		var filtered []perm.ListEntry
		for _, e := range entries {
			if allUser {
				if e.Scope == perm.User {
					filtered = append(filtered, e)
				}
			} else if e.Scope == perm.Project && e.Workspace == svc.Workspace {
				filtered = append(filtered, e)
			}
		}
		return formatRuleEntries(filtered), nil
	}
	if ws, user, idx, field, ok := parseRuleFieldPath(rest); ok {
		svc, err := s.permService(ws)
		if err != nil {
			return "", err
		}
		entries, err := svc.List()
		if err != nil {
			return "", err
		}
		var filtered []perm.ListEntry
		for _, e := range entries {
			if user {
				if e.Scope == perm.User {
					filtered = append(filtered, e)
				}
			} else if e.Scope == perm.Project && e.Workspace == svc.Workspace {
				filtered = append(filtered, e)
			}
		}
		if idx >= len(filtered) {
			return "", fmt.Errorf("config: permission rule index %d out of range", idx)
		}
		return ruleFieldValue(filtered[idx], field), nil
	}
	if strings.Contains(rest, "rules[]") {
		return "", errors.New("config: permission rule field path requires an index")
	}
	return "", fmt.Errorf("config: unknown permissions path %q", rest)
}

func (s *MenuSource) setPermissions(rest, _ string) error {
	return fmt.Errorf("config: permissions path %q is managed by allow/deny/revoke/reset operations", rest)
}

func (s *MenuSource) unsetPermissions(rest string) error {
	return fmt.Errorf("config: permissions path %q is managed by allow/deny/revoke/reset operations", rest)
}

func (s *MenuSource) permissionChoices(rest string) ([]menu.Choice, error) {
	switch {
	case strings.HasSuffix(rest, ".effect"):
		return choiceValues([]string{"allow", "ask", "deny"}), nil
	case strings.HasSuffix(rest, ".scope"):
		return choiceValues([]string{"project", "user", "session"}), nil
	case strings.HasSuffix(rest, ".tool"):
		return choiceValues([]string{"read", "write", "edit", "bash", "grep", "find", "ls", "idx", "directive"}), nil
	default:
		return nil, nil
	}
}

func parseScopeFlag(value string, allowEmpty bool) (perm.Scope, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		if allowEmpty {
			return "", nil
		}
		return perm.Project, nil
	}
	if strings.EqualFold(value, "all") {
		if allowEmpty {
			return "", nil
		}
		return "", fmt.Errorf("invalid scope %q (once|session|project|user)", value)
	}
	return perm.ParseScope(value)
}

func (s *MenuSource) runPermissionsAction(op string, args []string) (string, error) {
	switch op {
	case "list":
		fs := flag.NewFlagSet("permissions list", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var project, scopeFilter string
		var asJSON bool
		fs.StringVar(&project, "project", "", "workspace path")
		fs.StringVar(&scopeFilter, "scope", "", "filter by scope")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersedFlags(fs, args); err != nil {
			return "", err
		}
		if len(fs.Args()) > 0 {
			return "", fmt.Errorf("permissions list: unexpected argument %q", fs.Args()[0])
		}
		workspace := project
		if workspace == "" {
			workspace = s.effectiveWorkspace()
		}
		svc, err := s.permService(workspace)
		if err != nil {
			return "", err
		}
		entries, err := svc.List()
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(scopeFilter) != "" {
			want, err := perm.ParseScope(scopeFilter)
			if err != nil {
				return "", err
			}
			filtered := entries[:0]
			for _, e := range entries {
				if e.Scope == want {
					filtered = append(filtered, e)
				}
			}
			entries = filtered
		}
		mode := DefaultPermissionMode
		if cfg, lerr := s.service().Load(); lerr == nil {
			mode = cfg.PermissionMode
		}
		if asJSON {
			payload := struct {
				Workspace string           `json:"workspace"`
				Mode      string           `json:"mode"`
				Rules     []perm.ListEntry `json:"rules"`
			}{Workspace: svc.Workspace, Mode: mode, Rules: entries}
			data, err := jsonMarshalIndent(payload)
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return fmt.Sprintf("workspace: %s\nmode: %s\n%s", svc.Workspace, mode, formatRuleEntries(entries)), nil
	case "allow", "deny":
		return s.runPermissionGrant(op, args)
	case "read-all", "all":
		return s.runPermissionDirective(op, args)
	case "revoke":
		return s.runPermissionRevoke(args)
	case "reset":
		fs := flag.NewFlagSet("permissions reset", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var project, scope string
		var asJSON bool
		fs.StringVar(&project, "project", "", "workspace path")
		fs.StringVar(&scope, "scope", "project", "scope to reset")
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersedFlags(fs, args); err != nil {
			return "", err
		}
		if len(fs.Args()) > 0 {
			return "", fmt.Errorf("permissions reset: unexpected argument %q", fs.Args()[0])
		}
		parsedScope, err := parseScopeFlag(scope, true)
		if err != nil {
			return "", err
		}
		workspace := project
		if workspace == "" {
			workspace = s.effectiveWorkspace()
		}
		svc, err := s.permService(workspace)
		if err != nil {
			return "", err
		}
		removed, err := svc.Reset(parsedScope)
		if err != nil {
			return "", err
		}
		if asJSON {
			data, err := jsonMarshalIndent(map[string]any{"removed": removed})
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return fmt.Sprintf("rules reset: %d", removed), nil
	default:
		return "", fmt.Errorf("config: unknown permissions operation %q", op)
	}
}

func (s *MenuSource) runPermissionGrant(effect string, args []string) (string, error) {
	fs := flag.NewFlagSet("permissions "+effect, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, resource, scope string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path")
	fs.StringVar(&resource, "resource", "", "resource pattern")
	fs.StringVar(&scope, "scope", "project", "rule scope")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	rest := fs.Args()
	if len(rest) == 0 {
		return "", fmt.Errorf("permissions %s: tool name is required", effect)
	}
	tool := rest[0]
	if resource == "" && len(rest) > 1 {
		resource = rest[1]
	}
	parsedScope, err := parseScopeFlag(scope, false)
	if err != nil || parsedScope == perm.Once {
		return "", fmt.Errorf("permissions %s: --scope must be session, project, or user", effect)
	}
	workspace := project
	if workspace == "" {
		workspace = s.effectiveWorkspace()
	}
	svc, err := s.permService(workspace)
	if err != nil {
		return "", err
	}
	ruleEffect := perm.Allow
	if effect == "deny" {
		ruleEffect = perm.Deny
	}
	if _, ok := perm.ParseDirective(tool); ok {
		rules, err := svc.GrantDirective(parsedScope, tool, resource, ruleEffect)
		if err != nil {
			return "", err
		}
		if asJSON {
			data, err := jsonMarshalIndent(rules)
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return formatRulesAdded(rules), nil
	}
	rule, err := svc.Grant(parsedScope, tool, resource, ruleEffect)
	if err != nil {
		return "", err
	}
	if asJSON {
		data, err := jsonMarshalIndent(rule)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	return formatRulesAdded([]perm.Rule{rule}), nil
}

func formatRulesAdded(rules []perm.Rule) string {
	var b strings.Builder
	for i, rule := range rules {
		if i > 0 {
			b.WriteString("\n")
		}
		fmt.Fprintf(&b, "rule added: [%s] %s %s %q id=%s", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
	}
	return b.String()
}

func (s *MenuSource) runPermissionDirective(directive string, args []string) (string, error) {
	fs := flag.NewFlagSet("permissions "+directive, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, resource, scope string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path")
	fs.StringVar(&resource, "resource", "", "resource pattern")
	fs.StringVar(&scope, "scope", "project", "rule scope")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	if rest := fs.Args(); len(rest) > 0 && resource == "" {
		resource = rest[0]
	}
	parsedScope, err := parseScopeFlag(scope, false)
	if err != nil || parsedScope == perm.Once {
		return "", fmt.Errorf("permissions %s: --scope must be session, project, or user", directive)
	}
	workspace := project
	if workspace == "" {
		workspace = s.effectiveWorkspace()
	}
	svc, err := s.permService(workspace)
	if err != nil {
		return "", err
	}
	rules, err := svc.GrantDirective(parsedScope, directive, resource, perm.Allow)
	if err != nil {
		return "", err
	}
	if asJSON {
		data, err := jsonMarshalIndent(rules)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	return formatRulesAdded(rules), nil
}

func (s *MenuSource) runPermissionRevoke(args []string) (string, error) {
	fs := flag.NewFlagSet("permissions revoke", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var project, scope, id, tool, resource string
	var asJSON bool
	fs.StringVar(&project, "project", "", "workspace path")
	fs.StringVar(&scope, "scope", "", "scope filter")
	fs.StringVar(&id, "id", "", "rule id")
	fs.StringVar(&tool, "tool", "", "tool name")
	fs.StringVar(&resource, "resource", "", "resource pattern")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersedFlags(fs, args); err != nil {
		return "", err
	}
	rest := fs.Args()
	workspace := project
	if workspace == "" {
		workspace = s.effectiveWorkspace()
	}
	svc, err := s.permService(workspace)
	if err != nil {
		return "", err
	}
	if id == "" && tool == "" && len(rest) > 0 {
		target := rest[0]
		rest = rest[1:]
		if resource == "" && len(rest) > 0 {
			resource = rest[0]
		}
		tool = target
		if entries, lerr := svc.List(); lerr == nil {
			for _, e := range entries {
				if e.ID == target {
					id = target
					tool = ""
					break
				}
			}
		}
	}
	if id == "" && tool == "" {
		return "", errors.New("permissions revoke: rule id or tool name is required")
	}
	parsedScope, err := parseScopeFlag(scope, true)
	if err != nil {
		return "", err
	}
	var removed int
	if id == "" {
		if _, ok := perm.ParseDirective(tool); ok {
			removed, err = svc.RevokeDirective(parsedScope, tool, resource)
		} else {
			removed, err = svc.Revoke(parsedScope, id, tool, resource)
		}
	} else {
		removed, err = svc.Revoke(parsedScope, id, tool, resource)
	}
	if err != nil {
		return "", err
	}
	if asJSON {
		data, err := jsonMarshalIndent(map[string]any{"removed": removed})
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	return fmt.Sprintf("rules removed: %d", removed), nil
}

// ---- trust.yaml ----

func parseTrustPath(rest string) (workspace, field string, ok bool) {
	if !strings.HasPrefix(rest, "decisions.") {
		return "", "", false
	}
	tail := strings.TrimPrefix(rest, "decisions.")
	for _, f := range []string{"decision", "updated"} {
		if strings.HasSuffix(tail, "."+f) {
			ws := strings.TrimSuffix(tail, "."+f)
			if ws != "" {
				return ws, f, true
			}
		}
	}
	return "", "", false
}

func (s *MenuSource) getTrust(rest string) (string, error) {
	if rest == "version" {
		return "1", nil
	}
	if rest == "decisions" {
		entries, err := trust.List(s.dir())
		if err != nil {
			return "", err
		}
		if len(entries) == 0 {
			return "no saved trust decisions", nil
		}
		lines := make([]string, 0, len(entries))
		for _, e := range entries {
			lines = append(lines, string(e.Decision)+"\t"+e.Path)
		}
		return strings.Join(lines, "\n"), nil
	}
	ws, field, ok := parseTrustPath(rest)
	if !ok {
		return "", fmt.Errorf("config: unknown trust path %q", rest)
	}
	switch field {
	case "decision":
		d, err := trust.Get(s.dir(), ws)
		if err != nil {
			return "", err
		}
		return string(d), nil
	case "updated":
		canon, err := trust.Canonical(ws)
		if err != nil {
			return "", err
		}
		entries, err := trust.List(s.dir())
		if err != nil {
			return "", err
		}
		for _, e := range entries {
			if e.Path == canon {
				return e.Updated, nil
			}
		}
		return "", nil
	default:
		return "", fmt.Errorf("config: unknown trust field %q", field)
	}
}

func (s *MenuSource) setTrust(rest, value string) error {
	ws, field, ok := parseTrustPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable trust path %q", rest)
	}
	if field != "decision" {
		return errors.New("config: trust updated timestamp is managed by allow/deny/reset")
	}
	d := trust.Decision(strings.ToLower(strings.TrimSpace(value)))
	if d != trust.Trusted && d != trust.Denied {
		return fmt.Errorf("config: invalid trust decision %q (trusted|denied)", value)
	}
	return trust.Set(s.dir(), ws, d)
}

func (s *MenuSource) unsetTrust(rest string) error {
	ws, field, ok := parseTrustPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable trust path %q", rest)
	}
	if field != "decision" && field != "updated" {
		return fmt.Errorf("config: unknown trust field %q", field)
	}
	return trust.Reset(s.dir(), ws)
}

func (s *MenuSource) trustChoices(rest string) ([]menu.Choice, error) {
	if rest == "decisions" {
		entries, err := trust.List(s.dir())
		if err != nil {
			return nil, err
		}
		values := make([]string, 0, len(entries))
		for _, e := range entries {
			values = append(values, e.Path)
		}
		return choiceValues(values), nil
	}
	if _, field, ok := parseTrustPath(rest); ok && field == "decision" {
		return choiceValues([]string{"trusted", "denied"}), nil
	}
	return nil, nil
}

func parseTrustArgs(args []string) (workspace string, asJSON bool, err error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue, isOption := splitOption(a)
		if isOption {
			switch {
			case name == "json" && !hasValue:
				asJSON = true
				continue
			case name == "workspace":
				if hasValue {
					workspace = value
					continue
				}
				if i+1 >= len(args) {
					return "", false, errors.New("--workspace requires a value")
				}
				i++
				workspace = args[i]
				continue
			}
			return "", false, fmt.Errorf("unknown option %q", a)
		}
		if strings.HasPrefix(a, "-") {
			return "", false, fmt.Errorf("unknown option %q", a)
		}
		if workspace == "" {
			workspace = a
			continue
		}
		return "", false, fmt.Errorf("unexpected argument %q", a)
	}
	return workspace, asJSON, nil
}

func (s *MenuSource) runTrustAction(op string, args []string) (string, error) {
	ws, asJSON, err := parseTrustArgs(args)
	if err != nil {
		return "", err
	}
	if op == "list" {
		if ws != "" {
			return "", fmt.Errorf("trust list: unexpected argument %q", ws)
		}
		entries, err := trust.List(s.dir())
		if err != nil {
			return "", err
		}
		if asJSON {
			data, err := jsonMarshalIndent(entries)
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		if len(entries) == 0 {
			return "no saved trust decisions", nil
		}
		lines := make([]string, 0, len(entries))
		for _, e := range entries {
			lines = append(lines, string(e.Decision)+"\t"+e.Path)
		}
		return strings.Join(lines, "\n"), nil
	}
	if ws == "" {
		ws = s.effectiveWorkspace()
	}
	switch op {
	case "status":
		d, err := trust.Get(s.dir(), ws)
		if err != nil {
			return "", err
		}
		canon, _ := trust.Canonical(ws)
		if asJSON {
			data, err := jsonMarshalIndent(map[string]string{"workspace": canon, "decision": string(d)})
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return fmt.Sprintf("workspace: %s\ndecision: %s", canon, d), nil
	case "allow", "deny":
		d := trust.Trusted
		if op == "deny" {
			d = trust.Denied
		}
		if err := trust.Set(s.dir(), ws, d); err != nil {
			return "", err
		}
		canon, _ := trust.Canonical(ws)
		return fmt.Sprintf("trust %s: %s", d, canon), nil
	case "reset":
		if err := trust.Reset(s.dir(), ws); err != nil {
			return "", err
		}
		canon, _ := trust.Canonical(ws)
		return fmt.Sprintf("trust reset: %s", canon), nil
	default:
		return "", fmt.Errorf("config: unknown trust operation %q", op)
	}
}

// ---- auth.yaml ----

func parseAuthEntryPath(rest string) (provider, field string, ok bool) {
	if !strings.HasPrefix(rest, "entries.") {
		return "", "", false
	}
	tail := strings.TrimPrefix(rest, "entries.")
	for _, f := range []string{"type", "key", "token"} {
		if strings.HasSuffix(tail, "."+f) {
			provider = strings.TrimSuffix(tail, "."+f)
			if provider != "" {
				return provider, f, true
			}
		}
	}
	if tail != "" {
		return tail, "", true
	}
	return "", "", false
}

func (s *MenuSource) getAuth(rest string) (string, error) {
	if rest == "entries" {
		rows, err := AuthStatus(s.dir())
		if err != nil {
			return "", err
		}
		if len(rows) == 0 {
			return "no stored credentials", nil
		}
		lines := make([]string, 0, len(rows))
		for _, row := range rows {
			present := "no"
			if row.Present {
				present = "yes"
			}
			lines = append(lines, fmt.Sprintf("%s\t%s\tpresent=%s", row.Provider, row.Type, present))
		}
		return strings.Join(lines, "\n"), nil
	}
	provider, field, ok := parseAuthEntryPath(rest)
	if !ok {
		return "", fmt.Errorf("config: unknown auth path %q", rest)
	}
	row, found, err := GetAuthStatus(s.dir(), provider)
	if err != nil {
		return "", err
	}
	switch field {
	case "key", "token":
		return "", nil
	case "type":
		if !found {
			return "", nil
		}
		return row.Type, nil
	case "":
		present := "no"
		if found && row.Present {
			present = "yes"
		}
		return fmt.Sprintf("provider: %s\ntype: %s\npresent: %s", provider, row.Type, present), nil
	default:
		return "", fmt.Errorf("config: unknown auth field %q", field)
	}
}

func (s *MenuSource) setAuth(rest, value string) error {
	provider, field, ok := parseAuthEntryPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable auth path %q", rest)
	}
	switch field {
	case "key":
		return SaveAuthEntry(s.dir(), provider, "api_key", value)
	case "token":
		return SaveAuthEntry(s.dir(), provider, "oauth", value)
	case "type":
		return errors.New("config: auth credential type is managed by set/login with a secret")
	case "":
		return errors.New("config: use auth:entries.<provider>.key or .token to set a secret")
	default:
		return fmt.Errorf("config: unknown auth field %q", field)
	}
}

func (s *MenuSource) unsetAuth(rest string) error {
	provider, field, ok := parseAuthEntryPath(rest)
	if !ok {
		return fmt.Errorf("config: unknown or non-editable auth path %q", rest)
	}
	switch field {
	case "key", "token", "type", "":
		return DeleteAPIKey(s.dir(), provider)
	default:
		return fmt.Errorf("config: unknown auth field %q", field)
	}
}

func (s *MenuSource) authChoices(rest string) ([]menu.Choice, error) {
	if rest == "entries" {
		rows, err := AuthStatus(s.dir())
		if err != nil {
			return nil, err
		}
		values := make([]string, 0, len(rows))
		for _, row := range rows {
			values = append(values, row.Provider)
		}
		return choiceValues(values), nil
	}
	if _, field, ok := parseAuthEntryPath(rest); ok && field == "type" {
		return choiceValues([]string{"api_key", "oauth"}), nil
	}
	return nil, nil
}

type authArgs struct {
	provider string
	typ      string
	secret   string
	asJSON   bool
}

func parseAuthArgs(args []string, positionalSecret bool) (authArgs, error) {
	var out authArgs
	out.typ = "api_key"
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		name, value, hasValue, isOption := splitOption(a)
		if isOption {
			switch name {
			case "json":
				if !hasValue {
					out.asJSON = true
					continue
				}
			case "provider":
				if hasValue {
					out.provider = value
					continue
				}
				if i+1 >= len(args) {
					return out, errors.New("--provider requires a value")
				}
				i++
				out.provider = args[i]
				continue
			case "type":
				if hasValue {
					out.typ = value
					continue
				}
				if i+1 >= len(args) {
					return out, errors.New("--type requires a value")
				}
				i++
				out.typ = args[i]
				continue
			case "secret", "api-key", "token":
				if hasValue {
					out.secret = value
					continue
				}
				if i+1 >= len(args) {
					return out, fmt.Errorf("--%s requires a value", name)
				}
				i++
				out.secret = args[i]
				continue
			}
			return out, fmt.Errorf("unknown option %q", a)
		}
		if strings.HasPrefix(a, "-") {
			return out, fmt.Errorf("unknown option %q", a)
		}
		pos = append(pos, a)
	}
	if out.provider == "" && len(pos) > 0 {
		out.provider = pos[0]
		pos = pos[1:]
	}
	if positionalSecret && out.secret == "" && len(pos) > 0 {
		out.secret = pos[0]
		pos = pos[1:]
	}
	if len(pos) > 0 {
		return out, fmt.Errorf("unexpected argument %q", pos[0])
	}
	return out, nil
}

func (s *MenuSource) runAuthAction(op string, args []string) (string, error) {
	parsed, err := parseAuthArgs(args, op == "set" || op == "login")
	if err != nil {
		return "", err
	}
	switch op {
	case "status":
		rows, err := AuthStatus(s.dir())
		if err != nil {
			return "", err
		}
		if parsed.provider != "" {
			row, found, err := GetAuthStatus(s.dir(), parsed.provider)
			if err != nil {
				return "", err
			}
			if !found {
				row = AuthStatusEntry{Provider: parsed.provider}
			}
			rows = []AuthStatusEntry{row}
		}
		if parsed.asJSON {
			data, err := jsonMarshalIndent(rows)
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		if len(rows) == 0 {
			return "no stored credentials", nil
		}
		lines := make([]string, 0, len(rows))
		for _, row := range rows {
			present := "no"
			if row.Present {
				present = "yes"
			}
			lines = append(lines, fmt.Sprintf("provider: %s\ntype: %s\npresent: %s", row.Provider, row.Type, present))
		}
		return strings.Join(lines, "\n"), nil
	case "set", "login":
		if strings.TrimSpace(parsed.provider) == "" {
			return "", fmt.Errorf("auth %s: provider is required", op)
		}
		if strings.TrimSpace(parsed.secret) == "" {
			return "", fmt.Errorf("auth %s: secret is empty", op)
		}
		if err := SaveAuthEntry(s.dir(), parsed.provider, parsed.typ, parsed.secret); err != nil {
			return "", err
		}
		if parsed.asJSON {
			data, err := jsonMarshalIndent(map[string]any{"provider": parsed.provider, "saved": true})
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return "auth: saved credentials for " + parsed.provider, nil
	case "logout":
		if strings.TrimSpace(parsed.provider) == "" {
			return "", errors.New("auth logout: provider is required")
		}
		if err := DeleteAPIKey(s.dir(), parsed.provider); err != nil {
			return "", err
		}
		if parsed.asJSON {
			data, err := jsonMarshalIndent(map[string]any{"provider": parsed.provider, "removed": true})
			if err != nil {
				return "", err
			}
			return strings.TrimRight(string(data), "\n"), nil
		}
		return "auth: removed credentials for " + parsed.provider, nil
	case "check":
		return s.authCheck(parsed)
	case "print-api-key", "print-bearer-token":
		if strings.TrimSpace(parsed.provider) == "" {
			return "", fmt.Errorf("auth %s: provider is required", op)
		}
		if op == "print-bearer-token" {
			if token, ok, err := LoadOAuthToken(s.dir(), parsed.provider); err != nil {
				return "", err
			} else if ok {
				return token, nil
			}
		}
		key, err := LoadAPIKey(s.dir(), parsed.provider)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(key) == "" {
			if op == "print-api-key" {
				if token, ok, err := LoadOAuthToken(s.dir(), parsed.provider); err == nil && ok {
					return token, nil
				}
			}
			return "", fmt.Errorf("auth %s: no credential configured for %s", op, parsed.provider)
		}
		return key, nil
	default:
		return "", fmt.Errorf("config: unknown auth operation %q", op)
	}
}

func (s *MenuSource) authCheck(parsed authArgs) (string, error) {
	cfg, err := s.service().Load()
	if err != nil {
		return "", err
	}
	type row struct {
		Provider   string `json:"provider"`
		API        string `json:"api,omitempty"`
		Env        bool   `json:"env"`
		Stored     bool   `json:"stored"`
		Credential bool   `json:"credential"`
		Required   bool   `json:"required"`
		EnvName    string `json:"env-name,omitempty"`
		AuthRef    string `json:"auth-ref,omitempty"`
	}
	var rows []row
	for _, info := range cfg.ListProviders() {
		if parsed.provider != "" && info.Name != parsed.provider {
			continue
		}
		authRef := info.AuthRef
		if authRef == "" {
			authRef = info.Name
		}
		envName := info.APIKeyEnv
		if envName == "" {
			envName = llm.DefaultAPIKeyEnv(info.API)
		}
		envSet := envName != "" && strings.TrimSpace(os.Getenv(envName)) != ""
		stored, _ := HasAPIKey(s.dir(), authRef)
		rows = append(rows, row{
			Provider: info.Name, API: info.API, Env: envSet, Stored: stored,
			Credential: envSet || stored, Required: llm.APIRequiresKey(info.API),
			EnvName: envName, AuthRef: authRef,
		})
	}
	if parsed.asJSON {
		okAll := true
		for _, r := range rows {
			if r.Required && !r.Credential {
				okAll = false
			}
		}
		data, err := jsonMarshalIndent(map[string]any{"ok": okAll, "providers": rows})
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	if len(rows) == 0 {
		return "no providers configured", nil
	}
	lines := make([]string, 0, len(rows))
	for _, r := range rows {
		lines = append(lines, fmt.Sprintf("%s\tapi=%s\tcredential=%v\trequired=%v\tenv=%v\tstored=%v",
			r.Provider, r.API, r.Credential, r.Required, r.Env, r.Stored))
	}
	return strings.Join(lines, "\n"), nil
}

func parseInterspersedFlags(fs *flag.FlagSet, args []string) error {
	type boolFlag interface{ IsBoolFlag() bool }
	var flags, pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			flags = append(flags, a)
			name := strings.TrimLeft(a, "-")
			if strings.Contains(name, "=") {
				continue
			}
			f := fs.Lookup(name)
			if f == nil {
				continue
			}
			if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
				continue
			}
			if i+1 < len(args) {
				i++
				flags = append(flags, args[i])
			}
			continue
		}
		pos = append(pos, a)
	}
	return fs.Parse(append(flags, pos...))
}

// EOF: "source_branches.go"
