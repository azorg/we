-- File: "store.lua"

---Private index database layer of the Go provider: schema creation, every SQL
---statement, transactions and paged queries. The extension keeps all SQL in
---this module; main.lua holds the business logic and calls these functions.
---@type table
local M = {}

---Number of records inserted by one multi-row INSERT statement.
---@type integer
local INSERT_ROWS = 12

---Page size of files table scans (the host query row cap).
---@type integer
local PAGE_ROWS = 5000

---Multi-row record insert statement prefix (nine columns per row).
---@type string
local RECORD_INSERT = 'INSERT INTO records(path, start, "end", line, kind, name, owner, language, status) VALUES '

---Upsert statement of one files table row.
---@type string
local FILE_REPLACE = "INSERT OR REPLACE INTO files(path, size, mtime, sha, language, lines, status, records, pkg) VALUES(?,?,?,?,?,?,?,?,?)"

---Upsert statement of one meta key.
---@type string
local META_REPLACE = "INSERT OR REPLACE INTO meta(key, value) VALUES(?, ?)"

---Record column list shared by every structured query.
---@type string
local RECORD_COLUMNS = 'path, start, "end", line, kind, name, owner, language'

---Cached handle of the private index database for this runtime.
---@type table|nil
local db_handle = nil

---Return the cached private index database handle.
---@return table Host database handle bound to this provider and root.
local function handle()
  if db_handle == nil then
    db_handle = we.index.db.open()
  end
  return db_handle
end

---Return the total size of the private database and its sidecar files.
---@return integer Total bytes accounted against the index quota.
function M.bytes()
  return we.index.db.size()
end

---Report whether the private index schema tables exist.
---@return boolean True when the meta table is present.
function M.schema_ready()
  local rows = handle():query("SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'meta'", {}, 1)
  return rows[1] ~= nil
end

---Create the private index schema when it is absent.
function M.ensure_schema()
  if M.schema_ready() then
    return
  end
  local db = handle()
  db:exec("CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT)", {})
  db:exec("CREATE TABLE IF NOT EXISTS files(path TEXT PRIMARY KEY, size INTEGER, mtime INTEGER, sha TEXT, language TEXT, lines INTEGER, status TEXT, records INTEGER, pkg TEXT)", {})
  db:exec('CREATE TABLE IF NOT EXISTS records(id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT, start INTEGER, "end" INTEGER, line INTEGER, kind TEXT, name TEXT, owner TEXT, language TEXT, status TEXT)', {})
  db:exec("CREATE INDEX IF NOT EXISTS records_name ON records(name)", {})
  db:exec("CREATE INDEX IF NOT EXISTS records_path ON records(path)", {})
end

---Read all meta keys of the private index database.
---@return table<string, unknown> Map of meta key to stored value.
function M.read_meta()
  local meta = {}
  local rows = handle():query("SELECT key, value FROM meta", {}, 100)
  for _, row in ipairs(rows) do
    meta[row.key] = row.value
  end
  return meta
end

---Count the rows of one trusted constant FROM clause.
---@param clause string Trusted constant FROM clause.
---@return integer Number of matching rows.
local function count_rows(clause)
  local rows = handle():query("SELECT COUNT(*) AS n FROM " .. clause, {}, 1)
  local value = rows[1] and rows[1].n
  return tonumber(value) or 0
end

---Return the files, records and partial file counters of the database.
---@return table Counters with files, records and partial fields.
function M.summary()
  return {
    files = count_rows("files"),
    records = count_rows("records"),
    partial = count_rows("files WHERE status = 'partial'"),
  }
end

---Load every files table row, paging by path to respect the query cap.
---@return table<string, table> Map of path to files row.
function M.load_files()
  local files = {}
  local last = ""
  while true do
    local rows = handle():query("SELECT path, size, mtime, sha, language, status FROM files WHERE path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
    for i, row in ipairs(rows) do
      files[row.path] = row
      if i == #rows then
        last = row.path
      end
    end
    if #rows < PAGE_ROWS then
      break
    end
  end
  return files
end

---Load every indexed path with its package name, paging by path.
---@return table[] Dense list of {path, pkg} rows.
function M.packages()
  local out = {}
  local last = ""
  while true do
    local page = handle():query("SELECT path, pkg FROM files WHERE status != 'skipped' AND path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
    for i, row in ipairs(page) do
      out[#out + 1] = {path = row.path, pkg = row.pkg}
      if i == #page then
        last = row.path
      end
    end
    if #page < PAGE_ROWS then
      break
    end
  end
  return out
end

---Select one page of indexed files for the literal reference scan.
---@param last string Last path of the previous page, empty for the first page.
---@return table[] Dense list of files rows with path, language and status.
---@return boolean True when another page may follow.
function M.refs_page(last)
  local rows = handle():query("SELECT path, language, status FROM files WHERE path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
  return rows, #rows >= PAGE_ROWS
end

---Write one meta key.
---@param key string Meta key.
---@param value string Meta value.
function M.set_meta(key, value)
  handle():exec(META_REPLACE, {key, value})
end

---Run one explicit transaction over the private database.
---@param fn function Callback that receives the transaction handle.
function M.transaction(fn)
  handle():transaction(fn)
end

---Delete every indexed row of one generation inside one transaction.
function M.clear_generation()
  handle():transaction(function(tx)
    tx:exec("DELETE FROM records", {})
    tx:exec("DELETE FROM files", {})
  end)
end

---Delete one path from the records and files tables.
---@param tx table Transaction handle.
---@param path string Workspace path of the file.
function M.delete_path(tx, path)
  tx:exec("DELETE FROM records WHERE path = ?", {path})
  tx:exec("DELETE FROM files WHERE path = ?", {path})
end

---Delete the records of one path and insert its new rows in batches.
---@param tx table Transaction handle.
---@param path string Workspace path of the file.
---@param language string Analyzer language name of the file.
---@param status string File status: complete or partial.
---@param rows table[] Normalized analyzer rows.
function M.replace_records(tx, path, language, status, rows)
  tx:exec("DELETE FROM records WHERE path = ?", {path})
  local count = #rows
  local i = 1
  while i <= count do
    local last = math.min(i + INSERT_ROWS - 1, count)
    local parts, params = {}, {}
    for k = i, last do
      local row = rows[k]
      parts[#parts + 1] = "(?,?,?,?,?,?,?,?,?)"
      params[#params + 1] = path
      params[#params + 1] = row.start
      params[#params + 1] = row.finish
      params[#params + 1] = row.start
      params[#params + 1] = row.kind
      params[#params + 1] = row.name
      params[#params + 1] = row.owner
      params[#params + 1] = language
      params[#params + 1] = status
    end
    tx:exec(RECORD_INSERT .. table.concat(parts, ","), params)
    i = last + 1
  end
end

---Upsert one files table row.
---@param tx table Transaction handle.
---@param fields table Dense list of the nine files column values.
function M.replace_file(tx, fields)
  tx:exec(FILE_REPLACE, fields)
end

---Store one skipped file: drop its records and write a skipped files row.
---@param tx table Transaction handle.
---@param path string Workspace path of the file.
---@param file table Changed file entry with size, mtime, sha and language.
function M.skip_file(tx, path, file)
  tx:exec("DELETE FROM records WHERE path = ?", {path})
  tx:exec(FILE_REPLACE, {path, file.size, file.mtime, file.sha, file.language, 0, "skipped", 0, ""})
end

---Publish a ready generation in one transaction.
---@param counts table Counters with files, records and partial fields.
---@param version string Provider version stored in the meta table.
function M.publish(counts, version)
  handle():transaction(function(tx)
    tx:exec(META_REPLACE, {"schema", "1"})
    tx:exec(META_REPLACE, {"version", version})
    tx:exec(META_REPLACE, {"files", tostring(counts.files)})
    tx:exec(META_REPLACE, {"records", tostring(counts.records)})
    tx:exec(META_REPLACE, {"partial", tostring(counts.partial)})
    tx:exec(META_REPLACE, {"state", "ready"})
  end)
end

---Select records whose name contains the query, case-insensitive.
---@param q string Non-empty query text.
---@param limit integer Maximum number of records.
---@return table[] Dense list of record rows.
function M.search_records(q, limit)
  return handle():query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(lower(name), lower(?)) > 0 ORDER BY path, start, id LIMIT " .. tostring(limit),
    {q}, limit)
end

---Select records whose name equals the query exactly.
---@param q string Non-empty query text.
---@param limit integer Maximum number of records.
---@return table[] Dense list of record rows.
function M.sym_exact(q, limit)
  return handle():query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE name = ? ORDER BY path, start LIMIT " .. tostring(limit),
    {q}, limit)
end

---Select records whose name contains the query as a substring.
---@param q string Non-empty query text.
---@param limit integer Maximum number of records.
---@return table[] Dense list of record rows.
function M.sym_contains(q, limit)
  return handle():query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(name, ?) > 0 ORDER BY path, start LIMIT " .. tostring(limit),
    {q}, limit)
end

---Select records whose path contains the query, case-insensitive.
---@param q string Non-empty query text.
---@param limit integer Maximum number of records.
---@return table[] Dense list of record rows.
function M.file_records(q, limit)
  return handle():query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(lower(path), lower(?)) > 0 ORDER BY path, start LIMIT " .. tostring(limit),
    {q}, limit)
end

---Select one page of all records in export order.
---@param limit integer Maximum number of records.
---@return table[] Dense list of record rows.
function M.export_records(limit)
  return handle():query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records ORDER BY path, start, id LIMIT " .. tostring(limit),
    {}, limit)
end

return M

-- EOF: "store.lua"
