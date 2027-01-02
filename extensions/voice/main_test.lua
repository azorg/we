-- File: "main_test.lua"

local SAY, END = "<!-- voice-v1:say -->", "<!-- voice-v1:end -->"
local READY = '{"event":"ready","protocol":1}'
local CAPTURE = '{"event":"capture_started"}'
local LEVEL = '{"event":"level","seconds":12.5,"db":-24,"clipping":false}'
local RECOGNIZING = '{"event":"recognizing"}'
local RESULT = '{"event":"result","text":"Write the report.","speech":true,"reason":"ok"}'
local DONE = '{"event":"done"}'

local function eq(actual, expected)
  assert(actual == expected, "expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

local function contains(text, part)
  assert(type(text) == "string" and text:find(part, 1, true), "missing " .. part .. " in " .. tostring(text))
end

local function answer(text)
  return SAY .. "\n" .. text .. "\n" .. END
end

local function wire(cmd)
  return '{"cmd":"' .. cmd .. '"}\n'
end

-- Minimal flat-object codec stub for the helper's event fixtures; malformed
-- and truncated frames are exercised independently of the real host decoder.
local function decode(line)
  assert(line:match('^{"event":"[%w_]+".*}$'), "invalid JSON fixture")
  local result = {}
  for key, value in line:gmatch('"([%w_]+)":([^,}]*)') do
    if value:sub(1, 1) == '"' then
      assert(value:sub(-1) == '"', "unterminated string")
      result[key] = value:sub(2, -2)
    elseif value == "true" or value == "false" then result[key] = value == "true"
    elseif value ~= "null" then result[key] = assert(tonumber(value), "invalid number") end
  end
  return result
end

local function host()
  local h = {jobs = {}, shortcuts = {}, renderers = {}, settings = {}, storage = {}, notices = {}, timers = {},
    status = nil, widget = nil, serial = 0, doctor_calls = 0, writes_blocked = 0, editor_calls = 0,
    draft = "", doctor = '  {"ok":true}  \n', secrets = {HOME = "/test-home"}}
  ctx = {session_id = "session-a", workdir = "/workspace"}
  registerShortcut = function(key, spec)
    assert(not h.shortcuts[key], "duplicate shortcut: " .. key)
    h.shortcuts[key] = spec.handler
  end
  registerMessageRenderer = function(key, spec)
    assert(not h.renderers[key], "duplicate renderer: " .. key)
    h.renderers[key] = spec.handler
  end
  registerCommand = function() error("commands must use the register contract") end
  on = function() error("events must not be registered twice") end
  local function forbidden_editor()
    h.editor_calls = h.editor_calls + 1
    error("submission and editor reads are forbidden by the current voice grants")
  end
  local function insert(text)
    h.editor_calls = h.editor_calls + 1
    if h.insert_failure then error("insert denied") end
    assert(type(text) == "string" and text ~= "", "empty insertion")
    h.inserted = text
    h.draft = h.draft .. text
    return true
  end
  we = {
    storage = {
      get = function(key)
        if h.fail_storage then error("storage denied") end
        local value = h.storage[key]
        if value == nil then return nil end
        return value
      end,
      set = function(key, value)
        if h.fail_storage then error("storage denied") end
        h.storage[key] = value
        return true
      end,
      delete = function(key)
        if h.fail_storage then error("storage denied") end
        local existed = h.storage[key] ~= nil
        h.storage[key] = nil
        return existed
      end,
    },
    exec = {
      start = function(name, args, opts)
        eq(name, "we-voice-helper")
        eq(opts.interactive, true)
        assert(opts.timeout_ms > 0 and opts.timeout_ms <= 300000, "invalid task timeout")
        if h.start_failure then return nil, {code = h.start_failure} end
        for _, prior in ipairs(h.jobs) do assert(prior.status ~= "running", "overlapping helpers") end
        local task = {status = "running", args = args, opts = opts, data = "", stderr = "", writes = {}, reaps = 0}
        h.jobs[#h.jobs + 1] = task
        task.id = tostring(#h.jobs)
        h.job = task
        return task.id
      end,
      run = function(name, args)
        eq(name, "we-voice-helper")
        if args[1] == "doctor" then
          h.doctor_calls = h.doctor_calls + 1
          h.doctor_args = args
          return h.doctor
        end
        eq(args[1], "voices")
        h.voice_calls = (h.voice_calls or 0) + 1
        h.voice_args = args
        if h.voices_failure then return nil, {code = h.voices_failure} end
        for _, value in ipairs(args) do
          if value == "--name" then
            assert(h.voices_selected, "missing selected voice fixture")
            return h.voices_selected
          end
        end
        return h.voices_raw
      end,
    },
    task = {
      read = function(id)
        local j = h.jobs[tonumber(id)]
        if j.read_error then return nil, {code = j.read_error} end
        local data = j.data
        j.data = ""
        return {data = data, status = j.status, truncated = j.truncated, eof = j.status ~= "running"}
      end,
      readError = function(id)
        local j = h.jobs[tonumber(id)]
        if j.stderr_error then return nil, {code = j.stderr_error} end
        local data = j.stderr
        j.stderr = ""
        return {data = data, status = j.status, truncated = j.stderr_truncated, eof = j.status ~= "running"}
      end,
      write = function(id, data)
        local j = h.jobs[tonumber(id)]
        if j.status ~= "running" then return nil, {code = "input_closed"} end
        if h.writes_blocked > 0 then
          h.writes_blocked = h.writes_blocked - 1
          return nil, {code = "would_block"}
        end
        if h.write_failure then return nil, {code = h.write_failure} end
        j.writes[#j.writes + 1] = data
        if data == wire("cancel") or (j.args[1] == "tts" and data == wire("stop")) then
          j.cancelled = true
          if not h.defer_cancel then j.status = "cancelled" end
        end
        return true
      end,
      status = function(id) return h.jobs[tonumber(id)].status end,
      cancel = function(id)
        local j = h.jobs[tonumber(id)]
        j.cancelled = true
        if not h.defer_cancel then j.status = "cancelled" end
        return true
      end,
      result = function(id)
        local j = h.jobs[tonumber(id)]
        assert(j.status ~= "running" and j.reaps == 0, "premature or double task reap")
        j.reaps = j.reaps + 1
        return {status = j.status, value = j.status == "completed" and {exit_code = j.exit_code or 0} or nil}
      end,
    },
    session = {
      timer = {
        after = function(ms, fn)
          eq(ms, 100)
          if h.timer_failure then return nil, {code = h.timer_failure} end
          assert(next(h.timers) == nil, "more than one active timer")
          h.serial = h.serial + 1
          local id = tostring(h.serial)
          h.timers[id] = fn
          return id
        end,
        cancel = function(id) h.timers[id] = nil; return true end,
      },
      submitText = forbidden_editor,
      requestEditorText = function(text)
        h.submit_calls = (h.submit_calls or 0) + 1
        h.submit_text = text
        if not h.submit_enabled then return nil end
        h.submit_serial = (h.submit_serial or 0) + 1
        local id = h.submit_serial
        h.submit_status = h.submit_status or {}
        h.submit_status[id] = "pending"
        h.submit_id = id
        return id
      end,
      editorTextStatus = function(id)
        return h.submit_status and h.submit_status[id] or "unknown"
      end,
      cancelEditorText = function(id)
        if h.submit_status and h.submit_status[id] == "pending" then
          h.submit_status[id] = "cancelled"
          return true
        end
        return false
      end,
    },
    ui = {
      setWidget = function(pos, text) eq(pos, "above"); h.widget = text end,
      clearWidget = function(pos) eq(pos, "above"); h.widget = nil end,
      setStatus = function(text) h.status = text end,
      notify = function(text) h.notices[#h.notices + 1] = text end,
      insertEditorText = insert, setEditorText = forbidden_editor, getEditorText = forbidden_editor,
    },
    settings = {
      get = function(key) return h.settings[key], "temporary" end,
      set = function(key, value)
        if h.fail_settings then error("settings denied") end
        h.settings[key] = value
        return true
      end,
    },
    secrets = {get = function(key) return h.secrets[key] end},
    json = {
      decode = function(line)
        if h.voice_decode and h.voice_decode[line] then return h.voice_decode[line] end
        return decode(line)
      end,
      encode = function(value)
        assert(value.cmd == "speak" or value.cmd == "say" or value.cmd == "transcribe", "unexpected command")
        local slash = string.char(92)
        local escapes = {['"'] = slash .. '"', [slash] = slash .. slash,
          [string.char(10)] = slash .. "n", [string.char(9)] = slash .. "t"}
        if value.file then
          h.file = value.file
          local escaped = value.file:gsub('.', function(char) return escapes[char] or char end)
          local frame = '{"cmd":"' .. value.cmd .. '","file":"' .. escaped .. '"'
          if value.out then
            h.out = value.out
            local out = value.out:gsub('.', function(char) return escapes[char] or char end)
            frame = frame .. ',"out":"' .. out .. '"'
          end
          return frame .. '}'
        end
        h.speech = value.text
        local escaped = value.text:gsub('.', function(char) return escapes[char] or char end)
        local frame = '{"cmd":"' .. value.cmd .. '","text":"' .. escaped .. '"'
        if value.out then
          h.out = value.out
          local out = value.out:gsub('.', function(char) return escapes[char] or char end)
          frame = frame .. ',"out":"' .. out .. '"'
        end
        return frame .. '}'
      end,
    },
    log = function() error("voice must not log") end,
  }
  h.reg = register()
  function h:read_on() h:cmd("say-read", "on") end
  function h:cmd(name, ...) return invoke("command:" .. name, {args = {...}}) end
  function h:key(key) return self.shortcuts["alt+" .. key]() end
  function h:tick()
    local id, fn = next(self.timers)
    assert(fn, "poll not scheduled")
    self.timers[id] = nil
    fn()
  end
  function h:emit(...)
    self.job.data = self.job.data .. table.concat({...}, "\n") .. "\n"
    self:tick()
  end
  function h:exit(status, exit_code)
    self.job.status, self.job.exit_code = status or "completed", exit_code
    self:tick()
  end
  function h:record()
    self:key("v")
    self:emit(READY, CAPTURE)
    eq(self.job.writes[1], wire("start"))
  end
  function h:recognize(result)
    self:key("v")
    eq(self.job.writes[2], wire("stop"))
    self:emit(RECOGNIZING, result or RESULT)
    self:exit()
  end
  function h:render(text) return self.renderers.assistant_markdown({input = {text = text}}) end
  function h:present(text, reason, session)
    event("response_presented", {reason = reason or "completed", text = text, display_text = answer("Wrong source"),
      session_id = session or ctx.session_id})
  end
  return h
end

function Test_Registration_ManifestContract()
  local h = host()
  eq(#h.reg.tools, 0)
  local names = {}
  for index, cmd in ipairs(h.reg.commands) do
    names[index] = cmd.name
    assert(#cmd.description > 0, "missing command description")
  end
  eq(table.concat(names, ","), "voice,voice-stop,voice-level,voice-lang,voice-model,voice-settings,say,say-test,say-list,say-select,say-read,say-lang,say-engine,say-player,say-settings,say-stop,voice-shortcuts,voice-shortcuts-wizard,transcribe")
  eq(table.concat(h.reg.hooks, ","), "response_presented,agent_start,session_start,session_info_changed,session_shutdown")
  for _, key in ipairs({"v", "x", "r"}) do eq(type(h.shortcuts["alt+" .. key]), "function") end
  eq(type(h.shortcuts["escape"]), "function")
  eq(type(h.renderers.assistant_markdown), "function")
  eq(#register().commands, 19)
  local transcribe
  for _, item in ipairs(h.reg.commands) do
    assert(#item.description > 0, "missing subcommand description")
    eq(item.subcommands, nil)
    if item.name == "say-select" or item.name == "transcribe" then eq(type(item.completion), "function") end
    if item.name == "transcribe" then transcribe = item end
  end
  assert(transcribe, "missing transcribe command")
  eq(table.concat(transcribe.completion({args = {}, prefix = ""}), ","), "--lang,--model,--out")
  eq(table.concat(transcribe.completion({args = {"--lang"}, prefix = ""}), ","), "auto,ru,en")
  eq(table.concat(transcribe.completion({args = {"-l"}, prefix = ""}), ","), "auto,ru,en")
  eq(table.concat(transcribe.completion({args = {"--model"}, prefix = ""}), ","), "base,small")
  eq(#transcribe.completion({args = {"--out"}, prefix = ""}), 0)
  eq(#transcribe.completion({args = {"a.wav"}, prefix = ""}), 0)
  eq(#h.jobs, 0)
  local ok = pcall(invoke, "command:unknown", {})
  eq(ok, false)
end

function Test_VoiceV1_MermaidAndMultipleBlocks()
  local h = host()
  local first = "The client receives a reply on the same connection. Diagram D-1 shows the round trip."
  local second = "The average was two seconds. Formula F-1 shows the calculation and Table T-1 lists both measurements."
  local diagram = "```mermaid\nsequenceDiagram\n    Client->>Bot: Request\n```\n\n**D-1. Round trip**\n"
  local tail = "\n\n**F-1. Average**\n(1 + 3) / 2 = 2 s\n"
  local input = answer(first) .. "\n" .. diagram .. answer(second) .. tail
  eq(h:render(input), first .. "\n" .. diagram .. second .. "\n" .. tail:sub(2))
  eq(#h.jobs, 0)
  h:read_on()
  h:present(input)
  h:emit(READY)
  eq(h.speech, first .. "\n" .. second)
  contains(h.job.writes[1], first .. string.char(92) .. "n" .. second)
  h:emit(DONE)
  h:exit()
  eq(h.widget, nil)
end

function Test_VoiceV1_EmbeddedMarkersAndCRLF()
  local h = host()
  local hidden = "````md\n```\n" .. answer("Not this") .. "\n````\n"
    .. "~~~\n" .. answer("Nor this") .. "\n~~~\n"
    .. "<!-- example\n" .. SAY .. "\n-->\n"
    .. "<pre>\n" .. answer("Nor in pre") .. "\n</pre>\n"
    .. "<div>\n" .. answer("Nor in div") .. "\n</div>\n\n"
    .. "> " .. SAY .. "\n    " .. END .. "\n\n"
    .. "- Example\n" .. answer("List continuation") .. "\n\n"
  local original = hidden .. SAY .. "\r\nПроверено.\r\n" .. END .. "\r\nScreen-only caption"
  eq(h:render(original), hidden .. "Проверено.\nScreen-only caption")
  eq(h:render(hidden), hidden)
  h:read_on()
  h:present(original)
  h:emit(READY)
  eq(h.speech, "Проверено.")
  eq(h.job.args[5], "ru")
end

function Test_VoiceV1_FailClosed()
  local h = host()
  h:read_on()
  local cases = {
    "plain Markdown", SAY .. "\nUnmatched", END .. "\n" .. answer("Valid later"),
    SAY .. "\n" .. answer("Nested") .. "\n" .. END, answer(" "), answer("?!…"),
    answer("A\000B"), answer("Escape\027"), answer("bad \192\129"),
    answer("Visit HTTP://example.invalid"), answer("Visit https://example.invalid"), answer("[click](target)"),
    answer("Say `snippet`"), answer("~~~\ncode\n~~~"), answer("<speak>no</speak>"), answer("[[phoneme]]"),
    answer("A") .. "\n<!-- voice-v1:unexpected -->", answer("A") .. "\n<!-- voice-v2:say -->",
    answer("A") .. "\n" .. SAY, answer("A") .. "\n" .. answer("Bad <speech"),
    answer(string.rep("A", 12289)), answer(string.rep("A", 6144)) .. "\n" .. answer(string.rep("B", 6144)),
  }
  for _, text in ipairs(cases) do
    eq(h:render(text), text)
    h:present(text)
    eq(#h.jobs, 0)
  end
  eq(h:render(""), "")
  eq(h:render(nil), nil)
  local boundary = answer(string.rep("A", 12288))
  eq(#h:render(boundary), 12289)
end

function Test_Read_OptInAndAppend()
  local h = host()
  eq(request_append("context", {step = 0}), nil)
  h:present(answer("Not enabled."))
  eq(#h.jobs, 0)
  eq(h:cmd("say-read", "status"), "Voice reading: off")
  eq(h:cmd("say-read", "on"), "Voice reading: on")
  eq(h.storage["read-enabled:" .. ctx.workdir], true)
  contains(request_append("context", {step = 0}).append, "Включено озвучивание.")
  contains(request_append("context", {step = 1}).append, "Включено озвучивание.")
  eq(request_append("context", {step = -1}), nil)
  eq(request_append("context", {step = "1"}), nil)
  eq(request_append("input", {step = 0}), nil)
  eq(request_append("context", {}), nil)
  h.settings.language = "en"
  local english = request_append("context", {step = 0}).append
  contains(english, "Spoken playback is on. Use voice-v1 for the final answer only.")
  eq(english:sub(-#"without markers or speech."), "without markers or speech.")
  contains(request_append("context", {step = 2}).append, "Spoken playback is on. Use voice-v1 for the final answer only.")
  h:key("r")
  eq(h.status, nil)
  eq(h.notices[#h.notices], "Voice reading: off")
  eq(request_append("context", {step = 0}), nil)
  h:present(answer("Off again."))
  eq(#h.jobs, 0)
end

function Test_Read_OnceConsumesNextAnswer()
  local h = host()
  h:present(answer("Ignored."))
  eq(#h.jobs, 0)
  eq(h:cmd("say-read", "once"), "Voice reading: once")
  eq(h.storage["read-enabled:" .. ctx.workdir], nil)
  eq(h.storage["read-once:" .. ctx.workdir], true)
  contains(request_append("context", {step = 0}).append, "Включено озвучивание.")
  h:present(answer("First."))
  eq(h.widget, "VOICE reading")
  eq(h.storage["read-enabled:" .. ctx.workdir], nil)
  eq(h.storage["read-once:" .. ctx.workdir], nil)
  eq(h:cmd("say-read", "status"), "Voice reading: off")
  eq(request_append("context", {step = 0}), nil)
  h:emit(READY)
  eq(h.speech, "First.")
  h:emit(DONE)
  h:exit()
  h:present(answer("Second."))
  eq(#h.jobs, 1)
end

function Test_Read_OnceUnmarkedAnswerStillConsumes()
  local h = host()
  eq(h:cmd("say-read", "once"), "Voice reading: once")
  h:present("No markers")
  eq(#h.jobs, 0)
  eq(h.storage["read-enabled:" .. ctx.workdir], nil)
  eq(h.storage["read-once:" .. ctx.workdir], nil)
  eq(h:cmd("say-read", "status"), "Voice reading: off")
  eq(h:cmd("say-read", "on"), "Voice reading: on")
  eq(h.storage["read-once:" .. ctx.workdir], nil)
  eq(h:cmd("say-read", "toggle"), "Voice reading: off")
end


function Test_Read_PerWorkspaceAndSingleConsumer()
  local h = host()
  ctx.workdir = "/workspace-a"
  eq(h:cmd("say-read", "on"), "Voice reading: on")
  eq(h.storage["read-enabled:/workspace-a"], true)
  ctx.workdir = "/workspace-b"
  eq(h:cmd("say-read", "status"), "Voice reading: off")
  h:present(answer("Silent in B."))
  eq(#h.jobs, 0)
  eq(h:cmd("say-read", "once"), "Voice reading: once")
  eq(h.storage["read-once:/workspace-b"], true)
  ctx.workdir = "/workspace-a"
  eq(h:cmd("say-read", "status"), "Voice reading: on")
  h:present(answer("Spoken in A."))
  eq(h.widget, "VOICE reading")
  h:emit(READY)
  eq(h.speech, "Spoken in A.")
  h:emit(DONE)
  h:exit()
  ctx.workdir = "/workspace-b"
  h:present(answer("Once in B."))
  eq(h.widget, "VOICE reading")
  eq(h.storage["read-once:/workspace-b"], nil)
  eq(h:cmd("say-read", "status"), "Voice reading: off")
  h:emit(READY)
  eq(h.speech, "Once in B.")
  h:emit(DONE)
  h:exit()
  h:present(answer("Silent again in B."))
  eq(#h.jobs, 2)
  -- A second consumer cannot consume the same one-shot marker twice.
  ctx.workdir = "/workspace-c"
  eq(h:cmd("say-read", "once"), "Voice reading: once")
  eq(we.storage.delete("read-once:/workspace-c"), true)
  eq(we.storage.delete("read-once:/workspace-c"), false)
  h:present(answer("No second once."))
  eq(#h.jobs, 2)
end

function Test_Dictation_SplitFramesAndCleanExit()
  local h = host()
  h.secrets.XDG_RUNTIME_DIR = "/runtime"
  h.secrets.PULSE_SERVER = "unix:/runtime/audio"
  eq(h:cmd("voice"), "VOICE starting")
  eq(h.job.args[1], "stt")
  eq(h.job.args[2], "--lang")
  eq(h.job.args[3], "auto")
  contains(h.job.args[5], "/test-home/")
  contains(h.job.args[5], "ggml-base.bin")
  contains(h.job.args[7], "ggml-silero-v6.2.0.bin")
  eq(table.concat(h.job.args, ",", 8), "--max-seconds,240,--backend,auto,--input-device,default,--home,/test-home,--runtime-dir,/runtime,--pulse-server,unix:/runtime/audio")
  eq(#h.job.writes, 0)
  h.job.data = READY:sub(1, 12)
  h:tick()
  eq(#h.job.writes, 0)
  h.job.data = READY:sub(13) .. "\n" .. CAPTURE .. "\n"
  h:tick()
  eq(h.job.writes[1], wire("start"))
  h.job.stderr = "stderr is not protocol"
  h:emit(LEVEL)
  eq(h.widget, "REC 00:12/04:00 -24.0 dBFS [######----]")
  eq(h:cmd("voice"), "Voice transcribing")
  eq(h.job.writes[2], wire("stop"))
  h:emit(RECOGNIZING, RESULT)
  eq(h.job.writes[3], wire("quit"))
  eq(h.widget, "VOICE transcribing...")
  eq(h.editor_calls, 0)
  h:exit()
  contains(h.widget, "VOICE ready: Write the report.")
  eq(h.job.reaps, 1)
  eq(next(h.timers), nil)
  eq(h.editor_calls, 0)
end

function Test_Dictation_PreviewInsertWithoutOverwrite()
  local h = host()
  h.draft = "Existing draft"
  h:record()
  h:recognize()
  -- Commands have no editor rights; auto-submit is not available in this slice.
  contains(h:cmd("voice"), "editor delivery unavailable")
  eq(h.editor_calls, 0)
  h:key("v")
  eq(h.editor_calls, 1)
  eq(h.inserted, "Write the report.")
  eq(h.draft, "Existing draftWrite the report.")
  eq(h.status, "Voice inserted")
  eq(h.widget, nil)
  -- A denied insertion keeps the preview and never changes the draft.
  h.insert_failure = true
  h:record()
  h:recognize()
  h:key("v")
  eq(h.draft, "Existing draftWrite the report.")
  contains(h.widget, "Write the report.")
  contains(h.notices[#h.notices], "insert denied")
  h:key("x")
  eq(h.widget, nil)
end

function Test_Dictation_RejectBadOutcomes()
  local h = host()
  local results = {
    {"Thanks FOR watching!", true, "ok"}, {"Thank you. Thank you!", true, "ok"}, {"«СПАСИБО ЗА ПРОСМОТР!»", true, "ok"},
    {"...?!", true, "ok"}, {"…«,»", true, "ok"}, {"A\tB\000C", true, "ok"},
    {"Bad \237\160\128", true, "ok"}, {"   ", true, "ok"}, {"Not voiced", false, "ok"},
    {"Not voiced", false, "silence"}, {"Not voiced", true, "vad_error"},
    {"Not voiced", true, "capture_incomplete"}, {"Not voiced", true, "stt_error"},
    {string.rep("a", 12289), true, "ok"},
  }
  for _, result in ipairs(results) do
    h:record()
    h:recognize('{"event":"result","text":"' .. result[1] .. '","speech":'
      .. tostring(result[2]) .. ',"reason":"' .. result[3] .. '"}')
    eq(h.widget, nil)
    eq(h.editor_calls, 0)
  end
end

function Test_Dictation_CancelledAndStaleGeneration()
  local h = host()
  h:record()
  h:key("v")
  local _, old_tick = next(h.timers)
  local old = h.job
  h:key("v")
  eq(old.cancelled, true)
  eq(old.reaps, 1)
  eq(h.widget, nil)
  h:record()
  old.data = RESULT .. "\n"
  local widget, timer = h.widget, next(h.timers)
  old_tick()
  eq(h.widget, widget)
  eq(next(h.timers), timer)
  eq(h.editor_calls, 0)
end

function Test_Dictation_LimitConfirmAndCancel()
  local h = host()
  local limit = '{"event":"limit","seconds":5,"bytes":160000}'
  h.settings.max_seconds = 5
  h:record()
  h:emit('{"event":"level","seconds":5,"db":null,"clipping":false}')
  contains(h.widget, "limit reached")
  eq(h:cmd("voice"), "Voice waiting for capture to stop")
  eq(#h.job.writes, 1)
  h:emit(limit)
  h:recognize()
  contains(h.widget, "VOICE ready")
  h:key("x")
  h:record()
  h:emit(limit)
  h:key("x")
  eq(h.job.writes[2], wire("cancel"))
  eq(h.widget, nil)
end

function Test_Dictation_MissingLimitDoesNotRecognize()
  local h = host()
  h.settings.max_seconds = 5
  h:record()
  h:emit('{"event":"level","seconds":5,"db":null,"clipping":false}')
  eq(h:cmd("voice"), "Voice waiting for capture to stop")
  for _ = 1, 19 do h:tick() end
  contains(h.notices[#h.notices], "missing_limit")
  eq(h.job.writes[2], wire("cancel"))
  eq(h.widget, nil)
end

function Test_Dictation_NoPreviewWithoutVerifiedCompletion()
  local h = host()
  local function start()
    h:record()
    h:key("v")
  end
  start()
  h:emit(RECOGNIZING, RESULT, RESULT)
  eq(h.widget, nil)
  h:tick()
  eq(h.job.cancelled, true)
  start()
  h:emit(RECOGNIZING, RESULT)
  h:exit("completed", 2)
  eq(h.widget, nil)
  start()
  h:exit()
  eq(h.widget, nil)
  contains(h.notices[#h.notices], "missing_result")
  start()
  h.job.data = RECOGNIZING .. "\n" .. RESULT
  h:exit()
  contains(h.notices[#h.notices], "incomplete_protocol")
  eq(h.widget, nil)
  eq(h.editor_calls, 0)
end

function Test_Protocol_MalformedTruncatedAndBounded()
  local h = host()
  local cases = {
    function(j) j.data = "NOT JSON\n" end,
    function(j) j.data = '{"event":}\n' end,
    function(j) j.data = string.rep("x", 65537) end,
    function(j) j.data, j.truncated = READY .. "\n", true end,
    function(j) j.data, j.stderr_truncated = READY .. "\n", true end,
    function(j) j.stderr_error = "permission_denied" end,
    function(j) j.read_error = "permission_denied" end,
    function(j) j.data = '{"event":"ready","protocol":2}\n' end,
    function(j) j.data = '{"event":"unexpected"}\n' end,
  }
  for _, fail in ipairs(cases) do
    h:key("v")
    fail(h.job)
    h:tick()
    eq(h.job.cancelled, true)
    eq(h.widget, nil)
    h:tick()
    eq(h.job.reaps, 1)
  end
  eq(h.editor_calls, 0)
end

function Test_Protocol_EarlyExitPreservesHelperCode()
  local h = host()
  h:key("v")
  h.job.data = READY .. '\n{"event":"error","code":"model_missing"}\n'
  h:exit("completed", 1)
  eq(#h.job.writes, 0)
  eq(h.job.reaps, 1)
  eq(h.widget, nil)
  contains(h.notices[#h.notices], "model_missing")
end

function Test_Protocol_WouldBlockRetriesAndFailsClosed()
  local h = host()
  h.writes_blocked = 2
  h:key("v")
  h:emit(READY)
  eq(#h.job.writes, 0)
  h:tick()
  eq(#h.job.writes, 0)
  h:tick()
  eq(h.job.writes[1], wire("start"))
  h:emit(CAPTURE)
  h:recognize()
  contains(h.widget, "VOICE ready")
  h:key("x")
  h.writes_blocked = 100
  h:key("v")
  h:emit(READY)
  for _ = 1, 10 do h:tick() end
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
  h:tick()
  eq(h.job.reaps, 1)
  h.writes_blocked, h.write_failure = 0, "input_closed"
  h:key("v")
  h:emit(READY)
  eq(h.job.cancelled, true)
end

function Test_Session_ChangeAndShutdownClearState()
  local h = host()
  h:record()
  h:recognize()
  ctx.session_id = "session-b"
  event("session_info_changed", {session_id = "session-b", cwd = ctx.workdir})
  eq(h.widget, nil)
  eq(h.editor_calls, 0)
  h:record()
  local _, old_tick = next(h.timers)
  local old = h.job
  ctx.session_id = "session-a"
  event("session_info_changed", {session_id = "session-a", cwd = ctx.workdir})
  eq(old.cancelled, true)
  old.data = RESULT .. "\n"
  old_tick()
  eq(h.widget, nil)
  eq(next(h.timers), nil)
  h:record()
  event("session_shutdown", {})
  eq(h.widget, nil)
  eq(h.job.cancelled, true)
  eq(h.job.reaps, 1)
  eq(next(h.timers), nil)
end

function Test_TTS_FinalOriginalOnlyAndExplicitOff()
  local h = host()
  h:read_on()
  h.settings.tts_engine, h.settings.player = "piper", "pw-play"
  h.settings.language = "auto"
  h.settings.piper_command, h.settings.piper_model = "piper-custom", "/voices/model.onnx"
  h:present(answer("Incomplete"), "failed")
  h:present(answer("Old session"), "completed", "elsewhere")
  h:present(nil)
  h:present("No markers")
  eq(#h.jobs, 0)
  h:present(answer("First reply."))
  eq(h.widget, "VOICE reading")
  eq(table.concat(h.job.args, ","), "tts,--engine,piper,--lang,en,--player,pw-play,--piper-command,piper-custom,--piper-model,/voices/model.onnx,--home,/test-home")
  eq(#h.job.writes, 0)
  h:emit(READY)
  eq(h.speech, "First reply.")
  contains(h.job.writes[1], '"cmd":"speak"')
  eq(h:cmd("say-read", "off"), "Voice reading: off")
  eq(h.job.cancelled, true)
  eq(h.job.writes[2], wire("stop"))
  eq(h.widget, nil)
end

function Test_TTS_ReplacementAndDictationDoNotOverlap()
  local h = host()
  h:read_on()
  h.defer_cancel = true
  h:present(answer("First."))
  h:emit(READY)
  local first = h.job
  h:present(answer("Second."))
  eq(first.cancelled, true)
  h:tick()
  eq(#h.jobs, 1)
  first.status = "cancelled"
  h:tick()
  eq(#h.jobs, 2)
  eq(first.reaps, 1)
  h:emit(READY)
  eq(h.speech, "Second.")
  local second = h.job
  h:key("v")
  eq(second.cancelled, true)
  h:tick()
  eq(#h.jobs, 2)
  second.status = "cancelled"
  h:tick()
  eq(#h.jobs, 3)
  eq(h.job.args[1], "stt")
  h:present(answer("Skipped during capture."))
  eq(#h.jobs, 3)
  eq(h.job.cancelled, nil)
end

function Test_TTS_IgnoresDuplicatePresentationAndExternalOff()
  local h = host()
  h:read_on()
  local payload = {reason = "completed", text = answer("Once."), session_id = ctx.session_id,
    frontend = "fullscreen", turn_id = "turn-one"}
  event("response_presented", payload)
  event("response_presented", payload)
  eq(#h.jobs, 1)
  h:emit(READY)
  eq(h.speech, "Once.")
  h.storage["read-enabled:" .. ctx.workdir] = nil
  h:tick()
  eq(h.job.cancelled, true)
  h:read_on()
  event("response_presented", payload)
  eq(#h.jobs, 1)
end

function Test_TTS_CLIFrontendAndRejectedFrontends()
  local h = host()
  h:read_on()
  for _, frontend in ipairs({"regular", "fullscreen", "line", "cli"}) do
    local before = #h.jobs
    event("response_presented", {reason = "completed", text = answer("Reply " .. frontend .. "."),
      session_id = ctx.session_id, frontend = frontend, turn_id = "turn-" .. frontend})
    eq(#h.jobs, before + 1)
    h:emit(READY)
    eq(h.speech, "Reply " .. frontend .. ".")
    h:emit(DONE)
    h:exit()
  end
  local before = #h.jobs
  for _, frontend in ipairs({"json", "rpc", "tui", "", "CLI"}) do
    event("response_presented", {reason = "completed", text = answer("Ignored."),
      session_id = ctx.session_id, frontend = frontend, turn_id = "bad-" .. frontend})
  end
  eq(#h.jobs, before)
  eq(h.widget, nil)
end

function Test_TTS_BoundedHandoffFailsClosed()
  local h = host()
  h:read_on()
  h.defer_cancel = true
  h:present(answer("Playback."))
  h:key("v")
  for _ = 1, 20 do h:tick() end
  eq(#h.jobs, 1)
  eq(h.widget, nil)
  eq(next(h.timers), nil)
  contains(h.notices[#h.notices], "helper_stop_timeout")
  h:key("v")
  eq(#h.jobs, 1)
  h.job.status = "cancelled"
  h:tick()
  eq(h.job.args[1], "stt")
end

function Test_Settings_DefaultsDenialsAndDoctor()
  local h = host()
  h.settings = {language = "fr", model = "tiny", max_seconds = 4.1, audio_backend = "remote"}
  local summary = h:cmd("voice-settings")
  contains(summary, "Voice settings")
  contains(summary, "language=auto")
  contains(summary, "model=base")
  contains(summary, "max_seconds=240")
  contains(summary, "audio_backend=auto")
  contains(summary, 'Doctor: {"ok":true}')
  local output = h:cmd("say-settings")
  contains(output, "Say settings")
  contains(output, "tts_engine=piper")
  contains(output, 'Doctor: {"ok":true}')
  eq(request_append("context", {step = 0}), nil)
  h.fail_storage = true
  contains(h:cmd("say-read", "on"), "settings_write_failed")
  eq(request_append("context", {step = 0}), nil)
  h.fail_storage = false
  eq(h:cmd("say-read", "toggle"), "Voice reading: on")
  assert(request_append("context", {step = 0}))
  eq(h:cmd("say-read", "off"), "Voice reading: off")
  h.doctor = string.rep("a", 1999) .. "é" .. string.rep("x", 10)
  eq(#h:cmd("voice-settings"):match("Doctor: (.*)$"), 1999)
  eq(h.doctor_calls, 3)
  we.exec.run = function() error("private diagnostic output") end
  local text = h:cmd("voice-settings")
  contains(text, "Doctor: unavailable")
  eq(text:find("private diagnostic output", 1, true), nil)
end

function Test_Settings_ModelPathsAndDevices()
  local h = host()
  h.settings.language, h.settings.model, h.settings.max_seconds = "en", "small", 200
  h.settings.tts_engine, h.settings.player, h.settings.language = "piper", "aplay", "en"
  h.settings.audio_backend, h.settings.input_device, h.settings.output_device = "alsa", "hw:1", "sink0"
  h.settings.voice, h.settings.dictation_shortcut, h.settings.cancel_shortcut = "en-us", "alt+d", "alt+c"
  h.settings.read_shortcut = "alt+r"
  h.settings.model_path, h.settings.vad_model_path = "/models/custom.bin", ""
  h.settings.piper_command, h.settings.piper_model, h.settings.piper_sha256 = "/bin/piper", "/model.onnx", string.rep("a", 64)
  contains(h:cmd("voice"), "starting")
  eq(h.job.args[3], "en")
  eq(h.job.args[5], "/models/custom.bin")
  eq(h.job.args[9], "200")
  eq(h.job.args[11], "alsa")
  eq(h.job.args[13], "hw:1")
  eq(table.concat(h.job.args, ",", 14), "--home,/test-home")
  eq(h.job.opts.timeout_ms, 300000)
  h:cmd("voice-stop")
  contains(h:cmd("voice-settings"), "edit_with=/ext config voice")
  eq(h.settings.language, "en")
end

function Test_Commands_ProbeReadAndStartupDenials()
  local h = host()
  h.start_failure = "quota_exceeded"
  contains(h:cmd("voice"), "quota_exceeded")
  eq(h.widget, nil)
  h.start_failure, h.timer_failure = nil, "permission_denied"
  contains(h:cmd("voice"), "permission_denied")
  eq(h.job.cancelled, true)
  h.timer_failure = nil
  h.secrets.HOME = ""
  contains(h:cmd("voice"), "home_unavailable")
  h.secrets.HOME = "/test-home"
  contains(h:cmd("voice-level"), "starting")
  local saw_probe = false
  for _, arg in ipairs(h.job.args) do if arg == "--probe" then saw_probe = true end end
  eq(saw_probe, true)
  h:emit(READY, CAPTURE, LEVEL)
  contains(h.widget, "-24.0 dBFS")
  eq(h:cmd("voice-level"), "Voice stopped")
  eq(h.job.writes[2], wire("cancel"))
  eq(h.widget, nil)
  h.settings.language = "en"
  eq(h:cmd("say-test"), "VOICE speaking")
  h:emit(READY)
  eq(h.speech, "Hello! This is a test phrase for checking.")
  eq(h:cmd("say-test", "--lang", "fr"), "usage: /say-test [--lang auto|ru|en]")
  eq(h:cmd("say-test"), "VOICE speaking")
  eq(h.job.args[5], "en")
  eq(h.speech, "Hello! This is a test phrase for checking.")
  eq(h:cmd("say-stop"), "Voice stopped")
  eq(h.job.cancelled, true)
  eq(h.editor_calls, 0)
end

function Test_Escape_StopsCaptureAndPlayback()
  local h = host()
  h:record()
  eq(h.shortcuts["escape"](), true)
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
  eq(h.shortcuts["escape"](), false)
  h:cmd("say-test")
  h:emit(READY)
  eq(h.shortcuts["escape"](), true)
  eq(h.job.cancelled, true)
  eq(h.shortcuts["escape"](), false)
  h:record()
  h:recognize()
  eq(h.shortcuts["escape"](), false)
  h:key("v")
  eq(h.inserted, "Write the report.")
end

function Test_Read_ToggleStopsActivePlayback()
  local h = host()
  h:cmd("say-test")
  h:emit(READY)
  eq(h.storage["read-enabled:" .. ctx.workdir], nil)
  h:key("r")
  eq(h.storage["read-enabled:" .. ctx.workdir], true)
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
end

local function argvalue(args, name)
  for index, value in ipairs(args) do
    if value == name then return args[index + 1] end
  end
  return nil
end

function Test_Say_TextLanguageAndChunks()
  local h = host()
  h.settings.tts_engine = "piper"
  h.settings.piper_model, h.settings.piper_sha256 = "/m/ru.onnx", string.rep("a", 64)
  h.settings.piper_model_en, h.settings.piper_sha256_en = "/m/en.onnx", string.rep("b", 64)
  eq(h:cmd("say", "--lang", "en", "Hello", "world"), "VOICE speaking")
  eq(table.concat(h.job.args, ","):find("--engine,piper", 1, true) ~= nil, true)
  eq(argvalue(h.job.args, "--lang"), "en")
  eq(argvalue(h.job.args, "--piper-model"), "/m/ru.onnx")
  eq(argvalue(h.job.args, "--piper-sha256"), string.rep("a", 64))
  eq(argvalue(h.job.args, "--piper-model-en"), "/m/en.onnx")
  eq(argvalue(h.job.args, "--piper-sha256-en"), string.rep("b", 64))
  eq(#h.job.writes, 0)
  h:emit(READY)
  eq(h.speech, "Hello world")
  eq(h.job.writes[1], '{"cmd":"say","text":"Hello world"}\n')
  h:emit('{"event":"chunk","text":"Hello world"}')
  eq(h.notices[#h.notices], "Hello world")
  contains(h.widget, "VOICE speaking: Hello world")
  h:emit(DONE)
  h:exit()
  eq(h.widget, nil)
  eq(next(h.timers), nil)
end

function Test_Say_FileAndUsageAndLanguageDefault()
  local h = host()
  eq(h:cmd("say", "--file", "notes.md"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "auto")
  h:emit(READY)
  eq(h.file, "/workspace/notes.md")
  eq(h.job.writes[1], '{"cmd":"say","file":"/workspace/notes.md"}\n')
  h:key("x")
  eq(h.job.cancelled, true)
  eq(h:cmd("say", "-f", "a.md", "extra"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
  eq(h:cmd("say", "--lang", "fr", "text"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
  eq(h:cmd("say", "--unknown"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
  eq(h:cmd("say", "--file", "a.md", "--file", "b.md"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
  eq(h:cmd("say", "--file", "ok.md"), "VOICE speaking")
  h:emit(READY)
  h:key("x")
end

function Test_Say_NoTextUsesLastAnswerOrDeterministicPhrase()
  local h = host()
  eq(h:cmd("say"), "VOICE speaking")
  h:emit(READY)
  eq(h.speech, "Привет! Это тестовая фраза для проверки.")
  h:key("x")
  h.settings.language = "en"
  eq(h:cmd("say"), "VOICE speaking")
  h:emit(READY)
  eq(h.speech, "Hello! This is a test phrase for checking.")
  h:key("x")
  h.settings.language = "ru"
  h:present(answer("Последний ответ."))
  eq(h:cmd("say"), "VOICE speaking")
  h:emit(READY)
  eq(h.speech, "Последний ответ.")
  h:emit('{"event":"chunk","text":"Последний ответ."}')
  eq(h.notices[#h.notices], "Последний ответ.")
  h:emit(DONE)
  h:exit()
end

function Test_Say_MixedLanguageAndLangFlag()
  local h = host()
  eq(h:cmd("say", "--lang", "ru", "Привет", "Denis"), "VOICE speaking")
  local saw = false
  for _, arg in ipairs(h.job.args) do if arg == "--lang-switch" then saw = true end end
  eq(saw, false)
  h:emit(READY)
  eq(h.speech, "Привет Denis")
  h:key("x")
  eq(h:cmd("say", "--lang", "mixed", "Привет", "Denis"), "VOICE speaking")
  local enabled, lang = false, nil
  for index, arg in ipairs(h.job.args) do
    if arg == "--lang-switch" then enabled = true end
    if arg == "--lang" then lang = h.job.args[index + 1] end
  end
  eq(enabled, true)
  eq(lang, "auto")
  h:emit(READY)
  eq(h.speech, "Привет Denis")
  h:key("x")
  -- default language comes from the voice setting
  h.settings.language = "auto"
  eq(h:cmd("say", "Hello", "world"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "auto")
  h:emit(READY)
  h:key("x")
  h.settings.language = "en"
  eq(h:cmd("say", "Hello"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "en")
  h:emit(READY)
  h:key("x")
  eq(h:cmd("say", "--lang", "fr", "text"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
end

function Test_Say_LangSettingAndPriority()
  local h = host()
  eq(h:cmd("say-lang"), "Say lang: auto")
  eq(h:cmd("say-lang", "mixed"), "Say lang: mixed")
  eq(h.settings.say_language, "mixed")
  eq(h:cmd("say-lang", "ru"), "Say lang: ru")
  eq(h.settings.say_language, "ru")
  eq(h:cmd("say-lang", "bogus"), "usage: /say-lang [auto|ru|en|mixed]")
  eq(h:cmd("say-lang", "auto", "extra"), "usage: /say-lang [auto|ru|en|mixed]")
  -- saved mixed enables the two-voice tandem without --lang
  h.settings.say_language = "mixed"
  eq(h:cmd("say", "Привет", "Denis"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "auto")
  local switch = false
  for _, arg in ipairs(h.job.args) do if arg == "--lang-switch" then switch = true end end
  eq(switch, true)
  h:emit(READY)
  h:key("x")
  -- an explicit --lang takes priority over the saved say_language
  eq(h:cmd("say", "--lang", "en", "Hello"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "en")
  switch = false
  for _, arg in ipairs(h.job.args) do if arg == "--lang-switch" then switch = true end end
  eq(switch, false)
  h:emit(READY)
  h:key("x")
  -- saved ru overrides the shared voice-lang for output only
  h.settings.say_language = "ru"
  h.settings.language = "en"
  eq(h:cmd("say", "Привет"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "ru")
  h:emit(READY)
  h:key("x")
  -- saved auto follows the shared voice-lang
  h.settings.say_language = "auto"
  eq(h:cmd("say", "Hello"), "VOICE speaking")
  eq(argvalue(h.job.args, "--lang"), "en")
  h:emit(READY)
  h:key("x")
  -- auto reading answers honours the saved mixed tandem
  h.settings.say_language = "mixed"
  h.settings.language = "ru"
  h:read_on()
  h:present(answer("Answer."))
  eq(argvalue(h.job.args, "--lang"), "auto")
  switch = false
  for _, arg in ipairs(h.job.args) do if arg == "--lang-switch" then switch = true end end
  eq(switch, true)
  h:emit(READY)
  h:emit(DONE)
  h:exit()
end

function Test_Say_EscapeStopsPlayback()
  local h = host()
  eq(h:cmd("say", "Long phrase"), "VOICE speaking")
  h:emit(READY)
  eq(h.shortcuts["escape"](), true)
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
end

function Test_Say_ChunkIgnoredDuringAnswerReading()
  local h = host()
  h:read_on()
  h:present(answer("Answer."))
  h:emit(READY)
  eq(h.speech, "Answer.")
  h:emit('{"event":"chunk","text":"Unexpected."}')
  eq(#h.jobs, 1)
  contains(h.notices[#h.notices] or "", "unexpected_event")
end

function Test_VoiceVoice_ListAndSelectPiper()
  local h = host()
  h.settings.tts_engine = "piper"
  h.settings.piper_model, h.settings.piper_sha256 = "/voices/ru_RU-denis-medium.onnx", string.rep("a", 64)
  h.settings.piper_voice_dir = "/voices"
  h.voices_raw = '{"ok":true,"voices":[{"name":"ru_RU-denis-medium","lang":"ru"},{"name":"en_US-ljspeech-medium","lang":"en"}]}'
  h.voices_selected = '{"ok":true,"name":"en_US-ljspeech-medium","lang":"en","path":"/voices/en_US-ljspeech-medium.onnx","sha256":"' .. string.rep("b", 64) .. '"}'
  h.voice_decode = {
    [h.voices_raw] = {ok = true, voices = {
      {name = "ru_RU-denis-medium", lang = "ru"}, {name = "en_US-ljspeech-medium", lang = "en"}}},
    [h.voices_selected] = {ok = true, name = "en_US-ljspeech-medium", lang = "en",
      path = "/voices/en_US-ljspeech-medium.onnx", sha256 = string.rep("b", 64)},
  }
  local listed = h:cmd("say-list")
  contains(listed, "ru_RU-denis-medium (ru)")
  contains(listed, "en_US-ljspeech-medium (en)")
  eq(h.voice_args[1], "voices")
  eq(h.voice_args[5], "/voices")
  eq(h:cmd("say-select", "en_US-ljspeech-medium"), "Voice: en_US-ljspeech-medium (en)")
  eq(h.settings.piper_model_en, "/voices/en_US-ljspeech-medium.onnx")
  eq(h.settings.piper_sha256_en, string.rep("b", 64))
  eq(h.settings.tts_engine, "piper")
  h.voices_selected = '{"ok":true,"name":"ru_RU-denis-medium","lang":"ru","path":"/voices/ru_RU-denis-medium.onnx","sha256":"' .. string.rep("c", 64) .. '"}'
  h.voice_decode[h.voices_selected] = {ok = true, name = "ru_RU-denis-medium", lang = "ru",
    path = "/voices/ru_RU-denis-medium.onnx", sha256 = string.rep("c", 64)}
  eq(h:cmd("say-select", "--lang", "ru", "ru_RU-denis-medium"), "Voice: ru_RU-denis-medium (ru)")
  eq(h.settings.piper_model, "/voices/ru_RU-denis-medium.onnx")
  eq(h.settings.piper_sha256, string.rep("c", 64))
  eq(h:cmd("say-select", "--lang", "fr", "x"), "usage: /say-select [--lang ru|en] NAME")
  h.voices_failure = "voice_dir_missing"
  eq(h:cmd("say-list"), "Voice: voice_dir_missing")
  h.voices_failure = nil
  eq(h:cmd("say-select", "bad/name"), "usage: /say-select [--lang ru|en] NAME")
  h.settings.tts_engine = "espeak"
  h.voices_selected = '{"ok":true,"name":"ru_RU-valya-medium","lang":"ru","path":"/voices/ru_RU-valya-medium.onnx","sha256":"' .. string.rep("d", 64) .. '"}'
  h.voice_decode[h.voices_selected] = {ok = true, name = "ru_RU-valya-medium", lang = "ru",
    path = "/voices/ru_RU-valya-medium.onnx", sha256 = string.rep("d", 64)}
  eq(h:cmd("say-select", "ru_RU-valya-medium"), "Voice: ru_RU-valya-medium (ru)")
  eq(h.settings.piper_model, "/voices/ru_RU-valya-medium.onnx")
  eq(h.settings.piper_sha256, string.rep("d", 64))
  eq(h.settings.tts_engine, "piper")
end

function Test_SaySelect_Completion()
  local h = host()
  h.settings.tts_engine = "piper"
  h.settings.piper_voice_dir = "/voices"
  h.voices_raw = '{"ok":true,"voices":[{"name":"ru_RU-denis-medium","lang":"ru"},{"name":"en_US-ljspeech-medium","lang":"en"}]}'
  h.voice_decode = {[h.voices_raw] = {ok = true, voices = {
    {name = "ru_RU-denis-medium", lang = "ru"}, {name = "en_US-ljspeech-medium", lang = "en"}}}}
  local select
  for _, item in ipairs(h.reg.commands) do
    if item.name == "say-select" then select = item.completion end
  end
  eq(type(select), "function")
  local out = select({args = {}, prefix = ""})
  eq(out[1], "--lang")
  eq(out[2].name, "ru_RU-denis-medium")
  eq(out[2].description, "ru")
  eq(out[3].name, "en_US-ljspeech-medium")
  out = select({args = {"--lang", "ru"}, prefix = ""})
  eq(#out, 1)
  eq(out[1].name, "ru_RU-denis-medium")
  out = select({args = {"--lang"}, prefix = ""})
  eq(table.concat(out, ","), "ru,en")
  out = select({args = {"--lang", "ru", "x"}, prefix = ""})
  eq(#out, 0)
  out = select({args = {"ru_RU-denis-medium"}, prefix = ""})
  eq(#out, 0)
  h.settings.tts_engine = "espeak"
  out = select({args = {}, prefix = ""})
  eq(out[1], "--lang")
  eq(out[2].name, "ru_RU-denis-medium")
  eq(out[3].name, "en_US-ljspeech-medium")
  h.voices_failure = "voice_dir_missing"
  out = select({args = {}, prefix = ""})
  eq(#out, 0)
  h.voices_failure = nil
  h.settings.tts_engine = "piper"
end

function Test_VoiceVoice_EspeakAndErrors()
  local h = host()
  h.settings.tts_engine = "espeak"
  h.voices_failure = "voice_dir_missing"
  eq(h:cmd("say-list"), "Voice: espeak voice=default; use /say-select NAME or /ext config voice voice NAME")
  eq(h:cmd("say-select", "en-us"), "Voice: espeak voice en-us")
  eq(h.settings.voice, "en-us")
  eq(h:cmd("say-select", "bad/name"), "usage: /say-select [--lang ru|en] NAME")
  h.fail_settings = true
  eq(h:cmd("say-select", "ru"), "Voice: settings_write_failed")
end

function Test_VoiceAndSay_SubcommandsSettingsAndUsage()
  local h = host()
  eq(h:cmd("voice-settings", "extra"), "usage: /voice-settings")
  eq(h:cmd("voice-level", "extra"), "usage: /voice-level")
  eq(h:cmd("voice-stop"), "Voice: nothing recording")
  eq(h:cmd("say-stop"), "Say: nothing playing")
  eq(h:cmd("voice-lang"), "Voice lang: auto")
  eq(h:cmd("voice-lang", "auto"), "Voice lang: auto")
  eq(h.settings.language, "auto")
  eq(h:cmd("voice-lang", "en"), "Voice lang: en")
  eq(h.settings.language, "en")
  eq(h:cmd("voice-lang", "fr"), "usage: /voice-lang [auto|ru|en]")
  eq(h:cmd("voice-model"), "Voice model: base")
  eq(h:cmd("voice-model", "small"), "Voice model: small")
  eq(h.settings.model, "small")
  eq(h:cmd("voice-model", "tiny"), "usage: /voice-model [base|small]")
  eq(h:cmd("say-engine"), "Say engine: piper")
  eq(h:cmd("say-engine", "espeak"), "Say engine: espeak")
  eq(h.settings.tts_engine, "espeak")
  eq(h:cmd("say-engine", "piper"), "Say engine: piper")
  eq(h.settings.tts_engine, "piper")
  eq(h:cmd("say-engine", "bogus"), "usage: /say-engine [espeak|piper]")
  eq(h:cmd("say-player"), "Say player: paplay")
  eq(h:cmd("say-player", "aplay"), "Say player: aplay")
  eq(h.settings.player, "aplay")
  eq(h:cmd("say-player", "bogus"), "usage: /say-player [paplay|aplay|pw-play]")
  eq(h:cmd("say-test", "extra"), "usage: /say-test [--lang auto|ru|en]")
  eq(h:cmd("say-list", "extra"), "usage: /say-list")
  eq(h:cmd("say-settings", "extra"), "usage: /say-settings")
  eq(h:cmd("say-stop", "extra"), "usage: /say-stop")
  eq(h:cmd("voice-stop", "extra"), "usage: /voice-stop")
end

function Test_Say_OutFile()
  local h = host()
  eq(h:cmd("say", "--out", "audio.wav", "Hello"), "VOICE speaking")
  h:emit(READY)
  eq(h.out, "/workspace/audio.wav")
  contains(h.job.writes[1], '"out":"/workspace/audio.wav"')
  contains(h.job.writes[1], '"cmd":"say"')
  eq(h.speech, "Hello")
  h:key("x")
  for _, flag in ipairs({"-out", "--wav", "-wav", "-o"}) do
    eq(h:cmd("say", flag, "clip.wav", "Hi"), "VOICE speaking")
    h:emit(READY)
    eq(h.out, "/workspace/clip.wav")
    contains(h.job.writes[1], '"out":"/workspace/clip.wav"')
    h:key("x")
  end
  eq(h:cmd("say", "--out"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
  eq(h:cmd("say", "--out", "a.wav", "--out", "b.wav", "x"), "usage: /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]")
end

function Test_Shortcuts_ListSetResetAndValidation()
  local h = host()
  local listed = h:cmd("voice-shortcuts")
  contains(listed, "Voice shortcuts: dictation=alt+v cancel=alt+x read=alt+r")
  contains(listed, "Defaults: dictation=alt+v cancel=alt+x read=alt+r")
  contains(listed, "Escape is the fixed TUI interrupt key and is not configurable.")
  contains(listed, "/voice-shortcuts-wizard")
  eq(h:cmd("voice-shortcuts", "dictation"), "Voice shortcut dictation: alt+v")
  eq(h:cmd("voice-shortcuts", "dictation", "Alt+D"), "Voice shortcuts: dictation=alt+d cancel=alt+x read=alt+r (restart TUI to apply)")
  eq(h.settings.dictation_shortcut, "alt+d")
  eq(h:cmd("voice-shortcuts", "read", "alt+d"), "Voice shortcuts: duplicate of dictation")
  eq(h:cmd("voice-shortcuts", "read", "shift+x"), "Voice shortcuts: invalid key (use ctrl+[a-z] or alt+[a-z])")
  eq(h:cmd("voice-shortcuts", "bogus", "alt+z"), "usage: /voice-shortcuts [NAME [KEY]|reset|--defaults]")
  eq(h:cmd("voice-shortcuts", "reset"), "Voice shortcuts: defaults restored (restart TUI to apply)")
  eq(h.settings.dictation_shortcut, "alt+v")
  eq(h:cmd("voice-shortcuts", "--defaults"), "Voice shortcuts: defaults restored (restart TUI to apply)")
  h.settings.cancel_shortcut = "Alt+C"
  eq(h:cmd("voice-shortcuts", "cancel"), "Voice shortcut cancel: alt+c")
  h.fail_settings = true
  eq(h:cmd("voice-shortcuts", "read", "alt+y"), "Voice shortcuts: settings_write_failed")
end

function Test_ShortcutsWizard()
  local h = host()
  contains(h:cmd("voice-shortcuts-wizard"), "Voice shortcuts wizard 1/3: dictation (current alt+v)")
  eq(h:cmd("voice-shortcuts-wizard", "alt+x"), "Voice shortcuts: duplicate of cancel")
  eq(h:cmd("voice-shortcuts-wizard", "bad"), "Voice shortcuts: invalid key (use ctrl+[a-z] or alt+[a-z])")
  contains(h:cmd("voice-shortcuts-wizard", "alt+d"), "Voice shortcuts wizard 2/3: cancel (current alt+x)")
  contains(h:cmd("voice-shortcuts-wizard", "skip"), "Voice shortcuts wizard 3/3: read (current alt+r)")
  eq(h:cmd("voice-shortcuts-wizard", "ctrl+y"), "Voice shortcuts saved: dictation=alt+d cancel=alt+x read=ctrl+y (restart TUI to apply)")
  eq(h.settings.dictation_shortcut, "alt+d")
  eq(h.settings.cancel_shortcut, "alt+x")
  eq(h.settings.read_shortcut, "ctrl+y")
  contains(h:cmd("voice-shortcuts-wizard"), "1/3: dictation (current alt+d)")
  eq(h:cmd("voice-shortcuts-wizard", "cancel"), "Voice shortcuts wizard cancelled")
  eq(h:cmd("voice-shortcuts-wizard", "alt+z"), "usage: /voice-shortcuts-wizard [KEY|skip|cancel]")
end

function Test_Dictation_ShortcutFinishAutoSubmitsEmptyEditor()
  local h = host()
  h.submit_enabled = true
  h:record()
  h:recognize()
  eq(h.submit_calls, 1)
  eq(h.submit_text, "Write the report.")
  eq(h.submit_status[h.submit_id], "pending")
  contains(h.widget, "VOICE ready: Write the report. (delivering; Esc cancel)")
  eq(h.status, "Voice delivering")
  h.submit_status[h.submit_id] = "submitted"
  h:tick()
  eq(h.widget, nil)
  eq(h.status, "Voice sent")
  eq(h.notices[#h.notices], nil)
end

function Test_Dictation_AutoSubmitCancelledReturnsPreview()
  local h = host()
  h.submit_enabled = true
  h:record()
  h:recognize()
  h.submit_status[h.submit_id] = "cancelled"
  h:tick()
  contains(h.widget, "VOICE ready: Write the report. (Alt+V to insert)")
  eq(h.status, "Voice result ready")
  eq(h.notices[#h.notices], "Voice: delivery cancelled")
  h:key("v")
  eq(h.inserted, "Write the report.")
end

function Test_Dictation_AutoDeliveryInsertsIntoDraft()
  local h = host()
  h.submit_enabled = true
  h:record()
  h:recognize()
  h.submit_status[h.submit_id] = "inserted"
  h:tick()
  eq(h.widget, nil)
  eq(h.status, "Voice inserted")
  eq(h.pending_text, nil)
end

function Test_Dictation_AutoDeliveryFailedKeepsPreview()
  local h = host()
  h.submit_enabled = true
  h:record()
  h:recognize()
  h.submit_status[h.submit_id] = "failed"
  h:tick()
  contains(h.widget, "VOICE ready: Write the report. (Alt+V to insert)")
  eq(h.status, "Voice result ready")
  eq(h.notices[#h.notices], "Voice: delivery failed")
end

function Test_Dictation_EscapeCancelsQueuedSubmit()
  local h = host()
  h.submit_enabled = true
  h:record()
  h:recognize()
  local id = h.submit_id
  eq(h.shortcuts["escape"](), true)
  eq(h.submit_status[id], "cancelled")
  eq(h.widget, nil)
  eq(h.status, "Voice stopped")
  eq(h.submit_calls, 1)
  eq(h.jobs[#h.jobs].cancelled, nil)
end

function Test_Dictation_CommandStopDoesNotSubmit()
  local h = host()
  h.submit_enabled = true
  contains(h:cmd("voice"), "VOICE starting")
  h:emit(READY, CAPTURE)
  h:cmd("voice")
  h:emit(RECOGNIZING, RESULT)
  h:exit()
  eq(h.submit_calls or 0, 0)
  contains(h.widget, "VOICE ready: Write the report. (Alt+V to insert)")
end

local function has_arg(args, name)
  for _, value in ipairs(args) do if value == name then return true end end
  return false
end

local function no_notice_contains(h, part)
  for _, text in ipairs(h.notices) do
    assert(not tostring(text):find(part, 1, true), "unexpected notice containing " .. part .. ": " .. tostring(text))
  end
end

function Test_Transcribe_UsageErrorsDoNotStartHelper()
  local h = host()
  local usage = "usage: /transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE"
  eq(h:cmd("transcribe"), usage)
  eq(h:cmd("transcribe", "--unknown", "/tmp/a.wav"), usage)
  eq(h:cmd("transcribe", "/tmp/a.wav", "/tmp/b.wav"), usage)
  eq(h:cmd("transcribe", "/tmp/a.mp3"), usage)
  eq(h:cmd("transcribe", "--lang", "fr", "/tmp/a.wav"), usage)
  eq(h:cmd("transcribe", "--model", "tiny", "/tmp/a.wav"), usage)
  eq(h:cmd("transcribe", "--out", "/tmp/a.wav", "/tmp/a.wav"), "Voice: output equals input")
  eq(h:cmd("transcribe", "--out"), usage)
  eq(h:cmd("transcribe", "--out", "/tmp/b.txt"), usage)
  eq(h:cmd("transcribe", "/tmp/" .. string.rep("a", 4100) .. ".wav"), usage)
  eq(h:cmd("transcribe", "/tmp/bad\1.wav"), usage)
  eq(#h.jobs, 0)
  eq(h.widget, nil)
end

function Test_Transcribe_SuccessFlowAndHelperContract()
  local h = host()
  eq(h:cmd("transcribe", "--out", "/tmp/out.txt", "/tmp/audio.wav"), "VOICE transcribing")
  eq(#h.jobs, 1)
  local args = h.job.args
  eq(args[1], "transcribe")
  eq(argvalue(args, "--lang"), "auto")
  eq(argvalue(args, "--model-path"), "/test-home/.cache/we-voice/ggml-base.bin")
  eq(argvalue(args, "--vad-model"), "/test-home/.cache/we-voice/ggml-silero-v6.2.0.bin")
  eq(argvalue(args, "--home"), "/test-home")
  eq(h.job.opts.timeout_ms, 300000)
  for _, flag in ipairs({"--player", "--engine", "--backend", "--input-device", "--output-device",
    "--max-seconds", "--probe", "--output-dir", "--voice"}) do
    eq(has_arg(args, flag), false)
  end
  eq(args[1] == "tts" or args[1] == "stt", false)
  eq(#h.job.writes, 0)
  h:emit(READY)
  eq(h.job.writes[1], '{"cmd":"transcribe","file":"/tmp/audio.wav","out":"/tmp/out.txt"}\n')
  h:emit('{"event":"progress","stage":"decode","percent":0}')
  eq(h.widget, "TRANSCRIBE decode 0%")
  h:emit('{"event":"progress","stage":"decode","percent":100}')
  eq(h.widget, "TRANSCRIBE decode 100%")
  h:emit('{"event":"progress","stage":"transcribe","percent":50}')
  eq(h.widget, "TRANSCRIBE transcribe 50%")
  h:emit('{"event":"done","path":"/tmp/out.txt","bytes":123,"chars":100}')
  eq(h.widget, nil)
  eq(h.status, "Transcribed: /tmp/out.txt (123 B)")
  eq(h.notices[#h.notices], "Transcribed: /tmp/out.txt (123 B)")
  eq(h.editor_calls, 0)
  eq(h.submit_calls, nil)
  eq(h.pending_text, nil)
  h:exit()
  eq(h.widget, nil)
  eq(next(h.timers), nil)
  eq(h.editor_calls, 0)
end

function Test_Transcribe_DefaultsOverridesAndResolvedPaths()
  local h = host()
  eq(h:cmd("transcribe", "/workspace/a.wav"), "VOICE transcribing")
  eq(argvalue(h.job.args, "--lang"), "auto")
  eq(argvalue(h.job.args, "--model-path"), "/test-home/.cache/we-voice/ggml-base.bin")
  h:emit(READY)
  eq(h.job.writes[1], '{"cmd":"transcribe","file":"/workspace/a.wav","out":"/workspace/a.txt"}\n')
  h:key("x")
  eq(h.widget, nil)
  eq(h:cmd("transcribe", "--model", "small", "--lang", "en", "sub/b.flac"), "VOICE transcribing")
  eq(argvalue(h.job.args, "--lang"), "en")
  eq(argvalue(h.job.args, "--model-path"), "/test-home/.cache/we-voice/ggml-small.bin")
  h:emit(READY)
  eq(h.job.writes[1], '{"cmd":"transcribe","file":"/workspace/sub/b.flac","out":"/workspace/sub/b.txt"}\n')
  h:key("x")
  h.settings.model, h.settings.model_path = "base", "/models/custom-base.bin"
  h.settings.vad_model_path = "/models/custom-vad.bin"
  eq(h:cmd("transcribe", "--model", "base", "~/rec/audio.WAV"), "VOICE transcribing")
  eq(argvalue(h.job.args, "--model-path"), "/models/custom-base.bin")
  eq(argvalue(h.job.args, "--vad-model"), "/models/custom-vad.bin")
  h:emit(READY)
  eq(h.job.writes[1], '{"cmd":"transcribe","file":"/test-home/rec/audio.WAV","out":"/test-home/rec/audio.txt"}\n')
  h:key("x")
  h.settings.model = "small"
  eq(h:cmd("transcribe", "--model", "base", "--", "a.wav"), "VOICE transcribing")
  eq(argvalue(h.job.args, "--model-path"), "/test-home/.cache/we-voice/ggml-base.bin")
  h:emit(READY)
  eq(h.job.writes[1], '{"cmd":"transcribe","file":"/workspace/a.wav","out":"/workspace/a.txt"}\n')
  h:key("x")
end

function Test_Transcribe_CancelEscapeAndLateEventsAreIgnored()
  local h = host()
  h.defer_cancel = true
  eq(h:cmd("transcribe", "--out", "/tmp/out.txt", "/tmp/a.wav"), "VOICE transcribing")
  h:emit(READY)
  local job = h.job
  eq(h:cmd("voice-stop"), "Voice stopped")
  eq(job.cancelled, true)
  eq(job.writes[#job.writes], wire("cancel"))
  eq(h.widget, nil)
  job.data = '{"event":"progress","stage":"transcribe","percent":50}\n'
    .. '{"event":"done","path":"/tmp/out.txt","bytes":5,"chars":5}\n'
  h:tick()
  eq(h.widget, nil)
  eq(h.status, nil)
  no_notice_contains(h, "Transcribed:")
  job.status = "cancelled"
  h:tick()
  eq(next(h.timers), nil)
  eq(h.status, nil)
  h.defer_cancel = nil
  eq(h:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h:emit(READY)
  eq(h.shortcuts["escape"](), true)
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
  eq(h:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h:emit(READY)
  h:key("x")
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
end

function Test_Transcribe_InvalidFramesAndHelperErrorFailClosed()
  local h = host()
  eq(h:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h:emit(READY)
  h:emit('{"event":"progress","stage":"bogus","percent":10}')
  eq(h.job.cancelled, true)
  eq(h.widget, nil)
  contains(h.notices[#h.notices], "invalid_progress")
  local h2 = host()
  eq(h2:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h2:emit(READY)
  h2:emit('{"event":"progress","stage":"decode","percent":50,"extra":true}')
  eq(h2.job.cancelled, true)
  eq(h2.widget, nil)
  contains(h2.notices[#h2.notices], "unexpected_field")
  local h3 = host()
  eq(h3:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h3:emit(READY)
  h3:emit('{"event":"progress","stage":"decode","percent":101}')
  eq(h3.job.cancelled, true)
  contains(h3.notices[#h3.notices], "invalid_progress")
  local h4 = host()
  eq(h4:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h4:emit(READY)
  h4:emit('{"event":"error","code":"decode_failed"}')
  eq(h4.job.cancelled, true)
  eq(h4.widget, nil)
  eq(h4.status, nil)
  contains(h4.notices[#h4.notices], "decode_failed")
  no_notice_contains(h4, "Transcribed:")
  local h5 = host()
  eq(h5:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h5:emit(READY)
  h5:emit('{"event":"done","path":"/tmp/a.txt","bytes":-1,"chars":1}')
  eq(h5.job.cancelled, true)
  eq(h5.widget, nil)
  contains(h5.notices[#h5.notices], "invalid_done")
  no_notice_contains(h5, "Transcribed:")
end

function Test_Transcribe_VoiceIsBusyWhileTranscribing()
  local h = host()
  eq(h:cmd("transcribe", "/tmp/a.wav"), "VOICE transcribing")
  h:emit(READY)
  local job = h.job
  eq(h:cmd("voice"), "Voice busy")
  eq(#h.jobs, 1)
  eq(job.cancelled, nil)
  eq(h:cmd("say", "text"), "Voice busy")
  eq(h:cmd("voice-level"), "Voice busy")
  eq(job.cancelled, nil)
  eq(h:cmd("voice-stop"), "Voice stopped")
  eq(job.cancelled, true)
  eq(h.widget, nil)
end

-- EOF: "main_test.lua"
