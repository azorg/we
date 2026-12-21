# TODO — только открытые/текущие задачи

Формат: `[ ]`/`[~]`/`[x]` ID, суть; ссылка. `[x]` удалять при следующей
правке. История — git, планы, `AGENT-LOG.md`.

- [~] `WE-0093` (план `0089`, ADR-0039, `D-128`, ЗАПЛАНИРОВАНО) — доступ opencode/pi/codewhale к индексу `we`: stdio MCP-мост `we idx mcp` (7 инструментов, тонкий адаптер над `internal/idx`), CLI-baseline `we idx …`, обязательная инструкция «Навигация по репозиторию» в `AGENTS.md`/скиле, открытый JSON-кэш в `doc/manual` RU/EN; критерии — ≥1 вызов на навигационную сессию у каждого агента (база: opencode 0/487), иначе «CLI-only»; зависит от плана `0088` (S2–S3).
- [~] `WE-0092` (план `0088`, ADR-0038, `D-127`, ЗАПЛАНИРОВАНО) — индекс рабочего пространства в `we`: `internal/idx` (stdlib, JSON-кэш 0600 вне git, автосвежесть), CLI `we idx …`, встроенный инструмент агента `idx`, stdio MCP-мост `we idx mcp` для opencode/pi/codewhale; замена `tools/weidx`; пилоты (P2…P5, обезличенно) — удаление локальных индексаторов, статические карты во все пилоты, инструкция «навигация: `we idx`»; уроки — в `ai-rnd`; критерии — ADR-0038 §6, фазы S0–S5.
- [ ] `WE-0091`/BUG `0060/0061/0062/0063` ИСПРАВЛЕНЫ (2026-12-21; ADR-0037, `D-126`, протокол `0045`): статус redaction (`redaction: enabled`, `effective-policy`, `effective-source: user|project|session`); headless `ask` — явная ошибка `ErrRedactionNoApprover` с подсказкой `--redaction-policy mask|send`; флаг `we run --redaction-policy ask|mask|send` (запуск-локально, `send` warning); позиционные детекторы CARD/INN/BANK не срабатывают на дробных/экспоненциальных/hex-литералах (`validNumericContext`); меню `ask` CLI/TUI/RPC показывает маскированные превью значений (`PreviewValue`, до 4 на тип) без сырых значений; `REQ-SEC-044/050/051`, `AC-SEC-06`; тесты `internal/redact/{false_positive,preview}_test.go`, `internal/config/redaction_policy_test.go`, `internal/core/redaction_ask_test.go`, `internal/cmd/{redaction_policy,redaction_run_policy,redaction_approver}_test.go`, `internal/tui/redaction_prompt_test.go`; `make check` PASS; остаток BUG 0063 (`pwd = getcwd()`) закрыт: `validCodeExpressionContext` для PASSWORD/SECRET/LOGIN (тесты `Test_CodeAssignmentNotPassword`, `Test_PasswordLiteralStillDetected`, `TestRunRedactionAskIgnoresCodeAssignment`).
- [ ] `WE-0090`/BUG `0066` ИСПРАВЛЕН (2026-12-21): история ввода редактора TUI и line-режима разделена на две независимые ветви — запросы к LLM/агенту и slash-команды (первый непробельный символ `/`); `Up/Down` листают ветвь по текущему вводу редактора без смешения, черновик и курсор у каждой ветви свои, модальные ответы не пишутся ни в одну ветвь; `REQ-TUI-012`, `SPEC-T` §2.1.4/§3.1, `SPEC-C` §3; тесты `internal/tui/input_history_split_test.go`, `internal/cliui/split_history_test.go`, протокол `doc/ai/qa/0044.editor-history-split.md`; остаток — лимит 100 для TUI-истории (отдельная задача) и отдельный tmux-сценарий.
- [ ] `WE-0089`/BUG `0065` ИСПРАВЛЕН (2026-12-21): схемы инструментов нормализуются на границе `internal/llm` в корректный JSON Schema object (`type: object`, `properties` — объект, `required` — массив) во всех 4 провайдерах и в обоих путях (`internal/llm/tools_schemas.go`: `convertSchemas`/`normalizeToolSchema`); пустая/некорректная схема (`"properties": []`) раньше давала `HTTP 500 JSON schema error at #: properties must be an object` на llama.cpp `b13026` (локальные Qwen4 парка не работали с инструментами); `REQ-LLM-017`, тесты `internal/llm/tools_schemas*_test.go`, протокол `doc/ai/qa/0042.tool-schema-properties.md`; остаток — валидация вложенных типов схем расширений/MCP (BUG 0065 §9.1).
- [ ] `WE-0086` (план `0083`, В РАБОТЕ) — интерактивная обнаруживаемость TUI (`REQ-TUI-037`): BUG `0053` ИСПРАВЛЕН (интерактивный выбор `/config redaction policy set` + scope, completion ask/mask/send, preview-ввод; unit + tmux `UI-061`, протокол `0036`); остаток класса — `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv` `DISC-12..17` (голые `/config get|set|unset`, `auth set|login`, `mcp add|edit|remove`, `permissions allow|deny|revoke`).
- [ ] `WE-0085`/BUG `0054` ИСПРАВЛЕН (2026-12-21): ретрай транзиентных ошибок провайдера в потоке `event: error`/error-чанка до первой дельты (`streamError`/`Retryable`, Anthropic/OpenAI/Google/Ollama, тесты `internal/llm/stream_error_test.go`, протокол `doc/ai/qa/0035.provider-stream-error-retry.md`).
- [ ] `WE-0087`/BUG `0055` ИСПРАВЛЕН (2026-12-21, ADR-0033/`D-121`, план `0084`): `max-steps` — мягкая контрольная точка с авто-продолжением продуктивных окон; типизированный `Outcome`/`FinishReason`, `step_checkpoint`/`agent_settled`, `run-outcome` в сессии; тесты `TestRun_StepCheckpointSurvivesManyProductiveSteps` и др., протокол `doc/ai/qa/0037.agent-run-controller.md`.
- [ ] `WE-0084` (план `0082`) закрыт 2026-12-21 — второе браузерное
  MCP-расширение Chromium/Google Chrome (`mcp/we-mcp-chromium`, CDP,
  `extensions/chromium`) и условный паритет с Firefox: общий код серверов
  вынесен в `pkg/mcpbrowser` (в сборку `we` не входит,
  `TestNotLinkedIntoWeBinary`), `mcp/we-mcp-firefox` переведён на общий
  пакет; `REQ-MCP-003`, `AC-MCP-02`, ADR-0031, `D-119`, протокол
  `doc/ai/qa/0032.external-mcp-chromium-parity.md`; `bin/we` не
  пересобирался; `make test-mcp-firefox`/`make test-mcp-chromium` (fake +
  live Firefox 153.7.0 / Chromium 156.0.8078.79) PASS, `we mcp
  probe/call chromium|firefox`, `we doctor --probe-mcp` — ok.
- [ ] Ранее: `WE-0083` (план `0081`) закрыт 2026-12-21 — политика redaction `ASK` по умолчанию, безопасные кандидаты и исключения рабочего контекста, меню `m/a/d` + области (`maskAll`/`sendAll`), контракт placeholder-ов; ADR-0030, `D-118`, BUG `0051`, `REQ-SEC-044..047/050`, `AC-SEC-03/05`, протокол `doc/ai/qa/0033.redaction-ask-policy.md`.
- [ ] Ранее: `WE-0082` (план `0080`) закрыт 2026-12-21 — руководство
  автора расширений (внешний MCP-сервер и Lua), раздел API MCP в manual,
  PDF `extensions.pdf`/`extensions.en.pdf` по `make docs` рядом с
  `manual.pdf` (RU+EN); `REQ-DOC-011/012`, `AC-DOC-05`, `D-117`, протокол
  `doc/ai/qa/0031.mcp-extensions-guide.md`.
- [ ] Ранее: `WE-0075` (план `0073`, срезы S0–S7) закрыт
  2026-12-21 — пробелы SPEC 0.0.1 по аудиту `0072` устранены,
  повторный аудит `doc/ai/audit/0075.final-spec-compliance-audit.md`,
  протокол `doc/ai/qa/0023.catchup-spec-gaps-s6.md`, срез S7 (`D-109`:
  `/ls [ls-аргументы...]`/`/pwd`, рекурсивный `@`-поиск, `UI-056`),
  локальный тег `v0.0.1`; push/MR — по указанию Автора (`D-07`, `D-10`).

Ранее закрытые задачи `WE-0002..WE-0064` (включая `WE-0063` —
автоматический коридорный прогон, протокол
`doc/ai/qa/0016.corridor-0.0.1.md`) отражены в
`doc/SPEC/TRACE-MAP.tsv`, `doc/ai/plans/0050..0059`, `doc/ai/STATE.md` и
`AGENT-LOG.md`. Отложенные вопросы (`OPEN-01/05/08/16/18`, `D-50`)
зафиксированы в `doc/SPEC/SPEC-I-open-issues.md`; релиз 0.0.1 подготовлен
(`doc/ai/qa/0009.release-0.0.1.md`), локальный тег `v0.0.1` снят Автором до
завершения коридорного тестирования.
