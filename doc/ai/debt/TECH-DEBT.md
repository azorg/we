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
Активный долг: 3 (ОТКРЫТ 1, В РАБОТЕ 2, ЗАБЛОКИРОВАН 0)
Не активный: 1 (ПРИНЯТ 0, ПЕРЕДАНО 0, ЗАКРЫТ 1, ОТМЕНЁН 0)
Очередь возврата (FIFO): TD-002, TD-003, TD-004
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
- Статус: В РАБОТЕ 2026-12-19
- Тема: Не завершена платформа расширений: capability/события, Go/Python в sandbox, MCP OAuth/exposure, подпись и пилот
- Пакеты: `pkg/ext`, `pkg/mcp`, `internal/cmd`, `internal/core`, `internal/tools`, `doc/manual`, `doc/ai/qa`
- Источник: `doc/ai/audit/0049.spec-compliance-gap.md`; запрос Автора о техдолге 2026-12-19
- Симптом/место: `pkg/ext` умеет манифест/Lua/pack/state, Lua tools подключены в `run/TUI`, MCP поддерживает stdio+HTTP; но нет единого capability-API/событий/hooks/команд/флагов/провайдеров/рендереров, запуска Go/Python из ядра в bwrap-профиле `D-36`, MCP OAuth/exposure/tool_search/rug-pull, подписи пакетов, документации автора RU/EN и пилота `AC-EXT-01`
- Риск: MUST `REQ-EXT-001/010/020/030`, `REQ-MCP-001`, `REQ-SKILL-001`, `REQ-SEC-010/023/037` не закрыты; расширения сообщества нельзя безопасно и документированно создавать/запускать
- Решение/объём: выполнить план 0053 срезами (capability/events → Go/Python bwrap → prompt/skill → MCP OAuth/exposure → пакеты/подпись → docs RU/EN + пилот ≥12 задач ≥80%); для подписи/каталога предварительно получить решение Автора (`OPEN-13`); безопасность — негативные тесты и fail-closed
- План/баг: `doc/ai/plans/0053.plan-extensions-capabilities-mcp.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-19
- Доказательство: 
- Ссылки: `doc/ai/plans/0053.plan-extensions-capabilities-mcp.md`, `doc/ai/audit/0049.spec-compliance-gap.md`

### TD-003
- Приоритет: P2
- Статус: В РАБОТЕ 2026-12-19
- Тема: Не завершены полная схема конфигурации/i18n, CLI-поверхность, документация RU/EN, UX-приёмка, паритет и релиз 0.0.1
- Пакеты: `internal/config`, `internal/cmd`, `internal/tui`, `doc/manual`, `doc/man`, `doc/SPEC`, `scripts`, `Makefile`, `e2e`
- Источник: `doc/ai/audit/0049.spec-compliance-gap.md`; запрос Автора о техдолге 2026-12-19
- Симптом/место: схема `Config` покрывает часть `SPEC-B/D/T`, `/settings` — числовое меню, нет `pkg/i18n`/`ui.lang`/`/lang`, части опций/подкоманд `SPEC-D` §2 (`--models`, `-r`, `--fork`, ресурсные флаги, `--offline`, `--verbose`, `--export`, `pack/update/list`), нет полного комплекта руководств RU/EN и `docs-i18n-check`, нет `TRACE.tsv`/полного набора гейтов, 6 `planned`-строк `PARITY.tsv`, нет протокола `AC-UX-001` и приёмки/релиза 0.0.1
- Риск: `REQ-CFG-009`, `REQ-CLI-001/003/004`, `REQ-DOC-001/005/010`, `REQ-UX-001`, `REQ-COMPAT-001`, `REQ-QA-010`, `AC-REL-001` остаются незакрытыми; релиз 0.0.1 и self-hosting блокируются
- Решение/объём: выполнить планы 0050 (трассировка/гейты), 0051 (схема/меню/i18n/UX), 0054 (CLI/`internal/cliui`), 0057 (docs RU/EN/`docs-i18n-check`/паритет/приёмка/релиз); решения Автора по `OPEN-03/04/06/11/12/13/17` получить до соответствующих срезов
- План/баг: `doc/ai/plans/0050.plan-spec-traceability-gates.md`, `doc/ai/plans/0051.plan-config-settings-i18n.md`, `doc/ai/plans/0054.plan-cli-surface.md`, `doc/ai/plans/0057.plan-docs-ux-parity-release.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-19
- Доказательство: 
- Ссылки: `doc/ai/plans/0050.plan-spec-traceability-gates.md`, `doc/ai/plans/0051.plan-config-settings-i18n.md`, `doc/ai/plans/0054.plan-cli-surface.md`, `doc/ai/plans/0057.plan-docs-ux-parity-release.md`, `doc/ai/audit/0049.spec-compliance-gap.md`

### TD-004
- Приоритет: P2
- Статус: ОТКРЫТ 2026-12-20
- Тема: Полностью не автоматизировано тестирование управления конфигурацией TUI/CLI, автодополнения, fuzz, корректности вывода и подсказок
- Пакеты: `internal/cliui`, `internal/config`, `internal/cmd`, `internal/tui`, `scripts/cli-pty-test.py`, `scripts/tui-tmux-test.py`, `doc/ai/qa`
- Источник: указание Автора 2026-12-20 после дефекта 0018 (`doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`): тестирование TUI/CLI — техдолг, нужна полная автоматизация, включая fuzz, корректность вывода (флуд в консоли) и корректность подсказок
- Симптом/место: проверки покрывают отдельные срезы, но нет полной матрицы способов управления конфигурацией CLI↔TUI, систематических тестов автодополнения (TUI registry/аргументы/`TAB`/`@`/fuzzy и CLI line completer), fuzz-целей для парсеров/машин состояний/редактора, скриншот-проверок корректности вывода/переносов/курсора/чистоты stdout и side-by-side проверки корректности подсказок/help/usage
- Риск: регрессии вида 0018 (флуд/дублирование при перерисовке), неверные/устаревшие подсказки, падения/зависания парсеров и автодополнения на неожиданном вводе, дрейф CLI↔TUI проходят в коридор/релиз незамеченными
- Решение/объём: выполнить план 0066 срезами: матрица покрытия `CONFIG-TEST-MATRIX.tsv`, harness видимого вывода PTY/tmux, параметризованные тесты всех способов конфигурации CLI/TUI, автодополнения, fuzz-цели с seed-корпусом и smoke-гейтом, golden/screen-тесты вывода и подсказок; закрытие `TD-004` — по матрице без пробелов и зелёным гейтам
- План/баг: `doc/ai/plans/0066.plan-config-cli-tui-test-automation.md`, `doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`
- Пересмотр: 2027-01-19
- Обновлено: 2026-12-20
- Доказательство:
- Ссылки: `doc/ai/plans/0066.plan-config-cli-tui-test-automation.md`, `doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`, `doc/ai/qa/0016.corridor-0.0.1.md`

## Журнал изменений состояний (append-only)

2026-12-19: TD-001, TD-002, TD-003 — реестр заведён по аудиту 0049 и запросу Автора; статус В РАБОТЕ, планы 0050–0057 заведены.
2026-12-20: TD-001 — ЗАКРЫТ по указанию Автора: план 0052 выполнен, REQ-TUI-011..018 PASS, tmux 28/28 PASS (0 FAIL), `make check` PASS на ревизии `4563d23`; терминальные расширения — OPEN-08/OPEN-16 (SPEC-I).
2026-12-20: TD-004 — заведён по указанию Автора после дефекта 0018 (автоматизация тестирования TUI/CLI конфигурации/автодополнения/fuzz/вывода/подсказок); план 0066 ЧЕРНОВИК.
