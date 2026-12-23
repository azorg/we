# ТЕХНИЧЕСКИЙ ДОЛГ — РЕЕСТР

| Поле | Значение |
|---|---|
| Файл | `doc/ai/debt/TECH-DEBT.md` |
| Дата | 2026-12-19 |
| Владелец | Автор (приоритет/решения), AI (исполнение) |
| Норматив | `REGULATION.md` §5.7 |
| Статус | действует |

Реестр — единственный источник состояния долга. Запись не удаляется;
сводка ниже генерируется `debt_check.py --update` и руками не правится.
Очередь возврата — FIFO внутри приоритета (`P1` → `P4`, затем ID).
Красный флаг (стоп новой разработки) — по §5.7.5; проверка — гейт
`debt-check`.

## Сводка (генерируется; не править вручную)

```
<!-- DEBT-SUMMARY:BEGIN -->
Активный долг: 0 (ОТКРЫТ 0, В РАБОТЕ 0, ЗАБЛОКИРОВАН 0)
Не активный: 29 (ПРИНЯТ 0, ПЕРЕДАНО 0, ЗАКРЫТ 29, ОТМЕНЁН 0)
Очередь возврата (FIFO): нет
Красный флаг: НЕТ
<!-- DEBT-SUMMARY:END -->
```

## Реестр

### TD-001
- Приоритет: P1
- Статус: ЗАКРЫТ 2026-12-20
- Тема: Не завершён движок TUI pi-уровня (`REQ-TUI-011..018`) и полный паритет `AC-TUI-01`
- Пакеты: `internal/tui`, `pkg/markdown`, `pkg/diff`, `internal/cmd`, `scripts/tui-tmux-test.py`, `doc/manual`, `doc/ai/qa`
- Источник: `doc/ai/audit/0049.spec-compliance-gap.md`; запрос Автора о техдолге 2026-12-19
- Симптом/место: строковый рендер `internal/tui/tui.go` вместо компонентного дерева `render(width)`; нет differential/DEC 2026/фокуса/оверлеев, редактор-семантики (paste/скилл-ринг/внешний редактор), tool/thinking-компонентов, поиска-оверлея/OSC 133, trust-модала, полного `/settings`, семантических токенов/палитры OSC, UI-API расширений; `UI-001..017` покрывают только базовый срез
- Риск: `AC-TUI-01/02/03` не закрываются; пользователь pi не получает заявленный уровень; последующие фичи TUI наслаиваются на временный рендер
- Решение/объём: выполнить план 0052 срезами по `REQ-TUI-011..018` + синхронизация `/settings` с планом 0051; каждый срез — Go/PTY/tmux `UI-NNN`, обновление SKILL/протокола/`0001.tui-pi-parity.md`; закрытие — 0 FAIL tmux и подтверждённый `AC-TUI-01/02/03`
- План/баг: `doc/ai/plans/0052.plan-tui-engine-pi-parity.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-20
- Доказательство: план 0052 выполнен (`doc/ai/plans/0052.plan-tui-engine-pi-parity.md`, статус ВЫПОЛНЕНО); `REQ-TUI-011..018` — PASS в `doc/SPEC/TRACE-MAP.tsv`; `make tui-tmux-check` — 28/28 PASS, 0 FAIL (реестр `doc/ai/qa/TUI-CHECKS.tsv`, артефакты `build/tui-tmux/report.json`); `make check` PASS на ревизии `4563d23`; протокол `doc/ai/qa/0001.tui-pi-parity.md` (28/28); `AC-TUI-01/02/03` подтверждены протоколом и трассировкой; основание закрытия — указание Автора 2026-12-20. Терминальные расширения вне закрытого объёма остаются открытыми вопросами `OPEN-08`/`OPEN-16` (`doc/SPEC/SPEC-I-open-issues.md`)
- Ссылки: `doc/ai/plans/0052.plan-tui-engine-pi-parity.md`, `doc/ai/audit/0049.spec-compliance-gap.md`, `doc/ai/qa/0001.tui-pi-parity.md`

### TD-002
- Приоритет: P1
- Статус: ЗАКРЫТ 2026-12-20
- Тема: Не завершена платформа расширений: capability/события, Go/Python в sandbox, MCP OAuth/exposure, подпись и пилот
- Пакеты: `pkg/ext`, `pkg/mcp`, `internal/cmd`, `internal/core`, `internal/tools`, `doc/manual`, `doc/ai/qa`
- Источник: `doc/ai/audit/0049.spec-compliance-gap.md`; запрос Автора о техдолге 2026-12-19
- Симптом/место: `pkg/ext` умеет манифест/Lua/pack/state, Lua tools подключены в `run/TUI`, MCP поддерживает stdio+HTTP; но нет единого capability-API/событий/hooks/команд/флагов/провайдеров/рендереров, запуска Go/Python из ядра в bwrap-профиле `D-36`, MCP OAuth/exposure/tool_search/rug-pull, подписи пакетов, документации автора RU/EN и пилота `AC-EXT-01`
- Риск: MUST `REQ-EXT-001/010/020/030`, `REQ-MCP-001`, `REQ-SKILL-001`, `REQ-SEC-010/023/037` не закрыты; расширения сообщества нельзя безопасно и документированно создавать/запускать
- Решение/объём: выполнить план 0053 срезами (capability/events → Go/Python bwrap → prompt/skill → MCP OAuth/exposure → пакеты/подпись → docs RU/EN + пилот ≥12 задач ≥80%); для подписи/каталога предварительно получить решение Автора (`OPEN-13`); безопасность — негативные тесты и fail-closed
- План/баг: `doc/ai/plans/0053.plan-extensions-capabilities-mcp.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-20
- Доказательство: план `0053` выполнен (capability/events/hooks/commands, Go/Python в bwrap, MCP OAuth/exposure/rug-pull, подпись/review-token, руководство автора RU/EN); `REQ-EXT-001/010/020/030`, `REQ-MCP-001`, `REQ-SKILL-001`, `REQ-SEC-010/023/037` — PASS в `doc/SPEC/TRACE-MAP.tsv`; `make ext-pilot-check` — 12/12 PASS (`doc/ai/qa/0004.ext-pilot.md`, исправлены MCP-команды пилота на `we config mcp`); `make e2e-matrix-check` 17/17 PASS; `make check` PASS; основание — указание Автора 2026-12-20 о закрытии открытого техдолга
- Ссылки: `doc/ai/plans/0053.plan-extensions-capabilities-mcp.md`, `doc/ai/audit/0049.spec-compliance-gap.md`, `doc/ai/qa/0004.ext-pilot.md`

### TD-003
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-20
- Тема: Не завершены полная схема конфигурации/i18n, CLI-поверхность, документация RU/EN, UX-приёмка, паритет и релиз 0.0.1
- Пакеты: `internal/config`, `internal/cmd`, `internal/tui`, `doc/manual`, `doc/man`, `doc/SPEC`, `scripts`, `Makefile`, `e2e`
- Источник: `doc/ai/audit/0049.spec-compliance-gap.md`; запрос Автора о техдолге 2026-12-19
- Симптом/место: схема `Config` покрывает часть `SPEC-B/D/T`, `/settings` — числовое меню, нет `pkg/i18n`/`ui.lang`/`/lang`, части опций/подкоманд `SPEC-D` §2 (`--models`, `-r`, `--fork`, ресурсные флаги, `--offline`, `--verbose`, `--export`, `pack/update/list`), нет полного комплекта руководств RU/EN и `docs-i18n-check`, нет `TRACE.tsv`/полного набора гейтов, 6 `planned`-строк `PARITY.tsv`, нет протокола `AC-UX-001` и приёмки/релиза 0.0.1
- Риск: `REQ-CFG-009`, `REQ-CLI-001/003/004`, `REQ-DOC-001/005/010`, `REQ-UX-001`, `REQ-COMPAT-001`, `REQ-QA-010`, `AC-REL-001` остаются незакрытыми; релиз 0.0.1 и self-hosting блокируются
- Решение/объём: выполнить планы 0050 (трассировка/гейты), 0051 (схема/меню/i18n/UX), 0054 (CLI/`internal/cliui`), 0057 (docs RU/EN/`docs-i18n-check`/паритет/приёмка/релиз); решения Автора по `OPEN-03/04/06/11/12/13/17` получить до соответствующих срезов
- План/баг: `doc/ai/plans/0050.plan-spec-traceability-gates.md`, `doc/ai/plans/0051.plan-config-settings-i18n.md`, `doc/ai/plans/0054.plan-cli-surface.md`, `doc/ai/plans/0057.plan-docs-ux-parity-release.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-20
- Доказательство: планы `0050`/`0051`/`0054`/`0057` выполнены (TRACE/гейты, полная схема конфигурации/`/settings`/i18n, CLI/`internal/cliui`/help/man, docs RU/EN+`docs-i18n-check`, UX/zero-config/NFR/e2e/release-протоколы); `REQ-CFG-009`, `REQ-CLI-001/003/004`, `REQ-DOC-001/005`, `REQ-UX-001`, `REQ-COMPAT-001`, `REQ-QA-010` — PASS в `doc/SPEC/TRACE-MAP.tsv`; `make check`, `make e2e-matrix-check` (17/17), `make docs-i18n-check`, `make parity` — PASS (протокол релиза `0009.release-0.0.1.md` фиксирует также `make test-race` на релизной ревизии); протоколы `0007.ux-acceptance.md`, `0009.release-0.0.1.md`; основание — указание Автора 2026-12-20 о закрытии открытого техдолга
- Ссылки: `doc/ai/plans/0050.plan-spec-traceability-gates.md`, `doc/ai/plans/0051.plan-config-settings-i18n.md`, `doc/ai/plans/0054.plan-cli-surface.md`, `doc/ai/plans/0057.plan-docs-ux-parity-release.md`, `doc/ai/qa/0007.ux-acceptance.md`, `doc/ai/qa/0009.release-0.0.1.md`, `doc/ai/audit/0049.spec-compliance-gap.md`

### TD-004
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-20
- Тема: Полностью не автоматизировано тестирование управления конфигурацией TUI/CLI, автодополнения, fuzz, корректности вывода и подсказок
- Пакеты: `internal/cliui`, `internal/config`, `internal/cmd`, `internal/tui`, `scripts/cli-pty-test.py`, `scripts/tui-tmux-test.py`, `doc/ai/qa`
- Источник: указание Автора 2026-12-20 после дефекта 0018 (`doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`): тестирование TUI/CLI — техдолг, нужна полная автоматизация, включая fuzz, корректность вывода (флуд в консоли) и корректность подсказок
- Симптом/место: проверки покрывают отдельные срезы, но нет полной матрицы способов управления конфигурацией CLI↔TUI, систематических тестов автодополнения (TUI registry/аргументы/`TAB`/`@`/fuzzy и CLI line completer), fuzz-целей для парсеров/машин состояний/редактора, скриншот-проверок корректности вывода/переносов/курсора/чистоты stdout и side-by-side проверки корректности подсказок/help/usage. В рамках TD-004 числится остаток BUG 0036 (вариант A): нет автоматического TUI/tmux-чека на восстановление после обрыва `max-tokens` — склейку продолженного видимого текста, `tool_result`-ошибку для оборванного `tool_use` с переизданием вызова и лимит 8 продолжений; unit-регрессы `TestRun_MaxTokens*` есть, `UI-027` покрывает только thinking-only-обрыв
- Риск: регрессии вида 0018 (флуд/дублирование при перерисовке), неверные/устаревшие подсказки, падения/зависания парсеров и автодополнения на неожиданном вводе, дрейф CLI↔TUI проходят в коридор/релиз незамеченными; по BUG 0036 сломанный event/UI-поток восстановления после `max-tokens` (продолжение текста, ошибка `tool_result`, бюджет продолжений) не будет пойман tmux-гейтом, хотя unit-тесты ядра зелёные
- Решение/объём: выполнить план 0066 срезами: матрица покрытия `CONFIG-TEST-MATRIX.tsv`, harness видимого вывода PTY/tmux, параметризованные тесты всех способов конфигурации CLI/TUI, автодополнения, fuzz-цели с seed-корпусом и smoke-гейтом, golden/screen-тесты вывода и подсказок; закрытие `TD-004` — по матрице без пробелов и зелёным гейтам. Включить tmux-чек со следующим свободным `UI-NNN` (на момент записи `UI-041`/`UI-042` уже заняты; mock-LLM с `stop_reason: max_tokens` для текста и `tool_use`: текст продолжается без `error`, оборванный `tool_use` не исполняется и переиздаётся, исчерпание лимита 8 даёт явную ошибку), обновить `TUI-CHECKS.tsv`/`0001.tui-pi-parity.md`/BUG 0036 §8a/§9 и прогнать `make tui-tmux-check`/`make check` после завершения ADR-0022
- План/баг: `doc/ai/plans/0066.plan-config-cli-tui-test-automation.md`, `doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-20
- Доказательство: план `0066` выполнен; матрица `doc/ai/qa/CONFIG-TEST-MATRIX.tsv` (30 строк, 0 OPEN) и гейт `make config-matrix-check` PASS; `make fuzz-smoke` PASS (6 целей, включая `FuzzWizardSubmit`/`FuzzLineEditorHandleKey`); tmux-чек `UI-045` (BUG 0036: продолжение текста, неисполнение оборванного `tool_use`, лимит 8) PASS; протокол `doc/ai/qa/0021.config-test-automation.md`; `make tui-tmux-check` 44/44 PASS, `make e2e-matrix-check` 17/17 PASS, `make check` PASS; основание — указание Автора 2026-12-20 о закрытии открытого техдолга
- Ссылки: `doc/ai/plans/0066.plan-config-cli-tui-test-automation.md`, `doc/ai/qa/CONFIG-TEST-MATRIX.tsv`, `doc/ai/qa/0021.config-test-automation.md`, `doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`, `doc/ai/bugs/0036.max-tokens-continuation-aborts-run.md`, `doc/ai/qa/0016.corridor-0.0.1.md`

### TD-005
- Приоритет: P1
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Нарушена грамматика команд `redaction policy` (`get`/`set`/`show`) в CLI/TUI, справке и руководствах (BUG 0067)
- Пакеты: `internal/cmd/redaction.go`, `internal/cmd/help.go`, `internal/tui/config_menu.go`, `internal/tui/command_registry.go`, `doc/manual/manual.{ru,en}.md`, `doc/man/we*.1`, `doc/SPEC/SPEC.md`, `doc/SPEC/SPEC-D-interfaces.md`, `doc/SPEC/SPEC-W-command-map.md`, тесты `internal/cmd/*redaction*`, `internal/tui/{command_registry,discoverability}_test.go`
- Источник: `doc/ai/bugs/0067.command-grammar-set-verb-regression.md`; указание Автора 2026-12-21 («Стоп разработка, пока все не починим»); ADR-0034 §2.4/§2.4b, `D-122`, `SPEC-D` §2.4c
- Симптом/место: CLI `we redaction policy set <ask|mask|send>` и `... policy show` принимаются как канон, TUI `/redaction policy set` — единственная форма (позиционная `/redaction policy mask` отклоняется), completion предлагает `show`/`set`; справка `help.go:466`, `command_registry.go:273`, manual RU/EN, `SPEC.md:1052` воспроизводят неверную грамматику, тесты закрепляют `set`
- Риск: нарушение нормативной грамматики (`W-REQ-07`, `W-INV-02`), документация и справка расходятся со SPEC (red flag Автора), пользователь закрепляет неверную привычку, гейты не ловят дрейф подграмматики операций
- Решение/объём: канон `we redaction policy [ask|mask|send] [--scope user|project]` и `/redaction policy [ask|mask|send] [session|project|global]`, без аргументов — показать; `set`/`show` — код 2 с подсказкой; обновить help/man/manual RU+EN/SPEC/тесты; ввести гейт дрейфа по `SPEC-W` (`command-map-check`/расширение `commands-check`); регресс-тесты CLI/TUI, протокол QA, `make check`
- План/баг: `doc/ai/bugs/0067.command-grammar-set-verb-regression.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: канон `we redaction policy [ask|mask|send] [--scope user|project]` и `/redaction policy [ask|mask|send] [session|project|global]` (`internal/cmd/redaction.go`, `internal/tui/config_menu.go`), глаголы `get`/`set`/`show` — код 2 с подсказкой без записи; справка/реестр/manual RU+EN/FAQ/man/SPEC-D/SPEC/TRACE обновлены; гейт `make command-map-check` (`internal/cmd/command_map_test.go`: деревья `W-TREE-CLI`/`W-TREE-TUI`, операции, `W-BIND` по Go-структурам, запрет форм, отказ `get`/`set` для 8 файловых команд) PASS, цель в `make check`; тесты `TestConfigRedactionPolicyOperations` (set/show/get/bogus → код 2), `TestRedactionPolicyGrammarRejectsVerbs`, `TestFileCommandsRejectGetSetVerbs`, `TestConfigRedactionPolicyScopePicker*`, `TestCommandMap*` — PASS; `make tui-tmux-check` 58/58 PASS (обновлённый `UI-061`), протокол `doc/ai/qa/0049.command-grammar-canonical.md`, артефакты `build/debt/td005-*.log`, `build/tui-tmux/report.json`; статус BUG 0067 — ИСПРАВЛЕН
- Ссылки: `doc/ai/adr/0034-top-level-config-file-commands.md`, `doc/SPEC/SPEC-W-command-map.md`, `doc/ai/quality/DECISIONS.md` (`D-122`), `doc/ai/bugs/0067.command-grammar-set-verb-regression.md`, `doc/ai/qa/0049.command-grammar-canonical.md`

### TD-006
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Артефакт на строке верхней линейки редактора TUI (левый край) — BUG 0050
- Пакеты: `internal/tui` (`renderRawAt`, `transcript.go` `thinkingViewRows`, `regular.go`, `fitTerminalRow`), `internal/tui/thinking_tab_width_test.go`, `doc/ai/bugs/0050.tui-editor-rule-left-artifact.md`
- Источник: `doc/ai/bugs/0050.tui-editor-rule-left-artifact.md`; скриншоты Автора 2026-12-21 09:20/09:25 и 2026-12-22 00:01
- Симптом/место: на левом краю строки верхней линейки редактора в `Working` виден «чип» из темы / `┃` вместо `─` на всю ширину (`REQ-TUI-008`), держится до перерисовки строки линейки
- Риск: визуальный дефект TUI, класс «строка редактора/дока рисуется не там/не так» (BUG 0040/0047); инвариант `REQ-TUI-008` не подтверждён в реальном терминале
- Решение/объём: выполнено (по указанию Автора «Сделай исправление вне очереди тех.долга»): literal `\t` в thinking-строках (модель ширины `we` 4 ≠ tab stop терминала 8) давали фактическую ширину строки `cols+Δ`; терминальный auto-wrap переносил хвост (`┃`) на строку линейки, а differential-рендер пропускал неизменённую строку; фикс — `sanitize` thinking, `fitTerminalRow` (`\t`→4 пробела + кламп `VisibleWidth` до `cols`) для всех строк fullscreen/regular, принудительная перерисовка строк линейок; репро в эмуляторе `pkg/vt` (cterm, 121×30, Δ=1/5/7)
- План/баг: `doc/ai/bugs/0050.tui-editor-rule-left-artifact.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: регресс-тесты `TestThinkingTabRowDoesNotSpillOntoRuleRow` (ДО фикса FAIL: `clean rule rows = 1, want 2`; ПОСЛЕ PASS) и `TestFitTerminalRowExpandsTabsAndClamps` (`internal/tui/thinking_tab_width_test.go`, мини-эмулятор tab stop 8); `go test ./internal/tui ./pkg/markdown -count=1` PASS; `make blanklines-check` PASS (547 files); BUG 0050 — ИСПРАВЛЕН (2026-12-22); коммит-фикс вошёл в `9aa6044` (параллельная сессия включила правку по D-08)
- Ссылки: `doc/SPEC/SPEC.md` `REQ-TUI-008`, `doc/SPEC/SPEC-T-tui-pi-parity.md` §2.1.4, `doc/ai/bugs/0040.tui-cursor-outside-editor-pending-zone.md`, `doc/ai/bugs/0047.ui047-separator-check.md`, `doc/ai/bugs/0050.tui-editor-rule-left-artifact.md`

### TD-007
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Нет валидации вложенных типов JSON Schema инструментов расширений/MCP при загрузке (остаток BUG 0065)
- Пакеты: `internal/cmd/tool_schema.go`, `internal/cmd/ext_runtime.go`, `internal/cmd/mcp_runtime.go`, `internal/cmd/tool_schema_test.go`, `internal/cmd/tool_schema_load_test.go`, `doc/ai/quality/PARITY.tsv`
- Источник: `doc/ai/bugs/0065.tool-schema-properties.md` §9.1/§10.2; `REQ-LLM-017`
- Симптом/место: `internal/llm` нормализовал только `properties`/`required` верхнего уровня; схема расширения/MCP с некорректными вложенными типами (например `properties.name: string` вместо schema-объекта) загружалась без ошибки и доходила до провайдера
- Риск: невалидная схема расширения/MCP доходит до провайдера (HTTP 4xx/500, отказ инструмента) или тихо искажается; дефект класса BUG 0065 повторяется
- Решение/объём: валидатор `validateToolSchema` (`internal/cmd/tool_schema.go`) проверяет корневой `type: object`, `properties`/`required`/`items`/`additionalProperties`/`anyOf`/`allOf`/`oneOf`/`not`/`$defs`/`definitions`/`enum` рекурсивно; невалидный инструмент расширения/MCP пропускается с предупреждением (fail-closed на уровне инструмента), валидные инструменты того же расширения/сервера регистрируются; паритет класса — `PARITY.tsv` `P-015` (`match`)
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `internal/cmd/tool_schema.go` (`validateToolSchema`), вызовы в `internal/cmd/ext_runtime.go` (`parseExtTools` loop) и `internal/cmd/mcp_runtime.go` (MCP tools loop); unit `TestValidateToolSchemaValid`/`TestValidateToolSchemaInvalid` (`internal/cmd/tool_schema_test.go`), интеграционные `TestRegisterExtensionRejectsInvalidToolSchema`/`TestRegisterMCPRejectsInvalidToolSchema` (`internal/cmd/tool_schema_load_test.go`); `go test ./internal/cmd ./pkg/ext ./pkg/mcp ./internal/llm ./internal/tools -count=1` PASS; `make blanklines-check` PASS; `doc/ai/quality/PARITY.tsv` `P-015` — `match` с пометкой о валидации схем
- Ссылки: `doc/ai/bugs/0065.tool-schema-properties.md`, `doc/SPEC/SPEC.md` `REQ-LLM-017`, `doc/ai/quality/PARITY.tsv`

### TD-008
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-21
- Тема: История ввода TUI не ограничена (лимит 100, как в line-режиме); нет tmux-сценария раздельной истории (остаток BUG 0066)
- Пакеты: `internal/tui/editor.go`, `internal/tui/input_history_split_test.go`, `scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`, `doc/ai/bugs/0066.tui-editor-history-split.md`
- Источник: `doc/ai/bugs/0066.tui-editor-history-split.md` §5.2/§7.3/§9; `REQ-TUI-012`
- Симптом/место: `recordHistory` в `internal/tui/editor.go` добавлял записи без ограничения (`cliui.DefaultHistoryLimit = 100` применялся только в line-режиме); отдельного tmux-чека на раздельную историю prompt/`/`-команд и листание без меню не было (unit-тесты есть)
- Риск: неограниченный рост памяти в длинной сессии, расхождение TUI и line-режима, регресс раздельной истории не ловится tmux-гейтом
- Решение/объём: `recordHistory` обрезает `hist`/`cmdHist` до `DefaultHistoryLimit` (дедупликация/черновик/индексы сохранены); unit-тест `TestEditorHistoryLimit`; tmux-чек `UI-064` на раздельную историю; строка лимита уже была в `SPEC-T` §2.1.4 — SPEC не менялся
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `internal/tui/editor.go` (`recordHistory` → `cliui.DefaultHistoryLimit`), `internal/tui/input_history_split_test.go` (`TestEditorHistoryLimit`: ДО FAIL — `prompt history len = 105, want 100`; ПОСЛЕ PASS); `go test ./internal/tui ./internal/cliui -count=1` PASS; `scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` — 55/55 PASS (включая `UI-064`, `report.json`); `doc/ai/qa/TUI-CHECKS.tsv` (`UI-064`); журнал BUG 0066 §12; артефакт `build/debt/td008-before-after.log`
- Ссылки: `doc/ai/bugs/0066.tui-editor-history-split.md`, `doc/ai/qa/0044.editor-history-split.md`, `doc/SPEC/SPEC.md` `REQ-TUI-012`

### TD-009
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Не выполнен S4 плана 0084: sweep таймаутов/повторов вспомогательных HTTP-клиентов, живой длинный прогон, частичный текст в `we run`, `Outcome` в HTML/докторе (остатки BUG 0046/0055)
- Пакеты: `pkg/mcp/http.go`, `internal/cmd` (probe/doctor/ext hosts), `internal/core`, `internal/llm`, `internal/session` (HTML-экспорт/доктор), `doc/ai/qa`, `doc/SPEC`
- Источник: `doc/ai/plans/0084.plan-agent-run-controller.md` §S4; `doc/ai/bugs/0046.llm-stream-client-timeout.md` §9; `doc/ai/bugs/0055.step-limit-productive-stop.md` §9
- Симптом/место: вспомогательные HTTP-клиенты (`pkg/mcp/http.go`, probe/doctor/расширения) не проверены на суммарный `http.Client.Timeout` для SSE/длинных ответов и политику ретраев; нет живого длинного прогона TUI с реальным провайдером; `we run` не сохраняет частичный текст при обрыве; `Outcome` не выводится в HTML-экспорте/докторе (по необходимости)
- Риск: SSE/длинный ответ вспомогательного клиента обрезается по суммарному таймауту; регрессы класса BUG 0046 (таймаут потока) и BUG 0055 (остановка агента) не покрыты живым прогоном; потеря выполненной работы при обрыве
- Решение/объём: sweep `DefaultTimeout`/idle/retry по `pkg/mcp/http.go` и probe/doctor/ext с тестами (httptest SSE дольше таймаута, idle-таймаут); живой длинный прогон TUI с реальным провайдером и протокол; сохранение частичного текста в `we run` (`internal/core`); при необходимости — `Outcome` в HTML/доктор; `make check`/`-race`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: sweep выполнен — `pkg/mcp/http.go` без суммарного `http.Client.Timeout` (SSE не режется: `ResponseHeaderTimeout` на заголовки, суммарный таймер на JSON-тело, idle-таймаут `idleTimeoutReader` на поток), тесты `pkg/mcp/http_timeout_test.go` (`TestHTTPClientSSELongerThanTimeout`, `TestHTTPClientSSEIdleTimeout`, `TestHTTPClientJSONResponseTimeout`, `TestHTTPClientHeaderTimeout`); частичный текст при обрыве сохраняется — `internal/core/{agent,agent_model}.go` (`callProvider` → `partialResult`, маскированное сообщение в истории + финальный `EventTurnEnd`), `internal/cmd/run.go` (stdout/JSON `message: partial`), `internal/tui/tui.go` (гарантированная доставка `EventTurnEnd` при отмене), тесты `TestRun_ProviderErrorKeepsPartialText`, `TestMainRunStreamAbortKeepsPartialText`, `TestAbortCommitsPartialAssistantText`; `Outcome` в HTML-экспорте (`internal/session/html.go`, `TestSessionExportHTMLIncludesOutcome`), `we doctor` — намеренно без изменений; живой длинный прогон TUI с реальным провайдером `bigpc-q4/qwen4-35b-a3b` (3 хода, `Esc`-обрыв на потоке: частичный текст 920 символов остался в транскрипте и в JSONL, `run-outcome` `user_aborted`, следующий ход `DONE`), артефакты `build/debt/td009-live/`, протокол `doc/ai/qa/0051.http-partial-outcome-live.md`; `go test ./internal/core ./internal/cmd ./internal/session ./pkg/mcp` PASS
- Ссылки: `doc/ai/plans/0084.plan-agent-run-controller.md`, `doc/ai/bugs/0046.llm-stream-client-timeout.md`, `doc/ai/bugs/0055.step-limit-productive-stop.md`, `doc/ai/qa/0037.agent-run-controller.md`, `doc/ai/qa/0051.http-partial-outcome-live.md`

### TD-010
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Остаток BUG 0054: решение о ретрае `TimeoutError` фазы заголовков (закрыт ADR-0040/`D-129`, BUG 0068); наблюдаемость ошибок хода в JSONL (закрыт `run-outcome`, ADR-0033)
- Пакеты: `internal/llm` (`streamError`/`Retryable`/`TimeoutError`), `internal/session`, `internal/core`, `internal/tui`, `doc/SPEC/SPEC.md`, `doc/ai/quality/DECISIONS.md`
- Источник: `doc/ai/bugs/0054.provider-stream-error-stop.md` §9; `D-115`; `D-129`; ADR-0040; BUG 0068
- Симптом/место: `TimeoutError` (`stream response header timeout`) не ретраился по `D-115` — вопрос решён ADR-0040/`D-129` (ретрай header-фазы до дельт с эскалацией до `timeout.headerMaxMs`); ошибки хода сохраняются в JSONL через `run-outcome` (ADR-0033), что подтверждает строка 437 сессии `20261221-184611-93fee49c0663`
- Риск: снят; повтор header-фазы ограничен `retry.maxRetries`/`timeout.headerMaxMs`/context; причина остановки видна в `run-outcome`
- Решение/объём: закрыто; см. `D-129`/ADR-0040/BUG 0068 и `run-outcome` ADR-0033
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: ADR-0040/`D-129`, BUG 0068, `doc/ai/qa/0048.llm-header-timeout-escalation.md`; `go test ./internal/llm ./internal/config ./internal/cmd ./internal/tui -count=1` и `-race` PASS; строка 437 сессии `20261221-184611-93fee49c0663.jsonl` (`run-outcome` с `error`)
- Ссылки: `doc/ai/bugs/0054.provider-stream-error-stop.md`, `doc/ai/bugs/0046.llm-stream-client-timeout.md`, `doc/ai/bugs/0068.session-20261221-184-header-timeout.md`, `doc/ai/quality/DECISIONS.md` (`D-115`, `D-129`), `doc/ai/adr/0040-llm-stream-header-timeout-retry.md`

### TD-011
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Остаточное отличие редактора TUI от pi: перенос по рунам вместо word-aware и ширина 80 против 79 (остаток BUG 0037)
- Пакеты: `internal/tui` (перенос/визуальные строки/ширина редактора), `doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/ai/qa/TUI-CHECKS.tsv`
- Источник: `doc/ai/bugs/0037.tui-editor-softwrap-arrows.md` §9; `REQ-TUI-012`
- Симптом/место: мягкий перенос в `we` режется по рунам, а не по словам (как в pi); ширина редактора `we` — 80 колонок против 79 у pi; в рамках минимального фикса BUG 0037 не менялось
- Риск: визуальные отличия от pi на узких ширинах/длинных словах, расхождение паритета `SPEC-T`; возможные расхождения курсора/листания на границах слов
- Решение/объём: согласовать правило переноса и ширину с pi (сравнение в tmux), реализовать при подтверждённом паритете, unit/tmux-тесты `UI-NNN`, обновить `SPEC-T`/`TUI-CHECKS.tsv`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `internal/tui/layout.go` (`editorWrapLine`/`editorWrapWidthFor`/`editorVisualRows` — word-aware перенос и ширина `cols-1`), `internal/tui/editor.go`/`tui.go`/`regular.go` (единая ширина, снятие виртуальной строки); unit `TestEditorVisualRowsWordWrap` (7 кейсов, сверено с pi `wordWrapLine`), `TestEditorWrapWidthReservesCursorColumn`, `TestSoftWrapWordAwareUpDown`, обновлены `TestSoftWrap*`/`TestWrapEditorInputCursorPositions`; `go test ./internal/tui -count=1` PASS; tmux `UI-067` PASS, обновлены `UI-003`/`UI-041`, `make tui-tmux-check` — 58/58 PASS (`build/tui-tmux/report.json`); протокол `doc/ai/qa/0047.editor-word-wrap.md`, `SPEC-T` §2.1.4, журнал BUG 0037 §12
- Ссылки: `doc/ai/bugs/0037.tui-editor-softwrap-arrows.md`, `doc/SPEC/SPEC-T-tui-pi-parity.md` §2.1.4/§3.1, `doc/ai/qa/0047.editor-word-wrap.md`

### TD-012
- Приоритет: P4
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Недостающие tmux/PTY-сценарии закрытых TUI-багов: окно прокрутки редактора с `\n` (BUG 0038) и модальная история (BUG 0056)
- Пакеты: `scripts/tui-tmux-test.py`, `scripts/cli-pty-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`, `doc/ai/qa/0001.tui-pi-parity.md`
- Источник: `doc/ai/bugs/0038.tui-editor-ctrl-j-newline.md` §9; `doc/ai/bugs/0056.tui-wizard-answers-in-chat-history.md` §9
- Симптом/место: отдельного tmux-чека на окно прокрутки редактора с завершающим `\n` (высота редактора > доступной) нет — только общие проверки layout; сценарий модальной истории (мастер/`energy`/`trust` не пишут в историю) проверен unit/ручным PTY, но не добавлен в `cli-pty-test.py`/tmux-реестр
- Риск: регрессы класса редактора/истории не ловятся автоматическим tmux/PTY-гейтом
- Решение/объём: добавить `UI-NNN` на окно прокрутки редактора с `\n` и сценарий модальной истории в `cli-pty-test.py`/`tui-tmux-test.py`, обновить `TUI-CHECKS.tsv`/`0001.tui-pi-parity.md`, прогнать `make tui-tmux-check`/`make cli-pty-check`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `scripts/tui-tmux-test.py` (`UI-065` — окно прокрутки редактора 25 строк, видны 19 строк `line8..line25` + пустая строка `\n`, курсор `(0,bottom-1)`; `UI-066` — ответ мастера `/models add` не попадает в историю редактора, после отмены `Up` оставляет редактор пустым), `doc/ai/qa/TUI-CHECKS.tsv` (`UI-065`/`UI-066`), `.agents/skills/we-tui-testing/SKILL.md` (`UI-001..066`), `doc/ai/qa/0001.tui-pi-parity.md`; `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` — 57/57 PASS (`build/tui-tmux/report.json`); журналы BUG 0038 §12 / BUG 0056 §12
- Ссылки: `doc/ai/bugs/0038.tui-editor-ctrl-j-newline.md`, `doc/ai/bugs/0056.tui-wizard-answers-in-chat-history.md`

### TD-013
- Приоритет: P4
- Статус: ЗАКРЫТ 2026-12-23
- Тема: Типографика переносов длинных слов в PDF-таблицах не автоматизирована; ручная приёмка PDF (остаток BUG 0059)
- Пакеты: `tools/build_idea_pdf.py`, `scripts/check-scaffold.sh`, `dist/`, `doc/ai/qa`
- Источник: `doc/ai/bugs/0059.pdf-features-table-overflow.md` §9
- Симптом/место: автоматическая типографика переносов длинных русских слов в узких колонках PDF (`hyphens` требует словарей) не реализована; ручная приёмка PDF Автором не зафиксирована протоколом
- Риск: переполнение ячеек на новых длинных терминах/таблицах, отсутствие автоматического гейта переносов
- Решение/объём: оценить поддержку переносов в генераторе PDF (словари/ручные мягкие переносы), при возможности — тест `pdftotext -bbox`; зафиксировать ручную приёмку PDF протоколом
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-23
- Сделано (2026-12-23): `D-177` — `tools/build_idea_pdf.py`: `hyphens: auto`, `hyphenate-character: "-"`, `hyphenate-limit-chars: 6 3 3`, код/`pre`/штамп `hyphens: manual`; словарь `tools/hyphen/hyph_ru_RU.dic` (LPPL-1.2, `tools/hyphen/LICENSE`/`README.md`, `PROVENANCE.md`) регистрируется в Pyphen in-process (переопределение `WE_HYPHEN_RU_DIC`); `FEATURES.pdf`/`IDEA.pdf` пересобраны (кириллических фрагментов с дефисом: 166/121 против 15/1 без словаря; отпечатки совпадают); гейт `scripts/check-scaffold.sh` — обязательный файл словаря + активная русская гифенация (≥30 фрагментов) при сохранении проверки правого поля; протокол `doc/ai/qa/0071.pdf-hyphenation.md`
- Доказательство: `D-177`; `tools/build_idea_pdf.py` — `hyphens: auto`, `hyphenate-character: "-"`, `hyphenate-limit-chars: 6 3 3`, код/`pre`/штамп `hyphens: manual`; словарь `tools/hyphen/hyph_ru_RU.dic` (Debian `hyphen-ru` 20030310-1.2, LPPL-1.2, `tools/hyphen/LICENSE`/`README.md`, `doc/ai/quality/PROVENANCE.md`) регистрируется в Pyphen in-process (`WE_HYPHEN_RU_DIC`); `FEATURES.pdf`/`IDEA.pdf` пересобраны — 166/121 кириллических фрагментов с дефисом (15/1 без словаря), отпечатки `FEATURES-SHA256`/`IDEA-SHA256` совпадают; гейт `scripts/check-scaffold.sh`: `tools/hyphen/hyph_ru_RU.dic` в обязательных файлах, `pdftotext -bbox` — правый край (`layout check: ok`) и активная русская гифенация (≥30 фрагментов); протокол `doc/ai/qa/0071.pdf-hyphenation.md`; ручная визуальная приёмка PDF — Автор 2026-12-23 «PDF - ok»; основание — указание Автора 2026-12-23 «TD-013 закрывай, PDF - ok»
- План/баг: `doc/ai/qa/0071.pdf-hyphenation.md`
- Ссылки: `doc/ai/bugs/0059.pdf-features-table-overflow.md`

### TD-014
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-22
- Тема: `/web on`, выполненный во время `Working`, не применяется к уже запущенному `Run` (наблюдение BUG 0040)
- Пакеты: `internal/tools` (`web.go`, `interface.go`, `registry.go`), `internal/core` (`loop.go`, `agent.go`), `internal/cmd` (`tui.go`, `tools_filter.go`), `internal/tui` (`tui.go`, `commands.go`, `web_test.go`), `scripts/tui-tmux-test.py`, `doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/manual`
- Источник: `doc/ai/bugs/0040.tui-cursor-outside-editor-pending-zone.md` §9; `build/bugs/0040/check_web.py`
- Симптом/место: `execCtx` фиксирует флаг web tools в `startExec`; включение `/web on` во время `Working` (включая последующий steering-ход) не добавляет `web_search`/`web_fetch` второму запросу к LLM
- Риск: пользователь ожидает немедленного действия `/web on`, но поведение расходится с ожиданием; возможна потеря веб-инструментов в активном ходе
- Решение/объём: вариант A (решение Автора, `D-158`): переключение применяется немедленно к текущему `Run` — набор инструментов вычисляется на каждом шаге из потокобезопасного переключателя (`tools.WebToolsSwitch` + `Registry.SetAvailability`), `/web on` добавляет `web_search`/`web_fetch` в следующий запрос (в т.ч. steering-ход), `/web off` убирает их со следующего шага, вызов отключённого инструмента отклоняется fail-closed до approval-запроса (`tool disabled: web_search (web tools are off; use /web on)`); CLI `we run` сохраняет прежнее поведение
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: `D-158`; unit `TestRegistryAvailabilityFilterFollowsSwitch`/`TestRegistryAvailabilityFilterRaceFree`/`TestWebToolsSwitchContext` (`internal/tools/availability_test.go`), `TestRun_WebToolsToggleAppliesToNextStep`/`TestRun_WebToolsEnabledFromStart` (`internal/core/web_tools_availability_test.go`), `TestWithDynamicWebToolsFollowsSwitch` (`internal/cmd/web_tools_dynamic_test.go`), `TestWebCommandDuringWorkingAppliesToCurrentRun`/`TestWebCommandNewSessionResetsSwitch` (`internal/tui/web_test.go`); tmux `UI-086` (`make tui-tmux-check` — 75/75 PASS, `UI-086` PASS); ДО на ревизии `8f1c9d5`: `TestTD014Repro` FAIL и tmux-драйвер показал `request 2 tools` без `web_search`/`web_fetch`, ПОСЛЕ — `request 2 tools` содержит `web_search`/`web_fetch` и подтверждение «next model step» в транскрипте; `go test ./internal/tools ./internal/core ./internal/cmd ./internal/tui -count=1` PASS; `-race` на затронутых тестах PASS
- Ссылки: `doc/ai/bugs/0040.tui-cursor-outside-editor-pending-zone.md`, `doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/ai/quality/DECISIONS.md` (`D-158`), `doc/ai/qa/TUI-CHECKS.tsv` (`UI-086`)

### TD-015
- Приоритет: P4
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Нет кэширования пересборки транскрипта для очень длинных диалогов (остаток BUG 0016)
- Пакеты: `internal/tui/transcript.go`, `internal/tui/tui.go`, `internal/tui/transcript_cache_test.go`, `doc/ai/qa/0046.tui-transcript-cache.md`
- Источник: `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md` §9; `doc/ai/audit/0076.we-high-cpu-observation.md`
- Симптом/место: `buildTranscriptData` пересобирал и заново оборачивал весь транскрипт на каждом кадре спиннера/потока (до 3 раз за `renderRawAt`), вызывая высокий CPU (~50%) и GC-нагрузку на длинной сессии
- Риск: деградация отзывчивости TUI на очень длинных сессиях (CPU/лаг)
- Решение/объём: кэш обёрнутого транскрипта по ширине (`transcriptRenderData`/`transcriptRenderSignature`) с инвалидацией по версии мутаций элементов и параметрам вида; живые `streamSegments` оборачиваются отдельно поверх кэша; регресс-тесты `TestTranscriptRenderCacheAvoidsFullRewrap`/`TestTranscriptRenderCacheInvalidatesOnMutations`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `go test ./internal/tui ./pkg/markdown -count=1` PASS; синтетический замер 100 кадров (900 элементов): 2,44 с → 0,04 с wall (3,72 с → 0,03 с CPU-сэмплов); протокол `doc/ai/qa/0046.tui-transcript-cache.md`, артефакты `build/bugs/0016/`
- Ссылки: `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md` §10, `doc/ai/audit/0076.we-high-cpu-observation.md`, `doc/ai/qa/0046.tui-transcript-cache.md`

### TD-016
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Не завершена интерактивная обнаруживаемость TUI: остаток `DISC-12..17` (`REQ-TUI-037` PARTIAL, план 0083)
- Пакеты: `internal/tui/command_picker.go`, `internal/tui/config_menu.go`, `internal/tui/discoverability_test.go`, `internal/tui/command_registry_test.go`, `internal/config/source.go`, `scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv`, `doc/SPEC/SPEC.md`, `doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/manual`
- Источник: `doc/ai/plans/0083.plan-tui-discoverability.md` §5.3; `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv`; `REQ-TUI-037`
- Симптом/место: голые формы `/config get|set|unset`, `/config auth set|login`, `/config mcp add|edit|remove`, `/config permissions allow|deny|revoke` дают usage-ошибку вместо интерактивного выбора/подсказки; `DISC-12..17` — OPEN; `REQ-TUI-037` — PARTIAL
- Риск: пользователь, знающий только `/` + `TAB`, упирается в тупик; регрессы обнаруживаемости; неполное соответствие `REQ-TUI-037`
- Решение/объём: S1/S3 плана 0083 — общий helper/picker для операций с ограниченным набором значений (`pkg/menu`), исправить/скрыть completion-токены без аргументов, unit/tmux-чеки и обновление матрицы/`REQ-TUI-037` до PASS
- План/баг: `doc/ai/plans/0083.plan-tui-discoverability.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: остаток `DISC-12..17` закрыт (S1/S3 плана 0083) — `DISC-12/13` (глаголы `get`/`set` не в грамматике, `ADR-0034`/`W-REQ-07`/`W-INV-01`: отклоняются fail-closed с канонической подсказкой и не предлагаются completion) подтверждены `TestFileCommandCompletionNeverOffersGetSetVerbs`/`TestFileCommandsRejectGetSetVerbs`; `DISC-14` — голый `/config unset` открывает выбор сбрасываемых листьев `config.yaml` (`Enter` — сброс, `Esc` — отмена без записи), completion после `/config unset ` предлагает только листья (`config.ConfigOptionKeys`, 136), никогда операции/секции: `TestConfigUnsetPickerInteractive`, `TestConfigUnsetPickerLineMode`, `TestConfigUnsetCompletionOnlyUnsettableLeaves`; `DISC-15` — голый `/auth set|login` открывает выбор провайдера и продолжает скрытым вводом секрета: `TestAuthProviderPickerInteractive`; `DISC-16` — `/mcp add` спрашивает имя и endpoint, `/mcp edit|remove` — выбор сервера: `TestMCPOperationPickersInteractive`; `DISC-17` — `/permissions allow|deny` — выбор инструмента, `/permissions revoke` — выбор существующего правила: `TestPermissionOperationPickersInteractive`; все новые тесты падают ДО фикса (проверено временным откатом `config_menu.go`/`command_picker.go`) и проходят ПОСЛЕ; tmux `UI-068` (59/59 PASS, `build/tui-tmux/report.json`); матрица `TUI-DISCOVERABILITY-MATRIX.tsv` `DISC-01..18` — PASS; `REQ-TUI-037` — PASS в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv` и `doc/ai/quality/EVIDENCE.tsv` (`make trace`); `manual.{ru,en}.md`, `FAQ.md`, `SPEC-T` §5.3b обновлены; CLI-поведение не менялось; протокол `doc/ai/qa/0054.tui-discoverability-disc12-17.md`; гейты: `gofmt -l -s`, `make blanklines-check commands-check command-map-check docs-i18n-check trace-check confdocs-check code-docrefs` — PASS, `go test ./internal/tui ./internal/config ./internal/cmd -count=1` — PASS
- Ссылки: `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv`, `doc/ai/qa/0036.tui-discoverability.md`, `doc/ai/qa/0054.tui-discoverability-disc12-17.md`, `doc/ai/research/0014.tui-discoverability-standards.md`, `TODO.md` (`WE-0086`)

### TD-017
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Не завершён бенчмарк-протокол агентов `we`/`pi`/`opencode`/`codewhale` (план 0087, фазы 2–4)
- Пакеты: `bench/`, `scripts/bench-agents-suite.py`, `doc/ai/qa/0043.agent-benchmark-protocol.md`, `doc/ai/plans/0087.plan-agent-benchmark-protocol.md`
- Источник: `doc/ai/plans/0087.plan-agent-benchmark-protocol.md`; `doc/ai/research/0018.agent-benchmark-dataset-survey.md`; `doc/ai/qa/0043.agent-benchmark-protocol.md`
- Симптом/место: фаза 1 (окружение/обзор) завершена; не готовы задачи `bench/01..05` со скрытыми тестами, харнесс (изолированный workspace, прокси-счётчик, парсинг JSONL, метрики), финальный протокол 0043; не проведены пилот, основная серия 3×5×4=60 прогонов, разбор аномалий; не выполнена redaction-сессия (Фаза 3b) и отчёт (Фаза 4)
- Риск: нет инженерного сравнения зрелости `we` с аналогами со СКО; невозможно подтвердить готовность к реальной работе; незавершённая серия остаётся в рабочем дереве
- Решение/объём: завершить фазы 2–4 плана 0087: задачи/харнесс/протокол, пилот, 60 прогонов, redaction-сессия, сводные таблицы mean±СКО, выводы, `AGENT-LOG`/`STATE`, коммит; артефакты в `build/`/протокол
- План/баг: `doc/ai/plans/0087.plan-agent-benchmark-protocol.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: фазы 2–4 плана 0087 выполнены; серия main (60 прогонов) и redaction-сессия 3b (45 прогонов: send/mask/ask) — протокол doc/ai/qa/0043 §6 и §9; артефакты build/bench-suite/20261222T*-redaction-{send,mask,ask}; ложные срабатывания redaction заведены как BUG 0075; остаток TD-018/S4 (A/B агента `we` с инструментом `idx` против grep-базы) выполнен 2026-12-22 — протокол doc/ai/qa/0055.workspace-index.md §9 (A 9/9, B 8/9; выигрыш в точности, не в шагах/трафике); план 0087 — ВЫПОЛНЕНО
- Ссылки: `doc/ai/qa/0043.agent-benchmark-protocol.md`, `doc/ai/research/0018.agent-benchmark-dataset-survey.md`
- Остаток TD-018/S4 (2026-12-21): A/B-замер агента с встроенным индексом `idx`/`we idx` против grep-базы (меньше шагов/токенов при том же PASS) не выполнялся — ждёт готовности харнесса/серии плана 0087; замеры индекса без агента — `doc/ai/qa/0055.workspace-index.md`

### TD-018
- Приоритет: P1
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Не реализован индекс рабочего пространства `we` (`internal/idx`, `we idx`, инструмент `idx`, замена `tools/weidx`; план 0088 S1–S5)
- Пакеты: `internal/idx`, `internal/cmd`, `internal/tools`, `tools/weidx`, `doc/SPEC`, `doc/manual`, `.agents/skills/context-index`, пилоты (вне `we`)
- Источник: `doc/ai/plans/0088.plan-workspace-index.md`; `doc/ai/adr/0038-workspace-index-in-we.md`; `D-127`; `doc/ai/research/0019.code-index-tools-retrospective.md`
- Симптом/место: `internal/idx` и CLI `we idx build|check|stats|search|sym|refs|file|map|docs` не реализованы; встроенного инструмента `idx` и MCP-моста `we idx mcp` нет; `tools/weidx` ещё используется; S1–S5 (SPEC/TRACE, реализация, инструмент/MCP, замеры, пилоты/ai-rnd) не выполнены; S0 (ADR-0038/D-127) принят
- Риск: навигация агента по репозиторию остаётся на `grep`/`find` и локальных индексаторах; нет единого кэша 0600 и автосвежести; критерии ADR-0038 §6 (≤2 с сборка, ≤5 МБ кэш, p95 ≤50 мс, A/B) не подтверждаются
- Решение/объём: выполнить S1–S5 плана 0088: `REQ`/`AC` и `TRACE`; `internal/idx` (stdlib, JSON-кэш `schema_version` 0600 вне git, `mtime`+размер+`git HEAD`, `O_NOFOLLOW`, редакция секретов), `we idx …`; инструмент `idx` в наборе агента и `we idx mcp`; замеры до/после и A/B (S4); удаление `tools/weidx`, переписывание скила `context-index`; пилоты и отчёт в `ai-rnd`
- План/баг: `doc/ai/plans/0088.plan-workspace-index.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Ссылки: `doc/ai/adr/0038-workspace-index-in-we.md`, `doc/ai/research/0019.code-index-tools-retrospective.md`, `doc/ai/quality/DECISIONS.md` (`D-127`), `TODO.md` (`WE-0092`)
- Доказательство: план `0088` выполнен в объёме `we` (S0–S3, S5 в части `we`; S4 — замеры P1/стенд/полнота, протокол `doc/ai/qa/0055.workspace-index.md`); `internal/idx` (stdlib, Go AST + md/txt секции, кэш `schema_version` 0600/0700 вне git, `O_NOFOLLOW`, автосвежесть по размеру+`mtime`+git HEAD, редакция секретов), CLI `we idx build|check|stats|search|sym|refs|file|map|docs|mcp`, read-only инструмент агента `idx`, stdio MCP `we idx mcp` (7 инструментов, эхо `protocolVersion`, `isError`), `we doctor`-строка; `tools/weidx` удалён, `make index` → `we idx build --maps`, скилы/`AGENTS.md`/SPEC/руководства RU+EN/man обновлены; `REQ-IDX-001..006`, `REQ-SEC-052`, `AC-IDX-001` — PASS в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`, `doc/ai/quality/EVIDENCE.tsv`; тесты `go test ./internal/idx ./internal/cmd ./internal/tools ./internal/perm ./internal/core ./internal/config ./pkg/mcp -count=1` PASS, `go test -race ./internal/idx -count=1` PASS; гейты `make blanklines-check trace-check confdocs-check docs-i18n-check glossary-check man-check commands-check command-map-check code-docrefs secdev-check sast-gate safe-go-scan readme-check index-test` PASS; замеры ADR-0038 §6: сборка 0,178 с (P1)/35 мс (стенд 200 тыс. строк), кэш 1,53 МиБ (P1)/126 КБ, p95 in-process 45,45 мс (P1)/7,96 мс, свежесть 100%, полнота 5/5; остаток — A/B агента (`TD-017`) и пилоты P2…P5/`ai-rnd` (`TD-019`)

### TD-019
- Приоритет: P1
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Не реализован доступ других агентов (opencode/pi/codewhale) к индексу `we`: MCP-мост `we idx mcp`, CLI-baseline, инструкции, замеры (план 0089 S1–S5)
- Пакеты: `internal/cmd`, `doc/SPEC`, `doc/manual`, `AGENTS.md`/скилы пилотов (вне `we`), `doc/ai/qa`
- Источник: `doc/ai/plans/0089.plan-index-other-agents.md`; `doc/ai/adr/0039-index-for-other-agents.md`; `D-128`; `doc/ai/research/0019.code-index-tools-retrospective.md`
- Симптом/место: в рамках `TD-018`/плана 0088 `we idx mcp` реализован (stdio JSON-RPC 2.0: `initialize`/`tools/list`/`tools/call`/`ping`, инструменты `search|symbol|refs|file|map|docs|stats`), контракт закреплён в `SPEC-D` §2.4d/`REQ-IDX-005`, раздел руководства RU/EN добавлен; остаётся: примеры конфигураций opencode/pi/codewhale и инструкции «Навигация» в `AGENTS.md`/скилах пилотов (вне `we`), adoption-замер (≥1 вызов на навигационную сессию у каждого агента), отчёт `doc/ai/qa/NNNN.index-other-agents.md`
- Риск: другие агенты не получают индекс `we` и продолжают строить свои индексаторы; урок research 0019 (подключённый MCP игнорируется) не проверён на практике
- Решение/объём: выполнить S1–S5 плана 0089 после S2–S3 плана 0088: контракт `we idx mcp` в SPEC/TRACE, реализация и тесты (`pkg/mcp`-клиент как проверка), раздел manual RU/EN и примеры конфигураций, инструкции «Навигация по репозиторию», замеры adoption и A/B по протоколу 0087
- План/баг: `doc/ai/plans/0089.plan-index-other-agents.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: S4 — руководство RU/EN (подразделы «Подключение других агентов (opencode, pi, codewhale)» и «Навигация по репозиторию (шаблон)», `docs-i18n-check` PASS), шаблон `ai-rnd/templates/NAVIGATION.md` (зарегистрирован в Makefile/REGULATION §7.5/DOCS-INVENTORY/`templates/AGENTS.md`), разделы «Навигация по репозиторию» в `AGENTS.md` пилотов cterm/cnet/clear-ssh/xlog/aurora-ns220; S5 — adoption 3/3: pi 1 вызов (`mcp__weidx__symbol`), opencode 1 (`weidx.symbol`), codewhale 1 успешный (`mcp_weidx_symbol`, после ошибки имени инструмента), все ответили верно `pkg/fyneterm/widget.go:294`; A/B (pi, 3 вопроса × 3 варианта): A (индекс+инструкция) 3/3, шаги 2,00, 21 448 токенов; B (без индекса/инструкции) 3/3, 2,33, 4 829; C (только инструкция, `--no-mcp`) 0 вызовов индекса, 2/3 — с индексом меньше шагов и точнее ответ, но больше токенов (схемы MCP + `AGENTS.md`; n=1) — зафиксировано как вывод, не долг; протокол `doc/ai/qa/0057.index-other-agents.md`, план 0089 — ВЫПОЛНЕНО, артефакты `build/debt/td019-live/` (не коммитятся), пользовательские MCP-конфиги вне git
- Ссылки: `doc/ai/adr/0039-index-for-other-agents.md`, `doc/ai/plans/0088.plan-workspace-index.md`, `doc/ai/plans/0089.plan-index-other-agents.md`, `doc/ai/quality/DECISIONS.md` (`D-128`), `TODO.md` (`WE-0093`), `doc/ai/qa/0057.index-other-agents.md`
- Сделано (2026-12-21, в рамках TD-018): `we idx mcp` (`internal/idx/mcp.go`, `internal/cmd/idx.go`) + тесты `TestServeMCPProtocol`/`TestMCPWithClient`/`TestMain_IdxMCP`; контракт `SPEC-D` §2.4d, `REQ-IDX-005`; раздел «Индекс рабочего пространства» в `doc/manual/manual.{ru,en}.md`
- Остаток (вне объёма, не долг): расширенный A/B на большем репозитории/вопросах «refs/кто вызывает» (n≥3); проверка прямого exposure у opencode; заметка про Node ≥ 22.19 для codewhale MCP — свойство агента

### TD-020
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-23
- Тема: Не реализованы остаточные возможности представления субагентов: редактирование/копирование промпта, история закрытых вкладок, закрытие running-вкладок (остаток плана 0078)
- Пакеты: `internal/tui` (subagent view/вкладки), `doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/manual`
- Источник: `doc/ai/plans/0078.plan-subagent-prompt-view.md` §4; `D-113`, ADR-0026 §7
- Симптом/место: план 0078 выполнен (S0–S4), но §4 фиксирует вне объёма: редактирование/копирование промпта субагента, закрытие `running`-вкладок (прерывание субагента не в MVP), история закрытых вкладок
- Риск: неполный UX наблюдения за субагентами; функциональность «вне объёма» без решения `D-*` может потеряться (нарушение §5.7.7)
- Решение/объём: решение Автора по объёму (включить/принять `D-*`); при включении — реализовать копирование/редактирование промпта, историю закрытых вкладок, безопасное закрытие running-вкладок с подтверждением/отменой; unit/tmux-тесты, SPEC/руководства
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-23
- Доказательство: `D-167` (решение Автора: вариант C', только TUI); `REQ-TUI-036` (обновлён) и `REQ-TUI-043` (новый) — PASS в `doc/SPEC/TRACE-MAP.tsv`; `SPEC-T` §2.1.9 а/б/в/е/з, `AC-TUI-04`; реализация `internal/tui/subagent.go`/`editor.go`/`tui.go`/`footer.go`, `internal/config/keybindings.go` (`app.subagent.copyPrompt`, умолч. `Alt+C`); unit `TestSubagentCopyPromptAction`/`TestSubagentClosedTabHistory`/`TestSubagentClosedHistoryCap`/`TestSubagentCloseFinishedTabs`/`TestSubagentObservationTabKeyHintAndMouseClose`/`TestSubagentKeybindingDefaults` PASS (`go test ./internal/tui ./internal/config -count=1`); tmux `UI-090` PASS, `UI-058` обновлён под закрытую историю и PASS (`python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux`); протокол `doc/ai/qa/0069.subagent-copy-closed-history.md`, `doc/ai/qa/TUI-CHECKS.tsv` (`UI-090`, `UI-058`); руководства RU/EN. Вне объёма TD-020 (не долг, `D-167`): «редактирование»/follow-up промпта субагенту и отмена running-субагента — отдельные решения/ADR при необходимости (`doc/ai/research/0025.subagent-observation-compare.md` §4)
- Ссылки: `doc/ai/plans/0078.plan-subagent-prompt-view.md`, `doc/ai/adr/0026-subagent-observation.md`, `doc/ai/research/0025.subagent-observation-compare.md` (сравнение аналогов; указатель, статус TD-020 не меняет)

### TD-021
- Приоритет: P4
- Статус: ЗАКРЫТ 2026-12-23
- Тема: Остаток плана 0079: живой повтор на модели инцидента и внешний отчёт провайдеру о текстовых tool-call конвертах
- Пакеты: `internal/llm` (textual tool calls), `doc/ai/qa`, внешние коммуникации
- Источник: `doc/ai/plans/0079.plan-textual-toolcall-class.md` §10/§12
- Симптом/место: S0–S7 и гейты класса выполнены, но живой повтор на модели инцидента (диалект/шлюз) и внешний отчёт провайдеру остаются эксплуатационными действиями (R9)
- Риск: регресс на реальной модели/шлюзе не подтверждён после закрытия; провайдер не уведомлён о дефекте протокола
- Решение/объём: выполнить живой повтор на модели инцидента с фиксацией артефакта/протокола; подготовить и отправить внешний отчёт провайдеру (по согласованию с Автором)
- Доказательство: протокол `doc/ai/qa/0072.textual-toolcall-live-replay.md`; живой повтор 2026-12-23 на `opencode-go/deepseek-v4.1-flash` — `bin/we run --mode json 'Прочитай файл VERSION.txt инструментом read ...'`: структурный `tool_call` `read`, `VERSION.txt` = `0.0.1`, сырой разметки нет, `reason=completed`, 2 шага, 1 tool_call (артефакт `build/qa/0072-live-replay.jsonl`, вне git); текст отчёта провайдеру подготовлен в протоколе §4 (отправка — внешнее действие Автора); решение Автора 2026-12-23 «Давай закроем остатки технического долга», `D-187`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-23
- Ссылки: `doc/ai/plans/0079.plan-textual-toolcall-class.md`, `doc/ai/qa/0030.textual-toolcall-class.md`, `doc/ai/qa/0072.textual-toolcall-live-replay.md`, `doc/ai/adr/0029-textual-toolcall-llm-boundary.md`

### TD-022
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Высокое потребление CPU процессом `we` — воспроизведено и исправлено (аудит 0076, остаток BUG 0016 §9)
- Пакеты: `internal/tui` (`transcript.go`, `tui.go`, `transcript_cache_test.go`), `doc/ai/audit/0076.we-high-cpu-observation.md`, `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md`, `doc/ai/qa/0046.tui-transcript-cache.md`
- Источник: `doc/ai/audit/0076.we-high-cpu-observation.md`; сообщение Автора 2026-12-21
- Симптом/место: две TUI-сессии `we` 2026-12-21 потребляли 64,7% и 34–190% CPU; `gdb`+`addr2line` показали горячий поток в `pkg/markdown.wrapAtoms`, первопричина — `buildTranscriptData` пересобирал и заново переносил весь транскрипт на каждом кадре спиннера/потока (до 3 раз за `renderRawAt`)
- Риск: высокий CPU/GC-нагрузка и лаги TUI на длинных сессиях; ложный вывод «BUG» без воспроизведения
- Решение/объём: кэш обёрнутого транскрипта по ширине (`transcriptRenderData`/`transcriptRenderSignature`, `transcriptCache`) с инвалидацией по версии мутаций элементов и параметрам вида; живые `streamSegments` оборачиваются отдельно поверх кэша; регресс-тесты `TestTranscriptRenderCacheAvoidsFullRewrap`/`TestTranscriptRenderCacheInvalidatesOnMutations`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `doc/ai/audit/0076.we-high-cpu-observation.md` §10 (статус ЗАКРЫТ 2026-12-21), `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md` §10, `TD-015`; коммит `579dba6` (`fix(tui): cache transcript render for long sessions`); `internal/tui/transcript_cache_test.go`; синтетический замер 100 кадров × 900 элементов: 2,44 с → 0,04 с wall (3,72 с → 0,03 с CPU-сэмплов); протокол `doc/ai/qa/0046.tui-transcript-cache.md`
- Ссылки: `doc/ai/audit/0076.we-high-cpu-observation.md`, `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md`, `doc/ai/qa/0046.tui-transcript-cache.md`, `doc/ai/debt/TECH-DEBT.md` (`TD-015`)

### TD-023
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-22
- Тема: 56 известных error-находок `safe-go-scan` в храповике `SAFE-GO-BASELINE.tsv` (внутренний аудит 2026-12, срок 0.0.2)
- Пакеты: `doc/ai/quality/SAFE-GO-BASELINE.tsv`, `tools/safe_go_scan.py`, `Makefile` (`make safe-go-scan`), Go-код по правилам `D-001`/`D-014`/`D-022`
- Источник: `doc/ai/audit/2026-12-internal-audit.md` §4; `doc/ai/quality/SAFE-GO-BASELINE.tsv`
- Симптом/место: базовый храповик содержит 56 error-находок: `D-001` 7 (создание/открытие файлов без `O_NOFOLLOW`/ревью), `D-014` 10 (shell-команды/`sh -c`), `D-022` 39 (игнорирование error `_ = err`); на 2026-12-21 сканирование даёт 53 error (улучшение на 3) и 271 warning; разбор отложен «плановыми дефектами» до 0.0.2
- Риск: fail-open/проглатывание ошибок, shell-инъекции и небезопасные файловые операции остаются в коде; храповик маскирует риск, пока не разобран
- Решение/объём: разобрать каждую находку (исправить или обосновать исключение с `D-*`/записью в `SAST-EXCEPTIONS.tsv`), снизить `SAFE-GO-BASELINE.tsv` до нуля, не ослабляя гейт `make safe-go-scan`; тесты/ревью и отчёт
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: все 53 error-находки разобраны и исправлены в коде (отдельный план не заводился — объём определялся правилами `D-001`/`D-014`/`D-022`); `D-001` (7): `O_NOFOLLOW` в `os.OpenFile` (`internal/audit/audit.go`, `internal/cmd/{diag,export,session}.go`, `internal/tui/commands.go`) через переносимую константу `O_NOFOLLOW` (`openflag_unix.go`/`openflag_other.go` в `internal/audit`, `internal/cmd`, `internal/tui`, по образцу `internal/idx`), регресс-тесты `TestOpenRejectsSymlinkJournal`, `TestSessionExportRejectsSymlinkTarget`, `TestHandleExportRejectsSymlinkTarget` (ДО фикса FAIL, ПОСЛЕ PASS); `D-014` (10): `exec.Command` → `exec.CommandContext(context.Background(), …)` с сохранением поведения (`internal/cmd/{config,ext,mcp}.go`, `internal/tools/sandbox.go`, `internal/tui/editor.go`, `pkg/ext/runtime.go`, `pkg/mcp/client.go`); `D-022` (36): ошибки обработаны — возврат/диагностика (`internal/cliui/input.go`, `internal/cmd/{audit,config,config_models}.go`, `internal/tools/snapshot.go`), либо явно документированный «best-effort» через helper'ы (`restoreTermios` в `internal/cliui/terminal_linux.go`, `writeViewQuiet` в `internal/cmd/config_tree.go`, `writeTerminalQuiet`/`restoreRawQuiet` в `internal/tui/{tui,editor}.go`, `drainBody`/`writeCallbackQuiet` в `pkg/mcp/{http,oauth}.go`), удалён мёртвый `_, _, _, _, _ = …` в `internal/cmd/pack_surface.go`; регресс-тесты `TestReadSecretReturnsPromptWriteError`, `TestWriteTerminalQuietIgnoresWriteError`, `TestDrainBodyIgnoresReadError`, `TestWriteCallbackQuietIgnoresWriteError`; `make safe-go-scan` — `findings=275 errors=0 warnings=275`, exit 0; храповик `doc/ai/quality/SAFE-GO-BASELINE.tsv` перегенерирован (0 правил, 0 error), гейт `tools/safe_go_scan.py` не менялся; `go build ./internal/... ./pkg/... ./cmd/...`, `GOOS=windows go build` тех же пакетов, `go vet`, `gofmt -l -s internal pkg cmd tools` (пусто), `make blanklines-check` (572 files) — PASS; `go test ./internal/... ./pkg/... ./cmd/... -count=1` — PASS (все пакеты; в ходе работы два теста `internal/tui` — `TestBusyFooterShowsCostAfterModelOnlyWhenItFits`, `TestGoldenFrames` — временно падали из-за незакоммиченной правки `internal/tui/footer.go` параллельной сессии, после её завершения PASS); `make readme-check secdev-check sast-gate code-docrefs arch-check commands-check command-map-check docs-i18n-check glossary-check trace-check confdocs-check man-check parity` — PASS; `make debt-check` — только ожидаемый красный флаг `DB-04` (`TD-024` заблокирован); исключений `SAST-EXCEPTIONS.tsv` не потребовалось
- Ссылки: `doc/ai/audit/2026-12-internal-audit.md`, `doc/ai/quality/SAFE-GO-BASELINE.tsv`, `checklists/secure-development.md`

### TD-024
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-23
- Тема: Внешний аудит 0.0.1 не проводился; дата следующего квартального прохода внутреннего аудита не зафиксирована (внутренний аудит 2026-12)
- Пакеты: `doc/ai/audit`, `doc/ai/qa`, процесс
- Источник: `doc/ai/audit/2026-12-internal-audit.md` §4/§6
- Условие/блокер: решение Автора о проведении, сроках и объёме внешнего аудита
- Владелец: Автор (решение), AI (подготовка/проведение)
- Симптом/место: внешний аудит 0.0.1 не проводился (в таблице пробелов: «Запланировать по решению Автора», срок «по решению»); повтор внутреннего аудита — ежеквартально, дата следующего прохода не зафиксирована
- Риск: независимая проверка безопасности/качества не выполнена; внутренний аудит остаётся открытым без владельца и срока
- Решение/объём: получить решение Автора (проводить/срок/объём внешнего аудита); зафиксировать дату следующего квартального прохода внутреннего аудита; по итогам — отчёт/протокол и обновление классов ошибок
- План/баг: `doc/ai/audit/2026-12-internal-audit.md`
- Пересмотр: 2027-03-31
- Обновлено: 2026-12-23
- Доказательство: решение Автора 2026-12-23 (`D-170`): внешний аудит 0.0.1 отложен на неопределённый срок (этап разработки; пересмотр — при подготовке к релизу или по решению Автора); дата следующего квартального внутреннего аудита зафиксирована — не позднее 2027-03-31. Документы: `doc/ai/quality/DECISIONS.md` (`D-170`), `doc/ai/audit/2026-12-internal-audit.md` (статус, §4 — обе строки пробелов, §6). Блокер снят, красный флаг `DB-04` по этому пункту снят
- Ссылки: `doc/ai/audit/2026-12-internal-audit.md`

### TD-025
- Приоритет: P4
- Статус: ЗАКРЫТ 2026-12-21
- Тема: Статус аудита 0072 не актуализирован: «ОТКРЫТО» при закрытых пробелах (аудит 0075, план 0073)
- Пакеты: `doc/ai/audit/0072.interim-spec-compliance-audit.md`, `doc/ai/audit/0075.final-spec-compliance-audit.md`
- Источник: `doc/ai/audit/0072.interim-spec-compliance-audit.md` (шапка, статус); `doc/ai/audit/0075.final-spec-compliance-audit.md` (статус: MUST-пробелы 0072 закрыты)
- Симптом/место: шапка 0072 содержала «Статус: ОТКРЫТО»; 0075 фиксирует, что MUST-пробелы 0072 закрыты, открытые вопросы классифицированы в SPEC-I; аудит 0072 не был помечен как исторический/закрытый
- Риск: реестр открытых аудитов (`make brief`, ручной обзор) показывал несуществующий открытый аудит; доверие к статусам падало
- Решение/объём: актуализирована шапка 0072 — статус «ЗАКРЫТО 2026-12-21» и блок-пометка «ИСТОРИЧЕСКИЙ СНИМОК» со ссылками на 0075/план 0073/TRACE и `TD-025`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-21
- Доказательство: `doc/ai/audit/0072.interim-spec-compliance-audit.md` (шапка: статус ЗАКРЫТО 2026-12-21 + блок «ИСТОРИЧЕСКИЙ СНИМОК»); основание — `doc/ai/audit/0075.final-spec-compliance-audit.md` (статус: «MUST-пробелы 0072 закрыты; открытые вопросы классифицированы в SPEC-I»), `doc/ai/plans/0073.plan-catchup-spec-gaps.md`
- Ссылки: `doc/ai/audit/0072.interim-spec-compliance-audit.md`, `doc/ai/audit/0075.final-spec-compliance-audit.md`, `doc/ai/plans/0073.plan-catchup-spec-gaps.md`

### TD-026
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-23
- Тема: Остаток исследования 0012: TUI-путь звукового уведомления не проверен tmux/PTY; не исследованы громкость/приёмник PulseAudio, звуки error/субагентов; API-кандидаты не оформлены
- Пакеты: `internal/cmd/tui.go`/`run.go`, `internal/tui`, `pkg/ext` (Lua API), `doc/manual/extensions.{ru,en}.md`, `doc/ai/research/0012.ext-sound-lua-pulseaudio.md`
- Источник: `doc/ai/research/0012.ext-sound-lua-pulseaudio.md` §8
- Симптом/место: TUI-путь расширения `beep` проверен по коду, не в tmux/PTY (нужен e2e-тест с mock-LLM + stub `paplay`); не исследованы громкость/выбор приёмника (`--volume`, `PULSE_SINK`), звуки для `error`/субагентов, WAV-ассеты; API-кандидаты (`XDG_RUNTIME_DIR`/`PULSE_SERVER` в `we.exec.run` или `we.env.get`, `we.dir` в Lua, `we.exec.spawn`, hook `question`/`permission`, capability «звук/бип») не имеют `REQ`/`D-*`/плана
- Риск: TUI-путь звука не защищён от регресса; API расширений остаётся неполным без решения
- Решение/объём: добавить tmux/PTY-e2e звука (stub `paplay`); исследовать/зафиксировать громкость/приёмник; по API-кандидатам — решение Автора (`REQ`/`D-*`/план) и реализация либо явный `ОТМЕНЁН`/`ПРИНЯТ`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-23
- Доказательство: `D-176`; tmux `UI-091` PASS (`python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux`: TUI-путь `beep` — `subagent_end` → 2 × `pip.wav`, `agent_settled` → 1 × `beep.wav`, stub `paplay` фиксирует `--server=unix:<runtime>/pulse/native`, `--client-name=we-beep`, `--volume=32768`; WAV генерируются в runtime-каталоге, RIFF/WAVE; раскладка ≤80); `doc/ai/qa/TUI-CHECKS.tsv` (`UI-091`); `doc/ai/research/0012.ext-sound-lua-pulseaudio.md` §8/§10 (громкость/приёмник, звуки `error`/субагентов, disposition API-кандидатов); протокол `doc/ai/qa/0070.sound-notify-tui-and-api.md`; unit `TestAgentSettledSoundExtensionInvokesPaplay`, e2e `E2E-017` (без изменений); `make tui-tmux-check` — 80/80 PASS
- Ссылки: `doc/ai/research/0012.ext-sound-lua-pulseaudio.md`, `doc/ai/bugs/0064.beep-wrong-event-agent-end.md`, `.agents/skills/we-ext-sound-notify/SKILL.md`

### TD-027
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Остаток исследования 0005: не проверены живьём терминальные возможности TUI и производительность на длинных сессиях
- Пакеты: `internal/tui`, `internal/tui/long_session_perf_test.go`, `scripts/tui-tmux-test.py`, `scripts/tui-pty-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`, `doc/SPEC/SPEC-I-open-issues.md`
- Источник: `doc/ai/research/0005.pi-tui-deep-analysis.md` §6
- Симптом/место: не проверялись живьём inline-изображения (Kitty/iTerm2), LaTeX/Mermaid, OAuth-диалоги, extension-диалоги/виджеты/оверлеи, Windows/WSL-раскладка, медленные SSH-терминалы; не измерялась производительность на очень длинных сессиях; часть вопросов вынесена в `SPEC-I` (`OPEN-16`, `OPEN-17`)
- Риск: заявленные терминальные возможности и поведение на медленных линиях не подтверждены; производительность длинных сессий неизвестна
- Решение/объём: составить план проверок (что достижимо на стендах) и выполнить живые прогоны/замеры; недостижимое оформить через `D-*`/`OPEN-*` с датой пересмотра; результаты — в `doc/ai/qa`/`research`
- План/баг: `doc/ai/plans/0096.plan-terminal-stand-checks.md`, `doc/ai/bugs/0081.clipboard-paste-ctrl-v-missing.md`, `doc/ai/bugs/0082.long-session-append-quadratic.md`
- Пересмотр: 2027-01-22
- Обновлено: 2026-12-22
- Доказательство: план `0096` выполнен; протокол `doc/ai/qa/0064.terminal-stand-checks.md`: аудит 7 пунктов TD-027 (inline-изображения — не реализованы, метка `@path` + LLM image-блок, tmux `UI-079`; LaTeX/Mermaid — текстовый fallback `pkg/markdown/render.go:74-80`, `UI-079`; OAuth: LLM OAuth нет по `D-51`/`OPEN-04`, MCP OAuth — CLI-апплет, fail-closed пути проверены живьём; extension-диалоги/виджеты/оверлеи — `UI-080`/`UI-081` + unit `uihost_test.go`/`custom_overlay_test.go`; Windows — `GOOS=windows go build ./...` и `go vet` PASS; медленный терминал — PTY slow-reader 512 Б/4 мс (76 394 байта, 46 кадров, маркеры DEC 2026 чередуются, OSC 133, двойной Ctrl+C — выход 0) и `TestLongSessionSlowTerminalNoHang`; длинные сессии — `TestLongSessionRenderBudget`/`BenchmarkLongSession*`: 1200 ходов ≈ 21,6 тыс. строк — холодная обёртка 49,9 мс, кадр 80x24 170 µs, прокрутка 175 µs, heap 5,9 МиБ, append 8,31 мс/op (квадратично — `BUG 0082`)). Гейты: `make tui-tmux-check` — 70/70 PASS (ДО: 67/67 на `b5f0a3b` в worktree), `make tui-pty-check`/`make cli-pty-check` — PASS, `go test ./internal/tui ./pkg/markdown ./pkg/ext ./internal/cmd -count=1` — PASS. Недостижимое живьём (реальные Kitty/iTerm2, внешний OAuth/браузер, Windows/WSL, реальная медленная SSH-линия, буфер обмена ОС) — `D-143` (пересмотр 2027-01-22), `OPEN-16`, `OPEN-14`. Попутно заведены `BUG 0081` (вставка `Ctrl+V`/`Alt+V` не реализована, `SPEC-T` §2.1.3/§3.2) и `BUG 0082` (O(N²) `appendElement`). Основание закрытия: указание Автора 2026-12-22 о продолжении устранения техдолга по FIFO до конца; оставшиеся вопросы — решения Автора (`OPEN-16` объём возможностей, `BUG 0081` объём вставки)
- Ссылки: `doc/ai/plans/0096.plan-terminal-stand-checks.md`, `doc/ai/qa/0064.terminal-stand-checks.md`, `doc/ai/research/0005.pi-tui-deep-analysis.md` §6a, `doc/SPEC/SPEC-I-open-issues.md` (`OPEN-16`/`OPEN-17`), `doc/ai/bugs/0081.clipboard-paste-ctrl-v-missing.md`, `doc/ai/bugs/0082.long-session-append-quadratic.md`

### TD-028
- Приоритет: P2
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Нарушен инвариант `INV-CFG-002`: опции `redaction.markers.*` (и вложенные листья) недоступны через команду раздела и TUI-автодополнение
- Пакеты: `internal/tui/config_menu.go`, `internal/tui/command_registry.go`, `internal/cmd/config_files.go`, `internal/cmd/redaction.go`, `internal/cmd/config_kv.go`, `internal/config/tree.go`, `doc/SPEC/SPEC.md`, `doc/SPEC/SPEC-W-command-map.md`, `doc/ai/qa/CONFIG-SURFACE.tsv`, `internal/tui/*_test.go`, `internal/cmd/*_test.go`, `scripts/tui-tmux-test.py`
- Источник: указание Автора 2026-12-21: «Все опции конфигурационных файлов для просмотра и редактирования ДОЛЖНЫ быть доступны через команду TUI и CLI. Доказательство от противного: markers раздела redaction не доступны. Зафиксируй в спецификации. Запиши в тех.долг. Открой план устранения замечания»; `INV-CFG-002`, `W-REQ-13`, `W-INV-06`
- Симптом/место: `we redaction markers`/`/redaction markers` и `we redaction style`/`/redaction style` отклоняются (`unknown operation`/`command removed`); `we redaction` без аргументов на TTY не открывает дерево; TUI-автодополнение `/config redaction ` предлагает сегменты `markers` → `prefix`, но `/config redaction markers prefix` падает (нужен точечный путь `redaction.markers.prefix`, которого подсказки не дают); тот же класс у `limits.*`/`output.*`/`ui.*`; листья `redaction.yaml` (`projects.<workspace>.policy`) не адресуемы путём; ручной `we config redaction.markers.prefix` и интерактивное дерево `/config` работают; `CONFIG-SURFACE.tsv` устарела (содержит `get`/`set` и `/redaction markers`). Аудит всех параметров (2026-12-21, протокол `0049`, матрица `CONFIG-INVARIANT-AUDIT.tsv`, 274 строки): 267 листьев дерева (config 136, keys 64, models 31, mcp 13, permissions 17, trust 3, auth 3) + `redaction.yaml` + проектные аналоги; прямой путь CLI/TUI распознаёт 266/267 (отказ `config:models` — коллизия с retired branch), `MenuSource.Get` 267/267, полная запись/сброс 240, `OP_ONLY` 19, `SET_RESTRICTED` 5, `UNSET_RESTRICTED` 2; TUI-автодополнение — тупики 148/267: 85 вложенных листьев config (`redaction.*` 9, `limits.*` 13, `sessions.*` 8, `retry.*` 8, `compaction.*` 7, `extensions.*` 7, `output.*` 7, `terminal.*` 7, `timeout.*` 4, `branchSummary.*` 4, `paths.*` 3, `tools.*` 3, `images.*` 2, `markdown.*` 2, `ui.*` 1), 62 шаблонных (`models` 28, `permissions` 16, `mcp` 13, `auth` 3, `trust` 2; литеральные `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]`), 1 коллизия; `redaction.*` (9 листьев) недоступны через `we redaction`/`/redaction`; `redaction.yaml` лист не адресуем; проектные `.we/config.yaml`/`.we/models.yaml` — CLI `--path` работает, TUI не адресует; `.we/mcp.yaml` — CLI частично (`edit` без `--scope`, пути только global), TUI нет; `.we/permissions.yaml` — только чтение (`loadProjectLocal`); сопутствующее: TUI `/mcp enable|disable|expose|probe|call|login|logout` и `/permissions mode` отклоняются (нет узлов в дереве при наличии в CLI/`W-TREE`)
- Риск: пользователь TUI/CLI не может достичь опций раздела redaction (и других вложенных/шаблонных листьев) без знания точечного синтаксиса; 148/267 листьев недостижимы через TUI-автодополнение, 9 — через команду redaction, проектные аналоги частично недоступны; нарушение `INV-CFG-002`/`REQ-TUI-037`; дрейф справки/матрицы `CONFIG-SURFACE.tsv` не ловится гейтом
- Решение/объём: выполнить план 0090 (ГОТОВ К ИСПОЛНЕНИЮ, решения `D-130` приняты 2026-12-21): S1 — TUI-автодополнение/грамматика путей (85 вложенных + 62 шаблонных листа, полные точечные пути и конкретные экземпляры, без тупиков, `unset <TAB>`); S2 — командные поверхности: `models` как pi-алиас `enabledModels` (коллизия `config:models` снята, retired-hint сохранён), `redaction.yaml` путь `projects.<workspace>.policy` + дерево/операции команды `redaction` (вариант A: `redaction.*` в `config`), TUI-операции `mcp` (7) и `permissions mode`; S3 — проектные аналоги: `--path FILE` (`config`/`models`/`mcp`) и `--scope project [--project <ws>]` (`mcp` включая `edit`) в CLI+TUI, `.we/permissions.yaml` — read-only исключение `W-REQ-14`; S4 — гейт `make config-coverage-check` по всем листьям/шаблонам/проектным аналогам/операциям с whitelist `W-REQ-14`, живая матрица `CONFIG-INVARIANT-AUDIT.tsv`, `CONFIG-SURFACE.tsv` — историческая; S5 — unit/PTY/tmux-чеки и протокол QA; S6 — документация RU/EN и закрытие с `INV-CFG-002` PASS
- План/баг: `doc/ai/plans/0090.plan-config-option-accessibility.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: план 0090 выполнен (S1–S6, статус ВЫПОЛНЕНО; протокол `doc/ai/qa/0061.config-option-accessibility.md`); `INV-CFG-002` — PASS в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`/`doc/ai/quality/EVIDENCE.tsv`; гейт `make config-coverage-check` PASS (274 строки `CONFIG-INVARIANT-AUDIT.tsv`: 247 PASS + 26 PASS-OP + 1 PASS-RO, `TUI_автодополнение` OK у всех листьев; `internal/config`, `internal/cmd`, `internal/tui`, `tools/configcoverage`), `make command-map-check` PASS, `make config-matrix-check` PASS (30 строк); tmux `UI-073..UI-078` PASS (`make tui-tmux-check` 67/67, 0 FAIL), PTY `cli-pty-check`/`tui-pty-check` PASS; закрыты остатки S1–S4: 85 вложенных листьев — полные точечные пути и нормализация сегментов, 62 шаблонных — конкретные экземпляры (без литеральных `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]`), `config:models` — pi-алиас `enabledModels` (retired-hint без записи), `redaction.yaml` — путь `projects.<workspace>.policy`/дерево/операции, проектные `--path FILE`/`--scope project [--project <ws>]` в CLI↔TUI (`.we/permissions.yaml` read-only, `W-REQ-14`), `/models provider|model` и `mcp:enable|disable|expose|probe|call|login|logout`/`permissions:mode` маршрутизируются TUI через общий слой CLI-апплетов; `CONFIG-SURFACE.tsv` — историческая; документация RU/EN (manual, man, `we --help`) сверена; основание закрытия — указания Автора 2026-12-21 и решения `D-130`
- Ссылки: `doc/SPEC/SPEC.md` (`INV-CFG-002`), `doc/SPEC/SPEC-W-command-map.md` (`W-REQ-13/14/15`/`W-INV-06`), `doc/ai/adr/0034-top-level-config-file-commands.md`, `doc/ai/quality/DECISIONS.md` (`D-130`), `doc/ai/qa/CONFIG-SURFACE.tsv` (историческая), `doc/ai/qa/0050.config-invariant-audit.md`, `doc/ai/qa/0061.config-option-accessibility.md`, `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`, `doc/ai/plans/0083.plan-tui-discoverability.md`

### TD-029
- Приоритет: P3
- Статус: ЗАКРЫТ 2026-12-22
- Тема: Автоподсветка команд в рендере транскрипта TUI красит любой текст (LLM, инструменты, пользователь, сервис), включая подстроки путей (`foo/config/bar`)
- Пакеты: `internal/tui/transcript.go`, `internal/tui/tui.go`, `internal/tui/hints_test.go`, `internal/tui/trust_menu.go`, `internal/tui/redaction_prompt.go`, `internal/tui/editor.go`, `doc/SPEC/SPEC-T-tui-pi-parity.md`
- Источник: `doc/ai/bugs/0069.transcript-keyword-highlight-all-output.md`; сообщение Автора 2026-12-21: «При отображении текста в окне журнала комнды (типа /config или /redaction) подсвечиваются. Даже, если это вывод утилит… Подсвечивать нужно команды в тех сообщениях, кторые выводят комнады (например справка или подсказки TUI, но не вывод LLM)… Заоди BUG с подтверждением, запишем пока в техдолг»; уточнение «автоматическая подкраска ключевых слов - плохая идея»; `REQ-TUI-025`
- Симптом/место: `appendTranscriptRow` (`internal/tui/transcript.go:1052`) безусловно вызывает `highlightHintLine` для каждой строки транскрипта (LLM/пользователь/инструмент/сервис); `highlightHintLine` (`internal/tui/tui.go:424-444`) ищет `strings.Contains` без границы токена и без учёта вида элемента, поэтому `/config` в `foo/config/bar`, `/redaction`, `/help`, `/models` и `we models|auth|config` подсвечиваются в произвольном тексте и выводе утилит; `/help` и подсказки должны подсвечиваться (`REQ-TUI-025`); подтверждено репро `TestRepro0069` (FAIL; артефакт `build/bugs/0069/repro-before.txt`), происхождение `b4bff65`/`8a1d653`
- Риск: ложная подсветка вводит в заблуждение (часть пути/текста выглядит командой), нарушена область `REQ-TUI-025`; данные/работа не ломаются (визуальный дефект); регресс не ловится — нет негативных тестов на отсутствие подсветки в произвольном выводе
- Решение/объём: выполнить фикс BUG 0069: ограничить подсветку команд сообщениями-справкой/подсказками (не применять к произвольному тексту LLM/пользователя/инструментов/сервиса), матчинг по границе токена (`foo/config/bar` — не команда), сохранить подсветку `/help` и подсказок (стартовый бриф, настройка, trust/redaction/approval); добавить регресс-тесты (негативные + позитивные, граница токена), при необходимости tmux-чек; минимальный дифф без смены контрактов/архитектуры; закрыть BUG 0069 и `TD-029` с доказательством
- План/баг: `doc/ai/bugs/0069.transcript-keyword-highlight-all-output.md`
- Пересмотр: 2027-01-20
- Обновлено: 2026-12-22
- Доказательство: BUG 0069 ИСПРАВЛЕН (2026-12-22): подсветка команд ограничена `Hint`-элементами/строками (`transcriptElement.Hint`/`viewRow.hint`, `sayHint`, `isStartupBriefLine`) и матчингом по границе токена (`highlightHintLine`, `isHintSlashCommand`); регресс-тесты `TestTranscriptHighlightOnlyHintRows`, `TestHighlightHintLineTokenBoundaries`, `TestTranscriptHintAndHelpRowsKeepHighlight` (ДО фикса FAIL в worktree `90603b0` → ПОСЛЕ PASS); `go test ./internal/tui -count=1` PASS, `gofmt -l -s internal pkg cmd tools` пусто, `make blanklines-check` `ok (572 files)`, doc-гейты (`commands-check command-map-check docs-i18n-check trace-check confdocs-check code-docrefs man-check readme-check parity`) PASS
- Ссылки: `doc/ai/bugs/0069.transcript-keyword-highlight-all-output.md`, `doc/SPEC/SPEC.md` (`REQ-TUI-025`), `doc/SPEC/SPEC-T-tui-pi-parity.md` (`REQ-TUI-025`), `internal/tui/transcript.go`, `internal/tui/tui.go`, `internal/tui/hints_test.go`

## Журнал изменений состояний (append-only)

2026-12-19: TD-001, TD-002, TD-003 — реестр заведён по аудиту 0049 и запросу Автора; статус В РАБОТЕ, планы 0050–0057 заведены.
2026-12-20: TD-001 — ЗАКРЫТ по указанию Автора: план 0052 выполнен, REQ-TUI-011..018 PASS, tmux 28/28 PASS (0 FAIL), `make check` PASS на ревизии `4563d23`; терминальные расширения — OPEN-08/OPEN-16 (SPEC-I).
2026-12-20: TD-004 — заведён по указанию Автора после дефекта 0018 (автоматизация тестирования TUI/CLI конфигурации/автодополнения/fuzz/вывода/подсказок); план 0066 ЧЕРНОВИК.
2026-12-20: TD-003/TD-004 — дополнены остатком WE-0072 (HTTP/SOCKS5 прокси, D-101/ADR-0024) по указанию Автора «записать недоделанное в техдолг»: полный `make check`/`go test ./...` и фиксация после параллельной миграции CLI/TUI (TD-003); прямые mock-proxy тесты TUI executor/summarizer, compaction, `WE_OFFLINE` для SOCKS5 и percent-encoded credentials HTTP-прокси в transport (TD-004).
2026-12-20: TD-004 — расширен остатком BUG 0036 (вариант A, коммит `1c4ad83`): не добавлен tmux-чек (следующий свободный `UI-NNN`, на момент записи заняты `UI-041`/`UI-042`) на восстановление после `max-tokens` (склейка текста, `tool_result`-ошибка/переиздание `tool_use`, лимит 8 продолжений); unit-регрессы `TestRun_MaxTokens*` PASS; активных долгов остаётся 3 (лимит 3, без красного флага).
2026-12-20: TD-002 — ЗАКРЫТ по указанию Автора: план 0053 выполнен, расширения/рантаймы/MCP/пилот `make ext-pilot-check` 12/12 PASS, `REQ-EXT-*`/`REQ-MCP-001`/`REQ-SKILL-001`/`REQ-SEC-*` PASS.
2026-12-20: TD-003 — ЗАКРЫТ по указанию Автора: планы 0050/0051/0054/0057 выполнены, CLI/TUI/конфигурация/i18n/документация/UX/паритет/релиз подтверждены `make check`/протоколами, `REQ-CFG-009`/`REQ-CLI-*`/`REQ-DOC-*`/`REQ-UX-001`/`REQ-COMPAT-001`/`REQ-QA-010` PASS.
2026-12-20: TD-004 — ЗАКРЫТ по указанию Автора: план 0066 выполнен, `CONFIG-TEST-MATRIX.tsv` (30 строк, 0 OPEN), `make fuzz-smoke` (6 целей), `UI-045` (BUG 0036), `make check` PASS; активных долгов 0.
2026-12-21: TD-005..TD-027 — заведены по указанию Автора «Оформи ВСЕ недоделанные плана, баги, исследования, аудиты как технический долг по факту»: BUG 0067/0050 и остатки BUG 0065/0066/0046/0055/0054/0037/0038/0056/0059/0040/0016, планы 0083/0087/0088/0089 и остатки 0084 S4/0078/0079, аудиты 0076/0072 и действия внутреннего аудита (SAFE-GO ratchet 56, внешний аудит/квартальный повтор), исследования 0012 §8/0005 §6; сводка пересчитана debt_check.py --update; красный флаг — активный долг > 3 и заблокированные TD-006/TD-022/TD-024.

2026-12-21: TD-025 — ЗАКРЫТ: статус аудита 0072 актуализирован («ЗАКРЫТО 2026-12-21» + блок «ИСТОРИЧЕСКИЙ СНИМОК» со ссылками на 0075/план 0073/TRACE); основание — 0075 (MUST-пробелы 0072 закрыты, открытые вопросы — SPEC-I).
2026-12-21: TD-008 — ЗАКРЫТ: лимит 100 для TUI-истории (`recordHistory` → `cliui.DefaultHistoryLimit`), unit `TestEditorHistoryLimit` (ДО FAIL → ПОСЛЕ PASS), tmux `UI-064` (раздельная история prompt/`/`-команд без смешения), `scripts/tui-tmux-test.py` 55/55 PASS; SPEC-T §2.1.4 уже содержал лимит 100; журнал BUG 0066 §12.
2026-12-21: TD-015 — ЗАКРЫТ: кэш обёрнутого транскрипта по ширине (`transcriptRenderData`/`transcriptRenderSignature`, `transcriptCache`) с инвалидацией по версии мутаций и параметрам вида; коммит `579dba6`; `TestTranscriptRenderCacheAvoidsFullRewrap`/`TestTranscriptRenderCacheInvalidatesOnMutations`; замер 100 кадров × 900 элементов: 2,44 с → 0,04 с wall (3,72 с → 0,03 с CPU-сэмплов); протокол `doc/ai/qa/0046.tui-transcript-cache.md`.
2026-12-21: TD-022 — ЗАКРЫТ: аудит 0076 воспроизведён (горячий поток `pkg/markdown.wrapAtoms`, ~50% CPU) и исправлен вместе с `TD-015`/BUG 0016 §9 (коммит `579dba6`); статус аудита 0076 — ЗАКРЫТ 2026-12-21 (§10), протокол `doc/ai/qa/0046.tui-transcript-cache.md`.
2026-12-21: TD-007 — ЗАКРЫТ: валидатор `validateToolSchema` (`internal/cmd/tool_schema.go`) проверяет вложенные типы JSON Schema при загрузке инструментов расширений и MCP; невалидный инструмент пропускается с предупреждением; unit `TestValidateToolSchemaValid`/`TestValidateToolSchemaInvalid`, интеграционные `TestRegisterExtensionRejectsInvalidToolSchema`/`TestRegisterMCPRejectsInvalidToolSchema`; `PARITY.tsv` `P-015` — `match` (схемы валидируются на загрузке); `go test ./internal/cmd ./pkg/ext ./pkg/mcp ./internal/llm ./internal/tools` PASS.
2026-12-21: TD-012 — ЗАКРЫТ: tmux `UI-065` (окно прокрутки редактора с завершающим `\n`) и `UI-066` (ответы модальных мастеров не пишутся в историю редактора), `scripts/tui-tmux-test.py` — 57/57 PASS; `doc/ai/qa/TUI-CHECKS.tsv`, SKILL (`UI-001..066`), `0001.tui-pi-parity.md`, журналы BUG 0038 §12 / BUG 0056 §12.
2026-12-21: TD-011 — ЗАКРЫТ: word-aware перенос редактора (по последнему пробелу перед словом, CJK-границы, принудительный для длинных слов) и ширина `cols-1` (79 на 80 колонках); unit `TestEditorVisualRowsWordWrap`/`TestEditorWrapWidthReservesCursorColumn`/`TestSoftWrapWordAwareUpDown`, tmux `UI-067` (58/58 PASS), `SPEC-T` §2.1.4, журнал BUG 0037 §12.
2026-12-21: TD-028 — заведён по указанию Автора: зафиксирован инвариант `INV-CFG-002` (все опции конфигурационных файлов доступны для просмотра/записи/сброса через команды CLI и TUI), уточнения `W-REQ-13`/`W-INV-06`; контрпример — `redaction.markers.*` (`we redaction markers`/`/redaction markers` отклоняются, TUI-автодополнение `/config redaction ...` ведёт в тупик, нужен точечный путь); план `0090` (ЧЕРНОВИК); `INV-CFG-002` в TRACE/EVIDENCE — FAIL до исправления.
2026-12-21: TD-028 — выполнен аудит инварианта по ВСЕМ параметрам (указание Автора «Проверить инвариант для ВСЕХ параметров»): протокол `doc/ai/qa/0050.config-invariant-audit.md`, матрица `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` (274 строки: 267 листьев дерева + `redaction.yaml` + проектные аналоги); выявлено: прямой путь CLI/TUI 266/267 (`config:models` — коллизия retired branch), TUI-автодополнение — тупики 148/267 (85 вложенных config, 62 шаблонных, 1 коллизия), `redaction.*` 9 листьев недоступны через команду redaction, лист `redaction.yaml` не адресуем, проектные `.we/config.yaml`/`.we/models.yaml` — только CLI `--path`, `.we/mcp.yaml` — CLI частично, `.we/permissions.yaml` — read-only, TUI без project scope; сопутствующие TUI-дефекты `/mcp` (7 операций) и `/permissions mode`; план 0090 обновлён (S1–S6, решения §5).
2026-12-21: TD-028 — приняты решения Автора `D-130` (указание «Какие нужны решения автора? Давай решим, чтобы план был готов»): `config:models` — pi-алиас `enabledModels` (канонический путь `config:enabledModels`, retired-hint сохранён); `redaction` — вариант A (ADR-0034: `redaction.*` в `config`, `redaction.yaml` путь/дерево/операции команды `redaction`); проектные `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml` — `--path FILE`/`--scope project [--project <ws>]` в CLI+TUI, `.we/permissions.yaml` — read-only (`W-REQ-14`); утверждён whitelist `W-REQ-13/14/15`; TUI-операции `mcp` (7) и `permissions mode` добавляются, `command-map-check` сверяет операции; `CONFIG-SURFACE.tsv` — историческая, живая матрица `CONFIG-INVARIANT-AUDIT.tsv`; план 0090 — ГОТОВ К ИСПОЛНЕНИЮ; `SPEC.md` `INV-CFG-002`, `SPEC-W` `W-REQ-14/15`, W-TREE `redaction` путь обновлены; новый ADR не требуется.
2026-12-21: TD-005 — ЗАКРЫТ: канон грамматики `redaction policy` восстановлен (CLI `we redaction policy [ask|mask|send] [--scope user|project]`, TUI `/redaction policy [ask|mask|send] [session|project|global]`, без аргументов — показать, глаголы `get`/`set`/`show` — код 2 с подсказкой канона без записи); справка, реестр TUI, manual RU+EN, FAQ, man, SPEC-D/SPEC, TRACE и матрицы обновлены; введён гейт `make command-map-check` (`internal/cmd/command_map_test.go`: деревья `W-TREE-CLI`/`W-TREE-TUI`, операции, `W-BIND` по Go-структурам, запрет форм, отказ `get`/`set` для 8 файловых команд; цель в `make check`); тесты CLI/TUI и tmux `UI-061` обновлены (58/58 PASS); протокол `doc/ai/qa/0049.command-grammar-canonical.md`, BUG 0067 — ИСПРАВЛЕН; активный долг 16, красный флаг `DB-04` остаётся (`TD-006`, `TD-024` заблокированы, 16 > 3).
2026-12-21: TD-029 — заведён по указанию Автора («Заоди BUG с подтверждением, запишем пока в техдолг»): BUG 0069 — автоподсветка команд в рендере транскрипта TUI (`transcript.go:1052` + `tui.go:424-444`) красит любой текст (LLM/инструменты/пользователь/сервис), включая `foo/config/bar`; подтверждено репро `TestRepro0069` (артефакт `build/bugs/0069/repro-before.txt`); `REQ-TUI-025`; активный долг +1.
2026-12-21: TD-009 — ЗАКРЫТ: выполнен S4 плана 0084 — (1) sweep вспомогательных HTTP-клиентов: `pkg/mcp/http.go` больше не применяет суммарный `http.Client.Timeout` к SSE (заголовки — `ResponseHeaderTimeout`, JSON-тело — суммарный таймер, поток — idle-таймаут `idleTimeoutReader`), тесты `pkg/mcp/http_timeout_test.go`; probe/doctor/ext — короткие запросы, без изменений; (2) частичный текст при обрыве сохраняется в истории (маскированно), печатается `we run` и остаётся в транскрипте TUI (`internal/core/{agent,agent_model}.go`, `internal/cmd/run.go`, `internal/tui/tui.go`), регрессы в core/cmd/tui; (3) `Outcome` в HTML-экспорте сессии (`internal/session/html.go`), `we doctor` — без изменений; (4) живой длинный прогон TUI с реальным провайдером `bigpc-q4/qwen4-35b-a3b`: 3 хода, `Esc`-обрыв на потоке — частичный текст 920 символов остался на экране и в JSONL, `run-outcome` `user_aborted`, следующий ход `DONE`; протокол `doc/ai/qa/0051.http-partial-outcome-live.md`, артефакты `build/debt/td009-live/`.
2026-12-22: TD-006 — ЗАКРЫТ: BUG 0050 (артефакт на строке верхней линейки редактора TUI) исправлен вне очереди по указанию Автора: первопричина — literal `\t` в thinking-строках модели (модель ширины `we` 4 клетки против 8-колоночных tab stop терминала) давала фактическую ширину строки `cols+Δ` (Δ=1/5/7 на скриншотах 00:01/09:25/09:20), auto-wrap переносил хвост (`┃`) на строку линейки, а differential-рендерер пропускал неизменённую строку линейки; фикс — `sanitize` в `thinkingViewRows` (`internal/tui/transcript.go`), `fitTerminalRow` (`\t`→4 пробела + кламп `VisibleWidth` до `cols`) для всех строк кадра fullscreen (`internal/tui/tui.go`) и regular (`internal/tui/regular.go`), принудительная перерисовка строк верхней/нижней линеек в differential-кадрах; регресс-тесты `TestThinkingTabRowDoesNotSpillOntoRuleRow` (ДО FAIL → ПОСЛЕ PASS) и `TestFitTerminalRowExpandsTabsAndClamps` (`internal/tui/thinking_tab_width_test.go`, эмулятор tab stop 8); `go test ./internal/tui ./pkg/markdown -count=1` PASS, `make blanklines-check` PASS (547 files); репро в `pkg/vt` (cterm, 121×30); BUG 0050 — ИСПРАВЛЕН; фикс вошёл в коммит `9aa6044` (параллельная сессия включила правку по D-08); активный долг 14, красный флаг `DB-04` остаётся (`TD-024` заблокирован, 14 > 3).

2026-12-21: TD-016 — ЗАКРЫТ: остаток `DISC-12..17` (план 0083, S1/S3) закрыт — глаголы `get`/`set` не в грамматике и не предлагаются completion (`W-REQ-07`/`W-INV-01`; `DISC-12/13` — PASS с регресс-тестами), голые формы открывают выбор/ввод: `/config unset` — выбор сбрасываемых листьев `config.yaml` (completion только листья, `config.ConfigOptionKeys`), `/auth set|login` — выбор провайдера + скрытый ввод, `/mcp add` — ввод имени и endpoint, `/mcp edit|remove` — выбор сервера, `/permissions allow|deny` — выбор инструмента, `/permissions revoke` — выбор существующего правила; `Esc` отменяет без записи; `internal/tui/command_picker.go`, `internal/tui/config_menu.go`, `internal/config/source.go`; unit `TestFileCommandCompletionNeverOffersGetSetVerbs`, `TestConfigUnsetPickerInteractive`, `TestConfigUnsetPickerLineMode`, `TestConfigUnsetCompletionOnlyUnsettableLeaves`, `TestAuthProviderPickerInteractive`, `TestMCPOperationPickersInteractive`, `TestPermissionOperationPickersInteractive` (падают ДО, проходят ПОСЛЕ); tmux `UI-068` (59/59 PASS); матрица `TUI-DISCOVERABILITY-MATRIX.tsv` `DISC-01..18` PASS; `REQ-TUI-037` — PASS (TRACE/EVIDENCE); manual RU/EN, FAQ, SPEC-T §5.3b; протокол `doc/ai/qa/0054.tui-discoverability-disc12-17.md`.
2026-12-22: TD-019 — ЗАКРЫТ: план 0089 S4–S5 выполнен — руководство RU/EN (подключение opencode/pi/codewhale и шаблон «Навигация по репозиторию»), шаблон `ai-rnd/templates/NAVIGATION.md` (+ Makefile/REGULATION/DOCS-INVENTORY), разделы «Навигация по репозиторию» в `AGENTS.md` пилотов cterm/cnet/clear-ssh/xlog/aurora-ns220; adoption 3/3 (pi/opencode/codewhale — ≥1 вызов индекса через MCP, ответы верны), A/B на pi (3 вопроса × 3 варианта): с индексом меньше шагов и точнее, но больше токенов (n=1, зафиксировано как вывод); протокол `doc/ai/qa/0057.index-other-agents.md`, артефакты `build/debt/td019-live/`.
2026-12-22: TD-017 — ЗАКРЫТ по итогам redaction-сессии 3b и Фазы 4 плана 0087 (протокол qa/0043 §9; 45 прогонов send/mask/ask; найдены ложные срабатывания redaction — BUG 0075).
2026-12-22: TD-023 — ЗАКРЫТ: 53 error-находки `safe-go-scan` разобраны и исправлены в коде (`D-001` 7 — `O_NOFOLLOW`, `D-014` 10 — `CommandContext`, `D-022` 36 — обработка либо документированный best-effort), регресс-тесты на симлинки и quiet-write, `SAFE-GO-BASELINE.tsv` перегенерирован (0 error), `make safe-go-scan` — `errors=0` exit 0; гейт не ослаблен; красный флаг `DB-04` остаётся (`TD-024` заблокирован).

2026-12-22: TD-029 — ЗАКРЫТ: BUG 0069 исправлен — подсветка команд ограничена `Hint`-элементами/строками (`transcriptElement.Hint`/`viewRow.hint`, `sayHint`, `isStartupBriefLine`) и матчингом по границе токена (`highlightHintLine`, `isHintSlashCommand`); регресс-тесты `TestTranscriptHighlightOnlyHintRows`, `TestHighlightHintLineTokenBoundaries`, `TestTranscriptHintAndHelpRowsKeepHighlight` (ДО фикса FAIL в worktree `90603b0` → ПОСЛЕ PASS); `go test ./internal/tui -count=1` PASS, `gofmt -l -s internal pkg cmd tools` пусто, `make blanklines-check` `ok (572 files)`, doc-гейты PASS; красный флаг `DB-04` остаётся (`TD-024` заблокирован, активный долг 8 > 3).

2026-12-22: TD-028 — ЗАКРЫТ: план 0090 выполнен (S1–S6, ВЫПОЛНЕНО) — инвариант `INV-CFG-002` доказан гейтом `make config-coverage-check` (274 строки `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`: 247 PASS + 26 PASS-OP + 1 PASS-RO, `TUI_автодополнение` = OK у всех листьев; `internal/config`, `internal/cmd`, `internal/tui`, `tools/configcoverage`), `make command-map-check` PASS, `make config-matrix-check` PASS (30 строк); tmux `UI-073..UI-078` PASS (`make tui-tmux-check` 67/67, 0 FAIL), PTY `cli-pty-check`/`tui-pty-check` PASS; протокол `doc/ai/qa/0061.config-option-accessibility.md`; `INV-CFG-002` → PASS в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`/`doc/ai/quality/EVIDENCE.tsv`; закрыты 85 вложенных листьев (полные точечные пути, нормализация сегментов), 62 шаблонных (конкретные экземпляры без литеральных `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]`), `config:models` — pi-алиас `enabledModels` (retired-hint без записи), `redaction.yaml` — путь `projects.<workspace>.policy`/дерево/операции, проектные `--path FILE`/`--scope project [--project <ws>]` в CLI↔TUI (`.we/permissions.yaml` read-only, `W-REQ-14`), `/models provider|model` и `mcp:enable|disable|expose|probe|call|login|logout`/`permissions:mode` маршрутизируются TUI через общий слой CLI-апплетов; `CONFIG-SURFACE.tsv` — историческая; красный флаг `DB-04` остаётся (`TD-024` заблокирован, активный долг > 3).
2026-12-22: TD-027 — ЗАКРЫТ: стендовые проверки терминальных возможностей TUI и длинных сессий выполнены (план 0096, протокол `doc/ai/qa/0064.terminal-stand-checks.md`): tmux `UI-079..UI-081` (`make tui-tmux-check` 70/70 PASS, ДО — 67/67), PTY slow-reader, `TestLongSessionRenderBudget`/`BenchmarkLongSession*` (1200 ходов ≈ 21,6 тыс. строк: кадр 170 µs, прокрутка 175 µs, cold wrap 49,9 мс, heap 5,9 МиБ), Windows-кросс-сборка; недостижимое живьём — `D-143` (пересмотр 2027-01-22), `OPEN-16`, `OPEN-14`; попутно заведены `BUG 0081` (`Ctrl+V`/`Alt+V` вставка из буфера) и `BUG 0082` (O(N²) `appendElement`).

2026-12-22: TD-014 — ЗАКРЫТ по решению Автора (вариант A, `D-158`): `/web on|off` во время `Working` применяется немедленно к текущему `Run` — набор инструментов вычисляется на каждом шаге из потокобезопасного переключателя (`tools.WebToolsSwitch` + `Registry.SetAvailability`; `Names`/`SortedNames`/`Get`/`ExecuteWithPolicy` и `toolDefinitions` учитывают флаг на каждом вызове), `/web on` печатает подтверждение о применении к следующему шагу и добавляет `web_search`/`web_fetch` в следующий запрос (включая steering-ход), `/web off` убирает их со следующего шага, поздний вызов отключённого инструмента отклоняется fail-closed (`tool disabled: web_search (web tools are off; use /web on)`) до approval-запроса; CLI `we run` без изменений; unit `TestRegistryAvailabilityFilterFollowsSwitch`/`TestRegistryAvailabilityFilterRaceFree`/`TestWebToolsSwitchContext`, `TestRun_WebToolsToggleAppliesToNextStep`/`TestRun_WebToolsEnabledFromStart`, `TestWithDynamicWebToolsFollowsSwitch`, `TestWebCommandDuringWorkingAppliesToCurrentRun`/`TestWebCommandNewSessionResetsSwitch`; tmux `UI-086` PASS (`make tui-tmux-check` — 75/75); ДО (`8f1c9d5`): `TestTD014Repro` FAIL и `request 2 tools` без web-инструментов; активный долг уменьшился на 1, красный флаг `DB-04` сохраняется (`TD-024` заблокирован, активный долг > 3).
