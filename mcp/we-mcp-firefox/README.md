# we-mcp-firefox

External stdio Model Context Protocol server for Firefox (WebDriver BiDi on
`127.0.0.1`). It is a separate Go module and executable: it does not import
the `we` core, and the `we` executable does not contain it. Its shared
browser/MCP core is `pkg/mcpbrowser` in the repository module. `we` starts
the server as a normal external MCP server from `mcp.yaml` or a `runtime: mcp`
extension (`extensions/firefox/servers.yaml`).

The tool contract is the same nine `browser_*` tools as `we-mcp-chromium`
(conditional parity of the two browser extensions).

## Build

```sh
make build-mcp-firefox       # bin/we-mcp-firefox (from repository root)
```

or directly:

```sh
cd mcp/we-mcp-firefox
CGO_ENABLED=0 go build -o ../../bin/we-mcp-firefox .
```

## Usage

```sh
we-mcp-firefox [options]
```

Options: `--port`, `--profile`, `--binary`, `--headless`, `--visible`,
`--screenshot-dir`, `--timeout`, `--version`, `-h/--help`. Environment:
`WE_FIREFOX_BIN`, `WE_FIREFOX_PROFILE`, `WE_AGENT_DIR`.

stdout is reserved for MCP JSON-RPC messages; diagnostics go to stderr.
The server exposes `browser_status`, `browser_tabs`, `browser_navigate`,
`browser_snapshot`, `browser_click`, `browser_type`, `browser_evaluate`,
`browser_screenshot` and `browser_wait`.

## Test

```sh
make test-mcp-firefox
```

Live Firefox tests are skipped when Firefox is unavailable and in `-short`
mode. The server closes the WebDriver BiDi session and any Firefox process it
launched when stdin reaches EOF.
