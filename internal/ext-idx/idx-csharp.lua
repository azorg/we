-- File: "idx-csharp.lua"

local close_for = {['(']=')', ['[']=']', ['{']='}'}
local closing = {[')']=true, [']']=true, ['}']=true}
local modifiers = {
  public=true, private=true, internal=true, protected=true, static=true,
  abstract=true, sealed=true, partial=true, file=true, unsafe=true, new=true,
  virtual=true, override=true, async=true, extern=true, readonly=true,
}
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
  if (kind == 'class' or kind == 'interface') and delimiter == '{' then
    return kind, name_at(h, keyword+1)
  end
  if not kind or non_type[kind] or kind == 'struct' or kind == 'enum' or kind == '~' then return end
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
          not non_type[word(h, j)] and (not suffix or suffix == 'where') and (delimiter ~= ';' or scope == 'type') then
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
          if tag == 'namespace' or tag == 'class' or tag == 'interface' then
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
          elseif tag == 'method' then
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
  version = 1,
  languages = {
    csharp = {
      extensions = { "cs" },
      kinds = { "func", "method", "namespace", "class", "interface", "property" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-csharp.lua"
