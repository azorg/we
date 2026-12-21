// File: "main.go"

// Command we-mcp-chromium is an external stdio Model Context Protocol server
// that drives Chromium through the DevTools Protocol (CDP) on 127.0.0.1.
// It is distributed separately from the we executable: we connects to it as
// a normal external MCP server configured in mcp.yaml or a runtime: mcp
// extension.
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

const usageText = `we-mcp-chromium — external Chromium MCP server (DevTools Protocol, stdio JSON-RPC 2.0)

Usage:
  we-mcp-chromium [options]

Description:
  Serves MCP tools browser_status, browser_tabs, browser_navigate,
  browser_snapshot, browser_click, browser_type, browser_evaluate,
  browser_screenshot and browser_wait. By default it launches a dedicated
  headless Chromium profile on a free local port when no DevTools endpoint
  is configured; --port attaches to a listening --remote-debugging-port or
  launches Chromium on that port. stdout is reserved for MCP messages.

Environment:
  WE_CHROMIUM_BIN      Chromium executable override
  WE_CHROMIUM_PROFILE  Chromium profile directory override
  WE_AGENT_DIR        agent directory for the default profile (~/.we)

Options:
  -port int             DevTools Protocol port (0 = free port)
  -profile string       Chromium profile directory (default: WE_CHROMIUM_PROFILE or <agent-dir>/chromium-profile)
  -binary string        Chromium executable (default: WE_CHROMIUM_BIN, chromium,
                        chromium-browser, google-chrome, google-chrome-stable, chrome)
  -headless             force headless Chromium
  -visible              show a Chromium window when a display is available
  -screenshot-dir string default screenshot directory (default "build/chromium")
  -timeout duration     startup and per-command timeout (default 30s)
  -version              print version
  -h, -help             print this help

Examples:
  we-mcp-chromium --headless
  we-mcp-chromium --port 9222 --visible
  we-mcp-chromium --profile ./chromium-profile --screenshot-dir build/chromium
`

func run(ctx context.Context, args []string, stdin io.Reader, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("we-mcp-chromium", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() { fmt.Fprint(stderr, usageText) }
	var port int
	var profile, binary, screenshotDir string
	var timeout time.Duration
	var forceHeadless, visible, showVersion bool
	fs.IntVar(&port, "port", 0, "DevTools Protocol port")
	fs.StringVar(&profile, "profile", "", "Chromium profile directory")
	fs.StringVar(&binary, "binary", "", "Chromium executable path")
	fs.BoolVar(&forceHeadless, "headless", false, "force headless Chromium")
	fs.BoolVar(&visible, "visible", false, "show a Chromium window")
	fs.StringVar(&screenshotDir, "screenshot-dir", "build/chromium", "default screenshot directory")
	fs.DurationVar(&timeout, "timeout", 30*time.Second, "startup and per-command timeout")
	fs.BoolVar(&showVersion, "version", false, "print version")
	if err := fs.Parse(args); err != nil {
		if err == flag.ErrHelp {
			return 0
		}
		fmt.Fprintf(stderr, "we-mcp-chromium: %v\n", err)
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(stderr, "we-mcp-chromium: unexpected argument %q\n", fs.Arg(0))
		return 2
	}
	if showVersion {
		fmt.Fprintf(stdout, "we-mcp-chromium %s\n", buildVersion)
		return 0
	}
	if port < 0 || port > 65535 {
		fmt.Fprintln(stderr, "we-mcp-chromium: --port must be between 0 and 65535")
		return 2
	}
	if timeout <= 0 || timeout > 10*time.Minute {
		fmt.Fprintln(stderr, "we-mcp-chromium: --timeout must be greater than 0 and at most 10m")
		return 2
	}
	if forceHeadless && visible {
		fmt.Fprintln(stderr, "we-mcp-chromium: --headless and --visible cannot be combined")
		return 2
	}
	if strings.TrimSpace(profile) == "" {
		profile = strings.TrimSpace(os.Getenv("WE_CHROMIUM_PROFILE"))
	}
	if profile == "" {
		profile = filepath.Join(defaultAgentDir(), "chromium-profile")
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
		fmt.Fprintf(stderr, "we-mcp-chromium: %v\n", err)
		return 1
	}
	return 0
}

func main() {
	os.Exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// EOF: "main.go"
