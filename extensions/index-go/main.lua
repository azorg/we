-- File: "main.lua"

-- Reference workspace index provider extension for Go.
-- The provider embeds the Go analyzer, scans the workspace through the
-- restricted we.index.workspace broker, stores files and records in its
-- private we.index.db database and answers the index contract operations
-- build, query and status. Every host reply is untrusted: rows are validated
-- before they are written and every DB statement uses positional parameters.
-- Permissions: index.

---Embedded Go analyzer descriptor.
---@type table
local analyzer = (function()
-- File: "idx-go.lua"

local boundary = {
  ["func"] = true, ["type"] = true, ["var"] = true, ["const"] = true,
  ["package"] = true, ["import"] = true,
}

local record_kinds = { func = true, method = true, type = true, const = true, var = true }

-- Lex one Go source into tokens with line numbers. Comments and literals are
-- skipped; unterminated comments or literals mark the source partial.
local function lexer(src)
  local byte, sub = string.byte, string.sub
  local len = #src
  local pos, line = 1, 1
  local partial = false
  local tokens = {}

  local function emit(kind, text, ln)
    tokens[#tokens + 1] = { kind = kind, text = text, line = ln }
  end

  local function ident_start(b)
    return b == 95 or (b and b >= 65 and b <= 90) or (b and b >= 97 and b <= 122) or (b and b >= 128)
  end

  local function ident_part(b)
    return ident_start(b) or (b and b >= 48 and b <= 57)
  end

  if byte(src, 1) == 239 and byte(src, 2) == 187 and byte(src, 3) == 191 then
    pos = 4
  end

  while pos <= len do
    local b = byte(src, pos)
    if b == 10 then
      emit("nl", "\n", line)
      line = line + 1
      pos = pos + 1
    elseif b == 13 or b == 32 or b == 9 then
      pos = pos + 1
    elseif b == 47 and byte(src, pos + 1) == 47 then
      pos = pos + 2
      while pos <= len and byte(src, pos) ~= 10 do
        pos = pos + 1
      end
    elseif b == 47 and byte(src, pos + 1) == 42 then
      pos = pos + 2
      local closed = false
      while pos <= len do
        local c = byte(src, pos)
        if c == 42 and byte(src, pos + 1) == 47 then
          pos = pos + 2
          closed = true
          break
        elseif c == 10 then
          emit("nl", "\n", line)
          line = line + 1
          pos = pos + 1
        else
          pos = pos + 1
        end
      end
      if not closed then
        partial = true
      end
    elseif b == 34 then
      local start = pos
      pos = pos + 1
      local closed = false
      while pos <= len do
        local c = byte(src, pos)
        if c == 92 then
          if byte(src, pos + 1) == 10 then
            break
          end
          pos = pos + 2
        elseif c == 34 then
          pos = pos + 1
          closed = true
          break
        elseif c == 10 then
          break
        else
          pos = pos + 1
        end
      end
      if not closed then
        partial = true
      end
      emit("str", sub(src, start, pos - 1), line)
    elseif b == 96 then
      local start = pos
      local start_line = line
      pos = pos + 1
      local closed = false
      while pos <= len do
        local c = byte(src, pos)
        if c == 96 then
          pos = pos + 1
          closed = true
          break
        elseif c == 10 then
          line = line + 1
          pos = pos + 1
        else
          pos = pos + 1
        end
      end
      if not closed then
        partial = true
      end
      emit("str", sub(src, start, pos - 1), start_line)
    elseif b == 39 then
      local start = pos
      pos = pos + 1
      local closed = false
      while pos <= len do
        local c = byte(src, pos)
        if c == 92 then
          if byte(src, pos + 1) == 10 then
            break
          end
          pos = pos + 2
        elseif c == 39 then
          pos = pos + 1
          closed = true
          break
        elseif c == 10 then
          break
        else
          pos = pos + 1
        end
      end
      if not closed then
        partial = true
      end
      emit("rune", sub(src, start, pos - 1), line)
    elseif ident_start(b) then
      local start = pos
      pos = pos + 1
      while pos <= len and ident_part(byte(src, pos)) do
        pos = pos + 1
      end
      emit("id", sub(src, start, pos - 1), line)
    elseif b >= 48 and b <= 57 then
      local start = pos
      pos = pos + 1
      while pos <= len do
        local c = byte(src, pos)
        if (c >= 48 and c <= 57) or (c >= 65 and c <= 90)
          or (c >= 97 and c <= 122) or c == 95 or c == 46 then
          pos = pos + 1
        else
          break
        end
      end
      emit("num", sub(src, start, pos - 1), line)
    else
      emit("punc", sub(src, pos, pos), line)
      pos = pos + 1
    end
  end

  return tokens, partial
end

-- Scan top-level Go declarations. Returns the status, the rows and the
-- package name of the file.
local function parse_go(src, max_rows)
  if type(src) ~= "string" then
    src = ""
  end
  if type(max_rows) ~= "number" or max_rows < 1 then
    max_rows = 1
  end
  local tokens, partial = lexer(src)
  local n = #tokens
  local rows = {}
  local pkg = ""
  local file_last_line = 1
  for k = n, 1, -1 do
    if tokens[k].kind ~= "nl" then
      file_last_line = tokens[k].line
      break
    end
  end

  local function skip_nl(pos)
    while pos <= n and tokens[pos].kind == "nl" do
      pos = pos + 1
    end
    return pos
  end

  local function match_pair(pos, open, close)
    if pos > n or tokens[pos].text ~= open then
      return nil
    end
    local depth = 0
    for k = pos, n do
      local t = tokens[k]
      if t.kind ~= "nl" then
        if t.text == open then
          depth = depth + 1
        elseif t.text == close then
          depth = depth - 1
          if depth == 0 then
            return k
          end
        end
      end
    end
    return nil
  end

  local function emit(kind, name, owner, first, last)
    if not record_kinds[kind] or type(name) ~= "string" or name == "" or #name > 512 then
      return
    end
    if type(first) ~= "number" or first < 1 then
      first = 1
    end
    if type(last) ~= "number" or last < first then
      last = first
    end
    if #rows >= max_rows then
      error("row limit")
    end
    rows[#rows + 1] = { kind, name, owner or "", first, last }
  end

  local function receiver_name(a, b)
    local depth, owner = 0, ""
    for k = a, b do
      local t = tokens[k]
      if t.kind ~= "nl" then
        if t.text == "[" or t.text == "(" then
          depth = depth + 1
        elseif t.text == "]" or t.text == ")" then
          depth = depth - 1
        elseif t.kind == "id" and depth == 0 then
          owner = t.text
        end
      end
    end
    return owner
  end

  local function parse_func(pos)
    local start_line = tokens[pos].line
    local j = skip_nl(pos + 1)
    local kind, owner = "func", ""
    if j <= n and tokens[j].text == "(" then
      local close = match_pair(j, "(", ")")
      if not close then
        partial = true
        return n + 1
      end
      owner = receiver_name(j + 1, close - 1)
      kind = "method"
      j = skip_nl(close + 1)
    end
    if j > n or tokens[j].kind ~= "id" or boundary[tokens[j].text] then
      return j
    end
    local name = tokens[j].text
    j = j + 1
    local pdepth, bdepth = 0, 0
    local last_line = start_line
    local prev = tokens[j - 1]
    local finish = nil
    while j <= n do
      local t = tokens[j]
      if t.kind == "nl" then
        local k = skip_nl(j)
        if pdepth == 0 and bdepth == 0 then
          if k > n then
            j = k
            break
          end
          local nxt = tokens[k]
          if nxt.kind == "id" and boundary[nxt.text] then
            j = k
            break
          end
        end
        j = j + 1
      elseif t.text == "(" then
        pdepth = pdepth + 1
        last_line = t.line
        prev = t
        j = j + 1
      elseif t.text == ")" then
        if pdepth == 0 then
          break
        end
        pdepth = pdepth - 1
        last_line = t.line
        prev = t
        j = j + 1
      elseif t.text == "[" then
        bdepth = bdepth + 1
        last_line = t.line
        prev = t
        j = j + 1
      elseif t.text == "]" then
        if bdepth == 0 then
          break
        end
        bdepth = bdepth - 1
        last_line = t.line
        prev = t
        j = j + 1
      elseif pdepth == 0 and bdepth == 0 and t.text == "{" then
        if prev and prev.kind == "id" and (prev.text == "struct" or prev.text == "interface") then
          local close = match_pair(j, "{", "}")
          if not close then
            partial = true
            finish = file_last_line
            j = n + 1
            break
          end
          last_line = tokens[close].line
          prev = tokens[close]
          j = close + 1
        else
          local close = match_pair(j, "{", "}")
          if close then
            finish = tokens[close].line
            j = close + 1
          else
            partial = true
            finish = file_last_line
            j = n + 1
          end
          break
        end
      elseif pdepth == 0 and bdepth == 0 and t.text == ";" then
        break
      else
        last_line = t.line
        prev = t
        j = j + 1
      end
    end
    if pdepth > 0 or bdepth > 0 then
      partial = true
    end
    if finish == nil then
      finish = last_line
    end
    if finish < start_line then
      finish = start_line
    end
    emit(kind, name, owner, start_line, finish)
    return j
  end

  local function parse_type_spec(start_pos, limit, record_line)
    local name = tokens[start_pos].text
    local end_line = record_line
    local pdepth, bdepth = 0, 0
    local j = start_pos + 1
    while j <= n and j < limit do
      local t = tokens[j]
      if t.kind == "nl" then
        if pdepth == 0 and bdepth == 0 then
          break
        end
        j = j + 1
      elseif t.text == "(" then
        pdepth = pdepth + 1
        j = j + 1
      elseif t.text == ")" then
        if pdepth == 0 then
          break
        end
        pdepth = pdepth - 1
        j = j + 1
      elseif t.text == "[" then
        bdepth = bdepth + 1
        j = j + 1
      elseif t.text == "]" then
        if bdepth == 0 then
          break
        end
        bdepth = bdepth - 1
        j = j + 1
      elseif t.text == "{" then
        local close = match_pair(j, "{", "}")
        if not close then
          partial = true
          end_line = file_last_line
          j = limit
          break
        end
        end_line = tokens[close].line
        j = close + 1
      elseif t.text == ";" and pdepth == 0 and bdepth == 0 then
        break
      else
        j = j + 1
      end
    end
    if pdepth > 0 or bdepth > 0 then
      partial = true
    end
    if end_line < record_line then
      end_line = record_line
    end
    emit("type", name, "", record_line, end_line)
    return j
  end

  local function parse_type(pos)
    local type_line = tokens[pos].line
    local j = skip_nl(pos + 1)
    if j > n then
      return j
    end
    if tokens[j].text == "(" then
      local close = match_pair(j, "(", ")")
      local limit = close or (n + 1)
      if not close then
        partial = true
      end
      local k = j + 1
      while k < limit do
        if tokens[k].kind == "nl" or tokens[k].text == ";" then
          k = k + 1
        elseif tokens[k].kind == "id" and not boundary[tokens[k].text] then
          local next_k = parse_type_spec(k, limit, tokens[k].line)
          if next_k <= k then
            next_k = k + 1
          end
          k = next_k
        else
          k = k + 1
        end
      end
      return limit + 1
    end
    if tokens[j].kind ~= "id" or boundary[tokens[j].text] then
      return j
    end
    return parse_type_spec(j, n + 1, type_line)
  end

  local function parse_value_spec(start_pos, limit, kind, record_line)
    local names = {}
    local j = start_pos
    while j < limit and tokens[j] and tokens[j].kind == "id" do
      names[#names + 1] = tokens[j].text
      j = j + 1
      if j < limit and tokens[j] and tokens[j].text == "," then
        local k = skip_nl(j + 1)
        if k < limit and tokens[k] and tokens[k].kind == "id" then
          j = k
        else
          break
        end
      else
        break
      end
    end
    local end_line = record_line
    local pdepth, bdepth = 0, 0
    while j <= n and j < limit do
      local t = tokens[j]
      if t.kind == "nl" then
        if pdepth == 0 and bdepth == 0 then
          break
        end
        j = j + 1
      elseif t.text == "(" then
        pdepth = pdepth + 1
        j = j + 1
      elseif t.text == ")" then
        if pdepth == 0 then
          break
        end
        pdepth = pdepth - 1
        j = j + 1
      elseif t.text == "[" then
        bdepth = bdepth + 1
        j = j + 1
      elseif t.text == "]" then
        if bdepth == 0 then
          break
        end
        bdepth = bdepth - 1
        j = j + 1
      elseif t.text == "{" then
        local close = match_pair(j, "{", "}")
        if not close then
          partial = true
          end_line = file_last_line
          j = limit
          break
        end
        end_line = tokens[close].line
        j = close + 1
      elseif t.text == ";" and pdepth == 0 and bdepth == 0 then
        break
      else
        j = j + 1
      end
    end
    if pdepth > 0 or bdepth > 0 then
      partial = true
    end
    if end_line < record_line then
      end_line = record_line
    end
    for _, name in ipairs(names) do
      emit(kind, name, "", record_line, end_line)
    end
    return j
  end

  local function parse_value_decl(pos, kind)
    local decl_line = tokens[pos].line
    local j = skip_nl(pos + 1)
    if j > n then
      return j
    end
    if tokens[j].text == "(" then
      local close = match_pair(j, "(", ")")
      local limit = close or (n + 1)
      if not close then
        partial = true
      end
      local k = j + 1
      while k < limit do
        if tokens[k].kind == "nl" or tokens[k].text == ";" then
          k = k + 1
        elseif tokens[k].kind == "id" and not boundary[tokens[k].text] then
          local next_k = parse_value_spec(k, limit, kind, tokens[k].line)
          if next_k <= k then
            next_k = k + 1
          end
          k = next_k
        else
          k = k + 1
        end
      end
      return limit + 1
    end
    if tokens[j].kind == "id" and not boundary[tokens[j].text] then
      return parse_value_spec(j, n + 1, kind, decl_line)
    end
    return j
  end

  local function parse_import(pos)
    local j = skip_nl(pos + 1)
    if j > n then
      return j
    end
    if tokens[j].text == "(" then
      local close = match_pair(j, "(", ")")
      if not close then
        return n + 1
      end
      return close + 1
    end
    while j <= n do
      local t = tokens[j]
      if t.kind == "nl" or t.text == ";" then
        break
      end
      j = j + 1
    end
    return j
  end

  local i, depth = 1, 0
  while i <= n do
    local t = tokens[i]
    if t.kind == "nl" then
      i = i + 1
    elseif t.text == "{" then
      depth = depth + 1
      i = i + 1
    elseif t.text == "}" then
      if depth > 0 then
        depth = depth - 1
      else
        partial = true
      end
      i = i + 1
    elseif depth > 0 then
      i = i + 1
    elseif t.kind == "id" then
      local w = t.text
      if w == "package" then
        local j = skip_nl(i + 1)
        if j <= n and tokens[j].kind == "id" then
          if pkg == "" and #tokens[j].text <= 512 then
            pkg = tokens[j].text
          end
          i = j + 1
        else
          i = i + 1
        end
      elseif w == "import" then
        local next_i = parse_import(i)
        if next_i <= i then
          next_i = i + 1
        end
        i = next_i
      elseif w == "func" then
        local next_i = parse_func(i)
        if next_i <= i then
          next_i = i + 1
        end
        i = next_i
      elseif w == "type" then
        local next_i = parse_type(i)
        if next_i <= i then
          next_i = i + 1
        end
        i = next_i
      elseif w == "var" or w == "const" then
        local next_i = parse_value_decl(i, w)
        if next_i <= i then
          next_i = i + 1
        end
        i = next_i
      else
        i = i + 1
      end
    else
      i = i + 1
    end
  end
  if depth > 0 then
    partial = true
  end
  if partial then
    return "partial", rows, pkg
  end
  return "complete", rows, pkg
end

-- Analyzer entry point: return the status and the rows of one Go file.
local function analyze(language, src, max_rows)
  local _ = language
  local status, rows = parse_go(src, max_rows)
  return status, rows
end

-- Analyzer entry point with the package name of the file.
local function parse(language, src, max_rows)
  local _ = language
  return parse_go(src, max_rows)
end

return {
  contract = 1,
  id = "go",
  version = 1,
  languages = {
    go = {
      extensions = { "go" },
      kinds = { "func", "method", "type", "const", "var" },
    },
  },
  analyze = analyze,
  parse = parse,
}

-- EOF: "idx-go.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "go"

---Index provider contract version implemented by this extension.
---@type integer
local CONTRACT = 1

---Maximum rows accepted from one analyzer call (matches the host limit).
---@type integer
local MAX_ROWS = 220000

---Provider version derived from the embedded analyzer descriptor.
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
local RECORD_COLUMNS = 'path, start, "end", line, kind, name, language'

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

---Split file content into lines, dropping LF and CRLF line endings.
---@param content string File content to split.
---@return string[] Dense list of lines without terminators.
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

---Count the lines of file content without allocating the line list.
---@param content string File content to measure.
---@return integer Number of lines; an empty file has zero lines.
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
  db:exec("CREATE TABLE IF NOT EXISTS files(path TEXT PRIMARY KEY, size INTEGER, mtime INTEGER, sha TEXT, language TEXT, lines INTEGER, status TEXT, records INTEGER, pkg TEXT)", {})
  db:exec('CREATE TABLE IF NOT EXISTS records(id INTEGER PRIMARY KEY AUTOINCREMENT, path TEXT, start INTEGER, "end" INTEGER, line INTEGER, kind TEXT, name TEXT, owner TEXT, language TEXT, status TEXT)', {})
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
---@return table[] Normalized rows with kind, name, owner, start and finish.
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
    local kind = type(row) == "table" and row[1] or nil
    local name = type(row) == "table" and row[2] or nil
    local owner = type(row) == "table" and row[3] or nil
    local first = type(row) == "table" and row[4] or nil
    local last = type(row) == "table" and row[5] or nil
    if type(kind) ~= "string" or kind == ""
      or type(name) ~= "string" or name == ""
      or type(owner) ~= "string"
      or type(first) ~= "number" or type(last) ~= "number"
      or first < 1 or last < first
      or first ~= math.floor(first) or last ~= math.floor(last) then
      error("analyzer returned an invalid row", 0)
    end
    out[i] = {kind = kind, name = name, owner = owner, start = first, finish = last}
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
    tx:exec(FILE_REPLACE, {path, file.size, file.mtime, file.sha, file.language, 0, "skipped", 0, ""})
    return
  end
  local status, rows, pkg = analyzer.parse(file.language, content, MAX_ROWS)
  if status ~= "complete" and status ~= "partial" then
    error("analyzer returned an unknown status", 0)
  end
  if type(pkg) ~= "string" then
    pkg = ""
  end
  local normalized = normalize_rows(rows)
  insert_records(tx, path, file.language, status, normalized)
  tx:exec(FILE_REPLACE, {
    path, file.size, file.mtime, file.sha, file.language,
    count_lines(content), status, #normalized, pkg,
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

---Group files rows into package map records per directory.
---@param rows table[] Dense list of {path, pkg} entries.
---@param q string Optional substring filter on directory or package name.
---@param limit integer Maximum number of package records.
---@return table[] Dense list of package wire records.
local function map_packages(rows, q, limit)
  local dirs, order = {}, {}
  for _, row in ipairs(rows or {}) do
    local path = type(row) == "table" and row.path or nil
    if type(path) == "string" and path ~= "" then
      local dir = string.match(path, "^(.*)/[^/]+$") or "."
      local entry = dirs[dir]
      if entry == nil then
        entry = {dir = dir, pkg = ""}
        dirs[dir] = entry
        order[#order + 1] = dir
      end
      local pkg = row.pkg
      if entry.pkg == "" and type(pkg) == "string" and pkg ~= "" then
        entry.pkg = pkg
      end
    end
  end
  table.sort(order)
  local needle = string.lower(type(q) == "string" and q or "")
  local out = {}
  for _, dir in ipairs(order) do
    local entry = dirs[dir]
    if entry.pkg ~= "" then
      local match = needle == ""
        or string.find(string.lower(entry.dir), needle, 1, true) ~= nil
        or string.find(string.lower(entry.pkg), needle, 1, true) ~= nil
      if match then
        out[#out + 1] = {
          path = entry.dir,
          start = 0,
          ["end"] = 0,
          line = 0,
          kind = "package",
          name = entry.pkg,
          language = "go",
        }
        if limit > 0 and #out >= limit then
          break
        end
      end
    end
  end
  return out
end

---Query files rows and build the package map records.
---@param db table Private index database handle.
---@param q string Optional substring filter on directory or package name.
---@param limit integer Maximum number of package records.
---@return table[] Dense list of package wire records.
local function map_records(db, q, limit)
  local rows = {}
  local last = ""
  while true do
    local page = db:query("SELECT path, pkg FROM files WHERE status != 'skipped' AND path > ? ORDER BY path LIMIT 5000", {last}, PAGE_ROWS)
    for i, row in ipairs(page) do
      rows[#rows + 1] = {path = row.path, pkg = row.pkg}
      if i == #page then
        last = row.path
      end
    end
    if #page < PAGE_ROWS then
      break
    end
  end
  return map_packages(rows, q, limit)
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
      line = row.line,
      kind = row.kind,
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
          local lines = split_lines(content)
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
  if action == "map" then
    return {status = status, records = map_records(db, q, limit), truncated = false}
  end
  local records = {}
  if action == "search" then
    if q ~= "" then
      records = select_records(db,
        "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(lower(name), lower(?)) > 0 ORDER BY path, start, id LIMIT " .. tostring(limit),
        {q}, limit)
    end
  elseif action == "sym" then
    if q ~= "" then
      records = select_records(db,
        "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE name = ? ORDER BY path, start LIMIT " .. tostring(limit),
        {q}, limit)
      if #records == 0 then
        records = select_records(db,
          "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(name, ?) > 0 ORDER BY path, start LIMIT " .. tostring(limit),
          {q}, limit)
      end
    end
  elseif action == "file" then
    if q ~= "" then
      records = select_records(db,
        "SELECT " .. RECORD_COLUMNS .. " FROM records WHERE instr(lower(path), lower(?)) > 0 ORDER BY path, start LIMIT " .. tostring(limit),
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

---Operation status: report freshness without writing.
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
_index_go = {
  classify = classify,
  extensions = function()
    local copy = {}
    for i, ext in ipairs(EXTENSIONS) do
      copy[i] = ext
    end
    return copy
  end,
  split_lines = split_lines,
  count_lines = count_lines,
  skippable = skippable,
  normalize_rows = normalize_rows,
  analyze = analyzer.analyze,
  parse = analyzer.parse,
  map_packages = map_packages,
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
