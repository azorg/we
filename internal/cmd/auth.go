// File: "auth.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
)

// authApp implements the `we auth` command family.
type authApp struct{}

// Name implements App.
func (authApp) Name() string { return "auth" }

// Description implements App.
func (authApp) Description() string { return "manage provider credentials (status/set/logout)" }

// Run implements App.
func (authApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "auth", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we auth <status|set|logout> [options]")
		return 2
	}
	sub := args[0]
	fs := flag.NewFlagSet("auth "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	provider := "opencode-go"
	var apiKey string
	var stdinKey bool
	fs.StringVar(&provider, "provider", provider, "provider name")
	fs.StringVar(&apiKey, "api-key", "", "API key (prefer --api-key-stdin or env)")
	fs.BoolVar(&stdinKey, "api-key-stdin", false, "read API key from stdin")
	if err := fs.Parse(args[1:]); err != nil {
		fmt.Fprintf(streams.Stderr, "we auth %s: %v\n", sub, err)
		return 2
	}
	dir := config.DefaultDir()
	switch sub {
	case "status":
		stored, err := config.HasAPIKey(dir, provider)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we auth status: %v\n", err)
			return 1
		}
		envSet := os.Getenv("OPENCODE_API_KEY") != ""
		fmt.Fprintf(streams.Stdout, "provider: %s\n", provider)
		fmt.Fprintf(streams.Stdout, "env: %s\n", yesNo(envSet))
		fmt.Fprintf(streams.Stdout, "stored: %s\n", yesNo(stored))
		return 0
	case "set":
		key := apiKey
		if stdinKey || key == "" {
			data, err := io.ReadAll(streams.Stdin)
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we auth set: read stdin: %v\n", err)
				return 1
			}
			key = strings.TrimSpace(string(data))
		}
		if key == "" {
			fmt.Fprintln(streams.Stderr, "we auth set: empty API key (use --api-key-stdin or --api-key)")
			return 2
		}
		if err := config.SaveAPIKey(dir, provider, key); err != nil {
			fmt.Fprintf(streams.Stderr, "we auth set: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "auth: saved credentials for %s\n", provider)
		return 0
	case "logout":
		if err := config.DeleteAPIKey(dir, provider); err != nil {
			fmt.Fprintf(streams.Stderr, "we auth logout: %v\n", err)
			return 1
		}
		fmt.Fprintf(streams.Stdout, "auth: removed credentials for %s\n", provider)
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we auth: unknown subcommand %q\n", sub)
		return 2
	}
}

func yesNo(v bool) string {
	if v {
		return "yes"
	}
	return "no"
}

// EOF: "auth.go"
