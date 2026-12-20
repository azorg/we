// File: "ext_runtime.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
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
	return registerExtensionToolsWithPaths(reg, workspace, trusted, nil, false)
}

// explicitExtensionInfos validates explicit --extension/-e paths. Each path
// may be an extension directory (with manifest.yaml/json), its manifest file,
// or a directory containing extension subdirectories.
func explicitExtensionInfos(paths []string) ([]ext.Info, error) {
	var out []ext.Info
	for _, raw := range paths {
		p := strings.TrimSpace(raw)
		if p == "" {
			continue
		}
		info, err := os.Stat(p)
		if err != nil {
			return nil, fmt.Errorf("extension path %q: %w", raw, err)
		}
		if !info.IsDir() {
			base := strings.ToLower(filepath.Base(p))
			if base == "manifest.yaml" || base == "manifest.yml" || base == "manifest.json" {
				p = filepath.Dir(p)
			} else {
				return nil, fmt.Errorf("extension path %q: expected directory or manifest file", raw)
			}
		}
		if _, err := os.Stat(ext.ManifestPath(p)); err == nil {
			m, ds, err := ext.Lint(p)
			if err != nil {
				return nil, fmt.Errorf("extension %q: %w", raw, err)
			}
			if len(ds) > 0 {
				return nil, fmt.Errorf("extension %q invalid: %s", raw, ds[0].Message)
			}
			out = append(out, ext.Info{Name: m.Name, Version: m.Version, Runtime: m.Runtime, Path: p, Valid: true, Entry: m.Entry})
			continue
		}
		found := ext.List(p)
		if len(found) == 0 {
			return nil, fmt.Errorf("extension path %q: manifest not found", raw)
		}
		for _, it := range found {
			if !it.Valid {
				return nil, fmt.Errorf("extension %q invalid: %s", it.Path, it.ErrorText)
			}
			out = append(out, it)
		}
	}
	return out, nil
}

// registerExtensionToolsWithPaths discovers enabled extensions in the user
// store and (for trusted workspaces) the project store unless noDiscovery is
// set, adds explicit extension paths, starts their runtimes, and registers
// advertised tools in reg. Explicit paths load even when discovery is disabled
// or the extension is marked disabled in extensions.yaml.
func registerExtensionToolsWithPaths(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool) (func(), []string, error) {
	return registerExtensionToolsWithTimeout(reg, workspace, trusted, explicitPaths, noDiscovery, 5*time.Second)
}

func registerExtensionToolsWithTimeout(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool, timeout time.Duration) (func(), []string, error) {
	if timeout <= 0 {
		timeout = 5 * time.Second
	}
	agentDir := config.DefaultDir()
	explicitInfos, err := explicitExtensionInfos(explicitPaths)
	if err != nil {
		return nil, nil, err
	}
	explicitByPath := map[string]bool{}
	for _, it := range explicitInfos {
		explicitByPath[it.Path] = true
	}
	var infoList []ext.Info
	if !noDiscovery {
		roots := []string{filepath.Join(agentDir, "ext")}
		if strings.TrimSpace(workspace) != "" && trusted {
			roots = append(roots, filepath.Join(workspace, ".we", "ext"))
		}
		infoList = ext.List(roots...)
	}
	seenPath := map[string]bool{}
	for _, it := range infoList {
		seenPath[it.Path] = true
	}
	for _, it := range explicitInfos {
		if !seenPath[it.Path] {
			seenPath[it.Path] = true
			infoList = append(infoList, it)
		}
	}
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
		if !explicitByPath[it.Path] && !ext.IsEnabled(agentDir, it.Name) {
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
			lr, err := ext.StartLua(it.Path, m, ext.LuaOptions{Timeout: timeout})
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
			ctx, cancel := context.WithTimeout(context.Background(), timeout)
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
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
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
