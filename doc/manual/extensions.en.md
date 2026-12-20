# Extensions author guide

This guide describes the `we` extension platform: manifest, permissions,
runtime APIs, packaging, signing and diagnostics. The platform supports
`prompt`, `skill`, `lua`, `go`, `python` and `mcp` extensions.

## Quick start

```bash
we ext new --runtime lua mytool
we ext lint mytool
we ext test mytool
we ext invoke mytool mytool_echo '{"text":"hi"}'
we ext list
```

Extensions created by `we ext new` live in `~/.we/ext/<name>` by default and
are enabled unless disabled in `~/.we/extensions.yaml`. Project extensions
under `.we/ext/<name>` load only after `we config trust allow <path>`. Use
`we ext disable <name>` / `we ext enable <name>` to toggle an extension and
`we ext uninstall <name> --yes` to remove its directory.

## Manifest reference

Every extension directory contains `manifest.yaml` (or `manifest.json` as
the second format). The manifest is validated by `we ext lint`.

| Field | Required | Description |
|---|---|---|
| `name` | yes | Lowercase identifier matching `[a-z0-9][a-z0-9._-]*` |
| `version` | yes | SemVer 2.0.0 (`1.0.0`) |
| `api_version` | yes | Must be `"1"` |
| `runtime` | yes | `prompt`, `skill`, `lua`, `go`, `python` or `mcp` |
| `description` | yes | String or `{ru: ..., en: ...}` mapping |
| `entry` | yes | Entry file relative to the extension directory |
| `permissions` | no | Explicit capability map (deny by default) |
| `provides` | no | Declared tools, commands, hooks or providers |
| `flags` | no | Long CLI flags registered by the extension |

Unknown or invalid values are reported by `we ext lint`; `--json` prints
machine-readable diagnostics. Wildcard `*` values in `fs`, `net`, `exec` and
`secrets` permissions are rejected.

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
  `os`, `io` or `require`; timeouts cancel long-running calls.
- Go and Python extensions run as JSON-RPC 2.0 stdio processes inside Linux
  bubblewrap with a read-only root, private `/tmp` and `/proc`, sanitized
  environment and host credential/agent-store masking; network is disabled
  unless `permissions.net` is declared.
- Without bubblewrap the process runtimes fail with an explicit
  `runtime unavailable` error; no unsandboxed fallback is used.
- Extensions never expand the parent agent's permissions and cannot write
  agent configuration, trust or approval stores.

## Runtime API

### Capability API

Lua extensions receive deny-by-default capability helpers checked against
`manifest.permissions`:

- `we.fs.read(path)` / `we.fs.write(path, content)` / `we.fs.list(path)`:
  paths must be inside the workspace and listed in `permissions.fs.read` or
  `permissions.fs.write` (relative paths are resolved against the workspace);
- `we.exec.run(command, argsTable)`: the command must be listed in
  `permissions.exec`; runs with a sanitized environment and timeout;
- `we.secrets.get(name)`: returns the environment value only when `name` is
  listed in `permissions.secrets`;
- `we.permission(name)` reports declared permissions; `we.log`/`json` stay
  as described below;
- `we.ui.notify(text)`, `we.ui.setStatus(text)`, `we.ui.setWidget("above"|"below", text)`,
  `we.ui.setHeader(text)`, `we.ui.setFooter(text)`, `we.ui.setWorkingMessage(text)`,
  `we.ui.setWorkingIndicator(text)`, `we.ui.setHiddenThinkingLabel(text)`,
  `we.ui.select(title, options)`, `we.ui.confirm(title)`,
  `we.ui.input(title, defaultValue)`, `we.ui.editor(title, initial)` expose the
  TUI UI API (dialogs require raw TUI mode).

Go/Python extensions receive declared `permissions.secrets` environment
variables inside their sandbox; network is enabled only when `permissions.net`
is declared. Registered `commands` appear as TUI `/<name>` commands; invoking
one sends `invoke` with `name = "command:<name>"` and `arguments = {"args":
[...]}`.

### Lua API

A Lua extension entry file defines lifecycle globals. `register()` returns
tool definitions; `invoke(name, args)` executes a tool; `event(name, payload)`
receives lifecycle events; `shutdown()` cleans up.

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

Available helpers are `json.encode`/`json.decode`, `we.log`,
`we.permission(name)` and the sandboxed standard string/table/math libraries.
Registering duplicate tool names or names conflicting with built-ins/MCP
tools is skipped with a warning.

### Go/Python JSON-RPC protocol

Process extensions speak line-delimited JSON-RPC 2.0 over stdin/stdout.
Every request has `jsonrpc`, `id`, `method` and `params`; every response has
`jsonrpc`, `id` and either `result` or `error`. Stderr is discarded from the
protocol and must not contain secrets.

| Method | Params | Result |
|---|---|---|
| `initialize` | `{name, protocol, permissions}` | `{name, protocol}` |
| `register` | `{}` | `{tools, commands, hooks}` |
| `invoke` | `{name, arguments}` | tool-specific JSON value |
| `event` | `{name, payload}` | `{}` |
| `shutdown` | `{}` | `{}` |

Go extensions must provide a built executable entry (for example `main` built
from `main.go`); Python extensions use system `python3` and the entry script.
`we ext test` builds a Go source entry into a temporary executable file, then runs
sandboxed `initialize` and `register` smoke checks. Use `we ext lint --json`
for structured diagnostics.

### Events and hooks

Extensions advertise hook names in `register()` (`hooks` array for Lua,
`hooks` in the process `register` result). Supported lifecycle events are
`agent_start`, `agent_end`, `tool_call`, `tool_execution_start`,
`tool_execution_end`, `tool_result`, `message_update` and `error`. Lua
extensions receive them through `event(name, payload)`; Go/Python extensions
receive an `event` JSON-RPC request with `{name, payload}`. Hook errors are
isolated and never crash the core, and hooks cannot expand parent
permissions.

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

MCP servers are configured separately with `we config mcp add` and expose tools as
`mcp__<server>__<tool>` (direct) or through `tool_search` for `deferred` and
`codemode` exposure. MCP OAuth uses `we config mcp login`/`logout`. Prompt templates,
skills and extension tools share the same `/reload` discovery path in `we run`
and the TUI.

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
`we ext import` are aliases for pack/install.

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
- MCP server: configure with
  `we config mcp add docs --url https://example.invalid/mcp --exposure deferred`,
  then `we config mcp probe docs` and use `tool_search`.

## Diagnostics and troubleshooting

- `we ext lint <path> --json` reports field diagnostics and entry errors.
- `we ext test <path>` runs lint plus runtime smoke (Lua, Go, Python).
- `we ext list --json` shows discovery, validity and installed paths.
- `we doctor` reports configuration, provider, trust and sandbox status.
- `we audit list` shows normalized tool and subagent decisions without raw
  arguments or secrets.
- Missing bubblewrap: install `bwrap` or set `WE_BWRAP`; process extensions
  stay unavailable otherwise.
- Project extension skipped: run `we config trust allow <workspace>` or pass
  `--approve` for a single run.
- Duplicate tool skipped: rename the tool or disable the conflicting
  extension; the warning names both sides.
