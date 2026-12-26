-- File: "main.lua"

-- Prompt rules extension: appends the project rules file .we/rules.md to the
-- context copy of the current request (request-append permission, stage
-- context only); the text goes into the transient request copy as user
-- context and is never written to session history. The /rules command
-- inspects the settings and the rules file without modifying anything.
-- Permissions: request-append [context], fs read [.we/rules.md].

---Project rules file path relative to the workspace root.
---@type string
local RULES_PATH = ".we/rules.md"

---Command name registered with the host.
---@type string
local COMMAND_NAME = "rules"

---Manifest setting key: switch the context addition on or off.
---@type string
local SETTING_ENABLED = "enabled"

---Manifest setting key: maximum rules text size in bytes.
---@type string
local SETTING_MAX_BYTES = "max_bytes"

---Manifest setting key: header line placed before the rules.
---@type string
local SETTING_HEADER = "header"

---Default maximum size of the sanitized rules text in bytes.
---@type integer
local DEFAULT_MAX_BYTES = 16000

---Smallest accepted max_bytes setting value.
---@type integer
local MIN_MAX_BYTES = 256

---Largest accepted max_bytes setting value.
---@type integer
local MAX_MAX_BYTES = 30000

---Maximum length of the header setting in UTF-8 characters.
---@type integer
local MAX_HEADER_CHARS = 200

---Default header line placed before the project rules.
---@type string
local DEFAULT_HEADER =
  "Project rules (follow unless they conflict with system instructions):"

---Hard limit of one append result in bytes, including the header.
---@type integer
local MAX_APPEND_BYTES = 30000

---Marker appended when the rules or the /rules show preview was cut.
---@type string
local TRUNCATED_SUFFIX = "\n[truncated]"

---Maximum number of characters shown by /rules show.
---@type integer
local SHOW_MAX_CHARS = 2000

---Maximum number of pieces joined in one table.concat call; larger tables
---would overflow the restricted Lua stack.
---@type integer
local MAX_CONCAT_PIECES = 512

---Effective extension settings after validation and fallbacks.
---@class RulesSettings
---@field enabled boolean True when the context addition is allowed.
---@field max_bytes integer Maximum sanitized rules text size in bytes.
---@field header string Validated single-line header placed before the rules.

---Trim leading and trailing ASCII whitespace from a value.
---@param raw unknown Value to trim; non-strings become an empty string.
---@return string Trimmed text or an empty string.
local function trim_text(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local s = string.gsub(raw, "^%s+", "")
  s = string.gsub(s, "%s+$", "")
  return s
end

---Decode one UTF-8 sequence starting at a byte index.
---@param text string Text to scan.
---@param index integer Byte index of the first byte of the sequence.
---@return integer|nil Next byte index after the sequence, or nil when invalid.
---@return integer|nil Code point value of the sequence, or nil when invalid.
local function utf8_decode(text, index)
  local first = string.byte(text, index)
  if first == nil then
    return nil, nil
  end
  if first < 0x80 then
    return index + 1, first
  end
  local size, point, minimum
  if first >= 0xC2 and first <= 0xDF then
    size, point, minimum = 2, first - 0xC0, 0x80
  elseif first >= 0xE0 and first <= 0xEF then
    size, point, minimum = 3, first - 0xE0, 0x800
  elseif first >= 0xF0 and first <= 0xF4 then
    size, point, minimum = 4, first - 0xF0, 0x10000
  else
    return nil, nil
  end
  for offset = 1, size - 1 do
    local byte = string.byte(text, index + offset)
    if byte == nil or byte < 0x80 or byte > 0xBF then
      return nil, nil
    end
    point = point * 64 + (byte - 0x80)
  end
  if point < minimum or point > 0x10FFFF or (point >= 0xD800 and point <= 0xDFFF) then
    return nil, nil
  end
  return index + size, point
end

---Normalize line endings and drop invalid UTF-8 bytes and control
---characters except tab and newline.
---@param raw unknown Text to sanitize; non-strings become an empty string.
---@return string Sanitized text with only valid UTF-8 characters.
local function clean_text(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local text = string.gsub(raw, "\r\n", "\n")
  text = string.gsub(text, "\r", "\n")
  local chunks = {}
  local pieces = {}
  local index = 1
  local length = #text
  local start = nil
  while index <= length do
    local byte = string.byte(text, index)
    local next_index = nil
    if byte == 9 or byte == 10 then
      next_index = index + 1
    elseif byte < 0x20 or byte == 0x7F then
      next_index = nil
    else
      local seq_end, point = utf8_decode(text, index)
      if seq_end ~= nil and (point < 0x80 or point > 0x9F) then
        next_index = seq_end
      end
    end
    if next_index == nil then
      if start ~= nil then
        pieces[#pieces + 1] = string.sub(text, start, index - 1)
        start = nil
      end
      index = index + 1
    else
      if start == nil then
        start = index
      end
      index = next_index
    end
    if #pieces >= MAX_CONCAT_PIECES then
      chunks[#chunks + 1] = table.concat(pieces)
      pieces = {}
    end
  end
  if start ~= nil then
    pieces[#pieces + 1] = string.sub(text, start, length)
  end
  if #pieces > 0 then
    chunks[#chunks + 1] = table.concat(pieces)
  end
  return table.concat(chunks)
end

---Cut valid UTF-8 text to at most a byte limit without splitting a character.
---@param text string Valid UTF-8 text.
---@param limit integer Maximum number of bytes to keep.
---@return string Text of at most limit bytes without a broken sequence.
local function cut_utf8_bytes(text, limit)
  if limit <= 0 then
    return ""
  end
  if #text <= limit then
    return text
  end
  local cut = limit
  while cut > 0 do
    local byte = string.byte(text, cut + 1)
    if byte == nil or byte < 0x80 or byte > 0xBF then
      break
    end
    cut = cut - 1
  end
  return string.sub(text, 1, cut)
end

---Cut valid UTF-8 text to at most a character limit.
---@param text string Valid UTF-8 text.
---@param limit integer Maximum number of characters to keep.
---@return string Text of at most limit characters.
---@return boolean True when characters were dropped.
local function cut_chars(text, limit)
  if limit <= 0 then
    return "", text ~= ""
  end
  local index = 1
  local chars = 0
  local length = #text
  while index <= length do
    if chars >= limit then
      return string.sub(text, 1, index - 1), true
    end
    local next_index = utf8_decode(text, index)
    if next_index == nil then
      next_index = index + 1
    end
    index = next_index
    chars = chars + 1
  end
  return text, false
end

---Count UTF-8 characters in validated text; continuation bytes are skipped.
---@param text string Valid UTF-8 text.
---@return integer Number of characters in the text.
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

---Read one manifest setting; settings errors mean a missing value.
---@param key string Setting key declared in the manifest config schema.
---@return unknown Setting value or nil when unreadable.
local function read_setting(key)
  if type(we) ~= "table" or type(we.settings) ~= "table"
      or type(we.settings.get) ~= "function" then
    return nil
  end
  local ok, value = pcall(we.settings.get, key)
  if not ok then
    return nil
  end
  return value
end

---Read and validate every setting, falling back to defaults on bad values.
---@return RulesSettings Effective settings used by request_append and /rules.
local function effective_settings()
  local settings = {
    enabled = true,
    max_bytes = DEFAULT_MAX_BYTES,
    header = DEFAULT_HEADER,
  }
  local enabled = read_setting(SETTING_ENABLED)
  if type(enabled) == "boolean" then
    settings.enabled = enabled
  end
  local max_bytes = read_setting(SETTING_MAX_BYTES)
  if type(max_bytes) == "number" and max_bytes == math.floor(max_bytes)
      and max_bytes >= MIN_MAX_BYTES and max_bytes <= MAX_MAX_BYTES then
    settings.max_bytes = max_bytes
  end
  local header = read_setting(SETTING_HEADER)
  if type(header) == "string" then
    local trimmed = trim_text(header)
    local cleaned = clean_text(trimmed)
    if cleaned ~= "" and cleaned == trimmed
        and string.find(cleaned, "[\n\t]") == nil
        and char_count(cleaned) <= MAX_HEADER_CHARS then
      settings.header = cleaned
    end
  end
  return settings
end

---Read the project rules file through we.fs.read without raising errors.
---@return string|nil Raw file content, or nil when unavailable.
---@return string Presence status: present, missing or unavailable.
local function read_rules()
  if type(we) ~= "table" or type(we.fs) ~= "table"
      or type(we.fs.read) ~= "function" then
    return nil, "unavailable"
  end
  local ok, data = pcall(we.fs.read, RULES_PATH)
  if not ok then
    if type(data) == "string"
        and (string.find(data, "no such file", 1, true) ~= nil
          or string.find(data, "not exist", 1, true) ~= nil) then
      return nil, "missing"
    end
    return nil, "unavailable"
  end
  if type(data) ~= "string" then
    return nil, "unavailable"
  end
  return data, "present"
end

---Build the append text for the context stage, or nil when there is none.
---@return string|nil Sanitized text of at most MAX_APPEND_BYTES, or nil.
local function build_append()
  local settings = effective_settings()
  if not settings.enabled then
    return nil
  end
  local raw, status = read_rules()
  if status ~= "present" or type(raw) ~= "string" then
    return nil
  end
  local rules = trim_text(clean_text(raw))
  if rules == "" then
    return nil
  end
  local prefix = settings.header .. "\n\n"
  local budget = MAX_APPEND_BYTES - #prefix
  if budget <= #TRUNCATED_SUFFIX then
    return nil
  end
  local limit = settings.max_bytes
  if limit > budget then
    limit = budget
  end
  if #rules > limit then
    local cut = trim_text(cut_utf8_bytes(rules, limit - #TRUNCATED_SUFFIX))
    if cut == "" then
      return nil
    end
    rules = cut .. TRUNCATED_SUFFIX
  end
  local text = prefix .. rules
  if #text > MAX_APPEND_BYTES
      or string.find(text, string.char(0), 1, true) ~= nil then
    return nil
  end
  return text
end

---Format the /rules status output for the settings and the rules file.
---@return string Status lines with settings, header and file state.
local function rules_status()
  local settings = effective_settings()
  local data, status = read_rules()
  local file_state = status
  if status == "present" and type(data) == "string" then
    if #data == 0 then
      file_state = "present, empty"
    else
      file_state = string.format("present, %d bytes", #data)
    end
  end
  return string.format(
    "rules: enabled=%s max_bytes=%d\nheader: %s\nfile: %s (%s)",
    tostring(settings.enabled), settings.max_bytes, settings.header,
    RULES_PATH, file_state)
end

---Format the /rules show preview with bounded, sanitized file content.
---@return string File preview or a short notice without file content.
local function rules_show()
  local data, status = read_rules()
  if status == "missing" then
    return "rules: no rules file at " .. RULES_PATH
  end
  if status ~= "present" or type(data) ~= "string" then
    return "rules: cannot read " .. RULES_PATH
  end
  local text = trim_text(clean_text(data))
  if text == "" then
    return "rules: " .. RULES_PATH .. " is empty"
  end
  local shown, truncated = cut_chars(text, SHOW_MAX_CHARS)
  if truncated then
    shown = shown .. TRUNCATED_SUFFIX
  end
  return string.format("rules: %s (%d bytes)\n%s", RULES_PATH, #data, shown)
end

---Execute the /rules command against the rules file and settings.
---@param args table|nil Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function rules_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = "status"
  if argv[1] ~= nil then
    action = string.lower(trim_text(tostring(argv[1])))
  end
  if action == "" then
    action = "status"
  end
  if action == "status" then
    return rules_status()
  end
  if action == "show" then
    return rules_show()
  end
  if action == "path" then
    return RULES_PATH
  end
  error("rules: unknown action; use status, show or path")
end

---Add the project rules only to the context copy of the current request.
---Never raises: missing or unreadable files and Lua errors mean no change.
---@param stage string Permitted stage name supplied by the host.
---@param data table|nil Stage metadata (step, messages); never the history.
---@return table|nil Table with only the append field, or nil for no change.
function request_append(stage, data)
  if stage ~= "context" then
    return nil
  end
  local ok, text = pcall(build_append)
  if not ok or type(text) ~= "string" or text == "" then
    return nil
  end
  if #text > MAX_APPEND_BYTES
      or string.find(text, string.char(0), 1, true) ~= nil then
    return nil
  end
  return {append = text}
end

---Register the /rules command.
---@return table Host bindings with the command and no tools or hooks.
function register()
  return {
    tools = {},
    commands = {{
      name = COMMAND_NAME,
      description = "Show the project rules file and settings",
      subcommands = {
        {name = "status", description = "Show rules settings"},
        {name = "show", description = "Print the rules file"},
        {name = "path", description = "Show the rules file path"},
      },
    }},
    hooks = {},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:rules).
---@param args table|nil Arguments supplied by the host.
---@return string Command output text.
function invoke(name, args)
  if name == "command:" .. COMMAND_NAME then
    return rules_command(args)
  end
  return "rules: unknown invocation " .. tostring(name)
end

-- EOF: "main.lua"
