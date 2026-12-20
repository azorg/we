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

// redactionApp implements `we redaction status|preview|on|off`.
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
		fmt.Fprintln(streams.Stderr, "usage: we redaction <status|preview|on|off> [options]")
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
		payload := map[string]any{
			"enabled":   cfg.Redaction.Enabled,
			"entities":  cfg.Redaction.Entities,
			"allowlist": len(cfg.Redaction.Allowlist),
			"tags":      len(cfg.Redaction.Tags),
		}
		if asJSON {
			return writeJSON(streams, payload)
		}
		fmt.Fprintf(streams.Stdout, "redaction: %s\n", enabledWord(cfg.Redaction.Enabled))
		fmt.Fprintf(streams.Stdout, "entities: %s\n", strings.Join(cfg.Redaction.Entities, ","))
		fmt.Fprintf(streams.Stdout, "allowlist: %d\n", len(cfg.Redaction.Allowlist))
		fmt.Fprintf(streams.Stdout, "tags: %d\n", len(cfg.Redaction.Tags))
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
		engine := redact.New(redact.Options{
			Enabled:   cfg.Redaction.Enabled,
			Entities:  cfg.Redaction.Entities,
			Allowlist: cfg.Redaction.Allowlist,
			Tags:      cfg.Redaction.Tags,
		})
		masked := engine.Mask(text)
		if asJSON {
			return writeJSON(streams, map[string]any{
				"enabled":  cfg.Redaction.Enabled,
				"masked":   masked,
				"entities": engine.Entities(),
			})
		}
		fmt.Fprintln(streams.Stdout, masked)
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
			c.Redaction.Enabled = enabled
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
		recordAuditEvent("redaction", "redaction.enabled", code, "info")
		payload := map[string]any{"enabled": cfg.Redaction.Enabled}
		if asJSON {
			return writeJSON(streams, payload)
		}
		fmt.Fprintf(streams.Stdout, "redaction: %s\n", enabledWord(cfg.Redaction.Enabled))
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we redaction: unknown subcommand %q\n", sub)
		return 2
	}
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

// EOF: "redaction.go"
