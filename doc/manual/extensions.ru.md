# Руководство автора расширений

Это руководство описывает платформу расширений `we`: манифест, права,
API рантаймов, упаковку, подпись и диагностику. Платформа поддерживает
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
| `provides` | нет | Объявленные tools, commands, hooks или providers |
| `flags` | нет | Длинные CLI-флаги, регистрируемые расширением |

Неизвестные или неверные значения сообщает `we ext lint`; `--json` печатает
машиночитаемую диагностику. Wildcard-значения `*` в правах `fs`, `net`,
`exec` и `secrets` отклоняются.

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
  конфигурацию агента, trust- или approval-хранилища.

## API рантаймов

### Capability API

Lua-расширения получают deny-by-default помощники возможностей с проверкой
по `manifest.permissions`:

- `we.fs.read(path)` / `we.fs.write(path, content)` / `we.fs.list(path)`:
  путь должен быть внутри workspace и указан в `permissions.fs.read` или
  `permissions.fs.write` (относительные пути разрешаются от workspace);
- `we.exec.run(command, argsTable)`: команда должна быть в
  `permissions.exec`; запуск с очищенным окружением и таймаутом;
- `we.secrets.get(name)`: возвращает значение окружения только если `name`
  указан в `permissions.secrets`;
- `we.permission(name)` сообщает объявленные права; `we.log`/`json` — как
  описано ниже;
- `we.ui.notify(text)`, `we.ui.setStatus(text)`, `we.ui.setWidget("above"|"below", text)`,
  `we.ui.setHeader(text)`, `we.ui.setFooter(text)`, `we.ui.setWorkingMessage(text)`,
  `we.ui.setWorkingIndicator(text)`, `we.ui.setHiddenThinkingLabel(text)`,
  `we.ui.select(title, options)`, `we.ui.confirm(title)`,
  `we.ui.input(title, defaultValue)`, `we.ui.editor(title, initial)` дают
  доступ к UI-API TUI (диалоги требуют raw-режим TUI).

Go/Python-расширения получают объявленные в `permissions.secrets`
переменные окружения внутри песочницы; сеть включается только при
`permissions.net`. Зарегистрированные `commands` появляются как TUI-команды
`/<name>`; вызов отправляет `invoke` с `name = "command:<name>"` и
`arguments = {"args": [...]}`.

### Lua API

Файл входа Lua-расширения определяет глобальные функции жизненного цикла.
`register()` возвращает определения инструментов; `invoke(name, args)`
выполняет инструмент; `event(name, payload)` получает события жизненного
цикла; `shutdown()` освобождает ресурсы.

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

Доступны помощники `json.encode`/`json.decode`, `we.log`,
`we.permission(name)` и песочница стандартных библиотек string/table/math.
Регистрация дублирующихся имён инструментов или конфликтов со встроенными/MCP
инструментами пропускается с предупреждением.

### Протокол Go/Python JSON-RPC

Процессные расширения говорят построчным JSON-RPC 2.0 через stdin/stdout.
Каждый запрос содержит `jsonrpc`, `id`, `method` и `params`; каждый ответ —
`jsonrpc`, `id` и либо `result`, либо `error`. Stderr отбрасывается из
протокола и не должен содержать секретов.

| Метод | Параметры | Результат |
|---|---|---|
| `initialize` | `{name, protocol, permissions}` | `{name, protocol}` |
| `register` | `{}` | `{tools, commands, hooks}` |
| `invoke` | `{name, arguments}` | JSON-значение инструмента |
| `event` | `{name, payload}` | `{}` |
| `shutdown` | `{}` | `{}` |

Go-расширения должны предоставлять собранный исполняемый entry (например
`main`, собранный из `main.go`); Python-расширения используют системный
`python3` и entry-скрипт. `we ext test` собирает исходный код Go entry во
временный исполняемый файл, затем выполняет sandboxed smoke-проверки `initialize` и
`register`. Для структурированной диагностики используйте
`we ext lint --json`.

### События и хуки

Расширения объявляют имена хуков в `register()` (массив `hooks` для Lua,
`hooks` в результате process `register`). Поддерживаемые события жизненного
цикла: `agent_start`, `agent_end`, `tool_call`, `tool_execution_start`,
`tool_execution_end`, `tool_result`, `message_update` и `error`.
Lua-расширения получают их через `event(name, payload)`; Go/Python —
JSON-RPC запросом `event` с `{name, payload}`. Ошибки хуков изолированы и
не роняют ядро; хуки не расширяют права родителя.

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

MCP-серверы настраиваются отдельно через `we config mcp add` и предоставляют
инструменты как `mcp__<server>__<tool>` (direct) или через `tool_search` для
exposure `deferred` и `codemode`. MCP OAuth использует `we config mcp login`/`logout`.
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
- MCP-сервер: настройте
  `we config mcp add docs --url https://example.invalid/mcp --exposure deferred`,
  затем `we config mcp probe docs` и используйте `tool_search`.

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
