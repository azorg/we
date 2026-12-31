-- File: "main.lua"

-- Workspace index provider extension for documentation.
-- The provider owns the analyzer for Markdown, TXT and man pages, scans the
-- workspace through the restricted we.index.workspace broker, stores files and
-- records in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows are
-- validated before they are written and every DB statement uses positional
-- parameters.
-- Permissions: index.

---Embedded documentation analyzer descriptor owned by this extension.
---@type table
local analyzer = (function()
-- File: "idx-docs.lua"

--Maximum rows accepted from one analyzer call.
--@type integer
local max_rows = 220000

--Maximum title length in characters.
--@type integer
local max_title = 120

--Maximum Markdown heading level.
--@type integer
local max_level = 6

--Trim leading and trailing whitespace of one line.
--@param text string Text to trim.
--@return string Trimmed text.
local function trim(text)
  return (string.gsub(string.gsub(text, "^%s+", ""), "%s+$", ""))
end

--Truncate text to at most limit UTF-8 characters.
--@param text string Text to truncate.
--@param limit integer Maximum number of characters.
--@return string Truncated text.
local function truncate(text, limit)
  if #text <= limit then
    return text
  end
  local cut, count = 0, 0
  while cut < #text and count < limit do
    local b = string.byte(text, cut + 1)
    local size = 1
    if b >= 240 then
      size = 4
    elseif b >= 224 then
      size = 3
    elseif b >= 192 then
      size = 2
    end
    cut = cut + size
    count = count + 1
  end
  if cut > #text then
    cut = #text
  end
  return string.sub(text, 1, cut)
end

--Return the final path segment of a workspace path.
--@param path string Slash-separated workspace path.
--@return string Final path segment, or an empty string.
local function basename(path)
  if type(path) ~= "string" then
    return ""
  end
  return string.match(path, "([^/]+)$") or path
end

--Split file content into lines, dropping LF and CRLF line endings.
--@param content string File content to split.
--@return string[] Dense list of lines without terminators.
local function split_lines(content)
  local lines = {}
  if type(content) ~= "string" or content == "" then
    return lines
  end
  local pos, len = 1, #content
  while pos <= len do
    local nl = string.find(content, "\n", pos, true)
    local stop = nl and nl - 1 or len
    local line = string.sub(content, pos, stop)
    if string.byte(line, #line) == 13 then
      line = string.sub(line, 1, #line - 1)
    end
    lines[#lines + 1] = line
    if nl == nil then
      break
    end
    pos = nl + 1
  end
  return lines
end

--Count the lines of file content without allocating the line list.
--@param content string File content to measure.
--@return integer Number of lines; an empty file has zero lines.
local function count_lines(content)
  if type(content) ~= "string" or content == "" then
    return 0
  end
  local lines, pos = 0, 1
  while true do
    local nl = string.find(content, "\n", pos, true)
    if nl == nil then
      return lines + 1
    end
    lines = lines + 1
    pos = nl + 1
    if pos > #content then
      return lines
    end
  end
end

--Parse one code fence line into its fence character and run length.
--@param line string Source line to inspect.
--@return string|nil Fence character when the line opens a fence.
--@return integer|nil Fence run length.
local function fence_open(line)
  local spaces = string.match(line, "^( *)")
  if #spaces > 3 then
    return nil
  end
  local rest = string.sub(line, #spaces + 1)
  local ch = string.sub(rest, 1, 1)
  if ch ~= "`" and ch ~= "~" then
    return nil
  end
  local i = 1
  while string.sub(rest, i, i) == ch do
    i = i + 1
  end
  local run = i - 1
  if run < 3 then
    return nil
  end
  -- CommonMark: the info string of a backtick fence must not contain backticks,
  -- so a line with backticks in its info string is inline text, not a fence opener.
  if ch == "`" and string.find(rest, "`", i, true) ~= nil then
    return nil
  end
  return ch, run
end

--Report whether a line closes a fence of one character and minimum length.
--@param line string Source line to inspect.
--@param ch string Fence character of the open fence.
--@param run integer Minimum run length of the open fence.
--@return boolean True when the line closes the fence.
local function fence_close(line, ch, run)
  local spaces = string.match(line, "^( *)")
  if #spaces > 3 then
    return false
  end
  local rest = string.sub(line, #spaces + 1)
  local i = 1
  while string.sub(rest, i, i) == ch do
    i = i + 1
  end
  if i - 1 < run then
    return false
  end
  return trim(string.sub(rest, i)) == ""
end

--Parse one ATX heading line into level and title.
--@param line string Source line to inspect.
--@return integer|nil Heading level when the line is an ATX heading.
--@return string|nil Heading title.
local function atx_heading(line)
  local spaces = string.match(line, "^( *)")
  if #spaces > 3 then
    return nil
  end
  local rest = string.sub(line, #spaces + 1)
  local hashes = string.match(rest, "^#+")
  if hashes == nil or #hashes > max_level then
    return nil
  end
  local after = string.sub(rest, #hashes + 1)
  if after ~= "" and not string.match(after, "^[ \t]") then
    return nil
  end
  local title = trim(after)
  if title == "" then
    return nil
  end
  local tail = string.match(title, "#+$")
  if tail ~= nil then
    local before = string.sub(title, 1, #title - #tail)
    if before == "" then
      return nil
    end
    if string.match(before, "[ \t]$") then
      title = trim(before)
    end
  end
  if title == "" then
    return nil
  end
  return #hashes, truncate(title, max_title)
end

--Report the heading level of a setext underline line.
--@param line string Source line to inspect.
--@return integer|nil Heading level (1 for =, 2 for -) or nil.
local function setext_level(line)
  local text = trim(line)
  if #text < 3 then
    return nil
  end
  local ch = string.sub(text, 1, 1)
  if ch ~= "=" and ch ~= "-" then
    return nil
  end
  for i = 2, #text do
    if string.sub(text, i, i) ~= ch then
      return nil
    end
  end
  if ch == "=" then
    return 1
  end
  return 2
end

--Extract document and section rows from Markdown source.
--@param src string Markdown source text.
--@param path string Workspace path used for the title fallback.
--@return string Analysis status: complete or partial.
--@return table[] Dense list of document and section rows.
local function parse_markdown(src, path)
  local lines = split_lines(src)
  local total = #lines
  local headings = {}
  local in_fence, fence_char, fence_run = false, nil, 0
  local i = 1
  while i <= total do
    local line = lines[i]
    if in_fence then
      if fence_close(line, fence_char, fence_run) then
        in_fence = false
      end
      i = i + 1
    else
      local ch, run = fence_open(line)
      if ch ~= nil then
        in_fence, fence_char, fence_run = true, ch, run
        i = i + 1
      else
        local level, title = atx_heading(line)
        if level ~= nil then
          headings[#headings + 1] = {line = i, level = level, title = title}
          i = i + 1
        elseif i < total and trim(line) ~= "" and setext_level(lines[i + 1]) ~= nil then
          local slevel = setext_level(lines[i + 1])
          headings[#headings + 1] = {line = i, level = slevel, title = truncate(trim(line), max_title)}
          i = i + 2
        else
          i = i + 1
        end
      end
    end
  end
  local status = in_fence and "partial" or "complete"
  local sections = {}
  local stack = {}
  for idx, heading in ipairs(headings) do
    while #stack > 0 and headings[stack[#stack]].level >= heading.level do
      local top = table.remove(stack)
      local finish = heading.line - 1
      if finish < headings[top].line then
        finish = headings[top].line
      end
      sections[top]["end"] = finish
    end
    sections[idx] = {kind = "section", name = heading.title, start = heading.line, level = heading.level}
    stack[#stack + 1] = idx
  end
  for _, top in ipairs(stack) do
    local finish = total
    if finish < sections[top].start then
      finish = sections[top].start
    end
    sections[top]["end"] = finish
  end
  local title = headings[1] and headings[1].title or ""
  if title == "" then
    title = truncate(basename(path), max_title)
  end
  if title == "" then
    title = "untitled"
  end
  local finish = total > 0 and total or 1
  local rows = {{kind = "doc", name = title, start = 1, ["end"] = finish, level = 0}}
  for _, section in ipairs(sections) do
    rows[#rows + 1] = section
  end
  if #rows > max_rows then
    error("row limit")
  end
  return status, rows
end

--Extract the single document row of TXT and man source.
--@param src string Source text.
--@param path string Workspace path used for the title fallback.
--@return string Analysis status: always complete.
--@return table[] Dense list with one document row.
local function parse_text(src, path)
  local lines = split_lines(src)
  local total = #lines
  local title = ""
  for _, line in ipairs(lines) do
    local text = trim(line)
    if text ~= "" then
      title = truncate(text, max_title)
      break
    end
  end
  if title == "" then
    title = truncate(basename(path), max_title)
  end
  if title == "" then
    title = "untitled"
  end
  local finish = total > 0 and total or 1
  return "complete", {{kind = "doc", name = title, start = 1, ["end"] = finish, level = 0}}
end

--Dispatch source text to the analyzer of one language.
--@param language string Analyzer language name.
--@param src string Source text to analyze.
--@param max integer Maximum number of rows.
--@param path string Workspace path used for the title fallback.
--@return string Analysis status: complete or partial.
--@return table[] Dense list of document and section rows.
local function analyze(language, src, max, path)
  if type(src) ~= "string" then
    error("source must be a string")
  end
  local limit = tonumber(max) or max_rows
  local status, rows
  if language == "markdown" then
    status, rows = parse_markdown(src, path)
  elseif language == "txt" or language == "man" then
    status, rows = parse_text(src, path)
  else
    error("unsupported index language")
  end
  if #rows > limit then
    error("row limit")
  end
  return status, rows
end

return {
  contract = 1,
  id = "docs",
  version = 2,
  languages = {
    markdown = { extensions = { "md" }, kinds = { "doc", "section" } },
    txt = { extensions = { "txt" }, kinds = { "doc" } },
    man = { extensions = { "1", "3", "5", "7", "8" }, kinds = { "doc" } },
  },
  analyze = analyze,
  parse_markdown = parse_markdown,
  parse_text = parse_text,
  split_lines = split_lines,
  count_lines = count_lines,
}

-- EOF: "idx-docs.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "docs"

---Index provider contract version implemented by this extension.
---@type integer
local CONTRACT = 1

---Maximum rows accepted from one analyzer call (matches the host limit).
---@type integer
local MAX_ROWS = 220000

---Provider version derived from the analyzer descriptor.
---@type string
local VERSION = tostring(analyzer.version)

---Number of paths passed to one workspace fingerprint call.
---@type integer
local SCAN_BATCH = 256

---Number of changed files written inside one transaction.
---@type integer
local FILE_BATCH = 40

---Number of records inserted by one multi-row INSERT statement.
---@type integer
local INSERT_ROWS = 12

---Page size of files table scans (the host query row cap).
---@type integer
local PAGE_ROWS = 5000

---Host error fragments that make one workspace file skippable.
---@type string[]
local SKIP_MARKERS = {
  "binary file denied",
  "file too large",
  "file not found",
  "path denied",
  "symlink not allowed",
}

---Multi-row record insert statement prefix (eight data columns per row).
---@type string
local RECORD_INSERT = 'INSERT INTO records(path, start, "end", kind, name, level, language, status) VALUES '

---Upsert statement of one files table row.
---@type string
local FILE_REPLACE = "INSERT OR REPLACE INTO files(path, size, mtime, sha, language, lines, status, records) VALUES(?,?,?,?,?,?,?,?)"

---Upsert statement of one meta key.
---@type string
local META_REPLACE = "INSERT OR REPLACE INTO meta(key, value) VALUES(?, ?)"

---Record column list shared by every structured query.
---@type string
local RECORD_COLUMNS = 'path, start, "end", kind, name, language'

---Map of lowercase file extension to analyzer language name.
---@type table<string, string>
local EXT_LANGUAGE = {}

---Sorted list of file extensions the provider indexes.
---@type string[]
local EXTENSIONS = {}

-- Derive the extension map from the analyzer descriptor so the extension and
-- the analyzer can never disagree about the owned formats.
do
  local languages = {}
  for language in pairs(analyzer.languages) do
    languages[#languages + 1] = language
  end
  table.sort(languages)
  for _, language in ipairs(languages) do
    local spec = analyzer.languages[language]
    local extensions = {}
    for _, ext in ipairs(spec.extensions or {}) do
      extensions[#extensions + 1] = ext
    end
    table.sort(extensions)
    for _, ext in ipairs(extensions) do
      if EXT_LANGUAGE[ext] == nil then
        EXT_LANGUAGE[ext] = language
        EXTENSIONS[#EXTENSIONS + 1] = ext
      end
    end
  end
  table.sort(EXTENSIONS)
end

---Resolve the analyzer language of one workspace path by its extension.
---@param path string Slash-separated workspace path.
---@return string|nil Language name declared by the analyzer, or nil.
local function classify(path)
  if type(path) ~= "string" then
    return nil
  end
  local name = string.match(path, "([^/]+)$") or path
  local ext = string.match(name, "%.([^.]+)$")
  if ext == nil then
    return nil
  end
  return EXT_LANGUAGE[string.lower(ext)]
end

---Report whether a host error message describes one skippable file.
---@param message unknown Error value captured by pcall.
---@return boolean True when the file should be marked skipped.
local function skippable(message)
  if type(message) ~= "string" then
    message = tostring(message)
  end
  for _, marker in ipairs(SKIP_MARKERS) do
    if string.find(message, marker, 1, true) then
      return true
    end
  end
  return false
end

---Cached handle of the private index database for this runtime.
---@type table|nil
local db_handle = nil

---Return the cached private index database handle.
---@return table Host database handle bound to this provider and root.
local function open_db()
  if db_handle == nil then
    db_handle = we.index.db.open()
  end
  return db_handle
end

---Report whether the private index schema tables exist.
---@param db table Private index database handle.
---@return boolean True when the meta table is present.
local function schema_ready(db)
  local rows = db:query("SELECT name FROM sqlite_master WHERE type = 'table' AND name = 'meta'", {}, 1)
  return rows[1] ~= nil
end

---Create the private index schema when it is absent.
---@param db table Private index database handle.
local function ensure_schema(db)
  if schema_ready(db) then
    return
  end
  db:exec("CREATE TABLE IF NOT EXISTS meta(key TEXT PRIMARY KEY, value TEXT)", {})
  db:exec("CREATE TABLE IF NOT EXISTS files(path TEXT PRIMARY KEY, size INTEGER, mtime INTEGER, sha TEXT, language TEXT, lines INTEGER, status TEXT, records INTEGER)", {})
  db:exec('CREATE TABLE IF NOT EXISTS records(id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT, start INTEGER, "end" INTEGER, kind TEXT, name TEXT, level INTEGER, language TEXT, status TEXT)', {})
  db:exec("CREATE INDEX IF NOT EXISTS records_name ON records(name)", {})
  db:exec("CREATE INDEX IF NOT EXISTS records_path ON records(path)", {})
end

---Read all meta keys of the private index database.
---@param db table Private index database handle.
---@return table<string, unknown> Map of meta key to stored value.
local function read_meta(db)
  local meta = {}
  local rows = db:query("SELECT key, value FROM meta", {}, 100)
  for _, row in ipairs(rows) do
    meta[row.key] = row.value
  end
  return meta
end

---Count the rows of one FROM clause of the private index database.
---@param db table Private index database handle.
---@param clause string Trusted constant FROM clause.
---@return integer Number of matching rows.
local function count_rows(db, clause)
  local rows = db:query("SELECT COUNT(*) AS n FROM " .. clause, {}, 1)
  local value = rows[1] and rows[1].n
  return tonumber(value) or 0
end

---Return the files, records and partial file counters of the database.
---@param db table Private index database handle.
---@return table Counters with files, records and partial fields.
local function summary(db)
  return {
    files = count_rows(db, "files"),
    records = count_rows(db, "records"),
    partial = count_rows(db, "files WHERE status = 'partial'"),
  }
end

---Load every files table row, paging by path to respect the query cap.
---@param db table Private index database handle.
---@return table<string, table> Map of path to files row.
local function load_db_files(db)
  local files = {}
  local last = ""
  while true do
    local rows = db:query("SELECT path, size, mtime, sha, language, status FROM files WHERE path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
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

---Scan the workspace for the extensions owned by this provider.
---@return table[] Dense list of file entries with path, size and mtime.
local function scan_workspace()
  local reply = we.index.workspace.scan({extensions = EXTENSIONS})
  local files = {}
  for i, row in ipairs(reply.files or {}) do
    files[i] = {path = row.path, size = row.size, mtime = row.mtime}
  end
  return files
end

---Fingerprint every scanned file in batches of SCAN_BATCH.
---Files the broker refuses to read (binary, missing, denied) keep their scan
---size and mtime with an empty digest; other host errors propagate.
---@param scan table[] Dense list of scanned file entries.
---@return table<string, table> Map of path to fingerprint fields.
local function fingerprint_paths(scan)
  local prints = {}
  local i = 1
  while i <= #scan do
    local last = math.min(i + SCAN_BATCH - 1, #scan)
    local paths = {}
    for k = i, last do
      paths[#paths + 1] = scan[k].path
    end
    local ok, reply = pcall(we.index.workspace.fingerprint, paths)
    if ok then
      for _, row in ipairs(reply.files or {}) do
        prints[row.path] = {sha = row.sha256, size = row.size, mtime = row.mtime}
      end
    else
      local message = tostring(reply)
      if not skippable(message) then
        error(message, 0)
      end
      for k = i, last do
        local entry = scan[k]
        local ok_one, one = pcall(we.index.workspace.fingerprint, {entry.path})
        if ok_one and one.files and one.files[1] then
          local row = one.files[1]
          prints[entry.path] = {sha = row.sha256, size = row.size, mtime = row.mtime}
        else
          if not ok_one and not skippable(tostring(one)) then
            error(tostring(one), 0)
          end
          prints[entry.path] = {sha = "", size = entry.size, mtime = entry.mtime}
        end
      end
    end
    i = last + 1
  end
  return prints
end

---Compute the changed and removed files between the scan and the database.
---@param scan table[] Dense list of scanned file entries.
---@param prints table<string, table> Map of path to fingerprint fields.
---@param dbfiles table<string, table> Map of path to files row.
---@param full boolean True to treat every scanned file as changed.
---@return table[] Changed file entries.
---@return string[] Sorted removed paths.
local function diff_files(scan, prints, dbfiles, full)
  local changed, seen = {}, {}
  for _, entry in ipairs(scan) do
    seen[entry.path] = true
    local print = prints[entry.path] or {sha = "", size = entry.size, mtime = entry.mtime}
    local language = classify(entry.path)
    if language == nil then
      error("unsupported index file extension", 0)
    end
    local row = dbfiles[entry.path]
    if full or row == nil
      or tostring(row.size) ~= tostring(print.size)
      or tostring(row.mtime) ~= tostring(print.mtime)
      or tostring(row.sha) ~= tostring(print.sha)
      or tostring(row.language) ~= language then
      changed[#changed + 1] = {
        path = entry.path,
        language = language,
        size = print.size,
        mtime = print.mtime,
        sha = print.sha,
      }
    end
  end
  local removed = {}
  if not full then
    for path in pairs(dbfiles) do
      if not seen[path] then
        removed[#removed + 1] = path
      end
    end
    table.sort(removed)
  end
  return changed, removed
end

---Report whether the database files rows match the current scan exactly.
---@param scan table[] Dense list of scanned file entries.
---@param prints table<string, table> Map of path to fingerprint fields.
---@param dbfiles table<string, table> Map of path to files row.
---@return boolean True when files, digests, sizes, times and languages match.
local function files_fresh(scan, prints, dbfiles)
  local count = 0
  for _ in pairs(dbfiles) do
    count = count + 1
  end
  if count ~= #scan then
    return false
  end
  for _, entry in ipairs(scan) do
    local row = dbfiles[entry.path]
    local print = prints[entry.path]
    if row == nil or print == nil then
      return false
    end
    if tostring(row.size) ~= tostring(print.size)
      or tostring(row.mtime) ~= tostring(print.mtime)
      or tostring(row.sha) ~= tostring(print.sha)
      or tostring(row.language) ~= classify(entry.path) then
      return false
    end
  end
  return true
end

---Validate and normalize analyzer rows before they reach the database.
---@param rows table[] Rows returned by analyzer.analyze.
---@return table[] Normalized rows with kind, name, start, finish and level.
local function normalize_rows(rows)
  if type(rows) ~= "table" then
    error("analyzer returned no rows", 0)
  end
  local count = #rows
  if count > MAX_ROWS then
    error("analyzer exceeded the row limit", 0)
  end
  local out = {}
  for i = 1, count do
    local row = rows[i]
    if type(row) ~= "table" then
      error("analyzer returned an invalid row", 0)
    end
    local kind = row.kind
    local name = row.name
    local first = row.start
    local last = row["end"]
    local level = row.level
    if type(kind) ~= "string" or kind == ""
      or type(name) ~= "string" or name == ""
      or type(first) ~= "number" or type(last) ~= "number"
      or first < 1 or last < first
      or first ~= math.floor(first) or last ~= math.floor(last) then
      error("analyzer returned an invalid row", 0)
    end
    if type(level) ~= "number" or level < 0 or level ~= math.floor(level) then
      error("analyzer returned an invalid row", 0)
    end
    if kind == "section" and (level < 1 or level > 6) then
      error("analyzer returned an invalid row", 0)
    end
    out[i] = {kind = kind, name = name, start = first, finish = last, level = level}
  end
  return out
end

---Delete the records of one path and insert its new rows in batches.
---@param tx table Transaction handle of the private index database.
---@param path string Workspace path of the file.
---@param language string Analyzer language name of the file.
---@param status string File status: complete or partial.
---@param rows table[] Normalized analyzer rows.
local function insert_records(tx, path, language, status, rows)
  tx:exec("DELETE FROM records WHERE path = ?", {path})
  local count = #rows
  local i = 1
  while i <= count do
    local last = math.min(i + INSERT_ROWS - 1, count)
    local parts, params = {}, {}
    for k = i, last do
      local row = rows[k]
      parts[#parts + 1] = "(?,?,?,?,?,?,?,?)"
      params[#params + 1] = path
      params[#params + 1] = row.start
      params[#params + 1] = row.finish
      params[#params + 1] = row.kind
      params[#params + 1] = row.name
      params[#params + 1] = row.level
      params[#params + 1] = language
      params[#params + 1] = status
    end
    tx:exec(RECORD_INSERT .. table.concat(parts, ","), params)
    i = last + 1
  end
end

---Analyze and store one changed file inside the open transaction.
---@param tx table Transaction handle of the private index database.
---@param file table Changed file entry with path, language, size, mtime, sha.
local function index_file(tx, file)
  local path = file.path
  local ok, content = pcall(we.index.workspace.read, path)
  if not ok then
    local message = tostring(content)
    if not skippable(message) then
      error(message, 0)
    end
    tx:exec("DELETE FROM records WHERE path = ?", {path})
    tx:exec(FILE_REPLACE, {path, file.size, file.mtime, file.sha, file.language, 0, "skipped", 0})
    return
  end
  local status, rows = analyzer.analyze(file.language, content, MAX_ROWS, path)
  if status ~= "complete" and status ~= "partial" then
    error("analyzer returned an unknown status", 0)
  end
  local normalized = normalize_rows(rows)
  insert_records(tx, path, file.language, status, normalized)
  tx:exec(FILE_REPLACE, {
    path, file.size, file.mtime, file.sha, file.language,
    analyzer.count_lines(content), status, #normalized,
  })
end

---Recompute the counters and publish a ready generation in one transaction.
---@param db table Private index database handle.
---@return table Counters with files, records and partial fields.
local function publish(db)
  local counts = summary(db)
  db:transaction(function(tx)
    tx:exec(META_REPLACE, {"schema", "1"})
    tx:exec(META_REPLACE, {"version", VERSION})
    tx:exec(META_REPLACE, {"files", tostring(counts.files)})
    tx:exec(META_REPLACE, {"records", tostring(counts.records)})
    tx:exec(META_REPLACE, {"partial", tostring(counts.partial)})
    tx:exec(META_REPLACE, {"state", "ready"})
  end)
  return counts
end

---Synchronize the private index database with the workspace.
---Any error leaves meta state at building so the next call rebuilds fully.
---@param db table Private index database handle.
---@return table Counters with files, records and partial fields.
local function sync_index(db)
  ensure_schema(db)
  local meta = read_meta(db)
  local scan = scan_workspace()
  local prints = fingerprint_paths(scan)
  local dbfiles = load_db_files(db)
  local full = tostring(meta.state) ~= "ready" or tostring(meta.version) ~= VERSION
  local changed, removed = diff_files(scan, prints, dbfiles, full)
  if not full and #changed == 0 and #removed == 0 then
    return summary(db)
  end
  db:exec(META_REPLACE, {"state", "building"})
  if full then
    db:transaction(function(tx)
      tx:exec("DELETE FROM records", {})
      tx:exec("DELETE FROM files", {})
    end)
  end
  local i = 1
  while i <= #changed do
    local last = math.min(i + FILE_BATCH - 1, #changed)
    local batch = {}
    for k = i, last do
      batch[#batch + 1] = changed[k]
    end
    db:transaction(function(tx)
      for _, file in ipairs(batch) do
        index_file(tx, file)
      end
    end)
    i = last + 1
  end
  if #removed > 0 then
    db:transaction(function(tx)
      for _, path in ipairs(removed) do
        tx:exec("DELETE FROM records WHERE path = ?", {path})
        tx:exec("DELETE FROM files WHERE path = ?", {path})
      end
    end)
  end
  return publish(db)
end

---Convert queried record rows to the provider wire record table.
---@param rows table[] Rows selected from the records table.
---@return table[] Dense list of wire records.
local function to_records(rows)
  local out = {}
  for i, row in ipairs(rows) do
    out[i] = {
      path = row.path,
      start = row.start,
      ["end"] = row["end"],
      kind = row.kind,
      name = row.name,
      language = row.language,
    }
  end
  return out
end

---Convert document rows to the provider document wire records.
---@param rows table[] Document rows selected from the records table.
---@return table[] Dense list of wire document records.
local function to_docs(rows)
  local out = {}
  for i, row in ipairs(rows) do
    out[i] = {
      path = row.path,
      start = 1,
      ["end"] = row["end"],
      kind = "doc",
      name = row.name,
      language = row.language,
    }
  end
  return out
end

---Run one record query with an inlined limit and positional parameters.
---@param db table Private index database handle.
---@param sql string Trusted SQL text whose limit is already inlined.
---@param params table Dense list of positional parameters.
---@param limit integer Maximum number of records to return.
---@return table[] Dense list of wire records.
local function select_records(db, sql, params, limit)
  return to_records(db:query(sql, params, limit))
end

---Select document records filtered by path or title substring.
---@param db table Private index database handle.
---@param q string Filter text; empty selects every document.
---@param limit integer Maximum number of records to return.
---@return table[] Dense list of wire document records.
local function docs_records(db, q, limit)
  if q == "" then
    return to_docs(db:query(
      "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE kind = 'doc' ORDER BY path, start, id LIMIT " .. tostring(limit),
      {}, limit))
  end
  return to_docs(db:query(
    "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE kind = 'doc' AND (instr(lower(path), lower(?)) > 0 OR instr(lower(name), lower(?)) > 0) ORDER BY path, start, id LIMIT " .. tostring(limit),
    {q, q}, limit))
end

---Collect literal reference lines of one query over indexed files.
---@param db table Private index database handle.
---@param q string Literal text to search for on each line.
---@param limit integer Maximum number of reference records.
---@return table[] Dense list of refs wire records.
local function refs_records(db, q, limit)
  local out = {}
  if q == "" or limit < 1 then
    return out
  end
  local last = ""
  while #out < limit do
    local rows = db:query("SELECT path, language, status FROM files WHERE path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
    if #rows == 0 then
      break
    end
    for _, row in ipairs(rows) do
      last = row.path
      if row.status ~= "skipped" and #out < limit then
        local ok, content = pcall(we.index.workspace.read, row.path)
        if ok then
          local lines = analyzer.split_lines(content)
          for no, line in ipairs(lines) do
            if string.find(line, q, 1, true) then
              out[#out + 1] = {
                path = row.path,
                line = no,
                start = no,
                ["end"] = no,
                kind = "ref",
                name = q,
                language = row.language,
              }
              if #out >= limit then
                break
              end
            end
          end
        elseif not skippable(tostring(content)) then
          error(tostring(content), 0)
        end
      end
    end
    if #rows < PAGE_ROWS then
      break
    end
  end
  return out
end

---Operation build: synchronize the index and report its counters.
---@param req table Operation parameters from the host.
---@return table Build reply with status, files, records and db-bytes.
local function build(req)
  local _ = req
  local db = open_db()
  local counts = sync_index(db)
  return {
    status = counts.partial > 0 and "partial" or "complete",
    files = counts.files,
    records = counts.records,
    ["db-bytes"] = we.index.db.size(),
    warnings = {},
  }
end

---Operation query: synchronize on demand and answer one structural action.
---Export returns up to limit records ordered by path, start, id with truncated when more exist.
---@param req table Operation parameters with action, query and limit.
---@return table Query reply with status, records and truncated.
local function query(req)
  if type(req) ~= "table" then
    req = {}
  end
  local action = req.action
  if type(action) ~= "string" or action == "" then
    action = "search"
  end
  local q = req.query
  if type(q) ~= "string" then
    q = tostring(q or "")
  end
  local limit = math.floor(tonumber(req.limit) or 200)
  if limit < 1 then
    limit = 1
  elseif limit > 500 then
    limit = 500
  end
  local db = open_db()
  local counts = sync_index(db)
  local status = counts.partial > 0 and "partial" or "complete"
  if action == "refs" then
    return {status = status, records = refs_records(db, q, limit), truncated = false}
  end
  local records = {}
  if action == "docs" then
    records = docs_records(db, q, limit)
  elseif action == "search" then
    if q ~= "" then
      records = select_records(db,
        "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE kind IN ('doc', 'section') AND instr(lower(name), lower(?)) > 0 ORDER BY path, start, id LIMIT " .. tostring(limit),
        {q}, limit)
    end
  elseif action == "file" then
    if q ~= "" then
      records = select_records(db,
        "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(lower(path), lower(?)) > 0 ORDER BY path, start, id LIMIT " .. tostring(limit),
        {q}, limit)
    end
  end
  if action == "export" then
    local rows = select_records(db,
      "SELECT " .. RECORD_COLUMNS .. " FROM records ORDER BY path, start, id LIMIT " .. tostring(limit + 1),
      {}, limit + 1)
    local truncated = false
    if #rows > limit then
      truncated = true
      rows[#rows] = nil
    end
    return {status = status, records = rows, truncated = truncated}
  end
  return {status = status, records = records, truncated = false}
end

---Operation status: report freshness and counters without writing.
---@param req table Operation parameters from the host.
---@return table Status reply with status, state, files, records, db-bytes and contract-version.
local function status(req)
  local _ = req
  local ok, reply = pcall(function()
    local db = open_db()
    if not schema_ready(db) then
      return {
        status = "complete",
        state = "missing",
        files = 0,
        records = 0,
        ["db-bytes"] = we.index.db.size(),
        ["contract-version"] = CONTRACT,
      }
    end
    local meta = read_meta(db)
    local counts = summary(db)
    local state = "missing"
    if tostring(meta.state) == "ready" and tostring(meta.version) == VERSION then
      state = "stale"
      local scan = scan_workspace()
      local prints = fingerprint_paths(scan)
      local dbfiles = load_db_files(db)
      if files_fresh(scan, prints, dbfiles) then
        state = "fresh"
      end
    end
    return {
      status = "complete",
      state = state,
      files = counts.files,
      records = counts.records,
      ["db-bytes"] = we.index.db.size(),
      ["contract-version"] = CONTRACT,
    }
  end)
  if not ok then
    return {status = "error", state = "error", message = tostring(reply)}
  end
  return reply
end

---Register the provider with the host when the index API is present.
---@return boolean True when the host accepted the provider declaration.
local function register_provider()
  if type(we) == "table" and type(we.index) == "table" and type(we.index.register) == "function" then
    we.index.register({
      id = PROVIDER_ID,
      contract = CONTRACT,
      build = build,
      query = query,
      status = status,
    })
    return true
  end
  return false
end

register_provider()

---Pure helpers exposed to the Lua unit tests.
---@type table<string, unknown>
_index_docs = {
  classify = classify,
  extensions = function()
    local copy = {}
    for i, ext in ipairs(EXTENSIONS) do
      copy[i] = ext
    end
    return copy
  end,
  split_lines = analyzer.split_lines,
  count_lines = analyzer.count_lines,
  skippable = skippable,
  normalize_rows = normalize_rows,
  analyze = analyzer.analyze,
  parse_markdown = analyzer.parse_markdown,
  parse_text = analyzer.parse_text,
  register_provider = register_provider,
  version = VERSION,
  max_rows = MAX_ROWS,
}

---Register hook: the extension registers no tools, commands or hooks.
---@return table Empty extension registration.
function register()
  return {tools = {}, hooks = {}}
end

-- EOF: "main.lua"
