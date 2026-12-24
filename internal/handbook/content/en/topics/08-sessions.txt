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
we session export <id> [file.md|.jsonl]
we session import <file.jsonl>
we session fork <id> [index]
we session rename <id> <name>
we session delete <id>
we --resume <id> -p "continue"
```

- In the TUI: `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`,
  `/export`, `/import`.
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
- **How do I move a dialog?** `we session export` and `we session import`.
- **How do I start clean?** `/new` or `we --no-session`.
