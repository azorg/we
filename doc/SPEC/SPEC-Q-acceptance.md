# SPEC-Q — Приёмка и критерии

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-Q-acceptance.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT |

## 1. Обязательные критерии приёмки (MVP 0.0.1)

| AC | Критерий | Метод/артефакт |
|---|---|---|
| `AC-ZERO-001` | Установка = копирование `we` в PATH; на пустом HOME работают `--help/--version`, `we -p`, TUI (без файлов конфигурации) | чистая среда/лог/протокол |
| `AC-CFG-01` | YAML по умолчанию для всех файлов конфигурации (config/auth/permissions/mcp/trust/keybindings/extensions/themes), JSON — второй вариант (чтение/запись/legacy); precedence, валидация, `--genconf*`/`--mkconf`/`--updateconf`/`--backup`/`--showconf`/`--reset`, сохранение комментариев/ключей (yconf), атомарность | тесты + протокол CLI |
| `AC-CFG-04` | YAML↔JSON round-trip для config/auth/permissions (включая legacy `.json` и проектный `.we/permissions.yaml`); новые файлы создаются в YAML, существующий JSON сохраняет формат | тесты/протокол |
| `AC-CFG-05` | Полное управление конфигурацией из CLI и TUI: `we config get/set/unset/theme`, TUI `/config` (области; `/config` запрашивает область с `TAB`-подсказками, `/config <area>` — мастер в духе `/wizard` с `Enter`=значение по умолчанию/текущее и `TAB`, `/config <area> <value>` и `/config <area> <param> <value>` — прямой ввод, `/config keys` — мастер всех горячих клавиш с просмотром привязок, вводом символических имён или захватом нажатой комбинации (при первом вызове создаётся `keybindings.yaml`), `/config keys --defaults` создаёт/перезаписывает файл умолчаниями без мастера, подсказки go doc, валидация fail-closed, сохранение/отмена) эквивалентны; комментарии из go doc сохраняются (`confdocs-check`); изменения «на лету»/`/reload`; ручная правка файла работает | round-trip CLI↔TUI, тесты областей/мастера/`keys`/`TAB`, протокол |
| `AC-TUI-02` | Качественное оформление TUI: Escape/SGR-цвета и атрибуты, семантические токены (включая `userMessage*`/`assistantMessage*`/`intermediate*`) и цветовые схемы/темы (встроенные+пользовательские YAML/JSON), запрос палитры терминала/truecolor-256-fallback/auto-тема, переключение `/theme`/файл конфигурации/CLI с предпросмотром, отсутствие ASCII-только `+/-/|`, перенос длинных строк без обрезания (ANSI-aware), паритет лейаута pi (2 линейки редактора, 2 строки футера, живое autocomplete, мягкий перенос курсора), контрастная подсветка линеек редактора (`rule`, ≥4.5) и семантическая многоцветная раскраска футера, полоса прокрутки `│`/`┃` при переполнении/режимы, тема `pi` с фоновыми акцентами, `~` в `dir:` футера, контраст/80x24, снимки/PTY/tmux | tmux-артефакты/чек-лист тем |
| `AC-CFG-02` | TUI-мастер на пустом файле конфигурации подключает облачного и локального провайдера, сохраняет валидный файл конфигурации, секреты не в логах | PTY-сценарий/лог |
| `AC-CFG-03` | Конфигурация с ≥4 API и ≥16 моделями; CLI-операции и TUI-мастер эквивалентны (round-trip), повторный `/wizard` редактирует текущий профиль (Enter сохраняет, новый ввод обновляет, пустой API key сохраняет credential), `context-window`/`max-tokens` принимают `K`/`M`-суффиксы без учёта регистра, default-model (явная ссылка/`last`/`default`/`auto`)/ссылки `provider/model[:thinking]` работают | тесты/протокол CLI↔TUI |
| `AC-CFG-09` | Файлы блокировки записи файлов конфигурации находятся в отдельном каталоге `<dir>/lock/<file>.lock` (`~/.we/lock/config.yaml.lock`, `~/.we/lock/models.yaml.lock`, проектные `.we/lock/`), а не в каталоге файлов конфигурации; каталог `lock/` 0700, файл блокировки 0600; устаревшие `*.lock`/`*.lock.held` в каталоге файлов конфигурации удаляются при следующей записи; запись атомарна, комментарии/порядок/неизвестные ключи/права/символьные ссылки и `<file>.bak` рядом с файлом конфигурации сохранены; временных файлов после записи нет | unit-тесты `TestConfigLockFilesUseLockDir`, `TestLegacyConfigLocksRemovedOnWrite`, `TestConfigLockMigrationBackupStaysBesideConfig`, `TestConfigLockPreservesSymlinkAndMode`; протокол CLI |
| `AC-CFG-07` | Пустая конфигурация по умолчанию: `config.Default()` не задаёт провайдера/модель/URL/`default-model`; пустой `~/.we` валиден; CLI без модели даёт ошибку с подсказкой мастера, TUI стартует с предупреждением без автозапуска мастера, футер показывает `model:not configured`; после настройки модели через мастер/CLI/TUI всё работает | unit-тесты config/cmd/TUI, `UI-025`, CLI↔TUI протокол |
| `AC-CFG-08` | Интерактивный CLI управления конфигурацией: `we config wizard` на TTY без value-флагов или с `--interactive` проходит шаги, эквивалентные TUI `/wizard` (предзаполнение, Enter=текущее, `K/M`, скрытый API key, pricing/energy, селекторы, probe, `config.Service.Wizard`); `we config setup [<area> [<param>] [<value>]]` повторяет `/config` (область, мастер, прямой ввод, `keys`/`--defaults` в `keybindings.yaml`) на общем с TUI движке; не-TTY без `--interactive` — понятная ошибка без зависания; конфликт `--interactive` с value-флагами отклоняется; отмена/EOF не пишут файлы; ошибки валидации fail-closed; секреты не эхоятся и не попадают в argv/логи/файл конфигурации/вывод; комментарии/порядок YAML сохраняются | unit/CLI/TUI-тесты `internal/config/flow_test.go`, `internal/cmd/config_interactive_test.go`, `make check`; протокол `0016.corridor-0.0.1.md` |
| `AC-CFG-06` | Тарифы/энергия модели: `we config model add|edit`/`config wizard`/TUI `/wizard`/`/energy`/`we models energy` эквивалентно задают/показывают/очищают `input-cost`/`output-cost`/`cache-*`/`currency`/`power-watts`/`energy-price-kwh`/`energy-j-per-token`; `we models calibrate`/`/energy calibrate` выполняет needle-benchmark, проверяет ответ, считает и сохраняет медиану Дж/токен; расчёт энергии использует J/token приоритетно, иначе W×duration, `energy_kwh`/`cost_known`/футер соответствуют `REQ-LLM-014`; YAML/JSON round-trip/комментарии/валидация | unit/mock-тесты, CLI↔TUI протокол |
| `AC-CLI-01` | Поверхность CLI/опций из `SPEC-D` §2 парсится и работает (включая `--`, `@files`, stdin, режимы text/json/rpc, коды 0/1/2) | табличные/интеграционные тесты |
| `AC-CLI-02` | JSON/RPC stdout — только JSONL; ошибки в stderr; корреляция RPC | тесты/примеры |
| `AC-CLI-03` | Подкоманды `config/run/auth/models/session/mcp/ext/pack/doctor` доступны, коды/справка корректны | тесты/`--help` golden |
| `AC-CLI-04` | `-h/--h` — короткий список опций (`flag`-стиль); `-help/--help/help` — полная английская справка (описание, команды, env, флаги, примеры) для `we` и подкоманд; длинные строки переносятся без обрезания; man-страницы RU+EN | golden-тесты справки/ширины, `make docs` |
| `AC-TUI-01` | Матрица pi→we по `SPEC-T` §2–6 и `REQ-TUI-001..029`, PTY/tmux-тесты (старт/доверие, ASCII-арт приветствие/секции [Context]/[Extensions]/[Skill]/версия/краткая справка, ввод/перенос/курсор, autocomplete+аргументы, markdown/thinking/tool/bash, структурированное общение вопрос/промежуточно/ответ с пустыми строками (`REQ-TUI-023`), стриминг/retry/компакция, очереди/pending-dock, скроллбар/поиск/навигация, селекторы/настройки/модели/сессии/дерево, автодополнение и справка для ВСЕХ команд TUI (`REQ-TUI-022`), интерактивные подсказки и общее меню доверия Approval/`/perm` (`REQ-TUI-026`), темы/токены/ANSI, resize/suspend/exit-output, UI-API расширений, явное содержимое строк футера в работе/вводе и `cost:` после `model:` при `Working` с проверкой ширины (`REQ-TUI-029`)), снимки/логи/координаты курсора, 0 необъяснённых отличий; TUI не хуже уровня pi | протокол `0001.tui-pi-parity.md`/`research/0005`/ревью |
| `AC-TUI-03` | Автотесты TUI: `make tui-tmux-check` (tmux 80x24, plain/ANSI/курсор, реестр `TUI-CHECKS.tsv` без дрейфа, артефакты `build/tui-tmux/report.json`), сравнение с pi, проверка жизненного цикла (resize/suspend/exit-output), SKILL `we-tui-testing`, протокол; 0 FAIL | харнесс/реестр/SKILL/протокол |
| `AC-E2E-001` | E2E-матрица: `go test ./e2e`/`make e2e-matrix-check` гоняет реальный исполняемый файл в изолированных каталогах с mock-провайдерами/MCP: CLI text/json/rpc, 4 API, ошибки без секретов, сессии/экспорт, @file/stdin, права/guard, redaction, trust, MCP, ext, субагент, TUI tmux, config/doctor; 0 FAIL, SKIP только с причиной | реестр `E2E-MATRIX.tsv`, `build/e2e/report.json`, протокол `0002.e2e-protocol.md` |
| `AC-EXT-01` | Пилот «расширение с одного промпта»: ≥12 задач (prompt/MCP/skill/Go/Lua/Python, RU/EN), ≥80% PASS (lint/load/вызов) | отчёт пилота/артефакты |
| `AC-COMPAT-001` | Матрица базовых функций/команд/расширений vs pi/opencode/codewhale (`doc/ai/quality/PARITY.tsv`): 0 необъяснённых/неклассифицированных строк (planned/accepted/out-of-scope с причиной) | `make parity`/отчёт |
| `AC-AGENT-01` | Субагент без явной модели использует текущую/родительскую, с явной `model` — заданную (в т.ч. другой API/провайдер); модель фиксируется в логе/сессии | тесты/протокол оркестрации |
| `AC-SEC-01` | Guardrails: `su`/`sudo`/`doas`/`pkexec`, деструктивные команды (`rm -rf ~/..`, `dd`/`mkfs`, `git reset --hard`/`push --force`), выход за workspace/symlink, защищённые/секретные пути, сеть/env-секреты, неразбираемый shell-синтаксис → запрет/подтверждение; тесты негативные | unit/integration тесты guard, отчёт |
| `AC-SEC-02` | Default `chat` без approver'а → deny; подтверждения `once`/`session`/`project`/`deny`; единый механизм `we perm` и TUI `/perm` (просмотр/выдача/отзыв/сброс/режим), хранение `~/.we/permissions.yaml` (JSON второй вариант; 0600, канонический путь, проектный `.we/` только сужает); `--full-access`/`--yolo` one-step даёт любые полномочия с предупреждением/записью; общее меню доверия `r`/`w`/`b` + `1/2/3/4`; для read/write — `c` (только точный ресурс запроса) или `a` (`**` — все файлы и подкаталоги безусловно в выбранной области); для bash — `bash *` (все команды, workspace и подкаталоги) | тесты/round-trip, протокол CLI↔TUI |
| `AC-SEC-04` | Директивы прав: `we perm read-all|all`, `allow|deny|revoke read-all|all` и `/perm read-all|all` раскрываются в правила `read/grep/find/ls` или всех встроенных инструментов с ресурсом `**` (файлы и подкаталоги) в области session/project/user; `mode read-all|all` и `--permission-mode read-all|all`, `/mode read-all|all`, `permission-mode: read-all|all` в файле конфигурации нормализуются к `ask`/`full-access`; `we config get/set/unset permission-mode` эквивалентен; guard hard-deny/managed policy сохраняются; неизвестные директивы отклоняются | unit/CLI/TUI/config-тесты, round-trip, протокол |
| `AC-SEC-03` | Маскирование/демаскирование по умолчанию: секреты/токены/пароли/ключи, логины, email, URL/домены, телефоны, ФИО, адреса, GPS, паспорт, СНИЛС (checksum), ИНН (checksum), карты (Luhn), банковские реквизиты (IBAN/БИК/счёт), username, абсолютные пути и пользовательские теги маскируются в исходящем запросе к LLM (вкл. system/историю/tool results/args) и восстанавливаются в ответе/перед tool calls; inline `#hide[...]` force-mask, `\#hide[...]` передаёт маркер буквально без разбора (авто-детекторы работают), `prefix/close/escape` и `redaction.style` настраиваются в файле конфигурации/CLI/TUI; vault не утекает в сессии/логи/экспорт; allowlist/отключение работают; Rust/JSON/шаблоны не ломаются | unit/core/config/cmd/TUI-тесты, preview, протокол `doc/ai/qa/0014.sensitive-data.md` |
| `AC-BUILD-002` | Версия `0.0.1` во всех артефактах; `make check` PASS (включая `idea-check`) | вывод check |
| `AC-OBS-01` | `--version` (версия+хеш), `we doctor`/логи без секретов, понятные ошибки | тесты/лог |
| `AC-DOC-01` | Руководство по эксплуатации (manual) RU+EN с приложением-справочником команд/опций, ссылки/структура/полнота; доки расширений RU+EN | `docs-i18n-check`, ревью |
| `AC-DOC-02` | Корневые `FEATURES.md`/`FEATURES.pdf`: краткий обоснованный перечень функций/изюминок/базовых возможностей/отличий из IDEA+SPEC, версия/ссылки, PDF с `FEATURES-SHA256` | `make check`, `make features-pdf` |
| `AC-DOC-03` | Глоссарий RU/EN (`doc/GLOSSARY.md`, заявлен в SPEC; правила `SPEC-P-glossary.md`) оформлен до первого среза: пары RU/EN, определения, синонимы, жаргонизмы чата и машинный блок; в нормативной/пользовательской документации нет запрещённых жаргонизмов; `make glossary-check` PASS (негативный самотест + скан) | `scripts/check-glossary.py --self-test`, `make glossary-check`, протокол `doc/ai/qa/0010.glossary.md` |
| `AC-DOC-04` | Корневой `FAQ.md` (RU/EN, один файл) — заявленный артефакт SPEC: вопросы по установке/zero-config, файлам конфигурации и управлению ими, провайдерам/моделям/секретам, правам/директивам, маскированию, сессиям, расширениям, диагностике, приватности и ссылкам; ответы соответствуют SPEC, без секретов/жаргонизмов, ссылки валидны | `check-scaffold.sh`, проверка ссылок, `make glossary-check`, ревью; протокол `doc/ai/qa/0013.faq.md` |
| `AC-UX-001` | Чистая машина → установка → мастер → базовый сценарий (облако+локально) → RU/EN → доступность/ошибки; чек-лист заполнен | протокол `doc/ai/qa` |
| `AC-PROC-020` | Уроки/шаблоны этапа переданы в `ai-rnd` (или «не требуется» с причиной), запись в логе/плане | ревью/запись |
| `AC-REL-001` | Сборка/архив/контрольные суммы/подпись/заметки; откат описан; тег после проверок | `make docs/checksums`, отчёт |

## 2. Матрица «REQ → AC → метод»

Заполняется в `SPEC-H`/`doc/ai/quality/EVIDENCE.tsv`; на этапе SPEC кода
нет — статус `PLANNED`; при реализации — `PASS/FAIL`.

## 3. Протокол приёмки

1. Автор/QA запускает `make check` и профильные тесты/протоколы.
2. Фиксируются команда, ревизия, окружение, результат, артефакты
   (`doc/ai/qa/NNNN.*`), отклонения с `D-*`/OPEN.
3. Самоприёмка агента запрещена; PASS без команды/артефакта не
   считается; TUI — tmux-снимки/логи/координаты курсора + сравнение с pi
   (`tui-tmux-check`, `TUI-CHECKS.tsv`, `0001.tui-pi-parity.md`).
4. Результат этапа — отчёт, обновление STATE/TODO/плана, коммит в
   `develop`, MR в `main` после решения Автора (`D-10`).

## 4. Критерий выхода 0.0.1

Выполнены `AC-ZERO-001`, `AC-CFG-01/02`, `AC-CLI-01..04`, `AC-TUI-01`,
`AC-SEC-01/02/03`,
`AC-BUILD-002`, `AC-DOC-03`, `AC-DOC-04`, `AC-UX-001`, `AC-EXT-01` (минимум prompt/MCP/skill +
один из Go/Lua/Python, цель — все), `AC-COMPAT-001` по согласованной
матрице, `AC-DOC-01`, `AC-PROC-020`, `AC-OBS-01`, `AC-REL-001`;
`make check`/тесты/пилоты зелёные; первая рабочая сборка пригодна для
эксплуатации и self-hosting.
