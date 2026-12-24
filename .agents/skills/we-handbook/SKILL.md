---
name: we-handbook
description: 'Answer questions about we itself (CLI/TUI commands, footer, configuration, models, MCP, redaction, subagents, extension API, capabilities) from the embedded handbook: call the read-only `handbook` tool (list/search/read), `/handbook` or `we handbook`. Use only when the user asks about we, not about project code.'
---

# Answers about we

## When

The user asks what `we` can do, how to do something in the CLI or TUI, what
a feature or concept means (redaction, subagents, permissions, models,
sessions, MCP, extensions, index), exact commands/keys/options, the footer,
extension API or diagnostics.

## Procedure

1. Do not answer from memory: call the read-only `handbook` tool with
   `action: "search"` and the user's wording (colloquial forms such as
   `бинарь`, `конфиг` are expanded from the terms glossary), then
   `action: "read"` with the topic id.
2. For details call `action: "read"` with a layer-2 document
   (`manual`, `extensions`, `extension-user-guide`, `faq`, `features`,
   `readme`, `roadmap`, `man`) and a section filter in `query`.
3. For exact behavior of the installed executable prefer `we help <command>`,
   `we config`, `we doctor`; the embedded handbook matches the executable
   version.
4. Answer in the user's language, using normative terms, with concise steps
   and exact commands; name the topic id and, for deeper detail, the manual
   section.
5. If nothing is found, say so. If the handbook and actual behavior differ,
   report a defect instead of inventing a compromise.
6. Never dump whole manuals: read only the matching topic or section.

## Boundaries

- Use only for questions about `we` itself; never for project code.
- `/handbook` and `we handbook` are local user commands; their output is not
  sent to the model unless the user asks a question.
- Internal normative documents (SPEC, doc/ai) are not exposed by the handbook.
