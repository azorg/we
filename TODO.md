# TODO — только открытые/текущие задачи

Формат: `[ ]`/`[~]` ID, суть; ссылка. `[x]` удалять при следующей правке.
История — git, планы, `AGENT-LOG.md`. Отложенное и незавершённое —
`doc/ai/debt/TECH-DEBT.md` (`TD-*`).

- [~] `WE-0086` → `TD-016` (план `0083`, В РАБОТЕ) — интерактивная обнаруживаемость TUI (`REQ-TUI-037` PARTIAL): остаток `DISC-12..17` (`doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv`: голые `/config get|set|unset`, `/config auth set|login`, `/config mcp add|edit|remove`, `/config permissions allow|deny|revoke`).
- [~] `WE-0093` → `TD-019` (план `0089`, В РАБОТЕ) — доступ opencode/pi/codewhale к индексу `we`: `we idx mcp`, контракт `SPEC-D` §2.4d, раздел руководства RU/EN и `REQ-IDX-005` сделаны (TD-018/план 0088); остаётся: инструкция «Навигация по репозиторию» в `AGENTS.md`/скиле пилотов, примеры конфигураций, adoption-замер (≥1 вызов на навигационную сессию у каждого агента) и A/B по протоколу 0087.
