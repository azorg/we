// File: "main.go"

// Command we-mcp-firefox is an external stdio Model Context Protocol server
// that drives Firefox through WebDriver BiDi on 127.0.0.1. It is distributed
// separately from the we executable: we connects to it as a normal external
// MCP server configured in mcp.yaml or a runtime: mcp extension.
package main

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

	"github.com/azorg/we/pkg/mcpbrowser"
)

var buildVersion = "dev"

func defaultAgentDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".we")
	}
	return ".we"
}

func displayAvailable() bool {
	return strings.TrimSpace(os.Getenv("DISPLAY")) != "" || strings.TrimSpace(os.Getenv("WAYLAND_DISPLAY")) != ""
}

const usageText = `we-mcp-firefox — external Firefox MCP server (WebDriver BiDi, stdio JSON-RPC 2.0)

Usage:
  we-mcp-firefox [options]

Description:
  Serves MCP tools browser_status, browser_tabs, browser_navigate,
  browser_snapshot, browser_click, browser_type, browser_evaluate,
  browser_screenshot and browser_wait. By default it launches a dedicated
  headless Firefox profile on a free local port when no BiDi endpoint is
  configured; --port attaches to a listening --remote-debugging-port or
  launches on that port. stdout is reserved for MCP messages.

Environment:
  WE_FIREFOX_BIN      Firefox executable override
  WE_FIREFOX_PROFILE  Firefox profile directory override
  WE_AGENT_DIR        agent directory for the default profile (~/.we)

Options:
  -port int             WebDriver BiDi port (0 = free port)
  -profile string       Firefox profile directory (default: WE_FIREFOX_PROFILE or <agent-dir>/firefox-profile)
  -binary string        Firefox executable path (default: WE_FIREFOX_BIN, firefox, firefox-esr)
  -headless             force headless Firefox
  -visible              show a Firefox window when a display is available
  -screenshot-dir string default screenshot directory (default "build/firefox")
  -timeout duration     startup and per-command timeout (default 30s)
  -version              print version
  -h, -help             print this help

Examples:
  we-mcp-firefox --headless
  we-mcp-firefox --port 9222 --visible
  we-mcp-firefox --profile ./ff-profile --screenshot-dir build/firefox
`

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("we-mcp-firefox", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }
	var port int
	var profile, binary, screenshotDir string
	var timeout time.Duration
	var forceHeadless, visible, showVersion bool
	fs.IntVar(&port, "port", 0, "WebDriver BiDi port")
	fs.StringVar(&profile, "profile", "", "Firefox profile directory")
	fs.StringVar(&binary, "binary", "", "Firefox executable path")
	fs.BoolVar(&forceHeadless, "headless", false, "force headless Firefox")
	fs.BoolVar(&visible, "visible", false, "show a Firefox window")
	fs.StringVar(&screenshotDir, "screenshot-dir", "build/firefox", "default screenshot directory")
	fs.DurationVar(&timeout, "timeout", 30*time.Second, "startup and per-command timeout")
	fs.BoolVar(&showVersion, "version", false, "print version")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(stderr, "we-mcp-firefox: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "we-mcp-firefox: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if showVersion {
		fmt.Fprintf(stdout, "we-mcp-firefox %s\n", buildVersion)
		return 0
	}
	if port < 0 || port > 65535 {
		fmt.Fprintln(stderr, "we-mcp-firefox: --port must be between 0 and 65535")
		return 2
	}
	if timeout <= 0 || timeout > 10*time.Minute {
		fmt.Fprintln(stderr, "we-mcp-firefox: --timeout must be greater than 0 and at most 10m")
		return 2
	}
	if forceHeadless && visible {
		fmt.Fprintln(stderr, "we-mcp-firefox: --headless and --visible cannot be combined")
		return 2
	}
	if strings.TrimSpace(profile) == "" {
		profile = strings.TrimSpace(os.Getenv("WE_FIREFOX_PROFILE"))
	}
	if profile == "" {
		profile = filepath.Join(defaultAgentDir(), "firefox-profile")
	}
	headless := true
	if visible {
		headless = false
	} else if !forceHeadless {
		headless = !displayAvailable()
	}
	serveCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	cfg := mcpbrowser.Config{
		Port:          port,
		ProfileDir:    profile,
		Binary:        binary,
		Headless:      headless,
		Timeout:       timeout,
		ScreenshotDir: screenshotDir,
	}
	if err := mcpbrowser.ServeMCP(serveCtx, cfg, NewDriver(), buildVersion, stdin, stdout); err != nil {
		fmt.Fprintf(stderr, "we-mcp-firefox: %v\n", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// EOF: "main.go"
