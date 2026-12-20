-- Two short beeps when the agent finishes (agent_end hook).
-- Permissions: exec [paplay], secrets [HOME, XDG_RUNTIME_DIR, PULSE_SERVER].

local function sound_path()
  return we.secrets.get("HOME") .. "/.we/ext/beep/beep.wav"
end

local function server_addr()
  local pulse = we.secrets.get("PULSE_SERVER")
  if pulse ~= "" then
    return pulse
  end
  -- we.exec.run sanitizes the environment, so pass the PulseAudio socket
  -- explicitly instead of relying on inherited XDG_RUNTIME_DIR.
  return "unix:" .. we.secrets.get("XDG_RUNTIME_DIR") .. "/pulse/native"
end

local function play()
  we.exec.run("paplay", {"--server=" .. server_addr(), "--client-name=we-beep", sound_path()})
  return {beeped = true}
end

function register()
  return {
    tools = {{
      name = "beep_test",
      description = "Play the completion beep now (smoke test)",
      schema = {type = "object", properties = {}},
    }},
    commands = {},
    hooks = {"agent_end"},
  }
end

function invoke(name, args)
  if name == "beep_test" then
    return play()
  end
  return {}
end

function event(name, payload)
  if name == "agent_end" then
    play()
  end
end

function shutdown()
end
