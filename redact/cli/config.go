// File: "config.go"

package redactcli

import (
	"errors"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/trust"
	redactcfg "github.com/azorg/we/redact/config"
)

// loadConfig resolves the effective configuration using the same precedence
// and project-trust rule as we.
func loadConfig(opts options) (config.Config, error) {
	explicit := strings.TrimSpace(opts.configPath)
	if explicit == "" {
		explicit = expandUserPath(strings.TrimSpace(os.Getenv("WE_REDACT_CONFIG")))
	}
	if explicit != "" {
		// #nosec G703 -- explicit --config path from the CLI argument
		info, err := os.Stat(explicit)
		if err != nil {
			return config.Config{}, errors.New("cannot open configuration file")
		}
		if info.IsDir() {
			return config.Config{}, errors.New("configuration path is a directory")
		}
		cfg, err := config.Load(explicit)
		if err != nil {
			return config.Config{}, err
		}
		return cfg, nil
	}
	base, err := config.Load("")
	if err != nil {
		return config.Config{}, err
	}
	wd, err := os.Getwd()
	if err != nil {
		return config.Config{}, errors.New("cannot resolve working directory")
	}
	if projectTrusted(base, wd) {
		cfg, err := config.LoadWorkspace("", wd, true)
		if err != nil {
			return config.Config{}, err
		}
		return cfg, nil
	}
	return base, nil
}

// projectTrusted mirrors the we project trust decision without prompting.
func projectTrusted(cfg config.Config, workspace string) bool {
	decision, err := trust.Get(cfg.EffectiveAgentDir(), workspace)
	if err == nil && decision == trust.Trusted {
		return true
	}
	if err != nil || decision == trust.Ask {
		switch strings.ToLower(strings.TrimSpace(cfg.DefaultProjectTrust)) {
		case "trusted":
			return true
		case "denied":
			return false
		}
	}
	return false
}

// applyOptions builds engine options from the effective configuration and
// applies command-line overrides. The base mapping is shared with we.
func applyOptions(cfg config.Config, opts options) redact.Options {
	out := redactcfg.Options(cfg)
	out.Enabled = true
	out.Policy = redact.PolicyMask
	if wd, err := os.Getwd(); err == nil {
		out.Workspace = wd
	}
	if opts.styleSet {
		out.Style = opts.style
	}
	if opts.entitiesSet {
		out.Entities = append([]string(nil), opts.entities...)
	}
	if len(opts.allow) > 0 {
		out.Allowlist = append(append([]string(nil), out.Allowlist...), opts.allow...)
	}
	if len(opts.tags) > 0 {
		tags := make(map[string]string, len(out.Tags)+len(opts.tags))
		for k, v := range out.Tags {
			tags[k] = v
		}
		for k, v := range opts.tags {
			tags[k] = v
		}
		out.Tags = tags
	}
	markers := redact.DefaultMarkers()
	if out.Markers != nil {
		markers = *out.Markers
	}
	if opts.markers != nil {
		markers.Enabled = *opts.markers
	}
	if opts.markerPrefix != nil {
		markers.Prefix = *opts.markerPrefix
	}
	if opts.markerClose != nil {
		markers.Close = *opts.markerClose
	}
	if opts.markerEscape != nil {
		markers.Escape = *opts.markerEscape
	}
	out.Markers = &markers
	return out
}

// EOF: "config.go"
