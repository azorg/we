weidx: generated artifacts (DO NOT EDIT BY HAND)

PACKAGES.txt - package map of the module (files, tests, lines).
DOCS.txt     - document index (path, lines, title).

Update: make index (go run ./tools/weidx index).
The index (JSON) lives outside git: ${XDG_CACHE_HOME:-~/.cache}/we-idx/index.json.

Agent queries:
  go run ./tools/weidx check         verify freshness (exit 1 if stale)
  go run ./tools/weidx search <text> declarations and documents
  go run ./tools/weidx sym <name>    declarations of a symbol
  go run ./tools/weidx refs <name>   all mentions
  go run ./tools/weidx file <path>   declarations/document of one file
  go run ./tools/weidx map [filter]  package map
  go run ./tools/weidx docs [filter] documents
