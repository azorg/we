Lua API conformance probe

The conformance extension is a test fixture for the Lua API contract. Its
tool conformance_probe and command /conformance call the documented
capabilities in one pass and return the observed values. Go integration tests
install it as ~/.we/ext/conformance and compare the result with the host
contract; luatest checks registration and event handling with stubs.

Usage


{"url": "http://127.0.0.1:8080/", "model_ref": "mock/m2", "run_exec": true}


The probe reports context (session_id, workdir), storage and namespace
operations, branch-aware session state, filesystem read/write/list, extension
settings, SQLite exec/query, UI calls, structured logger, secret lookup,
network request, process capture, model list/current/select, config read and
captured lifecycle events.

Permissions and security

The manifest requests explicit capabilities used by the probe: workspace
read (fs.read: ["."]) and one output file, loopback network plus net-ask,
one secret name, model, storage, session-state, settings-write, log,
db and one command name for exec. No wildcard permission is used.

Files

+------------------------+-----------------------------------------------------+
| File                   | Purpose                                             |
+------------------------+-----------------------------------------------------+
| manifest.yaml          | Manifest: permissions, tool, command, hooks,        |
|                        | settings schema                                     |
| main.lua               | Probe implementation                                |
| doc.lua                | This overview                                       |
| main_test.lua          | Lua unit tests                                      |
| README.md / README.txt | Generated documentation                             |
+------------------------+-----------------------------------------------------+

Automated checks

make lua-check runs luadoc -check and luatest for this extension;
TestLuaAPIConformance in internal/cmd drives it against the real host.

Types

ConformanceRegistration

Conformance probe registration descriptor.

- @field tools table[] Registered tools.
- @field commands table[] Registered commands.
- @field hooks string[] Lifecycle hooks.

Constants and variables

local event_names

Captured lifecycle event names in arrival order.

- @type string[]

local usage_total

Total tokens reported by the latest usage event.

- @type integer

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a string.

- @param raw unknown Value to trim.
- @return string Trimmed text or an empty string.

local join_list(items)

Format a sorted list of strings for a compact assertion value.

- @param items unknown List returned by a host capability.
- @return string Comma-separated values.

local record_event(name, payload)

Record one event name and remember usage totals from the payload.

- @param name string Event name.
- @param payload table|nil Event payload.

local run_probe(args)

Run the conformance probe against the active host.

- @param args table|nil Probe arguments: url, model_ref, run_exec.
- @return table Observed capability results.

register()

Register the conformance tool, command and lifecycle hooks.

- @return ConformanceRegistration Host registration descriptor.

invoke(name, args)

Dispatch tool and command invocations from the host.

- @param name string Tool name or command:<name>.
- @param args table|nil Probe arguments.
- @return table Probe results.

event(name, payload)

Record lifecycle events for conformance assertions.

- @param name string Event name.
- @param payload table|nil Event payload.

shutdown()

Release extension resources (none held).
