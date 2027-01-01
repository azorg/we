-- File: "doc.lua"

--[[
# Workspace index provider for JavaScript and TypeScript

The `index-js-ts` extension is the reference workspace index provider. It
declares the `js-ts` index provider (`provides.index`, contract 1) for the
`js` (`js`, `cjs`, `mjs`, `jsx`) and `ts` (`ts`, `tsx`, `mts`, `cts`) languages
and implements the index contract operations `build`, `query` and `status`
through the host `we.index` API. The analyzer is embedded in `main.lua`, so
the extension owns its language schema and the core of `we` keeps no JS/TS
index code.

## Provider contract

- `build` scans the workspace with `we.index.workspace.scan` for the owned
  extensions listed above, fingerprints every file with
  `we.index.workspace.fingerprint`, compares the result with the private
  `we.index.db` database and re-analyzes only changed files.
- `query` synchronizes the database on demand and answers `search`, `sym`,
  `file`, `refs`, `map`, `docs` and `export`. `search`, `sym` and `file` read
  the stored rows; `refs` reads the current text of each indexed file and
  matches the query literally on every line. The provider has no package or
  document entries, so `map` and `docs` reply with an empty record list.
  Declaration records include `owner` when the analyzer supplies one.
  `export` returns the provider's stored records ordered by path, start and
  id (up to the requested limit, `truncated` when more exist); derived `refs`
  and `map` views are not part of the snapshot.
- `status` reports freshness without writing: `fresh` when the stored files
  match the scan and fingerprints of the current workspace, `stale` when they
  differ, and `missing` when the database is absent, empty, not ready or built
  by another provider version.

## Analyzer semantics

- TypeScript `namespace` and `module` declarations are indexed as `namespace`
  through the closing brace. Dotted names are kept as a single name; quoted
  module names are recorded without the surrounding quotes. Declarations in
  these bodies are indexed recursively.
- Function expressions assigned to `const`, `let` or `var` use the binding name.
  Named function expressions assigned to `module.exports` or `exports.name`
  use the function's own name. Immediately invoked function expressions are not
  indexed as functions. Class methods retain the `#` in private names.
- In JSX and TSX files, closing tags are not interpreted as regular expressions.
  The bounded analyzer does not fully parse JSX markup.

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
go run ./tools/luatest extensions/index-js-ts
go run ./tools/luadoc extensions/index-js-ts
make lua-check
```

The Lua unit tests cover extension classification, line splitting, analyzer
rows and registration gating; the Go integration tests run the provider end to
end through the index facade.

## Описание

`index-js-ts` — эталонный index-провайдер рабочего пространства для
JavaScript и TypeScript: объявляет провайдера `js-ts` (контракт 1) для
языков `js` (`js`, `cjs`, `mjs`, `jsx`) и `ts` (`ts`, `tsx`, `mts`, `cts`)
и реализует операции `build`, `query` и `status` через API `we.index`.
Анализатор встроен в `main.lua`, а ядро `we` не содержит кода индексации JS/TS.
Анализатор рекурсивно индексирует тела TypeScript `namespace` и `module`,
индексирует функциональные выражения в переменных и именованные функции
в присваиваниях `module.exports`/`exports.name`, кроме выражений с немедленным
вызовом, и сохраняет `#` в именах приватных методов. Закрывающие теги JSX/TSX
не считаются регулярными выражениями; полная поддержка JSX-разметки не заявлена.
Приватная база провайдера публикует поколение одной транзакцией с признаком
`building`/`ready`; симлинки, секретные и бинарные файлы не индексируются,
права проверяются в точке использования.
]]

-- EOF: "doc.lua"
