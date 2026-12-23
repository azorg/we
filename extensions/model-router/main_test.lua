-- File: "main_test.lua"

-- In-memory host stubs for the model-router extension tests. Each test runs
-- in a fresh Lua VM, so stubs are installed per test and keep state isolated.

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

---router_stub installs we.model, we.settings and we.session.state stubs.
---@return table Stub state with models, settings, session store and select recorder.
local function router_stub()
  local env = {
    models = {
      {ref = "mock/fast", provider = "mock", model = "fast", name = "Fast", default = true},
      {ref = "mock/strong", provider = "mock", model = "strong", name = "Strong", default = false},
    },
    current = "mock/fast",
    settings = {mode = "off", threshold = 120, fast = "", strong = ""},
    setting_source = "default",
    settings_error = nil,
    select_calls = {},
    select_error = nil,
    list_error = nil,
    current_error = nil,
    store = {},
    state_unavailable = false,
    state_set_error = nil,
    notices = {},
    widgets = {},
  }
  we.model = {
    list = function()
      if env.list_error ~= nil then
        error(env.list_error, 0)
      end
      return copy(env.models)
    end,
    current = function()
      if env.current_error ~= nil then
        error(env.current_error, 0)
      end
      return env.current
    end,
    select = function(ref)
      if env.select_error ~= nil then
        error(env.select_error, 0)
      end
      env.select_calls[#env.select_calls + 1] = ref
      env.current = ref
      return true
    end,
  }
  we.settings = {
    get = function(key)
      if env.settings_error ~= nil then
        error(env.settings_error, 0)
      end
      return env.settings[key], env.setting_source
    end,
  }
  we.session = {
    state = {
      get = function(key)
        if env.state_unavailable then
          error("session.state.get: unavailable", 0)
        end
        return copy(env.store[key])
      end,
      set = function(key, value)
        if env.state_set_error ~= nil then
          error(env.state_set_error, 0)
        end
        if env.state_unavailable then
          error("session.state.set: unavailable", 0)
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
        local keys = {}
        for key in pairs(env.store) do
          keys[#keys + 1] = key
        end
        return keys
      end,
    },
  }
  we.ui = {
    notify = function(text)
      env.notices[#env.notices + 1] = text
    end,
    setStatus = function(text)
      env.status = text
    end,
    setWidget = function(position, text)
      env.widgets[#env.widgets + 1] = {position = position, text = text}
    end,
    clearWidget = function(position)
      env.widgets[#env.widgets + 1] = {position = position or "below", text = ""}
    end,
  }
  return env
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

---expect_contains asserts that text contains want as a plain substring.
---@param text string Text to inspect.
---@param want string Expected substring.
local function expect_contains(text, want)
  assert(type(text) == "string", "expected text, got " .. type(text))
  assert(string.find(text, want, 1, true),
    "output " .. string.format("%q", text) .. " does not contain " .. want)
end

---Test_Register_Bindings verifies the command, hook and dispatch surface.
function Test_Register_Bindings()
  router_stub()
  local spec = register()
  assert(#spec.tools == 0, "expected no tools")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "router", "command name: " .. tostring(spec.commands[1].name))
  expect_contains(spec.commands[1].description, "/router")
  assert(#spec.hooks == 1, "expected one hook")
  assert(spec.hooks[1] == "before_agent_start", "hook name: " .. tostring(spec.hooks[1]))
  assert(type(event) == "function", "event handler missing")
  assert(type(shutdown) == "function", "shutdown handler missing")
  expect_contains(invoke("command:router", {args = {"status"}}), "model-router:")
  local unknown = invoke("command:other", {})
  expect_contains(unknown, "unknown invocation")
  expect_contains(unknown, "command:other")
end

---Test_Status_SettingsAndList checks status, list and degraded host answers.
function Test_Status_SettingsAndList()
  local env = router_stub()
  local out = invoke("command:router", {args = {}})
  expect_contains(out, "model-router: mode=off (settings:default) threshold=120 (settings:default)")
  expect_contains(out, "  fast=(not set)")
  expect_contains(out, "  strong=(not set)")
  expect_contains(out, "  current=mock/fast")
  expect_contains(out, "  models (2):")
  expect_contains(out, "    mock/fast provider=mock model=fast [default] [current]")
  expect_contains(out, "    mock/strong provider=mock model=strong")
  assert(invoke("command:router", {args = {"status"}}) == out, "bare /router and status must match")
  assert(#env.notices == 0 and #env.widgets == 0, "the extension must not call the UI API")

  env.settings = {mode = "auto", threshold = 300, fast = "mock/fast", strong = "mock/strong"}
  env.setting_source = "user"
  local configured = invoke("command:router", {args = {"status"}})
  expect_contains(configured, "mode=auto (settings:user) threshold=300 (settings:user)")
  expect_contains(configured, "fast=mock/fast (settings:user)")
  expect_contains(configured, "strong=mock/strong (settings:user)")

  local list = invoke("command:router", {args = {"list"}})
  expect_contains(list, "models (2):")
  expect_contains(list, "  mock/fast provider=mock model=fast [default] [current]")
  assert(not string.find(list, "model-router:", 1, true), "list must not print the status header")

  we.settings = nil
  local fallback = invoke("command:router", {args = {"status"}})
  expect_contains(fallback, "mode=off (default) threshold=120 (default)")
  expect_contains(fallback, "fast=(not set)")

  env.list_error = "model.list: load config: boom"
  expect_contains(invoke("command:router", {args = {"list"}}), "models: unavailable (model.list: load config: boom)")
  env.list_error = nil
  env.current_error = "model.current: boom"
  expect_contains(invoke("command:router", {args = {"status"}}), "current=(none)")
  env.current_error = nil
  env.models = {}
  expect_contains(invoke("command:router", {args = {"list"}}), "models: none configured")
end

---Test_Use_SelectsReference checks /router use with roles, refs and errors.
function Test_Use_SelectsReference()
  local env = router_stub()
  env.settings.fast = "mock/fast"
  env.settings.strong = "mock/strong"
  env.setting_source = "user"
  assert(invoke("command:router", {args = {"use", "mock/strong"}}) == "router: selected mock/strong")
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/strong", "first select call")
  assert(env.current == "mock/strong", "current model must change")
  assert(invoke("command:router", {args = {"use", "mock/strong"}}) == "router: already using mock/strong")
  assert(#env.select_calls == 1, "no select call when the reference is already current")
  assert(invoke("command:router", {args = {"use", "fast"}}) == "router: selected mock/fast")
  assert(env.select_calls[2] == "mock/fast", "fast role resolved from settings")
  assert(invoke("command:router", {args = {"use", "  mock/strong  "}}) == "router: selected mock/strong")
  assert(invoke("command:router", {args = {"use", "strong"}}) == "router: already using mock/strong")
  expect_error(function()
    invoke("command:router", {args = {"use"}})
  end, "usage: /router use <fast|strong|ref>")
  env.settings.fast = ""
  expect_error(function()
    invoke("command:router", {args = {"use", "fast"}})
  end, "fast model is not set")
  expect_error(function()
    invoke("command:router", {args = {"frobnicate"}})
  end, "unknown action")
end

---Test_Use_SelectErrors checks that model.select failures are reported safely.
function Test_Use_SelectErrors()
  local env = router_stub()
  env.select_error = "model.select: unavailable outside interactive TUI"
  expect_error(function()
    invoke("command:router", {args = {"use", "mock/strong"}})
  end, "cannot select mock/strong: model.select: unavailable outside interactive TUI")
  assert(env.current == "mock/fast", "current model must not change on failure")
  assert(#env.select_calls == 0, "failed select must not be recorded")
  env.select_error = "model.select: unknown model mock/nope"
  expect_error(function()
    invoke("command:router", {args = {"use", "mock/nope"}})
  end, "unknown model mock/nope")
  env.select_error = nil
  we.model.select = nil
  expect_error(function()
    invoke("command:router", {args = {"use", "mock/strong"}})
  end, "model.select unavailable")
end

---Test_Overrides_FastStrong checks branch overrides for refs and /router reset.
function Test_Overrides_FastStrong()
  local env = router_stub()
  env.settings.fast = "mock/fast"
  env.settings.strong = "mock/strong"
  env.setting_source = "user"
  assert(invoke("command:router", {args = {"fast"}}) == "router: fast=mock/fast (settings:user)")
  assert(invoke("command:router", {args = {"strong"}}) == "router: strong=mock/strong (settings:user)")
  assert(invoke("command:router", {args = {"fast", "mock/other"}}) == "router: fast=mock/other")
  assert(env.store["model-router"].fast == "mock/other", "fast override must persist")
  assert(env.store["model-router"].strong == nil, "untouched role must stay absent")
  assert(invoke("command:router", {args = {"fast"}}) == "router: fast=mock/other (session)")
  assert(invoke("command:router", {args = {"use", "fast"}}) == "router: selected mock/other")
  local status = invoke("command:router", {args = {"status"}})
  expect_contains(status, "fast=mock/other (session)")
  expect_contains(status, "strong=mock/strong (settings:user)")
  assert(invoke("command:router", {args = {"strong", "mock/best"}}) == "router: strong=mock/best")
  local stored = env.store["model-router"]
  assert(stored.fast == "mock/other" and stored.strong == "mock/best", "both overrides must persist")
  expect_error(function()
    invoke("command:router", {args = {"fast", "  "}})
  end, "usage: /router fast [ref]")
  assert(invoke("command:router", {args = {"reset"}}) == "router: session overrides cleared")
  assert(next(env.store["model-router"]) == nil, "reset must clear the override entry")
  assert(invoke("command:router", {args = {"fast"}}) == "router: fast=mock/fast (settings:user)")
  env.settings.strong = ""
  assert(invoke("command:router", {args = {"strong"}}) == "router: strong model is not set")
end

---Test_AutoMode_ThresholdRouting checks auto mode, threshold bounds and off.
function Test_AutoMode_ThresholdRouting()
  local env = router_stub()
  env.settings.fast = "mock/fast"
  env.settings.strong = "mock/strong"
  env.setting_source = "user"
  event("before_agent_start", {prompt = "a long prompt before auto is enabled", model = "fast"})
  assert(#env.select_calls == 0, "off mode must not select a model")
  assert(invoke("command:router", {args = {"auto", "10"}}) == "router: mode=auto threshold=10")
  assert(env.store["model-router"].mode == "auto", "auto mode must persist")
  assert(env.store["model-router"].threshold == 10, "threshold override must persist")
  event("before_agent_start", {prompt = "short", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 0, "short prompt stays on the current fast route")
  event("before_agent_start", {prompt = "0123456789", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 0, "length equal to the threshold must pick fast")
  event("before_agent_start", {prompt = "this prompt is longer than ten characters", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/strong", "long prompt must select strong")
  event("before_agent_start", {prompt = "another prompt longer than ten characters", model = "strong", workdir = "/w"})
  assert(#env.select_calls == 1, "already on the strong route")
  event("before_agent_start", {prompt = "  hi  ", model = "strong", workdir = "/w"})
  assert(#env.select_calls == 2 and env.select_calls[2] == "mock/fast", "short prompt must select fast")
  env.select_calls = {}
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "кроссворд!", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 0, "10 UTF-8 characters must stay at threshold 10")
  event("before_agent_start", {prompt = "кроссворды!", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/strong", "11 UTF-8 characters must select strong")
  env.settings.strong = ""
  env.select_calls = {}
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "a very long prompt that exceeds the threshold", model = "fast"})
  assert(#env.select_calls == 0, "an empty strong reference must do nothing")
  event("before_agent_start", nil)
  event("before_agent_start", {})
  env.settings.strong = "mock/strong"
  assert(invoke("command:router", {args = {"off"}}) == "router: mode=off")
  env.select_calls = {}
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "a very long prompt that exceeds the threshold", model = "fast"})
  assert(#env.select_calls == 0, "off must stop automatic routing")
  expect_error(function()
    invoke("command:router", {args = {"auto", "0"}})
  end, "threshold must be an integer within 1..10000")
  expect_error(function()
    invoke("command:router", {args = {"auto", "abc"}})
  end, "threshold must be an integer within 1..10000")
  expect_error(function()
    invoke("command:router", {args = {"auto", "10001"}})
  end, "threshold must be an integer within 1..10000")
end

---Test_Event_ModesErrors checks explicit modes, ignored errors and other hooks.
function Test_Event_ModesErrors()
  local env = router_stub()
  env.settings.fast = "mock/fast"
  env.settings.strong = "mock/strong"
  env.setting_source = "user"
  env.settings.mode = "fast"
  env.current = "mock/strong"
  event("before_agent_start", {prompt = "short", model = "strong", workdir = "/w"})
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/fast", "mode fast must select the fast route")
  env.select_error = "model.select: unavailable outside interactive TUI"
  env.current = "mock/strong"
  event("before_agent_start", {prompt = "short", model = "strong", workdir = "/w"})
  assert(env.current == "mock/strong", "a failing select must leave the model unchanged")
  env.select_error = nil
  env.select_calls = {}
  env.settings.mode = "strong"
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "tiny", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/strong", "mode strong must select the strong route")
  env.settings.strong = ""
  env.select_calls = {}
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "tiny", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 0, "an empty strong reference must do nothing")
  env.settings.strong = "mock/strong"
  env.select_calls = {}
  event("model_select", {model = "mock/strong"})
  event("input", {prompt = "ignored"})
  assert(#env.select_calls == 0, "only before_agent_start must be handled")
  env.settings.mode = "bogus"
  env.select_calls = {}
  event("before_agent_start", {prompt = "tiny", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 0, "an invalid settings mode must fall back to off")
  env.settings.mode = "auto"
  env.current = "mock/fast"
  env.select_calls = {}
  event("before_agent_start", "not a table")
  assert(#env.select_calls == 0, "a non-table payload must be ignored")
end

---Test_State_Unavailable checks the memory fallback and state errors.
function Test_State_Unavailable()
  local env = router_stub()
  env.settings.fast = "mock/fast"
  env.settings.strong = "mock/strong"
  env.setting_source = "user"
  env.state_unavailable = true
  expect_contains(invoke("command:router", {args = {"auto", "5"}}),
    "router: mode=auto threshold=5 (this process only: session state unavailable)")
  local status = invoke("command:router", {args = {"status"}})
  expect_contains(status, "mode=auto (session) threshold=5 (session)")
  env.current = "mock/fast"
  event("before_agent_start", {prompt = "more than five characters", model = "fast", workdir = "/w"})
  assert(#env.select_calls == 1 and env.select_calls[1] == "mock/strong", "memory overrides must route")
  expect_contains(invoke("command:router", {args = {"fast", "mock/other"}}),
    "router: fast=mock/other (this process only: session state unavailable)")
  assert(invoke("command:router", {args = {"use", "fast"}}) == "router: selected mock/other")
  expect_contains(invoke("command:router", {args = {"reset"}}),
    "router: session overrides cleared (this process only: session state unavailable)")
  expect_contains(invoke("command:router", {args = {"status"}}), "fast=mock/fast (settings:user)")
  assert(next(env.store) == nil, "unavailable state must never be written")
  env.state_unavailable = false
  env.state_set_error = "session.state.set: invalid key"
  expect_error(function()
    invoke("command:router", {args = {"off"}})
  end, "router: session state: session.state.set: invalid key")
end
