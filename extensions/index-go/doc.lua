-- File: "doc.lua"

--[[
# Workspace index provider for Go

The `index-go` extension is the reference workspace index provider for the
`go` language. It declares the `go` index provider (`provides.index`, contract
1) for the `.go` extension and implements the index contract operations
`build`, `query` and `status` through the host `we.index` API. The Go analyzer
is embedded in `main.lua`, so the extension owns its language schema and the
core of `we` keeps no Go index code.

## Provider contract

- `build` scans the workspace with `we.index.workspace.scan` for the owned
  extension (`go`), fingerprints every file with
  `we.index.workspace.fingerprint`, compares the result with the private
  `we.index.db` database and re-analyzes only changed files.
- `query` synchronizes the database on demand and answers `search`, `sym`,
  `file`, `refs`, `map`, `docs` and `export`. `search`, `sym` and `file` read
  the stored rows; `refs` reads the current text of each indexed file and
  matches the query literally on every line; `map` groups the indexed Go files
  by directory into package records (`kind = "package"`, path is the package
  directory, name is the declared package name, zero line range so the facade
  prints just the path) and supports a substring filter on the directory or
  package name. `docs` replies with an empty record list.
  Declaration records include `owner` when the analyzer supplies one.
  `export` returns the provider's stored records ordered by path, start and
  id (up to the requested limit, `truncated` when more exist); derived `refs`
  and `map` views are not part of the snapshot.
- `status` reports freshness without writing: `fresh` when the stored files
  match the scan and fingerprints of the current workspace, `stale` when they
  differ, and `missing` when the database is absent, empty, not ready or built
  by another provider version.

## Analyzer

The pure-Lua lexer skips line and block comments, interpreted strings with
escapes, raw strings and rune literals while tracking line numbers and marks
unterminated comments or literals `partial`. The parser emits top-level
`func`, `method`, `type`, `const` and `var` rows: function and method bodies
end at the matching closing brace, bodyless declarations end at the signature
line, struct and interface bodies end at the matching brace, grouped `type`,
`var` and `const` specs are emitted one record per name, and the `package`
name of each file is stored with the file row for the package map. Directly
declared interface methods, including those of generic interfaces, are emitted
as `method` rows owned by the interface, with ranges covering the entire
signature. Embedded types and type terms do not produce rows.
Unbalanced braces and unclosed declaration groups at end of file mark the
source `partial`.

## Storage and atomic publication

The private database holds `meta`, `files` and `records` tables with indexes
on the record name and path. A generation is published in one transaction: the
`meta.state` key is set to `building` before any file write and to `ready`
after the counters are recomputed, so an aborted build, an analyzer failure or
a cancelled host call never leaves a partially updated database that looks
fresh. Analysis rows are validated before insertion (kind and name non-empty,
numeric line ranges with `1 <= start <= end`), the build is fail-closed on any
invalid row, and multi-row record inserts plus one transaction per 40 files
keep the build efficient.

## Skips, secrets and permissions

The workspace broker never follows symlinks and refuses secret-like names,
binary files and oversized files. Files the broker refuses to read during a
build (binary, missing, denied) are marked `skipped` with no records instead
of failing the whole build; other host errors propagate and fail the handler.
The analyzer marks recognized incomplete input as `partial`; the file and its
rows carry that status, the build reply is `partial` and structural queries
are refused by the facade while `refs` returns a marked partial result.

The manifest requests the single `index` permission. Every broker, fingerprint
and database call rechecks the explicit host grant at the point of use.

## Automated checks

```sh
go run ./tools/luatest extensions/index-go
go run ./tools/luadoc extensions/index-go
make lua-check
```

The Lua unit tests cover extension classification, line splitting, analyzer
rows and registration gating; the Go integration tests run the provider end to
end through the index facade.

## Описание

`index-go` — эталонный index-провайдер рабочего пространства для Go:
объявляет провайдера `go` (контракт 1) для расширения `.go` и реализует
операции `build`, `query` и `status` через API `we.index`. Анализатор встроен
в `main.lua`, а ядро `we` не содержит кода индексации Go. `map` группирует
индексированные файлы по каталогам в записи пакетов, `refs` ищет литеральные
упоминания по строкам, приватная база провайдера публикует поколение одной
транзакцией с признаком `building`/`ready`; симлинки, секретные и бинарные
файлы не индексируются, права проверяются в точке использования. Методы,
объявленные в интерфейсе, индексируются с именем интерфейса как владельцем
и диапазоном всей сигнатуры; встроенные типы не создают записей.
]]

-- EOF: "doc.lua"
