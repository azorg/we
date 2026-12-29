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
