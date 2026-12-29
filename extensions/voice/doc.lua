-- File: "doc.lua"

--[=[
# voice

Voice is an optional Linux TUI extension for local dictation and opt-in
playback of the spoken portions of completed, displayed answers. It never
starts listening on launch. See [installation and diagnostics](SKILL.md)
for the separately installed `we-voice-helper`, audio programs, model weights,
and exact user grants. The normal `we` installation needs none of these.

## Commands and shortcuts

- `/voice` or `Alt+V` starts dictation, stops recording, confirms recognition
  after the recording limit, or cancels recognition already in progress.
- `/voice-stop` or `Alt+X` cancels capture and playback and clears the preview.
- `/voice-read [on|off|toggle|status]` and `Alt+R` control spoken answers.
  Reading is off by default. Turning it off stops playback.
- `/voice-settings` shows the current settings and runs the local `doctor`
  diagnostic. Change settings with `/ext config voice` (language, model,
  devices, voice, shortcuts, limit up to 240 s). Shortcut changes apply after
  restarting the TUI.
- `/voice-test-level` toggles a microphone level probe without recognition.
  `/voice-test-read` plays a short fixed sample in the configured dictation
  language. Neither makes a model request.

The widget above the editor shows elapsed capture time, the limit, and RMS
level in dBFS, with a clipping indicator. For dictation it shows at most 60
Unicode characters of the verified transcript. After a verified result, `Alt+V`
inserts the preview into the current editor at the cursor with undo, without
overwriting or clearing the draft; if the insert right is denied, the preview is
kept. Commands, timers, and hooks never write to the editor or send a request.
Auto-submit is unavailable in this release and needs a separate decision and an
API-verified empty editor. Manually typed or inserted requests follow the usual
`we` path and may go to a remote model. Settings include language, model,
recording limit, TTS engine, player, input/output device, voice, reading mode
and language, model/VAD paths, and shortcut names (shortcut changes apply after
`/reload`).

## Spoken answers

Only `response_presented` with reason `completed` can trigger automatic
playback. The source Markdown must contain complete, non-nested pairs of
`<!-- voice-v1:say -->` and `<!-- voice-v1:end -->` on exact unindented lines
outside code, quotes, and HTML blocks. The content must be plain text: no
code fences, links, SSML, or phoneme syntax. Unmarked or invalid replies are
silent; there is no fallback to reading the entire reply. The renderer removes
only the recognized marker lines, preserving all other Markdown and leaving
the original unchanged. Reading mode adds one format instruction to the request
context at step zero, in Russian by default or in the configured language.

## Helper, permissions, and limits

`main.lua` owns the UI and state machine; `voice_helper.py` owns audio and is
installed as `we-voice-helper`. The extension uses only the manifest's exact
exec grant, task and timer capabilities, request append at `context`, settings
write, and the three environment values `HOME`, `XDG_RUNTIME_DIR`, and
`PULSE_SERVER`. It uses only `editor-write` inside the dictation shortcut, not `editor-read`
and no editor submission; storage, network, and shell are not used. `main_test.lua` uses deterministic host stubs, not devices.

The one-shot `stt` (or `stt --probe`) and `tts` jobs use private interactive
pipes. UTF-8 JSON objects are bounded and separated by LF. The extension waits
for `ready`, writes `start` or a JSON-encoded `speak`, and polls every 100 ms.
Commands that encounter pipe backpressure are retried for at most ten polls.
On termination, `quit` is sent only if the helper has not already exited.
Dictation requires a single result with successful voice activity detection,
complete pipes, and a zero process exit before the preview is made available.
Silence, punctuation-only results, known hallucinations, malformed or lost
protocol data, and failed tasks never produce a preview. Playback and capture
cannot overlap; an unconfirmed stop blocks a replacement. A session change
invalidates pending results and callbacks.

The read/frame buffer limit is 64 KiB, the text limit is 12 KiB, and the host's
16 KiB command limit also applies after JSON escaping. The host caps a whole
interactive task at 300 seconds, including recognition; the built-in capture
limit is therefore 240 seconds with headroom for confirmation and STT. Audio stays in the helper; the Lua extension does not
log or persist any utterances or answer text.
]=]

-- EOF: "doc.lua"
