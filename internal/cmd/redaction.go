// File: "redaction.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

// redactionApp implements `we redaction status|preview|on|off|markers|style`.
type redactionApp struct{}

// Name implements App.
func (redactionApp) Name() string { return "redaction" }

// Description implements App.
func (redactionApp) Description() string {
	return "view or toggle sensitive-data masking and preview masked text"
}

// Run implements App.
func (redactionApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "redaction", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we redaction <status|preview|on|off|markers|style> [options]")
		return 2
	}
	sub := args[0]
	switch sub {
	case "status":
		fs := flag.NewFlagSet("redaction status", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var asJSON bool
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction status: %v\n", err)
			return 2
		}
		cfg, err := config.Load("")
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction status: %v\n", err)
			return 1
		}
		markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
		payload := map[string]any{
			"enabled":   !cfg.Redaction.Disable,
			"entities":  cfg.Redaction.Entities,
			"allowlist": len(cfg.Redaction.Allowlist),
			"tags":      len(cfg.Redaction.Tags),
			"style":     cfg.Redaction.Style,
			"markers": map[string]any{
				"enabled": markersEnabled,
				"prefix":  prefix,
				"close":   closeSeq,
				"escape":  escape,
			},
		}
		if asJSON {
			return writeJSON(streams, payload)
		}
		fmt.Fprintf(streams.Stdout, "redaction: %s\n", enabledWord(!cfg.Redaction.Disable))
		fmt.Fprintf(streams.Stdout, "entities: %s\n", strings.Join(cfg.Redaction.Entities, ","))
		fmt.Fprintf(streams.Stdout, "allowlist: %d\n", len(cfg.Redaction.Allowlist))
		fmt.Fprintf(streams.Stdout, "tags: %d\n", len(cfg.Redaction.Tags))
		fmt.Fprintf(streams.Stdout, "style: %s\n", effectiveStyle(cfg.Redaction.Style))
		fmt.Fprintf(streams.Stdout, "markers: %s prefix=%q close=%q escape=%q\n",
			enabledWord(markersEnabled), prefix, closeSeq, escape)
		return 0
	case "preview":
		fs := flag.NewFlagSet("redaction preview", flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var asJSON bool
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction preview: %v\n", err)
			return 2
		}
		cfg, err := config.Load("")
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction preview: %v\n", err)
			return 1
		}
		text := strings.Join(fs.Args(), " ")
		if strings.TrimSpace(text) == "" {
			data, err := io.ReadAll(streams.Stdin)
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we redaction preview: read stdin: %v\n", err)
				return 1
			}
			text = string(data)
		}
		if text == "" {
			fmt.Fprintln(streams.Stderr, "we redaction preview: text is required")
			return 2
		}
		engine := redact.New(redactionOptions(cfg))
		masked := engine.MaskForProvider(text)
		if asJSON {
			return writeJSON(streams, map[string]any{
				"enabled":  !cfg.Redaction.Disable,
				"masked":   masked,
				"entities": engine.Entities(),
			})
		}
		fmt.Fprintln(streams.Stdout, masked)
		return 0
	case "markers":
		return runRedactionMarkers(streams, args[1:])
	case "style":
		if len(args) < 2 {
			cfg, err := config.Load("")
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we redaction style: %v\n", err)
				return 1
			}
			fmt.Fprintln(streams.Stdout, effectiveStyle(cfg.Redaction.Style))
			return 0
		}
		st := strings.ToLower(strings.TrimSpace(args[1]))
		if st != "placeholder" && st != "surrogate" {
			fmt.Fprintln(streams.Stderr, "we redaction style: want placeholder or surrogate")
			return 2
		}
		svc := &config.Service{Dir: config.DefaultDir()}
		cfg, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Style = st
			return nil
		})
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction style: %v\n", err)
			return 1
		}
		recordAuditEvent("redaction", "redaction.style", st, "info")
		fmt.Fprintf(streams.Stdout, "redaction.style: %s\n", effectiveStyle(cfg.Redaction.Style))
		return 0
	case "on", "off":
		fs := flag.NewFlagSet("redaction "+sub, flag.ContinueOnError)
		fs.SetOutput(io.Discard)
		var asJSON bool
		fs.BoolVar(&asJSON, "json", false, "print JSON")
		if err := parseInterspersed(fs, args[1:]); err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction %s: %v\n", sub, err)
			return 2
		}
		svc := &config.Service{Dir: config.DefaultDir()}
		enabled := sub == "on"
		cfg, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Disable = !enabled
			return nil
		})
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we redaction %s: %v\n", sub, err)
			return 1
		}
		if !enabled {
			fmt.Fprintln(streams.Stderr, "we redaction: warning: masking disabled; sensitive data may be sent to the LLM provider")
		}
		code := "redaction_enabled"
		if !enabled {
			code = "redaction_disabled"
		}
		recordAuditEvent("redaction", "redaction.disable", code, "info")
		payload := map[string]any{"enabled": !cfg.Redaction.Disable}
		if asJSON {
			return writeJSON(streams, payload)
		}
		fmt.Fprintf(streams.Stdout, "redaction: %s\n", enabledWord(!cfg.Redaction.Disable))
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we redaction: unknown subcommand %q\n", sub)
		return 2
	}
}

func effectiveStyle(style string) string {
	style = strings.ToLower(strings.TrimSpace(style))
	if style == "surrogate" || style == "format" {
		return "surrogate"
	}
	return "placeholder"
}

func runRedactionMarkers(streams IO, args []string) int {
	sub := "show"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction markers: %v\n", err)
		return 1
	}
	enabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
	show := func() int {
		fmt.Fprintf(streams.Stdout, "markers: %s\n", enabledWord(enabled))
		fmt.Fprintf(streams.Stdout, "prefix: %s\n", prefix)
		fmt.Fprintf(streams.Stdout, "close: %s\n", closeSeq)
		fmt.Fprintf(streams.Stdout, "escape: %s\n", escape)
		return 0
	}
	if sub == "show" || sub == "" {
		return show()
	}
	value := ""
	if len(args) > 1 {
		value = strings.Join(args[1:], " ")
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	updated, err := svc.Update(func(c *config.Config) error {
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &config.RedactionMarkersConfig{}
		}
		switch sub {
		case "on", "off":
			b := sub == "on"
			c.Redaction.Markers.Enabled = &b
		case "prefix":
			if value == "" {
				return fmt.Errorf("prefix value is required")
			}
			c.Redaction.Markers.Prefix = value
		case "close":
			if value == "" {
				return fmt.Errorf("close value is required")
			}
			c.Redaction.Markers.Close = value
		case "escape":
			if value == "" {
				return fmt.Errorf("escape value is required")
			}
			c.Redaction.Markers.Escape = value
		default:
			return fmt.Errorf("unknown markers subcommand %q", sub)
		}
		return nil
	})
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction markers: %v\n", err)
		return 2
	}
	cfg = updated
	enabled, prefix, closeSeq, escape = cfg.Redaction.EffectiveRedactionMarkers()
	if (sub == "prefix") && (prefix == "#[" || prefix == "#") {
		fmt.Fprintln(streams.Stderr, "we redaction markers: warning: prefix conflicts with Rust attributes (#[...]); escape literal markers with \\")
	}
	recordAuditEvent("redaction", "redaction.markers", sub, "info")
	return show()
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

// EOF: "redaction.go"
