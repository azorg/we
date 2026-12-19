# SPEC-T — TUI We Extend: нескромное повторение TUI pi 1.10.0

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-T-tui-pi-parity.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT (цель этапа 2: первая TUI-реализация) |
| Основание | `D-15`, `D-16`; `IDEA.md` I-11; docs pi 1.10.0 (`docs/usage.md`, `slash-commands.md`, `keybindings.md`, `settings.md`, `tui.md`, `sessions.md`) |

## 1. Цель и правило «нескромного повторения»

1.1. TUI `we` 0.0.1 MUST воспроизводить TUI `pi` 1.10.0 настолько
нескромно, насколько это возможно: та же логика экрана (заголовок —
транскрипт — редактор — футер), те же slash-команды, те же клавиатурные
действия и их значения по умолчанию, те же потоки (очередь сообщений,
`@`-файлы, `!`/`!!`, выбор модели/thinking, сессии/дерево/форк,
настройки, `/reload`, `/hotkeys`), тот же визуальный язык и плотность
информации. Пользователь pi MUST не переучиваться (кроме имени `we` и
путей конфигурации).

1.2. Разрешённые отличия: бренд/имя (`we`, версия), пути конфигурации
(`~/.we/`, `.we/`), отсутствие/отложенность pi-специфичных внешних
сервисов (`/share`, `/bug` — `OPEN`), добавление we-мастера провайдеров и
we-команд расширений без изменения pi-поведения. Любое иное отличие —
дефект паритета (фиксируется в матрице, `SPEC-C` §5).

1.3. Спецификация TUI — часть нормативного SPEC; при расхождении с
остальным SPEC действует явное решение (`D-*`), а TUI-паритет
проверяется матрицей и PTY-тестами (`AC-TUI-01`).

## 2. Экран и композиция

2.1. Обязательные зоны (fullscreen и regular):
- **Заголовок/стартовый блок** (startup header): версия/подсказки клавиш,
  загруженные инструкции/ресурсы (расширения/скилы/шаблоны/темы),
  модель/scope, предупреждения доверия; `quietStartup` скрывает/сокращает
  его как в pi.
- **Транскрипт**: поток сообщений пользователя/ассистента, thinking-блоки
  (сворачиваемые), tool calls/результаты (сворачиваемые, с подсветкой),
  ошибки/статусы, markdown/код/диффы; автоскролл к низу, прокрутка,
  поиск по транскрипту, переходы между prompt'ами; в fullscreen —
  внутренний скролл, в regular — нативный scrollback терминала.
- **Редактор**: многострочный ввод, рамка/индикатор thinking, история
  (`Up/Down`), автодополнение `/` (команды) и `@` (файлы), `Tab`,
  вставка/копирование/выделение, внешний редактор `Ctrl+G`, `Shift+Enter`
  (новая строка), `Enter` (отправить), `Esc` (прервать/закрыть оверлей),
  `Ctrl+C` (очистить/выйти), `Ctrl+D` (выход при пустом редакторе).
- **Футер/статус**: текущая папка, сессия, модель (и scope/thinking),
  использование контекста, накопленные токены/стоимость, индикаторы
  очереди/работы; обновляется во время стриминга.
- **Оверлеи/экраны**: `/settings`, выбор модели (`Ctrl+L`/`/model`),
  `/scoped-models`, `/thinking`, `/resume`, `/tree`, `/name`, `/mcp`,
  `/login`/`/logout`, `/trust`, `/hotkeys`, `/help` (справка),
  `/changelog`, `/debug`, `/export`, `/copy`, `/compact`, `/import`,
  подтверждения/диалоги прав, форма мастера провайдеров `we`.

2.2. Режимы: `fullscreen` (по умолчанию; альтернативный экран, редактор и
футер закреплены) и `regular` (`--tui-mode regular`/настройка). При
отсутствии TTY/TUI-возможностей — понятный degraded-режим (ошибка/текст),
без падения и без мусора в stdout (`SPEC-E`).

2.3. Визуальный язык: чистый терминальный UI в духе pi — читаемая
типографика, различимые состояния (streaming/tool/error/thinking),
аккуратные отступы/рамки, темы (встроенные + пользовательские), цвета
256/truecolor с fallback, отсутствие визуального шума; RU/EN i18n.

2.4. Доступность: полное управление с клавиатуры, настраиваемые клавиши,
`/hotkeys`; контрастность/отсутствие цветовой зависимости для смысла;
работа в узком терминале (80x24) и resize; экранные дикторы — по мере
возможности (`OPEN-07`); мышь/колесо — опционально.

## 3. Клавиатурные действия (pi-совместимые)

3.1. Редактор/ввод (`tui.*`):
- перемещение: стрелки, `Ctrl+B/F` (символ), `Alt+Left/Right`,
  `Ctrl+Left/Right`, `Alt+B/F` (слово), `Home`/`Ctrl+A`,
  `End`/`Ctrl+E`, `Ctrl+]/Ctrl+Alt+]` (jump), `PageUp/Down`,
  `Ctrl+PageUp/Down`.
- редактирование: `Backspace`, `Delete`/`Ctrl+D`, `Ctrl+W`/`Alt+Backspace`
  (слово назад), `Alt+D`/`Alt+Delete` (слово вперёд), `Ctrl+U`/`Ctrl+K`
  (до начала/конца), `Ctrl+Y`/`Alt+Y` (yank), `Ctrl+-`/`Ctrl+Z` (undo).
- ввод/выбор: `Shift+Enter`/`Ctrl+J` (новая строка), `Enter` (отправить),
  `Tab` (autocomplete), `Ctrl+C` (копировать/очистить/выйти), стрелки/
  `PageUp/Down`/`Enter`/`Esc` в списках.
- fullscreen-транскрипт: `PageUp/Down`, `Ctrl+Shift+Up/Down` (предыдущий/
  следующий prompt), `Ctrl+Shift+F` (поиск), `Enter`/`Ctrl+G` (следующее
  совпадение), `Shift+Enter`/`Ctrl+Shift+G` (предыдущее), `Esc` (закрыть
  поиск), `Ctrl+Home`/`Ctrl+End` (верх/низ).

3.2. Приложение (`app.*`):
- `Esc` — прервать/закрыть; `Ctrl+C` — очистить/выйти; `Ctrl+D` — выйти;
  `Ctrl+Z` — suspend (Unix; на Windows — без default); `Ctrl+G` —
  внешний редактор; `Ctrl+V`/`Alt+V` (paste image — по терминалу).
- сессии: `/new`, `/tree`, `/fork`, `/resume` (клавиши настраиваемые;
  `Ctrl+P` — path, `Ctrl+S` — sort, `Ctrl+N` — named filter,
  `Ctrl+R` — rename, `Ctrl+D` — delete/выбор).
- модели/thinking: `Ctrl+L` — выбор модели; `Ctrl+P` — следующая модель;
  `Ctrl+Shift+P` (`Alt+P` на Windows/WSL) — предыдущая; `Ctrl+S` —
  сохранить модель/scope; `Shift+Tab` — цикл thinking; `Ctrl+T` —
  свернуть/развернуть thinking; `Ctrl+S` — сохранить thinking.
- отображение/сообщения: `Ctrl+O` — свернуть/развернуть tool output;
  `Ctrl+X` — копировать сообщение/выделение/URL; `Alt+Enter`
  (`Ctrl+Q` Windows/WSL) — follow-up; `Alt+Up` (`Alt+Q`) — вернуть
  очередь в редактор.
- дерево: `Ctrl+Left`/`Alt+Left`, `Ctrl+Right`/`Alt+Right` — fold/unfold;
  `Shift+L` — метка; `Shift+T` — время меток; `Ctrl+D/T/U/L/A/O/
  Ctrl+O/Ctrl+Shift+O` — фильтры дерева (default/noTools/userOnly/
  labeledOnly/all/cycle).
- scoped-models: `Ctrl+A` — включить все; `Ctrl+X` — очистить;
  `Ctrl+P` — провайдер; `Alt+Up/Down` — порядок.
- Регистрация/переназначение: `keybindings.yaml` (JSON `keybindings.json`
  — второй вариант/импорт pi-совместимого формата; ID действий,
  модификаторы `ctrl/shift/alt/super`, `[]` — отключить), `/reload`,
  `/hotkeys`.

## 4. Slash-команды (pi-совместимый набор)

| Команда | Поведение (как pi) | Этап |
|---|---|---|
| `/settings` | открыть экран настроек (включая права/провайдеры) | MVP |
| `/model [provider/model]` | выбрать модель (селектор) | MVP |
| `/thinking [level]` | уровень thinking (`off..max`) | MVP |
| `/scoped-models` | настроить модели для цикла | MVP |
| `/login [provider]`, `/logout` | аутентификация провайдера | MVP |
| `/llama` | управление llama.cpp-роутером | OPEN/адаптация |
| `/new`, `/resume`, `/name [name]`, `/session` | сессии | MVP |
| `/tree`, `/fork`, `/clone` | дерево/ветвление | MVP |
| `/compact [instructions]`, `/import <path>` | сжатие/импорт | MVP |
| `/copy`, `/export [path]`, `/share`, `/bug` | экспорт/шаринг/баг | `/share`,`/bug` — OPEN |
| `/trust`, `/mcp`, `/reload`, `/hotkeys`, `/changelog`, `/quit` | среда | MVP (`/changelog` — MVP) |
| `/permissions [list|allow|deny|revoke|reset|mode]` | единый просмотр/корректировка прав (session/project/user), источник правил (ADR-0009/D-24) | MVP |
| `/mode [chat|ask|accept-edits|full-access]`, `/full-access` | смена режима прав; `full-access` — простой полный доступ | MVP |
| `/help` | справка по командам/клавишам | MVP |
| команды расширений/шаблонов, `/skill:<name>` | динамические | MVP (prompt/skill), далее MCP/Go/Lua/Python |

## 5. Потоки и поведение

5.1. Ввод: `Enter` во время работы — steering (ждёт завершения текущего
ответа/инструментов и направляет следующий); `Alt+Enter` — follow-up
после завершения задачи; `Alt+Up` — вернуть очередь в редактор; `Esc` —
прервать (очередь возвращается в редактор). `steeringMode`/
`followUpMode` — `one-at-a-time`/`all` (по умолчанию как pi).

5.2. Файлы/терминал: `@` — поиск/добавление файлов и изображений
(поддержка изображений — по терминалу), `Tab` — дополнение пути; `!cmd`
— выполнить команду и добавить вывод в контекст; `!!cmd` — выполнить без
добавления вывода; вывод лимитируется/сворачивается.

5.3. Сессии: автосохранение; `/new` — новая; `/resume` — выбор сессии
(Tab — все каталоги); `/tree` — навигация по сообщениям/ветвям (фильтры,
метки, timestamp); `/fork` — новая сессия от сообщения; `/clone` —
копия текущей; `/compact` — сжатие (настройки как pi); `/import` —
JSONL с сохранением ID/cwd; `/export` — HTML/JSONL; `/session` —
ID/файл/сообщения/токены/стоимость; `/name` — имя.

5.3a. Права/подтверждения: по умолчанию `chat`; при запросе действия
показывается точный вызов/риск и выбор «разово / до конца сессии / для
проекта / отказ»; `/permissions` — список активных правил с источником,
добавление/удаление/сброс; `/full-access` — one-step выдача любых
полномочий с предупреждением; факт режима виден в футере/статусе;
отзыв — тем же `/permissions`/`/mode`.

5.4. Модели/thinking: `/model`/`Ctrl+L` — селектор; `--model` с
`provider/model[:thinking]`; `/thinking`/`Shift+Tab` — уровни; scope
моделей; `Ctrl+S` сохраняет выбор в настройки; thinking-блоки
сворачиваются `Ctrl+T`, отображение — по настройке.

5.5. Доверие/ресурсы: при старте — проверка project trust (`/trust`,
`--approve`/`--no-approve`); загрузка AGENTS.md/CLAUDE.md (отключаемо
`--no-context-files`), расширений/скилов/шаблонов/тем/MCP; `/reload`
перезагружает ресурсы; `/mcp` — серверы/OAuth/exposure; `/debug` —
отладочный лог без секретов; `/hotkeys` — активные клавиши.

5.6. Мастер `we` (дополнение, не ломает pi-потоки): при первом запуске
без провайдера — экран/мастер выбора облачного или локального
провайдера (baseUrl/ключ без эха/модель/thinking/язык/тема) с записью
валидного YAML/JSON (`REQ-CFG-005`); доступен из `/settings`.

5.7. Стриминг/статусы: отображение текста/thinking/tool calls по мере
поступления; индикатор работы; понятные ошибки провайдера/инструмента/
прав; retry/timeout — по `SPEC-E/F`; без «зависшего» экрана.

## 6. Настройки TUI (pi-совместимый минимум)

`permissionMode` (`chat` по умолчанию), `defaultProvider`, `defaultModel`, `defaultThinkingLevel`,
`modelThinkingLevels`, `thinkingBudgets`, `enabledModels`,
`hideThinkingBlock`, `steeringMode`, `followUpMode`, `externalEditor`,
`doubleEscapeAction`, `treeFilterMode`, `defaultProjectTrust`,
`defaultTools`, `sessionDir`, `compaction.*`, `branchSummary.*`, `theme`,
`quietStartup`, `tuiMode`, `fullscreenExitOutput`, `fullscreenScrollbar`,
`fullscreenCopyOnSelect`, `fullscreenWheelScrollLines`, `editorPaddingX`,
`outputPad`, `autocompleteMaxVisible`, `showHardwareCursor`,
`terminal.showImages/imageWidthCells/...`, `images.*`, `retry.*`,
`httpProxy`, `httpIdleTimeoutMs`, `shellPath`, `shellCommandPrefix`,
`packages/extensions/skills/prompts/themes`, `enableSkillCommands`.
(Полный список/типы/умолчания — в SPEC-D §4 и `SPEC-B` §2; имена
сохраняем pi-совместимыми.)

## 7. Приёмка TUI-паритета

`AC-TUI-01` (MUST): матрица «команда/клавиша/экран/поток pi → we»
покрывает все пункты разделов 2–6; PTY-тесты подтверждают базовые
сценарии (старт/ввод/ответ/инструмент/прерывание/очередь/сессии/модели/
настройки/поиск/дерево/доверие/выход), снимки/видео/лог приложены; для
каждого отличия — запись в матрице с причиной (`D-*`/OPEN). Визуальная
проверка — по чек-листу и сравнению с pi; «похоже» без артефакта не
считается PASS. Протокол — `SPEC-Q`/`doc/ai/qa`.

## 8. Открытые вопросы TUI

- `OPEN-06`: `/share`/`/bug` (внешние сервисы) — брать/адаптировать или
  отложить; `/llama` — специфика pi/llama.cpp; `/debug` формат.
- `OPEN-07`: степень поддержки экранных дикторов/мыши/изображений на
  разных терминалах.
- `OPEN-08`: точный набор тем/цветов и шрифтовых акцентов (визуальное
  сравнение с pi на эталоне).
- `OPEN-09`: выбор pure-Go TUI-библиотеки для fullscreen-рендера
  (критерии — паритет pi, лицензия, без CGO, стабильность, PTY-тесты).
