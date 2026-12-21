// File: "trust.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/trust"
)

type trustApp struct{}

func (trustApp) Name() string { return "trust" }
func (trustApp) Description() string {
	return "manage project trust decisions (status/allow/deny/reset/list)"
}

func (trustApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "config trust", args); handled {
		return code
	}
	fs := flag.NewFlagSet("trust", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var asJSON bool
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config trust: %v\n", err)
		return 2
	}
	rest := fs.Args()
	sub := "status"
	if len(rest) > 0 {
		switch rest[0] {
		case "status", "allow", "deny", "reset", "list":
			sub = rest[0]
			rest = rest[1:]
		}
	}
	if sub == "list" {
		entries, err := trust.List(config.DefaultDir())
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config trust list: %v\n", err)
			return 1
		}
		if asJSON {
			return writeJSON(streams, entries)
		}
		if len(entries) == 0 {
			fmt.Fprintln(streams.Stdout, "no saved trust decisions")
			return 0
		}
		for _, e := range entries {
			fmt.Fprintf(streams.Stdout, "%s\t%s\n", e.Decision, e.Path)
		}
		return 0
	}
	ws := ""
	if len(rest) > 0 {
		ws = rest[0]
	} else {
		ws, _ = os.Getwd()
	}
	dir := config.DefaultDir()
	switch sub {
	case "status":
		decision, err := trust.Get(dir, ws)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config trust status: %v\n", err)
			return 1
		}
		canon, _ := trust.Canonical(ws)
		if asJSON {
			return writeJSON(streams, map[string]string{"workspace": canon, "decision": string(decision)})
		}
		fmt.Fprintf(streams.Stdout, "workspace: %s\ndecision: %s\n", canon, decision)
		return 0
	case "allow", "deny":
		d := trust.Trusted
		if sub == "deny" {
			d = trust.Denied
		}
		if err := trust.Set(dir, ws, d); err != nil {
			fmt.Fprintf(streams.Stderr, "we config trust %s: %v\n", sub, err)
			return 1
		}
		canon, _ := trust.Canonical(ws)
		fmt.Fprintf(streams.Stdout, "trust %s: %s\n", d, canon)
		recordAuditEvent("trust", "trust."+sub, "trust_"+sub, "info")
		return 0
	case "reset":
		if err := trust.Reset(dir, ws); err != nil {
			fmt.Fprintf(streams.Stderr, "we config trust reset: %v\n", err)
			return 1
		}
		canon, _ := trust.Canonical(ws)
		fmt.Fprintf(streams.Stdout, "trust reset: %s\n", canon)
		recordAuditEvent("trust", "trust.reset", "trust_reset", "info")
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we config trust: unknown subcommand %q\n", sub)
		return 2
	}
}

// EOF: "trust.go"
