-- File: "main.lua"

-- Reference workspace index provider extension for C#.
-- The provider embeds the C# analyzer, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded C# analyzer descriptor.
---@type table
local analyzer = (function()
-- File: "idx-csharp.lua"

local close_for = {['(']=')', ['[']=']', ['{']='}'}
local closing = {[')']=true, [']']=true, ['}']=true}
local modifiers = {
  public=true, private=true, internal=true, protected=true, static=true,
  abstract=true, sealed=true, partial=true, file=true, unsafe=true, new=true,
  virtual=true, override=true, async=true, extern=true, readonly=true,
}
local type_scope = {class=true, interface=true, struct=true, record=true}
local non_type = {
  ['return']=true, ['throw']=true, ['if']=true, ['else']=true, ['for']=true,
  ['foreach']=true, ['while']=true, ['switch']=true, ['using']=true,
  ['lock']=true, ['fixed']=true, ['catch']=true, ['await']=true,
  ['yield']=true, ['event']=true, ['delegate']=true, ['operator']=true,
  ['new']=true, ['var']=true, ['record']=true,
}
local accessors = {get=true, set=true, init=true, public=true, private=true, internal=true, protected=true, ['[']=true}
local max_depth = 32

local function identifier_byte(b)
  return b and (b >= 128 or b == 95 or (b >= 65 and b <= 90) or (b >= 97 and b <= 122))
end

local function digit(b)
  return b and b >= 48 and b <= 57
end

local function lexer(src)
  local pos, line, bad = 1, 1, false
  local byte, sub, find = string.byte, string.sub, string.find
  if byte(src, 1) == 239 and byte(src, 2) == 187 and byte(src, 3) == 191 then pos = 4 end

  local function advance(next_pos)
    while pos < next_pos do
      if byte(src, pos) == 10 then line = line+1 end
      pos = pos+1
    end
  end

  local function run(at, b)
    local i = at
    while byte(src, i) == b do i = i+1 end
    return i-at
  end

  local function comment()
    local pair = sub(src, pos, pos+1)
    if pair == '//' then
      pos = find(src, '\n', pos+2, true) or #src+1
    elseif pair == '/*' then
      local last = find(src, '*/', pos+2, true)
      if last then advance(last+2) else bad = true end
    else
      return false
    end
    return true
  end

  local literal
  local function hole(width, recursion)
    local depth = 0
    while not bad and pos <= #src do
      local b = byte(src, pos)
      if b == 125 then
        if depth > 0 then
          depth = depth-1
          pos = pos+1
        elseif run(pos, b) >= width then
          pos = pos+width
          return
        else
          break
        end
      elseif b == 123 then
        depth = depth+1
        if depth > 256 then error('limit:stack') end
        pos = pos+1
      elseif not comment() and not literal(recursion+1) then
        advance(pos+1)
      end
    end
    bad = true
  end

  literal = function(recursion)
    local i, dollars, verbatim = pos, 0, false
    if byte(src, i) == 64 then verbatim = true; i = i+1 end
    if byte(src, i) == 36 then
      dollars = run(i, 36)
      i = i+dollars
    end
    if not verbatim and byte(src, i) == 64 then verbatim = true; i = i+1 end
    local quote = byte(src, i)
    if quote ~= 34 and not (quote == 39 and i == pos) then return false end
    if recursion > max_depth then error('limit:interpolation') end
    local width = 1
    if quote == 34 and not verbatim then
      local quotes = run(i, quote)
      if quotes >= 3 then width = quotes end
    end
    pos = i+width
    while not bad and pos <= #src do
      local b = byte(src, pos)
      if b == quote then
        if width > 1 then
          local quotes = run(pos, quote)
          pos = pos+quotes
          if quotes >= width then return true end
        elseif verbatim and byte(src, pos+1) == quote then
          pos = pos+2
        else
          pos = pos+1
          return true
        end
      elseif dollars > 0 and b == 123 then
        if width > 1 then
          local braces = run(pos, b)
          pos = pos+braces
          if braces >= dollars then hole(dollars, recursion) end
        elseif byte(src, pos+1) == 123 then
          pos = pos+2
        else
          pos = pos+1
          hole(1, recursion)
        end
      elseif width == 1 and not verbatim and b == 92 then
        local next_byte = byte(src, pos+1)
        if not next_byte or next_byte == 10 or next_byte == 13 then break end
        pos = pos+2
      elseif width == 1 and not verbatim and (b == 10 or b == 13) then
        break
      else
        advance(pos+1)
      end
    end
    bad = true
    return true
  end

  local function next_token()
    while not bad and pos <= #src do
      local b, start, first = byte(src, pos), pos, line
      if b == 32 or (b >= 9 and b <= 13) then
        advance(pos+1)
      elseif comment() then
        -- Already consumed.
      elseif b == 35 then
        local last = find(src, '\n', pos+1, true) or #src+1
        local directive = sub(src, pos+1, last-1):match('^%s*(%a+)')
        -- No project defines are available in the VM. Stop before either branch.
        if directive == 'if' or directive == 'elif' or directive == 'else' or directive == 'endif' then
          bad = true
        end
        pos = last
      elseif literal(1) then
        if not bad then return {'literal', first, line} end
      elseif identifier_byte(b) or (b == 64 and identifier_byte(byte(src, pos+1))) then
        pos = pos+1
        while identifier_byte(byte(src, pos)) or digit(byte(src, pos)) do pos = pos+1 end
        return {sub(src, start, pos-1), first, line, true}
      else
        pos = pos+1
        if b == 61 and byte(src, pos) == 62 then pos = pos+1 end
        return {sub(src, start, pos-1), first, line}
      end
    end
  end
  return next_token, function() return bad, line end
end

local function word(header, i)
  local token = header[i]
  return token and token[1]
end

local function name_at(header, i)
  local token = header[i]
  if token and token[4] then return token[1]:gsub('^@', '') end
end

local function declaration(h, scope, delimiter)
  local first = 1
  while word(h, first) == '[' do first = first+1 end
  local keyword = first
  while modifiers[word(h, keyword)] do keyword = keyword+1 end
  if word(h, keyword) == 'ref' and word(h, keyword+1) == 'struct' then keyword = keyword+1 end
  local kind = word(h, keyword)
  if kind == 'namespace' and scope ~= 'type' and (delimiter == '{' or delimiter == ';') then
    local name = name_at(h, keyword+1)
    if not name then return end
    for i = keyword+2, #h, 2 do
      local part = name_at(h, i+1)
      if word(h, i) ~= '.' or not part then return end
      name = name .. '.' .. part
    end
    return kind, name
  end
  -- A using alias is headed by `using`, not the contextual keyword `record`.
  if kind == 'record' then
    if delimiter == '{' or delimiter == ';' then
      local name_pos = keyword+1
      local form = word(h, name_pos)
      if form == 'class' or form == 'struct' then name_pos = name_pos+1 end
      local suffix = word(h, name_pos+1) or delimiter
      if suffix == '(' or suffix == '{' or suffix == '<' or suffix == ':' or suffix == ';' then
        return kind, name_at(h, name_pos)
      end
    end
  elseif type_scope[kind] or kind == 'enum' then
    if delimiter == '{' then return kind, name_at(h, keyword+1) end
    return
  end
  local delegate = kind == 'delegate' and delimiter == ';' and word(h, keyword+1) ~= '*'
  if delegate then
    keyword = keyword+1
  elseif not kind or non_type[kind] or kind == '~' then
    return
  end
  -- Match a return type and name before the parameter group, allowing a
  -- generic method suffix. Do not confuse a qualified call with a name.
  for i = keyword+1, #h do
    local token = word(h, i)
    if token == '=' then return end
    if token == '(' then
      local j = i-1
      if word(h, j) == '>' then
        local depth = 1
        j = j-1
        while j >= keyword and depth > 0 do
          local part = word(h, j)
          if part == '>' then depth = depth+1 end
          if part == '<' then depth = depth-1 end
          j = j-1
        end
      end
      local name = name_at(h, j)
      local preceding = word(h, j-1)
      local suffix = word(h, i+1)
      -- A simple interface qualifier follows the return type in a type body.
      local before_qualifier = word(h, j-3)
      local explicit = scope == 'type' and delimiter ~= ';' and preceding == '.' and j-2 > keyword and
        name_at(h, j-2) and (name_at(h, j-3) or before_qualifier == '>' or before_qualifier == ']' or
          before_qualifier == '?' or before_qualifier == '*')
      if name and j > keyword and (explicit or (preceding ~= '.' and preceding ~= ':')) and
          not non_type[word(h, j)] and (not suffix or suffix == 'where') and
          (delegate or delimiter ~= ';' or scope == 'type') then
        if delegate then return 'delegate', name end
        if scope == 'type' then return 'method', name end
        if scope == 'root' then return 'func', name end
        return
      end
    end
  end
  if scope == 'type' and (delimiter == '{' or delimiter == '=>') then
    local name = name_at(h, #h)
    if name and #h > keyword and word(h, #h-1) ~= '.' then
      return 'property', name
    end
  end
end

local function analyze(language, src, max_rows)
  local next_token, state = lexer(src)
  local token = next_token()
  local rows, candidates, partial = {}, 0, false

  local function take()
    local current = token
    token = next_token()
    return current
  end

  local function group(opening)
    local stack = {close_for[opening or take()[1]]}
    while token do
      local text = token[1]
      if close_for[text] then
        if #stack >= 256 then error("limit:stack") end
        stack[#stack+1] = close_for[text]
      elseif closing[text] then
        if text ~= stack[#stack] then return end
        stack[#stack] = nil
        if #stack == 0 then return take()[3] end
      end
      take()
    end
  end

  local function expression()
    if not token or token[1] == ';' then return end
    while token and token[1] ~= ';' do
      if close_for[token[1]] then
        if not group() then return end
      elseif closing[token[1]] then
        return
      else
        take()
      end
    end
    if token then return take()[3] end
  end

  local function row(kind, name, owner, first)
    candidates = candidates+1
    if candidates > max_rows then error('limit:rows') end
    local entry = {kind, name, owner, first}
    rows[candidates] = entry
    return entry
  end

  local function scope(kind, owner, depth)
    if depth > max_depth then error('limit:scope') end
    local h, file_namespace = {}, nil
    while token do
      local text = token[1]
      if text == '}' then
        if depth == 0 or #h > 0 then partial = true; return end
        return take()[3]
      elseif text == '{' or text == ';' or text == '=>' then
        local tag, name = declaration(h, kind, text)
        local first = h[1] and h[1][2]
        if not name then tag = nil end
        if text == '{' then
          if tag == 'namespace' or type_scope[tag] then
            local entry = row(tag, name, owner, first)
            take()
            local child = 'type'
            if tag == 'namespace' then child = 'namespace' end
            entry[5] = scope(child, name, depth+1)
            if not entry[5] then partial = true; return end
          else
            -- Accessor blocks are the only brace-form properties in this slice.
            local entry
            take()
            if tag == 'property' and (not token or not accessors[token[1]]) then tag = nil end
            if tag then entry = row(tag, name, owner, first) end
            local last = group('{')
            if last and token and token[1] == '=' then
              take()
              last = expression()
            end
            if not last then partial = true; return end
            if entry then entry[5] = last end
          end
        elseif text == '=>' then
          local entry
          if tag then entry = row(tag, name, owner, first) end
          take()
          local last = expression()
          if not last then partial = true; return end
          if entry then entry[5] = last end
        else
          local last = take()[3]
          if tag == 'namespace' and depth == 0 and not file_namespace then
            file_namespace = row(tag, name, owner, first)
            kind, owner = 'namespace', name
          elseif tag == 'method' or tag == 'record' or tag == 'delegate' then
            row(tag, name, owner, first)[5] = last
          end
        end
        h = {}
      elseif close_for[text] then
        local opening = token
        if not group() then partial = true; return end
        h[#h+1] = opening
      elseif closing[text] then
        partial = true
        return
      else
        h[#h+1] = take()
      end
      if #h > 4096 then error('limit:header') end
    end
    local bad, last_line = state()
    if depth ~= 0 or #h > 0 or bad then
      partial = true
    elseif file_namespace then
      file_namespace[5] = last_line
      if src:sub(-1) == '\n' then file_namespace[5] = last_line-1 end
    end
  end

  scope('root', '', 0)
  local confirmed = {}
  for i = 1, candidates do
    if rows[i][5] then confirmed[#confirmed+1] = rows[i] end
  end
  if partial then return 'partial', confirmed end
  return 'complete', confirmed
end

return {
  contract = 1,
  id = "csharp",
  version = 3,
  languages = {
    csharp = {
      extensions = { "cs" },
      kinds = { "func", "method", "namespace", "class", "interface", "property",
        "enum", "struct", "record", "delegate" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-csharp.lua"
end)()

---Private index database layer: schema, SQL statements and transactions.
---@type table
local store = require("store")

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "csharp"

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
_index_csharp = {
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
