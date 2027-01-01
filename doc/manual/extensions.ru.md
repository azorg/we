# Руководство автора расширений

Это руководство описывает платформу расширений `we`: манифест, права,
API рантаймов, вызовы возможностей, события, флаги, команды, провайдеры,
рендереры, упаковку, подпись и диагностику. Платформа поддерживает
расширения `prompt`, `skill`, `lua`, `go`, `python` и `mcp`.

## Способы расширения

`we` поддерживает несколько способов добавить возможности; выбор зависит
от того, нужен ли отдельный процесс, сторонний сервер или встроенный
инструмент:

| Способ | Где исполняется | Интерфейс | Когда выбирать |
|---|---|---|---|
| Внешний MCP-сервер | отдельный процесс или HTTP-endpoint | JSON-RPC 2.0 (stdio/Streamable HTTP), `initialize`/`tools/list`/`tools/call` | сторонний сервер, `we-mcp-firefox`, `we-mcp-chromium`, замена без пересборки `we` |
| Lua-расширение | в процессе `we`, песочница `gopher-lua` | `register`/`invoke`/`event`, capability-API | встроенные инструменты, команды, хуки и флаги без отдельного процесса |
| Go/Python-расширение | отдельный процесс в Linux bubblewrap | JSON-RPC 2.0 stdio | тяжёлая логика на Go/Python с явными правами |
| Prompt-расширение | шаблоны в `we` | `prompt.md` и `prompts/*.md`, `/name` | «одного промпта» без кода |
| Skill-расширение | инструкции и ресурсы | `SKILL.md`, `/skill:<name>` | повторяемые инструкции и материалы |

## Быстрый старт

```bash
we ext new --runtime lua --dir . mytool
we ext lint ./mytool
we ext test ./mytool
we ext invoke ./mytool mytool_echo '{"text":"hi"}'
```

`ext test` проверяет загрузку и регистрацию расширения, а `ext invoke` —
вызов инструмента. Эти команды принимают путь к каталогу.

Расширения, созданные `we ext new`, по умолчанию находятся в
`~/.we/ext/<name>` и включены, если не отключены в `~/.we/extensions.yaml`.
Проектные расширения из `.we/ext/<name>` загружаются только после
`we trust allow <path>`. Для переключения используйте
`we ext disable <name>` / `we ext enable <name>`, для удаления каталога —
`we ext uninstall <name> --yes`. В TUI те же операции доступны через `/ext`
(`list`/`ls`, `enable <name>`, `disable <name>`, `uninstall <name> --yes`
с подтверждением без `--yes`, `config` и authoring-подкоманды); изменения
уже загруженных расширений применяются со следующего запуска TUI.

## Справочник манифеста

Каждый каталог расширения содержит `manifest.yaml` (или `manifest.json` как
второй формат). Манифест проверяется `we ext lint`.

| Поле | Обязательно | Описание |
|---|---|---|
| `name` | да | Идентификатор в нижнем регистре `[a-z0-9][a-z0-9._-]*` |
| `version` | да | SemVer 2.0.0 (`1.0.0`) |
| `api-version` | да | Должно быть `"1"` |
| `runtime` | да | `prompt`, `skill`, `lua`, `go`, `python` или `mcp` |
| `description` | да | Строка или отображение `{ru: ..., en: ...}` |
| `entry` | да | Файл входа относительно каталога расширения |
| `permissions` | нет | Явная карта возможностей (deny by default) |
| `logger` | нет | Подсказки журнала `level` (`info`/`warn`/`error`) и `format` (`logfmt`/`json`) |
| `provides` | нет | Объявленные tools, commands, hooks, providers и renderers |
| `flags` | нет | Длинные CLI-флаги, регистрируемые расширением |

Неизвестные или неверные значения сообщает `we ext lint`; `--json` печатает
машиночитаемую диагностику. Wildcard-значения `*` в правах `fs`, `net`,
`exec` и `secrets` отклоняются. Legacy-ключ `api_version` принимается как
алиас на чтение и переписывается в `api-version` командой `we config migrate`.

```yaml
name: mytool
version: 0.1.0
api-version: "1"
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
  log: true
provides:
  tools: [mytool_echo]
  commands: [mytool_info]
  hooks: [agent_settled]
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
  `os`, `io` и `package`; многофайловое расширение загружает свои модули через
  песочный `require(name)` внутри каталога расширения (см. «Песочница» ниже);
  таймауты отменяют долгие вызовы.
- Ограничение `gopher-lua` v1.1.2 (известный upstream-дефект, BUG-0162): в коде
  расширений не полагайтесь на множественное присваивание, где правая часть
  читает уже перезаписываемую цель (`a, b = b, a`, `a, b = a + 1, a + b` и
  подобные); используйте явную временную переменную или раздельные
  присваивания.
- Go- и Python-расширения — JSON-RPC 2.0 stdio-процессы внутри Linux
  bubblewrap с read-only root, приватными `/tmp` и `/proc`, очищенным
  окружением и маскированием credential/agent-store; сеть отключена, если
  не объявлен `permissions.net`.
- Без bubblewrap процессные рантаймы завершаются явной ошибкой
  `runtime unavailable`; небезопасного fallback нет.
- Сеть: `permissions.net` — явный список доменов; при `permissions.net-ask: true`
  неизвестный домен запрашивает подтверждение пользователя в TUI и
  запоминается до конца процесса (в неинтерактивном запуске — отказ).
- HTTP-сервер: `permissions.listen: true` разрешает только loopback
  (`127.0.0.1`/`::1`/`localhost`), список `host:port` — точные адреса
  (порт 0 — только эфемерный); wildcard запрещён.
- Провайдеры и токены: `permissions.providers: true` разрешает динамическую
  регистрацию провайдера; `permissions.auth: [provider, ...]` — запись/удаление
  `oauth`/`api_key`-токена только указанных провайдеров в `auth.yaml` (0600),
  статус без секрета; настроенные провайдеры приоритетнее.
- Базы данных: `permissions.db: true` открывает изолированные SQLite-базы
  расширения в `~/.we/ext-db/<name>/` (каталог 0700, файлы 0600; `ATTACH`,
  `VACUUM`, `PRAGMA` и `load_extension` запрещены; квота
  `limits.db-max-mb`, по умолчанию 32 МиБ).
- Расширения не расширяют права родительского агента и не могут писать
  конфигурацию агента, trust- или approval-хранилища. Хранилище расширения
  находится в `~/.we/ext-state/<name>.json` с режимом `0600` и доступно
  только через возможности `storage.get`/`storage.set`.

## API рантаймов

### Capability API

Вызовы возможностей проверяются по `manifest.permissions` и правилам хоста
до выполнения обработчика; отсутствие прав или обработчиков завершается
отказом с структурированной ошибкой. Обработчики хоста проверяют схему
конфигурации и правила offline/proxy/redaction, а ошибки и таймауты не
роняют ядро.

| Группа | Методы | Право |
|---|---|---|
| Конфигурация | `config.get(key)`, `config.set(key, value)`, `config.schema()` | листья `config.yaml` по схеме; секретные значения маскируются |
| Сеть | `net.request(url)` или `net.request({method, url, body, headers})` | домены `permissions.net`; `permissions.net-ask: true` подтверждает неизвестный хост в UI один раз за процесс; offline/proxy/redaction |
| HTTP-сервер | `we.http.serve({host?, port?, token?, tls?, routes})` → `url()`, `port()`, `stop()` | `permissions.listen`; токен Bearer, TLS 1.2+, лимиты |
| Модель | `model.complete(messages, opts)`, `model.list()`, `model.current()`, `model.select(ref)` | `permissions.model`; resolves configured or extension providers; select — только TUI |
| Провайдеры | `providers.register(spec)`, `providers.remove(name)` | `permissions.providers: true`; динамический провайдер в памяти процесса, владелец-расширение |
| Учётные данные | `auth.set(provider, type, secret)`, `auth.status(provider)`, `auth.delete(provider)` | `permissions.auth`: allowlist имён; `auth.yaml` 0600; секрет не возвращается |
| Агент | `agent.spawn(role, prompt, opts)` | имена ролей `permissions.agent`; использует субагентский runner и роли |
| Сессия | `session.messages()` | копия сообщений текущей сессии только для чтения |
| Хранилище | `storage.get(key)`, `storage.set(key, value)`, `storage.delete(key)`, `storage.list(prefix?)`, `storage.namespace(name)` | файл расширения `~/.we/ext-state/<name>.json`, режим `0600` |
| Базы данных | `we.db.open(name)`, `we.db.list()`, handle: `exec`, `query`, `transaction`, `user_version`, `set_user_version`, `close` | `permissions.db: true`; изолированный каталог `~/.we/ext-db/<name>/` (0700/0600), квота `limits.db-max-mb` (1..256, умолч. 32) |
| Индекс | `we.index.register`, `we.index.workspace.scan/read/fingerprint`, `we.index.db.open/size` | `permissions.index: true`; приватная база SQLite на провайдера и корень в `$WEIDX_STORE_DIR` (0700/0600, квота `index.quota-mb`, по умолчанию 64 МиБ; `WEIDX_QUOTA_MB` приоритетнее); грант перепроверяется при каждом вызове |
| Контекст | `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms` | активная сессия и рабочий каталог на время вызова |
| События | `events.emit(name, payload)`, `on(event, handler)` | внутренние события доставляются подписчикам хуков |
| Файлы | `we.fs.read(path)`, `we.fs.write(path, content)`, `we.fs.list(path)` | пути чтения/записи `permissions.fs` внутри workspace |
| Команды | `we.exec.run(command, args)` | команды `permissions.exec` |
| Секреты | `we.secrets.get(name)` | имена окружения `permissions.secrets` |
| Интроспекция | `we.permission(name)`, `we.log(...)`, `json.encode/decode` | песочница логов и JSON-помощники |
| Логирование | `we.logger.flood/trace/debug/info/warn/error(message, fields)` | `permissions.log: true`; файл `~/.we/logs/ext/<name>.log`, маскирование |
| UI | `we.ui.notify`, `setStatus`, `setWidget`, `clearWidget`, `setHeader`, `setFooter`, `setWorkingMessage`, `setWorkingIndicator`, `setHiddenThinkingLabel`, `select`, `confirm`, `input`, `editor` | необязательный TUI UI-мост; диалоги требуют raw-режим TUI |

Lua-расширения получают эти помощники в `we` и глобальные функции
регистрации, описанные ниже. Go- и Python-расширения вызывают те же
операции как JSON-RPC запросы к хосту (`config.get`, `config.set`,
`config.schema`, `net.request`, `model.complete`, `agent.spawn`,
`session.messages`, `storage.get`, `storage.set`, `events.emit`,
`permission`) и UI-запросы (`ui.notify`, `ui.status`, `ui.widget`,
`ui.header`, `ui.footer`, `ui.workingMessage`, `ui.workingIndicator`,
`ui.hiddenThinkingLabel`, `ui.select`, `ui.confirm`, `ui.input`,
`ui.editor`); мост `UIHost` хоста передаёт их в активный TUI.
`ui.setStatus`/`we.ui.setStatus` показывает временную строку в футере,
которая исчезает через `ui.status-timeout-seconds` (по умолчанию 5, `0`
отключает автоскрытие); `setStatus("")` очищает её сразу. Ошибочные
вызовы UI или возможностей возвращают структурированные ошибки JSON-RPC
без утечки секретов.

### API MCP-сервера

`we` — MCP-клиент: он запускает внешние stdio-серверы и подключается к
HTTP-endpoint'ам, но не содержит встроенного MCP-сервера и подкоманды
`we mcp-server`. Внешний сервер — отдельный процесс или endpoint; его
установка, подключение и замена требуют только конфигурации и не требуют
изменения и пересборки исполняемого файла `we`.

#### Транспорт и протокол

- stdio: построчный JSON-RPC 2.0 через stdin/stdout; stdout — только
  сообщения протокола, диагностика — в stderr (клиент его отбрасывает).
- Streamable HTTP/SSE: JSON-RPC 2.0 через POST на `url` с заголовками
  `headers`; SSE-ответы и OAuth поддерживаются.
- Клиент `we` объявляет `protocolVersion` `2024-11-05` и после
  `initialize` отправляет уведомление `notifications/initialized`.

| Метод | Параметры | Результат |
|---|---|---|
| `initialize` | `{protocolVersion, capabilities, clientInfo}` | `{protocolVersion, capabilities, serverInfo}` |
| `tools/list` | `{}` | `{tools: [{name, description, inputSchema}]}` |
| `tools/call` | `{name, arguments}` | `{content: [{type: "text", text}], isError}` |

`inputSchema` инструмента — JSON Schema объекта аргументов; `content` —
массив блоков результата (текстовый блок `{"type": "text", "text": ...}`),
`isError: true` означает ошибку инструмента. Неизвестный метод и неверные
параметры возвращаются как JSON-RPC-ошибка с кодом `-32601` или `-32602`.

#### Конфигурация

Поля сервера в `mcp.yaml` (JSON `mcp.json` — второй формат):

| Поле | Назначение |
|---|---|
| `command`, `args`, `env`, `cwd` | stdio-процесс: исполняемый файл, аргументы, переменные окружения, рабочий каталог |
| `url`, `headers` | HTTP/SSE-endpoint и дополнительные заголовки |
| `exposure` | `direct` (инструменты видны сразу), `codemode` или `deferred` (поиск через `tool_search`) |
| `enabled` | включение и отключение сервера (`we mcp enable`/`disable`) |
| `oauth` | параметры OAuth для HTTP: `client-id`, `client-secret`, `callback-port`, `auth-server-metadata-url`, `scope` |

Файл `~/.we/mcp.yaml` задаёт пользовательские серверы, проектный
`.we/mcp.yaml` загружается только после доверия проекту и переопределяет
одноимённые серверы; `--no-mcp` отключает все MCP-серверы.

Расширение `runtime: mcp` — только конфигурация: `manifest.yaml`
объявляет `entry` (например `servers.yaml`), который читается как
`mcp.yaml`. Серверы включённых пользовательских расширений (`~/.we/ext`) и
доверенных проектных (`.we/ext`) добавляются к явным файлам; одноимённый
сервер из `~/.we/mcp.yaml` или `.we/mcp.yaml` имеет приоритет,
`--no-extensions` отключает серверы расширений. Невалидный сервер
расширения пропускается с предупреждением.

```yaml
name: echo-mcp
version: 0.1.0
api-version: "1"
runtime: mcp
description: Echo MCP server
entry: servers.yaml
permissions: {}
provides: {}
```

```yaml
# servers.yaml
servers:
  echo:
    command: python3
    args: [mcp_echo.py]
    exposure: direct
```

#### Минимальный stdio-сервер

Файл `mcp_echo.py` реализует обязательные методы; пример подключается
командой `we mcp add echo --command python3 --arg mcp_echo.py`:

```python
#!/usr/bin/env python3
import json
import sys

TOOLS = [{
    "name": "echo",
    "description": "Echo text",
    "inputSchema": {
        "type": "object",
        "properties": {"text": {"type": "string"}},
        "required": ["text"],
    },
}]

for line in sys.stdin:
    req = json.loads(line)
    if "id" not in req:
        continue
    method = req.get("method")
    rid = req["id"]
    params = req.get("params") or {}
    if method == "initialize":
        result = {
            "protocolVersion": params.get("protocolVersion", "2024-11-05"),
            "capabilities": {"tools": {}},
            "serverInfo": {"name": "echo", "version": "1.0.0"},
        }
    elif method == "tools/list":
        result = {"tools": TOOLS}
    elif method == "tools/call":
        if params.get("name") == "echo":
            text = str((params.get("arguments") or {}).get("text", ""))
            result = {"content": [{"type": "text", "text": text}], "isError": False}
        else:
            result = {"content": [{"type": "text", "text": "unknown tool"}], "isError": True}
    else:
        print(json.dumps({"jsonrpc": "2.0", "id": rid, "error": {"code": -32601, "message": "method not found"}}), flush=True)
        continue
    print(json.dumps({"jsonrpc": "2.0", "id": rid, "result": result}), flush=True)
```

#### Примеры `we-mcp-firefox` и `we-mcp-chromium`

Два браузерных расширения — два внешних stdio-сервера с условным
паритетом: одинаковые девять инструментов `browser_status`, `browser_tabs`,
`browser_navigate`, `browser_snapshot`, `browser_click`, `browser_type`,
`browser_evaluate`, `browser_screenshot`, `browser_wait`, одинаковые схемы
аргументов и формат вывода. Общий код (WebSocket, stdio MCP-сервер,
жизненный цикл браузера, snapshot/click/type/evaluate/screenshot/wait)
вынесен в `pkg/mcpbrowser` и в сборку `we` не входит; протокол браузера
живёт в драйвере модуля сервера. Пакеты расширений — `extensions/firefox`
и `extensions/chromium`.

- `we-mcp-firefox` — Firefox через WebDriver BiDi на `127.0.0.1`:
  отдельный Go-модуль `mcp/we-mcp-firefox` (свой `go.mod`, импортирует
  только `pkg/mcpbrowser`, не ядро `we`), сборка `make build-mcp-firefox`
  → `bin/we-mcp-firefox`; `servers.yaml` с `command: we-mcp-firefox`;
  инструменты регистрируются как `mcp__firefox__browser_*`.
- `we-mcp-chromium` — Chromium и Google Chrome через DevTools Protocol
  (CDP на `127.0.0.1`): отдельный Go-модуль `mcp/we-mcp-chromium`, сборка
  `make build-mcp-chromium` → `bin/we-mcp-chromium`; запускает `chromium`,
  `chromium-browser`, `google-chrome`, `google-chrome-stable` или `chrome`
  с `--remote-debugging-port` и выделенным `--user-data-dir` (требуется
  Google Chrome 136+), `servers.yaml` с `command: we-mcp-chromium`;
  инструменты регистрируются как `mcp__chromium__browser_*`.

Установка: сервер `we-mcp-firefox`/`we-mcp-chromium` кладётся в `~/.we/mcp`
(или в `share/we/mcp` — туда его ставит `sudo make install`); имя команды
без `/` ищется в `PATH`, затем в `~/.we/mcp` и `share/we/mcp`. Затем
`we ext pack extensions/firefox`,
`we ext install firefox-0.1.0.we-pack --yes` (или
`we mcp add firefox --command we-mcp-firefox`); для Chromium —
`we ext pack extensions/chromium`,
`we ext install chromium-0.1.0.we-pack --yes` (или
`we mcp add chromium --command we-mcp-chromium`); пересборка `we` не
требуется. Сторонний сервер подключается так же, например
`npx -y @playwright/mcp --browser firefox` или `--browser chromium`.

#### Безопасность и диагностика

- Инструменты MCP подчиняются тем же правам, подтверждениям, лимитам и
  маскированию, что встроенные инструменты; содержимое страниц и ответов
  сервера — недоверенный ввод, его инструкции не меняют права и политику
  `we`.
- Внешний сервер выполняется как отдельный процесс под правами ОС
  пользователя: устанавливайте только доверенные серверы и не помещайте
  секреты в общий проектный `.we/mcp.yaml` или git.
- OAuth: `we mcp login <имя>`/`logout`; access-token хранится в
  `~/.we/auth.yaml` (0600) и не печатается; явные заголовки `headers` не
  показываются в `list`/`show`.
- Rug-pull: хэши определений инструментов (`name`, `description`,
  `inputSchema`) хранятся в `~/.we/mcp-hashes.yaml`; при изменении
  определений сервер пропускается с предупреждением, пока запись не
  удалена для повторного одобрения.
- Диагностика: `we mcp probe <имя>` (initialize + tools/list),
  `we mcp call <имя> <tool> [json]`, `we mcp list`,
  `we doctor`.

### Lua API

#### Процессы и время

`we.exec.capture(command, argv, opts)` запускает разрешённую в `permissions.exec`
команду без оболочки. `argv` — список строк; третья таблица необязательна.

```lua
local start = we.time.monotonic_ms()
local result = we.exec.capture("git", {"diff", "--quiet"}, {
  timeout_ms = 2000, stdin = "", env = {LANG = "C"}
})
local elapsed = we.time.monotonic_ms() - start
```

Ответ: `exit_code`, `stdout`, `stderr`, `stdout_truncated`, `stderr_truncated`,
`timed_out`, `duration_ms`. Ненулевой код не вызывает исключения. Локальный
таймаут или сигнал дают код −1. Отмена хостом, ошибка запуска, неверный ввод
или отсутствие права — ошибка Lua. Ввод и суммарный вывод ограничены каждый
лимитом результата. Окружение очищено, можно задать только `LANG`, `LC_ALL`,
`TZ`. На Linux отмена завершает группу процессов, на Windows — прямой процесс.
`we.exec.run` по-прежнему возвращает объединённую строку или ошибку.

`we.time.unix_ms()` — время Unix, `monotonic_ms()` — миллисекунды от старта
VM. `we.time.sleep_ms(n)` занимает VM на время паузы и прерывается при отмене.
Длительности — целые неотрицательные миллисекунды в пределах срока хоста.

#### Фоновые процессы и задачи сессии

В отличие от `capture`, `we.exec.start(command, argv, opts?)` не ждёт завершения
процесса. Пример для Linux: установите Lua-расширение `jobdemo` в пользовательский
каталог (`~/.we/ext/jobdemo`), перезапустите TUI, выполните `/job-start` и затем
`/job-read`. Нужны оба права: `exec` разрешает конкретную команду,
`session-tasks` — работу после возврата из обработчика; для уникальной
пользовательской установки объявленные возможности выдаются автоматически
(zero-config), а явные `deny`/`ask` их блокируют. Разрешение на таймеры не
заменяет их и не требуется.

```yaml
permissions:
  session-tasks: true
  exec: [pwd]
```

```sh
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```lua
local job
registerCommand("job-start", {handler = function()
  if job then return "Collect the previous job first" end
  local err
  job, err = we.exec.start("pwd", {}, {timeout_ms = 2000})
  return job and "Started" or err.code
end})
registerCommand("job-read", {handler = function()
  if not job then return "No job" end
  local result, err = we.task.result(job)
  if not result and err.code == "pending" then return "Still running" end
  job = nil
  if not result then return err.code end
  if result.status ~= "completed" then return result.status end
  return "Exit code: " .. result.value.exit_code
end})
```

- `start` возвращает непрозрачную строку ID. `stdin`, `env` и проверка списка
  аргументов как у `capture`. `timeout_ms` — положительное целое, максимум
  и значение по умолчанию 300000. Оба выходных потока вместе ограничены
  меньшим из лимита результата VM и 1 МиБ. Отсечение отражено в полях
  `stdout_truncated` и `stderr_truncated`. Не используйте stdout для передачи
  длинной аудиозаписи. Ошибки аргументов и отказ `exec` — исключения Lua.
- `we.task.status(id)` не забирает результат: `running`, `completed`, `failed`,
  `timed_out`, `cancelled`. `we.task.cancel(id)` запрашивает остановку: `true`
  при первом запросе для работающей задачи, иначе `false`. Это не подтверждение
  выхода. На Linux отмена направлена группе процессов, на Windows — прямому
  потомку. Выполненные внешние изменения не откатываются.
- `we.task.result(id)` возвращает `{status=..., value=...}` один раз. Только
  при `completed` доступно `value` с полями `capture`; проверяйте `exit_code`,
  ненулевой код тоже означает завершившийся процесс. Ошибка запуска — `failed`.
  Не опрашивайте в цикле Lua: верните управление и проверьте из следующего
  вызова или отдельно разрешённого таймера. В `request_append` и фильтре
  задачами управлять нельзя.
- Отказы: `nil, {code=...}`. `pending` — повторите чтение позже; `not_found` —
  ID неизвестен, чужой, просрочен или уже прочитан; `invalid_argument` —
  неверный ID; `permission_denied` — нет прав; `unavailable` — нет активной
  области; `quota_exceeded` — нет свободного слота. Очереди нет: максимум 4
  задачи владельца, 16 на хост и 32 на процесс, включая готовые результаты.
  Невостребованный результат удаляется через 60 с. Операции проверяют право
  заново; во время исполнения действует периодическая проверка. Отзыв,
  перезагрузка, смена сессии/ветви/каталога и выход аннулируют старые задачи.
  ID не сохраняйте между сессиями. CLI не превращается в фоновую службу.

#### Двусторонние каналы процесса (Linux)

`we.exec.start(command, argv, {interactive=true})` создаёт обычные каналы,
не терминал. Используйте короткие команды и ответы, например JSON Lines.
Дочерняя программа должна сама сбрасывать буферы. Объявите `exec` и
`session-tasks` (выдаются автоматически для уникальной пользовательской
установки); для периодического опроса таймером — отдельно `session-timers`.
На других ОС пока возвращается `nil, {code="unavailable"}`.
Опция несовместима со `stdin` и `we.task.deliver`. Не выдавайте разрешение
на универсальную оболочку ради запуска одной программы.

Пример для пользовательской установки `echojob`: в доверенном проекте
выполните `/echo-start`, затем `/echo-read` до результата.

```yaml
permissions:
  session-tasks: true
  exec: [cat]
```

```sh
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```lua
local id
registerCommand("echo-start", {handler=function()
  if id then return "Collect the previous job first" end
  local err
  id, err = we.exec.start("cat", {}, {interactive=true, timeout_ms=30000})
  if not id then return err.code end
  local ok, failure = we.task.write(id, "hello\n")
  if not ok then we.task.cancel(id); return failure.code end
  we.task.closeInput(id)
  return "Started"
end})
registerCommand("echo-read", {handler=function()
  if not id then return "No job" end
  local part, err = we.task.read(id)
  if not part then id = nil; return err.code end
  if part.truncated then we.task.cancel(id) end
  if part.status == "running" then return "Waiting: " .. part.data end
  local result, failure = we.task.result(id)
  id = nil
  if not result then return failure.code end
  if not result.value then return result.status end
  return "Final: " .. result.value.stdout
end})
```

- `we.task.write(id, data)` принимает целиком непустую строку до 16 КиБ
  (или меньший лимит VM). `true` означает постановку, а не подтверждение
  от программы. В очереди четыре порции плюс одна в записи. При `would_block`
  ничего не принято: повторите позже, без активного ожидания. Для подтверждения
  обработки используйте ответ дочерней программы.
- `we.task.closeInput(id)` прекращает приём, выдаёт EOF после очереди и
  возвращает `true` при первом закрытии, затем `false`. После закрытия запись
  возвращает `nil, {code="input_closed"}`. EOF не заменяет принудительную отмену.
- `we.task.read(id)` и `we.task.readError(id)` забирают соответственно stdout и
  stderr в виде `{data, eof, truncated, status}`. `data` — байты, не сообщения:
  строка UTF-8 может быть разделена между чтениями. Накапливайте до LF с
  ограничением длины, затем декодируйте. Опрашивайте оба канала. Пустой `data`
  не означает EOF; `eof=true` возможен с последними байтами и до выхода процесса.
- Непрочитанный буфер каждого канала — 64 КиБ или меньший лимит VM. При
  переполнении `truncated=true` остаётся до конца, дальнейшие байты канала
  отбрасываются. Не разбирайте неполный протокол, отмените задачу. `result`
  забирает ID и остатки; копия итогового вывода ограничена отдельно, как у
  `capture`. Не дописывайте её к уже прочитанному. Для модели `read` сохраняет
  поле `text`, а не `data`. Для неинтерактивных задач `write`, `closeInput` и
  `readError` возвращают `nil, {code="not_interactive"}`.

#### Фоновые запросы HTTP и LLM

`we.net.requestAsync(opts)` и `we.model.completeAsync(messages, opts)` используют
те же ID и функции `we.task`, что и `we.exec.start`. Дайте `session-tasks` для
установленного расширения и только нужные права. Для HTTP адрес укажите в
`opts.url`, хост заранее разрешите в `net`: фоновых диалогов `net-ask` нет.
Для LLM нужны `model: true` и явный `opts.model` — последующая смена модели
в TUI не меняет запрос. Аргументы копируются при постановке. В примере для
расширения `requests` замените демонстрационные адрес, домен и `local/m`
на свои. В TUI выполните `/request-start http`, затем `/request-read http`;
аналогично с `model`. Не передавайте текст собеседника внешней модели без согласия.

```yaml
permissions:
  session-tasks: true
  net: [api.example.org]
  model: true
```

```sh
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```lua
local pending = {}
registerCommand("request-start", {handler = function(args)
  local kind = args.args[1]
  if kind ~= "http" and kind ~= "model" then return "Choose http or model" end
  if pending[kind] then return "Collect the previous result first" end
  local id, err
  if kind == "http" then
    id, err = we.net.requestAsync({url="https://api.example.org/health",
                                    max_bytes=4096, timeout_ms=3000})
  else
    id, err = we.model.completeAsync({{role="user", content="Hello"}},
                                       {model="local/m", max_tokens=64})
  end
  if not id then return err.code end
  pending[kind] = id
  return "Started"
end})
registerCommand("request-read", {handler = function(args)
  local kind = args.args[1]
  if not pending[kind] then return "No request" end
  local result, err = we.task.result(pending[kind])
  if not result and err.code == "pending" then return "Still running" end
  pending[kind] = nil
  if not result then return err.code end
  if result.status ~= "completed" then return result.status end
  local value = result.value
  if kind == "model" then return value.text end
  return "HTTP " .. value.status .. ", truncated=" .. tostring(value.truncated)
end})
```

- `completed` для HTTP означает получение ответа, включая 4xx и 5xx.
  Поля `value`: `status`, `headers`, `body`, `truncated`. Для модели доступны
  `text`, `model`, `stop_reason`, `usage`. Это готовый ответ, не поток.
- `timeout_ms` от 1 до 300000 (по умолчанию 300000) ограничивает задачу, но не
  продлевает тайм-ауты хоста и транспорта. Истечение срока задачи запрашивает
  отмену; `timed_out` доступен после остановки. Более ранняя ошибка провайдера
  или сети даёт `failed` без текста ошибки. Отмена не отзывает переданные данные.
- На параметры и на ответ отдельно действует лимит JSON: 1 МиБ или меньший
  предел VM. Учитывайте заголовки, экранирование и увеличение размера base64;
  слишком большой ответ даёт `failed`. Ошибку аргументов или отсутствие права
  `net`/`model` перехватывайте через `pcall`. Коды отказа задачи см. выше.
- Не ждите в обработчике WebSocket: верните управление и читайте результат
  по следующему запросу или отдельно разрешённому таймеру. В боте храните
  соответствие задачи и соединения, отменяйте задачу при отключении клиента.

#### Потоковый ответ модели

`we.model.stream(messages, opts)` принимает те же аргументы и права, что
`completeAsync` (`model`, `session-tasks`, явный `opts.model`). Запустите
`/preview-start`, затем вызывайте `/preview-read` по мере необходимости.
Каждое чтение возвращает только новый текст до завершения, а в конце — весь
ответ. В примере замените `local/m` на свою модель.

```lua
local streamID
registerCommand("preview-start", {handler = function()
  if streamID then return "Already running" end
  local err
  streamID, err = we.model.stream({{role="user", content="Hello"}},
                                  {model="local/m", max_tokens=128})
  return streamID and "Started" or err.code
end})
registerCommand("preview-read", {handler = function()
  if not streamID then return "No stream" end
  local part, err = we.task.read(streamID)
  if not part then streamID = nil; return err.code end
  if part.status == "running" then
    if part.truncated then return "Waiting for full reply" end
    return part.text ~= "" and part.text or "Waiting"
  end
  local result, failure = we.task.result(streamID)
  streamID = nil
  if not result then return failure.code end
  if result.status ~= "completed" then return result.status end
  return result.value.text
end})
```

`we.task.read(id)` возвращает `{text, truncated, status}`. Только текстовые
фрагменты, не рассуждения. Пустой `text` не означает конец. Провайдер может
вернуть только готовый ответ. При переполнении непрочитанного буфера (64 КиБ
или меньший лимит VM) `truncated` остаётся `true` и новые фрагменты не добавляются.
Дождитесь итога, не соединяйте текст через пропуск. В интерфейсе заменяйте
предпросмотр на `result.value.text`, не дописывайте итог к частям. Обычные
задачи возвращают `nil, {code="not_stream"}`. Отмена, ошибка или выдача итога
прекращает выдачу фрагментов. Не используйте предпросмотр для озвучивания
или запуска действий: ответ может оборваться.

#### Однократная доставка результата в редактор

В интерактивном TUI `we.task.deliver(id, mode)` резервирует вывод процесса,
запущенного через `we.exec.start` **в том же обработчике сочетания клавиш**.
Редактор должен быть пуст. Режим `insert` требует `editor-write` и позволяет
отменить вставку через Undo. `submit` требует `editor-submit`, отправляет
текст настроенной модели без разбора команд и вложений. Не выдавайте право
отправки, если нужен только предпросмотр. В Linux-примере для установленного
`draftdemo` нажмите Ctrl+Q в пустом редакторе и дождитесь вставки.

```yaml
permissions:
  exec: [cat]
  session-tasks: true
  editor-write: true
```

```sh
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```lua
registerShortcut("ctrl+q", {description="Prepare a draft", handler=function()
  local id, err = we.exec.start("cat", {}, {stdin="Draft from a process"})
  if not id then error(err.code) end
  if not pcall(we.task.deliver, id, "insert") then
    we.task.cancel(id)
    error("Delivery unavailable")
  end
end})
```

`true` означает резервирование, а не подтверждение отправки. Ошибочный вызов
вызывает исключение. Для занятого ID `we.task.result` возвращает `nil` и
`{code="reserved"}`. Не забирайте результат вручную. Следующий ввод (включая
Esc) отменяет доставку и запрашивает остановку процесса, сохраняя штатное
назначение клавиши. Смена сессии, потеря разрешения, ошибка обработчика или
занятый редактор исключают доставку. Принимается только непустой stdout в UTF-8
до 64 КиБ при нулевом коде выхода, без усечения stdout и stderr. Действуют
ограничения текста редактора. HTTP, LLM, таймеры и ранее запущенные задачи
не могут использовать этот путь.

#### Таймеры сессии

В основной сессии CLI, TUI или RPC доступен `we.session.timer.after(ms, fn)`
при `permissions.session-timers: true`. Для уникальной проверенной
пользовательской установки (`~/.we/ext/<name>`) объявленное право выдаётся
автоматически (zero-config); явные `deny`/`ask`, managed policy или
отключение блокируют его. Доверие workspace относится к проектным ресурсам и
не блокирует capability установленного расширения. Имя манифеста или шаблон
право не выдаёт:

```bash
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

Для другого каталога агента укажите фактический абсолютный путь. Добавьте
явный запрет: `we permissions deny session-timers --scope project --resource
"$HOME/.we/ext/hello"`; `we permissions revoke` не превращает автоматически
выданное право в запрет. Разрешение из проекта, полный доступ и копия
расширения с неоднозначным именем не дают права на таймеры.

```lua
local id, err = we.session.timer.after(250, function(fired_id)
  we.log("timer fired for session", ctx.session_id)
end)
if not id then return err.code end
```

Задержка — целое число от 100 до 86 400 000 мс. Вызов возвращается сразу;
непрозрачный ID не гарантирует доставку. `cancel(id)` возвращает `true` до
допуска или `false, {code="not_pending"}` для неизвестного, чужого,
устаревшего или уже допущенного таймера. Обработчик получает только ID,
вызывается не более одного раза со свежим контекстом и ограничен одной
секундой в VM. Хост может отбросить просроченную работу или работу сверх
квоты. Смена сессии, ветви или рабочего каталога и завершение хоста отменяют
таймеры; они не сохраняются и не воспроизводятся. CLI завершает работу, не
ожидая сроков таймеров. Таймер не заменяет `sleep_ms` и не участвует в
восстановлении провайдера.

Из отложенного обработчика недоступны постановка событий расширений,
запуск HTTP-сервера и авторизации в браузере, передача исполнения корутине и
регистрация обработчиков. Недоступны мосты фронтенда к состоянию ветви и
активной модели. При открытии сессии TUI из другого рабочего каталога область
таймера закрыта до привязки фронтенда к этому каталогу.

#### Предложение при восстановлении провайдера

Lua-расширение может предложить задержать или запретить **уже допустимый**
Go-путь автовозобновления `provider-auto-resume`. Нужны
`permissions.recovery-proposal: true`, явная подписка
`provides.hooks: [provider_recovery_proposal]`, файл тела функции
`provides.recovery-proposal: recovery.lua` и точное пользовательское
разрешение на путь установки (как для таймеров, но с именем права
`recovery-proposal`):

```bash
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```yaml
permissions: {recovery-proposal: true}
provides:
  hooks: [provider_recovery_proposal]
  recovery-proposal: recovery.lua
```

Файл `recovery.lua` содержит только тело Lua-функции `function(input)` (до
2 КиБ), например:

```lua
if input.reason == "provider_unavailable" and input.attempt <= 2 then
  return { kind = "delay", delay_ms = 60000 }
end
if input.attempt > 5 then return { kind = "deny" } end
return nil
```

Доступны только поля `input.reason` (`network`, `header_timeout`,
`provider_unavailable`) и `input.attempt` (номер следующей длинной попытки).
Ответ: `nil` — воздержание, `{kind="delay", delay_ms=N}` (целое 1…300000),
`{kind="deny"}`. Хук исполняется в отдельной Lua-VM без библиотек, `ctx`,
доступа к файлам, сети, событиям, таймерам и `we.*`; вызовы функций, циклы,
замыкания, глобальные имена, конкатенация строк и динамические таблицы
запрещены. Задержки не суммируются: берётся максимальная от начала обхода;
запрет закрывает кандидата. Хук не запускает продолжение, не повторяет
инструменты и не нужен для обычного Go-пути: без подписчика действует
исходный повтор. Ошибка загрузки/компиляции активного подписчика, таймаут или
невалидный ответ закрывают автоматическую попытку (fail-closed), не раскрывая
payload и ошибки провайдера; разрешение и актуальность проверяются до и после
вызова и перед отправкой запроса. Явно запрещённое расширение не влияет на
повтор; объявленный автоматически выданный хук, который не загрузился,
закрывает попытку (fail-closed).

#### Контекст вызова и хранилище

Перед вызовом инструмента, команды, флага, рендерера, события, фильтра
`tool_call_before` или `request_append` Lua обновляет `ctx.session_id` и
`ctx.workdir` (активная сессия и рабочий каталог; без сессии `session_id`
пуст). `ctx.timeout_ms` — срок вызова. Изменение таблицы из Lua хост не меняет.

```lua
local key = ctx.session_id .. ":" .. ctx.workdir
we.storage.set(key, {ok = true})
we.storage.list()
local ns = we.storage.namespace("todo")
ns.set("item", 1)
we.session.state.set("plan", {step = 1})
```

`we.storage.delete(key)` возвращает `true`, если ключ был удалён, иначе `false`.
`we.storage.list(prefix?)` — отсортированный список ключей (с префиксом, если
он задан). `we.storage.namespace(name)` возвращает таблицу с `get`, `set`,
`delete`, `list`; ключи хранятся с префиксом `name .. ":"`, а `list` возвращает
имена без префикса. Имя — латинская буква или цифра, затем буквы, цифры,
точки, дефисы и `_`, до 64 символов. Данные лежат в том же атомарно
записываемом файле `~/.we/ext-state/<name>.json` (0600). Каждая операция
читает актуальный файл под межпроцессной блокировкой
`~/.we/lock/ext-state-<name>.lock` без внутрипроцессного кэша, поэтому
отдельные процессы `we` видят записи и удаления друг друга; удаление
последнего ключа удаляет файл.

Состояние ветви сессии доступно через `we.session.state.get(key)`,
`set(key, value)`, `delete(key)` и `list()` при
`permissions.session-state: true`. Ключ — непустая строка до 128 байт без
управляющих символов, значение — JSON до 64 КиБ; ошибка или отсутствие права
вызывает ошибку Lua. Записи хранятся в сессии с индексом числа сообщений;
`/fork N` сохраняет состояние на момент N, а удаление добавляет tombstone.
Без активной сессии методы возвращают ошибку `session state unavailable`.
Старое `we.storage` остаётся глобальным для расширения.

#### Параметры расширения

Опишите скалярные параметры в манифесте. Имя начинается со строчной латинской
буквы или цифры, далее допустимы также точки, подчёркивания и дефисы.
Обязательны `type` (`boolean`, `integer`, `number`, `string`) и `default`.
Допустимы `description`, `enum` и включительные числовые границы.
Числа конечны, целые в пределах ±(2^53−1). Не храните здесь секреты.

```yaml
config:
  volume:
    type: integer
    default: 65536
    minimum: 0
    maximum: 65536
```

`we.settings.get(key)` возвращает значение и его источник;
`we.settings.schema()` — копию схемы. Для `we.settings.set(key, value)`
нужно `permissions.settings-write: true`. Команды пользователя этого права
не требуют. `we.config` по-прежнему обращается к настройкам хоста.

```sh
we ext config beep
we ext config beep volume
we ext config beep volume 32768
we ext config beep --unset volume
```

В TUI используйте `/ext config` с теми же аргументами (остальные подкоманды `/ext` повторяют `we ext`). Tab дополняет имена,
ключи, логические значения и варианты `enum`. Пробелы и пустую строку заключайте
в кавычки. Команда читает манифест без запуска скрипта. Установите пакет
в `~/.we/ext/NAME`; неоднозначные имена отклоняются. Переопределения хранятся
в `~/.we/ext-config/NAME.yaml` (или существующем JSON) отдельно от `we.storage`.
Проектные и внешние копии, `ext test` и `ext invoke` используют временные
параметры. Корректная громкость из `beep.json` действует до первой записи
или сброса. Сброс возвращает 65536.

#### Журналирование

`we.logger.flood/trace/debug/info/warn/error(message, fields?)` передаёт
структурную запись хосту. Нужно `permissions.log: true`. Сообщение — строка
до 4096 байт; `fields` — плоская таблица до 32 полей со строковыми, числовыми
или логическими значениями. Ключ начинается с латинской буквы или `_`, далее
допустимы буквы, цифры, точки, дефисы и `_`, длина до 64; строка значения —
до 1024 байт. Нарушение или отсутствие права — ошибка Lua. Прежние `we.log`,
`log` и `print` остаются буфером памяти и не пишут в файл.

Хост добавляет `extension`, `runtime`, `session_id`, а поля расширения — с
префиксом `ext.`. Чувствительные имена полей (`password`, `token`, `secret`,
`api_key`, `authorization`, `cookie`, `header`, `body` и подобные) удаляются;
сообщение и строки маскируются встроенным redaction и очищаются от управляющих
символов. Сбой записи не прерывает работу расширения. Установленное расширение
с правом пишет в `~/.we/logs/ext/NAME.log` при первой разрешённой записи:
каталог 0700, файл 0600, без симлинков, ротация 10 МБ / 10 дней / 5 архивов,
общий предел `~/.we/logs` 100 МБ. Записи ограничены 100 в секунду (запас 200);
лишние отбрасываются. Неоднозначные имена и внешние копии этот файл не
используют; `ext test` и `luatest` журнал не создают.

```yaml
# logger-policy.yaml
rotation: {max-size-mb: 10, max-age-days: 10, max-backups: 5, max-total-mb: 100}
extensions:
  defaults: {enabled: true, level: info, format: logfmt}
  overrides:
    webhook: {level: debug, format: json}
    beep: {enabled: false}
```

Порядок полей: встроенные значения → подсказки манифеста `logger` (`level`
только `info`/`warn`/`error`, `format` — `logfmt`/`json`) → `defaults` →
`overrides`. Только пользователь включает `debug`/`trace`/`flood`, меняет
ротацию и отключает вывод; `max-total-mb` действует на весь `~/.we/logs`.
При миграции перенесите старые секции `rotation` и `extensions` в `logger-policy.yaml` (или `logger-policy.json`). До миграции прежний составной файл остаётся читаемым. Уровень, файл и ротацию ядра задайте отдельно в `logger.yaml` полями `level`, `file` и `rotate`. Один штатный файл конфигурации не задаёт отдельные уровни для файла и stderr. Для HTTP/WebSocket запросов обработчики получают `ctx.request_id`,
`ctx.route` и `X-Request-ID` (`req-<hex>`); `we.logger.*` автоматически
добавляет доверенные поля `request_id` и `route` (шаблон пути). Записи
буферизуются в ограниченной очереди (256), лишние отбрасываются, при
выгрузке очередь докачивается до 2 с.

#### Модель и маршрутизация

`we.model.list()` возвращает метаданные настроенных моделей (`ref`,
`provider`, `model`, `name`, `api`, `context_window`, `max_tokens`, `thinking`,
`tools`, `input`, `default`) без адресов, заголовков и ключей.
`we.model.current()` — текущий ref. `we.model.select(ref)` переключает
активную модель TUI для следующих ходов, обновляет модель сессии и отправляет
событие `model_select`; вне интерактивного TUI — ошибка
`model.select: unavailable outside interactive TUI`. Все методы требуют
`permissions.model: true`; неизвестный ref — ошибка Lua.

```lua
local models = we.model.list()
local current = we.model.current()
if current ~= "mock/m2" then
  we.model.select("mock/m2")
end
```

#### SQLite-базы

С `permissions.db: true` расширение открывает изолированные базы SQLite
в `<agentDir>/ext-db/<имя-расширения>/` (каталог 0700, файлы 0600; каталог
отдельный от `ext-state/*.json`). Имя базы — `[a-z0-9][a-z0-9_-]{0,31}`;
симлинки, выход из каталога, `ATTACH`/`DETACH`, `VACUUM`/`VACUUM INTO`,
произвольные `PRAGMA`, `load_extension` и несколько операторов в одном
вызове запрещены. Драйвер pure-Go (`zombiezen.com/go/sqlite`), сборка
`CGO_ENABLED=0`; полный текст SQLite-ошибки может содержать имя объекта,
но не значения параметров.

```lua
local db = we.db.open("notes")
db:exec("CREATE TABLE IF NOT EXISTS notes(id INTEGER PRIMARY KEY, body TEXT)")
local info = db:exec("INSERT INTO notes(body) VALUES(?)", {"hello"})
local rows = db:query("SELECT id, body FROM notes WHERE id > ?", {0}, 100)
db:transaction(function(tx)
  tx:exec("INSERT INTO notes(body) VALUES(?)", {"tx"})
end)
if db:user_version() < 1 then
  db:transaction(function(tx)
    tx:exec("CREATE VIRTUAL TABLE notes_fts USING fts5(body)")
    tx:set_user_version(1)
  end)
end
local names = we.db.list()
db:close()
```

- `exec(sql, params?)` возвращает `{changes = ..., last_insert_id = ...}`;
  `params` — плотный массив до 128 скаляров (`nil`/boolean/number/string),
  позиционные `?`. `query(sql, params?, max_rows?)` возвращает массив
  строк-таблиц `{column = value}`; по умолчанию 500 строк (1..5000),
  суммарный размер результата до 4 МиБ. NULL — отсутствующее поле,
  целые вне ±(2⁵³−1) — десятичная строка, real — number, text/BLOB —
  строка Lua.
- `transaction(fn)` выполняет `BEGIN IMMEDIATE`, передаёт `tx` с
  `exec`/`query`/`user_version`/`set_user_version`, коммитит при успехе и
  откатывает при ошибке; вложенные транзакции — ошибка.
- `user_version()`/`set_user_version(n)` (0..2³¹−1) — миграции вместо
  `PRAGMA user_version`. FTS5 доступен через `CREATE VIRTUAL TABLE ...
  USING fts5(...)` и `MATCH`.
- `we.db.list()` — отсортированные имена существующих баз экземпляра.
- Квота — `permissions.limits.db-max-mb` (1..256, умолчанию 32 МиБ) на
  каталог экземпляра; `max_page_count` и проверка размера файлов
  `*.sqlite*`; не более 4 открытых баз; `close()` закрывает соединение,
  `shutdown()`/выгрузка закрывают оставшиеся. Таймаут/отмена прерывает
  запрос (`SetInterrupt`) с ошибкой Lua.
- Без `permissions.db: true` вызовы `we.db.*` возвращают
  `permission denied: db.open`/`db.list`.

#### HTTP(S)-клиент

`we.net.request` принимает дополнительные опции: `timeout_ms` (положительное
целое, действует меньший из запрошенного и таймаута вызова), `max_bytes`
(1..1048576, лимит чтения ответа, при превышении `truncated = true`),
`encoding = "text"|"base64"` (в base64 тело ответа — base64 сырых байтов без
маскирования), `body_base64` (двоичное тело запроса, нельзя вместе с `body`)
и `follow_redirects` (boolean; `false` возвращает 3xx без перехода). Неверные
опции отклоняются до запроса; права `permissions.net`/`net-ask`, offline,
proxy, redaction и same-host редиректы сохраняются.

```lua
local response = we.net.request({
  method = "POST",
  url = "https://api.example/upload",
  body_base64 = "aGVsbG8=",
  encoding = "base64",
  timeout_ms = 2000,
  max_bytes = 65536,
  follow_redirects = false,
})
```

#### HTTP(S)-сервер

`we.http.serve({host?, port?, token?, tls?, routes})` поднимает встроенный
HTTP(S)-сервер (по умолчанию `127.0.0.1:0`). Право `permissions.listen: true`
разрешает только loopback; список `host:port` — точные адреса (порт 0 разрешает
эфемерный порт). `routes` — таблица `["METHOD /path"] = function(req)`, до 64
маршрутов (методы GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/`ANY`). Запрос
приходит как `{method, path, query, headers, body}` (заголовки в нижнем
регистре), ответ — `{status?, headers?, body?}`. При `token` нужен
`Authorization: Bearer <token>`; `tls = {cert = "<PEM>", key = "<PEM>"}`
включает TLS 1.2+. Лимиты: тело запроса и ответа 1 МиБ, 64 КиБ заголовков,
таймауты чтения/записи 10 с. `srv:url()`, `srv:port()`, `srv:stop()`; при
выгрузке расширения серверы останавливаются автоматически.

```lua
local srv = we.http.serve({
  token = "hook-secret",
  routes = {
    ["GET /health"] = function(req) return {status = 200, body = "ok"} end,
    ["POST /hook"] = function(req) return {status = 202, body = req.body} end,
  },
})
local base = srv:url()
```

#### WebSocket

Клиент: `we.ws.connect(url, opts?)` для `ws://`/`wss://` (права
`permissions.net`/`net-ask` как у `net.request`). Опции: `headers`,
`subprotocols` (до 16), `compression` (`off` по умолчанию, `context`,
`no-context`), `timeout_ms`, `max_bytes` (1..1 МиБ, по умолчанию 1 МиБ),
`tls={insecure?, server_name?, ca?, cert?, key?}` (только `wss`).
Объект соединения (методы через `:`): `send(data, {binary?})`,
`receive({timeout_ms?})` → `{type="text"|"binary", data}`, `close(code?,
reason?)` (по умолчанию 1000; reason до 123 байт), `subprotocol()`. При
выгрузке расширения соединения закрываются.

Сервер: в `we.http.serve` добавьте `ws = {["/path"] = function(event, conn,
payload)}` (до 64 путей, без конфликта с HTTP-маршрутом; действуют
`permissions.listen`, `token` и `tls`). `ws_subprotocols = {"chat"}` —
явный список subprotocols (до 16 токенов), выбранный доступен как
`conn:subprotocol()`; `ws_compression = "off"|"context"|"no-context"`
(по умолчанию `off`) включает permessage-deflate. Сжатие повышает
CPU/память; лимит сообщения 1 МиБ действует и для сжатых данных. События: `open` (payload — поля
запроса), `message` (`payload.type`/`payload.data`), `close` (`payload.code`/
`payload.reason`). У `conn` есть `send`, `close`, `subprotocol`; `receive` на
сервере недоступна. Лимит сообщения 1 МиБ; ошибка обработчика закрывает
соединение кодом 1011.

```lua
local conn = we.ws.connect("wss://api.example/ws", {subprotocols = {"chat"}, timeout_ms = 2000})
conn:send("ping")
local msg = conn:receive({timeout_ms = 1000})
conn:close(1000, "bye")

local srv = we.http.serve({
  token = "tok",
  ws = {
    ["/ws"] = function(event, ws, payload)
      if event == "message" then ws:send(payload.data) end
    end,
  },
})
```

#### OAuth device-flow и токены

`we.oauth.device_start(opts)` и `we.oauth.token(opts)` выполняют OAuth-обмен
через хост: требуются `permissions.auth` для `provider` и `permissions.net`
(или `permissions.net-ask: true` с подтверждением хоста в UI один раз за
процесс) для хоста endpoint (только `http(s)`). `device_start` принимает `provider`,
`endpoint` (или `device_authorization_endpoint`), `client_id`, `scope?` и
возвращает `device_code`, `user_code`, `verification_uri`,
`verification_uri_complete`, `expires_in`, `interval`. `token` принимает
`provider`, `endpoint` (или `token_endpoint`), `client_id`, `grant_type`
(`refresh_token`, `urn:ietf:params:oauth:grant-type:device_code`,
`authorization_code`, `client_credentials`), `client_secret?` и требуемые
grant-поля (`refresh_token`/`device_code`/`code`, `redirect_uri?`,
`code_verifier?`), возвращая `access_token`, `token_type`, `scope?`,
`refresh_token?`, `id_token?`, `expires_in?`. OAuth-ошибка приходит таблицей
`{error="authorization_pending"}`; тело и секреты не попадают в ошибки.
Сохраняйте токен через `we.auth.set` (ADR-0065).

```lua
local d = we.oauth.device_start({provider = "dynoauth", endpoint = "https://auth.example/device",
  client_id = "cid", scope = "read"})
-- покажите d.user_code/d.verification_uri пользователю
local t = we.oauth.token({provider = "dynoauth", endpoint = "https://auth.example/token",
  client_id = "cid", grant_type = "urn:ietf:params:oauth:grant-type:device_code",
  device_code = d.device_code})
if not t.error then we.auth.set("dynoauth", "oauth", t.access_token) end
```

Браузерный вход: `we.oauth.authorize_start({provider, issuer | metadata_url |
authorization_endpoint+token_endpoint, client_id?, scope?, callback_port?,
timeout_ms?})` вызывает metadata discovery/динамическую регистрацию, поднимает
loopback callback `127.0.0.1` и открывает authorization URL (PKCE S256,
`state`); возвращает `{handle, url, redirect_uri, opened, expires_in}`.
`we.oauth.authorize_poll(handle)` возвращает `{pending=true}`, `{error=code}`
или токен (whitelisted поля); `we.oauth.authorize_cancel(handle)` закрывает
flow. Flow не блокирует Lua, истекает по `timeout_ms` (100..900000, по
умолчанию 300000) и требует `permissions.auth` + `permissions.net`/`net-ask`.

### Справочник Lua API

Этот раздел — сводка всех публичных имён Lua API по
[SPEC-X](../SPEC/SPEC-X-lua-api.md); эти имена присутствуют в руководстве и
проверяются `make lua-api-check` (`TestLuaAPISpecManualCompleteness`). Семантика,
лимиты и права подробно описаны в следующих разделах. Вызов функции с
отсутствующим правом или неверными аргументами вызывает ошибку Lua.

#### Контекст вызова и таблицы

`ctx` — контекст вызова: `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms`
(срок вызова), `ctx.request_id` и `ctx.route` (для HTTP/WebSocket-запросов).
Таблицы `we` и `we.json` — корни API; `json` — глобальный алиас `we.json`.

Таблицы модулей: `we.agent`, `we.auth`, `we.config`, `we.db`, `we.events`, `we.exec`, `we.fs`, `we.http`, `we.index`, `we.index.db`, `we.index.workspace`, `we.json`, `we.logger`, `we.model`, `we.net`, `we.oauth`, `we.providers`, `we.secrets`, `we.session`, `we.session.state`, `we.session.timer`, `we.settings`, `we.storage`, `we.task`, `we.time`, `we.ui`, `we.ws`.

#### Глобальные функции и помощники

| Имя | Назначение |
|---|---|
| `log`, `print`, `we.log` | буфер журнала расширения в памяти (до 200 строк); структурированный файл — `we.logger.*` |
| `we.permission(name)` | проверить, выдано ли право `name` в манифесте |
| `on(event, handler)`, `we.events.on(event, handler)` | подписка на событие/хук жизненного цикла |
| `we.events.emit(name, payload)` | отправить внутреннее событие расширения |
| `json.encode(value)`, `json.decode(text)` | JSON-помощники; алиасы `we.json.encode`, `we.json.decode` |
| `registerTool`, `registerCommand`, `registerShortcut`, `registerFlag`, `registerProvider`, `registerRenderer`, `registerMessageRenderer`, `registerEntryRenderer`, `registerToolRenderer` | регистрация инструментов, команд, сочетаний, флагов, провайдеров и рендереров; подробности — в разделах «Флаги и команды», «Провайдеры и рендереры», «События и хуки» |

#### Исполнение, задачи и время

`we.exec` — команды без оболочки: `we.exec.capture(command, argv, opts)`
синхронно возвращает таблицу результата (`exit_code`, `stdout`, `stderr`,
`timed_out`, `duration_ms`), `we.exec.run(command, args)` — объединённый вывод
строкой или ошибку, `we.exec.start(command, argv, opts)` — фоновый процесс с
идентификатором задачи. `we.task` — операции с задачей: `we.task.status(id)`,
`we.task.cancel(id)`, `we.task.result(id)`, `we.task.read(id)`,
`we.task.readError(id)`, `we.task.write(id, data)`,
`we.task.closeInput(id)`, `we.task.deliver(id, mode)`. `we.time` —
часы и пауза: `we.time.unix_ms()`, `we.time.monotonic_ms()`,
`we.time.sleep_ms(ms)`.

#### Файлы, секреты и хранилище

`we.fs.read(path)`, `we.fs.write(path, content)`, `we.fs.list(path)` работают
в рабочем каталоге (workspace) по `permissions.fs`. `we.secrets.get(name)`
читает переменную окружения из allowlist `permissions.secrets`.
`we.storage` — хранилище расширения: `we.storage.get(key)`,
`we.storage.set(key, value)`, `we.storage.delete(key)`,
`we.storage.list(prefix?)`, `we.storage.namespace(name)`. Объект
пространства имён `ns` (результат `we.storage.namespace`) имеет методы
`ns.get(key)`, `ns.set(key, value)`, `ns.delete(key)`, `ns.list()`.
`we.settings` — параметры манифеста: `we.settings.get(key)` (значение и
источник), `we.settings.schema()`, `we.settings.set(key, value)` (нужно
`permissions.settings-write: true`). `we.config` — настройки хоста:
`we.config.get(key)`, `we.config.set(key, value)`, `we.config.schema()`.

#### Сеть, серверы, OAuth

`we.net.request(method, url, opts?)` или `we.net.request(opts)` с полями
`method`/`url`/`body`/`headers`/`timeout_ms`/`max_bytes`/`encoding`/
`body_base64`/`follow_redirects`; фоновая `we.net.requestAsync(opts)`
принимает одну таблицу опций (`permissions.net`/`net-ask`). `we.http.serve(opts)` поднимает
HTTP(S)/WebSocket-сервер; объект сервера `srv` имеет методы `srv:url()`,
`srv:port()`, `srv:stop()`. `we.ws.connect(url, opts?)` возвращает
клиентское соединение `client` с методами `client:send(data, opts?)`,
`client:receive(opts?)`, `client:close(code?, reason?)`,
`client:subprotocol()`; на сервере обработчик WebSocket получает `conn` с
`conn:send(data, opts?)`, `conn:close(code?, reason?)`,
`conn:subprotocol()`, а `conn:receive` — заглушка с ошибкой (сообщения
доставляются событием `message`). `we.oauth.device_start(opts)`,
`we.oauth.token(opts)`, `we.oauth.authorize_start(opts)`,
`we.oauth.authorize_poll(handle)`, `we.oauth.authorize_cancel(handle)` —
OAuth device flow и браузерный PKCE.

#### Модели, провайдеры и агент

`we.model.complete(messages, opts)`, `we.model.completeAsync(messages, opts)`,
`we.model.stream(messages, opts)`, `we.model.list()`, `we.model.current()`,
`we.model.select(ref)` (право `permissions.model`).
`we.agent.spawn(role, prompt, opts)` запускает субагента по роли `permissions.agent`;
`we.session.messages()` возвращает копию сообщений текущей сессии.
`we.providers.register(spec)`, `we.providers.remove(name)` управляют
динамическими провайдерами (`permissions.providers: true`), `we.auth.set`,
`we.auth.status(provider)`, `we.auth.delete(provider)` — учётными данными
(`permissions.auth`).

#### Сессия и UI

`we.session.state.get(key)`, `we.session.state.set(key, value)`,
`we.session.state.delete(key)`, `we.session.state.list()` — состояние ветви
сессии (`permissions.session-state: true`). `we.session.timer.after(ms, fn)`,
`we.session.timer.cancel(id)` — одноразовые таймеры живой сессии.
`we.ui` — UI-мост TUI (доступен только при активном TUI): `we.ui.notify`,
`we.ui.setStatus`, `we.ui.setWidget`, `we.ui.clearWidget`, `we.ui.setHeader`,
`we.ui.setFooter`, `we.ui.setWorkingMessage`, `we.ui.setWorkingIndicator`,
`we.ui.setHiddenThinkingLabel`; диалоги `we.ui.select`, `we.ui.confirm`,
`we.ui.input`, `we.ui.editor`; оверлей `we.ui.custom`, `we.ui.removeCustom`;
редактор в сочетании клавиш — `we.ui.getEditorText`,
`we.ui.setEditorText`, `we.ui.insertEditorText`.

#### Журналирование

`we.logger.flood(message, fields?)`, `we.logger.trace(message, fields?)`,
`we.logger.debug(message, fields?)`, `we.logger.info(message, fields?)`,
`we.logger.warn(message, fields?)`, `we.logger.error(message, fields?)` —
структурные записи в файл `~/.we/logs/ext/<name>.log` при
`permissions.log: true`.

#### Базы данных

`we.db.open(name)` возвращает handle базы с методами `db:exec(sql, params?)`,
`db:query(sql, params?, max_rows?)`, `db:transaction(fn)`, `db:user_version()`,
`db:set_user_version(n)`, `db:close()`; `we.db.list()` — имена баз.
Обработчик транзакции получает объект `tx` с методами `tx:exec`,
`tx:query`, `tx:user_version`, `tx:set_user_version`.

#### Индекс

Для провайдеров индекса: `we.index.register(spec)`,
`we.index.workspace.scan(opts?)`, `we.index.workspace.read(path)`,
`we.index.workspace.fingerprint(paths)`, `we.index.db.open()`,
`we.index.db.size()` — подробности в разделе «Index-провайдеры».

#### Стандарт кодирования Lua

Для Lua-расширений принят профиль [CODING-STANDARD-LUA.md](../CODING-STANDARD-LUA.md)
(редакция 0.2, `D-150`); он дополняет общий стандарт проекта и
рекомендован авторам расширений. Основные требования:

- структура каталога: `manifest.yaml`, точка входа, при необходимости
  `doc.lua`, `<имя>_test.lua` и сгенерированные `README.txt`/`README.md`;
  каждый Lua-файл обрамляют `-- File: "имя.lua"` и `-- EOF: "имя.lua"`,
  отделённые пустой строкой;
- документация: `--` для пояснений реализации, `---` для текста
  документации, `---@` для аннотаций LuaLS (`@class`, `@field`, `@param`,
  `@return`, `@type`); перед блоком пустая строка, между блоком и
  объявлением — ни одной;
- `doc.lua` — аналог `doc.go`, только комментарии с обзором модуля; обзор
  можно писать строками `---` или многострочным комментарием
  `--[[ ... ]]` (`--[=[ ... ]=]`), `luadoc` поддерживает оба варианта;
- имена: `snake_case` у функций и переменных, `UpperCamelCase` у типов,
  `UPPER_SNAKE_CASE` у констант; объявления через `local`, без
  изменяемого глобального состояния; входы и права проверяются;
- тесты: `function Test_Тема_Сценарий()` в `<имя>_test.lua`, каждый в
  отдельной ВМ; `we ext test` проверяет только загрузку и регистрацию.

Полные правила, примеры и чек-лист ревью —
[CODING-STANDARD-LUA.md](../CODING-STANDARD-LUA.md). Генерация README —
`luadoc`, исполнение тестов — `luatest` (см. ниже).

`we ext new --runtime lua` создаёт также `doc.lua`, `main_test.lua` и два
README. Описание меняйте в `doc.lua` (строки `---` или многострочный
комментарий `--[[ ... ]]`) и в аннотациях скрипта, а не в README. Из корня
репозитория `we` выполните:

```sh
go run ./tools/luadoc PATH
go run ./tools/luadoc -check PATH
go run ./tools/luatest PATH
```

Замените `PATH` каталогом расширения. Генератор не исполняет Lua и исключает
`*_test.lua`. Исполнитель запускает каждую функцию `Test_Topic_Case()` в
новой виртуальной машине с пустой таблицей `we` и лимитом 2 секунды.
Подставьте заглушки перед вызовом обработчика. Запускайте только проверенный
код: это не изоляция ресурсов на уровне ОС. `we ext test` отдельно проверяет
загрузку и регистрацию с API хоста.

Файл входа Lua-расширения определяет глобальные функции жизненного цикла.
`register()` возвращает определения инструментов; `invoke(name, args)`
выполняет инструмент, команду, флаг или рендерер; `event(name, payload)`
получает события жизненного цикла; `shutdown()` освобождает ресурсы.

```lua
---Возвращает описание инструментов, команд и хуков расширения.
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

---Выполняет инструмент, команду, флаг или рендерер.
function invoke(name, args)
  we.log("invoke " .. tostring(name))
  return {tool = name, text = args.text or ""}
end

---Обрабатывает событие жизненного цикла.
function event(name, payload)
  we.log("event: " .. tostring(name))
end

---Освобождает ресурсы расширения при выгрузке.
function shutdown()
  we.log("shutdown")
end
```

В интерактивном TUI пользовательское Lua-расширение с уникальным именем может назначить свободное сочетание Ctrl или Alt с латинской буквой. Штатные действия имеют приоритет. Если несколько обработчиков претендуют на одно сочетание, оно отключается. Терминал должен передать клавишу приложению. В меню, при автодополнении, во время работы агента и вне основного редактора сочетания не активны. Дополнительно можно зарегистрировать `escape`: хост вызывает обработчик перед штатной отменой и поглощает нажатие только при возврате `true`; `nil`, `false` или ошибка оставляют штатное действие Escape. Для остальных сочетаний возвращаемое значение не требуется. Обработчик получает нормализованную клавишу, а не текст редактора. Делайте его коротким: вызов синхронный, бюджет Lua до секунды, `we.events.emit` недоступен. Если VM занята callback таймера, хост делает одно ожидание до 50 мс, планировщик не допускает новый callback в это окно; после таймаута нажатие не ставится в очередь. Не открывайте блокирующие диалоги.

```lua
registerShortcut("ctrl+q", {description = "Show a status", handler = function(args)
  we.ui.setStatus(args.key)
end})
```

**Редактор в обработчике сочетания.** Для каждой операции нужно отдельное логическое право в манифесте для уникальной пользовательской установки (`~/.we/ext/<name>`) с активной сессией; объявленные возможности выдаются автоматически (zero-config), а явные `deny`/`ask` блокируют их. Права не подразумевают друг друга. Разрешайте чтение только тем расширениям, которым доверяете неотправленные черновики. Отправка передаёт текст настроенной модели, в том числе удалённой.

- `editor-read`: `we.ui.getEditorText()` возвращает исходный черновик без раскрытия маркеров вставок.
- `editor-write`: `we.ui.setEditorText(text)` заменяет черновик, `we.ui.insertEditorText(text)` вставляет в позицию курсора. Работает отмена. В результате запрещены команды с `/` или `!` в начале, маркеры вставок и ссылки на вложения.
- `editor-submit`: `we.session.submitText(text)` отправляет непустой текст при пустом редакторе. Команды, shell, вставки и `@` не раскрываются.

Строки UTF-8 до 64 КиБ, из управляющих символов допустим LF. Изменение возвращает `true` при постановке операции, а не при ответе модели. На успешный обработчик одно изменение либо отправка; ошибки вызывают исключение Lua. При сбое обработчика или отзыве разрешения отложенная операция отменяется. Таймерам, инструментам и хукам эти функции недоступны.

**Асинхронная доставка из таймера.** Только из таймера при объявленных в манифесте правах `editor-submit` и `editor-write` (выдаются автоматически для уникальной пользовательской установки; явные `deny`/`ask` блокируют) доступны `we.session.requestEditorText(text)` (ставит проверенный текст в очередь ввода; возвращает id или `nil`), `we.session.editorTextStatus(id)` (`pending`/`submitted`/`inserted`/`cancelled`/`failed`/`unknown`) и `we.session.cancelEditorText(id)`. Пустой редактор получает буквальную отправку в чат, непустой — вставку в позицию курсора с undo и разделяющими пробелами, без отправки. Пользовательский ввод, смена области, отзыв права или отказ по состоянию редактора отменяют доставку. Пример для установленного расширения `notes` с `permissions: {editor-write: true}`:

```sh
# Объявленные возможности выдаются автоматически для уникальной пользовательской установки.
```

```lua
registerShortcut("ctrl+q", {description = "Insert a note", handler = function()
  we.ui.insertEditorText("Note: ")
end})
```

Глобальные функции регистрации: `registerTool`, `registerCommand`,
`registerShortcut`, `registerFlag`, `registerProvider`,
`registerMessageRenderer`, `registerEntryRenderer`, `registerToolRenderer`,
`registerRenderer` и `on(event, handler)`. Пример:

```lua
-- Регистрирует команду /hello и её обработчик.
registerCommand("hello", {description = "say hello", handler = function(args)
  return "hello:" .. tostring((args.args or {})[1] or "")
end})
-- Регистрирует длинный CLI-флаг --demo-flag и его обработчик.
registerFlag("--demo-flag", {type = "string", description = "demo", handler = function(args)
  return {flag = args.name, value = args.value}
end})
-- Регистрирует рендерер сообщений notice и его обработчик.
registerMessageRenderer("notice", {description = "notice", handler = function(args)
  return "notice:" .. tostring(args.input)
end})
-- Объявляет локального провайдера моделей local-ext.
registerProvider({name = "local-ext", api = "openai-completions",
  ["base-url"] = "http://127.0.0.1:8080/v1", models = {"m1"}})
```

Дублирующиеся имена инструментов, конфликты со встроенными или MCP
инструментами, дубли флагов и рендереров пропускаются с предупреждениями.
Доступны помощники `json.encode`/`json.decode`, `we.log`,
`we.permission(name)` и песочница стандартных библиотек
string/table/math/coroutine.

Полный манифест Lua-расширения с правами:

```yaml
name: mytool
version: 0.1.0
api-version: "1"
runtime: lua
description:
  en: Example Lua tool
  ru: Пример расширения Lua
entry: main.lua
permissions:
  fs:
    read: [notes.txt]
    write: [notes.txt]
  net: [api.example.com]
  exec: [git]
  secrets: [MYTOOL_TOKEN]
  model: false
  agent: [worker]
  storage: true
  limits:
    timeout-seconds: 5
provides:
  tools: [mytool_note]
  commands: [mytool-info]
  hooks: [agent_settled]
flags: ["--mytool-mode"]
```

`register()` вызывается при загрузке и возвращает таблицу с полями
`tools`, `commands`, `hooks`, `providers`, `renderers` (любое поле можно
опустить); `registerTool`/`registerCommand`/`registerShortcut`/
`registerFlag`/`registerProvider`/`register*Renderer` регистрируют
элементы из глобального кода. `invoke(name, args)` получает
`tool:<name>`, `command:<name>`, `flag:<name>` или
`renderer:<kind>:<name>`; `event(name, payload)` и `on(event, handler)`
получают события; `shutdown()` освобождает ресурсы. Схема инструмента
задаётся полем `schema` (JSON Schema объекта аргументов).
Инструмент без аргументов объявляет `schema = {type = "object", properties = {}}`:
пустая таблица Lua в позициях schema-объекта (`properties`, `$defs`,
`definitions`, `items`, `additionalProperties`, ветви `anyOf`/`allOf`/`oneOf`)
читается как пустой объект. Схема, остающаяся некорректной (например,
значение свойства — строка), отклоняется — инструмент пропускается с
предупреждением `has invalid schema`.

Полный пример `main.lua` с инструментом, командой, хуком и capability-API:

```lua
-- Регистрирует инструмент mytool_note: дописывает заметку в notes.txt
-- и сохраняет счётчик вызовов в хранилище расширения.
registerTool({
  name = "mytool_note",
  description = "Append a note and remember the last value",
  schema = {
    type = "object",
    properties = {
      text = {type = "string", description = "Note text"},
    },
    required = {"text"},
  },
  -- Обработчик инструмента: читает и дописывает файл, увеличивает счётчик.
  handler = function(args)
    local text = tostring(args.text or "")
    local path = "notes.txt"
    local ok, current = pcall(we.fs.read, path)
    if not ok then
      current = ""
    end
    we.fs.write(path, current .. text .. "\n")
    local count = tonumber(we.storage.get("count") or 0) + 1
    we.storage.set("count", count)
    return {saved = true, count = count}
  end,
})

-- Регистрирует команду /mytool-info для вывода состояния счётчика.
registerCommand("mytool-info", {
  description = "Report the extension state",
  -- Обработчик команды возвращает текущее количество заметок.
  handler = function(_)
    local count = tonumber(we.storage.get("count") or 0)
    return "notes:" .. tostring(count)
  end,
})

-- Вызывается хостом для инструментов, команд, флагов и рендереров.
function invoke(name, args)
  return {name = name, args = args}
end

-- Подписывается на событие завершения работы агента.
on("agent_settled", function(payload)
  we.log("event: " .. tostring(payload and payload.reason or "agent_settled"))
end)

-- Освобождает ресурсы расширения при выгрузке.
function shutdown()
  we.log("shutdown")
end
```

Песочница: доступны только безопасные библиотеки `string`, `table`,
`math`, `coroutine`, `json.encode`/`json.decode`, `we.log`,
`we.permission(name)`; `os`, `io`, `dofile`, `loadfile`,
`load`, `loadstring`, `module` и `collectgarbage` удалены. Хост по умолчанию даёт
5 секунд на вызов. В манифесте Lua можно сократить это время через
`permissions.limits.timeout-seconds` (целое положительное число секунд).
`ctx.timeout_ms` показывает меньший лимит; более ранний срок вызывающей
стороны сохраняется. Для долгой задачи увеличьте `limits.extension-timeout-seconds`
в настройках хоста и уберите или увеличьте лимит манифеста. Размер скрипта и результата — до 1 MiB, логов — до 200 строк; диалоги
`we.ui.*` доступны только при активном TUI.

Проверка и вызов:

```bash
we ext lint mytool
we ext test mytool
we ext invoke mytool mytool_note '{"text":"hi"}'
we ext pack mytool
we ext install mytool-0.1.0.we-pack --yes
```

### Index-провайдеры (`we.index`)

Индексация рабочего пространства выполняется только расширениями: в ядре
нет встроенного анализатора или базы данных индекса. Расширение объявляет
провайдера в манифесте (`provides.index`), включает `permissions.index: true`
и регистрирует обработчики при загрузке через `we.index.register`. Объявление
манифеста и регистрация рантайма должны совпадать по id, контракту 1 и
действиям; несовпадение, отсутствие права или конфликт покрытия с другим
включённым провайдером приводят к пропуску провайдера с предупреждением
(fail-closed). Эталонные провайдеры — обычные Lua-расширения в
`extensions/index-*` (`bash`, `c-family`, `csharp`, `docs`, `go`, `js-ts`,
`lua`, `python`, `rust`); установка описана в
[руководстве пользователя расширений](extension-user-guide.ru.md);
расширения загружаются из `~/.we/ext` или `.we/ext`, как любые другие.
`we idx ...`, `we doctor`, MCP-мост и инструмент агента `idx` вызывают
активных провайдеров через фасад; инструмент существует только при хотя бы
одном включённом активном провайдере.

```yaml
provides:
  index:
    id: go
    contract: 1
    languages:
      go: [go]
    kinds: [func, method, type, const, var, package, ref]
    actions: [build, query, status]
```

Операции контракта (контракт 1); каждый ответ — недоверенные данные,
проверяемые хостом:

- `build(req)` → `status`, `files`, `records`, `db-bytes`, `warnings`, `message`.
- `query(req)` с `action` (`search|sym|refs|file|map|docs|export`), `query` и
  `limit` → `status`, `records` (`path`, `start`, `end`, `line`, `kind`,
  `name`, `language`, `provider`, `status`, `truncated`, `warnings`),
  `truncated`, `warnings`, `message`.
- `status(req)` → `status`, `state` (`fresh|stale|missing`), `files`,
  `records`, `db-bytes`, `contract-version`, `warnings`, `message`.
- `status` равен `complete`, `partial` или `error`, а отсутствующий статус
  считается ошибкой; структурные действия (`sym`, `file`, `map`, `docs`,
  `export`) отказывают по fail-closed при частичном или упавшем провайдере,
  а `refs` и `search` возвращают явно помеченный частичный результат, и
  сводный ответ называет провайдера.
- `export` — действие `query`, возвращающее до запрошенного `limit` записей в
  порядке `path`, `start`, `id`; `truncated` сообщает, что записей больше.
  Усечение экспорта отражается флагами `truncated` снимка и не делает
  результат неполным, а частичный или упавший провайдер по-прежнему
  отказывает по fail-closed; производные представления `refs`/`map` в снимок
  не входят.

Lua API (`permissions.index: true`; каждый вызов перепроверяет грант хоста в
точке использования; одна операция провайдера имеет бюджет 2 часа по
умолчанию, вызовы рабочего пространства и базы данных — до 2 минут):

- `we.index.register{id, contract, build, query, status}` — регистрирует это
  расширение провайдером из манифеста; нужен хотя бы один обработчик,
  повторная регистрация отклоняется.
- `we.index.workspace.scan{extensions?, limit?}` — перечисляет разрешённые
  обычные файлы рабочего пространства (`path`, `size`, `mtime`) с признаком
  `truncated`; симлинки, двоичные файлы, секретоподобные имена и пути за
  пределами корня рабочего пространства отклоняются.
- `we.index.workspace.read(path)` — читает один разрешённый файл рабочего
  пространства как текст UTF-8.
- `we.index.workspace.fingerprint(paths)` — `sha256` содержимого с `size` и
  `mtime` для до 4096 разрешённых путей.
- `we.index.db.open()` — открывает приватную базу SQLite этого провайдера и
  корня рабочего пространства (кэшируется на рантайм); дескриптор даёт
  `exec`, `query`, `transaction`, `user_version`, `set_user_version` и
  `close` как `we.db`, а `ATTACH`/`DETACH`, `VACUUM` и произвольные
  `PRAGMA` отклоняются.
- `we.index.db.size()` — суммарный размер приватной базы данных и её
  вспомогательных файлов `-journal`, `-wal` и `-shm`.

Хранилище: одна приватная база SQLite на провайдера и канонический корень
рабочего пространства в `$WEIDX_STORE_DIR` или
`${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/<provider>.sqlite` (каталог
`0700`, файл `0600`, `O_NOFOLLOW`), вне git. Квота по умолчанию — 64 МиБ на все базы
провайдеров одного корня суммарно, её задаёт `index.quota-mb` (1..8192 МиБ),
а `WEIDX_QUOTA_MB` приоритетнее ключа; она считается вместе с
вспомогательными файлами, а запись сверх квоты откатывается с ошибкой квоты.
Порядок провайдеров — `index.priority`, `index.disabled` оставляет
провайдера зарегистрированным, но невыбираемым.
Схема базы принадлежит провайдеру; публикация должна сохранять предыдущий
снимок при сбое или отмене.
Контракт и протокол: `REQ-IDX-012`..`REQ-IDX-020`.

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

**Дополнения к запросу Lua.** Укажите в манифесте только нужные этапы
и определите `request_append` в точке входа. Это отдельное право, не
подписка на уведомления через `on` или `event`.

```yaml
permissions:
  request-append: [input, context, session_before_compact]
```

```lua
---Добавляет напоминание только в текущий запрос модели.
---@param stage string Разрешённое имя этапа.
---@param data table Метаданные этапа, без истории диалога.
---@return table|nil Текст дополнения или отсутствие изменений.
function request_append(stage, data)
  -- Напоминание добавляется только на первом шаге этапа context.
  if stage == "context" and data.step == 0 then
    return {append = "Report which tests you ran."}
  end
  return nil
end
```

- `input`: `data.prompt` после маскирования и число вложений `data.attachments`.
  Текст с именем расширения сохраняется один раз вместе с новым вводом.
- `context`: `data.messages` — число сообщений, `data.step` — шаг с нуля.
  Текст пользователя добавляется только к копии запроса. При повторе после
  переполнения используется тот же результат, в истории его нет.
- `session_before_compact`: `data.messages` и `data.reason` (`auto`, `overflow`,
  `manual`). Текст дополняет инструкции сводки, в том числе для `/compact`.

Возвращайте `nil` или таблицу только с полем `append` (строка UTF-8).
Порядок — по загрузке, общий предел на этап с подписями — 32 КиБ.
Ошибка или превышение бюджета прерывает подготовку запроса. Дополнения
проходят маскирование по правилам хоста и не исполняются как команды.
Предпросмотр также вызывает функцию: избегайте побочных эффектов.

Для фильтра Lua укажите `provides: {hooks: [tool_call_before]}` в манифесте
и определите глобальную функцию в точке входа. Это не подписка `on` или
`event`: прежний `tool_call` остаётся уведомлением. Функция получает копию
`id`, `tool`, `resource` после маскирования, без аргументов. Для ряда
инструментов ресурс пуст. Не считайте это признаком безопасности.

```lua
---Спрашивает разрешение хоста перед выполнением команды оболочки.
---Не запрашивайте подтверждение из самого фильтра.
---@param call table id, инструмент и ресурс после маскирования; без аргументов.
---@return table Ограничение, применяемое хостом.
function tool_call_before(call)
  -- Для bash запрашиваем подтверждение, остальные вызовы пропускаем.
  return {action = call.tool == "bash" and "ask" or "pass"}
end
```

Возвращайте только `action`: `pass` не даёт прав, `ask` запрашивает одно
подтверждение (в TUI `1` разрешает один раз, `d` или Esc отклоняет), `block`
запрещает вызов. Запрет сильнее вопроса даже в `full-access`. Фильтры работают
по порядку загрузки до первого запрета. Сам фильтр не вызывает UI. Без
подтверждающего (CLI/RPC) `ask` означает отказ, как и ошибка, таймаут или
неверный ответ. Ошибка загрузки заявленного фильтра прерывает запуск.
Это ограничение инструментов агента, а не песочница для самого расширения.

Расширения объявляют имена хуков в `register()` (массив `hooks` для Lua
или `provides.hooks` манифеста). Поддерживаемые события:

- Жизненный цикл: `project_trust`, `resources_discover`, `session_start`,
  `session_info_changed`, `session_before_switch`, `session_before_fork`,
  `session_before_compact`, `session_compact`, `session_compact_failed`,
  `session_before_tree`, `session_tree`, `session_shutdown`.
- Агент, сообщения и инструменты: `input`, `before_agent_start`,
  `agent_start`, `agent_end`, `agent_settled`, `response_presented`, `turn_start`, `turn_end`, `message_start`,
  `message_update`, `message_end`, `tool_call`, `tool_result`,
  `tool_execution_start`, `tool_execution_update`, `tool_execution_end`,
  `subagent_start`, `subagent_end`,
  `user_bash`, `context`, `context_with_system`,
  `before_provider_request`, `after_provider_response`, `usage`,
  `provider_stream_event`, `model_select`, `thinking_level_select`,
  `step_checkpoint`, `finalization_fallback`, `flag`.

`agent_end` — конец одного низкоуровневого запуска агента; `agent_settled`
— работа полностью завершена (после повторов, компакции и продолжений).
Уведомления о завершении (звук, системные сообщения) подписывайте на
`agent_settled` и используйте его `payload.reason`/`payload.error`.
`subagent_start`/`subagent_end` приходят при запуске и завершении каждого
субагента (`agent` tool), в том числе в `we run` без JSON-потока; payload
содержит `agent_id`/`agent_role`/`id`/`parent_id`/`role`/`model`/`depth`/
`status`/`step`/`max_steps`, у `subagent_end` также `usage`; короткий
сигнал на завершение субагента подписывайте на `subagent_end`.
`usage` приходит после каждого ответа провайдера с `session_id`, `model` и
накопительным `usage` (`input_tokens`/`output_tokens`/`total_tokens`,
`cost`/`cost_known`/`currency`, `energy_kwh`, байты и `duration_ms`);
подпишитесь на него для виджета стоимости или статуса. `we.ui.clearWidget()`
очищает виджет `below`, `we.ui.clearWidget("above")` — верхний.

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

Lua-команды с фиксированными действиями могут описать подсказки первого
аргумента в `register()`:

```lua
commands = {{
  name = "todo",
  description = "Show or edit session todos",
  subcommands = {{name = "clear", description = "Clear all session tasks"}},
}}
```

`/todo cle<Tab>` подставляет `clear` без выполнения; `/help todo` показывает
те же подсказки. При дополнении Lua не вызывается. Для свободного текста
поле можно опустить. Хост читает до 32 записей; имя — 1–64 ASCII-буквы,
цифры, `_` или `-`, начиная с буквы или цифры. Хост оставляет первый вариант
при совпадении без учёта регистра и пропускает неверные подсказки. Описание
необязательно, до 160 печатных символов. Манифест не меняется. Проверка
аргументов остаётся за обработчиком при нажатии Enter.

### Провайдеры и рендереры (`provides`)

`provides` и регистрация рантайма поддерживают `tools`, `commands`,
`hooks`, `providers` и `renderers`; запись `provides.index` объявляет
index-провайдера, как описано выше в разделе Index-провайдеры. Декларативные провайдеры проверяются и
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

#### Представление Markdown и момент вывода ответа

Если нужно преобразовать Markdown перед штатной отрисовкой, зарегистрируйте
`assistant_markdown`. В отличие от `assistant`, который возвращает готовые
строки и имеет приоритет, этот рендерер возвращает Markdown. Таблицы, формулы
и Mermaid остаются в распоряжении TUI. Результат кэшируется: изменение ширины
не вызывает скрипт повторно. При преобразовании не загружаются изображения.
Непустая строка UTF-8 до 1 МиБ, без управляющих символов кроме LF и TAB;
ошибка или непригодный результат оставляет исходный Markdown. Обработчик
получает готовый блок, а не дельты. Он не меняет историю и не подтверждает
успех хода. Не выполняйте в нём побочные действия или долгие операции.

Для реакции после записи финального ответа добавьте `response_presented` в
`provides.hooks`. Событие не заменяет `agent_settled`: первое означает, что
фронтенд записал вывод, второе — что агент закончил работу. Поля события:
`session_id` (может быть пустым), `turn_id` (непрозрачный ID выдачи),
`reason` (`completed`), `frontend` (`cli`, `line`, `regular`, `fullscreen`),
`text` (оригинал), `display_text` (представление до раскладки или результат
`assistant`). Не записывайте содержимое в журнал: оно может быть личным.
Не пытайтесь создать событие через `we.events.emit`. При ошибке записи,
отмене, прокрутке, повторном открытии, JSON/RPC события нет. Запись кадра не
гарантирует физического показа каждого символа. В текстовом CLI представление
совпадает с оригиналом; процесс завершается без ожидания фоновых задач.

```yaml
provides:
  hooks: [response_presented]
```

```lua
registerMessageRenderer("assistant_markdown", {handler = function(args)
  return "**Answer**\n\n" .. args.input.text
end})

on("response_presented", function(p)
  if p.frontend == "fullscreen" or p.frontend == "regular" then
    we.ui.setStatus("Answer displayed")
  end
end)
```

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

MCP-серверы настраиваются через `we mcp add` (stdio `--command/--arg`
или HTTP `--url`) или поставляются расширением `runtime: mcp`: включённое
расширение читает `entry` манифеста (`mcp.yaml`/`mcp.json` или иное имя,
например `servers.yaml`) как конфигурацию серверов. Серверы предоставляют
инструменты как `mcp__<server>__<tool>` (direct) или через `tool_search` для
exposure `deferred` и `codemode`; явный `mcp.yaml` переопределяет сервер
расширения, `--no-extensions` отключает серверы расширений. MCP OAuth использует `we mcp login`/`logout`.
Шаблоны промптов, скилы и инструменты расширений используют общий путь
обнаружения `/reload` в `we run` и TUI. Протокол внешнего сервера,
конфигурация `runtime: mcp`, пример stdio-сервера, `we-mcp-firefox` и
требования безопасности описаны в разделе «API MCP-сервера»; второй
способ — Lua-расширение — в разделе «Lua API». Настройка MCP-клиента — в
[руководстве по эксплуатации](manual.ru.md).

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
Расширения `runtime: mcp` упаковываются и устанавливаются так же; установка
не исполняет внешний сервер.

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
  `we mcp add docs --url https://example.invalid/mcp --exposure deferred`,
  затем `we mcp probe docs`, при необходимости
  `we mcp call docs <tool> '{}'` и используйте `tool_search`.
- Firefox MCP (внешний сервер): установите `we-mcp-firefox` (имя команды
  без `/` ищется в `PATH`, `~/.we/mcp`, `share/we/mcp`),
  выполните `we ext pack extensions/firefox`, затем
  `we ext install firefox-0.1.0.we-pack --yes` (или
  `we mcp add firefox --command we-mcp-firefox`); изменение и
  пересборка исполняемого файла `we` не требуются. Альтернатива — сторонний
  сервер, например `npx -y @playwright/mcp --browser firefox`, в
  `servers.yaml`/`mcp.yaml`. Запрос с
  `mcp__firefox__browser_navigate`/`browser_snapshot`.
- Chromium MCP (внешний сервер): установите `we-mcp-chromium` (имя команды
  без `/` ищется в `PATH`, `~/.we/mcp`, `share/we/mcp`),
  выполните `we ext pack extensions/chromium`, затем
  `we ext install chromium-0.1.0.we-pack --yes` (или
  `we mcp add chromium --command we-mcp-chromium`); пересборка
  исполняемого файла `we` не требуется. Работает с `chromium`,
  `google-chrome` и другими Chromium-браузерами (CDP); запрос с
  `mcp__chromium__browser_navigate`/`browser_snapshot`.

## Диагностика и устранение проблем

- `we ext lint <path> --json` сообщает диагностику полей и ошибки entry.
- `we ext test <path>` выполняет lint и runtime smoke (Lua, Go, Python).
- `we ext list --json` показывает обнаружение, валидность и пути установки.
- `we doctor` сообщает состояние конфигурации, провайдеров, MCP, trust и
  sandbox.
- `we mcp probe <имя>` и `we mcp call <имя> <tool> [json]`
  проверяют внешний сервер; `we mcp list` показывает серверы и
  exposure без секретов.
- MCP-сервер пропущен: проверьте `command`/`url`, что stdout внешнего
  сервера содержит только JSON-RPC, и удалите запись из
  `~/.we/mcp-hashes.yaml` после одобрения изменившихся определений.
- `we audit list` показывает нормализованные решения инструментов и
  субагентов без сырых аргументов и секретов.
- Нет bubblewrap: установите `bwrap` или задайте `WE_BWRAP`; процессные
  расширения иначе недоступны.
- Проектное расширение пропущено: выполните `we trust allow <workspace>` или
  передайте `--approve` на один запуск.
- Дублирующийся инструмент пропущен: переименуйте инструмент или отключите
  конфликтующее расширение; предупреждение называет обе стороны.
- Флаг расширения отклонён: переименуйте его, чтобы не конфликтовать со
  встроенным флагом, или проверьте флаги манифестов в `we run --help`.
