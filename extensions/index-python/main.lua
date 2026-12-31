-- File: "main.lua"

-- Reference workspace index provider extension for Python.
-- The provider embeds the Python analyzer verbatim, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded Python analyzer descriptor copied from the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-python.lua"

-- Structural subset, not a Python syntax checker: expressions are opaque apart
-- from lexical boundaries and a few incomplete tails. Names retain their UTF-8
-- spelling without XID validation or normalization. Imports, assignments and
-- lambdas do not emit rows. Source must use LF or CRLF and already be UTF-8.
local max_depth, max_name_bytes = 128, 4096
local closing = {['(']=')', ['[']=']', ['{']='}'}
local prefix = {r=true, u=true, b=true, br=true, rb=true, f=true, fr=true, rf=true,
                t=true, tr=true, rt=true}
local reserved = {
  ['False']=true, ['None']=true, ['True']=true, ['and']=true, ['as']=true,
  ['assert']=true, ['async']=true, ['await']=true, ['break']=true, ['class']=true,
  ['continue']=true, ['def']=true, ['del']=true, ['elif']=true, ['else']=true,
  ['except']=true, ['finally']=true, ['for']=true, ['from']=true, ['global']=true,
  ['if']=true, ['import']=true, ['in']=true, ['is']=true, ['lambda']=true,
  ['nonlocal']=true, ['not']=true, ['or']=true, ['pass']=true, ['raise']=true,
  ['return']=true, ['try']=true, ['while']=true, ['with']=true, ['yield']=true,
}
local compound = {
  ['if']=true, ['elif']=true, ['else']=true, ['for']=true, ['while']=true,
  ['try']=true, ['except']=true, ['finally']=true, ['with']=true,
}
local needs_more = {
  ['=']=true, ['+']=true, ['-']=true, ['*']=true, ['/']=true, ['%']=true,
  ['@']=true, ['&']=true, ['|']=true, ['^']=true, ['~']=true, ['!']=true,
  ['<']=true, ['>']=true, ['->']=true, [':=']=true,
  ['and']=true, ['or']=true, ['not']=true, ['is']=true, ['in']=true, ['as']=true,
  ['from']=true, ['lambda']=true, ['await']=true,
}

local function letter(b)
  return b and (b == 95 or (b >= 65 and b <= 90) or (b >= 97 and b <= 122) or b >= 128)
end

local function digit(b)
  return b and b >= 48 and b <= 57
end

local function lexer(src)
  local byte, sub, find = string.byte, string.sub, string.find
  local pos, line = 1, 1
  if sub(src, 1, 3) == '\239\187\191' then pos = 4 end

  local function newline(b)
    if b == 10 then return 1 end
    if b == 13 and byte(src, pos+1) == 10 then return 2 end
  end

  local function comment()
    pos = find(src, '[\r\n]', pos+1) or #src+1
  end

  -- Called only at logical statement boundaries. Indentation inside a string
  -- or join is never observed by the suite stack.
  local function start()
    while pos <= #src do
      local indent, alternate = 0, 0
      local b = byte(src, pos)
      while b == 32 or b == 9 or b == 12 do
        if b == 32 then indent, alternate = indent+1, alternate+1
        elseif b == 9 then indent, alternate = indent+8-indent%8, alternate+1
        else indent, alternate = 0, 0 end
        pos = pos+1
        b = byte(src, pos)
      end
      if b == 35 then comment(); b = byte(src, pos) end
      if not b then return end
      local nl = newline(b)
      if not nl then return line, indent, alternate end
      pos, line = pos+nl, line+1
    end
  end

  local function statement()
    local stack, head = {}, {}
    local n, lambdas = 0, 0
    local last, previous, colon, before_colon, body_first
    local joined = false
    local function push(frame)
      if #stack >= max_depth then error('limit:stack') end
      stack[#stack+1] = frame
    end
    local function token(text)
      if #stack ~= 0 then return end
      n = n+1
      if n <= 7 then head[n] = text end
      if colon then
        if n == colon+1 then body_first = text end
      else
        if text == 'lambda' then lambdas = lambdas+1
        elseif text == ':' then
          if lambdas > 0 then lambdas = lambdas-1
          else colon, before_colon = n, last end
        end
      end
      previous, last = last, text
    end
    local function quote(b, p)
      local width = byte(src, pos+1) == b and byte(src, pos+2) == b and 3 or 1
      local mark = sub(src, pos, pos+width-1)
      push({quote=mark, width=width, interpolated=p and (find(p, 'f', 1, true) or find(p, 't', 1, true)),
            raw=p and find(p, 'r', 1, true)})
      pos = pos+width
    end

    local function finish(at)
      -- The star in a wildcard import is not an incomplete multiplication.
      local wildcard = head[1] == 'from' and previous == 'import' and last == '*'
      if n == 0 or (needs_more[last] and not wildcard) then return end
      return head, n, colon, before_colon, body_first, at
    end

    while pos <= #src do
      local b = byte(src, pos)
      local nl, frame = newline(b), stack[#stack]
      if b == 13 and not nl then return end
      if frame and frame.quote then
        if sub(src, pos, pos+frame.width-1) == frame.quote then
          pos = pos+frame.width
          stack[#stack] = nil
        elseif b == 92 then
          pos = pos+1
          local next_byte = byte(src, pos)
          local escaped_nl = newline(next_byte)
          if escaped_nl then pos, line = pos+escaped_nl, line+1
          elseif next_byte == 13 then return
          elseif frame.interpolated and not frame.raw and sub(src, pos, pos+1) == 'N{' then
            -- A named Unicode escape's braces are not a replacement field.
            pos = find(src, '[}\r\n]', pos+2) or #src+1
            if byte(src, pos) ~= 125 then return end
            pos = pos+1
          elseif not (frame.interpolated and (next_byte == 123 or next_byte == 125)) then pos = pos+1 end
        elseif frame.interpolated and (b == 123 or b == 125) then
          if byte(src, pos+1) == b then pos = pos+2
          elseif b == 123 then push({field=true}); pos = pos+1
          else return end
        elseif nl then
          if frame.width == 1 then return end
          pos, line = pos+nl, line+1
        else pos = pos+1 end
      elseif frame and frame.format then
        if b == 123 then push({field=true}); pos = pos+1
        elseif b == 125 then stack[#stack] = nil; pos = pos+1
        elseif nl then pos, line = pos+nl, line+1
        else pos = pos+1 end
      elseif nl then
        if #stack == 0 then
          local at = line
          pos, line = pos+nl, line+1
          if joined then return end
          return finish(at)
        end
        pos, line = pos+nl, line+1
      elseif b == 35 then comment()
      elseif b == 32 or b == 9 or b == 12 then pos = pos+1
      elseif b == 92 then
        pos = pos+1
        nl = newline(byte(src, pos))
        if not nl then return end
        pos, line = pos+nl, line+1
        joined = true
      else
        local c = sub(src, pos, pos)
        joined = false
        if letter(b) then
          local first = pos
          repeat pos = pos+1; b = byte(src, pos) until not letter(b) and not digit(b)
          local width = pos-first
          local p = width <= 2 and (b == 34 or b == 39) and string.lower(sub(src, first, pos-1))
          if p and prefix[p] then token('<literal>'); quote(b, p)
          else
            -- Only the leading header tokens can carry a declaration name.
            if #stack == 0 and n < 7 and width > max_name_bytes and
               ((head[1] == 'def' or head[1] == 'class') and n == 1 or head[2] == 'def' and n == 2) then error('limit:field') end
            token(width <= max_name_bytes and sub(src, first, pos-1) or '<word>')
          end
        elseif b == 34 or b == 39 then token('<literal>'); quote(b)
        elseif closing[c] then token(c); push({close=closing[c]}); pos = pos+1
        elseif c == ')' or c == ']' or c == '}' then
          if not frame or (frame.close ~= c and not (frame.field and c == '}')) then return end
          stack[#stack] = nil
          pos = pos+1
        elseif frame and frame.field and c == ':' then frame.format = true; pos = pos+1
        else
          local pair = sub(src, pos, pos+1)
          if pair == '->' or pair == ':=' then c = pair end
          token(c)
          pos = pos+#c
        end
      end
    end
    if #stack == 0 and not joined then return finish(line) end
  end

  return start, statement
end

local function analyze(language, src, max_rows)
  local start, statement = lexer(src)
  local rows, scopes = {}, {{indent=0, alternate=0}}
  local pending, decorator, owner, last_line
  local started, count = false, 0

  -- Rows keep source order even when inner declarations close first. Keep
  -- unfinished rows out of the reply rather than assigning speculative ends.
  local function close_scope()
    local scope = scopes[#scopes]
    if scope.row then scope.row[5] = last_line end
    owner = scope.parent
    scopes[#scopes] = nil
  end

  local function run()
    while true do
      local first, indent, alternate = start()
      if not first then
        if pending or decorator then return 'partial' end
        while #scopes > 1 do close_scope() end
        return 'complete'
      end
      local top = scopes[#scopes]
      if pending then
        if indent <= top.indent or alternate <= top.alternate then return 'partial' end
        if #scopes >= max_depth then error('limit:scope') end
        scopes[#scopes+1] = {indent=indent, alternate=alternate, row=pending.row, parent=owner}
        owner = pending.row or owner
        pending = nil
      else
        if indent > top.indent then return 'partial' end
        if indent ~= top.indent then
          local target = #scopes
          while scopes[target].indent > indent do target = target-1 end
          if scopes[target].indent ~= indent or scopes[target].alternate ~= alternate or decorator then return 'partial' end
          while #scopes > target do close_scope() end
        elseif alternate ~= top.alternate then return 'partial' end
      end
      local head, n, colon, before_colon, body_first, finish = statement()
      if not head then return 'partial' end
      last_line = finish
      local lead = head[1]
      local keyword = lead == 'async' and head[2] or lead
      local decl = keyword == 'def' or lead == 'class'
      if lead == '@' then
        if n < 2 then return 'partial' end
        decorator = decorator or first
      elseif decl then
        local i = lead == 'async' and 3 or 2
        local name = head[i]
        if not name or not letter(string.byte(name)) or reserved[name] then return 'partial' end
        i = i+1
        if head[i] == '[' then i = i+1 end
        if keyword == 'def' then
          if head[i] ~= '(' then return 'partial' end
          i = i+1
          if head[i] == '->' then
            if not colon or colon <= i+1 or needs_more[before_colon] then return 'partial' end
            i = colon
          end
        elseif head[i] == '(' then i = i+1 end
        if colon ~= i or body_first == ';' then return 'partial' end
        if count >= max_rows then error('limit:rows') end
        local kind = keyword == 'class' and 'class' or (owner and owner[1] == 'class' and 'method' or 'func')
        local row = {kind, name, owner and owner[2] or '', decorator or first}
        count = count+1
        rows[count] = row
        decorator = nil
        if colon == n then pending = {row=row}
        else row[5] = finish end
      elseif decorator or (lead == 'async' and n == 1) then return 'partial'
      elseif compound[keyword] or ((lead == 'match' or lead == 'case') and colon and colon > 2 and colon == n) then
        if not colon or body_first == ';' then return 'partial' end
        if colon == n then pending = {} end
      end
    end
  end

  local status = run()
  local confirmed = {}
  for i = 1, count do
    local row = rows[i]
    if row[5] then confirmed[#confirmed+1] = row end
  end
  return status, confirmed
end

return {
  contract = 1,
  id = "python",
  version = 1,
  languages = {
    python = {
      extensions = { "py" },
      kinds = { "func", "method", "class" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-python.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "python"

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
_index_python = {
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
