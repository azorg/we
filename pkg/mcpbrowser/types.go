// File: "types.go"

package mcpbrowser

import (
	"context"
	"encoding/json"
	"time"
)

// Config controls how the browser is located and launched.
type Config struct {
	// Port is the remote-debugging port (0 picks a free local port and
	// launches the browser there; a non-zero listening port is attached to).
	Port int

	// ProfileDir is the browser profile directory (created with 0700).
	ProfileDir string

	// Binary is an explicit browser executable path.
	Binary string

	// Headless launches the browser without a window.
	Headless bool

	// Timeout bounds startup and each browser command.
	Timeout time.Duration

	// ScreenshotDir is the default directory for browser_screenshot.
	ScreenshotDir string
}

// Tab describes one top-level browser tab.
type Tab struct {
	// Context is the engine-specific tab id (BiDi context or CDP target).
	Context string `json:"context"`

	// URL is the current document URL.
	URL string `json:"url"`

	// Title is the document title when the engine reports it.
	Title string `json:"title,omitempty"`

	// Active marks the tab that browser actions target.
	Active bool `json:"active"`
}

// Status describes the browser connection and current tabs.
type Status struct {
	// Attached is true when an already listening browser was reused.
	Attached bool `json:"attached"`

	// Headless reports whether the launched browser has no window.
	Headless bool `json:"headless"`

	// Port is the remote-debugging port in use.
	Port int `json:"port"`

	// ProfileDir is the profile directory passed to the browser.
	ProfileDir string `json:"profile-dir"`

	// Binary is the resolved browser executable path.
	Binary string `json:"binary,omitempty"`

	// BrowserVersion is the version string reported by the browser.
	BrowserVersion string `json:"browser-version,omitempty"`

	// ActiveContext is the id of the tab taking browser actions.
	ActiveContext string `json:"active-context,omitempty"`

	// Tabs lists the open top-level tabs.
	Tabs []Tab `json:"tabs"`
}

// Page is the result of a navigation.
type Page struct {
	// URL is the requested URL.
	URL string `json:"url"`

	// Title is the document title after load.
	Title string `json:"title,omitempty"`

	// Context is the id of the tab that navigated.
	Context string `json:"context"`
}

// Element is one interactive element found by a snapshot.
type Element struct {
	// Tag is the lower-case HTML tag name.
	Tag string `json:"tag"`

	// Role is the ARIA role or derived role.
	Role string `json:"role,omitempty"`

	// Name is the accessible name or visible label.
	Name string `json:"name,omitempty"`

	// Selector is the CSS selector; after a snapshot it is the short ref.
	Selector string `json:"selector"`

	// Type is the HTML input type when present.
	Type string `json:"type,omitempty"`

	// Disabled reports a disabled control.
	Disabled bool `json:"disabled,omitempty"`
}

// Snapshot is a compact view of the active tab for the agent.
type Snapshot struct {
	// URL is the document URL.
	URL string `json:"url"`

	// Title is the document title.
	Title string `json:"title"`

	// Text is the visible body text, bounded by the snapshot script.
	Text string `json:"text"`

	// Elements are the interactive elements with short refs.
	Elements []Element `json:"elements"`

	// Truncated reports that Text was cut at the snapshot bound.
	Truncated bool `json:"truncated,omitempty"`
}

// Driver describes the browser-engine specifics of one browser family
// (WebDriver BiDi for Firefox, DevTools Protocol for Chromium). Everything
// else (lifecycle, tabs, refs, snapshot/click/type/wait, MCP) is shared.
type Driver interface {
	// Name returns the engine name ("firefox" or "chromium"); it forms the
	// MCP server name we-mcp-<name> and documented tool names.
	Name() string

	// BinaryEnv is the environment variable overriding the browser binary.
	BinaryEnv() string

	// BinaryNames are executable names looked up in PATH.
	BinaryNames() []string

	// DefaultProfileName is the profile directory name under the agent dir.
	DefaultProfileName() string

	// DefaultScreenshotDir is the default screenshot directory.
	DefaultScreenshotDir() string

	// LaunchArgs builds the arguments for a remote-debugging session on
	// port with the given profile directory.
	LaunchArgs(profileDir string, port int, headless bool) []string

	// Connect attaches to a browser endpoint listening on port and returns
	// a ready session.
	Connect(ctx context.Context, port int) (Session, error)
}

// Session is one connected browser instance (BiDi session or CDP client).
type Session interface {
	// Version returns the browser version string.
	Version() string

	// Tabs lists the top-level tabs; titles may be filled by the session.
	Tabs(ctx context.Context) ([]Tab, error)

	// NewTab creates a blank tab and returns its id.
	NewTab(ctx context.Context) (string, error)

	// CloseTab closes the tab with the given id.
	CloseTab(ctx context.Context, id string) error

	// Navigate loads rawURL in the tab and waits for load completion.
	Navigate(ctx context.Context, id, rawURL string) error

	// EvalJSON evaluates a JavaScript expression in the tab and returns its
	// JSON-encoded value.
	EvalJSON(ctx context.Context, id, expr string) (json.RawMessage, error)

	// Screenshot captures the tab as base64-encoded PNG.
	Screenshot(ctx context.Context, id string) (string, error)

	// Close ends the session without stopping the browser process.
	Close(ctx context.Context) error
}

// EOF: "types.go"
