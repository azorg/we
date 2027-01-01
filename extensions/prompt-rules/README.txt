Project prompt rules from .we/rules.md

The prompt-rules extension adds a plain-text project rules file to the
request the model sees. It uses the request_append hook at the context
stage: the header and the sanitized rules are appended to the per-step
request copy as user context, not to the system instructions and not to the
session history. The model reads the rules on every request without the file
being saved into the conversation again.

The /rules command inspects the settings and the rules file without
modifying anything.

Rules file format

The rules come from the workspace file .we/rules.md:

- plain UTF-8 text; Markdown is fine because the file is passed through
  as text, not parsed or executed;
- CRLF and lone CR line endings are normalized to \n;
- NUL bytes, C0/C1 control characters (except tab and newline) and invalid
  UTF-8 bytes are dropped before the text reaches the model;
- leading and trailing whitespace is trimmed;
- text over the max_bytes limit is cut on a UTF-8 character boundary and a
  final [truncated] line is added inside that limit.

The final addition is:


<header>

<sanitized rules>


The default header is Project rules (follow unless they conflict with system
instructions):. The whole addition is capped at 30000 bytes including the
header, which keeps it below the host per-stage limit of 32 KiB with the
extension attribution label.

Behavior

- Only the context stage is requested (request-append: [context]); other
  stages are ignored even if the host asks.
- The text goes into the transient request copy as a user message; it is
  never written to the session history and never replaces the system prompt.
- Fail-open for the agent: a missing or unreadable .we/rules.md, an empty
  or whitespace-only file, enabled = false or any internal Lua error make
  request_append return nil, so request preparation continues without
  rules. The function itself never raises.
- No side effects: the hook only reads settings and the rules file. The
  preview of a request also calls it and sees the same result.
- Rules text, header and settings are never logged, written to storage or
  sent anywhere except the model request built by the host.

Settings

+-----------+---------+---------------------+-----------------+----------------+
| Key       | Type    | Default             | Range           | Purpose        |
+-----------+---------+---------------------+-----------------+----------------+
| enabled   | boolean | true                | -               | Add the rules  |
|           |         |                     |                 | to the context |
|           |         |                     |                 | copy of each   |
|           |         |                     |                 | request        |
| max_bytes | integer | 16000               | 256..30000      | Maximum size   |
|           |         |                     |                 | in bytes of    |
|           |         |                     |                 | the sanitized  |
|           |         |                     |                 | rules text     |
| header    | string  | Project rules       | up to 200       | Header line    |
|           |         | (follow unless they | characters      | placed before  |
|           |         | conflict with       |                 | the rules      |
|           |         | system              |                 |                |
|           |         | instructions):      |                 |                |
+-----------+---------+---------------------+-----------------+----------------+

Settings are read only through we.settings.get; the extension has no
settings-write permission. Invalid values fall back to the default:
max_bytes must be an integer within 256..30000, and header must be a
single line of valid UTF-8 without control characters and at most 200
characters after trimming (empty, multiline, control-character, invalid UTF-8
or over-long values are replaced by the default header).

Command

- /rules or /rules status - show enabled, max_bytes, the effective
  header and the file state: present, N bytes, present, empty, missing
  or unavailable;
- /rules show - print the sanitized file content, at most the first 2000
  characters, with a [truncated] line when cut; read errors are reported
  without raising;
- /rules path - print .we/rules.md.

An unknown action raises a command error. The command never writes, creates
or deletes files.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, request-append: [context],  |
|               | fs.read: [.we/rules.md], rules command and config schema     |
| main.lua      | Lua entry point: request_append(), register(), invoke()      |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest is deny-by-default and requests only:

- request-append: [context] - append plain user text to the request copy
  of the current step; the host owns roles, attribution, redaction and the
  32 KiB per-stage limit;
- fs.read: [.we/rules.md] - read exactly one file inside the workspace;
- no fs.write, exec, net, secrets, storage, session-state,
  settings-write, ui, model or log access, and no tools or hooks.

The returned addition contains only the append field with valid UTF-8 text
and no NUL bytes; an unexpected result or Lua error in the hook is treated
by the host as a failed request preparation, which is why every failure
inside the extension returns nil instead of raising.

Limitations

- Only the context stage is supported; the rules are not added to input
  history entries and not to session_before_compact instructions.
- The rules are context, not a system prompt replacement: they do not
  override system instructions or tool permissions, and a conflicting rule
  may be ignored by the model.
- One fixed file path .we/rules.md; there are no per-directory or remote
  rule sources, no includes and no caching between requests.
- A file larger than the host fs.read result limit (1 MiB by default)
  cannot be read; the hook treats that read error as no rules.
- Truncation is byte-bounded, so rules beyond the limit are silently
  dropped in favour of the first part; the [truncated] marker is the only
  signal in the request.

Automated checks

Run the Lua unit tests and documentation generation from the repository
root:


go run ./tools/luatest extensions/prompt-rules
go run ./tools/luadoc extensions/prompt-rules
go run ./cmd/we ext lint extensions/prompt-rules


The tests use in-memory we.settings and we.fs stubs; they never touch
the real workspace or read a real rules file.

Types

RulesSettings

Effective extension settings after validation and fallbacks.

- @field enabled boolean True when the context addition is allowed.
- @field max_bytes integer Maximum sanitized rules text size in bytes.
- @field header string Validated single-line header placed before the rules.

Constants and variables

local RULES_PATH

Project rules file path relative to the workspace root.

- @type string

local COMMAND_NAME

Command name registered with the host.

- @type string

local SETTING_ENABLED

Manifest setting key: switch the context addition on or off.

- @type string

local SETTING_MAX_BYTES

Manifest setting key: maximum rules text size in bytes.

- @type string

local SETTING_HEADER

Manifest setting key: header line placed before the rules.

- @type string

local DEFAULT_MAX_BYTES

Default maximum size of the sanitized rules text in bytes.

- @type integer

local MIN_MAX_BYTES

Smallest accepted max_bytes setting value.

- @type integer

local MAX_MAX_BYTES

Largest accepted max_bytes setting value.

- @type integer

local MAX_HEADER_CHARS

Maximum length of the header setting in UTF-8 characters.

- @type integer

local DEFAULT_HEADER

Default header line placed before the project rules.

- @type string

local MAX_APPEND_BYTES

Hard limit of one append result in bytes, including the header.

- @type integer

local TRUNCATED_SUFFIX

Marker appended when the rules or the /rules show preview was cut.

- @type string

local SHOW_MAX_CHARS

Maximum number of characters shown by /rules show.

- @type integer

local MAX_CONCAT_PIECES

Maximum number of pieces joined in one table.concat call; larger tables
would overflow the restricted Lua stack.

- @type integer

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local utf8_decode(text, index)

Decode one UTF-8 sequence starting at a byte index.

- @param text string Text to scan.
- @param index integer Byte index of the first byte of the sequence.
- @return integer|nil Next byte index after the sequence, or nil when invalid.
- @return integer|nil Code point value of the sequence, or nil when invalid.

local clean_text(raw)

Normalize line endings and drop invalid UTF-8 bytes and control
characters except tab and newline.

- @param raw unknown Text to sanitize; non-strings become an empty string.
- @return string Sanitized text with only valid UTF-8 characters.

local cut_utf8_bytes(text, limit)

Cut valid UTF-8 text to at most a byte limit without splitting a character.

- @param text string Valid UTF-8 text.
- @param limit integer Maximum number of bytes to keep.
- @return string Text of at most limit bytes without a broken sequence.

local cut_chars(text, limit)

Cut valid UTF-8 text to at most a character limit.

- @param text string Valid UTF-8 text.
- @param limit integer Maximum number of characters to keep.
- @return string Text of at most limit characters.
- @return boolean True when characters were dropped.

local char_count(text)

Count UTF-8 characters in validated text; continuation bytes are skipped.

- @param text string Valid UTF-8 text.
- @return integer Number of characters in the text.

local read_setting(key)

Read one manifest setting; settings errors mean a missing value.

- @param key string Setting key declared in the manifest config schema.
- @return unknown Setting value or nil when unreadable.

local effective_settings()

Read and validate every setting, falling back to defaults on bad values.

- @return RulesSettings Effective settings used by request_append and /rules.

local read_rules()

Read the project rules file through we.fs.read without raising errors.

- @return string|nil Raw file content, or nil when unavailable.
- @return string Presence status: present, missing or unavailable.

local build_append()

Build the append text for the context stage, or nil when there is none.

- @return string|nil Sanitized text of at most MAX_APPEND_BYTES, or nil.

local rules_status()

Format the /rules status output for the settings and the rules file.

- @return string Status lines with settings, header and file state.

local rules_show()

Format the /rules show preview with bounded, sanitized file content.

- @return string File preview or a short notice without file content.

local rules_command(args)

Execute the /rules command against the rules file and settings.

- @param args table|nil Command payload with args string[] from the host.
- @return string Command output shown to the user.

request_append(stage, data)

Add the project rules only to the context copy of the current request.
Never raises: missing or unreadable files and Lua errors mean no change.

- @param stage string Permitted stage name supplied by the host.
- @param data table|nil Stage metadata (step, messages); never the history.
- @return table|nil Table with only the append field, or nil for no change.

register()

Register the /rules command.

- @return table Host bindings with the command and no tools or hooks.

invoke(name, args)

Dispatch command invocations from the host.

- @param name string Host invocation name (command:rules).
- @param args table|nil Arguments supplied by the host.
- @return string Command output text.
