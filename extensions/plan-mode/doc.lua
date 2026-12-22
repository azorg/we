-- File: "doc.lua"

--[[
# Plan mode for read-only exploration

The `plan-mode` extension adds a read-only planning mode for the agent. While
plan mode is on, a Lua tool filter blocks every tool except a small allowlist
of read-only tools plus the extension's own `plan_write`; the model cannot
modify files, run shell commands, start subagents or call MCP/unknown tools
until the user explicitly leaves the mode or starts execution. The model
records an ordered plan with `plan_write`, the user controls the mode with
`/plan`, and the TUI shows plan progress in a widget above the editor.

## Usage

- `/plan` toggles plan mode on/off; `/plan on` enters plan mode and resets
  the previous plan; `/plan off` restores full tool access; `/plan execute`
  starts executing the recorded steps with full tools; `/plan clear` drops
  the plan; `/plan status` prints the mode and numbered steps; `/plan done N`
  and `/plan undone N` mark or unmark step N.
- `--plan` starts in plan mode at the next session start.
- The model tool `plan_write` replaces the complete ordered plan while plan
  mode or execution is active: `{"steps": [{"text": "Inspect files", "done":
  false}, ...]}`. It returns the numbered list with `[ ]`/`[x]` markers.

While plan mode is on, the tool filter allows only `read`, `grep`, `find`,
`ls`, `idx`, `web_search`, `web_fetch` and `plan_write`. It blocks `write`,
`edit`, `bash`, `agent` (subagents), every `mcp__*` tool and unknown tools
fail-closed; `bash` is blocked because the filter sees tool names and masked
resources, not command arguments. `/plan off` or `/plan execute` is the only
way out of plan mode: the model has no tool that toggles it.

In plan mode the extension appends a short instruction block to the user
input through `request_append("input", ...)`. In execution mode it appends
the remaining steps and asks the model to mark each completed step with a
`[DONE:n]` tag; the `message_end` hook scans assistant text for these tags
and updates the steps. When every step is done, execution finishes, the mode
switches off and a completion notice is shown.

State is stored in branch-aware session state under the `plan-mode` key
(`we.session.state`, permission `session-state: true`), so resuming or
forking a session keeps the matching branch's mode and steps. Without a
session the state stays in memory for the process. The widget above the
editor shows the mode/header and up to four steps (80 columns max); other
UI modes skip it and `/plan status` still works.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, permissions `session-state` and `request-append: [input]`, `plan_write` tool, `plan` command, `tool_call_before` and lifecycle hooks, `--plan` flag |
| `main.lua` | Lua entry point: `register()`, `invoke()`, `event()`, `request_append()`, `tool_call_before()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest is deny-by-default and requests only:

- `session-state: true` - branch-aware plan state in the current session;
- `request-append: [input]` - append plan/execution instructions to user
  input after masking;
- no filesystem, process, network, secret, model or agent access. The tool
  filter does not use UI and returns only `pass` or `block`.

Validation is fail-closed: a non-array or empty `steps`, missing or empty
`text`, non-boolean `done`, more than 30 steps, text over 200 characters or
an out-of-range step number raise an error and leave the stored plan
intact. A malformed persisted state is ignored leniently when restored.

## Limitations

- The filter cannot inspect tool arguments, so `bash` is blocked entirely in
  plan mode; use the built-in read-only tools instead.
- Unknown extension or MCP tools are blocked in plan mode instead of
  requiring confirmation; there is no per-tool allowlist setting yet.
- Execution mode tracks progress only through `[DONE:n]` tags and
  `plan_write` done flags; it does not parse free-form plans from text.
- The widget shares the `above` slot with any other extension using it; only
  one widget can occupy a position at a time.

## Automated checks

Run the Lua unit tests from the repository root:

```sh
make lua-test
```

The tests use in-memory session-state and UI stubs; they never write the
real session store.
]]

-- EOF: "doc.lua"
