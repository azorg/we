-- File: "doc.lua"

--[[
# Usage status widget

The `usage-status` extension listens to the host `usage` event, which fires
after every provider response with cumulative run usage, and renders a compact
TUI widget with tokens, cost and (optionally) energy. It also provides the
`/usage` command to inspect the aggregate, reset it, or switch the widget on
and off for the current process.

The event payload fields consumed are `session_id`, `model` and `usage` with
`input_tokens`, `output_tokens`, `total_tokens`, `request_bytes`,
`response_bytes`, `duration_ms`, `energy_kwh`, `cost`, `cost_known` and
`currency`. Values are cumulative over the current run; the extension keeps
only the latest sanitized snapshot in Lua memory.

## Widget

The widget is capped at four lines of at most 80 printable characters each
(no control characters or embedded newlines). Typical lines:

```
Usage: 1.2k in / 300 out
Cost: $0.0042 (USD)
Energy: 0.0012 kWh
```

- `Usage: ...` - cumulative input and output tokens, compact with `k`/`M`
  suffixes; shown when `show_tokens` is true.
- `Cost: ...` - four-decimal cost with the currency code (for USD,
  `$0.0042 (USD)`); shown when `show_cost` is true. When `cost_known` is not
  true the line is `Cost: n/a`.
- `Energy: ... kWh` - cumulative energy; shown only when `show_energy` is
  true.

Missing, non-numeric, negative, NaN or infinite numbers are treated as `0`;
malformed payloads are ignored without errors. Without a TUI UI bridge
(`we.ui`) every widget call is skipped silently.

## Commands

- `/usage` or `/usage status` - print the aggregate, effective settings and
  their sources (no UI calls);
- `/usage reset` - clear the in-memory aggregate and clear the widget;
- `/usage off` - switch the widget off in memory and clear it;
- `/usage on` - switch the widget on in memory and render the current
  aggregate, if any.

The on/off switch is runtime-only and defaults to on for each process and
after `session_shutdown`.

## Settings

Settings are declared in `manifest.yaml` and read through `we.settings.get`;
the extension has no `settings-write` permission. Override them with
`we ext config usage-status KEY VALUE` or `/ext config`:

| Key | Type | Default | Meaning |
|---|---|---|---|
| `position` | string (`above`/`below`) | `above` | Widget position relative to the editor |
| `show_cost` | boolean | `true` | Show the cost line (or `Cost: n/a`) |
| `show_tokens` | boolean | `true` | Show the token line |
| `show_energy` | boolean | `false` | Show the energy line |

Invalid or unreadable settings fall back to the defaults and report the
source as `default` in `/usage status`.

## Permissions and security

The manifest requests no permissions: no filesystem, network, process,
secret, model, storage, session state, logging or settings-write access. Only
the optional UI bridge (`we.ui.setWidget`/`we.ui.clearWidget`) and read-only
`we.settings.get` are used, plus optional `we.time.unix_ms` for the status
timestamp. Event identifiers are sanitized and bounded before display.

## Limitations

- Data lives only in process memory and is discarded when the process exits
  or `session_shutdown` fires; nothing is stored in `we.storage` or session
  state.
- Usage values are cumulative for the current run as reported by the host;
  the extension does not sum events itself.
- The widget is available only in the TUI; CLI and other UI-less runs skip
  widget calls silently (`/usage status` still works).
- This is a status indicator, not an audit log or billing system: it does not
  persist history, verify pricing, or break usage down per request or model.
- The widget shows at most four lines; with the available options at most
  three lines (tokens, cost, energy) are rendered.
- `/usage on` and `/usage off` only affect the current process; they are not
  persisted across restarts.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Manifest: Lua runtime, settings schema, `/usage` command, `usage` and `session_shutdown` hooks |
| `main.lua` | Lua entry point: `register()`, `invoke()`, `event()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Automated checks

```sh
go run ./tools/luadoc extensions/usage-status/
go run ./tools/luatest extensions/usage-status
go run ./cmd/we ext lint extensions/usage-status
```
]]

-- EOF: "doc.lua"
