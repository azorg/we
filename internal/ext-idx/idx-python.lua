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
