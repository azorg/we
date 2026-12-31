// File: "resources.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/agent"
	"github.com/azorg/we/pkg/ext"
)

func pathWithin(root, p string) bool {
	rootAbs, err1 := filepath.Abs(root)
	pAbs, err2 := filepath.Abs(p)
	if err1 != nil || err2 != nil {
		return false
	}
	rel, err := filepath.Rel(rootAbs, pAbs)
	if err != nil {
		return false
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(os.PathSeparator))
}

// resourceScope classifies a resource path as project, user, or global.
func (s *session) resourceScope(path string) string {
	if path == "" {
		return "global"
	}
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	if pathWithin(ws, path) {
		return "project"
	}
	agentDir := s.cfg.EffectiveAgentDir()
	if agentDir != "" && pathWithin(agentDir, path) {
		return "user"
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" && pathWithin(home, path) {
		return "user"
	}
	return "global"
}

// compactResourcePath returns a workspace-relative path or a ~-shortened path.
func (s *session) compactResourcePath(path string) string {
	if path == "" {
		return ""
	}
	if s.opts.WorkDir != "" && pathWithin(s.opts.WorkDir, path) {
		absWS, err1 := filepath.Abs(s.opts.WorkDir)
		absP, err2 := filepath.Abs(path)
		if err1 == nil && err2 == nil {
			if rel, err := filepath.Rel(absWS, absP); err == nil {
				return sanitize(rel)
			}
		}
	}
	return sanitize(displayHomePath(path))
}

func (s *session) resourceRef(path, label string) string {
	scope := s.resourceScope(path)
	compact := s.compactResourcePath(path)
	if compact != "" && compact != "." && compact != label {
		return fmt.Sprintf("%s %s (%s)", scope, label, compact)
	}
	return scope + " " + label
}

// contextResourceItems lists loaded context instructions and roles.
func (s *session) contextResourceItems() []string {
	var items []string
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	if !s.opts.NoContextFiles && s.projectTrusted() {
		seen := map[string]bool{}
		dir := ws
		for {
			for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
				p := filepath.Join(dir, name)
				if seen[p] {
					continue
				}
				seen[p] = true
				if info, err := os.Stat(p); err == nil && !info.IsDir() {
					items = append(items, s.resourceRef(p, name))
				}
			}
			parent := filepath.Dir(dir)
			if parent == dir {
				break
			}
			dir = parent
		}
	}
	agentDir := s.cfg.EffectiveAgentDir()
	var roleRoots []string
	if s.projectTrusted() {
		roleRoots = append(roleRoots, filepath.Join(ws, "agents"))
	}
	if agentDir != "" {
		roleRoots = append(roleRoots, filepath.Join(agentDir, "agents"))
	}
	for _, role := range agent.LoadRoles(roleRoots...) {
		items = append(items, s.resourceRef(role.Path, "role:"+role.Name))
	}
	sort.Strings(items)
	return items
}

// extensionInfosAt lists extensions at a manifest file, extension directory
// or container directory.
func extensionInfosAt(p string) []ext.Info {
	info, err := os.Stat(p)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		base := strings.ToLower(filepath.Base(p))
		if base != "manifest.yaml" && base != "manifest.yml" && base != "manifest.json" {
			return nil
		}
		p = filepath.Dir(p)
	}
	if _, err := os.Stat(ext.ManifestPath(p)); err == nil {
		m, ds, err := ext.Lint(p)
		if err != nil {
			return nil
		}
		it := ext.Info{Name: m.Name, Version: m.Version, Runtime: m.Runtime, Path: p, Valid: len(ds) == 0, Entry: m.Entry}
		if len(ds) > 0 {
			it.ErrorText = ds[0].Message
		}
		return []ext.Info{it}
	}
	return ext.List(p)
}

// canonicalResourcePath resolves a path for alias deduplication between resource roots.
func canonicalResourcePath(path string) string {
	clean := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	return clean
}

// extensionResourceItems lists discovered/explicit extensions and MCP servers.
func (s *session) extensionResourceItems() []string {
	if s.opts.NoTools {
		return nil
	}
	cfgRes := s.cfg.ResolveResources()
	agentDir := cfgRes.AgentDir
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	var items []string
	seen := map[string]bool{}
	seenPaths := map[string]bool{}
	addPath := func(path string) bool {
		key := canonicalResourcePath(path)
		if seenPaths[key] {
			return false
		}
		seenPaths[key] = true
		return true
	}
	add := func(scope, name, runtime, kind string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		key := scope + "\x00" + kind + "\x00" + name
		if seen[key] {
			return
		}
		seen[key] = true
		label := name
		if kind == "mcp" {
			label = "mcp:" + name
		}
		if runtime != "" {
			items = append(items, fmt.Sprintf("%s %s (%s)", scope, label, runtime))
		} else {
			items = append(items, scope+" "+label)
		}
	}
	if !s.opts.NoExtensions {
		type rootSpec struct{ dir, scope string }
		roots := []rootSpec{}
		if cfgRes.ExtensionDir != "" {
			roots = append(roots, rootSpec{cfgRes.ExtensionDir, "user"})
		}
		for _, dir := range cfgRes.ExtensionRoots {
			roots = append(roots, rootSpec{dir, s.resourceScope(dir)})
		}
		if s.projectTrusted() {
			roots = append(roots, rootSpec{filepath.Join(ws, ".we", "ext"), "project"})
		}
		for _, root := range roots {
			for _, it := range ext.List(root.dir) {
				if !it.Valid || !ext.ExtensionEnabled(agentDir, it.Name, cfgRes.Enabled, cfgRes.Disabled) {
					continue
				}
				if !addPath(it.Path) {
					continue
				}
				add(root.scope, it.Name, it.Runtime, "ext")
			}
		}
		for _, p := range cfgRes.ExtensionPaths {
			for _, it := range extensionInfosAt(p) {
				if !it.Valid || !ext.ExtensionEnabled(agentDir, it.Name, cfgRes.Enabled, cfgRes.Disabled) {
					continue
				}
				if !addPath(it.Path) {
					continue
				}
				add(s.resourceScope(it.Path), it.Name, it.Runtime, "ext")
			}
		}
	}
	explicitPaths := append(append([]string(nil), cfgRes.DeclaredExtensionPaths...), s.opts.ExtensionPaths...)
	for _, p := range explicitPaths {
		for _, it := range extensionInfosAt(p) {
			if it.Valid {
				if !addPath(it.Path) {
					continue
				}
				add(s.resourceScope(it.Path), it.Name, it.Runtime, "ext")
			}
		}
	}
	if !s.opts.NoMCP {
		for _, item := range s.opts.MCPResources {
			if strings.TrimSpace(item) != "" {
				items = append(items, sanitize(item))
			}
		}
	}
	sort.Strings(items)
	return items
}

// skillResourceItems lists loaded SKILL.md resources with scope and source.
func (s *session) skillResourceItems() []string {
	var items []string
	for _, sk := range s.skills {
		items = append(items, s.resourceRef(sk.Path, sk.Name))
	}
	sort.Strings(items)
	return items
}

func formatResourceSection(name string, items []string) string {
	if len(items) == 0 {
		return "[" + name + "] none"
	}
	return "[" + name + "] " + strings.Join(items, ", ")
}

// resourceSections returns the [Context], [Extensions], [Skill] lines for the
// startup welcome, always in that order.
func (s *session) resourceSections() []string {
	return []string{
		formatResourceSection("Context", s.contextResourceItems()),
		formatResourceSection("Extensions", s.extensionResourceItems()),
		formatResourceSection("Skill", s.skillResourceItems()),
	}
}

// EOF: "resources.go"
