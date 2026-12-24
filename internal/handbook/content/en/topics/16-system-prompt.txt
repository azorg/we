---
id: system-prompt
title: System prompt: composition and terminal image hint
summary: Sections and order of the system prompt, override rules and the terminal image hint
tags: [system-prompt, prompt, sections, environment, images, terminal]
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

## Override and inspection

- `--system-prompt` replaces the built-in block (items 1–3, 6–7) while keeping `--append-system-prompt`, `# Skills` and `# Redaction`.
- The exact request without sending it: `we run --preview-request` in the CLI and `/preview-request` in the TUI.
- See also: `handbook:tui`, `handbook:redaction`, `handbook:subagents`.
