Todo list for the current session

The todo extension gives the model a todo_write tool and the user a
/todo command, plus a compact widget above the TUI editor. It keeps a
short, ordered list of tasks for the active session so long tasks stay
visible across steps: the model replaces the list with todo_write, while
/todo inspects and edits it manually.

Usage

Model tool todo_write takes the full list every time:


{"todos": [{"text": "Fix parser edge case", "done": false},
           {"text": "Add regression test", "done": true}]}


The tool returns the numbered list with [ ]/[x] markers and updates the
widget. Keep the list current as work progresses: call todo_write again
with the complete list, set done: true for finished items, and pass an
empty todos array to clear the list when the work is complete or
abandoned. Do not leave stale unchecked items after a task.

To make this hard to miss, the extension gives the model a short reminder
in every todo_write result (while items are open, and when all are done)
and injects a short reminder into the request context copy while any item
remains open (permissions.request-append: [context]). The reminder says
to update the complete list only when it changes: mark finished items
done=true and clear the list with todos=[] when the work is done. If
nothing changed, continue working without another tool call. The context
reminder disappears as soon as no open items remain. The
user command accepts:

- /todo or /todo list - show the numbered list of the session;
- /todo add <text> - append a pending item;
- /todo done <N> and /todo undone <N> - mark item N done or pending;
- /todo rm <N> - remove item N;
- /todo clear - remove every item of the session.

The list belongs to the current session: session_start and
session_info_changed select the storage key todos:<session_id> (or
todos:default when the host has no session id), so a resumed session or
a session switch shows the matching list. Items are stored through
we.storage in ~/.we/ext-state/todo.json (mode 0600), so a resumed
session shows its saved list again. /todo clear stores an empty list.

The TUI widget above the editor shows the list summary and up to four
items; other UI modes simply skip the widget. Items are plain text up to
200 characters, at most 50 items per session.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, storage and request-append  |
|               | permissions, todo_write tool, todo command, session hooks    |
| main.lua      | Lua entry point: register(), invoke(), request_append(),     |
|               | event(), shutdown()                                          |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest is deny-by-default and requests only per-extension storage and
a transient context reminder:

- storage: true - the session todo list in ~/.we/ext-state/todo.json;
- request-append: [context] - a short reminder while open items remain;
- no filesystem, network, process, secret, model or agent access.

Validation is fail-closed: a non-array todos value, a missing or empty
text, a non-boolean done, a list over 50 items or a command with an
out-of-range item number raise an error and leave the stored list intact.

Limitations

- The base Lua sandbox has no clock, so items carry no timestamps.
- Todo state is a per-session key in extension storage, not a branch-aware
  session entry: forking or importing a session does not copy its list,
  and we storage has no delete-key operation (clearing writes an empty
  list).
- Manual editing commands are text-only; there is no interactive picker
  inside /todo.
- The widget is updated on tool calls, commands and session hooks
  (session_start, session_info_changed); it is cleared on
  session_shutdown.

Automated checks

Run the Lua unit tests from the repository root:


make lua-test


The extension values exercise registration, both invocation paths, session
isolation, validation failures and widget updates with in-memory host
stubs; they never touch the real storage directory.

Types

TodoItem

One stored todo item.

- @field text string Task text, 1..200 characters.
- @field done boolean True when the task is completed.

TodoSchema

Tool input schema for todo_write.

- @field type string JSON object type.
- @field properties table<string, unknown> Property schemas keyed by name.
- @field required string[] Required property names.

TodoWriteArgs

todo_write arguments supplied by the model.

- @field todos? TodoItem[] Complete replacement list; missing or non-array is an error.

TodoTool

todo_write registration descriptor.

- @field name string Host tool name.
- @field description string Tool usage shown to the model.
- @field schema TodoSchema JSON schema of the tool arguments.

TodoCommand

todo command registration descriptor.

- @field name string Slash command name without the slash.
- @field description string Short command description shown in help.

TodoRegistration

Host bindings returned by register().

- @field tools TodoTool[] Registered tools.
- @field commands TodoCommand[] Registered commands.
- @field hooks string[] Lifecycle hook names that call event().

Constants and variables

local DEFAULT_SESSION

Default storage namespace when the host reports no session id.

- @type string

local MAX_ITEMS

Maximum number of items kept per session.

- @type integer

local MAX_TEXT_CHARS

Maximum characters in one todo text.

- @type integer

local WIDGET_ITEMS

Maximum number of items shown in the TUI widget.

- @type integer

local WIDGET_LINE_CHARS

Maximum characters per widget item line.

- @type integer

local WIDGET_POSITION

Second widget slot, displayed above the editor without replacing plan mode.

- @type string

local UNCHANGED_GUIDANCE

Guidance shared by both reminders to avoid prompting redundant writes.

- @type string

local TOOL_REMINDER_OPEN

Short reminder appended to a todo_write result while items remain open.

- @type string

local TOOL_REMINDER_DONE

Short reminder appended to a todo_write result after all items are done.

- @type string

local CONTEXT_REMINDER

Short reminder injected into the request context while items remain open.

- @type string

local active_session

Session id of the active session from session_start.

- @type string

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local overflow_at(text, limit)

Find the first byte beyond a UTF-8 character limit by counting leading bytes.

- @param text string UTF-8 text.
- @param limit integer Maximum number of code points.
- @return integer|nil Byte offset of the first excess character, or nil if all fit.

local storage_key(session)

Build the storage key of one session todo list.

- @param session string Session namespace returned by session_start.
- @return string Storage key for the session list.

local payload_session(payload, fallback)

Resolve the session namespace from a hook payload.

- @param payload table|nil Hook payload that may carry session_id.
- @param fallback string Namespace used when session_id is absent.
- @return string Session namespace for storage.

local load_items(session)

Load and sanitize the stored todo list of one session.
Storage or decoding errors are treated as an empty list.

- @param session string Session namespace returned by session_start.
- @return TodoItem[] List of valid stored items in order.

local save_items(session, items)

Persist the todo list of one session; storage errors raise a Lua error.

- @param session string Session namespace returned by session_start.
- @param items TodoItem[] List to store as the complete session list.

local format_items(items)

Render the numbered list returned by the tool and the command.

- @param items TodoItem[] List to render.
- @return string Text with "[ ]"/"[x]" markers, or "No todos.".

local open_count(items)

Count items that are not marked done.

- @param items TodoItem[] List to inspect.
- @return integer Number of open items.

local format_tool_result(items)

Build the todo_write result with a short closing reminder.

- @param items TodoItem[] List written by the model.
- @return string Numbered list and reminder text.

local widget_text(items)

Build the compact TUI widget text for one list.

- @param items TodoItem[] List to show.
- @return string Widget text or an empty string for an empty list.

local update_widget(items)

Update the TUI widget above the editor; UI-less runs skip it silently.

- @param items TodoItem[] List to display.

local validate_items(raw)

Validate and normalize the todo_write array; invalid input raises a Lua error.

- @param raw unknown Value passed as args.todos by the model.
- @return TodoItem[] Clean list ready to store.

local todo_write(args)

Replace the active session todos from the model tool call.

- @param args TodoWriteArgs Tool arguments with the complete list.
- @return string Numbered list confirmation for the model.

local todo_command(args)

Execute the /todo command against the active session list.

- @param args table Command payload with args string[] from the host.
- @return string Command output shown to the user.

request_append(stage, data)

Append a short reminder while TODO items remain open.

- @param stage string Request stage supplied by the host.
- @param data table|nil Stage metadata supplied by the host.
- @return table|nil Append payload with the reminder, or nil when all done.

register()

Register the todo_write tool, /todo command and session hooks.

- @return TodoRegistration Host bindings for the tool, command and hooks.

invoke(name, args)

Dispatch tool and command invocations from the host.

- @param name string Tool name or command:<command> name.
- @param args table Arguments supplied by the host.
- @return string Tool or command text output.

event(name, payload)

Handle lifecycle hooks: select the session list and refresh the widget.

- @param name string Lifecycle hook name.
- @param payload TodoWriteArgs|table|nil Event payload; session_id selects the list.

shutdown()

Release extension resources (none held).
