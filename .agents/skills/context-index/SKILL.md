---
name: context-index
description: 'Navigate the repository through the weidx index: build, check freshness, search sym/refs/file/map, and read only the needed range; use before reading code and when searching "where is this".'
---

# Context and index

## When

Questions like "where is this / who calls it / what is this package";
large repository; before reading files; after moves or large changes.

## Procedure

1. Check freshness: `go run ./tools/weidx check` (or `make index` when
   stale; `check` fails when cache is missing or commit differs from HEAD).
2. Search: `go run ./tools/weidx search <text>`, `sym <name>`,
   `refs <name>`, `file <path>`, `docs [filter]`, `map [filter]`,
   `stats`; every hit is `path:line` or `path:start-end`.
3. Read only the range (`read` offset/limit); read the whole file only
   when the ranges do not line up.
4. The index is a map, not the truth: verify behavior in code/tests/SPEC.
5. Security: cache is outside git (`${XDG_CACHE_HOME:-~/.cache}/we-idx/
   index.json`, mode 0600); symlinks and binaries are not indexed;
   secret-like tokens are redacted from query output.
6. Generated maps: `doc/ai/index/{PACKAGES,DOCS,README}.txt` are built by
   `make index`; never edit them by hand.

## Forbidden

- Starting with `grep` over `$HOME` or the whole repository.
- Reading vendor/generated/archives without need.
- Editing the index or generated maps by hand; treating the index as the
  source of truth.
- Putting the index or secrets into git.

## DoD

- [ ] Index is fresh (`check`), the query is targeted.
- [ ] Answer cites `file:line`; a minimal range was read.
- [ ] Result verified against code/tests/SPEC.
- [ ] No secrets in index/output.

## References

- `../../AGENTS.md`, `../../doc/SPEC/SPEC-R-tools.md`,
  `../../doc/ai/index/README.txt`, `../../tools/weidx/`,
  `../../Makefile` targets `index`/`index-test`.
