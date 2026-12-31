# SPEC-D — Интерфейсы, CLI, провайдеры и API расширений

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-D-interfaces.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-30 |
| Статус | ACTIVE |
| Основание | `IDEA.md`, `SPEC.md` §4, RS-0001/0002, D-308–D-309, BUG-0179 |

## 1. Общие положения

Для `REQ-E-013` точка входа Windows передаёт аргументы, стандартные потоки и код завершения через общий CLI без подмены команд. Выбор PowerShell в целевой матрице сам по себе не меняет синтаксис инструмента `bash`.

CLI/TUI используют общее ядро действий. Сообщения/ошибки/логи/справка —
English; пользовательские руководства — RU+EN; `IDEA`/SPEC/`doc/ai` —
русский (`D-11`). Версии контрактов явные (`api-version`, `version`).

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

Несколько команд в одной командной строке разделяются токеном
`-then`/`--then` (один или два ведущих дефиса эквивалентны — контракт
пакета `flag`; `REQ-CLI-011`): `we <команда1> [аргументы] --then <команда2>
[аргументы] ...`. Сегменты выполняются последовательно в одном процессе;
при коде возврата, отличном от 0, следующие сегменты MUST NOT
выполняться, итоговый код — код первого неуспешного сегмента (иначе 0).
Форма со значением (`-then=x`) разделителем не является. Пустой сегмент
до/после `-then`/`--then` — ошибка использования (код 2). После
`--` токен `-then`/`--then` является операндом. Ведущие глобальные флаги
(`--agent-dir`, `-C/--workdir`, `--offline`, `--verbose`, `--log-*`,
`--priv-guard-off`, `--tui-mode`) действуют на все сегменты.

### 2.2. Опции (pi-совместимые; полный список — эталон pi 1.10.0)

| Группа | Опции |
|---|---|
| Режим/вывод | `-p/--print`, `--mode text|json|rpc`, `--export <file> [out]` |
| Модель | `--provider <name>`, `--model <pattern>`, `--models <patterns>`, `--thinking <level>`, `--api-key <key>`, `--list-models [search]` |
| Права/режим | `--permission-mode chat|ask|accept-edits|full-access`, `--full-access`, `--yolo`, `--auto` (алиас full-access), `--priv-guard-off` (legacy-алиас `--priv-guard off`; только процесс, `REQ-SEC-059`), `--redaction-policy ask|mask|send` (переопределение политики redaction на запуск, `REQ-SEC-051`, ADR-0037), `we permissions ...` |
| Сессии | `-c/--continue`, `-r/--resume`, `--session <path|id>`, `--session-id <id>`, `--fork <path|id>`, `--session-dir <dir>`, `--agent-dir <dir>`, `--no-session`, `-n/--name <name>` |
| Инструменты | `-t/--tools <list>`, `-xt/--exclude-tools <list>`, `-nt/--no-tools`, `-nbt/--no-builtin-tools` |
| Ресурсы | `-e/--extension <path>`, `-ne/--no-extensions`, `--no-mcp`, `--skill <path>`, `-ns/--no-skills`, `--prompt-template <path>`, `-np/--no-prompt-templates`, `--theme <path>`, `--use-theme <name>`, `--no-themes`, `-nc/--no-context-files` |
| Промпт/процесс | `--system-prompt <text|path>`, `--append-system-prompt <text|path>` (повторяемый), `--tui-mode fullscreen|regular`, `-C/--workdir <dir>` (рабочий каталог команды; `we -C DIR tui`/`run`/любая команда; `~`/`~/` раскрываются, `~user` отклоняется; ошибка — код 2), `--preview-request`, `--verbose`, `-a/--approve`, `-na/--no-approve`, `--offline`, `-h/--h`, `-help/--help`, `-v/--version` |

`--thinking`: `off|minimal|low|medium|high|xhigh|max` (клампится по
способностям модели). `--models`: точные ID/`provider/model`, fuzzy/
glob/`*`, `:thinking`. `-C/--workdir DIR` (глобальная опция до команды,
`--workdir=DIR`; `~`/`~/` раскрываются в домашний каталог, `~user`
отклоняется fail-closed) меняет рабочий каталог процесса для этой
команды/запуска и является CLI-паритетом TUI `/cd` (`REQ-CLI-007`,
`REQ-TUI-044`): относительный путь разрешается от текущего каталога,
цель должна существовать и быть каталогом, ошибка — `we: --workdir: ...`
и код 2. `--tools`: allowlist или только `+name/-name`
(меняет default); MCP-инструменты сохраняются, если нет `mcp__*`;
`--exclude-tools` — denylist после всего. `--session*`: ограничения
сочетаний как в pi (`--fork` не с `--session/-c/-r/--no-session`;
`--session-id` не с `--session/-c/-r`). Встроенные веб-инструменты
`web_search`/`web_fetch` по умолчанию в набор не входят (выключены при
старте); в CLI их можно явно включить `--tools +web_search,+web_fetch`
(или allowlist) — `REQ-TOOL-004`.
Флаги ресурсов применяются и в `we run`, и в `we tui`: `--skill`/
`--prompt-template` загружают явные скилы/шаблоны, `--no-skills`/
`--no-prompt-templates` отключают обнаружение (явные и конфигурационные пути
загружаются), а конфигурационные `skills`/`prompts`/`themes`, пакеты и
обнаруженные корни учитываются общим резолвером ресурсов. Флаги `--theme`/
`--use-theme`/`--no-themes` в `we run` принимаются для совместимости с pi и
валидируются, но влияют только на интерактивную отрисовку `we tui`.

### 2.3. Подкоманды `we`

| Команда | Подкоманды/назначение |
|---|---|
| `run` | неинтерактивный запуск (сообщение/флаги как у `we -p`) |
| команды файлов | восемь команд верхнего уровня по файлам состояния (ADR-0034): `config`, `models`, `permissions`, `redaction`, `trust`, `auth`, `mcp`, `keys`; каждая — дерево своего файла (`pkg/menu`) и операции: `config` (`show|validate|reload`, файловые операции хоста `init|path|migrate|edit|reset` — CLI-only), `models` (`list|add|edit|remove|provider|model|energy|calibrate`), `keys` (`list|reset|--defaults|<action> <keys|default|disable>`), `mcp` (`list|add|remove|enable|disable|expose|probe|call|login|logout`), `permissions` (`list|allow|deny|revoke|reset|read-all|all|mode`), `trust` (`status|allow|deny|reset|list`), `auth` (`status|set|login|logout|check|print-api-key|print-bearer-token`), `redaction` (`status|preview`); `<путь>` (чтение) / `<путь> <значение>` (запись) / `unset <путь>` (сброс) — путь без префикса команды; старые формы `/config <ветка>`/`we config <ветка>`/`we config get config:<путь>` удалены без исполнения с подсказкой канонической команды (ADR-0008/ADR-0020/ADR-0022/ADR-0028, D-27/D-94/D-99/D-112/D-122) |
| `session` | `list`, `show`, `export`, `import`, `delete`, `fork`, `rename`; `export [--html]` (HTML по `--html` или `.html`/`.htm`; без файла — stdout), `import [--html]` (HTML извлекает встроенный канонический блок, иначе автоопределение; `REQ-SES-003`) |
| `ext` | `new`, `lint`, `test`, `pack`, `install`, `uninstall`, `export`, `import`, `list`, `enable`, `disable` |
| `pack` | пакет/шаринг расширений (`export/import/pack`) |
| `update` | обновление `we`/расширений/каталога моделей (`--extensions`, `--models`, `--all`, `--force`, `--self`) |
| `list` | список установленных источников/расширений |
| `install/remove/uninstall` | алиасы управления расширениями/пакетами |
| `doctor` | диагностика (`--json`, `--probe-local`, `--probe-api`, без секретов; строка/поле `idx` — состояние кэша индекса) |
| `idx` | индекс рабочего пространства: `build [--maps]`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>`, `file <path>`, `map [filter]`, `docs [filter]`, `mcp` (stdio MCP-мост) |
| `version` | вывод версии и метаданных сборки |
| `help` | справка/`--help` |
| `handbook` | встроенный двуязычный справочник: `list`/`<topic>`, `search <query>`, `manual|extensions|faq|features|readme|roadmap|man`, `full`/`all`, `export`, `--lang ru|en`, `--format md|txt`, `--json` (`REQ-CLI-008`, `REQ-DOC-035..037`, ADR-0072) |
| `init` | создание проектных инструкций `AGENTS.md` (и `CLAUDE.md` при `--claude`) в каталоге `[dir]` с подтверждением (`--yes`/TTY `y/N`), без перезаписи (`REQ-CLI-010`, ADR-0083) |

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

### 2.4b. Встроенный справочник `we handbook` (`REQ-CLI-008`, ADR-0072)

- `we handbook` — список тем/разделов (`id`, заголовок, строка описания);
  `we handbook <topic>` — тема слоя 1; `we handbook search <query>` —
  поиск (алиасы глоссария); `we handbook
  manual|extensions|faq|features|readme|roadmap|man [раздел|страница]` —
  полный пользовательский документ слоя 2; `we handbook full`/`all` —
  единый документ с оглавлением; `we handbook export [dir|file]` —
  извлечение (`--format md|txt`, умолчание `md`) с шапкой
  `we <version>+<hash>`, датой и оглавлением.
- Опции: `--lang ru|en` (умолчание из `ui.lang`/локали, запасное `en`),
  `--json` (метаданные тем/разделов). Офлайн, без файлов конфигурации и
  секретов; вывод — stdout; перенос строк (`REQ-CLI-006`); коды 0/1/2.
- TUI: `/handbook …` — модальный read-only пейджер в области транскрипта
  с поиском/навигацией в стиле `less` (`REQ-TUI-046`). Детали — ADR-0072.

### 2.4c. Инициализация проектных инструкций `we init` (`REQ-CLI-010`, ADR-0083)

- `we init [dir] [--yes] [--claude]` — создать `AGENTS.md` (с `--claude`
  также `CLAUDE.md`) по шаблону в текущем или указанном каталоге; `~`/`~/`
  в пути раскрывается. Существующий файл не перезаписывается: ошибка
  `we: init: <файл> already exists`, код 1. Каталог должен существовать и
  быть каталогом (ошибка, код 1); неверные аргументы/опции — код 2.
- Подтверждение: `--yes` — без диалога; на TTY без `--yes` — вопрос
  `y/N` (отмена — код 1); не-TTY без `--yes` — ошибка кода 2 с
  упоминанием `--yes`. Успех печатает `created: <путь>` для каждого файла
  и код 0.
- Создание выполняет хост напрямую (не файловые инструменты агента);
  hard-deny записи в `AGENTS.md`/`CLAUDE.md` агентом (`REQ-SEC-030`)
  сохраняется. Двойники в TUI: `/init` (`REQ-TUI-049`).

### 2.4a. Права, подтверждения и режимы (D-24/ADR-0009)

- По умолчанию (zero-config) — `chat`: действия инструментов требуют
  явного разрешения; в неинтерактивном режиме без approver'а — deny.
- Подтверждение: общее меню доверия — доступ `r`/`w`/`b`, область
  `1` once / `2` session / `3` project / `4` global / `deny`, для `r`/`w`
  покрытие файлов `c` (только точный ресурс запроса) или `a` (`**` — все
  файлы и подкаталоги безусловно в выбранной области); для `bash` без
  шага файлов — `bash *` (все команды, workspace и подкаталоги). То же
  меню/области `once/session/project/global` используются для решений
  `redaction ASK` (`m`/`a`/`d`, `REQ-SEC-050`, ADR-0030).
- Управление правами (просмотр/выдача/отзыв/сброс/режим) — единое:
  - CLI: `we permissions list|allow|deny|revoke|reset|mode|read-all|all`
    (`--scope project|user|session`, `--project PATH`, `--json`);
    `we permissions allow <tool> [resource]` и
    `revoke <id|tool resource>` — симметричные операции одной схемы;
    директивы `read-all`/`all` работают как подкоманды и как аргумент
    `allow`/`deny`/`revoke` (развёртка в правила `**` для
    read-инструментов или всех встроенных инструментов, `REQ-SEC-048`);
  - TUI: команда `/permissions` (тот же сервис: список/добавить/
    удалить/сброс, директивы `read-all`/`all`), режим —
    `/config permission-mode <chat|ask|read-all|accept-edits|full-access|all>`
    (лист `permission-mode`).
- Хранение: `~/.we/permissions.yaml` (JSON `permissions.json` — второй
  вариант; 0600/0700, проекты по каноническому пути workspace;
  `once`/`session` не persist); проектный `.we/permissions.yaml` (JSON
  второй) только deny/ask; managed policy — высший приоритет.
- Простой полный доступ: `--full-access`/`--yolo`/`--auto` (CLI) и
  `/config permission-mode full-access` (TUI, с предупреждением) —
  одношаговое предоставление любых полномочий без ритуалов/правки файлов
  конфигурации; отзыв/сброс — теми же командами/деревом `config`; факт
  включения и предупреждение фиксируются в сессии/аудите.
  Защита от повышения привилегий управляется отдельно: CLI
  `--priv-guard-off` (legacy-алиас `--priv-guard off`; перед командой или в `run`/`tui`),
  TUI `/priv-guard [on|off|status]` (`REQ-SEC-059`).

### 2.4c. Полное управление конфигурацией из CLI/TUI (D-27, ADR-0034)

- Восемь команд верхнего уровня (ADR-0034; `pkg/menu` +
  `internal/config`), по одной на файл состояния: `config`→`config.yaml`,
  `models`→`models.yaml`, `keys`→`keybindings.yaml`, `mcp`→`mcp.yaml`,
  `permissions`→`permissions.yaml`, `trust`→`trust.yaml`,
  `auth`→`auth.yaml`, `redaction`→`redaction.yaml`. Корень команды
  (`we <команда>`/`/<команда>`) открывает дерево своего файла. Пути
  листьев даются без префикса команды и без глаголов `get`/`set`:
  `we config theme` (вывести), `we config lang ru` (установить),
  `we config lang <TAB>` (подсказка `ru|en|auto`),
  `we config unset lang` (сбросить), `we models default-model`,
  `we config limits.bash-timeout-ms`, `we config http-proxy`,
  `we mcp servers.<name>.url`, `we permissions user.rules[].effect`,
  `we keys app.model.select`
  (соответствие «файл → лист» сохраняется для SPEC/документации и
  `show`). Общий разбор токена `pkg/menu.NormalizeToken` допускает
  необязательный ведущий `/`, поэтому CLI и TUI используют одну
  грамматику.
- CLI: `we <команда>` без аргументов на TTY — интерактивный обход дерева
  файла (без TTY — понятная ошибка/usage без зависания);
  `we <команда> <путь>` (чтение значения; секретные листья — статус,
  не значение), `we <команда> <путь> <значение>` (запись; значение
  с пробелами — только в кавычках; пустая строка — значение, не сброс),
  `we <команда> unset <путь>` (удалить/сбросить), `<TAB>` на пути —
  подсказка/выбор из каталога схемы, `<TAB>` на значении — подсказка
  допустимых значений; первый токен после команды разрешается по
  каталогу схемы (операция vs путь), коллизия/неизвестный путь — ошибка
  fail-closed с подсказкой; операции команд: `config` —
  `we config show|validate|reload [<цель>]`; `models` —
  (`list|add|edit|remove|provider|model|energy|calibrate`), `keys`
  (`list|reset|--defaults|<action> <keys|default|disable>`), `mcp`
  (`list|add|remove|enable|disable|expose|probe|call|login|logout`),
  `permissions` (`list|allow|deny|revoke|reset|read-all|all|mode`), `trust`
  (`status|allow|deny|reset|list`), `auth`
  (`status|set|login|logout|check|print-api-key|print-bearer-token`),
  `redaction` (`status|policy|reset|preview`).
  Файловые операции хоста (`init|path|migrate|edit|reset`) остаются
  CLI-only на `we config`; `--genconf*`/`--mkconf`/`--updateconf`/`--showconf`/`--reset`
  сохраняются.
- TUI: `/<команда>` — корень дерева своего файла,
  `/<команда> <операция> [аргументы]` — операция команды
  (`/config show|validate|reload`, `/models calibrate ...`,
  `/mcp probe ...` и т.д.), `/<команда> <путь> [<значение>]`
  (чтение/запись), `/<команда> unset <путь>`;
  в отдельном меню — полный цикл `TAB`/`Shift+Tab` по детям/кандидатам с `(i/N)`, `Enter` —
  вход/применение, `Esc` — назад/отмена (на корне — закрытие меню), ввод
  символов фильтрует; работает во всех режимах
  (fullscreen/regular/plain/`NO_COLOR`). `/models` — единый вход
  провайдеров/моделей/credential/default/энергии/калибровки и CRUD;
  `/keys` — список/правка/defaults/захват комбинации; секретные
  листья `auth` — статус/скрытый ввод, явные `print-*` — отдельные
  операции. Вне команд конфигурации остаются сессии, `/model` (активная
  модель сессии через `pkg/menu`, не меняет `default-model`;
  Ctrl+S-сохранение default и действие `app.model.save` удалены),
  `/thinking`, `/scoped-models`, `/preview-request`, `/help`, `/debug`,
  `/search`, `/ls`, `/pwd`, `/copy`, `/changelog`, `/reload`,
  `/quit`/`/exit` и расширения; approval/trust prompt сохраняются.
- Старые формы удалены без исполнения (legacy не поддерживается,
  ADR-0034): `/config <ветка>` (`/config models`, `/config keys`,
  `/config mcp`, `/config permissions`, `/config trust`, `/config auth`),
  `we config <ветка> ...`, `we config <ветка>:<путь>`
  (`config:theme`, `models:default-model` и т.п.), `/config config ...`,
  а также формы `get`/`set` (`we config get theme`, `/config set theme ru`) —
  все возвращают ошибку с подсказкой канонической команды
  (`/models`, `/keys`, `we config theme`, ...) без исполнения.
  Полное нормативное дерево команд/опций CLI+TUI — приложение `W`
  (`SPEC-W-command-map.md`); расхождение с ним — дефект (`W-INV-02`).
  Активная
  карта алиасов `pkg/menu` пуста; движок поддерживает явные алиасы
  (`Tree.AddAlias`/`ResolveAlias`) для возможного включения отдельным
  решением. Секреты скрыты в общем `get/show/list`; `auth print-*` —
  единственные операции явного вывода credential.
- Ручная правка файла равноправна: комментарии из go doc сохраняются;
  `make confdocs-check` проверяет дрейф; изменения применяются «на лету»
  там, где возможно, иначе `/reload`/перезапуск с явным статусом.
  Для `provider-auto-resume.*` — только перезапуск процесса, не `/reload`
  (`REQ-CFG-022`, проверка `AC-CFG-12`).
- Тема: `theme` в дереве `we config`/`/config` (или `theme` в файле
  конфигурации, флаг `--theme`/`--use-theme`); встроенные и пользовательские
  YAML-темы; Escape-цвета/атрибуты (SGR), fallback 256/16/без цвета
  (`NO_COLOR`, `TERM=dumb`).

### 2.4b. Маскирование данных (D-25/ADR-0010, ADR-0030)

- Библиотека: redaction — публичная библиотека `pkg/redact` (stdlib-only,
  без импортов `internal/*`): движок (`Engine`, `Options`, `Policy`,
  `Markers`, `Entity`, `Candidate`, `StreamDecoder`, `Mask`/`Unmask`/
  `Unresolved`/`Preview`/`Replacement`, `MaskValue`/`MaskFragments`), детекторы
  `pkg/redact/detect` (реестр шаблонов: сложное выражение + `capture`(ы) +
  валидаторы/контекст + правило замены; встроенная zero-config
  `embedded.yaml` без словарей; внешние библиотеки YAML (основной формат)/JSON (резервный)/TXT —
  `Load`/`LoadFile`/`Merge`, `Options.Libraries`/`Library`,
  `Engine.LoadLibrary*`), преобразование `pkg/redact/transform` (правила
  `Rule`: классы символов, `preserve`, контрольные суммы, структурные
  генераторы), пользовательские словари `pkg/redact/dict` (встроенных
  списков слов нет), vault в памяти (`REQ-SEC-053`, `REQ-SEC-055`,
  `REQ-ARCH-007`, ADR-0043/ADR-0045). Формат библиотеки шаблонов и способы
  маскировки документированы в руководстве RU/EN (приложение B).
- Формат-сохраняющая маскировка (`REQ-SEC-054`): подстановка сохраняет
  форму и категорию значения (путь — вложенность/расширение; URL — схема/
  сегменты/имена query-параметров/порт/fragment; домен/email — `.invalid`/
  `.example`; ФИО/имя — человеческое имя; телефон — формат; ИНН/СНИЛС/
  карта/IBAN/паспорт — длина/разделители и валидная контрольная сумма
  (ИНН 10/12, СНИЛС, ОГРН/ОГРНИП, Луна, IBAN, контрольный ключ счёта по
  БИК; БИК сохраняет последние 3 цифры); UUID — та же версия; IP —
  документационные диапазоны; MAC; секрет/токен — префикс/длина/алфавит/
  структура; пароль — длина/класс; приватный ключ — PEM того же типа); при отсутствии правила — «аналогичная белеберда» того
  же алфавита/длины/регистра/пунктуации; placeholder — крайний fallback;
  контракт системного промпта для surrogate-режима — «значения заменены
  синтетическими аналогами той же формы; используй как есть; не угадывай
  оригинал».

- Файл конфигурации: `redaction.policy` (`ask` default | `mask` | `send`),
  `redaction.entities`,
  `redaction.allowlist`, `redaction.tags`, `redaction.style`,
  `redaction.surrogate-guard` (`auto|off|warn|reject`, default `auto`)
  (`surrogate` — формат-сохраняющая маскировка, основной режим и default;
  `placeholder` — fallback/совместимость; аварийное отключение/откат —
  `style: placeholder`, `policy: send`, `Enabled: false`; интеграция в
  `we` — `PLAN-0098` S2),
  `redaction.markers.{enabled,prefix,as-is-prefix,close,escape}`
  (default `true`, `#hide[`, `]`, `\`); в командах — листья `config` (`redaction.*`)
  и операции команды `redaction`. Проектные политики — в пользовательском хранилище
  `~/.we/redaction.yaml` (0600, по каноническому workspace); проектный
  `.we/config.yaml` может только ужесточать (`ask`/`mask`), не `send`.
- Шаблоны redaction: файл `<agentDir>/redaction-templates.yaml` (каталог
  `WE_AGENT_DIR`/`paths.agent-dir`/`~/.we`) — редактируемая копия встроенной
  библиотеки; при наличии заменяет embedded как базовая, при отсутствии
  используется embedded (`go:embed`); `we redaction templates --write`
  (TUI `/redaction templates write`) создаёт копию умолчаний (атомарно, 0600;
  без `--force` существующий файл не перезаписывается), `we redaction
  templates` печатает embedded YAML; правка — обычным редактором, полнота
  TUI/CLI-управления (`INV-CFG-002`) на файл не распространяется.
- CLI: `we redaction status|policy|reset|preview` — статус
  (`redaction: enabled`, `policy`, `effective-policy`, `effective-source:
  user|project`, `project-policy`; `--json` — те же поля),
  эффективная политика по областям, сброс и маскированный предпросмотр
  без отправки (provider-форма); настройки
  меняются через `we config redaction.*` / `... redaction.* <значение>` /
  `... unset redaction.*` (например,
  `redaction.policy`, `redaction.style`,
  `redaction.markers.*`) и `we redaction policy [ask|mask|send]
  [--scope user|project]` (без аргументов — показать; глаголы
  `get`/`set`/`show` — ошибка код 2 с подсказкой канона, `SPEC-W`
  `W-REQ-07`), `we redaction reset [--scope ...]`. Отдельные команды
  переключения redaction/маркеров/
  стиля вне дерева удалены.
- TUI: `/config` (листья `redaction.*`, подсказки и
  предупреждения), `/redaction status|policy|reset|preview
  [<текст>]` и `/preview-request`; `/redaction policy
  [ask|mask|send] [session|project|global]` (без аргументов —
  показать; значение без области открывает выбор области; явная
  область применяется сразу; глаголы `set`/`show` отклоняются с
  подсказкой); при `ask` и кандидатах показывается
  inline-меню в едином стиле approval/trust (`[redaction]`, действие
  `m`/`a`/`d`/Esc и область `1 once`/`2 session`/`3 project`/
  `4 global`, `?` — справка; `m`/`a` + `2/3/4` = `maskAll`/`sendAll`),
  кандидаты показываются в локальном диалоге парами «значение →
  подстановка» (`KIND: "value" -> "replacement"`, до четырёх уникальных
  на тип, без `***`; подстановка точная для `m`, для `a` — пометка «send
  raw values without replacement»), сырые значения диалога не пишутся в
  транскрипт/сессию/аудит/логи,
  один вопрос на исходящий запрос; при политике ≠ `ask` — индикатор в
  футере/статусе; `#[...]` при `prefix: "#["` — с предупреждением о
  Rust. В неинтерактивном режиме без approver'а `ask` — ошибка с
  указанием причины/типов и `--redaction-policy mask|send` без вызова
  провайдера; в RPC/расширениях — событие запроса решения (кандидаты:
  `kind`, `count`, `replacements` = `[{value, replacement}]`, только
  локальному клиенту для показа диалога, без записи в логи) и ответ
  `mask|send|cancel` + `scope`; маскирование
  действует для всех провайдеров/режимов.

### 2.4d. Индекс рабочего пространства и MCP-мост (`we idx`, D-127/D-128)

- **Хранилище v2.** Кэш индекса — JSON `schema-version` (2; прежнее
  описание v1 устарело) вне
  репозитория: `${XDG_CACHE_HOME:-~/.cache}/we-idx/<workspace-hash>.json`
  (`WEIDX_CACHE` переопределяет каталог), файл 0600, каталог 0700,
  атомарная запись через временный файл, чтение с `O_NOFOLLOW`.
  Содержимое: `root`, `module`, `commit` (git HEAD), `built`, `files`
  (путь/размер/`mtime-ns`/kind/строки/пакет/импорты), `decls`
  (имя/вид `func|method|type|const|var`/получатель/файл/строка/конец/doc),
  `sections` (путь/заголовок/уровень/начало/конец), `docs`
  (путь/строки/заголовок), `pkgs` (импорт-путь/`dir`/файлы/тесты/строки/импорты).
  Формат открытый: другие агенты MAY читать кэш v2 самостоятельно.
- **Первый многоязычный индекс (`REQ-IDX-010`).** SQLite вне репозитория в том же
  каталоге, под отдельным именем на корень. Записывать БД вправе только
  хост; расширения и внешние читатели MUST NOT изменять её напрямую.
  Сохранённый v2 после
  перехода не обновляется и не является источником актуальных данных.
  Откат — прежний клиент и явное перестроение v2 из дерева. Для чтения
  без привязки к БД — CLI/MCP либо `we idx export [--root DIR]`: JSON в
  stdout из одной транзакции
  с проверкой доступа и маскировкой. Экспорт MUST сохранять представление
  данных v2 для прежних форматов, включая типы, порядок записей, отсутствие
  необязательных полей, различие `null` и `[]`, точные целые `mtime-ns`.
  Экспорт v2 содержит только прежние форматы. При ошибке или неполном
  разборе файла этой проекции успешный JSON-снимок не выводится.
  Несовместимое расширение требует отдельной версии экспорта. Сводка
  `build --json` и ответы запросов не заменяют экспорт. Схема SQLite и
  переход прямых читателей документируются до включения по умолчанию.
- **Свежесть.** Перед запросом сверяются снимок файлов (размер+`mtime`)
  и git `HEAD`. В первой реализации на SQLite сверяется также содержимое допустимых файлов при
  неизменных размере и `mtime`. При отсутствии или устаревании кэша либо несовместимой
  версии схемы хранилища индекс перестраивается автоматически; изменение
  только версии JSON-экспорта не требует перестроения БД. При совместимой
  схеме обновление инкрементальное (ручной `make index`
  нужен только для статических карт `doc/ai/index/`).
- **Карты `doc/ai/index/`.** Статические карты MUST соответствовать
  дереву: гейт `make index-check` (`tools/indexmaps` → `idx.CheckMaps`)
  рендерит карты в памяти и сверяет их с файлами без записи, игнорируя
  изменчивую строку заголовка `# commit:`/`built:`; расхождение — код 1
  со списком файлов; гейт входит в `make check` (`REQ-IDX-007`).
- **CLI.** `we idx build [--maps] | check | stats | search <text> | sym
  <name> | refs <name> | file <path> | map [filter] | docs [filter] | mcp`;
  общие опции `--root DIR`, `--json`, `--limit N` (по умолчанию 200,
  максимум 500); коды возврата: `0` — успех, `1` — нет попаданий /
  кэш устарел/отсутствует / ошибка выполнения, `2` — ошибка
  использования/аргументов. `build` печатает сводку (`files/decls/docs/
  packages`, путь кэша), `--maps` пересобирает
  `doc/ai/index/{PACKAGES,DOCS,README}.txt`. `check` проверяет без
  пересборки; `stats` печатает состояние/`schema-version`/размеры.
  Вывод попаданий: объявления/секции/документы — компактный
  `path:start-end`, упоминания (`refs`) — `path:line` с текстом строки;
  `map` — строка пакета (`files=`, `tests=`, `lines=`); `docs` — документ.
  Секретоподобные значения редактируются; симлинки/двоичные файлы/секретные
  файлы не индексируются; `we doctor` показывает состояние кэша.
- **Инструмент агента `idx`.** Read-only инструмент по умолчанию (набор
  `read`/`grep`/`find`/`ls`/`idx`/...), вход: `action`
  (`search|sym|refs|file|map|docs|stats`), `query`, `limit`; вывод —
  компактный текст `path:start-end`/`path:line` с лимитом размера;
  ошибки валидации/действия — результат с `IsError=true`; нет
  попаданий — `no matches`; права: `read-all`/`all`-директивы,
  read-гранты каталогов, режимы `ask|accept-edits|full-access`.
- **MCP-мост `we idx mcp`.** stdio, JSON-RPC 2.0, по одному JSON-объекту
  на строку, без сетевых портов. Методы: `initialize` (результат:
  `protocolVersion` — эхо версии протокола клиента или `2024-11-05`,
  `capabilities.tools`, `serverInfo` `{name: "we-idx", version}`),
  `notifications/initialized` (без ответа), `ping` (`{}`), `tools/list`,
  `tools/call`. Инструменты: `search {query, limit?}`, `symbol {name,
  limit?}`, `refs {name, limit?}`, `file {path, limit?}`, `map {filter?}`,
  `docs {filter?}`, `stats {}`. Результат `tools/call`:
  `{content:[{type:"text",text}], isError}`; неизвестный инструмент /
  неверные аргументы — `isError=true`; ошибки протокола — JSON-RPC коды
  (`-32700` разбор, `-32600` запрос, `-32601` метод, `-32602` параметры).
  Ограничения: `limit` ≤500, размер текста ≤64 KiB (`...[truncated]`),
  размер запроса ≤1 MiB.

### 2.5. Совместимость флагов/расширений

Длинные флаги встроенных команд (CLI и TUI slash-команд) и long-флаги
расширений (`flags` манифеста/`registerFlag`) допускают запись с одним или
двумя ведущими дефисами, как в пакете `flag` Go: `-html` ≡ `--html`,
`-path FILE`/`-path=FILE` ≡ `--path FILE`/`--path=FILE` (`REQ-CLI-009`);
одиночный `-` — операнд, `--` завершает разбор, неизвестный short-флаг —
ошибка. Глобальные флаги (`--log-*`, `--version`, `--help`,
`--agent-dir`, `-C/--workdir`) — до команды; флаги команды — после
команды; pass-through для `run`/`-p` (`SPEC-C` §2).

## 3. TUI

Полный нормативный паритет — `SPEC-T-tui-pi-parity.md`: экран/зоны
(документ+док, заголовок, транскрипт, редактор, pending-зона, футер),
клавиши (`tui.*`, `app.*`), slash-команды, потоки (очереди
steering/follow-up, `@`/`!`/`!!`, сессии/дерево, модели/thinking,
настройки/доверие/MCP/расширения), визуальный язык, семантические
токены тем, возможности терминала (дифф/синхросцена, bracketed paste,
Kitty/modifyOtherKeys, мышь/выделение/OSC 8, OSC 133/7501), UI-API
расширений и приёмка `AC-TUI-01/02/03`. Детализация — `REQ-TUI-001..033`,
разбор принципов pi 1.10.0 — `doc/ai/research/0005.pi-tui-deep-analysis.md`.
Встроенные веб-инструменты `web_search`/`web_fetch` по умолчанию при
старте/новой сессии выключены и не попадают в набор модели; TUI-команда
`/web on` включает их в текущей сессии, `/web off` выключает; команда
входит в реестр, автодополнение и `/help` (`REQ-TOOL-004`, `SPEC-V`).
Настройки/состояние в TUI — через единое дерево `/config` и `/config`
ветки (`models`, `keys`, `mcp`, `permissions`, `trust`, `auth`), полный
`TAB`/`Shift+Tab`-цикл; активный выбор модели `/model` использует
`pkg/menu` в режиме выбора и не сохраняет `default-model`.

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

### 4.1. pi-совместимые ключи ресурсов (D-134)

- `extensions.dir` (string) и `paths.extension-dir` (string) переопределяют
  каталог обнаружения пользовательских расширений (приоритет:
  `extensions.dir` > `paths.extension-dir` > `<agentDir>/ext`); применяются в
  обнаружении расширений, `we ext`, MCP-расширениях, TUI-ресурсах и `we doctor`.
- `extensions.paths` ([]string) — дополнительные локальные файлы/каталоги
  расширений с семантикой явных `-e/--extension` путей (объединяются с CLI,
  CLI не переопределяется); `we ext list` и рантайм учитывают их.
- `extensions.sources` и `extensions.catalogs` ([]string) — дополнительные
  локальные корни обнаружения (каталоги или файлы манифестов). Нелокальные
  спецификации (`npm:`, `git:`, `http(s)://`, `ssh://`) пропускаются с явным
  предупреждением (без сети/Node, `D-48`), никогда не игнорируются молча.
- `extensions.enabled`/`extensions.disabled` ([]string) объединяются с
  состоянием `extensions.yaml`: запись в `disabled` побеждает всё; непустой
  `enabled` включает только перечисленные расширения; иначе действует
  сохранённое состояние (по умолчанию включено). Учитывается в загрузчике
  расширений, MCP, TUI-ресурсах и `we ext list`.
- `extensions.default-permissions` ([]string) — имена способностей, выдаваемых
  расширениям дополнительно к манифесту: `fs`, `net`, `exec`, `secrets`,
  `model`, `agent`, `session`, `storage`, `events`, `ui`, `config`. Записи
  манифеста приоритетнее (значение манифеста не расширяется); неизвестные имена
  дают предупреждение и игнорируются; способности вне явного списка не
  выдаются (deny-by-default сохраняется).
- `paths.agent-dir` (string) — эффективный каталог агента для ресурсов,
  состояния (extensions/MCP/auth/trust/permissions), сессий и `we doctor`,
  когда не заданы `--agent-dir`/`WE_AGENT_DIR` (они приоритетнее).
  Расположение загружаемого файла конфигурации при этом не меняется.
- `packages` ([]PackageConfig{source, autoload, extensions, skills, prompts,
  themes}) — локальные пакеты: `source` разрешается относительно каталога
  агента (поддерживаются `~` и абсолютные пути); нелокальные источники
  пропускаются с предупреждением. Пакет — каталог со стандартными
  подкаталогами `extensions/`, `skills/`, `prompts/`, `themes/`; при наличии
  `package.json` с объектом `pi` учитываются его массивы
  `extensions`/`skills`/`prompts`/`themes` (пути относительно корня пакета,
  простые шаблоны `*`). `autoload: false` пропускает автоматическую загрузку.
  Списки пакета фильтруют/выбирают ресурсы этого пакета (пусто — все
  стандартные). Пакеты участвуют в обнаружении расширений, загрузке
  skills/prompts/themes в `we run` и `we tui`, а также в `we ext list` и
  `we doctor`.
- `skills`, `prompts`, `themes` ([]string) — явные локальные пути ресурсов,
  загружаемые в `we run` и `we tui` наряду с обнаруженными корнями, пакетами
  и явными флагами `--skill`/`--prompt-template`/`--theme`.
- `we doctor` сообщает эффективный `agent-dir`, `extension-dir`, корни
  расширений (`extension-roots`), число пакетов (`packages`), счётчики
  `extensions-enabled`/`extensions-disabled` и предупреждения (включая
  пропущенные нелокальные источники), не раскрывая секретов.

## 5. API РАСШИРЕНИЙ (основной раздел)

### 5.1. Манифест (`manifest.yaml|json`)

Поля: `name`, `version` (SemVer), `api-version` (`"1"`), `runtime`
(`prompt|lua|go|python|mcp|skill`), `description` (`{ru,en}`), `entry`,
`permissions` (fs/net/exec/secrets/model/tools/limits/log/net-ask/session-state/db/listen/providers/auth), `provides`
(tools/commands/hooks/providers/renderers), `flags`, `dependencies`,
`config` (схема параметров), `logger` (подсказки `level`/`format`), `ui` (опционально), `hash`/`signature` в
пакете. `provides` поддерживает ключи `tools`, `commands`, `hooks`,
`providers`, `renderers` (записи `providers`/`renderers` — список карт с
`name`; у `providers` — `api`, `base-url`, `api-key-env`, `headers`,
`proxy`, `models`; у `renderers` — `kind` `message|entry|tool`). Схема/валидация — `we ext lint` (JSON-вывод ошибок).

### 5.2. Capability-API (единый для всех рантаймов)

Для Lua точный перечень публичных имён — [SPEC-X](SPEC-X-lua-api.md).

Объект контекста/API (имена — стабильные, JSON-совместимые):

| Группа | Методы (минимум) |
|---|---|
| Инструменты | `registerTool({name, description, schema(JSON Schema), handler, permissions?, render?})` |
| Команды | `registerCommand(name, {description, args?, handler, completion?})`; `registerShortcut(key, {handler, description})`; `registerFlag(name, {type, description})` |
| События | `on(event, handler)`; список событий — §5.6 |
| Файл конфигурации | `config.get(key)`, `config.set(key,value)` (в рамках разрешённой схемы), `config.schema()` |
| Права/безопасность | `permissions` (read-only), `secrets.get(name)` (только разрешённые), `fs.read/write/list` (в пределах прав), `net.request` (домены прав; `net-ask` подтверждает неизвестный хост в UI), `exec.run` (командные права) |
| HTTP-сервер | `we.http.serve({host?, port?, token?, tls?, routes})` → `url()`, `port()`, `stop()` (`permissions.listen`: `true` — только loopback, список `host:port`; Bearer-токен, TLS 1.2+, лимиты) |
| WebSocket | `we.ws.connect(url, opts?)` → `send`/`receive`/`close`/`subprotocol`; `we.http.serve({..., ws={["/path"]=fn}, ws_subprotocols?, ws_compression?})` → события `open`/`message`/`close`, `conn.send/close/subprotocol` | `permissions.net`/`net-ask` (клиент), `permissions.listen` (сервер); TLS, Bearer, лимит 1 МиБ; subprotocols ≤16, сжатие `off`/`context`/`no-context` |
| HTTP-клиент | `net.request(url, opts?)` с `timeout_ms`, `max_bytes`, `encoding` (`text`/`base64`), `body_base64`, `follow_redirects` | `permissions.net`/`net-ask`; redaction текста, same-host редиректы, лимиты |
| Модель/агент | `model.complete(messages, opts)`, `model.list()`, `model.current()`, `model.select(ref)` (в пределах права `model`), `agent.spawn(role, prompt, opts)` (если разрешено), `session.messages` (read-only) |
| Провайдеры | `we.providers.register(spec)`, `we.providers.remove(name)` (`permissions.providers: true`; провайдер в памяти, владелец-расширение, конфликт с настроенным запрещён) |
| Учётные данные | `we.auth.set(provider, type, secret)`, `we.auth.status(provider)`, `we.auth.delete(provider)` (`permissions.auth`: allowlist имён; `auth.yaml` 0600; секрет не возвращается) |
| OAuth | `we.oauth.device_start(opts)`, `we.oauth.token(opts)` | `permissions.auth` (provider) + `permissions.net`/`net-ask` (endpoint); form POST, лимит 64 КиБ, `{error=code}` без утечки секретов |
| OAuth browser PKCE | `we.oauth.authorize_start(opts)` → `{handle,url,redirect_uri,opened,expires_in}`, `authorize_poll(handle)` → `{pending}`/`{error}`/токен, `authorize_cancel(handle)` | `permissions.auth` + `permissions.net`/`net-ask`; loopback callback, state/PKCE S256, динамическая регистрация, таймаут 100..900000 мс |
| Базы данных | `we.db.open(name)`, `we.db.list()` (`permissions.db`): `exec`, `query`, `transaction`, `user_version`/`set_user_version`, `close` (изолированные SQLite, `REQ-EXT-062`) |
| UI/вывод | `ui.notify`, `ui.prompt` (только в TUI/CLI-совместимом виде), `ui.setWidget`/`ui.clearWidget`, `registerMessageRenderer/EntryRenderer/ToolRenderer` (TUI), `log.*` |
| Журналирование | `we.logger.flood/trace/debug/info/warn/error(message, fields?)` — Lua, `permissions.log: true`, `~/.we/logs/ext/<name>.log` |
| Сервис | `we exec/argv` (если разрешено), `we.storage.get/set/delete/list/namespace` (per-extension), `we.session.state.get/set/delete/list` (`permissions.session-state`), `we.db.open/list` (`permissions.db`), `events.emit` (внутренние) |
| Контекст | `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms` — обновляются хостом перед вызовом tool/command/flag/renderer/event/filter/request_append |

Представление ответа (`REQ-EXT-001`, `AC-TUI-01`, D-273). В TUI
`registerMessageRenderer("assistant_markdown", {handler=...})` принимает
`args.input.text` и возвращает Markdown до штатного рендера готового блока
ассистента. Не применяется к дельтам, инструментам или пользовательскому вводу.
Успешный прежний рендерер `assistant` имеет приоритет. При ошибке, недопустимом
UTF-8, управляющих символах кроме LF и TAB, пустом или превышающем 1 МиБ
ответе сохраняется оригинал. Преобразованный Markdown кэшируется для повторной
раскладки без повторного вызова расширения; источник для истории, контекста
и копирования исходного ответа не меняется. Не добавлять загрузку изображений
через преобразование. Рендерер не является признаком успешного завершения.

Доставка `registerShortcut` в Lua (`REQ-EXT-001`, `AC-TUI-01`, UI-080):
в интерактивном TUI при свободном основном редакторе хост вызывает
`handler({key=...})` один раз на декодированное свободное сочетание
Ctrl/Alt с латинской буквой. Штатные назначения, навигация, диалоги, меню,
подсказки, занятый агент и скрытый редактор имеют приоритет. Дополнительно
расширение MAY зарегистрировать `escape`: хост вызывает его обработчик перед
штатной отменой, поглощает нажатие только при возврате `true`; `nil`,
`false` или ошибка оставляют штатное действие `app.interrupt` (Escape).
Для остальных сочетаний возвращаемое значение игнорируется.
Нормализация как у клавиш TUI; совпадение нескольких обработчиков отключает
сочетание. Регистрация без функции остаётся описанием. Только пользовательские
установки с однозначным именем; не передавать содержимое ввода или произвольные
нажатия. Обработчик не является инструментом или командой, не получает новых
прав. Вызов синхронный, бюджет Lua не более секунды, `events.emit` недоступен.
Если VM занята обратным вызовом таймера, хост MUST делать одно ограниченное
ожидание не более 50 мс; планировщик таймеров MUST NOT допускать новый callback
во время этого ожидания и MUST быть разбужен после его окончания. По истечении
срока или ошибке ожидания нажатие MUST NOT ставиться в очередь и возвращает
различимую ошибку занятости. Ошибка не раскрывает текст Lua.
Проверка: два последовательных нажатия при непустом черновике, сохранение
текста, приоритет штатных действий, отказ при конфликте и вне редактора,
поглощение и возврат `escape` по возвращаемому значению обработчика,
`TestLuaShortcutWaitsForBusyVM`, `TestLuaShortcutIsolation`,
`TestLuaTimersDeferForShortcutWait`.

Операции Lua в обработчике сочетания (`REQ-EXT-001`, `AC-TUI-01`, UI-080):
`we.ui.getEditorText()` читает видимый буфер без раскрытия вставок (`editor-read`);
`we.ui.setEditorText(text)` и `we.ui.insertEditorText(text)` заменяют буфер
или вставляют текст в позицию курсора с undo (`editor-write`);
`we.session.submitText(text)` отправляет непустой буквальный запрос только при
пустом редакторе (`editor-submit`), минуя команды, маркеры вставок, раскрытие
`@` и очередь; обычные маскирование и права агента сохраняются.
Каждое право требует boolean `true` в манифесте и уникальной пользовательской
установки (`~/.we/ext/<name>`). Объявленное право действует автоматически
(zero-config), без ручного правила `permissions allow`; явное `deny`/`ask` в
`permissions.yaml`, запрет managed policy или отключение расширения запрещают
вызов. Доверие workspace относится к проектным ресурсам и не гейтит capability
установленного пользовательского расширения. Проверка при вызове и перед применением,
отказ при смене области. Вне сочетания методы недоступны. Ошибка — исключение Lua.
Чтение возвращает исходный текст. На одно успешное нажатие допускается одно
изменение либо отправка; ошибка обработчика отменяет эффект. Строки UTF-8 до
64 КиБ, из управляющих символов только LF. Изменение редактора отклоняется,
если результат начинается с `/` или `!` после обрезки пробелов, содержит
маркер вставки либо `@` на границе вложения. Приёмка: независимые отказы,
снятие разрешения, undo, отсутствие эффекта после ошибки, буквальный запрос.

Фоновые задачи Lua (`REQ-EXT-001`, D-269). В живой доверенной области сессии
`we.exec.start(command, argv, opts?)` запускает разрешённую `exec` программу без
оболочки с аргументами, окружением и раздельными потоками как у `capture`.
Нужны явное `permissions.session-tasks: true` и уникальная пользовательская
установка; объявленное право действует автоматически (zero-config), а явное
`deny`/`ask`, запрет managed policy или отключение расширения блокируют его.
Доверие workspace не проверяется. Право таймера не заменяет его и не требуется.
Недоступно при инициализации, в фильтре и `request_append`.
Срок 1–300000 мс, по умолчанию 300000; оба потока вместе до 1 МиБ и не выше
лимита результата VM. На владельца допускается 4 задачи, на хост 16, на процесс
32, включая невыданные результаты. Переполнение — отказ, без очереди.

Успех `start` возвращает непрозрачный ID, не гарантию успешного запуска ОС.
`we.task.status(id)` → `running`, `completed`, `failed`, `cancelled` либо
`timed_out`; `we.task.cancel(id)` → `true` только для первого запроса остановки
активного задания, `false` для уже завершённого или отменяемого. Отмена не
освобождает слот до фактического выхода. `we.task.result(id)` однократно
потребляет итог `{status, value?}`; `value` — результат `capture` для завершившегося
процесса, включая ненулевой код. Срок выдачи — 60 с после завершения.
Отказы жизненного цикла — `nil, {code=...}`, ошибки аргументов и `exec` как у
`capture`. Потеря разрешения, смена сессии, ветви, каталога или поколения VM
исключают выдачу старого результата. Остановка не отменяет уже выполненные эффекты.
Проверка: `TestLuaTasks`, `TestProductionLuaTasks`, `make lua-api-check`.

Интерактивные процессы Lua (`REQ-EXT-001`, D-274): `interactive=true` в опциях
`we.exec.start` включает три раздельных канала без PTY, несовместимо с `stdin`
и `task.deliver`. Первый срез — Linux; на других ОС `unavailable` до проверки
отмены блокирующего I/O и наследования дескрипторов. Права, срок, область, отмена и однократный итог как у D-269.
Без этой опции поведение не меняется. `capture` опцию не принимает.

- `we.task.write(id, data)` принимает непустую строку байтов до 16 КиБ целиком
  в FIFO до четырёх ожидающих порций плюс одна в записи. `true` подтверждает
  постановку, не чтение процессом. При заполнении — `nil, {code="would_block"}`
  без принятия байтов. `we.task.closeInput(id)` закрывает приём и после очереди
  посылает EOF. Возвращает `true` один раз, затем `false`; запись после закрытия
  возвращает `input_closed`. Отмена не ждёт опустошения очереди.
- `we.task.read(id)` для интерактивного процесса читает stdout,
  `we.task.readError(id)` — stderr. `{data, eof, truncated, status}` содержит
  непрочитанные байты данного канала; пустая строка не означает EOF, EOF
  не означает завершение процесса. Границы сообщений и UTF-8 не гарантированы.
  Лимит непрочитанного на канал — 64 КиБ или меньший предел VM. При переполнении
  сохранить префикс, прекратить накопление на этом канале и до конца выставлять
  `truncated=true`, продолжая дренировать процесс. Не склеивать через потерю.
  Итоговый захват D-269 имеет отдельный общий бюджет и не уменьшается чтением.
- Методы не ждут готовности канала. Для других задач новые операции возвращают
  `not_interactive`; прежний `read` модели не меняется. При отмене или ошибке
  не выдавать остатки. Проверка: `TestLuaInteractive`, `TestProcessPipes`,
  `make lua-api-check`.

Фоновые запросы Lua (`REQ-EXT-001`, D-270) используют `session-tasks` и
`we.task` на условиях выше, без доступа к интерфейсу из рабочего потока.
`we.net.requestAsync({url=..., method?, ...})` требует статического допуска
`permissions.net` без `net-ask`, наследует ограничения `net.request`. Ответ
HTTP, включая 4xx/5xx, даёт `completed` с `value.status`, `headers`, `body`,
`truncated`. `we.model.completeAsync(messages, {model=..., ...})` требует
`permissions.model`, непустого массива сообщений и явного идентификатора
модели; `completed` возвращает `value` как у `model.complete`.
До допуска проверяются права и форма вызова, параметры копируются. Общий
лимит JSON параметров и отдельно ответа — по 1 МиБ или меньший предел VM.
`timeout_ms` — целое 1…300000, по умолчанию срок задачи 300000 мс; более
короткие ограничения хоста сохраняются. Превышение срока задачи — `timed_out`;
ошибка транспорта, провайдера, параметров на стороне хоста или слишком большой
ответ — `failed`, без необработанного текста ошибки. Дедлайн отменяет контекст;
хост обязан прерывать работу по нему, поддерживать конкурентные вызовы и не
трогать UI из задачи. Итог публикуется после выхода исполнителя. Лимит JSON
ограничивает сохраняемые данные, не пиковую память транспорта и сериализации. Проверка: `TestLuaRequestTasks`,
`TestProductionRequestTasks`, `make lua-api-check`.

Поток модели (`REQ-EXT-001`, D-271): `we.model.stream(messages, opts)`
даёт ID с теми же правами и итогом, что `completeAsync`. Только текстовые
дельты, после потокового восстановления подстановок, без рассуждений и
инструментов. `we.task.read(id)` забирает накопленные фрагменты как одну
строку `text` и возвращает `{text, truncated, status}` без ожидания новых
данных. Пустая строка не означает окончание. Непрочитанный буфер ограничен
64 КиБ либо меньшим пределом VM. При переполнении дальнейшие фрагменты
не принимаются, `truncated=true` сохраняется до конца; результат нужно
получить через `result`, а не дописывать к предварительному тексту. Для
непотоковой задачи — `nil, {code="not_stream"}`. Отмена и ошибка очищают
невыданный текст, `result` потребляет ID вместе с остатком. Нет гарантии
промежуточных данных у провайдера без потоковой выдачи. Проверка —
`TestProductionRequestTasks`, `TestLuaStreamBuffer`.

Однократная доставка (`REQ-EXT-001`, `AC-TUI-01`, D-272): только в обработчике
сочетания в пустом редакторе `we.task.deliver(id, "insert"|"submit")` резервирует
единственную операцию редактора этого нажатия для `we.exec.start` из того же
вызова. Нужны `session-tasks`, `exec` и независимо `editor-write` либо
`editor-submit` с повторной проверкой. Возврат `true` означает регистрацию,
не завершение. Недопустимый вызов вызывает исключение. Результат потребляет
TUI, а не `task.result`. Только нулевой код выхода, непустой UTF-8 stdout до
64 КиБ без усечения потоков, ограничения A2. Отправка буквальная. Ошибка
обработчика, следующий ввод, включая Esc, смена области, занятый или скрытый
редактор, отмена, истечение результата либо потеря прав исключают доставку.
Ожидание не переносится в историю. Проверка: UI-080 и `TestLuaTaskDelivery`.

Ограничения: никаких прямых `os/exec`/`net`/`fs` вне API; вызовы
асинхронные; ошибки структурированные (`{code,message,details?}`); таймаут
и отмена через `ctx.signal`/`ctx.cancel()`; версия API — `api-version`.

Уточнения реализованного контракта: `config.*` принимает канонические
ключи команды `config` (`<key>`), `config.schema()`
описывает дерево схемы, секретные листья маскируются; `net.request`
учитывает `permissions.net`, `permissions.net-ask` (подтверждение
неизвестного хоста через UI, один раз на процесс), offline/proxy и redaction; `model.complete`
разрешает модель через конфигурацию и зарегистрированные расширением
провайдеры; `session.messages` — read-only копия; `storage.*` хранится в
`~/.we/ext-state/<name>.json` (0600); `we.db.*` хранится в
`<agentDir>/ext-db/<name>/` (0700, файлы 0600, `REQ-EXT-062`);
`events.emit` доставляется
подписчикам хуков после возврата текущего вызова рантайма. Декларативные
`providers` из `provides`/рантайма проверяются и сливаются в Resolve
`we run`/`we tui` (настроенные провайдеры имеют приоритет, дубли и
неизвестные ключи — warning/пропуск). `renderers` регистрируются в
UIHost по виду (`message|entry|tool`) с именем и колбэком
(`invoke("renderer:<kind>:<name>", input)`), дубли/неизвестные виды —
warning/пропуск. UI-API (`ui.*`) доступен Lua, Go и Python рантаймам через
общий мост UIHost.

Схемы инструментов расширений и MCP-серверов нормализуются до валидации
(`REQ-EXT-040`): пустой массив в позициях schema-объекта (`properties`,
`$defs`/`definitions`, значения схем, `items`, `additionalProperties`,
ветви `anyOf`/`allOf`/`oneOf`) трактуется как пустой объект — у Lua нет
отдельной пустой таблицы, и `schema = {type="object", properties={}}`
приходит как `"properties": []`; нормализация идёт на копии
(`internal/cmd/tool_schema.go`: `normalizeToolSchema`), вызывается в
`parseExtTools` и при регистрации MCP-инструментов; остающаяся
некорректной схема отклоняется с warning `has invalid schema`
(BUG-0070).

- `REQ-EXT-054 (MUST)` Схема параметров Lua по SPEC-B §4 проверяется до
  исполнения. `we.settings.schema()` возвращает копию, `get(key)` — значение,
  `set(key,value)` разрешён только с `permissions.settings-write: true`.
  `we ext config NAME [KEY [VALUE]]` и `/ext config NAME [KEY [VALUE]]`
  показывают параметры с источниками, читают и меняют без запуска Lua;
  `NAME --unset KEY` сбрасывает. TUI дополняет имена, ключи и варианты.
  Проверка — AC-EXT-06.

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
`tool_search` для deferred; команда `we mcp ...`/`/mcp`; OAuth login/logout;
ошибки подключения — в `we doctor`/`mcp list`, без секретов.

Внешние MCP-серверы (ADR-0027, `D-111`): `we` — только MCP-клиент и
MUST NOT содержать встроенных MCP-серверов/браузерной автоматизации
(подкоманда `we mcp-server`, флаг `--builtin` и импорт `internal/firefox`
отсутствуют в сборке; код-заготовка Firefox сохранён за build-тегом
`we_firefox_mcp`). Firefox (как и любой другой сервер) подключается как
внешний процесс/endpoint: например, отдельный исполняемый файл
`we-mcp-firefox` (отдельный модуль `mcp/we-mcp-firefox`, сборка
`make build-mcp-firefox` → `bin/we-mcp-firefox`, WebDriver BiDi на
`127.0.0.1`, инструменты `browser_*`) из `servers.yaml` расширения
`runtime: mcp` или запись
`mcp.yaml` (`we mcp add firefox --command we-mcp-firefox`), либо
сторонний сервер (например `@playwright/mcp --browser firefox`).
Имя `command` без `/` разрешается в порядке: `PATH`, затем каталог
MCP-серверов пользователя `<agent dir>/mcp` (`~/.we/mcp`), затем системный
каталог `share/we/mcp` рядом с исполняемым файлом `we` (в него внешние
серверы `we-mcp-*` устанавливает `make install`; `bin` содержит только
`we`); `command` с `/` используется как есть.
Подключение/замена сервера MUST требовать только конфигурации и установки
внешнего сервера, без изменения и пересборки исполняемого файла `we`.

Два браузерных MCP-расширения (`REQ-MCP-003`): `we-mcp-firefox`
(`extensions/firefox`, WebDriver BiDi) и `we-mcp-chromium`
(`extensions/chromium`, DevTools Protocol; запускает `chromium`,
`chromium-browser`, `google-chrome`, `google-chrome-stable` или `chrome` с
`--remote-debugging-port` и выделенным `--user-data-dir`, что требуется
Google Chrome 136+) имеют общий контракт из девяти инструментов
`browser_*` и общий код в `pkg/mcpbrowser` (WebSocket, stdio MCP-сервер,
жизненный цикл браузера, snapshot/click/type/evaluate/screenshot/wait,
refs); протокол браузера (BiDi/CDP) реализуют драйверы модулей
`mcp/we-mcp-firefox` и `mcp/we-mcp-chromium`. Оба сервера — отдельные
исполняемые файлы вне сборки `we` (общий `pkg/mcpbrowser` в исполняемый
файл `we` не линкуется); подключение — `mcp.yaml` или установка
расширения.

Расширения `runtime: mcp`: включённое расширение читает `entry` манифеста
(`mcp.yaml`/`mcp.json` или иное имя, например `servers.yaml`) как
`mcp.Config`; серверы из пользовательских расширений (`~/.we/ext`), затем
из доверенных проектных (`.we/ext`) добавляются к MCP-серверам `we run`,
TUI и `we doctor`. Явные `~/.we/mcp.yaml` и проектный `.we/mcp.yaml`
переопределяют одноимённые серверы расширений; `--no-extensions` отключает
серверы расширений, `--no-mcp` — все MCP-серверы. Невалидные серверы
расширений пропускаются с предупреждением.

Контракт внешнего MCP-сервера (для руководства автора расширений,
`REQ-DOC-011/012`): транспорт stdio (построчный JSON-RPC 2.0; stdout —
только протокол, stderr — диагностика) или Streamable HTTP/SSE;
обязательные методы `initialize`, `tools/list`, `tools/call`; инструмент
описывается `name`/`description`/`inputSchema` (JSON Schema), результат —
`content`/`isError`; сервер не получает прав `we` сверх permissions/
подтверждений инструмента, его вывод — недоверенный ввод (маскируется,
аудируется). Регистрация — `mcp.yaml` (`command`/`args`/`env`/`cwd` или
`url`/`headers`, `exposure`) либо расширение `runtime: mcp` с `entry`
(`servers.yaml`); пример — внешний `we-mcp-firefox` (`browser_*`).
Второй способ расширения — Lua-расширение (`runtime: lua`: `manifest.yaml`,
permissions, `register`/`invoke`/`event`, capability-API §5.2): оно
добавляет инструменты/команды/хуки/флаги напрямую, без MCP-сервера;
`we` остаётся MCP-клиентом и встроенного MCP-сервера не запускает.

### 5.5. Skills и шаблоны промптов

- Skill: каталог/файл `SKILL.md` с frontmatter (`name`, `description`,
  `version`?), Markdown-инструкции/ресурсы; обнаружение в
  `~/.we/skills`, `.we/skills`, пакетах; `/skill:<name>` (настройка
  `enableSkillCommands`); валидация/шаринг. Frontmatter
  `disable-model-invocation: true` исключает скил из анонса модели, оставляя
  его доступным как ресурс/команда.
- Анонс модели: при наличии инструмента чтения файлов (`read`) системный
  промпт включает блок `<available_skills>` с `name`, `description` и
  `location` (путём к файлу скила) и указанием загрузить файл инструментом
  чтения; тело скила в промпт не попадает. Блок присутствует во всех режимах
  (`we run` text/json/rpc и `we tui`, включая `--system-prompt`/
  `--append-system-prompt`), не выводится при отсутствии скилов или
  инструмента чтения и обновляется после `/reload` в TUI.
- Prompt templates: Markdown-файлы (`~/.we/prompts`, `.we/prompts`,
  пакеты) с аргументами; доступны как `/name`; `/reload`. В `we run` (text,
  json, rpc) и в TUI ведущая команда `/name args` раскрывается через
  подстановку аргументов (`$ARGUMENTS`/`$1..$N`), а `/skill:<name> args` —
  в текст скила с добавленными аргументами (при `enableSkillCommands`);
  обычные промпты без известной ведущей команды не меняются.

### 5.6. События (хуки)

Жизненный цикл: `project_trust`, `resources_discover`, `session_start`,
`session_info_changed`, `session_before_switch`, `session_before_fork`,
`session_before_compact`, `session_compact`, `session_compact_failed`,
`session_before_tree`, `session_tree`, `session_shutdown`.
Агент/сообщения/инструменты: `before_agent_start`, `agent_start`,
`agent_end`, `agent_settled`, `response_presented`, `turn_start`, `turn_end`, `message_start`,
`message_update`, `message_end`, `tool_execution_start`,
`tool_execution_update`, `tool_execution_end`, `tool_call`, `tool_result`,
`subagent_start`, `subagent_end`,
`user_bash`, `input`, `context`, `context_with_system`,
`before_provider_request`, `after_provider_response`, `usage`,
`provider_stream_event`, `model_select`, `thinking_level_select`,
`step_checkpoint`, `finalization_fallback`. Семантика: `response_presented` — уведомление только явным подписчикам после успешной
записи финального ответа основного хода `completed` (текстовый CLI, строчный,
regular и fullscreen TUI). Для TUI это запись кадра активного документа,
не подтверждение физического показа всех строк. Поля: `session_id` (может быть
пустым), `turn_id` (уникальный ID выдачи), `text` (исходный итог), `display_text`
(представление до штатной раскладки либо результат прежнего рендерера),
`reason`, `frontend` (`cli`, `line`, `regular`, `fullscreen`). Одна
попытка доставки на ход; не для JSON/RPC, истории, повторной отрисовки,
отмены, ошибки записи, обрыва или пустого итога. В текстовом CLI
(`we run`/`we <промпт>`): для отображения в терминале (TTY stdout) к
ответу применяется зарегистрированный рендерер
`message:assistant_markdown` (только для отображения, без изменения
исходного ответа, истории и контекста; при ошибке или недопустимом
результате — исходный текст), затем ответ рендерится `pkg/markdown`
по ширине терминала с учётом `markdown.mermaid`/`NO_COLOR`/`TERM=dumb`;
в не-TTY stdout (пайп, файл, `--mode json/rpc`) выводится исходный
текст без рендеринга. После успешной доставки `response_presented`
текстовый CLI MUST оставаться живым, пока в области сеанса выполняется
запущенная этим событием задача расширения (не более 5 минут;
ожидающие таймеры сами по себе не удерживают процесс). Расширения не
могут создавать это событие через `events.emit`. Проверка:
`TestVoiceFinalEvents`, `TestResponsePresented`,
`TestAssistantMarkdown`, `TestCLIRunWaitsForPresentationTask`,
`TestRenderCLIMarkdownAppliesMermaidAndWidth`.
`agent_end` — конец
одного низкоуровневого запуска агента; `agent_settled` — работа полностью
завершена (после повторов, компакции, продолжений и очередей), и только по
нему расширения-уведомления о завершении MUST подавать сигнал (например,
звук). `subagent_start`/`subagent_end` — запуск и завершение одного
субагента (`agent` tool, включая вложенных; `status` —
`running`/`done`/`error`/`timeout`/`aborted`), доставляются расширениям и
без JSON-потока событий (`Options.SubagentEvents`); уведомления о
завершении субагента (например, короткий сигнал) подписываются на
`subagent_end`. Обработчики получают `event` и `ctx`; могут
изменять/дополнять контекст/результат в пределах контракта; ошибки не
роняют ядро (лог + событие). Payload-контракт: `input.prompt`;
`session_*.session_id`/`workdir`/`model`/`reason`; `project_trust.workdir`/
`trusted`; `resources_discover.workdir`/`tools`; `model_select.model`;
`thinking_level_select.thinking`; `tool_*.tool`/`output`/`is_error`;
`user_bash.command`/`send_to_model`; `step_checkpoint.window`/
`checkpoint_steps`/`steps`/`tool_calls`/`text`;
`usage.session_id`/`model`/`usage` (накопительные `input_tokens`,
`output_tokens`, `total_tokens`, `request_bytes`, `response_bytes`,
`duration_ms`, `energy_kwh`, `cost`, `cost_known`, `currency`);
`agent_end.model`/`error`; `agent_settled.model`/`reason`/`error`/`steps`/`windows`/`tool_calls`/
`retries`/`compactions`/`token_continuations`/`duration_ms` (расширение
`core.Outcome`); `subagent_start`/`subagent_end.agent_id`/`agent_role`/`id`/
`parent_id`/`role`/`model`/`depth`/`status`/`step`/`max_steps` (`subagent_end`
дополнительно несёт `usage` — снимок расхода субагента);
`finalization_fallback.reason`
(`step_limit`|`progress_stall`)/`step`/`max_steps`/`text` (для застоя —
`repeats`/`tools`; `message_end`/`turn_end` при финализации несут
`reason`); `flag.name`/`value`.

- `REQ-EXT-053 (MUST)` Lua: явный список `permissions.request-append`
  разрешает глобальную функцию `request_append(stage, data)` на выбранных
  этапах. `input` получает маскированный `prompt` и число `attachments`,
  `context` — число `messages` и `step` с нуля, `session_before_compact` —
  число `messages` и `reason` (auto, overflow, manual). Наблюдатели прежние.
  Ответ — `nil` или только `{append="текст"}`. В порядке загрузки с именем
  расширения, не более 32 КиБ за этап и в пределах бюджета контекста.
  Ввод дополняется один раз до записи, контекст — только в копии запроса
  как текст пользователя, при повторе без нового вызова. Инструкции сводки
  применяются только при компакции. Без изменения ролей, прав, команд и
  инструментов. Маскирование и предпросмотр сохраняются; ошибка, отмена
  и превышение лимитов исключают отправку частичного результата. AC-EXT-05.
- REQ-EXT-051 (MUST) Lua: явная подписка provides.hooks: [tool_call_before]
  в читаемом манифесте включает отдельную глобальную функцию
  tool_call_before(call), не событие on/event. Копия call содержит id, tool,
  resource с маскированием, без input. Ответ — таблица с единственным
  полем action: pass (не возражать), ask (один вопрос хоста) или block.
  По порядку загрузки block > ask > pass, остановка на запрете. Фильтр
  не вызывает UI. Ошибка загрузки заявленного фильтра прерывает запуск.
  Старые наблюдатели не принимают решений. Проверка: AC-EXT-03.

До планирования длинного повтора Go MAY вызвать выделенный Lua-хук
(`REQ-EXT-073`), только для исходно допустимого по `REQ-LLM-018/019`
кандидата. Нужны отдельное булево право `recovery-proposal` (отсутствует/`false`
по умолчанию), явная подписка `provides.hooks: [provider_recovery_proposal]`,
файл `provides.recovery-proposal` (локальный regular-файл ≤2 КиБ без
симлинков, содержащий только тело `function(input)`), и адресная регистрация
на поколение VM. Для уникальной пользовательской установки объявленное право
действует автоматически (zero-config), пока явное `deny`/`ask`, managed policy
или отключение не запретят его; доверие workspace не проверяется. Широкие права, `on/event`,
`emit` и `agent_settled` не заменяют адресный вызов. Файл компилируется Go в
отдельную Lua-VM без библиотек и хостовых привязок; допустимо только закрытое
подмножество байткода без вызовов, циклов, замыканий, глобальных имён,
конкатенации и динамических таблиц. Обход согласованного снимка участников
выполняется один раз в порядке загрузки. Каждый получает отдельную копию
закрытого снимка: только `input.reason` (`network`, `header_timeout`,
`provider_unavailable`) и `input.attempt` — номер следующей длинной попытки.
Ответ — воздержание (`nil`), запрет `{kind="deny"}` или задержка
`{kind="delay", delay_ms=N}` (1…300000); Go строго проверяет форму и диапазон
без приведения типов. Запрет закрывает кандидата, задержки не суммируются:
срок — максимум срока Go и наибольшей задержки от начала обхода; более
позднее ограничение при допуске соблюдается без повторного обхода или
обрезания срока к дедлайну.

Достоверное отсутствие участника или все воздержались — исходный Go-путь.
Ошибка загрузки, отсутствующая регистрация допущенного участника,
нарушение границы, невалидный ответ, таймаут, несогласованный снимок или
потеря актуальности участника до отправки (даже после воздержания) закрывают
зависимого кандидата без обходного повтора. Go перед отправкой повторно
проверяет область, участников, отмену, эффективную конфигурацию процесса,
применимые отзывы прав, барьер, сроки и бюджеты. Изменение файла или reload
не меняют `provider-auto-resume.*` до перезапуска (`REQ-CFG-022`).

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
отклоняются); `we ext export/import` — обмен. В TUI те же команды
управления расширениями доступны через `/ext` (`REQ-TUI-045`,
`INV-TERM-001`): `/ext config` — настройки (`REQ-EXT-054`),
`/ext list`/`ls`, `/ext enable <name>`, `/ext disable <name>`,
`/ext uninstall <name> --yes` (без `--yes` — подтверждение без удаления),
`/ext new|lint|test|invoke|pack|export|install|import|keygen`; TUI вызывает
общий applet-маршрут как CLI, сообщения и побочные эффекты совпадают,
изменения загруженных расширений применяются со следующего запуска TUI. Флаги `flags` манифеста и
`registerFlag` рантайма исполняются в `we run` и `we tui`: long-флаги
`--name`/`--name=value` (и эквивалентные `-name`/`-name=value`,
`REQ-CLI-009`) извлекаются до разбора встроенных флагов и
передаются владельцу как `invoke("flag:<name>", {name, value})` либо
событием `flag` (если объявлен хук `flag`); конфликт с встроенным флагом —
явная ошибка fail-closed; справка перечисляет флаги манифестов. Команды
расширений (`registerCommand`/`register()` `commands`) доступны в TUI как
`/name args` и в CLI `we run /name args` (`invoke("command:<name>",
{args})`).

**Статические подкоманды расширений (`REQ-TUI-022`, `D-257`).** Объект
команды в `register().commands` может содержать необязательный массив
`subcommands = {{name = "clear", description = "Clear the list"}, ...}`.
Это подсказки для первого аргумента, не схема валидации вызова. Хост MUST
читать данные один раз при регистрации, не вызывать Lua при дополняющем
вводе или справке и строить из одного списка подсказки и строки справки.
`Tab` MUST дополнять токен по `REQ-TUI-048`, не исполняя команду.
Запись: имя длиной 1–64 байта, начинается с ASCII-буквы или цифры,
далее ASCII-буквы, цифры, `_`, `-`; описание необязательно, до 160 рун
без управляющих и форматирующих символов. Неверное имя пропускается,
неверное описание отбрасывается, повторы имён без учёта ASCII-регистра
игнорируются (берётся первая запись). Обрабатываются не более 32 позиций
массива в порядке декларации. Отсутствующее или неверного типа поле не
влияет на регистрацию команды. Манифест и `invoke` не меняются;
последующие аргументы и свободный текст не ограничиваются подсказками.

### 5.8. Пакет и обмен

`.we-pack` (tar.gz/zip) с манифестом, файлами, `MANIFEST.sha256`
(review-hash = SHA-256 от него), опциональной detached Ed25519-подписью
`MANIFEST.sig` и доверенными ключами в `~/.we/trusted-keys/` (`D-48`);
установка печатает review-hash/подпись/permissions, требует `--yes` без
доверенного ключа и не исполняет код; `api-version` проверяется; секреты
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
  permissions), `register` (tools/commands/hooks/flags/providers/renderers),
  `invoke`, `event`, `shutdown`; серверные вызовы `ui.*` и capability-API
  доступны через тот же мост/контракт; SDK-шаблон/пример; без CGO-плагинов.
- **Python**: скрипт/пакет запускается системным `python3` как процесс
  (без обязательного venv); тот же JSON-RPC-контракт; при отсутствии
  python3 — явная ошибка «runtime unavailable» (ядро работает);
  `we ext lint` проверяет манифест/entry.
- **MCP/Skill/Prompt**: см. §5.3–5.5; общий capability-реестр.

- `REQ-EXT-055 (MUST)` Lua: `we.exec.capture(command, argv, opts?)` запускает
  только разрешённую `permissions.exec` команду без оболочки в рабочем каталоге.
  `argv` — плотный список строк. `opts` допускает `stdin` (строка), `env`
  (только `LANG`, `LC_ALL`, `TZ` поверх очищенного окружения) и `timeout_ms`
  в пределах срока вызова. Поля результата: `exit_code` (−1 при сигнале или
  локальном таймауте), `stdout`, `stderr`, `stdout_truncated`, `stderr_truncated`,
  `timed_out`, `duration_ms`. Ненулевой выход — результат; неверный ввод, отказ,
  ошибка запуска или отмена хостом — ошибка без данных процесса. Ввод и суммарно
  оба потока вывода ограничены каждый лимитом результата, лишние байты читаются
  без накопления. Отмена завершает группу процессов на Linux. `we.exec.run`
  сохраняет прежний строковый контракт. `we.time.unix_ms()` — время Unix,
  `monotonic_ms()` — интервал от создания VM, `sleep_ms(n)` — отменяемая пауза;
  длительности — целые неотрицательные миллисекунды. Проверка: `AC-EXT-07`.
- `REQ-EXT-056 (MUST)` Lua: `we.logger.flood/trace/debug/info/warn/error(message, fields?)`
  передаёт структурную запись хосту только при `permissions.log: true`.
  Сообщение — строка до 4096 байт; `fields` — плоская таблица до 32 полей
  (строки до 1024 байт, конечные числа, логические значения), ключ
  `[A-Za-z_][A-Za-z0-9_.-]{0,63}`. Нарушение или отсутствие права — ошибка
  Lua. Хост добавляет `extension`, `runtime`, `session_id`, префиксует поля
  расширения `ext.`, удаляет чувствительные имена, маскирует сообщение и
  строки встроенным redaction и заменяет управляющие символы; сбой записи
  не прерывает расширение. Установленное расширение пишет лениво в
  `<agentDir>/logs/ext/<name>.log` (0700/0600, без симлинков); неоднозначные
  имена и внешние копии файл установленного пакета не используют; `ext test`
  и `luatest` журнал не создают. Необязательный `~/.we/logger-policy.yaml`
  (JSON `logger-policy.json`) задаёт политику `rotation` для Lua и общий предел
  (`max-size-mb`/`max-age-days`/`max-backups`/`max-total-mb`, по умолчанию
  10 МБ/10 дней/5 архивов и общий предел `~/.we/logs` 100 МБ),
  `extensions.defaults` и `extensions.overrides`. Без отдельного файла
  сохраняется чтение политики из старого `logger.yaml`/`logger.json`.
  Приоритет: встроенные
  значения → подсказки манифеста `logger` (`level` только `info`/`warn`/`error`,
  `format` `logfmt`/`json`) → `defaults` → `overrides`; только пользователь
  включает `debug`/`trace`/`flood`, меняет ротацию и отключает вывод.
  Прежние `we.log`/`log`/`print` остаются буфером памяти. Проверка: `AC-EXT-08`.
- `REQ-EXT-057 (MUST)` Lua: перед каждым вызовом (инструмент, команда, флаг,
  рендерер, событие, `tool_call_before`, `request_append`) хост обновляет
  `ctx.session_id` и `ctx.workdir`; без сессии `session_id` пуст, изменение
  таблицы из Lua хост не меняет. `we.storage.delete(key)` возвращает признак
  удаления; `we.storage.list(prefix?)` — отсортированный массив ключей;
  `we.storage.namespace(name)` даёт таблицу `get/set/delete/list` с префиксом
  `name .. ":"`, имя `[A-Za-z0-9][A-Za-z0-9._-]{0,63}`; `list` пространства
  имён возвращает имена без префикса. Пустой ключ и ошибка хоста — ошибка Lua;
  файл `~/.we/ext-state/<name>.json` (0600), запись атомарна под
  межпроцессной блокировкой `~/.we/lock/ext-state-<name>.lock`, каждое
  чтение/изменение видит актуальный файл (без внутрипроцессного кэша, поэтому
  отдельные экземпляры `we` наблюдают записи и удаления друг друга), ошибка
  сохранения при удалении откатывается; удаление последнего ключа удаляет
  файл. Проверка: `AC-EXT-09`.
- `REQ-EXT-058 (MUST)` Lua: `we.session.state.get/set/delete/list` при
  `permissions.session-state: true` хранят branch-aware состояние в
  `custom`-записях `ext-state:<extension>:<key>` с полем `index` (число
  сообщений при записи) и tombstone `deleted`. Ключ — непустая строка до
  128 байт без управляющих символов, значение — JSON до 64 КиБ; нарушение или
  отсутствие права — ошибка Lua. `ForkPrefix(keep)` сохраняет записи с
  `index <= keep` и legacy `index == 0`, поэтому ветвь видит состояние на
  точке fork и откат удаления. Без активной сессии/моста — ошибка
  `session state unavailable`. Проверка: `AC-EXT-10`.
- `REQ-EXT-059 (MUST)` Ядро после каждого ответа провайдера с `EventUsage`
  отправляет расширениям событие `usage` с `session_id`, `model` и
  накопительным `usage` (`input_tokens`, `output_tokens`, `total_tokens`,
  `request_bytes`, `response_bytes`, `duration_ms`, `energy_kwh`, `cost`,
  `cost_known`, `currency`); подписка — `on`/`event` или хук `usage`.
  `we.ui.clearWidget(position?)` очищает виджет `above`/`below` (по умолчанию
  `below`); без UI — ошибка `ui unavailable`. Проверка: `AC-EXT-11`.
- `REQ-EXT-060 (MUST)` Lua `we.net.request`: статический `permissions.net`
  проверяется первым; при `permissions.net-ask: true` (boolean) неизвестный
  хост передаётся хосту `NetRequestUnlisted`, который запрашивает
  подтверждение через UI (`Allow extension "<name>" to access
  <scheme>://<host>?`). Согласие запоминается в памяти процесса для пары
  расширение+хост; отказ, ошибка подтверждения или отсутствие UI — отказ без
  запроса. Подтверждённый запрос проходит offline/proxy/redaction/лимиты/
  редиректы; wildcard в `net` запрещён; на диск allowlist не пишется.
  Проверка: `AC-EXT-12`.
- `REQ-EXT-062 (MUST)` Lua: `we.db.open(name)` и `we.db.list()` требуют
  `permissions.db: true` (boolean). Базовый каталог —
  `<agentDir>/ext-db/<имя-расширения>/` (0700, файлы 0600); имя базы —
  `[a-z0-9][a-z0-9_-]{0,31}`, файл `<name>.sqlite`; симлинки, выход из
  каталога, `ATTACH`/`DETACH`, `VACUUM`/`VACUUM INTO`, произвольные
  `PRAGMA`, `load_extension` и несколько операторов в одном вызове
  запрещены (authorizer + проверка одного оператора). Handle:
  `exec(sql, params?)` → `{changes, last_insert_id}`,
  `query(sql, params?, max_rows?)` (по умолчанию 500, 1..5000 строк,
  результат ≤4 МиБ), `transaction(fn)` (`BEGIN IMMEDIATE`, `COMMIT`/
  `ROLLBACK`, tx с `exec`/`query`/`user_version`/`set_user_version`),
  `user_version()`/`set_user_version(n)` (0..2^31−1), `close()`.
  Параметры — плотный массив скаляров (до 128); значения: NULL —
  отсутствующее поле, целые вне ±(2^53−1) — десятичная строка, real —
  number, text/BLOB — строка Lua. `permissions.limits.db-max-mb` (целое
  1..256, по умолчанию 32) ограничивает каталог экземпляра
  (`max_page_count` + проверка размера файлов `*.sqlite*`); до 4 открытых
  баз на расширение; отмена/таймаут — ошибка без порчи данных. Без права —
  ошибка `permission denied: db.*`. Проверка: `AC-EXT-14`.
- `REQ-EXT-061 (MUST)` Lua `we.model.list()/current()/select(ref)` требуют
  `permissions.model: true`. `list()` возвращает несекретные метаданные
  моделей (`ref`, `provider`, `model`, `name`, `api`, `context_window`,
  `max_tokens`, `thinking`, `tools`, `input`, `default`); `current()` —
  текущий ref; `select(ref)` проверяет ref через конфигурацию, переключает
  активную модель TUI для следующих ходов, обновляет `Session.Header.Model`,
  отправляет `model_select` (`model`, `provider`, `source: "extension"`) и
  возвращает `true`. Вне интерактивного TUI `select` — ошибка
  `model.select: unavailable outside interactive TUI`; пустой ref, неизвестная
  модель и ошибка конфигурации — ошибка Lua. Проверка: `AC-EXT-13`.
- `REQ-EXT-063 (MUST)` Lua API conformance: фикстура `extensions/conformance`
  (runtime `lua`, явные права без wildcard) вызывает ctx, storage/namespace,
  session.state, fs, settings, db, ui, logger, secrets, config, net, exec,
  model и события; Go-тест `TestLuaAPIConformance` устанавливает её как
  `~/.we/ext/conformance` и сверяет результат с контрактом хоста, включая
  маскирование лога и файл `output.txt`; `luatest` проверяет регистрацию и
  события; `make lua-check` включает фикстуру. Проверка: `AC-EXT-15`.
- `REQ-EXT-064 (MUST)` Lua `we.http.serve(opts)` требует `permissions.listen`:
  `true` — только loopback-хосты и порт 0..65535; список `host:port` — точное
  совпадение (порт 0 разрешает только эфемерный порт), non-loopback только
  явным списком; wildcard запрещён, `we ext lint` проверяет адреса. Маршруты
  `"METHOD /path"` (GET/POST/PUT/PATCH/DELETE/HEAD/OPTIONS/ANY), до 64, точный
  путь; неизвестный путь — 404, другое method — 405 + `Allow`. `token`
  требует `Authorization: Bearer` (constant-time, 401 до Lua); `tls`
  (PEM cert/key) — TLS 1.2+. Запрос в Lua: `{method, path, query, headers,
  body}`; ответ `{status?, headers?, body?}` (100..599, ≤32 заголовков без
  CR/LF); ошибка обработчика — 500 `internal error` без деталей. Лимиты:
  тело запроса/ответа 1 МиБ (413), заголовки 64 КиБ, таймауты чтения/записи
  10 с и таймаут вызова Lua; `stop()` и `Shutdown`/`Close` останавливают
  серверы (graceful до 2 с). Проверка: `AC-EXT-16`.
- `REQ-EXT-065 (MUST)` Lua `we.net.request` принимает опции
  `timeout_ms` (целое > 0, меньший из запрошенного и таймаута вызова),
  `max_bytes` (целое 1..1294576, лимит чтения тела ответа; превышение —
  `truncated = true`), `encoding` (`text` по умолчанию или `base64`: тело
  ответа — base64 сырых байтов без redaction), `body_base64` (двоичное тело,
  взаимоисключимо с `body`) и `follow_redirects` (boolean, по умолчанию true;
  false возвращает 3xx без перехода). Неверные значения отклоняются до
  запроса; права `permissions.net`/`net-ask`, offline, proxy, redaction и
  same-host редиректы сохраняются. Проверка: `AC-EXT-17`.
- `REQ-EXT-066 (MUST)` Lua WebSocket: `we.ws.connect(url, opts?)` для `ws`/
  `wss` проверяет `permissions.net`/`net-ask`, поддерживает `headers`,
  `subprotocols` (≤16), `timeout_ms`, `max_bytes` (1..1 МиБ, по умолчанию
  1 МиБ), `tls` (`insecure`, `server_name`, `ca`, `cert`, `key`; только
  `wss`), proxy/offline; объект соединения — `send(data, {binary?})`,
  `receive({timeout_ms?})` → `{type, data}`, `close(code?, reason?)`
  (best-effort; коды 1000..1003/1007..1014/3000..4999, reason ≤123 байт),
  `subprotocol()`. `we.http.serve` принимает `ws = {["/path"]=fn}` (≤64,
  конфликт с HTTP-путём запрещён): `fn(event, conn, payload)` события
  `open` (поля запроса), `message` (`{type, data}`), `close` (`{code,
  reason}`); `conn` — `send`/`close`/`subprotocol`, `receive` недоступна;
  ошибка обработчика закрывает с 1011, `stop`/`Shutdown`/`Close` закрывают
  соединения. Каждый HTTP/WS запрос получает `X-Request-ID` (`req-<hex>`),
  `req.request_id`/`req.route` и `ctx.request_id`/`ctx.route`; `we.logger.*`
  добавляет доверенные `request_id`/`route` (internal `_we_*` перезаписываются);
  журналы расширения буферизуются в очереди 256 записей с non-blocking
  отбрасыванием и докачкой при выгрузке до 2 с. Проверка: `AC-EXT-18`.
- `REQ-EXT-067 (MUST)` WebSocket Lua: сервер `we.http.serve` принимает
  `ws_subprotocols` (≤16 токенов: непустые, ≤64 байт, ASCII 0x21..0x7e, без
  пробелов/запятых/управляющих) и `ws_compression` (`off` по умолчанию,
  `context`, `no-context`); клиент `we.ws.connect` принимает
  `compression` (`off`/`context`/`no-context`). Выбранный subprotocol
  возвращает `conn:subprotocol()`; неверные значения отклоняются до
  `listen`/dial; лимит сообщения 1 МиБ действует для сжатых сообщений.
  Проверка: `AC-EXT-19`.
- `REQ-EXT-068 (MUST)` Lua `we.providers.register(spec)`/`remove(name)`
  (только `permissions.providers: true`) регистрируют/удаляют провайдера в
  памяти процесса по правилам `provides.providers` (строгая проверка,
  конфликт с настроенным провайдером и чужим владельцем запрещён,
  повторная регистрация тем же расширением заменяет); `we.model.list()` и
  `we.model.complete(...)` видят динамических провайдеров. `we.auth.set/
  status/delete` доступны только для провайдеров из allowlist
  `permissions.auth` (boolean не ограничивает список? нет: только имена из
  списка/строки); `type` — `oauth`|`api_key`, `secret` — непустая строка
  ≤8192 байт без управляющих символов; запись в `auth.yaml` (0600) через
  штатное хранилище, `status` возвращает только `provider`/`stored`/`type`
  без секрета; ошибки не раскрывают секреты. Проверка: `AC-EXT-20`.
- `REQ-EXT-069 (MUST)` Lua `we.oauth.device_start(opts)` и
  `we.oauth.token(opts)`: требуют `permissions.auth` для провайдера и
  `permissions.net` (или `permissions.net-ask: true` с подтверждением хоста в UI по общему allowlist процесса) для http(s)-хоста endpoint; device_start POST-ит
  `client_id`/`scope` и возвращает whitelisted `device_code`, `user_code`,
  `verification_uri`, `verification_uri_complete`, `expires_in`, `interval`;
  token поддерживает grant `refresh_token`,
  `urn:ietf:params:oauth:grant-type:device_code`, `authorization_code`,
  `client_credentials` и возвращает whitelisted `access_token`, `token_type`,
  `scope`, `refresh_token`, `id_token`, `expires_in`. OAuth-ошибка HTTP
  возвращается таблицей `{error=code}`; тело/секреты не попадают в ошибки;
  лимит ответа 64 КиБ, offline/proxy/same-host редиректы и redaction ошибок
  сохранены. Проверка: `AC-EXT-21`.
- `REQ-EXT-070 (MUST)` Lua `we.oauth.authorize_start(opts)`/`authorize_poll
  (handle)`/`authorize_cancel(handle)`: проверяют `permissions.auth` и
  `permissions.net` (или `net-ask`) для metadata/authorization/token/registration endpoint;
  поддерживают явные endpoint или `metadata_url`/`issuer` и динамическую
  регистрацию клиента; поднимают loopback callback `127.0.0.1:0|callback_port`
  с проверкой `state` constant-time и PKCE S256; открывают URL через opener
  (`opened=false` при ошибке); flow неблокирующий, таймаут 100..900000 мс
  (по умолчанию 300000), очистка по таймауту/отмене/завершении;
  `authorize_poll` возвращает `{pending=true}`, `{error=code}` или
  whitelisted токен (обмен `authorization_code` с `code_verifier`);
  секреты не попадают в ошибки/логи. Проверка: `AC-EXT-22`.
- REQ-EXT-052 (MUST) В Lua `permissions.limits.timeout-seconds` задаёт
  положительное целое число секунд, представимое в `time.Duration`.
  Некорректное значение отклоняется при проверке и запуске. Без параметра
  действует лимит хоста, с параметром — меньший из двух (`ctx.timeout_ms`).
  Более ранняя отмена или срок вызывающего контекста сохраняется, в том числе
  при обращениях к сети, модели, субагенту и запуске процесса. AC-EXT-04.

- `REQ-EXT-071 (MUST)` **Нормативный Lua-скил и защита от дрейфа API.**
  `.agents/skills/we-ext-lua/SKILL.md` MUST быть нормативным авторским
  скилом Lua-расширений (`SPEC-D` §5.2/§5.6/§5.9,
  `doc/CODING-STANDARD-LUA.md`) и MUST содержать правила контракта
  `register`/`invoke`/`event`, семантику событий, схему инструмента,
  UTF-8-лимиты, сессии/хранилище, права, тесты/документацию, а также
  машинно-проверяемые инвентари между маркерами:
  - `<!-- lua-api:begin -->`/`<!-- lua-api:end -->` — все публичные символы
    Lua API, извлечённые из `pkg/ext/*.go` (`internal/extapi`);
  - `<!-- lua-events:begin -->`/`<!-- lua-events:end -->` — все имена
    событий/хуков, извлечённые из `internal/core` и `pkg/ext/const.go`.
  При любом изменении Lua API или списка событий (добавление, удаление,
  переименование) SKILL MUST обновляться в том же изменении; гейт
  `make lua-skill-check` (`tools/luaskill`, входит в `make lua-check` и
  `make check`) MUST завершаться кодом 1 при расхождении инвентаря,
  отсутствии маркеров или обязательных якорей (`REQ-EXT-071`, `SPEC-D`,
  §5.2/§5.6/§5.9, `agent_settled`/`agent_end`, `properties`,
  `storage: true`, `utf8_cut`). Проверка: unit-тесты `internal/extapi`
  (`TestLuaSymbolsCurrent`, `TestLuaSymbolsRegistrations`, `TestEvents`),
  `tools/luaskill` (`TestCheckRepository`, `TestCheckDetectsAPIDrift`,
  `TestCheckDetectsStructuralDrift`), `make lua-skill-check`.

**Отложенная Lua-работа (`REQ-EXT-072/073`).** Таймеры требуют отдельного
булева разрешения (отсутствует/`false` по умолчанию) и действующего grant
установленного расширения; доверие workspace на них не влияет. capability recovery или широкий режим его не заменяют. Одноразовая
постановка не блокирует VM и не гарантирует доставку. Go назначает область
(хост, живая сессия и активная ветвь, экземпляр владельца и поколение VM),
непрозрачный ID (до 64 байт, не полномочие) и перепроверяет право и область
при постановке, отмене и входе. Отмена до допуска исключает доставку;
чужая, устаревшая или уже допущенная работа неотличима от отсутствующей.
После допуска отмена по ID не прерывает callback. Callback получает свежий
обычный контекст с текущими правами; внешняя отмена жизненного цикла и
дедлайн ограничивают исполнение, без отката. Смена ветви, switch/fork/close,
reload (и при неудаче), unload, действующий отзыв права и shutdown
инвалидируют затронутую работу. Нет общего события истечения, хранения
или воспроизведения после рестарта, удержания CLI живым или изменения
`sleep_ms`. Завершение контекста постановки само по себе не отменяет таймер.

Go MUST сериализовать операции с Lua-значениями, допуск, отмену и смену
поколений: истечение лишь ставит работу в готовую очередь; финальная
проверка после получения слота VM, до входа. При закрытии сначала запретить
постановку и допуск, затем инвалидировать очередь и отменить исполнения;
слот/VM освобождаются по фактическому выходу. Без вложенного входа,
удержания VM на время задержки или повтора после сбоя. Монотонные пределы:

| Ресурс | Верхняя граница или допустимый интервал |
|---|---|
| Задержка таймера / предложение задержки | 100…86 400 000 мс / 1…300 000 мс, точные целые без преобразования типов и переполнения |
| Живые таймеры (включая очередь и исполнение) | 16 на владельца, 64 на сессию, 256 на процесс |
| Успешные постановки за скользящую 1 с | 16 на владельца, 128 на процесс; смена ветви/VM не сбрасывает частоту владельца |
| Готовая очередь и выполнение таймера | 64 на процесс, возраст строго менее 2 с от планового срока; выполнение до 1 с отдельно от срока очереди |
| Оценка хука | до 8 участников без усечения, 16 живых оценок на процесс; до 100 мс на вызов с очередью и до 500 мс на обход |

Действуют более ранние применимые ограничения хоста, области, кандидата и
`REQ-EXT-052`. Проверять квоты до выделения сохраняемого ресурса; превышение
даёт типизированный отказ, не вытеснение или самоповтор. Просроченное не
входит в VM, таймаут исполнения отменяет контекст и не применяет результат.
Диагностика RU/EN ограничена, без ID, сырых ошибок, payload или секретов.

Хук MUST исполняться в ограниченной изолированной среде либо в независимо
проверенном fail-closed capability-режиме, который даёт эквивалентную
границу чтения и эффектов. Доступен только минимальный снимок (§5.6) и
локальное вычисление: без обычного `ctx`, хостовых данных/эффектов, событий
или таймеров. Go MUST запрещать операции в точке использования, включая
сохранённые функции/handles; перехват Lua-ошибки не снимает нарушение.
Граница MUST исключать доступ через захваченные ссылки и перенос изменений
через mutable globals/upvalues в последующие вызовы с обычными правами.
Копия DTO или скрытие имени `ctx` этого не доказывают. Без независимого
подтверждения прямых и отложенных путей хук MUST NOT включаться.

### 5.10. Версионирование API

`api-version: "1"` — совместимые расширения; несовместимые изменения —
`api-version: "2"` и/или поле `min_we_version`; ядро отклоняет
неподдерживаемые версии с понятной диагностикой.

### 5.11. Системный промпт (`REQ-PRM-001`, ADR-0055)

Системный промпт собирается ядром из секций в фиксированном порядке:

1. преамбула (роль, правило «читать перед правкой», краткий итог);
2. `# Tools` — короткие правила работы с инструментами по фактическому
   набору реестра; пустой набор — секции нет; схемы инструментов не
   дублируются (единственный источник — поле `tools` запроса). При
   наличии `bash` MUST включаться краткие правила shell guard:
   запрещённые динамические конструкции и секретные пути, запрет
   повторять вариации после отказа, `grep`/`rg` exit 1 как «нет
   совпадений» и подсказка при пустом выводе/таймауте;
3. `# Project instructions` — содержимое `AGENTS.md`/`CLAUDE.md` от
   рабочего каталога вверх (`--no-context-files` отключает);
4. дополнение `--append-system-prompt` (если задано);
5. `# Skills` — каталог `<available_skills>` (`REQ-SKILL-001`, §5.5) при
   наличии инструмента `read`; в каталоге — `name`, `description`,
   `location` и указание загрузить файл чтением и разрешать относительные
   пути от каталога скила;
6. `# Model` — одна строка `You are powered by the model <name> (id: <id>,
   provider: <provider>).`; пропущенные части опускаются, нет модели —
   секции нет;
7. `# Environment` — `Working directory: <абсолютный путь>`,
   `Platform: <GOOS>`, `Date: <YYYY-MM-DD>`; дополнительно только для
   main-сессии графического TUI при доступном протоколе
   inline-изображений — одна короткая подсказка о показе изображений с
   точным перечнем форматов терминала (SPEC-T §5.12б); при недоступном
   протоколе подсказки нет и системный промпт изображениями не
   дополняется. В main-сессии TUI (в обоих режимах — fullscreen и
   regular) добавляется также одна короткая подсказка о терминальном
   рендеринге Mermaid-диаграмм в fenced-блоках `mermaid` (только когда
   `markdown.mermaid` не `off`; при `off` подсказки нет); Markdown и
   LaTeX-математика в подсказке не упоминаются — модели выводят их без
   неё (QA-0091); при известной ширине терминала подсказка дополняется
   фактическим числом колонок и правилом раскладки диаграмм — ≥ `100`
   колонок: горизонтальные (LR) раскладки допустимы, ниже — вертикальные
   (TD) и короткие подписи узлов; неизвестная ширина (до первой
   отрисовки) — без упоминания ширины (`REQ-PRM-002`, `D-306`); вне TUI
   подсказки нет, при `--system-prompt` она заменяется вместе со
   встроенным блоком;
8. `# Redaction` — контракт placeholder-ов при включённом маскировании
   (`REQ-SEC-047`): использовать выданные значения дословно, литеральные
   значения допустимы, не изменять/не придумывать токены и не повторять
   изменённые догадки после отказа.

Только в компактном профиле `we/minillm` (`REQ-MINILLM-079`,
`REQ-MINILLM-083`) после п. 3 добавляется статический блок
`# we quick reference (English)` / `# we: краткая справка (русский)` —
краткая справка о `we` (настройка облачной модели, файлы состояния,
команды TUI, `we handbook`, запрет выдумывать команды и флаги); блок
входит во встроенную часть промпта и заменяется `--system-prompt`.
В полном профиле `we/minillm` и у других моделей блока нет.

Инварианты:

- разметка — markdown-заголовки разделов и XML-подобные теги только для
  перечислимых/внешних блоков (`<available_skills>`, `<skill>`, `<name>`,
  `<description>`, `<location>`) с экранированием `&`, `<`, `>`, `"`;
- значения, вставляемые в промпт (имя/id модели, провайдер, рабочий
  каталог), нормализуются к одной строке без управляющих символов и не
  могут внедрить новую секцию;
- секции идут от стабильных к изменчивым (`# Model` и `# Environment` — в
  конце); абсолютные пути установки и время в стабильные секции не
  попадают;
- время для `# Environment` инъектируется (`Options.Now`, nil →
  `time.Now`), поэтому `--preview-request` и тесты детерминированы;
- `--system-prompt` заменяет встроенный блок (пп. 1–3, 6–7), сохраняя
  `--append-system-prompt`, `# Skills` и `# Redaction`;
- тот же состав и порядок — во всех режимах (`we run` text/json/rpc,
  `we tui`, субагенты) и в `--preview-request`, кроме подсказок
  `# Environment`: подсказка о графике доступна только main-сессии TUI
  (включая `/preview-request`) и только при доступном протоколе
  inline-изображений; при недоступном протоколе и вне TUI подсказка
  отсутствует, промпт не дополняется; подсказка о рендеринге
  Mermaid-диаграмм (`markdown.mermaid` не `off`) доступна только
  main-сессии TUI (включая `/preview-request`) в обоих режимах
  (fullscreen и regular), вне TUI её нет; обе подсказки заменяются при
  `--system-prompt`.

Подробное обоснование и сравнение с аналогами (pi, opencode, codewhale) —
ADR-0055 (`doc/ai/adr/0055-system-prompt.md`); подсказка о рендеринге Mermaid —
ADR-0077 (`doc/ai/adr/0077-render-hint-system-prompt.md`), доказательная база —
`QA-0091`.

### 5.12. Голосовой ввод расширения: обнаружение речи (D-276)

При диктовке расширение MUST проверять наличие речи (VAD) до автоматической
передачи результата агенту. Движок VAD и чувствительность настраиваются
в расширении. Выбор реализации не меняет публичный Lua API. Пустой поток
и цифровой ноль отсекаются до распознавания. Если речи нет, детектор
недоступен, завершился ошибкой или потеряны аудиоданные, автоматическая
отправка запрещена. Непустая строка STT не заменяет VAD; одни знаки
пунктуации не являются запросом. При сомнении в полноте фразы — просмотр
и подтверждение. Отмена исключает выдачу отложенного результата.

Проверка: с подставным получателем — ноль автоматических отправок на
тишине, шуме без речи, отказе детектора и отмене, включая непустой ответ
распознавателя. На согласованном речевом корпусе отдельно проверять
сохранность тихих начал и окончаний, отрицаний, чисел и имён для каждой
конфигурации. Успешная проверка на синтетике не заменяет приёмку на речи.

### 5.13. Локальная диктовка и чтение ответов в TUI (D-292–D-296)

**REQ-VOICE-001. Необязательное расширение.** Голосовой режим первого
среза MUST поставляться как отдельно устанавливаемое Lua-расширение
`extensions/voice` для Linux TUI. `we` MUST работать без него, Python,
аудиопрограмм и моделей; ядро MUST NOT добавлять аудиозависимости.
Команда `we say` (REQ-VOICE-007) MAY вызывать только установленный
пользователем внешний `we-voice-helper` из `PATH`; без него она MUST
завершаться понятной ошибкой без запуска аудио. Расширение использует
существующие общие API (§5.2, §5.6, SPEC-X).

**REQ-VOICE-002. Диктовка.** Расширение MUST начинать запись только по
явному действию, показывать время и уровень и различать запись, ожидание
подтверждения при лимите, распознавание и готовый предпросмотр. После
достижения лимита захват останавливается, распознавание начинается
только после подтверждения. Быстрый профиль по умолчанию — `whisper-cli`
на CPU с `base`, Silero VAD с порогом `0.5` и явно выбранным `ru` или `en`
на всю фразу. `small` — отдельный явно выбираемый медленный профиль.
Расширение MUST применять VAD по §5.12; тишина, шум без речи, ошибочный
или недоступный VAD, потеря аудио, пустой результат, одна пунктуация и
распознанные типовые галлюцинации MUST NOT приводить к вставке или
отправке. При сомнении в полноте фразы допустим только предпросмотр.
Отмена, смена области или отзыв права аннулируют поколение до остановки
старой работы; поздний результат MUST NOT менять новый ход. Результат
MUST вставляться только явным сочетанием в текущий редактор текущей
сессии. После завершения распознавания по явному сочетанию (`Alt+V`
или иное настроенное) результат MUST передаваться только через
асинхронный API доставки редактора (`we.session.requestEditorText`,
таймер): если редактор пуст, текст MUST быть буквально отправлен в чат
обычным ходом агента (права `editor-submit` и `editor-write`, уникальная
пользовательская установка, повторная проверка области и явных запретов); если в
редакторе уже есть другой текст, он MUST вставляться в позицию курсора с
undo, без перезаписи и очистки черновика, с добавлением разделяющих
пробелов, чтобы надиктованные слова не склеивались с соседним текстом;
такой текст отправляется только по `Enter`. При отказе, отсутствии права,
отмене пользовательским вводом или изменении области доставка MUST NOT
выполняться, а предпросмотр сохраняется. `Escape` до применения доставки
отменяет её. Команды, события и хуки MUST NOT менять редактор или
отправлять текст агенту; таймер только обслуживает результат явного
сочетания. **INV-VOICE-001:** одна операция диктовки даёт не более одной
доставки результата; результат отменённой или устаревшей операции не
доставляется.

**REQ-VOICE-003. Чтение.** Расширение MUST озвучивать не более одного
успешного финального ответа текущего хода по `response_presented` после
записи в TUI либо в текстовом CLI-запуске (`frontend=cli`, §5.6), только
если для текущего workspace включён режим `/say-read` (`on` или однократный
`once` из `/say-read once`/`we say-read once`, сбрасываемый после следующего
завершённого ответа; состояние хранится в `~/.we/ext-state/voice.json` с
ключами `read-enabled:<canonical-workdir>`/`read-once:<canonical-workdir>`,
SPEC-Y §2.1/§8). В копию запроса допускается
одна инструкция в `request-append` на этапе `context`, не системная и
не более приоритетная, чем явное требование пользователя о формате.
Парсер MUST проверять весь ответ до запуска TTS: точные отдельные строки
`<!-- voice-v1:say -->` и `<!-- voice-v1:end -->` без отступа, только на
верхнем уровне Markdown, вне кода, HTML-блоков и цитат, непустые парные
блоки без вложений, в исходном порядке. Неразмеченный, неполный,
невалидный или выходящий за лимит ответ MUST оставаться без звука, без
запасного чтения всего Markdown. В синтез поступает только проверенный
простой текст без SSML, управляющих символов или команд фонем.
Преобразование Markdown MUST скрывать только распознанные строки
маркеров, не меняя видимый текст, структуру Markdown и исходный ответ
в истории. По умолчанию MUST использоваться локальный eSpeak NG (`ru`,
`en-us`, текст через stdin) и `paplay` (WAV через stdin); `aplay` — запасной локальный
проигрыватель, `pw-play` и отдельно установленный Piper — явные опции.
Отмена, выключение, смена области и новый запрос MUST останавливать
текущее чтение и исключать запоздалый звук. Чтение MUST NOT накладываться
на другое чтение или запись; новый захват возможен только после
подтверждённой остановки воспроизведения.

**REQ-VOICE-004. Помощник и данные.** Расширение MUST запускать только
разрешённый `we-voice-helper` через `we.exec.start` с `interactive=true`
и обмениваться ограниченными строками JSON через `we.task.*` в области
сессии. Схема, размер, срок, состояние и принадлежность ответа текущей
операции MUST проверяться до использования. Ошибка протокола, разрыв
данных, тайм-аут или неподтверждённое завершение MUST закрывать операцию
без эффекта и освобождать дочерние ресурсы. PCM/WAV остаются у помощника;
аудио, расшифровки и текст для синтеза MUST NOT попадать в служебные логи,
argv или постоянное хранилище расширения и помощника. После ручной
отправки текст обрабатывается как обычный запрос `we`. Аудиокомпоненты
MUST работать локально, без сетевого доступа, удалённых источников и
облачного резерва. Окружение и разрешения MUST быть ограничены операциями
этого расширения; допускается только `storage: true` для per-workspace
состояния чтения, без сетевых разрешений.

**REQ-VOICE-005. Управление и диагностика.** Ввод и вывод MUST включаться
и отключаться независимо; запуск TUI MUST NOT открывать микрофон.
Команды разделены по направлению и имеют плоские дефисные имена:
ввод — `/voice` (начать/остановить диктовку), `/voice-stop`, `/voice-level`,
`/voice-lang [auto|ru|en]`, `/voice-model [base|small]`, `/voice-settings`;
вывод — `/say` (проговаривание текста/файла), `/say-test`, `/say-list`,
`/say-select`, `/say-read`, `/say-lang`, `/say-engine`, `/say-player`, `/say-settings`,
`/say-stop`. CLI-паритет: `we voice`, `we voice-stop`, `we voice-level`,
`we voice-lang`, `we voice-model`, `we voice-settings`, `we say`, `we say-test`,
`we say-list`, `we say-select`, `we say-read`, `we say-lang`, `we say-engine`, `we say-player`,
`we say-settings`, `we say-stop` — имена совпадают с TUI без ведущего `/`.
Голосовой ввод в CLI не реализуется.
Сочетания по умолчанию: `Alt+V` — начать, остановить, подтвердить или
вставить по состоянию; `Alt+X` и `Escape` — остановить активную запись или
чтение (`Escape` вне голосовой операции сохраняет штатное действие TUI);
`Alt+R` — переключить чтение, а во время воспроизведения — остановить его.
Настройка параметров MUST быть доступна через дерево `/ext config voice`;
`/voice-settings` показывает настройки ввода, `/say-settings` — вывода, и
диагностику без блокирующих диалогов. Лимит захвата по умолчанию MUST
учитывать предел задачи хоста (240 с). Диагностика MUST проверять
программы, устройство, права и целостность весов; пробы уровня и чтения
MUST NOT отправлять данные агенту. Ошибки показываются без содержимого речи,
ответа и сырых ошибок подпроцесса.

**REQ-VOICE-006. Поставка и границы.** Вместе с расширением MUST
поставляться `SKILL.md` и инструкции RU/EN по отдельной установке
помощника в `PATH`, программ, прав, устройств и весов. Веса (в том числе
Piper) MUST NOT поставляться в git или пакете; проверка SHA-256 выполняется
до использования. В первый срез MUST NOT входить постоянно открытый
микрофон, активация словом, полный дуплекс, облачное аудио, обработка
аудиофайлов, подсветка произносимого текста, автоопределение языка
по умолчанию (кроме явного `--lang auto`/`mixed`) и нативная Windows.

**REQ-VOICE-007. Проговаривание заданного текста и файлов.** Команда
`we say` (и `we say-test`) в CLI и команда расширения `/say`
(и `/say-test`) в TUI MUST проговаривать заданный текст,
Markdown/текстовый файл или детерминированную тестовую фразу через тот же
локальный помощник и движок, что и чтение ответов (REQ-VOICE-003/004); TUI
MUST использовать код расширения. Синтаксис: необязательные
`--lang auto|ru|en|mixed` (также `-l`, `-lang`, `--l`), `--file FILE`
(также `-f`, `-file`, `--f`) и `--out FILE` (также `-out`, `--wav`, `-wav`,
`-o`); остальные аргументы — текст. `--out FILE` MUST сохранять
синтезированный звук в новый обычный файл с суффиксом `.wav`, `.mp3` или
`.ogg` вместо воспроизведения; существующий файл/симлинк MUST отклоняться
(`output_exists`), неверный путь/суффикс — `invalid_out`, сбой кодирования
или записи — `encode_failed`/`ffmpeg_missing`/`output_failed`. Родительский
каталог MUST существовать; временный файл создаётся в нём и публикуется
атомарно с правами 0600; файл `.wav` собирается из PCM всех порций, `.mp3`
и `.ogg` кодируются локальным `ffmpeg`. `say-test` `--out` не принимает.
Значение `--lang` задаёт режим: `auto` — определить язык по письменности текста,
`ru`/`en` — один выбранный голос, `mixed` — тандем двух голосов RU/EN
(разделение текста по письменности). Сохранённый язык вывода задаётся
командой `/say-lang [auto|ru|en|mixed]` (и `we say-lang`), а общий
сохранённый язык ввода/вывода — `/voice-lang [auto|ru|en]` (и `we voice-lang`);
по умолчанию оба `auto`: вывод идёт на языке `language`, а `--lang`
переопределяет сохранённые значения для одной команды. Одновременное указание файла и текста, неизвестный флаг, неверный
язык или `mixed` для `say-test` MUST давать диагностику использования без
запуска помощника. Без текста и файла CLI MUST говорить тестовую фразу
языка (`Привет! Это тестовая фраза для проверки.` для `ru`,
`Hello! This is a test phrase for checking.` для `en`; при `auto` — по
правилу определения текста), а TUI MUST говорить последний успешный ответ
текущего сеанса, если он есть, иначе ту же фразу. Команда `/say-test
[--lang auto|ru|en]` (и CLI `we say-test`) MUST быть эквивалентна
`/say` с этой тестовой фразой; выбор языка — из `--lang`, иначе из
сохранённого `language` (`auto` → разумный язык тестовой фразы). Для Piper
язык MUST выбирать модель: `piper_model_en`/`piper_sha256_en` для `en`
при наличии, иначе `piper_model`/`piper_sha256`. Без `mixed` MUST
использоваться один выбранный голос для всего текста, включая английские
слова и фразы. При `--lang mixed` смешанный текст MUST разделяться по
письменности на латинские и кириллические фрагменты и озвучиваться
соответствующим голосом: для Piper английский фрагмент MUST озвучиваться
английской моделью `piper_model_en`, если она задана, иначе основной
моделью; для eSpeak — английским голосом `en-us` (заданный `voice`
применяется к основному языку). Файл MUST проверяться как обычный UTF-8
файл без следования конечной символической ссылке, размером не более
64 КиБ; Markdown MUST детерминированно преобразовываться в простой текст
для речи (без кодовых блоков, HTML, комментариев, разметки ссылок,
заголовков, списков, выделения и фонемных/SSML-маркеров), итоговый текст —
не более 12 КиБ; пустой или недопустимый текст MUST отклоняться. Текст
MUST передаваться помощнику только через stdin JSON, не через argv,
служебные логи или постоянное хранилище. В CLI текст MUST выводиться на
stdout по мере проговаривания порциями в порядке речи; в TUI порции MUST
последовательно отображаться в области транскрипта в процессе
проговаривания. Команда MUST NOT создавать ход модели. В TUI `Escape` (а
также `Alt+X`/`/voice-stop`/`/say-stop`) MUST останавливать проговаривание
и исключать поздний звук; новый `/say` во время воспроизведения MUST
останавливать предыдущее проговаривание без наложения. В CLI
проговаривание MUST прерываться по `Ctrl+C` и `Escape`; escape-последовательности
навигации MUST NOT считаться отменой; при прерывании CLI MUST выводить
перевод строки и завершаться с кодом 130. Ошибка файла, помощника, синтеза
или остановка без завершения MUST давать различимый код без содержимого
речи/файла и освобождать процессы/временные файлы.

**REQ-VOICE-008. Выбор голоса диктора.** Команды `/say-list` и
`/say-select [--lang ru|en] NAME` (CLI `we say-list`/`we say-select`) MUST
позволять перечислить или выбрать установленный голос Piper. Без `NAME`
команда MUST показать имена голосов из локального каталога
`piper_voice_dir` (по умолчанию каталог `piper_model`/`piper_model_en`,
иначе `$HOME/.local/share/we-voice/voices`) с поддержкой `ru` и `en`; с
`NAME` — проверить точное имя среди обычных файлов `.onnx` с соседним
`.json`, получить SHA-256 через локальный помощник (режим `voices`) и
сохранить `piper_model`/`piper_sha256` для `ru` или
`piper_model_en`/`piper_sha256_en` для `en`, включив `tts_engine=piper`.
Для eSpeak NG `NAME` MUST проверяться на допустимое имя голоса и
сохраняться в `voice`; без `NAME` показывается текущий голос. Команда MUST
NOT открывать аудиоустройства, MUST NOT принимать произвольные пути вне
каталога голосов и MUST проверять SHA-256 перед использованием. Ошибка
каталога, имени, отсутствие модели или отказ записи MUST давать различимый
код без содержимого текста; `we say` и чтение ответов используют
выбранный голос.

**REQ-VOICE-010. Независимость аудио от workspace.** Для установленного
пользовательского расширения `~/.we/ext/voice` явные операции звукового ввода
и вывода (`/voice`, `/voice-stop`, `/say`, `/say-test`, `/say-stop` и их
сочетания) MUST работать в любом текущем каталоге без доверия workspace и без
ручных per-workspace permission-правил. Trust относится только к проектным
ресурсам и проектным расширениям (`REQ-SEC-021`) и MUST NOT гейтить capability
установленного расширения. Явные `deny`/`ask`, managed policy, отключение
расширения и fail-closed проверка установки сохраняются. Единственное
per-workspace голосовое состояние — режим автоматического чтения `/say-read`
(`D-308`); его значение по умолчанию `off` не мешает явным операциям из этого
требования.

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
  сохраняют переданный уровень. В TUI смена `/thinking`/`Shift+Tab` во
  время активного Run MUST применяться к оставшимся шагам модели текущего
  Run (уровень читается на каждом шаге и клампится по модели) и MUST
  сохраняться глобально в `default-thinking-level` (`config.yaml`), без
  записи имён моделей в `config.yaml`; явный суффикс `provider/model:level`
  синхронизирует уровень при выборе модели, иначе глобальный уровень
  сохраняется.
- Стоимость/энергия модели (необязательно): `input-cost`, `output-cost`,
  `cache-read-cost`, `cache-write-cost` (цена/1M токенов), `currency`,
  `power-watts`, `energy-price-kwh`, `energy-j-per-token`; задаются
  флагами `we models add|edit` и мастером команды `/models`;
  просмотр/установка/очистка — `we models energy` и
  `/models energy`; калибровка — `we models calibrate`/
  `/models calibrate` (`REQ-CFG-013/014`); учитываются в
  `usage`/футере (`REQ-LLM-012/014`, `REQ-CFG-011`); при отсутствии тарифа
  поле стоимости в футере не выводится, в JSON/RPC `cost_known=false`.
- Идентификатор модели: `provider/model[:thinking]`; список/фильтр через
  `we models list [search]`/`--list-models`; `--provider`
  ограничивает поиск.
- Аутентификация: env (`OPENAI_API_KEY`, `ANTHROPIC_API_KEY` и др.),
  `~/.we/auth.*`/команда `we auth`, `--api-key` (не сохраняется);
  OAuth провайдеров LLM — после 0.0.1 (`D-51`), MCP OAuth — по `D-35` в 0.0.1;
  секреты не в логах; из ветки `auth` только явные `print-api-key`/
  `print-bearer-token` выводят credential.
- Параметры: `baseUrl`, `headers`, `apiKey`/`secretRef`, `contextWindow`,
  `maxOutputTokens`, `thinking`/`reasoning`, `toolCall`, `images`,
  `stream`, `timeout/retries` (`SPEC-E/F`).
- Прокси (`REQ-CFG-020`, `REQ-LLM-015`): глобальный `http-proxy` в
  `config.yaml`, `providers.<name>.proxy` и
  `providers.<name>.models.<id>.proxy` в `models.yaml`; приоритет модель >
  провайдер > глобальный; схемы `http://` (порт по умолчанию 3128) и
  `socks5://` (порт по умолчанию 1080), `[user:password@]` необязателен
  (анонимный прокси); CLI `we models add|edit --proxy`/
  `--provider-proxy`, `we models provider add|edit ... --proxy`,
  `we models model edit ... --proxy`, `we config http-proxy`,
  `we config unset http-proxy`, TUI `/config` (дерево `config.yaml`) и `/models`
  с
  подсказками форматов; некорректный URL/схема/порт отклоняются без
  вывода пароля.
- TLS-проверка (`REQ-CFG-021`, `REQ-LLM-015`): `tls-insecure` (bool,
  по умолчанию `false`) у провайдера `providers.<name>.tls-insecure` и
  модели `providers.<name>.models.<id>.tls-insecure` в `models.yaml`
  (JSON тот же ключ); эффективное значение — провайдер ИЛИ модель; при
  `true` LLM-транспорт отключает проверку сертификата
  (`InsecureSkipVerify`), при `false`/отсутствии — штатная проверка;
  CLI `we models add|edit --tls-insecure`/`--provider-tls-insecure`,
  `we models provider add|edit --tls-insecure`,
  `we models model add|edit --tls-insecure`,
  `we config models.providers.<name>.tls-insecure <true|false>`,
  `we config models.providers.<name>.models.<id>.tls-insecure <true|false>`,
  `we config unset ...`, TUI `/config` по тем же путям, `/models` и шаги
  мастера; включённый флаг даёт warning в лог и `we doctor`;
  `we models list --json` содержит `tls-insecure`.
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
- Длинная фаза (`REQ-LLM-018/019`): граница LLM вычисляет `not-before`
  (`REQ-LLM-010`) и подтверждает состояние до вывода; `core` владеет
  ожиданием и повторно проверяет допуск к отправке.

- Схемы инструментов (`REQ-LLM-017`): граница `internal/llm` нормализует
  `Tool.InputSchema` в JSON Schema object (`type: object`, `properties` —
  объект, `required` — массив) перед отправкой во всех 4 провайдерах и в
  обоих путях (`internal/llm/tools_schemas.go`: `convertSchemas`,
  `normalizeToolSchema`); пустая/некорректная схема (например
  `"properties": []`) заменяется на корректную, исходная карта не
  изменяется; llama.cpp `b13026` на некорректной схеме отвечает `HTTP 500
  JSON schema error at #: properties must be an object` (BUG-0065).
- Текстовая разметка tool-call (`REQ-LLM-016`, ADR-0029): граница
  `internal/llm` нормализует `text`-блок/`text_delta` с XML/DSML-конвертом
  в структурные `tool_use` (`ContentBlock.Textual=true`,
  `ID=call_text_<seq>_<n>`, `Input` — JSON-объект строковых значений),
  streaming-holdback не выпускает сырую разметку и даёт эквивалентный
  результат при любом разбиении; ошибки `llm: textual tool-call envelope:
  ...`; `Message`/`Request` не меняются. `internal/core` приводит типы по
  JSON Schema инструмента, сохраняет fail-loud guard для остаточного
  маркера и не содержит собственного распознавателя форм.

## 7. Форматы вывода

- `text`: финальный текст ассистента в stdout; ошибки — stderr.
- `json` (JSONL): записи событий (header/session, message/turn,
  tool_call/result, usage, compaction, error, done, а также
  `subagent_start`/`subagent_end` со снимком `subagent` (включая
  `prompt` — маскированный текст задания); события субагента
  несут `agent_id`/`agent_role` — `REQ-AGENT-005`, `REQ-TUI-035`) с `type`/`ts`/полями;
  стабильные имена/версия (`SPEC-B`/Q).
- `rpc` (JSONL): команды stdin + ответы/события stdout; корреляция `id`;
  `initialize`, `prompt`, `abort`, `shutdown` (минимальный набор MVP,
  расширение — OPEN); без смешивания логов в stdout.
- Длинный повтор (`REQ-LLM-020`): в text безопасный статус в stderr,
  stdout неизменен; JSONL/RPC сохраняют `retry` с `type`, `ts`, числовыми
  `attempt`, `total`, `delay_ms` и существующей RPC-корреляцией `requestId`.
  Только для длинной фазы — `phase: provider_auto_resume`, `attempt` от 1
  для запроса, `total: 0` (число попыток неизвестно), `delay_ms` округляется
  вверх; событие ребёнка адресуется `agent_id`/`agent_role`, не в main.
  `run-outcome.retries` считает планирования, включая отменённые после
  планирования; поля и семантика старых фаз не меняются. Без сырых ошибок,
  заголовков, запроса или секретов.
- `--export`: HTML или JSONL-сессия (по расширению/флагу); HTML содержит
  встроенный канонический блок для устойчивого импорта (`REQ-SES-003`).

## 8. Требования к совместимости/проверке

- Эталонный список опций/команд — `doc/ai/research/0001` (pi 1.10.0);
  отличия — матрица `SPEC-C` §5; тесты парсера/справки/JSONL.
- `REQ-CLI-*`, `REQ-TUI-*`, `REQ-EXT-*`, `REQ-LLM-*` — в `SPEC.md`;
  приёмочные сценарии — `SPEC-Q`, тесты — `SPEC-G`.
