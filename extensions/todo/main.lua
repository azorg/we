-- File: "main.lua"

-- Session todo list extension: the model calls todo_write with the complete
-- list, the user manages it with /todo, and the TUI shows a compact widget
-- above the editor. Items are stored per session in we.storage.
-- Permissions: storage true.

---Default storage namespace when the host reports no session id.
---@type string
local DEFAULT_SESSION = "default"

---Maximum number of items kept per session.
---@type integer
local MAX_ITEMS = 50

---Maximum characters in one todo text.
---@type integer
local MAX_TEXT_CHARS = 200

---Maximum number of items shown in the TUI widget.
---@type integer
local WIDGET_ITEMS = 4

---Maximum characters per widget item line.
---@type integer
local WIDGET_LINE_CHARS = 80

---Second widget slot, displayed above the editor without replacing plan mode.
---@type string
local WIDGET_POSITION = "below"

---Guidance shared by both reminders to avoid prompting redundant writes.
---@type string
local UNCHANGED_GUIDANCE = "If nothing changed, continue working without calling todo_write."

---Short reminder appended to a todo_write result while items remain open.
---@type string
local TOOL_REMINDER_OPEN = "TODO: %d open. Update the full list only when it changes; mark finished items done=true and use todos=[] when done. "
  .. UNCHANGED_GUIDANCE

---Short reminder appended to a todo_write result after all items are done.
---@type string
local TOOL_REMINDER_DONE = "TODO: all items done. Clear the list with todos=[]."

---Short reminder injected into the request context while items remain open.
---@type string
local CONTEXT_REMINDER = "[TODO] %d of %d items still open. Update the full list only when it changes; mark finished items done=true and use todos=[] when done. "
  .. UNCHANGED_GUIDANCE

---One stored todo item.
---@class TodoItem
---@field text string Task text, 1..200 characters.
---@field done boolean True when the task is completed.

---Tool input schema for todo_write.
---@class TodoSchema
---@field type string JSON object type.
---@field properties table<string, unknown> Property schemas keyed by name.
---@field required string[] Required property names.

---todo_write arguments supplied by the model.
---@class TodoWriteArgs
---@field todos? TodoItem[] Complete replacement list; missing or non-array is an error.

---todo_write registration descriptor.
---@class TodoTool
---@field name string Host tool name.
---@field description string Tool usage shown to the model.
---@field schema TodoSchema JSON schema of the tool arguments.

---todo command registration descriptor.
---@class TodoCommand
---@field name string Slash command name without the slash.
---@field description string Short command description shown in help.

---Host bindings returned by register().
---@class TodoRegistration
---@field tools TodoTool[] Registered tools.
---@field commands TodoCommand[] Registered commands.
---@field hooks string[] Lifecycle hook names that call event().

---Session id of the active session from session_start.
---@type string
local active_session = DEFAULT_SESSION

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
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 128 or byte >= 192 then
      count = count + 1
      if count > limit then
        return index
      end
    end
  end
  return nil
end

---Build the storage key of one session todo list.
---@param session string Session namespace returned by session_start.
---@return string Storage key for the session list.
local function storage_key(session)
  return "todos:" .. session
end

---Resolve the session namespace from a hook payload.
---@param payload table|nil Hook payload that may carry session_id.
---@param fallback string Namespace used when session_id is absent.
---@return string Session namespace for storage.
local function payload_session(payload, fallback)
  if type(payload) == "table" and payload.session_id ~= nil then
    local session = trim_text(tostring(payload.session_id))
    if session == "" then
      return DEFAULT_SESSION
    end
    return session
  end
  return fallback
end

---Load and sanitize the stored todo list of one session.
---Storage or decoding errors are treated as an empty list.
---@param session string Session namespace returned by session_start.
---@return TodoItem[] List of valid stored items in order.
local function load_items(session)
  local ok, raw = pcall(we.storage.get, storage_key(session))
  if not ok or type(raw) ~= "table" then
    return {}
  end
  local items = {}
  for index = 1, #raw do
    local entry = raw[index]
    if type(entry) == "table" and type(entry.text) == "string" then
      local text = trim_text(entry.text)
      if text ~= "" and not overflow_at(text, MAX_TEXT_CHARS) then
        items[#items + 1] = {text = text, done = entry.done == true}
        if #items >= MAX_ITEMS then
          break
        end
      end
    end
  end
  return items
end

---Persist the todo list of one session; storage errors raise a Lua error.
---@param session string Session namespace returned by session_start.
---@param items TodoItem[] List to store as the complete session list.
local function save_items(session, items)
  local ok, err = pcall(we.storage.set, storage_key(session), items)
  if not ok then
    error("todo: storage.set failed: " .. tostring(err))
  end
end

---Render the numbered list returned by the tool and the command.
---@param items TodoItem[] List to render.
---@return string Text with "[ ]"/"[x]" markers, or "No todos.".
local function format_items(items)
  if #items == 0 then
    return "No todos."
  end
  local lines = {}
  for index = 1, #items do
    local item = items[index]
    local mark = "[ ]"
    if item.done then
      mark = "[x]"
    end
    lines[#lines + 1] = string.format("%s %d. %s", mark, index, item.text)
  end
  return table.concat(lines, "\n")
end

---Count items that are not marked done.
---@param items TodoItem[] List to inspect.
---@return integer Number of open items.
local function open_count(items)
  local open = 0
  for index = 1, #items do
    if not items[index].done then
      open = open + 1
    end
  end
  return open
end

---Build the todo_write result with a short closing reminder.
---@param items TodoItem[] List written by the model.
---@return string Numbered list and reminder text.
local function format_tool_result(items)
  local text = format_items(items)
  if #items == 0 then
    return text
  end
  local open = open_count(items)
  if open > 0 then
    return text .. "\n" .. string.format(TOOL_REMINDER_OPEN, open)
  end
  return text .. "\n" .. TOOL_REMINDER_DONE
end

---Build the compact TUI widget text for one list.
---@param items TodoItem[] List to show.
---@return string Widget text or an empty string for an empty list.
local function widget_text(items)
  if #items == 0 then
    return ""
  end
  local done_count = 0
  for index = 1, #items do
    if items[index].done then
      done_count = done_count + 1
    end
  end
  local lines = {string.format("Todo %d/%d done", done_count, #items)}
  local shown = #items
  if shown > WIDGET_ITEMS then
    shown = WIDGET_ITEMS
  end
  for index = 1, shown do
    local item = items[index]
    local mark = "[ ]"
    if item.done then
      mark = "[x]"
    end
    local line = mark .. " " .. item.text
    if overflow_at(line, WIDGET_LINE_CHARS) then
      local cut = overflow_at(line, WIDGET_LINE_CHARS - 3)
      line = string.sub(line, 1, cut - 1) .. "..."
    end
    lines[#lines + 1] = line
  end
  if #items > shown then
    lines[#lines + 1] = string.format("... +%d more", #items - shown)
  end
  return table.concat(lines, "\n")
end

---Update the TUI widget above the editor; UI-less runs skip it silently.
---@param items TodoItem[] List to display.
local function update_widget(items)
  if type(we.ui) ~= "table" or type(we.ui.setWidget) ~= "function" then
    return
  end
  pcall(we.ui.setWidget, WIDGET_POSITION, widget_text(items))
end

---Validate and normalize the todo_write array; invalid input raises a Lua error.
---@param raw unknown Value passed as args.todos by the model.
---@return TodoItem[] Clean list ready to store.
local function validate_items(raw)
  if type(raw) ~= "table" then
    error("todo_write: todos must be an array of items")
  end
  local count = 0
  for key in pairs(raw) do
    if type(key) ~= "number" then
      error("todo_write: todos must be an array of items")
    end
    count = count + 1
  end
  if count ~= #raw then
    error("todo_write: todos must be an array of items")
  end
  if #raw > MAX_ITEMS then
    error(string.format("todo_write: at most %d todos are allowed", MAX_ITEMS))
  end
  local items = {}
  for index = 1, #raw do
    local entry = raw[index]
    if type(entry) ~= "table" then
      error(string.format("todo_write: item %d must be an object", index))
    end
    local text = trim_text(entry.text)
    if text == "" then
      error(string.format("todo_write: item %d text is required (use field text, 1..200 characters; do not use content)", index))
    end
    if overflow_at(text, MAX_TEXT_CHARS) then
      error(string.format("todo_write: item %d text exceeds %d characters", index, MAX_TEXT_CHARS))
    end
    local done = entry.done
    if done == nil then
      done = false
    elseif type(done) ~= "boolean" then
      error(string.format("todo_write: item %d done must be a boolean", index))
    end
    items[#items + 1] = {text = text, done = done}
  end
  return items
end

---Replace the active session todos from the model tool call.
---@param args TodoWriteArgs Tool arguments with the complete list.
---@return string Numbered list confirmation for the model.
local function todo_write(args)
  if type(args) ~= "table" then
    error("todo_write: arguments must be a table")
  end
  local items = validate_items(args.todos)
  save_items(active_session, items)
  update_widget(items)
  return format_tool_result(items)
end

---Execute the /todo command against the active session list.
---@param args table Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function todo_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = "list"
  if argv[1] ~= nil then
    action = string.lower(trim_text(tostring(argv[1])))
  end
  if action == "" then
    action = "list"
  end
  local items = load_items(active_session)
  if action == "list" or action == "show" then
    return format_items(items)
  end
  if action == "clear" then
    save_items(active_session, {})
    update_widget({})
    return "Cleared todos."
  end
  if action == "add" then
    local words = {}
    for index = 2, #argv do
      words[#words + 1] = tostring(argv[index])
    end
    local text = trim_text(table.concat(words, " "))
    if text == "" then
      error("todo: usage: /todo add <text>")
    end
    if overflow_at(text, MAX_TEXT_CHARS) then
      error(string.format("todo: text exceeds %d characters", MAX_TEXT_CHARS))
    end
    if #items >= MAX_ITEMS then
      error(string.format("todo: at most %d items are allowed", MAX_ITEMS))
    end
    items[#items + 1] = {text = text, done = false}
    save_items(active_session, items)
    update_widget(items)
    return format_items(items)
  end
  if action == "done" or action == "undone" or action == "rm" or action == "remove" then
    local index = tonumber(argv[2])
    if index == nil or index ~= math.floor(index) or index < 1 or index > #items then
      error(string.format("todo: %s needs an item number 1..%d", action, #items))
    end
    if action == "done" then
      items[index].done = true
    elseif action == "undone" then
      items[index].done = false
    else
      table.remove(items, index)
    end
    save_items(active_session, items)
    update_widget(items)
    return format_items(items)
  end
  error("todo: unknown action; use list, add, done, undone, rm or clear")
end

---Append a short reminder while TODO items remain open.
---@param stage string Request stage supplied by the host.
---@param data table|nil Stage metadata supplied by the host.
---@return table|nil Append payload with the reminder, or nil when all done.
function request_append(stage, data)
  if stage ~= "context" then
    return nil
  end
  local _ = data
  local items = load_items(active_session)
  local open = open_count(items)
  if open == 0 then
    return nil
  end
  return {append = string.format(CONTEXT_REMINDER, open, #items)}
end

---Register the todo_write tool, /todo command and session hooks.
---@return TodoRegistration Host bindings for the tool, command and hooks.
function register()
  return {
    tools = {{
      name = "todo_write",
      description = "Session TODO list. Call only when the list changes. Always pass the complete list: mark finished "
        .. "items done=true immediately, and send todos=[] when all work is "
        .. "finished or abandoned. Never leave stale unchecked items. "
        .. "Each item is {text: string (1..200 characters), done: boolean}; use the field "
        .. "text, not content. Returns the numbered list.",
      schema = {
        type = "object",
        properties = {
          todos = {
            type = "array",
            description = "Complete ordered todo list; replaces the stored list.",
            items = {
              type = "object",
              properties = {
                text = {type = "string", description = "Task text, 1..200 characters."},
                done = {type = "boolean", description = "True when the task is completed."},
              },
              required = {"text"},
            },
          },
        },
        required = {"todos"},
      },
    }},
    commands = {{
      name = "todo",
      description = "Show or edit session todos",
      subcommands = {
        {name = "list", description = "Show tasks"},
        {name = "show", description = "Alias for list"},
        {name = "add", description = "Add a task: add <text>"},
        {name = "done", description = "Complete a task: done N"},
        {name = "undone", description = "Reopen a task: undone N"},
        {name = "rm", description = "Remove a task: rm N"},
        {name = "remove", description = "Alias for rm"},
        {name = "clear", description = "Clear all session tasks"},
      },
    }},
    hooks = {"session_start", "session_info_changed", "session_shutdown"},
  }
end

---Dispatch tool and command invocations from the host.
---@param name string Tool name or command:<command> name.
---@param args table Arguments supplied by the host.
---@return string Tool or command text output.
function invoke(name, args)
  if name == "todo_write" then
    local payload = args
    if type(payload) ~= "table" then
      payload = {}
    end
    return todo_write(payload)
  end
  if name == "command:todo" then
    return todo_command(args)
  end
  return "todo: unknown invocation " .. tostring(name)
end

---Handle lifecycle hooks: select the session list and refresh the widget.
---@param name string Lifecycle hook name.
---@param payload TodoWriteArgs|table|nil Event payload; session_id selects the list.
function event(name, payload)
  if name == "session_start" then
    active_session = payload_session(payload, DEFAULT_SESSION)
    update_widget(load_items(active_session))
  elseif name == "session_info_changed" then
    active_session = payload_session(payload, active_session)
    update_widget(load_items(active_session))
  elseif name == "session_shutdown" then
    update_widget({})
    active_session = DEFAULT_SESSION
  end
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
