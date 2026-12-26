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
internal/tools/          read/bash/edit/write/grep/find/ls (оболочки — §3а),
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

## 3а. Как работает агентский цикл ReAct

**Модель выбирает следующее действие, а `we` выполняет его и сообщает
результат.** Это и есть цикл ReAct (Reason + Act): оценить задачу по
доступным данным, запросить действие, получить наблюдение и с учётом
новых данных решить, что делать дальше. Например, на вопрос «Какая версия
указана в `VERSION.txt`?» модель может запросить чтение файла. Само имя
файла в вопросе ещё не даёт модели доступа к его содержимому.

Один запрос пользователя может потребовать нескольких **шагов**. На схеме
показан обычный ход без повторов из-за сетевых ошибок и без новых сообщений
из очереди. Если данных уже достаточно, модель отвечает за один шаг.

```mermaid
flowchart TD
    U[Запрос пользователя] --> C[we собирает контекст]
    C --> M[LLM формирует ответ на шаг]
    M --> Q{Есть вызовы инструментов?}
    Q -->|Да| P[we проверяет каждый вызов]
    P --> A{Разрешено?}
    A -->|Да| T[Обработчик выполняет действие]
    T --> R[Результат или ошибка]
    A -->|Нет| R
    R --> H[we добавляет ответ модели и результаты в историю]
    H --> C
    Q -->|Нет| F[we возвращает текст ответа]
```

### Что получает и что возвращает LLM

На каждом обычном шаге `core.Agent` собирает `llm.Request`. Адаптер
переводит его в формат конкретного провайдера. В запросе есть:

- `System` — инструкции агенту, в том числе подключённые правила проекта;
- `Messages` — доступная история: сообщения пользователя, вложения,
  прежние ответы модели, вызовы инструментов и результаты;
- `Tools` — описания доступных действий, а не код их обработчиков;
- `Model`, `MaxTokens`, `Thinking` — выбор модели, предел длины ответа и
  режим рассуждения, если провайдер его поддерживает.

При потоковой передаче интерфейс может показать первые фрагменты ещё до
конца шага. Для решения о продолжении цикла ядро разбирает собранный
`llm.Response`, а не последнюю строку на экране. Один ответ может содержать
несколько блоков разных типов.

| Блок `Content` | Что означает | Как его использует `we` |
|---|---|---|
| `thinking` | Отдельно переданная провайдером часть рассуждения | Не входит в текст `Response.Text()` и не запускает инструмент |
| `text` | Обычный текст для пользователя | Может быть и промежуточным пояснением, и итогом |
| `tool_use` | Запрос действия: идентификатор, имя и аргументы | Ядро обрабатывает вызов и связывает результат с его идентификатором |

**Как отличить промежуточный текст от итога?** Фраза «Сейчас проверю»
вместе с `tool_use` — пояснение к действию. В обычном завершённом ответе
без вызовов ядро берёт непустой `text` как итог шага. Оно не ищет слова
«думаю» или «готово». Если провайдер не выделяет рассуждение отдельно,
по обычному тексту надёжно отличить его от ответа нельзя. Скрытые
рассуждения модели агенту недоступны. Один `thinking` без текста и без
вызовов не считается успешным ответом.

`StopReason` описывает остановку генерации, а не обязательно конец задачи.
Например, при `max_tokens` ядро отдельно обрабатывает обрыв и не исполняет
недописанный вызов. Даже после текстового ответа `FinishTurn` или очередь
новых сообщений могут продолжить работу. Отмена, исчерпание бюджета и
повторение вызовов без прогресса могут остановить цикл без успешного итога.

### Откуда модель знает про инструменты

`toolDefinitions` в `internal/core/loop.go` берёт из реестра имя,
описание и JSON-схему аргументов каждого инструмента. По описанию модель
выбирает действие, по схеме — заполняет поля. Встроенный `bash`, например,
требует строку `command` и допускает необязательное `timeout_ms`.
Пример запроса действия в представлении `we`:

```json
{"type":"tool_use","id":"c1","name":"bash","input":{"command":"cat VERSION.txt"}}
```

Обычный фрагмент кода в ответе не запускает оболочку. Ядро обрабатывает
распознанные вызовы (включая поддерживаемые текстовые форматы), проверяет
права и при необходимости запрашивает подтверждение. При отказе команда
не запускается. Разрешённый вызов `bash` выполняет обработчик `handleBash`
на машине агента: запускает `bash -lc` с учётом политики и лимитов,
собирает стандартный вывод, поток ошибок и код завершения.

**Наличие программы, объявление инструмента и разрешение на вызов — три
разные вещи.** В этой реализации `internal/tools/builtins.go` регистрирует
`bash`, но не отдельный `powershell`. Установка PowerShell не добавляет
его в `Tools` и не переключает `bash` на другую оболочку. Для чтения файла
можно вообще обойтись без оболочки: вызвать `read` с полем `path`.

### Что из ответа попадает в следующий запрос

Проследим тот же пример через `read`. Идентификатор `c1` связывает запрос
модели с результатом хоста, даже если модель запросила сразу несколько
действий. Содержимое сообщений показано сокращённо.

```mermaid
sequenceDiagram
    participant A as we
    participant M as LLM
    participant T as read
    A->>M: 1. Инструкции, вопрос и инструменты
    M-->>A: text: Проверю файл
    M-->>A: tool_use c1: read VERSION.txt
    A->>T: Чтение разрешено
    T-->>A: 0.0.2
    A->>M: 2. Контекст с ответом и tool_result c1: 0.0.2
    M-->>A: text: В файле указана версия 0.0.2.
```

В `Messages` перед вторым запросом есть три сообщения:

1. `user` — исходный вопрос.
2. `assistant` — ответ первого шага, включая «Проверю файл» и `tool_use`
   с аргументами. Так модель видит, **что уже запросила**.
3. `user` с блоком `tool_result` и `tool_use_id: c1` — данные от `we`,
   а не новая реплика человека. Так модель узнаёт, **что произошло**.
   Вместо версии здесь могла быть ошибка чтения.

Это внутреннее представление. Например, адаптер OpenAI Chat Completions
передаёт результат с ролью `tool`. Блоки `thinking` могут остаться в
истории ядра, но их повторная отправка зависит от адаптера: этот адаптер
передаёт текст и вызовы ассистента, а адаптер Ollama умеет передавать и
`thinking`. Счётчики `Usage` и события отрисовки не дописываются к реплике
модели. Итоговый текст остаётся в истории для следующего вопроса.

### Объём контекста

На каждом шаге ядро берёт текущую историю, а не только последнее сообщение.
В контекст входят и аргументы вызовов (например, старый и новый текст
`edit`), и результаты. Повторное чтение файла может добавить ещё одну
копию его содержимого. От субагента возвращается его ответ, а не вся
внутренняя переписка.

`truncateToolOutput` в `internal/core/loop.go` сохраняет до 16 КиБ вывода
на один результат (байты, не токены). При обрезке ядро отступает до
границы символа UTF-8 и добавляет `...[truncated]` сверх этого лимита.
На аргументы вызова этот лимит не распространяется.

При постоянном приросте истории без компакции размер запроса на шаге `n`
растёт как O(n), а суммарное число входных токенов за `n` шагов — как
O(n²). Кэш сокращает повторные вычисления, но не освобождает контекстное
окно. Компакция освобождает место, заменяя старую часть истории сводкой;
при этом отдельные детали могут быть утрачены.

### Что такое кэш запроса

В двух запросах выше начало часто совпадает. Вместо повторной обработки
тех же входных токенов провайдер может переиспользовать уже вычисленное
состояние модели для общего начала запроса (кэш префикса). Это может
сократить задержку и стоимость ввода. Изменение инструкций в начале
запроса может уменьшить совпадающую часть. Правила и срок хранения
определяет провайдер; `we` учитывает попадания по его статистике `Usage`,
например `cached_tokens` или `cache_read_input_tokens`.

Кэш не заменяет историю и не хранит актуальную копию рабочего каталога.
Даже при попадании в кэш модель получает новый результат `c1` и генерирует
новый ответ. Если файл изменился, для проверки нужна новая операция чтения:
старое значение в истории само не обновится.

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
