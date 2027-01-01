-- File: "main.lua"

-- Reference workspace index provider extension for Bash.
-- The provider embeds the Bash analyzer, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded Bash analyzer descriptor copied from the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-bash.lua"
local function source_path(line)
  local arg = line:match("^%s*source%s+(.+)$")
  if not arg then return nil end
  local path, rest = arg:match([[^"([%w_./-]+)"(.*)$]])
  if not path then path, rest = arg:match("^'([%w_./-]+)'(.*)$") end
  if not path then path, rest = arg:match("^([%w_./-]+)(.*)$") end
  if path and (rest == "" or rest:match("^[%s;]")) then return path end
end

local function heredoc_word(line, pos)
  local flag, start = line:match("^<<(%-?)%s*()", pos)
  local parts, quote, from, i = {}, nil, start, start
  -- Join simple word fragments without expanding them. In double quotes,
  -- Bash removes backslashes only before $, `, ", and \ (or a newline).
  while i <= #line do
    local ch = line:sub(i, i)
    local next_ch = line:sub(i+1, i+1)
    if ch == quote or (not quote and (ch == "'" or ch == '"')) then
      parts[#parts+1] = line:sub(from, i-1)
      if quote then quote = nil else quote = ch end
      from = i+1
    elseif ch == "\\" and quote ~= "'" and
        (not quote or next_ch == "$" or next_ch == "`" or next_ch == '"' or next_ch == "\\") then
      if next_ch == "" then return end
      parts[#parts+1] = line:sub(from, i-1)
      from, i = i+1, i+1
    elseif not quote then
      if ch:match("[%s;&|()<>]") then break end
      if not ch:match("[%w_./:-]") then return end
    end
    i = i+1
  end
  if not quote and i > start then
    parts[#parts+1] = line:sub(from, i-1)
    return table.concat(parts), flag == "-", i
  end
end

local declaration_commands = {export = true, readonly = true, ["local"] = true, declare = true}

-- Recognize the first assignment even with a compound value. Only walk past
-- simple unquoted values, since masked shell words may contain spaces.
local function declaration_assignments(line, visible, emit, line_no)
  local command, pos = line:match("^[ \t]*([%a_][%w_]*)[ \t]+()")
  if not declaration_commands[command] then return end
  while true do
    local flags, after = line:match("^[+-]([%a]+)[ \t]+()", pos)
    if not flags then
      pos = line:match("^%-%-[ \t]+()", pos) or pos
      break
    end
    if flags:find("f", 1, true) then return end
    pos = after
  end
  while pos do
    local key, value = visible:match("^([%a_][%w_]*)=()", pos)
    if not key then break end
    emit("var", key, line_no, line_no)
    pos = line:match("^[%w_./:+%-]*[ \t]+()", value)
  end
end

local function bash(src, max_rows)
  local name, first, quote
  local heredocs, head = {}, 1
  local substitutions = {}
  local depth, arithmetic, result = 0, 0, {}
  local lineNo = 0
  local function emit(kind, symbol, first_line, last_line)
    if #result >= max_rows then error("row limit") end
    result[#result+1] = {kind, symbol, "", first_line, last_line}
  end
  local pos=1
  while pos<=#src do
    local nextLine=src:find(string.char(10),pos,true) or (#src+1)
    local raw=src:sub(pos,nextLine-1)
    pos=nextLine+1
    lineNo = lineNo + 1
    local line = raw:gsub("\r$", "")
    local pending = heredocs[head]
    if pending then
      if pending[2] then line = line:gsub("^\t+", "") end
      if line == pending[1] then
        head = head + 1
        if head > #heredocs then heredocs, head = {}, 1 end
      end
    elseif raw ~= "" then
      -- A blank line changes no scanner state outside a pending heredoc.
      local literal_source
      local command_line = not quote and arithmetic == 0 and #substitutions == 0
      if not quote and not name then literal_source = source_path(line) end
      local visible, pieces, offset, i = {}, {}, 0, 1
      -- Mask a simple, same-line arithmetic shift in command position. Bare
      -- (( is not enough: adjacent subshells can contain a real heredoc.
      local after_shift = not quote and
        line:match("^[ \t]*%(%([ \t]*[%a_][%w_]*[ \t]*<<[ \t]*%d+[ \t]*%)%)()")
      if after_shift then
        pieces[1], offset, i = "x", after_shift-1, after_shift
      end
      while i <= #line do
        local ch = line:sub(i,i)
        if ch == string.char(92) and quote ~= "'" then
          visible[i-offset], visible[i+1-offset], i = " ", " ", i+1
        elseif arithmetic > 0 then
          if ch == '(' then
            if arithmetic >= 4096 then error('nesting limit') end
            arithmetic = arithmetic + 1
          elseif ch == ')' then arithmetic = arithmetic - 1 end
          visible[i-offset] = ' '
        elseif quote ~= "'" and line:sub(i,i+2) == '$((' then
          -- Arithmetic expansion is a delimiter group; its shifts are not
          -- heredoc redirections, including inside command substitutions.
          arithmetic = 2
          visible[i-offset], visible[i+1-offset], visible[i+2-offset] = ' ', ' ', ' '
          i = i + 2
        elseif quote ~= "'" and quote ~= '`' and line:sub(i,i+1) == '$(' then
          if #substitutions >= 4096 then error('nesting limit') end
          substitutions[#substitutions+1] = {quote, 1}
          quote = nil
          visible[i-offset], visible[i+1-offset] = ' ', ' '
          i = i + 1
        elseif quote then
          if ch == quote then quote = nil end
          visible[i-offset] = " "
        elseif ch == "'" or ch == '"' or ch == "`" then
          quote, visible[i-offset] = ch, " "
        elseif ch == "#" and (i == 1 or line:sub(i-1,i-1):match("[%s;]")) then
          break
        elseif #substitutions > 0 and (ch == '(' or ch == ')') then
          local frame = substitutions[#substitutions]
          if ch == '(' then
            if frame[2] >= 4096 then error('nesting limit') end
            frame[2] = frame[2] + 1
          else
            frame[2] = frame[2] - 1
            if frame[2] == 0 then quote = frame[1]; substitutions[#substitutions] = nil end
          end
          visible[i-offset] = ' '
        elseif line:sub(i,i+2) == "<<<" then
          visible[i-offset], visible[i+1-offset], visible[i+2-offset] = "<", "<", "<"
          i = i + 2
        elseif line:sub(i,i+1) == "<<" then
          local word, strip_tabs, after = heredoc_word(line, i)
          visible[i-offset], visible[i+1-offset] = "<", "<"
          if word then
            if #heredocs >= max_rows then error("heredoc limit") end
            heredocs[#heredocs+1] = {word, strip_tabs}
            visible[i+2-offset] = " "
            pieces[#pieces+1] = table.concat(visible)
            visible, offset, i = {}, after-1, after-1
          else
            i = i+1
          end
        else
          visible[i-offset] = ch
        end
        if #substitutions > 0 then visible[i-offset] = ' ' end
        if i-offset>=1024 then
          pieces[#pieces+1]=table.concat(visible)
          visible={}
          offset=i
        end
        i = i + 1
      end
      pieces[#pieces+1]=table.concat(visible)
      local s = table.concat(pieces)
      if depth == 0 and name and s:match("%S") and not s:match("^%s*{") then name = nil end
      if command_line then declaration_assignments(line, s, emit, lineNo) end
      if not name then
        local key = s:match("^%s*([%a_][%w_]*)=")
        if key then emit("var", key, lineNo, lineNo) end
        if literal_source then emit("source", literal_source, lineNo, lineNo) end
        local n, tail = s:match("^%s*function%s+([%a_][%w_]*)%s*(.*)$")
        if n then tail = tail:gsub("^%(%s*%)%s*", "")
        else n, tail = s:match("^%s*([%a_][%w_]*)%s*%(%s*%)%s*(.*)$") end
        if n and (tail == "" or tail:sub(1,1) == "{") then
          name, first, s = n, lineNo, tail
        end
      end
      if name then
        local command_start = true
        for token in s:gsub("([;|&])", " %1 "):gmatch("%S+") do
          if token == "{" and command_start then
            depth = depth + 1
          elseif token == "}" and command_start and depth > 0 then
            depth = depth - 1
            if depth == 0 then
              emit("func", name, first, lineNo)
              name = nil
              break
            end
          end
          command_start = token == ";" or token == "&" or token == "|" or token == "{" or
            token == "then" or token == "else" or token == "do"
        end
      end
    end
  end
  if name or heredocs[head] or quote or arithmetic > 0 or #substitutions > 0 then return result, 'partial' end
  return result, 'complete'
end

local function analyze(language, src, max_rows)
  local rows, status = bash(src, max_rows)
  return status, rows
end

return {
  contract = 1,
  id = "bash",
  version = 3,
  languages = {
    bash = {
      extensions = { "bash", "sh" },
      kinds = { "func", "var", "source" },
    },
  },
  analyze = analyze,
}
-- EOF: "idx-bash.lua"
end)()

---Private index database layer: schema, SQL statements and transactions.
---@type table
local store = require("store")

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "bash"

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

---Resolve the analyzer language of one extensionless Bash script by shebang.
---Only the first line is inspected; known extensions take priority.
---@param content string File content whose first line is probed.
---@return string|nil Language name declared by the analyzer, or nil.
local function classify_shebang(content)
  if type(content) ~= "string" then
    return nil
  end
  local line = string.match(content, "^([^\r\n]*)") or ""
  if string.sub(line, 1, 2) ~= "#!" then
    return nil
  end
  local rest = string.match(line, "^#!%s*(.-)%s*$") or ""
  for _, want in ipairs({ "/bin/sh", "/bin/bash", "/usr/bin/env bash", "/usr/bin/env sh" }) do
    if string.sub(rest, 1, #want) == want then
      local tail = string.sub(rest, #want + 1)
      local first = string.sub(tail, 1, 1)
      if tail == "" or first == " " or first == "\t" then
        return "bash"
      end
    end
  end
  return nil
end

---Resolve the analyzer language of one workspace path by its extension.
---@param path string Slash-separated workspace path.
---@param content string|nil File content used for extensionless shebang files.
---@return string|nil Language name declared by the analyzer, or nil.
local function classify(path, content)
  if type(path) ~= "string" then
    return nil
  end
  local name = string.match(path, "([^/]+)$") or path
  local ext = string.match(name, "%.([^.]+)$")
  if ext ~= nil then
    return EXT_LANGUAGE[string.lower(ext)]
  end
  return classify_shebang(content)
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
---Extensionless shebang scripts are probed once for their first line; files
---the provider cannot classify or the broker refuses are skipped instead of
---failing the build.
---@return table[] Dense list of file entries with path, size, mtime and content.
local function scan_workspace()
  local reply = we.index.workspace.scan({extensions = EXTENSIONS})
  local files = {}
  for _, row in ipairs(reply.files or {}) do
    local entry = {path = row.path, size = row.size, mtime = row.mtime}
    local keep = true
    if classify(entry.path) == nil then
      local ok, content = pcall(we.index.workspace.read, entry.path)
      if not ok then
        if not skippable(tostring(content)) then
          error(tostring(content), 0)
        end
        keep = false
      elseif classify(entry.path, content) == nil then
        keep = false
      else
        entry.content = content
      end
    end
    if keep then
      files[#files + 1] = entry
    end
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
    local language = classify(entry.path, entry.content)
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
      or tostring(row.language) ~= classify(entry.path, entry.content) then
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
_index_bash = {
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
