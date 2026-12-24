-- File: "main.lua"

-- Session handoff extension: /handoff summarizes the current session through
-- we.model.complete and writes handoff.md for the next session.
-- Permissions: model true, fs write handoff.md.

---Handoff file path relative to the workspace root.
---@type string
local HANDOFF_FILE = "handoff.md"

---Default number of recent session messages sent to the model.
---@type integer
local DEFAULT_MAX_MESSAGES = 40

---Smallest accepted value of the max_messages setting.
---@type integer
local MIN_MAX_MESSAGES = 1

---Largest accepted value of the max_messages setting.
---@type integer
local MAX_MAX_MESSAGES = 200

---Maximum characters accepted in the user note of /handoff.
---@type integer
local MAX_NOTE_CHARS = 500

---Maximum characters kept from one session message.
---@type integer
local MAX_MESSAGE_CHARS = 4000

---Maximum characters of the transcript sent to the model in one request.
---@type integer
local MAX_TRANSCRIPT_CHARS = 40000

---Maximum characters accepted in one model summary.
---@type integer
local MAX_SUMMARY_CHARS = 8000

---Maximum output tokens requested from the model.
---@type integer
local MAX_SUMMARY_TOKENS = 1500

---Maximum size in bytes of the written handoff.md (1 MiB, the host fs.write limit).
---@type integer
local MAX_FILE_BYTES = 1024 * 1024

---Maximum characters of a host error excerpt shown to the user.
---@type integer
local MAX_ERROR_CHARS = 200

---Minimum length of a credential-shaped match replaced by redact().
---@type integer
local MIN_SECRET_CHARS = 16

---Patterns of credential shapes replaced in the transcript, the document and errors.
---Each pattern matches from a credential prefix to the end of the token; redact()
---checks the preceding character itself because the gopher-lua pattern matcher
---has no frontier operator.
---@type string[]
local CREDENTIAL_PATTERNS = {
  "Bearer%s+[%w%._%-]+",
  "sk%-[%w_%-]+",
  "gh[pousr]_[%w]+",
  "github_pat_[%w_]+",
  "AKIA[%w]+",
  "AIza[%w_%-]+",
  "xox[abprs]%-[%w%-]+",
  "eyJ[%w_%-]+%.[%w_%-]+%.[%w_%-]+",
}

---System instruction sent to the model with the summary request.
---@type string
local SYSTEM_PROMPT = "You write a short handoff note that lets the next agent session "
  .. "continue the work without reading the whole transcript. "
  .. "Use plain text with these Markdown sections: What was done, Decisions, "
  .. "Open questions, Next steps. "
  .. "Name the files, commands, tests and issues that matter; do not invent facts "
  .. "that are missing from the transcript. "
  .. "Never repeat secrets, API keys, tokens or passwords. "
  .. "Reply in the language of the conversation and stay under "
  .. tostring(MAX_SUMMARY_CHARS) .. " characters."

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

---Count UTF-8 characters in text; continuation bytes are not counted.
---@param text string Text to measure.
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

---Cut text to at most limit UTF-8 characters without splitting a character.
---@param text string Text to cut.
---@param limit integer Maximum number of characters to keep.
---@return string Text with at most limit characters.
local function cut_chars(text, limit)
  if char_count(text) <= limit then
    return text
  end
  local count = 0
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 0x80 or byte > 0xBF then
      count = count + 1
      if count > limit then
        return string.sub(text, 1, index - 1)
      end
    end
  end
  return text
end

---Return a redaction marker for a credential-shaped match, or the match itself.
---@param match string Candidate match starting at a credential prefix.
---@return string Redaction marker for long matches, otherwise the original match.
local function secret_marker(match)
  if #match >= MIN_SECRET_CHARS then
    return "[redacted]"
  end
  return match
end

---Replace credential-looking substrings with a redaction marker.
---@param text string Text to clean.
---@return string Text without credential shapes.
local function redact(text)
  local out = text
  for index = 1, #CREDENTIAL_PATTERNS do
    local pattern = CREDENTIAL_PATTERNS[index]
    out = string.gsub(out, "^(" .. pattern .. ")", function(match)
      return secret_marker(match)
    end)
    out = string.gsub(out, "([^%w_])(" .. pattern .. ")", function(prefix, match)
      return prefix .. secret_marker(match)
    end)
  end
  return out
end

---Shorten and clean a host error value before showing it to the user.
---@param raw unknown Error value raised by the host or by the runtime.
---@return string Single-line excerpt without credentials.
local function error_excerpt(raw)
  local text = string.gsub(tostring(raw), "%c", " ")
  text = string.gsub(text, "[%w_/%.%-]+%.lua:%d+: ", "")
  text = trim_text(redact(text))
  if text == "" then
    return "unknown error"
  end
  return cut_chars(text, MAX_ERROR_CHARS)
end

---Format unix milliseconds as an ISO-8601 UTC timestamp.
---@param ms integer Unix time in milliseconds.
---@return string Timestamp like "2026-12-23T12:00:00Z".
local function iso_utc(ms)
  local seconds = math.floor(ms / 1000)
  local days = math.floor(seconds / 86400)
  local rest = seconds - days * 86400
  local hour = math.floor(rest / 3600)
  rest = rest - hour * 3600
  local minute = math.floor(rest / 60)
  local second = rest - minute * 60
  local shifted = days + 719468
  local era = math.floor(shifted / 146097)
  local doe = shifted - era * 146097
  local yoe = math.floor((doe - math.floor(doe / 1460) + math.floor(doe / 36524) - math.floor(doe / 146096)) / 365)
  local year = yoe + era * 400
  local doy = doe - (365 * yoe + math.floor(yoe / 4) - math.floor(yoe / 100))
  local mp = math.floor((5 * doy + 2) / 153)
  local day = doy - math.floor((153 * mp + 2) / 5) + 1
  local month = mp + 3
  if mp >= 10 then
    month = mp - 9
    year = year + 1
  end
  return string.format("%04d-%02d-%02dT%02d:%02d:%02dZ", year, month, day, hour, minute, second)
end

---Read the current unix time in milliseconds from the host clock.
---@return integer Unix time in milliseconds, or 0 without we.time.
local function now_ms()
  if type(we.time) == "table" and type(we.time.unix_ms) == "function" then
    local ok, value = pcall(we.time.unix_ms)
    if ok and type(value) == "number" then
      return math.floor(value)
    end
  end
  return 0
end

---Sanitize a tool name used in a transcript marker.
---@param raw unknown Tool name from a tool_use content block.
---@return string Name limited to 64 safe characters or "unknown".
local function safe_tool_name(raw)
  local name = string.gsub(tostring(raw or ""), "[^%w_%.%-]", "")
  if name == "" then
    return "unknown"
  end
  return string.sub(name, 1, 64)
end

---Extract plain text from a message content value.
---@param content unknown String or array of content blocks.
---@return string Text of the message; non-text blocks become short markers.
local function message_text(content)
  if type(content) == "string" then
    return trim_text(content)
  end
  if type(content) ~= "table" then
    return ""
  end
  local parts = {}
  for index = 1, #content do
    local block = content[index]
    if type(block) == "table" then
      local kind = block.type
      if kind == "text" and type(block.text) == "string" then
        local text = trim_text(block.text)
        if text ~= "" then
          parts[#parts + 1] = text
        end
      elseif kind == "tool_use" then
        parts[#parts + 1] = "[tool: " .. safe_tool_name(block.name) .. "]"
      elseif kind == "tool_result" then
        parts[#parts + 1] = "[tool result]"
      elseif kind == "image" then
        parts[#parts + 1] = "[image]"
      end
    end
  end
  return trim_text(table.concat(parts, "\n"))
end

---Read the max_messages setting, clamped to the allowed range.
---@return integer Number of recent session messages to send to the model.
local function max_messages()
  local value = DEFAULT_MAX_MESSAGES
  if type(we.settings) == "table" and type(we.settings.get) == "function" then
    local ok, got = pcall(we.settings.get, "max_messages")
    if ok and type(got) == "number" then
      value = math.floor(got)
    end
  end
  if value < MIN_MAX_MESSAGES then
    return MIN_MAX_MESSAGES
  end
  if value > MAX_MAX_MESSAGES then
    return MAX_MAX_MESSAGES
  end
  return value
end

---Validate the optional user note; invalid input raises a Lua error.
---@param raw unknown Note text assembled from the command arguments.
---@return string Trimmed note or an empty string.
local function validate_note(raw)
  local note = trim_text(raw)
  if note == "" then
    return ""
  end
  if string.find(note, "%c") then
    error("handoff: note contains control characters")
  end
  if char_count(note) > MAX_NOTE_CHARS then
    error(string.format("handoff: note exceeds %d characters", MAX_NOTE_CHARS))
  end
  return note
end

---Collect the note text from the command arguments.
---@param args table|nil Command payload with an args string[] from the host.
---@return string Validated note or an empty string.
local function note_from_args(args)
  if type(args) ~= "table" or type(args.args) ~= "table" then
    return ""
  end
  local words = {}
  for index = 1, #args.args do
    words[#words + 1] = tostring(args.args[index])
  end
  return validate_note(table.concat(words, " "))
end

---Read the current session messages through the host capability.
---@return unknown[] Session messages in chronological order.
local function session_messages()
  if type(we.session) ~= "table" or type(we.session.messages) ~= "function" then
    error("handoff: session.messages is unavailable")
  end
  local ok, raw = pcall(we.session.messages)
  if not ok then
    error("handoff: session.messages failed: " .. error_excerpt(raw))
  end
  if type(raw) ~= "table" then
    return {}
  end
  return raw
end

---Select the textual messages of a session for the summary request.
---@param raw unknown[] Session messages returned by session.messages.
---@param limit integer Maximum number of recent messages to keep.
---@return table[] Entries with role and text, oldest first.
---@return integer Number of textual messages in the whole session.
local function collect_entries(raw, limit)
  local entries = {}
  local total = 0
  if type(raw) ~= "table" then
    return entries, total
  end
  for index = 1, #raw do
    local message = raw[index]
    if type(message) == "table" and (message.role == "user" or message.role == "assistant") then
      local text = message_text(message.content)
      if text ~= "" then
        total = total + 1
        entries[#entries + 1] = {role = message.role, text = cut_chars(text, MAX_MESSAGE_CHARS)}
      end
    end
  end
  local first = 1
  if #entries > limit then
    first = #entries - limit + 1
  end
  local kept = {}
  for index = first, #entries do
    kept[#kept + 1] = entries[index]
  end
  return kept, total
end

---Render the transcript sent to the model within the prompt budget.
---@param entries table[] Entries from collect_entries, oldest first.
---@return string Transcript text with "role: text" blocks.
---@return integer Number of messages included in the transcript.
local function transcript_text(entries)
  local chosen = {}
  local used = 0
  local size = 0
  for index = #entries, 1, -1 do
    local entry = entries[index]
    local block = entry.role .. ": " .. redact(entry.text)
    local cost = char_count(block) + 2
    if used > 0 and size + cost > MAX_TRANSCRIPT_CHARS then
      break
    end
    chosen[#chosen + 1] = block
    used = used + 1
    size = size + cost
  end
  local lines = {}
  for index = #chosen, 1, -1 do
    lines[#lines + 1] = chosen[index]
  end
  return table.concat(lines, "\n\n"), used
end

---Build the user prompt of the summary request.
---@param transcript string Transcript text produced by transcript_text.
---@param note string Validated user note or an empty string.
---@return string Prompt text for the model.
local function build_prompt(transcript, note)
  local parts = {"Session transcript, oldest first:", transcript}
  if note ~= "" then
    parts[#parts + 1] = ""
    parts[#parts + 1] = "Note from the user for the next session: " .. redact(note)
  end
  parts[#parts + 1] = ""
  parts[#parts + 1] = "Write the handoff note with the sections: What was done, Decisions, "
    .. "Open questions, Next steps."
  return table.concat(parts, "\n")
end

---Ask the model for the session summary.
---@param transcript string Transcript text produced by transcript_text.
---@param note string Validated user note or an empty string.
---@return string Summary text without credential shapes.
---@return string Model reference reported by the host or an empty string.
local function complete_summary(transcript, note)
  if type(we.model) ~= "table" or type(we.model.complete) ~= "function" then
    error("handoff: model.complete is unavailable")
  end
  local messages = {{role = "user", content = build_prompt(transcript, note)}}
  local opts = {system = SYSTEM_PROMPT, max_tokens = MAX_SUMMARY_TOKENS}
  local ok, result = pcall(we.model.complete, messages, opts)
  if not ok then
    error("handoff: model.complete failed: " .. error_excerpt(result))
  end
  if type(result) ~= "table" then
    error("handoff: model.complete returned no result")
  end
  local summary = trim_text(result.text)
  if summary == "" then
    error("handoff: model.complete returned an empty summary")
  end
  if char_count(summary) > MAX_SUMMARY_CHARS then
    error(string.format("handoff: summary exceeds %d characters", MAX_SUMMARY_CHARS))
  end
  local model_ref = ""
  if type(result.model) == "string" then
    model_ref = trim_text(cut_chars(redact(result.model), 120))
  end
  return redact(summary), model_ref
end

---Render the handoff.md document for the next session.
---@param summary string Summary text returned by the model.
---@param note string Validated and cleaned user note or an empty string.
---@param stamp_ms integer Generation time in unix milliseconds.
---@param kept integer Number of messages included in the summary request.
---@param total integer Number of textual messages in the session.
---@param model_ref string Model reference or an empty string.
---@return string Complete handoff document.
local function render_document(summary, note, stamp_ms, kept, total, model_ref)
  local lines = {
    "# Session handoff",
    "",
    "- generated: " .. iso_utc(stamp_ms),
    "- generated_ms: " .. tostring(math.floor(stamp_ms)),
    "- messages: " .. string.format("%d of %d", kept, total),
  }
  if model_ref ~= "" then
    lines[#lines + 1] = "- model: " .. model_ref
  end
  if note ~= "" then
    lines[#lines + 1] = ""
    lines[#lines + 1] = "## Note from the user"
    lines[#lines + 1] = ""
    lines[#lines + 1] = note
  end
  lines[#lines + 1] = ""
  lines[#lines + 1] = "## Summary"
  lines[#lines + 1] = ""
  lines[#lines + 1] = summary
  lines[#lines + 1] = ""
  lines[#lines + 1] = "Start the next session by reading this file, then confirm the plan with the user."
  return table.concat(lines, "\n") .. "\n"
end

---Write handoff.md through the host filesystem capability.
---@param content string Complete document to store.
local function write_file(content)
  if type(we.fs) ~= "table" or type(we.fs.write) ~= "function" then
    error("handoff: fs.write is unavailable")
  end
  local ok, result = pcall(we.fs.write, HANDOFF_FILE, content)
  if not ok then
    error("handoff: fs.write failed: " .. error_excerpt(result))
  end
  if result == false then
    error("handoff: fs.write failed: host rejected the write")
  end
end

---Run the /handoff command: summarize the session and write handoff.md.
---@param args table|nil Command payload with an args string[] from the host.
---@return string Status line shown to the user.
local function handoff_command(args)
  local note = note_from_args(args)
  local raw = session_messages()
  local entries, total = collect_entries(raw, max_messages())
  if #entries == 0 then
    error("handoff: session has no user or assistant text messages yet")
  end
  local transcript, kept = transcript_text(entries)
  local summary, model_ref = complete_summary(transcript, note)
  local content = render_document(summary, redact(note), now_ms(), kept, total, model_ref)
  if #content > MAX_FILE_BYTES then
    error(string.format("handoff: document exceeds %d bytes", MAX_FILE_BYTES))
  end
  write_file(content)
  return string.format("Handoff written to %s: %d of %d messages, %d bytes.",
    HANDOFF_FILE, kept, total, #content)
end

---Register the handoff command with the host.
---@return table Registration with the handoff command.
function register()
  return {
    commands = {{
      name = "handoff",
      description = "Summarize the session into handoff.md for the next session: [note]",
    }},
  }
end

---Dispatch host invocations to the command handler.
---@param name string Invocation name; "command:handoff" is handled here.
---@param args table|nil Arguments supplied by the host.
---@return string Command output or an unknown-invocation notice.
function invoke(name, args)
  if name == "command:handoff" then
    return handoff_command(args)
  end
  return "handoff: unknown invocation " .. tostring(name)
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
