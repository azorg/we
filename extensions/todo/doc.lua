-- File: "doc.lua"

--[[
# Todo list for the current session

The `todo` extension gives the model a `todo_write` tool and the user a
`/todo` command, plus a compact widget above the TUI editor. It keeps a
short, ordered list of tasks for the active session so long tasks stay
visible across steps: the model replaces the list with `todo_write`, while
`/todo` inspects and edits it manually.

## Usage

Model tool `todo_write` takes the full list every time:

```json
{"todos": [{"text": "Fix parser edge case", "done": false},
           {"text": "Add regression test", "done": true}]}
```

The tool returns the numbered list with `[ ]`/`[x]` markers and updates the
widget. Keep the list current as work progresses: call `todo_write` again
with the complete list, set `done: true` for finished items, and pass an
empty `todos` array to clear the list when the work is complete or
abandoned. Do not leave stale unchecked items after a task.

To make this hard to miss, the extension gives the model a short reminder
in every `todo_write` result (while items are open, and when all are done)
and injects a short reminder into the request context copy while any item
remains open (`permissions.request-append: [context]`). The reminder says
to update the complete list only when it changes: mark finished items
`done=true` and clear the list with `todos=[]` when the work is done. If
nothing changed, continue working without another tool call. The context
reminder disappears as soon as no open items remain. The
user command accepts:

- `/todo` or `/todo list` - show the numbered list of the session;
- `/todo add <text>` - append a pending item;
- `/todo done <N>` and `/todo undone <N>` - mark item N done or pending;
- `/todo rm <N>` - remove item N;
- `/todo clear` - remove every item of the session.

The list belongs to the current session: `session_start` and
`session_info_changed` select the storage key `todos:<session_id>` (or
`todos:default` when the host has no session id), so a resumed session or
a session switch shows the matching list. Items are stored through
`we.storage` in `~/.we/ext-state/todo.json` (mode 0600), so a resumed
session shows its saved list again. `/todo clear` stores an empty list.

The TUI widget above the editor shows the list summary and up to four
items; other UI modes simply skip the widget. Items are plain text up to
200 characters, at most 50 items per session.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, `storage` and `request-append` permissions, `todo_write` tool, `todo` command, session hooks |
| `main.lua` | Lua entry point: `register()`, `invoke()`, `request_append()`, `event()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest is deny-by-default and requests only per-extension storage and
a transient context reminder:

- `storage: true` - the session todo list in `~/.we/ext-state/todo.json`;
- `request-append: [context]` - a short reminder while open items remain;
- no filesystem, network, process, secret, model or agent access.

Validation is fail-closed: a non-array `todos` value, a missing or empty
`text`, a non-boolean `done`, a list over 50 items or a command with an
out-of-range item number raise an error and leave the stored list intact.

## Limitations

- The base Lua sandbox has no clock, so items carry no timestamps.
- Todo state is a per-session key in extension storage, not a branch-aware
  session entry: forking or importing a session does not copy its list,
  and `we` storage has no delete-key operation (clearing writes an empty
  list).
- Manual editing commands are text-only; there is no interactive picker
  inside `/todo`.
- The widget is updated on tool calls, commands and session hooks
  (`session_start`, `session_info_changed`); it is cleared on
  `session_shutdown`.

## Automated checks

Run the Lua unit tests from the repository root:

```sh
make lua-test
```

The extension values exercise registration, both invocation paths, session
isolation, validation failures and widget updates with in-memory host
stubs; they never touch the real storage directory.
]]

-- EOF: "doc.lua"
