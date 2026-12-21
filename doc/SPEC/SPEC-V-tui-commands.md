# СПЕЦИФИКАЦИЯ: ПРИЛОЖЕНИЕ V — РЕЕСТР КОМАНД TUI

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-V-tui-commands.md` |
| Проект | We Extend (`we`), `github.com/azorg/we` |
| Версия | 0.0.1 |
| Дата | 2026-12-21 |
| Статус | DRAFT |
| Задача | `WE-0061`, `REQ-TUI-022`, план 0058; единое дерево `config` — ADR-0022 |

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
| Models/settings | `/model`, `/thinking`, `/scoped-models`, `/config` | активная модель сессии (выбор через `pkg/menu`, без сохранения `models:default-model`), thinking, область моделей, единое дерево конфигурации/состояния (`/config [get|set|unset <branch:path> [<value>]|show [branch|path]|validate|reload|redaction status|preview [text]|<branch> [<operation> [args...]]]`): неявная ветка `config` (`config.yaml`, корень `/config`) и ветки по имени `models`, `keys`, `mcp`, `permissions`, `trust`, `auth` |
| Privacy | `/preview-request` | предпросмотр маскированного запроса провайдеру без отправки |
| Web | `/web` | встроенные `web_search`/`web_fetch`: `/web on` включает, `/web off` выключает в текущей сессии (по умолчанию при старте выключено; `REQ-TOOL-004`) |
| Sessions | `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`, `/export`, `/import` | жизненный цикл сессии, выбор/импорт/экспорт |
| Context | `/compact`, `/tree`, `/reload`, `/copy`, `/changelog` | контекст, история, перезагрузка, копирование, версия |
| General | `/help`, `/debug`, `/search`, `/ls`, `/pwd`, `/quit`, `/exit` | справка, отладочная диагностика, поиск, просмотр каталога/рабочей папки, выход |
| Custom | `/skill:<name>`, `/<prompt-template>` | динамические команды скилов и шаблонов промптов |

Права, режим прав, доверие, MCP, credential, ключи клавиш, redaction и
темы не имеют отдельных slash-команд: они доступны только как листья и
операции веток единого дерева `/config` (и эквивалентно через CLI
`we config`). Approval/trust prompt при старте/действии сохраняется и не
является slash-командой.

## 3. Справка и автодополнение

- `/help` — список всех команд по группам и клавиши редактора.
- `/help <command>` и `/<command> -h|--help` — usage, описание,
  аргументы и примеры без выполнения действия.
- Живое автодополнение `/` показывает все команды с описанием; аргументы
  и подкоманды (`/model`, `/thinking`, `/config`, `/resume`, `/export`,
  `/import`, `/tree`, `/help`, `/web` и др.) подсказываются по мере ввода.
- Для `/config` подсказываются действия (`get`, `set`, `unset`, `show`,
  `validate`, `reload`), операции неявной ветки `config` (`redaction`
  `status|preview`), ветки (`models`, `keys`, `mcp`,
  `permissions`, `trust`, `auth`; ветка `config` неявная и токеном не
  вводится), канонические пути
  `<branch>:<path>` (например, `config:theme`, `config:ui.lang`,
  `config:permission-mode`, `config:redaction.*`, `config:limits.*`,
  `config:http-proxy`, `models:default-model`,
  `models:providers.<name>.models.<id>.context-window`,
  `keys:<action>`, `mcp:servers.<name>.*`,
  `permissions:user.rules[].effect`,
  `trust:decisions.<workspace>.decision`, `auth:entries.<provider>.type`)
  и допустимые значения/операции из каталога схемы; токен пути допускает
  необязательный ведущий `/`.
- Полный `TAB` на любом уровне дерева `/config`: `TAB`/`Shift+Tab`
  циклически перебирают детей/кандидатов и показывают `(i/N)` без
  автопробела и закрытия меню после первого кандидата; ввод символов
  фильтрует/сбрасывает цикл; `Enter` — спуститься в ветку/секцию, открыть
  лист/редактор или применить; `Esc` — вернуться на уровень вверх/отменить
  без записи. В строке команды `TAB` работает по сегментам пути и
  значения (например, `/config set config:theme <TAB>` циклит темы,
  `/config models <TAB>` — операции/провайдеры/модели); полный путь можно
  набрать или собрать `TAB`-ом (`REQ-TUI-005`, `REQ-TUI-028`, `SPEC-T`
  §5.3b).
- `/config models` — единый вход ветки `models`: интерактивный мастер/CRUD
  провайдеров и моделей, credential/default, энергия и калибровка;
  `/config keys` — список, правка, `--defaults` и захват комбинаций
  (`keybindings.yaml` создаётся при первом вызове); `/config auth` —
  статус/set/login/logout/check со скрытым вводом секрета (печать
  credential — только явными операциями `print-api-key`/
  `print-bearer-token`); `/config` не показывает секретные листья в
  общем get/show.
- `/model` использует общий `pkg/menu` в режиме выбора активной модели
  сессии: список моделей с поиском/маркером текущей, `TAB`/`Enter`/`Esc`;
  переключает только активную модель сессии и runtime `last-model`, не
  сохраняет `models:default-model` (значение по умолчанию меняется через
  `/config set models:default-model <ref>` или ветку `/config models`);
  сохранение через `Ctrl+S`/действие `app.model.save` удалено.
- Для `/web` подсказываются аргументы `on` и `off`; `/web on` включает
  встроенные `web_search`/`web_fetch` в текущей сессии, `/web off`
  выключает их (по умолчанию при старте/новой сессии выключены;
  `REQ-TOOL-004`, `AC-TOOL-001`).
- `/ls [ls-аргументы...]` и `/pwd` — локальные read-only команды
  просмотра рабочего каталога сессии без обращения к LLM и approval
  (`REQ-TUI-033`): `/pwd` выводит абсолютный путь cwd (без аргументов),
  `/ls` принимает те же аргументы, что и `ls` (флаги и пути: `-l`, `-h`,
  `-a`, `-1`, `-R`, `--` и др.; argv без shell передаётся системной `ls`
  из `PATH` с cwd сессии, ведущий `~/` в путях раскрывается; при
  отсутствии `ls` — встроенный fallback `-l`, `-h`, `-a`, `-A`, `-1`,
  `-F`, `-R`, `-t`, `-r`, `-S`, `-d`); `-h`/`--help` у `/ls` передаются
  `ls`, а справка `we` — `/help /ls`; вывод — служебный блок транскрипта
  (`REQ-TUI-023`, ≤200 строк + `... +N more`, ошибка `error: ls: ...`).
  Для `/ls` подсказываются типовые флаги `ls` и пути (`TAB`-дополнение от
  рабочей папки, `~/`), для `/pwd` аргументов нет; обе команды в реестре,
  `/help`, руководстве RU/EN, man RU/EN и golden `/help`.
- Неизвестная команда выдаёт понятную ошибку с ближайшими командами; для
  прежнего настроечного имени — подсказку канонической ветки/пути
  `/config` без выполнения действия.
- Динамические команды `/skill:<name>` (при `enable-skill-commands: true`)
  и шаблоны промптов входят в тот же реестр; при конфликте имён
  приоритет у встроенной команды.

## 4. Проверка

`make commands-check` сверяет перечень команд реестра с этим приложением,
руководством RU/EN (`doc/manual/guide.ru.md`, `guide.en.md`), man-страницами
RU/EN (`doc/man/we.1`, `doc/man/we.ru.1`) и golden `/help`
(`internal/tui/testdata/golden/help-80x24.txt`). Тесты реестра —
`internal/tui/command_registry_test.go`; tmux — `UI-022`.
