---
name: context-index
description: 'Navigate the repository through the built-in we idx workspace index (CLI `we idx`, agent tool `idx`, MCP `we idx mcp`): auto-refreshed cache, search/sym/refs/file/map/docs, read only the needed path:start-end range; use before reading code and when searching "where is this".'
---

# Context and index

## When

Questions like "where is this / who calls it / what is this package";
large repository; before reading files; after moves or large changes.

## Procedure

1. The workspace index is built into `we` and refreshes itself from file
   size/mtime and git HEAD before every query — no manual `make index`
   step is needed. Check state when useful: `we idx check` (exit 1 when
   missing/stale), `we idx stats`.
2. Search: `we idx search <text>`, `we idx sym <name>`,
   `we idx refs <name>`, `we idx file <path>`, `we idx docs [filter]`,
   `we idx map [filter]`; declarations use compact `path:start-end`,
   mentions `path:line`, redacted. In an agent session the same queries
   are available as the built-in read-only tool `idx` (`action` =
   `search|sym|refs|file|map|docs|stats`, `query`, `limit`).
3. Other agents (opencode/pi/codewhale) can use the stdio MCP bridge
   `we idx mcp` (JSON-RPC 2.0: `initialize`, `ping`, `tools/list`,
   `tools/call`; tools `search|symbol|refs|file|map|docs|stats`).
4. Read only the range (`read` offset/limit); read the whole file only
   when the ranges do not line up.
5. The index is a map, not the truth: verify behavior in code/tests/SPEC.
6. Security: the index store is outside git (SQLite
   `${XDG_CACHE_HOME:-~/.cache}/we-idx-db/<workspace-hash>.db`, directory
   0700, file 0600, boundary-checked, atomic publication); the legacy JSON
   v2 cache under `we-idx/` is not updated (`we idx export` prints a
   v2-compatible JSON snapshot); symlinks, binaries and secret files are
   not indexed; secret-like tokens are redacted in output.
7. Generated maps: `doc/ai/index/{PACKAGES,DOCS,README}.txt` are built
   by `make index` (`we idx build --maps`); never edit them by hand.

## Forbidden

- Starting with `grep` over `$HOME` or the whole repository.
- Reading vendor/generated/archives without need.
- Editing the index cache or generated maps by hand; treating the index
  as the source of truth.
- Putting the index or secrets into git.

## DoD

- [ ] Index is fresh (`we idx check`), the query is targeted.
- [ ] Answer cites `file:line`; a minimal range was read.
- [ ] Result verified against code/tests/SPEC.
- [ ] No secrets in index/output.

## References

- `../../AGENTS.md`, `../../doc/SPEC/SPEC-R-tools.md`,
  `../../doc/SPEC/SPEC-D-interfaces.md`,
  `../../doc/ai/index/README.txt`, `../../internal/idx/`,
  `../../Makefile` targets `index`/`index-test`.
