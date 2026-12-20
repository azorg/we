package firefox // import "github.com/azorg/we/internal/firefox"

Package firefox provides a stdlib-only WebDriver BiDi client and a stdio Model
Context Protocol server for controlling Firefox.

FUNCTIONS

func MCPTools() []map[string]any
    MCPTools returns the tool definitions advertised by the Firefox MCP server.

func ServeMCP(ctx context.Context, cfg Config, in io.Reader, out io.Writer) error
    ServeMCP runs a line-delimited JSON-RPC 2.0 MCP server over in/out until EOF
    or context cancellation. Browser processes are started lazily on the first
    browser action and closed before returning.


TYPES

type Browser struct {
	// Has unexported fields.
}
    Browser drives Firefox through WebDriver BiDi or launches it on demand.

func NewBrowser(cfg Config) *Browser
    NewBrowser returns a lazy browser controller; no process is started or
    connection attempted until Ensure or the first browser action.

func (b *Browser) Click(ctx context.Context, ref, selector string, waitMS int) error
    Click selects and clicks an element by snapshot ref or CSS selector.

func (b *Browser) Close() error
    Close ends the BiDi session, closes the socket and stops Firefox when it was
    launched by this browser controller.

func (b *Browser) CloseTab(ctx context.Context, target string) error
    CloseTab closes the tab matching target and activates another tab.

func (b *Browser) Ensure(ctx context.Context) error
    Ensure starts Firefox (or attaches to a listening BiDi endpoint) and
    establishes a WebDriver BiDi session.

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
    SwitchTab makes the tab matching target (context id, unique prefix or
    1-based index) active.

func (b *Browser) Tabs(ctx context.Context) ([]Tab, error)
    Tabs returns the current top-level tabs.

func (b *Browser) Type(ctx context.Context, ref, selector, text string, clear, submit bool, waitMS int) error
    Type focuses an element and enters text. clear replaces the current value;
    submit requests form submission or presses Enter on the focused element.

func (b *Browser) Wait(ctx context.Context, ms int, selector string, timeoutMS int) error
    Wait pauses for ms milliseconds or waits until selector matches.

type Config struct {
	// Port is the WebDriver BiDi port (0 picks a free local port and
	// launches Firefox there; a non-zero listening port is attached to).
	Port int

	// ProfileDir is the Firefox profile directory (created with 0700).
	ProfileDir string

	// Binary is an explicit Firefox executable path.
	Binary string

	// Headless launches Firefox without a window.
	Headless bool

	// Timeout bounds startup and each WebDriver BiDi command.
	Timeout time.Duration

	// ScreenshotDir is the default directory for browser_screenshot.
	ScreenshotDir string
}
    Config controls how the Firefox browser is located and launched.

type Element struct {
	Tag      string `json:"tag"`
	Role     string `json:"role,omitempty"`
	Name     string `json:"name,omitempty"`
	Selector string `json:"selector"`
	Type     string `json:"type,omitempty"`
	Disabled bool   `json:"disabled,omitempty"`
}
    Element is one interactive element found by a snapshot.

type Page struct {
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Context string `json:"context"`
}
    Page is the result of a navigation.

type Snapshot struct {
	URL       string    `json:"url"`
	Title     string    `json:"title"`
	Text      string    `json:"text"`
	Elements  []Element `json:"elements"`
	Truncated bool      `json:"truncated,omitempty"`
}
    Snapshot is a compact view of the active tab for the agent.

type Status struct {
	Attached       bool   `json:"attached"`
	Headless       bool   `json:"headless"`
	Port           int    `json:"port"`
	ProfileDir     string `json:"profile-dir"`
	Binary         string `json:"binary,omitempty"`
	BrowserVersion string `json:"browser-version,omitempty"`
	ActiveContext  string `json:"active-context,omitempty"`
	Tabs           []Tab  `json:"tabs"`
}
    Status describes the browser connection and current tabs.

type Tab struct {
	Context string `json:"context"`
	URL     string `json:"url"`
	Title   string `json:"title,omitempty"`
	Active  bool   `json:"active"`
}
    Tab describes one top-level Firefox tab.

