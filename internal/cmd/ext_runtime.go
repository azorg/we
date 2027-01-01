// File: "ext_runtime.go"

package cmd

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/idxsvc"
	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
)

// editorGrantCheck allows at most one outstanding filesystem check per host.
// The worker never touches the session or the VM, even after a timeout.
type editorGrantCheck chan struct{}

func (gate editorGrantCheck) check(ctx context.Context, verify func() string) string {
	if ctx.Err() != nil {
		return ""
	}
	select {
	case gate <- struct{}{}:
	default:
		return ""
	}
	done := make(chan string, 1)
	go func() {
		defer core.GuardPanic()
		defer close(done)
		result := func() string { defer func() { <-gate }(); return verify() }()
		done <- result
	}()
	select {
	case result := <-done:
		return result
	case <-ctx.Done():
		return ""
	}
}

type extLuaTool struct {
	Name        string
	Description string
	Schema      map[string]any
}

type extCommand struct {
	Name          string
	Description   string
	Subcommands   []ext.CommandSubcommand
	HasCompletion bool
	Complete      func(prior []string, prefix string) []ext.CommandCompletion
	Run           func(args []string) (string, error)
}

type extToolRuntime interface {
	Register(context.Context) (ext.Registration, error)
	Invoke(context.Context, string, map[string]any) (json.RawMessage, error)
	Event(context.Context, string, any) error
	Shutdown(context.Context) error
}

type extRuntimeTarget struct {
	name  string
	rt    extToolRuntime
	hooks map[string]bool
}

type extFlagDecl struct {
	Name        string
	Type        string
	Description string
	Extension   string
	target      *extRuntimeTarget
}

type extLoadResult struct {
	appenders core.RequestAppenders
	filters   []core.ToolFilter
	cleanup   func()
	warnings  []string
	dispatch  func(context.Context, string, any)
	commands  []extCommand
	shortcuts map[string]func(context.Context, ext.ShortcutEditor) (bool, error)
	flags     map[string]*extFlagDecl
	host      *extHost

	voiceReadShortcut string

	// indexRegistry holds the index providers registered by loaded extensions;
	// it is non-nil after registerExtensionToolsFullHost returns.
	indexRegistry *idxsvc.Registry
}

func parseExtCommands(items []any) []extCommand {
	var out []extCommand
	for _, raw := range items {
		m, ok := raw.(map[string]any)
		if !ok {
			continue
		}
		name, _ := m["name"].(string)
		name = strings.TrimSpace(strings.TrimPrefix(name, "/"))
		if name == "" {
			continue
		}
		desc, _ := m["description"].(string)
		hasCompletion, _ := m["completion"].(bool)
		out = append(out, extCommand{Name: name, Description: desc, Subcommands: parseExtSubcommands(m["subcommands"]), HasCompletion: hasCompletion})
	}
	return out
}

var extSubcommandName = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_-]{0,63}$`)

func parseExtSubcommands(raw any) []ext.CommandSubcommand {
	items, _ := raw.([]any)
	var out []ext.CommandSubcommand
	seen := map[string]bool{}
	for _, item := range items[:min(len(items), 32)] {
		entry, _ := item.(map[string]any)
		name, _ := entry["name"].(string)
		if len(name) > 64 || !extSubcommandName.MatchString(name) {
			continue
		}
		key := strings.ToLower(name)
		if seen[key] {
			continue
		}
		seen[key] = true
		desc, _ := entry["description"].(string)
		if len(desc) > 160*utf8.UTFMax || !utf8.ValidString(desc) || utf8.RuneCountInString(desc) > 160 ||
			strings.ContainsFunc(desc, func(r rune) bool { return !unicode.IsPrint(r) }) {
			desc = ""
		}
		out = append(out, ext.CommandSubcommand{Name: name, Description: strings.TrimSpace(desc)})
	}
	return out
}

func hasExtCommand(commands []extCommand, name string) bool {
	for _, c := range commands {
		if c.Name == name {
			return true
		}
	}
	return false
}

func parseExtHookNames(items []any) map[string]bool {
	out := map[string]bool{}
	for _, raw := range items {
		switch v := raw.(type) {
		case string:
			if name := strings.TrimSpace(v); name != "" {
				out[name] = true
			}
		case map[string]any:
			if name, _ := v["name"].(string); strings.TrimSpace(name) != "" {
				out[strings.TrimSpace(name)] = true
			}
		}
	}
	return out
}

const maxExtRecoveryHookBytes = 2 << 10

func readExtRecoveryHook(path string, m ext.Manifest) ([]byte, error) {
	raw, ok := m.Provides[ext.LuaRecoveryManifestKey]
	if !ok {
		return nil, errors.New("missing recovery-proposal hook file")
	}
	name, ok := raw.(string)
	if !ok {
		return nil, errors.New("recovery-proposal hook file must be a string")
	}
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsRune(name, 0) {
		return nil, errors.New("invalid recovery-proposal hook file")
	}
	if filepath.IsAbs(name) || filepath.VolumeName(name) != "" {
		return nil, errors.New("recovery-proposal hook file must be local")
	}
	rel := filepath.FromSlash(name)
	if !filepath.IsLocal(rel) {
		return nil, errors.New("recovery-proposal hook file must be local")
	}
	target := filepath.Join(path, rel)
	if rel, err := filepath.Rel(path, target); err != nil || !filepath.IsLocal(rel) {
		return nil, errors.New("recovery-proposal hook file must be local")
	}
	resolved, err := filepath.EvalSymlinks(target)
	if err != nil || resolved != filepath.Clean(target) {
		return nil, errors.New("recovery-proposal hook file must not be a symlink")
	}
	info, err := os.Lstat(target)
	if err != nil || !info.Mode().IsRegular() {
		return nil, errors.New("recovery-proposal hook file must be regular")
	}
	if info.Size() > maxExtRecoveryHookBytes {
		return nil, errors.New("recovery-proposal hook file exceeds 2 KiB")
	}
	// #nosec G304 -- recovery-proposal hook path was cleaned, symlink-checked, stat-ed as a regular file and size-limited above
	file, err := os.Open(target)
	if err != nil {
		return nil, errors.New("cannot read recovery-proposal hook file")
	}
	defer func() { _ = file.Close() }()
	data, err := io.ReadAll(io.LimitReader(file, maxExtRecoveryHookBytes+1))
	if err != nil {
		return nil, errors.New("cannot read recovery-proposal hook file")
	}
	if len(data) > maxExtRecoveryHookBytes {
		return nil, errors.New("recovery-proposal hook file exceeds 2 KiB")
	}
	return data, nil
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
		schema = normalizeToolSchema(schema)
		out = append(out, extLuaTool{Name: strings.TrimSpace(name), Description: desc, Schema: schema})
	}
	return out
}

var extFlagNameRe = regexp.MustCompile(`^--[a-z0-9][a-z0-9-]*$`)

func parseExtFlagName(raw string) (string, bool) {
	name := strings.TrimSpace(raw)
	if name == "" {
		return "", false
	}
	if !strings.HasPrefix(name, "--") {
		name = "--" + strings.TrimLeft(name, "-")
	}
	if !extFlagNameRe.MatchString(name) {
		return "", false
	}
	return name, true
}

func registerExtFlag(res *extLoadResult, host *extHost, target *extRuntimeTarget, extName, rawName, typ, desc string) {
	name, ok := parseExtFlagName(rawName)
	if !ok {
		host.addWarning("extension %q: invalid flag name %q skipped", extName, rawName)
		return
	}
	if existing, exists := res.flags[name]; exists {
		if existing.Extension == extName {
			if existing.Type == "" && typ != "" {
				existing.Type = strings.ToLower(strings.TrimSpace(typ))
			}
			if existing.Description == "" && desc != "" {
				existing.Description = strings.TrimSpace(desc)
			}
			return
		}
		host.addWarning("extension %q: flag %s conflicts with extension %q; skipped", extName, name, existing.Extension)
		return
	}
	if len(res.flags) == 0 {
		res.flags = map[string]*extFlagDecl{}
	}
	res.flags[name] = &extFlagDecl{
		Name: name, Type: strings.ToLower(strings.TrimSpace(typ)),
		Description: strings.TrimSpace(desc), Extension: extName, target: target,
	}
}

func registerExtFlags(res *extLoadResult, host *extHost, target *extRuntimeTarget, m ext.Manifest, items []any) {
	for _, raw := range m.Flags {
		registerExtFlag(res, host, target, m.Name, raw, "", "")
	}
	for _, raw := range items {
		switch v := raw.(type) {
		case string:
			registerExtFlag(res, host, target, m.Name, v, "", "")
		case map[string]any:
			name, _ := v["name"].(string)
			typ, _ := v["type"].(string)
			desc, _ := v["description"].(string)
			if name == "" {
				name, _ = v["flag"].(string)
			}
			registerExtFlag(res, host, target, m.Name, name, typ, desc)
		}
	}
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
	return registerExtensionToolsWithTimeout(reg, workspace, trusted, explicitPaths, noDiscovery, DefaultExtensionTimeout)
}

func registerExtensionToolsWithTimeout(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool, timeout time.Duration) (func(), []string, error) {
	cleanup, warnings, _, err := registerExtensionToolsWithEvents(reg, workspace, trusted, explicitPaths, noDiscovery, timeout)
	return cleanup, warnings, err
}

// registerExtensionToolsWithEvents is the extension loader with a hook
// dispatcher: extensions that advertised hooks in register() receive lifecycle
// and agent events via Event(). Hook errors are isolated and never crash core.
func registerExtensionToolsWithEvents(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool, timeout time.Duration) (func(), []string, func(context.Context, string, any), error) {
	cleanup, warnings, dispatch, _, err := registerExtensionToolsFull(reg, workspace, trusted, explicitPaths, noDiscovery, timeout, nil)
	return cleanup, warnings, dispatch, err
}

func registerExtensionToolsFull(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool, timeout time.Duration, ui ext.UI) (func(), []string, func(context.Context, string, any), []extCommand, error) {
	host := newExtHost(workspace, trusted, timeout, ui)
	res, err := registerExtensionToolsFullHost(reg, workspace, trusted, explicitPaths, noDiscovery, timeout, host)
	if err != nil {
		return nil, nil, nil, nil, err
	}
	return res.cleanup, res.warnings, res.dispatch, res.commands, nil
}

// extensionDiscoveryInfos lists enabled/non-filtered extension Infos used by
// both manifest pre-discovery and the runtime loader.
func extensionDiscoveryInfos(workspace string, trusted bool, explicitPaths []string, noDiscovery bool) ([]ext.Info, map[string]bool, error) {
	cfg, err := config.LoadWorkspace("", workspace, trusted)
	if err != nil {
		cfg = config.Default()
	}
	infos, explicit, _, err := extensionDiscoveryInfosWithConfig(cfg, workspace, trusted, explicitPaths, noDiscovery)
	return infos, explicit, err
}

// canonicalExtensionDiscoveryPath resolves an extension path for alias deduplication.
func canonicalExtensionDiscoveryPath(path string) string {
	clean := filepath.Clean(path)
	if resolved, err := filepath.EvalSymlinks(clean); err == nil {
		return resolved
	}
	return clean
}

// extensionDiscoveryInfosWithConfig lists enabled/non-filtered extension Infos
// using configuration-scoped discovery inputs (effective extension dir,
// extensions.paths, sources/catalogs, packages and enabled/disabled filters).
func extensionDiscoveryInfosWithConfig(cfg config.Config, workspace string, trusted bool, explicitPaths []string, noDiscovery bool) ([]ext.Info, map[string]bool, []string, error) {
	cfgRes := cfg.ResolveResources()
	agentDir := cfgRes.AgentDir
	// extensions.paths merges with explicit CLI paths (explicit CLI first).
	allExplicit := append(append([]string(nil), explicitPaths...), cfgRes.DeclaredExtensionPaths...)
	explicitInfos, err := explicitExtensionInfos(allExplicit)
	if err != nil {
		return nil, nil, nil, err
	}
	explicitByPath := map[string]bool{}
	for _, it := range explicitInfos {
		explicitByPath[canonicalExtensionDiscoveryPath(it.Path)] = true
	}
	var infoList []ext.Info
	var warnings []string
	if !noDiscovery {
		roots := []string{cfgRes.ExtensionDir}
		roots = append(roots, cfgRes.ExtensionRoots...)
		if strings.TrimSpace(workspace) != "" && trusted {
			roots = append(roots, filepath.Join(workspace, ".we", "ext"))
		}
		infoList = ext.List(roots...)
		for _, p := range cfgRes.ExtensionPaths {
			infos, perr := explicitExtensionInfos([]string{p})
			if perr != nil {
				warnings = append(warnings, fmt.Sprintf("extension path %q skipped: %v", p, perr))
				continue
			}
			infoList = append(infoList, infos...)
		}
	}
	seenPath := map[string]bool{}
	for _, it := range infoList {
		seenPath[canonicalExtensionDiscoveryPath(it.Path)] = true
	}
	for _, it := range explicitInfos {
		key := canonicalExtensionDiscoveryPath(it.Path)
		if !seenPath[key] {
			seenPath[key] = true
			infoList = append(infoList, it)
		}
	}
	var filtered []ext.Info
	seenFiltered := map[string]bool{}
	for _, it := range infoList {
		key := canonicalExtensionDiscoveryPath(it.Path)
		if seenFiltered[key] {
			continue
		}
		seenFiltered[key] = true
		if !explicitByPath[key] && !ext.ExtensionEnabled(agentDir, it.Name, cfgRes.Enabled, cfgRes.Disabled) {
			continue
		}
		filtered = append(filtered, it)
	}
	return filtered, explicitByPath, warnings, nil
}

// discoverExtensionManifestProviders loads declarative providers from enabled
// extension manifests without starting extension code, so they are available
// to config/model resolution before the run begins.
func discoverExtensionManifestProviders(workspace string, trusted bool, explicitPaths []string, noDiscovery bool) ([]any, []string, error) {
	infos, _, err := extensionDiscoveryInfos(workspace, trusted, explicitPaths, noDiscovery)
	if err != nil {
		return nil, nil, err
	}
	var out []any
	var warnings []string
	for _, it := range infos {
		if !it.Valid {
			continue
		}
		m, err := ext.LoadManifest(ext.ManifestPath(it.Path))
		if err != nil {
			continue
		}
		out = append(out, ext.ManifestProvides(m, "providers")...)
	}
	return out, warnings, nil
}

// applyManifestProvidersToConfig parses declarative providers from enabled
// extension manifests and adds them to cfg without overriding configured ones.
func applyManifestProvidersToConfig(cfg *config.Config, workspace string, trusted bool, explicitPaths []string, noDiscovery bool) []string {
	if cfg == nil {
		return nil
	}
	raws, _, err := discoverExtensionManifestProviders(workspace, trusted, explicitPaths, noDiscovery)
	if err != nil {
		return []string{fmt.Sprintf("extensions providers: %v", err)}
	}
	var warnings []string
	seen := map[string]bool{}
	for _, raw := range raws {
		name, p, ws, ok := parseExtensionProvider("manifest", raw)
		warnings = append(warnings, ws...)
		if !ok {
			continue
		}
		if seen[name] {
			warnings = append(warnings, fmt.Sprintf("extension provider %q duplicated in manifests; skipped", name))
			continue
		}
		seen[name] = true
		if existing, exists := cfg.Providers[name]; exists {
			if !providerEqual(existing, p) {
				warnings = append(warnings, fmt.Sprintf("extension provider %q conflicts with configured provider; skipped", name))
			}
			continue
		}
		cfg.ProvidersMap()[name] = p
	}
	return warnings
}

// registerExtensionToolsFullHost is the full extension loader with an
// explicit host capability bridge (config/net/model/agent/session/storage/
// events, UI and renderer registrations).
func registerExtensionToolsFullHost(reg *tools.Registry, workspace string, trusted bool, explicitPaths []string, noDiscovery bool, timeout time.Duration, host *extHost) (*extLoadResult, error) {
	if timeout <= 0 {
		timeout = DefaultExtensionTimeout
	}
	if host == nil {
		host = newExtHost(workspace, trusted, timeout, nil)
	}
	host.workspace = workspace
	host.trusted = trusted
	host.timeout = timeout
	cfg, cfgErr := config.LoadWorkspace("", workspace, trusted)
	if cfgErr != nil {
		cfg = config.Default()
	}
	cfgRes := cfg.ResolveResources()
	infoList, _, discoveryWarnings, err := extensionDiscoveryInfosWithConfig(cfg, workspace, trusted, explicitPaths, noDiscovery)
	if err != nil {
		return nil, err
	}
	res := &extLoadResult{flags: map[string]*extFlagDecl{}, host: host}
	indexRegistry := idxsvc.NewRegistry(idxsvc.Options{})
	indexRegistry.SetRoot(workspace)
	indexQuotaBytes := int64(cfg.Index.QuotaMB) << 20
	res.indexRegistry = indexRegistry
	host.setIndexRegistry(indexRegistry)
	editorCheck := make(editorGrantCheck, 1)
	warnings := append([]string(nil), discoveryWarnings...)
	var commands []extCommand
	var runtimes []extToolRuntime
	var logSinks []*extLogSink
	var targetOrder []*extRuntimeTarget
	var recoveryParticipants []string
	cleanup := func() {
		if host.recovery != nil {
			for _, name := range recoveryParticipants {
				host.recovery.Remove(name)
			}
		}
		host.stopSessionTimers()
		for _, rt := range runtimes {
			ctx, cancel := context.WithTimeout(context.Background(), DefaultLuaTimeout)
			_ = rt.Shutdown(ctx)
			cancel()
		}
		for _, sink := range logSinks {
			sink.Close(extLogDrainTimeout)
		}
		host.closeDBs()
	}
	dispatch := func(ctx context.Context, event string, payload any) {
		for _, ht := range targetOrder {
			if !ht.hooks[event] {
				continue
			}
			callCtx, cancel := context.WithTimeout(ctx, DefaultExtensionTimeout)
			func() {
				defer func() { _ = recover() }()
				_ = ht.rt.Event(callCtx, event, payload)
			}()
			cancel()
		}
		host.flushEvents(ctx)
	}
	host.setDispatch(dispatch)
	filterFailure := func() (*extLoadResult, error) {
		cleanup()
		return nil, errors.New("extensions: cannot load declared tool_call_before filter or request appender")
	}
	userCfg, userErr := config.Load("")
	logAgentDir := config.Default().EffectiveAgentDir()
	if userErr == nil {
		logAgentDir = userCfg.EffectiveAgentDir()
	}
	logCfg, _, logErr := welog.LoadConfig(logAgentDir)
	if logErr != nil {
		warnings = append(warnings, fmt.Sprintf("extension logger policy ignored: %v", logErr))
		logCfg = welog.Config{}
	}
	counts := map[string]int{}
	for _, it := range infoList {
		counts[it.Name]++
	}
	used := map[string]bool{}
	for _, it := range infoList {
		m, err := ext.LoadManifest(ext.ManifestPath(it.Path))
		filter := ext.HasToolFilter(m)
		_, appender := m.Permissions["request-append"]
		appender = appender && strings.EqualFold(strings.TrimSpace(m.Runtime), "lua")
		if (filter || appender) && (!it.Valid || err != nil || !strings.EqualFold(strings.TrimSpace(m.Runtime), "lua")) {
			return filterFailure()
		}
		if !it.Valid {
			if strings.TrimSpace(it.ErrorText) != "" {
				warnings = append(warnings, fmt.Sprintf("extension %q skipped: %s", it.Name, it.ErrorText))
			}
			continue
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q manifest: %v", it.Name, err))
			continue
		}
		editorGrants := map[string]func(string) string{}
		for _, capability := range []string{"editor-read", "editor-write", "editor-submit"} {
			if m.Permissions[capability] == true && host.ui != nil && userErr == nil && counts[m.Name] == 1 {
				if grant := host.capabilityGrant(logAgentDir, it.Path, m, capability); grant != nil {
					editorGrants[capability] = grant
				}
			}
		}
		declaresTimers := m.Permissions[sessionTimerCapability] == true
		declaresTasks := m.Permissions["session-tasks"] == true
		declaresRecovery := m.Permissions[ext.LuaRecoveryPermission] == true
		declaresRecoveryHook := parseExtHookNames(ext.ManifestProvides(m, "hooks"))[ext.LuaRecoveryHook]
		m.Permissions = config.ApplyDefaultPermissions(m.Permissions, cfgRes.DefaultPermissions)
		runtimeName := strings.ToLower(strings.TrimSpace(m.Runtime))
		recoveryRegistered := false
		var rt extToolRuntime
		switch runtimeName {
		case "lua":
			caps := host.capabilities(m.Name, m, nil)
			settingsDir := ""
			if len(m.Config) > 0 {
				if counts[m.Name] > 1 {
					cleanup()
					return nil, fmt.Errorf("ambiguous extension settings: %s", m.Name)
				}
				if userErr == nil && installedSettings(userCfg.EffectiveAgentDir(), it.Path, m) {
					settingsDir = userCfg.EffectiveAgentDir()
				}
			}
			if m.Name == "beep" && len(m.Config) > 0 && settingsDir == "" {
				// A project copy must not reach legacy settings by reusing the installed name.
				caps.StorageGet = nil
				caps.StorageSet = nil
			}
			if m.Permissions["log"] == true && counts[m.Name] == 1 && installedSettings(logAgentDir, it.Path, m) {
				sink, sinkErr := newExtensionLogSink(logAgentDir, m, logCfg, host.sessionID)
				if sinkErr != nil {
					warnings = append(warnings, fmt.Sprintf("extension %q logger: %v", m.Name, sinkErr))
				} else {
					caps.Log = sink.Log
					logSinks = append(logSinks, sink)
				}
			}
			luaOpts := ext.LuaOptions{Timeout: timeout, WorkDir: workspace, UI: host.ui, Capabilities: caps, SettingsDir: settingsDir}
			if decl, present, declErr := ext.ManifestIndexDecl(m); declErr == nil && present && m.Permissions["index"] == true {
				wireIndexCapabilities(&caps, &luaOpts, host, logAgentDir, it.Path, m, workspace, decl, indexQuotaBytes, &warnings)
			}
			if counts[m.Name] == 1 && userErr == nil && len(editorGrants) > 0 {
				grants := editorGrants
				luaOpts.EditorGrant = func(permission string) string {
					grant := grants[permission]
					if grant == nil || host.workspace != workspace {
						return ""
					}
					current := host.session()
					if current == nil || current.Header.ID == "" || current.Header.Cwd != workspace {
						return ""
					}
					return grant(workspace)
				}
			}
			if declaresTasks && counts[m.Name] == 1 && userErr == nil && host.timers != nil {
				luaOpts.TaskGrant = host.capabilityGrant(logAgentDir, it.Path, m, "session-tasks")
				if luaOpts.TaskGrant != nil {
					luaOpts.TimerHost = host.timers
				}
			}
			if declaresTimers && counts[m.Name] == 1 && userErr == nil {
				if grant := host.timerGrant(userCfg.EffectiveAgentDir(), it.Path, m); grant != nil {
					luaOpts.TimerHost, luaOpts.TimerGrant = host.timers, grant
					luaOpts.TimerFrontendOwned = true
				}
			}
			var recoveryGrantID string
			var recoveryGrant func(string) string
			var recoveryProgram *ext.LuaRecoveryProgram
			recoveryAdmitted := declaresRecovery && declaresRecoveryHook && host.recovery != nil && counts[m.Name] == 1 && userErr == nil
			if recoveryAdmitted {
				recoveryGrantID, recoveryGrant = host.recoveryGrant(userCfg.EffectiveAgentDir(), it.Path, m)
				if recoveryGrant == nil || recoveryGrantID == "" {
					recoveryAdmitted = false
				}
			}
			if recoveryAdmitted {
				source, readErr := readExtRecoveryHook(it.Path, m)
				if readErr != nil {
					host.recovery.FailClosed()
					warnings = append(warnings, fmt.Sprintf("extension %q recovery hook: %v", m.Name, readErr))
					recoveryAdmitted = false
				} else if program, compileErr := ext.CompileLuaRecoveryProgram(source); compileErr != nil {
					host.recovery.FailClosed()
					warnings = append(warnings, fmt.Sprintf("extension %q recovery hook: %v", m.Name, compileErr))
					recoveryAdmitted = false
				} else {
					recoveryProgram = program
				}
			}
			lr, err := ext.StartLua(it.Path, m, luaOpts)
			if err != nil && (filter || appender) {
				return filterFailure()
			}
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q start: %v", it.Name, err))
				if recoveryAdmitted {
					host.recovery.FailClosed()
					warnings = append(warnings, fmt.Sprintf("extension %q recovery hook: failed closed after start error", m.Name))
				}
				continue
			}
			if luaOpts.TimerHost != nil && luaOpts.TimerGrant != nil {
				host.timers.SetGrant(m.Name, true)
			}
			if recoveryAdmitted {
				if registerErr := host.recovery.Register(m.Name, recoveryProgram, recoveryGrantID, recoveryGrant); registerErr != nil {
					host.recovery.FailClosed()
					warnings = append(warnings, fmt.Sprintf("extension %q recovery hook: %v", m.Name, registerErr))
				} else {
					recoveryRegistered = true
					recoveryParticipants = append(recoveryParticipants, m.Name)
				}
			}
			rt = lr
			if appender {
				res.appenders = append(res.appenders, core.RequestAppender{Name: m.Name, Append: lr.RequestAppend})
			}
			if filter {
				res.filters = append(res.filters, core.ToolFilter{Name: m.Name, Check: lr.FilterToolCall})
			}
		case "go", "python":
			rc, err := ext.StartRuntime(it.Path, m)
			if err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q start: %v", it.Name, err))
				continue
			}
			rc.SetUI(host.ui)
			rc.SetCapabilities(host.capabilities(m.Name, m, rc))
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
		target := &extRuntimeTarget{name: m.Name, rt: rt, hooks: map[string]bool{}}
		targetOrder = append(targetOrder, target)
		ctx, cancel := context.WithTimeout(context.Background(), timeout)
		regResp, err := rt.Register(ctx)
		cancel()
		if (filter || appender) && err != nil {
			return filterFailure()
		}
		if err != nil {
			warnings = append(warnings, fmt.Sprintf("extension %q register: %v", it.Name, err))
			if declaresTimers && host.timers != nil {
				host.timers.SetGrant(m.Name, false)
			}
			if recoveryRegistered && host.recovery != nil {
				host.recovery.Remove(m.Name)
				host.recovery.FailClosed()
				warnings = append(warnings, fmt.Sprintf("extension %q recovery hook: failed closed after register error", m.Name))
				recoveryRegistered = false
			}
			continue
		}
		if hooks := parseExtHookNames(regResp.Hooks); len(hooks) > 0 {
			delete(hooks, ext.ToolFilterHook)
			target.hooks = hooks
		}
		registerExtFlags(res, host, target, m, regResp.Flags)
		if lr, ok := rt.(*ext.LuaRuntime); ok {
			if provider := indexProviderFromLua(m.Name, m, lr, rt, &warnings); provider != nil {
				registerIndexProvider(indexRegistry, provider, m.Name, slices.Contains(cfg.Index.Disabled, provider.Decl().ID), &warnings)
			}
		}
		if lr, ok := rt.(*ext.LuaRuntime); ok && host.ui != nil && counts[m.Name] == 1 && userErr == nil && installedSettings(logAgentDir, it.Path, m) {
			for raw, handler := range lr.ShortcutHandlers() {
				key := config.NormalizeKeyName(raw)
				if res.shortcuts == nil {
					res.shortcuts = make(map[string]func(context.Context, ext.ShortcutEditor) (bool, error))
				}
				if _, conflict := res.shortcuts[key]; conflict || handler == nil {
					res.shortcuts[key] = nil
					warnings = append(warnings, "conflicting extension shortcut disabled")
					continue
				}
				if m.Name == "voice" {
					for _, item := range regResp.Shortcuts {
						decl, _ := item.(map[string]any)
						// Older installed voice versions only advertised a description.
						if decl["key"] == raw && (decl["action"] == "say-read" ||
							decl["action"] == nil && decl["description"] == "Toggle spoken answers") {
							res.voiceReadShortcut = key
						}
					}
				}
				res.shortcuts[key] = func(parent context.Context, editor ext.ShortcutEditor) (bool, error) {
					ctx, cancel := context.WithTimeout(parent, time.Second)
					defer cancel()
					if editor.Prepare == nil {
						return handler(ctx, key)
					}
					id := host.sessionID()
					editor.Recheck = func(ctx context.Context, permission string) string {
						grant := editorGrants[permission]
						if grant == nil || id == "" || host.workspace != workspace {
							return ""
						}
						current := host.session()
						if current == nil || current.Header.ID != id || current.Header.Cwd != workspace {
							return ""
						}
						return editorCheck.check(ctx, func() string {
							return grant(workspace)
						})
					}
					editor.Grant = func(permission string) string { return editor.Recheck(ctx, permission) }
					return handler(ext.WithShortcutEditor(ctx, editor), key)
				}
			}
		}
		for _, raw := range regResp.Providers {
			_ = host.registerProvider(m.Name, raw, nil)
		}
		for _, raw := range regResp.Renderers {
			host.registerRenderer(m.Name, raw, rt)
		}
		for _, cmd := range parseExtCommands(regResp.Commands) {
			if cmd.Name == "" || hasExtCommand(commands, cmd.Name) {
				continue
			}
			cmdRuntime := rt
			cmdName := cmd.Name
			var complete func(prior []string, prefix string) []ext.CommandCompletion
			if cmd.HasCompletion {
				complete = func(prior []string, prefix string) []ext.CommandCompletion {
					limit := ext.DefaultCommandCompletionTimeout
					if timeout > 0 && timeout < limit {
						limit = timeout
					}
					ctx, cancel := context.WithTimeout(context.Background(), limit)
					defer cancel()
					raw, err := cmdRuntime.Invoke(ctx, ext.CommandCompletionInvokeName(cmdName), map[string]any{
						"args": append([]string(nil), prior...), "prefix": prefix,
					})
					if err != nil {
						return nil
					}
					var value any
					if json.Unmarshal(raw, &value) != nil {
						return nil
					}
					return ext.ParseCommandCompletions(value)
				}
			}
			commands = append(commands, extCommand{Name: cmdName, Description: cmd.Description, Subcommands: cmd.Subcommands, HasCompletion: cmd.HasCompletion, Complete: complete, Run: func(args []string) (string, error) {
				ctx, cancel := context.WithTimeout(context.Background(), timeout)
				defer cancel()
				raw, err := cmdRuntime.Invoke(ctx, "command:"+cmdName, map[string]any{"args": args})
				host.flushEvents(ctx)
				if err != nil {
					return "", err
				}
				var s string
				if json.Unmarshal(raw, &s) == nil {
					return s, nil
				}
				return string(raw), nil
			}})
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
			if err := validateToolSchema(t.Schema); err != nil {
				warnings = append(warnings, fmt.Sprintf("extension %q: tool %q has invalid schema: %v; skipped", it.Name, t.Name, err))
				continue
			}
			used[t.Name] = true
			toolName := t.Name
			desc := strings.TrimSpace(t.Description)
			if desc == "" {
				desc = "extension tool " + toolName + " from " + m.Name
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
					callCtx, cancel := context.WithTimeout(ctx, timeout)
					defer cancel()
					raw, err := runtime.Invoke(callCtx, toolName, args)
					host.flushEvents(callCtx)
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
	indexRegistry.SetPriority(cfg.Index.Priority)
	host.flushEvents(context.Background())
	warnings = append(warnings, host.takeWarnings()...)
	res.cleanup = cleanup
	res.warnings = warnings
	res.dispatch = dispatch
	res.commands = commands
	return res, nil
}

// applyProvidersToConfig merges registered extension providers into cfg
// without overriding configured providers. It returns warnings for conflicts.
func (h *extHost) applyProvidersToConfig(cfg *config.Config) []string {
	if h == nil || cfg == nil {
		return nil
	}
	h.providersMu.Lock()
	names := make([]string, 0, len(h.providers))
	for name := range h.providers {
		names = append(names, name)
	}
	sort.Strings(names)
	providers := make([]config.Provider, 0, len(names))
	for _, name := range names {
		providers = append(providers, h.providers[name])
	}
	h.providersMu.Unlock()
	var warnings []string
	for i, name := range names {
		if existing, exists := cfg.Providers[name]; exists {
			if !providerEqual(existing, providers[i]) {
				warnings = append(warnings, fmt.Sprintf("extension provider %q conflicts with configured provider; skipped", name))
			}
			continue
		}
		cfg.ProvidersMap()[name] = providers[i]
	}
	return warnings
}

func providerEqual(a, b config.Provider) bool {
	// #nosec G117 -- APIKeyEnv is an environment variable name, not a secret value
	ja, err1 := json.Marshal(a)
	// #nosec G117 -- APIKeyEnv is an environment variable name, not a secret value
	jb, err2 := json.Marshal(b)
	return err1 == nil && err2 == nil && string(ja) == string(jb)
}

// extFlagValue is one parsed extension flag occurrence from argv.
type extFlagValue struct {
	Name  string
	Value any
	Raw   string
	HasEq bool
}

// extractExtensionFlags removes unknown long flags from args before the
// built-in flag parser runs and returns them for validation after extension
// discovery. Known flags (including `--flag=value` and non-bool values) remain
// in order for the standard flag parser. With interspersed=false scanning
// stops at the first positional argument (matching flag.FlagSet.Parse).
func extractExtensionFlags(fs *flag.FlagSet, args []string, interspersed bool) (remaining []string, deferred []extFlagValue, err error) {
	type boolFlag interface{ IsBoolFlag() bool }
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			remaining = append(remaining, args[i:]...)
			break
		}
		isFlag := strings.HasPrefix(a, "-") && len(a) > 1
		if !isFlag {
			remaining = append(remaining, a)
			if !interspersed {
				remaining = append(remaining, args[i+1:]...)
				break
			}
			continue
		}
		body := strings.TrimLeft(a, "-")
		name, rawVal, hasEq := body, "", false
		if idx := strings.Index(body, "="); idx >= 0 {
			name, rawVal, hasEq = body[:idx], body[idx+1:], true
		}
		isLong := strings.HasPrefix(a, "--") || (strings.HasPrefix(a, "-") && len(name) > 1)
		f := fs.Lookup(name)
		if f != nil {
			remaining = append(remaining, a)
			if hasEq {
				continue
			}
			var isBool bool
			if bf, ok := f.Value.(boolFlag); ok && bf.IsBoolFlag() {
				isBool = true
			}
			if isBool {
				continue
			}
			if i+1 < len(args) {
				i++
				remaining = append(remaining, args[i])
			}
			continue
		}
		if !isLong {
			err = fmt.Errorf("flag provided but not defined: -%s", name)
			return nil, nil, err
		}
		if name == "" || strings.HasPrefix(name, "-") || strings.Contains(name, " ") {
			err = fmt.Errorf("flag provided but not defined: -%s", name)
			return nil, nil, err
		}
		deferred = append(deferred, extFlagValue{Name: "--" + name, Value: !hasEq, Raw: rawVal, HasEq: hasEq})
	}
	return remaining, deferred, nil
}

// validateExtensionFlagConflicts fails closed when an extension declares a
// flag that collides with a built-in CLI flag.
func validateExtensionFlagConflicts(res *extLoadResult, fs *flag.FlagSet, prog string, streams IO) (int, bool) {
	if res == nil || fs == nil {
		return 0, true
	}
	names := make([]string, 0, len(res.flags))
	for name := range res.flags {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		if fs.Lookup(strings.TrimPrefix(name, "--")) != nil {
			outWritef(streams.Stderr, "%s: extension flag %s conflicts with a built-in flag; rename the extension flag or disable the extension\n", prog, name)
			return 2, false
		}
	}
	return 0, true
}

// applyExtensionFlags validates deferred flags against registered extension
// declarations and built-in flag conflicts, then delivers each flag to its
// owner (event "flag" when advertised, otherwise invoke "flag:<name>").
func applyExtensionFlags(ctx context.Context, res *extLoadResult, fs *flag.FlagSet, deferred []extFlagValue, prog string, streams IO) (int, bool) {
	if len(deferred) == 0 {
		return 0, true
	}
	if res == nil {
		res = &extLoadResult{flags: map[string]*extFlagDecl{}}
	}
	for _, fv := range deferred {
		_, ok := res.flags[fv.Name]
		if !ok {
			outWritef(streams.Stderr, "%s: flag provided but not defined: -%s (try --help)\n", prog, strings.TrimPrefix(fv.Name, "--"))
			return 2, false
		}
		if fs != nil && fs.Lookup(strings.TrimPrefix(fv.Name, "--")) != nil {
			outWritef(streams.Stderr, "%s: extension flag %s conflicts with a built-in flag; use a different name or disable the extension\n", prog, fv.Name)
			return 2, false
		}
	}
	for _, fv := range deferred {
		decl := res.flags[fv.Name]
		value := normalizeFlagValue(decl.Type, fv.Raw, fv.Value, fv.HasEq)
		payload := map[string]any{"name": decl.Name, "value": value}
		callCtx, cancel := context.WithTimeout(ctx, DefaultExtensionTimeout)
		var err error
		if decl.target != nil && decl.target.hooks["flag"] {
			// Hook targets receive the flag through the standard event path.
			if res.dispatch != nil {
				res.dispatch(callCtx, "flag", payload)
			} else {
				err = decl.target.rt.Event(callCtx, "flag", payload)
			}
		} else if decl.target != nil {
			func() {
				defer func() {
					if rec := recover(); rec != nil {
						err = fmt.Errorf("runtime panic: %v", rec)
					}
				}()
				_, err = decl.target.rt.Invoke(callCtx, "flag:"+decl.Name, payload)
			}()
		} else {
			err = errors.New("flag has no runtime handler")
		}
		if res.dispatch != nil && (decl.target == nil || !decl.target.hooks["flag"]) {
			// Other extensions may observe flags through the standard hook.
			res.dispatch(callCtx, "flag", payload)
		}
		cancel()
		if res.host != nil {
			res.host.flushEvents(ctx)
		}
		if err != nil {
			outWritef(streams.Stderr, "%s: extension flag %s failed: %v\n", prog, decl.Name, err)
			return 1, false
		}
	}
	return 0, true
}

func normalizeFlagValue(typ, raw string, fallback any, hasEq bool) any {
	if !hasEq {
		return true
	}
	switch typ {
	case "bool":
		switch strings.ToLower(strings.TrimSpace(raw)) {
		case "", "true", "1", "yes", "on":
			return true
		case "false", "0", "no", "off":
			return false
		default:
			return raw
		}
	case "int":
		if n, err := strconv.Atoi(strings.TrimSpace(raw)); err == nil {
			return n
		}
		return raw
	case "float":
		if f, err := strconv.ParseFloat(strings.TrimSpace(raw), 64); err == nil {
			return f
		}
		return raw
	default:
		return raw
	}
}

// executeExtensionCommand resolves a leading `/name` extension command from
// prompt text; it returns (output, true, err) when the command belongs to an
// extension and (,,false) for normal prompts.
func executeExtensionCommand(ctx context.Context, commands []extCommand, prompt string) (string, bool, error) {
	trimmed := strings.TrimSpace(prompt)
	if !strings.HasPrefix(trimmed, "/") {
		return "", false, nil
	}
	fields := strings.Fields(trimmed)
	if len(fields) == 0 {
		return "", false, nil
	}
	name := strings.TrimPrefix(fields[0], "/")
	for _, c := range commands {
		if c.Name == name && c.Run != nil {
			args := fields[1:]
			out, err := c.Run(args)
			return out, true, err
		}
	}
	return "", false, nil
}

// EOF: "ext_runtime.go"

// printExtensionManifestHelp appends manifest-declared extension flags to the
// CLI help output without starting extension code.
func printExtensionManifestHelp(w io.Writer, args []string) {
	ws, err := os.Getwd()
	if err != nil {
		return
	}
	trusted := projectTrusted(ws)
	var paths []string
	noDiscovery := false

	infos, _, err := extensionDiscoveryInfos(ws, trusted, paths, noDiscovery)
	if err != nil {
		return
	}
	var flags []helpFlag
	for _, it := range infos {
		if !it.Valid {
			continue
		}
		m, err := ext.LoadManifest(ext.ManifestPath(it.Path))
		if err != nil {
			continue
		}
		for _, raw := range m.Flags {
			name, ok := parseExtFlagName(raw)
			if !ok {
				continue
			}
			flags = append(flags, helpFlag{
				Name: "-" + strings.TrimPrefix(name, "--"),
				Desc: "extension flag from " + m.Name,
			})
		}
	}
	if len(flags) == 0 {
		return
	}
	sort.Slice(flags, func(i, j int) bool {
		if flags[i].Name == flags[j].Name {
			return flags[i].Desc < flags[j].Desc
		}
		return flags[i].Name < flags[j].Name
	})
	outWriteln(w)
	outWriteln(w, "Extension flags:")
	printHelpFlags(w, flags)
}
