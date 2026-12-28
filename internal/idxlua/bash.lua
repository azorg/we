-- File: "bash.lua"
local function source_path(line)
  local arg = line:match("^%s*source%s+(.+)$")
  if not arg then return nil end
  local path, rest = arg:match([[^"([%w_./-]+)"(.*)$]])
  if not path then path, rest = arg:match("^'([%w_./-]+)'(.*)$") end
  if not path then path, rest = arg:match("^([%w_./-]+)(.*)$") end
  if path and (rest == "" or rest:match("^[%s;]")) then return path end
end

local function bash(src, max_rows)
  local name, first, quote
  local heredocs, head = {}, 1
  local depth, result = 0, {}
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
    else
      local literal_source
      if not quote and not name then literal_source = source_path(line) end
      local visible, pieces, offset, i = {}, {}, 0, 1
      while i <= #line do
        local ch = line:sub(i,i)
        if ch == string.char(92) and quote ~= "'" then
          visible[i-offset], visible[i+1-offset], i = " ", " ", i+1
        elseif quote then
          if ch == quote then quote = nil end
          visible[i-offset] = " "
        elseif ch == "'" or ch == '"' or ch == "`" then
          quote, visible[i-offset] = ch, " "
        elseif ch == "#" and (i == 1 or line:sub(i-1,i-1):match("[%s;]")) then
          break
        elseif line:sub(i,i+2) == "<<<" then
          visible[i-offset], visible[i+1-offset], visible[i+2-offset] = "<", "<", "<"
          i = i + 2
        elseif line:sub(i,i+1) == "<<" then
          local flag, word = line:sub(i):match("^<<(%-?)%s*['\"]?([%a_][%w_]*)")
          if word then
            if #heredocs >= max_rows then error("heredoc limit") end
            heredocs[#heredocs+1] = {word, flag == "-"}
          end
          visible[i-offset], visible[i+1-offset] = "<", "<"
          i = i + 1
        else
          visible[i-offset] = ch
        end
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
  if name or heredocs[head] or quote then return result, 'partial' end
  return result, 'complete'
end

return function(src, max_rows)
  local rows, status = bash(src, max_rows)
  return status, rows
end
-- EOF: "bash.lua"
