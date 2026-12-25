---
id: tui
title: TUI: interface, commands, footer and keys
summary: Starting the TUI, slash commands, editor, footer, search and handbook
tags: [tui, footer, keys, slash-commands, transcript, themes]
---

# TUI: interface, commands, footer and keys

Start: `we tui` or `we` with no arguments on a TTY. Fullscreen mode is the
default; `--tui-mode regular` appends to the native scrollback. The TUI
offers the same actions as the CLI (`/config`, `/models`, `/mcp`,
`/permissions`, `/trust`, `/auth`, `/redaction`, `/keys`).

## Slash commands

- Models and settings: `/model`, `/thinking`, `/scoped-models`, `/ext`,
  `/config`, `/models`, `/keys`, `/mcp`, `/permissions`, `/trust`, `/auth`,
  `/redaction`.
- Privacy and web: `/preview-request`, `/web on|off`.
- Sessions: `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`,
  `/export`, `/import`.
- Context: `/compact`, `/tree`, `/reload`, `/copy`, `/changelog`.
- General: `/handbook`, `/help`, `/debug`, `/search`, `/cd`, `/ls`, `/pwd`,
  `/quit`, `/exit`; dynamic `/skill:<name>` and prompt templates.
- `/help <command>` and `/<command> --help` show help without executing.
- Full list and arguments: `reference-tui` and `/help`.

## Editor and input

- `Enter` sends; `Ctrl+J` inserts a newline; `Esc` clears/aborts.
- `Up`/`Down` history; `Tab` completes commands, paths and arguments.
- `@` searches workspace files; `Ctrl+V` pastes text or a file.
- While working, `Esc` aborts the turn and keeps queued messages.
- Keys are remapped in `~/.we/keybindings.yaml` (`we keys list`).

## Footer

Full footer (80x24+), line 1: `<path> [(<branch>)] <model|not configured>
<used>%/<total> [<policy>/<source>]`; line 2: `sess:<id>
↑<in> ↓<out> [tx:<bytes> rx:<bytes>] [<cost>] <mode> think:<level>
perm:<N> [sub:<running>/<total>]`. The session cost is shown only on line
2; while working it updates in real time (cumulative, with a live estimate
until exact usage arrives). While working it adds `Working/Retrying`,
`tok/s` and `[Esc abort]`. The branch appears in brackets only inside a git
repository; the home directory is shortened to `~`. The compact footer drops
fields by terminal width. Full field list: `reference-tui`.

## Handbook in the TUI

`/handbook` opens a modal read-only pager in the transcript area:

- `/` — `less`-style search (`Enter` jumps, `n`/`N` next and previous match,
  `?` reverse search, match highlighting);
- navigation `j`/`k` or arrows, `Space`/`f`/`b`/`PageUp`/`PageDown`,
  `g`/`Home` first, `G`/`End` last;
- `q`/`Esc` closes it; the transcript and session are unchanged and nothing
  is sent to the model.
- Without arguments — the topic list; `/handbook search <query>` opens
  results with highlighting; `/handbook manual <section>` — a manual section.

## Transcript, search and themes

- `Ctrl+Shift+F`/`Alt+S` — transcript search (`Enter` next, `Esc` close);
  `/search <text>` — list matching lines.
- Scrolling with wheel and keys; `Ctrl+End` jumps to the latest message.
  In fullscreen, the scrollbar appears on scroll and hides after 5 seconds
  by default. Wait for it to disappear before using terminal selection so
  the scrollbar characters are not copied. Set the delay (1–60 seconds)
  with `/config fullscreen-scrollbar-idle-seconds 3`; set the mode with
  `/config fullscreen-scrollbar auto|always|hidden`.
- Themes are selected with `/config theme <name>` (14 built-in themes,
  including `pi`); custom themes live in `~/.we/themes/*.yaml`.
- Interface language — `/config ui.lang ru|en|auto`.
