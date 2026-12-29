-- File: "idx-rust.lua"

local max_depth = 256
local max_field = 4096
local closing = {['(']=')', ['[']=']', ['{']='}'}
local closer = {[')']=true, [']']=true, ['}']=true}
local keywords = {}
for word in string.gmatch([[as async await break const continue crate dyn else enum extern false fn
  for if impl in let loop match mod move mut pub ref return self Self static struct super trait true
  type unsafe use where while abstract become box do final gen macro override priv try typeof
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

local item_kinds = {fn='func', mod='module', struct='struct', enum='enum', trait='trait'}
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
  local previous
  local partial = false

  local function advance()
    previous = t
    current = next_token()
    t = current[1]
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

  local function header_tail()
    local last
    while live() and t ~= '{' and t ~= ';' do
      if closer[t] or t == '>' or item_kinds[t] and t ~= 'fn' then return false end
      if t == 'fn' then
        -- A function pointer type is not a function declaration.
        advance()
        if t ~= '(' or not group(0) then return false end
        last = 'type'
      elseif t == '!' and last == 'id' then
        if not type_macro() then return false end
        last = 'type'
      elseif t == '<' then
        if not angles() then return false end
        last = 'type'
      elseif closing[t] then
        if not group(0) then return false end
        last = 'type'
      else
        last = t
        advance()
      end
    end
    return live() and (not incomplete_tail[last] or last == '!')
  end

  local function named(first)
    local kind = item_kinds[t]
    local scope = stack[#stack]
    advance()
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
      if not header_tail() then return false end
    end
    if t == ';' then
      if kind == 'enum' or kind == 'trait' or kind == 'func' and scope.scope ~= 'extern' then return false end
      add(kind, name, scope.owner, first, current[2])
      advance()
    elseif kind == 'enum' or kind == 'struct' then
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
      if t == ';' or closer[t] or t == '>' or item_kinds[t] and t ~= 'fn' then return false end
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

  local function prefixes(first)
    local external = false
    while modifiers[t] or t == 'id' and current[3] == 'default' do
      local prefix = t
      advance()
      if prefix == 'pub' and t == '(' then
        if not group(0) then return false end
      elseif prefix == 'extern' then
        external = true
        if t == 'string' then advance() end
      end
    end
    if item_kinds[t] then return named(first) end
    if t == 'impl' then return implementation() end
    if external and t == '{' then
      push('extern', stack[#stack].owner)
      return true
    end
    return live() and not closer[t], false
  end

  local boundary, first = true
  local previous_name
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
    elseif boundary and (item_kinds[t] or t == 'impl' or modifiers[t]) then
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
      -- Macro invocations and macro_rules definitions contain token trees,
      -- which can include item-shaped tokens without declaring any items.
      advance()
      if previous_name == 'macro_rules' and t == 'id' then advance() end
      if closing[t] then
        boundary = t == '{'
        if not group(0) then partial = true; break end
      else boundary = false end
      previous_name, first = nil, nil
    else
      previous_name = (t == 'id' and current[3]) or (t == 'try' and t)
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
  version = 1,
  languages = {
    rust = {
      extensions = { "rs" },
      kinds = { "func", "method", "module", "struct", "enum", "trait" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-rust.lua"
