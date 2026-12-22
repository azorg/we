-- Two short beeps when the agent settles after finishing its work
-- (agent_settled hook; agent_end only ends a low-level run) and one short pip
-- when a subagent finishes (subagent_end hook).
-- Permissions: exec [paplay], secrets [HOME, XDG_RUNTIME_DIR, PULSE_SERVER].

---Resolve the fixture WAV path under $HOME/.we/ext/beep for one sound kind.
---@param kind string
---@return string
local function sound_path(kind)
  local name = "beep.wav"
  if kind == "subagent" then
    name = "pip.wav"
  end
  return we.secrets.get("HOME") .. "/.we/ext/beep/" .. name
end

---Return the PulseAudio server address for paplay --server.
---@return string
local function server_addr()
  local pulse = we.secrets.get("PULSE_SERVER")
  if pulse ~= "" then
    return pulse
  end
  -- we.exec.run sanitizes the environment, so pass the PulseAudio socket
  -- explicitly instead of relying on inherited XDG_RUNTIME_DIR.
  return "unix:" .. we.secrets.get("XDG_RUNTIME_DIR") .. "/pulse/native"
end

---Play one fixture sound through paplay.
---@param kind string
---@return table
local function play(kind)
  if kind == "subagent" then
    we.exec.run("paplay", {"--server=" .. server_addr(), "--client-name=we-beep", sound_path("subagent")})
    return {beeped = true, sound = "subagent"}
  end
  we.exec.run("paplay", {"--server=" .. server_addr(), "--client-name=we-beep", sound_path("completion")})
  return {beeped = true, sound = "completion"}
end

---Register the beep_test smoke tool and the notification hooks.
---@return table
function register()
  return {
    tools = {{
      name = "beep_test",
      description = "Play the completion beep now (smoke test)",
      schema = {type = "object", properties = {}},
    }},
    commands = {},
    hooks = {"agent_settled", "subagent_end"},
  }
end

---Dispatch tool/command invocations; beep_test plays the beep now.
---@param name string
---@param args table
---@return table
function invoke(name, args)
  if name == "beep_test" then
    if type(args) == "table" and args.sound == "subagent" then
      return play("subagent")
    end
    return play("completion")
  end
  return {}
end

---Handle lifecycle events; agent_settled plays the completion beep and
---subagent_end plays the short subagent pip.
---@param name string
---@param payload any
---@return nil
function event(name, payload)
  if name == "agent_settled" then
    play("completion")
  elseif name == "subagent_end" then
    play("subagent")
  end
end

---Release extension resources (none held).
---@return nil
function shutdown()
end
