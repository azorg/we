# СПЕЦИФИКАЦИЯ: ПРИЛОЖЕНИЕ V — РЕЕСТР КОМАНД TUI

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-V-tui-commands.md` |
| Проект | We Extend (`we`), `github.com/azorg/we` |
| Версия | 0.0.1 |
| Дата | 2026-12-20 |
| Статус | DRAFT |
| Задача | `WE-0061`, `REQ-TUI-022`, план 0058 |

## 1. Назначение

Приложение фиксирует полный перечень встроенных slash-команд TUI `we`
для синхронизации реестра исполнения (`internal/tui/command_registry.go`),
справки `/help`, автодополнения, руководства по эксплуатации RU/EN и
man-страниц RU/EN. Единственный источник истины для исполнения,
автодополнения и справки — реестр команд (`REQ-TUI-022`); расхождение
перечня ниже и реестра — дефект. Контроль — `make commands-check`.

## 2. Группы и команды

| Группа | Команды | Назначение |
|---|---|---|
| Models/settings | `/model`, `/thinking`, `/scoped-models`, `/setup`, `/lang`, `/wizard`, `/theme`, `/hotkeys`, `/energy` | выбор модели/thinking, область моделей, настройки по областям (`/setup [<area> [<param>] [<value>]]`), язык, мастер, тема, горячие клавиши, энергопараметры/калибровка |
| Permissions | `/perm`, `/mode`, `/full-access` | правила прав (включая директивы `read-all`/`all`), режим прав (алиасы `read-all`=`ask`, `all`=`full-access`), полный доступ |
| Privacy | `/redaction`, `/preview-request` | маскирование чувствительных данных, предпросмотр запроса без отправки |
| Sessions | `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`, `/export`, `/import` | жизненный цикл сессии, выбор/импорт/экспорт |
| Context | `/compact`, `/tree`, `/reload`, `/trust`, `/mcp`, `/login`, `/logout`, `/copy`, `/changelog` | контекст, доверие, MCP, вход, копирование, версия |
| General | `/help`, `/search`, `/debug`, `/quit`, `/exit` | справка, поиск, отладочная диагностика, выход |
| Custom | `/skill:<name>`, `/<prompt-template>` | динамические команды скилов и шаблонов промптов |

## 3. Справка и автодополнение

- `/help` — список всех команд по группам и клавиши редактора.
- `/help <command>` и `/<command> -h|--help` — usage, описание,
  аргументы и примеры без выполнения действия.
- Живое автодополнение `/` показывает все команды с описанием; аргументы
  и подкоманды (`/model`, `/thinking`, `/setup`, `/perm`, `/redaction`,
  `/theme`, `/mode`, `/trust`, `/mcp`, `/resume`, `/export`, `/import`,
  `/energy`, `/help`, `/login`, `/logout` и др.) подсказываются по мере ввода.
- Для `/setup` подсказываются области (`lang`, `mode`, `model`, `theme`,
  `keys`, `limits` и др.), параметры и допустимые значения; в поле
  ввода и в мастере области `TAB` циклически дополняет варианты, а
  подсказка показывает допустимые варианты и текущее значение по
  умолчанию (`/setup lang` — мастер области, `/setup lang ru` — прямой
  ввод, `/setup keys` — мастер всех горячих клавиш с просмотром
  текущих привязок и созданием `keybindings.yaml` при первом вызове,
  `/setup keys --defaults` — создать/перезаписать файл привязок
  умолчаниями без мастера; `REQ-TUI-005`, `SPEC-T` §5.3b).
- Для `/perm` и `/mode` подсказываются директивы `read-all` и
  `all` (наряду с инструментами, правилами и режимами); `/perm
  read-all`, `/perm all`, `/perm allow|deny|revoke read-all|all`
  работают как в CLI (`REQ-SEC-048`).
- Неизвестная команда выдаёт понятную ошибку с ближайшими командами.
- Динамические команды `/skill:<name>` (при `enable-skill-commands: true`)
  и шаблоны промптов входят в тот же реестр; при конфликте имён
  приоритет у встроенной команды.

## 4. Проверка

`make commands-check` сверяет перечень команд реестра с этим приложением,
руководством RU/EN (`doc/manual/guide.ru.md`, `guide.en.md`), man-страницами
RU/EN (`doc/man/we.1`, `doc/man/we.ru.1`) и golden `/help`
(`internal/tui/testdata/golden/help-80x24.txt`). Тесты реестра —
`internal/tui/command_registry_test.go`; tmux — `UI-022`.
