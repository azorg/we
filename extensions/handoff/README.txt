Session handoff note for the next session

The handoff extension closes a working session with a short note for the
next one. The /handoff command reads the current session messages
(we.session.messages), asks the active model for a compact summary
(we.model.complete) and writes the result to handoff.md in the workspace
(we.fs.write). The next session can start by reading that file instead of
the whole transcript.

Usage

- /handoff - summarize the session and write handoff.md;
- /handoff <text> - the same, plus a free-form note (up to 500 characters,
  no control characters) stored in the Note from the user section.

The command returns one status line with the file name, how many messages
were summarized and the document size.

What is sent to the model: the last max_messages textual messages of the
current session (default 40, setting range 1..200), oldest first, in the
form role: text, newest messages kept when the transcript budget of 40000
characters is exceeded; one message keeps at most 4000 characters. Only the
user and assistant roles are considered. Message content is either a
string or an array of content blocks: text blocks contribute their text,
tool_use/tool_result/image blocks become short markers such as
[tool: read], and thinking blocks are skipped. The request carries the
system instruction and max_tokens (1500) so the summary stays short.

The written document is plain Markdown:


Session handoff

- generated: 2026-12-22T09:20:00Z
- generated_ms: 1797931200000
- messages: 12 of 20
- model: openai/gpt-4o-mini

Note from the user

<note, when given>

Summary

<model summary>


The generated field comes from we.time.unix_ms() and is formatted in UTC
inside Lua, because the sandbox has no os library.

Settings

+--------------+---------+---------+--------+----------------------------------+
| Setting      | Type    | Default | Range  | Purpose                          |
+--------------+---------+---------+--------+----------------------------------+
| max_messages | integer | 40      | 1..200 | How many recent session messages |
|              |         |         |        | are sent to the model            |
+--------------+---------+---------+--------+----------------------------------+

The extension only reads its settings through we.settings.get, so
permissions.settings-write is not requested; without we.settings the
default is used.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, model permission, fs.write  |
|               | for handoff.md, handoff command, max_messages setting        |
| main.lua      | Lua entry point: register(), invoke(), shutdown()            |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest is deny-by-default and requests only:

- model: true - we.model.complete for the summary; the host applies its
  own redaction and provider settings, and the extension sends no API keys;
- fs.write: [handoff.md] - a single relative path inside the workspace;
- no fs.read, exec, net, storage, secrets, ui or settings-write
  access, and no tools or hooks.

Credential-shaped substrings are replaced with [redacted] before the text
reaches the model, handoff.md or the user: Bearer <token>, sk-...,
ghp_/gho_/ghu_/ghs_/ghr_, github_pat_, AKIA..., AIza...,
xox?-... and JWT tokens (eyJ...). A match counts as a secret only when it
starts at a word boundary and is at least 16 characters long, so ordinary
words such as task-manager stay intact. Host error values are additionally
stripped of control characters, of file.lua:LINE: prefixes and cut to 200
characters, so a failure never echoes a long or multiline provider message.

Validation is fail-closed: a note over 500 characters, a note with control
characters, a summary over 8000 characters, a document over 1 MiB, a model
call failure, a write failure or a session read failure raise an error and
leave an existing handoff.md untouched. An empty session (no user or
assistant text) is reported as an error instead of writing an empty file.

Limitations

- The note is a single line: /handoff <text> joins the command arguments
  with spaces, and multi-line notes are rejected as control characters.
- There is no summary caching, no preview and no confirmation dialog: one
  invocation is one model request plus one write.
- The summary is written as handoff.md in the workspace root; the path is
  fixed and not configurable, so parallel sessions in one workspace
  overwrite each other.
- The summary size limit (8000 characters) is reached before the 1 MiB file
  guard, which stays as a safety net for the host fs.write limit.
- thinking blocks and tool arguments are intentionally not sent to the
  model, so the summary cannot quote tool output or hidden reasoning.

Automated checks

Run the Lua unit tests from the repository root:


make lua-test


The tests use in-memory we.session, we.model, we.fs and we.time
stubs; they never call a real model or touch the filesystem.

Constants and variables

local HANDOFF_FILE

Handoff file path relative to the workspace root.

- @type string

local DEFAULT_MAX_MESSAGES

Default number of recent session messages sent to the model.

- @type integer

local MIN_MAX_MESSAGES

Smallest accepted value of the max_messages setting.

- @type integer

local MAX_MAX_MESSAGES

Largest accepted value of the max_messages setting.

- @type integer

local MAX_NOTE_CHARS

Maximum characters accepted in the user note of /handoff.

- @type integer

local MAX_MESSAGE_CHARS

Maximum characters kept from one session message.

- @type integer

local MAX_TRANSCRIPT_CHARS

Maximum characters of the transcript sent to the model in one request.

- @type integer

local MAX_SUMMARY_CHARS

Maximum characters accepted in one model summary.

- @type integer

local MAX_SUMMARY_TOKENS

Maximum output tokens requested from the model.

- @type integer

local MAX_FILE_BYTES

Maximum size in bytes of the written handoff.md (1 MiB, the host fs.write limit).

- @type integer

local MAX_ERROR_CHARS

Maximum characters of a host error excerpt shown to the user.

- @type integer

local MIN_SECRET_CHARS

Minimum length of a credential-shaped match replaced by redact().

- @type integer

local CREDENTIAL_PATTERNS

Patterns of credential shapes replaced in the transcript, the document and errors.
Each pattern matches from a credential prefix to the end of the token; redact()
checks the preceding character itself because the gopher-lua pattern matcher
has no frontier operator.

- @type string[]

local SYSTEM_PROMPT

System instruction sent to the model with the summary request.

- @type string

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local char_count(text)

Count UTF-8 characters in text; continuation bytes are not counted.

- @param text string Text to measure.
- @return integer Number of characters in the text.

local cut_chars(text, limit)

Cut text to at most limit UTF-8 characters without splitting a character.

- @param text string Text to cut.
- @param limit integer Maximum number of characters to keep.
- @return string Text with at most limit characters.

local secret_marker(match)

Return a redaction marker for a credential-shaped match, or the match itself.

- @param match string Candidate match starting at a credential prefix.
- @return string Redaction marker for long matches, otherwise the original match.

local redact(text)

Replace credential-looking substrings with a redaction marker.

- @param text string Text to clean.
- @return string Text without credential shapes.

local error_excerpt(raw)

Shorten and clean a host error value before showing it to the user.

- @param raw unknown Error value raised by the host or by the runtime.
- @return string Single-line excerpt without credentials.

local iso_utc(ms)

Format unix milliseconds as an ISO-8601 UTC timestamp.

- @param ms integer Unix time in milliseconds.
- @return string Timestamp like "2026-12-23T12:00:00Z".

local now_ms()

Read the current unix time in milliseconds from the host clock.

- @return integer Unix time in milliseconds, or 0 without we.time.

local safe_tool_name(raw)

Sanitize a tool name used in a transcript marker.

- @param raw unknown Tool name from a tool_use content block.
- @return string Name limited to 64 safe characters or "unknown".

local message_text(content)

Extract plain text from a message content value.

- @param content unknown String or array of content blocks.
- @return string Text of the message; non-text blocks become short markers.

local max_messages()

Read the max_messages setting, clamped to the allowed range.

- @return integer Number of recent session messages to send to the model.

local validate_note(raw)

Validate the optional user note; invalid input raises a Lua error.

- @param raw unknown Note text assembled from the command arguments.
- @return string Trimmed note or an empty string.

local note_from_args(args)

Collect the note text from the command arguments.

- @param args table|nil Command payload with an args string[] from the host.
- @return string Validated note or an empty string.

local session_messages()

Read the current session messages through the host capability.

- @return unknown[] Session messages in chronological order.

local collect_entries(raw, limit)

Select the textual messages of a session for the summary request.

- @param raw unknown[] Session messages returned by session.messages.
- @param limit integer Maximum number of recent messages to keep.
- @return table[] Entries with role and text, oldest first.
- @return integer Number of textual messages in the whole session.

local transcript_text(entries)

Render the transcript sent to the model within the prompt budget.

- @param entries table[] Entries from collect_entries, oldest first.
- @return string Transcript text with "role: text" blocks.
- @return integer Number of messages included in the transcript.

local build_prompt(transcript, note)

Build the user prompt of the summary request.

- @param transcript string Transcript text produced by transcript_text.
- @param note string Validated user note or an empty string.
- @return string Prompt text for the model.

local complete_summary(transcript, note)

Ask the model for the session summary.

- @param transcript string Transcript text produced by transcript_text.
- @param note string Validated user note or an empty string.
- @return string Summary text without credential shapes.
- @return string Model reference reported by the host or an empty string.

local render_document(summary, note, stamp_ms, kept, total, model_ref)

Render the handoff.md document for the next session.

- @param summary string Summary text returned by the model.
- @param note string Validated and cleaned user note or an empty string.
- @param stamp_ms integer Generation time in unix milliseconds.
- @param kept integer Number of messages included in the summary request.
- @param total integer Number of textual messages in the session.
- @param model_ref string Model reference or an empty string.
- @return string Complete handoff document.

local write_file(content)

Write handoff.md through the host filesystem capability.

- @param content string Complete document to store.

local handoff_command(args)

Run the /handoff command: summarize the session and write handoff.md.

- @param args table|nil Command payload with an args string[] from the host.
- @return string Status line shown to the user.

register()

Register the handoff command with the host.

- @return table Registration with the handoff command.

invoke(name, args)

Dispatch host invocations to the command handler.

- @param name string Invocation name; "command:handoff" is handled here.
- @param args table|nil Arguments supplied by the host.
- @return string Command output or an unknown-invocation notice.

shutdown()

Release extension resources (none held).
