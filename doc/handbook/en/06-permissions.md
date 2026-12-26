---
id: permissions
title: Permissions, approvals and trust
summary: Modes, allow/ask/deny rules, project trust, managed policy
tags: [permissions, approvals, trust, policy, security]
---

# Permissions, approvals and trust

## Permission modes

| Mode | What is allowed |
|---|---|
| `chat` (default) | nothing without explicit approval; non-interactive — deny |
| `ask` / `read-all` | reading allowed, changes require approval |
| `accept-edits` | workspace file edits allowed |
| `full-access` / `all` | full access without approvals |

- Switch with `we permissions mode <mode>`, `/permissions mode <mode>`,
  `we config permission-mode <mode>` or `--full-access`/`--yolo`.
- Directives `read-all` and `all` expand into tool rules.

## TUI approvals

- Approval menu: `r` read, `w` write, `b` bash; scope `1` once, `2` session,
  `3` project, `4` global, `deny` — reject.
- `c` — exact request resource, `a` — whole subtree (`**`).
- `?` — key help; `Esc` — reject without changing state.
- Project grants live in the user `~/.we/permissions.yaml` and are keyed by
  the canonical workspace path.

## Allow/ask/deny rules

- `we permissions list|allow|deny|revoke|reset` and the same actions in
  `/permissions`.
- A rule names a tool, a resource (path, domain, command) and an effect;
  project `.we/permissions.yaml` can only narrow user rules.
- `we permissions read-all` and `we permissions all` are short directives.

## Project trust

- Project `.we/` resources (configuration, extensions, skills, prompts) load
  only after a trust decision (`we trust status|allow|deny|reset|list`).
- `--approve`/`--no-approve` set a one-run decision without writing.

## Managed policy and guards

- Managed policy: `/etc/we/policy.yaml` or `WE_MANAGED_POLICY` overrides user
  rules; policy hooks are fail-closed.
- The shell privilege guard starts ON even in `full-access`. Use
  `--priv-guard-off` at launch or `/priv-guard-off` in the TUI to turn it
  off for the process. `/priv-guard` shows the current state without
  changing it; `/priv-guard-on` restores protection. There is no configuration key.
  This does not grant tool approval or bypass managed policy or OS restrictions.
- `we audit` — decision/action journal (`~/.we/audit/audit.jsonl`) with
  argument digests and no secrets; `we snapshot` — pre-change file snapshots.

## Examples

```bash
we permissions mode ask
we permissions allow read "src/**"
we permissions deny bash "rm -rf *"
we permissions list
we trust status
we audit tail
```
