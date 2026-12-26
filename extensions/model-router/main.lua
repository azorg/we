-- File: "main.lua"

-- Model router extension: a pilot routing layer on top of the Lua model API
-- (we.model.list/current/select). The /router command shows the configured
-- models, the current model and the routing settings, switches the active
-- model and keeps per-branch overrides (mode, threshold, fast and strong
-- references) in branch-aware session state. Extension settings are
-- read-only for the extension and act as the defaults.
-- Automatic routing runs on the before_agent_start hook. Both the input and
-- before_agent_start events are emitted inside the agent run after the model
-- for the current turn was already resolved, so we.model.select inside the
-- hook switches the model for the NEXT turn, not for the running request.
-- Permissions: model true, session-state true.

---State key in branch-aware we.session.state.
---@type string
local STATE_KEY = "model-router"

---Command name registered with the host.
---@type string
local COMMAND_NAME = "router"

---Lifecycle hook used for automatic routing.
---@type string
local HOOK_NAME = "before_agent_start"

---Mode value: automatic routing is disabled.
---@type string
local MODE_OFF = "off"

---Mode value: pick fast or strong by the prompt length threshold.
---@type string
local MODE_AUTO = "auto"

---Mode value: always route to the fast model.
---@type string
local MODE_FAST = "fast"

---Mode value: always route to the strong model.
---@type string
local MODE_STRONG = "strong"

---Built-in prompt length threshold in characters.
---@type integer
local DEFAULT_THRESHOLD = 120

---Lower bound of the prompt length threshold.
---@type integer
local MIN_THRESHOLD = 1

---Upper bound of the prompt length threshold.
---@type integer
local MAX_THRESHOLD = 10000

---Overrides kept in memory when branch-aware session state is unavailable.
---@type table
local memory_overrides = {}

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

---Normalize a routing mode value (off, auto, fast or strong).
---@param raw unknown Candidate mode value.
---@return string Valid mode value or an empty string for invalid input.
local function normalize_mode(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local mode = string.lower(trim_text(raw))
  if mode == MODE_OFF or mode == MODE_AUTO or mode == MODE_FAST or mode == MODE_STRONG then
    return mode
  end
  return ""
end

---Normalize an integer prompt length threshold within 1..10000.
---@param raw unknown Candidate threshold value (integer number or text).
---@return integer|nil Threshold as a whole number, or nil for invalid input.
local function normalize_threshold(raw)
  local value = nil
  if type(raw) == "number" then
    value = raw
  elseif type(raw) == "string" then
    local text = trim_text(raw)
    if text ~= "" then
      value = tonumber(text)
    end
  end
  if value == nil or value ~= math.floor(value) then
    return nil
  end
  if value < MIN_THRESHOLD or value > MAX_THRESHOLD then
    return nil
  end
  return math.floor(value)
end

---Normalize a model reference: a trimmed non-empty string.
---@param raw unknown Candidate model reference.
---@return string Trimmed reference or an empty string.
local function normalize_ref(raw)
  if type(raw) ~= "string" then
    return ""
  end
  return trim_text(raw)
end

---Count UTF-8 characters in a text; invalid bytes count as one character each.
---@param text string Text to measure.
---@return integer Number of UTF-8 characters.
local function char_count(text)
  local _, count = string.gsub(text, "[^\128-\191]", "")
  return count
end

---Format the source label reported by we.settings.get.
---@param source string Source string ("user", "temporary", "default") or empty.
---@return string Label such as settings:user, or settings when the host is silent.
local function settings_source(source)
  if type(source) ~= "string" or source == "" then
    return "settings"
  end
  return "settings:" .. source
end

---Read one extension setting and its source; errors mean a missing value.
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

---Return the branch-aware session state API when the host provides it.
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

---Validate a raw overrides table from session state.
---@param raw unknown Candidate overrides value.
---@return table Overrides table with only valid present fields.
local function normalize_overrides(raw)
  local out = {}
  if type(raw) ~= "table" then
    return out
  end
  local mode = normalize_mode(raw.mode)
  if mode ~= "" then
    out.mode = mode
  end
  local threshold = normalize_threshold(raw.threshold)
  if threshold ~= nil then
    out.threshold = threshold
  end
  local fast = normalize_ref(raw.fast)
  if fast ~= "" then
    out.fast = fast
  end
  local strong = normalize_ref(raw.strong)
  if strong ~= "" then
    out.strong = strong
  end
  return out
end

---Load branch overrides; falls back to the in-memory copy when state is unavailable.
---@return table Normalized overrides for the current branch.
---@return string Source label: session or memory.
local function load_overrides()
  local api = session_state_api()
  if api ~= nil then
    local ok, value = pcall(api.get, STATE_KEY)
    if ok then
      if value == nil then
        return {}, "session"
      end
      if type(value) == "table" then
        return normalize_overrides(value), "session"
      end
    end
  end
  return normalize_overrides(memory_overrides), "memory"
end

---Persist branch overrides; keeps an in-memory copy when state is unavailable.
---@param overrides table Normalized overrides to store.
---@return boolean persisted True when the host session state accepted the value.
---@return string err Host error message or an empty string.
local function save_overrides(overrides)
  local snapshot = normalize_overrides(overrides)
  local api = session_state_api()
  if api == nil then
    memory_overrides = snapshot
    return false, ""
  end
  local ok, err = pcall(api.set, STATE_KEY, snapshot)
  if ok then
    memory_overrides = {}
    return true, ""
  end
  local message = tostring(err)
  if string.find(message, "unavailable", 1, true) then
    memory_overrides = snapshot
    return false, ""
  end
  return false, message
end

---Build the output suffix for overrides that could not be persisted.
---@param persisted boolean Result of save_overrides.
---@return string Note text or an empty string when persisted.
local function persistence_note(persisted)
  if persisted then
    return ""
  end
  return " (this process only: session state unavailable)"
end

---Effective routing mode and its source label.
---@param overrides table Branch overrides for the current session.
---@return string Mode value: off, auto, fast or strong.
---@return string Source label: session, settings or default.
local function effective_mode(overrides)
  if overrides.mode ~= nil then
    return overrides.mode, "session"
  end
  local raw, source = read_setting("mode")
  local mode = normalize_mode(raw)
  if mode == "" then
    return MODE_OFF, "default"
  end
  return mode, settings_source(source)
end

---Effective prompt length threshold and its source label.
---@param overrides table Branch overrides for the current session.
---@return integer Threshold in characters.
---@return string Source label: session, settings or default.
local function effective_threshold(overrides)
  if overrides.threshold ~= nil then
    return overrides.threshold, "session"
  end
  local raw, source = read_setting("threshold")
  local value = normalize_threshold(raw)
  if value == nil then
    return DEFAULT_THRESHOLD, "default"
  end
  return value, settings_source(source)
end

---Effective model reference for one role (fast or strong) and its source.
---@param overrides table Branch overrides for the current session.
---@param key string Role key: fast or strong.
---@return string Model reference or an empty string when not configured.
---@return string Source label: session, settings or an empty string when unset.
local function effective_ref(overrides, key)
  if overrides[key] ~= nil then
    return overrides[key], "session"
  end
  local raw, source = read_setting(key)
  local ref = normalize_ref(raw)
  if ref == "" then
    return "", ""
  end
  return ref, settings_source(source)
end

---Return the current model reference or an empty string when unavailable.
---@return string Current model reference or an empty string.
local function current_model()
  if type(we) ~= "table" or type(we.model) ~= "table"
      or type(we.model.current) ~= "function" then
    return ""
  end
  local ok, value = pcall(we.model.current)
  if not ok or type(value) ~= "string" then
    return ""
  end
  return trim_text(value)
end

---Return the configured model list or nil with an error text.
---@return table|nil Entries from we.model.list or nil on failure.
---@return string Error text or an empty string on success.
local function model_list()
  if type(we) ~= "table" or type(we.model) ~= "table"
      or type(we.model.list) ~= "function" then
    return nil, "model.list unavailable"
  end
  local ok, value = pcall(we.model.list)
  if not ok then
    return nil, tostring(value)
  end
  if type(value) ~= "table" then
    return nil, "model.list returned no rows"
  end
  return value, ""
end

---Select a model through we.model.select; failures raise a command error.
---@param ref string Non-empty model reference to select.
---@return boolean changed True when the host switched to another model.
local function select_model(ref)
  if type(we) ~= "table" or type(we.model) ~= "table"
      or type(we.model.select) ~= "function" then
    error("router: model.select unavailable")
  end
  if current_model() == ref then
    return false
  end
  local ok, err = pcall(we.model.select, ref)
  if not ok then
    error("router: cannot select " .. ref .. ": " .. tostring(err))
  end
  return true
end

---Format one model reference with its source label for status output.
---@param ref string Model reference or an empty string.
---@param source string Source label from effective_ref.
---@return string Formatted fragment such as ref (session) or (not set).
local function format_ref(ref, source)
  if ref == "" then
    return "(not set)"
  end
  return ref .. " (" .. source .. ")"
end

---Build the models section lines shared by status and /router list output.
---@param current string Current model reference or an empty string.
---@param indent string Prefix for every line ("" or "  ").
---@return string[] Output lines of the models section.
local function model_section(current, indent)
  local lines = {}
  local models, err = model_list()
  if models == nil then
    lines[#lines + 1] = indent .. "models: unavailable (" .. err .. ")"
    return lines
  end
  if #models == 0 then
    lines[#lines + 1] = indent .. "models: none configured"
    return lines
  end
  lines[#lines + 1] = string.format("%smodels (%d):", indent, #models)
  for index = 1, #models do
    local entry = models[index]
    if type(entry) == "table" then
      local ref = normalize_ref(entry.ref)
      if ref == "" then
        ref = "(unnamed)"
      end
      local tags = {}
      local provider = normalize_ref(entry.provider)
      if provider ~= "" then
        tags[#tags + 1] = "provider=" .. provider
      end
      local model = normalize_ref(entry.model)
      if model ~= "" then
        tags[#tags + 1] = "model=" .. model
      end
      if entry.default == true then
        tags[#tags + 1] = "[default]"
      end
      if current ~= "" and ref == current then
        tags[#tags + 1] = "[current]"
      end
      local line = indent .. "  " .. ref
      if #tags > 0 then
        line = line .. " " .. table.concat(tags, " ")
      end
      lines[#lines + 1] = line
    end
  end
  return lines
end

---Build the /router status output: settings, current model and model list.
---@return string Multi-line status text.
local function format_status()
  local overrides = load_overrides()
  local mode, mode_source = effective_mode(overrides)
  local threshold, threshold_source = effective_threshold(overrides)
  local fast, fast_source = effective_ref(overrides, "fast")
  local strong, strong_source = effective_ref(overrides, "strong")
  local current = current_model()
  local current_label = current
  if current_label == "" then
    current_label = "(none)"
  end
  local lines = {
    string.format("model-router: mode=%s (%s) threshold=%d (%s)",
      mode, mode_source, threshold, threshold_source),
    string.format("  fast=%s", format_ref(fast, fast_source)),
    string.format("  strong=%s", format_ref(strong, strong_source)),
    string.format("  current=%s", current_label),
  }
  local section = model_section(current, "  ")
  for index = 1, #section do
    lines[#lines + 1] = section[index]
  end
  return table.concat(lines, "\n")
end

---Select the model for the following turns: /router use <fast|strong|ref>.
---@param raw_target unknown Target token from the command arguments.
---@return string Command output text.
local function use_command(raw_target)
  local target = normalize_ref(raw_target)
  if target == "" then
    error("router: usage: /router use <fast|strong|ref>")
  end
  if target == "fast" or target == "strong" then
    local overrides = load_overrides()
    local ref = effective_ref(overrides, target)
    if ref == "" then
      error("router: " .. target .. " model is not set; use /router " .. target
        .. " <ref> or set the " .. target .. " setting")
    end
    target = ref
  end
  if select_model(target) then
    return "router: selected " .. target
  end
  return "router: already using " .. target
end

---Show or override the fast/strong reference: /router fast|strong [ref].
---@param key string Role key: fast or strong.
---@param raw unknown Optional model reference from the command arguments.
---@return string Command output text.
local function ref_command(key, raw)
  local overrides = load_overrides()
  if raw == nil then
    local ref, source = effective_ref(overrides, key)
    if ref == "" then
      return "router: " .. key .. " model is not set"
    end
    return string.format("router: %s=%s (%s)", key, ref, source)
  end
  local ref = normalize_ref(raw)
  if ref == "" then
    error("router: usage: /router " .. key .. " [ref]")
  end
  overrides[key] = ref
  local persisted, err = save_overrides(overrides)
  if err ~= "" then
    error("router: session state: " .. err)
  end
  return string.format("router: %s=%s%s", key, ref, persistence_note(persisted))
end

---Enable automatic routing: /router auto [threshold].
---@param raw unknown Optional threshold token from the command arguments.
---@return string Command output text.
local function auto_command(raw)
  local overrides = load_overrides()
  if raw ~= nil then
    local value = normalize_threshold(raw)
    if value == nil then
      error("router: threshold must be an integer within 1..10000")
    end
    overrides.threshold = value
  end
  overrides.mode = MODE_AUTO
  local persisted, err = save_overrides(overrides)
  if err ~= "" then
    error("router: session state: " .. err)
  end
  local threshold = effective_threshold(overrides)
  return string.format("router: mode=auto threshold=%d%s", threshold, persistence_note(persisted))
end

---Disable automatic routing for this branch: /router off.
---@return string Command output text.
local function off_command()
  local overrides = load_overrides()
  overrides.mode = MODE_OFF
  local persisted, err = save_overrides(overrides)
  if err ~= "" then
    error("router: session state: " .. err)
  end
  return "router: mode=off" .. persistence_note(persisted)
end

---Drop all branch overrides: /router reset.
---@return string Command output text.
local function reset_command()
  local persisted, err = save_overrides({})
  if err ~= "" then
    error("router: session state: " .. err)
  end
  return "router: session overrides cleared" .. persistence_note(persisted)
end

---Execute the /router command.
---@param args table|nil Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function router_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = string.lower(trim_text(tostring(argv[1] or "")))
  if action == "" or action == "status" then
    return format_status()
  end
  if action == "list" then
    return table.concat(model_section(current_model(), ""), "\n")
  end
  if action == "use" then
    return use_command(argv[2])
  end
  if action == "fast" or action == "strong" then
    return ref_command(action, argv[2])
  end
  if action == "auto" then
    return auto_command(argv[2])
  end
  if action == "off" then
    return off_command()
  end
  if action == "reset" then
    return reset_command()
  end
  error("router: unknown action; use /router [status|list|use <fast|strong|ref>"
    .. "|fast [ref]|strong [ref]|auto [threshold]|off|reset]")
end

---Pick the model for the next turn from the effective mode and threshold.
---The current turn already has its model resolved, so the selection applies to
---the next turn; failing or empty selections are ignored and never raise.
---@param payload table|nil Event payload with prompt, model and workdir.
local function route_turn(payload)
  local overrides = load_overrides()
  local mode = effective_mode(overrides)
  if mode == MODE_OFF then
    return
  end
  local prompt = ""
  if type(payload) == "table" and type(payload.prompt) == "string" then
    prompt = payload.prompt
  end
  local target = ""
  if mode == MODE_AUTO then
    local threshold = effective_threshold(overrides)
    if char_count(trim_text(prompt)) > threshold then
      target = effective_ref(overrides, "strong")
    else
      target = effective_ref(overrides, "fast")
    end
  elseif mode == MODE_FAST then
    target = effective_ref(overrides, "fast")
  elseif mode == MODE_STRONG then
    target = effective_ref(overrides, "strong")
  end
  if target == "" then
    return
  end
  if current_model() == target then
    return
  end
  if type(we) ~= "table" or type(we.model) ~= "table"
      or type(we.model.select) ~= "function" then
    return
  end
  pcall(we.model.select, target)
end

---Handle lifecycle hooks; only before_agent_start triggers automatic routing.
---@param name string Lifecycle hook name supplied by the host.
---@param payload table|nil Event payload; before_agent_start carries prompt and model.
function event(name, payload)
  if name ~= HOOK_NAME then
    return
  end
  route_turn(payload)
end

---Register the /router command and the before_agent_start hook.
---@return table Host bindings with commands and hooks.
function register()
  return {
    tools = {},
    commands = {{
      name = COMMAND_NAME,
      description = "Configure automatic model routing with /router",
      subcommands = {
        {name = "status", description = "Show routing status"},
        {name = "list", description = "List available models"},
        {name = "use", description = "Select a model: use <fast|strong|ref>"},
        {name = "fast", description = "Show or set the fast model"},
        {name = "strong", description = "Show or set the strong model"},
        {name = "auto", description = "Enable routing: auto [threshold]"},
        {name = "off", description = "Disable automatic routing"},
        {name = "reset", description = "Reset routing state"},
      },
    }},
    hooks = {HOOK_NAME},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:router).
---@param args table|nil Arguments supplied by the host.
---@return string Command output text.
function invoke(name, args)
  if name == "command:" .. COMMAND_NAME then
    return router_command(args)
  end
  return "router: unknown invocation " .. tostring(name)
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
