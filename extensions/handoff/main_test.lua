-- File: "main_test.lua"

-- In-memory host stubs for the handoff extension tests. Each test runs in a
-- fresh Lua VM, so creating stubs per test keeps state isolated.

---handoff_stub installs in-memory session, model, fs, time and settings stubs.
---@param options table|nil Optional messages, summary, model ref and error injection.
---@return table Stub state with written files and recorded model requests.
local function handoff_stub(options)
  local cfg = options or {}
  local state = {
    files = {},
    requests = {},
    messages = cfg.messages or {
      {role = "user", content = "Fix the parser and run the gates"},
      {role = "assistant", content = "Fixed internal/parser.go and ran make check"},
    },
    summary = cfg.summary or "## What was done\n- fixed internal/parser.go",
    model = cfg.model or "test/model",
    max_messages = cfg.max_messages,
  }

  ---session_messages returns the stub session messages or raises.
  ---@return table[] Session messages of the stub session.
  local function session_messages()
    if cfg.session_error ~= nil then
      error(cfg.session_error)
    end
    return state.messages
  end

  ---model_complete records the request and returns the stub summary.
  ---@param messages table[] Request messages passed by the extension.
  ---@param opts table Request options passed by the extension.
  ---@return table Completion result with text and model.
  local function model_complete(messages, opts)
    if cfg.model_error ~= nil then
      error(cfg.model_error)
    end
    state.requests[#state.requests + 1] = {messages = messages, opts = opts}
    return {text = state.summary, model = state.model, stop_reason = "end_turn"}
  end

  ---fs_write records the written file or raises.
  ---@param path string Path passed to we.fs.write.
  ---@param content string Content passed to we.fs.write.
  ---@return boolean True when the stub accepted the write.
  local function fs_write(path, content)
    if cfg.write_error ~= nil then
      error(cfg.write_error)
    end
    state.files[#state.files + 1] = {path = path, content = content}
    return true
  end

  ---settings_get returns the configured max_messages override.
  ---@param key string Setting name requested by the extension.
  ---@return integer|nil Setting value or nil for unknown names.
  local function settings_get(key)
    if key == "max_messages" then
      return state.max_messages, "user"
    end
    return nil, "default"
  end

  we.session = {messages = session_messages}
  we.model = {complete = model_complete}
  we.fs = {write = fs_write}
  we.time = {unix_ms = function()
    return 1797931200000
  end}
  we.settings = {get = settings_get}
  return state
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

---Test_Handoff_WritesFile checks the successful summary, document and status.
function Test_Handoff_WritesFile()
  local state = handoff_stub({
    messages = {
      {role = "user", content = "Fix the parser"},
      {role = "assistant", content = {
        {type = "thinking", thinking = "internal reasoning must stay out"},
        {type = "text", text = "Fixed internal/parser.go"},
        {type = "tool_use", name = "read file!", input = {path = "secret.txt"}},
      }},
      {role = "user", content = {"   ", {type = "text", text = "Run the gates"}}},
    },
  })
  local out = invoke("command:handoff", {args = {"task-manager", "refactor"}})
  assert(string.find(out, "handoff.md", 1, true), "status must name the file: " .. tostring(out))
  assert(string.find(out, "3 of 3 messages", 1, true), "status message count: " .. tostring(out))
  assert(#state.files == 1, "expected one write")
  assert(state.files[1].path == "handoff.md", "path: " .. tostring(state.files[1].path))
  local content = state.files[1].content
  assert(string.find(content, "# Session handoff", 1, true), "document header")
  assert(string.find(content, "- generated: 2026-12-22T09:20:00Z", 1, true),
    "generated stamp: " .. content)
  assert(string.find(content, "- generated_ms: 1797931200000", 1, true), "generated_ms: " .. content)
  assert(string.find(content, "- model: test/model", 1, true), "model ref: " .. content)
  assert(string.find(content, "## Note from the user\n\ntask-manager refactor", 1, true),
    "note section or word bound: " .. content)
  assert(string.find(content, "## What was done\n- fixed internal/parser.go", 1, true),
    "summary section: " .. content)
  assert(not string.find(content, "internal reasoning", 1, true), "thinking leaked into the file")
  local request = state.requests[1]
  assert(#state.requests == 1, "expected one model request")
  assert(type(request.opts.system) == "string", "system prompt missing")
  assert(string.find(request.opts.system, "Never repeat secrets", 1, true), "system prompt text")
  assert(request.opts.max_tokens == 1500, "max_tokens: " .. tostring(request.opts.max_tokens))
  assert(request.messages[1].role == "user", "request role")
  local prompt = request.messages[1].content
  assert(string.find(prompt, "user: Fix the parser", 1, true), "prompt transcript: " .. prompt)
  assert(string.find(prompt, "assistant: Fixed internal/parser.go", 1, true), "prompt blocks: " .. prompt)
  assert(string.find(prompt, "[tool: readfile]", 1, true), "tool marker: " .. prompt)
  assert(string.find(prompt, "user: Run the gates", 1, true), "second user message: " .. prompt)
  assert(not string.find(prompt, "secret.txt", 1, true), "tool arguments leaked into the prompt")
end

---Test_Handoff_MessageLimit checks max_messages, redaction and the summary count.
function Test_Handoff_MessageLimit()
  local state = handoff_stub({
    max_messages = 2,
    messages = {
      {role = "user", content = "first message"},
      {role = "assistant", content = "second message with key sk-live-abc1234567890"},
      {role = "user", content = "third message"},
    },
    summary = "## What was done\n- used sk-live-9876543210123 once",
  })
  local out = invoke("command:handoff", {args = {}})
  assert(string.find(out, "2 of 3 messages", 1, true), "status count: " .. tostring(out))
  local prompt = state.requests[1].messages[1].content
  assert(not string.find(prompt, "first message", 1, true), "oldest message must be dropped")
  assert(string.find(prompt, "second message", 1, true), "second message missing: " .. prompt)
  assert(string.find(prompt, "third message", 1, true), "third message missing: " .. prompt)
  assert(not string.find(prompt, "sk-live-abc1234567890", 1, true), "key leaked into the prompt")
  local content = state.files[1].content
  assert(string.find(content, "- messages: 2 of 3", 1, true), "document count: " .. content)
  assert(not string.find(content, "sk-live-9876543210123", 1, true), "key leaked into the file")
  assert(string.find(content, "[redacted]", 1, true), "redaction marker missing: " .. content)
  assert(not string.find(content, "## Note from the user", 1, true), "note section without a note")
end

---Test_Handoff_EmptySession checks the empty session and session errors.
function Test_Handoff_EmptySession()
  local state = handoff_stub({
    messages = {
      {role = "system", content = "system prompt"},
      {role = "assistant", content = {"   ", {type = "thinking", thinking = "quiet"}}},
      {role = "user", content = 42},
    },
  })
  expect_error(function()
    invoke("command:handoff", {args = {}})
  end, "session has no user or assistant text messages")
  assert(#state.files == 0, "empty session must not write a file")
  assert(#state.requests == 0, "empty session must not call the model")

  handoff_stub({session_error = "session store is locked"})
  expect_error(function()
    invoke("command:handoff", {args = {}})
  end, "session.messages failed: session store is locked")
end

---Test_Handoff_ModelError checks a failing model call without secret leaks.
function Test_Handoff_ModelError()
  local state = handoff_stub({
    model_error = "provider error: 401 invalid x-api-key sk-topsecret0123456789\nretry later",
  })
  local ok, err = pcall(function()
    invoke("command:handoff", {args = {"note"}})
  end)
  assert(not ok, "expected a model error")
  local text = tostring(err)
  assert(string.find(text, "model.complete failed", 1, true), "error text: " .. text)
  assert(string.find(text, "provider error", 1, true), "error must keep the reason: " .. text)
  assert(not string.find(text, "sk-topsecret0123456789", 1, true), "key leaked: " .. text)
  assert(string.find(text, "[redacted]", 1, true), "redaction marker missing: " .. text)
  assert(not string.find(text, "\n", 1, true), "error must be a single line: " .. text)
  assert(#state.files == 0, "failed model call must not write a file")
end

---Test_Handoff_WriteError checks a failing fs.write without a silent status.
function Test_Handoff_WriteError()
  local state = handoff_stub({write_error = "permission denied: write handoff.md"})
  expect_error(function()
    invoke("command:handoff", {args = {}})
  end, "fs.write failed: permission denied: write handoff.md")
  assert(#state.files == 0, "failed write must not be recorded")
  we.fs = nil
  expect_error(function()
    invoke("command:handoff", {args = {}})
  end, "fs.write is unavailable")
end

---Test_Handoff_NoteAndSizeLimits checks note validation and the summary limit.
function Test_Handoff_NoteAndSizeLimits()
  local state = handoff_stub({})
  expect_error(function()
    invoke("command:handoff", {args = {string.rep("n", 501)}})
  end, "note exceeds 500 characters")
  expect_error(function()
    invoke("command:handoff", {args = {"line one", "line\ntwo"}})
  end, "note contains control characters")
  assert(#state.files == 0, "invalid note must not write a file")
  assert(#state.requests == 0, "invalid note must not call the model")
  local longest = string.rep("n", 500)
  local out = invoke("command:handoff", {args = {longest}})
  assert(string.find(out, "handoff.md", 1, true), "status: " .. tostring(out))
  assert(string.find(state.files[1].content, longest, 1, true), "500 character note must be kept")

  local huge = handoff_stub({summary = string.rep("s", 8001)})
  expect_error(function()
    invoke("command:handoff", {args = {}})
  end, "summary exceeds 8000 characters")
  assert(#huge.files == 0, "oversized summary must not write a file")
end

-- EOF: "main_test.lua"
