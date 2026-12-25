---
id: subagents
title: Subagents and orchestration
summary: What subagents are, how to run them, roles, models, limits and observation
tags: [subagents, roles, orchestration, delegation, parallel]
---

# Subagents and orchestration

## What they are

A subagent is a child agent with its own context, role and, when needed, its
own model. The main agent delegates a subtask and receives the result without
polluting its own context. Subagents can run in parallel and use different
providers (cloud and local models).

## Roles and running

- Roles are described by `agents/*.md` files (role prompt + settings); built-in
  roles work without setup.
- Launch: the main agent delegates through the subagent tool, or an extension
  calls `we.agent.spawn(role, prompt, opts)`.
- Subagent model: explicit in the request, otherwise the parent model; another
  provider/API can be selected.
- Depth and parallelism are bounded (`limits.*`); excess requests are rejected.

## Observation in the TUI

- Subagent tabs and the "Subagents" picker (`app.subagent.picker`, default
  `Alt+A`, or a click on the `sub:` badge in the footer).
- The observation tab is read-only: metrics, status, steps, time, task prompt
  and output; typing into a subagent is impossible.
- `Tab`/`Shift+Tab` switch tabs; `Alt+W` closes a finished tab, and on main
  closes every open finished tab (the record stays in closed history);
  `app.subagent.copyPrompt` (default `Alt+C`) copies the task prompt.
- The main footer shows `sub:<running>/<total>`; subagent usage is folded into
  session usage.

## Events and extensions

- Hooks `subagent_start` and `subagent_end` let extensions react to start and
  completion (for example, a sound notification).
- Subagent consumption (tokens, bytes, time, cost) is included in the parent
  result and session limits.

## Examples

```text
# In the TUI: /help for the command and key list
# Parallel subagents are launched by the model via the delegation tool
# Picker: Alt+A; next tab: Tab; close a finished tab: Alt+W
```
