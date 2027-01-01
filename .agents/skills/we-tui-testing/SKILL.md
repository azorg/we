---
name: we-tui-testing
description: 'Тестирование TUI `we` в tmux 80x24 и сравнение с pi: корректность отображения, переносы, курсор, автодополнение, интерактивность и полоса прокрутки. Использовать при любой правке internal/tui, TUI-требований, перед заявлением «TUI готов» и при разборе UI-дефектов.'
---

# Тестирование TUI `we` (tmux + pi parity)

Нормативные требования: `doc/SPEC/SPEC-T-tui-pi-parity.md`,
`REQ-TUI-001..049`, `REQ-LLM-016`, `REQ-TEST-006/009`, `AC-TUI-01/02/03/04/05/06/07/08/09/10`, `SPEC-G` §2/§3.
Реестр проверок и дрейф-гейт: `doc/ai/qa/TUI-CHECKS.tsv`
(`UI-001..112`; новые чеки добавляются по мере реализации без
переиспользования ID). Гейт дрейфа диапазонов
`REQ-TUI`/`UI` — `make check` (`scripts/check-scaffold.sh`).

## Когда использовать

- любая правка `internal/tui/**` или TUI-строк/лейаута/автодополнения;
- проверка требований отображения/скроллбара/переноса/курсора;
- перед ответом «готово» по TUI-задаче;
- воспроизведение и закрытие дефектов TUI (`doc/ai/bugs/NNNN.*`).

## Порядок

1. **SPEC → чек → тест.** Убедись, что сценарий есть в `TUI-CHECKS.tsv`
   (ID `UI-NNN`) и в SPEC (`SPEC-T`/`SPEC-G`/`SPEC-Q`). Новый элемент
   поведения = новый ID чека (ID не переиспользуются и не удаляются).
2. **Дефект → новый чек + регресс.** Воспроизведи в tmux 80x24, заведи
   `doc/ai/bugs/NNNN.<тема>.md` (обязательны «Пакеты», «Происхождение»,
   «Воспроизведение», «Первопричина», «Исправление», «Регресс»,
   «Влияние и риск», «Остаток»), добавь/обнови чек `UI-NNN` и
   автоматическую проверку. Регресс должен падать ДО и проходить ПОСЛЕ.
3. **Прогон харнесса.** `make tui-tmux-check` (или
   `python3 scripts/tui-tmux-test.py --bin bin/we --compare-pi --out build/tui-tmux`).
   Скрипт использует изолированный tmux-сервер, фиксированный 80x24,
   ждёт состояние (поллинг, без `sleep`-эвристик), снимает plain/ANSI и
   координаты курсора `#{cursor_x} #{cursor_y}`.
4. **Сравнение с pi.** pi запускается в изолированном
   `HOME`/`PI_CODING_AGENT_DIR` (`PI_OFFLINE=1`, 80x24); при отсутствии
   `pi` — SKIP с причиной. Сверяй:
   геометрию (две линейки вокруг редактора, 2 строки футера, позиция
   курсора), живое автодополнение и Tab-принятие (с пробелом), мягкий
   перенос редактора, поведение PageUp/PageDown и полосу прокрутки
   (правый столбец `│`/`┃`). Отклонения допустимы только там, где их прямо описывает SPEC;
   `D-254` переносит подсказки вверх (`UI-102`).
5. **Артефакты.** `build/tui-tmux/report.json` + захваты `*.txt`/`*.ansi`;
   для этапа/релиза — протокол `doc/ai/qa/0001.tui-pi-parity.md` с ревизией,
   командами, результатами и остатками. PASS без артефакта запрещён.
6. **Запись.** `AGENT-LOG.md`, план/баг, при изменении требований —
   SPEC/решение (`D-*`), затем `make check`.

## Что проверять (минимум)

- **Отображение 80x24:** 24 строки, ровно две линейки `─` шириной 80,
  редактор без префикса `> `, 2 строки футера, цветной ASCII-арт баннер
  `WE` + `We Extend the commons`, версия `we ...` и краткая справка видны
  (`REQ-TUI-019`, `UI-019`), нет прокрутки экрана (в первой строке не
  теряется текст), нет строк шире терминала, нет обрезанных слов/полей
  (значения футера без подписей `dir:`/`model:`/`mode:`).
- **Стартовый ASCII-баннер (`REQ-TUI-019`):** блочный `WE` (зелёный `W`,
  красный `E`), строка `We Extend the commons` без звезды, версия `we
  <Version>+<GitHash>` (без build time) и краткая справка; при цветах — SGR
  71/160/230, при `NO_COLOR`/plain — без ESC; источник — пакет `version`
  (`version.Banner`), артефакты `icon/we-ascii.ans`/`.txt`; баннер не
  ломает 80x24/курсор/скроллбар (`UI-001`, `UI-019`, golden
  `startup-80x24`).
- **Секции ресурсов (`REQ-TUI-021`, `UI-021`):** после баннера выводятся
  `[Context]`, `[Extensions]`, `[Skill]` в этом порядке с
  областями/источниками или `none`, без секретов; затем версия и краткая
  справка; `quietStartup=true|header` скрывает секции вместе с заголовком.
- **Переносы:** слова переносятся по пробелам, длинные слова — только
  при необходимости; ANSI-aware; футер не рвёт значения/токены (`chat`, `↑12K`).
- **Курсор:** координаты tmux совпадают с визуальной позицией в
  редакторе; Ctrl+J создаёт новую строку; 100 символов на 80 колонках
  дают 2 визуальные строки, курсор на второй в конце текста; Home/End/
  стрелки двигают корректно.
- **Автодополнение:** живой список над редактором; высота списка не меняет строку курсора в fullscreen (`UI-102`);
  `/think` → `thinking`; `/th` показывает совпадения; Tab принимает
  выбранное (для команд с пробелом) и закрывает меню; Up/Down меняют
  выбор; Esc закрывает меню, не очищая ввод; Enter отправляет введённый
  текст без изменений (открытое автодополнение не применяется, `REQ-TUI-048`);
  `@al` → `@alpha.txt` (принять — только явным Tab/Shift+Tab). **ВСЕ команды TUI** (встроенные,
  динамические, аргументы) используют единый реестр и имеют
  автодополнение и справку `/help`, `/help <command>`,
  `/<command> -h|--help` без выполнения; аргументы/подкоманды
  (`/model`, `/thinking`, `/config`, `/models`, `/keys`, `/permissions`,
  `/trust`, `/mcp`, `/auth`, `/redaction`, `/resume`, `/export`, `/import`
  и др.)
  подсказываются живьём; неизвестная команда предлагает ближайшие
  (`REQ-TUI-022`, `UI-022`, unit-тесты `TestCommandRegistry*`).
  **Символ `@` в чате** (`REQ-TUI-024`): на границе токена открывает
  живое fuzzy-автодополнение файлов/каталогов рекурсивно по дереву
  рабочей папки сессии (при префиксе с путём — указанный каталог, `~/`,
  абсолютный; скрытые включаются, `.git` исключается, `.gitignore`
  соблюдается; ранжирование как в pi, ≤20 кандидатов, имя + описание-путь;
  асинхронное/отменяемое сканирование с fallback на текущий каталог), меню
  над редактором, `Tab`/`Shift+Tab` — цикл без автопробела/закрытия,
  `Enter` отправляет введённый текст без изменений (кандидат не
  подставляется, `REQ-TUI-048`), `Esc` закрывает без очистки; каталог
  `@dir/` без пробела (при введённом имени `Tab` дополняет каталог по
  непосредственным подкаталогам, как `/cd`, `UI-111`; корневой каталог
  `~/…`/символическая ссылка разыменовывается, как `/cd`, `UI-112`), файл
  `@path`/`@"..."`; при отправке `@path`
  содержимое файла/изображение прикрепляется к сообщению (как в
  pi/opencode), несколько `@` поддерживаются.
  **Локальные команды `/ls`/`/pwd`** (`REQ-TUI-033`): `/pwd` — абсолютный
  путь cwd; `/ls [ls-аргументы...]` принимает те же аргументы, что и `ls`
  (`-l`, `-h`, `-a`, `-1`, `-R`, `--` и др.; argv без shell в системную
  `ls` из `PATH` с cwd сессии, `~/` в путях раскрывается, fallback при
  отсутствии `ls`); `-h`/`--help` у `/ls` передаются `ls`, справка `we` —
  `/help /ls`; вывод — служебный блок транскрипта (≤200 строк + `... +N
  more`, ошибка `error: ls: ...`), без LLM/approval.
  **Смена каталога `/cd [path]`** (`REQ-TUI-044`, CLI-паритет
  `we -C DIR`/`--workdir DIR`): без аргумента/`~` — домашний каталог,
  относительный/абсолютный/`~`/`~/...`, `~user` отклоняется, цель —
  существующий каталог; успех `cwd: <канонический путь>`, переключение
  инструментов/`@`/`/ls`/`/pwd`/футера/конфигурации/ресурсов/прав/trust/
  redaction и `Header.Cwd`; во время `Working` — `error: cd: session is
  busy; wait for the current turn to finish`; `TAB` дополняет только
  каталоги (включая `~/`, скрытые при `.`), без второго аргумента;
  tmux `UI-093`, unit `TestCDCommand*`/`Test_Main_Workdir*`.
  **Инициализация проектных инструкций `/init`** (`REQ-TUI-049`,
  ADR-0083, план 0119): `/init`/`/init CLAUDE.md`/`/init --claude`
  показывают подтверждение `y/n`, `n` отменяет без записи, `y` создаёт
  `AGENTS.md`/`CLAUDE.md` по шаблону, печатает `created:` и
  `[Context] project ...`, следующий ход получает `# Project
  instructions`; существующий файл не перезаписывается (`error: init:
  ... already exists`); tmux `UI-107`, unit `TestInitCommand*`.
- **Интерактивность:** `/config redaction.policy` (или
  `/redaction status`), `/thinking low`,
  `/config permission-mode ask`, `/model` (TAB/Enter/Esc),
  `/keys list`, `/help`; футер/транскрипт обновляются; команды не
  ломают редактор.
- **Интерактивная обнаруживаемость (`REQ-TUI-037`):** голая форма
  операции, требующей значение, MUST открывать выбор/ввод, а не ошибку
  usage: `/config unset` — дерево листьев, сбрасываемых в
  `config.yaml` (`Enter` — сброс, `Esc` — отмена без записи);
  `/auth set|login` — выбор провайдера + скрытый ввод секрета;
  `/mcp add` — ввод имени и endpoint, `/mcp edit|remove` — выбор
  существующего сервера; `/permissions allow|deny` — выбор инструмента
  (`read..all`), `/permissions revoke` — выбор существующего правила;
  `TAB`/`Shift+Tab` — цикл, `Enter` — применить, `Esc` — отмена без
  записи; completion не предлагает глаголы `get`/`set` и операции в
  позиции пути/листа. tmux `UI-068`, unit
  `TestConfigUnsetPicker*`, `TestAuthProviderPickerInteractive`,
  `TestMCPOperationPickersInteractive`,
  `TestPermissionOperationPickersInteractive`,
  `TestFileCommandCompletionNeverOffersGetSetVerbs`,
  `TestConfigUnsetCompletionOnlyUnsettableLeaves`.
- **Скроллбар:** при переполнении транскрипта справа видны `│` (трек) и
  `┃` (бегунок); PageUp/PageDown/колесо двигают бегунок и содержимое;
  при помещающемся тексте полосы нет; после resize пересчитывается.
- **ANSI/темы:** `capture-pane -p -e` содержит SGR-последовательности
  (`UI-010`); линейки редактора контрастно подсвечены цветом `rule`
  (контраст ≥4.5), футер — семантическая многоцветная раскраска (метки
  `muted`, значения по схеме); цвета не мешают читаемости;
  `NO_COLOR=1`/plain остаётся чистым; тема `pi` даёт фоновые акценты
  (`48;5;...`) и читаемый контраст (`UI-012`).
- **Путь в футере:** внутри `$HOME` — `~`/`~/...`, вне дома — полный
  абсолютный путь (`UI-011`).
- **Regular/undo/stream:** `--tui-mode regular` без alternate screen;
  Ctrl+Z/`Ctrl+-` откатывает ввод и курсор, `Ctrl+Shift+Z` — redo
  (`UI-014`); медленный mock SSE показывает частичный текст/`working` и
  принимает steering-очередь (`UI-015`); golden-кадры —
  `go test ./internal/tui -run TestGoldenFrames`.
- **Жизненный цикл/рендер (`REQ-TUI-011`):** дифференциальный вывод и
  synchronized output (DEC 2026), resize/suspend/exit-output,
  восстановление alt-screen/курсора/мыши/paste, отсутствие мусора и
  мерцания; смена fullscreen/regular сохраняет дерево и фокус;
  inline-изображения (`D-148`, `SPEC-T` §5.12): детект возможностей по
  окружению (tmux/screen → выключено), Kitty graphics `ESC _G`/iTerm2
  `ESC ]1337;File=`, запрос геометрии ячейки `CSI 16 t`, fallback-метка
  `[image <mime>]` без графических escape — tmux `UI-083`, PTY
  `inline-images`, `go test ./internal/tui -run TestInlineImage`.
  LaTeX-математика (`SPEC-T` §5.13): `pkg/latex`, inline/display Unicode
  с fallback исходником, thinking сырой — tmux `UI-084`. Mermaid
  (`SPEC-T` §5.14): `pkg/mermaid` (порт `lovely-mermaid`, 9 семейств),
  `markdown.mermaid` `off|final|streaming`, fallback `[mermaid text
  fallback]` + исходник при ширине/ошибке/предупреждениях — tmux
  `UI-085`, `pkg/mermaid`/`pkg/markdown/mermaid_test.go`/
  `internal/tui/mermaid_test.go`.
- **Редактор/semantics (`REQ-TUI-012`):** графемы и широкие символы,
  kill-ring/yank, история с черновиком, `\`+Enter, bracketed paste и
  маркеры `[paste #N ...]`, вставка из буфера обмена `Ctrl+V` (`Alt+V`
  также на Windows/WSL; `app.input.paste`) с паритетом pi: файлы →
  изображение (`@/tmp/we-clipboard-*.png`) → текст → OSC 52-запрос →
  подсказка; копирование системной утилитой + OSC 52 (`UI-082`),
  аргументные подсказки `/model`/`/thinking`/`/config`,
  `Ctrl+C` дважды/Esc, двойной Esc по `doubleEscapeAction`; `Ctrl+G`
  (внешний редактор) освобождает/восстанавливает терминал и полностью
  перерисовывает раскладку после выхода (`UI-028`); `Up/Down` в поле ввода
  ходят по визуальным строкам мягкого переноса с «липкой» колонкой и
  историей на первой/последней визуальной строке (`UI-041`), `Ctrl+J`
  добавляет видимую пустую визуальную строку и курсор на неё (`UI-042`);
  новая строка по `Ctrl+Enter` (Kitty `CSI 13;5u`/modifyOtherKeys
  `CSI 27;5;13~`, только где терминал передаёт модификатор) и `\`+Enter
  (обратная косая черта в конце строки заменяется переносом, отправки нет)
  — `UI-069`, `TestCtrlEnterInsertsNewline`,
  `TestBackslashEnterContinuesLine`;
  история ввода разделена на ветви prompt/`/`-команд, лимит 100 на ветвь
  (`UI-064`, `TestEditorHistoryLimit`); `/`-строка листает историю команд
  сразу по `Up/Down` (включая `Up` на первом элементе меню имён команд),
  `Down` по текущему виду строки без смешения ветвей, меню аргументов
  сохраняет выбор (`TestEditorHistorySlashCommandMenuBoundary`,
  `TestEditorHistorySlashCursorAndDown`, `TestSplitHistoryNextForUsesCurrentLineKind`,
  `TestLineEditorSlashDownDoesNotAdvancePromptHistory`); окно прокрутки редактора с
  завершающим `\n` (`UI-065`), ответы модальных мастеров не пишутся в
  историю (`UI-066`); перенос word-aware и ширина `cols-1` (79 на 80
  колонках, как pi) — `UI-067`, `TestEditorVisualRowsWordWrap`.
- **Типизированный вывод/политика (`REQ-TUI-038/039`, план 0086, research/0017):** thinking сохраняется в истории и раскрывается `Ctrl+T`; промежуточный текст не получает `Assistant:`; tool-элементы рендерятся per-tool (сводка/превью/ошибка/время/`Ctrl+O`), сырой JSON — не основной вывод; `regular` — append-only native scrollback (полная история в `capture-pane -S`); `output.*` уровни/override/`hide-thinking-block` совместимость, plain/`NO_COLOR` маркеры; tmux `UI-062` (normal preview/`Ctrl+O`/per-tool) и `UI-063` (regular append-only scrollback), unit `TestTranscript*`/`TestPerTool*`/`TestOutputPolicy*`/`TestRegularAppend*`.
- **Порядок транскрипта (`REQ-TUI-023`, `UI-035`):** после запроса
  сначала идут промежуточные блоки (`Intermediate:`: tool-компоненты,
  thinking, ошибки/статусы), затем итоговый ответ (`Assistant:`); tool
  entries MUST NOT попадать в транскрипт после финального ответа
  (`TestToolEntriesPrecedeAssistantAnswer`, tmux `UI-035`).
- **Подсветка меток и фон до края (`REQ-TUI-023`, `UI-037`):** иерархия
  контраста «ВОПРОС (контрастно) → ПРОМЕЖУТОЧНЫЙ ВЫВОД (бледно, muted, не
  контрастно) → ОТВЕТ (контрастно, обычный текст тела без bold)»; метки
  `You:` и `Assistant:` — единый яркий жирный стиль категории «кто говорит»
  на фоне своей группы; при наличии фона у группы фон MUST покрывать всю
  строку целиком (включая хвостовые пробелы и ячейку полосы прокрутки).
  Проверка — `TestSpeakerLabelsShareBrightStyle`,
  `TestMessageContrastHierarchy`, `TestMessageBackgroundFillsFullWidth`,
  tmux `UI-037`.
- **Очереди/статусы/контент (`REQ-TUI-013/017`):** streaming/thinking/
  tool-компоненты, сворачивание `Ctrl+O`/`Ctrl+T`, pending-зона
  `Steering:`/`Follow-up:`, `Alt+Up`/`Esc`, индикаторы `Working`/
  `Retrying`/`Compacting`, `!`/`!!`; markdown/diff/таблицы/ссылки,
  незакрытый fence при стриминге, `OSC 133` без утечки в пайпы/логи,
  санитизация ANSI/control-инъекций; исчерпание `max-steps`
  финализируется text-only вызовом без инструментов (при пустом ответе —
  обычное статусное сообщение с подсказкой `continue`, не `error`),
  сохраняет частичную историю/usage в сессии (`UI-026`); обрыв вывода по
  `max-tokens` и ошибки провайдера/инструментов показывают `error:` в
  промежуточной группе, сохраняют частичную историю/usage и позволяют
  продолжить следующим сообщением (`UI-027`); оборванный
  thinking-only/неполный tool-turn не сохраняется и не исполняется;
  служебные сообщения и вывод команд (`/help`, `/config`, `/models`,
  `/keys list`, статусы/подтверждения) разделяются пустыми строками
  между блоками и между статусом/заголовком и содержимым (`UI-029`).
  При активном запросе ввод и `Working`-спиннер не блокируются потоком
  дельт: эхо набора появляется быстро, кадр спиннера меняется по
  wall-clock (100 мс), потоковые перерисовки троттлятся (`UI-031`);
  событие ядра `retry` (transient retry и ожидание сброса usage-limit при
  `auto-continue-at-usage-limit`) показывает `Retrying (i/n) in Ns...` и
  очищает статус при ответе/ходе/завершении (`UI-032`).
- **Динамический набор веб-инструментов (`REQ-TOOL-004`, `D-158`,
  `UI-086`):** `/web on`, набранный во время `Working`, печатает
  подтверждение о применении к следующему шагу модели и добавляет
  `web_search`/`web_fetch` в следующий запрос текущего `Run` (включая
  steering-ход); `/web off` убирает их со следующего шага, поздний вызов
  отключённого инструмента отклоняется fail-closed (`tool disabled:
  web_search (web tools are off; use /web on)`) без approval-запроса;
  набор инструментов вычисляется на каждом шаге из потокобезопасного
  переключателя (`tools.WebToolsSwitch` + `Registry.SetAvailability`).
- Горячие клавиши в меню Approval/`/permissions` и inline-вопросе Trust
  подсвечиваются цветами темы (`accent`/`success`/`error`), plain без ANSI
  (`UI-033`, `TestTrustMenuAndPromptHotkeysHighlightedByTheme`).
- **Строки футера в работе/вводе (`REQ-TUI-029`, `UI-040`, `UI-070`):**
  полный футер 80x24+: строка 1 — `<путь> (<ветка>) <модель> <used>%/<total>`
  (значения без подписей `dir:`/`git:`/`model:`/`ctx:`, ветка в скобках
  только при наличии; контекст во всех состояниях, всегда сразу после
  модели); во время работы (busy, включая `Retrying`) после контекста
  добавляется стоимость (`$...`/валюта, без подписи `cost:`) только
  при настроенном тарифе и если вся строка помещается в `cols` (иначе
  поля нет, без переноса/усечения); строка 2 в работе — спиннер
  `Working`/`Retrying` + необязательный `tok/s` + `↑<in> ↓<out> tx:/rx:`
  + `[Esc abort]`, в вводе — `sess:`/`↑<in>`/`↓<out>` + необязательные
  `tx:/rx:`, стоимость, затем `<режим>/think:/rules:`; поля разделяются
  одним пробелом; компактный футер —
  одна строка (в работе без пути/модели/стоимости; в вводе сокращённые
  путь и модель и дополнительные поля по ширине, режим коротко
  `accept`/`full`; контекст в конец строки в каждом состоянии, если
  помещается).
- **Текстовый tool-call конверт (`REQ-LLM-016`, `UI-046`):** модель
  вернула `<tool_calls><tool_invoke name="..."><parameter ...>` текстом
  (стримом): ядро MUST восстановить структурированный `tool_use`,
  выполнить его через обычные права/лимиты и не коммитить сырой
  конверт в транскрипт (пустой `EventTurnEnd.Delta` снимает стрим);
  некорректный/неполный конверт — явный `error:` без исполнения.
- **Наблюдение за субагентами (`REQ-TUI-030..032`, `UI-047`):**
  бейдж `sub:<running>/<total>` в busy-строке 2 перед `[Esc abort]` и
  `sub:<total>` в строке 2 ввода после `rules:<N>` (fit-or-drop, `muted`/
  `accent`/`text`, без субагентов и в компактном футере отсутствует,
  сброс на новый ход); полоса вкладок `1 main | 2 <id> <роль> <глиф>` в
  нижнем док-блоке под редактором и над футером, закреплённая на одной
  строке от низа на всех вкладках (main и субагент: третья снизу в полном
  80x24+, вторая — в компактном; перенос футера main не сдвигает полосу);
  на вкладке субагента непосредственно над полосой MUST быть разделитель —
  полноширинная `─` (`REQ-TUI-034`), на main его нет (только линейки
  редактора); `● ✓ ✗ ○`, активная accent+bold, `+N`/`…` по ширине;
  пикер `subagents>` (`Alt+A`/клик по `sub:`, `no subagents`, live-
  метрики, сохранение выбора по id, `Enter` — наблюдение, `Esc` — назад);
  read-only вкладка субагента (редактор скрыт, ввод игнорируется,
  `Ctrl+O`/прокрутка, `Esc` — main) с полным/компактным футером
  наблюдения (`sub:/role:/<model>/<used>%/<total>/status:/step:/time:`; метрики
  в едином порядке `<rate>tok/s` → `↑<in>` → `↓<out>` → `tx:` → `rx:` →
  `<cost>`, `tok/s` перед `↑` также в компактном футере наблюдения и пикере;
  подсказка `read-only Esc:back Tab:next Alt+W:close`); переключение вкладок `Tab`/`Shift+Tab` (в наблюдении,
  включая main); промпт задания в области редактора (`REQ-TUI-035`):
  скрытый режим —
  одна линия `─ expand ─…` над полосой вкладок, развёрнутый — две линии
  `─ prompt ─…` и `─ hide ─…` с текстом промпта между ними; переключение
  `Alt+Down` (`app.subagent.prompt`) или клик по нижней линии, полоса
  вкладок остаётся на месте; закрытие завершённых вкладок `Alt+W`
  (`app.subagent.close`, `REQ-TUI-036`, running-вкладка не закрывается; на
  main одним нажатием закрываются все открытые завершённые вкладки,
  running и родители с running-вложенными остаются; переназначение/
  отключение снимает действие с прежней комбинации умолчания) или кликом
  по подсказке `Alt+W:close` в полном футере наблюдения;
  закрытая вкладка остаётся записью закрытой истории (≤32; вне полосы и
  бейджа `sub:`, в пикере статус `closed`, read-only по `Enter`, снятие
  `Alt+W`, сброс новым ходом), копирование промпта задания —
  `app.subagent.copyPrompt` (умолч. `Alt+C`, `REQ-TUI-043`) из вкладки
  наблюдения/пикера; tmux `UI-090`/`UI-100` (main закрывает все
  завершённые одним `Alt+W`, running остаётся);
  клавиши `alt+]`/`alt+[`/`alt+1..9`, `Tab`/`Shift+Tab` в наблюдении,
  клики по вкладкам/бейджу; unit
  `TestSubagentObservationTabKeyHintAndMouseClose`,
  `TestSubagentMainCloseAllFinishedTabs`,
  `TestSubagentMainCloseAllFinishedTabsHistoryCap`,
  `TestSubagentMainCloseKeybindingRemapAndDisable`,
  `TestKeyActionRespectsRemapAndDisable`, tmux
  `UI-047`/`UI-057`/`UI-058`.

- **Скорость вывода (`REQ-TUI-027`, `UI-034`):** во время стриминга после
  `Working` показывается `<rate>tok/s` (одно десятичное) до `↑<in>` в
  полном и компактном футере (во всех поверхностях — футер main, футер
  наблюдения, пикер — `tok/s` идёт перед `↑`; `D-132`); окно
  `tps-window-seconds` (1..60, умолч. 5)
  задаётся в конфиге/`/config tps-window-seconds <N>`/дереве `/config`.
- **Скролл/поиск (`REQ-TUI-014`):** follow-end и `↓ Jump to latest
  message`; ручная прокрутка от хвоста прекращает follow-end и закрепляет
  верхнюю видимую строку (стриминг/завершение/отправка/высота дока не
  сдвигают вид), возврат к концу (вниз/`PageDown`/`Ctrl+End`/клик по
  индикатору/низ полосы) возобновляет follow-end (`UI-060`, unit
  `TestFollowEnd*`); режимы скроллбара `auto`/`always`/`hidden` (`UI-016`),
  оверлей `Ctrl+Shift+F` с next/prev, переходы по prompt-границам.
- **Селекторы, конфигурация и trust (`REQ-TUI-015`):** `/config` (дерево
  `config.yaml`, поиск/фильтр, описание и предпросмотр значения, `Ctrl+S`),
  `/models` (провайдеры/модели/credentials/default-model/энергия),
  `/keys list` (фактические привязки), `/model` (pkg/menu-пикер
  `model> `: `TAB`/`Shift+Tab`, `Enter`/`Esc`), `/thinking`,
  `/scoped-models`, `/resume`, `/tree`, trust-вопрос при старте
  inline в поле ввода до загрузки проектных ресурсов (вопрос и ответ в
  одном месте, в транскрипт только итоговое решение; `UI-030`).
- **Темы/токены (`REQ-TUI-016`):** семантические токены, запрос палитры
  (OSC 10/11/4), truecolor/256/16 fallback, auto-тема/светлая-тёмная,
  контраст ≥3.0, `NO_COLOR` — читаемый plain.
- **UI-API расширений (`REQ-TUI-018`):** `select`/`confirm`/`input`/
  `editor`/`custom`-оверлеи, `notify`/`setStatus`/`setWidget`, стек
  оверлеев и фокус, ошибка расширения не роняет TUI.
- **Малый терминал (`REQ-TUI-020`):** 40x10 — строки ≤40, высота ≤10, транскрипт/редактор/курсор/футер видны, ввод сохраняется; футер адаптивно сокращается до сокращённого каталога и имени модели (без `sess:`/стоимости/токенов при нехватке места), `UI-020`; 80x24+ сохраняет полный двухстрочный футер.
- **Режимы ввода и подсказки (`REQ-TUI-025`):** при неполной конфигурации
  предупреждение и явные команды настройки (`/models`, CLI, `/help`), без
  автозапуска мастера; для `/config`, `/models`, доверия `y<ENTER>`/
  `n<ENTER>`, picker/approval/поиска верхняя линейка содержит
  название режима/шаг и подсказку клавиш, цвет темы меняется; команды в
  `/help` подсвечиваются отдельным цветом темы; `UI-025`.
- **Логи и раскладка (`REQ-TUI-011`, `UI-038`):** библиотечные
  диагностические записи (`slog`/yconf `config file updated` и т.п.)
  MUST NOT выводиться в терминал интерактивного TUI и нарушать раскладку;
  значимый результат мастера (`model saved: ...`) остаётся в транскрипте
  (`TestConfigureSlogSinkSuppressesTerminalLibraryLogs`, tmux `UI-038`).
- **Команды по файлам и полный `TAB` (`REQ-TUI-005`, `REQ-TUI-022`):** у
  каждого файла состояния своя команда (`/config`, `/models`, `/keys`,
  `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction`), дерево файла —
  `секция → опция/значение` (заголовок `[config:theme]` и т.п. совпадает с
  CLI/файлом, ADR-0022/ADR-0034); из голой команды `TAB`/`Shift+Tab`
  циклически перебирают узлы на каждом уровне с `(i/N)` без записи в
  редактор и без заливки экрана, `Enter` открывает/применяет, `Esc`
  возвращает/отменяет; повторный `TAB` на значении циклически перебирает
  допустимые варианты без добавления пробела; `/models` заменяет мастер
  провайдера/модели/энергии, `/keys list` показывает привязки,
  `<команда> <путь>`/`<команда> <путь> <значение>`/`<команда> unset <путь>`
  работают как в CLI; старые формы (`/config models`, `/config get ...`)
  выдают каноническую подсказку.
- **Светлая тема и читаемость ввода (`REQ-TUI-016`, `UI-039`):** тема
  `light` задаёт собственный светлый фон (`background: 48;5;255`), который
  MUST покрывать все строки экрана (линейки, редактор, футер, пустые
  ячейки), чтобы тёмный текст ввода (`38;5;235`) оставался видимым и на
  тёмном фоне терминала; при `NO_COLOR`/plain фон не применяется
  (`TestLightThemeBackgroundAndInputVisibility`, tmux `UI-039`).
- **Resize:** 80x24 → 100x30 → 80x24; линейки/футер/курсор/скроллбар
  пересчитываются, старых артефактов нет.

Проверяй реализованные части; для каждой новой части `REQ-TUI-011..044`
чек `UI-NNN` заводится в том же изменении, что и реализация.

## Запрещено

- «выглядит нормально» вместо захвата экрана/координат курсора;
- PASS без команды + артефакта + ревизии;
- `sleep` вместо ожидания состояния (используй поллинг capture);
- менять `TUI-CHECKS.tsv`/baselines/тесты, чтобы скрыть FAIL;
- проверять только 100x30 или только happy-path;
- оставлять баг без нового чека `UI-NNN` и регресса;
- оставлять SKILL/реестр с устаревшими диапазонами `REQ-TUI`/`UI`
  (ловит `make check`);
- игнорировать курсор/переносы/скроллбар как «косметику».

## Команды

```bash
make build
make tui-tmux-check          # tmux 80x24 + pi comparison (если pi есть)
python3 scripts/tui-tmux-test.py --list-checks
python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux
go test ./internal/tui -run TestGoldenFrames
```

Артефакты: `build/tui-tmux/` (в git не входит), протоколы: `doc/ai/qa/`
(`0001.tui-pi-parity.md`, `TUI-CHECKS.tsv`). Связанные:
`scripts/tui-pty-test.py`, `internal/tui/tui_test.go`,
`doc/SPEC/SPEC-T-tui-pi-parity.md`, `doc/ai/quality/DECISIONS.md`.

## S3 unit-backed checks (UI-048..UI-055)

- **UI-048** (`REQ-TUI-015`): session picker search `re:`/`"phrase"`,
  `Tab` scope current/all, `Ctrl+P` path, `Ctrl+S` sort, `Ctrl+N` named,
  `Ctrl+R` rename, `Ctrl+D` delete with confirmation; line commands
  `/resume rename|delete --yes`; tests `session_picker_test.go`.
- **UI-049** (`REQ-TUI-015`): `/tree` labels/time (`Shift+L`/`Shift+T`),
  fold/unfold (`Ctrl+Left/Right`), filters (`Ctrl+D/T/U/L/A/O`), query
  search; tests `session_picker_test.go`, `tree_test.go`.
- **UI-050** (`REQ-TUI-014`): selection drag/copy-on-select (OSC 52),
  right-click OSC 8 URL/selection, scrollbar drag; tests
  `selection_test.go`, `scroll_nav.go`.
- **UI-051** (`REQ-TUI-014`): OSC 133 A/B/C prompt boundaries,
  `Ctrl+Shift+Up/Down` jumps, half-page scroll, jump-to-latest; tests
  `selection_test.go`, `scroll_nav.go`.
- **UI-052** (`REQ-TUI-011`): suspend/resume, SIGTERM/SIGHUP restore,
  Kitty protocol 1+2+4 with modifyOtherKeys fallback, regular renderer
  without alt-screen/rules/scrollbar, software cursor; tests
  `terminal_protocol_test.go`, `selection_test.go`, tmux `UI-013`.
- **UI-053** (`REQ-TUI-016`): full semantic tokens, OSC 10/11/4/2031
  palette parsing, automatic light/dark theme, color depth detection;
  tests `theme_tokens_test.go`, `palette_test.go`.
- **UI-054** (`REQ-TUI-017`): markdown tables/italic/strike/syntax/OSC 8/
  OSC 133/LaTeX-Mermaid fallback; tests `pkg/markdown/render_test.go`.
- **UI-055** (`REQ-TUI-018`): multiline `ui.editor`, custom overlays
  (anchor/width/height/margin/visible/blocked), message/entry/tool
  renderers, Lua/Go/Python UI bridge; tests `uihost_test.go`,
  `custom_overlay_test.go`, `pkg/ext/ui_test.go`, `runtime_test.go`.
