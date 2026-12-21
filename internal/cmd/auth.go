// File: "auth.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
)

// authApp implements the `we config auth` command family.
type authApp struct{}

// Name implements App.
func (authApp) Name() string { return "auth" }

// Description implements App.
func (authApp) Description() string {
	return "manage provider credentials (status/set/login/logout/check/print-api-key/print-bearer-token)"
}

type authRow struct {
	Provider   string `json:"provider"`
	API        string `json:"api,omitempty"`
	Env        bool   `json:"env"`
	Stored     bool   `json:"stored"`
	Credential bool   `json:"credential"`
	Required   bool   `json:"required"`
	EnvName    string `json:"env-name,omitempty"`
	AuthRef    string `json:"auth-ref,omitempty"`
}

func credentialEnvNames(info config.ProviderInfo) []string {
	var names []string
	add := func(name string) {
		name = strings.TrimSpace(name)
		if name == "" {
			return
		}
		for _, existing := range names {
			if existing == name {
				return
			}
		}
		names = append(names, name)
	}
	add(info.APIKeyEnv)
	add(llm.DefaultAPIKeyEnv(info.API))
	if info.API == llm.APIGoogleGenerative {
		add("GEMINI_API_KEY")
	}
	return names
}

func authRowFor(dir string, info config.ProviderInfo) authRow {
	row := authRow{
		Provider: info.Name,
		API:      info.API,
		Required: llm.APIRequiresKey(info.API),
		AuthRef:  info.AuthRef,
	}
	if row.AuthRef == "" {
		row.AuthRef = info.Name
	}
	names := credentialEnvNames(info)
	if len(names) > 0 {
		row.EnvName = names[0]
	}
	for _, name := range names {
		if strings.TrimSpace(os.Getenv(name)) != "" {
			row.Env = true
			break
		}
	}
	if stored, err := config.LoadAPIKey(dir, row.AuthRef); err == nil && strings.TrimSpace(stored) != "" {
		row.Stored = true
	}
	row.Credential = row.Env || row.Stored
	return row
}

func authLookupProvider(cfg config.Config, name string) (config.ProviderInfo, bool) {
	for _, info := range cfg.ListProviders() {
		if info.Name == name {
			return info, true
		}
	}
	return config.ProviderInfo{}, false
}

// effectiveCredential resolves the credential for a provider from env or the
// auth store without printing or logging it.
func effectiveCredential(dir, provider string) (string, error) {
	cfg, err := config.Load("")
	if err != nil {
		return "", err
	}
	if info, ok := authLookupProvider(cfg, provider); ok {
		row := authRowFor(dir, info)
		for _, name := range credentialEnvNames(info) {
			if v := strings.TrimSpace(os.Getenv(name)); v != "" {
				return v, nil
			}
		}
		return config.LoadAPIKey(dir, row.AuthRef)
	}
	return config.LoadAPIKey(dir, provider)
}

// Run implements App.
func (authApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "config auth", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config auth <status|set|login|logout|check|print-api-key|print-bearer-token> [options]")
		return 2
	}
	sub := args[0]
	fs := flag.NewFlagSet("auth "+sub, flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	provider := ""
	var apiKey string
	var stdinKey, asJSON bool
	fs.StringVar(&provider, "provider", provider, "provider name")
	fs.StringVar(&apiKey, "api-key", "", "API key (prefer --api-key-stdin or env)")
	fs.BoolVar(&stdinKey, "api-key-stdin", false, "read API key from stdin")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args[1:]); err != nil {
		fmt.Fprintf(streams.Stderr, "we config auth %s: %v\n", sub, err)
		return 2
	}
	if len(fs.Args()) > 0 {
		fmt.Fprintf(streams.Stderr, "we config auth %s: unexpected argument %q\n", sub, fs.Args()[0])
		return 2
	}
	dir := config.DefaultDir()
	providerExplicit := false
	fs.Visit(func(f *flag.Flag) {
		if f.Name == "provider" {
			providerExplicit = true
		}
	})
	if provider == "" && sub != "check" {
		fmt.Fprintf(streams.Stderr, "we config auth %s: --provider is required\n", sub)
		return 2
	}
	switch sub {
	case "status":
		cfg, err := config.Load("")
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config auth status: %v\n", err)
			return 1
		}
		if info, ok := authLookupProvider(cfg, provider); ok {
			row := authRowFor(dir, info)
			if asJSON {
				return writeJSON(streams, row)
			}
			fmt.Fprintf(streams.Stdout, "provider: %s\n", row.Provider)
			fmt.Fprintf(streams.Stdout, "env: %s\n", yesNo(row.Env))
			fmt.Fprintf(streams.Stdout, "stored: %s\n", yesNo(row.Stored))
			fmt.Fprintf(streams.Stdout, "credential: %s\n", yesNo(row.Credential))
			return 0
		}
		stored, err := config.HasAPIKey(dir, provider)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config auth status: %v\n", err)
			return 1
		}
		envSet := false
		if api, ok := llm.NormalizeAPI(provider); ok {
			if env := llm.DefaultAPIKeyEnv(api); env != "" && strings.TrimSpace(os.Getenv(env)) != "" {
				envSet = true
			}
		}
		if asJSON {
			return writeJSON(streams, map[string]any{"provider": provider, "env": envSet, "stored": stored})
		}
		fmt.Fprintf(streams.Stdout, "provider: %s\n", provider)
		fmt.Fprintf(streams.Stdout, "env: %s\n", yesNo(envSet))
		fmt.Fprintf(streams.Stdout, "stored: %s\n", yesNo(stored))
		return 0
	case "set", "login":
		key := apiKey
		prompted := false
		if key == "" && !stdinKey {
			if f, ok := streams.Stdin.(*os.File); ok && cliui.IsTerminal(f) {
				prompted = true
				k, err := cliui.ReadSecret(f, streams.Stderr, fmt.Sprintf("API key for %s (input hidden): ", provider))
				if err != nil {
					fmt.Fprintf(streams.Stderr, "we config auth %s: read secret: %v\n", sub, err)
					return 1
				}
				key = k
			}
		}
		if !prompted && (stdinKey || key == "") {
			data, err := io.ReadAll(streams.Stdin)
			if err != nil {
				fmt.Fprintf(streams.Stderr, "we config auth %s: read stdin: %v\n", sub, err)
				return 1
			}
			key = strings.TrimSpace(string(data))
		}
		if key == "" {
			fmt.Fprintf(streams.Stderr, "we config auth %s: empty API key (use --api-key-stdin or --api-key)\n", sub)
			return 2
		}
		if err := config.SaveAPIKey(dir, provider, key); err != nil {
			fmt.Fprintf(streams.Stderr, "we config auth %s: %v\n", sub, err)
			return 1
		}
		if asJSON {
			return writeJSON(streams, map[string]any{"provider": provider, "saved": true})
		}
		fmt.Fprintf(streams.Stdout, "auth: saved credentials for %s\n", provider)
		return 0
	case "logout":
		if err := config.DeleteAPIKey(dir, provider); err != nil {
			fmt.Fprintf(streams.Stderr, "we config auth logout: %v\n", err)
			return 1
		}
		if asJSON {
			return writeJSON(streams, map[string]any{"provider": provider, "removed": true})
		}
		fmt.Fprintf(streams.Stdout, "auth: removed credentials for %s\n", provider)
		return 0
	case "check":
		cfg, err := config.Load("")
		if err != nil {
			if asJSON {
				_ = writeJSON(streams, map[string]any{"ok": false, "error": err.Error()})
			}
			fmt.Fprintf(streams.Stderr, "we config auth check: %v\n", err)
			return 1
		}
		infos := cfg.ListProviders()
		if providerExplicit {
			info, ok := authLookupProvider(cfg, provider)
			if !ok {
				if asJSON {
					_ = writeJSON(streams, map[string]any{"ok": false, "error": fmt.Sprintf("unknown provider %q", provider)})
				}
				fmt.Fprintf(streams.Stderr, "we config auth check: unknown provider %q\n", provider)
				return 1
			}
			infos = []config.ProviderInfo{info}
		}
		rows := make([]authRow, 0, len(infos))
		okAll := true
		for _, info := range infos {
			row := authRowFor(dir, info)
			if row.Required && !row.Credential {
				okAll = false
			}
			rows = append(rows, row)
		}
		if asJSON {
			if code := writeJSON(streams, map[string]any{"ok": okAll, "providers": rows}); code != 0 {
				return code
			}
		} else {
			if len(rows) == 0 {
				fmt.Fprintln(streams.Stdout, "no providers configured")
			}
			for _, row := range rows {
				fmt.Fprintf(streams.Stdout, "%s\tapi=%s\tcredential=%v\trequired=%v\tenv=%v\tstored=%v\n",
					row.Provider, row.API, row.Credential, row.Required, row.Env, row.Stored)
			}
			if !okAll {
				fmt.Fprintln(streams.Stderr, "auth check: one or more required provider credentials are missing")
			}
		}
		if !okAll {
			return 1
		}
		return 0
	case "print-api-key", "print-bearer-token":
		key, err := effectiveCredential(dir, provider)
		if err != nil {
			fmt.Fprintf(streams.Stderr, "we config auth %s: %v\n", sub, err)
			return 1
		}
		if strings.TrimSpace(key) == "" {
			fmt.Fprintf(streams.Stderr, "we config auth %s: no credential configured for %s\n", sub, provider)
			return 1
		}
		fmt.Fprintln(streams.Stdout, strings.TrimSpace(key))
		return 0
	default:
		fmt.Fprintf(streams.Stderr, "we config auth: unknown subcommand %q\n", sub)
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
