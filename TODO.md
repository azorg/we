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

[~] WE-0053  Трассировка SPEC (`TRACE.tsv`), гейты и программа 0050–0057; сделано: аудит 0049, планы 0050–0057, `debt-check`; осталось: `tools/spectrace`, `TRACE-MAP/TRACE.tsv`, ARCH-RULES, гейты
[~] WE-0054  Полная схема конфигурации, `/settings`, i18n RU/EN, UX-приёмка (план 0051); сделано: overlay D-34, scrollbar/double-esc поля, `config edit`, auth surface; осталось: схема всех секций, меню/поиск/go doc, `pkg/i18n`/`/lang`, `AC-UX-001`
[~] WE-0055  Движок TUI pi `REQ-TUI-011..018` (план 0052); сделано: scrollbar modes, double-Esc/Ctrl+C, tmux 17/17, Lua tools; осталось: компоненты/дифф/оверлеи/редактор-семантика/tool-компоненты/поиск/токены/UI-API
[~] WE-0056  Платформа расширений и MCP (план 0053); сделано: Lua tools в run/TUI, MCP HTTP JSON/SSE, state/pack/install; осталось: capability/events, Go/Python bwrap, MCP OAuth/exposure/tool_search, подпись, docs RU/EN, пилот `AC-EXT-01`
[~] WE-0057  Полная CLI-поверхность (план 0054); сделано: default prompt, `--list-models`, `config edit`, `auth` surface, глобальный `--agent-dir`, опции `SPEC-D` §2.2 (`--models`, `--resume`, `--fork`, `--name`, ресурсные флаги, `--theme/--use-theme`, `--tui-mode`, `--verbose`, `--offline`), `--export` HTML/JSONL, алиасы `pack/list/install/remove/uninstall`, `update` fail-closed; осталось: `internal/cliui`, man подкоманд, флаги расширений
[ ] WE-0058  Безопасность/receipts/managed policy/observability/NFR (план 0055)
[ ] WE-0059  Субагенты/оркестрация/compaction/tree (план 0056)
[~] WE-0061  Единый реестр команд TUI, автодополнение и справка (план 0058, REQ-TUI-022); сделано: реестр/`/help <cmd>`/`--help`/аргументное completion/динамические команды/tmux `UI-022`; осталось: SPEC-V/`commands-check`, man-синхронизация
[ ] WE-0060  Документация RU/EN/UX-приёмка/паритет/релиз 0.0.1/ai-rnd (план 0057)
[ ] WE-0061  TUI: единый реестр команд, автодополнение и справка для ВСЕХ команд (план 0058)
