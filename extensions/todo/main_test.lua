-- File: "main_test.lua"

-- In-memory host stubs for the todo extension tests. Each test runs in a
-- fresh Lua VM, so creating stubs per test keeps state isolated.

---todo_stub installs in-memory storage and a widget recorder.
---@return table Stub state with store, widgets and session helpers.
local function todo_stub()
  local state = {store = {}, widgets = {}}

  ---storage_get returns a stored value by key.
  ---@param key string Storage key.
  ---@return unknown Stored value or nil.
  local function storage_get(key)
    return state.store[key]
  end

  ---storage_set stores a value by key.
  ---@param key string Storage key.
  ---@param value unknown Value to store.
  local function storage_set(key, value)
    state.store[key] = value
  end

  ---set_widget records a widget update.
  ---@param position string Widget position.
  ---@param text string Widget text.
  local function set_widget(position, text)
    state.widgets[#state.widgets + 1] = {position = position, text = text}
  end

  we.storage = {get = storage_get, set = storage_set}
  we.ui = {setWidget = set_widget}
  return state
end

---Test_Register_Commands verifies the tool, command and hook registration.
function Test_Register_Commands()
  local spec = register()
  assert(#spec.tools == 1, "expected one tool")
  assert(spec.tools[1].name == "todo_write", "tool name: " .. tostring(spec.tools[1].name))
  assert(spec.tools[1].schema.type == "object", "schema type")
  assert(spec.tools[1].schema.required[1] == "todos", "schema must require todos")
  assert(spec.tools[1].schema.properties.todos.type == "array", "todos property type")
  assert(string.find(spec.tools[1].description, "done=true", 1, true),
    "tool description must tell the model to mark done items")
  assert(string.find(spec.tools[1].description, "todos=[]", 1, true),
    "tool description must tell the model to clear finished lists")
  assert(string.find(spec.tools[1].description, "not content", 1, true),
    "tool description must name the text field")
  assert(type(request_append) == "function", "request_append missing")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "todo", "command name: " .. tostring(spec.commands[1].name))
  assert(table.concat(spec.hooks, ",") == "session_start,session_info_changed,session_shutdown", "hooks mismatch")
end

---Test_Todo_WriteAndList checks todo_write, /todo list and the widget.
function Test_Todo_WriteAndList()
  local state = todo_stub()
  event("session_start", {session_id = "s1"})
  local out = invoke("todo_write", {
    todos = {
      {text = "Write tests", done = false},
      {text = "Run gates", done = true},
    },
  })
  local expected = "[ ] 1. Write tests\n[x] 2. Run gates"
  assert(string.sub(out, 1, #expected) == expected, "tool output: " .. tostring(out))
  assert(string.find(out, "TODO: 1 open", 1, true), "missing open reminder: " .. tostring(out))
  assert(state.store["todos:s1"][2].done == true, "item not stored")
  local list = invoke("command:todo", {args = {"list"}})
  assert(list == expected, "command list: " .. tostring(list))
  local widget = state.widgets[#state.widgets]
  assert(widget.position == "below", "widget position: " .. tostring(widget.position))
  assert(string.find(widget.text, "Todo 1/2 done", 1, true), "widget text: " .. tostring(widget.text))
end

---Test_Todo_CommandEdits checks add/done/undone/rm/clear edits.
function Test_Todo_CommandEdits()
  local state = todo_stub()
  event("session_start", {session_id = "s2"})
  invoke("command:todo", {args = {"add", "First", "task"}})
  invoke("command:todo", {args = {"add", "Second"}})
  local out = invoke("command:todo", {args = {"done", "1"}})
  assert(out == "[x] 1. First task\n[ ] 2. Second", "done output: " .. tostring(out))
  out = invoke("command:todo", {args = {"undone", "1"}})
  assert(out == "[ ] 1. First task\n[ ] 2. Second", "undone output: " .. tostring(out))
  out = invoke("command:todo", {args = {"rm", "2"}})
  assert(out == "[ ] 1. First task", "rm output: " .. tostring(out))
  out = invoke("command:todo", {args = {"clear"}})
  assert(out == "Cleared todos.", "clear output: " .. tostring(out))
  assert(#state.store["todos:s2"] == 0, "clear must store empty list")
  assert(invoke("command:todo", {args = {}}) == "No todos.", "empty list output")
  assert(state.widgets[#state.widgets].text == "", "clear must empty widget")
end

---Test_Todo_SessionIsolation checks per-session storage keys and defaults.
function Test_Todo_SessionIsolation()
  todo_stub()
  event("session_start", {session_id = "a"})
  invoke("todo_write", {todos = {{text = "Only A"}}})
  event("session_start", {session_id = "b"})
  assert(invoke("command:todo", {args = {}}) == "No todos.", "session b sees session a todos")
  invoke("todo_write", {todos = {{text = "Only B"}}})
  event("session_start", {session_id = "a"})
  assert(invoke("command:todo", {args = {}}) == "[ ] 1. Only A", "session a lost todos")
  event("session_shutdown", {})
  event("session_start", {})
  assert(invoke("command:todo", {args = {"add", "Default"}}) == "[ ] 1. Default",
    "default session add failed")
end

---Test_Todo_SessionInfoChanged checks that session switches announced by
---session_info_changed load the todo list of the new session.
function Test_Todo_SessionInfoChanged()
  local state = todo_stub()
  event("session_start", {session_id = "a"})
  invoke("todo_write", {todos = {{text = "A"}}})
  event("session_info_changed", {session_id = "b"})
  assert(invoke("command:todo", {args = {}}) == "No todos.", "session b inherited session a todos")
  assert(state.widgets[#state.widgets].text == "", "widget not cleared on session switch")
  invoke("command:todo", {args = {"add", "B"}})
  event("session_info_changed", {session_id = "a"})
  assert(invoke("command:todo", {args = {}}) == "[ ] 1. A", "session a lost todos")
  assert(string.find(state.widgets[#state.widgets].text, "A", 1, true), "widget not refreshed on switch back")
end

---Test_Todo_ValidationErrors checks fail-closed validation of tool and command input.
function Test_Todo_ValidationErrors()
  local state = todo_stub()
  event("session_start", {session_id = "v"})
  invoke("todo_write", {todos = {{text = "Keep"}}})
  local function expect_error(fn, want)
    local ok, err = pcall(fn)
    assert(not ok, "expected error containing: " .. want)
    assert(string.find(tostring(err), want, 1, true),
      "error " .. tostring(err) .. " does not contain " .. want)
  end
  expect_error(function()
    invoke("todo_write", {todos = "bad"})
  end, "todos must be an array")
  expect_error(function()
    invoke("todo_write", {todos = {foo = "bar"}})
  end, "todos must be an array")
  expect_error(function()
    invoke("todo_write", {todos = {{text = "   "}}})
  end, "text is required")
  expect_error(function()
    invoke("todo_write", {todos = {{text = "x", done = "yes"}}})
  end, "done must be a boolean")
  expect_error(function()
    invoke("command:todo", {args = {"done", "9"}})
  end, "needs an item number")
  expect_error(function()
    invoke("command:todo", {args = {"frobnicate"}})
  end, "unknown action")
  expect_error(function()
    invoke("command:todo", {args = {"add"}})
  end, "/todo add <text>")
  expect_error(function()
    invoke("todo_write", {todos = {{text = string.rep("x", 201)}}})
  end, "text exceeds 200 characters")
  expect_error(function()
    invoke("command:todo", {args = {"add", string.rep("y", 201)}})
  end, "text exceeds 200 characters")
  local many = {}
  for i = 1, 51 do
    many[i] = {text = "t" .. i}
  end
  expect_error(function()
    invoke("todo_write", {todos = many})
  end, "at most 50 todos")
  assert(state.store["todos:v"][1].text == "Keep", "failed write clobbered the list")
end

---Test_Todo_WidgetLimit checks the widget summary, item cap and truncation.
function Test_Todo_WidgetLimit()
  local state = todo_stub()
  event("session_start", {session_id = "w"})
  local todos = {}
  for i = 1, 6 do
    todos[i] = {text = string.rep("a", 100), done = i <= 2}
  end
  invoke("todo_write", {todos = todos})
  local text = state.widgets[#state.widgets].text
  local lines = 0
  for line in string.gmatch(text, "[^\n]+") do
    lines = lines + 1
    assert(#line <= 80, "widget line too long: " .. #line)
  end
  assert(lines == 6, "widget line count: " .. lines .. " text: " .. text)
  assert(string.find(text, "Todo 2/6 done", 1, true), "widget header: " .. text)
  assert(string.find(text, "... +2 more", 1, true), "overflow marker: " .. text)
end

---Test_Todo_UTF8 checks character limits and widget truncation preserve UTF-8.
function Test_Todo_UTF8()
  local state = todo_stub()
  event("session_start", {session_id = "utf8"})
  local prefix = string.rep("я", 73)
  local exact = prefix .. "A中😀"
  invoke("todo_write", {todos = {{text = exact}, {text = exact .. "!", done = true}}})
  local text = state.widgets[#state.widgets].text
  assert(text == "Todo 1/2 done\n[ ] " .. exact .. "\n[x] " .. prefix .. "...",
    "utf8 widget: " .. tostring(text))
  local longest = string.rep("я", 200)
  local out = invoke("todo_write", {todos = {{text = longest}}})
  assert(string.sub(out, 1, #longest + 7) == "[ ] 1. " .. longest,
    "200 cyrillic characters must be accepted")
  local over_limit = "!" .. longest
  local ok, err = pcall(invoke, "todo_write", {todos = {{text = over_limit}}})
  assert(not ok, "expected a text limit error")
  assert(string.find(tostring(err), "text exceeds 200 characters", 1, true),
    "error: " .. tostring(err))
  ok, err = pcall(invoke, "command:todo", {args = {"add", over_limit}})
  assert(not ok, "expected a command text limit error")
  assert(string.find(tostring(err), "text exceeds 200 characters", 1, true),
    "command error: " .. tostring(err))
  state.store["todos:utf8-restored"] = {{text = longest}, {text = over_limit}}
  event("session_info_changed", {session_id = "utf8-restored"})
  assert(invoke("command:todo", {args = {}}) == "[ ] 1. " .. longest,
    "restore must keep only valid UTF-8 items within the character limit")
end

---Test_Todo_NoUI checks that tool and command work without a TUI host.
function Test_Todo_NoUI()
  todo_stub()
  we.ui = nil
  event("session_start", {session_id = "n"})
  local out = invoke("todo_write", {todos = {{text = "Works without UI"}}})
  assert(string.sub(out, 1, #"[ ] 1. Works without UI") == "[ ] 1. Works without UI",
    "output: " .. tostring(out))
  assert(invoke("command:todo", {args = {"clear"}}) == "Cleared todos.", "clear without UI")
end

---Test_Todo_StorageError checks that storage failures surface to the caller.
function Test_Todo_StorageError()
  todo_stub()
  we.storage = {
    get = function()
      return nil
    end,
    set = function()
      error("disk full")
    end,
  }
  event("session_start", {session_id = "e"})
  local ok, err = pcall(invoke, "todo_write", {todos = {{text = "x"}}})
  assert(not ok, "expected storage error")
  assert(string.find(tostring(err), "storage.set failed", 1, true), "error: " .. tostring(err))
end

---Test_Todo_Reminder checks the tool and context reminders about closing items.
function Test_Todo_Reminder()
  todo_stub()
  event("session_start", {session_id = "remind"})
  assert(request_append("input", {}) == nil, "input stage must be ignored")
  assert(request_append("context", {step = 0}) == nil, "empty list must not remind")
  local out = invoke("todo_write", {todos = {{text = "Open"}, {text = "Closed", done = true}}})
  assert(string.find(out, "TODO: 1 open", 1, true), "tool open reminder: " .. tostring(out))
  local appended = request_append("context", {step = 1, messages = 2})
  assert(type(appended) == "table" and type(appended.append) == "string",
    "context reminder missing")
  assert(string.find(appended.append, "1 of 2", 1, true), "wrong open count: " .. appended.append)
  assert(string.find(appended.append, "done=true", 1, true), "missing done=true")
  assert(string.find(appended.append, "todos=[]", 1, true), "missing todos=[]")
  local guidance = "If nothing changed, continue working without calling todo_write."
  assert(string.find(out, guidance, 1, true), "tool reminder must not request an unchanged write")
  assert(string.find(appended.append, guidance, 1, true), "context reminder must not request an unchanged write")
  assert(string.find(register().tools[1].description, "only when the list changes", 1, true),
    "tool description must explain when to write")
  invoke("todo_write", {todos = {{text = "Closed", done = true}}})
  assert(request_append("context", {step = 2}) == nil, "all done must not remind")
  out = invoke("todo_write", {todos = {{text = "Closed", done = true}}})
  assert(string.find(out, "all items done", 1, true), "done reminder: " .. tostring(out))
  event("session_info_changed", {session_id = "other"})
  assert(request_append("context", {step = 0}) == nil, "other session must not remind")
end

---Test_Todo_UnknownInvocation checks the fallback result for unknown names.
function Test_Todo_UnknownInvocation()
  local out = invoke("nope", {})
  assert(string.find(out, "unknown invocation", 1, true), "unexpected result: " .. tostring(out))
end

-- EOF: "main_test.lua"
