// File: "redaction.go"

package cmd

import (
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
)

// runConfigRedactionBranch exposes redaction status/preview as non-mutating
// branch actions. Configuration changes use canonical config:redaction.* paths.
func runConfigRedactionBranch(streams IO, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config config redaction <status|preview> [options]")
		return 2
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		return runRedactionStatus(streams, args[1:])
	case "preview":
		return runRedactionPreview(streams, args[1:])
	case "on", "off", "markers", "style":
		fmt.Fprintf(streams.Stderr, "we config config redaction %s: command removed; use: we config set config:redaction.* (for example we config set config:redaction.disable true)\n", sub)
		return 2
	default:
		fmt.Fprintf(streams.Stderr, "we config config redaction: unknown operation %q (operations: status, preview)\n", args[0])
		return 2
	}
}

func runRedactionStatus(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction status", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config config redaction status: %v\n", err)
		return 2
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config config redaction status: %v\n", err)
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
}

func runRedactionPreview(streams IO, args []string) int {
	fs := flag.NewFlagSet("config redaction preview", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config config redaction preview: %v\n", err)
		return 2
	}
	cfg, err := config.Load("")
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config config redaction preview: %v\n", err)
		return 1
	}
	text := strings.Join(fs.Args(), " ")
	if strings.TrimSpace(text) == "" {
		data, err := io.ReadAll(streams.Stdin)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config config redaction preview: read stdin: %v\n", err)
			return 1
		}
		text = string(data)
	}
	if text == "" {
		fmt.Fprintln(streams.Stderr, "we config config redaction preview: text is required")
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
}

func effectiveStyle(style string) string {
	style = strings.ToLower(strings.TrimSpace(style))
	if style == "surrogate" || style == "format" {
		return "surrogate"
	}
	return "placeholder"
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

// EOF: "redaction.go"
