-- File: "main.lua"

-- Plan mode extension: a read-only exploration mode. While plan mode is on,
-- the Lua tool filter blocks every tool except an explicit allowlist of
-- read-only tools and plan_write; the user leaves the mode explicitly with
-- /plan off or starts execution with /plan execute. Plan steps live in
-- branch-aware session state, the model records them with plan_write and
-- marks progress with [DONE:n] tags, and the TUI shows a widget above the
-- editor.
-- Permissions: session-state true, request-append [input].

---State key in branch-aware we.session.state.
---@type string
local STATE_KEY = "plan-mode"

---Mode value: plan mode is off (normal tool access).
---@type string
local MODE_OFF = "off"

---Mode value: read-only exploration; write tools are blocked.
---@type string
local MODE_PLAN = "plan"

---Mode value: full tool access while executing the recorded plan.
---@type string
local MODE_EXECUTE = "execute"

---Maximum number of plan steps kept.
---@type integer
local MAX_STEPS = 30

---Maximum characters in one plan step text.
---@type integer
local MAX_TEXT_CHARS = 200

---Maximum number of steps shown in the TUI widget.
---@type integer
local WIDGET_STEPS = 4

---Maximum characters per widget line.
---@type integer
local WIDGET_LINE_CHARS = 80

---First widget slot, independent from the todo widget in the second slot.
---@type string
local WIDGET_POSITION = "above"

---Tool names allowed while plan mode is on. Everything else is blocked,
---including bash (the filter sees no arguments), edit, write, agent and MCP
---tools; unknown tools are blocked fail-closed.
---@type table<string, boolean>
local PLAN_ALLOWED_TOOLS = {
  read = true,
  grep = true,
  find = true,
  ls = true,
  idx = true,
  web_search = true,
  web_fetch = true,
  plan_write = true,
}

---Context appended to user input while plan mode is on.
---@type string
local PLAN_CONTEXT = table.concat({
  "[PLAN MODE ACTIVE - read-only exploration]",
  "You are in plan mode. Write tools (write, edit), bash, subagents (agent)",
  "and external/MCP tools are blocked until the user explicitly leaves plan",
  "mode with /plan off or starts execution with /plan execute.",
  "Use read-only tools (read, grep, find, ls, idx, web_search, web_fetch)",
  "to inspect the workspace.",
  "Produce a concise numbered plan and record its steps with the plan_write",
  "tool: pass the complete ordered list of steps, each with text and an",
  "optional done flag.",
  "Do not attempt to modify files or run commands.",
}, "\n")

---One plan step.
---@class PlanStep
---@field text string Step description, 1..200 characters.
---@field done boolean True when the step is completed.

---Tool input schema for plan_write.
---@class PlanSchema
---@field type string JSON object type.
---@field properties table<string, unknown> Property schemas keyed by name.
---@field required string[] Required property names.

---plan_write arguments supplied by the model.
---@class PlanWriteArgs
---@field steps? PlanStep[] Complete replacement list; missing or non-array is an error.

---plan_write registration descriptor.
---@class PlanTool
---@field name string Host tool name.
---@field description string Tool usage shown to the model.
---@field schema PlanSchema JSON schema of the tool arguments.

---Plan command registration descriptor.
---@class PlanCommand
---@field name string Slash command name without the slash.
---@field description string Short command description shown in help.

---Host bindings returned by register().
---@class PlanRegistration
---@field tools PlanTool[] Registered tools.
---@field commands PlanCommand[] Registered commands.
---@field hooks string[] Lifecycle hook names that call event().

---Active mode of the current session: off, plan or execute.
---@type string
local current_mode = MODE_OFF

---Recorded plan steps of the current session.
---@type PlanStep[]
local current_steps = {}

---Whether the --plan flag requested plan mode at the next session_start.
---@type boolean
local start_in_plan = false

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

---Find the first byte beyond a UTF-8 character limit by counting leading bytes.
---@param text string UTF-8 text.
---@param limit integer Maximum number of code points.
---@return integer|nil Byte offset of the first excess character, or nil if all fit.
local function overflow_at(text, limit)
  if #text <= limit then
    return nil
  end
  local count = 0
  for i = 1, #text do
    local byte = string.byte(text, i)
    if byte < 128 or byte >= 192 then
      count = count + 1
      if count > limit then
        return i
      end
    end
  end
  return nil
end

---Check whether a table is a dense array without string keys.
---@param raw unknown Candidate sequence/cartesian value.
---@return boolean True for a table with only dense numeric keys 1..n.
local function is_array(raw)
  if type(raw) ~= "table" then
    return false
  end
  local count = 0
  for key in pairs(raw) do
    if type(key) ~= "number" or key ~= math.floor(key) or key < 1 then
      return false
    end
    count = count + 1
  end
  return count == #raw
end

---Return the branch-aware session state API table when the host provides it.
---@return table|nil Session state API table or nil when unavailable.
local function session_state_api()
  if type(we) ~= "table" or type(we.session) ~= "table" then
    return nil
  end
  local api = we.session.state
  if type(api) ~= "table" or type(api.get) ~= "function"
      or type(api.set) ~= "function" then
    return nil
  end
  return api
end

---Clone plan steps into a plain JSON-compatible table.
---@param steps PlanStep[] Steps to clone.
---@return PlanStep[] Independent copy of the steps.
local function clone_steps(steps)
  local out = {}
  for index = 1, #steps do
    out[index] = {text = steps[index].text, done = steps[index].done}
  end
  return out
end

---Serialize the active state for we.session.state.
---@return table State table with mode and steps.
local function snapshot()
  return {mode = current_mode, steps = clone_steps(current_steps)}
end

---Read the persisted state from session state; errors mean no persisted state.
---@return table|nil Persisted state table or nil.
local function load_session_state()
  local api = session_state_api()
  if api == nil then
    return nil
  end
  local ok, value = pcall(api.get, STATE_KEY)
  if not ok or type(value) ~= "table" then
    return nil
  end
  return value
end

---Persist the active state; unavailable session state keeps an in-memory
---fallback, while other host errors propagate to the caller.
local function save_session_state()
  local api = session_state_api()
  if api == nil then
    return
  end
  local ok, err = pcall(api.set, STATE_KEY, snapshot())
  if ok then
    return
  end
  local message = tostring(err)
  if string.find(message, "unavailable", 1, true) then
    return
  end
  error("plan-mode: session state: " .. message)
end

---Rebuild current_mode/current_steps from raw persisted state leniently.
---@param raw unknown Persisted state table or nil.
local function restore_state(raw)
  current_mode = MODE_OFF
  current_steps = {}
  if type(raw) ~= "table" then
    return
  end
  local mode = raw.mode
  if mode == MODE_PLAN or mode == MODE_EXECUTE or mode == MODE_OFF then
    current_mode = mode
  end
  if is_array(raw.steps) then
    local steps = {}
    for index = 1, #raw.steps do
      local entry = raw.steps[index]
      if type(entry) == "table" and type(entry.text) == "string" then
        local text = trim_text(entry.text)
        if text ~= "" and not overflow_at(text, MAX_TEXT_CHARS) then
          steps[#steps + 1] = {text = text, done = entry.done == true}
          if #steps >= MAX_STEPS then
            break
          end
        end
      end
    end
    current_steps = steps
  end
  if current_mode == MODE_EXECUTE and #current_steps == 0 then
    current_mode = MODE_OFF
  end
end

---Validate and normalize plan_write steps; invalid input raises a Lua error.
---@param raw unknown Value passed as args.steps by the model.
---@return PlanStep[] Clean list ready to store.
local function validate_steps(raw)
  if not is_array(raw) then
    error("plan_write: steps must be an array of items")
  end
  if #raw == 0 then
    error("plan_write: at least one step is required")
  end
  if #raw > MAX_STEPS then
    error(string.format("plan_write: at most %d steps are allowed", MAX_STEPS))
  end
  local steps = {}
  for index = 1, #raw do
    local entry = raw[index]
    if type(entry) ~= "table" then
      error(string.format("plan_write: step %d must be an object", index))
    end
    local text = trim_text(entry.text)
    if text == "" then
      error(string.format("plan_write: step %d text is required", index))
    end
    if overflow_at(text, MAX_TEXT_CHARS) then
      error(string.format("plan_write: step %d text exceeds %d characters", index, MAX_TEXT_CHARS))
    end
    local done = entry.done
    if done == nil then
      done = false
    elseif type(done) ~= "boolean" then
      error(string.format("plan_write: step %d done must be a boolean", index))
    end
    steps[#steps + 1] = {text = text, done = done}
  end
  return steps
end

---Count completed steps.
---@return integer Number of completed steps in current_steps.
local function done_count()
  local count = 0
  for index = 1, #current_steps do
    if current_steps[index].done then
      count = count + 1
    end
  end
  return count
end

---Render the numbered plan steps.
---@param steps PlanStep[] Steps to render.
---@return string Lines with "[ ]"/"[x]" markers or "No plan steps.".
local function format_steps(steps)
  if #steps == 0 then
    return "No plan steps."
  end
  local lines = {}
  for index = 1, #steps do
    local mark = "[ ]"
    if steps[index].done then
      mark = "[x]"
    end
    lines[#lines + 1] = string.format("%s %d. %s", mark, index, steps[index].text)
  end
  return table.concat(lines, "\n")
end

---Format the /plan status output for the current mode and steps.
---@return string Human-readable mode and step summary.
local function format_status()
  if current_mode == MODE_OFF then
    if #current_steps == 0 then
      return "Plan mode: off. No plan."
    end
    return string.format("Plan mode: off. Last plan: %d/%d done\n%s",
      done_count(), #current_steps, format_steps(current_steps))
  end
  if current_mode == MODE_PLAN then
    if #current_steps == 0 then
      return "Plan mode: on (read-only). No steps recorded yet."
    end
    return string.format("Plan mode: on (read-only). Steps: %d\n%s",
      #current_steps, format_steps(current_steps))
  end
  return string.format("Plan mode: execute. Progress: %d/%d done\n%s",
    done_count(), #current_steps, format_steps(current_steps))
end

---Build the compact TUI widget text for the current state.
---@return string Widget text or an empty string when the mode is off.
local function widget_text()
  if current_mode == MODE_OFF then
    return ""
  end
  local header
  if current_mode == MODE_PLAN then
    if #current_steps == 0 then
      header = "Plan mode: planning (no steps yet)"
    else
      header = string.format("Plan mode: planning (%d steps)", #current_steps)
    end
  else
    header = string.format("Plan %d/%d done", done_count(), #current_steps)
  end
  local lines = {header}
  local shown = #current_steps
  if shown > WIDGET_STEPS then
    shown = WIDGET_STEPS
  end
  for index = 1, shown do
    local mark = "[ ]"
    if current_steps[index].done then
      mark = "[x]"
    end
    local line = mark .. " " .. current_steps[index].text
    if overflow_at(line, WIDGET_LINE_CHARS) then
      local cut = overflow_at(line, WIDGET_LINE_CHARS - 3)
      line = string.sub(line, 1, cut - 1) .. "..."
    end
    lines[#lines + 1] = line
  end
  if #current_steps > shown then
    lines[#lines + 1] = string.format("... +%d more", #current_steps - shown)
  end
  return table.concat(lines, "\n")
end

---Update the TUI widget above the editor; UI-less runs skip it silently.
local function refresh_widget()
  if type(we.ui) ~= "table" or type(we.ui.setWidget) ~= "function" then
    return
  end
  pcall(we.ui.setWidget, WIDGET_POSITION, widget_text())
end

---Show a short TUI notice; UI-less runs skip it silently.
---@param text string Notice text.
local function notify(text)
  if type(we.ui) ~= "table" or type(we.ui.notify) ~= "function" then
    return
  end
  pcall(we.ui.notify, text)
end

---Enter plan mode, resetting any previous plan.
---@return string Command confirmation text.
local function enter_plan_mode()
  current_mode = MODE_PLAN
  current_steps = {}
  save_session_state()
  refresh_widget()
  return "Plan mode on (read-only). Use /plan execute to start the plan or /plan off to leave."
end

---Leave plan or execute mode; draft or completed steps stay for status.
---@return string Command confirmation text.
local function leave_plan_mode()
  current_mode = MODE_OFF
  save_session_state()
  refresh_widget()
  return "Plan mode off. Full tool access restored."
end

---Finish execution when every step is marked done.
---@return boolean True when the plan completed and the mode switched off.
local function finish_if_complete()
  if current_mode ~= MODE_EXECUTE or #current_steps == 0 then
    return false
  end
  if done_count() < #current_steps then
    return false
  end
  local total = #current_steps
  current_mode = MODE_OFF
  save_session_state()
  refresh_widget()
  notify(string.format("Plan complete (%d/%d).", total, total))
  return true
end

---Replace the plan steps from the model tool call.
---@param args PlanWriteArgs Tool arguments with the complete list.
---@return string Numbered list confirmation for the model.
local function plan_write(args)
  if type(args) ~= "table" then
    error("plan_write: arguments must be a table")
  end
  if current_mode == MODE_OFF then
    error("plan_write: plan mode is not active; ask the user to run /plan first (do not retry)")
  end
  current_steps = validate_steps(args.steps)
  save_session_state()
  refresh_widget()
  finish_if_complete()
  return format_steps(current_steps)
end

---Validate and apply a done/undone command for one step index.
---@param action string "done" or "undone".
---@param raw_index unknown Step index supplied by the command.
---@return string Command output after the change.
local function mark_step(action, raw_index)
  local index = tonumber(raw_index)
  if index == nil or index ~= math.floor(index) or index < 1 or index > #current_steps then
    error(string.format("plan: %s needs a step number 1..%d", action, #current_steps))
  end
  current_steps[index].done = action == "done"
  save_session_state()
  refresh_widget()
  finish_if_complete()
  return format_status()
end

---Execute the /plan command against the active session state.
---@param args table Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function plan_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = "toggle"
  if argv[1] ~= nil then
    action = string.lower(trim_text(tostring(argv[1])))
  end
  if action == "" then
    action = "toggle"
  end
  if action == "toggle" then
    if current_mode == MODE_PLAN then
      return leave_plan_mode()
    end
    return enter_plan_mode()
  end
  if action == "status" or action == "show" or action == "list" then
    return format_status()
  end
  if action == "on" then
    if current_mode == MODE_PLAN then
      return format_status()
    end
    return enter_plan_mode()
  end
  if action == "off" then
    return leave_plan_mode()
  end
  if action == "clear" then
    current_mode = MODE_OFF
    current_steps = {}
    save_session_state()
    refresh_widget()
    return "Plan cleared."
  end
  if action == "execute" then
    if #current_steps == 0 then
      error("plan: no plan steps; record a plan with plan_write first")
    end
    current_mode = MODE_EXECUTE
    for index = 1, #current_steps do
      current_steps[index].done = false
    end
    save_session_state()
    refresh_widget()
    return string.format("Plan execution started (full tool access). Steps: %d. After each step include a [DONE:n] tag.", #current_steps)
  end
  if action == "done" or action == "undone" then
    return mark_step(action, argv[2])
  end
  error("plan: unknown action; use /plan [on|off|execute|clear|status|done N|undone N]")
end

---Set the --plan flag so the next session_start enters plan mode.
---@param args table Flag payload with name and value.
---@return boolean True when the flag was applied.
local function set_plan_flag(args)
  local value = true
  if type(args) == "table" and args.value ~= nil then
    value = args.value ~= false
  end
  start_in_plan = value
  return true
end

---Handle lifecycle hooks: restore/refresh state and track [DONE:n] markers.
---@param name string Lifecycle hook name.
---@param payload table|nil Event payload; session_start and message_end carry data.
function event(name, payload)
  if name == "session_start" or name == "session_info_changed" then
    restore_state(load_session_state())
    if name == "session_start" and start_in_plan then
      current_mode = MODE_PLAN
      start_in_plan = false
      save_session_state()
    end
    refresh_widget()
    return
  end
  if name == "session_shutdown" then
    current_mode = MODE_OFF
    current_steps = {}
    refresh_widget()
    return
  end
  if name == "message_end" then
    if current_mode ~= MODE_EXECUTE or #current_steps == 0 then
      return
    end
    if type(payload) ~= "table" or payload.role ~= "assistant"
        or payload.partial == true or type(payload.text) ~= "string" then
      return
    end
    local changed = false
    for index = 1, #current_steps do
      if not current_steps[index].done
          and string.find(payload.text, "[DONE:" .. tostring(index) .. "]", 1, true) then
        current_steps[index].done = true
        changed = true
      end
    end
    if changed then
      save_session_state()
      refresh_widget()
      finish_if_complete()
    end
  end
end

---Append mode instructions to the user input before a request is built.
---The host passes only stages declared in permissions.request-append.
---@param stage string Request stage name (input, context, session_before_compact).
---@param data table|nil Stage metadata supplied by the host.
---@return table|nil Append payload or nil when no context is needed.
function request_append(stage, data)
  local _ = data
  if stage ~= "input" then
    return nil
  end
  if current_mode == MODE_PLAN then
    return {append = PLAN_CONTEXT}
  end
  if current_mode == MODE_EXECUTE and #current_steps > 0 then
    local remaining = {}
    for index = 1, #current_steps do
      if not current_steps[index].done then
        remaining[#remaining + 1] = string.format("%d. %s", index, current_steps[index].text)
      end
    end
    if #remaining == 0 then
      return nil
    end
    local text = string.format(
      "[EXECUTING PLAN - full tool access]\nCompleted: %d/%d.\nRemaining steps:\n%s\n"
        .. "Execute the remaining steps in order. After completing a step, include a [DONE:n] tag where n is the step number.",
      done_count(), #current_steps, table.concat(remaining, "\n"))
    return {append = text}
  end
  return nil
end

---Synchronous tool filter: block every non-read-only tool while plan mode is on.
---@param call table|nil Tool call copy with id, tool and masked resource; no input.
---@return table Decision table with the single action field.
function tool_call_before(call)
  if current_mode ~= MODE_PLAN then
    return {action = "pass"}
  end
  local tool = ""
  if type(call) == "table" and type(call.tool) == "string" then
    tool = call.tool
  end
  if PLAN_ALLOWED_TOOLS[tool] then
    return {action = "pass"}
  end
  return {action = "block"}
end

---Set the --plan flag handler and register the plan_write tool, /plan
---command and lifecycle hooks.
---@return PlanRegistration Host bindings for the tool, command, flag and hooks.
function register()
  if type(registerFlag) == "function" then
    registerFlag("--plan", {
      type = "bool",
      description = "Start in plan mode (read-only exploration)",
      handler = set_plan_flag,
    })
  end
  return {
    tools = {{
      name = "plan_write",
      description = "Record the complete ordered plan for this session. "
        .. "Requires active plan mode or execute mode; if plan mode is not active, "
        .. "ask the user to run /plan and do not retry. Each step has text and an "
        .. "optional done boolean. Returns the numbered plan steps.",
      schema = {
        type = "object",
        properties = {
          steps = {
            type = "array",
            description = "Complete ordered plan steps; replaces the stored plan.",
            items = {
              type = "object",
              properties = {
                text = {type = "string", description = "Step description, 1..200 characters."},
                done = {type = "boolean", description = "True when the step is completed."},
              },
              required = {"text"},
            },
          },
        },
        required = {"steps"},
      },
    }},
    commands = {{
      name = "plan",
      description = "Manage the session plan",
      subcommands = {
        {name = "on", description = "Enable plan mode"},
        {name = "off", description = "Disable plan mode"},
        {name = "toggle", description = "Toggle plan mode"},
        {name = "execute", description = "Execute the current plan"},
        {name = "clear", description = "Clear the current plan"},
        {name = "status", description = "Show plan status"},
        {name = "show", description = "Alias for status"},
        {name = "list", description = "Alias for status"},
        {name = "done", description = "Complete a step: done N"},
        {name = "undone", description = "Reopen a step: undone N"},
      },
    }},
    hooks = {"session_start", "session_info_changed", "session_shutdown", "message_end"},
  }
end

---Dispatch tool, command, flag and renderer invocations from the host.
---@param name string Host invocation name (plan_write, command:plan, flag:plan).
---@param args table|nil Arguments supplied by the host.
---@return string|boolean|table Tool/command output or invocation result.
function invoke(name, args)
  if name == "plan_write" then
    local payload = args
    if type(payload) ~= "table" then
      payload = {}
    end
    return plan_write(payload)
  end
  if name == "command:plan" then
    return plan_command(args)
  end
  if name == "flag:plan" then
    return set_plan_flag(args)
  end
  return "plan-mode: unknown invocation " .. tostring(name)
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
