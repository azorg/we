# SPEC-H — Трассируемость требований

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-H-traceability.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |

## 1. Правила

1.1. Каждый `REQ`/`INV`/`AC` имеет уникальный ID; один ID — один
проверяемый смысл.
1.2. Каждый `MUST` имеет способ проверки (`PASS`/`GATE`/`STAND`/`PROC`)
и запись в матрице `REQ → AC/тест → статус`: источник —
`doc/SPEC/TRACE-MAP.tsv`, производный артефакт — `doc/SPEC/TRACE.tsv`
(генерируется `tools/spectrace`; `make trace`/`make trace-check` в `make check`).
В `SPEC-I`/`doc/ai/quality/EVIDENCE.tsv` допускаются дополнительные
артефакты прогонов.
1.3. Тесты/артефакты ссылаются на ID (`spec:`/`AC-*`), а не наоборот
через внешние документы; код продукта НЕ ссылается на `doc/ai`.
1.4. Изменение требования — через SPEC/CR; IDEA остаётся информативной;
`idea:spec-map` связывает принципы IDEA с `REQ/INV/AC`.
1.5. `OPEN`/отложенное — в `SPEC-I` с причиной/владельцем/датой
пересмотра; «потом» без ID запрещено.

## 2. Матрица (минимальный набор MVP)

| Требование | Проверка/AC | Артефакт |
|---|---|---|
| `REQ-BUILD-001` | `make build`, `check-external`, ревью | лог сборки, `pkg/EXTERNAL.md` |
| `REQ-BUILD-002`, `AC-BUILD-002` | `make check` (`scripts/check-scaffold.sh`) | вывод check |
| `REQ-PROC-001`, `INV-PROC-001` | `make idea-check`, ревью | IDEA/SPEC, отчёт |
| `REQ-PROC-010`, `REQ-QA-010` | ревью/артефакты/гейты | `doc/ai/qa`, `doc/ai/plans`, EVIDENCE |
| `REQ-PROC-020`, `AC-PROC-020` | ревью/запись в `AGENT-LOG`/плане | отчёт/ссылка на ai-rnd |
| `REQ-COMPAT-001`, `AC-COMPAT-001` | `make parity`, матрица SPEC-C §5 | отчёт паритета |
| `REQ-TEST-001..011`, `AC-E2E-001` | `make check`, `go test ./e2e`, `make e2e-matrix-check`, `make coverage-check`, tmux/PTY | `build/e2e/report.json`, `build/coverage/report.tsv`, `COVERAGE-BASELINE.tsv`, `E2E-MATRIX.tsv`, `0002.e2e-protocol.md` |
| `REQ-CFG-001/002/003/005/006/007/008/009/010/017/018/019` | тесты config/yconf/auth/perm YAML/JSON/меню/тем/confdocs, команды по файлам и грамматика `<команда> <путь> [<значение>]`/`unset <путь>` (ADR-0034), `pkg/menu`/`TAB`/алиасы, lock-каталог, `AC-CFG-01/02/03/04/05/08/09` | тесты/протокол CLI↔TUI, ≥4 API × ≥16 моделей, `CONFIG-SURFACE.tsv` |
| `REQ-LLM-001/010/011/015` | mock+smoke тесты провайдеров, `we auth`, прокси-транспорт `pkg/proxy`/`internal/llm` | протоколы, `AC-CFG-10` |
| `REQ-LLM-017` | unit `TestConvertSchemasNormalizesToolParameters` (`internal/llm/tools_schemas_test.go`), wire-тесты `TestOpenAIMessagesSendsObjectProperties`/`TestOpenAIMessagesStreamSendsObjectProperties` (`tools_schemas_wire_test.go`), `TestAnthropicMessagesSendsObjectSchema` (`tools_schemas_anthropic_test.go`), живой прогон на llama.cpp b13026 | `doc/ai/bugs/0065.tool-schema-properties.md`, `0083.tool-schema-properties.md` |
| `REQ-CLI-001..005` | тесты парсера/JSONL/RPC/подкоманд/справки | `AC-CLI-01..04`, man RU+EN |
| `REQ-TUI-001..049`, `AC-TUI-01/02/03/05/06/07/08/09/10` | SPEC-T матрица, tmux/PTY, снимки, темы/контраст/pi/`~`/рендер/очереди/селекторы/жизненный цикл терминала, команды по файлам `/config`/`/models`/... и полный `TAB`/`Shift+Tab`/`Enter`/`Esc` (`REQ-TUI-005/028/037`), ASCII-арт приветствие/секции [Context]/[Extensions]/[Skill]/версия/краткая справка, автодополнение/справка всех команд TUI, интерактивная обнаруживаемость выбора значений без знания путей (`REQ-TUI-037`), типизированный вывод/thinking/per-tool рендер/`output.*` (`REQ-TUI-038/039`, `research/0017`), контрастность всех встроенных тем по всем семантическим токенам (`REQ-TUI-040`), панель промптов main и вкладок субагентов (`REQ-TUI-035/042`) / `/ls`/`/pwd` и рекурсивный `@`-поиск (`REQ-TUI-024/033`, PLAN-0073 S7), смена рабочего каталога `/cd` и CLI-паритет `-C/--workdir` (`REQ-TUI-044`, `REQ-CLI-007`, tmux `UI-093`), паритет `/ext` и `we ext` (`REQ-TUI-045`, tmux `UI-094`), `/handbook` (`REQ-TUI-046`, `AC-TUI-07`, tmux `UI-096`), команда `/init` (`REQ-TUI-049`, `AC-TUI-10`, PLAN-0119), действия видимых ссылок и явная загрузка фото (`REQ-TUI-047`, `AC-TUI-08`, `UI-099`), явное содержимое строк футера в работе/вводе и суммарная стоимость сессии только на строке 2 с живым обновлением в работе | `doc/ai/qa`/`TUI-CHECKS.tsv`/`0001.tui-pi-parity.md`/`research/0005` |
| `REQ-CFG-011/013/014`, `REQ-LLM-012/014` | тесты pricing/energy/usage/футер, CLI/TUI настройка и калибровка | `AC-CFG-06`, `AC-E2E-001`, `TestModelPricing*`, `TestCostAccounting*`, `TestEnergy*`, `TestCalibrate*` |
| `REQ-EXT-001/010/020/030`, `REQ-MCP-001/002/003`, `REQ-SKILL-001` | conformance, пилот, `AC-EXT-01`, `AC-MCP-01`, `AC-MCP-02` | тесты/отчёт пилота, `mcp_extension_test.go`, `mcp/we-mcp-*`, `pkg/mcpbrowser` |
| `REQ-EXT-040` | unit `TestNormalizeToolSchemaEmptyTableArrays` (`internal/cmd/tool_schema_test.go`), регресс `TestRegisterExtensionEmptyTableProperties`/`TestRegisterMCPNormalizesEmptyArrayProperties` (`internal/cmd/tool_schema_load_test.go`), `TestValidateToolSchemaInvalid`, `TestRegisterExtensionRejectsInvalidToolSchema`, `TestRegisterMCPRejectsInvalidToolSchema`, `we run --preview-request` с `extensions/beep` | `doc/ai/bugs/0070.lua-empty-table-tool-schema.md`, `doc/ai/qa/0052.lua-empty-table-tool-schema.md` |
| `REQ-EXT-071` | `TestLuaSymbolsCurrent`/`TestLuaSymbolsRegistrations`/`TestEvents` (`internal/extapi`), `TestCheckRepository`/`TestCheckDetectsAPIDrift`/`TestCheckDetectsStructuralDrift` (`tools/luaskill`), `make lua-skill-check`, `make lua-check` | `.agents/skills/we-ext-lua/SKILL.md`, `doc/ai/research/0032.lua-extension-skill.md` |
| `REQ-EXT-074` | `TestLuaAPISpecManualCompleteness` (`pkg/ext/lua_api_spec_test.go`, негативный контроль), `make lua-api-check`, `make lua-check`, `make docs-i18n-check` | `doc/manual/extensions.{ru,en}.md`, `doc/SPEC/SPEC-X-lua-api.md` |
| `REQ-EXT-075` | unit `internal/luaload` (`go test ./internal/luaload`), `TestLuaRuntimeRequire*` (`pkg/ext`), `TestRequireModules` (`tools/luatest`) | `AC-EXT-28`, `doc/SPEC/SPEC-D-interfaces.md` §5.9 |
| `REQ-SEC-001/002/003/004/010`, `REQ-SEC-020..050` | негативные тесты guard/прав/песочницы/маскирования/директив/ASK-меню/SSRF-веб-инструментов/скан/ревью | `AC-SEC-01/02/03/04/05`, `AC-TOOL-001`, отчёты |
| `REQ-TOOL-001..004`, `AC-TOOL-001` | unit/CLI/TUI/интеграционные тесты встроенных веб-инструментов (mock поиск/HTTP/DNS, выкл. по умолчанию, `/web on|off`, SSRF/лимиты/прокси/redaction) | тесты, протокол приёмки |
| `REQ-TOOL-006`, `AC-TOOL-003` | `TestNavigationGrep*`: глобальный N/N+1 в пределах 5000 элементов, точный префикс, остановка, фильтры; контроль `find` | D-333, [BUG-0214](../ai/bugs/0214.grep-global-limit.md); `03b091c3` в `6573977b`, PASS (§3) |
| `REQ-TOOL-007`, `AC-TOOL-004` | `TestNavigationReadRange`, `TestNavigationReadValidation`: диапазон до отсечки, подтверждённый EOF, проверка всего файла в `max(16 МиБ, MaxReadBytes)` и отказ сверх предела | D-333, [BUG-0215](../ai/bugs/0215.read-offset.md); `03b091c3` в `6573977b`, PASS (§3) |
| `REQ-IDX-021`, `AC-IDX-013` | `TestIdxOutput*`, `TestReboundAgentOutput*`: диагностика `partial` в итоговых 16 КиБ, явная неполнота при пропуске деталей, целые строки и структурный отказ | D-333, [BUG-0216](../ai/bugs/0216.idx-agent-partial-diagnostic.md), [BUG-0217](../ai/bugs/0217.idx-agent-split-record.md); `6573977b`, PASS (§3) |
| `REQ-IDX-001..REQ-IDX-011`, `REQ-SEC-052`, `AC-IDX-006`, `AC-IDX-011` (этап 3, D-316) | План: внешние провайдеры индекса (`provides.index`), фасад, матрица `complete/partial/error`, redaction, удаление встроенного индекса; тесты этапов 1/2 сохранены или заменены эквивалентными тестами провайдеров | PLAN-0127 §4 (S1, S5, S6), ADR-0092 — план, не приёмка |
| `REQ-IDX-012`, `REQ-IDX-013`, `REQ-IDX-014`, `REQ-IDX-015`, `AC-IDX-006` | План: декларация и валидация провайдера, структурированный недоверенный ответ, выбор/агрегация/лимиты, матрица ошибок и `partial`; синтетические провайдеры | PLAN-0127 §4.3 (S1), ADR-0092 |
| `REQ-IDX-010`, `REQ-IDX-011`, `REQ-IDX-016`, `REQ-IDX-017`, `REQ-IDX-018`, `REQ-SEC-052`, `AC-IDX-007` | План: файловый брокер, приватная БД провайдера (`0700`/`0600`/`O_NOFOLLOW`), права в точке использования, квота, обрыв до COMMIT, неполный ввод | PLAN-0127 §4.3 (S2), ADR-0092 |
| `REQ-IDX-006`, `REQ-IDX-012`, `REQ-IDX-019`, `AC-IDX-008` | План: вертикальный срез Linux-first (эталонный провайдер C/Rust), замеры времени/RSS/размера БД, отсутствие `partial`, инструмент `idx` только при активном провайдере | PLAN-0127 §4.3 (S3), D-316 (16), QA-0111/QA-0112 — исторические замеры |
| `REQ-IDX-002`, `REQ-IDX-008`, `REQ-IDX-009`, `REQ-IDX-019`, `AC-IDX-009` | План: все форматы через эталонные провайдеры, свежесть, `partial`, чистая пересборка без двойной записи, возврат прежнего клиента | PLAN-0127 §4.3 (S4), ADR-0092 |
| `REQ-IDX-003`, `REQ-IDX-004`, `REQ-IDX-005`, `REQ-IDX-007`, `REQ-IDX-009`, `AC-IDX-010` | План: совместимые адаптеры (CLI/инструмент/MCP/`doctor`/TUI-подсказки) через фасад, диагностика без провайдера, отдельный генератор статических карт | PLAN-0127 §4.3 (S5), ADR-0092 |
| `REQ-IDX-017`, `AC-IDX-012` | План: регрессии, права, redaction, `-race`, кросс-сборка Windows и Wine-дым, документация RU/EN | PLAN-0127 §4.3 (S7), ADR-0092 |
| `REQ-IDX-020`, `AC-IDX-011` | План: расширяемость языков только провайдерами, ядро без списка языков и SQL-схем индекса | PLAN-0127 §4.3 (S6), ADR-0092 |
| Устарело (D-316, PLAN-0127 этап 3): `REQ-IDX-001..006`, `REQ-SEC-052` (v2), `AC-IDX-001` | Исторический этап 1: unit/CLI/интеграционные тесты `internal/idx`/`internal/cmd`/`internal/tools`/`internal/perm`/`internal/core` (AST/секции, симлинки/секреты, права кэша, автосвежесть, 200 тыс. строк, MCP stdio + `pkg/mcp`) | тесты, `QA-0055` (`doc/ai/qa/0055.workspace-index.md`) |
| Устарело (D-316, PLAN-0127 этап 3): `REQ-IDX-008`, `AC-IDX-002` | Исторический этап 1: размеченные файлы 10 языков и Markdown, проверка диапазонов, ложных совпадений и полноты в `internal/idx` | заменяется `AC-IDX-009` (провайдеры) |
| Устарело (D-316, PLAN-0127 этап 3): `REQ-IDX-009`, `AC-IDX-003` | Исторический этап 1: паритет CLI/агента/MCP, свежесть и миграция v2, протокол производительности на смешанном дереве | PLAN-0123; заменяется `AC-IDX-009`, `AC-IDX-010` |
| Устарело (D-316, PLAN-0127 этап 3): `REQ-IDX-010`, `REQ-SEC-052` (SQLite), `AC-IDX-004` | Исторический этап 1: транзакции SQLite, права БД и журналов, миграция v2, JSON-экспорт и откат | PLAN-0123, RS-0054 и RS-0056 — исследования, не приёмка; заменяется `AC-IDX-007`, `AC-IDX-009` |
| Устарело (D-316, PLAN-0127 этап 3): `REQ-IDX-011`, `AC-IDX-005` | Исторический этап 1: статусы неполного ввода, отмена и лимиты Lua, проверка перед COMMIT и повторное открытие БД | PLAN-0123, RS-0061 — временный стенд, не приёмка; заменяется `AC-IDX-007`, `AC-IDX-009` |
| `REQ-OBS-001` | тесты `--version`/doctor/лог | `AC-OBS-01` |
| `REQ-AGENT-001/003` | mock-LLM сценарий/лимиты, выбор модели субагента | `AC-AGENT-01`, протокол |
| `REQ-UX-001`, `AC-UX-001` | чек-лист/протокол UX | `SPEC-Q` |
| `REQ-DOC-001/005/010/011/012/020/030/031/032` | линк-чекер/`glossary-check`/ревью/пилот/`FEATURES` fingerprint/FAQ/сборка PDF расширений | отчёт, `AC-DOC-02/03/04/05`, `doc/ai/qa/0010.glossary.md`, `doc/ai/qa/0013.faq.md` |
| `REQ-PRM-001`, `AC-PRM-01`, `REQ-PRM-002`, `AC-PRM-02` | unit `internal/core` (`TestSystemPromptSectionsOrder`/`ModelSection`/`ModelSanitized`/`ToolGuidance`/`OverrideSkipsBuiltinSections`/`NoContextFiles`/`DeterministicWithFixedNow`/`RenderHintPromptDefaultOnly`), `internal/tui` (`TestInlineImageRequestHint`/`TestRenderHintRequestPrompt`/`TestRenderHintTerminalWidth`), `internal/cmd` (`TestRunPreviewRequestNoSendAndMasked`), `we run --preview-request`, `QA-0070`, `0091` | ADR-0055, `D-171`, `D-244`, ADR-0077, `D-306`, PLAN-0104, `QA-0091` |
| `REQ-TERM-001/002` | ревью/PTY/тесты диспетчера | ADR-0004/тесты |
| `REQ-ARCH-001..005` | arch-check/ревью ADR | ADR/ARCHITECTURE |
| `REQ-CFG-022` | `AC-CFG-12` (включая `INV-CFG-002` и исключение restart-only к `AC-CFG-05`) | PLANNED: D-252 / 0116 |
| `REQ-LLM-018`, `INV-LLM-001` | `AC-LLM-02`; бюджеты `REQ-SEC-038` | PLANNED: D-252 / 0116 |
| `REQ-LLM-019/020` | `AC-LLM-03/04`; дельта срока `REQ-LLM-010`, граница доверия `REQ-SEC-058` | PLANNED: D-252 / 0116 |
| `REQ-EXT-072`, `INV-EXT-003` | `AC-EXT-23/24` | PLANNED: D-253 / 0117, первый срез |
| `REQ-EXT-073`, `INV-EXT-004` | `AC-EXT-25/26`; `REQ-SEC-058` | PLANNED: D-253 / 0117, после таймеров и D-252 |
| `REQ-SES-003`, `AC-SES-001` | `internal/session` round-trip/ошибки/лимит/symlink/fuzz, CLI/TUI HTML import, `make trace-check` | D-258, PLAN-0118, RS-0033, QA-0100 |

## 3. Статусы

Для шести строк D-333 технический PASS подтверждён `go test` (целевые,
пакетные и `-race`) на точном `6573977b`: [независимый протокол](../ai/qa/evidence/0133.review-final.txt).
Отдельный PASS `make check` и границы проверок — в [записи ревью](../ai/quality/AGENT-REVIEW-0214-0217.md).
Это не приёмка Автора.

`PLANNED` (требование есть, проверки впереди), `PASS` (команда+артефакт+
ревизия), `FAIL` (дефект), `PARTIAL` (часть MUST закрыта, незакрытый
остаток указан с ID плана/`OPEN`/датой), `SKIP` (с причиной), `OPEN`
(не реализовано или отложено решением `D-*`/`OPEN` с ID и причиной).
На этапе SPEC (кода нет) допустимы `PLANNED`; после реализации —
`PASS`/`FAIL`/`PARTIAL`/`OPEN` (`REQ-QA-010`).

## 4. Инструменты

`make idea-check` (IDEA↔SPEC), `python3 ai-rnd/tools/plan_check.py`,
`make check` (ссылки/версии), `make trace`/`make trace-check` — покрытие
`TRACE-MAP.tsv` и актуальность сгенерированного `TRACE.tsv`.
