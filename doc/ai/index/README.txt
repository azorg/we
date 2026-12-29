we idx: generated artifacts (DO NOT EDIT BY HAND)

PACKAGES.txt - package map of the module (files, tests, lines).
DOCS.txt     - document index (path, lines, title).

Update: make index (we idx build --maps).
The index store (SQLite, storage schema v1) lives outside git:
${XDG_CACHE_HOME:-~/.cache}/we-idx-db/<workspace-hash>.db (mode 0600, dir 0700).
The legacy JSON v2 cache under we-idx/ is not updated; use we idx export
for a v2-compatible JSON snapshot.

Agent queries:
  we idx check             verify freshness (exit 1 if stale)
  we idx stats             index cache state
  we idx search <text>     declarations and documents
  we idx sym <name>        declarations of a symbol
  we idx refs <name>       all mentions
  we idx file <path>       declarations/document/sections of one file
  we idx map [filter]      package map
  we idx docs [filter]     documents
  we idx export            print a v2-compatible JSON snapshot
  we idx build [--maps]    rebuild the cache (--maps regenerates these files)
  we idx mcp               stdio MCP server for other agents
