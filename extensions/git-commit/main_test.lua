-- File: "main_test.lua"

-- In-memory host stubs for the git-commit extension tests. Each test runs in
-- a fresh Lua VM, so building the stubs per test keeps state isolated; no git
-- process, settings file or repository is touched.

---git_stub installs in-memory we.exec, we.settings, we.time and we.ui doubles.
---@return table Fixture state with calls, results, settings, notices and clock.
local function git_stub()
  local state = {calls = {}, results = {}, settings = {}, notices = {}, clock_ms = 0}

  ---capture records one git call and replays the queued subcommand result.
  ---@param command string Executable name requested by the extension.
  ---@param argv string[] Argument list without the executable.
  ---@param opts table|nil Capture options passed by the extension.
  ---@return table Result table for the argv[1] subcommand.
  local function capture(command, argv, opts)
    state.calls[#state.calls + 1] = {command = command, argv = argv, opts = opts}
    if state.raise ~= nil then
      error(state.raise)
    end
    local result = state.results[argv[1]]
    if result == nil then
      return {exit_code = 0, stdout = "", stderr = ""}
    end
    return result
  end

  ---settings_get returns one configured setting value.
  ---@param key string Setting key from the manifest config schema.
  ---@return unknown Setting value or nil when the test left it unset.
  local function settings_get(key)
    return state.settings[key]
  end

  ---notify records a TUI notice.
  ---@param text string Notice text.
  local function notify(text)
    state.notices[#state.notices + 1] = text
  end

  ---unix_ms mirrors we.time.unix_ms with a controllable offset.
  ---@return number Milliseconds since the Unix epoch.
  local function unix_ms()
    return 1700000000000 + state.clock_ms
  end

  ---monotonic_ms mirrors we.time.monotonic_ms of the stub clock.
  ---@return number Milliseconds since the fake VM start.
  local function monotonic_ms()
    return state.clock_ms
  end

  ---sleep_ms advances the stub clock.
  ---@param ms number Requested pause in milliseconds.
  local function sleep_ms(ms)
    state.clock_ms = state.clock_ms + ms
  end

  we.exec = {capture = capture}
  we.settings = {get = settings_get}
  we.time = {unix_ms = unix_ms, monotonic_ms = monotonic_ms, sleep_ms = sleep_ms}
  we.ui = {notify = notify}
  return state
end

---Test_Register_Command verifies the command and hook registration.
function Test_Register_Command()
  local spec = register()
  assert(#spec.tools == 0, "expected no tools")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "git-commit",
    "command name: " .. tostring(spec.commands[1].name))
  assert(string.find(spec.commands[1].description, "/git-commit", 1, true) ~= nil,
    "description: " .. tostring(spec.commands[1].description))
  assert(table.concat(spec.hooks, ",") == "agent_settled", "hooks mismatch")
end

---Test_Command_Commit checks the happy path: argv, message sources and output.
function Test_Command_Commit()
  local state = git_stub()
  state.settings.message = "chore: settings message"
  state.results.status = {exit_code = 0, stdout = " M main.lua\n?? notes.txt\n", stderr = ""}
  state.results["rev-parse"] = {exit_code = 0, stdout = "abc1234\n", stderr = ""}
  local out = invoke("command:git-commit", {args = {}})
  assert(out == "committed abc1234 (2 files): chore: settings message",
    "output: " .. tostring(out))
  assert(#state.calls == 4, "git call count: " .. #state.calls)
  local names = {"status", "add", "commit", "rev-parse"}
  local lines = {"status --porcelain", "add -A", "commit -m chore: settings message",
    "rev-parse --short HEAD"}
  for index = 1, #names do
    assert(state.calls[index].command == "git", "executable: " .. tostring(state.calls[index].command))
    assert(table.concat(state.calls[index].argv, " ") == lines[index],
      "argv " .. index .. ": " .. table.concat(state.calls[index].argv, " "))
    assert(state.calls[index].opts.env.LC_ALL == "C", "locale not pinned")
  end

  -- An explicit message argument overrides the "message" setting.
  state.calls = {}
  out = invoke("command:git-commit", {args = {"fix:", "drop", "stale", "cache"}})
  assert(out == "committed abc1234 (2 files): fix: drop stale cache", "output: " .. tostring(out))
  assert(table.concat(state.calls[3].argv, " ") == "commit -m fix: drop stale cache",
    "commit argv: " .. table.concat(state.calls[3].argv, " "))

  -- Without a setting the built-in default applies; a missing hash is tolerated.
  state.calls = {}
  state.settings.message = nil
  state.results.status = {exit_code = 0, stdout = "A  one.txt\n", stderr = ""}
  state.results["rev-parse"] = {exit_code = 128, stdout = "", stderr = "fatal: bad revision"}
  out = invoke("command:git-commit", {args = {}})
  assert(out == "committed (1 file): chore: agent changes", "output: " .. tostring(out))
end

---Test_Command_NothingToCommit checks that a clean tree runs no add or commit.
function Test_Command_NothingToCommit()
  local state = git_stub()
  state.results.status = {exit_code = 0, stdout = " \n", stderr = ""}
  local out = invoke("command:git-commit", {args = {"chore: nothing"}})
  assert(out == "nothing to commit", "output: " .. tostring(out))
  assert(#state.calls == 1, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[1].argv, " ") == "status --porcelain",
    "argv: " .. table.concat(state.calls[1].argv, " "))
end

---Test_Command_GitErrors checks non-zero exits and sandbox failures.
function Test_Command_GitErrors()
  local state = git_stub()
  state.results.status = {exit_code = 128, stdout = "",
    stderr = "fatal: not a git repository (or any of the parent directories): .git\n"}
  local ok, err = pcall(invoke, "command:git-commit", {args = {"chore: test"}})
  assert(not ok, "expected a git status error")
  assert(string.find(tostring(err), "git status failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "exit 128", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "not a git repository", 1, true), "error: " .. tostring(err))
  assert(#state.calls == 1, "status failure must stop the command: " .. #state.calls)

  state.calls = {}
  state.results.status = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  state.results.commit = {exit_code = 1, stdout = "",
    stderr = "Author identity unknown\n\n*** Please tell me who you are.\n"}
  ok, err = pcall(invoke, "command:git-commit", {args = {"chore: test"}})
  assert(not ok, "expected a git commit error")
  assert(string.find(tostring(err), "git commit failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "exit 1", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "Author identity unknown", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "Please tell me", 1, true) == nil,
    "multi-line git output leaked into the error: " .. tostring(err))

  state.calls = {}
  state.results.commit = nil
  state.results.add = {exit_code = 128, stdout = "", stderr = "fatal: Unable to create index.lock"}
  ok, err = pcall(invoke, "command:git-commit", {args = {"chore: test"}})
  assert(not ok, "expected a git add error")
  assert(string.find(tostring(err), "git add -A failed", 1, true), "error: " .. tostring(err))
  assert(table.concat(state.calls[#state.calls].argv, " ") == "add -A",
    "argv: " .. table.concat(state.calls[#state.calls].argv, " "))

  state.calls = {}
  state.results.add = nil
  state.raise = "permission denied: exec.capture"
  ok, err = pcall(invoke, "command:git-commit", {args = {"chore: test"}})
  assert(not ok, "expected a capture error")
  assert(string.find(tostring(err), "cannot run git", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "permission denied", 1, true), "error: " .. tostring(err))
end

---valid_utf8 reports whether text contains only complete UTF-8 sequences.
---@param text string Text to validate.
---@return boolean True when every code point is complete and valid.
local function valid_utf8(text)
  local index = 1
  while index <= #text do
    local first = string.byte(text, index)
    local extra = 0
    if first < 0x80 then
      extra = 0
    elseif first >= 0xC2 and first <= 0xDF then
      extra = 1
    elseif first >= 0xE0 and first <= 0xEF then
      extra = 2
    elseif first >= 0xF0 and first <= 0xF4 then
      extra = 3
    else
      return false
    end
    for offset = 1, extra do
      local byte = string.byte(text, index + offset)
      if byte == nil or byte < 0x80 or byte > 0xBF then
        return false
      end
    end
    index = index + extra + 1
  end
  return true
end

---Test_Command_GitErrors_UTF8 checks error excerpts keep complete UTF-8 characters.
function Test_Command_GitErrors_UTF8()
  local state = git_stub()
  state.results.status = {exit_code = 1, stdout = "",
    stderr = "a" .. string.rep("я", 100)}
  local ok, err = pcall(invoke, "command:git-commit", {args = {"chore: test"}})
  assert(not ok, "expected a git status error")
  assert(valid_utf8(tostring(err)), "git error excerpt broke UTF-8")
  assert(string.find(tostring(err), "git status failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "exit 1: a" .. string.rep("я", 99), 1, true),
    "truncated excerpt content: " .. tostring(err))
end

---Test_Command_MessageValidation checks fail-closed message validation.
function Test_Command_MessageValidation()
  local state = git_stub()
  state.results.status = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}

  ---expect_error runs the command and requires a matching Lua error.
  ---@param args string[] Command arguments passed by the test.
  ---@param want string Substring required in the error message.
  local function expect_error(args, want)
    local ok, err = pcall(invoke, "command:git-commit", {args = args})
    assert(not ok, "expected an error containing: " .. want)
    assert(string.find(tostring(err), want, 1, true),
      "error " .. tostring(err) .. " does not contain " .. want)
  end

  state.settings.message = "   "
  expect_error({}, "message is required")
  expect_error({"   "}, "message is required")
  expect_error({"feat: first\nsecond"}, "single line without control characters")
  expect_error({"feat: tab\there"}, "single line without control characters")
  expect_error({"feat: bell\7"}, "single line without control characters")
  expect_error({string.rep("x", 201)}, "message exceeds 200 characters")
  assert(#state.calls == 0, "git ran despite an invalid message: " .. #state.calls)
end

---Test_Hook_AutoDisabled checks that the default hook configuration is inert.
function Test_Hook_AutoDisabled()
  local state = git_stub()
  state.results.status = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  event("agent_settled", {})
  assert(#state.calls == 0, "unset auto must not run git: " .. #state.calls)
  state.settings.auto = false
  event("agent_settled", {})
  assert(#state.calls == 0, "auto=false must not run git: " .. #state.calls)
  event("agent_settled", "ignored payload")
  event("session_start", {session_id = "s1"})
  event("agent_end", {})
  assert(#state.calls == 0, "other hooks must not run git: " .. #state.calls)
  assert(#state.notices == 0, "no notice expected: " .. #state.notices)
end

---Test_Hook_AutoCommit checks the opt-in hook: changes only, errors swallowed.
function Test_Hook_AutoCommit()
  local state = git_stub()
  state.settings.auto = true
  state.results.status = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  state.results["rev-parse"] = {exit_code = 0, stdout = "abc1234\n", stderr = ""}
  event("agent_settled", {})
  assert(#state.calls == 4, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[3].argv, " ") == "commit -m chore: agent changes",
    "commit argv: " .. table.concat(state.calls[3].argv, " "))
  assert(state.notices[1] == "committed abc1234 (1 file): chore: agent changes",
    "notice: " .. tostring(state.notices[1]))

  state.calls = {}
  state.results.status = {exit_code = 0, stdout = "", stderr = ""}
  event("agent_settled", {})
  assert(#state.calls == 1, "a clean tree must only run status: " .. #state.calls)
  assert(#state.notices == 1, "no notice for a clean tree: " .. #state.notices)

  state.calls = {}
  state.results.status = {exit_code = 128, stdout = "", stderr = "fatal: not a git repository"}
  event("agent_settled", {})
  assert(#state.notices == 1, "a failed auto commit must stay silent: " .. #state.notices)
  state.raise = "permission denied: exec.capture"
  event("agent_settled", {})
  assert(#state.notices == 1, "a capture failure must stay silent: " .. #state.notices)

  state.raise = nil
  state.calls = {}
  state.notices = {}
  state.results.status = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  we.ui = nil
  event("agent_settled", {})
  assert(#state.calls == 4, "git call count without UI: " .. #state.calls)
  assert(#state.notices == 0, "a UI-less host must stay silent: " .. #state.notices)
end

-- EOF: "main_test.lua"
