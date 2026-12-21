-- Two short beeps when the agent finishes (agent_end hook).
-- Permissions: exec [paplay], secrets [HOME, XDG_RUNTIME_DIR, PULSE_SERVER],
-- storage true.
-- Tunable constants live in ~/.we/ext-state/beep.json (we.storage); the
-- defaults below seed that file on the first run and remain its fallback.

local DEFAULTS = {
  -- PulseAudio linear volume: 0 = silent, 65536 = 100%.
  volume = 65536,
  -- Client name shown by PulseAudio tools.
  client_name = "we-beep",
  -- Runtime directory used when XDG_RUNTIME_DIR is not exported.
  fallback_runtime_dir = "/run/user/1000",
  -- Sound file path relative to HOME.
  sound_relpath = ".we/ext/beep/beep.wav",
}

local function read_param(name)
  local ok, value = pcall(we.storage.get, name)
  if ok and value ~= nil then
    return value
  end
  return DEFAULTS[name]
end

local function seed_params()
  for name, value in pairs(DEFAULTS) do
    local ok, current = pcall(we.storage.get, name)
    if ok and current == nil then
      pcall(we.storage.set, name, value)
    end
  end
end

local function sound_path()
  return we.secrets.get("HOME") .. "/" .. tostring(read_param("sound_relpath"))
end

local function server_addr()
  local pulse = we.secrets.get("PULSE_SERVER")
  if pulse ~= "" then
    return pulse
  end
  -- we.exec.run sanitizes the environment, so pass the PulseAudio socket
  -- explicitly instead of relying on inherited XDG_RUNTIME_DIR.
  local runtime = we.secrets.get("XDG_RUNTIME_DIR")
  if runtime == "" then
    runtime = tostring(read_param("fallback_runtime_dir"))
  end
  return "unix:" .. runtime .. "/pulse/native"
end

local function volume_arg()
  local volume = tonumber(read_param("volume")) or DEFAULTS.volume
  volume = math.floor(volume)
  if volume < 0 then
    volume = 0
  elseif volume > 65536 then
    volume = 65536
  end
  return "--volume=" .. tostring(volume)
end

local function play()
  we.exec.run("paplay", {
    "--server=" .. server_addr(),
    "--client-name=" .. tostring(read_param("client_name")),
    volume_arg(),
    sound_path(),
  })
  return {beeped = true}
end

function register()
  seed_params()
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
