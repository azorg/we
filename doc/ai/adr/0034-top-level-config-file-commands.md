# ADR-0034: Команды верхнего уровня по файлам конфигурации вместо единого дерева `config`

| Поле | Значение |
|---|---|
| Номер | ADR-0034 |
| Файл | `doc/ai/adr/0034-top-level-config-file-commands.md` |
| Дата | 2026-12-26 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО 2026-12-26 (утверждение Автора: «оформляй ADR»; «Можно новый вместо старого. Старый не действует, можно заменить») |
| Решение | `D-122` |
| Область | `internal/config`, `internal/cmd`, `internal/tui`, SPEC (`REQ-CFG-019` и др.), документация, тесты |
| Заменяет | ADR-0022 §3 (единый ствол дерева `config`) и ADR-0028 в части общего ствола `/config`/`we config`; ADR-0022 в остальной части (правила дерева, `pkg/menu`, канонический путь «файл:leaf») действует |
| Основание | указания Автора 2026-12-26: «/config - это параметры config.yaml, /models - редактирование models.yaml, /perm - permissions.yaml, /redact - redaction.yaml, /trust - trust.yaml, /auth - auth.yaml, /mcp - mcp.yaml и т.д. Т.е. ствол у нас не /config, а каждая команда»; «для настройки горячих клавиш - /keys»; «legacy пока не поддерживаем» |

## 1. Контекст

1.1. ADR-0022 ввёл единое дерево `config` (`we config`/`/config`) с
ветками по файлам состояния (`config`, `models`, `keys`, `mcp`,
`permissions`, `trust`, `auth`); ADR-0028 убрал дублирование токена
`config`, но общий ствол `/config`/`we config` остался.

1.2. Автор требует упростить дальше: каждая команда — отдельный ствол и
соответствует одному файлу конфигурации (`/models calibrate` вместо
`/config models calibrate`). Команда = файл = схема — короче и
однозначнее.

1.3. Legacy не поддерживается (`D-99`): старые формы удаляются без
исполнения с подсказкой канонической команды; алиасы не вводятся.

## 2. Решение

2.1. Восемь команд верхнего уровня (TUI `/...` и CLI `we ...`), по одной
на файл состояния, канонические имена файлов:

| Команда | Файл |
|---|---|
| `we config` / `/config` | `config.yaml` |
| `we models` / `/models` | `models.yaml` |
| `we permissions` / `/permissions` | `permissions.yaml` |
| `we redaction` / `/redaction` | `redaction.yaml` |
| `we trust` / `/trust` | `trust.yaml` |
| `we auth` / `/auth` | `auth.yaml` |
| `we mcp` / `/mcp` | `mcp.yaml` |
| `we keys` / `/keys` | `keybindings.yaml` |

Имена — полные канонические (`/permissions`, `/redaction`); усечения
(`/perm`, `/redact`, `/model`) не вводятся. (`/models` — множественное
число, как в запросе Автора.)

2.2. Корень команды (`we <команда>` / `/<команда>` на TTY) открывает
дерево соответствующего файла на общем движке `pkg/menu` (TAB/Shift+Tab,
Enter, Esc, фильтрация, `(i/N)`, скрытые секретные листья, go doc
подсказки).

2.3. Операции веток переезжают целиком в команды:
- `config`: `show|validate|reload|redaction status|preview` — где
  `redaction status|preview` остаются операциями команды `redaction`
  (`we redaction status|preview`), а в `config` не дублируются;
- `models`: `list|add|edit|remove|provider|model|energy|calibrate`;
- `keys`: `list|reset|--defaults|<action> <keys|default|disable>`;
- `mcp`: `list|add|remove|enable|disable|expose|probe|call|login|logout`;
- `permissions`: `list|allow|deny|revoke|reset|read-all|all|mode`;
- `trust`: `status|allow|deny|reset|list`;
- `auth`: `status|set|login|logout|check|print-api-key|print-bearer-token`;
- `redaction`: `status|preview`.
Файловые операции хоста (`init`, `path`, `migrate`, `edit`, `reset`)
остаются на команде `config` (CLI-only), как и раньше.

2.4. Адресация листьев: `get|set|unset <путь> [<значение>]` — путь даётся
без префикса команды, внутри своего файла (`we models get
default-model`, `we config get theme`, `/config set theme`). Токен
команды в пути не повторяется (продолжение идеи ADR-0028). Каноническое
соответствие «файл → лист схемы» сохраняется на уровне SPEC/документации
(`models.yaml:default-model` и т.п.).

2.5. Старые формы (`/config models ...`, `/config keys ...`,
`we config models ...`, `we config get config:<путь>`,
`/config config ...` и т.п.) завершаются ошибкой с подсказкой
канонической команды (CLI — код 2), без исполнения. Legacy не
поддерживается, алиасы не вводятся.

2.6. Файлы YAML/JSON и их схемы не меняются. `pkg/menu` — общий движок
без изменений; логическое представление — восемь отдельных деревьев
вместо одного с ветками.

## 3. Последствия

3.1. Положительные: короткий ввод, «команда = файл», один уровень вместо
двух, прямое соответствие команд, файлов и схем для пользователя и
документации.

3.2. Отрицательные/риски: массовая замена форм в SPEC/руководствах/man/
FAQ/тестах/tmux-сценариях; `TRACE.tsv`/индексы пересобираются; ранее
записанные команды требуют замены (подсказка выдаётся).

3.3. Архитектурные представления: `internal/config` — реестр команд и
деревьев по файлам (вместо единого дерева с ветками); `internal/cmd`/
`internal/tui` — по одной точке входа на команду; `pkg/menu` — без
изменений; данные (файлы, схемы) — без изменений; развёртывание — без
изменений.

## 4. Пересмотр

Пересмотр — при появлении нового файла состояния или изменении состава
операций; изменение — новым ADR.

## 5. Ссылки

ADR-0022 (частично заменён), ADR-0028 (частично заменён), `D-99`,
`D-112`, `D-122`, `REQ-CFG-019`, `REQ-TUI-005/015/028`,
`AC-CFG-05/08/10`, `SPEC-D` §2.4b/§2.4c, `SPEC-V`, `SPEC-T`, план
`0085`, протоколы `doc/ai/qa/0020.config-tree.md`, `0028.config-branch-implicit.md`.
