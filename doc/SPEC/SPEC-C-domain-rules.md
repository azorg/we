# SPEC-C — Доменные правила (CLI, TUI, паритет, провайдеры, расширения)

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-C-domain-rules.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT |

## 1. CLI: команды и привычки

Базовый ориентир — `pi` 1.10.0 (полный разбор — исследование 0001,
`doc/SPEC/SPEC-D` §2). Сохраняем имена/семантику, где совпадает:

- Запуск: `we [options] [--] [@files...] [messages...]`; без команды —
  интерактивный TUI; `we <command> ...` — команда/апплет.
- Режимы: интерактивный TUI; `-p/--print` (одноразовый текст);
  `--mode text` (TUI при TTY, иначе текст); `--mode json` (JSONL-события);
  `--mode rpc` (JSONL-команды/события, stdin/stdout); `--export`.
- Ввод: `@path` (файлы/изображения), stdin, `--` для сообщений с `-`; в чате TUI `@` работает как в pi/opencode (`REQ-TUI-024`).
- Команды управления: `run`, `config` (единое дерево с ветками `config`,
  `models`, `keys`, `mcp`, `permissions`, `trust`, `auth` и операциями
  веток), `tui`, `session`, `ext`, `pack`, `list`, `install/remove/
  uninstall`, `update`, `doctor`, `audit`, `diag`, `snapshot`, `version`,
  `help`; прежние верхнеуровневые команды изменения конфигурации/состояния
  удалены (их функции — в ветках `we config`), неизвестное старое имя
  возвращает подсказку канонического пути/ветки без исполнения.
- Расширения могут регистрировать long-флаги (через манифест/API);
  неизвестные short-флаги — ошибка (как pi).
- Коды возврата: 0 успех, 1 ошибка выполнения/проверки, 2 ошибка
  использования/аргументов; `--help/--version` — 0 (или 2 для help по
  umolchaniyu? решение: help=0; зафиксировать в D).

Привычки opencode/codewhale: `run`, `serve` (позже), `session`, `mcp`,
`plugin`/`ext`, `auth`, `stats` (опционально), `doctor`, `review` (OPEN),
`--auto`/permission-режимы и `we config permissions` — явные права (см. §4.2).

## 2. CLI-апплеты (решение D-14)

Свой лёгкий диспетчер `internal/cmd` по идее cnet: интерфейс App
(`Name/Description/Flags/Usage/Run`), общие глобальные флаги (`--log-*`,
`--version`, `--help`), общий лог/версия/коды, pass-through для команд с
собственным парсером (`run`, `-p`, расширения), default-applet для
`we <prompt>` (если не конфликтует с командой). НЕ берём: symlink-алиасы
`we-*`, импорт cnet, cnet-специфичные опции; парсинг должен быть
предсказуемым (global flags до/после команды — по `SPEC-D`).

## 3. TUI (уровень pi, D-15; нескромное повторение pi — SPEC-T, D-16)

Обязательны (MVP/этапы):
- два режима: `fullscreen` (альтернативный экран, транскрипт скроллится,
  редактор/футер закреплены) и `regular` (обычный scrollback);
- транскрипт: markdown, код с подсветкой, диффы, thinking-блоки
  (сворачиваемые), tool calls/результаты, статусы/ошибки; прокрутка,
  поиск (`Ctrl+Shift+F`/аналог), переходы к предыдущему/следующему
  prompt, копирование (`Ctrl+X`/выделение);
- редактор: multi-line (`Shift+Enter`/`Ctrl+J`), внешний редактор
  (`Ctrl+G`), история, автодополнение `/` (команды) и `@` (файлы),
  вставка изображений при поддержке терминала, вставка/выделение/копия;
- футер/статус: папка, сессия, модель, thinking, контекст/токены,
  стоимость/использование; индикация загрузки/инструментов;
- очередь сообщений: steering (`Enter` во время работы), follow-up
  (`Alt+Enter`), возврат (`Alt+Up`), прерывание (`Esc`), очистка/выход
  (`Ctrl+C`/`Ctrl+D`), `Ctrl+Z` (Unix), `Ctrl+O` (развернуть tool output),
  `Ctrl+T` (thinking), `Shift+Tab` (thinking), `Ctrl+L` (модель),
  `Ctrl+P`/`Ctrl+Shift+P` (циклинг моделей), `Ctrl+R` (имя сессии в
  селекторе) — по `SPEC-D` §3; сохранение default-модели через `Ctrl+S` и
  действие `app.model.save` удалены;
- slash-команды: единое дерево `/config` (ветки `config`, `models`, `keys`,
  `mcp`, `permissions`, `trust`, `auth`; `get|set|unset <ветка:путь>`,
  `show|validate|reload`, операции веток; полный `TAB`/`Shift+Tab`-цикл с
  `(i/N)`, `Enter` — вход/применение, `Esc` — назад/отмена, фильтрация
  вводом); вне дерева — `/model` (активная модель сессии через `pkg/menu`,
  без сохранения `models:default-model`), `/thinking`, `/scoped-models`,
  `/preview-request`, сессии/контекст/общее (`/new`, `/session`, `/name`,
  `/resume`, `/fork`, `/clone`, `/export`, `/import`, `/compact`, `/tree`,
  `/reload`, `/copy`, `/changelog`, `/help`, `/debug`, `/search`, `/quit`,
  `/exit`) и динамические команды расширений/шаблонов (`/skill:<name>`,
  `/<prompt-template>`); approval/trust prompt сохраняются; старые
  slash-имена и скрытые алиасы удалены (неизвестное имя — ошибка с
  подсказкой канонической ветки/пути);
- `/web on`/`/web off` (we-дополнение): включает/выключает встроенные
  `web_search`/`web_fetch` в текущей сессии; по умолчанию при старте
  выключены, состояние хранится в сессии; команда не выдаёт сетевых прав
  (`REQ-TOOL-004`, `REQ-SEC-049`);
- темы/цвета/иконки, RU/EN i18n, доступность (клавиатура, контраст,
  экранные дикторы — по возможности), degraded-режим без TTY/dumb;
- визуальная и функциональная приёмка по чек-листу и снимкам против pi
  (`AC-TUI-01`); не «лишь бы работало».

## 4. Конфигурация и провайдеры

4.0. Zero-config (`D-18`, `REQ-ZERO-001/002`): установка = копирование
исполняемого файла в PATH; запуск без файлов конфигурации; `--genconf*`/`--mkconf`/`--updateconf`/
`--backup`/`--no-comments`/`--showconf`/`--reset` + единое дерево `we config`/
`/config` (по опыту cnet/cchat/cterm); сохранение комментариев/неизвестных
ключей (yconf), атомарная запись, ошибки явные.

- Приоритет и поля — `SPEC-B` §2; `REQ-CFG-001/005`; `/config models`.
- Провайдеры: облачные (OpenAI-совместимые, Anthropic и др. из `SPEC-D`
  §6) и локальные (llama.cpp/Ollama/vLLM/OpenAI-совместимый endpoint,
  в т.ч. без токена); модель `provider/model[:thinking]`, список/фильтр,
  `--api-key`/env/секреты, streaming/tool calls/thinking/изображения;
  ретраи/таймауты/лимиты; ошибки классифицированы; офлайн-режим.
- Роутинг/auto (малая локальная + большая облачная) — SHOULD, отложен после 0.0.1 (`D-50`); явный выбор модели и per-agent/subagent override обязательны.


### 4.0. Режимы прав, подтверждения и единый механизм разрешений (D-24/ADR-0009)

- По умолчанию (zero-config) — режим `chat`: ни одно действие
  инструмента/команды/сети/расширения не выполняется без явного
  разрешения; в неинтерактивном режиме без approver'а — fail-closed deny.
- Подтверждение действия использует общее меню доверия: доступ `r`
  (read-only), `w` (read+write), `b` (shell); область `1` once (разово),
  `2` session (до конца сессии), `3` project (для проекта), `4` global
  (для пользователя), `deny` (отказ); для `r`/`w` покрытие файлов `c`
  (только точный ресурс запроса) или `a` (`**` — все файлы и подкаталоги
  безусловно в выбранной области); для `bash` без шага файлов — `bash *`
  (все команды, workspace и подкаталоги; global — все проекты).
- Единый механизм выдачи и отзыва (та же схема/сервис/операции):
  CLI `we config permissions list|allow|deny|revoke|reset|mode`
  (`--scope project|user|session`, `--project`, `--json`);
  TUI — ветка `/config permissions` (просмотр/добавление/удаление/сброс),
  режим — `/config set config:permission-mode <режим>` (лист
  `config:permission-mode`). Правило: `{action/tool, resource, effect,
  scope, created}`; `list` показывает источник/эффект; выдача и отзыв
  симметричны (`allow`/`deny`/`revoke`/`reset`).
- Хранение проектных разрешений: `~/.we/permissions.yaml` (JSON
  `permissions.json` — второй вариант; 0600/0700, центральный
  пользовательский store по каноническому абсолютному пути workspace); репозиторий/проектный `.we/` не расширяют права, только
  сужают (deny/ask) после trust; managed policy — выше всего.
- Режимы: `chat` (default), `ask`, `accept-edits`, `full-access`
  (алиасы CLI `--yolo`, `--auto`; в TUI — `/config set
  config:permission-mode full-access` с предупреждением): явный
  одношаговый способ дать любые полномочия без ритуалов/правки файлов
  конфигурации, с предупреждением и записью в сессию; отзыв/сброс — теми
  же командами/деревом `config`.
- Короткие директивы прав (`REQ-SEC-048`, `AC-SEC-04`): `read-all` —
  allow-правила для `read`/`grep`/`find`/`ls` на все файлы и подкаталоги
  (`**`), `all` — для всех встроенных инструментов (`read`/`write`/`edit`/
  `bash`/`grep`/`find`/`ls`) с `**`; те же имена для `deny`/`revoke`,
  отдельные подкоманды `we config permissions read-all|all` и ветка
  `/config permissions`; режимы-алиасы `read-all`=`ask` и
  `all`=`full-access` (`mode`, `--permission-mode`, `/config set
  config:permission-mode`, `permission-mode` в файле конфигурации с
  нормализацией к `ask`/`full-access`); guard hard-deny и managed policy
  сохраняются.
- Защитные механизмы (workspace boundary/symlink, запрет su/sudo/
  повышения прав, деструктивные команды, сеть/env/секреты, защищённые
  файлы конфигурации/hooks/Git/CI, лимиты, sandbox) действуют по `SPEC-F`
  (`REQ-SEC-030..043`).

### 4.0a. Маскирование чувствительных данных (D-25/ADR-0010)

- Перед отправкой в LLM по умолчанию маскируются секреты/токены/пароли/
  ключи, логины, email, URL/домены, телефоны, ФИО, адреса, GPS, паспорт,
  СНИЛС, ИНН, банковские реквизиты/карты, username и абсолютные пути;
  подстановки обратимы (`placeholder` по умолчанию или `surrogate`),
  восстанавливаются при приёме ответа и перед tool calls; vault — только
  локально/в памяти; сессии/логи/аудит — маскированы.
- Явные inline-маркеры `#hide[...]` (настраиваемые `prefix`/`close`/
  `escape`) принудительно маскируют значение; `\#hide[...]` передаёт
  маркер буквально без разбора, авто-детекторы продолжают работать.
- Неразрешённые подстановки redaction в аргументах инструментов (токены,
  которых нет в vault: после возобновления сессии без vault или
  придуманные моделью) MUST не исполняться буквально: инструмент
  отклоняется с `IsError` и понятным сообщением с токеном; сбой/отмена/
  таймаут инструмента MUST сообщать причину и длительность
  (`REQ-SEC-045/047`, `REQ-OBS-001`, `REQ-E-040`).
- Пользователь может помечать произвольные значения тегами, задавать
  allowlist/типы, `redaction.style`, маркеры (файл конфигурации/CLI/TUI) и отключать
  маскирование (`redaction.disable: true`, `we config set
  config:redaction.disable true`, `/config set config:redaction.disable true`)
  с предупреждением; preview (`we config redaction preview`/
  `/config redaction preview`, `/preview-request`) и список сущностей
  доступны без отправки.

### 4.0b. Полное управление конфигурацией и оформление TUI (D-27/план 0008, ADR-0022)

- Вся конфигурация/состояние управляются эквивалентно из CLI и TUI через
  одно дерево `config` и общий `config.Service` (`internal/config`,
  ADR-0020/ADR-0022; UI-независимый движок дерева/сессий/`TAB`/`View` —
  `pkg/menu`, stdlib-only): корень `we config`/`/config`, ветки-файлы
  `config`, `models`, `keys`, `mcp`, `permissions`, `trust`, `auth`;
  ветка `config` (`config.yaml`) — неявная (корень открывает её дерево,
  её операции вызываются без повторения токена `config`: `we config
  redaction status`, `/config redaction status|preview`), остальные ветки
  выбираются по имени (`/config models`); канонический путь
  `<ветка>:<путь-по-схеме>` (например, `config:theme`,
  `config:ui.lang`, `config:permission-mode`, `config:redaction.*`,
  `config:limits.*`, `models:default-model`). CLI: `we config` (на TTY —
  интерактивный обход дерева `config.yaml`), `get|set|unset
  <ветка:путь> [<значение>]`, `show|validate|reload [<цель>]`, `redaction
  status|preview`, операции веток; TUI: та же грамматика после `/config`;
  общий токен допускает необязательный ведущий `/`; `we config config ...`/
  `/config config ...` удалены (ошибка с подсказкой канонической формы).
- Полный `TAB` на любом уровне: `TAB`/`Shift+Tab` циклически перебирают
  детей/кандидатов с `(i/N)` без автопробела/закрытия после первого
  кандидата, ввод символов фильтрует, `Enter` открывает/применяет, `Esc`
  возвращает/отменяет; работает в строке команды, интерактивном CLI,
  fullscreen/regular TUI и мастере ветки; `NO_COLOR`/plain/80x24
  сохраняют текст/курсор; не-TTY без значения — понятная ошибка без
  зависания. `/config models` — единый вход провайдеров/моделей/
  credential/default/энергии/калибровки; `/config keys` — привязки
  (`list`/правка/defaults/capture); `/model` — активная модель сессии
  через `pkg/menu` (не меняет `models:default-model`, Ctrl+S/default-модель
  не сохраняет). Файловые операции `we config init|path|migrate|edit|reset`
  и глобальные `--genconf*`/`--mkconf`/`--updateconf`/`--showconf`/`--reset`
  остаются CLI-обслуживанием.
- Старые slash-имена, области/алиасы `config` (включая токен ветки
  `config` в вводе), скрытые алиасы и плоские
  алиасы ключей удалены из кода, реестра, справки, SPEC, руководств и man;
  неизвестное имя возвращает ошибку с подсказкой канонического пути/ветки
  без исполнения. Активная
  карта алиасов `pkg/menu` пуста; движок поддерживает явные алиасы
  (`Tree.AddAlias`/`ResolveAlias`) для возможного включения отдельным
  решением. Секретные листья (`auth`, `mcp`, `headers`, `*.proxy`) не
  показывают значение в общем get/show; `auth print-*` — только явные
  операции ветки.
- Ручная правка файла равноправна: комментарии из go doc сохраняются,
  атомарная запись/блокировка (`lock/`), неизвестные ключи сохраняются;
  изменения применяются «на лету» там, где возможно (тема, режим прав,
  redaction, модель, провайдеры), иначе — `/reload`/перезапуск с явным
  статусом; ошибочные значения отклоняются/откатываются (fail-closed).
- Качественный TUI: Escape/SGR-цвета и атрибуты (16/256/truecolor с
  fallback), встроенные темы (dark, light, gost, green-unix, youth,
  cyberpunk, dracula, gruvbox, nord, catppuccin, tokyo-night, one-dark,
  one-half, pi) и пользовательские YAML-темы (`config:theme`), предпросмотр/
  снимки/PTY-тесты; `cdialog` — только опыт, не прямое использование.

### 4.1. Модели и API (ADR-0008/D-20)

- Конфигурация содержит произвольное число провайдеров/моделей (без
  жёсткого лимита; приёмка ≥4 API × ≥16 моделей); у каждого провайдера
  свой API/base-url/auth-ref/proxy, у модели — id/лимиты/capabilities/proxy.
- Прокси (`REQ-CFG-020`, `REQ-LLM-015`): глобальный `http-proxy` в
  `config.yaml`, `providers.<name>.proxy` и
  `providers.<name>.models.<id>.proxy` в `models.yaml`; приоритет прокси
  модели > прокси провайдера > глобальный; схемы `http` (порт по
  умолчанию 3128) и `socks5` (1080), `[user:password@]` необязателен
  (анонимный прокси); пусто на всех уровнях — штатный env-прокси/
  `NO_PROXY`; некорректный URL/схема/порт/частичные credentials
  отклоняются fail-closed без утечки пароля.
- Ссылка `provider/model[:thinking]`; `default-model` поддерживает явную ссылку, `last` (последняя выбранная или default), `default` и `auto` (первая доступная) (`REQ-CFG-012`); переопределение
  модели на уровне субагента/агента (см. §7).
- Управление моделями/провайдерами/энергией (CLI `we config models ...` и
  TUI `/config models`) выполняет одни и те же операции над одной схемой.

## 5. Матрица паритета (базовый срез)

| Область | pi 1.10.0 | opencode v2.4.6 | codewhale 0.10.4 | we 0.0.1 |
|---|---|---|---|---|
| Интерактивный TUI | + | + (mini) | + | + (уровень pi) |
| `-p/--print`, JSON/RPC | + (`-p`, `--mode json/rpc`) | `run --format json` | `exec --output-format stream-json` | + (CLI-001) |
| Модели/thinking | + | + | + | + |
| Сессии: continue/resume/fork/name/import/export | + | + | + (`sessions`, `resume`) | + |
| Инструменты read/bash/edit/write/grep/find/ls | + (powershell Windows) | + | + | + |
| Веб-поиск/чтение страниц | внешнее расширение `web.ts` (`web_search`/`web_fetch`, выкл. по умолчанию, `/web on|off`) | + (встроенные `websearch`/`webfetch`) | не проверено | + (встроенные `web_search`/`web_fetch`, выкл. по умолчанию, `/web on|off`, `REQ-TOOL-004`) |
| MCP | + | + | + | + |
| Расширения/плагины | ext (TS), packages | plugins | plugin bundles | prompt/MCP/skill + Go/Lua/Python |
| Skills | + | + | + | + |
| Prompt templates/slash commands | + | + | + | + |
| Субагенты/агенты | нет в ядре | + | + fleets до 128 | + (MVP базово) |
| Permissions/policies | нет встроенной (trust/extensions) | + (permissions/policies) | + (`ask/accept-edits/plan/auto-review/full-access` + sandbox) | + (`chat` default, `ask/accept-edits/full-access`, approvals once/session/project, `config permissions`, guard/sandbox) |
| Sandbox ОС | нет (рекомендует) | нет по умолчанию | + | нет в MVP (OPEN) |
| Snapshots/undo | нет | + | + side-git | + минимально/OPEN |
| Serve/web/desktop/ACP/pair | нет (RPC/SDK) | + | + (web/app-server/ACP) | отложено/OPEN |
| Receipts/аудит действий | нет | stats | + | + (журнал/аудит) |
| Телеметрия | opt-in? | статистика | по умолчанию ON | нет (отвергнуто) |

Каждый пункт матрицы имеет пометку «берём/отложено/не берём» в
исследовании 0001 §4–7 и `SPEC-I`; `AC-COMPAT-001` — 0 необъяснённых
расхождений. Машинная матрица — `doc/ai/quality/PARITY.tsv` (статусы
`match|planned|accepted|out-of-scope`, `planned`/`accepted`/`out-of-scope`
обязаны иметь причину/ссылку; `open` запрещён), проверка — `make parity`
(`scripts/parity-check.sh`, входит в `make check`).

## 6. Расширения и их доменные правила

- Единая модель: манифест (SPEC-B §4) → валидация/права → рантайм →
  регистрация возможностей; `we ext new/lint/test/pack/install/export/
  import/list` (точные CLI — SPEC-D §5).
- prompt-рантайм: декларативные команды/шаблоны/инструкции/субагенты;
  MCP — как у pi (stdio/HTTP/OAuth/exposure); skills — `SKILL.md`;
  Go/Lua/Python — API `SPEC-D` §5.9; изоляция: Lua in-process sandbox,
  Go/Python — дочерний процесс по JSON-RPC/stdio.
- Права/лимиты по `SPEC-B`/`SPEC-F`; отказ по умолчанию; действия
  аудируются; установка без неявного исполнения.
- Документация автора расширений RU/EN + примеры + `we ext lint` с
  машиночитаемой диагностикой (`REQ-EXT-010`, `REQ-DOC-010`).

## 7. Субагенты/оркестрация

- Конфигурация агента/роли (`agents/*.md` или манифест), выбор модели/
  провайдера (облако/локально), отдельный контекст/сессия, лимиты
  шагов/токенов/времени/параллелизма, передача результата родителю,
  запрет неограниченной рекурсии, наблюдаемость (кто/что/сколько).
- Роутинг auto (малая локальная/большая облачная) — SHOULD, настройка
  через файл конфигурации; ошибки/деградация явные.

## 8. Документация и язык

`D-11`: все комментарии и сообщения (CLI/TUI/скрипты/Makefile/логи/
ошибки/тесты) — English; `IDEA.md`/`doc/SPEC/` — русский (перевод SPEC
на EN отложен); `doc/ai/**`/`AGENT-LOG.md` — русский; пользовательские
руководства/справочники/гайд расширений — RU+EN i18n.

## 9. UX «свободная эксплуатация для каждого» (D-09)

Конкретизация `REQ-UX-001`/`AC-UX-001`: установка одним исполняемым файлом,
отсутствие обязательной регистрации/слежки/платных барьеров, свободная
MIT-лицензия, RU/EN, доступность (клавиатура/диктор/контраст), понятные
ошибки и восстановление, переносимые данные, работа с локальной LLM без
токена, отсутствие телеметрии.
