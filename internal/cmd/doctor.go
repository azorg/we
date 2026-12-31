// File: "doctor.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"runtime"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/mcp"
	"github.com/azorg/we/version"
)

type doctorApp struct{}

func (doctorApp) Name() string { return "doctor" }
func (doctorApp) Description() string {
	return "diagnose configuration, providers, permissions and paths"
}

type doctorProvider struct {
	Name       string `json:"name"`
	API        string `json:"api"`
	BaseURL    string `json:"base-url,omitempty"`
	Models     int    `json:"models"`
	Credential bool   `json:"credential"`
	Probe      string `json:"probe,omitempty"`
	ProbeOK    *bool  `json:"probe-ok,omitempty"`
}

type doctorMCP struct {
	Name      string `json:"name"`
	Transport string `json:"transport"`
	Exposure  string `json:"exposure,omitempty"`
	Enabled   bool   `json:"enabled"`
	Status    string `json:"status"`
	Tools     int    `json:"tools,omitempty"`
	Probe     string `json:"probe,omitempty"`
}

// doctorIdx is the index provider section of the doctor report.
type doctorIdx struct {
	Available bool                    `json:"available"`
	Message   string                  `json:"message,omitempty"`
	Providers []idxsvc.ProviderStatus `json:"providers,omitempty"`
}

type doctorReport struct {
	OK          bool             `json:"ok"`
	Version     string           `json:"version"`
	Platform    string           `json:"platform"`
	ConfigPath  string           `json:"config-path,omitempty"`
	AgentDir    string           `json:"agent-dir"`
	Mode        string           `json:"permission-mode"`
	Theme       string           `json:"theme"`
	Providers   []doctorProvider `json:"providers"`
	Permissions struct {
		Path  string `json:"path"`
		Rules int    `json:"rules"`
		Mode  string `json:"mode"`
	} `json:"permissions"`
	Redaction struct {
		Enabled   bool `json:"enabled"`
		Entities  int  `json:"entities"`
		Allowlist int  `json:"allowlist"`
		Tags      int  `json:"tags"`
	} `json:"redaction"`
	SessionDir         string      `json:"session-dir"`
	ExtensionDir       string      `json:"extension-dir"`
	ExtensionRoots     []string    `json:"extension-roots,omitempty"`
	Packages           int         `json:"packages"`
	ExtensionsEnabled  int         `json:"extensions-enabled"`
	ExtensionsDisabled int         `json:"extensions-disabled"`
	Sandbox            string      `json:"sandbox"`
	Idx                doctorIdx   `json:"idx"`
	MCP                []doctorMCP `json:"mcp,omitempty"`
	Warnings           []string    `json:"warnings,omitempty"`
}

func (doctorApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "doctor", args); handled {
		return code
	}
	fs := flag.NewFlagSet("doctor", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var cfgPath, sessionDirFlag string
	var asJSON, probeLocal, probeAPI, probeMCP, strict bool
	fs.StringVar(&cfgPath, "config", "", "config file path")
	fs.StringVar(&sessionDirFlag, "session-dir", "", "session storage directory override")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	fs.BoolVar(&probeLocal, "probe-local", false, "probe local provider endpoints")
	fs.BoolVar(&probeAPI, "probe-api", false, "probe configured API endpoints (no credentials sent)")
	fs.BoolVar(&probeMCP, "probe-mcp", false, "start and probe configured stdio MCP servers")
	fs.BoolVar(&strict, "strict", false, "exit 1 when warnings are present")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we doctor: %v\n", err)
		return 2
	}
	wd, _ := os.Getwd()
	trustedProject := projectTrusted(wd)
	cfg, err := config.LoadWorkspace(cfgPath, wd, trustedProject)
	if err != nil {
		if asJSON {
			_ = writeJSON(streams, map[string]any{"ok": false, "error": err.Error()})
		}
		outWritef(streams.Stderr, "we doctor: %v\n", err)
		return 1
	}
	rep := doctorReport{
		OK:         true,
		Version:    version.BuildInfo(),
		Platform:   runtime.GOOS + "/" + runtime.GOARCH,
		AgentDir:   cfg.EffectiveAgentDir(),
		Mode:       cfg.PermissionMode,
		Theme:      cfg.Theme,
		SessionDir: resolveSessionDir(sessionDirFlag, cfg),
		Sandbox:    tools.SandboxKind(),
	}
	cfgRes := cfg.ResolveResources()
	rep.SessionDir = resolveSessionDir(sessionDirFlag, cfg)
	rep.ExtensionDir = cfgRes.ExtensionDir
	rep.ExtensionRoots = appendUniqueStrings(rep.ExtensionRoots, cfgRes.ExtensionDir)
	rep.ExtensionRoots = appendUniqueStrings(rep.ExtensionRoots, cfgRes.ExtensionRoots...)
	rep.ExtensionRoots = appendUniqueStrings(rep.ExtensionRoots, cfgRes.ExtensionPaths...)
	rep.ExtensionRoots = appendUniqueStrings(rep.ExtensionRoots, cfgRes.DeclaredExtensionPaths...)
	rep.Packages = cfgRes.PackageCount
	rep.ExtensionsEnabled = len(cfgRes.Enabled)
	rep.ExtensionsDisabled = len(cfgRes.Disabled)
	rep.Warnings = append(rep.Warnings, cfgRes.Warnings...)
	agentDir := cfgRes.AgentDir
	if cfgPath != "" {
		rep.ConfigPath = cfgPath
	} else if found := config.Find(config.DefaultDir()); found != "" {
		rep.ConfigPath = found
	} else {
		rep.Warnings = append(rep.Warnings, "no configuration file (zero-config defaults in use)")
	}
	// Providers and credential presence (never values).
	for _, row := range cfg.ListProviders() {
		dp := doctorProvider{Name: row.Name, API: row.API, BaseURL: row.BaseURL, Models: len(row.Models)}
		model := "probe-model"
		if len(row.Models) > 0 {
			model = row.Models[0]
		}
		if resolved, err := cfg.Resolve(row.Name + "/" + model); err == nil {
			if key, err := config.ResolveAPIKey(resolved, agentDir); err == nil && key != "" {
				dp.Credential = true
			}
			if probeAPI || (probeLocal && isLocalURL(row.BaseURL)) {
				if offlineMode() {
					dp.Probe = "offline (skipped)"
				} else {
					ok, status := probeEndpoint(ctx, row.BaseURL)
					dp.Probe = status
					dp.ProbeOK = &ok
					if !ok {
						rep.Warnings = append(rep.Warnings, fmt.Sprintf("provider %s probe failed: %s", row.Name, status))
					}
				}
			}
		}
		if !dp.Credential && (row.API == "anthropic-messages" || row.API == "google-generative-ai") {
			rep.Warnings = append(rep.Warnings, fmt.Sprintf("provider %s has no credential configured", row.Name))
		}
		if p, ok := cfg.Providers[row.Name]; ok {
			if p.TLSInsecure {
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("provider %s has tls-insecure enabled: TLS certificate verification is disabled", row.Name))
			}
			for _, id := range row.Models {
				if m, ok := p.Models[id]; ok && m.TLSInsecure {
					rep.Warnings = append(rep.Warnings, fmt.Sprintf("model %s/%s has tls-insecure enabled: TLS certificate verification is disabled", row.Name, id))
				}
			}
		}
		rep.Providers = append(rep.Providers, dp)
	}
	// Permissions store/effective workspace.
	permSvc, permErr := perm.NewService(agentDir, wd)
	if permErr == nil {
		rep.Permissions.Path = perm.StorePath(agentDir)
		rep.Permissions.Mode = string(rep.Mode)
		if entries, err := permSvc.List(); err == nil {
			rep.Permissions.Rules = len(entries)
		}
	}
	// MCP servers (project overlay only for trusted workspaces).
	if mcpCfg, mcpWarnings, err := effectiveMCPForToolsTrustedOptionsWithConfig(cfg, wd, trustedProject, false); err != nil {
		rep.Warnings = append(rep.Warnings, "mcp config: "+err.Error())
	} else {
		rep.Warnings = append(rep.Warnings, mcpWarnings...)
		for _, name := range mcpCfg.Names() {
			srv := mcpCfg.Servers[name]
			entry := doctorMCP{Name: name, Enabled: srv.IsEnabled(), Exposure: srv.Exposure, Status: "configured"}
			if strings.TrimSpace(srv.Command) != "" {
				entry.Transport = "stdio"
			} else {
				entry.Transport = "http"
			}
			if err := mcp.Validate(name, srv); err != nil {
				entry.Status = "invalid"
				rep.Warnings = append(rep.Warnings, fmt.Sprintf("mcp server %s: %v", name, err))
			} else if !entry.Enabled {
				entry.Status = "disabled"
			} else if probeMCP {
				entry = probeMCPServer(ctx, entry, srv)
				if entry.Status != "ok" {
					rep.Warnings = append(rep.Warnings, fmt.Sprintf("mcp server %s: %s", name, entry.Probe))
				}
			}
			rep.MCP = append(rep.MCP, entry)
		}
	}
	// Index providers state (no build, scan or cache access by the host).
	idxRoot := idxFindRoot(wd)
	if reg, cleanup, warnings, ierr := idxLoadFacade(idxRoot); ierr != nil {
		rep.Idx.Message = idxsvc.RedactText(ierr.Error())
		rep.Warnings = append(rep.Warnings, "idx: "+rep.Idx.Message)
	} else {
		if cleanup != nil {
			defer cleanup()
		}
		for _, w := range warnings {
			rep.Warnings = append(rep.Warnings, "idx: "+w)
		}
		if reg != nil && reg.HasActive() {
			rep.Idx.Available = true
			res, rerr := reg.Run(ctx, idxsvc.Request{Action: "stats"})
			if rerr != nil {
				rep.Idx.Message = idxsvc.RedactText(rerr.Error())
				rep.Warnings = append(rep.Warnings, "idx: "+rep.Idx.Message)
			} else {
				rep.Idx.Providers = res.Providers
			}
		} else {
			rep.Idx.Message = idxsvc.NoProviderDiagnostic
		}
	}
	// Redaction.
	rep.Redaction.Enabled = cfg.Redaction.EffectivePolicy() != config.RedactionPolicySend
	rep.Redaction.Entities = len(cfg.Redaction.Entities)
	rep.Redaction.Allowlist = len(cfg.Redaction.Allowlist)
	rep.Redaction.Tags = len(cfg.Redaction.Tags)
	if cfg.Redaction.EffectivePolicy() == config.RedactionPolicySend {
		rep.Warnings = append(rep.Warnings, "redaction policy is send; sensitive data may be sent to LLM providers without prompting")
	}
	if len(rep.Warnings) > 0 {
		rep.OK = true // diagnostics succeeded; warnings are not failures
	}
	if asJSON {
		code := writeJSON(streams, rep)
		if code == 0 && strict && len(rep.Warnings) > 0 {
			return 1
		}
		return code
	}
	outWritef(streams.Stdout, "we %s\n", rep.Version)
	outWritef(streams.Stdout, "platform: %s\n", rep.Platform)
	if rep.ConfigPath != "" {
		outWritef(streams.Stdout, "config: %s\n", rep.ConfigPath)
	} else {
		outWriteln(streams.Stdout, "config: none (zero-config defaults)")
	}
	outWritef(streams.Stdout, "agent-dir: %s\n", rep.AgentDir)
	outWritef(streams.Stdout, "permission-mode: %s\n", rep.Mode)
	outWritef(streams.Stdout, "theme: %s\n", rep.Theme)
	outWritef(streams.Stdout, "session-dir: %s\n", rep.SessionDir)
	outWritef(streams.Stdout, "extension-dir: %s\n", rep.ExtensionDir)
	outWritef(streams.Stdout, "extension-roots: %s\n", strings.Join(rep.ExtensionRoots, ", "))
	outWritef(streams.Stdout, "packages: %d\n", rep.Packages)
	outWritef(streams.Stdout, "extensions: enabled=%d disabled=%d\n", rep.ExtensionsEnabled, rep.ExtensionsDisabled)
	outWritef(streams.Stdout, "redaction: enabled=%v entities=%d allowlist=%d tags=%d\n",
		rep.Redaction.Enabled, rep.Redaction.Entities, rep.Redaction.Allowlist, rep.Redaction.Tags)
	outWritef(streams.Stdout, "permissions: path=%s rules=%d\n", rep.Permissions.Path, rep.Permissions.Rules)
	outWritef(streams.Stdout, "sandbox: %s\n", rep.Sandbox)
	if rep.Idx.Available && len(rep.Idx.Providers) > 0 {
		outWriteln(streams.Stdout, "idx:")
		for _, p := range rep.Idx.Providers {
			outWritef(streams.Stdout, "  %s: status=%s state=%s files=%d records=%d db-bytes=%d\n",
				p.ID, p.Status, p.State, p.Files, p.Records, p.DBBytes)
		}
	} else {
		msg := rep.Idx.Message
		if msg == "" {
			msg = idxsvc.NoProviderDiagnostic
		}
		outWritef(streams.Stdout, "idx: %s\n", msg)
	}
	if len(rep.MCP) > 0 {
		outWriteln(streams.Stdout, "mcp:")
		for _, m := range rep.MCP {
			probe := ""
			if m.Probe != "" {
				probe = " probe=" + m.Probe
			}
			if m.Tools > 0 {
				probe += fmt.Sprintf(" tools=%d", m.Tools)
			}
			outWritef(streams.Stdout, "  %s transport=%s enabled=%v status=%s%s\n",
				m.Name, m.Transport, m.Enabled, m.Status, probe)
		}
	}
	outWriteln(streams.Stdout, "providers:")
	for _, p := range rep.Providers {
		probe := ""
		if p.ProbeOK != nil {
			probe = fmt.Sprintf(" probe=%v(%s)", *p.ProbeOK, p.Probe)
		}
		outWritef(streams.Stdout, "  %s api=%s base-url=%s models=%d credential=%v%s\n",
			p.Name, p.API, p.BaseURL, p.Models, p.Credential, probe)
	}
	for _, w := range rep.Warnings {
		outWritef(streams.Stderr, "warning: %s\n", w)
	}
	if strict && len(rep.Warnings) > 0 {
		return 1
	}
	return 0
}

func isLocalURL(raw string) bool {
	u, err := url.Parse(raw)
	if err != nil {
		return false
	}
	host := strings.ToLower(u.Hostname())
	return host == "localhost" || host == "127.0.0.1" || host == "::1"
}

func probeEndpoint(ctx context.Context, base string) (bool, string) {
	if strings.TrimSpace(base) == "" {
		return false, "empty base-url"
	}
	pctx, cancel := context.WithTimeout(ctx, DefaultHTTPProbeTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(pctx, http.MethodGet, base, nil)
	if err != nil {
		return false, "invalid url"
	}
	resp, err := (&http.Client{Timeout: DefaultHTTPProbeTimeout}).Do(req)
	if err != nil {
		return false, "unreachable"
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= DefaultProbeServerErrorMin {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return true, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

func probeMCPServer(ctx context.Context, entry doctorMCP, srv mcp.Server) doctorMCP {
	client, err := mcp.StartClient(srv)
	if err != nil {
		entry.Status = "error"
		entry.Probe = "start failed"
		return entry
	}
	defer func() { _ = client.Close() }()
	pctx, cancel := context.WithTimeout(ctx, DefaultMCPProbeTimeout)
	defer cancel()
	if _, err := client.Initialize(pctx); err != nil {
		entry.Status = "error"
		entry.Probe = "initialize failed"
		return entry
	}
	tools, err := client.ListTools(pctx)
	if err != nil {
		entry.Status = "error"
		entry.Probe = "tools/list failed"
		return entry
	}
	entry.Status = "ok"
	entry.Tools = len(tools)
	entry.Probe = "initialize+tools/list ok"
	return entry
}

// EOF: "doctor.go"
