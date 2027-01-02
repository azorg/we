# СПЕЦИФИКАЦИЯ: ПРИЛОЖЕНИЕ W — КАРТА КОМАНД И ОПЦИЙ CLI/TUI (ДЕРЕВО)

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-W-command-map.md` |
| Проект | We Extend (`we`), `github.com/azorg/we` |
| Версия | 0.0.2 |
| Дата | 2026-12-21 |
| Статус | ACTIVE (нормативное приложение) |
| Основание | ADR-0034, D-122, D-99, SPEC-D §2.1–§2.4c, SPEC-V, `REQ-CFG-019`, `REQ-TUI-022` |
| Связи | `doc/ai/bugs/0067.command-grammar-set-verb-regression.md` |

## 1. Назначение и нормативность

1.1. Приложение — **единственный нормативный эталон дерева команд и
опций** `we` (CLI и TUI). Команда — корень дерева; подкоманды/операции —
ветви; аргументы, опции и пути листьев — листья.

1.2. Код (`internal/cmd`, `internal/tui/command_registry.go`), справка
(`we --help`, `we <cmd> --help`, `/help`), `doc/man/we*.1`, руководства
`doc/manual/manual.{ru,en}.md`, `FAQ` и автодополнение MUST соответствовать
этому дереву. Любое расхождение — дефект (`W-INV-02`).

1.3. Изменение дерева — только через ADR/`D-*` с обновлением этого
приложения (и `SPEC-D`/`SPEC-V` — где они ссылаются на грамматику).

1.4. Полные деревья — plain text вставки `W-TREE-CLI` (§3) и `W-TREE-TUI`
(§4); соответствие команд — `W-MAP` (§5); привязка параметров
листьев к файлам/структурам — `W-BIND` (§5.1). Текст в блоках — нормативный.

## 2. Грамматика и общие правила

- `W-REQ-01` **Команда = файл.** Команды верхнего уровня по файлам
  состояния: `config` (`config.yaml`), `models` (`models.yaml`), `keys`
  (`keybindings.yaml`), `mcp` (`mcp.yaml`), `permissions`
  (`permissions.yaml`), `trust` (`trust.yaml`), `auth` (`auth.yaml`),
  `redaction` (`redaction.yaml`). Имена команд — полные, без усечений;
  алиасы не вводятся.
- `W-REQ-02` **Корень команды.** `we <команда>` (CLI, TTY) /
  `/<команда>` (TUI) открывает интерактивное дерево своего файла
  (`pkg/menu`: `TAB`/`Shift+Tab`, `Enter`, `Esc`, фильтр). CLI без TTY —
  явная ошибка usage (код 2), без зависания.
- `W-REQ-03` **Чтение.** `we <команда> <путь>` /
  `/<команда> <путь>` — вывести значение. Секретный лист → статус, не
  значение.
- `W-REQ-04` **Запись.** `we <команда> <путь> <значение>` /
  `/<команда> <путь> <значение>` — установить значение (значение с
  пробелами — в кавычках; пустая строка — значение, не сброс).
- `W-REQ-05` **Сброс.** `we <команда> unset <путь>` /
  `/<команда> unset <путь>` — единственная форма сброса.
- `W-REQ-06` **Операции.** `we <команда> <операция> [аргументы...]` /
  `/<команда> <операция> [аргументы...]`. Полный перечень операций —
  `W-TREE-CLI`/`W-TREE-TUI`; иных «подглаголов» нет.
- `W-REQ-07` **Запрет глаголов `get`/`set`.** Формы с глаголами
  `get`/`set` (в т.ч. подглагол операции) MUST NOT входить в грамматику:
  `<команда> get …`, `<команда> set …`, `<команда> <операция> set …` —
  ошибка код 2 с подсказкой канонической формы, без исполнения
  (`ADR-0034` §2.4/§2.4b, `D-122`).
- `W-REQ-08` **Разрешение первого токена.** Первый токен после команды
  разрешается по каталогу схемы (операция или путь). Неизвестный токен
  или коллизия — fail-closed ошибка код 2 с подсказкой.
- `W-REQ-09` **Опции и значения.** `--` завершает опции. `<TAB>` на пути —
  подсказка из каталога схемы; `<TAB>` на значении — подсказка допустимых
  значений.
- `W-REQ-10` **Коды возврата.** `0` — успех; `1` — ошибка выполнения;
  `2` — ошибка использования/аргументов (включая legacy-формы: они
  отклоняются с подсказкой канона без исполнения, `D-99`).
- `W-REQ-11` **Секреты.** Секретные листья показывают статус, не
  значение; печать credential — только явными операциями `print-*`.
- `W-REQ-12` **Привязка параметров.** Каждый лист команд файлов
  (`config`, `models`, `keys`, `mcp`, `permissions`, `trust`, `auth`,
  `redaction`) MUST иметь запись в `W-BIND` (§5.1) в формате
  `<файл>:<Struct>.<Attr> — <тип>`; тип — Go-тип поля структуры
  (`string`, `int`, `float64`, `bool`, `[]string`, `map[string]…`,
  указатель `*T` или вложенная структура). Привязка описывает
  фактическое соответствие YAML/JSON-ключа (тег `yaml`/`json`) полю
  Go-структуры; расхождение — дефект.
- `W-REQ-13` **Полная достижимость листьев.** Каждый лист `W-BIND`
  (§5.1) MUST быть достижим через команду своего файла в CLI и TUI:
  чтение `<команда> <путь>`, запись `<команда> <путь> <значение>`, сброс
  `<команда> unset <путь>` (или эквивалентная операция команды);
  вложенный путь адресуется в точечной форме (`redaction.markers.prefix`,
  `limits.bash-timeout-ms`); канонический адрес pi-алиаса — канонический
  лист (`models` в `config.yaml` — алиас `enabled-models`, отдельного пути
  и команды не имеет; `we config models` остаётся retired-hint);
  интерактивное дерево и `TAB`-автодополнение MUST доводить до
  листа/значения без тупика, предлагая полные точечные пути и конкретные
  экземпляры шаблонов (не литеральные `<name>`/`<id>`/`<provider>`/
  `<workspace>`/`rules[]`); недостижимый лист или тупиковая подсказка —
  дефект (`INV-CFG-002`).
- `W-REQ-14` **Исключения доступности (whitelist).** Прямой `set`/`unset`
  не обязателен только для явно перечисленных листьев; каждый обязан
  иметь эквивалентную операцию/чтение и причину:
  - operation-only: `models:last-model` (выбор `/model`/`--model`),
    `models:default-ref` (управляется `default-model` и операциями
    моделей), 16 полей правил permissions (`user.rules[].*`,
    `projects.<workspace>.rules[].*`: `tool`/`resource`/`effect`/`scope` —
    через `allow`/`deny`/`revoke`/`reset`; `id`/`created`/`source`/
    `workspace` — read-only метаданные), `trust:decisions.<workspace>.updated`
    (метаданные; `decision` — через `set`/`allow`/`deny`, `reset` — через
    `unset`), `auth:entries.<provider>.type` (через `auth set`/`login`),
    `permissions:version`, `trust:version` (read-only константы);
  - фиксированные/валидационные: `config:telemetry` (только `false`/
    сброс; включение запрещено), обязательные поля
    `models:providers.<name>.api` и `mcp:servers.<name>.url|command`
    (взаимоисключение/обязательность транспорта — не пробел доступности);
  - `<agentDir>/redaction-templates.yaml` — не лист конфигурации и не
    управляется через TUI/CLI: файл шаблонов редактируется обычным
    редактором; команды `we redaction templates`/`/redaction templates`
    только печатают embedded и создают копию умолчаний (`--write`/`write`);
    при наличии файла он заменяет embedded, при отсутствии используется
    embedded (`go:embed`); `INV-CFG-002` на файл не распространяется;
  - проектный `.we/permissions.yaml` — read-only исключение: файл
    политики сужения (может только запрещать/спрашивать: `deny`/`ask`,
    правила `allow` игнорируются) и командами не пишется — ни одной
    формой (`<path> <value>`, `unset`, `allow`/`deny`/`revoke`/`reset`,
    `--path FILE`); редактируется вручную; команды записи всегда пишут
    пользовательский `permissions.yaml` по workspace (`--scope project`
    адресует запись в `~/.we/permissions.yaml` с ключом-workspace);
    чтение проектных правил — `permissions list --project <ws>`
    (источник `project-file`) и путь `projects.<workspace>.rules`
    (чтение списка правил).
  Гейт перебора листьев допускает только перечисленные исключения;
  остальные листья — строго чтение+запись+сброс.
- `W-REQ-15` **Адресация проектных файлов.** `.we/config.yaml`,
  `.we/models.yaml`, `.we/mcp.yaml` адресуются командами CLI и TUI
  общими опциями: `--path FILE` (`config`/`models`/`mcp`, включая корень
  и интерактивное дерево) и `--scope project [--project <ws>]`
  (`mcp`, включая `edit`, и project-scope операции `permissions`/
  `redaction`); грамматика путей/значений та же, что для пользовательских
  файлов; `--path` в TUI допускается перед путём/операцией/корнем.
  `--path FILE` имеет приоритет над `--scope`; `--scope` для `mcp`
  принимает `global|project` (по умолчанию `global` — пользовательский
  файл), `--project <ws>` задаёт workspace (по умолчанию текущий
  каталог) и без `--scope project` смысла не имеет; пути
  `mcp:servers.<name>.*`, операции `mcp` (включая `edit`) и
  интерактивное дерево `mcp` при `--scope project` читают и пишут
  `.we/mcp.yaml`; проектный файл `.we/permissions.yaml` в
  `--path`/`--scope` не участвует (`W-REQ-14`).

## 3. `W-TREE-CLI` — полное дерево CLI `we` (plain text)

```text
we
├── (без команды)                           # TUI на TTY; иначе default run (prompt)
├── -h | --h                                # короткая справка
├── -help | --help | help [<command>]       # полная справка
├── -v | --version | version                # версия и метаданные сборки
│
├── [глобальные опции — до команды]
│   ├── -C DIR | --workdir DIR               # рабочий каталог команды (~/~/...; также --workdir=DIR)
│   ├── --agent-dir DIR                     # = WE_AGENT_DIR; также --agent-dir=DIR
│   ├── --tui-mode fullscreen|regular
│   ├── --resume ID
│   ├── --verbose
│   ├── -log-* | --log-*                     # весь набор xlog, включая --log-level; WE_LOG_* (REQ-E-040)
│   ├── --offline
│   ├── --export FILE [out]
│   ├── --genconf | --genconf-yaml FILE | --genconf-json FILE
│   ├── --mkconf | --updateconf [--backup] | --showconf | --reset
│   ├── --no-comments
│   └── -p | --print                        # один промпт и печать ответа
│
├── run [options] <prompt...>               # неинтерактивный запуск
│   ├── модель:   --provider, --model/-m, --models, --thinking <level>,
│   │              --api-key, --list-models [search], --max-tokens N,
│   │              --minillm               # явный выбор we/minillm
│   │              --minillm-full | --minillm-context N  # профиль и контекст we/minillm
│   ├── вывод:    --mode text|json|rpc, --preview-request
│   ├── права:    --permission-mode chat|ask|accept-edits|full-access|all,
│   │              --full-access/--yolo/--auto, --approve/-a, --no-approve/-na
│   ├── redaction: --redaction-policy ask|mask|send
│   ├── сессия:   -c/--continue, -r/--resume, --session PATH|ID,
│   │              --session-id ID, --fork PATH|ID, --session-dir DIR,
│   │              --no-session, -n/--name NAME
│   ├── ресурсы:   -e/--extension PATH, -ne/--no-extensions, --no-mcp,
│   │              --skill PATH, -ns/--no-skills, --prompt-template PATH,
│   │              -np/--no-prompt-templates, --theme PATH, --use-theme NAME,
│   │              --no-themes, -nc/--no-context-files
│   ├── инструменты: -t/--tools LIST, -xt/--exclude-tools LIST,
│   │                -nt/--no-tools, -nbt/--no-builtin-tools
│   ├── промпт:   --system-prompt TEXT|PATH,
│   │              --append-system-prompt TEXT|PATH (повторяемый)
│   └── процесс:  --max-steps N, --log-level, --offline, --verbose, --tui-mode
│
├── tui [options]                           # интерактивный TUI
│   └── опции: --model, --models, --minillm, --minillm-full, --minillm-context,
│              --permission-mode, --full-access, --yolo,
│              --auto, --tui-mode, --thinking, --no-mcp, --no-context-files,
│              --verbose, --log-level, --offline, --extension/-e,
│              --no-extensions, --skill, --no-skills, --prompt-template,
│              --no-prompt-templates, --theme, --use-theme, --no-themes,
│              --continue, --resume, --session, --session-id, --fork, --name,
│              --approve/-a, --no-approve/-na, --session-dir, --no-session,
│              --system-prompt, --append-system-prompt, --tools/-t,
│              --exclude-tools/-xt, --no-tools, --no-builtin-tools
│
├── config                                  # config.yaml (или --path FILE)
│   ├── <path>                              # чтение
│   ├── <path> <value>                      # запись
│   ├── unset <path>                        # сброс
│   ├── show [<target>]
│   ├── validate
│   ├── reload
│   ├── init | path | migrate | edit | reset   # host-операции (CLI-only)
│   └── опции: --path FILE, --no-comments   # --path FILE: .we/config.yaml
│
├── models                                  # models.yaml (или --path FILE)
│   ├── <path> | <path> <value> | unset <path>
│   ├── list | add | edit | remove
│   ├── provider <add|edit|remove|list>
│   ├── model <add|edit|remove|list|default>
│   ├── energy <show|set|clear>
│   ├── calibrate
│   └── опции: --provider, --api, --base-url, --proxy, --provider-proxy,
│              --tls-insecure, --provider-tls-insecure,
│              --model, --name, --context-window, --max-tokens, --thinking,
│              --tools, --input-cost, --output-cost, --currency, --power-watts,
│              --energy-price-kwh, --energy-j-per-token, --no-default,
│              --api-key-stdin, --probe, --interactive, --json, --path,
│              --no-comments              # --path FILE: .we/models.yaml
│
├── keys                                    # keybindings.yaml
│   ├── <path> | <path> <value> | unset <path>
│   ├── list | reset | --defaults | defaults | --interactive
│   ├── <action> <keys|default|disable>
│   └── опции: --json, --defaults, --interactive
│
├── mcp                                     # mcp.yaml (или --path FILE)
│   ├── <path> | <path> <value> | unset <path>
│   ├── list | add | remove | edit | enable | disable | expose | probe |
│   │   call | login | logout
│   │   ├── expose <name> <direct|codemode|deferred>
│   │   └── call <server> <tool> [json-args]
│   └── опции: --name, --command, --arg, --env, --url, --exposure, --scope,
│              --project, --path, --json  # --scope project|global
│                                          # (default global), --project <ws>,
│                                          # --path FILE (приоритет выше)
│
├── permissions                             # permissions.yaml (только пользовательский файл)
│   ├── <path> | <path> <value> | unset <path>
│   ├── list | allow | deny | revoke | reset | mode | read-all | all | help
│   └── опции: --project PATH, --scope session|project|user, --resource,
│              --id, --tool, --json        # .we/permissions.yaml — read-only
│                                          # (W-REQ-14); запись идёт в
│                                          # пользовательский файл по workspace
│
├── trust                                   # trust.yaml
│   ├── <path> | <path> <value> | unset <path>
│   ├── status | allow | deny | reset | list   [workspace]
│   └── опции: --json
│
├── auth                                    # auth.yaml
│   ├── <path> | <path> <value> | unset <path>  # секрет: статус / скрытый ввод
│   ├── status | set | login | logout | check | print-api-key | print-bearer-token
│   └── опции: --provider, --api-key, --api-key-stdin, --json
│
├── redaction                               # redaction.yaml (политика)
│   ├── <path> | <path> <value> | unset <path>  # projects.<workspace>.policy
│   ├── status
│   ├── policy                              # без значения — показать
│   ├── policy <ask|mask|send> [--scope user|project]
│   ├── reset [--scope project|user|all]
│   ├── preview [<text>]
│   ├── templates                         # встроенная библиотека шаблонов (YAML)
│   └── опции: --json, --scope, --project PATH, --path FILE
│
├── session
│   ├── list | ls
│   ├── show | import | delete | fork | rename
│   ├── export <id> [file]
│   └── опции: --session-dir DIR, --json, --overwrite, --name, --html
│
├── ext
│   ├── config NAME [KEY [VALUE] | --unset KEY]
│   ├── new <name> | lint <path> | list | test <path>
│   ├── invoke <path> <tool> [json-args]
│   ├── pack <path> [out] | install <pack> --yes | keygen [--out PREFIX]
│   ├── export | import | enable <name> | disable <name> | uninstall <name> --yes
│   └── опции: --runtime, --dir, --json, --out, --yes, --overwrite, --sign,
│              --sign-key, --trusted-keys, --review-token, --timeout
│
├── pack <path> [out] | pack export <path> [out] | pack import <pack> --yes
├── install <pack> --yes [--overwrite] [--trusted-keys DIR] [--dir DIR]
├── remove <name> --yes [--dir DIR]
├── uninstall <name> --yes [--dir DIR]
├── list [--dir DIR] [--json]
├── update [self|source] [--extensions] [--models] [--all] [--force] [--self]
├── doctor [--config FILE] [--session-dir DIR] [--json] [--probe-local]
│          [--probe-api] [--strict]
├── audit <list|ls|export|path> [--json] [--limit N] [--kind K] [--tool T]
│         [--decision D] [--format json] [--output FILE]
├── diag [--output FILE]
├── snapshot <list|restore> [--json]        # restore <id>
├── idx [<build|check|stats|search|sym|refs|file|map|docs|export|mcp>] [options]
│   ├── build [--maps] [--root DIR] [--json] [--limit N] [--language L] [--provider ID] [--path SUB]
│   ├── check [--root DIR] [--json] [--language L] [--provider ID] [--path SUB]
│   ├── stats [--root DIR] [--json] [--language L] [--provider ID] [--path SUB]
│   ├── search <text> | sym <name> | refs <name> | file <path>
│   │   опции: --root DIR, --json, --limit N, --language L, --provider ID, --path SUB
│   ├── map [filter] | docs [filter]
│   │   опции: --root DIR, --json, --limit N, --language L, --provider ID, --path SUB
│   ├── export [--root DIR] [--json] [--language L] [--provider ID] [--path SUB]  # JSON snapshot to stdout
│   └── mcp [--root DIR]                    # stdio JSON-RPC 2.0 MCP-мост
├── handbook [<topic|search|manual|extensions|faq|features|readme|roadmap|man|full|all|export>] [--lang ru|en] [--format md|txt] [--json] [--limit N]
│   └── аргумент: тема/поиск/раздел/страница/файл экспорта; TUI /handbook — пейджер
├── voice                                   # голосовой ввод (паритет с TUI /voice*)
│   ├── voice [stop|level|lang|model|settings]  # диктовка, уровень, язык/модель, настройки
├── voice-stop                              # остановить диктовку (/voice-stop)
├── voice-level [on|off]                    # проба уровня (/voice-level)
├── voice-lang [auto|ru|en]                 # общий язык ввода/вывода (/voice-lang)
├── voice-model [base|small]                # модель диктовки (/voice-model)
├── voice-settings                          # настройки и диагностика ввода (/voice-settings)
├── voice-shortcuts [NAME [KEY]]            # горячие клавиши voice/say; reset/--defaults — сброс (/voice-shortcuts)
├── voice-shortcuts-wizard                  # мастер горячих клавиш (/voice-shortcuts-wizard)
├── say [--lang auto|ru|en|mixed] [--file FILE] [--out FILE] [TEXT...] # голосовой вывод: текст/файл или сохранение WAV/MP3/OGG (/say)
├── say-test [--lang auto|ru|en]            # тестовая фраза (/say-test)
├── say-list                                # голоса (/say-list)
├── say-select [--lang ru|en] NAME          # выбрать голос (/say-select)
├── say-read [on|off|once|toggle|status]     # чтение ответов; once — следующий ответ, затем off (/say-read)
├── say-lang [auto|ru|en|mixed]             # сохранённый язык вывода; mixed — тандем RU/EN (/say-lang)
├── say-engine [espeak|piper]               # движок синтеза (/say-engine)
├── say-player [paplay|aplay|pw-play]       # проигрыватель (/say-player)
├── say-settings                            # настройки и диагностика вывода (/say-settings)
├── say-stop                                # остановить воспроизведение (/say-stop)
├── transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE # аудио → UTF-8 текст (/transcribe)
├── minillm [status]                        # доступность локальной мини-LLM we/minillm (/minillm)
├── init [dir] [--yes] [--claude]           # AGENTS.md (+ CLAUDE.md); без перезаписи
└── ls [--json] [--session-dir DIR]         # shortcut: we session list
```

## 4. `W-TREE-TUI` — полное дерево TUI `/` (plain text)

```text
/
├── General
│   ├── /handbook [topic | search <query> | manual|extensions|faq|features|readme|roadmap|man [section]]
│   ├── /init [AGENTS.md|CLAUDE.md] [--claude]
│   ├── /help [command]
│   ├── /debug
│   ├── /search <text>
│   ├── /idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]
│   │   ├── опции: --root DIR | --json | --limit N | --language LANG | --provider ID | --path FILE
│   │   ├── build: --maps                    # пересборка doc/ai/index через генератор
│   │   └── mcp — только CLI (we idx mcp)    # stdio-мост в TUI не запускается
│   ├── /cd [path]
│   ├── /ls [ls-arguments...]
│   ├── /pwd
│   ├── /quit | /exit
│   ├── /changelog
│   ├── /copy
│   ├── /clr
│   └── /reload
├── Context / Sessions
│   ├── /compact [instructions]
│   ├── /tree [filter]
│   ├── /new
│   ├── /session
│   ├── /name [name]
│   ├── /resume [id|query|rename <id> <name>|delete <id> --yes]
│   ├── /fork [message-index]
│   ├── /clone
│   ├── /export [path]
│   └── /import <path>
├── Models/settings
│   ├── /ext
│   │   ├── list | ls | enable <name> | disable <name> | uninstall <name> --yes
│   │   ├── config NAME [KEY [VALUE] | --unset KEY]
│   │   └── new | lint | test | invoke | pack | export | install | import | keygen
│   ├── /model [provider/model[:thinking]|list]
│   ├── /minillm [on|status|off] [-c N|--context N] [--full]  # runtime-псевдомодель we/minillm (без записи models.yaml/last-model)
│   ├── /thinking [off|minimal|low|medium|high|xhigh|max]
│   ├── /scoped-models
│   ├── /config                            # config.yaml (или --path FILE)
│   │   ├── <path> | <path> <value> | unset <path>
│   │   ├── show | validate | reload
│   │   └── опции: --path FILE            # .we/config.yaml, до пути/операции/корня
│   ├── /models                            # models.yaml (или --path FILE)
│   │   ├── <path> | <path> <value> | unset <path>
│   │   ├── list | add | edit | remove | provider | model | energy | calibrate
│   │   └── опции: --path FILE            # .we/models.yaml
│   ├── /keys                              # keybindings.yaml
│   │   ├── <path> | <path> <value> | unset <path>
│   │   └── list | reset | --defaults
│   ├── /mcp                               # mcp.yaml (или --path FILE)
│   │   ├── <path> | <path> <value> | unset <path>
│   │   ├── list | add | remove | edit | enable | disable | expose | probe |
│   │   │   call | login | logout
│   │   └── опции: --scope project|global, --project <ws>, --path FILE
│   │                                      # --scope project: .we/mcp.yaml
│   ├── /permissions                       # permissions.yaml (только пользовательский)
│   │   ├── <path> | <path> <value> | unset <path>
│   │   └── list | allow | deny | revoke | reset | read-all | all | mode
│   │                                      # .we/permissions.yaml — read-only (W-REQ-14)
│   ├── /trust                             # trust.yaml
│   │   ├── <path> | <path> <value> | unset <path>
│   │   └── status | allow | deny | reset | list
│   ├── /auth                              # auth.yaml
│   │   ├── <path> | <path> <value> | unset <path>  # секрет: статус / скрытый ввод
│   │   └── status | set | login | logout | check | print-api-key | print-bearer-token
│   └── /redaction                         # redaction.yaml (политика)
│       ├── <path> | <path> <value> | unset <path>  # projects.<workspace>.policy
│       ├── status
│       ├── policy [<ask|mask|send> [session|project|global]]
│       ├── reset [session|project|global|all]
│       ├── preview [<text>]
│       └── templates
├── Privacy
│   ├── /preview-request <prompt...>
│   └── /priv-guard [on|off|status]
├── Web
│   └── /web [on|off|status]
└── Custom
    ├── /skill:<name>                      # при enable-skill-commands: true
    └── /<prompt-template>                 # промпт-шаблоны
```

## 5. `W-MAP` — соответствие TUI ↔ CLI

| TUI | CLI | Примечание |
|---|---|---|
| `/config …` | `we config …` | одинаковая грамматика (`<path>`, `unset`, операции) |
| `/models …` | `we models …` | операции те же |
| `/keys …` | `we keys …` | |
| `/mcp …` | `we mcp …` | |
| `/permissions …` | `we permissions …` | |
| `/trust …` | `we trust …` | |
| `/auth …` | `we auth …` | секреты: статус/скрытый ввод |
| `/redaction …` | `we redaction …` | `status, policy, reset, preview, templates` |
| `/ext …` | `we ext …` | `list`, `enable`, `disable`, `uninstall --yes` (confirm без `--yes`), `config`, authoring-подкоманды; общий applet (`INV-TERM-001`) |
| `/idx …` | `we idx …` | `build`, `check`, `stats`, `search`, `sym`, `refs`, `file`, `map`, `docs`, `export` и флаги `--root`, `--json`, `--limit`, `--language`, `--provider`, `--path`, `build --maps`; `mcp` — только CLI (`we idx mcp`); без провайдера — явная диагностика; общий фасадный applet |
| `/session`, `/resume`, `/fork`, `/clone`, `/export`, `/import` | `we session <op>` | TUI-формы сессий |
| `/handbook …` | `we handbook …` | TUI: read-only пейджер транскрипта (`less`-поиск/навигация); `full`/`export` — только CLI |
| `/init …` | `we init …` | создание `AGENTS.md`/`CLAUDE.md` после подтверждения; hard-deny агента не меняется |
| — | `we run …` | неинтерактивный запуск (TUI — интерактив) |
| `/<command>` | `we <command>` | общий разбор токена (`pkg/menu.NormalizeToken`, ведущий `/` допускается) |

### 5.1. `W-BIND` — привязка параметров файлов к структурам

Формат записи: `<файл>:<Struct>.<Attr> — <тип>` (для вложенных и
динамических ключей — `file:Struct.<Map>[<key>].Attr — <тип>` и
`file:Struct.Attr[].Attr — <тип>`). Допустимые значения — как в
`W-TREE-*`; источник типов — Go-структуры `internal/config`, `pkg/mcp`,
`internal/perm`, `pkg/trust`. Путь команды — ключ меню/CLI/TUI
(включая pi-алиасы, нормализуемые `normalizeConfigAliases`);
канонический yaml/json-ключ структуры указан в привязке (`omitempty` не
меняет имя).

#### 5.1.1. `config.yaml` (`internal/config.Config`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `http-proxy` | `config.yaml:Config.HTTPProxy — string` (секрет) |
| `theme` | `config.yaml:Config.Theme — string` |
| `tui-mode` | `config.yaml:Config.TuiMode — string` |
| `quiet-startup` | `config.yaml:Config.QuietStartup — string` |
| `enable-skill-commands` | `config.yaml:Config.EnableSkillCommands — bool` |
| `fullscreen-scrollbar` | `config.yaml:Config.FullscreenScrollbar — string` |
| `scroll-lines` | `config.yaml:Config.ScrollLines — int` |
| `tps-window-seconds` | `config.yaml:Config.TpsWindowSeconds — int` |
| `double-escape-action` | `config.yaml:Config.DoubleEscapeAction — string` |
| `hide-thinking-block` | `config.yaml:Config.HideThinkingBlock — bool` |
| `mouse` | `config.yaml:Config.Mouse — bool` |
| `permission-mode` | `config.yaml:Config.PermissionMode — string` |
| `max-tokens` | `config.yaml:Config.MaxTokens — int` |
| `max-steps` | `config.yaml:Config.MaxSteps — int` |
| `auto-continue-at-usage-limit` | `config.yaml:Config.AutoContinueAtUsageLimit — bool` |
| `session-dir` | `config.yaml:Config.SessionDir — string` (legacy-алиасы: `sessionDir`, `sessions.dir`, `paths.sessionDir`) |
| `default-provider` | `config.yaml:Config.DefaultProvider — string` |
| `default-thinking-level` | `config.yaml:Config.DefaultThinkingLevel — string` |
| `models` (YAML-алиас `enabled-models`; отдельного пути/листа нет) | `config.yaml:Config.Models — []string` |
| `thinking-budgets` | `config.yaml:Config.ThinkingBudgets — map[string]int` |
| `model-thinking-levels` | `config.yaml:Config.ModelThinkingLevels — map[string]string` |
| `enabled-models` | `config.yaml:Config.EnabledModels — []string` |
| `tools.default-tools` | `config.yaml:ToolsConfig.DefaultTools — []string` (legacy-алиасы: `defaultTools`, `tools.defaultTools`, `default-tools`) |
| `offline` | `config.yaml:Config.Offline — bool` |
| `telemetry` | `config.yaml:Config.Telemetry — bool` |
| `steering-mode` | `config.yaml:Config.SteeringMode — string` |
| `follow-up-mode` | `config.yaml:Config.FollowUpMode — string` |
| `external-editor` | `config.yaml:Config.ExternalEditor — string` |
| `tree-filter-mode` | `config.yaml:Config.TreeFilterMode — string` |
| `fullscreen-exit-output` | `config.yaml:Config.FullscreenExitOutput — string` |
| `fullscreen-copy-on-select` | `config.yaml:Config.FullscreenCopyOnSelect — bool` |
| `fullscreen-wheel-scroll-lines` | `config.yaml:Config.FullscreenWheelScrollLines — string` |
| `editor-padding-x` | `config.yaml:Config.EditorPaddingX — int` |
| `output-pad` | `config.yaml:Config.OutputPad — int` |
| `autocomplete-max-visible` | `config.yaml:Config.AutocompleteMaxVisible — int` |
| `show-hardware-cursor` | `config.yaml:Config.ShowHardwareCursor — bool` |
| `clear-on-shrink` | `config.yaml:Config.ClearOnShrink — bool` |
| `show-terminal-progress` | `config.yaml:Config.ShowTerminalProgress — bool` |
| `shell-path` | `config.yaml:Config.ShellPath — string` |
| `shell-command-prefix` | `config.yaml:Config.ShellCommandPrefix — string` |
| `http-idle-timeout-ms` | `config.yaml:Config.HTTPIdleTimeoutMs — string` |
| `show-images` | `config.yaml:Config.ShowImages — bool` |
| `packages` | `config.yaml:Config.Packages — []PackageConfig` |
| `skills` | `config.yaml:Config.Skills — []string` |
| `prompts` | `config.yaml:Config.Prompts — []string` |
| `themes` | `config.yaml:Config.Themes — []string` |
| `default-project-trust` | `config.yaml:Config.DefaultProjectTrust — string` |
| `subagent-max-depth` | `config.yaml:Config.SubagentMaxDepth — int` |
| `log-level` | `config.yaml:Config.LogLevel — string` |
| `strict-config` | `config.yaml:Config.StrictConfig — bool` |

Вложенные и составные параметры `config.yaml`:

| Путь команды | file:Struct.attr — тип |
|---|---|
| `output.level` | `config.yaml:OutputConfig.Level — string` |
| `output.thinking` | `config.yaml:OutputConfig.Thinking — string` |
| `output.tools` | `config.yaml:OutputConfig.Tools — string` |
| `output.timings` | `config.yaml:OutputConfig.Timings — string` |
| `output.preview-lines` | `config.yaml:OutputConfig.PreviewLines — int` |
| `output.thinking-lines` | `config.yaml:OutputConfig.ThinkingLines — int` |
| `output.expand-all` | `config.yaml:OutputConfig.ExpandAll — bool` |
| `ui.lang` | `config.yaml:UIConfig.Lang — string` |
| `redaction.policy` | `config.yaml:RedactionConfig.Policy — string` |
| `redaction.entities` | `config.yaml:RedactionConfig.Entities — []string` |
| `redaction.allowlist` | `config.yaml:RedactionConfig.Allowlist — []string` |
| `redaction.tags` | `config.yaml:RedactionConfig.Tags — map[string]string` |
| `redaction.style` | `config.yaml:RedactionConfig.Style — string` |
| `redaction.surrogate-guard` | `config.yaml:RedactionConfig.SurrogateGuard — string` |
| `redaction.libraries` | `config.yaml:RedactionConfig.Libraries — []string` |
| `redaction.dictionaries` | `config.yaml:RedactionConfig.Dictionaries — map[string][]string` |
| `redaction.markers.enabled` | `config.yaml:RedactionMarkersConfig.Enabled — *bool` |
| `redaction.markers.prefix` | `config.yaml:RedactionMarkersConfig.Prefix — string` |
| `redaction.markers.as-is-prefix` | `config.yaml:RedactionMarkersConfig.AsIsPrefix — string` |
| `redaction.markers.close` | `config.yaml:RedactionMarkersConfig.Close — string` |
| `redaction.markers.escape` | `config.yaml:RedactionMarkersConfig.Escape — string` |
| `compaction.enabled` | `config.yaml:CompactionConfig.Enabled — bool` |
| `compaction.reserve-tokens` | `config.yaml:CompactionConfig.ReserveTokens — int` |
| `compaction.keep-recent-tokens` | `config.yaml:CompactionConfig.KeepRecentTokens — int` |
| `compaction.branch-summary` | `config.yaml:CompactionConfig.BranchSummary — bool` |
| `compaction.reserve-tokens` | `config.yaml:CompactionConfig.ReserveTokens — int` (pi-алиас `reserve-tokens`) |
| `compaction.keep-recent-tokens` | `config.yaml:CompactionConfig.KeepRecentTokens — int` (pi-алиас `keep-recent-tokens`) |
| `compaction.branch-summary` | `config.yaml:CompactionConfig.BranchSummary — bool` (pi-алиас `branch-summary`) |
| `tools.default-tools` | `config.yaml:ToolsConfig.DefaultTools — []string` |
| `tools.allow` | `config.yaml:ToolsConfig.Allow — []string` |
| `tools.deny` | `config.yaml:ToolsConfig.Deny — []string` |
| `tools.expand-home` | `config.yaml:ToolsConfig.ExpandHome — bool` |
| `sessions.dir` | `config.yaml:SessionsConfig.Dir — string` |
| `sessions.compaction.enabled` | `config.yaml:SessionsCompactionConfig.Enabled — *bool` |
| `sessions.compaction.reserve-tokens` | `config.yaml:SessionsCompactionConfig.ReserveTokens — *int` |
| `sessions.compaction.keep-recent-tokens` | `config.yaml:SessionsCompactionConfig.KeepRecentTokens — *int` |
| `sessions.branch-summary.enabled` | `config.yaml:BranchSummaryConfig.Enabled — *bool` |
| `sessions.branch-summary.reserve-tokens` | `config.yaml:BranchSummaryConfig.ReserveTokens — int` |
| `sessions.branch-summary.keep-recent-tokens` | `config.yaml:BranchSummaryConfig.KeepRecentTokens — int` |
| `sessions.branch-summary.skip-prompt` | `config.yaml:BranchSummaryConfig.SkipPrompt — bool` |
| `branch-summary.enabled` | `config.yaml:BranchSummaryConfig.Enabled — *bool` |
| `branch-summary.reserve-tokens` | `config.yaml:BranchSummaryConfig.ReserveTokens — int` |
| `branch-summary.keep-recent-tokens` | `config.yaml:BranchSummaryConfig.KeepRecentTokens — int` |
| `branch-summary.skip-prompt` | `config.yaml:BranchSummaryConfig.SkipPrompt — bool` |
| `extensions.dir` | `config.yaml:ExtensionsConfig.Dir — string` |
| `extensions.paths` | `config.yaml:ExtensionsConfig.Paths — []string` |
| `extensions.sources` | `config.yaml:ExtensionsConfig.Sources — []string` |
| `extensions.catalogs` | `config.yaml:ExtensionsConfig.Catalogs — []string` |
| `extensions.enabled` | `config.yaml:ExtensionsConfig.Enabled — []string` |
| `extensions.disabled` | `config.yaml:ExtensionsConfig.Disabled — []string` |
| `extensions.default-permissions` | `config.yaml:ExtensionsConfig.DefaultPermissions — []string` |
| `paths.session-dir` | `config.yaml:PathsConfig.SessionDir — string` |
| `paths.extension-dir` | `config.yaml:PathsConfig.ExtensionDir — string` |
| `paths.agent-dir` | `config.yaml:PathsConfig.AgentDir — string` |
| `retry.enabled` | `config.yaml:RetryConfig.Enabled — bool` |
| `retry.max-retries` | `config.yaml:RetryConfig.MaxRetries — int` |
| `retry.base-delay-ms` | `config.yaml:RetryConfig.BaseDelayMs — int` |
| `retry.max-delay-ms` | `config.yaml:RetryConfig.MaxDelayMs — int` |
| `retry.max-agent-delay-ms` | `config.yaml:RetryConfig.MaxAgentDelayMs — int` |
| `retry.provider.timeout-ms` | `config.yaml:RetryProviderConfig.TimeoutMs — int` |
| `retry.provider.max-retries` | `config.yaml:RetryProviderConfig.MaxRetries — int` |
| `retry.provider.max-retry-delay-ms` | `config.yaml:RetryProviderConfig.MaxRetryDelayMs — int` |
| `timeout.request-ms` | `config.yaml:TimeoutConfig.RequestMs — int` |
| `timeout.connect-ms` | `config.yaml:TimeoutConfig.ConnectMs — int` |
| `timeout.idle-ms` | `config.yaml:TimeoutConfig.IdleMs — int` |
| `images.auto-resize` | `config.yaml:ImagesConfig.AutoResize — bool` |
| `images.block-images` | `config.yaml:ImagesConfig.BlockImages — bool` |
| `markdown.code-block-indent` | `config.yaml:MarkdownConfig.CodeBlockIndent — string` |
| `markdown.mermaid` | `config.yaml:MarkdownConfig.Mermaid — string` |
| `terminal.show-images` | `config.yaml:TerminalConfig.ShowImages — bool` |
| `terminal.image-width-cells` | `config.yaml:TerminalConfig.ImageWidthCells — int` |
| `terminal.clear-on-shrink` | `config.yaml:TerminalConfig.ClearOnShrink — bool` |
| `terminal.show-terminal-progress` | `config.yaml:TerminalConfig.ShowTerminalProgress — bool` |
| `terminal.hyperlinks` | `config.yaml:TerminalConfig.Hyperlinks — string` |
| `terminal.images` | `config.yaml:TerminalConfig.Images — string` |
| `terminal.true-color` | `config.yaml:TerminalConfig.TrueColor — string` |
| `limits.bash-timeout-ms` | `config.yaml:LimitsConfig.BashTimeoutMS — int` |
| `limits.bash-max-output-bytes` | `config.yaml:LimitsConfig.BashMaxOutputBytes — int` |
| `limits.read-max-bytes` | `config.yaml:LimitsConfig.ReadMaxBytes — int`; бюджет содержимого результата `read` после выбора диапазона; предел чтения для проверки всего файла — максимум из 16 МиБ и действующего бюджета (`REQ-TOOL-007`) |
| `limits.search-max-lines` | `config.yaml:LimitsConfig.SearchMaxLines — int`; для `grep` — общий предел совпадающих строк на вызов; поиск N+1 не расширяет предел обхода в 5000 элементов (`REQ-TOOL-006`) |
| `limits.llm-timeout-seconds` | `config.yaml:LimitsConfig.LLMTimeoutSeconds — int` |
| `limits.extension-timeout-seconds` | `config.yaml:LimitsConfig.ExtensionTimeoutSeconds — int` |
| `limits.session-max-tokens` | `config.yaml:LimitsConfig.SessionMaxTokens — int` |
| `limits.session-max-cost` | `config.yaml:LimitsConfig.SessionMaxCost — float64` |
| `limits.session-max-duration-seconds` | `config.yaml:LimitsConfig.SessionMaxDurationSeconds — int` |
| `limits.parallel-subagents` | `config.yaml:LimitsConfig.ParallelSubagents — int` |
| `limits.bash-memory-mb` | `config.yaml:LimitsConfig.BashMemoryMB — int` |
| `limits.bash-process-max` | `config.yaml:LimitsConfig.BashProcessMax — int` |
| `limits.bash-file-size-mb` | `config.yaml:LimitsConfig.BashFileSizeMB — int` |
| `packages[].source` | `config.yaml:PackageConfig.Source — string` |
| `packages[].autoload` | `config.yaml:PackageConfig.Autoload — *bool` |
| `packages[].extensions` | `config.yaml:PackageConfig.Extensions — []string` |
| `packages[].skills` | `config.yaml:PackageConfig.Skills — []string` |
| `packages[].prompts` | `config.yaml:PackageConfig.Prompts — []string` |
| `packages[].themes` | `config.yaml:PackageConfig.Themes — []string` |

#### 5.1.2. `models.yaml` (`internal/config.ModelsFile`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `default-model` | `models.yaml:ModelsFile.DefaultModel — string` |
| `default-ref` | `models.yaml:ModelsFile.DefaultRef — string` |
| `last-model` | `models.yaml:ModelsFile.LastModel — string` |
| `providers` | `models.yaml:ModelsFile.Providers — map[string]Provider` |
| `providers.<name>.api` | `models.yaml:Provider.API — string` |
| `providers.<name>.base-url` | `models.yaml:Provider.BaseURL — string` |
| `providers.<name>.auth-ref` | `models.yaml:Provider.AuthRef — string` |
| `providers.<name>.api-key-env` | `models.yaml:Provider.APIKeyEnv — string` |
| `providers.<name>.proxy` | `models.yaml:Provider.Proxy — string` (секрет) |
| `providers.<name>.headers` | `models.yaml:Provider.Headers — map[string]string` |
| `providers.<name>.models` | `models.yaml:Provider.Models — map[string]Model` |
| `providers.<name>.models.<id>.name` | `models.yaml:Model.Name — string` |
| `providers.<name>.models.<id>.api` | `models.yaml:Model.API — string` |
| `providers.<name>.models.<id>.base-url` | `models.yaml:Model.BaseURL — string` |
| `providers.<name>.models.<id>.auth-ref` | `models.yaml:Model.AuthRef — string` |
| `providers.<name>.models.<id>.api-key-env` | `models.yaml:Model.APIKeyEnv — string` |
| `providers.<name>.models.<id>.proxy` | `models.yaml:Model.Proxy — string` (секрет) |
| `providers.<name>.models.<id>.headers` | `models.yaml:Model.Headers — map[string]string` |
| `providers.<name>.models.<id>.context-window` | `models.yaml:Model.ContextWindow — int` |
| `providers.<name>.models.<id>.max-tokens` | `models.yaml:Model.MaxTokens — int` |
| `providers.<name>.models.<id>.input` | `models.yaml:Model.Input — []string` |
| `providers.<name>.models.<id>.output` | `models.yaml:Model.Output — []string` |
| `providers.<name>.models.<id>.thinking` | `models.yaml:Model.Thinking — bool` |
| `providers.<name>.models.<id>.tools` | `models.yaml:Model.Tools — bool` |
| `providers.<name>.models.<id>.compat` | `models.yaml:Model.Compat — map[string]string` |
| `providers.<name>.models.<id>.input-cost` | `models.yaml:Model.InputCost — float64` |
| `providers.<name>.models.<id>.output-cost` | `models.yaml:Model.OutputCost — float64` |
| `providers.<name>.models.<id>.cache-read-cost` | `models.yaml:Model.CacheReadCost — float64` |
| `providers.<name>.models.<id>.cache-write-cost` | `models.yaml:Model.CacheWriteCost — float64` |
| `providers.<name>.models.<id>.currency` | `models.yaml:Model.Currency — string` |
| `providers.<name>.models.<id>.power-watts` | `models.yaml:Model.PowerWatts — float64` |
| `providers.<name>.models.<id>.energy-price-kwh` | `models.yaml:Model.EnergyPriceKWh — float64` |
| `providers.<name>.models.<id>.energy-j-per-token` | `models.yaml:Model.EnergyJPerToken — float64` |

#### 5.1.3. `keybindings.yaml` (`internal/config.Keybindings`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `<action>` | `keybindings.yaml:Keybindings.Bindings[<action>] — []string` (YAML: strict string или список; пустой список отключает действие) |
| `keys list` | операция чтения `Keybindings.Bindings` |
| `keys reset` | операция сброса к DefaultKeybindings |

#### 5.1.4. `mcp.yaml` (`pkg/mcp.Config`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `servers` | `mcp.yaml:Config.Servers — map[string]Server` |
| `servers.<name>.command` | `mcp.yaml:Server.Command — string` |
| `servers.<name>.args` | `mcp.yaml:Server.Args — []string` |
| `servers.<name>.env` | `mcp.yaml:Server.Env — map[string]string` |
| `servers.<name>.cwd` | `mcp.yaml:Server.Cwd — string` |
| `servers.<name>.url` | `mcp.yaml:Server.URL — string` |
| `servers.<name>.headers` | `mcp.yaml:Server.Headers — map[string]string` |
| `servers.<name>.enabled` | `mcp.yaml:Server.Enabled — *bool` |
| `servers.<name>.exposure` | `mcp.yaml:Server.Exposure — string` |
| `servers.<name>.oauth` | `mcp.yaml:Server.OAuth — *OAuthConfig` |
| `servers.<name>.oauth.client-id` | `mcp.yaml:OAuthConfig.ClientID — string` |
| `servers.<name>.oauth.client-secret` | `mcp.yaml:OAuthConfig.ClientSecret — string` (секрет) |
| `servers.<name>.oauth.callback-port` | `mcp.yaml:OAuthConfig.CallbackPort — int` |
| `servers.<name>.oauth.auth-server-metadata-url` | `mcp.yaml:OAuthConfig.AuthServerMetadataURL — string` |
| `servers.<name>.oauth.scope` | `mcp.yaml:OAuthConfig.Scope — string` |

#### 5.1.5. `permissions.yaml` (`internal/perm.File`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `version` | `permissions.yaml:File.Version — int` |
| `user.rules` | `permissions.yaml:File.User.Rules — []Rule` |
| `projects.<workspace>.rules` | `permissions.yaml:File.Projects[<workspace>].Rules — []Rule` |
| `user.rules[<n>].id` / `projects.<workspace>.rules[<n>].id` | `permissions.yaml:Rule.ID — string` |
| `user.rules[<n>].tool` / `projects.<workspace>.rules[<n>].tool` | `permissions.yaml:Rule.Tool — string` |
| `user.rules[<n>].resource` / `projects.<workspace>.rules[<n>].resource` | `permissions.yaml:Rule.Resource — string` |
| `user.rules[<n>].effect` / `projects.<workspace>.rules[<n>].effect` | `permissions.yaml:Rule.Effect — perm.Effect` (`allow`, `ask`, `deny`) |
| `user.rules[<n>].scope` / `projects.<workspace>.rules[<n>].scope` | `permissions.yaml:Rule.Scope — perm.Scope` (`session`, `project`, `user`) |
| `user.rules[<n>].created` / `projects.<workspace>.rules[<n>].created` | `permissions.yaml:Rule.Created — string` (RFC3339) |
| `user.rules[<n>].source` / `projects.<workspace>.rules[<n>].source` | `permissions.yaml:Rule.Source — string` |

#### 5.1.6. `trust.yaml` (`pkg/trust.file`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `version` | `trust.yaml:file.Version — int` |
| `decisions` | `trust.yaml:file.Decisions — map[string]trust.Entry` |
| `decisions.<workspace>.path` | `trust.yaml:Entry.Path — string` |
| `decisions.<workspace>.decision` | `trust.yaml:Entry.Decision — trust.Decision` (`trusted`, `denied`) |
| `decisions.<workspace>.updated` | `trust.yaml:Entry.Updated — string` (RFC3339) |

#### 5.1.7. `auth.yaml` (`internal/config.authEntry`)

| Путь команды | file:Struct.attr — тип |
|---|---|
| `entries.<provider>.type` | `auth.yaml:authEntry.Type — string` (`api_key`, `oauth`) |
| `entries.<provider>.key` / `entries.<provider>.token` | `auth.yaml:authEntry.Key — string` (секрет: только статус/скрытый ввод) |

#### 5.1.8. `redaction.yaml` (`internal/config.redactionPolicyFile`)

| Путь команды / параметр | file:Struct.attr — тип |
|---|---|
| `projects.<workspace>.policy` | `redaction.yaml:redactionProjectPolicy.Policy — string` (`ask`, `mask`, `send`) |

Примечание: команда `redaction` также читает/пишет `config.yaml:RedactionConfig.*`
(§5.1.1) для пользовательской политики и `permissions`/`trust` — для
проектных ограничений; проектная политика хранится в `redaction.yaml`
по каноническому пути workspace.

## 6. Инварианты

- `W-INV-01` Глаголы `get`/`set` MUST NOT входить в грамматику команд
  файлов; канон — `<команда> <путь>` / `<команда> <путь> <значение>` /
  `<команда> unset <путь>`; форма с get/set — ошибка код 2 с подсказкой.
- `W-INV-02` Деревья `W-TREE-CLI`/`W-TREE-TUI` — эталон. Расхождение кода,
  справки, `man`, руководств RU/EN, автодополнения или golden `/help` с
  деревом — дефект (red flag).
- `W-INV-03` Каждая команда/операция/подглагол, упомянутые в справке,
  руководстве, `man` или автодополнении, MUST присутствовать в дереве; и
  наоборот — дерево не содержит форм, отсутствующих в коде.
- `W-INV-04` Legacy-формы (`/config <branch>`, `<branch>:<path>`,
  `get`/`set`, удалённые команды) отклоняются код 2 с подсказкой канона
  без исполнения.
- `W-INV-05` Записи `W-BIND` (§5.1) MUST совпадать с Go-структурами
  (`file:Struct.attr — тип`): имя поля, Go-тип и yaml/json-тег ключа
  (для pi-алиасов — после нормализации алиасов); лист дерева без
  записи в `W-BIND` или запись с несуществующим полем/типом — дефект.
- `W-INV-06` Каждый лист `W-BIND` (§5.1) достижим в CLI и TUI
  командами своего файла (чтение/запись/сброс или эквивалентная операция)
  и не имеет тупиковых подсказок; исключения — только whitelist
  `W-REQ-14`; проектные аналоги — `W-REQ-15`; проверка — гейт перебора
  листьев (`INV-CFG-002`, PLAN-0090).

## 7. Проверка и контроль дрейфа

- `make commands-check` (`scripts/commands-check.sh`) — имена TUI-команд
  и отсутствие удалённых имён в SPEC-V/manual/man/golden.
- `make config-matrix-check` — структура матрицы автоматизации
  (`doc/ai/qa/CONFIG-TEST-MATRIX.tsv`).
- `make command-map-check` (`internal/cmd/command_map_test.go`,
  `internal/tui/command_map_test.go`) — гейт дрейфа по этому приложению
  (введён по BUG-0067): сверка §3/§4 с
  `builtinApplets()`/`fileCommandSpecs` (`internal/cmd`) и
  `command_registry.go` (`internal/tui`) — любое расхождение = FAIL;
  сверка множеств операций CLI ↔ дерево ↔ TUI (`W-REQ-13`, `W-INV-03`):
  операции `config.BuildMenuTree()` совпадают с `fileCommandSpecs`/
  `configHostOps`, документированы в `W-TREE-CLI`/`W-TREE-TUI` и
  маршрутизируются CLI и TUI без отказа «unknown operation» (устаревшая
  форма в дереве или операции без маршрута — FAIL);
  тест-перебор, что формы `get`/`set` для всех 8 команд файлов дают код 2,
  а глаголы `set`/`show`/`get` после `redaction policy` — код 2 с
  подсказкой канона; сверка
  §5.1 `W-BIND` с Go-структурами (`go/ast`: имя поля и тип, включая
  динамические ключи `[<...>]` как тип значения map); запрет форм с
  глаголами `get`/`set`/`show` у `redaction policy` в справке, реестре
  TUI, руководствах
  RU/EN, man и SPEC-D/V/W — любое расхождение = FAIL.
- Проверка вручную: `we --help`, `we <cmd> --help`, `/help`,
  `doc/man/we*.1`, `doc/manual/manual.{ru,en}.md` — сверка с §3/§4.

## 8. Ссылки

- `doc/ai/adr/0034-top-level-config-file-commands.md` (§2.4, §2.4b);
- `D-122` (уточнение грамматики), `D-99` (legacy);
- `doc/SPEC/SPEC-D-interfaces.md` §2.1–§2.4c;
- `doc/SPEC/SPEC-V-tui-commands.md` (реестр TUI-команд, `REQ-TUI-022`);
- `doc/ai/bugs/0067.command-grammar-set-verb-regression.md`.
