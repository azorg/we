## 2027-01-02 — PLAN-0133: техническое завершение

- [QA-0150](doc/ai/qa/0150.navigation-release.md): `03b091c3`, `6573977b`, `4000a449`; устранены нарушения лимитов и диагностики и холодное создание файлов. Матрица 2309/2309 на точном снимке. BUG-0210–0218 технически закрыты. Локально сверены 22 Lua-пакета, обновлён voice. Приёмка за Автором.

## 2027-01-02 — PLAN-0133: полный повтор языковой матрицы

- `plan133/rerun`, `6573977b`: [PLAN-0133](doc/ai/plans/0133.plan-navigation-output.md#10a-полный-повтор-языковой-матрицы-на-6573977b) §10a, [санитизированный JSON](doc/ai/qa/evidence/0133.language-final.json). 2308 PASS, 1 FAIL (`cold.no-store`), без BLOCKED; 10 провайдеров, 15 языковых идентификаторов, 41 суффикс. Все записи проверок совпали с историческими; тесты, приёмка и исходное свидетельство не менялись. Без коммита.

## 2027-01-02 (AI-ассистент) — BUG-0219: понятная подсказка при отсутствии `we-voice-helper`; BL-0009 в бэклоге

- Основание: жалоба Автора 2027-01-02 на сообщение `we say-test: we-voice-helper not found on PATH (install the voice extension helper)` при уже установленном помощнике; указание Автора «Оформи» по подсказкам `/say-select` при отсутствии голоса Piper и коротким именам голосов.
- Воспроизведение: `PATH=/usr/local/bin:/usr/bin:/bin we say-test` (и `we say-list`, `we say-select`, `we transcribe`) → старый текст, код 1; помощник лежит в `~/.local/bin` (туда его ставит `make install-lua-extensions`), но каталога нет в `PATH`.
- Исправление: общий `lookupVoiceHelper()` в `internal/cmd/voice.go` (используется в `voice.go`, `say.go`, `transcribe.go`): если `~/.local/bin/we-voice-helper` существует и исполняем — `we-voice-helper not found on PATH; found <path> - add <dir> to PATH`; иначе — `...; install it with "make install-lua-extensions" and add ~/.local/bin to PATH`. Автопоиск вне `PATH` не добавлен (`REQ-VOICE-001`).
- Документы: [BUG-0219](doc/ai/bugs/0219.voice-helper-missing-message.md) (ЗАКРЫТ, внутренний аудит в §0), [BL-0009](doc/ai/backlog/0009.voice-select-ux.md) (В ПЛАНАХ: подсказка при `voice_missing` и короткие имена в `/say-select`), `doc/ai/backlog/README.md` (сводка/индекс/журнал), `doc/ai/STATE.md`.
- Проверки: регресс `TestVoiceHelperMissingHint` FAIL до / PASS после (негативный контроль в отдельном `git worktree` на `HEAD`), обновлён `TestTranscribeHelperNotFound`; `go test ./internal/cmd -run 'TestSay|TestVoice|TestTranscribe|TestFlatVoice' -count=1` PASS; `go vet ./internal/cmd` — без замечаний; `make blanklines-check` PASS; `make check` PASS (SKIP: гейты `../ai-rnd`, tmux, lint/gosec/govulncheck); `make index` обновил `doc/ai/index/{PACKAGES,DOCS}.txt`; ручной прогон нового `we` с урезанным `PATH` (два случая: помощник найден в `~/.local/bin` и помощник отсутствует) — подсказки корректны. `make backlog-check`/`ai-docs-check`/`doc-ids-check` — SKIP без `../ai-rnd`; сводка и индекс бэклога обновлены вручную в формате генератора. Push не выполнялся (`D-07`); независимое ревью не проводилось.

## 2027-01-02 — PLAN-0133: подготовка изменений навигации

- [PLAN-0133](doc/ai/plans/0133.plan-navigation-output.md) — черновик, [AUDIT-0167](doc/ai/audit/0167.navigation-limit-audit.md): воспроизведены BUG-0214 и BUG-0215. Проверена фактическая выдача агента и отдельно синтетический контроль BigPC. Изменения продукта и SPEC не начинались.

## 2027-01-02 — RS-0075: оценка вариантов хранения

- [RS-0075](doc/ai/research/0075.index-product-decision.md): сохранение индекса опциональным, не архитектурное решение. Конкурентная проба ленивого кэша прошла для известных путей. RS-0074 v3: −52,6% байтов офлайн, на BigPC остановка до задач на контроле A; сравнительного результата нет.

## 2027-01-02 — RS-0074: отдельный нативный v2

- `rs74-live/v2`, `c9fae6ff`: [синтетическая проба](doc/ai/qa/evidence/0074.native-probe.json) воспроизвела блокировку v1: один нативный вызов с непустым видимым `content`. [Заморозка v2](bench/index-navigation/rs0074/live-v2-freeze.json) отдельная; v1, тесты, задачи, ключи и бюджеты не изменены. `python3 -B bench/index-navigation/rs0074/live_v2.py freeze …` и последующий `live` проверили три офлайн-набора (`mediator_test.py`, `live_test.py`, `live_v2_test.py`).
- [Живое свидетельство v2](doc/ai/qa/evidence/0074.live-v2.json): оба контроля 2/2 по паритету и ожидаемому пути; 3 из 16 итоговых записей сохранены, все `reply_budget`. Внешний лимит запуска 120 с завершил процесс; без повторов. Сырые ответы не сохранены, сервер не менялся. Без коммита.

## 2027-01-02 — RS-0074: счётчик токенов BigPC

- `rs74-host/probe`, `c9fae6ff`: [счётчик](bench/index-navigation/rs0074/token_counter.py) сверил три синтетических чата с `usage.prompt_tokens` (42/194/239, все разности 0); [свидетельство](doc/ai/qa/evidence/0074.tokenizer.json) связывает замер со снимком скрипта и проверенным бинарником. Запуск: `python3 -B bench/index-navigation/rs0074/token_counter.py --we bin/we-rs0072 --ssh-host "$BIGPC_ALIAS" --origin "$BIGPC_LOOPBACK_ORIGIN"`, только при эксклюзивном доступе. Проверены хеш скрипта, равенство счётчиков и 12 тестов посредника (`python3 -B bench/index-navigation/rs0074/mediator_test.py`). Продукт и SPEC не менялись; живой навигационной серии не было. Первый полный прогон `make check` остановился на устаревшей карте (`/tmp/we-rs0074-tokenizer-check.log`).

## 2027-01-02 — RS-0073 и RS-0074: контроль запуска и префлайт

- Резидентные B и D на 19 файлах: 600 обычных и 36 контрольных пар совпали по видимым полям MCP. При 10 запросах прежний порог экономии D не подтверждён, при 25 достигнут. Сверены массовые изменения B на синтетическом корпусе Go. Посредник RS-0074: 12 офлайн-тестов прошли, токенизатор диалога BigPC не подтверждён, генераций нет.

## 2027-01-02 — RS-0073 и RS-0074: кэши и проверочные задачи

- [RS-0073](doc/ai/research/0073.index-storage-tradeoffs.md): три офлайн-стенда и независимый пересчёт. Текстовый отбор пропускает нормализованное имя оператора; скорость F не сравнивается. [RS-0074](doc/ai/research/0074.navigation-agent-tasks.md): восемь задач и отрицательные контроли, без вызовов LLM. Продукт не менялся.

## 2027-01-01 UTC — RS-0071: межфайловые запросы и крупные файлы

- [RS-0071](doc/ai/research/0071.structural-navigation-value.md): 56 эквивалентных сравнений в семи блоках; тёплый индекс обгоняет повторный разбор, но не сессионный кэш без проверки свежести. Из 11 дополнительных файлов для карт допустимы шесть; независимый пересчёт и сверка якорей пяти исключений проведены. Решение об архитектуре не принималось.

## 2027-01-01 UTC — RS-0072: независимая выборка реальных файлов

- `rs71-rep/local`, `c6daa324` / Linux 7.3.11: 32/32 последовательных ответа от закреплённого BigPC `local-llm`, восемь файлов с обратным порядком AC/CA. A и C: 16/16 семантически и строго полных, 42/42 диапазона; парная медиана C: +16,7% токенов и +12,6% времени API+поиск. Исходный сигнал не воспроизведён, порог экономии не достигнут.
- [Протокол и команды](bench/index-navigation/rs0072/HOLDOUT.md), [заморозка](doc/ai/qa/evidence/0072.holdout-freeze.json), [измерения](doc/ai/qa/evidence/0072.holdout.json) (`283d2fcea99f2f20755329be1957c1a0fcd9e3a1a6703a9a4bf3b0ef82d6b976`): офлайн-пересчёт и три теста прошли. `make check` остановлен по лимиту запуска (`/tmp/we-rs0072-holdout-check.log`); без коммита. Прежние артефакты, продукт и SPEC не менялись.

## 2027-01-01 — RS-0072: локальный пилот BigPC

- По согласованию с координатором завершены 16/16 запросов с точным ID `local-llm`, веса неизвестны. В замороженной серии на `422cb59c` ветка C: 8/8 полных ответов против 6/8 в A (+25 п.п.); обе неудачи A — один файл Rust в двух порядках. В парах с двумя полными ответами C дороже по времени и токенам. Сигнал только для независимого повтора.
- Исходный заблокированный префлайт сохранён. Команды, отпечатки и ограничения — [протокол BigPC v1](doc/ai/qa/evidence/0072.bigpc-replay.md); [свидетельство](doc/ai/qa/evidence/0072.bigpc-live.json) проверено офлайн: заморозка, пин назначения, порядок всех 16 попыток, сводка и неизменность исходного артефакта. Продукт и SPEC не менялись; без коммита.

## 2027-01-01 — RS-0070: живой пилот полного Linux

- По разрешению Автора выполнена замороженная серия A/B на `4d54ffdf` штатным клиентом через настроенный маршрут `gpt-6.3-astra`: 24/24 завершены, 12/12 пар, 24/24 прошли проверку формата. Без подмены модели, повторного запуска ячеек, тайм-аутов или отбрасывания попыток. `idx` вызван один раз за 12 ячеек B; эффективность не установлена, независимая семантическая оценка ожидается.
- SHA-256 замороженных входов проверены перед запуском; 24/24 локальных preview с настроенным каталогом подтвердили паритет инструментов. Профили и хранилища раздельные, исходники только для чтения, каждый B прошёл `check`/`stats` до и после, исходные БД A5 не изменились. Штатная авторизация использовала исходное хранилище только для чтения; маршрут ограничен настроенным назначением. Сводка и метаданные без текстов ответов: `dist/rs-0070/live/astra-full-linux-01/run-01/{summary,runs}.json`, SHA-256 `runs.json`: `a59c64501eb01b81ad97247198bda9fe2ee74d52cd781e0fc638d4cab05110a6`.
- На точном снимке `4d54ffdf` прошли целевые тесты правил доступа, защиты путей и регистрации индексного инструмента (`go test ./internal/core ./internal/tools ./internal/cmd -run 'TestRun_PermissionRulesAllowAndDeny|Test_GuardSymlinkAndProtectedPaths|TestGuardSecretContentAndGitEnv|TestIdxToolRegisteredOnlyWithActiveProvider' -count=1`). Код продукта и SPEC не менялись.

## 2027-01-01 — Пользовательская установка Lua и голосов Piper

- `make install-lua-extensions` упаковывает Lua-расширения из рабочего дерева и устанавливает их штатным CLI; отдельно размещает помощник и пару проверенных моделей RU/EN. Выбор существующего диктора не меняется. Piper и системные зависимости остаются внешними.
- На базе `38bd97e1`: установка 22 пакетов в изолированный HOME, повтор без скачивания, синтез `we say --lang ru|en --out` в два PCM WAV. Артефакты прогона: `/tmp/we-lua-make-install.log`, `/tmp/we-lua-make-repeat.log`, `/tmp/we-lua-make.kyjLOicx/{ru,en}.wav`. `make scripts-check handbook-check index-check docs-i18n-check` проходит. Полный `make check` не завершился в лимите запуска (`/tmp/we-lua-make-full-check.log`, остановлен на fuzz-smoke). Повторный `make check` на базе `38bd97e1` — PASS (`/tmp/we-publish-lua-z3ned49v.log`); SKIP: `tui-width-check` (нет DISPLAY), `govulncheck-check` (не установлен govulncheck). Независимое ревью не проводилось.

## 2027-01-01 — RS-0070: живой пилот полного Linux

- [QA-0149](doc/ai/qa/0149.index-live-pilot.md): `gpt-6.3-astra`, все 24 A/B запуска завершены, обе ветки 12/12 по смыслу и формату, `idx` использован в 1/12 запусков B. Независимый пересчёт не подтвердил сигнал для расширения до 72 запусков. Итог по пяти вопросам — [RS-0070](doc/ai/research/0070.index-effectiveness-methodology.md) §14.

## 2027-01-01 — RS-0070: перепроверка опубликованного снимка

- [QA-0148](doc/ai/qa/0148.index-published-replay.md): на `4d54ffdf` тёплая матрица полного Linux 60/60, независимый повтор BUG-0210–0212 15/15 и конфигурационные проверки 30/30; обновления на исправленном снимке A4 — 13/13. Холодные A5/A6 завершились за 30:38,330 / 30:06,715 с побайтно совпавшими ответами `build`, `check`, `stats`; расширенная живая серия заблокирована до авторизации endpoint и бюджета.

## 2027-01-01 — Каталог рабочих документов и сверка готовности

- Режим 1: формы и передача работы по ai-rnd `eb67444`. Сохранены
  локальные требования к дефектам. Уточнены BL-0008 и PLAN-0131:
  условия не являются подтверждением, исполнение не начиналось.
  Продукт, контракты и пользовательская документация не менялись.

## 2027-01-01 — RS-0070: повтор Linux и исправления BUG-0210–0212

- [QA-0146](doc/ai/qa/0146.index-effectiveness-followup.md): A2 CLI на исходном снимке — 33:20,222, 64 985 файлов, 1 973 268 480 Б, наблюдавшиеся RSS/sidecar; A3 обнаружила потерю индексного тайм-аута в Lua-транзакции; наследование исправлено без повышения лимитов, A4 запущена. Эталон GNU grep по манифестам: редкий C и общий отрицательный запрос упёрлись в дедлайн.
- Исполнители `gpt-6.2-sol`, независимый разбор `gpt-6.3-astra`. Регрессы квоты, отсечки и значимых пробелов проходят; карточки открыты до неизменяемого финального гейта. Полный `make check` остановлен лимитом запуска после CLI/TUI PTY.

## 2027-01-01 — Независимая перепроверка BUG-0192 и BUG-0193

- Синтетические WAV, независимый повтор до исправлений и на `4512bd58`:
  подробности в §6/6a карточек. Исходные ограничения сохранены как история.
  Код, контракты и пользовательские документы не менялись.

## 2027-01-01 — RS-0070: текущий срез индексного поиска Go/Lua/C/Rust

- Ретроспектива и карта повторов — [RS-0070](doc/ai/research/0070.index-effectiveness-methodology.md) §13; результаты и ограничения — [QA-0145](doc/ai/qa/0145.index-effectiveness-current.md). Исполнители `gpt-6.2-sol`, независимый разбор `gpt-6.3-astra`; снимок продукта `4512bd58`.
- Полный `we` и размеченные фрагменты четырёх языков, независимый GNU grep, CLI/MCP, изменения содержимого, 200k и 12 живых A/B/C ячеек. Выигрыш агента не подтверждён; оглавления и владельцы полезны. Полная повторная серия Linux не закрыта.
- [BUG-0210](doc/ai/bugs/0210.index-quota-preservation.md), [BUG-0211](doc/ai/bugs/0211.index-false-capped-truncation.md), [BUG-0212](doc/ai/bugs/0212.index-refs-whitespace.md) — открыты; код продукта, SPEC и пороги не менялись.

## 2027-01-01 — Закрытие BUG-0196..BUG-0209: контроль, два круга ревью, остатков нет

- Итог: все 14 дефектов индексных провайдеров ЗАКРЫТЫ; независимая перепроверка `gpt-6.3-astra` — первый круг 6 PASS / 6 FAIL (находки), второй круг 6/6 PASS, BUG-0208 и BUG-0209 — PASS; протокол [QA-0144](doc/ai/qa/0144.index-provider-defects-closure.md), записи ревью `doc/ai/quality/AGENT-REVIEW-0196-0207.md` и `AGENT-REVIEW-0208-0209.md`; `REQ-IDX-008` и `AC-IDX-009` — `PASS` (`TRACE.tsv` перегенерирован).
- Второй круг (находки ревьюера, исправлены `gpt-6.2-sol`, коммит `a601c3f1`): js-ts IIFE больше не даёт `func`, парные JSX/TSX-теги не дают ложный `partial`; go generic-ограничения с ведущей `*` (`[T *int,]`) сохраняют методы интерфейса; csharp контекстное `record` не создаёт ложную запись (`using record = …`, `public record Value = 3`); kotlin многострочное делегирование конструктора сохраняет диапазон; токен расширения допускает `+` (`^[a-z0-9+]{1,16}$`) в `pkg/ext/index.go`, `internal/idxsvc/validate.go`, `internal/idxbroker/walk.go` — `index-c-family` объявляет `h++` и `c++` (координатор, `D-332`, `SPEC-D` §5.1).
- BUG-0208/BUG-0209 (коммит `cba9b7d5`): `owner` в `idxsvc.Record` (`json:"owner,omitempty"`), в `RECORD_COLUMNS` и `to_records` всех провайдеров, в JSON-снимке и MCP, участвует в дедупликации, валидируется и редактируется; текстовый вывод `sym`/`file` не меняется (`SPEC-D` §2.4d); табличный тест `TestExtIndexProviderPartialAndFalsePositives`, корпуса `internal/cmd/testdata/index-<lang>/` с ручной разметкой у всех десяти провайдеров, Lua-регрессы `partial` и ложных совпадений; попутно исправлены заголовки Markdown внутри HTML-комментариев (`index-docs`).
- Решения: `D-332` (вывод `owner`, `+` в токене расширения). Документы: карточки `BUG-0196..0209` (статус `ЗАКРЫТ`, §6a, §9 «Остатка нет»), `doc/SPEC/{SPEC-D-interfaces.md,TRACE-MAP.tsv,TRACE.tsv}`, `doc/ai/STATE.md`, `QA-0144`, `DECISIONS.md`, индексы `doc/ai/index/*`.
- Гейты: `make lua-test` (213 PASS), `make lua-check`, `go test ./pkg/ext ./internal/idxsvc ./internal/idxbroker`, `go test ./internal/cmd -run 'TestExtIndex|TestIdx'`, `make blanklines-check`, `make check` — PASS (см. журнал финального прогона). Push выполнен по указанию Автора (`D-07`); приёмка — за Автором.

## 2027-01-01 — Контроль закрытия BUG-0196..0209 субагентами (gpt-6.2-sol / gpt-6.3-astra)

- Основание: указание Автора «Бери на контроль. Поручай работу по закрытию дефектов и последующему контролю СУБАГЕНТАМ с использованием LLM gpt-6.2-sol (исполнитель), gpt-6.3-astra (проверяющий). Сам контролирую ПОЛНОЕ закрытие работ БЕЗ остатков»; также «При закрытии каждого дефекта и по мере выполнения полезной работы делай git commit && push».
- Исполнители `gpt-6.2-sol` (5 субагентов, коммиты `e341073b`, `cba9b7d5`, `a601c3f1`): закрыты 12 дефектов анализаторов BUG-0196..0207 (js-ts namespace/функциональные выражения/расширения, lua `= function`, bash-префиксы, go методы интерфейсов, csharp enum/struct/record/delegate, rust type/const/static/union/macro, docs `.markdown/.mdx` + man 2/4/6/9, python `.pyi`, c-family `.hh/.hxx/.h++/.c++`, kotlin `constructor`/`init`), BUG-0208 (`owner` в `idxsvc.Record`, SQL-выборках всех провайдеров, JSON/MCP, дедупликация, SPEC-D §2.4d) и BUG-0209 (табличный тест `TestExtIndexProviderPartialAndFalsePositives`, 9 корпусов `internal/cmd/testdata/index-*`, Lua-регрессы `partial`/ложных совпадений; попутно исправлены заголовки Markdown внутри HTML-комментариев). Решения координатора: `owner` выводится наружу (расширение контракта), токен расширения допускает `+` (`^[a-z0-9+]{1,16}$` в `pkg/ext`, `idxsvc`, `idxbroker`).
- Проверяющий `gpt-6.3-astra` (независимое ревью, ревизия `e341073b`): PASS 6 (`BUG-0196`, `BUG-0199`, `BUG-0200`, `BUG-0203`, `BUG-0204`, `BUG-0205`), FAIL 6 с находками (`BUG-0197` IIFE даёт ложный `func`; `BUG-0198` парные JSX-теги дают ложный `partial`; `BUG-0201` ограничение `*int` в generic-интерфейсе теряет методы; `BUG-0202` `using record = …`/поле `record Value = 3` дают ложный `record`; `BUG-0206` `.h++` не объявлен и запрещён валидатором; `BUG-0207` многострочное делегирование конструктора обрезает диапазон). Запись — `doc/ai/quality/AGENT-REVIEW-0196-0207.md`, §6a в карточках.
- Второй круг исполнителя `gpt-6.2-sol`: все шесть находок исправлены с регрессами и evidence `020N.after.txt`, валидатор токена расширения расширен на `+` (координатор — `pkg/ext/index.go` + SPEC-D); `go test ./pkg/ext ./internal/idxsvc ./internal/idxbroker`, `go test ./internal/cmd -run 'TestExtIndex|TestIdx'`, `make lua-test` (213 PASS), `make blanklines-check` — PASS. Коммит `a601c3f1`, push выполнен.
- Блокер: в ходе повторной перепроверки прокси `cliproxy` (`https://192.168.194.183:8317`) перестал быть доступен (timeout; `vpn0` DOWN, маршрут через Wi-Fi сети не даёт ответа) — субагенты `gpt-6.3-astra` и `gpt-6.2-sol` недоступны. Осталось: повторная перепроверка `gpt-6.3-astra` шести карточек и первое ревью BUG-0208/BUG-0209, перевод статусов в ЗАКРЫТ, обновление `STATE`/`TRACE`/`DECISIONS`/`QA` и финальный `make check`. Статусы карточек сейчас: 6 ЗАКРЫТ, 8 ТРЕБУЕТ_ПЕРЕПРОВЕРКИ.

## 2027-01-01 — Голосовой этап в дорожной карте

- В `ROADMAP.md` добавлен этап 2026-12-27 — 2027-01-01: план и пробы (`cb0d7236`), реализация (`c85523fe`, `c55d34d6`), вливание последних исправлений (`1573cda9`). Снимки справочника обновлены через `make handbook`; `make handbook-check` прошёл. `make index-check` обнаружил неактуальные карты в общем рабочем дереве; карты не перегенерировались из-за параллельных правок.

## 2027-01-01 — Дефекты девяти эталонных index-провайдеров заведены как BUG-0196..BUG-0209

- Основание: указание Автора «Заводи как BUG по всем языковым провайдерам» после прогона всех десяти `extensions/index-*` на фикстурах «обычный/сложный/ложные совпадения/неполный» (вопрос Автора «мы в расширениях индексного поиска что-то упустили?»).
- Проба: одна временная обвязка (удалена) и затем воспроизведение через CLI `bin/we idx build`/`we idx export --json`/`we idx file` на `/tmp/bugs/ws` (14 файлов: `ns.ts`, `fexpr.js`, `App.tsx`, `lua_assign.lua`, `bash_prefix.sh`, `go_interface.go`, `cs_types.cs`, `rs_items.rs`, `GUIDE.markdown`, `tool.2`, `stub.pyi`, `geom.hh`, `util.hxx`, `Service.kt`); транскрипт — `doc/ai/qa/evidence/0196.index-provider-outline-probe.txt`, ревизия `d3821678`.
- Заведено 14 дефектов (все ОТКРЫТЫ, исправления не выполнялись): BUG-0196 (js-ts: TS `namespace` и всё внутри теряются, P1); BUG-0197 (js-ts: функциональные выражения и `#name`-методы, P2); BUG-0198 (js-ts: `.tsx/.jsx/.mts/.cts` не сканируются); BUG-0199 (lua: `M.f = function()`); BUG-0200 (bash: `export`/`readonly`/`local`-присваивания); BUG-0201 (go: методы интерфейса); BUG-0202 (csharp: `enum`/`struct`/`record`/`delegate`, явно отброшены в `declaration`); BUG-0203 (rust: `type`/`const`/`static`/`union`/`macro_rules!`, `item_kinds`); BUG-0204 (docs: `.markdown/.mdx`, man-секции 2/4/6); BUG-0205 (python: `.pyi`); BUG-0206 (c-family: `.hh/.hxx`); BUG-0207 (kotlin: `constructor`/`init`); BUG-0208 (все провайдеры: `owner` считается и пишется в БД, но `RECORD_COLUMNS`/`idxsvc.Record`/вывод его не несут — правка контракта, ответственность Автора, P1); BUG-0209 (тесты: `partial`-регрессы есть только у docs/go/rust/kotlin, ложные объявления проверяет только корпус Kotlin).
- Документы: 14 карточек `doc/ai/bugs/0196..0209.*.md`, evidence-транскрипт, строка в `doc/ai/STATE.md`; `doc/SPEC/TRACE-MAP.tsv` — `REQ-IDX-008` и `AC-IDX-009` переведены в `PARTIAL` со ссылкой на дефекты (перегенерирован `TRACE.tsv`: PARTIAL 10, PASS 400).
- Проверки: `make doc-ids-check` (files=816, findings=0), `make ai-docs-check` (findings=0), `make blanklines-check`, `make trace-check`, `make scaffold-check` PASS. Push не выполнялся (`D-07`).

## 2027-01-01 — Устранение остатков Kotlin: корпус, IDEA/FEATURES, PDF, мёртвая копия

- Основание: указание Автора «Устраняй остатки» после переноса пилота Kotlin в эталонный провайдер (`c3509a24`).
- Размеченный корпус (`AC-IDX-009` для Kotlin): `internal/cmd/testdata/index-kotlin/{Ordinary.kt,Nested.kt,Comments.kt,Open.kt,expected.tsv}` — 4 файла (обычный, сложный, ложные совпадения, неполный ввод) и ручная разметка 39 записей (путь, вид, имя, строки); тест `TestExtIndexKotlinCorpus` сверяет экспорт фасада с эталоном (дубли и ложные объявления не допускаются), затем добавляет `Open.kt` и требует `partial` на `build` и fail-closed на `sym`. Мутационная проверка: `area 23 25` → `area 23 24` даёт FAIL `corpus outline mismatch`, после восстановления PASS. В Lua-тест добавлены владельцы вложенных объявлений (`Inner`/`Outer`), т.к. `owner` не выходит в проводную запись фасада. Протокол — [QA-0143](doc/ai/qa/0143.kotlin-index-corpus.md); трассировка (`REQ-IDX-008`, `REQ-IDX-009` в TRACE-MAP → `TestExtIndexKotlinCorpus`), `STATE`, `BL-0007`, `extensions/index-kotlin/doc.lua` + README.
- Устаревшие документы: `IDEA.md` §1.11 и `FEATURES.md` (раздел сравнения) переписаны под фактическую архитектуру — индексацию поставляют расширения-провайдеры (`extensions/index-*`), языка Kotlin — `index-kotlin`; прежние `~/.we/ext-idx/idx-*.lua` упомянуты только как история (`D-289`, механизм удалён `D-316`). `IDEA.pdf` и `FEATURES.pdf` пересобраны; handbook перегенерирован.
- Вёрстка PDF: `tools/build_idea_pdf.py` (`mark_wide_tables`) теперь помечает классом `wide` любую таблицу с длинным код-токеном (>24 знаков), а не только начиная с 4 колонок: установленный на хосте WeasyPrint 62.3 выводил 3-колоночные таблицы `FEATURES.md` за правое поле на 52,7 pt (воспроизводилось и на HEAD, и на `FEATURES.md` без моих правок). Проверено на 62.3 (`make features-pdf`/`idea-pdf` + `scaffold-check`: layout ok, 192/132 переносимых фрагмента) и на 70.0 (layout ok, 191/132); без `PYTHONPATH`-хаков `make features-pdf` теперь проходит на хосте.
- Мёртвая копия вне git удалена: `~/.we/ext-idx/idx-kotlin.lua` и пустой каталог `~/.we/ext-idx`.
- Проверки: `go run ./tools/luatest extensions/index-kotlin` PASS; `go test ./internal/cmd -run 'TestExtIndex|TestIdx|TestIndexLang' -count=1` PASS; `make lua-check lua-readme-check readme-check blanklines-check handbook-check trace-check index-check docs-i18n-check scaffold-check secdev-check code-docrefs doc-ids-check ai-docs-check` PASS.
- Остаток: пофайловый размеченный корпус `AC-IDX-009` для остальных девяти форматов отсутствует (в TRACE-MAP критерий закрыт интеграционными тестами и замерами) — вне объёма этой правки, на решение Автора. Push не выполнялся (`D-07`).

## 2027-01-01 — Kotlin как эталонный index-провайдер `extensions/index-kotlin`

- Основание: вопрос Автора «Почему [ext-idx/idx-kotlin.lua] оказался отдельно от других расширений?»; выбор Автора — вариант 1: перенести пилот в нормальный провайдер `extensions/index-kotlin/` (механизм `~/.we/ext-idx/idx-*.lua` удалён вместе с `internal/ext-idx` в `f9732529`, D-316, и файл оставался осиротевшим).
- Провайдер: `extensions/index-kotlin/{manifest.yaml,main.lua,store.lua,doc.lua,main_test.lua,README.md,README.txt}` — `provides.index` id `kotlin`, contract 1, языки `kotlin` (`kt`, `kts`), виды `class`, `interface`, `object`, `enum`, `func`, `property`, `typealias`, `ref`, действия `build`, `query`, `status`; `store.lua` — общая копия приватного SQL-слоя, анализатор встроен в `main.lua` (как у остальных эталонных провайдеров).
- Анализатор: перенесён из `ext-idx/idx-kotlin.lua` (файл удалён, `git rm`) и исправлен по трём дефектам, найденным прогоном на реальных конструкциях Kotlin: (1) классы без тела (`data class User(...)`, `sealed class Base`, `class Impl : Base()`) терялись и помечали файл `partial` — теперь заголовок завершается в строке, где скобки сбалансированы, а тело подхватывается, если `{` идёт в той же или следующей непустой строке; (2) функции-расширения `fun <T> List<T>.second()` давали имя `List` — теперь имя берётся из последнего идентификатора заголовка; (3) фигурные скобки внутри круглых/квадратных скобок (лямбда по умолчанию `= {}`) больше не привязываются к телу объявления.
- Тесты: `extensions/index-kotlin/main_test.lua` (`Test_Kotlin_Classify`, `Test_Kotlin_LinesAndRows`, `Test_Kotlin_Declarations`, `Test_Kotlin_RegistryGating`) — `go run ./tools/luatest extensions/index-kotlin` PASS; Go: `TestExtIndexLanguages/index-kotlin` (build, sym, search, file, refs, stats, fresh check) и `TestExtIndexKotlinPartial` (незакрытый класс: `build` → `partial`, `sym` fail-closed, `refs` помечен `partial`, после исправления — полная сборка и `fresh`) — PASS.
- Документация: `doc/manual/extension-user-guide.{ru,en}.md` — раздел `index-kotlin`; handbook перегенерирован (`make handbook`); `doc/SPEC/SPEC.md` `REQ-IDX-008` — Kotlin в перечне языков; `doc/SPEC/TRACE-MAP.tsv` (`REQ-IDX-008`, `REQ-IDX-020`: 10 эталонных провайдеров) и перегенерированный `TRACE.tsv`; `doc/ai/adr/0090-...` — статус «частично устарело» и раздел «Обновление»; `doc/ai/backlog/0007`, `doc/ai/STATE.md`; карты `doc/ai/index/*` перегенерированы (`make index`).
- Гейты: `make lua-check lua-readme-check readme-check blanklines-check handbook-check trace-check index-check docs-i18n-check scaffold-check secdev-check code-docrefs` PASS; `go build ./...`, `go vet` PASS; `go test ./internal/cmd -run 'TestExtIndex|TestIdx|TestIndexLang' -count=1` PASS. `FEATURES.pdf` пересобран через WeasyPrint 70.0 (`pip install --target /tmp/wp70 weasyprint==70.0`): установленный на хосте WeasyPrint 62.3 выводит широкие таблицы за правое поле (52,7 pt) даже из `FEATURES.md` HEAD; прежний `FEATURES.pdf` в репозитории также собран 70.0. Попутно `make lua-readme` перегенерировал `README.txt` всех расширений под незакоммиченное изменение `internal/luadoc` (убрана строка-заголовок «Generated by luadoc»).
- Остаток: `AC-IDX-009` (корпус ≥4 файлов на формат) для Kotlin не размечен и не измерен — критерий приёмки не расширялся; в установленной `~/.we/ext-idx/idx-kotlin.lua` осталась мёртвая пользовательская копия (вне git), её можно удалить; устаревшие упоминания `~/.we/ext-idx` остались в `IDEA.md` и `FEATURES.md` (раздел про ограничения индекса) — правка IDEA.md требует пересборки IDEA.pdf, вынесено отдельно. Push не выполнялся (`D-07`); коммит не делался — в дереве есть незакоммиченные изменения предыдущей сессии.

## 2027-01-01 — Многофайловые Lua-расширения (песочный `require`) и вынос SQL-слоя index-провайдеров

- Основание: указание Автора «Пожем пойти по длинному пути: 1. Многофайловость lua расширений. 2. Вынос SQL слоя в отдельные файлы».
- Песочный загрузчик: новый пакет `internal/luaload` — `require(name)` резолвит только внутри каталога расширения через `os.Root`, только regular-файлы (симлинк, каталог, не-regular отклоняются), имя относительное `[A-Za-z0-9_-]`/`/` с необязательным `.lua`; лимиты 1 МиБ на модуль, 4 МиБ суммарно, 64 модуля, глубина 8; цикл — ошибка; модуль с `nil` даёт `true`; успешные модули кэшируются на VM, ошибка загрузки/разбора/выполнения не кэшируется; покрытие 94.6 %.
- Хост и харнесс: `require` регистрируется в `pkg/ext` (`LuaOptions.MaxModuleBytes/MaxTotalBytes/MaxModules/MaxModuleDepth`), `os/io/package/dofile/loadfile/load/loadstring/module/collectgarbage/newproxy` остаются удалёнными; тот же загрузчик установлен в `tools/luatest`.
- SQL-слой: у всех девяти `extensions/index-*` появился `store.lua` (схема, все SQL-операторы, транзакции, страничные запросы, счётчики, `publish`), `main.lua` содержит анализ, брокер рабочей области, дифф и контракт `build/query/status`. Прямых `db:exec`/`db:query`/`tx:exec`/`db:transaction` в `main.lua` не осталось (0 вхождений SQL ×9); батчи `INSERT_ROWS=12`, `PAGE_ROWS=5000`, `FILE_BATCH=40` и границы транзакций сохранены; DDL и контракт `we.index` не менялись. У `index-docs` схема с `level` без `line`/`owner`, у `index-go` — с `pkg`; семь остальных побайтово совпадают вне вариантов.
- Требования и трассировка: `REQ-EXT-075` (SPEC-D §5.9, SPEC.md), `AC-EXT-28` (SPEC-Q), `require` в инвентаре SPEC-X/скила/handbook, строки `REQ-EXT-075`/`AC-EXT-28` в SPEC-H и TRACE-MAP, `TRACE.tsv` перегенерирован.
- Тесты: `internal/luaload` (`TestValidateModuleName`, `TestOptionsNormalize`, `TestInstallRequiresDirectory`, `TestRequireLoadsAndCaches`, `TestRequireRejectsBadNames`, `TestRequireMissingModule`, `TestRequireRefusesSymlinkAndDirectory`, `TestRequireLimits`, `TestRequireDetectsCycles`, `TestRequirePropagatesModuleErrors`, `TestRequireDoesNotExposeFilesystem`, `TestRequireIsolationBetweenStates`); `pkg/ext` (`TestLuaRuntimeRequireModules`, `TestLuaRuntimeRequireReloadReloadsModules`, `TestLuaRuntimeRequireRefusesEscapeAndMissing`, `TestLuaRuntimeRequireLimits`); `tools/luatest` (`TestRequireModules`); Go-копировальщики расширений берут все `.lua`-модули (`internal/cmd/ext_index_copy_test.go`).
- Проверки и замер: `go test ./internal/luaload ./pkg/ext ./tools/luatest -count=1` PASS; `make lua-test` PASS (все 9 провайдеров); `go test ./internal/cmd -run 'TestExtIndex|TestIdxFacade|TestIndexLang' -count=1` PASS; `make lua-readme-check`/`lua-skill-check`/`lua-api-check`/`handbook-check`/`trace-check` PASS. Замер `TestExtIndexMeasurePerf` (фикстура 200k строк, 3 повтора до/после на `/tmp/we-baseline` `d19270a0`): build 1.353 с → 1.342 с (в пределах разброса), query_p95 135 → 133 мс, счётчики `files=120 records=1060 db_bytes=184320 partial=false` идентичны.
- Документы: [ADR-0095](doc/ai/adr/0095-lua-multifile-require.md), [PLAN-0132](doc/ai/plans/0132.plan-lua-multifile-and-sql-layer.md), [QA-0142](doc/ai/qa/0142.lua-multifile-sql-layer.md), `D-331`, `REQ-EXT-075`, `AC-EXT-28`, `doc/SPEC/{SPEC-D-interfaces.md,SPEC-X-lua-api.md,SPEC-Q-acceptance.md,SPEC-H-traceability.md,TRACE-MAP.tsv,TRACE.tsv}`, `.agents/skills/we-ext-lua/SKILL.md`, `doc/manual/extensions.{ru,en}.md`, `doc/handbook/**` (перегенерирован), `extensions/index-*/{store.lua,main.lua,README.md,README.txt}`, `doc/ai/plans/README.md`, `doc/ai/STATE.md`. Push не выполнялся (`D-07`); приёмка — за Автором.

## 2027-01-01 — Исследование эффективности индекса на Linux: методика (RS-0070)

- Основание: указание Автора провести исследование эффективности индексного поиска на примере `~/work/linux/` после выноса индексации в расширения; сначала разработать методику.
- Документ: [RS-0070](doc/ai/research/0070.index-effectiveness-methodology.md) — статус ПРЕДЛОЖЕНО, прогоны не выполнялись. Учтены отличия новой архитектуры: провайдеры-расширения и изолированный `WE_AGENT_DIR` (в B нельзя `--no-extensions`), приватное хранилище и квота, цена проверки свежести (скан+`sha256`) в каждом запросе, дорогая холодная сборка, Lua-анализаторы, покрытие языков Linux (`.rst`/`.S`/Kbuild не покрыты), семантика `sym`/`search`/`refs`/`file`, CLI против in-process инструмента.
- Методика: серии A (холодная сборка/ресурсы), B (тёплые запросы, свежесть, сравнение с GNU grep и независимая проверка), C (свежесть/обновление на копии), D (опциональные агентские задачи A/B/C с критерием PLAN-0127 §3 и слепой оценкой); критерии корректности до сравнения скорости, критерии остановки, угрозы достоверности, вопросы Автору и черновик воспроизводимости.
- Гейты: `make doc-ids-check` (findings=0), `make ai-docs-check` (documents with findings: 0), `make blanklines-check` PASS. Push не выполнялся (`D-07`).

## 2027-01-01 — BUG-0195 (возврат на доработку): `@`-дополнение путей с `~`

- Основание: сообщение Автора «Возвращаю BYG-0195 на доработку. При использовании символа ~ автодополнение работает НЕ правильно. Пример: `~/work/li[TAB]`».
- Дефект [BUG-0195](doc/ai/bugs/0195.at-directory-completion-parity.md) возвращён и повторно ЗАКРЫТ: при рабочем каталоге `we` ввод `@~/work/li` + `Tab` не менял текст и не показывал меню (`computeAtCompletions` → пусто), тогда как `/cd ~/work/li` + `Tab` давал `~/work/linux/`. Первопричина: `walkAtEntries` (`internal/tui/at_search.go`) вызывал `filepath.WalkDir(root, …)`, а `WalkDir` читает сам корень через `Lstat` — корень-символическая ссылка (`~/work` → `azbackup/2026/work`) не считался каталогом, обход давал 0 записей (в минимальном каталоге без ссылок прежний регресс и `UI-111` проходили).
- Исправление: корень обхода разыменовывается `filepath.EvalSymlinks`, относительные пути считаются от разрешённого пути, отображаемый префикс (`~/…`, абсолютный путь) сохраняется как набран; символические ссылки внутри подкаталогов не разыменовываются — паритет с `/cd` (`os.ReadDir`).
- Проверки: регресс `TestAtCompletionTildeSymlinkedRootParityWithCD` (`~/work` — ссылка, конкурирующие `license.txt` и `nested/light.txt`) FAIL до правки → PASS после; `go test ./internal/tui -count=1` PASS; tmux 80x24 `UI-112` PASS (`UI-111` PASS); сверка 327 префиксов каталогов `~/work` (`@` против `/cd`) — 0 расхождений по каталогам.
- Решение: `D-330`; документы: `REQ-TUI-048` (разыменование корня поиска `@`-токена), `AC-TUI-09`, `doc/manual/manual.{ru,en}.md`, handbook (перегенерирован), `doc/ai/qa/TUI-CHECKS.tsv` (`UI-112`), `scripts/tui-tmux-test.py`, `doc/ai/STATE.md`. Остаток: `@~/work` + `Tab` без завершающей `/` не добавляет `/` каталогу-ссылке — как и `/cd ~/work`; вынесено в остаток `BUG-0195` §13.8. Push не выполнялся (`D-07`).

## 2027-01-01 — BUG-0195: `@`-дополнение каталога теперь с паритетом `/cd`

- Основание: сообщение Автора «для /cd я могу выбирать каталог с использованием автодополнения с TAB. Но для @ это не работает так же. Я ожидал паритета работы автодополнения, но его нет. Что-то сломано. Пример `@doc/ai/a[TAB]` — не работает».
- Дефект [BUG-0195](doc/ai/bugs/0195.at-directory-completion-parity.md) ЗАКРЫТ: `computeAtCompletions` (`internal/tui/at_search.go`) считал `Tab`-префикс по basename всех рекурсивных совпадений, и файлы/вложенные совпадения блокировали дополнение каталога. До правки: `@doc/ai/au` → `@doc/ai/audit` (без `/`), `@doc/ai/d`, `@doc/ai/p`, `@doc/ai/l`, `@doc/ai/qa/e` не менялись, тогда как `/cd` дополнял их до `…/` (14 расхождений из 83 проб по каталогам `doc/ai`). После: приоритет непосредственных подкаталогов введённого каталога для `tabToken` (единственный — полным значением с `/`, несколько — общим префиксом имён; `@doc/ai/a` при `adr/`+`audit/` остаётся, как `/cd`); файлы и вложенные совпадения остаются в меню и доступны стрелками + `Tab`; `@doc/C` → `@doc/CO` сохранено; сверка 83 проб — 0 расхождений с `/cd`.
- Решение: `D-329`; уточнены `REQ-TUI-048`, `REQ-TUI-024`, `AC-TUI-09`, `SPEC-T` §5.2, `doc/manual/manual.{ru,en}.md`, handbook; регресс `TestAtCompletionTabDirectDirectoryParityWithCD` (`internal/tui/at_search_test.go`), tmux-чек `UI-111` (`scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`).
- Проверки: `go test ./internal/tui -run 'TestAtCompletion' -count=1` PASS; `go test ./internal/tui -count=1` PASS; tmux 80x24: `@doc/ai/au[TAB]` → `@doc/ai/audit/`, `@doc/ai/d[TAB]` → `@doc/ai/debt/`, `/cd doc/ai/a[TAB]` и `@doc/ai/a[TAB]` остаются на `a`; гейты — см. журнал сессии. Push не выполнялся (`D-07`).

## 2026-12-31 — Голос, остатки PLAN-0122/PLAN-0129: QA-0141, BUG-0193 и BUG-0194

- Основание: указание Автора «остатки закрыть; действуй сам, у тебя есть динамик и микрофон, мне нужны только отчёты»; сессия `we-voice-accept`; `BL-0005`, `BL-0006`, [PLAN-0122](doc/ai/plans/0122.plan-voice.md), [PLAN-0129](doc/ai/plans/0129.plan-voice-documents.md).
- Протокол: [QA-0141](doc/ai/qa/0141.voice-acceptance-leftovers.md) — живые пробы на устройстве (петля «Piper RU → динамик → микрофон»), tmux 100×30 и 80×24, длинная запись 260 с, стресс 100 циклов по файлу и по устройству, `SIGKILL` без сирот, `we say-select`, EN TTS→STT, `--lang mixed`, `parec`-монитор приёмника, чистый профиль без `~/.we`; WER короткой живой записи 7,1 % (14 слов, 1 правка).
- Дефекты закрыты: [BUG-0193](doc/ai/bugs/0193.voice-meter-dc-offset.md) — `level` считала RMS с DC-смещением (+6900 у микрофона хоста) и показывала −13 dBFS на тишине; исправлено на AC-RMS, регресс в `--self-test` (`dc-probe-before.txt` → `dc-probe-after.txt`); [BUG-0194](doc/ai/bugs/0194.voice-selftest-marker-race.md) — неатомарная запись маркеров фикстурами давала редкий ложный FAIL `--self-test`; исправлено (`.tmp` + `os.replace`), 30/30 прогонов.
- Код: `extensions/voice/voice_helper.py` (`level`, фикстуры `tts_test`/`stt_test`/`transcribe_test`, регресс `self_test`).
- Трассировка: `REQ-VOICE-004/005/007/008/009/010` и `AC-VOICE-04/05/07/08/09/10` → `PASS`; `REQ-VOICE-001/002/003/006` и `AC-VOICE-01/02/03/06` → `PARTIAL` (слепое прослушивание человеком, чистая установка Debian/Arch, живая речь > 240 с, Windows — `BL-0008`).
- Проверки: `python3 -B extensions/voice/voice_helper.py --self-test` (30/30 PASS), `go run ./tools/luatest extensions/voice` (54 PASS), `go test ./internal/cmd -run 'TestTranscribe|TestSay|TestVoice' -count=1` (ok), `ai-docs-check` (0 находок), `trace-check` (425 строк).

## 2026-12-31 — PLAN-0129 / BL-0006: закрытие по приёмке Автора

- Основание: ответ Автора «Закрывай»; `D-328`, [PLAN-0129](doc/ai/plans/0129.plan-voice-documents.md), [QA-0140](doc/ai/qa/0140.plan-0129-voice-documents.md).
- Закрыто: `PLAN-0129` — ВЫПОЛНЕНО (приёмка Автором 2026-12-31), `BL-0006` — РЕАЛИЗОВАНО, `REQ-VOICE-011`/`AC-VOICE-11` — `PASS` в `TRACE-MAP.tsv`/`TRACE.tsv`, `BUG-0192` закрыт (фикс `123bd297`). Остатки `PARTIAL` вне закрытия: живая запись > 240 с, прослушивание длинного WAV слушателем, эталон WER на живой речи, нативная Windows.
- Документы: `doc/ai/backlog/0006.voice-documents.md` (статус, доказательство, история), `doc/ai/backlog/README.md` (реестр), `doc/ai/plans/0129.plan-voice-documents.md`, `doc/ai/plans/README.md`, `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`, `doc/ai/quality/DECISIONS.md` (`D-328` закрытие), `doc/ai/qa/0140.plan-0129-voice-documents.md` (§4d, §7), `doc/ai/STATE.md`, `AGENT-LOG.md`; карты индекса перегенерированы.
- Проверки: `ai-docs-check`, `backlog-check`, `doc-ids-check`, `trace-check`, `index-check` — PASS; push в `develop` — по указанию Автора в этой сессии.

## 2026-12-31 — PLAN-0129: совместная живая приёмка с Автором, BUG-0192 (WAV после Ctrl+C)

- Основание: указание Автора провести приёмку совместно (Автор записывает с микрофона, агент выполняет команды); `PLAN-0129`, `REQ-VOICE-011`, `AC-VOICE-11`.
- Живая приёмка (`/tmp/accept/`, протокол [QA-0140](doc/ai/qa/0140.plan-0129-voice-documents.md) §4b–4c): короткая запись `short-ru.wav` (10,375 с, 16 кГц mono, mean −12.9 dB) и длинная `long-ru.wav` (176,125 с, mean −13.5 dB, подтверждена Автором как его речь); WAV и FLAC дали побайтно одинаковый текст (191 Б / 963 Б, 0600), исходники не изменены; `output_exists` при повторе; `broken.wav` → `decode_failed` без файла; отмена CLI (`timeout --preserve-status -s INT`) → код 130 без файла и `we-voice-*`; путь по умолчанию `short-ru.txt`; `--model small` → `model_missing`; синтетический `long-synth-5m.wav` (300 с) расшифрован за 24,3 с; `/say --file long-doc.txt --out long-doc.wav` → 320,795 с WAV 0600, исходник не изменён, повтор `output_exists`; TUI `/transcribe` в tmux 100×30: `VOICE transcribing` → `Transcribed: … (191 B)`, тот же текст, `Escape` → `Voice stopped` без файла.
- Дефект [BUG-0192](doc/ai/bugs/0192.transcribe-interrupted-wav-header.md) ЗАКРЫТ: `arecord -D pulse`, остановленный `Ctrl+C`, оставляет WAV с объявленным размером `data` больше фактического (640 000 против 332 000 Б), и `ffmpeg -xerror` давал `decode_failed`. Исправление: `repaired_wav` в `extensions/voice/voice_helper.py` — для такого WAV декодируется приватная копия в 0700-каталоге задачи с фактическими размерами RIFF/`data`, исходник не меняется; прочие повреждения по-прежнему `decode_failed`. Регресс в `transcribe_test` (`--self-test`).
- Проверки после фикса: `python3 -B extensions/voice/voice_helper.py --self-test` PASS; `go run ./tools/luatest extensions/voice` — 54 PASS; `go test ./internal/cmd -run 'TestTranscribe|TestSay|TestVoice' -count=1` ok; `go test ./internal/cmd ./internal/tui ./pkg/ext -count=1` ok; `we ext lint/test extensions/voice` ok; документационные гейты PASS (см. `QA-0140` §4c).
- Документы: `doc/ai/bugs/0192.transcribe-interrupted-wav-header.md`, `doc/ai/qa/0140.plan-0129-voice-documents.md` §4b–4c, `PLAN-0129`, `BL-0006`, `D-328` (дополнение), `doc/ai/STATE.md`, `AGENT-LOG.md`. Остаток: живая запись > 240 с и прослушивание `long-doc.wav` слушателем, эталон WER на живой речи, Windows; решение о приёмке — за Автором.

## 2026-12-31 — PLAN-0129 / BL-0006: файловый режим голосового расширения — `/transcribe` и `we transcribe`

- Основание: указание Автора «Думаю нужна команда просто `/transcribe`. Твоя задача довести план до конца и выполнить commit && push. Использую субагентов»; `BL-0006`, `D-328`, [PLAN-0129](doc/ai/plans/0129.plan-voice-documents.md).
- Реализация: `extensions/voice` (`main.lua`, `voice_helper.py`, `manifest.yaml`, `main_test.lua`) — режим `transcribe` помощника (FFmpeg-декодирование WAV/FLAC в моно PCM 16 кГц s16 в приватном временном каталоге, `whisper-cli` с Silero VAD `0.5`, кадры `progress`/`done`, отмена и ошибки без частичного файла и сирот, проверки `output_exists`/`invalid_out`/`disk_space`/`audio_too_long`/`audio_too_large`, атомарная публикация UTF-8 0600 через `os.link`); команда `/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE` (прогресс в виджете, `Escape`/`Alt+X`/`/voice-stop`, `/voice` занят); CLI-паритет `we transcribe` (`internal/cmd/transcribe.go`, `cmd.go`, `voice.go`, `help.go`, `say.go` — путь модели/VAD, печать пути, `Ctrl+C`/`Escape` → 130). Существующий `/say --file --out` подтверждён как «текст → WAV».
- Проверки: `go run ./tools/luatest extensions/voice` — 54 PASS (6 новых `Test_Transcribe_*`); `python3 -B extensions/voice/voice_helper.py --self-test` — OK; `go test ./internal/cmd -run 'TestTranscribe|TestSay|TestVoice' -count=1` — ok; `go test ./internal/cmd ./internal/tui -run TestCommandMap` — ok; `luadoc -check`, `handbook -check` — ok; живая проба `/say --file doc.txt --out doc.wav` — WAV 2 054 188 Б, 0600, 46,579 с, исходник не изменён, повтор `output_exists`; живая проба `we transcribe` WAV/FLAC → UTF-8 0600, исходники не изменены, повтор `output_exists` (синтетическая речь `espeak-ng` — не оценка живой речи); протокол [QA-0140](doc/ai/qa/0140.plan-0129-voice-documents.md).
- Документы: `doc/SPEC/{SPEC-D-interfaces.md (REQ-VOICE-011, REQ-VOICE-006), SPEC-Q-acceptance.md (AC-VOICE-11), SPEC-W-command-map.md, TRACE-MAP.tsv, TRACE.tsv}`, `doc/manual/manual.{ru,en}.md`, `doc/man/we.{1,ru.1}`, `doc/handbook/**`, `extensions/voice/{SKILL.md,doc.lua,README.md,README.txt}`, `PLAN-0129`, `BL-0006`, `D-328`, `doc/ai/plans/README.md`, `doc/ai/STATE.md`, `AGENT-LOG.md`. Коммиты `cb37950d`, `c55d34d6` и текущий документационный коммит; push в `develop` — по указанию Автора. Остаток: приёмка Автора, эталон на живой речи и записи длиннее лимита диктовки, длинный файл (> 5 мин хоста), Windows.

## 2026-12-31 — BUG-0191: thinking-only ответ без видимого текста останавливал ход

- Основание: сообщение Автора «Сессия 20261231-171 встала... Это уже не первый раз»; сессия `20261231-171439-950844c00b08` (модель `deepseek/deepseek-flash`, 87 шагов, 168 tool calls) завершилась `run-outcome` `protocol_error` / `core: model returned no text content`; последний assistant-ответ содержал только блок `thinking` с готовым текстом, без `text`/`tool_use` (повтор — сессия `20261221-052744-2afea8d3369f`, другой адаптер).
- Причина: `Response.Text()` (`internal/llm/interface.go`) учитывает только `text`; `internal/core/agent.go` при пустом видимом тексте без `tool_use` сразу возвращал ошибку, `outcome.go` классифицировал её как `protocol_error`; ветка восстановления была только для `max_tokens`.
- Исправление: `internal/core/agent.go` — `thinkingOnly`/`hasThinkingContent`, ограниченный повтор до `maxThinkingOnlyRetries = 2` с `thinkingOnlyRetryPrompt`, сброс счётчика на обычном ответе; после исчерпания — `core: model returned no text content after N thinking-only attempts`; `max_tokens` thinking-only и truly empty ответ без `thinking` не изменены.
- Регрессы: `TestRun_ThinkingOnlyResponseRecoversViaBoundedRetry`, `TestRun_ThinkingOnlyResponseExhaustsBoundedRetry`, `TestRun_TrulyEmptyResponseStillFailsImmediately` (FAIL до / PASS после, `dist/bugs/0191/before.log`/`after.log`); `go test ./internal/core -count=1`, `go test -race ./internal/core`, `go test ./internal/core ./internal/tui ./internal/cmd` — PASS; `make trace-check`, `make blanklines-check`, `make doc-ids-check`, `make code-docrefs` — PASS.
- Документы: [BUG-0191](doc/ai/bugs/0191.thinking-only-final-response-stops-run.md), `doc/SPEC/SPEC-F-security.md` (`REQ-SEC-038`), `doc/SPEC/SPEC-T-tui-pi-parity.md` (`REQ-TUI-013`), `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`, `doc/ai/STATE.md`. Независимый ревьюер `reviewer-0191`: код, SPEC/TRACE и регресс — PASS; замечания к устаревшей карточке устранены; повторная сверка `reviewer-0191b` — PASS (BUG-0191 §6a). Коммит `4ee8a902` (`fix(core): recover thinking-only responses with bounded retries`); push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0190: проектный `.we/permissions.yaml` переразбирался на каждой проверке прав и задерживал голосовой ввод из домашнего каталога

- Основание: сообщение Автора — подача голосовой команды (`/voice`, Alt+V) из `/home/user` зависает на распознавании; исправление `BUG-0189` недостаточно эффективно. Причина: таймер расширения `voice` (100 мс) на каждом шаге вызывает `capabilityGrant` (`internal/cmd/ext_timer_host.go:99`), тот создаёт `perm.NewService` и вызывает `Decide`/`DecideExplicit`; `List()` → `loadProjectLocal()` (`internal/perm/service.go:696`) без кэша делал `os.ReadFile` + `yaml.Unmarshal` проектного файла `/home/user/.we/permissions.yaml` (8420 строк, 219 075 Б, 533 project-записи; это одновременно пользовательский store при `/home/user/.we -> .we-work`). Замер: `Decide`×100 = 2,352 с (~24 мс/вызов), `loadProjectLocal`×100 = 2,88 с; Lua VM занята, `waitShortcutVM` (50 мс, `BUG-0179`) не успевает.
- Исправление: `internal/perm/service.go` — `projectLocalCache` (`projectLocalCacheEntry{modTime,size,rules}`, мьютекс, лимит 8) + `cachedProjectLocal`/`rememberProjectLocal`; `loadProjectLocal` сверяет размер и mtime на каждом обращении и перечитывает файл при изменении (файл read-only, `W-REQ-14`, save-side инвалидация не нужна). `Decide`×100: 2,352 с → 7,96 мс.
- Регрессы: `internal/perm/project_cache_test.go` — `TestProjectLocalCacheAvoidsReparse` FAIL до (`33750` аллокаций на вызов, `dist/bugs/0190/before.log`) / PASS после (`4` аллокации, порог 50, `after.log`); `TestProjectLocalCacheInvalidation` PASS (внешняя правка того же размера подхватывается, allow игнорируется). `go test ./internal/perm -count=1`, `go test -race ./internal/perm -count=1`, смежные `internal/cmd`/`internal/tui`/`internal/core` — PASS. Живой TUI tmux 100×30 в `/home/user`: `Alt+V` → `REC 00:00/04:00 -13.0 dBFS`, повторный `Alt+V` → `VOICE transcribing...` → `Voice: silence` без зависания (`dist/bugs/0190/live-after.txt`).
- Документы: [BUG-0190](doc/ai/bugs/0190.project-local-permissions-reparse-hang.md), [QA-0139](doc/ai/qa/0139.project-local-permissions-cache.md), `doc/ai/STATE.md`. Независимое ревью пройдено (2026-12-31), Автор подтвердил работу голосового ввода из `/home/user`. Коммит `fix(perm): cache project-local permissions file` в `develop`; push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0189: симлинк-алиас расширения ломал голосовой ввод из домашнего каталога

- Основание: сообщение Автора — `/voice`/`Alt+V` из `/home/user` не запускал голосовой ввод. Причина: `~/.we` — симлинк на `.we-work`, поэтому `<workspace>/.we/ext` и `<agentDir>/ext` указывали на один каталог, а дедупликация расширений шла по строке пути (`/home/user/.we/ext/voice` и `/home/user/.we-work/ext/voice`). `counts[voice] == 2` отключал capability, таймеры, задачи и `ShortcutHandlers`; в `/home/user/work/we` проектного `.we/ext` нет, поэтому там всё работало.
- Исправление: дедупликация по реальному пути (`Clean` + `EvalSymlinks`) в `ext.List` (`pkg/ext/ext.go`), `extensionDiscoveryInfosWithConfig` (`internal/cmd/ext_runtime.go`) и `[Extensions]` TUI (`internal/tui/resources.go`). Дубль по имени для разных реальных каталогов (разные установки) сохранён.
- Регрессы: `TestListDeduplicatesSymlinkAlias`, `TestExtensionDiscoveryDeduplicatesSymlinkAlias`, `TestExtensionResourcesDeduplicateSymlinkAlias` — FAIL до (чистый worktree на `ab6e7984`, `exit=1` во всех трёх) / PASS после. Живой прогон tmux 100×30 в `/home/user`: `Alt+V` → `REC 00:00/04:00 -12.9 dBFS` и запуск `we-voice-helper stt`. Проверки: `go test ./pkg/ext ./internal/tui -count=1`, `go test ./internal/cmd -count=1` — PASS.
- Документы: [BUG-0189](doc/ai/bugs/0189.extension-symlink-alias-duplicate.md), `doc/ai/STATE.md`. Push не выполнялся (`D-07`).

## 2026-12-31 — PLAN-0127 этап 3: остатки закрыты (QA-0138), BUG-0188 (index-bash)

- Основание: указание Автора закрыть остатки PLAN-0127; [QA-0137](doc/ai/qa/0137.index-stage3-closure.md) §5; `D-316`, [ADR-0092](doc/ai/adr/0092-index-as-external-extension.md).
- Исправлен [BUG-0188](doc/ai/bugs/0188.index-bash-extensionless-shebang.md): провайдер `extensions/index-bash` падал на рабочем дереве со скриптом без расширения (`#!/bin/sh`) — `unsupported index file extension`; классификация по shebang перенесена из удалённого ядра в провайдер (`classify_shebang`, `classify(path, content)`), файлы с чужим shebang и `skippable`-ошибки чтения пропускаются; регресс `TestExtIndexBashShebang` FAIL до / PASS после, Lua-тест `Test_Bash_ClassifyShebang` (12 проверок); `extensions/index-bash/README.*` перегенерированы.
- Закрыты остатки QA-0137 §5: `export` возвращает записи провайдеров с `truncated` (`5681f80f`); ключи `index.quota-mb`/`index.priority`/`index.disabled`, `AddDisabled`/`SetEnabledChecked`, конфликт покрытия снят для отключённых (`386dbb64`); TUI `/idx` через CLI-applet и фасад (`1f6f281f`); `index-docs` не считает строку с backtick в info-строке открытием ограды (ложный `partial` на `doc/ai/bugs/0126.*`), анализатор v2 (`d7890810`); квота `internal/idxstore` учитывает сумму по всем провайдерам корня с sidecar (`providerDirBytes`, `TestQuotaAcrossProviders` FAIL до / PASS после).
- Замеры — [QA-0138](doc/ai/qa/0138.index-stage3-leftovers-closure.md), артефакты `doc/ai/qa/evidence/0138.*`: Linux 7.3.11 C+Rust (64 985 файлов, 7 346 006 записей, БД 1 972 920 320 Б, `partial=false`; CLI `we idx build` 5,966 с / RSS 803 464 КБ, `check` 5,660 с, `sym` 4,950 с); дерево `we` Go+Lua+Markdown (2 305 файлов, 23 740 записей, 5 275 648 Б, `partial=false`, холодный `build` 7 204 мс, p95 90–204 мс); корпус 200k строк `index-go`+`index-docs` (`build` 1,236 с, БД 184 320 Б, p95 120 мс); бинарь `bin/we` 25 948 320 → 25 309 344 Б (−2,46 %), зависимостей `cmd/we` 319 → 311, старый встроенный `idx build` 1 292 мс/148 784 КБ vs новый 7 204 мс/91 464 КБ.
- Документы: [QA-0138](doc/ai/qa/0138.index-stage3-leftovers-closure.md), [BUG-0188](doc/ai/bugs/0188.index-bash-extensionless-shebang.md), `TRACE-MAP.tsv`/`TRACE.tsv` (IDX: `REQ-IDX-006/008/009/012/018`, `AC-IDX-008..011` → `PASS`; 421 строка, PARTIAL=20 вне IDX), PLAN-0127 (статус/журнал), `doc/ai/plans/README.md`, `doc/ai/STATE.md`, `SPEC-D` §2.4d (квота суммарно по провайдерам), handbook/manual/extensions/FAQ RU+EN.
- Проверки: `go test ./internal/cmd -run 'TestExtIndex|TestIdx|TestConfig|TestIndex|TestTUI'`, `go test ./internal/idxstore ./internal/idxsvc ./internal/config`, `go run ./tools/luatest extensions/index-bash`, `make lua-check`, `make doc-ids-check`, `make ai-docs-check`, `make trace-check`, `make docs-i18n-check`, `make handbook-check`, `make blanklines-check`, `make config-coverage-check`, `make pre-release-check` — PASS (подробности [QA-0138](doc/ai/qa/0138.index-stage3-leftovers-closure.md)).

## 2026-12-31 — PLAN-0127 этап 3: S5–S7 и закрытие со стороны исполнителя (QA-0137)

- Основание: PLAN-0127 §4.3 S5–S7, `D-316`, [ADR-0092](doc/ai/adr/0092-index-as-external-extension.md), [QA-0136](doc/ai/qa/0136.index-stage3-cfamily-linux.md); работа субагента `we-idx-s3/s7docs` без изменений Go-кода.
- Доставлено этапом 3 (коммиты `1dd71c26`..`f9732529`): фасад `internal/idxsvc` (реестр, выбор/конфликт, fan-out с бюджетом/отменой, валидация, слияние/дедупликация/порядок/лимиты 200/500, матрица `complete`/`partial`/`error`, redaction, форматирование, MCP-мост `ServeMCP`); брокер `internal/idxbroker`; приватное хранилище `internal/idxstore` (`$WEIDX_STORE_DIR` или `~/.cache/we-idx/<root-hash>/<provider>.sqlite`, 0700/0600, `O_NOFOLLOW`, квота 64 МиБ и `WEIDX_QUOTA_MB` 1..8192 МиБ, sidecar-учёт); API `we.index.register`/`workspace.scan|read|fingerprint`/`db.open|size` и `provides.index`/`permissions.index: true`; 9 эталонных расширений `extensions/index-{bash,c-family,csharp,docs,go,js-ts,lua,python,rust}`; `we idx ...`, `doctor`, MCP и инструмент `idx` (только при активном провайдере) через фасад; генератор статических карт `tools/indexmaps` (`make index`/`index-check`); встроенные `internal/idx`, `internal/ext-idx`, `internal/tools/idx.go` удалены (`f9732529`).
- Документы S7: обновлены RU+EN `doc/manual/manual.{en,ru}.md`, `doc/manual/extensions.{en,ru}.md` (Index-провайдеры `we.index`, Capability API, `provides`), `doc/manual/extension-user-guide.{en,ru}.md` (9 разделов `index-*`), `FAQ.md`, `doc/man/we.{1,ru.1}`, `doc/handbook/{en,ru}/{14-index,01-overview,02-cli,10-tools,90-terms}.md`, `doc/GLOSSARY.md`; `make handbook` перегенерировал встроенный handbook; `TRACE-MAP.tsv`/`TRACE.tsv` (IDX: PASS — `REQ-IDX-001..005,007,010,011,013..017,019,020`, `AC-IDX-006,007`; PARTIAL — `REQ-IDX-006,008,009,012,018`, `AC-IDX-008..012`; SKIP — устаревшие `AC-IDX-001..005`); созданы [QA-0137](doc/ai/qa/0137.index-stage3-closure.md), обновлены PLAN-0127 (§4.2, S5–S7, §7, статус), `doc/ai/plans/README.md`, `doc/ai/STATE.md`.
- Проверки: `make docs-i18n-check`, `make handbook-check`, `make man-check`, `make glossary-check`, `make doc-ids-check`, `make ai-docs-check`, `make scaffold-check`, `make trace-check`, `make commands-check`, `make command-map-check`, `make blanklines-check`, `make backlog-check` — PASS. Полный `make check`/`make pre-release-check`, `make test-race` и Windows/Wine-дым не запускались (остаток).
- Остаток: ключи конфигурации `index.quota-mb`/`index.priority`/`index.disabled` (пока только env и API реестра), `export`-снимок записей провайдеров пуст, совместный замер C+Rust на Linux и дерева `we` не выполнен, отдельных TUI-подсказок нет, замеры бинарника до/после не сняты, приёмка Автора впереди. Push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0186: симлинк `~/.we` ломал установленные расширения, их настройки и zero-config capability

- Основание: сообщение Автора о неработающем `/say-test` в TUI; `stat ~/.we` — симлинк на `.we-work`. Воспроизведено: `/say-test` → `Voice: permission_denied`, `/say-list` → `espeak` вместо `piper`, `we ext config voice` → `expected a valid installed Lua extension`, CLI `we say-test` молча падал на дефолты.
- Первопричина: `installedSettings()` (`internal/cmd/ext_settings.go`) отвергал симлинк в пути установки (`os.Lstat` по `home`/`ext`/`ext/<name>` и `filepath.EvalSymlinks(file) != filepath.Clean(file)`). SPEC/ADR-0048 требуют запрета симлинков только для хранилища `ext-config/NAME.yaml`, а не для `agentDir`.
- Исправление: проверки запрета симлинков пути установки удалены (`os.Stat` вместо `os.Lstat`, блок `EvalSymlinks` удалён); форма пути и запрет симлинков для `ext-config`/`recovery-proposal` сохранены. Регресс `TestInstalledSettingsAndGrantThroughSymlinkedAgentDir` — FAIL до (`dist/bugs/0186/before.log`), PASS после (`dist/bugs/0186/after.log`); `go test ./internal/cmd` (целевые) и `go test ./pkg/ext` PASS; живой TUI `/say-test` → `VOICE speaking`, `we say-settings` → `engine=piper`.
- Документы: [BUG-0186](doc/ai/bugs/0186.symlinked-agent-dir.md), `doc/ai/STATE.md`. Push не выполнялся (`D-07`).
- Смежный эффект того же симлинка: `bwrap: Can't mount on symlink destination /home/user/.we` ломал все bash-команды под строгой политикой и тесты `Test_OS_SandboxLinuxBwrap`/`TestPrivGuardTUIUserShell` — [BUG-0187](doc/ai/bugs/0187.bwrap-symlink-mask.md) ЗАКРЫТ: `sandboxedCommand` канонизирует пути `--tmpfs`-масок (`EvalSymlinks`, дедупликация); регресс `Test_OS_SandboxMaskSymlinkedAgentDir` FAIL до (`dist/bugs/0187/before.log`) / PASS после (`after.log`); `go test ./internal/tools ./internal/cmd -count=1` PASS. Остаток: аналогичные маски в `pkg/ext/runtime.go`.

## 2026-12-31 — PLAN-0122 закрыт: диктовка и озвучивание ответов (приёмка Автором, QA-0135)

- По указанию Автора («Закрой PLAN-0122. Со своей стороны подтвержаю приёмку.»): PLAN-0122 переведён в ВЫПОЛНЕНО (S0–S4; приёмка Автором 2026-12-31), в план добавлен §7.7; создан протокол [QA-0135](doc/ai/qa/0135.plan-0122-closure.md); синхронизированы `doc/ai/plans/README.md`, `doc/ai/STATE.md` (строка «Голос»), `doc/ai/backlog/0005.voice-control.md` (РЕАЛИЗОВАНО, поле «Доказательство») и реестр `doc/ai/backlog/README.md`; карты обновлены `make index`.
- Проверки: `go run ./tools/luatest extensions/voice` — 48/48 PASS; `python3 -B extensions/voice/voice_helper.py --self-test` — OK; `./bin/we ext lint extensions/voice` и `ext test` — ok; `go test ./internal/cmd -run 'TestSay|TestVoice'` — PASS; `make lua-check`, `make index-check`, `make ai-docs-check`, `make backlog-check`, `make doc-ids-check`, `make blanklines-check` — PASS.
- Живые пробы 2026-12-31 (аудио не сохранялось): `we-voice-helper doctor` — `ok`, замечаний нет; `we say --lang ru` — поток `protocol-native.c` в реальном динамике (`pactl list short sink-inputs`); захват USB-микрофона (PulseAudio 17.0, `XDG_RUNTIME_DIR=/run/user/1000`): уровень −46…−25 dBFS, VAD сработал, `whisper-cli` `base` RU выдал связный русский текст. Прослушивание на слух, эхо, независимый речевой test, чистая установка Debian/Arch и нативная Windows — остатки S5, остаются `PARTIAL`.
- Push выполнен по явному указанию Автора (`D-07`); правки другого исполнителя (`BUG-0185`) не затронуты и в коммит не входили.

## 2026-12-31 — BUG-0184: автoскрытие статуса расширения в футере (`ui.status-timeout-seconds`)

- По сообщению Автора: статус расширения (`we.ui.setStatus`, например `Voice reading: off`) может «залипнуть» в футере навсегда; предложено ограничить время отображения (по умолчанию 5 с) или запретить вывод в футер.
- Причина: `UIHost` хранил только строку `status` без времени установки/TTL; `renderRawAt` выводил её бессрочно, а цикл raw-режима не перерисовывал кадр по истечении времени.
- Исправление: `UIHost` хранит `statusAt`/`statusTTL`, `snapshot` очищает истёкший статус, `runRawMode` помечает кадр грязным по `statusExpired`; пустой `setStatus("")` очищает сразу. Добавлен ключ `ui.status-timeout-seconds` (0..3600, умолч. 5; `0` — без автoскрытия) в `internal/config` (валидация, env `WE_UI_STATUS_TIMEOUT_SECONDS`, `/config`, дерево меню, алиасы), применяется при старте, `/config` live-изменении и `reloadConfig`.
- Проверка: `go test ./internal/config ./internal/tui -count=1` PASS; регрессы `TestUIHostStatusAutoHide`, `TestUIHostStatusExpiredRemovedFromFooter`, `TestStatusTimeoutFromConfig`, `Test_UIStatusTimeoutConfigValidation` PASS; `make config-coverage-check`, `make docs-i18n-check`, `make handbook-check`, `make confdocs-check` PASS. Документы: [BUG-0184](doc/ai/bugs/0184.extension-status-timeout.md), `SPEC-T` §5.11, `SPEC-B`, manual/handbook RU+EN, `CONFIG-INVARIANT-AUDIT.tsv`. Push не выполнялся (`D-07`).

## 2026-12-31 — Закрытие остатков: minillm (S0–S11, QA-0133), BUG-0180, BUG-0170, BUG-0181

- minillm: PLAN-0128 переведён в ВЫПОЛНЕНО (S0–S11; приёмка Автором), `plans/README.md` и SPEC §1.2 (`internal/localllm` и `internal/cmd/{run.go,tui.go,minillm.go}`) синхронизированы; создан [QA-0133](doc/ai/qa/0133.minillm-closure-review.md) и запись `AGENT-REVIEW.md` (`reviewer-minillm` — PASS). Независимое ревью подтвердило: `cd minillm && go build/vet/test ./...` PASS; `go test ./internal/localllm ./internal/config -run 'Minillm|Runtime|LocalLLM'` PASS; `internal/core`/`internal/cmd` minillm-тесты PASS (покрытие `cmd` 80,5 %); `CGO_ENABLED=0` сборка PASS, `GOOS=windows` FAIL (ожидаемо, `golem`), `serve -addr 0.0.0.0` — код 2; живой прогон Qwen3-0.6B (`/healthz`, `/v1/models` context_window 16384, chat 200, `we run --minillm`, RPC `done`, предпросмотр 5458 Б с двумя блоками справки, без `# Tools`/AGENTS/`tools`; `--minillm-full` без справки); тесты AC-MINILLM-04 (слот, 4 теста), REQ-MINILLM-050/052 (`TestDownloadModelRejectsHTTPURL`, `TestVerifyFileRejectsSymlink`, `TestDownloadModelReplacesSymlink`, `TestDownloadModelDirPermissions`), зависимость `golem`; гейты PASS. Замечания D1–D7 (D3 — REQ-MINILLM-051 частично, D5 — `[Extension: todo]` в компактном профиле вне D-315). Остатки: `make install` от root — SKIP, 1.7B/4B не скачаны.
- BUG-0180 ЗАКРЫТ ([BUG-0180](doc/ai/bugs/0180.index-store-journal-limit.md)): журнал отката ограничен `storeJournalBound(db) = db + db/64 + 1 МиБ`, `storeMaxBytes` (2 ГиБ) и fail-closed сохранены; `TestBUG0180*` PASS (0,359 с) на `develop` и в чистом worktree HEAD, поведенческий FAIL до подтверждён на `64853003` (`store size 935296 exceeds limit 534528`); `go test ./internal/idx -count=1` PASS; независимое ревью `reviewer-0180` — PASS (`dist/recheck/0180-verdict.md`); опечатка §2.1 (`TestBUG0173` → `TestBUG0180`) исправлена.
- BUG-0170 ЗАКРЫТ ([BUG-0170](doc/ai/bugs/0170.index-mixed-build-time.md)): пул Lua-состояний встроенных анализаторов (`internal/ext-idx/analyze.go`); регрессы `TestEmbeddedAnalyzerPool*`/`TestEmbeddedAnalyzerStateIsolation` PASS (`-race`, 2,014 с); независимый замер `TestMeasurePlan` (`GOMAXPROCS=2`, 20 серий): большая смесь 1 276–1 629 мс (меднана 1 576), повтор 1 246–1 463 мс (медиана 1 377), малая смесь 48–87, большой Go 436–539, малый Go 56–93 — 0/20 превышений 2 с (до правки 9/20); независимое ревью `reviewer-0170` — PASS (`dist/recheck/0170-verdict.md`); остаточный риск — замер на текущем хосте, не на выделенном стенде; рекомендованы overlay-тесты общего/пользовательского `Script` в `analyze_pool_test.go`.
- BUG-0181: добавлены `Перепроверка` и §6a (`dist/recheck/0181.log`, `go test ./pkg/markdown` PASS); `ai-docs-check` — 0 находок; `make idea-check` PASS. Запись ревью: `doc/ai/quality/AGENT-REVIEW.md` (minillm, BUG-0180, BUG-0170). Push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0183: статус расширения ломал нижний док вкладки субагента и залипал в футере

- По сообщению Автора: вкладка субагента имела неверную раскладку футера (`Voice reading: off` под строкой 2, `sub:s2` над разделителем), сообщение `Voice reading: off` не должно оставаться в футере.
- Причина: `internal/tui/tui.go` (`renderRawAt`) добавлял `uiSnap.status`/working в конец `footerLines`, а нижний док брал последние 2 строки как футер наблюдения, сдвигая `line1` в overflow и статус под полосу вкладок; `extensions/voice/main.lua` (`shortcut_read`) вызывал `setStatus` для разового сообщения `Voice reading: off/on` вдобавок к `notify`.
- Исправление: дополнительные строки UI вынесены в `extraFooterLines` и вставляются в док выше разделителя/полосы вкладок (учтены `obsLine2Offset` и `badgeShift`); `shortcut_read` уведомляет только через `notify`, `setStatus` больше не вызывается.
- Проверка: `go test ./internal/tui -count=1` PASS; `TestSubagentDockKeepsLayoutWithExtensionStatus` FAIL до / PASS после; `go run ./tools/luatest extensions/voice` PASS (`Test_Read_OptInAndAppend`); `make blanklines-check` ok; `go test ./internal/cmd -run 'TestSay|TestThen|TestExt' -count=1` PASS. Документы: [BUG-0183](doc/ai/bugs/0183.subagent-footer-extension-status.md). Push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0182 / D-315: краткая справка о `we` в компактном профиле `we/minillm` (QA-0132)

- По сообщению Автора после загрузки весов `we/minillm` (Qwen3-0.6B Q4_K_M): на вопрос «как настроить доступ к облачной модели из we?» модель отвечала выдуманными шагами (регистрация «в We», `{{model_id}}`-параметры). Причина: компактный профиль (`D-314`) убирает инструменты (включая `handbook`), навыки и `AGENTS.md`, а фактов о `we` в системном промпте не было; системный промпт 1360 байт.
- Исправление (`D-315`, `REQ-MINILLM-083`, `AC-MINILLM-15`): в компактный профиль добавлен статический двуязычный блок `# we quick reference (English)` / `# we: краткая справка (русский)` — назначение `we`, три способа настройки облачной модели (`/models`, `we models provider add`, `we models model add`, `we auth set --provider <имя> --api-key-stdin`, `we models default-model`, `~/.we/models.yaml`/`~/.we/auth.yaml`, переменные окружения), типы API и формат ссылки, файлы состояния `~/.we/`, режим прав `chat`, команды TUI, `we handbook` (темы, `<тема>`, `search`), запрет выдумывать команды/флаги. Реализация: `internal/core/selfhelp.go`, `Options.CompactSelfHelp` (`internal/core/interface.go`), вставка в `buildAgentSystemPrompt` после преамбулы и до `# Model` (`internal/core/loop.go`), проброс в `internal/cmd/{run.go,run_rpc.go,tui.go}` (`we run`, `--mode rpc`, TUI `/minillm`, `--minillm`, zero-config fallback, preview, `BaseContextTokens`). `# Tools`, инструменты, навыки и `AGENTS.md` не добавляются; `--system-prompt` заменяет блок; полный профиль (`--full`/`--minillm-full`) не изменён.
- Документы: [BUG-0182](doc/ai/bugs/0182.minillm-compact-self-help.md), [QA-0132](doc/ai/qa/0132.minillm-compact-self-help.md), `D-315` (`doc/ai/quality/DECISIONS.md`), ADR-0097 (дополнение), `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-083`, `AC-MINILLM-15`), `doc/SPEC/SPEC-D-interfaces.md` §5.11, PLAN-0128 (S11), `doc/handbook/{ru,en}/{05-models,16-system-prompt}.md` (перегенерирован `internal/handbook/content/**`), `doc/manual/manual.{ru,en}.md`, `doc/ai/STATE.md`, `doc/ai/quality/AGENT-REVIEW.md` (запись ревью BUG-0182).
- Проверка: регрессы `TestSystemPromptCompactSelfHelp` (`internal/core`) и `TestRunMinillmCompactSelfHelp` (`internal/cmd`) — FAIL до / PASS после (`dist/bugs/0182/test-before.log`, `test-after.log`); `go test ./internal/core ./internal/cmd -count=1` PASS; живой прогон `we run --minillm` на Qwen3-0.6B (3 RU, 1 EN) — ответы без выдуманных команд, с корректными командами/файлами (`/models`, `we models provider add`/`model add`/`default-model`, `~/.we/models.yaml`, `~/.we/auth.yaml`, CLI; `dist/bugs/0182/live-after-ru1..3.log`, `live-after-en1.log`); RPC — `done`, `~/.we/models.yaml`/`~/.we/auth.yaml` (`rpc-after.log`); предпросмотр 1360 → 5444 байта (`preview-before.json`, `preview-after.json`); `--minillm-full` — справки нет (`preview-full-after.json`); ревью: `reviewer-0182` — код/тесты/прогон PASS, документы возврат (F1–F4); `reviewer-0182b` — код/тесты/прогон/гейты PASS, документы возврат (F5–F7); замечания исправлены; `reviewer-0182c` — PASS; запись ревью — `doc/ai/quality/AGENT-REVIEW.md`, протокол — QA-0132. Push не выполнялся (`D-07`).

## 2026-12-31 — BUG-0174: подсказки `todo_write` и `progress_stall` (QA-0131)

- Причина `progress_stall` после трёх одинаковых `todo_write`: подсказки расширения `todo` (результат `todo_write`, контекстное напоминание, описание инструмента) повторно предлагали вызвать `todo_write` при неизменном списке. Исправление ограничено `extensions/todo`: `UNCHANGED_GUIDANCE`, `TOOL_REMINDER_OPEN`, `CONTEXT_REMINDER`, описание инструмента («Call only when the list changes»); ядро и порог `progressStallRepeatLimit = 3` (`REQ-SEC-038`) не менялись.
- Установленная копия `~/.we/ext/todo` синхронизирована (`we ext pack`/`we ext install --overwrite --yes --review-token sha256:8eb7d876…eb58`, `dist/bugs/0174/installation.log`), `diff -rq` пусто.
- Проверка: `go run ./tools/luatest extensions/todo` — 12/12 PASS (`Test_Todo_Reminder` FAIL до / PASS после), `go test ./internal/core -run 'ProgressStall|ProgressGuard'` PASS, `we ext test` и `luadoc -check` ok; живой повтор `we run` на локальной модели (2 прогона: по 1 вызову `todo_write`, `outcome.reason=completed`, без `progress_stall`).
- Документы: [BUG-0174](doc/ai/bugs/0174.agent-progress-stall-todo.md) (ЗАКРЫТ, приведён к шаблону), [QA-0131](doc/ai/qa/0131.bug-0174-live-recheck.md), запись ревью `doc/ai/quality/AGENT-REVIEW.md`, `doc/ai/STATE.md`; независимое ревью `reviewer-0174` (код, тесты, живой повтор — PASS) и повторные проверки `reviewer-0174b`/`reviewer-0174c` (находки F1–F5 по документации устранены).
- Гейты: `blanklines-check` ok, `tags-check` ok, `doc-ids-check` findings=0, `index-check` ok (после `make index`), `ai_docs_check` — только предсуществующая находка BUG-0181. Push не выполнялся (`D-07`).

## 2026-12-31 — D-314: рабочий `we/minillm` — компактный профиль промпта, контекст 16384, каталог моделей, загрузка с согласия (ADR-0097, PLAN-0128 S10)

- Разбор отказа `we/minillm` на «Привет!» (сессия `~/.we-mini/sessions/20261230-214529-a84507a1b5c3.jsonl`): `backend: prompt is 9783 tokens, context limit is 8192`; системный промпт 9712 токенов — `AGENTS.md` 7436, каталог навыков 1607, остальное ~669; `tools: false` не соблюдалось, ошибка переполнения отдавалась как HTTP 500 и ретраилась 2 раза.
- По указаниям Автора зафиксировано `D-314` ([ADR-0097](minillm/doc/ai/adr/0097-minillm-compact-profile-and-model-catalog.md)): компактный профиль промпта для `we/minillm` по умолчанию (без `AGENTS.md`/`CLAUDE.md`, каталога навыков, определений инструментов и `# Tools`; `/minillm --full` / `--minillm-full` — полный профиль); окно контекста 16384 по умолчанию (`/minillm -c N|--context N`, `--minillm-context N`, поле `context_window` в `/v1/models`, `we-minillm serve -context` 16384), допустимые значения 512..32768; каталог моделей Qwen3 Q4_K_M — `qwen3-0.6b` (397 МБ, по умолчанию), `qwen3-1.7b` (1,1 ГБ), `qwen3-4b` (2,5 ГБ), Apache-2.0, зеркало `unsloth/*-GGUF` (размеры и SHA-256 сверены с Hugging Face API/`HEAD` 2026-12-31), `we-minillm models`, `download -model ID`, выбор модели при загрузке; загрузка весов только с согласия (вопрос y/N в первом запуске `we tui` при пустом `models.yaml` и в `/minillm`, асинхронная загрузка с прогрессом и отменой; `we run`/RPC/предпросмотр не скачивают); переполнение контекста — HTTP 400 `invalid_request_error`/`context_length_exceeded`, маркер `context limit` в `IsContextOverflow`; вывод `we-minillm download` печатает URL источника, размер, SHA-256 и путь назначения, при сбое — подсказку ручной загрузки (`curl`/`wget`, прокси, `sha256sum`).
- Закреплено в `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-001/010/014/020/022/026/030/032/033/045/048/070-082`, `AC-MINILLM-11..14`), ADR-0097, `doc/ai/adr/README.md`, `doc/ai/plans/README.md`, `minillm/doc/ai/plans/0128.plan-minillm.md` (S10), `minillm/IDEA.md`, `minillm/README.md`, `doc/SPEC/{SPEC-V-tui-commands.md,SPEC-W-command-map.md}`, `doc/manual/manual.{ru,en}.md`, `doc/man/we.1`, `doc/man/we.ru.1`, `doc/handbook/{ru,en}/05-models.md` (и `internal/handbook/content/**` через `make handbook`), пакетные README (`make readme`), `doc/ai/STATE.md`.
- Проверка — [QA-0130](doc/ai/qa/0130.minillm-compact-profile-and-catalog.md) (ПРОВЕДЁН): `go test ./...` модуля `minillm` PASS; `go test ./internal/localllm ./internal/llm ./internal/tui` PASS; `internal/cmd` — minillm-тесты PASS, единственный FAIL `TestPrivGuardTUIUserShell` из-за окружения (симлинк `/home/user/.we`, bwrap не смог смонтировать), к изменению не относится; `make test-minillm` PASS; гейты `blanklines-check`, `tags-check`, `doc-ids-check` (findings=0), `docs-i18n-check`, `man-check`, `handbook-check`, `readme-check`, `index-check`, `commands-check`, `command-map-check`, `code-docrefs`, `arch-check`, `check-external`, `secdev-check`, `safe-go-scan` (errors=0), `trace-check`, `glossary-check` PASS (`idea-check` — предсуществующий stale `IDEA.pdf`); живой прогон: `we-minillm models`, `we-minillm download` (готовый файл — source/target/`model already present`), предпросмотр `we run --minillm --preview-request` в репозитории `we` — 1394 байта промпта без AGENTS.md/навыков/инструментов, `we run --minillm --max-tokens 32 "Привет!"` — `Привет!` за 1,69 с. Реальный `make install` — SKIP (нужен root). Push не выполнялся (`D-07`).

## 2026-12-30 — D-313: runtime-псевдомодель `we/minillm`, `/minillm`, `we minillm`, `--minillm` (ADR-0096, PLAN-0128)

- По указанию Автора зафиксировано решение `D-313` ([ADR-0096](minillm/doc/ai/adr/0096-minillm-runtime-pseudo-model.md)): runtime-only провайдер `we` с единственной моделью `minillm` (`we/minillm`, API `openai-completions`, `baseURL` = loopback `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`) + `/v1`, контекст 8192, `tools: false`). Провайдер живёт только в памяти процесса (`config.RuntimeProviders`), не сохраняется в `models.yaml`, не входит в `ListModels`, `/model`, `/models`, `we models list` и не проверяется как файловый провайдер; имя провайдера `we` в `models.yaml` зарезервировано (ошибка валидации); регистрируется только при доступном `we-minillm` (запущенный по пробе `GET <WE_MINILLM_URL>/v1/models`, `owned_by: we-minillm`, или запускаемый из `WE_MINILLM_BIN`/рядом с `we`/`PATH` и весов `WE_MINILLM_MODEL`/`<agentDir>/models/Qwen3-0.6B-Q4_K_M.gguf`/`~/.we/models/...`).
- TUI `/minillm [on|status|off]` (категория Models/settings): без аргументов/`on` — обеспечить доступность (проба или запуск `we-minillm serve`), зарегистрировать runtime-провайдер в конфигурации сессии и переключить активную модель сессии на `we/minillm` с событием `model_select`; при недоступности — `error: minillm unavailable: <причина>` без смены модели; `status` — отчёт без запуска процесса; `off` — возврат к настроенной по умолчанию модели (`error: no configured default model to switch to (use /model <ref>)`, если её нет); неизвестные аргументы — `error: usage: /minillm [on|status|off]`; без контроллера — `error: minillm is not available in this session`. Команда не пишет `models.yaml`/`last-model` и не добавляет `we/minillm` в `/model`/`/models`.
- CLI: плоский апплет `we minillm [status]` (код 0 — доступно, 1 — недоступно, 2 — ошибка использования; `-h`/`--help`); флаги `we run --minillm` и `we tui --minillm` явно выбирают `we/minillm` независимо от `models.yaml`, при недоступности — stderr `we run: we/minillm is not available: ...` (или `we tui: ...`) и код 2, без авто-fallback и без записи `last-model`. `WE_LOCAL_LLM=off` отключает только автоматический zero-config fallback; явные `/minillm`, `we minillm`, `--minillm` остаются доступными.
- Zero-config fallback при источнике `we-minillm` (запущенном или порождённом) регистрирует runtime-псевдомодель `we/minillm` и заполняет пустой `default-model` значением `we/minillm` (ранее `local/qwen3-0.6b`); Ollama/llama.cpp по-прежнему дают провайдер `local/<модель>`; настроенный `local` подавляет fallback. HTTP-сервер `we-minillm` принимает `minillm` как алиас модели в `POST /v1/chat/completions` и `GET /v1/models/minillm` (прочие неизвестные id — 404 `model_not_found`). Жизненный цикл: порождённый `we-minillm` завершается с `we`, уже работающий переиспользуется и не останавливается, `we run --preview-request --minillm` процесс не порождает; `/config reload` и субагенты сохраняют разрешение `we/minillm`. `make install` включает `build-minillm` и ставит `bin/we-minillm` в `$(BINDIR)/we-minillm`, `make uninstall` удаляет (только Linux; `we-minillm` вне Windows-целей).
- Закреплено в SPEC и документации: `minillm/doc/SPEC/SPEC.md` §8 (`REQ-MINILLM-070..078`, `AC-MINILLM-09/10`), `minillm/doc/SPEC/README.md`, [ADR-0096](minillm/doc/ai/adr/0096-minillm-runtime-pseudo-model.md), [PLAN-0128](minillm/doc/ai/plans/0128.plan-minillm.md) (S8–S9, журнал), `D-313` в `doc/ai/quality/DECISIONS.md`, строки `doc/ai/adr/README.md` и `doc/ai/plans/README.md`, `doc/SPEC/{SPEC.md,SPEC-W-command-map.md,SPEC-V-tui-commands.md}`, `doc/manual/manual.{ru,en}.md`, `doc/man/we.1`/`doc/man/we.ru.1`, `doc/handbook/{ru,en}/05-models.md` (и `internal/handbook/content/**` через `make handbook`), `minillm/README.md`, `minillm/IDEA.md`, `doc/ai/STATE.md`.
- Проверка (только лично выполненные документационные гейты этого изменения): `make doc-ids-check` → findings=0, suspect=0, files=752, ratchet_grew=0; `make docs-i18n-check` → ok; `make man-check` → ok (EN+RU); `make handbook` (121 файл) и `make handbook-check` → ok; `make glossary-check` → PASS (docs=71, rules=9); `bash scripts/commands-check.sh .` → ok (40 commands); `make trace-check` → ok (trace: 403 rows, PARTIAL=20, PASS=371, PLANNED=5, PROC=7); `python3 ../ai-rnd/tools/ai_docs_check.py --root .` → новых находок нет (предсуществующие: BUG-0171, BUG-0177, BUG-0179, QA-0122). Код и тесты `internal/config`, `internal/localllm`, `internal/tui`, `internal/cmd`, `minillm/server` реализованы (суб-агенты, затем ведущий агент) и проверены в [QA-0129](doc/ai/qa/0129.minillm-runtime-pseudo-model.md) (ПРОВЕДЁН): `go test ./internal/config ./internal/localllm ./internal/tui ./internal/cmd -count=1` PASS; `make coverage-check` — `coveragegate: ok (59 package(s), 0 baselined, threshold 80.0%)`, покрытие `internal/cmd` поднято тестами до 80,03% (было 79,62%), `internal/localllm` 94,8%; `make test-minillm` PASS; гейты tags/blanklines/fmt/code-docrefs/arch/external/secdev/doc-ids/docs-i18n/man/handbook/commands/command-map/config-coverage/readme/index/trace/glossary PASS; `safe-go-scan` errors=0; живой прогон с реальными весами: `we minillm` (unavailable/available/running), `we run --minillm` при настроенной `local/m` (ответ `OK.`, `we models list` и `/model list` без `we/minillm`), TUI line-mode `/minillm status|on|off`, запуск дочернего `we-minillm` и его завершение после выхода; `make -n install` включает сборку и установку `we-minillm` (реальный `make install` — SKIP, не root). Тесты сделаны герметичными: `WE_LOCAL_LLM=off` добавлен в `e2e/harness_test.go` и `scripts/tui-tmux-test.py` (иначе UI-108/UI-025 падали из-за Ollama на хосте). Предсуществующие сбои (`UI-038`, `IDEA.pdf`, 6 находок `golangci-lint`, G115/G204 `gosec`, 4 находки `ai-docs-check`) воспроизведены на базовой ревизии `b9c8f5ad` и в изменение не входят. Push не выполнялся (`D-07`).

## 2026-12-30 — BUG-0181: экранированная `\|` в GFM-таблице рвала ячейку

- По сообщению Автора (в отрисованной таблице видны `\` и `` ` ``) найдена причина в `pkg/markdown/render.go`: `splitTableRow` резал строку через `strings.Split` и не снимал GFM-экранирование `\|`, поэтому ячейка `auto\|ru\|en\|mixed` распадалась на колонки, а кодовый интервал разрывался. Исправление: разбор по неэкранированной `|` с превращением `\|` в литерал `|` внутри ячейки. Регресс `TestTableEscapedPipeInCodeSpan` (`pkg/markdown/table_test.go`): до правки FAIL, после PASS; `go test ./pkg/markdown -count=1`, `go test ./internal/tui -count=1` PASS. Документ — [BUG-0181](doc/ai/bugs/0181.markdown-table-escaped-pipe.md), STATE. Push выполнен по явному указанию Автора (`D-07`).

## 2026-12-30 — D-312: запуск we-minillm только при пустом models.yaml и если он ещё не запущен

- По указанию Автора `we-minillm` запускается только при (1) пустом `models.yaml`, (2) необходимости модели для работоспособности `we` (`run`/`tui`), (3) если `we-minillm` ещё не запущен. Перед запуском `we` проверяет уже запущенный `we-minillm` по `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`): `GET /v1/models`, признак `owned_by: we-minillm`; найденный экземпляр используется повторно без запуска второго процесса и не останавливается при выходе `we`. `we-minillm serve -addr` по умолчанию `127.0.0.1:11435` (фиксированный loopback-адрес; `127.0.0.1:0` — эфемерный). Закреплено в `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-040`, `042`, `044`, `046`, `048`, `AC-MINILLM-06`), `internal/cmd/local_llm.go`, `minillm/internal/cli/main.go`, `minillm/README.md`, `minillm/IDEA.md`, handbook/manual RU+EN, `minillm/doc/ai/plans/0128.plan-minillm.md` (S7), [D-312](doc/ai/quality/DECISIONS.md), [QA-0128](doc/ai/qa/0128.minillm-live-and-reuse.md).
- `we-minillm download` проверен в отдельной песочнице `/tmp/ml-dl-sandbox` (пустой каталог, `-models-dir`): код 0, `model ready: /tmp/ml-dl-sandbox/Qwen3-0.6B-Q4_K_M.gguf`, размер 396 705 472 байта, SHA-256 `ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a` совпадает с `modelinfo.Default()`, файл 0600; повторный запуск — код 0 за 0,26 с без загрузки; новый вложенный каталог — 0700. Факт успеха зафиксирован в PLAN-0128 (S6 и журнал) и в дополнении [QA-0128](doc/ai/qa/0128.minillm-live-and-reuse.md).
- Проверено вживую (QA-0128): `we-minillm serve` на `127.0.0.1:11435` с весами `/tmp/tinymodels/Qwen3-0.6B-Q4_K_M.gguf` (`/healthz` ok, `/v1/models` `owned_by: we-minillm`, `/v1/chat/completions` → `OK.`); `we run --no-tools --max-tokens 16` без `models.yaml`: при запущенном сервере — повторное использование (`using local we-minillm at http://127.0.0.1:11435/v1`), без сервера — запуск дочернего процесса и ответ `OK.`, после выхода процесс завершён. Тесты `internal/cmd` (`TestProbeMinillm`, `TestMinillmListenAddr`, `TestApplyLocalLLMFallbackReusesRunningMinillm` и др.) PASS; `make test-minillm` PASS; `make build-minillm` PASS (8,8 МиБ). Push не выполнялся (`D-07`).

## 2026-12-30 — Подпроект `minillm`: компактная локальная мини-LLM и zero-config подключение в `we` (D-311)

- По указанию Автора создан подпроект `minillm` — отдельный Go-модуль `minillm/` (`github.com/azorg/we-minillm`, бинарник `we-minillm`, `make build-minillm`/`make test-minillm`): pure-Go CPU-инференс GGUF на `github.com/ThiraSoft/golem` v0.58.2 (MIT, `CGO_ENABLED=0`), модель Qwen3-0.6B Q4_K_M (`qwen3-0.6b`, 396 705 472 байта, SHA-256 `ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a`, Apache-2.0, контекст 8192) с зеркала `unsloth/Qwen3-0.6B-GGUF`. Команды `serve`, `download`, `version`, `help`; `download` проверяет размер и SHA-256 и публикует файл атомарным `rename` (каталог 0700, HTTPS-only редиректы ≤ 5); `serve` слушает только loopback (`-addr 127.0.0.1:0`, не-loopback — код 2 до `net.Listen`), печатает `listening on http://<addr>`, отдаёт `/v1/chat/completions` (stream и не-stream), `/v1/models`, `/v1/models/{id}`, `/healthz`; один слот генерации, тело запроса ≤ 4 МиБ, текст диалога ≤ 1 МиБ, ответ 512 токенов по умолчанию и ≤ 2048; ключи и секреты не нужны (веса Apache-2.0, движок MIT).
- Интеграция в `we` (`internal/cmd/local_llm.go`, вызовы из `run.go` и `tui.go`): при пустом `models.yaml` и отсутствии провайдера `local` выполняется discovery по loopback — Ollama (`WE_OLLAMA_URL`, `/api/tags`) → OpenAI-совместимый сервер (`WE_LLAMACPP_URL`, `/v1/models`) → запуск `we-minillm serve -addr 127.0.0.1:0` (бинарь в `WE_MINILLM_BIN`, рядом с `we`, затем в `PATH`; веса в `WE_MINILLM_MODEL`, `<agentDir>/models/...`, `~/.we/models/...`). Режим — `WE_LOCAL_LLM=auto|off|ollama|llamacpp|minillm` (`off` отключает fallback); регистрируется провайдер `local` с одной моделью и заполняется пустой `default-model`; дочерний процесс завершается вместе с `we`; в stderr печатается диагностика источника; `internal/cmd/main_test.go` выставляет `WE_LOCAL_LLM=off` для герметичности юнит-тестов.
- Платформа: `we-minillm` — только Linux; `GOOS=windows GOARCH=amd64 go build ./cmd/we-minillm` падает в `golem@v0.58.2` (`undefined: syscall.Mmap`/`Munmap` в `tensors/{mmap.go,safetensors.go}`, `undefined: purego.Dlopen`/`RTLD_NOW`/`RTLD_GLOBAL` в `vk/vulkan.go:733`), поэтому `minillm/` исключён из Windows-целей сборки `we`, корневой `go.mod` не изменён.
- Документы подпроекта: `minillm/IDEA.md`, `minillm/doc/SPEC/{README.md,SPEC.md}` (`REQ-MINILLM-001..062`, `INV-MINILLM-001..004`, `AC-MINILLM-01..08`), [RS-0001](minillm/doc/ai/research/0001.local-minillm-feasibility.md), [ADR-0095](minillm/doc/ai/adr/0095-minillm-local-llm.md), [PLAN-0128](minillm/doc/ai/plans/0128.plan-minillm.md), [QA-0127](doc/ai/qa/0127.minillm-local-llm.md); реестры `doc/ai/adr/README.md` (ADR-0095), `doc/ai/plans/README.md` (PLAN-0128), `doc/ai/quality/DECISIONS.md` (`D-311`), `doc/ai/STATE.md`.
- Проверки (только лично выполненные, подробности — QA-0127): `cd minillm && go build ./...` PASS; `CGO_ENABLED=0 go build -o /tmp/we-minillm-qa ./cmd/we-minillm` PASS (13 459 477 байт); `go vet ./...` PASS; `we-minillm version`/`help` PASS; `serve -addr 0.0.0.0:8080` → код 2 (отказ loopback); `GOOS=windows` сборка → код 1 (Linux-only); `go test ./...` модуля → первый прогон `[no test files]`, повторный после появления тестов другого исполнителя PASS (`backend`, `internal/cli`, `internal/modelinfo`, `server`); `go test ./internal/cmd -run Test_Main_RunUsageErrors -count=1` PASS; `go test ./internal/cmd -run 'TestProbe|TestApplyLocalLLMFallback' -count=1 -v` PASS; `python3 ../ai-rnd/tools/ai_docs_check.py --root .` — новых находок нет (4 предсуществующие: BUG-0171, BUG-0177, BUG-0179, QA-0122); `python3 ../ai-rnd/tools/doc_ids.py --check --root . --baseline doc/ai/quality/DOC-IDS.tsv` — findings=0 (исправлена метка `[BUG-0171]` в `AGENT-LOG.md`, ранее давала 1 находку). SKIP: `we-minillm download` (396 МБ весов не скачивались), живой `serve`/генерация, `we run` без `models.yaml`, `make build-minillm`/`make test-minillm`, полный `go test ./internal/cmd`, сверка покрытия REQ-MINILLM-060/061 по пунктам SPEC. Push не выполнялся (`D-07`).

## 2026-12-31 — Остановка сессии и продолжение `make check`

- [BUG-0174](doc/ai/bugs/0174.agent-progress-stall-todo.md): последний `run-outcome` в предоставленной сессии — `progress_stall`; три одинаковых `todo_write` с одинаковым ответом. Исправлены подсказки расширения: не перезаписывать неизменный список. Порог и защита ядра сохранены. Регресс Lua падал до правки; после неё 12 тестов прошли, проверки `ProgressStall|ProgressGuard` прошли (`dist/recheck/continue-0174-*.log`, рабочее дерево `f08eb604`). Живой повтор и независимое ревью ещё нужны.
- Подтверждены локальные исправления повторных отказов BUG-0147 (двукратный CLI-прогон с тегом Firefox и одним явным исключением) и BUG-0158 (`-race` на `internal/idx` и полноразмерная проверка заголовка без `-race`); журналы `dist/recheck/continue-0147-*.log`, `dist/recheck/continue-0158-*.log`.
- UI-038 теперь включает DEBUG только для процесса сценария: библиотека пишет проверяемую диагностику на этом уровне. Проверка транскрипта и раскладки прошла в `make -k check` (`dist/recheck/continue-make-check.log`). Полный гейт не зелёный: восемь карточек и покрытие CLI 79,82 % при пороге 80 %; отказ карт устранён отдельным `make index && make index-check`. Проверки ширины и `govulncheck` пропущены в этой среде.

## 2026-12-30 — PLAN-0127: BUG-0170 (пул Lua-машин), BUG-0180 (журнал отката), QA-0125, QA-0116

- BUG-0170: на `64853003` при `GOMAXPROCS=2` профиль показал 47 % времени на файл в Lua-машине и блоке анализатора. Встроенные анализаторы (`internal/ext-idx/analyze.go`) держат пул инициализированных состояний Lua (≤4 на `Script`); состояние возвращается в пул только после ответа `complete`, отказ/отмена/лимит/`partial` состояние закрывают (REQ-IDX-011); пользовательские и legacy-анализаторы — всегда свежее состояние. Матрица §2 (20 серий, `GOMAXPROCS=2`): большая смесь 0/20 выше 2 с (1 334–1 524 мс против 1 937–2 088 мс и 9/20 до правки), малая смесь 249–289 мс, большой Go 453–612 мс, малый Go 70–95 мс. Строки `ROW` — `dist/plan-0127/bug-0170/*.txt`. Регрессы `internal/ext-idx/analyze_pool_test.go` (изоляция по 9 языкам, сброс пула при лимите/`partial`/отмене, конкурентность); `go test -race ./internal/ext-idx` PASS.
- BUG-0180: предел `MaxStoreBytes` (2 ГиБ, D-310) считался как база+журнал от остатка бюджета, и полная перезапись базы > половины предела отказывала (`store size 3541713160 exceeds limit 2147483648`, 3 541 533 584 Б). Введён `storeSizeError`/`storeJournalBound`: база ограничена `storeMaxBytes`, журнал отката — размером восстанавливаемой базы (копия страниц + заголовки + 1 МиБ). Все пять проверок размера переведены на него; регрессы `internal/idx/bug0180_test.go` (до правки падал).
- [QA-0125](doc/ai/qa/0125.linux-index-update-rebuild.md): полный Linux 7.0.11 поверх существующей БД — `idx check`/`idx docs` без изменений ~21 с, правка одного файла 36 с (поколение 1→2), удаление каталога (2 698 файлов) 96 с, перестроение поверх БД 1 114 с (поколение 3→4), сброс поколения сменой версии анализатора 1 104 с; пик суммы база+журнал ≤ 2 257 403 112 Б, все выходы код 0 на `final5` (до правки `idx build` и удаление каталога отказывали по лимиту).
- [QA-0116](doc/ai/qa/0116.linux-index-capacity.md) восстановлена из артефактов прогона `we-0127-g/cold-2g` (62 804 файла, 7 013 151 объявление, 1 480 секций, 1 087,794 с, RSS 6 110 202 КиБ, БД 1 767 165 952 Б, пик 1 767 166 976 Б) и приложением `doc/ai/qa/evidence/0116.linux-index-capacity.json`; числа в PLAN-0127, BUG-0171, DECISIONS (D-291) и AGENT-LOG сверены с JSON (было расхождение 7 010 121 → 7 013 151, 1 767 165 944 → 1 767 165 952, 6 110 232/6 110 202 → 6 110 202, 1 767 162 922 → 1 767 165 952).
- Решения/документы: D-310 (бюджет 2 ГиБ для Linux 7.0.11; общий принцип — пределы как измеренные бюджеты, не потолок продукта), BUG-0170 (проверка исправления), BUG-0180 (новый), BUG-0171/QA-0121/PLAN-0127/STATE — числовые правки и статусы; QA-0122 переименована в QA-0124 (занятый номер).
- Проверки: `go test ./internal/ext-idx ./internal/idx ./internal/cmd -count=1` PASS; `go test -race ./internal/ext-idx -count=1` PASS; `golangci-lint run ./internal/ext-idx/... ./internal/idx/...` — замечание только в `store_extra_test.go:137` (не моё); `make blanklines-check`, `make doc-ids-check`, `make readme-check` PASS; `make scaffold-check` — единственный отказ: устарев `IDEA.pdf` от чужой правки `IDEA.md` (не моя). Остаются: независимое ревью BUG-0170/BUG-0180, повтор на выделенном стенде, реализация механизма настраиваемого бюджета (вопрос Автору). Push не выполнялся (`D-07`).

## 2026-12-30 — PLAN-0127: этап 1, три холодных прогона Linux (D-307)

- Ревизия `6431ad23` прошла три холодных прогона полного Linux 7.0.11: 0 `partial`, глобальные `sym/search/stats`, `export` v2, `refs` 30/30 GNU grep, свежесть 5/5. Закрыт [BUG-0171](doc/ai/bugs/0171.index-linux-analysis.md); [QA-0124](doc/ai/qa/0124.linux-final-runs.md). BUG-0170 остается открытым (2.004–2.041 с на смешанном корпусе). Push не выполнялся (`D-07`).

## 2026-12-30 — D-309: голосовые capability установленного расширения не зависят от trust

- По указанию Автора («доверие каталогу… голосовой ввод и вывод должны работать без проверки этого доверия») trust workspace больше не гейтит capability установленного пользовательского расширения: удалены `capabilityAllowed`/`capabilityTrusted` и проверка `trust.Get` из `capabilityGrant`; `setTimerSession` передаёт допустимую область таймеров/recovery без trust-гейта. Trust сохраняется для проектных `.we/`-ресурсов и `.we/ext` (`REQ-SEC-021`); явный `deny`/`ask`, managed policy, отключение и проверка установки/целостности остаются.
- Обновлены `internal/cmd/{ext_timer_host.go,ext_runtime_test.go,ext_timer_host_test.go}`, `doc/SPEC/{SPEC-D-interfaces.md,SPEC-F-security.md}`, `doc/manual/extensions.{ru,en}.md`, `doc/handbook/{ru,en}/12-extensions.md`, `extensions/voice/{SKILL.md,doc.lua,README.md,README.txt}`; [ADR-0094](doc/ai/adr/0094-installed-capability-independent-of-trust.md), `D-309`, [QA-0123](doc/ai/qa/0123.installed-capability-trust-boundary.md), STATE.
- Живой прогон в `/home/user` при `trust denied` (tmux 100×30, `/tmp/we-live` из HEAD): `Alt+V` → `VOICE starting`, `REC 00:03/04:00`; trust-гейт больше не мешает. `Alt+X` один раз вернул `Extension shortcut failed or is busy.` (занятость Lua-рантайма, не trust); запись остановлена закрытием TUI, helper-процессы завершились. Пересобран `bin/we`.
- Проверки: `go test ./internal/cmd ./pkg/ext ./internal/tui -count=1` PASS; `go test -race ./internal/cmd -run 'TestZeroConfigInstalledCapabilityGrant|TestProductionTimersGrantAndCutover' -count=1` PASS; `go vet ./internal/cmd` PASS; `make handbook-check lua-readme-check doc-ids-check docs-i18n-check blanklines-check trace-check lua-check index-check man-check confdocs-check commands-check command-map-check config-coverage-check glossary-check norm-map-check regressions-check agent-review-check debt-check backlog-check lessons-check arch-check code-docrefs tags-check secdev-check sast-gate index-test safe-go-scan` PASS. Предсуществующие блокеры вне диффа: `ai-docs-check` (67 находок в старых `doc/ai/bugs/`, воспроизводится на HEAD), `readme-check` (устаревший игнорируемый `dist/plan-0127/...`), `scaffold-check` (stale `IDEA.pdf` и 5 битых ссылок `QA-0116`), `fmt-check` (Go-файлы в игнорируемом `dist/`), `golangci-lint`/`gosec` по `internal/cmd` (замечания в существующих `say.go`/`voice.go`, не в изменённых строках). Живой Alt+V в `/home/user` с trust `denied` — остаток QA-0123. Push не выполнялся (`D-07`).

## 2026-12-30 — PLAN-0127: вариант A для остатка `partial` (D-307)

- Автор принял вариант A из [RS-0068](doc/ai/research/0068.index-residual-partial.md): файл C/C++ получает `complete`, если хотя бы один согласованный контекст препроцессора даёт сбалансированный outline; обрыв, лимит и неустранимый дисбаланс остаются `partial`. Регрессии и версия анализатора обновлены; `sym/search/stats` при `partial` по-прежнему отказывают.
- Проверка: `go test ./internal/idx ./internal/ext-idx ./internal/cmd ./internal/tools` (релевантные тесты) PASS; повторный разбор 135 путей снимка QA-0120: 135 `complete`, 0 `partial` (`dist/plan-0127/we-0127-r/probe-check.tsv`, не холодный прогон). `export` v2 проверяет только файлы своей проекции.
- Документы: [RS-0068](doc/ai/research/0068.index-residual-partial.md), [QA-0121](doc/ai/qa/0121.linux-index-residual-partial.md), PLAN-0127, BUG-0171, `D-307`. Push не выполнялся (`D-07`).

# AGENT-LOG — журнал ИИ-агента (we)

Ведётся агентом по каждому законченному изменению; не нормативный.

## 2026-12-30 — Zero-config права расширений и per-workspace `/say-read` (D-308)

- По решению Автора (вариант A): для уникальной пользовательской установки `~/.we/ext/<name>` объявленные capabilities (`session-tasks`, `session-timers`, `recovery-proposal`, `editor-read`, `editor-write`, `editor-submit`) выдаются автоматически; ручные `we permissions allow` не нужны, блокируют явные `deny`/`ask`, managed policy, отключение, `deny` доверия workspace и дубликат имени (`internal/cmd/ext_timer_host.go`, `ext_runtime.go`). `~/.we/ext-state/<name>.json` теперь читается без кэша под межпроцессной блокировкой `~/.we/lock/ext-state-<name>.lock`, пустой файл удаляется (`internal/cmd/ext_storage.go`, `ext_host.go`).
- `/say-read` (`on`/`off`/`once`/`toggle`/`status`, TUI и CLI) стал per-workspace: `~/.we/ext-state/voice.json`, ключи `read-enabled:<canonical-workdir>`/`read-once:<canonical-workdir>`; `once` атомарно удаляет маркер; остальные настройки `voice` остаются глобальными. Обновлены `extensions/voice/{main.lua,manifest.yaml,main_test.lua,doc.lua,SKILL.md,README}`, `internal/cmd/{voice.go,say.go,run.go}`, SPEC-D/SPEC-Y, manual/manual/handbook RU+EN; мигрированы `~/.we/ext/voice` и `~/.we/ext-config/voice.yaml` (удалены `read_enabled`/`read_once`).
- Проверки: `go test ./pkg/ext ./internal/tui`; `go test ./internal/cmd` (полный набор, PASS); `go run ./tools/luatest extensions/voice` (46 PASS); живой TUI в `/home/user/work/xlog` без voice-правил — `Alt+V` -> `VOICE starting`. [ADR-0093](doc/ai/adr/0093-zeroconfig-extension-grants-workspace-read.md), [QA-0122](doc/ai/qa/0122.voice-zero-config-workspace-read.md), `D-308`. Push выполнен по явному указанию Автора (`D-07`).

## 2026-12-30 — Пакеты звукового ввода и вывода (Linux/Debian) в handbook и руководстве

- По задаче Автора добавлены краткие сведения об установке звукового ввода и вывода для расширения `voice` на Linux (в том числе Debian/Ubuntu): в руководство по эксплуатации (раздел «Установка» → «Звуковой ввод и вывод (Linux)», RU/EN), тему handbook `extensions-guide` (`doc/handbook/{ru,en}/12-extensions.md`, раздел «Звуковой ввод и вывод») и руководство пользователя расширений (`voice`, RU/EN). Указаны `sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl` и опциональный `pipewire-bin`; проигрыватели `paplay`/`aplay`/`pw-play` (`we say-player`); установка `we-voice-helper` в `PATH`; отдельная установка `whisper-cli` с Silero VAD и весов `ggml-base.bin`/`ggml-silero-v6.2.0.bin` (кэш `~/.cache/we-voice`); проверка `we-voice-helper doctor`, `we say-test`, `we voice-level`. Сведения для Windows будут добавлены позже.
- Перегенерированы `make handbook` (`internal/handbook/content/*`), `make index` (`doc/ai/index/*`). Проверки: `make handbook-check`, `make docs-i18n-check`, `make glossary-check`, `make blanklines-check`, `make index-check` PASS; `go test ./internal/idx -run TestStoreExportProjectionPartial`, `go test ./internal/cmd -run TestThenChaining`, `go test ./internal/tui -run TestRenderHint` PASS.

## 2026-12-30 — Ширина терминала в подсказке о рендеринге (`D-306`, `REQ-PRM-002`)

- По задаче Автора (передать LLM фактическую ширину терминала для оптимального выбора раскладки диаграмм: горизонтально LR или вертикально TD; подход одобрен в чате) подсказка о терминальном рендеринге Mermaid в main-сессии TUI дополнена фактическим числом колонок и правилом раскладки: ≥ `diagramLRMinCols` (`100`) — горизонтальные (LR) раскладки допустимы, ниже — вертикальные (TD) и короткие подписи узлов; до первой отрисовки ширина не упоминается. Ширина берётся из состояния отрисовки `viewCols` (обновляется при каждой перерисовке в raw и regular режимах) и потому актуальна на каждом запросе без пересборки сессии; при `markdown.mermaid: off`, вне TUI и при `--system-prompt` дополнения нет.
- Реализация: `internal/tui/render_hint.go` (`renderingHint`, константа `diagramLRMinCols`); регресс `TestRenderHintTerminalWidth` (wide/narrow/граница порога/неизвестная ширина). SPEC: `REQ-PRM-002` (`SPEC.md`), `SPEC-D` §5.11, `AC-PRM-02` (`SPEC-Q`), трассировка (`SPEC-H`); решение `D-306` (`DECISIONS.md`); manual и handbook RU/EN, embedded topics (`make handbook`), README пакетов (`make readme`, up-to-date).
- Проверки: `go test ./internal/tui ./internal/core` (RenderHint/SystemPrompt) PASS; `make blanklines-check` PASS; релевантные диффу гейты PASS — handbook-check/commands-check/config-coverage-check/docs-i18n-check/glossary-check/norm-map-check/regressions-check/doc-ids-check, trace-check (дополнен `TRACE-MAP.tsv` строками `REQ-PRM-002`/`AC-PRM-02`, `TRACE.tsv` перегенерирован `go run ./tools/spectrace -write`), arch-check/code-docrefs/tags-check/sast-gate/secdev-check/safe-go-scan, index-check/index-test (`make index`), readme-check/lint/gosec-check/govulncheck-check, tui-pty-check/cli-pty-check/tui-width-check/fuzz-smoke/config-matrix-check/textual-toolcall-check.
- Гейты BLOCKED не от этого диффа: `ai-docs-check` — 67 находок в закоммиченных `doc/ai/bugs/` (`BUG-0103`–`BUG-0177`) (инструмент внешнего `../ai-rnd`; падает и на чистом HEAD, проверено worktree); `scaffold-check`/`idea-check` — `IDEA.pdf is stale` (падает и на HEAD) и 5 битых ссылок на несуществующий `doc/ai/qa/0116.linux-index-capacity.md` (записи PLAN-0127, не этот дифф); `go-check`/`coverage-check` — `gofmt -l .`/coverage захватывают git-игнорируемые артефакты `dist/` прошлых сессий; `tui-tmux-check` — UI-038 (95 PASS/1 FAIL, «library diagnostic missing») повторяет FAIL без моих правок (stash `internal/tui/render_hint.*` + пересборка). Порог — константа, настройка конфигурации отложена (минимальный дифф). Коммит и push выполняет Автор (`D-07`).

## 2026-12-30 — BUG-0178: разделитель цепочек команд принимал только `--then`

- По сообщению Автора (`we` не обрабатывает опцию `-then`; во всём проекте MUST использоваться пакет `flag` с его контрактом «один или два дефиса эквивалентны») проведён аудит всех мест ручного разбора опций: контракт нарушал только `splitThenSegments` в `internal/cmd/cmd.go` (точное `arg == "--then"`, введён в 690f98b6); остальные парсеры — `splitOption` (три копии), `parseGlobalPrivGuard`, `handleConfigFlags`, `parseSayArgs`, voice/ext/config-branch (явные обе формы), handbook, `redact/cli`, TUI `ls` (кластеры коротких флагов, обоснованное исключение) — соответствуют. Исправление: разделитель распознаётся через `splitOption` (`-then`/`--then` без значения; `-then=x` и токен после `--` — операнды). SPEC (`REQ-CLI-011`, `SPEC-D` §2.1, `AC-CLI-06`), справка (`internal/cmd/help.go`), embedded handbook (`make handbook`), man (`doc/man/we.1`, `doc/man/we.ru.1`) и руководства RU/EN синхронизированы. Регрессы: `TestThenChainingAcceptsSingleDash`, `TestThenChainingRepeatsSingleDashGlobalFlags`, `TestThenChainingHonorsDoubleDashSingleDash`, `TestThenChainingWithValueIsNotSeparator`, расширен `TestThenChainingUsageErrors` — до правки FAIL, после PASS. [BUG-0178](doc/ai/bugs/0178.then-single-dash.md). Push — по явному указанию Автора.

## 2026-12-30 — BUG-0177: озвучивание ответа и рендер Markdown в CLI

- По жалобе Автора (`we say-read on`, затем `we "..."` — нет звука, сырой Markdown с маркерами речи и неотрендеренная Mermaid) исправлены три причины: расширение `voice` теперь принимает `response_presented` с `frontend="cli"` (наравне с `regular/fullscreen/line`; `json/rpc/tui` отклоняются); однократный CLI не закрывает хост таймеров до публикации ответа (`pauseSessionTimers` при сохранении сессии, затем повторное `setTimerSession`) и после `response_presented` ждёт до 5 минут выполнения запущенной событием задачи расширения (`waitForExtensionPresentation`, `LuaTimerHost.RunningTasks`, `internal/cmd/run_display.go`); в текстовом CLI при TTY-выводе ответ отображается через `message:assistant_markdown` и `pkg/markdown` с учётом `markdown.mermaid`/`NO_COLOR`/`TERM=dumb`, в не-TTY/JSON/RPC остаётся исходный текст. Обновлены `doc/SPEC/SPEC-D-interfaces.md` §5.6, `doc/SPEC/SPEC-Y-text-speech.md` §2.1/§8, `extensions/voice/{main.lua,main_test.lua,doc.lua,README}`, `doc/manual/manual.{ru,en}.md`, embedded handbook; `make lua-readme`, `make handbook`. Регрессы: `Test_TTS_CLIFrontendAndRejectedFrontends`, `TestCLIRunWaitsForPresentationTask`, `TestRenderCLIMarkdownAppliesMermaidAndWidth`, `TestRenderCLIAnswerLeavesNonTerminalUnchanged`, `TestRenderAssistantMarkdownRendererContract`. [BUG-0177](doc/ai/bugs/0177.cli-voice-and-markdown-output.md). Push не выполнялся (`D-07`).

## 2026-12-30 — BUG-0176: `voice-v1` на каждом шаге `context`

- По жалобе Автора (`/say-read once`, вопрос о погоде с браузерными MCP-вызовами, ответ без аудио) найден дефект: `request_append` в `extensions/voice/main.lua` ограничивал инструкцию `voice-v1` первым шагом (`data.step ~= 0`). После промежуточного вызова инструмента инструкция исчезала, и финальный ответ приходил без валидной разметки; парсер `voice-v1` корректно молчал (fail-closed), а `once` расходовался.
- Исправление: инструкция добавляется на каждом шаге `context` при активном чтении (`type(data.step) == "number"`, `data.step >= 0`); обновлены SPEC-Y §8.3, `extensions/voice/doc.lua`, README (luadoc), установленная копия `~/.we/ext/voice`; регресс `Test_Read_OptInAndAppend` (step 0/1/2, отказ `-1`/`"1"`/`input`/`{}`), на старом `main.lua` падал. [BUG-0176](doc/ai/bugs/0176.voice-instruction-step.md). Проверки: `go run ./tools/luatest extensions/voice` (44 PASS), `make lua-check`, `make lua-readme-check`; живой `--preview-request` с инструкцией. Push не выполнялся (`D-07`).

## 2026-12-30 — `say-read once` и цепочки команд CLI (`--then`)

- `say-read` получил режим `once` (`/say-read once`, `we say-read once`): чтение только следующего завершённого ответа и автоматический возврат в `off` после него (включая неразмеченный ответ); ключ настроек `read_once` (default `false`); `we say-read status` печатает `off|on|once`. Реализация: `extensions/voice/{main.lua,manifest.yaml,main_test.lua,SKILL.md,doc.lua}`, `internal/cmd/{say.go,voice.go,help.go,say_test.go}`.
- В CLI добавлено последовательное выполнение команд токеном `--then`: `we <команда1> [...] --then <команда2> [...]` (`REQ-CLI-011`, `SPEC-D` §2.1, `AC-CLI-06`); остановка на первом ненулевом коде, код 2 на пустых сегментах, `--` защищает токен, ведущие глобальные флаги повторяются; `-a` не используется (занят `--approve`). Реализация: `internal/cmd/{cmd.go,then_test.go}`; SPEC, TRACE, manual/man RU+EN, handbook/README; D-305, QA-0119. Push не выполнялся (`D-07`).

## 2026-12-30 — PLAN-0122: доставка диктовки без лишних нажатий

- По D-304 после распознавания по `Alt+V` текст доставляется в окно ввода: пустой редактор — буквальная отправка в чат, непустой — вставка в позицию курсора с undo и умными разделяющими пробелами без отправки; `Escape` до применения отменяет, при отказе сохраняется предпросмотр. Команды/события/хуки по-прежнему не меняют редактор.
- Добавлен асинхронный Lua API `we.session.requestEditorText`/`editorTextStatus`/`cancelEditorText` (`pkg/ext/lua.go`), очередь и состояния в `internal/tui/uihost.go`, подготовка в `internal/tui/{editor,tui,commands}.go`, права `editor-submit`+`editor-write` и повторная проверка области/доверия (`internal/cmd/ext_runtime.go`), манифест и логика расширения. Обновлены SPEC-D/X/Q, TRACE-MAP, ADR-0091, manual RU/EN, handbook, SKILL/doc.lua/README, QA-0119.
- Проверки: `go test ./pkg/ext ./internal/tui ./internal/cmd`, `luatest extensions/voice` (42 теста), `make lua-check`, handbook/trace/command-map/docs-i18n/blanklines/doc-ids, живой tmux с подставным помощником (пустой редактор — `Voice sent`, черновик — `Voice inserted` с разделяющим пробелом). Push не выполнялся (`D-07`).

## 2026-12-30 — PLAN-0122: TTS-команды, голоса, паритет и горячие клавиши

- Добавлены `we say`/`we say-test` и TUI `/say`/`/say-test`, `say-list`/`say-select`, `say-read`, `say-engine`, `say-player`, `say-settings`, `say-stop`; голосовой ввод — `we voice*`/`/voice*`. Команды плоские, дефисные; паритет CLI/TUI проверяется `command-map-check`. Решения D-296–D-303, SPEC-Y, QA-0119.
- `extensions/voice/voice_helper.py`: `say` (текст/файл до 64 КиБ, порции `chunk`, Markdown-очистка, лимит речи 12 КиБ), выбор языка `auto|ru|en|mixed`, тандем RU/EN (`--lang-switch`, модели `piper_model`/`piper_model_en`), `--out FILE` (WAV/MP3/OGG, атомарная запись 0600, отказ при существующем файле), список/проверка голосов `voices`. Самотест расширен.
- CLI: cbreak-режим в `internal/cliui` для прерывания `Escape`/`Ctrl+C` с переводом строки; `internal/cmd/say.go`, `voice.go`, справка, тесты. TUI-команды расширения `extensions/voice/main.lua`, манифест, doc.lua/SKILL, README.
- Горячие клавиши: единая таблица умолчаний в SPEC-Y §9.1 (`alt+v`, `alt+x`, `alt+r`, фиксированный `Escape`); настройка через `~/.we/ext-config/voice.yaml`, `we voice-shortcuts [NAME [KEY]|reset|--defaults]`, `we voice-shortcuts-wizard` и паритетные TUI-команды. Живые проверки CLI/TUI (tmux) и тесты PASS; `make handbook`, `trace-check`, `command-map-check`, `docs-i18n-check`, `commands-check`, `man-check`, `blanklines-check`, `doc-ids-check` PASS. Push не выполнялся (`D-07`).

## 2026-12-30 — PLAN-0127: формы C-family и оставшиеся partial

[QA-0120](doc/ai/qa/0120.linux-index-fragments.md): атрибуты, подстановки членов, вставные инициализаторы и ограниченные GAS-директивы. На 224 путях QA-0118 `partial` снизился со 169 до 41, два пробника совпали. Целевые тесты и `go vet` прошли; свежесть на копии `int_sqrt.c` подтверждена. Холодный кандидат опубликовал 65804 файлов и 7025314 объявлений, но оставил 135 `partial`. `check` свежий, `refs` совпал с GNU grep; структурные запросы и экспорт штатно отказали. BUG-0171 и этап 1 открыты; остаток и границы предложения по классификации — в протоколе. Коммита и push нет.

## 2026-12-30 — PLAN-0127: продуктовый кандидат 2 ГиБ и C-family

[QA-0118](doc/ai/qa/0118.linux-index-budget.md): исправлены границы BPF/SEC, machine-описателей, ограниченных linker/GAS-блоков и `operator->`, добавлены отрицательные контроли. На прежних 868 частичных путях осталось 222; fail-closed не изменён. Кандидат `MaxStoreBytes` — 2 ГиБ с sidecar (D-291), утверждение за Автором. Старый снимок отклонён по версии; свежесть на копии `int_sqrt.c` 5/5. Холодная БД опубликована: 65804 файлов, 7024013 объявлений, 224 `partial`; `check` свежий, глобальная выдача и экспорт отказали. Два новых `partial` разобраны в протоколе. BUG-0171 и этап 1 открыты. Коммита и push нет.

## 2026-12-30 — PLAN-0127: проверка этапа 1 на Linux 7.0.11

[QA-0115](doc/ai/qa/0115.linux-full-index.md): сборка из чистого `537e2a3c`, полный прогон — отказ на лимите 100 000 записей через 249 с, без публикации. Два исторических блокера проходят на копиях. Большая смесь: 10/20 превышений порога 2 с; BUG-0170/0171 и этап 1 остаются открыты. Продуктовый код не менялся; свидетельство и остатки в протоколе. Коммита и push нет.

## 2026-12-30 — PLAN-0122: C/D закрыты, S0–S4 реализованы, ревью и исправления

- **C/D:** [RS-0066](doc/ai/research/0066.voice-c-close.md) — сборка `whisper.cpp` v1.8.2, проверенные веса и публичная validation (8 фраз/язык): `base`+VAD+явный язык для быстрого профиля, `small` — опция; C.5 Vulkan SKIP; test не открывался. [RS-0067](doc/ai/research/0067.voice-tts.md) — eSpeak NG быстрее Piper (8–14 мс против 741–976 мс до первого PCM), лицензии голосов проверены, выбраны eSpeak NG + `paplay`/`aplay`; живое воспроизведение и слух не проверялись. Решения `D-292` (G1), `D-293` (G2).
- **S0:** IDEA, `SPEC-D §5.13` (`REQ-VOICE-001..006`, `INV-VOICE-001`), `SPEC-Q` (`AC-VOICE-01..06`), `TRACE-MAP.tsv`/`TRACE.tsv`, [ADR-0091](doc/ai/adr/0091-voice-extension-local-helper.md), `D-294`; делегированный координатор выбрал вставку `Alt+V` в текущий редактор с undo без перезаписи черновика, автоотправка выключена, `editor-submit` не запрашивается.
- **S1–S4:** `extensions/voice` (`manifest.yaml`, `main.lua`, `voice_helper.py`, `main_test.lua`, `doc.lua`, `SKILL.md`, README) — локальная диктовка с VAD/фильтром галлюцинаций, `voice-v1` только по `response_presented`, рендерер скрывает только маркеры, команды `/voice*` и сочетания `alt+v/x/r`, настройка через `/ext config voice`, диагностика `doctor`; лимит захвата 240 с; помощник проверяет SHA-256 весов, кооперативно завершает процессы и удаляет приватные временные файлы. Тесты: 23 Lua-теста и Python self-test PASS; `make lua-check`, `we ext lint/test`, `doc-ids-check`, `ai-docs-check`, `trace-check`, `blanklines-check`, `glossary-check` PASS. [QA-0113](doc/ai/qa/0113.voice-linux.md) фиксирует V1–V3/V5/V7/V8 автоматическими тестами, а V4/V6/V9/V10, живой звук, независимый речевой test и Windows — как остаток S5.
- **Независимое второе мнение (`gpt-6.3-astra`):** выявлены и исправлены до S5: кооперативная отмена (уборка temp), гонка limit/confirm, проверка SHA-256 перед использованием, фильтр цифровой тишины, бюджет 240/300 с, отсутствие блокирующего мастера в command-обработчике, остановка чтения на `agent_start`, сброс на `session_start`, строгие поля JSON-кадров, язык по кириллице; оставшиеся замечания (100 циклов реальных процессов, tmux, два клиента, живой звук, слух, Windows) перенесены в S5 и не объявлены PASS. Реализация закоммичена в `c85523fe` (`feat(voice): implement local dictation and marked answer playback`, 25 files); push не выполнялся (D-07). Чужую работу (`internal/idx`, `internal/ext-idx`, `doc/ai/bugs/0174...`) не трогал.

## 2026-12-29 — PLAN-0122: аудит, дополнение плана и обзор аналогов (RS-0065)

[RS-0065](doc/ai/research/0065.voice-analogs.md): сверены opencode (issues #53977/#33300, PR #53492), плагины `ihxnnxs`/`renjfk`/`evious`/`jtmb`/`crixue`/`semirhuduti`, Claude Code, Copilot CLI, aider, Handy, nerd-dictation, voxtype и leuk. Чужой код не запускался; адрес `joyouslang/leuk/tree` из запроса отдаёт 404, использован репозиторий `joyouslang/leuk` (`main`, дерево `e5237855`).

[PLAN-0122](doc/ai/plans/0122.plan-voice.md) дополнен §7 и точечными правками: единая карта A–E = S0–S5 с воротами G1–G5, статусы C/D, условный C.5, малый отбор кандидатов против контрольного корпуса 3×20, проверка фраз-галлюцинаций Whisper, произношение чисел/аббревиатур/ссылок/кода в R5, диагностика и поставка в S0/S4/V8, переключатель без hold и вставка с просмотром по умолчанию (вопрос Автору §6.1), §5 вынесены за A–E, §6 разделён на открытые вопросы и зафиксированное Автором уточнение, порядок V3/V3a/V3b. Изменены `doc/ai/plans/README.md` (статус 0122) и `doc/ai/STATE.md` (строка «Голос»). Нормативные требования и D-*/ADR не менялись. Гейты: `doc-ids-check`, `ai-docs-check`, `index-check`, `blanklines-check`, `glossary-check`, `scaffold-check` — PASS; `make check` остановлен на предсуществующем `handbook-check` (устаревшие `internal/handbook/content/*/docs/extensions.txt`, этой задачей не затронуты). Push — по явному указанию Автора.

## 2026-12-29 — RS-0064: ёмкость и цена выборки, PLAN-0127 §2.2

На `b36dedcb` воспроизведена модель RS-0063 и сопоставлены четыре временные БД на одном потоке макросов Linux 7.3.11. [RS-0064](doc/ai/research/0064.index-layouts.md): хэши проекции совпали, компактный вариант с фильтром 73,20 МиБ. Субагенты `gpt-6.2-sol` проверили методику и ограничения вывода. Продукт, схема, права и лимиты не менялись; выбор в точке 1А и независимое утверждение остаются за Автором.

## 2026-12-29 — BUG-0172: исходники в каталогах target

D-290, [BUG-0172](doc/ai/bugs/0172.index-target-source-skip.md): убрано исключение по имени, политика SQLite `default-v2`, схема прежняя. `TestTargetDirectorySources` падал до правки, прошёл после. На Linux 7.3.11 NVMe 47 файлов и 8/8 мест со старым кэшем и с нуля. Проверены инвалидация без смены набора файлов, `-race` для индекса, CLI и инструмент. Субагент `gpt-6.2-sol` проверил diff; замечание о старой политике проверено отдельной пробой. Общий вопрос о защите родительских каталогов требует отдельного ревью, здесь механизм открытия не менялся. Независимого утверждения снимка нет.

## 2026-12-29 — PLAN-0127 §2.1: исходные отказы и профиль индекса

[QA-0112](doc/ai/qa/0112.index-linux-baseline.md): база `c3adadb7`, 80 серий, отдельная диагностика пяти корней и двух причин отказа Lua. Регресс `target` 1/2 и 7/8; проверка старого кэша на неизменённой политике тоже не прошла. Три субагента `gpt-6.2-sol` проверили методику, четвёртый — стенд; пробы выполнены координатором. Инвентаризация и контроль исходников дополнены после замечаний. BUG-0170, BUG-0171 и BUG-0172 открыты, политику и лимиты не меняли. Независимого утверждения нет.

## 2026-12-29 — PLAN-0127: проект работ по RS-0063

[PLAN-0127](doc/ai/plans/0127.plan-index-linux-external.md): работоспособность на Linux → проверка пользы → при сохранении только внешнее расширение. Три субагента `gpt-6.2-sol` разобрали дефекты, оценку задач и границы миграции; четвёртый проверил черновик. Сверены код и SPEC, уточнены независимость исправлений, предел выдачи, база измерений, сведение повторов и проверка Lua API до миграции. REQ-SEC-052 не позволяет использовать БД расширений как индекс. Это подготовка плана, не утверждение, не реализация и не закрытие дефектов.

## 2026-12-29 — RS-0063: ценность индекса и порядок исправлений

[RS-0063](doc/ai/research/0063.index-value.md): проверены путь чтения тёплого снимка и пять прямых переходов в Linux `init/main.c`. Локально на 13 исходниках `refs` дал 26 открытий, `sym` и grep — по 13. SSHFS не измерялся. Две модели SQLite только с макросами Linux заняли 239,45 и 769,46 МиБ, это не размер индекса продукта. Включена последовательность Автора: работоспособность на Linux → проверка пользы → при сохранении только внешнее расширение для всех языков. Предложено начать с BUG-0172 и проверки ёмкости; миграция не утверждена. Продукт и SPEC не менялись.

## 2026-12-29 — BUG-0173: тесты прав и пользовательский `permissions.yaml`

[BUG-0173](doc/ai/bugs/0173.test-permissions-user-store.md) ЗАКРЫТ: `NewSessionService` использовал `DefaultDir()`, поэтому тест `internal/core` с `ApprovalDirProject` писал `/tmp`-проекты в реальный пользовательский `permissions.yaml`. Помощник переведён на in-memory store (`cloneFile`, ветки `loadFile`/`saveFile`), `NewService` не менялся. Регрессы `TestNewSessionServiceKeepsRulesInMemory` и `TestDirectoryProjectGrantDoesNotTouchUserStore` падали до правки и прошли после; `go test ./internal/perm ./internal/core -count=1` и `-race` PASS; `make doc-ids-check blanklines-check readme-check code-docrefs` PASS. Независимое ревью снимка — за Автором.

## 2026-12-29 — QA-0111: Linux 7.3.11, замер сборки и поиска

[QA-0111](doc/ai/qa/0111.linux-kernel-index.md): 15 сборок на пяти корнях со штатными лимитами `e95cc399`. Полный индекс не получен, 10,933 с — медиана до отказа. На отдельном заголовке проверена граница 1000/1001; в NVMe сопоставлены наборы строк с `target` и без. Открыты BUG-0171 и BUG-0172. Код продукта и лимиты не менялись. Независимое утверждение не проводилось.

## 2026-12-29 — QA-0110: повтор сравнения карт функций

[QA-0110](doc/ai/qa/0110.index-file-outline.md): на `949e1bf0` выполнены 24 новых запуска. Полные карты A/B — 6/9 из 12, точные тройки 21/52 из 74. Прирост в три карты повторился, но целиком на двух Lua-файлах с ограничениями чтения или завершения. Для повторного вывода об экономии недостаточно пар с двумя верными картами. Данные и чувствительность опубликованы; независимого утверждения нет.

## 2026-12-29 — QA-0109: повтор A/B/C и точные цитаты

[QA-0109](doc/ai/qa/0109.index-navigation-guidance.md): на `949e1bf0` повторены 36 запусков, 120 замеров запросов и 20 замеров карт; дополнительно 30 пар с одинаковыми расширениями и тестами. Точные ссылки A/B/C 11/10/12 исходно и 10/12/11 в повторе. Подсказка повышает использование, но не прошла порог экономии в обеих сериях. Отмечены различия grep и refs. Оценка ответов не является утверждением снимка.

## 2026-12-29 — QA-0108: проверка цитат и повтор A/B

[QA-0108](doc/ai/qa/0108.index-navigation-ab.md): 32 новых запуска на `a6d2d25b`. Значения по смыслу верны у 26 ответивших, у 25 подтверждены и поля цитат; исходно 21 и 19. Направление медиан времени не повторилось. Сохранены сокращённые данные и пересчёт обеих серий без таблицы баллов по ID. Дополнительная ИИ-сверка ответов не заменяет независимого утверждения.

## 2026-12-29 — QA-0107: повтор технической приёмки

На `c2e81724` повторены тесты, race, покрытие, Wine и четыре корпуса по 20 серий. [QA-0107](doc/ai/qa/0107.plan-0123-acceptance.md) разграничивает языковой тест и матрицу интерфейсов, SKIP и FAIL. Большая смесь: 20/20 сборок дольше 2 с и на `c2e81724`, и на `b6c64b01`; p95 в пределах 500 мс. Открыт [BUG-0170](doc/ai/bugs/0170.index-mixed-build-time.md), код и критерии не менялись. Независимое утверждение не проводилось.

## 2026-12-29 — BUG-0169: исправление клика после переноса

[BUG-0169](doc/ai/bugs/0169.editor-click-wrap-hang.md), база `b6c64b01`: вместо поиска текста — границы визуальных строк в рунах; обработка всего видимого окна. До правки `TestEditorClickVisualRows/word_wrap` завис в `editor.go:2209`. При ревью выявлен сдвиг окна между кликами; `TestEditorClickKeepsScrolledTarget` воспроизвёл 19 → 21, теперь цель остаётся на месте. `go test ./internal/tui -run '^TestEditorClick' -count=10 -timeout=3s` и целевой `-race` прошли. UI-110 автоматизирован (80×24 → 60×24); артефакты `build/tui-tmux/UI-110*.txt`, `report.json`. Результаты общих проверок — в карточке. SPEC не менялась.

## 2026-12-29 — BUG-0169: зависание при клике в редакторе

[BUG-0169](doc/ai/bugs/0169.editor-click-wrap-hang.md) открыт, P1. Три стека GDB указывают на `setCursorForEditorCell` (`0cbe6253`): на последнем фрагменте без LF шаг поиска равен нулю. Отладчик отсоединён. На `949e1bf0` в отдельном tmux 80×24 ручной UI-110 воспроизвёл отказ с 100 символами, контроль с 20 символами ответил. Код не менялся; автоматический регресс, исправление и независимое ревью открыты.

## 2026-12-29 — QA-0110: карта функций одного файла

[QA-0110](doc/ai/qa/0110.index-file-outline.md): 24 живых прогона на 6 файлах. Пилот выявил отказ встроенного `grep` с `path` на файл; основная серия использовала GNU grep по одному файлу против `we idx file`, с одинаковым `read` у модели. Полные карты 7/12 против 10/12, диапазоны 22/74 против 56/74. В 6 парах с двумя полными картами медианы относительных парных затрат `idx` −12,7% wall и −20,8% токенов; общего ускорения на всех парах не установлено. Сохранены методика, эталоны и ответы. Продукт не менялся; независимое ревью не проводилось.

## 2026-12-29 — QA-0109: индекс и подсказка в системном промпте

[QA-0109](doc/ai/qa/0109.index-navigation-guidance.md): 36 живых прогонов на Go/Lua/Python/Bash, отдельно 120 замеров точного поиска и 20 замеров получения карты исходного файла. Подсказка увеличила использование `idx` с 2/8 до 8/8 структурных запусков без роста правильности относительно B, медианы времени и токенов выросли. GNU grep выиграл на точных запросах; `idx file` дал компактный обзор с подтверждёнными диапазонами. Код продукта и системный промпт по умолчанию не менялись. Независимое ревью не проводилось.

## 2026-12-29 — QA-0108: `we` с `idx` и без него

На снимке `a6d2d25b` выполнено 32 живых прогона на одной локальной модели (4 задачи, 16 пар). [QA-0108](doc/ai/qa/0108.index-navigation-ab.md) хранит ограничения строгого формата, отдельную сверку по смыслу, таймауты и парные разности. Выигрыш от наличия `idx` не подтверждён; доказательства бесполезности нет. Опубликованы ответы и измерения без потоков рассуждений, сценарии воспроизведения и пересчёта. Независимое ревью не проводилось.
## 2026-12-29 — Ссылки FEATURES.pdf

На 47060c1d `pdfinfo -url FEATURES.pdf` показал два адреса временного каталога. Новая проверка `make scaffold-check` воспроизвела отказ. После разрешения ссылок на файлы через GitHub и замены масок исследований в §6 все 10 адресов сверены с `origin/develop` через `git cat-file -e`; `make scaffold-check handbook-check doc-ids-check` прошёл.

## 2026-12-29 — Навигация по коду в документации

В README RU/EN и FEATURES убраны повторы, в IDEA §1.11 и FEATURES §2.10 описаны десять языков и пользовательские анализаторы (ADR-0090). Пересобраны PDF и справочник. `make idea-check handbook-check docs-i18n-check glossary-check scaffold-check` — успешно; `make index index-check` — успешно после обновления карт. `make check` остановлен на `TestStoreFilesAndMetadata`: в метаданных есть пользовательский Kotlin, тест ожидает штатный набор. С временным пустым `WE_IDX_ANALYZERS_DIR` отдельный `make index-test` прошёл; полный гейт не закрыт.

## 2026-12-29 (AI-ассистент) — D-289 / ADR-0090: пользовательские Lua-анализаторы индекса

- Основание: Автор — «Фактически я предлагаю ТОЛЬКО механический рефакторинг и подгрузку индексных расширений пользователя...»; пользовательский анализатор имеет приоритет, встроенный используется при ошибке; Kotlin — первый пример, не встраиваемый в бинарник; каталоги `internal/ext-idx` и `ext-idx`.
- Сделано: штатные 10 языков переведены на единый контракт `idx-<id>.lua` версии 1 (`contract`, `id`, `version`, `languages.extensions/kinds`, `analyze(language, src, max_rows)`) и перенесены в `internal/ext-idx/` (`go:embed`); добавлен загрузчик/реестр `internal/ext-idx/builtin.go` с отдельным пользовательским каталогом `~/.we/ext-idx/`, приоритетом пользователя, fallback на встроенный при ошибке/невалидном ответе, fail-closed конфликтами и диагностикой; `internal/idx` переведён на реестр расширений/видов и динамические метаданные SQLite; добавлен пример `ext-idx/idx-kotlin.lua` (не встроен).
- Тесты: `go test ./internal/ext-idx ./internal/idx ./internal/cmd ./internal/tools ./tools/indexmaps` PASS; покрытие `internal/ext-idx` 88,0%, `internal/idx` 80,4%; тесты Kotlin, приоритета/fallback, отдельного каталога `ext-idx`, инвалидации снимка, отклонения дескрипторов; `make blanklines-check readme-check doc-ids-check` PASS; `make index` обновил карты.
- Документы: PLAN-0123 §11, ADR-0090 ПРИНЯТО, `D-289` обновлён, PLAN-0126 отозван; SPEC REQ-IDX-008 уточнён; `STATE.md`. Остатки: `make lint` блокирован существующей находкой SA1012 в неизменённом `internal/idx/store_extra_test.go:137`; `go test ./e2e` — существующий/параллельный FAIL UI-038 (не связан с индексом); push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — BUG-0168 / D-288: thinking-уровень глобально и защита ключей с точкой

- Основание: сообщение Автора: «информацию о моделях мы храним в models.yaml, а у нас имена моделей попали в config.yaml; если в имени модели точка, то она превращается в перенос строки и получается битый конфиг. Предлагаю, если это возможно thinking уровень сохранять просто глобально».
- Первопричина: `internal/config/keymigrate.go` делил любой ключ по точкам, даже без legacy-алиаса, поэтому `model-thinking-levels` c `opencode-go/deepseek-v4.1-flash` превращался в вложенный mapping и ломал загрузку; `persistThinkingLevel` писал имена моделей в `config.yaml`.
- Исправлено: `internal/tui/commands.go` (`/thinking`/`Shift+Tab` сохраняют глобально `default-thinking-level`, очищают `model-thinking-levels`, при выборе модели применяется только явный суффикс `:level`); `internal/config/keymigrate.go` (YAML/JSON: ключ без известного алиаса сохраняется целиком, рекурсия только в дочерние mapping).
- Регрессы: `TestMigrateLegacyKeysPreservesDottedMapKeys`, `TestMigrateLegacyKeysJSONPreservesDottedMapKeys`, `TestPersistThinkingLevelGlobalWithDottedModel`, обновлённые `TestThinkingCommandDuringWorkingAppliesToCurrentRun`, `TestCycleThinkingUpdatesLiveSwitchAndPersists`, `TestModelSelectSuffixUpdatesThinking` — PASS.
- Документы: `SPEC-T`, `SPEC-D`, `manual.{ru,en}.md`, handbook, `D-288` (уточнение `D-287`), [BUG-0168](doc/ai/bugs/0168.config-dotted-model-key-corruption.md) ЗАКРЫТ; push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — выделение мышью: одинарный/двойной/тройной клик

- Основание: сообщение Автора: «Недостаток. По клику мыши пользователь ожидает выделения слова, при тройном клике — строки. Этого не происходит. Работает только при удерживании Shift.»
- Сделано: `internal/tui/selection_word.go` (состояние клика `mouseClickState` с окном ≤500 мс, `wordRangeAt` с joiner-сегментами `/~_.-+`, `editorSelection` и подсветка `highlightEditorSelectionLine`), `internal/tui/selection.go` (`gran`/`wordStart`/`lineStart` в `textSelection`, `beginWordSelection`/`beginLineSelection`, `extendSelection` с word/line-гранулярностью, `trimScrollbarCell` в `selectedText`), `internal/tui/editor.go` (жесты клика в редакторе и транскрипте: двойной — слово, тройной — строка, drag расширяет), `internal/tui/tui.go` (снимок отрисованных строк редактора `editorLinesRendered`/`editorTopRow`/`editorRowsRendered`, сброс жеста при скрытии редактора).
- Регрессы: `TestMouseClickInEditorSetsCursorWithoutText`, `TestMouseDoubleClickSelectsWord` (транскрипт + редактор), `TestMouseDoubleClickSelectsEditorWord`, `TestMouseDragSelectionWithoutShift` — PASS; полный `go test ./internal/tui/` — ok.
- SPEC: `SPEC-T` §5.9 уже требует «выделение (клик/двойной/тройной)» — поведение приведено к спецификации; документы не менялись. Push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — BUG-0167 / D-287: `/thinking` на лету и сохранение per-model

- Основание: сообщения Автора: «Можем сделать применение на лету?»; «Еще мне кажется уровень thinking нужно сохранять в конфиге. Как сделано в pi/opencode/codewhale?».
- Сделано: `internal/core/thinking.go` (`ThinkingSwitch`, `WithThinkingLevel`/`ThinkingLevelFrom`), `internal/core/agent.go` (уровень читается перед каждым запросом провайдера), `internal/tui` (`thinkingSwitch` в сессии, публикация в `requestContext`, `/thinking` и `Shift+Tab` сохраняют `model-thinking-levels` в `config.yaml` через `config.Service.Update`, синхронизация суффикса `:level` и сохранённого per-model уровня при выборе модели), `internal/cmd/thinking.go` (`withLiveThinking` — кламп по возможностям модели на каждом шаге), `effectiveModelRef` разбирает ссылку через `config.ParseModelRef` (работает для моделей с `:` в id).
- Регрессы: `TestRun_ThinkingSwitchAppliesToNextStep`, `TestRun_ThinkingWithoutSourceKeepsOption`, `TestThinkingCommandDuringWorkingAppliesToCurrentRun`, `TestCycleThinkingUpdatesLiveSwitchAndPersists`, `TestEffectiveModelRefOverridesSuffixAndColonModel`, `TestModelSelectSuffixUpdatesThinking`, `TestWithLiveThinkingClampsPerModelCapability` — PASS; известные падения `TestMouseDoubleClick*` относятся к незавершённым правкам Автора (`selection*.go`).
- Документы: `SPEC-D` Thinking, `SPEC-T` §5.4 и таблица `/thinking`, `doc/manual/manual.{ru,en}.md`, `D-287` (таблица внешних фактов pi 1.10.0 / opencode 2.6.6 / codewhale 0.10.4), [BUG-0167](doc/ai/bugs/0167.thinking-level-live-and-persist.md) ЗАКРЫТ; push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — PLAN-0123 закрыт: многоязычный SQLite-индекс и решения Автора

В `develop` сведены и проверены все срезы PLAN-0123: анализаторы 10 языков и Markdown через `SourceAnalyzer`/`idxlua.Builtin`, SQLite-хранилище с поколениями/безопасным Linux-открытием/свежестью по содержимому и `we idx export`, матрица 7 действий × CLI/агент/MCP, оптимизации `fix/0123-latency`. Добавлены интеграционные тесты `TestMain_IdxLanguagesIntegration` для каждого поддерживаемого языка, `TestPolyglotCorpus` (44/44), `TestPolyglotSmallProbe` (10/11/1), `TestStorageFreshnessSameSizeAndMtime`; покрытие `internal/idx` — 81,2%, `internal/idxlua` — 96,3%; `TestPerformanceGuards` — p95 41,6 мс.

Зафиксированы решения Автора: `D-282` (сторожевой p95 ≤500 мс вместо необоснованных 50 мс), `D-283` (на данном этапе Windows — только Wine-прогон на Linux, нативная Windows — отдельный план), `D-284` (gopher-lua v1.1.2 — известный upstream-баг, наш BUG-0162 закрыт с обходным путём и документацией в `doc/manual/extensions.{ru,en}.md`). Закрыты BUG-0158, BUG-0159, BUG-0160, BUG-0162; QA-0106 вынесен в отдельный план; обновлены SPEC/SPEC-Q/SPEC-W, план и README планов, BL-0007, TD-031, TRACE-MAP/TRACE, EVIDENCE, STATE и протокол [QA-0107](doc/ai/qa/0107.plan-0123-acceptance.md). Закрытие PLAN-0123 — решение Автора; независимое ревью снимка не заявляется. Push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — BUG-0166 / D-286: Enter применяет явный выбор стрелками

- Основание: сообщения Автора: `/thinking ` + выбор стрелками `high` + `Enter` без `Tab` выполняет `/thinking` вместо `/thinking high`; «Если пользователь выбирал стрелками и нажал ENTER (без TAB) — он должен получить ТО, что выбрал. Если пользователь не нажимал ни стрелки, ни TAB, тогда строка по нажатию ENTER не дополняется». Проектом оставлено ТОЛЬКО решение о переносе текста выбора по стрелкам в область ввода (ADR-0089/PLAN-0125/`D-285`, не утверждён).
- Исправление BUG (`D-286`): `internal/tui/editor.go` (`case "enter"` в live completion применяет `completionChoice` при совпадении `completionKey` и затем штатно отправляет); стрелки меняют только выбор в меню и текст не меняют. Регрессы `TestEnterAppliesExplicitThinkingSelection`, `TestEnterSubmitsThinkingWithoutSelection`, обновлённый sub-тест `TestEnterSubmitsTypedInputWithoutApplyingCompletion` (`/probe ` Down→beta + Enter; `/he`/`/thinking h` без выбора — как набрано); tmux `UI-004` и `TUI-CHECKS.tsv` обновлены; `REQ-TUI-048`, `AC-TUI-09`, `SPEC-T`, `SPEC-V`, manual RU/EN, handbook, ADR-0082 (уточнение), [BUG-0166](doc/ai/bugs/0166.enter-selected-completion.md) ЗАКРЫТ; push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — BUG-0166 / D-285: проект переноса выбора стрелками (не утверждён)

- Оформлено как проект только предложение переносить выбранный стрелками текст в область ввода: [ADR-0089](doc/ai/adr/0089-enter-explicit-selection.md) (ПРОЕКТ), [PLAN-0125](doc/ai/plans/0125.plan-tui-completion-preview.md) (ПРОЕКТ), `D-285` (проект); `Backspace`/`Esc` описаны как часть этого проекта. Всё остальное (явный выбор + `Enter`, отсутствие подстановки без стрелок/`Tab`) оформлено и исправлено как BUG-0166 (`D-286`), в проект не входит. Решение Автора по проекту не принято; push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — BUG-0165 повторно / D-281: общий префикс `@` по basename

- Основание: Автор сообщил, что первое исправление не работает: `@doc/C<TAB>` не даёт `@doc/CO` при `doc/CODING...` и `doc/.../CONFIG...`. Выяснено: полные пути сходятся только до `@doc/`, а по SPEC общий префикс имён (`CODING`/`CONFIG`/`core`) — `CO`.
- Уточнение спецификации: `REQ-TUI-048` (и `REQ-TUI-024`, `AC-TUI-09`, `SPEC-T`, manual RU/EN, handbook): каталоговая часть `@`-токена сохраняется, общий префикс считается ТОЛЬКО по basename совпадений-продолжений с сравнением без учёта регистра и регистром первого совпадения; единственное совпадение подставляет полный путь; substring/path/fuzzy не сужают префикс при наличии продолжений; при их отсутствии — прежнее правило по полным значениям. Пример `@doc/C` → `@doc/CO` закреплён нормативно; `D-281`.
- Реализация: `internal/tui/at_search.go` (`tabToken`, `prefixCount`, `commonFold`, `firstBase`), `internal/tui/layout.go` (`completeToken` использует `tabToken`); регресс `TestAtCompletionTabCompletesSharedNamePrefixAcrossDirectories` (до правки падал на `@doc/C`, после PASS); `go test ./internal/tui -run 'TestAtCompletion' -count=1` PASS; проверено на реальном `doc/` (`@doc/C` → `@doc/CO`, `@doc/COD` → `@doc/CODING-STANDARD`, `@doc/CON` → `@doc/CONFIG-`); [BUG-0165](doc/ai/bugs/0165.at-completion-fuzzy-prefix.md) обновлён; push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — ревизия PLAN-0123

Проведена ревизия [PLAN-0123](doc/ai/plans/0123.plan-polyglot-index.md) со сверкой SPEC, ADR-0086/0087, RS-0054 §6, RS-0062 и QA-0106; простой перечень расхождений дополнительно сверен моделью `bigpc-q4/qwen4-35b-a3b`. План уточнён: актуальный статус и диапазоны требований REQ-IDX-001…011/AC-IDX-001…005, §3 и форматы вне 11 языков явно вынесены из объёма, направления §4.1 не являются отдельными воротами, добавлены проверки REQ-IDX-010/AC-IDX-004 и `we idx export`, нативная Windows/QA-0106, решения Автора по BUG-0158/RS-0052 и BUG-0162, синхронизация SPEC-W/руководств/handbook/карт, независимое ревью и `make pre-release-check`; эталон этапа 5 приведён к 10/11/1 и корпусу 44/44. Развёрнутые находки — в [PLAN-0123 findings](doc/ai/plans/0123.findings.md). Нормативные требования и ADR не менялись; статусы трассировки не повышались.

## 2026-12-29 (AI-ассистент) — BUG-0165 / D-280: общий префикс `@`-автодополнения и fuzzy-совпадения

- Основание: сообщение Автора о `@doc/CODIN` + `Tab` (не дополняло до `CODING-STANDARD`, после `Down`/`Up` + `Tab` работало). Воспроизведено в raw TUI: в меню 20 кандидатов, кроме двух совпадений по началу имени, 18 подстрочных/fuzzy-совпадений; их общий префикс не начинался с введённого токена.
- Уточнение спецификации: `REQ-TUI-048` (и `REQ-TUI-024`, `AC-TUI-09`, `SPEC-T` §2.1.1/§5.2): для ранжированного/нечёткого поиска `Tab` считает общий префикс только по совпадениям-продолжениям (basename начинается с введённой части имени, без учёта регистра, включая точное имя в подкаталоге); substring/path/fuzzy не сужают префикс при наличии таких совпадений и остаются в меню для явного выбора; при их отсутствии учитываются все; лимит меню ≤20 не отбрасывает совпадения-продолжения при расчёте префикса.
- Реализация: `internal/tui/at_search.go` (`prefixMatch`, общий префикс/allPrefix), `internal/tui/layout.go` (`completeToken`); регресс `TestAtCompletionTabPrefixIgnoresSubstringAndFuzzyMatches` (падал ДО, PASS ПОСЛЕ); `go test ./internal/tui ./internal/cliui ./internal/cmd -count=1` PASS; manual RU/EN и handbook обновлены; `D-280`, [BUG-0165](doc/ai/bugs/0165.at-completion-fuzzy-prefix.md); push не выполнялся (`D-07`).

## 2026-12-29 (AI-ассистент) — AUDIT-0165: ошибки сессий qwen4/bigpc и доступ на apc/epc/midipc

По указанию Автора: «Найди ошибки в предыдущих сессиях в работе с моделью qwen4 на bigpc…» + «оформи аудит для истории и верни max-tokens: 131072» + «Проверь… node-apc, node-epc, node-midipc». Инвентаризация 18 сессий с `bigpc-q4/qwen4-35b-a3b`: 17 `completed`, 1 `provider_error` (сессия `20261228-185751`, idle timeout 90 с при занятом engine `--max-num-seqs 1` — штатное поведение `we`, не дефект); ошибки 500/503/400/`max-tokens(32768)` в журнале — cliproxy/opencode-go, не bigpc. Регрессия конфигурации: `max-tokens` снова 32768 после фикса 24.12 — возвращено `131072` (`we models model edit bigpc-q4 qwen4-35b-a3b --max-tokens 131072`, проверено). Доступ: `node-midipc` — ok (живой запрос → `OK.`); `node-apc` — `models.yaml` отсутствует («no models configured»); `node-epc` — узел недоступен (no route to host). Код `we` не менялся (минимальный дифф). Отчёт: [AUDIT-0165](doc/ai/audit/0165.qwen4-bigpc-sessions-audit.md); доказательства `build/audit-0165/` (вне git); остатки — §7 отчёта (решение Автора).

## 2026-12-29 (AI-ассистент) — PLAN-0123: перенос локальных наработок в develop

Локальные ветки/worktree перенесены в `develop`: анализаторы и регрессы C/C++, JS/TS, C#, Lua и Rust (faeb9bfd/b23d9933 и `feat/0123-polyglot-analyzer-integration`), ядро транзакций снимка `internal/idx/snapshot_tx.go`, in-memory проба `snapshot_storage_test.go`, NTFS-проба `snapshot_windows_probe_test.go`, проба задержки BUG-0158 (`internal/idx/bug0158_test.go`), `RS-0054 §6`, `RS-0062`, `doc/ai/research/idxsqlite/`, `doc/ai/research/testdata/plan-0123-sqlite/` и [QA-0106](doc/ai/qa/0106.plan-0123-native-windows.md) (подготовлено, не исполнено). Рабочий индекс не переключён.

## 2026-12-29 (AI-ассистент) — PLAN-0124: повторная проверка после закрытия

В [PLAN-0124](doc/ai/plans/0124.plan-xlog.md) внесена повторная проверка формальной приёмки на снимке `38a722be`: целевой `-race`, `make e2e-matrix-check`, `make windows-check`, `make tui-tmux-check` (95) прошли, `tui-width-check` — SKIP без DISPLAY, `make check` не завершился за 180 с; полный `-race` не подтверждён. Закрытие плана не заменяет формальную приёмку и независимое ревью.

## 2026-12-28 (AI-ассистент) — PLAN-0123: перенос Python и Rust

Из временных веток перенесены изолированные анализаторы Python и Rust и их проверки через валидатор хоста. Сохранён более полный разбор Bash из интеграционной ветки вместе с тестами очереди heredoc и отмены. Рабочий индекс не переключён; критерии свежести добавлены в BUG-0159, независимое ревью остаётся открытым.

## 2026-12-28 (AI-ассистент) — PLAN-0123, кандидат регресса BUG-0159

В отдельном worktree от `fd51a290` добавлен тест свежести Go и Markdown (перезапись и замена). Команда с тегом и критерии подключения — BUG-0159 §6: JSON v2 дал ожидаемые 4/4 падения, обычный `go test -count=1 ./...` прошёл. SQLite и сквозная приёмка не проверены.

## 2026-12-28 (AI-ассистент) — PLAN-0123: Lua и регрессы индекса

Добавлены изолированный Lua-анализатор, регрессы Bash, проверка `sym` через CLI/MCP и приёмочный тест свежести под тегом. `make check` прошёл с инструментами CI, `tui-width-check` — SKIP без DISPLAY. Тест свежести ожидаемо красный на JSON v2. Рабочий индекс не переключён; измерения и оставшиеся блокировки — [PLAN-0123 §7.1](doc/ai/plans/0123.plan-polyglot-index.md#71-промежуточная-интеграция).

## 2026-12-28 (AI-ассистент) — закрытие PLAN-0106 и PLAN-0124

По решению Автора оба плана закрыты; при возникновении проблем план переоткрывается либо оформляется отдельный дефект. Обновлены карточки, реестр и `STATE`. Формальная приёмка и независимое ревью PLAN-0124 не отмечены как пройденные.

## 2026-12-28 (AI-ассистент) — BUG-0164: видимый адрес ссылки

`terminal.hyperlinks: auto` оставляет URL в транскрипте при неизвестной поддержке OSC 8, в tmux и screen; действия со ссылками без OSC 8 сохранены. Регресс: UI-079 и тесты рендера TUI.

## 2026-12-28 (AI-ассистент) — PLAN-0123, штатный анализатор Lua

Добавлен встроенный сканер Lua в отдельной VM: функции, методы, вложенные области и статические вызовы `require`; лексические маски и статус `partial` без неподтверждённых диапазонов. Проверены эталоны RS-0059, независимый файл RS-0060 и новые размеченные случаи через валидатор хоста. Это структурный сканер, не общий валидатор синтаксиса Lua. Подключение к индексу и SQLite, проверка интерфейсов и независимое ревью остаются открытыми; JSON не изменён. Проверки `go test -race ./internal/idx ./internal/idxlua -count=1`, `make blanklines-check index-check` прошли; `make check` остановлен на G302 в неизменённом `internal/luadoc/generate.go:80`.

## 2026-12-28 (AI-ассистент) — BUG-0163: выбор темы

`/config theme` + Tab открывает редактор темы; Enter применяет выбранную тему, Esc сохраняет черновик без записи. Проверены регресс и UI-044 (tmux); обычное автодополнение не менялось.

## 2026-12-28 (AI-ассистент) — интеграция PLAN-0122

В `develop` объединены результаты открытого STT-пилота (RS-0048) и пакетной CPU-пробы (RS-0049) с уже сохранёнными изменениями индекса PLAN-0123.

## 2026-12-28 (AI-ассистент) — PLAN-0124, штатная схема журнала

`logger.yaml` и JSON принимают настройки `xlog.Config`, включая `rotate`; политика Lua и общий предел дискового пространства вынесены в отдельный файл. Старый формат по-прежнему читается. Сообщения INFO и выше не дублируют уже показанные результаты инструментов. У отправленного вопроса сохранён заголовок `You:` без префикса `> `. Тесты затронутых пакетов и 95 сценариев tmux пройдены; полный `make check` остановлен лимитом времени.

## 2026-12-28 (AI-ассистент) — PLAN-0124, штатная схема xlog

`logger.yaml` и JSON загружают штатную структуру с ротацией; отдельная политика сохраняет ограничения Lua и общий предел. При выводе результата инструментов журнал не дублирует его на INFO/WARN. На DEBUG видны только имена переданных полей схемы. У отправленного вопроса оставлен `You:` без `> `. Тесты пакетов, целевой `-race` и tmux (95 сценариев) прошли.

## 2026-12-28 (AI-ассистент) — PLAN-0124, Trace и цвет журнала

Компоненты получают `*logx.Logger`, подагенты не инициализируют `xlog` повторно. `tint` цветной в терминале и транскрипте по умолчанию, файлы ядра — без цвета без явного включения, Lua-файлы — без цвета. Проверки порога, маршрутов и tmux 80×24 — в [PLAN-0124](doc/ai/plans/0124.plan-xlog.md).

## 2026-12-28 (AI-ассистент) — PLAN-0124, закрытие этапа опытной эксплуатации

Проверен изолированный `fd51a290` с переданной матрицей xlog. Целевой `-race` и `make check` с версиями сканеров из CI прошли; ширина TUI — SKIP без DISPLAY. Формальная приёмка и независимое ревью не отмечены пройденными. Снимок, команды и остатки — [PLAN-0124](doc/ai/plans/0124.plan-xlog.md).

## 2026-12-28 (AI-ассистент) — PLAN-0123, первый штатный обработчик

`internal/idxlua`: встроенный Bash-скрипт из RS-0061, отдельная VM без полномочий расширений, пределы входа и ответа. Прямые тесты хоста в `internal/idx`, без переключения общего индекса. Независимая сверка выявила ошибки обработки heredoc, here-string, кавычек и фигурных скобок; добавлены регрессы. Корпус Bash проверен, сквозная приёмка CLI/MCP и SQLite остаётся открытой.

## 2026-12-28 (AI-ассистент) — PLAN-0123, восстановление документов после интеграции

Документы первого среза индекса выборочно возвращены из снимка, сохранённого перед интеграцией. Коллизии номеров с голосовой веткой устранены: исследования RS-0050…0061, решения D-278/279. SQLite — хранилище первой версии многоязычного индекса, а не «версия 3». Код классификатора и корпуса уже в `6b90cef4`.

## 2026-12-28 (AI-ассистент) — C.4: пакетное распознавание

- RS-0049 на базе `9bff4f5f`: два прогона `scripts/voice-batch-probe.py` для base и small на восьми фразах validation. Нормализованные ответы совпали. Установленная сборка без Vulkan; ускорение не измерено.

## 2026-12-28 (AI-ассистент) — C.2–C.3: открытый пилот RU/EN

- RS-0048 на базе `98ba9a77`: SHA-256 моделей и двух разделов validation проверены, стенд сравнил tiny/base/small на одинаковых 16 записях. Повтор base воспроизвёл WER. Отрицательные контроли с VAD: 0/18 непустых ответов. Только локальная обработка, микрофон и test не использовались.
- По замечаниям субагентов проверены происхождение и условия MTEB, добавлены проверка каталога и вывод версий инструментов. Веса, среда чтения и данные не входят в git.

## 2026-12-28 (AI-ассистент) — PLAN-0122, D-276: обязательный VAD

- По указанию Автора зафиксированы SPEC-D §5.12, проверка V3b и границы согласия на открытые записи и локальные модели. C.1 и стенд C.2 уже сохранены в `5467256e` и `6dc0e73d`. Веса и корпус в этот коммит не входят.

## 2026-12-28 (AI-ассистент) — PLAN-0122, подготовка C.2

- На `5467256e` с новым стендом `python3 -B scripts/voice-corpus-probe.py` — проверка структуры, разделения дикторов, дублей PCM и сводки. В `--smoke --vad` с локальным small-q5_1 проверен текстовый вывод через stdout: положительный контроль 5 слов, тишина и шум пусты. Команды и ограничения — RS-0047.
- По ревью добавлена минимальная численность групп, проверка вывода, идентификация бинарника и аппаратной платформы. Естественные записи не использовались, выбор модели не сделан.

## 2026-12-28 (AI-ассистент) — PLAN-0122: критерий остановки и пилот C.1

- Автор согласовал D-275: практическая граница и переход от B к C. На `f1a0af3c` с новым стендом проверены локальные small-q5_1 и large-v3-turbo-q5_0, языки RU/EN и auto, тишина и шум с Silero VAD и без. Команды, контрольные суммы, прерванные предварительные запуски и повтор по группам — RS-0046.
- По замечанию субагента для каждого отрицательного контроля проверены оба явных языка и auto, непустые ответы отделены от словесных. Новых записей микрофона не было. Пробу с естественной речью и выбор модели не подменять синтетикой.

## 2026-12-28 (AI-ассистент) — B.7: шкала отсчётов и момент остановки

- RS-0045: `python3 -B scripts/voice-clock-probe.py` на базе `f50ecf48`: 1920 случаев, 15 сочетаний задержки и размера блока, сравнение NUT и сырого PCM. На замечание ревью добавлен падавший до исправления тест отмены до публикации. Без микрофона и STT. Повторены `scripts/voice-meter-tmux.py --lifecycle` и `--pipes`.
- Для ранее недоступных гейтов восстановлена ссылка на доказательство BL-0004 из `4d7af41b`, реестр пересобран штатным генератором, исправлена подпись ссылки RS-0036. `make backlog-check doc-ids-check` без находок, `go test ./pkg/ext -run '^TestBeepExtensionSubagentEndEvent$' -count=1` прошёл. Приёмка и тесты не ослаблялись.

## 2026-12-28 (AI-ассистент) — R3: смена сессии и авария помощника

- RS-0044 §6: на `f50ecf48` с обновлённым `scripts/voice-meter-tmux.py` проверены `--lifecycle` дважды и `--pipes`. Смена сессии, отказ посредника и повторная штатная остановка — выход синтетического FFmpeg подтверждён через pidfd. Устранено зависание индикатора тестового стенда при ожидаемой диагностике аварии.

## 2026-12-28 (AI-ассистент) — PLAN-0122, B: D-274, каналы процессов

- Автор согласовал двусторонние каналы. `TestLuaInteractive` на `ad644abb` до реализации падал на неизвестной опции. После — `go test -race ./pkg/ext ./internal/cmd -run 'Test(LuaInteractive|ProcessPipes|LuaTask|ProductionLuaTasks|LuaCapture|LuaStream)' -count=10` прошёл. Проверка `scripts/voice-meter-tmux.py --pipes` и ограничения — RS-0044 §5.
- По ревью субагента `TestProcessPipes` воспроизвёл потерю данных при запоздалой проверке результата; исправлено. Интерактивный режим ограничен Linux до нативной проверки отмены на Windows. СПЕЦИФИКАЦИЯ, скил, справка и руководства RU/EN синхронизированы. Микрофон не открывался.

## 2026-12-28 (AI-ассистент) — RS-0044: синтетический IPC и индикатор

- На `db4fe13b` с новыми стендами `python3 -B scripts/voice-ipc-probe.py --period 0.1` и `python3 -B scripts/voice-meter-tmux.py` проверены остановка FFmpeg, EOF клиента, два источника, частота обновлений и сохранность черновика. По ревью добавлены проверка готовности по PCM, порядок AB/BA и замеры CPU. Микрофон не открывался. Контракт двусторонних каналов предложен, не реализован.

## 2026-12-28 (AI-ассистент) — RS-0043: две пробы микрофона

- На `e926c8b3` с согласия Автора проверены локальный физический вход, остановка, повторное открытие и отмена FFmpeg без записи аудио на диск, STT или отправки в сеть. После каждой пробы собственный поток отсутствовал. Измерения и ограничения в RS-0043.
- `python3 scripts/voice-capture-probe.py` — синтетическая проверка меток для блоков 160/1024/1600: 16000 отсчётов сохранено, 3200 исключено. По анализу субагента уточнена интерпретация буферизации; время доставки не равно времени захвата.

## 2026-12-28 (AI-ассистент) — PLAN-0122, B: синтетическая проба захвата

- RS-0042: `python3 scripts/voice-capture-probe.py` на базе `2feccc23` — границы PCM, 5 минут WAV, уровень, остановка и отмена процесса FFmpeg. По ревью уточнены ограничения меток progress и офлайн-окон RMS. Микрофон не открывался; живая проверка требует согласия.

## 2026-12-28 (AI-ассистент) — D-273: вывод ответа и Markdown

- Реализованы согласованные возможности A4. До правки на `8629bb94` новая проверка `TestVoiceFinalEvents` падала. После — `go test -race ./internal/cmd ./internal/tui ./internal/extapi -run 'Test(VoiceFinalEvents|PresentationCLI|ResponsePresented|AssistantMarkdown|ExtensionRenderersUsedByTUI|Events|AgentSettledSoundExtensionInvokesPaplay)' -count=5` прошёл, как и отдельная проба UI-080.
- Учтены замечания субагентов: отмена до записи, ошибки/короткие записи, повторная раскладка без повторного Lua-вызова. Новый сигнал не меняет код выхода CLI при ошибке writer. Ограничения в RS-0041.

## 2026-12-28 (AI-ассистент) — A4: RS-0041

- На `c5d8f634` с `TestVoiceFinalEvents` проверены продолжение, вызов инструмента, ошибка после обрыва и следующий успешный ход. `go test -race -count=1 -run '^TestVoiceFinalEvents$' -v ./internal/cmd` показал, что `agent_settled` опережает вывод в строчном TUI. Проба Markdown выявила четыре видимых маркера в каждом примере. Новое событие предложено, не реализовано.

## 2026-12-28 (AI-ассистент) — PLAN-0122, A3.5: передача результата процесса

- D-272: `we.task.deliver` резервирует stdout из текущего shortcut только для пустого редактора. Обработку завершает цикл ввода TUI, а не рабочий поток. Повторная проверка прав, приоритет ввода, отдельные insert и submit. UI-080 до реализации не дождался текста, после — увидел вставку и сохранил проверки Undo и диалога.
- По замечаниям субагента добавлены регрессы отзыва, повторного нажатия, смены сессии, отката и отказа при непустом черновике. `go test -race ./pkg/ext ./internal/tui ./internal/cmd -run 'Test(LuaTaskDelivery|ShortcutDeliveryPriority|ShortcutEditorLiteral|LuaEditorTransaction|ProductionLuaTasks|EditorGrantCheck)' -count=5` прошёл. Это не проверка распознавания или записи.

## 2026-12-28 (AI-ассистент) — PLAN-0122, A3.4: поток модели

- D-271: `we.model.stream`, `we.task.read`, предварительный текст отдельно от однократного итога. Тест `TestProductionRequestTasks` на `31fe3548` до реализации падал на отсутствующем методе. Локальный SSE с барьером проверяет выдачу до завершения запроса.
- По замечанию субагента воспроизведена выдача устаревшего текста между дедлайном и выходом исполнителя. `TestLuaStreamExpiredBeforeReturn` падал до исправления. `go test -race ./internal/cmd ./pkg/ext ./pkg/redact -run 'Test(ProductionRequestTasks|LuaStream|LuaTask|LuaRequestTasks|_StreamDecoderEveryByte)' -count=5` прошёл. Внешние модели не использовались.

## 2026-12-28 (AI-ассистент) — PLAN-0122, A3.2–A3.3: фоновые HTTP и LLM

- D-270: два адаптера поверх `we.task`, копирование параметров, без фонового `net-ask`, обязательная явная модель. Пример и контракт RU/EN, скил и SPEC-X синхронизированы. На `6f8ec67d` до реализации `TestProductionRequestTasks` падал на отсутствующей функции.
- `go test -race ./internal/cmd ./pkg/ext -run 'Test(ProductionRequestTasks|LuaRequestTasks|LuaTask|LuaBotWebSocket|ProductionLuaTasks)' -count=5` прошёл. Отдельно `go test -race ./pkg/ext -run TestLuaBotAsyncClients -count=3`: два WS-клиента, быстрый ответ до завершения медленного, отмена из Lua при отключении. Реальный внешний провайдер не вызывался.
- По ревью субагентов проверены синхронизация реестра, смена каталога, контекст и ограничения хоста. Паника адаптера изолирована, время отмены зависит от реакции транспорта. Поток и фоновые операции редактора не реализованы.

## 2026-12-28 (AI-ассистент) — PLAN-0122, A3.1: фоновые задачи Lua

- D-269: независимый допуск `session-tasks`, `we.exec.start` и опрос/отмена через `we.task`. До реализации `TestProductionLuaTasks` на `8bcac3b7` падал на отсутствующем методе. Тесты `TestLuaTask*`, `TestProductionLuaTasks`, `TestLuaCapture` с `-race` прошли пять раз. Документация и пример RU/EN, SPEC-X и скил обновлены.
- По замечаниям субагентов проверены каталог допуска, повторная проверка прав до запуска и выдачи, фиксация результата до финальной проверки. Ожидание файловой проверки ограничено; нативная Windows и асинхронные сетевые операции не проверены.

## 2026-12-28 (AI-ассистент) — RS-0040: анализ Hex

- Проверены выводы субагента по исходникам и лицензии Hex `449e6d60`. В PLAN-0122 добавлены проверки позднего PCM, переполнения и окончания речи. Внешний код не выполнялся и не переносился. Требования предложены к обсуждению.

## 2026-12-28 (AI-ассистент) — RS-0039: базовые пробы A3/A4

- На `ddf17a0b` с `-race` проверены реальный локальный WebSocket с подставной моделью (успех и дедлайн) и строчный TUI с Lua-переключателем временного контекста (0 → 1 → 0, единственный итог). Команды и ограничения в RS-0039. Реализация API не менялась.
## 2026-12-28 (AI-ассистент) — ADR-0088, PLAN-0124

Интеграция xlog и TranscriptWriter, регресс BUG-0161 до/после, тесты с TLS, `-race`, tmux 80×24 (regular/fullscreen с файлом и без). Обновлены руководства и справочник. Подробности и остаток — PLAN-0124. Общий `make check` блокирует glossary-check на ранее индексированных строках.

## 2026-12-28 (AI-ассистент) — D-277, журналирование

IDEA и SPEC: штатные параметры xlog, `tint`, TUI без файла через `TranscriptWriter`. REQ-E-040, REQ-OBS-001 и AC-OBS-01 — PLANNED до реализации и проверок. Код в этом шаге не менялся.

## 2026-12-28 (AI-ассистент) — BUG-0161, фильтр slog

Воспроизведён обход `-log-level=error` через slog. Для `run` и разового промпта добавлен временный порог. Регресс до/после, `-race` регресса и тесты cmd/log/llm — см. BUG-0161. Нужна сверка сообщения Автора.

## 2026-12-28 (AI-ассистент) — BUG-0154: пикер субагентов

Убрана линия задания под пикером, восстановлены Alt+Down и Alt+W на вкладке наблюдения. Регресс `TestSubagentPickerObservationDock` падал до исправления и прошёл после. Обновлены UI-058, SPEC-T и руководства RU/EN.

## 2026-12-28 (AI-ассистент) — §17: групповые объявления Go

- По решению Автора устранено противоречие §17. На базе `6db335cc` новый тест `documented_group_members` до правки гейта не получил ни одной из трёх ожидаемых диагностик. Исправленный гейт нашёл 592 пропуска в 62 файлах 28 пакетов.
- Добавлены только пустые строки в этих 62 файлах. `make blanklines-check` проверил 1001 файл; `go test -count=1 ./tools/blanklines ./pkg/redact/...` прошёл. Исключения для импортов и локальных групп проверены тестом.

## 2026-12-27 (AI-ассистент) — RS-0038: полный ответ и подсветка

- Уточнены примеры RU/EN: Mermaid следует за закрытием речи без обёртки. В PLAN-0122 добавлена V7a: полный вывод до звука и проверка опциональной подсветки. Реализация воспроизведения и измерение синхронизации впереди.

## 2026-12-27 (AI-ассистент) — SPEC-X и RS-0038

- D-267: нормативный перечень Lua API и сверка с VM, скилом и справкой RU/EN. На `0d44c79f` первая проба обнаружила четыре пропуска A2 в скиле. Регистрация сделана видимой существующему статическому гейту. По замечанию ревью проверены также поля контекста.
- Для PLAN-0122 зафиксированы общий объём A3 и проект формата voice-v1 с инструкциями RU/EN и тестами. Реального озвучивания нет.

## 2026-12-27 (AI-ассистент) — PLAN-0122, A2: редактор Lua

- D-266: отдельные разрешения чтения, изменения и отправки. UI-080 на коде A1 не выполнял новую пробу, после правки проверены вставка и undo. Профильные тесты с `-race` проверили откат, отзыв, буквальный текст, завершение ожидания проверки прав.
- По ревью субагентов сверены пути команд и `@`-вложений, проверка разрешений ограничена дедлайном, на чтении добавлена проверка управляющих символов. Отложенная отправка результата фоновой операции вне этого среза.

## 2026-12-27 (AI-ассистент) — PLAN-0122, A1: клавиши Lua

- D-268, BUG-0152: отдельный путь без tool/invoke. На `46a26d5b` UI-080 падал до изменения, после прошёл. Профильные `go test -race` для TUI, cmd и ext прошли.
- По замечаниям субагента убраны синхронная рассылка очереди событий и отказ всего расширения при дубликате. Описаны ограничения RU/EN. A2–A4 отдельно.

## 2026-12-27 (AI-ассистент) — RS-0037: интерактивные пробы

- tmux 80×24: BUG-0152 открыт, BUG-0153 исправлен. Синхронный exec задерживает ввод. Проверены выводы субагентов о клавишах, событиях и покрытии регресса.
- Правки агента по виджетам вошли параллельно в `36a5ca11` и `d6b10c17` (несмотря на атрибуцию в сообщении первого коммита). `go test -race -run 'TestIdleWidgetInvalidation|TestUIHost' ./internal/tui` прошёл. Доработан UI-080: отдельное доверие тестовому проекту и разрешение таймера; изолированный прогон прошёл.

## 2026-12-27 (AI-ассистент) — RS-0037: этап A, Lua API

- На `4d7af41b` составлена матрица возможностей и ограничений. Две временные пробы Go overlay: 50 обновлений подмены UI и совпадение текста события с итогом core при обычном ответе и продолжении. Профильные тесты четырёх пакетов прошли; команды и границы в RS-0037.
- До изменения API остаются проверки в интерактивном TUI, длительной операции и доставки событий в Lua. Аудио не использовалось.

## 2026-12-27 (AI-ассистент) — PLAN-0122: голосовой ввод и вывод

- По BL-0005 подготовлен черновик: проверка Lua API и условная доработка, отдельно захват, распознавание RU/EN, выбор синтеза и вывода, затем расширение. BL-0006 отделён от приёмки диктовки.
- Сверены регистрация клавиш и состав событий на `4d7af41b`. Динамические пробы и аудиоиспытания запланированы, не выполнены. SPEC и код не менялись.

## 2026-12-27 (AI-ассистент) — BL-0004: высокий тон `beep`

На базе `c1ffe363` Lua-регрессия до правки измерила 88 переходов за 0,1 с у старого `pip.wav` и обнаружила, что он не обновляется. После правки прошли `go run ./tools/luatest extensions/beep`, `go test ./pkg/ext -run '^TestBeepExtension' -count=1`, `we ext lint/test` и проверка `luadoc`: одиночный тон 1320 Гц, 0,16 с; байты двойного сигнала 880 Гц не изменились. `make check` прерван лимитом времени на tmux; оставшиеся цели прогнаны отдельно, включая `make tui-tmux-check` (UI-091, `build/tui-tmux/report.json`). SPEC-D §5.6 не менялся. Сравнительное прослушивание, установка и независимое ревью остаются открытыми. `backlog-check`, `lessons-check` и `doc-ids-check` пропущены: в локальном `ai-rnd` нет нужных инструментов.

## 2026-12-27 (AI-ассистент) — Tab до развилки

D-264, [RS-0036: автодополнение до развилки](doc/ai/research/0036.tab-completion.md), база `df7326c2`. До исправления `TestConfigCommandLineThemeTabBranch` получал `catppuccin`, `TestAtCompletionHiddenBranch` терял 21-й вариант. После: `go test ./internal/tui ./internal/cmd ./internal/cliui`, `make tui-tmux-check` (UI-004/036/044). Субагенты помогли с CLI, line-редактором, SPEC, руководствами и tmux.

## 2026-12-27 (AI-ассистент) — PLAN-0121: оболочки S3

База `ea77a2a6`. Подготовлен проект [ADR-0085](doc/ai/adr/0085-windows-shell-contract.md). `make windows-check` под Wine проверил команду `cmd.exe` через Job Object, окружение, CRLF, stdout/stderr и код завершения. Две пробы PowerShell кросс-компилируются; исполнение отложено. Продуктовые контракты не менялись.

## 2026-12-27 (AI-ассистент) — PLAN-0121: файловые проверки S2

База `39e8711a`. `make windows-check` проверил границу рабочего каталога через встроенный `write`. Добавлены нативные тесты NTFS и проверка их наличия в манифесте; запуски ACL и junction отложены до S6. Инструкция — [QA-0105](doc/ai/qa/0105.windows-linux-acceptance.md).

## 2026-12-27 (AI-ассистент) — PLAN-0121: обязательная изоляция

На базе `df7326c2` `python3 scripts/wine-cli-acceptance.py` проверил отказ запуска `run` и `tui` при обязательной, но отсутствующей системной изоляции, код 1 и отсутствие запросов к провайдеру. Контрольные CLI/JSON/RPC без временной политики прошли. Изменены только тесты и документы.

## 2026-12-27 (AI-ассистент) — S3: отмена дерева процессов

[BUG-0150](doc/ai/bugs/0150.windows-job-cancel.md) воспроизведён на базе `eb783f0f`: живой потомок, код ожидания 258. Для `windows/cmd/we` добавлен Job Object. После ревью проверены владелец потока и завершение при закрытии Job. `WE_WINE_SMOKE=1 go test -count=2 ./windows/cmd/we -run TestWindowsWineSmoke` прошёл. Остаток: нативная приёмка, PowerShell и отдельные контракты расширений.

## 2026-12-27 (AI-ассистент) — слияние `develop`

Сведены изменения `5d78b001` и `597a06de`: сохранены реестр бэклога и новые свидетельства проверок TUI/Wine, ссылки приведены к строгим ID, карты индекса пересобраны. `make check` завершился успешно с `gosec` v2.29.0; проверка ширины эмуляторов пропущена (нет DISPLAY), `make govulncheck-check` выполнен отдельно с v1.9.0. Артефакты 93 проверок TUI — `build/tui-tmux/report.json`. `make windows-test-build` собрал восемь тестовых EXE; исполнение под Wine в этом прогоне не проверялось.

## 2026-12-27 (AI-ассистент) — реестр backlog и строгие ID документов

Введены реестр `doc/ai/backlog/` (`BL-NNNN`, статусы-степени внедрения, живой документ; `make backlog-check`; BL-0001..BL-0003 — В ПЛАНАХ) и строгие ссылки на документы `doc/ai` с префиксом класса и номером (`doc/ai/DOC-IDS.tsv`, `make doc-ids-check`: находок 0). Ссылки в `doc/ai`, `doc/SPEC`, `AGENT-LOG.md`, `FEATURES.md`, `IDEA.md` мигрированы; PDF IDEA/FEATURES и handbook пересобраны. `make brief` показывает бэклог. Проверено: `make backlog-check doc-ids-check ai-docs-check scaffold-check handbook-check index-check docs-i18n-check glossary-check norm-map-check regressions-check agent-review-check parity code-docrefs blanklines-check scripts-check` — PASS.

## 2026-12-27 (AI-ассистент) — S4/S5: PNG от вставки до ответа модели

После объединения с `develop` (`597a06de`) `python3 scripts/wine-tui-smoke.py --clipboard` проверил Ctrl+V → разовое маскирование → локальную фикстуру `mock/beta` → ответ `PNG confirmed` в TUI. В L7 добавлены снимки обоих запросов подтверждения и ответа. Исходное имя файла в последнем сообщении не передано; данные PNG совпали. Нативная приёмка остаётся отложенной.

## 2026-12-27 (AI-ассистент) — S4: буфер обмена под Wine

На базе `9a148da9` проверены пять сценариев WinAPI, вставка текста и PNG через Ctrl+V в `we.exe` в изолированном Xvfb. `python3 scripts/wine-tui-smoke.py --clipboard` сверяет байты вложения и не использует рабочий стол пользователя. Добавлен обязательный L7 в [QA-0105](doc/ai/qa/0105.windows-linux-acceptance.md). Нативный стенд отложен.

## 2026-12-27 (AI-ассистент) — выделение в истории Alt+Down

[BUG-0149](doc/ai/bugs/0149.prompt-selection.md), база `9a148da9`: обработка мыши и подсветка учитывают окно истории. Проверены `go test ./internal/tui -run 'Selection|PromptPanel'` и `make tui-tmux-check` (UI-072).

## 2026-12-27 (AI-ассистент) — критерии Linux для PLAN-0121

База `61264032`. Добавлены [QA-0105](doc/ai/qa/0105.windows-linux-acceptance.md) и строгий прогон `make windows-linux-acceptance`. Субагенты подготовили фикстуры CLI/JSON/RPC, запуска процессов, Lua и MCP. На Linux с Wine отдельно проверены эти сценарии и сохранение модели через меню TUI. При одновременном создании трёх префиксов закончилось место в `/tmp`; последовательный повтор прошёл. Приёмка S0–S5 и S6 не объявлялась.

## 2026-12-27 (AI-ассистент) — S4: интерактивный TUI под Wine

База `945302aa`. Воспроизведён принудительный line mode. Подключены Win32-консоль и отдельная обёртка Wine для байтового ввода и размера терминала. Субагенты помогли с диагностикой, тестами кодировок и tmux, ревью ввода. Под Wine проверены интерактивный выбор модели, повторное открытие, русская строка и resize без отправки запросов. Остаток: [PLAN-0121](doc/ai/plans/0121.plan-windows-native.md) — нативное исполнение не проверено.

## 2026-12-27 (AI-ассистент) — S2: пути, сессии и индекс

На базе `2b42c7d6` субагенты подготовили тесты сессий и индекса, при ревью выявлен [BUG-0148](doc/ai/bugs/0148.wine-prefix-cleanup.md). Воспроизведено на макете, исправлена очистка профиля Wine. После уточнения тестов кэша, путей и регистра `make windows-check` прошёл. UNC проверен без доступа к сети, нативная приёмка отложена.

## 2026-12-27 (AI-ассистент) — S2: настройки и конкурентная запись

На базе `a95f7ad3` добавлены два теста Windows. Субагенты подготовили тест журнала, предложили сценарий настроек и проверили изменения. Уточнена проверка отказа именно на `rename`. Воспроизведён сбой создания каталога с кириллицей в Wine при `LC_ALL=C` из Makefile. После задания `C.UTF-8` дочернему Wine прошли `make windows-check` и `LC_ALL=C WE_WINE_SMOKE=1 go test -count=3 -run TestWindowsWineSmoke ./windows/cmd/we`. Нативные испытания не проводились.

## 2026-12-27 (AI-ассистент) — кросс-компиляция тестов S1

На базе `b1b85f2d` добавлена цель `windows-test-build` для восьми пакетов. Субагенты сверили состав пакетов, ограничения S0a и первую версию скрипта. После ревью добавлены перечни символов и контрольные суммы обоих приложений. `make windows-check` с Wine и `sha256sum -c dist/windows-tests/SHA256SUMS` (10 файлов) прошли. Сборка тестов не означает их нативного исполнения. ADR-0084 не менялся.

## 2026-12-27 (AI-ассистент) — проверки S0a

На базе `a101d94f` субагенты проверили потребителей блокировок и подготовили тест графа. Независимая проверка пробного подключения только в `main` выявила сбой сборки старой команды и отсутствие блокировок в тестовом процессе Windows. Пробный перенос не включён. Добавлены сборка команд и запуск `TestRotatingWriterRotationAndPrune` под Wine; `make windows-check` прошёл. Граница подключения для самостоятельных потребителей остаётся открытой.

## 2026-12-27 (AI-ассистент) — S0 и начало S0a, Windows

Уточнены IDEA и SPEC D/F/G/I/M. На базе `5a0feecd` перенесён Wine-тест: до добавления `windows/cmd/we/main_windows.go` он падал на отсутствии реализации. После переключения Makefile `make windows-check` прошёл, `--help` и `--version` под Wine совпали побайтно при одинаковом времени сборки. Linux-команды не импортируют `windows/`. Нативная приёмка отложена; перенос адаптеров впереди.

## 2026-12-27 (AI-ассистент) — gosec G115 и G302

На базе `3401e756` тест `TestDecimalDelayBounds` до изменения показал деление на ноль и отрицательную задержку при искусственных неположительных единицах (штатные вызовы положительны). После перехода на `ParseInt` с проверками единицы и предела до умножения тест проходит. Для статического шаблона `we init` сохранены права `0644` и обосновано точечное исключение G302. `make gosec-check` и профильные тесты `internal/llm`, `internal/core` прошли; контракт не менялся.

## 2026-12-26 (AI-ассистент) — матрица Windows и локальная проверка

Автор утвердил целевую матрицу `REQ-E-013` (PLAN-0121, S0). Временная утилита `dist/react-doc/check.go` попадала в `gofmt` и покрытие Go независимо от `.gitignore`. После форматирования перенесена в `/tmp` вне модуля. Пороги и состав проверок не менялись.

## 2026-12-26 (AI-ассистент) — S0 поддержки Windows

Автор утвердил ADR-0084 (`D-263`). Добавлены `REQ-E-013`, `AC-WIN-01`. В [PLAN-0121](doc/ai/plans/0121.plan-windows-native.md) внесены карта переноса и исходные свидетельства `3401e756`: `make windows-check` с Wine, компиляция тестов семи пакетов. Реальная Windows не проверялась. Остаток — согласование матрицы и требований до переноса.

## 2026-12-26 (AI-ассистент) — проект поддержки Windows

Подготовлены [ADR-0084](doc/ai/adr/0084-windows-native.md) и [PLAN-0121](doc/ai/plans/0121.plan-windows-native.md). Разделены кросс-сборка, Wine и отложенная нативная приёмка. Код и SPEC не менялись, решение за Автором.

## 2026-12-26 (AI-ассистент) <small-tails> — закрыты мелкие остатки: UI-107 и EOF-маркеры

- `/init`: добавлен tmux-сценарий `UI-107` (`scripts/tui-tmux-test.py`, `TUI-CHECKS.tsv`): fullscreen `/init` (отмена `n`, подтверждение `y`, `created:`, `[Context] project AGENTS.md`, повторный отказ) и regular `/init CLAUDE.md`; `make tui-tmux-check` PASS — 93 проверки. Обновлены `QA-0104`, PLAN-0119 (`UI-107`), `we-tui-testing` SKILL (`UI-001..107`, `/init`), `TRACE-MAP`/`TRACE`, `EVIDENCE`.
- Маркеры исходников: `// EOF: "<имя>"` добавлены в 61 Go-файл без маркера; `tools/confdocs` теперь генерирует `// File: "docs_gen.go"`/`// EOF: "docs_gen.go"`, `docs_gen.go` перегенерирован; все Go-файлы имеют `// File:` и `// EOF:`.

## 2026-12-26 (AI-ассистент) <bug-0147-fix> — BUG-0147 закрыт: изоляция WE_OFFLINE в тесте

- [BUG-0147](doc/ai/bugs/0147.cli-test-offline-env-leak.md): в `TestStartupRejectsMissingRedactionLibrary` добавлен `t.Setenv("WE_OFFLINE", "")`; `--offline` больше не оставляет переменную окружения процессу и не ломает последующие тесты `internal/cmd` (doctor/proxy, многократный прогон). Регресс: `go test -count=2 -tags we_firefox_mcp ./internal/cmd` PASS (`dist/bugs/0147/before.log` FAIL до, `after.log` PASS после); `go test -count=2 ./internal/cmd` и целевой `-race` PASS; `make ai-docs-check`/`index-check` PASS; push не выполнялся.

## 2026-12-26 (AI-ассистент) <plan-0101-closed> — Автор закрыл PLAN-0101

- Автор 2026-12-26 утвердил закрытие PLAN-0101 (зрелость Lua API, обязательные этапы 1–2): статус → `ВЫПОЛНЕНО (этапы 1–2; этап 3 — ROADMAP)`, строка `plans/README.md` обновлена, в план добавлена запись о закрытии. Этап 3 (`handoff`, `git-checkpoint`, `git-commit`, `guard`, `model-router`) остаётся в `ROADMAP.md`.

## 2026-12-26 (AI-ассистент) <adr-0081-approved> — Автор утвердил ADR-0081

- Автор 2026-12-26 утвердил ADR-0081 (панели над редактором TUI): статус ADR-0081 → `ПРИНЯТО (реализовано 2026-12-25; утверждено Автором 2026-12-26)`; строка `adr/README.md` → `ПРИНЯТО (реализовано)`; `D-254` → `ПРИНЯТО И РЕАЛИЗОВАНО`. Реализация `f150fd93`, `UI-102`.

## 2026-12-26 (AI-ассистент) <adr-0067-approved> — Автор утвердил ADR-0067

- Автор 2026-12-26 подтвердил ADR-0067 (браузерный OAuth-PKCE для Lua): статус файла → `ЗАМЕНЕНО ADR-0069 (D-205); ПРИНЯТО И РЕАЛИЗОВАНО (D-203, D-204)`; `D-203` → `ПРИНЯТО И РЕАЛИЗОВАНО`; строка `adr/README.md` уточнена (`реализовано`). Остаётся обнаружение моделей у вендоров.

## 2026-12-26 (AI-ассистент) <bug-0147> — открыт BUG-0147: утечка WE_OFFLINE между тестами

- Открыт [BUG-0147](doc/ai/bugs/0147.cli-test-offline-env-leak.md) по утечке `WE_OFFLINE` из `TestStartupRejectsMissingRedactionLibrary`: тест вызывает `Main` с `--offline` без изоляции окружения, переменная остаётся в процессе и ломает последующие тесты `internal/cmd` (doctor/proxy, особенно с многократным прогоном и в `make pre-release-check`). Первопричина и план фикса — в карточке; `dist/bugs/0147/before.log`; код не менялся; push не выполнялся.

## 2026-12-26 (AI-ассистент) <adr-0055-approved> — Автор утвердил ADR-0055

- Автор 2026-12-26 утвердил ADR-0055 (системный промпт: гибридная разметка, секции `# Tools`/`# Model`/`# Environment`). Статус ADR-0055 и строка `adr/README.md` → `ПРИНЯТО (реализовано, PLAN-0104 ВЫПОЛНЕНО)`; `D-171` → `ПРИНЯТО И РЕАЛИЗОВАНО`; PLAN-0104 добавлен в реестр `plans/README.md`.

## 2026-12-26 (AI-ассистент) <pre-release-check> — цель make pre-release-check

- Добавлена цель `make pre-release-check`: последовательно запускает `sbom`, `release-check`, `test-race`, `e2e-matrix-check`, `redact-corpus-check`, `ext-pilot-check`, `check-external`, `itest`, firefox-tag тесты, дополнительные fuzz-цели, `windows-check`, `build-linux-arm64`, `build-redact`, `docs`; PATH дополняется `$(CURDIR)/bin` для закреплённых инструментов; цель добавлена в `.PHONY`/help, описана в `AGENTS.md`, `SPEC-M`, `SPEC-R`.
- Проверены компоненты цели в отдельном чистом worktree: release-check PASS (check PASS), test-race PASS, e2e-matrix-check/redact-corpus-check/ext-pilot-check/check-external/itest/windows-check/build-linux-arm64/build-redact/docs PASS; дополнительные fuzz-цели PASS; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) <we-init> — `we init` и `/init` закрывают ADR-0083 и PLAN-0119

- ADR-0083 принято, PLAN-0119 выполнен (7/7), протокол [QA-0104](doc/ai/qa/0104.agents-md-init.md); `D-261` — ПРИНЯТО И РЕАЛИЗОВАНО. Номер требования исправлен: `REQ-CLI-010` (номер `REQ-CLI-009` занят единым синтаксисом длинных флагов, BUG-0146), `REQ-TUI-049`, `AC-CLI-05`, `AC-TUI-10`.
- `internal/core/project_init.go`: шаблон `ProjectInstructionsTemplate`, `CreateProjectInstructions` (preflight + `O_EXCL`, без перезаписи, без частичного создания), `ContextFiles`; `internal/cmd/init.go`: `we init [dir] [--yes] [--claude]` (TUI-диалог на TTY, `--yes`, коды 0/1/2, `~`); `internal/tui/init.go`: `/init [AGENTS.md|CLAUDE.md] [--claude]` с подтверждением y/n, перечитыванием контекста, блоком `[Context]` и запросом доверия для недоверенного проекта. `internal/tools/guard.go` не менялся — hard-deny `REQ-SEC-030` сохранён.
- Тесты: `internal/core/project_init_test.go`, `internal/cmd/init_test.go`, `internal/tui/init_command_test.go`; обновлены SPEC (ядро, `SPEC-D`/`F`/`V`/`W`/`Q`), `TRACE-MAP`/`TRACE`, `EVIDENCE`, manual RU/EN, man RU/EN, handbook и golden `/help`; `make commands-check`, `make trace-check`, `make handbook-check`, `make docs-i18n-check`, `make man-check` PASS; цели `make check` до локального `gosec` PASS; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) <single-dash-flags> — BUG-0146: длинные флаги с одним дефисом

- [BUG-0146](doc/ai/bugs/0146.single-dash-long-flags.md): ручные парсеры флагов CLI/TUI (`internal/cmd`, `internal/config`, `internal/tui`) признавали только `--name`; `-html` в `/export` становился путём. Добавлен helper `splitOption` (Go `flag`-соглашение: `-name` ≡ `--name`, `-name=value` ≡ `--name=value`, `-` — операнд, `--` — конец опций) и переведены все ручные парсеры, включая long-флаги расширений и completion.
- Регресс: `internal/{cmd,config,tui}/single_dash_flags_test.go` (`Test*SingleDash*`, `TestSplitOption`); до исправления `TestSessionTransferSingleDashHTMLFlag` падал (`dist/bugs/0146/before.log`), после — PASS (`after.log`); Go-тесты пакетов и полный `PATH=$PWD/bin:$PATH make check` PASS (`dist/bug0146-check.log`).
- Документы: `REQ-CLI-009`, `SPEC-D` §2.5, `SPEC-C`, `TRACE-MAP`/`TRACE`, manual RU/EN, handbook; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) <priv-guard> — процессная защита Bash перенесена из ветки

- `--priv-guard-off`, `/priv-guard-off`, `/priv-guard-on`, `/priv-guard`: состояние процесса, не сохраняется между запусками, режим прав его не меняет; предупреждение при отключении; `/priv-guard` только показывает состояние.
- `REQ-SEC-059`, `AC-SEC-08`, `D-262`, `UI-106`, `QA-0103`; перенесено из `feat/0083-priv-guard` с перенумерацией `D-256`→`D-262` (коллизия с `/clr`) и `UI-103`→`UI-106`.
- Проверки: `TestPrivGuard*`, tmux `UI-106`, полный `PATH=$PWD/bin:$PATH make check` PASS (92 проверки tmux); push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) <we-compact> — `/compact` не блокирует редактор

- [BUG-0145](doc/ai/bugs/0145.compact-tui-freeze.md): сверены pi и OpenCode; `SPEC-T` уточняет индикацию, один Esc и сохранение черновика и истории. Подготовка сводки вынесена из цикла событий, применение остаётся на стороне TUI после успешной записи архива.
- [QA-0102](doc/ai/qa/0102.compact-tui.md): `UI-105` воспроизводит зависание на `f150fd93`, после исправления проходит в fullscreen и regular. При интеграции перенумерованы BUG/QA/UI и сохранены `/clr`, `/todo` и PLAN-0117.

## 2026-12-26 (AI-ассистент) <integrate-pending> — незавершённые правки объединены в develop

- Закоммичены накопленные D-252/D-253/D-256/D-257/D-260, BUG-0139/0141/0143/0144 и остатки прогона (коммит `931c10d8`); перед коммитом полный `PATH=$PWD/bin:$PATH make check` PASS.
- `develop` перебазирована на `origin/develop` (перенос `ai-rnd` 0.0.3, план `we init`); конфликты AGENT-LOG/STATE/DECISIONS/ADR/index разрешены, общие ID черновика `we init` перенумерованы в `REQ-TUI-049`/`AC-TUI-10`, карты перегенерированы (коммит `906bc44a`; `make ai-docs-check trace-check index-check blanklines-check readme-check scaffold-check` PASS).
- Остаток: ветки `fix/0082-compact-cancel` и `feat/0083-priv-guard` перенесены далее отдельными коммитами `757a7e48` (BUG-0145 / QA 0102 / UI-105) и `d84f757e` (D-262 / QA 0103 / UI-106); push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) — объём контекста ReAct

- Уточнены состав истории, лимит вывода инструмента и влияние кэша и компакции на контекст (`doc/ARCHITECTURE.md` §3а).

## 2026-12-26 (AI-ассистент) — цикл ReAct в архитектуре

- `doc/ARCHITECTURE.md` §3а: два запроса к модели, типы блоков, инструменты и кэш. На базе `5edd6330` обе схемы отрисованы `pkg/mermaid` без предупреждений (58 и 63 колонки). `make check` блокируют прежние 25 ссылок (`dist/react-doc/check.log`).

## 2026-12-26 (AI-ассистент) <ai-rnd-process-remainder> — перенос остатков `ai-rnd` 0.0.3 из веток `chore/0081-*` ([AUDIT-0136](doc/ai/audit/0136.ai-process-audit.md))

- Основание: указание Автора 2026-12-26: «Давай перенесем, все, что имеет ценность и удалим лишние ветки» (после сводки незамердженных веток).
- Ревизия веток: `fix/0108-cd-display-path` и `fix/0116-terminal-width-calibration` уже полностью в `develop`; `chore/0081-ai-rnd` (коммит `00912580`) и его merge-обёртки (`chore/0081-integration`, `chore/0081-pr-update`) — не перенесены. Гейты реестра регрессий из `00912580` в `develop` уже действуют в переписанной форме (`c947119a`, `b0862b2b`), поэтому перенесены только отсутствовавшие части: `SPEC-G` §6, `SPEC-M` §6 (детали статусов реестра), «Решения и ревью» в `AGENTS.md`, «Решения и ИИ-ревью» в `checklists/secure-development.md`.
- Отчёт аудита перенесён под новым номером 0136 (номер 0081 в `doc/ai/audit/` занят `0081.full-audit-before-release.md`); ветки `chore/0081-*` и `fix/0108-*`, `fix/0116-*` удалены (в `develop` изменения есть полностью или перенесены).
- Документы: `doc/ai/audit/0136.ai-process-audit.md`, `doc/ai/STATE.md`, `AGENT-LOG.md`; `doc/SPEC/SPEC-G-test-basis.md`, `doc/SPEC/SPEC-M-release-process.md`, `AGENTS.md`, `checklists/secure-development.md`; push не выполнялся (`D-07`).
## 2026-12-26 (AI-ассистент) <d253-0117> — PLAN-0117 выполнен и принят

- `AC-EXT-23/24/25/26` переведены в PASS; [QA-0101](doc/ai/qa/0101.lua-deferred-recovery-acceptance.md), PLAN-0117 ВЫПОЛНЕНО, ADR-0080 и `D-253` закрыты. Таймеры подключены к CLI/TUI/RPC, исправлены повторяемость fixture, наследование `WE_AGENT_DIR`, `OP_MOVEN`, foreign TUI scope; добавлены тесты отзыва, рестарта, очереди и квот.
- Recovery-хук реализован как отдельный `recovery.lua` (тело функции ≤2 КиБ) с отдельным правом `recovery-proposal`, манифестной подпиской `provider_recovery_proposal` и точным grant на путь установки. Go компилирует ограниченный байткод и вызывает его в новой безбиблиотечной Lua-VM с закрытым входом `reason/attempt`, проверкой снимка/прав до и после вызова и перед отправкой; без участника или grant сохраняется Go-only путь, ошибка активного хука закрывает кандидата. CLI text/JSON/RPC, TUI и субагенты используют общий `core.RecoveryProposals`.
- Проверки: целевые race-тесты `internal/cmd`/`internal/core`/`internal/llm`/`pkg/ext`, полные Go-пакеты, `make coverage-check` (56 пакетов ≥80%, лог `dist/d253-final-coverage.log`), `make lua-skill-check` (114 символов, 39 событий), `make handbook-check readme-check blanklines-check ai-docs-check trace-check index-check` и `golangci-lint` по затронутым пакетам — PASS. Независимое ревью после исправлений подтвердило отсутствие блокеров кода. Общий `make check` отдельно остановлен несвязанным `UI-004` (`/th` `(1/1)` против `(1/2)`); живые провайдеры не запускались.

## 2026-12-26 (AI-ассистент) <residual-close> — остатки прогона закрыты, техдолг не заводился

- Golden/команды: `TestGoldenFrames/autocomplete-80x24` и tmux `UI-004` приведены к префиксному автодополнению имён команд (`/th` → `(1/1)`, `auth` не предлагается); `TRACE-MAP`/`TRACE` уточнены; полный `go test ./internal/tui` PASS.
- PTY: `scripts/tui-pty-test.py` и `scripts/cli-pty-test.py` — ожидания дерева `/config` на 69 листьев; `tui-pty-check`/`cli-pty-check` PASS.
- Гейты других правок без долга: `internal/llm/{openai,google}.go` снова вызывают `newTextualToolCallStreamGate` (текстовый tool-call gate); `pkg/mcp/client.go`, `pkg/mcpbrowser/browser.go` — каналы завершения процессов `chan struct{}` (errcheck/staticcheck и safe-go-scan D-022 без подавления); `internal/cmd/ext_runtime.go` — `#nosec G304` с обоснованием для проверенного recovery-hook файла; README/handbook/index перегенерированы.
- Итог: `tui-tmux-check` 90/90 PASS; `PATH=$PWD/bin:$PATH make check` — PASS (все L0/L1-гейты; локальный PATH содержит старый gosec, поэтому закреплённые `bin/gosec`/`bin/govulncheck` берутся первыми); push не выполнялся (`D-07`), техдолг не заводился.

## 2026-12-26 (AI-ассистент) <bug0143-0144> — Enter в TUI неявно применял автодополнение; `/export` перезаписывал файл

- [BUG-0143](doc/ai/bugs/0143.tui-export-overwrite.md): TUI `/export --html ` + Enter подставлял первый файл рабочего каталога (`AGENT-LOG.md`), а `handleExport` открывал явный путь с `O_TRUNC` и перезаписывал существующий файл. Исправлено: явный путь TUI-экспорта создаётся с `O_EXCL|O_NOFOLLOW` (`error: refusing to overwrite existing file: ...`), путь по умолчанию `<id>.*` обновляется; path completion на пустом префиксе сохранён (Tab — явное принятие).
- [BUG-0144](doc/ai/bugs/0144.tui-enter-autocomplete.md): глобально удалена ветка `Enter` с `acceptCompletion` в live completion — `Enter` отправляет ровно введённый текст, строку меняют только явные `Tab`/`Shift+Tab`; модальные меню/пикеры/мастера сохраняют Enter-выбор; line-mode уже соответствовал. Введены `REQ-TUI-048`, `AC-TUI-09`, `D-260`, [ADR-0082](doc/ai/adr/0082-tui-autocomplete-submit.md); полный аудит источников — [AUDIT-0082](doc/ai/audit/0082.tui-autocomplete-enter-audit.md).
- Регресс: `internal/tui/enter_completion_test.go` (`TestEnterSubmitsTypedInputWithoutApplyingCompletion`: имя команды, аргумент, расширение, стрелки, путь `/export`, `@`, Tab-принятие) и `internal/tui/export_overwrite_test.go` (`TestHandleExportRefusesExistingExplicitTarget`, `TestPathCompletionStillOffersWorkspaceFiles`) — FAIL до (`dist/bugs/0143/before.log`, `dist/bugs/0144/before.log`) / PASS после (`after.log`); `-race` PASS; `scripts/tui-tmux-test.py` `UI-004` обновлён (Enter не подставляет, Tab подставляет).
- Документы: `doc/SPEC/SPEC.md` (`REQ-TUI-008/012/022/024/048`, `REQ-SES-003`), `SPEC-T` §2.1.1/§2.1.4/§3.1/§5.3, `SPEC-Q` (`AC-TUI-09`, `AC-SES-001`), `TRACE-MAP.tsv`/`TRACE.tsv`, handbook RU/EN `08-sessions.md`, manual RU/EN, skill `we-tui-testing`, `TUI-CHECKS.tsv`, `STATE.md`; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) <d252-0116> — PLAN-0116 выполнен и принят

- `AC-CFG-12` и `AC-LLM-02/03/04` переведены в PASS; [QA-0099](doc/ai/qa/0099.provider-auto-resume-acceptance.md), PLAN-0116 ВЫПОЛНЕНО, ADR-0079 и `D-252` закрыты. Реализованы строгий `provider-auto-resume` с общим veto `retry.enabled: false`, длинная фаза 1/2/4/5…, headless-окно 15 минут, защита от повтора после барьера/превышения бюджета и паритет статусов CLI/TUI/RPC.
- Независимое ревью и повторные регрессы подтвердили исправления TLS/header timeout, JSON error envelope, overflow/not-before, quota veto, timestamp кадра, 30s ceiling, сохранение partial и сессионного бюджета. `go test ./internal/llm ./internal/core ./internal/config` и профильный `-race` PASS; `make ai-docs-check trace-check index-check blanklines-check readme-check` PASS.
- Общий `make check` остановился на независимом `UI-004` (`/th` показывает `(1/1)`, тест ждёт `(1/2)`); `UI-015` provider scenario PASS в fullscreen и regular (`dist/d252-final/check.log`). Живые провайдеры не запускались; следующий последовательный этап — PLAN-0117.

## 2026-12-26 (AI-ассистент) <d252-0116> — отметка времени кадра и совместимость восстановления

- Anthropic/Ollama привязывают `Retry-After` к кадру ошибки. Барьер длинной фазы не блокирует прежние короткие повторы, overflow и usage-limit; известный вывод защищён, доступный usage учитывается однократно. Проверены два регресса с виртуальными часами и профильный `-race`; свидетельства и блокировка общего гейта — в [QA-0098](doc/ai/qa/0098.provider-auto-resume-rereview.md). PLAN-0117 не менялся, коммит не выполнялся.

## 2026-12-25 (AI-ассистент) <resume-coord> — реализация и остатки D-252/D-253

- SPEC и трассировка внесены до реализации; 17 новых ID оставлены `PLANNED`. Подключены Go-восстановление и сессионные Lua-таймеры. Независимые проверки привели к исправлениям сроков, частичного вывода, классификации ошибок и жизненного цикла таймеров. См. [QA-0097](doc/ai/qa/0097.provider-auto-resume-rework.md), [QA-0098](doc/ai/qa/0098.provider-auto-resume-rereview.md) и [QA-0095](doc/ai/qa/0095.lua-session-timers.md).
- Recovery-хук не активирован: агрегатор и декодер не обеспечивают ресурсную изоляцию исполнения Lua. Перед подключением отдельное решение об ограниченном контракте регистрации/исполнения, проверка отзыва в точке допуска и сквозная приёмка. См. [QA-0096](doc/ai/qa/0096.lua-recovery-proposal-primitives.md).
- На базе `45938b0d` с рабочими изменениями прошли целевые Go-пакеты `internal/llm`, `internal/core`, `internal/config`, `pkg/ext` и `make ai-docs-check trace-check lua-skill-check`. Проектный tmux-сценарий `UI-015` прошёл, полный сценарный прогон — нет (`UI-004`). Исправления повторяемости CLI/RPC timer fixture проверены независимым агентом во временном overlay, файл fixture держит параллельный исполнитель. Полный `make check` и приёмка обоих планов не закрыты.


## 2026-12-26 (AI-ассистент) <slash-enter> — Enter внутри имени slash-команды

- [BUG-0141](doc/ai/bugs/0141.tui-slash-enter-mid-token.md): после `ls`, Home и `/` Enter отправляет `/ls`, не подставляя подсказку перед `ls`. Регресс Go и `UI-056` упали до исправления и прошли после. Полный tmux-прогон: 89 прошли, `UI-004` падает и до правки; общий гейт блокирует QA-0097.

## 2026-12-26 (AI-ассистент) <tab-menu-gap> — пустая строка перед списком над вводом

- [BUG-0139](doc/ai/bugs/0139.tui-menu-transcript-gap.md): пустая строка перед выбором файла, модели и опции в fullscreen и regular. Регресс Go и `UI-102` упали до исправления; после прошли пакет `internal/tui` и все 90 проверок tmux с pi (`dist/bugs/0139/`). `make check` блокирует QA-0097.

## 2026-12-26 (AI-ассистент) <lua-completion> — автодополнение подкоманд Lua

- `D-257`, `SPEC-D` §5.7: необязательные `subcommands` в регистрации используются для первого аргумента и `/help`, без вызова Lua на вводе и без изменения манифеста. Все семь Lua-пилотов с фиксированными подкомандами переведены; команды со свободным текстом или без аргументов остались без подсказок.
- `make lua-check` прошёл; Go-тесты `TestLuaPilotSubcommands`, `TestExtensionSubcommandCompletion`, `TestRegisterExtensionCommands` с `-race` и весь tmux-прогон (90 проверок, `UI-104`) прошли в изолированном дереве на `45938b0d` с изменениями `/clr` и D-257. Артефакты `dist/lua-subcommands-*`. Общий гейт рабочего дерева блокирует QA-0097; нормативный Lua-скил заблокирован параллельным агентом, запрос на актуализацию отправлен.

## 2026-12-25 (AI-ассистент) <clr> — очистка отображения транскрипта без сброса сессии

- `D-256`, `SPEC-V` §2.1: `/clr` очищает основной транскрипт между ходами; сессия, контекст и native scrollback в `regular` сохраняются. Обновлены общий реестр, справочник, документация RU/EN и golden `/help`.
- На изолированном `45938b0d` с изменениями `/clr`: целевые Go-тесты с `-race`, проверки реестра/документации и 89 проверок tmux с `UI-103` прошли (`dist/clr-tmux/`). Общий `make check` в рабочем дереве остановился на `status` в параллельном QA-0097 (`dist/clr-check.log`).

## 2026-12-25 (AI-ассистент) <bug0137> — прямые элементы каталога в подсказках `@~/`

- [BUG-0137](doc/ai/bugs/0137.tui-at-home-completion.md): прямые элементы выбранного каталога учитываются до расходования бюджета на поддеревья. Регресс Go и `UI-024` падали до исправления и прошли после; изолированный tmux-прогон на `f150fd93` с исправлением — 88 проверок. Артефакты: `dist/bugs/0137/`.

## 2026-12-25 (AI-ассистент) <bug0138-todo-widget-newline> — TODO-виджет: `\n` не разделялся на строки

- Причина (`f150fd93`): в `internal/tui/layout.go:597` `editorWidgetLines` использовал `strings.SplitN(text, "\n", room+1)` — в Go-литерале `"\n"` это два символа `\` и `n`, поэтому текст виджета не делился на строки; сырой LF попадал в одну строку кадра, и терминал без CR сдвигал продолжение на ширину заголовка `Todo 0/6 done` (13 колонок).
- Фикс: одиночное экранирование `strings.SplitN(text, "\n", room+1)`; виджет снова разбивается на отдельные строки в fullscreen и regular TUI; формат/контракт расширения `todo` и `SetWidget` не менялись. Регресс `TestWidgetNewlineSplitsRows` (`internal/tui/editor_panels_test.go`) FAIL на `f150fd93` (`dist/bugs/0138/before.log`), PASS после (`after.log`); отчёт `doc/ai/bugs/0138.todo-widget-newline.md`.
- Проверки: `go test ./internal/tui -run 'TestWidgetNewlineSplitsRows|TestFullscreenEditorPanelsAnchor'`, `make lua-check` — PASS на чистом worktree; push не выполнялся (`D-07`).

## 2026-12-25 (AI-ассистент) <we-todo-reminder> — TODO: короткие напоминания о закрытии пунктов; обновлены установленные расширения

- Замечание Автора: LLM забывает отмечать выполненные пункты TODO. В `extensions/todo/main.lua` описание `todo_write` сокращено до прямой инструкции (всегда полный список, `done=true` сразу, `todos=[]` для очистки, не оставлять устаревшие `[ ]`); результат `todo_write` дополняется короткой строкой `TODO: N open...` или `TODO: all items done...`; добавлен `request_append("context", …)` с коротким напоминанием `[TODO] N of M items still open...` при открытых пунктах и `nil`, когда их нет.
- `extensions/todo/manifest.yaml`: право `request-append: [context]`; обновлены `doc.lua`, README (`luadoc`), `doc/manual/extension-user-guide.{ru,en}.md`; заведён `doc/ai/bugs/0136.todo-close-reminder.md`; артефакты `dist/bugs/0136/{before,after,preview}.log`.
- Проверки: `luatest extensions/todo` 12/12 PASS (до фикса 3 FAIL), `we ext lint/test extensions/todo`, `luadoc -check extensions/todo`, `--preview-request` показывает `[TODO]` и новое описание; `~/.we/ext/*` — все 13 установленных расширений синхронизированы с `extensions/*` (diff пуст), `we ext list` — все `ok`. Дополнительно исправлены 3 `errcheck` в `tools/luaskill/main.go` (коммит `a1e0e20f`).
- Примечание: в рабочем дереве параллельно появилось событие `retry_ready` (`internal/core/provider_resume.go`, d252) — гейт `REQ-EXT-071` требует обновить инвентарь SKILL в этом изменении; чистый коммит этой задачи проверяется отдельно.

## 2026-12-25 (AI-ассистент) <resume-spec> — проекты SPEC по D-252 и D-253

- Две задачи делегированы отдельно; после проверки обе возвращены на доработку. Повторно сверены совместимость opt-out, минимальная правка `Retry-After`, граница отмены Lua-таймера и изоляция хука. Исправленные проекты: [PLAN-0116: находки](doc/ai/plans/0116.findings.md) и [PLAN-0117: находки](doc/ai/plans/0117.findings.md).
- Кандидаты REQ/INV/AC и трассировка не перенесены в действующую SPEC: общие файлы были заняты параллельной задачей, а детали отмечены на утверждении Автора. `make ai-docs-check`, `make index-check` и `git diff --check` — без замечаний на базе `2ffea1a6` с рабочими изменениями; тесты реализации не запускались.

## 2026-12-25 (AI-ассистент) <we-ext-lua-skill> — SKILL внесён в SPEC и защищён от дрейфа Lua API (`REQ-EXT-071`)

- Нормативное требование `REQ-EXT-071` добавлено в `doc/SPEC/SPEC.md` §4.8 и `doc/SPEC/SPEC-D-interfaces.md` §5.9: `.agents/skills/we-ext-lua/SKILL.md` — нормативный авторский скил Lua-расширений; при изменении Lua API/событий он MUST обновляться в том же изменении. Обновлены `doc/CODING-STANDARD-LUA.md`, `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (339 строк).
- Общий извлекатель `internal/extapi` (`LuaSymbols`, `ExtractLuaSymbols`, `Events`) вынесен из `tools/handbook` и уточнён: публичные символы Lua API (111) из `pkg/ext/*.go` (включая `db_lua.go`/`settings.go`, `we.time.*`, `we.exec.*`, `we.logger.*`, `we.db.*`, `we.settings.*`) и события/хуки (37) из `internal/core`/`pkg/ext/const.go`; `tools/handbook` использует тот же извлекатель, сгенерированные `95-reference-api.md` и встроенные темы обновлены.
- Гейт `tools/luaskill` → `make lua-skill-check` (входит в `make lua-check`/`make check`): сверяет блоки `<!-- lua-api:begin|end -->` и `<!-- lua-events:begin|end -->` в SKILL с исходниками и обязательные якоря; при добавлении/удалении/переименовании API или события возвращает код 1. Тесты: `internal/extapi` (`TestLuaSymbolsCurrent`, `TestLuaSymbolsRegistrations`, `TestEvents`), `tools/luaskill` (`TestCheckRepository`, `TestCheckDetectsAPIDrift`, `TestCheckDetectsStructuralDrift`, `TestRunSuccess/Findings/Errors`); покрытие `internal/extapi` 85.4%, `tools/luaskill` 96.3%.
- SKILL дополнен секцией «Инвентарь Lua API и событий» (169 строк, 11771 байт, SHA-256 `8b36792b53dc8a80ddbbb214dfbbd8160d787675d6242aabbcc527bde3ed66fb`); правила пилота не менялись; `doc/ai/research/0032.lua-extension-skill.md` обновлён (§2/§2a). Сгенерированы README `internal/extapi` и `tools/luaskill`.
- Проверки: `go test ./internal/extapi ./tools/luaskill ./tools/handbook`, `make lua-check`, `make lua-skill-check`, `make trace-check`, `make handbook-check`, `make readme-check`, `make blanklines-check`, `make scaffold-check`, `make glossary-check`, `make code-docrefs`, `make secdev-check` — PASS. Push не выполнялся (`D-07`).

## 2026-12-25 (AI-ассистент) <scrollbar-auto-hide-deferred> — ADR-0078 отложен, автоскрытие откатано

- Решение Автора (`D-255`): после перезапуска `we` встроенное выделение мышью без `Shift` работает; автоскрытие полосы прокрутки пока не реализовывать, [ADR-0078](doc/ai/adr/0078-transcript-scrollbar-auto-hide.md) сохранить на будущее.
- Реализация `1a41441e` откатана: восстановлены `fullscreen-scrollbar: always` по умолчанию, прежняя логика `auto`/`hidden`, конфигурация без `fullscreen-scrollbar-idle-seconds`, спецификация/руководство/handbook и проверка `UI-101` (статус `deferred`). Сохранено исправление передачи событий перетаскивания мыши (`?1002`) и встроенного выделения без `Shift`.
- Тесты: `TestMouseDragSelectionWithoutShift`, `TestTranscriptScrollbarDragKeepsGesture`; `go test ./internal/config ./internal/tui ./internal/cmd -count=1` PASS.

## 2026-12-25 (AI-ассистент) <resume-docs> — две задачи: автовозобновление в Go и расширение Lua API

- Раздельно делегированы и сверены [ADR-0079 / PLAN-0116](doc/ai/adr/0079-provider-auto-resume.md) и [ADR-0080 / PLAN-0117](doc/ai/adr/0080-lua-deferred-recovery.md). Стоящие отдельно Lua-таймеры не зависят от Go-восстановления; хук расширяет только уже разрешённую Go попытку. Зафиксированы остановка/отмена, отсутствие повторного выполнения инструментов, предел headless и отдельные права Lua.
- `go list` и `go test github.com/azorg/cterm/pkg/duration` подтвердили наличие и тесты пакета в закреплённом `cterm v0.0.6`; проверка границы YAML/JSON описана в ADR-0079. SPEC, код продукта и зависимости в этой задаче не изменены. Независимое ревью и реализация не начаты.
- Проверка 2026-12-25 на базе `0be77f18`: `make ai-docs-check` — 0 замечаний. Полный `make check` заблокирован в `coverage-check` дублирующим объявлением `extractLuaAPI` в параллельной незавершённой правке `tools/handbook/main.go`; воспроизведено через `go test -cover ./tools/handbook`. Карта пакетов также меняется параллельно (`internal/extapi`); чужие файлы не исправлялись, коммит отложен.

## 2026-12-25 (AI-ассистент) <we-ext-lua-skill> — SKILL разработки Lua-расширений и пилот на `bigpc-q4`

- Основание: указание Автора 2026-12-25 написать короткий SKILL по разработке Lua-расширений с учётом найденных ошибок и доказать субагентами на слабой модели `bigpc-q4/qwen4-35b-a3b`, что с ним ошибок меньше или нет.
- Создан `.agents/skills/we-ext-lua/SKILL.md` (128 строк): scaffold и точные команды; контракт `register()`/`invoke()`/`event()` (`commands` — таблицы `{name, description}`, команда возвращает строку); семантика событий (`agent_settled`, не `agent_end`); JSON Schema и пустая `properties = {}`; UTF-8-хелперы `utf8_len`/`utf8_cut` и лимит всей строки виджета с префиксом; сессии `session_start`/`session_info_changed` и `default`; запрет дубля `Usage`/`Cost`/`Energy`; минимальные права (`storage: true`, `we.log` без `permissions.log`) и `provides`; маркеры/аннотации/luadoc; тесты с неверным вводом, map вместо массива и UTF-8-границами.
- Доказательная база: `doc/ai/research/0032.lua-extension-skill.md`, артефакты `dist/lua-skill-eval/` (`summary.tsv/json`, `results/`, `runs/`, `prompts/`, `hidden/`, `eval.py`, `SHA256SUMS`). Пилот: 2 задачи (`todo-lite`, `notify-hook`) × 3 прогона × 2 группы (control без `--skill`, skill с `--skill`), изолированные `/tmp`-каталоги без доступа к репозиторию; модель `bigpc-q4/qwen4-35b-a3b`, `we run --mode json`, лимит 180 с; оценка — скрытые `luatest`-тесты (7 и 5), `we ext lint/test/invoke`, `luadoc -check`, маркеры, manifest, авторские тесты.
- Результат: суммарно 20 ошибок в control против 6 в skill; скрытые проверки 24/36 против 35/36; скил прочитан 6/6 в skill и 0/6 в control. `todo-lite`: 19 против 5 ошибок, скрытые 9/21 против 20/21 (UTF-8, сессии, валидация, контракт команд). `notify-hook`: 1 против 1, среднее время 80,4 с против 42,0 с. Ограничения: все `todo-lite`-прогоны упирались в лимит 180 с (артефакты оценивались на остановке); одна модель, по 3 прогона.
- Проверки: `make ai-docs-check`, `make glossary-check`, `make scripts-check`, `make blanklines-check`, `make scaffold-check`, `make index-check` PASS; скил загружается в `--preview-request`; `we idx build --maps` обновлены (`DOCS.txt`/`PACKAGES.txt`). Push не выполнялся (`D-07`).

## 2026-12-25 (AI-ассистент) <transcript-scrollbar-auto-hide> — автоскрытие без горячей клавиши

- `D-251` / ADR-0078: `auto` по умолчанию, `fullscreen-scrollbar-idle-seconds` (1..60, умолч. 5), режимы `always`/`hidden` сохранены. Таймер не меняет переносы и позицию; встроенное выделение скрывает полосу на время жеста. Нативное выделение терминалом работает после автоскрытия.
- Уточнены `REQ-TUI-007/014`, `SPEC-T`, `AC-TUI-03` и карта конфигурации; руководство и handbook обновлены на RU/EN. Испытания и остатки — [QA-0093](doc/ai/qa/0093.transcript-scrollbar-auto-hide.md).

## 2026-12-25 (AI-ассистент) — Панели над редактором (`D-254`)

- По запросу Автора оформлен [ADR-0081](doc/ai/adr/0081-editor-panels-above.md). Подсказки, списки модели/настроек и оба слота виджетов находятся над вводом. В fullscreen меняется высота транскрипта, не строка курсора; в `regular` сохраняется неизменяемая история.
- Регресс FAIL до / PASS после, `go test ./internal/tui -count=1` и tmux (89 проверок, `UI-102`); [QA-0094](doc/ai/qa/0094.editor-panels-above.md). Уточнены SPEC, руководства и handbook RU/EN.

## 2026-12-25 (AI-ассистент) <main-close-all-finished-subagents> — `Alt+W` на main закрывает все завершённые вкладки; авторитетность переназначения клавиш (`D-250`, `BUG-0133`)

- Основание: указание Автора 2026-12-25: «По горячей клавише Alt+w (назначением может быть изменено) реализовано закрытие вкладок субагентов (если их работа завершена). Нужно, если текущая вкладка — основной агент, по горячей комбинации Alt+w закрывать ВСЕ вкладки субагентов, которые завершили работу. Сначала оформляем решение, уточняем спецификацию. Потом дорабатываем код, пишем исчерпывающие (не формальные) тесты»; уточнение: «По Alt+w нужно закрывать вкладки ТОЛЬКО тех субагентов, которые завершили работу».
- Проверка/решение (`D-250`): поведение main в `internal/tui/subagent.go` уже соответствовало `REQ-TUI-036`/`D-167` (одно нажатие закрывает все открытые завершённые вкладки, `running` и родители с `running`-вложенными остаются, закрытые записи идут в историю ≤32); код `subagent.go` не менялся. Уточнены `REQ-TUI-036` и `SPEC-T` §2.1.9 е: закрываются только завершённые, включая вложенные с терминальным потомством; no-op без завершённых; черновик/транскрипт/история промптов/usage main не меняются; переназначение/отключение снимает действие с прежней комбинации умолчания (`SPEC-T` §3).
- Дефект `BUG-0133`: `keyAction` (`internal/tui/editor.go`) после пустого `Keybindings.Action` переходил к `defaultKeybindings`, поэтому переназначенное/отключённое (`[]`) действие продолжало срабатывать по умолчанию. Исправлено: при явно загруженной карте привязок результат берётся только из неё; резерв для сессий без карты сохранён.
- Тесты: `TestSubagentMainCloseAllFinishedTabs` (смешанные статусы и несколько вкладок сразу, `running`, вложенные, история, черновик/транскрипт/usage, пикер, no-op, скрытие полосы/бейджа), `TestSubagentMainCloseAllFinishedTabsHistoryCap` (40→32), `TestSubagentMainCloseKeybindingRemapAndDisable` (переназначение `Alt+W`→`Alt+Q`, расширенная панель промптов, `[]`), `TestKeyActionRespectsRemapAndDisable`; до фикса `TestKeyActionRespectsRemapAndDisable`/`TestSubagentMainCloseKeybindingRemapAndDisable` FAIL (`build/bugs/0133/repro-before.log`), после PASS (`build/bugs/0133/repro-after.log`). tmux `UI-100` (`MockSubagentThreeLLM`: три субагента, два завершены, третий `running`; `Alt+W` на main закрывает оба завершённых, `sub:1/1`, пикер `closed`/`running`) — PASS.
- Проверки: `go test ./internal/tui ./internal/config -count=1` PASS; `make coverage-check` PASS (`internal/tui` 80.0%); `make tui-tmux-check` PASS (87 проверок); `make trace-check`, `make index-check`, `make blanklines-check`, `make scaffold-check` PASS; локальный сводный `make check` останавливается на `lint` из-за чужого untracked `internal/tui/zz_debug_test.go` (параллельная сессия; `errcheck` на `defer f.Close()`), наш дифф по `golangci-lint run --new-from-rev=HEAD ./...` — 0 замечаний; локальный `gosec` (`dev` без закреплённых флагов) и отсутствие `govulncheck` — особенности среды, в CI закреплены; push не выполнялся (`D-07`).
- Документы: `doc/ai/bugs/0133.keybinding-remap-default-fallback.md`, `doc/ai/qa/0092.main-close-all-finished-subagents.md`, `DECISIONS.md` (`D-250`), `TUI-CHECKS.tsv` (`UI-100`), `.agents/skills/we-tui-testing/SKILL.md`, `SPEC.md`/`SPEC-T`, TRACE-MAP/TRACE/EVIDENCE, руководства RU/EN, `doc/handbook/*/09-subagents.md` + встроенный справочник, `STATE.md`, `doc/ai/index/*`.

## 2026-12-25 (AI-ассистент) <bug0132-tool-summary-newline> — BUG-0132: `\n` в заголовке `[tool] agent` показывался как `�`

- Основание: сообщение Автора 2026-12-25 с фрагментом TUI-сессии: `[tool] agent (running) ... ClearSSH│ (...)��Твоя зона ...` («Вероятно это BUG, который нужно подтвердить и исправить»).
- Первопричина: `toolSummary` (`internal/tui/transcript.go`) вызывает `truncateLine(sanitize(role+": "+prompt), maxDebugInputRunes)`; `sanitize` (`internal/tui/tui.go`) заменял `\n` (C0 `< 0x20`) на `U+FFFD` раньше, чем `truncateLine` сворачивал переводы строк в пробел, поэтому многострочный промпт субагента давал `��` в однострочном заголовке.
- Исправление: в `sanitize` `\n` отображается в пробел вместе с `\t` (`if r == '\n' || r == '\t'`); `\r` удаляется (BUG-0123), остальные контролы → `�` (BUG-0106); порядок вызовов не менялся.
- Регресс: кейс `line feed becomes space` в `TestSanitizeStripsWholeAnsiSequences` и `TestTranscriptToolSummaryMultilinePromptNotReplacementChar` (`internal/tui/sanitize_test.go`); FAIL до / PASS после (`build/bugs/0132/repro-{before,after}.log`); `go test ./internal/tui -count=1` PASS; `make blanklines-check` PASS.
- Документы: `doc/ai/bugs/0132.tool-summary-newline-replacement.md`, `doc/ai/STATE.md`; `REQ-TUI-017` уже покрывает поведение (изменение SPEC не требуется); push не выполнялся (`D-07`).

## 2026-12-25 (AI-ассистент) <release-0.0.1-to-0.0.2> — тег `v0.0.1` и переход `develop` к 0.0.2 (`D-249`)

- Основание: указание Автора 2026-12-25: «Давай поставим тэг на ПЕРВЫЙ релиз v0.0.1 и ПЕРЕЙДЕМ в ветке develop к разработке v0.0.2».
- Пред-релизные проверки на `1e0753ac` (`main`=`develop`=`origin/*`, дерево чистое): `make sbom` PASS; `make release-check` PASS (`we 0.0.1+1e0753a`, включает `make check`); `make test-race` PASS (лог в `build/`).
- Тег: существующих тегов не было; создан аннотированный тег `v0.0.1` на релизном коммите `1e0753ac`; push не выполнялся (`D-07`).
- Переход к 0.0.2 в `develop`: `VERSION.txt` -> `0.0.2`; поля `Версия` в `IDEA.md`, `FEATURES.md`, `doc/SECURITY.md`, `doc/GLOSSARY.md`, `FAQ.md`, `doc/SPEC/README.md`, `doc/SPEC/SPEC*.md`; заголовки `README.md`/`README.en.md`, `doc/ARCHITECTURE.md`, `doc/manual/manual.{ru,en}.md`, `doc/man/*.1`; нормативные формулировки повышения версии после `0.0.1` в `SPEC` (`INV-BUILD-002`, `REQ-BUILD-002`, §8), `SPEC-M` (`REQ-REL-001`, §4), `SPEC-R` (реестр ИИ-инструментов), `SPEC-Q` (`AC-BUILD-002`, `AC-DOC-09`), `IDEA.md` 0.5, `doc/SPEC/README.md` 4.10.
- Регенерация: `make idea-pdf`, `make features-pdf`, `make handbook`, `make index`, `make sbom`; `make check` PASS (`we 0.0.2+1e0753ac` до коммита); рабочие документы: `D-249`, `STATE.md`, `PLAN.md`, `ROADMAP.md`.
- Push тега и коммитов не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <pre-release-ci-fixes> — пред-релизная подготовка 0.0.1: красные CI-прогоны `develop` (`D-248`)

- Основание: указание Автора 2026-12-24: «Давай проведем предрелизную подготовку и зальем develop в main»; далее «Я поправил README — возьми его в commit», «Работай в ветке develop».
- Диагностика: CI run 51664746527 (`develop@ad15422d`) — 3 красных дjobs. `gates`/`race-e2e`: `TestE2EMatrix/E2E-013` FAIL — `ext test` (Python-расширение) возвращает `runtime unavailable: python (no OS sandbox (bubblewrap) available: bwrap not found in PATH)`: `bubblewrap` ставился только в дjob `extensions`, а процессные расширения fail-closed без ОС-песочницы (это корректное поведение, не дефект кода). `docs`: все 8 PDF FAIL — `weasyprint` 62.3 при импорте `dlopen`-ит `libgobject-2.0`/`libfontconfig`/`libpangoft2`; в раннере отсутствовали `libglib2.0-0` и `libfontconfig1`. Данные race-детектора: `ok` по всем пакетам, гонки нет.
- Исправление: `.github/workflows/ci.yml` — `bubblewrap` + `sysctl kernel.apparmor_restrict_unprivileged_userns=0` в дjobs `gates` и `race-e2e`; в дjob `docs` добавлены `libglib2.0-0`, `libfontconfig1` и smoke-проверка `import weasyprint` сразу после установки; `scripts/build-docs.sh` — при FAIL печатается хвост `weasy.log` (раньше только `pandoc.log`/`soffice.log`). Код и тесты `we` не менялись.
- Правки Автора: удаление строки с иконкой `icon/we-icon.svg` из `README.md`/`README.en.md` — включено как есть (`D-08`); пересобраны встроенные handbook-топики (`make handbook`) и карты индекса (`make index`).
- Проверки: `make check` PASS (`we 0.0.1+7fb5c34`, `build/0131-check-develop3.log`); `make release-check` PASS (`build/0131-release-check-develop.log`); `make test-race` PASS на том же Go-коде (`build/0131-test-race.log`); `make docs` PASS локально (12 файлов, 8 PDF); `make blanklines-check`, `make readme-check`, `make docs-i18n-check`, `make scaffold-check` PASS. Воспроизведение E2E-013 с `WE_BWRAP=/usr/bin/bwrap` — PASS (`build/bugs/0131/repro-after.log`); без `bwrap` в PATH — FAIL (подтверждение причины).
- Документы: `D-248` в `DECISIONS.md`, запись в `STATE.md`, `SPEC-R` §6 обновлён (bubblewrap в `gates`/`race-e2e`, библиотеки Pango/GLib/Fontconfig в `docs`).
- Остаток: push и merge `develop`→`main` — по указанию Автора (`D-07`/`D-10`); тег `v0.0.1` и release-поставка — после merge и решения Автора.

## 2026-12-24 (AI-ассистент) <ai-rnd-remaining> — остаточные стандарты `ai-rnd` (`D-247`, PLAN-0115)

- Основание: указание Автора «Давай попробуем внедрить по пунктам. Начинай» после сверки `D-246`/PLAN-0114.
- Внедрено: `doc/SPEC/NORM-MAP.tsv` + `scripts/check-norm-map.py` (`make norm-map-check`); `scripts/sbom.py` (`make sbom`/`sbom-check`, CycloneDX-like `dist/sbom.json`); `checklists/agent-development.md`; `SPEC-R` §7–§8 (реестр ИИ-инструментов, ограничение ревизий, ИИ в сборке/выпуске не применяется); `scripts/check-regressions.py` + `doc/ai/quality/KNOWN-REGRESSIONS.tsv` (`make regressions-check`); `scripts/check-agent-review.py` (`make agent-review-check`); `checklists/ai-review.md` (ИИ-ревью-гейт в 0.0.1 не применяется); `make release-check`; `.agents/skills/full-project-audit/SKILL.md`; раздел «Процессы, сборка и поставка» в `checklists/secure-development.md`; правило фактов решения в `DECISIONS.md` §1.4.
- Документы: `SPEC-F` (ссылки на чек-лист/скрипт/гейт), `SPEC-J` §3, `SPEC-M` (`REQ-REL-002`, SBOM/регрессии), `SPEC-R` §3/§6/§7/§8, `SPEC-N`, `doc/SECURITY.md` §4.3/§5.1/§6/§7.3, `templates/AGENT-REVIEW.md`, `scripts/secdev-check.py`, PLAN-0115, `D-247`, `STATE`, `doc/ai/index/*`.
- Проверки: `make norm-map-check`, `make sbom`, `make sbom-check`, `make regressions-check`, `make agent-review-check`, `make check`, `make release-check` — PASS (`we 0.0.1+ad15422` локальная база до коммита); push не выполнялся (`D-07`).
- Остаток: автоматический ИИ-ревью-гейт не применяется (включается отдельным `D-*`/CR и `checklists/ai-review.md`); внешний аудит — `D-170`.

## 2026-12-24 (AI-ассистент) <bug0129-slash-history> — BUG-0129: `/`-строка листает историю команд по `Up/Down` напрямую

- Основание: сообщение Автора 2026-12-24: «если первый символ строки /, то мы должны по стрелке вверх/вниз листать историю ввода команд, а не запросов к агенту/LLM. Мы кажется это делали. Но НЕ ДОДЕЛАЛИ».
- Первопричина: в TUI открытое меню имён команд перехватывало `Up/Down` до `moveUp/moveDown` (первый `Up` на первом элементе — no-op, нужен был `Esc` + 2×`Up`); `moveUp` на строке `/` с курсором в конце сначала переводил курсор в начало строки, `moveDown` без browsing не листал; `historyNext` не сбрасывал другую ветвь; `setHistoryBuffer` не останавливал `completionCycle`; в line-режиме `SplitHistory.Next` игнорировал текущую строку, поэтому `Down` после browsing запросов на строке `/` возвращал черновик запросов и стирал `/`.
- Исправление: `completionAtCommandName` + `Up` на первом элементе меню имён команд запускает `historyPrevious` (меню закрывается); `moveUp/moveDown` для `IsCommandLine` листают команды сразу на краевой визуальной строке; `historyNext` сбрасывает другую ветвь; `setHistoryBuffer` вызывает `stopCompletionCycle`; `SplitHistory.NextFor(current)` и вызов из `lineEditor` для `Down`; меню аргументов и `Down`/`Tab`/`Shift+Tab`/`PageUp`/`PageDown` сохраняют выбор.
- Регресс: `internal/tui/input_history_split_test.go` (`TestEditorHistorySplitsCommandsAndPrompts`, `TestEditorHistoryNeverMixesStreams`, `TestEditorHistorySlashCommandMenuBoundary`, `TestEditorHistorySlashCursorAndDown`), `internal/cliui/split_history_test.go` (`TestSplitHistoryNextForUsesCurrentLineKind`, `TestLineEditorSlashDownDoesNotAdvancePromptHistory`); FAIL до / PASS после (`build/bugs/0129/repro-{before,after}.log`); tmux `UI-064` обновлён (один `Up` на `/` при открытом меню, `Down` → `/`, `Up` → `/pwd`) — PASS (`build/bugs/0129/UI-064.txt`).
- Документы: `doc/ai/bugs/0129.slash-command-history-direct-navigation.md`, `REQ-TUI-012`/`SPEC-T` §2.1.4, `TRACE-MAP`/`TRACE`, `doc/ai/qa/TUI-CHECKS.tsv` (`UI-064`), manual RU/EN, `.agents/skills/we-tui-testing/SKILL.md`; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <bug0130-streaming-usage> — стриминговый запрос OpenAI получает usage (`↑0 ↓0` в футере)

- Дефект: [BUG-0130](doc/ai/bugs/0130.streaming-usage-zero-tokens.md) ИСПРАВЛЕН по вопросу Автора по скриншоту `doc/screenshots/07.we-local-llm-draw-dog.png` («А почему принято/отправлено токенов по нулям? BUG?»).
- Причина: `internal/llm/openai.go` (`MessagesStream`) слал `stream: true` без `stream_options: {"include_usage": true}`; vLLM (`bigpc-q4/qwen4-35b-a3b`) отдаёт usage в стриме только по запросу (подтверждено curl: без опции чанка `usage` нет, с опцией — `prompt_tokens`/`completion_tokens` есть) → `Response.Usage` пуст → `↑0 ↓0`, стоимость 0, контекст `~`-оценка.
- Исправление: `openAIStreamOptions{IncludeUsage}` и поле `StreamOptions` в `openAIRequest`; в `MessagesStream` — `StreamOptions: &openAIStreamOptions{IncludeUsage: true}`.
- Регресс: `internal/llm/stream_test.go::TestOpenAIMessagesStreamRequestsUsage` — mock-сервер отдаёт usage только при `include_usage`; FAIL до / PASS после (`build/bugs/0130/repro-*.log`); `go test ./internal/llm ./internal/core -count=1` PASS; `go vet ./internal/llm/...`, `make blanklines-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <zero-trust> — zero-trust и сверка стандартов `ai-rnd` (`D-246`, PLAN-0114)

- Основание: запрос Автора: проверить, все ли стандарты разработки `ai-rnd` внедрены в `we`, в частности zero-trust, и актуальность `doc/SECURITY.md`.
- Сверка: `doc/SECURITY.md` до правки был актуален («zero-trust применяется частично, рамка не закреплена»); в `we` отсутствовала явная рамка/матрица границ (`ai-rnd` REGULATION §6.9, урок `L-30`), не было `CODING-STANDARD` §14.7 и шаблона записи ревью (0017 W2). Частично внедрены AI-контроль (`SPEC-F`), `L-29`, `L-31`, `L-32`; не внедрены остатки — см. «Остаток».
- Норматив: `SPEC-F` §1.1 (рамка и матрица девяти границ доверия), `REQ-SEC-058`, §3/§4/§6, `AC-SEC-07` (`SPEC-Q`), `SPEC-J`/`SPEC.md`/`SPEC-N`/`GLOSSARY`; `AGENTS.md` §0/§6; `CODING-STANDARD` §14.4c/§14.7; `checklists/secure-development.md` (Zero-trust, закрытие находки прошлого аудита); скилы `safe-go`/`security-audit` (рамка, точка использования, low-trust, структурированное решение, abuse-тесты/TOCTOU/fuzz, DoD); `templates/AGENT-REVIEW.md`; `scripts/secdev-check.py` (проверка токенов рамки/матрицы/abuse/ИИ-ревью).
- Документы: `doc/SECURITY.md` §1.3/§3/§4/§6/§7 (zero-trust — внедрено, матрица границ), `doc/ai/audit/2026-12-internal-audit.md` §4a, PLAN-0114, `D-246`, `TRACE-MAP`/`TRACE`, `EVIDENCE`, `doc/ai/STATE.md`; `doc/ai/index/*` обновлены.
- Остаток (не внедрено, требует решения Автора): `NORM-MAP.tsv`/`norm-map-check`, `sbom.py`/SBOM, `checklists/agent-development.md`, реестр ИИ-инструментов (`SPEC-R` §8), AI-review-гейт/`known-regressions` (по применимости), скил `full-project-audit`.
- Проверки: `make secdev-check`, `make trace-check`, `make glossary-check`, `make ai-docs-check`, `make scaffold-check`, `make check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <ci-gha> — CI GitHub Actions для репозитория

- Основание: указание Автора «давай соберем CI для github.com»; `D-245`, `doc/SPEC/SPEC-R-tools.md` §6.
- Добавлен `.github/workflows/ci.yml` (GitHub Actions, `ubuntu-24.04`; push/PR в `develop`/`main`; `permissions: contents: read`; concurrency): `gates` (`make check`; закреплённые `golangci-lint` v2.14.0, `gosec` v2.29.0, `govulncheck` v1.9.0; `tmux`, `poppler-utils`), `race-e2e` (`make test-race`, `make e2e-matrix-check`, `make redact-corpus-check`, firefox-тег, доп. fuzz `FuzzRender`/`FuzzLoadLibrary`/`FuzzMaskRoundTrip`), `extensions` (`bubblewrap` + sysctl user namespaces, `make ext-pilot-check`, `make check-external`), `windows` (`wine`/`xvfb`, `make windows-check`, `make build-linux-arm64`), `docs` (`pandoc`/`weasyprint`/`pyphen`, `make docs`).
- Без приватного `../ai-rnd`: `Makefile` — `ai-docs-check`/`idea-check` печатают явный SKIP (как `debt-check`/`readme-check`); `scripts/build-docs.sh` — `warn SKIP MD-01` при отсутствии `check-md-lists.py`; внешние ссылки в `check-scaffold.sh` уже SKIP. Локальные гейты не ослаблены.
- Документация: `SPEC-R` §6, `README.md`/`README.en.md`, `AGENTS.md`, `doc/ai/STATE.md`, `doc/ai/quality/DECISIONS.md` (`D-245`), AUDIT-0081 §4.4; проверки: YAML-валидация workflow, `AI_RND=/nonexistent make ai-docs-check idea-check debt-check readme-check scaffold-check` PASS (явные SKIP), `make check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <render-hint-system-prompt> — подсказка LLM о рендеринге: A/B-эксперимент и Mermaid-only (`D-244`, QA-0091)

- Основание: сообщения Автора 2026-12-24: «Мне кажется в системном промпте нужно подсказать LLM, что we умеет рендерить LaTeX, Markdown, Mermaid»; «Или это лишнее замусыривание контекста? Нужно принять решение на основе доказательных экспериментов».
- Эксперимент (`QA-0091`): `we run --mode json` без инструментов/контекста, 3 модели (`opencode-go/deepseek-v4.1-flash`, `opencode-go/deepseek-v4-pro`, `bigpc-q4/qwen4-35b-a3b`), 146 ответов; руки `base`, полная подсказка (126 байт/+33 input tokens) и mhint (81 байт/+18 токенов). Markdown/LaTeX — 100% baseline (6/6), эффекта нет. Mermaid на diagram-задаче: `base` 26/35 (74,3%), `full` 35/35 (100%), `mhint` 30/30 (100%); Fisher p≈0,0022; на простых задачах Mermaid не появляется (0/18 base, 0/18 full, 0/10 mhint). Статический префикс TUI — ~5990 токенов, mhint ~0,3%.
- Решение (`D-244`): в `# Environment` main-сессии TUI (fullscreen и regular) — только `Terminal rendering: Mermaid diagrams (```mermaid fenced blocks) are rendered.`; при `markdown.mermaid: off` подсказки нет; в CLI/RPC и субагентах нет; `--system-prompt` заменяет. Markdown/LaTeX в промпт не включаются.
- Код: `internal/core/interface.go` (`Options.RenderHint`), `internal/core/loop.go` (`buildAgentSystemPrompt`), `internal/tui/render_hint.go` (`RenderHintFrom`, `renderingHint`), `internal/tui/remote_image.go` (`requestContext`), `internal/tui/tui.go`/`interface.go` (кэш оценки базового контекста), `internal/cmd/tui.go` (проброс в run/preview/оценку контекста).
- Тесты: `internal/core/system_prompt_test.go` (`TestRenderHintPromptDefaultOnly`), `internal/tui/render_hint_test.go` (`TestRenderHintRequestPrompt`), обновлены сигнатуры моков `footer_ctx_live_test.go`; `go test ./internal/core ./internal/tui ./internal/cmd -count=1` PASS.
- Документы: `REQ-PRM-001`, `SPEC-D` §5.11, `AC-PRM-01`, `SPEC-H`, `TRACE`/`TRACE-MAP`/`EVIDENCE`, `doc/manual` RU/EN, handbook RU/EN (`16-system-prompt.md`), `DECISIONS.md` `D-244`, `STATE.md`, `QA-0091`; артефакты в `build/render-hint-exp/` (вне git); `make handbook`, `make index`; push не выполнялся (`D-07`).

- ADR: `ADR-0077` (`doc/ai/adr/0077-render-hint-system-prompt.md`) — доказательная база: `QA-0091` (146 ответов, 3 модели; Mermaid 74,3%→100%, p≈0,0022; mhint +18 токенов).

## 2026-12-24 (AI-ассистент) <footer-cost-line2> — стоимость сессии в футере только на строке 2 (`D-243`)

- Основание: сообщения Автора 2026-12-24: «Почему ты пишешь, что стоимость и в первой и во второй строке?», «Не лучше ли ВСЕГДА выводить стоимость НА ОДНОЙ строке?», «уточни как у pi/opencode/codewhale», «нам важно "итого"», «Для субагентов стоимость отображать тоже суммарную», «Давай норматив уточним. Выводим стоимость ТОЛЬКО на второй строке. Это итоговая стоимость ВСЕЙ сессии. Там же выводим стоимость в процессе работы (суммарную, но обновляющуюся в реальном времени). Утверждаю. Реализуй».
- Сравнение аналогов (RS-0030/0005): pi 1.10.0 — одна позиция (строка 2, накопленная стоимость сессии); opencode — в ядре футера стоимости нет, популярен плагин opencode-statusbar с live per-session итогом; codewhale 0.10.4 — стоимости в футере нет.
- Норматив: `REQ-TUI-029` (`doc/SPEC/SPEC.md`) — поле стоимости только на строке 2 в обоих режимах (busy и ввод), значение — суммарная стоимость всей сессии, live-обновление по usage и оценке итерации, fit-or-drop; строка 1 — без стоимости. `SPEC-T` §2.1.6/§5.7, `AC-TUI-01`, `SPEC-H`, TRACE/TRACE-MAP/EVIDENCE обновлены. Решение — `D-243` (`doc/ai/quality/DECISIONS.md`).
- Код: `internal/tui/footer.go` `fullFooterLines` — удалён cost из busy-строки 1, добавлен в busy-строку 2 перед `[Esc abort]` (fit-or-drop); idle-ветка без изменений (стоимость уже на строке 2). Субагент: стоимость в наблюдении/пикере — суммарный `Usage` субагента (итого), код не менялся (уже суммарный).
- Тесты: `TestBusyFooterShowsSessionCostOnLine2Only` (вместо `TestBusyFooterShowsCostAfterModelOnlyWhenItFits`); `go test ./internal/tui ./internal/cmd -count=1` PASS; tmux `UI-040` обновлён (`scripts/tui-tmux-test.py`), `make tui-tmux-check` — 86/86 PASS; `TUI-CHECKS.tsv` (`UI-040`) обновлён.
- Документы: handbook RU/EN (`03-tui`, `92-reference-tui` через `tools/handbook`), manual RU/EN, `doc/ai/STATE.md`, `doc/ai/index/*` (`make index`); `make handbook-check`, `make trace-check`, `make docs-i18n-check`, `make man-check`, `make blanklines-check`, `make tui-width-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <bug0128-startup-input> — стартовый опрос TUI больше не теряет пользовательский ввод

- Дефект: [BUG-0128](doc/ai/bugs/0128.startup-query-swallows-input.md) ИСПРАВЛЕН по вопросу Автора «`queryTerminalCapabilities` — что это за проблема? Я бы разобрал» (наблюдение AUDIT-0081 §3.4): цикл стартового опроса читал ответы до `DA1` в локальный буфер и выбрасывал не-ответные байты, теряя набранный текст/вставку (а без `DA1` — до 80 мс ожидания).
- Исправление: `internal/tui/lifecycle.go` — `capabilityReplyPatterns`/`capabilityInputRemainder` вырезают только полные ответы терминала (DA1/Kitty flags, cursor-position reports, OSC-палитра, Kitty graphics APC), остаток возвращается через `pushBackInput`; цикл выходит по ошибке чтения; `doc/SPEC/SPEC-T-tui-pi-parity.md` §2 дополнен MUST-строкой о сохранении ввода.
- Регресс: `internal/tui/lifecycle_test.go` — `TestQueryTerminalCapabilitiesPreservesUserInput`, `TestQueryTerminalCapabilitiesPreservesInputWithoutDA1` (FAIL до / PASS после), `TestQueryTerminalCapabilitiesConsumesTerminalReplies` PASS (`build/bugs/0128/repro-*.log`); `go test ./internal/tui -count=1` PASS; `make check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <audit-0081> — полный аудит кода и документации перед релизом 0.0.1

- Основание: указание Автора «проведем ПОЛНЫЙ аудит кода, документации, прогоним тесты перед подготовкой к релизу»; [AUDIT-0081](doc/ai/audit/0081.full-audit-before-release.md).
- Ревизия: `develop@40f6dfd0` (docs-only коммит поверх `db054f03`, включая `e188e02c` BUG-0125 и `db054f03` BUG-0126); проверки: `make check` PASS (`we 0.0.1+40f6dfd`), `make test-race`, `e2e-matrix-check`, `ext-pilot-check` 12/12, `windows-check`, `build-linux-arm64`, `docs`, `redact-corpus-check`, `check-external` (9), `build-redact`, firefox-тег, доп. fuzz (mermaid/redact detect/redact); TRACE 329 PASS/7 PROC, PARITY 43 match/7 out-of-scope, техдолг 0; `make itest` SKIP (нет `tests/itest/smoke.sh`).
- Найдено и исправлено: [BUG-0127](doc/ai/bugs/0127.flaky-long-session-append-scaling.md) — флейк `TestLongSessionAppendScaling` (ratio 4.47-5.17, 4/200; окно замера 200→20000 append без ослабления порога и проверки аллокаций, 60/60 PASS); дрейф `doc/ai/quality/SAFE-GO-WARNINGS.md` (407→412, 5 новых предупреждений классифицированы); дрейф перечня внешних зависимостей в `AGENTS.md`/`SPEC-A`/`SPEC`/`SPEC-O`/`SPEC-R` (добавлены `coder/websocket`, `clipperhouse/displaywidth`/`uax14`).
- Остаток: релизная поставка/тег/merge/push — решение Автора (`D-07`/`D-10`); внешний аудит `D-170`; живой коридор/реальные терминалы/построчное ревью — вне локального объёма; нет конфигурации CI; наблюдение — артефакты Go в игнорируемом `build/` попадают в `go list ./...`. push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <bug0125-image-geometry-race> — гонка ответа `CSI 16 t` и первого кадра

- Дефект: [BUG-0125](doc/ai/bugs/0125.image-geometry-reply-race.md) ИСПРАВЛЕН по сообщению Автора «изображение искажено. Это bug» / «Это была гонка».
- Причина: `queryTerminalCapabilities` отправлял `CSI 16 t` и возвращался до чтения ответа; первый кадр раскладывал inline-изображение по запасной клетке 9x18, пока `CSI 6;h;wt` был в очереди ввода.
- Исправление: `internal/tui/lifecycle.go` — `waitForImageCellSize` ждёт ответ геометрии до 80 мс до первого кадра, применяет его и возвращает прочитанные посторонние байты в `rawReader`; `applyImageCellSize` сбрасывает и `lastImageBlocks`; поздний путь `applyLateKittyGraphics` сохраняет перерисовку. SPEC-T §5.12 уточнён.
- Регресс: `TestQueryTerminalCapabilitiesWaitsForCellGeometry` — FAIL до / PASS после (`build/bugs/0125/repro-*.log`); `go test ./internal/tui -count=1`, `go test -race ./internal/tui -run ...`, `python3 scripts/tui-pty-test.py --bin bin/we`, `make blanklines-check trace-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <bug0122-image-width> — ширина inline-изображений по умолчанию и полоса прокрутки

- Основание: указания Автора 2026-12-24 («Величина по умолчанию ДОЛЖНА быть не 60, а 0 и это означает "по всей ширине". Уточни спецификацию и ADR, если есть. Переделай. Потом исправь и BUG»; «в месте отображения изображения при прокрутке рвется линия scroll-bar»).
- `terminal.imageWidthCells`: умолчание `0` — вся доступная ширина транскрипта (`D-239`), положительное значение ограничивает ширину (кламп 200), отрицательные отклоняются; обновлены `internal/config` (defaults, validation, tree, confdocs, README), `internal/tui/terminal_image.go`, `SPEC-T` §5.12, manual RU/EN, handbook.
- `BUG-0122` ИСПРАВЛЕН: `renderRawAt` (`internal/tui/tui.go`) независимо перерисовывает ячейку полосы прокрутки (`writeImageScrollbar`) для всех видимых строк, покрытых inline-изображением, после Kitty-размещений в полном и дифференциальном кадрах; регресс `TestInlineImageScrollbarColumnStaysIntact` падал до исправления на `row 16 scrollbar cell = ' '` (проверено `-overlay`) и проходит после; добавлен `TestInlineImageDefaultsToFullWidth`.
- Проверки: `go test ./internal/tui -run 'TestInlineImage|TestTranscriptInlineImage|TestDetectImageProtocol|TestEncode' -count=1`, `go test ./internal/config -run 'TestPiConfig|TestDefault|TestConfig' -count=1`, `make confdocs-check handbook-check readme-check` — PASS. В дереве остаются чужие незавершённые правки (в т.ч. `TestVisibleLinkActions`); push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <audit-0080-closure> — Go 1.27.5, gosec 0, классификация safe-go, подготовка `develop`→`main`

- Основание: указание Автора «Обнови Go. Давай закроем находки gosec. Реиз (тег) пока не выпускаем. Но готовимся к заливке develop в main. Закрываем все, что не закрыто. Мои опечатки исправляй»; `doc/ai/qa/0088.gosec-and-go1275-closure.md`.
- Go: `go env -w GOTOOLCHAIN=go1.27.5`, `go.mod` `toolchain go1.27.5`; `go version` 1.27.5; `govulncheck ./...` PASS; `AGENTS.md`/`README.{,en.}` обновлены (1.27.5+).
- `gosec`: 206 → 0 (425 файлов, 124031 строка, 196 `#nosec` с обязательными правилом и обоснованием): исправлены `HeaderTimeout` OAuth-сервера, сравнение руны без усечения, граница `uint64→int`, проверки длины/индексов, временный файл `.we-pack` (`CreateTemp` 0600), `xargs -d '\n'`; `make gosec-check` добавлен в `make check`; `make lint` 0 issues.
- `safe-go-scan`: 407 предупреждений (errors=0) классифицированы в `doc/ai/quality/SAFE-GO-WARNINGS.md`; `D-001w`/`D-020w` исправлены.
- Процесс/доки: в `make check` добавлены `readme-check`, `lint`, `gosec-check`, `govulncheck-check`; `SPEC-R` §3 обновлён; `ChangeLog` — исправлены опечатки Автора («реализован», «встроить непосредственно»); удалены игнорируемые `tui.test`, `bench-main.log`; `handbook`/`README`/index пересобраны.
- Проверки: `make check`, `test-race`, `e2e-matrix-check`, `ext-pilot-check` 12/12, `windows-check`, `build-linux-arm64`, `docs`+`SHA256SUMS`, `redact-corpus-check`, `check-external`, firefox-тег — PASS. `make brief`: TODO 0, debt 0. Тег `v0.0.1`, архивы, merge `develop`→`main`, push не выполнялись (решение Автора, `D-07`/`D-10`).

## 2026-12-24 (AI-ассистент) <audit-0080> — аудит готовности и зрелости, аудит кода и документации

- Основание: указание Автора «провести все проверки готовности и зрелости проекта, аудит кода и документации»; `doc/ai/audit/0080.readiness-maturity-audit.md`.
- Проверки на `develop@4e20bfe4` (правки Автора `ChangeLog`/`icon/we-icon.png` в индексе не изменялись, `D-08`): `make check` PASS; `make test-race`, `make e2e-matrix-check`, `make ext-pilot-check` 12/12, `make windows-check`, `make build-linux-arm64`, `make docs`, `make redact-corpus-check`, `make check-external` (9 модулей), `go test -tags we_firefox_mcp`, дополнительные fuzz-цели — PASS. `TRACE`: 332 строки (325 PASS, 7 PROC, 0 пропусков); `PARITY`: 43 match / 7 out-of-scope / 0 planned; техдолг 0.
- Найдено и исправлено: `make lint` 5 замечаний `D-234` (`internal/tui/terminal_width*.go`, `transcript.go`) → `0 issues`; `make readme-check` (2 пакета) и битая ссылка `![alt](src)` в `pkg/markdown/README.md` из doc-комментария `IsImageLine` → пересборка README и правка комментария, `scaffold-check` PASS; расхождение `FEATURES.md` §2.14/`IDEA.md` `I-23` с SPEC по sixel (sixel-кодер не реализуется) и статус «план» → приведено к `D-234`/PLAN-0113/`SPEC-T`, перегенерированы `FEATURES.pdf`/`IDEA.pdf`/handbook; устаревший `PLAN.md` актуализирован; добавлена строка `REQ-TUI-045` в `EVIDENCE.tsv` и расширена матрица `SPEC-H` (TUI 001..046, `AC-TUI-07`).
- Остаток: системный Go 1.27.4 уязвим по 4 stdlib (`GO-2026-7052/7051/7049/7038`), на `GOTOOLCHAIN=go1.27.5 govulncheck ./...` — `No vulnerabilities found`; 206 находок `gosec` (46 HIGH) и 403 предупреждения `safe-go-scan` не классифицированы; `make check` не включает `lint`/`readme-check`/`govulncheck`/e2e/ext-pilot/windows (рекомендация Автору); релизная поставка/тег/merge/push — зона Автора (`D-07`/`D-10`); внешний аудит `D-170`.
- Документы: `doc/ai/audit/0080.readiness-maturity-audit.md`, `STATE.md`, `AGENT-LOG.md`; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <transcript-images> — изображения в транскрипте (D-234, PLAN-0113)

- `I-23`, `FEATURES.md` §2.14: inline-изображения в транскрипте — активная проба Kitty graphics (`ESC _G … a=q`), markdown-изображения `![alt](src)` (файл/`~/`/относительно WorkDir/`file://`/`data:`) и текстовая деградация на терминалах без графики/без OSC.
- `pkg/markdown`: `Style.Image`, `IsImageLine`, inline-изображения как ссылки; `internal/tui`: `KittyGraphicsQuery`/`ParseKittyGraphicsReply`, `applyLateKittyGraphics`, поглощение APC-ответа, `resolveMarkdownImage`, маркерные строки и fallback `[image: <alt>]`.
- `cterm/pkg/vt`: ответ на `CSI 16 t` (`CSI 6;h;wt`) по метрикам клетки виджета.
- Тесты: `pkg/markdown/image_test.go`, `internal/tui/markdown_image_test.go`, `../cterm/pkg/vt/parser_test.go` (`Test_Parser_CellSizeQuery`). Обновлены `SPEC-T` §5.12а, `REQ-TUI-011/017`, cterm `REQ-IMG-003`, manual RU/EN, handbook.

## 2026-12-24 (AI-ассистент) <esc115> — Escape и метка прав

- BUG-0115: передача отмены в обновление `idx` и поиск ссылок. Регресс на `aa5522a` воспроизведён, `go test -race ./internal/idx ./internal/tools -count=1` прошёл. Точное время нажатия в пользовательском журнале неизвестно.
- REQ-TUI-029/030: `perm:<N>` в футере, примерах и справке RU/EN; режим, число правил и цвета не меняются. Контроль: `make handbook-check trace-check`, `go test ./internal/tui`.

## 2026-12-24 (AI-ассистент) <ctx-start> — контекст при старте

- D-230, REQ-TUI-029: локальная оценка системного промпта, схем инструментов и истории отделена от расхода. После ответа сохраняется измерение последнего вызова main.
- Проверки: `go test ./internal/tui -count=1` (`dist/context-tui.log`), tmux UI-097 (системный промпт без трафика). На первом прогоне UI-020 выявил нехватку одной колонки; добавлено сокращение пути.
- Повтор `make tui-pty-check tui-tmux-check` успешен (`dist/context-ui.log`, `build/tui-tmux/UI-097.txt`: `~3.3%/128K ↑0 ↓0`). `make check` остановлен на покрытии параллельно изменяемого `internal/idx` (79,46%, `dist/context-check2.log`).

## 2026-12-24 (AI-ассистент) <width0116> — BUG-0116: ширина emoji в таблицах

- D-232, REQ-TUI-006: добавлен `internal/cellwidth` и стартовая проба CSI 6n по 18 контрольным графемам; профили VS16, аддитивных ZWJ и модификаторов тона кожи применяются через `pkg/textwidth`/`internal/linewrap`; неполный ответ даёт стандартный профиль.
- Регресс: unit Go PASS (`dist/width-unit.log`), реальная матрица `scripts/tui-width-matrix.py` 7/7 PASS (`dist/width-matrix4.log`), PTY/tmux PASS (`UI-097`, `UI-098` PASS). Ветка `fix/0116-width`.
- Руководства RU/EN, handbook, README/index обновлены; полный `make check` — PASS (`dist/width-check3.log`, check: PASS).

## 2026-12-24 (AI-ассистент) <linux-readiness> — повторная проверка 0079

- Linux проверен на пользовательском Go 1.27.5; системный симлинк не переключён из-за прав. `govulncheck`, lint, README и сфокусированный Firefox-tag прошли. Windows исключён по указанию Автора.
- [BUG-0110](doc/ai/bugs/0110.legacy-firefox-tag-tests.md), [BUG-0111](doc/ai/bugs/0111.lua-extension-quick-start.md), [BUG-0112](doc/ai/bugs/0112.redaction-startup-fail-open.md), [BUG-0113](doc/ai/bugs/0113.unstable-linux-test-matrix.md); проверки и остатки — [QA-0082](doc/ai/qa/0082.linux-readiness-follow-up.md).

## 2026-12-24 (AI-ассистент) <handbook-ui> — BUG-0109: поиск и подсказки `/handbook`

- Совпадения подсвечиваются инверсией без изменения Markdown; статус и подсказки разнесены, `/`, `n`, `N`, `g`, `G`, `q` выделены яркостью.
- Регресс `TestHandbookPagerSearchHighlightAndFooter`, tmux `UI-096`; [BUG-0109](doc/ai/bugs/0109.handbook-search-and-footer.md). Общий `make check` блокирует `safe-go-scan` вне правки.

## 2026-12-24 (AI-ассистент) <cd-display> — BUG-0108: логический путь в футере

- Запуск из оболочки, `-C`/`--workdir` и `/cd` теперь сохраняют логический путь для полного и компактного футера. Относительный `/cd` и `TAB` следуют этому пути, пока он указывает на текущий каталог.
- Инструменты, права, доверие и сохранённый рабочий каталог продолжают использовать канонический путь. Другое имя того же каталога не перезагружает проект.
- Регресс `TestCDCommandLogicalFooterAndNavigation`: FAIL до / PASS после; `make tui-tmux-check`: 85 проверок, `UI-093` PASS (`build/tui-tmux/report.json`). [BUG-0108](doc/ai/bugs/0108.tui-cd-display-path.md).

## 2026-12-24 (AI-ассистент) <footer-byte-labels> — подписи байтов в футере строчными буквами

- По указанию Автора подписи счётчиков запросов/ответов — `tx:`/`rx:` в основном футере, футере субагента и пикере; значения и порядок метрик не меняются.
- Обновлены SPEC, руководства RU/EN, глоссарий, справочник и проверки unit/tmux. Исторические записи сохранены.

## 2026-12-24 (AI-ассистент) <bug-0106-c1-controls> — BUG-0106: управляющие символы C1 не санитизировались в транскрипте/Markdown/diff

- Сообщение Автора: «Почему-то попадает управляющий символ»; после BUG-0104 вырезаются ANSI-последовательности и C0/DEL, но C1 (`U+0080–U+009F`) проходили через `sanitize`.
- Репро: `sanitize("a\u0085b\u009cc")` возвращал строку без изменений (TUI, `pkg/markdown`, `pkg/diff`) — регресс-тесты FAIL до фикса (`build/bugs/0106/repro-before.log`).
- Исправление: расширены проверки control-символов до `0x7f–0x9f` в `internal/tui/tui.go` (замена на `�`), `pkg/markdown/render.go` и `pkg/diff/diff.go` (удаление); `pkg/mermaid`/`ext_logger` уже покрывали C1.
- Тесты: `TestSanitizeStripsWholeAnsiSequences` (кейс `c1 controls`), `TestRenderStripsC1Controls` (markdown/diff) PASS после фикса (`build/bugs/0106/repro-after.log`); `go test ./internal/tui ./pkg/markdown ./pkg/diff ./pkg/textwidth -count=1` PASS.
- Отчёт: `doc/ai/bugs/0106.c1-control-chars-not-sanitized.md`; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <redaction-footer-slash> — индикатор redaction в футере: `<policy>/<source>`

- Предложение Автора: выводить `A/B`, где `A` — политика (`send|ask|mask`), `B` — источник (`user|project|session` из `effective-source`, без `global`); пересмотр `D-222` (`D-223`).
- Код: `redactionPolicyMarker()` (`internal/tui/redaction_prompt.go`) возвращает `<policy>/<source>` (`mask/project`, `send/user`, `mask/session`); политика `ask` (дефолт) по-прежнему не показывается (`REQ-SEC-051`); `warning`, fit-or-drop и резерв контекста не изменились.
- SPEC/руководства: `SPEC-F` (`REQ-SEC-051`), `SPEC-Q` (`AC-SEC-06`), `SPEC-T` §2.1.6/§5.3a, `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`, `TUI-CHECKS.tsv` (UI-059/UI-061/UI-095), `manual.{ru,en}.md`; статус (`redaction: enabled`), `[redaction]` и `/redaction` не менялись; `D-223`.
- Тесты: `TestRedactionFooterMarkerMatchesEffectiveSource` (`want = policy + "/" + source`, узкий футер для drop — 32 колонки), `scripts/tui-tmux-test.py` (UI-059/UI-061/UI-095).
- push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <redaction-footer-bare> — индикатор redaction в футере без префикса: `<policy>(<source>)`

- Замечание Автора: «восклицательный знак мы выбрали плохо» — пересмотр `D-221` (`D-222`).
- Код: `redactionPolicyMarker()` (`internal/tui/redaction_prompt.go`) возвращает `<policy>(<source>)` (`mask(project)`, `send(user)`) без префикса; источник `session|project|user` без `global`, `warning`, fit-or-drop и резерв контекста не изменились.
- SPEC/руководства: `SPEC-F` (`REQ-SEC-051`), `SPEC-Q` (`AC-SEC-06`), `SPEC-T` §2.1.6/§5.3a, `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`, `TUI-CHECKS.tsv` (UI-059/UI-061/UI-095), `manual.{ru,en}.md`; статус (`redaction: enabled`), `[redaction]` и `/redaction` не менялись; `D-222`.
- Тесты: `TestRedactionFooterMarkerMatchesEffectiveSource` (`want = policy + "(" + source + ")"`, узкий футер для drop — 32 колонки), `scripts/tui-tmux-test.py` (UI-059/UI-061/UI-095).
- push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <redaction-footer-compact> — индикатор redaction в футере: `redaction:<policy>(<source>)` → `!<policy>(<source>)`

- Указания Автора: сделать вывод redaction в футере компактнее; вариант `!mask(project)` (один символ-якорь) выбран Автором.
- Код: `redactionPolicyMarker()` (`internal/tui/redaction_prompt.go`) возвращает `!<policy>(<source>)` (было `redaction:<policy>(<source>)`), источник `session|project|user` без `global` и fit-or-drop/резерв контекста не изменились.
- SPEC/руководства: `SPEC-F` (`REQ-SEC-051`), `SPEC-Q` (`AC-SEC-06`), `SPEC-T` §2.1.6/§5.3a, `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`, `TUI-CHECKS.tsv` (UI-059/UI-061/UI-095), `manual.{ru,en}.md`; статус (`redaction: enabled`), `[redaction]` и команда `/redaction` не менялись; решение `D-221`.
- Тесты: `TestRedactionFooterMarkerMatchesEffectiveSource` (`want = "!" + policy + "(" + source + ")"`, узкий футер для проверки drop — 32 колонки), `scripts/tui-tmux-test.py` (UI-059/UI-061/UI-095); `go test ./internal/tui -run 'Redaction|Footer' -count=1` PASS.
- push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <redact-single-dash-flags> — BUG-0001: `redact` принимает длинные опции с одним дефисом

- Указание Автора: `redact` не обрабатывает `-render` (только `--render`); Go-приложения обычно используют `flag`, которому безразлично число дефисов; считать BUG.
- Воспроизведение: `printf '# Title\n\n**bold**\n' | redact -render` → `unknown option -render`, exit 2; до фикса оба регресс-теста FAIL.
- Причина: самописный `parseArgs` (`redact/cli/flags.go`) распознавал длинные опции только по префиксу `--`.
- Исправление: перед разбором длинных опций `-name`/`-name=value` с известным именем (`isLongOption`) нормализуется в `--name`; короткие опции и слитные значения (`-d FILE`, `-Cproject`, `-w=24`) сохранены; `--` по-прежнему завершает опции. Обновлены `REQ-REDACT-013`, man RU/EN `redact.{1,ru.1}`, отчёт `redact/doc/ai/bugs/0001.single-dash-long-options.md`.
- Регресс-тесты: `TestParseArgsAcceptsSingleDashLongOptions`, `TestSingleDashLongRenderOption` (ДО FAIL, ПОСЛЕ PASS); `go test ./redact/... ./pkg/redact/... ./cmd/redact -count=1`, `go test -race ./redact/...`, `go vet`, `scripts/check-man.sh`, `make blanklines-check`, `make code-docrefs`, `make safe-go-scan` (errors=0), `make index`/`make index-check` — PASS. Отчёт: `redact/doc/ai/bugs/0001.single-dash-long-options.md`. Push не выполнялся (`D-07`).

## 2026-12-23 (AI-ассистент) <lint-spec-active> — все замечания линтера закрыты, SPEC 0.0.1 ACTIVE

- Указания Автора: закрыть все замечания `golangci-lint`; тег пока не ставить; снять DRAFT из SPEC; внешний аудит отложить, внутренний — с разными моделями; исправить EVIDENCE.
- `make lint` → `0 issues`; неограниченный прогон (`--max-issues-per-linter=0 --max-same-issues=0`): `errcheck` 1072 и `staticcheck` 7 закрыты, также `ineffassign` 17 и `unused` 50 (транзитивно); автофиксы `golangci-lint --fix`; удалён мёртвый код; ошибки `Close`/`Fprintf`/`Chdir`/`handleKey` и т.п. обработаны явно; вывод CLI/TUI вынесен в `output.go` (`outWritef`/`uiOutWriteln`), чтобы `safe-go-scan` остался `errors=0`; исправлены `QF`/`S`/`SA`/`ST`; `subagent.go` использует `subMode` (cap managed policy) в `Mode`/аудите; `timeout.go` использует `DialContext`; `tar.TypeReg`; `go test ./...`, `make check`, `make test-race`, `make safe-go-scan` (`errors=0`) PASS.
- `doc/SPEC`: `SPEC.md` и приложения A–W переведены `DRAFT` → `ACTIVE` (утверждено Автором 2026-12-23, `D-214`), вхождений `DRAFT` в `doc/SPEC` 0.
- `doc/ai/quality/EVIDENCE.tsv`: +41 строка из `TRACE-MAP.tsv` (251 строка, пропущено `REQ/INV` — 0).
- Политика аудита: внешний аудит пока отложен (`D-170`), внутренний — с разными моделями (`D-214`); обновлены `doc/ai/audit/2026-12-internal-audit.md`, `doc/ai/audit/0078.release-readiness-0.0.1.md` §8.
- Тег `v0.0.1` не ставился; релизная подготовка продолжается.

## 2026-12-23 (AI-ассистент) <release-readiness-0.0.1> — аудит готовности к первому релизу

- Указание Автора: проверить остатки/недоработки, прогнать все тесты, провести аудит зрелости, дополнить FEATURES.md/PDF, проверить выполнение требований SPEC.
- Аудит: `doc/ai/audit/0078.release-readiness-0.0.1.md`. Трассировка: 238 REQ, 9 INV, 70 AC; `TRACE-MAP.tsv`/`TRACE.tsv` 318 строк (311 PASS, 7 PROC), 0 пропущенных/неклассифицированных; `make trace-check`/`make parity` PASS; debt 0, TODO очищен.
- Проверки: `make check` PASS (включая 82 tmux, PTY, fuzz 8, trace, index, safe-go-scan errors=0); `make test-race` PASS; `make e2e-matrix-check` PASS; `make ext-pilot-check` 12/12; `make windows-check` PASS (Wine); `make docs` PASS; `make readme-check` PASS; `make build`/build-linux-arm64/build-windows PASS.
- Исправлено в ходе аудита: `AGENT-LOG.md` ссылка `[0084]` -> `[BUG-0084]`; удалён внеgit остаток `build/debt/td014` (ломал `go vet`); `TestRun_ParallelSubagents` переведён на барьер вместо таймера (флейк под `-race`); `scripts/ext-pilot.sh` переведён на `we mcp --scope project ...` вместо удалённой ветки `we config mcp`; исправлены MD-01 в manual RU/EN и extensions EN; FEATURES.md/PDF дополнены §2.11/§2.12 и актуализированы §3/§5/§7; TODO очищен.
- Остаток: `make lint` даёт 168 замечаний (`errcheck` 50, `ineffassign` 18, `staticcheck` 50, `unused` 50) — не входит в `make check`, требуется решение Автора до публичного релиза; тег `v0.0.1`, merge/push и сборка архивов/CHECKSUMS — по решению Автора (`D-07`/`D-10`); `doc/ai/qa/0009.release-0.0.1.md` — исторический протокол (актуализировать на финальном коммите); `SPEC.md`/`SPEC-I` DRAFT и `/cd` — на утверждении Автора; внешний аудит отложен `D-170` (пересмотр при подготовке к релизу). Коммиты: `b2f7c1f`, `6d8d416`.

## 2026-12-23 (AI-ассистент) <perf-live-stream-cache> — BUG-0098: кэш combined-рендера живого стрима (TUI)

- Указание Автора: разобрать тормозящий процесс `we` (CPU/память/рендер длинной истории) и исправить найденный дефект.
- Диагностика живого процесса PID 2565208 (`we tui --resume`, сессия 3,7 МБ, 1653 записи): активный ход (`s.busy`, статус `⠙ Working … [Esc abort]`), 8–10 кадров/с, среднее 16,9 % CPU за 17ч52м, пики 100–120 % CPU; RSS 135–183 МБ циклически меняется (GC, не утечка); goroutine ~30, все спящие/ожидают сеть/ввод. `strace`: запись 726 Б в терминал каждые ~100 мс; `gdb`/`SIGABRT` на копии сессии — полный дамп goroutine. См. `doc/ai/bugs/0098.live-stream-frame-full-copy.md`.
- Первопричина: `buildTranscriptData` (`internal/tui/transcript.go`) при непустом `liveSegments()` копировал все base-слайсы (`lines`/`groups`/`views`/`promptStarts`) на каждый вызов; `renderRawAt` вызывает его 1–2 раза за кадр, а тик спиннера 100 мс → мегабайты аллокаций на кадр и GC-пики. Замер ДО (1200 ходов, 80×24): 8,5 МБ/кадр, 2,79 мс; без live — 22,8 КБ, 42,8 мкс.
- Исправление: `liveTranscriptCache` (combined base+live на ширину) с переиспользованием буфера хвоста; при неизменном live — возврат кэша; при дельте — `clear` хвоста до `baseRows`/`baseStarts` и дописывание только live-строк; сброс при смене сигнатуры/очистке live. В `tui.go` сдвиг `promptStarts` при `uiSnap.header` создаёт новый слайс (не мутирует кэш).
- Регресс-тесты: `internal/tui/live_stream_cache_test.go` (`TestLongSessionLiveStreamCachedFrame`, `TestLongSessionLiveDeltaDoesNotCopyBase`, `TestLiveStreamCacheStaleness`): ДО FAIL (2 305 704 Б/кадр; 263 520→2 016 878 Б/дельта), ПОСЛЕ PASS (17 550 Б/кадр; 29→29 Б/дельта).
- Проверки: `go test ./internal/tui -count=1` PASS; `go test -race ./internal/tui -count=1` PASS (115 с); `go vet ./internal/tui` PASS; `make blanklines-check` PASS (791 файл); `make code-docrefs` PASS; `make safe-go-scan` errors=0 (392 warn); `make index` (DOCS/PACKAGES обновлены); `make index-check` PASS после `make index`. `make check` целиком не запускался (параллельные незакоммиченные изменения в дереве); push не выполнялся (`D-07`).
- Остаток: живой процесс PID 2565208 работает на старой сборке (нужен перезапуск после `make build`/установки); длинный ход ждёт провайдера при контексте 3,41 МБ / ~894K токенов (вне объёма рендер-дефекта); `gitBranch()` читает `.git/HEAD` на каждый кадр (мелкий syscall-хвост, вне минимального диффа).

## 2026-12-23 (AI-ассистент) <roadmap-product-goals> — ROADMAP: только крупные цели продукта с чекбоксами (D-212)

- Указания Автора: простая хронология без комментариев; чекбоксы `[x]`/`[ ]`;
  только крупные цели, без мелких работ; процедурные вопросы не относятся к
  дорожной карте продукта.
- `ROADMAP.md`: разделы 2026-12-19..23, 4–5 крупных целей на дату с `- [x]`;
  убраны NOW/NEXT/LATER, статусы-слова, шапка-правила, мелкие подробности
  пилотов и процедурный пункт «идентификация документов/консолидация ADR»;
  открытых целей нет.
- `REQ-DOC-033`, `AC-DOC-06`, `SPEC-N`, `DECISIONS` (`D-212`), индексные карты.
## 2026-12-23 (AI-ассистент) <roadmap-measurable> — убран неизмеримый пункт «Прочее» из ROADMAP (D-211)

- Указание Автора: «Прочее — допустимо в рамках исследования, но не
  допустимо в ROADMAP т.к. не измеримо. Убирай».
- Из `ROADMAP.md` удалён последний пункт `LATER Прочее из исследования
  0024`; вендорские OAuth-адаптеры сверх generic `model-discovery`/OAuth API
  перенесены в `[RS-0024](doc/ai/research/0024.lua-api-maturity-pilot.md)`
  §5 как направление исследования. Обновлены `DECISIONS` (`D-211`), индексные
  карты. Новых ADR нет. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-pilots-wave4> — prompt-rules, model-discovery host test, правило ID документов (D-209, D-210)

- Четвёртая волна субагентов: `extensions/prompt-rules` (`.we/rules.md` →
  `request_append("context")`, fail-open без файла, UTF-8-усечение ≤30 КиБ,
  `/rules status|show|path`, 8 тестов); `internal/cmd/ext_model_discovery_host_test.go`
  (`TestModelDiscoveryHost`: установленный `model-discovery`, real host
  `net-ask` UI, device-flow pending→token, `auth.yaml` 0600, dynamic provider
  `dynoauth/m1,m2`, remove, секреты не печатаются; PASS `-race`).
- `D-209`: пилоты и тест; web-обёртки закрыты встроенными
  `web_search`/`web_fetch`; вендорские OAuth-адаптеры — остаток.
- `D-210` по указанию Автора: `REQ-DOC-034`, `AC-DOC-07`, `SPEC-N` §3.1,
  `doc/ai/README.md` §3 — единая идентификация и ссылки с категорией;
  `ROADMAP` `0024` → `[RS-0024](...)`. Урок передан в `ai-rnd`
  (`L-29`, REGULATION §4.2.1).
- Обновлены `ROADMAP`, `STATE`, `DECISIONS`, `TRACE-MAP`/`TRACE`, индексные
  карты. Push выполняется по указанию Автора.
## 2026-12-23 (AI-ассистент) <lua-pilots-wave3> — net-ask для OAuth, model-discovery, usage-status (D-208)

- Основание: «продолжай»; субагенты под контролем родителя.
- `pkg/ext` + `internal/cmd`: OAuth device/token и browser-flow используют
  `permissions.net-ask` (общий allowlist/UI-подтверждение с net.request/
  ws.connect, один раз на хост; статический net проходит без UI; отказ/без
  UI — отказ без сетевого запроса; defense-in-depth в хосте); новые Go-тесты
  net-ask покрывают static/ask/deny/no-UI/общий allowlist.
- `extensions/model-discovery`: `/model-discovery start|login|poll|cancel|
  status|remove`; OAuth device/browser → токен (секрет не печатается/не в
  session state) → `we.auth.set("dynoauth","oauth",...)` → OpenAI `/models`
  → `we.providers.register`; pending device/browser handle в памяти;
  ошибки без тела/токена; 9 Lua-тестов.
- `extensions/usage-status`: хук `usage` → виджет (`above|below`, токены/
  стоимость/энергия, ≤4 строки ≤80), `/usage status|reset|on|off`,
  `session_shutdown` очищает; без UI тихо; 8 Lua-тестов.
- Контроль: `make lua-check`, `we ext lint` расширений, `go test -race
  ./pkg/ext ./internal/cmd -run 'OAuth|NetAsk|WSDial|Guard'` PASS; README
  сгенерированы luadoc. Обновлены `ROADMAP`, `STATE`, `DECISIONS` (`D-208`),
  SPEC-D/manual OAuth net-ask, индексные карты. Новых ADR нет. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <tui-cd> — TUI `/cd`, `TAB`-дополнение каталогов и `~`, CLI-паритет `-C/--workdir`

- Основание: указание Автора 2026-12-23 («добавить команду `/cd` для смены
  текущего каталога/проекта в TUI… автодополнение по TAB и обработка `~`…
  есть ли в pi, opencode, codewhale? включить в спецификацию и
  реализовать»; «поправить спецификацию, эксплуатационную документацию,
  обеспечить паритет CLI и TUI»; «покрыть тестами… TAB и `~`»).
- Исследование: `doc/ai/research/0029.cd-command-analogs.md` — в pi
  1.10.0 24 slash-команды без `/cd`; opencode v2.6.6 выбирает каталог
  позиционным `<directory>`, `/cd` нет; codewhale 0.10.4 имеет
  `-C/--workspace`, `/cd` не найден.
- Реализация: TUI `/cd [path]` (`internal/tui/fs_commands.go`,
  `command_registry.go`, `commands.go`, `interface.go`, `tui.go`):
  `~`/`~/` через `expandhome`, `~user` fail-closed, существующий каталог,
  канонический путь `cwd:`, `busy`-отказ, trust prompt, перезагрузка
  workspace-конфигурации/ресурсов/прав/trust/redaction, сохранение
  `Header.Cwd`, `TAB` только каталогов (относительные/абсолютные/`~/`,
  скрытые при `.`, симлинки); `tui.Options.ChangeWorkDir`,
  `perm.Service.SetWorkspace`, проводка runtime в `internal/cmd/tui.go`.
  CLI-паритет: `-C DIR`/`--workdir DIR`/`--workdir=DIR`
  (`internal/cmd/cmd.go`, `workdir.go`, `help.go`).
- Спецификация/документация: `REQ-TUI-044`, `REQ-CLI-007`, `AC-TUI-05`,
  `AC-CLI-01`, `SPEC-T`/`V`/`W`/`D`/`H`/`Q`, `TRACE-MAP`/`TRACE`,
  golden `/help`, `manual.{ru,en}.md`, `we.{1,ru.1}`, ADR-0070,
  PLAN-0106, SKILL `we-tui-testing` (`001..044`, `UI-001..093`),
  протокол `doc/ai/qa/0073.tui-cd-command.md`.
- Тесты: `internal/tui/cd_command_test.go` (`TestCDCommand*` —
  переключение/ошибки/busy/callback/trust/TAB/`~`),
  `internal/cmd/workdir_test.go` (`Test_Main_Workdir*`),
  `internal/perm/service_test.go` (`Test_ServiceSetWorkspace`), tmux
  `UI-093` (`scripts/tui-tmux-test.py`, `TUI-CHECKS.tsv`).
- Проверки: `go test ./internal/tui ./internal/cmd ./internal/perm -count=1`
  PASS; `make tui-tmux-check` — 82 PASS (вкл. `UI-093`);
  `make commands-check` ok (35 команд); `make command-map-check`,
  `make trace-check`, `make docs-i18n-check`, `make man-check`,
  `make blanklines-check`, `make safe-go-scan` — PASS; полный `make check`
  — см. `doc/ai/qa/0073.tui-cd-command.md`.
- В базовой линии `develop` уже были исправлены счётчики листьев и
  safe-go `D-001`/`D-022`; при rebase дубликаты пропущены.
- Push не выполнялся (`D-07`). Ветка `feat/0106-cd-command`.
## 2026-12-23 (AI-ассистент) <lua-pilots-wave2> — model-router, git-checkpoint и Go-тест guard (D-208)

- Основание: «продолжай»; субагенты и контроль родителя.
- `extensions/model-router`: `/router` (status/list/use/fast/strong/auto/off/
  reset), настройки fast/strong/threshold/mode, branch-оверрайды в
  `we.session.state`; `before_agent_start` выбирает strong при длине промпта
  > threshold, иначе fast; по фактическому коду select влияет на следующий
  ход (в doc.lua отражено), ошибки select проглатываются; 8 Lua-тестов.
- `extensions/git-checkpoint`: `git stash create` + `stash store -m
  "we-checkpoint: <ms>"`, id 12 hex; `/checkpoint create|list|show|restore|
  drop|status`; restore только на чистом дереве через `stash apply --index`
  без reset/pop; drop только своих записей; auto (agent_settled) и max;
  8 Lua-тестов + smoke на scratch-репо.
- `internal/cmd/ext_guard_host_test.go`: реальный filter pipeline guard:
  `.env`/`rm -rf /` блокируются до исполнения, `notes/ok.txt`/`echo`
  проходят; проверка неизменности каталога расширения; PASS `-race`.
- Контроль: `make lua-check`, `we ext lint` обоих расширений, `go test -race
  ./internal/cmd -run TestGuard` PASS; README сгенерированы luadoc.
- Наблюдение субагента (не исправлялось): при `we run --auto` не-интерактивный
  redaction policy ask отказывает на секретоподобном содержимом инструмента
  (`redaction requires an interactive approver`) — кандидат на разбор Автором.
- Обновлены `ROADMAP`, `DECISIONS` (`D-208`), `STATE`, индексные карты.
  Новых ADR нет. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-pilots-wave> — пилоты handoff, git-commit, guard (субагенты; D-207)

- Основание: указание Автора поручать подзадачи субагентам и контролировать
  как заместитель; ROADMAP LATER.
- Три независимых субагента (разные каталоги, без общих файлов):
  - `extensions/handoff`: команда `/handoff [заметка]`, `session.messages` →
    `model.complete` → `handoff.md`, редакция секретов, лимиты, 6 тестов;
  - `extensions/git-commit`: `/git-commit [сообщение]`, argv-only git,
    opt-in `auto` на `agent_settled`, ошибки без секретов, 7 тестов + smoke
    на scratch-репозитории;
  - `extensions/guard`: fail-closed `tool_call_before` (`.env*`, `*.key`/`*.pem`,
    `.git/config`, `credentials*`/`secrets*`, обходы путей; опасные `rm -rf`
    и `git push --force` main/develop), команда `/guard`, 8 тестов.
- Контроль родителя: `make lua-check` PASS (luadoc/luatest всех расширений),
  `we ext lint` для трёх — ok, README сгенерированы `luadoc` без ручных
  правок. Ограничения зафиксированы в `doc.lua` каждого пилота.
- Обновлены `ROADMAP`, `DECISIONS` (`D-207`), индексные карты. Новых ADR не
  создавалось. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <coding-go> — BUG-0097: файловые инструменты не раскрывали `~` в путях

- Основание: сообщение Автора 2026-12-23 («Нужен был файл — файла нет»):
  отчёт, запрошенный в `~/redacted-1-9321/...`, ушёл в
  `<workspace>/~/redacted-1-9321/...`; поручение: оценить
  `cterm/pkg/expandhome` с возможностью отключения опции в конфиге,
  дополнить SPEC, оформить BUG.
- Первопричина: `internal/tools/guard.go` `resolvePath` не раскрывал
  ведущий `~` (`filepath.IsAbs("~/…") == false` → путь приклеивался к
  workspace); shell-guard и TUI-команды `~` раскрывали — расхождение.
- Исправление: в `resolvePath` — `expandhome.ExpandHome` из
  `github.com/azorg/cterm/pkg/expandhome` (уже одобренный модуль,
  `SPEC-O`), ошибка `~user` — fail-closed; новая опция
  `tools.expandHome` (bool, default true; false — `~` литеральный
  сегмент от workspace) с проводкой `core.Options.DisableToolHomeExpansion`
  → `tools.Policy.DisableExpandHome` (cmd run/subagent/tui/rpc).
- SPEC: `REQ-SEC-030` (`SPEC-F`) — раскрытие `~`/`~/` до проверки границы
  workspace, отказ `~user`, отключение `tools.expandHome=false`;
  `SPEC-B` (`tools`), `SPEC-W` (ключ `tools.expandHome`),
  `TRACE-MAP`/`TRACE`.
- Тесты/конфиг-гейты: `Test_GuardTildeHomeExpansion` (падал ДО, проходит
  ПОСЛЕ), `Test_ToolsExpandHomeConfig`; `confdocs`, `tree`, `source`,
  `unknown`, `pi_setup`, `LeafCount` (273), матрица
  `CONFIG-INVARIANT-AUDIT.tsv` (137 листьев config), README пакетов.
- Отчёт: `doc/ai/bugs/0097.tilde-home-expansion-missing.md`;
  артефакты `build/bugs/0097/` (`repro-before.txt`, `repro-after.txt`,
  `gates.txt`).
- Проверки: `go test ./internal/tools ./internal/core ./internal/config
  ./internal/cmd ./internal/tui -count=1` — PASS; `make blanklines-check
  confdocs-check trace-check command-map-check config-coverage-check
  code-docrefs readme-check index-check` — PASS. Push не выполнялся
  (`D-07`).

## 2026-12-23 (AI-ассистент) <debt-separate-files> — техдолг: отдельные файлы NNNN.<тема>.md и генерируемый реестр

- Основание — указание Автора 2026-12-23: «Давай технический долг
  оформлять ОТДЕЛЬНЫМИ файлами с 4-х значной нумерацией как и другие
  документы»; решение `D-190`.
- `doc/ai/debt/NNNN.<тема>.md`: 29 записей `TD-001..TD-029` перенесены
  без потерь в `0001..0029.<тема>.md` (заголовок `# ТЕХНИЧЕСКИЙ ДОЛГ
  TD-NNN`, поля сохранены); `doc/ai/debt/TECH-DEBT.md` — реестр:
  генерируемые сводка и индекс (`DEBT-SUMMARY`/`DEBT-INDEX`) +
  append-only журнал состояний; `doc/ai/debt/README.md` — правило.
- `AGENTS.md`, `TODO.md`, `scripts/brief.sh`, `scripts/quality-metrics.sh`
  обновлены под новый формат; `D-190` в `doc/ai/quality/DECISIONS.md`,
  `doc/ai/STATE.md` актуализирован.
- Урок пилота передан в `ai-rnd` (`doc/ai/quality/LESSONS.md` `L-28`,
  `pilot/2026-12-23-we-debt-separate-files-lesson.md`,
  `REGULATION.md` §5.7, `SPEC`/`AC-DOC-9`, шаблоны `debt.md`/`TECH-DEBT.md`,
  `tools/debt_check.py` с негативными фикстурами, `IDEA.md` §4.3);
  `make check` и `tools/test_gates.py` (40/40) в `ai-rnd` — PASS.
- Проверки `we`: `make debt-check` (`active=0, findings=0`), `make brief`,
  `make scripts-check`, `make docs-i18n-check`, `make glossary-check`,
  `make trace-check`, `make index`, `make index-check` — PASS. Полный
  `make check` — FAIL на несвязанных с правкой гейтах (`safe-go-scan`:
  D-001 3>0, D-022 1>0; `go-check`; `tui-pty-check`), состав фиксируется
  отдельно.

## 2026-12-23 (AI-ассистент) <td021-report-cancelled> — TD-021: отправка отчёта провайдеру отменена

- Основание — указание Автора 2026-12-23: «Отправку отчета провайдеру
  отменена. Зафиксируй»; решение `D-189`.
- `doc/ai/quality/DECISIONS.md`: `D-189` — отправка внешнего отчёта
  провайдеру по `TD-021` отменена; текст отчёта в QA-0072` §4
  остаётся подготовленным справочным артефактом и не отправляется.
- `doc/ai/qa/0072.textual-toolcall-live-replay.md` §5 и
  `doc/ai/debt/TECH-DEBT.md` (`TD-021`, уточнение 2026-12-23) —
  дополнены; живой повтор (`D-187`) и закрытие `TD-021` в силе.
- Проверки: `debt-check` (`active=0, findings=0`), `make index`,
  `index-check`, `blanklines-check`, `docs-i18n-check` — PASS.
- Push выполнен после изменения (`commit && push`; `D-07`).

## 2026-12-23 (AI-ассистент) <td021-closed> — TD-021 ЗАКРЫТ: живой повтор на модели инцидента и отчёт провайдеру

- Основание — указание Автора 2026-12-23: «Давай закроем остатки
  технического долга» (`D-187`).
- Живой повтор на модели инцидента `opencode-go/deepseek-v4.1-flash`:
  `bin/we run --model opencode-go/deepseek-v4.1-flash --permission-mode
  full-access --redaction-policy send --no-session --mode json
  'Прочитай файл VERSION.txt инструментом read и ответь одним
  предложением, какая в нём версия.'` — PASS: структурный `tool_call`
  `read` (`VERSION.txt` → `0.0.1`), сырой разметки tool-call нет,
  `reason=completed` (2 шага, 1 tool_call, 3523 мс); артефакт
  `build/qa/0072-live-replay.jsonl` (вне git).
- Протокол `doc/ai/qa/0072.textual-toolcall-live-replay.md`: живой
  повтор, текст отчёта провайдеру (§4; отправка — внешнее действие
  Автора, канала/контакта в среде агента нет), приёмка и закрытие.
- `doc/ai/debt/TECH-DEBT.md`: `TD-021` → ЗАКРЫТ 2026-12-23, добавлено
  `Доказательство` (`QA-0072`, живой повтор, отчёт, `D-187`);
  сводка перегенерирована (`debt_check.py --update`): активно 0
  (29 закрытых), красного флага нет, очередь пуста.
- `doc/ai/quality/DECISIONS.md` (`D-187`), `TODO.md`, `doc/ai/STATE.md`
  (Стадия, «Техдолг сейчас», «Сделано»), `AGENT-LOG.md` — актуализированы.
- Проверки: `go test ./pkg/redact/...`, `debt-check` (`active=0,
  findings=0`), `make index`, `index-check`, `blanklines-check`,
  `docs-i18n-check`, `trace-check` — PASS.
- Push выполнен после закрытия пункта (`commit && push`; `D-07`).

## 2026-12-23 (AI-ассистент) <td013-closed> — TD-013 ЗАКРЫТ: приёмка PDF Автором

- Основание — указание Автора 2026-12-23: «TD-013 закрывай, PDF - ok»
  (ручная визуальная приёмка `FEATURES.pdf`/`IDEA.pdf`).
- `doc/ai/qa/0071.pdf-hyphenation.md`: §5 переименован в «Приёмка и
  остаток» — приёмка Автора 2026-12-23 зафиксирована, статус итога
  «ВЫПОЛНЕНО И ПРИНЯТО».
- `doc/ai/debt/TECH-DEBT.md`: `TD-013` → ЗАКРЫТ 2026-12-23, добавлено
  `Доказательство` (`D-177`, словарь `tools/hyphen/hyph_ru_RU.dic`,
  гейт `scripts/check-scaffold.sh`, `QA-0071`, приёмка Автора);
  сводка перегенерирована (`debt_check.py --update`): активно 1
  (`TD-021` ждёт решения Автора), красного флага нет, очередь `TD-021`.
- `TODO.md`, `doc/ai/STATE.md` (Стадия, «Техдолг сейчас», «Сделано»),
  `AGENT-LOG.md` — актуализированы.
- Проверки: `make index`, `make debt-check` (`active=1, findings=0`),
  `make trace-check`, `make index-check`, `make docs-i18n-check`,
  `make glossary-check`, `make scaffold-check`, `make blanklines-check` —
  PASS.
- Push выполнен после закрытия пункта (`commit && push`; `D-07`).

## 2026-12-23 (AI-ассистент) <debt-024-026-013> — TD-024/026/013: внешний аудит отложен, звук в TUI (`UI-091`), автопереносы в PDF

- Основание — указания Автора 2026-12-23: «Внешний аудит откладываем на
  неопределенный срок. Мы еще в разработке. TD-026 делать. TD-013 делать».
- `TD-024` ЗАКРЫТ (`D-170`): внешний аудит 0.0.1 на этапе разработки не
  проводится (пересмотр — при подготовке к релизу или по решению Автора);
  дата следующего квартального внутреннего аудита зафиксирована — не
  позднее 2027-03-31. Документы: `doc/ai/audit/2026-12-internal-audit.md`
  (статус, §4 — обе строки пробелов, §6), `D-170`. Красный флаг `DB-04`
  снят (`debt_check.py --check`: `active=3, findings=0` → после TD-026:
  `active=2, findings=0`).
- `TD-026` ЗАКРЫТ (`D-176`, протокол `doc/ai/qa/0086.sound-notify-tui-and-api.md`):
  - tmux `UI-091` (`scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`):
    TUI-путь `beep` — mock LLM с двумя субагентами, stub `paplay`, параметр
    `volume` задан `we ext config beep volume 32768`; `subagent_end` → 2 ×
    `pip.wav`, `agent_settled` → 1 × `beep.wav`; аргументы
    `--server=unix:<runtime>/pulse/native`, `--client-name=we-beep`,
    `--volume=32768`; WAV генерируются в runtime-каталоге (RIFF/WAVE > 44
    байт); `XDG_RUNTIME_DIR` — под `/run/user/<uid>`, т. к. манифест `beep`
    разрешает `fs` read/write только под `/run/user`;
  - `doc/ai/research/0012.ext-sound-lua-pulseaudio.md` §8 (остаток закрыт) и
    §10: TUI-путь, громкость (`volume` 0..65536 → `--volume`), приёмник
    (`PULSE_SINK` не наследуется `we.exec.run`; сервер — `PULSE_SERVER` или
    `--server`; выбор sink — только `paplay --device`, в `beep` параметра
    нет), звуки `error`/субагентов (`subagent_end.status`/`usage`,
    `agent_settled.reason`/`error`), disposition API-кандидатов:
    `XDG_RUNTIME_DIR`/`PULSE_SERVER` в `we.exec.run`, `we.env.get`,
    `we.dir`, `we.exec.spawn`, hooks `question`/`permission`, capability
    «звук/бип» — ОТМЕНЕНЫ;
  - `.agents/skills/we-ext-sound-notify/SKILL.md` дополнен фактами и
    DoD-пунктом `UI-091`; `doc/ai/qa/TUI-CHECKS.tsv` (`UI-091`).
- `TD-013` В РАБОТЕ (`D-177`, протокол `doc/ai/qa/0071.pdf-hyphenation.md`):
  - `tools/build_idea_pdf.py`: `hyphens: auto`, `hyphenate-character: "-"`,
    `hyphenate-limit-chars: 6 3 3`, код/`pre`/штамп `hyphens: manual`;
    словарь `tools/hyphen/hyph_ru_RU.dic` (Debian `hyphen-ru` 20030310-1.2,
    upstream `ruhyphal`, LPPL-1.2, `tools/hyphen/LICENSE` и `README.md`)
    регистрируется в Pyphen in-process (переопределение
    `WE_HYPHEN_RU_DIC`); предпочтителен in-process WeasyPrint (CLI —
    фолбэк без русского словаря); запись в `doc/ai/quality/PROVENANCE.md`;
  - `FEATURES.pdf` (20 страниц, 166 кириллических фрагментов с дефисом
    против 15 без словаря) и `IDEA.pdf` (121 против 1) пересобраны,
    отпечатки `FEATURES-SHA256`/`IDEA-SHA256` совпадают;
  - гейт `scripts/check-scaffold.sh`: `tools/hyphen/hyph_ru_RU.dic` в
    обязательных файлах; `pdftotext -bbox` дополнительно требует активную
    русскую гифенацию (≥30 кириллических фрагментов с дефисом на документ)
    при сохранении проверки правого поля;
  - остаток: ручная визуальная приёмка `FEATURES.pdf`/`IDEA.pdf` Автором.
- Техдолг: `TD-024`, `TD-026` ЗАКРЫТЫ, `TD-013` В РАБОТЕ; сводка
  перегенерирована (`debt_check.py --update`): активно 2, красного флага
  нет; очередь `TD-013, TD-021`.
- Проверки: `go test ./cmd/... ./internal/... ./pkg/... ./tools/... ./e2e/...`
  PASS; `make scaffold-check` (PDF layout + hyphenation) PASS;
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` —
  UI-091 PASS (в изолированном прогоне `build/only91.py`);
  `debt-check` PASS; `make trace`/`make index` обновлены.
- Push выполнен после закрытия пунктов (`commit && push`; `D-07`).

## 2026-12-23 (AI-ассистент) <session-unmasked> — BUG-0095 / D-178: сессия сохраняется в демаскированном виде

- Основание: указание Автора «Исправляй BUG-0095. Сохраняй в демаскированном
  виде сессию».
- `internal/core`: `result()` отдаёт `Result.Messages` декодированными
  (`unmaskMessagesForOutput` — `Engine.Unmask` по всем сообщениям), поэтому
  файл сессии, `/export`, HTML-экспорт и `we session show/export` содержат
  реальные значения; маскирование остаётся на границе провайдера
  (`prepareOutboundRequest`), аудита и логов (`REQ-SEC-045`), vault — только
  в памяти процесса.
- Документы: `D-178` (`DECISIONS.md`), `REQ-SEC-045`, `SPEC-B`/`SPEC-C`/
  `SPEC-Q` (`AC-SEC-03`, `AC-SEC-05`), `SPEC-T` §2.1.9 и, `REQ-TUI-042`,
  manual RU/EN, BUG-0095; заодно исправлен номер `BUG-0096 → 0095` в
  заголовке записи `<redaction-local-display>`.
- Тесты: `TestRun_RedactionAtModelBoundaryAndDecodeOnReceive` (сессия
  декодирована, запросы к провайдеру маскированы),
  `TestRun_ProviderErrorKeepsPartialText` (частичный текст в сессии
  декодирован). Прогон: `go test ./internal/core ./internal/cmd
  ./internal/tui ./internal/session -count=1` — ok.

## 2026-12-23 (AI-ассистент) <redaction-local-display> — BUG-0095 / D-172: локальный показ TUI декодирует данные

- Основание: сообщение Автора («Мне кажется то, что по Alt+Down выводится
  промт пользователя ПОСЛЕ маскировки (redaction) это скорее BUG») и
  решение `D-172`: Alt+Down и `You:` — введённый пользователем текст;
  команды и выводы инструментов — декодированные данные; только thinking
  модели MAY оставаться маскированным.
- Изменения (`internal/tui`): `redaction_display.go` — `unmaskForDisplay`,
  `decodeToolInputForDisplay` (JSON-значения декодируются после разбора;
  без изменений исходный текст сохраняется); `prompt_panel.go` —
  `recordPrompt` без маскирования, `syncPromptHistory` через `Unmask`;
  `tui.go`/`subagent.go` — `toolEntry.Input`/`Output` декодируются,
  панель и копирование промпта субагента — декодированные; `tree_picker.go`
  — превью `/tree`. Контракты `core` не менялись (`SubagentInfo.Prompt`,
  `EventToolStart.Input` остаются маскированными), сессии/логи/аудит —
  маскированы (`REQ-SEC-045`).
- Спецификация: `D-172` (`DECISIONS.md`; номер `D-171` занят системным
  промптом), `REQ-TUI-035/042/043`, `SPEC-T` §2.1.9 д/ж/з и новый и),
  `BUG-0095` (`doc/ai/bugs/0095.redaction-masked-local-display.md`).
- Тесты: `TestPromptHistoryShowsTypedPrompt`,
  `TestToolEntriesDecodeCommandsAndOutputs`,
  `TestDecodeToolInputKeepsOriginalWhenNothingChanges`,
  `TestSubagentPromptDecodedForPanelAndCopy`,
  `TestMainPromptHistorySourceAndNumbering` (обновлён под `D-172`).
  Прогон: `go test ./internal/tui -count=1`.

## 2026-12-23 (AI-ассистент) <system-prompt> — системный промпт: SPEC, ADR-0055 и секции `# Tools`/`# Model`/`# Environment`

- Основание: указание Автора описать системный промпт коротко в SPEC,
  подробно — в ADR с обоснованием и сравнением с аналогами, добавить
  `codewhale` в аналоги; рекомендации анализа `pi 1.10.0`,
  `opencode v2.2.7`, `codewhale 0.10.4` (фактические запросы).
- Спецификация: `REQ-PRM-001`, `AC-PRM-01`, `SPEC-D` §5.11 (состав,
  порядок, инварианты), `TRACE-MAP`/`TRACE`, `SPEC-H`, `PARITY.tsv` P-050
  и P-046 (codewhale — `load_skill`, без каталога).
- ADR-0055 (`D-171`): гибрид markdown + XML-теги, порядок «стабильные →
  изменчивые», `# Tools` (короткие правила по реестру, без дублирования
  схем), `# Model` (имя/id/провайдер, санитизация к одной строке),
  `# Environment` (каталог, `Platform`, `Date`), экранирование `"` и
  относительные пути в скилах; отклонены `<docs>`, `# Code Mode`,
  `<turn_meta>`; статус — на согласовании.
- Код: `internal/core/loop.go` (`toolGuidanceBlock`, `modelBlock`,
  `environmentBlock`, `promptLine`), `internal/core/interface.go`
  (`Provider`, `ModelName`, `Now`), проброс в `internal/cmd/run.go`
  (text/json, RPC, preview), `tui.go`, `subagent.go`.
- Тесты: `internal/core/system_prompt_test.go` (7 тестов),
  `internal/cmd/preview_test.go` (секции в `--preview-request`); протокол
  `0070.system-prompt.md`.
- Документация: `doc/manual/manual.{ru,en}.md` (абзац о составе промпта),
  `ROADMAP`/`STATE`/`AGENT-LOG`.
- Проверки: `go test ./internal/core ./internal/cmd -count=1` PASS;
  `bin/we run --preview-request --no-mcp hi` — 22 715 симв. / 32 948 байт,
  секции на месте; PASS: `trace-check`, `parity`, `docs-i18n-check`,
  `glossary-check`, `blanklines-check`, `code-docrefs`, `arch-check`,
  `man-check`, `confdocs-check`, `commands-check`, `command-map-check`,
  `readme-check`, `index-check`, `sast-gate`, `secdev-check`, `debt-check`,
  `idea-check`, `config-matrix-check`, `config-coverage-check`,
  `textual-toolcall-check`. Полный `make check` останавливается на
  `scaffold-check` (`SKILL.md` UI range не покрывает `UI-091` — параллельная
  правка `scripts/tui-tmux-test.py`/скила, не наши файлы); `make vet` и
  `make test` падают на `build/debt/td014` (артефакт вне модуля) и
  `e2e` E2E-015 (`UI-091` в параллельной правке); `safe-go-scan` —
  `internal/log/rotating.go` (ADR-0053, предыдущий коммит). Все они
  воспроизводятся без наших изменений. Push не выполнялся (`D-07`).


## 2026-12-23 (AI-ассистент) <lua-adr-consolidation> — консолидация Lua ADR (D-204, D-205)

- Автор утвердил ADR-0067 и указал: не дробить работу на ADR-документы,
  объединить крайние ADR по Lua-расширениям в 1–2.
- Созданы ADR-0068 (ядро Lua API: хуки, контекст, exec/время, settings,
  storage/session.state, model, логи/usage, net-ask) и ADR-0069
  (интеграции: SQLite, HTTP-клиент/сервер, WebSocket, провайдеры, OAuth).
- В `doc/ai/adr/README.md` заменённые ADR-0046..0294, 0052..0054,
  0056..0067 помечены `ЗАМЕНЕНО` со ссылками; файлы сохранены как история.
- `ROADMAP.md`, `STATE`, `DECISIONS` (`D-204`, `D-205`). Новые Lua-шаги —
  в рамках ADR-0068/0069 без новых ADR. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-oauth-pkce-browser> — проект ADR-0067: браузерный OAuth-PKCE flow Lua

- Основание: «ADR принят. Реализуй»; отложенное из ADR-0066.
  ADR-0067 — проект на согласовании (`D-203`).
- `pkg/ext`: `we.oauth.authorize_start/poll/cancel`,
  `LuaCapabilities.OAuthAuthorizeStart/Poll/Cancel`, экспорт
  `PermissionAllowsName/Host` для проверок хоста, whitelisting результатов.
- `internal/cmd/ext_oauth_flow.go`: metadata discovery/динамическая
  регистрация, PKCE S256 и state, loopback callback `127.0.0.1`,
  `openURL` (по умолчанию `openBrowserURL`), таймер/очистка flow,
  одноразовый token-обмен через `oauthPostForm`, `{pending}`, `{error}`.
- Документация: ADR-0067/README, `SPEC-D` `REQ-EXT-070`, `SPEC-Q`
  `AC-EXT-22`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-203`, `STATE`.
- Проверки: `TestHostOAuthBrowserPKCE` (`-race`) PASS; регресс
  device-flow/token/refresh сохранён.
- Остаток: автоматическое обнаружение моделей у вендоров. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-oauth-approve> — ADR-0066 утверждён (D-202)

- Автор утвердил ADR-0066 («ADR принят. Реализуй»): OAuth device-flow/token/
  refresh Lua приняты (`D-202`).
- Обновлены ADR-0066/README, `ROADMAP`, `STATE`, `DECISIONS`. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-oauth-device-flow> — проект ADR-0066: OAuth device-flow, token и refresh для Lua

- Основание: «Принято. продолжай»; следующий шаг ROADMAP — OAuth-поток.
  ADR-0066 — проект на согласовании (`D-201`).
- `pkg/ext`: `we.oauth.device_start/token`, `LuaCapabilities.OAuthPostForm`;
  проверка provider (`permissions.auth`) и endpoint (`permissions.net`),
  form-сборка, whitelisted ответы (`device_code`/`user_code`/…,
  `access_token`/`refresh_token`/…), `{error=code}` для pending/invalid_grant,
  неподдерживаемые grant/URL отклоняются.
- `internal/cmd`: `oauthPostForm` — form POST, offline/proxy, same-host
  редиректы, лимит 64 КиБ, JSON-разбор, OAuth error → `{error}`,
  маскирование сетевых ошибок redaction.
- Документация: ADR-0066/README, `SPEC-D` `REQ-EXT-069`, `SPEC-Q`
  `AC-EXT-21`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-201`, `STATE`.
- Проверки: `TestLuaOAuthDeviceAndToken`, `TestHostOAuthDeviceAndRefresh`
  PASS (`-race`).
- Остаток: браузерный OAuth-PKCE с callback и автообнаружение моделей.
  Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-providers-auth-approve> — ADR-0065 утверждён (D-200)

- Автор утвердил ADR-0065 («Принято. продолжай»): динамические провайдеры и
  OAuth-хранилище Lua приняты (`D-200`).
- Обновлены ADR-0065/README, `ROADMAP`, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-dynamic-providers-auth> — проект ADR-0065: динамические провайдеры и OAuth-хранилище Lua

- Основание: «ADR Принят… Продолжай»; следующий пункт ROADMAP — OAuth/
  динамические провайдеры. ADR-0065 — проект на согласовании (`D-199`).
- `pkg/ext`: `we.providers.register/remove` (`permissions.providers: true`),
  `we.auth.set/status/delete` (`permissions.auth` allowlist; `oauth`/`api_key`;
  секрет не возвращается), валидация прав в манифесте.
- `internal/cmd`: владелец провайдера (`providerOwners`), конфликт с
  настроенными, `modelList`/`modelComplete` применяют динамических
  провайдеров к копии конфигурации; `auth` через
  `SaveAuthEntry/GetAuthStatus/DeleteAPIKey` (`auth.yaml` 0600).
- Документация: ADR-0065/README, `SPEC-D` `REQ-EXT-068`, `SPEC-Q`
  `AC-EXT-20`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-199`, `STATE`.
- Проверки: `TestLuaProvidersAndAuth`, `TestDynamicProviderAndAuthHost` PASS.
- Остаток: интерактивный OAuth/device-flow, refresh и обнаружение моделей.
  Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-ws-subprotocol-approve> — ADR-0064 утверждён (D-198), документ расширен

- Автор утвердил ADR-0064 и отметил, что документ слишком маленький для ADR.
- ADR-0064 переписан в полном формате: контекст, требования, таблица
  альтернатив, контракт опций/ошибок, безопасность и ресурсы
  (decompression bomb, лимит по распакованному размеру), совместимость,
  реализация, матрица тестов, риски.
- Обновлены ADR README, `ROADMAP`, `STATE`, `D-198`. Push не выполнялся
  (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-ws-subprotocol-compression> — проект ADR-0064: subprotocols и сжатие WebSocket Lua

- Основание: «ADR-0063 принят. Реализуй»; закрытие отложенного из ADR-0063.
  ADR-0064 — проект на согласовании (`D-197`).
- `pkg/ext/lua_http.go`: `ws_subprotocols` (≤16 токенов) и
  `ws_compression` (`off`/`context`/`no-context`) в `we.http.serve`,
  передача в `websocket.AcceptOptions`, валидация до `listen`.
- `internal/cmd/ext_host.go`: `compression` в `ws.connect` → `DialOptions`.
- `conn:subprotocol()` возвращает выбранный протокол (клиент и сервер).
- Документация: ADR-0064/README, `SPEC-D` `REQ-EXT-067`, `SPEC-Q`
  `AC-EXT-19`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-197`, `STATE`.
- Проверки: `TestLuaWebSocketServer` (chat + сжатое эхо 110 КБ),
  `TestLuaHTTPServeWSSubprotocolOptions`, `TestHostWSDialAndNetAsk`,
  `TestHostWSDialTLSAndLimits` PASS.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-websocket-approve> — ADR-0063 утверждён (D-196)

- Автор утвердил ADR-0063 («ADR-0063 принят. Реализуй»): WebSocket Lua,
  `request_id`/`route`, поля журнала и очередь 256 приняты (`D-196`).
- Обновлены ADR-0063/README, `ROADMAP`, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-websocket> — проект ADR-0063: WebSocket Lua, request_id и очередь журналов

- Основание: «ADR принят. Продолжай»; наработки `cnet/conn/link/scheme/ws`.
  ADR-0063 — проект на согласовании (`D-195`).
- `go.mod`: `github.com/coder/websocket` v1.8.15 (ISC, pure Go; тот же
  транспорт, что в cnet ws; адаптированы Dial/Accept, read limit, TLS/закрытие).
- Клиент `we.ws.connect` (`pkg/ext/lua_ws.go`): `permissions.net`/`net-ask`,
  `headers`/`subprotocols`/`timeout_ms`/`max_bytes`/`tls`; `send`/`receive`/
  `close`/`subprotocol`; прокси/offline; закрытие при `Shutdown`/`Close`/`Reload`.
- Сервер: `we.http.serve` `ws`-маршруты (`/path` → `fn(event, conn, payload)`:
  `open`/`message`/`close`), Bearer, TLS, лимит 1 МиБ, 405/404, закрытие при
  остановке; `receive` на сервере недоступна.
- `request_id` (`req-<hex>`, `X-Request-ID`) и `route` в `req.*`, `ctx.*`,
  `we.logger.*`; внутренние `_we_*` перезаписываются рантаймом и не
  подделываются; хост пишет их верхнеуровневыми полями.
- `extLogSink`: ограниченная очередь 256 без Lua-объектов, non-blocking
  переполнение в `dropped`, worker, докачка до 2 с при cleanup.
- Документация: ADR-0063/README, `pkg/EXTERNAL.md`, `SPEC-D` `REQ-EXT-066`,
  `SPEC-Q` `AC-EXT-18`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, план
  0101, `D-195`, `STATE`.
- Проверки: `TestLuaWebSocketServer`, `TestLuaWebSocketClient`,
  `TestHostWSDialAndNetAsk`, `TestHostWSDialTLSAndLimits`,
  `TestExtensionLogSinkQueueDeliversRequestFields`, `TestLuaHTTPServe` PASS.
- Остаток: WebSocket-сжатие, серверные subprotocols, постоянный allowlist.
  Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-http-client-approve> — ADR-0062 утверждён (D-194)

- Автор утвердил ADR-0062 («ADR принят. Продолжай»): опции HTTP(S)-клиента
  Lua (`D-193`) приняты (`D-194`).
- Обновлены ADR-0062/README, `ROADMAP`, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-http-client> — проект ADR-0062: HTTP(S)-клиент Lua

- Основание: «ADR согласован. Приступай»; следующий шаг ROADMAP.
  ADR-0062 — проект на согласовании (`D-193`).
- `internal/cmd/ext_host.go`: `net_request` опции `timeout_ms` (меньший из
  запрошенного и таймаута вызова), `max_bytes` (1..1 МиБ, `truncated`),
  `encoding=text|base64`, `body_base64` (взаимоисключимо с `body`),
  `follow_redirects` (false → 3xx без перехода); валидация до запроса.
- Документация: ADR-0062/README, `SPEC-D` `REQ-EXT-065`, `SPEC-Q`
  `AC-EXT-17`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-193`, `STATE`.
- Проверки: `TestNetRequestClientOptions` PASS (`-race`).
- Остаток: WebSocket и `request_id`/очередь журналов сервера. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-http-approve> — ADR-0061 утверждён (D-192)

- Автор утвердил ADR-0061 («ADR согласован. Приступай»): HTTP(S)-сервер Lua
  (`D-191`) принят (`D-192`).
- Обновлены ADR-0061/README, `ROADMAP`, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-http-server> — проект ADR-0061: HTTP(S)-сервер Lua

- Основание: «Продолжай работу по ROADMAP»; пункт HTTP(S)/WebSocket.
  ADR-0061 — проект на согласовании (`D-191`).
- `pkg/ext/lua_http.go`: `we.http.serve` (`permissions.listen`: true — только
  loopback, список `host:port` — точные адреса), маршруты `METHOD /path`
  (404/405), Bearer-токен constant-time, TLS 1.2+ из PEM, лимиты 1 МиБ тела,
  64 КиБ заголовков, таймауты 5/10/10/30 с, `url()`/`port()`/`stop()`.
- Остановка серверов при `Shutdown`/`Close`/`Reload` до взятия блокировки VM.
- `ext.go`: валидация `permissions.listen` в `we ext lint`.
- Документация: ADR-0061/README, `SPEC-D` `REQ-EXT-064`, `SPEC-Q`
  `AC-EXT-16`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-191`, `STATE`.
- Проверки: `TestLuaHTTPServe`, `TestLuaHTTPServePermissions`,
  `TestLuaHTTPServeShutdownAndTLS`, `TestValidateListenPermission` PASS.
- Остаток: WebSocket и развитие HTTP-клиента. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua-conformance> — conformance-набор Lua API (D-188)

- Основание: «ADR-0060 согласован, продолжай»; пункт ROADMAP «Проверки».
- `extensions/conformance`: manifest с явными правами (fs, net+net-ask,
  secrets, model, storage, session-state, settings-write, log, db, exec),
  `main.lua` (probe всех возможностей), `doc.lua`, `main_test.lua`,
  сгенерированные README.
- `internal/cmd/ext_lua_conformance_test.go`: `TestLuaAPIConformance`
  устанавливает фикстуру как `~/.we/ext/conformance`, вызывает инструмент и
  сверяет ctx, storage/namespace, session.state, fs, settings, db, ui,
  logger (маскирование токена), secrets, config, net, exec, model, события.
- Документация: `SPEC-D` `REQ-EXT-063`, `SPEC-Q` `AC-EXT-15`,
  `TRACE-MAP`/`TRACE`, `ROADMAP`, PLAN-0101, `D-188`, `STATE`.
- Проверки: `TestLuaAPIConformance` PASS; `make lua-check` PASS.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua59-approve> — ADR-0060 (API модели Lua) утверждён (D-186)

- Автор утвердил ADR-0060 («ADR-0060 согласован, продолжай»):
  `we.model.list/current/select` приняты (`D-186`; решение `D-184`;
  `D-185` занят утверждением ADR-0059).
- Обновлены ADR-0060/README, `ROADMAP`, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua59-model-api> — проект ADR-0060: API модели Lua

- Основание: «ADR согласован»; следующий пункт ROADMAP — модель и
  провайдеры. ADR-0060 — проект на согласовании (`D-184`).
- `pkg/ext`: `we.model.list/current/select` с `permissions.model: true`;
  метаданные без секретов; пустой/неизвестный ref — ошибка Lua.
- `internal/cmd`: `LuaCapabilities.ModelList/ModelCurrent/ModelSelect`,
  `extHost.modelList/modelCurrent/modelSelect`; CLI без моста — select
  недоступен, list/current работают.
- `internal/tui`: мост `tui.ModelState` (`Options.ExtensionModelState`);
  `ModelSelect` проверяет ref, обновляет `modelRef`/`Session.Header.Model` и
  отправляет `model_select` (`source: extension`).
- Документация: ADR-0060/README, `SPEC-D` `REQ-EXT-061`, `SPEC-Q`
  `AC-EXT-13`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-184`, `STATE`.
- Проверки: `TestLuaModelAPI`, `TestExtensionModelAPIHost`,
  `TestSessionModelStateBridge` PASS. Остаток: OAuth/динамические
  провайдеры. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua58-approve> — ADR-0058 утверждён (D-182)

- Автор утвердил ADR-0058 («ADR согласован»): `permissions.net-ask` и
  динамический allowlist процесса приняты (`D-182`).
- Обновлены ADR-0058/README, `ROADMAP`, PLAN-0101, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua58-net-ask> — проект ADR-0058: подтверждение и динамический allowlist сети Lua

- Основание: «ADR-0057 согласован»; следующий пункт ROADMAP — сеть Lua.
  ADR-0058 — проект на согласовании (`D-181`).
- `pkg/ext`: `permissions.net-ask` (boolean), `LuaCapabilities.NetRequestUnlisted`;
  статический `permissions.net` проверяется первым, неизвестный хост идёт на
  подтверждение; без `net-ask` — прежний отказ.
- `internal/cmd`: `extHost.netRequestAsk` спрашивает UI
  (`Allow extension "<name>" to access <scheme>://<host>?`), запоминает
  согласие в памяти процесса для расширения+хоста; без UI/при отказе — отказ;
  подтверждённый запрос проходит offline/proxy/redaction/лимиты/редиректы.
- Документация: ADR-0058/README, `SPEC-D` `REQ-EXT-060`, `SPEC-Q` `AC-EXT-12`,
  `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101, `D-181`, `STATE`.
- Проверки: `TestLuaNetAskPermission`, `TestExtensionNetAskConfirmation` PASS.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua57-approve> — ADR-0057 утверждён (D-180)

- Автор утвердил ADR-0057 («ADR-0057 согласован»): событие `usage` и
  `we.ui.clearWidget` приняты; `D-180`.
- Обновлены ADR-0057/README, `ROADMAP`, PLAN-0101, `STATE`, `DECISIONS`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua57-usage-widgets> — проект ADR-0057: событие usage и очистка виджетов Lua

- Основание: «ADR-0506 принят. Продолжай»; следующий пункт ROADMAP — сеть и
  наблюдаемость. ADR-0057 — проект на согласовании (`D-179`).
- `internal/core`: `emitUsageExtension` отправляет событие `usage`
  (`session_id`, `model`, накопительный `usage`: токены, стоимость, энергия,
  байты, длительность) после каждого ответа провайдера с `EventUsage`.
- `pkg/ext`: `we.ui.clearWidget(position?)` очищает виджет `above`/`below`
  через `UI.SetWidget(position, "")`.
- Документация: ADR-0057/README, `SPEC-D` §5.6/`REQ-EXT-059`, `SPEC-Q`
  `AC-EXT-11`, `TRACE-MAP`/`TRACE`, manual RU/EN, `ROADMAP`, PLAN-0101,
  `D-179`, `STATE`.
- Проверки: `TestUsageExtensionEvent` (`internal/core`),
  `TestLuaUIClearWidget` (`pkg/ext`) PASS. Остаток: динамический allowlist
  сети. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua56-approve> — ADR-0056 утверждён (D-175)

- Автор утвердил ADR-0056 («ADR-0506 принят. Продолжай»; номер ADR — 0056):
  branch-aware `we.session.state`, `index`/tombstone и `ForkPrefix` приняты.
- Уточнена нумерация: утверждение ADR-0054 — `D-174` (`D-172` занят
  параллельной правкой локального показа).
- Обновлены ADR-0056/README, `ROADMAP`, PLAN-0101, `STATE`, `D-175`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua56-session-state> — ADR-0054 утверждён (D-174); branch-aware состояние сессии (ADR-0056, D-173)

- Автор утвердил ADR-0054; зафиксировано `D-174` (номер `D-172` занят
  параллельной правкой локального показа).
- `internal/session`: `CustomEntry.Index`/`Deleted`, `SetCustomState`,
  `CustomState`, `DeleteCustomState`, `CustomStateKeys`, `CopyCustomBranch`;
  `ForkPrefix(keep)` отфильтровывает записи с `index > keep`.
- `pkg/ext`: `we.session.state.get/set/delete/list` с
  `permissions.session-state: true`, лимиты ключа 128 байт и значения 64 КиБ.
- `internal/cmd`: `SessionState*` в `LuaCapabilities`/`extHost`; CLI run
  пишет в активную сессию, TUI — через мост `tui.SessionState` (Options +
  методы сессии с сохранением файла).
- Документация: ADR-0054 (ПРИНЯТО), ADR-0056, `SPEC-B`/`SPEC-D`
  (`REQ-EXT-058`)/`SPEC-Q` (`AC-EXT-10`), `TRACE`, manual RU/EN, ROADMAP,
  PLAN-0101, `D-173`/`D-174`, `STATE`.
- Проверки: `TestCustomStateAndBranch`, `TestLuaSessionState`,
  `TestExtensionSessionStateHost`, `TestSessionExtensionStateBridge` PASS.
- Остаток: полное дерево записей pi с `parentId` не вводится; статус
  ADR-0056 — проект на согласовании. Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua54-context-storage> — проект ADR-0054: контекст вызова и хранилище Lua

- Основание: «ADR утвержда. Продолжай работать»; следующий пункт ROADMAP —
  контекст/состояние Lua. ADR-0054 — проект на согласовании (`D-170`).
- `pkg/ext`: `LuaCapabilities.Context/StorageDelete/StorageList`; `ctx.session_id`
  и `ctx.workdir` обновляются перед tool/command/flag/renderer/event/filter/
  request_append; `we.storage.delete(key)`, `we.storage.list(prefix?)`,
  `we.storage.namespace(name)` с `get/set/delete/list`.
- `internal/cmd`: `extHost.Context`, `storageDelete` (откат при ошибке
  сохранения), `storageList`; существующий `~/.we/ext-state/<name>.json` (0600).
- Документация: ADR-0054/README, `SPEC-D` `REQ-EXT-057`, `SPEC-Q` `AC-EXT-09`,
  `TRACE-MAP`/`TRACE`, `doc/manual/extensions.{ru,en}.md`, `ROADMAP.md`,
  PLAN-0101, `D-170`, `STATE`.
- Проверки: `TestLuaContextAndStorageExtensions`, `TestExtensionContextAndStorageHost`
  PASS; остальные гейты — после обновления карт. Push не выполнялся (`D-07`).
- Остаток: branch-aware session entries (состояние расширений в ветви сессии).
## 2026-12-23 (AI-ассистент) <lua53-approve> — ADR-0053 утверждён (D-169)

- Автор утвердил ADR-0053 («ADR утвержда. Продолжай работать»): общий предел
  `~/.we/logs` 100 МБ, лимит 100 записей/с (запас 200) и политика потерь
  приняты; до сервера остаются `request_id` и очередь.
- Обновлены `ADR-0053` (ПРИНЯТО), `adr/README.md`, `ROADMAP.md`, PLAN-0101,
  `STATE`, `D-169`.
- Push не выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <lua53-logging> — проект ADR-0053: журналы Lua через логгер хоста

- Основание: указание Автора «Продолжай» после уточнения маршрутизации
  журналов; ADR-0053 остаётся на согласовании (`D-168`).
- `internal/log`: `logger.yaml|json` (`core`, `rotation`,
  `extensions.defaults`/`overrides`), строгий разбор и проверка; `Multi`
  для нескольких приёмников; без файла сохранены `stderr`/`WE_LOG_FILE`.
- `internal/log/rotating.go`: ленивый писатель, 0700/0600, отказ от
  симлинков, ротация по размеру/возрасту/числу, межпроцессная блокировка
  `flock` и `LockFileEx`, общий предел `~/.we/logs` 100 МБ
  (`rotation.max-total-mb`, глобальный).
- `pkg/ext`: `Manifest.Logger` (подсказки `info`/`warn`/`error`, `logfmt`/`json`),
  `permissions.log`, `we.logger.flood/trace/debug/info/warn/error(message, fields?)`
  с лимитами; `we.log`/`log`/`print` не изменены.
- `internal/cmd`: `extLogSink` для установленного расширения (однозначное
  имя, путь `~/.we/ext/<name>`, без симлинков), файл
  `<agentDir>/logs/ext/<name>.log` лениво, доверенные поля, `ext.`-префикс,
  удаление чувствительных имён, маскирование redaction, очистка управляющих
  символов, лимит 100 записей/с (запас 200); сбой записи не прерывает Lua.
- Документация: `SPEC-B`, `SPEC-D` `REQ-056`, `SPEC-Q` `AC-EXT-08`,
  `TRACE-MAP`/`TRACE`, `doc/manual/extensions.{ru,en}.md`, `ROADMAP.md`,
  PLAN-0101, ADR-0053/README, `D-168`, `STATE`.
- Проверки: `go test -race ./internal/log ./pkg/ext` PASS;
  `go test ./internal/cmd -run 'ExtensionLog|ConfiguredLogger|Ext|Log'` PASS;
  `make trace trace-check docs-i18n-check` PASS; `GOOS=windows go build
  ./internal/log ./internal/cmd` PASS. Остаток: `request_id`, очередь для
  сервера и подтверждение общего предела/политики потерь Автором. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <td020> — TD-020 ЗАКРЫТ: копирование промпта субагента и закрытая история вкладок (`D-167`)

- Основание — указание Автора «Давай закрывать тех.долг» (очередь FIFO
  `doc/ai/debt/TECH-DEBT.md`, первый пункт `TD-020`); решение Автора по
  объёму — вариант C' (только TUI; исследование
  `doc/ai/research/0025.subagent-observation-compare.md` §4), записано
  `D-167`.
- Достроено из незакоммиченной работы предыдущей сессии (правки в
  `internal/tui`/`internal/config` в индексе включались как есть, `D-08`):
  - `app.subagent.copyPrompt` (умолч. `Alt+C`, переназначаемо, описание
    `copy subagent prompt (alt+c)`): копирует маскированный
    `SubagentInfo.Prompt` задания субагента цепочкой clipboard, что и
    `app.message.copy` (системная утилита/OSC 52); цель — открытая вкладка
    наблюдения или выбранный элемент пикера «Субагенты» (включая закрытую
    историю); сообщения `copied subagent prompt`
    (`copied subagent prompt (OSC 52)`), `copy: no subagent selected`,
    `copy: subagent prompt is empty`, `copy: clipboard copy is available in
    TUI raw mode; use /export in line mode`, `copy: <причина>`; в пикере —
    уведомление панели (`pickerNotice`); `editor.go`: `s.keyAction(key)`
    вынесено из `handleKeyName`;
  - закрытая история вкладок в памяти TUI хода: `closed`/`closedSeq`,
    `activeSubagentIDs`/`activeSubagentCount`/`hasSubagentTabs`,
    `subagentDisplayStatus` (`closed`, `muted`), `closeSubagentTab` помечает
    запись (не удаляет), `removeSubagentIDs`/`dropClosedSubagent`,
    `trimClosedSubagentHistory` (≤32 записей, старые вытесняются),
    `closeActiveSubagentTab` на открытой закрытой записи удаляет её из
    истории; бейдж `sub:`/нумерация вкладок/полоса — по активным вкладкам,
    `resetSubagents` сбрасывает `subClosedSeq`;
  - `internal/config/keybindings.go`: новое действие
    `app.subagent.copyPrompt` (умолч. `alt+c`) — строка
    `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` (279 строк, гейт PASS).
- Нормы и документация: `REQ-TUI-036` обновлён и новый `REQ-TUI-043`
  (`doc/SPEC/SPEC.md`); `SPEC-T` §2.1.9 а/б/в/е/з и список клавиш
  субагентов; `AC-TUI-04` (`SPEC-Q`); `TRACE-MAP.tsv`/`TRACE.tsv`
  (`make trace` — 281 строка); руководства RU/EN (`doc/manual/manual.ru.md`
  / `manual.en.md`: раздел субагентов, пикер, таблица клавиш); `D-167`
  (`DECISIONS.md`); протокол `doc/ai/qa/0069.subagent-copy-closed-history.md`;
  `doc/ai/qa/TUI-CHECKS.tsv` (`UI-090` новая, `UI-058` уточнена).
- Тесты: unit `TestSubagentCopyPromptAction`, `TestSubagentClosedTabHistory`,
  `TestSubagentClosedHistoryCap`, `TestSubagentCloseFinishedTabs`,
  `TestSubagentObservationTabKeyHintAndMouseClose`,
  `TestSubagentKeybindingDefaults` — PASS (`go test ./internal/tui
  ./internal/config -count=1`); tmux `UI-090` новая (Alt+C в наблюдении
  пишет `first task` в clipboard; после Alt+W закрытая s1 исчезает из
  полосы и бейджа `sub:1/1`, пикер `subagents> 1/2` показывает
  `s1 helper  closed`, Enter открывает read-only с `status:closed` и
  сохранённым `SUB1-DONE`, Alt+W удаляет запись из истории) и обновлённая
  `UI-058` (пикер с закрытой историей, выбор s2 цифрой `2` + Enter;
  running-вкладка не закрывается) — `python3 scripts/tui-tmux-test.py
  --bin bin/we --out build/tui-tmux` — 79/79 PASS; попутно
  `UI-075` (порядок `/redaction` completion) исправлен параллельной
  сессией (`3428295`).
- Техдолг: `TD-020` → ЗАКРЫТ 2026-12-23 с доказательством; сводка
  перегенерирована (`debt_check.py --update`): активно 4 (было 5), очередь
  `TD-024, TD-026, TD-013, TD-021`; `debt-check` по-прежнему с красным
  флагом `DB-04` (`TD-024` заблокирован; 4 > 3).
- Попутно закоммичен остаток `D-156` (решение и доки были в дереве ранее,
  код — в индексе): `56b4a53` — `make install` кладёт
  `we-mcp-firefox`/`we-mcp-chromium` в `share/we/mcp` (`MCPDIR`),
  `pkg/mcp.ResolveCommand` ищет имя команды в `PATH` → `~/.we/mcp` →
  `share/we/mcp`; README `pkg/mcp`, README расширений firefox/chromium,
  руководства extensions RU/EN.
- Остаток: вне объёма `TD-020` (`D-167`) — «редактирование»/follow-up
  промпта субагенту (противоречит read-only, `REQ-TUI-032`, ADR-0026
  §3.3) и отмена running-субагента (нужен контракт `core`: реестр
  `id → cancel`, статус `aborted`, события/аудит, UI с подтверждением —
  отдельный ADR/план); персистентная история между сессиями — отдельный
  ADR/план (`0025` §4.3). Не долг.
- Push выполнен после закрытия пункта (`commit && push`, договорённость
  STATE 2026-12-22; `D-07`).

## 2026-12-23 (AI-ассистент) <terminal-panic-restore> — BUG-0093: паника в фоновой горутине; гейты glossary/FEATURES.pdf

- BUG-0093 (остаток 0091/0092): `internal/core/panic_hook.go` —
  `SetPanicHook`/`GuardPanic` (recover → хук последнего рубежа → сообщение
  и стек паники → выход 2); `runRawMode` регистрирует `s.panicRestore`
  (общий `writeTerminalTeardown` + восстановление termios) и снимает хук;
  `defer guardPanic()` в фоновых горутинах TUI (исполнитель запроса,
  `at_search`, `clipboard`, wayland/x11 owner) и `defer GuardPanic()` в
  рабочей горутине параллельных инструментов `core/agent.go`.
- Тесты: `internal/core/panic_hook_test.go` (subprocess: хук выполнен,
  exit 2, `panic:` и стек; без хука — то же), `internal/tui/panic_restore_test.go`
  (наборы сброса режимов fullscreen/regular). Прогон: `go test
  ./internal/core ./internal/tui ./internal/cliui -count=1` — ok, `go vet`
  — ok; `python3 scripts/tui-pty-test.py --bin bin/we` — ok.
- Гейты: `doc/manual/manual.{en,ru}.md` — «binary»/«бинарник» →
  «executable file»/«исполняемый файл» (`make glossary-check` PASS);
  `FEATURES.pdf` пересобран (`make features-pdf`, `scaffold-check` ok);
  `make readme` — обновлены `internal/core/README.{md,txt}` (новые
  `GuardPanic`, `SetPanicHook`) и номер строки `New` в
  `internal/tui/README.md`; SPEC-T §5.8 уточнён (паника в фоновой
  горутине). Остаются `debt-check` (DB-04: TD-024, активный долг 5 > 3 —
  решения о долге) и `index-check` в общем дереве (чужая незакоммиченная
  работа в индексе).
- BUG-0094 (найдено прогоном `make check` в чистом worktree):
  `/redaction ` completion вытеснял лист `projects.<ws>.policy` за видимые
  5 строк меню после добавления `templates` (регресс `4af9f57`), а
  `UI-075` ждал `(1/6)`. Исправлено: лист перед `templates`/`unset`
  (`internal/tui/config_menu.go`), `UI-075` ждёт `(1/7)`
  (`scripts/tui-tmux-test.py`); `python3 scripts/tui-tmux-test.py --bin
  bin/we` — 78/78 PASS. Гейты в чистом worktree на `7c89fea`: `index-check`,
  `glossary-check`, `scaffold-check`, `blanklines-check` — PASS; падают
  только `TestConfigCoverage*` (лист `keys:app.subagent.copyPrompt`,
  ожидаемый `covspec` 272, приходит с чужой незакоммиченной правкой
  `internal/config/keybindings.go` + `internal/tui/subagent.go`), `debt-check`
  (DB-04) — не от этой правки.

## 2026-12-23 — Lua: ADR-0052 (D-166) и уточнение ADR-0053

- База 319724a. До реализации TestLuaCapture и TestLuaTime не находили API.
  Реализованы capture, ограниченный общий сбор потоков, часы и отменяемая
  пауза; прежний run сохранён. SPEC-D/Q, PLAN-0101, руководства RU/EN.
- go test -race ./pkg/ext -count=1, make lua-check trace-check docs-i18n-check
  blanklines-check arch-check, Windows amd64 без CGO — успешно. make check
  остановлен на устаревшем отпечатке FEATURES.pdf; ссылки проверены.
- ADR-0053: предложены logger.yaml/JSON, отдельный файл на расширение,
  ротация и приоритет настроек пользователя. Реализация после согласования.

## 2026-12-23 (AI-ассистент) <terminal-restore> — BUG-0091/0092: восстановление терминала при выходе TUI

- По сообщению Автора о неработающем `Ctrl+L` в оболочке после выхода из
  TUI (`reset` помогает): проверены termios, alt-screen, bracketed paste,
  мышь, DEC 2026 и клавиатурные протоколы в PTY-эмуляторе терминала.
  Нормальные выходы (`/quit`, `Ctrl+C` дважды, `Ctrl+D`, `SIGTERM`,
  `SIGHUP`) состояние возвращают; воспроизведены два дефекта.
- 0091: при позднем ответе терминала на `CSI ? u` (>80 мс, SSH/медленный
  эмулятор) включается Kitty (`CSI >7u`), а включённый ранее fallback
  `modifyOtherKeys` (`CSI >4;2m`) остаётся: teardown снимал только
  `kittyKeys`. Исправлено: раздельный учёт (`kittyKeys`, `modifyOtherKeys`),
  `enableLateKeyProtocol` снимает fallback, teardown и suspend/resume
  используют `keyProtocolDisable()`/`keyProtocolEnable()`.
- 0092: `notifyTerminate` не ловил `SIGINT`/`SIGQUIT` — процесс умирал с
  raw-терминалом и alt-screen. Исправлено: подписка на все четыре сигнала.
- Тесты: `TestLateKittyReplyDisablesModifyOtherKeys`,
  `TestKeyProtocolDisableCoversEveryEnabledProtocol`; PTY-проверки
  `keyboard_protocol_check` и `signal_restore_check` в
  `scripts/tui-pty-test.py` (до фикса FAIL, после PASS). Прогоны:
  `go test ./internal/tui ./internal/cliui -count=1` (ok),
  `python3 scripts/tui-pty-test.py --bin bin/we` (ok),
  `make scripts-check blanklines-check` (ok); коммиты `347127a`, `7e8e3e9`, `5bf1c8c`.
- Сравнение с pi (`@earendil-works/pi-tui` 1.10.0) в том же эмуляторе:
  в нормальном выходе pi снимает оба протокола (дефект не воспроизведён);
  остаётся паника в рабочей goroutine — общее ограничение Go без recover
  на границах горутин (зафиксировано в 0091/0092 как остаток).

## 2026-12-23 — Lua: проекты ADR-0052 и ADR-0053

- На f503c46: make build, локальный we ext invoke с echo/false — строка
  и исключение соответственно, we.log пишет только в буфер, stderr пуст.
  go test ./pkg/ext ./internal/log -run 'TestLuaRuntimeLifecycle|TestLuaCapabilityAPIs|TestLuaRuntimeTimeoutAndReload|TestNew' -count=1 успешно.
- В PLAN-0101 и ROADMAP журнал поставлен перед сервером. Контракты
  структурированного запуска, времени и логирования ожидают решения Автора.

## 2026-12-23 (AI-ассистент) <redaction-templates-file> — ADR-0051 / D-165: файл шаблонов redaction в каталоге настроек

- `pkg/redact/detect.WriteEmbeddedYAML` — атомарная запись embedded YAML
  (0600, каталог 0700, отказ симлинку/не-обычному файлу).
- `internal/config`: `redaction-templates.yaml` в `agentDir`; при наличии
  заменяет embedded как базовая библиотека, при отсутствии — embedded
  (`go:embed`); `redaction.libraries` поверх; `EffectiveRedactionLibraries`.
- `we redaction templates --write [--force] [--path FILE]` и
  `/redaction templates write [force]`; `we redaction templates` печатает
  embedded; правка только обычным редактором (`INV-CFG-002` не применяется:
  `SPEC-W` W-REQ-14, `SPEC-F` `REQ-SEC-055`, `SPEC-D`).
- Руководство RU/EN: приложение B.5 переписано — как получить файл, как
  удалить/добавить/отключить правило, как проверить, вернуться к embedded,
  меры снижения рисков; ADR-0051, `PLAN-0103` (`WE-0106`), `QA-0066`
  §10; тесты `detect`/`config`/`cmd`.

## 2026-12-23 — Lua: параметры расширений (ADR-0048, D-164)

- На базе c0e4fd7: схема манифеста, we.settings, CLI/TUI ext config,
  ограниченное пользовательское хранилище и миграция beep.volume.
  До правки TestSettingsManifest принимал неверные схемы и TestLuaSettings
  не находил API. После: go test -race ./pkg/ext ./internal/{cmd,tui}
  -run 'Settings|BeepExtension' -count=1 успешно; проверены и заглушки звука.
- make build; python3 scripts/tui-tmux-test.py --bin bin/we --out
  build/settings48-verified — 78/78 (UI-089: Tab, запись, сброс без Lua).
  Успешны lua-check, commands-check, command-map-check, man-check, trace-check,
  docs-i18n-check, blanklines-check, arch-check и Windows amd64 cross-build.
- make check остановлен на отпечатке FEATURES.pdf, readme-check — internal/config.
  TestConfigCoverageCLIFileLeaves и TestConfigCoverageTUICompletionChain:
  270 вместо 271, воспроизведено также без правки на c0e4fd7.

## 2026-12-22 [Вт] (AI-ассистент) <roadmap-order> — ROADMAP: хронологический порядок (`D-163`)

- По указанию Автора `ROADMAP.md` перестроен в хронологический порядок:
  сначала вехи по датам (2026-12-19 → 2026-12-22), затем планы
  `NOW` → `NEXT` → `LATER`; правило «новый закрытый пункт вносится в раздел
  своей даты» записано в преамбуле файла.
- Спецификация: `REQ-DOC-033` (`doc/SPEC/SPEC.md`) дополнен требованием
  хронологического порядка; `SPEC-N` — описание файла; `AC-DOC-06`
  (`SPEC-Q`) — формулировка; решение `D-163` (`doc/ai/quality/DECISIONS.md`).
- Проверки: `make glossary-check` PASS, ссылки — 0 битых; `FEATURES.pdf is
  stale` — остаток HEAD (`7c972ee`), не от этой правки; `make index-check`
  требует перегенерации `doc/ai/index/DOCS.txt` (карты под блокировкой
  `lua48`).

## 2026-12-22 [Вт] (AI-ассистент) <roadmap-history> — ROADMAP: история развития крупными вехами

- По указанию Автора раздел «История развития» в `ROADMAP.md` переписан в
  «крупную клетку»: четыре вехи по датам (2026-12-19, 12-20, 12-21, 12-22),
  только то, что отличает `we` (один статический исполняемый файл; расширения
  Go/Lua/Python с единой моделью прав и песочницами; `.we-pack`; матрица и
  гейт паритета с pi; self-hosting; `we idx`; `pkg/redact` с
  формат-сохраняющими surrogate-подстановками; Lua API этап 1; Mermaid/LaTeX/
  inline-изображения; наблюдаемые субагенты).
- Детали вех остаются в `AGENT-LOG.md`, `doc/ai/STATE.md` и `DECISIONS.md`
  (ссылки в преамбуле раздела); план Now/Next/Later не менялся.
- Проверки: `make glossary-check` PASS (замена «бинарник» → «исполняемый
  файл»); `links` в `scaffold-check` — 0 битых; `FEATURES.pdf is stale` —
  остаток HEAD (`7c972ee`), не от этой правки; `make index-check` требует
  перегенерации `doc/ai/index/DOCS.txt` (число строк `ROADMAP.md` 126→129) —
  карты под блокировкой `lua48`.

## 2026-12-22 [Вт] (AI-ассистент) <redaction-surrogate-guard> — ADR-0049 / D-162: guard «изобретённых» surrogate-значений

- Решение Автора «Давай сделаем как рекомендуешь ты»: выбран узкий guard
  (вариант C) + усиленный контракт промпта; варианты B/E отклонены.
- `pkg/redact`: `Options.SurrogateGuard` (`off|warn|reject`, default
  `warn`), `Engine.SurrogateGuard()`, `Engine.UnresolvedSurrogates`
  (пути `redacted-<n>-<hex>`, email/домены `.invalid` вне vault,
  vault-aware/allowlist, документационные IP не проверяются),
  `FormatSurrogateFindings`.
- `internal/core`: `surrogate_guard.go` — guard только для
  `write`/`edit`/`bash`; `warn` добавляет предупреждение в tool result и
  исполняет; `reject` fail-closed; placeholder-`Unresolved` без изменений.
- `internal/config`: `redaction.surrogate-guard` (валидация, дерево,
  `we redaction status`/JSON, TUI-статус, `SPEC-W` W-BIND,
  `CONFIG-INVARIANT-AUDIT.tsv` 279 строк, `covspec.LeafCount=272`).
- Документы: ADR-0049, `D-162`, `PLAN-0098` вопрос 4.4, `QA-0066`
  §9, `SPEC-F/D/W`, руководство RU/EN, FAQ/FEATURES; тесты
  `pkg/redact`/`internal/core`/`internal/config`; `go test` relevant
  PASS, `config-coverage-check` PASS.

## 2026-12-22 [Вт] (AI-ассистент) <redaction-addresses> — расширение встроенной библиотеки: международные и региональные адреса

- В `pkg/redact/detect/embedded.yaml` добавлены `address-uk` (почтовый
  индекс UK), `address-eu` (европейский формат с индексом и городом) и
  `address-ru-region` (регион/область + город + улица + дом); встроенная
  библиотека — 56 шаблонов. Тесты
  `Test_EmbeddedRussianAndInternationalKinds`,
  `Test_InternationalAddressSurrogates`; обновлены счётчики в ADR-0045,
  `PLAN-0098`, QA-0066` §8 и руководстве RU/EN.

## 2026-12-22 [Вт] (AI-ассистент) <redaction-hardening> — BUG-0089: упрочнение суррогатных подстановок

- Стресс-проверка выявила и исправила: `validCAPostcode` (цифры 1/3/5,
  канадский `K1A 0B1` теперь распознаётся), зацикливание `tokenFor` на
  пользовательском правиле `keep` (лимит `maxTokenAttempts=64` +
  аварийный placeholder-fallback), суррогат, содержащий исходное значение
  (`Compiled.Apply` и `Engine.tokenFor` отклоняют `out`, содержащий
  `value` при длине ≥2 — IPv6 `2001:db8::1` больше не «просвечивает»).
- Регрессы `Test_EmbeddedCanadianPostcode`,
  `Test_KeepRuleFallsBackToPlaceholder`,
  `Test_SurrogateDoesNotContainSourceValue`; фаззинг
  `pkg/redact/FuzzMaskRoundTrip` и `pkg/redact/detect/FuzzLoadLibrary`;
  `doc/ai/bugs/0089.redaction-surrogate-edge-defects.md`, `QA-0066`
  §8; `go test ./pkg/redact/... -count=10`/`-race` PASS, стресс 0 ошибок.

## 2026-12-22 — Lua: проект ADR-0048, PLAN-0101

- На 1f3880c после make build: we ext lint на фикстуре с default 11 и
  maximum 10 принял манифест; ext invoke показал отсутствие we.settings;
  we ext config settings-probe volume — неизвестная подкоманда, код 2.
- Предложены изоляция от настроек хоста, единый сервис CLI/TUI и Lua,
  проверка без исполнения кода и миграция громкости beep. До решения
  Автора контракт и данные не меняются.

## 2026-12-22 [Вт] (AI-ассистент) <redaction-s3> — redaction S3: миграция, приёмка, закрытие PLAN-0098

- Миграционные заметки в руководстве RU/EN (раздел маскирования и
  приложение B): старые placeholder-сессии при возобновлении сохраняют
  токены в истории; неизвестные (vault в памяти) дают явную ошибку
  инструмента `unresolved redaction placeholder` без угадывания; аварийный
  откат — `redaction.style: placeholder`, `redaction.policy: send`,
  `Enabled:false`.
- Регресс миграции: `pkg/redact/unresolved_test.go`
  (`Test_UnresolvedFindsLegacyPlaceholdersInResumedHistory`).
- `we redaction preview --json` теперь возвращает `style`; `AC-SEC-03`
  обновлён в `TRACE-MAP.tsv`/`TRACE.tsv`; `CONFIG-INVARIANT-AUDIT.tsv` —
  строка `redaction.yaml (операции)` с `templates`; `FAQ.md`/`FEATURES.md`
  отражают default `surrogate` и `we redaction templates`; `PLAN-0098`
  переведён в ВЫПОЛНЕНО (S0–S3; открытый остаток — вопрос 4.4),
  `plans/README.md`, `STATE`.
- Проверки: `go test ./...` PASS; `make tui-tmux-check` 75/75; `make
  arch-check`/`docs-i18n-check`/`code-docrefs`/`glossary-check`/
  `scaffold-check`/`config-coverage-check` PASS; `make -k check` — только
  `debt-check` (DB-04: TD-024/долг 5>3) и незавершённые правки
  параллельной сессии; `tui-pty-check` `/help` — отдельный TUI-дефект
  (не redaction, воспроизведён и описан в QA-0066` §7).

## 2026-12-22 — Lua: дополнения к запросу (ADR-0047, D-161)

- `permissions.request-append`, глобальная `request_append`, только текст на
  трёх этапах. Контекст не сохраняется, повтор использует готовый текст.
  SPEC-D/Q, TRACE, PLAN-0101, ROADMAP, руководства RU/EN.
- До: TestLuaRequestAppendFrontends — нет дополнений во всех четырёх случаях.
  После: `go test ./internal/{core,cmd,tui} ./pkg/ext -count=1` и профильный
  `-race -run RequestAppend` успешны. База bf3f5ad, `make build` и
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/append47-tmux` —
  77/77. `make readme-check trace-check blanklines-check docs-i18n-check` —
  успешно. `make check` в отдельном дереве остановился на glossary-check:
  три замечания в SPEC-I:29 и SPEC-T:1337,1344, вне этой правки.

## 2026-12-22 — Lua: таймауты и дорожная карта (D-160, 69ccab2)

- SQLite, HTTP(S), webhook, WebSocket — обязательный этап 1, не реализация.
  ADR-0047 (дополнения к запросу и компакции) предложен Автору.
- До: TestLuaManifestTimeout и TestLuaNetworkInheritsCancellation падали.
  После: go test -race ./pkg/ext -count=1, make lua-check, trace-check,
  docs-i18n-check, blanklines-check успешны. CLI: we ext invoke вернул 1000
  для одной секунды, we ext lint отклонил ноль (код 1).
- make check: в общем дереве устарел FEATURES.pdf, в изолированной проверке
  на базе d7402d5 — три замечания glossary-check в SPEC-I/T. Гейты не менялись.

## 2026-12-22 — BUG-0084: перенос строк и таблиц

- Вне очереди по решению Автора. Требования eb23265, общий перенос
  3572154, таблицы и CLI d7402d5. Проверки и границы —
  [BUG-0084](doc/ai/bugs/0084.markdown-table-width.md).
- В чистой копии все Go-тесты без ошибок, tmux UI-088: 18 слов при
  80→160→80. Общий гейт остановлен на терминологии SPEC-I/T.

## 2026-12-22 — Lua: решение перед вызовом инструмента (ADR-0046, D-159)

- Автор разрешил работу по PLAN-0101 при DB-04; техдолг ведётся отдельно.
  Фильтры манифеста только сужают права, не заменяют уведомления и не
  записывают разрешений. Субагенты наследуют фильтры. Аудит — с дайджестом ID.
- До изменения TestRunLuaToolFilter создавал note.txt при block/ask в CLI.
  После: go test -count=1 ./internal/{core,cmd,tui,audit} ./pkg/ext и
  go test -race -count=1 ./internal/{core,cmd,tui} ./pkg/ext -run ToolFilter
  успешны. После make build: scripts/tui-tmux-test.py --bin bin/we --out
  build/lua46-tmux-versioned — 76/76, включая UI-087 (первая сборка без
  версии не прошла UI-001/019). База 6a37cc0, рабочие правки.
- make check: DB-04. Отдельно под -race TestRun_ParallelSubagents превышает
  210 мс и на базе 6a37cc0 (279 мс). В общем дереве make readme-check
  находит build/debt/td014. Следующее решение — правки контекста, не этот ADR.

## 2026-12-22 — TD-014: `/web on|off` в `Working` применяется к текущему `Run` (`D-158`, вариант A)

- Решение Автора: вариант A — переключение встроенных веб-инструментов в
  TUI применяется немедленно к уже запущенному `Run` (записано `D-158`;
  `D-157` занят параллельной сессией Lua API).
- Механика: `internal/tools/web.go` — потокобезопасный `WebToolsSwitch`
  (`atomic.Bool`) и контекстные `WithWebToolsSwitch`/`WebToolsSwitchFrom`,
  `WebToolsEnabled(ctx)` отдаёт приоритет переключателю перед статическим
  `WithWebTools`; `internal/tools/interface.go`/`registry.go` —
  `AvailabilityFunc`, `Registry.SetAvailability`, `Registry.DisabledReason`;
  `Names`/`SortedNames`/`Get`/`ExecuteWithPolicy` учитывают фильтр на
  каждом вызове, поэтому `toolDefinitions` (вызывается на каждом шаге
  ядра) отдаёт модели актуальный набор; `internal/tui` — `webSwitch`
  сессии (`setWebTools`, создаётся в `Run()` выключенным, обновляется в
  `/web on|off`, `/new`, resume/fork/switch), `webContext` кладёт его в
  контекст исполнителя, в `Working` ответ `/web` печатает применение к
  следующему шагу; `internal/cmd` — `withDynamicWebTools` (клон
  web-регистра с привязкой к переключателю из контекста; CLI-исключения
  `--tools`/`--no-builtin-tools` сохраняют приоритет); `internal/core` —
  `authorizeToolDetailed` получает регистр и отклоняет недоступный
  зарегистрированный инструмент до approval-запроса (`tool disabled:
  web_search (web tools are off; use /web on)`, код `tool_disabled`). CLI
  `we run` без изменений (флаг читается один раз при старте).
- Тесты: `internal/tools/availability_test.go`
  (`TestRegistryAvailabilityFilterFollowsSwitch`,
  `TestRegistryAvailabilityFilterRaceFree`, `TestWebToolsSwitchContext`);
  `internal/core/web_tools_availability_test.go`
  (`TestRun_WebToolsToggleAppliesToNextStep` — шаг 1 без web, после
  переключения шаг 2 с `web_search`/`web_fetch`, после выключения шаг 3
  без них и поздний вызов отклонён fail-closed без approval;
  `TestRun_WebToolsEnabledFromStart`);
  `internal/cmd/web_tools_dynamic_test.go`
  (`TestWithDynamicWebToolsFollowsSwitch`);
  `internal/tui/web_test.go`
  (`TestWebCommandDuringWorkingAppliesToCurrentRun`,
  `TestWebCommandNewSessionResetsSwitch`); tmux `UI-086`
  (`scripts/tui-tmux-test.py`, `MockWebToggleLLM`: медленный первый ответ
  с `read`-tool_use, `/web on` во время `Working`, второй запрос того же
  `Run` содержит `web_search`/`web_fetch` и подтверждение «next model
  step»). ДО (ревизия `8f1c9d5`, worktree `/tmp/we-before`):
  `TestTD014Repro` FAIL («run context still reports web tools disabled
  after /web on during Working»), tmux-драйвер: `request 1 tools` и
  `request 2 tools` без web-инструментов, «next model step» — False;
  ПОСЛЕ: `request 2 tools: [... 'web_fetch', 'web_search', ...]`,
  «next model step» — True.
- Факт: `go test ./internal/tools ./internal/core ./internal/cmd
  ./internal/tui -count=1` PASS; `-race` на новых тестах PASS;
  `make tui-tmux-check` — 75/75 PASS (включая `UI-086`); `make build`
  PASS; `gofmt -l -s` пусто.
- Документы: `DECISIONS.md` (`D-158`), `SPEC.md` (`REQ-TOOL-004`),
  `SPEC-T-tui-pi-parity.md` (строка `/web on|off`),
  `SPEC-V-tui-commands.md`, `SPEC-Q-acceptance.md` (`AC-TOOL-001`),
  `doc/manual/manual.{ru,en}.md`, `TECH-DEBT.md` (`TD-014` — ЗАКРЫТ +
  журнал, сводка `debt_check.py --update`: активный долг 5, `DB-04`
  красный флаг сохраняется), `STATE.md`, `TODO.md`,
  `doc/ai/bugs/0040...md` §9/§12, `.agents/skills/we-tui-testing/SKILL.md`,
  `TUI-CHECKS.tsv` (`UI-086`), README пакетов (`make readme`), индекс
  (`make index`). `doc/SPEC/SPEC-R-tools.md` требования `REQ-TOOL-004` не
  содержит (это dev-регламент инструментов репозитория) — требование
  обновлено в `SPEC.md`.
- Замечено вне объёма: параллельные сессии в общем дереве
  (`redaction:templates`, Lua API/`D-157`, MCP) — их файлы не трогались;
  `debt_check` красный флаг `DB-04` (`TD-024` заблокирован, 5 > 3) не
  снимался.

## 2026-12-22 — Lua API: проект ADR-0046 и PLAN-0101

- На базе 004c64b в общем дереве сверены оба пути авторизации. Подготовлена матрица приёмки, не реализация фильтра. Требуется решение Автора по DB-04 и контракту.
- go test ./pkg/ext -count=1 и пять профильных тестов internal/core — успешно для существующего поведения. make check остановлен на scaffold-check (диапазон UI-086). Уточнение к записи D-157: полный PASS там не подтверждён; glossary-check выявил пять замечаний.

## 2026-12-22 — OPEN-16 S3: Mermaid Unicode-рендер (`pkg/mermaid`, `D-148`, PLAN-0099)

- Решение Автора A (`D-148`): полный порт `lovely-mermaid` 1.10.0/0.3.3
  (Apache-2.0, копирайт SpaceXAI/Zaytsev) в `pkg/mermaid` на stdlib-only
  вместо готовых Go-рендереров (web-поиск 2026-12-22: mermaid-ascii 3
  семейства/4 зависимости, mermaidtext 5 семейств, mmaid-go ~26k LOC —
  ни один не покрывает паритет pi); атрибуция в `pkg/mermaid/doc.go`
  (→ README.md/txt) и `doc/ai/quality/PROVENANCE.md`.
- Сделано: `pkg/mermaid` — 9 семейств (flowchart/graph с subgraph,
  sequence, class, state, ER, pie, mindmap, timeline, gitGraph), общие
  слои (width/width_data, labels, statements, canvas, graph, layout,
  layoutseq, sourcebox, ansi, classstyle/css_colors, registry),
  `Render(src, Options) (Art, bool)` (`Options.Width` — отказ при
  ширине), `SourceBox`, `DiagramKind`, `ToAnsi`; предупреждения
  best-effort, лимиты 128 узлов/512 рёбер·событий·коммитов/24 групп/
  глубина 6/8 членов, границы 64 KiB/4096 строк/2 MiB, `FuzzRender`.
  `pkg/markdown/mermaid.go`: `markdown.mermaid` `off|final|streaming`
  (умолч. `streaming`), `Style.Mermaid`/`MermaidStreaming`, fallback
  `[mermaid text fallback]` + исходник при ошибке/ширине/типе,
  предупреждения завершённой диаграммы → fallback + `Mermaid diagram not
  rendered: …` (pi-семантика; в стриминге не блокируют), цвет ролей и
  `classDef`/OSC 8, plain/`NO_COLOR` без escape. TUI: user/assistant/
  сводки, live-сегменты стриминга, thinking сырой, ширина без
  переполнения (`internal/tui/mermaid.go`).
- Эталон и тесты: `testdata/oracle.json` — 268 фикстур из `node` +
  `lovely-mermaid` (plain/styled/classes/href/width/warnings/kind,
  SourceBox), `testdata/ansi.json` (`toAnsi`); расширенный прогон 510
  сгенерированных/стресс-диаграмм — 0 расхождений (исправлены 2 дефекта
  порта: `sat(tw,1)` sequence-нот и `endX` skip-ребра placeTd);
  `pkg/mermaid/mermaid_test.go` (ширина/`Render`/лимиты/SourceBox/
  `ToAnsi`/`classStyle`/`FuzzRender`), `oracle_test.go`,
  `pkg/markdown/mermaid_test.go`, `internal/tui/mermaid_test.go`.
  `UI-079` переведена на `markdown.mermaid: off` (fallback), новый tmux
  `UI-085`: арт `Start`/`Finish` `┌`/`─▶` без `graph LR`/`mermaid`,
  layout ≤80; `markdown.mermaid off` → `[mermaid text fallback]` +
  исходник. Факт: `go test ./pkg/mermaid ./pkg/markdown ./internal/tui
  ./internal/cmd -count=1` PASS; `FuzzRender` 151k execs/3c — 0 падений;
  `make tui-tmux-check` — 73 passed, 1 failed (`UI-085` PASS; `UI-043`
  FAIL — параллельная сессия redaction, `style: surrogate` против
  `placeholder`, не наш дефект); `make safe-go-scan` errors=0; гейты
  `blanklines-check`/`commands-check`/`command-map-check`/
  `docs-i18n-check`/`trace-check`/`confdocs-check`/`code-docrefs`/
  `man-check`/`index-check`/`arch-check`/`parity`/
  `config-coverage-check` — PASS; `readme-check` — stale
  `lua-readme-check` (параллельная Lua-сессия); `debt_check` — `DB-04`
  (2 finding, храповик).
- Документы: `SPEC-T` §5.14/§6/§8, `SPEC.md` `REQ-TUI-011`,
  `SPEC-I` (`OPEN-16` ЗАКРЫТ), `PLAN-0099` (S3 ВЫПОЛНЕНО), `DECISIONS`
  `D-148` (дополнение), `0067.terminal-rich-render.md`,
  `TUI-CHECKS.tsv` (`UI-085`), `PROVENANCE.md`, `ARCHITECTURE.md`
  (`pkg/mermaid`), `ARCH-RULES.tsv`, manual RU/EN, SKILL, `plans/README`,
  `TRACE-MAP.tsv`/`TRACE.tsv`, `README.md/txt` пакетов (`pkg/mermaid`,
  `pkg/markdown`), `make index`; объём `pkg/mermaid` — 9 519 строк Go
  (7 920 логика+API, 430 тесты, 1 169 таблицы). Остатки: реальные
  Kitty/iTerm2 — `D-143`; `pkg/mermaid` — приближение UAX #29 в
  кластерах; gantt/journey/requirement в эталоне отсутствуют.

## 2026-12-22 — таблицы в README.txt расширений Lua

- REQ-EXT-050, AC-EXT-02: выравнивание по экранной ширине, перенос слов,
  рамка ASCII до 80 позиций. Перегенерирован extensions/beep/README.txt.
- go test ./internal/luadoc -run TestText: до правки оба теста падали;
  после правки на d8db733 с рабочим деревом — успешно, README.md без изменений.

## 2026-12-22 — внедрение профиля Lua (D-150)

- REQ-EXT-050, AC-EXT-02: статический генератор и отдельный исполнитель
  модульных тестов, шаблон Lua, перенос обзора beep в doc.lua, руководство RU/EN.
- make lua-check: четыре теста beep без реального звука и тесты инструментов
  на ed629c1 с правками. Параллельная сессия при rebase включила часть файлов
  Lua в коммит efe55b7; история не переписывалась этой сессией.

## 2026-12-22 [Вт] — D-149: встроенный буфер обмена

- По решению Автора: REQ-TUI-012, SPEC-T, ADR-0044, PLAN-0100.
- X11, Wayland data-control и WinAPI, резервные утилиты и OSC 52;
  проверка и ограничения — doc/ai/qa/0085.native-clipboard.md.

## 2026-12-22 [Вт] (AI-ассистент) <redaction-s1> — redaction S1: шаблонная библиотека и `pkg/redact` (`D-151`, ADR-0043/0045)

- Основание — указания Автора 2026-12-22 (формат-сохраняющий surrogate
  по умолчанию; сохранять контрольные суммы; шаблон = сложное выражение +
  чувствительный capture + правило замены; zero-config встроенная
  библиотека без словарей; внешние YAML/JSON/TXT библиотеки; формат — в
  руководстве как приложение и требование SPEC); `RS-0022`,
  `0023`; BUG-0083.
- Сделано (S0–S1 `PLAN-0098`):
  - исследование `doc/ai/research/0023.redaction-template-library.md`
    (prior art 2026-12-22: Presidio, Google DLP, LLM Guard, Gitleaks,
    axonops/mask, NIST 800-188; российские и международные форматы,
    контрольные суммы, модель шаблона/правила замены, риски);
  - `ADR-0043` — ПРИНЯТО (default `surrogate`, контрольные суммы,
    аварийное отключение опциями), новый `ADR-0045` — ПРИНЯТО (шаблонная
    библиотека, правила замены, внешние библиотеки, словари только
    пользовательские, документированность формата); `D-151`,
    `plans/README.md`, `adr/README.md`, `PLAN-0098` (S0–S1 выполнены,
    S2 — интеграция в `we` — впереди);
  - `pkg/redact/detect`: `Template`/`Library`/`Capture`/`ContextSpec`,
    `Load`/`LoadFile`/`Merge` (строгий JSON, ограниченный YAML-парсер,
    TXT TSV; лимиты, fail-closed, запрет симлинков), `Compile`/`Scan`,
    валидаторы (ИНН, СНИЛС, ОГРН/ОГРНИП, Луна, IBAN, БИК, счёт, КПП,
    SWIFT, паспорт/свидетельство, координаты, UUID, IPv4/IPv6, MAC, URL,
    индексы, контекст/ложные срабатывания), встроенная `embedded.json`
    (53 шаблона, без словарей);
  - `pkg/redact/transform`: `Rule`/`Compile`/`Apply`/`DefaultRule`, классы
    символов и `preserve`, пересчёт контрольных сумм (ИНН 10/12, СНИЛС,
    ОГРН/ОГРНИП, Луна, IBAN, контрольный ключ счёта по БИК), структурные
    генераторы (path/url/email/domain/uuid/ip/mac/secret/password/pem/
    geo/address/phone/bik/iban/account/card), словарная подмена,
    SHA-256 PRNG;
  - `pkg/redact/dict`: пользовательские словари (`Set`, `Add`,
    `AddWordsFile`, `Pick`), лимиты, запрет симлинков; по умолчанию пусто;
  - `pkg/redact`: движок (`Engine`, `Options`, `Mask`/`MaskForProvider`/
    `MaskCandidates`/`ScanCandidates`/`MaskValue`/`MaskFragments`/`Unmask`/
    `UnmaskValue`/`StreamDecoder`/`Unresolved`/`Entities`), vault, маркеры/
    теги/allowlist/entities/workspace, `Options.Libraries`/`Library`/
    `Dictionaries`/`DisableEmbedded`, `NewChecked`/`Err`, `LoadLibrary*`,
    default surrogate; placeholder — аварийный fallback; UNC-пути не
    портятся декодированием escape-маркеров;
  - тесты: `go test ./pkg/redact/... -count=1` и `-race` PASS (4 пакета:
    формат/контрольные суммы/обратимость/идемпотентность/ложные
    срабатывания/внешние библиотеки/примеры приложения/конкурентность);
  - документация: `doc.go`/`interface.go`/README (`make readme`), приложение
    B в `doc/manual/manual.ru.md` и `manual.en.md` (формат шаблонов, поля,
    правила замены, YAML/JSON/TXT, встроенная библиотека, словари, стиль и
    отключение), обновлён раздел redaction (default surrogate);
    `REQ-SEC-053/054/055`, `REQ-ARCH-007`, `SPEC-A/D/F`, `TRACE-MAP.tsv`/
    `TRACE.tsv` (266 строк), `ARCH-RULES.tsv` (запрет `internal/*` для
    `pkg/redact*`), `pkg/EXTERNAL.md`, `doc/ARCHITECTURE.md`;
  - проверки: `make arch-check`, `make blanklines-check`,
    `make docs-i18n-check`, `make trace-check`, `go vet ./pkg/redact/...`
    PASS; `make readme-check` — единственный FAIL по чужому
    `tools/luatest/README.md` (параллельная сессия); S2 (интеграция в `we`,
    `internal/redact`→`pkg/redact`, default в конфигурации, контракт
    промпта, CLI/TUI/manual) — следующий шаг.
- Локальный субагент `bigpc-q4/qwen4-35b-a3b` (мелкая задача генерации
  тест-векторов) — таймаут 120 с; облачная сессия продолжила сама.

## 2026-12-22 [Вт] (AI-ассистент) <open16-s2> — `OPEN-16` S2 / `D-148`: Unicode-рендер LaTeX в TUI (`pkg/latex`, `pkg/markdown`)

- Основание — `OPEN-16` (`doc/SPEC/SPEC-I-open-issues.md`), план
  `doc/ai/plans/0099.plan-open16-terminal-rich.md` §3.2 (S2), решение
  Автора A (`D-148`); эталон паритета — pi 1.10.0
  (`pi-tui/dist/latex.js`, `components/markdown.js`,
  `pi-coding-agent/dist/bundle/chunks/chunk-WBFRACXY.js`).
- Уточнение паритета по исходникам pi: математика задаётся делителями
  (inline `$...$`/`\(...\)` и `$$`/`\[`; block `$$...$$`/`\[...]`),
  fenced-блоки — код, не математика; ключа `markdown.latex` в схеме pi
  1.10.0 нет (`markdown.*` — только `codeBlockIndent`/`mermaid`), рендер
  включён всегда как `renderLatex !== false`; поэтому новый ключ
  конфигурации не заводился, существующий fallback
  `[<lang> text fallback]` + исходник для fenced `latex|math|tex`
  сохранён (регресс `UI-079` PASS).
- Сделано:
  - `pkg/latex` (новый, stdlib-only, публичный): полный порт
    `pi-tui/dist/latex.js` — таблицы символов/операторов/акцентов
    (`symbols.go`), парсер (`parser.go`: группы, `^`/`_`, `\frac`,
    `\sqrt`, `\sum`/`\prod`/`\int`/`\lim`, `\left`/`\right`, матрицы и
    `cases`/`aligned`, `\text`, `\mathbb`, `\not`, `\overset`/`\underset`,
    `\operatorname`, `\pmod`), 2D-раскладка (`layout.go`: дроби, корни,
    пределы, скрипты, матрицы, выравнивание по baseline), нормализация
    вывода (`text.go`), ширина (`width.go`), `Options{Display}` и
    `Render(source string, opts Options) (string, bool)` (`interface.go`);
    `ok=false` при неподдерживаемом/ошибочном синтаксисе и при
    превышении границ (`maxSourceBytes` 16 KiB, `maxDepth` 64,
    `maxNodes` 512, `maxOutputLines` 256, `maxOutputBytes` 32 KiB);
    MIT-атрибуция pi-tui 1.10.0 в `doc.go`/README и строка в
    `doc/ai/quality/PROVENANCE.md`;
  - `pkg/markdown`: `Style.Width` (доступная ширина для math-раскладки,
    0 — без проверки), `math.go` — block-токенизатор `$$...$$`/`\[...]`
    (`matchBlockMath`, запрет таблиц внутри display math), inline
    токенизатор pi (`tokenizeInlineMath`: `$...$`/`\(...\)`/`$$`/`\[`,
    currency/identifier-эвристики, незакрытая формула во время
    стриминга `pending` → сырой текст, закрытая невалидная/слишком
    широкая → исходный LaTeX), `RenderInlineMath(text, width)` для
    пользовательского ввода; fenced-блоки не парсятся как математика;
    inline-код защищён;
  - `internal/tui`: рендер math в тексте пользователя
    (`beginUserGroup` → `markdown.RenderInlineMath`) и ассистента
    (`sayMarkdown`/`renderMarkdownLinesWidth`), перерендер markdown под
    ширину транскрипта (`transcriptElement.Markdown`,
    `elementViewRowsAt`, `s.viewCols`/`markdownWidth`, fullscreen и
    regular), thinking остаётся сырым, plain/`NO_COLOR` без ANSI,
    строки не шире терминала;
  - тесты: `pkg/latex/latex_test.go` (символы/операторы, скрипты,
    дроби/корни, матрицы/`cases`/`aligned`, пределы, `\text`/обёртки,
    неподдерживаемое → `ok=false`, границы/отсутствие паники) +
    `FuzzRender` (`make fuzz-smoke` — 8 целей); `pkg/markdown/math_test.go`
    (inline/block, fallback при ошибке/ширине, pending/незакрытые,
    plain, fenced-код, `RenderInlineMath`); `internal/tui/latex_test.go`
    (user/assistant math, thinking сырой, fallback по ширине,
    plain/NO_COLOR, ширина ≤80); tmux `UI-084` (`scripts/tui-tmux-test.py`,
    `doc/ai/qa/TUI-CHECKS.tsv`): промпт `solve $E = mc^2$` и ответ с
    inline `$E = mc^2$` + display `$$\frac{a}{b}$$` рендерятся Unicode
    (`> solve E = mc²`, `Inline E = mc² solved.`, `─`), сырого LaTeX нет,
    layout ≤80; сверка парсера/раскладки с pi на 3000+ сгенерированных
    выражениях (совпадение вывода/`ok`); «ДО» (worktree `738c7f0`):
    `pkg/latex` отсутствует, новые тесты `pkg/markdown`/`internal/tui` не
    компилируются, tmux `72 passed, 1 failed` (`UI-084` — сырой LaTeX);
    «ПОСЛЕ»: tmux `73 checks` PASS;
  - документы: `PLAN-0099` (S2 ВЫПОЛНЕНО, S3 запланирован, §3.2.4 факт,
    §4.1/4.2 решены по паритету), `doc/ai/plans/README.md`, `D-148`
    (пометка S2), `doc/SPEC/SPEC-T-tui-pi-parity.md` (§5.13 —
    нормативный LaTeX, §5.10/§6/§8), `doc/SPEC/SPEC.md` (`REQ-TUI-011`),
    `doc/SPEC/SPEC-I-open-issues.md` (`OPEN-16` — S1+S2 выполнены,
    остаётся S3), `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv` (265 строк),
    `doc/manual/manual.{ru,en}.md`, `doc/ai/quality/PROVENANCE.md`,
    `doc/ai/quality/DECISIONS.md` (`D-148`), `doc/ai/qa/TUI-CHECKS.tsv`
    (`UI-084`), `.agents/skills/we-tui-testing/SKILL.md` (`UI-001..084`),
    README пакетов (`pkg/latex`, `pkg/markdown`, `internal/tui`),
    `doc/ai/index/*` (`make index`).
- Доказательства: `gofmt -l -s internal pkg cmd tools` — пусто;
  `go test ./pkg/latex ./pkg/markdown ./internal/tui ./internal/cmd
  -count=1` — PASS; `make safe-go-scan` — `findings=300 errors=0
  warnings=300`; `make tui-tmux-check` — `ok (73 checks)`; гейты
  `make blanklines-check commands-check command-map-check docs-i18n-check
  trace-check confdocs-check code-docrefs man-check firefly` — PASS
  (кроме `readme-check`: устарели только README untracked `pkg/redact`
  другой сессии — не трогались; `debt_check.py --check` — ожидаемый
  `DB-04`, не заглушался).
- Остаток: S3 (Mermaid, `pkg/mermaid`, порт `lovely-mermaid`) — план
  `0099` §3.3, `QA-0066` (S3); ключ `markdown.latex` не вводится
  (нет в pi); реальные терминалы Kitty/iTerm2 — `D-143` (пересмотр
  2027-01-22).

## 2026-12-22 — проект стандарта Lua

- `doc/CODING-STANDARD-LUA.md`, ссылка в SPEC-N. Реализация инструментов и миграция расширений не начаты.
- `738c7f0` + рабочее дерево: примеры `main.lua` и `main_test.lua` из документа загружены отдельными блоками через `luajit -` в новом процессе для каждого теста: `Test_Invoke_Note` и `Test_Invoke_EmptyText` прошли; проверено отсутствие кода в примере `doc.lua`.
- `make check` остановился на `glossary-check` (SPEC-I:29, SPEC-T:1253, manual.en.md:1235; `/tmp/we-lua-profile-check.log`). Карты индекса меняет параллельная сессия; обновление после объединения правок.

## 2026-12-22 [Вт] (AI-ассистент) <open16-s1> — `OPEN-16` S1 / `D-148`: inline-изображения в TUI (Kitty graphics / iTerm2)

- Основание — `OPEN-16` (`doc/SPEC/SPEC-I-open-issues.md`), аудит `TD-027`
  (протокол `doc/ai/qa/0064.terminal-stand-checks.md`: inline-изображения
  не реализованы, ключи `terminal.showImages/imageWidthCells/images` —
  только схема, `D-134`), решение Автора A (`D-148`): `OPEN-16`
  закрывается в 0.0.1 тремя срезами — S1 inline-изображения (этот
  коммит), S2 LaTeX, S3 Mermaid; эталон паритета — pi 1.10.0
  (`pi-tui/dist/terminal-image.js`, `components/image.js`).
- Сделано:
  - `internal/tui/terminal_image.go` (новый, stdlib-only): детект
    возможностей по окружению (матрица pi: `TMUX`/`TERM=tmux*`,
    `TERM=screen*` → выключено; `TERM_PROGRAM` `kitty`/`ghostty`/
    `wezterm`/`warpterminal`/`herdr`/`rex` → Kitty; `orca` только с
    `ORCA_IMAGE_PROTOCOL=kitty`; `KITTY_WINDOW_ID`,
    `GHOSTTY_RESOURCES_DIR`/`TERM=*ghostty*`, `WEZTERM_PANE`,
    `WARP_SESSION_ID`/`WARP_TERMINAL_SESSION_UUID` → Kitty;
    `ITERM_SESSION_ID`/`TERM_PROGRAM=iTerm.app` → iTerm2; `WT_SESSION`,
    Alacritty, VSCode, Zed, JetBrains, консоль Windows и неизвестный
    терминал → выключено), окружение инъектируется (`ImageEnv{Getenv,
    GOOS}`); конфигурация переопределяет окружение (`terminal.images`
    `auto|kitty|iterm2|false`, `terminal.showImages`/`showImages`,
    `terminal.imageWidthCells` умолч. 60, кламп 200); кодирование
    (`encodeKittyImage`: `a=T,f=100,q=2,C=1`, `c=`/`r=`/`i=`, чанки
    base64 по 4096 байт `m=1`/`m=0`; `encodeITerm2Image`:
    `inline=1;size=;width=;height=auto:` + BEL), `calculateImageCellSize`
    (алгоритм pi), `decodeImageDimensions` (PNG/JPEG/GIF/WebP),
    `clipKittyImageRow` (кроп `y=`/`h=`/`r=`), `deleteAllKittyPlacements`,
    запрос геометрии ячейки `CSI 16 t`/`parseCellSizeResponse`,
    `frameImageLayout`/`frameImageSuppressed`/`frameImageRedraw`
    (раскладка размещений в кадре);
  - `internal/tui/transcript.go`: тип элемента `entryImage` и
    `transcriptImage{Data, MediaType, WidthPx, HeightPx}`, `viewRow.image`,
    `appendUserImages` (по элементу на image-вложение пользователя),
    строки изображения в `appendTranscriptRow` без переноса/префикса/
    стилизации, fallback-метка `[image <mime>]`;
  - `internal/tui/tui.go`: поля `imageCell`/`imageEscapes`/
    `lastImageBlocks`; `appendUserImages` в `runPromptMode`/`startExec`;
    fullscreen-кадр — Kitty-размещения отправляются после всех текстовых
    строк, строки под размещением только очищаются, при изменении
    покрываемых строк или раскладки размещения снимаются
    (`a=d,d=a,q=2`) и переотправляются, неизменившийся кадр изображение не
    переотправляет; защита image-строк в `applyBaseBackground`,
    `fitTerminalRow`, стилизации, выделении, скроллбаре и обрезке;
  - `internal/tui/regular.go`: строки изображения в нативный scrollback
    дословно, `styleTranscriptLine` не красит image-строки;
  - `internal/tui/lifecycle.go`: запрос `CSI 16 t` после запроса
    возможностей (только при доступных изображениях), `applyImageCellSize`
    с пересчётом и полным кадром; `internal/tui/editor.go`: поглощение
    ответа `CSI 6 ; height ; width t` в `dispatchEscape` (цикл событий не
    блокируется); `internal/tui/custom_overlay.go`: оверлей не
    композитится на image-строки;
  - тесты `internal/tui/terminal_image_test.go` (19 тестов: матрица
    окружения — 29 случаев, переопределения конфигурации, чанкование
    Kitty, параметры iTerm2, разбор `CSI 6;h;wt`, расчёт ячеек,
    декодирование размеров PNG/JPEG/GIF/WebP, рендер Kitty/iTerm2 в
    транскрипте, fallback (tmux/screen/неизвестный терминал/
    `showImages: false`/`images: false`/Kitty+JPEG/неизвестная геометрия),
    «нет escape под tmux», «Kitty рисуется последним и переотправляется»,
    кроп при скролле и у границы вьюпорта, применение размера ячейки,
    битый и сверхбольшой payload, regular-режим, выключение вне raw-режима);
  - tmux-чек `UI-083` (`scripts/tui-tmux-test.py`, реестр
    `doc/ai/qa/TUI-CHECKS.tsv`): под tmux изображения остаются выключены —
    метка `[image image/png]`, ни одного `ESC _G`/`]1337;`; PTY-проверка
    `inline-images` (`scripts/tui-pty-test.py`): без `TMUX` +
    `TERM_PROGRAM=kitty` — `CSI 16 t` и `ESC _G` с загрузкой base64, без
    метки; с `TMUX` — метка и ни одного графического escape;
  - документы: план `doc/ai/plans/0099.plan-open16-terminal-rich.md` (S1
    ВЫПОЛНЕНО, S2/S3 ЗАПЛАНИРОВАНЫ, §5.1 — нумерация протокола), `D-148`,
    `doc/ai/plans/README.md`, `doc/SPEC/SPEC-T-tui-pi-parity.md` (§5.12 —
    нормативный текст терминальных возможностей, §5.10/§6/§8),
    `doc/SPEC/SPEC.md` (`REQ-TUI-011`), `doc/SPEC/SPEC-I-open-issues.md`
    (`OPEN-16` — S1 выполнен, остаются S2/S3),
    `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`, `doc/manual/manual.{ru,en}.md`,
    `doc/ai/qa/TUI-CHECKS.tsv` (`UI-083`),
    `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` (примечания к ключам
    `terminal.showImages`/`imageWidthCells`/`images`), `doc/ai/STATE.md`.
- Доказательства: `go test ./internal/tui ./internal/config ./internal/cmd
  -count=1` — PASS; `go test -race ./internal/tui -run
  'TestDetectImage|TestEncode|TestParseCellSize|TestCalculateImage|
  TestDecodeImage|TestTranscriptInline|TestInlineImage'` — PASS;
  `make tui-tmux-check` — 72/72 PASS (ДО, worktree `f5d3ce9` + новые
  скрипты: `71 passed, 1 failed` — `UI-083` без метки); `make
  tui-pty-check` — PASS, `inline-images` (ДО: FAIL «cell size query CSI
  16 t not sent»); `make safe-go-scan` errors=0; `make blanklines-check`,
  `make config-coverage-check`, `make trace-check`, `make docs-i18n-check`
  — PASS.
- Остаток: S2 (Unicode-рендер LaTeX, `pkg/latex`) и S3 (порт
  `lovely-mermaid` в `pkg/mermaid`) — `PLAN-0099` §3.2/§3.3; реальные
  терминалы Kitty/iTerm2 на стенде недостижимы — `D-143` (пересмотр
  2027-01-22).

## 2026-12-22 [Вт] (AI-ассистент) <bug-0082> — BUG-0082 / D-147: инкрементальный плоский mirror (`appendElement` без O(N) перестроения)

- Основание — `BUG-0082`
  (`doc/ai/bugs/0082.long-session-append-quadratic.md`), замеры протокола
  `doc/ai/qa/0064.terminal-stand-checks.md` §4; решение Автора — «опция
  B» (`D-147`): инкрементальный плоский mirror для `appendElement`, без
  перестроения всего плоского транскрипта на каждый append.
- Сделано:
  - `internal/tui/transcript.go`: плоский слой разделён на префикс
    строк зафиксированных элементов и хвост живых сегментов потока;
    учёт префикса — `flatElemCount`/`flatElemRows`/`flatElemRowCount` и
    `flatView` (настройки вида, влияющие на плоские строки:
    `outputLevel`, `thinkingMode`, `toolsMode`, `thinkingHead`,
    `previewHead`, `outputTimings`, `thinkingExpanded`, `toolExpanded`,
    `expandAll`); `flatMirror` — алиас `transcript` после каждой
    внутренней синхронизации, проверка внешней правки `mirrorMatches`
    стоит O(1) (длина + указатель на первый элемент; `equalLines`
    удалена); `mirrorBase`/`resetFlatMirror`; `syncMirror` —
    инкрементальный (отбрасывает живой хвост, дописывает строки только
    не отражённых элементов через `elementFlatRows`, заново дописывает
    живой хвост через `liveFlatRows`, алиасит `flatMirror`);
    `rebuildMirror` — полное перестроение для legacy-правок
    `s.transcript`, смены настроек вида, welcome и сброса транскрипта;
    `refreshElementMirror` — обновление строк одного элемента при
    правке на месте (`updateToolElement`); `flatElementRows`/
    `elementFlatRows`/`liveFlatRows`; `renderElementsFlat()` сохранён
    как эталонный полный рендер с тем же содержимым;
  - `internal/tui/tui.go`: поля `flatElemCount`/`flatElemRows`/
    `flatElemRowCount`/`flatView`; сброс учёта mirror в `runLineLoop`
    (после вывода транскрипта) и при welcome-вставке (`flatMirror` —
    алиас `transcript`);
  - тесты: `internal/tui/transcript_mirror_test.go`
    (`TestFlatMirrorFollowsIncrementalAppends` — эквивалентность
    mirror и `renderElementsFlat()` на последовательностях
    append/tool/живые сегменты/смена настроек вида/внешние
    правки `s.transcript` (append/insert/delete/замена)/пустая
    строка; неизменность обёрнутого рендера и ролей после
    `rebuildMirror`), `internal/tui/long_session_perf_test.go`
    (`TestLongSessionAppendScaling` — постоянство аллокаций ≤ 24 и
    отношение времён append 3202/402 ≤ 4; бюджет
    `longSessionAppendBudget` ужесточён 60 с → 1 с);
  - `internal/tui/README.md` перегенерирован (`make readme`: сдвиг
    номера строки `New`).
- Замеры (Linux, Go 1.27.4, AMD Ryzen 7 7730U; ДО — worktree
  `/tmp/we-before` @ `ef55f82`, ПОСЛЕ — рабочее дерево `develop`):
  `BenchmarkLongSessionAppend -benchtime=200x` 8 828 889 нс/op →
  401,9 нс/op; `TestLongSessionAppendScaling` 402 элемента
  821,337 µs → 203 нс/append, 3202 элемента 7,231522 мс → 206 нс/append
  (ratio 8,80 → 1,01; аллокаций 10 398/83 184 → 4/4);
  `TestLongSessionRenderBudget` append 600 ходов 2,374 с → 5 мс
  (кадр 133 → 106 µs, прокрутка 123 → 89 µs, аллокаций/кадр 115 → 115);
  разовое масштабирование «добавить N элементов в сессию из N»:
  353 мс/1,514 с/6,001 с/24,418 с → 151 µs/323 µs/709 µs/2,522 мс.
- Проверки: `gofmt -l -s internal pkg cmd tools` — пусто;
  `go test ./internal/tui -count=1` — PASS; `go test -race
  ./internal/tui -count=1` — PASS; `go test ./...` — PASS;
  `go test ./internal/tui -run TestLongSession -count=1 -v` — PASS;
  `make safe-go-scan` — `findings=281 errors=0 warnings=281`;
  `make blanklines-check commands-check command-map-check
  docs-i18n-check trace-check confdocs-check code-docrefs man-check
  readme-check index-check config-coverage-check parity` — PASS;
  `debt_check --check` — `active=6`, `findings=2` (`DB-04` RED FLAG —
  известный, не заглушался).
- Документы: `BUG-0082` ИСПРАВЛЕН (§5/§6/§9/§12), `D-147` в
  `doc/ai/quality/DECISIONS.md`, `QA-0064` §13 и §10/§4,
  `doc/ai/STATE.md`, `TODO.md` (строка `BUG-0082` убрана).
- Остаток: правка элемента по индексу `s.transcript[i] = …` как
  внешняя legacy-правка не детектируется (в коде/тестах не
  используется); сессии >100 тыс. строк вне стенда.
- Коммит/пуш — за оркестратором (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <bug-0081> — BUG-0081 / D-144: буфер обмена в TUI с паритетом pi 1.10.0 (`Ctrl+V`/`Alt+V`, копирование)

- Основание — `BUG-0081` (`doc/ai/bugs/0081.clipboard-paste-ctrl-v-missing.md`)
  и указания Автора: «для тестов установи все, что необходимо. Давай C»
  (вариант C) и «Паритет функций с pi нарушать нельзя. Наш девиз: we -
  лучше pi» (полный паритет возможностей буфера обмена pi 1.10.0 и
  превосходство над ним); решение `D-144`.
- Сделано:
  - действие `app.input.paste` (описание как в pi «paste files on macOS,
    images, or text from clipboard»; умолч. `ctrl+v` везде, `alt+v`
    дополнительно на Windows/WSL) в `internal/config/keybindings.go`;
    `internal/config/wsl.go` (`IsWSL` по `WSL_DISTRO_NAME`/`WSL_INTEROP`/
    `WSLENV` и `/proc/version`, `UseWindowsKeybindings`), платформенные
    `DefaultKeybindings`/`LoadKeybindings`/`ParseKeybindingList("default")`;
  - `internal/tui/clipboard.go`: `clipboardPlatform` (инъекция GOOS/env/
    tempdir/runner/procversion), `runClipboardCommand`
    (`exec.CommandContext`, cwd `/`, таймауты 1–5 с, `WaitDelay` 100 мс,
    `cappedBuffer`), приоритет **файлы → изображение → текст**:
    файлы (macOS `osascript`, Windows/WSL PowerShell `GetFileDropList` +
    `wslpath -u`, отклонение путей с управляющими символами, сырые пути
    через `\n` + фикс окружающих пробелов); изображение (Wayland/WSL
    `wl-paste --list-types` → `--type <M> --no-newline`, X11 `xclip -t
    TARGETS -o` → `-t <M> -o`, WSL/Windows PowerShell `GetImage()` → PNG
    через `wslpath -w`, macOS `pngpaste`/`osascript` `«class PNGf»`,
    Termux — нет; MIME png/jpeg/webp/gif; пустой Wayland-буфер не
    проваливается в X11) → `we-clipboard-<rand>.<ext>` (0600,
    `llm.MaxImageBytes`) → `@<путь>` (вложение через `expandAtMentions`);
    текст (Termux, `wl-paste --no-newline --type text`, `xclip`/`xsel`,
    Windows/WSL PowerShell `Get-Clipboard -Raw`, `pbpaste`; 1 МиБ;
    успешный пустой вывод останавливает цепочку) → OSC 52-запрос
    `ESC ]52;c;? BEL` (~150 мс, ввод возвращается в очередь) → подсказка
    `clipboard unavailable: use terminal paste (Ctrl+Shift+V)`;
  - асинхронность: чтение в горутине, результат доставляется в цикл
    событий (`clipboardPasteCh` в `internal/tui/tui.go`), цикл не
    блокируется на секунды;
  - копирование (`internal/tui/selection.go` `copyToClipboard`/
    `copyToClipboardResult`, `internal/tui/commands.go` `/copy`): сначала
    системная утилита (`pbcopy`, Windows/WSL PowerShell `Set-Clipboard`
    через UTF-8 tmp-файл + фолбэк `clip`, `termux-clipboard-set`,
    `wl-copy -t text/plain`, `xclip`, `xsel`), затем OSC 52 для удалённых
    (`SSH_CONNECTION`/`SSH_CLIENT`/`MOSH_CONNECTION`/
    `WE_CLIPBOARD_OSC52=1`) и headless-сессий, на WSL в Windows Terminal
    (`WT_SESSION`) — OSC 52 вместо PowerShell; лимит base64 100 000;
    ошибки pi-вида `Clipboard unavailable: ...`;
  - тесты: `internal/config/keybindings_test.go`
    `TestDefaultPasteBinding`, `TestDefaultPasteBindingWindowsAndWSL`;
    `internal/tui/clipboard_test.go` (end-to-end stub-утилиты, 9 тестов);
    `internal/tui/clipboard_parse_test.go` (кандидаты платформ, MIME,
    пути, `At`-упоминание, PowerShell/AppleScript, OSC 52, `cappedBuffer`);
    `internal/tui/clipboard_platform_test.go` (30 тестов: файлы/изображение/
    текст, приоритет, контроль-символы, Wayland/X11/WSL/Windows/macOS/
    Termux, 0600 и лимит размера, `@path` → вложение, асинхронная
    доставка, копирование native/OSC 52/ошибки/WSL tmp-файл, сообщения
    `/copy`); `internal/tui/selection_test.go` (headless-изоляция
    copy-on-select);
  - tmux `UI-082` (`scripts/tui-tmux-test.py`, `TUI-CHECKS.tsv`): stub
    `xclip` → текст и `@/tmp/we-clipboard-*.png` (stub `TARGETS`/
    `image/png`) с отправкой, пустой `PATH` → подсказка и живой ввод;
    `make tui-tmux-check` — 71/71 PASS;
  - стенд: `xsel` 1.2.1 и `wl-clipboard` 2.2.1 установлены без sudo
    (`apt-get download` + `dpkg-deb -x` в `/tmp/we-tools/bin`); живой
    прогон Xvfb `:98` + реальные `xclip`/`xsel`/`wl-paste`: `/copy` →
    X11-буфер (`part1-part2`), вставка текста, Wayland→X11 фолбэк,
    вставка изображения `@/tmp/we-clipboard-*.png` (0600), отправка;
  - документы: `D-144` (переписано: паритет и отмена «без PowerShell»),
    `doc/SPEC/SPEC.md` (`REQ-TUI-012`), `SPEC-T` §2.1.4/§3.1/§3.2/§3.3,
    `doc/manual/manual.{ru,en}.md`, `doc/man/we-tui.{1,ru.1}`,
    `pkg/i18n/i18n.go` + golden `help-80x24.txt` (`Ctrl+V=paste
    (files/image/text)`), `command_registry.go` (описание `/copy`),
    `TRACE-MAP.tsv`/`TRACE.tsv`, `CONFIG-INVARIANT-AUDIT.tsv`,
    SKILL `we-tui-testing` (`UI-001..082`), `BUG-0081` закрыт,
    `STATE.md`, `TODO.md`.
- Проверки: ДО (worktree `/tmp/we-before`, `5e04b60`) — unit-тесты
  цепочки 9 FAIL, `TestDefaultPasteBinding` FAIL, `tui-tmux-test.py` —
  70 passed / 1 failed (`UI-082`); ПОСЛЕ — `go test ./internal/tui
  ./internal/config ./internal/cmd -count=1` PASS (в т.ч. `-race` на
  clipboard-тестах), `make tui-tmux-check` 71/71 PASS, живой
  Xvfb+xclip/xsel/wl-paste PASS; `gofmt -l -s internal pkg cmd tools` —
  пусто; `make safe-go-scan` — `errors=0`; `make blanklines-check
  commands-check command-map-check docs-i18n-check trace-check
  confdocs-check code-docrefs man-check readme-check index-check parity
  config-coverage-check` — PASS; `make check` доходит до `debt-check` с
  ожидаемым красным флагом `DB-04` (`active=6, findings=2`, не
  заглушался).
- Остаток: реальный Wayland-композитор, Windows/WSL-хост (PowerShell),
  macOS (`osascript`/`pngpaste`) и терминал с OSC 52-ответом вне стенда
  (stub-раннер с инъекцией платформы + живой X11); конвертация webp/bmp
  не выполняется (неподдерживаемый MIME отклоняется); пересмотр
  2027-01-22 (`D-143`/`D-144`).

## 2026-12-22 [Вт] (AI-ассистент) <session-debt> — TD-027 / PLAN-0096: стендовые проверки терминальных возможностей TUI и длинных сессий

- Основание — `TD-027` (P3, остаток `RS-0005` §6) и указание
  Автора 2026-12-22 устранять техдолг по FIFO до конца; объём — план
  проверок + живые прогоны/замеры, недостижимое — `D-*`/`OPEN-*` с датой
  пересмотра.
- Сделано:
  - аудит 7 пунктов TD-027 (код/SPEC/`OPEN-*`): inline-изображения
    (Kitty/iTerm2) не реализованы — ключи `terminal.showImages/
    imageWidthCells/images` только схема конфигурации, метка `@path` +
    LLM image-блок, графических escape нет; LaTeX/Mermaid — текстовый
    fallback `[<lang> text fallback]` + исходный текст (`pkg/markdown/
    render.go:74-80`); LLM OAuth отсутствует (`D-51`/`OPEN-04`), MCP
    OAuth — браузерный CLI-апплет (fail-closed пути проверены живьём);
    extension-диалоги/виджеты/оверлеи реализованы (`uihost.go`,
    `custom_overlay.go`, Lua `we.ui.*`); Windows — только build-теги,
    `GOOS=windows go build ./...`/`go vet` PASS; медленный терминал —
    блокирующая запись кадра в DEC 2026-обёртке;
  - `internal/tui/long_session_perf_test.go`:
    `TestLongSessionRenderBudget` (600 ходов ≈ 10,8 тыс. строк; бюджеты
    append ≤60 с, cold wrap ≤20 с, кадр ≤250 мс, аллокаций ≤4000; факт
    2,35 с / 23 мс / 132 µs / 115), `TestLongSessionSlowTerminalNoHang`
    (pipe 4 КиБ + 2 мс, затем EPIPE — без зависания),
    `BenchmarkLongSession{WrapCold,Frame,Append,ScrollWheel}` (1200
    ходов ≈ 21,6 тыс. строк: 49,9 мс / 170 µs / 8,31 мс / 175 µs, heap
    5,9 МиБ);
  - `scripts/tui-pty-test.py`: фаза `slow_reader_check` (512 Б / 4 мс ≈
    128 КБ/с: 76 394 байта, 46 кадров, маркеры `\x1b[?2026h/l`
    чередуются, `?1049h/?1049l`, OSC 133, двойной `Ctrl+C` — выход 0);
  - `scripts/tui-tmux-test.py` + `TUI-CHECKS.tsv`: `UI-079`
    (rich-fallback: `[latex text fallback]`/`[mermaid text fallback]` +
    исходный текст, `@pic.png` — метка, SGR есть, Kitty `ESC _G`/iTerm2
    `]1337;` нет), `UI-080` (Lua-расширение: notify/status/widgets/
    footer из команды + блокирующий select-диалог из инструмента
    расширения через mock-LLM, возврат фокуса), `UI-081` (оверлей
    `we.ui.custom`/`removeCustom`: рамка, 24 строки, не блокирует ввод);
    `make tui-tmux-check` — 70/70 PASS (ДО: 67/67 на `b5f0a3b` в
    worktree `/tmp/we-before`); SKILL диапазон `UI-001..081`;
  - найдены и заведены дефекты: `BUG-0081` (`Ctrl+V`/`Alt+V` вставка из
    буфера не реализована вопреки `SPEC-T` §2.1.3/§3.2 — решение объёма
    за Автором) и `BUG-0082` (`appendElement` → `syncMirror` перестраивает
    весь плоский транскрипт: O(N²), 0,62 мс → 5,48 мс на append при
    росте 402 → 3202 элементов);
  - документы: план `doc/ai/plans/0096.plan-terminal-stand-checks.md`,
    протокол `doc/ai/qa/0064.terminal-stand-checks.md`, `research/0005`
    §6a, `SPEC-I` (`OPEN-16`/`OPEN-17`), `D-143`, `TECH-DEBT.md`
    (`TD-027` ЗАКРЫТ 2026-12-22 + журнал, `debt_check.py --update`:
    активно 6, красный флаг `DB-04` остаётся), `plans/README.md`,
    `STATE.md`, `TODO.md`.
- Проверки: `go test ./internal/tui ./pkg/markdown ./pkg/ext
  ./internal/cmd -count=1` — PASS; `make tui-tmux-check` — 70/70;
  `make tui-pty-check`/`make cli-pty-check` — PASS; `GOOS=windows
  GOARCH=amd64 CGO_ENABLED=0 go build ./...` — exit 0.
- Остаток: недостижимое живьём (реальные Kitty/iTerm2, rich-рендер,
  внешний OAuth/браузер, Windows/WSL, реальная медленная SSH-линия,
  буфер обмена ОС) — `D-143` (пересмотр 2027-01-22), `OPEN-16`,
  `OPEN-14`; вопросы Автору — объём терминальных возможностей (`OPEN-16`)
  и объём вставки из буфера (`BUG-0081`). Push не выполнялся (`D-07`).
## 2026-12-22 [Вт] (AI-ассистент) <session-tls> — WE-0103 / PLAN-0097: `tls-insecure` (явное отключение проверки TLS для самоподписанного шлюза) (D-145, ADR-0042)

- Основание — указание Автора: «да, я хочу опцию вида tls-insecure (bool).
  По умолчанию false конечно. Это как раз тот случай — самоподписанный
  сертификат во внутренней VPN сети. Добавлять его в доверенные — нет
  смысла»; ранее — вопрос «Как отключить TLS? У нас есть для этого опция в
  models.yaml?». Проверка внешнего шлюза `https://192.168.194.183:8317/v1`
  (OpenAI-совместимый «CLI Proxy API», самоподписанный сертификат,
  модель `gpt-6.3-astra`).
- Сделано:
  - SPEC: `REQ-CFG-021` (новое), уточнения `REQ-LLM-015`/`REQ-SEC-024`,
    `SPEC-B`/`SPEC-D`/`SPEC-W`, `AC-CFG-11`, `TRACE-MAP.tsv`/`TRACE.tsv`;
  - ADR-0042, `D-145`, `PLAN-0097`, протокол `doc/ai/qa/0065.tls-insecure.md`;
  - `internal/config`: `Provider.TLSInsecure`, `Model.TLSInsecure`,
    `Resolved.TLSInsecure` (дизъюнкция провайдер ИЛИ модель),
    `ModelEntry.TLSInsecure` (`we models list --json`),
    `WizardOptions.ProviderTLSInsecure`/`TLSInsecure` (+`*Set`),
    menu source (`providerFieldKinds`/`modelFieldKinds`, get/set/reset/unset,
    choices), дерево `BuildMenuTree()`, мастер (`provider-tls-insecure`,
    `tls-insecure`), `split.go` (удаление явного `false` из YAML/JSON);
  - `internal/llm`: `ProviderSpec.TLSInsecure`, `NewClient` —
    `insecureTLSTransport` (клон транспорта с `InsecureSkipVerify`,
    сохраняет таймауты/прокси/`CheckRedirect`), `warnTLSInsecure`
    (однократный `warn` на адрес); передача `resolved.TLSInsecure` в
    `cmd/run.go`, `cmd/subagent.go`, `cmd/tui.go`, `cmd/ext_host.go`,
    `calibrate`;
  - `internal/cmd`: флаги `--tls-insecure`/`--provider-tls-insecure`
    (`models add|edit`, `models provider|model add|edit`), warning в
    `we doctor`, справка `help.go`;
  - тесты: `internal/config/tls_insecure_test.go`,
    `internal/llm/tls_insecure_test.go`,
    `internal/cmd/tls_insecure_test.go`,
    `internal/tui/tls_insecure_test.go`; адаптированы позиционные
    сценарии мастера (`flow_test.go`, `proxy_test.go`, `energy_test.go`,
    `setup_test.go`, `tui_test.go`, `write_scope_test.go`, `hints_test.go`,
    `default_model_test.go`, `config_interactive_test.go`,
    `internal/cmd/proxy_test.go`), счётчики листьев
    (`covspec.LeafCount` 269, `TemplateLeafCount` 64),
    `CONFIG-INVARIANT-AUDIT.tsv` (276 строк), tmux/PTY-скрипты
    (`scripts/tui-tmux-test.py`, `scripts/cli-pty-test.py`);
  - документация: `doc/manual/manual.ru.md`/`manual.en.md`,
    `doc/man/we.1`/`we.ru.1`, `make confdocs`, `make index`.
- Проверки: `go test ./...` — PASS; `make check` — все гейты PASS, кроме
  предсуществующего красного флага `DB-04` (`debt-check`: `TD-024`
  заблокирован, активный долг 7 > 3); `make tui-tmux-check` 67/67 PASS;
  `make cli-pty-check`, `make tui-pty-check`, `make e2e-matrix-check` PASS.
- Остаток: реальный `context-window` шлюза не определён (131072 по
  умолчанию мастера); `we doctor` не проверяет срок сертификата.

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — WE-0100 / PLAN-0095: динамическая подсказка `hide`/`expand` по назначенной комбинации (D-142, ADR-0041 §11)

- Основание — указание Автора: «При отображении hide прошу добавить
  подсказку Alt+Down (при условии, что назначена именно эта комбинация или
  отображением назначенной комбинации)». Ранее подсказка была статической
  (`Alt+Down`), а в обычном режиме линия `hide` выводилась без неё.
- Сделано:
  - `internal/tui/prompt_panel.go`: `promptPanelToggleLabel(label, hint)`,
    `promptPanelToggleHintText` (активные привязки `app.subagent.prompt`,
    fallback defaults), `formatKeyHint`/`keyHintToken` (`alt+down` →
    `Alt+Down`, `ctrl+shift+p` → `Ctrl+Shift+P`, `f1` → `F1`,
    `pageup` → `PageUp`; несколько — через `/`; пустой список —
    подсказка опускается);
  - `internal/tui/tui.go`: `hide` развёрнутой панели main несёт подсказку
    назначенной комбинации ВСЕГДА (и в обычном режиме, и при работе);
    `expand` нижней линейки редактора main — только при `busy` (обычный
    режим — обычная линейка, «пасхальное яйцо»); разделитель вкладки
    субагента — назначенная комбинация (если назначена);
  - тесты: новый `TestPromptPanelHintFollowsBinding` (default
    `Alt+Down`; переназначение `alt+g` → `Alt+G`, без stale `Alt+Down`;
    несколько `alt+g`/`ctrl+shift+g` → `Alt+G/Ctrl+Shift+G`; вкладка
    субагента; отключённое действие → пустая подсказка/голые метки, ключ
    не переключает, клик работает; формат комбинаций); адаптированы
    `TestMainPromptPanelToggleMouseAndLayout`, `TestSubagent*`,
    `thinking_tab_width_test`;
  - tmux `UI-072`: `─ hide  Alt+Down ─…` в обычном развёрнутом режиме и
    при работе (ранее ожидалась bare `hide` в idle); `UI-057` без
    изменений; прогон — 67/67 PASS (проверки параллельной сессии
    `UI-079..081` не относятся к задаче);
  - документация: `REQ-TUI-032/034/035/042` (уточнения), `SPEC-T`
    §2.1.4/§2.1.9 д/ж/§3.2, `SPEC-Q` `AC-TUI-04`, `TRACE-MAP.tsv`/
    `TRACE.tsv`, ADR-0041 §11, `D-142`, `PLAN-0095`, реестры,
    `TUI-CHECKS.tsv`, руководства RU/EN, man RU/EN, протокол
    `doc/ai/qa/0063.prompt-panel-dynamic-hint.md`.
- Проверки: `go test ./internal/tui ./internal/config ./internal/cmd
  -count=1` — PASS; `trace-check` — PASS (260 строк, `PASS=253`);
  `make check` — PASS, кроме предсуществующего красного флага
  `debt-check` (`TD-024`, `TECH-DEBT.md` не менялся).
- Остаток: динамические подсказки прочих статических подсказок футера
  (`Alt+W:close` и т.п.) — вне объёма. Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — WE-0099 / PLAN-0094: полоса прокрутки панели промптов (D-141, ADR-0041 §10)

- Основание — сообщение и уточнение Автора: «В окне промпта по
  Alt+Down НЕ работает прокрутка (ни колесом мыши, ни Ctrl+Up/Down)…
  Проверь историю чата, спецификацию. Реализуй»; «Точнее прокрутка
  возможно работает, но вот scroll bar не отображается»; «Причем
  отображение должно быть только в том случае, если не все сообщения
  помещаются». Проверено в tmux: прокрутка панели колесом
  (`\x1b[<64/65;x;yM`) и `Ctrl+Up/Down` (`\x1b[1;5A/B`) работает, но
  не имела видимого индикатора.
- Сделано:
  - `internal/tui/prompt_panel.go`: `promptPanelScrollbarLines` —
    трек `│` (`muted` темы) / бегунок `┃` (`accent`) в последнем
    столбце строк содержимого, геометрия бегунка через
    `scrollbarGlyph` (`REQ-TUI-041`), паддинг до `cols`, plain без ANSI;
  - `internal/tui/tui.go`: `appendPromptContent` — при переполнении
    (`total > viewport`) рендер содержимого шириной `cols−1` (текст не
    обрезается индикатором), полоса рисуется только если не все строки
    помещаются; пометка `promptStyled` для уже окрашенных строк; правило
    и цвета — как у остальных строк панели;
  - tests: `TestMainPromptPanelScrollbar` (полоса только при
    переполнении; ширина строк = `cols`; последний столбец `│`/`┃`;
    контигуальность бегунка; геометрия `REQ-TUI-041`; бегунок сверху при
    `scroll=0`, внизу при `Ctrl+End`, сдвиг колесом и `Ctrl+Down`; цвета
    `muted`/`accent`; plain без ANSI; исчезновение полосы после сокращения
    истории), `TestSubagentPromptPanelScrollbar` (короткое задание без
    полосы, длинное — с полосой и движением бегунка);
  - tmux `UI-072`: проверки отсутствия полосы при 2 коротких промптах,
    наличия полосы при длинном третьем, бегунок сверху/внизу, сдвиг
    `Ctrl+Down` (`\x1b[1;5B`) и колесом (`\x1b[<65/64;…M`); 67/67 PASS;
  - документация: `REQ-TUI-035`/`REQ-TUI-042` (уточнения), `SPEC-T`
    §2.1.9 д/ж, `SPEC-Q` `AC-TUI-04`, `TRACE-MAP.tsv`/`TRACE.tsv`,
    ADR-0041 §10, `D-141`, `PLAN-0094`, реестры, `TUI-CHECKS.tsv`,
    руководства RU/EN, man RU/EN, протокол
    `doc/ai/qa/0062.prompt-panel-scrollbar.md`.
- Проверки: `go test ./internal/tui ./internal/config ./internal/cmd
  -count=1` — PASS; `python3 scripts/tui-tmux-test.py --bin bin/we
  --out build/tui-tmux --no-compare-pi` — 67/67 PASS; `trace-check` —
  PASS (260 строк); `make check` — PASS, кроме предсуществующего
  красного флага `debt-check` (`TD-024`, `TECH-DEBT.md` не менялся).
- Остаток: перетаскивание/клик по полосе прокрутки панели, индикатор
  позиции в заголовке, поиск/копирование — вне объёма. Push не
  выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-bug0080> — BUG-0080: разбор сессии `20261222-094` — не дефект (локальная отмена хода `Esc` → `app.interrupt`); предложение по формулировкам

- Основание — сообщение Автора: «Что случилось в этой сессии? Похоже мы
  не прошли испытание и это BUG. Создай субагента и дай ему поручение
  разобраться (завести BUG и закрыть)».
- Разобраны: `~/.we/sessions/20261222-094904-293887f8cf3f.jsonl` (ход 1 —
  `completed`, 336 шагов, 383 вызова, 4 окна, 1 ч 34 мин 35 с; ход 2 —
  `user_aborted`, 76 шагов, 78 вызовов, 1 окно, 3 ч 21 мин 35 с),
  `~/.we/audit/audit.jsonl`, снимки `~/.we/snapshots/*/meta.json`,
  `git log`.
- Факты: идентификатор сессии и `header.created` (`09:49:04Z`)
  присваиваются при первом сохранении файла
  (`internal/session/store.go:67-70`, `internal/tui/tui.go:366`), т.е. в
  конце первого хода; арифметика `duration_ms` сходится с `git log`
  (старт хода 1 — 08:14:29Z, перед ним `HEAD 3579238` 08:13:30Z) и с
  аудитом (первый субагент хода 2 — 10:25:46Z, расчётный старт хода 2 —
  10:25:18Z). Ход 2 — семь последовательных субагентских прогонов
  (4 м 51 с … 34 м 9 с); последний — TD-027 (`agent` в строке 825,
  аудит 13:41:56.520Z → 13:46:51.959Z `decision=error code=error`).
  Зависания и таймаута нет: от последнего tool call субагента до отмены
  10 с при бюджете 90 с, `TimeoutError` не возникал.
- Вывод: `context.Canceled` мог прийти только от `s.execCancel()` из
  `app.interrupt` (Esc) при `s.busy` (`internal/tui/editor.go:1351-1362`);
  `execCtx` — дочерний от `context.Background()`
  (`internal/cmd/cmd.go:150`), остальные вызовы `execCancel()`
  (`tui.go:1482-1484`, `tui.go:1972-1974`) не сохраняют `run-outcome`.
  `we` отработал по контракту: `user_aborted`
  (`internal/core/outcome.go:70-72`),
  `Retryable(context.Canceled)=false` (`internal/llm/retry.go:170-172`),
  частичный результат и `run-outcome` сохранены (`tui.go:1619-1642`),
  статус субагента `aborted` (`internal/cmd/subagent.go:305-313`).
  **Не дефект**; код, тесты и SPEC не менялись.
- Смежные расхождения (вынесены на решение Автора, §5.3 BUG-0080): сырой
  текст `tool_result` отменённого субагента (`subagent error: llm: read
  stream: context canceled`; в pi 1.10.0 — `Operation aborted`); аудит
  отменённого субагента `decision=error code=error` вместо
  `code=aborted`; `run-outcome.error` — транспортный текст, потому что
  `runLoop` проверяет только `DeadlineExceeded`
  (`internal/core/agent.go:460-465`) и делает лишний запрос с отменённым
  контекстом (`steps` 76 вместо 75).
- Проверки: `gofmt -l -s internal pkg cmd tools` — пусто; `go test
  ./internal/llm ./internal/core ./internal/cmd ./internal/tui -count=1`
  — PASS; `make blanklines-check commands-check command-map-check
  docs-i18n-check trace-check confdocs-check code-docrefs man-check
  readme-check index-check parity` — PASS; `debt_check.py` — прежний
  красный флаг `DB-04` (`TD-024`), не замолчан. Артефакты:
  `build/bugs/0080/*` (вне git). Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — WE-0098 / PLAN-0093: подсказка `expand` только при работе, прокрутка и нумерация панели промптов (D-140, ADR-0041 §9)

- Основание — уточнения Автора: `expand  Alt+Down` на вкладке main
  показывать ТОЛЬКО пока агент работает (в обычном режиме — скрытое
  «пасхальное яйцо», чтобы не шокировать pi-пользователей); окно промптов
  во всех режимах должно прокручиваться (по умолчанию — «с чего начался
  чат», до конца всей истории); нумерация `--- N ---` при количестве
  промптов больше одного (единственный промпт — без номера); «покрой
  функцию достаточным количеством тестов и условий».
- Сделано:
  - `internal/tui/prompt_panel.go`: метки `expand`/`hide`/`prompt` и
    `promptPanelToggleLabel(label, working)` (подсказка `Alt+Down` только
    при работе на main; субагент — всегда), `promptPanel` расширен полями
    `scroll`/`viewport`/`total` (`maxScroll`/`scrollBy`/`window`),
    `promptPanelHistoryLines` (нумерация `--- N ---` при >1 промптах,
    маркер `> `, продолжения с отступом 2), `activePromptPanel`,
    `scrollPromptPanelAction` (Up/Down, PageUp/PageDown,
    Shift+PageUp/PageDown, Ctrl+Up/Down, Ctrl+Home/End), сброс прокрутки
    при разворачивании; усечение `… +N more lines`/хвост удалено;
  - `internal/tui/tui.go`: нижняя линейка редактора main — обычная в
    обычном режиме ввода, `─ expand  Alt+Down ─…` только при `s.busy`;
    развёрнутая панель `─ prompt ─…`/`─ hide ─…` (при работе
    `─ hide  Alt+Down ─…`); окно прокрутки для main и вкладки субагента;
  - `internal/tui/editor.go`: маршрутизация клавиш прокрутки и колеса
    мыши в развёрнутую панель (main и наблюдение), при свёрнутой панели
    поведение транскрипта сохранено; ввод/editing-действия при
    развёрнутой панели по-прежнему игнорируются;
  - `internal/tui/subagent.go`: `subagentPromptContentLines` через общий
    рендерер истории (единственный промпт без нумерации, прокрутка);
  - тесты: `TestMainPromptPanelToggleMouseAndLayout` (idle/busy-метки,
    «пасхальное яйцо»), `TestMainPromptHistorySourceAndNumbering`
    (извлечение, маска, `(no prompts)`, нумерация >1), новые
    `TestMainPromptPanelScrolling` и `TestSubagentPromptPanelScrolling`
    (вид по умолчанию с начала, все клавиши, зажимы сверху/снизу, колесо,
    сброс при сворачивании/разворачивании, независимость от транскрипта,
    черновик), адаптированы `TestSubagent*` и goldens (обычная нижняя
    линейка в idle);
  - tmux: `UI-072` переписан (обычные линейки в idle, «пасхальное яйцо»,
    `expand  Alt+Down`/`hide  Alt+Down` только при работе, нумерация
    `--- 1 ---`/`--- 2 ---`, прокрутка `Down`/`PageUp`/`PageDown`/
    `Ctrl+Home`/`Ctrl+End`, третий длинный промпт), `is_rule_line`
    принимает обычные и hinted-метки; `UI-057` без изменений;
  - документация: `REQ-TUI-035`/`REQ-TUI-042` (уточнения), `SPEC-T`
    §2.1.4/§2.1.9 д/ж/§3.2, `SPEC-Q` `AC-TUI-04`, `TRACE-MAP.tsv`/
    `TRACE.tsv`, ADR-0041 §9, `D-140`, PLAN-0093 (`WE-0098`), реестры,
    руководства RU/EN и man RU/EN, `TUI-CHECKS.tsv`, протокол
    `doc/ai/qa/0084.prompt-panel-scroll.md`.
- Проверки: `go test ./internal/tui ./internal/config ./internal/cmd
  -count=1` — PASS; tmux-харнесс — 67/67 PASS (`UI-072`, `UI-057` и
  др.); `go run ./tools/spectrace -root . -check` — PASS (260 строк);
  `make check` — PASS, кроме предсуществующего красного флага
  `debt-check` (`TD-024`, `TECH-DEBT.md` не менялся).
- Остаток: индикатор/полоса прокрутки внутри панели, копирование и поиск
  по истории промптов, персистентность состояния, `regular`-режим — вне
  объёма (PLAN-0093 §4). Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-cfg> — WE-0094 / TD-028 / PLAN-0090, срезы S5–S6: тесты/QA, документация, закрытие `INV-CFG-002`

- Основание — решения Автора `D-130` (PLAN-0090, §6.6 S5, §6.7 S6):
  доказать и закрыть `INV-CFG-002` (доступность всех опций
  конфигурации через CLI и TUI).
- Сделано:
  - `/models provider|model` в TUI: `appletOperations["models"]` и ветка
    `runConfigBranch(BranchModels, …)` в `runAppletOperation`
    (`internal/cmd/config_files.go`), `modelsAppletOperations` +
    маршрутизация в `handleFileCommand`/`runTUIConfigAction`
    (`internal/tui/config_menu.go`), общий `withAddressedPathFlag` для
    `mcp`/`models` (`--path` адресованного файла), автодополнение групп
    `provider`/`model` и под-команд (`list|add|edit|remove`, для `model`
    также `default`); тесты `TestAppletOperationRouting`,
    `TestCommandMapTUIOperationParity`, `TestConfigCoverageTUIOperations`;
  - tmux `UI-073..UI-078` (`scripts/tui-tmux-test.py`,
    `doc/ai/qa/TUI-CHECKS.tsv`): `/config redaction <TAB>` → `markers.prefix`
    (запись/чтение/`unset`, сегментная форма), шаблоны `/models providers
    <TAB>` и группы `provider|model`, `/redaction projects.<ws>.policy` и
    дерево, retired-hint `/config models` без записи, проектные
    `--path`/`--scope project`, `/mcp enable|disable|expose` и
    `/permissions mode`; `make tui-tmux-check` — 67 PASS / 0 FAIL;
  - PTY: `config_option_accessibility_check` (`scripts/cli-pty-test.py` —
    retired-hint, `--path`, `redaction.markers.*`,
    `projects.<ws>.policy`, `mcp --scope project`) и шаги
    `scripts/tui-pty-test.py`; `make cli-pty-check tui-pty-check` — PASS;
  - протокол `doc/ai/qa/0061.config-option-accessibility.md`;
    `doc/ai/qa/0050.config-invariant-audit.md` — статус ВЫПОЛНЕНО, §5a.5;
    `TUI-DISCOVERABILITY-MATRIX.tsv` — `DISC-19..23` (`DISC-12..17`
    остаются PASS);
  - документация RU/EN: `enabledModels` (входной pi-алиас `models`) в
    руководствах и man, пример `we help models` (`internal/cmd/help.go`,
    manual RU/EN);
  - трассировка и реестр: `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv`
    (`INV-CFG-002` → PASS), PLAN-0090 и `plans/README.md` — ВЫПОЛНЕНО,
    `TD-028` ЗАКРЫТ 2026-12-22 с доказательством, `debt_check.py --update`
    (активный долг 7, красный флаг `DB-04` остаётся: `TD-024`
    заблокирован, 7 > 3), `STATE.md`, `TODO.md`.
- Гейты: `make config-coverage-check` PASS (274 строки),
  `make command-map-check` PASS, `make config-matrix-check` PASS,
  `make trace-check` PASS, `make tui-tmux-check` 67/67 PASS,
  `make cli-pty-check tui-pty-check` PASS, `make check` — PASS кроме
  ожидаемого `debt-check` (`DB-04`).
- Уроки для `ai-rnd` (обобщаемые): (1) инвариант «каждая опция доступна
  командой» проверяется только живым гейтом-перебором схемы (листья ×
  поверхности × автодополнение), ручной аудит устаревает за один срез;
  (2) документация «CLI-only» под-команд и паритет операций должны быть
  одним источником (гейт сверяет множества CLI ↔ дерево ↔ TUI, иначе
  нормативное дерево расходится с реализацией); (3) tmux-чеки должны
  снимать скроллбар-колонку (`┃│`) при сравнении строк — иначе проверки
  ломаются на «широком» экране.

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — WE-0097 / PLAN-0092, срезы S2–S4: панель промптов сессии на вкладке main и подсказка `Alt+Down` (D-139, ADR-0041)

- Основание — указания Автора (см. `D-139`, ADR-0041): та же панель
  промптов, что у вкладок субагентов, на вкладке main — все промпты,
  введённые в текущей сессии; переключение `Alt+Down` или кликом по
  `expand`/`hide`; `Alt+Down` отображать после `hide`/`expand` как
  подсказку горячей клавиши; унифицировать код панели main и вкладок
  субагентов.
- Сделано:
  - `internal/tui/prompt_panel.go` (новый): единый компонент панели
    промптов — `promptPanel` (`expanded`/`ruleRow`), метки
    `expand  Alt+Down`/`hide  Alt+Down`/`prompt`, `promptPanelRuleLine`,
    `promptPanelWrapLines`, `mainPromptPanelContentLines` (хронологически,
    маркер `> `, продолжения с отступом 2 пробела, `(no prompts)`, хвост +
    `… +N more lines`), `extractUserPrompts` (пропуск `tool_result` и
    синтетических промптов), `recordPrompt`/`syncPromptHistory`
    (redaction-маска), `resetMainPromptPanel`, `togglePromptPanel`,
    `mainPromptPanelActive`, `editorModalOpen`, `activePromptRuleRow`;
  - `internal/tui/tui.go`: единый слот панели в области редактора
    (main — история промптов, вкладка субагента — промпт задания),
    нижняя линейка редактора main с меткой `─ expand  Alt+Down ─…` и
    hit-row, нижняя линия развёрнутой панели `─ hide  Alt+Down ─…`,
    подавление completion, запись промптов при отправке и при
    `EventUserMessage` (очереди — только при фактической отправке),
    `shell output`/`/template`-развёртки не записываются,
    восстановление истории из `InitialSession`;
  - `internal/tui/editor.go`: `app.subagent.prompt` →
    `togglePromptPanel`, клик по активной линии-переключателю, при
    развёрнутой панели main ввод текста и editing-действия игнорируются
    (черновик сохраняется), app/scroll-действия работают;
  - `internal/tui/commands.go`/`session_picker.go`: сброс панели и
    пересинхронизация истории промптов при `/new`, `/resume`, `/import`,
    `/fork`, `/tree` (и удалении текущей сессии);
  - `internal/tui/subagent.go`: панель субагента переведена на общие
    хелперы/метки с подсказкой `Alt+Down`;
  - `internal/config/keybindings.go`: описание `app.subagent.prompt` —
    `toggle prompt panel (alt+down)`;
  - тесты: `TestMainPromptPanelToggleMouseAndLayout`,
    `TestMainPromptHistorySourceAndOverflow` (`prompt_panel_test.go`),
    адаптированы `TestSubagent*`, `TestGoldenFrames` (goldens),
    `TestThinkingTabRowDoesNotSpillOntoRuleRow`,
    `TestSubagentSeparatorSurvivesTabIndentedThinking`,
    `TestRenderRawAdaptsToResize`, `TestCompactLayout40x10`;
  - tmux: `UI-072` (новый, main-панель), `UI-057` (подсказка
    `Alt+Down`), `scripts/tui-tmux-test.py` (`is_rule_line`/`rule_rows`),
    `doc/ai/qa/TUI-CHECKS.tsv`, скил `we-tui-testing` (`UI-001..072`);
  - документация: `doc/manual/manual.{ru,en}.md` (main-панель и метки с
    `Alt+Down`), `doc/man/we.{1,ru.1}`; `TRACE-MAP.tsv`/`TRACE.tsv`
    (`REQ-TUI-035`/`REQ-TUI-042` → PASS), ADR-0041 §8, `D-139`,
    PLAN-0092 (ВЫПОЛНЕНО), реестры, протокол
    `doc/ai/qa/0060.main-prompt-panel.md`.
- Проверки: `go test ./internal/tui ./internal/config ./internal/cmd
  -count=1` — PASS; tmux-харнесс
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux
  --no-compare-pi` — 61/61 PASS (`UI-072`, `UI-057`, `UI-010`, `UI-047`
  и др.); `make check` — PASS.
- Остаток: прокрутка/поиск/копирование внутри панели, персистентность
  состояния панели, `regular`-режим — вне объёма (PLAN-0092 §4). Push не
  выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — WE-0097 / PLAN-0092, срез S1: панель промптов сессии на вкладке main — спецификация и решение (D-139, ADR-0041)

- Основание — указания Автора 2026-12-22: на вкладке main нужна та же
  панель промптов, что у вкладок субагентов (`hide`/`expand`, мышь или
  `Alt+Down`), показывающая все промпты, введённые в данной сессии;
  унифицировать код отображения основной формы агента и вкладок
  субагентов; `Alt+Down` отображать после `hide`/`show` как подсказку
  горячей клавиши по аналогии с другими подсказками.
- Сделано (только спецификация/решение; реализация — S2–S4 впереди):
  - `doc/SPEC/SPEC.md`: новое `REQ-TUI-042 (MUST)` — панель промптов
    сессии на вкладке main (история пользовательских промптов,
    хронологически, маркер `> `, маскирование/санитизация, `(no prompts)`,
    хвост + `… +N more lines`, `Alt+Down`/клик, состояние в пределах
    TUI-сессии, сброс на `/new`/`/resume`/`/import`/`/fork`/`/tree`, ввод
    при развёрнутой панели не принимается, оверлеи скрывают панель и
    метку); уточнения `REQ-TUI-032/034/035` (подсказка `Alt+Down` в
    метках `expand`/`hide`, единый компонент, main-панель);
  - `doc/SPEC/SPEC-T-tui-pi-parity.md`: §1.4/§7 диапазон
    `REQ-TUI-001..042`; §2.1.4 (нижняя линейка редактора main несёт
    `expand  Alt+Down`); §2.1.9 а/д (метки `expand  Alt+Down`/
    `hide  Alt+Down`, единый компонент), новый §2.1.9 ж (панель промптов
    сессии на main); §3.2 (действие `app.subagent.prompt` на обеих
    вкладках, клик по нижней линии);
  - `doc/SPEC/SPEC-Q-acceptance.md`: `AC-TUI-04` дополнен панелью промптов
    main и подсказкой `Alt+Down` (`TestMainPromptPanel*`, tmux `UI-072`),
    `AC-TUI-01` — диапазон и упоминание панели; `SPEC-H` — диапазон;
  - `doc/SPEC/TRACE-MAP.tsv`: `REQ-TUI-035` → `PARTIAL` (не реализована
    подсказка `Alt+Down` и единый компонент), новая строка
    `REQ-TUI-042` → `PLANNED`; `doc/SPEC/TRACE.tsv` пересобран
    (`spectrace -write`, 260 строк);
  - `doc/ai/adr/0041-unified-prompt-panel.md` (новый ADR: единый
    компонент панели, слот «область редактора», `app.subagent.prompt`
    без переименования, альтернативы/риски), `doc/ai/adr/README.md`;
  - `doc/ai/quality/DECISIONS.md`: `D-139`;
  - `doc/ai/plans/0092.plan-main-prompt-panel.md` (S1 выполнен, S2–S4 в
    очереди), `doc/ai/plans/README.md`;
  - `.agents/skills/we-tui-testing/SKILL.md`: диапазон
    `REQ-TUI-001..042`; `doc/ai/index/{DOCS,PACKAGES}.txt` — `make index`.
- Проверки: `make trace-check scaffold-check glossary-check
  docs-i18n-check blanklines-check arch-check code-docrefs man-check
  commands-check confdocs-check parity idea-check secdev-check sast-gate`
  — PASS; `go run ./tools/indexmaps -root .` — ok.
- Остаток: реализация S2–S4 (единый компонент, подсказка `Alt+Down`,
  unit/tmux `UI-072`, руководства RU/EN/man, `AGENT-LOG`/`STATE` итог).
  Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-s4> — TD-028 / PLAN-0090, срез S4: гейт покрытия конфигурации и живая матрица (D-130 §5.4–5.5)

- Объём (только S4; S5–S6 не затрагивались: tmux/PTY/QA-протокол,
  `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv` (`INV-CFG-002`), закрытие
  `TD-028` и документация RU/EN — впереди; коммит/пуш — оркестратор):
  - новый гейт `make config-coverage-check` (в `.PHONY`, в зависимостях
    `check`, доступен отдельно): Go-тесты `TestConfigCoverage*` в
    `internal/config`, `internal/cmd`, `internal/tui` + верификатор
    `tools/configcoverage`; общая спецификация гейта — пакет
    `tools/configcoverage/covspec` (whitelist `W-REQ-14`, экземпляры
    шаблонов, список операций общего слоя CLI-апплетов, probe-значения
    записи);
  - что перебирает гейт: все 267 листьев (`BuildMenuTree` 266 +
    `redaction.yaml:projects.<workspace>.policy`) — чтение/запись/сброс в
    `MenuSource`, CLI (`we <branch> <path>`) и TUI (`/<branch> <path>`);
    проектные аналоги `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml`
    (все листья через `--path FILE`/`--scope project [--project <ws>]`,
    `.we/permissions.yaml` — read-only, командами не пишется); все 46
    операций дерева (включая `mcp:enable|disable|expose|probe|call|
    login|logout`, `permissions:mode`; операции апплетов доходят в TUI до
    `Options.AppletOperation`, redaction-операции — через живой flow);
    TAB-цепочка root → … → исполняемый лист (древовидные сегменты и
    точечные продолжения, без литеральных `<name>`/`<id>`/`<provider>`/
    `<workspace>`/`rules[]`), исполняемость предложенных значений и
    `unset <TAB>`; паритет множеств операций CLI ↔ дерево ↔
    `fileCommandSpecs`/`configHostOps`/`builtinApplets`; реестр TUI-команд
    содержит все 8 файловых команд и документирует операции дерева;
  - whitelist — строго `W-REQ-14` (26 листьев: `models:last-model`,
    `models:default-ref`, `models:providers.<name>.api`,
    `mcp:servers.<name>.url|command`, `auth:entries.<provider>.type`,
    `trust:decisions.<workspace>.updated`, `config:telemetry` (только
    `false`/сброс), `permissions:version`, `trust:version`, 16 полей правил
    permissions) + read-only строка `.we/permissions.yaml`; неизвестное
    исключение/устаревшая запись/недостижимый лист/тупиковая подсказка —
    FAIL;
  - живая матрица `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` переснята
    гейтом (перегенерация `tools/configcoverage -write` идемпотентна):
    274 строки, все `PASS`/`PASS-OP`/`PASS-RO` (было 148 `FAIL`),
    `TUI_автодополнение` = `OK`, ограниченные строки цитируют `W-REQ-14`,
    агрегатные строки проектных аналогов обновлены (`config.yaml` — 135
    листьев); `CONFIG-SURFACE.tsv` остаётся исторической;
    `command-map-check` сохранён (отклонение `get`/`set`-глаголов);
  - исправлены остатки S1–S3, найденные гейтом (`internal/tui/
    config_menu.go`): `unsetLeafItems` строил `MenuSource` заново и читал
    пользовательский файл вместо адресованного — `/mcp --scope project
    unset <TAB>`, `/mcp --path FILE unset <TAB>`, `/models --path ...
    unset <TAB>` не давали экземпляров шаблонов целевого файла (теперь
    база адресованного файла передаётся; литеральный шаблон
    `mcp:servers.<name>.*` в проектном файле закрыт, строка `mcp.yaml
    (project .we/mcp.yaml)` — `PASS`); завершение значения ключевого
    действия `/keys <action> <TAB>` предлагало имена действий (исполнение
    — ошибка «unknown key», тупик `REQ-TUI-037`) — теперь `default|
    disable` (`configChoiceItems`), оба исполняются;
  - остаточная находка (не пробел доступности; S5–S6): `W-TREE-TUI`
    перечисляет для `/models` CLI-only под-операции `provider | model`
    (как `W-TREE-CLI` и таблица паритета §6), но TUI их не
    маршрутизирует (существовало до S1–S3; листья и операции дерева
    достижимы в обеих поверхностях) — решение «реализовать в TUI или
    уточнить `W-TREE-TUI`» за Автором/S6; `unset <TAB>` по контракту S1
    перечисляет и `W-REQ-14`-листья с отклоняемым сбросом (гейт допускает
    только точный whitelist).
- Правки кода: `internal/tui/config_menu.go`; `Makefile`
  (`config-coverage-check`, `.PHONY`, `check`).
- Новые файлы: `internal/config/coverage_test.go`,
  `internal/cmd/config_coverage_test.go`,
  `internal/tui/config_coverage_test.go`, `tools/configcoverage/`
  (`main.go`, `covspec/{doc.go,spec.go}`, README сгенерированы
  `make readme`).
- Документы: `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv` (переснята гейтом),
  `doc/ai/qa/0050.config-invariant-audit.md` §5a.4, `PLAN-0090` (статус:
  S1–S4 выполнены, S5–S6 впереди; §6.5 — сделано), `doc/ai/STATE.md`,
  этот журнал; `doc/ai/index` перегенерирован (`make index`).
- Прогоны: `gofmt -l -s internal pkg cmd tools` — пусто;
  `go test ./internal/config ./internal/cmd ./internal/tui ./internal/perm
  ./internal/idx ./tools/... -count=1` PASS;
  `make config-coverage-check command-map-check commands-check
  docs-i18n-check trace-check confdocs-check code-docrefs man-check
  readme-check index-check parity blanklines-check` PASS;
  `go vet ./internal/... ./pkg/... ./cmd/... ./tools/...` — чисто;
  `debt_check.py --check --root .` — `DB-04` (активный долг 8 > 3), как и
  ожидалось (не заглушалось).

## 2026-12-22 [Вт] (AI-ассистент) <session-s3> — TD-028 / PLAN-0090, срез S3: проектные аналоги конфигурации (D-130 §5.3)

- Объём (только S3; S4–S6 не затрагивались: гейта
  `make config-coverage-check`, tmux/QA-протокола и закрытия `TD-028` нет;
  коммит/пуш — оркестратор):
  - общая опция `--path FILE` для `config`/`models`/`mcp` в CLI и TUI,
    включая корень и интерактивное дерево (`we config --path
    .we/config.yaml [<path> [<value>]|unset|show|validate|reload]`, `we
    models --path .we/models.yaml ...`, `we mcp --path .we/mcp.yaml ...`;
    в TUI — `/config --path .we/config.yaml theme gost`, `/config --path
    .we/config.yaml` — дерево на этом файле); `we config --path FILE` без
    аргументов больше не падает (usage вне TTY, дерево на TTY);
    `MenuSource.mcpPath()` уважает `Service.Path` (ранее mcp-ветка всегда
    читала/писала `~/.we/mcp.yaml`);
  - `--scope project [--project <ws>]` для `mcp` (включая `edit`, пути
    `servers.<name>.*`, `list`, `probe/call/login/logout` и дерево):
    `we mcp --scope project add ...`, `we mcp --scope project
    servers.<name>.<field> [<value>]`, `we mcp edit <name> --scope
    project`; `--scope global` — пользовательский файл (по умолчанию),
    `--project <ws>` — workspace (по умолчанию текущий каталог),
    `--path FILE` приоритетнее `--scope`; разрешение файла —
    `config.MCPTargetPath`/`config.MCPConfig` (общие для CLI и TUI);
    mcp-апплет получил флаг `--path` во всех операциях;
  - `.we/permissions.yaml` — документированное read-only исключение
    (`W-REQ-14`): уточнено в SPEC-W, `we permissions --help`, man RU/EN,
    руководствах RU/EN; поведение не менялось (команды пишут
    пользовательский `permissions.yaml` по workspace, чтение —
    `permissions list --project <ws>`), тест закрепляет неизменность
    проектного файла;
  - TUI-автодополнение: `--path`/`--scope`/`--project` предлагаются в
    корне команд, значения дополняются (`--path` — проектные файлы и
    пути, `--scope` — `global|project`), дальнейшее дополнение путей идёт
    по адресованному файлу (`/mcp --scope project ` предлагает серверы
    проектного `.we/mcp.yaml`);
  - обновлены `W-REQ-14`/`W-REQ-15`, `W-TREE-CLI`/`W-TREE-TUI`,
    `internal/cmd/help.go`, `internal/tui/command_registry.go`, man RU/EN,
    руководства RU/EN; в `CONFIG-INVARIANT-AUDIT.tsv` обновлены строки
    проектных аналогов (`config.yaml`/`models.yaml` — `PASS`,
    `mcp.yaml` — `FAIL` из-за литерального шаблона `servers.<name>.*` (S4),
    `permissions.yaml` — `PASS-RO`); `QA-0050` §5a.3; статус плана
    0090 — S1–S3 выполнены.
- Правки кода: `internal/config` (`source_branches.go`: `MCPTargetPath`,
  `MCPConfig`, `mcpPath`, `mcpList` по адресованному файлу),
  `internal/cmd` (`config_files.go`, `config_branch.go`, `config.go`,
  `mcp.go`, `help.go`), `internal/tui` (`config_menu.go`, `tui.go`,
  `command_registry.go`), README `internal/config` и `internal/tui`.
- Тесты: `internal/config` (`TestMenuSourceMCPPathOverrideAndProjectScope`),
  `internal/cmd` (`TestConfigPathFlagProjectFile`,
  `TestModelsPathFlagProjectFile`, `TestMCPScopeProjectAndPathFlags`,
  `TestConfigTreeAddressesProjectFile`,
  `TestProjectPermissionsFileIsReadOnly`), `internal/tui`
  (`TestConfigPathFlagWritesProjectConfigFile`,
  `TestConfigPathFlagOpensTreeOnProjectFile`,
  `TestConfigPathFlagTreeBoundToProjectFile`,
  `TestModelsPathFlagWritesProjectModelsFile`,
  `TestMCPScopeProjectWritesProjectFile`,
  `TestMCPPathFlagWritesAddressedFile`,
  `TestFileCommandTargetCompletion`).
- Прогоны: `gofmt -l -s internal pkg cmd tools` — пусто;
  `go test ./internal/config ./internal/cmd ./internal/tui ./internal/perm
  -count=1` PASS; `make commands-check command-map-check docs-i18n-check
  trace-check confdocs-check code-docrefs man-check parity
  blanklines-check` PASS; `make index` (карты `doc/ai/index` сдвинулись
  из-за правок SPEC-W/manual/README), `make index-check` PASS;
  `debt_check.py --check` — `DB-04` (активный долг 8 > 3), как и
  ожидалось.

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — футер наблюдения субагента: `ctx:` сразу после `model:` (D-138)

- Повод — вопрос и указание Автора: «Не нужно ли на вкладке субагента
  ТОЖЕ показывать его ctx:? Субагент имеет свой Агент ведь?»;
  «Предлагаю после model: всегда отображать ctx: Давай зафиксируем такую
  форму футера в спецификации и реализуем».
- Факт: у субагента собственный агент (`internal/cmd/subagent.go` — свой
  `core.Run`, своя история, свой `context-window` модели субагента, своя
  компакция), его события `usage` приходят с `AgentID` и уже попадали в
  `handleSubagentEvent` (`internal/tui/subagent.go`), но футер наблюдения
  `ctx:` не показывал — заполненность контекста субагента не была видна
  нигде (в футере main `ctx:` — контекст main-агента).
- SPEC (сначала контракт): `SPEC-T` §2.1.9 — в общий словарь форматов
  добавлен `ctx:<used>%/<total>` (контекст **этого** агента, `total` —
  `context-window` модели субагента, fallback `128K`, `used` — последний
  запрос субагента без суммирования по шагам); §2.1.9 б — полный футер,
  строка 1: `sub:<id>  role:<роль>  model:<модель>  ctx:<used>%/<total>  status:<статус>  step:<N>/<M>  time:<время>`
  (`ctx:` MUST идти сразу после `model:` и присутствовать всегда; порядок
  опускания `time:` → `step:` → `role:` не изменён); компактный футер:
  `sub:<id> <роль> <статус> ctx:<used>%/<total> <rate>tok/s RXtok:<out> TXtok:<in>`
  (`ctx:` после `<статус>` всегда, метрики опускаются с конца);
  `REQ-TUI-032` п.2 и `AC-TUI-04` обновлены; ADR-0026 §9, `D-138`.
- Код (`internal/tui/subagent.go`, минимальный дифф): `subagentState`
  получил `liveUsage`/`liveContext`; `noteUsage` считает заполненность тем
  же `contextFillTokens` (дельта кумулятивного usage = один вызов), что и
  футер main (`REQ-TUI-029`); `subagentContextWindow` резолвит
  `SubagentInfo.Model` (`cfg.Resolve`, fallback `DefaultContextWindow`);
  `subagentContextText` форматирует `formatContextUsage`; `ctx:` вставлен
  в `fullObservationFooterLine1` (после `model:`, в обязательный набор и в
  ветку усечения `model:`) и в `compactObservationFooterLine` (после
  статуса). Футер main, пикер и порядок метрик не тронуты.
- Тесты: ДО правки ожидания `TestSubagentTabBarAndObservationFooter`
  падали на новой строке 1 (`sub:s1  role:helper  model:p/m  ctx:0.0%/128K  status:running  step:2/5  time:1:05`
  против прежней без `ctx:`), компактный футер 60 колонок не вмещал
  `TXtok:` — ожидания обновлены под новый контракт (ширина 80, `ctx:` в
  компактных кейсах); новый регресс-тест
  `internal/tui/subagent_ctx_test.go`
  (`TestSubagentObservationFooterCtxLiveAndFinal`): `ctx:` до первого
  usage, обновление по событиям `usage` (2.5%/200K → 4.5%/200K — дельта
  вызова, не сумма), независимость `ctx:` main (0.0%/128K), финальное
  значение после `subagent_end`, обязательность `ctx:` при узкой ширине,
  fallback `128K` для модели без `context-window`. ПОСЛЕ:
  `go test ./internal/tui/ -run 'TestSubagent|TestMetricOrder'` — ok,
  `go test ./internal/... ./pkg/...` — ok.
- tmux: `UI-047` дополнен проверкой `  model:mock/m1  ctx:` на строке 1
  футера наблюдения; `scripts/tui-tmux-test.py` (60 checks) — `ok`
  (`build/tui-tmux/UI-047.txt`).
- Документация: руководства RU/EN (`doc/manual/manual.ru.md`,
  `manual.en.md`) — `ctx:` в описании футера наблюдения; `doc/ai/STATE.md`,
  `doc/ai/quality/DECISIONS.md` (`D-138`), ADR-0026 §9.
- Гейты: `make trace-check`, `arch-check`, `code-docrefs`,
  `blanklines-check` (575 files), `sast-gate`, `secdev-check`,
  `safe-go-scan` (errors=0), `index-test`, `idea-check`,
  `config-matrix-check`, `textual-toolcall-check`, `docs-i18n-check`,
  `man-check`, `glossary-check`, `commands-check`, `parity`,
  `scaffold-check`, `scripts-check`, `confdocs-check` — PASS; `make check`
  целиком — код 2 на предсуществующем красном флаге `DB-04` в
  `debt-check` (`TD-024` заблокирован, активный долг 8 > 3; к правке
  отношения не имеет); `trace-check` — 1 предсуществующий `FAIL`
  (`INV-CFG-002`, `TD-028`).
- Вне области правки (зафиксировано, не исправлялось):
  `make tui-pty-check` в рабочем дереве падает (`FAIL: /help not
  rendered`) из-за чужих незакоммиченных правок (`internal/cmd/help.go`,
  `internal/tui/command_registry.go` и др.); проверено на чистом
  `git worktree` HEAD `65a62f7` + только эта правка (`internal/tui/subagent*.go`)
  — `tui-pty-check: ok`.
- Коммит: только файлы этой правки; в общих файлах (`TUI-CHECKS.tsv`,
  `scripts/tui-tmux-test.py`) закоммичен только мой хунк, остальные
  незакоммиченные правки (TD-028 S2, 69→68) оставлены в дереве как есть.
  Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <session-s2> — TD-028 / PLAN-0090, срез S2: командные поверхности (D-130 §5.1, §5.2, §5.5)

- Объём (только S2; S3–S6 не затрагивались; коммит/пуш — оркестратор):
  - `config:models` снят с дерева, `configScalarKeys`, листьев и
    авто-дополнения (pi-алиас `enabledModels`, `D-130` §5.1): `Config.Normalize`
    сливает `models` в `enabledModels` при загрузке и нормализует при записи
    (файл больше не хранит оба ключа); `we config models` / `/config models`
    остаются retired-hint без исполнения (`D-99`); дерево `config` — 68
    дочерних узлов (было 69, обновлены тесты и PTY/tmux-проверки).
  - `redaction.yaml` адресуется путём `projects.<workspace>.policy`
    (`D-130` §5.2, вариант A): ветка `redaction` в `config.BranchFiles` +
    `MenuSource.Get/Set/Unset/Choices`; `Unset` удаляет запись и удаляет
    файл при пустом store; `BuildRedactionMenuTree` (существующие workspace
    + текущий) и корень команды открывает дерево на TTY/TUI (`W-REQ-02`);
    операции `status|policy|reset|preview` сохранены; `we redaction markers`
    и `style` — ошибка с подсказкой `use: we config redaction.markers.*`;
    9 листьев `config.yaml:redaction.*` остались за командой `config`.
  - TUI/CLI-паритет операций (`D-130` §5.5): `mcp:enable|disable|expose|
    probe|call|login|logout` и `permissions:mode` добавлены в
    `BuildMenuTree`; TUI маршрутизирует их через `Options.AppletOperation`
    в общую реализацию CLI-апплетов; `make command-map-check` сверяет
    множества операций CLI ↔ дерево ↔ TUI и маршрутизацию.
  - `doc/ai/qa/CONFIG-SURFACE.tsv` помечена исторической (строка-пометка),
    живая матрица `CONFIG-INVARIANT-AUDIT.tsv` обновлена по трём строкам;
    `QA-0050` — раздел 5a; `INV-CFG-002` в `TRACE-MAP.tsv` остаётся
    `FAIL` до S4 (гейт покрытия и проектные аналоги).
- Правки кода: `pkg/menu/tree.go` (идентификатор узла может быть
  абсолютным путём — ключ workspace `redaction.yaml`), `internal/config`
  (`tree.go`, `source.go`, `redaction_policy.go`, `models.go`),
  `internal/cmd` (`config_files.go`, `config_branch.go`, `config_tree.go`,
  `redaction.go`, `help.go`, `tui.go`), `internal/tui` (`config_menu.go`,
  `command_registry.go`, `interface.go`), README `internal/config`.
- Тесты: `internal/config` (`TestModelsAliasMergedOnLoadAndNormalizedOnWrite`,
  `TestRedactionPathGrammarTreeAndStore`, `TestBuildMenuTreeSchemaSurface`),
  `internal/cmd` (`TestRedactionFilePathGrammarCLI`,
  `TestRedactionTreeInteractive`, `TestCommandMapOperationParity`),
  `internal/tui` (`TestRedactionFilePathGrammarTUI`,
  `TestConfigModelsAliasRetiredHint`, `TestCommandMapTUIOperationParity`),
  `pkg/menu` (`TestTreeAllowsAbsolutePathSegmentIDs`).
- Прогоны: `go test ./internal/config ./internal/cmd ./internal/tui -count=1`
  PASS; `go test ./... -count=1` PASS (включая `e2e` `TestE2EMatrix`);
  `make commands-check command-map-check docs-i18n-check trace-check
  confdocs-check code-docrefs man-check readme-check parity
  blanklines-check` PASS; `make secdev-check` PASS;
  `debt_check.py --check` — `DB-04` red flag (активный долг 8 > 3) как и
  ожидалось.

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — пикер субагентов: раскладка панели и клавиатура в TUI (BUG-0077, BUG-0078); глоссарий, руководство, SPEC

- Повод — сообщение Автора: «Что такое Picker для субагентов? Предлагаю
  внести в Глоссарий ... При открытии Пикера субагентов я не могу его
  закрыть, не могу ничего ввести, вижу не корректную раскладку TUI».
- Аномалии воспроизведены в tmux (80x24 и 60x20, mock Anthropic LLM,
  два параллельных субагента): (1) на 60x20 элемент пикера переносился
  редактором — `→ s1 helper ... TXtok:0` + осиротевшая строка `dep…`;
  (2) заголовок `subagents> ` без счётчика, ввод цифр/`0` игнорировался
  (подсказка обещает `type number or 0 cancel`), `Ctrl+C` не закрывал
  пикер (MUST `REQ-TUI-015`).
- Исправления (минимальный дифф, контракты/DTO не менялись):
  - `internal/tui/editor.go`: `pickerPanelWrap`/`pickerPanelItemWidth`
    (ширина строки панели = ширина переноса редактора `cols-1`),
    `subagentPickerPanelLines` (усечение до ширины области редактора +
    заголовок `subagents> <i>/<N>`), `pickerNumberKey` (цифры `1..9` —
    выбор по номеру, `0` — отмена), `handlePickerRawKey` (`Esc`/`Ctrl+C`
    закрывают, `0`..`9`), `handlePickerRawKeySeq` (`escape`/`ctrl+c`);
  - `internal/tui/session_picker.go`, `internal/tui/tree_picker.go`: те же
    границы ширины строк панели (sweep класса).
- Тесты: `TestSubagentPickerPanelLinesFitEditorWrap`,
  `TestSubagentPickerRawNumberAndCancelKeys`
  (`internal/tui/subagent_test.go`) — падали ДО (worktree HEAD `1e88335`),
  проходят ПОСЛЕ; tmux `UI-071` (`scripts/tui-tmux-test.py`,
  `doc/ai/qa/TUI-CHECKS.tsv`) — 80x24 (счётчик, цифра `2`, `0`, `Ctrl+C`,
  `2`+`Enter`, `Esc`) и 60x20 (одна строка на элемент, без переносов);
  на сборке до исправления `UI-071` FAIL.
- Прогоны: `go test ./internal/tui -count=1` PASS;
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux
  --no-compare-pi` — `ok (60 checks)`, `UI-047`/`UI-057`/`UI-058`/`UI-071`
  PASS; `make scripts-check scaffold-check man-check confdocs-check
  commands-check command-map-check docs-i18n-check glossary-check parity
  trace-check arch-check code-docrefs blanklines-check sast-gate
  secdev-check safe-go-scan index-test go-check idea-check
  config-matrix-check textual-toolcall-check fuzz-smoke` PASS.
- Документы: `doc/SPEC/SPEC.md` (`REQ-TUI-015`, `REQ-TUI-031`),
  `SPEC-T` §2.1.9 в, `TRACE-MAP.tsv` + `TRACE.tsv` (`make trace`),
  `doc/manual/manual.{ru,en}.md` (раздел «Пикер субагентов» / «The
  subagents picker»), `doc/GLOSSARY.md` («пикер (picker)», «пикер
  субагентов (subagent picker)»), `FAQ.md` (вопрос 18 RU/EN),
  `.agents/skills/we-tui-testing/SKILL.md` (диапазон `UI-001..071`),
  протокол `doc/ai/qa/0058.subagent-picker.md`, дефекты
  `doc/ai/bugs/0077.subagent-picker-panel-wrap.md`,
  `doc/ai/bugs/0078.subagent-picker-tui-keys.md`.
- Наблюдения по стенду (вне дефектов):
  - `make check` в этом дереве падает на `debt-check` ДО правок:
    `DB-04: RED FLAG: TD-024 заблокирован`, `активный долг 8 > 3`
    (реестр долга, `ai-rnd/tools/debt_check.py`) — не связано с задачей;
  - `make tui-pty-check` падает из длинного рабочего каталога
    (`/mnt/data/.../work/we`): строка 1 футера переносится, область
    транскрипта на строку меньше и `Commands:` уходит из кадра; те же
    сборки (и ДО, и ПОСЛЕ) из `/tmp` проходят — гейт зависит от длины
    пути cwd, отдельный дефект не заводился (сообщено Автору);
  - в `build/metric-order/stage/` оставался `.go`-файл прошлой сессии
    (каталог в `.gitignore`), из-за которого падали `go vet`/`go test
    ./...`; перенесён в `/tmp/we-leftover-metric-order-stage`
    (не удалён, `build/` вне git).
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — TD-028 S1: TUI-автодополнение вложенных и шаблонных листьев конфигурации (PLAN-0090)

- Срез S1 PLAN-0090 (`TD-028`, `INV-CFG-002`, `REQ-TUI-037`).
- `internal/tui/config_menu.go`: корневое автодополнение `/<branch>`
  предлагает полные относительные точечные пути листьев (85 вложенных +
  плоские), `unset <TAB>` покрывает вложенные; сегментная форма
  нормализуется в точечную (`redaction markers prefix` →
  `redaction.markers.prefix`) через `MenuSource.Get`; шаблонные листья
  (62) раскрываются в конкретные экземпляры (провайдеры/модели, MCP-
  серверы, провайдеры auth, trust-workspace, индексы правил), литеральные
  `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]` не предлагаются;
  неизвестные model/mcp-экземпляры не дают полей-тупиков.
- Тесты: `TestConfigNestedLeafCompletionDottedPath`,
  `TestConfigNestedLeafSegmentSetAndUnset`,
  `TestConfigUnsetNestedLeafCompletion`,
  `TestTemplateCompletionConcreteInstancesNoLiterals`,
  `TestTemplateSectionCompletionConcreteInstances`,
  `TestConfigCompletionChainReachesWorkingLeaf`,
  `TestAllOfferedLeafCompletionsAreExecutable`,
  `TestUnknownTemplateInstancesDoNotOfferDeadEnds`
  (`internal/tui/discoverability_test.go`).
- Проверки: `go test ./internal/tui ./internal/config ./pkg/menu
  -count=1` — PASS; гейты `blanklines-check commands-check
  command-map-check docs-i18n-check trace-check confdocs-check
  code-docrefs man-check readme-check parity` — PASS.
- PLAN-0090 — статус В РАБОТЕ (S1 выполнен); S2–S6 впереди. Push — не
  выполнялся субагентом (оркестратор).

## 2026-12-22 [Вт] (AI-ассистент) <session-tui> — BUG-0076 исправлен: `ctx:` в футере обновляется во время работы агента

- Указание Автора: «Я не вижу, что значение ctx: меняется на футере в
  процессе работы» — заведён `BUG-0076`
  (`doc/ai/bugs/0076.footer-ctx-not-updated-live.md`), приоритет P2.
- Первопричина: `contextEstimate()` (`internal/tui/tui.go:3072`) считал
  только символы `s.history`, а `s.history` заменяется лишь по завершении
  хода (`tui.go:1597,1607`); единственное live-событие о контексте
  `core.EventUsage` (`tui.go:1334`) обновляло только `liveUsage`
  (`cost:`), поэтому `ctx:` был заморожен на весь ход.
- Исправление (`internal/tui/tui.go`, контракты/DTO не менялись):
  поле `liveContext` — заполненность контекста последнего вызова
  провайдера в текущем ходе; `noteLiveUsage`/`contextFillTokens` берут
  дельту кумулятивного `core.EventUsage` (вход+выход одного вызова,
  fallback — дельта `TotalTokens`), поэтому шаги хода не суммируются;
  `contextEstimate()` в состоянии `busy` берёт `max(история, liveContext)`,
  в покое/`picker`/approval/redaction — только закоммиченную историю
  (поведение не изменилось); `liveContext` сбрасывается в `startExec` и
  `finishExec`.
- Регресс-тесты `internal/tui/footer_ctx_live_test.go`:
  `TestFooterCtxUpdatesWhileBusyFromUsageEvents` (ход с фейковым
  `Executor` и двумя `core.EventUsage`: `0.8%` → `3.9%` → `7.0%` в
  полном/компактном футере, fit-or-drop в 40 колонок, итог `7.0%/128K`
  после `finishExec`, `liveContext == 0`),
  `TestContextFillTokensUsesLatestCallDelta`,
  `TestFooterCtxIdleAndPromptStatesIgnoreLiveValue`. ДО фикса (worktree
  HEAD `82d1197`, `TestPre0076` на существующем API):
  `before=0.8%/128K step1=0.8%/128K step2=0.8%/128K`; ПОСЛЕ —
  `0.8%` → `3.9%` → `7.0%`.
- Документы: `REQ-TUI-029` (`doc/SPEC/SPEC.md`) и `SPEC-T` §2.1.6/§5.7 —
  `ctx:` = контекст последнего запроса, MUST обновляться по мере
  поступления usage во время работы; `TRACE-MAP.tsv`/`TRACE.tsv`
  (`make trace`); руководство RU/EN (`manual.{ru,en}.md`).
- Проверено: `go test ./internal/tui ./internal/core -count=1` PASS;
  `gofmt -l -s internal pkg cmd tools` — пусто; док-гейты PASS.
  Параллельные правки дерева (`internal/tui/config_menu.go`,
  `internal/tui/discoverability_test.go`, `agents/STATUS`,
  `doc/ai/index/PACKAGES.txt`, `doc/loop-prompt.md`) не тронуты.

## 2026-12-22 [Вт] (AI-ассистент) <session-docs> — FEATURES §7.2: колонка «Встроенный индекс кода/документов» (номинация `we idx`) в сравнении с другими агентами

- Указание Автора: «Мне кажется нужно в таблицу сравнения we с другими
  агентами в документе FEATURES.md/pdf добавить номинацию по функции
  `we idx`».
- `FEATURES.md` §7.2 (`возможности ядра`): добавлена колонка «Встроенный
  индекс кода/документов» (8-я, перед `LSP/план-режим`) во все 34 строки:
  `we` — `да` (`we idx`: AST-`sym`/`refs`, `docs`/`map`, автосвежий кэш;
  CLI + инструмент `idx` + MCP `we idx mcp`); pi/opencode/codewhale —
  `нет` (только ripgrep/fd/glob и LSP; по `doc/ai/research/0021.
  we-idx-vs-analogs.md`, 2026-12-22); Aider — `частично` (карта
  репозитория из его строки 7.2); остальные — `н/д` (в обзоре не
  проверялось). Под таблицей — примечание об источнике и `н/д`.
- §7.5 «Где `we` выделяется»: добавлен пункт о встроенном индексе
  рабочего пространства `we idx` против живых `grep`/`find`/`glob` + LSP
  у pi/opencode/codewhale. §7.6 п.3: `we idx` добавлен в перечень ниши
  `we`.
- `FEATURES.pdf` пересобран `make features-pdf` (20 стр., был 19);
  `FEATURES-SHA256` совпадает, `scripts/check-scaffold.sh` — layout ok.
- Проверки: `make scaffold-check docs-i18n-check glossary-check` PASS;
  параллельные правки дерева (`internal/tui/config_menu.go`,
  `doc/loop-prompt.md` в индексе) не тронуты и не коммитились.

## 2026-12-22 [Вт] (AI-ассистент) <session-docs> — переименование guide -> manual, `we idx` в FEATURES/глоссарии/FAQ, сравнение с аналогами, `ctx:` в футере

- Указания Автора: «Нет прослеживаемости имен guide -> manual. Думаю
  стоит все заменить на manual»; «Включает ли руководство пользователя
  работу с инструментом `we idx`? Если нет - нужно включить. Кроме того,
  включить этот инструмент в FEATURES.md/pdf т.к. это фактически
  "изюминка"»; «Нужно сравнить возможности `we idx` с аналогичными в pi,
  opencode, codewhale»; «"Индекс рабочего пространства" возможно стоит
  добавить в глоссарий и даже FAQ»; «Еще в FAQ я думаю стоит добавить
  первый вопрос: как начать работать... три варианта ответа как добавить
  доступ к облачной или локальной модели: а) через TUI и "мастер",
  б) через CLI команды, в) правкой models.yaml и т.п. ... с ссылкой на
  руководство пользователя. В руководстве пользователя эти разделы нужно
  раскрыть в достаточной мере с каждым из трех способов. Предлагаю
  добавить (обезличенно для локальной сети) примеры настройки с
  deepseek.com/opencode.ai провайдерами и локальным LLM как на bigpc и
  backpc»; «При работе Агента хотелось бы всегда видеть состояние
  контекста, а не только в режиме ввода. Положение ctx:... в футере
  должно быть унифицировано для всех состояний».
- `doc/manual/guide.{ru,en}.md` -> `doc/manual/manual.{ru,en}.md` и все
  ссылки (SPEC-N/V/W/T, TRACE, man, release, scripts, tests, skills,
  история) — `D-136`, коммит `e84cc1d`.
- `we idx`: в руководстве раздел «Индекс рабочего пространства» уже был
  (TD-018/TD-019) — проверено; добавлены §2.10 «Встроенный индекс
  рабочего пространства» в `FEATURES.md` (+ строка §3) и пересобран
  `FEATURES.pdf` (`make features-pdf`, отпечаток совпадает); термин
  «индекс рабочего пространства (workspace index)» в `doc/GLOSSARY.md`;
  исследование `doc/ai/research/0021.we-idx-vs-analogs.md` — сравнение с
  pi/opencode/codewhale (у них только ripgrep/fd/glob и LSP без своего
  индекса; у `we idx` — кэш + CLI + инструмент + MCP).
- FAQ: новый первый вопрос «Как начать работать?» (RU/EN) — три способа
  подключения модели (TUI-мастер, CLI, правка `models.yaml`/`auth.yaml`)
  со ссылкой на руководство; прежние вопросы перенумерованы 2..17.
  Руководство: новый раздел «Подключение облачной и локальной модели: три
  способа» (RU/EN) с примерами `opencode.ai`, `deepseek.com`, локальных
  `bigpc-q4`/`backpc-q4` (адреса условные).
- `ctx:` в футере: перенесён на строку 1 после `model:` во всех
  состояниях (ввод/busy/picker/approval/redaction), в компактном — в
  конец строки во всех состояниях (fit-or-drop); `cost:` при busy после
  `ctx:`. `D-137`, тест `TestFooterCtxAlwaysVisibleAndUnified`, golden,
  tmux `UI-001/002/028/040`, чек `UI-070`, SPEC-T/SPEC, руководства.
- Гейты: `make docs-i18n-check glossary-check trace-check blanklines-check
  confdocs-check code-docrefs man-check commands-check command-map-check
  scaffold-check parity scripts-check sast-gate secdev-check` PASS,
  `go test ./internal/... ./pkg/... ./cmd/... -count=1` PASS,
  `make index`/`make features-pdf` PASS. Push не выполнялся.

## 2026-12-22 [Вт] (AI-ассистент) <subagent> — TD-029 закрыт: подсветка команд TUI только в справке/подсказках и по границе токена (BUG-0069)

- Задача: закрыть `TD-029`/`BUG-0069` — автоподсветка ключевых слов в
  транскрипте TUI красила любой текст (LLM, пользователь, инструменты,
  сервис), включая `foo/config/bar`.
- Код: `internal/tui/transcript.go` — добавлены `transcriptElement.Hint`/
  `viewRow.hint`, `sayHint`, пометка стартового брифа
  (`isStartupBriefLine`); `appendTranscriptRow` вызывает
  `highlightHintLine` только для `vr.hint`; `internal/tui/tui.go` —
  настроечные подсказки через `sayHint`, `highlightHintLine` матчит
  `/config|/help|/models|/keys|/mcp|/permissions|/trust|/auth|/redaction`
  и `we models|auth|config` только по границе токена
  (`isHintSlashCommand`, проверка конца токена); `/help` и
  trust/redaction/approval подсказки сохранены.
- Регресс-тесты (`internal/tui/hints_test.go`):
  `TestTranscriptHighlightOnlyHintRows`,
  `TestHighlightHintLineTokenBoundaries`,
  `TestTranscriptHintAndHelpRowsKeepHighlight`; проверено ДО фикса в
  worktree `90603b0` (первые два FAIL) → ПОСЛЕ PASS.
- Гейты: `go test ./internal/tui -count=1` PASS; `gofmt -l -s internal
  pkg cmd tools` пусто; `make blanklines-check` `ok (572 files)`;
  `make commands-check command-map-check docs-i18n-check trace-check
  confdocs-check code-docrefs man-check readme-check parity` PASS;
  `debt_check.py --update --root .` — active=8, остаётся `DB-04`
  (`TD-024` заблокирован; 8 > 3).
- Документы: `doc/ai/bugs/0069` (ИСПРАВЛЕН, §5/§6/§12),
  `doc/ai/debt/TECH-DEBT.md` (`TD-029` ЗАКРЫТ + журнал),
  `doc/ai/STATE.md`, `TODO.md`.
- Push не выполнялся (субагент; коммит/пуш — оркестратор).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — TD-023 закрыт: 53 error-находки `safe-go-scan` исправлены, храповик в 0

- Запрос/задача: закрыть `TD-023` (внутренний AUDIT-2026-12 §4) — разобрать
  все error-находки гейта `make safe-go-scan`, не ослабляя гейт
  `tools/safe_go_scan.py` и не удаляя записи храповика руками.
- `D-001` (7 находок, `os.OpenFile` с `O_CREATE` без `O_NOFOLLOW`):
  `internal/audit/audit.go`, `internal/cmd/{diag,export,session}.go`,
  `internal/tui/commands.go` — добавлен `O_NOFOLLOW`; переносимость
  (Windows-кросс-сборка) — константа `O_NOFOLLOW` в
  `openflag_unix.go`/`openflag_other.go` пакетов `internal/audit`,
  `internal/cmd`, `internal/tui` (по образцу `internal/idx`).
- `D-014` (10 находок, `exec.Command` без контекста): заменено на
  `exec.CommandContext(context.Background(), …)` — поведение то же
  (`internal/cmd/{config,ext,mcp}.go`, `internal/tools/sandbox.go`,
  `internal/tui/editor.go`, `pkg/ext/runtime.go`, `pkg/mcp/client.go`);
  публичные сигнатуры `pkg/ext`, `pkg/mcp` не менялись.
- `D-022` (36 находок, `_ = err`/`_, _ =`): возврат или диагностика
  (`internal/cliui/input.go`, `internal/cmd/{audit,config,config_models}.go`,
  `internal/tools/snapshot.go`); для путей, где ошибка не actionable, —
  явно документированные helper'ы best-effort: `restoreTermios`
  (`internal/cliui/terminal_linux.go`), `writeViewQuiet`
  (`internal/cmd/config_tree.go`), `writeTerminalQuiet`/`restoreRawQuiet`
  (`internal/tui/{tui,editor}.go`), `drainBody`/`writeCallbackQuiet`
  (`pkg/mcp/{http,oauth}.go`); удалён мёртвый `_, _, _, _, _ = …` в
  `internal/cmd/pack_surface.go`.
- Регресс-тесты: `TestOpenRejectsSymlinkJournal` (`internal/audit`),
  `TestSessionExportRejectsSymlinkTarget` (`internal/cmd`),
  `TestHandleExportRejectsSymlinkTarget` + `TestWriteTerminalQuietIgnoresWriteError`
  (`internal/tui/export_symlink_test.go`), `TestReadSecretReturnsPromptWriteError`
  (`internal/cliui`), `TestDrainBodyIgnoresReadError`/`TestWriteCallbackQuietIgnoresWriteError`
  (`pkg/mcp/quiet_io_test.go`); симлинк-тесты проверены на падение ДО фикса
  (константа `O_NOFOLLOW=0` в копии дерева — FAIL) и PASS ПОСЛЕ.
- Гейты: `python3 tools/safe_go_scan.py --root . --update-baseline` →
  `doc/ai/quality/SAFE-GO-BASELINE.tsv` (0 правил, 0 error); `make
  safe-go-scan` — `findings=275 errors=0 warnings=275`, exit 0 (warnings
  276 → 275: на один `unsafe.Pointer` меньше после выноса `restoreTermios`);
  `go build ./internal/... ./pkg/... ./cmd/...` и `GOOS=windows go build`
  — ok; `gofmt -l -s internal pkg cmd tools` — пусто; `go vet` — ok;
  `make blanklines-check` — ok (572 файла); `go test ./internal/...
  ./pkg/... ./cmd/... -count=1` — PASS (все пакеты; в ходе работы
  `TestBusyFooterShowsCostAfterModelOnlyWhenItFits` и `TestGoldenFrames`
  в `internal/tui` временно падали из-за незакоммиченной правки
  `internal/tui/footer.go` параллельной сессии — после её завершения
  PASS); `make readme-check secdev-check sast-gate code-docrefs
  arch-check commands-check command-map-check docs-i18n-check
  glossary-check trace-check confdocs-check man-check parity` — PASS;
  `make debt-check` — только ожидаемый `DB-04`.
- Документы: `doc/ai/debt/TECH-DEBT.md` (TD-023 — ЗАКРЫТ 2026-12-22,
  доказательство, журнал состояний; сводка пересчитана
  `debt_check.py --update`: активный долг 9, `DB-04` красный флаг остаётся
  — `TD-024` заблокирован), `doc/ai/STATE.md`, `TODO.md`; отдельный план
  не заводился (в `doc/ai/plans/` плана по TD-023 нет); исключений
  `SAST-EXCEPTIONS.tsv` не потребовалось.
- Push: не выполнялся (оркестратор, D-07).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — BUG-0075 исправлен: контекстные проверки USER/GEO/CARD/PATH в redaction

- Найдено redaction-сессией 3b (`TD-017`, протокол `qa/0043` §9.3):
  детекторы `internal/redact` давали ложных кандидатов на типовых
  Python-задачах — `USER` (`@dataclass`), `GEO` (пары дробей в числовых
  списках), `CARD` (digit-run в hex-дампе `.pyc`), backslash-`PATH`
  (`\tb\nc\r\nd` в экранированном коде).
- Фикс (`internal/redact/patterns.go`, `const.go`, минимальный дифф):
  `validUserContext` (декоратор в начале строки, с нумерацией `read`
  `  15\t...` и `grep` `path:15:...`), `validGeoContext` (дробная часть
  > 8 знаков — не координата), `validNumericContext` (digit-run у
  hex-буквы `a-fA-F` — не карта), `validBackslashPathContext`
  (escape-сегменты `\n`/`\r`/`\t`/`\xNN`/`\uNNNN`/regex-классы —
  не windows-путь); легитимные `@alice_handle`, `55.7558, 37.6173`,
  `4111 1111 1111 1111`, `\Users\alice\secret.txt` остаются кандидатами.
- Регресс-тесты `internal/redact/false_positive_test.go`:
  `Test_DecoratorNotMaskedAsUser`, `Test_DecimalPairsNotMaskedAsGeo`,
  `Test_HexDumpNotMaskedAsCard`, `Test_EscapedCodeNotMaskedAsPath` —
  падали ДО (проверено в worktree `460dca7`), проходят ПОСЛЕ.
- Проверка: `go test ./internal/redact ./internal/core ./internal/cmd
  ./internal/tui ./internal/perm ./pkg/ext -count=1` — PASS; `gofmt -l -s
  internal pkg cmd tools` — пусто; `go vet ./internal/redact/` — ok;
  `make blanklines-check` — ok (564 файла); `make build` —
  `bin/we 0.0.1+460dca7`; инвентаризация артефактов сессии 3b после
  фикса — только `PATH` (абсолютные пути вне workspace); повторный
  прогон задачи 04: `ask` 2/2 PASS (`rc=0`; до фикса 0/3), `mask`
  5 и 9 шагов / 7 765 и 7 007 токенов (до фикса 13.7±6.4 шага /
  14 520±11 755 токенов).
- Документы: `doc/ai/bugs/0075` — ИСПРАВЛЕН (§5), протокол `qa/0043`
  §9.3/§9.4, `doc/ai/STATE.md`, `TODO.md`; артефакты повторных прогонов
  `build/bench-suite/20261222T09*-after-fix-04/` (не коммитятся).
- Push: не выполнялся (оркестратор, D-07).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — TD-017 закрыт: redaction-сессия 3b и отчёт бенчмарк-протокола (PLAN-0087)

- Запрос/задача: закрыть `TD-017` (`PLAN-0087`, Фаза 3b redaction-сессия и
  Фаза 4 отчёт) по уже выполненной оркестратором серии; числа
  авторитетные, не пересчитывались.
- Харнесс `scripts/bench-agents-suite.py` расширен опциями
  `--we-agent-dir` и `--we-redaction-policy` (пишутся в `meta.json`);
  на вариант — изолированный `WE_AGENT_DIR` в `/tmp/we-redaction-bench/
  {send,mask,ask}` (`config.yaml` с `redaction.policy`, копия
  `models.yaml`, симлинк на `auth.yaml`).
- Redaction-сессия 3b: 45 прогонов `we` (5 задач × 3 повтора × 3 политики
  `send`/`mask`/`ask`); `send` 15/15 PASS, `mask` 15/15 PASS, `ask`
  10/15 PASS (`rc=0` 8/15; 7 обрывов fail-closed: `PATH` 4, `USER` 3).
- Находки: ложные срабатывания redaction — `USER` (`@dataclass`), `GEO`
  (пары десятичных дробей), `CARD` (digit-run в hex-дампе `.pyc`),
  backslash-`PATH` (экранированный код `\word\word`); заведён `BUG-0075` (`doc/ai/bugs/0075.redaction-path-user-geo-false-positives.md`).
- Остаток TD-018/S4 закрыт: A/B агента `we` (встроенный инструмент
  `idx` с инструкцией `AGENTS.md` против grep-базы, пилот `cterm`,
  3 вопроса × 3 повтора × 2 варианта = 18 прогонов): A 9/9 (по 1 вызову
  `idx`), B 8/9 (q2 r2 — строка комментария вместо объявления); шаги
  2.44±0.53 против 2.33±0.50, трафик 94 336 Б против 19 463 Б
  (`AGENTS.md` 34 КБ) — выигрыш в точности, не в шагах/трафике; протокол
  `doc/ai/qa/0055.workspace-index.md` §9, `PLAN-0088` S4 обновлён.
- Документы: протокол `doc/ai/qa/0043.agent-benchmark-protocol.md` — §9
  (redaction-сессия: методика, результаты, наблюдения, выводы), §4.8 и
  §7.5 актуализированы, статус ГОТОВ; `PLAN-0087` — ВЫПОЛНЕНО;
  `doc/ai/plans/README.md` — строка 0087; протокол
  `doc/ai/qa/0055.workspace-index.md` §9 и `PLAN-0088`
  (S4/README) — A/B агента `we`; `doc/ai/debt/TECH-DEBT.md` —
  TD-017 ЗАКРЫТ (доказательство, журнал), сводка пересчитана
  `debt_check.py --update` (активный 10: ОТКРЫТ 9, В РАБОТЕ 0,
  ЗАБЛОКИРОВАН 1); `doc/ai/STATE.md` и `TODO.md` обновлены.
- Проверки: `make blanklines-check docs-i18n-check trace-check
  confdocs-check code-docrefs man-check readme-check commands-check
  command-map-check parity` — PASS; `debt_check.py --check` — ожидаемый
  красный флаг `DB-04` (`TD-024` заблокирован; активный долг 10 > 3).
- Push: не выполнялся (оркестратор, D-07).

## 2026-12-22 [Вт] (AI-ассистент) <glossary-tui-areas> — глоссарий: термины «транскрипт», «редактор», «футер»

- Запрос Автора: проверить, входит ли «транскрипт» в глоссарий, и
  добавить; затем «тоже самое и про редактор (область ввода) и футер».
- `doc/GLOSSARY.md` §2: добавлены строки `транскрипт (transcript)`,
  `редактор (editor)`, `футер (footer)` с определениями по SPEC-T/SPEC:
  транскрипт — основная область TUI с хронологическим выводом хода
  (сообщения, thinking, инструменты, сервисные строки); редактор — область
  ввода между транскриптом и футером (многострочное поле, курсор,
  автодополнение, две линейки `─`, скрывается на вкладке наблюдения);
  футер — нижняя статусная область со справочными полями и подсказками
  (полный 80x24+ две строки / компактный одна, на вкладке субагента —
  футер наблюдения). Синонимы/жаргонизмы — `—`; новых сокращений нет.
- Документы: `doc/GLOSSARY.md`, `doc/ai/STATE.md`; SPEC/код не менялись.
- Проверки: `make glossary-check` PASS (docs=61, rules=9; self-test ok).
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <manual-subagent-guidance> — руководство: раздел о рекомендациях по субагентам

- Запрос Автора: добавить в руководство по эксплуатации раздел о том, как
  рекомендуется использовать субагентов для эффективной работы.
- Документы: `doc/manual/manual.ru.md`, `doc/manual/manual.en.md` — новый
  подраздел «Рекомендации по эффективному использованию субагентов» /
  «Recommendations for effective use of subagents» в разделе «Субагенты»
  (9 правил, структура RU/EN зеркальная): когда делегировать
  (независимые и хорошо ограниченные подзадачи, объёмное чтение с кратким
  отчётом экономит контекст основной сессии) и когда нет (нужен контекст
  сессии/участие пользователя, мелкая задача в один-два вызова
  инструментов); роли `agents/*.md` для повторяющихся задач; выбор модели
  (аргумент `model` → роль → родитель → `default-model`); бюджеты роли и
  учёт расхода субагента в лимитах родительской сессии
  (`limits.session-max-*`); параллельный запуск нескольких вызовов
  `agent` в пределах `limits.parallel-subagents`; проверка результата в
  основной сессии; наблюдаемость (`Alt+A`, вкладки, `Alt+W`,
  `--verbose`, события `subagent_start`/`subagent_end`); наследование
  прав/redaction/guardrails и запрет передачи секретов в промпт.
- Поведение не менялось — только пользовательская документация RU/EN
  (`REQ-DOC-001`, `REQ-DOC-005`); SPEC/REQ и код не менялись.
- Проверки: `make docs-i18n-check` PASS (pairs=4, headings=130,
  fences=70, tables=22, links=36, keys=358), `make glossary-check` PASS
  (docs=61, rules=9), `make scaffold-check` PASS.
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <tui-rule-rows-redraw> — BUG-0074: строки-линейки дока перерисовываются в differential-кадрах

- Замечание Автора по скриншотам `~/we-bug` (10:15:05 и 10:17:49):
  на вкладке наблюдения субагента строка разделителя
  (`─ expand ─────…`) показывает «чип» — оранжевые `┃`-бары в столбцах
  2/6 (и 2/6/10/14 на втором снимке), `─` начинается позже, метка
  `expand` частично затёрта.
- Разбор: сам кадр `renderRawAt` корректен (юнит-рендер даёт
  `─ expand ─…` в цвете `rule`); в differential-кадре строка разделителя
  вообще не переписывается, потому что forced-redraw из BUG-0050
  (`ruleRows [2]int`) покрывал только верхнюю/нижнюю линейки редактора,
  а на вкладке наблюдения редактор скрыт. Остаточные ячейки терминала
  (перенос хвоста переполненной строки транскрипта / reflow cterm при
  resize) поэтому «залипают» на строке-линейке до полной перерисовки.
- Фикс (`internal/tui/tui.go`, `renderRawAt`): `ruleRows` стал срезом
  (`paintRuleRow`), в набор принудительных строк добавлены линейка
  панели промпта (`promptBlock[0]`) и строка разделителя наблюдения
  (`footerStartRow-1+sepOffset`); текст/цвет/раскладка не менялись.
- Тест: `TestSubagentRuleRowsRedrawnInDifferentialFrames`
  (`internal/tui/subagent_test.go`) — main (2 линейки редактора),
  наблюдение со свёрнутой панелью (разделитель) и с раскрытой
  (`─ prompt ─…` + `─ hide ─…`); падал ДО фикса (проверено возвратом
  `tui.go` к `HEAD`), проходит ПОСЛЕ.
- Документы: `doc/ai/bugs/0074.subagent-rule-rows-stale-artifact.md`,
  `doc/ai/STATE.md`.
- Остаток закрыт (по вопросу Автора «Поясни что за остаток? Можем ли
  закрыть?»): источник остаточных ячеек — literal TAB в thinking-тексте
  субагента (класс BUG-0050): `we` считает таб за 4 ячейки, терминал
  ведёт к 8-колоночной остановке; строка шире `cols` на Δ=3/7/11/15 →
  хвост (пробелы + тумб скроллбара `┃`) переносится на строку
  разделителя, `┃` в столбцах 2/6/10/14 — ровно как на снимках
  (проверено эмулятором `terminalTabStops`). Снимки — со сборки старше
  `9aa6044` (0050), `be24f03` (подсказка `Tab:next  Alt+W:close`) и
  `2c6c2ce` (цвет `rule`): на них подсказка `Alt+[/] tab` и разделитель
  цвета footer. Тест `TestSubagentSeparatorSurvivesTabIndentedThinking`
  (`internal/tui/thinking_tab_width_test.go`): при tab-отступах в кадр не
  уходит literal TAB, строка разделителя в эмуляторе чистая (падает при
  отключённом развороте табов в `fitTerminalRow`).
- Проверки: `go test ./internal/tui -count=1` PASS;
  `go test ./internal/... ./pkg/... -count=1` PASS;
  `make blanklines-check` PASS (564 файла).
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <tui-metric-order> — единый порядок метрик в футерах и пикере (`D-132`)

- Замечание Автора: `tok/s` в футере main и субагента стоял на разных
  позициях; решение — «Главное однообразие. Давай по варианту 1. Поправь
  спецификацию/ADR. Остальные метрики выведи тоже однообразно, насколько
  это возможно». Первопричина — несогласованность `SPEC-T` §2.1.9 /
  `ADR-0026` §3.5 / `D-105` (main — `Working  <rate>  RXtok:…`, футер
  наблюдения — `RXtok:…  TX/RX  <rate>  cost:`, пикер —
  `RXtok:  TXtok:  <rate>  TX/RX`).
- Единый порядок метрик во всех поверхностях (`D-132`): `<rate>tok/s` →
  `RXtok:<out>` → `TXtok:<in>` → `TX:<..>` → `RX:<..>` → `cost:<..>`;
  `tok/s` — непосредственно перед `RXtok:`, поля опускаются без
  изменения порядка (fit-or-drop).
- Код: `internal/tui/subagent.go` — `subagentPickerItem` (rate перед
  RXtok/TXtok), `fullObservationFooterLine2` (rate первым перед RXtok;
  TX/RX и cost — хвостовые; hit-зона `Alt+W:close` пересчитана),
  `compactObservationFooterLine` (rate + RXtok + TXtok, хвостовой дроп
  `TXtok:` → `RXtok:` → `<rate>`).
- Тесты: новый `TestMetricOrderUniformAcrossFootersAndPicker`
  (`internal/tui/subagent_test.go`) сверяет порядок в main busy/input,
  компактном main, полном/компактном футере наблюдения и пикере;
  обновлены ожидания порядка/компактного футера в
  `TestSubagentTabBarAndObservationFooter`;
  `TestSubagentObservationFooterMandatoryFieldsAndOptionalFit` прошёл без
  изменений ожиданий.
- Документы: `SPEC.md` (`REQ-TUI-027/031/032`), `SPEC-T` §2.1.9 (общий
  словарь форматов, б/в), `ADR-0026` (§3.4/§3.5 отметки, §8),
  `DECISIONS.md` `D-132`, `manual.{ru,en}.md`,
  `.agents/skills/we-tui-testing/SKILL.md`.
- Проверки: `go test ./... -count=1` PASS; `make tui-tmux-check` PASS
  (59/59, `build/tui-tmux/report.json`); `make trace-check arch-check
  code-docrefs blanklines-check sast-gate go-check idea-check` PASS;
  `make docs-i18n-check` PASS; полный `make check` остановлен на
  `glossary-check` из-за параллельного WIP в `manual.en.md:777,790`
  (дублированный абзац не из этого изменения).
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <tui-subagent-hint> — наблюдение субагента: `Tab`/`Shift+Tab` и кликабельная подсказка `Alt+W:close`

- `REQ-TUI-032`/`REQ-TUI-036` (SPEC-T §2.1.9): в read-only наблюдении
  `Tab`/`Shift+Tab` циклически переключают вкладки (включая `main`);
  полный футер показывает `read-only  Esc:back  Tab:next  Alt+W:close`;
  клик левой кнопкой мыши по `Alt+W:close` закрывает завершённую вкладку
  и возвращает на main (на `running` — no-op). Hit-зона
  (`subCloseHintRow/Col/Width`) считается по фактической строке 2 полного
  футера и сбрасывается на кадре/смене вкладки.
- Код: `internal/tui/editor.go` (`handleKeyName`, `handleMouse`),
  `internal/tui/subagent.go` (`fullObservationFooterLine2`),
  `internal/tui/tui.go` (`renderRawAt`); тесты
  `TestSubagentObservationTabKeyHintAndMouseClose` и обновлённые ожидания
  подсказки в `subagent_test.go`; tmux-ожидания `UI-047`/`UI-057`/`UI-058`
  (`scripts/tui-tmux-test.py`).
- Документы: `SPEC.md`, `SPEC-T`, `SPEC-Q` (`AC-TUI-04`), `TRACE-MAP.tsv`,
  `TRACE.tsv`, `manual.{ru,en}.md`, `man/we{,.ru}.1`,
  `.agents/skills/we-tui-testing/SKILL.md`, протокол
  `doc/ai/qa/0053.tui-subagent-tab-cycle-hint-close.md`.
- Проверки: `go test ./internal/tui -run
  'TestSubagentObservationTabKeyHintAndMouseClose|TestSubagentTabBarAndObservationFooter|TestSubagentTranscriptViewReadOnlyAndMouse|TestSubagentCloseFinishedTabs|TestSubagentObservationFooterMandatoryFieldsAndOptionalFit|TestSubagentKeybindingDefaults'`
  PASS; `make tui-tmux-check` 58/58 PASS (`build/tui-tmux/report.json`,
  01:28:53 MSK); `make man-check docs-i18n-check blanklines-check` PASS.
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) BUG-0070

- `BUG-0070` / `REQ-EXT-040`: инструмент Lua-расширения без параметров
  (`schema = {type="object", properties={}}`, так в `extensions/beep`)
  пропускался с warning `has invalid schema: schema.properties: must be
  an object`. Первопричина: `luaToGo` (`pkg/ext/lua.go:1261-1269`)
  кодирует пустую Lua-таблицу как `[]` (отдельного «пустого объекта» в
  Lua нет), `parseExtTools` брал схему как есть, `validateToolSchema`
  отклонял `properties: []`.
- Фикс: `normalizeToolSchema`/`normalizeSchemaChildren`/`normalizeSchemaNode`
  (`internal/cmd/tool_schema.go`) — пустой массив в позициях
  schema-объекта (`properties`, `$defs`/`definitions`, значения схем,
  `items`, `additionalProperties`, `not`, ветви `anyOf`/`allOf`/`oneOf`)
  трактуется как пустой объект, нормализация на копии; вызовы в
  `parseExtTools` (`internal/cmd/ext_runtime.go`) и при регистрации
  MCP-инструментов (`internal/cmd/mcp_runtime.go`); `validateToolSchema`
  и `luaToGo` не менялись.
- Регресс: `TestRegisterExtensionEmptyTableProperties`,
  `TestRegisterMCPNormalizesEmptyArrayProperties`
  (`internal/cmd/tool_schema_load_test.go`) — ДО FAIL, ПОСЛЕ PASS; unit
  `TestNormalizeToolSchemaEmptyTableArrays` (`tool_schema_test.go`);
  `we run --preview-request` с `extensions/beep` — предупреждения нет,
  `beep_test` в `tools` с `{"properties":{},"type":"object"}`.
- Документы: `doc/ai/bugs/0070.lua-empty-table-tool-schema.md`,
  `doc/ai/qa/0052.lua-empty-table-tool-schema.md`, `REQ-EXT-040`
  (`SPEC.md` §4.8, `SPEC-D` §5.2, `SPEC-H`, `TRACE-MAP`, `TRACE.tsv`).
  Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <agent>

- `BUG-0050` (артефакт на строке верхней линейки редактора TUI) —
  первопричина найдена и исправлена вне очереди техдолга по указанию
  Автора. Механизм: `thinkingViewRows` (`internal/tui/transcript.go`)
  не санитизировал thinking-текст модели (literal `\t`), а
  `markdown.RuneWidth('\t')=4` против 8-колоночных tab stop терминала
  давали фактическую ширину строки `cols+Δ` (Δ=1/5/7 на скриншотах
  00:01/09:25/09:20); терминальный auto-wrap переносил хвост (`┃`) на
  строку линейки, а differential-рендерер (`renderRawAt`) не переписывал
  неизменённую строку линейки — артефакт оставался до полной
  перерисовки. Репро подтверждено в эмуляторе `pkg/vt` (cterm, 121×30).
- Фикс: `sanitize` строк в `thinkingViewRows`; `fitTerminalRow`
  (`internal/tui/tui.go`: `\t`→4 пробела + кламп `VisibleWidth` до
  `cols`) для всех строк кадра в `renderRawAt` и в `regular.go`
  (history/нижний блок); принудительная перерисовка строк верхней и
  нижней линеек в differential-кадрах. Регресс-тесты
  `TestThinkingTabRowDoesNotSpillOntoRuleRow` (падал ДО: clean rule
  rows=1; после PASS) и `TestFitTerminalRowExpandsTabsAndClamps`
  (`internal/tui/thinking_tab_width_test.go`, мини-эмулятор tab stop 8).
- Проверки: `go test ./internal/tui ./pkg/markdown -count=1` PASS;
  `make blanklines-check` PASS (547 files); `gofmt` чистый. Документы:
  `doc/ai/bugs/0050.tui-editor-rule-left-artifact.md` (первопричина,
  фикс, регресс, журнал, статус ИСПРАВЛЕН). `TECH-DEBT.md`/`STATE.md`
  не правились — в них незакоммиченные правки параллельных сессий;
  закрытие TD-006/STATE — следующим коммитом владельца (или Автором).
- Push не выполнялся (`D-07`); коммит в `develop`.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- `BUG-0065` / `REQ-LLM-017`: схемы инструментов нормализуются на границе
  `internal/llm` в корректный JSON Schema object перед отправкой провайдеру
  (`internal/llm/tools_schemas.go`: `convertSchemas`, `normalizeToolSchema`,
  `normalizeSchema` — нормализация на копии, исходная карта не мутируется).
  Подключено во всех четырёх адаптерах и в обоих путях: `openai.go`
  (`convertOpenAITools`), `ollama.go` (`convertOllamaTools`), `google.go`,
  `anthropic.go` (`convertAnthropicTools`).
- Симптом: инструмент без параметров уходил провайдеру со схемой
  `"properties": []`; llama.cpp `b13026` (barepc/backpc/midipc, `qwen4-35b-a3b`)
  отвечал `HTTP 500 JSON schema error at #: properties must be an object` и
  прогон падал; vLLM-шлюз (bigpc) и Anthropic-совместимый путь тот же запрос
  принимали, поэтому дефект маскировался.
- Проверки: unit `TestConvertSchemasNormalizesToolParameters`
  (`internal/llm/tools_schemas_test.go`), wire-тесты
  `TestOpenAIMessagesSendsObjectProperties`/
  `TestOpenAIMessagesStreamSendsObjectProperties`
  (`tools_schemas_wire_test.go`) и `TestAnthropicMessagesSendsObjectSchema`
  (`tools_schemas_anthropic_test.go`); живой прогон на `node-epc` после
  фикса — barepc 391, midipc 437, backpc 529, bigpc 667 (с инструментами);
  `make check` PASS, `trace-check` ok (246 rows).
- SPEC: `REQ-LLM-017` в `doc/SPEC/SPEC.md` §4.5, пункт в
  `doc/SPEC/SPEC-D-interfaces.md`, строка в `SPEC-H-traceability.md` и
  `TRACE-MAP.tsv`/`TRACE.tsv`; документация `doc/ai/bugs/0065.*`,
  протокол `doc/ai/qa/0083.tool-schema-properties.md`; артефакты
  `build/bugs/0065/` (вне git).
- Прочее: `internal/redact/cmd_probe/main.go` (правка Автора в рабочем
  дереве) отформатирован `gofmt -w` — иначе падал гейт `fmt-check` в
  `make check`; правка Автора сохранена.
- Push не выполнялся (`D-07`); коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- `REQ-TUI-020` / SPEC: зафиксирована адаптивность TUI — 80x24+ полноценный
  лейаут, 40x10 приемлемый compact-режим; при нехватке места футер
  сокращается до одной строки с сокращённым каталогом и именем модели,
  автодополнение ограничивается высотой, resize сохраняет состояние.
  Реализовано в `internal/tui` (`compactFooterLine`, `shortenFooterPath`,
  выбор full/compact по `cols>=80 && rows>=24`), обновлены
  SPEC/SPEC-T/SPEC-E/SPEC-Q, TUI-CHECKS/SKILL/протокол/руководства;
  Go-тест `TestCompactLayout40x10`, tmux `UI-020` (20/20), `TRACE.tsv`
  regenerated (`REQ-TUI-020` PASS).
- Включены намеренные правки Автора в рабочем дереве (ASCII-арт баннер
  `version.Banner`, `REQ-TUI-019`, `icon/we-ascii.*`, golden/welcome
  строки, документация/реестры); устранён pad-дефект баннера (2 пробела
  между `WE` и `E` по иконке), обновлён golden `startup-80x24`.
- Проверки: `go test ./version ./internal/tui` PASS, `make check` PASS
  (tmux 20/20, trace-check 162 rows, gates/debt/e2e). Коммит в `develop`,
  без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `REQ-EXT-010`, PLAN-0053: шаблоны `we ext new` для Lua,
  Go и Python заменены рабочими минимальными JSON-RPC/register/invoke
  примерами; `we ext test` теперь выполняет runtime smoke: Lua
  init/register, Python initialize/register в bwrap, Go автоматически
  собирает `.go`-entry (`go build`, CGO=0) и запускает в bwrap с очисткой
  временного бинаря. Тест `Test_Main_ExtRuntimeScaffoldsSmoke`; обновлены
  help/manual RU+EN/PLAN-0053.
- Проверки: targeted `go test ./internal/cmd` PASS, `make check` PASS
  (tmux 18/18, gates/debt/e2e/trace). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- PLAN-0050 / `REQ-QA-010`, `SPEC-H`: добавлен генератор трассировки
  `tools/spectrace` (`-write`/`-check`), исходная карта
  `doc/SPEC/TRACE-MAP.tsv` (160 ID из SPEC, статусы из AUDIT-0049 +
  явные PLANNED/PROC для неаудированных), сгенерированный
  `doc/SPEC/TRACE.tsv` (PASS 24, PARTIAL 48, PLANNED 80, PROC 7, OPEN 1);
  `make trace`/`make trace-check` включены в `make check`; обновлены
  `SPEC-H`, PLAN-0050. Тесты `tools/spectrace`.
- Проверки: `go test ./tools/spectrace` PASS, `make trace-check` PASS,
  `make check` PASS (tmux 18/18, gates/debt/e2e). Коммит в `develop`,
  без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `D-36`, `REQ-EXT-030`: Go/Python-расширения запускаются
  через `pkg/ext.StartRuntime` внутри Linux bubblewrap (`--unshare-all`,
  ro-root, private `/tmp`/`/proc`, маскирование секретов и agent-store,
  сеть только при `permissions.net`, очищенный env); без bwrap/на
  не-Linux — явная `RuntimeUnavailableError`; `registerExtensionTools`
  запускает Go/Python, выполняет initialize/register и регистрирует их
  tools в `run`/TUI наравне с Lua. Тест
  `TestRegisterPythonExtensionToolSandboxed`; существующие runtime-тесты
  проходят под bwrap. Обновлены help/manual RU+EN/PLAN-0053.
- Проверки: targeted `go test ./pkg/ext ./internal/cmd` PASS, `make check`
  PASS (tmux 18/18, gates/debt). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Zero-config при отсутствии провайдеров/моделей/ключей: `config.MissingSetup`
  определяет `models|model|credential`; CLI `we run` сообщает причину и даёт
  подсказки (`we config wizard`, `we tui`, `we auth set`); TUI при старте с
  executor автоматически открывает `/wizard` (диалоги ввода недостающих
  данных, `cancel` для пропуска), сохраняет конфиг и перезагружает его для
  последующих запросов; `config.LoadWorkspace` читает `models.yaml` даже без
  `config.yaml`. Обновлены harness-скрипты (keyless local provider) и тесты
  `TestTUIStartsSetupWizardWhenUnconfigured`, `Test_Main_RunMissingSetupHints`,
  `TestMissingSetupZeroConfigAndLocalProvider`.
- `REQ-TUI-013` / SPEC: статус работы — спиннер + ровно `Working` (как pi) и
  счётчики текущей итерации `RX tokens`, `TX tokens`, `RX bytes`, `TX bytes`
  (сбрасываются на каждый запрос, не cumulative session); реализовано в
  `internal/tui`, golden-тест `TestWorkingStatusShowsCurrentIterationCounters`,
  tmux `UI-018` (18/18), обновлены SPEC/SPEC-T/TUI-CHECKS/SKILL/протокол/
  руководства RU+EN.
- Проверки: `make check` PASS (tmux 18/18, gates/debt, e2e). Коммит в
  `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `D-35`, `REQ-MCP-001`: MCP OAuth — authorization-code + PKCE
  flow с локальным callback (`pkg/mcp/oauth.go`), discovery metadata,
  dynamic client registration при отсутствии `oauth.client-id` (zero-config);
  `we mcp login <server>` (BROWSER/xdg-open), токен в `auth.yaml` 0600
  (type oauth, не печатается), `logout` удаляет; `mcp add` получил
  oauth-флаги; HTTP-клиент/probe/doctor/инструменты автоматически
  подставляют `Authorization: Bearer` из auth-store. Тесты
  `TestLoginOAuthDynamicClientAndPKCE`, `TestHTTPClientBearerTokenHeader`,
  `Test_Main_MCPOAuthLoginProbeLogout`.
- Zero-config ключи: `we ext pack --sign` сам создаёт Ed25519-пару по
  умолчанию `~/.we/keys/we-signing.key`/`.pub` при отсутствии и сообщает
  пути/fingerprint; `--sign-key <missing>` также создаёт пару с
  информированием; `we ext keygen` по умолчанию пишет в `~/.we/keys/`.
  Тест `Test_Main_ExtPackAutoGeneratesSigningKey`; help/manual RU+EN
  обновлены.
- Проверки: targeted `go test ./pkg/mcp ./internal/cmd` PASS, `make check`
  PASS (tmux 17/17, gates/debt). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `D-48`, `REQ-EXT-020`: реализованы review-hash и подпись
  `.we-pack` — `we ext keygen` (Ed25519 `.key` 0600/`.pub` 0644),
  `we ext pack --sign-key` (detached `MANIFEST.sig`, подпись от
  `MANIFEST.sha256`), `we ext install` печатает review-hash/подпись/
  permissions до `--yes`, поддерживает `--trusted-keys` (verified/
  untrusted) и `--review-token`; tampered file (checksum mismatch) и
  invalid signature отклоняются; установка не исполняет код, режимы
  файлов сохраняются. Добавлены pkg/ext-тесты
  `TestPackSignedReviewHashAndTrustedKeys`, `TestPackTamperAndInvalidSignatureRejected`
  и CLI `Test_Main_ExtKeygenSignReviewInstall`; обновлены help/manual RU+EN/
  SPEC-D/PLAN-0053.
- Проверки: `go test ./pkg/ext ./internal/cmd` targeted PASS, `make check`
  PASS (tmux 17/17, gates arch/code-docrefs/sast/debt). Коммит `0fda927` в
  `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- PLAN-0050 / гейты: убрана ссылка на `doc/ai/STATE.md` из продуктного
  сообщения `/changelog` (`internal/tui/tui.go`), заполнен
  `doc/ai/quality/ARCH-RULES.tsv` (6 правил границ) + `code-docrefs.conf`
  для инфраструктурных `scripts/`/`tools/`; в Makefile добавлены цели
  `arch-check`, `sast-gate`, `itest` и в `make check` включены `arch-check`,
  `code-docrefs`, `sast-gate`.
- Проверки: `make arch-check` (6 rules) PASS, `make code-docrefs` PASS,
  `make sast-gate` (0/0) PASS, `make check` PASS (tmux 17/17,
  debt-check findings=0). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Зафиксированы решения Автора по 4 развилкам для 0.0.1:
  `D-48` (`OPEN-13`: `.we-pack` hash/review + optional Ed25519 + локальный
  индекс), `D-49` (`OPEN-06/17`: `/share`,`/bug` вне 0.0.1, `/llama` не
  клонируется, `/help`/футер/`always` сохранены), `D-50` (`OPEN-11`:
  авто-роутинг отложен после 0.0.1, явный выбор модели; hook/virtual-model
  позже), `D-51` (`OPEN-04`: API-key/env в 0.0.1, MCP OAuth по `D-35`,
  OAuth LLM-провайдеров отложен). Обновлены `DECISIONS.md`, `SPEC-I/C/D/T`,
  PLAN-0052/0053/0056, help и руководства RU/EN по семантике `we auth`.
- Проверки: `make check` PASS (tmux 17/17, debt-check findings=0).
  Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Оформлены анализ/планы/техдолг по запросам Автора: аудит
  `doc/ai/audit/0049.spec-compliance-gap.md` (матрица INV/REQ/AC, факты,
  разрывы), PLAN-0050..0057` (`WE-0053..WE-0060`) с тестами и
  документацией, реестр `doc/ai/debt/TECH-DEBT.md` (`TD-001..003`, статус
  В РАБОТЕ, сводка сгенерирована `debt_check.py`), цель `make debt-check`
  в `Makefile`/`make check`, обновлены `TODO`, `STATE`, `plans/README`.
- Проверки: `python3 ../ai-rnd/tools/debt_check.py --check --root .` —
  active=3 findings=0; `make check` PASS (tmux 17/17). Коммит в `develop`,
  без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-CLI-001`, `SPEC-D` §2.5: глобальный `--agent-dir DIR`
  (и `--agent-dir=DIR`) теперь работает перед любой командой и в
  default-командe (`we --agent-dir DIR config path`, `... --version`, ...),
  а не только вместе с config-флагами; пустое значение/без аргумента —
  код 2. Обновлены help/man RU+EN, тест `Test_Main_GlobalAgentDir`.
- Проверки: `go test ./internal/cmd` targeted PASS, `make check` PASS
  (tmux 17/17). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `D-34`, `REQ-SEC-021`, `INV-CFG-001`: реализован проектный
  overlay конфигурации `.we/config.yaml` и `.we/models.yaml` через
  `config.LoadWorkspace` — загружается только для доверенного workspace
  (`we trust allow` либо разовые `--approve/-a`, `--no-approve/-na` в
  `run`/`tui`, без записи в trust); приоритет flags > env > project > user >
  defaults; проектные `permission-mode` и `redaction` могут только
  ужесточать (эскалация режима и отключение redaction/сужение entities/
  расширение allowlist игнорируются), невалидные значения fail-closed.
  Overlay подключён в `run`, `tui` (включая `/reload`, `/settings`,
  resources/roles/MCP/extensions/subagents по trusted-флагу), `doctor`,
  `config show/validate`; обновлены help/man/руководства RU/EN, тесты
  `TestLoadWorkspaceProjectOverlayTrustAndNarrowing`,
  `TestRunProjectConfigOverlayApproveOverride`, `TestProjectContextAndRolesTrustGate`.
- Проверки: `go test` targeted PASS, `make check` PASS (tmux 17/17).
  Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-TUI-012`: добавлен `double-escape-action: tree|fork|none`
  (default `tree`, валидация, `we config get/set/unset`, `/settings`
  пункт 11) и поведение двойного Esc на пустом редакторе (tree/fork/none);
  Ctrl+C завершает только при двух нажатиях в пределах 500 мс (было 2с);
  исправлен raw-парсер двух подряд ESC-байтов; обновлены confdocs,
  руководства RU/EN, протокол; Go-тесты `TestDoubleEscapeActionAndCtrlCTiming`,
  `Test_DoubleEscapeActionConfigValidation`, tmux `UI-017` и harness
  `clear_editor` (без двойного Esc).
- Проверки: `go test` targeted PASS, `make check` PASS (tmux 17/17).
  Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `REQ-EXT-001/030`, `D-37`: включённые Lua-расширения
  (`~/.we/ext/<name>`, доверенные `.we/ext/<name>`) загружаются в
  `we run` и `we tui` — `register()`-инструменты регистрируются в общем
  `tools.Registry` рядом со встроенными/MCP и вызываются через
  `invoke(name,args)` с таймаутом 5с; отключённые (`extensions.yaml`),
  невалидные и конфликтующие имена пропускаются с предупреждением,
  падение расширения не роняет ядро. Добавлены
  `internal/cmd/ext_runtime.go` и тесты `TestRegisterExtensionToolsAndState`,
  `TestMainRunUsesLuaExtensionTool`; обновлены руководства RU/EN.
- Проверки: `go test ./internal/cmd` targeted PASS, `make check` PASS
  (tmux 16/16). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 3 / `REQ-MCP-001` (HTTP-транспорт, `D-35`): добавлен
  `pkg/mcp.HTTPClient`/`StartClient` — Streamable HTTP JSON-RPC (POST,
  `application/json` и `text/event-stream`/SSE-ответы, `Mcp-Session-Id`,
  пользовательские заголовки, таймаут, `notifications/initialized`);
  `we mcp probe`, `we doctor --probe-mcp` и регистрация инструментов в
  `run`/TUI теперь поддерживают HTTP-серверы; ошибки статуса без тела
  (секреты не логируются). Добавлены Go-тесты HTTP JSON/SSE/401 и
  `Test_Main_MCPProbeHTTP`, обновлены help и руководства RU/EN.
- Проверки: `go test ./pkg/mcp ./internal/cmd` targeted PASS,
  `make check` PASS (tmux 16/16). Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-TUI-014` (режимы скроллбара): добавлен ключ конфигурации
  `fullscreen-scrollbar: auto|always|hidden` (default `always`,
  валидация, env-совместимый rollout, `we config get/set/unset`,
  `/settings` пункт 10); TUI учитывает режим (`always` — при переполнении,
  `hidden` — скрыт, `auto` — кратковременно после прокрутки с таймером 1с и
  перерисовкой), при скрытой полосе транскрипт использует полную ширину;
  обновлены confdocs, руководства RU/EN, `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`);
  тесты `TestScrollbarModes`, `Test_FullscreenScrollbarConfigValidation`,
  `TestThemesAndSettingsMenu`, tmux `UI-016` (16/16).
- Проверки: `go test` targeted PASS, `make check` PASS (tmux 16/16).
  Коммит в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-LLM-011`, `SPEC-D` §2.3 (`we auth`): завершена поверхность
  подкоманд `status|set|login|logout|check [--json]|print-api-key|
  print-bearer-token`; `status/check` учитывают env/API-key-env/auth-ref,
  `check` проверяет все настроенные провайдеры (exit 1 при отсутствии
  обязательного ключа), `print-*` — только явный вывод ключа, без логов;
  обновлены help/man/руководства RU/EN, добавлен `internal/cmd/auth_test.go`.
- Проверки: `go test ./internal/cmd` PASS, `make check` PASS. Коммит в
  `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `SPEC-D` §2.3 (`we config edit`): добавлена подкоманда
  `we config edit [--path FILE]` — открывает существующий конфиг в
  `$VISUAL`/`$EDITOR` (по умолчанию `vi`) и после выхода валидирует файл;
  отсутствие файла и ошибка валидации возвращают код 1 без тихой
  перезаписи. Обновлены help/man/руководства RU/EN, тест
  `Test_Main_ConfigEdit` (валидный/невалидный/кастомный путь).
- Проверки: `go test ./internal/cmd` PASS, `make check` PASS. Коммит в
  `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-CLI-001`, `SPEC-D` §2.2: реализована опция
  `--list-models [search]` для `run` и top-level (`we --list-models`):
  выводит модели с фильтром поиска и `--provider`, не требует промпта и
  ключа; обновлены help/man/руководства RU/EN, тест
  `Test_Main_RunListModels`.
- Проверки: `go test ./internal/cmd` PASS, `make check` PASS. Коммит в
  `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Этап 2 / `REQ-CLI-001`, `SPEC-D` §2.1: реализован default-запуск
  `we <prompt...>` — первый токен, не являющийся зарегистрированной
  командой, передаётся в `run` без изменения аргументов (поддерживаются
  ведущие опции `run` и `--` для промпта с дефиса). Обновлены
  `internal/cmd/cmd.go`, golden/help (`internal/cmd/help.go`), man-страницы
  RU/EN (`doc/man/we.1`, `we.ru.1`) и руководства RU/EN; тесты
  `Test_Main_Errors`, новый `Test_Main_DefaultPromptCommand`.
- Проверки: `go test ./internal/cmd ./cmd/we ./e2e -count=1` PASS;
  `make check` PASS (tmux 15/15, go test, idea-check). Коммит в `develop`,
  без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- BUG-0008 (`we-tui-testing` SKILL отстал от SPEC): после `1fc2db3`
  SKILL ссылался на `REQ-TUI-004..010` вместо `REQ-TUI-001..018` и не
  покрывал обязательные проверки `REQ-TUI-011..018`. SKILL синхронизирован
  (нормативные ссылки, минимум проверок новых REQ, запрет устаревших
  диапазонов); добавлен гейт дрейфа диапазонов `REQ-TUI`/`UI` в
  `scripts/check-scaffold.sh` (FAIL ДО / PASS ПОСЛЕ); обновлены протокол
  `doc/ai/qa/0001.tui-pi-parity.md`, `doc/ai/STATE.md`, заведён
  `doc/ai/bugs/0008.tui-testing-skill-stale-refs.md`; урок возвращён в
  `ai-rnd` (`pilot/2026-12-19-we-skill-drift.md`).
- Проверки: `bash scripts/check-scaffold.sh` FAIL до / PASS после;
  `make check` PASS (tmux 15/15, go test, idea-check). Коммит
  `554be1f` в `develop`, без push (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Глубокий анализ TUI pi 1.10.0 (исходники `pi-tui`/`pi-coding-agent`,
  docs; live-прогоны tmux 80x24: старт/меню/аргументы/селекторы/
  настройки/trust/стриминг/tool/thinking/очереди/скроллбар/поиск/выход/
  regular; mock OpenAI/SSE; `PI_TUI_WRITE_LOG`): отчёт
  `doc/ai/research/0005.pi-tui-deep-analysis.md`, артефакты
  `build/pi-tui-probe/` (не в git). Зафиксированы факты, отличающиеся
  от прежней SPEC-T: футер pi без `dir:`/`sess:` (we-формат),
  `/help` не pi-команда, очередь в pending-зоне над редактором,
  Working/Retry/Compact в рамке редактора, скроллбар pi `auto`
  транзиентный, `/settings` в доке, trust-модал до TUI.
- SPEC: добавлены `REQ-TUI-011..018` (движок/рендер/жизненный цикл,
  редактор/autocomplete, потоки/очереди/статусы, прокрутка/поиск,
  селекторы/настройки/доверие, семантические токены/палитра, контент/
  разметка, UI-API расширений); переработана `SPEC-T` (композиция,
  клавиши, slash-команды, потоки, настройки, приёмка, осознанные
  отличия), обновлены `SPEC-D/G/H/Q/I` (`OPEN-16/17`), `TODO`
  (WE-0007), `STATE`, `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`). Ветка `develop`,
  без push (D-07). Проверки: `make check` PASS (tmux 15/15, go test).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Lua-рантайм (WE-0052, PLAN-0048, D-33): gopher-lua v1.1.1 в
  `pkg/EXTERNAL.md`; `pkg/ext/lua.go` (restricted VM, json/log/we/ctx,
  Register/Invoke/Event/Shutdown/Reload, таймаут/лимиты, защита entry),
  `we ext test` smoke для lua; тесты; SPEC-D §5.9; `make check` PASS;
  коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Состояние расширений (WE-0051, PLAN-0047, D-37): `pkg/ext` state
  (`extensions.yaml`, JSON второй, 0600), `SetEnabled/IsEnabled`,
  `Uninstall` с защитой каталога/манифеста; CLI `we ext enable|disable|
  uninstall --yes`, `list` показывает `disabled`; тесты; SPEC-D/B,
  руководства RU/EN; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Thinking payload (WE-0050, PLAN-0046, D-39): `--thinking`/суффикс модели
  → Anthropic budget_tokens (кламп), OpenAI reasoning_effort, Google
  thinkingConfig, Ollama think; core.Thinking + run/rpc/tui/субагенты;
  тесты payload/CLI/core; справка/руководства; `make check` PASS; коммит
  в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Retry LLM (WE-0049, PLAN-0045, D-41): `llm.RetryClient` (2 повтора,
  backoff, 429/502/503/504/сеть, запрет retry после streaming delta,
  context-aware) оборачивает `NewClient`; тесты `TestRetry*`; SPEC
  `REQ-LLM-010`; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Закрыты TUI-остатки (WE-0048, PLAN-0044): jump-to-latest + Ctrl+Home/
  End, `--tui-mode regular`/`tui-mode` (native scrollback), undo/redo
  (Ctrl+Z/Ctrl+-/Ctrl+Shift+Z), RuneWidth/кириллица/широкие символы,
  контраст всех тем (≥3.0), golden-снимки 80x24 (`TestGoldenFrames`),
  mock-LLM SSE streaming/steering в tmux (`UI-013..UI-015`); tmux 15/15
  PASS, `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- E2E-матрица (WE-0046, PLAN-0042, `D-43`): Go-пакет `e2e/` с реальным
  бинарём, mock HTTP/SSE/MCP, реестр `doc/ai/qa/E2E-MATRIX.tsv` (16
  сценариев) + дрейф-гейт, `make e2e-matrix-check`, протокол
  `doc/ai/qa/0002.e2e-protocol.md`; 16/16 PASS.
- Стоимость/энергия, тема `pi`, `~` в футере, directory-права (WE-0047,
  PLAN-0043, `D-44..D-47`): поля pricing/energy в `models.yaml`,
  `core.Usage` cost/energy/duration + расчёт, JSON/RPC usage и футер;
  live `~/.we/models.yaml` (DeepSeek $0.30/$1.20/$0.006 peak; OpenCode Go
  $0.30/$1.20); `pi`-тема с фоновыми SGR `rule`/`footer`; `displayHomePath`
  (`~`/`~/...`/абсолют вне HOME); directory approvals read/write
  (`dir/**`, клавиши O/S/P/G); тесты; спеки
  `REQ-CFG-011`/`REQ-LLM-012`/`REQ-TUI-004,008,010`/`REQ-SEC-003`/
  `SPEC-B/C/D/F/T/Q/H`; `make check` PASS, tmux 12/12; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-паритет с pi и методика тестирования (WE-0044/0045, планы
  0040/0041, `D-42`): `pkg/markdown.Wrap` — ANSI-aware word-wrap по
  пробелам; TUI переведён на pi-лейаут (outputPad 1, две линейки `─`
  вокруг редактора без `> `, 2-строчный футер, мягкий перенос редактора
  и визуальный курсор, устранена прокрутка кадра из-за последнего CRLF),
  добавлены живое автодополнение `/`/`@` (список до 5 + `(i/N)`,
  Tab/Up/Down/Esc/Enter, пробел после команд/файлов), полоса прокрутки
  транскрипта `│`/`┃` с бегунком, `.agents/skills` discovery (проект —
  после trust); SKILL `.agents/skills/we-tui-testing/SKILL.md`,
  tmux-харнесс `scripts/tui-tmux-test.py` + реестр
  `doc/ai/qa/TUI-CHECKS.tsv` (дрейф-гейт) + сравнение с pi 1.10.0 в
  80x24; `make tui-tmux-check` в `make check`; BUG-0004–0007;
  SPEC `REQ-TUI-007/008`, `REQ-TEST-009`, `AC-TUI-01/02/03`, протокол
  `doc/ai/qa/0001.tui-pi-parity.md`; 10/10 PASS, `make check` PASS; коммит в
  `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- HTML-экспорт сессий (WE-0043, PLAN-0039): `session.ExportHTML`
  (экранирование, self-contained CSS), `--format jsonl|html` и авто по
  `.html` в CLI и TUI, нормализация content blocks при загрузке сессии;
  тест `TestSessionExportHTML`; справка/руководства RU/EN; `make check`
  PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Фильтры инструментов (WE-0042, PLAN-0038): `--tools`/`-t`,
  `--exclude-tools`/`-xt`, `--no-tools`/`-nt`, `--no-builtin-tools`/`-nbt`
  в `run`/`tui`; allowlist/+-/glob, сохранение MCP при allowlist,
  отключение agent при no-tools; справка/руководства RU/EN; тесты
  фильтра и CLI; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- `--system-prompt`/`--append-system-prompt` (WE-0041, PLAN-0037):
  `core.Options.AppendSystemPrompt`, file-or-text резолвер и повторяемый
  флаг в `run`/`rpc`/`tui`; справка/руководства RU/EN; тест
  `TestRunSystemPromptFlags`; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- `@files`/stdin в `we run` (WE-0040, PLAN-0036): раскрытие существующих
  `@path` файлов с лимитами, чтение промпта из не-TTY stdin, отсутствующие
  `@...` остаются литералом; тесты unit/integration; справка/руководства
  RU/EN; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-сессии (WE-0039, PLAN-0035): подключён `SessionStore` в `we tui`,
  флаги `--session-dir`/`--no-session`; команды `/new`, `/session`, `/name`,
  `/resume`, `/fork`, `/clone`, `/export`, `/import` работают по умолчанию;
  тесты `TestTUIWiresSessionStore*`; справка; `make check` PASS; коммит в
  `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- MCP-диагностика в `we doctor` (WE-0038, PLAN-0034): секция `mcp`
  (transport/exposure/enabled/status/tools), `--probe-mcp` (stdio
  initialize+tools/list), предупреждения без секретов, trust-гейт
  проектного overlay, `--strict`; тест `TestDoctorMCPReport`; справка;
  `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Trust-гейт контекста/ролей (WE-0037, PLAN-0033): AGENTS.md/CLAUDE.md
  проекта и `agents/*.md` загружаются только при `trust=trusted`;
  `--no-context-files` в run/rpc/tui/субагентах; тест
  `TestProjectContextAndRolesTrustGate`; справка/руководства RU/EN;
  `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Стриминг всех адаптеров (WE-0036, PLAN-0032): добавлены
  `GoogleClient.MessagesStream` (SSE `:streamGenerateContent?alt=sse`) и
  `OllamaClient.MessagesStream` (NDJSON), тесты thinking/text/tool_calls/
  usage/finish; PARITY P-030 match; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Стриминг LLM (WE-0036, PLAN-0032): SSE `MessagesStream` для
  Anthropic/OpenAI (text/thinking/tool_use/usage/error, JSON fallback),
  `redact.StreamDecoder` для разорванных токенов, `core` delta-события,
  JSONL/RPC `message_update`, TUI raw streaming-превью и `onEvent` в
  Executor; тесты SSE/redaction/core/JSONL/TUI; руководства RU/EN;
  `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Trust-гейт проектных ресурсов TUI (WE-0035, PLAN-0031): проектные
  `.we/skills|ext|prompts` загружаются только при `trust=trusted`,
  глобальные — всегда; `/trust allow` + `/reload` включает; тест
  `TestLoadResourcesProjectTrustGate`; `make check` PASS; коммит в
  `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- MCP-инструменты в ядре (WE-0034, PLAN-0030): `registerMCPTools` запускает
  stdio/direct серверы и регистрирует `mcp__<server>__<tool>`, проектный
  `.we/mcp.yaml` только при trust=trusted, `we run`/`we tui --no-mcp`,
  обычный permission/approval путь; тесты trust-гейта, прямого вызова и
  end-to-end tool_use; справка; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Контракт процессных расширений (WE-0033, PLAN-0029): `pkg/ext`
  `RuntimeClient` (JSON-RPC 2.0 stdio initialize/register/invoke/event/
  shutdown) для Go (исполняемый бинарь) и Python (`python3`), явные
  `RuntimeUnavailableError` для Lua/отсутствия python3; тесты полного цикла
  и негативные; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- `we run --mode rpc` (WE-0032, PLAN-0028): JSONL-команды stdin
  initialize/prompt/abort/shutdown, ответы/события stdout с корреляцией
  `id`/`requestId`, асинхронный prompt, abort/shutdown, история/сессия;
  исправлено копирование `usage` в emitter; тесты успех/ошибки/abort;
  справка/руководства RU/EN; PARITY P-003 match; `make check` PASS; коммит
  в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- `we run --mode json` (WE-0031, PLAN-0027): JSONL-события
  header/message/tool_call/tool_result/error/usage/done; `core.Event.Input`;
  stdout только JSONL, ошибки также в stderr; тесты httptest; справка/
  руководства RU/EN; `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- PTY-смоук TUI (WE-0030, PLAN-0026): `scripts/tui-pty-test.py`,
  `make tui-pty-check` включён в `make check`; сценарий start/help/hotkeys/
  model/redaction/resize/quit. Смоук выявил BUG-0003 (паника
  `insertText` после подтверждения picker: `renderRawAt` мутировал
  `s.cursor`); исправлен display-only курсором, защитой границ и
  регресс-тестом `TestRawRenderPickerDoesNotChangeEditorCursor`;
  `make check` PASS, коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- MCP stdio-клиент (WE-0029, PLAN-0025): `pkg/mcp.StdioClient`
  (initialize/tools/list/tools/call, JSON-RPC 2.0 stdio, таймауты, чистое
  завершение) и CLI `we mcp probe <name> --json`; тесты helper-процесса и
  Python mock; HTTP/OAuth/интеграция инструментов в ядро — далее;
  `make check` PASS; коммит в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Проектное доверие (WE-0028, PLAN-0024): `pkg/trust` (`trust.yaml` по
  умолчанию, JSON второй/legacy, 0600, канонический путь), CLI `we trust
  status|allow|deny|reset|list --json`, TUI `/trust`; тесты `pkg/trust`/
  `trust_test.go`; help; `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-мастер провайдера/модели (WE-0027, PLAN-0023): `/wizard` и
  `/settings` → 9, шаги provider/api/base-url/model/name/api-key/save,
  credential маскируется в raw и сохраняется через `config.Service` в
  `auth.yaml` (в выводе/конфиге ключа нет), после сохранения reload
  «на лету». Тест `TestLineModeProviderWizard`; WE-0008 закрыт базово;
  `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Компакция контекста (WE-0026, PLAN-0022): `pkg/compaction` (детерминированный
  summary + хвост, защита tool_result, инструкции), TUI `/compact
  [instructions]` с сохранением полного JSONL-архива 0600 и обновлением
  сессии; тесты `pkg/compaction`/`TestCompactCommandArchives`; PARITY P-014
  -> match; `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Субагенты (WE-0025, PLAN-0021): `internal/agent` (agents/*.md роли,
  приоритет модели explicit > role > parent > default), инструмент `agent`
  в core (обычная авторизация; chat-deny без approver'а), runner в `we
  run`/TUI через общий config/auth/llm (другой API/провайдер возможен,
  вложенность отключена, лимиты max-steps/max-tokens роли). Тесты
  agent/core PASS; `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Перенос длинных строк (WE-0024, PLAN-0020): `pkg/markdown.Wrap`
  (ANSI-aware), TUI transcript/help/footer/status word-wrap вместо
  обрезания (пересчёт при resize), CLI help word-wrap на 80 колонок;
  убраны пользовательские подписи «pi-compatible» из справки/UI.
  Тесты `TestWrapLongLines`, `TestRawRenderWrapsLongLines`, help PASS;
  SPEC `REQ-CLI-006`/`REQ-TUI-006`, `D-32`; `make check` PASS; коммит и
  push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Skills/prompt-шаблоны (WE-0023, PLAN-0019): `pkg/ext`
  ParseFrontmatter/LoadSkills/LoadPrompts/ExpandPrompt; TUI загружает
  `~/.we/skills|ext`, `.we/skills|ext`, `~/.we/prompts`, `.we/prompts`,
  поддерживает `/skill:<name> [args]` и `/<template> [args]`, `/reload`
  перечитывает ресурсы, `/help` показывает Custom commands; тесты
  `TestLineModeCustomSkillAndPrompt`/`pkg/ext`; PARITY P-022 -> match;
  `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Упаковка/установка расширений (WE-0022, PLAN-0018): `pkg/ext`
  Pack/Install (tar.gz + MANIFEST.sha256, защита от traversal/секретов,
  проверка манифеста/checksums, без исполнения кода), CLI `we ext pack`,
  `we ext install --yes`, `export`/`import` алиасы; тесты round-trip/
  overwrite/запрет `.env`/отказ без `--yes`; PARITY P-037 -> match;
  `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Каркас расширений (`WE-0021`, PLAN-0017): `pkg/ext` (Manifest,
  Validate/Lint/New/List; запрет wildcard-прав; 6 рантаймов) и CLI
  `we ext new|lint|list|test` (`--json`, `--runtime`, `--dir`), явные
  заглушки pack/install/export/import. Тесты `pkg/ext`/`cmd` PASS;
  help-спека/README; `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Wine-дым отключён по умолчанию (`D-31`): `make check`/`go test ./...`
  работают только над Linux; `TestWindowsWineSmoke` делает SKIP без
  `WE_WINE_SMOKE=1`; дым — только явной целью `make wine-smoke`
  (`make windows-check` — опционально), `make build-windows` остаётся
  отдельной целью. Обновлены Makefile, тест, README/SPEC-R/M, manual,
  DECISIONS; `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-очереди и поиск (WE-0020, PLAN-0016): `Enter` во время работы —
  steering, `Alt+Enter` — follow-up, `Alt+Up` — вернуть очередь в
  редактор, `Esc` — прервать и вернуть очередь; действия
  `app.message.followUp/dequeue` в keybindings/`/hotkeys`; `/search
  <text>` по транскрипту. Тест `TestQueueAndSearch`; PARITY P-028 -> match;
  `make check` PASS; коммит и push в `develop`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Паритет (`WE-0002`, PLAN-0015): добавлена матрица
  `doc/ai/quality/PARITY.tsv` (38 строк, статусы match/planned/accepted/
  out-of-scope, причины для незакрытых) и гейт `scripts/parity-check.sh`
  (`make parity`, self-test, в `make check`); обновлены SPEC-C/Q, реестр
  планов (восстановлены строки 0009–0015). `make parity` PASS
  (match=27 planned=11), `make check` PASS; коммит локальный/запушен по
  указанию Автора.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Реализована конфигурация MCP (`pkg/mcp`, PLAN-0014, WE-0019):
  `~/.we/mcp.yaml` + `.we/mcp.yaml` (JSON `mcp.json` второй/legacy),
  project overlay, `Validate/Merge/Effective`; CLI `we mcp
  list|add|remove|enable|disable|expose|login|logout` (stdio/HTTP,
  `--exposure`, `--scope`, `--json`; `list` не печатает значения
  env/headers). Тесты `pkg/mcp`/`cmd` PASS; help-спека и README пакета;
  `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Выделены публичные пакеты `pkg/markdown` и `pkg/diff` (WE-0018, план
  0013): markdown-рендер (заголовки/bold/code/ссылки/списки/цитаты/
  fenced code+diff), ANSI-aware `VisibleWidth`/`Truncate`, санитизация
  control/ESC; раскраска unified diff. TUI использует их для ответов
  ассистента и обрезки строк; тесты пакетов/TUI PASS; `make readme`
  обновлены; `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI: асинхронный запрос к LLM в raw-режиме — во время работы показывается
  статус `working` (спиннер, время, `sent:~N B`, `recv:N B`, токены in/out),
  ввод не блокируется (Enter ставит в очередь, Esc прерывает); подтверждения
  обрабатываются через канал без гонки чтения stdin; `/model` открывает
  интерактивный выбор модели (стрелки/j/k, Enter, Esc; в line-режиме —
  список с выбором по номеру); футер показывает `bytes:req/recv`.
  Тест `TestLineModeModelPicker`; `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI: реальный многострочный редактор (Ctrl+J/Shift+Enter добавляют
  строку, редактор растёт и транскрипт сжимается; убран символ-заменитель
  `⏎`), курсор позиционируется в нужной строке. Исправлен Ctrl+D:
  контекстно выходит при пустом редакторе (раньше перехватывался
  deleteCharForward и не выходил), при непустом — удаляет символ вперёд;
  двойной Ctrl+C выходит после очистки. Добавлены регресс-тесты
  `TestRawRenderMultilineEditor`, `TestCtrlDExitSemantics`. `core.Usage`
  расширен `RequestBytes`/`ResponseBytes`, адаптеры считают `WireBytes`.
  `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Стартовый блок TUI сокращён: в транскрипт выводится только версия/build
  metadata и подсказка `/help`/`/hotkeys`; каталог/модель/режим/тема/
  redaction не дублируются (они в нижнем футере). `make check` PASS;
  коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-раскладка: убран постоянный заголовок с версией/hash/build time
  (версия остаётся в стартовом транскрипте); служебный вывод перенесён в
  две нижние строки футера: каталог, git-ветка, модель, режим, thinking,
  сессия, оценка контекста/лимит, токены in/out, стоимость (unknown),
  правила, mouse, тема, scroll. Добавлен `core.Usage` (суммирование
  токенов из ответов провайдеров), `session.usage`/`contextEstimate`/
  `gitBranch`. Тесты обновлены (курсор/футер/git), `make check` PASS;
  коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Паритет TUI с pi и models.yaml (`D-30`, PLAN-0012, WE-0017): провайдеры/
  модели вынесены в `~/.we/models.yaml` (JSON `models.json` второй), миграция
  старого формата с сохранением комментариев; keybindings (`keybindings.yaml`,
  меню `/settings` Keybindings), SGR mouse (колесо/клик, `mouse`), редактор
  (стрелки/Home/End/Ctrl-слова/история/мультистроки/Tab-автодополнение `/` и
  `@`/PgUp-PgDn/Shift+Tab thinking), slash-команды сессий/`/hotkeys`/
  `/help`/`/scoped-models`/`/copy`/`/tree`, футер; тесты и `make check`
  PASS; живой `~/.we` мигрирован (6 провайдеров). Коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Оформлены первые bugs-документы: `doc/ai/bugs/0001.tui-cursor-hidden.md`
  (скрытый курсор, закрыт `29f9d44`) и
  `doc/ai/bugs/0002.tui-resize-no-redraw.md` (нет перерисовки при resize,
  закрыт `67adde1`): симптом, воспроизведение, первопричина, пакеты,
  исправление, регресс-тесты (`TestRawRenderShowsCursorAtEditor`,
  `TestRenderRawAdaptsToResize`), влияние/риск, стенды, остаток, журнал.
  `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Исправлен дефект TUI: в raw-режиме курсор скрывался (`?25l`) и не
  позиционировался в редакторе; теперь курсор видим (`?25h`) и
  устанавливается в конец строки ввода (`\x1b[<row>;<col>H`), при выходе
  восстанавливается. Добавлен тест `TestRawRenderShowsCursorAtEditor`;
  `make build`/`make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Платформы (`D-29`, PLAN-0011, WE-0016): Linux — любой современный
  дистрибутив (списки дистрибутивов из документации убраны); Windows —
  `make build-windows`, `make wine-smoke`/`TestWindowsWineSmoke` (без wine —
  SKIP; wine установлен — smoke PASS); macOS — только планы, не цель.
  README RU/EN: раздел о ПО для сборки. `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- В approval-диалог TUI добавлена опция глобального разрешения
  (`ApprovalGlobal`, ключ `g`/`global`/`always`) с сохранением в
  пользовательский scope (`~/.we/permissions.yaml`, `user.rules`);
  обновлены core/TUI/спеки/руководства, тесты global grant PASS; `make
  check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- ОС-песочница Linux `REQ-SEC-040` (WE-0015, PLAN-0010): добавлен
  `internal/tools/sandbox.go` — probe `/usr/bin/bwrap`, `SandboxKind()`
  (`linux-bwrap`/`none`), обёртка strict shell-команд (read-only root,
  rw bind только workspace, private `/tmp`/proc/dev, маскирование
  `~/.ssh/.aws/.gnupg/.kube/.we/.config/gcloud` и `WE_AGENT_DIR`, сеть в
  отдельном namespace, `--die-with-parent`); `ApprovedPolicy`/full-access
  обходят обёртку явным решением; `we doctor` показывает фактический
  `sandbox`. Тест `Test_OS_SandboxLinuxBwrap` (inside/outside/agent-mask/
  full-access) PASS; `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Закрыт остаток PLAN-0008 по комментариям: `tools/confdocs` генерирует
  `internal/config/docs_gen.go` из go doc комментариев полей `Config`/
  `RedactionConfig`/`Provider`/`Model`; `Docs()` использует генерацию;
  `make confdocs`/`make confdocs-check`, проверка в `make check`. Тесты и
  `make check` PASS; коммит локальный.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Релизные команды (WE-0014, PLAN-0009): расширен `internal/session`
  (Delete/Rename/Fork/Export/Import, Name/Messages в Info), добавлен CLI
  `we session list|show|export|import|delete|fork|rename` (--json,
  --session-dir, --overwrite, --name; экспорт 0600) и `we doctor`
  (--json, --config, --session-dir, --probe-local/--probe-api, --strict;
  конфиг/провайдеры/credential presence без значений/permissions/
  redaction/sandbox/session-dir; ошибки без секретов). Help-спеки,
  тесты lifecycle/doctor/probe/secret-leak PASS; `make check`/`make build`
  PASS; коммит локальный (D-07/D-10).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Выполнены указания Автора: `CODING-STANDARD.md` перенесён в
  `doc/CODING-STANDARD.md` (ссылки/гейты обновлены); добавлены корневые
  `FEATURES.md`/`FEATURES.pdf` (оформление по образцу `ai-rnd`, краткий
  обоснованный перечень возможностей/изюминок, отпечаток
  `FEATURES-SHA256`, `D-28`, `REQ-DOC-030`, `AC-DOC-02`, `make
  features-pdf`, проверка в `check-scaffold`). Зафиксированы `D-27`,
  `REQ-CFG-009/010`, `REQ-TUI-004/005`, `AC-CFG-05`, `AC-TUI-02` (план
  0008): полное управление конфигурацией CLI/TUI, меню `/settings`,
  «на лету», комментарии из go doc, Escape-цвета/темы по образцу `cterm`
  (`cdialog` — только опыт). Реализован первый срез: `theme` в файле конфигурации,
  `we config get/set/unset/theme`, 13 встроенных + пользовательские
  YAML/JSON темы, SGR-окраска TUI, `/theme`, `/settings`, `/reload`,
  тесты. `make check` PASS; коммиты локальные (D-07/D-10).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Директива Автора «все файлы конфигурации по умолчанию YAML, JSON —
  второй вариант» закреплена в `D-26`, `REQ-CFG-001/002/008`,
  `AC-CFG-01/04`, `SPEC-B` §2.0a, `SPEC-C/D/F/O/T/H` (PLAN-0007).
  Реализовано: `internal/config/auth.go` — `~/.we/auth.yaml` по умолчанию
  (JSON `auth.json` второй/legacy, сохраняет формат), `internal/perm` —
  `~/.we/permissions.yaml`/`.we/permissions.yaml` по умолчанию (JSON
  второй/legacy), guard защищает новые имена, `goccy/go-yaml` —
  прямой модуль в `pkg/EXTERNAL.md`; тесты YAML/JSON/legacy/project
  narrowing; справка/man/README обновлены. `make check` PASS; коммит
  локальный (D-07/D-10).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Первый вертикальный срез TUI (`WE-0007`, PLAN-0006): `internal/tui`
  (raw-режим на stdlib/Linux termios без новых зависимостей + line-режим
  для не-TTY/тестов), заголовок/транскрипт/редактор/футер, slash-команды
  `/help`, `/quit`, `/mode`, `/full-access`, `/model`, `/permissions
  list|allow|deny|revoke|reset|mode` (тот же `perm.Service`), `/redaction
  status|on|off|preview`; `tuiApprover` (once/session/project/deny);
  applet `we tui`, no-args на TTY запускает TUI, executor использует
  `core.Run` с правами/redaction/approver. Добавлен CLI `we redaction
  status|preview|on|off`. Тесты `internal/tui`/`cmd` PASS, `make check`
  PASS; коммит локальный (D-07/D-10).
- Телеметрия подтверждена как отсутствующая полностью (`I-13`,
  `REQ-SEC-025`); маскирование чувствительных данных default-on (`I-20`,
  `D-25`, ADR-0010); права default-chat и единый механизм (`I-19`,
  `D-23`/`D-24`, ADR-0009).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Безопасность и права (`D-23`/`D-24`, ADR-0009, RS-0003, планы
  0004/0005): верхнеуровневая идея `I-19` в `IDEA.md`; `SPEC-F` расширена
  моделью угроз и `REQ-SEC-030..043` (workspace/symlink, su/sudo/
  привилегии, деструктивные команды, сеть/env/секреты, защищённые
  конфиги/hooks/Git/CI, порядок авторизации, trust handoff, лимиты,
  песочница ОС, субагенты, хранение прав). Реализованы `internal/tools`
  guard (Policy strict/approved/full, symlink-канонизация, protected/
  secret paths, shell guard, санитизированное env), `internal/perm`
  (единый сервис/хранение `~/.we/permissions.json` 0600, проектный
  `.we/permissions.json` только deny/ask), `internal/core` (default
  `chat`, fail-closed, `Permissions`, `Approver`, scopes once/session/
  project/deny), CLI `we permissions list|allow|deny|revoke|reset|mode`,
  флаги `--full-access`/`--yolo`/`--auto` с предупреждением.
- Маскирование чувствительных данных (`D-25`, ADR-0010, RS-0004,
  PLAN-0005): `I-20`, `REQ-SEC-044..047`; `internal/redact` (обратимые
  токены, детекторы секретов/email/URL/ФИО/СНИЛС/ИНН/username/абсолютных
  путей, allowlist/tags/entities, default-on), интеграция в `internal/core`
  (маскирование исходящих system/history/prompt/tool results/args/tools,
  восстановление финального текста/tool args/событий, маскированная
  история/сессии) и `we run`; конфиг `redaction.*`.
- Тесты: guard/symlink/secrets/env/commands, perm precedence/storage,
  core default-chat/approver/rules, CLI permissions round-trip, redact
  round-trip и core boundary/tool-call decode. `go test ./...` PASS;
  `make idea-pdf`/`idea-check` PASS (принципов 20/20). Каждая
  сессия/сессия-песочница: отсутствие телеметрии зафиксировано в
  `IDEA`/`SPEC-F`/`SPEC-B`. Коммиты локальные (D-07/D-10).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Реализована директива Автора `D-22` (PLAN-0003, `WE-0009`):
  `-h|--h` — краткая справка (Usage + flag-стиль список опций);
  `-help|--help`/`we help` — полная английская справка (Description,
  Commands, Environment, Flags, Examples) для `we`, `run`, `config`
  (`provider|model|wizard`), `models`, `auth` (`status|set|logout`),
  `version`, `help`; работает без конфига/сети/ключей; `we help nope` —
  код 2. Добавлены man-страницы `doc/man/we.1` (EN) и
  `doc/man/we.ru.1` (RU), `scripts/check-man.sh`/`make man-check` (в
  `make check`), копирование man в `dist/docs/<version>/man` (`make
  docs`), тесты `internal/cmd/help_test.go`. `make check`/`make docs`
  PASS; коммит локальный (D-07/D-10).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Реализован мульти-провайдерный слой (`WE-0008`, PLAN-0002,
  `ADR-0008`/`D-20`): `internal/config` — `providers`/`models`,
  `default-model`, `provider/model[:thinking]`, валидация, нормализация
  legacy, `Resolve`/`ListModels`/`ResolveAPIKey`, сервис конфигурации
  (`Service` с операциями и `Wizard`, запись с сохранением комментариев/
  ключей через `yconf.RewriteCommented`); `internal/llm` — фабрика
  `NewClient` и адаптеры `anthropic-messages`, `openai-completions`,
  `google-generative-ai`, `ollama`; CLI — `we config provider/model
  add|edit|remove|list|default`, `we config wizard` (credential через
  stdin без эха), `we models`, выбор модели в `we run` с явной ошибкой
  для неизвестной модели; secrets только в env/auth.json (0600).
- Тесты: ≥4 API × 16 моделей round-trip YAML/JSON, legacy-миграция,
  CRUD/credential/comment-preservation, mock-адаптеры всех 4 API,
  CLI-сценарии wizard/models/run. `make check`/`make build`/`go test
  ./...` PASS; README пакетов обновлены. PLAN-0002.*`. Коммиты
  локальные (D-10), push не выполнялся (D-07).
- Принята директива Автора по справке CLI (`D-22`): `-h`/`--h` —
  краткий flag-list, `-help`/`--help`/`help` — полная английская справка
  с описанием/env/флагами/примерами; man-страницы RU+EN. Обновлены
  `SPEC.md` (`REQ-CLI-005`), `SPEC-D` §2.2/§2.4, `SPEC-Q` (`AC-CLI-04`),
  `SPEC-H/N/M`, `DECISIONS.md`; реализация — `WE-0009`/PLAN-0003.
  Правки Автора в `IDEA.md`/`IDEA.pdf` включены как есть (`D-08`).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- В git-flow закреплён английский текст коммитов (`D-21`): обновлены
  `AGENTS.md` §8, `CODING-STANDARD.md` §2.1, `SPEC-L` `REQ-PROC-005`,
  `.githooks/commit-msg` (запрет не-ASCII/кириллицы). Выполнена правка
  истории `main` и `develop`: русскоязычные merge-сообщения переведены
  на английский с сохранением графа/петель. Коммит в `develop` (D-10),
  push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Зафиксированы мульти-провайдерная конфигурация и выбор моделей
  субагентами (`ADR-0008`, `D-20`): произвольное число моделей (без
  жёсткого лимита; приёмка ≥4 API × ≥16 моделей), разные API,
  `provider/model[:thinking]` и `default-model`; мастер через CLI-флаги/
  подкоманды и TUI эквивалентно; субагент без модели наследует текущую,
  с явной `model` — заданную. Обновлены `SPEC.md`, `SPEC-B/C/D/H/Q`,
  `doc/ARCHITECTURE.md`, `TODO.md` (`WE-0008`). Коммит в `develop`
  (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Zero-config конфигурация и auth по `D-18`/`D-12`: подключены
  `github.com/azorg/cterm/pkg/yconf` и `github.com/azorg/xlog`; добавлен
  `internal/config` (Config, Default, Load/Save/Migrate/Reset, env
  `WE_*`, YAML-комментарии, JSON), `auth.json` (0600, `save/load/delete`),
  `internal/log` (обёртка xlog).
- CLI: `we config init/show/validate/migrate/path/reset`,
  `we auth status/set/logout`; top-level zero-config флаги `--genconf`,
  `--genconf-yaml[=FILE]`, `--genconf-json[=FILE]`, `--showconf`,
  `--mkconf`, `--updateconf`, `--backup`, `--no-comments`, `--reset`,
  `--agent-dir`; `we run` берёт defaults/конфиг/`~/.we/auth.json`, если
  нет env/флага. Тесты config/auth/CLI PASS, `make check` PASS;
  коммит в `develop` (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Ядро отделено от UI (`ADR-0007`, `D-19`): `internal/core` теперь
  UI-agnostic (`Run` → `Result{Text,Messages}`, `OnEvent(Event)` вместо
  Stdout/Stderr, `History`), добавлен `internal/session` (JSONL
  Save/Load/Latest/List, 0600/0700, `WE_SESSION_DIR`); CLI `run` подписан
  на события и поддерживает `-c/--continue`, `--session/--session-id`,
  `--session-dir`, `--no-session`. Будущие web/Fyne-GUI фронтенды
  используют то же ядро; Fyne/CGO — только в отдельном GUI-бинаре.
- Обновлены `doc/ARCHITECTURE.md`, `SPEC-A` (`REQ-ARCH-006`),
  `doc/ai/adr/README.md`, тесты (`core`, `session`, `cmd`).
  `make check` PASS; коммит в `develop` (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Self-hosting smoke (live opencode.ai, `deepseek-v4.1-flash`): `we run
  --auto` в чистом temp-каталоге создал `main.go` (fmt.Println «привет»),
  запустил `go run main.go`, получил вывод `привет` и подтвердил
  отсутствие лишних файлов — код 0. Агентный CLI-контур пригоден для
  продолжения разработки через `we run`/`we -p` (`--auto` для shell).
  Остающийся паритет pi (TUI `SPEC-T`, сессии/`--continue`, конфиг-мастер,
  расширения) — следующие этапы; коммит не требуется (изменений в
  репозитории нет).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Агентный цикл и инструменты для self-hosting: `internal/tools` (read,
  write, edit, bash, grep, find, ls; JSON Schema; защита выхода из workdir;
  лимиты вывода/таймауты), `internal/core` (цикл LLM↔инструменты,
  tool_use/tool_result, permissions ask/accept-edits/full-access,
  контекст AGENTS.md/CLAUDE.md, лимит шагов), `internal/cmd/run` переведён
  на цикл (`--auto`/`--permission-mode`, `--max-steps`, `--max-tokens`).
- Живые smoke на opencode.ai (`deepseek-v4.1-flash`): `we run --auto
  "привет"` — ответ получен; в temp-каталоге `read note.txt` → `write
  result.txt` — файл создан с содержимым `hello-from-note`. Тесты:
  `internal/tools`, `internal/core`, `internal/llm`, `internal/cmd` PASS
  (`-race` PASS), `make check` PASS. Коммит в `develop` (D-10), push D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Первый рабочий вертикальный срез LLM: `internal/llm` (Anthropic
  Messages-совместимый клиент OpenCode Go: `x-api-key`, `x-opencode-session`,
  `anthropic-version`, разбор `text`/`thinking`, ошибки без секретов,
  таймаут/лимит тела), `internal/cmd/run` (`we run` и `-p/--print`,
  `--provider/--model/-m/--base-url/--api-key/--mode/--max-tokens`), тесты.
- Живой smoke: `we run --max-tokens 512 "привет"` к
  `https://opencode.ai/inference/go/anthropic` (модель
  `deepseek-v4.1-flash`) — ответ получен («Привет! ...»), код 0.
  `make build` → `bin/we` (6.4M), `make check` PASS. Коммит в `develop`
  (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Добавлен первый исполняемый каркас `cmd/we` + `internal/cmd` (подход
  CLI-апплетов `D-14`/ADR-0004): `Main` с `--help/-h`, `--version/-v`,
  апплетами `version`/`help`, кодами 0/1/2, внедряемыми потоками IO;
  `doc.go`/`interface.go` по CODING-STANDARD; тесты парсера/команд.
- Сборка: `make build` → `bin/we` (1.6M), `./bin/we --version` печатает
  `we 0.0.1+<hash> (build ...)`; zero-config проверен с пустым HOME.
  Сгенерированы README пакетов `cmd/we`, `internal/cmd` (README.md/.txt);
  `make check` PASS. Коммит в `develop` (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Добавлен пакет `version` (`github.com/azorg/we/version`) по образцу
  `cterm/version`: `DEFAULT_VERSION=0.0.0`, `Version/GitHash/BuildTime`,
  `BuildInfo()`, `doc.go` (пояснительная go doc), `interface.go` (контракт
  компонента), тесты; README.md/README.txt генерируются из go doc.
- Исправлен `go.mod` (добавлен `module`), Makefile `build` передаёт
  `-X github.com/azorg/we/version.{Version,GitHash,BuildTime}`, `readme`/
  `readme-check` проверяют оба README; обновлены `doc/ARCHITECTURE.md`,
  `SPEC-M`, `SPEC-R`. Проверки: `go test ./...`, `go vet ./...`, `gofmt`,
  `make check` — PASS. Коммит в `develop` (D-10), push по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Создана первая SPEC 0.0.1: `doc/SPEC/SPEC.md` + приложения A–U
  (включая `SPEC-T` — нескромное повторение TUI pi 1.10.0); PLAN-0001 +
  находки, реестр планов; RS-0001 (CLI/TUI/API аналогов) и
  0002 (внутренняя архитектура pi/opencode/codewhale).
- Архитектура `we`: `doc/ARCHITECTURE.md` (Go-пакеты/потоки/границы),
  ADR `doc/ai/adr/0001..0006`, `D-17` (ADR отдельно от SPEC);
  `SPEC-A` — требования к архитектуре.
- Нормативные добавления: `D-18` zero-config (установка — копирование
  `we` в PATH; `--genconf*`/`--mkconf`/`--updateconf`/`--backup`/
  `--no-comments`/`--showconf`/`--reset` по опыту cnet/cchat/cterm);
  `D-13` xterm-слой, `D-14` идея CLI-апплетов, `D-15/D-16` TUI уровня pi.
  Подключены источники xlog/yconf/yterm? (xlog, yconf/confdoc/genconf,
  cterm-утилиты; cnet/pkg/xterm адаптация; cnet/internal/cmd идея).
- В `CODING-STANDARD.md` §3.3/3.3a внесено правило: `interface.go` —
  описание структурного компонента/контракта пакета, `doc.go` —
  пояснительная go doc документация (English).
- Проверки: `make check` PASS (idea-check PASS), `plan_check.py` PASS;
  `IDEA.pdf` пересобран; домашние/внешние пути из публичных документов
  убраны. Коммит(ы) в `develop` (D-10), push — по D-07.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Взяты на борт `github.com/azorg/xlog` и переиспользуемые pure-Go
  пакеты/паттерны открытых пилотов (`cterm/pkg/yconf`, `confdoc`,
  `genconf`, `atomicwrite`, `duration`, `expandhome`, `flagoptional`;
  `cterm/pkg/vt` — кандидат; `cdialog` — PTY/матрица, без runtime).
  Записано `D-12`, обновлены `IDEA.md`, `pkg/EXTERNAL.md`, DECISIONS;
  `IDEA.pdf` пересобран; дополнительно решены `D-13` (`cnet/pkg/xterm` —
  основа CLI/REPL-слоя) и `D-14` (идея CLI-апплетов `cnet`, без импорта и
  symlink-алиасов). Коммит в `develop` (D-10), не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Убраны ссылки на закрытый файл со списком пилотов из `IDEA.md`,
  `AGENTS.md`, `PLAN.md`, `doc/ai/quality/DECISIONS.md`; заменены на
  обезличенное «закрытый список пилотов `ai-rnd`»/«правило публичности».
  `IDEA.pdf` пересобран, `make check` — PASS. Коммит в `develop` (D-10),
  не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Убраны упоминания внешнего пути из `IDEA.md` и `AGENTS.md`; ссылка на
  сравнительную таблицу оставлена без внешнего пути. `IDEA.pdf` пересобран,
  `make check` — PASS. Коммит в `develop` (D-10), не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Убраны домашние/абсолютные пути к `ai-rnd` из документов, Makefile,
  скриптов и `tools/build_idea_pdf.py`: ссылки — просто `ai-rnd`;
  дефолты инструментов — относительный сосед `../ai-rnd`/`AI_RND`.
  `IDEA.md`/`IDEA.pdf` обновлены, `make check` — PASS.
  Коммит в `develop` (D-10), не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Языковая политика (`D-11`): все комментарии и сообщения — English
  (Makefile/скрипты/хуки/агенты переведены); русский — только
  `IDEA.md`/`doc/SPEC/` (SPEC пока русский, перевод на EN отложен) и
  рабочие документы `doc/ai/**`/`AGENT-LOG.md`. Обновлены
  `CODING-STANDARD.md` §2, `AGENTS.md` §2, `doc/ai/STATE.md`,
  `doc/ai/quality/DECISIONS.md` (`D-11`); `make help` на английском.
  Коммит в `develop` (D-10), не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Исправлен `make help`: вместо `column` (в `LC_ALL=C` экранировал
  кириллицу как `\xd1...`) используется `awk`-форматирование
  target/description; вывод снова читаемый UTF-8. Коммит в `develop`
  (D-10), не запушен (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Введён собственный git-flow `we` (`D-10`): `main` — стабильная линия
  этапов (только merge-коммит из `develop`), `develop` — ветка
  разработки (SPEC, корректировки IDEA, код), MR `develop`→`main` после
  этапов. Обновлены `AGENTS.md` §8, `doc/ai/quality/DECISIONS.md`,
  `doc/ai/STATE.md`, `PLAN.md`. История приведена к петле: `main` =
  Initial commit + merge-коммит «первичная IDEA и каркас We Extend (we)
  готовы»; текущая рабочая ветка — `develop`. Коммиты локальные (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Введено `D-09`: миссия/манифест IDEA — информативный фон, не требования
  SPEC; из миссии в SPEC переносится практический нормативный фокус —
  удобство свободной эксплуатации для каждого (`REQ-UX-001`/`AC-UX-001`).
  Обновлены `IDEA.md` (§1.10, §3.1, §9.6), `doc/SPEC/README.md` §4.11,
  `doc/ai/quality/DECISIONS.md`, `TODO.md` (`WE-0006`); `IDEA.pdf`
  пересобран. Коммит локальный (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- В `IDEA.md` добавлена §1.9 «Манифест»: равный доступ к технологиям,
  наука и техника как общее достояние, открытые стандарты/свободный код/
  переносимые данные, решения за теми, кто создаёт и поддерживает, ИИ для
  творчества/спорта/науки/искусства. Явных политических деклараций и
  призывов нет. `IDEA.pdf` пересобран. Коммит локальный (D-07).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Введено `D-08`: правки Автора в рабочем дереве/индексе включаются в
  коммиты как есть (не откатывать/не исключать), включая `ChangeLog` и
  `CODING-STANDARD.md`. Обновлены `AGENTS.md` §0/§7, `D-08`,
  `doc/ai/STATE.md`. Правки Автора (`CODING-STANDARD.md` версия `0.1`,
  `ChangeLog`) закоммичены отдельным коммитом с пометкой авторства.
  Коммиты локальные, не запушены (`D-07`).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Временно введено положение о `push` (`D-07`): только по явному указанию
  Автора или самим Автором; агент коммитит локально и не пушит
  автоматически. Обновлены `AGENTS.md` §8, `doc/ai/STATE.md`,
  `doc/ai/quality/DECISIONS.md`. Коммит остаётся локальным (не запушен).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Из `IDEA.md` §8.2 и `D-01` убраны перечни вариантов имени; добавлено
  обоснование выбора `we` / We Extend (коллектив, две буквы/минимализм,
  «мы расширяем»/расширяемость, W.E., слоган про commons). `IDEA.pdf`
  пересобран.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- В `IDEA.md` добавлена §1.8 «Глобальная миссия (между строк)»: открытый
  инструмент без навязывания политических взглядов; замысел — лучшее
  будущее для человечества, где технологии освобождают время для
  творчества/спорта/науки/искусства (в т.ч. с ИИ), знания и инструменты
  открыты, а земля/ресурсы/планеты — общее наследие, а не собственность
  отдельных крупных владельцев. `IDEA.pdf` пересобран.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Зафиксирована роль `we` как публичного пилота каркаса `ai-rnd` и
  вторичная миссия (`D-06`): по мере работы обобщаемые уроки/правила/
  шаблоны/чек-листы/гейты/инструменты возвращать в `ai-rnd` отдельными
  изменениями/отчётами, не ослабляя правила `we`.
- Обновлены `IDEA.md` (роль, §1.5a, критерий вклада в ai-rnd, I-18,
  D-06, §6.8, §8.1, карта; восстановлена строка I-16 в карте), `AGENTS.md`
  (правило, конец сессии, чек-лист, ссылки), `doc/ai/STATE.md`, `PLAN.md`,
  `TODO.md` (`WE-0005`), `README.md`, `README.en.md`,
  `doc/ai/quality/DECISIONS.md`; IDEA.pdf пересобран.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Версия IDEA/PDF исправлена на `0.0.1` продукта `we` (`D-05`):
  локальный `tools/build_idea_pdf.py` берёт версию из `VERSION.txt` и
  сверяет поле `Версия` в `IDEA.md`; `scripts/check-scaffold.sh` проверяет
  `IDEA.md`, `doc/SPEC/README.md` и `doc/SPEC/SPEC*.md` против
  `VERSION.txt`; PDF пересобран (kicker `WE EXTEND (WE) · IDEA · 0.0.1`,
  версия `0.0.1`, без версии ai-rnd).
- Зафиксирован рубеж `0.0.1`: версия не меняется до первой рабочей
  сборки, пригодной для эксплуатации; после — self-hosting (разработка
  `we` ведётся самим `we`). Обновлены `IDEA.md`, `AGENTS.md`,
  `doc/SPEC/README.md`, `doc/ai/STATE.md`, `doc/ai/quality/DECISIONS.md`
  (`D-05`), `PLAN.md`, `TODO.md`, `README.md`, `README.en.md`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Создан публичный репозиторий we (каркас ai-rnd, сценарий C):
  `AGENTS.md`, `CODING-STANDARD.md` (адаптирован: комментарии/go doc —
  English, пользовательская документация RU+EN), `IDEA.md`, `IDEA.pdf`,
  `Makefile`, `scripts/check-scaffold.sh`, `README.md`/`README.en.md`,
  `TODO.md`, `PLAN.md`, `doc/ai/STATE.md`, `doc/ai/quality/DECISIONS.md`
  (`D-01..D-04`), `agents/`, `.githooks/`, `pkg/EXTERNAL.md`,
  `doc/release/`, лицензия MIT.
- `IDEA.md`: принципы `I-01..I-16`, достаточность для SPEC, оценка
  эффективности с фактами (pi 1.10.0 — 103 663 строк кода; opencode
  v2.4.6 — 261 МБ бинарь), альтернативы, ограничения, риски, история,
  карта `idea:spec-map` (планируемые ID SPEC).
- Подключён `origin git@github.com:azorg/we.git`; начальный коммит remote
  (`Initial commit`, .gitignore/LICENSE) сохранён как база; локальные
  файлы добавлены поверх него.
- Проверки: `make idea-pdf`, `make check` — PASS (Go-код и SPEC — SKIP,
  следующий шаг); IDEA.pdf содержит отпечаток `IDEA-SHA256`.
- Код и SPEC не создавались: порядок IDEA → SPEC → код.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Эмблема `we` (`D-52`): выбран ASCII-вариант 4 (блочный `WE` +
  `We Extend the commons`, без звезды, ESC 256: зелёный `W` 71, красный
  `E` 160, кремовая подпись 230) и SVG-вариант 6 (кольцо кооперации);
  финальные файлы — `icon/we-ascii.ans`, `icon/we-ascii.txt`,
  `icon/we-icon.svg`; каталог `icon/variants/` удалён.
- Баннер вынесен в пакет `version`: `Banner(colors bool) []string`
  (`version/banner.go`, `banner_test.go`, `Interface.Banner`), совпадает с
  `icon/we-ascii.*`. TUI-приветствие (`internal/tui/tui.go`
  `startupWelcomeLines`) выводит цветной баннер, версию `we <BuildInfo>` и
  краткую справку; `NO_COLOR`/plain — без SGR.
- SPEC/гейты: `REQ-TUI-019` (`SPEC.md`), `SPEC-T` §2.1.2/§7, `SPEC-Q`
  `AC-TUI-01/02`, `SPEC-G/H/D`, SKILL `we-tui-testing` (`REQ-TUI-001..019`,
  `UI-001..UI-019`), `TUI-CHECKS.tsv` (`UI-019`), `TRACE-MAP/TRACE`,
  `scripts/tui-tmux-test.py`, golden `startup-80x24`; протокол
  `doc/ai/qa/0001.tui-pi-parity.md`.
- Проверки: `go test ./...` PASS, `make tui-pty-check` PASS,
  `make tui-tmux-check` 19/19 PASS, `make check` PASS.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Приветствие TUI уточнено (`D-53`): в баннере выводится только версия
  продукта `we <Version>` без хеша/времени сборки (`--version`/`-v`
  по-прежнему показывают полные build-данные). Обновлены
  `internal/tui/tui.go` (`startupWelcomeLines`), тесты
  `TestStartupWelcomeBanner`/golden `startup-80x24` (хеш/время не
  попадают в welcome), `SPEC.md`/`SPEC-T`/`DECISIONS.md`/`STATE.md`,
  `UI-001`/`UI-019`.
- SVG-эмблема `icon/we-icon.svg`: утолщены линии кольца (3.4→4.2) и
  символов `WE` (3.2→3.8) для лучшей читаемости в малом масштабе;
  геометрия подогнана под внутренний диаметр кольца.
- Проверки: `go test ./...`, `make tui-pty-check`, `make tui-tmux-check`
  (20/20), `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- CLI-поверхность (`WE-0057`, PLAN-0054, шаг 3.1, часть 1): добавлены
  `-r/--resume`, `--fork <path|id>`, `-n/--name`, раздельные
  `--session`/`--session-id` с проверкой сочетаний (`SPEC-D` §2.2), общий
  `sessionSelection`/`forkSession` в `internal/cmd/session_flags.go`;
  `--models <patterns>` (glob/fuzzy/`:thinking`, `config.FilterModelsByPatterns`)
  фильтрует `--list-models`, picker `/model` и цикл `Ctrl+P`
  (`app.model.cycle`); глобальный `--tui-mode` до команды; `/resume` без
  аргумента открывает picker сессий (строка/raw), `tui` принимает
  `--continue/--resume/--session/--session-id/--fork/--name/--models`.
- Тесты: `TestParseModelPatterns`, `TestMatchModelPattern`,
  `TestFilterModelsByPatterns`, `TestModelPatternsFilterPickerAndCycle`,
  `TestSessionPickerResumeAndInitialSessionName`,
  `Test_Main_RunSessionSelectionFlags`, `Test_Main_SessionFlagConflicts`,
  `Test_Main_ModelsPatternsListAndTuiModeGlobal`.
- Проверки: `gofmt`, `go vet ./internal/config ./internal/tui ./internal/cmd`,
  `go test ./internal/config ./internal/tui ./internal/cmd` PASS.
- Правки Автора (`D-54`, `REQ-TUI-021`, документация/TRACE/SKILL)
  включены отдельным коммитом как есть (`D-08`).

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- Приветствие TUI (`D-55`): версия в баннере выводится с git-хешем
  `we <Version>+<GitHash>` (например `we 0.0.1+abc1234`), без времени
  сборки; `--version`/`-v` показывают полные build-данные. Обновлены
  `internal/tui/tui.go`, `TestStartupWelcomeBanner`, golden
  `startup-80x24`, `scripts/tui-tmux-test.py` (`UI-019`), `SPEC.md`,
  `SPEC-T`, `DECISIONS.md` (`D-55`), `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`).
- Эксплуатационная документация (`D-54`): `doc/release/release-docs.tsv`
  содержит `manual`/`manual.en` (руководство по эксплуатации RU/EN из
  `doc/manual/manual.*.md`, справочник команд/опций — приложение A внутри);
  `introduction`/`admin-guide`/`user-guide`/`reference` помечены DEPRECATED
  и исключены из релизной сборки; `dist/docs` пересобран (`make docs`,
  6 файлов: manual/manual.en TXT/ODT/PDF).
- SPEC/гейты: добавлен `REQ-TUI-021` (секции `[Context]`, `[Extensions]`,
  `[Skill]` после баннера, PLANNED) с обновлением `SPEC-T/Q/G/H/D`, SKILL,
  `TRACE-MAP/TRACE`; `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- CLI-поверхность (`WE-0057`, PLAN-0054, шаг 3.1, часть 2): ресурсные
  флаги `-e/--extension`, `-ne/--no-extensions`, `--skill`, `-ns/--no-skills`,
  `--prompt-template`, `-np/--no-prompt-templates`, `--theme`,
  `--use-theme`, `--no-themes` для `run`/`tui`; явные пути расширений
  (`registerExtensionToolsWithPaths`, `explicitExtensionInfos`) грузятся даже
  при `--no-extensions` и невалидный путь — ошибка; `ext.LoadSkillPaths`/
  `LoadPromptPaths` и `tui.LoadThemePaths`; TUI-сессии хранят override-пути,
  уважают no-* discovery, `--use-theme` валидируется в CLI.
- Тесты: `TestLoadSkillAndPromptPaths`,
  `TestExplicitResourcePathsAndDisableDiscovery`,
  `Test_Main_ExplicitExtensionAndResourceFlags`.
- Проверки: `gofmt`, `go test ./pkg/ext ./internal/tui ./internal/cmd`
  PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- CLI-поверхность (`WE-0057`, PLAN-0054, шаг 3.1, часть 3): `--verbose`
  (WE_VERBOSE/WE_LOG_LEVEL=debug + startup-диагностика в stderr без секретов
  и без загрязнения stdout) и `--offline` (WE_OFFLINE=1) для `run`/`tui`,
  также как глобальные флаги до команды; offline пропускает MCP HTTP
  серверы с предупреждением и `doctor --probe-api`; правки Автора
  (`D-55` версия `we <Version>+<GitHash>`, `ChangeLog`) вошли в коммит
  0907a3f как есть (`D-08`).
- Тесты: `Test_Main_OfflineAndVerboseFlags`.
- Проверки: `gofmt`, `go vet ./internal/cmd`, `go test ./internal/cmd`
  PASS. Шаг 3.1 PLAN-0054 закрыт (кроме `--export`, он в шаге 3.3).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- CLI `--export <file> [out]` (`WE-0057`, PLAN-0054, шаг 3.3/3.1):
  `internal/cmd/export.go` — экспорт сессии по файлу или ID в HTML
  (по умолчанию, вывод выводится из `.jsonl` в `.html`) или JSONL (по
  расширению `.jsonl`), запись 0600, поддержка `-` для stdout; добавлены
  `-nc` и TUI `--full-access/--yolo/--auto`; справка/план/TODO/TRACE
  обновлены (`REQ-CLI-001` PASS, `REQ-CLI-004` partial — флаги расширений
  остаются).
- Тесты: `Test_Main_ExportSessionHTMLAndJSONL`, `Test_Main_ExportErrors`;
  полный `go test ./internal/cmd` PASS; `make trace`/`trace-check`.

## 2026-12-19 [Сб] (AI-ассистент) <agent>

- TUI-оформление (`D-57`): линейки редактора используют контрастный
  `rule`-цвет темы (все встроенные темы получили явный `rule`, fallback
  `accent`, контраст ≥4.5); футер — семантическая многоцветная раскраска
  (`internal/tui/footer.go`), тесты `TestFooterSemanticColors`,
  `TestCompactFooterColored`, `TestThemeContrastAllBuiltins`; перед
  баннером добавлена пустая строка; версия в приветствии
  `we <Version>+<GitHash>` без времени сборки (`D-55`).
- Сессии/документация (`D-56`): явно закреплено хранение сессий в
  `~/.we/sessions/<id>.jsonl` (`REQ-SES-001`, `SPEC-B` §3, `SPEC-D` §4),
  переопределения `--session-dir` > `WE_SESSION_DIR` >
  `config.session-dir`; руководство по эксплуатации RU/EN дополнено
  полным перечнем файлов конфигурации/состояния и путём сессий.
- Обновлены `SPEC.md` (`REQ-CFG-002`, `REQ-TUI-004`, `REQ-SES-001`),
  `SPEC-B/D/T/Q`, `TUI-CHECKS.tsv` (`UI-010`), SKILL, DECISIONS
  (`D-56`, `D-57`), `doc/manual/manual.{ru,en}.md`, `scripts/tui-tmux-test.py`;
  `make docs` пересобран.
- Проверки: `go test ./...` PASS, `make tui-tmux-check` 20/20 PASS,
  `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TUI-021` (секции загруженных ресурсов в стартовом приветствии,
  `D-57`): `internal/tui/resources.go` — `[Context]` (AGENTS.md/CLAUDE.md,
  роли), `[Extensions]` (расширения `~/.we/ext`/`.we/ext`/явные пути и MCP),
  `[Skill]` (SKILL.md) после баннера до версии; область
  `user/project/global`, путь, `none` при пустоте, без содержимого/секретов;
  `quiet-startup: false|true|header` (`config.Config`, env
  `WE_QUIET_STARTUP`, валидация/confdocs), `header` — компактная строка
  версии; `NoMCP`/`NoTools`/`NoContextFiles` учитываются.
- Тесты: `TestStartupResourceSections`, `TestQuietStartupConfigYAMLJSONAndEnv`,
  golden `startup-80x24` (`[Context]/[Extensions]/[Skill] none`), tmux
  `UI-021` (21/21); `TUI-CHECKS.tsv`/SKILL/протокол/TRACE/STATE/manual RU+EN.
- `D-56`: приоритет каталога сессий исправлен на `--session-dir` >
  `WE_SESSION_DIR` > `config.session-dir` > `~/.we/sessions`
  (`resolveSessionDir`), тест `TestResolveSessionDirPrecedence`.
- `D-57` правки Автора (темы/футер/пустая строка перед баннером, новые
  ожидания `UI-010`/`UI-012`); tmux-скрипт: `UI-010` после redraw и
  нормализованный SGR, `UI-012` новые цвета `pi`, `UI-009` передаёт
  `XDG_DATA_HOME` для managed node pi.
- Проверки: `go test ./...`, `make tui-tmux-check` (21/21), `make trace`,
  `make confdocs-check`, `make check`.
- Дополнение: MCP-сводка для секции `[Extensions]` перенесена в
  `internal/cmd/mcp_runtime.go` (`mcpResourceSummary`) и передаётся в TUI
  через `Options.MCPResources` (граница `arch-check`: TUI не импортирует
  `pkg/mcp`); e2e-сборка получила `-X version.GitHash` для `UI-019`;
  `TestMCPResourceSummaryScopes`; `make check` PASS (tmux 21/21, e2e 17/17).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- CLI-поверхность (`WE-0057`, PLAN-0054, шаг 3.2): добавлены top-level
  алиасы `we pack [export|import|pack]`, `we list`, `we install`,
  `we remove`, `we uninstall`, `we update` (`internal/cmd/pack_surface.go`),
  help-спеки и тесты; `update` в 0.0.1 явно fail-closed (`no update channel
  configured`), без молчаливого успеха; `REQ-CLI-003` → PASS, план/TODO
  обновлены; `make readme`.
- Тесты: `Test_Main_PackListInstallRemoveAliases`,
  `Test_Main_UpdateFailsClosedAndHelp`.
- В коммит включены правки Автора (`D-58`, `REQ-TUI-022`/PLAN-0058,
  `we ls` и глобальный `--resume <id>`, тест `Test_Main_LsAndResumeShortcut`,
  обновления SPEC/SKILL/протокола) как есть (`D-08`); `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TUI-022` (`D-58`, PLAN-0058): единый реестр команд TUI
  (`internal/tui/command_registry.go`) — `commandSpec` (имя, группа,
  краткое/полное описание, usage, аргументы/подсказки, примеры, обработчик,
  динамические команды); `handleCommand` и `/help`/`/help <cmd>`/
  `/<cmd> -h|--help` (без выполнения) работают через реестр; `layout.go`
  строит `/`-меню и аргументное автодополнение (`/model`, `/thinking`,
  `/permissions`, `/redaction`, `/theme`, `/mode`, `/trust`, `/mcp`,
  `/resume`, `/export`, `/import`, `/help`, `/login`, `/logout`) из того же
  реестра; динамические `/skill:<name>`/`/<prompt>` включены, конфликт с
  встроенной — приоритет встроенной + предупреждение; неизвестная команда
  предлагает ближайшие.
- Тесты: `command_registry_test.go` (`TestCommandRegistryCompleteAndSingleSource`,
  `TestCommandHelpUnknownAndNoExecution`, `TestCommandArgumentCompletions`,
  `TestDynamicCommandConflictWarningAndCompletion`), golden `help-80x24`,
  tmux `UI-022`; `TUI-CHECKS.tsv`/SKILL/протокол/PLAN-0058/TRACE/manual RU+EN.
- Правки Автора (D-58/REQ-TUI-022, стоимость/контекст в футере, порядок
  блоков приветствия, golden/SPEC/manual) включены как есть (`D-08`).
- Правки Автора в этом коммите: `approval.go`/диалог подтверждений,
  футер `cost:` только при тарифе + `ctx:<p>/<total>` human-формат,
  порядок блоков приветствия, D-58/SPEC/manual/golden/скрипты — включены
  как есть (`D-08`); `make check` PASS (tmux 22/22).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-SKILL-001` (PLAN-0053, шаг 3.4): `pkg/ext.ValidateSkill`/`ResolveSkillFile`
  (frontmatter `name`/`description`, имя по правилам, непустое тело, NUL);
  TUI `loadResources` пропускает невалидные скилы с предупреждением;
  `enable-skill-commands` в `config.Config` (YAML/JSON, default true,
  `WE_ENABLE_SKILL_COMMANDS`), `we config get/set/unset enable-skill-commands`;
  отключение убирает `/skill:<name>` из реестра/исполнения, оставляя скил
  ресурсом; `we ext lint <skill-dir|SKILL.md>` валидирует standalone-скилы
  (текст/JSON); manual RU/EN, TRACE/PLAN-0053.
- Тесты: `TestValidateSkill`,
  `TestEnableSkillCommandsConfigYAMLJSONAndEnv`,
  `TestSkillValidationAndEnableSkillCommands`,
  `Test_Main_SkillLintAndEnableCommandsConfig`.
- Проверки: `make confdocs`, `go test ./...`, `make trace`, `make check`.
- В коммит включены новые материалы Автора
  (`doc/ai/plans/0059.plan-tui-message-highlighting-research.md`,
  `doc/ai/research/0006.tui-message-highlighting.md`) как есть (`D-08`).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- PLAN-0058 (`REQ-TUI-022`) шаг 3.5: добавлено приложение
  `doc/SPEC/SPEC-V-tui-commands.md` (полный перечень встроенных
  TUI-команд по группам), обновлены `doc/SPEC/README.md`, `SPEC.md`
  (`SPEC-A..V`), manual RU/EN и man-страницы RU/EN (секции TUI COMMANDS /
  КОМАНДЫ TUI); гейт `scripts/commands-check.sh`
  (`make commands-check` в `make check`) сверяет реестр
  `internal/tui/command_registry.go` с SPEC-V, manual RU/EN, man RU/EN и
  golden `help-80x24.txt`. PLAN-0058 закрыт.
- Проверки: `make commands-check` (32 commands), `make scripts-check`,
  `make man-check`, `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- Правки Автора по приветствию (`v<Version>+<GitHash>`, отступ строки
  версии под слоганом, `icon/we-ascii.*`, golden/тесты) синхронизированы:
  обновлены `scripts/tui-tmux-test.py` (`UI-019`/`UI-021`), SPEC/SPEC-T,
  manual RU/EN, TUI-CHECKS/протокол/STATE, уточнение в `DECISIONS` (`D-55`);
  `go test ./e2e`, `make tui-tmux-check` (22/22) PASS.
- Включены правки Автора: `scroll-lines` (1..3, default 3) для шага колеса
  мыши в TUI, конфиг/env/`we config`, тест `Test_ScrollLinesConfigValidation`,
  manual RU/EN; включены как есть (`D-08`).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `/settings` TUI: добавлены пункты `12 Skill commands` (переключение
  `enable-skill-commands` с сохранением в конфиг) и `13 Scroll lines`
  (выбор 1..3 для `scroll-lines`); тест
  `TestSettingsMenuSkillCommandsAndScrollLines`, manual RU/EN.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- Правки Автора `D-62` (плавная прокрутка `Ctrl+Up/Down` на шаг
  `scroll-lines`, keybindings `tui.altScreen.lineUp/lineDown`,
  `TestCtrlUpDownSmoothScroll`, SPEC-B/SPEC-T/DECISIONS) включены как есть
  (`D-08`); manual RU/EN дополнен; `make check` PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TERM-001` / PLAN-0054 шаг 3.4 (срез): новый пакет
  `internal/cliui` (stdlib, идеи cnet/pkg/xterm): `IsTerminal`, `MakeRaw`,
  `TermSize`, `ReadByteTimeout`, `NotifyResize`, `ReadLine`, `ReadSecret`
  (скрытый ввод без эха на TTY), `History`; TUI `terminal_*` стали тонкими
  обёртками над `cliui`, line-mode использует `cliui.ReadLine`, CLI
  `we auth set/login` на TTY запрашивает API-ключ без эха (пайп —
  `--api-key-stdin`); тесты `internal/cliui/cliui_test.go`,
  PTY-смоук `scripts/cli-pty-test.py` (`make cli-pty-check` в `make check`);
  manual RU/EN, TRACE/PLAN-0054.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-LLM-010`: HTTP-клиент LLM по умолчанию (`defaultHTTPClient`,
  Anthropic тоже переведён на него) — timeout 90s, proxy/NO_PROXY через
  `DefaultTransport`, лимит 10 редиректов и запрет cross-host редиректов
  (`safeRedirectPolicy`, чтобы `x-api-key`/`Authorization` не утекали
  чужому домену); тесты `TestDefaultHTTPClientTimeoutAndSameHostRedirect`,
  `TestDefaultHTTPClientRefusesCrossHostRedirect`,
  `TestDefaultHTTPClientRedirectLimit`; TRACE `REQ-LLM-010` → PASS.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- TUI `/debug` (SPEC-T §4.2, `REQ-TUI-001`): команда в реестре
  (`internal/tui/command_registry.go`) выводит отладочную диагностику без
  секретов (version/model/session/cwd/mode/theme/thinking/redaction/
  scroll-lines/trust/skills/prompts); тест
  `TestDebugCommandShowsDiagnosticsWithoutSecrets`; SPEC-V, manual RU/EN,
  man RU/EN, golden `help-80x24`, `commands-check` (33 команды).
- Включены правки Автора: `REQ-TUI-023/024`/SPEC-T/SPEC-C/SKILL,
  подсветка строки версии `v...` в приветствии (`TestWelcomeVersionHighlight`)
  как есть (`D-08`).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TUI-024` (частично): TUI `@`-упоминания — автодополнение на границе
  токена (`([{<`` и пробел), fuzzy-ранжирование, `~/`, `@"..."` с
  пробелами, каталоги без пробела, PageUp/PageDown, Tab при закрытом меню;
  раскрытие нескольких текстовых `@path` при отправке (содержимое файла с
  лимитом 256K) и понятная ошибка для отсутствующего пути/кавычек
  (`internal/tui/attachments.go`); тесты `attachments_test.go`, tmux
  `UI-024`; manual RU/EN, TUI-CHECKS/SKILL/протокол.
- Остаток `REQ-TUI-024`: вложение изображений требует расширения контракта
  LLM `ContentBlock`/`core.Options` (мультимодальные content blocks) —
  нужно решение Автора.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TUI-024`/`REQ-LLM-013` (вариант 1 Автора): мультимодальные
  изображения — `llm.ContentBlock` image (`MediaType`/`Data` base64),
  `llm.MaxImageBytes` 5 MiB, `ImageMediaType`/`ImageBlock`,
  `core.Options.Attachments`/`ModelInput` (проверка `input` на `image`,
  лимит/base64), `tui.Executor` передаёт вложения; адаптеры Anthropic
  (`image.source`), OpenAI (`image_url` data URL), Google (`inlineData`),
  Ollama (`images`) в обычных и streaming-запросах; `@image.png` в TUI
  (`expandAtMentions`) и CLI (`expandAtInput`) прикрепляет изображение,
  текст `@path` встраивается как раньше; сессии сохраняют image-блоки
  (scanner 16 MiB), HTML-экспорт/compaction показывают `[image <media>]`;
  redaction не меняет base64.
- Оформлено: ADR-0011, `D-63`, `REQ-LLM-013`/`REQ-TUI-024` (PASS),
  `REQ-LLM-001` (обновлено), `SPEC-D` §6, manual RU/EN, TRACE.
- Тесты: `internal/llm/image_test.go`, `internal/core/attachments_test.go`,
  `TestFileStore_SaveLoadImageMessage`, `TestExpandAtMentions`,
  `TestLineModeAtExpansionAndMissingError`, CLI `@pic.png`; включены
  правки Автора `REQ-CFG-012` (SPEC/TRACE, коммит `7f931ee`) и README
  (WIP/ключевые слова) как есть (`D-08`).
- Проверки: `go vet ./...`, `go test ./...`, `make build`, `make trace`,
  `make readme`, `make check` PASS (tmux 23/23, cli/tui PTY).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-CFG-012` (`AC-CFG-03`, `D-64`, ADR-0012): `default-model`
  поддерживает явную ссылку, `last`, `default`, `auto`; `last-model` в
  `models.yaml` (round-trip yconf, `RecordLastModel`), `Resolve`/`DefaultModelRef`
  разворачивают селекторы (`last` с откатом на default/встроенную, `auto`
  — первая модель в отсортированном порядке, неизвестные значения —
  понятная ошибка); выбор модели в CLI (`--model`/`--provider`) и TUI
  (`/model`, пикер, Ctrl+P, настройки, сессия/импорт) сохраняет
  `last-model`; `/settings` п.2 и мастер (`Y|last|default|auto`,
  `--default-model`) отображают/редактируют селектор; субагенты резолвят
  через `Config.Resolve`.
- Тесты: `internal/config/default_model_test.go`,
  `internal/cmd/default_model_test.go`, `internal/tui/default_model_test.go`;
  SPEC-B/TRACE (`REQ-CFG-012` → PASS), manual RU/EN, man, help.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make confdocs`,
  `make build`, `make readme`, `make check` PASS (tmux 23/23).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-TERM-001`/PLAN-0054 п.3.4 (остаток line-mode): `internal/cliui`
  `ReadInteractiveLine` — raw-редактор строки с курсором/Home/End/Delete,
  историей (Up/Down, черновик), TAB-дополнением (callback), Ctrl+C-cancel,
  Ctrl+D/EOF, Ctrl+U/K/W, fallback `ReadLine` без TTY; TUI line/regular
  mode использует его с `completeLine` (команды/аргументы/`@`-пути);
  тесты `lineedit_test.go`, `TestLineModeCompleteLine`, PTY-сценарий
  `scripts/cli-pty-test.py` (TAB → `/thinking`, история, Ctrl+C, `/quit`).
- Обновлены TRACE, manual RU/EN, PLAN-0054.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make build`,
  `make readme`, `make check` PASS (cli-pty-check, tmux 23/23).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-OBS-001`/`REQ-E-040` (срез 3.7 PLAN-0055): `internal/cmd`
  `logging.go` — xlog `logfmt` debug-логи в `run` (start/finish/tool
  start/end) и `tui` executor (request/tool) только в stderr, без
  промптов/секретов/аргументов; `--verbose`, `--log-level` (глобально и
  `run`/`tui`), `WE_LOG_LEVEL`, `config log-level` с валидацией; исправлен
  дефект `internal/log.New` (xlog fallback на stdout при `Pipe=""` — теперь
  `Pipe="null"`, только переданный writer); тесты `logging_test.go`,
  `internal/log/log_test.go`, протокол `doc/ai/qa/0003.observability.md`,
  TRACE/manual/PLAN-0055.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make build`,
  `make readme`, `make check` PASS (cli-pty, tmux 23/23).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-CFG-009`/PLAN-0051 (срез 3.2): `we config get/set/unset` покрывают
  все поля `Config` — `tui-mode`, `quiet-startup`, `mouse`, `log-level`
  (валидация), `max-tokens`/`max-steps`, `session-dir`, `last-model`,
  `redaction.entities/allowlist/tags` (tags: `literal:TAG`, сортировка при
  get); `unset` сбрасывает к дефолтам; `/settings` пункты 14–22 для тех же
  ключей; redaction-опции применяются на лету (`redact.Engine.SetOptions`);
  исправлена очистка omitempty-ключей при `config.Save` (`removeKeyPaths`
  для `last-model` и `redaction.*`, yconf Rewrite их не удалял).
- Тесты: `internal/cmd/config_keys_test.go`,
  `internal/tui/settings_all_test.go`; TRACE/manual/PLAN-0051.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make build`,
  `make readme`, `make check` PASS (cli-pty, tmux 23/23).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-SES-002`/`D-38`/PLAN-0056 (срез 3.3–3.4): `session.FileStore.ForkPrefix`
  (форк с префиксом сообщений), TUI `/tree [filter]` — интерактивный picker
  (`default|all|user|assistant|noTools|tools`), выбор сообщения форкает
  сессию от префикса; `/fork [message-index]` (валидация диапазона),
  `/clone`; picker-состояние `tree` с навигацией/отменой/Enter; тесты
  `internal/session/store_test.go`, `internal/tui/tree_test.go`,
  `command_registry_test.go`; TRACE/manual RU+EN/PLAN-0056.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make build`,
  `make readme`, `make check` PASS (cli-pty, tmux 23/23).

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `REQ-SEC-035/044/046`/PLAN-0055 (срез 3.4): `core.PreviewRequest` —
  маскированный первый запрос провайдера (system/history/user/tools/
  attachments) без отправки; CLI `we run --preview-request` (работает без
  API-ключа, не создаёт клиент/сессию, JSON в stdout); TUI
  `/preview-request <prompt...>` через `tui.Options.Previewer` (с `@path`
  вложениями и маскированием); тесты `internal/core/preview_test.go`,
  `internal/cmd/preview_test.go`, `TestTUIPreviewRequestCommand`; SPEC-D,
  SPEC-V, manual RU/EN, man, golden `help-80x24`, `commands-check` (34
  команды), TRACE/PLAN-0055.
- Проверки: `go vet ./...`, `go test ./...`, `make trace`, `make build`,
  `make readme`, `make check` PASS (cli-pty, tmux 23/23).


## 2026-12-20 — финальная сессия 0.0.1 (AI-ассистент)

- Реализовано и проверено: MCP rug-pull hashes, config strict unknown keys,
  audit journal + CLI, limits.* (timeout/output/read/grep/memory/process/
  file-size/session tokens-cost-duration/parallel-subagents), managed
  policy/hooks, snapshots/restore, content secret scan, hidden Unicode,
  safe Git env, kill process group, Lua capability API + UI API/UIHost,
  extension hooks/events/commands, parallel subagents, TUI editor/paste/
  kill-ring/external editor, tool/thinking components, `!`/`!!`, retry/
  pending-zone, search overlay, differential DEC 2026/fullscreenExitOutput,
  trust modal, settings 1–32+limits+search, message highlighting `D-66`,
  wizard probe, `we diag`, `we audit`, `we snapshot`, rotated log file,
  extension author guide RU/EN, pilot 12/12, NFR/zero-config/UX/e2e/release
  protocols, provenance registry, parity/trace refresh, arm64/Windows builds.
- Проверки: `make check` PASS (tmux 23/23), `make test-race` PASS,
  `make e2e-matrix-check` 16/16 PASS, `make ext-pilot-check` 12/12 PASS,
  `make windows-check` PASS (Wine), `make docs` + `dist/CHECKSUMS.txt`
  check PASS, `TRACE.tsv` 168 rows (161 PASS/7 PROC).
- Релиз 0.0.1 подготовлен (`doc/ai/qa/0009.release-0.0.1.md`), локальный тег
  `v0.0.1`; push/merge в main — по решению Автора (`D-07`/`D-10`).
- Уроки возвращены в `ai-rnd`: `doc/ai/qa/0005.ai-rnd-return.md` и копия
  `ai-rnd/pilot/2026-12-20-we-stage-report.md`.

## 2026-12-20 — подготовка коридорного тестирования (AI-ассистент)

- По запросу Автора `~/.we` переименован в `~/.we-backup`; `~/.we`
  отсутствует (чистый старт).
- Web-исследование и замеры: `doc/ai/research/0007.llm-cost-energy.md`
  (DeepSeek API/OpenCode Go/Console цены 2026-12-20, TDP/Дж-на-токен,
  MLPerf Power/TokenPowerBench/ML.ENERGY, предварительные замеры
  Qwen4-35B-A3B на backpc RTX 3070 и bigpc RTX 3090).
- ADR-0014 (`doc/ai/adr/0014-model-cost-energy.md`) и `D-68`
  (ПРЕДЛОЖЕНО): `energy-j-per-token` с приоритетом над
  `power-watts`/длительностью, `we models energy|calibrate`,
  TUI `/energy`, опциональный шаг тарифов/энергии в мастере, CLI-флаги
  `config model add|edit`.
- SPEC: `REQ-CFG-013/014`, `REQ-LLM-014`, `AC-CFG-06`; обновлены
  `REQ-CFG-011`, `REQ-LLM-012`, `SPEC-B/D/T/V/Q/H/I`, `OPEN-18`;
  `TRACE-MAP.tsv`/`TRACE.tsv` — новые строки `PLANNED` (честно, до
  реализации PLAN-0061).
- Планы: `0060.plan-corridor-testing-0.0.1.md` (методика и 10 этапов
  коридора, ожидает Автора) и `0061.plan-model-cost-energy.md`
  (реализация тарифов/энергии/калибровки). `TODO.md`/`STATE.md`
  обновлены; локальный тег `v0.0.1` снят Автором ранее, push не
  выполнялся (`D-07`).
- Проверки: `make trace` PASS (172 rows: 161 PASS, 7 PROC, 4 PLANNED),
  `make check` PASS (tmux 23/23, PTY, links/scaffold/man/confdocs/commands/
  docs-i18n/parity/debt/trace/arch/code-docrefs/sast/idea-check); PDF
  `IDEA.pdf`/`FEATURES.pdf` пересобраны после правок Автора.

## 2026-12-20 — реализация PLAN-0061 (AI-ассистент)

- Подтверждены `D-68`/ADR-0014; реализованы `REQ-CFG-013/014`,
  `REQ-LLM-014`, `AC-CFG-06`:
  - `internal/config`: `EnergyJPerToken`, валидация finite/currency,
    `PatchModelEnergy`/`MutateModel`, флаги `config model add|edit` и
    `config wizard`, yconf/round-trip/confdocs.
  - `internal/core`: приоритет J/token, fallback W×duration, нормализация
    cached-токенов OpenAI/Anthropic, `energy_kwh` без цены, additive
    token+energy, `cost_known`/футер (`HasMonetaryTariff`).
  - `internal/calibrate`: needle-benchmark, проверка кода, usage,
    медиана, атомарная запись; live smoke на backpc PASS.
  - `internal/cmd`: `we models energy|calibrate`, help/man/manual; `models
    energy --clear` пишет 0 (убраны omitempty у энергополей Model).
  - `internal/tui`: шаг Pricing/energy в `/wizard` (облако/локально/
    пропуск; `n` сохраняет без смены default), `/energy` show/set/clear/
    calibrate + интерактивный ввод; пустой ввод доходит до wizard/energy;
    registry/help/golden (36 команд).
- Тесты: `go test ./...` PASS (config/core/calibrate/cmd/tui + новые
  `energy_test.go`, `calibrate_test.go`); `make check` PASS (tmux 23/23,
  PTY, docs-i18n, glossary, trace 174 rows=167 PASS/7 PROC,
  safe-go-scan, index-test). `make readme`/`make index` обновлены.
- Включены параллельные правки Автора: директивы прав
  `read-all`/`all` (`internal/perm`, `permissions`, TUI, help/tests),
  обновления `run.go`/`tui.go`, `agents/STATUS` — как есть.

## 2026-12-20 — руководство пользователя: введение, быстрый старт, права доступа (AI-ассистент)

- `doc/manual/manual.ru.md` и `manual.en.md` дополнены по образцу структуры
  руководства cchat (не эталон): раздел «Введение» с явным паритетом
  TUI/CLI (TUI — основной интерфейс, CLI — для сценариев/пакетной
  работы; таблица соответствия команд), раздел «Быстрый старт» (TUI,
  мастер, доверие, подтверждения, `/help`, CLI JSONL) и отдельный
  раздел «Права доступа агента к ресурсам хоста» (режимы прав,
  подтверждения `o/s/p/g`/`O/S/P/G`/`d`, правила и области, guardrails
  workspace, доверие проекту, managed policy, песочница/сеть/расширения,
  аудит/снимки/диагностика, логи и телеметрия). Раздел «TUI» ссылается
  на паритет интерфейсов; «Запуск задач» упоминает `g` и новый раздел.
- Проверки: `scripts/check-docs-i18n.sh --root .` (98 headings, 34
  fences, 12 tables, 282 keys), `scripts/commands-check.sh .` (35
  команд), `make check` (tmux 23/23, PTY, glossary/trace/sast) — PASS.

## 2026-12-20 — глоссарий RU/EN и запрет жаргонизмов (AI-ассистент)

- Требование Автора: слова «бинарник» и «конфиг» уместны в чате, но не в
  документации; верные термины — «исполняемый файл», «файл конфигурации»;
  управление конфигурацией — изменение файлов конфигурации или поведения
  через опции; глоссарий — обязательный этап проектирования с контролем
  качества.
- `doc/SPEC/SPEC-P-glossary.md`: RU/EN-пары, определения, синонимы,
  жаргонизмы чата (запрещены в документации), машинный блок; добавлены
  термины «конфигурация», «управление конфигурацией», «опция», «флаг»,
  «значение по умолчанию», «исходный код», «сборка», «мастер», «жёстко
  заданный». `D-67`, `REQ-DOC-031`, `REQ-PROC-006`, `AC-DOC-03`;
  обновлены `SPEC.md`/`SPEC-N/G/L/H/Q`, `TRACE-MAP.tsv`/`TRACE.tsv`.
- Гейт `scripts/check-glossary.py` + `make glossary-check` (в `make check`):
  скан документации вне кода/команд, `--self-test` (жаргонизм в тексте —
  FAIL, в коде — PASS), `--validate` машинного блока; документация RU/EN
  очищена (README/FEATURES/IDEA/AGENTS/PLAN/SPEC/manual/man/release);
  `IDEA.pdf`/`FEATURES.pdf` актуальны; PLAN-0062, протокол
  `doc/ai/qa/0010.glossary.md`.
- Урок возвращён в `ai-rnd`: шаблоны `SPEC-P-glossary.md`/`GLOSSARY.md`,
  `templates/scripts/check-glossary.py`, `glossary-check` в шаблоне
  Makefile, `P-19`/`Э1а`/`REQ-SELF-025`, `C-greenfield` C3a, чек-листы,
  FAQ §10.15, `pilot/2026-12-20-we-glossary-lesson.md`.
- Проверки: `make glossary-check` PASS (self-test ok, docs=44, rules=9),
  `make check` PASS (tmux 23/23, PTY, docs-i18n, trace 173 rows), `make
  trace-check` PASS. Коммит в `develop`, без push (`D-07`).

## 2026-12-20 — безопасная разработка на Go и индекс (AI-ассистент)

- Перенесено из `ai-rnd`: скилы `.agents/skills/{safe-go,security-audit,
  context-index}`, `checklists/secure-development.md`, `templates/bug.md`,
  требования классов C-01..C-12 и Go-профиля (`SPEC-F` §5–§6,
  `SPEC-J` §4/§4a/§4b, `SPEC-U`), внутренний аудит
  `doc/ai/audit/2026-12-internal-audit.md`.
- Добавлены гейты `scripts/secdev-check.py` (`make secdev-check`) и
  `tools/safe_go_scan.py` (`make safe-go-scan`, база-храповик
  `doc/ai/quality/SAFE-GO-BASELINE.tsv`); включены в `make check`.
- Реализован индекс кода/документации `tools/weidx` (Go, stdlib;
  `index/search/sym/refs/file/map/docs/stats/check`, кэш
  `~/.cache/we-idx/index.json` 0600 вне git, redaction, O_NOFOLLOW),
  цели `make index`/`make index-test`, карты `doc/ai/index/*.txt`.
- Обновлены `AGENTS.md`, `SPEC-R`, `CODING-STANDARD`; протокол
  `doc/ai/qa/0011.secdev-index.md`.
- Урок и исправление плейбука возвращены в `ai-rnd`
  (`pilot/2026-12-20-we-secdev-index-lesson.md`, `doc/ai/bugs/0017`,
  `playbooks/C-greenfield.md`, `templates/Makefile`,
  `templates/scripts/{secdev-check.py,safe-go-scan.py}`).
- Проверки: `make index`, `make index-test`, `make secdev-check`,
  `make safe-go-scan`, `make glossary-check`, `go run ./tools/weidx check`,
  прочие цели `make check` (кроме затронутых параллельной работой /energy)
  — PASS; протокол `doc/ai/qa/0011.secdev-index.md` (полный `make check` в
  общем дереве ждёт завершения параллельной ветки /energy).

## 2026-12-20 — короткие директивы прав `read-all`/`all` (AI-ассистент)

- Указание Автора: для типовой работы нужны простые директивы выдачи
  прав `read-all` (все операции чтения `read`/`grep`/`find`/`ls` и
  полный доступ к файлам и подкаталогам) и `all` (все операции); сохранить
  лимитированную выдачу прав.
- Реализовано: `internal/perm` — `ParseDirective`, `GrantDirective`,
  `RevokeDirective`, алиасы `ParseMode` (`read-all`→`ask`,
  `all`→`full-access`), ресурс `**`; `internal/config`/`internal/policy` —
  нормализация/валидация и проектная строгость с алиасами;
  `internal/core` — нормализация режима запуска; CLI `we permissions
  read-all|all`, `allow|deny|revoke read-all|all`, `mode read-all|all`,
  `--permission-mode read-all|all`; TUI `/permissions read-all|all`,
  `allow|deny|revoke`, `mode`, `/mode read-all|all`, `/settings`,
  автодополнение и справка; `we config get/set/unset permission-mode`.
  Guard hard-deny и managed policy сохраняются; режим `full-access`/`all`
  — с предупреждением.
- SPEC: `REQ-SEC-048`, `AC-SEC-04`, правки `SPEC.md`, `SPEC-B/C/D/F/H/P/Q/T/V`,
  `TRACE-MAP.tsv`/`TRACE.tsv`; руководство и man RU/EN; PLAN-0063,
  ADR-0015, решение `D-69`, протокол `doc/ai/qa/0012.permissions-directives.md`.
- Тесты: perm/config/policy/core/cmd/tui (директивы, алиасы режимов,
  round-trip конфигурации, дополнения TUI). Проверки: `make readme`,
  `make index`, `make trace`, `go test -count=1 ./...` PASS, `make check`
  PASS (tmux 23/23, PTY, docs-i18n, commands-check, confdocs-check,
  trace 174 строки, glossary, arch, secdev, safe-go-scan); `we 0.0.1`.

## 2026-12-20 [Вс] (AI-ассистент) <agent>

- `doc/SPEC/README.md`: удалён мусор из шаблона `ai-rnd`
  (`templates/SPEC-*`, `REGULATION.md`, `playbooks/D-txt-to-md.md`);
  оставлены состав и правила SPEC проекта, ссылки на регламент/плейбук
  комплекта — как внешние. Дефект `doc/ai/bugs/0009`; корневая причина —
  шаблон/playbook C `ai-rnd` (BUG-0019), исправлена в `ai-rnd`.
- Проверки: `make index`, `make check` — PASS.

## 2026-12-20 — `doc/GLOSSARY.md` как заявленный артефакт SPEC (AI-ассистент)

- По требованию Автора дополнен PLAN-0062 и оформлен
  `doc/GLOSSARY.md`: единый глоссарий RU/EN (термины, определения,
  синонимы, жаргонизмы чата, сокращения, машинный блок
  `glossary:jargon`); `doc/SPEC/SPEC-P-glossary.md` оставлен
  нормативным приложением с правилами и ссылками.
- Артефакт заявлен в SPEC: `SPEC-N` (дерево документации),
  `REQ-DOC-031`, `REQ-PROC-006`, `AC-DOC-03`, `SPEC-L`; обновлены
  `README.md`/`README.en.md`, `scripts/check-glossary.py` (кандидат по
  умолчанию `doc/GLOSSARY.md`, self-test), `scripts/check-scaffold.sh`
  (обязательный файл), `TRACE-MAP.tsv`/`TRACE.tsv`, `D-67`, протокол
  `doc/ai/qa/0010.glossary.md`, `doc/ai/STATE.md`.
- Проверки: `make glossary-check` PASS (self-test ok, docs=45, rules=9),
  `make check` PASS (tmux 23/23, PTY, glossary, trace 174 строки,
  scaffold/links, docs-i18n), `make index`.

## 2026-12-20 — требование SPEC к корневому `FAQ.md` (AI-ассистент)

- По предложению Автора добавлено `REQ-DOC-032 (MUST)` и `AC-DOC-04`:
  в корне проекта — двуязычный `FAQ.md` (RU/EN в одном файле) с
  ответами по установке/zero-config, файлам конфигурации и управлению,
  провайдерам/моделям, правам и директивам, маскированию, сессиям,
  расширениям, диагностике, приватности и документации.
- Создан `FAQ.md`; артефакт заявлен в `SPEC-N`, входит в релиз
  (`SPEC-M`), связан с `SPEC-Q`, `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv`.
- Гейты: `scripts/check-scaffold.sh` требует `FAQ.md`;
  `scripts/check-glossary.py` сканирует его; ссылки добавлены в
  `README.md`/`README.en.md`; `FAQ` внесён в сокращения
  `doc/GLOSSARY.md`; PLAN-0057 дополнен, протокол `doc/ai/qa/0013.faq.md`,
  `doc/ai/STATE.md`.
- Проверки: `make glossary-check` PASS (docs=46, rules=9), `make check`
  PASS, `make trace` (175 строк), `make index`.

## 2026-12-20 — research: установившаяся практика маскирования (AI-ассистент)

- По вопросу Автора проведён research `doc/ai/research/0008.sensitive-data-masking-practice.md`:
  обратимое маскирование перед LLM — установившаяся DLP-практика
  (Presidio, LLM Guard, Google DLP, Azure PII), но не стандарт
  терминальных агентов (pi/opencode/Claude Code — нет; Codewhale —
  только credential-shaped model-bound redaction); staging: opaque
  плейсхолдеры по умолчанию, faker/surrogate опционально; единого
  inline-синтаксиса `#...`/`{...}` и escaping в известных решениях нет.
- Вывод: inline-маркеры — расширение `we`, требуют конфигурации
  prefix/open/close/escape и безопасного default; PLAN-0005 будет
  доработан после решения Автора по default и стилю подстановки.
- Проверки: `make index`, `make glossary-check`, `check-scaffold.sh`,
  `docs-i18n-check`, `make trace-check` — PASS.

## 2026-12-20 — PLAN-0005 этап 2: маркеры, escaping, решение Автора (AI-ассистент)

- Решение Автора: маскирование — собственная функция `we`, включена по
  умолчанию, отключается командой TUI/CLI или конфигом; inline-маркеры
  настраиваются командами TUI/CLI и в файле конфигурации; требуется escaping самого
  маркера для передачи его буквально без маскировки.
- RS-0008 дополнен выбором default маркера: `#redact[...]`
  (`#`/`{`/`}`/`#[...]` конфликтуют с Rust/шаблонами/кодом), escape `\`,
  `\#redact[...]` → буквальный `#redact[...]`; `#[...]` доступен через
  конфигурацию; Presidio/LLM Guard/облачные DLP inline-маркеров не имеют.
- PLAN-0005 дополнен этапом 2 (детекторы всех заявленных типов, opaque/
  surrogate-подстановки, маркеры+escaping, CLI/TUI/конфиг, SPEC/FAQ/
  FEATURES/тесты); статус плана — этап 1 выполнен, этап 2 ЧЕРНОВИК.
- Проверки: `make index`, ссылки/глоссарий — PASS.

## 2026-12-20 — маскирование PII/секретов: детекторы, inline-маркеры, escaping (AI-ассистент)

- Решение Автора/`D-71`/`ADR-0017`: маскирование — собственная default-on
  функция `we`; PLAN-0005 этап 2 выполнен.
- `internal/redact`: расширены типы сущностей (PHONE, EMAIL, URL, DOMAIN,
  PATH, FIO, ADDRESS, GEO, PASSPORT, SNILS checksum, INN checksum, CARD
  Luhn, BANK IBAN/БИК/счёт, SECRET/PRIVATE_KEY, PASSWORD, LOGIN, USER);
  `redaction.style: placeholder` (default) / `surrogate`; generic
  streaming-декодер; идемпотентный `Mask` и outbound `MaskForProvider`.
- Inline-маркеры: default `#hide[...]` (`prefix: "#hide["`, `close: "]"`,
  `escape: "\\"`), `#hide[...]` force-mask, `\#hide[...]` буквальный маркер
  без разбора (авто-детекторы работают), `\\`/`\]` — литералы; `#[...]`
  через config с предупреждением о Rust; настройка в файле конфигурации,
  CLI (`we config`, `we redaction markers|style`) и TUI
  (`/redaction markers|style`).
- Документация: IDEA (`I-20`), SPEC-F/C/D/B/Q, TRACE, FEATURES.md/pdf,
  FAQ.md (раздел как маскировать), manual/man RU+EN, ADR-0017, D-71,
  план/находки 0005, протокол `doc/ai/qa/0014.sensitive-data.md`.
- Проверки: `go test ./...` PASS, `make check` PASS, `make glossary-check`
  PASS, `make readme`, `make confdocs`, `make trace`, `make index`.

## Сессия 2026-12-20: инверсия ключа маскирования `redaction.disable` (AI-ассистент)

- По указанию Автора `redaction.enabled` → `redaction.disable`:
  `RedactionConfig.Disable bool` (YAML/JSON `disable`, default `false`)
  вместо `Enabled`; `config.Default()` не переопределяет поле — нулевое
  значение Go соответствует default-on маскированию. Проектный слой
  сужает: маскирование отключено, только если `Disable` задан и у
  пользователя, и у проекта (`current.Disable && project.Disable`).
- `internal/cmd`: `config_kv` (`get/set/unset redaction.disable`,
  предупреждение при `true`), `redaction` (`on/off` пишет
  `Disable = !enabled`, аудит-ключ `redaction.disable`), `doctor`/`diag`
  сообщают эффективное `enabled = !Disable`, `run` учитывает `!Disable`,
  `help` обновлён; TUI `/redaction on|off` и options используют
  инвертированное поле. `internal/config/unknown.go` и `docs_gen.go`
  обновлены.
- Документы: SPEC B/C/D/F, `FAQ.md`, `FEATURES.md`/`FEATURES.pdf`,
  руководство RU/EN, ADR-0018, `D-72`, `adr/README.md`, `STATE.md`,
  `doc/ai/index` (`make index`), тесты default/round-trip/проектного
  сужения/unknown.
- Проверки: `go test -count=1 ./...` PASS, `make readme`, `make
  features-pdf`, `make index`, `make check` PASS (tmux 24/24, PTY,
  docs-i18n, commands-check, confdocs, trace, glossary, arch, secdev,
  safe-go-scan).

## 2026-12-20 — SPEC: интерактивный интерфейс `/setup` по областям (AI-ассистент)

- По замечанию Автора (отказ от цифрового меню `/setup`) в SPEC описан
  интерактивный интерфейс настроек: `/setup` без аргументов запрашивает
  область с `TAB`-автодополнением и подсказкой вариантов; `/setup
  <area>` — пошаговый мастер в духе `/wizard` (`Enter` принимает
  текущее/значение по умолчанию, ввод нового заменяет, `Esc`/`cancel`
  отменяет без записи, `TAB` циклически дополняет варианты); `/setup
  <area> <value>` и `/setup <area> <param> <value>` — прямой ввод
  (эквивалент `we config set`). Зафиксированы канонические области
  (`lang`, `mode`, `model`, `theme`, `keys`, `limits`, ...), `TAB`-
  подсказки и `/setup keys` — мастер всех горячих клавиш с просмотром
  текущих привязок/описаний; ошибки fail-closed, секреты без эха.
  Отдельно зафиксировано: горячие клавиши MUST храниться в отдельном
  `~/.we/keybindings.yaml` (`keybindings.json` — второй вариант), не в
  `config.yaml`; `/setup keys` и `/hotkeys` работают с этим файлом.
- Обновлены `REQ-TUI-005/015/002`, `REQ-CFG-009`, `SPEC-T` §5.3b,
  `SPEC-V`, `SPEC-D`, `SPEC-C`, `AC-CFG-05`, `D-85`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-TUI-005` — `PARTIAL` до
  реализации). Проверки: `make trace`, `make glossary-check`,
  `make docs-i18n-check`, `make commands-check`, `make trace-check` —
  PASS.

## Сессия 2026-12-20: BUG-0010 — `step limit` терял историю и сессию (AI-ассистент)

- Dogfood: попытка устранить TD-001 через `we` завершилась
  `error: core: step limit (20) exceeded`; разбор в tmux
  (`/tmp/we-repro.sock`, worktree `/tmp/we-td001-repro`): 20 шагов,
  ~34 read-only вызова, пустой `Result{}`, `sess:memory`, пустой
  `WE_SESSION_DIR`.
- Первопричина: `core.Run` на ошибках/лимите возвращал пустой
  `Result`/только `Usage`, `tui` (`finishExec`/`runPrompt`) и CLI/RPC
  не применяли частичный результат и не сохраняли сессию; default
  `max-steps=20` мал для реальной задачи.
- Исправление: частичные `Messages`/`Usage` на ошибках после старта
  цикла, сохранение истории/usage/сессии в TUI (raw/line), `we run`,
  RPC; default `max-steps` 100 (`internal/config`, `internal/core`).
- Регрессы: `TestRun_MaxSteps*`, `TestRun_ProviderErrorPreservesPartialMessages`,
  `TestFinishExecErrorKeepsPartialHistoryAndSession`,
  `TestLineModeErrorKeepsPartialHistory`, `Test_Main_RunErrorSavesPartialSession`
  (падали до фикса), tmux `UI-026`; `doc/ai/bugs/0010.step-limit-loses-session.md`.
- Документы: SPEC-F `REQ-SEC-038`, SPEC-T `REQ-TUI-013`, TRACE-MAP/TRACE,
  `TUI-CHECKS.tsv`, `0001.tui-pi-parity.md`, SKILL `UI-001..026`, `STATE.md`.
- Проверки: `go test -count=1 ./...` PASS; `make check` PASS (tmux 25/25,
  PTY, trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan).
- Остаток: локальный `~/.we/config.yaml` Автора хранит явный
  `max-steps: 20`; для dogfood — `we config set max-steps 100`.

## 2026-12-20 — `/setup` по областям, мастер и `/setup keys` (AI-ассистент)

- Реализован интерактивный `/setup` по SPEC/`D-85`–`D-87`
  (`doc/ai/plans/0064.plan-setup-area-wizard.md`): `/setup` запрашивает
  область с `TAB`-автодополнением и подсказкой вариантов; `/setup
  <area>` — пошаговый мастер в духе `/wizard` (`Enter` принимает
  текущее/значение по умолчанию, `TAB` циклически дополняет варианты,
  ошибки fail-closed без записи, `Esc`/`cancel` отменяет область);
  `/setup <area> <value>` и `/setup <area> <param> <value>` применяют
  значение сразу через `config.Service` с live-обновлением сессии.
- Все области/параметры покрыты: `lang`, `mode`, `model`, `theme`,
  `redaction`, `keys`, `mouse`, `provider`, `scrollbar`, `double-escape`,
  `skills`, `scroll-lines`, `quiet-startup`, `tui-mode`, `log-level`,
  `max-tokens`, `max-steps`, `session-dir`, `compaction`,
  `subagent-max-depth`, `limits`, `strict-config`, `project-trust`,
  `hide-thinking`; аргументные подсказки `/setup` в реестре команд и
  `/help`.
- `/setup keys` (алиас `keybindings`): при первом вызове создаёт
  `~/.we/keybindings.yaml` с текущими/встроенными привязками, печатает
  все действия с текущими клавишами/описаниями, мастер проходит по ВСЕМ
  действиям; поддержан ввод символических имён через запятую (`Ctrl+L,
  Alt+X`) и захват нажатой комбинации при пустом поле ввода; `default`,
  `disable`/`-`; прямой ввод `/setup keys <action> <keys>` и
  `/setup keys --defaults` (создать/перезаписать файл умолчаниями без
  мастера). Горячие клавиши не дублируются в `config.yaml`.
- Обновлены `internal/tui/setup.go` (новый), `setup_test.go` (новый),
  `tui.go`, `editor.go`, `commands.go`, `layout.go`,
  `command_registry.go`, `tui_test.go`, `command_registry_test.go`;
  SPEC (`SPEC.md`, B/C/D/Q/T/V), `D-85`–`D-87`, PLAN-0064, руководство
  RU/EN, man-страницы RU/EN, `TRACE-MAP.tsv`/`TRACE.tsv`.
- Проверки: `go test ./...` PASS, `make check` PASS, `make trace`,
  `make glossary-check`, `make docs-i18n-check`, `make commands-check`,
  `make man-check`, `make trace-check` — PASS.

## Сессия 2026-12-20: паритет имени TUI `/config` ↔ CLI `we config` (AI-ассистент)

- По замечанию Автора: CLI использует `we config`, TUI — `/setup`;
  нарушен паритет имён CLI/TUI. Каноническая TUI-команда настроек
  переименована в `/config` (полный синтаксис `/config [<area>
  [<param>] [<value>]]`), `/setup` и `/settings` оставлены скрытыми
  алиасами без рекламы в `/help` и автодополнении.
- Обновлены `internal/tui/command_registry.go` (Name `/config`,
  canonical aliases), пользовательские строки `setup.go`/`tui.go`/
  `editor.go`/`commands.go` (`Config areas`/`Config wizard`/`config
  cancelled`, сообщения `usage: /config ...`), тесты `setup_test.go`,
  `tui_test.go`, `command_registry_test.go`, golden `help-80x24`,
  tmux `UI-002` (`/config` в `/help`).
- Документы: SPEC B/C/D/Q/T/V/SPEC.md, man RU/EN, manual RU/EN,
  PLAN-0064, `D-88`, TRACE-MAP/TRACE; исправлена категория
  `Models/settings`.
- Проверки: `go test ./internal/tui ./internal/cmd` PASS;
  `make build`; tmux 25/25 PASS (UI-002 с `/config`, UI-009 SKIP без pi).

## Сессия 2026-12-20: BUG-0011 — обрыв `max-tokens` останавливал задачу (AI-ассистент)

- Dogfood Автора: «Закрой техдолг TD-001» в `we` остановился после 38
  ходов с `error: core: model returned no text content`; последний
  assistant-ответ сессии `20261220-115351-8a75e07901a2.jsonl` содержал
  только `thinking` (7368 символов), без `text`/`tool_use`; в запросе
  `max_tokens: 2048`, `thinking: null`. Провайдер оборвал вывод по
  `stop_reason: max_tokens`, а ядро игнорировало `StopReason`.
- Воспроизведено в tmux 100x30 (mock Anthropic SSE: thinking-only +
  `max_tokens`) и 80x24 (`UI-027`); артефакты
  `build/bugs/0011/tmux-repro.*`, `build/tui-tmux/UI-027.*`.
- Исправление: `core.Run` проверяет `resp.StopReason == "max_tokens"` до
  исполнения инструментов/возврата текста, отдаёт явную ошибку
  `core: model response truncated by max-tokens limit (<N>); increase
  max-tokens`, удаляет оборванный thinking-only/tool-turn из частичной
  истории (частичный текст/usage сохраняются); default `max-tokens`
  2048→8192 (`internal/config`, `internal/core`).
- Регрессы: `TestRun_MaxTokensTruncatedThinkingOnlyReportsLimit`,
  `TestRun_MaxTokensTruncatedToolCallNotExecuted`,
  `Test_DefaultAndLoadMissing`, `TestRunThinkingFlagPayload` (падали до
  фикса в отдельном worktree), tmux `UI-027`; дефект
  `doc/ai/bugs/0011.max-tokens-truncation-stops-task.md`.
- Документы: SPEC-F `REQ-SEC-038`, SPEC-T `REQ-TUI-013`,
  TRACE-MAP/TRACE, `TUI-CHECKS.tsv`, `0001.tui-pi-parity.md`, SKILL
  `UI-001..027`, `STATE.md`.
- Проверки: `go test ./...` PASS; `make check` PASS (tmux 26/26, PTY,
  trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan).
- Остаток: локальный `~/.we/config.yaml` Автора содержит явный
  `max-tokens: 2048`; для dogfood — `we config set max-tokens 8192`.

## Сессия 2026-12-20: заведён BUG-0012 — пустой TUI после Ctrl+G/vim

- По сообщению Автора: после запуска vim через `Ctrl+G` и выхода из vim
  раскладка TUI `we` не отображается корректно. Воспроизведено в tmux
  80x24 на `e73843f` (изолированные `HOME`/`WE_AGENT_DIR`,
  `EDITOR=vim`): после `:q!` экран пуст (0 непустых строк,
  `build/bugs/0012/after.txt`), курсор `0 20` сохраняется.
- Первопричина: `restoreTUI` в `internal/tui/editor.go:321-333` заново
  входит в alt-screen, но не сбрасывает кеш дифференциального кадра
  `lastFrame`; `renderRaw` (`internal/tui/tui.go:3309-3329`) считает все
  строки неизменёнными и не выводит их в новый пустой буфер.
- Заведён `doc/ai/bugs/0012.external-editor-blank-tui.md` (статус
  ОТКРЫТ, P1); план исправления/регресса: сброс кеша кадра при
  release/restore, unit-регресс и tmux `UI-028`. Код не менялся.
- Артефакты: `build/bugs/0012/before.*`, `vim.txt`, `after.*`.

## Сессия 2026-12-20: BUG-0013 — служебные сообщения TUI отделяются пустыми строками (AI-ассистент)

- По замечанию Автора: вывод `/hotkeys`, `/config keys` и других
  служебных сообщений в чате TUI шёл вплотную, без пустых строк
  (статус `keybindings created:` примыкал к списку, команды склеивались).
- Введён общий helper `sayService` (`ensureBlankLine` + `say`); на него
  переведены выводы команд, мастеров, пикеров, меню, approval/trust,
  статусов и подсказок (`tui.go`, `editor.go`, `setup.go`,
  `trust_menu.go`, `commands.go`); в `openSetupKeys` статус создания
  отделён пустой строкой от списка привязок.
- Регрессы: `TestServiceMessagesSeparatedByBlankLines`, tmux `UI-029`
  (проверяет пустые строки между `/redaction status`, `/config theme`,
  `/hotkeys`, `/config keys --defaults`); `doc/ai/bugs/0013.*`,
  SPEC-T `REQ-TUI-023`, TRACE-MAP/TRACE, SKILL `UI-001..029`, протокол
  `0001.tui-pi-parity.md`.
- Проверки: `go test ./internal/tui ./internal/cmd` PASS; tmux 27/27
  PASS; `make check` PASS.

## Сессия 2026-12-20: BUG-0012 — TUI перерисовывается после Ctrl+G/внешнего редактора (AI-ассистент)

- Исправлено `internal/tui/editor.go` (`restoreTUI`): при возврате из
  внешнего редактора кеш дифференциального кадра `lastFrame`/
  `lastFrameCols`/`lastFrameRows` сбрасывается, следующий `renderRaw`
  полностью перерисовывает alt-screen (баннер/транскрипт, линейки,
  редактор, футер, курсор).
- Регрессы: unit `TestCtrlGExternalEditorRestoresFullFrame` (падал ДО:
  `next frame ... did not redraw full screen`, PASS ПОСЛЕ); tmux-чек
  `UI-028` (падал ДО: `rules after external editor at rows []`, PASS
  ПОСЛЕ); ручное tmux 80x24 с `EDITOR=vim` (`:q!`) — 23 непустые
  строки. Артефакты: `build/bugs/0012/`, `build/bugs/0012-fixed/`.
- Документы: `doc/ai/bugs/0012.external-editor-blank-tui.md` (ИСПРАВЛЕН,
  остатка нет), `TUI-CHECKS.tsv` (`UI-028`), `scripts/tui-tmux-test.py`,
  SKILL, SPEC-T `REQ-TUI-012`, `doc/ai/qa/0001.tui-pi-parity.md` (28/28),
  TRACE-MAP/TRACE, `STATE.md`.
- Проверки: `go test ./internal/tui` PASS; `make check` PASS (tmux 28/28,
  PTY, trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan).

## Сессия 2026-12-20: закрытие долга TD-001 — движок TUI pi-уровня (AI-ассистент)

- По указанию Автора `TD-001` переведён в `ЗАКРЫТ` (`doc/ai/debt/TECH-DEBT.md`):
  PLAN-0052 выполнен, `REQ-TUI-011..018` — PASS в `TRACE-MAP.tsv`,
  `make tui-tmux-check` — 28/28 PASS, 0 FAIL (`UI-001..022`,
  `UI-024..029`, артефакты `build/tui-tmux/`), `make check` PASS на
  ревизии `4563d23`, протокол `doc/ai/qa/0001.tui-pi-parity.md` (28/28),
  `AC-TUI-01/02/03` подтверждены протоколом/трассировкой.
- Документы: запись `TD-001` и журнал реестра (сводка перегенерирована
  `debt_check.py --update`), PLAN-0052 и `plans/README.md` —
  `ВЫПОЛНЕНО`; `REQ-TUI-011..018` и `AC-TUI-01/02/03` — PASS в
  `doc/SPEC/TRACE-MAP.tsv`.
- Терминальные расширения вне объёма закрытия — открытые вопросы
  `OPEN-08`/`OPEN-16` (`doc/SPEC/SPEC-I-open-issues.md`); активная
  очередь долга — `TD-002`, `TD-003`.
- Проверки: `make tui-tmux-check` PASS (28/28); `make debt-check` PASS;
  `make check` PASS.

## Сессия 2026-12-20: BUG-0014 — trust-вопрос inline в поле ввода (AI-ассистент)

- По замечанию Автора: при запуске в новом каталоге вопрос про Trust
  печатался в транскрипте (вверху), а ответ требовался в поле ввода
  (внизу), причём в самом поле вопроса не было. Исправлено:
  `maybeTrustPrompt` больше не пишет вопрос в транскрипт;
  `inputPromptPrefix` показывает вопрос доверия (путь, ресурсы, `[y/n]`)
  прямо в поле ввода, `renderRawAt` подключает prefix для
  `trustPrompt`; невалидный ответ остаётся inline-подсказкой без записи
  в чат; в транскрипт попадает только итоговое решение
  `trust: trusted`/`trust: denied`.
- Регрессы: `TestTrustPromptOnStartup` (обновлён),
  `TestTrustPromptQuestionInlineAtEditorNotTranscript` (новый),
  tmux `UI-030`; артефакты `build/tui-tmux/UI-030.*`; дефект
  `doc/ai/bugs/0014.trust-prompt-inline-input.md`.
- Документы: SPEC `REQ-TUI-015`, SPEC-T §2.1.7/§5.5, TRACE-MAP/TRACE,
  `TUI-CHECKS.tsv`, `0001.tui-pi-parity.md` (29/29), SKILL `UI-001..030`,
  `STATE.md`.
- Проверки: `go test ./...` PASS; `make check` PASS (tmux 29/29, PTY,
  trace, docs-i18n, glossary, secdev, safe-go-scan).

## Сессия 2026-12-20: BUG-0015 — `step limit (100) exceeded` после выполненной задачи (AI-ассистент)

- По сообщению Автора: dogfood-сессия `we` по задаче 0014 завершилась
  `error: core: step limit (100) exceeded`, хотя правки/коммиты
  `6f0e7b2`/`4733218` уже были сделаны; итоговый ответ модели не
  запрашивался. Разбор сессии
  `~/.we/sessions/20261220-123017-b9bbe609897d.jsonl`: 100
  assistant-шагов, 124 tool call (чтение/grep 57, edit 15, python3 26,
  git 8, проверки 6), последний шаг — `git commit`; лимит достигнут
  впритык, зацикливания нет. В `~/.we/config.yaml` явный
  `max-steps: 100`.
- Заведён `doc/ai/bugs/0015.step-limit-100-stops-completed-task.md`
  (статус ОТКРЫТ, P1): первопричина — счётчик `internal/core/loop.go`
  выходит после `MaxSteps` итераций без финального шага/подсказки
  продолжения; связан с остатком 0010. Артефакты разбора:
  `build/bugs/0015/`.
- Предложены варианты исправления (A — резерв финального шага без
  tools; B — явная подсказка «partial work saved; send continue»;
  C — пересмотр default `max-steps`/индикатор бюджета); код пока не
  менялся, нужно решение Автора.
- Проверки: `go test ./internal/core -run TestRun_MaxSteps -count=1` PASS
  (воспроизведение текущего поведения).

## Сессия 2026-12-20: BUG-0015 — архитектурная причина (pi/opencode) (AI-ассистент)

- По замечанию Автора проверено, что именно не реализовано в ядре.
  Подтверждено сравнением:
  * opencode v2.4.6 (`AgentConfig.steps`): «Maximum number of agentic
    iterations before forcing text-only response» — лимит шагов является
    бюджетом финализации, а не ошибкой;
  * pi 1.10.0 (`pi-agent-core/dist/agent-loop.js:92-211`): stateful
    turn-loop без жёсткого `maxSteps`, хуки `prepareRequest`/
    `transformContext`/`finishTurn`, очереди steering/follow-up;
    `pi-coding-agent/dist/core/agent-session.js:489-504,606-625` —
    авто-компакция между ходами;
  * we: stateless `core.Run`, `internal/core/loop.go:119,274` —
    жёсткий `MaxSteps` с ошибкой после tool-batch; очереди/компакция
    находятся в TUI, а не в UI-agnostic ядре.
- Обновлён `doc/ai/bugs/0015.*` (§3.6, §5.1 вариант D, §10), создан
  проект ADR `doc/ai/adr/0019-stateful-agent-core-loop.md`
  (ПРЕДЛОЖЕНО, проект `D-90`), запись в `doc/ai/adr/README.md`;
  артефакт `build/bugs/0015/arch-comparison.txt`.
- Код не менялся: архитектурное изменение требует решения Автора
  (ADR/`D-90`); этап 1 — opencode-подобная финализация, этап 2 —
  stateful turn-loop в ядре.

## Сессия 2026-12-20: исследование ядра pi/opencode/codewhale (BUG-0015) (AI-ассистент)

- По указанию Автора изучена архитектура установленных pi 1.10.0,
  opencode v2.6.6 и codewhale 0.10.4; отчёт
  `doc/ai/research/0010.agent-core-step-budgets.md`, артефакт
  `build/bugs/0015/arch-research.txt`.
- Подтверждено: opencode `AgentConfig.steps` — «Maximum number of
  agentic iterations before forcing text-only response» (`maxSteps`
  deprecated), компакция `SessionCompaction`; codewhale —
  `effective_max_steps` (null=uncapped), `final_report_requested`
  («Your model-step budget was exhausted... Write your final report
  now... This is your last turn.»), per-turn wall-clock
  (`turn_wall_clock_secs`), auto/emergency compaction и повторы;
  pi — stateful `Agent`/turn-loop без жёсткого `maxSteps` с хуками
  `prepareRequest`/`transformContext`/`finishTurn`, очередями
  steering/follow-up и авто-компакцией между ходами.
- Обновлены `doc/ai/adr/0019-stateful-agent-core-loop.md` (этап 1:
  финализация text-only/final-report как у opencode/codewhale; этап 2:
  stateful turn-loop/хуки/компакция как у pi + бюджеты codewhale) и
  `doc/ai/bugs/0015.*` §3.6/§4/§5.1; код не менялся, ждём решения
  Автора по ADR/D-90.

## Сессия 2026-12-20: BUG-0016 — подвисание ввода/спиннер TUI под потоком (AI-ассистент)

- По сообщению Автора: во время запроса TUI подвисает, ввод затруднён,
  спиннер `Working` застывает при растущих `RXtok`/`RX`.
- Воспроизведено в tmux 80x24 с mock SSE (поток 20 дельт/5 мс): при
  бурсте 4000 дельт ввод `TYPED` не отображался за 6 с (виден `T`),
  спиннер 1 кадр; `UI-031` до фикса FAIL, 29 PASS / 1 FAIL.
- Первопричина в `internal/tui/tui.go:runRaw`: одно событие + полный
  рендер за итерацию, starvation ввода; спиннер инкрементировался только
  в ветке таймаута `!ok` опроса 100 мс.
- Исправление: батчи событий (64), троттлинг потоковых перерисовок
  50 мс, опрос ввода 30 мс при активной работе, `advanceWorkingSpinner`
  по wall-clock 100 мс; немедленный рендер для эха/resize/approval/
  `execDone`. Контракты/парсер/лейаут не менялись.
- Регресс: `TestWorkingSpinnerAdvancesByWallClockWhileBusy`,
  `MockBurstStreamLLM` + tmux `UI-031`; до/после: FAIL→PASS (эхо ~12 мс,
  6 кадров, layout <=80); tmux 30/30 PASS; `go test ./internal/tui`
  PASS (`-race` PASS).
- Документы: `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md`,
  `doc/ai/qa/TUI-CHECKS.tsv`, `0001.tui-pi-parity.md`, SKILL, `TRACE-MAP/TRACE`
  (`make trace`), `STATE.md`, `AGENT-LOG.md`.

## Сессия 2026-12-20: RS-0009 — сравнение расхода токенов we/pi/opencode на HumanEval (AI-ассистент)

- По сообщению Автора о большом расходе токенов и медленном выполнении
  простой задачи проведён малый стандартный замер: HumanEval/0..2,
  одна модель `opencode-go/deepseek-v4.1-flash`, `thinking off`,
  изолированные каталоги, локальный CONNECT-прокси для wire-трафика.
- Отчёт `doc/ai/research/0009.agent-overhead-humaneval.md`: все три
  агента 3/3 PASS; базовый prompt `we` меньше `pi`/`opencode`; выброс
  на `HumanEval/1` — 14 tool calls / 24 с / 8374 токена против 3–5
  шагов у `pi` и `we` с redaction off.
- Первопричина: `DOMAIN`-детектор маскировал `current.append(ch)`,
  `os.path.join(...)`, `self.foo.bar()` и др. как домены; placeholder-ы
  попадали в историю tool calls/results и зацикливали модель.
- Методика сохранена в `scripts/bench-agents-humaneval.py`
  (токены/время/tool calls/wire-трафик/скрытые тесты; `summary.json` в
  `build/bench-humaneval/`).

## Сессия 2026-12-20: BUG-0017 — redaction DOMAIN и код (ИСПРАВЛЕН)

- По указанию Автора redaction глобально не отключается; заведён
  `doc/ai/bugs/0017.redaction-domain-code-false-positives.md` (P1,
  ИСПРАВЛЕН).
- Исправление `3d0d947`: `internal/redact/tlds.go` (allowlist общих
  gTLD + двухбуквенные ccTLD IANA), `validDomain` проверяет TLD,
  `validDomainContext` отсекает вызовы/цепочки/строки кода/ключевые
  слова; `pattern.ctxCheck` вызывается в `maskLocked`.
- Регресс: `Test_DomainDetectorSkipsCodeIdentifiers`,
  `Test_DomainDetectorStillMasksRealDomains`,
  `TestRun_RedactionKeepsCodeIdentifiersInToolHistory` — до фикса
  падали, после PASS; `make check` PASS.
- Повторный HumanEval-замер с redaction ON: сумма 25.7 с / 16 tool
  calls / 6730 токенов против 41.9 с / 23 / 12855 до фикса;
  `HumanEval/1`: 24.0 с → 8.3 с, 8374 → 2239 токенов.
- Обновлены RS-0009 (раздел после исправления) и протокол
  `doc/ai/qa/0014.sensitive-data.md`.

## Сессия 2026-12-20: D-90 — финализация на лимите шагов вместо ошибки (AI-ассистент)

- По указанию Автора: «pi просто прерывает задачу. We же вываливается с
  ошибки, что не примлемо». В `internal/core/loop.go` реализован этап 1
  ADR-0019 (`c59fe1b`): при исчерпании `MaxSteps` выполняется один
  финальный text-only вызов без tools с инструкцией подвести итог; при
  пустом/недоступном ответе — обычное статусное assistant-сообщение
  `Stopped at the step limit (N)... continue` без `error`, история/usage
  сохраняются; граница `MaxSteps+1` и `REQ-SEC-038` сохранены.
- Регресс: `TestRun_MaxStepsFinalizesWithoutTools`,
  `TestRun_MaxStepsPreservesUsage`,
  `TestRun_MaxStepsFallbackWhenFinalizationEmpty`,
  `Test_Main_RunStepLimitFinalizesAndSavesSession`, tmux `UI-026`;
  `make check` PASS.
- Обновлены `SPEC-F` `REQ-SEC-038`, `SPEC-T` §2.1.7, `TRACE-MAP/TRACE`,
  `D-90`, `ADR-0019`, BUG-0015, руководства RU/EN, man, TUI-CHECKS.

## Сессия 2026-12-20: процесс сравнения агентов (we/pi/opencode/codewhale) (AI-ассистент)

- По указанию Автора сравнение четырёх агентов — постоянный процесс, а
  не разовый замер. Создан протокол `doc/ai/qa/0015.agent-benchmark.md`
  (изоляция, задачи, метрики, артефакты, журнал сессий, `--runs`,
  timestamp-каталоги, `meta.json`); research
  `doc/ai/research/0011.agent-long-task-persistence.md` с разбором кода
  pi/opencode/codewhale/we (почему pi обрывает на error/abort, а
  opencode/codewhale финализируют/повторяют/сжимают контекст).
- `scripts/bench-agents-humaneval.py` расширен на `codewhale`,
  `--runs`, `--label`, `meta.json` (версии/git rev), изолированные
  временные каталоги вне репозитория и нормализованные метрики.
- Первая сессия S-2026-12-20-01 (HumanEval/0..2, 4 агента, 1 run):
  все 3/3 PASS; `we` 33.0 с / 17 tool calls / 8287 токенов,
  `pi` 27.6 с / 8 / 22133, `opencode` 30.3 с / 13 / 84544,
  `codewhale` 24.5 с / 12 / 104486; артефакты
  `build/bench-humaneval/20261220-session1/`.

## Сессия 2026-12-20: нумерация QA-документов и старт этапа 2 ADR-0019 (AI-ассистент)

- По указанию Автора в `AGENTS.md` §3 закреплено хронологическое
  именование документов `doc/ai/qa/NNNN.<тема>.md` (реестры
  `TUI-CHECKS.tsv`/`E2E-MATRIX.tsv` сохраняют фиксированные имена);
  мигрированы 15 ранее выпущенных QA-документов (`0001..0015`) с
  обновлением всех ссылок (`6a3d7f6`).
- Начат этап 2 `ADR-0019`: коммит `512ea1d` — stateful `core.Agent`
  (`NewAgent`/`Run`/`Steer`/`FollowUp`/`QueuedPrompts`/`Messages`/
  `Usage`) с хуками `PrepareRequest`/`TransformContext`/`FinishTurn`/
  `BeforeToolCall`/`AfterToolCall`, очередями steering/follow-up и
  встроенной компакцией между запросами; `core.Run` стал совместимой
  обёрткой; CLI/RPC/TUI/subagent передают настройки компакции.
- Регресс: `internal/core/agent_test.go` (хуки, steering, follow-up,
  FinishTurn End, встроенная компакция); `go test ./internal/core
  ./internal/cmd -count=1` PASS на чистом worktree коммита.
- Следующий срез этапа 2: перевести TUI на `Agent.Steer`/`FollowUp`/
  `QueuedPrompts` и убрать дублирующие очереди/компакцию из TUI.


## Сессия 2026-12-20: scroll-lines (1..8, default 2) и стандарт defaults.go/const.go/пустые строки (AI-ассистент)

- По указанию Автора изменены параметры `scroll-lines`: по умолчанию 2,
  минимум 1, максимум 8 (`D-91`). Значения вынесены в
  `internal/config/defaults.go`/`const.go`; валидация, env, CLI/TUI,
  `Choices` и подсказки используют константы; обновлены `SPEC-T`,
  `SPEC-B`, руководства RU/EN, `DECISIONS.md`; тесты
  `Test_ScrollLinesConfigValidation`, `TestScrollLinesBounds`,
  `TestMouseWheelScrollStepConfig`, `TestCtrlUpDownSmoothScroll`.
- В `doc/CODING-STANDARD.md` внесены 3.1a/3.1b (значения по умолчанию в
  `defaults.go`, неизменяемые константы в `const.go`, запрет магических
  чисел) и раздел 17 «Пустые строки перед комментариями» (заимствован из
  `cnet/doc/CODING-STANDARD.md` §14); `D-92`. Заголовок стандарта —
  версия 0.2 от 2026-12-20.
- Код приведён в соответствие: пакеты получили `defaults.go`/`const.go`,
  fallback-литералы и таймауты/лимиты/права/имена файлов заменены
  константами, убраны дубли значений; исправлены пустые строки перед
  doc-комментариями (23 файла). Добавлен `tools/blanklines` и цель
  `make blanklines-check` (входит в `make check`).
- Проверки: `go test ./...` PASS; `make check` PASS (включая
  `blanklines-check`, tui-tmux 30/30, e2e, readme/confdocs-check).
- В дереве присутствовал внешний untracked-файл
  `internal/core/agent_queue.go` — включён в коммит без изменений.

## Сессия 2026-12-20: этап 2 — TUI на очередях core.Agent (AI-ассистент)

- Коммит `2287ab9`: TUI использует `QueueController` (`cmd/tui_queue.go`)
  поверх `core.Agent` (`Steer`/`FollowUp`/`QueuedPrompts`/
  `DequeueQueues`); удалены собственные поля `queued`/`followUps` из
  TUI; `Alt+Enter`/`Alt+Up`/`Esc` работают через очередь ядра.
- В ядро добавлены `EventTurnEnd`/`EventUserMessage`
  (`internal/core/agent_events.go`): TUI фиксирует каждый потоковый
  ответ и доставленные очередь-сообщения по порядку; `finishExec`
  больше не запускает следующий Run для очереди.
- Регресс: `TestStreamTurnEndAndQueuedUserMessage`,
  `TestQueueAndSearch`, `TestRetryAndPendingZoneRender`;
  `go test ./internal/core ./internal/cmd ./internal/tui -count=1` PASS
  на чистом worktree; tmux `UI-015` PASS (steering в одном Run).
- Следующий шаг: свести TUI-суммаризацию компакции к
  `TransformContext`/ядру; добавить retry/overflow/autoContinue по
  образцу opencode.

## Сессия 2026-12-20: этап 2 — overflow-recovery и единая компакция ядра (AI-ассистент)

- Коммит `7b9d30b`: из TUI удалена дублирующая авто-компакция
  (`maybeAutoCompact`/`estimateContextTokens`); авто-компакция теперь
  выполняется в `core.Agent` по `Options.Compaction*` (передаются из
  CLI/TUI/RPC/subagent), ручной `/compact` с LLM-суммаризацией остаётся.
- В `internal/core/agent_model.go` добавлено однократное
  overflow-восстановление: при `context length/window/...` ошибке
  (HTTP 400/413/422) и отсутствии отправленных дельт история сжимается
  `compaction.Compact`, запрос повторяется один раз; повторная ошибка
  возвращается явно. Тесты:
  `TestAgentOverflowRecoveryCompactsAndRetriesOnce`,
  `TestAgentOverflowRecoveryStopsAfterOneRetry`.
- Проверки: `go test ./internal/core ./internal/cmd ./internal/tui
  -count=1` PASS; `make check` PASS (`we 0.0.1+7b9d30b`, tmux 30/30).
- Остаток: `autoContinue` при usage-limit (как у opencode) — отдельный
  следующий шаг.

## Сессия 2026-12-20: ADR-0019 этапы 2–3 — auto-continue usage-limit, retry-события и завершение ADR (AI-ассистент)

- Коммит `52f1319`: реализация D-93 и завершение ADR-0019.

- По указанию Автора «Выполни ADR-0019 ДО КОНЦА» завершены этапы 2–3
  (`D-93`).
- `internal/llm/limits.go`: классификация usage/quota/rate-limit ошибок
  (`IsUsageLimit`) и разбор reset-подсказок (`Retry-After`,
  `retry-after-ms`, `x-ratelimit-reset*`, `anthropic-ratelimit-*-reset`,
  временные/длительностные маркеры тела) в `HTTPError.RetryAfter`/
  `ResetAt`; адаптеры используют `newHTTPError`.
- `internal/core`: `Options.AutoContinueAtUsageLimit`, ожидание сброса в
  `Agent` (<=3 ожиданий, <=24h каждое, fallback 60s, отмена `context`, без
  повтора после дельт), `EventRetry` из `llm.WithRetryCallback` и
  usage-limit wait; `EventRetry` в JSONL (`retry`).
- Конфигурация: `auto-continue-at-usage-limit` (default `false`) в
  `Config`/`config get/set/unset`/`/config auto-continue`/пункт 33
  `/config`, передаётся в CLI/RPC/TUI/subagent.
- TUI: `EventRetry` обновляет `Retrying (i/n) in Ns...` и очищается при
  ответе/ходе/завершении.
- Тесты: `internal/llm/limits_test.go`,
  `internal/core/agent_usage_limit_test.go`,
  `internal/tui/retry_status_test.go`, обновлены config/setup/settings
  тесты; tmux `UI-032` (31/31 PASS).
- Обновлены `doc/ARCHITECTURE.md`, SPEC (`REQ-ARCH-006`,
  `REQ-LLM-010`, `REQ-SEC-038`, `REQ-TUI-013`), `TRACE-MAP.tsv`/
  `TRACE.tsv`, руководства RU/EN, man, ADR-0019/реестр ADR, research
  0011, QA 0001.
- Проверки: `go test ./... -count=1` PASS; tmux 31/31 PASS; `make check`
  (перед коммитом).

## Сессия 2026-12-20: коридор 0.0.1 — вторая модель и общий движок интерактивной конфигурации CLI/TUI (AI-ассистент)

- В коридоре 0.0.1 добавлена вторая модель `opencode-go/deepseek-v4-pro`
  через CLI; проверены YAML/комментарии/default/негативные кейсы; артефакты
  `build/corridor/2026-12-20-second-model/`; протокол
  `doc/ai/qa/0016.corridor-0.0.1.md`.
- По итогам коридора и анализа удобства/обслуживаемости зафиксирован
  пробел (нет интерактивного CLI-аналога `/wizard`/`/config`), оформлены
  `ADR-0020` (`D-94`), `PLAN-0065` (WE-0068), `REQ-CFG-017`/`AC-CFG-08`;
  в протоколе отмечено, что ADR и план возникли как результат
  тестирования продукта, а не сами по себе.
- Реализован общий движок в `internal/config` (`wizard_flow.go`,
  `setup_flow.go`): шаги/дефолты/валидация/применение мастера и областей
  переиспользуются TUI `/wizard`/`/config` и CLI; `internal/tui`
  переведён на него, `internal/cmd/config_kv.go` — на общие хелперы.
- CLI: `we config wizard` (авто на TTY или `--interactive`, скрытый
  секрет, `TAB`, probe, запись через `config.Service.Wizard`) и
  `we config setup [<area> [<param>] [<value>]]` (область/мастер/прямой
  ввод, `keys`/`--defaults` в `keybindings.yaml`); отмена/EOF без записи,
  не-TTY без флага — понятная ошибка.
- Тесты: `internal/config/flow_test.go`,
  `internal/cmd/config_interactive_test.go`, PTY-проверка в
  `scripts/cli-pty-test.py`, TUI-тесты; `go test ./...` PASS; `make check`
  PASS (`we 0.0.1+bd92e3b`, tmux 31/31, cli-pty ok); `make readme`,
  `make index` обновлены; `make safe-go-scan` без ухудшения храповика.
- Обновлены SPEC/TRACE, руководство RU/EN, man RU/EN, README
  пакетов, `STATE.md`; `doc/ARCHITECTURE.md` не требовал изменений
  (границы пакетов сохранены).

## Сессия 2026-12-20: BUG-0018 — flood длинного промпта setup (ИСПРАВЛЕН) и TD-004

- По сообщению Автора о многократном выводе строки при наборе в режиме
  setup: воспроизведено в PTY/tmux 80x24 (`we config setup
  --interactive`, тема `green-unix`); до фикса на экране 11 строк
  `Theme (` (артефакты `build/bugs/0018/tmux-before/after.txt`,
  `pty-before/after.txt`).
- Первопричина: `internal/cliui/lineedit.go` `redraw()` использовал
  `\r\x1b[K` и relative `\x1b[nD`, не учитывая перенос длинного
  промпта/ввода; новый блок не очищался с первой строки.
- Исправление `d39e58b` (`fix(cliui): clear wrapped prompt rows on redraw`):
  ширина из `TermSize`, учёт ячеек/строк/колонок, очистка блока
  `\r`+`\x1b[NA`+`\x1b[J`, корректные позиционирование курсора и
  `finishLine`, возврат ошибок записи. Регрессы:
  `TestLineEditorWrappedPromptRedrawClearsPreviousRows`, tmux-проверка
  `setup_wrap_tmux_check` в `scripts/cli-pty-test.py`; `make check` PASS.
- Заведены `doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`,
  техдолг `TD-004` (`doc/ai/debt/TECH-DEBT.md`, P2, ОТКРЫТ; PLAN-0066
  ЧЕРНОВИК, WE-0069) по указанию Автора о полной автоматизации
  тестирования управления конфигурацией TUI/CLI, автодополнения, fuzz,
  корректности вывода и подсказок; обновлены `TODO.md`, протокол
  `doc/ai/qa/0016.corridor-0.0.1.md`.

## Сессия 2026-12-20: BUG-0019 — `config wizard` переписывает `config.yaml` (ОТКРЫТ)

- По сообщению Автора о том, что `bin/we config wizard` меняет
  `config.yaml`, а не только модельный файл: воспроизведено в tmux 80x24
  (`WE_AGENT_DIR` с `config.yaml` из 12 байт `theme: dark`); после мастера
  `config.yaml` 3174 байта (21 значение по умолчанию + комментарии),
  `models.yaml` создан; в выводе `config written: .../config.yaml`.
  Артефакты: `build/bugs/0019/{tmux-existing.txt,config-before.txt,config-after.txt}`.
- Первопричина: `internal/config.Service.Update`/`Wizard` вызывают
  `config.Save`, который безусловно пишет оба файла (`models.yaml` и
  нормализованный `config.yaml` со всеми дефолтами), без разделения
  целевого файла; симметрично `we config set theme dark` создаёт
  `models.yaml` с `{}`.
- Заведён `doc/ai/bugs/0019.config-wizard-rewrites-config-yaml.md`
  (P1, ОТКРЫТ): предложены раздельные записи моделей/настроек и регрессы
  на неизменность соседнего файла; код пока не менялся.

## Сессия 2026-12-20: BUG-0020 — `/wizard` оставлял старую модель при новом провайдере (ИСПРАВЛЕН)

- По сообщению Автора в этапе 3 коридора: при вводе нового провайдера
  `bigpc-q4` в `/wizard` мастер предлагал `deepseek-v4.1-flash` и
  API/URL/цены `opencode-go`.
- Первопричина: `WizardDefaults` строился из текущей модели один раз, а
  `WizardState.Submit` не пересматривал defaults оставшихся шагов при
  смене имени провайдера.
- Исправление `92898bc` (`fix(config): reset wizard prefill when provider
  changes`): `resetAfterProviderChange()` при другом имени провайдера
  сбрасывает `Defaults`/`Data`/`Prompt` оставшихся шагов к базовым
  значениям нового мастера; при прежнем провайдере предзаполнение
  текущей модели сохранено; TUI синхронизирует `wizardDefaults`.
- Регрессы: `TestWizardStateProviderChangeResetsOldModelPrefill`,
  `TestTUIWizardNewProviderResetsOldModelDefaults`,
  `TestConfigWizardInteractiveNewProviderClearsOldPrefill`;
  `REQ-CFG-016`/`AC-CFG-08`/трассировка обновлены; тесты и `make check`
  PASS. Заведён `doc/ai/bugs/0020.wizard-new-provider-keeps-old-model.md`;
  отмечено в протоколе `doc/ai/qa/0016.corridor-0.0.1.md`.

## Сессия 2026-12-20: проверка этапа 3 коридора (`bigpc-q4`)

- Автор сохранил `bigpc-q4/qwen4-35b-a3b` через TUI `/wizard`.
  Проверка: `build/corridor/2026-12-20-stage3-bigpc/`; `config validate`
  PASS; 3 модели; поля `bigpc-q4` соответствуют этапу 3 (`openai-completions`,
  IPv6 URL, context-window 131072, `power-watts: 350`,
  `energy-price-kwh: 10`, `currency: RUB`, без input/output-cost);
  `default-model` остался Flash, `last-model` — bigpc; `auth.yaml`
  содержит только `opencode-go`, секретов нет.
- Замечания: `max-tokens` не задан (можно `config model edit ... --max-tokens
  32768`), `thinking`/`tools` TUI `/wizard` не спрашивает (PLAN-0060
  §2.6 п.4), `config.yaml` затронут — относится к открытому BUG-0019.
  Запись в `doc/ai/qa/0016.corridor-0.0.1.md` (§2.6, строка этапа 3).

## Сессия 2026-12-20: `D-95` — подсветка горячих клавиш в меню Approval/Trust

- По указанию Автора горячие клавиши в интерактивных меню Approval/`/perm`
  и в inline-вопросе доверия (`y`/`n`) подсвечиваются цветами активной
  темы: меню/справка — жирный `accent`, `y`/`n` — `success`/`error`;
  обычный текст меню рисуется `text` темы, поэтому контраст сохраняется в
  любой теме; plain/`NO_COLOR` без ANSI.
- Реализация: `internal/tui/trust_menu.go`
  (`styleTrustMenuLine`, `styleTrustPromptLine`, `trustMenuKeySpans`),
  `internal/tui/tui.go` (рендер строк меню и trust-вопроса в raw TUI).
- Проверки: `TestTrustMenuAndPromptHotkeysHighlightedByTheme` (Go,
  пользовательская тема с `accent`/`success`/`error`), tmux `UI-033`;
  `go test ./internal/tui -count=1`, `make tui-tmux-check` (32/32 PASS),
  `make check` PASS. Обновлены `REQ-TUI-025`/`REQ-TUI-026`, `SPEC-T`,
  `SPEC/TRACE*.tsv`, руководства RU/EN, `TUI-CHECKS.tsv`, `D-95`.

## Сессия 2026-12-20: BUG-0021/0022 — defaults мастера и thinking/tools (ИСПРАВЛЕНЫ)

- По сообщению Автора: `Enter` в мастере на `context-window`/`max-tokens`
  не принимал указанное значение по умолчанию (модель `bigpc-q4` осталась
  без `max-tokens`), мастер не спрашивал `thinking`/`tools`.
- Исправление `2dfab88` (`fix(config): add wizard thinking/tools and model
  defaults`): новые дефолты мастера 131072/32768 с показом `[N]` и
  обработкой `0`/`none`/`-`; шаги `thinking`/`tools` (`true|false`,
  Tab, Enter, явный false), `WizardOptions.ThinkingSet/ToolsSet`,
  очистка старых `true` в `models.yaml` (`removeModelBoolFlags`),
  CLI-флаги `--thinking`/`--tools[=false]`; тесты
  `TestWizardNewModelDefaultsAndExplicitUnset`,
  `TestServiceWizardExplicitThinkingAndToolsFalse`,
  `TestConfigWizardFlagsThinkingToolsSetAndClear`, обновлены TUI/CLI
  wizard-тесты, `const.wizardKeyStep=9`, SPEC `REQ-CFG-013/016`, TRACE,
  руководство RU/EN, PLAN-0060.
- Заведены `doc/ai/bugs/0021.wizard-enter-default-limits.md` (P1) и
  `doc/ai/bugs/0022.wizard-thinking-tools.md` (P2), `QA-0016` §2.7.
- Sandbox-тест этапа 3 (`build/corridor/2026-12-20-stage3-sandbox/`):
  tmux `/wizard` с Enter для context/max, thinking/tools=true, local 2,
  power 350, tariff 10 RUB, save n → `config validate` PASS, `models
  --json` содержит `max-tokens: 32768`, `thinking: true`, `tools: true`;
  отдельный sandbox `we run --no-session --model bigpc-q4/qwen4-35b-a3b
  --no-tools "Reply with OK."` → `OK.`; `make check` PASS.

## Сессия 2026-12-20: прогон 256K (`node-bigpc`), конфигурация `we`, BUG-0024

- Прогон 256K (needle-in-haystack, vLLM `qwen4` на `node-bigpc`): промпт
  263292 токена (> 262144), «иголка» на глубине ~90%; ответ модели
  `XKCD42BLUEWHALE`, `finish_reason: stop`, `usage.prompt_tokens=263292`
  (лимит `max_model_len=524288`, RTX 3090, HiSparse host pool 6 GiB) —
  PASS.
- `we config model edit bigpc-q4 qwen4-35b-a3b --context-window 262144`
  (было 131072); `we config validate` PASS; `models --json` →
  `context-window: 262144`.
- Инцидент: неразрешённые redaction-плейсхолдеры
  (`__WE_<nonce>_URL_<n>__`/`PATH_<n>__`) исполнялись буквально
  (`curl` — «Could not resolve host», `cp` — файлы с именами-плейсхолдерами
  в корне дерева, удалены), отмена длинной bash-команды вернула
  `command canceled` без причины, `HTTP=200 size=0` без диагностики —
  задача не выполнялась, причина не наблюдалась. Заведён
  `doc/ai/bugs/0024.task-failure-no-observability.md` (P1, ОТКРЫТ).
- Временные артефакты прогона удалены (корень дерева, `/tmp`, `node-bigpc`);
  `git status` — только `0024` и чужие незакоммиченные правки; правки
  Автора в `internal/cmd/*` не тронуты.

## Сессия 2026-12-20: `D-97` — индикатор `<rate>tok/s` в статусе `Working`

- По указанию Автора в TUI во время работы модели после индикатора
  `Working` показывается текущая скорость вывода `<rate>tok/s` (одно
  десятичное, напр. `12.3tok/s`), усреднённая по скользящему окну
  `tps-window-seconds` (1..60, по умолчанию 5; настраивается в файле конфигурации).
- Исследование: opencode v2.6.6 имеет `session.tps` (default true) и
  показывает `· <N.N> tok/s`; внутри считает сумму output+reasoning
  токенов сообщения / время стриминга (среднее по сообщению, не окно);
  в pi 1.10.0 аналога не найдено. Реализовано скользящее окно по
  указанию Автора; оценка токенов text+thinking дельт 4 байта/токен без
  ошибок округления на мелких дельтах.
- Код: `internal/tui/tps.go` (`tokenRateTracker`,
  `formatTokenRate`), `internal/tui/footer.go` (полный/компактный футер
  после `Working` до `RXtok:`), `internal/tui/tui.go` (сброс на
  запрос/завершение, запись дельт, пункт 34 `/config`, стадия меню),
  `internal/config/*` (`tps-window-seconds`, `Min/Max/DefaultTpsWindowSeconds`,
  `WE_TPS_WINDOW_SECONDS`, валидация, область `tps-window`, confdocs),
  `internal/cmd/config_kv.go` (get/set/unset).
- Нормативно/документация: `REQ-TUI-027`, `SPEC.md`, `SPEC-T`
  §2.1.4/2.1.6/5.7/6/7, `SPEC-B` §2, `SPEC-Q` `AC-TUI-01`,
  `TRACE-MAP.tsv`/`TRACE.tsv`, руководства RU/EN, man RU/EN,
  `TUI-CHECKS.tsv`, `QA-0001`, `D-97`.
- Проверки: `go test ./... -count=1` PASS; `go test
  ./internal/config ./internal/cmd ./internal/tui -count=1` PASS; tmux
  `UI-034` PASS (`Working` → `N.Ntok/s` → `RXtok:`, layout <=80);
  полный `make check` PASS (33 tmux checks, `we 0.0.1+540adec`).

## Сессия 2026-12-20: BUG-0023 — флаг модели `thinking` не влиял на payload (ИСПРАВЛЕН)

- По вопросу Автора о назначении параметра `thinking` у модели:
  подтверждён дефект — `Model.Thinking` читался/писался и показывался, но
  при сборке `llm.Request` не проверялся; `thinking: false` не запрещал
  thinking-payload (`--thinking`, `:level`, TUI `/thinking`).
- Исправление `540adec` (`fix(config): enforce model thinking capability`):
  `internal/cmd/thinking.go` (`clampThinking`), применён в `run.go` и
  `tui.go` (previewer/executor); для явно настроенной модели с
  `thinking: false` уровень клампится к `off`, `thinking: true` разрешает
  payload, динамические/legacy модели без метаданных сохраняют уровень.
- Тесты: `TestRunThinkingClampedByModelCapability`,
  `TestClampThinkingModelCapability` (артефакт
  `build/bugs/0023/test.log`); SPEC `REQ-LLM-001`, `SPEC-D` §6,
  руководства RU/EN обновлены.
- Заведён и закрыт `doc/ai/bugs/0023.model-thinking-flag-not-enforced.md`
  (P1, ИСПРАВЛЕН).

## Сессия 2026-12-20: D-96 — удаление legacy single-provider полей (ADR-0021)

- По указанию Автора: удалены top-level legacy-поля
  `provider`/`model`/`base-url` из `Config`/`ModelsFile`, кода
  (`Normalize`, `Validate`, `Resolve`, `SetDefaultModel`, `Save`/`Migrate`,
  `applyEnv`, CLI/TUI) и `models.yaml` (в т.ч. `~/.we/models.yaml`).
- Введено необязательное `default-ref` как явный fallback селекторов
  `default-model: last|default|auto`; `WE_PROVIDER`/`WE_MODEL`/
  `WE_BASE_URL` работают runtime-переопределениями; эфемерный провайдер
  по имени API сохранён для flag/env-only запуска; `ListModels`/
  `ListProviders` показывают настроенные провайдеры (+ эфемерный при
  явной ссылке).
- Нормативно/документация: `ADR-0021`, `D-96`, `SPEC-B` §2.0a/2.1,
  `REQ-CFG-012/015`, `SPEC-D` §6, `TRACE*.tsv`, руководства RU/EN,
  `internal/config/README*`.
- Тесты: `Test_LegacySingleProviderKeysRejected`,
  `Test_LegacySingleProviderKeysInModelsRejected`,
  `Test_SaveOmitsLegacySingleProviderKeys`,
  `TestDefaultModelSpecialSelectors`,
  `TestRecordLastModelPersistenceAndRoundTrip`; `go test ./... -count=1`
  PASS; `make check` PASS (33 tmux checks, cli/tui PTY).

## Сессия 2026-12-20: разбор прерывания сессии 145217, BUG-0024/0025 (ИСПРАВЛЕНЫ)

- Разобрана сессия `20261220-145217-816aa3acabfa`: причина «сессии
  прерываются без ясной причины» — комбинация (а) неразрешённых
  redaction-плейсхолдеров после возобновления (vault только в памяти,
  старые токены `__WE_d3cf19_…__` исполнялись буквально / молча
  пропускались) и отсутствия диагностики отмены bash (`command canceled`
  без причины/длительности), (б) `we tui --resume <id>` молча
  игнорировал позиционный ID, открывал picker и после Esc создавал новую
  сессию.
- Исправлен 0024: `redact.Engine.Unresolved`, проверка аргументов после
  `Unmask` в `core.decodeToolInput` с отказом исполнять инструмент
  (`IsError`, событие `error`/`tool_end`), причина и длительность в
  `handleBash` (`cause: …`, `elapsed`, `process group killed`),
  `Event.DurationMs`, `duration_ms` в JSONL/логах `tool end` (warn при
  ошибке), `SPEC-C` §4.0a; тесты
  `TestUnmaskReportsUnresolvedPlaceholder`,
  `TestToolCallWithUnresolvedPlaceholderRejected`,
  `TestBashCancelResultIncludesCauseAndDuration`; артефакт
  `build/bugs/0024/test.log`.
- Исправлен 0025: `we tui --resume <id>` загружает указанную сессию без
  picker, лишние позиционные аргументы — код 2; тест
  `TestTUIResumeExplicitIDLoadsSession`.
- Документы: `doc/ai/bugs/0024...md` (ИСПРАВЛЕН),
  `doc/ai/bugs/0025.tui-resume-explicit-id.md` (ИСПРАВЛЕН).
- Проверки: targeted `go test ./internal/redact ./internal/core
  ./internal/tools ./internal/cmd ./internal/tui ./internal/session
  -count=1` PASS; `make check` PASS (см. отчёт сессии).

## Сессия 2026-12-20: BUG-0026 — tool-вывод после итогового ответа (ИСПРАВЛЕН)

- По сообщению Автора: в TUI служебный вывод (`[tool] ...`) появлялся после
  ответа `Assistant:`; ожидаемый порядок — `You:` → `Intermediate:` (tools/
  thinking/статусы) → `Assistant:`.
- Первопричина: `EventTurnEnd` фиксировал `Assistant:`-ответ до сброса
  `s.toolEntries` (он делался только в `finishExec`); плюс при готовности
  `execDone` раньше буферизованных `execEvents` очередь событий инструмента
  не вычитывалась. Исправление `fix(tui): keep tool entries before final answer`:
  `flushToolEntries()` в `EventTurnEnd`/`EventUserMessage`, `drainExecEvents()`
  в начале `finishExec`.
- Регрессы: `TestToolEntriesPrecedeAssistantAnswer`,
  `TestFinishExecDrainsQueuedEventsInOrder`, tmux `UI-035`; артефакты
  `build/bugs/0026/test.log`, `build/tui-tmux/UI-035.txt`; протокол
  `doc/ai/qa/0001.tui-pi-parity.md` (34/34 PASS), `TUI-CHECKS.tsv`,
  `SKILL.md` (UI-001..035), `REQ-TUI-023`; дефект
  `doc/ai/bugs/0026.tui-tool-output-after-answer.md` (P1, ИСПРАВЛЕН).
- Проверки: `make tui-tmux-check` PASS (34/34), `make check` PASS.

## Сессия 2026-12-20: BUG-0027/0028 — TAB провайдеров в /wizard (ИСПРАВЛЕНЫ)

- По сообщению Автора: в `/wizard` шаг `provider` не предлагал по `TAB`
  других настроенных провайдеров (был доступен только текущий из
  `default-model`).
- Исправлено: `Config.ProviderNames()`, `WizardChoices("provider",
  providers...)` (сортировка/дедуп), `WizardState.Providers`,
  `NewWizardStateForConfig`; TUI `wizardConfig`/`wizardProviderNames`
  передают провайдеров в `currentInputChoices`/`inputModeIndicator`
  (`Tab=complete`) и `handleWizardInput`; CLI `config wizard` использует
  `NewWizardStateForConfig`.
- Сопутствующий 0028: `cliCompleter` пропускал первое совпадение на пустом
  префиксе и не перебирал совпадения повторным `TAB` (не хранил
  `matches`); исправлено кэшированием набора совпадений.
- Регрессы: `TestWizardProviderTabCompletionFromConfig`,
  `TestWizardChoicesProvidersFromConfig`,
  `TestCLICompleterCyclesMatchesFromEmptyPrefix`, PTY
  `wizard_provider_tab_pty_check`, tmux `UI-036` (35/35 PASS); артефакты
  `build/bugs/0027/`.
- Документы: `doc/ai/bugs/0027...md`, `doc/ai/bugs/0028...md` (ИСПРАВЛЕНЫ);
  `REQ-CFG-017`, `REQ-TUI-025`, `SPEC-T`, `TRACE*.tsv`, `TUI-CHECKS.tsv`,
  `SKILL.md` (UI-001..036), `0001.tui-pi-parity.md`, руководства и man
  RU/EN; README пакетов пересобраны (`make readme`).
- Проверки: `go test ./...` PASS; `make check` PASS (tmux 35/35, CLI/TUI
  PTY). Коммиты `e3e3a7a`, `92d9e92` в `develop`, без push (`D-07`).

## Сессия 2026-12-20: BUG-0029 — подсветка `Assistant:` и фон строк до края (ИСПРАВЛЕН)

- По сообщениям Автора: `Assistant:` должен быть таким же ярким и
  подсвеченным, как `You:` (маркеры категории «кто говорит»); фон
  выделенного текста MUST заполнять пробелы до конца строки.
- Исправление: в темах `dark`/`pi` заданы
  `assistantMessageText: 38;5;231;1` (яркий жирный) и
  `assistantMessageBg: 48;5;237`; в `renderRawAt` ANSI/markdown-строки
  групп с фоном дополняются фоновыми пробелами до `availWidth` (минус
  полоса прокрутки) через `fillMessageBackground`; plain-строки уже
  добивались `paintMessageLine`.
- Регрессы: `TestAssistantThemeBrightHighlighted`,
  `TestMessageBackgroundFillsFullWidth`, tmux `UI-037` (36/36 PASS);
  `REQ-TUI-023`, `SPEC-T`, `TRACE*.tsv`, руководства RU/EN, протокол
  `0001`, `TUI-CHECKS.tsv`, `SKILL.md` (UI-001..037).
- Дефект `doc/ai/bugs/0029.tui-highlight-label-and-row-background.md`
  (P2, ИСПРАВЛЕН); артефакты `build/bugs/0029/test.log`,
  `build/tui-tmux/UI-037.*`.
- Проверки: `make tui-tmux-check` PASS (36/36), `make check` PASS.

## Сессия 2026-12-20: BUG-0030 — библиотечный slog в TUI (ИСПРАВЛЕН)

- По сообщению Автора: после последнего шага `/wizard` поверх TUI на
  мгновение появлялось `INFO config file updated ...` и ломало раскладку.
- Первопричина: `yconf` пишет информационные записи через глобальный
  `log/slog` в stderr; `tuiLogWriter` подавлял только `xlog`, поэтому
  стандартный slog-handler писал поверх raw-TUI до следующей перерисовки.
- Исправление: `configureSlogSink(quiet)` в `internal/cmd/logging.go`
  (интерактивный TUI на TTY → `slog.DiscardHandler` на время
  `tui.New().Run`, затем восстановление); line-mode/non-TTY и CLI
  сохраняют stderr-логи; значимый результат мастера (`wizard saved`,
  `probe`, `reloaded`) остаётся в транскрипте.
- Регрессы: `TestConfigureSlogSinkSuppressesTerminalLibraryLogs`, tmux
  `UI-038`; артефакты `build/bugs/0030/{frames.txt,after-fix-frames.txt}`;
  `REQ-TUI-011`, `SPEC-T` §2.2, `TRACE*.tsv`, `TUI-CHECKS.tsv`,
  `SKILL.md` (UI-001..038), `QA-0001`.
- Дефект `doc/ai/bugs/0030.tui-log-message-corrupts-layout.md` (P1,
  ИСПРАВЛЕН); проверки: `go test ./internal/cmd`,
  `scripts/cli-pty-test.py`, `UI-038` PASS; коммит в `develop`, без push
  (`D-07`).

## Сессия 2026-12-20: BUG-0031 — регресс стиля Assistant после 0029 (ИСПРАВЛЕН)

- `doc/ai/bugs/0031.assistant-style-regression.md` (P1, ИСПРАВЛЕН):
  регресс после 0029 — весь ответ стал жирным/ярким; стиль меток
  говорящего `You:`/`Assistant:` отделён от обычного тела ответа; фон
  группы применяется безусловно ко всей строке целиком (включая
  хвостовые пробелы и полосу прокрутки). Иерархия контраста: ВОПРОС →
  бледный ПРОМЕЖУТОЧНЫЙ ВЫВОД → контрастный ОТВЕТ.
- Нормативно: `D-98`, `REQ-TUI-023`, `SPEC-T` §2.1.3/§5.10, `TRACE*.tsv`,
  руководства RU/EN, `TUI-CHECKS.tsv` (`UI-037`), `SKILL.md`,
  `QA-0001`; тесты `TestSpeakerLabelsShareBrightStyle`,
  `TestMessageContrastHierarchy`, `TestMessageBackgroundFillsFullWidth`,
  tmux `UI-037`; артефакты `build/bugs/0031/`.
- Проверки: `go test ./internal/tui -count=1` PASS; `make tui-tmux-check`
  PASS (37/37); `make check` PASS.

## Сессия 2026-12-20: BUG-0019 — область записи config.yaml/models.yaml (ИСПРАВЛЕН)

- `doc/ai/bugs/0019.config-wizard-rewrites-config-yaml.md` (P1, ИСПРАВЛЕН):
  `Service.Update` сравнивает JSON-снимки модельной и настроечной частей
  (`modelsPart`/`settingsPart`) и вызывает `SaveModels`/`SaveSettings`/
  `Save` только для фактически изменённой области; модельные операции не
  создают/не переписывают `config.yaml`, операции настроек — `models.yaml`;
  `stripModelKeys` не переписывает файл без legacy-ключей; вывод
  `config written:` в CLI-мастере указывает `models.yaml`.
- `Save` сохранён для полной записи (`config init`/`migrate`);
  `SPEC-B` §2.0a дополнена инвариантом области записи.
- Регрессы: `TestWizardDoesNotTouchConfigYAML`,
  `TestUpdateWritesOnlyChangedFileScope`, `TestSaveModelsAndSettingsTargets`,
  `TestSettingsUpdateDoesNotRewriteModelsYAML`,
  `TestSettingsSaveStripsLegacyModelKeys`, `TestTUIWizardWritesOnlyModelsFile`,
  `TestConfigWizardFlagsWriteOnlyModels`, `TestConfigSetDoesNotCreateModelsYAML`;
  обновлены `Test_ServiceProviderModelOperationsAndCredential`,
  `Test_Main_ConfigWizardModelsAndCRUD`,
  `TestConfigWizardInteractiveCreatesCloudModelAndSecret`; PTY
  `wizard_pty_check`/`wizard_scope_clean_check`; артефакт
  `build/bugs/0019/test.log`.
- Проверки: `go test ./...` PASS, `make cli-pty-check` PASS,
  `make check` PASS (37/37 tmux); коммит `6a56fd4` в `develop`, без push
  (`D-07`).

## Сессия 2026-12-20: коридор 0.0.1 — этапы 5–9 (функционально пройдены)

- Этап 5 (default/selector): CLI `model default` / `set default-model
  last|auto|default` и возврат к явной ссылке; TUI line-mode `/config
  model ...` и `/model opencode-go/deepseek-v4-pro` ↔ Flash; негатив
  `bogus` отклонён; `default-model`/`last-model` = Flash, validate PASS.
  Найден и исправлен BUG-0032
  (`doc/ai/bugs/0032.default-ref-not-cleared.md`): `saveModelsFile`
  удаляет `default-ref` при пустом поле; регресс
  `TestExplicitDefaultModelClearsPersistedDefaultRef`; артефакты
  `build/corridor/2026-12-20-stage5-selectors/`.
- Этап 6 (темы): TUI `/theme light` → `theme: light`; CLI `config theme
  set dark` → `dark`, `theme show`/`get`, негатив `nope`; validate PASS;
  артефакты `build/corridor/2026-12-20-stage6-themes/`.
- Этап 7 (права): reset project → CLI `permissions read-all` (4 правила)
  → TUI `/permissions allow write '**'`/`edit '**'` (6 правил `**`);
  негатив session не persisted; права 0600/0700. Найден и исправлен
  BUG-0033 (`doc/ai/bugs/0033.tui-quoted-command-args.md`):
  `splitCommandFields` (`internal/tui/cmdline.go`) honors quotes;
  регресс `TestSplitCommandFieldsQuotedArgs`; артефакты
  `build/corridor/2026-12-20-stage7-permissions/`.
- Этап 8 (энергия): CLI `models calibrate backpc-q4/qwen4-35b-a3b
  --context-tokens 4096 --runs 3` PASS (27 с, median
  `energy-j-per-token 0.0255437`); TUI line-mode `/energy calibrate
  bigpc-q4/qwen4-35b-a3b --power-watts 350 --runs 1 --context-tokens
  1024` PASS (`0.1282198`; попытка на 512 не получила иглу — отмечено
  как чувствительность reasoning-модели, конфиг не изменён);
  `/energy show` отражает `method: j-per-token`; validate PASS;
  артефакты `build/corridor/2026-12-20-stage8-energy/`.
- Этап 9 (итог): validate/config show/models --json/permissions
  list --json/stat/auth status/secret scan PASS; 6 моделей, 6 project
  правил `**`, `theme: dark`, `default-model`/`last-model` = Flash,
  `auth.yaml` 0600 (credential только `opencode-go`), секретов в
  конфигах нет; артефакты `build/corridor/2026-12-20-stage9-final/`.
- Протокол: `doc/ai/qa/0016.corridor-0.0.1.md` §2.11–2.15 и таблица
  этапов; UX-оценка Автора по этапам 5–9 и решение о готовности/релизе
  ожидают Автора; push (`D-07`) не выполнялся.

## Сессия 2026-12-20: BUG-0034 — в теме `light` не виден текст ввода (ИСПРАВЛЕН)

- По сообщению Автора: в теме `light` текст в редакторе не виден; в tmux
  подтверждено — строка ввода `38;5;235` без фонового SGR на тёмном фоне
  терминала.
- Исправление: в `Theme` добавлен необязательный токен `background`
  (парсится из YAML/JSON), для `light` задан `48;5;255`;
  `applyBaseBackground` в `renderRawAt` покрывает базовым фоном каждую
  строку/пустые ячейки до `cols`, повторно применяет фон после SGR-reset;
  `NO_COLOR`/plain и тёмные темы с пустым `background` не меняются.
- Регрессы: `TestLightThemeBackgroundAndInputVisibility` (контраст
  `38;5;235` на `48;5;255` ≥7, ширина строки 80, plain unchanged), tmux
  `UI-039` (38/38 PASS); `REQ-TUI-016`, `SPEC-T`, `TRACE*.tsv`, руководства
  RU/EN, `TUI-CHECKS.tsv`, `SKILL.md` (UI-001..039), `QA-0001`.
- Дефект `doc/ai/bugs/0034.light-theme-input-invisible.md` (P1,
  ИСПРАВЛЕН); `make check` PASS.

## Сессия 2026-12-20: PLAN-0067 и ADR-0022 — единый `config` по схеме файлов

- По указаниям Автора (один путь на настройку; паритет CLI/TUI; путь к
  опции совпадает в TUI, CLI и файле `файл→секция→опция`; `setup` и
  `wizard` не нужны отдельно; `TAB`/`Enter`/`Esc`; без обратной
  совместимости) подготовлены `doc/ai/adr/0022-schema-addressed-config-command.md`
  (ПРЕДЛОЖЕНО, `D-99` проект) и
  `doc/ai/plans/0067.plan-config-schema-unified-commands.md` (ЧЕРНОВИК,
  WE-0070) с тремя проходами критического анализа.
- Ключевые решения: канонический адрес `<файл>:<путь YAML>`
  (`config.yaml:theme`, `config.yaml:ui.lang`, `models.yaml:default-model`,
  `models.yaml:providers`, `keybindings.yaml`); один `config` (CLI/TUI),
  без `setup`/`wizard`/`/theme`/`/lang`/`/mode`/`/full-access`/алиасов;
  каталог `OptionDef`/`SectionDef` в `internal/config`, общий flow и
  `CompletionCycle` в `internal/cliui`; меню повторяет схему файлов;
  `set <адрес> [<значение>]` — единственный путь изменения опции;
  основные действия (сессии, активная модель, правила прав, доверие,
  redaction preview, MCP, расширения) остаются отдельными командами.
- Уточнения Автора в ходе работы: меню — **дерево** с одним стволом
  `config` и ветками по файлам (`config`, `models`, `keys`, `mcp`,
  `permissions`, `trust`, `auth`); путь к любому листу идёт через ствол/
  ветку; `/config models` заменяет `/wizard` и `/config provider`;
  `/theme` не становится даже алиасом; полный `TAB` на любом уровне
  дерева — знать нужно только `/config`, далее `TAB`/`Enter`/`Esc` ведёт
  к любой опции (зафиксировать в SPEC).
- Подготовлена полная карта опций и способов get/set/list/show:
  `doc/ai/qa/CONFIG-SURFACE.tsv` (173 строки: config.yaml 51,
  models.yaml 33, keybindings.yaml 48, mcp.yaml 15, permissions.yaml 19,
  trust.yaml 4, auth.yaml 3) и пояснение
  `doc/ai/qa/0017.config-surface.md`. Найдены дубли `/theme`/`/lang`/
  `/mode`/`/wizard`/`/config provider` и пробелы (input/output/compat,
  CLI list ключей, TUI `/mcp` заглушка и др.).
- Статус: ожидает утверждения Автора; реализация не начата; `make check`
  и индексы обновляются; push не выполнялся (`D-07`).

## Сессия 2026-12-20: PLAN-0068 / ADR-0023 / D-100 — файлы блокировки конфигурации в `lock/`

- По указанию Автора «lock файлы конфигов в отдельном каталоге»
  перенесены маркеры блокировки записи файлов конфигурации из `~/.we/`
  в `~/.we/lock/` (`config.yaml.lock`, `models.yaml.lock`; каталог 0700,
  файл 0600); для проектных файлов — `<project>/.we/lock/<file>.lock`.
- Реализация: `internal/config/lock.go` (`withConfigLock` через
  `yconf.WithLock`, приватная рабочая копия `lock/.work-*` для
  `yconf.RewriteCommented`/`MigrateCommented`, `atomicWriteConfig` с
  сохранением владельца/прав и `fsync` каталога, симлинков и `<file>.bak`
  рядом с файлом конфигурации), `atomic_unix.go`/`atomic_windows.go`;
  `SaveModels`/`SaveSettings`/`Migrate`/`RecordLastModel` обёрнуты,
  устаревшие `<file>.lock`/`<file>.lock.held` удаляются при следующей
  записи; временные `.work-*` удаляются.
- Спецификация: `REQ-CFG-018`, `AC-CFG-09`, `SPEC.md`/`SPEC-B/D/Q`,
  `GLOSSARY.md`, `TRACE-MAP.tsv`/`TRACE.tsv`, руководство и man RU/EN;
  PLAN-0068, `ADR-0023`, `D-100`, протокол
  `doc/ai/qa/0018.config-lock-directory.md`.
- Регрессы/проверки: `TestConfigLockFilesUseLockDir`,
  `TestLegacyConfigLocksRemovedOnWrite`,
  `TestConfigLockMigrationBackupStaysBesideConfig`,
  `TestConfigLockPreservesSymlinkAndMode`; `go test ./... -count=1` PASS,
  `go test -race ./internal/config` PASS, `make check` PASS (tmux 38/38),
  Windows/arm64 cross-build PASS; артефакт `build/lockdir/`; push не
  выполнялся (`D-07`).

## Сессия 2026-12-20: ADR-0022/D-99 — старт реализации, `pkg/menu` (WE-0070.2)

- Автор: «Давай возьмём реализацию»; уточнение — `/theme`/`/lang` можно
  позже сделать алиасами к `/config theme`/`/config lang`, поддержку
  алиасов заложить в движок; CLI может использовать практически тот же
  синтаксис с `/`.
- Реализован `pkg/menu` (stdlib-only): дерево/`Node`/`Kind`/`ValueKind`,
  валидация путей/иерархии, явные алиасы
  (`AddAlias`/`ResolveAlias`/`Resolve`), `NormalizeToken` с необязательным
  ведущим `/`, порты `Source`/`Selector`/`Actioner`, `Session`
  (`Goto/Enter/Back/Cancel/Input/Cycle/Submit/Unset`), `View`/`Item` с
  `(i/N)`, `TAB`-цикл без автопробела/закрытия, fail-closed ошибки
  `Source`, скрытые значения секретных листьев; тесты
  `pkg/menu/menu_test.go` (navigation/cycle/choices/fail-closed/secret/
  selection/operation/alias) и fuzz `FuzzResolve`.
- Обновлены ADR-0022 (ПРИНЯТО, round 5), PLAN-0067 (В РАБОТЕ, этап 4.2
  выполнен), SPEC (`REQ-TUI-005`, `SPEC-T` §5.3b: активная поверхность
  без алиасов, движок поддерживает явные алиасы и общий токен с `/`);
  `D-99`, `doc/ARCHITECTURE.md`.
- Проверки: `go test ./pkg/menu -count=1` PASS; далее — интеграция
  каталога дерева/`Source` в `internal/config` и адаптеров CLI/TUI
  (этапы 4.3–4.7). Push не выполнялся (`D-07`).

## Сессия 2026-12-20: SPEC/ADR — дерево `config` и полный `TAB` зафиксированы

- Дополнены `doc/ai/adr/0022-schema-addressed-config-command.md` и
  `doc/ai/plans/0067.plan-config-schema-unified-commands.md`: меню — одно
  дерево с корнем `config`, ветками по файлам (`config`, `models`, `keys`,
  `mcp`, `permissions`, `trust`, `auth`) и путём `<ветка>:<путь>`;
  `/config models` заменяет `/wizard`/`/config provider`/`/energy`;
  `/theme` не является даже алиасом; полный `TAB` на каждом уровне
  (голый `/config` → любая ветка/секция/опция/значение, `Enter`/`Esc`).
- Полная карта поверхности: `doc/ai/qa/CONFIG-SURFACE.tsv` (173 строки:
  `config.yaml` 51, `models.yaml` 33, `keybindings.yaml` 48, `mcp.yaml`
  15, `permissions.yaml` 19, `trust.yaml` 4, `auth.yaml` 3) и
  `doc/ai/qa/0017.config-surface.md`; указаны текущие CLI/TUI get/set/
  list/show, дубли/пробелы и целевые способы.
- SPEC: обновлены `REQ-TUI-005` (единое дерево/пути/полный `TAB`),
  `REQ-TUI-022` (ссылка на дерево), `SPEC-T` §5.3b/таблица и
  `.agents/skills/we-tui-testing/SKILL.md`; коммит `4d9d544`. Реализация
  не начата; ожидает утверждения Автора (`D-99` проект).

## Сессия 2026-12-20: ADR-0022 — публичное ядро меню `pkg/menu` и `/model`

- По предложению Автора обобщённый движок меню вынесен в отдельный
  публичный пакет `pkg/menu` (stdlib-only; без `internal/*`, IO/ANSI/YAML/
  секретов): дерево/пути/узлы, `Session` навигации/ввода/выбора,
  `TAB`-цикл, `View`, порты `Source`/формы/действия; предметная область
  (`we`-схема, валидация, запись) — в `internal/config`, ввод/рендер — в
  `internal/cliui`/`internal/tui`.
- Уточнение Автора: `/model` использует ту же библиотеку в режиме
  меню выбора (динамический список/фильтр/маркер, `TAB`/`Enter`/`Esc`,
  `View`), а не отдельный ручной picker; `/model` остаётся действием вне
  дерева конфигурации, меняет только активную модель сессии/runtime
  `last-model`, не `models:default-model`; Ctrl+S-сохранение default как
  второй путь удаляется. В перспективе на том же ядре — `/thinking`,
  `/scoped-models`, `/resume`, `/tree`.
- Обновлены ADR-0022 (round 4), PLAN-0067 (этап 4.2 `pkg/menu`,
  интеграция `/model`, тесты/fuzz/риски/вопросы), `doc/ARCHITECTURE.md`;
  реализация не начата, ожидает утверждения Автора (`D-99` проект).

## Сессия 2026-12-20: причина игнорирования CODING-STANDARD §17 и наставление агентам

- Разбор по указанию Автора: §17 перенесён (D-92) и гейт
  `blanklines-check` есть в `make check`, но агенты его игнорировали,
  потому что правило не было в обязательных входных инструкциях:
  `AGENTS.md` §2 лишь ссылался на стандарт, `doc/loop-prompt.md` требовал
  только `go build, gofmt, go vet` (без `make check`/`blanklines-check`),
  а `agents/README.md` не требовал актуальной ветки/worktree.
  Pre-commit hook гейт не запускает; устаревший worktree
  `feat-tui-editor` (на 166 коммитов позади `develop`) не содержит §17 и
  `tools/blanklines` — 108 находок `blanklines`.
- Наставление: в `AGENTS.md` добавлены явное требование §17 в §2 (Go/YAML,
  гейт), обновление ветки/worktree от `develop` в §4, команда
  `make blanklines-check` в §5, запрет п.16 в §7 и пункт чек-листа в §9;
  обновлены `doc/loop-prompt.md` (чтение стандарта, `make check`/
  `blanklines-check`, актуальный `develop`) и `agents/README.md`
  (правило 9); сообщение `tools/blanklines` ссылается на
  `CODING-STANDARD §17` (тест обновлён).
- Проверки: `go test ./tools/blanklines -count=1` PASS;
  `go run ./tools/blanklines -root .` — ok (384 файла); `make check` PASS.
  Push не выполнялся (`D-07`).

## Сессия 2026-12-20: BUG-0035 — субагент не наследует модель родителя (ИСПРАВЛЕН)

- В сессии `we` (self-hosting) инструмент `agent` без `role`/`model` падал:
  `config: invalid model reference "deepseek-v4.1-flash" (want
  provider/model[:thinking], last, default, or auto)`; обход — явный
  `model: auto`/`provider/model`.
- Первопричина (CORE, коммит `9f43874`): `internal/core/loop.go:190`
  передаёт `ParentModel: opts.Model`, где `core.Options.Model` — голый
  идентификатор модели (`resolved.Model`), а `internal/cmd/subagent.go`
  отдавал его в `agent.ResolveModel` → `cfg.Resolve`, ожидающий
  `provider/model[:thinking]`. Тесты подавали `ParentModel` сразу готовой
  ссылкой (`mock/m1`, `parent/model`), поэтому шов `core → runner` не
  покрывался.
- Исправление (минимальное, без смены контрактов): `subagentParentRef` в
  `internal/cmd/subagent.go` — селекторы и разрешимые ссылки проходят как
  есть, голый идентификатор сопоставляется с настроенными моделями
  (`cfg.ListModels()`, при неоднозначности приоритет `last-model` →
  `default-model`), ненайденный идентификатор — явная ошибка (не тихий
  откат на `default-model`).
- Регресс `TestSubagentRunnerInheritsBareParentModel`
  (`internal/cmd/subagent_runner_test.go`): падал ДО фикса
  (`config: invalid model reference "m1"`), после — PASS, провайдер
  получает модель родителя; `go test ./internal/cmd ./internal/core
  ./internal/agent` PASS; `make check` PASS; артефакты
  `build/bugs/0035/repro-before.log`, `test.log`, `make-check.log`.
- Дефект `doc/ai/bugs/0035.subagent-parent-model-bare-id.md` (P1,
  ИСПРАВЛЕН); `REQ-AGENT-003` в `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`
  дополнен новым тестом (`make trace`); руководства не менялись —
  поведение приведено в соответствие с ними.

## Сессия 2026-12-20: звуковые уведомления расширением Lua через PulseAudio (RS-0012, SKILL, BUG-0036)

- По сообщению Автора (два коротких сигнала при завершении агента, «как в
  opencode»; расширение — для тестов `we`, не в комплекте поставки)
  проведено исследование `doc/ai/research/0012.ext-sound-lua-pulseaudio.md`:
  Lua-расширение `beep` (`hooks: [agent_end]`, `permissions.exec: [paplay]`,
  `secrets: [HOME, XDG_RUNTIME_DIR]`) вызывает
  `we.exec.run("paplay", {"--server=unix:<XDG_RUNTIME_DIR>/pulse/native", ..., "beep.wav"})`;
  WAV — два тона 880 Гц по 160 мс с паузой 180 мс (0,500 с, 44 144 байта).
- Доказательства (`build/research/0012/`, в git не входит): `we ext
  lint/test` PASS; `we ext invoke` со stub-`paplay` (argv/env: `HOME=/tmp`,
  `XDG_RUNTIME_DIR=` пусто, `LANG=C.UTF-8`); реальный `paplay` — 0,519 с,
  звук слышен (подтверждено Автором, длительности удвоены по его просьбе);
  `we run` с mock-LLM (`anthropic-messages`) — ровно один вызов на
  `agent_end`, 0,535 с; наивный вариант без `--server` — `Connection
  refused`; `exec.run` переживает 2-секундный контекст dispatch (sleep 3 →
  3,017 с, предел — extension timeout 5 с); `bwrap`: `/dev/snd` нет,
  pulse pathname-сокет доступен, `paplay --server=unix:/run/user/<uid>/pulse/native`
  в песочнице работает.
- Аналоги: opencode v2.6.6 — встроенные attention-звуки (`sound_pack`
  `opencode.default`, том 0.4, события
  `default/question/permission/error/done/subagent_done`, встроенные
  `bip-bop-0N.mp3`, режимы `iterm2`/`terminal_bell`/`kitty`/`ghostty`).
- Оформлен скил `.agents/skills/we-ext-sound-notify/SKILL.md` (рецепт Lua,
  альтернатива Python/Go, проверка без аудио, запреты, DoD).
- Заведён дефект `doc/ai/bugs/0036.max-tokens-continuation-aborts-run.md`
  (ОТКРЫТ, P1): по сообщению Автора «Ты упал с ошибкой: error: core: model
  response truncated by max-tokens limit (8192); increase max-tokens» —
  обрыв длинного ответа/`tool_use` завершает ход ошибкой и теряет работу
  (`internal/core/agent.go:443-447`), продолжения нет (аналоги: codewhale
  продолжает ответ, pi возвращает оборванный `tool_use` как ошибку
  инструмента); вариант фикса — за Автором.
- Гейты: `scripts/check-scaffold.sh` PASS (links checked=675, broken=0);
  код/контракты не менялись; `build/research/0012/` в `.gitignore`.

## Сессия 2026-12-20: встроенный веб-поиск — IDEA/FEATURES/FAQ/SPEC/ADR (D-102, ADR-0025)

- По указанию Автора зафиксировано решение: веб-поиск (`web_search`) и
  чтение страниц (`web_fetch`) встраиваются в базовый Go-код `we`, а не
  только в расширение; по умолчанию при старте/новой сессии выключены
  (ноль токенов), `/web on` включает, `/web off` выключает в текущей
  сессии. Сравнение: pi 1.10.0 — локальное внешнее расширение
  `~/.pi/agent/extensions/web.ts` (`defaultActive:false`, `/web on|off`,
  сессионное состояние, DuckDuckGo/SearXNG, SSRF-проверка); opencode
  v2.6.6 — встроенные `websearch`/`webfetch`.
- Обновлены `IDEA.md` (I-21, D-102, §1.2/1.4/3.1/4.1/5.3/8.3, spec-map),
  `FEATURES.md`/`FEATURES.pdf`, `FAQ.md` (RU/EN вопросы 15),
  `doc/SPEC/SPEC.md` (`REQ-TOOL-004`), `SPEC-F` (`REQ-SEC-049`),
  `SPEC-Q` (`AC-TOOL-001`), `SPEC-B` (сессионная запись
  `web-tools-state`), `SPEC-C/D/T/V/H`, `doc/ARCHITECTURE.md`,
  `doc/ai/adr/0025-builtin-web-search.md` + реестр ADR, `D-102` в
  `DECISIONS.md`, `PARITY.tsv` (P-039), `PROVENANCE.md`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (включая недостающие строки
  `REQ-CFG-020`/`REQ-LLM-015`); `IDEA.pdf` пересобран.
- Статус: спецификация/документы готовы, реализация Go-кода и тесты — по
  плану (`AC-TOOL-001` PLANNED); код продукта не менялся. Гейты:
  `idea-check` PASS, `glossary-check` PASS, `parity` PASS (39 строк),
  `docs-i18n-check` PASS, `check-scaffold` PASS.

## Сессия 2026-12-20: HTTP/SOCKS5 прокси глобально/провайдер/модель (WE-0072, D-101, ADR-0024)

- По указанию Автора реализована функция HTTP и/или SOCKS5 прокси:
  глобальный `http-proxy` (`config.yaml`), прокси провайдера
  (`providers.<name>.proxy`) и модели
  (`providers.<name>.models.<id>.proxy`); приоритет модель > провайдер >
  глобальный (пустое значение наследует уровень); форматы
  `http://user:password@host:port` (порт по умолчанию 3128) и
  `socks5://user:password@host:port` (1080), авторизация и анонимный
  прокси; TUI-подсказки форматов/портов и маскирование пароля; код
  клиента адаптирован из `cnet/pkg/proxy` (ревизия `ff43d2bd...`) в
  локальный `pkg/proxy` по CODING-STANDARD.
- Реализация: публичный stdlib-only `pkg/proxy` (разбор/валидация/
  редактирование URL без секретов, HTTP `Transport.Proxy` для обычных
  запросов и `CONNECT` с Basic `Proxy-Authorization`, SOCKS5 `CONNECT`
  RFC 1928/1929 no-auth/username-password с `ATYP=domain`, `context`/
  таймауты, очистка дедлайна рукопожатия, закрытие conn при ошибках,
  TLS-проверка сохранена); `internal/config` (`Config.HTTPProxy`,
  `Provider.Proxy`, `Model.Proxy`, `Resolved.Proxy`, fail-closed
  валидация, YAML/JSON round-trip/комментарии, Setup/Wizard/menu source,
  CLI `config set/get/unset http-proxy`, `provider|model add|edit --proxy`,
  `wizard --proxy/--provider-proxy`, интерактивные шаги `provider-proxy`/
  `proxy`, маскирование echo/подсказок/get); `internal/llm`
  (`ProviderSpec.Proxy`, транспорт в `NewClient` под `offlineTransport` с
  таймаутом 90s по умолчанию и приоритетом custom `HTTPClient`, передача
  `resolved.Proxy` в run/субагентах/TUI executor+summarizer/калибровке);
  узкое исключение `internal/llm -> pkg/proxy` в `ARCH-RULES.tsv` и
  `pkg/EXTERNAL.md` §4 (без новых внешних модулей).
- Документы: IDEA (I-08, §1.2/1.4/8.3, spec-map), FEATURES/FAQ (RU/EN,
  кратко), SPEC (`REQ-CFG-020`, `REQ-LLM-015`, `REQ-SEC-024`,
  `AC-CFG-10`, SPEC-B/C/D/F/T/Q), руководства RU/EN, man-страницы,
  `ADR-0024`, `D-101`, `PLAN-0069`, `TRACE-MAP.tsv`/`TRACE.tsv` (строки
  `REQ-CFG-020`/`REQ-LLM-015`), протокол
  `doc/ai/qa/0019.http-socks5-proxy.md`; `IDEA.pdf`/`FEATURES.pdf`
  пересобраны.
- Тесты: `pkg/proxy` (валидные/невалидные URL и секреты, HTTP plain+
  CONNECT auth/anon, SOCKS5 no-auth/userpass/отказ/ошибки/кодирование
  IPv4/IPv6/domain/context/очистка дедлайна/утечки пароля),
  `internal/config` (валидация, приоритет, round-trip/комментарии,
  menu source, Setup, Wizard), `internal/llm` (HTTP/SOCKS5 адаптер,
  offline до прокси, таймаут, custom HTTPClient, безопасные ошибки),
  `internal/cmd` (CLI get/set/unset/provider/model/wizard/legacy, run и
  субагент через прокси, отсутствие утечек), `internal/tui` (шаги
  мастера, маскирование, валидация/очистка/сохранение),
  `internal/calibrate` (калибровка через прокси).
- Проверки: профильные `go test` PASS (`build/proxy/test.log`),
  `go test -race` `pkg/proxy`/`internal/config`/`internal/llm` PASS
  (`build/proxy/race.log`), `go vet ./...`, `blanklines-check`,
  `confdocs-check`, `arch-check`, `check-external` PASS; `trace-check`
  PASS (189 строк). Полный `go test ./...`/`make check` в общем дереве
  блокируется параллельной незавершённой миграцией CLI/TUI-поверхности
  (`./e2e` E2E-015: `/perm`, `/wizard`, `/redaction`), не относящейся к
  прокси; после слияния параллельных изменений нужен повторный полный
  прогон. Push не выполнялся (`D-07`); коммит не создавался из-за
  параллельных незакоммиченных изменений других агентов.

## Сессия 2026-12-20: BUG-0036 — обрыв `max-tokens` (ИСПРАВЛЕН, вариант A)

- Автор утвердил вариант A; `doc/ai/bugs/0036.max-tokens-continuation-aborts-run.md`
  переведён в ИСПРАВЛЕН (`D-103`).
- `internal/core/agent.go`: `max_tokens`-обрыв теперь восстанавливаемый:
  * видимый текст сохраняется в истории и продолжается в том же ходе без
    инструментов (служебный user-промпт, до 8 продолжений
    `maxTruncatedContinuations`, дельты/итог склеиваются в `Result.Text`
    и один `EventTurnEnd`); при исчерпании — явная ошибка с сохранением
    частичной истории/текста;
  * оборванный `tool_use` не исполняется; assistant-turn сохраняется с
    санитизированным `Input` (`{}` при невалидном JSON) и уникальными ID,
    модель получает `tool_result` `IsError: true` с просьбой переиздать
    вызов частями/полными аргументами, инструменты остаются доступны,
    ход продолжается; при исчерпании — явная ошибка с историей;
  * thinking-only/пустой обрыв — прежняя явная ошибка, пустой turn не
    сохраняется.
- Дефолт `max-tokens`: `8192 → 32768` (`internal/config/defaults.go`,
  `internal/core/defaults.go`, README пакетов обновлены; согласовано с
  мастером `DefaultWizardMaxTokens`).
- Регрессы: `internal/core/loop_test.go` — `TestRun_MaxTokensPartialTextContinuesInSameRun`,
  `TestRun_MaxTokensContinuationBudgetBounded`,
  `TestRun_MaxTokensTruncatedToolCallReturnsToolErrorAndContinues`,
  `TestRun_MaxTokensTruncatedToolCallBudgetBounded`,
  `TestRun_MaxTokensTruncatedThinkingOnlyReportsLimit` (PASS без
  изменений); `internal/config/config_test.go` — `Test_DefaultMaxTokens`;
  `internal/cmd/run_thinking_test.go` — бюджет thinking для нового
  дефолта.
- Документы: `SPEC-F` (`REQ-SEC-038`), `SPEC-T` (`REQ-TUI-013`),
  `TRACE-MAP.tsv`/`TRACE.tsv`, руководства RU/EN, `DECISIONS.md`
  (`D-103`), `STATE.md`; правки общих doc-файлов внесены поверх
  параллельных незакоммиченных работ (web-spec/proxy/tui-cost).
- Проверки: `go test ./internal/core ./internal/config ./internal/cmd
  ./internal/tui ./internal/llm -count=1` PASS (логи
  `build/bugs/0036/test.log`, `core-regress.log`); `blanklines-check`,
  `confdocs-check` PASS; код-коммит `1c4ad83`; полный `make check`
  блокирован незавершённой параллельной миграцией команд ADR-0022
  (commands-check), не этим фиксом; push не выполнялся (`D-07`).
## Сессия 2026-12-20: `cost:` после `model:` в `Working` и контракт строк футера (WE-0074)

- По указанию Автора: во время `Working` в первой строке полного футера
  после `model:...` показывать `cost:...` при достаточной ширине
  терминала; содержимое строк футера в режимах работы и ввода явно
  зафиксировать в SPEC.
- SPEC/решение: `REQ-TUI-029`, `D-104`, `SPEC-T` §2.1.6/5.7 (полный и
  компактный футер в работе/вводе, условие показа `cost:` в строке 1),
  `SPEC-Q` `AC-TUI-01`, `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (185 строк),
  `TUI-CHECKS.tsv` (`UI-040`), SKILL `we-tui-testing`, протокол
  `0001.tui-pi-parity.md`, руководство RU/EN, `PLAN-0070`.
- Код: `internal/tui/footer.go` — `fullFooterLines` добавляет
  `  cost:...` после `model:` только при `busy`, настроенном тарифе и
  если видимая ширина строки 1 с полем не больше `cols`; helper
  `footerSegmentsWidth`; компактный футер без изменений.
- Тесты: `TestBusyFooterShowsCostAfterModelOnlyWhenItFits` (порядок,
  точная минимальная ширина, пропуск на 1 колонку уже без переноса,
  режим ввода, отсутствие тарифа, компактный футер), tmux `UI-040`
  (mock SSE с тарифом, `Working`, `cost:` после `model:` в первой строке
  футера, отсутствие дубля в статусной строке, ширина ≤80).
- Проверки: `go test ./internal/tui -count=1` PASS; `make build`;
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` —
  39/39 PASS; `make trace-check`, `make glossary-check`,
  `docs-i18n-check`, `make blanklines-check` PASS; полный `make check`
  (с `AI_RND=/home/user/work/ai-rnd`) — PASS. Пуш не выполнялся (`D-07`).

## Сессия 2026-12-20: встроенный веб-поиск — реализация Go-кода и тестов (D-102, ADR-0025)

- Реализованы встроенные `web_search`/`web_fetch` в `internal/tools/web.go`:
  DuckDuckGo HTML и SearXNG, SSRF-защита (DNS/redirect/private),
  только http/https и текстовый контент, таймаут/лимиты, `WE_WEB_SEARXNG_URL`,
  `WE_WEB_ALLOW_PRIVATE`, `WE_WEB_TIMEOUT_MS`, `WE_OFFLINE`, контекст
  прокси-транспорта; `NewBuiltins` регистрирует их, `NewDefaultBuiltins`
  исключает из набора по умолчанию.
- Реализованы `/web on|off` и статус в TUI (реестр/автодополнение/help),
  сессионная запись `web-tools-state` (`custom` в JSONL, обратная
  совместимость, fork/import/export), восстановление состояния в TUI/CLI,
  `--tools +web_search,+web_fetch`, прокси-транспорт из `http-proxy`.
- Тесты: `internal/tools/web_test.go`, `internal/session/store_test.go`,
  `internal/cmd/tools_filter_test.go`, `internal/cmd/web_test.go`,
  `internal/tui/command_registry_test.go`, `internal/tui/web_test.go`;
  golden help обновлён; `go test ./internal/tools ./internal/session
  ./internal/core ./internal/cmd ./internal/tui -count=1` PASS;
  `blanklines-check`/`arch-check`/`code-docrefs`/`vet` PASS.
- `go test ./...` падает только на E2E-015 (незавершённая параллельная
  задача TUI-команд/скрипта tmux, не относится к веб-поиску); код и
  документация веб-поиска не коммитились (рабочее дерево содержит
  незавершённые правки других задач). Push не выполнялся (`D-07`).

## Сессия 2026-12-20: BUG-0037 — Up/Down по визуальным строкам мягкого переноса (ИСПРАВЛЕН)

- Симптом (Автор 2026-12-20): в поле ввода `we` при мягком переносе строки
  стрелки `Up/Down` не работают (при явном `\n` работают); паритет с pi
  отсутствует. Доказательство в tmux: `build/bugs/0037/repro-before.log`
  (`we`: `Up/Up/Down/Down` оставляют курсор `(20,20)`), `pi-reference.log`
  (pi 1.10.0: `(21,20) → (21,19) → (0,19) → (0,20) → (21,20)`).
- Первопричина: `moveUp`/`moveDown` (`internal/tui/editor.go`) считали
  границы по `\n` (`lineStart`/`lineEnd`), визуальных строк мягкого
  переноса и «липкой» колонки не было (`SPEC-T` §2.1.4 / `REQ-TUI-012`
  заявляли pi-семантику).
- Исправление: `internal/tui/layout.go` — карта визуальных строк
  (`editorVisualRow`, `editorVisualRows`, `editorRowMaxVisualCol`,
  `editorRuneIndexAtVisualCol`, `editorCursorLayout`), `wrapEditorInput`
  через неё; `internal/tui/editor.go` — `moveUp`/`moveDown` по визуальным
  строкам с таблицей «липкой» колонки pi (`moveToVisualRow`), история
  (`historyPrevious`/`historyNext`) только на первой/последней визуальной
  строке, `Up` при колонке >0 → начало логической строки, `Down` на
  последней → конец логической строки, сброс колонки при невертикальных
  действиях/вводе; `internal/tui/tui.go` — поля `preferredVisualCol`/
  `preferredVisualSet`.
- Регресс: `internal/tui/editor_visual_move_test.go`
  (`TestSoftWrapUpDownMovesVisualRows`, `TestSoftWrapStickyVisualColumn`,
  `TestSoftWrapUpDownHistory`, `TestSoftWrapDownMovesToLineEnd`); tmux
  `UI-041` (паритет с pi 1.10.0) — PASS; артефакты `build/bugs/0037/`.
- Остаток: перенос редактора `we` по рунам, не word-aware (как pi) —
  отдельной задачей; полный `make tui-tmux-check`/`make check` на момент
  закрытия содержат несвязанные in-progress падения других задач.
- `doc/ai/bugs/0117.tui-editor-softwrap-arrows.md` (P1, ИСПРАВЛЕН).

## Сессия 2026-12-20: BUG-0038 — Ctrl+J не даёт видимой новой строки (ИСПРАВЛЕН)

- Симптом (Автор 2026-12-20): `Ctrl+J` в `we` — курсор возвращается в
  начало строки, перевода строки не видно, область ввода не растёт по
  вертикали. Доказательство: `build/bugs/0038/repro-before.log` (`hello` +
  `Ctrl+J` → одна строка `hello`, курсор `(0,20)`, линейки `[19,21]` 0-based);
  pi 1.10.0 (`build/bugs/0037/pi-reference.log`): пустая вторая визуальная
  строка, курсор `(0,20)`, линейки `[18,21]`.
- Первопричина: `wrapEditorInput` (`internal/tui/layout.go`) не добавлял
  завершающую пустую визуальную строку для `\n` в конце буфера, а
  `cursorRow` для позиции после `\n` прижимался к последней строке
  (`len(lines)-1`), колонка 0 — курсор на начале первой строки.
- Исправление: `editorVisualRows`/`editorCursorLayout` (завершающий `\n`
  сохраняет пустую визуальную строку; курсор после `\n` на ней; курсор на
  границе мягкого переноса — на следующей визуальной строке, как pi);
  `wrapEditorInput` строит строки/курсор из этой карты.
- Регресс: `TestCtrlJInsertsVisibleNewlineRow`,
  `TestWrapEditorInputCursorPositions`; tmux `UI-042` (паритет с pi 1.10.0)
  — PASS; tmux `UI-028` обновлён (файл внешнего редактора с `\n` в конце →
  2 визуальные строки, линейки `[18,21]`, пустая строка, курсор `(0,20)`).
- Артефакты: `build/bugs/0038/`, `build/tui-tmux/UI-042.*`.
- `doc/ai/bugs/0118.tui-editor-ctrl-j-newline.md` (P1, ИСПРАВЛЕН).

## Сессия 2026-12-20: ADR-0022 этапы 4.2–4.6 — синхронизация SPEC/QA/плана/ADR (4.7 в работе)

- По задаче оркестратора обновлены только разрешённые документы/записи
  ADR-0022 (locked-файлы `doc/manual/manual.*`, `internal/**`,
  `scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`/`0001`, `e2e/**`
  не затрагивались; параллельные правки proxy/web-search/cost/lock/
  softwrap сохранены).
- SPEC: `SPEC.md` согласован с единым деревом `config` (ветки `config`/
  `models`/`keys`/`mcp`/`permissions`/`trust`/`auth`, путь
  `<ветка>:<путь>`), CLI `we config` и TUI `/config` с полным `TAB`/
  `Shift+Tab`/`Enter`/`Esc`; удалены/переформулированы старые команды и
  алиасы (`/theme`, `/lang`, `/wizard`, `/energy`, `/hotkeys`, `/perm`,
  `/mode`, `/full-access`, `/redaction`, `/trust`, `/mcp`, `/login`,
  `/logout`, `/setup`, `/settings`, `we models/perm/trust/auth/mcp/
  redaction`, `config wizard/setup/theme/provider/model`), `Ctrl+S`/
  `app.model.save`, `keys:app.model.save`; сохранены требования proxy
  (`REQ-CFG-020`), web-search (`REQ-TOOL-004`), cost (`REQ-TUI-029`) и
  lock (`REQ-CFG-018`). `SPEC-T` (§1.2/2/3.2/4.2/5.3a–5.7/6/7),
  `SPEC-Q` (`AC-CFG-03/05/06/08/10`, `AC-TUI-02`, `AC-CLI-03`,
  `AC-SEC-02/04`), `SPEC-H` синхронизированы; активные алиасы пусты,
  явные алиасы через `pkg/menu` документированы.
- TRACE: `TRACE-MAP.tsv` актуализирован (REQ-CFG-005/007/009/011/013/014/
  016/017/020, REQ-CLI-003, REQ-E-020, REQ-LLM-011, REQ-SEC-043/046/048,
  REQ-TUI-001/002/004/005/015/016/025/026/028, REQ-UX-001, AC-ZERO-001,
  REQ-TEST-005; `REQ-TUI-028` переведён в PASS с фиксацией PTY/tmux
  остатка этапа 4.7); `TRACE.tsv` перегенерирован `make trace`:
  190 строк (PASS=183, PROC=7); `trace-check` PASS.
- QA: `doc/ai/qa/0017.config-surface.md` и `CONFIG-SURFACE.tsv` отражают
  реализованные target-пути/операции веток (уточнены `mcp`/`auth`,
  `app.model.save` помечен удалённым и сохранён исторической строкой).
  `PARITY.tsv` обновлены строки CLI/config/auth/trust/permissions/
  redaction/MCP/keybindings (P-001/007/010/016/018/019/021/027/032).
- Записи: `DECISIONS.md` (`D-99` — добавление о 4.3–4.6), `plans/README.md`
  (0067: 4.2–4.6 выполнены, 4.7 в работе), `PLAN-0067` (результаты 4.3–4.6,
  состояние/остатки 4.7), `ADR-0022` (исполнение 4.2–4.6, 4.7 в работе),
  `adr/README.md`, `STATE.md`.
- Проверки: `go test ./pkg/menu ./internal/config ./internal/tui
  ./internal/cmd -count=1` PASS; `make glossary-check`, `make
  docs-i18n-check`, `make man-check`, `make trace`, `make trace-check`,
  `make confdocs-check`, `make blanklines-check` PASS. По журналу задачи
  CLI/TUI PTY PASS; `tui-tmux-check`/golden/руководства/man/
  `commands-check` и полный `make check` — финализируются в этапе 4.7
  другими исполнителями. Push не выполнялся (`D-07`), коммит не
  создавался.

### Финализация ADR-0022 (этап 4.7, 2026-12-20)

- `scripts/tui-tmux-test.py` и `doc/ai/qa/TUI-CHECKS.tsv` обновлены под
  дерево `/config`, новый протокол `TAB`/`Shift+Tab` и `/model`; добавлены
  UI-043/044; `tui-tmux-check` 43/43 PASS (`--no-compare-pi` и `--compare-pi`),
  `cli-pty-check` и `tui-pty-check` PASS.
- Руководства RU+EN и man RU+EN синхронизированы с единым деревом; старые
  команды/алиасы удалены из пользовательской поверхности; `/web on|off`
  сохранён; `commands-check` PASS с negative-check удалённых команд.
- `go test ./...` (включая `e2e` 17/17) PASS; полный `make check` PASS
  (glossary, docs-i18n, man, trace, confdocs, commands, arch, code-docrefs,
  blanklines, sast, secdev, safe-go-scan, go test, idea, PTY, tmux 43/43).
- Отчёт/остатки: PLAN-0067 §9, `doc/ai/qa/0020.config-tree.md`; активные
  алиасы пусты, движок готов к явным алиасам; push не выполнялся (`D-07`).

- Консистентность документации/поверхности: реализован TUI `/config config redaction status|preview` (совпадает с CLI и документацией), тест `TestConfigRedactionStatusAndPreview`; обновлены `QA-0020`/`0001` и `SPEC-T`; полный аудит README/FAQ/man/руководств/встроенного `--help` на старые команды и алиасы — чисто.

## Сессия 2026-12-20: закрытие остатка техдолга WE-0072 (HTTP/SOCKS5 прокси)

- По указанию Автора «агенты завершили часть работы, можешь закрыть
  техдолг» закрыт остаток WE-0072 в `TD-003`/`TD-004`
  (`doc/ai/debt/TECH-DEBT.md`).
- Добавлены тесты: `TestTUIExecutorAndCompactionSummarizerUseResolvedProxy`
  (`internal/cmd/proxy_test.go`) — TUI line-mode executor и
  compaction-суммаризатор из `tuiApp.Run` реально ходят через mock HTTP
  proxy с Basic-авторизацией и без утечки пароля;
  `TestNewClientOfflineBlocksBeforeSOCKS5Proxy`
  (`internal/llm/proxy_test.go`) — `WE_OFFLINE` блокирует не-loopback цель
  до SOCKS5-прокси; `TestHTTPProxyPercentEncodedCredentialsTransport`
  (`pkg/proxy/proxy_test.go`) — percent-encoded логин/пароль HTTP-прокси
  корректно декодируются и передаются в `Proxy-Authorization`.
- Описания остатка WE-0072 убраны из `TD-003`/`TD-004`, журнал техдолга
  дополнен; `debt-check` PASS (`active=3`, `findings=0`). Протокол
  `doc/ai/qa/0019.http-socks5-proxy.md` обновлён.
- Проверки: `go test ./pkg/proxy ./internal/config ./internal/llm
  ./internal/cmd ./internal/tui ./internal/calibrate` PASS,
  `go test -race ./pkg/proxy ./internal/config ./internal/llm` PASS,
  `make check` PASS (tmux 43/43, e2e 17/17). Push не выполнялся (`D-07`).

## Сессия 2026-12-20: BUG-0039 — live-обновление `cost:` в футере при `Working`

- Причина: `s.usage` обновлялся только после завершения всего `core.Run`
  (`applyExecResult`), а `core` не эмитил промежуточный usage; в `Working`
  футер показывал стоимость предыдущего запроса/0.
- Исправление: `core.EventUsage` (накопленный usage текущего Run после
  каждого вызова провайдера); TUI хранит `liveUsage`, обрабатывает событие,
  `displayUsage()`/`estimateLiveCost()` обновляют `cost:` в реальном
  времени (оценка по текущей итерации до точного usage), после завершения
  Run live-usage очищается без двойного счёта.
- Тесты: `TestAgentEmitsUsageEventPerProviderCall`,
  `TestBusyCostUpdatesFromUsageEventsAndStreamEstimate`,
  `TestBusyFooterShowsCostAfterModelOnlyWhenItFits`; документ
  `doc/ai/bugs/0039.tui-cost-live-update.md`, SPEC `REQ-TUI-029`/`SPEC-T`
  уточнены. `go test ./internal/core ./internal/tui -count=1` PASS.

## Сессия 2026-12-21: переделка методики/протокола коридора 0.0.1 и автопрогон (WE-0063)

- По указанию Автора переписаны без устаревших команд план
  `doc/ai/plans/0060.plan-corridor-testing-0.0.1.md` и протокол
  `doc/ai/qa/0016.corridor-0.0.1.md` под единое дерево ADR-0022;
  прежние редакции заменены (история — git).
- Добавлен автоматический прогон `scripts/corridor-test.py` (Python 3,
  stdlib + tmux 80x24): чистое состояние агента, 3 облачные + 4 локальные
  модели (TUI-мастер `/config models add` и CLI `config models add`),
  селекторы и `/model`, темы, права, калибровка энергии, живой smoke,
  финальные проверки и скан утечек секретов; ключи передаются только
  через stdin `config auth set --api-key-stdin`.
- Выполнен чистый автопрогон `build/corridor/2026-12-21-auto`:
  `CORRIDOR: PASS (26.1s)` на чистой сборке `we 0.0.1+0129bd5`; 7 моделей
  в 6 провайдерах, `default-model`/`last-model` =
  `opencode-go/deepseek-v4.1-flash`, 6 project-правил `**`, светлая/тёмная
  темы, 4 локальные модели откалиброваны (`energy-j-per-token` > 0,
  `secret_leaks: []`).
- Живой smoke: OpenCode Go Flash/Pro и 4 локальные модели — `OK`;
  `deepseek/deepseek-flash` — внешний HTTP 402 `Insufficient Balance`
  (аккаунт DeepSeek API, не дефект `we`; модель настроена и валидна).
- Обновлены `TODO.md` (WE-0063 закрыт), `doc/ai/plans/README.md`,
  `doc/ai/STATE.md`; старые `~/.we` убран из рабочего пути, новый
  `~/.we` содержит итоговую конфигурацию 7 моделей. Push/тег/merge не
  выполнялись (`D-07`).

## Сессия 2026-12-21: BUG-0040 — курсор вне поля ввода при pending-зоне над редактором

- Симптом (Автор 2026-12-21): во время `Working` после `/web on` и
  отправки дополнительного текста в очередь (`queued steering: ...`)
  аппаратный курсор оказывался вне поля ввода — на строке pending-зоны
  `Alt+Up return queue · Esc abort`.
- Воспроизведено в tmux 80x24 (`build/bugs/0040/repro-before.log`):
  линейки 0-based 19/21, редактор — строка 20, `Steering:` — 17,
  `Alt+Up` — 18, курсор `(0,18)`.
- Первопричина: `internal/tui/tui.go` `renderRawAt` считал
  `cursorRowAbs := visible + 2 + ...` без `pendingHeight` и
  `widgetAboveHeight` (pending-зона и `widgetAbove` добавляются в кадр
  над верхней линейкой; формула появилась в `5fe1bf8` до этих строк).
- Исправление: `editorTop := visible + pendingHeight + widgetAboveHeight
  + 2`, от него считаются `cursorRowAbs` и `s.editorTop`.
- Регресс: `TestCursorRowWithPendingZoneAndWidgetAbove`
  (`internal/tui/components_test.go`) — падал ДО (`editorRow = 17,
  want 21`), проходит ПОСЛЕ; tmux-репро ПОСЛЕ — курсор `(0,20)`
  (`build/bugs/0040/repro-after.log`).
- Документ: `doc/ai/bugs/0040.tui-cursor-outside-editor-pending-zone.md`
  (P1, ИСПРАВЛЕН). `go test ./internal/tui -count=1`, `go test ./...`,
  `make blanklines-check`, `make check` PASS (tmux 44/44, e2e 17/17).
- Наблюдение вне объёма: `/web on` во время `Working` не меняет
  `web tools` для уже запущенного `Run` (включая steering-ход) —
  `execCtx` фиксирует флаг в `startExec`; вынесено в документ 0040 §9
  без изменения поведения.
- Уточнение Автора (2026-12-21): курсор не там после вывода сообщения
  с `Alt+Up` — совпадает с первопричиной (сдвиг ровно на высоту
  pending-зоны); дополнительно проверены `Alt+Up` dequeue и `Esc`
  abort+dequeue (`build/bugs/0040/probe-altup-after.log`) — курсор в
  редакторе во всех состояниях.
## Сессия 2026-12-21: текстовые tool-call конверты и запрет «тихой остановки» (WE-0076)

- По указанию Автора: «нужна доработка ядра. "Тихая остановка" - плохой
  путь» (разбор сессий `20261220-183929-13f435cf2d3d` и
  `20261220-184831-f3d6e4dfa28a`: модель вернула
  `<tool_calls><tool_invoke ...>` текстом, ядро приняло это за финальный
  ответ и завершило ход; вторая сессия была жива и выполняла субагента).
- SPEC/решение: `REQ-LLM-016`, `D-106`, `SPEC-T` §5.7, `SPEC-F`
  (`REQ-SEC-038`), `TRACE-MAP.tsv`/`TRACE.tsv` (191 строка), `PLAN-0074`,
  `BUG-0041`, `TUI-CHECKS.tsv` (`UI-046`), SKILL `we-tui-testing`,
  `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`), руководства RU/EN.
- Код: `internal/core/text_tool_calls.go` — узкий парсер
  `<tool_calls>`/`<tool_invoke name="...">`/`<parameter name="...">`
  (XML-сущности, лимиты 1 MiB/64/128, типы по JSON Schema, `tool_use` с
  id `call_text_<n>_<i>`); `internal/core/agent.go` — восстановление до
  `EventTurnEnd`/исполнения, malformed → явная ошибка
  `error: core: model returned textual tool-call markup ...; not executed:
  ...` без исполнения; `internal/tui/tui.go` — `EventTurnEnd` использует
  `Delta` (пустой очищает стримленный конверт и не коммитит его).
- Тесты: `TestParseTextualToolCallEnvelope`,
  `TestParseTextualToolCallEnvelopeBoundaries`,
  `TestCoerceTextualParameter`, `TestRunRecoversTextualToolCalls`,
  `TestRunMalformedTextualToolCallIsExplicitError`,
  `TestTurnEndEmptyDeltaDiscardsStreamedToolCallMarkup`, tmux `UI-046`
  (mock SSE с конвертом, затем финальный ответ; `write` исполнен, сырые
  теги не попали в транскрипт).
- Проверки: `go test ./internal/core ./internal/tui -count=1` PASS;
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` —
  45/45 PASS; `AI_RND=/home/user/work/ai-rnd make check` PASS;
  `make trace-check` PASS. Пуш не выполнялся (`D-07`).

## Сессия 2026-12-21: локальный провайдер `opencode` через SOCKS5 (проверка моделей)

- По запросу Автора настроен локальный доступ (`~/.we`, вне репозитория) к
  бесплатным моделям opencode через локальный SOCKS5-прокси
  (`127.0.0.1:1080`); логин/пароль хранятся только в локальных
  `models.yaml` (секретный лист `proxy`) и в лог не попадают.
- Создан провайдер `opencode` (без суффикса `-go`): `api=openai-completions`,
  `base-url` non-go шлюза (`opencode.ai/inference/openai/v1`),
  `proxy=socks5://...@127.0.0.1:1080`, `headers.x-opencode-session`
  (статический routing-заголовок, см. ниже); добавлены 4 модели из настроек
  pi: `big-pickle`, `beam-contributor`, `iceman-contributor-free`,
  `subq-savant-1.4-free` (у трёх последних model-level `base-url` —
  go-шлюз `opencode.ai/inference/go/openai/v1`, т.к. non-go отвечает
  `Model is unavailable`); `context-window`/`max-tokens`/`thinking`/`tools`
  по каталогу pi `models-store.json`.
- Credential `opencode` добавлен в `~/.we/auth.yaml` (0600) через
  `we config auth set --provider opencode --api-key-stdin` (ключ взят из
  `~/.pi/agent/auth.json`, не печатался; совпадает с ключом `opencode-go`).
- `we config validate` PASS; `we doctor`: `opencode` credential=true, 4 модели.
- Живые проверки через `we run --provider opencode --model <id>` (через прокси):
  - `subq-savant-1.4-free` — PASS (`pong`, rc=0; каталог pi метит его
    `openai-responses`, но через `openai-completions` шлюз отвечает);
  - `big-pickle` — HTTP 429 `FreeUsageLimitError`, `retry-after: 3854` с
    (бесплатный лимит исчерпан, сброс ~01:48 MSK);
  - `beam-contributor`, `iceman-contributor-free` — HTTP 400
    `invalid_request_error`: в воркспейсе выключено
    «Allow paid endpoints that train on request data»
    (`opencode.ai/console/<wrk>/settings/privacy#training`) — нужно решение
    Автора; без сессионного заголовка шлюз отвечает `MissingSessionID`.
- Замечание: OpenAI-адаптер `we` не генерирует `x-opencode-session`
  (это делает только Anthropic-адаптер), поэтому сессионный заголовок
  задан статически в конфигурации провайдера; динамическая генерация —
  возможный отдельный пункт (SPEC-D §6), в этой сессии код не менялся.
- Код/SPEC/документы репозитория не изменялись; локальные конфиги вне git.

## Сессия 2026-12-20: наблюдаемость субагентов — учёт расхода (BUG-0037) и одно событие tool_end (BUG-0038)

- По сообщению Автора (анализ: что TUI знает о субагентах; сравнение с
  opencode v2.6.6) разобрано текущее состояние: в `internal/tui` нет
  упоминаний субагентов; в TUI видна одна строка `[tool] agent (running)
  <JSON>` и итог `[tool] agent (ok) <dur>` + 8 строк ответа; события
  субагента уходят только в debug-лог (`internal/cmd/subagent.go`), usage
  субагента терялся (в `Result.Usage` родителя не входил), лимиты
  `session-max-*` делегированием обходились; в opencode v2.6.6 —
  фоновые child-сессии, футер `N sub`, пикер субагентов (`down`),
  переход к child-сессиям (`right`/`left`) и родителю (`up`), `interrupt`.
- Автор подтвердил направления (IDEA `I-21`): только наблюдение (без ввода
  в субагента), live-наблюдение + сводка в сессии (child-сессии — позже
  через ADR), клавиши `alt+←/→`/`alt+1..9`/`Esc` + пикер + мышь (полоса
  вкладок/бейдж в футере), расход субагентов считать в лимитах сессии.
- BUG-0038 (`doc/ai/bugs/0038.duplicate-agent-tool-result-event.md`, P2,
  ИСПРАВЛЕН): `executeTool` (`internal/core/loop.go`) эмитил собственный
  `tool_end` без `DurationMs` в ветке `agent`, а `executeToolBatch` — ещё
  один; в `--mode json`/rpc `tool_result` для субагента писался дважды.
  Регресс `TestRun_SubagentToolSingleToolEnd` (до фикса `1 start / 2 end`,
  после `1/1`, `DurationMs>0`).
- BUG-0037 (`doc/ai/bugs/0037.subagent-usage-not-accounted.md`, P1,
  ИСПРАВЛЕН): расход субагента (токены/байты/длительность/стоимость) не
  входил в `Result.Usage`, `Agent.Usage()` и лимиты сессии. Введены
  аддитивные `SubagentRequest.ReportUsage` и `Options.SubagentUsage`,
  аккумулятор в `Agent` (`addSubagentUsage`/`takeSubagentUsage`), свёртка
  `mergeUsage` и `checkSessionLimits` после `executeToolBatch`,
  `req.ReportUsage(res.Usage)` в `makeSubagentRunner` (включая частичный
  usage при ошибке/таймауте). Спецификация: `REQ-AGENT-004`, `AC-AGENT-02`,
  `TRACE-MAP`/`TRACE.tsv` (`make trace`, 185 строк).
- Регрессы: `internal/core` — `TestRun_SubagentUsageFoldedIntoSession`,
  `TestRun_SubagentUsageEnforcesSessionLimits`,
  `TestRun_SubagentToolSingleToolEnd`; `internal/cmd` —
  `TestSubagentRunnerReportsUsage`. Артефакты: `build/bugs/0037/*`,
  `build/bugs/0038/*`.
- Работа велась в отдельном worktree (`fix/0037-subagent-usage`) от
  `develop` @ `6292e02`: в общем дереве параллельно шли чужие
  незакоммиченные изменения. `make check` PASS (включая tmux 38/38,
  `blanklines-check` 392 файла, `idea-check`).
- Побочное наблюдение: `scripts/tui-pty-test.py` чувствителен к длине
  имени ветки — длинная ветка (`fix/0037-0038-…`, 44 символа) переносила
  футер в 80x24 и сдвигала `/help` так, что «Commands:» не попадал в
  поток; с короткой веткой PASS. Кандидат на отдельный дефект/заметку.

## Сессия 2026-12-21: наблюдение за субагентами в TUI (WE-0075, PLAN-0072)

- Завершена после прерывания сессии `20261220-184831`: этапы 1–2 были
  закоммичены ранее (`0634d49` — `internal/core`/`internal/cmd` события
  `SubagentStart/End`, `AgentID/AgentRole/SubagentInfo`,
  `SubagentRequest.ID/Emit`, `Options.SubagentEvents`), доделаны этапы
  3–10.
- `internal/tui/subagent.go` + `tui.go`/`footer.go`/`editor.go`:
  состояние субагентов (bounded-транскрипт ≤2000 строк, live
  thinking/tools/text/статус, usage/cost, rate), бейдж `sub:` в футере
  main (busy `running/total`, input `total`, fit-or-drop, цвета, сброс
  хода/по завершении хода), полоса вкладок `1 main | N <id> <роль> <глиф>`
  (глифы `● ✓ ✗ ○`, `+N`/`…`, hit-зоны), пикер `subagents>` (live,
  сохранение выбора по id, `no subagents`, `Enter` → наблюдение, `Esc` →
  закрытие), read-only вкладка (редактор скрыт, ввод игнорируется,
  прокрутка/`Ctrl+O`, `Esc` → main), полный/компактный футер наблюдения,
  клавиши `app.subagent.*` (`alt+a`, `alt+]`/`alt+[`, `alt+1..9`) и мышь
  (бейдж/вкладки).
- `internal/cmd/tui.go` подключает `SubagentEvents` к TUI-потоку;
  `run.go`/`run_rpc.go`/`run_json.go` — JSONL
  `subagent_start`/`subagent_end` и `agent_id`/`agent_role`.
- Тесты: `internal/tui/subagent_test.go`
  (`TestFooterSubagentBadgeBusyInputAndFit`,
  `TestSubagentResetOnNewTurn`,
  `TestSubagentTabBarAndObservationFooter`,
  `TestSubagentTranscriptViewReadOnlyAndMouse`,
  `TestSubagentPickerLiveAndEmpty`, `TestSubagentKeybindingDefaults`),
  `internal/cmd/subagent_json_test.go`
  (`TestJSONSubagentEventsAndIdentity`); tmux `UI-047` (mock LLM с
  2 субагентами: бейдж → пикер → read-only вкладка → `Esc` → main →
  очистка; `UI-041`/`UI-046` уже заняты).
- Документация: `SPEC-D` §7 (JSONL), `TRACE-MAP.tsv`/`TRACE.tsv`
  (`REQ-AGENT-005`, `REQ-TUI-030..032` → PASS), руководства RU/EN, man
  RU/EN, `.agents/skills/we-tui-testing/SKILL.md`, протокол
  `doc/ai/qa/0022.subagent-observation.md`, `0001.tui-pi-parity.md`,
  PLAN-0072/README, ADR-0026/README, `STATE.md`.
- Проверки: `go test ./...` PASS, `make trace`/`make trace-check` PASS,
  `make tui-tmux-check` 45/45 PASS (`--no-compare-pi`: 42 PASS + 3
  pi-SKIP), `AI_RND=/home/user/work/ai-rnd make check` PASS. Push не
  выполнялся (`D-07`).

## Сессия 2026-12-21: флейки tmux-харнесса UI-004/UI-041 (BUG-0042/0043, ИСПРАВЛЕНЫ)

- По указанию Автора («возьми флейк») разобран флейк E2E-015/UI-004,
  найденный при проверке develop@da60370 в чистом worktree: `make check`
  упал с `UI-004: /t initial selection missing ... → model ... (1/24)`,
  повторный одиночный прогон E2E-015 прошёл.
- Первопричина (тест, не продукт): `scripts/tui-tmux-test.py` (`ui004`),
  слабое условие `wait_until` после `tmux.send("/t")` — `any("thinking") and
  any("tree") and any("(1/")` истинно уже на промежуточном кадре после
  первого `/` (меню всех 24 команд, `→ model`, `(1/24)`); аналогично
  слабые `any("help")` для `/he` и `any("(1/")` во втором `/t`. Условия
  привязаны к конечному состоянию: строка редактора `/t` (`/he`) и
  выбранный пункт `→ thinking` (`→ help`).
- При проверке фикса (`E2E-015 -count=3`) выявлен однотипный флейк
  UI-041 (`ui041`): `wait_until` после ввода 100 `A` проверял только
  `cursor_row == 20 and cursor_col > 0` (истинно и до мягкого переноса).
  Условие усилено: две строки редактора с `A` и суммарно 100 `A`.
- Документы: `doc/ai/bugs/0042.ui004-tmux-wait-race.md`,
  `doc/ai/bugs/0043.ui041-tmux-wrap-race.md` (P2, ИСПРАВЛЕНЫ).
- Проверка: на `da60370` с исправленным `scripts/tui-tmux-test.py` —
  `go test ./e2e -run 'TestE2EMatrix/E2E-015' -count=3` PASS (3/3, `95 с);
  ДО фикса: 1-й прогон `make check` — FAIL UI-004, затем FAIL UI-041 при
  `-count=3`. Примечание: `develop@cf5f39f` в момент проверки не
  компилировался (незакоммиченные поля `kittyKeys`/`terminalPalette`/
  `renderedVisible` из параллельной работы); проверка выполнена на
  `da60370` с наложенным диффом теста.
- Коммит: `fix(tui): stabilize UI-004 and UI-041 tmux checks` (`develop`);
  push не выполнялся (`D-07`).

## Сессия 2026-12-21: PLAN-0072 — усиление качества наблюдения за субагентами

- Продолжение `PLAN-0072` после слияния: ядро/ TUI доведены до
  высокого технического уровня без расширения MVP-контрактов.
- Ядро (`0ae9631`): параллельные вызовы `agent` работают и при не-nil
  `Approver` — последовательный preflight (декодирование, `BeforeToolCall`,
  `tool_start`, авторизация/подтверждение, выдача `id` в порядке вызовов),
  затем разрешённые субагенты запускаются параллельно с учётом
  `limits.parallel-subagents`; выделены `beginToolCall`/
  `executeAuthorizedTool`; тест `TestRun_ParallelSubagentsWithApprover`
  (full-access без подтверждений, chat с последовательными подтверждениями,
  детерминированные id `s1`/`s2`).
- TUI: `48fce0e` — bounded live-потоки субагента (≤256 KiB, сброс в
  bounded-транскрипт ≤2000 строк), сохранение обязательных
  `sub:/model:/status:` при усечении строки футера наблюдения;
  `7e0dbe3` — рабочий поиск по транскрипту (включая read-only вкладку
  субагента), `Esc` в поиске не выходит из вкладки, bracketed paste
  игнорируется в наблюдении; `f0d5565` — стабильный естественный порядок
  вкладок/пикера (`s1`, `s1.1`, `s2`, `s10`) независимо от прихода
  параллельных событий; `7d162b5`/`1c1b152` — тесты
  `TestSubagentParallelInterleavedEvents`,
  `TestSubagentStreamingBuffersStayBounded`,
  `TestSubagentObservationSearchAndPasteReadOnly`,
  `TestSubagentOrderStableAcrossParallelArrival`,
  `TestSubagentTabBarKeepsMainCursorInEditor`,
  `TestFooterSubagentBadgeInputValueColorWhenAllDone`,
  `TestSubagentObservationFooterMandatoryFieldsAndOptionalFit`,
  `TestSubagentNestedIDsStatusesAndFormats`,
  `TestSubagentTabBarCollapseKeepsActiveAndNeighbors`.
- tmux `UI-047` обновлён (`f2f9063`): два параллельных субагента —
  `sub:2/2` и обе вкладки `●`, затем `sub:1/2` после завершения первого,
  пикер, read-only вкладка s2, `Esc` → main, очистка.
- Документация (`7076f9e`): PLAN-0072 §6, ADR-0026 §6, протокол
  `doc/ai/qa/0022.subagent-observation.md`, `TUI-CHECKS.tsv`,
  `0001.tui-pi-parity.md`, `SPEC-T` (единый пробел в компактном футере),
  `TRACE-MAP.tsv`/`TRACE.tsv`, руководства и man RU/EN.
- Проверки: `go test ./internal/core ./internal/tui -count=1`,
  `make trace-check` PASS; `UI-047` PASS с параллельным сценарием
  (`sub:2/2` → `sub:1/2`); push не выполнялся (`D-07`).

## Сессия 2026-12-21: PLAN-0073 — полное закрытие пробелов SPEC 0.0.1 (S0–S6)

- Выполнен догонный план `doc/ai/plans/0073.plan-catchup-spec-gaps.md`
  в `develop` (чужая ветка `feat/0073-catchup-spec-gaps` перенесена и
  удалена по указанию Автора; работа велась в `develop`).
- S0/S1: трассировка 38 AC (`spectrace` `-[0-9]{2,3}`), `EVIDENCE.tsv`,
  `PARITY.tsv`/`SPEC-I`/PLAN-0067; `D-107` (JSONL в 0.0.1).
- S2/S4/S5 через субагентов + головной агент: `defaultTools` и полная
  схема конфигурации; capability-хост/события/флаги/`provides`/UI
  Go/Python/команды расширений; man-страницы подкоманд RU+EN; `D-108`
  (расширенные RPC — после 0.0.1).
- S3: токены тем/OSC-палитра/auto/dim, markdown-таблицы/подсветка/OSC,
  selection/copy-on-select/scrollbar drag, `/resume` и `/tree`,
  regular-рендер, suspend/сигналы/Kitty, overlays/renderers/ui.editor,
  UI-048..055.
- S6: `doc/ai/audit/0075.final-spec-compliance-audit.md` (0 пропущенных
  AC/0 незакрытых MUST), протокол `doc/ai/qa/0023.catchup-spec-gaps-s6.md`,
  обновлены `STATE`/`TODO`/`plans/README`, README пакетов, локальный тег
  `v0.0.1`; `make check` PASS (tmux 46/46), `make test-race`,
  `make e2e-matrix-check` 17/17, `make ext-pilot-check` 12/12,
  `make windows-check`, `make docs`, `make readme-check`, `make debt-check`
  PASS. Push/MR не выполнялись (`D-07`, `D-10`).

## Сессия 2026-12-21: SPEC — `/ls`, `/pwd` и `@`-поиск pi/opencode (D-109, PLAN-0073 S7)

- По указанию Автора добавлено требование `REQ-TUI-033` (`MUST`):
  встроенные TUI slash-команды `/pwd` (абсолютный путь cwd) и
  `/ls [ls-аргументы...]` — принимает те же аргументы, что и `ls`
  (`-l`, `-h`, `-a`, `-1`, `-R`, `--` и др.): argv без shell в системную
  `ls` из `PATH` с cwd сессии, `~/` в путях раскрывается, встроенный
  fallback при отсутствии `ls`; `-h`/`--help` у `/ls` передаются `ls`
  (справка `we` — `/help /ls`); вывод — служебный блок транскрипта
  (≤200 строк + `... +N more`, ошибка `error: ls: ...`), read-only, без
  LLM/approval.
- Уточнён `REQ-TUI-024` (`MUST`): `@` при вводе — рекурсивный
  fuzzy-поиск по дереву рабочей папки сессии (при префиксе с путём —
  указанный каталог, `~/`, абсолютный), скрытые включаются, `.git`
  исключён, `.gitignore` соблюдается, ранжирование как в pi (≤20
  кандидатов, имя + описание-путь), асинхронное/отменяемое сканирование
  с fallback на текущий каталог; цикл `Tab`/`Shift+Tab` без
  автопробела/закрытия, `Enter`/`Esc`, `@dir/`/`@path`/`@"..."` и
  раскрытие текста/изображения при отправке сохранены. Текущий код:
  `@`-автодополнение есть, но ищет только по одному каталогу
  (`internal/tui/layout.go` `fileCompletions`).
- Документы: `SPEC.md` (`REQ-TUI-012/022/024/033`), `SPEC-T`
  (§2.1.4/§4.2/§5.2/§6), `SPEC-V`, `SPEC-D` §3, `SPEC-Q` (`AC-TUI-01`),
  `SPEC-H`, `SPEC-G`, `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-TUI-024`
  `PARTIAL`, `REQ-TUI-033` `OPEN`), `EVIDENCE.tsv`, `PARITY.tsv` P-004,
  `.agents/skills/we-tui-testing/SKILL.md` (диапазон 001..033),
  `D-109`, PLAN-0073 (срез S7, счётчики C17–C18, журнал §9),
  `doc/ai/STATE.md`.
- Проверки: `make trace-check` PASS (229 строк: PASS 220/PARTIAL 1/
  OPEN 1/PROC 7), `make commands-check` PASS (24), `make parity` PASS
  (rows=39 match=38 accepted=1), `make docs-i18n-check` PASS,
  `make scaffold-check`/`idea-check`/`blanklines-check`/`arch-check`/
  `code-docrefs` PASS. `make glossary-check` — FAIL от параллельных
  чужих правок (Firefox MCP: `бинарник`/`binary` в `SPEC-D` §331,
  `manual.ru.md`/`manual.en.md`), не из этой сессии и не исправлялось.
  Реализация S7 не начиналась; push/коммит не выполнялись (`D-07`).

## Сессия 2026-12-21: PLAN-0073 S7 — `/ls`, `/pwd` и рекурсивный `@`-поиск

- `internal/tui/fs_commands.go`: `/pwd` — абсолютный путь cwd сессии (без
  аргументов, ошибка usage на лишние); `/ls [ls-аргументы...]` — те же
  аргументы, что у `ls` (`-l`, `-h`, `-a`, `-A`, `-1`, `-F`, `-R`, `-t`,
  `-r`, `-S`, `-d`, `--` и др.): argv без shell в системную `ls` из `PATH`
  с cwd сессии, ведущий `~/` раскрывается; встроенный fallback при
  отсутствии `ls`; `-h`/`--help` у `/ls` не перехватываются (справка
  `we` — `/help /ls`, `hasHelpFlag`/`isHelpInvocation` исключают `/ls`);
  вывод ограничен 200 строками (`... +N more`), ненулевой код/ошибка —
  `error: ls: ...`, служебный блок транскрипта без LLM/approval.
- `internal/tui/at_search.go`: `@`-автодополнение переведено на рекурсивный
  обход дерева рабочей папки (scoped путь при префиксе с `/`, `~/`,
  абсолютный; скрытые включены, `.git` исключён, `.gitignore` с `!`, `**`,
  `dir/`), ранжирование как в pi (exact/prefix/substring/path/subsequence,
  каталоги выше, ≤20), label `@имя` + описание-путь, авто-кавычки
  `@"..."`; в raw TUI — асинхронный отменяемый скан с notify и fallback на
  текущий каталог, в line mode и по Tab — синхронный; исправлен срез
  `before` по рунам в `computeCompletions`.
- Реестр/справка/док: `/ls` и `/pwd` в `command_registry.go` (26 команд),
  подсказки флагов/путей `/ls`, `completePathArg` с `~/`,
  `testdata/golden/help-80x24.txt`, `doc/manual/manual.{ru,en}.md`,
  `doc/man/we.1`/`we.ru.1`; `SPEC`/`SPEC-T` уточнены (label `@`+имя).
- Тесты/протоколы: `fs_commands_test.go` (`TestPWDCommand`,
  `TestLSCommandSystemOrFallback`, `TestLSCommandFallbackFlags`,
  `TestLSAndPWDCompletion`), `at_search_test.go`
  (`TestAtCompletionRecursiveProjectSearch`, `TestAtCompletionRecursiveCap`,
  `TestAtCompletionFallbackDirectListing`, `TestAtCompletionAsyncRawMode`);
  `TUI-CHECKS.tsv` `UI-056` (auto), `scripts/tui-tmux-test.py` `ui056`
  (`/pwd`, `/ls -lh`, `/ls -d`, рекурсивный `@`), `UI-005` обновлён на
  4 корневых кандидата (`subdir/file.txt`).
- Реестры/план: `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-TUI-024/033` PASS,
  230 строк), `EVIDENCE.tsv` PASS, `PARITY.tsv` P-004, `PLAN-0073` S7
  `[x]` + §6.8 результат + журнал §9, `TODO.md` S0–S7, `STATE.md`.
- Проверки: `go test ./internal/tui` PASS; `make commands-check` PASS
  (26); `make trace-check` PASS (230); `make tui-tmux-check` — `UI-056`
  PASS, `UI-005` PASS; `UI-047` FAIL «observation view still shows editor
  rules: [20]» из-за параллельных незакоммиченных правок `renderRawAt`
  (нижний док-блок вкладок субагентов), не из S7 — не откатывались и не
  правились; `make glossary-check` ранее FAIL от чужих Firefox-правок
  (`бинарник`/`binary`). Push/коммит — по указанию Автора.

## Сессия 2026-12-21: Firefox MCP-расширение (WE-0077, PLAN-0075)

- По запросу Автора: «создать MCP расширение для самого себя для доступа
  к firefox». Решение `D-110`, `REQ-MCP-002`, `AC-MCP-01`, PLAN-0075,
  протокол `doc/ai/qa/0024.firefox-mcp.md`.
- `internal/firefox`: stdlib WebSocket-клиент (handshake, маскирование,
  ping/pong, фрагменты, close, лимит 32 MiB), WebDriver BiDi клиент
  (`session.new`, `browsingContext.*`, `script.evaluate`,
  `captureScreenshot`), запуск Firefox с профилем `0700` или attach по
  `--port`, закрытие сессии/процесса по EOF; MCP stdio-сервер и 9
  инструментов (`browser_status|tabs|navigate|snapshot|click|type|evaluate|
  screenshot|wait`), refs `e1…`, errors как `isError`/JSON-RPC.
- `internal/cmd/mcp_server.go`: `we mcp-server firefox` (`--port`,
  `--profile`, `--binary`, `--headless`, `--visible`, `--screenshot-dir`,
  `--timeout`); `we config mcp add ... --builtin firefox` пишет текущий
  исполняемый файл и `mcp-server firefox`. `internal/cmd/mcp_runtime.go`:
  расширения `runtime: mcp` читают `entry` манифеста как `mcp.Config`
  (пользовательские → доверенные проектные → явный `mcp.yaml`;
  `--no-extensions` отключает) в `we run`, TUI и `we doctor`.
- Расширение `extensions/firefox` (`manifest.yaml`, `servers.yaml`,
  README), руководства RU/EN, man, SPEC/SPEC-D/SPEC-Q/TRACE, план/решение/
  протокол/STATE.
- Тесты: `internal/firefox` (fake BiDi, WebSocket ping/фрагменты/маска, MCP,
  live Firefox 153.8.0esr: навигация data:, snapshot, клик, ввод,
  evaluate, PNG, вкладки, закрытие), `internal/cmd/mcp_server_test.go`
  (help/usage, `--builtin`, загрузка/приоритет/отключение расширений,
  вызов `mcp__mock__echo`). PASS: `go test ./internal/firefox ./internal/cmd
  ./pkg/mcp ./pkg/ext -count=1`, `go test ./... -count=1`; живые:
  `ext lint/pack/install`, `doctor --probe-mcp` (9 tools),
  `config mcp probe/call browser_status`.
- Гейты: `blanklines-check`, `glossary-check`, `docs-i18n-check`,
  `arch-check`, `code-docrefs`, `commands-check`, `man-check`,
  `confdocs-check`, `parity`, `safe-go-scan` PASS (`exec.Command` заменён
  на `exec.CommandContext` с жизненным контекстом браузера, храповик не
  ухудшен). Полный `make check` в момент проверки остановлен чужими
  параллельными правками S7 (`scaffold-check`: `REQ-TUI` до 034;
  `trace-check`: нет строки `REQ-TUI-034`), они не исправлялись.
- Push не выполнялся (`D-07`); коммит — только файлы этой задачи;
  чужие staged-правки (`tmp_ffx`, S7-документы) не включены.

## Сессия 2026-12-21: BUG-0044 — обрыв сессии из-за DSML-конверта tool-call

- По сообщению Автора: «Почему ты прервался? Это BUG! Оформи BUG — почему
  твоя сессия рвется?». Симптом: ход агента молча заканчивался, последний
  assistant-блок в сессии — обычный текст с DSML-разметкой
  `<｜DSML｜ calls><｜DSML｜ invoke ...>` без `tool_use`/`tool_result`.
- Доказательство: `~/.we/sessions/20261220-230257-b92ac82e78df.jsonl`
  (406 строк, модель `bigpc-q4/qwen4-35b-a3b`), строки 203 и 405 — сырой
  DSML `edit`/`bash`; `tool_result` после них нет; пользователь дважды
  указал на обрыв.
- Первопричина (CORE, `internal/core/text_tool_calls.go`): детектор
  `looksLikeTextualToolCall` и парсер `parseTextualToolCallEnvelope`
  (D-106/BUG-0041) поддерживали только XML `<tool_calls>/<tool_invoke>`;
  DSML не распознавался → `detected=false` → `agent.go` (`len(toolUses)==0`)
  считал текст финальным ответом и завершал ход.
- Исправление (`acda4f4`): DSML-префиксы (полные `｜` U+FF5C и ASCII
  `<|DSML|`), узкий парсер `parseDSMLTextualToolCallEnvelope` для
  `calls/invoke/parameter` (сырые значения, self-closing параметры, лимиты
  1 MiB/64/128, дубликаты/незакрытые теги/лишний текст — ошибка),
  нормализация в `tool_use` и явная `core:`-ошибка — существующим
  механизмом `agent.go`; XML-поведение не менялось.
- Тесты: `TestParseDSMLTextualToolCallEnvelope`,
  `TestParseDSMLTextualToolCallEnvelopeBoundaries`,
  `TestRunRecoversDSMLTextualToolCalls`,
  `TestRunMalformedDSMLTextualToolCallIsExplicitError`; `go test
  ./internal/core -count=1`, `-race` (DSML/TextualToolCall), `go vet
  ./internal/core` — PASS. Документ: `doc/ai/bugs/0044.dsml-textual-toolcall-session-stop.md`
  (ИСПРАВЛЕН), `REQ-LLM-016`/`TRACE-MAP` уточнены (DSML).
- Примечание: активная сессия продолжает использовать старый исполняемый
  файл; исправление действует в новых/перезапущенных сессиях. `make trace`
  не выполнялся из-за незакрытой параллельной строки `REQ-TUI-034`
  (S7); push не выполнялся (`D-07`).

## Сессия 2026-12-21: заведён BUG-0046 — обрыв streaming-ответа LLM по `http.Client.Timeout`

- По сообщению Автора («we не выполнил работы с ошибкой: error: llm: read
  stream: net/http: request canceled (Client.Timeout or context cancellation
  while reading body)») заведён `doc/ai/bugs/0046.llm-stream-client-timeout.md`
  (статус ОТКРЫТ, P1, ветка `fix/0046-llm-stream-client-timeout` не создана).
- Первопричина (подтверждена кодом и воспроизведением): `llmTimeoutFromConfig`
  (`internal/cmd/limits.go:30-38`, по умолчанию 90 с из
  `config.DefaultLLMTimeoutSeconds`) передаётся как `ProviderSpec.Timeout`
  (`run.go:480`, `tui.go:410,462`, `subagent.go:154`, `ext_host.go:586`,
  `models_energy.go:184`), и `llm.NewClient` (`internal/llm/client.go:206-224`)
  строит `&http.Client{Timeout: timeout}` — суммарный таймаут на весь обмен,
  включая чтение тела streaming-ответа (`readSSE`/NDJSON). По истечении срока
  stdlib `cancelTimerBody.Read` помечает ошибку суффиксом
  ` (Client.Timeout or context cancellation while reading body)`, `readSSE`
  оборачивает её в `llm: read stream: %w` (`internal/llm/stream.go:65`),
  `RetryClient` не повторяет (после дельт и для timeout), TUI печатает
  `error: ...` (`internal/tui/tui.go:1491-1492`).
- Воспроизведение: временный unit-тест `internal/llm` (mock SSE: 400 мс
  пауза в потоке, `HTTPClient.Timeout=150ms`) дал
  `llm: read stream: context deadline exceeded (Client.Timeout or context
  cancellation while reading body)`; файл после прогона удалён. Тот же корень,
  что и в сообщении Автора (суффикс даёт только `cancelTimerBody.Read`).
- Смежное наблюдение: `timeout.connectMs`/`timeout.idleMs` объявлены и
  валидируются (`internal/config/pi_config.go:138-149`), но к HTTP-клиенту LLM
  не подключены; `REQ-LLM-010` («таймаут по умолчанию 90s») не уточняет
  семантику для потока. Фикс и регресс-тесты не начинались (план — §10
  дефекта); `make check` не запускался (в дереве параллельные правки S7 и
  отдельной задачи по Firefox MCP); push не выполнялся (`D-07`).
- Примечание: из индекса удалён мой временный каталог `tmp_ffx/`
  (тестовые артефакты прошлой сессии, случайно попавшие в индекс чужим
  `git add`).

## Сессия 2026-12-21: внешние MCP-расширения без модификации `we` (D-111, ADR-0027, PLAN-0076 S0–S1)

- По указанию Автора встроенный MCP-сервер Firefox отключён от сборки
  `we` без удаления кода: build tag `we_firefox_mcp` на
  `internal/firefox/*.go` и `internal/cmd/mcp_server.go`/
  `mcp_server_test.go`; из `builtinApplets`/`help.go`/`mcp.go` удалены
  `mcp-server`, `--builtin` и справка встроенного сервера; тесты
  расширений `runtime: mcp` вынесены в `internal/cmd/mcp_extension_test.go`
  и остались в сборке (добавлен регресс `TestBuiltinMCPServerNotInWe`).
- Решение (`D-111`, ADR-0027, `RS-0013`): `we` — только MCP-клиент,
  без встроенных серверов; MCP-расширение — `manifest.yaml` +
  `entry`/`servers.yaml` с внешним сервером; подключение/замена сервера
  не требует изменения/пересборки исполняемого файла `we`. Firefox —
  отдельный внешний `we-mcp-firefox` (stdlib Go, отдельный модуль/релиз,
  без импорта `we`), пакет `extensions/firefox` обновлён на `we-mcp-firefox`;
  допустима альтернатива сторонним сервером (`@playwright/mcp --browser
  firefox`). Как в pi/opencode (только MCP-клиент + внешний процесс).
- Документы/реестры: ADR-0027, RS-0013, PLAN-0076 (S2–S4 открыты),
  протокол `doc/ai/qa/0025.external-mcp-detach.md`, `D-111`, SPEC
  (`REQ-MCP-002`, `SPEC-D` §2.3/§5.4, `SPEC-Q` `AC-MCP-01`, `SPEC-H`),
  `TRACE-MAP/TRACE` (230 строк), `EVIDENCE`, руководства/расширения RU+EN,
  man RU+EN, `extensions/firefox`.
- Доказательства: `make build` → `bin/we` 15M; `./bin/we help mcp-server`
  → unknown command (rc=2); `./bin/we config mcp add --builtin firefox` →
  flag not defined (rc=2); `go list -deps ./cmd/we` без
  `internal/firefox`; в `bin/we` нет строк Firefox MCP;
  `go test -tags we_firefox_mcp ./internal/firefox` PASS; профильные
  `go test ./internal/cmd ./pkg/mcp ./internal/config ./pkg/ext
  ./internal/tools` PASS; `make blanklines-check/docs-i18n-check/
  glossary-check/man-check/commands-check/trace-check/scaffold-check/
  parity/arch-check/code-docrefs/safe-go-scan` PASS; `ext lint
  extensions/firefox` ok. Полный `go test ./...` — PASS, кроме
  `e2e/TestE2EMatrix/E2E-015` (`UI-047`, незавершённая параллельная
  правка S7/BUG-0045). Push не выполнялся (`D-07`).
- S2–S4 PLAN-0076 выполнены: внешний модуль `mcp/we-mcp-firefox`
  (`github.com/azorg/we-mcp-firefox`, свой `go.mod`, stdlib-only, не
  импортирует `we`), `make build-mcp-firefox` → `bin/we-mcp-firefox`
  (4.9M), `make test-mcp-firefox` (fake BiDi/MCP + live Firefox PASS,
  Windows cross-build PASS); пакет `extensions/firefox` (`servers.yaml`
  → `we-mcp-firefox`) установлен в временный agent-dir и проверен
  существующим `bin/we` (`ext lint/pack/install`, `doctor --probe-mcp`
  → 9 tools, `config mcp probe`/`call browser_status` с живым Firefox
  153.8.0esr), без пересборки `we` под сервер; протокол
  `doc/ai/qa/0026.external-mcp-firefox-live.md`, PLAN-0076/ADR-0027
  обновлены (ВЫПОЛНЕНО). `internal/firefox` сохранён за
  `we_firefox_mcp` как DEPRECATED-заготовка.
## Сессия 2026-12-21: закрытие начатых и незакрытых PLAN-0008/0055/0056

- По указанию Автора «Давай закроем начатые и не закрытые планы» закрыты
  три плана, числившиеся не в финальном статусе (`scripts/brief.sh`:
  1 «в работе» + 2 черновика):
  - `0008` → ВЫПОЛНЕНО 2026-12-21 (остаток закрыт PLAN-0051/0052/0064/
    0065/0067/0073: дерево `/config` вместо `/settings`, `--theme`/
    `--use-theme`, `pkg/i18n`/`config:ui.lang`, 14 тем, live-применение;
    `AC-CFG-05`, `AC-TUI-02`, `REQ-CFG-009/010/017`, `REQ-TUI-004/005` —
    PASS в `TRACE-MAP.tsv`).
  - `0055` → ВЫПОЛНЕНО 2026-12-21 (срезы 3.1–3.8: managed policy
    ADR-0013, `internal/audit`, снапшоты, guard/лимиты/ulimit/kill
    process group, redaction/secret scan, bwrap, `WE_LOG_FILE`, `we diag`,
    NFR; `REQ-SEC-001..004/020/024/026/027/030..047`, `REQ-TOOL-002/003`,
    `REQ-OBS-001`, `REQ-E-001..004/010..012/040/041` — PASS; вне объёма —
    `OPEN-01/14`, vault `D-25`).
  - `0056` → ВЫПОЛНЕНО 2026-12-21 (параллельные субагенты, аудит/debug-логи,
    depth/duration-лимиты, JSONL-сессии `D-107`, compaction/LLM-summary/
    архив/откат, branch summary, `/tree`/`/fork`, `UI-047`; `AC-AGENT-01/02`,
    `REQ-AGENT-001..005`, `REQ-SES-001/002`, `REQ-SEC-042` — PASS; 3.2 —
    `D-50`, `OPEN-12` — вопрос `SPEC-I`).
- Документы: `doc/ai/plans/{0008,0055,0056}` (статус + записи закрытия с
  доказательствами), `doc/ai/plans/README.md`, протокол
  `doc/ai/qa/0027.close-open-plans.md`, `doc/ai/STATE.md`; `make index`.
- Побочная находка: `scaffold-check` падал на сгенерированных README
  (угловые скобки вокруг цели `<file.go#L..>`, CommonMark) из-за `ai-rnd/tools/check-links.py` —
  инструмент исправлен и закоммичен в `ai-rnd` (`16ca728`, `D-06`).
- Проверки: `make check` PASS (tmux 46/46), `make test-race` PASS,
  `make readme-check` PASS, `make brief` — `TODO: 0 | debt: 0`, планов
  в работе/черновиков 0. Push не выполнялся (`D-07`).

## Сессия 2026-12-21: `REQ-TUI-034` — полоса вкладок субагентов и разделитель наблюдения (BUG-0047, продолжение сессии `20261221-062`)

- По уточнению Автора: статусная строка/полоса вкладок субагентов
  (`1 main | 2 s1 …`) MUST быть на одном уровне на всех вкладках (main и
  субагент) — третья строка снизу в полном футере 80x24+ (вторая в
  компактном), перенос строк футера main не сдвигает полосу
  (переполнение остаётся выше неё); на вкладке субагента MUST быть
  разделитель — одна полноширинная линейка `─` непосредственно НАД
  полосой вкладок, на main такого разделителя нет (только две
  редакторные линейки).
- Доделано после оборванной сессии `20261221-062029-598105e5e74d`
  (`internal/tui/tui.go`, `internal/tui/subagent_test.go`,
  `scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`,
  `doc/SPEC/SPEC.md` `REQ-TUI-032/034`, `SPEC-T` §2.1.9,
  `doc/SPEC/TRACE-MAP.tsv`/`TRACE.tsv`, `.agents/skills/we-tui-testing/
  SKILL.md`, `doc/ai/bugs/0047.ui047-separator-check.md`): нижний
  док-блок с `dockBelow` (2 полный/1 компактный), разделитель только
  при `observing`, `tabOffset`/`badgeShift` для hit-зон/бейджа; добавлен
  unit-тест компактной раскладки 60x20.
- Проверки: целевые unit-тесты раскладки PASS, `UI-047` PASS
  (46/47 tmux; единственный FAIL `UI-043` — отдельный открытый BUG-0048
  про неявную ветку `config`, не относится к задаче), `make
  scripts-check`/`blanklines-check` PASS, `make trace` 230 rows PASS.
  Правки других параллельных сессий (BUG-0045/0046/0048, `D-112`) не
  откатывались и в коммит не включаются. Push не выполнялся (`D-07`).

## Сессия 2026-12-21: промпт задания субагента и закрытие завершённых вкладок (`D-113`, ADR-0026 §7, `REQ-TUI-035/036`)

- По указаниям Автора: в наблюдении за субагентом показывать полный промпт
  задания в области редактора (`expand` — одна линия, `prompt`/`hide` —
  две линии с текстом между ними; переключение `Alt+Down` или клик по
  нижней линии) и дать возможность закрывать вкладки полностью
  отработавших субагентов (`Alt+W`, вкладка `running` не закрывается).
- Реализовано: `core.SubagentInfo.Prompt` (redaction-маска) + JSONL
  `subagent.prompt`; TUI-панель промпта (`subagentPromptRuleLine`,
  `subagentPromptContentLines`, `toggleSubagentPrompt`, hit-зона нижней
  линии), `app.subagent.prompt` (alt+down) и `app.subagent.close` (alt+w),
  закрытие вкладок/вложенных с пересчётом бейджа/нумерации
  (`closeSubagentTab`/`closeActiveSubagentTab`); скрытый/развёрнутый режим
  не сдвигает полосу вкладок/футер (`REQ-TUI-034`).
- Документы/тесты: `SPEC.md` (`REQ-AGENT-005`, `REQ-TUI-032/034/035/036`),
  `SPEC-T` §2.1.9 д/е и §3.2, `SPEC-D` §7, `SPEC-Q` `AC-TUI-04`,
  `TRACE-MAP/TRACE` (232 rows), `TUI-CHECKS.tsv` (`UI-057`/`UI-058`),
  `SKILL.md`, ADR-0026 §7, `D-113`, `PLAN-0078`, руководства RU/EN, man
  RU/EN, протокол `doc/ai/qa/0029.subagent-prompt-view.md`; unit
  `TestSubagentPromptPanelToggleMouseAndLayout`,
  `TestSubagentCloseFinishedTabs`, `TestSubagentRunnerEmitsEvents`
  (redaction промпта), `TestJSONSubagentEventsAndIdentity`; tmux `UI-057`,
  `UI-058`.
- Проверки: `go test ./... -count=1` PASS; tmux 49/49 PASS (`UI-047`,
  `UI-057`, `UI-058`; pi-SKIP); `make trace-check`/`scripts-check`/
  `blanklines-check`/`commands-check`/`docs-i18n-check`/`man-check` PASS.
  Push не выполнялся (`D-07`). Правки других параллельных сессий не
  затрагивались.

## Сессия 2026-12-21: руководство автора расширений и API MCP (`D-117`, PLAN-0080)

- По указанию Автора в SPEC внесены требования к разделу об API MCP в
  руководстве по эксплуатации (`REQ-DOC-011`: внешний MCP-процесс как
  `we-mcp-firefox` и Lua-расширения со ссылкой на руководство автора
  расширений) и к отдельному руководству автора расширений в Markdown с
  PDF-артефактами рядом с `manual.pdf` RU/EN (`REQ-DOC-012`),
  приёмка `AC-DOC-05`; уточнены `SPEC-D` §5.4 (контракт внешнего
  MCP-сервера и Lua-путь), `SPEC-N`, `SPEC-M`, `SPEC-H`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (`PLANNED`).
- Созданы решение `D-117` (перенумеровано из `D-115`, номер занят BUG-0046), план `doc/ai/plans/0080.plan-extensions-mcp-guide.md`
  (`WE-0082`, ПРОЕКТ) и находки `0080.findings.md`; обновлены
  `doc/ai/plans/README.md`, `TODO.md`.
- Проверки: `make trace-check` PASS (235 rows), `make docs-i18n-check`
  PASS, `make glossary-check` PASS, `plan_check.py` по PLAN-0080 без
  замечаний. Документация и `doc/release/release-docs.tsv` пока не
  изменялись — по PLAN-0080 после утверждения. Push не выполнялся
  (`D-07`).


## Сессия 2026-12-21: класс текстовых tool-call конвертов (PLAN-0079, `D-116`, BUG-0049)

- Реализован PLAN-0079 (S0–S7) по указанию Автора «BUG-0049 имеет
  повторяемость… лечим следствие, а не причину»: нормализация класса
  перенесена на границу `internal/llm`.
- `internal/llm/textual_tool_calls.go`: структурный парсер XML/DSML
  (серия `｜`/`|` любого числа, пробелы, ведущее пояснение; XML-сущности,
  сырые DSML-значения, пустой параметр; лимиты 1 MiB/64/128; явные
  ошибки), `NormalizeTextualToolCalls` (`ContentBlock.Textual=true`,
  уникальные `id`, JSON-строки), `textualToolCallStreamGate` (holdback,
  сброс при опровержении, streaming-эквивалентность).
- Все 4 адаптера (`anthropic`/`openai`/`google`/`ollama`) нормализуют
  non-stream и streaming ответы, без собственных перечислений форм;
  `RetryClient`/`callProvider` сохраняют `usage` при ошибке нормализации.
- `internal/core/text_tool_calls.go`/`agent.go`: coercion `Textual`-блоков
  по JSON Schema в общем пути прав/лимитов, fail-loud guard остаточного
  маркера `llm.TextualToolCallMarkupError`, удалён узкий восстановитель
  (нет повторного исполнения).
- Артефакты: корпус `internal/llm/testdata/textual-toolcalls/` (24 файла
  + manifest), матрица `doc/ai/qa/TEXTUAL-TOOLCALL-MATRIX.tsv` (32 PASS),
  скрипты `scripts/check-textual-toolcall-{matrix,single-normalizer}.sh`,
  цель `make textual-toolcall-check` в `make check`, fuzz-smoke 7 целей,
  ADR-0029, `D-116`, `REQ-LLM-016`/`AC-LLM-01`/`SPEC-D` §6/`SPEC-T`
  §5.7/`SPEC-F`, `TRACE` (236 rows), протокол
  `doc/ai/qa/0030.textual-toolcall-class.md`, PLAN-0079 (ВЫПОЛНЕНО),
  BUG-0049 (ИСПРАВЛЕН), `STATE`/`TODO`/`EVIDENCE`.
- Проверки: `go test ./... -count=1` PASS; `make check` PASS
  (`we 0.0.1+beb932d`, tui-tmux 49/49 PASS, `UI-046` PASS, fuzz-smoke 7);
  `make test-race` PASS; `FuzzTextualToolCallNormalize` 2s PASS.
  Живой повтор на `opencode-go/deepseek-v4.1-flash` и отчёт провайдеру —
  SKIP/внешний остаток (нет доступа к ключу/сети в среде агента). Push не
  выполнялся (`D-07`); правки Автора/параллельных сессий (0077/0080,
  BUG-0045/0046/0048, `D-112`..`D-115`) не откатывались и не переписывались.

## Сессия 2026-12-21: интеграция D-112/ADR-0028 и закрытие BUG-0045/0046/0048 (продолжение сессии `20261221-052`)

- Завершена оборванная сессия `20261221-052` (остановилась на BUG-0049 из-за
  DSML-конверта): интеграция правок `D-112`/ADR-0028 (неявная ветка `config`),
  закрытие `BUG-0045`/`0046`/`0048` (код `BUG-0045`/`0046` — коммиты `1f32f56`,
  `c1aeb7a`), обновление руководств и сценариев под новую грамматику.
- `D-112`: `we config`/`/config` открывают дерево `config.yaml` (неявная ветка
  `config`, 68 детей), операции `show|validate|reload|redaction status|preview`
  без токена `config`, `config config ...` fail-closed с подсказкой; TUI/CLI,
  тесты `internal/cmd`/`internal/tui`, `UI-043`, PTY/tmux/corridor-сценарии,
  `CONFIG-TEST-MATRIX.tsv`, `TUI-CHECKS.tsv`; исправлен дефект CLI-навигации:
  `Esc` на корне ветки, открытой точкой входа, закрывает меню без служебного
  корня семи веток (`internal/cmd/config_tree.go`,
  `TestConfigImplicitBranchTreeAndEscCancelNoWrite`).
- Документация: `man` (EN/RU), `FAQ.md`, `FEATURES.md` (+ `FEATURES.pdf`),
  `doc/manual/manual.{ru,en}.md`, `.agents/skills/we-tui-testing/SKILL.md` —
  примеры `we config config ...` заменены на `we config ...`.
- `BUG-0045`/`0046`/`0048`: закрыты в `doc/ai/bugs/`, решения `D-114`/`D-115`
  (0046), `REQ-SEC-038`, `REQ-LLM-010`, `REQ-SEC-046`, `SPEC-D` §5.6,
  `SPEC-T` §2.1.7/§4.2, `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`;
  протокол `doc/ai/qa/0028.config-branch-implicit.md`.
- Проверки (чистый экспорт staged-дерева, `make check`): PASS (49/49 tmux,
  e2e, go test ./..., trace/arches/docs/blanklines/glossary/config-matrix/
  tui-pty/cli-pty, `fuzz-smoke`). Push не выполнялся (`D-07`).
- Правки параллельной сессии по `PLAN-0079` (`internal/llm`/`internal/core`,
  `0079`/`0049`, `ADR-0029`, `SPEC` `REQ-LLM-016`/`AC-LLM-01`, `Makefile`) и
  `PLAN-0080` в рабочий коммит не включались.


## Сессия 2026-12-21: реализация PLAN-0080 — руководство автора расширений и API MCP (`D-117`, QA-0031)

- PLAN-0080 утверждён Автором; по указанию Автора работа ведётся в
  `develop` (ветка `fix/0079-textual-toolcall-class` с PLAN-0077/0079
  влита merge-коммитом `e933ebb` и удалена); не слитых в `develop` веток
  больше нет.
- Документация: в `doc/manual/extensions.{ru,en}.md` добавлены раздел
  «Способы расширения» (таблица), раздел «API MCP-сервера» (stdio/HTTP,
  `initialize`/`tools/list`/`tools/call`, `inputSchema`/`content`/`isError`,
  `mcp.yaml`/`runtime: mcp`, минимальный stdio-сервер, `we-mcp-firefox`,
  безопасность/OAuth/rug-pull, диагностика) и расширен «Lua API» (манифест,
  permissions, `register`/`invoke`/`event`/`shutdown`, capability-API,
  песочница/лимиты, полный пример); в `doc/manual/manual.{ru,en}.md` —
  подраздел «API MCP и способы расширения» со ссылкой на руководство
  автора расширений; обновлены `doc/manual/README.md`, упаковка, рецепты и
  диагностика.
- Сборка/манифест: `doc/release/release-docs.tsv` (`extensions`/
  `extensions.en`, формат `pdf`), `scripts/check-docs-i18n.sh` (обязательные
  пары extensions, self-test 9 cases); `make docs` — 8 файлов в
  `dist/docs/0.0.1/`, включая `extensions.pdf`/`extensions.en.pdf`,
  `MANIFEST.txt` (`SKIP: none`, `FAIL: none`), `SHA256SUMS`.
- Решение 0080 перенумеровано в `D-117` (`D-115` занят BUG-0046, `D-116` —
  BUG-0049); протокол — `doc/ai/qa/0031.mcp-extensions-guide.md` (`0030`
  занят PLAN-0079). `AC-DOC-05`/`REQ-DOC-011/012` переведены в `PASS`
  (`TRACE-MAP.tsv`/`TRACE.tsv`, 236 rows), обновлены `EVIDENCE.tsv`,
  `SPEC-H`, PLAN-0080, `plans/README.md`, `TODO.md`, `STATE.md`.
- Проверки: `make check` PASS (`we 0.0.1+e933ebb`, tmux 49 checks, go test,
  fuzz-smoke 7, textual-toolcall, config-matrix); `make docs-i18n-check`
  PASS (pairs=4, markdown=3, man=1, headings=122, fences=58, tables=22,
  links=34, keys=322, manifest=4); `make glossary-check` PASS;
  `make trace-check` PASS; `make man-check`/`commands-check`/
  `blanklines-check`/`scripts-check` PASS; `plan_check.py` по PLAN-0080
  без замечаний. Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- Разбор инцидента `20261221-080435-44db847a186f` (погода в Москве через
  MCP Firefox): выявлен класс дефекта redaction — безусловное маскирование
  рабочего контекста (URL/домены, cwd/пути) и непрозрачные placeholder-ы
  без контракта для модели/инструментов; 5 сессий 2026-12-21 с
  placeholder-нагрузкой и ошибками `unresolved redaction placeholder`.
- Подготовлены: ADR-0030 (ПРЕДЛОЖЕНО) «Политика redaction ASK —
  подтверждение отправки, области решений и безопасные исключения»,
  `D-118` (проект в `DECISIONS.md`), BUG
  `doc/ai/bugs/0051.redaction-placeholder-opacity.md` (ОТКРЫТ), план
  `doc/ai/plans/0081.plan-redaction-ask-policy.md` (`WE-0083`, НА
  СОГЛАСОВАНИИ), записи в `adr/README.md`, `plans/README.md`, `TODO.md`.
- SPEC (по указанию Автора — запись особенностей redaction): `SPEC-F`
  §2.3 (`REQ-SEC-044/045/046/047`, новый `REQ-SEC-050`), `SPEC-C` §4.0a,
  `SPEC-B` (config `redaction.policy`, scoped-хранилище), `SPEC-D`
  §2.4a/§2.4b, `SPEC-Q` (`AC-SEC-03`, новый `AC-SEC-05`), `SPEC-H`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (изменённые — `PARTIAL`, новые —
  `PLANNED`).
- Политика: default `redaction.policy: ask`; молча маскируются только
  явные `#hide[...]`/`tags`; кандидаты — высокоточные подозрительные
  сущности; рабочий контекст не маскируется/не спрашивается; меню
  `[redaction]` в стиле approval (`m`/`a`/`d`, область
  `once/session/project/global`, `maskAll`/`sendAll`), cancel без вызова
  провайдера, неинтерактивный `ask` fail-closed; контракт placeholder-ов
  и декодирование tool args (включая MCP/URL).
- Проверки: `make trace-check`/`blanklines-check`/`scaffold-check`/
  `glossary-check` (после обновления индексов); реализация не начата,
  коммит/пуш — по решению Автора.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- PLAN-0082 (`WE-0084`, ВЫПОЛНЕНО) по указаниям Автора: второе браузерное
  MCP-расширение (Chromium/Google Chrome, CDP) с условным паритетом с
  Firefox; общий код серверов вынесен в `pkg/mcpbrowser` (указание Автора
  «вынес в pkg»), оба сервера — внешние процессы вне сборки `we`
  (`REQ-MCP-003`, `AC-MCP-02`, ADR-0031, `D-119`).
- SPEC: `REQ-MCP-003`, уточнение `REQ-MCP-002`/`SPEC-D` §5.4, `AC-MCP-02`,
  `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (240 rows); ADR-0031, `D-119`,
  PLAN-0082, протокол `doc/ai/qa/0032.external-mcp-chromium-parity.md`,
  руководство `doc/manual/extensions.{ru,en}.md` (оба сервера, паритет,
  `pkg/mcpbrowser`), README модулей/расширений.
- Код: `pkg/mcpbrowser` (WebSocket, `ServeMCP`, `Browser`, `Driver`/
  `Session`, eval/page-хелперы, тест границы `TestNotLinkedIntoWeBinary`);
  `mcp/we-mcp-firefox` → тонкий драйвер BiDi (`bidi.go`, `main.go`,
  `go.mod` с `require we` + `replace ../..`); новый `mcp/we-mcp-chromium`
  (CDP-драйвер, fake CDP HTTP+WS тесты, живой Chromium, MCP-протокол);
  `extensions/chromium` (`manifest.yaml`, `servers.yaml`, README); Makefile
  `build-mcp-chromium`/`test-mcp-chromium` (+ в `go-check`).
- Конфигурация пользователя: `~/.we/mcp/we-mcp-firefox`,
  `~/.we/mcp/we-mcp-chromium`; `~/.we/mcp.yaml` — `firefox` и `chromium`
  (абсолютные пути); `~/.bashrc` — `PATH="$HOME/.we/mcp:$PATH"`; README
  каталога MCP-серверов.
- Проверки: `make build-mcp-firefox` (4.9M), `make build-mcp-chromium`
  (6.7M), `make test-mcp-firefox` PASS (fake BiDi/MCP + live Firefox
  153.7.0), `make test-mcp-chromium` PASS (fake CDP/MCP + live Chromium
  156.0.8078.79), `go test ./pkg/mcpbrowser` PASS,
  `we config mcp probe/call chromium|firefox` PASS, `we doctor --probe-mcp
  --json` — оба сервера `ok`, 9 tools; гейты: `blanklines-check`,
  `trace-check`, `docs-i18n-check`, `glossary-check`, `check-external`,
  `arch-check`, `fmt-check`, `vet`, `code-docrefs` — PASS; `bin/we` не
  пересобирался. Параллельные незавершённые правки дерева (PLAN-0081:
  `internal/redact`, `internal/core`, `internal/config`) в коммит не
  включены. Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- Реализован PLAN-0081 (WE-0083) по утверждённым ADR-0030/`D-118`:
  политика `redaction.policy: ask` по умолчанию (ask|mask|send, legacy
  disable), безопасные кандидаты и исключения рабочего контекста,
  двухфазный outbound-gate с меню `[redaction]` (`m/a/d`, область
  `1 once/2 session/3 project/4 global`, `maskAll`/`sendAll`), память
  значения/сессии, `~/.we/redaction.yaml` (0600) для проектных решений,
  контракт placeholder-ов в системном промпте, декодирование tool
  args/MCP/URL, fail-loud unresolved, отмена без провайдера и
  fail-closed ask без approver'а, RPC `redaction_ask`/`redaction`.
- Код/CLI/TUI: `internal/redact/policy.go`,
  `internal/core/redaction_gate.go` (raw-история агента + маскированный
  `Result.Messages`), `internal/config/redaction_policy.go`,
  `internal/cmd/redaction*.go` (`we config redaction status|policy|reset|preview`,
  интерактивный CLI-approver), `internal/tui/redaction_prompt.go`,
  `/config redaction policy|reset`, индикатор политики в футере,
  субагенты с inherited approver.
- Тесты: `internal/redact/policy_test.go`,
  `internal/core/redaction_ask_test.go`,
  `internal/config/redaction_policy_test.go`,
  `internal/cmd/redaction_policy_test.go`,
  `internal/tui/redaction_prompt_test.go`, tmux `UI-059`, E2E-010
  (явная политика mask для non-interactive); протокол
  `doc/ai/qa/0033.redaction-ask-policy.md` (0032 занят Chromium MCP).
- Документация/SPEC: обновлены `manual.{ru,en}.md`, `FAQ.md`,
  `FEATURES.md` (+ `FEATURES.pdf`), man/help, `SPEC-F/C/B/D/Q/H/T`,
  `TRACE-MAP`/`TRACE` (240 rows, PASS=233), `EVIDENCE`; ADR-0030/`D-118`
  — ПРИНЯТО, PLAN-0081 — ВЫПОЛНЕНО, BUG-0051 — ИСПРАВЛЕН.
- Проверки: `make check` PASS (tmux 50/50), `make test-race` PASS,
  `make trace-check` PASS, `make confdocs-check`/`config-matrix-check`/
  `commands-check`/`man-check`/`docs-i18n-check`/`glossary-check` PASS.
  Push не выполнялся (`D-07`). Правки параллельной сессии по TUI
  follow-end auto-scroll в коммит не включались.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- BUG-0052 (TUI follow-end): ручная прокрутка от хвоста (`PageUp/PageDown`,
  колесо, `Ctrl+Up/Down`, `Ctrl+Home/End`, drag полосы, поиск) прекращает
  автопрокрутку и закрепляет верхнюю видимую строку; новые/стримящиеся
  строки, завершение хода, отправка сообщения и изменение высоты дока не
  сдвигают вид; follow-end возобновляется только при возврате к концу
  (прокрутка вниз до конца/`PageDown`/`Ctrl+End`/клик по индикатору/низ
  полосы).
- Код: `internal/tui/tui.go` (`followPaused`/`scrollAnchor`, рендер,
  снятие безусловных `scroll=0` в `finishExec`/`applyExecResult`/
  `applyExecPartialResult`), `editor.go` (`scrollTop/Bottom/Wheel/Up/Down`,
  submit), `scroll_nav.go` (`setScrollOffset`, `resetScrollFollow`,
  `scrollHalf*`, `promptJump`, `jumpScrollbar`), `commands.go` (`/new`,
  `/compact`), `subagent.go` (вкладки/наблюдение).
- SPEC/доки: `REQ-TUI-014`, `SPEC-T` §2.1.1/2.1.3/5.9, `SPEC-Q`
  (`AC-TUI-01/03`), `manual.{ru,en}.md`, `TRACE-MAP`/`TRACE`, `EVIDENCE`;
  новый `UI-060` (`TUI-CHECKS.tsv`, `scripts/tui-tmux-test.py`), SKILL
  `we-tui-testing` (диапазон `UI-001..060`), BUG-0052, протокол QA 0034.
- Проверки: unit `go test ./internal/tui -count=1` PASS
  (`TestFollowEnd*`), старый `bin/we` (`39ef8e3`) — `UI-060` FAIL
  («turn completion moved the manually scrolled viewport»), новый
  `bin/we` — tmux `51/51 PASS` (включая `UI-060`), `make check` PASS
  (`we 0.0.1+8a09cde`), `blanklines-check`/`scripts-check`/
  `docs-i18n-check`/`trace-check` PASS. Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- Разбор остановок в сессии `20261221-080435-44db847a186f` по сообщению
  Автора «Опять BUG. Агент остановился. См. сессию 20261221-080»:
  в TUI-транскрипте обнаружены `error: llm: stream error: Network
  connection lost.` (между сообщениями 172 и 173), `error: llm: request
  failed: stream response header timeout after 1m30s` (timeout по
  `D-115`, без повтора), fallback `Stopped at the step limit (100)...
  The final summary request returned an empty response.` (сообщение 374,
  100 продуктивных шагов/125 tool_use), а также `aborting...`/`aborted`
  (пользовательский Esc).
- BUG-0054 (ИСПРАВЛЕН): ошибки провайдера в потоке (`event: error`/error
  чанк) возвращались как `fmt.Errorf("llm: stream error: ...")` и не
  классифицировались `Retryable` → `RetryClient` не повторял запрос до
  первой дельты, агент останавливался. Введён `streamError` с
  классификацией `transient()` и веткой в `Retryable`; Anthropic/OpenAI/
  Google/Ollama возвращают типизированную ошибку (Ollama также разбирает
  поле `error` NDJSON). Регресс `internal/llm/stream_error_test.go`
  (классификация, повтор до дельты — 2 запроса, запрет после дельты,
  нетранзиентные без повтора, 4 провайдера); до фикса тест-репро во
  временном worktree `HEAD` падает (`requests=1`), после — PASS;
  `go test ./internal/llm -count=1`, `-race`, `./internal/core
  ./internal/cmd -count=1`, `blanklines-check` PASS; протокол
  `doc/ai/qa/0035.provider-stream-error-retry.md`.
- BUG-0055 (ОТКРЫТ, нужно решение Автора): продуктивная задача
  (PLAN-0082) израсходовала 100 шагов `max-steps` и получила пустой
  финальный text-only ответ; текущее поведение соответствует
  `D-90`/`REQ-SEC-038`, предложены варианты (авто-продолжение окнами,
  увеличение лимита, повтор пустой финализации). Push не выполнялся
  (`D-07`); чужие правки дерева не коммитились.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По сообщению Автора о повторяющемся классе «меню предлагает шаг, а
  обработчик требует угадать значение» (`/config redaction policy set`
  без выбора значения, `BUG-0053`) оформлены:
  - исследование `doc/ai/research/0014.tui-discoverability-standards.md`
    (WCAG 2.2 SC 3.3.2/3.3.3/2.1.1/4.1.2, WAI-ARIA APG
    Combobox/Listbox/Menu Button, ISO 9241-110:2020, clig.dev, эвристики
    Нильсена; формула «пользователь знает только `/` + TAB, дальше меню
    ведёт через `TAB`/стрелки/`Enter`/`Esc`»);
  - план `doc/ai/plans/0083.plan-tui-discoverability.md` (`WE-0086`,
    НА СОГЛАСОВАНИИ): аудит completion-путей, исправление `BUG-0053`,
    принцип «подсказка = продолжение», unit/tmux-регресс, документация;
  - SPEC: `REQ-TUI-037` в `SPEC.md`, `SPEC-T`/`SPEC-V`, `AC-TUI-01`,
    `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (`PARTIAL`, 241 строка).
- Документ дефекта `doc/ai/bugs/0053.tui-redaction-policy-set-no-value.md`
  дополнен ссылками на `REQ-TUI-037`, `RS-0014` и `PLAN-0083`;
  обновлены `TODO.md`, `doc/ai/plans/README.md`, индекс.
- Воспроизведение `BUG-0053` (unit overlay, лог
  `build/bugs/0053/repro.log`): bare `set` возвращает `value is required`,
  completion после `policy set ` пуст; лист
  `config:redaction.policy` и `pkg/menu` работают.
- Проверки: `make trace-check` PASS (241 rows: PASS=233, PARTIAL=1,
  PROC=7); `git diff --check` PASS; `make index` обновлён. Реализация
  фикса не начата (ждёт утверждения PLAN-0083). Push не выполнялся
  (`D-07`); чужие правки дерева не затрагивались.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По указанию Автора «Удали все legacy. Они только путают» (ADR-0032,
  `D-120`) удалены legacy-механизмы redaction: ключ/поле/дерево/алиас
  `redaction.disable` (единственный конфиг — `redaction.policy:
  ask|mask|send`, default `ask`; старый ключ — unknown-key warning,
  в strict-config ошибка); алиас стиля `format` (только
  `placeholder|surrogate`); двойное поведение `Mask`/`MaskForProvider`
  (единый безопасный explicit+кандидаты с исключениями рабочего
  контекста; безусловный legacy-`maskLocked` и неиспользуемые
  `maskRequest`/`maskMessageProvider`/`maskJSON` удалены); preview при
  `send` показывает только explicit-маскировку.
- Обновлены `internal/redact`, `internal/core`, `internal/config`
  (валидация/дерево/`docs_gen`), CLI/TUI (`status|policy|reset|preview`,
  предупреждения/аудит, `doctor`/`diag`), руководства RU/EN, FAQ,
  FEATURES (+PDF), man/help, скрипты tmux/PTY, реестры
  (`CONFIG-SURFACE`, `TUI-CHECKS`, SKILL), SPEC-F/C/B/D/Q/T и трассировка,
  тесты (`TestLegacyRedactionKeysRemoved`, обновление конфиг/CLI/TUI/e2e).
- Проверки: `make check` (в чистом worktree без чужих артефактов),
  `make test-race`, `make trace-check`, `make confdocs-check`,
  `make config-matrix-check`, `make commands-check`, `make man-check`,
  `make docs-i18n-check`, `make glossary-check`, tmux/PTY PASS. Push не
  выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По предложению Автора оформлен проектный скил работы с браузерами через
  MCP: `.agents/skills/we-browser-mcp/SKILL.md` — когда применять,
  предусловия и быстрая проверка (`we config mcp list/probe`,
  `we doctor --probe-mcp`), дисплеи (`DISPLAY=:0` — видимый сеанс
  пользователя, `:77…:168`/Xvfb — невидимые окна автотестов), три
  сценария (A: `DISPLAY=:0 chromium "<url>"` в запущенный экземпляр —
  «Opening in existing browser session»; B: запуск с
  `--remote-debugging-port=<порт>` + attach `we-mcp-chromium --port`;
  C: headless через `we config mcp call`), 9 инструментов и лимиты,
  грабли (EOF закрывает запущенный сервером браузер, занятый профиль,
  Chrome 136+ `--user-data-dir`, placeholder-ы redaction в аргументах,
  домен-опечатка, недоверенный контент страниц), безопасность, чек-лист,
  ссылки на руководство/README/PLAN-0082/ADR-0031.
- Проверка: `./bin/we ext lint .agents/skills/we-browser-mcp` —
  `skill ok: we-browser-mcp`; запись в PLAN-0082 (журнал) и STATE.
  Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По указанию Автора «приступай» выполнен PLAN-0083 (S0–S2, S4, S5 для
  BUG-0053; остаток класса — `DISC-12..17`).
- BUG-0053 ИСПРАВЛЕН в `internal/tui/config_menu.go`: `/config redaction
  policy set` без значения открывает интерактивный выбор `ask|mask|send`
  (`pkg/menu`, TAB/Shift+Tab/Up/Down/Enter/Esc), затем выбор области
  `session|project|global`; запись только после подтверждения области;
  явные формы `policy set <value> [scope]` сохранены; completion после
  `policy set ` предлагает значения, после значения — области; preview
  без текста открывает ввод; в line-режиме работают `tab`/`shift+tab`/
  `enter` при редактировании; ложные TUI-подсказки `--json` у
  redaction status/preview удалены (CLI `--json` сохранён).
- Тесты: `internal/tui/discoverability_test.go`
  (`TestConfigRedactionPolicySetInteractive`, `...CancelNoWrite`,
  `...Completion`, `...LineMode`, `TestTUICompletionPathsNoDeadEnds`);
  обновлены `config_menu_test.go`, `command_registry_test.go`,
  `setup_test.go`; tmux `UI-061` (`scripts/tui-tmux-test.py`,
  `TUI-CHECKS.tsv`), SKILL `we-tui-testing` (`REQ-TUI-001..037`,
  `UI-001..061`); протокол `doc/ai/qa/0036.tui-discoverability.md`;
  матрица `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv` (redaction PASS,
  `DISC-12..17` OPEN); документация manual RU/EN и FAQ.
- Проверки: `make check` PASS (`we 0.0.1+45f690e`, tmux 52/52 с `UI-061`,
  лог `build/bugs/0053/check.log`), `go test ./internal/tui
  ./internal/config ./internal/cmd -count=1` PASS, `make trace-check`
  PASS (241 rows: PASS=233, PARTIAL=1, PROC=7), `make index` обновлён.
  BUG-0053 — ИСПРАВЛЕН; `REQ-TUI-037` — `PARTIAL` из-за остатка
  `DISC-12..17`; PLAN-0083 — В РАБОТЕ. Push не выполнялся (`D-07`);
  чужие правки дерева не включались.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По указанию Автора («Оформи ADR и план по реализации. Реализуй. Эталон
  пока pi/opencode. Контракт можно менять»; «BUG тоже оформи. Закроешь,
  когда разработаешь план/ADR») оформлены ADR-0033/`D-121` и PLAN-0084
  (`WE-0087`), реализованы S0–S3 (BUG-0055 ИСПРАВЛЕН): `max-steps` —
  мягкая контрольная точка шагов, продуктивное окно автоматически
  продолжается следующим окном с инструментами; жёсткие пределы —
  ресурсные бюджеты (`session-max-tokens/cost/duration`), progress stall,
  ошибка провайдера после ретраев и отмена пользователем.
- Ядро/наблюдаемость: `core.Outcome`/`FinishReason` (маскированная ошибка
  и счётчики steps/windows/tool_calls/retries/compactions/
  token_continuations/duration_ms) в `Result`, `EventStepCheckpoint`/
  `step_checkpoint`, `agent_settled`; `core` больше не классифицирует
  ошибки провайдера строками — `llm.IsContextOverflow`/`IsUsageLimit`/
  `streamError` на границе `internal/llm`.
- Сессия/фронтенды: `session.CustomRunOutcome` (`run-outcome`,
  `SetRunOutcome`/`RunOutcome`); TUI/CLI/RPC сохраняют `Outcome` на
  успехе и ошибке/отмене; TUI показывает `step_checkpoint` служебным
  статусом, JSON `done`/`error` содержит `outcome`.
- Тесты: `TestRun_StepCheckpointSurvivesManyProductiveSteps` (250
  продуктивных шагов при `MaxSteps=100` → `completed`, windows=3, 2
  checkpoint), `TestRun_StepCheckpointContinuesWithoutFinalization`,
  `TestRun_MaxStepsPreservesUsage`,
  `TestRun_MaxStepsCheckpointAutoContinuesProductiveTask`,
  `TestRun_ProviderErrorOutcome`, `TestRun_UserAbortedOutcome`,
  `TestRunOutcomeEventsAndCounters`, `TestSessionRunOutcomeRoundTrip`,
  `TestApplyExecResultRecordsRunOutcome`,
  `TestStepCheckpointEventShowsServiceStatus`, `TestIsContextOverflow`,
  `Test_Main_RunStepCheckpointAutoContinuesAndSavesSession`; обновлены
  `loop_test.go`, `run_test.go`, `run_json_test.go`.
- Документы: `REQ-SEC-038`, `REQ-LLM-010`, `SPEC-T` §2.1.7, `SPEC-D`
  §5.6, `SPEC-A` `REQ-ARCH-006`, manual RU/EN, `TRACE-MAP.tsv`/`TRACE.tsv`
  (241 rows), `EVIDENCE.tsv`, ADR/планы README, `D-121`, `STATE`, `TODO`,
  BUG-0055 (ИСПРАВЛЕН), протокол QA `0037.agent-run-controller.md`.
- Проверки: `go test ./internal/core ./internal/llm ./internal/session
  ./internal/cmd ./internal/tui -count=1` PASS; `-race` core/llm/session
  PASS; `make check` PASS (`we 0.0.1+9ebfa10`, tmux 52/52, лог
  `build/bugs/0055/check.log`); `make index`/`trace-check`/
  `blanklines-check` PASS. Коммит `e5557c8`; push не выполнялся
  (`D-07`); чужие правки дерева не включались.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По сообщению Автора «Выбор в меню мастера попадает в историю чата»
  заведён и исправлен BUG-0056 (P1): общая история ввода редактора TUI
  (`s.hist`, `Up/Down`) не отделялась от ответов переходных модальных
  режимов. Ответы мастера `/config models` (включая выбор из меню `Tab` и
  скрытый `api-key`), energy-мастера, trust-вопроса и навигационные
  строки line-режима записывались в историю чата, а `Up` в вопросе мастера
  подставлял строку чата; скрытый секрет можно было вызвать в обычном
  поле ввода.
- Код: `internal/tui/editor.go` — предикат `inputHistoryDisabled()`
  (wizard/energy/trustPrompt/trustMenu/cfgMenu/modelMenu/picker/
  pendingApproval/pendingRedaction/search/observing/dialog), проверка в
  `recordHistory`, `historyPrevious`, `historyNext`;
  `internal/tui/tui.go` (`runLineLoop`) передаёт `nil` вместо общего
  `cliui.History` для модальных промптов. Уточнён `SPEC-T` §2.1.4
  (история ввода — только сообщения/команды чата).
- Регресс: `internal/tui/input_history_test.go`
  (`TestWizardAnswersNotInChatHistory`, `TestTrustPromptAnswerNotInChatHistory`,
  `TestEnergyWizardAnswerNotInChatHistory`, `TestModalInputHistoryDisabled`);
  до фикса FAIL (`build/bugs/0056/repro.log`), после PASS
  (`build/bugs/0056/after.log`); `go test ./internal/tui -count=1` PASS.
- Проверки: `make check` PASS (`we 0.0.1+d0373cb`, tmux 52/52,
  `blanklines-check` PASS, лог `build/bugs/0056/check.log`); живой tmux
  80x24 (`tmux-after-cancel-up.txt`, `tmux-normal-up.txt`) и PTY
  line-режим (`line-pty.log`) подтверждают, что `Up` после мастера
  возвращает команду чата, а не ответ мастера. Документ
  `doc/ai/bugs/0056.tui-wizard-answers-in-chat-history.md`; часть диффа
  (`tui.go`, `SPEC-T`) вошла в параллельный коммит `e5557c8`. Push не
  выполнялся (`D-07`).
## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По указанию Автора проведено исследование вывода `pi` 1.8.0 и `we`
  0.0.1+f1042a9 на одинаковых агентских задачах в tmux 80x24/100x60
  (`fullscreen`/`regular`, plain/ANSI/`NO_COLOR`, error-сценарий,
  mock-LLM, CLI `-p`/`--mode json`). Артефакты —
  `build/research/0017-output-tmux/`; результаты —
  `doc/ai/research/0017.pi-we-output-tmux.md` (вместе с концептуальной
  основой `doc/ai/research/0016.tui-output-verbosity.md`, включённой
  как есть).
- Ключевые находки: `we` теряет thinking после `EventTurnEnd`
  (`streamThinking` очищается, в истории блока нет; `Ctrl+T` нечего
  раскрывать), промежуточный текст ассистента получает `Assistant:` как
  финальный ответ, tool-шапка печатает сырой JSON (включая весь
  `write.content` с `\n`), `regular`-режим перерисовывает кадр в пределах
  экрана (24 строки финального захвата против 57 строк полного
  scrollback у `pi`). Сильная сторона `we` — явные маркеры категорий в
  plain/`NO_COLOR` — сохранена.
- Оформлены ADR-0035 (`D-123`, статус ПРЕДЛОЖЕНО), PLAN-0086 (`WE-0088`,
  черновик; S0 выполнен), обновлены реестры ADR/планов/решений и
  `.agents/skills/we-tui-testing/SKILL.md` (`REQ-TUI-001..039`).
- SPEC: уточнены `REQ-TUI-023` (типизированные блоки/постоянный
  thinking/`Assistant:` только финал/маркеры), добавлены `REQ-TUI-038`
  (типизированный упорядоченный транскрипт, per-tool рендерер,
  append-only `regular`) и `REQ-TUI-039` (политика `output.*`,
  уровни/override, `hide-thinking-block`), обновлены `SPEC-T`
  §2.1.1/2.1.3/5.10/6, `SPEC-B` §2, `SPEC-Q` `AC-TUI-01`, `SPEC-H`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (243 rows: `REQ-TUI-023` PARTIAL,
  `REQ-TUI-038/039` PLANNED), `EVIDENCE.tsv`.
- Проверки: `make trace-check` PASS, `make blanklines-check` PASS,
  `make glossary-check` PASS, `make docs-i18n-check` PASS,
  `make commands-check` PASS, `make confdocs-check` PASS,
  `bash scripts/check-scaffold.sh .` PASS, `make parity` PASS,
  `make debt-check` PASS. Реализация S1–S5 PLAN-0086 не начата (ждёт
  утверждения ADR-0035); push не выполнялся (`D-07`); чужие правки
  дерева не включались.
## 2026-12-21 [Пн] (AI-ассистент) <agent>

- Автор утвердил заключения по всем открытым вопросам PLAN-0086
  («Заключения принимаются!»): ADR-0035/`D-123` и PLAN-0086 переведены в
  статус ПРИНЯТО/УТВЕРЖДЁН.
- Зафиксированы решения Автора: дефолты `output.level: normal`,
  `timings` `steps+tools`, `preview-lines: 8`, `thinking-lines: 4`,
  `expand-all: false`; секция/ключи `output.*`; `hide-thinking-block`
  остаётся pi-совместимым ключом с маркером `thinking: hidden (Ctrl+T to
  show)`; S1 — глобальные `Ctrl+T`/`Ctrl+O` + `expand-all`, per-block
  раскрытие — S2; тайминги: `normal` — итоговая строка-конспект + tool,
  per-step — `verbose`/`debug`/`timings: full`; `regular` — append-only
  полные тела thinking/tool без preview-обрезки (кроме `quiet`/`hidden`),
  `Ctrl+T`/`Ctrl+O` не перерисовывают напечатанное; приоритет S1–S3 до
  S4/PLAN-0085; tool-детализация read/write/edit/bash с превью и
  `Ctrl+O`; промежуточный текст — muted markdown без отдельной метки.
- Обновлены ADR-0035 (§3.2.2, §3.3, §3.5), PLAN-0086 (§4, §6),
  `DECISIONS.md` (`D-123`), реестры ADR/планов, `SPEC.md`/`SPEC-T`/
  `SPEC-B` под утверждённую семантику. S1–S5 не начаты; старт S1 — по
  команде Автора. Push не выполнялся (`D-07`).

## Сессия 2026-12-26: PLAN-0085 — команды верхнего уровня по файлам (ADR-0034, `D-122`)

- Реализован ADR-0034: восемь команд верхнего уровня `config|models|keys|
  mcp|permissions|trust|auth|redaction` (CLI `we <cmd>`, TUI `/<cmd>`),
  грамматика без глаголов `get`/`set`: `<cmd> <path>` (чтение),
  `<cmd> <path> <value>` (запись), `<cmd> unset <path>` (сброс), `<TAB>` —
  подсказка/цикл значений; операции веток переехали в команды; старые
  формы (`we config <ветка>`, `<ветка>:<путь>`, `get`/`set`, `/config
  models`, `/config config`) — ошибка с подсказкой, без исполнения.
- Код: `internal/cmd/config_files.go` (диспетчер `fileCommandApp`,
  `configGetValue`/`configSetValue`/`configUnsetValue` в `config_kv.go`),
  `config.go` (config.yaml + хост-операции), `cmd.go` (applets),
  `help.go` (help-спеки переименованы в команды), `internal/tui`:
  `handleFileCommand` + `completeFileArgs`/`completeRedactionArgs`,
  реестр команд (`/config`, `/models`, `/keys`, `/mcp`, `/permissions`,
  `/trust`, `/auth`, `/redaction`), подсказки/highlight, approval-help.
- Тесты/сценарии приведены к новой грамматике: `internal/cmd`,
  `internal/tui` (включая golden `help-80x24`/`autocomplete-80x24`),
  `e2e/cases_test.go`, `scripts/tui-tmux-test.py` (52/52),
  `tui-pty-check`, `cli-pty-check`.
- Документы: man RU/EN, руководства RU/EN — механическая замена форм;
  остаётся ручная вычитка формулировок (остаток зафиксирован в плане
  0085). `RS-0016` (`doc/ai/research/0016.tui-output-verbosity.md`) (категории вывода,
  «шумность», тайминги) — в дереве.
- Гейты: `make check` PASS (we 0.0.1+ec7486c). Push не выполнялся (`D-07`).

## Сессия 2026-12-21: PLAN-0086 — упорядоченный типизированный вывод TUI (REQ-TUI-038/039)

- Реализованы S1–S5 `PLAN-0086` (`doc/ai/plans/0086.plan-transcript-output.md`) по ADR-0035/`D-123`:
  - `internal/tui/transcript.go`: типизированная модель элементов
    (`user/thinking/tool/assistant/service`), хронологический порядок,
    thinking сохраняется после `turn_end` (маркер `thinking:`, голова
    `thinking-lines`, подсказка `Ctrl+T`, скрытый режим
    `thinking: hidden (Ctrl+T to show)`), промежуточный текст muted в
    `Intermediate:` без `Assistant:`, `Assistant:` только финал;
  - per-tool рендереры (`read/write/edit/bash/grep/find/ls/mcp/agent` +
    generic fallback): сводка вызова, превью `preview-lines`, `Ctrl+O`,
    ошибки с причиной/`exit code`, человекочитаемое время (`ms`/`s`/`m SSs`),
    сырой JSON не в шапке;
  - `internal/tui/regular.go`: `regular` печатает транскрипт append-only в
    нативный scrollback (полные тела thinking/tool, `quiet`/`hidden` —
    маркер, `Ctrl+T`/`Ctrl+O` не перерисовывают напечатанное);
  - `internal/config`: секция `output` (7 ключей), fail-closed валидация,
    дефолты `normal`/`inherit`/`steps+tools`/8/4/false, env/aliases,
    legacy `hide-thinking-block` совместимость, дерево `/config` и команды
    `we config output.*`/`/config output.*`;
  - `internal/core`: аддитивные `EventTurnEnd.HasToolCalls/Final` и поля
    extension `turn_end`;
  - уровни `quiet|normal|verbose|debug`, override, `timings`, `expand-all`,
    live-применение, per-step строки verbose/debug/full, конспект
    `steps: N · time: Xs`.
- Тесты: `internal/tui/transcript_output_test.go`, `internal/config/output_test.go`,
  `internal/core/turn_event_test.go`, `internal/cmd/config_output_test.go`;
  tmux `UI-062` (normal preview/`Ctrl+O`/per-tool), `UI-063` (regular
  append-only scrollback >24 строк), обновлены счётчики дерева `/config`
  (68→69 из-за секции `output`) в unit/PTY/tmux.
- Документы: руководства RU/EN (раздел о выводе/категориях/`Ctrl+T`/`Ctrl+O`/
  `output.*`), man `we-tui.1`/`we-tui.ru.1`, `TRACE-MAP/TRACE` и `EVIDENCE`
  (`REQ-TUI-023/038/039` → PASS), PLAN-0086 и реестр планов, протокол
  `doc/ai/qa/0038.transcript-output.md`, `.agents/skills/we-tui-testing`.
- Гейты: `make check` PASS (54 tmux-чека, PTY, confdocs/commands/docs-i18n/
  glossary/parity/debt/trace/arch/blanklines/sast/secdev/safe-go/fuzz),
  `make test-race` PASS. Push выполнен по явному указанию Автора.


## Сессия 2026-12-21 (продолжение `20261221-103`): ручная вычитка документации после ADR-0034

- Сессия `20261221-103` прервалась после механической замены форм команд
  (PLAN-0085); ручная вычитка формулировок доведена до конца.
- Руководства RU/EN: устранены остатки `we config models:default-model`,
  `we config get/set/unset`, `config:*`/`models:*` путей, старые описания
  дерева `/config`, дублирующая строка таблицы команд в EN, неточный
  рабочий контекст redaction (`permission-mode`/`redaction.*`).
- FAQ.md, FEATURES.md (+ `FEATURES.pdf`), README.md/README.en.md,
  IDEA.md (+ `IDEA.pdf`): команды по файлам, грамматика
  `<команда> <путь> [<значение>]`/`unset <путь>`, актуальные примеры.
- Man RU/EN: `we-config` переписан под восемь команд и новую грамматику,
  обновлены `we`, `we-tui`, `we-run`; `doc/manual/extensions.{ru,en}.md`,
  README браузерных расширений, `doc/ARCHITECTURE.md`, проектные скилы
  (`we-tui-testing`, `we-browser-mcp`) приведены к каноническим командам.
- SPEC синхронизирован с ADR-0034 (остатки в `SPEC`, `SPEC-B/C/D/F/H/Q/T/V`),
  `TRACE-MAP.tsv`/`TRACE.tsv` пересобраны (`make trace`, 243 rows).
- Справка CLI и пользовательские сообщения: `internal/cmd/help.go`
  (config/unset/show/validate/redaction/tui), метки ошибок веток и TUI
  переведены на канонические `we <команда>`/`/<команда>`; тест
  `Test_Main_RunMissingSetupHints` обновлён на `we models`.
- Проверки: `make check` PASS (we 0.0.1+8a1d653, 54 tmux-чека, PTY,
  e2e, fuzz, trace/commands/docs-i18n/glossary/blanklines/sast/secdev/
  safe-go), `make test-race` PASS, `make index` обновлён. Push не
  выполнялся (`D-07`).


## 2026-12-21 [Пн] (AI-ассистент) ADR-0036: LSP в `we` отложен

- Обсуждение с Автором (LSP: клиент в ядре vs расширение; рантайм —
  Go-процесс vs Lua): полезная доля LSP для лёгкого клиента узка
  (диагностики в петле + навигация), языковые серверы — сторонние
  тулчейны вне сборки `we`, подсистема несоразмерна ценности; паритет не
  требует (у `pi` встроенного LSP нет). Указание Автора: «LSP не для
  легких клиентов как we. Пока откладываем».
- `doc/ai/adr/0036-lsp-deferred.md` (ПРИНЯТО, реализации нет):
  альтернативы A–D (клиент в ядре / расширение Lua-Go-Python / оставить
  как есть / встроить сервер), решение — LSP не реализуется; не
  создаются `internal/lsp`, `lsp.yaml`, `we lsp`/`/lsp`, `lsp_*`, хуки
  диагностик; внешний процесс/MCP допустим без изменений ядра; разрыв
  `FEATURES.md` — осознанный; условие пересмотра — запрос Автора или
  подтверждённый спрос (`IDEA` → `SPEC` → ADR → план → тесты → код).
- Записи: `D-124` (`doc/ai/quality/DECISIONS.md`), реестр
  `doc/ai/adr/README.md` (строка ADR-0036), `doc/ai/STATE.md`.
- SPEC/IDEA/код/тесты/`TRACE-MAP.tsv`/`pkg/EXTERNAL.md` — без изменений
  (нормативных требований решение не создаёт, зависимостей не добавляет).
- Проверки: `make check` PASS; коммит в `develop`; push не выполнялся
  (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По сообщению Автора «Нашел BUG. Если во время работы Агента я
  прокручиваю область вывода (колесом мыши), то вижу сбои на полосе
  прокрутки» заведён и исправлен BUG-0057 (P2, `internal/tui`).
  Первопричина: в `renderRawAt` строка индикатора
  `↓ Jump to latest message · Ctrl+End` печаталась с ранним `continue`
  и не получала ячейку полосы (`│`/`┃`), а геометрия бегунка считалась
  по `visible-1` строкам (`viewForBar`) — при первой прокрутке вверх
  бегунок терял строку и сдвигался, трек обрывался на строку выше, а
  drag по треку (`jumpScrollbar`) был смещён на строку.
- Эталон pi 1.10.0 (`pi-tui/dist/layout.js` `paintScrollbar`,
  `tui-alt-screen.js` `compositeScrollToEndIndicator`): полоса красится
  по всей высоте области транскрипта, включая строку индикатора, метка
  центрируется левее столбца полосы. Подтверждено кадром
  `build/bugs/0057/pi-scrolled-80x24.txt`.
- Код: `internal/tui/tui.go` (`renderRawAt`) — строка индикатора
  проходит общий путь добавления ячейки полосы, метка центрируется в
  `cols-1` ячейках (иначе `cols`) и обрезается по этой ширине,
  `barView = visible`, `viewForBar` удалён.
- Регресс: `internal/tui/scrollbar_jump_test.go`
  (`TestScrollbarKeepsJumpIndicatorRow`,
  `TestScrollbarJumpIndicatorNarrowColumn`) — до фикса FAIL
  (`build/bugs/0057/repro.log`), после PASS
  (`build/bugs/0057/after.log`); golden
  `internal/tui/testdata/golden/scrolled-80x24.txt` перегенерирован
  (`UPDATE_GOLDEN=1`): старая запись кодировала дефект, диф — 2 строки
  бегунка и ячейка полосы в строке индикатора; tmux `UI-007` расширен
  на все 19 строк при прокрутке (`scripts/tui-tmux-test.py`,
  `doc/ai/qa/TUI-CHECKS.tsv`).
- SPEC: `REQ-TUI-007` (`SPEC.md`) и `SPEC-T` §2.1.3 — полоса охватывает
  всю высоту области транскрипта, включая строку индикатора; метка не
  вытесняет столбец полосы. Документы:
  `doc/ai/bugs/0057.tui-scrollbar-jump-row-gap.md`,
  `doc/ai/qa/0039.tui-scrollbar-jump-row.md`, `doc/ai/STATE.md`.
- Проверки: `go test ./internal/tui -count=1` PASS; tmux
  `ok (54 checks)` (`build/tui-tmux/`, `UI-007` PASS); `make check` PASS
  (`build/bugs/0057/check.log`); `blanklines-check` PASS. Остаток:
  формула бегунка отличается от pi (минимум 1 строка/floor vs минимум
  2/`round`) — отдельной задачей по решению Автора. Push не выполнялся
  (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) Контрастность всех встроенных тем — `REQ-TUI-040` (`D-125`)

- Указание Автора: нужен тест на контрастность ВСЕХ встроенных цветовых
  тем, чтобы исключить темы с близкими цветами фона и тона; контрастность
  тем — требование спецификации, тест — проверка его выполнения.
- SPEC: `REQ-TUI-040 (MUST)` (SPEC/SPEC-T, `AC-TUI-01/02` в SPEC-Q,
  `SPEC-H`): 14 встроенных тем, каждый семантический токен `Theme` —
  контраст ≥3.0 на эффективном фоне (`background` или тёмный `16,16,16`),
  `rule` ≥4.5, пары «текст/фон» и составные токены с собственным фоном —
  ≥3.0; пустые значения запрещены, кроме `intermediateBg`; автотест
  обязан обходить все темы и все поля `Theme`.
- Тест: `TestThemeContrastAllBuiltins` переписан (256/truecolor SGR,
  reflect-обход всех строковых полей `Theme`, пары «текст/фон»:
  user/assistant/intermediate/custom, toolPending/Success, toolError,
  selectedItem).
- Фиксы данных тем: `light` — `toolTitle` 25;1, `toolPendingBg` 253,
  `toolSuccessBg` 194, `toolErrorBg` 224, `syntaxKeyword` 127,
  `syntaxString` 28, `syntaxNumber` 130; gost/green-unix/one-dark —
  `toolSuccessBg` 48;5;236.
- Документы: SKILL `we-tui-testing` (`REQ-TUI-001..040`), протокол
  `doc/ai/qa/0040.theme-contrast.md`, `TRACE-MAP.tsv`/`TRACE.tsv`
  (244 rows), `EVIDENCE.tsv`, `D-125`, `STATE`.
- Гейты: `go test ./internal/tui -count=1` PASS, `go test -race
  ./internal/tui -run TestTheme -count=1` PASS, `make check` PASS
  (`we 0.0.1+9edd1e2`). Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По указанию Автора «Реализуй план совершенствования бегунка. Оформи
  как BUG и как короткое требование спецификации» заведён и исправлен
  BUG-0058 (P3, `internal/tui`): размер бегунка полосы прокрутки
  считался `view*view/total` целочисленным делением (floor) с минимумом 1
  строка, смещение — тоже floor. На длинном транскрипте бегунок
  вырождался в одну клетку (плохо видно, трудно попасть мышью) и
  систематически стоял на строку выше реальной пропорции. Эталон pi
  1.10.0 (`getScrollbarGeometry`): `round(view²/total)` с минимумом
  `min(2, view)` строк и `round` для смещения.
- Код: `internal/tui/layout.go` — `roundDiv` (half up, как `Math.round`
  для неотрицательных) и `scrollbarGlyph` (минимум `min(2, view)`,
  размер/смещение через `roundDiv`). `jumpScrollbar`, режимы
  `auto/always/hidden`, follow-end (BUG-0052) и строка индикатора
  перехода (BUG-0057) не менялись.
- SPEC: добавлено короткое требование `REQ-TUI-041 (MUST)` в `SPEC.md`
  и формула бегунка в `SPEC-T` §2.1.3; диапазоны `REQ-TUI-001..041`
  синхронизированы (`SPEC-T`, `SPEC-Q` `AC-TUI-01`, `SPEC-H`,
  SKILL `we-tui-testing`), `TRACE-MAP.tsv`/`TRACE.tsv` пересобраны
  (`make trace`, 245 rows, `REQ-TUI-041` — PASS).
- Регресс: `internal/tui/scrollbar_thumb_test.go`
  (`TestScrollbarThumbGeometryPiParity` — 11 кейсов,
  `TestScrollbarThumbContiguous`, `TestScrollbarThumbGlyphWidth`); до
  фикса FAIL (`build/bugs/0058/repro.log`), после PASS
  (`build/bugs/0058/after.log`); golden `scrolled-80x24` не изменился
  (view=19, total=30 → 12 строк в обеих формулах).
- Документы: `doc/ai/bugs/0058.tui-scrollbar-thumb-geometry.md`, протокол
  `doc/ai/qa/0041.tui-scrollbar-thumb-geometry.md`; в BUG-0057 закрыт
  остаток §7.3/§9; `TUI-CHECKS.tsv` `UI-007` дополнен ожиданием
  геометрии бегунка; `STATE`.
- Проверки: `go test ./internal/tui -count=1` PASS; tmux
  `ok (54 checks)` (`build/tui-tmux/`); `make check` PASS
  (`we 0.0.1+4c82bcf`, лог `build/bugs/0058/check.log`). Push не
  выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По сообщению Автора «BUG: FEATRURES.pdf - обрезана таблица, не влезает
  на страницу» заведён и исправлен BUG-0059 (P2, инструмент/документ):
  в `FEATURES.pdf` широкие таблицы 7.1–7.4 и раздела 8 выходили за правый
  край страницы (до `xMax=600.28pt` при полосе до `547.09pt`, 818 боксов
  правее полосы) — последние колонки обрезались.
- Причина: `tools/build_idea_pdf.py` (CSS `table`) — WeasyPrint 62.3 в
  auto-layout таблиц не ужимает колонки с неразрывными `<code>`-токенами
  (`config|models|...`, `~/.config/opencode/...`, `enable_telemetry=false`),
  при процентных `<col width>` таблица уходит за полосу набора.
- Фикс: `mark_wide_tables()` помечает широкие таблицы классом `wide`
  (>=5 колонок или 4 колонки с `<code>`-токеном > 24 символов); CSS
  `table.wide` — кегль 8pt, компактные паддинги, `overflow-wrap: anywhere`
  в ячейках и `word-break: break-all` для `<code>` ячеек. Обычные таблицы
  и `IDEA.pdf` не затронуты (IDEA.pdf: текст/раскладка без изменений).
- Гейт: `scripts/check-scaffold.sh` — `pdf_layout_check()` проверяет слова
  за правым полем (A4, 17 мм) в `FEATURES.pdf` и `IDEA.pdf` через
  `pdftotext -bbox` (SKIP без утилиты); на старом PDF FAIL 52.6pt.
- Документы: `doc/ai/bugs/0059.pdf-features-table-overflow.md`, протокол
  `doc/ai/qa/0042.pdf-features-table-overflow.md`; `FEATURES.pdf`
  пересобран (19 страниц, `FEATURES-SHA256` совпадает), `STATE`.
- Проверки: `make features-pdf`, `scripts/check-scaffold.sh` (layout ok),
  `make check` PASS (лог `build/bugs/0059/check.log`). Push и merge в
  `main` — по явному указанию Автора.

## 2026-12-21 [Пн] (AI-ассистент) <agent>

- По запросу Автора добавлены цели `Makefile` `install`, `uninstall` и
  вспомогательная `root-check`: проверка UID (`id -u` = 0), при не-root
  завершение с ошибкой до любых изменений (проверка дублируется в начале
  рецептов `install`/`uninstall`).
- Раскладка установки (FHS): `PREFIX ?= /usr/local` (переопределяется,
  поддерживается `DESTDIR`); `bin/we` и внешние MCP-серверы
  `we-mcp-firefox`/`we-mcp-chromium` → `bin`; расширения `extensions/*` →
  `share/we/extensions`; скилы `.agents/skills/*` → `share/we/skills`;
  man-страницы `doc/man/*.1` → `share/man/man1`; markdown-документация
  (README RU/EN, FAQ, FEATURES, IDEA, LICENSE, `doc/manual/*.md`) →
  `share/doc/we` и `share/doc/we/manual`. `install` зависит от `build`,
  `build-mcp-firefox`, `build-mcp-chromium`; `uninstall` удаляет только
  установленные файлы/каталоги и пустые `share/we`/`share/doc/we`.
- Документация RU+EN: краткая заметка о `sudo make install`/`uninstall`
  в `README.md`, `README.en.md`, `doc/manual/manual.ru.md`,
  `doc/manual/manual.en.md`; `D-18` (zero-config) не меняется — установка
  остаётся необязательной.
- Проверки: `make root-check` и `make install` без root — ошибка (uid
  1000); с подменённым `id` и `DESTDIR=<stage>` — `make install` и
  `make uninstall` PASS (состав установленных файлов проверен, после
  uninstall остались только пустые системные каталоги);
  `docs-i18n-check`, `check-scaffold.sh`, `check-man.sh`,
  `glossary-check` — PASS.

## 2026-12-21 [Пн] (AI-ассистент) <agent> — разбор redaction (серьёзная первопричина)

- По указанию Автора проведён серьёзный разбор, а не «затыкание дыры».
  Обнаружена первопричина сбоя бенчмарка и реального «redaction не
  работает как надо»:
  - 0062 (doc/ai/bugs/0062.redaction-card-false-positive-float.md) —
    детектор CARD (internal/redact/patterns.go:33 + validLuhn)
    классифицирует float 4.666666666666667 (это 14/3) как номер
    карты: 15-значная дробная часть проходит Luhn, а у CARD нет ctxCheck
    (в отличие от DOMAIN). Регресс-тест
    internal/redact/false_positive_test.go добавлен и падает ДО
    (доказательство: go test ./internal/redact/ -run
    'Test_FloatNotMaskedAsCard|Test_CommonFloatsNotMasked' — FAIL).
- Цепочка сбоя: float в tool-выводе → ложный CARD → политика ask +
  неинтерактив (0060) → fail closed → run оборван. Сопутствующие:
  - 0060 — ask в неинтерактиве без run-уровня политики
    (internal/cmd/redaction_approver.go:18-22, redaction_gate.go:73);
  - 0061 — we redaction status показывает redaction: disabled
    при effective-policy: mask (internal/cmd/redaction.go:79).
- Проверка движка напрямую (Go-пробник, удалён после проверки):
  mask/send/ask работают; проблема — ложное срабатывание CARD и
  UX/наблюдаемость вокруг политик.
- Push — по указанию Автора (D-07). Исправления — отдельными задачами
  после триажа владельцем.

## 2026-12-21 [Пн] (AI-ассистент) <agent> — redaction PASSWORD и наблюдаемость

- По запросу Автора разобран механизм детекции PASSWORD и подтверждено,
  что ask-промпт не показывает найденные значения.
- PASSWORD (internal/redact/patterns.go:26) — keyword-основанный:
  password|passwd|pwd|pass|пароль + [:=] + значение 3+ симв., БЕЗ
  контентной проверки (в отличие от CARD/Luhn, INN). Демо через
  ScanCandidates (временный тест, удалён):
  "password: hunter2" -> PASSWORD="hunter2";
  "passwd = s3cret-pass" -> PASSWORD="s3cret-pass";
  "pwd: abc123" -> PASSWORD="abc123";
  "пароль: секрет" -> PASSWORD="секрет";
  "pwd = getcwd()" -> PASSWORD="getcwd()" (ложное срабатывание на shell pwd);
  "pass = 1" и "password: " -> кандидатов нет.
- Заведён BUG-0063 (doc/ai/bugs/0063.redaction-ask-prompt-hides-values.md):
  RedactionCandidateSummary{Kind, Count} (interface.go:252-256,
  redaction_gate.go:139-161) сознательно отбрасывает значение; CLI
  (redaction_approver.go) и TUI (redaction_prompt.go) показывают только
  "PASSWORD x1, CARD x2", а не что именно найдено. Требуется маскированное
  preview (например "h***2") без отправки raw-значения в логи/провайдера;
  изменение контракта RedactionRequest — через D-*/ADR.
- Push — по указанию Автора (D-07). Исправление — отдельной задачей.

## 2026-12-21 [Пн] (AI-ассистент) <agent> — BUG-0066: раздельная история ввода редактора

- По сообщению Автора («в редакторе для запросов LLM/Агенты была своя
  история, а для команд начинающихся с / - своя»): `BUG-0066`
  (`doc/ai/bugs/0066.tui-editor-history-split.md`).
- SPEC: `REQ-TUI-012` уточнён (две независимые ветви истории, выбор ветви
  по текущему вводу, без смешения), `SPEC-T` §2.1.4 и §3.1, `SPEC-C` §3;
  трассировка пересобрана (`make trace`: 246 rows), `TRACE-MAP.tsv`
  дополнен тестами.
- Код: `internal/tui/editor.go` — `historyStream`/`resetHistoryStream`/
  `historyBrowsing`/`setHistoryBuffer`, поля `cmdHist`/`cmdHistIdx`/
  `cmdDraft` (`internal/tui/tui.go`); `recordHistory` пишет в ветвь по
  виду строки, `historyPrevious`/`historyNext` листают ветвь по текущему
  вводу, смена ветви сбрасывает другую, при листании меню автодополнения
  не перехватывает `Up/Down`; line-режим — `cliui.LineHistory` +
  `cliui.SplitHistory` (`internal/cliui/history.go`), `runLineLoop`
  передаёт `NewSplitHistory(0)`.
- Тесты: `internal/tui/input_history_split_test.go` (4 теста),
  `internal/cliui/split_history_test.go` (5 тестов); обновлён
  `scripts/cli-pty-test.py` (`/` + `Up` для команды вместо пустого `Up`).
- Проверки: `go test ./internal/tui ./internal/cliui -count=1` PASS;
  `make cli-pty-check`, `make tui-pty-check`, `make tui-tmux-check` (54)
  PASS; `make check` — все гейты PASS, `go test ./...` FAIL только в
  `internal/redact` (незакоммиченный `false_positive_test.go` другого
  агента, BUG-0062); `make readme` обновлены README `internal/cliui`,
  `internal/tui`, `internal/llm`; протокол
  `doc/ai/qa/0044.editor-history-split.md`, артефакты
  `build/bugs/0066/`.
- Документация RU/EN: `doc/manual/manual.ru.md`, `manual.en.md` (раздельная
  история запросов и `/`-команд).
- Push не выполнялся (`D-07`); коммит в `develop` только своих файлов
  (STATE/TODO/AGENT-LOG и `doc/ai/index` оставлены в рабочем дереве из-за
  незакоммиченных правок другого агента).
## 2026-12-21 [Пн] (AI-ассистент) <agent> — BUG-0060/0061/0062/0063: наблюдаемость redaction и headless-управление

- По указанию Автора закрыты четыре открытых BUG серии redaction
  (`doc/ai/bugs/0060..0063`): `ADR-0037`, `D-126`, протокол
  `doc/ai/qa/0045.redaction-observability.md`.
- BUG-0061 (статус): `config.EffectiveRedactionPolicySource`; `we redaction
  status`/`--json` и `/redaction status` печатают `redaction: enabled`
  (движок включён всегда), `policy`, `effective-policy`,
  `effective-source: user|project|session`, `project-policy`; эффективная
  политика считается по workspace-конфигурации (`LoadWorkspace`).
- BUG-0060 (headless): `core.ErrRedactionNoApprover` — явная ошибка без
  вызова провайдера, с типами кандидатов и подсказкой `--redaction-policy
  mask|send` (вместо «cancelled by user»; `ErrRedactionCancelled` — только
  явная отмена); `we run --redaction-policy ask|mask|send` —
  запуск-локальное переопределение (`SetPolicy`), `send` с предупреждением,
  неверное значение — код 2, конфигурация не меняется; справка `we run`.
- BUG-0062 (float→CARD): `validNumericContext` (`ctxCheck` у CARD, INN,
  20-значного BANK) отклоняет digit-run в дробных/экспоненциальных/hex-
  литералах до контрольной суммы; `Test_FloatNotMaskedAsCard` ДО FAIL →
  ПОСЛЕ PASS.
- BUG-0063 (превью в ask): `redact.PreviewValue` (первый/последний символ,
  `***`), `RedactionCandidateSummary.Previews` (до 4 уникальных на тип),
  `core.FormatRedactionCandidate`, рендер в CLI/TUI (включая строку
  решения) и `previews` в RPC `redaction_ask`; сырые значения не пишутся в
  превью/транскрипт/аудит/логи.
- SPEC: `REQ-SEC-044` (числовые литералы), `REQ-SEC-050` (явная ошибка +
  превью), новый `REQ-SEC-051`, `AC-SEC-06`, `SPEC-C` §4.0a, `SPEC-D`
  §2.2/§2.4b, `SPEC-T` §5.3a, `SPEC-Q`, `TRACE-MAP.tsv`/`TRACE.tsv`
  (248 rows), ADR-0037 + README ADR, `D-126`.
- Документация RU/EN: `doc/manual/manual.{ru,en}.md` (статус, флаг, превью),
  `doc/man/we-run.{1,ru.1}`; README пакетов (`make readme`).
- Проверки: `go test ./...` PASS; `make check` PASS (все гейты, tmux 54/54),
  логи `build/bugs/0060-0063/`; push не выполнялся (`D-07`).
## 2026-12-21 [Пн] (AI-ассистент) <agent> — BUG-0063: остаток PASSWORD на выражениях кода

- По указанию Автора («закрой BUG-0063 (устрани, проверь, покрой регресс
  тестом)») закрыт остаток `BUG-0063` — ложное срабатывание PASSWORD на
  `pwd = getcwd()`.
- Воспроизведение (ДО, FAIL): `ScanCandidates("pwd = getcwd()")` →
  `PASSWORD="getcwd()"`; также `password = os.environ["APP_PASSWORD"]` →
  `PASSWORD="os.environ["`, `pwd=$PWD`, `password: ${DB_PASSWORD}`,
  `login = current_user()` и др.
- Исправление: `internal/redact/patterns.go` — `validCodeExpressionContext`
  (`ctxCheck` у `PASSWORD`/`SECRET`/`LOGIN`): отклоняет значения-выражения
  кода (скобки `()[]{}`, `$`, backtick) вне кавычек; regex понимает `:=`
  наравне с `:`/`=`; кавычки-литералы (`password: "p@ss(word)"`) и обычные
  литералы (`password: hunter2`) остаются кандидатами.
- Регресс-тесты: `internal/redact/false_positive_test.go`
  (`Test_CodeAssignmentNotPassword` — ДО FAIL/ПОСЛЕ PASS,
  `Test_PasswordLiteralStillDetected`), `internal/core/redaction_ask_test.go`
  (`TestRunRedactionAskIgnoresCodeAssignment` — ask не вызывается, запрос
  уходит провайдеру).
- Документы: BUG-0063 §5/§6/§9, ADR-0037 §2.6, `REQ-SEC-044`, `SPEC-C`
  §4.0a, `TRACE-MAP.tsv`/`TRACE.tsv` (248 rows), QA-0045 §5.
- Проверки: `go test ./...` PASS; `make check` PASS; артефакты
  `build/bugs/0060-0063/`; push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <agent> — аудит грамматики команд, BUG-0067, SPEC-W

- По указанию Автора («Откуда set? Мы собирались это выпилить…», «Если
  документация врёт — red flag. Стоп разработка») проведён аудит CLI+TUI
  на глаголы get/set и заведён BUG-0067
  (doc/ai/bugs/0067.command-grammar-set-verb-regression.md).
- Нормативная база: ADR-0034 §2.4/§2.4b (формы get/set не вводятся),
  D-122, SPEC-D §2.4c (путь/значение/unset).
- Найдено: CLI we redaction policy set <v> и TUI /redaction policy set
  принимаются и документированы; policy show тоже; TUI не принимает
  каноническую позиционную форму /redaction policy mask; completion
  предлагает show/set; manual RU/EN, help.go:466, SPEC.md:1052 (устаревшая
  /config redaction policy set) — врут. Гейты: commands-check видит
  только имена команд, config-matrix-check — структуру матрицы; тесты
  get/set покрывают только config/models.
- Не регресс: we auth set — операция auth по SPEC-D §2.4c/ADR-0034 §2.3.
- Создано нормативное приложение doc/SPEC/SPEC-W-command-map.md — карта
  команд/опций CLI+TUI в виде дерева (грамматика W-REQ-01..11, дерево CLI
  §3, дерево TUI §4, инварианты W-INV-01..04, контроль дрейфа §6);
  добавлено в индекс doc/SPEC/README.md, ссылки в SPEC.md (1.8, REQ-CFG-019)
  и SPEC-D §2.4c. Индекс пересобран (weidx).
- Проверки: commands-check, check-scaffold, check-docs-i18n, weidx check —
  PASS. Исправление 0067 (убрать set/show из redaction policy в CLI/TUI,
  обновить help/manual/man/тесты) — отдельной задачей после решения Автора.
- По предложению Автора («включить параметры в файлах, к которым они
  привязаны или имеют отношение `file:struct.attr - тип`») в SPEC-W
  добавлен нормативный раздел `W-BIND` (§5.1): привязка листьев всех 8
  файловых команд к Go-структурам в формате `<файл>:<Struct>.<Attr> —
  <тип>` (config.yaml, models.yaml, keybindings.yaml, mcp.yaml,
  permissions.yaml, trust.yaml, auth.yaml, redaction.yaml),
  `W-REQ-12`, `W-INV-05` и сверка через `reflect` в целевом гейте (§7).
  Проверки: commands-check PASS; таблицы выровнены (pipe-конфликты
  устранены). Push не выполнялся (D-07).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — технический долг по факту: TD-005..TD-027

- По указанию Автора «Оформи ВСЕ недоделанные плана, баги, исследования,
  аудиты как технический долг по факту. Будет закрывать поэтапно» реестр
  `doc/ai/debt/TECH-DEBT.md` приведён к фактическому состоянию: заведены
  `TD-005..TD-027` (23 активных, 4 ранее закрытых), сводка пересчитана
  `../ai-rnd/tools/debt_check.py --update` (структура/поля/даты — без
  находок DB-01/02/03/05).
- Состав: BUG-0067 (P1, В РАБОТЕ) и BUG-0050 (P2, ЗАБЛОКИРОВАН — нужно
  репро на стенде Автора); остатки закрытых багов — BUG-0065 §9.1/§10.2
  (вложенные JSON Schema), BUG-0066 §7.3 (лимит 100 TUI-истории + tmux),
  BUG-0046/0055 + PLAN-0084 S4 (sweep вспомогательных HTTP-клиентов,
  живой длинный прогон, частичный текст в `we run`), BUG-0054 §9
  (header-timeout retry + ошибки хода в JSONL), BUG-0037 §9 (word-aware
  перенос и ширина 80/79), BUG-0038/0056 §9 (tmux/PTY-сценарии),
  BUG-0059 §9 (переносы в PDF), BUG-0040 §9 (`/web on` в `Working`),
  BUG-0016 §9 (кэш пересборки длинного транскрипта).
- Планы: 0083 (P2, В РАБОТЕ — `DISC-12..17`), 0087 (P2, В РАБОТЕ —
  фазы 2–4), 0088 (P1, ОТКРЫТ — `internal/idx`/`we idx`/`idx`/`we idx mcp`,
  S1–S5), 0089 (P1, ОТКРЫТ — доступ других агентов к индексу), остатки
  0084 S4, 0078 §4 (представление субагентов), 0079 §10 (живой повтор и
  отчёт провайдеру).
- Аудиты: 0076 (P2, ЗАБЛОКИРОВАН — высокое CPU без воспроизведения),
  внутренний AUDIT-2026-12 — SAFE-GO ratchet 56 error-находок (P2;
  на 2026-12-21 сканирование даёт 53 error/271 warning), внешний аудит
  не проводился и дата квартального повтора не зафиксирована (P3,
  ЗАБЛОКИРОВАН решением Автора), AUDIT-0072 — статус «ОТКРЫТО» устарел
  (пробелы закрыты 0075/PLAN-0073; P4).
- Исследования: 0012 §8 (TUI-путь звукового уведомления не проверен
  tmux/PTY; громкость/приёмник PulseAudio, звуки error/субагентов,
  API-кандидаты без REQ/`D-*`), 0005 §6 (не проверялись живьём
  inline-изображения/LaTeX/Mermaid/OAuth-диалоги/Windows-WSL/медленный
  SSH; нет замеров длинных сессий).
- Границы: незавершённые вопросы, уже ведущиеся в `SPEC-I`
  (`OPEN-01/05/07/08/10/12/14/15/16/18`) и решениях `D-25`/`D-50`,
  в TD не дублировались (§5.7.1); TODO очищен от закрытых пунктов и
  ссылается на `TD-016/TD-018/TD-019`.
- Красный флаг (§5.7.5): ДА — активный долг 23 > 3 и заблокированные
  `TD-006`/`TD-022`/`TD-024`; новая функциональность не берётся, пока
  очередь не сокращена (закрытие поэтапно по FIFO `P1→P4`, внутри
  приоритета — по ID).
- Проверки: `debt_check.py --check --root .` — находок структуры/полей/
  сводки нет, только `DB-04` красного флага (4 строки; ожидаемо);
  `make debt-check` возвращает 1 по той же причине; лог —
  `build/debt/2026-12-21-check.log`. `make check` в текущем дереве
  дополнительно зависит от незакоммиченных правок параллельной сессии
  (SPEC-W/BUG-0067, bench/0087) и не пересобирался; push не выполнялся
  (`D-07`).
- Файлы: `doc/ai/debt/TECH-DEBT.md`, `TODO.md`, `doc/ai/STATE.md`,
  `AGENT-LOG.md`; правки других сессий не включались.

## 2026-12-21 [Пн] (AI-ассистент) <tui-cpu-fix> — остаток BUG-0016 §9 / TD-015: кэш пересборки транскрипта

- По сообщению Автора «Процесс we утилизирует CPU довольно сильно. Разберись.
  BUG уже заведен, найди его» найден остаток BUG-0016 §9 (`TD-015`, аудит
  0076). Воспроизведено на живой TUI-сессии (`bin/we`, PID 638963, ~50% CPU,
  горячий поток `pkg/markdown.wrapAtoms` по gdb/addr2line) и синтетическом
  замере: 100 кадров транскрипта из 900 элементов — 2,44 с wall / 3,72 с
  CPU-сэмплов до фикса.
- Исправлено: в `internal/tui/transcript.go`/`tui.go` добавлен кэш
  обёрнутого транскрипта по ширине (`transcriptRenderData`/
  `transcriptRenderSignature`, `transcriptCache`), инвалидация по версии
  мутаций `elements` и параметрам вида; живые `streamSegments` оборачиваются
  отдельно поверх кэша. Замер после фикса — 0,04 с wall / 0,03 с CPU-сэмплов.
- Регресс: `internal/tui/transcript_cache_test.go` (`TestTranscriptRenderCacheAvoidsFullRewrap`,
  `TestTranscriptRenderCacheInvalidatesOnMutations`), `go test ./internal/tui
  ./pkg/markdown -race -count=1` PASS, `make blanklines-check` PASS; полный
  `go test ./...` — все пакеты PASS, кроме `e2e`/`E2E-015`/`UI-064`
  (параллельная незавершённая работа BUG-0066).
- Документы: BUG-0016 §10, AUDIT-0076 §10, `doc/ai/qa/0046.tui-transcript-cache.md`,
  `TD-015` ЗАКРЫТ (сводка TECH-DEBT пересчитана; TD-025 параллельной сессии
  оставлен как есть); артефакты `build/bugs/0016/`; коммит `b8501ef` (+STATE);
  push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — закрытие долгов частями: TD-008, TD-022, TD-025 (+ TD-015)

- Продолжение по указанию Автора «Продолжай» (закрытие долга частями,
  от простого к сложному). Закрыты:
  - `TD-025`: статус AUDIT-0072 актуализирован — «ЗАКРЫТО 2026-12-21» и
    блок «ИСТОРИЧЕСКИЙ СНИМОК» со ссылками на 0075/PLAN-0073/TRACE
    (`doc/ai/audit/0072.interim-spec-compliance-audit.md`).
  - `TD-008`: лимит 100 для TUI-истории — `recordHistory` в
    `internal/tui/editor.go` обрезает `hist`/`cmdHist` до
    `cliui.DefaultHistoryLimit`; unit-тест `TestEditorHistoryLimit`
    (`internal/tui/input_history_split_test.go`, ДО FAIL — `prompt history
    len = 105, want 100`, ПОСЛЕ PASS; лог `build/debt/td008-before-after.log`);
    tmux-чек `UI-064` в `scripts/tui-tmux-test.py` (раздельная история
    prompt/`/`-команд без смешения), строка в `doc/ai/qa/TUI-CHECKS.tsv`,
    `make tui-tmux-check` — 55/55 PASS (`build/tui-tmux/report.json`);
    `SPEC-T` §2.1.4 уже содержал лимит 100; журнал BUG-0066 §12; скил
    `.agents/skills/we-tui-testing/SKILL.md` — диапазон `UI-001..064`.
  - `TD-015`: закрыт параллельной сессией (`<tui-cpu-fix>`) — кэш
    обёрнутого транскрипта, коммит `579dba6`; журнал/сводка долга дополнены
    в этом коммите.
  - `TD-022`: AUDIT-0076 воспроизведён (горячий поток
    `pkg/markdown.wrapAtoms`, ~50% CPU) и исправлен вместе с `TD-015`
    (коммит `579dba6`); статус AUDIT-0076 — ЗАКРЫТ (см. §10),
    `TD-022` — ЗАКРЫТ с доказательством.
- Сводка долга пересчитана `debt_check.py --update`: активный 19
  (ОТКРЫТ 14, В РАБОТЕ 3, ЗАБЛОКИРОВАН 2), не активный 8 (ЗАКРЫТ 8);
  структура/поля/даты/сводка — без находок `DB-01..03/05`; красный флаг
  `DB-04` — ДА (активный долг 19 > 3, `TD-006`/`TD-024` заблокированы);
  лог — `build/debt/2026-12-21-check.log`.
- Проверки: `go test ./internal/tui ./internal/cliui -count=1` PASS;
  `make tui-tmux-check` (55 checks) PASS; `make scaffold-check`,
  `make blanklines-check`, `make confdocs-check`, `make code-docrefs` PASS.
  Правки других сессий (SPEC-W/BUG-0067, bench/0087) не включались;
  push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-007: валидация вложенных JSON Schema расширений/MCP

- Продолжение закрытия долга частями (`TD-007`, остаток BUG-0065 §9.1/§10.2):
  добавлен `validateToolSchema` (`internal/cmd/tool_schema.go`) — рекурсивная
  проверка корневого `type: object`, `properties` (каждое значение —
  schema-объект), `required` (массив непустых строк), `items`,
  `additionalProperties`, `anyOf`/`allOf`/`oneOf`, `not`, `$defs`/
  `definitions`, `enum`, допустимых типов JSON Schema; неизвестные
  ключи игнорируются (совместимость с расширениями провайдеров).
- Подключено при загрузке: `internal/cmd/ext_runtime.go` (инструменты
  Lua/Go/Python-расширений) и `internal/cmd/mcp_runtime.go` (инструменты
  MCP-серверов, включая deferred/tool_search) — невалидный инструмент
  пропускается с предупреждением `invalid schema: ...; skipped`, валидные
  инструменты того же расширения/сервера регистрируются.
- Тесты: unit `TestValidateToolSchemaValid`/`TestValidateToolSchemaInvalid`
  (`internal/cmd/tool_schema_test.go`), интеграционные
  `TestRegisterExtensionRejectsInvalidToolSchema` (Lua: good_tool +
  bad_tool) и `TestRegisterMCPRejectsInvalidToolSchema` (python mock MCP:
  echo + broken) — PASS; `go test ./internal/cmd ./pkg/ext ./pkg/mcp
  ./internal/llm ./internal/tools -count=1` PASS; `make blanklines-check`
  PASS; `gofmt` чистый.
- Документы: `TD-007` ЗАКРЫТ (доказательство, `debt_check.py --update`),
  `doc/ai/quality/PARITY.tsv` `P-015` — `match` с пометкой о валидации
  схем на загрузке; журнал `TECH-DEBT.md`; сводка долга: активный 18
  (ОТКРЫТ 13, В РАБОТЕ 3, ЗАБЛОКИРОВАН 2), закрыто 9; лог гейта —
  `build/debt/2026-12-21-check.log` (только `DB-04` красного флага).
- Push не выполнялся (`D-07`); правки других сессий (SPEC-W/BUG-0067,
  bench/0087) не включались.

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-012: tmux-чеки UI-065/UI-066 (редактор/модальная история)

- Продолжение закрытия долга частями (`TD-012`, остатки BUG-0038 §9 и
  BUG-0056 §9): добавлены tmux-чеки `UI-065` (окно прокрутки редактора:
  25 строк через `Ctrl+J`, 19 видимых строк, `line8..line25` + пустая
  строка `\n`, курсор `(0,bottom-1)`) и `UI-066` (ответ мастера
  `/models add` не попадает в историю редактора; после отмены `Up`
  оставляет редактор пустым) в `scripts/tui-tmux-test.py`; строки в
  `doc/ai/qa/TUI-CHECKS.tsv`; SKILL `UI-001..066`; журналы BUG-0038 §12 /
  BUG-0056 §12; `doc/ai/qa/0001.tui-pi-parity.md` — раздел проверок.
- Проверки: `scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux` —
  57/57 PASS (`build/tui-tmux/report.json`); `make blanklines-check`,
  `make scaffold-check`, `make confdocs-check`, `make code-docrefs` PASS;
  сводка долга пересчитана `debt_check.py --update`: активный 17
  (ОТКРЫТ 12, В РАБОТЕ 3, ЗАБЛОКИРОВАН 2), закрыто 10; красный флаг
  `DB-04` — ДА (`TD-006`/`TD-024` заблокированы); лог —
  `build/debt/2026-12-21-check.log`.
- Push не выполнялся (`D-07`); правки других сессий (SPEC-W/BUG-0067,
  bench/0087) не включались.

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-011: word-aware перенос редактора и ширина 79 (паритет pi)

- Продолжение закрытия долга частями (`TD-011`, остаток BUG-0037 §9):
  `editorWrapLine`/`editorVisualRows` в `internal/tui/layout.go` переведены
  на word-aware перенос как в pi `wordWrapLine` (разрыв после последнего
  пробела перед словом, CJK-границы, принудительный разрыв длинного слова);
  ширина мягкого переноса — `cols-1` (`editorWrapWidthFor`, 79 на 80
  колонках: колонка резервируется под курсор конца строки), виртуальная
  пустая строка для точной ширины снята; применено в `editor.go`
  (`editorWrapWidth`/`moveUp`/`moveDown`), `tui.go` и `regular.go`.
- Тесты: `internal/tui/editor_word_wrap_test.go`
  (`TestEditorVisualRowsWordWrap` — 7 кейсов, эталон получен из pi
  `wordWrapLine`; `TestEditorWrapWidthReservesCursorColumn`;
  `TestSoftWrapWordAwareUpDown`), обновлены `TestSoftWrap*`/
  `TestWrapEditorInputCursorPositions`; `go test ./internal/tui -count=1`
  PASS; tmux `UI-067` PASS, обновлены `UI-003`/`UI-041` (79+21, курсор 21),
  `UI-030` нормализует перенесённый промпт; `make tui-tmux-check` —
  58/58 PASS (`build/tui-tmux/report.json`).
- Документы: `TD-011` ЗАКРЫТ (доказательство, `debt_check.py --update`),
  `SPEC-T` §2.1.4 (ширина `cols-1`/правила переноса), журнал BUG-0037 §12,
  протокол `doc/ai/qa/0047.editor-word-wrap.md`, `TUI-CHECKS.tsv` (`UI-067`),
  SKILL (`UI-001..067`), `0001.tui-pi-parity.md`.
- Push не выполнялся (`D-07`); правки других сессий (SPEC-W/BUG-0067,
  bench/0087) не включались.

## 2026-12-21 [Пн] (AI-ассистент) <pi-bug0068> — BUG-0068: ретрай header-таймаута streaming-ответа (ADR-0040, D-129)

- По указанию Автора: «Заведи BUG - почему сессия we 20261221-184
  прервалась»; «Поясни еще про D-115. Какие варианты? Я думаю надо
  увеличивать период и достигнув некоторого максимального значения
  продолжать ретраить...»; «Компромис звучит логично. На всякий случай
  изучи как это сделано в pi и opencode»; «С учетом анализа кода
  opencode и pi, моих предложений и твоих выводов оформи ADR, закрой
  BUG».
- Разбор сессии `20261221-184611-93fee49c0663` (строка 437
  `run-outcome`): `llm: request failed: stream response header timeout
  after 1m30s` на 78-м шаге, 77 steps/89 tool_calls, причина —
  `TimeoutError{Op:"stream response header"}` при `ResponseHeaderTimeout`
  90 с и запрет повтора `Retryable` для `TimeoutError` по `D-115`;
  `Retryable` также проверял `context.DeadlineExceeded` до `TimeoutError`
  (у `TimeoutError` `Unwrap` = deadline).
- Анализ аналогов: `pi 1.10.0` (`httpIdleTimeoutMs` 5 мин = header/body
  idle и provider timeout; агентский retry до 3 повторов 2с→4с→8с cap 60с;
  provider-level maxRetries=0), `opencode 2.6.6` (`headerTimeout` 5 мин,
  `chunkTimeout` 15 мин, retry 2с→10с до 10 попыток, timeout до 3
  повторов, `retryAfterMs` до 15 мин); оба не растят таймаут по попыткам.
- Решение ADR-0040/`D-129` (уточняет `D-115`): ретраить только
  `TimeoutError{Op:"stream response header"}` до первой дельты;
  эскалация `min(2×предыдущий, timeout.headerMaxMs)`, по умолчанию
  `timeout.headerMaxMs=300000` (90→180→300 с), лимит `retry.maxRetries`
  (2 по умолчанию, 3 попытки ≈9,5 мин worst-case), backoff/context
  сохранены; `stream idle` и ошибки после дельт — без повтора.
- Реализация: `internal/llm/timeout.go` (per-attempt override через
  `withHeaderTimeout`/`headerTimeoutOverride`, `ResponseHeaderTimeout` и
  `TimeoutError.Budget`), `internal/llm/retry.go` (`HeaderMaxTimeout`,
  `nextHeaderTimeout`, `Retryable`, `MessagesStream`), `internal/llm/defaults.go`
  (`DefaultHeaderMaxTimeout`); `internal/config` (`TimeoutConfig.HeaderMaxMs`,
  `DefaultLLMHeaderMaxMs`, валидация, `pi_setup.go`, `tree.go`, `source.go`,
  `unknown.go`, `aliases.go`, `docs_gen.go`); `internal/cmd/limits.go`
  (`llmHeaderMaxTimeoutFromConfig`, проводка в `newProviderClient`).
- Тесты: `stream_timeout_test.go` — `TestHeaderTimeoutRetryable`,
  `TestNextHeaderTimeout`, `TestRetryClientHeaderTimeoutEscalatesAndSucceeds`,
  `TestRetryClientHeaderTimeoutCapsAndStops`,
  `TestHeaderTimeoutRetryAllProviders`, `TestTimeoutErrorNotRetryable`;
  обновлены config/cmd/tui тесты `timeout.headerMaxMs`; `go test
  ./internal/llm ./internal/config ./internal/cmd ./internal/tui -count=1`
  PASS; `go test ./internal/llm -race -count=1` PASS; артефакты
  `build/bugs/0068/` (`session-20261221-184-excerpt.txt`,
  `llm-timeout-behavior.txt`, `test-header-timeout.txt`,
  `test-llm-race.txt`).
- Документы: ADR-0040 + реестр ADR, `D-129` в `DECISIONS.md`,
  `REQ-LLM-010`, `doc/manual/manual.{ru,en}.md`, `TRACE-MAP.tsv`/`TRACE.tsv`,
  `EVIDENCE.tsv`, `CONFIG-SURFACE.tsv`, `doc/ai/qa/0048.llm-header-timeout-escalation.md`,
  `TD-010` ЗАКРЫТ (сводка `debt_check.py --update`: активный 15,
  закрыто 12), BUG-0068 ИСПРАВЛЕН; `AGENT-LOG.md`/`STATE.md`; README
  пакетов `internal/config`/`internal/llm` перегенерированы `make readme`.
- Push не выполнялся (`D-07`); правки других сессий (bench/0087,
  SPEC-W/BUG-0067) не включались и не коммитились.

## 2026-12-21 [Пн] (AI-ассистент) <config-invariant> — инвариант `INV-CFG-002`, TD-028, PLAN-0090

- По указанию Автора: «Все опции конфигурационных файлов для просмотра и
  редактирования ДОЛЖНЫ быть доступны через команду TUI и CLI.
  Доказательство от противного: markers раздела redaction не доступны.
  Зафиксируй в спецификации. Запиши в тех.долг. Открой план устранения
  замечания».
- Зафиксировано в SPEC: `INV-CFG-002` (`doc/SPEC/SPEC.md` §3) — полная
  достижимость каждого листа схемы каждого конфигурационного файла для
  чтения/записи/сброса через CLI и TUI (путь/дерево/эквивалентная
  операция), без тупиков автодополнения; ссылка в `REQ-CFG-009`; в
  `SPEC-W` — `W-REQ-13` (точечная форма вложенных путей, дерево/`TAB` до
  листа) и `W-INV-06`. `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv`:
  `INV-CFG-002` — `FAIL` с контрпримером.
- Воспроизведённый контрпример: `we redaction markers`/`/redaction markers`
  → ошибка (`unknown operation`); `/config redaction ` + TAB предлагает
  `markers` → `prefix`, но `/config redaction markers prefix` падает
  (нужен `redaction.markers.prefix`); тот же класс у `limits.*`/`output.*`/
  `ui.*`; `redaction.yaml` (`projects.<workspace>.policy`) не адресуем
  путём; ручные `we config redaction.markers.prefix` и дерево `/config`
  работают; `CONFIG-SURFACE.tsv` устарела.
- Заведены `TD-028` (ОТКРЫТ, P2; `debt_check.py --update`: активный 16,
  красный флаг — существующие TD-006/TD-024 и >3) и план
  `doc/ai/plans/0090.plan-config-option-accessibility.md` (ЧЕРНОВИК:
  S0 — SPEC, S1 — TUI-автодополнение вложенных путей, S2 — доступ к
  листьям `redaction.*`/`redaction.yaml` через команду `redaction`
  (вариант A/B — решение Автора), S3 — гейт покрытия листьев, S4 —
  тесты/QA, S5 — документация); обновлены `doc/ai/plans/README.md`,
  `doc/ai/STATE.md`.
- Проверки: `go run ./tools/spectrace -root . -check` PASS (249 строк,
  FAIL=1 — `INV-CFG-002`); `debt_check.py --check` — только `DB-04`
  (красный флаг существующего долга); `make blanklines-check` PASS.
- Push не выполнялся (`D-07`); правки других сессий (bench/0087,
  SPEC-W/BUG-0067, TD-005) не включались и не коммитились.

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-005: канон грамматики `redaction policy`, гейт SPEC-W (BUG-0067)

- Закрыт `TD-005` (P1, BUG-0067): восстановлена нормативная грамматика
  без глаголов `get`/`set`/`show` (ADR-0034 §2.4/§2.4b, `D-122`,
  `SPEC-W` `W-REQ-07`/`W-INV-01`):
  - CLI `we redaction policy [ask|mask|send] [--scope user|project]`
    (`internal/cmd/redaction.go`): без аргументов — показать; `set`/
    `show`/`get`/`bogus` — код 2 с подсказкой
    `use: we redaction policy [ask|mask|send] [--scope user|project]`,
    без записи; лишний аргумент — код 2.
  - TUI `/redaction policy [ask|mask|send] [session|project|global]`
    (`internal/tui/config_menu.go`): без аргументов — показать; значение
    без области открывает picker области (`session|project|global`, по
    умолчанию `global`, `TAB`/стрелки/`Enter`, `Esc` — без записи); явная
    область применяется сразу; глаголы отклоняются с подсказкой канона;
    мёртвая ветка picker значения удалена; completion
    `/redaction policy ` → `ask|mask|send`, после значения — области.
  - Справка/реестр TUI/manual RU+EN/FAQ (RU+EN)/man/SPEC-D §2.4b/SPEC.md
    `REQ-TUI-037`/TRACE/`UI-061`/`TUI-DISCOVERABILITY-MATRIX.tsv` —
    приведены к канону.
- Введён гейт дрейфа `make command-map-check` (`internal/cmd/command_map_test.go`,
  цель добавлена в `make check`): сверка `W-TREE-CLI`/`W-TREE-TUI` с
  `builtinApplets()`/`fileCommandSpecs` и `command_registry.go`, операции
  файловых команд в дереве, `W-BIND` §5.1 с Go-структурами (`go/ast`:
  поле/тип, динамические ключи как тип значения map), запрет форм с
  глаголами у `redaction policy` в справке/реестре/руководствах/man/
  SPEC-D/V/W, отказ `get`/`set` для 8 файловых команд (CLI код 2, TUI
  отказ без исполнения; `auth set` — каноническая операция).
- Проверки: `go test ./internal/cmd ./internal/tui -count=1` PASS;
  `make command-map-check` PASS; `make tui-tmux-check` 58/58 PASS
  (обновлённый `UI-061`); `make go-check` PASS (включая `e2e`/`E2E-015`);
  `commands-check`/`confdocs-check`/`man-check`/`docs-i18n-check`/
  `glossary-check`/`trace-check`/`arch-check`/`code-docrefs`/
  `blanklines-check`/`scaffold-check`/`sast-gate`/`secdev-check`/
  `safe-go-scan` (53/271 без ухудшения)/`fuzz-smoke`/`tui-pty-check`/
  `cli-pty-check` PASS; `debt_check.py --update` — активный долг 15
  (ОТКРЫТ 11, В РАБОТЕ 2, ЗАБЛОКИРОВАН 2) на момент закрытия, 16 после
  регистрации `TD-029`; `DB-04` красный флаг остаётся
  (`TD-006`, `TD-024` заблокированы, 16 > 3).
- Протокол `doc/ai/qa/0049.command-grammar-canonical.md`; BUG-0067 —
  ИСПРАВЛЕН; артефакты `build/debt/td005-go-test.log`,
  `build/debt/td005-command-map.log`, `build/debt/td005-tui-tmux-report.json`.
- Правки параллельной сессии `<config-invariant>` (`INV-CFG-002`, `TD-028`,
  PLAN-0090) включены в рабочий итог как есть (`D-08`), не откатывались.
- Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <config-invariant> — аудит `INV-CFG-002` по всем параметрам

- По указанию Автора: «Замечание. ПРоверить инвариант для ВСЕХ
  параметров».
- Проверены все 267 листьев-опций `config.BuildMenuTree()` (config 136,
  keys 64, models 31, mcp 13, permissions 17, trust 3, auth 3; из них 62
  шаблонных) + `redaction.yaml` + проектные аналоги: `MenuSource.Get/Set/
  Unset`, CLI `we <branch> <path>[/<value>]/unset`, TUI `/branch ...`,
  цепочка TUI-автодополнения `TAB`, интерактивное дерево, проектные
  `--path`/`--scope project`, операции redaction/mcp.
- Результаты (артефакты: протокол `doc/ai/qa/0050.config-invariant-audit.md`,
  матрица `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`, 274 строки):
  - прямой путь CLI/TUI — 266/267 (отказ `config:models` — коллизия с
    retired branch `models`; `unset`/`show config:models` работают),
    `MenuSource.Get` 267/267, полная запись/сброс 240, `OP_ONLY` 19,
    `SET_RESTRICTED` 5, `UNSET_RESTRICTED` 2;
  - TUI-автодополнение: достижимы 119/267, тупики 148/267 — 85 вложенных
    листьев config (сегменты через пробел vs точечный путь: `redaction.*`
    9, `limits.*` 13, `sessions.*` 8, `retry.*` 8, `compaction.*` 7,
    `extensions.*` 7, `output.*` 7, `terminal.*` 7, `timeout.*` 4,
    `branchSummary.*` 4, `paths.*` 3, `tools.*` 3, `images.*` 2,
    `markdown.*` 2, `ui.*` 1), 62 шаблонных (`models` 28, `permissions`
    16, `mcp` 13, `auth` 3, `trust` 2; литеральные `<name>`/`<id>`/
    `<provider>`/`<workspace>`/`rules[]`, дерево тоже не раскрывает
    экземпляры), 1 коллизия;
  - `redaction.*` (9 листьев) недоступны через `we redaction`/`/redaction`;
    корень команды не открывает дерево; `redaction.yaml`
    (`projects.<workspace>.policy`) не адресуем; операции покрывают только
    текущий workspace; `Usage` TUI содержит неподдерживаемый `<path>`;
  - проектные аналоги: `.we/config.yaml`/`.we/models.yaml` — CLI `--path`
    работает, TUI не адресует; `.we/mcp.yaml` — CLI add/remove/enable/
    disable/expose с `--scope project` работают, `edit` не знает `--scope`,
    пути только глобальные; `.we/permissions.yaml` — только чтение
    (`loadProjectLocal`), команды записи нет;
  - сопутствующее: TUI `/mcp enable|disable|expose|probe|call|login|logout`
    и `/permissions mode` отклоняются (нет узлов в дереве при наличии в
    CLI/`W-TREE`); `CONFIG-SURFACE.tsv` устарела.
- Документы: `PLAN-0090` обновлён (аудит §2, решения §5 — коллизия
  `config:models`, вариант A/B redaction, статус проектных аналогов,
  whitelist производных листьев; S1–S6 расширены), `TD-028` дополнен,
  `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv` (`INV-CFG-002` FAIL с
  аудитом), `STATE.md`, `doc/ai/plans/README.md`.
- Проверки: `go run ./tools/spectrace -root . -check`; `debt_check.py
  --check`; `make blanklines-check`, `make scaffold-check`,
  `make docs-i18n-check`, `make glossary-check` — см. ниже/прогон.
- Push не выполнялся (`D-07`); правки параллельной сессии (TD-005/BUG-0067,
  bench/0087) не откатывались и не смешивались с этим отчётом.

## 2026-12-21 [Пн] (AI-ассистент) <config-invariant> — решения `D-130`, PLAN-0090 готов

- По указанию Автора: «Какие нужны решения автора? Давай решим, чтобы
  план был готов».
- Приняты решения `D-130` (`doc/ai/quality/DECISIONS.md`):
  1) `config:models` — pi-алиас `enabledModels`: канонический путь
     `config:enabledModels`/`/config enabledModels`, `models` — только
     входной YAML-алиас (сливается в эффективный список, нормализуется
     при записи), из дерева/`configScalarKeys`/листа `W-BIND`
     удаляется; `we config models`/`/config models` сохраняют
     retired-branch hint без исполнения;
  2) `redaction` — вариант A (ADR-0034 без изменений): 9 листьев
     `config.yaml:redaction.*` адресуются командой `config`
     (`/config redaction.markers.prefix` с рабочим `TAB`), команда
     `redaction` владеет `redaction.yaml`: путь
     `projects.<workspace>.policy`, дерево файла (корень TTY/TUI,
     `W-REQ-02`) и операции `status|policy|reset|preview`; `we redaction
     markers` — ошибка с подсказкой `use: we config redaction.markers.*`;
  3) проектные аналоги: `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml`
     — общие опции `--path FILE` (`config`/`models`/`mcp`, включая
     корень/дерево) и `--scope project [--project <ws>]` (`mcp`, включая
     `edit`) в CLI и TUI; `.we/permissions.yaml` — read-only исключение
     (`W-REQ-14`);
  4) whitelist `W-REQ-14`: operation-only/read-only (`models:last-model`,
     `models:default-ref`, 16 полей правил permissions, `trust...updated`,
     `auth...type`, `permissions:version`, `trust:version`),
     `config:telemetry` (только false/сброс), обязательные поля
     (`providers.<name>.api`, `mcp...url|command` — валидация, не пробел);
  5) TUI/CLI паритет операций: в дерево/TUI — `mcp:enable|disable|expose|
     probe|call|login|logout`, `permissions:mode`; `command-map-check`
     сверяет операции; `CONFIG-SURFACE.tsv` — историческая, живая матрица
     `CONFIG-INVARIANT-AUDIT.tsv`. Новый ADR не требуется.
- Документы: `SPEC.md` `INV-CFG-002` (исключения/`W-REQ-14/15`);
  `SPEC-W` `W-REQ-13` (алиас `models`, шаблоны), `W-REQ-14` (whitelist),
  `W-REQ-15` (проектные `--path`/`--scope`), W-INV-06, W-TREE `redaction`
  путь, W-BIND-примечание `models`; `DECISIONS.md` `D-130`; `PLAN-0090`
  — ГОТОВ К ИСПОЛНЕНИЮ (§5 решения, §6 S0–S6 без вариантов, критерий);
  `TD-028` (решение/журнал), `doc/ai/plans/README.md`, `QA-0050`
  (§5.2 решения), `STATE.md`, `EVIDENCE.tsv`/`TRACE-MAP.tsv`/`TRACE.tsv`.
- Проверки: `go run ./tools/spectrace -root . -write/-check`;
  `debt_check.py --update/--check`; `make blanklines-check`,
  `scaffold-check`, `docs-i18n-check`, `glossary-check`, `commands-check`,
  `command-map-check`, `idea-check`, `man-check`, `code-docrefs` — PASS
  (см. прогон).
- Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <bug0069> — BUG-0069: автоподсветка команд в транскрипте TUI, отложено в `TD-029`

- По указанию Автора 2026-12-21 («При отображении текста в окне журнала
  комнды (типа /config или /redaction) подсвечиваются. Даже, если это
  вывод утилит… Подсвечивать нужно команды в тех сообщениях, кторые
  выводят комнады (например справка или подсказки TUI, но не вывод LLM).
  Заоди BUG с подтверждением, запишем пока в техдолг»; уточнение
  «То есть: автоматическая подкраска ключевых слов - плохая идея»)
  заведён `doc/ai/bugs/0069.transcript-keyword-highlight-all-output.md`
  (ОТКРЫТ, P3) и запись `TD-029` в `doc/ai/debt/TECH-DEBT.md`.
- Первопричина: `internal/tui/transcript.go:1052` (`appendTranscriptRow`)
  безусловно вызывает `highlightHintLine` для каждой строки транскрипта
  (LLM/пользователь/инструмент/сервис), а `internal/tui/tui.go:424-444`
  ищет `strings.Contains` без границы токена и без учёта вида элемента —
  `foo/config/bar` получает подсветку `/config`, `/redaction`, `/help`,
  `/models`, `we models|auth|config` красятся в произвольном тексте;
  `/help` и подсказки должны подсвечиваться (`REQ-TUI-025`); происхождение
  `b4bff65` (2026-12-20) → `8a1d653`, не апстрим.
- Подтверждение: временный unit-тест `TestRepro0069` (исходник
  `build/bugs/0069/repro-test.go.txt`, из дерева удалён), команда
  `go test ./internal/tui -run TestRepro0069 -v -count=1` → FAIL:
  SGR `\x1b[38;5;45;1m` в assistant/service/user/tool-выводе, контроль
  `/help` подсвечен; артефакт `build/bugs/0069/repro-before.txt`.
- Исправление не выполнялось (отложено в `TD-029` по указанию Автора);
  обновлены `doc/ai/STATE.md`, `doc/ai/debt/TECH-DEBT.md` (запись +
  журнал, сводка пересчитана `debt_check.py --update`: активно 16,
  только существующие `DB-04`).
- Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-009: S4 PLAN-0084 (HTTP-таймауты MCP, частичный текст, Outcome в HTML, живой прогон TUI)

- Закрыт `TD-009` (P2, S4 PLAN-0084; остатки BUG-0046/0055). Короткие
  подзадачи делегированы субагенту на модели `bigpc-q4/qwen4-35b-a3b`
  (инвентаризация HTTP-клиентов/таймаутов, путей частичного текста и
  `Outcome`); выводы проверены по коду и подтверждены тестами.
- HTTP-клиенты: `pkg/mcp/http.go` — убран суммарный
  `http.Client.Timeout` (резал SSE): заголовки ограничены
  `Transport.ResponseHeaderTimeout`, JSON-тело — суммарным таймером,
  поток — idle-таймаутом (`idleTimeoutReader`, сброс на каждый `Read`,
  `mcp: http stream idle timeout after …`); внутренний конструктор
  `startHTTPWithTimeout` для тестов; тесты `pkg/mcp/http_timeout_test.go`
  (`TestHTTPClientSSELongerThanTimeout` — SSE с heartbeat дольше бюджета
  клиента доставляется целиком; `TestHTTPClientSSEIdleTimeout`;
  `TestHTTPClientJSONResponseTimeout`; `TestHTTPClientHeaderTimeout`).
  probe/doctor/ext hosts — короткие запросы, без изменений; `pkg/mcp`
  без ретраев (fail-closed).
- Частичный текст при обрыве: `internal/core/agent_model.go`
  (`callProvider` возвращает маскированный `rawText` и показанный
  `shownText`, при ошибке декодер сбрасывается), `internal/core/agent.go`
  (`partialResult` — маскированное сообщение ассистента в историю,
  финальный `EventTurnEnd`, `Result.Text` = частичный текст, ошибка
  возвращается), `internal/cmd/run.go` (stdout/JSON `message: partial`
  перед ошибкой), `internal/tui/tui.go` (`onEvent` не теряет
  `EventTurnEnd` после отмены контекста); регрессы
  `TestRun_ProviderErrorKeepsPartialText`,
  `TestMainRunStreamAbortKeepsPartialText`,
  `TestAbortCommitsPartialAssistantText`.
- `Outcome` в HTML-экспорте: `internal/session/html.go` (`outcome: <reason>
  (steps=…, tool_calls=…, retries=…)[: error]`, без импорта `core`);
  `we doctor` — намеренно без изменений; тест
  `TestSessionExportHTMLIncludesOutcome`.
- Живой длинный прогон TUI: tmux 100x30, реальный провайдер
  `bigpc-q4/qwen4-35b-a3b`, 3 хода; на 2-м ходе `Esc` во время потока
  (`Working 271.1tok/s`) — частичный текст (920 символов) остался в
  транскрипте, в JSONL маскированное сообщение ассистента (запись 4) и
  `run-outcome` `{"reason":"user_aborted","error":"llm: read stream:
  context canceled"}` (запись 8), следующий ход `DONE` (запись 6/9);
  HTML-экспорт содержит `outcome: completed (…)`; артефакты
  `build/debt/td009-live/`.
- Документация: `doc/manual/manual.{ru,en}.md` (частичный текст и `outcome`
  в HTML), PLAN-0084 (S4 ВЫПОЛНЕНО, статус ВЫПОЛНЕНО), BUG-0046/0055 §9,
  протокол `doc/ai/qa/0051.http-partial-outcome-live.md`, `STATE`,
  `TECH-DEBT` (сводка пересчитана: активный долг 15, `DB-04` — только
  `TD-024` + 15 > 3).
- Проверки: `go test ./internal/core ./internal/cmd ./internal/session
  ./pkg/mcp -count=1` PASS; `go test ./internal/tui -run
  'TestAbortCommitsPartialAssistantText|TestFinishExecError…'` PASS (в
  общем дереве параллельная сессия ведёт WIP-тест
  `thinking_tab_width_test.go`, к TD-009 не относится); `make build`
  PASS; живой прогон PASS.
- Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <ext-beep-pip> — хуки `subagent_start`/`subagent_end` и «пип» расширения `beep` (D-131, PLAN-0091)

- Указания Автора: «Да, хочу один короткий сигнал при завершении работы
  субагента. Реализуй данное расширение (в репозитории проекта и в
  домашнем каталоге we). Проведи тест, запусти пару субагентов и я хочу
  услышать одиночные "пип"». До этого проверено (временный пробный тест,
  удалён; артефакт `build/beep-probe/probe.log`): при 2 последовательных
  и 2 параллельных субагентах `paplay` вызывался ровно один раз — на
  `agent_settled` главного агента (события субагентов в расширения не
  доставлялись), «два тона» — это один двойной `beep.wav`.
- Контракт (`SPEC-D` §5.6, `D-131`): `Agent.subagentCall`
  (`internal/core/agent.go`) возвращает sink субагента при
  `SubagentEvents != nil || ExtensionEvent != nil` и эмитит
  `subagent_start`/`subagent_end` в `Options.ExtensionEvent` вне
  `subagentEmitMu`; payload `agent_id`/`agent_role`/`id`/`parent_id`/
  `role`/`model`/`depth`/`status`/`step`/`max_steps`, у `subagent_end` —
  `usage`; работает и в `we run` без JSON-потока (`SubagentEvents == nil`),
  и для вложенных субагентов через основной sink; `Options.ExtensionEvent`
  doc обновлён.
- Расширение `extensions/beep` 0.2.0 (`main.lua`, `manifest.yaml`,
  `README.md`): хуки `agent_settled` (прежний двойной тон, `beep.wav`) и
  `subagent_end` (один тон 880 Гц 0,16 с — `pip.wav`, 14 156 байт, параметр
  `pip_relpath`); `play(kind)`, `ensure_sound(kind, param, generator)`,
  `beep_test` `{"sound":"subagent"}`; копия установлена в
  `~/.we/ext/beep` (`we ext lint`/`test` PASS); `~/.we/ext-state/beep.json`
  дополняется `pip_relpath` при следующем старте (fallback уже в defaults).
- Тесты: `pkg/ext/beep_extension_test.go` (`TestBeepExtensionSubagentEndEvent`,
  `TestBeepExtensionInvokeSubagentPip`, `pip.wav` размер/SHA-256
  `7eb89e76…`, манифест/register/defaults с `subagent_end`/`pip_relpath`),
  `internal/core/subagent_events_test.go` (`TestRun_SubagentExtensionHooks`),
  `internal/cmd/ext_events_test.go` (`TestRunSubagentExtensionEvents` —
  полный `we run` с mock-провайдером, ролью и субагентом; `testEventHookList`
  дополнен), `internal/cmd/ext_sound_test.go` (`subagent_end` → `pip.wav`),
  `e2e/sound_test.go` + фикстура `e2e/testdata/sound-notify` (`subagent_end`
  → `pip.wav`, `E2E-017`: субагентный прогон — 2 вызова `paplay`:
  `pip.wav` до `beep.wav`), `doc/ai/qa/E2E-MATRIX.tsv` (`E2E-017`).
- Живой прогон: `build/ext-beep-pip/run_demo.sh` — `we run` (mock-провайдер,
  роль `helper`, два последовательных субагента `agent`, расширение —
  установленная копия `~/.we/ext/beep` через symlink, реальный `paplay`,
  PulseAudio): вывод `[tool] agent` ×2 + `all done`, создан
  `/run/user/1000/pip.wav` (14 156 байт); слышны два одиночных «пип» и
  финальный двойной сигнал; лог `build/ext-beep-pip/live.log`.
- Документы: `SPEC-D` §5.6 (события/payload/semantics), `doc/manual/extensions.{ru,en}.md`,
  `.agents/skills/we-ext-sound-notify/SKILL.md`, `TRACE-MAP.tsv`/`TRACE.tsv`
  (`REQ-EXT-001`, `REQ-AGENT-005`), `DECISIONS.md` `D-131`, план
  `0091.plan-subagent-ext-events-beep.md`, `plans/README.md`, `STATE.md`.
- Проверки: `go test ./pkg/ext ./internal/core ./internal/cmd ./e2e`
  профильные PASS; `make blanklines-check` PASS; `spectrace -write`
  (250 строк; FAIL=1/PARTIAL=1 — чужие WIP `INV-CFG-002`/`REQ-TUI-037`,
  не наши); полный `make check` — см. ниже.
- Остаток: коалесценции одновременных параллельных субагентов нет (в Lua
  нет часов) — по одному «пипу» на субагента; звук для
  `error`/`timeout` отдельно не выделен. Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-016: остаток `DISC-12..17` интерактивной обнаруживаемости TUI (PLAN-0083 S1/S3, `REQ-TUI-037`)

- Закрыт `TD-016` (P2, PLAN-0083 S1/S3). Аудит до фикса: `DISC-12/13`
  (`get`/`set`) уже отклоняются канонической подсказкой (`ADR-0034`,
  `W-REQ-07`/`W-INV-01`) и в completion не предлагаются — строки матрицы
  были просрочены; `DISC-14` голый `/config unset` давал
  `error: usage: /config unset <path>`, а completion после `/config unset `
  предлагал 69 токенов детей ветки (операции `show/validate/reload` и
  секции) вместо 136 сбрасываемых листьев `configScalarKeys`; `DISC-15`
  голый `/auth set|login` — usage-ошибку; `DISC-16` `/mcp add|edit|remove`
  и `DISC-17` `/permissions allow|deny|revoke` — ошибки ядра
  (`server name is required`, `tool name is required`, `rule id or tool name
  is required`).
- Код (TUI-слой, без изменений DTO/ядра/архитектуры, CLI не менялся):
  `internal/tui/command_picker.go` — `pickerSource`/`openValuePicker` на
  машинерии `configMenuState`/`pkg/menu` (`TAB`/`Shift+Tab` — цикл, ввод —
  фильтр/свободное значение, `Enter` — применить, `Esc` — отмена без
  записи), `openAuthProviderPicker` (провайдеры из `configProviderItems` +
  свободное имя → существующий `startAuthHiddenInput`),
  `openOperationPicker` (`/mcp add` — имя + endpoint → `mcp:add`;
  `/mcp edit|remove` — выбор сервера из `Choices("mcp:servers")`;
  `/permissions allow|deny` — `permissionToolChoices`; `/permissions
  revoke` — правила из `perm.Service.List`, project-file исключены),
  `unsetMenuTree`/`openUnsetMenu` — дерево `config.yaml`, обрезанное до
  сбрасываемых листьев (`Enter` — сброс). `internal/tui/config_menu.go` —
  поля `unsetMode`/`pickApply`/`pickCancel`/`pickHeader`, `configMenuEnter`
  (сброс вместо редактирования в `unsetMode`), `configMenuInputValue`
  (`pickApply`), `cancelMessage` (сообщения отмены picker'ов),
  `configMenuPanelLines` (префикс/скрытие пути/подсказка `Enter unset`),
  `handleFileCommand` (голые формы), `completeFileArgs`/`unsetLeafItems`
  (после `<команда> unset ` — только сбрасываемые листья, без
  операций/секций/шаблонов). `internal/config/source.go` — экспортирован
  `ConfigOptionKeys()` (отсортированные ключи `configScalarKeys`).
- Тесты (`internal/tui/discoverability_test.go`):
  `TestFileCommandCompletionNeverOffersGetSetVerbs` (DISC-12/13: completion
  всех файловых команд не предлагает `get`/`set`, голые глаголы падают
  fail-closed с каноном без записи), `TestConfigUnsetPickerInteractive`,
  `TestConfigUnsetPickerLineMode`,
  `TestConfigUnsetCompletionOnlyUnsettableLeaves`,
  `TestAuthProviderPickerInteractive`, `TestMCPOperationPickersInteractive`,
  `TestPermissionOperationPickersInteractive`; 6 из 7 падают ДО фикса
  (проверено временным откатом `config_menu.go` к `be24f03` и удалением
  `command_picker.go`, затем файлы восстановлены) и проходят ПОСЛЕ.
- tmux: `scripts/tui-tmux-test.py` — новый `UI-068` (следующий свободный
  ID; существующие не перенумерованы): голые `/config unset` (фильтр +
  `Enter`, `Esc` без записи), `/auth set` (`Esc`; `/auth set local` —
  скрытый ввод, секрет не на экране), `/permissions allow` (9 инструментов,
  `Tab`+`Enter`), `/permissions revoke` (существующее правило), `/mcp add`
  (имя + endpoint), `/mcp remove` (выбор сервера); `doc/ai/qa/TUI-CHECKS.tsv`
  (`UI-068`, `auto`), `.agents/skills/we-tui-testing/SKILL.md`
  (`UI-001..068` + раздел «Интерактивная обнаруживаемость»);
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux
  --no-compare-pi` — 59/59 PASS.
- Документы: `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv` (`DISC-01..18` —
  PASS, канонические команды, реальные тесты/чеки), `doc/SPEC/SPEC.md`
  (`REQ-TUI-037` — строка «Проверка»), `SPEC-T` §5.3b (голые формы →
  выбор/ввод), `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-TUI-037` — PASS,
  `make trace`), `doc/ai/quality/EVIDENCE.tsv` (`REQ-TUI-037` — PASS),
  `doc/manual/manual.{ru,en}.md` + `FAQ.md`, PLAN-0083 (ВЫПОЛНЕНО, S1/S3,
  §5.3), `TECH-DEBT` (TD-016 ЗАКРЫТ + журнал), `STATE`, протокол
  `doc/ai/qa/0054.tui-discoverability-disc12-17.md`.
- Проверки: `gofmt -l -s internal pkg cmd tools` — пусто;
  `make blanklines-check commands-check command-map-check docs-i18n-check
  trace-check confdocs-check code-docrefs` — PASS; `go test ./internal/tui
  ./internal/config ./internal/cmd -count=1` — PASS; `make scaffold-check`
  — PASS (`UI-001..068`); `make index` — индекс обновлён (1037 файлов);
  `debt_check.py --check` — только `DB-04` (`TD-024` заблокирован;
  активный долг 13 > 3), `DB-01/02/03` нет; `make glossary-check`
  (RU/EN-абзац без разрыва код-спанов), `make arch-check`, `make sast-gate`,
  `make secdev-check`, `make safe-go-scan` (храповик не ухудшен) — PASS;
  README пакетов `internal/config`/`internal/tui` перегенерированы
  (`make readme-check` — 3 чужих пакета `core/session/mcp` остаются
  устаревшими из коммита `be24f03`, к TD-016 не относятся).
- Остаток: `DISC-18` (`/trust`) без изменений; голые `/mcp unset`,
  `/permissions unset`, `/models unset` по-прежнему требуют путь (листья
  шаблонные — `INV-CFG-002`/TD-028, PLAN-0090); `/mcp add` ведёт имя и
  endpoint, остальные поля — явной формой. Push не выполнялся (`D-07`).

- По сообщению Автора («BUG. Цвет вертикальных линий разделения истории и
  футера (промпта) на вкладке субагентов не совпадает с цветом на главном
  окне. Нужно выровнять.») исправлен BUG-0071: разделительная линейка
  наблюдения (`─ expand ─…`/`─ hide ─…`) и верхняя линейка панели промпта
  (`─ prompt ─…`) красились `footer`-токеном (общий цикл покраски
  `footerLines` и явный `Paint(..., s.footerCode(), ...)`), тогда как
  линейки редактора main красятся `rule`-токеном (`SPEC-T` §2.1.4,
  `REQ-TUI-004`).
- Код: `internal/tui/tui.go` (`renderRawAt`) — разделитель наблюдения
  пакуется в `Paint(..., s.ruleCode(), s.colors)`, верхняя линейка панели
  промпта красится `s.ruleCode()`; формат/позиция/hit-зоны/plain не
  менялись.
- SPEC/ADR: `doc/SPEC/SPEC.md` (`REQ-TUI-034`, `REQ-TUI-035`) и
  `doc/SPEC/SPEC-T-tui-pi-parity.md` (§2.1.9 б/д) — цвет линеек `rule`
  темы (как линейки редактора §2.1.4); `doc/ai/adr/0026-subagent-observation.md`
  синхронизирован; `doc/ai/qa/TUI-CHECKS.tsv` (`UI-047`) дополнен
  ожиданием цвета; `scripts/tui-tmux-test.py` (`UI-047`) сверяет
  SGR разделителя с линейкой редактора main (`rule_fg_codes`,
  `capture-pane -e`).
- Регресс: `internal/tui/subagent_test.go`
  `TestSubagentSeparatorRuleUsesEditorRuleColor` (main-линейка,
  `expand`, `prompt`, `hide` на теме с `rule != footer`); до фикса FAIL
  (проверено временным откатом `tui.go`), после PASS; `go test
  ./internal/tui -count=1` — PASS.
- Документы: `doc/ai/bugs/0071.subagent-separator-rule-color.md`.
  Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <tui-newline-keys> — BUG-0072/0073: `Ctrl+Enter` и `\`+Enter дают новую строку в редакторе TUI

- Вопрос Автора: «Почему в we не передается сочетание Ctrl+ENTER? Это
  проблема we или эмулятора терминала?» → «У меня работает Alt+ENTER,
  хотя в подсказке Ctrl+ENTER. Смущает только неверная подсказка».
- BUG-0072 (`REQ-TUI-012`): `ctrl+enter` декодировался
  (`parseEscapeKeySequence`: `13;5u`/`27;5;13~` → `ctrl+enter`), но не
  был привязан (`defaultKeybindings["tui.input.newLine"]` =
  `shift+enter`, `ctrl+j`) и молча терялся в `handleKeyName`; подсказки
  не упоминали `Ctrl+Enter`; поздний ответ Kitty-протокола
  (`CSI ? <flags> u`) отбрасывался, а `applyLatePaletteResponses` поднимал
  `kittyKeys` без `KeyProtocolEnable`. Фикс: дефолт `tui.input.newLine`
  дополнен `ctrl+enter`, подсказки/справка/golden/SPEC/руководства
  обновлены (правка Автора в рабочем дереве, включена как есть),
  добавлен `enableLateKeyProtocol` (`lifecycle.go:78-87`) и распознавание
  позднего ответа в `dispatchEscape` (`editor.go:1661-1666`).
- BUG-0073 (`REQ-TUI-012`): `\`+Enter (обход терминалов без
  `Shift+Enter`) был заявлен в SPEC, но не реализован — `tui.input.submit`
  отправлял ввод. Фикс: `backslashLineContinuation` (`editor.go:1066-1091`),
  вызов в ветке `tui.input.submit` (`editor.go:1272-1276`): завершающая
  обратная косая черта заменяется переносом с одним снимком undo,
  отправки нет; `\` в середине строки сохраняет семантику `Enter`.
- Тесты: `internal/config/keybindings_test.go` (`TestDefaultNewLineBindingIncludesCtrlEnter`,
  `TestNormalizeKeyNameCtrlEnter`), `internal/tui/editor_semantics_test.go`
  (`TestCtrlEnterInsertsNewline`, `TestBackslashEnterContinuesLine`),
  `internal/tui/terminal_protocol_test.go` (`TestLateKittyReplyEnablesKeyProtocol`,
  декодирование `13;5u`/`27;5;13~`). Падение ДО подтверждено временным
  откатом (дефолт без `ctrl+enter`; отключённые `backslashLineContinuation`
  и распознавание позднего ответа) — FAIL, после возврата PASS.
- Документы: `doc/ai/bugs/0072.tui-ctrl-enter-newline.md`,
  `doc/ai/bugs/0073.tui-backslash-enter-newline.md`;
  `doc/SPEC/SPEC.md` (`REQ-TUI-012`), `SPEC-T` §2.1.4/§5.3,
  `SPEC-C` (редактор) — `Ctrl+Enter` (правка Автора);
  `doc/manual/manual.{ru,en}.md` — клавиши новой строки, `Alt+Enter`
  (легаси ESC+CR против `app.message.followUp` в терминалах с
  клавиатурным протоколом); `doc/ai/qa/TUI-CHECKS.tsv` (`UI-069`),
  `.agents/skills/we-tui-testing/SKILL.md` (диапазон `UI-001..069`).
- Проверки: `go test ./internal/config ./internal/tui -run
  'TestDefaultNewLineBindingIncludesCtrlEnter|TestNormalizeKeyNameCtrlEnter|TestCtrlEnterInsertsNewline|TestBackslashEnterContinuesLine|TestLateKittyReplyEnablesKeyProtocol|TestParseEscapeKeySequenceKittyEventTypes'
  -count=1` — PASS; `gofmt -l -s internal pkg cmd tools` — пусто;
  `make blanklines-check` (563 файла), `make scaffold-check`,
  `make docs-i18n-check`, `make glossary-check`, `make trace-check`
  (250 строк), `make commands-check` (33 команды), `make index-test` —
  PASS. `make index` пересобран (`doc/ai/index/*` оставлены в дереве: в
  них попадает параллельный WIP `internal/idx`). В дереве есть чужой WIP
  (инструмент `idx`: `internal/idx`, `internal/tools/idx.go`,
  `internal/perm/service.go`, `internal/cmd/*`), из-за него падают
  `make code-docrefs` (`internal/cmd/help.go` ссылается на `doc/ai/index`)
  и `TestApprovalTrustMenuFlowAndManageMenu`/`TestPermissionOperationPickersInteractive`
  (число правил/инструментов изменилось) — к этому изменению не относится
  и не исправлялось. `make readme-check`: устарели `internal/core`,
  `internal/session`, `internal/tools`, `pkg/mcp`, `internal/idx` — тоже
  чужой WIP (`internal/tui`/`internal/config` в списке нет).
- Внешнее ограничение (не дефект `we`): в терминале без клавиатурного
  протокола (Kitty `CSI >7u`/`modifyOtherKeys`) `Ctrl+Enter` приходит тем
  же байтом CR, что и `Enter`; `Alt+Enter` в таком терминале приходит как
  `ESC+CR` и трактуется как `shift+enter` (новая строка, `editor.go:1489`),
  а в терминале с протоколом — как `alt+enter` (`app.message.followUp`).
  `Ctrl+J` работает всегда.
- Остаток: живая проверка в терминале с Kitty-протоколом не выполнялась
  (tmux 3.5 с `extended-keys off` модификатор не передаёт) — N/R,
  unit-покрытие есть. `go test ./internal/tui -count=1` в дереве содержит
  чужой WIP (новый инструмент `idx`, `internal/perm/service.go`) и падает
  на `TestApprovalTrustMenuFlowAndManageMenu` — к этому изменению не
  относится. Push не выполнялся (`D-07`).

- По замечанию Автора («Работает только Alt+Enter. Справка вводит в
  заблуждение: `Enter submit, Shift+Enter/Ctrl+J/Ctrl+Enter newline…`»)
  бриф стартового экрана и `/help` сокращены до терминально-независимых
  клавиш: `Enter submit, Ctrl+J newline, Esc clear, Ctrl+C/Ctrl+D exit`
  (`internal/tui/tui.go:1879-1884`, `pkg/i18n/i18n.go` `welcome.brief`,
  `help.editor_keys` EN/RU) и `Ctrl+J=newline (\+Enter too)` в `/help`;
  `Shift+Enter`/`Ctrl+Enter` из брифа убраны — они работают только там,
  где терминал передаёт модификатор (Kitty keyboard protocol или
  `modifyOtherKeys`), и остаются в `/hotkeys` (фактические привязки),
  SPEC и руководствах RU/EN с оговоркой; `Alt+Enter` в терминалах без
  клавиатурного протокола приходит как `ESC+CR` и даёт новую строку, а в
  терминалах с протоколом — `app.message.followUp`. Golden-кадры
  пересобраны (`UPDATE_GOLDEN=1 go test ./internal/tui -run TestGoldenFrames`).
  Проверено живьём (tmux 3.5a): `Ctrl+J` даёт новую строку, `Alt+Enter`
  (`ESC+CR`) — тоже; `Shift+Enter`/`Ctrl+Enter` в tmux с
  `extended-keys off` неотличимы от `Enter`. Заведён вопрос Автору:
  если `Ctrl+J` не работает и в его терминале — клавишу перехватывает
  терминал/IDE (например, VS Code), это внешнее ограничение; проверить
  можно `\`+Enter (работает всегда) и `/hotkeys`. Push не выполнялся
  (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <tui-exit-banner-blank> — пустая строка перед баннером в exit-транскрипте (`D-133`)

- Замечание Автора: «При завершении работы и выводе банера, перед банером
  не хватает пустой строки». Первопричина: `filterExitTranscriptLines`
  отбрасывает ведущие пустые строки, а `formatFullscreenExitOutputMode`
  печатал транскрипт сразу после выхода из alternate screen — баннер
  прилипал к строке приглашения оболочки.
- Код: `internal/tui/tui.go` — `formatFullscreenExitOutputMode` пишет
  ведущий `"\r\n"` перед непустым exit-транскриптом (режим `transcript`);
  режим `resume-hint` не изменён.
- Тест: `TestFullscreenExitOutputLeadingBlankLineBeforeBanner`
  (`internal/tui/components_test.go`) — проверяет ровно одну ведущую
  пустую строку и неизменность `resume-hint`; до фикса FAIL (проверено
  временным откатом), после PASS.
- Документы: `doc/SPEC/SPEC-T-tui-pi-parity.md` §2.2,
  `doc/ai/quality/DECISIONS.md` `D-133`.
- Проверки: `go test ./internal/tui -run 'TestFullscreenExitOutput' -count=1`
  и `-run 'TestFullscreenExitOutput|TestPI' -count=1` PASS;
  `gofmt -l` пусто; `make blanklines-check` PASS (555 файлов).
  Полный `go test ./internal/tui -count=1` падает только на чужом WIP
  `TestApprovalTrustMenuFlowAndManageMenu` (новый инструмент `idx`) —
  к этому изменению не относится.
- Push не выполнялся (`D-07`).

## 2026-12-21 [Пн] (AI-ассистент) <debt-agent> — TD-018: индекс рабочего пространства `we` (`internal/idx`, `we idx`, инструмент `idx`, `we idx mcp`; PLAN-0088)

- Закрыт `TD-018` (P1, `PLAN-0088` S1–S5 в объёме `we`). Сделано:
  `internal/idx` (stdlib: Go AST-объявления `go/parser`/`go/ast`,
  md/txt/man заголовки/секции, карта пакетов; JSON-кэш `schema_version=1`
  вне git `${XDG_CACHE_HOME:-~/.cache}/we-idx/<hash>.json`, файл 0600,
  каталог 0700, атомарная запись, `O_NOFOLLOW`, лимиты; симлинки,
  двоичные файлы и секретные файлы не индексируются, редакция
  PEM/токенов/`password|secret|token|api_key|authorization`/`Bearer`);
  автосвежесть `LoadFresh` по размеру+`mtime`+git HEAD с инкрементальной
  пересборкой; CLI `we idx build|check|stats|search|sym|refs|file|map|docs|mcp`
  (`--root`/`--json`/`--limit`, `--maps` → `doc/ai/index`), справка и
  дерево `SPEC-W`; read-only инструмент агента `idx` (схема, лимиты,
  `IsError`, `no matches`, `read-all`/`all`/dir-гранты в `internal/perm`,
  `internal/core`, TUI/config choices); stdio MCP `we idx mcp`
  (JSON-RPC 2.0: `initialize` с эхом `protocolVersion`,
  `notifications/initialized`, `ping`, `tools/list`, `tools/call`,
  7 инструментов, `isError`, коды `-32700/-32600/-32601/-32602`); строка
  и JSON-поле `we doctor` состояния кэша; удалён `tools/weidx`,
  `make index` → `we idx build --maps`, `make index-test` →
  `go test ./internal/idx`; скилы `context-index`/`index-search` и
  `AGENTS.md` переписаны на `we idx`.
- Спецификация: `REQ-IDX-001..006`, `REQ-SEC-052`, `AC-IDX-001`;
  `SPEC.md` §4.7, `SPEC-D` §2.3/§2.4d, `SPEC-F` §2.3/§3, `SPEC-H`,
  `SPEC-Q`, `SPEC-R`, `SPEC-W`, `TRACE-MAP.tsv`/`TRACE.tsv` (PASS),
  `doc/ai/quality/EVIDENCE.tsv`; руководства RU/EN, FAQ, man `we.1`/
  `we.ru.1`.
- Тесты: `internal/idx` (фикстуры Go+md, симлинки, секреты, права кэша
  0600/0700, `O_NOFOLLOW`, свежесть правка/добавление/удаление, git HEAD,
  `TestPerformanceGuards` 201 080 строк, `TestServeMCPProtocol`,
  `TestMCPWithClient` через `pkg/mcp`, `TestInspectStates`),
  `internal/cmd` (`TestMain_IdxCLI/Help/MCP`, `TestMain_DoctorIdxState`),
  `internal/tools` (`TestBuiltinIdxTool*`), `internal/perm`/`internal/core`
  (read-only класс, обновлены счётчики read-all/all).
- Замеры (протокол `doc/ai/qa/0055.workspace-index.md`): «до» (`weidx`)
  0,257 с/826 903 Б/5100 decls/490 docs/34 pkgs, CLI p95 37,7 мс; «после»
  (P1 `we`) 0,178 с/1 602 028 Б/1045 files/5172 decls/4632 sections/490
  docs/36 pkgs, CLI медиана 23,7 мс p95 51,5 мс, in-process медиана
  17,8 мс p95 45,45 мс (≤50 мс — PASS); стенд 200 тыс. строк: сборка
  35 мс, кэш 125 881 Б, p95 7,96 мс; полнота `refs` ≥ grep-базы 5/5.
- Гейты: `gofmt -l -s internal pkg cmd tools` — пусто;
  `go test ./internal/idx ./internal/tools ./internal/perm ./internal/core
  ./internal/config ./pkg/mcp -count=1` PASS;
  `go test ./internal/cmd -run 'TestMain_Idx|TestMain_DoctorIdx'` PASS;
  `go test -race ./internal/idx -count=1` PASS; `make blanklines-check`
  (555 файлов), `trace-check`, `confdocs-check`, `docs-i18n-check`,
  `glossary-check`, `man-check`, `commands-check`, `command-map-check`,
  `code-docrefs`, `secdev-check`, `sast-gate`, `safe-go-scan`,
  `readme-check`, `index-test` — PASS; `debt_check.py --check` — только
  существующие DB-04 (TD-024, активный долг 12 > 3); `make check` доходит
  до `debt-check` и останавливается на этих DB-04; `go vet`/`go test ./...`
  по всему дереву упирается только в чужой WIP-артефакт другой сессии
  `build/metric-order/stage` (`undefined: session`) — к TD-018 не
  относится; `internal/tui`, `e2e`, `pkg/mcp`, `internal/idx`,
  `internal/cmd`, `tui-tmux-check` (59/59) — PASS.
- Остаток: S4/S5 вне репозитория `we` — A/B агента с индексом/без
  (протокол PLAN-0087, `TD-017`), пилоты P2…P5 (удаление локальных
  индексаторов, замеры, `AGENTS.md`/скилы, отчёт `ai-rnd`) и adoption
  opencode/pi/codewhale — `TD-019` (в работе; честно, не выполнялось в
  этом репозитории). Push не выполнялся (`D-07`).

## 2026-12-21 — README: удалены списки «ключевых слов для поиска»

- Запрос Автора: убрать из README ключевые слова для поиска — поисковые
  системы расценивают такой список как спам.
- Изменение (минимальный дифф): удалены разделы «Ключевые слова для поиска»
  (`README.md`) и «Search keywords» (`README.en.md`); остальной текст не
  менялся.
- Гейты: `make docs-i18n-check scaffold-check blanklines-check` — PASS;
  `git diff --stat` — только два README (20 удалений).
- Остаток: нет. Push не выполнялся (`D-07`).

## 2026-12-21 — README: добавлен ASCII-баннер проекта со слоганом

- Запрос Автора: поместить в README баннер (в т.ч. слоган).
- Изменение (минимальный дифф): в `README.md` и `README.en.md` сразу после
  заголовка добавлен блок кода с баннером `WE` и строкой слогана
  `We Extend the commons`; содержимое блока побайтно совпадает с
  `icon/we-ascii.txt` (plain-вариант баннера из `version.Banner(false)`,
  `D-52`); остальной текст не менялся.
- Гейты: `make docs-i18n-check scaffold-check glossary-check
  blanklines-check` — PASS (fences=62, links=34, broken=0).
- Остаток: нет. Push не выполнялся (`D-07`).

## 2026-12-21 — README: лёгкое SEO-описание и alt-текст эмблемы

- Запрос Автора: добавить лёгкое SEO-описание в README (без списков ключевых
  слов — поисковики читают такой список как спам).
- Изменение (минимальный дифф): в `README.md`/`README.en.md` под баннером
  добавлена одна строка естественного описания проекта (что, на чём,
  провайдеры, ключевые возможности) и изображение эмблемы
  `icon/we-icon.svg` с осмысленным alt-текстом (RU/EN); остальной текст не
  менялся.
- Гейты: `make docs-i18n-check scaffold-check glossary-check
  blanklines-check` — PASS (links=36, broken=0).
- Остаток: метаданные репозитория GitHub (About/Topics) — вне дерева,
  `gh` в среде нет; выполняет Автор вручную. Push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — критерий паритета с pi (`D-134`), аудит команд pi 1.10.0, синхронизация пилотов ai-rnd

- По вопросу Автора «У нас нет полного паритета по командам с pi? Нужно
  обсудить объем паритета…» проведён аудит по установленному pi 1.10.0
  (`pi --help`, help подкоманд, `dist/core/slash-commands.js`, `dist/
  extensions`, `docs/{settings,cli,rpc-commands}.md`) против `we`
  (`--help`/подкоманды, реестр TUI, `SPEC-W`/`SPEC-T`/`SPEC-C` §5,
  `PARITY.tsv`): `doc/ai/research/0020.parity-scope-pi-commands.md`.
- Автор подтвердил формулу (ответ «1») — зафиксировано `D-134`:
  паритет = паритет **возможностей**, не имён команд; паритет через
  более единообразную форму (`/settings`→`/config`+команды файлов,
  `/hotkeys`→`/keys list`, `/login|/logout`→`/auth`, `pi install`→
  `we install` `.we-pack` по `D-48`) = `match`; отсутствие возможности
  в принципе — `planned`/`accepted`/`out-of-scope`, но не `match`;
  объявленный в схеме ключ/команда без реализации — дефект «форма без
  возможности». Обновлены `SPEC-C` §5, `SPEC-T` §4.2.
- Находки аудита: A — паритет (CLI-опции pi 42/42; `auth`/`mcp` шире;
  `remove/uninstall/list`; 18 одноимённых TUI-команд; `/settings`,
  `/hotkeys`, `/login|/logout`, `/mcp`; `mcp`/`tool_search`); B —
  осознанно вне 0.0.1 (`/share`, `/bug`, `/llama` — `D-49`; расширенные
  RPC — `D-108`; канал обновлений `we update` — `P-038 accepted`;
  npm/git-пакеты — `D-48`; Windows-`powershell`; pi-специфичные
  `notices.*`/`cacheWarming`/`transport=websocket`/
  `compaction.modelOverrides`/`sessionShareDestination`); C — реальные
  пробелы: мёртвые pi-совместимые ключи `config.yaml` (`packages`,
  `extensions.paths/sources/catalogs/enabled/disabled/
  defaultPermissions`, `paths.extensionDir` — принимаются/валидируются,
  но рантайм их не использует; проверено `we config extensions.paths …`
  → `we ext list` → `no extensions found`), `skills`/`prompts`/`themes`
  и флаги `--skill/--prompt-template/--theme/--no-*` применяются только
  в `we tui`, `we run` их игнорирует; skills не анонсируются модели;
  `codemode` pi-расширения нет. Списки B/C и классификация строк
  `PARITY.tsv` — на решении Автора (ответ ожидается).
- Синхронизация пилотов ai-rnd (pull/commit/push по указанию Автора):
  `we` — `284d72d` (TD-018) + поздний `43ddc2b`, push `origin/develop`;
  `clear-ssh` — pull `409660f5..e16b5a27`, `make index` пересобран,
  коммит `9fde8322`, push в `github` и `origin`; `aurora-ns220` —
  коммит `d2fb847` (`doc/18`, ChangeLog/TODO/INDEX/17/bugs README), push;
  `cnet` — pull подтянул новые коммиты; `xlog` — локальная `main`
  разошлась с переписанным remote, backup-бранч `backup-local-20261221`
  и `reset --hard origin/main` (60f9d1a); `ai-rnd`, `cterm`,
  `hello-android` — актуально/чисто.
- Push: `we` `develop` отправлен (`D-07` — по явному указанию Автора на
  push после каждого закрытого пункта долга).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — паритет с pi: класс B — `out-of-scope` (`D-135`), класс C — реализован

- Ответы Автора: «п.2 Если мы пока что-то не берем, то не берем вообще.
  Не копим тех.долг. п.3 твои предложения берем» — зафиксировано `D-135`
  (`DECISIONS.md`): класс B фиксируется `out-of-scope` (не «вне 0.0.1»,
  не `planned`, не тех.долг): `/share`, `/bug`, `/llama` (`D-49`),
  расширенные RPC (`D-108`), канал обновлений (`P-038`), npm/git/URL
  источники пакетов (`D-48`), Windows-`powershell`, pi-специфичные
  `notices.*`/`cacheWarming`/`transport=websocket*`/
  `compaction.modelOverrides`/`sessionShareDestination`, `codemode`
  (нужен JS/TS-рантайм, у `we` нет Node по `D-48`; `tool_search` закрывает
  отложенные MCP-инструменты).
- Класс C реализован (субагент `opencode-go/deepseek-v4.1-flash` по
  инвентаризации `bigpc-q4/qwen4-35b-a3b`, проверено гейтами):
  - `internal/config/resources.go` — `EffectiveAgentDir`,
    `EffectiveExtensionDir`, `ResolveResources` (локальные `packages` с
    `package.json` `pi`-манифестом/глобами/фильтрами/`autoload`,
    `extensions.paths/sources/catalogs`, предупреждения о нелокальных
    источниках), `NormalizeDefaultPermissions`/`ApplyDefaultPermissions`.
  - `internal/resources/resources.go` — общий резолвер ресурсов для
    `we run` и `we tui` (config/пакеты/discovery/флаги/`--no-*`),
    `ExpandCommand`, `SkillCatalog`.
  - `pkg/ext`: `Skill.DisableModelInvocation` (`disable-model-invocation`),
    `ExtensionEnabled` (config `extensions.enabled/disabled` + state),
    boolean `fs` capability.
  - `internal/core`: `Options.Skills`/`SkillCatalogEntry`, блок
    `<available_skills>` в system prompt (`buildSystemPrompt`/`NewAgent`/
    `PreviewRequest`), только при наличии `read`-инструмента.
  - `internal/{cmd,tui}`: discovery/`ext list`/`ext_runtime`/MCP/TUI/
    doctor используют разрешённые каталоги, пакеты и фильтры; `we run`
    грузит skills/prompts/themes и разворачивает `/template args` и
    `/skill:<name> args` в text/json/rpc; `we doctor` показывает
    каталоги/пакеты/счётчики/предупреждения; тема — только интерактивный
    TUI (справка уточнена).
  - `PARITY.tsv`: `P-038` → `out-of-scope`; новые `P-040..P-049` —
    `match` (P-040 CLI-поверхность pi, P-041 24 TUI slash-команды,
    P-045 pi-совместимые ключи ресурсов, P-046 каталог skills),
    `out-of-scope` (P-042 `/share`/`/bug`, P-043 `/llama`, P-044 RPC,
    P-047 `codemode`, P-048 npm/git/URL источники, P-049 Windows
    `powershell` и pi-специфичные настройки); `make parity` — ok
    (rows=49 match=42 accepted=0 out=7).
  - Документация: `SPEC-C` §5 (`D-134`/`D-135`), `SPEC-D`, `SPEC-T`,
    `manual.{ru,en}.md`, README пакетов (`make readme`), протокол
    `doc/ai/qa/0056.parity-gaps-class-c.md`; `STATE`, `AGENT-LOG`.
  - Проверки: `go test ./internal/config ./internal/resources
    ./internal/cmd ./internal/tui ./internal/core ./pkg/ext -count=1` —
    PASS; `gofmt`, `make blanklines-check commands-check command-map-check
    docs-i18n-check trace-check confdocs-check code-docrefs man-check
    readme-check parity` — PASS.
- Push: `we` `develop` отправлен (`D-07` по указанию Автора).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — TD-019 закрыт: доступ других агентов к индексу `we` (PLAN-0089 S4–S5)

- Закрыт `TD-019` (P1): субагент `opencode-go/deepseek-v4.1-flash` по
  инвентаризации `bigpc-q4/qwen4-35b-a3b` выполнил S4/S5 PLAN-0089,
  проверено мной по файлам/артефактам/гейтам.
- S4: `doc/manual/manual.{ru,en}.md` — подразделы «Подключение других
  агентов (opencode, pi, codewhale)» (MCP-сниппеты: pi `mcp.json` с
  `exposure: direct`, opencode `mcp.servers.weidx`, codewhale `mcp.json`)
  и «Навигация по репозиторию (шаблон)»; `ai-rnd/templates/NAVIGATION.md`
  (+ Makefile, REGULATION §7.5/таблица C, `doc/ai/DOCS-INVENTORY.txt`,
  `templates/AGENTS.md`); разделы «Навигация по репозиторию» добавлены в
  `AGENTS.md` пилотов cterm, cnet, clear-ssh, xlog, aurora-ns220
  (+ ChangeLog.ai в aurora-ns220 по правилу репозитория).
- S5 (живой замер, пилот `cterm`, модель `opencode-go/deepseek-v4.1-flash`):
  adoption 3/3 — pi 1 вызов `mcp__weidx__symbol`, opencode 1 вызов
  `weidx.symbol` (Code Mode), codewhale 1 успешный `mcp_weidx_symbol`
  (после ошибки имени инструмента и `tool_search`), все ответили верно
  `pkg/fyneterm/widget.go:294`; A/B на pi (3 вопроса × 3 варианта):
  A (индекс+инструкция) — 3/3, шаги 2,00, tool calls 1,00, 21 448 токенов;
  B (`--no-mcp --no-context-files`) — 3/3, 2,33, 1,33, 4 829; C (только
  инструкция, `--no-mcp`) — 0 вызовов индекса, 2/3, 23 801. Вывод: индекс
  уменьшает шаги и повышает точность, но при n=1 и малом репозитории
  токенов больше (схемы MCP + AGENTS.md) — зафиксировано в протоколе как
  вывод, не как долг; инструкция без MCP не переключает модель на CLI.
  Артефакты `build/debt/td019-live/` (не коммитятся); пользовательские
  конфиги агентов (~/.pi/agent/mcp.json, ~/.config/opencode/opencode.jsonc,
  ~/.codewhale/mcp.json + `[extension_host] node` ≥22.19) вне git.
- Протокол `doc/ai/qa/0057.index-other-agents.md`; PLAN-0089 — ВЫПОЛНЕНО,
  `plans/README.md`; `TECH-DEBT.md` TD-019 ЗАКРЫТ + журнал, сводка
  пересчитана (`debt_check.py --update`: активный 11, `DB-04` — TD-024 и
  11 > 3); `STATE.md`.
- Доп. исправление: в коммит `d97bbff` (D-135) не попали файлы `pkg/ext`
  (`skills.go`, `state.go`, `lua.go`, `state_filter_test.go`, README) —
  добавлены отдельным коммитом; также включена правка `ChangeLog`
  (опечатка, правка Автора) как есть (`D-08`).
- Проверки: `make blanklines-check docs-i18n-check trace-check man-check
  readme-check commands-check command-map-check parity glossary-check` —
  PASS; коммиты и push в `origin/develop`, пилоты и `ai-rnd` — отдельными
  коммитами и push (по указанию Автора).

## 2026-12-22 [Вт] (AI-ассистент) <debt-agent> — передача контекста перед пересборкой/перезапуском `we`

- По указанию Автора («Сохрани конткест, хочу передапустить we после
  пересборки»; «После перезапуска мы должны продолжить устранять тех.долг
  до конца с использованием субагентов») контекст сохранён в рабочих
  документах:
  - `doc/ai/STATE.md` — новый раздел «Текущий контекст (передача сессии
    2026-12-22, перед пересборкой/перезапуском `we`)»: где мы (ветка/
    коммиты/чистое дерево/`bin/we` пересобран), что сделано в сессии
    (`TD-005`, `TD-009`, `TD-016`, `TD-018`, `TD-019`, `D-134`/`D-135`,
    паритет класса C, синхронизация пилотов), текущий техдолг (активно 11,
    FIFO, блокеры/решения Автора), договорённости «как работать дальше»
    (продолжать закрывать техдолг до конца с субагентами
    `opencode-go/deepseek-v4.1-flash` + локальная `bigpc-q4/qwen4-35b-a3b`
    для мелких задач, по одному пункту, `commit && push` после каждого,
    гейты, окружение агентов/MCP/моделей), обновлены шапка (`Стадия`,
    `Push`).
  - `TODO.md` — актуализирован под текущий техдолг (убраны закрытые
    `TD-016`/`TD-019`, добавлены `TD-017`, `TD-023`, `TD-028`, `TD-029`,
    `TD-026`/`TD-027`/`TD-013` и ждущие решения Автора `TD-014`/`TD-020`/
    `TD-021`/`TD-024`).
- `make build` — `bin/we` пересобран из `develop` (см. `./bin/we
  version`); `make index`/гейты — PASS; сводка долга — активный 11
  (`DB-04`: `TD-024` заблокирован, 11 > 3).
- Push: `we` `develop` отправлен.

## 2026-12-22 [Вт] (AI-ассистент) <docs-md01> — `make docs`: исправлено `MD-01` (ложное срабатывание чекера на переносе абзаца) в `manual.ru.md`; BUG-0079

- Повод — сообщение Автора: `make docs` завершается с
  `MD-01 /tmp/build-docs.XXXX/manual.md:469: list after paragraph without
  blank line`, `build-docs.sh: WARN: failed: manual.* (MD-01)`,
  `make: *** [Makefile:271: docs] Ошибка 2`.
- Первопричина (подтверждена): `doc/manual/manual.ru.md:469-470` — абзац
  таймаутов/ретраев перенесён по ~78 колонкам так, что строка 470
  начинается с `2) с backoff/отменой; …` (продолжение фразы «…в пределах
  `retry.maxRetries` (по умолчанию 2)»). `scripts/build-docs.sh` прогоняет
  каждый собранный md через `../ai-rnd/tools/check-md-lists.py`, а его
  эвристика (`^\d+[.)]\s+` после строки абзаца) видит здесь нумерованный
  список без пустой строки перед ним. EN-руководство и остальные md
  сборки чистые (`findings=0`).
- ДО: `python3 ../ai-rnd/tools/check-md-lists.py --check
  doc/manual/manual.ru.md` → `MD-01 doc/manual/manual.ru.md:469: list
  after paragraph without blank line`, `md-list-check: files=1,
  findings=1`, exit 1 (то же на извлечённом HEAD-блобе
  `git show HEAD:doc/manual/manual.ru.md`).
- Исправление (минимальный дифф, 2 строки одного абзаца; чекер, гейт и
  Makefile не менялись): `2)` перенесено на строку 469
  (`…пределах `retry.maxRetries` (по умолчанию 2)`), строка 470
  начинается со `с backoff/отменой; …`; смысл, RU-формулировки и ширина
  строк (76/66) сохранены, `manual.en.md` не правился.
- ПОСЛЕ: чекер по `manual.{ru,en}.md`, `extensions.{ru,en}.md`,
  `doc/release/*.md` → `md-list-check: files=8, findings=0`, exit 0;
  `make docs` → exit 0, `build-docs.sh: done: 8 file(s) in
  dist/docs/0.0.1`, `man pages copied: dist/docs/0.0.1/man`, строк
  `WARN:`/`MD-01` в выводе нет (grep — 0).
- Гейты: `make docs-i18n-check` — ok (pairs=4, markdown=3, man=1,
  headings=140, fences=76, tables=24, links=36, keys=362, manifest=4),
  `man-check` — ok (EN+RU), `blanklines-check` — ok (573 files),
  `glossary-check` — PASS (docs=61, rules=9), `scaffold-check`,
  `commands-check`, `parity-check`, `trace-check`, `code-docrefs`,
  `secdev-check`, `sast-gate`, `safe-go-scan` (errors=0),
  `arch-check`, `config-matrix-check`, `textual-toolcall-check`,
  `idea-check` — PASS.
- `make check` целиком — код 2, но не из-за правки: `debt-check` —
  предсуществующий красный флаг `DB-04` (`TD-024` заблокирован, активный
  долг 8 > 3; `doc/ai/debt/TECH-DEBT.md` в HEAD `b1178ed`, не менялся);
  в первом прогоне был также транзиентный сбой `command-map-check`
  (`TestCommandMapOperationParity`: `fileCommandSpecs "redaction"`,
  `config host operation init/path/migrate/reset/edit`) от чужих
  незакоммиченных правок в `internal/cmd`/`pkg/menu` — при повторном
  прогоне и отдельно `make command-map-check` PASS.
- Оформление: дефект
  `doc/ai/bugs/0079.manual-ru-md01-list-false-positive.md` (статус
  ИСПРАВЛЕН, регресс — штатный гейт `make docs` + чекер, ДО/ПОСЛЕ).
- Обобщаемый урок (кандидат на возврат в `ai-rnd`, сам `ai-rnd` не
  правился): эвристика `check-md-lists.py` даёт ложное срабатывание,
  когда перенос абзаца ставит в начало строки `N)`/`N. ` как продолжение
  фразы; предложено учитывать незавершённость предыдущей строки
  (незакрытая скобка/отсутствие знака конца фразы) — отдельным изменением
  по регламенту `ai-rnd`.
- Push не выполнялся (по указанию Автора и `D-07`); `agents/STATUS` —
  координация, `dist/` — в `.gitignore`.

## 2026-12-22 [Вт] (AI-ассистент) <index-maps> — гейт `make index-check`: карты `doc/ai/index` соответствуют дереву (`REQ-IDX-007`), обновление карт, заголовки front matter (протокол QA 0059)

- Повод — сообщения Автора: «Почему `DOCS.txt` устарел? Как этого
  избежать в будущем?» → «Сделай. Исправь на будущее. Готовь передать
  урок к ~/work/ai-rnd. Потом commit && push в оба проекта».
- Причина устаревания: карты `doc/ai/index/{PACKAGES,DOCS,README}.txt`
  пересобирались только вручную (`make index` = `we idx build --maps`),
  гейта свежести не было (`index-test` — юнит-тесты `internal/idx`,
  `we idx check` проверяет кэш вне git, `pre-commit` — только размер
  пака), а строки `# commit:`/`built:` в шапке делали пересборку всегда
  «грязной» → обновление батчем (`docs(index): …`) и забывалось.
  Замер: 501 запись в `DOCS.txt` при 452 отслеживаемых md — отсутствовали
  5 документов (`bugs/0076…0079`, `qa/0058`), 11 устаревших `LINES`
  (`AGENT-LOG.md` 6375→6558, `manual.ru.md` 1523→1577, `SPEC.md`
  2208→2234, `STATE.md` 3330→3370, …), `PACKAGES.txt` перегенерирован
  (staged) без `DOCS.txt`; у 8 скилов `TITLE` = `---` (YAML front matter).
- Сделано:
  - `internal/idx/build.go`: `WriteMaps` разделён на `RenderMaps(idx) Maps`
    (рендер в памяти) + запись; новый `CheckMaps(root, idx)` — сверка
    карт с файлами `doc/ai/index` без записи, игнорируя `# commit:`/`built:`
    (`normalizeMapHeader`), строки `doc/ai/index/<файл>: missing|out of date`.
  - `internal/idx/build.go`: `parseDocFile` пропускает ведущий блок YAML
    front matter (`---` … `---`) — заголовки скилов в `DOCS.txt` стали
    осмысленными.
  - `tools/indexmaps` (новый): `go run ./tools/indexmaps -root .` — код 0
    (карты соответствуют дереву), 1 (дрейф + подсказка `make index`),
    2 (ошибка); `main_test.go`, `README.md`/`README.txt` (godocmd /
    `go doc -all`).
  - `Makefile`: цель `index-check` (в `.PHONY` и в зависимостях `check`).
  - `doc/SPEC/SPEC.md`: `REQ-IDX-007 (MUST)`; `doc/SPEC/TRACE-MAP.tsv`
    (строка `REQ-IDX-007 PASS`) и `doc/SPEC/TRACE.tsv` (`spectrace -write`);
    `doc/SPEC/SPEC-D-interfaces.md` (пункт «Карты `doc/ai/index/`»);
    `doc/SPEC/README.md` (таблица проверок); `AGENTS.md` §5
    (`make index-check`).
  - Карты обновлены: `make index` — `1085 files, 5404 decls, 508 docs,
    38 packages`.
- Проверки: ДО — `go run ./tools/indexmaps -root .` → `PACKAGES.txt: out
  of date`, `DOCS.txt: out of date`, код 1; ПОСЛЕ — `make index-check` →
  `indexmaps-check: ok (static maps match the tree)`, код 0;
  `go test ./internal/idx ./tools/indexmaps ./internal/cmd -run
  'TestCheckMaps|TestFrontMatterTitle|TestMain_Idx|TestBuildAndQuery'
  -count=1` — PASS; `make trace-check blanklines-check code-docrefs
  scripts-check index-test` — PASS; `gofmt -l`/`go vet` — чисто.
- Протокол: `doc/ai/qa/0059.index-maps-gate.md`.
- Урок для `ai-rnd`: «генерируемый артефакт без гейта свежести
  деградирует молча» — передан в `ai-rnd` отдельным изменением.
- Push: `we` `develop` (по указанию Автора).
## 2026-12-22 [Вт] (AI-ассистент) <coding-go> — D-152: `interface.go` только для обособленного компонента; удалены пустые `interface.go`

- Основание — указания Автора: «Откорректируй CODING-STANDARD (Go) так,
  чтобы не создавались пустые файлы "interface.go". Данные файлы НУЖНО
  создавать ТОЛЬКО, если в пакете описан обособленный компонент (Класс) с
  публичным интерфейсом, который нужно подчеркнуть»; «Удали все пустые
  файлы interface.go. Посмотри как это сделано в ~/work/cnet».
- Сделано:
  - `doc/CODING-STANDARD.md` (версия 0.3, дата 2026-12-22): §3.3/§3.3a —
    `interface.go` создаётся ТОЛЬКО для обособленного компонента (класса)
    с публичным интерфейсом/контрактом, который нужно подчеркнуть;
    пустой `interface.go` (только `package` и комментарии-заглушки)
    запрещён; без такого компонента файл не создаётся, контрактные
    комментарии — в `doc.go`/go doc профильных файлов; §15 дополнен
    пунктом проверки ревью-чек-листа;
  - удалены пустые `interface.go` (в `cnet` пустых нет — файл содержит
    объявления контракта и/или `var _ Iface = (*Type)(nil)`):
    `cmd/we/interface.go`, `pkg/bytesize/interface.go`,
    `pkg/redact/dict/interface.go`, `pkg/redact/detect/interface.go`,
    `pkg/redact/transform/interface.go`;
  - `doc/ai/quality/DECISIONS.md` — `D-152`; `make index` — карты
    `doc/ai/index` обновлены.
- Проверки: `make blanklines-check` — PASS (660 файлов); `go test
  ./pkg/bytesize/... ./pkg/redact/... ./cmd/we/... -count=1` — PASS;
  `make index-check` — PASS.
- Остаток: нет. Push не выполнялся (`D-07`).
## 2026-12-22 [Вт] (AI-ассистент) <coding-go> — D-153/D-154: многострочные комментарии в `doc.lua` и стандарт Lua в руководствах; аудит Go-стандарта

- Основание — указания Автора: «в CODING-STANDARD-LUA добавим рекомендацию о
  том, что в doc.lua можно использовать многострочные комментарии и убедимся,
  что luadoc их поддерживает»; «Сведения о принятом/рекомендованном
  стандарте кодирования для lua расширений должен попасть и в
  extensions.*.md»; ранее — «Проверь по всему коду выполнение go стандарта.
  Есть подозрения, что где-то остались пустые файлы interface.go, не везде
  добавлены пробелы перед строкой go-doc комментариев».
- Сделано (Lua, `D-153`):
  - `doc/CODING-STANDARD-LUA.md` (редакция 0.2): в §3/§5 обзор `doc.lua`
    можно писать строками `---` или многострочным комментарием
    `--[[ ... ]]`/`--[=[ ... ]=]` (для текста с абзацами рекомендуется);
    `luadoc` собирает обзор из обоих видов, пример в §5 обновлён;
  - `internal/luadoc/generate.go`: `overviewOf` — сбор обзора `doc.lua` из
    `---` и длинных комментариев Lua в порядке следования (содержимое без
    ограничителей; после закрытия допустим только комментарий/пусто);
    код в `doc.lua` по-прежнему запрещён; тест
    `TestGenerateMultilineDocOverview` (`internal/luadoc/generate_test.go`);
  - `doc/manual/extensions.ru.md`/`extensions.en.md`: раздел «Стандарт
    кодирования Lua»/«Lua coding standard» со ссылкой на профиль и
    краткими правилами (файлы/маркеры, `---`/`---@`, многострочный
    `--[[ ... ]]` в `doc.lua`, имена, тесты, `luadoc`/`luatest`).
- Сделано (аудит Go, `D-154`):
  - пустых `interface.go` нет: 20 файлов, у всех объявления; файлы только
    с контрактными типами (10 пакетов) — на усмотрение Автора;
  - нарушений пробелов перед go-doc комментариями не найдено; закрыта
    дыра гейта: `tools/blanklines` отсчитывает `prevEnd` от конца
    package-клаузы (первое объявление без импортов), тест в
    `tools/blanklines/main_test.go`;
  - `tools/confdocs/main.go`: пустая строка после `// File:` отделяет
    заголовок от package-комментария; `README.md`/`README.txt` пакета
    перегенерированы (строка `File: "main.go"` ушла);
  - остаток (не в этой правке): 76 файлов без `// EOF:` (64 тестовых),
    пакеты без `doc.go` — долг по §3.2/§3.3.
- Проверки: `make lua-check` (luadoc/luatest/beep) PASS;
  `make docs-i18n-check` PASS (pairs=4, links=40); `make blanklines-check`
  PASS (687 файлов); `make confdocs-check` PASS; `go test
  ./tools/blanklines ./tools/confdocs ./internal/luadoc -count=1` PASS;
  `make readme-check` — только `pkg/mermaid` (чужая незакоммиченная
  работа).
- Остаток: долг по `// EOF:`/`doc.go` (см. `D-154`). Push не выполнялся
  (`D-07`).
## 2026-12-22 [Вт] (AI-ассистент) <coding-go> — D-155: зрелость Lua API и пилот `extensions/todo`

- Основание — указания Автора: «Какие самые популярные расширения для pi,
  opencode, которые мы могли бы предложить для пилотной отработки lua
  расширений we?»; «Нам нужно обязательно оценить зрелость Lua API, а для
  этого важно реализовать какие-либо практически полезные расширения для
  сообщества».
- Сделано:
  - исследование `doc/ai/research/0024.lua-api-maturity-pilot.md`:
    популярные категории pi/opencode (уведомления, guardrails/защита путей,
    память/handoff, todo/plan, контекст/стоимость, git-checkpoint,
    web-инструменты, роутер моделей, правила, OAuth-провайдеры) и матрица
    реализуемости в Lua; аудит фактических API/ограничений по коду;
  - пилот `extensions/todo/` (`manifest.yaml`, `main.lua`, `doc.lua` на
    многострочном `--[[ … ]]`, `main_test.lua`, сгенерированные
    `README.md`/`README.txt`): инструмент `todo_write`, команда `/todo`
    (`list|add|done|undone|rm|clear`), TUI-виджет под редактором, хранение
    `todos:<session_id>` в `we.storage`, хуки `session_start`/
    `session_shutdown`, fail-closed валидация и работа без UI;
  - `D-155` в `doc/ai/quality/DECISIONS.md`; `doc/ai/STATE.md`.
- Проверки: `go run ./tools/luatest extensions/todo` — 9/9 PASS;
  `go run ./tools/luadoc extensions/todo` — README сгенерированы;
  `make lua-check` PASS; `./bin/we ext lint extensions/todo` — ok;
  `./bin/we run --no-session --no-mcp --no-extensions --no-skills
  --no-context-files --extension extensions/todo --preview-request 'hi'` —
  `todo_write` в списке инструментов.
- Остаток: блокеры API для следующих пилотов (хуки без результата,
  таймаут/схема манифеста, exec, сеть, время, контекст сессии) — в
  `0024`/`D-155`; push не выполнялся (`D-07`).

## 2026-12-22 [Вт] (AI-ассистент) <coding-go> — D-156: `make install` кладёт MCP-серверы в `share/we/mcp`

- По указанию Автора («при инсталяции MCP сервера нужно не помещать в
  bin. они должны быть вероятно в share/we/mcp»; «я говорю про пути
  инсталяции для `make install`») раскладка `make install` изменена:
  `bin` — только `we`; `we-mcp-firefox`/`we-mcp-chromium` →
  `share/we/mcp` (`MCPDIR ?= $(DATADIR)/mcp`), `uninstall` удаляет их
  оттуда и снимает пустой каталог.
- Чтобы серверы вне `PATH` подключались по имени (`command: we-mcp-firefox`
  в `servers.yaml`/`mcp.yaml`), добавлено разрешение имени команды
  stdio-сервера — `pkg/mcp.ResolveCommand` (`pkg/mcp/resolve.go`, вызов в
  `StartStdio`): `command` с `/` как есть; имя без разделителя — `PATH` →
  `<agent dir>/mcp` (`~/.we/mcp`) → `share/we/mcp` рядом с исполняемым
  файлом `we`; только обычный файл с битом `x`; ненайденное имя не
  меняется. Норма — `doc/SPEC/SPEC-D-interfaces.md` §5.4, решение `D-156`.
- Документация RU+EN: `README.md`/`README.en.md`,
  `doc/manual/manual.ru.md`/`manual.en.md` (раздел «Установка»),
  `doc/manual/extensions.ru.md`/`extensions.en.md` (примеры
  `we-mcp-firefox`/`we-mcp-chromium` и чек-лист), `extensions/firefox/README.md`
  (установка в `~/.we/mcp` вместо `/usr/local/bin`),
  `extensions/chromium/README.md`; README пакета `pkg/mcp` перегенерирован
  (`make readme`).
- Проверки: `go test ./pkg/mcp -count=1` PASS (`resolve_test.go`:
  приоритет `PATH`, `~/.we/mcp`, неисполняемый файл, системный каталог от
  `os.Executable`, `StartStdio` с сервером из `~/.we/mcp`);
  `make install DESTDIR=<stage>` — в `bin` только `we`, серверы в
  `share/we/mcp` (лог `build/d156/install.log`); `make uninstall
  DESTDIR=<stage>` — серверы удалены; `<stage>/usr/local/bin/we mcp probe
  fake` с `command: we-mcp-fake` из `<stage>/usr/local/share/we/mcp` —
  PASS, без файла в каталоге — FAIL `executable file not found in $PATH`
  (лог `build/d156/probe.log`). Push не выполнялся (`D-07`).
## 2026-12-22 [Вт] (AI-ассистент) <coding-go> — D-157: корневой `ROADMAP.md` (план развития и хронологическая история)

- Основание — указание Автора: «Зафиксируй данное исследованиям. Вероятный
  план развития. 1. Расширяем lua API …, 2. Реализуем todo и plan-mode,
  3. далее handoff/git-checkpoint/git-commit/guard/model-router. Этапы 1 и
  2 обязательный. Этап 3 по мере возможности (не техдолг, а ROADMAP) …
  новый документ ROADMAP.md в корне проекта. Нужно закрепить данный
  документ спецификацией … полную историю развития всего проекта в одном
  файле … краткость».
- Сделано:
  - `ROADMAP.md` в корне: формат Now/Next/Later + хронология по датам
    (`DONE <дата>`); этап 1 — Lua API для всех популярных расширений
    `0024` (NOW, обязательный), этап 2 — `todo` (DONE 2026-12-22) и
    `plan-mode` (NEXT, обязательный), этап 3 — `handoff`, `git-checkpoint`,
    `git-commit`, `guard`, `model-router` (LATER, ROADMAP, не техдолг);
    история 2026-12-19…22 по основным вехам;
  - `doc/ai/research/0024.lua-api-maturity-pilot.md` §4 — план закреплён
    как «Вероятный план развития (D-157; ROADMAP.md)»;
  - SPEC: `REQ-DOC-033` (`SPEC.md` §4.10), `AC-DOC-06` (`SPEC-Q`),
    `SPEC-N` (строка `ROADMAP.md`), `SPEC-M` (корневой артефакт),
    `TRACE-MAP.tsv`/`TRACE.tsv` (`make trace`);
  - гейты/ссылки: `ROADMAP.md` в `scripts/check-scaffold.sh` (`required`)
    и `scripts/check-glossary.py` (`DOC_FILES`), ссылки в `README.md`/
    `README.en.md`.
- Проверки: `make check` (scaffold/links/glossary/trace/index/…) — PASS;
  `make trace`, `make index`.
- Остаток: этапы 1–2 — обязательные (NEXT), этап 3 — LATER. Push не
  выполнялся (`D-07`).
## 2026-12-23 (AI-ассистент) <coding-go> — BUG-0096: guard отклонял `grep` с `\|shutdown` как пайп в шелл

- Основание: сообщение Автора с логом `command rejected:
  dynamic/obfuscated shell construct "|sh"` на штатном `grep -n "…\|shutdown\|…"`;
  указания Автора: «Заводи BUG и исправляй», «Спецификацию сжато уточни».
- Первопричина: `internal/tools/guard.go` `checkShellObfuscation` искал
  подстроки `| sh`/`|sh`/`| bash`/`|bash`/`| zsh`/`|zsh` в сырой строке
  команды до её разбора (`0808dcf`), поэтому `\|shutdown` в шаблоне `grep`
  давал совпадение `|sh`.
- Исправление: `shellPipeToShellConstruct` — скан с учётом `'…'`, `"…"`,
  `\`; пайп (`|`, `||`, `|&`) в интерпретатор оболочки определяется по
  оператору вне кавычек, токен приводится к basename и сверяется с
  `shellCommands`; покрытие расширено (`| /bin/sh`, `| "zsh"`, `|& sh`).
- SPEC: `REQ-SEC-032` (`SPEC-F`) — разбор синтаксиса оболочки MUST
  учитывать кавычки и экранирование (`|` в кавычках/`\|` — литерал);
  пайп в интерпретатор оболочки запрещён; подстановки и hex-экранирование
  остаются запрещёнными всегда (fail-closed).
- Тесты: `Test_GuardBashQuotedPipeIsNotShellPipe` (падал ДО, проходит
  ПОСЛЕ) и 7 негативных кейсов в `Test_GuardBashCommandDenials`;
  артефакты `build/bugs/0096/repro-before.txt`, `repro-after.txt`.
- Отчёт: `doc/ai/bugs/0096.guard-pipe-to-shell-false-positive.md`
  (номер `0095` занят параллельной работой по показу redaction в TUI,
  `doc/ai/bugs/0095.redaction-masked-local-display.md`).
- Проверки: `go test ./internal/tools -count=1` PASS;
  `make blanklines-check`, `sast-gate`, `secdev-check`, `trace-check`,
  `scaffold-check`, `index-check` — PASS; `make check` останавливается на
  `safe-go-scan` из-за 3 предсуществующих D-001 в `internal/log/rotating.go`
  (baseline=0, коммит `3e4a6c8`, к BUG-0096 не относится; лог
  `build/bugs/0096/gates.txt`). Push не выполнялся (`D-07`).

## 2026-12-23 (AI-ассистент) <plan-mode> — `extensions/plan-mode`: read-only режим планирования (ROADMAP NEXT)

- Основание: `D-157` (`ROADMAP.md` NEXT обязательный `plan-mode`), план
  `0101` §5; API этапа 1 (`tool_call_before`, `request_append`,
  `we.session.state`, `we.ui`) уже реализованы.
- Сделано: `extensions/plan-mode` 0.1.0 (`manifest.yaml`, `main.lua`,
  `doc.lua`, `main_test.lua`, сгенерированные README): read-only фильтр
  `tool_call_before` (разрешены только `read`, `grep`, `find`, `ls`, `idx`,
  `web_search`, `web_fetch`, `plan_write`; заблокированы `write`, `edit`,
  `bash`, `agent`, `mcp__*`, неизвестные — fail-closed), команда `/plan`
  (`on|off|execute|clear|status|done N|undone N`, bare toggle), инструмент
  `plan_write`, контекст плана/исполнения через `request_append("input")`,
  `[DONE:n]` в `message_end`, виджет над редактором, branch-aware состояние
  в `we.session.state`, флаг `--plan`.
- Тесты: 13 Lua-тестов (`go run ./tools/luatest extensions/plan-mode`),
  Go-интеграция `TestRunPlanModeBlocksWriteTools`
  (`internal/cmd/ext_plan_mode_test.go`: под `--plan` вызовы `write` и
  `bash` не создают файлы, без флага создают), tmux `UI-092`
  (`scripts/tui-tmux-test.py`, `doc/ai/qa/TUI-CHECKS.tsv`: виджет,
  блокировка записи, `/plan off`, успешная запись).
- Документация: `ROADMAP.md` (plan-mode DONE), `doc/ai/plans/0101`,
  `doc/ai/research/0024`, `STATE.md`, `.agents/skills/we-tui-testing`
  диапазон `UI-001..092`; README расширения перегенерированы `luadoc`.
- Проверки: `./bin/we ext lint extensions/plan-mode` — ok;
  `go run ./tools/luadoc -check extensions/plan-mode` — ok;
  `go run ./tools/luatest extensions/plan-mode` — 13/13 PASS;
  `go test ./internal/cmd -run TestRunPlanModeBlocksWriteTools` — PASS;
  tmux `UI-092` — PASS (изолированный прогон, артефакт
  `build/tui-tmux92/UI-092.txt`); `make blanklines-check` — PASS.
- Остаток: полный `make check` — до коммита; общие SPEC/журналы ведутся
  параллельной сессией (см. `agents/coord.sh`).

## 2026-12-23 (AI-ассистент) <lua-sqlite> — SQLite Lua API: изолированные базы, квота, FTS5 (ADR-0059, PLAN-0105)

- Основание: `ROADMAP.md` NOW SQLite, `PLAN-0101` §4 (`D-157`); драйвер
  выбран по `RS-0028`: `zombiezen.com/go/sqlite` v1.4.2 (ISC,
  внутри `modernc.org/sqlite` v1.37.1, SQLite 3.49.2) — pure Go без CGO,
  ≈5,6 МБ stripped Linux/Windows, RSS ≈11,6 МБ, есть `SetAuthorizer`;
  `modernc.org/sqlite` v1.60.1 (6,66/6,44 МБ) не даёт authorizer и
  пропускает `ATTACH`; `mattn/go-sqlite3` требует CGO.
- Реализовано: `permissions.db: true`, `permissions.limits.db-max-mb`
  (1..256, умолч. 32); `we.db.open(name)`/`we.db.list()` и handle
  `exec(sql, params?)`, `query(sql, params?, max_rows?)` (500/5000 строк,
  4 МиБ), `transaction(fn)` (`BEGIN IMMEDIATE`, `tx` с
  `exec/query/user_version/set_user_version`), `user_version()`/
  `set_user_version(n)`, `close()`; NULL — отсутствующее поле, целые вне
  ±(2^53−1) — строка, BLOB — Lua-строка; `ext-db/<ext>/<name>.sqlite`
  (0700/0600, `ValidateName`, `Lstat`, симлинки отклоняются); authorizer
  запрещает ATTACH/DETACH, PRAGMA кроме `user_version`/`wal_checkpoint`/
  `data_version`, vtab не `fts5`, SQL-сканер — `VACUUM`/`PRAGMA`/
  `load_extension`/несколько операторов; `SetDefensive(true)`,
  `foreign_keys=ON`, WAL, `busy_timeout`, `Limit*`, `SetInterrupt(ctx)`,
  `max_page_count` + проверка размера `*.sqlite*`, ≤4 handle, закрытие на
  выгрузке.
- Файлы: `pkg/ext/db.go`, `pkg/ext/db_lua.go`, `pkg/ext/lua.go`,
  `pkg/ext/ext.go`, `pkg/ext/db_test.go`; `internal/cmd/ext_db.go`,
  `internal/cmd/ext_db_test.go`, `internal/cmd/ext_host.go`,
  `internal/cmd/ext_runtime.go`; `go.mod`/`go.sum` (+`pkg/EXTERNAL.md`);
  SPEC (`SPEC-D` `REQ-EXT-062`, `SPEC-Q` `AC-EXT-14`, `SPEC-B`),
  `doc/manual/extensions.*`, ADR-0059, PLAN-0105, RS-0028,
  `ROADMAP`/`STATE`/`adr/README`/`plans/README`.
- Проверки: `go test ./pkg/ext -run TestLuaDB_ -count=1` — PASS;
  `go test ./internal/cmd -run TestExtDB_ -count=1` — PASS (реальный
  SQLite: пути/права, ATTACH/VACUUM/PRAGMA/load_extension, writefile/
  readfile, FTS5, rollback/commit, user_version, квота 1 МиБ, симлинк,
  отмена, Lua-расширение через хост); `go test ./pkg/ext ./internal/cmd` и
  `go test ./pkg/... ./internal/... ./cmd/... ./tools/... -count=1` — PASS;
  `CGO_ENABLED=0 go build ./cmd/we` (Linux и Windows/amd64) — PASS
  (30/29 МБ); `make check-external scaffold-check docs-i18n-check
  glossary-check readme-check trace-check code-docrefs sast-gate
  secdev-check blanklines-check confdocs-check index-check lua-check` — PASS.
- Остаток: полный `make check` упирается в предсуществующий
  `safe-go-scan` (`internal/log/rotating.go` D-001 3>0, к правке не
  относится) и `make go-check` (`vet` на неотслеживаемом
  `build/debt/td014`); утверждение ADR-0059 Автором и отметка SQLite в
  `ROADMAP` DONE после утверждения.

## 2026-12-23 (AI-ассистент) <sqlite-approve> — ADR-0059 утверждён (D-185)

- Решение Автора: «ADR-0059 согласован».
- Зафиксировано: `D-185` (`doc/ai/quality/DECISIONS.md`), ADR-0059 —
  ПРИНЯТО, `doc/ai/adr/README.md`, `ROADMAP.md` (SQLite DONE 2026-12-23),
  `STATE.md`, `PLAN-0101`/`0105`, `plans/README.md`.
- Проверки не менялись (код и тесты в `2d07c94`); push не выполнялся
  (`D-07`).

## 2026-12-23 (AI-ассистент) <redaction-demo> — проверяемый отчёт о redaction по умолчанию (REQ-SEC-056, PLAN-0107)

- Основание: Автор просил демо/тест подстановок артефактов (паспорт,
  СНИЛС, свидетельства о рождении/браке, телефон, email, URL, AI API-токен,
  JWT, логин/пароль, почтовый индекс, GPS и др.) по настройкам по
  умолчанию с человекочитаемым артефактом (Markdown + PDF через
  `make docs`), а также характерные примеры автоматического и ручного
  (inline-маркер) redaction в `FEATURES.md`/`FEATURES.pdf`; одно требование
  в SPEC.
- Реализовано: `REQ-SEC-056` (`SPEC-F`); `pkg/redact/demo_report_test.go`:
  `Test_RedactionDemoReport` (фиксированное зерно только для
  воспроизводимости; 29 демо-кейсов с проверкой вида, отсутствия исходных
  значений, формы/контрольных сумм, обратимости, golden-сверки RU/EN),
  `Test_RedactionDemoCoversKinds`, `Test_RedactionDemoFeaturesExamples`;
  `doc/release/redaction-demo.{ru,en}.md` (состояние `we-embedded`:
  56 шаблонов/24 вида/0 словарей/SHA-256; таблицы «вход→вид→surrogate→что
  сохранено»; сводный и ручной примеры); строки в
  `doc/release/release-docs.tsv`, PDF `redaction-demo*.pdf` через
  `make docs`; примеры в `FEATURES.md` и пересобранный `FEATURES.pdf`;
  `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv`, PLAN-0107, QA-0074,
  `STATE.md`, карты индекса.
- Проверки: `go test ./pkg/redact/... -count=1` и `-race` — PASS;
  `make docs` — PASS (10 файлов, включая `redaction-demo.pdf` и
  `redaction-demo.en.pdf`); `make features-pdf` — PASS; `make check` —
  PASS (trace 319 строк: 312 PASS/7 PROC; `scaffold-check` с отпечатком
  `FEATURES.pdf`); `python3 ../ai-rnd/tools/check-md-lists.py` — PASS.
- Остаток: при изменении шаблонов/правил перегенерировать отчёт
  `WE_UPDATE_REDACTION_DEMO=1 go test ./pkg/redact -run Test_RedactionDemoReport`
  (тест падает явно при расхождении golden-файлов). Push не выполнялся
  (`D-07`).

## 2026-12-23 (AI-ассистент) <pdf-table-borders> — тонкие границы таблиц во всех PDF

- Основание: указание Автора «При генерации PDF нужны ТОНКИЕ границы
  таблиц. Без границ это плохо. По всем PDF».
- Реализовано: `tools/build_idea_pdf.py` — CSS `0.5pt solid #b9ceda`
  для `table`/`th`/`td` (WeasyPrint/Chromium/LibreOffice fallback);
  `scripts/build-docs.sh` — патч `content.xml` ODT (стили
  `TableHeaderRowCell`/`TableRowCell` → `fo:border="0.5pt solid
  #b9ceda"`) после pandoc и CSS с тонкими границами в HTML→WeasyPrint
  fallback; пересобраны `FEATURES.pdf`, `IDEA.pdf` и все релизные PDF
  (`make docs`).
- Проверки: `make docs`, `make features-pdf`, `make idea-pdf` — PASS;
  `make scaffold-check` — PASS; `unzip -p manual.odt content.xml` —
  `fo:border="0.5pt solid #b9ceda"`; растровый контроль страниц PDF
  (`pdftoppm` + PIL) показал линии цвета границ. QA-0075.
- Остаток: нет; push не выполнялся (`D-07`).

## 2026-12-23 (AI-ассистент) <asis-marker> — обратный inline-маркер `#as-is[...]` (REQ-SEC-057, PLAN-0108)

- Основание: указание Автора: «У нас есть `__WE_...`, но нет обратного
  `#as-is[...]` — конструкции, которая напротив отключает redaction.
  Внеси в спецификацию и реализуй с тестами и корректировкой
  эксплуатационной документации».
- Реализовано: `REQ-SEC-057` (`SPEC-F`); `pkg/redact`
  (`DefaultAsIsPrefix`, обработка в `applyMarkers`, исключение из
  авто-детекторов/tags/hide, экранирование `\#as-is[...]`, close/escape,
  пустой/незакрытый литерал, `markers.enabled=false`, внутренние
  `keepTo`-placeholder’ы, `MaskExplicitForScan`/`FinalizeAsIs`,
  финализация в `Mask`/`MaskForProvider`/`MaskExplicitForProvider`);
  `internal/core/redaction_gate.go` (двухэтапный конвейер и финализация
  всех ветвей ask/mask/send); подсказка TUI; тесты `pkg/redact/asis_test.go`,
  `internal/core/redaction_asis_test.go`, `internal/cmd/redaction_test.go`,
  `internal/tui/config_menu_test.go`/`redaction_prompt_test.go`;
  документация `doc/manual/manual.{ru,en}.md`, `FAQ.md`, `FEATURES.md`,
  пример в `redaction-demo` отчёте; PLAN-0108, QA-0076,
  `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv`.
- Проверки: `go test ./pkg/redact/... ./internal/core ./internal/cmd ./internal/tui`
  (включая новые тесты) — PASS; `go test -race ./pkg/redact/...` — PASS;
  `make readme`, `make docs`, `make features-pdf`, `make check` — PASS;
  `make trace-check` — 320 строк (313 PASS/7 PROC).
- Остаток: `#as-is[...]` ослабляет защиту для отмеченного текста;
  предупреждение внесено в manual/FAQ/FEATURES (не для недоверенного
  контента). Push не выполнялся (`D-07`).

## 2026-12-23 (AI-ассистент) <ext-parity> — BUG-0101: паритет TUI/CLI `/ext` (REQ-TUI-045, AC-TUI-06)

- Основание: указание Автора «То, что нет `/ext disable todo` - НЕТ - это
  я считаю отсутсвие паритета CLI и TUI. Нужно оформить как BUG»; затем
  «закрой фикс. Метку не меняй (develop)». BUG
  `doc/ai/bugs/0101.tui-ext-management-parity.md`.
- Сделано: `/ext` в TUI получил подкоманды паритета `we ext` —
  `list`/`ls`, `enable <name>`, `disable <name>`, `uninstall <name> --yes`
  (без `--yes` — `confirm: run /ext uninstall <name> --yes` без удаления),
  `config` и authoring-подкоманды `new|lint|test|invoke|pack|export|install|import|keygen`;
  общий applet-маршрут `runAppletOperation("ext", op, args)`
  (`internal/cmd/config_files.go` → `extApp{}.Run`), сообщения
  `extension enabled/disabled/uninstalled: <name>` + `(applies on next TUI
  start)`, `error: ...` fail-closed; `ExtensionNames` для `TAB`-дополнения
  имён (`internal/tui/interface.go`, `internal/cmd/ext_settings.go`,
  `internal/cmd/tui.go`); usage/help/examples/Complete в
  `internal/tui/command_registry.go`.
- Нормы/документы: `REQ-TUI-045` (`SPEC.md`), `AC-TUI-06` (`SPEC-Q`),
  `SPEC-D` §5.7, `SPEC-T`, `SPEC-V`, `SPEC-W` (`W-TREE-TUI`/`W-MAP`),
  `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (322 строки), `manual.ru/en`,
  `extensions.ru/en`, man RU/EN, `TUI-CHECKS.tsv` (`UI-094`),
  `scripts/tui-tmux-test.py`.
- Тесты: `internal/cmd/ext_tui_parity_test.go`
  (`TestTUIExtensionManagementParity`, `TestTUIExtensionCommandErrors`),
  `internal/tui/ext_settings_test.go`
  (`TestExtensionManagementCompletion`,
  `TestExtensionManagementCommandRouting`); ДО фикса FAIL
  (`build/bugs/0101/repro-before.log`), ПОСЛЕ PASS
  (`repro-after.log`); tmux `UI-094` PASS (`tmux-ui094.log`).
- Проверки: `go test ./internal/tui ./internal/cmd ./pkg/ext -count=1` —
  PASS; `make commands-check`/`command-map-check`/`man-check`/
  `docs-i18n-check`/`glossary-check`/`blanklines-check`/`trace-check`/
  `index-check` — PASS; `CGO_ENABLED=0 go build ./cmd/we` — PASS.
- Остаток: live-перезагрузка уже загруженных расширений вне объёма
  (документировано «applies on next TUI start»); коммит `b4f12b8` на
  `develop` (метка не менялась), BUG-0101 закрыт; push не выполнялся
  (`D-07`).

## 2026-12-23 (AI-ассистент) <footer-compact> — компактный футер, стрелки, один пробел, итоги сессии

- Основание: указания Автора по футеру: убрать лишние подписи
  (`dir:`/`git:`/`model:`/`ctx:`/`cost:`/`mode:`), путь `{(}ветка{)}` без
  скобок вне git, `RXtok`/`TXtok` → `↑`/`↓` как в pi, один пробел между
  полями и после `expand`/`hide` на линии над футером, общее число токенов
  сессии (включая субагентов), раздел параметров футера в руководстве;
  исследование — `doc/ai/research/0030.footer-compact-notation.md`.
- Реализовано: нотация футера в `footer.go`/`layout.go`/`subagent.go`
  (путь/ветка/модель/контекст/стоимость/режим без подписей, `sess:`/
  `think:`/`perm:`/`sub:`/`TX:`/`RX:` и метки наблюдения сохранены,
  `redaction`-маркер сохранён); `↑`/`↓` показывают суммарное usage сессии
  (включая субагентов через механизм ядра) и обновляются по `usage`, не
  сбрасываются на шаг; `iter*` оставлены для оценки `tok/s`/стоимости;
  единый порядок метрик `tok/s → ↑<in> → ↓<out> → TX: → RX: → стоимость`;
  `promptPanelToggleLabel` — один пробел; golden/unit/tmux-тесты обновлены.
- Документация: `SPEC-T` §2.1.6/2.1.8/2.1.9, `REQ-TUI-013/029/031/032`,
  `REQ-LLM-012`, `SPEC-Q`, `SPEC-H`, `manual.{ru,en}.md` — новый раздел
  «Параметры футера»/«Footer parameters»; `TUI-CHECKS.tsv`, `TRACE`/
  `TRACE-MAP`/`EVIDENCE`, `DECISIONS` (`D-215`), `SKILL we-tui-testing`,
  `scripts/tui-pty-test.py`, `scripts/tui-tmux-test.py`.
- Дефекты: заведён `doc/ai/bugs/0100.usage-cost-below-editor.md` (разбор
  порядка Usage/Cost относительно строки редактирования; ОТКРЫТ,
  решение Автора ожидается).
- Проверки: `go test ./internal/tui`, `go test -race ./internal/tui`,
  `make lint` (0 issues), `make tui-pty-check`, `make cli-pty-check`,
  `make tui-tmux-check` (83/83), `make check` PASS; push не выполнялся
  (`D-07`).

## 2026-12-23 (AI-ассистент) <usage-widget> — BUG-0102: удалён дублирующий виджет `usage-status` (`D-216`)

- Основание: сообщение Автора 2026-12-23: «Во время работы выводится
  Cost: и Usage: НАД строкой редактирования. Кто это сделал? Это дублирует
  информацию в футере. Нужно выпилить и разобрать причину».
- Разбор: строки `Usage: …`/`Cost: …` над редактором выводил виджет
  расширения-пилота `extensions/usage-status` (добавлен AI-ассистентом в
  `f408b30`, `D-208`, третья волна пилотов; установлен в `~/.we/ext`
  2026-12-23 20:42 по указанию Автора установить все Lua-расширения).
  Настройки по умолчанию `position=above`, `show_tokens=true`,
  `show_cost=true`; `we.ui.setWidget("above", …)` → `widgetAbove`
  (`internal/tui/uihost.go`), который `renderRawAt` рисует до редактора
  (`internal/tui/tui.go:2805-2807`); встроенный футер (`↑`/`↓`, стоимость)
  дублировался. Встроенный футер под редактором — штатная раскладка
  (`D-16`/`D-42`/`D-44`, паритет pi), не менялся. BUG-0100 закрыт как
  ОТКЛОНЁН (исходное сообщение Автора было истолковано наоборот).
- Исправление: `extensions/usage-status` удалён из репозитория;
  `we ext uninstall usage-status --yes` удалил копию из `~/.we/ext`;
  регресс-тест `TestBundledExtensionsNoUsageCostWidget`
  (`internal/cmd/ext_usage_widget_duplicate_test.go`) запрещает встроенным
  расширениям виджет с метками `Usage:`/`Cost:`/`Energy:`.
- Документы: `doc/ai/bugs/0102.usage-status-widget-duplicates-footer.md`,
  правка `doc/ai/bugs/0100.usage-cost-below-editor.md` (ЗАКРЫТ/ОТКЛОНЁН),
  `doc/ai/qa/0077.usage-status-widget-removal.md`, `D-216` в `DECISIONS`,
  `ROADMAP.md`, `STATE.md`, `AGENT-LOG.md`.
- Проверки: `go test ./internal/cmd ./internal/tui ./pkg/ext -count=1`
  PASS; `go test ./internal/cmd -run TestBundledExtensionsNoUsageCostWidget`
  ДО FAIL (`build/bugs/0102/repro-before.log`), ПОСЛЕ PASS
  (`build/bugs/0102/regression.log`); `make blanklines-check`, `make index`,
  `make check` PASS (`build/bugs/0102/make-check.log`); push не выполнялся
  (`D-07`).
- Остаток: нет; `/usage` удалена вместе с расширением (в `SPEC`/руководства
  не входила).

## 2026-12-24 (AI-ассистент) <redaction-footer> — BUG-0099: компактный и информативный индикатор redaction в футере (D-219)

- Основание: замечание Автора 2026-12-24 «У нас не устранено замечание.
  Нужно компактное и информативное отображение redaction в футере»;
  BUG `doc/ai/bugs/0099.redaction-footer-scope-drift.md`.
- Сделано: единый резолвер `session.effectiveRedactionPolicy()`
  (`internal/tui/redaction_prompt.go`: session-оверрайд +
  `config.EffectiveRedactionPolicySource`) используется в
  `/redaction status`, `/redaction policy`, `redactionMenuSource.currentScope`
  и `redactionPolicyMarker`; индикатор
  `redaction:<policy>(<source>)` печатает фактический источник
  `session|project|user` (без `global`) и совпадает с `effective-source`;
  полный футер — строка 1 после контекста/стоимости; компактный футер —
  перед контекстом, маркер и контекст резервируются вместе с режимом и не
  вытесняются `think:`/`sess:`/стоимостью (fit-or-drop, без вытеснения
  контекста; `withCompactCtx`, `compactFooterSegments`).
- Тесты/QA: `TestRedactionFooterMarkerMatchesEffectiveSource` (user/project/
  session, полный и компактный футер, узкий 40-колоночный режим),
  tmux `UI-095` (80x24 project и 60x24 compact, reset project → user).
- Документы: `REQ-SEC-051`, `AC-SEC-06`, `SPEC-T` §2.1.6/§5.3a,
  `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv`, `TUI-CHECKS.tsv`,
  `manual.{ru,en}.md`, `D-219`, BUG-0099 ЗАКРЫТ, `STATE.md`.
- Проверки: `go test ./internal/tui -count=1`, `make tui-tmux-check`
  (84/84), `make check` — PASS; push не выполнялся (`D-07`).

## 2026-12-23 — подпроект `redact` (документы, man, справка)

- Оформлены `redact/IDEA.md`, `redact/doc/SPEC/{README.md,SPEC.md}` (`INV-REDACT-001/002`, `REQ-REDACT-001..092`, `AC-REDACT-01..08`), исследование `redact/doc/ai/research/0001.redact-cli-and-template-coverage.md`, ADR-0071 / `D-217` (оформление), PLAN-0109 (далее реализован).
- Зафиксированы решения Автора: имя только `redact`; YAML-словарь основной, JSON запасной; шифрование словаря не требуется; рендер Markdown только по отдельной опции `--render`; `surrogate` — стиль по умолчанию; zero-config = `we-embedded`; консервативность (лучше пропустить, чем исказить данные), 100 % — через inline-маркер; `login@host` в `ssh`/`scp`/`sftp`/`rsync`/`git`; VIN/серийные номера/PKI/SSH-ключи; тесты на широком корпусе документов.
- Созданы man-страницы `doc/man/redact.1` и `doc/man/redact.ru.1` (проверка `scripts/check-man.sh` PASS).
- Обновлены реестры ADR/планов, `DECISIONS.md` (`D-217`), `STATE.md`.

## 2026-12-23 — реализация `redact` (PLAN-0109)

- Документы перенесены в `redact/doc/ai/{research,adr,plans,bugs}` (структура как у родителя); корневой ADR/план реестры ссылаются на подпроект; `D-217` ПРИНЯТО.
- Реализованы `redact/cli` (опции Unix-фильтра, `mask`/`restore`, YAML/JSON словарь 0600/atomic, `--render` только по явной опции, справка `-h/--h` и `-help/--help`/`help`, xlog-журнал), `redact/config` (общий с `we` маппинг `redaction`), `cmd/redact/main.go`; `pkg/redact` — `Vault`/`ImportVault`.
- Журнал: xlog, по умолчанию stderr, INFO, tint без ANSI/Escape-цветов, управление `LOG_*` и `-log-*`; успешные запуски без записей, только ошибки.
- Встроенная библиотека: 82 шаблона/42 вида (VIN, SERIAL/IMEI/MEID, PKI, SSH-ключи и поля, SSH-цели `login@host`, виды RU/CN/US/JP, контрольные суммы VIN/CN ID/USCC/US ABA/JP My Number/JP Corporate).
- Тесты: unit/flags/help/man, YAML/JSON словарь, round-trip, safety (symlink/atomic/0600/conflicts), `--strict`, config/zero-config/parity `we` ↔ `redact`, render, tilde, логирование, fuzz-функции, checksum, 10-документный синтетический корпус (65 секретных значений). `make redact-corpus-check`, `scripts/check-man.sh`, `go test ./redact/... ./pkg/redact/...`, `make build-redact`, Windows-сборка `redact.exe`; полный `make check` — после завершения параллельных правок дерева.
- Makefile: `build-redact`, установка `bin/redact` в `$(BINDIR)` в `make install`/удаление в `uninstall`, `bin/redact.exe` в `build-windows`, цель `redact-corpus-check`.

## 2026-12-24 (AI-ассистент) <coverage-gate> — `REQ-TEST-011`: жёсткое покрытие ≥80% + контроль результатов

- Основание: указания Автора 2026-12-24: «Давай введем жесткое требования >=80%. Причем явно укажем, что важно не только формальное покрытие, но и реальный обход всех каревых условий и контроль результатов всех возвращаемых значений (если вункция получает a=2, b=3, а не возвращает строго a*b = 6, то тест не пройден, хотя покрытие есть)»; «Не олное покрытие тестами - записывай к тех.долго».
- Требование: `doc/SPEC/SPEC-G-test-basis.md` §2 `REQ-TEST-011 (MUST)` + §5: покрытие операторов каждого Go-пакета основного модуля ≥80%, формальное покрытие недостаточно — тест MUST проходить все ветви/краевые условия и строго проверять все возвращаемые значения (включая ошибки) и наблюдаемые эффекты (`a=2, b=3` → утверждение `result == 6`); assertion-free вызов не PASS; неполное покрытие — только через `TD-NNN` + ratchet-baseline. Обновлены `SPEC-H` (строка трассировки), `SPEC-R` (инструмент/гейт), `TRACE-MAP.tsv`/`TRACE.tsv` (323 строки), `EVIDENCE.tsv`, `D-218`.
- Гейт: `tools/coveragegate` (Go, разбор `coverage.out` по операторам, baseline TSV, порог 80, отказ на stale-строке при ≥80 и на неизвестном/незарегистрированном пакете, отчёт `build/coverage/report.tsv`); `Makefile` цель `coverage-check` (в `check`, `.PHONY`), `go test -covermode=count -coverprofile=build/coverage/coverage.out -count=1` по пакетам без `e2e`. Тесты инструмента: `go test ./tools/coveragegate -cover` — 97.7%, `main_test.go` содержит негативные/граничные случаи.
- Baseline и техдолг: `doc/ai/quality/COVERAGE-BASELINE.tsv` (на старте 29 пакетов <80%, минимум с точностью floor 2 знака, `TD-030`), `doc/ai/debt/0030.test-coverage-below-80.md` (единый техдолг на все пакеты ниже 80%; `TECH-DEBT.md` перегенерирован). Ratchet: пакет не может опуститься ниже baseline; при достижении 80% строка обязана быть удалена (иначе гейт FAIL stale). В ходе параллельной работы агентов `td030-*` покрытие всех 50 пакетов поднято ≥80% (минимум `internal/cmd` 80.06%, `internal/tui` 80.07%, `tools/coveragegate` 97.7%); строки baseline удалены (0 активных), `TD-030` ЗАКРЫТ 2026-12-24 с доказательством, `debt-check`: active=0, findings=0, красный флаг НЕТ.
- Документы: `PLAN-0110`, `QA-0078`, `STATE.md`, `AGENT-LOG.md`, `plans/README.md`, `doc/ai/quality/DECISIONS.md` (`D-218`), `AGENTS.md` (команда в списке); README пакета `tools/coveragegate` сгенерированы (`godocmd`, `go doc -all`).
- Проверки: `go test ./tools/coveragegate -cover -count=1` PASS (97.7%); `make coverage-check` PASS — `coveragegate: ok (50 package(s), 0 baselined, threshold 80.0%)` (отчёт `build/coverage/report.tsv`); `make blanklines-check` PASS; `make trace-check` PASS; `make debt-check` PASS; `make check` — см. итог сессии.

## 2026-12-24 — BUG-0104: полные ANSI escape-последовательности в санитайзерах

- Основание: сообщение Автора «Почему в транскрипте я вижу `�[38;5;244m+++ ...�[0m`» + требование вырезать всю escape-последовательность и уточнить SPEC.
- Первопричина: `sanitize` в `internal/tui` заменял только байт ESC на `U+FFFD`, а `pkg/markdown`/`pkg/diff` удаляли только управляющие руны; параметры/терминаторы (`[38;5;244m`, `[0m`, OSC) оставались текстом. Сравнение: pi (`stripAnsi`), CodeWhale (`codewhale_sanitize::strip_ansi_into`), opencode (`stripAnsi` в session-ui) вырезают последовательность целиком.
- Фикс: `pkg/textwidth.StripANSI` — CSI, OSC (вкл. OSC 8), DCS/SOS/PM/APC, короткие ESC и C1-формы, включая незавершённые в конце строки; подключён в `internal/tui`, `pkg/markdown`, `pkg/diff`; локальная обработка остальных control/Unicode сохранена. Обновлены `REQ-TUI-017`, `REQ-SEC-036`, `SPEC-T` §5.10 и README `pkg/textwidth` (плюс line-link README `internal/tui`/`pkg/diff`/`pkg/markdown`/`pkg/mcp`).
- Тесты/доказательства: `TestStripANSI`, `TestSanitizeStripsWholeAnsiSequences`, `TestRenderStripsWholeAnsiSequences` (markdown/diff); до фикса FAIL (`build/bugs/0104/repro-before.log`), после PASS (`repro-after.log`, `tests.log`); `go test ./pkg/textwidth ./pkg/diff ./pkg/markdown ./internal/tui -count=1`, `make blanklines-check`, `make code-docrefs` PASS. Код вошёл в `a1a28e7`; отчёт `doc/ai/bugs/0104.ansi-escape-not-stripped-in-transcript.md`.

## 2026-12-24 — сборка руководств RU/EN

- Закрыт [BUG-0103](doc/ai/bugs/0103.release-pdf-build-md01.md): добавлены пять пустых строк между абзацами о футере и списками в каждой языковой версии. `MD-01`: 0 замечаний. `make docs` и `sha256sum -c SHA256SUMS`: PASS (12 файлов; ревизия `fb70333` с правкой, журналы `build/bugs/0103/`). Пункт руководства по Lua/MCP в `ROADMAP.md` закрыт.

## 2026-12-24 (AI-ассистент) <handbook> — ADR-0072, SPEC-дельта, IDEA/ROADMAP/FEATURES, PLAN-0111

- Основание: указания Автора 2026-12-24: нужен способ отвечать на любые вопросы о `we`; из вариантов A/B/C выбран C (встроенный справочник); встраивать полную пользовательскую документацию; API — однострочные сигнатуры с кратким описанием; короткие примеры; внутренние нормативы не выдаём; имя команды `handbook`; два языка RU/EN (пока); LLM — доступ только по запросу без перегрузки контекста; обновить ROADMAP и FEATURES; handbook без жаргонизмов, но запросы пользователя с жаргонизмами понимаются (глоссарий с жаргонизмами в самом handbook); поиск и навигация при открытии handbook в области транскрипта в стиле `less`; решение в SPEC коротко, в ADR подробно.
- Решение: ADR-0072 (`doc/ai/adr/0072-embedded-handbook.md`, строка в `doc/ai/adr/README.md`), `D-224`..`D-227`. Слой 1 (`doc/handbook/{ru,en}/`): компактные темы + сгенерированный из реестров референс (CLI/TUI/футер/клавиши/инструменты/ключи конфигурации/события/манифест/однострочные сигнатуры API Lua/Go/Python/`provides`) + короткие примеры + генерируемая тема «Термины» из `doc/GLOSSARY.md` с колонкой «понимаемые разговорные формы» (жаргонизм → термин); слой 2 — полные пользовательские документы как есть (manual, extensions, extension-user-guide, FAQ, FEATURES, README, ROADMAP, man RU/EN); внутренние нормативы (`doc/SPEC`, `doc/ai`, `AGENTS.md`, `doc/CODING-STANDARD*.md`, `checklists/`, `templates/`, `doc/GLOSSARY.md` как файл, `doc/release/`) не встраиваются. CLI `we handbook` (`list`/тема/`search`/`manual|extensions|faq|features|readme|roadmap|man`/`full`/`all`/`export`, `--lang ru|en`, `--format md|txt`, `--json`, офлайн, коды 0/1/2); TUI `/handbook` — модальный read-only пейджер в области транскрипта (markdown-рендер) с поиском/навигацией в стиле `less` (`/`, `Enter`, `n`/`N`, `?`, подсветка, `j`/`k`/`↓`/`↑`, `Space`/`f`/`b`/`PageDown`/`PageUp`, `g`/`Home`, `G`/`End`, `q`/`Esc`), без изменения транскрипта/сессии и без отправки в LLM; доступ LLM только по запросу — read-only инструмент `handbook` (`list|search|read`, лимиты, без `full`/`export`) + тонкий скил `we-handbook`, без инъекции в системный промпт, отключение `--no-skills`/`--tools`/`--exclude-tools`; тексты handbook без жаргонизмов (скан глоссария; исключение — колонка темы «Термины»), поиск понимает жаргонизмы через алиасы глоссария. Генератор `tools/handbook` + гейт `make handbook-check` (в `make check`); замер размера: `bin/we` 21 897 376 байт, пользовательский набор 790 381 байт (gzip 241 229), пробный embed 592 201 байт → +684 032 байта; ожидаемо +1,2–1,8 МБ (~5–8%).
- Внесено: `IDEA.md` (+ `IDEA.pdf`), `ROADMAP.md` (открытая цель 2026-12-24), `FEATURES.md`/`FEATURES.pdf` (§2.13, §2.6, §3, §4), `doc/SPEC/SPEC.md` (`REQ-CLI-008`, `REQ-TUI-046`, `REQ-TOOL-005`, `REQ-DOC-035..037`; обновлены `REQ-CLI-005`, `REQ-DOC-001`, `REQ-DOC-005`), `SPEC-D` §2.3/§2.4b, `SPEC-V` (`/handbook`), `SPEC-N` (`doc/handbook/{ru,en}/`, `content_gen.go`), `SPEC-M`, `SPEC-Q` (`AC-DOC-08`, `AC-TUI-07`, `AC-TOOL-002`), `TRACE-MAP.tsv`/`TRACE.tsv` (PLANNED=9), `EVIDENCE.tsv`, PLAN-0111 (`doc/ai/plans/0111.plan-embedded-handbook.md`) и строка в `doc/ai/plans/README.md`, `STATE.md`, `.agents/skills/we-tui-testing/SKILL.md` (диапазон `REQ-TUI-001..046`, `AC-TUI-07`), `doc/ai/index/DOCS.txt` (`make index`).
- Реализация (этапы S2–S9 PLAN-0111: `tools/handbook`, `internal/handbook`, слой 2 embed, CLI, TUI-пейджер, контент тем RU/EN, инструмент/скил, тесты/протокол) — впереди; `SPEC-W`/golden `/help` обновляются вместе с кодом (S4/S5).
- Проверки: `make glossary-check` PASS (docs=68), `make scaffold-check` ok (ссылки 1333, 0 битых; PDF layout/отпечатки), `make idea-check` PASS (principles=22 mapped=22), `make trace-check` ok (332 строки: PASS=316, PLANNED=9, PROC=7), `make index-check` ok, `make commands-check` ok (35 команд), `make command-map-check` ok, `make docs-i18n-check` ok; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — BUG-0107: метки `↑ ↓ tx: rx:` в busy-футере (`muted`)

- Основание: сообщение Автора «tx:, rx:, стрелки вверх/вниз в футере имеют приятный темный оттенок в режиме ожидания и яркий … цвет в режиме работы … нужно сделать везде одинаково (мне нравится выделение темным)» и уточнение «почему дрейф? надо было единую функцию делать для форматирования фрагментов футера».
- Инвариант: `REQ-TUI-004` и SPEC-T §2.1.6 — метки справочных данных футера `muted`, значения семантические. Idle-футер и футер наблюдения субагента соответствовали; busy-ветки main (`fullFooterLines`, `compactFooterLines`) собирали `↑ ↓ tx: rx:` одной строкой `fmt.Sprintf` в сегменте `theme.Text`.
- Первопричина: дублирование форматирования фрагмента в ветках (одиночный сегмент `rest` появился в `4588230`, обновлён в `9630f35`), отсутствие общей функции и теста на цвета меток.
- Фикс: `internal/tui/footer.go` — общие `tokenUsageSegments`/`byteUsageSegments` (метки `muted`, значения `text`), применены в idle/busy полного и busy компактного футера; plain-вывод и golden не изменились.
- Регресс: `internal/tui/footer_test.go` `TestBusyFooterUsageLabelsUseMutedColor` (idle full, busy full, busy compact); ДО FAIL (`build/bugs/0107/repro-before.log`), ПОСЛЕ PASS (`build/bugs/0107/repro-after.log`), `go test ./internal/tui -count=1` PASS (`build/bugs/0107/tests.log`).
- Документы: `doc/ai/bugs/0107.footer-busy-usage-label-colors.md`, `STATE.md`; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <handbook> — реализация встроенного справочника `we handbook` (ADR-0072, PLAN-0111, QA-0081)

- Основание: указание Автора «реализуй» по ADR-0072/PLAN-0111 (`D-224`..`D-227`); требования `REQ-CLI-008`, `REQ-DOC-035..037`, `REQ-TUI-046`, `REQ-TOOL-005`, `AC-DOC-08`, `AC-TUI-07`, `AC-TOOL-002`.
- Реализовано: `internal/handbook` (embed слоя 1 тем RU/EN, сгенерированного референса, темы «Термины» из `doc/GLOSSARY.md` с колонкой «понимаемые разговорные формы», слоя 2 полных пользовательских руководств как есть, man RU/EN и `aliases.tsv`; API `List`/`Topics`/`Show`/`Search` с алиасами глоссария/`Section`/`Full`/`PlainText`/`Export`/`ManPages`/`ManContent`/`ListMarkdown`/`SearchMarkdown`/`ResolveLang`); `tools/handbook` (генератор и `-check`: `make handbook`/`make handbook-check` в `make check`; покрытие инвентаря CLI/TUI/конфигурации/клавиш/инструментов/событий/манифеста/Lua API/`provides`/режимов прав/футера, RU/EN parity, ссылки, бюджет, скан жаргонизмов с исключением темы «Термины», embed-слой 2, отсутствие `doc/ai`/`SPEC`-ссылок); `we handbook` (`internal/cmd/handbook.go`: список, `<topic>`, `search`, `manual|extensions|extension-user-guide|faq|features|readme|roadmap|man`, `full`/`all`, `export` md/txt, `--lang`, `--json`, `--limit`, офлайн, коды 0/1/2); TUI `/handbook` (`internal/tui/handbook.go`: модальный read-only пейджер в области транскрипта, markdown-рендер, поиск/навигация в стиле `less` — `/`, `Enter`, `n`/`N`, `?`, подсветка, `j`/`k`/стрелки, `Space`/`f`/`b`/`PageUp`/`PageDown`, `d`/`u`, `g`/`G`, `q`/`Esc`, статусная строка; транскрипт/сессия не изменяются); LLM-доступ только по запросу — `internal/tools/handbook.go` (`handbook` `list|search|read`, лимит 12 КиБ, раздел через `query`, без `full`/`export`, без сети/подтверждений; read-only списки прав в `perm`/`core`; guidance в системном промпте; тесты), тонкий скил `.agents/skills/we-handbook/SKILL.md`.
- Документы: `doc/handbook/README.md` + авторские темы `doc/handbook/{ru,en}/01..15-*.md`; сгенерированные `doc/handbook/{ru,en}/{90-terms,91-reference-cli,92-reference-tui,93-reference-config,94-reference-tools,95-reference-api}.md` и `internal/handbook/content/*` + `content_gen.go`; `SPEC-D/V/W/N/M/Q`, `TRACE-MAP`/`TRACE` (9 ID PASS), `EVIDENCE.tsv`, IDEA/ROADMAP/FEATURES (+PDF), руководство RU/EN, man `we.{1,ru.1}`, golden `/help`, `TUI-CHECKS.tsv` (`UI-096`), `scripts/tui-tmux-test.py`, `.agents/skills/we-tui-testing/SKILL.md`, PLAN-0111, `QA-0081`, `D-228`, `STATE.md`, `doc/ai/index/*`.
- Проверки: `make check` — PASS (`we 0.0.1+b5d57a8`), включая `handbook-check` ok, `commands-check` ok (36), `command-map-check`, `docs-i18n-check`, `man-check`, `glossary-check`, `scaffold-check` (links 1335/0), `trace-check` (332: PASS=325, PROC=7), `coverage-check` (52 packages ≥80%; `internal/handbook` 94.6%, `tools/handbook` 92.6%), `go test ./...`, `tui-pty-check`, `cli-pty-check`, `tui-tmux-check` (85 checks, `UI-096` PASS); `make build` — `bin/we` 23M. Коммит не выполнялся; push не выполнялся (`D-07`).

## 2026-12-24 — проверка карточек BUG-0109–0114

- Коммит 2ab1658: исправления Linux и справочника, включая ADR-0073. Перед коммитом make check прошёл на дереве 61b7f21 с правками (85 проверок tmux). Экспорт из пустого каталога: RU/EN, по 9 страниц man, full/all/export совпадают.
- Сверены поля и разделы шести карточек с templates/bug.md. На 2ab1658 повторены пять профильных Go-тестов с тегом we_firefox_mcp и по девять шагов управления расширением из RU/EN. Результаты и команды — §6 карточек и QA-0082.
- BUG-0113 остаётся открытым. Старые карточки без стандартного заголовка классификации требуют отдельной сверки: BUG-0003–0007, BUG-0039, BUG-0048, BUG-0084–0090, BUG-0103 и BUG-0108. Отсутствие заголовка само по себе не доказывает отсутствие исправления.

## 2026-12-24 — режим 1, сценарий B, DOC-01

Сверка 501 документа: 412 требуют ручного разбора. Исправлены шаблон дефекта, сводка и явные статусы, см. doc/ai/quality/AI-DOCS.md. Урок L-31 внедрён отдельно в ai-rnd и отправлен в main. В we отправка не выполнялась.

## 2026-12-24 (AI-ассистент) — диалог redaction approval: «что заменяется → чем заменяется» (ADR-0074, D-233)

- Основание: указание Автора: при политике `ask` видеть, ЧТО заменяется на ЧТО, без звёздочек; сделать качественный TUI-диалог redaction approval; закрепить в SPEC.
- Реализовано: `RedactionReplacement{Value, Replacement}` и `RedactionCandidateSummary.Replacements` (замена `Previews`); `Engine.Replacement`; в `prepareOutboundRequest` подстановки материализуются до показа диалога, чтобы показанная замена совпадала с фактической при `m`; `FormatRedactionSummaryLines`/`FormatRedactionCandidate`/`FormatRedactionKinds`; TUI-диалог (список пар и пояснения `m`/`a`/`d`), CLI-меню, RPC `redaction_ask` с `replacements`; строка решения в транскрипте — только типы/количество; help обновлён.
- SPEC/документы: `REQ-SEC-050/051`, `AC-SEC-05/06`, `SPEC-C` §4.0a, `SPEC-D` §2.4b/§3, `SPEC-T` §5.3a, `doc/manual/manual.{ru,en}.md`, встроенный справочник, `doc/ai/adr/0074-redaction-ask-value-replacement.md`, `PLAN-0112`, `QA-0087`, `D-233`, TRACE-MAP/TRACE, EVIDENCE, TUI-CHECKS `UI-059`.
- Тесты: `Test_EngineReplacementReadsVault`, `TestRunRedactionAskRequestPreviews` (обновлён), `TestRedactionCandidateSummaryReplacements`, `TestRPCApproveRedactionEmitsReplacements`, `TestRedactionPromptShowsValueReplacements`, tmux `UI-059` (пары и отсутствие `***`).
- Проверки: `go test ./pkg/redact ./internal/core ./internal/cmd ./internal/tui -count=1` PASS; `make tui-tmux-check` ok (86 checks); `make coverage-check` ok (53 packages ≥80%); `make check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — `doc/SECURITY.md` (`D-235`, `REQ-DOC-038`, `AC-DOC-09`)

- Основание: указание Автора «Создай артефакт doc/SECURITY.md (включив их в спецификацию как FEATURES.md) и наполни содержимым»; норматив — `SPEC-F`/`SPEC-J`.
- Создан `doc/SECURITY.md`: активы/границы доверия/принципы; внедрённые функции (права и подтверждения, guard инструментов, redaction, отдельное хранение секретов/токенов, project trust, песочница ОС и изоляция расширений, `.we-pack`/Ed25519/review-hash, MCP rug-pull и OAuth PKCE, веб-инструменты/SSRF/TLS/приватность, недоверенный контент и TUI, лимиты/safety/восстановление, аудит/диагностика); методологии (SPEC-F C-01..C-12, class-sweep, повтор класса, внутренний аудит, RG-01/RG-02, SSDF/ASVS, OWASP/CWE/ГОСТ/ISO/SLSA, Go-профиль, `ai-rnd` REGULATION §6.4/§6.9); zero-trust (применяется частично, формальная рамка и матрица границ — план); линтеры/сканеры/гейты (`gofmt`, `go vet`, `golangci-lint`, `gosec`, `govulncheck`, `gitleaks`/встроенный секрет-скан, `safe-go-scan`, `sast-gate`, `secdev-check`, `check-external`, `arch-check`, тесты/`-race`/fuzz/покрытие, подписи и хуки); скилы/чек-листы; планы и остаточные риски.
- SPEC/документы: `REQ-DOC-038`, `AC-DOC-09`, `SPEC-N`, `SPEC-M`, `SPEC-Q`, `TRACE-MAP`/`TRACE`, `EVIDENCE`, `scripts/check-scaffold.sh` (обязательный файл + версия), `D-235`, `STATE.md`; `doc/ai/index/*` обновлены (`make index`).
- Проверки: `make glossary-check` PASS; `make trace`/`trace-check`, `make check` — см. вывод сессии; push по явному указанию Автора (`D-07`).

## 2026-12-24 (AI-ассистент) <footer-ctx-auto-compaction> — BUG-0119: сброс контекста после auto-compaction (D-236)

- Основание: сообщение Автора 2026-12-24 о заполненности контекста существенно >100% после auto-compaction, у которой не сбросился счётчик.
- Расследование: TUI-сессия не получала сигнала об автоматической компакции (`internal/core` эмитил только extension-хуки `session_compact`), а `finishExec` безусловно сохранял `lastContext = liveContext`; приоритет `lastContext` над оценкой (`e86cc9a3`) удерживал устаревшее (потенциально >100%) значение после сжатия истории, особенно при завершении хода без нового usage (отмена/ошибка провайдера). Ручной `/compact` сбрасывал `lastContext`, авто — нет.
- Исправление: добавлено внутреннее событие `core.EventCompact` (`Delta` = `auto`/`overflow`, `ContextTokens` = оценка токенов после сжатия) в `compactIfNeeded`/`compactForOverflow`; TUI по нему сбрасывает `liveContext`/`lastContext` и показывает локальную оценку `~` (`compactedContext = baseTokens + ContextTokens`) до следующего usage, а при завершении хода без usage после компакции (и safety-net по `Outcome.Compactions`) — оценку по сжатой истории; субагентский observation footer сбрасывает `liveContext` по `EventCompact`. Кумулятивный `liveUsage` не сбрасывается (дельта следующего usage сохраняется).
- Документы: `doc/ai/bugs/0119.footer-ctx-auto-compaction-reset.md`, протокол `doc/ai/qa/0089.footer-ctx-auto-compaction.md`, `D-236`, `REQ-TUI-029`/`SPEC-T` §2.1.6/§5.7, `TRACE`/`EVIDENCE`, `TUI-CHECKS` UI-070, `manual.{ru,en}.md`, `doc/handbook/{ru,en}/{08-sessions,92-reference-tui}.md`, README `internal/core`/`internal/tui`, `doc/ai/index`.
- Тесты: `TestAgentCompactionEmitsEvent`, `TestAgentOverflowCompactionEmitsEvent` (`internal/core`); `TestFooterCtxResetsOnAutoCompaction`, `TestFooterCtxCompactedTurnWithoutUsageFallsBackToEstimate` (`internal/tui/footer_ctx_live_test.go`); `TestSubagentObservationFooterCtxLiveAndFinal` (`internal/tui/subagent_ctx_test.go`). До фикса FAIL `build/bugs/0119/repro-before.log` (`1094.5%/128K` вместо `~5.8%/128K`), после PASS `build/bugs/0119/repro-after.log`.
- Проверки: `go test ./internal/core ./internal/tui -count=1` PASS; `make check` — см. итог сессии.

## 2026-12-24 (AI-ассистент) — §17: компактное усиление через скил и hook

- Аудит всего кода: `make blanklines-check` PASS (908 Go-файлов), `make lua-readme-check` PASS, ручной проход 34 `.lua` (включая `_test.lua` и `e2e/testdata`) — 0 нарушений §17; правки кода не требовались.
- Без новой нагрузки на модель: `.agents/skills/safe-go/SKILL.md` (ссылка §17, `make blanklines-check` в DoD), `.githooks/pre-commit` (автопроверка `tools/blanklines`), `scripts/install-hooks.sh`.
- Проверки: `make blanklines-check`, `make lua-readme-check`, `make scripts-check`, `make secdev-check`, `sh -n .githooks/pre-commit`, `make index-check`.


## 2026-12-24 (AI-ассистент) <surrogate-invention-probability> — ADR-0075 / D-237: корреляция выданных surrogate и отмена вызова при >=80% (BUG-0120)

- Основание: сообщение Автора о замаскированном пути в `bash` (`warning: redaction surrogate(s) not found in the vault`) и требования: метод корреляции ответов LLM с отправленными запросами в `pkg/redact`, оценка в процентах, при правдоподобии изобретения >=80% отменять вызов инструмента (не только `warn`), политика настраивается/отключается, тесты с набором реальной статистики.
- Реализовано в `pkg/redact`: `MarkIssuedSurrogates`/`MarkIssuedSubstitutions` (учёт того, что было предоставлено модели; assistant-литералы не считаются выданными), `SurrogateSimilarity` (0..100%), `SurrogateInventionProbability` (0..100%; путь `redacted-<n>-<hex>` prior 85%, `.invalid` prior 30% + корреляция), `UnresolvedSurrogateFindings{Value, Probability}`, `InventedSurrogates`, `SurrogateInventionThreshold = 80`; режим `SurrogateGuardAuto` стал default.
- `internal/core`: guard сканирует декодированные JSON string values (исправлен хвост `\n`/markdown в finding), `markIssuedRequest` вызывается в `callProvider` перед запросом, в `auto` при вероятности >=80% вызов `write`/`edit`/`bash` отклоняется без исполнения (`invented redaction surrogate(s) ...; tool not executed`), ниже — предупреждение и исполнение; режимы `off|warn|reject` сохранены.
- `internal/config`: `redaction.surrogate-guard: auto|off|warn|reject`, default `auto`; обновлены дерево/подсказки/валидация.
- Документы: BUG `doc/ai/bugs/0120.surrogate-guard-invented-values.md`, ADR `doc/ai/adr/0075-surrogate-invention-probability.md`, `D-237`, `REQ-SEC-045/047`, `SPEC-D`, `doc/manual/manual.{ru,en}.md`, `FAQ.md`, `FEATURES.md`/`FEATURES.pdf`, `doc/SECURITY.md`, встроенный справочник, `TRACE-MAP`/`TRACE`, `EVIDENCE`, `CONFIG-INVARIANT-AUDIT.tsv`, `STATE.md`, `doc/ai/index/*`.
- Тесты: `pkg/redact/surrogate_similarity_test.go` (включая `Test_SurrogateGuardRealStatistics`: 14 сессий/63 предупреждения/93 значения — 76 переиспользованных + 9 новых определены 85/85, 8 выданных литералов не заблокированы, случайный `.invalid` ниже порога), `internal/core/surrogate_guard_auto_test.go`, `internal/core/surrogate_guard_test.go`, `internal/config/surrogate_guard_test.go`.
- Проверки: `go test ./pkg/redact ./internal/core ./internal/config -count=1` PASS; `make check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) <redaction-as-is-prefix> — BUG-0121: настраиваемый префикс `#as-is[` (D-238)

- Основание: сообщения Автора 2026-12-24: «Это упущение. Оформи как BUG», «Если в спецификации есть требование к настройке префикса #hide, то должно быть требование по настройке префикса #as-is», «хардкод — недопустим».
- Воспроизведение: на бинарнике `HEAD` `we config redaction.markers.as-is-prefix '#xas-is['` → `unknown path`, `we redaction preview` с `#xas-is[...` не распознаёт маркер (`build/bugs/0121/repro-before.txt`); после — ключ применяется, содержимое as-is передаётся буквально, внешнее маскируется (`repro-after.txt`).
- Реализовано: `redaction.markers.as-is-prefix` (default `#as-is[`) — `DefaultRedactionMarkerAsIsPrefix`, поле `RedactionMarkersConfig.AsIsPrefix` (`yaml/json: as-is-prefix`), 5-значный `EffectiveRedactionMarkers`, валидация непустоты/различимости/непересечения `prefix`/`as-is-prefix`/`close`/`escape`, ключ в `configScalarKeys`/дереве/`unknown.go`/`setup_flow.go`/`clearPaths`, предупреждение о Rust-атрибутах; `redact.Markers.AsIsPrefix` + `resolveMarkers`; проброс в `internal/cmd/redaction.go`, `internal/tui/config_menu.go`, `internal/tui/redaction_options.go`, `redact/config/redactcfg.go`; статус CLI/TUI показывает `as-is-prefix`.
- SPEC/документы: `REQ-SEC-046`/`REQ-SEC-057`/`AC-SEC-03`, `SPEC-B/C/D/W`, `D-238`; `doc/manual/manual.{ru,en}.md`, `FAQ.md`, `FEATURES.md`/`FEATURES.pdf`, `doc/handbook/{ru,en}/07-redaction.md` + сгенерированные handbook-топики/content (`make handbook`), `doc/ai/bugs/0121.redaction-as-is-prefix-not-configurable.md`, протокол `doc/ai/qa/0090.redaction-as-is-prefix.md`, `TUI-CHECKS.tsv` (UI-073: 11 листьев/8-11/5 листьев markers), `TUI-DISCOVERABILITY-MATRIX.tsv`, `CONFIG-INVARIANT-AUDIT.tsv` (новая строка, 281 строка), `tools/configcoverage/covspec/spec.go` (LeafCount 274), `scripts/tui-tmux-test.py` (UI-073), README `internal/config`/`pkg/redact`/`tools/configcoverage/covspec`, `doc/ai/index/*`.
- Тесты: `pkg/redact/asis_test.go` (`Test_AsIsMarkerCustomPrefix`), `internal/cmd/redaction_test.go` (`TestRedactionPreviewCustomAsIsPrefix`), `internal/config/redaction_markers_test.go` (дефолт/кастом/конфликты), `internal/cmd/config_keys_test.go`, `internal/config/source_test.go`, `internal/config/tree_test.go`, `internal/tui/tui_test.go`, `internal/tui/config_menu_test.go`, `internal/tui/discoverability_test.go` (88), `redact/config/options_boundary_test.go`, `redact/cli/cli_boundary_test.go`.
- Проверки: `go test ./pkg/redact ./internal/config ./internal/cmd ./internal/tui ./internal/core ./redact/... -count=1` PASS; `make check` PASS (`we 0.0.1+5713138`), включая `blanklines-check`, `confdocs-check`, `handbook-check`, `trace-check`, `config-coverage-check`, `docs-i18n-check`, `glossary-check`, `readme-check`, `scaffold-check`, `commands-check`, `command-map-check`, `ai-docs-check`, `parity`, `debt-check`, `arch-check`, `code-docrefs`, `config-matrix-check`, `lint`, `gosec-check`, `govulncheck-check`; `make tui-tmux-check` PASS (86 проверок); `make index-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — BUG-0123: `\r` в транскрипте отображался как `�`

- Основание: сообщение Автора: «У меня есть подозрение, что символ '\r' в транскрипте отображается вопросиком. Проверь мою гипотезу. Если это так, что это BUG».
- Проверка гипотезы: подтверждена — `internal/tui.sanitize` заменял C0 `< 0x20` (кроме `\t`) на `U+FFFD`, а tool-вывод разбивается по `\n`, поэтому хвостовой `\r` CRLF-строк отображался как `�` (`sanitize("a\rb") = "a�b"`; `first\r\nsecond\r\n` → строки `first�`, `second�`). Markdown/diff не затронуты: они нормализуют `\r\n`/`\r` в `\n`.
- Исправление: `internal/tui.sanitize` пропускает `\r` (не отображается); прочие C0/C1 по-прежнему `�`, `\t` — пробел.
- Документы: `doc/ai/bugs/0123.transcript-carriage-return-replacement.md`, `doc/ai/STATE.md`; `REQ-TUI-017` уже требует, чтобы управляющие символы не отображались, изменение SPEC не требуется.
- Тесты: кейс `carriage return is not displayed` в `TestSanitizeStripsWholeAnsiSequences` и `TestTranscriptCarriageReturnNotDisplayed` (FAIL до / PASS после; `build/bugs/0123/repro-before.log`, `repro-after.log`); `go test ./internal/tui ./pkg/markdown ./pkg/diff ./pkg/textwidth -count=1` PASS.
- Проверки: `go test ./internal/tui ./pkg/markdown ./pkg/diff ./pkg/textwidth -count=1` PASS; `make blanklines-check` PASS; `make ai-docs-check` PASS; `make code-docrefs` PASS; `make docs-i18n-check` PASS; `make check` остановился на `scaffold-check` из-за параллельной незакоммиченной правки `.agents/skills/we-tui-testing/SKILL.md` (`UI-001..099` против последнего `TUI-CHECKS.tsv` `UI-098`), к BUG-0123 не относится; `make index-check` — карты устарели из-за параллельных незакоммиченных файлов, не перегенерировались; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — видимые ссылки/фото, подсказка модели и `pkg/remoteimage` (D-240)

- Основание: указания Автора: «сделать и то и то» (короткая подсказка модели о показе изображений в системном промпте + клик по внешней ссылке для скачивания фото по ширине терминала), «клик или горячая клавиша копирует ссылку; при нескольких ссылках — меню выбора», «скачиваются только ссылки, видимые в области терминала», «вынести скачку изображений в отдельный пакет в `pkg`».
- Реализовано: `pkg/remoteimage` (`Fetch`, `Image`, `MaxBytes`, `doc.go`) — публичные HTTP(S)-адреса, DNS/Dial-проверка, запрет локальных сетей, редиректов на приватные адреса, downgrade HTTPS→HTTP, нестандартных портов; без cookies/Referer/прокси; лимиты времени/размера/пикселей/редиректов; PNG/JPEG/GIF → PNG. `internal/tui/remote_image.go` — асинхронная загрузка по видимой метке, кэш TUI, `FullWidth`-превью; `internal/tui/visible_links.go` — сбор видимых ссылок/фото кадра, `Alt+L`/`Alt+I`, клик, меню выбора, повторная проверка видимости, plain-метаданные; `pkg/markdown` `Style.LinkMetadata`; `internal/core` `Options.InlineImageHint` + подсказка в `# Environment`; `internal/cmd/tui.go` проброс подсказки.
- Документы: `D-240`, ADR-0076, SPEC-T §5.12б/§5.12в, `REQ-TUI-047`, `AC-TUI-08`, SPEC-D/SPEC-H/SPEC-Q, TRACE-MAP/TRACE, EVIDENCE, PLAN-0113, manual RU/EN, handbook, TUI-CHECKS `UI-099`, skill `we-tui-testing`, `doc/ai/index/*`.
- Тесты: `pkg/remoteimage/remoteimage_test.go`, `internal/tui/visible_links_test.go`, `internal/tui/remote_image_test.go`, `internal/core/system_prompt_test.go` (`TestInlineImagePromptDefaultOnly`); `go test ./pkg/remoteimage ./pkg/markdown ./pkg/i18n ./internal/core ./internal/cmd ./internal/tui` PASS; `go test -cover ./pkg/remoteimage` 90.5%, `internal/tui` 80.8%, `internal/core` 85.4%; `make lint`, `make gosec-check`, `make coverage-check`, `make blanklines-check`, `make trace-check`, `make index-check`, `make readme-check`, `make scaffold-check`, `make handbook-check`, `make docs-i18n-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — BUG-0124: внешнее изображение не загружается (таймаут 12 с и маскировка ошибки)

- Основание: сообщение Автора 2026-12-24: «Картинка в we не загружается - оформляй BUG» (после строки `![милый котик](https://cataas.com/cat)` в ответе ассистента).
- Воспроизведение: `remoteimage.Fetch(ctx, "https://cataas.com/cat")` на `8bc4c10d` завершается через 12.009 с с `err=unsupported image or dimensions`, при том что сервер отдаёт HTTP 200 `image/jpeg`/`image/png` валидного размера; контрольный `https://cataas.com/cat?width=200` загружается за 1.17 с (200x239 PNG) — `build/bugs/0124/repro-before.log`.
- Первопричина: `pkg/remoteimage/remoteimage.go:27,71-73` — общий `http.Client.Timeout = 12s` на весь обмен, включая чтение тела; `decodePreview` (`:200-204`) превращает любую ошибку `io.ReadAll` (включая таймаут) в `errTooBig`; `internal/tui/remote_image.go:69-81` показывает только `image.retry` без причины.
- Документы: `doc/ai/bugs/0124.remote-image-load-timeout.md`, `doc/ai/STATE.md`; исправление не внесено (статус ОТКРЫТ), план — ограниченные фазы/прогресс-таймаут, отдельная классификация ошибок, регресс-тесты на медленную валидную загрузку.
- Проверки: `go test ./pkg/remoteimage ./internal/tui -run 'RemoteImage|VisibleImage|VisibleLink|Fetch' -count=1` PASS (дефект тестами не покрыт); push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — BUG-0124 ИСПРАВЛЕН; D-241: натуральный размер небольших изображений в TUI

- Основание: сообщение Автора «исправляй» (BUG-0124); новое указание Автора: «По поводу размеров изображений при отображении в терминале… Если изображение "не большое", то не растягивать его по ширине терминала, а отображать как есть… Изображения "крупные" масштабировать так, чтобы они были уменьшены по ширине для размещения в терминале. Зафиксируй и реализуй».
- BUG-0124: `pkg/remoteimage/remoteimage.go` — `fetchTimeout=120s`, `readIdleTimeout=15s`, `responseHeaderTimeout=8s`, `context.WithTimeout` + `progressReader`/`AfterFunc` idle-таймер, `ErrTimeout`/`ErrTooLarge`/`ErrInvalidImage`, раздельная классификация; `internal/tui/remote_image.go` — `remoteImageErrorKey`; `pkg/i18n/i18n.go` — `image.timeout`/`image.unsupported`/`image.invalid` RU/EN; тесты `pkg/remoteimage/remoteimage_test.go`, `internal/tui/remote_image_test.go`; репро `build/bugs/0124/repro-before.log` → `repro-after.log` (372 мс, 360x341 PNG); статус BUG-0124 ИСПРАВЛЕН.
- D-241 / размеры: `internal/tui/terminal_image.go` `calculateImageCellSize` — масштаб `min(1, widthScale, heightScale)` (без апскейла), крупные уменьшаются до доступной ширины и предела высоты; обновлены `doc/SPEC/SPEC.md` `REQ-TUI-011`, `SPEC-T` §5.12/§5.12б, `doc/manual/manual.{ru,en}.md`, `internal/config/{pi_config,defaults,tree,docs_gen}.go`, handbook, `doc/ai/quality/DECISIONS.md` `D-241`, `TRACE-MAP.tsv`/`TRACE.tsv`; тесты `TestInlineImageNaturalSizeAndDownscale`, `TestInlineImageDefaultsToFullWidth`, `TestRemoteImagePreviewFitsWidth`, `TestCalculateImageCellSizeCases`, `TestInlineImageScrollbarColumnStaysIntact`; `go test ./internal/tui` PASS.
- Документы: `doc/ai/STATE.md`, `doc/ai/quality/DECISIONS.md`, `doc/ai/index/*` (через `make index`), BUG-0124; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — точная подсказка системного промпта о форматах изображений терминала (D-242)

- Основание: сообщения Автора 2026-12-24: «настроим системный промпт we так, чтобы в зависимости от того, что поддерживает или не поддерживает терминал модель получала ТОЧНУЮ подсказку, что она может выводить изображения в терминал. Главное коротко», «Модель ДОЛЖНА знать, какой формат поддерживает терминал», «Если терминал не поддерживает вывод изображений, то не нужно перегружать системный промпт вообще», «сохранить информацию о наполнении системного промпта we в документации (руководство пользователя) и handbook».
- Реализовано: `internal/tui/remote_image.go` `inlineImageHint` — при доступном протоколе одна короткая строка с протоколом и точными форматами локальных изображений (Kitty graphics — `PNG only`, iTerm2 — `PNG, JPEG, or GIF`), синтаксисом `![alt](path)` и явным указанием, что остальные форматы не отображаются; в fullscreen добавляется загрузка веб-изображения по клику/`Alt+I`, в `regular` — только локальный синтаксис; при `ImageProtocolNone` подсказка пустая (промпт не дополняется). `internal/tui/terminal_image.go` `imageGraphicsRows` для iTerm2 допускает только PNG/JPEG/GIF (неподдерживаемый формат остаётся текстовой меткой).
- Документы: `REQ-PRM-001`, `AC-PRM-01`, `SPEC-D` §5.11, `SPEC-T` §5.12а/§5.12б; руководство RU/EN — раздел «Системный промпт»/`System prompt` (секции и порядок, условия подсказки о терминале, переопределение, `--preview-request`); новая тема handbook `doc/handbook/{ru,en}/16-system-prompt.md` (id `system-prompt`) и перегенерированный `internal/handbook/content/*`; `doc/ai/quality/DECISIONS.md` (`D-242`), `doc/ai/STATE.md`, `doc/ai/plans/0113.plan-transcript-images.md`.
- Тесты: `TestInlineImageRequestHint` (Kitty/`regular`/iTerm2/disabled), `TestTranscriptInlineImageFallback` (iTerm2 WebP → метка), `TestInlineImagePromptDefaultOnly` (без подсказки промпт не упоминает изображения); `go test ./internal/tui ./internal/core -count=1` PASS; `make handbook-check`, `make docs-i18n-check`, `make glossary-check` PASS; push не выполнялся (`D-07`).

## 2026-12-24 (AI-ассистент) — BUG-0126: вложенный fence разной длины ломал отрисовку исходника Mermaid; разбор `max-tokens` (конфигурация модели)

- Основание: сообщение Автора 2026-12-24: «Вижу ошибку в отрисовке диаграммы выше. Заведи BUG и исправь»; отдельно: «Разберись с ошибкой: error: core: model response truncated by max-tokens limit (32768); increase max-tokens. Похоже у нас не верно настроена модель. Или BUG we?».
- BUG-0126 (P2, ИСПРАВЛЕН): `pkg/markdown/render.go` считал любую строку с префиксом ` ``` ` закрытием fence, не учитывая длину ограждения по CommonMark. Поэтому ` ```mermaid ` внутри ` ```` ` закрывал внешний блок, исходник `sequenceDiagram`/`graph LR` выводился обычным текстом без отступа, а не кодом. Исправление: `fenceBackticks` + `fenceLen`; закрытие только серией ≥ длины открытия без информационной строки, иначе строка — содержимое кода; язык снимается после всей серии бэктиков.
- Регресс BUG-0126: `pkg/markdown/fence_test.go` (`TestRenderNestedFenceKeepsInnerMermaidSource`, `TestRenderFenceClosingRejectsTrailingInfo`), `internal/tui/mermaid_test.go` (`TestTranscriptNestedFenceKeepsMermaidSource`); FAIL до / PASS после (`build/bugs/0126/repro-before.log`, `repro-after.log`); `go test ./pkg/markdown ./internal/tui ./internal/handbook -count=1` PASS; `blanklines-check` PASS; `doc/ai/bugs/0126.nested-fence-mermaid-rendering.md`.
- `max-tokens (32768)`: это `core`-ошибка обрыва ответа с пустым текстом (thinking-only) при `StopReason == max_tokens` — поведение по BUG-0011/0036 корректное, не BUG кода. Уточнение Автора: ошибка была с локальной моделью `bigpc-q4/qwen4-35b-a3b` (vLLM bigpc, ctx 262144, thinking включён шаблоном сервера), а не с облачной. В `~/.we/models.yaml` ей был задан `max-tokens: 32768`; за ход модель израсходовала лимит на reasoning (два обрыва по 32768 за 85 с, ~65k токенов) и не выдала финальный текст. Конфигурация исправлена через `we models model edit`: `bigpc-q4/qwen4-35b-a3b` → `max-tokens: 131072` (ctx 262144; vLLM принимает и ограничивает остатком контекста); живой `we run --model bigpc-q4/qwen4-35b-a3b --max-tokens 131072` — PASS. Прежние правки облачных моделей (`opencode-go/deepseek-v4.1-flash`, `deepseek-v4-pro`, `deepseek/deepseek-flash` → 32768) откатаны как не относящиеся к инциденту. Требуется перезапуск/перечитывание конфигурации в TUI-сессии. Код `we` не менялся; рекомендация мастеру/каталогу учитывать лимиты модели — отдельно.

## 2026-12-25 (AI-ассистент) — BUG-0131: redaction не пересканирует всю историю сессии на каждом шаге

- Основание: сообщение Автора 2026-12-25: «we соседней сессии тормозит. Вероятно есть утилизация CPU. Нужно понять в чем причина»; диагностика живого процесса `we tui --resume` в рабочем каталоге `clear-ssh` (постоянно ~100% CPU user space, в окнах до ~200%, без дочерних процессов и открытых файлов дерева) и `pprof`.
- Первопричина: `pkg/redact/detect.(*Compiled).Scan` последовательно применял 82 шаблона `FindAllStringSubmatchIndex` ко всей истории (3.7 МБ → 22.9 с CPU на проход); `internal/core/redaction_gate.go` для `PolicyMask` делал два полных прохода (`scanRequestCandidates` + `maskRequestCandidates`) на каждом шаге агента, а `redact.Engine` не кэшировал результаты скана.
- Исправление: кэш сырых `detect.Match` в `redact.Engine` (FIFO 4096 записей / 64 МиБ, сброс при смене библиотеки/опций; фильтрация allowlist/workspace/protected вне кэша), параллельный обход шаблонов в `Compiled.Scan` для текста ≥64 КиБ, для `PolicyMask` сразу `maskRequestCandidates` без предсканирования.
- Регресс: `pkg/redact/policy_cache_test.go` `Test_ScanCacheReusesAndInvalidates` (FAIL до / PASS после, `build/bugs/0131/repro-before.log`), `pkg/redact/detect/scan_parallel_test.go` `Test_ScanParallelMatchesSequential`; `go test ./pkg/redact/... -race -count=1`, `go test ./internal/core -count=1` PASS; замеры `build/bugs/0131/perf-before.log` → `perf-after.log`: 3.7 МБ scan1 22.89 с → 2.18 с, повторный scan 22.95 с → 151 µs, mask1 22.94 с → 91.6 мс.
- Документы: `doc/ai/bugs/0131.redaction-rescan-long-history.md`, `doc/ai/STATE.md`; push не выполнялся (`D-07`).

## 2026-12-25 (AI-ассистент) — BUG-0134: UTF-8 в plan-mode

- По сообщению Автора воспроизведён разрыв кириллицы перед многоточием. Исправлены обрезка виджета и проверка длины шага при записи и восстановлении.
- `go run ./tools/luatest extensions/plan-mode`: `Test_Widget_UTF8` FAIL до, 14/14 после; `make lua-check` PASS. См. `doc/ai/bugs/0134.plan-widget-utf8.md`.
- При завершении работы повторно подтверждён FAIL на `e6155c72` и PASS с исправлением, добавлена проверка границы 200/201 при восстановлении. Независимое ревью Lua-правок описано в отчёте BUG-0134.
- `make check` с версиями инструментов из CI завершился с кодом 0; `tui-width-check` — SKIP без DISPLAY. На предыдущем прогоне `internal/tui` получил 79,97% покрытия при пороге 80%; на повторном гейт прошёл без правок TUI или порога. Артефакты в `dist/bugs/0134/`.

## 2026-12-25 (AI-ассистент) — BUG-0135: UTF-8 в Lua-расширениях

- По сообщению Автора о `�...` в русских пунктах виджета todo исправлена байтовая обрезка UTF-8: в `todo` лимиты считаются по символам (`overflow_at`), обрезка виджета и восстановление списка сохраняют целые символы.
- Sweep класса по Lua-расширениям: тот же байтовый срез исправлен в `model-discovery` (`sanitize_error`), `git-commit` и `git-checkpoint` (`excerpt`) через `cut_utf8_bytes`; `plan-mode`, `prompt-rules`, `handoff`, `model-router`, `guard`, `conformance`, `beep` проверены и не требуют изменений.
- Регресс: `Test_Todo_UTF8`, `Test_Error_Truncation_UTF8`, `Test_Command_GitErrors_UTF8`, `Test_Command_Validation_UTF8` (FAIL до / PASS после, `dist/bugs/0135/before-*.log`, `after-*.log`); `make lua-check`, `make blanklines-check`, `make index-check` PASS.
- Документы: `doc/ai/bugs/0135.lua-utf8-truncation.md`, `doc/ai/STATE.md`; push не выполнялся (`D-07`).


## 2026-12-26 (AI-ассистент) <redact-token-scan> — квадратичный поиск токенов redaction vault (BUG-0142)

- Основание: сообщение Автора о процессе `we`, утилизирующем CPU. Диагностика живого `we tui --resume memory` (PID 2626803, бинарник `f150fd93`+dirty): ~102% одного ядра при простаивающей сессии; стек горячего потока из core-дампа — `Agent.runLoop` -> `prepareOutboundRequest` -> `maskExplicitRequest` -> `mapMessageStrings` -> `redact.(*Engine).MaskExplicitForScan` -> `maskExplicitLocked` -> `decodeEscapesLocked` -> `tokenAtLocked`; RIP в `decodeEscapesLocked` (`pkg/redact/engine.go:679/680`) и `runtime/maps.(*Iter).Next`/`memeqbody`.
- Первопричина: `tokenAtLocked` на каждом байте текста перебирал весь map `tokenTo` (vault) — O(длина текста x число токенов vault). Воспроизведено overlay-тестом: текст 1,04 МБ, N=1000 токенов — 23,0 с на один вызов `MaskExplicitForScan` (N=0 — 0,36 с); `Test_MaskExplicitForScanLargeVaultStaysFast` (180 КБ, 2000 токенов) — FAIL 7,76 с на `HEAD`.
- Исправление: префиксный trie по байтам (`tokenTrieNode`, ленивая постройка) для `tokenAtLocked` с сохранением semantics longest match; инвалидация в `registerLocked` (`pkg/redact/engine.go`) и `ImportVault` (`pkg/redact/vault.go`).
- Регресс: `pkg/redact/token_index_test.go` (`Test_TokenIndexLongestMatchAndEscapeParity`, `Test_TokenIndexInvalidatedOnVaultChange`, `Test_MaskExplicitForScanLargeVaultStaysFast`), FAIL до / PASS после (`dist/bugs/0142/before.log`, `after.log`); после: 1,04 МБ с 4000 токенов — 0,39 с; `go test ./pkg/redact ./internal/core -count=1` PASS.
- Документы: `doc/ai/bugs/0142.redact-token-scan-cpu.md`, `doc/ai/STATE.md`; живые процессы не останавливались; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) — HTML-обмен сессиями (`REQ-SES-003`, `D-258`, PLAN-0118)

- Основание: указания Автора о человекочитаемом машинночитаемом экспорте/импорте сессий без новых команд и об HTML для просмотра в браузере; RS-0033 (YAML/Markdown/XML/HTML), выбран HTML с встроенным каноническим payload.
- Реализация: `internal/session/html_interchange.go` (скрытый `<pre id="we-session-data" hidden>`, `ParseHTML`, строгая проверка/лимит/ошибки), `import_format.go` (`ImportFormat` auto|jsonl|html, `LoadFile`, symlink/regular-file guard), CLI `session import --format`, `--export` HTML-вход через `LoadFile`, TUI `/import` и описания `/export`/`/import`; `REQ-LLM-013` соблюдён (base64 не встраивается, `images_omitted` fail-closed).
- Проверки: unit `internal/session` (round-trip, ошибки, лимит, auto-detect/overwrite/symlink, fuzz HTML), CLI `TestSessionHTMLImportRoundTrip`, TUI `TestSessionHTMLImportRoundTrip` — PASS; `make go-check`/`make check` блокированы предсуществующим падением `TestGoldenFrames/autocomplete-80x24` и `E2E-015`/`UI-004` из-за незакоммиченной правки `internal/tui/layout.go` (`prefixCommandCompletions`), не из этой задачи; остальные проверяемые гейты PASS (см. QA-0100).
- Документы: `doc/SPEC/` (`REQ-SES-003`, `AC-SES-001`, SPEC-B/D/Q/T/W/H), `TRACE-MAP.tsv`/`TRACE.tsv`/`EVIDENCE.tsv`, `IDEA.md`, `FEATURES.md`, handbook/manual/man RU/EN, `D-258`, PLAN-0118, RS-0033, QA-0100; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) — уточнение CLI/TUI: флаг `--html` и пути экспорта по умолчанию

- По указанию Автора: `--format` заменён коротким флагом `--html` в `we session export/import` и TUI `/export`/`/import` (`--format` теперь отклоняется кодом 2); `--html` выбирает/принудительно задаёт HTML, импорт без флага автоопределяет формат, TUI-экспорт по `.html/.htm` остаётся HTML.
- Пути по умолчанию: CLI `we session export <id>` без файла — stdout (JSONL или HTML с `--html`); TUI `/export` без пути — `<id>.jsonl` или `<id>.html` в рабочем каталоге (имя как в каталоге сессий, расширение по формату).
- Проверки: `go test ./internal/session ./internal/cmd` PASS; `go test ./internal/tui -run 'TestSessionTransfer|TestSessionHTMLImport|TestCommandRegistry'` PASS; обновлены docs/SPEC/handbook/manual/man/FEATURES, `D-259`; push не выполнялся (`D-07`).

`D-259` ПРИНЯТО И РЕАЛИЗОВАНО 2026-12-26 (уточнения Автора: «добавим лишь флаг --html. Так будет короче»; «в CLI без файла — stdout, в TUI — такое же имя файла как в каталоге сессий, только с требуемым расширением (jsonl или html)»). Синтаксис `we session export/import` и TUI `/export`/`/import`: флаг `--html` заменяет `--format` (`export [--html] [file]`, `import [--html] [file]`; `/export [--html] [path]`, `/import [--html] <path>`); без `--html` экспорт — JSONL (TUI-экспорт по `.html/.htm` — HTML), импорт автоопределяет формат, `--html` принудительно задаёт HTML; CLI-экспорт без файла пишет в stdout, TUI без пути — `<id>.jsonl` или `<id>.html` в рабочем каталоге (как имя файла в каталоге сессий). Обновлены `REQ-SES-003`, `AC-SES-001`, `SPEC-B/D/T/W/Q`, справка, handbook/manual/man RU/EN, `FEATURES.md`, PLAN-0118, QA 0100; тесты `TestSessionExportHTML`, `TestSessionHTMLImportRoundTrip`, `TestSessionTransferRoundTrip`; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) — RS-0035 и PLAN-0120: ошибки инструментов, guard и progress stall

- Исследование `doc/ai/research/0035.tool-error-recovery-analysis.md`: 17 675 уникальных `tool_result`, 1 563 ошибки в 72 сессиях; строгий B 607 (38,8%), A 956; 101 ошибка уже невоспроизводима (62 unresolved placeholder, 10 pipe false positive, 29 legacy surrogate warn) и не дорабатывается.
- Реализация по `PLAN-0120`: контекстный сканер shell-конструкций (`shellscan.go`: кавычки/heredoc/комментарии, `$'` только unquoted), семантика шаблонов `grep`/`rg` (`guard_args.go`), progress stall по повтору класса детерминированного отказа и чередованию A/B (`progress_failure.go`, `agent.go`), правила shell guard в системном промпте, усиленный контракт redaction и сообщения, подсказки `bash` (пустой вывод/таймаут), `handbook` (suggested topics), описания `plan-mode`/`todo`.
- SPEC: `SPEC-F` `REQ-SEC-032/038/047`, `SPEC-D` §5.11. Детерминированная оценка: 187 из 307 historical dynamic-записей проходят сканер, 120 активных конструкций отклоняются; 11/257 secret-записей (шаблоны поиска) пропущены, 28 остаются secret deny.
- Проверки: `go test ./internal/tools ./internal/core` PASS (покрытие 82,0%/86,2%), `go run ./tools/luatest extensions/plan-mode`/`todo` PASS, `go vet`, `blanklines-check`, `trace-check`, `ai-docs-check`, `secdev-check` PASS; push не выполнялся (`D-07`).

## 2026-12-26 (AI-ассистент) — обновление зависимостей Go (указание Автора)

- Основание: указание Автора «Обнови зависимости в go.mod». `go get -u ./...` и `go mod tidy`: `github.com/azorg/cterm` v0.0.6→v0.0.7, `github.com/coder/websocket` v1.8.15→v1.8.17, `github.com/yuin/gopher-lua` v1.1.1→v1.1.2; транзитивно `modernc.org/sqlite` v1.37.1→v1.64.0 (встроенный SQLite 3.54.1), `modernc.org/libc` v1.65.7→v1.83.5, `modernc.org/memory` v1.11.0→v1.13.2, `golang.org/x/sys` v0.50.0→v0.51.0, добавлен косвенный `golang.org/x/tools` v0.54.0, `x/exp`/`x/mod` удалены из go.mod, `go-humanize` v1.1.0, `go-isatty` v0.0.24, `go-strftime` v1.2.2.
- Реестр `pkg/EXTERNAL.md` обновлён (версии, SQLite 3.54.1, строки `go-isatty` и `x/tools`, удалена `x/exp`); лицензии сверены по LICENSE скачанных модулей (MIT/ISC/BSD-3-Clause, классы не изменились).
- Проверки: `go build ./...`, `go vet ./...`, `go test ./...` PASS; `make go-check`, `make lint` (0 issues), `go mod verify`, `make check-external`, `make blanklines-check`, `govulncheck ./...` (No vulnerabilities found) PASS; `make check` остановлен на `scaffold-check` из-за незакоммиченных правок другой сессии (`we-tui-testing` SKILL/UI-107), не связанных с зависимостями; `gosec-check` — SKIP (внешний `gosec` без флагов `-nosec-require-*`). Push не выполнялся (`D-07`).

## 2026-12-27 (AI-ассистент) — BUG-0151: обрезанный сверху баннер при выходе из TUI без моделей

- Основание: сообщение Автора о запуске `we` без `models.yaml` и немедленном выходе: в терминале обрезан сверху баннер. Воспроизведено в tmux 80×24 (`dist/bugs/0151/before.log`): `runRawMode` обрезал `s.transcript` до 20 строк до `filterExitTranscriptLines`, предупреждение об отсутствии моделей вытесняло верх баннера.
- Исправление: `formatFullscreenExitOutputMode` фильтрует startup help/секции и затем ограничивает вывод `limitExitTranscriptLines`, сохраняя блок баннера/версии целиком и свежий хвост диалога; `runRawMode` передаёт полный транскрипт. Проверки: unit `TestFullscreenExitOutputKeepsCompleteBannerWithoutModels`, `TestLimitExitTranscriptLinesKeepsBannerAndLatestTail`; tmux `UI-108` (`dist/bugs/0151/after.log`, `UI-108` PASS); `go test ./internal/tui` PASS.
- Документы: `doc/ai/bugs/0151.exit-banner-clipped.md`, `doc/ai/qa/TUI-CHECKS.tsv`, `scripts/tui-tmux-test.py`, `.agents/skills/we-tui-testing/SKILL.md`, `doc/ai/STATE.md`; push не выполнялся (`D-07`).

## 2026-12-27 (AI-ассистент) — D-265 / REQ-CFG-023: kebab-case для JSON/YAML-тегов и миграция конфигов пользователя

- Основание: сообщение Автора о подозрении на BUG и нарушение CODING-STANDARD: сторонники `kebab-case` для JSON/YAML-тегов, нужны доработки и миграция конфигов текущего пользователя; если требование каркаса уже есть, но не выполняется — оформить как BUG каркаса. Проверка: в `doc/CODING-STANDARD.md` и `doc/SPEC/` явного требования не было (шаблон ai-rnd §8.5 ограничивается стабильными именами/тегами), поэтому это пробел стандарта, а не BUG существующего требования; правило закреплено в `CODING-STANDARD` §8.6, `SPEC-B` §1, `REQ-CFG-023` и гейте `make tags-check`.
- Реализация: `tools/tagcheck` (allowlist внешних протоколов и LLM tool-schema); `internal/config` — kebab-case-теги Config/pi-типов, алиасы legacy на чтение, миграция ключей YAML/JSON с сохранением комментариев (`keymigrate.go`, `MigrateLegacyKeys`, `we config migrate` и запись); тема TUI (kebab-ключи, legacy-алиасы и `MigrateThemeFile`), манифест расширения (`api-version`, legacy `api_version` и `MigrateManifestFile`), библиотека redaction (`validate-full`/`before-any`/`ignore-case`, legacy-алиасы и `MigrateLegacyYAMLFile`), сессии/core (`custom-type`, `images-omitted`, `tool-calls`, `duration-ms`, `token-continuations` с чтением legacy), кэш индекса (`schema-version`, `mtime-ns`, `cache-bytes`, `SchemaVersion=2`), журнал аудита и JSON калибровки; текущие файлы пользователя мигрированы (`~/.we/config.yaml`, `~/.we/ext/*/manifest.yaml`, `~/.we/redaction-templates.yaml`), бэкап в `/tmp` вне репозитория.
- Проверки: `go test ./... -count=1` PASS; `make check` PASS (включая `tags-check`, `tui-tmux-check` UI-109, `cli-pty-check`, `config-coverage-check`, `readme-check`, `lint`, `gosec-check`, `safe-go-scan`); `make handbook`/`make readme`/`make index` обновлены; `we config validate` — ok (остаточное предупреждение о `redaction.disable` было и до изменения).
- Документы: `doc/CODING-STANDARD.md` §8.6, `doc/SPEC/SPEC-B-data-model.md`, `REQ-CFG-023`, `TRACE-MAP.tsv`/`TRACE.tsv`, `D-265`, `doc/ai/qa/TUI-CHECKS.tsv` (`UI-109`, 95 checks), `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`, руководства RU/EN, handbook/man; push не выполнялся (`D-07`). Обобщаемый урок (правило kebab-case для тегов JSON/YAML в шаблон `ai-rnd`) — вернуть в `ai-rnd` отдельным изменением по его регламенту.
