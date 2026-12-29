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
  local h = {jobs = {}, shortcuts = {}, renderers = {}, settings = {}, notices = {}, timers = {},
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
        eq(args[1], "doctor")
        h.doctor_calls = h.doctor_calls + 1
        h.doctor_args = args
        return h.doctor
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
      decode = decode,
      encode = function(value)
        eq(value.cmd, "speak")
        h.speech = value.text
        local slash = string.char(92)
        local escapes = {['"'] = slash .. '"', [slash] = slash .. slash,
          [string.char(10)] = slash .. "n", [string.char(9)] = slash .. "t"}
        local escaped = value.text:gsub('.', function(char) return escapes[char] or char end)
        return '{"cmd":"speak","text":"' .. escaped .. '"}'
      end,
    },
    log = function() error("voice must not log") end,
  }
  h.reg = register()
  function h:cmd(name, arg) return invoke("command:" .. name, {args = {arg}}) end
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
  eq(table.concat(names, ","), "voice,voice-stop,voice-read,voice-settings,voice-test-level,voice-test-read")
  eq(table.concat(h.reg.hooks, ","), "response_presented,agent_start,session_start,session_info_changed,session_shutdown")
  for _, key in ipairs({"v", "x", "r"}) do eq(type(h.shortcuts["alt+" .. key]), "function") end
  eq(type(h.renderers.assistant_markdown), "function")
  eq(#register().commands, 6)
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
  h.settings.read_enabled = true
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
  h.settings.read_enabled = true
  h:present(original)
  h:emit(READY)
  eq(h.speech, "Проверено.")
  eq(h.job.args[5], "ru")
end

function Test_VoiceV1_FailClosed()
  local h = host()
  h.settings.read_enabled = true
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
  eq(h:cmd("voice-read", "status"), "Voice reading: off")
  eq(h:cmd("voice-read", "on"), "Voice reading: on")
  eq(h.settings.read_enabled, true)
  eq(request_append("context", {step = 1}), nil)
  eq(request_append("input", {step = 0}), nil)
  eq(request_append("context", {}), nil)
  contains(request_append("context", {step = 0}).append, "Включено озвучивание.")
  h.settings.read_language = "en"
  local english = request_append("context", {step = 0}).append
  contains(english, "Spoken playback is on. Use voice-v1 for the final answer only.")
  eq(english:sub(-#"without markers or speech."), "without markers or speech.")
  h:key("r")
  eq(h.status, "Voice reading: off")
  eq(request_append("context", {step = 0}), nil)
  h:present(answer("Off again."))
  eq(#h.jobs, 0)
end

function Test_Dictation_SplitFramesAndCleanExit()
  local h = host()
  h.secrets.XDG_RUNTIME_DIR = "/runtime"
  h.secrets.PULSE_SERVER = "unix:/runtime/audio"
  eq(h:cmd("voice"), "VOICE starting")
  eq(h.job.args[1], "stt")
  eq(h.job.args[2], "--lang")
  eq(h.job.args[3], "ru")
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
  h.settings.read_enabled, h.settings.tts_engine, h.settings.player = true, "piper", "pw-play"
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
  eq(h:cmd("voice-read", "off"), "Voice reading: off")
  eq(h.job.cancelled, true)
  eq(h.job.writes[2], wire("stop"))
  eq(h.widget, nil)
end

function Test_TTS_ReplacementAndDictationDoNotOverlap()
  local h = host()
  h.settings.read_enabled, h.defer_cancel = true, true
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
  h.settings.read_enabled = true
  local payload = {reason = "completed", text = answer("Once."), session_id = ctx.session_id,
    frontend = "fullscreen", turn_id = "turn-one"}
  event("response_presented", payload)
  event("response_presented", payload)
  eq(#h.jobs, 1)
  h:emit(READY)
  eq(h.speech, "Once.")
  h.settings.read_enabled = false
  h:tick()
  eq(h.job.cancelled, true)
  h.settings.read_enabled = true
  event("response_presented", payload)
  eq(#h.jobs, 1)
end

function Test_TTS_BoundedHandoffFailsClosed()
  local h = host()
  h.settings.read_enabled, h.defer_cancel = true, true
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
  h.settings = {language = "fr", model = "tiny", max_seconds = 4.1, read_enabled = "true", audio_backend = "remote"}
  local summary = h:cmd("voice-settings")
  contains(summary, "language=ru")
  contains(summary, "model=base")
  contains(summary, "max_seconds=240")
  contains(summary, "read_enabled=false")
  contains(summary, "audio_backend=auto")
  contains(summary, 'Doctor: {"ok":true}')
  eq(request_append("context", {step = 0}), nil)
  h.fail_settings = true
  contains(h:cmd("voice-read", "on"), "settings_write_failed")
  eq(request_append("context", {step = 0}), nil)
  we.settings.set = nil
  eq(h:cmd("voice-read", "toggle"), "Voice reading: on")
  assert(request_append("context", {step = 0}))
  eq(h:cmd("voice-read", "off"), "Voice reading: off")
  h.doctor = string.rep("a", 1999) .. "é" .. string.rep("x", 10)
  eq(#h:cmd("voice-settings"):match("Doctor: (.*)$"), 1999)
  eq(h.doctor_calls, 2)
  we.exec.run = function() error("private diagnostic output") end
  local text = h:cmd("voice-settings")
  contains(text, "Doctor: unavailable")
  eq(text:find("private diagnostic output", 1, true), nil)
end

function Test_Settings_ModelPathsAndDevices()
  local h = host()
  h.settings.language, h.settings.model, h.settings.max_seconds = "en", "small", 200
  h.settings.tts_engine, h.settings.player, h.settings.read_language = "piper", "aplay", "en"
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
  contains(h:cmd("voice-test-level"), "starting")
  local saw_probe = false
  for _, arg in ipairs(h.job.args) do if arg == "--probe" then saw_probe = true end end
  eq(saw_probe, true)
  h:emit(READY, CAPTURE, LEVEL)
  contains(h.widget, "-24.0 dBFS")
  eq(h:cmd("voice-test-level"), "Voice stopped")
  eq(h.job.writes[2], wire("cancel"))
  eq(h.widget, nil)
  h.settings.language = "en"
  eq(h:cmd("voice-test-read"), "VOICE test")
  h:emit(READY)
  eq(h.speech, "Voice check.")
  eq(h:cmd("voice-test-read"), "Voice busy")
  eq(h:cmd("voice-stop"), "Voice stopped")
  eq(h.job.cancelled, true)
  eq(h.editor_calls, 0)
end

-- EOF: "main_test.lua"
