# ADR-0019: Stateful turn-based agent loop in `internal/core`

| Поле | Значение |
|---|---|
| Номер | ADR-0019 |
| Файл | `doc/ai/adr/0019-stateful-agent-core-loop.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (указание Автора 2026-12-20 «Выполни ADR-0019 ДО КОНЦА»; этапы 1–3 реализованы, ADR выполнен) |
| Решение | `D-90` (этап 1), `D-93` (этап 2/3: auto-continue/retry/завершение) |
| Область | `internal/core`, `internal/tui`, `internal/cmd`, `internal/config`, `internal/compaction`, SPEC/ARCHITECTURE |
| Заменяет | — (уточняет ADR-0007 в части контракта ядра) |
| Заменён | — |
| Основание | дефект 0015 (`step limit (100) exceeded` после выполненной задачи), сравнение с pi 1.10.0, opencode v2.6.6 и codewhale 0.10.4 (`doc/ai/research/0010.agent-core-step-budgets.md`), `REQ-ARCH-006`, `REQ-SEC-038` |
| Согласовано | — |

## 1. Контекст

1.1. Дефект 0015 показал: длинная задача (100 итераций модели, 124 tool
call) была фактически выполнена и закоммичена, но ядро вернуло
`error: core: step limit (100) exceeded` без итогового ответа. Это не
единичный «мало шагов»: сравнение с аналогами выявило отсутствие в
ядре `we` механизма, который есть у pi и opencode.

1.2. **opencode v2.6.6** (схема установленного бинаря):
`AgentConfig.steps` описано как «Maximum number of agentic iterations
before forcing text-only response», `maxSteps` — устаревший алиас. То
есть бюджет шагов — это **бюджет финализации**: на последней итерации
модель принудительно отвечает без инструментов, а не получает ошибку.
Компакция — `SessionCompaction` с отдельным summary-ходом
(«Do not continue the task or call tools...»), записи `compaction` в
`session_v2`.

1.3. **pi 1.10.0** (`pi-agent-core/dist/agent-loop.js:92-211`): внешний
и внутренний `while (true)` без жёсткого `maxSteps`; завершение
определяется семантикой хода (нет tool calls, очереди steering/follow-up
пусты, `finishTurn` не просит `continue`). В ядре есть `prepareRequest`,
`transformContext` (prune/compaction), `finishTurn` (`end`/`continue`),
очереди steering/follow-up, `beforeToolCall`/`afterToolCall`. В
`pi-coding-agent/dist/core/agent-session.js:489-504,606-625`
авто-компакция встроена в `prepareNextTurn`/`prepareRequest` перед
следующим ответом ассистента.

1.3a. **codewhale 0.10.4** (строки установленного Rust-бинаря и
`--help`): бюджет шагов `effective_max_steps` (null = uncapped),
`--max-turns`; при исчерпании — не ошибка без ответа, а финальный ход
«Your model-step budget was exhausted (limit: N). You cannot continue
working. Write your final report now... This is your last turn.»
(`final_report_requested`, статус `stopped at the step limit`). Есть
отдельный per-turn wall-clock бюджет (`[tui].turn_wall_clock_secs`) с
подсказкой «work already done is in the transcript. Send another
message to continue»; goal mode `[goal].max_steps` (0/omit = без лимита);
auto/emergency compaction и повторы (`reasoning_only_reprompts`,
`empty_stop_retries`, `stream_resumes`).

1.4. **we 0.0.1**: `internal/core/loop.go:119` — жёсткий
`for step := 0; step < opts.MaxSteps; step++`; на `:274` после
выполнения tools возвращается ошибка `core: step limit (%d) exceeded`
без финального text-only хода. `core.Run(ctx, opts, prompt)` —
одноразовый stateless-вызов; в `Options` нет `finishTurn`/
`transformContext`; очередей steering/follow-up и компакции между
tool-ходами в ядре нет (компакция — `pkg/compaction` + `internal/tui`
до промпта). `internal/core/doc.go` фиксирует: «Session persistence and
TUI integration are added on top of this core in later slices».

1.5. Следствия текущего разрыва: (1) жёсткий лимит убивает уже
выполненную задачу вместо финального ответа; (2) длинный tool-цикл не
управляет контекстом внутри ядра; (3) очереди/продолжение/компакция
живут в TUI, а не в UI-agnostic ядре (`REQ-ARCH-006`), поэтому
CLI/web/GUI не получают то же поведение без дублирования; (4)
расширения не могут влиять на ход через хуки ядра.

1.6. Артефакты сравнения: `doc/ai/research/0010.agent-core-step-budgets.md`,
`build/bugs/0015/arch-research.txt`,
`build/bugs/0015/arch-comparison.txt`,
`build/bugs/0015/session-analysis.txt`; дефект
`doc/ai/bugs/0015.step-limit-100-stops-completed-task.md`.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Оставить stateless `core.Run` + жёсткий `MaxSteps`, только поднять лимит/добавить текст ошибки | минимальный дифф | архитектурная причина не устранена; лимит снова упрётся; очередь/компакция/продолжение остаются в TUI; другие фронтенды дублируют |
| B. Только opencode-подобная финализация: на последнем шаге форсировать text-only ответ | закрывает симптом 0015, сохраняет `REQ-SEC-038` | stateless-ядро, очереди и компакция всё ещё вне ядра; нет хуков/расширяемости |
| C. Полный stateful `Agent` в ядре с turn-loop, хуками `prepareRequest`/`transformContext`/`finishTurn`, очередями steering/follow-up и встроенной компакцией; `core.Run` — совместимая обёртка | соответствует pi/opencode; UI-agnostic ядро для CLI/TUI/web/GUI; устраняет класс дефектов 0015 и будущие дубли | меняет контракт/границы ядра; нужны ADR/решение, план и миграция тестов TUI/CLI |
| D. Сделать ядро сервисом/клиент-сервером как opencode | сильное разделение | избыточно для 0.0.1, противоречит «лёгкому» курсу и `D-02`/ADR-0007 |

## 3. Предлагаемое решение

3.1. Выбран вариант **C** (поэтапно), с сохранением обратной
совместимости `core.Run`:

- **Этап 1 (минимальный, закрывает 0015).** В `internal/core/loop.go`
  ввести семантику бюджета финализации как у opencode (`steps` →
  text-only) и codewhale (`final report requested`): при исчерпании
  `MaxSteps` выполняется **финальный вызов модели без tools** с
  инструкцией подвести итог (что сделано, что не сделано, что осталось,
  следующий шаг); если модель снова просит инструмент или не даёт
  текста — явная ошибка `core: step limit (N) exceeded` с подсказкой
  `work done is in the transcript; send another message to continue`
  (как у codewhale). Граница вызовов остаётся конечной (`MaxSteps+1`);
  `REQ-SEC-038` сохраняется (лимиты шагов/токенов/стоимости/времени,
  частичная история сохраняется), добавляется per-turn wall-clock
  бюджет. `max-steps`/`Options.MaxSteps` сохраняют имя и
  конфиг-совместимость, меняется семантика последнего шага.

- **Этап 2 (архитектурный).** Вынести в `internal/core` stateful
  turn-loop (аналог `pi-agent-core`):
  * состояние агента/хода (`Agent`/`Turn`): контекст сообщений,
    текущий ход, накопленный usage, отмена;
  * хуки `prepareRequest` (канонический контекст перед каждым
    запросом), `transformContext` (prune/compaction перед запросом),
    `finishTurn` (`end`/`continue`), `beforeToolCall`/`afterToolCall`;
  * очереди steering/follow-up внутри ядра (TUI/CLI передают
    сообщения через API, а не держат собственную логику цикла);
  * встроенную авто-компакцию между ходами (перенос
    `pkg/compaction`/`internal/tui` логики в ядро или вызов хука
    `transformContext` из ядра);
  * события хода/сообщения/инструментов, совместимые с текущими
    `Event` и `Result`;
  * `core.Run(ctx, opts, prompt)` остаётся тонкой обёрткой над
    stateful-ядром для существующих CLI/TUI/RPC/тестов.

- **Этап 3.** Перевести TUI/CLI на новый API без дублирования
  очередей/компакции; обновить `doc/ARCHITECTURE.md`, SPEC
  (`REQ-ARCH-006`, `REQ-TUI-013`, `REQ-SEC-038`), трассировку, тесты
  (включая `UI-026`/`UI-030` и новый регресс на финализацию).

3.2. Вне объёма этого ADR: клиент-сервер/web/GUI (остаются по
ADR-0007/OPEN), смена формата сессий, замена провайдеров/инструментов.

3.1b. **Статус реализации этапа 2 (2026-12-20):** коммит `512ea1d`
(`feat(core): add stateful agent loop with hooks, queues and compaction`)
реализует stateful `core.Agent` (`NewAgent`, `Run`, `Steer`, `FollowUp`,
`QueuedPrompts`, `Messages`, `Usage`) с хуками `PrepareRequest`,
`TransformContext`, `FinishTurn`, `BeforeToolCall`, `AfterToolCall`,
очередями steering/follow-up и встроенной детерминированной компакцией
между запросами (`CompactionEnabled`/`ContextWindow`/
`CompactionReserveTokens`/`CompactionKeepRecentTokens`); `core.Run`
остаётся совместимой обёрткой над свежим `Agent`. Настройки компакции
передаются из CLI/RPC/TUI/subagent. Следующий срез — перевести TUI на
`Agent.Steer`/`FollowUp`/`QueuedPrompts` и убрать дублирующие очереди/
компакцию из TUI; тесты ядра — `internal/core/agent_test.go`.

3.1c. **Статус реализации TUI-среза этапа 2 (2026-12-20):** коммит
`2287ab9` (`feat(tui): use core agent queues and turn events`): TUI больше
не хранит собственные `queued`/`followUps`; `QueueController` в
`cmd/tui_queue.go` адаптирует `Agent.Steer`/`FollowUp`/`QueuedPrompts`/
`DequeueQueues`; ядро эмитит `EventTurnEnd`/`EventUserMessage` для
последовательной фиксации потоковых ответов и доставленных очередь-
сообщений; `Alt+Enter`/`Alt+Up`/`Esc` работают через очереди ядра;
`TestStreamTurnEndAndQueuedUserMessage` и tmux `UI-015` подтверждают
steering в одном Run. Встроенная компакция ядра включена в CLI/TUI/
RPC/subagent; TUI-метод `maybeAutoCompact` с LLM-суммаризацией пока
остаётся для ручного/существующего сценария и может быть сведён к
`TransformContext`-хуку следующим срезом.

3.1d. **Статус завершения этапа 2 (2026-12-20):** коммит `7b9d30b`
(`feat(core): recover from context overflow and rely on core compaction`)
убирает дублирующую авто-компакцию из TUI (`maybeAutoCompact` удалён,
`TestAutoCompactionThreshold` заменён ядровым
`TestAgentBuiltInCompactionBetweenRequests`), включает встроенную
компакцию ядра через `Options` и добавляет однократное
overflow-восстановление в `core.Agent` (`agent_model.go`:
`contextOverflowError`/`compactForOverflow`, повтор запроса после
компакции только если дельты ещё не отправлены; тесты
`TestAgentOverflowRecoveryCompactsAndRetriesOnce`/
`TestAgentOverflowRecoveryStopsAfterOneRetry`). Провайдерские
retry-ошибки уже покрывает `llm.RetryClient`; `autoContinue` при
исчерпании usage-limit остаётся отдельным следующим шагом.

3.1e. **Статус завершения этапа 2/3 (2026-12-20):** `D-93`. В
`internal/llm` добавлена классификация usage/quota/rate-limit ошибок и
разбор reset-подсказок (`Retry-After`, `retry-after-ms`,
`x-ratelimit-reset*`, `anthropic-ratelimit-*-reset`, временные/
длительностные маркеры тела) в `HTTPError.RetryAfter`/`ResetAt`
(`limits.go`); `core.Agent` при `Options.AutoContinueAtUsageLimit`
ожидает сброс и повторяет запрос (не более 3 ожиданий, <=24h каждое,
отмена `context`, без повтора после отправленных дельт), эмитит
`EventRetry`; `llm.WithRetryCallback` подключён к `core` и TUI, TUI
обновляет/очищает `Retrying (i/n) in Ns...`, JSONL пишет событие
`retry`. Конфигурация: `auto-continue-at-usage-limit` (default `false`)
в `Config`/`config get/set/unset`/`/config auto-continue`/пункт 33
`/config`, передаётся в CLI/RPC/TUI/subagent. Тесты:
`TestNewHTTPErrorParsesRetryAndResetHeaders`,
`TestUsageLimitClassificationAndBodyReset`,
`TestAgentAutoContinueUsageLimit*`, `TestAgentRetryCallbackEmitsEventRetry`,
`TestStreamRetryEventUpdatesAndClearsStatus`, tmux `UI-032`.
Этап 3 завершён: TUI/CLI/RPC используют `core.Agent`/`core.Run` без
дублирования очередей/компакции; обновлены `doc/ARCHITECTURE.md`, SPEC
(`REQ-ARCH-006`, `REQ-LLM-010`, `REQ-SEC-038`, `REQ-TUI-013`), TRACE,
руководства RU/EN и man; регресс `UI-026`/`UI-030`/`UI-032` PASS.

3.1a. **Статус реализации (2026-12-20):** этап 1 реализован коммитом
`c59fe1b` (`fix(core): finalize gracefully at step limit instead of
erroring`): на границе `MaxSteps` выполняется финальный text-only вызов
без tools с инструкцией подвести итог; при пустом/недоступном ответе
возвращается нормальное статусное assistant-сообщение с подсказкой
`continue` (не ошибка), частичная история/usage сохраняются; граница
`MaxSteps+1`, `REQ-SEC-038` сохранены. Этап 2 (stateful turn-loop,
очереди/компакция в ядре) остаётся проектом.

## 4. Последствия

- Код: `internal/core` (loop/agent/turn/hooks/queues/compaction),
  `internal/tui`/`internal/cmd` (перевод очередей/компакции на ядро),
  `internal/config` (семантика `max-steps`/`steps`), тесты.
- SPEC: уточнить `REQ-SEC-038` (бюджет шагов = форсированный text-only
  финальный ход; при неудаче — явная ошибка с частичной историей),
  `REQ-TUI-013` (сообщение/подсказка), `REQ-ARCH-006` (stateful
  UI-agnostic ядро).
- Документация: `doc/ARCHITECTURE.md`, руководство RU/EN (`max-steps`),
  `AGENT-LOG.md`, `STATE.md`, трассировка.
- Риски: этап 2 меняет контракт ядра и требует аккуратной миграции
  TUI/CLI/тестов; этап 1 ограничен `MaxSteps+1` вызовами и не снимает
  `REQ-SEC-038`. Этап 2 должен сохранить детерминизм и отсутствие
  бесконечных циклов (явные лимиты/`finishTurn end`).

## 4a. Архитектурные представления

- **Логическое:** UI (CLI/TUI/RPC) → `core.Agent` (stateful turn-loop,
  hooks, queues, compaction) → `llm`/`tools`/`compaction`/`session`;
  `core.Run` — адаптер для одного промпта.
- **Процессное:** UI создаёт/восстанавливает агента, подписывается на
  события, передаёт steering/follow-up; ядро само решает
  `finishTurn`/финализацию и вызывает компакцию перед запросом.
- **Данные:** сообщения/ходы/usage/сессии остаются JSON-совместимыми;
  формат сессии не меняется на этапе 1.
- **Развёртывание:** один статический бинарь `we`; web/GUI позже
  используют тот же stateful-контракт (ADR-0007).

## 5. Влияние и риск

Затрагиваются все потребители `core.Run`/`Options`/`Result` (CLI, TUI,
RPC, субагенты, тесты). Этап 1 — минимальный и обратно совместимый по
сигнатурам; этап 2 — архитектурное изменение, требующее отдельного
плана и регрессов. Безопасность: лимиты `REQ-SEC-038` не ослабляются,
финальный text-only ход ограничен одним вызовом и `max-tokens`.

## 6. Пересмотр

После согласования Автором (статус ПРИНЯТО, `D-90`) и реализации
этапов 1–3 (`D-93`); пересмотр — при изменении контракта ядра или отказе
от stateful-модели в пользу сервиса (вариант D).

## 7. Ссылки

`doc/ai/bugs/0015.step-limit-100-stops-completed-task.md`,
`doc/ai/bugs/0010.step-limit-loses-session.md`,
`doc/ai/research/0002.analog-architectures.md`,
`doc/ai/research/0010.agent-core-step-budgets.md`,
`doc/ARCHITECTURE.md`, `doc/SPEC/SPEC-A-architecture.md`,
`doc/SPEC/SPEC-F-security.md` (`REQ-SEC-038`),
`doc/SPEC/SPEC-T-tui-pi-parity.md` (`REQ-TUI-013`),
`internal/core/loop.go`, `internal/core/interface.go`,
`internal/core/doc.go`.
