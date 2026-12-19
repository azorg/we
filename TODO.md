# TODO — только открытые/текущие задачи

Формат: `[ ]`/`[~]`/`[x]` ID, суть; ссылка. `[x]` удалять при следующей
правке. История — git, планы, `AGENT-LOG.md`.

```
[~] WE-0002  Матрица паритета с pi/opencode/codewhale (doc/ai/quality/PARITY.tsv, make parity) сделана (план 0015); осталось: дифференциальные живые прогоны/расширение planned-строк
[~] WE-0003  Пилот «расширение с одного промпта» (prompt/MCP, Go, Lua, Python); сделано: pkg/ext манифест/валидация/скаффолд + we ext new|lint|list|test, pkg/mcp конфиг (планы 0014/0017); осталось: рантаймы, загрузка MCP/ext manifest в ядро, подпись/каталог, пилот ≥12 задач
[ ] WE-0004  Версия 0.0.1: первая рабочая сборка, пригодная для эксплуатации; затем self-hosting (we разрабатывает we, D-05)
[ ] WE-0005  Вторичная миссия (D-06): по итогам этапов возвращать уроки/шаблоны/гейты we в ai-rnd отдельными изменениями/отчётами
[ ] WE-0006  Реализовать заявленные REQ-UX-001/AC-UX-001 и проверить в приёмке (D-09)
[~] WE-0007  Первый вертикальный срез TUI по SPEC-T (нескромное повторение pi), D-16; сделано: raw/line TUI, pi-лейаут/курсор/autocomplete/скроллбар, jump-to-latest, regular mode, undo/redo, streaming, очередь steering/follow-up, golden-снимки, PTY+tmux-харнесс и SKILL we-tui-testing; осталось: визуальный tree/оверлеи (OPEN-07/08) + принципы pi из research 0005/REQ-TUI-011..018 (компонентный рендер/дифф/DEC 2026/фокус/оверлеи, редактор-семантика и большие вставки, tool/thinking-компоненты, pending-док очередей и встроенные Working/Retry/Compact, поиск/режимы скроллбара, селекторы-экраны/trust-модал, семантические токены/запрос палитры, UI-API расширений)

[~] WE-0010  Ограничение прав агента, guardrails (workspace/sudo/деструктивные/сеть/env), default chat, подтверждения once/session/project, единый `we permissions`, `--full-access/--yolo`; сделано: guard/perm/core/CLI (план 0004); осталось: Seatbelt/Windows sandbox, managed policy, receipts
[~] WE-0011  Маскирование/демаскирование чувствительных данных перед LLM по умолчанию (секреты/PII/абсолютные пути/теги); сделано: `internal/redact` + core/config + CLI `we redaction` + TUI `/redaction` (планы 0005/0006); осталось: `/preview-request`, потоковый декодинг, шифрованный vault
[~] WE-0013  Полное управление конфигурацией из CLI/TUI («на лету»), go doc комментарии YAML, качественные Escape-темы TUI; сделано: config get/set/unset/theme, /theme /settings /reload, 13 тем + пользовательские YAML (план 0008); осталось: полное меню/все секции, confdocs-check, PTY/снимки, i18n
