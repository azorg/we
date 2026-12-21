package mcpbrowser // import "github.com/azorg/we/pkg/mcpbrowser"

Package mcpbrowser is the shared core of the external browser MCP servers
(we-mcp-firefox and we-mcp-chromium): the stdio Model Context Protocol server,
the browser lifecycle (launch or attach, profile, screenshots), the page
helpers (snapshot, click, type, evaluate, wait) and a WebSocket client. Protocol
specifics live in the small Driver/Session implementations of the separate
server modules (WebDriver BiDi for Firefox, CDP for Chromium).

The package is not linked into the we executable: only the external MCP server
modules import it.

VARIABLES

var ErrWSClosed = errors.New("mcpbrowser: websocket closed")
    ErrWSClosed reports a closed WebSocket connection.


FUNCTIONS

func EvalEnvelope(raw string) (json.RawMessage, error)
    EvalEnvelope decodes the JSON envelope produced by EvalScript and returns
    the raw JSON value of the expression.

func EvalScript(expr string) string
    EvalScript wraps expr in an async IIFE that returns a JSON envelope {ok,
    value} or {ok, error}, so expression exceptions become data instead of
    breaking the session.

func MCPTools() []map[string]any
    MCPTools returns the tool definitions advertised by the browser MCP servers
    (shared by Firefox and Chromium).

func ServeMCP(ctx context.Context, cfg Config, driver Driver, version string, in io.Reader, out io.Writer) error
    ServeMCP runs a line-delimited JSON-RPC 2.0 MCP server over in/out until
    EOF or context cancellation. Browser processes are started lazily on
    the first browser action and closed before returning. The server name is
    we-mcp-<driver.Name()>; version is reported in serverInfo.


TYPES

type Browser struct {
	// Has unexported fields.
}
    Browser drives one browser engine through a Driver: it launches or attaches
    to the browser, tracks tabs and snapshot refs, and implements the shared
    browser_* tool behaviour.

func NewBrowser(cfg Config, driver Driver) *Browser
    NewBrowser returns a lazy browser controller for the given driver; no
    process is started or connection attempted until Ensure or the first browser
    action.

func (b *Browser) Click(ctx context.Context, ref, selector string, waitMS int) error
    Click selects and clicks an element by snapshot ref or CSS selector.

func (b *Browser) Close() error
    Close ends the browser session, closes the transport and stops the browser
    process when it was launched by this controller.

func (b *Browser) CloseTab(ctx context.Context, target string) error
    CloseTab closes the tab matching target and activates another tab.

func (b *Browser) Ensure(ctx context.Context) error
    Ensure starts the browser (or attaches to a listening endpoint) and
    establishes a session.

func (b *Browser) Evaluate(ctx context.Context, expr string) (string, error)
    Evaluate executes a JavaScript expression in the active tab and returns its
    string value or compact JSON encoding.

func (b *Browser) Navigate(ctx context.Context, rawURL string) (Page, error)
    Navigate loads rawURL in the active tab and waits for the load event.

func (b *Browser) NewTab(ctx context.Context, rawURL string) (Tab, error)
    NewTab opens a new tab, optionally navigates to rawURL and makes it active.

func (b *Browser) Screenshot(ctx context.Context, path string) (string, int, error)
    Screenshot captures the active tab as PNG and returns the saved path.
    An empty path writes into ScreenshotDir.

func (b *Browser) Snapshot(ctx context.Context) (Snapshot, error)
    Snapshot returns title, URL, visible text and interactive elements with
    short refs usable by Click and Type.

func (b *Browser) Status(ctx context.Context) (Status, error)
    Status ensures the browser is connected and returns connection and tab data.

func (b *Browser) SwitchTab(ctx context.Context, target string) error
    SwitchTab makes the tab matching target (id, unique prefix or 1-based index)
    active.

func (b *Browser) Tabs(ctx context.Context) ([]Tab, error)
    Tabs returns the current top-level tabs.

func (b *Browser) Type(ctx context.Context, ref, selector, text string, clear, submit bool, waitMS int) error
    Type focuses an element and enters text. clear replaces the current value;
    submit requests form submission or presses Enter on the focused element.

func (b *Browser) Wait(ctx context.Context, ms int, selector string, timeoutMS int) error
    Wait pauses for ms milliseconds or waits until selector matches.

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
    Config controls how the browser is located and launched.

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
    Driver describes the browser-engine specifics of one browser family
    (WebDriver BiDi for Firefox, DevTools Protocol for Chromium). Everything
    else (lifecycle, tabs, refs, snapshot/click/type/wait, MCP) is shared.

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
    Element is one interactive element found by a snapshot.

type Page struct {
	// URL is the requested URL.
	URL string `json:"url"`

	// Title is the document title after load.
	Title string `json:"title,omitempty"`

	// Context is the id of the tab that navigated.
	Context string `json:"context"`
}
    Page is the result of a navigation.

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
    Session is one connected browser instance (BiDi session or CDP client).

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
    Snapshot is a compact view of the active tab for the agent.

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
    Status describes the browser connection and current tabs.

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
    Tab describes one top-level browser tab.

type WSConn struct {
	// Has unexported fields.
}
    WSConn is a minimal client WebSocket connection used by the browser drivers
    to speak their protocol (WebDriver BiDi, DevTools Protocol).

func DialWS(ctx context.Context, rawURL string, timeout time.Duration) (*WSConn, error)
    DialWS opens a client WebSocket connection to rawURL.

func (w *WSConn) Close() error
    Close closes the underlying connection.

func (w *WSConn) ReadMessage(ctx context.Context, timeout time.Duration) ([]byte, error)
    ReadMessage returns the next complete text or binary message, answering ping
    frames.

func (w *WSConn) WriteText(payload []byte) error
    WriteText sends one text message.

