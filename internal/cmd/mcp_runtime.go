// File: "mcp_runtime.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/mcp"
)

// effectiveMCPForTools loads user MCP config and includes the project overlay
// only when the workspace has an explicit trusted decision.
func attachMCPTokens(cfg mcp.Config) mcp.Config {
	for name, srv := range cfg.Servers {
		if strings.TrimSpace(srv.URL) == "" || strings.TrimSpace(srv.AccessToken) != "" {
			continue
		}
		if tok, ok, err := config.LoadOAuthToken(config.DefaultDir(), "mcp:"+name); err == nil && ok {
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
	user, err := mcp.Load(mcp.GlobalPath(config.DefaultDir()))
	if err != nil {
		return mcp.Config{}, err
	}
	if !trusted {
		return attachMCPTokens(user), nil
	}
	proj, err := mcp.Load(mcp.ProjectPath(workspace))
	if err != nil {
		return mcp.Config{}, err
	}
	return attachMCPTokens(mcp.Merge(user, proj)), nil
}

// mcpResourceSummary lists configured enabled MCP servers with scope for the
// TUI startup resource section.
func mcpResourceSummary(workspace string, trusted bool) []string {
	agentDir := config.DefaultDir()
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

func registerMCPToolsWithTrust(reg *tools.Registry, workspace string, trusted bool) (func(), []string, error) {
	cfg, err := effectiveMCPForToolsTrusted(workspace, trusted)
	if err != nil {
		return func() {}, nil, err
	}
	var warnings []string
	var clients []mcp.Client
	cleanup := func() {
		for _, c := range clients {
			_ = c.Close()
		}
	}
	used := map[string]bool{}
	for _, name := range cfg.Names() {
		srv := cfg.Servers[name]
		if !srv.IsEnabled() {
			continue
		}
		exposure := strings.ToLower(strings.TrimSpace(srv.Exposure))
		if exposure == "" {
			exposure = "direct"
		}
		if exposure != "direct" {
			warnings = append(warnings, fmt.Sprintf("mcp server %q: exposure %q not wired into tools yet (use direct)", name, exposure))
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
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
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
		for _, mt := range mcpTools {
			if strings.TrimSpace(mt.Name) == "" {
				continue
			}
			toolName := "mcp__" + sanitizeMCPName(name) + "__" + sanitizeMCPName(mt.Name)
			if used[toolName] {
				warnings = append(warnings, fmt.Sprintf("mcp server %q: duplicate tool name %q skipped", name, mt.Name))
				continue
			}
			used[toolName] = true
			schema := mt.InputSchema
			if schema == nil {
				schema = map[string]any{"type": "object", "properties": map[string]any{}}
			}
			desc := strings.TrimSpace(mt.Description)
			if desc == "" {
				desc = "MCP tool " + mt.Name + " from server " + name
			}
			mcpName := mt.Name
			mc := client
			reg.Register(tools.Tool{
				Name:        toolName,
				Description: desc,
				Schema:      schema,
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
	}
	return cleanup, warnings, nil
}

// EOF: "mcp_runtime.go"
