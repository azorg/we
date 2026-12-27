// File: "resources.go"

package config

import (
	"encoding/json"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	yaml "github.com/goccy/go-yaml"
)

// ExpandUserPath expands a leading ~ or ~/ component to the user home
// directory and trims surrounding whitespace.
func ExpandUserPath(raw string) string {
	p := strings.TrimSpace(raw)
	if p == "" {
		return ""
	}
	if p != "~" && !strings.HasPrefix(p, "~/") {
		return p
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return p
	}
	if p == "~" {
		return home
	}
	return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(p, "~/")))
}

// EffectiveAgentDir returns the effective agent directory: WE_AGENT_DIR
// (also set by --agent-dir) wins, then paths.agent-dir, then the default
// ~/.we. The configuration file location itself is unchanged by
// paths.agent-dir.
func (c Config) EffectiveAgentDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return ExpandUserPath(dir)
	}
	if dir := ExpandUserPath(c.Paths.AgentDir); dir != "" {
		return dir
	}
	return DefaultDir()
}

// EffectiveExtensionDir returns the effective user extension discovery
// directory: extensions.dir > paths.extension-dir > <agentDir>/ext.
func (c Config) EffectiveExtensionDir() string {
	for _, raw := range []string{c.Extensions.Dir, c.Paths.ExtensionDir} {
		if dir := ExpandUserPath(raw); dir != "" {
			return dir
		}
	}
	return filepath.Join(c.EffectiveAgentDir(), "ext")
}

// CapabilityPermissionNames lists the capability names recognized by the
// extension runtimes and host capability bridge.
func CapabilityPermissionNames() []string {
	return []string{"fs", "net", "exec", "secrets", "model", "agent", "session", "storage", "events", "ui", "config"}
}

func capabilityPermissionSet() map[string]bool {
	set := map[string]bool{}
	for _, name := range CapabilityPermissionNames() {
		set[name] = true
	}
	return set
}

// NormalizeDefaultPermissions validates configured default capability names,
// returning the recognized lowercase names and a warning for each unknown
// entry (unknown names are never granted).
func NormalizeDefaultPermissions(raw []string) ([]string, []string) {
	valid := capabilityPermissionSet()
	seen := map[string]bool{}
	var names, warnings []string
	for _, entry := range raw {
		name := strings.ToLower(strings.TrimSpace(entry))
		if name == "" {
			continue
		}
		if !valid[name] {
			warnings = append(warnings, fmt.Sprintf("extensions.default-permissions: unknown capability %q ignored", entry))
			continue
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		names = append(names, name)
	}
	return names, warnings
}

// ApplyDefaultPermissions merges configured default capability names into
// manifest permissions. Manifest entries win; defaults only add absent
// recognized capability keys and never widen to unknown names.
func ApplyDefaultPermissions(perms map[string]any, defaults []string) map[string]any {
	valid := capabilityPermissionSet()
	out := make(map[string]any, len(perms)+len(defaults))
	for k, v := range perms {
		out[k] = v
	}
	for _, raw := range defaults {
		name := strings.ToLower(strings.TrimSpace(raw))
		if name == "" || !valid[name] {
			continue
		}
		if _, exists := out[name]; exists {
			continue
		}
		out[name] = true
	}
	return out
}

// ResolvedResources holds local resource locations derived from the
// pi-compatible configuration keys (extensions, paths, packages and the
// skills/prompts/themes lists).
type ResolvedResources struct {
	// AgentDir is the effective agent directory for state, sessions and resources.
	AgentDir string

	// ExtensionDir is the effective user extension discovery directory.
	ExtensionDir string

	// ExtensionRoots are additional local container directories scanned for extensions.
	ExtensionRoots []string

	// ExtensionPaths are additional local extension directories/manifests discovered from config sources, catalogs and packages.
	ExtensionPaths []string

	// DeclaredExtensionPaths are extensions.paths entries with explicit -e semantics.
	DeclaredExtensionPaths []string

	// Enabled and Disabled are the config-level extension enable/disable lists.
	Enabled  []string
	Disabled []string

	// DefaultPermissions are the validated default capability names.
	DefaultPermissions []string

	// SkillPaths, PromptPaths and ThemePaths are explicit config resource paths.
	SkillPaths  []string
	PromptPaths []string
	ThemePaths  []string

	// PackageSkills, PackagePrompts and PackageThemes are package-discovered resource paths.
	PackageSkills  []string
	PackagePrompts []string
	PackageThemes  []string

	// PackageCount is the number of resolved local package directories.
	PackageCount int

	// Warnings lists skipped non-local sources, missing paths and unknown permissions.
	Warnings []string
}

type piPackageManifest struct {
	Pi *piPackageSpec `json:"pi"`
}

type piPackageSpec struct {
	Extensions *[]string `json:"extensions"`
	Skills     *[]string `json:"skills"`
	Prompts    *[]string `json:"prompts"`
	Themes     *[]string `json:"themes"`
}

type resourceCandidate struct {
	path string
	rel  string
	name string
	base string
}

// isRemoteExtensionSource reports whether a configured extension/package
// source is non-local (npm, git, http(s) or ssh); we never fetches these.
func isRemoteExtensionSource(spec string) bool {
	low := strings.ToLower(strings.TrimSpace(spec))
	for _, prefix := range []string{"npm:", "git:", "git@", "http://", "https://", "ssh://", "git://"} {
		if strings.HasPrefix(low, prefix) {
			return true
		}
	}
	return false
}

func isExtensionManifestName(name string) bool {
	switch strings.ToLower(name) {
	case "manifest.yaml", "manifest.yml", "manifest.json":
		return true
	}
	return false
}

func hasExtensionManifest(dir string) bool {
	for _, name := range []string{"manifest.yaml", "manifest.yml", "manifest.json"} {
		info, err := os.Stat(filepath.Join(dir, name))
		if err == nil && !info.IsDir() {
			return true
		}
	}
	return false
}

func resourceFileExists(p string) bool {
	info, err := os.Stat(p)
	return err == nil && !info.IsDir()
}

func appendUniquePath(list []string, p string) []string {
	for _, item := range list {
		if item == p {
			return list
		}
	}
	return append(list, p)
}

// ResolveResources resolves the effective local resource locations from the
// configuration. Non-local package/source specs are skipped with warnings.
func (c Config) ResolveResources() ResolvedResources {
	res := ResolvedResources{
		AgentDir:     c.EffectiveAgentDir(),
		ExtensionDir: c.EffectiveExtensionDir(),
		Enabled:      append([]string(nil), c.Extensions.Enabled...),
		Disabled:     append([]string(nil), c.Extensions.Disabled...),
	}
	res.DefaultPermissions, res.Warnings = NormalizeDefaultPermissions(c.Extensions.DefaultPermissions)

	for _, raw := range c.Extensions.Paths {
		if p := ExpandUserPath(raw); p != "" {
			res.DeclaredExtensionPaths = appendUniquePath(res.DeclaredExtensionPaths, p)
		}
	}
	for _, raw := range c.Skills {
		if p := ExpandUserPath(raw); p != "" {
			res.SkillPaths = appendUniquePath(res.SkillPaths, p)
		}
	}
	for _, raw := range c.Prompts {
		if p := ExpandUserPath(raw); p != "" {
			res.PromptPaths = appendUniquePath(res.PromptPaths, p)
		}
	}
	for _, raw := range c.Themes {
		if p := ExpandUserPath(raw); p != "" {
			res.ThemePaths = appendUniquePath(res.ThemePaths, p)
		}
	}

	addDiscoverySource := func(label, raw string) {
		spec := strings.TrimSpace(raw)
		if spec == "" {
			return
		}
		if isRemoteExtensionSource(spec) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s %q skipped: non-local source is not supported (no network/Node in we, D-48)", label, spec))
			return
		}
		p := ExpandUserPath(spec)
		info, err := os.Stat(p)
		if err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("%s %q skipped: %v", label, spec, err))
			return
		}
		if info.IsDir() {
			if hasExtensionManifest(p) {
				res.ExtensionPaths = appendUniquePath(res.ExtensionPaths, p)
			} else {
				res.ExtensionRoots = appendUniquePath(res.ExtensionRoots, p)
			}
			return
		}
		if isExtensionManifestName(filepath.Base(p)) {
			res.ExtensionPaths = appendUniquePath(res.ExtensionPaths, p)
			return
		}
		res.Warnings = append(res.Warnings, fmt.Sprintf("%s %q skipped: not an extension directory or manifest", label, spec))
	}
	for _, raw := range c.Extensions.Sources {
		addDiscoverySource("extensions.sources", raw)
	}
	for _, raw := range c.Extensions.Catalogs {
		addDiscoverySource("extensions.catalogs", raw)
	}

	for _, pkg := range c.Packages {
		spec := strings.TrimSpace(pkg.Source)
		if spec == "" {
			continue
		}
		if isRemoteExtensionSource(spec) {
			res.Warnings = append(res.Warnings, fmt.Sprintf("packages source %q skipped: non-local source is not supported (no network/Node in we, D-48)", spec))
			continue
		}
		dir := ExpandUserPath(spec)
		if !filepath.IsAbs(dir) {
			dir = filepath.Join(res.AgentDir, dir)
		}
		info, err := os.Stat(dir)
		if err != nil || !info.IsDir() {
			if err == nil {
				err = fmt.Errorf("not a directory")
			}
			res.Warnings = append(res.Warnings, fmt.Sprintf("package %q skipped: %v", spec, err))
			continue
		}
		res.PackageCount++
		if pkg.Autoload != nil && !*pkg.Autoload {
			continue
		}
		res.addPackageResources(pkg, dir)
	}
	return res
}

// addPackageResources discovers conventional extensions/skills/prompts/themes
// directories and package.json pi manifest entries for one package, applying
// the per-package resource filters.
func (res *ResolvedResources) addPackageResources(pkg PackageConfig, dir string) {
	pkgName := filepath.Base(dir)
	var manifest *piPackageSpec
	// #nosec G304 -- workspace resource file path discovered under the project root
	if data, err := os.ReadFile(filepath.Join(dir, "package.json")); err == nil {
		var mf piPackageManifest
		if err := json.Unmarshal(data, &mf); err != nil {
			res.Warnings = append(res.Warnings, fmt.Sprintf("package %q: package.json: %v", pkgName, err))
		} else {
			manifest = mf.Pi
		}
	} else if !os.IsNotExist(err) {
		res.Warnings = append(res.Warnings, fmt.Sprintf("package %q: package.json: %v", pkgName, err))
	}

	addKind := func(kind, conventional string, manifestList *[]string, filters []string, dst *[]string) {
		var specs []string
		explicit := false
		if manifestList != nil {
			specs = append(specs, (*manifestList)...)
			explicit = true
		} else {
			conv := filepath.Join(dir, conventional)
			if info, err := os.Stat(conv); err != nil || !info.IsDir() {
				return
			}
			specs = []string{conv}
		}
		for _, spec := range specs {
			for _, expanded := range expandPackageSpec(pkgName, dir, spec, explicit, &res.Warnings) {
				for _, cand := range expandResourceCandidates(kind, dir, expanded) {
					if !matchPackageFilters(filters, cand) {
						continue
					}
					*dst = appendUniquePath(*dst, cand.path)
				}
			}
		}
	}

	var extSpec, skillSpec, promptSpec, themeSpec *[]string
	if manifest != nil {
		extSpec, skillSpec, promptSpec, themeSpec = manifest.Extensions, manifest.Skills, manifest.Prompts, manifest.Themes
	}
	addKind("extensions", "extensions", extSpec, pkg.Extensions, &res.ExtensionPaths)
	addKind("skills", "skills", skillSpec, pkg.Skills, &res.PackageSkills)
	addKind("prompts", "prompts", promptSpec, pkg.Prompts, &res.PackagePrompts)
	addKind("themes", "themes", themeSpec, pkg.Themes, &res.PackageThemes)
}

func expandPackageSpec(pkgName, pkgDir, spec string, explicit bool, warnings *[]string) []string {
	spec = strings.TrimSpace(spec)
	if spec == "" {
		return nil
	}
	p := ExpandUserPath(spec)
	if !filepath.IsAbs(p) {
		p = filepath.Join(pkgDir, filepath.FromSlash(p))
	}
	if strings.ContainsAny(spec, "*?[") {
		matches, err := filepath.Glob(p)
		if err != nil {
			*warnings = append(*warnings, fmt.Sprintf("package %q: invalid pattern %q: %v", pkgName, spec, err))
			return nil
		}
		if len(matches) == 0 {
			*warnings = append(*warnings, fmt.Sprintf("package %q: %q matched nothing", pkgName, spec))
			return nil
		}
		sort.Strings(matches)
		return matches
	}
	if _, err := os.Stat(p); err != nil {
		if explicit {
			*warnings = append(*warnings, fmt.Sprintf("package %q: %q not found", pkgName, spec))
		}
		return nil
	}
	return []string{p}
}

func expandResourceCandidates(kind, pkgDir, p string) []resourceCandidate {
	info, err := os.Stat(p)
	if err != nil {
		return nil
	}
	if !info.IsDir() {
		return []resourceCandidate{newResourceCandidate(kind, pkgDir, p)}
	}
	switch kind {
	case "extensions":
		if hasExtensionManifest(p) {
			return []resourceCandidate{newResourceCandidate(kind, pkgDir, p)}
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil
		}
		var out []resourceCandidate
		for _, e := range entries {
			if !e.IsDir() {
				continue
			}
			child := filepath.Join(p, e.Name())
			if hasExtensionManifest(child) {
				out = append(out, newResourceCandidate(kind, pkgDir, child))
			}
		}
		return out
	case "skills":
		if resourceFileExists(filepath.Join(p, "SKILL.md")) {
			return []resourceCandidate{newResourceCandidate(kind, pkgDir, p)}
		}
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil
		}
		var out []resourceCandidate
		for _, e := range entries {
			child := filepath.Join(p, e.Name())
			if e.IsDir() {
				if resourceFileExists(filepath.Join(child, "SKILL.md")) {
					out = append(out, newResourceCandidate(kind, pkgDir, child))
				}
				continue
			}
			if strings.HasSuffix(e.Name(), ".md") {
				out = append(out, newResourceCandidate(kind, pkgDir, child))
			}
		}
		return out
	case "prompts":
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil
		}
		var out []resourceCandidate
		for _, e := range entries {
			if e.IsDir() || !strings.HasSuffix(e.Name(), ".md") {
				continue
			}
			out = append(out, newResourceCandidate(kind, pkgDir, filepath.Join(p, e.Name())))
		}
		return out
	case "themes":
		entries, err := os.ReadDir(p)
		if err != nil {
			return nil
		}
		var out []resourceCandidate
		for _, e := range entries {
			if e.IsDir() {
				continue
			}
			switch strings.ToLower(filepath.Ext(e.Name())) {
			case ".yaml", ".yml", ".json":
				out = append(out, newResourceCandidate(kind, pkgDir, filepath.Join(p, e.Name())))
			}
		}
		return out
	}
	return nil
}

func newResourceCandidate(kind, pkgDir, p string) resourceCandidate {
	rel, err := filepath.Rel(pkgDir, p)
	if err != nil || strings.HasPrefix(rel, "..") {
		rel = filepath.Base(p)
	}
	rel = filepath.ToSlash(rel)
	base := filepath.Base(p)
	if kind == "skills" || kind == "prompts" {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if kind == "themes" {
		base = strings.TrimSuffix(base, filepath.Ext(base))
	}
	name := ""
	switch kind {
	case "extensions":
		name = extensionManifestName(p)
	case "skills":
		file := p
		if info, err := os.Stat(p); err == nil && info.IsDir() {
			file = filepath.Join(p, "SKILL.md")
		}
		name = resourceFrontmatterName(file)
	case "prompts":
		name = resourceFrontmatterName(p)
	case "themes":
		name = base
	}
	if name == "" {
		name = base
	}
	return resourceCandidate{path: p, rel: rel, name: name, base: base}
}

func extensionManifestName(dir string) string {
	for _, name := range []string{"manifest.yaml", "manifest.yml", "manifest.json"} {
		p := filepath.Join(dir, name)
		// #nosec G304 -- workspace resource file path discovered under the project root
		data, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		if strings.HasSuffix(name, ".json") {
			var m struct {
				Name string `json:"name"`
			}
			if err := json.Unmarshal(data, &m); err == nil {
				return strings.TrimSpace(m.Name)
			}
			continue
		}
		var m struct {
			Name string `yaml:"name"`
		}
		if err := yaml.Unmarshal(data, &m); err == nil {
			return strings.TrimSpace(m.Name)
		}
	}
	return ""
}

func resourceFrontmatterName(file string) string {
	// #nosec G304 -- workspace resource file path discovered under the project root
	data, err := os.ReadFile(file)
	if err != nil {
		return ""
	}
	text := strings.ReplaceAll(string(data), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return ""
	}
	rest := text[4:]
	idx := strings.Index(rest, "\n---")
	if idx < 0 {
		return ""
	}
	for _, line := range strings.Split(rest[:idx], "\n") {
		line = strings.TrimSpace(line)
		k, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(k) != "name" {
			continue
		}
		return strings.Trim(strings.TrimSpace(v), `"'`)
	}
	return ""
}

func matchPackageFilters(filters []string, cand resourceCandidate) bool {
	if len(filters) == 0 {
		return true
	}
	for _, raw := range filters {
		f := strings.TrimSpace(raw)
		if f == "" {
			continue
		}
		f = filepath.ToSlash(strings.TrimPrefix(f, "./"))
		if f == cand.rel || f == cand.base || f == cand.name || f == cand.path {
			return true
		}
		if strings.HasPrefix(cand.rel, strings.TrimSuffix(f, "/")+"/") {
			return true
		}
		for _, subject := range []string{cand.rel, cand.base, cand.name} {
			if ok, err := path.Match(f, subject); err == nil && ok {
				return true
			}
		}
	}
	return false
}

// EOF: "resources.go"
