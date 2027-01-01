-- File: "main.lua"

-- Reference workspace index provider extension for Kotlin.
-- The provider embeds the Kotlin analyzer, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded Kotlin analyzer descriptor based on the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-kotlin.lua"

-- Bounded Kotlin outline scanner for the workspace index. It does not compile
-- or resolve types; it reports declared names and confirmed line ranges.

local modifiers = {
  public=true, private=true, protected=true, internal=true, abstract=true,
  open=true, final=true, sealed=true, data=true, inner=true, outer=true,
  companion=true, override=true, suspend=true, inline=true, operator=true,
  infix=true, tailrec=true, vararg=true, const=true, lateinit=true,
  actual=true, expect=true, external=true, annotation=true, value=true,
  fun_interface=true,
}

local class_kinds = { class=true, interface=true, object=true, enum=true }

local function trim(s)
  return (s:match("^%s*(.-)%s*$"))
end

local function drop_annotations(s)
  while s:sub(1, 1) == '@' do
    local _, e = s:find("^@[%w_%.]+%s*")
    if not e then break end
    local i = e + 1
    if s:sub(i, i) == '(' then
      local depth = 0
      while i <= #s do
        local ch = s:sub(i, i)
        if ch == '(' then depth = depth + 1
        elseif ch == ')' then
          depth = depth - 1
          if depth == 0 then i = i + 1; break end
        end
        i = i + 1
      end
    end
    s = trim(s:sub(i))
  end
  return s
end

local function strip_modifiers(s)
  while true do
    local word, rest = s:match("^([%a_][%w_]*)%s+(.+)$")
    if not word or not modifiers[word] then break end
    s = trim(rest)
    s = drop_annotations(s)
  end
  return s
end

local function safe_name(s)
  if not s or s == "" then return nil end
  if not s:match("^[%a_][%w_]*$") then return nil end
  return s
end

local function skip_type_params(s)
  if s:sub(1, 1) ~= '<' then return s end
  local depth, i = 0, 1
  while i <= #s do
    local ch = s:sub(i, i)
    if ch == '<' then depth = depth + 1
    elseif ch == '>' then
      depth = depth - 1
      if depth == 0 then return trim(s:sub(i + 1)) end
    end
    i = i + 1
  end
  return nil
end

-- Resolve the declared function name: skip type parameters and pick the
-- last identifier of the receiver-qualified head (`fun <T> List<T>.second`).
local function function_name(s)
  local rest = s:match("^fun%s+(.*)$")
  if not rest then return nil end
  rest = skip_type_params(trim(rest))
  if not rest then return nil end
  local head = trim(rest:match("^([^%(=:]*)") or "")
  if head == "" then return nil end
  return head:match("([%a_][%w_]*)%s*$")
end

local function parse_declaration(raw)
  local s = drop_annotations(trim(raw))
  s = strip_modifiers(s)
  local n = s:match("^fun%s+interface%s+([%a_][%w_]*)")
  if n then return "interface", safe_name(n) end
  n = s:match("^enum%s+class%s+([%a_][%w_]*)")
  if n then return "enum", safe_name(n) end
  n = s:match("^class%s+([%a_][%w_]*)")
  if n then return "class", safe_name(n) end
  n = s:match("^interface%s+([%a_][%w_]*)")
  if n then return "interface", safe_name(n) end
  n = s:match("^object%s+([%a_][%w_]*)")
  if n then return "object", safe_name(n) end
  n = s:match("^typealias%s+([%a_][%w_]*)")
  if n then return "typealias", safe_name(n) end
  if s:match("^constructor%s*%(") then return "constructor", "constructor" end
  if s:match("^init%s*{") or s == "init" then return "init", "init" end
  n = function_name(s)
  if n then
    return "func", safe_name(n)
  end
  local pname = s:match("^val%s+([%a_][%w_]*)")
  if not pname then pname = s:match("^var%s+([%a_][%w_]*)") end
  if pname then
    return "property", safe_name(pname)
  end
  return nil, nil
end

local function mask_source(src)
  local out = {}
  local i, n = 1, #src
  local line_comment = false
  local block_depth = 0
  local string_kind = nil
  local escaped = false
  local partial = false
  while i <= n do
    local ch = src:sub(i, i)
    local next2 = src:sub(i, i + 1)
    local next3 = src:sub(i, i + 2)
    if line_comment then
      if ch == '\n' then
        line_comment = false
        out[#out + 1] = '\n'
      else
        out[#out + 1] = ' '
      end
      i = i + 1
    elseif block_depth > 0 then
      if next2 == '/*' then
        block_depth = block_depth + 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next2 == '*/' then
        block_depth = block_depth - 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      else
        if ch == '\n' then out[#out + 1] = '\n' else out[#out + 1] = ' ' end
        i = i + 1
      end
    elseif string_kind then
      if string_kind == 'raw' then
        if next3 == '"""' then
          string_kind = nil
          out[#out + 1] = ' '
          out[#out + 1] = ' '
          out[#out + 1] = ' '
          i = i + 3
        else
          if ch == '\n' then out[#out + 1] = '\n' else out[#out + 1] = ' ' end
          i = i + 1
        end
      elseif string_kind == 'char' then
        if escaped then
          escaped = false
          out[#out + 1] = ' '
        elseif ch == '\\' then
          escaped = true
          out[#out + 1] = ' '
        elseif ch == '\'' then
          string_kind = nil
          out[#out + 1] = ' '
        elseif ch == '\n' then
          string_kind = nil
          partial = true
          out[#out + 1] = '\n'
        else
          out[#out + 1] = ' '
        end
        i = i + 1
      else
        if escaped then
          escaped = false
          out[#out + 1] = ' '
        elseif ch == '\\' then
          escaped = true
          out[#out + 1] = ' '
        elseif ch == '"' then
          string_kind = nil
          out[#out + 1] = ' '
        elseif ch == '\n' then
          string_kind = nil
          partial = true
          out[#out + 1] = '\n'
        else
          out[#out + 1] = ' '
        end
        i = i + 1
      end
    else
      if next2 == '//' then
        line_comment = true
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next2 == '/*' then
        block_depth = 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next3 == '"""' then
        string_kind = 'raw'
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 3
      elseif ch == '"' then
        string_kind = 'string'
        escaped = false
        out[#out + 1] = ' '
        i = i + 1
      elseif ch == "'" then
        string_kind = 'char'
        escaped = false
        out[#out + 1] = ' '
        i = i + 1
      else
        out[#out + 1] = ch
        i = i + 1
      end
    end
  end
  if block_depth > 0 or string_kind then partial = true end
  return table.concat(out), partial
end

local function analyze(language, src, max_rows)
  local masked, partial = mask_source(src)
  local lines = {}
  local start = 1
  while true do
    local nl = masked:find('\n', start, true)
    if not nl then
      lines[#lines + 1] = masked:sub(start)
      break
    end
    lines[#lines + 1] = masked:sub(start, nl - 1)
    start = nl + 1
  end

  local records = {}
  local stack = {}
  local pending_class = nil
  local pending_fun = nil
  local paren_depth = 0
  local bracket_depth = 0

  local function current_owner()
    for i = #stack, 1, -1 do
      if stack[i].classlike then return stack[i].name end
    end
    return ''
  end

  local function inside_fun()
    for i = #stack, 1, -1 do
      if stack[i].kind == 'fun' then return true end
    end
    return false
  end

  local function new_record(kind, name, owner, line_no)
    local rec = {kind=kind, name=name, owner=owner, start=line_no, finish=nil, order=#records + 1}
    records[#records + 1] = rec
    return rec
  end

  for line_no = 1, #lines do
    local line = lines[line_no]
    local kind, name = nil, nil
    if paren_depth == 0 and bracket_depth == 0 then
      kind, name = parse_declaration(line)
    end
    local special = kind == 'constructor' or kind == 'init'
    local top = stack[#stack]
    if special and not (top and top.classlike) then
      kind = nil
    end
    local waiting_fun = nil
    if kind then
      if pending_class ~= nil or pending_fun ~= nil then
        if pending_class ~= nil then partial = true; pending_class = nil end
        if pending_fun ~= nil then partial = true; pending_fun = nil end
      end
      local owner = current_owner()
      if kind == 'property' and inside_fun() then
        kind = nil
      end
      if kind then
        local rec = new_record(special and 'func' or kind, name, owner, line_no)
        if special then
          pending_fun = {rec=rec, name=name, kind=kind}
        elseif kind == 'class' or kind == 'interface' or kind == 'object' or kind == 'enum' then
          pending_class = {rec=rec, name=name, kind=kind}
        elseif kind == 'func' then
          local rest = line:match("^.-fun%s+(.*)$") or line
          local has_brace = rest:find('{', 1, true) ~= nil
          local has_eq = rest:find('=', 1, true) ~= nil
          if has_brace then
            pending_fun = {rec=rec, name=name, kind='fun'}
          elseif has_eq then
            rec.finish = line_no
          else
            waiting_fun = {rec=rec, name=name, kind='fun'}
          end
        else
          rec.finish = line_no
        end
      end
    end
    local i, len = 1, #line
    while i <= len do
      local ch = line:sub(i, i)
      if ch == '{' then
        if paren_depth > 0 or bracket_depth > 0 then
          stack[#stack + 1] = {kind='other', classlike=false, name='', rec=nil}
        elseif pending_class ~= nil then
          stack[#stack + 1] = {kind=pending_class.kind, classlike=true, name=pending_class.name, rec=pending_class.rec}
          pending_class = nil
        elseif pending_fun ~= nil then
          stack[#stack + 1] = {kind='fun', classlike=false, name=pending_fun.name, rec=pending_fun.rec}
          pending_fun = nil
        else
          stack[#stack + 1] = {kind='other', classlike=false, name='', rec=nil}
        end
      elseif ch == '}' then
        if #stack > 0 then
          local top = stack[#stack]
          stack[#stack] = nil
          if top.rec ~= nil and top.rec.finish == nil then
            top.rec.finish = line_no
          end
        else
          partial = true
        end
      elseif ch == '(' then
        paren_depth = paren_depth + 1
      elseif ch == ')' then
        if paren_depth > 0 then paren_depth = paren_depth - 1 else partial = true end
      elseif ch == '[' then
        bracket_depth = bracket_depth + 1
      elseif ch == ']' then
        if bracket_depth > 0 then bracket_depth = bracket_depth - 1 else partial = true end
      end
      i = i + 1
    end
    if waiting_fun ~= nil then
      if paren_depth > 0 or bracket_depth > 0 then
        pending_fun = waiting_fun
      else
        waiting_fun.rec.finish = line_no
      end
    end
    -- A class-like or constructor header can end without a body once its
    -- delimiters balance. A following `{` still opens the body; init requires one.
    local special_body = pending_fun ~= nil and pending_fun.kind ~= 'fun'
    if (pending_class ~= nil or special_body) and paren_depth == 0 and bracket_depth == 0
      and line:find("%S") then
      local look = line_no + 1
      while look <= #lines and lines[look]:match("^%s*$") do
        look = look + 1
      end
      local next_line = lines[look] or ""
      local constructor = special_body and pending_fun.kind == 'constructor'
      local trailing = constructor and (line:match("[:=(,+*/%%<>&|^%-]%s*$")
        or line:match("%f[%w_]where%s*$"))
      local continued = constructor and (trailing or next_line:match("^%s*:"))
      if trailing and next_line:match("^%s*}") then
        partial = true
        pending_fun = nil
      elseif not continued and not next_line:match("^%s*{") then
        if pending_class ~= nil then
          pending_class.rec.finish = line_no
          pending_class = nil
        elseif pending_fun.kind == 'constructor' then
          pending_fun.rec.finish = line_no
          pending_fun = nil
        else
          partial = true
          pending_fun = nil
        end
      end
    end
  end

  if pending_class ~= nil then partial = true end
  if pending_fun ~= nil then partial = true end
  if #stack > 0 or paren_depth > 0 or bracket_depth > 0 then partial = true end

  local rows = {}
  local count = 0
  for i = 1, #records do
    local rec = records[i]
    if rec.finish ~= nil and rec.finish >= rec.start then
      count = count + 1
      if count > max_rows then error("row limit") end
      rows[#rows + 1] = {rec.kind, rec.name, rec.owner, rec.start, rec.finish}
    end
  end
  if partial then return 'partial', rows end
  return 'complete', rows
end

return {
  contract = 1,
  id = "kotlin",
  version = 3,
  languages = {
    kotlin = {
      extensions = { "kt", "kts" },
      kinds = { "class", "interface", "object", "enum", "func", "property", "typealias" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-kotlin.lua"
end)()

---Private index database layer: schema, SQL statements and transactions.
---@type table
local store = require("store")

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "kotlin"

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

---Host error fragments that make one workspace file skippable.
---@type string[]
local SKIP_MARKERS = {
  "binary file denied",
  "file too large",
  "file not found",
  "path denied",
  "symlink not allowed",
}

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
    store.skip_file(tx, path, file)
    return
  end
  local status, rows = analyzer.analyze(file.language, content, MAX_ROWS)
  if status ~= "complete" and status ~= "partial" then
    error("analyzer returned an unknown status", 0)
  end
  local normalized = normalize_rows(rows)
  store.replace_records(tx, path, file.language, status, normalized)
  store.replace_file(tx, {
    path, file.size, file.mtime, file.sha, file.language,
    count_lines(content), status, #normalized,
  })
end

---Recompute the counters and publish a ready generation in one transaction.
---@return table Counters with files, records and partial fields.
local function publish()
  local counts = store.summary()
  store.publish(counts, VERSION)
  return counts
end

---Synchronize the private index database with the workspace.
---Any error leaves meta state at building so the next call rebuilds fully.
---@return table Counters with files, records and partial fields.
local function sync_index()
  store.ensure_schema()
  local meta = store.read_meta()
  local scan = scan_workspace()
  local prints = fingerprint_paths(scan)
  local dbfiles = store.load_files()
  local full = tostring(meta.state) ~= "ready" or tostring(meta.version) ~= VERSION
  local changed, removed = diff_files(scan, prints, dbfiles, full)
  if not full and #changed == 0 and #removed == 0 then
    return store.summary()
  end
  store.set_meta("state", "building")
  if full then
    store.clear_generation()
  end
  local i = 1
  while i <= #changed do
    local last = math.min(i + FILE_BATCH - 1, #changed)
    local batch = {}
    for k = i, last do
      batch[#batch + 1] = changed[k]
    end
    store.transaction(function(tx)
      for _, file in ipairs(batch) do
        index_file(tx, file)
      end
    end)
    i = last + 1
  end
  if #removed > 0 then
    store.transaction(function(tx)
      for _, path in ipairs(removed) do
        store.delete_path(tx, path)
      end
    end)
  end
  return publish()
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
      owner = row.owner ~= "" and row.owner or nil,
      language = row.language,
    }
  end
  return out
end

---Collect literal reference lines of one query over indexed files.
---@param q string Literal text to search for on each line.
---@param limit integer Maximum number of reference records.
---@return table[] Dense list of refs wire records.
local function refs_records(q, limit)
  local out = {}
  if q == "" or limit < 1 then
    return out
  end
  local last = ""
  while #out < limit do
    local rows, more = store.refs_page(last)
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
    if not more then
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
  local counts = sync_index()
  return {
    status = counts.partial > 0 and "partial" or "complete",
    files = counts.files,
    records = counts.records,
    ["db-bytes"] = store.bytes(),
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
  local counts = sync_index()
  local status = counts.partial > 0 and "partial" or "complete"
  if action == "refs" then
    return {status = status, records = refs_records(q, limit), truncated = false}
  end
  local records = {}
  if action == "search" then
    if q ~= "" then
      records = to_records(store.search_records(q, limit))
    end
  elseif action == "sym" then
    if q ~= "" then
      records = to_records(store.sym_exact(q, limit))
      if #records == 0 then
        records = to_records(store.sym_contains(q, limit))
      end
    end
  elseif action == "file" then
    if q ~= "" then
      records = to_records(store.file_records(q, limit))
    end
  end
  if action == "export" then
    local rows = to_records(store.export_records(limit + 1))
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
    if not store.schema_ready() then
      return {
        status = "complete",
        state = "missing",
        files = 0,
        records = 0,
        ["db-bytes"] = store.bytes(),
        ["contract-version"] = CONTRACT,
      }
    end
    local meta = store.read_meta()
    local counts = store.summary()
    local state = "missing"
    if tostring(meta.state) == "ready" and tostring(meta.version) == VERSION then
      state = "stale"
      local scan = scan_workspace()
      local prints = fingerprint_paths(scan)
      local dbfiles = store.load_files()
      if files_fresh(scan, prints, dbfiles) then
        state = "fresh"
      end
    end
    return {
      status = "complete",
      state = state,
      files = counts.files,
      records = counts.records,
      ["db-bytes"] = store.bytes(),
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
_index_kotlin = {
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
