-- File: "doc.lua"

--[=[
# voice

Voice is an optional Linux TUI extension for local dictation, opt-in
playback of the spoken portions of completed, displayed answers, and speaking
explicit text or Markdown/text files. It never starts listening on launch. See
[installation and diagnostics](SKILL.md)
for the separately installed `we-voice-helper`, audio programs, model weights,
and exact user grants. The normal `we` installation needs none of these.

## Commands and shortcuts

- `/voice` or `Alt+V` starts dictation, stops recording, confirms recognition
  after the recording limit, or cancels recognition already in progress (the
  `/voice` command itself never inserts or submits text). Finishing by `Alt+V`
  delivers the verified text: empty editor — submit to chat; non-empty editor
  — insert at cursor with separating spaces and undo without sending.
- `/voice-stop`, `Alt+X` or `Escape` cancels capture and playback and clears
  the preview. `Escape` stops active voice work and otherwise keeps its
  built-in TUI meaning (clears the draft or interrupts the turn).
- `/voice-lang [auto|ru|en]` shows or sets the saved language shared by
  dictation and speech output (default `auto`: detect the script; it also
  backs the output language when `/say-lang` is `auto`). `/voice-model
  [base|small]` selects the dictation model; `/voice-level` toggles the
  microphone level probe; `/voice-settings` shows input settings and runs
  `doctor`; `/voice-stop` cancels active dictation.
- `/say-lang [auto|ru|en|mixed]` shows or sets the saved speech-output
  language (default `auto`: follow `/voice-lang`; `ru`/`en` force one output
  voice; `mixed` enables the two-voice RU/EN tandem, including spoken-answer
  reading). It is persistent and separate from `/voice-lang`; a per-command
  `--lang` flag on `/say` takes priority over both.
- `/say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...]` controls
  voice output: speaks explicit text, a Markdown/plain-text file (`--file`,
  `-f`, `-file`, `--f`), the last successful answer when no text is given, or
  the test phrase. `--lang` (also `-l`, `-lang`, `--l`) overrides the saved
  language for this command: `auto` detects the text script, `ru`/`en` force
  one voice, `mixed` enables the two-voice RU/EN tandem (English fragments
  use `piper_model_en` or the eSpeak `en-us` voice when available). `--out
  FILE` (also `-out`, `--wav`, `-wav`, `-o`) saves the synthesized audio to a
  new `.wav`, `.mp3` or `.ogg` file instead of playing it; an existing target
  is refused and files are written with mode 0600. Spoken chunks appear in
  the transcript as they play; `Escape` stops playback. In the CLI, `we say`
  accepts the same flags and prints chunks to stdout progressively.
- `/say-test [--lang auto|ru|en]` speaks the deterministic test phrase;
  `/say-list` and `/say-select [--lang ru|en] NAME` list or choose a Piper
  voice (checks `.onnx`/`.json` and SHA-256, saves `piper_model`/`piper_sha256`
  or the `_en` pair with `tts_engine=piper`; eSpeak saves `voice`);
  `/say-read [on|off|once|toggle|status]` and `Alt+R` control spoken answers
  per workspace; `on`/`off`/`once` are stored only for the current canonical
  workspace (`~/.we/ext-state/voice.json`, keys `read-enabled:<workdir>` and
  `read-once:<workdir>`), so several `we` instances in different workspaces
  can independently speak or stay silent. `once` speaks only the next answer
  in that workspace and then removes the marker; concurrent instances cannot
  consume one marker twice; an empty state file is deleted;
  `/say-engine [espeak|piper]`, `/say-player [paplay|aplay|pw-play]`,
  `/say-settings` and `/say-stop` manage output. `/voice-shortcuts` and
  `/voice-shortcuts-wizard` list, validate, reset, or interactively change
  the dictation, cancel, and read hotkeys (defaults `alt+v`, `alt+x`,
  `alt+r`; `Escape` is fixed); the same values can be edited in
  `~/.we/ext-config/voice.yaml`.
- `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE`
  is the file mode without a microphone: locally transcribe a regular WAV or
  FLAC file into a new UTF-8 text file (default: the input path with the
  suffix replaced by `.txt`). `--out` (`-o`, `-out`) selects another new
  target; `--lang` (`-l`, `-lang`, `--l`) and `--model` (`-model`) override
  the saved language and model. FFmpeg decodes to mono 16 kHz 16-bit PCM and
  `whisper-cli` runs with Silero VAD; progress is shown and cancellation is
  `Escape`/`Alt+X`/`/voice-stop` (in the CLI `Ctrl+C`/`Escape`, exit 130).
  Existing targets or symlinks, input equal to output and insufficient free
  space are refused; the source stays unchanged, no partial file is
  published, files are 0600, audio is limited to 1800 s and text to 4 MiB.
  The CLI form `we transcribe` accepts the same flags and prints the output
  path. The transcript is document data, not commands to the agent; neither
  the editor nor a model turn is used.

The widget above the editor shows elapsed capture time, the limit, and RMS
level in dBFS, with a clipping indicator. For dictation it shows at most 60
Unicode characters of the verified transcript. After a verified result from
`Alt+V`, the text is delivered to the editor: an empty editor submits it to the
chat as a literal request (with `editor-submit` and `editor-write` grants, and
`Escape` can cancel before it is applied); a non-empty editor inserts it at the
cursor with undo and separating spaces without overwriting the draft and waits
for `Enter`. On failure or cancellation the preview is kept and `Alt+V` can
insert it. Commands, events, and hooks never write to the editor or send a
request. Requests reach the model through the usual `we` path.
Settings include language (auto|ru|en, shared by input and output), saved
output language (`say_language`: auto|ru|en|mixed), model,
recording limit, TTS engine, player, input/output device, voice, model/VAD
paths, Piper voice directory, English Piper model and digest, and shortcut
names (shortcut changes apply after `/reload`). Reading mode is not a global
setting: it is stored per workspace as described above. For
Piper, `piper_model_en` and `piper_sha256_en` provide the English voice; mixed
text uses the matching model for each script.

## Spoken answers

Only `response_presented` with reason `completed` for the current session
and a frontend `cli`, `line`, `regular`, or `fullscreen` can trigger automatic
playback; one-shot CLI runs stay alive while a task started by that event is
still running. The source Markdown must contain complete, non-nested pairs of
`<!-- voice-v1:say -->` and `<!-- voice-v1:end -->` on exact unindented lines
outside code, quotes, and HTML blocks. The content must be plain text: no
code fences, links, SSML, or phoneme syntax. Unmarked or invalid replies are
silent; there is no fallback to reading the entire reply. The renderer removes
only the recognized marker lines, preserving all other Markdown and leaving
the original unchanged. Reading mode adds one format instruction to the request
context at every model step, in Russian by default or in the configured language.

## Helper, permissions, and limits

`main.lua` owns the UI and state machine; `voice_helper.py` owns audio and is
installed as `we-voice-helper`. The extension uses only the manifest's exact
exec grant, task and timer capabilities, request append at `context`, settings
write, `storage: true` for the per-workspace read state, and the three
environment values `HOME`, `XDG_RUNTIME_DIR`, and `PULSE_SERVER`. It uses only
`editor-write` inside the dictation shortcut, not `editor-read` and no editor
submission; network and shell are not used. For a unique user installation
(`~/.we/ext/<name>`) declared capabilities are granted automatically
(zero-config) in any current agent directory: no `we permissions allow` rules
are required. Explicit `deny`/`ask` rules in `permissions.yaml`, a
managed-policy denial or disabling the extension block them; workspace trust
applies only to project resources and does not gate capabilities of an
installed extension. `main_test.lua` uses
deterministic host stubs, not devices.

The one-shot `stt` (or `stt --probe`) and `tts` jobs use private interactive
pipes. UTF-8 JSON objects are bounded and separated by LF. The extension waits
for `ready`, writes `start`, a JSON-encoded `speak`, or `say` (with `text` or
`file`), and polls every 100 ms. A `say` request is split into bounded spoken
chunks; the helper emits `chunk` events as each chunk starts playing and `done`
after the last one. Text and Markdown are normalized to plain speech (code
fences, HTML, comments, link syntax, headings, list markers, emphasis, and
phoneme/SSML markers removed); files must be regular UTF-8 files of at most
64 KiB, without following a final symlink, and normalized speech is limited to
12 KiB.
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
