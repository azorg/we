---
id: mcp
title: MCP: connecting external servers
summary: What MCP is, server setup, authorization, tools and API
tags: [mcp, server, tools, stdio, http, oauth, extensions]
---

# MCP: connecting external servers

## What MCP is

MCP (Model Context Protocol) is a standard for connecting external tool
servers. `we` acts as an MCP client: it starts external stdio servers or
connects to HTTP endpoints; there is no built-in MCP server inside `we`. A
server is a separate process or endpoint; connecting it does not require
rebuilding the executable file.

## Setup

```bash
we mcp list
we mcp add local-tools --transport stdio --command npx --arg -y --arg my-mcp-server
we mcp add remote --transport http --url https://example.com/mcp
we mcp probe local-tools
we mcp call local-tools my_tool '{"arg":1}'
we mcp enable local-tools
we mcp disable remote
```

- File `~/.we/mcp.yaml` (project one — `.we/mcp.yaml` after trust).
- Server fields: transport (`stdio`/`http`), `command`/`args`/`env`/`cwd`
  or `url`, `headers`, `exposure`, permissions and timeouts.
- `exposure` controls which server tools are visible to the model.

## Authorization and OAuth

- HTTP servers: headers, Bearer tokens, OAuth login/logout
  (`we mcp login <server>`, `we mcp logout <server>`).
- Secrets are stored in `auth.yaml` (0600/protected permissions) and never
  printed in logs; tokens are masked.

## Tools and permissions

- MCP tools are called by the model as `mcp__<server>__<tool>`; permissions,
  approvals, guardrails, limits and redaction apply.
- Server errors are returned to the model in a structured form without
  secrets.
- Disable: `we mcp disable <server>` or `--no-mcp`/`--no-extensions`.

## MCP extensions and external servers

- An extension with `runtime: mcp` provides a manifest and entry point
  (`entry`), for example browser servers `we-mcp-firefox` and
  `we-mcp-chromium` (packages `mcp/we-mcp-*`).
- Order: `manifest.yaml` → `entry` → server settings; the server runs as a
  separate process (`we ext list`, `we ext enable/disable`).
- To develop your own MCP server: stdio with line-delimited JSON-RPC 2.0
  (`initialize`, `tools/list`, `tools/call`), diagnostics on stderr.
- Examples and the full protocol: full `extensions` manual and topic `api`.
