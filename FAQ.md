# FAQ — часто задаваемые вопросы / Frequently Asked Questions

| Поле | Значение |
|---|---|
| Файл | `FAQ.md` (корень проекта) |
| Версия | 0.0.2 |
| Дата | 2026-12-20 |
| Автор | Автор + AI-ассистент |
| Статус | ИНФОРМАТИВНЫЙ пользовательский артефакт; норматив — `doc/SPEC/` |
| Основание | требование Автора 2026-12-20, `REQ-DOC-032`, `AC-DOC-04` |

> Русская и английская версии в одном файле. Короткие ответы
> соответствуют поведению `we` 0.0.2; подробности — в руководстве по
> эксплуатации и SPEC.

## Русский

### 1. Как начать работать?

Установите `we` (вопрос 3), затем откройте доступ к облачной
или локальной модели одним из трёх способов и опишите задачу в TUI или
через `we run "<промпт>"`:

- **TUI-мастер:** запустите `we` и выполните `/models` — мастер спросит
  провайдера, API, base URL, модель, ключ (скрыто), цены и способности,
  проверит доступность и сохранит модель по умолчанию (`Enter` принимает
  предложенное значение, `Esc` отменяет шаг без записи).
- **CLI-команды:** `we models provider add <имя> --api <тип> --base-url
  <URL>`, `we models model add <провайдер> <модель> --tools`, ключ —
  `echo "$KEY" | we auth set --provider <имя> --api-key-stdin` (или
  переменная окружения), затем `we models default-model
  <провайдер>/<модель>`.
- **Правка файлов:** добавьте провайдера и модель в `~/.we/models.yaml`,
  ключ — в `~/.we/auth.yaml` (0600) или переменную окружения
  (`api-key-env`), проверьте `we config validate`.

Подробные примеры для `deepseek.com`, `opencode.ai` и локального сервера
(`bigpc`/`backpc`, адреса условные) — в руководстве по эксплуатации:
[`doc/manual/manual.ru.md`](doc/manual/manual.ru.md), раздел «Провайдеры и
модели».

### 2. Что такое `we`?

`We Extend (we)` — лёгкий локальный ИИ-агент для терминала на Go:
один статический исполняемый файл (`CGO_ENABLED=0`), работа без
обязательных файлов конфигурации (zero-config), облачные и локальные
LLM, инструменты с правами и защитными механизмами, маскирование
секретов и персональных данных, CLI и TUI, расширения
(prompt/MCP/skill, Go, Lua, Python — по этапам).

### 3. Как установить `we` и сделать первый запуск?

Установка — скопировать собранный исполняемый файл `bin/we` в каталог
из `PATH`:

```bash
make build
cp bin/we ~/.local/bin/we
we --version
we --help
we tui
```

`we` работает на пустом `HOME` без файлов конфигурации; интерактивное
дерево `/models` (команда `models`) или `we models add ...` создаёт их
по желанию.

### 4. Где хранятся и в каком формате записываются файлы конфигурации?

По умолчанию — в `~/.we/` (`config.yaml`, `auth.yaml`,
`permissions.yaml`, `models.yaml`, `mcp.yaml`, `trust.yaml` и другие).
Основной формат — YAML, JSON допускается как второй вариант; проектные
ресурсы `.we/` требуют отдельного доверия. Комментарии ключей
сохраняются.

### 5. Как управлять конфигурацией без ручной правки?

CLI: команды по файлам `we config|models|keys|mcp|permissions|trust|auth|redaction` — на TTY открывают дерево своего файла; `we <команда> <путь>` читает, `we <команда> <путь> <значение>` пишет, `we <команда> unset <путь>` сбрасывает; `we config show|validate|reload` (например, `we models add|edit|remove|list|energy|calibrate`). TUI: `/config`, `/models`, `/keys`, `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction`;
в TUI операции, требующие значение, не заводят в тупик: без аргументов
`/config unset` открывает выбор сбрасываемых листьев, `/auth set` и
`/auth login` — выбор провайдера, `/mcp add` спрашивает имя и endpoint,
`/mcp edit`/`/mcp remove` показывают существующие серверы,
`/permissions allow`/`/permissions deny` предлагают инструменты, а
`/permissions revoke` — существующие правила; `Esc` отменяет без записи;
`/model` переключает активную модель сессии (не значение по умолчанию).
Ручная правка файла конфигурации также поддерживается; изменения
применяются командами или перезагрузкой (`/reload`).

### 6. Как подключить облачную и локальную модель?

Облачные ключи задаются через
`we auth set --provider <имя> --api-key-stdin` или переменные
окружения (секреты не записываются в файл конфигурации). Для локальной
модели укажите endpoint (например, Ollama `http://localhost:11434` или
OpenAI-совместимый сервер) в `we models` (или
`we models add ...`), затем выберите модель вида
`provider/model[:thinking]` через `/model` (активная модель сессии) или
задайте значение по умолчанию
`we models default-model <ссылка>`.

### 7. Почему команда или инструмент не выполняется?

По умолчанию действует режим прав `chat`: без явного разрешения ничего
не запускается. Подтвердите действие (`once`/`session`/`project`) или
настройте правила через `we permissions`/команду `/permissions`.
Для полного доступа на один запуск есть `--full-access`/`--yolo` (CLI), а в
TUI — `/config permission-mode full-access` (с предупреждением),
но защитные ограничения и внешняя политика сохраняются.

### 8. Что такое директивы `read-all` и `all`?

Короткие имена для выдачи прав: `read-all` разрешает чтение
(`read`/`grep`/`find`/`ls`/`idx`) на файлы и подкаталоги `**`, `all` — все
встроенные инструменты на `**`. Используются в
`we permissions read-all|all`,
`allow|deny|revoke read-all|all` и команде `/permissions`; отзыв —
теми же командами. Режимы-алиасы: `read-all` → `ask`, `all` →
`full-access`.

### 9. Как замаскировать чувствительную информацию (телефон, логин, пароль, токен)?

По умолчанию действует политика `redaction.policy: ask`: перед отправкой
запроса в LLM проверяются кандидаты, и если они найдены, запрос не
отправляется до решения пользователя в меню в стиле approval (`m` —
замаскировать, `a` — отправить как есть, `d`/`Esc` — отменить; область
`1 once`/`2 session`/`3 project`/`4 global`; выбор `2/3/4` отключает
вопросы в области как `maskAll`/`sendAll`). Рабочий контекст (workspace и
пути внутри, публичные URL/домены, код, имена инструментов) не
маскируется и не спрашивается. Vault хранится только локально в памяти;
сессии/логи/аудит содержат маскированный текст.

Кандидаты: секреты/токены/пароли/ключи (включая JWT, Bearer/Basic, PEM),
логины/username, email, телефоны, ФИО, адреса, GPS-координаты, паспорт,
СНИЛС (контрольное число), ИНН (checksum), банковские реквизиты
(IBAN/БИК/счёт), банковские карты (Luhn), URL с credentials/секретными
параметрами, абсолютные пути вне workspace/домашнего каталога и значения,
помеченные тегом. Политику можно задать заранее:
`we config redaction.policy ask|mask|send` или
`we redaction policy ask|mask|send --scope project|user`; в
неинтерактивном режиме `ask` без approver'а отменяет отправку (fail-closed).

Чтобы явно скрыть значение в конкретном промпте (например, номер
телефона, логин/пароль прокси, токен или JWT), используйте inline-маркер
`#hide[...]`:

```text
Позвони #hide[+7 (926) 123-45-67] и используй #hide[my-login] для Jira
```

В LLM уходит обратимая подмена (тот же формат, но другое содержание —
для примера с телефоном/логином), а при возврате результата или перед
tool call подставляется исходное значение. `#hide[...]` работает и для
произвольного текста, и для авто-распознанных типов.

- Экранирование: `\#hide[мой-логин]` передаёт маркер буквально как
  `#hide[мой-логин]` без разбора маркера (авто-детекторы при этом
  продолжают работать); `\\` — литеральный `\`, `\]` — литеральная `]`
  внутри значения.
- Настройка: `prefix` по умолчанию `#hide[` (включая открывающую скобку),
  `close` — `]`, `escape` — `\`. Меняются в файле конфигурации
  (`redaction.markers.{enabled,prefix,as-is-prefix,close,escape}`) или через дерево
  `we config redaction.markers.<поле> <значение>` (в TUI —
  `/config redaction.markers.<поле> <значение>`); статус и
  предпросмотр — `we redaction status|preview ...`.
  `#[...]` доступно через `prefix: "#["`, но конфликтует с атрибутами
  Rust — по умолчанию не используется.
- Отключение маскирования: `#as-is[текст]` передаёт заключённый текст в
  LLM буквально (без ограничителей маркера) и отключает авто-детекторы,
  теги и inline-маркеры для этого вхождения; экранирование
  `\#as-is[...]` оставляет конструкцию буквально с работающими
  авто-детекторами, `]` и `\` — литеральные `]` и `\`; работает при
  `redaction.markers.enabled: true`; префикс маркера настраивается `redaction.markers.as-is-prefix` (по умолчанию `#as-is[`); для постоянного исключения
  используйте `redaction.allowlist`; не применяйте к недоверенному
  тексту.
- Стиль подмены: `redaction.style: surrogate` (по умолчанию —
  формат-сохраняющая обратимая подмена с валидными контрольными суммами)
  или `placeholder` (аварийный fallback — opaque обратимые токены, старые
  сессии); переключается в файле конфигурации или
  `we config redaction.style placeholder|surrogate`.
- Guard «изобретённых» surrogate-значений: `redaction.surrogate-guard: auto|off|warn|reject`
  (по умолчанию `auto`); для `write`/`edit`/`bash` синтетические пути
  `redacted-...` и `.invalid`-домены не из vault оцениваются по корреляции
  с выданными модели значениями (0–100% вероятности изобретения): при >=80%
  вызов отклоняется без исполнения, ниже — предупреждение и исполнение;
  `warn` только предупреждает, `reject` отклоняет все такие вызовы, `off`
  отключает guard. Точные выданные значения не считаются изобретёнными.
- Своя библиотека шаблонов: `we redaction templates > my.yaml` печатает
  встроенную библиотеку (YAML с комментариями), файл можно править
  (добавить шаблон, `disabled: true`, удалить) и подключить через
  `we config redaction.libraries <путь>`; словари —
  `redaction.dictionaries`. Формат описан в руководстве (приложение B).
- Политика: `we config redaction.policy ask|mask|send` (при
  `send` — предупреждение и запись в аудит);
  `we redaction reset --scope project|user` сбрасывает решение.
  В TUI `/redaction policy` печатает эффективную политику,
  `/redaction policy ask|mask|send` открывает выбор области
  `session|project|global` (`TAB`/стрелки/`Enter`; `Esc` — отмена
  без записи), явная форма с областью применяется сразу.
- Предпросмотр: `we redaction preview "..."`,
  `we run --preview-request ...` (в TUI — `/preview-request ...`) — без
  отправки запроса провайдеру.
- Управление тегами/типами/исключениями: `redaction.tags`,
  `redaction.entities`, `redaction.allowlist` (в дереве —
  `redaction.*`); `we redaction status`.

### 10. Как сохраняются и продолжаются сессии?

История хранится в JSONL. `-c`/`--continue` продолжает последнюю
сессию, `--session <id>` выбирает сессию, `--no-session` отключает
сохранение; `we session` и TUI-селектор позволяют работать с деревом
сессий, форками и сжатием контекста.

### 11. Как работают расширения?

Поддерживаются prompt-шаблоны, MCP-серверы, навыки `SKILL.md` и
процессные рантаймы Go/Lua/Python с манифестом и правами
(capability-API). Установка, проверка и упаковка — `we ext ...`;
подробности — в руководстве автора расширений RU/EN
[`doc/manual/extensions.ru.md`](doc/manual/extensions.ru.md).

### 12. Как диагностировать проблему?

Запустите `we doctor` — проверка конфигурации, провайдеров, прав и
расширений без вывода секретов. Проверьте коды возврата CLI (`0` —
успех, `1` — ошибка выполнения, `2` — ошибка использования), логи и
`we --help`. Для воспроизведения без отправки запроса используйте
`--preview-request`.

### 13. Есть ли телеметрия, платные барьеры или обязательные сервисы?

Нет. `we` не собирает и не отправляет телеметрию, не требует
аккаунта/регистрации и платного доступа; лицензия MIT. Облачные
провайдеры используются только по вашему выбору и с вашими ключами.

### 14. Где искать подробную документацию?

- Руководство по эксплуатации: [`doc/manual/manual.ru.md`](doc/manual/manual.ru.md)
- Руководство автора расширений: [`doc/manual/extensions.ru.md`](doc/manual/extensions.ru.md)
- Справочник man: [`doc/man/we.ru.1`](doc/man/we.ru.1)
- Глоссарий: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- Спецификация: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Обзор проекта: [`README.md`](README.md)

### 15. Как настроить HTTP или SOCKS5 прокси?

Прокси задаются глобально (`http-proxy` в `config.yaml`), для провайдера
(`proxy` у `providers.<name>`) или для отдельной модели (`proxy` у модели);
приоритет: модель > провайдер > глобальный. Форматы:
`http://user:password@host:port` или `socks5://user:password@host:port`
(логин/пароль необязательны для анонимного прокси; порт по умолчанию —
3128 для HTTP и 1080 для SOCKS5). Настройка доступна через
`we config http-proxy ...`,
`we models add|edit --proxy ...` (или `--provider-proxy`),
`we models provider add|edit ... --proxy`,
`we models model edit ... --proxy` и TUI `/config`/`/models`
или `config`) с подсказками форматов.

### 16. Как включить веб-поиск?

В `we` веб-поиск встроен в базовый Go-код (это не отдельное расширение) и
по умолчанию при старте выключен, чтобы не расходовать токены на
неиспользуемые инструменты. В TUI выполните `/web on` — включатся
`web_search` (поиск) и `web_fetch` (чтение http/https-страницы как текста)
для текущей сессии; `/web off` выключает их. Новая сессия/запуск снова
начинаются с выключенным состоянием.

Поиск работает без API-ключей (DuckDuckGo HTML; при наличии настроенного
локального SearXNG может использоваться он). Включение инструментов не
отменяет права и подтверждения: запросы к сети по-прежнему подчиняются
режиму прав (`chat` по умолчанию), `--offline`, прокси/`NO_PROXY` и
маскированию. `web_fetch` читает только http/https и текстовый контент;
приватные и служебные адреса запрещены по умолчанию. В CLI инструменты
можно явно включить флагом `--tools +web_search,+web_fetch`.

### 17. Как искать по репозиторию без grep?

Индекс рабочего пространства строят внешние расширения-провайдеры
(эталонные — `extensions/index-*`: Go, C/C++, Rust, Lua, C#, JS/TS, Bash,
Python, Markdown/TXT/man). Установите и включите нужные (`we ext pack
extensions/index-go`, `we ext install <пакет> --yes`, `we ext enable
index-go`); без включённого провайдера `we idx` печатает диагностику и
завершается с кодом 1, а read-only инструмент агента `idx` не
регистрируется. С активным провайдером работают `we idx search <текст>`,
`we idx sym <имя>`, `we idx refs <имя>`, `we idx file <путь>`,
`we idx map`, `we idx docs`, а другие агенты подключаются через stdio
MCP-мост `we idx mcp`. Каждый провайдер держит приватную базу SQLite вне
git в `$WEIDX_STORE_DIR` или `~/.cache/we-idx/<root-hash>/<provider>.sqlite`
(каталог 0700, файл 0600; квота — ключ `index.quota-mb` (по умолчанию 64
МиБ, 1..8192), `WEIDX_QUOTA_MB` приоритетнее ключа; порядок провайдеров —
`index.priority`, `index.disabled` оставляет провайдера отключённым) и обновляет её по содержимому допустимых файлов перед каждым
запросом; `make index` пересобирает только статические карты `doc/ai/index/`
детерминированным генератором, а `we idx build --maps` требует активного
провайдера. Симлинки, двоичные файлы и секретные имена не индексируются;
секретоподобные значения редактируются в выводе. `we idx export` печатает
JSON-снимок: до `--limit` записей на провайдера (`truncated` — записей
больше), производные представления `refs`/`map` в снимок не входят. В TUI
те же подкоманды выполняются через фасад: `/idx
build|check|stats|search|sym|refs|file|map|docs|export [args]` (вывод — в
транскрипте; `/idx mcp` — только CLI, мост — `we idx mcp`).

### 18. Что такое пикер субагентов и как им пользоваться?

Пикер субагентов — dock-список субагентов текущего хода в области
редактора TUI. Открывается `Alt+A` (`app.subagent.picker`) или кликом по
бейджу `sub:` в футере; заголовок `subagents> <i>/<N>` показывает позицию
и число субагентов, подсказка `select subagent (type number or 0 cancel):`
— доступные клавиши. `Up/Down` (или `k`/`j`) и цифры `1..9` выбирают
элемент, `Enter` открывает read-only вкладку наблюдения, `0`, `Esc` и
`Ctrl+C` закрывают пикер. Список живой: статусы и метрики обновляются на
месте, а на узком терминале строки усекаются с `…`, не переносясь.
Подробности — в руководстве по эксплуатации,
[`doc/manual/manual.ru.md`](doc/manual/manual.ru.md), раздел «Пикер
субагентов».

## English

### 1. How do I get started?

Install `we` (question 3), then give it access to a cloud or
local model in one of three ways and describe the task in the TUI or via
`we run "<prompt>"`:

- **TUI wizard:** start `we` and run `/models` — the wizard asks for the
  provider, API, base URL, model, key (hidden), pricing and capabilities,
  probes reachability and saves the default model (`Enter` accepts the
  suggested value, `Esc` cancels the step without writing).
- **CLI commands:** `we models provider add <name> --api <type> --base-url
  <URL>`, `we models model add <provider> <model> --tools`, the key via
  `echo "$KEY" | we auth set --provider <name> --api-key-stdin` (or an
  environment variable), then `we models default-model <provider>/<model>`.
- **Editing files:** add the provider and model to `~/.we/models.yaml` and
  the key to `~/.we/auth.yaml` (0600) or an environment variable
  (`api-key-env`); check with `we config validate`.

Detailed examples for `deepseek.com`, `opencode.ai` and a local server
(`bigpc`/`backpc`, addresses are placeholders) are in the operating manual:
[`doc/manual/manual.en.md`](doc/manual/manual.en.md), section "Providers and
models".

### 2. What is `we`?

`We Extend (we)` is a lightweight local AI agent for the terminal written
in Go: a single static executable file (`CGO_ENABLED=0`), zero-config
operation, cloud and local LLMs, tools with permissions and guardrails,
masking of secrets and personal data, CLI and TUI, and extensions
(prompt/MCP/skill, Go, Lua, Python — by stages).

### 3. How do I install and start `we`?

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
when needed with the interactive `/models` tree or
`we models add ...`.

### 4. Where and in which format are configuration files stored?

By default in `~/.we/` (`config.yaml`, `auth.yaml`, `permissions.yaml`,
`models.yaml`, `mcp.yaml`, `trust.yaml`, and others). YAML is the primary
format, JSON is the second format; project `.we/` resources require
explicit trust. Key comments are preserved.

### 5. How do I manage configuration without editing files by hand?

CLI: per-file commands `we config|models|keys|mcp|permissions|trust|auth|redaction`
(on a TTY the tree of the file opens; `we <command> <path>` reads,
`we <command> <path> <value>` writes, `we <command> unset <path>` resets),
`we config show|validate|reload` (for example,
`we models add|edit|remove|list|energy|calibrate`). TUI: `/config`,
`/models`, `/keys`, `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction`;
in the TUI operations that need a value never dead-end: a bare `/config
unset` opens the picker of resettable leaves, `/auth set` and `/auth login`
open the provider picker, `/mcp add` asks for the name and endpoint,
`/mcp edit`/`/mcp remove` list the existing servers, `/permissions allow`/
`/permissions deny` offer the tools, and `/permissions revoke` lists the
existing rules; `Esc` cancels without writing;
`/model` switches the active session model (not the default). Manual edits
of the configuration file are also supported; changes apply via commands or
`/reload`.

### 6. How do I connect a cloud or local model?

Set cloud keys with
`we auth set --provider <name> --api-key-stdin` or environment
variables (secrets are not written to the configuration file). For a local
model, set the endpoint (for example Ollama `http://localhost:11434` or an
OpenAI-compatible server) in `we models` (or
`we models add ...`), then select a model as
`provider/model[:thinking]` through `/model` (active session model) or set
the default with `we models default-model <ref>`.

### 7. Why is a command or tool not running?

The default permission mode is `chat`: nothing runs without explicit
approval. Approve a call (`once`/`session`/`project`) or configure rules
with `we permissions` / the `/permissions` command. One-step
full access is available via `--full-access`/`--yolo` (CLI) or in the TUI
with `/config permission-mode full-access` (with a warning),
while guardrails and managed policy still apply.

### 8. What are the `read-all` and `all` directives?

Short permission names: `read-all` grants read tools
(`read`/`grep`/`find`/`ls`/`idx`) on files and subdirectories `**`, `all`
grants all built-in tools on `**`. Use them in
`we permissions read-all|all`,
`allow|deny|revoke read-all|all` and the `/permissions` command;
revoke with the same commands. Mode aliases: `read-all` → `ask`, `all` →
`full-access`.

### 9. How do I mask sensitive information (phone, login, password, token)?

The default policy is `redaction.policy: ask`: before an LLM request,
candidates are checked, and when any are found the request is not sent until
the user decides in the approval-style menu (`m` — mask, `a` — send as is,
`d`/`Esc` — cancel; scope `1 once`/`2 session`/`3 project`/`4 global`;
choosing `2/3/4` disables further questions in that scope as
`maskAll`/`sendAll`). Operational context (workspace and paths inside it,
public URLs/domains, code, tool names) is neither masked nor questioned. The
vault stays local in memory; sessions/logs/audit keep masked text.

Candidates: secrets/tokens/passwords/keys (including JWT, Bearer/Basic,
PEM), logins/usernames, email, phones, full names, addresses, GPS
coordinates, passports, SNILS (checksum), INN (checksum), bank details
(IBAN/BIK/account), bank cards (Luhn), URLs with credentials/secret
parameters, absolute paths outside the workspace/home directory, and
custom-tagged values. Set the policy in advance with
`we config redaction.policy ask|mask|send` or
`we redaction policy ask|mask|send --scope project|user`; non-interactive
`ask` without an approver cancels sending (fail-closed).

To explicitly hide a value in a particular prompt (for example a phone
number, proxy login/password, token, or JWT), use the inline marker
`#hide[...]`:

```text
Call #hide[+7 (926) 123-45-67] and use #hide[my-login] for Jira
```

The LLM receives a reversible substitution (same format, different
content, for phone/login examples), and the original value is restored on
return and before tool calls. `#hide[...]` works for arbitrary text and
recognized sensitive types.

- Escaping: `\#hide[my-login]` sends the literal marker
  `#hide[my-login]` without interpreting it (auto-detectors still run for
  the content); `\\` is a literal `\`, `\]` is a literal `]` inside a
  value.
- Configuration: default `prefix` is `#hide[` (including the opening
  bracket), `close` is `]`, `escape` is `\`. They can be changed in the
  configuration file (`redaction.markers.{enabled,prefix,as-is-prefix,close,escape}`) or
  through the tree with
  `we config redaction.markers.<field> <value>` (in the TUI:
  `/config redaction.markers.<field> <value>`); status and
  preview are available via `we redaction status|preview ...`.
  `#[...]` is available via `prefix: "#["` but conflicts with Rust
  attributes, so it is not the default.
- Disabling redaction: `#as-is[text]` sends the enclosed text to the LLM
  literally (without the marker delimiters) and disables auto-detectors,
  tags and inline markers for this occurrence; escaping `\#as-is[...]`
  keeps the construction literal with auto-detectors still running, `]`
  and `\` are literal `]` and `\`; active when
  `redaction.markers.enabled: true`; the marker prefix is configured by `redaction.markers.as-is-prefix` (default `#as-is[`); use `redaction.allowlist` for a
  persistent exception; do not use for untrusted text.
- Substitution style: `redaction.style: placeholder` (default — opaque
  reversible tokens) or `surrogate` (format-preserving reversible
  substitution); switch in the configuration file or with
  `we config redaction.style placeholder|surrogate`.
- Invented-surrogate guard: `redaction.surrogate-guard: auto|off|warn|reject`
  (default `auto`); unresolved synthetic paths/`.invalid` domains in
  `write`/`edit`/`bash` are correlated with issued values (0–100% invention
  probability): >=80% rejects the call without execution, lower warns and
  executes; `warn` only warns, `reject` denies all such calls, `off` disables
  the guard.
- Policy: `we config redaction.policy ask|mask|send` (`send`
  prints a warning and records an audit entry);
  `we redaction reset --scope project|user` clears a decision. In
  the TUI, `/redaction policy` prints the effective policy and
  `/redaction policy ask|mask|send` opens the
  `session|project|global` scope picker (`TAB`/arrows/`Enter`; `Esc`
  cancels without writing); the explicit scoped form applies at once.
- Preview: `we redaction preview "..."`,
  `we run --preview-request ...` (in the TUI: `/preview-request ...`) —
  without sending to the provider.
- Tags/types/exclusions: `redaction.tags`, `redaction.entities`,
  `redaction.allowlist` (tree leaves `redaction.*`);
  `we redaction status`.

### 10. How are sessions saved and continued?

History is stored as JSONL. `-c`/`--continue` continues the latest
session, `--session <id>` selects a session, `--no-session` disables
saving; `we session` and the TUI selector support the session tree,
forks, and context compaction.

### 11. How do extensions work?

Supported: prompt templates, MCP servers, `SKILL.md` skills, and
process runtimes Go/Lua/Python with a manifest and capabilities. Install,
lint, and package with `we ext ...`; see the extension author guide
RU/EN [`doc/manual/extensions.en.md`](doc/manual/extensions.en.md).

### 12. How do I diagnose a problem?

Run `we doctor` to check configuration, providers, permissions, and
extensions without printing secrets. Check CLI exit codes (`0` — success,
`1` — runtime error, `2` — usage error), logs, and `we --help`. Use
`--preview-request` to reproduce without sending a request.

### 13. Is there telemetry, a paywall, or a mandatory service?

No. `we` collects and sends no telemetry, requires no account or paid
access, and is MIT-licensed. Cloud providers are used only by your
choice and with your keys.

### 14. Where can I find detailed documentation?

- Operating manual: [`doc/manual/manual.en.md`](doc/manual/manual.en.md)
- Extension author guide: [`doc/manual/extensions.en.md`](doc/manual/extensions.en.md)
- Man pages: [`doc/man/we.1`](doc/man/we.1)
- Glossary: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- Specification: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Project overview: [`README.en.md`](README.en.md)

### 15. How do I configure an HTTP or SOCKS5 proxy?

Proxies can be set globally (`http-proxy` in `config.yaml`), per provider
(`proxy` under `providers.<name>`) or per model (`proxy` on the model);
priority: model > provider > global. Formats:
`http://user:password@host:port` or `socks5://user:password@host:port`
(login/password are optional for anonymous proxies; default ports are
3128 for HTTP and 1080 for SOCKS5). Configure via
`we config http-proxy ...`,
`we models add|edit --proxy ...` (or `--provider-proxy`),
`we models provider add|edit ... --proxy`,
`we models model edit ... --proxy`, or the TUI `/config`/`/models` trees
with format hints.

### 16. How do I enable web search?

In `we`, web search is built into the core Go code (not a separate extension)
and is off by default at startup so unused tools do not consume tokens. In
the TUI run `/web on` to enable `web_search` (search) and `web_fetch` (fetch
an http/https page as readable text) for the current session; `/web off`
disables them. A new session/start begins with them disabled again.

Search works without API keys (DuckDuckGo HTML; a configured local SearXNG
endpoint may be used). Enabling the tools does not bypass permissions or
approvals: network requests still follow the permission mode (`chat` by
default), `--offline`, proxy/`NO_PROXY`, and masking. `web_fetch` accepts
only http/https and textual content; private and service addresses are
refused by default. In the CLI you can enable the tools explicitly with
`--tools +web_search,+web_fetch`.

### 17. How do I search the repository without grep?

The workspace index is built by external index provider extensions (reference
providers in `extensions/index-*`: Go, C/C++, Rust, Lua, C#, JS/TS, Bash,
Python, Markdown/TXT/man). Install and enable the providers you need
(`we ext pack extensions/index-go`, `we ext install <pack> --yes`,
`we ext enable index-go`); without an enabled provider `we idx` prints a
diagnostic and exits 1, and the read-only `idx` agent tool is not registered.
With an active provider use `we idx search <text>`, `we idx sym <name>`,
`we idx refs <name>`, `we idx file <path>`, `we idx map`, `we idx docs`, and
other agents connect through the stdio MCP bridge `we idx mcp`. Each provider
keeps its private SQLite database outside git under `$WEIDX_STORE_DIR` or
`~/.cache/we-idx/<root-hash>/<provider>.sqlite` (directory 0700, file 0600;
quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB`,
which wins over the key; provider order via `index.priority`, `index.disabled`
keeps a provider disabled) and refreshes it
from allowed file content before every query; `make index` rebuilds only the
static `doc/ai/index/` maps with the deterministic generator, and `we idx
build --maps` requires an active provider. Symlinks, non-text files and
secret-like names are not indexed; secret-like values are redacted in output.
`we idx export` prints a JSON snapshot with up to `--limit` records per
provider (`truncated` when more exist); derived `refs`/`map` views are not
part of it. In the TUI the same subcommands run through the facade with
`/idx build|check|stats|search|sym|refs|file|map|docs|export [args]` (output
in the transcript; `/idx mcp` is CLI-only and the bridge is `we idx mcp`).

### 18. What is the subagents picker and how do I use it?

The subagents picker is a dock list of the current turn subagents inside the
TUI editor area. Open it with `Alt+A` (`app.subagent.picker`) or by clicking
the `sub:` badge in the footer; the `subagents> <i>/<N>` header shows the
position and the number of subagents, and the `select subagent (type number
or 0 cancel):` hint lists the keys. `Up/Down` (or `k`/`j`) and the digits
`1..9` select an item, `Enter` opens the read-only observation tab, and `0`,
`Esc`, `Ctrl+C` close the picker. The list is live: statuses and metrics
update in place, and on a narrow terminal rows are truncated with `…`
instead of wrapping. Details: [`doc/manual/manual.en.md`](doc/manual/manual.en.md),
section "The subagents picker".
