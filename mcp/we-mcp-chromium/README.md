# we-mcp-chromium

External stdio Model Context Protocol server for Chromium and other
Chromium-based browsers (Google Chrome, Chrome for Testing, Edge, Brave) over
the DevTools Protocol (CDP on `127.0.0.1`). It is a separate Go module and
executable: it does not import the `we` core, and the `we` executable does not
contain it. Its shared browser/MCP core is `pkg/mcpbrowser` in the repository
module. `we` starts the server as a normal external MCP server from `mcp.yaml`
or a `runtime: mcp` extension (`extensions/chromium/servers.yaml`).

The tool contract is the same nine `browser_*` tools as `we-mcp-firefox`
(conditional parity of the two browser extensions).

## Build

```sh
make build-mcp-chromium       # bin/we-mcp-chromium (from repository root)
```

or directly:

```sh
cd mcp/we-mcp-chromium
CGO_ENABLED=0 go build -o ../../bin/we-mcp-chromium .
```

## Usage

```sh
we-mcp-chromium [options]
```

Options: `--port`, `--profile`, `--binary`, `--headless`, `--visible`,
`--screenshot-dir`, `--timeout`, `--version`, `-h/--help`. Environment:
`WE_CHROMIUM_BIN`, `WE_CHROMIUM_PROFILE`, `WE_AGENT_DIR`.

The browser executable is resolved from `--binary`, `WE_CHROMIUM_BIN`, then
`PATH`: `chromium`, `chromium-browser`, `google-chrome`,
`google-chrome-stable`, `chrome`. Chromium is launched with
`--remote-debugging-port`, a dedicated `--user-data-dir` (required for Google
Chrome 136+ remote debugging), `--no-first-run`, `--no-default-browser-check`
and `--headless=new` when no display is available.

stdout is reserved for MCP JSON-RPC messages; diagnostics go to stderr.
The server exposes `browser_status`, `browser_tabs`, `browser_navigate`,
`browser_snapshot`, `browser_click`, `browser_type`, `browser_evaluate`,
`browser_screenshot` and `browser_wait`.

## Test

```sh
make test-mcp-chromium
```

Tests use a fake CDP server (HTTP discovery plus WebSocket) for unit and MCP
protocol coverage; the live Chromium test is skipped when Chromium is
unavailable and in `-short` mode. The server closes the CDP connection and
any browser process it launched when stdin reaches EOF.
