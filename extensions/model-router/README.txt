Model router /router

The model-router extension is a pilot routing layer built on the Lua model
API (we.model.list, we.model.current, we.model.select) introduced for
model routing. It lets the user inspect the configured models, switch the
active model, name two roles (a fast and a strong model), and enable an
automatic route that picks a model from the prompt length. Runtime choices
are kept per branch in we.session.state; the extension settings in
~/.we/ext-config/model-router.yaml stay read-only and act as the defaults.

Commands

- /router or /router status - overview: effective mode, threshold,
  fast/strong references (with the source of each value), the current model
  from we.model.current() and the configured model list from
  we.model.list().
- /router list - the configured model list only: ref, provider, model,
  tags [default] and [current].
- /router use <fast|strong|ref> - switch the active model:
  fast and strong resolve to the effective references of those roles, any
  other token is used as a literal model reference; the command calls
  we.model.select(ref) and prints selected or already using (no call
  when the reference is already current).
- /router fast [ref], /router strong [ref] - without an argument print the
  effective reference and its source; with an argument store a branch
  override for this role.
- /router auto [threshold] - enable automatic routing for this branch and
  optionally override the prompt length threshold (integer 1..10000).
- /router off - disable automatic routing for this branch.
- /router reset - drop all branch overrides, returning to the extension
  settings.

Arguments are trimmed; errors are reported as command errors with a usage
hint (unknown action, missing use target, non-numeric threshold, use fast
when no fast model is configured, or a failing we.model.select).

Settings

The manifest declares a read-only configuration schema; the extension reads
it through we.settings.get(key) and never calls we.settings.set, so it
does not request permissions.settings-write:

+-----------+---------+---------+----------------------------------------------+
| Key       | Type    | Default | Meaning                                      |
+-----------+---------+---------+----------------------------------------------+
| fast      | string  | ""      | Model reference of the fast route (empty:    |
|           |         |         | not configured)                              |
| strong    | string  | ""      | Model reference of the strong route (empty:  |
|           |         |         | not configured)                              |
| threshold | integer | 120     | Prompt length in characters above which auto |
|           |         |         | mode picks the strong model (1..10000)       |
| mode      | string  | "off"   | Routing mode: off, auto, fast or strong      |
+-----------+---------+---------+----------------------------------------------+

Change the installed settings with we ext config model-router <key> <value>
(or /ext config model-router ... in the TUI). The extension reads them on
every command and every routing decision, so a change applies immediately.

Per-branch overrides (mode, threshold, fast, strong) live in
branch-aware session state under the model-router key. When session state is
unavailable (for example a CLI run without a session) the extension keeps the
overrides in process memory and says this process only: session state
unavailable; fork or switch of a session selects the overrides of the
matching branch.

Routing semantics

The extension subscribes to one hook: before_agent_start.

What actually happens in the host:

1. The model for a turn is resolved before the agent run starts: the TUI
   takes the current model reference (with the thinking suffix), builds the
   provider client and the agent for this turn, and only then runs the agent.
2. Inside the run the host emits input and then before_agent_start
   (prompt, model, workdir). The model in the payload is the model
   name this turn is already running with.
3. we.model.select(ref) switches the active model of the TUI session for
   the following turns, updates the session header model and emits the
   model_select extension event (model, provider, source:
   "extension"). Outside the interactive TUI it fails with model.select:
   unavailable outside interactive TUI.

Consequently, automatic routing does **not** switch the model of the request
that triggered the hook: the selection made in before_agent_start applies to
the **next** turn. Example with mode=auto, threshold=120, fast=mock/f,
strong=mock/s, current model mock/f:


turn 1: short prompt   -> before_agent_start picks fast  (mock/f), already current, no call
turn 2: long prompt    -> before_agent_start selects mock/s; turn 2 still runs mock/f
turn 3: it runs mock/s; before_agent_start picks fast (mock/f) and selects it
turn 4: it runs mock/f


The model_select hook is deliberately not used: the event fires after the
model has already changed (startup, /model, extension select, or the
executor noticing a different reference), so selecting from it would fight
the user's choice; subscribing to it would also risk a select/emit loop.

Mode values during before_agent_start:

- off: nothing is selected;
- auto: the trimmed prompt length is counted in UTF-8 characters; a length
  strictly greater than threshold picks the strong reference, otherwise
  the fast reference;
- fast / strong: always the corresponding reference.

The hook is fail-safe: an empty fast/strong reference does nothing (no
fallback to the other role), a target equal to the current model is skipped
without calling we.model.select, and any error from we.model.select
(CLI run, unknown reference, stale configuration) is caught with pcall and
ignored, so the event never aborts a turn.

Permissions and security

The manifest is deny-by-default and requests only:

- model: true - we.model.list/current/select; we.model.complete is not
  used, so the extension never sends a request to a provider on its own;
- session-state: true - branch-aware overrides for mode, threshold,
  fast and strong in the current session.

No filesystem, process, network, secret, storage, settings-write, database or
agent permissions: the settings are read through we.settings.get, the model
list needs no key access, and the output only contains non-secret model
metadata (ref, provider, model) and the current reference. The
extension does not call the UI API (we.ui): command output is returned as
text, no widget or notification is shown, and the routing hook stays silent.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Manifest: lua runtime, permissions model and session-state,  |
|               | router command, before_agent_start hook, read-only config    |
|               | schema                                                       |
| main.lua      | Lua entry point: register(), invoke(), event(), shutdown(),  |
|               | /router command and routing helpers                          |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Limitations

- we.model.select works only in the interactive TUI. In we run the CLI
  host has no model state bridge, so model.select returns unavailable
  outside interactive TUI: /router use reports that error, while automatic
  routing silently does nothing. /router status, /router list and the
  branch overrides still work in the CLI (the overrides are process-local
  there).
- Automatic routing has one-turn lag by construction (see Routing semantics);
  there is no hook in the host that runs after the prompt is known but before
  the model of the current turn is resolved.
- The auto heuristic uses only the trimmed prompt length in characters; it
  does not look at attachments, tool calls, session cost or the current
  mode, and it re-evaluates on every before_agent_start (the "model" field
  of the payload is a model name, not a reference, so the decision is based
  on the current reference and the prompt).
- Model references are validated by we.model.select (through the host
  configuration); the extension does not check them against
  we.model.list() when storing a branch override or when an automatic
  target is selected, so a stale override simply makes the selection fail.
- Branch overrides are stored as one session state entry (model-router) and
  are shared by all branches created from the current one; /router reset
  clears them in the current branch.
- The model_select event is not used, so the extension cannot react to a
  manual /model switch (for example to remember it); the next automatic
  decision compares the new current model with the target.

Automated checks

Run go run ./tools/luadoc extensions/model-router/ after editing the
sources and the Lua unit tests from the repository root:


go run ./tools/luatest extensions/model-router
./bin/we ext lint extensions/model-router


The tests use in-memory we.model, we.settings and we.session.state
stubs; they never touch the real configuration, session store or provider
credentials.

Constants and variables

local STATE_KEY

State key in branch-aware we.session.state.

- @type string

local COMMAND_NAME

Command name registered with the host.

- @type string

local HOOK_NAME

Lifecycle hook used for automatic routing.

- @type string

local MODE_OFF

Mode value: automatic routing is disabled.

- @type string

local MODE_AUTO

Mode value: pick fast or strong by the prompt length threshold.

- @type string

local MODE_FAST

Mode value: always route to the fast model.

- @type string

local MODE_STRONG

Mode value: always route to the strong model.

- @type string

local DEFAULT_THRESHOLD

Built-in prompt length threshold in characters.

- @type integer

local MIN_THRESHOLD

Lower bound of the prompt length threshold.

- @type integer

local MAX_THRESHOLD

Upper bound of the prompt length threshold.

- @type integer

local memory_overrides

Overrides kept in memory when branch-aware session state is unavailable.

- @type table

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local normalize_mode(raw)

Normalize a routing mode value (off, auto, fast or strong).

- @param raw unknown Candidate mode value.
- @return string Valid mode value or an empty string for invalid input.

local normalize_threshold(raw)

Normalize an integer prompt length threshold within 1..10000.

- @param raw unknown Candidate threshold value (integer number or text).
- @return integer|nil Threshold as a whole number, or nil for invalid input.

local normalize_ref(raw)

Normalize a model reference: a trimmed non-empty string.

- @param raw unknown Candidate model reference.
- @return string Trimmed reference or an empty string.

local char_count(text)

Count UTF-8 characters in a text; invalid bytes count as one character each.

- @param text string Text to measure.
- @return integer Number of UTF-8 characters.

local settings_source(source)

Format the source label reported by we.settings.get.

- @param source string Source string ("user", "temporary", "default") or empty.
- @return string Label such as settings:user, or settings when the host is silent.

local read_setting(key)

Read one extension setting and its source; errors mean a missing value.

- @param key string Setting key declared in the manifest config schema.
- @return unknown Setting value or nil when unreadable.
- @return string Source reported by the host or an empty string.

local session_state_api()

Return the branch-aware session state API when the host provides it.

- @return table|nil Session state API table or nil when unavailable.

local normalize_overrides(raw)

Validate a raw overrides table from session state.

- @param raw unknown Candidate overrides value.
- @return table Overrides table with only valid present fields.

local load_overrides()

Load branch overrides; falls back to the in-memory copy when state is unavailable.

- @return table Normalized overrides for the current branch.
- @return string Source label: session or memory.

local save_overrides(overrides)

Persist branch overrides; keeps an in-memory copy when state is unavailable.

- @param overrides table Normalized overrides to store.
- @return boolean persisted True when the host session state accepted the value.
- @return string err Host error message or an empty string.

local persistence_note(persisted)

Build the output suffix for overrides that could not be persisted.

- @param persisted boolean Result of save_overrides.
- @return string Note text or an empty string when persisted.

local effective_mode(overrides)

Effective routing mode and its source label.

- @param overrides table Branch overrides for the current session.
- @return string Mode value: off, auto, fast or strong.
- @return string Source label: session, settings or default.

local effective_threshold(overrides)

Effective prompt length threshold and its source label.

- @param overrides table Branch overrides for the current session.
- @return integer Threshold in characters.
- @return string Source label: session, settings or default.

local effective_ref(overrides, key)

Effective model reference for one role (fast or strong) and its source.

- @param overrides table Branch overrides for the current session.
- @param key string Role key: fast or strong.
- @return string Model reference or an empty string when not configured.
- @return string Source label: session, settings or an empty string when unset.

local current_model()

Return the current model reference or an empty string when unavailable.

- @return string Current model reference or an empty string.

local model_list()

Return the configured model list or nil with an error text.

- @return table|nil Entries from we.model.list or nil on failure.
- @return string Error text or an empty string on success.

local select_model(ref)

Select a model through we.model.select; failures raise a command error.

- @param ref string Non-empty model reference to select.
- @return boolean changed True when the host switched to another model.

local format_ref(ref, source)

Format one model reference with its source label for status output.

- @param ref string Model reference or an empty string.
- @param source string Source label from effective_ref.
- @return string Formatted fragment such as ref (session) or (not set).

local model_section(current, indent)

Build the models section lines shared by status and /router list output.

- @param current string Current model reference or an empty string.
- @param indent string Prefix for every line ("" or "  ").
- @return string[] Output lines of the models section.

local format_status()

Build the /router status output: settings, current model and model list.

- @return string Multi-line status text.

local use_command(raw_target)

Select the model for the following turns: /router use <fast|strong|ref>.

- @param raw_target unknown Target token from the command arguments.
- @return string Command output text.

local ref_command(key, raw)

Show or override the fast/strong reference: /router fast|strong [ref].

- @param key string Role key: fast or strong.
- @param raw unknown Optional model reference from the command arguments.
- @return string Command output text.

local auto_command(raw)

Enable automatic routing: /router auto [threshold].

- @param raw unknown Optional threshold token from the command arguments.
- @return string Command output text.

local off_command()

Disable automatic routing for this branch: /router off.

- @return string Command output text.

local reset_command()

Drop all branch overrides: /router reset.

- @return string Command output text.

local router_command(args)

Execute the /router command.

- @param args table|nil Command payload with args string[] from the host.
- @return string Command output shown to the user.

local route_turn(payload)

Pick the model for the next turn from the effective mode and threshold.
The current turn already has its model resolved, so the selection applies to
the next turn; failing or empty selections are ignored and never raise.

- @param payload table|nil Event payload with prompt, model and workdir.

event(name, payload)

Handle lifecycle hooks; only before_agent_start triggers automatic routing.

- @param name string Lifecycle hook name supplied by the host.
- @param payload table|nil Event payload; before_agent_start carries prompt and model.

register()

Register the /router command and the before_agent_start hook.

- @return table Host bindings with commands and hooks.

invoke(name, args)

Dispatch command invocations from the host.

- @param name string Host invocation name (command:router).
- @param args table|nil Arguments supplied by the host.
- @return string Command output text.

shutdown()

Release extension resources (none held).
