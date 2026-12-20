# FAQ — часто задаваемые вопросы / Frequently Asked Questions

| Поле | Значение |
|---|---|
| Файл | `FAQ.md` (корень проекта) |
| Версия | 0.0.1 |
| Дата | 2026-12-20 |
| Автор | Автор + AI-ассистент |
| Статус | ИНФОРМАТИВНЫЙ пользовательский артефакт; норматив — `doc/SPEC/` |
| Основание | требование Автора 2026-12-20, `REQ-DOC-032`, `AC-DOC-04` |

> Русская и английская версии в одном файле. Короткие ответы
> соответствуют поведению `we` 0.0.1; подробности — в руководстве по
> эксплуатации и SPEC.

## Русский

### 1. Что такое `we`?

`We Extend (we)` — лёгкий локальный ИИ-агент для терминала на Go:
один статический исполняемый файл (`CGO_ENABLED=0`), работа без
обязательных файлов конфигурации (zero-config), облачные и локальные
LLM, инструменты с правами и защитными механизмами, маскирование
секретов и персональных данных, CLI и TUI, расширения
(prompt/MCP/skill, Go, Lua, Python — по этапам).

### 2. Как установить `we` и сделать первый запуск?

Установка — скопировать собранный исполняемый файл `bin/we` в каталог
из `PATH`:

```bash
make build
cp bin/we ~/.local/bin/we
we --version
we --help
we tui
```

`we` работает на пустом `HOME` без файлов конфигурации; мастер
настройки в TUI или `we config wizard` создаёт их по желанию.

### 3. Где хранятся и в каком формате записываются файлы конфигурации?

По умолчанию — в `~/.we/` (`config.yaml`, `auth.yaml`,
`permissions.yaml`, `models.yaml`, `mcp.yaml`, `trust.yaml` и другие).
Основной формат — YAML, JSON допускается как второй вариант; проектные
ресурсы `.we/` требуют отдельного доверия. Комментарии ключей
сохраняются.

### 4. Как управлять конфигурацией без ручной правки?

CLI: `we config get/set/unset`, `we config wizard`, `we config model
add|edit`, `we models energy`, `we auth`. TUI: `/settings`, `/wizard`,
`/model`, `/theme`, `/permissions`, `/redaction`, `/energy`. Ручная
правка файла конфигурации также поддерживается; изменения применяются
командами или перезагрузкой (`/reload`).

### 5. Как подключить облачную и локальную модель?

Облачные ключи задаются через `we auth` или переменные окружения
(секреты не записываются в файл конфигурации). Для локальной модели
укажите endpoint (например, Ollama `http://localhost:11434` или
OpenAI-совместимый сервер) в `we config wizard`/`we config`, затем
выберите модель вида `provider/model[:thinking]` через `we models` или
`/model`.

### 6. Почему команда или инструмент не выполняется?

По умолчанию действует режим прав `chat`: без явного разрешения ничего
не запускается. Подтвердите действие (`once`/`session`/`project`) или
настройте правила через `we permissions`/`/permissions`. Для полного
доступа на один запуск есть `--full-access`/`--yolo` (CLI) и
`/full-access` (TUI), но защитные ограничения и внешняя политика
сохраняются.

### 7. Что такое директивы `read-all` и `all`?

Короткие имена для выдачи прав: `read-all` разрешает чтение
(`read`/`grep`/`find`/`ls`) на файлы и подкаталоги `**`, `all` — все
встроенные инструменты на `**`. Используются в `we permissions
read-all|all`, `allow|deny|revoke read-all|all`, `/permissions
read-all|all`; отзыв — теми же командами. Режимы-алиасы:
`read-all` → `ask`, `all` → `full-access`.

### 8. Как защищаются секреты и персональные данные?

Маскирование включено по умолчанию: секреты, токены, пароли, email,
URL, ФИО, СНИЛС/ИНН, username, абсолютные пути и пользовательские теги
маскируются перед отправкой в LLM и восстанавливаются в ответе/перед
вызовами инструментов. Vault остаётся локально; сессии и логи хранят
маскированный текст. Управление — `we redaction` и `/redaction`,
предпросмотр — `we run --preview-request`.

### 9. Как сохраняются и продолжаются сессии?

История хранится в JSONL. `-c`/`--continue` продолжает последнюю
сессию, `--session <id>` выбирает сессию, `--no-session` отключает
сохранение; `we session` и TUI-селектор позволяют работать с деревом
сессий, форками и сжатием контекста.

### 10. Как работают расширения?

Поддерживаются prompt-шаблоны, MCP-серверы, навыки `SKILL.md` и
процессные рантаймы Go/Lua/Python с манифестом и правами
(capability-API). Установка, проверка и упаковка — `we ext ...`;
подробности — в руководстве автора расширений RU/EN
[`doc/manual/extensions.ru.md`](doc/manual/extensions.ru.md).

### 11. Как диагностировать проблему?

Запустите `we doctor` — проверка конфигурации, провайдеров, прав и
расширений без вывода секретов. Проверьте коды возврата CLI (`0` —
успех, `1` — ошибка выполнения, `2` — ошибка использования), логи и
`we --help`. Для воспроизведения без отправки запроса используйте
`--preview-request`.

### 12. Есть ли телеметрия, платные барьеры или обязательные сервисы?

Нет. `we` не собирает и не отправляет телеметрию, не требует
аккаунта/регистрации и платного доступа; лицензия MIT. Облачные
провайдеры используются только по вашему выбору и с вашими ключами.

### 13. Где искать подробную документацию?

- Руководство по эксплуатации: [`doc/manual/guide.ru.md`](doc/manual/guide.ru.md)
- Руководство автора расширений: [`doc/manual/extensions.ru.md`](doc/manual/extensions.ru.md)
- Справочник man: [`doc/man/we.ru.1`](doc/man/we.ru.1)
- Глоссарий: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- Спецификация: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Обзор проекта: [`README.md`](README.md)

## English

### 1. What is `we`?

`We Extend (we)` is a lightweight local AI agent for the terminal written
in Go: a single static executable file (`CGO_ENABLED=0`), zero-config
operation, cloud and local LLMs, tools with permissions and guardrails,
masking of secrets and personal data, CLI and TUI, and extensions
(prompt/MCP/skill, Go, Lua, Python — by stages).

### 2. How do I install and start `we`?

Install by copying the built executable file `bin/we` into a directory on
`PATH`:

```bash
make build
cp bin/we ~/.local/bin/we
we --version
we --help
we tui
```

`we` works with an empty `HOME` and no configuration files; create them
when needed with the TUI wizard or `we config wizard`.

### 3. Where and in which format are configuration files stored?

By default in `~/.we/` (`config.yaml`, `auth.yaml`, `permissions.yaml`,
`models.yaml`, `mcp.yaml`, `trust.yaml`, and others). YAML is the primary
format, JSON is the second format; project `.we/` resources require
explicit trust. Key comments are preserved.

### 4. How do I manage configuration without editing files by hand?

CLI: `we config get/set/unset`, `we config wizard`, `we config model
add|edit`, `we models energy`, `we auth`. TUI: `/settings`, `/wizard`,
`/model`, `/theme`, `/permissions`, `/redaction`, `/energy`. Manual
edits of the configuration file are also supported; changes apply via
commands or `/reload`.

### 5. How do I connect a cloud or local model?

Set cloud keys with `we auth` or environment variables (secrets are not
written to the configuration file). For a local model, set the endpoint
(for example Ollama `http://localhost:11434` or an OpenAI-compatible
server) in `we config wizard`/`we config`, then select a model as
`provider/model[:thinking]` through `we models` or `/model`.

### 6. Why is a command or tool not running?

The default permission mode is `chat`: nothing runs without explicit
approval. Approve a call (`once`/`session`/`project`) or configure rules
with `we permissions`/`/permissions`. One-step full access is available
via `--full-access`/`--yolo` (CLI) and `/full-access` (TUI), while
guardrails and managed policy still apply.

### 7. What are the `read-all` and `all` directives?

Short permission names: `read-all` grants read tools
(`read`/`grep`/`find`/`ls`) on files and subdirectories `**`, `all`
grants all built-in tools on `**`. Use them in `we permissions
read-all|all`, `allow|deny|revoke read-all|all`, `/permissions
read-all|all`; revoke with the same commands. Mode aliases: `read-all`
→ `ask`, `all` → `full-access`.

### 8. How are secrets and personal data protected?

Masking is enabled by default: secrets, tokens, passwords, email, URLs,
full names, SNILS/INN, usernames, absolute paths, and custom tags are
masked before sending to an LLM and restored in the response/before tool
calls. The vault stays local; sessions and logs keep masked text. Manage
it with `we redaction` and `/redaction`; preview with `we run
--preview-request`.

### 9. How are sessions saved and continued?

History is stored as JSONL. `-c`/`--continue` continues the latest
session, `--session <id>` selects a session, `--no-session` disables
saving; `we session` and the TUI selector support the session tree,
forks, and context compaction.

### 10. How do extensions work?

Supported: prompt templates, MCP servers, `SKILL.md` skills, and
process runtimes Go/Lua/Python with a manifest and capabilities. Install,
lint, and package with `we ext ...`; see the extension author guide
RU/EN [`doc/manual/extensions.en.md`](doc/manual/extensions.en.md).

### 11. How do I diagnose a problem?

Run `we doctor` to check configuration, providers, permissions, and
extensions without printing secrets. Check CLI exit codes (`0` — success,
`1` — runtime error, `2` — usage error), logs, and `we --help`. Use
`--preview-request` to reproduce without sending a request.

### 12. Is there telemetry, a paywall, or a mandatory service?

No. `we` collects and sends no telemetry, requires no account or paid
access, and is MIT-licensed. Cloud providers are used only by your
choice and with your keys.

### 13. Where can I find detailed documentation?

- Operating manual: [`doc/manual/guide.en.md`](doc/manual/guide.en.md)
- Extension author guide: [`doc/manual/extensions.en.md`](doc/manual/extensions.en.md)
- Man pages: [`doc/man/we.1`](doc/man/we.1)
- Glossary: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- Specification: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Project overview: [`README.en.md`](README.en.md)
