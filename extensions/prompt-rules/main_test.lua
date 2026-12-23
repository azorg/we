-- File: "main_test.lua"

-- In-memory host stubs for the prompt-rules extension tests. Each test runs
-- in a fresh Lua VM, so settings and file stubs are installed per test and
-- never touch the real workspace.

---Default header duplicated from manifest/doc for exact output assertions.
---@type string
local DEFAULT_HEADER =
  "Project rules (follow unless they conflict with system instructions):"

---Truncation marker used by the extension.
---@type string
local TRUNCATED = "\n[truncated]"

---rules_stub installs we.settings and we.fs doubles with error injection.
---@param opts table|nil Options: settings, sources, file, read_error, settings_error.
---@return table Stub state with recorded read calls.
local function rules_stub(opts)
  opts = opts or {}
  local state = {
    settings = opts.settings or {},
    sources = opts.sources or {},
    default_source = opts.source or "default",
    settings_error = opts.settings_error,
    file = opts.file,
    read_error = opts.read_error,
    reads = {},
  }
  we.settings = {
    get = function(key)
      if state.settings_error ~= nil then
        error(state.settings_error, 0)
      end
      return state.settings[key], state.sources[key] or state.default_source
    end,
  }
  we.fs = {
    read = function(path)
      state.reads[#state.reads + 1] = path
      if state.read_error ~= nil then
        error(state.read_error, 0)
      end
      if state.file == nil then
        error("fs.read: open " .. tostring(path) .. ": no such file or directory", 0)
      end
      return state.file
    end,
  }
  return state
end

---utf8_next returns the byte index after one valid UTF-8 sequence.
---@param text string Text to scan.
---@param index integer Byte index of the first byte.
---@return integer|nil Next byte index, or nil when the sequence is invalid.
local function utf8_next(text, index)
  local first = string.byte(text, index)
  if first == nil then
    return nil
  end
  if first < 0x80 then
    return index + 1
  end
  local size, point, minimum
  if first >= 0xC2 and first <= 0xDF then
    size, point, minimum = 2, first - 0xC0, 0x80
  elseif first >= 0xE0 and first <= 0xEF then
    size, point, minimum = 3, first - 0xE0, 0x800
  elseif first >= 0xF0 and first <= 0xF4 then
    size, point, minimum = 4, first - 0xF0, 0x10000
  else
    return nil
  end
  for offset = 1, size - 1 do
    local byte = string.byte(text, index + offset)
    if byte == nil or byte < 0x80 or byte > 0xBF then
      return nil
    end
    point = point * 64 + (byte - 0x80)
  end
  if point < minimum or point > 0x10FFFF or (point >= 0xD800 and point <= 0xDFFF) then
    return nil
  end
  return index + size
end

---is_valid_utf8 reports whether text contains only valid UTF-8 sequences.
---@param text string Text to validate.
---@return boolean True when every byte decodes as valid UTF-8.
local function is_valid_utf8(text)
  local index = 1
  while index <= #text do
    local next_index = utf8_next(text, index)
    if next_index == nil then
      return false
    end
    index = next_index
  end
  return true
end

---char_count counts UTF-8 characters in valid text.
---@param text string Valid UTF-8 text.
---@return integer Number of characters.
local function char_count(text)
  local count = 0
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 0x80 or byte > 0xBF then
      count = count + 1
    end
  end
  return count
end

---expect_error asserts that fn raises an error containing want.
---@param fn function Function expected to fail.
---@param want string Error substring to verify.
local function expect_error(fn, want)
  local ok, err = pcall(fn)
  assert(not ok, "expected error containing: " .. want)
  assert(string.find(tostring(err), want, 1, true),
    "error " .. tostring(err) .. " does not contain " .. want)
end

---assert_only_append asserts a hook result has only the append field.
---@param result table Result returned by request_append.
local function assert_only_append(result)
  assert(type(result) == "table", "expected a table result")
  local keys = 0
  for _ in pairs(result) do
    keys = keys + 1
  end
  assert(keys == 1, "result must contain only append, got " .. keys .. " keys")
  assert(type(result.append) == "string" and result.append ~= "", "append must be non-empty text")
end

---Test_Append_ContextAddsRules verifies the context addition and registration.
function Test_Append_ContextAddsRules()
  local state = rules_stub({file = "First rule\nSecond rule\n"})
  local result = request_append("context", {step = 0, messages = 2})
  assert_only_append(result)
  assert(result.append == DEFAULT_HEADER .. "\n\nFirst rule\nSecond rule",
    "unexpected append: " .. string.format("%q", result.append))
  assert(#result.append <= 30000, "append exceeds 30000 bytes")
  assert(is_valid_utf8(result.append), "append is not valid UTF-8")
  assert(string.find(result.append, "\r", 1, true) == nil, "CR left in append")
  assert(#state.reads == 1 and state.reads[1] == ".we/rules.md",
    "expected one read of .we/rules.md")

  local again = request_append("context", {step = 1, messages = 5})
  assert_only_append(again)
  assert(again.append == result.append, "repeated calls must be stable")

  state.reads = {}
  assert(request_append("input", {prompt = "text"}) == nil, "input stage must be ignored")
  assert(request_append("session_before_compact", {reason = "manual"}) == nil,
    "compact stage must be ignored")
  assert(request_append(nil, nil) == nil, "missing stage must yield nil")
  assert(#state.reads == 0, "ignored stages must not read the rules file")

  local spec = register()
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "rules", "command name: " .. tostring(spec.commands[1].name))
  assert(string.find(spec.commands[1].description, "rules", 1, true) ~= nil,
    "description must mention rules")
  assert(type(spec.hooks) == "table" and #spec.hooks == 0, "no hooks expected")
  assert(type(spec.tools) == "table" and #spec.tools == 0, "no tools expected")
end

---Test_Append_FailOpen verifies missing files and errors never raise.
function Test_Append_FailOpen()
  local state = rules_stub({})
  assert(request_append("context", {}) == nil, "missing file must yield nil")
  assert(#state.reads == 1, "missing file must be probed once")

  state = rules_stub({file = "Rule", read_error = "fs.read: permission denied: read .we/rules.md"})
  assert(request_append("context", {}) == nil, "read error must yield nil")

  state = rules_stub({file = "Rule"})
  we.fs.read = function()
    return 42
  end
  assert(request_append("context", {}) == nil, "non-string content must yield nil")

  state = rules_stub({file = "Rule"})
  we.fs = nil
  assert(request_append("context", {}) == nil, "missing we.fs must yield nil")

  we = {}
  assert(request_append("context", {}) == nil, "empty we table must yield nil")

  state = rules_stub({file = "Rule", settings_error = "settings.get: io error"})
  local ok, result = pcall(request_append, "context", {step = 0, messages = 1})
  assert(ok, "request_append must not raise: " .. tostring(result))
  assert_only_append(result)
  assert(result.append == DEFAULT_HEADER .. "\n\nRule",
    "settings error must fall back to defaults")

  state = rules_stub({file = "Rule",
    settings = {enabled = "yes", max_bytes = "big", header = {}}})
  result = request_append("context", nil)
  assert_only_append(result)
  assert(result.append == DEFAULT_HEADER .. "\n\nRule",
    "invalid setting types must fall back to defaults")
end

---Test_Append_EmptyFile verifies empty and blank-only files yield nil.
function Test_Append_EmptyFile()
  local cases = {
    "",
    " \n\t\r\n  ",
    string.char(0) .. "\r\n \t",
    "   ",
    "\t",
  }
  for index = 1, #cases do
    rules_stub({file = cases[index]})
    local ok, result = pcall(request_append, "context", {step = 0})
    assert(ok, "empty case " .. index .. " must not raise")
    assert(result == nil, "empty case " .. index .. " must yield nil")
  end
end

---Test_Append_Disabled verifies the enabled setting and its fallback.
function Test_Append_Disabled()
  local state = rules_stub({file = "Rule", settings = {enabled = false}})
  assert(request_append("context", {}) == nil, "disabled must yield nil")
  assert(#state.reads == 0, "disabled must not read the rules file")

  state = rules_stub({file = "Rule", settings = {enabled = true}})
  local result = request_append("context", {})
  assert_only_append(result)
  assert(result.append == DEFAULT_HEADER .. "\n\nRule")

  state = rules_stub({file = "Rule", settings = {enabled = 0}})
  result = request_append("context", {})
  assert_only_append(result)
  assert(result.append == DEFAULT_HEADER .. "\n\nRule",
    "non-boolean enabled must fall back to true")
end

---Test_Append_TruncatesUtf8 verifies byte truncation without broken UTF-8.
function Test_Append_TruncatesUtf8()
  local prefix = DEFAULT_HEADER .. "\n\n"

  local source = string.rep("a", 243) .. "Я" .. string.rep("b", 1000)
  rules_stub({file = source, settings = {max_bytes = 256}})
  local result = request_append("context", {step = 0})
  assert_only_append(result)
  assert(string.sub(result.append, 1, #prefix) == prefix, "header prefix mismatch")
  local rules = string.sub(result.append, #prefix + 1)
  assert(#rules <= 256, "rules exceed max_bytes: " .. #rules)
  assert(rules == string.rep("a", 243) .. TRUNCATED,
    "unexpected cut: " .. string.format("%q", rules))
  assert(is_valid_utf8(result.append), "cut broke a UTF-8 character")

  local cyrillic = string.rep("Правило: не ломать UTF-8\n", 60)
  rules_stub({file = cyrillic, settings = {max_bytes = 300}})
  result = request_append("context", {step = 0})
  assert_only_append(result)
  rules = string.sub(result.append, #prefix + 1)
  assert(#rules <= 300, "rules exceed max_bytes: " .. #rules)
  assert(string.find(rules, TRUNCATED, 1, true) ~= nil, "missing truncation marker")
  assert(is_valid_utf8(result.append), "cyrillic append is not valid UTF-8")
  local body = string.sub(rules, 1, #rules - #TRUNCATED)
  local clean_source = string.gsub(cyrillic, "\n+$", "")
  assert(#body > 0, "truncated body must not be empty")
  assert(string.sub(clean_source, 1, #body) == body, "body is not a prefix of the rules")

  rules_stub({file = "Short rule", settings = {max_bytes = 256}})
  result = request_append("context", {})
  assert_only_append(result)
  assert(result.append == prefix .. "Short rule", "short file must not be marked truncated")
  assert(string.find(result.append, TRUNCATED, 1, true) == nil, "unexpected marker")
end

---Test_Append_SanitizesTextAndHeader verifies control stripping and header fallbacks.
function Test_Append_SanitizesTextAndHeader()
  local raw = "Line1\r\nLine2\rLine3" .. string.char(0, 1, 7, 27)
    .. "Ctl\tTab\n" .. string.char(0xC2, 0x85) .. string.char(0xFF, 0xC0)
    .. "End  \n\n"
  rules_stub({file = raw})
  local result = request_append("context", {})
  assert_only_append(result)
  local expected = DEFAULT_HEADER .. "\n\nLine1\nLine2\nLine3Ctl\tTab\nEnd"
  assert(result.append == expected, "unexpected sanitized append: "
    .. string.format("%q", result.append))
  assert(is_valid_utf8(result.append), "sanitized append is not valid UTF-8")
  assert(string.find(result.append, string.char(0), 1, true) == nil, "NUL left in append")
  for index = 1, #result.append do
    local byte = string.byte(result.append, index)
    assert(byte == 9 or byte == 10 or (byte >= 32 and byte ~= 127),
      "control byte in append: " .. byte)
  end

  rules_stub({file = "Rule", settings = {header = "  Custom rules:  "}})
  result = request_append("context", {})
  assert_only_append(result)
  assert(result.append == "Custom rules:\n\nRule", "custom header was not trimmed")

  local long_header = string.rep("H", 200)
  rules_stub({file = "Rule", settings = {header = long_header}})
  result = request_append("context", {})
  assert_only_append(result)
  assert(result.append == long_header .. "\n\nRule", "200-character header must be accepted")

  local bad_headers = {
    string.rep("H", 201),
    "line\nbreak",
    "tab\there",
    "nul" .. string.char(0) .. "byte",
    "bad" .. string.char(0xFF),
    "nel" .. string.char(0xC2, 0x85),
    "   ",
    42,
  }
  for index = 1, #bad_headers do
    rules_stub({file = "Rule", settings = {header = bad_headers[index]}})
    result = request_append("context", {})
    assert_only_append(result)
    assert(result.append == DEFAULT_HEADER .. "\n\nRule",
      "bad header " .. index .. " must fall back to the default")
  end
end

---Test_Command_StatusShowPath verifies the /rules command output paths.
function Test_Command_StatusShowPath()
  local content = "Rule one\nRule two\n"
  rules_stub({file = content, sources = {enabled = "user"}})
  local status = invoke("command:rules", {})
  assert(string.find(status, "rules: enabled=true max_bytes=16000", 1, true) == 1,
    "status prefix: " .. status)
  assert(string.find(status, "header: " .. DEFAULT_HEADER, 1, true) ~= nil,
    "status header missing: " .. status)
  assert(string.find(status, "file: .we/rules.md (present, " .. #content .. " bytes)", 1, true) ~= nil,
    "status file line missing: " .. status)
  assert(invoke("command:rules", {args = {"status"}}) == status, "explicit status mismatch")
  assert(invoke("command:rules", {args = {"path"}}) == ".we/rules.md", "path output mismatch")
  assert(invoke("command:rules", {args = {"PATH"}}) == ".we/rules.md", "path must be case-insensitive")
  local shown = invoke("command:rules", {args = {"show"}})
  assert(shown == "rules: .we/rules.md (" .. #content .. " bytes)\nRule one\nRule two",
    "show output: " .. string.format("%q", shown))

  rules_stub({})
  assert(invoke("command:rules", {args = {"show"}}) == "rules: no rules file at .we/rules.md")
  assert(string.find(invoke("command:rules", {args = {"status"}}),
    "file: .we/rules.md (missing)", 1, true) ~= nil, "missing file must be reported")

  rules_stub({file = "x", read_error = "fs.read: permission denied: read .we/rules.md"})
  assert(invoke("command:rules", {args = {"show"}}) == "rules: cannot read .we/rules.md")
  assert(string.find(invoke("command:rules", {args = {"status"}}),
    "file: .we/rules.md (unavailable)", 1, true) ~= nil, "read error must be unavailable")

  rules_stub({file = "x"})
  we.fs = nil
  assert(invoke("command:rules", {args = {"show"}}) == "rules: cannot read .we/rules.md")
  assert(string.find(invoke("command:rules", {args = {"status"}}),
    "(unavailable)", 1, true) ~= nil, "missing we.fs must be unavailable")

  rules_stub({file = "x", settings = {enabled = false, max_bytes = 512, header = "Custom:"}})
  local disabled = invoke("command:rules", {args = {"status"}})
  assert(string.find(disabled, "rules: enabled=false max_bytes=512", 1, true) == 1,
    "disabled status: " .. disabled)
  assert(string.find(disabled, "header: Custom:", 1, true) ~= nil, "custom header missing")

  rules_stub({file = "  \r\n"})
  assert(invoke("command:rules", {args = {"show"}}) == "rules: .we/rules.md is empty")
  assert(string.find(invoke("command:rules", {args = {"status"}}),
    "(present, 4 bytes)", 1, true) ~= nil, "status must report the raw file size")

  rules_stub({file = ""})
  assert(invoke("command:rules", {args = {"show"}}) == "rules: .we/rules.md is empty")
  assert(string.find(invoke("command:rules", {args = {"status"}}),
    "(present, empty)", 1, true) ~= nil, "empty file status missing")

  local big = "A" .. string.char(0, 1) .. "B\r\n" .. string.rep("x", 2400)
  rules_stub({file = big})
  shown = invoke("command:rules", {args = {"show"}})
  local first_line, rest = string.match(shown, "^([^\n]*)\n(.*)$")
  assert(first_line == "rules: .we/rules.md (" .. #big .. " bytes)",
    "show header: " .. tostring(first_line))
  assert(rest == "AB\n" .. string.rep("x", 1997) .. TRUNCATED,
    "unexpected show preview: " .. string.format("%q", tostring(rest)))
  assert(char_count(rest) == 2000 + #TRUNCATED, "show preview must cap at 2000 characters")

  local cyr = string.rep("Я", 2100)
  rules_stub({file = cyr})
  shown = invoke("command:rules", {args = {"show"}})
  local text = string.match(shown, "^[^\n]*\n(.*)$")
  assert(is_valid_utf8(text), "show preview broke UTF-8")
  assert(text == string.rep("Я", 2000) .. TRUNCATED, "show preview must cut 2000 characters")

  rules_stub({file = "Rule"})
  expect_error(function()
    invoke("command:rules", {args = {"bogus"}})
  end, "unknown action")
  assert(invoke("command:other", {}) == "rules: unknown invocation command:other")
end

---Test_Limits_AppendAndHeader verifies max_bytes validation and the 30000-byte cap.
function Test_Limits_AppendAndHeader()
  assert(#DEFAULT_HEADER <= 200, "default header must fit 200 characters")

  local header = string.rep("H", 200)
  rules_stub({file = string.rep("a", 40000), settings = {max_bytes = 30000, header = header}})
  local result = request_append("context", {step = 0})
  assert_only_append(result)
  assert(#result.append <= 30000, "append exceeds 30000 bytes: " .. #result.append)
  assert(string.sub(result.append, 1, #header + 2) == header .. "\n\n", "header prefix mismatch")
  assert(string.find(result.append, TRUNCATED, 1, true) ~= nil, "missing truncation marker")
  local rules = string.sub(result.append, #header + 3)
  assert(#rules <= 30000 - #header - 2, "rules exceed the remaining append budget")

  local cyr_header = string.rep("Я", 200)
  rules_stub({file = string.rep("b", 40000), settings = {max_bytes = 30000, header = cyr_header}})
  result = request_append("context", {step = 0})
  assert_only_append(result)
  assert(#result.append <= 30000, "multibyte header append exceeds 30000 bytes")
  assert(string.sub(result.append, 1, #cyr_header + 2) == cyr_header .. "\n\n",
    "multibyte header prefix mismatch")
  assert(is_valid_utf8(result.append), "multibyte header append is not valid UTF-8")

  rules_stub({file = string.rep("c", 40000), settings = {max_bytes = 30000}})
  result = request_append("context", {step = 0})
  assert_only_append(result)
  assert(#result.append <= 30000, "default header append exceeds 30000 bytes")

  local prefix = DEFAULT_HEADER .. "\n\n"
  local bad_values = {100, 30001, 500.5, "16000", true}
  for index = 1, #bad_values do
    rules_stub({file = string.rep("d", 17000), settings = {max_bytes = bad_values[index]}})
    result = request_append("context", {step = 0})
    assert_only_append(result)
    rules = string.sub(result.append, #prefix + 1)
    assert(#rules <= 16000, "bad max_bytes " .. index .. " did not fall back to 16000: " .. #rules)
    assert(string.find(rules, TRUNCATED, 1, true) ~= nil, "bad max_bytes " .. index .. " must truncate")
  end

  rules_stub({file = string.rep("e", 1000), settings = {max_bytes = 256}})
  result = request_append("context", {step = 0})
  assert_only_append(result)
  rules = string.sub(result.append, #prefix + 1)
  assert(#rules <= 256, "minimum max_bytes not honored: " .. #rules)
  assert(string.find(rules, TRUNCATED, 1, true) ~= nil, "minimum max_bytes must truncate")
end

-- EOF: "main_test.lua"
