---
id: index
title: Workspace index (we idx)
summary: External index providers, search, private store, tool access and MCP bridge
tags: [index, idx, search, symbols, providers, mcp, navigation]
---

# Workspace index (`we idx`)

## What it is

A local index of files, declarations and sections of the workspace built by
external index provider extensions. The core has no built-in analyzer or
index database: it owns only the registry, provider selection, restricted
file broker, private store, validation, merging, limits, redaction and
formatting. Each provider keeps its own private SQLite database per provider
and canonical workspace root under `$WEIDX_STORE_DIR` or
`${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/<provider>.sqlite`
(directory 0700, file 0600, `O_NOFOLLOW`), outside git; the default quota is
64 MiB for all provider databases of one root together (including sidecar
files) and is set by `index.quota-mb` (1..8192 MiB);
`WEIDX_QUOTA_MB` overrides the configuration key; `index.priority` sets the
provider order and `index.disabled` keeps a provider registered but not
selected (the explicit way to resolve a coverage conflict).
Freshness is defined by the provider: the reference providers compare scanned
files with content `sha256` fingerprints before every query and publish a
generation in one transaction. Without an enabled provider `we idx` prints
the no-provider diagnostic and exits 1; `we doctor` shows the same
diagnostic, and no scan, model call or cache access happens.

## Languages and providers

Reference providers ship as ordinary Lua extensions in `extensions/index-*`:
`bash`, `c-family` (C, C++ and headers), `csharp`, `docs` (Markdown, TXT,
man), `go`, `js-ts`, `lua`, `python` and `rust`. Each declares
`provides.index` (contract 1, languages, kinds and actions `build`, `query`,
`status`) and `permissions.index: true`; install with `we ext pack` and
`we ext install`, enable with `we ext enable`. Other providers can be added
as extensions without changing the core.

## Commands

```bash
we idx build
we idx check
we idx stats
we idx search "handbook"
we idx sym ParseDirective
we idx refs ParseDirective
we idx file internal/idxsvc
we idx map internal/cmd
we idx docs SPEC
we idx export
we idx build --maps
we idx mcp
```

- Options: `--root DIR`, `--json`, `--limit N` (default 200, max 500),
  `--language LANG`, `--provider ID`, `--path FILE`; `build --maps`
  regenerates static maps through the standalone deterministic generator.
- `build` refreshes the provider index; `check` exits 1 when the index is
  missing or stale; `export` prints a JSON snapshot from one transaction and
  refuses partial input. The snapshot carries up to `--limit` records per
  provider; `truncated` marks that more records exist. Derived `refs`/`map`
  views are not part of the snapshot.
- Results use compact `path:start-end` ranges and `path:line` references;
  only the needed range is read afterwards.
- `partial` and failed providers are named in the aggregate reply:
  structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed,
  while `refs` and `search` return a marked partial result. Symlinks,
  non-text and secret-like files are not indexed; secret-like values are
  redacted in output.

## TUI

- `/idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]`
  runs the same subcommands and flags as `we idx` through the index provider
  facade and prints the output in the transcript without a model call or
  approval; `/idx` without arguments prints the usage hint.
- `TAB` completes the ten subcommands and the flags (`--root`, `--json`,
  `--limit`, `--language`, `--provider`, `--path`, `--maps` after `build`);
  `/help /idx` or `/idx --help` shows the command help.
- Without an installed or enabled provider the command returns the explicit
  diagnostic `error: we idx: no index provider available ...` without scan or
  cache access.
- `/idx mcp` is rejected in the TUI (`error: /idx mcp is not available in the
  TUI; run `we idx mcp``): the stdio MCP bridge is CLI-only.

## Agent access

- The read-only `idx` tool (`action` = `search|sym|refs|file|map|docs|stats`)
  is registered only while at least one enabled provider is active.
- The text sent to the model is limited to 16 KiB, including diagnostics,
  separators and the marker. The tool keeps `partial` diagnostics first,
  with provider names and reasons when they fit. Otherwise it says details
  were omitted and indicates if multiple providers are partial. The rest
  holds as many whole result lines as fit, in order, with no broken paths,
  line ranges or UTF-8 characters.
- A single `...[truncated]` means records were omitted because of the hit
  count or byte limit, even if no record fits. Merely reaching a limit
  does not add the marker. Truncation is separate from provider `partial`:
  it does not turn a structural error into success. A complete empty result
  is `no matches`. The 16 KiB limit applies only to the agent tool's text,
  not to `we idx`, `/idx`, MCP or JSON.
- Use `idx` before `grep`. If a search is truncated, ask the agent to retry
  with a more specific query or a `path` filter, then `read` the returned
  range. If a provider is partial, verify results with `grep` and `read`;
  do not infer that missing entries are absent from the workspace.

## MCP bridge for other agents

- `we idx mcp` — stdio JSON-RPC 2.0 (`initialize`, `ping`, `tools/list`,
  `tools/call`) with `search`, `symbol`, `refs`, `file`, `map`, `docs`,
  `stats` tools; without a provider the bridge starts and tool calls fail
  with the explicit diagnostic.
- Used by opencode/pi/codewhale through MCP configuration without changing
  their code.

## Limits

- The index is a map, not the truth: verify behavior in code, tests and SPEC.
- The private store is not committed; static maps under `doc/ai/index/` are
  rebuilt independently by `make index` and checked by `make index-check`.
