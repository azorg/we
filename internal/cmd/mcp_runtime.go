// File: "mcp_runtime.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/cterm/pkg/yconf"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/mcp"
)

type mcpHashState struct {
	Hashes map[string]string `yaml:"hashes,omitempty" json:"hashes,omitempty"`
}

func mcpHashesPath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = config.DefaultDir()
	}
	return filepath.Join(dir, "mcp-hashes.yaml")
}

func loadMCPHashes(dir string) (map[string]string, error) {
	path := mcpHashesPath(dir)
	var st mcpHashState
	if err := yconf.Read(&st, path); err != nil {
		if os.IsNotExist(err) {
			return map[string]string{}, nil
		}
		return nil, err
	}
	if st.Hashes == nil {
		st.Hashes = map[string]string{}
	}
	return st.Hashes, nil
}

func saveMCPHashes(dir string, hashes map[string]string) error {
	path := mcpHashesPath(dir)
	if err := os.MkdirAll(filepath.Dir(path), DefaultDirPerm); err != nil {
		return err
	}
	return yconf.Write(mcpHashState{Hashes: hashes}, path)
}

// attachMCPTokens loads OAuth access tokens for MCP servers from the default
// agent directory.
func attachMCPTokens(cfg mcp.Config) mcp.Config {
	return attachMCPTokensFor(config.DefaultDir(), cfg)
}

// attachMCPTokensFor loads OAuth access tokens for MCP servers from dir.
func attachMCPTokensFor(dir string, cfg mcp.Config) mcp.Config {
	for name, srv := range cfg.Servers {
		if strings.TrimSpace(srv.URL) == "" || strings.TrimSpace(srv.AccessToken) != "" {
			continue
		}
		if tok, ok, err := config.LoadOAuthToken(dir, "mcp:"+name); err == nil && ok {
			srv.AccessToken = tok
			cfg.Servers[name] = srv
		}
	}
	return cfg
}

func effectiveMCPForTools(workspace string) (mcp.Config, error) {
	return effectiveMCPForToolsTrusted(workspace, projectTrusted(workspace))
}

func effectiveMCPForToolsTrusted(workspace string, trusted bool) (mcp.Config, error) {
	cfg, _, err := effectiveMCPForToolsTrustedOptions(workspace, trusted, false)
	return cfg, err
}

// extensionMCPConfig reads mcp.yaml entries of enabled runtime=mcp
// extensions. User extensions form the base; trusted project extensions
// override them. Explicit mcp.yaml entries are merged later and win.
func extensionMCPConfig(workspace string, trusted bool) (mcp.Config, []string) {
	cfg, err := config.LoadWorkspace("", workspace, trusted)
	if err != nil {
		cfg = config.Default()
	}
	return extensionMCPConfigWithConfig(cfg, workspace, trusted)
}

// extensionMCPConfigWithConfig reads mcp.yaml entries of enabled runtime=mcp
// extensions using the configured discovery inputs.
func extensionMCPConfigWithConfig(cfg config.Config, workspace string, trusted bool) (mcp.Config, []string) {
	out := mcp.Config{Servers: map[string]mcp.Server{}}
	infos, _, warnings, err := extensionDiscoveryInfosWithConfig(cfg, workspace, trusted, nil, false)
	if err != nil {
		warnings = append(warnings, fmt.Sprintf("extensions discovery: %v", err))
	}
	for _, info := range infos {
		if !info.Valid || strings.ToLower(strings.TrimSpace(info.Runtime)) != "mcp" {
			continue
		}
		m, err := ext.LoadManifest(ext.ManifestPath(info.Path))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q mcp manifest: %v", info.Name, err))
			continue
		}
		entry := strings.TrimSpace(m.Entry)
		if entry == "" {
			warnings = append(warnings, fmt.Sprintf("extension %q mcp entry is empty", info.Name))
			continue
		}
		path := filepath.Join(info.Path, filepath.FromSlash(entry))
		rel, rerr := filepath.Rel(info.Path, path)
		if rerr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
			warnings = append(warnings, fmt.Sprintf("extension %q mcp entry escapes extension directory", info.Name))
			continue
		}
		if _, err := os.Stat(path); err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q mcp entry: %v", info.Name, err))
			continue
		}
		mcpCfg, err := mcp.Load(path)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q mcp config: %v", info.Name, err))
			continue
		}
		for _, name := range mcpCfg.Names() {
			srv := mcpCfg.Servers[name]
			if err := mcp.Validate(name, srv); err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q mcp server %q skipped: %v", info.Name, name, err))
				continue
			}
			out.Servers[name] = srv
		}
	}
	return out, warnings
}

func effectiveMCPForToolsTrustedOptions(workspace string, trusted, noExtensions bool) (mcp.Config, []string, error) {
	cfg, cfgErr := config.LoadWorkspace("", workspace, trusted)
	if cfgErr != nil {
		cfg = config.Default()
	}
	return effectiveMCPForToolsTrustedOptionsWithConfig(cfg, workspace, trusted, noExtensions)
}

// effectiveMCPForToolsTrustedOptionsWithConfig builds the effective MCP
// configuration for a loaded config (extension MCP config, user mcp.yaml and
// trusted project overlay).
func effectiveMCPForToolsTrustedOptionsWithConfig(cfg config.Config, workspace string, trusted, noExtensions bool) (mcp.Config, []string, error) {
	cfgRes := cfg.ResolveResources()
	agentDir := cfgRes.AgentDir
	var warnings []string
	base := mcp.Config{Servers: map[string]mcp.Server{}}
	if !noExtensions {
		extCfg, extWarnings := extensionMCPConfigWithConfig(cfg, workspace, trusted)
		base = mcp.Merge(base, extCfg)
		warnings = append(warnings, extWarnings...)
	}
	user, err := mcp.Load(mcp.GlobalPath(agentDir))
	if err != nil {
		return mcp.Config{}, warnings, err
	}
	cfgMCP := mcp.Merge(base, user)
	if trusted {
		proj, err := mcp.Load(mcp.ProjectPath(workspace))
		if err != nil {
			return mcp.Config{}, warnings, err
		}
		cfgMCP = mcp.Merge(cfgMCP, proj)
	}
	return attachMCPTokensFor(agentDir, cfgMCP), warnings, nil
}

// mcpResourceSummary lists configured enabled MCP servers with scope for the
// TUI startup resource section.
func mcpResourceSummary(workspace string, trusted bool) []string {
	cfg, err := config.LoadWorkspace("", workspace, trusted)
	if err != nil {
		cfg = config.Default()
	}
	agentDir := cfg.ResolveResources().AgentDir
	userCfg, _ := mcp.Load(mcp.GlobalPath(agentDir))
	var projCfg mcp.Config
	if trusted {
		projCfg, _ = mcp.Load(mcp.ProjectPath(workspace))
	}
	var items []string
	for _, name := range userCfg.Names() {
		srv := userCfg.Servers[name]
		if !srv.IsEnabled() {
			continue
		}
		if _, overridden := projCfg.Servers[name]; overridden {
			continue
		}
		items = append(items, "user mcp:"+name)
	}
	for _, name := range projCfg.Names() {
		srv := projCfg.Servers[name]
		if !srv.IsEnabled() {
			continue
		}
		items = append(items, "project mcp:"+name)
	}
	sort.Strings(items)
	return items
}

func sanitizeMCPName(s string) string {
	var b strings.Builder
	for _, r := range s {
		if (r >= 'a' && r <= 'z') || (r >= 'A' && r <= 'Z') || (r >= '0' && r <= '9') || r == '_' || r == '-' {
			b.WriteRune(r)
		} else {
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "server"
	}
	return out
}

// registerMCPTools starts enabled stdio MCP servers, lists their tools and
// registers them as mcp__<server>__<tool> in reg. Failures are returned as
// warnings so one bad server does not prevent the agent from running.
// The returned cleanup function must be called to close server processes.
func registerMCPTools(reg *tools.Registry, workspace string) (func(), []string, error) {
	return registerMCPToolsWithTrust(reg, workspace, projectTrusted(workspace))
}

type mcpToolEntry struct {
	name     string
	server   string
	original string
	desc     string
	schema   map[string]any
	client   mcp.Client
}

func registerMCPToolEntry(reg *tools.Registry, e mcpToolEntry) {
	mcpName := e.original
	mc := e.client
	reg.Register(tools.Tool{
		Name:        e.name,
		Description: e.desc,
		Schema:      e.schema,
		Handler: func(ctx context.Context, _ string, input json.RawMessage, _ tools.Policy) (tools.Result, error) {
			args := map[string]any{}
			if len(input) > 0 {
				if err := json.Unmarshal(input, &args); err != nil {
					return tools.Result{Output: "mcp error: invalid tool arguments: " + err.Error(), IsError: true}, nil
				}
			}
			res, err := mc.CallTool(ctx, mcpName, args)
			if err != nil {
				return tools.Result{Output: "mcp error: " + err.Error(), IsError: true}, nil
			}
			text := res.Text()
			if text == "" && len(res.Content) > 0 {
				if data, err := json.Marshal(res.Content); err == nil {
					text = string(data)
				}
			}
			return tools.Result{Output: text, IsError: res.IsError}, nil
		},
	})
}

func registerMCPToolsWithTrust(reg *tools.Registry, workspace string, trusted bool) (func(), []string, error) {
	return registerMCPToolsWithOptions(reg, workspace, trusted, false)
}

func registerMCPToolsWithOptions(reg *tools.Registry, workspace string, trusted, noExtensions bool) (func(), []string, error) {
	cfg, warnings, err := effectiveMCPForToolsTrustedOptions(workspace, trusted, noExtensions)
	if err != nil {
		return func() {}, warnings, err
	}
	cfgRes, cfgErr := config.LoadWorkspace("", workspace, trusted)
	if cfgErr != nil {
		cfgRes = config.Default()
	}
	agentDir := cfgRes.ResolveResources().AgentDir
	var clients []mcp.Client
	cleanup := func() {
		for _, c := range clients {
			_ = c.Close()
		}
	}
	used := map[string]bool{}
	registered := map[string]bool{}
	var deferred []mcpToolEntry
	hashes, hashErr := loadMCPHashes(agentDir)
	if hashErr != nil {
		warnings = append(warnings, fmt.Sprintf("mcp tool hash state: %v", hashErr))
		hashes = map[string]string{}
	}
	hashesChanged := false
	for _, name := range cfg.Names() {
		srv := cfg.Servers[name]
		if !srv.IsEnabled() {
			continue
		}
		exposure := strings.ToLower(strings.TrimSpace(srv.Exposure))
		if exposure == "" {
			exposure = "direct"
		}
		if exposure != "direct" && exposure != "deferred" && exposure != "codemode" {
			warnings = append(warnings, fmt.Sprintf("mcp server %q: unknown exposure %q skipped", name, exposure))
			continue
		}
		if offlineMode() && strings.TrimSpace(srv.URL) != "" {
			warnings = append(warnings, fmt.Sprintf("mcp server %q skipped: offline mode (--offline)", name))
			continue
		}
		client, err := mcp.StartClient(srv)
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("mcp server %q: %v", name, err))
			continue
		}
		clients = append(clients, client)
		ctx, cancel := context.WithTimeout(context.Background(), DefaultMCPRuntimeTimeout)
		info, err := client.Initialize(ctx)
		if err != nil {
			cancel()
			warnings = append(warnings, fmt.Sprintf("mcp server %q: initialize: %v", name, err))
			continue
		}
		_ = info
		mcpTools, err := client.ListTools(ctx)
		cancel()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("mcp server %q: tools/list: %v", name, err))
			continue
		}
		toolHash := mcp.ToolsHash(mcpTools)
		if prev, ok := hashes[name]; ok && prev != "" && prev != toolHash {
			warnings = append(warnings, fmt.Sprintf("mcp server %q: tool definitions changed since last run (rug-pull check failed; remove %s from mcp-hashes.yaml to re-approve)", name, name))
			continue
		}
		if hashes[name] != toolHash {
			hashes[name] = toolHash
			hashesChanged = true
		}
		for _, mt := range mcpTools {
			if strings.TrimSpace(mt.Name) == "" {
				continue
			}
			toolName := "mcp__" + sanitizeMCPName(name) + "__" + sanitizeMCPName(mt.Name)
			if used[toolName] {
				warnings = append(warnings, fmt.Sprintf("mcp server %q: duplicate tool name %q skipped", name, mt.Name))
				continue
			}
			schema := mt.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			schema = normalizeToolSchema(schema)
			if err := validateToolSchema(schema); err != nil {
				warnings = append(warnings, fmt.Sprintf("mcp server %q: tool %q has invalid schema: %v; skipped", name, mt.Name, err))
				continue
			}
			used[toolName] = true
			desc := strings.TrimSpace(mt.Description)
			if desc == "" {
				desc = "MCP tool " + mt.Name + " from server " + name
			}
			entry := mcpToolEntry{name: toolName, server: name, original: mt.Name, desc: desc, schema: schema, client: client}
			if exposure == "direct" {
				registerMCPToolEntry(reg, entry)
				registered[toolName] = true
			} else {
				deferred = append(deferred, entry)
			}
		}
	}
	if len(deferred) > 0 {
		deferredList := append([]mcpToolEntry(nil), deferred...)
		if _, exists := reg.Get("tool_search"); !exists {
			reg.Register(tools.Tool{
				Name:        "tool_search",
				Description: "Search deferred MCP tools by name, server or description and enable matching tools for the current session.",
				Schema: map[string]any{
					"type": "object",
					"properties": map[string]any{
						"query": map[string]any{"type": "string", "description": "Search query for deferred tools."},
					},
					"required": []any{"query"},
				},
				Handler: func(_ context.Context, _ string, input json.RawMessage, _ tools.Policy) (tools.Result, error) {
					var in struct {
						Query string `json:"query"`
					}
					if err := json.Unmarshal(input, &in); err != nil {
						return tools.Result{Output: "tool_search error: invalid arguments", IsError: true}, nil
					}
					q := strings.ToLower(strings.TrimSpace(in.Query))
					if q == "" {
						return tools.Result{Output: "tool_search error: query is required", IsError: true}, nil
					}
					terms := strings.Fields(q)
					var matched []mcpToolEntry
					for _, e := range deferredList {
						hay := strings.ToLower(e.name + " " + e.server + " " + e.original + " " + e.desc)
						ok := true
						for _, t := range terms {
							if !strings.Contains(hay, t) {
								ok = false
								break
							}
						}
						if ok {
							matched = append(matched, e)
						}
					}
					if len(matched) == 0 {
						return tools.Result{Output: "no deferred MCP tools match " + in.Query}, nil
					}
					var lines []string
					for _, e := range matched {
						if !registered[e.name] {
							registerMCPToolEntry(reg, e)
							registered[e.name] = true
						}
						lines = append(lines, e.name+" — "+e.desc)
					}
					return tools.Result{Output: strings.Join(lines, "\n")}, nil
				},
			})
		}
	}
	if hashesChanged {
		if err := saveMCPHashes(agentDir, hashes); err != nil {
			warnings = append(warnings, fmt.Sprintf("mcp tool hash state: %v", err))
		}
	}
	return cleanup, warnings, nil
}

// EOF: "mcp_runtime.go"
