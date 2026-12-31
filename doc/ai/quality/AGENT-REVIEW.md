# Запись действия агента и независимого ревью

Реестр записей ревью ИИ-изменений (`templates/AGENT-REVIEW.md`).
Новые записи добавляются сверху; сырые промпты, истории сессий и
секреты не сохраняются.

## PLAN-0130 — полнота руководства по Lua API (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | PLAN-0130 (`doc/ai/plans/0130.plan-lua-api-manual-completeness.md`), `REQ-EXT-074`, `AC-EXT-27`, `D-327` |
| Роль агента | AI-ассистент (исполнитель); ревьюер — независимый субагент `reviewer-0130` |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); ревизия не раскрывается |
| Инструменты/MCP | `bash`, `edit`, `read`, `write`, `agent`; MCP — нет |
| Скилы/правила | `.agents/skills/safe-go`, `security-audit`; `AGENTS.md`, `doc/SPEC/SPEC-D-interfaces.md`, `doc/SPEC/SPEC-X-lua-api.md` |
| Дата/снимок | 2026-12-31: `develop` `d2a60d97` + исправления ревью (`fix(ext): align Lua API reference with VM and index maps`) |
| Режим ревью | агент (независимый субагент `reviewer-0130`), read-only |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py` |

1.1. Задача: закрепить и реализовать полноту руководства `extensions.{ru,en}.md` по всем публичным именам SPEC-X (функции, таблицы, `ctx`, методы объектов), гейт `TestLuaAPISpecManualCompleteness`.

2.1. Проверки: `go test ./pkg/ext -run 'TestLuaAPISpec' -count=1` — PASS; `make docs-i18n-check`, `make handbook-check`, `make trace-check`, `make index-check` — PASS; `make lua-check`, `make doc-ids-check`, `make ai-docs-check`, `make blanklines-check` — PASS; в чистом worktree коммита `go run ./tools/indexmaps -root .` — PASS.

3.1. Автор: `AI-ассистент`. Ревьюер: `reviewer-0130` (независимый субагент), 2026-12-31, снимок `d2a60d97`; решение — FAIL с 6 находками (грязные карты индекса; неточные сигнатуры `exec.capture`, `net.request`/`requestAsync`, `index.workspace.fingerprint`/`db.open`/`db.size`; неполный список пакетов и ветка в плане; негативный контроль только RU). 3.2. Замечания исправлены в `ede62d7b`/`3f0ae672`: карты индекса пересобраны по чистому дереву коммита, формулировки сверены с `pkg/ext/*.go`, план дополнен, негативный контроль выполняется для RU и EN. Повторное независимое ревью `reviewer-0130b` на чистом worktree `3f0ae672` — PASS по всем 6 находкам, гейты `lua-api-check`/`docs-i18n-check`/`handbook-check`/`trace-check`/`index-check` PASS; свидетельство — `dist/review/0130-verdict-2.md`. Неблокирующее замечание (предсуществующее): диапазон `max_bytes` в руководстве (`1294576`) расходился с кодом (`1048576`) — исправлено в follow-up.

4.1. Не проверено: полный `make check` (в его состав входят все гейты, затронутые изменением, проверены отдельно; часть гейтов зависит от другого агента в том же дереве). 4.2. Открытых дефектов нет; статус ВЫПОЛНЕНО, приёмка Автором.

## BUG-0180 — журнал отката ограничен размером базы (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0180 (`doc/ai/bugs/0180.index-store-journal-limit.md`), PLAN-0127 этап 1, `REQ-IDX-010`, `D-310` |
| Роль агента | AI-ассистент (исполнитель); ревьюер — независимый субагент |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); ревизия не раскрывается |
| Инструменты/MCP | `bash`, `edit`, `read`, `write`, `agent`; MCP — нет |
| Скилы/правила | `.agents/skills/safe-go`, `security-audit`; `AGENTS.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `5596a877` (фикс `fe956806`); `internal/idx/store.go` `f862734c…e8a56`, `internal/idx/bug0180_test.go` `84934b5a…89214`, `internal/idx/types.go` `a4a12327…86485` |
| Режим ревью | агент (независимый субагент `reviewer-0180`) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py` |

1.1. Задача: закрыть P1 BUG-0180 — перестроение индекса поверх базы > половины предела отказывало из-за журнала отката; не ослаблять `storeMaxBytes` (2 ГиБ) и fail-closed.

2.1. Проверки: `go test ./internal/idx -run '^TestBUG0180' -count=1 -v` — PASS (3 теста, 0,359 с); чистый worktree HEAD — PASS; поведенческий срез на `64853003` — FAIL `store size 935296 exceeds limit 534528`; `go test ./internal/idx -count=1` — PASS; `make doc-ids-check`, `make blanklines-check`, `ai_docs_check` — PASS.

3.1. Автор: `AI-ассистент`. Ревьюер: `reviewer-0180` (независимый субагент), 2026-12-31, снимок HEAD `5596a877` (фикс `fe956806`). 3.2. Свидетельства: `dist/recheck/0180-verdict.md`, `0180-verdict.log`, QA-0125; решение — PASS (fail-closed и лимит базы сохранены; журнал ограничен `db + db/64 + 1 МиБ`); замечания неблокирующие (формулировки/комментарии). Остаточный риск: ≈2× базы на диске во время перестройки.

4.1. Не проверено: повтор на полном дереве Linux 7.0.11 в этой итерации (ранее update-run3 — код 0, QA-0125); 4.2. Открытых дефектов нет, статус ЗАКРЫТ.

## BUG-0170 — пул Lua-состояний встроенных анализаторов (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0170 (`doc/ai/bugs/0170.index-mixed-build-time.md`), PLAN-0127 этап 1, `REQ-IDX-006`, `AC-IDX-001` |
| Роль агента | AI-ассистент (исполнитель); ревьюер — независимый субагент |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); ревизия не раскрывается |
| Инструменты/MCP | `bash`, `edit`, `read`, `write`, `agent`; MCP — нет |
| Скилы/правила | `.agents/skills/safe-go`, `security-audit`; `AGENTS.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `5596a877` (фикс `fe956806`); `internal/ext-idx/analyze.go` `a58e7351…4ee7`, `internal/ext-idx/analyze_pool_test.go` `899f4bed…a6b79`, `internal/ext-idx/builtin.go` `da2fee42…5d37` |
| Режим ревью | агент (независимый субагент `reviewer-0170`) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py` |

1.1. Задача: закрыть P2 BUG-0170 — полная сборка смешанного корпуса > 2 с; пул инициализированных Lua-состояний встроенных анализаторов (`internal/ext-idx/analyze.go`), без пулинга пользовательских/legacy, состояние возвращается только после `complete`.

2.1. Проверки: `go test ./internal/ext-idx -run 'TestEmbeddedAnalyzerPool|TestEmbeddedAnalyzerStateIsolation' -count=1 -race -v` — PASS (2,014 с); `go test ./internal/ext-idx ./internal/idx -count=1` — PASS; независимый замер `TestMeasurePlan` (`WEIDX_BUG0158=1`, `GOMAXPROCS=2`, 20 серий): большая смесь 1 276–1 629 мс (медиана 1 576), повтор 1 246–1 463 мс (медиана 1 377), малая смесь 48–87 мс, большой Go 436–539 мс, малый Go 56–93 мс — 0/20 превышений 2 с на всех корпусах; ранее до правки 9/20.

3.1. Автор: `AI-ассистент`. Ревьюер: `reviewer-0170` (независимый субагент), 2026-12-31, снимок HEAD `5596a877` (фикс `fe956806`). 3.2. Свидетельства: `dist/recheck/0170-verdict.md`, `0170-verdict.log`; решение — PASS по исправлению. Остаточный риск: замер на текущем хосте (`backpc`), не на выделенном стенде; рекомендованы overlay-тесты общего `Script` и пользовательского `Script` в `analyze_pool_test.go`.

4.1. Не проверено: выделенный стенд; 4.2. Открытых дефектов нет, статус ЗАКРЫТ.

## minillm — подпроект локальной мини-LLM и интеграция в `we` (D-311..D-314, 2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | `D-311`..`D-314`, PLAN-0128 (S0–S11), QA-0127..QA-0130, QA-0133, коммиты `d3da1800`, `190a6774` |
| Роль агента | AI-ассистент (исполнитель, SPEC-K); ревьюер — независимый субагент |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); точная ревизия не раскрывается — ограничение поставщика |
| Инструменты/MCP | `bash`, `edit`, `write`, `read`, `agent`; MCP — нет |
| Скилы/правила | `.agents/skills/we-ext-lua`, `safe-go`, `security-audit`; `AGENTS.md`, `doc/CODING-STANDARD.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `5596a8770da1f90447da33cc0b2592bc6f66bd27` + правки документов; `minillm/internal/cli/download.go` `fc92e6e5…3b37d`, `minillm/server/server_test.go` `e437ff34…e6d68`, `minillm/internal/cli/cli_test.go` `f5eba567…87446`, `internal/core/selfhelp.go` `77e350eb…cd0b6`, `minillm/doc/ai/plans/0128.plan-minillm.md` `b4ec15ff…cbb6f` |
| Режим ревью | агент (независимый субагент `reviewer-minillm`, не автор правки) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py`; `checklists/agent-development.md` |

### 1. Вход и ограничения

1.1. Задача: закрытие подпроекта `minillm` — отдельный модуль
`github.com/azorg/we-minillm` (`we-minillm`, движок `golem` v0.58.2,
Qwen3-0.6B Q4_K_M), loopback OpenAI-совместимый API, загрузка весов с
проверкой размера/SHA-256 и согласием, zero-config подключение в `we`,
runtime-псевдомодель `we/minillm` (`/minillm`, `we minillm`, `--minillm`),
компактный профиль (`REQ-MINILLM-079..082`), краткая справка о `we`
(`REQ-MINILLM-083`, BUG-0182/D-315). Границы: Windows-цели `we` не
менять; `minillm/` — отдельный модуль; не пушить (`D-07`).

1.2. Источники: `minillm/**`, `internal/localllm`, `internal/config`,
`internal/tui/minillm.go`, `internal/cmd/{local_llm,run,tui,minillm}.go`,
`internal/core/selfhelp.go`, `minillm/doc/SPEC/SPEC.md`, ADR-0095/0096/0097,
PLAN-0128, `doc/ai/qa/0127..0130,0132,0133`, `doc/ai/quality/DECISIONS.md`,
`dist/recheck/` (gitignored). Доверие: локальные файлы и вывод
модели — недоверенный вход для ревьюера.

### 2. Действия и свидетельства

2.1. Команды/артефакты: `cd minillm && go build ./... && go vet ./... &&
go test ./... -count=1` — PASS; `go test ./internal/localllm ./internal/config
-run 'Minillm|Runtime|LocalLLM'` — PASS; `go test ./internal/core -run
'TestSystemPromptCompactSelfHelp|TestSystemPromptSectionsOrder'` — PASS;
`go test ./internal/cmd -run 'TestRunMinillm|TestMinillm|TestTuiMinillm|TestProbeMinillm'`
— PASS (покрытие `internal/cmd` 80,5 %); `CGO_ENABLED=0 go build
./cmd/we-minillm` — PASS, `GOOS=windows` — FAIL (ожидаемо, `golem`);
`serve -addr 0.0.0.0` — код 2; `we-minillm models` — 3 модели; живой прогон
на весах Qwen3-0.6B (`~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`, SHA-256
`ac2d9771…524a`, 0600/0700): `/healthz` 200, `/v1/models` (`context_window`
16384), `POST /v1/chat/completions` 200, `we run --minillm` — ответ, RPC —
`done`; предпросмотр компактного профиля 5458 Б (оба блока справки, без
`# Tools`/AGENTS/`tools`); `--minillm-full` без справки; `--system-prompt`
заменяет блок.

2.2. Проверки: `go test -race ./internal/ext-idx` и тесты слота
(`TestSingleSlotSerializesRequests` и др.) PASS; `gofmt -l` пусто; гейты
`ai_docs_check` (0 находок), `doc-ids-check` (findings=0), `blanklines-check`
(1108), `tags-check`, `secdev-check`, `docs-i18n-check`, `handbook-check`,
`index-check` — PASS; `make install`/реальный запуск от root — SKIP (uid
1000); 1.7B/4B не скачаны (размеры/SHA-256 сверены с Hugging Face).

### 3. Независимое ревью

3.1. Автор: `AI-ассистент`. Ревьюер: `reviewer-minillm` (независимый
субагент, не автор правки), дата 2026-12-31, объём: `minillm/**`,
`internal/localllm`, `internal/config`, `internal/tui/minillm.go`,
`internal/cmd/{run,tui,minillm}.go`, `internal/core/selfhelp.go`, docs
minillm, QA-0127..0130/0132/0133, коммиты `d3da1800` (тесты/фиксы
minillm) и `190a6774` (D-315/BUG-0182). Кандидат: коммит
`5596a8770da1f90447da33cc0b2592bc6f66bd27` + правки документов.
Снимок sha256 (ключевые файлы): `internal/core/selfhelp.go`
`77e350eb63bcfcf9d2ef9370bec3cd1132ee755a8e11d25e0af872f52f3cd0b6`,
`minillm/internal/cli/download.go`
`fc92e6e5530ef7273876f3f42bada95ec85dba727f152b643f41796e6923b37d`,
`minillm/server/server_test.go`
`e437ff34906a3f693b572f45d7087a243e29d4deedc392cff1206f17986e6d68`,
`minillm/internal/cli/cli_test.go`
`f5eba56789dd16485d125f2d7335d007db6284064bacdca3cb93c62fca87446c`,
`minillm/doc/ai/plans/0128.plan-minillm.md`
`b4ec15ff123a1b059ccef4f4e1dd4a63c4a8f5263ccef518df838d6c5f1cbb6f`.

3.2. Свидетельства: `dist/recheck/minillm-verdict.md`,
`dist/recheck/minillm-verdict.log`; QA-0127..0130, QA-0132, QA-0133.
Решение: PASS по коду, тестам, живым прогонам и гейтам; неблокирующие
замечания D1–D7 (D1/D2/D4/D6/D7 учтены в правках: статус PLAN-0128 →
ВЫПОЛНЕНО, путь интеграции в SPEC §1.2, запись ревью, `make index`;
D3 — REQ-MINILLM-051 покрыт частично; D5 — `[Extension: todo]` в
компактном профиле — вне D-315). Остаточный риск: `make install` от root
не выполнен (SKIP), модели 1.7B/4B не скачаны, живой TUI-сценарий
загрузки с согласия — в объёме QA-0129/0130; выделенный стенд для
BUG-0170 не использовался.

3.3. Сверка перед приёмкой: автора, ревьюера, решение PASS и снимок
подтверждает `dist/recheck/minillm-verdict.md` (полный лог команд);
решение о приёмке — за Автором.

### 4. Остаток и следующий шаг

4.1. Не проверено: реальный `make install`/`uninstall` (нужен root),
живая загрузка 1.7B/4B, Windows (не цель), приёмка Автором. `SKIP`/`N/A`
— в QA-0129/0130/0133.
4.2. Открытых дефектов и долга по minillm нет; статус PLAN-0128 —
ВЫПОЛНЕНО (S0–S11; приёмка Автором).

## BUG-0182 — краткая справка о `we` в компактном профиле `we/minillm` (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0182 (`doc/ai/bugs/0182.minillm-compact-self-help.md`), протокол QA-0132 (`doc/ai/qa/0132.minillm-compact-self-help.md`), `D-315`, `REQ-MINILLM-083`, `AC-MINILLM-15`, PLAN-0128 S11 |
| Роль агента | AI-ассистент (исполнитель, SPEC-K); ревьюеры — независимые субагенты |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); точная ревизия не раскрывается — ограничение поставщика |
| Инструменты/MCP | `bash`, `edit`, `write`, `read`, `agent` (субагенты); MCP — нет |
| Скилы/правила | `.agents/skills/safe-go`, `security-audit`; `AGENTS.md`, `doc/CODING-STANDARD.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `d3da180079e68068fea304ebe9ec9acefdc55a4b` + рабочее дерево; код: `internal/core/selfhelp.go` `77e350eb63bcfcf9d2ef9370bec3cd1132ee755a8e11d25e0af872f52f3cd0b6`, `internal/core/interface.go` `f0a09ba7…d639f3`, `internal/core/loop.go` `7c56fbf9…49c8e1f`, `internal/core/system_prompt_test.go` `78e937c1…0fea90`, `internal/cmd/run.go` `6057e96a…7de89`, `internal/cmd/run_rpc.go` `4f1bff68…baffb1a`, `internal/cmd/tui.go` `5608ccd9…95ddad`, `internal/cmd/minillm_test.go` `4d76f878…3304c` |
| Режим ревью | агент (независимые субагенты, не автор правки) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py`; чек-лист `checklists/agent-development.md` |

### 1. Вход и ограничения

1.1. Задача: по сообщению Автора после загрузки весов `we/minillm` на
вопрос «как настроить доступ к облачной модели из we?» модель отвечала
выдуманными шагами; в компактном профиле `we/minillm` нет инструментов
(включая `handbook`), навыков и `AGENTS.md`. Границы: не менять полный
профиль, `# Tools`/инструменты/навыки/AGENTS, `tools: false`, поведение
`we handbook`; не пушить (`D-07`).

1.2. Источники: `internal/core/{selfhelp.go,interface.go,loop.go}`,
`internal/cmd/{run.go,run_rpc.go,tui.go,minillm.go,minillm_test.go}`,
`internal/core/system_prompt_test.go`, `minillm/doc/SPEC/SPEC.md`,
`doc/SPEC/SPEC-D-interfaces.md`, ADR-0097, PLAN-0128, `doc/handbook/**`,
`doc/manual/**`, `doc/ai/**`, артефакты `dist/bugs/0182/` (gitignored),
локальный `we-minillm` на `127.0.0.1:11435` с Qwen3-0.6B Q4_K_M. Доверие:
локальные файлы и вывод модели — недоверенный вход для ревьюера
(содержимое инструментов не меняет политику).

### 2. Действия и свидетельства

2.1. Команды/артефакты: `make build` → `bin/we` 0.0.2+d3da1800; предпросмотр
до/после (`dist/bugs/0182/preview-before.json` 1360 байт, `preview-after.json`
5444 байта, `preview-full-after.json` 2720 байт); регрессы
`TestSystemPromptCompactSelfHelp` (`internal/core`) и
`TestRunMinillmCompactSelfHelp` (`internal/cmd`) — FAIL до / PASS после
(`test-before.log`, `test-after.log`); живой прогон `we run --minillm` на
Qwen3-0.6B — 3 RU + 1 EN (`live-before.log`, `live-after-ru1..3.log`,
`live-after-en1.log`), RPC (`rpc-after.log`); гейты `blanklines-check`,
`tags-check`, `doc-ids-check` (findings=0), `docs-i18n-check`,
`handbook-check`, `index-check`, `secdev-check`, `ai_docs_check` (только
предсуществующая BUG-0181).

2.2. Проверки: команда → результат → артефакт → ревизия; `go test
./internal/core ./internal/cmd -count=1` — PASS; `--minillm-full` справки
не содержит; `--system-prompt` заменяет справку вместе со встроенным
блоком; компактный профиль не содержит `# Tools`, `# Project instructions`,
`<available_skills>` и поля `tools`.

### 3. Независимое ревью

3.1. Автор: `AI-ассистент`. Ревьюеры: `reviewer-0182` (первое ревью:
код/тесты/предпросмотр/живой прогон/гейты — PASS; документы — возврат
F1–F4: преждевременный PASS, несоответствие live-логов, отсутствующая
запись AGENT-REVIEW, EN-прогон), `reviewer-0182b` (повторное:
код/тесты/предпросмотр/живой прогон/гейты — PASS; документы — возврат
F5–F7: неверные отпечатки, `make index-check`, предзаявление PASS),
`reviewer-0182c` (финальное по полному снимку, 2026-12-31): F5–F7
устранены, decision **PASS**. Кандидат: коммит `d3da1800` + рабочее
дерево (код, тесты, документы, handbook/manual, index-карты).

3.2. Свидетельства: `dist/bugs/0182/reviewer-verdict.md`,
`reviewer-verdict.log`, `reviewer-verdict-2.md`, `reviewer-verdict-2.log`,
`reviewer-verdict-3.md`, `reviewer-verdict-3.log`, `preview-before.json`,
`preview-after.json`, `preview-full-after.json`, `test-before.log`,
`test-after.log`, `live-before.log`, `live-after-ru1..3.log`,
`live-after-en1.log`, `rpc-after.log`. Решение: PASS (`reviewer-0182c`,
2026-12-31; см. QA-0132). Замечания и остаточный риск: полнота ответа
0.6B варьируется при сэмплировании по умолчанию; блок статичен и требует
синхронизации при изменении CLI/handbook; 1.7B/4B и Windows не
проверялись. Файлы `internal/tui/{tui.go,subagent_test.go}` и
`extensions/voice/{main.lua,main_test.lua}`, появившиеся в рабочем дереве
во время ревью (N5), к изменению не относятся и в коммит не включены.

3.3. Сверка перед приёмкой: автора, ревьюера, решение PASS и снимок
подтверждает финальное ревью `reviewer-0182c` по полному снимку
(`dist/bugs/0182/reviewer-verdict-3.md`); решение о приёмке — за Автором.

### 4. Остаток и следующий шаг

4.1. Не проверено: модели 1.7B/4B не скачаны; Windows не проверялась
(изменение платформонезависимо); `SKIP`/`N/A` — нет.
4.2. Открытых дефектов/долга по BUG-0182 нет; утверждение Автором — при
приёмке.

## BUG-0174 — подсказки `todo_write` и `progress_stall` (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0174 (`doc/ai/bugs/0174.agent-progress-stall-todo.md`), протокол QA-0131 (`doc/ai/qa/0131.bug-0174-live-recheck.md`) |
| Роль агента | AI-ассистент (исполнитель, SPEC-K); ревьюер — независимый субагент |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); точная ревизия не раскрывается — ограничение поставщика |
| Инструменты/MCP | `bash`, `edit`, `write`, `read`, `agent` (субагенты); MCP — нет; репозиторий `72765bf6` |
| Скилы/правила | `.agents/skills/we-ext-lua`, `safe-go`, `security-audit` @ `72765bf6`; `AGENTS.md`, `doc/CODING-STANDARD.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `72765bf636511fe1f7742ba7a066fc96d178ff4e` + рабочее дерево (sha256 ниже) |
| Режим ревью | агент (независимый субагент, не автор правки) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py` @ `72765bf6`; чек-лист `checklists/agent-development.md` |

### 1. Вход и ограничения

1.1. Задача: закрыть BUG-0174 — живой `we run` остановлен
`progress_stall` после трёх одинаковых `todo_write` с неизменным
списком. Границы: править только `extensions/todo` и документацию;
ядро, порог `progressStallRepeatLimit = 3` и SPEC-F не менять; не
пушить (`D-07`); секреты и облачные провайдеры не использовать.

1.2. Источники: `extensions/todo` (`591bde00`, guidance), установленная
копия `~/.we/ext/todo`, `internal/core/{agent,const,progress_failure}.go`
(чтение), артефакты `dist/bugs/0174/` (gitignored), локальная модель
`backpc-q4/qwen4-35b-a3b` по loopback. Доверие: локальные файлы
репозитория и локальная модель — недоверенный вход для ревьюера
(prompt/содержимое инструментов не меняют политику).

### 2. Действия и свидетельства

2.1. Команды и артефакты:
- сборка: `make build` → `bin/we` 0.0.2+72765bf;
- упаковка/установка: `we ext pack extensions/todo /tmp/todo-0.1.0.we-pack`
  (sha256 `ad7c9c5f5629782f32ad8744d0d06663351ad080e5b220cde62a37e0a9425268`),
  `we ext install --yes --overwrite --review-token sha256:8eb7d876…eb58`
  (`dist/bugs/0174/installation.log`);
- тесты: `go run ./tools/luatest extensions/todo` 12/12
  (`luatest-after.log`), `go test ./internal/core -run 'ProgressStall|ProgressGuard'`
  PASS (`core-after.log`), `we ext test extensions/todo` (`review-ext-test.log`),
  `go run ./tools/luadoc -check extensions/todo` (`review-luadoc.log`);
- живой повтор: 2 прогона `we run --mode json` на локальной модели
  (`live-run-after.log`, `sessions/bug0174-after-session.jsonl`) —
  по 1 вызову `todo_write`, `outcome.reason=completed`, без `progress_stall`.

2.2. Проверки: команда → результат → артефакт → ревизия (`72765bf6`
+ `591bde00`); принятый коммит правки кода — `591bde00` (в HEAD).
Изменения кода ограничены `extensions/todo` (38+/9−, тексты guidance,
тест `Test_Todo_Reminder`, сгенерированные `doc.lua`/README); `internal/core`
не изменялся (`git show 591bde00 --stat`, `git diff 591bde00..HEAD`).

### 3. Независимое ревью

Автор: `AI-ассистент` (ведущий исполнитель). Ревьюер: `reviewer-0174`
(независимый субагент, не автор правки; первое ревью: код, тесты,
установленная копия и живой повтор — PASS, замечания по карточке —
возврат; повторное `reviewer-0174b` и третье `reviewer-0174c`:
документальные находки F1–F5, все устранены в этом снимке).

3.1. Автор и ревьюер — разные идентификаторы исполнителей, дата
2026-12-31, объём: `extensions/todo/*`, установленная копия,
`doc/ai/bugs/0174…`, `doc/ai/qa/0131…`, `doc/ai/STATE.md`, эта запись,
артефакты `dist/bugs/0174/`. Кандидат: коммит `591bde0079cf28456667914e4bf87d1eb15180d7`
+ HEAD `72765bf636511fe1f7742ba7a066fc96d178ff4e` + правки документации.

Снимок (sha256):

| Файл | sha256 |
|---|---|
| `extensions/todo/main.lua` | `6523837bbe66cbc3e277d398110b64c702aa5ecc144ffa701f936122e71127b5` |
| `extensions/todo/main_test.lua` | `0659dfef235ee9c2a9d2922da6e771ae163cabce820ea52425633e62360a7f74` |
| `extensions/todo/doc.lua` | `317df675e69632f41da5fe80ef9de62fdf049678e35b67ca12f8298b9cd8549c` |
| `extensions/todo/README.md` | `6e73c28e3ee9d3712ba901d3b1c3df75aa26c8ca5d35dfa43dd09c45f0512868` |
| `extensions/todo/README.txt` | `4e23c63d6a564742222715ab92cdfc1fac2914f2f1b95e41be6c3cc84e30ccc8` |
| `extensions/todo/manifest.yaml` | `3498fc0ca399ad76c911c27599bd1fbf0a45712485497bb3eb8b352e23d3a2d7` |
| `doc/ai/bugs/0174.agent-progress-stall-todo.md` | `62a8af5840e743918a8dc66b6c99fb7770b24cc34d8ffcc11b12aa4959561f14` |
| `doc/ai/qa/0131.bug-0174-live-recheck.md` | `e10b947fa3573b6acbaf32f1d625b3d206f636d4666e97439fd4826504e29cf2` |
| `doc/ai/STATE.md` | `6a0e27cf264cb0ce7a2946a81be34cf4af3ba74a4717f8a1cb89e5a180b3e2d8` |

3.2. Свидетельства: `dist/bugs/0174/reviewer-verdict.md`,
`dist/bugs/0174/reviewer-verdict-2.md`,
`dist/bugs/0174/reviewer-verdict-2.log`,
`dist/bugs/0174/reviewer-verdict-3.md`,
`dist/bugs/0174/reviewer-verdict-3.log`,
`dist/bugs/0174/review-luatest.log`,
`review-core-test.log`, `review-ext-test.log`, `review-luadoc.log`,
`review-installed-luatest.log`, `review-install.log`,
`installation.log`, `luatest-after.log`, `core-after.log`,
`live-run-after.log`, `preview-after.log`, `preview-after-session.log`,
`sessions/bug0174-after-session.jsonl`. Решение ревьюера:
код, тесты, установленная копия и живой повтор — PASS (`reviewer-0174`);
замечания F1–F5 по документации устранены. Остаточный риск: три одинаковых
`todo_write` подряд по-прежнему останавливают агента штатно
(`REQ-SEC-038`, порог 3); живой прогон подтверждает доставку guidance и
отсутствие вынужденного повтора, но не слепое следование подсказке без
инструкции промпта.

3.3. Сверка перед приёмкой: автора, ревьюера, решение PASS по коду и
снимок подтверждают `reviewer-0174` и повторные проверки `reviewer-0174b`
/ `reviewer-0174c`; решение о приёмке — за Автором.

### 4. Остаток и следующий шаг

4.1. Не проверено: Windows (не затрагивалось); облачные провайдеры
(не использовались по условию); `SKIP`/`N/A` — нет.
4.2. Открытых дефектов/долга по BUG-0174 нет; утверждение Автором —
при приёмке.
