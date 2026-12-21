-- Two short beeps when the agent settles after finishing its work
-- (agent_settled hook; agent_end only ends a low-level run).
-- Permissions: exec [paplay], secrets [HOME, XDG_RUNTIME_DIR, PULSE_SERVER].

---Resolve the fixture WAV path under $HOME/.we/ext/beep.
---@return string
local function sound_path()
  return we.secrets.get("HOME") .. "/.we/ext/beep/beep.wav"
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

---Play the completion beep through paplay.
---@return table
local function play()
  we.exec.run("paplay", {"--server=" .. server_addr(), "--client-name=we-beep", sound_path()})
  return {beeped = true}
end

---Register the beep_test smoke tool and the agent_settled hook.
---@return table
function register()
  return {
    tools = {{
      name = "beep_test",
      description = "Play the completion beep now (smoke test)",
      schema = {type = "object", properties = {}},
    }},
    commands = {},
    hooks = {"agent_settled"},
  }
end

---Dispatch tool/command invocations; beep_test plays the beep now.
---@param name string
---@param args table
---@return table
function invoke(name, args)
  if name == "beep_test" then
    return play()
  end
  return {}
end

---Handle lifecycle events; agent_settled plays the completion beep.
---@param name string
---@param payload any
---@return nil
function event(name, payload)
  if name == "agent_settled" then
    play()
  end
end

---Release extension resources (none held).
---@return nil
function shutdown()
end
