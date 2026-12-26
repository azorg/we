-- File: "main.lua"

-- Model discovery extension: OAuth sign-in (device flow or browser PKCE
-- flow), vendor model discovery over an OpenAI-compatible model list and
-- dynamic registration of the in-memory "dynoauth" provider
-- (we.providers.register). Tokens are stored only through we.auth.set into
-- auth.yaml; the extension never writes them to session state, storage or
-- its output. Pending OAuth flows live in process memory only.
-- Permissions: net-ask true, auth [dynoauth], providers true, model true.

---Fixed provider name shared by the auth allowlist, the dynamic provider and
---the model references (name/model).
---@type string
local PROVIDER = "dynoauth"

---Command name registered with the host.
---@type string
local COMMAND_NAME = "model-discovery"

---Credential type stored in auth.yaml for the OAuth access token.
---@type string
local AUTH_TYPE = "oauth"

---Provider API adapter used when the api setting is empty.
---@type string
local DEFAULT_API = "openai-completions"

---OAuth grant type for the device-flow token poll (RFC 8628).
---@type string
local DEVICE_GRANT = "urn:ietf:params:oauth:grant-type:device_code"

---OAuth error codes that mean "wait and poll again".
---@type string[]
local PENDING_CODES = {"authorization_pending", "slow_down"}

---Maximum accepted model id length in bytes.
---@type integer
local MAX_MODEL_ID_LEN = 200

---Maximum number of models registered from one discovery response.
---@type integer
local MAX_MODELS = 500

---Maximum number of model references listed by /model-discovery status.
---@type integer
local STATUS_MODEL_LIMIT = 20

---Timeout in milliseconds for the model discovery request.
---@type integer
local DISCOVERY_TIMEOUT_MS = 15000

---Response size limit in bytes for the model discovery request.
---@type integer
local DISCOVERY_MAX_BYTES = 262144

---Maximum length of a sanitized error message shown to the user.
---@type integer
local ERROR_TEXT_LIMIT = 160

---Manifest settings read by the extension, in status display order.
---@type string[]
local SETTING_KEYS = {
  "issuer",
  "client_id",
  "scope",
  "api",
  "models_url",
  "base_url",
  "device_endpoint",
  "token_endpoint",
}

---PendingFlow describes the single OAuth flow in progress.
---@class PendingFlow
---@field kind string Flow kind: "device" or "browser".
---@field device_code? string Secret device code polled by the device flow.
---@field client_id? string Client id used by the device flow.
---@field token_endpoint? string Token endpoint polled by the device flow.
---@field handle? string Host flow handle of the browser flow.
---@field expires_at? integer Unix milliseconds when the flow stops being valid.

---pending is the login flow in progress; it lives in process memory only,
---is never written to disk and is dropped on restart, cancel or completion.
---@type PendingFlow|nil
local pending = nil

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

---Remove trailing slashes from a URL fragment.
---@param raw string URL or base URL.
---@return string Text without trailing slashes.
local function trim_trailing_slash(raw)
  local s = raw
  while string.sub(s, -1) == "/" do
    s = string.sub(s, 1, -2)
  end
  return s
end

---Check that a value looks like an absolute http or https URL.
---@param raw string Candidate URL.
---@return boolean True when the value starts with http:// or https:// and has no spaces.
local function is_http_url(raw)
  if type(raw) ~= "string" or raw == "" then
    return false
  end
  return string.match(raw, "^https?://%S+$") ~= nil
end

---Extract the host part of a URL for messages and errors.
---@param raw string URL to inspect.
---@return string Host without userinfo, or "endpoint" when unparseable.
local function url_host(raw)
  local host = string.match(raw, "^%a[%w+.-]*://([^/?#]+)")
  if type(host) ~= "string" or host == "" then
    return "endpoint"
  end
  host = string.gsub(host, "^[^@]*@", "")
  if host == "" then
    return "endpoint"
  end
  return host
end

---Replace every plain occurrence of needle in text.
---@param text string Text to scan.
---@param needle string Literal substring to replace; empty means no-op.
---@param replacement string Replacement text.
---@return string Text with every occurrence replaced.
local function replace_plain(text, needle, replacement)
  if type(needle) ~= "string" or needle == "" then
    return text
  end
  local parts = {}
  local pos = 1
  while true do
    local start_at, end_at = string.find(text, needle, pos, true)
    if start_at == nil then
      break
    end
    parts[#parts + 1] = string.sub(text, pos, start_at - 1)
    parts[#parts + 1] = replacement
    pos = end_at + 1
  end
  parts[#parts + 1] = string.sub(text, pos)
  return table.concat(parts)
end

---Cut valid UTF-8 text to at most a byte limit without splitting a character.
---@param text string Valid UTF-8 text.
---@param limit integer Maximum number of bytes to keep.
---@return string Text of at most limit bytes without a broken sequence.
local function cut_utf8_bytes(text, limit)
  if limit <= 0 then
    return ""
  end
  if #text <= limit then
    return text
  end
  local cut = limit
  while cut > 0 do
    local byte = string.byte(text, cut + 1)
    if byte == nil or byte < 0x80 or byte > 0xBF then
      break
    end
    cut = cut - 1
  end
  return string.sub(text, 1, cut)
end

---Mask a secret, flatten newlines and truncate an error for display.
---@param raw unknown Error text or value raised by the host.
---@param secret string|nil Secret to mask in the text (token or device code).
---@return string Single-line error text of at most ERROR_TEXT_LIMIT bytes plus ellipsis.
local function sanitize_error(raw, secret)
  local text = tostring(raw or "")
  if type(secret) == "string" and secret ~= "" then
    text = replace_plain(text, secret, "***")
  end
  text = string.gsub(text, "[%c]+", " ")
  text = trim_text(text)
  if #text > ERROR_TEXT_LIMIT then
    text = cut_utf8_bytes(text, ERROR_TEXT_LIMIT) .. "..."
  end
  return text
end

---Keep only a safe OAuth error code for messages.
---@param raw unknown Error code returned by an OAuth helper.
---@return string Safe code of at most 64 characters, or "oauth_error".
local function clean_code(raw)
  if type(raw) ~= "string" then
    return "oauth_error"
  end
  local code = trim_text(raw)
  if code == "" or #code > 64 or string.match(code, "^[%w_.%-]+$") == nil then
    return "oauth_error"
  end
  return code
end

---Return the current Unix time from we.time.
---@return integer|nil Unix milliseconds, or nil when we.time is unavailable.
local function now_ms()
  if type(we) ~= "table" or type(we.time) ~= "table"
      or type(we.time.unix_ms) ~= "function" then
    return nil
  end
  local ok, value = pcall(we.time.unix_ms)
  if not ok or type(value) ~= "number" then
    return nil
  end
  return value
end

---Read one manifest setting and its source; errors mean a missing value.
---@param key string Setting key declared in the manifest config schema.
---@return unknown Setting value or nil when unreadable.
---@return string Source reported by the host or an empty string.
local function read_setting(key)
  if type(we) ~= "table" or type(we.settings) ~= "table"
      or type(we.settings.get) ~= "function" then
    return nil, ""
  end
  local ok, value, source = pcall(we.settings.get, key)
  if not ok then
    return nil, ""
  end
  if type(source) ~= "string" then
    source = ""
  end
  return value, source
end

---Normalize a settings source label for status output.
---@param source string Source string reported by the host or empty.
---@return string Source label such as user, default or temporary.
local function settings_source(source)
  if type(source) ~= "string" or source == "" then
    return "default"
  end
  return source
end

---Read every manifest setting trimmed, with its source label.
---@return table<string, string> Trimmed setting values ("" when unset).
---@return table<string, string> Source label per setting key.
local function read_settings()
  local values, sources = {}, {}
  for index = 1, #SETTING_KEYS do
    local key = SETTING_KEYS[index]
    local raw, source = read_setting(key)
    if type(raw) == "string" then
      values[key] = trim_text(raw)
    else
      values[key] = ""
    end
    sources[key] = settings_source(source)
  end
  return values, sources
end

---Validate a URL setting when it is not empty.
---@param value string Trimmed setting value.
---@param key string Setting key used in the error message.
local function require_optional_http_url(value, key)
  if value == "" then
    return
  end
  if not is_http_url(value) then
    error("model-discovery: " .. key .. " must be an http(s) URL")
  end
end

---Require a setting to hold a usable http(s) URL.
---@param value string Trimmed setting value.
---@param key string Setting key used in the error message.
local function require_http_url(value, key)
  if value == "" then
    error(string.format(
      "model-discovery: %s is not configured; run: we ext config %s %s <url>",
      key, COMMAND_NAME, key))
  end
  require_optional_http_url(value, key)
end

---Pick the model list URL and the settings rule that produced it.
---@param values table<string, string> Effective setting values.
---@return string Discovery URL built from models_url or base_url.
---@return string Rule key: models_url or base_url.
local function discovery_url(values)
  if values.models_url ~= "" then
    return values.models_url, "models_url"
  end
  return trim_trailing_slash(values.base_url) .. "/models", "base_url"
end

---Return the effective provider API adapter.
---@param values table<string, string> Effective setting values.
---@return string API adapter name passed to we.providers.register.
local function effective_api(values)
  if values.api == "" then
    return DEFAULT_API
  end
  return values.api
end

---Cancel a browser OAuth flow on the host, ignoring host errors.
---@param handle string|nil Flow handle returned by we.oauth.authorize_start.
local function cancel_browser_flow(handle)
  if type(handle) ~= "string" or handle == "" then
    return
  end
  if type(we) ~= "table" or type(we.oauth) ~= "table"
      or type(we.oauth.authorize_cancel) ~= "function" then
    return
  end
  pcall(we.oauth.authorize_cancel, handle)
end

---Forget the pending flow and cancel a browser flow on the host.
local function drop_pending()
  if pending ~= nil and pending.kind == "browser" then
    cancel_browser_flow(pending.handle)
  end
  pending = nil
end

---Check that a discovered model id is a usable value.
---@param raw unknown Candidate model id from the discovery response.
---@return boolean True when the id is a non-empty string without whitespace or control characters.
local function valid_model_id(raw)
  if type(raw) ~= "string" or raw == "" or #raw > MAX_MODEL_ID_LEN then
    return false
  end
  return string.find(raw, "[%c%s]") == nil
end

---Collect valid unique model ids from a JSON list of strings or {id=...} objects.
---@param list table Array-like table of discovery entries.
---@param out string[] Accumulator of valid ids (appended in place).
---@param seen table<string, boolean> Set of already collected ids (updated in place).
---@return integer Number of rejected or duplicate entries.
local function collect_ids(list, out, seen)
  local skipped = 0
  local entries = {}
  for key, entry in pairs(list) do
    if type(key) == "number" then
      entries[#entries + 1] = entry
    end
  end
  for index = 1, #entries do
    local entry = entries[index]
    local id = nil
    if type(entry) == "string" then
      id = entry
    elseif type(entry) == "table" and type(entry.id) == "string" then
      id = entry.id
    end
    if valid_model_id(id) then
      if seen[id] then
        skipped = skipped + 1
      else
        seen[id] = true
        out[#out + 1] = id
      end
    else
      skipped = skipped + 1
    end
  end
  return skipped
end

---Extract sorted model ids from an OpenAI-compatible discovery response.
---@param decoded unknown Decoded JSON body of the model list response.
---@return string[] Sorted unique model ids, capped at MAX_MODELS.
---@return integer Number of entries skipped as invalid, duplicate or excess.
local function extract_model_ids(decoded)
  local ids = {}
  if type(decoded) ~= "table" then
    return ids, 1
  end
  local source = nil
  if type(decoded.data) == "table" then
    source = decoded.data
  else
    local numeric = 0
    for key, _ in pairs(decoded) do
      if type(key) == "number" then
        numeric = numeric + 1
      end
    end
    if numeric > 0 then
      source = decoded
    end
  end
  if source == nil then
    return ids, 0
  end
  local seen = {}
  local skipped = collect_ids(source, ids, seen)
  table.sort(ids)
  if #ids > MAX_MODELS then
    skipped = skipped + (#ids - MAX_MODELS)
    local limited = {}
    for index = 1, MAX_MODELS do
      limited[index] = ids[index]
    end
    ids = limited
  end
  return ids, skipped
end

---Store the token, discover models and register the fixed provider.
---@param token string OAuth access token; never echoed in output or errors.
---@param values table<string, string> Effective setting values.
---@return string Command output summarizing the registration.
local function finish_login(token, values)
  if type(we) ~= "table" or type(we.auth) ~= "table"
      or type(we.auth.set) ~= "function" then
    error("model-discovery: we.auth.set is unavailable")
  end
  local stored, auth_err = pcall(we.auth.set, PROVIDER, AUTH_TYPE, token)
  if not stored then
    error("model-discovery: auth.set failed: " .. sanitize_error(auth_err, token))
  end
  require_http_url(values.base_url, "base_url")
  require_optional_http_url(values.models_url, "models_url")
  local url, rule = discovery_url(values)
  if type(we) ~= "table" or type(we.net) ~= "table"
      or type(we.net.request) ~= "function" then
    error("model-discovery: we.net.request is unavailable")
  end
  local requested, response = pcall(we.net.request, {
    method = "GET",
    url = url,
    headers = {
      Authorization = "Bearer " .. token,
      Accept = "application/json",
    },
    timeout_ms = DISCOVERY_TIMEOUT_MS,
    max_bytes = DISCOVERY_MAX_BYTES,
  })
  if not requested then
    error("model-discovery: discovery request failed: "
      .. sanitize_error(response, token))
  end
  local body = response
  local host = url_host(url)
  if type(body) ~= "table" then
    error("model-discovery: discovery failed: invalid response from " .. host)
  end
  local status = tonumber(body.status)
  if status == nil then
    error("model-discovery: discovery failed: invalid response from " .. host)
  end
  if status < 200 or status >= 300 then
    error(string.format("model-discovery: discovery failed: HTTP %d from %s",
      math.floor(status), host))
  end
  if body.truncated == true then
    error("model-discovery: discovery failed: response from " .. host .. " is too large")
  end
  if type(body.body) ~= "string" or body.body == "" then
    error("model-discovery: discovery failed: empty response from " .. host)
  end
  if type(json) ~= "table" or type(json.decode) ~= "function" then
    error("model-discovery: json.decode is unavailable")
  end
  local decoded_ok, decoded = pcall(json.decode, body.body)
  if not decoded_ok then
    error("model-discovery: discovery failed: response from " .. host
      .. " is not valid JSON")
  end
  local models, skipped = extract_model_ids(decoded)
  if #models == 0 then
    error("model-discovery: discovery failed: no usable model ids from " .. host)
  end
  if type(we) ~= "table" or type(we.providers) ~= "table"
      or type(we.providers.register) ~= "function" then
    error("model-discovery: we.providers.register is unavailable")
  end
  local spec = {
    name = PROVIDER,
    api = effective_api(values),
    ["base-url"] = values.base_url,
    models = models,
  }
  local registered, register_err = pcall(we.providers.register, spec)
  if not registered then
    error("model-discovery: providers.register failed: "
      .. sanitize_error(register_err, token))
  end
  local lines = {
    string.format("model-discovery: registered %s/%d models from %s",
      PROVIDER, #models, host),
    string.format("  discovery: %s (%s)", url, rule),
    string.format("  auth: stored %s/%s in auth.yaml; see we.model.list for refs",
      PROVIDER, AUTH_TYPE),
  }
  if skipped > 0 then
    lines[#lines + 1] = string.format("  skipped: %d invalid or excess entries", skipped)
  end
  return table.concat(lines, "\n")
end

---Turn an OAuth poll result into a command outcome.
---@param result table Whitelisted token fields or an error table from we.oauth.
---@param values table<string, string> Effective setting values.
---@param label string Flow label used in messages: device or browser.
---@return string Command output text.
local function apply_token_result(result, values, label)
  local code = nil
  if type(result.error) == "string" and result.error ~= "" then
    code = clean_code(result.error)
  end
  if code ~= nil then
    for index = 1, #PENDING_CODES do
      if code == PENDING_CODES[index] then
        if code == "slow_down" then
          return "model-discovery: still pending, retry /model-discovery poll later"
            .. " (slow_down: wait longer between polls)"
        end
        return "model-discovery: still pending, retry /model-discovery poll later"
      end
    end
    pending = nil
    local renew = "login"
    if label == "device" then
      renew = "start"
    end
    error(string.format(
      "model-discovery: %s login failed (%s); run /model-discovery %s again",
      label, code, renew))
  end
  local token = result.access_token
  if type(token) ~= "string" or token == "" then
    error("model-discovery: " .. label .. " poll failed: invalid token response")
  end
  pending = nil
  return finish_login(token, values)
end

---Poll the pending device flow token endpoint.
---@param flow PendingFlow Device flow with device_code, client_id and token_endpoint.
---@param values table<string, string> Effective setting values.
---@return string Command output text.
local function poll_device(flow, values)
  if type(we) ~= "table" or type(we.oauth) ~= "table"
      or type(we.oauth.token) ~= "function" then
    error("model-discovery: we.oauth.token is unavailable")
  end
  local ok, result = pcall(we.oauth.token, {
    provider = PROVIDER,
    endpoint = flow.token_endpoint,
    client_id = flow.client_id,
    grant_type = DEVICE_GRANT,
    device_code = flow.device_code,
  })
  if not ok then
    error("model-discovery: token poll failed: "
      .. sanitize_error(result, flow.device_code))
  end
  if type(result) ~= "table" then
    error("model-discovery: token poll failed: invalid response from token endpoint")
  end
  return apply_token_result(result, values, "device")
end

---Poll the pending browser PKCE flow.
---@param flow PendingFlow Browser flow with a host handle.
---@param values table<string, string> Effective setting values.
---@return string Command output text.
local function poll_browser(flow, values)
  if type(we) ~= "table" or type(we.oauth) ~= "table"
      or type(we.oauth.authorize_poll) ~= "function" then
    error("model-discovery: we.oauth.authorize_poll is unavailable")
  end
  local ok, result = pcall(we.oauth.authorize_poll, flow.handle)
  if not ok then
    pending = nil
    error("model-discovery: browser poll failed: "
      .. sanitize_error(result, flow.handle))
  end
  if type(result) ~= "table" then
    error("model-discovery: browser poll failed: invalid response")
  end
  if result.pending == true then
    return "model-discovery: still pending, finish the browser sign-in"
      .. " and retry /model-discovery poll"
  end
  return apply_token_result(result, values, "browser")
end

---Describe the stored credential without revealing secrets.
---@return string Label: stored/TYPE, missing or unavailable.
local function auth_label()
  if type(we) ~= "table" or type(we.auth) ~= "table"
      or type(we.auth.status) ~= "function" then
    return "unavailable"
  end
  local ok, result = pcall(we.auth.status, PROVIDER)
  if not ok or type(result) ~= "table" then
    return "unavailable"
  end
  if result.stored ~= true then
    return "missing"
  end
  local kind = result.type
  if type(kind) ~= "string" or kind == "" then
    kind = AUTH_TYPE
  end
  return "stored/" .. kind
end

---Describe the pending flow and its remaining lifetime.
---@return string Label: none, device, browser, or kind with remaining seconds.
local function pending_label()
  if pending == nil then
    return "none"
  end
  local kind = "device"
  if pending.kind == "browser" then
    kind = "browser"
  end
  local now = now_ms()
  if pending.expires_at == nil or now == nil then
    return kind
  end
  local remaining = math.floor((pending.expires_at - now) / 1000)
  if remaining < 0 then
    remaining = 0
  end
  return string.format("%s (expires in %ds)", kind, math.floor(remaining))
end

---List model references of the fixed provider from we.model.list.
---@return string[]|nil Sorted references, or nil when we.model.list is unavailable.
local function provider_refs()
  if type(we) ~= "table" or type(we.model) ~= "table"
      or type(we.model.list) ~= "function" then
    return nil
  end
  local ok, rows = pcall(we.model.list)
  if not ok or type(rows) ~= "table" then
    return nil
  end
  local prefix = PROVIDER .. "/"
  local refs = {}
  for index = 1, #rows do
    local row = rows[index]
    if type(row) == "table" and type(row.ref) == "string" then
      local ref = row.ref
      if row.provider == PROVIDER or string.sub(ref, 1, #prefix) == prefix then
        refs[#refs + 1] = ref
      end
    end
  end
  table.sort(refs)
  return refs
end

---Build the status section of the registered provider models.
---@return string One output line describing the registered references.
local function model_section()
  local refs = provider_refs()
  if refs == nil then
    return "  models=unavailable"
  end
  if #refs == 0 then
    return "  models=none registered"
  end
  local shown = {}
  local count = math.min(#refs, STATUS_MODEL_LIMIT)
  for index = 1, count do
    shown[index] = refs[index]
  end
  local text = string.format("  models (%d): %s", #refs, table.concat(shown, " "))
  if #refs > count then
    text = text .. string.format(" (+%d more)", #refs - count)
  end
  return text
end

---Build the /model-discovery status output.
---@return string Multi-line status text.
local function format_status()
  local values, sources = read_settings()
  local lines = {
    string.format("model-discovery: provider=%s auth=%s pending=%s",
      PROVIDER, auth_label(), pending_label()),
  }
  for index = 1, #SETTING_KEYS do
    local key = SETTING_KEYS[index]
    local value = values[key]
    if value == "" then
      lines[#lines + 1] = string.format("  %s=(not set) (%s)", key, sources[key])
    else
      lines[#lines + 1] = string.format("  %s=%s (%s)", key, value, sources[key])
    end
  end
  local url, rule = discovery_url(values)
  if values.models_url == "" and values.base_url == "" then
    lines[#lines + 1] = "  discovery=(not set: configure base_url or models_url)"
  else
    lines[#lines + 1] = string.format("  discovery=%s (%s)", url, rule)
  end
  lines[#lines + 1] = model_section()
  return table.concat(lines, "\n")
end

---Start the OAuth device flow and keep the device code in process memory.
---@return string Command output with the user code and verification URI.
local function start_command()
  local values = read_settings()
  require_http_url(values.device_endpoint, "device_endpoint")
  require_http_url(values.token_endpoint, "token_endpoint")
  if values.client_id == "" then
    error("model-discovery: client_id is not configured; run: we ext config "
      .. COMMAND_NAME .. " client_id <id>")
  end
  require_http_url(values.base_url, "base_url")
  require_optional_http_url(values.models_url, "models_url")
  if type(we) ~= "table" or type(we.oauth) ~= "table"
      or type(we.oauth.device_start) ~= "function" then
    error("model-discovery: we.oauth.device_start is unavailable")
  end
  drop_pending()
  local opts = {
    provider = PROVIDER,
    endpoint = values.device_endpoint,
    client_id = values.client_id,
  }
  if values.scope ~= "" then
    opts.scope = values.scope
  end
  local ok, result = pcall(we.oauth.device_start, opts)
  if not ok then
    error("model-discovery: device login failed: " .. sanitize_error(result))
  end
  if type(result) ~= "table" then
    error("model-discovery: device login failed: invalid response")
  end
  if type(result.error) == "string" and result.error ~= "" then
    error("model-discovery: device login failed: " .. clean_code(result.error))
  end
  if type(result.device_code) ~= "string" or result.device_code == ""
      or type(result.user_code) ~= "string" or result.user_code == ""
      or type(result.verification_uri) ~= "string" or result.verification_uri == "" then
    error("model-discovery: device login failed: invalid response")
  end
  local expires_in = tonumber(result.expires_in)
  if expires_in == nil or expires_in <= 0 then
    expires_in = nil
  end
  local interval = tonumber(result.interval)
  if interval == nil or interval <= 0 then
    interval = 5
  end
  interval = math.floor(interval)
  local expires_at = nil
  local now = now_ms()
  if expires_in ~= nil and now ~= nil then
    expires_at = now + math.floor(expires_in) * 1000
  end
  pending = {
    kind = "device",
    device_code = result.device_code,
    client_id = values.client_id,
    token_endpoint = values.token_endpoint,
    expires_at = expires_at,
  }
  local lines = {
    "model-discovery: device login started",
    "  user_code: " .. result.user_code,
    "  verification_uri: " .. result.verification_uri,
  }
  if type(result.verification_uri_complete) == "string"
      and result.verification_uri_complete ~= "" then
    lines[#lines + 1] = "  verification_uri_complete: " .. result.verification_uri_complete
  end
  if expires_in ~= nil then
    lines[#lines + 1] = string.format(
      "  expires in %ds, poll interval %ds; run /model-discovery poll after confirming",
      math.floor(expires_in), interval)
  else
    lines[#lines + 1] = string.format(
      "  poll interval %ds; run /model-discovery poll after confirming", interval)
  end
  return table.concat(lines, "\n")
end

---Start the browser PKCE flow through issuer metadata discovery.
---@return string Command output with the authorization URL.
local function login_command()
  local values = read_settings()
  require_http_url(values.issuer, "issuer")
  require_http_url(values.base_url, "base_url")
  require_optional_http_url(values.models_url, "models_url")
  if type(we) ~= "table" or type(we.oauth) ~= "table"
      or type(we.oauth.authorize_start) ~= "function" then
    error("model-discovery: we.oauth.authorize_start is unavailable")
  end
  drop_pending()
  local opts = {
    provider = PROVIDER,
    issuer = values.issuer,
  }
  if values.client_id ~= "" then
    opts.client_id = values.client_id
  end
  if values.scope ~= "" then
    opts.scope = values.scope
  end
  local ok, result = pcall(we.oauth.authorize_start, opts)
  if not ok then
    error("model-discovery: browser login failed: " .. sanitize_error(result))
  end
  if type(result) ~= "table" or type(result.handle) ~= "string" or result.handle == ""
      or type(result.url) ~= "string" or result.url == "" then
    error("model-discovery: browser login failed: invalid response")
  end
  local expires_in = tonumber(result.expires_in)
  if expires_in == nil or expires_in <= 0 then
    expires_in = nil
  end
  local expires_at = nil
  local now = now_ms()
  if expires_in ~= nil and now ~= nil then
    expires_at = now + math.floor(expires_in) * 1000
  end
  pending = {
    kind = "browser",
    handle = result.handle,
    expires_at = expires_at,
  }
  local opened = "open this URL in a browser:"
  if result.opened == true then
    opened = "opened in the browser:"
  end
  local lines = {
    "model-discovery: browser login started; " .. opened,
    "  url: " .. result.url,
  }
  if type(result.redirect_uri) == "string" and result.redirect_uri ~= "" then
    lines[#lines + 1] = "  redirect_uri: " .. result.redirect_uri
  end
  if expires_in ~= nil then
    lines[#lines + 1] = string.format(
      "  expires in %ds; run /model-discovery poll after the browser sign-in",
      math.floor(expires_in))
  else
    lines[#lines + 1] = "  run /model-discovery poll after the browser sign-in"
  end
  return table.concat(lines, "\n")
end

---Poll the pending login flow, or report that nothing is pending.
---@return string Command output text.
local function poll_command()
  if pending == nil then
    error("model-discovery: no pending login; run /model-discovery start (device)"
      .. " or /model-discovery login (browser) first")
  end
  local flow = pending
  local now = now_ms()
  if flow.expires_at ~= nil and now ~= nil and now >= flow.expires_at then
    local kind = "device"
    local renew = "start"
    if flow.kind == "browser" then
      kind = "browser"
      renew = "login"
      cancel_browser_flow(flow.handle)
    end
    pending = nil
    error(string.format("model-discovery: %s login expired; run /model-discovery %s again",
      kind, renew))
  end
  local values = read_settings()
  if flow.kind == "browser" then
    return poll_browser(flow, values)
  end
  return poll_device(flow, values)
end

---Cancel the pending login flow.
---@return string Command output text.
local function cancel_command()
  if pending == nil then
    return "model-discovery: no pending login"
  end
  local kind = "device"
  if pending.kind == "browser" then
    kind = "browser"
    cancel_browser_flow(pending.handle)
  end
  pending = nil
  return "model-discovery: " .. kind .. " login cancelled"
end

---Remove the dynamic provider registered by this extension.
---@return string Command output text.
local function remove_command()
  if type(we) ~= "table" or type(we.providers) ~= "table"
      or type(we.providers.remove) ~= "function" then
    error("model-discovery: we.providers.remove is unavailable")
  end
  local ok, err = pcall(we.providers.remove, PROVIDER)
  if not ok then
    error("model-discovery: remove failed: " .. sanitize_error(err))
  end
  return "model-discovery: removed provider " .. PROVIDER
end

---Execute the /model-discovery command.
---@param args table|nil Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function discovery_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = string.lower(trim_text(tostring(argv[1] or "")))
  if action == "" or action == "status" then
    if argv[2] ~= nil then
      error("model-discovery: status takes no arguments")
    end
    return format_status()
  end
  if action == "discover" then
    error("model-discovery: discover is not a command; tokens are never accepted"
      .. " as arguments; run /model-discovery start or login, then poll")
  end
  if action == "start" or action == "login" or action == "poll"
      or action == "cancel" or action == "remove" then
    if argv[2] ~= nil then
      error("model-discovery: " .. action .. " takes no arguments")
    end
    if action == "start" then
      return start_command()
    end
    if action == "login" then
      return login_command()
    end
    if action == "poll" then
      return poll_command()
    end
    if action == "cancel" then
      return cancel_command()
    end
    return remove_command()
  end
  error("model-discovery: unknown action; use /model-discovery"
    .. " [status|start|login|poll|cancel|remove]")
end

---Register the /model-discovery command.
---@return table Host bindings with commands and no hooks.
function register()
  return {
    tools = {},
    commands = {{
      name = COMMAND_NAME,
      description = "Manage provider discovery and login with /model-discovery",
      subcommands = {
        {name = "status", description = "Show discovery status"},
        {name = "start", description = "Start device login"},
        {name = "login", description = "Start browser login"},
        {name = "poll", description = "Check pending login"},
        {name = "cancel", description = "Cancel pending login"},
        {name = "remove", description = "Remove stored login"},
      },
    }},
    hooks = {},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:model-discovery).
---@param args table|nil Arguments supplied by the host.
---@return string Command output text.
function invoke(name, args)
  if name == "command:" .. COMMAND_NAME then
    return discovery_command(args)
  end
  return "model-discovery: unknown invocation " .. tostring(name)
end

---Release extension resources: the pending flow lives in memory only.
function shutdown()
  pending = nil
end

-- EOF: "main.lua"
