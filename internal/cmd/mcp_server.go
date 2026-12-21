//go:build we_firefox_mcp

// File: "mcp_server.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/firefox"
)

// mcpServerApp runs built-in MCP servers over stdio.
type mcpServerApp struct{}

// Name implements App.
func (mcpServerApp) Name() string { return "mcp-server" }

// Description implements App.
func (mcpServerApp) Description() string {
	return "run a built-in stdio MCP server (firefox)"
}

// Run implements App.
func (mcpServerApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "mcp-server", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we mcp-server firefox [--port N] [--profile DIR] [--headless] [--visible] [--binary PATH] [--screenshot-dir DIR] [--timeout DURATION]")
		return 2
	}
	name := strings.ToLower(strings.TrimSpace(args[0]))
	if name != "firefox" {
		fmt.Fprintf(streams.Stderr, "we mcp-server: unknown built-in server %q (available: firefox)\n", args[0])
		return 2
	}
	fs := flag.NewFlagSet("mcp-server firefox", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var port int
	var profile, binary, screenshotDir string
	var timeout time.Duration
	var forceHeadless, visible bool
	fs.IntVar(&port, "port", 0, "WebDriver BiDi port (0 picks a free port and launches Firefox; a listening port is attached to)")
	fs.StringVar(&profile, "profile", "", "Firefox profile directory (default: WE_FIREFOX_PROFILE or <agent-dir>/firefox-profile)")
	fs.StringVar(&binary, "binary", "", "Firefox executable path (default: WE_FIREFOX_BIN, firefox, firefox-esr)")
	fs.BoolVar(&forceHeadless, "headless", false, "force headless Firefox")
	fs.BoolVar(&visible, "visible", false, "show a Firefox window when a display is available")
	fs.StringVar(&screenshotDir, "screenshot-dir", "build/firefox", "default screenshot directory (relative to the workspace)")
	fs.DurationVar(&timeout, "timeout", 30*time.Second, "startup and per-command timeout")
	if err := parseInterspersed(fs, args[1:]); err != nil {
		fmt.Fprintf(streams.Stderr, "we mcp-server firefox: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(streams.Stderr, "we mcp-server firefox: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if port < 0 || port > 65535 {
		fmt.Fprintln(streams.Stderr, "we mcp-server firefox: --port must be between 0 and 65535")
		return 2
	}
	if timeout <= 0 || timeout > 10*time.Minute {
		fmt.Fprintln(streams.Stderr, "we mcp-server firefox: --timeout must be greater than 0 and at most 10m")
		return 2
	}
	if forceHeadless && visible {
		fmt.Fprintln(streams.Stderr, "we mcp-server firefox: --headless and --visible cannot be combined")
		return 2
	}
	if strings.TrimSpace(profile) == "" {
		profile = strings.TrimSpace(os.Getenv("WE_FIREFOX_PROFILE"))
	}
	if profile == "" {
		profile = filepath.Join(config.DefaultDir(), "firefox-profile")
	}
	headless := true
	if visible {
		headless = false
	} else if !forceHeadless {
		headless = !firefoxDisplayAvailable()
	}
	serveCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := firefox.Config{
		Port:          port,
		ProfileDir:    profile,
		Binary:        binary,
		Headless:      headless,
		Timeout:       timeout,
		ScreenshotDir: screenshotDir,
	}
	if err := firefox.ServeMCP(serveCtx, cfg, streams.Stdin, streams.Stdout); err != nil {
		fmt.Fprintf(streams.Stderr, "we mcp-server firefox: %v\n", err)
		return 1
	}
	return 0
}

func firefoxDisplayAvailable() bool {
	return strings.TrimSpace(os.Getenv("DISPLAY")) != "" || strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
}

// EOF: "mcp_server.go"
