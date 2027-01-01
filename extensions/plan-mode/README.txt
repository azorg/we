Plan mode for read-only exploration

The plan-mode extension adds a read-only planning mode for the agent. While
plan mode is on, a Lua tool filter blocks every tool except a small allowlist
of read-only tools plus the extension's own plan_write; the model cannot
modify files, run shell commands, start subagents or call MCP/unknown tools
until the user explicitly leaves the mode or starts execution. The model
records an ordered plan with plan_write, the user controls the mode with
/plan, and the TUI shows plan progress in a widget above the editor.

Usage

- /plan toggles plan mode on/off; /plan on enters plan mode and resets
  the previous plan; /plan off restores full tool access; /plan execute
  starts executing the recorded steps with full tools; /plan clear drops
  the plan; /plan status prints the mode and numbered steps; /plan done N
  and /plan undone N mark or unmark step N.
- --plan starts in plan mode at the next session start.
- The model tool plan_write replaces the complete ordered plan while plan
  mode or execution is active: {"steps": [{"text": "Inspect files", "done":
  false}, ...]}. It returns the numbered list with [ ]/[x] markers.

While plan mode is on, the tool filter allows only read, grep, find,
ls, idx, web_search, web_fetch and plan_write. It blocks write,
edit, bash, agent (subagents), every mcp__* tool and unknown tools
fail-closed; bash is blocked because the filter sees tool names and masked
resources, not command arguments. /plan off or /plan execute is the only
way out of plan mode: the model has no tool that toggles it.

In plan mode the extension appends a short instruction block to the user
input through request_append("input", ...). In execution mode it appends
the remaining steps and asks the model to mark each completed step with a
[DONE:n] tag; the message_end hook scans assistant text for these tags
and updates the steps. When every step is done, execution finishes, the mode
switches off and a completion notice is shown.

State is stored in branch-aware session state under the plan-mode key
(we.session.state, permission session-state: true), so resuming or
forking a session keeps the matching branch's mode and steps. Without a
session the state stays in memory for the process. The widget above the
editor shows the mode/header and up to four steps (80 columns max); other
UI modes skip it and /plan status still works.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, permissions session-state   |
|               | and request-append: [input], plan_write tool, plan command,  |
|               | tool_call_before and lifecycle hooks, --plan flag            |
| main.lua      | Lua entry point: register(), invoke(), event(),              |
|               | request_append(), tool_call_before(), shutdown()             |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest is deny-by-default and requests only:

- session-state: true - branch-aware plan state in the current session;
- request-append: [input] - append plan/execution instructions to user
  input after masking;
- no filesystem, process, network, secret, model or agent access. The tool
  filter does not use UI and returns only pass or block.

Validation is fail-closed: a non-array or empty steps, missing or empty
text, non-boolean done, more than 30 steps, text over 200 characters or
an out-of-range step number raise an error and leave the stored plan
intact. A malformed persisted state is ignored leniently when restored.

Limitations

- The filter cannot inspect tool arguments, so bash is blocked entirely in
  plan mode; use the built-in read-only tools instead.
- Unknown extension or MCP tools are blocked in plan mode instead of
  requiring confirmation; there is no per-tool allowlist setting yet.
- Execution mode tracks progress only through [DONE:n] tags and
  plan_write done flags; it does not parse free-form plans from text.
- The widget shares the above slot with any other extension using it; only
  one widget can occupy a position at a time.

Automated checks

Run the Lua unit tests from the repository root:


make lua-test


The tests use in-memory session-state and UI stubs; they never write the
real session store.

Types

PlanStep

One plan step.

- @field text string Step description, 1..200 characters.
- @field done boolean True when the step is completed.

PlanSchema

Tool input schema for plan_write.

- @field type string JSON object type.
- @field properties table<string, unknown> Property schemas keyed by name.
- @field required string[] Required property names.

PlanWriteArgs

plan_write arguments supplied by the model.

- @field steps? PlanStep[] Complete replacement list; missing or non-array is an error.

PlanTool

plan_write registration descriptor.

- @field name string Host tool name.
- @field description string Tool usage shown to the model.
- @field schema PlanSchema JSON schema of the tool arguments.

PlanCommand

Plan command registration descriptor.

- @field name string Slash command name without the slash.
- @field description string Short command description shown in help.

PlanRegistration

Host bindings returned by register().

- @field tools PlanTool[] Registered tools.
- @field commands PlanCommand[] Registered commands.
- @field hooks string[] Lifecycle hook names that call event().

Constants and variables

local STATE_KEY

State key in branch-aware we.session.state.

- @type string

local MODE_OFF

Mode value: plan mode is off (normal tool access).

- @type string

local MODE_PLAN

Mode value: read-only exploration; write tools are blocked.

- @type string

local MODE_EXECUTE

Mode value: full tool access while executing the recorded plan.

- @type string

local MAX_STEPS

Maximum number of plan steps kept.

- @type integer

local MAX_TEXT_CHARS

Maximum characters in one plan step text.

- @type integer

local WIDGET_STEPS

Maximum number of steps shown in the TUI widget.

- @type integer

local WIDGET_LINE_CHARS

Maximum characters per widget line.

- @type integer

local WIDGET_POSITION

First widget slot, independent from the todo widget in the second slot.

- @type string

local PLAN_ALLOWED_TOOLS

Tool names allowed while plan mode is on. Everything else is blocked,
including bash (the filter sees no arguments), edit, write, agent and MCP
tools; unknown tools are blocked fail-closed.

- @type table<string, boolean>

local PLAN_CONTEXT

Context appended to user input while plan mode is on.

- @type string

local current_mode

Active mode of the current session: off, plan or execute.

- @type string

local current_steps

Recorded plan steps of the current session.

- @type PlanStep[]

local start_in_plan

Whether the --plan flag requested plan mode at the next session_start.

- @type boolean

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

local is_array(raw)

Check whether a table is a dense array without string keys.

- @param raw unknown Candidate sequence/cartesian value.
- @return boolean True for a table with only dense numeric keys 1..n.

local session_state_api()

Return the branch-aware session state API table when the host provides it.

- @return table|nil Session state API table or nil when unavailable.

local clone_steps(steps)

Clone plan steps into a plain JSON-compatible table.

- @param steps PlanStep[] Steps to clone.
- @return PlanStep[] Independent copy of the steps.

local snapshot()

Serialize the active state for we.session.state.

- @return table State table with mode and steps.

local load_session_state()

Read the persisted state from session state; errors mean no persisted state.

- @return table|nil Persisted state table or nil.

local save_session_state()

Persist the active state; unavailable session state keeps an in-memory
fallback, while other host errors propagate to the caller.

local restore_state(raw)

Rebuild current_mode/current_steps from raw persisted state leniently.

- @param raw unknown Persisted state table or nil.

local validate_steps(raw)

Validate and normalize plan_write steps; invalid input raises a Lua error.

- @param raw unknown Value passed as args.steps by the model.
- @return PlanStep[] Clean list ready to store.

local done_count()

Count completed steps.

- @return integer Number of completed steps in current_steps.

local format_steps(steps)

Render the numbered plan steps.

- @param steps PlanStep[] Steps to render.
- @return string Lines with "[ ]"/"[x]" markers or "No plan steps.".

local format_status()

Format the /plan status output for the current mode and steps.

- @return string Human-readable mode and step summary.

local widget_text()

Build the compact TUI widget text for the current state.

- @return string Widget text or an empty string when the mode is off.

local refresh_widget()

Update the TUI widget above the editor; UI-less runs skip it silently.

local notify(text)

Show a short TUI notice; UI-less runs skip it silently.

- @param text string Notice text.

local enter_plan_mode()

Enter plan mode, resetting any previous plan.

- @return string Command confirmation text.

local leave_plan_mode()

Leave plan or execute mode; draft or completed steps stay for status.

- @return string Command confirmation text.

local finish_if_complete()

Finish execution when every step is marked done.

- @return boolean True when the plan completed and the mode switched off.

local plan_write(args)

Replace the plan steps from the model tool call.

- @param args PlanWriteArgs Tool arguments with the complete list.
- @return string Numbered list confirmation for the model.

local mark_step(action, raw_index)

Validate and apply a done/undone command for one step index.

- @param action string "done" or "undone".
- @param raw_index unknown Step index supplied by the command.
- @return string Command output after the change.

local plan_command(args)

Execute the /plan command against the active session state.

- @param args table Command payload with args string[] from the host.
- @return string Command output shown to the user.

local set_plan_flag(args)

Set the --plan flag so the next session_start enters plan mode.

- @param args table Flag payload with name and value.
- @return boolean True when the flag was applied.

event(name, payload)

Handle lifecycle hooks: restore/refresh state and track [DONE:n] markers.

- @param name string Lifecycle hook name.
- @param payload table|nil Event payload; session_start and message_end carry data.

request_append(stage, data)

Append mode instructions to the user input before a request is built.
The host passes only stages declared in permissions.request-append.

- @param stage string Request stage name (input, context, session_before_compact).
- @param data table|nil Stage metadata supplied by the host.
- @return table|nil Append payload or nil when no context is needed.

tool_call_before(call)

Synchronous tool filter: block every non-read-only tool while plan mode is on.

- @param call table|nil Tool call copy with id, tool and masked resource; no input.
- @return table Decision table with the single action field.

register()

Set the --plan flag handler and register the plan_write tool, /plan
command and lifecycle hooks.

- @return PlanRegistration Host bindings for the tool, command, flag and hooks.

invoke(name, args)

Dispatch tool, command, flag and renderer invocations from the host.

- @param name string Host invocation name (plan_write, command:plan, flag:plan).
- @param args table|nil Arguments supplied by the host.
- @return string|boolean|table Tool/command output or invocation result.

shutdown()

Release extension resources (none held).
