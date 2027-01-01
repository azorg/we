Beep completion notification extension

Runtime: lua. The extension is a working Linux notification extension: on
the agent_settled hook it plays two short 880 Hz tones through PulseAudio
(paplay), signalling that the agent has finished all work, and on
subagent_end it plays one short, higher-pitched 1320 Hz tone ("pip",
pip.wav) for every finished subagent. agent_end is deliberately not used:
it marks the end of one low-level run and may be followed by retries,
continuations or queued follow-ups, which produced premature beeps while the
agent was still busy (BUG 0064). The same action is exposed as the beep_test
tool for a manual smoke test ({"sound":"subagent"} plays the single pip).

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: name, runtime lua,                       |
|               | agent_settled/subagent_end hooks, permissions                |
| main.lua      | Lua entry point: register()/invoke()/event() hooks,          |
|               | beep_test tool, and the WAV generator                        |
+---------------+--------------------------------------------------------------+

beep.wav and pip.wav are not stored in git (a binary blob is not
reviewable). The extension generates them on the first launch in the user
runtime directory: beep.wav is two 880 Hz tones, 0.16 s each with a 0.18 s
gap (0.500 s total, 44.1 kHz mono 16-bit PCM, 44,144 bytes); pip.wav is one
1320 Hz tone, 0.16 s (14,156 bytes). The old generated 880 Hz pip is
replaced on first use; custom WAV files are left unchanged.

Requirements

- Linux with a running PulseAudio server and the paplay client
  (pulseaudio-utils) available in PATH.
- XDG_RUNTIME_DIR pointing to the user runtime directory
  (/run/user/<uid>) or an explicit PULSE_SERVER value. When neither is
  set, the extension falls back to the fallback_runtime_dir parameter
  (/run/user/1000 by default; change it for another uid, see Parameters).
- The generated beep.wav is written to the runtime directory
  ($XDG_RUNTIME_DIR/beep.wav, or <fallback_runtime_dir>/beep.wav); the
  manifest grants fs.read/fs.write only under /run/user, the standard
  Linux runtime root (/run/user/<uid> is mode 0700 and user-private).

Install and use


Pack and install from the repository (review-hash is shown by pack/install).
we ext pack extensions/beep
we ext install beep-0.2.0.we-pack --yes

Or copy the directory directly:
cp -r extensions/beep ~/.we/ext/beep


Verify the installed extension and play the completion tone once by hand:


we ext lint ~/.we/ext/beep
we ext test ~/.we/ext/beep
we ext invoke ~/.we/ext/beep beep_test '{}'
we ext invoke ~/.we/ext/beep beep_test '{"sound":"subagent"}'
we ext list


The first we ext invoke or we run/TUI hook creates beep.wav/pip.wav in
the runtime directory. After that, the two-tone signal is played
automatically at the end of an agent run in both we run and the TUI, and one
short pip is played for every finished subagent (subagent_end).

Parameters

Set the installed extension volume with we ext config beep volume 32768
or /ext config beep volume 32768. The next sound uses the new value.
Use we ext config beep --unset volume to restore 65536. Before the first
set or reset, a valid legacy volume from beep.json remains effective.
The other parameters still live in the per-extension JSON file:

~/.we/ext-state/beep.json

The extension seeds it with the defaults below on the first we run or TUI
start (the file is mode 0600, like other extension storage). Edit the file
to change the sound without touching main.lua:


{
  "client_name": "we-beep",
  "fallback_runtime_dir": "/run/user/1000",
  "sound_relpath": "beep.wav",
  "pip_relpath": "pip.wav"
}


+----------------------+----------------+--------------------------------------+
| Parameter            | Default        | Meaning                              |
+----------------------+----------------+--------------------------------------+
| volume               | 65536          | PulseAudio linear volume, 0 (silent) |
|                      |                | to 65536 (100%); passed to paplay as |
|                      |                | --volume                             |
| client_name          | we-beep        | Client name shown by PulseAudio      |
|                      |                | tools (--client-name)                |
| fallback_runtime_dir | /run/user/1000 | Runtime directory used when          |
|                      |                | XDG_RUNTIME_DIR is empty; change it  |
|                      |                | if the account uses another uid      |
| sound_relpath        | beep.wav       | Generated completion sound file path |
|                      |                | relative to the runtime directory    |
| pip_relpath          | pip.wav        | Generated subagent pip file path     |
|                      |                | relative to the runtime directory    |
+----------------------+----------------+--------------------------------------+

The defaults are also the built-in fallback in main.lua, so the extension
keeps working if the file is absent or a key is missing. Other values are read when
the extension starts: restart we after editing the file. we ext test and
we ext invoke use the built-in defaults (they do not persist extension
storage); the file is written by we run and the TUI.

Permissions and security

The manifest is deny-by-default and requests only what the sound playback
needs:

- exec: [paplay] - the only executable the extension may run (no shell).
- secrets: [XDG_RUNTIME_DIR, PULSE_SERVER] - environment variable names,
  not secret values; used to locate the runtime directory and PulseAudio
  socket.
- fs.read/fs.write: ["/run/user"] - user runtime directory; the extension
  creates only beep.wav and pip.wav there on first use.
- storage: true - per-extension parameter file ~/.we/ext-state/beep.json.

we.exec.run sanitises the child environment, so the extension passes
--server=unix:<XDG_RUNTIME_DIR>/pulse/native (or the PULSE_SERVER value)
explicitly to paplay. Hook errors are isolated by the host: if paplay or
PulseAudio is unavailable, the run still completes without sound. The sound
is short on purpose: we.exec.run is synchronous and agent_settled waits for
paplay (about 0.5 s) before the run returns; subagent_end waits about
0.2 s per finished subagent.

Limitations

- Linux only: the extension depends on PulseAudio and paplay; direct ALSA
  (aplay) is not used because it conflicts with a running PulseAudio server.
- No sound is played when PulseAudio is not running or paplay is missing;
  there is no fallback terminal bell.
- Hook invocation is synchronous, so a longer replacement WAV delays the end
  of the run (up to the extension timeout).
- subagent_end plays one pip per finished subagent; parallel subagents that
  finish together play one pip each in sequence (no coalescing, the Lua
  sandbox has no clock).
- The runtime directory must be under /run/user (the manifest grants only
  that subtree); custom XDG_RUNTIME_DIR elsewhere needs a manifest update.

Automated checks

Run the Lua unit tests from the repository root with make lua-test.
The tests use in-memory host stubs and never play audio.

Go unit tests for this extension live next to the Lua runtime tests:
pkg/ext/beep_extension_test.go loads extensions/beep through
ext.StartLua with stubbed paplay and temporary storage, and verifies the
agent_settled/subagent_end hooks, beep_test, parameter values, generated
beep.wav/pip.wav bytes and the first-run write. The repository also has
internal/cmd/ext_sound_test.go
(TestAgentSettledSoundExtensionInvokesPaplay), internal/cmd/ext_events_test.go
(TestRunSubagentExtensionEvents), internal/core/subagent_events_test.go
(TestRun_SubagentExtensionHooks) and the E2E-017 sound case in
e2e/sound_test.go (fixture e2e/testdata/sound-notify/).

Types

BeepParams

Tunable extension parameters stored in ~/.we/ext-state/beep.json.

- @field volume integer PulseAudio linear volume, 0 (silent) .. 65536 (100%)
- @field client_name string PulseAudio client name passed as --client-name
- @field fallback_runtime_dir string Runtime dir when XDG_RUNTIME_DIR is empty
- @field sound_relpath string Generated completion WAV path relative to the runtime dir
- @field pip_relpath string Generated subagent pip WAV path relative to the runtime dir

BeepSchema

BeepSchema describes the smoke tool input.

- @field type string JSON object type.
- @field properties table<string, unknown> Property schemas by name; none advertised.

BeepTool

BeepTool describes the manual playback tool.

- @field name string Host invocation name.
- @field description string Tool usage shown to the caller.
- @field schema BeepSchema Input schema.

BeepRegistration

BeepRegistration lists the extension's host bindings.

- @field tools BeepTool[] Manual smoke tool.
- @field commands string[] Empty list; no commands are registered.
- @field hooks string[] Lifecycle event names that trigger playback.

BeepRequest

BeepRequest selects the smoke test sound.

- @field sound? string Use subagent for a pip; otherwise play the completion beep.

BeepResult

BeepResult reports playback; unknown tools return an empty object.

- @field beeped? boolean True when the player call returned.
- @field sound? string Selected sound kind when playback was requested.

Constants and variables

local DEFAULTS

Default parameters seeded into we.storage on the first run.

- @type BeepParams

local SAMPLE_RATE

WAV sample rate in hertz.

- @type integer

local TONE_AMP

Peak amplitude in signed 16-bit PCM units.

- @type integer

local COMPLETION_HZ

Completion tone frequency in hertz, also used by the old subagent pip.

- @type integer

local PIP_HZ

Subagent pip frequency in hertz.

- @type integer

local TONE_SECONDS

Duration of each tone in seconds.

- @type number

local GAP_SECONDS

Silence between completion tones in seconds.

- @type number

local FADE_SECONDS

Fade duration at each tone edge in seconds.

- @type number

local sound_cached

ensure_sound caches WAV paths by sound kind until the Lua VM is discarded.

- @type table<string, string>

Functions and methods

local read_param(name)

Read one parameter from extension storage, falling back to DEFAULTS.

- @param name string Parameter key in BeepParams.
- @return string|number|boolean Stored scalar or default on a missing key or read error.

local seed_params()

Seed missing storage keys with DEFAULTS (creates beep.json on first run).
Storage errors are ignored so built-in defaults remain usable.

local runtime_dir()

Return the user runtime directory (XDG_RUNTIME_DIR or fallback).

- @return string Runtime directory used for audio and socket paths.

local sound_path(param)

Resolve a generated WAV path from a path parameter name.

- @param param string Storage key for the relative WAV filename.
- @return string WAV path under the runtime directory.

local server_addr()

Return the PulseAudio server address for paplay --server.

- @return string Explicit server address or local socket URI.

local u16(n)

Format an unsigned 16-bit little-endian integer as two bytes.

- @param n integer Unsigned 16-bit value.
- @return string Encoded little-endian bytes.

local u32(n)

Format an unsigned 32-bit little-endian integer as four bytes.

- @param n integer Unsigned 32-bit value.
- @return string Encoded little-endian bytes.

local tone(seconds, hz)

Generate one faded tone as 16-bit PCM bytes.

- @param seconds number Tone duration in seconds.
- @param hz integer Tone frequency in hertz.
- @return string Mono PCM samples with fade-in and fade-out.

local wav_file(frames)

Wrap PCM frames into a complete 44.1 kHz mono 16-bit WAV file.

- @param frames string Little-endian mono PCM samples.
- @return string WAV header followed by the supplied frames.

local wav_bytes()

Build the completion WAV file: two tones with a gap.

- @return string Complete completion WAV bytes.

local pip_bytes()

Build the subagent pip WAV file: one short higher-pitched tone.

- @return string Complete subagent WAV bytes.

local ensure_sound(kind, param, generator)

Ensure a generated WAV exists in the runtime dir, creating it on first use.
Regenerate unreadable or short files and upgrade the old generated pip.

- @param kind string Sound kind used as the cache key.
- @param param string Storage key for the relative WAV filename.
- @param generator fun():string Function producing complete WAV bytes.
- @return string Cached or newly prepared WAV path.

local volume_arg()

Format the paplay --volume argument, clamped to 0..65536.

- @return string Player option with an integer linear volume.

local play(kind)

Play one sound kind ("completion" or "subagent") through paplay.
File creation and player errors propagate to the caller.

- @param kind string Requested sound; unknown kinds select completion.
- @return BeepResult Playback status and selected kind.

register()

Register the beep_test smoke tool and the notification hooks.

- @return BeepRegistration Host bindings after seeding missing defaults.

invoke(name, args)

Dispatch tool/command invocations; beep_test plays a beep now.
Playback errors propagate to the host.

- @param name string Tool name supplied by the host.
- @param args BeepRequest|nil Optional sound selection; non-tables use completion.
- @return BeepResult Playback status or an empty object for unknown names.

event(name, payload)

Handle lifecycle events; agent_settled plays the completion beep and
subagent_end plays one short pip for the finished subagent.
Playback errors propagate to the host; other events are ignored.

- @param name string Lifecycle hook name.
- @param payload unknown Host event data, unused by this extension.

shutdown()

Release extension resources (none held).
