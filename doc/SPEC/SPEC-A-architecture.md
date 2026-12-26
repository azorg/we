# SPEC-A — Требования к архитектуре и границам

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-A-architecture.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |
| Примечание | SPEC — требования; декомпозиция/ADR — `doc/ARCHITECTURE.md`, `doc/ai/adr/` |

## 1. Нормативные требования

- `REQ-ARCH-001 (MUST)` Ядро агента/сессий/действий MUST быть отделено от
  интерфейсов CLI/TUI и от провайдеров/инструментов интерфейсами; одно
  действие MUST иметь одну реализацию и одинаковое поведение в CLI/TUI
  (`INV-TERM-001`). Проверка: arch-check/тесты паритета, ревью ADR.
- `REQ-ARCH-002 (MUST)` Расширения и инструменты MUST работать только
  через capability-API и проверку permissions; прямой доступ к ОС/сети/
  секретам в обход ядра запрещён (`INV-EXT-001/002`). Проверка: arch-check,
  негативные тесты.
- `REQ-ARCH-003 (MUST)` Внешние зависимости MUST быть ограничены
  `pkg/EXTERNAL.md` (xlog, yconf/confdoc/genconf, YAML-пакеты, SQLite,
  gopher-lua, `coder/websocket`, `clipperhouse/displaywidth`/`uax14`,
  x/term/pty при необходимости); локальные копии внешних
  модулей и Fyne/cgo-компоненты MUST NOT использоваться (`REQ-BUILD-001`).
- `REQ-ARCH-004 (MUST)` Сессии/конфигурация/секреты MUST иметь раздельных
  владельцев и явные форматы с версией/миграцией (`SPEC-B`).
- `REQ-ARCH-005 (MUST)` Архитектурные решения MUST оформляться ADR
  (`doc/ai/adr/NNNN.*`) и отражаться в `doc/ARCHITECTURE.md`; изменение
  границ/контрактов — через ADR/решение (`D-17`). Проверка: ревью,
  наличие ADR/architecture.

- `REQ-ARCH-006 (MUST)` Ядро (`internal/core`, `internal/llm`,
  `internal/tools`, `internal/session`) MUST быть UI-agnostic и
  переиспользоваться тремя фронтендами: CLI/TUI (`cmd/we`), web
  (`cmd/we-web`, позже) и GUI на Fyne (`cmd/we-gui`, позже). Ядро не
  импортирует UI-пакеты и не пишет в stdout/stderr; взаимодействие — через
  stateful `core.Agent` (`NewAgent`/`Run`/`Steer`/`FollowUp`, хуки
  `PrepareRequest`/`TransformContext`/`FinishTurn`/`BeforeToolCall`/
  `AfterToolCall`, очереди steering/follow-up, встроенная компакция,
  overflow/usage-limit recovery, мягкий checkpoint `max-steps` с
  авто-продолжением продуктивных окон и типизированный `Result.Outcome`),
  совместимую обёртку `core.Run`, `Result`/`Event`/`OnEvent` (`turn_end`,
  `user_message`, `retry`, `step_checkpoint`) и общий `session`;
  TUI/CLI/RPC не дублируют очередь/компакцию/цикл агента и сохраняют
  `Outcome` в JSONL (`run-outcome`); ядро эмитит `agent_settled`
  (`ADR-0019`, `ADR-0033`). Fyne/CGO допускается только в отдельном GUI-исполняемом
  файле (`ADR-0007`, `D-19`). Проверка: arch-check/ревью границ, тесты
  ядра без UI (`TestAgentHooksAndReuse`, `TestAgentToolHooksAndSteering`,
  `TestAgentFollowUpRunsAfterTurn`,
  `TestAgentBuiltInCompactionBetweenRequests`,
  `TestAgentOverflowRecovery*`, `TestAgentAutoContinue*`).

- `REQ-ARCH-007 (MUST)` Маскирование чувствительных данных (redaction)
  MUST быть отдельной публичной библиотекой `pkg/redact` (stdlib-only, без
  импортов `internal/*`) с декомпозицией: движок (`pkg/redact`), библиотека
  детекторов и шаблонов (`pkg/redact/detect`), библиотека прямого и
  обратного преобразования (`pkg/redact/transform`), пользовательские
  словари (`pkg/redact/dict`, без встроенных списков слов), vault в
  памяти; формат шаблонов и правила замены — `REQ-SEC-055`/ADR-0045;
  интеграция с агентом — через `internal/core` (`redaction_gate.go`),
  настройки — `internal/config` (`REQ-SEC-053`, `REQ-SEC-054`,
  `REQ-SEC-055`, ADR-0043/ADR-0045). Проверка: `make arch-check`,
  `go test ./pkg/redact/...`, ревью границ.

## 2. Ограничения

- Go 1.27+, `CGO_ENABLED=0`, статический исполняемый файл; Linux первично,
  Windows — кросс-сборка/дым в Wine при наличии; macOS — только планы.
- Целевая граница Windows (`ADR-0084`, `REQ-E-013`): `windows/cmd/we`
  подключает общее ядро и `windows/internal/...` в том же Go-модуле.
  Ядро не импортирует адаптеры; зависимости задаются при запуске.
  Linux-сценарии WSL не являются нативной Windows-сборкой.
- Запрещённые направления зависимостей и правила границ — в
  `doc/ARCHITECTURE.md` §2 и `doc/ai/quality/ARCH-RULES.tsv` (после кода).
- Детальная декомпозиция пакетов — `doc/ARCHITECTURE.md` (не нормативный
  SPEC); решения — ADR-0001..0006.

## 3. Ссылки

`doc/ARCHITECTURE.md`, `doc/ai/adr/README.md`,
`doc/ai/research/0002.analog-architectures.md`, `SPEC-O-contracts.md`.
