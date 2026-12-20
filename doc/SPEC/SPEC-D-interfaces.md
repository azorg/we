# SPEC-D — Интерфейсы, CLI, провайдеры и API расширений

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-D-interfaces.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT |
| Основание | `IDEA.md`, `SPEC.md` §4, research 0001/0002 |

## 1. Общие положения

CLI/TUI используют общее ядро действий. Сообщения/ошибки/логи/справка —
English; пользовательские руководства — RU+EN; `IDEA`/SPEC/`doc/ai` —
русский (`D-11`). Версии контрактов явные (`api_version`, `version`).

## 2. CLI

### 2.1. Запуск

```text
we [options] [--] [@files...] [messages...]
we <command> [options] [args...]
```

Без команды — TUI (при TTY; иначе print/текст). `@path` — файл/изображение
(относительно cwd); stdin — ввод; `--` — конец опций (сообщение с `-`).
`we <prompt>` — default-команда, если первый токен не является командой
и не начинается с `-` (совместимость с pi; `we run ...` — явно).

### 2.2. Опции (pi-совместимые; полный список — эталон pi 1.10.0)

| Группа | Опции |
|---|---|
| Режим/вывод | `-p/--print`, `--mode text|json|rpc`, `--export <file> [out]` |
| Модель | `--provider <name>`, `--model <pattern>`, `--models <patterns>`, `--thinking <level>`, `--api-key <key>`, `--list-models [search]` |
| Права/режим | `--permission-mode chat|ask|accept-edits|full-access`, `--full-access`, `--yolo`, `--auto` (алиас full-access), `we perm ...` |
| Сессии | `-c/--continue`, `-r/--resume`, `--session <path|id>`, `--session-id <id>`, `--fork <path|id>`, `--session-dir <dir>`, `--agent-dir <dir>`, `--no-session`, `-n/--name <name>` |
| Инструменты | `-t/--tools <list>`, `-xt/--exclude-tools <list>`, `-nt/--no-tools`, `-nbt/--no-builtin-tools` |
| Ресурсы | `-e/--extension <path>`, `-ne/--no-extensions`, `--no-mcp`, `--skill <path>`, `-ns/--no-skills`, `--prompt-template <path>`, `-np/--no-prompt-templates`, `--theme <path>`, `--use-theme <name>`, `--no-themes`, `-nc/--no-context-files` |
| Промпт/процесс | `--system-prompt <text|path>`, `--append-system-prompt <text|path>` (повторяемый), `--tui-mode fullscreen|regular`, `--preview-request`, `--verbose`, `-a/--approve`, `-na/--no-approve`, `--offline`, `-h/--h`, `-help/--help`, `-v/--version` |

`--thinking`: `off|minimal|low|medium|high|xhigh|max` (клампится по
способностям модели). `--models`: точные ID/`provider/model`, fuzzy/
glob/`*`, `:thinking`. `--tools`: allowlist или только `+name/-name`
(меняет default); MCP-инструменты сохраняются, если нет `mcp__*`;
`--exclude-tools` — denylist после всего. `--session*`: ограничения
сочетаний как в pi (`--fork` не с `--session/-c/-r/--no-session`;
`--session-id` не с `--session/-c/-r`).

### 2.3. Подкоманды `we`

| Команда | Подкоманды/назначение |
|---|---|
| `run` | неинтерактивный запуск (сообщение/флаги как у `we -p`) |
| `config` | `init`, `show`, `validate`, `migrate`, `edit`, `get <key>`, `set <key> <value>`, `unset <key>`, `theme list|set|show`, `provider add/remove/edit/list`, `model add/remove/edit/list/default`, `wizard` (флаги или интерактивно на TTY/`--interactive`), `setup [<area> [<param>] [<value>]]` (интерактивный аналог TUI `/config`, общий движок, `keys`/`--defaults`); эквивалент TUI-мастера/`/config` (ADR-0008/ADR-0020, D-27/D-94) |
| `perm` | `help`, `list`, `allow`, `deny`, `revoke`, `reset`, `mode`, `read-all`, `all` (`--scope project|user|session`, `--project PATH`, `--json`, `--resource`); директивы `read-all`/`all` раскрываются в правила с ресурсом `**`, `mode` принимает алиасы `read-all`/`all`; единый сервис с TUI `/perm` (ADR-0009/ADR-0015) |
| `models` | список/поиск моделей (`--json`); `energy <ref>` — просмотр/установка/очистка энергополей; `calibrate <ref>` — needle-benchmark и сохранение `energy-j-per-token` (`REQ-CFG-013/014`) |
| `session` | `list`, `show`, `export`, `import`, `delete`, `fork`, `rename` |
| `auth` | `login`, `logout`, `check [--json]`, `status`, `print-api-key`, `print-bearer-token` |
| `mcp` | `add`, `remove`, `list [--json]`, `login`, `logout`, `enable/disable`, `expose` |
| `ext` | `new`, `lint`, `test`, `pack`, `install`, `uninstall`, `export`, `import`, `list`, `enable`, `disable` |
| `pack` | пакет/шаринг расширений (`export/import/pack`) |
| `update` | обновление `we`/расширений/каталога моделей (`--extensions`, `--models`, `--all`, `--force`, `--self`) |
| `list` | список установленных источников/расширений |
| `install/remove/uninstall` | алиасы управления расширениями/пакетами |
| `doctor` | диагностика (`--json`, `--probe-local`, `--probe-api`, без секретов) |
| `help` | справка/`--help` |

Коды возврата: `0` успех; `1` ошибка выполнения/проверки; `2` ошибка
использования/аргументов (для `-h/--h`/`-help/--help`/`help` — 0; для
`--version` — 0).
В `--mode json/rpc` stdout — только JSONL (`SPEC-D` §7).

### 2.4. Справка CLI (два режима)

- **Короткая справка:** `we -h`, `we --h`, `we <команда> -h`,
  `we <команда> --h` — список опций в стиле пакета `flag`: имя, тип,
  значение по умолчанию и краткое описание; без разделов описания.
  Код возврата 0.
- **Полная справка:** `we -help`, `we --help`, `we help`,
  `we <команда> -help`, `we <команда> --help`, `we help <команда>` —
  полноценный текст на английском языке: назначение, описание команд,
  переменные окружения, все флаги с типами/умолчаниями/описанием,
  примеры использования. Для каждой подкоманды — своя полная справка.
  Код возврата 0.
- Длинные строки справки и вывода переносятся (word-wrap, терминал/80
  колонок), не обрезаются (`REQ-CLI-006`).
- Справка работает без конфигурации/сети/секретов; вывод — только
  stdout; ошибки использования — stderr и код 2.
- `man`-страницы `we(1)` и подкоманд поставляются на русском и
  английском языках (`doc/man/we.1`, `doc/man/we.ru.1` или
  эквивалентная схема RU/EN); исходный код — артефакты релиза
  (`REQ-DOC-001`, `REQ-CLI-005`).

### 2.4a. Права, подтверждения и режимы (D-24/ADR-0009)

- По умолчанию (zero-config) — `chat`: действия инструментов требуют
  явного разрешения; в неинтерактивном режиме без approver'а — deny.
- Подтверждение: общее меню доверия — доступ `r`/`w`/`b`, область
  `1` once / `2` session / `3` project / `4` global / `deny`, для `r`/`w`
  покрытие файлов `c` (только точный ресурс запроса) или `a` (`**` — все
  файлы и подкаталоги безусловно в выбранной области); для `bash` без
  шага файлов — `bash *` (все команды, workspace и подкаталоги).
- Управление правами (просмотр/выдача/отзыв/сброс/режим) — единое:
  - CLI: `we perm list|allow|deny|revoke|reset|mode|read-all|all`
    (`--scope project|user|session`, `--project PATH`, `--json`);
    `we perm allow <tool> [resource]` и `revoke <id|tool resource>`
    — симметричные операции одной схемы; директивы `read-all`/`all`
    работают как подкоманды и как аргумент `allow`/`deny`/`revoke`
    (развёртка в правила `**` для read-инструментов или всех встроенных
    инструментов, `REQ-SEC-048`);
  - TUI: `/perm` (тот же сервис: список/добавить/удалить/сброс,
    директивы `read-all`/`all`), `/mode [chat|ask|read-all|accept-edits|full-access|all]`,
    `/full-access`.
- Хранение: `~/.we/permissions.yaml` (JSON `permissions.json` — второй
  вариант; 0600/0700, проекты по каноническому пути workspace;
  `once`/`session` не persist); проектный `.we/permissions.yaml` (JSON
  второй) только deny/ask; managed policy — высший приоритет.
- Простой полный доступ: `--full-access`/`--yolo`/`--auto` (CLI) и
  `/full-access` (TUI) — одношаговое предоставление любых полномочий без
  ритуалов/правки файлов конфигурации; отзыв/сброс — теми же командами; факт
  включения и предупреждение фиксируются в сессии/аудите.

### 2.4c. Полное управление конфигурацией из CLI/TUI (D-27)

- CLI: `we config get <key>`, `we config set <key> <value>`,
  `we config unset <key>` (точечные ключи, списки/валидация/ошибки без
  секретов), `we config theme list|show|set <name>`, а также все
  существующие подкоманды провайдеров/моделей/мастера/`--genconf*`;
  `we config model add|edit` и `we config wizard` принимают необязательные
  флаги тарифов/энергии (`--input-cost`, `--output-cost`,
  `--cache-read-cost`, `--cache-write-cost`, `--currency`,
  `--power-watts`, `--energy-price-kwh`, `--energy-j-per-token`);
  `we models energy|calibrate` — единый сервис с TUI `/energy`
  (`REQ-CFG-013/014`). Интерактивный CLI (`we config wizard` на TTY или с
  `--interactive`; `we config setup [<area> [<param>] [<value>]]`,
  включая `keys`/`--defaults`) использует тот же UI-независимый движок
  шагов/областей/валидации и `internal/cliui` (скрытый секрет, `TAB`),
  что TUI `/wizard`/`/config`; не-TTY без `--interactive` завершается
  понятной ошибкой без зависания (`REQ-CFG-017`).
- TUI: `/config [<area> [<param>] [<value>]]` — интерактивные настройки
  по областям (все секции: провайдеры/модели, права, redaction,
  тема/цвета, TUI, сессии, инструменты, расширения/лимиты, `keys` —
  мастер всех горячих клавиш с просмотром текущих привязок, созданием
  `keybindings.yaml` при первом вызове, `--defaults`, вводом
  символических имён или захватом комбинации): `/config`
  запрашивает область, `/config <area>` — пошаговый мастер в духе
  `/wizard` (`Enter` принимает значение по умолчанию/текущее, `TAB` —
  автодополнение и подсказки вариантов), `/config <area> <value>` и
  `/config <area> <param> <value>` — прямой ввод (эквивалент
  `we config set`), выбор из списков, подсказки из go doc, валидация,
  отмена без записи, сохранение/применение «на лету» (`SPEC-T` §5.3b);
  `/theme [name]`, `/reload`.
- Ручная правка файла равноправна: комментарии из go doc сохраняются;
  `make confdocs-check` проверяет дрейф.
- Тема: `theme` в файле конфигурации/`--theme`/`we config theme`; встроенные темы и
  пользовательские YAML-темы; Escape-цвета/атрибуты (SGR), fallback
  256/16/без цвета (`NO_COLOR`, `TERM=dumb`).

### 2.4b. Маскирование данных (D-25/ADR-0010)

- Файл конфигурации: `redaction.disable` (default `false` — маскирование
  включено), `redaction.entities`,
  `redaction.allowlist`, `redaction.tags`, `redaction.style`
  (`placeholder` default | `surrogate`), `redaction.markers.{enabled,prefix,close,escape}`
  (default `true`, `#hide[`, `]`, `\`).
- CLI: `we redaction status|preview|on|off` — статус, маскированный
  предпросмотр без отправки (provider-форма), включение/отключение;
  `we redaction markers [show|on|off|prefix X|close X|escape X]` и
  `we redaction style [placeholder|surrogate]`; `we config get/set/unset`
  для `redaction.markers.*`/`redaction.style`.
- TUI: `/redaction [status|preview TEXT|on|off|markers ...|style ...]` и
  `/preview-request`; маскирование действует для всех провайдеров/режимов,
  включая non-interactive/CI; `#[...]` при `prefix: "#["` — с
  предупреждением о Rust.

### 2.5. Совместимость флагов/расширений

Расширения могут регистрировать long-флаги через манифест/API
(`flags`); неизвестные short-флаги — ошибка. `--` завершает разбор.
Глобальные флаги (`--log-*`, `--version`, `--help`, `--agent-dir`) — до
команды; флаги команды — после команды; pass-through для `run`/`-p`
(`SPEC-C` §2).

## 3. TUI

Полный нормативный паритет — `SPEC-T-tui-pi-parity.md`: экран/зоны
(документ+док, заголовок, транскрипт, редактор, pending-зона, футер),
клавиши (`tui.*`, `app.*`), slash-команды, потоки (очереди
steering/follow-up, `@`/`!`/`!!`, сессии/дерево, модели/thinking,
настройки/доверие/MCP/расширения), визуальный язык, семантические
токены тем, возможности терминала (дифф/синхросцена, bracketed paste,
Kitty/modifyOtherKeys, мышь/выделение/OSC 8, OSC 133/7501), UI-API
расширений и приёмка `AC-TUI-01/02/03`. Детализация — `REQ-TUI-001..022`,
разбор принципов pi 1.10.0 — `doc/ai/research/0005.pi-tui-deep-analysis.md`.

## 4. Конфигурация и пути

- Пути: `~/.we/` — config.yaml, models.yaml, auth.yaml, permissions.yaml,
  mcp.yaml, trust.yaml, keybindings.yaml, extensions.yaml, themes/*.yaml,
  sessions/ (сессии `<id>.jsonl`), ext/, keys/, trusted-keys/, skills/,
  prompts/, agents/, lock/ (файлы блокировки записи файлов конфигурации,
  `REQ-CFG-018`); `<project>/.we/` — config.yaml, models.yaml,
  permissions.yaml, mcp.yaml, ext/, skills/, prompts/, lock/, а также
  `agents/` (после trust); XDG-состояние/кэш при наличии.
- Сессии по умолчанию — `~/.we/sessions/<id>.jsonl`; каталог
  переопределяется `WE_SESSION_DIR`/`--session-dir`/`session-dir`
  (`SPEC-B` §3).
- Формат: все файлы конфигурации по умолчанию YAML; JSON — второй вариант
  (`config.json`, `auth.json`, `permissions.json`, `mcp.json` и т.п.);
  legacy `.json` читается, новые файлы создаются в YAML (`D-26`,
  `REQ-CFG-008`).
- Формат/поля/приоритет/миграции — `SPEC-B` §2; `REQ-CFG-001..008`.
- Секреты: `~/.we/auth.yaml` (JSON `auth.json` — второй вариант)/хранилище
  0600 или env; в файле конфигурации — только
  ссылки/имена; вывод `auth print-*` — только по явному запросу.

## 5. API РАСШИРЕНИЙ (основной раздел)

### 5.1. Манифест (`manifest.yaml|json`)

Поля: `name`, `version` (SemVer), `api_version` (`"1"`), `runtime`
(`prompt|lua|go|python|mcp|skill`), `description` (`{ru,en}`), `entry`,
`permissions` (fs/net/exec/secrets/model/tools/limits), `provides`
(tools/commands/hooks/providers/renderers), `flags`, `dependencies`,
`config` (схема параметров), `ui` (опционально), `hash`/`signature` в
пакете. Схема/валидация — `we ext lint` (JSON-вывод ошибок).

### 5.2. Capability-API (единый для всех рантаймов)

Объект контекста/API (имена — стабильные, JSON-совместимые):

| Группа | Методы (минимум) |
|---|---|
| Инструменты | `registerTool({name, description, schema(JSON Schema), handler, permissions?, render?})` |
| Команды | `registerCommand(name, {description, args?, handler, completion?})`; `registerShortcut(key, {handler, description})`; `registerFlag(name, {type, description})` |
| События | `on(event, handler)`; список событий — §5.6 |
| Файл конфигурации | `config.get(key)`, `config.set(key,value)` (в рамках разрешённой схемы), `config.schema()` |
| Права/безопасность | `permissions` (read-only), `secrets.get(name)` (только разрешённые), `fs.read/write/list` (в пределах прав), `net.request` (домены прав), `exec.run` (командные права) |
| Модель/агент | `model.complete(messages, opts)` (в пределах права `model`), `agent.spawn(role, prompt, opts)` (если разрешено), `session.messages` (read-only) |
| UI/вывод | `ui.notify`, `ui.prompt` (только в TUI/CLI-совместимом виде), `registerMessageRenderer/EntryRenderer/ToolRenderer` (TUI), `log.*` |
| Сервис | `we exec/argv` (если разрешено), `storage.get/set` (per-extension), `events.emit` (внутренние) |

Ограничения: никаких прямых `os/exec`/`net`/`fs` вне API; вызовы
асинхронные; ошибки структурированные (`{code,message,details?}`); таймаут
и отмена через `ctx.signal`/`ctx.cancel()`; версия API — `api_version`.

### 5.3. Prompt-расширения (декларативные)

Манифест + `prompts/` (Markdown/JSON): системные инструкции/дополнения,
команды (`/name [args]`), шаблоны промптов, субагенты/роли, правила
инструментов/моделей (в пределах permissions). Без кода; исполняются
ядром; ИИ может сгенерировать за один промпт.

### 5.4. MCP

Файл конфигурации `mcp.yaml` (JSON `mcp.json` — второй вариант; global/project):
stdio (`command`,`args`,`env`,`cwd`)
и HTTP/SSE (`url`,`headers`, OAuth); `exposure`:
`direct|codemode|deferred`; инструменты `mcp__<server>__<tool>`;
`tool_search` для deferred; команды `we mcp ...`; OAuth login/logout;
ошибки подключения — в `we doctor`/`mcp list`, без секретов.

### 5.5. Skills и шаблоны промптов

- Skill: каталог/файл `SKILL.md` с frontmatter (`name`, `description`,
  `version`?), Markdown-инструкции/ресурсы; обнаружение в
  `~/.we/skills`, `.we/skills`, пакетах; `/skill:<name>` (настройка
  `enableSkillCommands`); валидация/шаринг.
- Prompt templates: Markdown-файлы (`~/.we/prompts`, `.we/prompts`,
  пакеты) с аргументами; доступны как `/name`; `/reload`.

### 5.6. События (хуки)

Жизненный цикл: `project_trust`, `resources_discover`, `session_start`,
`session_info_changed`, `session_before_switch`, `session_before_fork`,
`session_before_compact`, `session_compact`, `session_compact_failed`,
`session_before_tree`, `session_tree`, `session_shutdown`.
Агент/сообщения/инструменты: `before_agent_start`, `agent_start`,
`agent_end`, `turn_start`, `turn_end`, `message_start`, `message_update`,
`message_end`, `tool_execution_start`, `tool_execution_update`,
`tool_execution_end`, `tool_call`, `tool_result`, `user_bash`, `input`,
`context`, `context_with_system`, `before_provider_request`,
`after_provider_response`, `provider_stream_event`, `model_select`,
`thinking_level_select`. Обработчики получают `event` и `ctx`; могут
изменять/дополнять контекст/результат в пределах контракта; ошибки не
роняют ядро (лог + событие).

### 5.7. Команды управления расширениями

`we ext new <name> [--runtime prompt|lua|go|python|mcp|skill]` — шаблон;
`we ext lint <path>` — валидация манифеста/прав/схем (JSON-диагностика);
`we ext test <path>` — запуск тестов/смоук-вызовов в изоляции;
`we ext pack <path>` — `.we-pack` + хэш/подпись + манифест;
`we ext install <pack|dir> [--scope user|project]` — проверка прав,
подтверждение, установка; `we ext list/enable/disable/uninstall`;
`disable/enable` хранят флаг по имени в `~/.we/extensions.yaml` (JSON
второй, 0600, по умолчанию enabled); `uninstall <name> --yes` удаляет только
каталог под `~/.we/ext` после проверки манифеста (symlink/чужое имя
отклоняются); `we ext export/import` — обмен.

### 5.8. Пакет и обмен

`.we-pack` (tar.gz/zip) с манифестом, файлами, `MANIFEST.sha256`
(review-hash = SHA-256 от него), опциональной detached Ed25519-подписью
`MANIFEST.sig` и доверенными ключами в `~/.we/trusted-keys/` (`D-48`);
установка печатает review-hash/подпись/permissions, требует `--yes` без
доверенного ключа и не исполняет код; `api_version` проверяется; секреты
запрещены в пакете; каталог/индекс/репозиторий — локальный индекс в 0.0.1
(`D-48`), хостинг позже; экспорт = тот же формат.

### 5.9. Контракты рантаймов

- **Lua** (`gopher-lua`): скрипт получает `we` (`we.log`,
  `we.permission(name)` по манифесту, `we.json`), глобальные `json.encode/
  decode`, `log`/`print` (в буфер без stdout), `ctx`; окружение
  deny-by-default: открыты только base/table/string/math/coroutine,
  `os/io/package/dofile/loadfile/require` отсутствуют; таймаут вызова,
  лимиты размера скрипта/результата/логов; `Register/Invoke/Event/
  Shutdown/Reload`; ошибки Lua возвращаются структурированно; hot reload
  по `/reload`.
- **Go**: расширение — отдельный исполняемый файл/модуль, запускаемый ядром как
  процесс; протокол JSON-RPC 2.0 поверх stdio: `initialize` (manifest/
  permissions), `register` (tools/commands/hooks), `invoke`, `event`,
  `shutdown`; SDK-шаблон/пример; без CGO-плагинов.
- **Python**: скрипт/пакет запускается системным `python3` как процесс
  (без обязательного venv); тот же JSON-RPC-контракт; при отсутствии
  python3 — явная ошибка «runtime unavailable» (ядро работает);
  `we ext lint` проверяет манифест/entry.
- **MCP/Skill/Prompt**: см. §5.3–5.5; общий capability-реестр.

### 5.10. Версионирование API

`api_version: "1"` — совместимые расширения; несовместимые изменения —
`api_version: "2"` и/или поле `min_we_version`; ядро отклоняет
неподдерживаемые версии с понятной диагностикой.

## 6. Провайдеры LLM

- Адаптеры MVP: OpenAI-совместимый (облако/локально: baseUrl, без
  токена/с apiKey, stream, tools, reasoning/thinking по capabilities),
  Anthropic (messages/tool use), Google Generative AI, Ollama.
  Встроенные провайдеры, URL и модели по умолчанию отсутствуют:
  `default-model`, `default-ref`, `providers` по умолчанию пусты
  (`REQ-CFG-015`); конкретный провайдер/модель задаются конфигурацией,
  флагами/env или мастером. Anthropic-адаптер при необходимости передаёт
  заголовок сессии `x-opencode-session` для совместимых шлюзов; ключ
  берётся из `api-key-env`/`auth.yaml` (по умолчанию `ANTHROPIC_API_KEY`).
- Thinking: суффикс `provider/model[:level]` или `--thinking`/`/thinking`
  (`off|minimal|low|medium|high|xhigh|max`) маппится адаптерами:
  Anthropic `thinking.budget_tokens` (1024..32768, кламп по max_tokens−1024),
  OpenAI `reasoning_effort`, Google `thinkingConfig.thinkingBudget`, Ollama
  `think`; `off` — поля не отправляются (`D-39`, `REQ-LLM-001`). Для явно
  настроенной модели с `thinking: false` запрошенный уровень (флаг,
  суффикс, `/thinking`, RPC) клампится к `off` и payload не отправляется;
  `thinking: true` разрешает payload; модели без явных метаданных
  сохраняют переданный уровень.
- Стоимость/энергия модели (необязательно): `input-cost`, `output-cost`,
  `cache-read-cost`, `cache-write-cost` (цена/1M токенов), `currency`,
  `power-watts`, `energy-price-kwh`, `energy-j-per-token`; задаются
  флагами `we config model add|edit`, `we config wizard` и опциональным
  шагом TUI `/wizard`; просмотр/установка/очистка — `we models energy` и
  TUI `/energy`; калибровка `we models calibrate`/`/energy calibrate`
  (`REQ-CFG-013/014`); учитываются в `usage`/футере (`REQ-LLM-012/014`,
  `REQ-CFG-011`); при отсутствии тарифа поле `cost:` в футере не
  выводится, в JSON/RPC `cost_known=false`.
- Идентификатор модели: `provider/model[:thinking]`; список/фильтр через
  `we models [search]`/`--list-models`; `--provider` ограничивает поиск.
- Аутентификация: env (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY` и др.),
  `~/.we/auth.*`/`we auth`, `--api-key` (не сохраняется); OAuth провайдеров LLM — после 0.0.1 (`D-51`), MCP OAuth — по `D-35` в 0.0.1; секреты не в логах.
- Параметры: `baseUrl`, `headers`, `apiKey`/`secretRef`, `contextWindow`,
  `maxOutputTokens`, `thinking`/`reasoning`, `toolCall`, `images`,
  `stream`, `timeout/retries` (`SPEC-E/F`).
- Изображения (`REQ-LLM-013`, `D-63`): `@image.png` в CLI/TUI
  прикрепляет image content block (base64, MIME по расширению, ≤5 MiB);
  Anthropic — `image.source` (`base64`), OpenAI — `image_url` с data URL,
  Google — `inlineData`, Ollama — `images`; при `model.input` без
  `image` вложение отклоняется понятной ошибкой.
- Ошибки: классификация (auth/rate-limit/network/context/overload/
  invalid-request/usage-limit), retry/backoff по настройкам, сообщения без
  секретов; transient retry — `llm.RetryClient` (до первой дельты),
  overflow-компакция и опциональное `auto-continue-at-usage-limit`
  ожидание сброса с повтором запроса и событием `retry` — в `core.Agent`
  (`REQ-LLM-010`).

## 7. Форматы вывода

- `text`: финальный текст ассистента в stdout; ошибки — stderr.
- `json` (JSONL): записи событий (header/session, message/turn,
  tool_call/result, usage, compaction, error, done) с `type`/`ts`/полями;
  стабильные имена/версия (`SPEC-B`/Q).
- `rpc` (JSONL): команды stdin + ответы/события stdout; корреляция `id`;
  `initialize`, `prompt`, `abort`, `shutdown` (минимальный набор MVP,
  расширение — OPEN); без смешивания логов в stdout.
- `--export`: HTML или JSONL-сессия (по расширению/флагу).

## 8. Требования к совместимости/проверке

- Эталонный список опций/команд — `doc/ai/research/0001` (pi 1.10.0);
  отличия — матрица `SPEC-C` §5; тесты парсера/справки/JSONL.
- `REQ-CLI-*`, `REQ-TUI-*`, `REQ-EXT-*`, `REQ-LLM-*` — в `SPEC.md`;
  приёмочные сценарии — `SPEC-Q`, тесты — `SPEC-G`.
