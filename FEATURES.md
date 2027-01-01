# We Extend (we) — возможности и изюминки

| Поле | Значение |
|---|---|
| Версия | 0.0.2 |
| Дата | 2027-01-01 |
| Статус | презентация возможностей; норматив — `doc/SPEC/` |
| Лицензия | MIT |
| Среда | Linux (любой современный дистрибутив); Windows — кросс-сборка + Wine smoke (SKIP без wine); macOS — только планы |
| PDF | `FEATURES.pdf` (производный, отпечаток `FEATURES-SHA256`) |
| Основание | `D-28`, `REQ-DOC-030`; `IDEA.md`, `doc/SPEC/` |

> **Коротко.** `we` — лёгкий локальный ИИ-агент для терминала на Go:
> один статический исполняемый файл, zero-config, конфигурация YAML с полным
> управлением из CLI и TUI, облачные и локальные LLM, права по умолчанию
> `chat` с единым механизмом разрешений, обратимое маскирование
> секретов/PII/путей перед отправкой в LLM и отсутствие телеметрии.

## 1. Что такое `we`

В командной строке можно поручить `we` разовую задачу, а в терминальном
интерфейсе — продолжить диалог, выбрать модель и просмотреть изменения.
Например, попросите агента найти объявление функции, объяснить её работу
и предложить тест. Для навигации по коду и документации агент использует
встроенный индекс `we idx` (§2.10).

`we` — публичный пилот каркаса `ai-rnd` (`D-06`).

## 2. Изюминки и отличительные особенности

### 2.1. Ограничение прав по умолчанию (`I-19`, `D-23`/`D-24`, ADR-0009)

- **Zero-config = режим `chat`:** ни одно действие инструмента/команды/
  сети/расширения не выполняется без явного разрешения; в неинтерактивном
  режиме без подтверждения — fail-closed (`REQ-SEC-003`).
- **Явные подтверждения:** разово / до конца сессии / для проекта / отказ;
  проектные гранты — в пользовательском `~/.we/permissions.yaml` (0600) по
  каноническому пути workspace; репозиторий не может выдать себе права
  (`REQ-SEC-043`).
- **Единый механизм выдачи и отзыва:** одна схема/сервис, CLI
  `we permissions list|allow|deny|revoke|reset|mode` и команда TUI
  `/permissions`; просмотр источника правил.
- **Простой полный доступ:** `--full-access`/`--yolo`/`--auto` (CLI) или
  `/config permission-mode full-access` (TUI, с предупреждением) —
  любые полномочия без ритуалов и правки файлов конфигурации; отзыв/сброс —
  теми же командами и деревом `/config`.
- **Защитные механизмы:** запрет `su`/`sudo`/повышения привилегий, выхода
  за workspace (с symlink-канонизацией), записи в защищённые файлы конфигурации/
  правила/hooks/`Git`/CI/секреты; проверка полного shell invocation
  (деструктивные/сетевые команды, обфускация); санитизированное окружение;
  лимиты; аудит; план ОС-песочницы (`REQ-SEC-030..043`).
- **Отличие:** у pi нет встроенных approvals/sandbox (только trust и
  расширения); opencode имеет богатые permissions/policies, но
  default-политика разрешающая (`* allow`); codewhale близок по духу
  (approval/sandbox), но у `we` — центральный пользовательский store и
  единый default-chat + one-step full-access.

### 2.2. Обратимое маскирование чувствительных данных по умолчанию
(`I-20`, `D-25`, ADR-0010)

- **Политика `ASK` по умолчанию** (`redaction.policy: ask`): кандидаты —
  секреты/токены/пароли/приватные ключи, логины, username, email, телефоны,
  ФИО, адреса, GPS, паспорт, СНИЛС, ИНН, банковские реквизиты/карты, URL с
  credentials/секретными параметрами, пути вне workspace — выносятся на
  единое меню в стиле approval (`m`/`a`/`d`, область
  `once/session/project/global`, `maskAll`/`sendAll`) до отправки запроса;
  рабочий контекст (workspace/cwd, публичные URL/домены, код, имена
  инструментов, JSON-ключи, существующие токены) не маскируется и не
  спрашивается; `#hide[...]`/теги маскируются всегда (`REQ-SEC-044..047/050`,
  `AC-SEC-03/05`, ADR-0030).
- **Inline-маркеры:** `#hide[любой текст]` — принудительно скрыть значение
  (логин, пароль, токен, JWT, телефон и т.п.); `\#hide[...]` — передать
  маркер буквально без разбора; `prefix` (`#hide[`), `close` (`]`) и
  `escape` (`\`) настраиваются в файле конфигурации и команде
  `we config`/`/config` (путь `redaction.markers.*`, включая `as-is-prefix`).
- **Обратный маркер `#as-is[...]`:** отключает маскирование для
  заключённого текста (передаёт его в LLM буквально без ограничителей
  маркера, авто-детекторы/теги/маркеры внутри не применяются);
  экранирование `\#as-is[...]` передаёт конструкцию буквально с
  работающими авто-детекторами; `]`/`\` — литеральные `]`/`\`;
  префикс маркера настраивается `redaction.markers.as-is-prefix` (по умолчанию `#as-is[`); действует при `redaction.markers.enabled: true`; для постоянного
  исключения — `redaction.allowlist`; не для недоверенного текста.
- **Подстановки:** default `surrogate` — формат-сохраняющая обратимая подмена
  (телефон/email/путь/URL/карта/ИНН/СНИЛС/IBAN и др.) с валидными
  контрольными суммами и проверкой коллизий; `redaction.style: placeholder`
  — аварийный fallback (opaque обратимые токены); `redaction.surrogate-guard`
  (`auto|off|warn|reject`, default `auto`) оценивает вероятность изобретения
  моделью по корреляции с выданными значениями и при >= 80% отклоняет
  вызов `write`/`edit`/`bash` с выдуманными синтетическими путями или
  `.invalid`-доменами (иначе предупреждает; `warn`/`off` ослабляют guard).
- **Vault только локально/в памяти**; сессии/логи/аудит хранят
  маскированный текст; allowlist/теги/политика (`redaction.policy:
  ask|mask|send`, `we config redaction.policy send`,
  `/config redaction.policy send`) с предупреждением и аудитом;
  preview
  (`we redaction preview`, `/preview-request`,
  `we run --preview-request`) без отправки; escaping и inline-маркеры не
  отключают авто-детекторы.
- **Отличие:** у pi/opencode/Claude Code нет встроенного обратимого
  pseudonymization-слоя; codewhale делает model-bound credential masking и
  `/preview-request`; `we` расширяет это на PII/секреты/абсолютные пути/теги
  с явными inline-маркерами `#hide[...]`, escaping, двумя стилями
  подстановки и демаскированием на входе инструментов и ответе пользователю.

**Примеры по умолчанию.** Реальный вывод `redact.NewDefault()` (подстановка
`surrogate`, библиотека `we-embedded`; подробный отчёт — `redaction-demo`):

```text
До:
паспорт 45 06 123456, СНИЛС 112-233-445 95, телефон +7 (926) 123-45-67
почта alice@example.com, ключ sk-ant-abcdefghijklmnop1234567890
путь /home/alice/project/internal/main.go

После:
паспорт 58 95 060122, СНИЛС 739-709-899 77, телефон +7 (494) 934-31-48
почта fqjzq@qgnzkah.invalid, ключ sk-ant-ttmgoqfleheysoqz0851496221
путь /redacted-1-4699/redacted-2-6c7d/redacted-3-b50d/redacted-4-465e/redacted-5-df7e.go
```

Телефон, email, токен и путь меняются на суррогат той же формы; СНИЛС
сохраняет валидную контрольную сумму, пароль — длину и классы символов,
JWT — три base64url-сегмента, а `Unmask` возвращает исходный текст.

```text
Ручной inline-маркер (значение не распознано детектором):
До:    кодовое имя: #hide[project-codename]
После: кодовое имя: gocnloy-rdxkafel
```

```text
Обратный inline-маркер (redaction отключён для вхождения):
До:    #as-is[alice@example.com]
В LLM: alice@example.com
```

### 2.3. Zero-config и единый исполняемый файл (`I-01`, `I-07`, `D-02`, `D-18`)

- Установка = копирование `we` в `PATH`; работает без `~/.we`/`.we`,
  Node/Python venv и системных библиотек.
- YAML — формат по умолчанию для всех конфигурационных файлов; JSON —
  второй вариант (`D-26`); комментарии ключей — из go doc документации
  (`REQ-CFG-008/010`).
- `--genconf*`/`--mkconf`/`--updateconf`/`--backup`/`--showconf`/`--reset` и
  восемь команд по файлам состояния `we config|models|keys|mcp|permissions|
  trust|auth|redaction` (на TTY — интерактивное дерево файла; `<команда>
  <путь>` — чтение, `<команда> <путь> <значение>` — запись, `<команда> unset
  <путь>` — сброс; `show|validate|reload` у `config`); атомарная запись,
  сохранение комментариев/порядка/неизвестных ключей (yconf).

### 2.4. Полное управление конфигурацией из CLI и TUI (`I-07`, `D-27`)

- Любой ключ/секция/операция управляются эквивалентно из CLI
  (`we config|models|keys|mcp|permissions|trust|auth|redaction`: дерево
  файла, `<команда> <путь> [<значение>]`, `<команда> unset <путь>`,
  операции команд) и TUI (те же команды `/...` с выбором из списков,
  подсказками из go doc, валидацией, сохранением/отменой; полный цикл
  `TAB`/`Shift+Tab` с `(i/N)`, `Enter` — вход/применение, `Esc` —
  назад/отмена, фильтрация вводом), при сохранении ручной правки файла;
  изменения применяются «на лету» (`REQ-CFG-009`, `REQ-TUI-005`). Общий
  UI-независимый движок — `pkg/menu` (дерево/сессия/`TAB`/`View`/`Source`,
  stdlib-only).
- Качественный TUI: Escape/SGR-цвета и атрибуты (16/256/truecolor с
  fallback), встроенные цветовые схемы/темы (по образцу `cterm`: dark,
  light, gost, green-unix, youth, cyberpunk, dracula, gruvbox, nord,
  catppuccin, tokyo-night, one-dark, one-half, pi) и пользовательские
  YAML/JSON-темы, `theme` в дереве `/config` с предпросмотром; контроль
  контрастности всех встроенных тем — автотест семантических токенов
  (WCAG ≥3.0, для `rule`/линеек ≥4.5; `REQ-TUI-004/016/040`,
  `AC-TUI-02`).
- Вне дерева остаются действия сессий, активный выбор модели `/model`
  (через `pkg/menu`, без сохранения `default-model`), `/thinking`,
  `/scoped-models`, `/preview-request`, `/help`, `/debug`, `/search`,
  `/quit`/`/exit`, `/copy`, `/changelog`, `/reload`, сессии и расширения;
  `cdialog` — только опыт, не прямое использование.

### 2.5. Произвольное число провайдеров и моделей с разными API
(`I-08`, `D-20`, ADR-0008)

- Без жёсткого лимита: `providers`/`models`/`default-model`, ссылки
  `provider/model[:thinking]`; приёмка ≥4 API × ≥16 моделей.
- Встроенные адаптеры: Anthropic Messages (включая OpenCode Go),
  OpenAI-compatible (облако/локальные llama.cpp/Ollama/vLLM),
  Google Generative AI, Ollama.
- Секреты — только env/`~/.we/auth.yaml` (0600), не в файле конфигурации.
- HTTP и/или SOCKS5 прокси: глобально (`http-proxy`), для провайдера
  (`providers.<name>.proxy`) или модели (`providers.<name>.models.<id>.proxy`);
  приоритет модель > провайдер > глобальный; логин/пароль или анонимный
  доступ, порты по умолчанию HTTP 3128 и SOCKS5 1080; CLI/TUI-подсказки
  форматов; некорректные значения отклоняются без утечки пароля
  (`REQ-CFG-020`, `REQ-LLM-015`, `AC-CFG-10`).
- CLI и TUI-мастер эквивалентны; субагенты наследуют текущую модель или
  задают свою (`REQ-CFG-006/007`, `REQ-LLM-001`, `REQ-AGENT-003`).

### 2.6. Надёжный CLI и качественная справка (`D-22`, `REQ-CLI-005`)

- `-h/--h` — краткий flag-список; `-help/--help/help` — полная английская
  справка с описанием, командами, env, флагами и примерами.
- Man-страницы `we(1)` на русском и английском (`doc/man/`), включены в
  `make docs`/`make check`.
- Встроенный двуязычный (RU/EN) справочник `we handbook` — см. 2.13.
- Коды возврата 0/1/2, `--` и pass-through, единый диспетчер апплетов.

### 2.7. Честность и приватность (`I-13`, `REQ-SEC-025`)

- **Нет телеметрии.** `we` не собирает и не отправляет телеметрию,
  не выполняет скрытых сетевых запросов.
- Секреты не попадают в файл конфигурации/логи/argv/сессии; project trust для
  проектных ресурсов; fail-closed.

### 2.8. Расширяемость и паритет (этапы 3–5)

- **Встроенный веб-поиск и чтение страниц «из коробки»:** инструменты
  `web_search` (заголовки/URL/сниппеты) и `web_fetch` (читаемый текст
  http/https-страниц) входят в базовый Go-код, а не только в расширение;
  при старте/новой сессии по умолчанию выключены и не расходуют токены,
  включаются `/web on`, выключаются `/web off`; поиск без API-ключей
  (DuckDuckGo HTML, опционально локальный SearXNG), SSRF-защита, только
  http/https и текст, права/подтверждения, `--offline`, прокси/`NO_PROXY`
  и маскирование (`REQ-TOOL-004`, `REQ-SEC-049`, `AC-TOOL-001`,
  `ADR-0025`). У pi 1.10.0 это локальное внешнее расширение `web.ts`,
  у opencode `websearch`/`webfetch` встроены в ядро.
- Единая модель расширений: prompt/MCP/skill + Go/Lua/Python (Lua —
  pure-Go sandbox, Go/Python — JSON-RPC-процессы); capability/permissions,
  упаковка `.we-pack`, обмен, документация автора RU/EN (`REQ-EXT-*`);
  Lua API этап 1 (ядро и интеграции — `ADR-0068`/`ADR-0069`, `D-205`) и
  пилоты сообщества (`extensions/`).
- Субагенты/оркестрация разнородных LLM (облако+локально), лимиты и
  наблюдаемость (`REQ-AGENT-001/003`).
- Матрица и автоматический гейт паритета с pi/opencode (`REQ-COMPAT-001`).

### 2.9. Документация RU/EN и процесс с доказательствами

- IDEA/SPEC/планы/ADR/исследования/отчёты; код и сообщения — English,
  документация — RU+EN; `FEATURES.md`/`FEATURES.pdf` — краткий срез
  возможностей.
- Полностью ИИ-разработка с трассой IDEA→SPEC→план→тест→код→гейты;
  `make check` (scripts/scaffold/man/go/idea-check), `make docs`.

### 2.10. Многоязычная расширяемая система индексации исходного кода (`we idx`)

В проекте с библиотекой на Rust, интерфейсом на TypeScript и скриптами
на Bash можно искать объявления одной командой. `we idx` показывает путь
к файлу и диапазон строк. Агент может прочитать нужную функцию или раздел
руководства, не загружая весь проект в контекст модели.

```bash
we idx sym ParseConfig   # Где объявлен ParseConfig?
we idx refs ParseConfig  # В каких строках встречается это имя?
we idx docs              # Какие документы есть в проекте?
```

`refs` ищет буквальные упоминания, в том числе в комментариях. Совпадение
само по себе не означает вызов функции.

- **Десять языков в базовой поставке.** Для Go используется синтаксическое
  дерево (`go/parser`, `go/ast`), для C, C++, Rust, Lua, C#, JavaScript,
  TypeScript, Bash и Python — встроенные анализаторы на Lua. Индекс также
  включает разделы Markdown, TXT и man и карту пакетов Go. Код проекта
  не запускается. Внешний интерпретатор и отдельный сервер не нужны.
- **Новые языки без пересборки.** Например, провайдер
  [index-kotlin](extensions/index-kotlin/README.md) подключается как обычное
  расширение без пересборки `we`: после установки `we idx` распознаёт
  объявления в файлах `.kt` и `.kts`. Провайдеры объявляются манифестом
  расширения; формат — в
  [руководстве автора расширений](doc/manual/extensions.ru.md).
- **Выбор анализатора.** Пользовательский анализатор имеет приоритет.
  При ошибке `we` возвращается к встроенному анализатору, если он есть.
  Обработку Go, Markdown, TXT и man заменить нельзя. Анализаторы работают
  отдельно от обычных расширений, без доступа к файлам, сети и процессам.
- **Три интерфейса.** Одним индексом пользуются команда `we idx`,
  инструмент агента `idx` и клиенты MCP через `we idx mcp` (стандартные
  потоки ввода и вывода, без сетевого порта).
- **Автоматическое обновление.** Перед запросом `we` проверяет содержимое
  файлов, Git `HEAD` и версии анализаторов. При обычной правке повторно
  разбираются только изменённые файлы. Индекс хранится локально в SQLite
  вне репозитория. `we idx export` выводит совместимый снимок JSON v2.
- **Ограничения.** Символические ссылки, двоичные файлы и файлы с секретами
  исключаются из индекса. Контрольные пороги: сборка — до 2 с на 200 тыс.
  строк, кэш — до 5 МБ на 100 тыс. строк, p95 времени запроса внутри
  процесса — до 500 мс.

Основания: `D-127`, `D-278`, `D-279`, `D-289`, ADR-0038, ADR-0086,
ADR-0087, ADR-0090, `REQ-IDX-001..011`, `REQ-SEC-052`, `AC-IDX-001..005`.
Сравнение с другими агентами — в §7.5.

### 2.11. Lua API и пилоты расширений (2026-12-22/23, `ADR-0068`/`ADR-0069`)

- **Единый Lua API для популярных расширений pi/opencode:** хуки с
  результатом (`tool_call_before` — `pass`/`block`/`ask`), дополнения
  запроса (`input`/`context`/`session_before_compact` через
  `request_append`), контекст вызова (`ctx.session_id`/`workdir`/`timeout_ms`/
  `request_id`/`route`), branch-aware `we.session.state`, `we.storage` с
  `delete`/`list`/`namespace`, `we.model.list/current/select`,
  `we.ui.clearWidget`, событие `usage`.
- **Интеграции:** `we.exec.capture` без shell, `we.time`, типизированные
  `we.settings`; `we.logger.*` (ротация, маскирование, очередь 256);
  `permissions.net`/`net-ask`; HTTP(S)-клиент (`timeout_ms`, `max_bytes`,
  base64, управляемые редиректы) и сервер (`we.http.serve`, TLS, webhook,
  лимиты); WebSocket-клиент/сервер (`ws`/`wss`, subprotocols,
  permessage-deflate); SQLite (`we.db.*`, изолированные базы, квоты,
  authorizer); динамические провайдеры (`we.providers.register/remove`) и
  OAuth (`device_start`/`token`/`refresh`, неблокирующий browser PKCE
  `authorize_start`/`poll`/`cancel`).
- **Пилоты сообщества (`extensions/`):** `todo`, `plan-mode` (read-only
  режим), `handoff`, `guard` (guardrails), `git-checkpoint`, `git-commit`,
  `model-router`, `model-discovery`, `usage-status`, `prompt-rules`, `beep`,
  `conformance` (сквозная проверка Lua API); все проходят `make lua-check`.

### 2.12. TUI, системный промпт и наблюдаемость (2026-12-23)

- **Rich TUI:** inline-изображения (Kitty/iTerm2 с fallback), LaTeX и
  Mermaid в Unicode без внешних зависимостей, адаптивные Markdown-таблицы,
  soft-wrap и Unicode-ширина, копирование/вставка с учётом платформ,
  `-C/--workdir` и `/cd` со сменой проекта, закрытая история вкладок
  субагентов, 14 тем с проверкой контрастности.
- **Системный промпт:** секции `Tools`, `Project instructions`, `Skills`,
  `Model`, `Environment`, `Redaction` в порядке «стабильные → изменчивые»,
  экранирование и санитизация, детерминированный `Now` (`ADR-0055`).
- **Наблюдаемость:** структурированные журналы расширений с ротацией и
  маскированием, `request_id`/`route`, события `usage` для статус-виджетов,
  аудит/сессии без секретов; MCP-серверы браузеров Firefox/Chromium как
  внешние модули.

### 2.13. Встроенный справочник `we handbook` (2026-12-24, ADR-0072)

- **Всё о `we` в одном исполняемом файле:** двуязычный (RU/EN) справочник
  встроен (`//go:embed`) — zero-config, offline, версия совпадает с
  исполняемым файлом: компактные темы («что умеет», «что это и как работает», «как
  настроить», диагностика) + сгенерированный из реестров референс (CLI,
  TUI, футер, ключи конфигурации, клавиши, инструменты, события, манифест
  расширений, однострочные сигнатуры Lua/Go/Python API, `provides`) +
  полные руководства RU/EN как есть (manual, extensions,
  extension-user-guide, FAQ, FEATURES, README, ROADMAP, man); внутренние
  нормативы (`doc/SPEC`, `doc/ai`) не встраиваются.
- **CLI и TUI:** `we handbook` (список тем, тема, `search`,
  `manual|extensions|faq|features|readme|roadmap|man`, `full`/`all`,
  `export` в markdown/txt, `--lang ru|en`, `--json`); `/handbook` в TUI
  открывает в области транскрипта модальный read-only пейджер
  (markdown-рендер) с поиском и навигацией в стиле `less`: `/` — поиск,
  `Enter`/`n`/`N` — совпадения, `j`/`k`, `Space`/`b`, `g`/`G`, `q`/`Esc`
  — закрыть; автодополнение; `/help` указывает на `/handbook`.
- **LLM — только по запросу:** содержимое справочника не вставляется в
  system prompt; доступен read-only инструмент `handbook`
  (`list|search|read`, ограниченные результаты, без `full`/`export`) и
  тонкий скил `we-handbook` (в каталоге только имя/описание, тело
  читается по совпадению описания); отключаются штатными
  `--no-skills`/`--tools`/`--exclude-tools`; `/handbook` и
  `we handbook` в модель не отправляются.
- **Гейт и источник истины:** референс генерируется из реестров
  (`helpSpecs()`, `command_registry.go`, `docs_gen.go`, `keybindings.go`,
  `pkg/ext`), темы — `doc/handbook/{ru,en}/`; `make handbook-check` в
  `make check` проверяет покрытие инвентаря пользовательской поверхности,
  свежесть, RU/EN parity, ссылки, бюджет объёма, отсутствие жаргонизмов
  (термины по `doc/GLOSSARY.md`; единственное исключение — колонка
  «понимаемые разговорные формы» генерируемой темы «Термины») и
  внутренних нормативов/секретов; поиск понимает жаргонизмы пользователя
  (`бинарь`, `конфиг` и др.) через алиасы из таблицы глоссария, ответы
  используют нормативные термины.
- **Отличие:** у pi/opencode/Claude Code нет встроенного в исполняемый файл
  двуязычного справочника по всем возможностям с полными руководствами и
  API-индексом, доступного offline и вызываемого агентом по запросу.

### 2.14. Изображения в транскрипте: cterm, Kitty, iTerm2 и Markdown (2026-12-24, `D-234`, PLAN-0113)

- **Полноценные изображения в пределах транскрипта:** не только вложения
  пользователя (`@path`, файл из буфера обмена), но и картинки из Markdown
  (`![alt](src)` — локальные файлы, `file://`, `data:`-URI) и результаты
  инструментов. Размещение привязано к строке текста: листается и
  обрезается вместе с транскриптом, не перекрывает соседний текст;
  прокрутка/перенос/оверлеи/выделение учитывают занятые строки.
- **Графические терминалы:** поддержка определяется не только окружением,
  но и активным опросом терминала (Kitty graphics `a=q`, DA1/DA2,
  `CSI 16 t` — геометрия ячейки); протоколы — Kitty graphics (`ESC _G`),
  iTerm2 inline (`ESC ]1337;File=`) — по возможностям терминала: cterm,
  Kitty/Ghostty/WezTerm/Warp, iTerm2; масштабирование в ячейки с
  сохранением пропорций. Sixel-кодер в `we` не реализуется: sixel-терминалы
  без Kitty/iTerm2 остаются на текстовом fallback.
- **Работа без графики и без OSC:** на терминалах без поддержки
  (tmux/screen, dumb, неизвестный, без OSC) `we` работает штатно —
  выводится текстовая метка (`alt`, путь или `[image <mime>]`) без
  графических escape и без искажения вывода; OSC — желаемый, но не
  обязательный канал.
- **Markdown:** `![alt](src)` рендерится изображением при поддержке
  терминала и текстовой ссылкой/меткой иначе; сетевые URL не загружаются.
- **Статус:** реализовано (`D-234`, PLAN-0113, `REQ-TUI-011`,
  `REQ-TUI-017`, `IDEA.md` `I-23`); остаток — sixel-кодер и реальные
  терминалы Kitty/iTerm2 (ограничение `D-143`).

## 3. Базовые возможности (сводно)

| Возможность | Требования/решения | Статус 0.0.2 |
|---|---|---|
| CLI-диспетчер, `--help`/`--version`, `run`/`-p` | `REQ-CLI-001..005`, `D-14`, `D-22` | реализовано (help/man, run, команды по файлам состояния) |
| Конфигурация YAML (JSON второй), комментарии go doc, zero-config | `REQ-CFG-001..010`, `D-03`, `D-18`, `D-26`, `D-27` | YAML/JSON, команды CLI и TUI (§2.4), `confdocs-check` |
| Провайдеры/модели (≥4 API × ≥16 моделей) | `REQ-CFG-006/007`, `REQ-LLM-001`, `ADR-0008` | реализовано (4 адаптера, CLI `we models`) |
| HTTP/SOCKS5 прокси (глобально/провайдер/модель, авторизация/анонимно) | `REQ-CFG-020`, `REQ-LLM-015`, `AC-CFG-10`, `ADR-0024` | реализовано (`pkg/proxy`, конфигурация/CLI/TUI, тесты) |
| Инструменты read/write/edit/bash/grep/find/ls | `REQ-TOOL-001..003` | реализовано + guardrails |
| Многоязычный расширяемый индекс рабочего пространства (`we idx`, инструмент `idx`, `we idx mcp`), 10 языков + Markdown/TXT/man, Lua-анализаторы пользователя, SQLite, автоматическое обновление | `REQ-IDX-001..011`, `REQ-SEC-052`, `AC-IDX-001..005`, `ADR-0038/0039/0086/0087/0090`, `D-278`/`D-279`/`D-289` | реализовано (внешние провайдеры `extensions/index-*`, CLI/TUI-инструмент/MCP, `extensions/index-kotlin`; замеры и `QA-0055`/`QA-0107`) |
| Встроенные веб-поиск/чтение страниц (`web_search`, `web_fetch`), выкл. по умолчанию, `/web on` и `/web off` | `REQ-TOOL-004`, `REQ-SEC-049`, `AC-TOOL-001`, `ADR-0025` | реализовано (`internal/tools`, сессия `web-tools-state`, CLI/TUI, тесты; не расширение, базовый Go-код) |
| Права: chat default, approvals, `we permissions`, full-access | `REQ-SEC-003/004/030..043`, `D-24`, `ADR-0009` | реализовано: approval-режимы, guardrails, аудит; Linux `bwrap` для Go/Python; Seatbelt/Windows sandbox — после 0.0.1 |
| Маскирование секретов/PII/путей default-on (все типы, `#hide[...]`, escaping, placeholder/surrogate) | `REQ-SEC-044..047`, `D-25`, `D-71`, `ADR-0010/0017` | реализовано: ядро, дерево `redaction.*`, маркеры/escape, CLI/TUI-настройка, streaming-декодер |
| TUI (raw/line, `/config`, `/model`, `/preview-request`, `TAB`-дерево, rich-рендер) | `REQ-TUI-001..046`, `SPEC-T` | реализовано: палитра/темы, поиск, `/resume`/`/tree`, изображения, LaTeX, Mermaid, `/cd`, `/handbook`; проверки tmux/PTY |
| Встроенные темы TUI (14, включая `pi`) и контроль контрастности токенов | `REQ-TUI-004/016/040`, `AC-TUI-02` | реализовано: YAML/JSON-темы, автотест контраста ≥3.0 (`rule` ≥4.5) |
| Сессии JSONL (`-c`, `--session`, `--no-session`) | `REQ-SES-001`, `REQ-SES-003`, `AC-SES-001` | реализовано: resume/fork/clone/name/import/export/compact/tree, branch-aware состояние расширений; HTML-экспорт для браузера и устойчивый импорт (`--html`, встроенный payload; без файла CLI — stdout, TUI — `<id>.jsonl\|.html`; изображения — только JSONL) |
| Расширения prompt/MCP/skill/Go/Lua/Python | `REQ-EXT-*`, `REQ-MCP-001`, `REQ-SKILL-001` | реализовано: все рантаймы, `.we-pack`, Lua API этап 1 (`ADR-0068/0069`), conformance, пилоты сообщества |
| Субагенты/оркестрация, выбор модели субагентом | `REQ-AGENT-001/003`, `D-20` | реализовано: параллельные субагенты, лимиты/глубина/бюджеты, роли, наблюдаемость |
| Паритет/матрица с pi/opencode, пилот расширений | `REQ-COMPAT-001`, `AC-EXT-01` | PASS: `PARITY.tsv` (0 planned), `ext-pilot-check` 12/12 |
| Документация RU/EN, man, FEATURES | `REQ-DOC-001/005/010/030`, `D-28` | README/руководство/extensions/man/FEATURES RU+EN; гейты docs-i18n, commands, man |
| Встроенный двуязычный справочник `we handbook` (полные руководства + компактные темы + референс/API, CLI/TUI, доступ LLM по запросу) | `REQ-CLI-008`, `REQ-DOC-035..037`, `REQ-TUI-046`, `REQ-TOOL-005`, `ADR-0072` | реализовано (ADR-0072, `D-224`–`D-228`; PLAN-0111, QA-0081) |
| Телеметрия | `REQ-SEC-025` | отсутствует полностью |

## 4. Отличия и достоинства (кратко)

1. **Безопасность по умолчанию без бюрократии:** `chat` + единый механизм
   прав + one-step `full-access`/`yolo`; пользователь видит и отзывает
   права одним сервисом в CLI/TUI.
2. **Приватность на границе LLM «из коробки»:** обратимое маскирование
   секретов/PII/абсолютных путей по умолчанию — редкость среди агентов.
3. **Один статический исполняемый файл Go и zero-config:** нет Node/Python venv,
   установка — копирование; YAML по умолчанию с комментариями из go doc,
   JSON — второй вариант.
4. **Полный контроль из CLI и TUI:** меню настроек и ручная правка файла
   равноправны; изменения «на лету»; качественный TUI с цветовыми темами.
5. **Мульти-провайдерность без лимита:** облако+локально, разные API,
   произвольное число моделей, субагенты с выбором модели.
6. **Честность:** нет телеметрии, fail-closed, явные ошибки/коды, полная
   трасса IDEA→SPEC→план→тест→гейты и открытая MIT-лицензия.
7. **Знания о себе в одном файле:** встроенный двуязычный справочник
   `we handbook` с полными руководствами, референсом команд/TUI/конфигурации
   и API расширений — offline, вызванный пользователем или LLM по запросу
   (в контекст без запроса не попадает).
8. **Поиск по коду и документации:** `we idx` поддерживает десять языков
   программирования. Анализаторы на Lua позволяют добавить другие языки
   без пересборки `we`.

## 5. Границы и не-цели

- Нет собственного инференса/обучения моделей, облачного сервиса/аккаунтов/
  телеметрии, обязательных Node/Python venv, полного клона opencode.
- Веб/GUI/desktop — вне замысла 0.0.1 (ядро UI-agnostic, `D-19`).
- В 0.0.1 Linux `bwrap` изолирует Go/Python-расширения; ОС-песочница
  инструментов/Seatbelt/Windows, managed policy и расширенный LSP/IDE —
  после 0.0.1 (см. `doc/SPEC/SPEC-I-open-issues.md`).

## 6. Доказательства и проверки

```bash
make check            # L0/L1: скрипты/каркас/man/go/idea/trace/i18n/безопасность/TUI
make build            # bin/we (CGO_ENABLED=0)
make test             # go test ./...
make test-race        # go test -race -count=1 ./...
make e2e-matrix-check # E2E против реального bin/we
make ext-pilot-check  # пилот авторов расширений (12 задач)
make windows-check    # Windows cross-build + Wine smoke (SKIP без wine)
make docs             # релизные TXT/ODT/PDF + man RU/EN
make features-pdf     # FEATURES.md -> FEATURES.pdf (отпечаток FEATURES-SHA256)
```

Ссылки: [замысел](IDEA.md), [спецификация](doc/SPEC/SPEC.md),
[безопасность](doc/SPEC/SPEC-F-security.md),
[паритет TUI](doc/SPEC/SPEC-T-tui-pi-parity.md),
[состояние проекта](doc/ai/STATE.md),
[решения D-23…D-28](doc/ai/quality/DECISIONS.md),
[RS-0003: сравнение механизмов защиты](doc/ai/research/0003.agent-security-comparison.md),
[RS-0004: маскирование данных](doc/ai/research/0004.sensitive-data-masking.md).

## 7. Сравнение с другими агентами

В §§7.1–7.6 приведён веб-обзор от 2026-12-20. В §7.7 отдельно рассмотрено,
как распределять работу между агентами (2027-01-01).

> **Метод.** Веб-поиск и разбор публичных источников 2026-12-20: README
> 33 открытых репозиториев (GitHub API), каталог `awesome-cli-coding-agents`
> (bradAGI, ~1,5 тыс. звёзд) и публичные страницы документации. Звёзды —
> GitHub API/каталог на дату обзора, тыс.
> **Обозначения:** `да` — есть; `нет` — отсутствует; `частично` — есть с
> оговоркой; `н/д` — нет подтверждённых публичных данных в этом обзоре.
> Данные быстро меняются: это срез на дату, а не нормативное требование
> (норматив — `doc/SPEC/`). Данные о `we` обновлены для версии 0.0.2.

### 7.1. Открытый исходный код: идентификация и поставка

| Агент | Язык/рантайм | Лицензия | ★ | Поставка/установка | Конфигурация | Интерфейсы |
|---|---|---|---|---|---|---|
| **we** | Go (`CGO_ENABLED=0`) | MIT | — | один статический исполняемый файл; копирование в `PATH` | YAML (JSON второй), `~/.we/*.yaml`, `.we/`; команды по файлам `we config|models|keys|mcp|permissions|trust|auth|redaction` и `/...` | CLI `run`/`-p`, TUI, headless |
| pi | TypeScript, Node.js ≥ 22.19 | MIT | 128 | curl-установщик, npm, Nix | JSON (`settings.json`, `keybindings.json`), каталог моделей pi.dev | TUI fullscreen/regular, print/JSON, RPC, TS SDK |
| opencode | Rust (v2; ранее TypeScript/Bun) | MIT | 235 | install-скрипт, npm, Homebrew, desktop | JSONC `opencode.jsonc` + SQLite | TUI, сервер/HTTP API, desktop, web |
| codewhale | Rust | MIT | 41 | curl-скрипт, winget, npm-обёртка, desktop | TOML `~/.codewhale/config.toml`, `permissions.toml` | TUI (ratatui), `exec`, desktop, ACP, VS Code |
| Codex CLI (OpenAI) | Rust | Apache-2.0 | 139 | curl-скрипт, npm/brew | TOML `~/.codex/config.toml`, `AGENTS.md` | TUI, `codex exec`, IDE, `codex app` |
| Gemini CLI (Google) | TypeScript | Apache-2.0 | 110 | `npx`, npm | JSON `.gemini/settings.json`, `GEMINI.md` | TUI/REPL, headless `-p` |
| Crush (Charm) | Go | FSL-1.1-MIT | 30 | brew, npm, apt/dnf/apk, Nix, `go install`, winget | `crushrc` (JSON), permissions | TUI, client/server, HTTP API |
| Aider | Python | Apache-2.0 | 51 | pip (`aider-install`) | YAML `.aider.conf.yml`, `.env` | CLI-REPL, браузерный чат |
| Goose (Block) | Rust (oi-kit), привязки Python/Kotlin | Apache-2.0 | 58 | скрипт, пакеты | н/д | CLI/TUI, desktop, SDK |
| Cline CLI | TypeScript (Node) | Apache-2.0 | 72 | npm, VS Code/JetBrains, desktop | н/д | CLI/TUI, IDE, desktop |
| Qwen Code (Alibaba) | TypeScript (Node.js) | Apache-2.0 | 32 | curl, npm | JSON `settings.json`, `QWEN.md` | TUI, headless, IDE (ACP), desktop/web |
| OpenHands | TypeScript + Python | MIT | 96 | npm (`agent-canvas`), Docker, web | н/д | Web UI, CLI, Docker-песочница |
| Continue CLI | TypeScript | Apache-2.0 | 37 | npm, VS Code, JetBrains | YAML `config.yaml` | CLI, IDE |
| Open Interpreter | Rust (новая версия на базе Codex); Python-линия отдельно | Apache-2.0 | 69 | curl-скрипт | н/д | TUI, `exec`, web-чат |
| Reasonix | Go (ветка main-v2); TypeScript-линия в архиве | MIT | 36 | сборка Go; npm (прежняя линия) | TOML/JSON | TUI, headless, desktop/web, ACP |
| San | Go | Apache-2.0 | 0,15 | brew, curl-скрипт, `go install` | н/д | TUI, headless, pipe |
| hax | C | MIT | 1,1 | brew, yay, готовые сборки | н/д | TUI, CLI |
| Plandex | Go | AGPL-3.0 | 16 | скрипт, сборка | н/д | CLI (plan-first), веб-приложение |
| SWE-agent | Python | MIT | 21 | pip | YAML | CLI (исследовательский) |
| Kilo Code CLI | TypeScript | MIT | 28 | npm, curl-скрипт, VS Code | н/д | CLI, IDE |
| Roo Code CLI | TypeScript | Apache-2.0 | 24 | npm, IDE-расширение | н/д | CLI, IDE |
| Kimi Code CLI (Moonshot) | TypeScript; установка без Node.js | MIT | 8,4 | curl-скрипт, PowerShell | н/д (`~/.kimi/`) | TUI, headless |
| Mistral Vibe | Python | Apache-2.0 | 5,6 | PyPI | TOML `config.toml` | TUI, CLI |
| Forge | Rust | MIT | 7,6 | curl-скрипт | YAML `forge.yaml` | TUI, one-shot, ZSH-плагин |
| Nanocoder | TypeScript | MIT | 2,6 | npm, brew | н/д | TUI, daemon |
| Letta Code | Python (+ Node) | Apache-2.0 | 4 | npm, uv/pipx | н/д | TUI, web, always-on агенты |
| gptme | Python | MIT | 4,5 | pip/uv | TOML `gptme.toml` | CLI, web-интерфейс |
| Tau (Hugging Face) | Python ≥ 3.12 | MIT | 3,1 | uv/pip (`tau`) | TOML (`~/.tau/`), JSONL-сессии | CLI, Textual TUI |
| Octomind | Rust | Apache-2.0 | 0,67 | curl-скрипт, cargo, Docker, scoop | TOML `guardrails.toml` | CLI, stdin, daemon, WebSocket, ACP |
| Tura | Rust | AGPL-3.0-or-later | 0,67 | npm `tura-ai` | н/д | TUI, `tura exec` |
| OpenSquilla | Python ≥ 3.12 | Apache-2.0 | 7,1 | pip, скрипт | TOML `opensquilla.toml` | CLI, one-shot, gateway, Web UI, чат-каналы |
| Trae Agent (ByteDance) | Python ≥ 3.12 | MIT | 12 | pip | YAML `trae_config.yaml` | CLI (исследовательский) |
| grok-cli | TypeScript (Bun) | MIT | 3,5 | curl-скрипт, npm | JSON `.grok/settings.json` | TUI, Telegram-управление |
| jcode | Rust | н/д | 23 | curl-скрипт | н/д | TUI, swarm, параллельные сессии |

### 7.2. Открытый исходный код: возможности ядра

| Агент | Провайдеры/локальные модели | Расширения (MCP/skills/hooks/плагины) | Субагенты/оркестрация | Сессии/память/компакция | Веб-поиск/чтение | Встроенный индекс кода/документов | LSP/план-режим |
|---|---|---|---|---|---|---|---|
| **we** | 4 адаптера (Anthropic Messages, OpenAI-compatible, Google GenAI, Ollama); облако+локально, без лимита моделей | prompt/MCP/skill + Go/Lua/Python; Lua API этап 1, `.we-pack`, пилоты | да: параллельные субагенты, роли, выбор модели, лимиты/аудит | JSONL-дерево: resume/fork/clone/compact/tree/export/import | встроенные `web_search`/`web_fetch`, выкл. по умолчанию, `/web on\|off`, без API-ключей | да: `we idx` (`sym` — объявления, `refs` — упоминания, `docs`/`map`, автоматическое обновление; CLI + инструмент `idx` + MCP `we idx mcp`) | LSP нет; план-режим — пилот `plan-mode` |
| pi | `pi-ai`: OpenAI, Anthropic, Google, Bedrock…, локальные | extensions (TS/JS), skills, prompt templates, темы, пакеты npm/git; MCP — встроенное расширение | нет встроенных (расширениями) | JSONL-дерево, fork/clone/compact/export | внешнее расширение `web.ts`, выкл. по умолчанию | нет (grep/ripgrep, find/fd; внешние индексы — MCP) | LSP нет; план-режим расширением |
| opencode | 75+ провайдеров, локальные | plugins, MCP, skills, агенты | да (`plan`/`general`) | SQLite | встроенные `websearch`/`webfetch` | нет (grep/ripgrep, glob; LSP) | LSP да; plan-агент да |
| codewhale | 30+ (DeepSeek по умолчанию, OpenRouter, HF, Ollama, vLLM/SGLang) | MCP, skills, hooks, plugins, workflows | да (sub-agents, Fleets) | receipts, `/undo`/`/restore`, `/goal` | веб-доступ инструментами/MCP | нет (grep_files/file_search; LSP) | LSP н/д; режим Accept Edits |
| Codex CLI | OpenAI (вход ChatGPT/API-ключ), OSS-провайдеры через конфигурацию | MCP, `AGENTS.md` | н/д | н/д | н/д | н/д | н/д |
| Gemini CLI | Google Gemini (вход по аккаунту/API-ключ) | расширения, MCP, `GEMINI.md` | н/д | checkpointing, token caching | встроенный поиск Google | н/д | н/д |
| Crush | Anthropic, OpenAI, Gemini, OpenRouter, Bedrock, локальные | MCP (http/stdio/sse), Claude Channels | н/д | сессии по проектам | н/д | н/д | LSP да; план н/д |
| Aider | почти любой LLM, локальные | команды, `.aider.conf.yml`; MCP н/д | нет | git-коммиты, `/undo`, карта репозитория | `/web <url>` | частично (карта репозитория в контексте) | LSP да |
| Goose | много провайдеров, локальные (Ollama) | MCP (ядро), extensions, recipes | н/д | сессии, компакция | н/д | н/д | н/д |
| Cline CLI | model-agnostic | MCP, plugins, skills | н/д | checkpoints | браузер/веб | н/д | план-режим да |
| Qwen Code | Qwen + сторонние | MCP, Skills, hooks | да (SubAgents, Agent Teams) | Auto-Memory, сессии | веб через MCP-инструменты | н/д | LSP да; план да |
| OpenHands | любой LLM | MCP, skills(?) | да | сессии в песочнице | браузер в песочнице | н/д | н/д |
| Continue CLI | много провайдеров, локальные | MCP, rules, prompts | н/д | н/д | н/д | н/д | н/д |
| Open Interpreter | low-cost модели | MCP, ACP, `.agents/skills`, `AGENTS.md` | н/д | н/д | QA-skill с браузером | н/д | н/д |
| Reasonix | DeepSeek/OpenRouter и др. | MCP, skills (`runAs: subagent`) | да (через skills) | сессии, память | встроенный веб-поиск | н/д | план да |
| San | model-agnostic | personas, skills, tools | да (субагенты, cross-session messaging) | resume/continue | н/д | н/д | н/д |
| hax | llama.cpp first-class + облачные | плагинов нет (по замыслу), MCP | нет | сессии | н/д | н/д | нет |
| Plandex | много моделей | н/д | автономные циклы | plan-first, diff-песочница, 2M-контекст | отладка через Chrome | н/д | н/д |
| SWE-agent | любой LLM | н/д | н/д | н/д | н/д | н/д | н/д |
| Kilo Code CLI | 100+ моделей | MCP, skills, Marketplace | orchestrator-режим | checkpointing | браузер | н/д | н/д |
| Roo Code CLI | н/д | MCP | режимы (architect/code/debug/orchestrator) | checkpoints | н/д | н/д | н/д |
| Kimi Code CLI | Kimi + сторонние | MCP, skills, hooks | да (`coder`, `explore`, `plan`) | сессии | н/д | н/д | н/д |
| Mistral Vibe | Mistral | н/д | н/д | н/д | н/д | н/д | н/д |
| Forge | 300+ моделей | MCP, skills, hooks, custom agents | н/д | resume, компакция | веб-инструменты | н/д | н/д |
| Nanocoder | BYO: Ollama, OpenRouter, OpenAI-compatible | MCP, skills (commands, subagents, tools, triggers), hooks | да (skills) | checkpointing, `/resume` | н/д | н/д | н/д |
| Letta Code | model-agnostic | skills, hooks, mods | да (general-purpose, forked, recall) | память/идентичность (stateful) | н/д | н/д | н/д |
| gptme | много провайдеров, local-first | plugins, skills, lessons, MCP, ACP | субагент-планировщик | git-backed память, сжатие контекста | встроенные веб-инструменты | н/д | н/д |
| Tau | Anthropic, Google, Mistral, OpenAI-compatible | skills, проектные инструкции | н/д | JSONL-сессии, resume/branch, компакция | н/д | н/д | н/д |
| Octomind | hub/свои модели | MCP, sub-agents | да | сессии, daemon | веб-инструменты | н/д | н/д |
| Tura | н/д | skills | н/д | task-scoped компакция | н/д | н/д | н/д |
| OpenSquilla | несколько провайдеров, tier-routing | MCP, skills, memory, cron, channels | да | persistent memory | встроенный веб-поиск | н/д | н/д |
| Trae Agent | multi-LLM | MCP | н/д | н/д | н/д | н/д | н/д |
| grok-cli | xAI Grok | skills; MCP н/д | да (sub-agents по умолчанию) | checkpoints | X search + веб-поиск | н/д | н/д |
| jcode | 40+ провайдеров, OAuth | MCP, skills | swarm-режим | память | браузер-автоматизация | н/д | н/д |

> Колонка «Встроенный индекс кода/документов»: `we`, pi, opencode, codewhale —
> по `doc/ai/research/0021.we-idx-vs-analogs.md` (2026-12-22, разбор pi 1.10.0,
> opencode v2.2.7, codewhale 0.10.4; персистентного индекса символов/секций у
> них нет); у Aider — «карта репозитория» из строки 7.2 (частично); `н/д` —
> в этом обзоре не проверялось.

### 7.3. Открытый исходный код: права, приватность, телеметрия

| Агент | Права по умолчанию и подтверждения | Песочница/изоляция | Маскирование секретов/PII | Телеметрия |
|---|---|---|---|---|
| **we** | `chat` (fail-closed): без явного разрешения ничего; разово/сессия/проект; `config permissions`; `full-access` одной командой | план (ОС-песочница — далее) | да, default-on, обратимое: секреты/PII/пути, `placeholder`/`surrogate` | нет полностью |
| pi | встроенной системы нет (trust + расширения); approvals как системы нет | нет встроенной | нет | пакет `pi-telemetry` (контракты/адаптер) |
| opencode | permissions/policies, политика по умолчанию разрешающая (`* allow`); правила allow/ask/deny | н/д | нет | н/д |
| codewhale | режимы + approval на мутирующие команды (`y`/`a`/`n`); `~/.codewhale/permissions.toml` (проект не выдаёт права) | да (ОС-песочница, `sandbox.kind`) | credential masking + `/preview-request` | включена по умолчанию, выключаема |
| Codex CLI | approvals/trust modes в конфигурации | н/д | н/д | н/д |
| Gemini CLI | sandboxing + trusted folders | да (sandboxing) | нет | usage tracking (настраиваемая) |
| Crush | permissions в `crushrc` | н/д | secret redaction | н/д |
| Aider | `--yes-always`; правки через git-коммиты | нет | нет | нет |
| Goose | н/д | н/д | н/д | н/д |
| Cline CLI | Auto Approve по категориям + YOLO | н/д | н/д | н/д |
| Qwen Code | plan/approval modes | да (sandbox) | нет | н/д |
| OpenHands | н/д | да (Docker) | нет | н/д |
| Continue CLI | н/д | н/д | н/д | удалена (по README) |
| Open Interpreter | подтверждения | да (нативная песочница) | нет | нет |
| Reasonix | allowlist shell-команд (точный префикс) | н/д | н/д | н/д |
| San | execution permissions в конфигурации | н/д | н/д | н/д |
| hax | per-command prompts намеренно отсутствуют | нет | н/д | н/д |
| Plandex | diff-песочница (изменения отдельно от файлов) | да (diff-песочница) | н/д | н/д |
| SWE-agent | н/д | н/д | н/д | н/д |
| Kilo Code CLI | `--auto` авто-одобрение (если правило не запрещает) | н/д | н/д | н/д |
| Roo Code CLI | Auto Approve/YOLO в IDE | н/д | н/д | н/д |
| Kimi Code CLI | approvals | н/д | н/д | н/д |
| Mistral Vibe | approvals/permissions | н/д | н/д | включена по умолчанию (`enable_telemetry=false`) |
| Forge | подтверждение на реализацию шагов | н/д | н/д | включаемая (`FORGE_TRACKER=false`) |
| Nanocoder | н/д | н/д | н/д | нет (заявлено в README) |
| Letta Code | permissions | да (sandbox) | н/д | н/д |
| gptme | н/д | да (Docker, Wasmtime) | н/д | н/д |
| Tau | н/д | н/д | н/д | н/д |
| Octomind | guardrails TOML вместо подтверждений | да | н/д | включена по умолчанию (`OCTOMIND_TELEMETRY`) |
| Tura | н/д | н/д | н/д | н/д |
| OpenSquilla | permissions | да (слоёная) | н/д | аналитика/телеметрия (заявлена) |
| Trae Agent | н/д | н/д | н/д | н/д |
| grok-cli | permissions | да (лимиты CPU/памяти/диска) | н/д | н/д |
| jcode | н/д | н/д | н/д | н/д |

### 7.4. Проприетарные агенты

| Агент (вендор) | Поставка/язык | Конфигурация | Права/подтверждения/песочница | Расширяемость | Примечания |
|---|---|---|---|---|---|
| Claude Code (Anthropic) | npm (`@anthropic-ai/claude-code`), curl/bash-установщик, Homebrew; Node.js | JSON-иерархия: `~/.claude/settings.json` → проектный `.claude/settings.json` → `.claude/settings.local.json` → managed; `~/.claude.json` (trust); `CLAUDE.md` | правила deny > ask > allow, `bypassPermissions`, hooks PreToolUse; trust по проекту | plugins, skills, MCP, hooks, субагенты | source-available, без OSS-лицензии; ~159 тыс. звёзд у репозитория |
| Cursor CLI (Cursor) | терминальный агент `agent`; shell-режим, headless/CI | н/д | н/д | н/д | параллельные агенты, мультимодельность |
| GitHub Copilot CLI (GitHub) | install-скрипт (curl/wget), npm | н/д | подтверждение перед выполнением («ничего без явного одобрения») | MCP, LSP-серверы отдельно | единый harness с Copilot coding agent, SDK-сессии |
| Amp (Sourcegraph) | CLI | н/д | н/д | н/д | агент для реальных кодовых баз |
| Droid (Factory) | curl-скрипт, PowerShell, npm | н/д | н/д | ACP (JetBrains/VS Code), SDK TS/Python | CLI/Web/Slack/Linear/Mobile; специализированные droid-агенты |
| Devin (Cognition) | облачный SaaS | н/д | полный shell/браузер в облаке | н/д | автономный инженер, PR-коллаборация |
| Warp (Warp) | терминал + агент; Rust UI (планируется открытие) | н/д | н/д | темы/расширения (частично открыты) | Oz — облачная оркестрация параллельных агентов |
| Junie CLI (JetBrains) | CLI (EAP) | н/д | н/д | н/д | LLM-agnostic (GPT-5/Claude/Gemini/Grok), план-режим, CI/CD headless |
| Kiro CLI (AWS) | закрытый преемник Amazon Q Developer CLI | н/д | н/д | н/д | Amazon Q CLI (Rust, MIT/Apache-2.0) больше не развивается, только критические исправления |
| Auggie (Augment Code) | npm, Node.js 22+ | н/д | н/д | слэш-команды `.augment/commands`, GitHub Actions | headless `--print` для CI; по подписке |
| Muse Code (Meta) | `muse`, `muse exec` | н/д | подтверждения + ОС-песочница | н/д | терминал и CI, модель Muse Spark |
| Ante (Antigma Labs) | один исполняемый файл ~15 МБ (Rust), client-daemon; TUI + headless | `.ante/settings.json`, `.mcp.json` | `--tools` (ограничение инструментов), `--no-session-save` | MCP, skills, субагенты-терминалы | offline GGUF через llama.cpp, 12+ провайдеров; `ANTE_TELEMETRY=off` |
| pool (Poolside) | бинарная поставка по проприетарной EULA | н/д | н/д | AGENTS.md, skills, MCP, ACP | TUI, `pool exec`, модели Laguna |
| Tabnine CLI (Tabnine) | Docker-контейнер | н/д | н/д | н/д | корпоративная лицензия |
| Command Code (CommandCode) | CLI | н/д | н/д | н/д | taste-1: подстройка под стиль пользователя |
| Cortex Code CLI (Snowflake) | CLI | н/д | н/д | н/д | data-native, корпоративное управление |

### 7.5. Где `we` выделяется и где уступает (по таблицам 7.1–7.4)

**Выделяется (сочетание на дату обзора не найдено целиком ни у одного из
рассмотренных агентов):**

- **Приватность на границе LLM по умолчанию:** обратимое маскирование
  секретов/PII/путей default-on (`placeholder`/`surrogate`, inline-маркеры,
  preview запроса). У codewhale — только credential masking и
  `/preview-request`, у Crush — secret redaction, у pi/opencode/Claude
  Code/Codex CLI — нет.
- **Права по умолчанию `chat` + единый пользовательский store** вне
  репозитория (`~/.we/permissions.yaml`) и one-step `full-access`: у pi
  встроенной системы нет, у opencode политика по умолчанию разрешающая,
  у codewhale — пользовательский `permissions.toml` (ближайший аналог),
  у Claude Code — иерархия настроек с `bypassPermissions`.
- **Один статический исполняемый файл Go + zero-config:** конкуренты на
  Go — Crush (FSL-1.1-MIT, TUI-проект Charm), San (~150 звёзд), Plandex
  (AGPL-3.0); на Rust — codewhale, Codex CLI, Kimi Code CLI, Octomind и др.
- **Полное управление конфигурацией** из CLI (`we config`) и TUI (`/config`)
  по одному дереву с сохранением комментариев и ручных правок: у
  конкурентов — правка файла вручную или IDE/меню без паритета CLI↔TUI.
- **Встроенные `web_search`/`web_fetch` без API-ключей и без расширения**,
  выключенные по умолчанию: у pi это внешнее расширение, у opencode и
  Gemini CLI — встроено, у Aider — `/web <url>`.
- **Многоязычный расширяемый индекс исходного кода `we idx`:** локальный
  индекс объявлений на десяти языках и разделов документации с CLI,
  инструментом агента `idx` и stdio MCP-мостом `we idx mcp`; языки
  поставляются расширениями-провайдерами (`extensions/index-*`), новый язык
  добавляется установкой расширения без пересборки; у pi/opencode/codewhale —
  только живой
  `grep`/`find`/`glob` (ripgrep/fd) и LSP-навигация, собственного
  расширяемого индекса нет (`doc/ai/research/0021.we-idx-vs-analogs.md`).
- **Телеметрия отсутствует полностью:** у codewhale, Mistral Vibe,
  Octomind она включена по умолчанию, у Forge — включаемая, у pi —
  пакет контрактов `pi-telemetry`, у Nanocoder и Continue — заявлено
  отсутствие.
- **Прокси HTTP/SOCKS5** глобально/провайдер/модель с приоритетом и
  авторизацией — в таблицах 7.1–7.4 такой координаты нет ни у кого из
  рассмотренных.

**Уступает (паритет — по этапам `doc/SPEC/`):**

- **Экосистема и зрелость:** у pi/opencode/codewhale/Claude Code —
  плагины/пакеты/маркетплейсы, сотни контрибьюторов; у `we` — 0.0.2.
- **Расширения Go/Lua/Python и субагенты** реализованы (0.0.1–0.0.2; Lua API
  этап 1, Go/Python JSON-RPC, параллельные субагенты); отставание — в
  зрелости экосистемы и готовых пакетах.
- **LSP** — у `we` нет (есть у opencode, Crush, Aider, Qwen Code, Cline,
  Reasonix, Kimi Code); план-режим реализован пилотом `plan-mode` (read-only).
- **ОС-песочница:** Linux `bwrap` для Go/Python реализована; Seatbelt/Windows
  sandbox и managed policy — после 0.0.1 (`OPEN-01`).
- **Desktop/web/серверные интерфейсы и IDE-интеграции** — вне замысла
  0.0.1 (у opencode, codewhale, Qwen Code, Cline, OpenHands — есть).
- **Компакция/fork/дерево сессий** — у `we` реализованы JSONL-сессии с
  compact/fork/tree; развитые память/stateful-режимы — вне 0.0.1.

### 7.6. Выводы

1. Рынок терминальных агентов 2026-12-20 плотный: 34 открытых проекта в
   таблицах и 16 проприетарных; язык лидеров — TypeScript и Rust, Go —
   Crush, San, Plandex, Reasonix (переписывается на Go) и `we`.
2. Лицензии открытых лидеров — MIT/Apache-2.0; исключения: Crush
   (FSL-1.1-MIT), Plandex и Tura (AGPL-3.0), архивная линия Reasonix.
3. Ниша `we` (Go + статический исполняемый файл + YAML + права `chat` +
   обратимое маскирование PII + встроенные веб-инструменты + встроенный
   индекс кода/документов `we idx` + отсутствие телеметрии) в обзоре не
   занята целиком; ближайшие по духу — codewhale
   (права/маскирование, но Rust и телеметрия по умолчанию) и Crush (Go,
   secret redaction, FSL).
4. Основные разрывы `we` — зрелость, расширения, субагенты, LSP,
   план-режим и ОС-песочница; закрывать по этапам SPEC, а не «попутно».
5. Данные таблиц — срез на дату; при обновлении `FEATURES.md` сверять
   версии/лицензии/звёзды заново (источники — README репозиториев и
   каталог `awesome-cli-coding-agents`).

### 7.7. We Extend, OpenAI Codex и Claude Code: как распределить работу между агентами

*Сравнительная заметка, 1 января 2027 года. По документации продуктов, без сравнительных испытаний.*

Все три агента могут менять несколько файлов, выполнять команды, запускать
тесты и подключать внешние инструменты через MCP. Различия заметнее, когда
одну задачу нужно распределить между несколькими исполнителями. Кто выбирает
модель? Где выполняется код? Как участники согласуют изменения?

| Сценарий | We Extend | OpenAI Codex | Claude Code |
|---|---|---|---|
| Делегировать независимые задачи | Субагенты с отдельным контекстом, ролью и выбором провайдера для каждого задания | Параллельные субагенты, настраиваемые роли и модели | Специализированные субагенты и отдельные командные сессии |
| Согласовать работу | Основной агент получает результаты; в терминале видны шаги и расходы субагентов | Ведущий агент собирает результаты; независимые задачи можно отправить в облако | В режиме Agent Teams участники могут обмениваться сообщениями и брать задания из общего списка |
| Выбрать место выполнения | Локальный процесс агента, модели на собственных серверах или в облаке | Локальная работа в терминале и IDE либо отдельные облачные среды | Терминал, IDE, настольное приложение и облачные сессии |
| Встроить в свой процесс | Расширения на Lua, Go и Python, события, MCP, подключаемые индексаторы | Codex CLI, SDK, MCP и интеграции с IDE | Хуки, плагины, MCP и Agent SDK |

**Пример: изменение формата конфигурации.** В `we` основной агент может
поручить одной локальной модели найти места чтения старого формата, второй —
подготовить тесты совместимости, а сам изменить загрузчик. До запуска стоит
разделить файлы между исполнителями. После интеграции основной агент проверяет
чтение старых и новых конфигураций и запускает общий набор тестов. Отдельный
контекст субагента сам по себе не изолирует его изменения в рабочем каталоге.

**Что определяет выбор.** `we` удобен, когда нужно самостоятельно распределять
запросы между локальными и облачными моделями, маскировать чувствительные
данные перед отправкой и учитывать стоимость по собственным тарифам. Для
готового удалённого выполнения задач стоит рассмотреть Codex и Claude Code.
Если исполнителям важно напрямую обсуждать изменения, у Claude Code для этого
есть Agent Teams. Наличие функции в одном продукте не означает, что её нельзя
реализовать в другом.

**Как проверить эффект.** На одинаковых исходных ревизиях и с одинаковыми
критериями приёмки сравнивают активное время разработчика, полное время до
приёмки, стоимость с учётом повторных попыток и число регрессий. Для сравнения
самих агентных оболочек по возможности фиксируют модель и доступные
инструменты. Без такого испытания нельзя заключить, что большее число агентов
ускоряет работу или снижает затраты.

Источники: встроенный справочник `we` (`overview`, `subagents`, `redaction`);
[OpenAI Codex](https://developers.openai.com/codex/), [Codex
CLI](https://github.com/openai/codex); [обзор Claude
Code](https://code.claude.com/docs/en/overview), [Agent
Teams](https://code.claude.com/docs/en/agent-teams). Доступность функций
зависит от версии, настроек и тарифа.

## 8. Справочно: сравнение цветовых тем `we`, pi и opencode (срез 2026-12-21)

Раздел информативный (норматив — `REQ-TUI-004/016`). Источники: код `we`
(`internal/tui/theme.go`, `palette.go`), `doc/SPEC/`; docs pi 1.10
(`themes.md`); документация opencode v2.2.7 (`docs/themes`).

| Критерий | `we` | pi 1.10 | opencode v2.2 |
|---|---|---|---|
| Встроенные темы | 14: `dark`, `light`, `gost`, `green-unix`, `youth`, `cyberpunk`, `dracula`, `gruvbox`, `nord`, `catppuccin`, `tokyo-night`, `one-dark`, `one-half`, `pi` (палитра по мотивам pi, не копия) | 3: `system`, `dark`, `light` | 34+ в docs/themes: `opencode`, `tokyonight`, `catppuccin*`, `dracula`, `gruvbox`, `nord`, `monokai`, `solarized`, `one-dark`, `everforest`, `kanagawa`, `rosepine`, `zenburn` и др. |
| Тема по умолчанию | `dark` | `system` | `opencode` |
| Следование за терминалом | `auto`/`automatic` выбирает `light` или `dark` по палитре терминала; пустое значение токена = цвет терминала | тема `system` строит всю палитру из цветов терминала; пара `"theme": "light/dark"` для авторежима | `theme.mode: "system"` + тема `system`, если палитра терминала читается |
| Где выбирается | `config.yaml` (`theme`, дерево `/config theme`), `--use-theme`; список тем доступен в `/config` | `~/.pi/agent/settings.json` (`theme`), `/settings` → Theme, `--use-theme` | `~/.config/opencode/cli.json`: `theme.name` + `theme.mode`; `Ctrl+P` → Settings → Theme / Color mode |
| Свои темы (глобально) | `~/.we/themes/*.yaml` (JSON — второй формат), плюс `themes` в файле конфигурации и `--theme` | `~/.pi/agent/themes/<name>.json`, настройка `themes`, пакеты | `~/.config/opencode/themes/<name>.json` |
| Свои темы (проект) | нет | `.pi/themes/` после доверия проекту | `.opencode/themes/*.json`; тема ближе к каталогу перекрывает глобальную |
| Формат | плоская YAML/JSON-карта токенов; частичная тема добирает пустые поля из `dark` | строгая JSON-схема: `vars`, `colors`, `export`; лишние поля отклоняются | JSON-схема: полное дерево `base` + палитры `light`/`dark` (`hue`); режимы наследуют только из `base` своего файла |
| Значения цветов | 256-индекс, `#rrggbb` → truecolor SGR, либо готовые SGR-параметры | hex, OKLCH, OKHSL, 256-индекс, ссылка на `vars`, пусто = цвет терминала | hex 3/4/6/8, `transparent`, ссылки `$hue.<name>.<step>` |
| Варианты light/dark в одном файле | одна палитра на файл; светлая тема задаёт `background` | одна тема; авторежим — парой тем `light/dark` | одна тема может содержать `light` и/или `dark` hue-палитры |
| Контраст | автотесты встроенных тем: семантические токены ≥ 3.0, `rule`/линейки ≥ 4.5; светлая тема покрывает экран своим фоном | для `system` заявлен WCAG ≥ 4.5:1 для основного текста на фоне и каждой панели | явная гарантия контраста в docs/themes не заявлена |
| Глубина цвета | встроенные используют 256-цветные индексы; есть определение truecolor/256/16 и `NO_COLOR` → plain | truecolor, гамма-мэппинг OKLCH, приближение для 256 | в docs/themes не детализировано |
| Экспорт/HTML | нет токенов экспорта | отдельные токены `export` для HTML | тема только для терминального клиента |
| Горячая смена | да, смена темы применяется на лету | активная пользовательская тема из каталога агента перечитывается на лету; иначе `/reload` | в docs не описано |
| Пакеты/расширения | темы подключаются `themes`/`--theme`; `--no-themes` отключает поиск | темы поставляются в Pi-пакетах и через `themes` | тема в `cli.json` и каталоге тем |

Выводы:

- **Богатство формата и движка** — pi: строгая схема, `vars`,
  OKLCH/OKHSL, терминальная `system`-тема с перестройкой под палитру
  терминала и гарантией контраста 4.5:1, проектные темы и HTML-экспорт.
- **Количество готовых тем** — opencode v2: 34+ тем и дизайн-система
  `base` + `light`/`dark` hue-палитры в одном файле, переопределение темой
  проекта; выбор вынесен в `cli.json` (`theme.name`/`theme.mode`).
- **`we`** — середина: 14 встроенных тем в стиле `cterm` (включая
  `pi`-вдохновлённую), простые YAML/JSON-темы с наследованием `dark`,
  запрос палитры терминала (OSC 10/11/4/2031 + DA1) и `auto`; контроль
  контрастности всех встроенных тем закреплён автотестом (≥3.0,
  `rule`/линейки ≥4.5); уступает pi по выразительности формата
  (`vars`/OKLCH, строгая схема) и opencode по числу готовых тем;
  проектных тем нет.

