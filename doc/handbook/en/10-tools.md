---
id: tools
title: Agent tools and web search
summary: Built-in tools, permissions, web tools, guards, audit and snapshots
tags: [tools, bash, web_search, web_fetch, audit, snapshots]
---

# Agent tools and web search

## Built-in tools

| Tool | Purpose |
|---|---|
| `read` | read a file with a line range and limit |
| `write` | create a file or rewrite it completely |
| `edit` | targeted file edits |
| `bash` | run a command with guards |
| `grep` | search file contents |
| `find` | find files by name/pattern |
| `ls` | list a directory |
| `idx` | query the workspace index through active provider extensions |
| `handbook` | embedded we handbook (read-only) |
| `web_search`, `web_fetch` | web search and page fetch (off at startup) |

- Tool selection: `--tools` (`-t`), `--exclude-tools` (`-xt`),
  `--no-tools`, `--no-builtin-tools`, `default-tools` in configuration.
- Every call obeys permissions and guards (`permissions`).
- `idx` is registered only when at least one enabled index provider extension
  (`extensions/index-*`) is active; see topic `index`.

## Web tools

- Off at startup and hidden from the model (zero tokens).
- `/web on` enables `web_search` and `web_fetch` for the session, `/web off`
  disables them; in the CLI `--tools +web_search,+web_fetch`.
- `web_search`: titles, URLs, snippets (DuckDuckGo HTML or a local SearXNG).
  `web_fetch`: only http/https and text (HTML/text/JSON/XML); non-text types and
  PDF are rejected.
- Permissions/approvals, `--offline`, proxy and redaction apply.

## Guards and boundaries

- Shell privilege checks are ON by default; see `permissions` for `--priv-guard-off`.
- Other guardrails cover leaving the workspace, protected
  configuration files, secret paths, destructive commands, unparsable shell
  syntax — deny or ask.
- Secrets are not read without explicit permission; tool output is bounded by
  size and timeout; errors never contain secrets.
- Pre-change snapshots for `write`/`edit` and restore:
  `we snapshot list`, `we snapshot restore <id>`.
- Audit: `we audit list`, `we audit tail`, `we audit export`.

## Diagnostics

- `we doctor` — configuration, providers, permissions, extensions, index.
- `we diag` — diagnostic bundle (version, sanitized report, recent audit
  entries).
- `we doctor --json` — machine-readable output.
