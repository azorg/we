-- File: "doc.lua"

--[[
# Project prompt rules from .we/rules.md

The `prompt-rules` extension adds a plain-text project rules file to the
request the model sees. It uses the `request_append` hook at the `context`
stage: the header and the sanitized rules are appended to the per-step
request copy as user context, not to the system instructions and not to the
session history. The model reads the rules on every request without the file
being saved into the conversation again.

The `/rules` command inspects the settings and the rules file without
modifying anything.

## Rules file format

The rules come from the workspace file `.we/rules.md`:

- plain UTF-8 text; Markdown is fine because the file is passed through
  as text, not parsed or executed;
- CRLF and lone CR line endings are normalized to `\n`;
- NUL bytes, C0/C1 control characters (except tab and newline) and invalid
  UTF-8 bytes are dropped before the text reaches the model;
- leading and trailing whitespace is trimmed;
- text over the `max_bytes` limit is cut on a UTF-8 character boundary and a
  final `[truncated]` line is added inside that limit.

The final addition is:

```text
<header>

<sanitized rules>
```

The default header is `Project rules (follow unless they conflict with system
instructions):`. The whole addition is capped at 30000 bytes including the
header, which keeps it below the host per-stage limit of 32 KiB with the
extension attribution label.

## Behavior

- Only the `context` stage is requested (`request-append: [context]`); other
  stages are ignored even if the host asks.
- The text goes into the transient request copy as a user message; it is
  never written to the session history and never replaces the system prompt.
- Fail-open for the agent: a missing or unreadable `.we/rules.md`, an empty
  or whitespace-only file, `enabled = false` or any internal Lua error make
  `request_append` return `nil`, so request preparation continues without
  rules. The function itself never raises.
- No side effects: the hook only reads settings and the rules file. The
  preview of a request also calls it and sees the same result.
- Rules text, header and settings are never logged, written to storage or
  sent anywhere except the model request built by the host.

## Settings

| Key | Type | Default | Range | Purpose |
|---|---|---|---|---|
| `enabled` | boolean | `true` | - | Add the rules to the context copy of each request |
| `max_bytes` | integer | `16000` | 256..30000 | Maximum size in bytes of the sanitized rules text |
| `header` | string | `Project rules (follow unless they conflict with system instructions):` | up to 200 characters | Header line placed before the rules |

Settings are read only through `we.settings.get`; the extension has no
`settings-write` permission. Invalid values fall back to the default:
`max_bytes` must be an integer within 256..30000, and `header` must be a
single line of valid UTF-8 without control characters and at most 200
characters after trimming (empty, multiline, control-character, invalid UTF-8
or over-long values are replaced by the default header).

## Command

- `/rules` or `/rules status` - show `enabled`, `max_bytes`, the effective
  header and the file state: `present, N bytes`, `present, empty`, `missing`
  or `unavailable`;
- `/rules show` - print the sanitized file content, at most the first 2000
  characters, with a `[truncated]` line when cut; read errors are reported
  without raising;
- `/rules path` - print `.we/rules.md`.

An unknown action raises a command error. The command never writes, creates
or deletes files.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, `request-append: [context]`, `fs.read: [.we/rules.md]`, `rules` command and config schema |
| `main.lua` | Lua entry point: `request_append()`, `register()`, `invoke()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest is deny-by-default and requests only:

- `request-append: [context]` - append plain user text to the request copy
  of the current step; the host owns roles, attribution, redaction and the
  32 KiB per-stage limit;
- `fs.read: [.we/rules.md]` - read exactly one file inside the workspace;
- no `fs.write`, `exec`, `net`, `secrets`, `storage`, `session-state`,
  `settings-write`, `ui`, `model` or `log` access, and no tools or hooks.

The returned addition contains only the `append` field with valid UTF-8 text
and no NUL bytes; an unexpected result or Lua error in the hook is treated
by the host as a failed request preparation, which is why every failure
inside the extension returns `nil` instead of raising.

## Limitations

- Only the `context` stage is supported; the rules are not added to `input`
  history entries and not to `session_before_compact` instructions.
- The rules are context, not a system prompt replacement: they do not
  override system instructions or tool permissions, and a conflicting rule
  may be ignored by the model.
- One fixed file path `.we/rules.md`; there are no per-directory or remote
  rule sources, no includes and no caching between requests.
- A file larger than the host `fs.read` result limit (1 MiB by default)
  cannot be read; the hook treats that read error as no rules.
- Truncation is byte-bounded, so rules beyond the limit are silently
  dropped in favour of the first part; the `[truncated]` marker is the only
  signal in the request.

## Automated checks

Run the Lua unit tests and documentation generation from the repository
root:

```sh
go run ./tools/luatest extensions/prompt-rules
go run ./tools/luadoc extensions/prompt-rules
go run ./cmd/we ext lint extensions/prompt-rules
```

The tests use in-memory `we.settings` and `we.fs` stubs; they never touch
the real workspace or read a real rules file.
]]

-- EOF: "doc.lua"
