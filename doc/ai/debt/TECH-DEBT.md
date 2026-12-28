# ТЕХНИЧЕСКИЙ ДОЛГ — РЕЕСТР

| Поле | Значение |
|---|---|
| Файл | `doc/ai/debt/TECH-DEBT.md` |
| Дата | 2026-12-19 |
| Владелец | Автор (приоритет/решения), AI (исполнение) |
| Норматив | `REGULATION.md` §5.7 |
| Статус | действует |

Реестр — генерируемые сводка и индекс; записи ведутся отдельными
файлами `doc/ai/debt/NNNN.<тема>.md` (ID `TD-NNN`; номер файла — 4-значная
запись того же номера). Запись не удаляется; сводка и индекс ниже
генерируются `debt_check.py --update` и руками не правятся.
Очередь возврата — FIFO внутри приоритета (`P1` → `P4`, затем ID).
Красный флаг (стоп новой разработки) — по §5.7.5; проверка — гейт
`debt-check`.

## Сводка (генерируется; не править вручную)

```
<!-- DEBT-SUMMARY:BEGIN -->
Активный долг: 1 (ОТКРЫТ 0, В РАБОТЕ 1, ЗАБЛОКИРОВАН 0)
Не активный: 30 (ПРИНЯТ 0, ПЕРЕДАНО 0, ЗАКРЫТ 30, ОТМЕНЁН 0)
Очередь возврата (FIFO): TD-031
Красный флаг: НЕТ
<!-- DEBT-SUMMARY:END -->
```

## Реестр (генерируется; не править вручную)

<!-- DEBT-INDEX:BEGIN -->
| ID | Файл | Приоритет | Статус |
|---|---|---|---|
| `TD-001` | [0001](0001.tui-engine-pi-parity.md) | P1 | ЗАКРЫТ 2026-12-20 |
| `TD-002` | [0002](0002.extensions-platform.md) | P1 | ЗАКРЫТ 2026-12-20 |
| `TD-003` | [0003](0003.config-cli-docs-release.md) | P2 | ЗАКРЫТ 2026-12-20 |
| `TD-004` | [0004](0004.config-cli-tui-test-automation.md) | P2 | ЗАКРЫТ 2026-12-20 |
| `TD-005` | [0005](0005.command-grammar-redaction-policy.md) | P1 | ЗАКРЫТ 2026-12-21 |
| `TD-006` | [0006](0006.tui-editor-top-rule-artifact.md) | P2 | ЗАКРЫТ 2026-12-22 |
| `TD-007` | [0007](0007.nested-json-schema-validation.md) | P2 | ЗАКРЫТ 2026-12-21 |
| `TD-008` | [0008](0008.tui-editor-history-limit.md) | P2 | ЗАКРЫТ 2026-12-21 |
| `TD-009` | [0009](0009.http-client-timeout-sweep.md) | P2 | ЗАКРЫТ 2026-12-21 |
| `TD-010` | [0010](0010.timeout-retry-decision-and-outcome-observability.md) | P3 | ЗАКРЫТ 2026-12-21 |
| `TD-011` | [0011](0011.tui-editor-word-wrap-width.md) | P3 | ЗАКРЫТ 2026-12-21 |
| `TD-012` | [0012](0012.missing-tui-tmux-scenarios.md) | P4 | ЗАКРЫТ 2026-12-21 |
| `TD-013` | [0013](0013.pdf-hyphenation-and-acceptance.md) | P4 | ЗАКРЫТ 2026-12-23 |
| `TD-014` | [0014](0014.web-toggle-noop-during-working.md) | P3 | ЗАКРЫТ 2026-12-22 |
| `TD-015` | [0015](0015.transcript-render-cache.md) | P4 | ЗАКРЫТ 2026-12-21 |
| `TD-016` | [0016](0016.tui-discoverability-disc12-17.md) | P2 | ЗАКРЫТ 2026-12-21 |
| `TD-017` | [0017](0017.agent-benchmark-protocol.md) | P2 | ЗАКРЫТ 2026-12-22 |
| `TD-018` | [0018](0018.workspace-index.md) | P1 | ЗАКРЫТ 2026-12-21 |
| `TD-019` | [0019](0019.index-for-other-agents.md) | P1 | ЗАКРЫТ 2026-12-22 |
| `TD-020` | [0020](0020.subagent-view-remaining-capabilities.md) | P3 | ЗАКРЫТ 2026-12-23 |
| `TD-021` | [0021](0021.textual-toolcall-live-replay.md) | P4 | ЗАКРЫТ 2026-12-23 |
| `TD-022` | [0022](0022.high-cpu-observation.md) | P2 | ЗАКРЫТ 2026-12-21 |
| `TD-023` | [0023](0023.safe-go-scan-baseline.md) | P2 | ЗАКРЫТ 2026-12-22 |
| `TD-024` | [0024](0024.external-and-quarterly-audit.md) | P3 | ЗАКРЫТ 2026-12-23 |
| `TD-025` | [0025](0025.audit-0072-status-stale.md) | P4 | ЗАКРЫТ 2026-12-21 |
| `TD-026` | [0026](0026.sound-notify-tui-and-api.md) | P3 | ЗАКРЫТ 2026-12-23 |
| `TD-027` | [0027](0027.terminal-stand-checks.md) | P3 | ЗАКРЫТ 2026-12-22 |
| `TD-028` | [0028](0028.config-invariant-redaction-markers.md) | P2 | ЗАКРЫТ 2026-12-22 |
| `TD-029` | [0029](0029.transcript-command-highlight.md) | P3 | ЗАКРЫТ 2026-12-22 |
| `TD-030` | [0030](0030.test-coverage-below-80.md) | P2 | ЗАКРЫТ 2026-12-24 |
| `TD-031` | [0031](0031.index-sqlite-spec.md) | P2 | В РАБОТЕ 2026-12-28 |
<!-- DEBT-INDEX:END -->

## Журнал изменений состояний (append-only)

2026-12-23: формат долга переведён на отдельные файлы `doc/ai/debt/NNNN.<тема>.md` (4-значная нумерация; `TD-001..TD-029` → `0001..0029`), реестр `TECH-DEBT.md` — генерируемые сводка и индекс; содержимое записей и журнал сохранены (D-190).
2026-12-19: TD-001, TD-002, TD-003 — реестр заведён по аудиту 0049 и запросу Автора; статус В РАБОТЕ, PLAN-0050–0057 заведены.
2026-12-20: TD-001 — ЗАКРЫТ по указанию Автора: PLAN-0052 выполнен, REQ-TUI-011..018 PASS, tmux 28/28 PASS (0 FAIL), `make check` PASS на ревизии `4563d23`; терминальные расширения — OPEN-08/OPEN-16 (SPEC-I).
2026-12-20: TD-004 — заведён по указанию Автора после BUG-0018 (автоматизация тестирования TUI/CLI конфигурации/автодополнения/fuzz/вывода/подсказок); PLAN-0066 ЧЕРНОВИК.
2026-12-20: TD-003/TD-004 — дополнены остатком WE-0072 (HTTP/SOCKS5 прокси, D-101/ADR-0024) по указанию Автора «записать недоделанное в техдолг»: полный `make check`/`go test ./...` и фиксация после параллельной миграции CLI/TUI (TD-003); прямые mock-proxy тесты TUI executor/summarizer, compaction, `WE_OFFLINE` для SOCKS5 и percent-encoded credentials HTTP-прокси в transport (TD-004).
2026-12-20: TD-004 — расширен остатком BUG-0036 (вариант A, коммит `1c4ad83`): не добавлен tmux-чек (следующий свободный `UI-NNN`, на момент записи заняты `UI-041`/`UI-042`) на восстановление после `max-tokens` (склейка текста, `tool_result`-ошибка/переиздание `tool_use`, лимит 8 продолжений); unit-регрессы `TestRun_MaxTokens*` PASS; активных долгов остаётся 3 (лимит 3, без красного флага).
2026-12-20: TD-002 — ЗАКРЫТ по указанию Автора: PLAN-0053 выполнен, расширения/рантаймы/MCP/пилот `make ext-pilot-check` 12/12 PASS, `REQ-EXT-*`/`REQ-MCP-001`/`REQ-SKILL-001`/`REQ-SEC-*` PASS.
2026-12-20: TD-003 — ЗАКРЫТ по указанию Автора: PLAN-0050/0051/0054/0057 выполнены, CLI/TUI/конфигурация/i18n/документация/UX/паритет/релиз подтверждены `make check`/протоколами, `REQ-CFG-009`/`REQ-CLI-*`/`REQ-DOC-*`/`REQ-UX-001`/`REQ-COMPAT-001`/`REQ-QA-010` PASS.
2026-12-20: TD-004 — ЗАКРЫТ по указанию Автора: PLAN-0066 выполнен, `CONFIG-TEST-MATRIX.tsv` (30 строк, 0 OPEN), `make fuzz-smoke` (6 целей), `UI-045` (BUG-0036), `make check` PASS; активных долгов 0.
2026-12-21: TD-005..TD-027 — заведены по указанию Автора «Оформи ВСЕ недоделанные плана, баги, исследования, аудиты как технический долг по факту»: BUG-0067/0050 и остатки BUG-0065/0066/0046/0055/0054/0037/0038/0056/0059/0040/0016, PLAN-0083/0087/0088/0089 и остатки 0084 S4/0078/0079, AUDIT-0076/0072 и действия внутреннего аудита (SAFE-GO ratchet 56, внешний аудит/квартальный повтор), RS-0012 §8/0005 §6; сводка пересчитана debt_check.py --update; красный флаг — активный долг > 3 и заблокированные TD-006/TD-022/TD-024.

2026-12-21: TD-025 — ЗАКРЫТ: статус AUDIT-0072 актуализирован («ЗАКРЫТО 2026-12-21» + блок «ИСТОРИЧЕСКИЙ СНИМОК» со ссылками на 0075/PLAN-0073/TRACE); основание — 0075 (MUST-пробелы 0072 закрыты, открытые вопросы — SPEC-I).
2026-12-21: TD-008 — ЗАКРЫТ: лимит 100 для TUI-истории (`recordHistory` → `cliui.DefaultHistoryLimit`), unit `TestEditorHistoryLimit` (ДО FAIL → ПОСЛЕ PASS), tmux `UI-064` (раздельная история prompt/`/`-команд без смешения), `scripts/tui-tmux-test.py` 55/55 PASS; SPEC-T §2.1.4 уже содержал лимит 100; журнал BUG-0066 §12.
2026-12-21: TD-015 — ЗАКРЫТ: кэш обёрнутого транскрипта по ширине (`transcriptRenderData`/`transcriptRenderSignature`, `transcriptCache`) с инвалидацией по версии мутаций и параметрам вида; коммит `579dba6`; `TestTranscriptRenderCacheAvoidsFullRewrap`/`TestTranscriptRenderCacheInvalidatesOnMutations`; замер 100 кадров × 900 элементов: 2,44 с → 0,04 с wall (3,72 с → 0,03 с CPU-сэмплов); протокол `doc/ai/qa/0046.tui-transcript-cache.md`.
2026-12-21: TD-022 — ЗАКРЫТ: AUDIT-0076 воспроизведён (горячий поток `pkg/markdown.wrapAtoms`, ~50% CPU) и исправлен вместе с `TD-015`/BUG-0016 §9 (коммит `579dba6`); статус AUDIT-0076 — ЗАКРЫТ 2026-12-21 (§10), протокол `doc/ai/qa/0046.tui-transcript-cache.md`.
2026-12-21: TD-007 — ЗАКРЫТ: валидатор `validateToolSchema` (`internal/cmd/tool_schema.go`) проверяет вложенные типы JSON Schema при загрузке инструментов расширений и MCP; невалидный инструмент пропускается с предупреждением; unit `TestValidateToolSchemaValid`/`TestValidateToolSchemaInvalid`, интеграционные `TestRegisterExtensionRejectsInvalidToolSchema`/`TestRegisterMCPRejectsInvalidToolSchema`; `PARITY.tsv` `P-015` — `match` (схемы валидируются на загрузке); `go test ./internal/cmd ./pkg/ext ./pkg/mcp ./internal/llm ./internal/tools` PASS.
2026-12-21: TD-012 — ЗАКРЫТ: tmux `UI-065` (окно прокрутки редактора с завершающим `\n`) и `UI-066` (ответы модальных мастеров не пишутся в историю редактора), `scripts/tui-tmux-test.py` — 57/57 PASS; `doc/ai/qa/TUI-CHECKS.tsv`, SKILL (`UI-001..066`), `0001.tui-pi-parity.md`, журналы BUG-0038 §12 / BUG-0056 §12.
2026-12-21: TD-011 — ЗАКРЫТ: word-aware перенос редактора (по последнему пробелу перед словом, CJK-границы, принудительный для длинных слов) и ширина `cols-1` (79 на 80 колонках); unit `TestEditorVisualRowsWordWrap`/`TestEditorWrapWidthReservesCursorColumn`/`TestSoftWrapWordAwareUpDown`, tmux `UI-067` (58/58 PASS), `SPEC-T` §2.1.4, журнал BUG-0037 §12.
2026-12-21: TD-028 — заведён по указанию Автора: зафиксирован инвариант `INV-CFG-002` (все опции конфигурационных файлов доступны для просмотра/записи/сброса через команды CLI и TUI), уточнения `W-REQ-13`/`W-INV-06`; контрпример — `redaction.markers.*` (`we redaction markers`/`/redaction markers` отклоняются, TUI-автодополнение `/config redaction ...` ведёт в тупик, нужен точечный путь); `PLAN-0090` (ЧЕРНОВИК); `INV-CFG-002` в TRACE/EVIDENCE — FAIL до исправления.
2026-12-21: TD-028 — выполнен аудит инварианта по ВСЕМ параметрам (указание Автора «Проверить инвариант для ВСЕХ параметров»): протокол `doc/ai/qa/0050.config-invariant-audit.md`, матрица `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` (274 строки: 267 листьев дерева + `redaction.yaml` + проектные аналоги); выявлено: прямой путь CLI/TUI 266/267 (`config:models` — коллизия retired branch), TUI-автодополнение — тупики 148/267 (85 вложенных config, 62 шаблонных, 1 коллизия), `redaction.*` 9 листьев недоступны через команду redaction, лист `redaction.yaml` не адресуем, проектные `.we/config.yaml`/`.we/models.yaml` — только CLI `--path`, `.we/mcp.yaml` — CLI частично, `.we/permissions.yaml` — read-only, TUI без project scope; сопутствующие TUI-дефекты `/mcp` (7 операций) и `/permissions mode`; PLAN-0090 обновлён (S1–S6, решения §5).
2026-12-21: TD-028 — приняты решения Автора `D-130` (указание «Какие нужны решения автора? Давай решим, чтобы план был готов»): `config:models` — pi-алиас `enabledModels` (канонический путь `config:enabledModels`, retired-hint сохранён); `redaction` — вариант A (ADR-0034: `redaction.*` в `config`, `redaction.yaml` путь/дерево/операции команды `redaction`); проектные `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml` — `--path FILE`/`--scope project [--project <ws>]` в CLI+TUI, `.we/permissions.yaml` — read-only (`W-REQ-14`); утверждён whitelist `W-REQ-13/14/15`; TUI-операции `mcp` (7) и `permissions mode` добавляются, `command-map-check` сверяет операции; `CONFIG-SURFACE.tsv` — историческая, живая матрица `CONFIG-INVARIANT-AUDIT.tsv`; PLAN-0090 — ГОТОВ К ИСПОЛНЕНИЮ; `SPEC.md` `INV-CFG-002`, `SPEC-W` `W-REQ-14/15`, W-TREE `redaction` путь обновлены; новый ADR не требуется.
2026-12-21: TD-005 — ЗАКРЫТ: канон грамматики `redaction policy` восстановлен (CLI `we redaction policy [ask|mask|send] [--scope user|project]`, TUI `/redaction policy [ask|mask|send] [session|project|global]`, без аргументов — показать, глаголы `get`/`set`/`show` — код 2 с подсказкой канона без записи); справка, реестр TUI, manual RU+EN, FAQ, man, SPEC-D/SPEC, TRACE и матрицы обновлены; введён гейт `make command-map-check` (`internal/cmd/command_map_test.go`: деревья `W-TREE-CLI`/`W-TREE-TUI`, операции, `W-BIND` по Go-структурам, запрет форм, отказ `get`/`set` для 8 файловых команд; цель в `make check`); тесты CLI/TUI и tmux `UI-061` обновлены (58/58 PASS); протокол `doc/ai/qa/0049.command-grammar-canonical.md`, BUG-0067 — ИСПРАВЛЕН; активный долг 16, красный флаг `DB-04` остаётся (`TD-006`, `TD-024` заблокированы, 16 > 3).
2026-12-21: TD-029 — заведён по указанию Автора («Заоди BUG с подтверждением, запишем пока в техдолг»): BUG-0069 — автоподсветка команд в рендере транскрипта TUI (`transcript.go:1052` + `tui.go:424-444`) красит любой текст (LLM/инструменты/пользователь/сервис), включая `foo/config/bar`; подтверждено репро `TestRepro0069` (артефакт `build/bugs/0069/repro-before.txt`); `REQ-TUI-025`; активный долг +1.
2026-12-21: TD-009 — ЗАКРЫТ: выполнен S4 PLAN-0084 — (1) sweep вспомогательных HTTP-клиентов: `pkg/mcp/http.go` больше не применяет суммарный `http.Client.Timeout` к SSE (заголовки — `ResponseHeaderTimeout`, JSON-тело — суммарный таймер, поток — idle-таймаут `idleTimeoutReader`), тесты `pkg/mcp/http_timeout_test.go`; probe/doctor/ext — короткие запросы, без изменений; (2) частичный текст при обрыве сохраняется в истории (маскированно), печатается `we run` и остаётся в транскрипте TUI (`internal/core/{agent,agent_model}.go`, `internal/cmd/run.go`, `internal/tui/tui.go`), регрессы в core/cmd/tui; (3) `Outcome` в HTML-экспорте сессии (`internal/session/html.go`), `we doctor` — без изменений; (4) живой длинный прогон TUI с реальным провайдером `bigpc-q4/qwen4-35b-a3b`: 3 хода, `Esc`-обрыв на потоке — частичный текст 920 символов остался на экране и в JSONL, `run-outcome` `user_aborted`, следующий ход `DONE`; протокол `doc/ai/qa/0051.http-partial-outcome-live.md`, артефакты `build/debt/td009-live/`.
2026-12-22: TD-006 — ЗАКРЫТ: BUG-0050 (артефакт на строке верхней линейки редактора TUI) исправлен вне очереди по указанию Автора: первопричина — literal `\t` в thinking-строках модели (модель ширины `we` 4 клетки против 8-колоночных tab stop терминала) давала фактическую ширину строки `cols+Δ` (Δ=1/5/7 на скриншотах 00:01/09:25/09:20), auto-wrap переносил хвост (`┃`) на строку линейки, а differential-рендерер пропускал неизменённую строку линейки; фикс — `sanitize` в `thinkingViewRows` (`internal/tui/transcript.go`), `fitTerminalRow` (`\t`→4 пробела + кламп `VisibleWidth` до `cols`) для всех строк кадра fullscreen (`internal/tui/tui.go`) и regular (`internal/tui/regular.go`), принудительная перерисовка строк верхней/нижней линеек в differential-кадрах; регресс-тесты `TestThinkingTabRowDoesNotSpillOntoRuleRow` (ДО FAIL → ПОСЛЕ PASS) и `TestFitTerminalRowExpandsTabsAndClamps` (`internal/tui/thinking_tab_width_test.go`, эмулятор tab stop 8); `go test ./internal/tui ./pkg/markdown -count=1` PASS, `make blanklines-check` PASS (547 files); репро в `pkg/vt` (cterm, 121×30); BUG-0050 — ИСПРАВЛЕН; фикс вошёл в коммит `9aa6044` (параллельная сессия включила правку по D-08); активный долг 14, красный флаг `DB-04` остаётся (`TD-024` заблокирован, 14 > 3).

2026-12-21: TD-016 — ЗАКРЫТ: остаток `DISC-12..17` (PLAN-0083, S1/S3) закрыт — глаголы `get`/`set` не в грамматике и не предлагаются completion (`W-REQ-07`/`W-INV-01`; `DISC-12/13` — PASS с регресс-тестами), голые формы открывают выбор/ввод: `/config unset` — выбор сбрасываемых листьев `config.yaml` (completion только листья, `config.ConfigOptionKeys`), `/auth set|login` — выбор провайдера + скрытый ввод, `/mcp add` — ввод имени и endpoint, `/mcp edit|remove` — выбор сервера, `/permissions allow|deny` — выбор инструмента, `/permissions revoke` — выбор существующего правила; `Esc` отменяет без записи; `internal/tui/command_picker.go`, `internal/tui/config_menu.go`, `internal/config/source.go`; unit `TestFileCommandCompletionNeverOffersGetSetVerbs`, `TestConfigUnsetPickerInteractive`, `TestConfigUnsetPickerLineMode`, `TestConfigUnsetCompletionOnlyUnsettableLeaves`, `TestAuthProviderPickerInteractive`, `TestMCPOperationPickersInteractive`, `TestPermissionOperationPickersInteractive` (падают ДО, проходят ПОСЛЕ); tmux `UI-068` (59/59 PASS); матрица `TUI-DISCOVERABILITY-MATRIX.tsv` `DISC-01..18` PASS; `REQ-TUI-037` — PASS (TRACE/EVIDENCE); manual RU/EN, FAQ, SPEC-T §5.3b; протокол `doc/ai/qa/0054.tui-discoverability-disc12-17.md`.
2026-12-22: TD-019 — ЗАКРЫТ: PLAN-0089 S4–S5 выполнен — руководство RU/EN (подключение opencode/pi/codewhale и шаблон «Навигация по репозиторию»), шаблон `ai-rnd/templates/NAVIGATION.md` (+ Makefile/REGULATION/DOCS-INVENTORY), разделы «Навигация по репозиторию» в `AGENTS.md` пилотов cterm/cnet/clear-ssh/xlog/aurora-ns220; adoption 3/3 (pi/opencode/codewhale — ≥1 вызов индекса через MCP, ответы верны), A/B на pi (3 вопроса × 3 варианта): с индексом меньше шагов и точнее, но больше токенов (n=1, зафиксировано как вывод); протокол `doc/ai/qa/0057.index-other-agents.md`, артефакты `build/debt/td019-live/`.
2026-12-22: TD-017 — ЗАКРЫТ по итогам redaction-сессии 3b и Фазы 4 PLAN-0087 (протокол qa/0043 §9; 45 прогонов send/mask/ask; найдены ложные срабатывания redaction — BUG-0075).
2026-12-22: TD-023 — ЗАКРЫТ: 53 error-находки `safe-go-scan` разобраны и исправлены в коде (`D-001` 7 — `O_NOFOLLOW`, `D-014` 10 — `CommandContext`, `D-022` 36 — обработка либо документированный best-effort), регресс-тесты на симлинки и quiet-write, `SAFE-GO-BASELINE.tsv` перегенерирован (0 error), `make safe-go-scan` — `errors=0` exit 0; гейт не ослаблен; красный флаг `DB-04` остаётся (`TD-024` заблокирован).

2026-12-22: TD-029 — ЗАКРЫТ: BUG-0069 исправлен — подсветка команд ограничена `Hint`-элементами/строками (`transcriptElement.Hint`/`viewRow.hint`, `sayHint`, `isStartupBriefLine`) и матчингом по границе токена (`highlightHintLine`, `isHintSlashCommand`); регресс-тесты `TestTranscriptHighlightOnlyHintRows`, `TestHighlightHintLineTokenBoundaries`, `TestTranscriptHintAndHelpRowsKeepHighlight` (ДО фикса FAIL в worktree `90603b0` → ПОСЛЕ PASS); `go test ./internal/tui -count=1` PASS, `gofmt -l -s internal pkg cmd tools` пусто, `make blanklines-check` `ok (572 files)`, doc-гейты PASS; красный флаг `DB-04` остаётся (`TD-024` заблокирован, активный долг 8 > 3).

2026-12-22: TD-028 — ЗАКРЫТ: PLAN-0090 выполнен (S1–S6, ВЫПОЛНЕНО) — инвариант `INV-CFG-002` доказан гейтом `make config-coverage-check` (274 строки `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`: 247 PASS + 26 PASS-OP + 1 PASS-RO, `TUI_автодополнение` = OK у всех листьев; `internal/config`, `internal/cmd`, `internal/tui`, `tools/configcoverage`), `make command-map-check` PASS, `make config-matrix-check` PASS (30 строк); tmux `UI-073..UI-078` PASS (`make tui-tmux-check` 67/67, 0 FAIL), PTY `cli-pty-check`/`tui-pty-check` PASS; протокол `doc/ai/qa/0061.config-option-accessibility.md`; `INV-CFG-002` → PASS в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`/`doc/ai/quality/EVIDENCE.tsv`; закрыты 85 вложенных листьев (полные точечные пути, нормализация сегментов), 62 шаблонных (конкретные экземпляры без литеральных `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]`), `config:models` — pi-алиас `enabledModels` (retired-hint без записи), `redaction.yaml` — путь `projects.<workspace>.policy`/дерево/операции, проектные `--path FILE`/`--scope project [--project <ws>]` в CLI↔TUI (`.we/permissions.yaml` read-only, `W-REQ-14`), `/models provider|model` и `mcp:enable|disable|expose|probe|call|login|logout`/`permissions:mode` маршрутизируются TUI через общий слой CLI-апплетов; `CONFIG-SURFACE.tsv` — историческая; красный флаг `DB-04` остаётся (`TD-024` заблокирован, активный долг > 3).
2026-12-22: TD-027 — ЗАКРЫТ: стендовые проверки терминальных возможностей TUI и длинных сессий выполнены (PLAN-0096, протокол `doc/ai/qa/0064.terminal-stand-checks.md`): tmux `UI-079..UI-081` (`make tui-tmux-check` 70/70 PASS, ДО — 67/67), PTY slow-reader, `TestLongSessionRenderBudget`/`BenchmarkLongSession*` (1200 ходов ≈ 21,6 тыс. строк: кадр 170 µs, прокрутка 175 µs, cold wrap 49,9 мс, heap 5,9 МиБ), Windows-кросс-сборка; недостижимое живьём — `D-143` (пересмотр 2027-01-22), `OPEN-16`, `OPEN-14`; попутно заведены `BUG-0081` (`Ctrl+V`/`Alt+V` вставка из буфера) и `BUG-0082` (O(N²) `appendElement`).

2026-12-22: TD-014 — ЗАКРЫТ по решению Автора (вариант A, `D-158`): `/web on|off` во время `Working` применяется немедленно к текущему `Run` — набор инструментов вычисляется на каждом шаге из потокобезопасного переключателя (`tools.WebToolsSwitch` + `Registry.SetAvailability`; `Names`/`SortedNames`/`Get`/`ExecuteWithPolicy` и `toolDefinitions` учитывают флаг на каждом вызове), `/web on` печатает подтверждение о применении к следующему шагу и добавляет `web_search`/`web_fetch` в следующий запрос (включая steering-ход), `/web off` убирает их со следующего шага, поздний вызов отключённого инструмента отклоняется fail-closed (`tool disabled: web_search (web tools are off; use /web on)`) до approval-запроса; CLI `we run` без изменений; unit `TestRegistryAvailabilityFilterFollowsSwitch`/`TestRegistryAvailabilityFilterRaceFree`/`TestWebToolsSwitchContext`, `TestRun_WebToolsToggleAppliesToNextStep`/`TestRun_WebToolsEnabledFromStart`, `TestWithDynamicWebToolsFollowsSwitch`, `TestWebCommandDuringWorkingAppliesToCurrentRun`/`TestWebCommandNewSessionResetsSwitch`; tmux `UI-086` PASS (`make tui-tmux-check` — 75/75); ДО (`8f1c9d5`): `TestTD014Repro` FAIL и `request 2 tools` без web-инструментов; активный долг уменьшился на 1, красный флаг `DB-04` сохраняется (`TD-024` заблокирован, активный долг > 3).
