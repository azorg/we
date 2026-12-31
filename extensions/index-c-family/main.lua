-- File: "main.lua"

-- Reference workspace index provider extension for C, C++ and C headers.
-- The provider embeds the C-family analyzer verbatim, scans the workspace
-- through the restricted we.index.workspace broker, stores files and records
-- in its private we.index.db database and answers the index contract
-- operations build, query and status. Every host reply is untrusted: rows
-- are validated before they are written and every DB statement uses
-- positional parameters.
-- Permissions: index.

---Embedded C-family analyzer descriptor copied from the reference analyzer.
---@type table
local analyzer = (function()
-- File: "idx-c-family.lua"

local cpp = false
local max_tokens, max_stack = 2000000, 4096
-- Keep recursive outline traversal below the Lua VM's 128-frame ceiling.
local max_scope = 80
-- A bounded lexical outline, not a compiler. Includes are not followed and
-- the C token stream is not macro-expanded. Byte positions order same-line rows.
local function ident(s)
  return s and s:match('^[A-Za-z_][A-Za-z_0-9]*$') ~= nil
end

local opens = {['(']=')', ['[']=']', ['{']='}'}
local closes = {[')']=true, [']']=true, ['}']=true}
local asm_open = {macro='endm', irp='endr', irpc='endr', rept='endr', rep='endr'}
local asm_close = {endm=true, endr=true}
local asm_symbol = '[A-Za-z_.$][A-Za-z_0-9.$]*'
local asm_atom = '[A-Za-z_0-9.$]+'
local asm_names = {__ASSEMBLER__=true, __ASSEMBLY__=true}
local asm_func = {FUNC_START='FUNC_END', SYM_CODE_START='SYM_CODE_END'}
local asm_func_end = {FUNC_END=true, SYM_CODE_END=true}
local ppc_insn = {addi=true, blr=true, ld=true, lfd=true, li=true, lvx=true, lxvd2x=true, stxvd2x=true}
local asm_equate = {equ=true, set=true}
local named_test = {ifdef=false, ifndef=true, elifdef=false, elifndef=true}
local cpp_directive = {['if']=true, ifdef=true, ifndef=true, elif=true, elifdef=true, elifndef=true,
                       ['else']=true, endif=true,
                       define=true, undef=true, include=true, include_next=true, import=true, pragma=true,
                       error=true, warning=true, line=true}

local function asm_expression(expr)
  local _, last = expr:find('^[ \t]*[+-]?[ \t]*' .. asm_atom)
  while last do
    if expr:find('^[ \t\r]*$', last + 1) then return true end
    _, last = expr:find('^[ \t]*[+-][ \t]*' .. asm_atom, last + 1)
  end
end

local function bare_asm_assignment(src, at)
  local eol = src:find('\n', at, true) or (#src + 1)
  local rhs = src:sub(at, eol - 1):match('^[ \t]*=[ \t]*(.+)$')
  if rhs and (asm_expression(rhs) or rhs:match('^' .. asm_symbol .. '%(' .. asm_symbol .. '%)[ \t\r]*$')) then
    return eol
  end
end

-- Bare assignments without a CPP assembler guard need a GAS consumer.
-- Check a run of equates followed by a macro; lex still checks its terminator.
local function asm_macro_after_equates(src, eol)
  while eol <= #src do
    local _, line_start = src:find('^[ \t]*', eol + 1)
    line_start = line_start + 1
    local c = src:sub(line_start, line_start)
    if c == '|' then
      eol = src:find('\n', line_start, true) or (#src + 1)
    elseif c == '\n' then eol = line_start
    elseif c == '\r' and src:sub(line_start + 1, line_start + 1) == '\n' then eol = line_start + 1
    else
      local _, stop = src:find('^' .. asm_symbol, line_start)
      local next_equate = stop and bare_asm_assignment(src, stop + 1)
      if not next_equate then return src:find('^%.macro[ \t]', line_start) ~= nil, eol end
      eol = next_equate
    end
  end
  return false, eol
end

local function asm_directive(src, word, at)
  local eol = src:find('\n', at, true) or (#src + 1)
  local args = src:sub(at, eol - 1)
  if asm_equate[word] then
    local expr = args:match('^[ \t]+' .. asm_symbol .. '[ \t]*,(.*)')
    if not expr then return end
    local bar = expr:find('|', 1, true)
    if bar and expr:sub(bar + 1, bar + 1) == '|' then return end
    if not asm_expression(bar and expr:sub(1, bar - 1) or expr) then return end
  elseif word == 'cfi_sections' then
    if not args:match('^[ \t]+%.[A-Za-z_]+[ \t\r]*$') and
       not args:match('^[ \t]+%.[A-Za-z_]+[ \t]*,[ \t]*%.[A-Za-z_]+[ \t\r]*$') then return end
  elseif word == 'level' then
    if not args:match('^[ \t]+%d+%.%d+w?[ \t\r]*$') then return end
  elseif not args:match('^[ \t]+' .. asm_atom .. '[ \t\r]*$') then return end
  return eol
end

-- Match repeated predicates without expanding macros. The epoch separates
-- predicates across directives that can change the preprocessor environment.
local function guard(d, epoch, mutations, includes)
  local args = d.args or {}
  local function defined_key(name)
    -- The language-defined __cplusplus guard is independent of ordinary
    -- defines and includes; explicit writes still break the correlation.
    local external = name ~= '__cplusplus' and includes or 0
    return external .. ':defined ' .. name .. ':' .. (mutations[name] or 0)
  end
  local word = d.word
  if named_test[word] ~= nil and #args == 1 and ident(args[1]) then
    return nil, defined_key(args[1]), named_test[word]
  end
  local first, last = 1, #args
  -- Drop enclosing parentheses only if they enclose the whole predicate.
  while args[first] == '(' and args[last] == ')' do
    local depth, i = 1, first + 1
    while i < last and depth > 0 do
      if args[i] == '(' then depth = depth + 1 elseif args[i] == ')' then depth = depth - 1 end
      i = i + 1
    end
    if depth ~= 1 or i ~= last then break end
    first, last = first + 1, last - 1
  end
  if first == last and (args[first] == '0' or args[first] == '1') then return args[first] == '1' end
  local function defined_atom(i)
    local negated = args[i] == '!'
    if negated then i = i + 1 end
    if args[i] ~= 'defined' then return end
    local name, next = args[i + 1], i + 2
    if name == '(' and args[next + 1] == ')' then name, next = args[next], next + 2 end
    if ident(name) and next <= last + 1 then return defined_key(name), next, negated end
  end
  local key, next, negated = defined_atom(first)
  if key and next == last + 1 then return nil, key, negated end
  -- A chain of defined tests depends only on the named macros, even when
  -- unrelated macros change or the tests use different optional parentheses.
  local op = key and args[next]
  if op == '&&' or op == '||' then
    local keys = {(negated and '!' or '') .. key}
    repeat
      key, next, negated = defined_atom(next + 1)
      if not key then break end
      keys[#keys + 1] = (negated and '!' or '') .. key
      if next == last + 1 then return nil, table.concat(keys, op), false end
    until args[next] ~= op
  end
  if first > last then return end
  -- Match syntactically identical predicates only. Refuse expressions whose
  -- tokens can expand differently with location or embed a token boundary.
  for i = first, last do
    if args[i]:match('^__') or args[i]:find('%s') or args[i]:match('^["\']') then return end
  end
  return nil, epoch .. ':expr ' .. table.concat(args, ' ', first, last), false
end

-- Replay a single preprocessing context without expanding the C token stream.
-- External names start undefined (except __cplusplus in explicit C++ files).
-- A retry may supply an external name with value 1 or 0. Writes are local to
-- the selected path; includes never modify the replay environment.
local function preprocessing_context(language, choices, include_guard)
  local definitions, decisions, visited = {}, {}, {}
  local pp = {decisions=decisions}
  local function external(key, count)
    -- A conventional whole-file include guard starts unset on first inclusion.
    if key == include_guard then return 0 end
    if not visited[key] then
      visited[key] = true
      decisions[#decisions + 1] = {key=key, count=count}
    end
    return choices[key] or 0
  end
  local function cplusplus()
    if language == 'c-family' then return external('__cplusplus', 1) ~= 0 end
    return language == 'cpp'
  end
  local function defined(name)
    local d = definitions[name]
    if d ~= nil then return d ~= false end
    if name == '__cplusplus' then return cplusplus() end
    return external(name, 2) ~= 0
  end
  local function literal(s)
    if not s then return end
    local digits = s:gsub('[uUlL]+$', '')
    if digits:match('^%d+$') or digits:match('^0[xX][%da-fA-F]+$') or digits:match('^0[bB][01]+$') then
      return digits:match('[1-9a-fA-F]', digits:match('^0[xXbB]') and 3 or 1) ~= nil
    end
  end
  local function truth(name)
    local seen = {}
    while not seen[name] do
      seen[name] = true
      local d = definitions[name]
      if d == nil then
        if name == '__cplusplus' then return cplusplus() end
        return external(name, 2) == 1
      end
      if not d or not d.replacement or d.replacement_bad or d.replacement_depth ~= 0 then return false end
      local n = literal(d.replacement)
      if n ~= nil then return n end
      if not ident(d.replacement) then return false end
      name = d.replacement
    end
    return false
  end
  function pp.write(d)
    definitions[d.name] = d.word == 'define' and d or false
  end
  function pp.test(d)
    local args = d.args or {}
    local word = d.word
    if named_test[word] ~= nil then
      if #args ~= 1 or not ident(args[1]) then pp.rejected = true; return false end
      local yes = defined(args[1])
      if named_test[word] then return not yes end
      return yes
    end
    -- Evaluate the supported boolean subset with short-circuiting. Unsupported
    -- expressions are opaque predicates tied to their spelling and local bindings.
    local i = 1
    local expression
    local function atom(evaluate, depth)
      -- Parentheses add two expression frames per nesting level.
      if depth > 48 then error('limit:stack') end
      local v = args[i]
      i = i + 1
      if v == '(' then
        local value = expression(evaluate, depth + 1, false)
        if args[i] ~= ')' then return nil end
        i = i + 1
        return value
      elseif v == '!' then
        local value = atom(evaluate, depth + 1)
        if value ~= nil then return not value end
      elseif v == 'defined' then
        local paren = args[i] == '('
        if paren then i = i + 1 end
        local name = args[i]
        if not ident(name) then return nil end
        i = i + 1
        if paren then
          if args[i] ~= ')' then return nil end
          i = i + 1
        end
        return evaluate and defined(name)
      elseif ident(v) then return evaluate and truth(v)
      else
        local n = literal(v)
        if n ~= nil then return n end
      end
    end
    expression = function(evaluate, depth, conjunction)
      local value, op
      if conjunction then value, op = atom(evaluate, depth), '&&'
      else value, op = expression(evaluate, depth, true), '||' end
      while value ~= nil and args[i] == op do
        i = i + 1
        local rhs
        if conjunction then rhs = atom(evaluate and value, depth)
        else rhs = expression(evaluate and not value, depth, true) end
        if rhs == nil then return nil end
        if conjunction then value = value and rhs else value = value or rhs end
      end
      return value
    end
    local value = expression(false, 0, false)
    if value ~= nil and i == #args + 1 then
      i = 1
      return expression(true, 0, false)
    end
    if #args == 0 then pp.rejected = true; return false end
    local key = {'expr'}
    for j = 1, #args do
      local v = args[j]
      local binding = definitions[v]
      key[j + 1] = binding and v .. ':' .. binding.p or (binding == false and v .. ':undef' or v)
    end
    return external(table.concat(key, ' '), 1) ~= 0
  end
  return pp
end

local function lex(src, emit, pp)
  local tokens, assembly, alternatives, gas_if = {}, {}, {}, {}
  local p, line, bol = 1, 1, true
  local directive, partial, conditional = nil, false, 0
  local context, branch, asm_end_line, asm_only, has_conditional = 0, {}, nil, false, false
  local assembly_context, mixed_assembly, unsafe_assembly = false, false, false
  local first_directive, include_guard, guard_end = true, nil, nil
  local asm_branch, epoch, active, mismatch = {}, 0, true, nil
  local mutations, includes, member_macros = {}, 0, {}
  local gas_conditions, equates_end, equates_are_gas = {}, 0, false
  -- Old assembler equate tables begin with a pipe comment block.
  local assembler_comment = cpp and src:match('^%s*|[ \t\r]*\n') and
                            src:find('\n[ \t]*%.set[ \t]')
  local root = {depth=0}
  local stack = root

  local function condition(frame)
    local value, key, negated
    if directive.template_name and #directive.args == 1 then
      -- An unsubstituted template operand cannot name a defined macro.
      value = frame.active and not frame.taken and named_test[directive.word]
    elseif pp then
      value = frame.active and not frame.taken and (directive.word == 'else' or pp.test(directive))
    else value, key, negated = guard(directive, epoch, mutations, includes) end
    frame.value, frame.key, frame.negated = value, key, negated
    local args, word = directive.args or {}, directive.word
    frame.pa_reject = word == 'ifdef' and #args == 1 and args[1] == '__NO_PA_HDRS'
    frame.asm_guard = #args == 1 and asm_names[args[1]] and (word == 'ifdef' or word == 'ifndef') and word or nil
    assembly_context = assembly_context or frame.asm_guard ~= nil or frame.pa_reject
    unsafe_assembly = unsafe_assembly or frame.pa_reject
    asm_only = frame.entry_asm_only or frame.asm_guard == 'ifdef'
    active = frame.active and not frame.taken and value ~= false
  end

  local function finish_arm(frame, boundary)
    if not frame.taken and frame.value ~= false then
      frame.arm[1], frame.arm[2] = frame.first, boundary
      frame.arm.key, frame.arm.negated, frame.arm.denied = frame.key, frame.negated, frame.denied
      frame.ranges[#frame.ranges + 1] = frame.arm
      if not frame.exit then frame.exit = stack end
      if asm_only and (stack ~= frame.entry or mismatch ~= frame.entry_mismatch) then unsafe_assembly = true end
      if stack ~= frame.entry or mismatch ~= frame.entry_mismatch then frame.project = true end
    end
    if frame.value == true then frame.taken = true end
    if frame.key then frame.denied = {key=frame.key, negated=not frame.negated, parent=frame.denied} end
  end

  if src:sub(1, 3) == '\239\187\191' then p = 4 end

  local function finish_directive()
    local assembly_branch = false
    if #assembly > 0 then
      local word = directive.word
      if word == 'if' or word == 'ifdef' or word == 'ifndef' then
        if #asm_branch >= max_stack then error('limit:stack') end
        asm_branch[#asm_branch + 1] = {assembly=#assembly}
        directive = nil
        return
      elseif word == 'elif' or word == 'elifdef' or word == 'elifndef' or word == 'else' or word == 'endif' then
        local inner = asm_branch[#asm_branch]
        if inner then
          if #assembly ~= inner.assembly or (inner.seen_else and word ~= 'endif') then partial = true end
          if word == 'endif' then asm_branch[#asm_branch] = nil
          elseif word == 'else' then inner.seen_else = true end
          directive = nil
          return
        end
        assembly_branch = true
        if word ~= 'endif' then
          local frame = branch[conditional]
          if not frame then
            partial = true
            directive = nil
            return
          end
          if frame.asm_depth and frame.asm_depth ~= #assembly then partial = true end
          frame.asm_depth = #assembly
          local kinds = frame.asm_kinds or {}
          for i = frame.entry_asm + 1, #assembly do
            if kinds[i] and kinds[i] ~= assembly[i].ending then partial = true end
            kinds[i] = assembly[i].ending
          end
          frame.asm_kinds = kinds
          while #assembly > frame.entry_asm do assembly[#assembly] = nil end
        end
      else
        directive = nil
        return
      end
    end
    local word = directive.word
    if not pp and not guard_end then
      -- Only reserve an outer #ifndef whose first directive defines its name
      -- and whose body has no alternative arm.
      if first_directive and #tokens == 0 and word == 'ifndef' and directive.args and #directive.args == 1 then
        include_guard = directive.args[1]
      elseif include_guard and conditional == 1 then
        if not branch[1].include_guard then
          if word == 'define' and directive.name == include_guard and #tokens == 0 then branch[1].include_guard = true
          else include_guard = nil end
        elseif word == 'endif' then guard_end = #tokens
        elseif word == 'elif' or word == 'elifdef' or word == 'elifndef' or word == 'else' then include_guard = nil end
      end
      first_directive = false
    end
    if word == 'error' and active and pp then pp.rejected = true end
    if named_test[word] ~= nil and
       (not directive.args or #directive.args ~= 1 or not (ident(directive.args[1]) or directive.template_name)) or
       ((word == 'if' or word == 'elif') and
        (not directive.args or directive.predicate_bad or (directive.predicate_depth or 0) ~= 0)) or
       ((word == 'define' or word == 'undef') and not ident(directive.name)) then
      partial = true
    end
    if word == 'error' and branch[conditional] and branch[conditional].asm_guard == 'ifndef' and
       not branch[conditional].other_arm and #tokens + 1 == branch[conditional].first then
      branch[conditional].asm_required = true
    end
    if word == 'define' or word == 'undef' or word == 'include' or word == 'include_next' or
       word == 'import' or word == 'pragma' then
      if active then
        epoch = epoch + 1
        if (word == 'define' or word == 'undef') and ident(directive.name) then
          mutations[directive.name] = epoch
          member_macros[directive.name] = nil
          if pp then pp.write(directive) end
          if word == 'define' then
            emit('macro', directive.name, '', directive, line)
            if directive.gas_condition then
              gas_conditions[directive.gas_condition] = {context=context, name=directive.name, epoch=epoch, includes=includes}
            end
            if directive.field_end == ';' and not directive.field_bad and
               (not directive.field_stack or #directive.field_stack == 0) then
              member_macros[directive.name] = {context=context, includes=includes}
            end
          end
        elseif not pp then includes = epoch end
      end
    elseif word == 'if' or word == 'ifdef' or word == 'ifndef' then
      has_conditional = true
      conditional = conditional + 1
      if conditional > max_stack then error('limit:stack') end
      local frame = {parent=context, entry=stack, first=#tokens + 1, start=#tokens + 1, ranges={}, arm={},
                     enclosing=branch[conditional - 1], entry_asm=#assembly, entry_asm_only=asm_only,
                     active=active, entry_mismatch=mismatch}
      if frame.enclosing then frame.in_arm = frame.enclosing.arm end
      branch[conditional] = frame
      condition(frame)
      context = directive.p
    elseif word == 'elif' or word == 'elifdef' or word == 'elifndef' or word == 'else' or word == 'endif' then
      local frame = branch[conditional]
      if not frame or (frame.seen_else and word ~= 'endif') or
         (not assembly_branch and assembly[#assembly] and assembly[#assembly].context == context) then
        partial = true
      else
        local boundary = #tokens + 1
        finish_arm(frame, boundary)
        if word == 'endif' then
          if frame.asm_depth then
            if not frame.seen_else or frame.asm_depth ~= #assembly then partial = true end
            for i = frame.entry_asm + 1, #assembly do
              if frame.asm_kinds[i] ~= assembly[i].ending then partial = true end
            end
          elseif assembly_branch and #assembly > frame.entry_asm then partial = true end
          if not frame.seen_else and not frame.taken then
            frame.ranges[#frame.ranges + 1] = {boundary, boundary, denied=frame.denied}
          end
          if frame.project and not pp then
            frame.last = boundary
            alternatives[#alternatives + 1] = frame
            -- Keep enclosing arms so nested predicates are evaluated only
            -- when their arm is actually selected.
            if frame.enclosing then frame.enclosing.project = true end
          end
          stack = frame.exit or frame.entry
          branch[conditional] = nil
          conditional = conditional - 1
          context, active = frame.parent, frame.active
          if not pp then mismatch = frame.entry_mismatch end
          asm_only = frame.entry_asm_only or (frame.asm_required and not frame.other_arm and frame.first == boundary)
          if assembly_branch then
            for i = 1, #assembly do assembly[i].context = context end
          end
        else
          frame.seen_else, frame.other_arm = word == 'else', true
          frame.first, frame.arm = boundary, {}
          stack, context = frame.exit or frame.entry, directive.p
          if not pp or not frame.taken then stack, mismatch = frame.entry, frame.entry_mismatch end
          local asm_guard = frame.asm_guard
          if asm_guard and word == 'else' and not frame.entry_asm_only then mixed_assembly = true end
          condition(frame)
          if asm_guard == 'ifndef' then
            frame.asm_guard = asm_guard
            if word == 'else' then asm_only = true end
          end
        end
      end
    end
    directive = nil
  end

  local function splice(at)
    if src:sub(at, at + 1) == '\\\n' then return at + 2 end
    if src:sub(at, at + 2) == '\\\r\n' then return at + 3 end
  end

  local function advance(stop)
    while p < stop do
      local newline = src:find('\n', p, true)
      if not newline or newline >= stop then break end
      line = line + 1
      p = newline + 1
    end
    p = stop
  end

  local function token(s, start, first, quoted, spelling)
    bol = false
    if directive then
      if not directive.word then directive.word = s
      else
        local word = directive.word
        if not directive.name then
          directive.name = s
          directive.name_end = start + #s
          if word == 'define' then
            local _, _, symbol = src:find('^[ \t]+%.if[ \t]+(' .. asm_symbol .. ')[ \t\r]*\n', start + #s)
            directive.gas_condition = symbol
          end
        elseif word == 'define' and not directive.field_bad then
          -- A local object-like member splice must have complete declarations.
          if not directive.field_end and (not ident(s) or start == directive.name_end) then
            directive.field_bad = true
          else
            local delims = directive.field_stack
            if not quoted and opens[s] then
              delims = delims or {}
              directive.field_stack = delims
              if #delims >= max_stack then directive.field_bad = true end
              delims[#delims + 1] = opens[s]
            elseif not quoted and closes[s] then
              if delims and delims[#delims] == s then delims[#delims] = nil
              else directive.field_bad = true end
            end
            if not delims or #delims == 0 then
              if s == '=' or (s == ';' and (not directive.field_end or directive.field_end == ',' or
                 directive.field_end == '*' or directive.field_end == ':')) then directive.field_bad = true end
              directive.field_end = s
            end
          end
        end
        if pp and word == 'define' and start >= directive.name_end then
          -- Recognize a single literal or alias, optionally wrapped in parentheses.
          local depth = directive.replacement_depth or 0
          if s == '(' and not quoted and not directive.replacement and start ~= directive.name_end then
            depth = depth + 1
          elseif s == ')' and not quoted and directive.replacement and depth > 0 then
            depth = depth - 1
          elseif directive.replacement or s == '(' or s == ')' then directive.replacement_bad = true
          else directive.replacement = spelling or s end
          directive.replacement_depth = depth
        end
        if word == 'if' or word == 'elif' or named_test[word] ~= nil then
          local args = directive.args or {}
          directive.args = args
          if #args >= max_tokens then error('limit:tokens') end
          args[#args + 1] = spelling or s
          if not quoted and (s == '(' or s == ')') then
            local depth = (directive.predicate_depth or 0) + (s == '(' and 1 or -1)
            directive.predicate_depth = depth
            if depth < 0 then directive.predicate_bad = true end
          end
        end
      end
      return
    end
    if not active then return end
    -- GAS bodies are opaque to the C outline, but their nesting, comments,
    -- quotes and preprocessor boundaries still have to close.
    if s ~= '<asm>' and (#assembly > 0 or asm_end_line == first) then
      if asm_end_line == first then partial = true end
      return
    end
    -- These blocks are validated by the outline, not the lexer.
    if asm_only and (asm_func[s] or asm_func_end[s]) then unsafe_assembly = true end
    if #tokens >= max_tokens then error('limit:tokens') end
    local binding = member_macros[s]
    local field_macro = binding and binding.context == context and binding.includes == includes
    local t = {s=s, p=start, line=first, quoted=quoted, field_macro=field_macro}
    tokens[#tokens + 1] = t
    if quoted then return end
    if opens[s] then
      if stack.depth >= max_stack then error('limit:stack') end
      stack = {index=#tokens, close=opens[s], depth=stack.depth + 1, parent=stack}
    elseif closes[s] then
      if stack.close ~= s then
        if pp or conditional ~= 0 or #alternatives > 0 then
          -- The representative stack may belong to a different arm.
          -- Keep the token and let each compatible projection validate it.
          mismatch = #tokens
          return
        end
        partial = true
        tokens[#tokens] = nil
        return false
      end
      local j = stack.index
      stack = stack.parent
      tokens[j].mate = #tokens
      t.mate = j
    end
  end

  while p <= #src do
    local c, pair = src:sub(p, p), src:sub(p, p + 1)
    local nextline = c == '\\' and splice(p)
    if nextline then
      if directive and nextline > #src then directive = nil; partial = true end
      p = nextline
      line = line + 1
    elseif c == '\n' then
      if directive then finish_directive() end
      p = p + 1
      line = line + 1
      bol = true
    elseif c:match('%s') then
      local _, stop = src:find('^[ \t\r\v\f]+', p)
      p = stop + 1
    elseif pair == '//' then
      p = p + 2
      while p <= #src do
        local n = src:find('\n', p, true)
        if not n then p = #src + 1; break end
        local ending = src:sub(n - 1, n - 1) == '\r' and n - 2 or n - 1
        if ending < p or src:sub(ending, ending) ~= '\\' then p = n; break end
        p = n + 1
        line = line + 1
        if directive and p > #src then directive = nil; partial = true end
      end
    elseif pair == '/*' then
      local _, stop = src:find('*/', p + 2, true)
      if not stop then directive = nil; partial = true; break end
      advance(stop + 1)
    elseif bol and c == '@' and (#assembly > 0 or (tokens[#tokens] and tokens[#tokens].s == '<asm>')) and
           src:find('^@[ \t]', p) then
      -- An ARM assembler comment is not a C token or a block terminator.
      p = src:find('\n', p, true) or (#src + 1)
    elseif bol and not directive and cpp and c == 'P' and branch[conditional] and
           branch[conditional].pa_reject and
           src:find('^PA header file %-%- do not include this header file for non%-PA builds%.[ \t\r]*', p) then
      local _, e = src:find('^PA header file %-%- do not include this header file for non%-PA builds%.[ \t\r]*', p)
      if e == #src or src:sub(e + 1, e + 1) == '\n' then p = e + 1; bol = false
      else token('PA', p, line); p = p + 2 end
    elseif bol and not directive and cpp and stack.depth == 0 and
           ((c == '|' and pair ~= '||' and (asm_only or #assembly > 0 or assembler_comment or
             (tokens[#tokens] and tokens[#tokens].s == '<asm>'))) or pair == ';!') then
      p = src:find('\n', p, true) or (#src + 1)
    elseif bol and c == ';' and #assembly > 0 then
      p = src:find('\n', p, true) or (#src + 1)
    elseif not directive and c == ';' and #assembly > 0 then
      local _, stop = src:find('^;[ \t]*%.endm', p)
      if stop and not src:sub(stop + 1, stop + 1):match('[%w_]') then
        -- A statement separator before an inline GAS macro terminator.
        p = stop - 4
        bol = true
      elseif src:find("^;[ \t]+[A-Za-z_][^\n]*%a'%a", p) then
        -- A trailing assembler comment with a prose apostrophe.
        p = src:find('\n', p, true) or (#src + 1)
      else p = p + 1 end
    elseif bol and c == '#' and #assembly > 0 and
           not cpp_directive[src:match('^#[ \t]*([A-Za-z_][A-Za-z_0-9]*)', p)] then
      -- A hash-prefixed assembler comment is not CPP.
      p = src:find('\n', p, true) or (#src + 1)
    elseif bol and c == '.' and (src:find('^%.[A-Za-z]', p)) then
      local _, stop, word = src:find('^%.([A-Za-z_][A-Za-z_0-9]*)', p)
      local ending = asm_open[word]
      local frame = assembly[#assembly]
      if not directive and stack.depth == 0 and #assembly == 0 and (asm_equate[word] or word == 'cfi_sections' or
         (asm_only and (word == 'globl' or word == 'align' or word == 'level'))) then
        local endline = asm_directive(src, word, stop + 1)
        if not endline then partial = true; break end
        token('<asm>', p, line)
        p = endline
      elseif not directive and asm_only and stack.depth == 0 and not frame and
             (word == 'if' or word == 'else' or word == 'endif') then
        -- A standalone GAS conditional does not make its contents opaque.
        local eol = src:find('\n', stop + 1, true) or (#src + 1)
        local args = src:sub(stop + 1, eol - 1)
        if word == 'if' then
          if #gas_if >= max_stack then error('limit:stack') end
          local lhs, rhs = args:match('^[ \t]+(' .. asm_symbol .. ')[ \t]*<[ \t]*(' .. asm_atom .. ')[ \t\r]*$')
          if not (lhs and rhs) and not args:match('^[ \t]+!?' .. asm_symbol .. '[ \t\r]*$') then partial = true; break end
          gas_if[#gas_if + 1] = {context=context}
        elseif not gas_if[#gas_if] or gas_if[#gas_if].context ~= context or not args:match('^[ \t\r]*$') then
          partial = true; break
        elseif word == 'else' then
          if gas_if[#gas_if].seen_else then partial = true end
          gas_if[#gas_if].seen_else = true
        else gas_if[#gas_if] = nil end
        token('<asm>', p, line)
        p = eol
      elseif ending and not directive and (stack.depth == 0 or #assembly > 0) then
        if #assembly >= max_stack then error('limit:stack') end
        if word == 'macro' and not src:find('^[ \t]+[A-Za-z_.$]', stop + 1) and
           not (#assembly > 0 and src:find('^[ \t]+\\\[A-Za-z_]', stop + 1)) then partial = true end
        assembly[#assembly + 1] = {ending=ending, context=context}
        p = stop + 1
        bol = false
      elseif not directive and asm_close[word] and (stack.depth == 0 or #assembly > 0) then
        local inner = asm_branch[#asm_branch]
        if not frame or frame.ending ~= word or frame.context ~= context or
           (inner and inner.assembly >= #assembly) then
          partial = true
          break
        end
        assembly[#assembly] = nil
        if #assembly == 0 then
          if active then
            token('<asm>', p, line)
            tokens[#tokens].asm_end = word
          end
          asm_end_line = line
        end
        p = stop + 1
        bol = false
      else
        p = p + 1
        if token('.', p - 1, line) == false then break end
      end
    elseif bol and c == '#' then
      directive = {p=p, line=line}
      bol = false
      p = p + 1
    else
      local start, first = p, line
      local a, b = src:find('^[A-Za-z_][A-Za-z_0-9]*', p)
      local word = a == p and src:sub(a, b) or ''
      local q = p + #word
      local quote = src:sub(q, q)
      local raw = cpp and quote == '"' and (word == 'R' or word == 'u8R' or word == 'uR' or word == 'UR' or word == 'LR')
      local _, template_end
      if directive and named_test[directive.word] ~= nil and not directive.args and src:sub(q, q + 1) == '%%' then
        -- Recognize contiguous identifier fragments with %%NAME%% holes,
        -- not arbitrary punctuation or extra operands to a named test.
        _, template_end = src:find('^%%%%[A-Za-z_][A-Za-z_0-9]*%%%%[A-Za-z_0-9]*', q)
        while template_end and src:sub(template_end + 1, template_end + 2) == '%%' do
          local _, last = src:find('^%%%%[A-Za-z_][A-Za-z_0-9]*%%%%[A-Za-z_0-9]*', template_end + 1)
          if not last then break end
          template_end = last
        end
      end
      local regend, equate
      if word ~= '' and bol and not directive and stack.depth == 0 and #assembly == 0 and cpp then
        local _, e = src:find('^[ \t]+%.req[ \t]+' .. asm_symbol .. '[ \t\r]*', q)
        if not e then _, e = src:find('^:[ \t]+%.reg[ \t]+%%' .. asm_symbol .. '[ \t\r]*', q) end
        if asm_only and not e and (word == 'ARM' or word == 'THUMB') then
          _, e = src:find('^%([ \t]*' .. asm_symbol .. '[ \t]+%.req[ \t]+' .. asm_symbol .. '[ \t]*%)[ \t\r]*', q)
        end
        local tail = e and src:sub(e + 1, e + 2)
        if e and (e == #src or tail:sub(1, 1) == '\n' or tail == '//') then regend = e + 1 end
        if not regend and src:find('^[ \t]*=', q) then
          local eol = bare_asm_assignment(src, q)
          if eol then
            local binding = gas_conditions[word]
            local local_use = binding and binding.context == context and binding.includes == includes and
                              mutations[binding.name] == binding.epoch
            if not asm_only and not local_use and p >= equates_end then
              equates_are_gas, equates_end = asm_macro_after_equates(src, eol)
            end
            if asm_only or local_use or (equates_are_gas and p < equates_end) then
              regend, equate = eol, true
            end
          end
        end
      end
      if template_end then
        directive.template_name = true
        p = template_end + 1
        token(src:sub(start, template_end), start, first)
      elseif regend then
        token('<asm>', p, line)
        if active and equate then tokens[#tokens].asm_end = '=' end
        p = regend
        bol = false
      elseif raw then
        local x, y = src:find('^[^%s()\\]*%(', q + 1)
        if x ~= q + 1 or y - x > 16 then directive = nil; partial = true; break end
        local _, close = src:find(')' .. src:sub(x, y - 1) .. '"', y + 1, true)
        if not close then directive = nil; partial = true; break end
        advance(close + 1)
        token('<literal>', start, first, true)
      elseif (quote == '"' or quote == "'") and (word == '' or word == 'u8' or word == 'u' or word == 'U' or word == 'L') then
        p = q + 1
        local closed = false
        while p <= #src do
          local d = src:sub(p, p)
          if d == quote then p = p + 1; closed = true; break end
          if d == '\n' or d == '\r' then break end
          if d == '\\' then
            local sp = splice(p)
            if sp then p = sp; line = line + 1 else p = p + 2 end
          else
            p = p + 1
          end
        end
        if not closed then directive = nil; partial = true; break end
        local text = src:sub(start, p - 1)
        local label = (text == '"C"' or text == '"C++"') and text or '<literal>'
        token(label, start, first, true, directive and text)
      elseif word ~= '' then
        p = q
        token(word, start, first)
      elseif c:match('%d') then
        local _, stop = src:find("^[A-Za-z_0-9.']+", p)
        p = stop + 1
        token('<number>', start, first, false, directive and src:sub(start, stop))
      else
        local s = (directive and pair == '||') and pair or c
        if pair == '::' or pair == '->' or pair == '&&' then s = pair end
        p = p + #s
        if token(s, start, first) == false then break end
      end
    end
  end
  if directive then
    if src:sub(-1) == '\\' then partial = true else finish_directive() end
  end
  local truncated = partial or conditional ~= 0 or #assembly > 0 or #asm_branch > 0 or #gas_if > 0
  local unbalanced = #alternatives == 0 and (stack.depth > 0 or mismatch ~= nil)
  if guard_end ~= #tokens then include_guard = nil end
  -- Keep assembler-only files on the lexical path. For a mixed header, a C
  -- replay can omit the assembler arm only after checking its boundaries.
  local no_replay = truncated or unsafe_assembly or (assembly_context and not mixed_assembly)
  return tokens, truncated or unbalanced, alternatives, has_conditional, no_replay, include_guard, assembly_context
end

-- Delimiter pairs can cross directives. Rebuild them for each compatible
-- projection rather than assigning an opener the closer of a sibling arm.
local function project(tokens, alternatives, choices)
  local result, stack, skips = {}, {}, {}
  local function skip(first, last)
    if last > first and last > (skips[first] or 0) then skips[first] = last end
  end
  for k = #alternatives, 1, -1 do
    local frame = alternatives[k]
    local range = choices[frame]
    if range then
      skip(frame.start, range[1])
      skip(range[2], frame.last)
    end
  end
  local i = 1
  while i <= #tokens do
    if skips[i] then i = skips[i]
    else
      local t = tokens[i]
      local at = #result + 1
      result[at] = {s=t.s, line=t.line, p=t.p, quoted=t.quoted, field_macro=t.field_macro, asm_end=t.asm_end}
      if not t.quoted and opens[t.s] then
        stack[#stack + 1] = at
      elseif not t.quoted and closes[t.s] then
        local j = stack[#stack]
        if not j or opens[result[j].s] ~= t.s then return nil end
        stack[#stack] = nil
        result[j].mate, result[at].mate = at, j
      end
      i = i + 1
    end
  end
  if #stack == 0 then return result, true end
  -- Keep a known prefix inside an open linkage wrapper, but never mark
  -- the projection complete without its closing brace.
  if #stack == 1 then
    local open = stack[1]
    local tag, keyword = result[open - 1], result[open - 2]
    if result[open].s == '{' and tag and tag.s == '"C"' and keyword and keyword.s == 'extern' then
      return result, false
    end
  end
end

local aggregate = {class=true, struct=true, enum=true, union=true}
local modifiers = {inline=true, typedef=true, ['export']=true}
local nonname = {
  ['if']=true, ['while']=true, ['for']=true, ['switch']=true, ['return']=true,
  ['sizeof']=true, ['alignof']=true, ['_Alignof']=true, ['_Atomic']=true, ['_BitInt']=true,
  ['_Static_assert']=true, ['static_assert']=true, ['decltype']=true, ['noexcept']=true,
  ['requires']=true, ['__attribute__']=true, ['__declspec']=true, ['alignas']=true, ['_Alignas']=true,
  ['void']=true, ['char']=true, ['int']=true, ['float']=true, ['double']=true, ['bool']=true,
  ['long']=true, ['short']=true, ['signed']=true, ['unsigned']=true, ['auto']=true,
  ['const']=true, ['volatile']=true, ['struct']=true, ['class']=true, ['enum']=true, ['union']=true,
}
local attr = {
  __attribute__=true, __attribute=true, __declspec=true, __aligned=true, __printf=true, alignas=true, _Alignas=true,
  __description=true, __msg=true, __msg_unpriv=true, __retval=true, __retval_unpriv=true,
  __flag=true, __log_level=true, __btf_path=true, __section=true, __diagnose_as=true, __realloc_size=true,
}
local bare_attr = {
  __failure=true, __failure_unpriv=true, __success=true, __success_unpriv=true,
  __auxiliary=true, __auxiliary_unpriv=true, __naked=true,
}
local machine_start = {DT_MACHINE_START=true, MACHINE_START=true}

-- Recognize declaration-like extensions even when their definition lives in
-- an include. Do not treat arbitrary bare identifiers as complete input.
local outline_bare = {TEST_HARNESS_MAIN=true, DECLARE_VM_GET_PAGE_PROT=true}
local outline_call = {
  module_init=true, module_exit=true, early_initcall=true, late_initcall=true,
  subsys_initcall=true, device_initcall=true, fs_initcall=true, arch_initcall=true,
  builtin_driver=true, builtin_platform_driver=true, module_platform_driver=true,
  module_pci_driver=true, module_serio_driver=true, selftest=true,
  GENL_struct=true, GENL_mc_group=true, GENL_notification=true, GENL_op=true,
}
local initializer_call = {UNUSUAL_DEV=true, USUAL_DEV=true, COMPLIANT_DEV=true, _SEG=true, _PIC=true}
local member_splice = {
  BPMP_ABI_EMPTY=true, __AAL_STAT_ITEMS=true, __SONET_ITEMS=true,
  AML_RESOURCE_SMALL_HEADER_COMMON=true, AML_RESOURCE_LARGE_HEADER_COMMON=true,
  AML_RESOURCE_ADDRESS_COMMON=true, AML_RESOURCE_SERIAL_COMMON=true,
  ACPI_PARSE_COMMON=true, ACPI_COMMON_DEBUG_MEM_HEADER=true,
  ACPI_RESOURCE_ADDRESS_COMMON=true, ACPI_RESOURCE_SERIAL_COMMON=true, ACPI_MPST_CHANNEL_INFO=true,
  MPC_REG_VARIABLE_LIST_DCN201=true, MPC_COMMON_REG_VARIABLE_LIST=true, MPC_REG_VARIABLE_LIST_DCN2_0=true,
  MPC_REG_VARIABLE_LIST_DCN4_01=true, DPP_COMMON_REG_VARIABLE_LIST=true, COMMON_STREAM_STATIC_SUB_STATE=true,
  DECLARE_NAPI_STRUCT=true, DECLARE_NET_DEVICE_STATS=true, randomized_struct_fields_end=true,
  __ARCH_COMPAT_FLOCK_PAD=true, __ARCH_COMPAT_FLOCK64_PAD=true,
  __ARCH_FLOCK_EXTRA_SYSID=true, __ARCH_FLOCK_PAD=true, __ARCH_FLOCK64_PAD=true,
}

-- Classify a headerless unified diff by its complete hunk framing, not by
-- its filename or the contents of the changed lines. The index keeps the
-- original text for refs; there are no C declarations in the fixture.
local function unified_diff(src)
  local old, new
  local p = 1
  while p <= #src do
    local eol = src:find('\n', p, true) or (#src + 1)
    local line = src:sub(p, eol - 1)
    p = eol + 1
    if old == nil and line:match('^[ \t\r]*$') then
      -- Leading blank lines are harmless.
    elseif old == nil or (old == 0 and new == 0) then
      line = line:gsub('\r$', '')
      local left, right = (line .. ' '):match('^@@ %-([^ ]+) %+(%S+) @@[ \t]')
      if not left then return false end
      local function count(range)
        local n = range:match('^%d+,(%d+)$')
        if not n then return range:match('^%d+$') and 1 end
        if #n > 9 then return end
        local value = 0
        for i = 1, #n do value = value * 10 + n:byte(i) - 48 end
        return value
      end
      old, new = count(left), count(right)
      if not old or not new or (old == 0 and new == 0) then return false end
    else
      local marker = line:sub(1, 1)
      if marker == ' ' or marker == '-' then old = old - 1 end
      if marker == ' ' or marker == '+' then new = new - 1 end
      if old < 0 or new < 0 or (marker ~= ' ' and marker ~= '-' and marker ~= '+') then return false end
    end
  end
  return old == 0 and new == 0
end

local function analyze(language, src, max_rows)
  if language == 'c' and src:find('^%s*@@ %-') then
    return unified_diff(src) and 'complete' or 'partial', {}
  end
  cpp = language ~= 'c'
  local maxrows = max_rows
  local records, macros = {}, {}
  local seen
  local function emit(kind, name, owner, start, last)
    if seen then
      local key = start.p .. '\0' .. kind .. '\0' .. name .. '\0' .. owner .. '\0' .. last
      if seen[key] then return end
      seen[key] = true
    end
    if #records >= maxrows then error('limit:rows') end
    if kind == 'macro' then macros[name] = true end
    records[#records + 1] = {p=start.p, order=#records + 1, last=last, row={kind, name, owner, start.line, last}}
  end
  local ts, partial, alternatives, has_conditional, no_replay, include_guard, assembly_context = lex(src, emit)
  local macro_count = #records
  local function s(i) return ts[i] and ts[i].s end
  local function after(i)
    local mate = ts[i] and ts[i].mate
    return (mate and mate > i and mate or i) + 1
  end

  local function call_attr(i)
    if s(i) ~= 'SEC' then return attr[s(i)] end
    -- SEC is also a valid C identifier. The section macro takes a string.
    local open = i + 1
    local literal = open + 1
    return s(open) == '(' and ts[literal] and ts[literal].quoted and ts[open].mate == literal + 1
  end

  local function machine(i, stop)
    local open = i + 1
    local name = open + 1
    local comma = name + 1
    local label = comma + 1
    local close = label + 1
    if s(open) ~= '(' or ts[open].mate ~= close or not ident(s(name)) or
       s(comma) ~= ',' or not (ts[label] and ts[label].quoted) then return end
    i = close + 1
    while i < stop and s(i) == '.' do
      local field = i + 1
      local equals = field + 1
      if not ident(s(field)) or s(equals) ~= '=' then return end
      i = equals + 1
      local first = i
      while i < stop and s(i) ~= ',' and s(i) ~= 'MACHINE_END' do
        if s(i) == ';' or closes[s(i)] or (opens[s(i)] and not ts[i].mate) or
           (s(i) == '.' and ident(s(i + 1)) and s(i + 2) == '=') or machine_start[s(i)] then return end
        i = after(i)
      end
      if i == first then return end
      if s(i) == ',' then i = i + 1 end
    end
    if i < stop and s(i) == 'MACHINE_END' and ts[i].line > ts[i - 1].line and
       (i + 1 == stop or ts[i + 1].line > ts[i].line) then return i + 1 end
  end

  local function outline_macro(i, stop, owner, member, fields)
    if not member and not fields and machine_start[s(i)] then return machine(i, stop) end
    local macro_open = i + 2
    local macro_arg = macro_open + 1
    local macro_close = macro_arg + 1
    local param_open = macro_close + 1
    if not member and not fields and s(i) == 'void' and s(i + 1) == 'XOR_FUNC_NAME' and
       s(macro_open) == '(' and ts[macro_open].mate == macro_close and s(macro_arg) == '<number>' and s(param_open) == '(' then
      local params = ts[param_open].mate
      local body = params and s(params + 1) == '{' and ts[params + 1].mate
      if body and body < stop then return body + 1 end
    end
    if not member and not fields and s(i) == 'SECTIONS' and s(i + 1) == '{' and ts[i + 1].mate and
       ts[i + 1].mate < stop and s(i + 2) == '.' then return after(i + 1) end
    -- A standalone, balanced function-like macro can supply its own
    -- declaration terminator or introduce a body. Do not consume a following
    -- declaration as part of its signature. Never skip an unmatched group.
    local name = s(i)
    local next = i + 1
    if ident(name) and not member and (outline_bare[name] or macros[name] and name:match('^_*[A-Z][A-Z_0-9]+$')) and
       (next == stop or (ts[next].line > ts[i].line and ident(s(next)))) then return next end
    if not ident(name) or nonname[name] or call_attr(i) or (member and name == owner) or
       not (macros[name] or outline_call[name] or name:match('^_*[A-Z][A-Z_0-9]+$')) or s(i + 1) ~= '(' then return end
    local close = ts[i + 1].mate
    if not close then return end
    next = close + 1
    if s(next) == '{' then
      local body = ts[next].mate
      if body and body < stop then return body + 1 end
    elseif next == stop or (ts[next].line > ts[close].line and ident(s(next))) then
      return next
    end
  end

  local function skip_attr(i)
    while true do
      if s(i) == '[' and s(i + 1) == '[' and ts[i].mate then i = after(i)
      elseif call_attr(i) and s(i + 1) == '(' and ts[i + 1].mate then i = after(i + 1)
      elseif bare_attr[s(i)] then i = i + 1
      else return i end
    end
  end

  local function angle(i, step, param_end)
    local depth = 0
    while ts[i] and (not param_end or i < param_end) do
      local v = s(i)
      if v == ';' or v == '{' or v == '}' or (param_end and v == '=') then return nil end
      if (step == 1 and v == '<') or (step == -1 and v == '>') then depth = depth + 1
      elseif (step == 1 and v == '>') or (step == -1 and v == '<') then
        depth = depth - 1
        if depth == 0 then return i + step end
      elseif opens[v] or closes[v] then
        local mate = ts[i].mate
        -- Do not jump back into the enclosing group or out of this scan.
        if not mate or (mate - i) * step <= 0 or (param_end and mate >= param_end) then return nil end
        i = mate
      end
      i = i + step
    end
  end

  local function head(first)
    local i = skip_attr(first)
    local alias = false
    while modifiers[s(i)] or (cpp and s(i) == 'template' and s(i + 1) == '<') do
      if s(i) == 'typedef' then alias = true end
      if s(i) == 'template' then
        i = angle(i + 1, 1)
        if not i then return first, alias end
      else i = i + 1 end
      i = skip_attr(i)
    end
    return i, alias
  end

  local function aliases(first, stop, owner, start)
    local i, name = first, nil
    while i <= stop do
      local v = s(i)
      if v == ',' or i == stop then
        if name then emit('typedef', name, owner, start, ts[stop].line) end
        name = nil
      elseif v == '(' then
        if (s(i + 1) == '*' or s(i + 1) == '&') and ident(s(i + 2)) then name = s(i + 2) end
        i = after(i) - 1
      elseif v == '[' or v == '{' then i = after(i) - 1
      elseif cpp and v == '<' then
        local next = angle(i, 1)
        if next and next <= stop then i = next - 1 end
      elseif ident(v) then name = v end
      i = i + 1
    end
  end

  local function parameter_list(i)
    -- Reject obvious direct-initializer arguments. Identifier-only forms
    -- are ambiguous without type information; treat them as declarations.
    local j, stop = i + 1, ts[i].mate
    local first, default = true, false
    while j < stop do
      local v = s(j)
      if first and (ts[j].quoted or v == '<number>' or v == '{' or v == 'true' or v == 'false' or v == 'nullptr') then
        return false
      end
      first = v == ','
      if first then default = false elseif v == '=' then default = true end
      if cpp and v == '<' then
        -- A template-id needs a name before '<' and must close inside the
        -- parameter list without crossing into another default argument.
        local next = ident(s(j - 1)) and angle(j, 1, stop)
        if not default then
          -- An obvious expression operand after '>' rules out a type here.
          if not next or ts[next].quoted or s(next) == '<number>' then return false end
        end
        j = next or (j + 1)
      else j = after(j) end
    end
    return true
  end

  local function callable(i, first, owner, member)
    local j = i - 1
    if cpp and s(j) == '>' then
      local left = angle(j, -1)
      if not left then return nil end
      j = left
    end
    local name = s(j)
    local arrow = cpp and name == '->' and s(j - 1) == 'operator'
    if arrow then name = 'operator->'; j = j - 1 end
    if (not arrow and not ident(name)) or nonname[name] or call_attr(j) or not parameter_list(i) then return nil end
    local destructor = cpp and s(j - 1) == '~'
    if destructor then name = '~' .. name; j = j - 1 end
    local qualified
    if cpp and s(j - 1) == '::' then
      local k = j - 2
      if s(k) == '>' then k = angle(k, -1) or k end
      if ident(s(k)) then qualified = s(k) end
      -- Walk back through any earlier components to require a type prefix
      -- for ordinary functions and qualified methods, but not constructors.
      while ident(s(k)) and s(k - 1) == '::' do
        k = k - 2
        if s(k) == '>' then k = angle(k, -1) or k end
      end
      j = k
    end
    local class = qualified or (member and owner)
    if j <= first and (not class or (name ~= class and name ~= '~' .. class)) then return nil end
    if j > first and (s(j - 1) == '.' or s(j - 1) == '->') then return nil end
    return name, qualified
  end

  local function ctor_body(i)
    -- Skip a list of member/base initializers, including braced initializers.
    repeat
      i = i + 1
      while ident(s(i)) or s(i) == '::' or s(i) == '<' do
        if s(i) == '<' then
          i = angle(i, 1)
          if not i then return nil end
        else i = i + 1 end
      end
      if (s(i) ~= '(' and s(i) ~= '{') or not ts[i].mate then return nil end
      i = after(i)
    until s(i) ~= ','
    if s(i) == '{' then return i end
  end

  local function starts_prototype(i)
    -- A declarator for the just-closed aggregate needs no type prefix.
    -- A second name before the parameter list suggests a new declaration.
    local start = i
    i = skip_attr(i)
    while s(i) == '__packed' do i = skip_attr(i + 1) end
    if start ~= i or not ident(s(i)) then return false end
    i = i + 1
    while s(i) == '*' or (cpp and (s(i) == '&' or s(i) == '&&')) or
          s(i) == 'const' or s(i) == 'volatile' or s(i) == 'restrict' do i = i + 1 end
    local name = s(i)
    return ident(name) and not (call_attr(i) or name == 'asm' or name == '__asm' or name == '__asm__') and s(i + 1) == '('
  end

  -- Include files can supply individual initializer elements, not only
  -- declarations. Require a closed element and its own separating comma.
  local function initializer_entry(i, stop, in_list)
    local name = s(i)
    local next = i + 1
    if name == '{' then
      if not ts[i].mate then return end
      next = after(i)
    elseif (macros[name] or initializer_call[name]) and s(next) == '(' and ts[next].mate then
      next = after(next)
    elseif name == '<number>' or (name and (name:match('^__NR_[%w_]+$') or name:match('^KEY_[%w_]+$') or
                                           in_list and name:match('^[A-Z][A-Z_0-9]+$'))) then
      -- Constant list element.
    else return end
    if next < stop and s(next) == ',' then return next + 1 end
    if in_list and next == stop and (name == '<number>' or name == '{' or
                                    name:match('^KEY_[%w_]+$')) then return next end
  end

  -- C permits storage-class and qualifier specifiers after an aggregate.
  -- Require an actual declarator after them, not another declaration's type.
  local aggregate_suffix = {static=true, ['extern']=true, ['register']=true, ['auto']=true,
                            ['const']=true, volatile=true, restrict=true}
  local function aggregate_tail(i, stop, kind, name, fields)
    if aggregate_suffix[s(i)] then
      if kind ~= 'struct' and kind ~= 'union' and kind ~= 'enum' then return end
      while aggregate_suffix[s(i)] do i = i + 1 end
      -- Do not absorb a new declaration with its own type.
      if not ident(s(i)) or nonname[s(i)] or not (s(i + 1) == '[' or s(i + 1) == '=' or
         s(i + 1) == ',' or s(i + 1) == ';') then return end
    end
    if starts_prototype(i) then return end
    while i < stop do
      local v = s(i)
      if v == ';' then return i end
      if v == '}' or v == '<asm>' or (nonname[v] and not attr[v] and
         not (v == 'class' and fields and not name and s(i + 1) == ';')) or
         (opens[v] and not ts[i].mate) then return end
      i = after(i)
    end
  end

  -- Old-style C definitions must supply a body. For a K&R declaration list,
  -- require every identifier in the parameter list to be declared exactly once.
  local legacy_type = {
    int=true, char=true, float=true, double=true, long=true, short=true, signed=true, unsigned=true,
    const=true, volatile=true, struct=true, union=true, enum=true, _Bool=true,
  }
  local function legacy_function(i, first, stop)
    if cpp or s(i) ~= '(' or not ts[i].mate or not ident(s(i - 1)) or nonname[s(i - 1)] then return end
    local close = ts[i].mate
    local body = close + 1
    if s(body) == '{' then
      -- Implicit-int definition with a typed parameter list.
      if first == i - 1 and not macros[s(first)] and not s(first):match('^_*[A-Z][A-Z_0-9]+$') and parameter_list(i) then
        return body
      end
      return
    end
    if not ident(s(body)) then return end
    local names, remaining, k = {}, 0, i + 1
    while k < close do
      local name = s(k)
      if not ident(name) or nonname[name] or names[name] then return end
      names[name], remaining = true, remaining + 1
      k = k + 1
      if k < close then
        if s(k) ~= ',' or k + 1 == close then return end
        k = k + 1
      end
    end
    if remaining == 0 then return end
    local restart
    while remaining > 0 and body < stop do
      -- A K&R declaration starts with a type, not just a parameter name.
      local specifier = s(body)
      if not ident(specifier) or (nonname[specifier] and not legacy_type[specifier]) then return nil, restart end
      repeat
        body = body + 1
        local name
        while body < stop and (ident(s(body)) or s(body) == '*' or (s(body) == '[' and ts[body].mate)) do
          if ident(s(body)) then name = s(body) end
          body = after(body)
        end
        if not names[name] then return nil, restart end
        names[name], remaining = nil, remaining - 1
      until s(body) ~= ','
      if s(body) ~= ';' then return nil, restart end
      body = body + 1
      restart = body
    end
    if remaining == 0 and s(body) == '{' then return body end
    return nil, restart
  end

  -- A source consisting of one compound statement can be included after a
  -- function declarator. Do not turn an arbitrary balanced prefix into a body.
  local function statement_block(i, stop, depth)
    if depth > max_scope then error('limit:scope') end
    local j, first = i + 1, i + 1
    while j < stop do
      local v, prev = s(j), s(j - 1)
      local mate = ts[j].mate
      if v == '<asm>' then return false
      elseif v == ';' then
        if prev == '=' or prev == ',' or prev == '*' or prev == ':' then return false end
        first = j + 1
      elseif v == '{' then
        if not mate or mate >= stop then return false end
        local header = prev == ')' and ts[j - 1].mate
        local control = header and s(header - 1)
        if j == first or (j == first + 1 and s(first) == 'else') or
           (header and (header == first + 1 or (s(first) == 'else' and header == first + 2)) and
            (control == 'if' or control == 'for' or control == 'while' or control == 'switch')) then
          if not statement_block(j, mate, depth + 1) then return false end
          first = mate + 1
        end
      elseif opens[v] and not mate then return false end
      j = after(j)
    end
    return first == stop
  end

  local function included_body(i, stop)
    if s(i) == '{' and ts[i].mate == stop - 1 and statement_block(i, stop - 1, 0) then return stop end
  end

  local function assembly_function(i, stop)
    local ending, name = asm_func[s(i)], s(i + 2)
    if not ending or s(i + 1) ~= '(' or not ident(name) or ts[i + 1].mate ~= i + 1 + 2 then return end
    local j = i + 4
    while j < stop and ts[j].line > ts[j - 1].line do
      local v = s(j)
      if v == ending and s(j + 1) == '(' and s(j + 2) == name and ts[j + 1].mate == j + 1 + 2 and
         (j + 4 == stop or ts[j + 4].line > ts[j + 1 + 2].line) then return j + 4 end
      if v == '<asm>' and ending == 'SYM_CODE_END' and (ts[j].asm_end == 'endr' or
         (j == i + 4 and ts[j].asm_end == '=' and ts[j + 1] and ts[j + 1].asm_end == 'endr')) then
        j = j + 1
      elseif ending == 'FUNC_END' and ppc_insn[v] then
        local first = j
        repeat
          j = j + 1
        until j == stop or ts[j].line ~= ts[first].line
        local text = src:sub(ts[first].p, (src:find('\n', ts[first].p, true) or (#src + 1)) - 1)
        if v == 'blr' then
          if j ~= first + 1 then return end
        else
          local rhs = text:match('^[a-z0-9]+[ \t]+[a-z]+[0-9]+[ \t]*,[ \t]*(.-)[ \t\r]*$')
          if not rhs or not (rhs:match('^[+-]?%d+$') or rhs:match('^[+-]?%d+%([a-z]+%d+%)$') or
             rhs:match('^[a-z]+%d+,[a-z]+%d+$') or rhs:match('^[a-z]+%d+,[+-]?%d+$')) then return end
        end
      else return end
    end
  end

  local scope
  scope = function(i, stop, owner, member, depth, fields)
    if depth > max_scope then error("limit:scope") end
    local in_list = false
    while i < stop do
      local initializer = depth == 0 and initializer_entry(i, stop, in_list)
      in_list = initializer ~= nil and initializer ~= false
      local next = initializer or (depth == 0 and i == 1 and not cpp and not has_conditional and included_body(i, stop))
      if depth == 0 and cpp and asm_func[s(i)] then
        next = assembly_function(i, stop)
        if not next then partial = true; return end
      elseif depth == 0 and cpp and asm_func_end[s(i)] then partial = true; return
      else next = next or outline_macro(i, stop, owner, member, fields) end
      if next then i = next
      elseif fields and (member_splice[s(i)] or (i + 1 == stop and ts[i].field_macro)) then
        i = i + 1
      elseif not member and not fields and machine_start[s(i)] then partial = true; return
      elseif s(i) == ';' or s(i) == '<asm>' then i = i + 1
      elseif member and (s(i) == 'public' or s(i) == 'private' or s(i) == 'protected') and s(i + 1) == ':' then
        i = i + 2
      else
        local first, alias = head(i)
        local kind, name, has_body, declared, qualified = s(first), nil, false, nil, nil
        local header = first
        if (aggregate[kind] and (cpp or kind ~= 'class')) or (cpp and kind == 'namespace') then
          local j = skip_attr(first + 1)
          if kind == 'enum' and cpp and (s(j) == 'class' or s(j) == 'struct') then j = skip_attr(j + 1) end
          if ident(s(j)) then
            name = s(j)
            j = skip_attr(j + 1)
            if cpp and kind == 'namespace' then
              while s(j) == '::' and ident(s(j + 1)) do name = name .. '::' .. s(j + 1); j = j + 2 end
            end
            if cpp and s(j) == '<' then j = angle(j, 1) or j end
            if s(j) == 'final' and cpp then j = j + 1 end
          end
          if s(j) == '{' or (name and (s(j) == ';' or (cpp and s(j) == ':'))) then
            header = j
            has_body = s(j) ~= ';'
          else kind = nil end
        elseif cpp and kind == 'extern' and (s(first + 1) == '"C"' or s(first + 1) == '"C++"') then
          if s(first + 2) == '{' then header = first + 2; has_body = true; kind = 'linkage'
          else kind = nil; header = skip_attr(first + 2); first = header end
        else kind = nil end
        local j, assignment = header, false
        local done = false
        while j < stop do
          local v = s(j)
          if v == '<asm>' then
            partial = true
            i = j + 1
            done = true
            break
          elseif v == ';' then
            if kind and name and kind ~= 'union' and not has_body then emit(kind, name, owner, ts[i], ts[j].line)
            elseif alias then aliases(first, j, owner, ts[i])
            elseif declared then emit((member or qualified) and 'method' or 'prototype', declared, qualified or owner, ts[i], ts[j].line) end
            i = j + 1
            done = true
            break
          elseif v == '{' then
            local close = ts[j].mate
            if has_body then
              local last = close
              if kind ~= 'namespace' and kind ~= 'linkage' and close then
                last = aggregate_tail(close + 1, stop, kind, name, fields)
              end
              if last and name and kind ~= 'union' then emit(kind, name, owner, ts[i], ts[last].line) end
              if kind ~= 'enum' then
                local inside = name or owner
                local is_member = cpp and aggregate[kind] or (kind == 'linkage' and member)
                if kind == 'namespace' or kind == 'linkage' or aggregate[kind] then
                  scope(j + 1, close or stop, inside, is_member, depth + 1, aggregate[kind])
                end
              end
              if alias and last then aliases(close + 1, last, owner, ts[i]) end
              if not last then
                partial = true
                if not close then return end
              end
              i = (last or close) + 1
              done = true
              break
            elseif declared then
              if not close then partial = true; return end
              emit((member or qualified) and 'method' or 'func', declared, qualified or owner, ts[i], ts[close].line)
              i = close + 1
              done = true
              break
            end
            if not close then partial = true; return end
            j = close + 1
          elseif v == '(' or v == '[' then
            if not ts[j].mate then partial = true; return end
            if v == '(' and not (kind or alias or assignment or declared or call_attr(j - 1)) then
              local body, incomplete
              if not member and not fields then body, incomplete = legacy_function(j, first, stop) end
              if body then
                declared, j = s(j - 1), body - 1
              elseif incomplete then
                partial = true
                i, done = incomplete, true
                break
              else
                local inner = j + 2 + 1
                local pointer = not cpp and j > first and s(j + 1) == '*' and ident(s(j + 2)) and s(inner) == '('
                local close = ts[j].mate
                if pointer and ts[inner].mate == close - 1 and s(close + 1) == '(' and ts[close + 1].mate and
                   parameter_list(inner) and parameter_list(close + 1) then
                  declared = s(j + 2)
                else
                  declared, qualified = callable(j, first, owner, member)
                  if not declared and not nonname[s(j - 1)] then assignment = true end
                end
              end
            end
            j = after(j)
          elseif v == ':' and cpp and declared then
            j = ctor_body(j)
            if not j then partial = true; return end
          elseif v == '=' then assignment = true; j = j + 1
          elseif v == ',' and declared then declared = nil; assignment = true; j = j + 1
          else j = j + 1 end
        end
        if not done then partial = true; return end
      end
    end
  end

  if partial or #alternatives == 0 then
    scope(1, #ts + 1, '', false, 0)
  else
    -- Iterative DFS bounds decision work as well as projected tokens. Each
    -- arm requires its own predicate and the negations of earlier predicates.
    local tokens, choices, values, undo, levels = ts, {}, {}, {}, {}
    local budget, runs, i = max_tokens, 0, #alternatives
    local invalid = false
    local function require_value(key, value)
      if not key then return true end
      if values[key] ~= nil then return values[key] == value end
      values[key] = value
      undo[#undo + 1] = key
      return true
    end
    seen = {}
    while i <= #alternatives do
      if budget <= 0 then partial = true; break end
      if i == 0 then
        budget = budget - #tokens
        if budget < 0 then partial = true; break end
        runs = runs + 1
        local balanced
        ts, balanced = project(tokens, alternatives, choices)
        if not ts then invalid = true; break end
        if not balanced then partial = true end
        scope(1, #ts + 1, '', false, 0)
        i = 1
      else
        budget = budget - 1
        local frame = alternatives[i]
        local level = levels[i] or {next=1, mark=#undo}
        levels[i] = level
        while #undo > level.mark do values[undo[#undo]] = nil; undo[#undo] = nil end
        choices[frame] = nil
        if frame.enclosing and choices[frame.enclosing] ~= frame.in_arm then
          if level.next == 1 then level.next = 2; i = i - 1
          else levels[i] = nil; i = i + 1 end
        else
          local range = frame.ranges[level.next]
          if not range then levels[i] = nil; i = i + 1
          else
            level.next = level.next + 1
            local ok = require_value(range.key, not range.negated)
            local denied = range.denied
            while denied and ok and budget > 0 do
              budget = budget - 1
              ok = require_value(denied.key, not denied.negated)
              denied = denied.parent
            end
            if ok and not denied then choices[frame] = range; i = i - 1 end
          end
        end
      end
    end
    if invalid then
      -- Keep the unconditional prefix, not rows that require choosing a
      -- balanced configuration when another configuration is broken.
      local first = #tokens + 1
      for k = 1, #alternatives do
        if alternatives[k].start < first then first = alternatives[k].start end
      end
      local confirmed = {}
      for k = 1, #records do
        if k <= macro_count or not tokens[first] or records[k].last < tokens[first].line then
          confirmed[#confirmed + 1] = records[k]
        end
      end
      records = confirmed
      partial = true
    end
    if runs == 0 then partial = true end
  end

  -- Preserve the existing lexical inventory when all structural projections
  -- work. If it is ambiguous, discard its rows and retry in one local context.
  -- Lexer failures (unterminated literals, comments, directives or GAS) are
  -- never recovered by hiding the offending input in another arm.
  if partial and has_conditional and not no_replay then
    local budget, choices, saved = max_tokens, {}, records
    local cost = #src + 1
    local function advance(decisions)
      for k = #decisions, 1, -1 do
        local d = decisions[k]
        local value = (choices[d.key] or 0) + 1
        if value <= d.count then choices[d.key] = value; return true end
        choices[d.key] = nil
      end
    end
    partial = true
    while budget >= cost do
      local pp = preprocessing_context(language, choices, include_guard)
      records, macros, seen = {}, {}, nil
      ts, partial = lex(src, emit, pp)
      -- Charge for rescanning even an almost empty projection.
      budget = budget - cost - #pp.decisions
      if budget < 0 then partial = true; break end
      if not partial and not pp.rejected then
        scope(1, #ts + 1, '', false, 0)
        if not partial then break end
      end
      partial = true
      -- Mixed assembler headers may recover only in the default context.
      if assembly_context or not advance(pp.decisions) then break end
    end
    if partial then records = saved end
  end
  table.sort(records, function(a, b)
    if a.p ~= b.p then return a.p < b.p end
    return a.order < b.order
  end)
  local rows = {}
  for i = 1, #records do rows[i] = records[i].row end
  return partial and 'partial' or 'complete', rows
end

return {
  contract = 1,
  id = "c-family",
  version = 8,
  languages = {
    c = {
      extensions = { "c" },
      kinds = { "func", "prototype", "macro", "typedef", "enum", "struct" },
    },
    cpp = {
      extensions = { "cc", "cpp", "cxx", "hpp" },
      kinds = { "func", "method", "class", "namespace", "prototype", "macro", "typedef", "enum", "struct" },
    },
    ["c-family"] = {
      extensions = { "h" },
      kinds = { "func", "method", "class", "namespace", "prototype", "macro", "typedef", "enum", "struct" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-c-family.lua"
end)()

---Provider identifier registered with we.index.register.
---@type string
local PROVIDER_ID = "c-family"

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
_index_c_family = {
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
