-- File: "main.lua"

-- Lua API conformance probe: the Go integration test calls the tool and
-- checks every documented capability against the host contract.

---Captured lifecycle event names in arrival order.
---@type string[]
local event_names = {}

---Total tokens reported by the latest usage event.
---@type integer
local usage_total = 0

---Conformance probe registration descriptor.
---@class ConformanceRegistration
---@field tools table[] Registered tools.
---@field commands table[] Registered commands.
---@field hooks string[] Lifecycle hooks.

---Trim leading and trailing ASCII whitespace from a string.
---@param raw unknown Value to trim.
---@return string Trimmed text or an empty string.
local function trim_text(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local text = string.gsub(raw, "^%s+", "")
  text = string.gsub(text, "%s+$", "")
  return text
end

---Format a sorted list of strings for a compact assertion value.
---@param items unknown List returned by a host capability.
---@return string Comma-separated values.
local function join_list(items)
  if type(items) ~= "table" then
    return ""
  end
  local out = {}
  for index = 1, #items do
    out[index] = tostring(items[index])
  end
  return table.concat(out, ",")
end

---Record one event name and remember usage totals from the payload.
---@param name string Event name.
---@param payload table|nil Event payload.
local function record_event(name, payload)
  event_names[#event_names + 1] = tostring(name)
  if name == "usage" and type(payload) == "table" then
    local usage = payload.usage
    if type(usage) == "table" and type(usage.total_tokens) == "number" then
      usage_total = usage.total_tokens
    end
  end
end

---Run the conformance probe against the active host.
---@param args table|nil Probe arguments: url, model_ref, run_exec.
---@return table Observed capability results.
local function run_probe(args)
  if type(args) ~= "table" then
    args = {}
  end
  local out = {}
  out.session_id = ctx.session_id
  out.workdir = ctx.workdir

  -- Per-extension storage, namespaces and deletion.
  we.storage.set("a:k", "1")
  we.storage.set("a:b", "2")
  local namespace = we.storage.namespace("a")
  namespace.set("c", "3")
  out.storage_list = join_list(namespace.list())
  out.storage_prefixed = join_list(we.storage.list("a:"))
  out.storage_deleted = we.storage.delete("a:b")

  -- Branch-aware session state.
  we.session.state.set("plan", {step = 1})
  local plan = we.session.state.get("plan")
  out.session_step = type(plan) == "table" and plan.step or nil
  out.session_deleted = we.session.state.delete("plan")

  -- Workspace filesystem helpers.
  local initial = we.fs.read("input.txt")
  we.fs.write("output.txt", initial .. "!")
  out.fs_initial = initial
  out.fs_list = join_list(we.fs.list("."))

  -- Extension settings (installed extension with settings-write).
  out.setting_before = we.settings.get("mode")
  out.setting_written = we.settings.set("mode", "strict")
  out.setting_after = we.settings.get("mode")

  -- Isolated SQLite database handle.
  local db = we.db.open("conformance")
  db:exec("CREATE TABLE IF NOT EXISTS t(v INTEGER)")
  db:exec("DELETE FROM t")
  db:exec("INSERT INTO t(v) VALUES (?)", {42})
  local rows = db:query("SELECT v FROM t", {}, 10)
  out.db_value = type(rows) == "table" and rows[1] and rows[1].v or nil
  db:close()
  out.db_list = join_list(we.db.list())

  -- UI bridge calls (the TUI test supplies a fake UI).
  we.ui.notify("conformance")
  we.ui.setHeader("conformance")
  we.ui.clearWidget("below")

  -- Structured logger: the embedded redactor masks the synthetic token.
  we.logger.info("conformance-log sk-ant-abcdefghijklmnop1234567890", {stage = "probe"})

  -- Explicit secret lookup and host configuration read.
  out.secret = we.secrets.get("CONFORMANCE_SECRET")
  out.theme = tostring(we.config.get("theme"))

  -- Network request to a statically allowed loopback host.
  local target = trim_text(args.url)
  if target ~= "" then
    local response = we.net.request("GET", target)
    out.net_status = response.status
    out.net_body = response.body
  end

  -- Process capture with explicit exec permission.
  if args.run_exec == true then
    local result = we.exec.capture("conformance-probe", {"ok"})
    out.exec_code = result.exit_code
    out.exec_stdout = trim_text(result.stdout)
  end

  -- Model metadata and interactive selection bridge.
  local model_ref = trim_text(args.model_ref)
  if model_ref ~= "" then
    out.model_count = #we.model.list()
    out.model_before = we.model.current()
    out.model_selected = we.model.select(model_ref)
    out.model_after = we.model.current()
  end

  out.event_count = #event_names
  out.event_names = table.concat(event_names, ",")
  out.usage_total = usage_total
  return out
end

---Register the conformance tool, command and lifecycle hooks.
---@return ConformanceRegistration Host registration descriptor.
function register()
  return {
    tools = {{
      name = "conformance_probe",
      description = "Run the Lua API conformance probe",
    }},
    commands = {{
      name = "conformance",
      description = "Run the Lua API conformance probe",
    }},
    hooks = {"session_start", "usage", "agent_settled"},
  }
end

---Dispatch tool and command invocations from the host.
---@param name string Tool name or command:<name>.
---@param args table|nil Probe arguments.
---@return table Probe results.
function invoke(name, args)
  if name == "conformance_probe" or name == "command:conformance" then
    return run_probe(args)
  end
  return {error = "conformance: unknown invocation " .. tostring(name)}
end

---Record lifecycle events for conformance assertions.
---@param name string Event name.
---@param payload table|nil Event payload.
function event(name, payload)
  record_event(name, payload)
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
