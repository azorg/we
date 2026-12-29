-- File: "main.lua"

---Fallback settings, matching the manifest. Only explicit booleans enable opt-in behavior.
---@type table<string, string|number|boolean>
local DEFAULTS = {
  language = "ru", model = "base", max_seconds = 240,
  read_enabled = false, tts_engine = "espeak", player = "paplay", read_language = "auto",
  model_path = "", vad_model_path = "", piper_command = "", piper_model = "", piper_sha256 = "", audio_backend = "auto",
  input_device = "default", output_device = "", voice = "",
  dictation_shortcut = "alt+v", cancel_shortcut = "alt+x", read_shortcut = "alt+r",
}

---Ordered enum choices, also used by the settings wizard.
---@type table<string, string[]>
local CHOICES = {
  language = {"ru", "en"}, model = {"base", "small"}, tts_engine = {"espeak", "piper"},
  player = {"paplay", "aplay", "pw-play"}, read_language = {"auto", "ru", "en"},
  audio_backend = {"auto", "pulse", "alsa"},
}

---Protocol and UI limits. The host caps a whole task, not just capture.
---@type table<string, number>
local LIMITS = {
  poll_ms = 100, stop_ticks = 20, write_ticks = 10, task_ms = 300000, stt_extra_ms = 120000,
  min_seconds = 5, max_seconds = 240, frame = 65536, write = 16384, text = 12288,
  markdown = 262144, blocks = 32, preview = 60, bar = 10, min_db = -60, doctor = 2000,
}

---Executable basename matched by the manifest's exact exec grant.
---@type string
local HELPER = "we-voice-helper"

---Output-format instructions from the voice-v1 profile, without Markdown fences.
---@type table<string, string>
local INSTRUCTION = {
  ru = [=[Включено озвучивание. Только для финального ответа используй voice-v1.
Отвечай на языке пользователя. Каждый маркер ставь на отдельной строке без отступа.
Начни с <!-- voice-v1:say -->, затем короткий связный ответ обычными словами,
затем <!-- voice-v1:end -->. Диктор читает только содержимое say. Оно также видно.
Произнеси вывод, существенные ограничения, риски и вопросы к пользователю.
Все подробности оставляй вне say как обычный Markdown, без обёрток.
Сразу после строки end с аннотацией диаграммы открой блок ```mermaid,
закрой его строкой ``` и дай подпись под ним. Никогда не помещай Mermaid в say.
Дай каждому объекту уникальный номер: Д-1 для диаграммы,
С-1 для схемы, Ф-1 для формулы, Т-1 для таблицы, К-1 для кода, П-1 для подробностей.
Повтори номер в подписи или заголовке. В предшествующем say назови каждый
объект по типу и номеру, кратко объясни смысл и что можно увидеть на экране.
Например: «На схеме С-1 показано, где сохраняется запись». Не выдумывай объектов.
Код, пути, URL, логи, формулы, Markdown и длинные перечисления — только на экране.
Не помещай в речь секреты, скрытые рассуждения, служебные данные или SSML.
Не повторяй один текст дважды. Блоки можно чередовать, но не вкладывать.
Текст вне say виден, но не произносится. Не добавляй лишних подробностей.
Если требуется несовместимый точный формат, верни его без маркеров и озвучивания.]=],
  en = [=[Spoken playback is on. Use voice-v1 for the final answer only.
Answer in the user's language. Put each marker on a line of its own, unindented.
Start with <!-- voice-v1:say -->, a concise plain-language answer, then
<!-- voice-v1:end -->. Only say content is spoken. It is also visible.
Speak the conclusion, material limitations, risks and questions for the user.
Keep details outside say as ordinary Markdown without wrappers. Immediately after
the end marker for a diagram introduction, open a ```mermaid fence. Close it with
``` and add a caption below. Never put Mermaid inside say. Use a unique ID:
D-1 for a diagram, S-1 for a schematic, F-1 for a formula, T-1 for a table,
C-1 for code, P-1 for details. Repeat the ID in a caption or heading. In say refer to
each item by type and ID, explain its point and what to look for on screen.
Example: “Diagram D-1 shows how the client reconnects.” Do not invent references.
Keep code, paths, URLs, logs, formulas, Markdown and long lists on screen only.
Do not speak secrets, hidden reasoning, service data or SSML. Do not duplicate text.
Do not nest blocks. Everything outside say is visible but silent. When an incompatible exact format is
required, return it unchanged without markers or speech.]=],
}

---Call an optional bridge without exposing raw host errors in the UI.
---@param api table|nil API namespace.
---@param method string API method name.
---@param ... unknown Method arguments.
---@return boolean Whether the method returned normally.
---@return unknown First API value.
---@return unknown Second API value, often a structured error.
local function call(api, method, ...)
  if type(api) == "table" and type(api[method]) == "function" then
    return pcall(api[method], ...)
  end
  return false
end

---Bound a diagnostic to a machine-readable code, never an exception or raw output.
---@param value unknown Code or structured error.
---@param fallback string Safe fallback code.
---@return string Diagnostic code.
local function code(value, fallback)
  if type(value) == "table" then value = value.code end
  if type(value) == "string" and #value <= 48 and value:match("^[a-z][a-z0-9_%-]*$") then
    return value
  end
  return fallback
end

---Trim ASCII whitespace from a string.
---@param text string Input string.
---@return string Trimmed string.
local function trim(text)
  return (text:gsub("^%s+", ""):gsub("%s+$", ""))
end

---Decode a single UTF-8 scalar, rejecting overlongs, surrogates, and out-of-range values.
---@param text string Byte string.
---@param index integer Offset of the first byte.
---@return integer|nil Decoded scalar.
---@return integer|nil Offset after the scalar.
local function scalar(text, index)
  local first = text:byte(index)
  if first < 128 then return first, index + 1 end
  local count, value, minimum
  if first >= 194 and first <= 223 then count, value, minimum = 2, first - 192, 128
  elseif first >= 224 and first <= 239 then count, value, minimum = 3, first - 224, 2048
  elseif first >= 240 and first <= 244 then count, value, minimum = 4, first - 240, 65536
  else return nil end
  for offset = 1, count - 1 do
    local byte = text:byte(index + offset)
    if not byte or byte < 128 or byte >= 192 then return nil end
    value = value * 64 + byte - 128
  end
  if value < minimum or value > 0x10ffff or (value >= 0xd800 and value <= 0xdfff) then return nil end
  return value, index + count
end

---Validate UTF-8, optionally requiring usable, control-free utterance text.
---@param text unknown Candidate string.
---@param plain boolean Require meaningful content and reject unsafe scalars.
---@return boolean Whether validation succeeds.
local function valid_text(text, plain)
  if type(text) ~= "string" or (plain and #text > LIMITS.text) then return false end
  local meaningful, index = false, 1
  while index <= #text do
    local value, next_index = scalar(text, index)
    if not value then return false end
    if plain then
      if (value < 32 and value ~= 9 and value ~= 10) or (value >= 127 and value <= 159)
          or (value >= 0x200b and value <= 0x200f) or (value >= 0x2028 and value <= 0x202e)
          or (value >= 0x2060 and value <= 0x206f) or value == 0xfeff or value == 0xfffd then return false end
      if value < 128 then
        meaningful = meaningful or text:sub(index, index):match("[a-zA-Z0-9]") ~= nil
      elseif value ~= 0xa0 and value ~= 0xab and value ~= 0xbb and value ~= 0x3000 and value ~= 0xfeff
          and not (value >= 0x2000 and value <= 0x206f) and not (value >= 0x3001 and value <= 0x303f)
          and not (value >= 0xff00 and value <= 0xff0f) and not (value >= 0xff1a and value <= 0xff20)
          and not (value >= 0xff3b and value <= 0xff40) and not (value >= 0xff5b and value <= 0xff65) then
        meaningful = true
      end
    end
    index = next_index
  end
  return not plain or meaningful
end

---Common Whisper boilerplate and non-speech labels, in canonical form.
---@type table<string, boolean>
local HALLUCINATION = {
  ["thank you"] = true, ["thanks for watching"] = true, ["thank you for watching"] = true,
  ["thank you for listening"] = true, ["please subscribe"] = true, ["subscribe to the channel"] = true,
  ["you"] = true, ["thanks"] = true, ["thank you very much"] = true,
  ["subtitle"] = true, ["subtitles"] = true, ["music"] = true, ["silence"] = true, ["applause"] = true,
  ["спасибо"] = true, ["спасибо за просмотр"] = true, ["спасибо за внимание"] = true,
  ["продолжение следует"] = true, ["подписывайтесь на канал"] = true,
  ["субтитры"] = true, ["субтитры сделал dima torzok"] = true,
  ["музыка"] = true, ["тишина"] = true, ["аплодисменты"] = true,
}

---Filter typical hallucinations after folding ASCII and Russian case and punctuation.
---@param text string Validated utterance.
---@return boolean True for typical non-speech boilerplate.
local function hallucination(text)
  local folded, index = {}, 1
  while index <= #text do
    local value, next_index = scalar(text, index)
    if value >= 0x410 and value <= 0x42f then value = value + 32 end
    if value == 0x401 then value = 0x451 end
    if value >= 0x430 and value <= 0x451 then
      folded[#folded + 1] = string.char(192 + math.floor(value / 64), 128 + value % 64)
    elseif value < 128 then
      folded[#folded + 1] = text:sub(index, index):lower():gsub("[^%w]", " ")
    elseif value >= 0x2000 and value <= 0x206f or value == 0xab or value == 0xbb or value == 0xa0 then
      folded[#folded + 1] = " "
    else
      folded[#folded + 1] = text:sub(index, next_index - 1)
    end
    index = next_index
  end
  local canonical = trim((table.concat(folded):gsub(" +", " ")))
  for phrase in pairs(HALLUCINATION) do
    local index, start = 1, phrase .. " "
    while canonical:sub(index, index + #start - 1) == start do index = index + #start end
    if canonical:sub(index) == phrase then return true end
  end
  return false
end

---Cut validated UTF-8 on a scalar boundary.
---@param text string Validated text.
---@param count integer Maximum number of scalars.
---@return string Prefix.
local function prefix(text, count)
  local index = 1
  for _ = 1, count do
    if index > #text then break end
    local _, next_index = scalar(text, index)
    index = next_index
  end
  return text:sub(1, index - 1)
end

---Block HTML tags that suspend Markdown until a blank line.
---@type string
local HTML_BLOCKS = " address article aside base basefont blockquote body caption center col colgroup dd details dialog dir div dl dt fieldset figcaption figure footer form frame frameset h1 h2 h3 h4 h5 h6 head header hr html iframe legend li link main menu menuitem nav noframes ol optgroup option p param search section summary table tbody td tfoot th thead title tr track ul "

---Recognize top-level Markdown HTML block openings, including multiline comments.
---@param line string Line with up to three leading spaces stripped.
---@return string|nil Terminator, or empty string for a blank-line terminator.
local function html_end(line)
  if line:sub(1, 4) == "<!--" then return "-->" end
  if line:sub(1, 9) == "<![CDATA[" then return "]]>" end
  if line:sub(1, 2) == "<?" then return "?>" end
  if line:match("^<!%u") then return ">" end
  local lower = line:lower()
  local tag = lower:match("^</?([a-z][a-z0-9%-]*)[%s/>]")
  if not tag then tag = lower:match("^</?([a-z][a-z0-9%-]*)$") end
  if tag == "pre" or tag == "script" or tag == "style" or tag == "textarea" then
    return "</" .. tag .. ">"
  end
  if tag and (HTML_BLOCKS:find(" " .. tag .. " ", 1, true) or line:match("^<[^>]+>%s*$")) then
    return ""
  end
end

---Parse an entire voice-v1 answer before exposing speech or changing its display.
---@param text unknown Original Markdown.
---@return string|nil Validated plain speech, with blocks joined by LF.
---@return string|nil Original bytes with only recognized marker lines removed.
local function parse_voice(text)
  if type(text) ~= "string" or #text > LIMITS.markdown or not text:find("<!-- voice-v", 1, true)
      or not valid_text(text, false) then return nil end
  local speech, display, block = {}, {}, nil
  local fence, fence_size, html, total, offset = nil, 0, nil, 0, 1
  local container = false
  while offset <= #text do
    local newline = text:find("\n", offset, true)
    local last = newline or #text + 1
    local raw = text:sub(offset, last - 1)
    local line = raw:gsub("\r$", "")
    local body = line:gsub("^ *", "")
    local indented = #line - #body >= 4 or body:sub(1, 1) == "\t"
    local run, tail
    if not indented then
      run, tail = body:match("^(```+)(.*)$")
      if not run then run, tail = body:match("^(~~~+)(.*)$") end
    end
    local container_start = not indented and (body:match("^>") or body:match("^[-+*][ \t]")
      or body:match("^%d+[.)][ \t]"))
    local marker = false
    if fence then
      if run and run:sub(1, 1) == fence and #run >= fence_size and tail:match("^[ \t]*$") then fence = nil end
    elseif html ~= nil then
      if (html == "" and trim(line) == "") or (html ~= "" and line:lower():find(html, 1, true)) then html = nil end
    elseif not block and (container_start or (container and not run)) and trim(line) ~= "" then
      -- Markdown can lazily continue a list item or blockquote without a
      -- prefix. Require a blank line before recognizing an unprefixed marker.
      container = true
    elseif line == "<!-- voice-v1:say -->" then
      if block or #speech >= LIMITS.blocks then return nil end
      block, marker = {}, true
    elseif line == "<!-- voice-v1:end -->" then
      if not block then return nil end
      local content = table.concat(block, "\n")
      if not valid_text(content, true) then return nil end
      speech[#speech + 1], block, marker = content, nil, true
      total = total + 1 -- A separating LF between consecutive blocks.
    elseif block then
      local lower = line:lower()
      if run or container_start or line:find("[`<>%*_]") or (indented and not line:match("^[ 	]*$")) then return nil end
      if lower:find("http://", 1, true) or lower:find("https://", 1, true) or line:find("](", 1, true)
          or line:find("[[", 1, true) or line:find("]]", 1, true) then return nil end
      total = total + #line + (#block > 0 and 1 or 0)
      if total > LIMITS.text then return nil end
      block[#block + 1] = line
    elseif not indented or trim(line) == "" then
      container = false
      if line:match("^<!%-%-%s*voice%-v") then return nil end
      if run and (run:sub(1, 1) == "~" or not tail:find("`", 1, true)) then
        fence, fence_size = run:sub(1, 1), #run
      else
        local ending = html_end(body)
        if ending == "" or (ending and not body:sub(2):lower():find(ending, 1, true)) then html = ending end
      end
    end
    if not marker then
      local piece = text:sub(offset, newline or #text)
      display[#display + 1] = piece:gsub("\r\n", "\n")
    end
    offset = last + 1
  end
  if block or #speech == 0 then return nil end
  return table.concat(speech, "\n"), table.concat(display)
end

---In-memory read toggle, used only when the settings write bridge is absent.
---@type boolean|nil
local read_fallback

---Validate a single setting against the manifest contract.
---@param key string Known setting name.
---@param value unknown Candidate setting.
---@return boolean Whether the setting is usable.
local function valid_setting(key, value)
  if DEFAULTS[key] == nil or type(value) ~= type(DEFAULTS[key]) then return false end
  if CHOICES[key] then
    for _, option in ipairs(CHOICES[key]) do if value == option then return true end end
    return false
  end
  if key == "max_seconds" then
    return value >= LIMITS.min_seconds and value <= LIMITS.max_seconds and value == math.floor(value)
  end
  if type(value) == "string" then
    if value:find("[%z\1-\31\127]") then return false end
    if #value > 256 then return false end
    if key == "voice" and value ~= "" and not value:match("^[A-Za-z0-9_+%-%.]+$") then return false end
    if (key == "input_device" or key == "output_device") and value:find("^%-") then return false end
    if (key == "dictation_shortcut" or key == "cancel_shortcut" or key == "read_shortcut")
        and not (value:match("^ctrl%+[a-z]$") or value:match("^alt%+[a-z]$")) then return false end
  end
  return type(value) ~= "string" or not value:find("%c")
end

---Read a setting, failing closed to the declared default on invalid data or host failure.
---@param key string Known setting name.
---@return string|number|boolean Effective setting.
local function setting(key)
  if key == "read_enabled" and read_fallback ~= nil then return read_fallback end
  local ok, value = call(we.settings, "get", key)
  if ok and valid_setting(key, value) then return value end
  return DEFAULTS[key]
end

---Get the current session and workspace from the host, when present.
---@return string|nil Session ID.
---@return string|nil Working directory.
local function scope()
  if type(ctx) == "table" then return ctx.session_id, ctx.workdir end
end

---Write a short notice without passing through exception or output text.
---@param message string UI notice.
local function notify(message)
  call(we.ui, "notify", message)
end

---Update or remove the widget above the editor.
---@param text string|nil Widget contents or nil to clear.
local function widget(text)
  if text then call(we.ui, "setWidget", "above", text)
  else call(we.ui, "clearWidget", "above") end
end

---One desired helper operation, constructed before reserving a task.
---@class VoiceRequest
---@field kind string stt, probe, or tts.
---@field speech? string Validated playback text, never used as an argument.
---@field language? string Playback language override.
---@field test? boolean Show the playback test widget.

---A live task and its in-memory protocol state.
---@class VoiceTask
---@field id string Host task ID.
---@field kind string stt, probe, or tts.
---@field max_seconds number Configured recording limit.
---@field buffer string Unconsumed stdout suffix.
---@field ready? boolean Whether the handshake arrived.
---@field started? boolean Whether start or speak was written.
---@field capture? boolean Whether capture_started was received.
---@field test? boolean Whether playback is user-requested diagnostics.
---@field recognizing? boolean Whether recognizing was received.
---@field limit_ticks? integer Polls since Lua detected an unconfirmed helper limit.
---@field terminal? boolean Whether the only terminal event arrived.
---@field outcome? string Validated STT outcome code.
---@field text? string STT candidate, not yet deliverable.
---@field speech? string Pending text to speak.
---@field pending_cmd? string Complete LF-terminated frame awaiting space.
---@field pending_action? string Wire command associated with pending_cmd.
---@field write_ticks? integer Number of write retries.
---@field quit_sent? boolean Whether the terminal handshake was attempted.
---@field finish_ticks? integer Bounded wait after a terminal event.

---Current operation, invalidated before cancellation or session changes.
---@type string
local state = "idle"

---Epoch shared by timers and the current operation.
---@type integer
local generation = 0

---Session ID of the last observed context or event.
---@type string|nil
local session_id

---Working directory of the last observed context or event.
---@type string|nil
local workdir

---Timer ID for the single scheduled poll.
---@type string|nil
local timer_id

---Current interactive process, if any.
---@type VoiceTask|nil
local job

---Cancelled process awaiting terminal status; no output from it is consumed.
---@type string|nil
local draining_id

---Operation waiting for the cancelled process to exit.
---@type VoiceRequest|nil
local waiting

---Polls since cancellation was requested.
---@type integer
local drain_ticks = 0

---Whether the cooperative quit command was accepted by the helper.
---@type boolean
local draining_quit = false

---Most recent eligible presentation ID; duplicate deliveries are ignored.
---@type string|nil
local last_turn

---Only verified STT text, held in memory until invalidation.
---@type string|nil
local pending_text

---Cancel the currently scheduled callback, if any.
local function cancel_timer()
  if timer_id then
    call(we.session and we.session.timer, "cancel", timer_id)
    timer_id = nil
  end
end

---Invalidate callbacks before cancelling a process. A same-scope task remains a start barrier.
local function invalidate()
  generation = generation + 1
  cancel_timer()
  state, pending_text, waiting = "idle", nil, nil
  if job then
    local command = job.kind == "tts" and '{"cmd":"stop"}\n' or '{"cmd":"cancel"}\n'
    draining_id, drain_ticks = job.id, 0
    job = nil
    -- Let the helper stop its children and remove private audio cooperatively.
    -- Hard cancellation is only a fallback after the drain deadline.
    local ok, wrote = call(we.task, "write", draining_id, command)
    draining_quit = false
    if not ok or not wrote then call(we.task, "cancel", draining_id) end
  end
  widget(nil)
end

---Update the operation scope without keeping stale IDs from an old host scope.
---@param id string|nil New session ID.
---@param cwd string|nil New working directory.
local function update_scope(id, cwd)
  if (session_id ~= nil and id ~= nil and id ~= session_id) or (workdir ~= nil and cwd ~= nil and cwd ~= workdir) then
    invalidate()
    draining_id, last_turn = nil, nil -- The host revokes old-scope tasks and timers.
  end
  session_id, workdir = id or session_id, cwd or workdir
end

---Return a sanitized secret bridge value, or empty if the host withholds it.
---@param key string Manifest-granted environment name.
---@return string Value passed only to the helper.
local function secret(key)
  local ok, value = call(we.secrets, "get", key)
  return ok and type(value) == "string" and not value:find("%c") and value or ""
end

---Append an optional argument only when set.
---@param args string[] Target argv.
---@param name string Flag name.
---@param value string Flag value.
local function optional(args, name, value)
  if value ~= "" then args[#args + 1], args[#args + 2] = name, value end
end

---Start a process without blocking for ready or touching the editor.
---@param request VoiceRequest Desired operation.
---@return string Short status for a command or shortcut.
local function launch(request)
  local home, max_seconds = secret("HOME"), setting("max_seconds")
  local args, timeout = {}, LIMITS.task_ms
  if request.kind == "tts" then
    args = {"tts", "--engine", setting("tts_engine"), "--lang", request.language, "--player", setting("player")}
    optional(args, "--output-device", setting("output_device"))
    optional(args, "--voice", setting("voice"))
    optional(args, "--piper-command", setting("piper_command"))
    optional(args, "--piper-model", setting("piper_model"))
    optional(args, "--piper-sha256", setting("piper_sha256"))
  else
    local model, vad = setting("model_path"), setting("vad_model_path")
    if home == "" and (model == "" or vad == "") then return "Voice: home_unavailable" end
    local cache = home:gsub("/+$", "") .. "/.cache/we-voice/"
    if model == "" then model = cache .. "ggml-" .. setting("model") .. ".bin" end
    if vad == "" then vad = cache .. "ggml-silero-v6.2.0.bin" end
    args = {"stt", "--lang", setting("language"), "--model-path", model, "--vad-model", vad,
      "--max-seconds", tostring(max_seconds), "--backend", setting("audio_backend"),
      "--input-device", setting("input_device")}
    if request.kind == "probe" then args[#args + 1] = "--probe" end
    timeout = math.min(max_seconds * 1000 + LIMITS.stt_extra_ms, LIMITS.task_ms)
  end
  args[#args + 1], args[#args + 2] = "--home", home
  optional(args, "--runtime-dir", secret("XDG_RUNTIME_DIR"))
  optional(args, "--pulse-server", secret("PULSE_SERVER"))
  local ok, id, err = call(we.exec, "start", HELPER, args, {interactive = true, timeout_ms = timeout})
  if not ok or type(id) ~= "string" or id == "" then return "Voice: " .. code(err, "start_failed") end
  job = {id = id, kind = request.kind, max_seconds = max_seconds, buffer = "", speech = request.speech, test = request.test}
  state = request.kind == "tts" and "playing" or "starting"
  local message = request.kind == "tts" and (request.test and "VOICE test" or "VOICE reading") or "VOICE starting"
  widget(message)
  return message
end

---Format the meter from helper elapsed time and RMS only.
---@param seconds number Helper elapsed seconds.
---@param db number|nil Level in dBFS, or nil for digital silence.
---@param clipping boolean Whether this frame clipped.
local function meter(seconds, db, clipping)
  local function mmss(time)
    return string.format("%02d:%02d", math.floor(time / 60), math.floor(time) % 60)
  end
  local maximum = job.max_seconds
  local level = db and math.max(LIMITS.min_db, math.min(0, db)) or LIMITS.min_db
  local fill = math.floor((level - LIMITS.min_db) / -LIMITS.min_db * LIMITS.bar + 0.5)
  widget(string.format("REC %s/%s %s dBFS [%s%s]%s", mmss(math.min(seconds, maximum)), mmss(maximum),
    db and string.format("%.1f", math.max(-999, math.min(0, db))) or "-inf",
    string.rep("#", fill), string.rep("-", LIMITS.bar - fill), clipping and " CLIP" or ""))
end

---Submit a command or retry an existing frame once. Never wait inside Lua.
---@param action string|nil New command, or nil to retry.
---@param text string|nil Speak payload, already validated.
---@return string|nil Failure code.
local function write_command(action, text)
  if action then
    if job.pending_cmd then return "command_pending" end
    local frame = '{"cmd":"' .. action .. '"}'
    if text then
      local ok, encoded = call(we.json or json, "encode", {cmd = action, text = text})
      if not ok or type(encoded) ~= "string" then return "encode_failed" end
      frame = encoded
    end
    if #frame >= LIMITS.write then return "command_too_large" end
    job.pending_cmd, job.pending_action, job.write_ticks = frame .. "\n", action, 0
  end
  local ok, value, err = call(we.task, "write", job.id, job.pending_cmd)
  if ok and value == true then
    if job.pending_action == "start" or job.pending_action == "speak" then job.started = true end
    job.pending_cmd, job.pending_action = nil, nil
  elseif ok and code(err, "write_failed") == "would_block" and job.write_ticks < LIMITS.write_ticks then
    job.write_ticks = job.write_ticks + 1
  elseif ok and job.pending_action == "quit" and code(err, "write_failed") == "input_closed" then
    -- The helper may exit between the read and this best-effort graceful quit.
    job.pending_cmd, job.pending_action = nil, nil
  else
    return code(err, "write_failed")
  end
end

---Show the limit and require an explicit follow-up before recognition is accepted.
local function limit_prompt()
  state = "await_confirm"
  widget("VOICE limit reached: Alt+V recognize / Alt+X cancel")
end

---Test a finite, nonnegative helper number.
---@param value unknown Protocol field.
---@return boolean Whether it is finite and nonnegative.
local function nonnegative(value)
  return type(value) == "number" and value >= 0 and value < math.huge
end

---Check that a frame carries only the fields defined for its event.
---@param frame table Decoded event object.
---@param allowed table<string, boolean> Permitted field names.
---@return boolean Whether every field is permitted.
local function only(frame, allowed)
  allowed.event = true
  for key in pairs(frame) do
    if not allowed[key] then return false end
  end
  return true
end

---Validate and apply one decoded event. A candidate is not exposed before reaping.
---@param frame table Decoded event object.
---@param can_write boolean Whether the helper can still accept input.
---@return string|nil Protocol failure code.
local function accept_frame(frame, can_write)
  if job.terminal then return "unexpected_event" end
  local name = frame.event
  if type(name) ~= "string" then return "unexpected_event" end
  local fields = {
    ready = {protocol = true}, level = {seconds = true, db = true, clipping = true},
    limit = {seconds = true, bytes = true}, result = {text = true, speech = true, reason = true},
    error = {code = true}, capture_started = {}, recognizing = {}, done = {}, stopped = {}, cancelled = {},
  }
  if not fields[name] then return "unexpected_event" end
  if not only(frame, fields[name]) then return "unexpected_field" end
  if name == "error" then return code(frame.code, "helper_error") end
  if name == "cancelled" then return "cancelled" end
  if name == "ready" and not job.ready then
    if frame.protocol ~= 1 then return "protocol_version" end
    job.ready = true
    if not can_write then return nil end
    if job.kind == "tts" then
      local err = write_command("speak", job.speech)
      job.speech = nil
      return err
    end
    local err = write_command("start")
    if not err then
      state = "recording"
      meter(0, nil, false)
    end
    return err
  end
  if not job.started then return "unexpected_event" end
  if job.kind == "tts" then
    if name == "done" or name == "stopped" then
      job.terminal = true
      return nil
    end
    return "unexpected_event"
  end
  if name == "capture_started" and not job.capture
      and (state == "recording" or state == "recognizing") then
    job.capture = true
  elseif name == "level" and job.capture and (state == "recording" or state == "await_confirm" or state == "recognizing") then
    if not nonnegative(frame.seconds) or (frame.db ~= nil and (type(frame.db) ~= "number"
        or frame.db ~= frame.db or math.abs(frame.db) == math.huge)) or type(frame.clipping) ~= "boolean" then
      return "invalid_level"
    end
    if state == "recording" then
      meter(frame.seconds, frame.db, frame.clipping)
      if frame.seconds >= job.max_seconds then
        if job.kind == "probe" then return "probe_limit" end
        job.limit_ticks = 0
        limit_prompt()
      end
    end
  elseif name == "limit" and job.capture and (state == "recording" or state == "recognizing" or job.limit_ticks) then
    if not nonnegative(frame.seconds) or not nonnegative(frame.bytes) or frame.bytes ~= math.floor(frame.bytes) then
      return "invalid_limit"
    end
    job.limit_ticks = nil
    if job.kind == "probe" then return "probe_limit" end
    limit_prompt()
  elseif job.kind == "probe" and name == "stopped" then
    job.terminal = true
  elseif job.kind == "stt" and name == "recognizing" and state == "recognizing" and not job.recognizing then
    job.recognizing = true
  elseif job.kind == "stt" and name == "result" and state == "recognizing" and not job.pending_cmd then
    if type(frame.speech) ~= "boolean" or type(frame.text) ~= "string"
        or not ({ok = true, silence = true, vad_error = true, stt_error = true, capture_incomplete = true})[frame.reason] then
      return "invalid_result"
    end
    job.terminal, job.outcome = true, frame.reason
    if frame.reason == "ok" then
      if not job.capture or not job.recognizing then return "unexpected_event" end
      if frame.speech and valid_text(frame.text, true) and not hallucination(frame.text) then
        job.text = frame.text
      else
        job.outcome = "rejected_result"
      end
    end
  else
    return "unexpected_event"
  end
end

---Process bounded LF-delimited stdout; stderr is never interpreted.
---@param data string New bytes from the current task only.
---@param can_write boolean Whether the helper can still accept input.
---@return string|nil Failure code.
local function feed(data, can_write)
  if #job.buffer + #data > LIMITS.frame then return "protocol_overflow" end
  local buffer, offset = job.buffer .. data, 1
  while true do
    local last = buffer:find("\n", offset, true)
    if not last then break end
    local line = buffer:sub(offset, last - 1)
    if not valid_text(line, false) or not line:match("^%s*{") or line:find("%z") then return "malformed_json" end
    local ok, frame = call(we.json or json, "decode", line)
    if not ok or type(frame) ~= "table" or type(frame.event) ~= "string" then return "malformed_json" end
    local err = accept_frame(frame, can_write)
    if err then return err end
    offset = last + 1
  end
  job.buffer = buffer:sub(offset)
end

---Expose a preview solely after successful one-shot protocol and process completion.
---@param finished VoiceTask Reaped task with candidate text, if any.
local function complete(finished)
  state = "idle"
  if finished.text then
    pending_text, state = finished.text, "preview"
    local preview = prefix((pending_text:gsub("%s+", " ")), LIMITS.preview)
    widget("VOICE ready: " .. preview .. " (Alt+V to insert)")
    call(we.ui, "setStatus", "Voice result ready")
  else
    widget(nil)
    if finished.outcome then notify("Voice: " .. finished.outcome) end
  end
end

---Drain task pipes, reap terminal tasks once, and fail closed on any missing data.
---@return string|nil Failure code.
local function poll_job()
  local current = job
  local ok, out, failure = call(we.task, "read", current.id)
  local stderr_ok, stderr, stderr_failure = call(we.task, "readError", current.id)
  local status = type(out) == "table" and out.status or nil
  -- If stdout said running, defer reaping to capture any remaining stdout bytes
  -- even when the independent stderr read already sees a terminal status.
  if not status then status = select(2, call(we.task, "status", current.id)) end
  local result
  local terminal = type(status) == "string" and status ~= "running"
  if terminal then result = select(2, call(we.task, "result", current.id)) end
  local err
  if not ok or type(out) ~= "table" or type(out.data) ~= "string" then err = code(failure, "read_failed")
  elseif not stderr_ok or type(stderr) ~= "table" or type(stderr.data) ~= "string" then err = code(stderr_failure, "stderr_failed")
  elseif out.truncated or stderr.truncated then err = "protocol_truncated"
  else err = feed(out.data, not terminal and out.eof ~= true) end
  if terminal then
    job = nil
    if err then return err end
    if type(result) ~= "table" or result.status ~= "completed" or type(result.value) ~= "table"
        or result.value.exit_code ~= 0 then return "helper_exit" end
    if current.buffer ~= "" or out.eof ~= true or stderr.eof ~= true then return "incomplete_protocol" end
    if not current.terminal then return "missing_result" end
    complete(current)
  elseif not err and out.eof == true and (current.buffer ~= "" or not current.terminal) then
    return "incomplete_protocol"
  elseif not err and current.terminal then
    current.finish_ticks = (current.finish_ticks or 0) + 1
    if current.finish_ticks > LIMITS.stop_ticks then return "helper_exit_timeout" end
    if current.pending_cmd then return write_command() end
    if not current.quit_sent and not out.eof then
      current.quit_sent = true
      return write_command("quit")
    end
  end
  return err
end

---Check whether the cancelled process has really left and reap it if possible.
---@return boolean Whether starting another process is safe in this scope.
local function drained()
  if not draining_id then return true end
  local ok, status, failure = call(we.task, "status", draining_id)
  if not ok or code(failure, "") == "not_found" then
    draining_id, draining_quit = nil, false
    return true
  end
  if status ~= "completed" and status ~= "cancelled" and status ~= "failed" and status ~= "timed_out" then
    return false
  end
  local collected, result = call(we.task, "result", draining_id)
  if not collected or type(result) ~= "table" or result.status ~= status then return false end
  draining_id, draining_quit = nil, false
  return true
end

---Schedule the next generation-bound poll or cancel on timer failure.
---@type fun():string|nil
local schedule

---Run one poll for a current timer only, then return immediately to the UI.
local function poll()
  if job and job.kind == "tts" and not job.test and setting("read_enabled") ~= true then invalidate() end
  if draining_id then
    if not draining_quit then
      local ok, wrote = call(we.task, "write", draining_id, '{"cmd":"quit"}\n')
      if ok and wrote then draining_quit = true end
    end
    if drained() then
      local request = waiting
      state, waiting = "idle", nil
      if request and (request.kind ~= "tts" or request.test or setting("read_enabled") == true) then
        local message = launch(request)
        if not job then notify(message) end
      end
    else
      drain_ticks = drain_ticks + 1
      if drain_ticks >= LIMITS.stop_ticks then
        call(we.task, "cancel", draining_id)
        state, waiting = "idle", nil
        widget(nil)
        notify("Voice: helper_stop_timeout")
        return -- Keep the barrier, but do not poll forever or start another process.
      end
    end
  elseif job then
    local err
    if job.pending_cmd and not job.terminal then err = write_command() end
    if not err then err = poll_job() end
    if not err and job and job.limit_ticks then
      job.limit_ticks = job.limit_ticks + 1
      if job.limit_ticks >= LIMITS.stop_ticks then err = "missing_limit" end
    end
    if err then
      invalidate()
      notify("Voice: " .. err)
    end
  end
  if job or draining_id then
    local err = schedule()
    if err then notify(err) end
  end
end

---Install the next poll after the previous callback has finished its work.
---@return string|nil Failure status if no callback can be scheduled.
schedule = function()
  if timer_id then return nil end
  local epoch, origin, cwd = generation, session_id, workdir
  local id
  local ok, token, err = call(we.session and we.session.timer, "after", LIMITS.poll_ms, function()
    if generation ~= epoch or session_id ~= origin or workdir ~= cwd or timer_id ~= id then return end
    local current, directory = scope()
    if (current ~= nil and origin ~= nil and current ~= origin) or (directory ~= nil and cwd ~= nil and directory ~= cwd) then
      update_scope(current, directory)
      return
    end
    timer_id = nil
    poll()
  end)
  if not ok or type(token) ~= "string" or token == "" then
    invalidate()
    drained()
    return "Voice: " .. code(err, "timer_unavailable")
  end
  id, timer_id = token, token
end

---Start immediately or wait for the previous operation to leave, never overlapping helpers.
---@param request VoiceRequest Desired operation.
---@return string Short status.
local function begin(request)
  invalidate()
  if not drained() then
    state, waiting, drain_ticks = "waiting_stop", request, 0
    widget("VOICE stopping previous helper")
    return schedule() or "Voice waiting for previous helper"
  end
  local message = launch(request)
  if job then return schedule() or message end
  return message
end

---Cancel dictation and playback and reap asynchronously in the same scope.
---@return string Short status.
local function stop_all()
  invalidate()
  if not drained() then
    drain_ticks = 0
    local err = schedule()
    if err then return err end
  end
  return "Voice stopped"
end

---Handle the explicit stop or limit confirmation without reading the editor.
---@return string Short status.
local function recognize()
  if job.kind == "probe" then return stop_all() end
  if not job.started then return stop_all() end
  if job.limit_ticks then return "Voice waiting for capture to stop" end
  state = "recognizing"
  local err = write_command("stop")
  if err then
    stop_all()
    return "Voice: " .. err
  end
  widget("VOICE transcribing...")
  return "Voice transcribing"
end

---Advance voice control; commands cannot deliver a preview.
---@return string Short status.
local function voice()
  if state == "preview" then return "Voice result ready; editor delivery unavailable" end
  if state == "starting" or state == "recognizing" then return stop_all() end
  if state == "waiting_stop" then return "Voice waiting for previous helper" end
  if state == "recording" or state == "await_confirm" then return recognize() end
  return begin({kind = "stt"})
end

---Control dictation from the keyboard; a preview is inserted into the draft.
local function shortcut_voice()
  update_scope(scope())
  if state == "preview" then
    local text = pending_text
    if type(text) ~= "string" or text == "" then
      notify("Voice: no preview")
      return
    end
    -- Insertion is allowed only in this shortcut handler and never overwrites
    -- the existing draft; submission remains disabled until separate approval.
    if type(we.ui) ~= "table" or type(we.ui.insertEditorText) ~= "function" then
      notify("Voice: insert unavailable")
      return
    end
    local ok = pcall(we.ui.insertEditorText, text)
    if not ok then
      notify("Voice: insert denied")
      return
    end
    invalidate()
    call(we.ui, "setStatus", "Voice inserted")
  else
    call(we.ui, "setStatus", voice())
  end
end

---Set reading preference, with an in-memory fallback only when settings writes are unavailable.
---@param enabled boolean Desired preference.
---@return boolean Whether the preference changed successfully.
local function set_read(enabled)
  if type(we.settings) == "table" and type(we.settings.set) == "function" then
    local ok, value = call(we.settings, "set", "read_enabled", enabled)
    if not ok or value ~= true then return false end
    read_fallback = nil
  else
    read_fallback = enabled
  end
  if not enabled and (state == "playing" or (waiting and waiting.kind == "tts")) then stop_all() end
  return true
end

---Toggle, set, or report reading preference without opening audio when off.
---@param action unknown Optional on, off, toggle, or status.
---@return string Short status.
local function voice_read(action)
  local enabled = setting("read_enabled") == true
  if action == nil or action == "toggle" then enabled = not enabled
  elseif action == "on" or action == "off" then enabled = action == "on"
  elseif action ~= "status" then return "Usage: /voice-read [on|off|toggle|status]" end
  if action ~= "status" and not set_read(enabled) then return "Voice: settings_write_failed" end
  return "Voice reading: " .. (enabled and "on" or "off")
end

---Wizard order. Unlisted parameters remain configurable through the extension settings CLI.
---@type string[]
local WIZARD = {"language", "model", "max_seconds", "read_enabled", "tts_engine", "player",
  "read_language", "audio_backend", "input_device", "output_device", "voice",
  "dictation_shortcut", "cancel_shortcut", "read_shortcut", "model_path", "vad_model_path",
  "piper_command", "piper_model", "piper_sha256"}

---Run diagnostics with no audio or incoming answer/transcript, and bound display output.
---@return string Short diagnostic summary.
local function doctor()
  local home = secret("HOME")
  local device = {input = setting("input_device"), output = setting("output_device"), voice = setting("voice")}
  local args = {"doctor", "--player", setting("player")}
  if home ~= "" then args[#args + 1], args[#args + 2] = "--home", home end
  local cache = home ~= "" and (home:gsub("/+$", "") .. "/.cache/we-voice/") or ""
  local model = setting("model_path")
  local vad = setting("vad_model_path")
  if model == "" and cache ~= "" then model = cache .. "ggml-" .. setting("model") .. ".bin" end
  if vad == "" and cache ~= "" then vad = cache .. "ggml-silero-v6.2.0.bin" end
  optional(args, "--model-path", model)
  optional(args, "--vad-model", vad)
  optional(args, "--input-device", device.input)
  optional(args, "--output-device", device.output)
  optional(args, "--voice", device.voice)
  optional(args, "--piper-model", setting("piper_model"))
  optional(args, "--piper-sha256", setting("piper_sha256"))
  local ok, output = call(we.exec, "run", HELPER, args)
  if not ok then
    -- exec.run folds nonzero exit output into an exception. Do not surface it.
    return "Doctor: unavailable (run we-voice-helper doctor locally for details)"
  end
  if not valid_text(output, false) then return "Doctor: unavailable" end
  output = trim((output:gsub("[%z\1-\8\11-\31\127]", " ")))
  if output == "" then return "Doctor: no output" end
  if #output > LIMITS.doctor then
    local last = LIMITS.doctor + 1
    while output:byte(last) >= 128 and output:byte(last) < 192 do last = last - 1 end
    output = output:sub(1, last - 1)
  end
  return "Doctor: " .. output
end

---Configure voice via the existing settings tree and show a bounded diagnostic summary.
---@return string Settings or save status followed by diagnostics.
local function voice_settings()
  local keys = {"Voice settings"}
  for _, key in ipairs(WIZARD) do
    local value = setting(key)
    if key == "model_path" or key == "vad_model_path" or key == "piper_model" or key == "piper_sha256" then
      value = value == "" and "default" or "configured"
    end
    keys[#keys + 1] = key .. "=" .. tostring(value)
  end
  keys[#keys + 1] = "auto_submit=false (unavailable; requires separate decision)"
  keys[#keys + 1] = "shortcuts_apply_after_restart=true"
  keys[#keys + 1] = "edit_with=/ext config voice"
  return table.concat(keys, "\n") .. "\n" .. doctor()
end

---Display only the marker-free representation of a valid answer.
---@param args table Renderer input from the host.
---@return string|nil Original or transformed Markdown.
local function render(args)
  local input = type(args) == "table" and args.input
  local text = type(input) == "table" and input.text
  if type(text) ~= "string" then return nil end
  local _, display = parse_voice(text)
  return display or text
end

---Keyboard cancellation wrapper with a current host scope.
local function shortcut_stop()
  update_scope(scope())
  call(we.ui, "setStatus", stop_all())
end

---Keyboard read toggle without synchronous diagnostics or prompts.
local function shortcut_read()
  update_scope(scope())
  local status = voice_read("toggle")
  notify(status)
  call(we.ui, "setStatus", status)
end

---Optional keyboard and renderer binding flags; the host snapshots metadata before register().
---@type table<string, boolean>
local bound = {}

---Attach optional bindings wherever the host provides their registration functions.
local function bind()
  if not bound.shortcuts and type(registerShortcut) == "function" then
    local dict, cancel, read = setting("dictation_shortcut"), setting("cancel_shortcut"), setting("read_shortcut")
    if dict == cancel or dict == read or cancel == read then dict, cancel, read = "alt+v", "alt+x", "alt+r" end
    registerShortcut(dict, {description = "Control dictation or insert its preview", handler = shortcut_voice})
    registerShortcut(cancel, {description = "Cancel voice capture and playback", handler = shortcut_stop})
    registerShortcut(read, {description = "Toggle spoken answers", handler = shortcut_read})
    bound.shortcuts = true
  end
  if not bound.renderer and type(registerMessageRenderer) == "function" then
    registerMessageRenderer("assistant_markdown", {description = "Hide validated voice-v1 markers", handler = render})
    bound.renderer = true
  end
end

bind()

---Declare just the manifest commands and lifecycle hooks; no model tools.
---@return table Voice host bindings.
function register()
  bind()
  return {tools = {}, commands = {
    {name = "voice", description = "Start or stop dictation"},
    {name = "voice-stop", description = "Cancel dictation and playback"},
    {name = "voice-read", description = "Set spoken answers on, off, toggle, or status"},
    {name = "voice-settings", description = "Configure and diagnose local voice"},
    {name = "voice-test-level", description = "Toggle the microphone level test"},
    {name = "voice-test-read", description = "Play a fixed local voice sample"},
  }, hooks = {"response_presented", "agent_start", "session_start", "session_info_changed", "session_shutdown"}}
end

---Dispatch a slash command. No command can insert or submit text.
---@param name string Host invocation name, including the command prefix.
---@param args table|nil Host command arguments.
---@return string Short command result.
function invoke(name, args)
  update_scope(scope())
  if name == "command:voice" then return voice() end
  if name == "command:voice-stop" then return stop_all() end
  if name == "command:voice-read" then
    local argv = type(args) == "table" and args.args
    return voice_read(type(argv) == "table" and argv[1] or nil)
  end
  if name == "command:voice-settings" then return voice_settings() end
  if name == "command:voice-test-level" then
    if (job and job.kind == "probe") or (waiting and waiting.kind == "probe") then return stop_all() end
    if state ~= "idle" then return "Voice busy" end
    return begin({kind = "probe"})
  end
  if name == "command:voice-test-read" then
    if state ~= "idle" then return "Voice busy" end
    local language = setting("language")
    return begin({kind = "tts", language = language, test = true,
      speech = language == "ru" and "Проверка голоса." or "Voice check."})
  end
  error("Voice: unknown command")
end

---Append one instruction at context step zero when playback is enabled.
---@param stage string Request append stage.
---@param data table|nil Host request metadata.
---@return table|nil Request-local appended instruction.
function request_append(stage, data)
  if stage ~= "context" or type(data) ~= "table" or data.step ~= 0 or setting("read_enabled") ~= true then return nil end
  return {append = INSTRUCTION[setting("read_language")] or INSTRUCTION.ru}
end

---Process only final presented answers in this session, or invalidate on lifecycle changes.
---@param name string Host hook name.
---@param payload table|nil Event data from the host.
function event(name, payload)
  if name == "session_shutdown" or name == "session_start" then
    shutdown()
    return
  end
  if name == "agent_start" then
    if state == "playing" or (waiting and waiting.kind == "tts") then stop_all() end
    return
  end
  local id, cwd = scope()
  if name == "session_info_changed" then
    if type(payload) == "table" then update_scope(payload.session_id or id, payload.cwd or cwd)
    else update_scope(id, cwd) end
    if draining_id then schedule() end
    return
  end
  update_scope(id, cwd)
  if name ~= "response_presented" or type(payload) ~= "table" or payload.reason ~= "completed"
      or setting("read_enabled") ~= true then return end
  if payload.session_id and payload.session_id ~= "" and session_id and payload.session_id ~= session_id then return end
  if type(payload.frontend) == "string" and payload.frontend ~= "regular"
      and payload.frontend ~= "fullscreen" and payload.frontend ~= "line" then return end
  if type(payload.turn_id) == "string" and payload.turn_id ~= "" and #payload.turn_id <= 128 then
    if payload.turn_id == last_turn then return end
    last_turn = payload.turn_id
  end
  if state ~= "idle" and state ~= "playing" and not (waiting and waiting.kind == "tts") then return end
  local speech = parse_voice(payload.text)
  if not speech then return end
  local language = setting("read_language")
  if language == "auto" then
    language = speech:find("[" .. string.char(208) .. string.char(209) .. "]") and "ru" or "en"
  end
  local message = begin({kind = "tts", speech = speech, language = language})
  if state == "idle" then notify(message) end
end

---Cancel work at shutdown. The host owns final process cleanup as the scope closes.
function shutdown()
  invalidate()
  drained()
  draining_id, last_turn = nil, nil
end

-- EOF: "main.lua"
