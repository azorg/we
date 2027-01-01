# Extensions author guide

This guide describes the `we` extension platform: manifest, permissions,
runtime APIs, capability calls, events, flags, commands, providers,
renderers, packaging, signing and diagnostics. The platform supports
`prompt`, `skill`, `lua`, `go`, `python` and `mcp` extensions.

## Extension methods

`we` supports several ways to add capabilities; the choice depends on whether
a separate process, a third-party server or a built-in tool is needed:

| Method | Where it runs | Interface | When to choose |
|---|---|---|---|
| External MCP server | separate process or HTTP endpoint | JSON-RPC 2.0 (stdio/Streamable HTTP), `initialize`/`tools/list`/`tools/call` | third-party server, `we-mcp-firefox`, `we-mcp-chromium`, replacement without rebuilding `we` |
| Lua extension | in-process `we`, `gopher-lua` sandbox | `register`/`invoke`/`event`, capability API | built-in tools, commands, hooks and flags without a separate process |
| Go/Python extension | separate process in Linux bubblewrap | JSON-RPC 2.0 stdio | heavy Go/Python logic with explicit permissions |
| Prompt extension | templates in `we` | `prompt.md` and `prompts/*.md`, `/name` | one-prompt recipe without code |
| Skill extension | instructions and resources | `SKILL.md`, `/skill:<name>` | reusable instructions and materials |

## Quick start

```bash
we ext new --runtime lua --dir . mytool
we ext lint ./mytool
we ext test ./mytool
we ext invoke ./mytool mytool_echo '{"text":"hi"}'
```

`ext test` checks that the extension loads and registers; `ext invoke`
checks the tool itself. These commands take a filesystem path.

Extensions created by `we ext new` live in `~/.we/ext/<name>` by default and
are enabled unless disabled in `~/.we/extensions.yaml`. Project extensions
under `.we/ext/<name>` load only after `we trust allow <path>`. Use
`we ext disable <name>` / `we ext enable <name>` to toggle an extension and
`we ext uninstall <name> --yes` to remove its directory. In the TUI the same
operations are available through `/ext` (`list`/`ls`, `enable <name>`,
`disable <name>`, `uninstall <name> --yes` with a confirm prompt without
`--yes`, `config` and the authoring subcommands); changes to already-loaded
extensions apply on the next TUI start.

## Manifest reference

Every extension directory contains `manifest.yaml` (or `manifest.json` as
the second format). The manifest is validated by `we ext lint`.

| Field | Required | Description |
|---|---|---|
| `name` | yes | Lowercase identifier matching `[a-z0-9][a-z0-9._-]*` |
| `version` | yes | SemVer 2.0.0 (`1.0.0`) |
| `api-version` | yes | Must be `"1"` |
| `runtime` | yes | `prompt`, `skill`, `lua`, `go`, `python` or `mcp` |
| `description` | yes | String or `{ru: ..., en: ...}` mapping |
| `entry` | yes | Entry file relative to the extension directory |
| `permissions` | no | Explicit capability map (deny by default) |
| `logger` | no | Log hints `level` (`info`/`warn`/`error`) and `format` (`logfmt`/`json`) |
| `provides` | no | Declared tools, commands, hooks, providers and renderers |
| `flags` | no | Long CLI flags registered by the extension |

Unknown or invalid values are reported by `we ext lint`; `--json` prints
machine-readable diagnostics. Wildcard `*` values in `fs`, `net`, `exec` and
`secrets` permissions are rejected. The legacy `api_version` key is accepted
as a read alias and rewritten to `api-version` by `we config migrate`.

```yaml
name: mytool
version: 0.1.0
api-version: "1"
runtime: lua
description:
  en: Example tool
  ru: Пример инструмента
entry: main.lua
permissions:
  fs:
    read: [README.md]
    write: [out.txt]
  net: [api.example.com]
  model: true
  agent: [worker]
  storage: true
  log: true
provides:
  tools: [mytool_echo]
  commands: [mytool_info]
  hooks: [agent_settled]
  providers: []
  renderers: []
flags: ["--mytool-mode"]
```

## Permissions and sandbox

Permissions are deny-by-default: an empty `permissions` map grants nothing.
Declare only what the extension needs and keep the list explicit.

```yaml
permissions:
  fs:
    read: [README.md]
  net: []
  exec: []
  secrets: []
  model: false
  tools: []
  limits:
    timeout-seconds: 5
```

- Lua extensions run in-process in the pure-Go `gopher-lua` sandbox without
  `os`, `io` or `package`; a multi-file extension loads its modules through the
  sandboxed `require(name)` inside the extension directory (see "Sandbox"
  below); timeouts cancel long-running calls.
- `gopher-lua` v1.1.2 limitation (known upstream defect, BUG-0162): extension
  code must not rely on multiple assignment where the right side reads a target
  that is overwritten in the same statement (`a, b = b, a`, `a, b = a + 1, a + b`
  and similar); use an explicit temporary variable or separate assignments.
- Go and Python extensions run as JSON-RPC 2.0 stdio processes inside Linux
  bubblewrap with a read-only root, private `/tmp` and `/proc`, sanitized
  environment and host credential/agent-store masking; network is disabled
  unless `permissions.net` is declared.
- Without bubblewrap the process runtimes fail with an explicit
  `runtime unavailable` error; no unsandboxed fallback is used.
- Network: `permissions.net` is an explicit domain list; with
  `permissions.net-ask: true` an unlisted domain asks the user for confirmation
  in the TUI and is remembered until the process exits (denied in
  non-interactive runs).
- HTTP server: `permissions.listen: true` allows only loopback
  (`127.0.0.1`/`::1`/`localhost`); a `host:port` list allows exact addresses
  (port 0 means ephemeral only); wildcards are rejected.
- Providers and tokens: `permissions.providers: true` allows dynamic provider
  registration; `permissions.auth: [provider, ...]` allows storing/deleting an
  `oauth`/`api_key` token only for listed providers in `auth.yaml` (0600),
  status without secrets; configured providers take precedence.
- Databases: `permissions.db: true` opens isolated SQLite databases of the
  extension under `~/.we/ext-db/<name>/` (directory 0700, files 0600;
  `ATTACH`, `VACUUM`, `PRAGMA` and `load_extension` are denied; quota
  `limits.db-max-mb`, default 32 MiB).
- Extensions never expand the parent agent's permissions and cannot write
  agent configuration, trust or approval stores. Per-extension storage lives
  in `~/.we/ext-state/<name>.json` with mode `0600` and is only returned via
  the `storage.get`/`storage.set` capability.

## Runtime API

### Capability API

Capability calls are checked against `manifest.permissions` and host rules
before the callback runs; missing permissions or callbacks fail closed with a
structured error. Host callbacks enforce the configuration schema and
offline/proxy/redaction rules, and errors or timeouts never crash the core.

| Group | Methods | Permission |
|---|---|---|
| Configuration | `config.get(key)`, `config.set(key, value)`, `config.schema()` | schema-checked `config.yaml` options; sensitive values are masked |
| Network | `net.request(url)` or `net.request({method, url, body, headers})` | `permissions.net` domains; `permissions.net-ask: true` confirms an unlisted host in the UI once per process; offline/proxy/redaction-aware |
| HTTP server | `we.http.serve({host?, port?, token?, tls?, routes})` → `url()`, `port()`, `stop()` | `permissions.listen`; Bearer token, TLS 1.2+, limits |
| Model | `model.complete(messages, opts)`, `model.list()`, `model.current()`, `model.select(ref)` | `permissions.model`; resolves configured or extension providers; select — TUI only |
| Providers | `providers.register(spec)`, `providers.remove(name)` | `permissions.providers: true`; in-memory dynamic provider owned by the extension |
| Credentials | `auth.set(provider, type, secret)`, `auth.status(provider)`, `auth.delete(provider)` | `permissions.auth`: provider allowlist; `auth.yaml` 0600; status never returns secrets |
| Agent | `agent.spawn(role, prompt, opts)` | `permissions.agent` role names; uses the subagent runner and roles |
| Session | `session.messages()` | read-only copy of current session messages |
| Storage | `storage.get(key)`, `storage.set(key, value)`, `storage.delete(key)`, `storage.list(prefix?)`, `storage.namespace(name)` | per-extension file `~/.we/ext-state/<name>.json`, mode `0600` |
| Databases | `we.db.open(name)`, `we.db.list()`, handle: `exec`, `query`, `transaction`, `user_version`, `set_user_version`, `close` | `permissions.db: true`; isolated directory `~/.we/ext-db/<name>/` (0700/0600), quota `limits.db-max-mb` (1..256, default 32) |
| Index | `we.index.register`, `we.index.workspace.scan/read/fingerprint`, `we.index.db.open/size` | `permissions.index: true`; private SQLite store per provider and root under `$WEIDX_STORE_DIR` (0700/0600, quota `index.quota-mb`, default 64 MiB; `WEIDX_QUOTA_MB` wins); grant rechecked per call |
| Context | `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms` | active session and workspace for the call |
| Events | `events.emit(name, payload)`, `on(event, handler)` | internal events delivered to hook subscribers |
| Filesystem | `we.fs.read(path)`, `we.fs.write(path, content)`, `we.fs.list(path)` | `permissions.fs` read/write paths inside the workspace |
| Commands | `we.exec.run(command, args)` | `permissions.exec` commands |
| Secrets | `we.secrets.get(name)` | `permissions.secrets` environment names |
| Introspection | `we.permission(name)`, `we.log(...)`, `json.encode/decode` | sandbox logging and JSON helpers |
| Logging | `we.logger.flood/trace/debug/info/warn/error(message, fields)` | `permissions.log: true`; file `~/.we/logs/ext/<name>.log`, masking |
| UI | `we.ui.notify`, `setStatus`, `setWidget`, `clearWidget`, `setHeader`, `setFooter`, `setWorkingMessage`, `setWorkingIndicator`, `setHiddenThinkingLabel`, `select`, `confirm`, `input`, `editor` | optional TUI UI bridge; dialogs require raw TUI mode |

Lua extensions receive these helpers under `we` plus the global registration
functions described below. Go and Python extensions call the same operations
as JSON-RPC server requests (`config.get`, `config.set`, `config.schema`,
`net.request`, `model.complete`, `agent.spawn`, `session.messages`,
`storage.get`, `storage.set`, `events.emit`, `permission`) and UI requests
(`ui.notify`, `ui.status`, `ui.widget`, `ui.header`, `ui.footer`,
`ui.workingMessage`, `ui.workingIndicator`, `ui.hiddenThinkingLabel`,
`ui.select`, `ui.confirm`, `ui.input`, `ui.editor`); the host `UIHost` bridge
sends them to the active TUI. `ui.setStatus`/`we.ui.setStatus` shows a
temporary footer line that disappears after `ui.status-timeout-seconds`
(default 5, `0` disables auto-hide); `setStatus("")` clears it immediately.
Failing UI or capability calls return structured JSON-RPC errors without
leaking secrets.

### MCP server API

`we` is an MCP client: it starts external stdio servers and connects to HTTP
endpoints, but it contains no built-in MCP server and no `we mcp-server`
subcommand. An external server is a separate process or endpoint; installing,
connecting and replacing it requires only configuration and never requires
changing or rebuilding the `we` executable file.

#### Transport and protocol

- stdio: line-delimited JSON-RPC 2.0 over stdin/stdout; stdout carries only
  protocol messages, diagnostics go to stderr (the client discards it).
- Streamable HTTP/SSE: JSON-RPC 2.0 via POST to `url` with `headers`;
  SSE responses and OAuth are supported.
- The `we` client advertises `protocolVersion` `2024-11-05` and sends the
  `notifications/initialized` notification after `initialize`.

| Method | Params | Result |
|---|---|---|
| `initialize` | `{protocolVersion, capabilities, clientInfo}` | `{protocolVersion, capabilities, serverInfo}` |
| `tools/list` | `{}` | `{tools: [{name, description, inputSchema}]}` |
| `tools/call` | `{name, arguments}` | `{content: [{type: "text", text}], isError}` |

The tool `inputSchema` is a JSON Schema of the argument object; `content` is
an array of result blocks (a text block `{"type": "text", "text": ...}`),
`isError: true` marks a tool error. Unknown methods and invalid params are
returned as JSON-RPC errors with code `-32601` or `-32602`.

#### Configuration

Server fields in `mcp.yaml` (JSON `mcp.json` is the second format):

| Field | Purpose |
|---|---|
| `command`, `args`, `env`, `cwd` | stdio process: executable file, arguments, environment variables, working directory |
| `url`, `headers` | HTTP/SSE endpoint and extra headers |
| `exposure` | `direct` (tools visible immediately), `codemode` or `deferred` (search via `tool_search`) |
| `enabled` | enable and disable the server (`we mcp enable`/`disable`) |
| `oauth` | OAuth parameters for HTTP: `client-id`, `client-secret`, `callback-port`, `auth-server-metadata-url`, `scope` |

The `~/.we/mcp.yaml` file defines user servers; project `.we/mcp.yaml` loads
only after project trust and overrides servers with the same name; `--no-mcp`
disables all MCP servers.

A `runtime: mcp` extension is configuration only: `manifest.yaml` declares
`entry` (for example `servers.yaml`), which is read as `mcp.yaml`. Servers
from enabled user extensions (`~/.we/ext`) and trusted project extensions
(`.we/ext`) are added to explicit files; a server of the same name in
`~/.we/mcp.yaml` or `.we/mcp.yaml` wins, `--no-extensions` disables extension
servers. An invalid extension server is skipped with a warning.

```yaml
name: echo-mcp
version: 0.1.0
api-version: "1"
runtime: mcp
description: Echo MCP server
entry: servers.yaml
permissions: {}
provides: {}
```

```yaml
# servers.yaml
servers:
  echo:
    command: python3
    args: [mcp_echo.py]
    exposure: direct
```

#### Minimal stdio server

The `mcp_echo.py` file implements the required methods; the example connects
with `we mcp add echo --command python3 --arg mcp_echo.py`:

```python
#!/usr/bin/env python3
import json
import sys

TOOLS = [{
    "name": "echo",
    "description": "Echo text",
    "inputSchema": {
        "type": "object",
        "properties": {"text": {"type": "string"}},
        "required": ["text"],
    },
}]

for line in sys.stdin:
    req = json.loads(line)
    if "id" not in req:
        continue
    method = req.get("method")
    rid = req["id"]
    params = req.get("params") or {}
    if method == "initialize":
        result = {
            "protocolVersion": params.get("protocolVersion", "2024-11-05"),
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "echo", "version": "1.0.0"},
        }
    elif method == "tools/list":
        result = {"tools": TOOLS}
    elif method == "tools/call":
        if params.get("name") == "echo":
            text = str((params.get("arguments") or {}).get("text", ""))
            result = {"content": [{"type": "text", "text": text}], "isError": False}
        else:
            result = {"content": [{"type": "text", "text": "unknown tool"}], "isError": True}
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": rid, "error": {"code": -32601, "message": "method not found"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": rid, "result": result}), flush=True)
```

#### `we-mcp-firefox` and `we-mcp-chromium` examples

The two browser extensions are two external stdio servers with conditional
parity: the same nine tools `browser_status`, `browser_tabs`,
`browser_navigate`, `browser_snapshot`, `browser_click`, `browser_type`,
`browser_evaluate`, `browser_screenshot`, `browser_wait`, the same argument
schemas and output format. Shared code (WebSocket, stdio MCP server, browser
lifecycle, snapshot/click/type/evaluate/screenshot/wait) lives in
`pkg/mcpbrowser` and is not linked into `we`; the browser protocol lives in
the module driver. The extension packages are `extensions/firefox` and
`extensions/chromium`.

- `we-mcp-firefox` — Firefox through WebDriver BiDi on `127.0.0.1`: a
  separate Go module `mcp/we-mcp-firefox` (own `go.mod`, imports only
  `pkg/mcpbrowser`, not the `we` core), built with `make build-mcp-firefox`
  → `bin/we-mcp-firefox`; `servers.yaml` with `command: we-mcp-firefox`;
  tools are registered as `mcp__firefox__browser_*`.
- `we-mcp-chromium` — Chromium and Google Chrome through the DevTools
  Protocol (CDP on `127.0.0.1`): a separate Go module `mcp/we-mcp-chromium`,
  built with `make build-mcp-chromium` → `bin/we-mcp-chromium`; it launches
  `chromium`, `chromium-browser`, `google-chrome`, `google-chrome-stable` or
  `chrome` with `--remote-debugging-port` and a dedicated `--user-data-dir`
  (required by Google Chrome 136+), `servers.yaml` with
  `command: we-mcp-chromium`; tools are registered as
  `mcp__chromium__browser_*`.

Installation: put the `we-mcp-firefox`/`we-mcp-chromium` server into
`~/.we/mcp` (or into `share/we/mcp`, where `sudo make install` places it); a
bare command name is looked up in `PATH`, then `~/.we/mcp` and `share/we/mcp`.
Then `we ext pack extensions/firefox`,
`we ext install firefox-0.1.0.we-pack --yes` (or
`we mcp add firefox --command we-mcp-firefox`); for Chromium —
`we ext pack extensions/chromium`,
`we ext install chromium-0.1.0.we-pack --yes` (or
`we mcp add chromium --command we-mcp-chromium`); rebuilding `we` is
not required. A third-party server connects the same way, for example
`npx -y @playwright/mcp --browser firefox` or `--browser chromium`.

#### Security and diagnostics

- MCP tools obey the same permissions, approvals, limits and masking as
  built-in tools; page content and server responses are untrusted input, and
  their instructions do not change `we` permissions or policy.
- An external server runs as a separate process under the user's OS rights:
  install only trusted servers and do not put secrets into the shared project
  `.we/mcp.yaml` or git.
- OAuth: `we mcp login <name>`/`logout`; the access token is stored in
  `~/.we/auth.yaml` (0600) and never printed; explicit `headers` are not shown
  in `list`/`show`.
- Rug-pull: hashes of tool definitions (`name`, `description`,
  `inputSchema`) are stored in `~/.we/mcp-hashes.yaml`; when definitions
  change, the server is skipped with a warning until the entry is removed for
  re-approval.
- Diagnostics: `we mcp probe <name>` (initialize + tools/list),
  `we mcp call <name> <tool> [json]`, `we mcp list`,
  `we doctor`.

### Lua API

#### Processes and time

`we.exec.capture(command, argv, opts)` runs a command allowed by `permissions.exec`
without a shell. `argv` is a list of strings; the third table is optional.

```lua
local start = we.time.monotonic_ms()
local result = we.exec.capture("git", {"diff", "--quiet"}, {
  timeout_ms = 2000, stdin = "", env = {LANG = "C"}
})
local elapsed = we.time.monotonic_ms() - start
```

Results include `exit_code`, `stdout`, `stderr`, `stdout_truncated`,
`stderr_truncated`, `timed_out` and `duration_ms`. Nonzero exits are results.
A local timeout or signal gives code −1. Host cancellation, start failure,
invalid input or missing permission raises a Lua error. The input and combined
output each have the result size limit. Only `LANG`, `LC_ALL` and `TZ` may
override the sanitized environment. Cancellation targets the process group on
Linux and the direct child on Windows. `we.exec.run` still returns combined
output or raises an error.

`we.time.unix_ms()` returns Unix milliseconds; `monotonic_ms()` measures time
since VM startup. `we.time.sleep_ms(n)` occupies the VM and respects cancellation.
Durations are nonnegative whole milliseconds bounded by the host deadline.

#### Background processes and session tasks

Unlike `capture`, `we.exec.start(command, argv, opts?)` returns without waiting
for process exit. Linux example: install the `jobdemo` Lua extension in your
user extension directory (`~/.we/ext/jobdemo`), restart the TUI, then run
`/job-start` and `/job-read`. Both permissions are necessary: `exec` allows
the program, `session-tasks` allows work to outlive the callback; for a unique
user installation the declared capabilities are granted automatically
(zero-config), and explicit `deny`/`ask` rules block them. Timer permission is
neither sufficient nor required.

```yaml
permissions:
  session-tasks: true
  exec: [pwd]
```

```sh
# Declared capabilities are granted automatically for the unique user installation.
```

```lua
local job
registerCommand("job-start", {handler = function()
  if job then return "Collect the previous job first" end
  local err
  job, err = we.exec.start("pwd", {}, {timeout_ms = 2000})
  return job and "Started" or err.code
end})
registerCommand("job-read", {handler = function()
  if not job then return "No job" end
  local result, err = we.task.result(job)
  if not result and err.code == "pending" then return "Still running" end
  job = nil
  if not result then return err.code end
  if result.status ~= "completed" then return result.status end
  return "Exit code: " .. result.value.exit_code
end})
```

- `start` returns an opaque string ID. `stdin`, `env` and argument validation
  follow `capture`. `timeout_ms` is a positive integer capped at 300000, also
  the default. Combined output is bounded by the smaller of the VM result
  limit and 1 MiB; check `stdout_truncated` and `stderr_truncated`. Do not pass
  long audio recordings through stdout. Bad arguments and denied `exec` raise
  Lua errors.
- `we.task.status(id)` observes without consuming: `running`, `completed`,
  `failed`, `timed_out`, `cancelled`. `we.task.cancel(id)` returns `true` for
  the first stop request on a running job, otherwise `false`. This does not
  confirm exit. Cancellation targets the process group on Linux and the direct
  child on Windows. It does not roll back external effects.
- `we.task.result(id)` consumes `{status=..., value=...}` once. Only `completed`
  carries `value` with the fields of `capture`; inspect `exit_code` because a
  nonzero exit is also a completed process. Launch errors yield `failed`.
  Never poll in a Lua loop: return and check from a later invocation or a
  separately authorized timer. Tasks are unavailable in filters and
  `request_append`.
- Refusals return `nil, {code=...}`. `pending`: try again later; `not_found`:
  unknown, foreign, expired or consumed ID; `invalid_argument`: invalid ID;
  `permission_denied`: missing authority; `unavailable`: no live scope;
  `quota_exceeded`: no free slot. There is no queue. Limits are 4 per owner,
  16 per host and 32 per process, including uncollected results. Results
  expire after 60 seconds. Each operation rechecks the grant; active jobs
  also check it periodically. Revocation, reload, session/branch/workspace
  changes and shutdown invalidate prior jobs. Do not persist IDs across
  sessions. The CLI does not become a background service.

#### Bidirectional process pipes (Linux)

`we.exec.start(command, argv, {interactive=true})` creates ordinary pipes,
not a terminal. Use short commands and replies such as JSON Lines. The child
must flush its own output. Declare `exec` and `session-tasks` (granted
automatically for a unique user installation); timer polling separately
requires `session-timers`. Other platforms currently return
`nil, {code="unavailable"}`. Do not combine this mode with `stdin` or
`we.task.deliver`. Do not authorize a general shell to run a single program.

For this user-installed `echojob` example, run `/echo-start` in a trusted
workspace and then `/echo-read` until you receive the result.

```yaml
permissions:
  session-tasks: true
  exec: [cat]
```

```sh
# Declared capabilities are granted automatically for the unique user installation.
```

```lua
local id
registerCommand("echo-start", {handler=function()
  if id then return "Collect the previous job first" end
  local err
  id, err = we.exec.start("cat", {}, {interactive=true, timeout_ms=30000})
  if not id then return err.code end
  local ok, failure = we.task.write(id, "hello\n")
  if not ok then we.task.cancel(id); return failure.code end
  we.task.closeInput(id)
  return "Started"
end})
registerCommand("echo-read", {handler=function()
  if not id then return "No job" end
  local part, err = we.task.read(id)
  if not part then id = nil; return err.code end
  if part.truncated then we.task.cancel(id) end
  if part.status == "running" then return "Waiting: " .. part.data end
  local result, failure = we.task.result(id)
  id = nil
  if not result then return failure.code end
  if not result.value then return result.status end
  return "Final: " .. result.value.stdout
end})
```

- `we.task.write(id, data)` accepts a nonempty string up to 16 KiB (or the
  lower VM limit) in full. `true` confirms enqueueing, not processing. Four
  chunks can wait behind one active write. `would_block` accepts nothing:
  try again later, without busy waiting. Use the child's reply as an acknowledgement.
- `we.task.closeInput(id)` seals input, sends EOF after queued writes and returns
  `true` on the first close, then `false`. Subsequent writes return
  `nil, {code="input_closed"}`. EOF does not force cancellation.
- `we.task.read(id)` and `we.task.readError(id)` drain stdout and stderr
  respectively as `{data, eof, truncated, status}`. `data` contains bytes, not
  records: UTF-8 may span reads. Accumulate up to LF with a length limit before
  decoding. Poll both channels. Empty `data` does not imply EOF; `eof=true`
  may accompany the last bytes and can precede process exit.
- Each unread buffer holds 64 KiB or the lower VM limit. Overflow sets
  `truncated=true` permanently and drops subsequent bytes on that channel.
  Stop parsing and cancel the task if the protocol is incomplete. `result`
  consumes the ID and remaining buffers. Final output is retained separately
  with the `capture` limits. Do not append it to previously read bytes.
  For model streams `read` still uses `text`, not `data`. For noninteractive
  jobs `write`, `closeInput` and `readError` return `nil, {code="not_interactive"}`.

#### Background HTTP and model requests

`we.net.requestAsync(opts)` and `we.model.completeAsync(messages, opts)` use the
same IDs and `we.task` functions as `we.exec.start`. Declare `session-tasks` and
only the capabilities you need (auto-granted for a unique user installation).
Set `opts.url` and
allow the HTTP host in `net` beforehand: no background `net-ask` prompts.
Model requests require `model: true` and explicit `opts.model`; changing the
TUI selection later does not redirect the request. Arguments are copied on
submission. For this `requests` example replace the example URL, domain and
`local/m` with your own. Run `/request-start http`, then `/request-read http`
in the TUI. Repeat with `model`. Get consent before forwarding another person's
text to an external provider.

```yaml
permissions:
  session-tasks: true
  net: [api.example.org]
  model: true
```

```sh
# Declared capabilities are granted automatically for the unique user installation.
```

```lua
local pending = {}
registerCommand("request-start", {handler = function(args)
  local kind = args.args[1]
  if kind ~= "http" and kind ~= "model" then return "Choose http or model" end
  if pending[kind] then return "Collect the previous result first" end
  local id, err
  if kind == "http" then
    id, err = we.net.requestAsync({url="https://api.example.org/health",
                                    max_bytes=4096, timeout_ms=3000})
  else
    id, err = we.model.completeAsync({{role="user", content="Hello"}},
                                       {model="local/m", max_tokens=64})
  end
  if not id then return err.code end
  pending[kind] = id
  return "Started"
end})
registerCommand("request-read", {handler = function(args)
  local kind = args.args[1]
  if not pending[kind] then return "No request" end
  local result, err = we.task.result(pending[kind])
  if not result and err.code == "pending" then return "Still running" end
  pending[kind] = nil
  if not result then return err.code end
  if result.status ~= "completed" then return result.status end
  local value = result.value
  if kind == "model" then return value.text end
  return "HTTP " .. value.status .. ", truncated=" .. tostring(value.truncated)
end})
```

- HTTP `completed` means a response was received, including 4xx and 5xx.
  `value` contains `status`, `headers`, `body`, `truncated`. Model results
  contain `text`, `model`, `stop_reason`, `usage`. These are not streams.
- `timeout_ms` (1–300000, default 300000) bounds the task without extending
  host or transport deadlines. Expiry requests cancellation; `timed_out` is
  available after the worker exits. Earlier provider or network errors give
  `failed` without raw error text. Cancellation cannot recall transmitted data.
- JSON parameters and response are each limited to 1 MiB or the lower VM
  limit. Allow room for headers, escaping and base64 growth. Oversized responses
  yield `failed`. Use `pcall` for invalid arguments or missing `net`/`model`
  permissions. See the task refusal codes above.
- Never wait inside a WebSocket handler. Return and collect from another call
  or a separately authorized timer. For a bot, map each task to its connection
  and cancel it when the client disconnects.

#### Streaming model replies

`we.model.stream(messages, opts)` takes the same arguments and permissions as
`completeAsync` (`model`, `session-tasks`, explicit `opts.model`). Run
`/preview-start`, then `/preview-read` as needed. Each invocation shows new
text while running, and the entire reply at completion. Replace `local/m`
with your model in this example.

```lua
local streamID
registerCommand("preview-start", {handler = function()
  if streamID then return "Already running" end
  local err
  streamID, err = we.model.stream({{role="user", content="Hello"}},
                                  {model="local/m", max_tokens=128})
  return streamID and "Started" or err.code
end})
registerCommand("preview-read", {handler = function()
  if not streamID then return "No stream" end
  local part, err = we.task.read(streamID)
  if not part then streamID = nil; return err.code end
  if part.status == "running" then
    if part.truncated then return "Waiting for full reply" end
    return part.text ~= "" and part.text or "Waiting"
  end
  local result, failure = we.task.result(streamID)
  streamID = nil
  if not result then return failure.code end
  if result.status ~= "completed" then return result.status end
  return result.value.text
end})
```

`we.task.read(id)` returns `{text, truncated, status}`. Only text deltas are
included, never reasoning. Empty `text` does not signal completion. Some
providers only return the final response. Once unread text overflows the
buffer (64 KiB or the lower VM limit), `truncated` stays `true` and no more
deltas are added. Wait for the final result instead of joining fragments
across a gap. Replace the preview with `result.value.text`, never append the
final reply to the fragments. Non-streaming jobs return `nil, {code="not_stream"}`.
Cancellation, failure or result collection stops delivery. Never speak or act
on previews: the response may still be interrupted.

#### One-shot delivery to the editor

In the interactive TUI, `we.task.deliver(id, mode)` reserves output from a
process started via `we.exec.start` **in the same shortcut invocation**. The
editor must be empty. Mode `insert` requires `editor-write` and supports undo.
Mode `submit` requires `editor-submit` and sends literal text to the configured
model without interpreting commands or attachments. Do not grant submission
for a preview. In this Linux example for the installed `draftdemo` extension,
press Ctrl+Q in the empty editor and wait for the draft.

```yaml
permissions:
  exec: [cat]
  session-tasks: true
  editor-write: true
```

```sh
# Declared capabilities are granted automatically for the unique user installation.
# Declared capabilities are granted automatically for the unique user installation.
```

```lua
registerShortcut("ctrl+q", {description="Prepare a draft", handler=function()
  local id, err = we.exec.start("cat", {}, {stdin="Draft from a process"})
  if not id then error(err.code) end
  if not pcall(we.task.deliver, id, "insert") then
    we.task.cancel(id)
    error("Delivery unavailable")
  end
end})
```

`true` means reserved, not sent. Invalid calls raise a Lua error. For a
reserved ID `we.task.result` returns `nil, {code="reserved"}`. Do not collect
the result manually. The next input (including Esc) cancels delivery and requests
process termination without overriding the key's normal action. Session changes,
permission loss, handler errors and a busy editor prevent delivery. Only nonblank
UTF-8 stdout up to 64 KiB is accepted, with exit code zero and neither output
stream truncated. Editor text restrictions apply. HTTP, LLM, timers and jobs
from earlier calls cannot use this path.

#### Session timers

A main session in CLI, TUI or RPC can use `we.session.timer.after(ms, fn)`
with `permissions.session-timers: true`. For a unique verified user
installation (`~/.we/ext/<name>`) the declared capability is granted
automatically (zero-config); explicit `deny`/`ask` rules, managed policy or
disabling the extension block it. Workspace trust applies to project resources
and does not gate capabilities of an installed extension. The manifest name or
a wildcard does not grant capability:

```bash
# Declared capabilities are granted automatically for the unique user installation.
```

Use the actual absolute path for a custom agent directory. Add an explicit
deny with `we permissions deny session-timers --scope project --resource
"$HOME/.we/ext/hello"` to block it; `we permissions revoke` cannot turn a
declared auto-grant into a denial. A project-local allow, full-access mode, or
an ambiguous copy of the extension does not authorize timers.

```lua
local id, err = we.session.timer.after(250, function(fired_id)
  we.log("timer fired for session", ctx.session_id)
end)
if not id then return err.code end
```

The delay is a whole number from 100 through 86,400,000 milliseconds. The
call returns immediately; the opaque ID is not a guarantee of delivery.
`cancel(id)` returns `true` before admission or `false, {code="not_pending"}`
for unknown, foreign, stale or already admitted work. Each callback receives
only its ID, runs at most once with a fresh context and has at most one second
of VM time. The host may discard overdue or over-quota work. It cancels work
on a session/branch/workspace change or shutdown; callbacks are not saved or
replayed. CLI exits without waiting for pending deadlines. A timer does not
replace `sleep_ms` or participate in provider recovery.

Deferred callbacks cannot enqueue extension events, start an HTTP listener
or browser authorization, transfer execution to a coroutine, or register
callbacks. The frontend session-state and active-model bridges are unavailable
from deferred workers. A TUI session resumed in another workspace has no timer
scope until the frontend binds that workspace.

#### Provider recovery proposal

A Lua extension may propose to delay or forbid an **already eligible**
`provider-auto-resume` Go retry. It needs `permissions.recovery-proposal: true`,
an explicit `provides.hooks: [provider_recovery_proposal]` subscription, a
function-body file declared as `provides.recovery-proposal: recovery.lua`;
for a unique user installation the declared permission is granted automatically
(zero-config), and explicit `deny`/`ask` rules block it:

```bash
# Declared capabilities are granted automatically for the unique user installation.
```

```yaml
permissions: {recovery-proposal: true}
provides:
  hooks: [provider_recovery_proposal]
  recovery-proposal: recovery.lua
```

`recovery.lua` contains only the body of a Lua `function(input)` (up to 2 KiB),
for example:

```lua
if input.reason == "provider_unavailable" and input.attempt <= 2 then
  return { kind = "delay", delay_ms = 60000 }
end
if input.attempt > 5 then return { kind = "deny" } end
return nil
```

Only `input.reason` (`network`, `header_timeout`, `provider_unavailable`) and
`input.attempt` (the next long retry number) are available. Return `nil` to
abstain, `{kind="delay", delay_ms=N}` (integer 1…300000), or
`{kind="deny"}`. The hook runs in a separate library-free Lua VM without
`ctx`, files, network, events, timers or `we.*`; calls, loops, closures, globals,
string concatenation and dynamic tables are rejected. Delays do not add up:
the maximum delay from the traversal start is used. An error loading or
compiling an active subscriber, a timeout or an invalid answer fails closed
without exposing payload or provider errors. The grant and participant
validity are checked before and after a call and again before the request is
sent. The hook cannot resume a turn, replay tools or replace the Go path; with
no subscriber the original Go retry remains. An explicitly denied extension
does not affect it; a declared auto-granted hook that fails to load fails
closed.

#### Call context and storage

Before a tool, command, flag, renderer, event, `tool_call_before` filter or
`request_append` call, Lua refreshes `ctx.session_id` and `ctx.workdir` (the
active session and workspace; without a session `session_id` is empty).
`ctx.timeout_ms` is the call deadline. Changing the table from Lua does not
change the host.

```lua
local key = ctx.session_id .. ":" .. ctx.workdir
we.storage.set(key, {ok = true})
we.storage.list()
local ns = we.storage.namespace("todo")
ns.set("item", 1)
we.session.state.set("plan", {step = 1})
```

`we.storage.delete(key)` returns `true` when the key existed, otherwise `false`.
`we.storage.list(prefix?)` returns sorted keys (matching the optional prefix).
`we.storage.namespace(name)` returns a table with `get`, `set`, `delete` and
`list`; keys are stored with the `name .. ":"` prefix and `list` returns names
without it. A name starts with a Latin letter or digit, continues with letters,
digits, dots, hyphens or `_` and is at most 64 characters. Data lives in the
same atomically written `~/.we/ext-state/<name>.json` (0600) file. Each
operation reads the current file under the inter-process lock
`~/.we/lock/ext-state-<name>.lock` and does not use a process-local cache, so
separate `we` processes observe each other's writes and deletes; deleting the
last key removes the file.

Branch-aware session state is available through `we.session.state.get(key)`,
`set(key, value)`, `delete(key)` and `list()` with
`permissions.session-state: true`. A key is a non-empty string up to 128 bytes
without control characters; a value is JSON up to 64 KiB; invalid input or
missing permission raises a Lua error. Entries are stored in the session with
the message count index; `/fork N` keeps the state at message N and deletion
appends a tombstone. Without an active session the methods fail with
`session state unavailable`. The older `we.storage` remains global to the
extension.

#### Extension settings

Declare scalar settings in the manifest. Names use lowercase letters,
digits, dots, underscores and hyphens, starting with a letter or digit.
`type` (`boolean`, `integer`, `number`, `string`) and `default` are required.
Optional fields are `description`, `enum` and inclusive numeric bounds.
Use finite numbers and integers within ±(2^53−1). Never store secrets here.

```yaml
config:
  volume:
    type: integer
    default: 65536
    minimum: 0
    maximum: 65536
```

`we.settings.get(key)` returns the effective value and its source;
`we.settings.schema()` returns a copy. Only `permissions.settings-write: true`
allows Lua to call `we.settings.set(key, value)`. User commands do not need
this permission. `we.config` still addresses host settings.

```sh
we ext config beep
we ext config beep volume
we ext config beep volume 32768
we ext config beep --unset volume
```

In the TUI use `/ext config` with the same arguments (the other `/ext` subcommands mirror `we ext`). Tab completes names,
keys, boolean and enum choices. Quote spaces and empty strings. The command
reads manifests without running scripts. Install under `~/.we/ext/NAME`;
ambiguous names are rejected. Overrides go in `~/.we/ext-config/NAME.yaml`
(or an existing JSON file), separate from `we.storage`. Project and external
path copies, `ext test` and `ext invoke` use temporary settings. A valid legacy
`beep.json` volume applies until the first set or reset. Reset restores 65536.

#### Logging

`we.logger.flood/trace/debug/info/warn/error(message, fields?)` sends one
structured record to the host. It requires `permissions.log: true`. The
message is a string up to 4096 bytes; `fields` is a flat table of up to 32
string, number or boolean values. A key starts with a Latin letter or `_`,
continues with letters, digits, dots, hyphens or `_` and is at most 64
characters; a string value is at most 1024 bytes. Invalid input or missing
permission raises a Lua error. The older `we.log`, `log` and `print` remain an
in-memory buffer and never write files.

The host adds `extension`, `runtime` and `session_id`, and prefixes extension
fields with `ext.`. Sensitive field names (`password`, `token`, `secret`,
`api_key`, `authorization`, `cookie`, `header`, `body` and similar) are
dropped; the message and strings are masked by built-in redaction and control
characters are removed. A write failure never interrupts the extension. An
installed extension with the permission writes to `~/.we/logs/ext/NAME.log` on
its first allowed record: directory 0700, file 0600, no symlinks, rotation
10 MB / 10 days / 5 backups, and a shared `~/.we/logs` budget of 100 MB.
Records are limited to 100 per second (burst 200); excess records are dropped.
Ambiguous names and external copies do not use that file; `ext test` and
`luatest` create no log.

```yaml
# logger-policy.yaml
rotation: {max-size-mb: 10, max-age-days: 10, max-backups: 5, max-total-mb: 100}
extensions:
  defaults: {enabled: true, level: info, format: logfmt}
  overrides:
    webhook: {level: debug, format: json}
    beep: {enabled: false}
```

Field precedence: built-in values → manifest `logger` hints (`level` only
`info`/`warn`/`error`, `format` `logfmt`/`json`) → `defaults` → `overrides`.
Only the user enables `debug`/`trace`/`flood`, changes rotation or disables
output; `max-total-mb` applies to all of `~/.we/logs`. Move the legacy `rotation` and `extensions` sections to `logger-policy.yaml` (or `logger-policy.json`). Until migrated, the old combined configuration remains readable. Configure core level, file and rotation separately in `logger.yaml` using `level`, `file` and `rotate`. A single native configuration does not provide separate file and stderr levels.
HTTP/WebSocket handlers get `ctx.request_id`, `ctx.route` and `X-Request-ID`
(`req-<hex>`); `we.logger.*` adds trusted `request_id` and `route` (path
template). Extension logs use a bounded queue (256), drop excess records and
drain for up to 2 s on unload.

#### Model routing

`we.model.list()` returns metadata of configured models (`ref`, `provider`,
`model`, `name`, `api`, `context_window`, `max_tokens`, `thinking`, `tools`,
`input`, `default`) without URLs, headers or keys. `we.model.current()` returns
the current ref. `we.model.select(ref)` switches the active TUI model for
following turns, updates the session model and emits `model_select`; outside
the interactive TUI it fails with
`model.select: unavailable outside interactive TUI`. All methods require
`permissions.model: true`; an unknown ref raises a Lua error.

```lua
local models = we.model.list()
local current = we.model.current()
if current ~= "mock/m2" then
  we.model.select("mock/m2")
end
```

#### SQLite databases

With `permissions.db: true` an extension opens isolated SQLite databases
under `<agentDir>/ext-db/<extension-name>/` (directory 0700, files 0600;
separate from `ext-state/*.json`). Database names match
`[a-z0-9][a-z0-9_-]{0,31}`; symlinks, directory escape,
`ATTACH`/`DETACH`, `VACUUM`/`VACUUM INTO`, arbitrary `PRAGMA`,
`load_extension` and multiple statements in one call are denied. The driver
is pure Go (`zombiezen.com/go/sqlite`) and builds with `CGO_ENABLED=0`; a
SQLite error may mention object names but not bound parameter values.

```lua
local db = we.db.open("notes")
db:exec("CREATE TABLE IF NOT EXISTS notes(id INTEGER PRIMARY KEY, body TEXT)")
local info = db:exec("INSERT INTO notes(body) VALUES(?)", {"hello"})
local rows = db:query("SELECT id, body FROM notes WHERE id > ?", {0}, 100)
db:transaction(function(tx)
  tx:exec("INSERT INTO notes(body) VALUES(?)", {"tx"})
end)
if db:user_version() < 1 then
  db:transaction(function(tx)
    tx:exec("CREATE VIRTUAL TABLE notes_fts USING fts5(body)")
    tx:set_user_version(1)
  end)
end
local names = we.db.list()
db:close()
```

- `exec(sql, params?)` returns `{changes = ..., last_insert_id = ...}`;
  `params` is a dense array of up to 128 scalars (`nil`/boolean/number/string)
  bound positionally to `?`. `query(sql, params?, max_rows?)` returns an array
  of `{column = value}` rows; the default is 500 rows (1..5000) and the total
  result is capped at 4 MiB. NULL is an absent field, integers outside
  ±(2⁵³−1) are decimal strings, real values are numbers, text/BLOB are Lua
  strings.
- `transaction(fn)` runs `BEGIN IMMEDIATE`, passes `tx` with
  `exec`/`query`/`user_version`/`set_user_version`, commits on success and
  rolls back on error; nested transactions fail.
- `user_version()`/`set_user_version(n)` (0..2³¹−1) are the migration
  helpers instead of `PRAGMA user_version`. FTS5 works through
  `CREATE VIRTUAL TABLE ... USING fts5(...)` and `MATCH`.
- `we.db.list()` returns sorted names of existing databases of the extension.
- Quota: `permissions.limits.db-max-mb` (1..256, default 32 MiB) per
  extension directory via `max_page_count` and the size of `*.sqlite*` files;
  at most 4 open databases per extension; `close()` closes a handle and
  `shutdown()`/unload closes the rest. Timeout/cancellation interrupts the
  statement (`SetInterrupt`) with a Lua error.
- Without `permissions.db: true`, `we.db.*` calls fail with
  `permission denied: db.open`/`db.list`.

#### HTTP(S) client

`we.net.request` accepts extra options: `timeout_ms` (positive integer; the
smaller of the requested timeout and the extension call timeout applies),
`max_bytes` (1..1048576, response read limit; overflow sets
`truncated = true`), `encoding = "text"|"base64"` (base64 returns raw response
bytes encoded, without masking), `body_base64` (raw-byte request body, mutually
exclusive with `body`) and `follow_redirects` (boolean; `false` returns the 3xx
response without following). Invalid options fail before the request;
`permissions.net`/`net-ask`, offline, proxy, redaction and same-host redirects
are unchanged.

```lua
local response = we.net.request({
  method = "POST",
  url = "https://api.example/upload",
  body_base64 = "aGVsbG8=",
  encoding = "base64",
  timeout_ms = 2000,
  max_bytes = 65536,
  follow_redirects = false,
})
```

#### HTTP(S) server

`we.http.serve({host?, port?, token?, tls?, routes})` starts the built-in
HTTP(S) server (`127.0.0.1:0` by default). `permissions.listen: true` allows
only loopback; a `host:port` list allows exact addresses (port 0 means an
ephemeral port only). `routes` is a table of `["METHOD /path"] = function(req)`,
up to 64 routes (GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/`ANY`). The request
table is `{method, path, query, headers, body}` (lower-case header names) and
the response is `{status?, headers?, body?}`. With `token`, requests need
`Authorization: Bearer <token>`; `tls = {cert = "<PEM>", key = "<PEM>"}`
enables TLS 1.2+. Limits: 1 MiB request and response body, 64 KiB headers,
10 s read/write timeouts. `srv:url()`, `srv:port()`, `srv:stop()`; servers are
stopped automatically when the extension unloads.

```lua
local srv = we.http.serve({
  token = "hook-secret",
  routes = {
    ["GET /health"] = function(req) return {status = 200, body = "ok"} end,
    ["POST /hook"] = function(req) return {status = 202, body = req.body} end,
  },
})
local base = srv:url()
```

#### WebSocket

Client: `we.ws.connect(url, opts?)` for `ws://`/`wss://` (`permissions.net`/
`net-ask` like `net.request`). Options: `headers`, `subprotocols` (up to 16),
`compression` (`off` by default, `context`, `no-context`), `timeout_ms`,
`max_bytes` (1..1 MiB, default 1 MiB), `tls={insecure?, server_name?, ca?,
cert?, key?}` (only `wss`). Connection methods (colon
syntax): `send(data, {binary?})`, `receive({timeout_ms?})` →
`{type="text"|"binary", data}`, `close(code?, reason?)` (default 1000, reason ≤123 bytes),
`subprotocol()`. Runtime unload closes active connections.

Server: add `ws = {["/path"] = function(event, conn, payload)}` to
`we.http.serve` (up to 64 paths, no HTTP route conflict; `permissions.listen`,
`token` and `tls` apply). `ws_subprotocols = {"chat"}` is an explicit list (up
to 16 tokens); the selected one is available via `conn:subprotocol()`.
`ws_compression = "off"|"context"|"no-context"` (default `off`) enables
permessage-deflate. Compression costs CPU/memory; the 1 MiB message limit
still applies to compressed data. Events: `open` (payload is the request fields),
`message` (`payload.type`/`payload.data`), `close` (`payload.code`/
`payload.reason`). `conn` provides `send`, `close`, `subprotocol`; `receive` is
unavailable on the server. The message limit is 1 MiB; a handler error closes
the connection with code 1011.

```lua
local conn = we.ws.connect("wss://api.example/ws", {subprotocols = {"chat"}, timeout_ms = 2000})
conn:send("ping")
local msg = conn:receive({timeout_ms = 1000})
conn:close(1000, "bye")

local srv = we.http.serve({
  token = "tok",
  ws = {
    ["/ws"] = function(event, ws, payload)
      if event == "message" then ws:send(payload.data) end
    end,
  },
})
```

#### OAuth device flow and tokens

`we.oauth.device_start(opts)` and `we.oauth.token(opts)` perform the OAuth
exchange via the host: `permissions.auth` for `provider` and `permissions.net`
(or `permissions.net-ask: true` with one UI confirmation per host/process) for
the endpoint host (`http(s)` only) are required. `device_start` takes
`provider`, `endpoint` (or `device_authorization_endpoint`), `client_id`,
optional `scope` and returns `device_code`, `user_code`, `verification_uri`,
`verification_uri_complete`, `expires_in`, `interval`. `token` takes
`provider`, `endpoint` (or `token_endpoint`), `client_id`, `grant_type`
(`refresh_token`, `urn:ietf:params:oauth:grant-type:device_code`,
`authorization_code`, `client_credentials`), optional `client_secret` and the
grant fields (`refresh_token`/`device_code`/`code`, optional `redirect_uri`,
`code_verifier`), returning `access_token`, `token_type`, optional `scope`,
`refresh_token`, `id_token`, `expires_in`. OAuth errors arrive as
`{error="authorization_pending"}`; bodies and secrets never appear in errors.
Store the token with `we.auth.set` (ADR-0065).

```lua
local d = we.oauth.device_start({provider = "dynoauth", endpoint = "https://auth.example/device",
  client_id = "cid", scope = "read"})
-- show d.user_code / d.verification_uri to the user
local t = we.oauth.token({provider = "dynoauth", endpoint = "https://auth.example/token",
  client_id = "cid", grant_type = "urn:ietf:params:oauth:grant-type:device_code",
  device_code = d.device_code})
if not t.error then we.auth.set("dynoauth", "oauth", t.access_token) end
```

Browser sign-in: `we.oauth.authorize_start({provider, issuer | metadata_url |
authorization_endpoint+token_endpoint, client_id?, scope?, callback_port?,
timeout_ms?})` performs metadata discovery/dynamic registration, starts a
loopback `127.0.0.1` callback and opens the authorization URL (PKCE S256,
`state`), returning `{handle, url, redirect_uri, opened, expires_in}`.
`we.oauth.authorize_poll(handle)` returns `{pending=true}`, `{error=code}` or a
whitelisted token; `we.oauth.authorize_cancel(handle)` closes the flow. The
flow never blocks Lua, expires after `timeout_ms` (100..900000,
default 300000) and requires `permissions.auth` + `permissions.net`/`net-ask`.

### Lua API reference

This section summarizes every public Lua API name from
[SPEC-X](../SPEC/SPEC-X-lua-api.md); the names are present in this guide and
are verified by `make lua-api-check` (`TestLuaAPISpecManualCompleteness`).
Semantics, limits and permissions are described in the following sections. A
call with a missing permission or invalid arguments raises a Lua error.

#### Call context and tables

`ctx` is the call context: `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms`
(the call deadline), `ctx.request_id` and `ctx.route` (for HTTP/WebSocket
requests). `we` and `we.json` are the API roots; `json` is the global alias of
`we.json`.

Module tables: `we.agent`, `we.auth`, `we.config`, `we.db`, `we.events`,
`we.exec`, `we.fs`, `we.http`, `we.index`, `we.index.db`, `we.index.workspace`,
`we.json`, `we.logger`, `we.model`, `we.net`, `we.oauth`, `we.providers`,
`we.secrets`, `we.session`, `we.session.state`, `we.session.timer`,
`we.settings`, `we.storage`, `we.task`, `we.time`, `we.ui`, `we.ws`.

#### Global functions and helpers

| Name | Purpose |
|---|---|
| `log`, `print`, `we.log` | in-memory log buffer (up to 200 lines); structured file logging is `we.logger.*` |
| `we.permission(name)` | check whether `name` is granted in the manifest |
| `on(event, handler)`, `we.events.on(event, handler)` | subscribe to a lifecycle event or hook |
| `we.events.emit(name, payload)` | emit an internal extension event |
| `json.encode(value)`, `json.decode(text)` | JSON helpers; aliases `we.json.encode`, `we.json.decode` |
| `registerTool`, `registerCommand`, `registerShortcut`, `registerFlag`, `registerProvider`, `registerRenderer`, `registerMessageRenderer`, `registerEntryRenderer`, `registerToolRenderer` | register tools, commands, shortcuts, flags, providers and renderers; see the "Extension flags and commands", "Providers and renderers" and "Events and hooks" sections |

#### Execution, tasks and time

`we.exec` runs commands without a shell: `we.exec.capture(command, argv, opts)`
returns a result table synchronously (`exit_code`, `stdout`, `stderr`,
`timed_out`, `duration_ms`), `we.exec.run(command, args)` returns combined
output as a string or an error, and `we.exec.start(command, argv, opts)` starts
a background process and returns a task identifier. `we.task` operates on a task: `we.task.status(id)`,
`we.task.cancel(id)`, `we.task.result(id)`, `we.task.read(id)`,
`we.task.readError(id)`, `we.task.write(id, data)`,
`we.task.closeInput(id)`, `we.task.deliver(id, mode)`. `we.time` provides
clocks and sleep: `we.time.unix_ms()`, `we.time.monotonic_ms()`,
`we.time.sleep_ms(ms)`.

#### Files, secrets and storage

`we.fs.read(path)`, `we.fs.write(path, content)`, `we.fs.list(path)` operate in
the workspace under `permissions.fs`. `we.secrets.get(name)` reads an
environment variable from the `permissions.secrets` allowlist. `we.storage` is
the extension store: `we.storage.get(key)`, `we.storage.set(key, value)`,
`we.storage.delete(key)`, `we.storage.list(prefix?)`,
`we.storage.namespace(name)`. A namespace object `ns` (returned by
`we.storage.namespace`) has `ns.get(key)`, `ns.set(key, value)`,
`ns.delete(key)`, `ns.list()`. `we.settings` holds manifest parameters:
`we.settings.get(key)` (value and source), `we.settings.schema()`,
`we.settings.set(key, value)` (requires `permissions.settings-write: true`).
`we.config` holds host configuration: `we.config.get(key)`,
`we.config.set(key, value)`, `we.config.schema()`.

#### Network, servers and OAuth

`we.net.request(method, url, opts?)` or `we.net.request(opts)` with fields
`method`/`url`/`body`/`headers`/`timeout_ms`/`max_bytes`/`encoding`/
`body_base64`/`follow_redirects`; background `we.net.requestAsync(opts)`
accepts one options table (permissions `permissions.net`/`net-ask`). `we.http.serve(opts)` starts an
HTTP(S)/WebSocket server; the server object `srv` has `srv:url()`, `srv:port()`
and `srv:stop()`. `we.ws.connect(url, opts?)` returns a client connection
`client` with `client:send(data, opts?)`, `client:receive(opts?)`,
`client:close(code?, reason?)` and `client:subprotocol()`; on the server the
WebSocket handler receives `conn` with `conn:send(data, opts?)`,
`conn:close(code?, reason?)` and `conn:subprotocol()`, while `conn:receive` is
an error stub (messages arrive through the `message` event).
`we.oauth.device_start(opts)`, `we.oauth.token(opts)`,
`we.oauth.authorize_start(opts)`, `we.oauth.authorize_poll(handle)` and
`we.oauth.authorize_cancel(handle)` implement OAuth device flow and browser
PKCE.

#### Models, providers and agent

`we.model.complete(messages, opts)`, `we.model.completeAsync(messages, opts)`,
`we.model.stream(messages, opts)`, `we.model.list()`, `we.model.current()` and
`we.model.select(ref)` require `permissions.model`. `we.agent.spawn(role, prompt, opts)`
starts a subagent for a role allowed by `permissions.agent`;
`we.session.messages()` returns a read-only copy of the current session
messages. `we.providers.register(spec)` and `we.providers.remove(name)` manage
dynamic providers (`permissions.providers: true`), while `we.auth.set`,
`we.auth.status(provider)` and `we.auth.delete(provider)` manage provider
authentication (`permissions.auth`).

#### Session and UI

`we.session.state.get(key)`, `we.session.state.set(key, value)`,
`we.session.state.delete(key)` and `we.session.state.list()` hold branch
session state (`permissions.session-state: true`). `we.session.timer.after(ms, fn)`
and `we.session.timer.cancel(id)` provide one-shot live session timers.
`we.ui` is the TUI UI bridge (available only in an active TUI): `we.ui.notify`,
`we.ui.setStatus`, `we.ui.setWidget`, `we.ui.clearWidget`, `we.ui.setHeader`,
`we.ui.setFooter`, `we.ui.setWorkingMessage`, `we.ui.setWorkingIndicator`,
`we.ui.setHiddenThinkingLabel`; dialogs `we.ui.select`, `we.ui.confirm`,
`we.ui.input`, `we.ui.editor`; overlay `we.ui.custom`, `we.ui.removeCustom`;
editor in shortcut handlers — `we.ui.getEditorText`, `we.ui.setEditorText`,
`we.ui.insertEditorText`.

#### Logging

`we.logger.flood(message, fields?)`, `we.logger.trace(message, fields?)`,
`we.logger.debug(message, fields?)`, `we.logger.info(message, fields?)`,
`we.logger.warn(message, fields?)` and `we.logger.error(message, fields?)`
write structured records to `~/.we/logs/ext/<name>.log` with
`permissions.log: true`.

#### Databases

`we.db.open(name)` returns a database handle with `db:exec(sql, params?)`,
`db:query(sql, params?, max_rows?)`, `db:transaction(fn)`, `db:user_version()`,
`db:set_user_version(n)` and `db:close()`; `we.db.list()` lists database names.
A transaction handler receives a `tx` object with `tx:exec`, `tx:query`,
`tx:user_version` and `tx:set_user_version`.

#### Index

For index providers: `we.index.register(spec)`, `we.index.workspace.scan(opts?)`,
`we.index.workspace.read(path)`, `we.index.workspace.fingerprint(paths)`,
`we.index.db.open()` and `we.index.db.size()`; details are in the
"Index providers" section.

#### Lua coding standard

Lua extensions follow the profile [CODING-STANDARD-LUA.md](../CODING-STANDARD-LUA.md)
(revision 0.2, `D-150`); it extends the project standard and is recommended
for extension authors. Key requirements:

- directory layout: `manifest.yaml`, entry point, optional `doc.lua`,
  `<name>_test.lua` and generated `README.txt`/`README.md`; every Lua file is
  framed by `-- File: "name.lua"` and `-- EOF: "name.lua"` separated by a
  blank line;
- documentation: `--` explains implementation, `---` starts documentation
  text, `---@` introduces LuaLS annotations (`@class`, `@field`, `@param`,
  `@return`, `@type`); a blank line precedes the block and none separates the
  block from its declaration;
- `doc.lua` is the `doc.go` analogue and contains only comments with the
  module overview; the overview may use `---` lines or a multiline
  `--[[ ... ]]` comment (`--[=[ ... ]=]`), and `luadoc` supports both;
- names: `snake_case` for functions and variables, `UpperCamelCase` for
  types, `UPPER_SNAKE_CASE` for constants; declare with `local`, keep no
  mutable global state and validate inputs and permissions;
- tests: `function Test_Topic_Case()` in `<name>_test.lua`, each in a fresh
  VM; `we ext test` checks loading and registration only.

Full rules, examples and the review checklist are in
[CODING-STANDARD-LUA.md](../CODING-STANDARD-LUA.md). README generation is
`luadoc`, test execution is `luatest` (see below).

`we ext new --runtime lua` also creates `doc.lua`, `main_test.lua` and both
READMEs. Edit the overview in `doc.lua` (`---` lines or a multiline
`--[[ ... ]]` comment) and the script annotations, not the READMEs. From the
`we` repository root, run:

```sh
go run ./tools/luadoc PATH
go run ./tools/luadoc -check PATH
go run ./tools/luatest PATH
```

Replace `PATH` with the extension directory. The generator never executes Lua
and excludes `*_test.lua`. The runner calls each `Test_Topic_Case()` in a
fresh VM with an empty `we` table and a two-second timeout. Install stubs
before calling a handler. Run only reviewed code: this does not provide
OS-level resource isolation. `we ext test` separately checks loading and
registration with the host API.

A Lua extension entry file defines lifecycle globals. `register()` returns
tool definitions; `invoke(name, args)` executes a tool, command, flag or
renderer; `event(name, payload)` receives lifecycle events; `shutdown()`
cleans up.

```lua
function register()
  return {
    tools = {{
      name = "mytool_echo",
      description = "Echo text",
      schema = {type = "object", properties = {text = {type = "string"}}},
    }},
    commands = {},
    hooks = {},
  }
end

function invoke(name, args)
  we.log("invoke " .. tostring(name))
  return {tool = name, text = args.text or ""}
end

function event(name, payload)
  we.log("event: " .. tostring(name))
end

function shutdown()
  we.log("shutdown")
end
```

In the interactive TUI a uniquely named user-installed Lua extension can bind an unassigned Ctrl or Alt combination with a Latin letter. Built-in actions take precedence. Multiple handlers for the same combination disable it. The terminal must forward the key. Shortcuts are inactive in menus, during completion, while the agent is busy and outside the main editor. An extension can also register `escape`: the host calls its handler before the built-in interrupt and claims the key only when the handler returns `true`; `nil`, `false` or an error fall through to the built-in Escape action. Other combinations ignore the return value. The handler receives the normalized key, not the draft. Keep it short: delivery is synchronous, the Lua budget is at most one second, and `we.events.emit` is unavailable. If the VM is busy in a timer callback, the host waits once for up to 50 ms; the scheduler does not admit a new callback in this window. After timeout, the key is not queued. Avoid blocking dialogs.

```lua
registerShortcut("ctrl+q", {description = "Show a status", handler = function(args)
  we.ui.setStatus(args.key)
end})
```

**Editor operations inside shortcut handlers.** Each operation needs its own boolean manifest permission for a unique user installation (`~/.we/ext/<name>`) with an active session; declared capabilities are granted automatically (zero-config) and explicit `deny`/`ask` rules block them. A grant does not imply any other grant. Give read access only to extensions you trust with unsent drafts. Submitted text goes to your configured model, which may be remote.

- `editor-read`: `we.ui.getEditorText()` returns the original draft without expanding paste markers.
- `editor-write`: `we.ui.setEditorText(text)` replaces the draft; `we.ui.insertEditorText(text)` inserts at the cursor. Undo works. Commands starting with `/` or `!`, paste markers and attachment references are rejected in the resulting draft.
- `editor-submit`: `we.session.submitText(text)` submits a nonblank literal prompt from an empty editor. No slash, shell, paste or `@` expansion.

Use UTF-8 up to 64 KiB, LF only for controls. Mutations return `true` when staged, not when the model replies. Only one mutation or submission per successful handler; errors raise Lua exceptions. A failed handler or revoked grant discards the pending operation. These functions are unavailable in timers, tools and hooks.

**Asynchronous delivery from a timer.** Only inside a timer callback, with both `editor-submit` and `editor-write` declared in the manifest (auto-granted for a unique user installation; explicit `deny`/`ask` blocks them), `we.session.requestEditorText(text)` queues verified text for the input owner and returns an id or `nil`; `we.session.editorTextStatus(id)` returns `pending`/`submitted`/`inserted`/`cancelled`/`failed`/`unknown`; `we.session.cancelEditorText(id)` withdraws a pending request. An empty editor receives a literal chat submission; a non-empty editor receives an insertion at the cursor with undo and separating spaces without sending. User input, scope changes, revoked grants or editor-state conflicts cancel delivery. Example for an installed extension named `notes` with `permissions: {editor-write: true}`:

```sh
# Declared capabilities are granted automatically for the unique user installation.
```

```lua
registerShortcut("ctrl+q", {description = "Insert a note", handler = function()
  we.ui.insertEditorText("Note: ")
end})
```

Global registration helpers are `registerTool`, `registerCommand`,
`registerShortcut`, `registerFlag`, `registerProvider`,
`registerMessageRenderer`, `registerEntryRenderer`, `registerToolRenderer`,
`registerRenderer` and `on(event, handler)`. Example:

```lua
registerCommand("hello", {description = "say hello", handler = function(args)
  return "hello:" .. tostring((args.args or {})[1] or "")
end})
registerFlag("--demo-flag", {type = "string", description = "demo", handler = function(args)
  return {flag = args.name, value = args.value}
end})
registerMessageRenderer("notice", {description = "notice", handler = function(args)
  return "notice:" .. tostring(args.input)
end})
registerProvider({name = "local-ext", api = "openai-completions",
  ["base-url"] = "http://127.0.0.1:8080/v1", models = {"m1"}})
```

Duplicate tool names, names conflicting with built-ins or MCP tools, duplicate
flags and duplicate renderers are skipped with warnings. Available helpers are
`json.encode`/`json.decode`, `we.log`, `we.permission(name)` and the sandboxed
standard string/table/math/coroutine libraries.

Full Lua extension manifest with permissions:

```yaml
name: mytool
version: 0.1.0
api-version: "1"
runtime: lua
description:
  en: Example Lua tool
  ru: Пример расширения Lua
entry: main.lua
permissions:
  fs:
    read: [notes.txt]
    write: [notes.txt]
  net: [api.example.com]
  exec: [git]
  secrets: [MYTOOL_TOKEN]
  model: false
  agent: [worker]
  storage: true
  limits:
    timeout-seconds: 5
provides:
  tools: [mytool_note]
  commands: [mytool-info]
  hooks: [agent_settled]
flags: ["--mytool-mode"]
```

`register()` is called at load time and returns a table with `tools`,
`commands`, `hooks`, `providers`, `renderers` fields (any field may be
omitted); `registerTool`/`registerCommand`/`registerShortcut`/
`registerFlag`/`registerProvider`/`register*Renderer` register entries from
global code. `invoke(name, args)` receives `tool:<name>`, `command:<name>`,
`flag:<name>` or `renderer:<kind>:<name>`; `event(name, payload)` and
`on(event, handler)` receive events; `shutdown()` releases resources. The
tool schema is set by the `schema` field (JSON Schema of the argument object).
A tool without arguments declares `schema = {type = "object", properties = {}}`:
an empty Lua table in schema-object positions (`properties`, `$defs`,
`definitions`, `items`, `additionalProperties`, `anyOf`/`allOf`/`oneOf`
branches) is read as an empty object. A schema that stays invalid (for example
a property whose value is a string) is rejected — the tool is skipped with a
`has invalid schema` warning.

Complete `main.lua` example with a tool, command, hook and capability API:

```lua
registerTool({
  name = "mytool_note",
  description = "Append a note and remember the last value",
  schema = {
    type = "object",
    properties = {
      text = {type = "string", description = "Note text"},
    },
    required = {"text"},
  },
  handler = function(args)
    local text = tostring(args.text or "")
    local path = "notes.txt"
    local ok, current = pcall(we.fs.read, path)
    if not ok then
      current = ""
    end
    we.fs.write(path, current .. text .. "\n")
    local count = tonumber(we.storage.get("count") or 0) + 1
    we.storage.set("count", count)
    return {saved = true, count = count}
  end,
})

registerCommand("mytool-info", {
  description = "Report the extension state",
  handler = function(_)
    local count = tonumber(we.storage.get("count") or 0)
    return "notes:" .. tostring(count)
  end,
})

function invoke(name, args)
  return {name = name, args = args}
end

on("agent_settled", function(payload)
  we.log("event: " .. tostring(payload and payload.reason or "agent_settled"))
end)

function shutdown()
  we.log("shutdown")
end
```

Sandbox: only the safe `string`, `table`, `math`, `coroutine` libraries,
`json.encode`/`json.decode`, `we.log`, `we.permission(name)` are available;
`os`, `io`, `dofile`, `loadfile`, `load`, `loadstring`, `module`
and `collectgarbage` are removed. The host defaults to 5 seconds per call. A Lua manifest can lower this
limit with `permissions.limits.timeout-seconds` (positive whole seconds).
`ctx.timeout_ms` reports the smaller limit; an earlier caller deadline still
applies. For a longer task, raise `limits.extension-timeout-seconds` in the
host configuration and omit or raise the manifest limit. Script and result sizes are capped
at 1 MiB, logs at 200 lines; `we.ui.*` dialogs are available only in an
active TUI.

Lint, test and invoke:

```bash
we ext lint mytool
we ext test mytool
we ext invoke mytool mytool_note '{"text":"hi"}'
we ext pack mytool
we ext install mytool-0.1.0.we-pack --yes
```

### Index providers (`we.index`)

Workspace indexing is provided only by extensions: the core has no built-in
analyzer or index database. An extension declares a provider in its manifest
(`provides.index`) and sets `permissions.index: true`, then registers its
handlers at load time with `we.index.register`. The manifest declaration and
the runtime registration must agree on id, contract 1 and actions; a
mismatch, a missing permission or a coverage conflict with another enabled
provider skips the provider with a warning, fail-closed. Reference providers
are ordinary Lua extensions in `extensions/index-*` (`bash`, `c-family`,
`csharp`, `docs`, `go`, `js-ts`, `lua`, `python`, `rust`); install them from
`~/.we/ext` or `.we/ext` as described in the
[extension user guide](extension-user-guide.en.md). `we idx ...`,
`we doctor`, the MCP bridge and the agent tool `idx` call active providers
through the facade; the tool exists only when at least one enabled provider
is active.

```yaml
provides:
  index:
    id: go
    contract: 1
    languages:
      go: [go]
    kinds: [func, method, type, const, var, package, ref]
    actions: [build, query, status]
```

Contract operations (contract 1); every reply is untrusted data validated by
the host:

- `build(req)` → `status`, `files`, `records`, `db-bytes`, `warnings`, `message`.
- `query(req)` with `action` (`search|sym|refs|file|map|docs|export`), `query`
  and `limit` → `status`, `records` (`path`, `start`, `end`, `line`, `kind`,
  `name`, `language`, `provider`, `status`, `truncated`, `warnings`),
  `truncated`, `warnings`, `message`.
- `status(req)` → `status`, `state` (`fresh|stale|missing`), `files`,
  `records`, `db-bytes`, `contract-version`, `warnings`, `message`.
- `status` is `complete`, `partial` or `error`, and a missing status is an
  error; structural actions (`sym`, `file`, `map`, `docs`, `export`) fail
  closed on partial or failed providers while `refs` and `search` return a
  marked partial result, and the aggregate reply names the provider.
- `export` is a `query` action returning up to the requested `limit` records
  ordered by `path`, `start` and `id`; `truncated` reports that more records
  exist. Export truncation is shown by the `truncated` flags of the snapshot
  and does not make the result incomplete, while partial or failed providers
  still fail closed; derived `refs`/`map` views are not part of the snapshot.

Lua API (`permissions.index: true`; every call rechecks the host grant at the
point of use; one provider operation has a 2-hour budget by default and
workspace or database calls are capped at 2 minutes):

- `we.index.register{id, contract, build, query, status}` — register this
  extension as the provider declared in the manifest; at least one handler is
  required and a second registration fails.
- `we.index.workspace.scan{extensions?, limit?}` — list allowed regular
  workspace files (`path`, `size`, `mtime`) with `truncated`; symlinks,
  non-text files, secret-like names and paths outside the workspace root are
  refused.
- `we.index.workspace.read(path)` — read one allowed workspace file as UTF-8
  text.
- `we.index.workspace.fingerprint(paths)` — content `sha256` with `size` and
  `mtime` for up to 4096 allowed paths.
- `we.index.db.open()` — open the private SQLite database of this provider and
  workspace root (cached per runtime); the handle offers `exec`, `query`,
  `transaction`, `user_version`, `set_user_version` and `close` as `we.db`,
  with `ATTACH`/`DETACH`, `VACUUM` and arbitrary `PRAGMA` denied.
- `we.index.db.size()` — total bytes of the private database and its
  `-journal`, `-wal` and `-shm` sidecars.

Storage: one private SQLite database per provider and canonical workspace root
under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/<provider>.sqlite`
(directory `0700`, file `0600`, `O_NOFOLLOW`), outside git. The quota defaults
to 64 MiB for all provider databases of one root together, is set by
`index.quota-mb` (1..8192 MiB) and overridden by `WEIDX_QUOTA_MB` (which wins
over the key); it is counted including sidecars, and writes that would exceed it roll back with a
quota error. The provider order is set by `index.priority`, and
`index.disabled` keeps a provider registered but never selected.
The schema belongs to the provider; publication must leave the
previous snapshot intact on failure or cancellation.
Contract and protocol: `REQ-IDX-012`..`REQ-IDX-020`.

### Go/Python JSON-RPC protocol

Process extensions speak line-delimited JSON-RPC 2.0 over stdin/stdout.
Every request has `jsonrpc`, `id`, `method` and `params`; every response has
`jsonrpc`, `id` and either `result` or `error`. Stderr is discarded from the
protocol and must not contain secrets.

| Method | Params | Result |
|---|---|---|
| `initialize` | `{manifest, permissions}` | `{name, protocol}` |
| `register` | `{}` | `{tools, commands, hooks, flags, providers, renderers}` |
| `invoke` | `{name, arguments}` | tool-specific JSON value |
| `event` | `{event, payload}` | `{}` (notification) |
| `shutdown` | `{}` | `{}` |

The `register` result may omit fields; manifest `provides` entries are merged
with runtime declarations (runtime entries win on duplicate names). Process
extensions may send server requests/notifications to the host while handling
`invoke` or `event`, for example:

```json
{"jsonrpc":"2.0","method":"ui.notify","params":{"text":"working"}}
{"jsonrpc":"2.0","id":900,"method":"config.get","params":{"key":"theme"}}
{"jsonrpc":"2.0","id":901,"method":"storage.set","params":{"key":"k","value":1}}
```

Go extensions must provide a built executable entry (for example `main` built
from `main.go`); Python extensions use system `python3` and the entry script.
`we ext test` builds a Go source entry into a temporary executable file, then runs
sandboxed `initialize` and `register` smoke checks. Use `we ext lint --json`
for structured diagnostics.

### Events and hooks

**Lua request additions.** List only the required stages in the manifest
and define `request_append` in the entry script. This permission is separate
from `on` and `event` notifications.

```yaml
permissions:
  request-append: [input, context, session_before_compact]
```

```lua
---Add a reminder only to the current model request.
---@param stage string Permitted stage name.
---@param data table Stage metadata, never the conversation.
---@return table|nil Text addition or no change.
function request_append(stage, data)
  if stage == "context" and data.step == 0 then
    return {append = "Report which tests you ran."}
  end
  return nil
end
```

- `input`: masked `data.prompt` and attachment count `data.attachments`.
  Attributed text is saved once with the new input.
- `context`: message count `data.messages` and zero-based `data.step`.
  User text goes only into the request copy. Overflow retries reuse the
  same result without adding it to history.
- `session_before_compact`: `data.messages` and `data.reason` (`auto`, `overflow`,
  `manual`). Text supplements summary instructions, including `/compact`.

Return `nil` or a table with only an `append` field (UTF-8 string).
Additions follow load order, with a combined limit of 32 KiB per stage
including attribution. Errors and budget overruns stop request preparation.
Host redaction rules apply; additions are not executed as commands.
Preview also invokes the function, so avoid side effects.

To enable a Lua filter, declare `provides: {hooks: [tool_call_before]}` in the
manifest and define a global function in the entry script. This is not an
`on` or `event` subscription: `tool_call` remains a notification. The function
receives a masked copy of `id`, `tool` and `resource`, without arguments.
Some tools have an empty resource. Do not assume that makes a call safe.

```lua
---Ask the host before a shell command. Do not prompt from the filter.
---@param call table Masked id, tool and resource; no input arguments.
---@return table Restriction applied by the host.
function tool_call_before(call)
  return {action = call.tool == "bash" and "ask" or "pass"}
end
```

Return only `action`: `pass` grants no rights, `ask` requests one confirmation
(in the TUI `1` allows once, `d` or Esc denies), and `block` denies the call.
A denial takes priority over a prompt even in `full-access`. Filters run in
load order until the first denial. The filter cannot call the UI. Without an
approver (CLI/RPC), `ask` denies the call, as do errors, timeouts and invalid
responses. Failure to load a declared filter stops startup. This restricts
agent tools; it is not a sandbox for the extension itself.

Extensions advertise hook names in `register()` (`hooks` array for Lua, or
manifest `provides.hooks`). Supported events are:

- Lifecycle: `project_trust`, `resources_discover`, `session_start`,
  `session_info_changed`, `session_before_switch`, `session_before_fork`,
  `session_before_compact`, `session_compact`, `session_compact_failed`,
  `session_before_tree`, `session_tree`, `session_shutdown`.
- Agent, messages and tools: `input`, `before_agent_start`, `agent_start`,
  `agent_end`, `agent_settled`, `response_presented`, `turn_start`, `turn_end`, `message_start`,
  `message_update`, `message_end`, `tool_call`, `tool_result`,
  `tool_execution_start`, `tool_execution_update`, `tool_execution_end`,
  `subagent_start`, `subagent_end`, `user_bash`, `context`,
  `context_with_system`, `before_provider_request`,
  `after_provider_response`, `usage`, `provider_stream_event`, `model_select`,
  `thinking_level_select`, `step_checkpoint`, `finalization_fallback`,
  `flag`.

`agent_end` marks the end of one low-level agent run; `agent_settled` means
all work is finished (after retries, compaction and continuation). Subscribe
completion notifications (sound, system messages) to `agent_settled` and use
its `payload.reason`/`payload.error`. `subagent_start`/`subagent_end` fire
when a subagent starts and finishes (`agent` tool), including in `we run`
without a JSON event stream; the payload carries `agent_id`/`agent_role`/
`id`/`parent_id`/`role`/`model`/`depth`/`status`/`step`/`max_steps` and
`usage` on `subagent_end`; subscribe a short per-subagent signal to
`subagent_end`. `usage` fires after each provider response with `session_id`,
`model` and cumulative `usage` (`input_tokens`/`output_tokens`/`total_tokens`,
`cost`/`cost_known`/`currency`, `energy_kwh`, bytes and `duration_ms`); use it
for a cost or status widget. `we.ui.clearWidget()` clears the `below` widget
and `we.ui.clearWidget("above")` clears the upper one.

Handlers receive `event` and `payload`; payloads contain only identifiers,
counts and non-secret fields. `before_*` events are dispatched before the
corresponding operation with its payload contract. Handler errors are
isolated and never crash the core; `events.emit(name, payload)` is queued and
delivered after the current runtime call returns so handlers cannot deadlock
the runtime. Lua receives events through `event(name, payload)` and
`on(event, handler)`; Go/Python extensions receive an `event` JSON-RPC
notification with `{event, payload}`.

### Extension flags and commands

Manifest `flags` and runtime `registerFlag` entries are long CLI flags
(`--name` or `--name=value`) available in both `we run` and `we tui`. They are
extracted before built-in flag parsing; conflicts with built-in flags fail
closed with a diagnostic and a hint. Each occurrence is delivered to the
owning extension as `invoke("flag:<name>", {name, value})` (or as event
`"flag"` with `{name, value}` when the extension advertises the `flag` hook).
`we run --help`/`we tui --help` list manifest-declared flags.

Commands registered by extensions (`registerCommand` or `register()` commands)
are available as `/name args` in the TUI and as `we run /name args` in the CLI.
Invoking a command sends `invoke` with `name = "command:<name>"` and
`arguments = {"args": [...]}`; command output is printed or emitted as JSONL
in `--mode json`. Commands work without configuring a model.

Lua commands with fixed actions can declare first-argument hints in `register()`:

```lua
commands = {{
  name = "todo",
  description = "Show or edit session todos",
  subcommands = {{name = "clear", description = "Clear all session tasks"}},
}}
```

`/todo cle<Tab>` fills in `clear` without running it; `/help todo` lists the
same hints. No Lua is called while completing. The field is optional: omit it
for free-form arguments. The host reads up to 32 entries, accepts names of
1–64 ASCII letters, digits, underscores or hyphens (starting with a letter or
digit), keeps the first case-insensitive duplicate, and drops malformed hints.
Descriptions are optional, printable, and at most 160 characters. No manifest
change is needed. The handler still validates all arguments on Enter.

### Providers and renderers (`provides`)

`provides` and runtime registrations support `tools`, `commands`, `hooks`,
`providers` and `renderers`; a `provides.index` entry declares an index
provider as described in Index providers above. Declarative providers are validated and merged
into configuration resolution for `we run`/`we tui` (configured providers
win; duplicates and unknown keys produce warnings and are skipped):

```yaml
provides:
  providers:
    - name: local-ext
      api: anthropic-messages
      base-url: http://127.0.0.1:8080
      api-key-env: LOCAL_EXT_KEY
      models:
        m1:
          context-window: 64000
          max-tokens: 1024
```

Renderers register in the TUI `UIHost` by kind (`message`, `entry`, `tool`)
with a name and callback (`registerMessageRenderer`,
`registerEntryRenderer`, `registerToolRenderer` or `provides.renderers`).
Callbacks are invoked as `invoke("renderer:<kind>:<name>", input)` when the
TUI renderer layer requests one; invalid kinds and duplicates are skipped with
warnings.

#### Markdown presentation and final output timing

Register `assistant_markdown` to transform Markdown before native layout.
Unlike `assistant`, which supplies finished rows and takes precedence, this
renderer returns Markdown. Tables, math and Mermaid still use native rendering.
The result is cached across resizes. Transformed Markdown does not load images.
Return a nonblank UTF-8 string up to 1 MiB, with no controls except LF and TAB.
Errors and invalid output fall back to the original. The callback receives a
complete block, not deltas. It does not change history or certify a successful
turn. Avoid side effects or slow operations in the renderer.

For a reaction after the final write, subscribe to `response_presented` in
`provides.hooks`. This does not replace `agent_settled`: the former reports
frontend output, the latter reports agent completion. Fields: `session_id`
(possibly empty), `turn_id` (opaque presentation ID), `reason` (`completed`),
`frontend` (`cli`, `line`, `regular`, `fullscreen`), `text` (original),
`display_text` (pre-layout representation or the output of `assistant`).
Do not log response contents: they may be private. The hook cannot be emitted
through `we.events.emit`. No notification on failed writes, cancellation,
scrolling, history reload or JSON/RPC output. A frame write does not guarantee
physical visibility of every character. Plain CLI output uses the original
text and the process exits without waiting for background tasks.

```yaml
provides:
  hooks: [response_presented]
```

```lua
registerMessageRenderer("assistant_markdown", {handler = function(args)
  return "**Answer**\n\n" .. args.input.text
end})

on("response_presented", function(p)
  if p.frontend == "fullscreen" or p.frontend == "regular" then
    we.ui.setStatus("Answer displayed")
  end
end)
```

### Prompt and skill runtimes

Prompt extensions provide `prompt.md` plus optional templates in
`prompts/*.md`; templates support `$ARGUMENTS` and positional `$1`, `$2`
placeholders and appear as `/prompt-name` commands. Skill extensions provide
`SKILL.md` with frontmatter `name` and `description` plus a non-empty body.
`we ext lint <skill-path>` validates standalone skills. With
`enable-skill-commands: true` (default), valid skills are registered as
`/skill:<name>`; disabling it keeps skills loaded as resources without
registering commands. Project skills/prompts require project trust.

### MCP and templates

MCP servers are configured with `we mcp add` (stdio `--command/--arg`
or HTTP `--url`) or shipped by an extension with `runtime: mcp`: an enabled
extension reads its manifest `entry` (`mcp.yaml`/`mcp.json` or another name such
as `servers.yaml`) as server configuration. Servers expose tools as
`mcp__<server>__<tool>` (direct) or through `tool_search` for `deferred` and
`codemode` exposure; an explicit `mcp.yaml` overrides an extension server and
`--no-extensions` disables extension servers. MCP OAuth uses `we mcp login`/`logout`.
Prompt templates, skills and extension tools share the same `/reload` discovery
path in `we run` and the TUI. The external server protocol, `runtime: mcp`
configuration, a minimal stdio server example, `we-mcp-firefox` and security
requirements are described in "MCP server API"; the second method — a Lua
extension — is described in "Lua API". MCP client configuration is in the
[operating manual](manual.en.md).

## Packaging, signing and installation

`we ext pack <dir> [out.we-pack]` builds a `.we-pack` archive with
`MANIFEST.sha256`. Add `--sign` or `--sign-key <key>` to create a detached
Ed25519 `MANIFEST.sig`; `we ext keygen --out ./signer` generates a key pair
(`signer.key` 0600, `signer.pub` 0644).

`we ext install <pack>` prints the manifest, `review-hash`, signature status
and declared permissions, and requires `--yes` after review; installation
never executes extension code. Put trusted `.pub` keys in
`~/.we/trusted-keys/` or pass `--trusted-keys DIR`. Pin a reviewed package
with `--review-token sha256:<hash>`. Tampered files or invalid signatures are
rejected; untrusted signatures require explicit `--yes`. `we ext export` /
`we ext import` are aliases for pack/install. `runtime: mcp` extensions are
packed and installed the same way; installation does not execute the external
server.

## Recipes

- One-prompt prompt extension: `we ext new --runtime prompt summarize`, edit
  `prompts/example.md` with `$ARGUMENTS`, run `we ext test summarize`, then
  invoke `/example` in the TUI.
- Skill extension: `we ext new --runtime skill reviewer`, edit `SKILL.md`,
  run `we ext lint reviewer/SKILL.md`, and use `/skill:reviewer`.
- Lua tool: `we ext new --runtime lua echo`, edit `main.lua`, run
  `we ext test echo`, then `we run --auto "call echo_echo"`.
- Go tool: `we ext new --runtime go gtool`, edit `main.go`, build with
  `go build -o main main.go`, run `we ext test gtool`; `we run` registers
  the tool from `register`.
- Python tool: `we ext new --runtime python pytool`, edit `main.py`, run
  `we ext test pytool` (requires bubblewrap and `python3`).
- Lua command/flag: add `registerCommand("hello", ...)` and
  `registerFlag("--demo-flag", ...)`, then run `we run /hello world` or
  `we run --demo-flag=value "prompt"`.
- Extension provider: declare `provides.providers` in `manifest.yaml`, then
  run `we run --provider local-ext --model m1 "hello"`.
- MCP server: configure with
  `we mcp add docs --url https://example.invalid/mcp --exposure deferred`,
  then `we mcp probe docs`, optionally
  `we mcp call docs <tool> '{}'` and use `tool_search`.
- Firefox MCP (external server): install `we-mcp-firefox` (a bare command
  name is looked up in `PATH`, `~/.we/mcp`, `share/we/mcp`), run
  `we ext pack extensions/firefox`, then
  `we ext install firefox-0.1.0.we-pack --yes` (or
  `we mcp add firefox --command we-mcp-firefox`); changing and
  rebuilding the `we` executable file is not required. An alternative is a
  third-party server, for example `npx -y @playwright/mcp --browser firefox`,
  in `servers.yaml`/`mcp.yaml`. A prompt using
  `mcp__firefox__browser_navigate`/`browser_snapshot`.
- Chromium MCP (external server): install `we-mcp-chromium` (a bare command
  name is looked up in `PATH`, `~/.we/mcp`, `share/we/mcp`), run
  `we ext pack extensions/chromium`, then
  `we ext install chromium-0.1.0.we-pack --yes` (or
  `we mcp add chromium --command we-mcp-chromium`); rebuilding the
  `we` executable file is not required. It works with `chromium`,
  `google-chrome` and other Chromium-based browsers (CDP); a prompt using
  `mcp__chromium__browser_navigate`/`browser_snapshot`.

## Diagnostics and troubleshooting

- `we ext lint <path> --json` reports field diagnostics and entry errors.
- `we ext test <path>` runs lint plus runtime smoke (Lua, Go, Python).
- `we ext list --json` shows discovery, validity and installed paths.
- `we doctor` reports configuration, provider, MCP, trust and sandbox
  status.
- `we mcp probe <name>` and `we mcp call <name> <tool> [json]`
  validate an external server; `we mcp list` shows servers and
  exposure without secrets.
- MCP server skipped: check `command`/`url`, ensure external server stdout
  carries only JSON-RPC, and remove the entry from `~/.we/mcp-hashes.yaml`
  after approving changed definitions.
- `we audit list` shows normalized tool and subagent decisions without raw
  arguments or secrets.
- Missing bubblewrap: install `bwrap` or set `WE_BWRAP`; process extensions
  stay unavailable otherwise.
- Project extension skipped: run `we trust allow <workspace>` or pass
  `--approve` for a single run.
- Duplicate tool skipped: rename the tool or disable the conflicting
  extension; the warning names both sides.
- Extension flag rejected: rename it to avoid a built-in flag collision or
  check `we run --help` for the manifest-declared flags.
