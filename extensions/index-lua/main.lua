-- File: "main.lua"

-- Reference workspace index provider extension for Lua.
-- The provider embeds the Lua analyzer verbatim, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded Lua analyzer descriptor copied from the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-lua.lua"

local keywords = {
  ['and']=true, ['break']=true, ['do']=true, ['else']=true, ['elseif']=true,
  ['end']=true, ['false']=true, ['for']=true, ['function']=true, ['goto']=true,
  ['if']=true, ['in']=true, ['local']=true, ['nil']=true, ['not']=true,
  ['or']=true, ['repeat']=true, ['return']=true, ['then']=true, ['true']=true,
  ['until']=true, ['while']=true,
}
local closing = {['(']=')', ['[']=']', ['{']='}'}
-- These tokens cannot end a condition. A dot may end a numeral.
local needs_operand = {
  ['+']=true, ['-']=true, ['*']=true, ['/']=true, ['%']=true, ['^']=true,
  ['&']=true, ['|']=true, ['~']=true, ['#']=true, ['=']=true, ['<']=true, ['>']=true, ['..']=true,
  ['and']=true, ['or']=true, ['not']=true,
}
local max_depth = 256

local function ident_start(b)
  return b and (b == 95 or (b >= 65 and b <= 90) or (b >= 97 and b <= 122))
end

local function digit(b)
  return b and b >= 48 and b <= 57
end

local function lexer(src)
  local pos, line = 1, 1
  local bad = false
  local byte, find, sub = string.byte, string.find, string.sub
  if byte(src, 1) == 239 and byte(src, 2) == 187 and byte(src, 3) == 191 then pos = 4 end
  if sub(src, pos, pos+1) == '#!' then pos = find(src, '\n', pos, true) or #src+1 end

  local function long_open(at)
    if byte(src, at) ~= 91 then return end
    local i = at+1
    while byte(src, i) == 61 do i = i+1 end
    if byte(src, i) == 91 then return i, ']' .. sub(src, at+1, i-1) .. ']' end
  end

  local function long_body(open, close)
    local a, b = find(src, close, open+1, true)
    if not a then bad = true; return end
    local i = open+1
    while i < b do
      if byte(src, i) == 10 then line = line+1 end
      i = i+1
    end
    pos = b+1
    return open+1, a-1
  end

  return function()
    while not bad and pos <= #src do
      local b = byte(src, pos)
      local start, first = pos, line
      if b == 32 or (b >= 9 and b <= 13) then
        if b == 10 then line = line+1 end
        pos = pos+1
      elseif b == 45 and byte(src, pos+1) == 45 then
        local open, close = long_open(pos+2)
        if open then long_body(open, close)
        else pos = find(src, '\n', pos+2, true) or #src+1 end
      elseif b == 34 or b == 39 then
        local escaped = false
        pos = pos+1
        while pos <= #src do
          local c = byte(src, pos)
          if c == b then
            pos = pos+1
            local value
            if not escaped and pos-start <= 4098 then value = sub(src, start+1, pos-2) end
            return {'string', first, line, value}
          elseif c == 92 then
            escaped = true
            pos = pos+1
            c = byte(src, pos)
            if c == 122 then -- Lua's \z consumes following whitespace.
              repeat
                pos = pos+1
                c = byte(src, pos)
                if c == 10 then line = line+1 end
              until not c or (c ~= 32 and (c < 9 or c > 13))
            else
              if c == 13 and byte(src, pos+1) == 10 then pos = pos+1; c = 10 end
              if c == 10 then line = line+1 end
              pos = pos+1
            end
          elseif c == 10 or c == 13 then break
          else pos = pos+1 end
        end
        bad = true
      elseif ident_start(b) then
        repeat
          pos = pos+1
          b = byte(src, pos)
        until not ident_start(b) and not digit(b)
        local name = sub(src, start, pos-1)
        if keywords[name] then return {name, first, line} end
        return {'id', first, line, name}
      else
        local open, close = long_open(pos)
        if open then
          local a, z = long_body(open, close)
          if a then
            if byte(src, a) == 13 then a = a+1 end
            if byte(src, a) == 10 then a = a+1 end
            local value
            if z-a < 4096 then value = sub(src, a, z) end
            return {'string', first, line, value}
          end
        else
          local token = sub(src, pos, pos)
          if b == 46 and byte(src, pos+1) == 46 then
            token = '..'
            if byte(src, pos+2) == 46 then token = '...' end
          end
          pos = pos+#token
          return {token, first, line}
        end
      end
    end
    return {bad and 'broken' or 'eof', line, line}
  end
end

-- Recognize named function statements and literal require calls, not binding
-- identities or arbitrary expressions. This is a structural scan, not a Lua
-- syntax validator; partial means an observable open or mismatched structure.
local function analyze(language, src, max_rows)
  local next_token = lexer(src)
  local current = next_token()
  local stack, rows = {}, {}
  local previous, partial, until_depth

  local function advance()
    previous = current
    current = next_token()
  end

  local function push(kind, row)
    if #stack >= max_depth then error('nesting limit') end
    stack[#stack+1] = {kind, row}
  end

  local function row(kind, name, owner, first, last)
    if #rows >= max_rows then error('row limit') end
    local item = {kind, name, owner, first, last}
    rows[#rows+1] = item
    return item
  end

  local function enclosing_name()
    for i = #stack, 1, -1 do
      if stack[i][2] then return stack[i][2][2] end
    end
    return ''
  end

  local function parameters()
    if current[1] ~= '(' then return false end
    advance()
    if current[1] ~= ')' then
      while current[1] == 'id' do
        advance()
        if current[1] == ')' then break end
        if current[1] ~= ',' then return false end
        advance()
        if current[1] ~= 'id' and current[1] ~= '...' then return false end
      end
      if current[1] == '...' then advance() end
    end
    if current[1] ~= ')' then return false end
    advance()
    return true
  end

  local function open_function()
    local first = current[2]
    local is_local = previous and previous[1] == 'local'
    if is_local then first = previous[2] end
    advance()
    local kind, name, owner = 'func', nil, enclosing_name()
    if current[1] == 'id' then
      name = current[4]
      advance()
      local qualifiers = {}
      while not is_local and kind ~= 'method' and (current[1] == '.' or current[1] == ':') do
        if #qualifiers >= max_depth then error('name depth limit') end
        qualifiers[#qualifiers+1] = name
        if current[1] == ':' then kind = 'method' end
        advance()
        if current[1] ~= 'id' then return false end
        name = current[4]
        advance()
      end
      if #qualifiers > 0 then owner = table.concat(qualifiers, '.') end
    elseif is_local then return false end
    if not parameters() then return false end
    local item
    if name then item = row(kind, name, owner, first) end
    push('function', item)
    return true
  end

  local function maybe_require()
    local first = current[2]
    advance()
    local parens = current[1] == '('
    if parens then
      push(')')
      advance()
    end
    if current[1] == 'string' then
      local name, last = current[4], current[3]
      advance()
      if (not parens or current[1] == ')') and name and name:match('^[%w_./-]+$') then
        if parens then last = current[3] end
        row('import', name, '', first, last)
      end
    end
  end

  while current[1] ~= 'eof' and current[1] ~= 'broken' do
    local token = current[1]
    local top = stack[#stack]
    local scope = top and top[1]
    if until_depth == #stack and (token == ';' or token == 'local' or token == 'return' or
        token == 'break' or token == 'goto' or token == 'do' or token == 'if' or token == 'for' or
        token == 'while' or token == 'repeat' or token == 'end') then
      -- Check before a boundary (especially end) can confirm an open symbol.
      if previous and needs_operand[previous[1]] then partial = true; break end
      until_depth = nil
    end
    if token == 'function' then
      if not open_function() then partial = true; break end
    elseif token == 'id' and current[4] == 'require' and
        (not previous or (previous[1] ~= '.' and previous[1] ~= ':')) then
      maybe_require()
    elseif token == 'until' and scope == 'until' then
      stack[#stack] = nil
      advance()
      local start = current[1]
      if start ~= 'id' and start ~= 'string' and start ~= '(' and start ~= '{' and start ~= 'not' and
          start ~= '-' and start ~= '#' and start ~= '~' and start ~= '.' and not digit(start:byte(1)) and
          start ~= 'true' and start ~= 'false' and start ~= 'nil' and start ~= 'function' and start ~= '...' then
        partial = true; break
      end
      until_depth = #stack
      -- Keep the condition's first token for the next iteration.
    else
      if closing[token] then push(closing[token])
      elseif token == 'if' then push('then')
      elseif token == 'for' or token == 'while' then push('loop')
      elseif token == 'do' then
        if scope == 'loop' then top[1] = 'end' else push('end') end
      elseif token == 'repeat' then push('until')
      elseif token == 'then' and scope == 'then' then top[1] = 'branch'
      elseif token == 'elseif' and scope == 'branch' then top[1] = 'then'
      elseif token == 'else' and scope == 'branch' then top[1] = 'end'
      elseif token == 'end' and (scope == 'function' or scope == 'end' or scope == 'branch') then
        if top[2] then top[2][5] = current[2] end
        stack[#stack] = nil
      elseif (token == ')' or token == ']' or token == '}') and token == scope then stack[#stack] = nil
      elseif token == 'end' or token == 'until' or token == 'then' or token == 'else' or token == 'elseif' or
          token == ')' or token == ']' or token == '}' then partial = true; break
      end
      advance()
    end
  end

  local confirmed = {}
  for i = 1, #rows do
    if rows[i][5] then confirmed[#confirmed+1] = rows[i] end
  end
  local dangling_assignment = previous and previous[1] == '='
  local dangling_condition = until_depth == #stack and previous and needs_operand[previous[1]]
  if partial or dangling_assignment or dangling_condition or #stack > 0 or current[1] == 'broken' then
    return 'partial', confirmed
  end
  return 'complete', confirmed
end

return {
  contract = 1,
  id = "lua",
  version = 1,
  languages = {
    lua = {
      extensions = { "lua" },
      kinds = { "func", "method", "import" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-lua.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "lua"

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
local FILE_REPLACE = "INSERT OR REPLACE INTO files(path, size, mtime, sha, language, lines, status, records) VALUES(?,?,?,?,?,?,?,?)"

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
  db:exec("CREATE TABLE IF NOT EXISTS files(path TEXT PRIMARY KEY, size INTEGER, mtime INTEGER, sha TEXT, language TEXT, lines INTEGER, status TEXT, records INTEGER)", {})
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
    tx:exec(FILE_REPLACE, {path, file.size, file.mtime, file.sha, file.language, 0, "skipped", 0})
    return
  end
  local status, rows = analyzer.analyze(file.language, content, MAX_ROWS)
  if status ~= "complete" and status ~= "partial" then
    error("analyzer returned an unknown status", 0)
  end
  local normalized = normalize_rows(rows)
  insert_records(tx, path, file.language, status, normalized)
  tx:exec(FILE_REPLACE, {
    path, file.size, file.mtime, file.sha, file.language,
    count_lines(content), status, #normalized,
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
_index_lua = {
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
