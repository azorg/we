-- File: "main_test.lua"

-- In-memory host stubs for the git-checkpoint extension tests. Each test runs
-- in a fresh Lua VM, so building the stubs per test keeps state isolated; no
-- git process, stash, settings file or repository is touched.

---SHA_A is the stash commit hash of the first fake checkpoint.
---@type string
local SHA_A = "aaaaaaaaaaaa1111111111111111111111111111"

---SHA_B is the stash commit hash of a fake checkpoint used for ambiguity tests.
---@type string
local SHA_B = "bbbbbbbbbbbb2222222222222222222222222222"

---SHA_C is the stash commit hash of the oldest fake checkpoint.
---@type string
local SHA_C = "cccccccccccc3333333333333333333333333333"

---SHA_D is the stash commit hash of an even older fake checkpoint.
---@type string
local SHA_D = "dddddddddddd4444444444444444444444444444"

---SHA_NEW is the stash commit hash returned by the fake git stash create.
---@type string
local SHA_NEW = "524d4b707895318a582f70e03fe9f58f3b2cdd42"

---TestStub is the mutable state shared by the host doubles of one test.
---@class TestStub
---@field calls table[] Recorded git calls with command, argv and opts.
---@field results table<string, GitExecResult> Queued results keyed by "subcommand arg".
---@field settings table<string, unknown> Values returned by we.settings.get.
---@field notices string[] TUI notices recorded by we.ui.notify.
---@field raise string|nil Lua error raised by we.exec.capture when set.
---@field clock_ms integer Offset added to the fake unix clock.

---TestCall is one recorded git invocation.
---@class TestCall
---@field command string Executable name requested by the extension.
---@field argv string[] Argument list without the executable.
---@field opts table Capture options passed by the extension.

---Build the key of a fake git result from one argv list.
---@param argv string[] Argument list without the executable.
---@return string Key like "stash store" or "status --porcelain --untracked-files=no".
local function call_key(argv)
  local parts = {tostring(argv[1]), tostring(argv[2] or "")}
  if argv[1] == "status" and argv[3] ~= nil then
    parts[#parts + 1] = tostring(argv[3])
  end
  return table.concat(parts, " ")
end

---checkpoint_stub installs in-memory we.exec, we.settings, we.time and we.ui doubles.
---@return TestStub Fixture state with calls, results, settings, notices and clock.
local function checkpoint_stub()
  local state = {calls = {}, results = {}, settings = {}, notices = {}, clock_ms = 0}

  ---capture records one git call and replays the queued result of that argv.
  ---@param command string Executable name requested by the extension.
  ---@param argv string[] Argument list without the executable.
  ---@param opts table|nil Capture options passed by the extension.
  ---@return table Result table for the called git subcommand.
  local function capture(command, argv, opts)
    state.calls[#state.calls + 1] = {command = command, argv = argv, opts = opts}
    if state.raise ~= nil then
      error(state.raise)
    end
    local result = state.results[call_key(argv)]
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

  we.exec = {capture = capture}
  we.settings = {get = settings_get}
  we.time = {unix_ms = unix_ms}
  we.ui = {notify = notify}
  return state
end

---Build one fake git stash list line in the format requested by the extension.
---@param sha string Full hash of the stash commit.
---@param index integer Stash reflog index.
---@param subject string Reflog subject of the entry.
---@return string One line of git stash list output.
local function stash_line(sha, index, subject)
  return sha .. "\tstash@{" .. tostring(index) .. "}\t" .. subject
end

---Test_Register_Command verifies the command, hook and unknown invocation wiring.
function Test_Register_Command()
  local spec = register()
  assert(#spec.tools == 0, "expected no tools")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "checkpoint", "command name: " .. tostring(spec.commands[1].name))
  assert(string.find(spec.commands[1].description, "/checkpoint", 1, true) ~= nil,
    "description: " .. tostring(spec.commands[1].description))
  assert(table.concat(spec.hooks, ",") == "agent_settled", "hooks mismatch")
  assert(invoke("tool:other", {}) == "git-checkpoint: unknown invocation tool:other",
    "unknown invocation: " .. tostring(invoke("tool:other", {})))
end

---Test_Command_Create checks the git argv of create and the nothing-to-checkpoint paths.
function Test_Command_Create()
  local state = checkpoint_stub()
  state.results["status --porcelain"] = {exit_code = 0, stdout = " M main.lua\n M notes.txt\n", stderr = ""}
  state.results["stash create"] = {exit_code = 0, stdout = SHA_NEW .. "\n", stderr = ""}
  local out = invoke("command:checkpoint", {args = {"create"}})
  assert(out == "checkpoint 524d4b707895 created", "output: " .. tostring(out))
  assert(#state.calls == 4, "git call count: " .. #state.calls)
  local expected = {
    "status --porcelain",
    "stash create",
    "stash store -m we-checkpoint: 1700000000000 " .. SHA_NEW,
    "stash list --format=%H%x09%gd%x09%gs",
  }
  for index = 1, #expected do
    local call = state.calls[index]
    assert(call.command == "git", "executable: " .. tostring(call.command))
    assert(table.concat(call.argv, " ") == expected[index],
      "argv " .. index .. ": " .. table.concat(call.argv, " "))
    assert(call.opts.env.LC_ALL == "C", "locale not pinned")
  end

  -- A clean tree stops before git stash create.
  state.calls = {}
  state.results["status --porcelain"] = {exit_code = 0, stdout = "", stderr = ""}
  out = invoke("command:checkpoint", {args = {"create"}})
  assert(out == "nothing to checkpoint", "output: " .. tostring(out))
  assert(#state.calls == 1, "a clean tree must only run status: " .. #state.calls)

  -- Untracked files alone are reported with the reason git gave us.
  state.calls = {}
  state.results["status --porcelain"] = {exit_code = 0, stdout = "?? notes.txt\n", stderr = ""}
  state.results["stash create"] = {exit_code = 0, stdout = "", stderr = ""}
  out = invoke("command:checkpoint", {args = {"create"}})
  assert(out == "nothing to checkpoint (untracked files are not included)",
    "output: " .. tostring(out))
  assert(#state.calls == 2, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[2].argv, " ") == "stash create",
    "argv: " .. table.concat(state.calls[2].argv, " "))
end

---Test_Command_ListShow checks list filtering, the max cap and the show stat output.
function Test_Command_ListShow()
  local state = checkpoint_stub()
  local listing = stash_line(SHA_A, 0, "we-checkpoint: 1766490000000") .. "\n"
    .. stash_line("eeeeeeeeeeee5555555555555555555555555555", 1, "WIP on main: manual stash") .. "\n"
    .. stash_line(SHA_C, 2, "we-checkpoint: 1766400000000") .. "\n"
  state.results["stash list"] = {exit_code = 0, stdout = listing, stderr = ""}
  local out = invoke("command:checkpoint", {args = {"list"}})
  assert(out == "aaaaaaaaaaaa  2025-12-23 11:40:00 UTC\ncccccccccccc  2025-12-22 10:40:00 UTC",
    "list output: " .. tostring(out))
  assert(table.concat(state.calls[1].argv, " ") == "stash list --format=%H%x09%gd%x09%gs",
    "list argv: " .. table.concat(state.calls[1].argv, " "))

  -- The "max" setting caps the shown lines and reports the hidden remainder.
  state.settings.max = 1
  out = invoke("command:checkpoint", {args = {"list"}})
  assert(out == "aaaaaaaaaaaa  2025-12-23 11:40:00 UTC\n... and 1 more (max 1)",
    "capped list output: " .. tostring(out))

  -- Without checkpoints the command reports an empty list, not an error.
  state.settings.max = nil
  state.results["stash list"] = {exit_code = 0, stdout = "", stderr = ""}
  out = invoke("command:checkpoint", {args = {"list"}})
  assert(out == "no checkpoints", "empty list output: " .. tostring(out))

  -- show prints the header plus the git stat output of the checkpoint commit.
  state.results["stash list"] = {exit_code = 0, stdout = listing, stderr = ""}
  state.results["stash show"] = {exit_code = 0,
    stdout = " main.lua | 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)\n", stderr = ""}
  state.calls = {}
  out = invoke("command:checkpoint", {args = {"show", "cccc"}})
  assert(out == "checkpoint cccccccccccc (2025-12-22 10:40:00 UTC)\n"
    .. "main.lua | 2 +-\n 1 file changed, 1 insertion(+), 1 deletion(-)",
    "show output: " .. tostring(out))
  assert(#state.calls == 2, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[2].argv, " ") == "stash show --stat " .. SHA_C,
    "show argv: " .. table.concat(state.calls[2].argv, " "))

  -- An empty stat is reported instead of an empty output.
  state.results["stash show"] = {exit_code = 0, stdout = "", stderr = ""}
  out = invoke("command:checkpoint", {args = {"show", "aaaa"}})
  assert(out == "checkpoint aaaaaaaaaaaa (2025-12-23 11:40:00 UTC)\n(no tracked file changes)",
    "empty show output: " .. tostring(out))
end

---Test_Command_Restore checks the clean-tree guard and the apply argv.
function Test_Command_Restore()
  local state = checkpoint_stub()
  state.results["stash list"] = {exit_code = 0,
    stdout = stash_line(SHA_A, 0, "we-checkpoint: 1766490000000") .. "\n", stderr = ""}
  state.results["status --porcelain --untracked-files=no"] = {exit_code = 0, stdout = "", stderr = ""}
  local out = invoke("command:checkpoint", {args = {"restore", "aaaaaaaaaaaa"}})
  assert(out == "checkpoint aaaaaaaaaaaa applied to the working tree (checkpoint kept)",
    "restore output: " .. tostring(out))
  assert(#state.calls == 3, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[2].argv, " ") == "status --porcelain --untracked-files=no",
    "status argv: " .. table.concat(state.calls[2].argv, " "))
  assert(table.concat(state.calls[3].argv, " ") == "stash apply --index " .. SHA_A,
    "apply argv: " .. table.concat(state.calls[3].argv, " "))

  -- A dirty tree is refused before git stash apply runs.
  state.calls = {}
  state.results["status --porcelain --untracked-files=no"] = {exit_code = 0,
    stdout = " M main.lua\n M notes.txt\n", stderr = ""}
  local ok, err = pcall(invoke, "command:checkpoint", {args = {"restore", "aaaaaaaaaaaa"}})
  assert(not ok, "expected a dirty tree to be rejected")
  assert(string.find(tostring(err), "2 uncommitted change(s)", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "/checkpoint create", 1, true), "error: " .. tostring(err))
  assert(#state.calls == 2, "git stash apply must not run: " .. #state.calls)

  -- A failing apply reports the git error and that the checkpoint was kept.
  state.calls = {}
  state.results["status --porcelain --untracked-files=no"] = {exit_code = 0, stdout = "", stderr = ""}
  state.results["stash apply"] = {exit_code = 1, stdout = "",
    stderr = "error: Your local changes to the following files would be overwritten by merge:\n\ta.txt\n"}
  ok, err = pcall(invoke, "command:checkpoint", {args = {"restore", "aaaaaaaaaaaa"}})
  assert(not ok, "expected a git stash apply error")
  assert(string.find(tostring(err), "git stash apply failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "exit 1", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "was kept", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "a.txt", 1, true) == nil,
    "multi-line git output leaked into the error: " .. tostring(err))
end

---Test_Command_Drop checks id resolution, foreign stash protection and drop errors.
function Test_Command_Drop()
  local state = checkpoint_stub()
  local listing = stash_line("eeeeeeeeeeee5555555555555555555555555555", 0, "WIP on main: manual stash") .. "\n"
    .. stash_line(SHA_A, 1, "we-checkpoint: 1766490000000") .. "\n"
    .. stash_line(SHA_B, 2, "we-checkpoint: 1766400000000") .. "\n"
  state.results["stash list"] = {exit_code = 0, stdout = listing, stderr = ""}
  local out = invoke("command:checkpoint", {args = {"drop", "aaaaaaaa"}})
  assert(out == "checkpoint aaaaaaaaaaaa dropped", "drop output: " .. tostring(out))
  assert(#state.calls == 2, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[2].argv, " ") == "stash drop stash@{1}",
    "drop argv: " .. table.concat(state.calls[2].argv, " "))

  -- A manual stash is not a checkpoint: its hash is never resolved or dropped.
  state.calls = {}
  local ok, err = pcall(invoke, "command:checkpoint", {args = {"drop", "eeeeeeeeeeee"}})
  assert(not ok, "expected a manual stash to be rejected")
  assert(string.find(tostring(err), "checkpoint not found", 1, true), "error: " .. tostring(err))
  assert(#state.calls == 1, "git stash drop must not run: " .. #state.calls)

  -- A prefix matching two checkpoints is ambiguous.
  state.calls = {}
  state.results["stash list"] = {exit_code = 0, stdout =
    stash_line("abcd111111111111111111111111111111111111", 0, "we-checkpoint: 1766490000000") .. "\n"
    .. stash_line("abcd222222222222222222222222222222222222", 1, "we-checkpoint: 1766400000000") .. "\n",
    stderr = ""}
  ok, err = pcall(invoke, "command:checkpoint", {args = {"drop", "abcd"}})
  assert(not ok, "expected an ambiguous id error")
  assert(string.find(tostring(err), "ambiguous checkpoint id", 1, true), "error: " .. tostring(err))

  -- A failing git stash drop is reported with the git output.
  state.calls = {}
  state.results["stash list"] = {exit_code = 0,
    stdout = stash_line(SHA_A, 0, "we-checkpoint: 1766490000000") .. "\n", stderr = ""}
  state.results["stash drop"] = {exit_code = 1, stdout = "", stderr = "error: Could not drop stash\n"}
  ok, err = pcall(invoke, "command:checkpoint", {args = {"drop", "aaaaaaaaaaaa"}})
  assert(not ok, "expected a git stash drop error")
  assert(string.find(tostring(err), "git stash drop failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "Could not drop stash", 1, true), "error: " .. tostring(err))
end

---Test_Command_Validation checks id validation, usage errors and the default action.
function Test_Command_Validation()
  local state = checkpoint_stub()
  state.results["stash list"] = {exit_code = 0,
    stdout = stash_line(SHA_A, 0, "we-checkpoint: 1766490000000") .. "\n", stderr = ""}
  state.results["status --porcelain"] = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}

  ---expect_error runs the command and requires a matching Lua error.
  ---@param args string[] Command arguments passed by the test.
  ---@param want string Substring required in the error message.
  local function expect_error(args, want)
    local ok, err = pcall(invoke, "command:checkpoint", {args = args})
    assert(not ok, "expected an error containing: " .. want)
    assert(string.find(tostring(err), want, 1, true),
      "error " .. tostring(err) .. " does not contain " .. want)
  end

  expect_error({"show"}, "checkpoint id is required")
  expect_error({"restore"}, "checkpoint id is required")
  expect_error({"drop", "   "}, "checkpoint id is required")
  expect_error({"show", "xyz"}, "invalid checkpoint id: xyz")
  expect_error({"drop", "aa;rm -rf /"}, "invalid checkpoint id")
  expect_error({"show", "abc"}, "invalid checkpoint id length: 3")
  expect_error({"restore", string.rep("a", 41)}, "invalid checkpoint id length: 41")
  expect_error({"frobnicate"}, "unknown action frobnicate")
  assert(#state.calls == 0, "git ran despite an invalid request: " .. #state.calls)

  -- Without an action the command reports the workspace checkpoint state.
  local out = invoke("command:checkpoint", {args = {}})
  assert(out == "1 checkpoint(s) of max 5, auto off, 1 changed path(s)", "status output: " .. tostring(out))
  out = invoke("command:checkpoint", {args = {"status"}})
  assert(out == "1 checkpoint(s) of max 5, auto off, 1 changed path(s)", "status output: " .. tostring(out))

  -- A repository failure is reported for the status action too.
  state.results["stash list"] = {exit_code = 128, stdout = "",
    stderr = "fatal: not a git repository (or any of the parent directories): .git\n"}
  local ok, err = pcall(invoke, "command:checkpoint", {args = {"status"}})
  assert(not ok, "expected a git stash list error")
  assert(string.find(tostring(err), "git stash list failed", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "exit 128", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "not a git repository", 1, true), "error: " .. tostring(err))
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

---Test_Command_Validation_UTF8 checks error excerpts keep complete UTF-8 characters.
function Test_Command_Validation_UTF8()
  checkpoint_stub()
  local ok, err = pcall(invoke, "command:checkpoint",
    {args = {"a" .. string.rep("я", 100)}})
  assert(not ok, "expected an unknown action error")
  assert(valid_utf8(tostring(err)), "checkpoint error excerpt broke UTF-8")
  assert(string.find(tostring(err), "unknown action", 1, true), "error: " .. tostring(err))
  assert(string.find(tostring(err), "a" .. string.rep("я", 99) .. ";", 1, true),
    "truncated excerpt content: " .. tostring(err))
end

---Test_Hook_Auto checks the inert default, the opt-in hook and error swallowing.
function Test_Hook_Auto()
  local state = checkpoint_stub()
  event("agent_settled", {})
  assert(#state.calls == 0, "unset auto must not run git: " .. #state.calls)
  state.settings.auto = false
  event("agent_settled", {})
  event("session_start", {session_id = "s1"})
  event("agent_end", {})
  assert(#state.calls == 0, "auto=false must not run git: " .. #state.calls)
  assert(#state.notices == 0, "no notice expected: " .. #state.notices)

  -- With auto on, a dirty tree produces one checkpoint and one notice.
  state.settings.auto = true
  state.results["status --porcelain"] = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  state.results["stash create"] = {exit_code = 0, stdout = SHA_NEW .. "\n", stderr = ""}
  event("agent_settled", {reason = "completed"})
  assert(#state.calls == 4, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[3].argv, " ") == "stash store -m we-checkpoint: 1700000000000 " .. SHA_NEW,
    "store argv: " .. table.concat(state.calls[3].argv, " "))
  assert(state.notices[1] == "checkpoint 524d4b707895 created",
    "notice: " .. tostring(state.notices[1]))

  -- A clean tree creates nothing and stays silent.
  state.calls = {}
  state.results["status --porcelain"] = {exit_code = 0, stdout = "", stderr = ""}
  event("agent_settled", {})
  assert(#state.calls == 1, "a clean tree must only run status: " .. #state.calls)
  assert(#state.notices == 1, "no notice for a clean tree: " .. #state.notices)

  -- Every failure is swallowed: no error, no notice.
  state.calls = {}
  state.results["status --porcelain"] = {exit_code = 128, stdout = "", stderr = "fatal: not a git repository\n"}
  event("agent_settled", "ignored payload")
  assert(#state.notices == 1, "a failed auto checkpoint must stay silent: " .. #state.notices)

  state.calls = {}
  state.results["status --porcelain"] = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  state.raise = "permission denied: exec.capture"
  event("agent_settled", {})
  assert(#state.notices == 1, "a capture failure must stay silent: " .. #state.notices)
end

---Test_Settings_Max checks trimming of old checkpoints and clamping of the limit.
function Test_Settings_Max()
  local state = checkpoint_stub()
  state.settings.max = 2
  state.results["status --porcelain"] = {exit_code = 0, stdout = " M main.lua\n", stderr = ""}
  state.results["stash create"] = {exit_code = 0, stdout = SHA_NEW .. "\n", stderr = ""}
  state.results["stash list"] = {exit_code = 0, stdout =
    stash_line(SHA_A, 0, "we-checkpoint: 1766490000000") .. "\n"
    .. stash_line(SHA_B, 1, "we-checkpoint: 1766480000000") .. "\n"
    .. stash_line(SHA_C, 2, "we-checkpoint: 1766400000000") .. "\n"
    .. stash_line(SHA_D, 3, "we-checkpoint: 1766300000000") .. "\n", stderr = ""}
  local out = invoke("command:checkpoint", {args = {"create"}})
  assert(out == "checkpoint 524d4b707895 created (dropped 2 oldest)", "output: " .. tostring(out))
  assert(#state.calls == 6, "git call count: " .. #state.calls)
  assert(table.concat(state.calls[5].argv, " ") == "stash drop stash@{3}",
    "first drop argv: " .. table.concat(state.calls[5].argv, " "))
  assert(table.concat(state.calls[6].argv, " ") == "stash drop stash@{2}",
    "second drop argv: " .. table.concat(state.calls[6].argv, " "))

  -- A failing trim keeps the created checkpoint: the error is swallowed.
  state.calls = {}
  state.results["stash drop"] = {exit_code = 1, stdout = "", stderr = "error: Could not drop stash\n"}
  out = invoke("command:checkpoint", {args = {"create"}})
  assert(out == "checkpoint 524d4b707895 created", "output: " .. tostring(out))

  -- Out-of-range settings are clamped to the documented 1..50 bounds.
  state.settings.max = 0
  out = invoke("command:checkpoint", {args = {"list"}})
  assert(out == "aaaaaaaaaaaa  2025-12-23 11:40:00 UTC\n... and 3 more (max 1)",
    "clamped low output: " .. tostring(out))
  state.settings.max = 1000
  out = invoke("command:checkpoint", {args = {"list"}})
  assert(string.find(out, "... and", 1, true) == nil, "clamped high output: " .. tostring(out))
  assert(#out > 0, "clamped high output is empty")
end

-- EOF: "main_test.lua"
