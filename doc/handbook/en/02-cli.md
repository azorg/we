---
id: cli
title: CLI commands and modes
summary: Running tasks, commands, options, exit codes and examples
tags: [cli, commands, run, options, examples]
---

# CLI commands and modes

## Running a task

```bash
we "explain internal/cmd"          # default action (same as we run)
we -p "briefly: what does main do" # print the answer and exit
we run --model local/llama3.1 "..." # explicit run with a model
we --mode json "..."               # JSONL events on stdout
we --mode rpc                      # JSONL commands on stdin
echo "question" | we -p -          # input from stdin
we @file.go "explain @file.go"     # file mention (@files)
```

- Without a registered command the first argument is a prompt (same as
  `we run`); use `--` for a prompt that starts with a dash.
- `-C DIR`/`--workdir DIR` changes the working directory for any command.
- `--resume ID` opens the TUI or continues a saved session.
- `--no-session` disables session saving; `--offline` disables startup network.

## Main commands

| Command | Purpose |
|---|---|
| `run` | non-interactive task run |
| `tui` | interactive TUI |
| `config`, `models`, `keys`, `mcp`, `permissions`, `trust`, `auth`, `redaction` | state-file tree and operations |
| `session` (`ls`) | list, show, export, import, delete, fork, rename |
| `ext`, `pack`, `install`, `remove`, `uninstall`, `list` | extensions and packages |
| `idx` | workspace index via external providers (`build`, `check`, `stats`, `search`, `sym`, `refs`, `file`, `map`, `docs`, `export`, `mcp`; extensions `extensions/index-*`) |
| `handbook` | embedded handbook (`list`, `<topic>`, `search`, `manual|extensions|faq|features|readme|roadmap|man`, `full`/`all`, `export`) |
| `doctor`, `diag` | diagnostics and diagnostic bundle |
| `audit`, `snapshot` | decision journal and pre-change file snapshots |
| `version`, `help` | version and help |

## Output modes and exit codes

- `--mode text` — human-readable output; `--mode json` — JSONL events;
  `--mode rpc` — JSONL commands `initialize`/`prompt`/`abort`/`shutdown`.
- Exit codes: `0` success; `1` execution or check error; `2` usage/argument
  error.
- Help: `-h`/`--h` — short option list; `-help`/`--help`/`help` — full English
  help; `we help <command> [subcommand]`.
- Help works without configuration files and network.

## Embedded handbook

```bash
we handbook                     # list topics and manuals
we handbook redaction           # redaction topic
we handbook search "proxy"      # search with colloquial forms
we handbook manual "Providers"  # a full manual section
we handbook full > we-handbook.md
we handbook export ./docs --format md --lang en
```

- `--lang ru|en` — language, `--json` — metadata; the default comes from
  `ui.lang` and the locale with an English fallback.
- The command works offline and without configuration files.
- Details: `reference-cli` and topic `terms`.
