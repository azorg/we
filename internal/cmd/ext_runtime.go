// File: "ext_runtime.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

type extLuaTool struct {
	Name        string
	Description string
	Schema      map[string]any
}

type extToolRuntime interface {
	Register(context.Context) (ext.Registration, error)
	Invoke(context.Context, string, map[string]any) (json.RawMessage, error)
	Shutdown(context.Context) error
}

func parseExtTools(items []any) []extLuaTool {
	var out []extLuaTool
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		if strings.TrimSpace(name) == "" {
			continue
		}
		desc, _ := m["description"].(string)
		var schema map[string]any
		if v, ok := m["schema"].(map[string]any); ok {
			schema = v
		} else if v, ok := m["input_schema"].(map[string]any); ok {
			schema = v
		} else if v, ok := m["inputSchema"].(map[string]any); ok {
			schema = v
		}
		if schema == nil {
			schema = map[string]any{"type": "object", "properties": map[string]any{}}
		}
		out = append(out, extLuaTool{Name: strings.TrimSpace(name), Description: desc, Schema: schema})
	}
	return out
}

// registerExtensionTools discovers enabled extensions in the user store and
// (for trusted workspaces) the project store, starts Lua runtimes, and
// registers their advertised tools in reg. Failures of one extension are
// returned as warnings so the agent still runs (REQ-E-031).
func registerExtensionTools(reg *tools.Registry, workspace string) (func(), []string, error) {
	return registerExtensionToolsWithTrust(reg, workspace, projectTrusted(workspace))
}

func registerExtensionToolsWithTrust(reg *tools.Registry, workspace string, trusted bool) (func(), []string, error) {
	agentDir := config.DefaultDir()
	roots := []string{filepath.Join(agentDir, "ext")}
	if strings.TrimSpace(workspace) != "" && trusted {
		roots = append(roots, filepath.Join(workspace, ".we", "ext"))
	}
	infoList := ext.List(roots...)
	var warnings []string
	var runtimes []extToolRuntime
	cleanup := func() {
		for _, rt := range runtimes {
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			_ = rt.Shutdown(ctx)
			cancel()
		}
	}
	used := map[string]bool{}
	for _, it := range infoList {
		if !ext.IsEnabled(agentDir, it.Name) {
			continue
		}
		if !it.Valid {
			if strings.TrimSpace(it.ErrorText) != "" {
				warnings = append(warnings, fmt.Sprintf("extension %q skipped: %s", it.Name, it.ErrorText))
			}
			continue
		}
		m, err := ext.LoadManifest(ext.ManifestPath(it.Path))
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q manifest: %v", it.Name, err))
			continue
		}
		runtimeName := strings.ToLower(strings.TrimSpace(m.Runtime))
		var rt extToolRuntime
		switch runtimeName {
		case "lua":
			lr, err := ext.StartLua(it.Path, m, ext.LuaOptions{Timeout: 5 * time.Second})
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q start: %v", it.Name, err))
				continue
			}
			rt = lr
		case "go", "python":
			rc, err := ext.StartRuntime(it.Path, m)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q start: %v", it.Name, err))
				continue
			}
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, err = rc.Initialize(ctx)
			cancel()
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q initialize: %v", it.Name, err))
				_ = rc.Close()
				continue
			}
			rt = rc
		default:
			continue
		}
		runtimes = append(runtimes, rt)
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		regResp, err := rt.Register(ctx)
		cancel()
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q register: %v", it.Name, err))
			continue
		}
		for _, t := range parseExtTools(regResp.Tools) {
			if used[t.Name] {
				warnings = append(warnings, fmt.Sprintf("extension %q: duplicate tool name %q skipped", it.Name, t.Name))
				continue
			}
			if _, exists := reg.Get(t.Name); exists {
				warnings = append(warnings, fmt.Sprintf("extension %q: tool %q conflicts with an existing tool; skipped", it.Name, t.Name))
				continue
			}
			used[t.Name] = true
			toolName := t.Name
			desc := strings.TrimSpace(t.Description)
			if desc == "" {
				desc = "Lua extension tool " + toolName + " from " + m.Name
			}
			runtime := rt
			reg.Register(tools.Tool{
				Name:        toolName,
				Description: desc,
				Schema:      t.Schema,
				Handler: func(ctx context.Context, _ string, input json.RawMessage, _ tools.Policy) (tools.Result, error) {
					args := map[string]any{}
					if len(input) > 0 && strings.TrimSpace(string(input)) != "" {
						if err := json.Unmarshal(input, &args); err != nil {
							return tools.Result{Output: "ext: invalid tool arguments: " + err.Error(), IsError: true}, nil
						}
					}
					raw, err := runtime.Invoke(ctx, toolName, args)
					if err != nil {
						return tools.Result{Output: "ext: " + err.Error(), IsError: true}, nil
					}
					var s string
					if json.Unmarshal(raw, &s) == nil {
						return tools.Result{Output: s}, nil
					}
					return tools.Result{Output: string(raw)}, nil
				},
			})
		}
	}
	return cleanup, warnings, nil
}

// EOF: "ext_runtime.go"
