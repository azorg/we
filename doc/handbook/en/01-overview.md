---
id: overview
title: What we is and what it can do
summary: Purpose, principles, key capabilities and boundaries
tags: [we, features, overview, differences]
---

# What we is and what it can do

`We Extend (we)` is a lightweight local AI coding agent for the terminal
written in Go: one static executable file, zero-config startup without
mandatory configuration files, cloud and local models, CLI and TUI with
action parity, extensions and an embedded handbook.

## Key capabilities

- **One executable file.** Built with `CGO_ENABLED=0`; installation is copying
  it into a `PATH` directory. External dependencies: SQLite (pure Go) and Lua.
- **Models and providers.** Several APIs (`anthropic-messages`,
  `openai-completions`, `google-generative-ai`, `ollama`), arbitrary numbers
  of providers and models, local servers, HTTP/SOCKS5 proxy, tariffs, cost
  and energy accounting, subagent model selection.
- **CLI and TUI.** Shared per-file commands (`config`, `models`, `keys`, `mcp`,
  `permissions`, `trust`, `auth`, `redaction`), one-shot `we run`/`-p`,
  `text`/`json`/`rpc` modes, fullscreen TUI with Markdown, themes, footer,
  search and autocomplete.
- **Permissions and security.** `chat` mode by default, approval scopes
  `once/session/project/deny`, allow/ask/deny rules, project trust, managed
  policy, guards for commands and paths, audit journal and snapshots.
- **Redaction.** Reversible masking of secrets, personal data and paths before
  sending to a model: default `ask` policy, format-preserving substitutions,
  templates and dictionaries, request preview.
- **Tools.** Built-in `read`, `write`, `edit`, `bash`, `grep`, `find`, `ls`,
  `handbook`, and `idx` only when an index provider is active; web tools
  `web_search`/`web_fetch` (enable with `/web on`).
- **Sessions and context.** JSONL sessions, resume, branching, fork,
  export/import, automatic and manual context compaction, limits.
- **Subagents and orchestration.** Roles, delegation, model selection, limits,
  TUI observation and events.
- **Extensions.** prompt, skill, MCP, Go, Lua, Python; unified capability and
  permission model, `.we-pack` packaging, installation and sharing.
- **Workspace index.** `we idx`: search declarations and documents through
  external index provider extensions (`extensions/index-*`), per-provider
  private store, `idx` tool only with an active provider, MCP bridge for
  other agents.
- **Handbook.** Embedded `we handbook` (RU/EN): compact topics, reference,
  full manuals and a terms glossary; works offline and on model request.
- **Bilingual.** Interface and documentation in RU/EN (i18n).

## Boundaries

- No in-house model inference, cloud service or telemetry.
- LSP is deferred: language servers are external processes.
- Web UI and GUI are out of scope for 0.0.1; the core is UI-agnostic.
- Handbook languages are Russian and English (for now).

## What to read next

- `cli`, `tui`, `config`, `models` — usage and setup.
- `permissions`, `redaction`, `sessions`, `subagents`, `tools` — concepts.
- `mcp`, `extensions-guide`, `api`, `index` — extensions and integrations.
- `troubleshooting` — diagnostics and common problems.
- `terms` — term glossary and understood colloquial forms.
