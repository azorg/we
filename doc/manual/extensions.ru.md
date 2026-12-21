# Руководство автора расширений

Это руководство описывает платформу расширений `we`: манифест, права,
API рантаймов, вызовы возможностей, события, флаги, команды, провайдеры,
рендереры, упаковку, подпись и диагностику. Платформа поддерживает
расширения `prompt`, `skill`, `lua`, `go`, `python` и `mcp`.

## Быстрый старт

```bash
we ext new --runtime lua mytool
we ext lint mytool
we ext test mytool
we ext invoke mytool mytool_echo '{"text":"hi"}'
we ext list
```

Расширения, созданные `we ext new`, по умолчанию находятся в
`~/.we/ext/<name>` и включены, если не отключены в `~/.we/extensions.yaml`.
Проектные расширения из `.we/ext/<name>` загружаются только после
`we config trust allow <path>`. Для переключения используйте
`we ext disable <name>` / `we ext enable <name>`, для удаления каталога —
`we ext uninstall <name> --yes`.

## Справочник манифеста

Каждый каталог расширения содержит `manifest.yaml` (или `manifest.json` как
второй формат). Манифест проверяется `we ext lint`.

| Поле | Обязательно | Описание |
|---|---|---|
| `name` | да | Идентификатор в нижнем регистре `[a-z0-9][a-z0-9._-]*` |
| `version` | да | SemVer 2.0.0 (`1.0.0`) |
| `api_version` | да | Должно быть `"1"` |
| `runtime` | да | `prompt`, `skill`, `lua`, `go`, `python` или `mcp` |
| `description` | да | Строка или отображение `{ru: ..., en: ...}` |
| `entry` | да | Файл входа относительно каталога расширения |
| `permissions` | нет | Явная карта возможностей (deny by default) |
| `provides` | нет | Объявленные tools, commands, hooks, providers и renderers |
| `flags` | нет | Длинные CLI-флаги, регистрируемые расширением |

Неизвестные или неверные значения сообщает `we ext lint`; `--json` печатает
машиночитаемую диагностику. Wildcard-значения `*` в правах `fs`, `net`,
`exec` и `secrets` отклоняются.

```yaml
name: mytool
version: 0.1.0
api_version: "1"
runtime: lua
description:
  en: Example tool
  ru: Пример инструмента
entry: main.lua
permissions:
  fs:
    read: [README.md]
    write: [out.txt]
  net: [api.example.com]
  model: true
  agent: [worker]
  storage: true
provides:
  tools: [mytool_echo]
  commands: [mytool_info]
  hooks: [agent_end]
  providers: []
  renderers: []
flags: ["--mytool-mode"]
```

## Права и песочница

Права по умолчанию запрещают всё: пустая карта `permissions` ничего не
даёт. Объявляйте только необходимое и держите список явным.

```yaml
permissions:
  fs:
    read: [README.md]
  net: []
  exec: []
  secrets: []
  model: false
  tools: []
  limits:
    timeout-seconds: 5
```

- Lua-расширения исполняются в процессе в pure-Go `gopher-lua` песочнице без
  `os`, `io` и `require`; таймауты отменяют долгие вызовы.
- Go- и Python-расширения — JSON-RPC 2.0 stdio-процессы внутри Linux
  bubblewrap с read-only root, приватными `/tmp` и `/proc`, очищенным
  окружением и маскированием credential/agent-store; сеть отключена, если
  не объявлен `permissions.net`.
- Без bubblewrap процессные рантаймы завершаются явной ошибкой
  `runtime unavailable`; небезопасного fallback нет.
- Расширения не расширяют права родительского агента и не могут писать
  конфигурацию агента, trust- или approval-хранилища. Хранилище расширения
  находится в `~/.we/ext-state/<name>.json` с режимом `0600` и доступно
  только через возможности `storage.get`/`storage.set`.

## API рантаймов

### Capability API

Все вызовы возможностей проверяются по `manifest.permissions` до запуска
обработчика хоста; отсутствие прав или обработчиков завершается отказом с
структурированной ошибкой. Обработчики хоста проверяют схему конфигурации и
правила offline/proxy/redaction, а ошибки и таймауты не роняют ядро.

| Группа | Методы | Право |
|---|---|---|
| Конфигурация | `config.get(key)`, `config.set(key, value)`, `config.schema()` | листья ветки `config` по схеме; секретные значения маскируются |
| Сеть | `net.request(url)` или `net.request({method, url, body, headers})` | шаблоны доменов `permissions.net`; учет offline/proxy/redaction |
| Модель | `model.complete(messages, opts)` | `permissions.model`; resolves configured or extension providers |
| Агент | `agent.spawn(role, prompt, opts)` | имена ролей `permissions.agent`; использует субагентский runner и роли |
| Сессия | `session.messages()` | копия сообщений текущей сессии только для чтения |
| Хранилище | `storage.get(key)`, `storage.set(key, value)` | файл расширения `~/.we/ext-state/<name>.json`, режим `0600` |
| События | `events.emit(name, payload)`, `on(event, handler)` | внутренние события доставляются подписчикам хуков |
| Файлы | `we.fs.read(path)`, `we.fs.write(path, content)`, `we.fs.list(path)` | пути чтения/записи `permissions.fs` внутри workspace |
| Команды | `we.exec.run(command, args)` | команды `permissions.exec` |
| Секреты | `we.secrets.get(name)` | имена окружения `permissions.secrets` |
| Интроспекция | `we.permission(name)`, `we.log(...)`, `json.encode/decode` | песочница логов и JSON-помощники |
| UI | `we.ui.notify`, `setStatus`, `setWidget`, `setHeader`, `setFooter`, `setWorkingMessage`, `setWorkingIndicator`, `setHiddenThinkingLabel`, `select`, `confirm`, `input`, `editor` | необязательный TUI UI-мост; диалоги требуют raw-режим TUI |

Lua-расширения получают эти помощники в `we` и глобальные функции
регистрации, описанные ниже. Go- и Python-расширения вызывают те же
операции как JSON-RPC запросы к хосту (`config.get`, `config.set`,
`config.schema`, `net.request`, `model.complete`, `agent.spawn`,
`session.messages`, `storage.get`, `storage.set`, `events.emit`,
`permission`) и UI-запросы (`ui.notify`, `ui.status`, `ui.widget`,
`ui.header`, `ui.footer`, `ui.workingMessage`, `ui.workingIndicator`,
`ui.hiddenThinkingLabel`, `ui.select`, `ui.confirm`, `ui.input`,
`ui.editor`); мост `UIHost` хоста передаёт их в активный TUI. Ошибочные
вызовы UI или возможностей возвращают структурированные ошибки JSON-RPC
без утечки секретов.

### Lua API

Файл входа Lua-расширения определяет глобальные функции жизненного цикла.
`register()` возвращает определения инструментов; `invoke(name, args)`
выполняет инструмент, команду, флаг или рендерер; `event(name, payload)`
получает события жизненного цикла; `shutdown()` освобождает ресурсы.

```lua
function register()
  return {
    tools = {{
      name = "mytool_echo",
      description = "Echo text",
      schema = {type = "object", properties = {text = {type = "string"}}},
    }},
    commands = {},
    hooks = {},
  }
end

function invoke(name, args)
  we.log("invoke " .. tostring(name))
  return {tool = name, text = args.text or ""}
end

function event(name, payload)
  we.log("event: " .. tostring(name))
end

function shutdown()
  we.log("shutdown")
end
```

Глобальные функции регистрации: `registerTool`, `registerCommand`,
`registerShortcut`, `registerFlag`, `registerProvider`,
`registerMessageRenderer`, `registerEntryRenderer`, `registerToolRenderer`,
`registerRenderer` и `on(event, handler)`. Пример:

```lua
registerCommand("hello", {description = "say hello", handler = function(args)
  return "hello:" .. tostring((args.args or {})[1] or "")
end})
registerFlag("--demo-flag", {type = "string", description = "demo", handler = function(args)
  return {flag = args.name, value = args.value}
end})
registerMessageRenderer("notice", {description = "notice", handler = function(args)
  return "notice:" .. tostring(args.input)
end})
registerProvider({name = "local-ext", api = "openai-completions",
  ["base-url"] = "http://127.0.0.1:8080/v1", models = {"m1"}})
```

Дублирующиеся имена инструментов, конфликты со встроенными или MCP
инструментами, дубли флагов и рендереров пропускаются с предупреждениями.
Доступны помощники `json.encode`/`json.decode`, `we.log`,
`we.permission(name)` и песочница стандартных библиотек
string/table/math/coroutine.

### Протокол Go/Python JSON-RPC

Процессные расширения говорят построчным JSON-RPC 2.0 через stdin/stdout.
Каждый запрос содержит `jsonrpc`, `id`, `method` и `params`; каждый ответ —
`jsonrpc`, `id` и либо `result`, либо `error`. Stderr отбрасывается из
протокола и не должен содержать секретов.

| Метод | Параметры | Результат |
|---|---|---|
| `initialize` | `{manifest, permissions}` | `{name, protocol}` |
| `register` | `{}` | `{tools, commands, hooks, flags, providers, renderers}` |
| `invoke` | `{name, arguments}` | JSON-значение инструмента |
| `event` | `{event, payload}` | `{}` (уведомление) |
| `shutdown` | `{}` | `{}` |

Результат `register` может опускать поля; записи `provides` манифеста
объединяются с объявлениями рантайма (при совпадении имён побеждает
рантайм). Процессные расширения могут отправлять хосту серверные
запросы/уведомления во время обработки `invoke` или `event`, например:

```json
{"jsonrpc":"2.0","method":"ui.notify","params":{"text":"working"}}
{"jsonrpc":"2.0","id":900,"method":"config.get","params":{"key":"theme"}}
{"jsonrpc":"2.0","id":901,"method":"storage.set","params":{"key":"k","value":1}}
```

Go-расширения должны предоставлять собранный исполняемый entry (например
`main`, собранный из `main.go`); Python-расширения используют системный
`python3` и entry-скрипт. `we ext test` собирает исходный код Go entry во
временный исполняемый файл, затем выполняет sandboxed smoke-проверки
`initialize` и `register`. Для структурированной диагностики используйте
`we ext lint --json`.

### События и хуки

Расширения объявляют имена хуков в `register()` (массив `hooks` для Lua
или `provides.hooks` манифеста). Поддерживаемые события:

- Жизненный цикл: `project_trust`, `resources_discover`, `session_start`,
  `session_info_changed`, `session_before_switch`, `session_before_fork`,
  `session_before_compact`, `session_compact`, `session_compact_failed`,
  `session_before_tree`, `session_tree`, `session_shutdown`.
- Агент, сообщения и инструменты: `input`, `before_agent_start`,
  `agent_start`, `agent_end`, `turn_start`, `turn_end`, `message_start`,
  `message_update`, `message_end`, `tool_call`, `tool_result`,
  `tool_execution_start`, `tool_execution_update`, `tool_execution_end`,
  `user_bash`, `context`, `context_with_system`,
  `before_provider_request`, `after_provider_response`,
  `provider_stream_event`, `model_select`, `thinking_level_select`, `flag`.

Обработчики получают `event` и `payload`; полезная нагрузка содержит только
идентификаторы, счётчики и несекретные поля. События `before_*`
отправляются перед соответствующей операцией с контрактом полезной
нагрузки. Ошибки обработчиков изолированы и не роняют ядро;
`events.emit(name, payload)` ставится в очередь и доставляется после
возврата текущего вызова рантайма, чтобы обработчики не могли
заблокировать рантайм. Lua получает события через `event(name, payload)` и
`on(event, handler)`; Go/Python-расширения — JSON-RPC уведомлением `event`
с `{event, payload}`.

### Флаги и команды расширений

Поля `flags` манифеста и записи `registerFlag` рантайма — длинные
CLI-флаги (`--name` или `--name=value`), доступные в `we run` и `we tui`.
Они извлекаются до разбора встроенных флагов; конфликты со встроенными
флагами завершаются явной ошибкой с подсказкой. Каждое вхождение передаётся
владельцу как `invoke("flag:<name>", {name, value})` (или событием `"flag"`
с `{name, value}`, если расширение объявляет хук `flag`).
`we run --help`/`we tui --help` перечисляют флаги из манифестов.

Команды, зарегистрированные расширениями (`registerCommand` или команды
`register()`), доступны как `/name args` в TUI и как `we run /name args` в
CLI. Вызов команды отправляет `invoke` с `name = "command:<name>"` и
`arguments = {"args": [...]}`; вывод печатается или передаётся как JSONL в
`--mode json`. Команды работают без настройки модели.

### Провайдеры и рендереры (`provides`)

`provides` и регистрация рантайма поддерживают `tools`, `commands`,
`hooks`, `providers` и `renderers`. Декларативные провайдеры проверяются и
добавляются в разрешение конфигурации для `we run`/`we tui` (провайдеры из
файла конфигурации имеют приоритет; дубли и неизвестные ключи дают
предупреждения и пропускаются):

```yaml
provides:
  providers:
    - name: local-ext
      api: anthropic-messages
      base-url: http://127.0.0.1:8080
      api-key-env: LOCAL_EXT_KEY
      models:
        m1:
          context-window: 64000
          max-tokens: 1024
```

Рендереры регистрируются в TUI `UIHost` по виду (`message`, `entry`,
`tool`) с именем и колбэком (`registerMessageRenderer`,
`registerEntryRenderer`, `registerToolRenderer` или `provides.renderers`).
Колбэк вызывается как `invoke("renderer:<kind>:<name>", input)`, когда слой
рендеринга TUI запрашивает отрисовку; недопустимые виды и дубли
пропускаются с предупреждениями.

### Prompt- и skill-рантаймы

Prompt-расширения предоставляют `prompt.md` и необязательные шаблоны в
`prompts/*.md`; шаблоны поддерживают `$ARGUMENTS` и позиционные `$1`, `$2`
и появляются как команды `/prompt-name`. Skill-расширения предоставляют
`SKILL.md` с frontmatter `name` и `description` и непустым телом.
`we ext lint <skill-path>` проверяет отдельные скилы. При
`enable-skill-commands: true` (по умолчанию) валидные скилы регистрируются
как `/skill:<name>`; отключение оставляет скилы загруженными как ресурс без
регистрации команд. Проектные скилы/промпты требуют доверия проекту.

### MCP и шаблоны

MCP-серверы настраиваются через `we config mcp add` (stdio `--command/--arg`
или HTTP `--url`) или поставляются расширением `runtime: mcp`: включённое
расширение читает `entry` манифеста (`mcp.yaml`/`mcp.json` или иное имя,
например `servers.yaml`) как конфигурацию серверов. Серверы предоставляют
инструменты как `mcp__<server>__<tool>` (direct) или через `tool_search` для
exposure `deferred` и `codemode`; явный `mcp.yaml` переопределяет сервер
расширения, `--no-extensions` отключает серверы расширений. MCP OAuth использует `we config mcp login`/`logout`.
Шаблоны промптов, скилы и инструменты расширений используют общий путь
обнаружения `/reload` в `we run` и TUI.

## Упаковка, подпись и установка

`we ext pack <dir> [out.we-pack]` создаёт архив `.we-pack` с
`MANIFEST.sha256`. Добавьте `--sign` или `--sign-key <key>`, чтобы создать
detached Ed25519 `MANIFEST.sig`; `we ext keygen --out ./signer` генерирует
пару ключей (`signer.key` 0600, `signer.pub` 0644).

`we ext install <pack>` печатает манифест, `review-hash`, статус подписи и
объявленные права и требует `--yes` после ревью; установка никогда не
исполняет код расширения. Доверенные `.pub`-ключи кладите в
`~/.we/trusted-keys/` или передайте `--trusted-keys DIR`. Закрепить
проверенный пакет можно `--review-token sha256:<hash>`. Подменённые файлы
или неверная подпись отклоняются; недоверенная подпись требует явного
`--yes`. `we ext export` / `we ext import` — алиасы pack/install.

## Рецепты

- Prompt-расширение «одного промпта»: `we ext new --runtime prompt summarize`,
  отредактируйте `prompts/example.md` с `$ARGUMENTS`, выполните
  `we ext test summarize`, затем вызовите `/example` в TUI.
- Skill-расширение: `we ext new --runtime skill reviewer`, отредактируйте
  `SKILL.md`, выполните `we ext lint reviewer/SKILL.md` и используйте
  `/skill:reviewer`.
- Lua-инструмент: `we ext new --runtime lua echo`, отредактируйте `main.lua`,
  выполните `we ext test echo`, затем `we run --auto "call echo_echo"`.
- Go-инструмент: `we ext new --runtime go gtool`, отредактируйте `main.go`,
  соберите `go build -o main main.go`, выполните `we ext test gtool`; `we run`
  зарегистрирует инструмент из `register`.
- Python-инструмент: `we ext new --runtime python pytool`, отредактируйте
  `main.py`, выполните `we ext test pytool` (нужны bubblewrap и `python3`).
- Lua-команда и флаг: добавьте `registerCommand("hello", ...)` и
  `registerFlag("--demo-flag", ...)`, затем выполните `we run /hello world`
  или `we run --demo-flag=value "prompt"`.
- Провайдер расширения: объявите `provides.providers` в `manifest.yaml`,
  затем выполните `we run --provider local-ext --model m1 "hello"`.
- MCP-сервер: настройте
  `we config mcp add docs --url https://example.invalid/mcp --exposure deferred`,
  затем `we config mcp probe docs` и используйте `tool_search`.
- Firefox MCP (внешний сервер): установите `we-mcp-firefox` в `PATH`,
  выполните `we ext pack extensions/firefox`, затем
  `we ext install firefox-0.1.0.we-pack --yes` (или
  `we config mcp add firefox --command we-mcp-firefox`); изменение и
  пересборка исполняемого файла `we` не требуются. Альтернатива — сторонний
  сервер, например `npx -y @playwright/mcp --browser firefox`, в
  `servers.yaml`/`mcp.yaml`. Запрос с
  `mcp__firefox__browser_navigate`/`browser_snapshot`.

## Диагностика и устранение проблем

- `we ext lint <path> --json` сообщает диагностику полей и ошибки entry.
- `we ext test <path>` выполняет lint и runtime smoke (Lua, Go, Python).
- `we ext list --json` показывает обнаружение, валидность и пути установки.
- `we doctor` сообщает состояние конфигурации, провайдеров, trust и sandbox.
- `we audit list` показывает нормализованные решения инструментов и
  субагентов без сырых аргументов и секретов.
- Нет bubblewrap: установите `bwrap` или задайте `WE_BWRAP`; процессные
  расширения иначе недоступны.
- Проектное расширение пропущено: выполните `we config trust allow <workspace>` или
  передайте `--approve` на один запуск.
- Дублирующийся инструмент пропущен: переименуйте инструмент или отключите
  конфликтующее расширение; предупреждение называет обе стороны.
- Флаг расширения отклонён: переименуйте его, чтобы не конфликтовать со
  встроенным флагом, или проверьте флаги манифестов в `we run --help`.
