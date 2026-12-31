---
id: system-prompt
title: System prompt: composition and terminal hints
summary: Sections and order of the system prompt, override rules, terminal image hint and rendering hint
tags: [system-prompt, prompt, sections, environment, images, rendering, latex, mermaid, terminal]
---

# System prompt: composition and terminal image hint

`we` assembles the system prompt from sections in a fixed order. Injected
values are normalized to one line without control characters and cannot add
a new section.

## Sections and order

1. Preamble — role, the “read before editing” rule and the concise summary rule.
2. `# Tools` — short rules for the tools actually available; tool schemas are not duplicated (they live in the request `tools` field).
3. `# Project instructions` — the contents of `AGENTS.md`/`CLAUDE.md` from the working directory upward; `--no-context-files` disables them.
4. The `--append-system-prompt` addition (when set).
5. `# Skills` — the `<available_skills>` catalog with each skill name, description and location when the `read` tool is available.
6. `# Model` — one line with the model name, id and provider (no model — no section).
7. `# Environment` — `Working directory`, `Platform` (`GOOS`), `Date` (`YYYY-MM-DD`).
8. `# Redaction` — the substitution contract when masking is enabled: pass substitutions verbatim and do not guess or invent values.

## Compact we self-help (compact profile)

The compact `we/minillm` profile (no tools, no skills and no `AGENTS.md`)
adds a static block `# we quick reference (English)` / `# we: краткая
справка (русский)` after the built-in preamble: what `we` is and its entry
points, three ways to configure a cloud model (the TUI `/models` wizard,
the `we models provider add`, `we models model add`, `we auth set`,
`we models default-model` commands, the `~/.we/models.yaml` and
`~/.we/auth.yaml` files), API types, the model reference format, state
files, the default `chat` permission mode, TUI commands and the built-in
`we handbook` (topics, `<topic>`, `search`). The block tells the model to
answer questions about `we` only from these facts and not to invent
commands or flags; tools are not available in the compact profile.

The block is part of the built-in prompt: `--system-prompt` replaces it
together with the rest of the built-in block. The full profile (`--full` /
`--minillm-full`) does not include it — it has the `handbook` tool instead.
The block adds no `# Tools` section, tool definitions, skill catalog or
project instructions.

## Terminal image hint

Only the main TUI session with an available inline-image protocol gets one
short line in `# Environment`. It names the protocol, the exact supported
formats and the standalone Markdown line syntax:

```markdown
![alt](path)
```

| Protocol | Local formats | Web image |
|---|---|---|
| Kitty graphics | PNG only | in fullscreen: URL in the same entry, loaded by click or `Alt+I` |
| iTerm2 | PNG, JPEG, GIF | in fullscreen: URL in the same entry, loaded by click or `Alt+I` |
| none | — | no line in the prompt |

- Other local file formats are not displayed — the hint states this explicitly.
- In `regular` mode the hint contains only the local syntax, without web loading.
- In TUI without graphics, in CLI/RPC and for subagents the hint is absent: the system prompt is not extended with image instructions. `--system-prompt` replaces the hint too.

## Terminal rendering hint

Only the main TUI session gets one short line in `# Environment` (in both
fullscreen and regular modes) stating that Mermaid diagrams in fenced
`mermaid` blocks are rendered (`markdown.mermaid` not `off`); with
`markdown.mermaid: off` the line is absent. When the terminal width is
known the line also states the actual column count and a layout rule:
at `100` columns or more horizontal (LR) diagram layouts fit, below it
vertical (TD) layouts and short labels are preferred; until the first
draw the width is not mentioned. Markdown and LaTeX math are
rendered as well, but are not advertised in the prompt: models already emit
them without the hint (experiment protocol 0091), so the prompt stays
shorter. In CLI/RPC and for subagents the line is absent; `--system-prompt`
replaces it too.

## Override and inspection

- `--system-prompt` replaces the built-in block (items 1–3, 6–7) while keeping `--append-system-prompt`, `# Skills` and `# Redaction`.
- The exact request without sending it: `we run --preview-request` in the CLI and `/preview-request` in the TUI.
- See also: `handbook:tui`, `handbook:redaction`, `handbook:subagents`.
