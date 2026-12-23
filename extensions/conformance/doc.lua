-- File: "doc.lua"

--[[
# Lua API conformance probe

The `conformance` extension is a test fixture for the Lua API contract. Its
tool `conformance_probe` and command `/conformance` call the documented
capabilities in one pass and return the observed values. Go integration tests
install it as `~/.we/ext/conformance` and compare the result with the host
contract; `luatest` checks registration and event handling with stubs.

## Usage

```json
{"url": "http://127.0.0.1:8080/", "model_ref": "mock/m2", "run_exec": true}
```

The probe reports context (`session_id`, `workdir`), storage and namespace
operations, branch-aware session state, filesystem read/write/list, extension
settings, SQLite exec/query, UI calls, structured logger, secret lookup,
network request, process capture, model list/current/select, config read and
captured lifecycle events.

## Permissions and security

The manifest requests explicit capabilities used by the probe: workspace
read (`fs.read: ["."]`) and one output file, loopback network plus `net-ask`,
one secret name, `model`, `storage`, `session-state`, `settings-write`, `log`,
`db` and one command name for `exec`. No wildcard permission is used.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Manifest: permissions, tool, command, hooks, settings schema |
| `main.lua` | Probe implementation |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests |
| `README.md` / `README.txt` | Generated documentation |

## Automated checks

`make lua-check` runs `luadoc -check` and `luatest` for this extension;
`TestLuaAPIConformance` in `internal/cmd` drives it against the real host.
]]

-- EOF: "doc.lua"
