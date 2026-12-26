-- File: "main_test.lua"

-- In-memory host stubs for the plan-mode extension tests. Each test runs in
-- a fresh Lua VM, so creating stubs per test keeps state isolated.

---copy returns a deep copy of a JSON-like Lua value.
---@param value unknown Value to copy.
---@return unknown Independent copy.
local function copy(value)
  if type(value) ~= "table" then
    return value
  end
  local out = {}
  for key, item in pairs(value) do
    out[key] = copy(item)
  end
  return out
end

---plan_stub installs in-memory session state and UI recorders.
---@return table Stub state with store, widgets, notices and error injection.
local function plan_stub()
  local env = {store = {}, widgets = {}, notices = {}, set_error = nil, get_error = nil}
  local session_state = {
    get = function(key)
      if env.get_error ~= nil then
        error(env.get_error)
      end
      return copy(env.store[key])
    end,
    set = function(key, value)
      if env.set_error ~= nil then
        error(env.set_error)
      end
      env.store[key] = copy(value)
      return true
    end,
    delete = function(key)
      local had = env.store[key] ~= nil
      env.store[key] = nil
      return had
    end,
    list = function()
      return {}
    end,
  }
  we.session = {state = session_state}
  we.ui = {
    setWidget = function(position, text)
      env.widgets[#env.widgets + 1] = {position = position, text = text}
    end,
    notify = function(text)
      env.notices[#env.notices + 1] = text
    end,
  }
  return env
end

---last_widget returns the most recent widget text recorded by the stub.
---@param env table Stub state.
---@return string Last widget text or an empty string.
local function last_widget(env)
  local last = env.widgets[#env.widgets]
  if last == nil then
    return ""
  end
  return last.text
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

---Test_RegisterCommands verifies the tool, command, flag and hook registration.
function Test_Register_Commands()
  local spec = register()
  assert(#spec.tools == 1, "expected one tool")
  assert(spec.tools[1].name == "plan_write", "tool name: " .. tostring(spec.tools[1].name))
  assert(spec.tools[1].schema.type == "object", "schema type")
  assert(spec.tools[1].schema.required[1] == "steps", "schema must require steps")
  assert(string.find(spec.tools[1].description, "do not retry", 1, true),
    "tool description must tell the model not to retry inactive plan mode")
  assert(spec.tools[1].schema.properties.steps.type == "array", "steps property type")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "plan", "command name: " .. tostring(spec.commands[1].name))
  local hooks = table.concat(spec.hooks, ",")
  assert(hooks == "session_start,session_info_changed,session_shutdown,message_end",
    "hooks mismatch: " .. hooks)
  assert(type(tool_call_before) == "function", "tool_call_before missing")
  assert(type(request_append) == "function", "request_append missing")
end

---Test_PlanModeBlocksNonReadOnlyTools checks the fail-closed tool filter.
function Test_Filter_BlocksNonReadOnly()
  plan_stub()
  event("session_start", {session_id = "s1"})
  assert(tool_call_before({tool = "write"}).action == "pass", "off mode blocked write")
  assert(invoke("command:plan", {args = {"on"}}):find("Plan mode on", 1, true),
    "plan on failed")
  for _, tool in ipairs({"read", "grep", "find", "ls", "idx", "web_search", "web_fetch", "plan_write"}) do
    local got = tool_call_before({id = "c1", tool = tool, resource = "x"})
    assert(got.action == "pass", tool .. " should be allowed in plan mode")
  end
  for _, tool in ipairs({"write", "edit", "bash", "agent", "mcp__demo__echo", "custom_tool"}) do
    local got = tool_call_before({id = "c1", tool = tool, resource = "x"})
    assert(got.action == "block", tool .. " should be blocked in plan mode, got " .. tostring(got.action))
  end
  assert(tool_call_before({}).action == "block", "missing tool name must be blocked fail-closed")
  assert(tool_call_before({tool = "edit"}).action == "block", "edit must be blocked")
  invoke("command:plan", {args = {"off"}})
  assert(tool_call_before({tool = "write"}).action == "pass", "off mode must restore write")
  assert(tool_call_before({tool = "mcp__demo__echo"}).action == "pass", "off mode must restore MCP")
end

---Test_PlanWriteExecuteAndDoneMarkers checks the plan lifecycle and [DONE:n] tracking.
function Test_Plan_ToolAndDoneMarkers()
  local env = plan_stub()
  event("session_start", {session_id = "s2"})
  invoke("command:plan", {args = {"on"}})
  local out = invoke("plan_write", {steps = {
    {text = "Inspect files"},
    {text = "Patch parser", done = false},
  }})
  assert(out == "[ ] 1. Inspect files\n[ ] 2. Patch parser", "plan_write output: " .. tostring(out))
  assert(env.store["plan-mode"].mode == "plan", "plan mode not persisted")
  assert(#env.store["plan-mode"].steps == 2, "steps not persisted")
  invoke("command:plan", {args = {"execute"}})
  assert(env.store["plan-mode"].mode == "execute", "execute mode not persisted")
  local append = request_append("input", {prompt = "go"})
  assert(type(append) == "table" and string.find(append.append, "[EXECUTING PLAN", 1, true),
    "execute context missing: " .. tostring(append and append.append))
  event("message_end", {role = "assistant", text = "done one [DONE:1]"})
  local status = invoke("command:plan", {args = {"status"}})
  assert(string.find(status, "[x] 1. Inspect files", 1, true), "step 1 not marked: " .. status)
  assert(string.find(status, "[ ] 2. Patch parser", 1, true), "step 2 changed: " .. status)
  assert(tool_call_before({tool = "write"}).action == "pass", "execute mode should allow write")
  assert(last_widget(env):find("Plan 1/2 done", 1, true), "widget progress: " .. last_widget(env))
  event("message_end", {role = "assistant", text = "all done [DONE:2]"})
  assert(env.store["plan-mode"].mode == "off", "completed plan must switch off")
  assert(env.notices[#env.notices] == "Plan complete (2/2).", "completion notice: " .. tostring(env.notices[#env.notices]))
  assert(last_widget(env) == "", "completed plan must clear widget")
  assert(request_append("input", {}) == nil, "completed plan context must be nil")
  assert(tool_call_before({tool = "write"}).action == "pass", "write must pass after completion")
end

---Test_PlanModeContextAndGuard checks injected context and command transitions.
function Test_Context_ModeAndGuard()
  plan_stub()
  event("session_start", {session_id = "s3"})
  invoke("command:plan", {args = {"on"}})
  local plan_append = request_append("input", {prompt = "analyze"})
  assert(plan_append ~= nil and string.find(plan_append.append, "[PLAN MODE ACTIVE", 1, true),
    "plan context missing")
  assert(string.find(plan_append.append, "plan_write", 1, true), "plan context must mention plan_write")
  assert(string.find(plan_append.append, "Do not attempt to modify files", 1, true),
    "plan context must forbid writes")
  assert(request_append("context", {}) == nil, "context stage must be unused")
  expect_error(function()
    invoke("command:plan", {args = {"execute"}})
  end, "no plan steps")
  invoke("plan_write", {steps = {{text = "Step A"}, {text = "Step B"}}})
  invoke("command:plan", {args = {"execute"}})
  invoke("command:plan", {args = {"done", "1"}})
  local exec_append = request_append("input", {prompt = "continue"})
  assert(type(exec_append) == "table", "execute append missing")
  assert(string.find(exec_append.append, "Completed: 1/2", 1, true), "completed count: " .. exec_append.append)
  assert(string.find(exec_append.append, "2. Step B", 1, true), "remaining step missing: " .. exec_append.append)
  assert(not string.find(exec_append.append, "1. Step A", 1, true), "completed step repeated")
  event("message_end", {role = "assistant", text = "[DONE:2]"})
  assert(invoke("command:plan", {args = {"status"}}):find("Plan mode: off", 1, true),
    "plan should be off after last step")
  assert(request_append("input", {}) == nil, "off mode must not append")
end

---Test_PlanCommandVariants checks toggle, status, clear and errors.
function Test_Command_Variants()
  plan_stub()
  event("session_start", {session_id = "s4"})
  assert(invoke("command:plan", {args = {"status"}}):find("off", 1, true), "initial status")
  assert(invoke("command:plan", {args = {}}):find("Plan mode on", 1, true), "bare toggle on")
  assert(invoke("command:plan", {args = {}}):find("Plan mode off", 1, true), "bare toggle off")
  invoke("command:plan", {args = {"on"}})
  invoke("plan_write", {steps = {{text = "One"}}})
  local status = invoke("command:plan", {args = {"status"}})
  assert(string.find(status, "Plan mode: on (read-only). Steps: 1", 1, true), "plan status: " .. status)
  local cleared = invoke("command:plan", {args = {"clear"}})
  assert(cleared == "Plan cleared.", "clear output: " .. tostring(cleared))
  assert(invoke("command:plan", {args = {"status"}}):find("No plan", 1, true), "clear must reset")
  expect_error(function()
    invoke("command:plan", {args = {"done", "9"}})
  end, "needs a step number")
  expect_error(function()
    invoke("command:plan", {args = {"frobnicate"}})
  end, "unknown action")
end

---Test_WidgetLimit checks widget position, cap, truncation and overflow marker.
function Test_Widget_Limit()
  local env = plan_stub()
  event("session_start", {session_id = "w"})
  invoke("command:plan", {args = {"on"}})
  local steps = {}
  for index = 1, 6 do
    steps[index] = {text = string.rep("a", 100)}
  end
  invoke("plan_write", {steps = steps})
  invoke("command:plan", {args = {"execute"}})
  local widget = env.widgets[#env.widgets]
  assert(widget.position == "above", "widget position: " .. tostring(widget.position))
  local lines = 0
  for line in string.gmatch(widget.text, "[^\n]+") do
    lines = lines + 1
    assert(#line <= 80, "widget line too long: " .. #line)
  end
  assert(lines == 6, "widget line count: " .. lines)
  assert(string.find(widget.text, "Plan 0/6 done", 1, true), "widget header: " .. widget.text)
  assert(string.find(widget.text, "... +2 more", 1, true), "overflow marker: " .. widget.text)
end

---Check exact UTF-8 boundaries with and without the widget suffix.
function Test_Widget_UTF8()
  local env = plan_stub()
  event("session_start", {session_id = "utf8"})
  invoke("command:plan", {args = {"on"}})
  local prefix = string.rep("я", 73)
  local exact = prefix .. "A中😀"
  invoke("plan_write", {steps = {{text = exact}, {text = exact .. "!", done = true}}})
  assert(last_widget(env) == "Plan mode: planning (2 steps)\n[ ] " .. exact .. "\n[x] " .. prefix .. "...")
  local text = string.rep("я", 200)
  invoke("plan_write", {steps = {{text = text}}})
  assert(string.find(invoke("command:plan", {args = {"status"}}), text, 1, true))
  local over_limit = "!" .. text
  expect_error(function()
    invoke("plan_write", {steps = {{text = over_limit}}})
  end, "exceeds 200 characters")
  env.store["plan-mode"] = {mode = "plan", steps = {{text = text}, {text = over_limit}}}
  event("session_info_changed", {session_id = "utf8-restored"})
  local status = invoke("command:plan", {args = {"status"}})
  assert(status:find(text, 1, true), "valid UTF-8 step was not restored")
  assert(not status:find(over_limit, 1, true), "over-limit step was restored")
end

---Test_ValidationErrors checks fail-closed validation of tool and command input.
function Test_Validation_Errors()
  plan_stub()
  event("session_start", {session_id = "v"})
  expect_error(function()
    invoke("plan_write", {steps = {{text = "Outside"}}})
  end, "plan mode is not active")
  invoke("command:plan", {args = {"on"}})
  invoke("plan_write", {steps = {{text = "Keep"}}})
  expect_error(function()
    invoke("plan_write", {steps = "bad"})
  end, "steps must be an array")
  expect_error(function()
    invoke("plan_write", {steps = {foo = "bar"}})
  end, "steps must be an array")
  expect_error(function()
    invoke("plan_write", {steps = {}})
  end, "at least one step")
  expect_error(function()
    invoke("plan_write", {steps = {{text = "   "}}})
  end, "text is required")
  expect_error(function()
    invoke("plan_write", {steps = {{text = "x", done = "yes"}}})
  end, "done must be a boolean")
  expect_error(function()
    invoke("plan_write", {steps = {{text = string.rep("x", 201)}}})
  end, "exceeds 200 characters")
  local many = {}
  for index = 1, 31 do
    many[index] = {text = "step " .. index}
  end
  expect_error(function()
    invoke("plan_write", {steps = many})
  end, "at most 30 steps")
  local status = invoke("command:plan", {args = {"status"}})
  assert(string.find(status, "Keep", 1, true), "failed write clobbered the plan: " .. status)
end

---Test_SessionStateReloadAndErrors checks branch reload, errors and fallback.
function Test_Session_ReloadAndErrors()
  local env = plan_stub()
  event("session_start", {session_id = "b1"})
  invoke("command:plan", {args = {"on"}})
  invoke("plan_write", {steps = {{text = "Main branch"}}})
  invoke("command:plan", {args = {"off"}})
  assert(env.store["plan-mode"].mode == "off", "off mode not persisted")
  env.store["plan-mode"] = {mode = "plan", steps = {{text = "Branch plan", done = false}}}
  event("session_info_changed", {session_id = "b2"})
  assert(invoke("command:plan", {args = {"status"}}):find("Branch plan", 1, true),
    "branch state not reloaded")
  assert(tool_call_before({tool = "write"}).action == "block", "branch plan must block writes")
  env.store["plan-mode"] = nil
  event("session_info_changed", {session_id = "b3"})
  assert(invoke("command:plan", {args = {"status"}}):find("No plan", 1, true),
    "missing branch state must reset")
  env.set_error = "disk full"
  expect_error(function()
    invoke("command:plan", {args = {"on"}})
  end, "plan-mode: session state:")
  env.set_error = nil
  env.get_error = "read failed"
  event("session_info_changed", {session_id = "b4"})
  assert(invoke("command:plan", {args = {"status"}}):find("No plan", 1, true),
    "read error must reset in-memory state")
end

---Test_NoUIAndUnavailableState checks UI-less and no-session fallbacks.
function Test_Fallback_NoUIAndSession()
  plan_stub()
  we.ui = nil
  we.session = nil
  event("session_start", {session_id = "n"})
  invoke("command:plan", {args = {"on"}})
  local out = invoke("plan_write", {steps = {{text = "Works without session"}}})
  assert(out == "[ ] 1. Works without session", "output: " .. tostring(out))
  assert(tool_call_before({tool = "write"}).action == "block", "in-memory plan must block")
  invoke("command:plan", {args = {"execute"}})
  event("message_end", {role = "assistant", text = "[DONE:1]"})
  assert(invoke("command:plan", {args = {"status"}}):find("Last plan: 1/1 done", 1, true),
    "completion without session state failed")
end

---Test_FlagPlanStartsMode checks the --plan flag entering plan mode once.
function Test_Flag_StartsMode()
  plan_stub()
  assert(invoke("flag:plan", {name = "--plan", value = true}) == true, "flag invoke failed")
  event("session_start", {session_id = "f"})
  assert(invoke("command:plan", {args = {"status"}}):find("Plan mode: on", 1, true),
    "flag must start plan mode")
  invoke("command:plan", {args = {"off"}})
  event("session_info_changed", {session_id = "f"})
  assert(invoke("command:plan", {args = {"status"}}):find("Plan mode: off", 1, true),
    "flag must apply only once")
end

---Test_SessionShutdownResets checks widget cleanup on session shutdown.
function Test_Session_ShutdownResets()
  local env = plan_stub()
  event("session_start", {session_id = "x"})
  invoke("command:plan", {args = {"on"}})
  event("session_shutdown", {})
  assert(last_widget(env) == "", "shutdown must clear widget")
  assert(invoke("command:plan", {args = {"status"}}):find("Plan mode: off", 1, true),
    "shutdown must reset mode")
end

---Test_PartialMessageIgnored checks partial message_end updates are ignored.
function Test_Message_PartialIgnored()
  plan_stub()
  event("session_start", {session_id = "p"})
  invoke("command:plan", {args = {"on"}})
  invoke("plan_write", {steps = {{text = "Only step"}}})
  invoke("command:plan", {args = {"execute"}})
  event("message_end", {role = "assistant", text = "[DONE:1]", partial = true})
  assert(invoke("command:plan", {args = {"status"}}):find("[ ] 1. Only step", 1, true),
    "partial message must not complete steps")
end

---Test_UnknownInvocation checks the fallback result for unknown names.
function Test_Unknown_Invocation()
  local out = invoke("nope", {})
  assert(string.find(out, "unknown invocation", 1, true), "unexpected result: " .. tostring(out))
end

-- EOF: "main_test.lua"
