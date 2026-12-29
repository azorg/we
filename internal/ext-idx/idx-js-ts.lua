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
