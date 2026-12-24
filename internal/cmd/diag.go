// File: "diag.go"

package cmd

import (
	"archive/tar"
	"compress/gzip"
	"context"
	"encoding/json"
	"flag"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/mcp"
	"github.com/azorg/we/version"
)

// diagApp implements `we diag`: an explicit, secret-free diagnostic bundle.
type diagApp struct{}

// Name implements App.
func (diagApp) Name() string { return "diag" }

// Description implements App.
func (diagApp) Description() string {
	return "create a diagnostic bundle (version, sanitized report, recent audit entries)"
}

type diagReport struct {
	Version     string         `json:"version"`
	Platform    string         `json:"platform"`
	Mode        string         `json:"permission-mode"`
	Theme       string         `json:"theme"`
	Sandbox     string         `json:"sandbox"`
	Redaction   bool           `json:"redaction-enabled"`
	RedactCount int            `json:"redaction-tags"`
	Providers   []diagProvider `json:"providers"`
	MCP         []diagMCP      `json:"mcp,omitempty"`
	Rules       int            `json:"permission-rules"`
	Warnings    []string       `json:"warnings,omitempty"`
	AuditCount  int            `json:"audit-entries"`
}

type diagProvider struct {
	Name       string `json:"name"`
	API        string `json:"api"`
	Models     int    `json:"models"`
	Credential bool   `json:"credential"`
}

type diagMCP struct {
	Name      string `json:"name"`
	Transport string `json:"transport"`
	Enabled   bool   `json:"enabled"`
}

func buildDiagReport() diagReport {
	wd, _ := os.Getwd()
	cfg, err := config.LoadWorkspace("", wd, projectTrusted(wd))
	if err != nil {
		cfg = config.Default()
	}
	rep := diagReport{
		Version:     version.BuildInfo(),
		Platform:    runtime.GOOS + "/" + runtime.GOARCH,
		Mode:        cfg.PermissionMode,
		Theme:       cfg.Theme,
		Sandbox:     tools.SandboxKind(),
		Redaction:   cfg.Redaction.EffectivePolicy() != config.RedactionPolicySend,
		RedactCount: len(cfg.Redaction.Tags),
		Warnings:    cfg.Warnings,
	}
	for _, row := range cfg.ListProviders() {
		dp := diagProvider{Name: row.Name, API: row.API, Models: len(row.Models)}
		ref := row.Name
		if len(row.Models) > 0 {
			ref = row.Name + "/" + row.Models[0]
		}
		if resolved, err := cfg.Resolve(ref); err == nil {
			if key, err := config.ResolveAPIKey(resolved, config.DefaultDir()); err == nil && strings.TrimSpace(key) != "" {
				dp.Credential = true
			}
		}
		rep.Providers = append(rep.Providers, dp)
	}
	if svc, err := perm.NewService(perm.DefaultDir(), wd); err == nil {
		if entries, err := svc.List(); err == nil {
			rep.Rules = len(entries)
		}
	}
	if mcfg, err := mcp.Effective("", wd); err == nil {
		for _, name := range mcfg.Names() {
			s := mcfg.Servers[name]
			transport := "stdio"
			if s.URL != "" {
				transport = "http"
			}
			rep.MCP = append(rep.MCP, diagMCP{Name: name, Transport: transport, Enabled: s.IsEnabled()})
		}
	}
	if entries, err := audit.Read(""); err == nil {
		rep.AuditCount = len(entries)
	}
	return rep
}

// Run implements App.
func (diagApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "diag", args); handled {
		return code
	}
	fs := flag.NewFlagSet("diag", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var output string
	fs.StringVar(&output, "output", "", "output .tar.gz path (default we-diag-<timestamp>.tar.gz)")
	if err := parseInterspersed(fs, args); err != nil {
		outWritef(streams.Stderr, "we diag: %v\n", err)
		return 2
	}
	if len(fs.Args()) > 0 {
		outWritef(streams.Stderr, "we diag: unexpected argument %q\n", fs.Args()[0])
		return 2
	}
	if output == "" {
		output = "we-diag-" + time.Now().UTC().Format("20060102T150405Z") + ".tar.gz"
	}
	outWritef(streams.Stderr, "we diag: warning: creating diagnostic bundle with version, platform, sanitized report (no secrets/prompts/raw arguments) and recent audit entries; review before sharing\n")
	rep := buildDiagReport()
	reportJSON, err := json.MarshalIndent(rep, "", "  ")
	if err != nil {
		outWritef(streams.Stderr, "we diag: %v\n", err)
		return 1
	}
	reportJSON = append(reportJSON, '\n')
	auditData, _ := json.Marshal([]audit.Entry{})
	if entries, err := audit.Read(""); err == nil && len(entries) > 0 {
		if len(entries) > DefaultDiagAuditEntries {
			entries = entries[len(entries)-DefaultDiagAuditEntries:]
		}
		if data, err := json.MarshalIndent(entries, "", "  "); err == nil {
			auditData = append(data, '\n')
		}
	}
	readme := []byte("we diagnostic bundle\n\nContains: version/platform, sanitized report (config summary, provider/MCP names and credential presence, permission rule count, sandbox), and recent audit entries (normalized digests only). No API keys, prompts, raw tool arguments, session contents or log files are included.\n")
	if err := writeDiagArchive(output, map[string][]byte{
		"README.txt":  readme,
		"report.json": reportJSON,
		"audit.json":  auditData,
	}); err != nil {
		outWritef(streams.Stderr, "we diag: %v\n", err)
		return 1
	}
	outWritef(streams.Stdout, "diagnostic bundle written: %s\n", output)
	return 0
}

func writeDiagArchive(path string, files map[string][]byte) error {
	dir := filepath.Dir(path)
	if dir != "" && dir != "." {
		if err := os.MkdirAll(dir, DefaultDirPerm); err != nil {
			return err
		}
	}
	tmp := path + ".tmp"
	// #nosec G304 -- diagnostic output path is an explicit CLI path
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|O_NOFOLLOW, DefaultFilePerm)
	if err != nil {
		return err
	}
	gz := gzip.NewWriter(f)
	tw := tar.NewWriter(gz)
	names := []string{"README.txt", "report.json", "audit.json"}
	for _, name := range names {
		data, ok := files[name]
		if !ok {
			continue
		}
		hdr := &tar.Header{Name: name, Mode: int64(DefaultFilePerm), Size: int64(len(data)), ModTime: time.Now().UTC()}
		if err := tw.WriteHeader(hdr); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
		if _, err := tw.Write(data); err != nil {
			_ = tw.Close()
			_ = gz.Close()
			_ = f.Close()
			_ = os.Remove(tmp)
			return err
		}
	}
	if err := tw.Close(); err != nil {
		_ = gz.Close()
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := gz.Close(); err != nil {
		_ = f.Close()
		_ = os.Remove(tmp)
		return err
	}
	if err := f.Close(); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Chmod(tmp, DefaultFilePerm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	return os.Rename(tmp, path)
}

// EOF: "diag.go"
