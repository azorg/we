---
id: api
title: Extension API: overview and examples
summary: One-line API signatures, events, hooks, Lua and Go/Python bridge
tags: [api, lua, go, python, events, hooks, capability]
---

# Extension API: overview and examples

The full per-symbol index is in topic `reference-api`; full parameters,
schemas and recipes are in the full `extensions` manual.

## Capability API

Capability calls are checked against manifest `permissions` before execution;
a missing permission or handler produces a structured error. Main groups:

- configuration: `we.config.get/set/schema`;
- network and servers: `we.net.request`, `we.http.serve`, `we.ws.connect`;
- models and providers: `we.model.*`, `we.providers.*`, `we.oauth.*`;
- data: `we.db.*` (SQLite), `we.storage.*`, `we.session.state.*`;
- process and files: `we.exec.capture/run`, `we.fs.*`, `we.secrets.get`;
- UI and events: `we.ui.*`, `we.events.emit`, `on(event, handler)`;
- agent and session: `we.agent.spawn`, `we.session.messages`.

## Events and hooks

- `on(event, handler)` in Lua; in Go/Python — subscription through JSON-RPC.
- Events: `message_end`, `turn_end`, `tool_call`, `tool_call_before`,
  `tool_start`, `tool_end`, `error`, `agent_settled`, `step_checkpoint`,
  `subagent_start`, `subagent_end`, `session_before_compact`, `retry`,
  `text_delta`, `thinking_delta`.
- Hook `tool_call_before` may deny a tool call; `request_append` enriches the
  request (`input`, `context`, `session_before_compact`).

## Short examples

**Lua: tool and event**

```lua
registerTool{
  name = "wordcount",
  description = "Count words in text",
  schema = {type = "object", properties = {text = {type = "string"}}, required = {"text"}},
  handler = function(args)
    local n = 0
    for _ in string.gmatch(args.text or "", "%S+") do n = n + 1 end
    return {count = n}
  end,
}
on("agent_settled", function() we.ui.notify("done") end)
```

**Lua: network with permission**

```yaml
permissions:
  net: [example.com]
```

```lua
local r = we.net.request("https://example.com/", {method = "GET"})
we.log("status", r.status)
```

**Go/Python (JSON-RPC bridge):**

```json
{"jsonrpc":"2.0","id":1,"method":"config.get","params":{"key":"ui.lang"}}
```

Responses and events are line-delimited JSON messages; errors never contain
secrets.

## TUI UI bridge

`we.ui.notify`, `setStatus`, `setWidget`, `clearWidget`, `setHeader`,
`setFooter`, `setWorkingMessage`, `setWorkingIndicator`,
`setHiddenThinkingLabel`, `select`, `confirm`, `input`, `editor`,
`custom`/`removeCustom`. Dialogs require the TUI in raw mode; a missing UI or
an error never crashes the extension.

## MCP server (external process)

- stdio transport: line-delimited JSON-RPC 2.0, stdout is protocol only,
  diagnostics on stderr.
- Methods: `initialize`, `tools/list`, `tools/call`; HTTP — `POST /rpc`,
  OAuth login/logout.
- Manifest `runtime: mcp` points at `entry` (for example `servers.yaml`).

Detailed signatures and schemas: `reference-api` and `extensions`.
