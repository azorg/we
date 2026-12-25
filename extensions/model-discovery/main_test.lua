-- File: "main_test.lua"

-- In-memory host stubs for the model-discovery extension tests. Each test
-- runs in a fresh Lua VM, so stubs are installed per test and keep state
-- isolated. No real network, clock or credentials are used.

---SECRET_TOKEN is the access token returned by the OAuth token stubs; tests
---assert that it never appears in command output or errors.
local SECRET_TOKEN = "tok-SECRET-1"

---DEVICE_SECRET is the device code returned by the device_start stub; it is
---a polling secret and must never be printed.
local DEVICE_SECRET = "dev-code-SECRET-9"

---copy returns a shallow copy of a JSON-like Lua value.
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

---device_settings returns a valid device-flow settings map.
---@return table<string, string> Settings with device endpoints and a base URL.
local function device_settings()
  return {
    device_endpoint = "https://auth.example.com/device",
    token_endpoint = "https://auth.example.com/token",
    client_id = "cid-1",
    scope = "openid",
    base_url = "https://api.example.com/v1",
    api = "openai-completions",
  }
end

---device_start_result returns a complete device_start answer.
---@return table Device authorization fields with user code and expiry.
local function device_start_result()
  return {
    device_code = DEVICE_SECRET,
    user_code = "ABCD-1234",
    verification_uri = "https://auth.example.com/device",
    verification_uri_complete = "https://auth.example.com/device?user_code=ABCD-1234",
    expires_in = 600,
    interval = 5,
  }
end

---discovery_stub installs we.oauth, we.auth, we.net, we.providers,
---we.settings, we.time, we.model and the json global.
---@param overrides table|nil Stub state fields to override before installing.
---@return table Mutable stub state read and written by the stubs.
local function discovery_stub(overrides)
  local env = {
    now = 1000000,
    settings = {},
    settings_error = nil,
    settings_source = "user",
    body = '{"data":[{"id":"gpt-a"}]}',
    json_value = {data = {{id = "gpt-a"}}},
    net_calls = {},
    net_error = nil,
    net_result = nil,
    device_start_calls = {},
    device_start_result = device_start_result(),
    device_start_error = nil,
    token_calls = {},
    token_results = {},
    token_index = 0,
    authorize_start_calls = {},
    authorize_start_result = {
      handle = "flow-handle-1",
      url = "https://auth.example.com/authorize?state=abc",
      redirect_uri = "http://127.0.0.1:43210/callback",
      opened = true,
      expires_in = 300,
    },
    authorize_start_error = nil,
    authorize_poll_calls = {},
    authorize_poll_results = {},
    authorize_poll_index = 0,
    authorize_cancel_calls = {},
    auth_set_calls = {},
    auth_set_error = nil,
    auth_status_result = {provider = "dynoauth", stored = false},
    auth_status_error = nil,
    auth_status_calls = 0,
    register_calls = {},
    register_error = nil,
    remove_calls = {},
    remove_error = nil,
    model_list = {},
    model_list_error = nil,
    model_api = true,
  }
  if type(overrides) == "table" then
    for key, value in pairs(overrides) do
      env[key] = value
    end
  end
  we.settings = {
    get = function(key)
      if env.settings_error ~= nil then
        error(env.settings_error, 0)
      end
      local value = env.settings[key]
      if value == nil then
        return nil, "default"
      end
      return value, env.settings_source
    end,
  }
  we.time = {
    unix_ms = function()
      return env.now
    end,
  }
  we.oauth = {
    device_start = function(opts)
      env.device_start_calls[#env.device_start_calls + 1] = copy(opts)
      if env.device_start_error ~= nil then
        error(env.device_start_error, 0)
      end
      return env.device_start_result
    end,
    token = function(opts)
      env.token_calls[#env.token_calls + 1] = copy(opts)
      env.token_index = env.token_index + 1
      local next_result = env.token_results[env.token_index]
      if next_result == nil then
        error("unexpected oauth.token call", 0)
      end
      if type(next_result) == "table" and next_result.raise ~= nil then
        error(next_result.raise, 0)
      end
      return next_result
    end,
    authorize_start = function(opts)
      env.authorize_start_calls[#env.authorize_start_calls + 1] = copy(opts)
      if env.authorize_start_error ~= nil then
        error(env.authorize_start_error, 0)
      end
      return env.authorize_start_result
    end,
    authorize_poll = function(handle)
      env.authorize_poll_calls[#env.authorize_poll_calls + 1] = handle
      env.authorize_poll_index = env.authorize_poll_index + 1
      local next_result = env.authorize_poll_results[env.authorize_poll_index]
      if next_result == nil then
        error("unexpected oauth.authorize_poll call", 0)
      end
      if type(next_result) == "table" and next_result.raise ~= nil then
        error(next_result.raise, 0)
      end
      return next_result
    end,
    authorize_cancel = function(handle)
      env.authorize_cancel_calls[#env.authorize_cancel_calls + 1] = handle
      return true
    end,
  }
  we.auth = {
    set = function(provider, kind, secret)
      env.auth_set_calls[#env.auth_set_calls + 1] = {
        provider = provider,
        type = kind,
        secret = secret,
      }
      if env.auth_set_error ~= nil then
        error(env.auth_set_error, 0)
      end
      return true
    end,
    status = function(provider)
      env.auth_status_calls = env.auth_status_calls + 1
      if env.auth_status_error ~= nil then
        error(env.auth_status_error, 0)
      end
      return copy(env.auth_status_result)
    end,
    delete = function()
      error("auth.delete must not be called", 0)
    end,
  }
  we.net = {
    request = function(req)
      env.net_calls[#env.net_calls + 1] = copy(req)
      if env.net_error ~= nil then
        error(env.net_error, 0)
      end
      if env.net_result ~= nil then
        return env.net_result
      end
      return {status = 200, headers = {}, body = env.body, truncated = false}
    end,
  }
  we.providers = {
    register = function(spec)
      env.register_calls[#env.register_calls + 1] = copy(spec)
      if env.register_error ~= nil then
        error(env.register_error, 0)
      end
      return true
    end,
    remove = function(name)
      env.remove_calls[#env.remove_calls + 1] = name
      if env.remove_error ~= nil then
        error(env.remove_error, 0)
      end
      return true
    end,
  }
  if env.model_api then
    we.model = {
      list = function()
        if env.model_list_error ~= nil then
          error(env.model_list_error, 0)
        end
        return copy(env.model_list)
      end,
    }
  else
    we.model = nil
  end
  json = {
    decode = function()
      if env.json_value == nil then
        error("invalid character '<' looking for beginning of value", 0)
      end
      return env.json_value
    end,
  }
  return env
end

---command invokes the /model-discovery command with the given argument list.
---@param args string[]|nil Argument list after the command name.
---@return string Command output text.
local function command(args)
  return invoke("command:model-discovery", {args = args or {}})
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

---expect_absent asserts that text does not contain forbidden.
---@param text string Text to inspect.
---@param forbidden string Substring that must be absent.
local function expect_absent(text, forbidden)
  assert(not string.find(text, forbidden, 1, true),
    "output " .. string.format("%q", text) .. " must not contain " .. forbidden)
end

---Test_Register_Bindings verifies the command, dispatch and error surface.
function Test_Register_Bindings()
  discovery_stub()
  local spec = register()
  assert(#spec.tools == 0, "expected no tools")
  assert(#spec.hooks == 0, "expected no hooks")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "model-discovery",
    "command name: " .. tostring(spec.commands[1].name))
  expect_contains(spec.commands[1].description, "/model-discovery")
  expect_contains(invoke("command:other", {}), "unknown invocation")
  expect_contains(invoke("command:other", {}), "command:other")
  expect_error(function()
    command({"frobnicate"})
  end, "unknown action")
  local ok, err = pcall(command, {"discover", "arg-secret-token"})
  assert(not ok, "discover must be rejected")
  expect_contains(tostring(err), "discover is not a command")
  expect_contains(tostring(err), "poll")
  expect_absent(tostring(err), "arg-secret-token")
  shutdown()
end

---Test_Device_StartPollRegister checks the device flow end to end.
function Test_Device_StartPollRegister()
  local env = discovery_stub()
  env.settings = device_settings()
  env.token_results = {
    {error = "authorization_pending"},
    {error = "slow_down"},
    {access_token = SECRET_TOKEN, token_type = "Bearer", expires_in = 3600},
  }
  env.json_value = {data = {{id = "gpt-b"}, {id = "gpt-a"}}}
  env.body = '{"data":[{"id":"gpt-b"},{"id":"gpt-a"}]}'

  local out = command({"start"})
  expect_contains(out, "device login started")
  expect_contains(out, "user_code: ABCD-1234")
  expect_contains(out, "verification_uri: https://auth.example.com/device")
  expect_contains(out, "verification_uri_complete: https://auth.example.com/device?user_code=ABCD-1234")
  expect_contains(out, "expires in 600s, poll interval 5s")
  expect_absent(out, DEVICE_SECRET)
  assert(#env.device_start_calls == 1, "device_start call count")
  local opts = env.device_start_calls[1]
  assert(opts.provider == "dynoauth", "device_start provider: " .. tostring(opts.provider))
  assert(opts.endpoint == "https://auth.example.com/device", "device_start endpoint")
  assert(opts.client_id == "cid-1", "device_start client_id")
  assert(opts.scope == "openid", "device_start scope")

  local status = command({"status"})
  expect_contains(status, "pending=device (expires in 600s)")

  out = command({"poll"})
  expect_contains(out, "still pending, retry /model-discovery poll later")
  expect_absent(out, DEVICE_SECRET)
  assert(#env.token_calls == 1, "token call count after first poll")
  local token_opts = env.token_calls[1]
  assert(token_opts.provider == "dynoauth", "token provider")
  assert(token_opts.endpoint == "https://auth.example.com/token", "token endpoint")
  assert(token_opts.client_id == "cid-1", "token client_id")
  assert(token_opts.grant_type == "urn:ietf:params:oauth:grant-type:device_code",
    "token grant_type: " .. tostring(token_opts.grant_type))
  assert(token_opts.device_code == DEVICE_SECRET, "token device_code")

  out = command({"poll"})
  expect_contains(out, "still pending, retry /model-discovery poll later")
  expect_contains(out, "slow_down")
  assert(#env.register_calls == 0, "no registration while pending")

  out = command({"poll"})
  expect_contains(out, "registered dynoauth/2 models from api.example.com")
  expect_contains(out, "discovery: https://api.example.com/v1/models (base_url)")
  expect_contains(out, "stored dynoauth/oauth")
  expect_absent(out, SECRET_TOKEN)
  expect_absent(out, DEVICE_SECRET)

  assert(#env.auth_set_calls == 1, "auth.set call count")
  assert(env.auth_set_calls[1].provider == "dynoauth", "auth.set provider")
  assert(env.auth_set_calls[1].type == "oauth", "auth.set type")
  assert(env.auth_set_calls[1].secret == SECRET_TOKEN, "auth.set secret")

  assert(#env.net_calls == 1, "net.request call count")
  local req = env.net_calls[1]
  assert(req.method == "GET", "net.request method: " .. tostring(req.method))
  assert(req.url == "https://api.example.com/v1/models", "net.request url: " .. tostring(req.url))
  assert(req.headers.Authorization == "Bearer " .. SECRET_TOKEN, "net.request authorization header")
  assert(req.headers.Accept == "application/json", "net.request accept header")
  assert(req.timeout_ms == 15000, "net.request timeout_ms")
  assert(req.max_bytes == 262144, "net.request max_bytes")

  assert(#env.register_calls == 1, "register call count")
  local spec = env.register_calls[1]
  assert(spec.name == "dynoauth", "register name")
  assert(spec.api == "openai-completions", "register api: " .. tostring(spec.api))
  assert(spec["base-url"] == "https://api.example.com/v1", "register base-url")
  assert(#spec.models == 2, "register model count: " .. #spec.models)
  assert(spec.models[1] == "gpt-a" and spec.models[2] == "gpt-b", "register models sorted")

  expect_contains(command({"status"}), "pending=none")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  local removed = command({"remove"})
  expect_contains(removed, "removed provider dynoauth")
  assert(#env.remove_calls == 1, "remove call count")
  assert(env.remove_calls[1] == "dynoauth", "remove name: " .. tostring(env.remove_calls[1]))
  env.remove_error = 'providers.remove: provider "dynoauth" is not registered by this extension'
  expect_error(function()
    command({"remove"})
  end, 'remove failed: providers.remove: provider "dynoauth" is not registered by this extension')
end

---Test_Browser_LoginPollRegister checks the browser PKCE flow end to end.
function Test_Browser_LoginPollRegister()
  local env = discovery_stub()
  env.settings = {
    issuer = "https://auth.example.com",
    base_url = "https://api.example.com/v1",
    models_url = "https://api.example.com/models",
    client_id = "my-client",
    scope = "openid profile",
  }
  env.authorize_poll_results = {
    {pending = true},
    {access_token = SECRET_TOKEN, token_type = "Bearer"},
  }
  env.json_value = {"model-x", {id = "model-y"}}
  env.body = '["model-x",{"id":"model-y"}]'

  local out = command({"login"})
  expect_contains(out, "browser login started; opened in the browser")
  expect_contains(out, "url: https://auth.example.com/authorize?state=abc")
  expect_contains(out, "redirect_uri: http://127.0.0.1:43210/callback")
  expect_contains(out, "expires in 300s")
  expect_absent(out, SECRET_TOKEN)
  assert(#env.authorize_start_calls == 1, "authorize_start call count")
  local start_opts = env.authorize_start_calls[1]
  assert(start_opts.provider == "dynoauth", "authorize_start provider")
  assert(start_opts.issuer == "https://auth.example.com", "authorize_start issuer")
  assert(start_opts.client_id == "my-client", "authorize_start client_id")
  assert(start_opts.scope == "openid profile", "authorize_start scope")

  out = command({"poll"})
  expect_contains(out, "still pending, finish the browser sign-in")
  assert(#env.authorize_poll_calls == 1, "authorize_poll call count")
  assert(env.authorize_poll_calls[1] == "flow-handle-1", "authorize_poll handle: "
    .. tostring(env.authorize_poll_calls[1]))
  assert(#env.register_calls == 0, "no registration while pending")

  out = command({"poll"})
  expect_contains(out, "registered dynoauth/2 models from api.example.com")
  expect_contains(out, "discovery: https://api.example.com/models (models_url)")
  expect_absent(out, SECRET_TOKEN)
  assert(env.net_calls[1].url == "https://api.example.com/models", "models_url wins")
  assert(env.register_calls[1].api == "openai-completions", "default api adapter")
  assert(env.register_calls[1]["base-url"] == "https://api.example.com/v1",
    "register base-url: " .. tostring(env.register_calls[1]["base-url"]))
  assert(#env.register_calls[1].models == 2, "browser flow model count")
  assert(env.auth_set_calls[1].secret == SECRET_TOKEN, "browser flow stored the token")
  expect_contains(command({"status"}), "pending=none")
end

---Test_Browser_LoginCancelAndReplace checks cancel, replace and pending loss.
function Test_Browser_LoginCancelAndReplace()
  local env = discovery_stub()
  env.settings = {
    issuer = "https://auth.example.com",
    base_url = "https://api.example.com/v1",
  }
  env.authorize_start_result = {
    handle = "flow-handle-1",
    url = "https://auth.example.com/authorize?state=one",
    redirect_uri = "http://127.0.0.1:43210/callback",
    opened = false,
    expires_in = 300,
  }
  local out = command({"login"})
  expect_contains(out, "open this URL in a browser")
  expect_contains(out, "url: https://auth.example.com/authorize?state=one")
  assert(#env.authorize_start_calls == 1, "first login call")
  assert(env.authorize_start_calls[1].client_id == nil, "empty client_id is omitted")

  env.authorize_start_result = {
    handle = "flow-handle-2",
    url = "https://auth.example.com/authorize?state=two",
    redirect_uri = "http://127.0.0.1:43211/callback",
    opened = true,
    expires_in = 300,
  }
  command({"login"})
  assert(#env.authorize_cancel_calls == 1, "replacing cancels the first flow")
  assert(env.authorize_cancel_calls[1] == "flow-handle-1", "cancelled first handle")

  out = command({"cancel"})
  expect_contains(out, "browser login cancelled")
  assert(#env.authorize_cancel_calls == 2, "cancel calls authorize_cancel")
  assert(env.authorize_cancel_calls[2] == "flow-handle-2", "cancelled second handle")
  expect_contains(command({"cancel"}), "no pending login")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  env.settings = device_settings()
  command({"start"})
  out = command({"cancel"})
  expect_contains(out, "device login cancelled")
  assert(#env.authorize_cancel_calls == 2, "device cancel has no host flow")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  env.settings = {
    issuer = "https://auth.example.com",
    base_url = "https://api.example.com/v1",
  }
  command({"login"})
  shutdown()
  expect_error(function()
    command({"poll"})
  end, "no pending login")
end

---Test_Discovery_ModelFilters checks id validation, dedup, sorting and the cap.
function Test_Discovery_ModelFilters()
  local env = discovery_stub()
  env.settings = device_settings()
  env.token_results = {
    {access_token = SECRET_TOKEN},
    {access_token = SECRET_TOKEN},
  }
  env.json_value = {data = {
    {id = "ok-model"},
    {id = "ok-model"},
    {id = "string-entry"},
    {id = string.rep("y", 200)},
    {id = string.rep("x", 201)},
    {id = "bad model"},
    {id = "bad\tmodel"},
    {id = "bad\nentry"},
    {id = ""},
    {id = 42},
    {name = "no-id"},
  }}
  env.body = '{"data":[]}'

  command({"start"})
  local out = command({"poll"})
  expect_contains(out, "registered dynoauth/3 models")
  expect_contains(out, "skipped: 8 invalid or excess entries")
  expect_absent(out, SECRET_TOKEN)
  local models = env.register_calls[1].models
  assert(#models == 3, "valid model count: " .. #models)
  assert(models[1] == "ok-model", "first model: " .. tostring(models[1]))
  assert(models[2] == "string-entry", "second model: " .. tostring(models[2]))
  assert(models[3] == string.rep("y", 200), "200-byte id must be accepted")

  local many = {}
  for index = 1, 505 do
    many[index] = {id = string.format("model-%03d", index)}
  end
  env.json_value = {data = many}
  command({"start"})
  out = command({"poll"})
  expect_contains(out, "registered dynoauth/500 models")
  expect_contains(out, "skipped: 5 invalid or excess entries")
  assert(#env.register_calls[2].models == 500, "model cap")
end

---Test_Discovery_Errors checks discovery, registration and auth failures.
function Test_Discovery_Errors()
  local cases = {
    {
      name = "http-status",
      net_result = {status = 401, headers = {}, body = '{"error":"invalid_token"}', truncated = false},
      want = "discovery failed: HTTP 401 from api.example.com",
      forbid = {"invalid_token", SECRET_TOKEN},
    },
    {
      name = "transport",
      net_error = "net.request: GET https://api.example.com/v1/models: boom " .. SECRET_TOKEN,
      want = "discovery request failed",
      forbid = {SECRET_TOKEN},
    },
    {
      name = "invalid-json",
      json_nil = true,
      body = "<html>not json</html>",
      want = "is not valid JSON",
      forbid = {"<html>", SECRET_TOKEN},
    },
    {
      name = "empty-list",
      json_value = {data = {}},
      want = "no usable model ids from api.example.com",
      forbid = {SECRET_TOKEN},
    },
    {
      name = "truncated",
      net_result = {status = 200, headers = {}, body = '{"data":[', truncated = true},
      want = "is too large",
      forbid = {SECRET_TOKEN},
    },
    {
      name = "invalid-response",
      net_result = "not-a-table",
      want = "invalid response from api.example.com",
      forbid = {SECRET_TOKEN},
    },
    {
      name = "register-conflict",
      register_error = "providers.register: provider \"dynoauth\" conflicts with configured provider",
      want = "providers.register failed",
      forbid = {SECRET_TOKEN},
    },
    {
      name = "auth-set",
      auth_set_error = "auth.set: write failed for " .. SECRET_TOKEN,
      want = "auth.set failed: auth.set: write failed for ***",
      forbid = {SECRET_TOKEN},
    },
  }
  for index = 1, #cases do
    local case = cases[index]
    local env = discovery_stub()
    env.settings = device_settings()
    env.token_results = {{access_token = SECRET_TOKEN}}
    env.body = case.body or '{"data":[{"id":"gpt-a"}]}'
    if case.json_nil then
      env.json_value = nil
    elseif case.json_value ~= nil then
      env.json_value = case.json_value
    end
    if case.net_result ~= nil then
      env.net_result = case.net_result
    end
    if case.net_error ~= nil then
      env.net_error = case.net_error
    end
    if case.register_error ~= nil then
      env.register_error = case.register_error
    end
    if case.auth_set_error ~= nil then
      env.auth_set_error = case.auth_set_error
    end
    command({"start"})
    local ok, err = pcall(command, {"poll"})
    assert(not ok, case.name .. ": expected a command error")
    local text = tostring(err)
    expect_contains(text, case.want)
    for _, forbidden in ipairs(case.forbid) do
      expect_absent(text, forbidden)
    end
    expect_error(function()
      command({"poll"})
    end, "no pending login")
  end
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

---Test_Error_Truncation_UTF8 checks sanitized errors keep complete UTF-8 characters.
function Test_Error_Truncation_UTF8()
  local env = discovery_stub()
  env.settings = device_settings()
  env.token_results = {{access_token = SECRET_TOKEN}}
  env.auth_set_error = "auth.set: a" .. string.rep("я", 100)
  command({"start"})
  local ok, err = pcall(command, {"poll"})
  assert(not ok, "expected auth.set error")
  local text = tostring(err)
  assert(valid_utf8(text), "error truncated inside a UTF-8 character: " .. text)
  assert(string.find(text, "auth.set failed: auth.set: a" .. string.rep("я", 74) .. "...", 1, true),
    "truncated error content: " .. text)
  assert(string.find(text, "...", 1, true), "truncated error must carry ellipsis")
end

---Test_Start_ValidationErrors checks settings validation before any OAuth call.
function Test_Start_ValidationErrors()
  local cases = {
    {
      name = "no-device-endpoint",
      settings = {token_endpoint = "https://auth.example.com/token", client_id = "cid-1",
        base_url = "https://api.example.com/v1"},
      args = {"start"},
      want = "device_endpoint is not configured",
    },
    {
      name = "bad-device-endpoint",
      settings = {device_endpoint = "auth.example.com/device",
        token_endpoint = "https://auth.example.com/token", client_id = "cid-1",
        base_url = "https://api.example.com/v1"},
      args = {"start"},
      want = "device_endpoint must be an http(s) URL",
    },
    {
      name = "no-token-endpoint",
      settings = {device_endpoint = "https://auth.example.com/device", client_id = "cid-1",
        base_url = "https://api.example.com/v1"},
      args = {"start"},
      want = "token_endpoint is not configured",
    },
    {
      name = "no-client-id",
      settings = {device_endpoint = "https://auth.example.com/device",
        token_endpoint = "https://auth.example.com/token",
        base_url = "https://api.example.com/v1"},
      args = {"start"},
      want = "client_id is not configured",
    },
    {
      name = "no-base-url",
      settings = {device_endpoint = "https://auth.example.com/device",
        token_endpoint = "https://auth.example.com/token", client_id = "cid-1"},
      args = {"start"},
      want = "base_url is not configured",
    },
    {
      name = "no-login-base-url",
      settings = {issuer = "https://auth.example.com"},
      args = {"login"},
      want = "base_url is not configured",
    },
    {
      name = "bad-models-url",
      settings = {device_endpoint = "https://auth.example.com/device",
        token_endpoint = "https://auth.example.com/token", client_id = "cid-1",
        base_url = "https://api.example.com/v1", models_url = "api.example.com/models"},
      args = {"start"},
      want = "models_url must be an http(s) URL",
    },
    {
      name = "login-no-issuer",
      settings = {base_url = "https://api.example.com/v1"},
      args = {"login"},
      want = "issuer is not configured",
    },
    {
      name = "login-bad-issuer",
      settings = {issuer = "ftp://auth.example.com", base_url = "https://api.example.com/v1"},
      args = {"login"},
      want = "issuer must be an http(s) URL",
    },
    {name = "poll-no-pending", settings = {}, args = {"poll"}, want = "no pending login"},
    {
      name = "start-attrs",
      settings = device_settings(),
      args = {"start", "extra"},
      want = "start takes no arguments",
    },
    {
      name = "status-attrs",
      settings = {},
      args = {"status", "extra"},
      want = "status takes no arguments",
    },
    {name = "unknown-action", settings = {}, args = {"discover", "passed-secret-token"},
      want = "discover is not a command"},
  }
  for index = 1, #cases do
    local case = cases[index]
    local env = discovery_stub()
    env.settings = case.settings
    local ok, err = pcall(command, case.args)
    assert(not ok, case.name .. ": expected a command error")
    local text = tostring(err)
    expect_contains(text, case.want)
    if case.name == "unknown-action" then
      expect_absent(text, "passed-secret-token")
    end
    assert(#env.device_start_calls == 0, case.name .. ": device_start must not run")
    assert(#env.token_calls == 0, case.name .. ": oauth.token must not run")
    assert(#env.authorize_start_calls == 0, case.name .. ": authorize_start must not run")
    assert(#env.auth_set_calls == 0, case.name .. ": auth.set must not run")
  end
end

---Test_Poll_ExpiryAndTerminalErrors checks expiry, terminal codes and retries.
function Test_Poll_ExpiryAndTerminalErrors()
  local env = discovery_stub()
  env.settings = device_settings()

  command({"start"})
  env.now = env.now + 601000
  expect_error(function()
    command({"poll"})
  end, "device login expired; run /model-discovery start again")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  env.token_results = {{error = "invalid_grant"}}
  command({"start"})
  expect_error(function()
    command({"poll"})
  end, "device login failed (invalid_grant); run /model-discovery start again")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  env.token_results = {
    {raise = "oauth.token: boom " .. DEVICE_SECRET},
    {access_token = SECRET_TOKEN},
  }
  env.token_index = 0
  command({"start"})
  local ok, err = pcall(command, {"poll"})
  assert(not ok, "device token transport error must fail")
  expect_contains(tostring(err), "token poll failed")
  expect_contains(tostring(err), "boom ***")
  expect_absent(tostring(err), DEVICE_SECRET)
  expect_contains(command({"status"}), "pending=device")
  local out = command({"poll"})
  expect_contains(out, "registered dynoauth/1 models")
  expect_absent(out, SECRET_TOKEN)

  env.settings = {
    issuer = "https://auth.example.com",
    base_url = "https://api.example.com/v1",
  }
  env.authorize_poll_results = {{error = "access_denied"}}
  env.authorize_poll_index = 0
  command({"login"})
  expect_error(function()
    command({"poll"})
  end, "browser login failed (access_denied); run /model-discovery login again")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  env.authorize_poll_results = {{raise = "oauth.authorize_poll: flow expired"}}
  env.authorize_poll_index = 0
  command({"login"})
  expect_error(function()
    command({"poll"})
  end, "browser poll failed: oauth.authorize_poll: flow expired")
  expect_error(function()
    command({"poll"})
  end, "no pending login")

  command({"login"})
  env.now = env.now + 301000
  local cancels = #env.authorize_cancel_calls
  expect_error(function()
    command({"poll"})
  end, "browser login expired; run /model-discovery login again")
  assert(#env.authorize_cancel_calls == cancels + 1, "expired browser flow is cancelled")
end

---Test_Status_Report checks the status output and degrade paths.
function Test_Status_Report()
  local env = discovery_stub()
  env.settings = {
    issuer = "https://auth.example.com",
    client_id = "my-client",
    base_url = "https://api.example.com/v1",
    api = "anthropic-messages",
    device_endpoint = "https://auth.example.com/device",
  }
  env.auth_status_result = {provider = "dynoauth", stored = true, type = "oauth"}
  env.model_list = {
    {ref = "other/keep-out", provider = "other"},
    {ref = "dynoauth/gpt-b", provider = "dynoauth"},
    {ref = "dynoauth/gpt-a", provider = "dynoauth"},
  }
  local out = command({})
  expect_contains(out, "model-discovery: provider=dynoauth auth=stored/oauth pending=none")
  expect_contains(out, "  issuer=https://auth.example.com (user)")
  expect_contains(out, "  client_id=my-client (user)")
  expect_contains(out, "  scope=(not set) (default)")
  expect_contains(out, "  api=anthropic-messages (user)")
  expect_contains(out, "  models_url=(not set) (default)")
  expect_contains(out, "  base_url=https://api.example.com/v1 (user)")
  expect_contains(out, "  token_endpoint=(not set) (default)")
  expect_contains(out, "  discovery=https://api.example.com/v1/models (base_url)")
  expect_contains(out, "  models (2): dynoauth/gpt-a dynoauth/gpt-b")
  expect_absent(out, "other/keep-out")
  assert(command({"status"}) == out, "status is the default action")

  env.settings = {
    issuer = "https://auth.example.com",
    base_url = "https://api.example.com/v1/",
  }
  env.auth_status_result = {provider = "dynoauth", stored = false}
  out = command({"status"})
  expect_contains(out, "auth=missing")
  expect_contains(out, "discovery=https://api.example.com/v1/models (base_url)")
  expect_contains(out, "models (2)")

  env.auth_status_result = {provider = "dynoauth", stored = true}
  expect_contains(command({"status"}), "auth=stored/oauth")

  env.auth_status_error = "auth.status: unavailable"
  expect_contains(command({"status"}), "auth=unavailable")
  env.auth_status_error = nil

  env.model_list_error = "model.list: unavailable"
  expect_contains(command({"status"}), "models=unavailable")
  env.model_list_error = nil

  env.model_api = false
  env = discovery_stub(env)
  expect_contains(command({"status"}), "models=unavailable")
  env.model_api = true
  env.model_list = {}
  env = discovery_stub(env)
  expect_contains(command({"status"}), "models=none registered")

  local many = {}
  for index = 1, 23 do
    many[index] = {ref = string.format("dynoauth/m-%02d", index), provider = "dynoauth"}
  end
  env.model_list = many
  out = command({"status"})
  expect_contains(out, "models (23): dynoauth/m-01")
  expect_contains(out, "(+3 more)")

  env.settings = {}
  env.settings_error = "settings.get: unavailable"
  out = command({"status"})
  expect_contains(out, "issuer=(not set) (default)")
  expect_contains(out, "discovery=(not set: configure base_url or models_url)")
end

-- EOF: "main_test.lua"
