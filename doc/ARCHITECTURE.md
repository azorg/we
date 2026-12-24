# Архитектура We Extend (we) 0.0.2

| Поле | Значение |
|---|---|
| Дата | 2026-12-19 |
| Статус | проект архитектуры; решения — ADR `doc/ai/adr/0001..0006` |
| Основание | `IDEA.md`, `doc/SPEC/SPEC.md`, `doc/ai/research/0002.analog-architectures.md`, `D-02`, `D-12`..`D-16` |
| Границы | SPEC — требования; здесь — декомпозиция/потоки/пакеты (не нормативные REQ) |

## 1. Стиль и слои

Один статический исполняемый файл Go (`CGO_ENABLED=0`), слоистая архитектура с
зависимостями только вниз; общие действия CLI/TUI в ядре; расширения —
через capability-API. Компоненты — Go-пакеты:

```text
version/                 build metadata package (Version/GitHash/BuildTime, BuildInfo)
cmd/we/                  main: вызов internal/cmd.Main
internal/cmd/            диспетчер команд/апплетов (D-14): App interface,
                         общие флаги/help/version/pass-through, default
internal/cliui/          CLI/REPL: ввод/история/TAB/hotkeys/raw/cancel
                         (адаптация идей cnet/pkg/xterm, D-13)
internal/log/            обёртка xlog: уровни/формат/ротация/поля
internal/config/         YAML/JSON (yconf), providers/models (много, разные
                         API), precedence, валидация, миграция, каталог
                         схемы `we` и `Source` для `pkg/menu` (единое дерево
                         `config` CLI/TUI; ADR-0008/D-20, ADR-0020/D-94,
                         ADR-0022/D-99)
internal/secrets/        credentials (0600), env, auth-хранилище
internal/i18n/           каталоги RU/EN, переключение, fallback
internal/core/           UI-agnostic stateful цикл агента: Agent (Run/Steer/
                         FollowUp, хуки PrepareRequest/TransformContext/
                         FinishTurn/BeforeToolCall/AfterToolCall, очереди,
                         compaction, overflow/usage-limit recovery, мягкий
                         checkpoint max-steps с авто-продолжением продуктивных
                         окон, Result.Outcome/FinishReason) и совместимая
                         обёртка core.Run; Event (включая step_checkpoint),
                         права/подтверждения, действия
internal/session/        JSONL-сессии (Save/Load/Latest/List) + custom
                         run-outcome (типизированный исход хода), общий для UI
cmd/we/                  CLI/TUI-фронтенд (CLI; TUI по SPEC-T)
cmd/we-web/ (позже)      web-фронтенд (HTTP/SSE/WS) над internal/core
cmd/we-gui/ (позже)      GUI-фронтенд на Fyne (CGO только здесь)
internal/llm/            реестр API-адаптеров (anthropic-messages,
                         openai-completions, локальные и др.), модели/
                         capabilities, streaming, tool calls, retry/timeout
internal/llm/openai/     OpenAI-совместимый адаптер (облако/локально)
internal/llm/anthropic/  Anthropic-адаптер
internal/llm/...         прочие адаптеры (по мере)
internal/tools/          read/bash/powershell/edit/write/grep/find/ls,
                         встроенные web_search/web_fetch (выкл. по
                         умолчанию, /web on|off, ADR-0025),
                         лимиты/таймауты/вывод, схемы
internal/ext/            менеджер расширений: манифест, permissions,
                         реестр capability, пакеты/обмен, lint/test
internal/ext/prompt/     prompt-манифест, команды, шаблоны, субагенты
internal/ext/mcp/        MCP-клиент (stdio/http/OAuth, exposure)
internal/ext/skill/      skills (SKILL.md)
internal/ext/lua/        gopher-lua sandbox + capability bindings
internal/ext/rpc/        Go/Python рантаймы через JSON-RPC/stdio
internal/agent/          субагенты/роли, оркестрация, лимиты/бюджеты;
                         выбор модели субагента (явная/текущая/default)
internal/tui/            full-screen TUI (уровень pi, SPEC-T)
internal/tui/theme/      темы/цвета
internal/diag/           doctor/--version/self-check/JSON-диагностика
pkg/markdown/            markdown-рендеринг (ANSI-стили, code/diff, VisibleWidth/Truncate)
pkg/mermaid/             Unicode-рендер Mermaid-диаграмм (порт lovely-mermaid,
                         9 семейств, pkg/markdown markdown.mermaid; Apache-2.0,
                         D-148); stdlib-only, без internal/*
pkg/diff/                раскраска unified diff
pkg/menu/                UI-независимое ядро меню: дерево/пути/навигация/
                         выбор/TAB-цикл/формы/структурированный View;
                         используется деревом config и меню действий (/model);
                         stdlib-only, без internal/*, IO/ANSI/YAML;
                         явные алиасы AddAlias/ResolveAlias (карта пуста) и
                         NormalizeToken с необязательным ведущим `/`
pkg/proxy/               HTTP/SOCKS5 прокси-клиент: разбор/валидация URL,
                         порты 3128/1080, HTTP Transport.Proxy и SOCKS5
                         CONNECT (RFC 1928/1929, ATYP=domain); stdlib-only,
                         без internal/* (адаптация cnet/pkg/proxy, ADR-0024)
pkg/redact/              публичная библиотека redaction: движок (Mask/
                         Unmask/vault/маркеры/политика), `detect` (шаблоны
                         и валидаторы; встроенная `embedded.json` +
                         внешние YAML/JSON/TXT, `transform` (правила замены,
                         контрольные суммы, структурные генераторы),
                         `dict` (пользовательские словари); stdlib-only, без
                         internal/* (ADR-0043/ADR-0045)
pkg/                     прочие публичные контракты (при необходимости)
```

## 1a. UI-фронтенды и переиспользование ядра

Ядро (`internal/core`, `internal/llm`, `internal/tools`,
`internal/session`) не зависит от UI. Фронтенды:

- `cmd/we` — CLI/TUI (сейчас CLI; TUI по `SPEC-T`);
- `cmd/we-web` (позже) — HTTP/SSE/WS-обёртка над `core.Run`/`Event`/
  `session`;
- `cmd/we-gui` (позже) — Fyne GUI, вызывает то же ядро; Fyne/CGO
  допускается только в GUI-исполняемом файле, не в ядре/CLI/сервере.

Контракт ядра: stateful `core.Agent` (`NewAgent(Options)`, `Run(ctx,
prompt, attachments) (Result, error)`, `Steer`/`FollowUp`/
`QueuedPrompts`/`DequeueQueues`, `Messages`, `Usage`) с хуками
`PrepareRequest`/`TransformContext`/`FinishTurn`/`BeforeToolCall`/
`AfterToolCall`, встроенной компакцией между запросами,
overflow-восстановлением, опциональным ожиданием сброса usage-limit и
мягким checkpoint `max-steps` (продуктивные окна продолжаются
автоматически, `EventStepCheckpoint`/`step_checkpoint`; жёсткие пределы —
ресурсные бюджеты, progress stall, ошибка провайдера после ретраев,
отмена); `core.Run(ctx, Options, prompt)` — тонкая совместимая обёртка над
свежим `Agent` для CLI/RPC/субагентов/тестов.
`Options{History, OnEvent, Mode, Registry, Client, Compaction*,
AutoContinueAtUsageLimit, ...}`, `Event{Type, Tool, Output, Delta, IsError,
Retry*, Step, Window, MaxSteps}` (включая `turn_end`, `user_message`,
`retry`, `step_checkpoint`); `Result.Outcome` (`FinishReason`, счётчики,
маскированная ошибка; расширение `agent_settled`); `internal/session` —
JSONL `Save/Load/Latest/List` и custom `run-outcome` (ADR-0033). UI (TUI
через `QueueController`, CLI/RPC через `core.Run`) не дублирует очереди/
компакцию/цикл агента, а сохраняет `Outcome` в сессии.

## 2. Зависимости слоёв

```text
cmd/we -> internal/cmd
internal/cmd -> config, secrets, log, i18n, core, ext, llm, tools, tui, cliui, diag
internal/tui -> core (actions/events), config, i18n, theme, diag
internal/cliui -> core (commands), i18n, config
internal/core -> llm, tools, ext (capability), agent, config/state, log
internal/llm -> (net/http только через адаптеры); pkg/proxy (узкое исключение для транспорта прокси, ADR-0024)
internal/tools -> (fs/exec только через permission interface)
internal/ext -> ext/* runtime, core events (без импорта tui/cliui)
internal/agent -> llm, tools, core (через интерфейсы)
internal/config -> yconf/confdoc, log, pkg/menu (каталог схемы и Source)
internal/diag -> config, ext, llm, secrets (read-only)
```

Запрещено: `core` → `tui/cliui`; `ext` → сырые `os/exec`/`net`/`fs`
вне capability; `llm` → `tui`; `config` → секреты в открытом виде;
локальные копии внешних модулей. Проверка — `make arch`/`scripts/arch-check.sh`
по `doc/ai/quality/ARCH-RULES.tsv` (заполняется при появлении кода).

## 3. Потоки выполнения

1. **CLI:** args → `internal/cmd` (global flags, команда, pass-through) →
   applet (`run`, `config`, `tui`, `session`, `ext`, `pack`, `doctor`,
   `audit`, `snapshot`, `diag`); восемь команд по файлам состояния
   `config`/`models`/`keys`/`mcp`/`permissions`/`trust`/`auth`/`redaction`
   (ADR-0034) →
   text/JSON/RPC вывод.
2. **TUI:** `internal/tui` → `internal/core` (stateful `Agent`, действия/
   события) → `llm/core/tools/ext`; UI-события/стриминг/`turn_end`/
   `user_message`/`retry` → рендер; очередь steering/follow-up и её
   отображение принадлежат `core.Agent` (TUI использует `QueueController`
   и `pendingZoneLines`), собственная очередь/авто-компакция в TUI не
   дублируются; `step_checkpoint` показывается служебным статусом,
   `Outcome` сохраняется в `run-outcome`.
3. **LLM-запрос:** `core` → `llm.Provider.Stream` → адаптер (HTTP/SSE/WS) →
   события (text/thinking/tool_call/usage/error/retry) → `core` →
   TUI/JSON/CLI; transient retry (429/502/503/504/сеть до первой дельты) и
   `Retry-After`/reset-hints — в `llm.RetryClient`; overflow-компакция и
   опциональное `auto-continue-at-usage-limit` ожидание сброса с
   повторным запросом — в `core.Agent` (событие `retry`, отмена по
   `context`).
4. **Инструмент:** модель → `core` tool_call → permission check
   (режим/подтверждение/права расширения) → `internal/tools` или
   `ext`-инструмент → результат (лимит вывода) → `core`.
5. **Расширение:** манифест → валидация/права → рантайм (prompt/MCP/
   skill/Lua/JSON-RPC) → capability-вызовы → события/регистрации.
6. **Файл конфигурации/мастер:** `tui`/CLI адаптер → `pkg/menu.Session`
   (дерево файла/`TAB`/`View`, путь листа внутри команды без префикса;
   активная карта алиасов пуста, движок поддерживает явные алиасы) →
   `internal/config` (`Source`/каталог схемы,
   yconf; комментарии/атомарно) → `secrets` (0600) → проверка провайдера
   → сохранение. Файловые операции `we config init|path|migrate|edit|reset`
   остаются CLI-only; `auth print-*` — явные операции команды `auth`.
   `/model` использует тот же `pkg/menu` в режиме выбора (активная модель
   сессии), не меняя `default-model`; Ctrl+S-сохранение значения по умолчанию
   и действие `app.model.save` удалены.

## 4. Пакеты и ответственность

| Пакет | Владеет | Не делает |
|---|---|---|
| `internal/cmd` | разбор CLI/команды, коды, help | бизнес-логику агента |
| `internal/tui` | рендер/ввод/оверлеи/themes | вызовы провайдеров напрямую |
| `internal/cliui` | line-mode ввод/история/REPL | full-screen рендер |
| `internal/core` | stateful агент: цикл/хуки/очереди/компакция/события/права | сеть/fs напрямую вне tools/llm |
| `internal/llm` | протоколы провайдеров | UI/сессии |
| `internal/tools` | встроенные инструменты (включая `web_search`/`web_fetch`, выкл. по умолчанию, ADR-0025) | обход permissions/офлайн/лимитов |
| `internal/ext` | манифест/права/рантаймы | импорт tui/cliui |
| `internal/agent` | субагенты/оркестрация | дублирование core-цикла |
| `internal/config` | YAML/JSON/precedence, каталог схемы `we` и `Source` для `pkg/menu` | хранение секретов, рендер |
| `pkg/menu` | UI-независимые дерево/меню/сессия/`TAB`/`View`/формы/явные алиасы | предметная область/IO/ANSI/YAML/секреты |
| `pkg/proxy` | HTTP/SOCKS5 прокси-клиент (stdlib-only): разбор/валидация URL, транспорт, SOCKS5 `CONNECT` | конфигурация/LLM-политику/UI/секреты в логах |
| `pkg/redact` (+`detect`/`transform`/`dict`) | публичная библиотека redaction (stdlib-only): шаблоны, правила замены, vault, пользовательские словари | UI/config-интеграция (в `internal/core`/`internal/config`) |
| `internal/secrets` | credentials/0600 | вывод в логи |
| `internal/compaction`/`internal/session` | история/сжатие/дерево | UI |

## 5. Потоки данных и состояние

- `~/.we/` — config/auth/sessions/extensions; `.we/` — проект;
  `~/.local/state/we`/`~/.cache/we` — состояние/кэш (XDG).
- Сессии — JSONL (версия/записи) в `internal/session`; SQLite —
  опциональный бэкенд (`OPEN-03`).
- Манифест/пакет расширения — `internal/ext`; исполнение — рантаймы;
  права — единый `PermissionSet`.

## 6. Переносимость и сборка

- Go 1.27+, `CGO_ENABLED=0`, `-trimpath`, версия из `VERSION.txt`.
- Linux (любой современный дистрибутив); Windows — кросс-сборка + дым в
  Wine при наличии; macOS — планы; build-теги/пути; PTY/терминал —
  degraded-режим; внешние модули — `pkg/EXTERNAL.md`.
- `xlog`, `yconf/confdoc/genconf`, `cterm`-утилиты, `gopher-lua`,
  `x/term`/`pty` — по `D-12`/`D-13`; Fyne/cgo не используются.

## 7. Ссылки

`doc/SPEC/SPEC-A-architecture.md` (требования к архитектуре),
`doc/ai/adr/0001..0006`, `doc/ai/research/0002.analog-architectures.md`,
`D-02`, `D-12`..`D-16`.
