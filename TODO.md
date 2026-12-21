# TODO — только открытые/текущие задачи

Формат: `[ ]`/`[~]` ID, суть; ссылка. `[x]` удалять при следующей правке.
История — git, планы, `AGENT-LOG.md`. Отложенное и незавершённое —
`doc/ai/debt/TECH-DEBT.md` (`TD-*`).

- [~] `WE-0086` → `TD-016` (план `0083`, В РАБОТЕ) — интерактивная обнаруживаемость TUI (`REQ-TUI-037` PARTIAL): остаток `DISC-12..17` (`doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv`: голые `/config get|set|unset`, `/config auth set|login`, `/config mcp add|edit|remove`, `/config permissions allow|deny|revoke`).
- [~] `WE-0092` → `TD-018` (план `0088`, ОТКРЫТ) — индекс рабочего пространства в `we`: `internal/idx` (stdlib, JSON-кэш 0600 вне git, автосвежесть), CLI `we idx …`, встроенный инструмент агента `idx`, stdio MCP-мост `we idx mcp`; замена `tools/weidx`; пилоты (P2…P5, обезличенно) и уроки в `ai-rnd`; критерии — ADR-0038 §6, фазы S1–S5.
- [~] `WE-0093` → `TD-019` (план `0089`, ОТКРЫТ) — доступ opencode/pi/codewhale к индексу `we`: stdio MCP-мост `we idx mcp`, CLI-baseline `we idx …`, инструкция «Навигация по репозиторию» в `AGENTS.md`/скиле, открытый JSON-кэш в `doc/manual` RU/EN; критерии — ≥1 вызов на навигационную сессию у каждого агента, иначе «CLI-only»; зависит от плана `0088` (S2–S3).
