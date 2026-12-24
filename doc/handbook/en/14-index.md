---
id: index
title: Workspace index (we idx)
summary: Code and document search, cache, tool access and MCP bridge
tags: [index, idx, search, symbols, mcp, navigation]
---

# Workspace index (`we idx`)

## What it is

A built-in local index of files, Go declarations and Markdown/TXT sections of
the workspace. The cache lives outside git
(`${XDG_CACHE_HOME:-~/.cache}/we-idx/<hash>.json`, mode 0600) and refreshes
automatically from file size/mtime and git HEAD before every query.

## Commands

```bash
we idx check
we idx stats
we idx search "handbook"
we idx sym ParseDirective
we idx refs ParseDirective
we idx file internal/idx
we idx map internal/cmd
we idx docs SPEC
we idx build --maps
we idx mcp
```

- `build` — full rebuild (`--maps` regenerates static maps); `check` — exit 1
  when the cache is missing or stale.
- Results use compact `path:start-end` ranges; only the needed range is read
  afterwards.
- Symlinks, non-text and secret files are not indexed; secret-like values are
  redacted in output.

## Agent access

- Built-in `idx` tool (`action` = `search|sym|refs|file|map|docs|stats`).
- Use `idx` before `grep` to navigate code and documentation.

## MCP bridge for other agents

- `we idx mcp` — stdio JSON-RPC 2.0 (`initialize`, `ping`, `tools/list`,
  `tools/call`) with `search`, `symbol`, `refs`, `file`, `map`, `docs`,
  `stats` tools.
- Used by opencode/pi/codewhale through MCP configuration without changing
  their code.

## Limits

- The index is a map, not the truth: verify behavior in code, tests and SPEC.
- The cache is not committed; static maps `doc/ai/index/*` are updated by
  `make index`.
