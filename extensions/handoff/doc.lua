-- File: "doc.lua"

--[[
# Session handoff note for the next session

The `handoff` extension closes a working session with a short note for the
next one. The `/handoff` command reads the current session messages
(`we.session.messages`), asks the active model for a compact summary
(`we.model.complete`) and writes the result to `handoff.md` in the workspace
(`we.fs.write`). The next session can start by reading that file instead of
the whole transcript.

## Usage

- `/handoff` - summarize the session and write `handoff.md`;
- `/handoff <text>` - the same, plus a free-form note (up to 500 characters,
  no control characters) stored in the `Note from the user` section.

The command returns one status line with the file name, how many messages
were summarized and the document size.

What is sent to the model: the last `max_messages` textual messages of the
current session (default 40, setting range 1..200), oldest first, in the
form `role: text`, newest messages kept when the transcript budget of 40000
characters is exceeded; one message keeps at most 4000 characters. Only the
`user` and `assistant` roles are considered. Message content is either a
string or an array of content blocks: `text` blocks contribute their text,
`tool_use`/`tool_result`/`image` blocks become short markers such as
`[tool: read]`, and `thinking` blocks are skipped. The request carries the
system instruction and `max_tokens` (1500) so the summary stays short.

The written document is plain Markdown:

```markdown
# Session handoff

- generated: 2026-12-22T09:20:00Z
- generated_ms: 1797931200000
- messages: 12 of 20
- model: openai/gpt-4o-mini

## Note from the user

<note, when given>

## Summary

<model summary>
```

The `generated` field comes from `we.time.unix_ms()` and is formatted in UTC
inside Lua, because the sandbox has no `os` library.

## Settings

| Setting | Type | Default | Range | Purpose |
|---|---|---|---|---|
| `max_messages` | integer | 40 | 1..200 | How many recent session messages are sent to the model |

The extension only reads its settings through `we.settings.get`, so
`permissions.settings-write` is not requested; without `we.settings` the
default is used.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, `model` permission, `fs.write` for `handoff.md`, `handoff` command, `max_messages` setting |
| `main.lua` | Lua entry point: `register()`, `invoke()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest is deny-by-default and requests only:

- `model: true` - `we.model.complete` for the summary; the host applies its
  own redaction and provider settings, and the extension sends no API keys;
- `fs.write: [handoff.md]` - a single relative path inside the workspace;
- no `fs.read`, `exec`, `net`, `storage`, `secrets`, `ui` or `settings-write`
  access, and no tools or hooks.

Credential-shaped substrings are replaced with `[redacted]` before the text
reaches the model, `handoff.md` or the user: `Bearer <token>`, `sk-...`,
`ghp_`/`gho_`/`ghu_`/`ghs_`/`ghr_`, `github_pat_`, `AKIA...`, `AIza...`,
`xox?-...` and JWT tokens (`eyJ...`). A match counts as a secret only when it
starts at a word boundary and is at least 16 characters long, so ordinary
words such as `task-manager` stay intact. Host error values are additionally
stripped of control characters, of `file.lua:LINE:` prefixes and cut to 200
characters, so a failure never echoes a long or multiline provider message.

Validation is fail-closed: a note over 500 characters, a note with control
characters, a summary over 8000 characters, a document over 1 MiB, a model
call failure, a write failure or a session read failure raise an error and
leave an existing `handoff.md` untouched. An empty session (no `user` or
`assistant` text) is reported as an error instead of writing an empty file.

## Limitations

- The note is a single line: `/handoff <text>` joins the command arguments
  with spaces, and multi-line notes are rejected as control characters.
- There is no summary caching, no preview and no confirmation dialog: one
  invocation is one model request plus one write.
- The summary is written as `handoff.md` in the workspace root; the path is
  fixed and not configurable, so parallel sessions in one workspace
  overwrite each other.
- The summary size limit (8000 characters) is reached before the 1 MiB file
  guard, which stays as a safety net for the host `fs.write` limit.
- `thinking` blocks and tool arguments are intentionally not sent to the
  model, so the summary cannot quote tool output or hidden reasoning.

## Automated checks

Run the Lua unit tests from the repository root:

```sh
make lua-test
```

The tests use in-memory `we.session`, `we.model`, `we.fs` and `we.time`
stubs; they never call a real model or touch the filesystem.
]]

-- EOF: "doc.lua"
