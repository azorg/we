-- File: "main_test.lua"

-- In-memory host stubs for the usage-status extension tests. Each test runs
-- in a fresh Lua VM, so stubs are installed per test and keep state isolated.

-- usage_stub installs we.settings, we.time and we.ui doubles with recorders.
local function usage_stub()
  local state = {
    settings = {},
    sources = {},
    setting_source = "default",
    settings_error = nil,
    now = 1700000000000,
    widgets = {},
    clears = {},
    notices = {},
  }
  we.settings = {
    get = function(key)
      if state.settings_error ~= nil then
        error(state.settings_error, 0)
      end
      return state.settings[key], state.sources[key] or state.setting_source
    end,
  }
  we.time = {
    unix_ms = function()
      return state.now
    end,
  }
  we.ui = {
    setWidget = function(position, text)
      state.widgets[#state.widgets + 1] = {position = position, text = text}
    end,
    clearWidget = function(position)
      state.clears[#state.clears + 1] = position or "below"
    end,
    notify = function(text)
      state.notices[#state.notices + 1] = text
    end,
  }
  return state
end

-- split_lines splits a widget text on newlines without dropping empty lines.
local function split_lines(text)
  local out = {}
  local start = 1
  while true do
    local idx = string.find(text, "\n", start, true)
    if idx == nil then
      out[#out + 1] = string.sub(text, start)
      break
    end
    out[#out + 1] = string.sub(text, start, idx - 1)
    start = idx + 1
  end
  return out
end

-- check_widget asserts the line-count, width and control-character bounds.
local function check_widget(text)
  local lines = split_lines(text)
  assert(#lines >= 1 and #lines <= 4, "widget line count: " .. #lines)
  for index = 1, #lines do
    local line = lines[index]
    assert(#line <= 80, "widget line too long: " .. #line)
    assert(string.find(line, "%c") == nil, "control character in widget line")
  end
  return lines
end

-- expect_contains asserts text contains want as a plain substring.
local function expect_contains(text, want)
  assert(type(text) == "string", "expected text, got " .. type(text))
  assert(string.find(text, want, 1, true),
    "output " .. string.format("%q", text) .. " does not contain " .. want)
end

-- expect_error asserts fn raises an error containing want.
local function expect_error(fn, want)
  local ok, err = pcall(fn)
  assert(not ok, "expected error containing: " .. want)
  assert(string.find(tostring(err), want, 1, true),
    "error " .. tostring(err) .. " does not contain " .. want)
end

-- Test_Register_Bindings verifies command and hook registration.
function Test_Register_Bindings()
  local state = usage_stub()
  local spec = register()
  assert(spec.commands ~= nil and #spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "usage", "command name: " .. tostring(spec.commands[1].name))
  expect_contains(spec.commands[1].description, "/usage")
  assert(spec.hooks ~= nil and #spec.hooks == 2, "expected two hooks")
  assert(spec.hooks[1] == "usage", "first hook: " .. tostring(spec.hooks[1]))
  assert(spec.hooks[2] == "session_shutdown", "second hook: " .. tostring(spec.hooks[2]))
  assert(#state.widgets == 0 and #state.clears == 0, "register must not call the UI")
  expect_contains(invoke("command:other", {}), "unknown invocation")
  assert(#state.notices == 0, "extension must not notify")
end

-- Test_Usage_UpdatesWidget verifies one widget update for one usage event.
function Test_Usage_UpdatesWidget()
  local state = usage_stub()
  event("usage", {
    session_id = "s1",
    model = "mock/model",
    usage = {
      input_tokens = 1200,
      output_tokens = 300,
      total_tokens = 1500,
      request_bytes = 100,
      response_bytes = 200,
      duration_ms = 50,
      energy_kwh = 0.0012,
      cost = 0.0042,
      cost_known = true,
      currency = "USD",
    },
  })
  assert(#state.widgets == 1, "expected one widget update, got " .. #state.widgets)
  assert(#state.clears == 0, "unexpected clear")
  local call = state.widgets[1]
  assert(call.position == "above", "widget position: " .. tostring(call.position))
  local lines = check_widget(call.text)
  assert(#lines == 2, "expected two lines, got " .. #lines)
  assert(lines[1] == "Usage: 1.2k in / 300 out", "token line: " .. lines[1])
  assert(lines[2] == "Cost: $0.0042 (USD)", "cost line: " .. lines[2])
  local status = invoke("command:usage", {args = {"status"}})
  expect_contains(status, "usage-status: on")
  expect_contains(status, "session=s1 model=mock/model")
  expect_contains(status, "updated_ms=1700000000000")
  assert(#state.widgets == 1 and #state.clears == 0, "status must not call the UI")
  assert(#state.notices == 0, "extension must not notify")
end

-- Test_Filters_And_Position verifies show_* filters and position settings.
function Test_Filters_And_Position()
  local state = usage_stub()
  local payload = {
    usage = {
      input_tokens = 1200,
      output_tokens = 300,
      energy_kwh = 0.0012,
      cost = 0.0042,
      cost_known = true,
      currency = "USD",
    },
  }
  state.settings = {position = "below", show_cost = false, show_tokens = true, show_energy = true}
  state.setting_source = "user"
  event("usage", payload)
  assert(#state.widgets == 1, "expected one widget update")
  assert(state.widgets[1].position == "below", "position must follow the setting")
  local lines = check_widget(state.widgets[1].text)
  assert(#lines == 2, "expected token and energy lines")
  assert(lines[1] == "Usage: 1.2k in / 300 out", "token line: " .. lines[1])
  assert(lines[2] == "Energy: 0.0012 kWh", "energy line: " .. lines[2])

  state.settings = {position = "above", show_cost = true, show_tokens = false, show_energy = false}
  event("usage", payload)
  assert(#state.widgets == 2, "expected second widget update")
  assert(state.widgets[2].position == "above", "position must switch back")
  assert(state.widgets[2].text == "Cost: $0.0042 (USD)", "cost-only widget: " .. state.widgets[2].text)

  state.settings = {position = "below", show_cost = false, show_tokens = false, show_energy = false}
  event("usage", payload)
  assert(#state.widgets == 2, "empty widget must not call setWidget")
  assert(#state.clears == 1, "empty widget must clear once")
  assert(state.clears[1] == "below", "clear position: " .. tostring(state.clears[1]))
  assert(#state.notices == 0, "extension must not notify")
end

-- Test_CostUnknown_And_Malformed verifies cost_known=false and broken payloads.
function Test_CostUnknown_And_Malformed()
  local state = usage_stub()
  event("usage", {usage = {input_tokens = 10, output_tokens = 5, cost_known = false}})
  assert(#state.widgets == 1, "expected one widget update")
  local lines = check_widget(state.widgets[1].text)
  assert(lines[1] == "Usage: 10 in / 5 out", "token line: " .. lines[1])
  assert(lines[2] == "Cost: n/a", "unknown cost line: " .. lines[2])

  event("usage", {usage = {input_tokens = "bad", cost = 0.5, cost_known = true, currency = "eur"}})
  assert(#state.widgets == 2, "expected second widget update")
  lines = check_widget(state.widgets[2].text)
  assert(lines[1] == "Usage: 0 in / 0 out", "broken tokens must become 0: " .. lines[1])
  assert(lines[2] == "Cost: 0.5000 (EUR)", "non-USD cost line: " .. lines[2])

  event("usage", nil)
  event("usage", {usage = "broken"})
  assert(#state.widgets == 2, "malformed payloads must not touch the UI")

  event("usage", {usage = {input_tokens = {}, cost = "bad", cost_known = "yes", currency = "us$d\n"}})
  assert(#state.widgets == 3, "expected third widget update")
  lines = check_widget(state.widgets[3].text)
  assert(lines[1] == "Usage: 0 in / 0 out", "non-number tokens must become 0")
  assert(lines[2] == "Cost: n/a", "non-boolean cost_known must be unknown")
  assert(#state.clears == 0 and #state.notices == 0, "unexpected UI calls")
end

-- Test_Formatting_Finiteness verifies k/M compact formatting and finite guards.
function Test_Formatting_Finiteness()
  local state = usage_stub()
  state.settings = {show_energy = true}
  event("usage", {usage = {
    input_tokens = 1200000,
    output_tokens = 15000,
    total_tokens = 1215000,
    cost = 0.123456,
    cost_known = true,
    currency = "USD",
    energy_kwh = 0.5,
  }})
  assert(#state.widgets == 1, "expected one widget update")
  local lines = check_widget(state.widgets[1].text)
  assert(lines[1] == "Usage: 1.2M in / 15k out", "compact M/k line: " .. lines[1])
  assert(lines[2] == "Cost: $0.1235 (USD)", "four-decimal cost: " .. lines[2])
  assert(lines[3] == "Energy: 0.5 kWh", "energy line: " .. lines[3])

  event("usage", {usage = {
    input_tokens = -100,
    output_tokens = math.huge,
    cost = -1,
    cost_known = true,
    energy_kwh = -5,
  }})
  lines = check_widget(state.widgets[2].text)
  assert(lines[1] == "Usage: 0 in / 0 out", "negative/Inf tokens must be 0: " .. lines[1])
  assert(lines[2] == "Cost: $0.0000 (USD)", "negative cost must be 0: " .. lines[2])
  assert(lines[3] == "Energy: 0 kWh", "negative energy must be 0: " .. lines[3])

  local nan = 0 / 0
  event("usage", {usage = {
    input_tokens = nan,
    output_tokens = -math.huge,
    cost = nan,
    cost_known = true,
    energy_kwh = nan,
  }})
  lines = check_widget(state.widgets[3].text)
  assert(lines[1] == "Usage: 0 in / 0 out", "NaN tokens must be 0: " .. lines[1])
  assert(lines[2] == "Cost: $0.0000 (USD)", "NaN cost must be 0: " .. lines[2])
  assert(lines[3] == "Energy: 0 kWh", "NaN energy must be 0: " .. lines[3])
  for index = 1, #state.widgets do
    local text = string.lower(state.widgets[index].text)
    assert(string.find(text, "nan", 1, true) == nil, "widget contains nan")
    assert(string.find(text, "inf", 1, true) == nil, "widget contains inf")
  end
  assert(#state.notices == 0, "extension must not notify")
end

-- Test_NoUI_IsSilent verifies UI-less runs ignore widget calls without errors.
function Test_NoUI_IsSilent()
  usage_stub()
  we.ui = nil
  local payload = {usage = {input_tokens = 10, output_tokens = 5, cost_known = true, cost = 0.001}}
  local ok, err = pcall(function()
    event("usage", payload)
    invoke("command:usage", {args = {"status"}})
    invoke("command:usage", {args = {"reset"}})
    invoke("command:usage", {args = {"off"}})
    invoke("command:usage", {args = {"on"}})
  end)
  assert(ok, tostring(err))

  we.ui = {}
  ok, err = pcall(function()
    event("usage", payload)
    invoke("command:usage", {args = {"reset"}})
    invoke("command:usage", {args = {"off"}})
    invoke("command:usage", {args = {"on"}})
  end)
  assert(ok, tostring(err))

  we.ui = nil
  we.settings = nil
  we.time = nil
  local status = invoke("command:usage", {args = {"status"}})
  expect_contains(status, "position=above (source=default)")
  expect_contains(status, "show_cost=true (source=default)")
  expect_contains(status, "show_tokens=true (source=default)")
  expect_contains(status, "show_energy=false (source=default)")
end

-- Test_Commands_StatusResetOffOn verifies /usage actions and UI call counts.
function Test_Commands_StatusResetOffOn()
  local state = usage_stub()
  state.settings = {position = "below", show_tokens = false}
  state.sources = {position = "user", show_tokens = "user"}
  local initial = invoke("command:usage", {args = {}})
  expect_contains(initial, "usage-status: on")
  expect_contains(initial, "usage: no data")
  expect_contains(initial, "position=below (source=user)")
  expect_contains(initial, "show_tokens=false (source=user)")
  expect_contains(initial, "show_cost=true (source=default)")
  expect_contains(initial, "show_energy=false (source=default)")
  assert(#state.widgets == 0 and #state.clears == 0, "status must not call the UI")

  event("usage", {usage = {
    input_tokens = 1200,
    output_tokens = 300,
    total_tokens = 1500,
    energy_kwh = 0.0012,
    cost = 0.0042,
    cost_known = true,
    currency = "USD",
  }})
  assert(#state.widgets == 1, "expected one widget update")
  assert(state.widgets[1].position == "below", "widget position must follow settings")
  assert(state.widgets[1].text == "Cost: $0.0042 (USD)", "filtered widget: " .. state.widgets[1].text)

  local status = invoke("command:usage", {args = {"status"}})
  expect_contains(status,
    "usage: 1.2k in / 300 out (total 1.5k), cost=$0.0042 (USD), energy=0.0012 kWh")
  assert(#state.widgets == 1 and #state.clears == 0, "status must not call the UI")

  assert(invoke("command:usage", {args = {"off"}}) == "usage-status: off")
  assert(#state.clears == 1 and state.clears[1] == "below", "off must clear the widget once")
  expect_contains(invoke("command:usage", {args = {"status"}}), "usage-status: off")

  event("usage", {usage = {input_tokens = 9999, output_tokens = 1, cost_known = false}})
  assert(#state.widgets == 1, "usage events must be ignored while off")

  assert(invoke("command:usage", {args = {"on"}}) == "usage-status: on")
  assert(#state.widgets == 2, "on must render the existing aggregate once")
  assert(invoke("command:usage", {args = {"on"}}) == "usage-status: on")
  assert(#state.widgets == 2, "repeated on must not call setWidget")

  assert(invoke("command:usage", {args = {"reset"}}) == "usage-status: reset")
  assert(#state.clears == 2, "reset must clear the widget once")
  expect_contains(invoke("command:usage", {args = {"status"}}), "usage: no data")

  expect_error(function()
    invoke("command:usage", {args = {"bogus"}})
  end, "/usage [status|reset|on|off]")
  assert(#state.notices == 0, "extension must not notify")
end

-- Test_Shutdown_ClearsState verifies session_shutdown clears and resets state.
function Test_Shutdown_ClearsState()
  local state = usage_stub()
  state.settings = {position = "below"}
  state.setting_source = "user"
  local payload = {usage = {
    input_tokens = 100,
    output_tokens = 50,
    cost = 0.001,
    cost_known = true,
    currency = "USD",
  }}
  event("usage", payload)
  assert(#state.widgets == 1, "expected one widget update")

  assert(invoke("command:usage", {args = {"off"}}) == "usage-status: off")
  assert(#state.clears == 1, "off must clear once")
  event("session_shutdown", {})
  assert(#state.clears == 2, "shutdown must clear the widget once")
  assert(state.clears[2] == "below", "shutdown clear position: " .. tostring(state.clears[2]))
  local status = invoke("command:usage", {args = {"status"}})
  expect_contains(status, "usage-status: on")
  expect_contains(status, "usage: no data")
  assert(#state.widgets == 1, "shutdown must not call setWidget")

  event("usage", payload)
  assert(#state.widgets == 2, "usage must work again after shutdown")
  shutdown()
  expect_contains(invoke("command:usage", {args = {"status"}}), "usage: no data")
  assert(#state.widgets == 2 and #state.clears == 2, "shutdown() must not call the UI")
  assert(#state.notices == 0, "extension must not notify")
end

-- EOF: "main_test.lua"
