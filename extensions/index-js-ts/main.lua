-- File: "main.lua"

-- Reference workspace index provider extension for JavaScript and
-- TypeScript. The provider embeds the JavaScript and TypeScript analyzer
-- verbatim, scans the workspace through the restricted we.index.workspace
-- broker, stores files and records in its private we.index.db database and
-- answers the index contract operations build, query and status. Every host
-- reply is untrusted: rows are validated before they are written and every
-- DB statement uses positional parameters.
-- Permissions: index.

---Embedded JavaScript and TypeScript analyzer descriptor copied from the
---reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-js-ts.lua"

local ts = false
-- Shared bounded scanner for JS and TS. Source is data, never Lua code.
local closing = {['('] = ')', ['['] = ']', ['{'] = '}'}
local controls = {['if'] = true, ['while'] = true, ['for'] = true, ['with'] = true,
  ['switch'] = true, ['catch'] = true}
local regex_after = {
  ['='] = true, ['=>'] = true, ['('] = true, ['['] = true, ['{'] = true,
  [','] = true, [':'] = true, [';'] = true, ['!'] = true, ['?'] = true,
  ['+'] = true, ['-'] = true, ['*'] = true, ['/'] = true, ['%'] = true,
  ['&'] = true, ['|'] = true, ['^'] = true, ['~'] = true,
  ['=='] = true, ['!='] = true, ['<='] = true, ['>='] = true,
  ['<'] = true, ['>'] = true, ['return'] = true, ['throw'] = true,
  ['yield'] = true, ['case'] = true, ['void'] = true, ['typeof'] = true,
  ['delete'] = true, ['in'] = true, ['instanceof'] = true, ['of'] = true,
  ['else'] = true, ['do'] = true,
}
local two = {['=>'] = true, ['++'] = true, ['--'] = true, ['?.'] = true,
  ['=='] = true, ['!='] = true, ['<='] = true, ['>='] = true}
local function ident(text)
  return text and text:match('^[%a_$][%w_$]*$')
end

local function lex(src)
  local tokens, pos, line = {}, 1, 1
  local size = #src
  local first_byte = 1
  local eol = src:find('\n', 1, true)
  local function at(i) return src:sub(i, i) end
  local function advance(to)
    while eol and eol < to do
      if eol >= pos then line = line + 1 end
      eol = src:find('\n', eol + 1, true)
    end
    pos = to
  end
  local function quoted(quote)
    pos = pos + 1
    local special = '[\\\r\n' .. quote .. ']'
    while pos <= size do
      local i = src:find(special, pos)
      if not i then break end
      local ch = at(i)
      if ch == quote then pos = i + 1; return true end
      if ch ~= '\\' then return false end
      local next = src:sub(i+1, i+2) == '\r\n' and i+3 or i+2
      advance(next)
    end
    return false
  end
  local function regexp()
    local in_class = false
    pos = pos + 1
    while pos <= size do
      local ch = at(pos)
      if ch == '\r' or ch == '\n' then return false end
      if ch == '\\' then
        local next = at(pos+1)
        if next == '\r' or next == '\n' then return false end
        pos = pos + 1
      elseif ch == '/' and not in_class then
        pos = pos + 1
        while at(pos):match('%a') do pos = pos + 1 end
        return true
      elseif ch == '[' then in_class = true
      elseif ch == ']' then in_class = false end
      pos = pos + 1
    end
    return false
  end

  local scan
  local function template(depth)
    if depth > 16 then error('limit:interpolation') end
    pos = pos + 1
    while pos <= size do
      local i = src:find('[`$\\]', pos)
      if not i then return false end
      local ch = at(i)
      advance(i)
      if ch == '`' then pos = i + 1; return true end
      if ch == '$' and at(i+1) == '{' then
        pos = i + 2
        if not scan(depth, false) then return false end
      elseif ch == '\\' then advance(i + 2)
      else pos = i + 1 end
    end
    return false
  end

  -- Track slash context by delimiter and body role, not just the previous
  -- token. Keep a pending class/function header on its own delimiter frame
  -- so nested parameter defaults and heritage expressions cannot consume it.
  -- This is not a full JS/TS grammar (in particular, TS type syntax is bounded).
  scan = function(depth, visible)
    local stack, root, prev, before = {}, {}, nil, nil
    local previous_role, previous_line, prefix, async_expression
    local slash = true
    while pos <= size do
      local ch, next = at(pos), at(pos+1)
      if ch == '\n' then advance(pos+1)
      elseif ch:match('%s') then pos = pos + 1
      elseif (ch == '/' and next == '/') or (pos == first_byte and ch == '#' and next == '!') then
        pos = eol or size+1
      elseif ch == '/' and next == '*' then
        local stop = src:find('*/', pos+2, true)
        if not stop then return false end
        advance(stop+2)
      else
        local start, word, role, pair = line, ch, nil, nil
        if ch == '"' or ch == "'" then
          if not quoted(ch) then return false end
          word = '#literal'
        elseif ch == '`' then
          if not template(depth+1) then return false end
          word = '#template'
        elseif ch == '/' and slash then
          if not regexp() then return false end
          word = '#literal'
        elseif ch:match('[%w_$]') then
          local _, stop = src:find('^[%w_$]+', pos)
          if stop - pos >= 4096 then error('limit:field') end
          word = src:sub(pos, stop)
          pos = stop + 1
        else
          local double = ch .. next
          if two[double] then word = double end
          pos = pos + #word
        end
        local frame = stack[#stack] or root
        local member = prev == '.' or prev == '?.'
        local statements = frame == root and visible or frame.role == 'block' or frame.role == 'body'
        local statement = statements and (not prev or prev == ';' or prev == '{'
          or prev == '}' and (previous_role == 'block' or previous_role == 'class-decl')
          or prev == ')' and previous_role == 'control' or prev == 'else' or prev == 'do'
          or start > previous_line and not slash and not member and prev ~= ':')
        local declared = statement or prefix and (prev ~= 'async' or start == previous_line)
        local expression = slash or async_expression and start == previous_line
        prefix = declared and (word == 'export' or word == 'default' or word == 'async'
          or ts and (word == 'declare' or word == 'abstract'))
        async_expression = word == 'async' and slash and not declared and not member
        local head = frame.head
        if word == ')' or word == ']' or word == '}' then
          if frame == root then return not visible and word == '}' end
          if closing[frame.word] ~= word then return false end
          stack[#stack] = nil
          role, pair = frame.role, frame
          if role == 'parameters' then
            local parent = stack[#stack] or root
            parent.head.stage = 'body'
          end
        else
          if head then
            if ts and word == '<' then head.angles = head.angles + 1
            elseif head.angles > 0 then
              if word == '>' then head.angles = head.angles - 1 end
            elseif word == ';' or word == ',' or word == '=' or word == '=>'
              or word == ':' and head.stage ~= 'body' then
              frame.head, head = nil, nil
            elseif word == ':' and head.stage == 'body' then head.typed = true end
          end
          if not head and not member and (declared or expression)
            and (word == 'class' or word == 'function') then
            head = {kind = word, declared = declared, angles = 0, stage = 'header'}
            frame.head = head
          end
          if closing[word] then
            if #stack >= 128 then error('limit:stack') end
            if word == '(' then
              if head and head.kind == 'function' and head.stage == 'header' and head.angles == 0 then
                role = 'parameters'
              elseif controls[prev] and before ~= '.' and before ~= '?.' then role = 'control' end
            elseif word == '{' then
              if head and head.kind == 'class' and head.angles == 0 then
                role = head.declared and 'class-decl' or 'class-expr'
                frame.head = nil
              elseif head and head.stage == 'body' and head.angles == 0
                and not (head.typed and (prev == ':' or prev == '|' or prev == '&')) then
                role = head.declared and 'block' or 'body'
                frame.head = nil
              elseif prev == ')' and previous_role == 'control' or statement
                or prev == 'try' or prev == 'finally' or prev == 'catch' then role = 'block'
              elseif prev == '=>' or prev == ')' and not head then role = 'body' end
            end
          end
        end
        local token = {word = word, first = start, last = line, role = role}
        if visible then
          if #tokens >= 65536 then error('limit:tokens') end
          tokens[#tokens+1] = token
          token.index = #tokens
          if pair then pair.stop = token.index end
        end
        if closing[word] then stack[#stack+1] = token end
        slash = not member and regex_after[word] or word == ')' and role == 'control'
          or word == '}' and (role == 'block' or role == 'class-decl')
        before, prev, previous_role, previous_line = prev, word, role, line
      end
    end
    return visible and #stack == 0
  end

  if src:sub(1, 3) == string.char(239, 187, 191) then first_byte = 4 end
  pos = first_byte
  local complete = scan(0, true)
  return tokens, complete
end

local declaration = {['export'] = true, ['function'] = true, ['class'] = true,
  ['const'] = true, ['let'] = true, ['var'] = true, ['declare'] = true,
  ['interface'] = true, ['enum'] = true, ['type'] = true, ['@'] = true}
local modifier = {['export'] = true, ['default'] = true, ['declare'] = true,
  ['abstract'] = true, ['async'] = true, ['static'] = true, ['get'] = true,
  ['set'] = true, ['public'] = true, ['private'] = true, ['protected'] = true,
  ['override'] = true, ['readonly'] = true, ['accessor'] = true}
local incomplete = {['='] = true, ['=>'] = true, ['.'] = true, ['?.'] = true,
  ['?'] = true, [':'] = true, [','] = true, ['+'] = true, ['-'] = true,
  ['*'] = true, ['/'] = true, ['%'] = true, ['&'] = true, ['|'] = true,
  ['^'] = true, ['!'] = true, ['~'] = true, ['<'] = true, ['>'] = true,
  ['=='] = true, ['!='] = true, ['<='] = true, ['>='] = true,
  ['as'] = true, ['satisfies'] = true, ['extends'] = true, ['in'] = true,
  ['instanceof'] = true, ['new'] = true, ['typeof'] = true, ['void'] = true}

local function analyze(language, src, max_rows)
  ts = language == 'ts'
  local tokens, complete = lex(src)
  local rows = {}
  local limit = #tokens + 1
  local function word(i) return tokens[i] and tokens[i].word end
  local function step(i)
    local token = tokens[i]
    if not token then return i end
    if closing[token.word] then return token.stop and token.stop+1 end
    return i+1
  end
  local function new_line(i)
    return tokens[i] and tokens[i-1] and tokens[i].first > tokens[i-1].last
  end
  local function angle(i)
    local depth = 1
    i = i + 1
    while i < limit do
      local w = word(i)
      if w == '<' then
        if depth >= 128 then error('limit:type') end
        depth = depth + 1
      elseif w == '>' then
        depth = depth - 1
        if depth == 0 then return i+1 end
      elseif w == ';' then return nil end
      i = step(i)
      if not i then return nil end
    end
  end

  -- Find the end of a simple expression/type, including multiline chains
  -- and union types. Matched delimiter groups are skipped atomically.
  local function tail(i, bound, typed, body, arrow_return, initializer)
    local prev, last
    while i < bound do
      local w = word(i)
      if w == ';' or w == ',' or (arrow_return and w == '=>') or (initializer and w == '=')
        or (body and w == '{' and prev and not incomplete[prev]) then
        if last and not incomplete[prev] then return last, i end
        return nil, i
      end
      if last and new_line(i) and not incomplete[prev]
        and (declaration[w] or not (incomplete[w] or w == '(' or w == '[' or w == '#template')) then
        return last, i
      end
      local next
      if typed and w == '<' then next = angle(i) else next = step(i) end
      if not next or next > bound then return nil, i end
      last = next-1
      prev = word(last)
      if prev == 'instanceof' and (word(last-1) == '.' or word(last-1) == '?.') then prev = '#member' end
      if typed and (w == '<' or w == 'void') then prev = '#type' end
      i = next
    end
    if last and not incomplete[prev] and (bound < limit or complete) then return last, i end
    return nil, i
  end

  local function prefixes(i, member)
    while word(i) == '@' and ident(word(i+1)) do
      i = i+2
      while word(i) == '.' and ident(word(i+1)) do i = i+2 end
      if word(i) == '(' then
        i = step(i)
        if not i then return nil end
      end
    end
    while modifier[word(i)] and word(i+1) ~= '(' and word(i+1) ~= '<'
      and (member or word(i) ~= 'async' or not new_line(i+1)) do
      i = i+1
    end
    if member and word(i) == '*' then i = i+1 end
    return i
  end

  local function signature(i, bound, arrow_return)
    if ts and word(i) == '<' then i = angle(i) end
    if not i or word(i) ~= '(' then return nil end
    i = step(i)
    if not i then return nil end
    local last = i-1
    if ts and word(i) == ':' then
      last, i = tail(i+1, bound, true, not arrow_return, arrow_return)
      if not last then return nil end
    end
    return i, last
  end

  local function arrow(i, bound)
    if word(i) == 'async' and word(i+1) ~= '=>' and not new_line(i+1) then i = i+1 end
    if ts and word(i) == '<' then i = angle(i) end
    if not i then return nil end
    if word(i) == '(' then
      i = signature(i, bound, true)
    elseif ident(word(i)) then i = i+1
    else return nil end
    if not i or word(i) ~= '=>' or new_line(i) then return nil end
    local start = i+1
    if word(start) == '{' then return tokens[start].stop, true end
    local last, stop = tail(start, bound, false, false)
    if last and word(stop) == ';' then last = stop end
    return last, true
  end

  local function emit(kind, name, owner, first, last)
    if #rows >= max_rows then error('limit:rows') end
    rows[#rows+1] = {kind, name, owner, tokens[first].first, tokens[last].last}
  end

  local parse
  parse = function(i, bound, owner)
    while i < bound do
      local start = i
      local head = prefixes(i, owner ~= '')
      if not head then complete = false; return end
      local kind, name, last, members, recognized
      local w = word(head)
      local at = head+2
      if owner ~= '' then
        if ident(w) and (word(head+1) == '(' or ts and word(head+1) == '<') then
          kind, name, recognized = 'method', w, true
          at, last = signature(head+1, bound)
          if at and word(at) == '{' then last = tokens[at].stop
          elseif ts and at and word(at) == ';' then last = at
          else last = nil end
        end
      elseif w == 'class' or ts and (w == 'interface' or w == 'enum' or w == 'const' and word(head+1) == 'enum') then
        if w == 'const' then head = head+1; at = at+1; w = 'enum' end
        kind, name = w, word(head+1)
        if ident(name) then
          recognized = true
          while at and at < bound and word(at) ~= '{' and word(at) ~= ';' and not declaration[word(at)] do
            if ts and word(at) == '<' then at = angle(at) else at = step(at) end
          end
          if at and word(at) == '{' then last = tokens[at].stop; members = at+1 end
        elseif head+1 == bound then recognized = true end
      elseif w == 'function' then
        local ambient = false
        for prefix = start, head-1 do
          if word(prefix) == 'declare' then ambient = true end
        end
        local n = head+1
        if word(n) == '*' then n = n+1 end
        kind, name = 'func', word(n)
        if ident(name) or word(n) == '(' then
          local sig
          recognized = true
          at, sig = signature(ident(name) and n+1 or n, bound)
          if at and word(at) == '{' then last = tokens[at].stop
          elseif ts and at and word(at) == ';' then last = at
          elseif ts and ambient and at and (at == bound and complete or new_line(at)) then last = sig end
        elseif n == bound then recognized = true end
      elseif ts and w == 'type' and ident(word(head+1)) then
        kind, name, recognized = 'type', word(head+1), true
        if word(at) == '<' then at = angle(at) end
        if at and word(at) == '=' then
          local stop
          last, stop = tail(at+1, bound, true, false)
          if last and word(stop) == ';' then last = stop end
        end
      elseif (w == 'const' or w == 'let' or w == 'var') and ident(word(head+1)) then
        kind, name = 'arrow', word(head+1)
        if ts and word(at) == ':' then
          local annotation
          annotation, at = tail(at+1, bound, true, false, false, true)
          if not annotation then recognized = true end
        end
        if not recognized and word(at) == '=' then
          if at+1 == bound or word(at+1) == ';' or word(at+1) == ',' then
            recognized = true
          else
            last, recognized = arrow(at+1, bound)
          end
        end
      end

      if last and last < bound then
        if ident(name) then emit(kind, name, owner, start, last) end
        if kind == 'class' then parse(members, last, name) end
        i = last+1
      elseif recognized then
        complete = false
        return
      elseif w == '{' and tokens[head].stop then
        i = tokens[head].stop+1
      else
        local _, stop = tail(start, bound, false, false)
        if stop == start and (word(stop) == ';' or word(stop) == ',') then i = stop+1
        elseif stop > start then i = stop
        else return end
      end
    end
  end
  parse(1, limit, '')
  return complete and 'complete' or 'partial', rows
end

return {
  contract = 1,
  id = "js-ts",
  version = 1,
  languages = {
    js = {
      extensions = { "js", "cjs", "mjs" },
      kinds = { "func", "method", "class", "arrow" },
    },
    ts = {
      extensions = { "ts" },
      kinds = { "func", "method", "class", "arrow", "interface", "type", "enum" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-js-ts.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "js-ts"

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
_index_js_ts = {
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
