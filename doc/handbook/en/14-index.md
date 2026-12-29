---
id: index
title: Workspace index (we idx)
summary: Code and document search, cache, tool access and MCP bridge
tags: [index, idx, search, symbols, mcp, navigation]
---

# Workspace index (`we idx`)

## What it is

A built-in local index of files, declarations and Markdown/TXT sections of
the workspace. The index is stored outside git in SQLite
(`${XDG_CACHE_HOME:-~/.cache}/we-idx-db/<hash>.db`, directory 0700, file
0600) and refreshes automatically from allowed file content, git HEAD and
analyzer versions before every query. The legacy JSON v2
(`${XDG_CACHE_HOME:-~/.cache}/we-idx/<hash>.json`) is not updated by the
new build; for direct readers `we idx export` prints a v2-compatible
snapshot from one transaction.

## Languages

Go, C, C++, Rust, Lua, C#, JavaScript, TypeScript, Bash, Python; Markdown/TXT
/man headings and sections; Go package map. User language analyzers
`~/.we/ext-idx/idx-*.lua` (under `WE_AGENT_DIR`; override with
`WE_IDX_ANALYZERS_DIR`; example `ext-idx/idx-kotlin.lua`) take priority over
built-in ones, run in a capability-free restricted VM, fall back to the
built-in analyzer on error, and invalidate the cache when they change.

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
we idx export
we idx build --maps
we idx mcp
```

- `build` — full rebuild (`--maps` regenerates static maps); `check` — exit 1
  when the cache is missing or stale; `export` prints a v2-compatible JSON
  snapshot (fails on partial analysis).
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
