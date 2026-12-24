---
id: troubleshooting
title: Diagnostics and common problems
summary: doctor, diag, logs, typical errors and what to do
tags: [diagnostics, errors, doctor, diag, logs, problems]
---

# Diagnostics and common problems

## First steps

```bash
we version
we doctor
we doctor --json
we doctor --probe-local
we doctor --probe-api
we diag --output /tmp/we-diag.tar.gz
we handbook troubleshooting
```

- `we doctor` checks configuration, providers, permissions, extensions, index
  and paths; output contains no secrets.
- `we diag` collects a bundle: version, sanitized report, recent audit entries.
- Logs: `WE_LOG_FILE=/path/file.log` (xlog rotation) or stderr;
  `WE_LOG_LEVEL=debug`; extension logs — `~/.we/logs/ext/<name>.log`.

## Common problems

- **`not configured` / no model.** Run `/models` in the TUI or
  `we models provider add ...`, `we models model add ...`, `we auth set`;
  check `we models list` and `we doctor`.
- **Authorization error (401/403).** Check the key (`we auth status`), the
  provider environment variable and `base-url`; errors never print secrets.
- **Gateway TLS error.** For a self-signed certificate set `tls-insecure`
  explicitly on the provider or model; verification is strict by default.
- **Network/proxy.** Check `http-proxy` and `NO_PROXY`, `we doctor`; a local
  server must be reachable by `base-url`.
- **Action denied by permissions.** Change the mode (`we permissions mode ask`
  or `--full-access`), add a rule `we permissions allow ...`, or approve the
  action in the TUI (`r`/`w`/`b`, scope `1..4`).
- **Project resources not loaded.** Project trust is needed: `we trust
  status|allow`, `y` at startup or `--approve`.
- **Request waits for masking approval.** Policy `ask`: choose `m` (mask),
  `a` (send), `d` (send); inspect `we redaction preview`.
- **Environment/tokens not shown.** Check `ui.*` and the terminal size
  (80x24 minimum for the full footer and TUI).
- **Context too long.** Enable compaction (`/compact`, `compaction.*`) or
  start a new session (`/new`).

## Exit codes and help

- `0` success; `1` execution/check error; `2` usage error.
- Details: `we help <command>`, `we handbook <topic>`,
  `we handbook manual <section>`, full `manual`.
- Feature questions and examples: `FAQ`, `features`, `reference-*`.
