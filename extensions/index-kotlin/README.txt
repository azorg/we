Workspace index provider for Kotlin

The index-kotlin extension is the reference workspace index provider for the
kotlin language. It declares the kotlin index provider (provides.index,
contract 1) for the .kt and .kts extensions and implements the index
contract operations build, query and status through the host we.index
API. The Kotlin analyzer is embedded in main.lua, so the extension
owns its language schema and the core of we keeps no Kotlin index code.

Provider contract

- build scans the workspace with we.index.workspace.scan for the owned
  extensions (kt, kts), fingerprints every file with
  we.index.workspace.fingerprint, compares the result with the private
  we.index.db database and re-analyzes only changed files.
- query synchronizes the database on demand and answers search, sym,
  file, refs, map, docs and export. search, sym and file read
  the stored rows; refs reads the current text of each indexed file and
  matches the query literally on every line. The provider has no package or
  document entries, so map and docs reply with an empty record list.
  Declaration records include owner when the analyzer supplies one.
  export returns the provider's stored records ordered by path, start and
  id (up to the requested limit, truncated when more exist); derived refs
  and map views are not part of the snapshot.
- status reports freshness without writing: fresh when the stored files
  match the scan and fingerprints of the current workspace, stale when they
  differ, and missing when the database is absent, empty, not ready or built
  by another provider version.

Analyzer

The embedded Kotlin analyzer is a bounded outline scanner: it does not compile
or resolve types, it reports declared classes, interfaces, objects, enums,
functions, properties and type aliases with confirmed line ranges. Comments
(line, nested block) and string literals (double-quoted, raw triple-quoted and
character literals) are masked before scanning, so braces and keywords inside
them never open or close a declaration. A class-like declaration without a body
(data class User(val id: Int), sealed class Base, class Impl : Base())
ends on the line of its header; a body is attached when the opening brace
follows on the same line or on the next non-blank line. Extension functions
(fun <T> List<T>.second(): T) are reported under their declared name.
Secondary constructors and initializer blocks are reported as func records
named constructor and init, with the enclosing class-like declaration as
owner. A body extends the range through its closing brace, including when the
constructor delegation spans multiple lines; a bodyless constructor ends at
its final header line. A primary constructor remains part of the class header.
An unclosed initializer has no confirmed range and is omitted.
Unbalanced braces, parentheses or brackets, an unterminated block comment or
string literal and an incomplete declaration header mark the file partial.

Storage and atomic publication

The private database holds meta, files and records tables with indexes
on the record name and path. A generation is published in one transaction: the
meta.state key is set to building before any file write and to ready
after the counters are recomputed, so an aborted build, an analyzer failure or
a cancelled host call never leaves a partially updated database that looks
fresh. Analysis rows are validated before insertion (kind and name non-empty,
numeric line ranges with 1 <= start <= end), the build is fail-closed on any
invalid row, and multi-row record inserts plus one transaction per 40 files
keep the build efficient.

Skips, secrets and permissions

The workspace broker never follows symlinks and refuses secret-like names,
binary files and oversized files. Files the broker refuses to read during a
build (binary, missing, denied) are marked skipped with no records instead
of failing the whole build; other host errors propagate and fail the handler.
The analyzer marks recognized incomplete input as partial; the file and its
rows carry that status, the build reply is partial and structural queries
are refused by the facade while refs returns a marked partial result.

The manifest requests the single index permission. Every broker, fingerprint
and database call rechecks the explicit host grant at the point of use.

Automated checks


go run ./tools/luatest extensions/index-kotlin
go run ./tools/luadoc extensions/index-kotlin
make lua-check


The Lua unit tests cover extension classification, line splitting, analyzer
rows, nested owners and registration gating; the Go integration tests run the
provider end to end through the index facade. TestExtIndexKotlinCorpus
compares the outline of the hand-labeled four-file corpus in
internal/cmd/testdata/index-kotlin (ordinary, complex, false positives and
incomplete input) with the expected records and line ranges.
TestExtIndexKotlinConstructors checks the additional hand-labeled
Service.kt outline, including its constructor and initializer ranges.

Описание

index-kotlin — эталонный index-провайдер рабочего пространства для Kotlin:
объявляет провайдера kotlin (контракт 1) для расширений .kt и .kts и
реализует операции build, query и status через API we.index.
Анализатор встроен в main.lua, а ядро we не содержит кода индексации
Kotlin. Вторичные конструкторы и блоки инициализации индексируются как
func с именами constructor и init и владельцем — объемлющим объявлением
класса или другого аналогичного типа. Диапазон тела включает закрывающую
скобку; конструктор без тела заканчивается на заголовке, а первичный
конструктор остаётся частью заголовка класса. Незакрытый init помечает
файл как partial и не выдаётся без подтверждённого диапазона. Приватная база провайдера публикует поколение одной
транзакцией с признаком building/ready; симлинки, секретные и бинарные
файлы не индексируются, права проверяются в точке использования.

Constants and variables

local analyzer

Embedded Kotlin analyzer descriptor based on the reference analyzer.

- @type table

local store

Private index database layer: schema, SQL statements and transactions.

- @type table

local PROVIDER_ID

Provider identifier registered with we.index.register.

- @type string

local CONTRACT

Index provider contract version implemented by this extension.

- @type integer

local MAX_ROWS

Maximum rows accepted from one analyzer call (matches the host limit).

- @type integer

local VERSION

Provider version derived from the embedded analyzer descriptor.

- @type string

local SCAN_BATCH

Number of paths passed to one workspace fingerprint call.

- @type integer

local SKIP_MARKERS

Host error fragments that make one workspace file skippable.

- @type string[]

local EXT_LANGUAGE

Map of lowercase file extension to analyzer language name.

- @type table<string, string>

local EXTENSIONS

Sorted list of file extensions the provider indexes.

- @type string[]

_index_kotlin

Pure helpers exposed to the Lua unit tests.

- @type table<string, unknown>

local M

Private index database layer: schema creation, every SQL statement,
transactions and paged queries. The extension keeps all SQL in this
module; main.lua holds the business logic and calls these functions.

- @type table

local INSERT_ROWS

Number of records inserted by one multi-row INSERT statement.

- @type integer

local PAGE_ROWS

Page size of files table scans (the host query row cap).

- @type integer

local FILE_PAGE

Page of fingerprints and file state in path order.

- @type string

local RECORD_INSERT

Multi-row record insert statement prefix (nine columns per row).

- @type string

local FILE_REPLACE

Upsert statement of one files table row.

- @type string

local META_REPLACE

Upsert statement of one meta key.

- @type string

local RECORD_COLUMNS

Record column list shared by every structured query.

- @type string

local db_handle

Cached handle of the private index database for this runtime.

- @type table|nil

Functions and methods

local classify(path)

Resolve the analyzer language of one workspace path by its extension.

- @param path string Slash-separated workspace path.
- @return string|nil Language name declared by the analyzer, or nil.

local skippable(message)

Report whether a host error message describes one skippable file.

- @param message unknown Error value captured by pcall.
- @return boolean True when the file should be marked skipped.

local split_lines(content)

Split file content into lines, dropping LF and CRLF line endings.

- @param content string File content to split.
- @return string[] Dense list of lines without terminators.

local count_lines(content)

Count the lines of file content without allocating the line list.

- @param content string File content to measure.
- @return integer Number of lines; an empty file has zero lines.

local scan_workspace()

Scan the workspace for the extensions owned by this provider.

- @return table[] Dense list of file entries with path, size and mtime.

local fingerprint_paths(scan)

Fingerprint every scanned file in batches of SCAN_BATCH.
Files the broker refuses to read (binary, missing, denied) keep their scan
size and mtime with an empty digest; other host errors propagate.

- @param scan table[] Dense list of scanned file entries.
- @return table<string, table> Map of path to fingerprint fields.

local diff_files(scan, prints, dbfiles, full)

Compute the changed and removed files between the scan and the database.

- @param scan table[] Dense list of scanned file entries.
- @param prints table<string, table> Map of path to fingerprint fields.
- @param dbfiles table<string, table> Map of path to files row.
- @param full boolean True to treat every scanned file as changed.
- @return table[] Changed file entries.
- @return string[] Sorted removed paths.

local files_fresh(scan, prints, dbfiles)

Report whether the database files rows match the current scan exactly.

- @param scan table[] Dense list of scanned file entries.
- @param prints table<string, table> Map of path to fingerprint fields.
- @param dbfiles table<string, table> Map of path to files row.
- @return boolean True when files, digests, sizes, times and languages match.

local normalize_rows(rows)

Validate and normalize analyzer rows before they reach the database.

- @param rows table[] Rows returned by analyzer.analyze.
- @return table[] Normalized rows with kind, name, owner, start and finish.

local index_file(tx, file)

Analyze and store one changed file inside the open transaction.

- @param tx table Transaction handle of the private index database.
- @param file table Changed file entry with path, language, size, mtime, sha.

local sync_index()

Synchronize the private index database with the workspace.
A failed publication leaves the previously committed generation intact.

- @return table Counters with files, records and partial fields.

local to_records(rows)

Convert queried record rows to the provider wire record table.

- @param rows table[] Rows selected from the records table.
- @return table[] Dense list of wire records.

local refs_records(q, limit)

Collect literal reference lines of one query over indexed files.

- @param q string Literal text to search for on each line.
- @param limit integer Maximum number of reference records.
- @return table[] Dense list of refs wire records.

local build(req)

Operation build: synchronize the index and report its counters.

- @param req table Operation parameters from the host.
- @return table Build reply with status, files, records and db-bytes.

local query(req)

Operation query: synchronize on demand and answer one structural action.
Export returns up to limit records ordered by path, start, id with truncated when more exist.

- @param req table Operation parameters with action, query and limit.
- @return table Query reply with status, records and truncated.

local status(req)

Operation status: report freshness and counters without writing.

- @param req table Operation parameters from the host.
- @return table Status reply with status, state, files, records, db-bytes and contract-version.

local register_provider()

Register the provider with the host when the index API is present.

- @return boolean True when the host accepted the provider declaration.

register()

Register hook: the extension registers no tools, commands or hooks.

- @return table Empty extension registration.

local handle()

Return the cached private index database handle.

- @return table Host database handle bound to this provider and root.

M.bytes()

Return the total size of the private database and its sidecar files.

- @return integer Total bytes accounted against the index quota.

M.schema_ready()

Report whether the private index schema tables exist.

- @return boolean True when the meta table is present.

M.ensure_schema()

Create the private index schema when it is absent.

M.read_meta(tx)

Read all meta keys of the private index database.

- @param tx table|nil Existing transaction handle.
- @return table<string, unknown> Map of meta key to stored value.

local count_rows(db, clause)

Count the rows of one trusted constant FROM clause.

- @param db table Database or transaction handle.
- @param clause string Trusted constant FROM clause.
- @return integer Number of matching rows.

M.summary(tx)

Return the files, records and partial file counters of the database.

- @param tx table|nil Existing transaction handle.
- @return table Counters with files, records and partial fields.

M.load_files()

Load every files table row, paging by path to respect the query cap.

- @return table<string, table> Map of path to files row.

M.refs_page(last)

Select one page of indexed files for the literal reference scan.

- @param last string Last path of the previous page, empty for the first page.
- @return table[] Dense list of files rows with path, language and status.
- @return boolean True when another page may follow.

local same_row(left, right)

Report whether two database rows have the same keys and values.

- @param left table Expected row.
- @param right table|nil Current row, if it exists.
- @return boolean True when both rows have identical fields.

M.check_generation(tx, meta, files)

Reject a stale write plan after the transaction has acquired the writer lock.

- @param tx table Transaction handle.
- @param meta table Meta keys read before scanning.
- @param files table Files rows read before scanning.

M.transaction(fn)

Run one explicit transaction over the private database.

- @param fn function Callback that receives the transaction handle.
- @return unknown Callback result after a successful commit.

M.clear_generation(tx)

Delete every indexed row inside the generation transaction.

- @param tx table Transaction handle.

M.delete_path(tx, path)

Delete one path from the records and files tables.

- @param tx table Transaction handle.
- @param path string Workspace path of the file.

M.replace_records(tx, path, language, status, rows)

Delete the records of one path and insert its new rows in batches.

- @param tx table Transaction handle.
- @param path string Workspace path of the file.
- @param language string Analyzer language name of the file.
- @param status string File status: complete or partial.
- @param rows table[] Normalized analyzer rows.

M.replace_file(tx, fields)

Upsert one files table row.

- @param tx table Transaction handle.
- @param fields table Dense list of the nine files column values.

M.skip_file(tx, path, file)

Store one skipped file: drop its records and write a skipped files row.

- @param tx table Transaction handle.
- @param path string Workspace path of the file.
- @param file table Changed file entry with size, mtime, sha and language.

M.publish(tx, counts, version)

Publish ready metadata inside the generation transaction.

- @param tx table Transaction handle.
- @param counts table Counters with files, records and partial fields.
- @param version string Provider version stored in the meta table.

M.search_records(q, limit)

Select records whose name contains the query, case-insensitive.

- @param q string Non-empty query text.
- @param limit integer Maximum number of records.
- @return table[] Dense list of record rows.

M.sym_exact(q, limit)

Select records whose name equals the query exactly.

- @param q string Non-empty query text.
- @param limit integer Maximum number of records.
- @return table[] Dense list of record rows.

M.sym_contains(q, limit)

Select records whose name contains the query as a substring.

- @param q string Non-empty query text.
- @param limit integer Maximum number of records.
- @return table[] Dense list of record rows.

M.file_records(q, limit)

Select records whose path contains the query, case-insensitive.

- @param q string Non-empty query text.
- @param limit integer Maximum number of records.
- @return table[] Dense list of record rows.

M.export_records(limit)

Select one page of all records in export order.

- @param limit integer Maximum number of records.
- @return table[] Dense list of record rows.
