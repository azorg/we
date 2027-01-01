-- File: "doc.lua"

--[[
# Workspace index provider for Kotlin

The `index-kotlin` extension is the reference workspace index provider for the
`kotlin` language. It declares the `kotlin` index provider (`provides.index`,
contract 1) for the `.kt` and `.kts` extensions and implements the index
contract operations `build`, `query` and `status` through the host `we.index`
API. The Kotlin analyzer is embedded in `main.lua`, so the extension
owns its language schema and the core of `we` keeps no Kotlin index code.

## Provider contract

- `build` scans the workspace with `we.index.workspace.scan` for the owned
  extensions (`kt`, `kts`), fingerprints every file with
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

## Analyzer

The embedded Kotlin analyzer is a bounded outline scanner: it does not compile
or resolve types, it reports declared classes, interfaces, objects, enums,
functions, properties and type aliases with confirmed line ranges. Comments
(line, nested block) and string literals (double-quoted, raw triple-quoted and
character literals) are masked before scanning, so braces and keywords inside
them never open or close a declaration. A class-like declaration without a body
(`data class User(val id: Int)`, `sealed class Base`, `class Impl : Base()`)
ends on the line of its header; a body is attached when the opening brace
follows on the same line or on the next non-blank line. Extension functions
(`fun <T> List<T>.second(): T`) are reported under their declared name.
Secondary constructors and initializer blocks are reported as `func` records
named `constructor` and `init`, with the enclosing class-like declaration as
owner. A body extends the range through its closing brace, including when the
constructor delegation spans multiple lines; a bodyless constructor ends at
its final header line. A primary constructor remains part of the class header.
An unclosed initializer has no confirmed range and is omitted.
Unbalanced braces, parentheses or brackets, an unterminated block comment or
string literal and an incomplete declaration header mark the file `partial`.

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
go run ./tools/luatest extensions/index-kotlin
go run ./tools/luadoc extensions/index-kotlin
make lua-check
```

The Lua unit tests cover extension classification, line splitting, analyzer
rows, nested owners and registration gating; the Go integration tests run the
provider end to end through the index facade. `TestExtIndexKotlinCorpus`
compares the outline of the hand-labeled four-file corpus in
`internal/cmd/testdata/index-kotlin` (ordinary, complex, false positives and
incomplete input) with the expected records and line ranges.
`TestExtIndexKotlinConstructors` checks the additional hand-labeled
`Service.kt` outline, including its constructor and initializer ranges.

## Описание

`index-kotlin` — эталонный index-провайдер рабочего пространства для Kotlin:
объявляет провайдера `kotlin` (контракт 1) для расширений `.kt` и `.kts` и
реализует операции `build`, `query` и `status` через API `we.index`.
Анализатор встроен в `main.lua`, а ядро `we` не содержит кода индексации
Kotlin. Вторичные конструкторы и блоки инициализации индексируются как
`func` с именами `constructor` и `init` и владельцем — объемлющим объявлением
класса или другого аналогичного типа. Диапазон тела включает закрывающую
скобку; конструктор без тела заканчивается на заголовке, а первичный
конструктор остаётся частью заголовка класса. Незакрытый `init` помечает
файл как `partial` и не выдаётся без подтверждённого диапазона. Приватная база провайдера публикует поколение одной
транзакцией с признаком `building`/`ready`; симлинки, секретные и бинарные
файлы не индексируются, права проверяются в точке использования.
]]

-- EOF: "doc.lua"
