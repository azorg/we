voice

Voice is an optional Linux TUI extension for local dictation, opt-in
playback of the spoken portions of completed, displayed answers, and speaking
explicit text or Markdown/text files. It never starts listening on launch. See
[installation and diagnostics](SKILL.md)
for the separately installed we-voice-helper, audio programs, model weights,
and exact user grants. The normal we installation needs none of these.

Commands and shortcuts

- /voice or Alt+V starts dictation, stops recording, confirms recognition
  after the recording limit, or cancels recognition already in progress (the
  /voice command itself never inserts or submits text). Finishing by Alt+V
  delivers the verified text: empty editor — submit to chat; non-empty editor
  — insert at cursor with separating spaces and undo without sending.
- /voice-stop, Alt+X or Escape cancels capture and playback and clears
  the preview. Escape stops active voice work and otherwise keeps its
  built-in TUI meaning (clears the draft or interrupts the turn).
- /voice-lang [auto|ru|en] shows or sets the saved language shared by
  dictation and speech output (default auto: detect the script; it also
  backs the output language when /say-lang is auto). /voice-model
  [base|small] selects the dictation model; /voice-level toggles the
  microphone level probe; /voice-settings shows input settings and runs
  doctor; /voice-stop cancels active dictation.
- /say-lang [auto|ru|en|mixed] shows or sets the saved speech-output
  language (default auto: follow /voice-lang; ru/en force one output
  voice; mixed enables the two-voice RU/EN tandem, including spoken-answer
  reading). It is persistent and separate from /voice-lang; a per-command
  --lang flag on /say takes priority over both.
- /say [--lang auto|ru|en|mixed] [--file PATH] [--out FILE] [TEXT...] controls
  voice output: speaks explicit text, a Markdown/plain-text file (--file,
  -f, -file, --f), the last successful answer when no text is given, or
  the test phrase. --lang (also -l, -lang, --l) overrides the saved
  language for this command: auto detects the text script, ru/en force
  one voice, mixed enables the two-voice RU/EN tandem (English fragments
  use piper_model_en or the eSpeak en-us voice when available). --out
  FILE (also -out, --wav, -wav, -o) saves the synthesized audio to a
  new .wav, .mp3 or .ogg file instead of playing it; an existing target
  is refused and files are written with mode 0600. Spoken chunks appear in
  the transcript as they play; Escape stops playback. In the CLI, we say
  accepts the same flags and prints chunks to stdout progressively.
- /say-test [--lang auto|ru|en] speaks the deterministic test phrase;
  /say-list and /say-select [--lang ru|en] NAME list or choose a Piper
  voice (checks .onnx/.json and SHA-256, saves piper_model/piper_sha256
  or the _en pair with tts_engine=piper; eSpeak saves voice);
  /say-read [on|off|once|toggle|status] and Alt+R control spoken answers
  per workspace; on/off/once are stored only for the current canonical
  workspace (~/.we/ext-state/voice.json, keys read-enabled:<workdir> and
  read-once:<workdir>), so several we instances in different workspaces
  can independently speak or stay silent. once speaks only the next answer
  in that workspace and then removes the marker; concurrent instances cannot
  consume one marker twice; an empty state file is deleted;
  /say-engine [espeak|piper], /say-player [paplay|aplay|pw-play],
  /say-settings and /say-stop manage output. /voice-shortcuts and
  /voice-shortcuts-wizard list, validate, reset, or interactively change
  the dictation, cancel, and read hotkeys (defaults alt+v, alt+x,
  alt+r; Escape is fixed); the same values can be edited in
  ~/.we/ext-config/voice.yaml.
- /transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE
  is the file mode without a microphone: locally transcribe a regular WAV or
  FLAC file into a new UTF-8 text file (default: the input path with the
  suffix replaced by .txt). --out (-o, -out) selects another new
  target; --lang (-l, -lang, --l) and --model (-model) override
  the saved language and model. FFmpeg decodes to mono 16 kHz 16-bit PCM and
  whisper-cli runs with Silero VAD; progress is shown and cancellation is
  Escape/Alt+X//voice-stop (in the CLI Ctrl+C/Escape, exit 130).
  Existing targets or symlinks, input equal to output and insufficient free
  space are refused; the source stays unchanged, no partial file is
  published, files are 0600, audio is limited to 1800 s and text to 4 MiB.
  The CLI form we transcribe accepts the same flags and prints the output
  path. The transcript is document data, not commands to the agent; neither
  the editor nor a model turn is used.

The widget above the editor shows elapsed capture time, the limit, and RMS
level in dBFS, with a clipping indicator. For dictation it shows at most 60
Unicode characters of the verified transcript. After a verified result from
Alt+V, the text is delivered to the editor: an empty editor submits it to the
chat as a literal request (with editor-submit and editor-write grants, and
Escape can cancel before it is applied); a non-empty editor inserts it at the
cursor with undo and separating spaces without overwriting the draft and waits
for Enter. On failure or cancellation the preview is kept and Alt+V can
insert it. Commands, events, and hooks never write to the editor or send a
request. Requests reach the model through the usual we path.
Settings include language (auto|ru|en, shared by input and output), saved
output language (say_language: auto|ru|en|mixed), model,
recording limit, TTS engine, player, input/output device, voice, model/VAD
paths, Piper voice directory, English Piper model and digest, and shortcut
names (shortcut changes apply after /reload). Reading mode is not a global
setting: it is stored per workspace as described above. For
Piper, piper_model_en and piper_sha256_en provide the English voice; mixed
text uses the matching model for each script.

Spoken answers

Only response_presented with reason completed for the current session
and a frontend cli, line, regular, or fullscreen can trigger automatic
playback; one-shot CLI runs stay alive while a task started by that event is
still running. The source Markdown must contain complete, non-nested pairs of
<!-- voice-v1:say --> and <!-- voice-v1:end --> on exact unindented lines
outside code, quotes, and HTML blocks. The content must be plain text: no
code fences, links, SSML, or phoneme syntax. Unmarked or invalid replies are
silent; there is no fallback to reading the entire reply. The renderer removes
only the recognized marker lines, preserving all other Markdown and leaving
the original unchanged. Reading mode adds one format instruction to the request
context at every model step, in Russian by default or in the configured language.

Helper, permissions, and limits

main.lua owns the UI and state machine; voice_helper.py owns audio and is
installed as we-voice-helper. The extension uses only the manifest's exact
exec grant, task and timer capabilities, request append at context, settings
write, storage: true for the per-workspace read state, and the three
environment values HOME, XDG_RUNTIME_DIR, and PULSE_SERVER. It uses only
editor-write inside the dictation shortcut, not editor-read and no editor
submission; network and shell are not used. For a unique user installation
(~/.we/ext/<name>) declared capabilities are granted automatically
(zero-config) in any current agent directory: no we permissions allow rules
are required. Explicit deny/ask rules in permissions.yaml, a
managed-policy denial or disabling the extension block them; workspace trust
applies only to project resources and does not gate capabilities of an
installed extension. main_test.lua uses
deterministic host stubs, not devices.

The one-shot stt (or stt --probe) and tts jobs use private interactive
pipes. UTF-8 JSON objects are bounded and separated by LF. The extension waits
for ready, writes start, a JSON-encoded speak, or say (with text or
file), and polls every 100 ms. A say request is split into bounded spoken
chunks; the helper emits chunk events as each chunk starts playing and done
after the last one. Text and Markdown are normalized to plain speech (code
fences, HTML, comments, link syntax, headings, list markers, emphasis, and
phoneme/SSML markers removed); files must be regular UTF-8 files of at most
64 KiB, without following a final symlink, and normalized speech is limited to
12 KiB.
Commands that encounter pipe backpressure are retried for at most ten polls.
On termination, quit is sent only if the helper has not already exited.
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

Types

VoiceRequest

One desired helper operation, constructed before reserving a task.

- @field kind string stt, probe, or tts.
- @field speech? string Playback text, never used as an argument.
- @field file? string Text or Markdown file read by the helper.
- @field out? string Output audio path for saving speech (wav/mp3/ogg).
- @field say? boolean Explicit user-requested speech of arbitrary text.
- @field switch? boolean Enable the two-voice RU/EN tandem.
- @field language? string Playback language override.
- @field test? boolean Show the playback test widget.
- @field once? boolean This playback consumes a one-shot reading request.

VoiceTask

A live task and its in-memory protocol state.

- @field id string Host task ID.
- @field kind string stt, probe, or tts.
- @field max_seconds number Configured recording limit.
- @field buffer string Unconsumed stdout suffix.
- @field ready? boolean Whether the handshake arrived.
- @field started? boolean Whether start or speak was written.
- @field capture? boolean Whether capture_started was received.
- @field test? boolean Whether playback is user-requested diagnostics.
- @field once? boolean Whether playback consumes a one-shot reading request.
- @field say? boolean Whether this playback shows chunk progress for /say.
- @field file? string File path for helper speech reading.
- @field out? string Output audio path for saving speech.
- @field recognizing? boolean Whether recognizing was received.
- @field limit_ticks? integer Polls since Lua detected an unconfirmed helper limit.
- @field terminal? boolean Whether the only terminal event arrived.
- @field outcome? string Validated STT outcome code.
- @field text? string STT candidate, not yet deliverable.
- @field speech? string Pending text to speak.
- @field auto_submit? boolean Whether a verified result may deliver to the editor.
- @field pending_cmd? string Complete LF-terminated frame awaiting space.
- @field pending_action? string Wire command associated with pending_cmd.
- @field write_ticks? integer Number of write retries.
- @field quit_sent? boolean Whether the terminal handshake was attempted.
- @field finish_ticks? integer Bounded wait after a terminal event.

Constants and variables

local DEFAULTS

Fallback settings, matching the manifest. Only explicit booleans enable opt-in behavior.

- @type table<string, string|number|boolean>

local CHOICES

Ordered enum choices, also used by the settings wizard.

- @type table<string, string[]>

local SHORTCUT_NAMES

Configurable voice/say shortcuts in display order.

- @type table<string, table<string, string>>

local SHORTCUT_ORDER

Ordered shortcut names for listing and validation.

- @type string[]

local LIMITS

Protocol and UI limits. The host caps a whole task, not just capture.

- @type table<string, number>

local HELPER

Executable basename matched by the manifest's exact exec grant.

- @type string

local TEST_PHRASE

Deterministic spoken samples used when no text is supplied or for the test command.

- @type table<string, string>

local INSTRUCTION

Output-format instructions from the voice-v1 profile, without Markdown fences.

- @type table<string, string>

local HALLUCINATION

Common Whisper boilerplate and non-speech labels, in canonical form.

- @type table<string, boolean>

local HTML_BLOCKS

Block HTML tags that suspend Markdown until a blank line.

- @type string

local state

Current operation, invalidated before cancellation or session changes.

- @type string

local generation

Epoch shared by timers and the current operation.

- @type integer

local session_id

Session ID of the last observed context or event.

- @type string|nil

local workdir

Working directory of the last observed context or event.

- @type string|nil

local timer_id

Timer ID for the single scheduled poll.

- @type string|nil

local job

Current interactive process, if any.

- @type VoiceTask|nil

local draining_id

Cancelled process awaiting terminal status; no output from it is consumed.

- @type string|nil

local waiting

Operation waiting for the cancelled process to exit.

- @type VoiceRequest|nil

local drain_ticks

Polls since cancellation was requested.

- @type integer

local draining_quit

Whether the cooperative quit command was accepted by the helper.

- @type boolean

local last_turn

Most recent eligible presentation ID; duplicate deliveries are ignored.

- @type string|nil

local last_answer

Last completed presented answer of the current session, used by /say without text.

- @type string|nil

local pending_text

Only verified STT text, held in memory until invalidation.

- @type string|nil

local submit_id

Queued empty-editor submission awaiting the input owner, if any.

- @type number|nil

local schedule

Schedule the next generation-bound poll or cancel on timer failure.

- @type fun():string|nil

local WIZARD

Wizard order. Unlisted parameters remain configurable through the extension settings CLI.

- @type string[]

local bound

Optional keyboard and renderer binding flags; the host snapshots metadata before register().

- @type table<string, boolean>

local shortcut_wizard

Pending guided shortcut changes, cleared on finish, cancel or scope change.

- @type table|nil

Functions and methods

local call(api, method, ...)

Call an optional bridge without exposing raw host errors in the UI.

- @param api table|nil API namespace.
- @param method string API method name.
- @param ... unknown Method arguments.
- @return boolean Whether the method returned normally.
- @return unknown First API value.
- @return unknown Second API value, often a structured error.

local code(value, fallback)

Bound a diagnostic to a machine-readable code, never an exception or raw output.

- @param value unknown Code or structured error.
- @param fallback string Safe fallback code.
- @return string Diagnostic code.

local trim(text)

Trim ASCII whitespace from a string.

- @param text string Input string.
- @return string Trimmed string.

local scalar(text, index)

Decode a single UTF-8 scalar, rejecting overlongs, surrogates, and out-of-range values.

- @param text string Byte string.
- @param index integer Offset of the first byte.
- @return integer|nil Decoded scalar.
- @return integer|nil Offset after the scalar.

local valid_text(text, plain)

Validate UTF-8, optionally requiring usable, control-free utterance text.

- @param text unknown Candidate string.
- @param plain boolean Require meaningful content and reject unsafe scalars.
- @return boolean Whether validation succeeds.

local hallucination(text)

Filter typical hallucinations after folding ASCII and Russian case and punctuation.

- @param text string Validated utterance.
- @return boolean True for typical non-speech boilerplate.

local prefix(text, count)

Cut validated UTF-8 on a scalar boundary.

- @param text string Validated text.
- @param count integer Maximum number of scalars.
- @return string Prefix.

local html_end(line)

Recognize top-level Markdown HTML block openings, including multiline comments.

- @param line string Line with up to three leading spaces stripped.
- @return string|nil Terminator, or empty string for a blank-line terminator.

local parse_voice(text)

Parse an entire voice-v1 answer before exposing speech or changing its display.

- @param text unknown Original Markdown.
- @return string|nil Validated plain speech, with blocks joined by LF.
- @return string|nil Original bytes with only recognized marker lines removed.

local valid_setting(key, value)

Validate a single setting against the manifest contract.

- @param key string Known setting name.
- @param value unknown Candidate setting.
- @return boolean Whether the setting is usable.

local setting(key)

Read a setting, failing closed to the declared default on invalid data or host failure.

- @param key string Known setting name.
- @return string|number|boolean Effective setting.

local scope()

Get the current session and workspace from the host, when present.

- @return string|nil Session ID.
- @return string|nil Working directory.

local read_key(prefix)

Storage key for a workspace-scoped spoken-answer value.

- @param prefix string Storage key prefix.
- @return string|nil Storage key, or nil without a working directory.

local storage_ready()

Whether the host exposes the storage bridge for workspace read state.

- @return boolean Whether storage get/set/delete are callable.

local read_flag(prefix)

Read a workspace-scoped boolean flag.

- @param prefix string Storage key prefix.
- @return boolean Whether the stored value is exactly true.

local write_flag(prefix, enabled)

Write or clear a workspace-scoped boolean flag.

- @param prefix string Storage key prefix.
- @param enabled boolean Desired state.
- @return boolean Whether the storage update succeeded.

local read_enabled_now()

Whether answer reading is enabled for the current workspace.

- @return boolean Whether reading is on.

local once_pending()

Whether the current workspace has a pending one-shot reading marker.

- @return boolean Whether the marker is present.

local consume_once()

Atomically claim and remove the workspace one-shot marker.

- @return boolean Whether this call consumed the marker.

local reading_active()

Report whether answer reading is currently active, including a one-shot request.

- @return boolean Whether the next answer may be read.

local notify(message)

Write a short notice without passing through exception or output text.

- @param message string UI notice.

local widget(text)

Update or remove the widget above the editor.

- @param text string|nil Widget contents or nil to clear.

local cancel_timer()

Cancel the currently scheduled callback, if any.

local invalidate()

Invalidate callbacks before cancelling a process. A same-scope task remains a start barrier.

local update_scope(id, cwd)

Update the operation scope without keeping stale IDs from an old host scope.

- @param id string|nil New session ID.
- @param cwd string|nil New working directory.

local secret(key)

Return a sanitized secret bridge value, or empty if the host withholds it.

- @param key string Manifest-granted environment name.
- @return string Value passed only to the helper.

local optional(args, name, value)

Append an optional argument only when set.

- @param args string[] Target argv.
- @param name string Flag name.
- @param value string Flag value.

local piper_for(language)

Resolve Piper command model, digest, and optional English model for mixed speech.

- @param language string Playback language.
- @return string Primary model path.
- @return string Primary SHA-256 digest.
- @return string Optional English model path for Russian speech.
- @return string Optional English SHA-256 digest.

local launch(request)

Start a process without blocking for ready or touching the editor.

- @param request VoiceRequest Desired operation.
- @return string Short status for a command or shortcut.

local meter(seconds, db, clipping)

Format the meter from helper elapsed time and RMS only.

- @param seconds number Helper elapsed seconds.
- @param db number|nil Level in dBFS, or nil for digital silence.
- @param clipping boolean Whether this frame clipped.

local write_command(action, text, file, out)

Submit a command or retry an existing frame once. Never wait inside Lua.

- @param action string|nil New command, or nil to retry.
- @param text string|nil Speak payload, already validated.
- @param file string|nil File path for a say command.
- @param out string|nil Output audio path for a say command.
- @return string|nil Failure code.

local limit_prompt()

Show the limit and require an explicit follow-up before recognition is accepted.

local nonnegative(value)

Test a finite, nonnegative helper number.

- @param value unknown Protocol field.
- @return boolean Whether it is finite and nonnegative.

local only(frame, allowed)

Check that a frame carries only the fields defined for its event.

- @param frame table Decoded event object.
- @param allowed table<string, boolean> Permitted field names.
- @return boolean Whether every field is permitted.

local finish_transcribe(finished, frame)

Complete a successful transcription and report the written text file.

- @param finished VoiceTask Reaped task with the output path and byte count.
- @param frame table Decoded done event.

local accept_frame(frame, can_write)

Validate and apply one decoded event. A candidate is not exposed before reaping.

- @param frame table Decoded event object.
- @param can_write boolean Whether the helper can still accept input.
- @return string|nil Protocol failure code.

local feed(data, can_write)

Process bounded LF-delimited stdout; stderr is never interpreted.

- @param data string New bytes from the current task only.
- @param can_write boolean Whether the helper can still accept input.
- @return string|nil Failure code.

local complete(finished)

Expose a preview solely after successful one-shot protocol and process completion.

- @param finished VoiceTask Reaped task with candidate text, if any.

local poll_job()

Drain task pipes, reap terminal tasks once, and fail closed on any missing data.

- @return string|nil Failure code.

local drained()

Check whether the cancelled process has really left and reap it if possible.

- @return boolean Whether starting another process is safe in this scope.

local poll()

Run one poll for a current timer only, then return immediately to the UI.

schedule()

Install the next poll after the previous callback has finished its work.

- @return string|nil Failure status if no callback can be scheduled.

local begin(request)

Start immediately or wait for the previous operation to leave, never overlapping helpers.

- @param request VoiceRequest Desired operation.
- @return string Short status.

local stop_all()

Cancel dictation and playback and reap asynchronously in the same scope.

- @return string Short status.

local recognize(allow_submit)

Handle the explicit stop or limit confirmation without reading the editor.

- @param allow_submit boolean Whether a shortcut completion may auto-send.
- @return string Short status.

local voice(allow_submit)

Advance voice control; commands cannot deliver or submit text.

- @param allow_submit boolean Whether finishing may auto-send an empty editor.
- @return string Short status.

local shortcut_voice()

Control dictation from the keyboard; a preview is inserted into the draft.

local set_setting(key, value)

Set one extension setting and report whether the host accepted it.

- @param key string Known setting name.
- @param value string|number|boolean Desired value.
- @return boolean Whether the value was saved.

local voice_dir()

Directory containing installed Piper voices, derived from settings or HOME.

- @return string Directory path, possibly with a leading tilde.

local short_home(path)

Replace the user home prefix with a tilde when that keeps the setting compact.

- @param path string Absolute local path.
- @return string Setting value.

local helper_voices(name)

List or hash installed Piper voices through the local helper.

- @param name string|nil Selected voice name, or nil to list.
- @return table|nil Decoded helper result.
- @return string|nil Failure code.

local parse_voice_select_args(argv)

Parse /say-select arguments: optional --lang ru|en and one voice name.

- @param argv string[] Command arguments.
- @return table|nil Parsed request or nil on usage error.

local voice_list()

List installed narrator voices; never opens audio itself.

- @return string Short status.

local voice_select(args)

Select a local narrator voice; never opens audio itself.

- @param args table|nil Host command arguments.
- @return string Short status.

local is_lang_flag(token)

Whether a token is one of the accepted /say-select language flags.

- @param token unknown Candidate argument token.
- @return boolean True for --lang, -l, -lang and --l.

local say_select_candidates(argv)

Return installed Piper voice completions for /say-select arguments.

- @param argv string[] Complete arguments before the current token.
- @return table Candidate strings or {name, description} objects.

local transcribe_candidates(argv)

Return completion candidates for /transcribe flags and values.

- @param argv string[] Complete arguments before the current token.
- @return table Candidate strings.

local command_completions(name, args)

Return completion candidates for one flat voice/say command.

- @param name string Command name without the leading slash.
- @param args table|nil Host completion arguments with args and prefix.
- @return table|nil Candidate strings or objects.

local command_completion(name)

Build the completion callback for one voice/say command.

- @param name string Command name without the leading slash.
- @return function Completion callback accepted by register().

local setting_command(usage_prefix, label, key, choices, argv)

Read or change one enumerated extension setting.

- @param usage_prefix string Command tree prefix for diagnostics.
- @param label string Short setting label.
- @param key string Settings key.
- @param choices string[] Allowed values.
- @param argv string[] Arguments after the subcommand.
- @return string Short status.

local parse_say_args(argv)

Parse /say arguments with --file|-f|-file|--f and --lang|-l|-lang|--l.

- @param argv string[] Command arguments.
- @return table|nil Parsed request or nil on usage error.

local parse_transcribe_args(argv)

Parse /transcribe arguments: optional flags and exactly one WAV or FLAC file.

- @param argv string[] Command arguments.
- @return table|nil Parsed request or nil on usage error.

local resolve_say_file(raw)

Resolve a file path against the current workspace and user home.

- @param raw string User-supplied path.
- @return string|nil Absolute or workspace-relative path.

local say_language(explicit, text)

Choose playback language and tandem mode for one command.

- @param explicit string|nil Explicit --lang value (auto|ru|en|mixed).
- @param text string|nil Known text, if any.
- @return string Language code passed to the helper (auto|ru|en).
- @return boolean Whether the two-voice RU/EN tandem is enabled.

voice_say(args)

Speak explicit text, a Markdown/text file, the last answer, or a test phrase.

- @param args table|nil Host command arguments.
- @return string Short status.

local voice_transcribe(args)

Transcribe one WAV or FLAC audio file to a UTF-8 text file.

- @param args table|nil Host command arguments.
- @return string Short status.

local voice_say_test(args)

Speak the deterministic test phrase in the current language.

- @param args table|nil Command arguments after say-test.
- @return string Short status.

local set_read(enabled, once, toggle)

Set workspace reading preference via the per-extension storage bridge.

- @param enabled boolean Desired persistent reading state.
- @param once boolean Arm one-shot reading for the current workspace.
- @param toggle boolean Whether this change came from a toggle or shortcut.
- @return boolean Whether the preference changed successfully.

local voice_read(action)

Toggle, set, or report workspace reading preference without opening audio when off.

- @param action unknown Optional on, off, once, toggle, or status.
- @return string Short status.

local doctor()

Run diagnostics with no audio or incoming answer/transcript, and bound display output.

- @return string Short diagnostic summary.

local display_setting(key, value)

Mask configured paths in the settings summary.

- @param key string Setting name.
- @param value string|number|boolean Effective value.
- @return string|number|boolean Printable value.

local settings_summary(title, keys)

Summarize one settings group and append diagnostics.

- @param title string Block title.
- @param keys string[] Ordered setting names.
- @return string Settings followed by diagnostics.

local voice_settings()

Voice input (dictation) settings and diagnostics.

- @return string Settings or save status followed by diagnostics.

local say_settings()

Voice output (speech synthesis) settings and diagnostics.

- @return string Settings followed by diagnostics.

local render(args)

Display only the marker-free representation of a valid answer.

- @param args table Renderer input from the host.
- @return string|nil Original or transformed Markdown.

local shortcut_stop()

Keyboard cancellation wrapper with a current host scope.

local shortcut_escape()

Stop active capture or playback for Escape; claim the key only while voice is busy.

- @return boolean Whether Escape was consumed.

local shortcut_read()

Keyboard read toggle without synchronous diagnostics or prompts.

local bind()

Attach optional bindings wherever the host provides their registration functions.

local stop_capture()

Stop active dictation or probe, leaving playback untouched.

- @return string Short status.

local stop_playback()

Stop active playback, leaving dictation untouched.

- @return string Short status.

local voice_level()

Toggle the microphone level probe, stopping an active one.

- @return string Short status.

local voice_lang(argv)

Show or set the shared language for dictation and speech output.

- @param argv string[] Command arguments.
- @return string Short status.

local voice_model(argv)

Show or set the dictation model.

- @param argv string[] Command arguments.
- @return string Short status.

local say_lang(argv)

Show or set the saved speech-output language, including the mixed RU/EN tandem.

- @param argv string[] Command arguments.
- @return string Short status.

local say_engine(argv)

Show or set the output engine.

- @param argv string[] Command arguments.
- @return string Short status.

local say_player(argv)

Show or set the output player.

- @param argv string[] Command arguments.
- @return string Short status.

local shortcut_key_valid(value)

Validate a configurable shortcut value.

- @param value unknown Candidate key.
- @return boolean Whether the key is ctrl+letter or alt+letter.

local shortcut_conflict(name, key)

Return another shortcut name that already uses key, or nil.

- @param name string Shortcut being assigned.
- @param key string Candidate key.
- @return string|nil Conflict name.

local shortcut_summary()

Format the current shortcut values.

- @return string Assignment summary.

local voice_shortcuts(argv)

List, show, set or reset voice/say shortcuts.

- @param argv string[] Command arguments.
- @return string Short status.

local shortcut_wizard_prompt()

Print the current shortcut wizard step.

- @return string Prompt text.

local shortcut_wizard_finish()

Save all planned shortcut values at the end of the wizard.

- @return string Short status.

local voice_shortcuts_wizard(argv)

Advance the guided shortcut wizard by one step.

- @param argv string[] Command arguments.
- @return string Short status.

register()

Declare just the manifest commands and lifecycle hooks; no model tools.

- @return table Voice host bindings.

invoke(name, args)

Dispatch one flat slash command; no command can insert or submit text.

- @param name string Host invocation name, including the command prefix.
- @param args table|nil Host command arguments.
- @return string Short command result.

request_append(stage, data)

Append the voice-v1 instruction at every context step while reading is enabled.

- @param stage string Request append stage.
- @param data table|nil Host request metadata.
- @return table|nil Request-local appended instruction.

event(name, payload)

Process only final presented answers in this session, or invalidate on lifecycle changes.

- @param name string Host hook name.
- @param payload table|nil Event data from the host.

shutdown()

Cancel work at shutdown. The host owns final process cleanup as the scope closes.
