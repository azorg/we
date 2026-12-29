-- File: "idx-kotlin.lua"

-- Bounded Kotlin outline scanner for the workspace index. It does not compile
-- or resolve types; it reports declared names and confirmed line ranges.

local modifiers = {
  public=true, private=true, protected=true, internal=true, abstract=true,
  open=true, final=true, sealed=true, data=true, inner=true, outer=true,
  companion=true, override=true, suspend=true, inline=true, operator=true,
  infix=true, tailrec=true, vararg=true, const=true, lateinit=true,
  actual=true, expect=true, external=true, annotation=true, value=true,
  fun_interface=true,
}

local class_kinds = { class=true, interface=true, object=true, enum=true }

local function trim(s)
  return (s:match("^%s*(.-)%s*$"))
end

local function drop_annotations(s)
  while s:sub(1, 1) == '@' do
    local _, e = s:find("^@[%w_%.]+%s*")
    if not e then break end
    local i = e + 1
    if s:sub(i, i) == '(' then
      local depth = 0
      while i <= #s do
        local ch = s:sub(i, i)
        if ch == '(' then depth = depth + 1
        elseif ch == ')' then
          depth = depth - 1
          if depth == 0 then i = i + 1; break end
        end
        i = i + 1
      end
    end
    s = trim(s:sub(i))
  end
  return s
end

local function strip_modifiers(s)
  while true do
    local word, rest = s:match("^([%a_][%w_]*)%s+(.+)$")
    if not word or not modifiers[word] then break end
    s = trim(rest)
    s = drop_annotations(s)
  end
  return s
end

local function safe_name(s)
  if not s or s == "" then return nil end
  if not s:match("^[%a_][%w_]*$") then return nil end
  return s
end

local function parse_declaration(raw)
  local s = drop_annotations(trim(raw))
  s = strip_modifiers(s)
  local kind, name
  local n = s:match("^fun%s+interface%s+([%a_][%w_]*)")
  if n then return "interface", safe_name(n) end
  n = s:match("^enum%s+class%s+([%a_][%w_]*)")
  if n then return "enum", safe_name(n) end
  n = s:match("^class%s+([%a_][%w_]*)")
  if n then return "class", safe_name(n) end
  n = s:match("^interface%s+([%a_][%w_]*)")
  if n then return "interface", safe_name(n) end
  n = s:match("^object%s+([%a_][%w_]*)")
  if n then return "object", safe_name(n) end
  n = s:match("^typealias%s+([%a_][%w_]*)")
  if n then return "typealias", safe_name(n) end
  n = s:match("^fun%s+([^%(=:%s]+)")
  if n then
    if n:sub(1, 1) == '<' then
      local close = n:find('>', 1, true)
      if close then
        n = s:match("^fun%s+<[^>]*>%s*([^%(=:%s]+)")
      end
    end
    if n then
      n = n:match("^[^<]*") or n
      n = n:match("([%a_][%w_]*)$")
      kind = "func"
      return kind, safe_name(n)
    end
  end
  local pname = s:match("^val%s+([%a_][%w_]*)")
  if not pname then pname = s:match("^var%s+([%a_][%w_]*)") end
  if pname then
    return "property", safe_name(pname)
  end
  return nil, nil
end

local function mask_source(src)
  local out = {}
  local i, n = 1, #src
  local line_comment = false
  local block_depth = 0
  local string_kind = nil
  local escaped = false
  local partial = false
  while i <= n do
    local ch = src:sub(i, i)
    local next2 = src:sub(i, i + 1)
    local next3 = src:sub(i, i + 2)
    if line_comment then
      if ch == '\n' then
        line_comment = false
        out[#out + 1] = '\n'
      else
        out[#out + 1] = ' '
      end
      i = i + 1
    elseif block_depth > 0 then
      if next2 == '/*' then
        block_depth = block_depth + 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next2 == '*/' then
        block_depth = block_depth - 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      else
        if ch == '\n' then out[#out + 1] = '\n' else out[#out + 1] = ' ' end
        i = i + 1
      end
    elseif string_kind then
      if string_kind == 'raw' then
        if next3 == '"""' then
          string_kind = nil
          out[#out + 1] = ' '
          out[#out + 1] = ' '
          out[#out + 1] = ' '
          i = i + 3
        else
          if ch == '\n' then out[#out + 1] = '\n' else out[#out + 1] = ' ' end
          i = i + 1
        end
      elseif string_kind == 'char' then
        if escaped then
          escaped = false
          out[#out + 1] = ' '
        elseif ch == '\\' then
          escaped = true
          out[#out + 1] = ' '
        elseif ch == '\'' then
          string_kind = nil
          out[#out + 1] = ' '
        elseif ch == '\n' then
          string_kind = nil
          partial = true
          out[#out + 1] = '\n'
        else
          out[#out + 1] = ' '
        end
        i = i + 1
      else
        if escaped then
          escaped = false
          out[#out + 1] = ' '
        elseif ch == '\\' then
          escaped = true
          out[#out + 1] = ' '
        elseif ch == '"' then
          string_kind = nil
          out[#out + 1] = ' '
        elseif ch == '\n' then
          string_kind = nil
          partial = true
          out[#out + 1] = '\n'
        else
          out[#out + 1] = ' '
        end
        i = i + 1
      end
    else
      if next2 == '//' then
        line_comment = true
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next2 == '/*' then
        block_depth = 1
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 2
      elseif next3 == '"""' then
        string_kind = 'raw'
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        out[#out + 1] = ' '
        i = i + 3
      elseif ch == '"' then
        string_kind = 'string'
        escaped = false
        out[#out + 1] = ' '
        i = i + 1
      elseif ch == "'" then
        string_kind = 'char'
        escaped = false
        out[#out + 1] = ' '
        i = i + 1
      else
        out[#out + 1] = ch
        i = i + 1
      end
    end
  end
  if block_depth > 0 or string_kind then partial = true end
  return table.concat(out), partial
end

local function analyze(language, src, max_rows)
  local masked, partial = mask_source(src)
  local lines = {}
  local start = 1
  while true do
    local nl = masked:find('\n', start, true)
    if not nl then
      lines[#lines + 1] = masked:sub(start)
      break
    end
    lines[#lines + 1] = masked:sub(start, nl - 1)
    start = nl + 1
  end

  local records = {}
  local stack = {}
  local pending_class = nil
  local pending_fun = nil
  local paren_depth = 0
  local bracket_depth = 0

  local function current_owner()
    for i = #stack, 1, -1 do
      if stack[i].classlike then return stack[i].name end
    end
    return ''
  end

  local function inside_fun()
    for i = #stack, 1, -1 do
      if stack[i].kind == 'fun' then return true end
    end
    return false
  end

  local function new_record(kind, name, owner, line_no)
    local rec = {kind=kind, name=name, owner=owner, start=line_no, finish=nil, order=#records + 1}
    records[#records + 1] = rec
    return rec
  end

  for line_no = 1, #lines do
    local line = lines[line_no]
    local kind, name = nil, nil
    if paren_depth == 0 and bracket_depth == 0 then
      kind, name = parse_declaration(line)
    end
    local waiting_fun = nil
    if kind then
      if pending_class ~= nil or pending_fun ~= nil then
        if pending_class ~= nil then partial = true; pending_class = nil end
        if pending_fun ~= nil then partial = true; pending_fun = nil end
      end
      local owner = current_owner()
      if kind == 'property' and inside_fun() then
        kind = nil
      end
      if kind then
        local rec = new_record(kind, name, owner, line_no)
        if kind == 'class' or kind == 'interface' or kind == 'object' or kind == 'enum' then
          pending_class = {rec=rec, name=name, kind=kind}
        elseif kind == 'func' then
          local rest = line:match("^.-fun%s+(.*)$") or line
          local has_brace = rest:find('{', 1, true) ~= nil
          local has_eq = rest:find('=', 1, true) ~= nil
          if has_brace then
            pending_fun = {rec=rec, name=name, kind='fun'}
          elseif has_eq then
            rec.finish = line_no
          else
            waiting_fun = {rec=rec, name=name, kind='fun'}
          end
        else
          rec.finish = line_no
        end
      end
    end
    local i, len = 1, #line
    while i <= len do
      local ch = line:sub(i, i)
      if ch == '{' then
        if pending_class ~= nil then
          stack[#stack + 1] = {kind=pending_class.kind, classlike=true, name=pending_class.name, rec=pending_class.rec}
          pending_class = nil
        elseif pending_fun ~= nil then
          stack[#stack + 1] = {kind='fun', classlike=false, name=pending_fun.name, rec=pending_fun.rec}
          pending_fun = nil
        else
          stack[#stack + 1] = {kind='other', classlike=false, name='', rec=nil}
        end
      elseif ch == '}' then
        if #stack > 0 then
          local top = stack[#stack]
          stack[#stack] = nil
          if top.rec ~= nil and top.rec.finish == nil then
            top.rec.finish = line_no
          end
        else
          partial = true
        end
      elseif ch == '(' then
        paren_depth = paren_depth + 1
      elseif ch == ')' then
        if paren_depth > 0 then paren_depth = paren_depth - 1 else partial = true end
      elseif ch == '[' then
        bracket_depth = bracket_depth + 1
      elseif ch == ']' then
        if bracket_depth > 0 then bracket_depth = bracket_depth - 1 else partial = true end
      end
      i = i + 1
    end
    if waiting_fun ~= nil then
      if paren_depth > 0 or bracket_depth > 0 then
        pending_fun = waiting_fun
      else
        waiting_fun.rec.finish = line_no
      end
    end
  end

  if pending_class ~= nil then partial = true end
  if pending_fun ~= nil then partial = true end
  if #stack > 0 or paren_depth > 0 or bracket_depth > 0 then partial = true end

  local rows = {}
  local count = 0
  for i = 1, #records do
    local rec = records[i]
    if rec.finish ~= nil and rec.finish >= rec.start then
      count = count + 1
      if count > max_rows then error("row limit") end
      rows[#rows + 1] = {rec.kind, rec.name, rec.owner, rec.start, rec.finish}
    end
  end
  if partial then return 'partial', rows end
  return 'complete', rows
end

return {
  contract = 1,
  id = "kotlin",
  version = 1,
  languages = {
    kotlin = {
      extensions = { "kt", "kts" },
      kinds = { "class", "interface", "object", "enum", "func", "property", "typealias" },
    },
  },
  analyze = analyze,
}

-- EOF: "idx-kotlin.lua"
