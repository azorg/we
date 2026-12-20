# Протокол TUI-паритета и tmux-проверки `we` ↔ pi

| Поле | Значение |
|---|---|
| Файл | `doc/ai/qa/tui-pi-parity.md` |
| Дата | 2026-12-19 |
| Ревизия | текущая `develop` (D-42/44/45/52/55/58, REQ-TUI-001..026, research 0005, tmux 30/30 PASS) |
| Стенд | Linux, tmux 3.5a (`-f` конфиг: status off, xterm-256color, extended-keys csi-u), python3 |
| pi | 1.10.0 (`PI_OFFLINE=1`, изолированный `HOME`/`PI_CODING_AGENT_DIR`) |
| we | `bin/we` (CGO_ENABLED=0, ldflags версия), изолированный `WE_AGENT_DIR`/`HOME` |
| Команда | `make tui-tmux-check` / `python3 scripts/tui-tmux-test.py --bin bin/we --compare-pi --out build/tui-tmux` |

## Реестр и результаты

Источник: `doc/ai/qa/TUI-CHECKS.tsv`; машинный отчёт:
`build/tui-tmux/report.json` (в git не входит), захваты `*.txt`/`*.ansi`.

| ID | Проверка | Результат |
|---|---|---|
| UI-001 | Старт 80x24: 24 строки, линейки 20/22, редактор 21, футер 23–24, курсор (0,20), ASCII-баннер/версия/справка видны | PASS |
| UI-002 | `/help`: ширина <=80, команды/поля не разорваны, скроллбар есть | PASS |
| UI-003 | Редактор: Ctrl+J, 100 символов → 2 строки, курсор (20, вторая строка) | PASS |
| UI-004 | Slash autocomplete: `/th` живой список, Down/Up, Tab → `/thinking `, Esc закрывает без очистки | PASS |
| UI-005 | `@al` → `@alpha.txt`, `@sub` → `@subdir/` (без пробела) | PASS |
| UI-006 | `/redaction status`, `/thinking low`, `/mode ask`, `/model` Esc, `/hotkeys` | PASS |
| UI-007 | Скроллбар `│`/`┃` при переполнении, PageUp/PageDown двигают бегунок, скрыт без переполнения | PASS |
| UI-008 | Resize 80x24 → 100x30 → 80x24: линейки/футер/курсор | PASS |
| UI-009 | Сравнение с pi: геометрия, `/think` autocomplete + Tab, multiline cursor, scrollbar | PASS |
| UI-010 | ANSI SGR присутствует, plain читаем | PASS |
| UI-011 | `dir:` в футере: `~/proj` внутри HOME, абсолютный путь вне HOME | PASS |
| UI-013 | `--tui-mode regular`: нативный scrollback без fullscreen-правил, команды, `/quit` | PASS |
| UI-014 | Ctrl+Z: откат `abc`→`ab`→`a` с курсором | PASS |
| UI-015 | Медленный mock SSE: частичный стриминг + `working` + очередь steering (2 запроса) | PASS |
| UI-012 | Тема `pi`: SGR-акценты и фоновые выделения правил/футера/заголовка | PASS |
| UI-016 | Режим `fullscreen-scrollbar: hidden`: трек/бегунок скрыты, ширина <=80 | PASS |
| UI-017 | Двойной Esc на пустом редакторе открывает `tree` | PASS |
| UI-018 | Спиннер + `Working`, RX/TX tokens/bytes текущей итерации | PASS |
| UI-019 | Цветной ASCII-баннер `WE` + `We Extend the commons`, версия `v<Version>+<GitHash>` (без времени сборки), краткая справка; SGR 71/160/230 | PASS |
| UI-020 | Адаптивная раскладка 40x10: строки <=40, высота <=10, компактный футер, восстановление 80x24 | PASS |
| UI-021 | Стартовые блоки: баннер+версия, справка, `[Context]`/`[Extensions]`/`[Skill]` (порядок/`none`/области) | PASS |
| UI-022 | Реестр команд: аргументное автодополнение, `/help <cmd>`, `/<cmd> --help` без выполнения, динамические команды, подсказки неизвестной команды | PASS |
| UI-024 | `@` на границе токена и в кавычках: автодополнение, Tab, ошибка отсутствующего файла | PASS |
| UI-025 | Режимы ввода/подсказки: setup без auto-start, trust после LLM, inline wizard, модель в футере | PASS |
| UI-026 | Исчерпание `max-steps` финализируется text-only без `error`, сохраняет частичную историю/usage; следующее сообщение продолжает с `tool_result` | PASS |
| UI-027 | Обрыв `max-tokens` (thinking-only) даёт явную ошибку, не сохраняет/не исполняет оборванный turn; следующее сообщение продолжает | PASS |
| UI-028 | `Ctrl+G` (внешний редактор): после выхода полностью восстановлены баннер/транскрипт, линейки, обновлённый буфер, футер и курсор | PASS |
| UI-029 | Служебные сообщения (`/redaction`, `/hotkeys`, `/config keys`) отделяются пустыми строками между блоками и статусом/содержимым | PASS |
| UI-030 | Стартовый trust-вопрос задаётся inline в поле ввода (вопрос и ответ в одном месте), в транскрипт попадает только итоговое решение | PASS |
| UI-031 | Поток дельт под нагрузкой: ввод TYPED эхом <=0.5 с, спиннер Working меняет кадры (wall-clock), layout <=80 | PASS |

## Зафиксированные различия (осознанные / остатки)

- Тема `pi` — pi-вдохновлённая (не побайтовая копия), цвета/фоны задаются темой.
- Набор команд `we` шире pi (доп. `/theme`, `/wizard`, `/trust`, `/permissions`,
  `/redaction`, `/full-access` и др.); стартовый текст/версия — бренд `we`;
  это допустимое отличие, лейаут/взаимодействие сверены.
- Индикатор `↓ Jump to latest message` и точная типографика стартового
  баннера pi не входят в минимум (`OPEN-07/08`).
- `--tui-mode regular`, mock-LLM очередь/стриминг (`UI-013..UI-015`),
  jump-to-latest и Ctrl+Home/End закрыты; golden-кадры проверяются Go-тестом
  `TestGoldenFrames` (`internal/tui/testdata/golden`).

## Журнал

- 2026-12-19: харнесс и SKILL добавлены; 10/10 PASS на tmux 80x24 с pi
  1.10.0; исправлены дефекты 0004–0007; SPEC/решение D-42 обновлены.
- 2026-12-19: глубокий анализ TUI pi (research 0005, live tmux/mock SSE/
  PI_TUI_WRITE_LOG) → `REQ-TUI-011..018` и обновлённая `SPEC-T`
  (принципы рендера/очередей/селекторов/тем/UI-API); текущие 15/15
  проверок сохранены, новые чеки добавляются по мере реализации.
- 2026-12-19: дефект 0008 — SKILL синхронизирован с `REQ-TUI-001..018`,
  добавлен гейт дрейфа диапазонов `REQ-TUI`/`UI` в `check-scaffold.sh`;
  `make check` PASS, tmux 15/15 PASS.
- 2026-12-19: `REQ-TUI-014` — режимы полосы прокрутки `fullscreen-scrollbar`
  (`auto`/`always`/`hidden`, default `always`), настройка в `/settings` и
  `we config`; добавлены Go-тесты `TestScrollbarModes` и tmux `UI-016`
  (16/16 PASS).
- 2026-12-19: `REQ-TUI-012` — `double-escape-action` (`tree|fork|none`,
  default `tree`) на пустом редакторе, Ctrl+C выход только при двух нажатиях
  в пределах 500 мс; таймаут, парсер двойного ESC-байта, `/settings` и
  `we config`; Go-тесты и tmux `UI-017` (17/17 PASS).
- 2026-12-19: `REQ-TUI-013` — статус работы показывает спиннер + `Working`
  (как pi) и счётчики текущей итерации `RX tokens`/`TX tokens`/`RX bytes`/
  `TX bytes`; добавлен tmux `UI-018`.
- 2026-12-19: `REQ-TUI-019` — стартовое ASCII-приветствие: блочный `WE` +
  `We Extend the commons` (цветной баннер из `version.Banner`), версия и
  краткая справка; обновлены `UI-001`, добавлен `UI-019` (19/19 PASS),
  golden `startup-80x24`, SPEC/SKILL/решение `D-52`.
- 2026-12-19: `D-53` — в приветствии только версия продукта без времени
  сборки (`--version`/`-v` показывают полные build-данные); обновлены
  `TestStartupWelcomeBanner`, golden, `UI-001`/`UI-019`, `SPEC-T`/`SPEC.md`;
  SVG-эмблема с утолщёнными линиями кольца/`WE`.
- 2026-12-19: `D-55` — версия в приветствии с git-хешем
  `v<Version>+<GitHash>` (без времени сборки); обновлены тесты/golden/
  `UI-019`/SPEC.
- 2026-12-19: `REQ-TUI-020` — адаптивная раскладка: 80x24+ полный
  двухстрочный футер; 40x10 compact-футер (сокращённый каталог + имя
  модели, без лишних полей), ограничение автодополнения/строк; tmux
  `UI-020`.
- 2026-12-20: `REQ-TUI-021` — секции загруженных ресурсов `[Context]`,
  `[Extensions]`, `[Skill]` в стартовом приветствии (области/источники или
  `none`, без секретов), `quiet-startup` (`false|true|header`), golden
  `startup-80x24`, Go-тест `TestStartupResourceSections`, tmux `UI-021`.
- 2026-12-20: `REQ-TUI-022` (`D-58`, план 0058) — единый реестр команд TUI
  `internal/tui/command_registry.go` (исполнение, completion, help),
  `/help <command>`, `/<command> -h|--help` без выполнения, аргументные
  подсказки, динамические `/skill:<name>` и шаблоны, подсказки ближайших
  команд; unit-тесты `TestCommandRegistry*`, tmux `UI-022`.
- 2026-12-20: дефект 0010 — ошибка агентского цикла (включая `step limit`)
  больше не теряет частичную историю/usage; TUI/CLI/RPC сохраняют сессию,
  следующее сообщение продолжает контекст; `max-steps` default 20→100;
  unit-тесты и tmux `UI-026` (25/25 PASS).
- 2026-12-20: дефект 0011 — обрыв ответа по `max-tokens` (thinking-only
  или неполный `tool_use`) теперь явная ошибка `truncated by max-tokens
  limit`; оборванный turn не исполняется/не сохраняется, частичный
  текст/usage и сессия сохраняются; default `max-tokens` 2048→8192;
  unit-тесты и tmux `UI-027` (26/26 PASS).
- 2026-12-20: дефект 0013 — служебные сообщения и вывод команд
  (`/help`, `/hotkeys`, `/config`, `/config keys`, статусы/ошибки)
  отделяются пустой строкой от соседних блоков транскрипта; статус
  `keybindings created:` отделён от списка `/hotkeys`; unit-тест
  `TestServiceMessagesSeparatedByBlankLines` и tmux `UI-029` (27/27 PASS).
- 2026-12-20: дефект 0012 — после `Ctrl+G` и выхода из внешнего редактора
  TUI снова полностью перерисовывает раскладку: `restoreTUI` сбрасывает
  кеш дифференциального кадра `lastFrame`; unit-тест
  `TestCtrlGExternalEditorRestoresFullFrame` и tmux `UI-028` (28/28 PASS).
- 2026-12-20: дефект 0014 — стартовый trust-вопрос вынесен в поле ввода
  (inline prefix редактора), в транскрипте только итоговое решение;
  unit-тесты `TestTrustPromptOnStartup`/
  `TestTrustPromptQuestionInlineAtEditorNotTranscript` и tmux `UI-030`
  (29/29 PASS).
- 2026-12-20: дефект 0016 — подвисание ввода и застывший спиннер
  при потоке дельт; цикл `runRaw` обрабатывает события батчами, троттлит
  потоковые перерисовки (50 мс), опрашивает ввод при активной работе и
  двигает спиннер по wall-clock (100 мс); unit-тест
  `TestWorkingSpinnerAdvancesByWallClockWhileBusy` и tmux `UI-031`
  (30/30 PASS).
- 2026-12-20: `max-steps` (D-90/ADR-0019 этап 1) — финальный
  text-only вызов без tools и обычный статус вместо `error: core: step
  limit`; `UI-026` обновлён, `make check` PASS.
