---
id: sessions
title: Sessions, context and compaction
summary: Session storage, resume, branching, export and compaction
tags: [sessions, context, compaction, resume, fork, export]
---

# Sessions, context and compaction

## Storage and lifecycle

- Sessions are stored as JSONL in `~/.we/sessions` (override with
  `WE_SESSION_DIR`, `--session-dir` or `sessions.*`).
- Each turn records messages, tool calls, usage and extension state; secrets
  are masked.
- `--no-session` disables saving; `-c`/`--continue` continues the latest;
  `--session <id>` opens a chosen session.

## Managing sessions

```bash
we session list
we session show <id>
we session export <id> [file.html|.jsonl] [--html]
we session import <file.jsonl|.html> [--html]
we session fork <id> [index]
we session rename <id> <name>
we session delete <id>
we --resume <id> -p "continue"
```

- In the TUI: `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`,
  `/export`, `/import`.
- `we session export <id> out.html` (or `--html`) creates a self-contained
  HTML page for browser viewing; a hidden `<pre id="we-session-data"
  hidden>` block with canonical JSON lets `we session import out.html`
  (`--html`) or `/import out.html` restore messages and session state.
  Without a file: CLI prints to stdout, TUI writes `<id>.jsonl` or
  `<id>.html` in the workspace. An explicit TUI path never overwrites an
  existing file (error `refusing to overwrite existing file`), while the
  no-path target updates `<id>.jsonl`/`<id>.html`. `Enter` submits the text
  exactly as typed: open completion never inserts anything; accept a
  candidate only with explicit `Tab`/`Shift+Tab` (`REQ-TUI-048`).
  Images are not embedded in HTML (use JSONL for full fidelity).
- `we ls` — a short session list; the message tree — `/tree`.

## Context compaction

- Automatic compaction at a threshold (`compaction.*`) and manual `/compact`;
  the full history archive is kept. After compaction the footer shows the
  `~` estimate until the next provider response.
- The summary is produced by the model; settings live under `compaction` in
  `config.yaml` (`enabled`, `reserve`, `keep-recent`, threshold).
- Branching and forking preserve extension state at the chosen message.

## Limits and cost

- Session limits: `sessions.session-max-tokens`, `sessions.session-max-cost`
  and resource limits (`limits.*`).
- Cost and tokens are shown in the footer (`used% / total`, `↑/↓`, cost) and
  include subagents.

## Frequent questions

- **Where are sessions stored?** `~/.we/sessions` (`we config path`).
- **How do I move a dialog?** `we session export` and `we session import`
  (`--html` selects HTML; without a file CLI prints to stdout and TUI
  writes `<id>.jsonl` or `<id>.html` in the workspace; HTML opens in a
  browser and imports back, JSONL keeps full fidelity including images).
- **How do I start clean?** `/new` or `we --no-session`.
