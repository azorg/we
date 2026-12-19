// File: "config_kv.go"

package cmd

import (
	"flag"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/tui"
)

func runConfigGet(streams IO, args []string) int {
	fs := flag.NewFlagSet("config get", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	fs.StringVar(&path, "path", "", "config file path")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config get: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we config get: key is required")
		return 2
	}
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we config get", err)
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	var value string
	switch key {
	case "theme":
		value = cfg.Theme
	case "permission-mode", "permission_mode":
		value = cfg.PermissionMode
	case "model", "default-model":
		value = cfg.DefaultModel
	case "provider":
		value = cfg.Provider
	case "base-url":
		value = cfg.BaseURL
	case "max-tokens":
		value = strconv.Itoa(cfg.MaxTokens)
	case "max-steps":
		value = strconv.Itoa(cfg.MaxSteps)
	case "log-level":
		value = cfg.LogLevel
	case "session-dir":
		value = cfg.SessionDir
	case "fullscreen-scrollbar", "scrollbar":
		value = cfg.FullscreenScrollbar
	case "scroll-lines", "scrolllines":
		value = strconv.Itoa(cfg.ScrollLines)
	case "double-escape-action", "doubleescapeaction":
		value = cfg.DoubleEscapeAction
	case "enable-skill-commands", "enableskillcommands":
		value = strconv.FormatBool(cfg.EnableSkillCommands)
	case "redaction.enabled":
		value = strconv.FormatBool(cfg.Redaction.Enabled)
	case "redaction.entities":
		value = strings.Join(cfg.Redaction.Entities, ",")
	case "redaction.allowlist":
		value = strings.Join(cfg.Redaction.Allowlist, ",")
	case "redaction.tags":
		var parts []string
		for k, v := range cfg.Redaction.Tags {
			parts = append(parts, k+":"+v)
		}
		value = strings.Join(parts, ",")
	default:
		fmt.Fprintf(streams.Stderr, "we config get: unknown key %q\n", rest[0])
		return 2
	}
	fmt.Fprintln(streams.Stdout, value)
	return 0
}

func runConfigSet(streams IO, args []string) int {
	fs := flag.NewFlagSet("config set", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config set: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) < 2 {
		fmt.Fprintln(streams.Stderr, "we config set: usage: we config set <key> <value>")
		return 2
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	value := strings.Join(rest[1:], " ")
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(c *config.Config) error {
		switch key {
		case "theme":
			if !tui.IsKnownTheme(value) {
				return fmt.Errorf("unknown theme %q (available: %s)", value, strings.Join(tui.ThemeNames(), ", "))
			}
			c.Theme = value
		case "permission-mode", "permission_mode":
			m, err := perm.ParseMode(value)
			if err != nil {
				return err
			}
			c.PermissionMode = string(m)
		case "model", "default-model":
			if err := c.SetDefaultModel(value); err != nil {
				return err
			}
		case "max-tokens":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("max-tokens must be an integer")
			}
			c.MaxTokens = n
		case "max-steps":
			n, err := strconv.Atoi(value)
			if err != nil {
				return fmt.Errorf("max-steps must be an integer")
			}
			c.MaxSteps = n
		case "log-level":
			c.LogLevel = value
		case "session-dir":
			c.SessionDir = value
		case "fullscreen-scrollbar", "scrollbar":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "auto" && m != "always" && m != "hidden" {
				return fmt.Errorf("fullscreen-scrollbar must be auto, always or hidden")
			}
			c.FullscreenScrollbar = m
		case "scroll-lines", "scrolllines":
			n, err := strconv.Atoi(value)
			if err != nil || n < 1 || n > 3 {
				return fmt.Errorf("scroll-lines must be an integer 1..3")
			}
			c.ScrollLines = n
		case "double-escape-action", "doubleescapeaction":
			m := strings.ToLower(strings.TrimSpace(value))
			if m != "tree" && m != "fork" && m != "none" {
				return fmt.Errorf("double-escape-action must be tree, fork or none")
			}
			c.DoubleEscapeAction = m
		case "enable-skill-commands", "enableskillcommands":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("enable-skill-commands must be true or false")
			}
			c.EnableSkillCommands = b
		case "redaction.enabled":
			b, err := strconv.ParseBool(value)
			if err != nil {
				return fmt.Errorf("redaction.enabled must be true or false")
			}
			c.Redaction.Enabled = b
		case "redaction.entities":
			if strings.TrimSpace(value) == "" {
				c.Redaction.Entities = nil
			} else {
				c.Redaction.Entities = strings.Split(value, ",")
			}
		case "redaction.allowlist":
			if strings.TrimSpace(value) == "" {
				c.Redaction.Allowlist = nil
			} else {
				c.Redaction.Allowlist = strings.Split(value, ",")
			}
		default:
			return fmt.Errorf("unknown or unsupported key %q", rest[0])
		}
		return nil
	})
	if err != nil {
		return printConfigError(streams, "we config set", err)
	}
	fmt.Fprintf(streams.Stdout, "%s: %s\n", key, value)
	if key == "redaction.enabled" && strings.EqualFold(value, "false") {
		fmt.Fprintln(streams.Stderr, "we config set: warning: redaction disabled; sensitive data may be sent to the LLM provider")
	}
	return 0
}

func runConfigUnset(streams IO, args []string) int {
	fs := flag.NewFlagSet("config unset", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path string
	var noComments bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.BoolVar(&noComments, "no-comments", false, "do not add YAML comments")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we config unset: %v\n", err)
		return 2
	}
	rest := fs.Args()
	if len(rest) == 0 {
		fmt.Fprintln(streams.Stderr, "we config unset: key is required")
		return 2
	}
	key := strings.ToLower(strings.TrimSpace(rest[0]))
	svc := &config.Service{Dir: config.DefaultDir(), Path: path, NoComments: noComments}
	_, err := svc.Update(func(c *config.Config) error {
		switch key {
		case "theme":
			c.Theme = "dark"
		case "session-dir":
			c.SessionDir = ""
		case "fullscreen-scrollbar", "scrollbar":
			c.FullscreenScrollbar = "always"
		case "scroll-lines", "scrolllines":
			c.ScrollLines = 3
		case "double-escape-action", "doubleescapeaction":
			c.DoubleEscapeAction = "tree"
		case "enable-skill-commands", "enableskillcommands":
			c.EnableSkillCommands = true
		case "redaction.entities":
			c.Redaction.Entities = nil
		case "redaction.allowlist":
			c.Redaction.Allowlist = nil
		case "redaction.tags":
			c.Redaction.Tags = nil
		case "redaction.enabled":
			c.Redaction.Enabled = true
		default:
			return fmt.Errorf("unknown or non-resettable key %q", rest[0])
		}
		return nil
	})
	if err != nil {
		return printConfigError(streams, "we config unset", err)
	}
	fmt.Fprintf(streams.Stdout, "reset: %s\n", key)
	return 0
}

func runConfigTheme(streams IO, args []string) int {
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we config theme <list|show|set <name>>")
		return 2
	}
	switch args[0] {
	case "list":
		for _, name := range tui.ThemeNames() {
			fmt.Fprintln(streams.Stdout, name)
		}
		return 0
	case "show":
		cfg, err := config.Load("")
		if err != nil {
			return printConfigError(streams, "we config theme show", err)
		}
		fmt.Fprintln(streams.Stdout, cfg.Theme)
		return 0
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(streams.Stderr, "we config theme set: theme name is required")
			return 2
		}
		return runConfigSet(streams, []string{"theme", args[1]})
	default:
		fmt.Fprintf(streams.Stderr, "we config theme: unknown subcommand %q\n", args[0])
		return 2
	}
}

// EOF: "config_kv.go"
