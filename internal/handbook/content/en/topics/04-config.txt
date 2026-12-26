---
id: config
title: Configuration and zero-config
summary: State files, precedence, management commands and wizard
tags: [configuration, settings, zero-config, config.yaml, wizard]
---

# Configuration and zero-config

## Files and principles

- State files in `~/.we/`: `config.yaml`, `models.yaml`, `auth.yaml`,
  `permissions.yaml`, `mcp.yaml`, `trust.yaml`, `keybindings.yaml`,
  `redaction.yaml`. YAML is the primary format, JSON is the fallback.
- Project files in `.we/` load only after project trust is granted.
- Zero-config: an empty `~/.we` directory is valid; without a model the CLI
  suggests the wizard and the TUI shows `not configured` in the footer.
- Precedence: command-line options > environment variables > configuration
  files > defaults.
- Writes are atomic, symlinks and permissions are checked; comments are
  preserved (yconf); locking uses `<dir>/lock/<file>.lock`.

## Management from CLI and TUI

- Each file is its own command: `we config|models|keys|mcp|permissions|trust|auth|redaction`
  and the same commands in the TUI with a leading slash.
- Forms: `<command>` with no arguments on a TTY opens the file tree;
  `<command> <path>` reads; `<command> <path> <value>` writes;
  `<command> unset <path>` resets; `<command> <operation>` runs an operation.
- A leaf path omits the command prefix: `we config ui.lang ru`,
  `we config http-proxy http://host:3128`, `/config theme dark`.
- `TAB`/arrows offer valid values and paths; `Esc` cancels a step without
  writing; secret leaves are hidden.
- `we config show`, `we config validate`, `we config reload` — show, check,
  reload; `we config path`, `init`, `migrate`, `edit`, `reset` — file
  operations.
- Some changes apply live; those requiring a restart are marked in `/config`.

## Wizard and first run

- In the TUI `/models` starts the provider/model/key wizard (the key is typed
  hidden).
- In the CLI: `we models provider add ...`, `we models model add ...`, key via
  `echo "$KEY" | we auth set --provider <name> --api-key-stdin`, then
  `we models default-model <provider>/<model>`.
- Check: `we doctor` (configuration, providers, permissions, paths).

## Main `config.yaml` sections

- `ui` (language, theme, footer, local settings), `output`, `markdown`,
  `redaction`, `permission-mode`, `http-proxy`, `limits`, `sessions`,
  `extensions`, `paths`, `images`, `retry`, `provider-auto-resume`, `timeout`.
- Full list of paths with descriptions: topic `reference-config`.
- Secrets are not stored openly in state files: keys live in `auth.yaml`
  (mode 0600) or provider environment variables.

## Provider auto-resume

After short retries, provider auto-resume retries only the current prepared request
when the provider is temporarily unavailable and no output (including hidden thinking,
tool fragments or usage) was received. It does not rerun tools, continue an interrupted
stream or recover a stopped process. A provider may charge for more than one attempt.
Local waits default to 1, 2, 4, then 5 minutes; a later server retry time takes priority.
CLI and RPC without another deadline admit retries for up to 15 minutes from the
first eligible failure in a turn. Already admitted requests keep their normal timeouts.
TUI waits can be cancelled with Esc (return to the main tab first if observing a child),
CLI with Ctrl+C, and RPC with `abort`. Text status goes to stderr; JSONL/RPC use
`retry` with `phase: provider_auto_resume`.

In the user configuration only, `provider-auto-resume.delay` and `provider-auto-resume.max-delay`
accept durations with units (1s to 24h, initial delay no greater than the maximum).
Omission, numeric `0`, and strings `"0"` and `"0s"` select the respective 1m/5m defaults.
To opt out, run `we config config:provider-auto-resume.disable true` or
`/config provider-auto-resume.disable true`, then restart `we`; `reload` is not enough.
`retry.enabled: false` disables both short and long retries. The independent
`auto-continue-at-usage-limit` option remains off unless enabled explicitly.
