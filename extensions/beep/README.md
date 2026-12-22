# Beep completion notification extension

Runtime: `lua`. The extension is a working Linux notification extension: on
the `agent_settled` hook it plays two short 880 Hz tones through PulseAudio
(`paplay`), signalling that the agent has finished all work, and on
`subagent_end` it plays one short 880 Hz tone ("pip", `pip.wav`) for every
finished subagent. `agent_end` is deliberately not used: it marks the end of
one low-level run and may be followed by retries, continuations or queued
follow-ups, which produced premature beeps while the agent was still busy
(BUG 0064). The same action is exposed as the `beep_test` tool for a manual
smoke test (`{"sound":"subagent"}` plays the single pip).

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: name, runtime `lua`, `agent_settled`/`subagent_end` hooks, permissions |
| `main.lua` | Lua entry point: `register()`/`invoke()`/`event()` hooks, `beep_test` tool, and the WAV generator |

`beep.wav` and `pip.wav` are not stored in git (a binary blob is not
reviewable). The extension generates them on the first launch in the user
runtime directory: `beep.wav` is two 880 Hz tones, 0.16 s each with a 0.18 s
gap (0.500 s total, 44.1 kHz mono 16-bit PCM, 44,144 bytes); `pip.wav` is one
880 Hz tone, 0.16 s (14,156 bytes).

## Requirements

- Linux with a running PulseAudio server and the `paplay` client
  (`pulseaudio-utils`) available in `PATH`.
- `XDG_RUNTIME_DIR` pointing to the user runtime directory
  (`/run/user/<uid>`) or an explicit `PULSE_SERVER` value. When neither is
  set, the extension falls back to the `fallback_runtime_dir` parameter
  (`/run/user/1000` by default; change it for another uid, see Parameters).
- The generated `beep.wav` is written to the runtime directory
  (`$XDG_RUNTIME_DIR/beep.wav`, or `<fallback_runtime_dir>/beep.wav`); the
  manifest grants `fs.read`/`fs.write` only under `/run/user`, the standard
  Linux runtime root (`/run/user/<uid>` is mode `0700` and user-private).

## Install and use

```sh
# Pack and install from the repository (review-hash is shown by pack/install).
we ext pack extensions/beep
we ext install beep-0.2.0.we-pack --yes

# Or copy the directory directly:
cp -r extensions/beep ~/.we/ext/beep
```

Verify the installed extension and play the completion tone once by hand:

```sh
we ext lint ~/.we/ext/beep
we ext test ~/.we/ext/beep
we ext invoke ~/.we/ext/beep beep_test '{}'
we ext invoke ~/.we/ext/beep beep_test '{"sound":"subagent"}'
we ext list
```

The first `we ext invoke` or `we run`/TUI hook creates `beep.wav`/`pip.wav` in
the runtime directory. After that, the two-tone signal is played
automatically at the end of an agent run in both `we run` and the TUI, and one
short pip is played for every finished subagent (`subagent_end`).

## Parameters

The tunable constants live in a separate per-extension JSON file:

`~/.we/ext-state/beep.json`

The extension seeds it with the defaults below on the first `we run` or TUI
start (the file is mode `0600`, like other extension storage). Edit the file
to change the sound without touching `main.lua`:

```json
{
  "volume": 65536,
  "client_name": "we-beep",
  "fallback_runtime_dir": "/run/user/1000",
  "sound_relpath": "beep.wav",
  "pip_relpath": "pip.wav"
}
```

| Parameter | Default | Meaning |
|---|---|---|
| `volume` | `65536` | PulseAudio linear volume, `0` (silent) to `65536` (100%); passed to `paplay` as `--volume` |
| `client_name` | `we-beep` | Client name shown by PulseAudio tools (`--client-name`) |
| `fallback_runtime_dir` | `/run/user/1000` | Runtime directory used when `XDG_RUNTIME_DIR` is empty; change it if the account uses another uid |
| `sound_relpath` | `beep.wav` | Generated completion sound file path relative to the runtime directory |
| `pip_relpath` | `pip.wav` | Generated subagent pip file path relative to the runtime directory |

The defaults are also the built-in fallback in `main.lua`, so the extension
keeps working if the file is absent or a key is missing. Values are read when
the extension starts: restart `we` after editing the file. `we ext test` and
`we ext invoke` use the built-in defaults (they do not persist extension
storage); the file is written by `we run` and the TUI.

## Permissions and security

The manifest is deny-by-default and requests only what the sound playback
needs:

- `exec: [paplay]` - the only executable the extension may run (no shell).
- `secrets: [XDG_RUNTIME_DIR, PULSE_SERVER]` - environment variable names,
  not secret values; used to locate the runtime directory and PulseAudio
  socket.
- `fs.read`/`fs.write: ["/run/user"]` - user runtime directory; the extension
  creates only `beep.wav` and `pip.wav` there on first use.
- `storage: true` - per-extension parameter file `~/.we/ext-state/beep.json`.

`we.exec.run` sanitises the child environment, so the extension passes
`--server=unix:<XDG_RUNTIME_DIR>/pulse/native` (or the `PULSE_SERVER` value)
explicitly to `paplay`. Hook errors are isolated by the host: if `paplay` or
PulseAudio is unavailable, the run still completes without sound. The sound
is short on purpose: `we.exec.run` is synchronous and `agent_settled` waits for
`paplay` (about 0.5 s) before the run returns; `subagent_end` waits about
0.2 s per finished subagent.

## Limitations

- Linux only: the extension depends on PulseAudio and `paplay`; direct ALSA
  (`aplay`) is not used because it conflicts with a running PulseAudio server.
- No sound is played when PulseAudio is not running or `paplay` is missing;
  there is no fallback terminal bell.
- Hook invocation is synchronous, so a longer replacement WAV delays the end
  of the run (up to the extension timeout).
- `subagent_end` plays one pip per finished subagent; parallel subagents that
  finish together play one pip each in sequence (no coalescing, the Lua
  sandbox has no clock).
- The runtime directory must be under `/run/user` (the manifest grants only
  that subtree); custom `XDG_RUNTIME_DIR` elsewhere needs a manifest update.

## Automated checks

Go unit tests for this extension live next to the Lua runtime tests:
`pkg/ext/beep_extension_test.go` loads `extensions/beep` through
`ext.StartLua` with stubbed `paplay` and temporary storage, and verifies the
`agent_settled`/`subagent_end` hooks, `beep_test`, parameter values, generated
`beep.wav`/`pip.wav` bytes and the first-run write. The repository also has
`internal/cmd/ext_sound_test.go`
(`TestAgentSettledSoundExtensionInvokesPaplay`), `internal/cmd/ext_events_test.go`
(`TestRunSubagentExtensionEvents`), `internal/core/subagent_events_test.go`
(`TestRun_SubagentExtensionHooks`) and the `E2E-017` sound case in
`e2e/sound_test.go` (fixture `e2e/testdata/sound-notify/`).
