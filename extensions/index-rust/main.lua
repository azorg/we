-- File: "main.lua"

-- Reference workspace index provider extension for Rust.
-- The provider embeds the Rust analyzer, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded Rust analyzer descriptor copied from the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-rust.lua"

local max_depth = 256
local max_field = 4096
local closing = {['(']=')', ['[']=']', ['{']='}'}
local closer = {[')']=true, [']']=true, ['}']=true}
local keywords = {}
for word in string.gmatch([[as async await break const continue crate dyn else enum extern false fn
  for if impl in let loop match mod move mut pub ref return self Self static struct super trait true
  type unsafe use where while abstract become box do final macro override priv try typeof
  unsized virtual yield]], '%S+') do keywords[word] = true end

-- The host guarantees UTF-8. Non-ASCII bytes are kept together with identifier
-- bytes; Unicode XID and edition-specific keyword validity are not checked.
local function ident_start(b)
  return b and (b == 95 or b >= 128 or b >= 65 and b <= 90 or b >= 97 and b <= 122)
end

local function digit(b)
  return b and b >= 48 and b <= 57
end

local function lexer(src)
  local byte, sub, find = string.byte, string.sub, string.find
  local limit = #src
  local pos, line = 1, 1
  local broken = false
  if byte(src, 1) == 239 and byte(src, 2) == 187 and byte(src, 3) == 191 then pos = 4 end
  if sub(src, pos, pos+1) == '#!' then
    local i = pos+2
    while byte(src, i) == 32 or byte(src, i) == 9 do i = i+1 end
    if byte(src, i) ~= 91 then pos = find(src, '\n', i, true) or limit+1 end
  end

  local function step()
    if byte(src, pos) == 10 then line = line+1 end
    pos = pos+1
  end

  local function word_end(i)
    local b = byte(src, i)
    while ident_start(b) or digit(b) do
      i = i+1
      b = byte(src, i)
    end
    return i
  end

  local function quoted(quote, multiline)
    pos = pos+1
    while pos <= limit do
      local b = byte(src, pos)
      if b == quote then pos = pos+1; return true end
      if not multiline and (b == 10 or b == 13) then break end
      if b == 92 then pos = pos+1 end
      step()
    end
    broken = true
  end

  local function raw_body(open, hashes)
    local suffix = '"' .. string.rep('#', hashes)
    pos = open+1
    while pos <= limit do
      if byte(src, pos) == 34 and sub(src, pos, pos+hashes) == suffix then
        pos = pos+hashes+1
        return true
      end
      step()
    end
    broken = true
  end

  local function block_comment()
    local depth = 1
    pos = pos+2
    while pos <= limit do
      local b, n = byte(src, pos), byte(src, pos+1)
      if b == 47 and n == 42 then
        depth = depth+1
        if depth > max_depth then error('comment depth limit') end
        pos = pos+2
      elseif b == 42 and n == 47 then
        depth = depth-1
        pos = pos+2
        if depth == 0 then return true end
      else step() end
    end
    broken = true
  end

  return function()
    while not broken and pos <= limit do
      local start, first = pos, line
      local b, n = byte(src, pos), byte(src, pos+1)
      if b == 32 or b >= 9 and b <= 13 then
        step()
      elseif b == 47 and n == 47 then
        local doc = byte(src, pos+2) == 47 and byte(src, pos+3) ~= 47
        pos = find(src, '\n', pos+2, true) or limit+1
        if doc then return {'doc', first} end
      elseif b == 47 and n == 42 then
        local fourth = byte(src, pos+3)
        local doc = byte(src, pos+2) == 42 and fourth ~= 42 and fourth ~= 47
        if block_comment() and doc then return {'doc', first} end
      elseif b == 34 or (b == 98 or b == 99) and n == 34 then
        if b ~= 34 then pos = pos+1 end
        if quoted(34, true) then return {b == 34 and 'string' or 'literal', first} end
      elseif b == 39 or b == 98 and n == 39 then
        local word = b == 39 and ident_start(n) and word_end(pos+1)
        if word and byte(src, word) ~= 39 then
          pos = word
          return {'lifetime', first}
        end
        if b ~= 39 then pos = pos+1 end
        if quoted(39, false) then return {'literal', first} end
      elseif ident_start(b) then
        local raw = b == 114 and pos or (b == 98 or b == 99) and n == 114 and pos+1
        local open = raw and raw+1
        if open then
          while byte(src, open) == 35 do open = open+1 end
        end
        if open and byte(src, open) == 34 then
          local hashes = open-raw-1
          if hashes > 255 then error('raw delimiter limit') end
          if raw_body(open, hashes) then return {b == 114 and 'string' or 'literal', first} end
        else
          local raw_id = b == 114 and n == 35 and ident_start(byte(src, pos+2))
          if raw_id then start = start+2 end
          pos = word_end(start+1)
          local name = sub(src, start, pos-1)
          if not raw_id and keywords[name] then return {name, first} end
          return {'id', first, name}
        end
      elseif digit(b) then
        pos = word_end(pos+1)
        return {'literal', first}
      else
        local token = sub(src, pos, pos+1)
        if token ~= '->' and token ~= '::' and token ~= '=>' and token ~= '!=' then
          token = sub(src, pos, pos)
        end
        pos = pos+#token
        return {token, first}
      end
    end
    return {broken and 'broken' or 'eof', line}
  end
end

local item_kinds = {fn='func', mod='module', struct='struct', enum='enum', trait='trait',
  type='type', const='const', static='var', union='union', macro_rules='macro'}
local modifiers = {async=true, const=true, unsafe=true, extern=true, ['pub']=true}
local incomplete_tail = {['->']=true, ['::']=true, [':']=true, ['=']=true, ['+']=true, ['&']=true,
  ['*']=true, ['!']=true, ['for']=true, ['where']=true}

-- Scan item boundaries, not types or expressions in full. Groups in signatures,
-- attributes, and macros are opaque; no cfg evaluation or macro expansion.
local function analyze(language, src, max_rows)
  local next_token = lexer(src)
  local current = next_token()
  local stack, rows = {{owner='', scope='root'}}, {}
  local t = current[1]
  local previous, lookahead
  local partial = false

  local function advance()
    previous = t
    current = lookahead or next_token()
    lookahead = nil
    t = current[1]
  end

  local function peek()
    lookahead = lookahead or next_token()
    return lookahead[1]
  end

  local function breaks_header(token)
    -- const can occur in pointer types; weak keywords remain identifiers.
    return item_kinds[token] and token ~= 'fn' and token ~= 'const'
  end

  local function live()
    return t ~= 'eof' and t ~= 'broken'
  end

  local function bound(depth)
    if #stack-1+depth > max_depth then error('nesting limit') end
  end

  local function group(extra)
    local ends = {closing[t]}
    bound(extra+1)
    advance()
    while #ends > 0 and live() do
      if closing[t] then
        ends[#ends+1] = closing[t]
        bound(extra+#ends)
      elseif closer[t] then
        if t ~= ends[#ends] then return false end
        ends[#ends] = nil
        if #ends == 0 then
          local last = current[2]
          advance()
          return true, last
        end
      end
      advance()
    end
    return false
  end

  -- In type headers (not in expressions), balance generic arguments along
  -- with ordinary delimiter groups. The lexer keeps -> separate from >.
  local function angles()
    local depth = 1
    bound(depth)
    advance()
    while depth > 0 and live() do
      if closing[t] then
        if not group(depth) then return false end
      elseif closer[t] or t == ';' then return false
      else
        if t == '<' then depth = depth+1; bound(depth)
        elseif t == '>' then depth = depth-1 end
        advance()
      end
    end
    return depth == 0
  end

  local function push(scope, owner, row)
    bound(1)
    stack[#stack+1] = {scope=scope, owner=owner, row=row}
    advance()
  end

  local function add(kind, name, owner, first, last)
    if #rows >= max_rows then error('row limit') end
    if #name > max_field or #owner > max_field then error('field limit') end
    local row = {kind, name, owner, first, last}
    rows[#rows+1] = row
    return row
  end

  local function type_macro()
    advance()
    return closing[t] and group(0)
  end

  local function header_tail(value_item)
    local last, initializer
    while live() and t ~= ';' and (t ~= '{' or initializer) do
      if closer[t] or breaks_header(t) or (t == '>' and not initializer) then return false end
      if t == 'fn' then
        -- A function pointer type is not a function declaration.
        advance()
        if t ~= '(' or not group(0) then return false end
        last = 'type'
      elseif t == '!' and last == 'id' then
        if not type_macro() then return false end
        last = 'type'
      elseif t == '<' and not initializer then
        if not angles() then return false end
        last = 'type'
      elseif closing[t] then
        if not group(0) then return false end
        last = 'type'
      else
        if value_item and t == '=' then initializer = true end
        last = t
        advance()
      end
    end
    return live() and (not incomplete_tail[last] or last == '!')
  end

  local function named(first)
    local kind = item_kinds[t == 'id' and current[3] or t]
    local scope = stack[#stack]
    advance()
    if kind == 'var' and t == 'mut' then advance() end
    if t ~= 'id' then return false end
    local name = current[3]
    advance()
    if kind == 'module' then
      if t ~= '{' and t ~= ';' then return false end
    else
      if t == '<' and not angles() then return false end
      if kind == 'func' then
        if t ~= '(' or not group(0) then return false end
        if t ~= '->' and t ~= 'where' and t ~= '{' and t ~= ';' then return false end
        -- fn(...) and impl Trait can occur in return types.
        if scope.scope == 'impl' or scope.scope == 'trait' then kind = 'method' end
      end
      local value_item = kind == 'const' or kind == 'var'
      if not header_tail(value_item) then return false end
      if (value_item or kind == 'type') and t ~= ';' then return false end
    end
    if t == ';' then
      if kind == 'enum' or kind == 'trait' or kind == 'union' or kind == 'func' and scope.scope ~= 'extern' then return false end
      if kind ~= 'const' or name ~= '_' then add(kind, name, scope.owner, first, current[2]) end
      advance()
    elseif kind == 'enum' or kind == 'struct' or kind == 'union' then
      local ok, last = group(0)
      if not ok then return false end
      add(kind, name, scope.owner, first, last)
    else
      push(kind, name, add(kind, name, scope.owner, first))
    end
    return true
  end

  -- Use the final segment of an impl target path, not the trait name or
  -- generic arguments. Anonymous targets fall back to the enclosing owner.
  local function implementation()
    advance()
    if t == '<' and not angles() then return false end
    local name, take_name, seen, tail = nil, true, false
    while live() and t ~= '{' and t ~= 'where' do
      if t == ';' or closer[t] or t == '>' or breaks_header(t) then return false end
      if t == 'fn' then
        advance()
        if t ~= '(' or not group(0) then return false end
        take_name, seen, tail = false, true, 'type'
      elseif t == '!' and tail == 'id' then
        if not type_macro() then return false end
        name, tail = nil, 'type'
      elseif t == '<' then
        if not angles() then return false end
        tail = 'type'
      elseif closing[t] then
        if not group(0) then return false end
        if take_name then name = nil end
        seen, take_name, tail = true, false, 'type'
      else
        if t == 'for' then
          name, take_name, seen = nil, true, false
        elseif t == '::' then take_name = true
        elseif take_name and (t == 'id' or t == 'Self') then
          name, take_name, seen = current[3] or t, false, true
        end
        tail = t
        advance()
      end
    end
    if not seen or incomplete_tail[tail] then return false end
    if t == 'where' and not header_tail() then return false end
    if t ~= '{' then return false end
    push('impl', name or stack[#stack].owner)
    return true
  end

  local function is_union()
    return t == 'id' and current[3] == 'union' and peek() == 'id'
  end

  local function prefixes(first)
    local external = false
    while modifiers[t] or t == 'id' and current[3] == 'default' do
      if t == 'const' and peek() == 'id' then break end
      local prefix = t
      advance()
      if prefix == 'pub' and t == '(' then
        if not group(0) then return false end
      elseif prefix == 'extern' then
        external = true
        if t == 'string' then advance() end
      end
    end
    if item_kinds[t] or is_union() then return named(first) end
    if t == 'impl' then return implementation() end
    if external and t == '{' then
      push('extern', stack[#stack].owner)
      return true
    end
    return live() and not closer[t], false
  end

  local boundary, first = true
  local previous_name, macro_first
  while live() do
    local scope = stack[#stack]
    if t ~= '!' and t ~= 'id' and t ~= 'try' then previous_name = nil end
    if t == 'doc' then
      if boundary then first = first or current[2] end
      advance()
    elseif t == '#' then
      local start = current[2]
      advance()
      local inner = t == '!'
      if inner then advance() end
      if t == '[' then
        if not group(0) then partial = true; break end
        if boundary and not inner then first = first or start end
      else partial = true; break end
    elseif boundary and (item_kinds[t] or t == 'impl' or modifiers[t] or is_union()) then
      local ok, handled = prefixes(first or current[2])
      if not ok then partial = true; break end
      first = nil
      boundary = handled ~= false
    elseif t == '}' then
      if #stack == 1 or first then partial = true; break end
      if scope.row then scope.row[5] = current[2] end
      stack[#stack] = nil
      boundary = true
      advance()
    elseif t == '{' then
      push('block', scope.owner)
      boundary, first = true, nil
    elseif closing[t] then
      if not group(0) then partial = true; break end
      boundary, first = false, nil
    elseif closer[t] then partial = true; break
    elseif t == '!' and previous_name then
      -- Macro token trees can contain item-shaped tokens without declaring items.
      advance()
      local name
      if previous_name == 'macro_rules' and t == 'id' then
        name = current[3]
        advance()
      end
      if closing[t] then
        boundary = t == '{'
        local ok, last = group(0)
        if not ok then partial = true; break end
        if name and macro_first then
          if not boundary then
            if t ~= ';' then partial = true; break end
            last = current[2]
          end
          add(item_kinds.macro_rules, name, scope.owner, macro_first, last)
        end
      elseif name and macro_first then partial = true; break
      else boundary = false end
      previous_name, first, macro_first = nil, nil, nil
    else
      previous_name = (t == 'id' and current[3]) or (t == 'try' and t)
      macro_first = boundary and previous_name == 'macro_rules' and (first or current[2]) or nil
      boundary, first = t == ';', nil
      advance()
    end
  end

  local confirmed = {}
  for i = 1, #rows do
    if rows[i][5] then confirmed[#confirmed+1] = rows[i] end
  end
  if partial or previous == '=' or #stack > 1 or first or t == 'broken' then return 'partial', confirmed end
  return 'complete', confirmed
end

return {
  contract = 1,
  id = "rust",
  version = 3,
  languages = {
    rust = {
      extensions = { "rs" },
      kinds = { "func", "method", "module", "struct", "enum", "trait", "type", "const", "var", "union", "macro" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-rust.lua"
end)()

---Private index database layer: schema, SQL statements and transactions.
---@type table
local store = require("store")

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "rust"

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
_index_rust = {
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
