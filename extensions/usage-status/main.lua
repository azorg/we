-- File: "main.lua"

-- Usage status widget extension: subscribes to the usage event emitted after
-- every provider response and renders cumulative run tokens, cost and energy
-- in a compact TUI widget. Aggregates live only in Lua memory; the extension
-- reads its settings through we.settings.get (no settings-write) and calls
-- the optional UI bridge (we.ui.setWidget/clearWidget). Without a UI bridge
-- the widget calls are skipped silently. No storage, filesystem, network,
-- process, model or secret access is requested.

---Command name registered with the host.
---@type string
local COMMAND_NAME = "usage"

---Maximum number of widget lines.
---@type integer
local MAX_WIDGET_LINES = 4

---Maximum number of characters in one widget line.
---@type integer
local MAX_LINE_CHARS = 80

---Default settings used when we.settings is unavailable or returns invalid data.
---@type table<string, string|boolean>
local DEFAULTS = {
  position = "above",
  show_cost = true,
  show_tokens = true,
  show_energy = false,
}

---Latched aggregate of the most recent cumulative usage event.
---@class UsageAggregate
---@field session_id string Session id from the event, sanitized and bounded.
---@field model string Model reference from the event, sanitized and bounded.
---@field input_tokens number Cumulative input tokens (finite, non-negative).
---@field output_tokens number Cumulative output tokens (finite, non-negative).
---@field total_tokens number Cumulative total tokens (finite, non-negative).
---@field request_bytes number Cumulative request bytes (finite, non-negative).
---@field response_bytes number Cumulative response bytes (finite, non-negative).
---@field duration_ms number Cumulative duration in milliseconds.
---@field energy_kwh number Cumulative energy in kWh (finite, non-negative).
---@field cost number Cumulative cost (finite, non-negative).
---@field cost_known boolean True when the provider reported a known cost.
---@field currency string Sanitized upper-case currency code (at least "USD").

---Usage command registration descriptor.
---@class UsageCommand
---@field name string Slash command name without the slash.
---@field description string Short command description shown in help.

---Host bindings returned by register().
---@class UsageRegistration
---@field commands UsageCommand[] Registered commands.
---@field hooks string[] Lifecycle hook names that call event().

---Normalized effective settings with per-key sources.
---@class UsageSettings
---@field position string Widget position ("above" or "below").
---@field show_cost boolean True to render the cost line.
---@field show_tokens boolean True to render the token line.
---@field show_energy boolean True to render the energy line.
---@field sources table<string, string> Setting source labels by key.

---Aggregate of the latest usage event, or nil before the first event.
---@type UsageAggregate|nil
local aggregate = nil

---True once at least one valid usage payload has been recorded.
---@type boolean
local has_data = false

---Runtime widget switch; true by default and reset on session shutdown.
---@type boolean
local enabled = true

---Host clock value of the last usage event in Unix milliseconds.
---@type integer
local last_update_ms = 0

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

---Return a finite number or nil; NaN and infinite values are rejected.
---@param raw unknown Candidate number value.
---@return number|nil Finite number or nil for non-numbers, NaN and Inf.
local function finite_number(raw)
  if type(raw) ~= "number" then
    return nil
  end
  if raw ~= raw then
    return nil
  end
  if raw > 1e308 or raw < -1e308 then
    return nil
  end
  return raw
end

---Coerce a value to a finite non-negative number; invalid values become 0.
---@param raw unknown Candidate numeric value.
---@return number Finite non-negative number.
local function nonneg_number(raw)
  local n = finite_number(raw)
  if n == nil or n < 0 then
    return 0
  end
  return n
end

---Format a count compactly with k/M suffixes (1.2k, 12k, 1.5M).
---Negative, NaN and infinite input is rendered as 0.
---@param raw unknown Numeric count to format.
---@return string Compact decimal text.
local function format_compact(raw)
  local n = nonneg_number(raw)
  if n >= 1000000 then
    local v = n / 1000000
    if v < 10 then
      local text = string.format("%.1f", v)
      text = string.gsub(text, "%.0$", "")
      return text .. "M"
    end
    return string.format("%.0f", math.floor(v + 0.5)) .. "M"
  end
  if n >= 1000 then
    local v = n / 1000
    if v < 10 then
      local text = string.format("%.1f", v)
      text = string.gsub(text, "%.0$", "")
      return text .. "k"
    end
    return string.format("%.0f", math.floor(v + 0.5)) .. "k"
  end
  return string.format("%.0f", math.floor(n + 0.5))
end

---Format energy in kWh with up to six decimals and trimmed trailing zeros.
---Negative, NaN and infinite input is rendered as 0.
---@param raw unknown Numeric energy value in kWh.
---@return string Decimal energy text without trailing zeros.
local function format_energy(raw)
  local n = nonneg_number(raw)
  local text = string.format("%.6f", n)
  text = string.gsub(text, "0+$", "")
  text = string.gsub(text, "%.$", "")
  if text == "" then
    return "0"
  end
  return text
end

---Format the cost value of one aggregate as money text or "n/a".
---@param agg UsageAggregate Aggregate to format.
---@return string Cost text such as "$0.0042 (USD)" or "n/a".
local function format_cost_text(agg)
  if not agg.cost_known then
    return "n/a"
  end
  local cost = nonneg_number(agg.cost)
  local currency = agg.currency
  if currency == "" then
    currency = "USD"
  end
  if currency == "USD" then
    return string.format("$%.4f (USD)", cost)
  end
  return string.format("%.4f (%s)", cost, currency)
end

---Sanitize one widget line: drop control characters and bound its width.
---@param raw string Candidate line text.
---@return string Printable single-line text of at most 80 characters.
local function sanitize_line(raw)
  local text = tostring(raw)
  text = string.gsub(text, "%c", " ")
  text = string.gsub(text, "%s+", " ")
  text = trim_text(text)
  if #text > MAX_LINE_CHARS then
    text = string.sub(text, 1, MAX_LINE_CHARS)
  end
  return text
end

---Sanitize a short identifier (session id or model ref) for status output.
---@param raw unknown Candidate identifier.
---@param limit integer Maximum number of characters kept.
---@return string Printable bounded identifier or an empty string.
local function sanitize_label(raw, limit)
  if type(raw) ~= "string" then
    return ""
  end
  local text = string.gsub(raw, "%c", "")
  text = trim_text(text)
  if #text > limit then
    text = string.sub(text, 1, limit)
  end
  return text
end

---Normalize a currency code to upper-case ASCII letters/digits, max 8 chars.
---Missing or empty values default to "USD".
---@param raw unknown Candidate currency code.
---@return string Sanitized currency code.
local function sanitize_currency(raw)
  if type(raw) ~= "string" then
    return "USD"
  end
  local text = string.upper(trim_text(raw))
  text = string.gsub(text, "[^A-Z0-9]", "")
  if #text > 8 then
    text = string.sub(text, 1, 8)
  end
  if text == "" then
    return "USD"
  end
  return text
end

---Read one extension setting and its source through we.settings.get.
---Returns nil and an empty string when settings are unavailable or error.
---@param key string Setting key declared in the manifest config schema.
---@return unknown Effective setting value or nil.
---@return string Source label reported by the host or an empty string.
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

---Normalize a host setting source to a non-empty label.
---@param source unknown Source string reported by we.settings.get.
---@return string Source label or "default".
local function normalize_source(source)
  if type(source) ~= "string" then
    return "default"
  end
  local text = trim_text(source)
  if text == "" then
    return "default"
  end
  return text
end

---Resolve effective settings and their sources using safe defaults.
---@return UsageSettings Normalized settings and source labels.
local function effective_settings()
  local out = {sources = {}}

  local position_raw, position_source = read_setting("position")
  local position = nil
  if type(position_raw) == "string" then
    local candidate = string.lower(trim_text(position_raw))
    if candidate == "above" or candidate == "below" then
      position = candidate
    end
  end
  if position ~= nil then
    out.position = position
    out.sources.position = normalize_source(position_source)
  else
    out.position = DEFAULTS.position
    out.sources.position = "default"
  end

  local cost_raw, cost_source = read_setting("show_cost")
  if type(cost_raw) == "boolean" then
    out.show_cost = cost_raw
    out.sources.show_cost = normalize_source(cost_source)
  else
    out.show_cost = DEFAULTS.show_cost
    out.sources.show_cost = "default"
  end

  local tokens_raw, tokens_source = read_setting("show_tokens")
  if type(tokens_raw) == "boolean" then
    out.show_tokens = tokens_raw
    out.sources.show_tokens = normalize_source(tokens_source)
  else
    out.show_tokens = DEFAULTS.show_tokens
    out.sources.show_tokens = "default"
  end

  local energy_raw, energy_source = read_setting("show_energy")
  if type(energy_raw) == "boolean" then
    out.show_energy = energy_raw
    out.sources.show_energy = normalize_source(energy_source)
  else
    out.show_energy = DEFAULTS.show_energy
    out.sources.show_energy = "default"
  end

  return out
end

---Read the optional host clock in Unix milliseconds; 0 when unavailable.
---@return integer Unix time in milliseconds, or 0.
local function now_ms()
  if type(we) ~= "table" or type(we.time) ~= "table"
      or type(we.time.unix_ms) ~= "function" then
    return 0
  end
  local ok, value = pcall(we.time.unix_ms)
  if not ok then
    return 0
  end
  local n = finite_number(value)
  if n == nil or n < 0 then
    return 0
  end
  return math.floor(n)
end

---Clear the in-memory aggregate and timestamp.
local function reset_aggregate()
  aggregate = nil
  has_data = false
  last_update_ms = 0
end

---Sanitize one usage event payload and replace the in-memory aggregate.
---Unknown or broken fields become 0, empty strings or false.
---@param payload table Usage event payload with session_id and model.
---@param usage table Usage map with cumulative numeric fields.
local function update_aggregate(payload, usage)
  local input = nonneg_number(usage.input_tokens)
  local output = nonneg_number(usage.output_tokens)
  local total = nonneg_number(usage.total_tokens)
  if total == 0 and (input > 0 or output > 0) then
    total = input + output
  end
  aggregate = {
    session_id = sanitize_label(payload.session_id, 64),
    model = sanitize_label(payload.model, 64),
    input_tokens = input,
    output_tokens = output,
    total_tokens = total,
    request_bytes = nonneg_number(usage.request_bytes),
    response_bytes = nonneg_number(usage.response_bytes),
    duration_ms = nonneg_number(usage.duration_ms),
    energy_kwh = nonneg_number(usage.energy_kwh),
    cost = nonneg_number(usage.cost),
    cost_known = usage.cost_known == true,
    currency = sanitize_currency(usage.currency),
  }
  has_data = true
  last_update_ms = now_ms()
end

---Return the optional UI bridge table or nil when it is not available.
---@return table|nil we.ui table with at least one widget function, or nil.
local function ui_api()
  if type(we) ~= "table" or type(we.ui) ~= "table" then
    return nil
  end
  return we.ui
end

---Clear the widget at a position; silently skip when UI is unavailable.
---@param position string|nil Widget position; nil reads the effective setting.
local function clear_widget(position)
  local ui = ui_api()
  if ui == nil then
    return
  end
  if type(position) ~= "string" then
    position = effective_settings().position
  end
  if type(ui.clearWidget) == "function" then
    pcall(ui.clearWidget, position)
  elseif type(ui.setWidget) == "function" then
    pcall(ui.setWidget, position, "")
  end
end

---Build the widget lines for one aggregate and the effective settings.
---@param settings UsageSettings Effective settings.
---@param agg UsageAggregate Aggregate to render.
---@return string[] Sanitized lines, at most four.
local function widget_lines(settings, agg)
  local lines = {}
  if settings.show_tokens then
    lines[#lines + 1] = sanitize_line(string.format(
      "Usage: %s in / %s out",
      format_compact(agg.input_tokens), format_compact(agg.output_tokens)))
  end
  if settings.show_cost then
    lines[#lines + 1] = sanitize_line("Cost: " .. format_cost_text(agg))
  end
  if settings.show_energy then
    lines[#lines + 1] = sanitize_line(string.format(
      "Energy: %s kWh", format_energy(agg.energy_kwh)))
  end
  while #lines > MAX_WIDGET_LINES do
    table.remove(lines)
  end
  return lines
end

---Render the widget from the aggregate; silently skip when UI is unavailable.
local function update_widget()
  if not has_data or aggregate == nil then
    return
  end
  local ui = ui_api()
  if ui == nil then
    return
  end
  local settings = effective_settings()
  local lines = widget_lines(settings, aggregate)
  if #lines == 0 then
    clear_widget(settings.position)
    return
  end
  if type(ui.setWidget) ~= "function" then
    return
  end
  pcall(ui.setWidget, settings.position, table.concat(lines, "\n"))
end

---Build the /usage status report with aggregate, settings and sources.
---@return string Multi-line status text.
local function usage_status()
  local settings = effective_settings()
  local lines = {}
  lines[#lines + 1] = "usage-status: " .. (enabled and "on" or "off")
  if has_data and aggregate ~= nil then
    lines[#lines + 1] = string.format(
      "  usage: %s in / %s out (total %s), cost=%s, energy=%s kWh",
      format_compact(aggregate.input_tokens),
      format_compact(aggregate.output_tokens),
      format_compact(aggregate.total_tokens),
      format_cost_text(aggregate),
      format_energy(aggregate.energy_kwh))
    local session_id = aggregate.session_id
    if session_id == "" then
      session_id = "-"
    end
    local model = aggregate.model
    if model == "" then
      model = "-"
    end
    lines[#lines + 1] = string.format(
      "  session=%s model=%s updated_ms=%d", session_id, model, last_update_ms)
  else
    lines[#lines + 1] = "  usage: no data"
  end
  lines[#lines + 1] = "  settings:"
  lines[#lines + 1] = string.format(
    "    position=%s (source=%s)", settings.position, settings.sources.position)
  lines[#lines + 1] = string.format(
    "    show_cost=%s (source=%s)", tostring(settings.show_cost), settings.sources.show_cost)
  lines[#lines + 1] = string.format(
    "    show_tokens=%s (source=%s)", tostring(settings.show_tokens), settings.sources.show_tokens)
  lines[#lines + 1] = string.format(
    "    show_energy=%s (source=%s)", tostring(settings.show_energy), settings.sources.show_energy)
  return table.concat(lines, "\n")
end

---Execute one /usage command invocation.
---@param args table|nil Command payload with an args array.
---@return string Command output shown to the user.
local function usage_command(args)
  local argv = nil
  if type(args) == "table" then
    argv = args.args
  end
  local action = "status"
  if type(argv) == "table" and argv[1] ~= nil then
    action = string.lower(trim_text(tostring(argv[1])))
  end
  if action == "" then
    action = "status"
  end
  if action == "status" then
    return usage_status()
  end
  if action == "reset" then
    reset_aggregate()
    clear_widget()
    return "usage-status: reset"
  end
  if action == "off" then
    if enabled then
      enabled = false
      clear_widget()
    end
    return "usage-status: off"
  end
  if action == "on" then
    if not enabled then
      enabled = true
      if has_data then
        update_widget()
      end
    end
    return "usage-status: on"
  end
  error("usage: usage: /usage [status|reset|on|off]")
end

---Record one usage event and refresh the widget when the switch is on.
---Malformed payloads are ignored; UI calls are made only by update_widget.
---@param payload unknown Usage event payload.
local function handle_usage(payload)
  if not enabled then
    return
  end
  if type(payload) ~= "table" or type(payload.usage) ~= "table" then
    return
  end
  update_aggregate(payload, payload.usage)
  update_widget()
end

---Register the /usage command and lifecycle hooks.
---@return UsageRegistration Host bindings for the command and hooks.
function register()
  return {
    commands = {{
      name = COMMAND_NAME,
      description = "Show, reset or toggle the usage status widget: /usage [status|reset|on|off]",
    }},
    hooks = {"usage", "session_shutdown"},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:usage).
---@param args table|nil Arguments supplied by the host.
---@return string Command output or an unknown-invocation message.
function invoke(name, args)
  if name == "command:usage" then
    return usage_command(args)
  end
  return "usage-status: unknown invocation " .. tostring(name)
end

---Handle lifecycle events: usage updates the widget; session_shutdown resets.
---@param name string Lifecycle hook name.
---@param payload unknown Event payload; usage carries session_id, model, usage.
function event(name, payload)
  if name == "usage" then
    handle_usage(payload)
    return
  end
  if name == "session_shutdown" then
    reset_aggregate()
    enabled = true
    clear_widget()
  end
end

---Release extension resources: reset in-memory state without UI calls.
function shutdown()
  reset_aggregate()
  enabled = true
end

-- EOF: "main.lua"
