-- File: "doc.lua"

--[[
# Workspace index provider for documentation

The `index-docs` extension is the workspace index provider for documentation.
It declares the `docs` index provider (`provides.index`, contract 1) for
Markdown (`.md`, `.markdown`, `.mdx`), TXT (`.txt`) and man pages (`.1`–`.9`)
and implements the index contract operations `build`, `query` and `status`
through the host `we.index` API. The documentation analyzer is owned by the
extension, so the core of `we` keeps no Markdown, TXT or man index code.

## Provider contract

- `build` scans the workspace with `we.index.workspace.scan` for the owned
  extensions (`md`, `markdown`, `mdx`, `txt`, `1` through `9`), fingerprints every file
  with `we.index.workspace.fingerprint`, compares the result with the private
  `we.index.db` database and re-analyzes only changed files.
- `query` synchronizes the database on demand and answers `docs`, `search`,
  `sym`, `file`, `refs`, `map` and `export`. `docs` lists document entries
  filtered by path or title; `search` matches document and section titles;
  `file` returns the document and section records of matching paths; `refs`
  reads the current text of each indexed file and matches the query literally
  on every line. The provider has no declarations or packages, so `sym` and
  `map` reply with an empty record list.
  Document and section records have no `owner`.
  `export` returns the provider's stored records ordered by path, start and
  id (up to the requested limit, `truncated` when more exist); derived `refs`
  and `map` views are not part of the snapshot.
- `status` reports freshness without writing: `fresh` when the stored files
  match the scan and fingerprints of the current workspace, `stale` when they
  differ, and `missing` when the database is absent, empty, not ready or built
  by another provider version.

## Analyzer semantics

Markdown files produce one document entry covering lines `1..total` with the
first heading title (or the basename when there is no heading) and one section
record per heading. ATX headings (`#` to `######`, up to three leading spaces,
optional closing hashes) and setext headings (`===` and `---` underlines) are
recognized outside fenced code blocks and HTML comment blocks. A fence is
closed only by a marker of the same character and at least the same length.
A section starts at its
heading line and ends on the line before the next heading of the same or a
higher level, or on the last line. MDX uses the same heading and code fence
rules; the analyzer does not parse or validate JSX. TXT and man files produce a single document
entry whose title is the first non-empty line truncated to 120 characters
(falling back to the basename). An unclosed Markdown code fence or HTML
comment block marks the file `partial`.

## Storage and atomic publication

The private database holds `meta`, `files` and `records` tables with indexes
on the record name and path; records carry `kind`, `name`, `level`, language
and status. A generation is published in one transaction: the `meta.state`
key is set to `building` before any file write and to `ready` after the
counters are recomputed, so an aborted build, an analyzer failure or a
cancelled host call never leaves a partially updated database that looks
fresh. Analysis rows are validated before insertion (kind and name non-empty,
numeric line ranges with `1 <= start <= end`, section level 1..6), the build
is fail-closed on any invalid row, and multi-row record inserts plus one
transaction per 40 files keep the build efficient.

## Skips, secrets and permissions

The workspace broker never follows symlinks and refuses secret-like names,
binary files and oversized files. Files the broker refuses to read during a
build (binary, missing, denied) are marked `skipped` with no records instead
of failing the whole build; other host errors propagate and fail the handler.
A file with an unclosed code fence is marked `partial`; the build reply is
`partial`, structural queries are refused by the facade while `refs` returns
a marked partial result.

The manifest requests the single `index` permission. Every broker, fingerprint
and database call rechecks the explicit host grant at the point of use.

## Automated checks

```sh
go run ./tools/luatest extensions/index-docs
go run ./tools/luadoc extensions/index-docs
make lua-check
```

The Lua unit tests cover extension classification, line splitting, Markdown
and text analysis, row validation and registration gating; the Go integration
tests run the provider end to end through the index facade.

## Описание

`index-docs` — index-провайдер рабочего пространства для документации:
объявляет провайдера `docs` (контракт 1) для Markdown (`.md`, `.markdown`,
`.mdx`), TXT (`.txt`) и man-страниц (`.1`–`.9`) и реализует операции `build`,
`query` и `status` через API `we.index`. Анализатор принадлежит расширению,
поэтому ядро `we` не содержит кода индексации Markdown, TXT и man. В MDX
действуют правила Markdown для заголовков и блоков кода; JSX не разбирается.
Приватная
база провайдера публикует поколение одной транзакцией с признаком
`building`/`ready`; незакрытый блок кода в Markdown помечает файл `partial`,
симлинки, секретные и бинарные файлы не индексируются, права проверяются в
точке использования.
]]

-- EOF: "doc.lua"
