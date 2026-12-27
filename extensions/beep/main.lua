-- File: "main.lua"

-- Completion and subagent notification beeps: two short tones when the agent
-- settles after finishing its work (agent_settled hook; agent_end only ends a
-- low-level run) and one short tone when a subagent finishes (subagent_end
-- hook).
-- Permissions: exec [paplay], secrets [XDG_RUNTIME_DIR, PULSE_SERVER],
-- fs read/write [/run/user], storage true.
-- beep.wav/pip.wav are not committed: the extension generates them on first
-- use in the user runtime directory (see runtime_dir/sound_path below).

---Tunable extension parameters stored in ~/.we/ext-state/beep.json.
---@class BeepParams
---@field volume integer PulseAudio linear volume, 0 (silent) .. 65536 (100%)
---@field client_name string PulseAudio client name passed as --client-name
---@field fallback_runtime_dir string Runtime dir when XDG_RUNTIME_DIR is empty
---@field sound_relpath string Generated completion WAV path relative to the runtime dir
---@field pip_relpath string Generated subagent pip WAV path relative to the runtime dir

---BeepSchema describes the smoke tool input.
---@class BeepSchema
---@field type string JSON object type.
---@field properties table<string, unknown> Property schemas by name; none advertised.

---BeepTool describes the manual playback tool.
---@class BeepTool
---@field name string Host invocation name.
---@field description string Tool usage shown to the caller.
---@field schema BeepSchema Input schema.

---BeepRegistration lists the extension's host bindings.
---@class BeepRegistration
---@field tools BeepTool[] Manual smoke tool.
---@field commands string[] Empty list; no commands are registered.
---@field hooks string[] Lifecycle event names that trigger playback.

---BeepRequest selects the smoke test sound.
---@class BeepRequest
---@field sound? string Use subagent for a pip; otherwise play the completion beep.

---BeepResult reports playback; unknown tools return an empty object.
---@class BeepResult
---@field beeped? boolean True when the player call returned.
---@field sound? string Selected sound kind when playback was requested.

---Default parameters seeded into we.storage on the first run.
---@type BeepParams
local DEFAULTS = {
  -- PulseAudio linear volume: 0 = silent, 65536 = 100%.
  volume = 65536,
  -- Client name shown by PulseAudio tools.
  client_name = "we-beep",
  -- Runtime directory used when XDG_RUNTIME_DIR is not exported.
  fallback_runtime_dir = "/run/user/1000",
  -- Generated completion sound file path relative to the runtime directory.
  sound_relpath = "beep.wav",
  -- Generated subagent pip file path relative to the runtime directory.
  pip_relpath = "pip.wav",
}

---WAV sample rate in hertz.
---@type integer
local SAMPLE_RATE = 44100

---Peak amplitude in signed 16-bit PCM units.
---@type integer
local TONE_AMP = 12000

---Completion tone frequency in hertz, also used by the old subagent pip.
---@type integer
local COMPLETION_HZ = 880

---Subagent pip frequency in hertz.
---@type integer
local PIP_HZ = 1320

---Duration of each tone in seconds.
---@type number
local TONE_SECONDS = 0.16

---Silence between completion tones in seconds.
---@type number
local GAP_SECONDS = 0.18

---Fade duration at each tone edge in seconds.
---@type number
local FADE_SECONDS = 0.005

---ensure_sound caches WAV paths by sound kind until the Lua VM is discarded.
---@type table<string, string>
local sound_cached = {}

---Read one parameter from extension storage, falling back to DEFAULTS.
---@param name string Parameter key in BeepParams.
---@return string|number|boolean Stored scalar or default on a missing key or read error.
local function read_param(name)
  local ok, value = pcall(we.storage.get, name)
  if ok and value ~= nil then
    return value
  end
  return DEFAULTS[name]
end

---Seed missing storage keys with DEFAULTS (creates beep.json on first run).
---Storage errors are ignored so built-in defaults remain usable.
local function seed_params()
  for name, value in pairs(DEFAULTS) do
    local ok, current = pcall(we.storage.get, name)
    if ok and current == nil and
        (name ~= "volume" or not we.settings or select(2, we.settings.get("volume")) == "temporary") then
      pcall(we.storage.set, name, value)
    end
  end
end

---Return the user runtime directory (XDG_RUNTIME_DIR or fallback).
---@return string Runtime directory used for audio and socket paths.
local function runtime_dir()
  local runtime = we.secrets.get("XDG_RUNTIME_DIR")
  if runtime == nil or runtime == "" then
    runtime = tostring(read_param("fallback_runtime_dir"))
  end
  return runtime
end

---Resolve a generated WAV path from a path parameter name.
---@param param string Storage key for the relative WAV filename.
---@return string WAV path under the runtime directory.
local function sound_path(param)
  return runtime_dir() .. "/" .. tostring(read_param(param))
end

---Return the PulseAudio server address for paplay --server.
---@return string Explicit server address or local socket URI.
local function server_addr()
  local pulse = we.secrets.get("PULSE_SERVER")
  if pulse ~= "" then
    return pulse
  end
  -- we.exec.run sanitizes the environment, so pass the PulseAudio socket
  -- explicitly instead of relying on inherited XDG_RUNTIME_DIR.
  return "unix:" .. runtime_dir() .. "/pulse/native"
end

---Format an unsigned 16-bit little-endian integer as two bytes.
---@param n integer Unsigned 16-bit value.
---@return string Encoded little-endian bytes.
local function u16(n)
  return string.char(n % 256, math.floor(n / 256) % 256)
end

---Format an unsigned 32-bit little-endian integer as four bytes.
---@param n integer Unsigned 32-bit value.
---@return string Encoded little-endian bytes.
local function u32(n)
  return u16(n % 65536) .. u16(math.floor(n / 65536))
end

---Generate one faded tone as 16-bit PCM bytes.
---@param seconds number Tone duration in seconds.
---@param hz integer Tone frequency in hertz.
---@return string Mono PCM samples with fade-in and fade-out.
local function tone(seconds, hz)
  local n, fade = math.floor(SAMPLE_RATE * seconds), math.floor(SAMPLE_RATE * FADE_SECONDS)
  local chunks = {}
  for k = 0, n - 1 do
    local env = math.min(1, k / fade, (n - k) / fade)
    local s = math.modf(TONE_AMP * env * math.sin(2 * math.pi * hz * k / SAMPLE_RATE))
    if s < 0 then
      s = s + 65536
    end
    chunks[#chunks + 1] = string.char(s % 256, math.floor(s / 256))
  end
  return table.concat(chunks)
end

---Wrap PCM frames into a complete 44.1 kHz mono 16-bit WAV file.
---@param frames string Little-endian mono PCM samples.
---@return string WAV header followed by the supplied frames.
local function wav_file(frames)
  local data_size = #frames
  return "RIFF" .. u32(36 + data_size) .. "WAVEfmt " .. u32(16)
    .. u16(1) .. u16(1) .. u32(SAMPLE_RATE) .. u32(SAMPLE_RATE * 2) .. u16(2) .. u16(16)
    .. "data" .. u32(data_size) .. frames
end

---Build the completion WAV file: two tones with a gap.
---@return string Complete completion WAV bytes.
local function wav_bytes()
  local frames = tone(TONE_SECONDS, COMPLETION_HZ)
  return wav_file(frames .. string.rep("\000", math.floor(SAMPLE_RATE * GAP_SECONDS) * 2) .. frames)
end

---Build the subagent pip WAV file: one short higher-pitched tone.
---@return string Complete subagent WAV bytes.
local function pip_bytes()
  return wav_file(tone(TONE_SECONDS, PIP_HZ))
end

---Ensure a generated WAV exists in the runtime dir, creating it on first use.
---Regenerate unreadable or short files and upgrade the old generated pip.
---@param kind string Sound kind used as the cache key.
---@param param string Storage key for the relative WAV filename.
---@param generator fun():string Function producing complete WAV bytes.
---@return string Cached or newly prepared WAV path.
local function ensure_sound(kind, param, generator)
  if sound_cached[kind] ~= nil then
    return sound_cached[kind]
  end
  local path = sound_path(param)
  local ok, existing = pcall(we.fs.read, path)
  -- Match the exact old generated WAV so custom recordings are left alone.
  if not ok or #existing < 44
      or (kind == "subagent" and existing == wav_file(tone(TONE_SECONDS, COMPLETION_HZ))) then
    local written, err = pcall(we.fs.write, path, generator())
    if not written then
      error("beep: cannot create " .. path .. ": " .. tostring(err))
    end
  end
  sound_cached[kind] = path
  return path
end

---Format the paplay --volume argument, clamped to 0..65536.
---@return string Player option with an integer linear volume.
local function volume_arg()
  local volume, source
  if we.settings then
    volume, source = we.settings.get("volume")
  end
  if volume == nil or source == "temporary" then
    volume = tonumber(read_param("volume")) or DEFAULTS.volume
  end
  volume = math.floor(volume)
  if volume < 0 then
    volume = 0
  elseif volume > 65536 then
    volume = 65536
  end
  return "--volume=" .. tostring(volume)
end

---Play one sound kind ("completion" or "subagent") through paplay.
---File creation and player errors propagate to the caller.
---@param kind string Requested sound; unknown kinds select completion.
---@return BeepResult Playback status and selected kind.
local function play(kind)
  local path
  if kind == "subagent" then
    path = ensure_sound("subagent", "pip_relpath", pip_bytes)
  else
    kind = "completion"
    path = ensure_sound("completion", "sound_relpath", wav_bytes)
  end
  we.exec.run("paplay", {
    "--server=" .. server_addr(),
    "--client-name=" .. tostring(read_param("client_name")),
    volume_arg(),
    path,
  })
  return {beeped = true, sound = kind}
end

---Register the beep_test smoke tool and the notification hooks.
---@return BeepRegistration Host bindings after seeding missing defaults.
function register()
  seed_params()
  return {
    tools = {{
      name = "beep_test",
      description = "Play a beep now (smoke test; args.sound='subagent' plays the short pip)",
      schema = {type = "object", properties = {}},
    }},
    commands = {},
    hooks = {"agent_settled", "subagent_end"},
  }
end

---Dispatch tool/command invocations; beep_test plays a beep now.
---Playback errors propagate to the host.
---@param name string Tool name supplied by the host.
---@param args BeepRequest|nil Optional sound selection; non-tables use completion.
---@return BeepResult Playback status or an empty object for unknown names.
function invoke(name, args)
  if name == "beep_test" then
    local sound = nil
    if type(args) == "table" then
      sound = args.sound
    end
    if sound == "subagent" then
      return play("subagent")
    end
    return play("completion")
  end
  return {}
end

---Handle lifecycle events; agent_settled plays the completion beep and
---subagent_end plays one short pip for the finished subagent.
---Playback errors propagate to the host; other events are ignored.
---@param name string Lifecycle hook name.
---@param payload unknown Host event data, unused by this extension.
function event(name, payload)
  if name == "agent_settled" then
    play("completion")
  elseif name == "subagent_end" then
    play("subagent")
  end
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
