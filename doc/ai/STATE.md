# we — СОСТОЯНИЕ РАЗРАБОТКИ

| Поле | Значение |
|---|---|
| PLAN-0133 — итог | 2027-01-02: [QA-0150](qa/0150.navigation-release.md), снимок `4000a449` — 2309/2309. BUG-0210–0218 технически закрыты, приёмка за Автором. Предыдущие записи ниже исторические. |
| Языковая матрица, 2027-01-02 | [PLAN-0133](plans/0133.plan-navigation-output.md#10a-полный-повтор-языковой-матрицы-на-6573977b), `6573977b`: 2308 PASS, 1 FAIL (`cold.no-store`), без BLOCKED; 10 провайдеров, 15 языковых идентификаторов, 41 суффикс. [Новый артефакт](qa/evidence/0133.language-final.json); исходное свидетельство и приёмка не изменены. |
| Навигация, 2027-01-02 | [PLAN-0133](plans/0133.plan-navigation-output.md) — черновик. [BUG-0214](bugs/0214.grep-global-limit.md) и [BUG-0215](bugs/0215.read-offset.md) воспроизведены, не исправлены. Ожидается согласование объёма и поведения. |
| Голос, helper и `say-select`, 2027-01-02 | [BUG-0219](bugs/0219.voice-helper-missing-message.md) ЗАКРЫТ: при отсутствии `we-voice-helper` в `PATH` общий `lookupVoiceHelper()` (`internal/cmd/voice.go`) выдаёт подсказку — найденный `~/.local/bin/we-voice-helper` и каталог для `PATH` либо `make install-lua-extensions`; регрессы `TestVoiceHelperMissingHint` (FAIL до / PASS после), `TestTranscribeHelperNotFound`; `go test ./internal/cmd -run 'TestSay|TestVoice|TestTranscribe|TestFlatVoice'` PASS, `go vet`, `make blanklines-check` PASS. Заведён [BL-0009](backlog/0009.voice-select-ux.md) В ПЛАНАХ (подсказка при `voice_missing` и короткие имена голосов в `/say-select`); `make backlog-check` SKIP без `ai-rnd`, сводка/индекс бэклога обновлены вручную в формате генератора. |
| Оценка вариантов, 2027-01-02 | [RS-0075](research/0075.index-product-decision.md): рекомендовано оставить индекс опциональным. Ленивый кэш проверен на известных путях, но замена не доказана. RS-0074 v3: экономия байтов офлайн, живой контроль A не прошёл, 0/16 задач. |
| Повтор на `0a3875fc` | [Резидентные сессии](../../bench/index-navigation/rs0073/resident.md): порог экономии впервые достигнут на 25 запросах; после перезапуска быстрее тёплый B. [Массовые изменения](../../bench/index-navigation/rs0073/churn.md): 22 сверки прошли. |
| Структурный поиск, 2027-01-02 | [RS-0073](research/0073.index-storage-tradeoffs.md): проверены сессионный и ленивый дисковый кэши на малом корпусе, обнаружена неполнота буквального отбора. [RS-0074](research/0074.navigation-agent-tasks.md): v1 заблокирован; v2 прошёл оба синтетических контроля с точным паритетом. После прерывания выполнены оставшиеся шесть пар без переигрывания первых двух. 11/16 остановлены бюджетом выдачи инструментов, полных пар нет. Вывод об эффективности не сделан. |
| Структурная навигация RS-0071 | На 19 файлах тёплый индекс обогнал повторный разбор, но не кэш неизменяемой сессии. На крупных файлах преимущество C в 5/6 сопоставимых картах (4/6 по порогу 20%). [Методика и ограничения](research/0071.structural-navigation-value.md). |
| Независимая выборка RS-0072 | [Свидетельство](qa/evidence/0072.holdout.json): BigPC `local-llm`, 32/32, восемь новых файлов `we`/Linux. A и C: 16/16 семантически и строго полных, 42/42 диапазона; медианы парных изменений C: +16,7% токенов и +12,6% времени API+поиск. Порог качества и порог экономии не достигнуты. |
| Локальный пилот RS-0072 | 2027-01-01: [протокол BigPC v1](qa/evidence/0072.bigpc-replay.md), `local-llm`, веса неизвестны; 16/16, A 6/8 и C 8/8 полных ответов. +25 п.п. при росте времени и токенов — сигнал для независимого повтора. Исходный заблокированный префлайт сохранён. |
| Пользовательская установка Lua | Цель `make install-lua-extensions`: проверены 22 пакета, повтор без скачивания и синтез RU/EN в изолированном HOME (см. `AGENT-LOG.md`). Повторный `make check` завершён: PASS с пропусками `tui-width-check` и `govulncheck-check`; независимое ревью не проводилось. |
| Живой пилот RS-0070 | 2027-01-01: на `4d54ffdf` через настроенный маршрут `gpt-6.3-astra` завершены 24/24 ячейки полного Linux, 12/12 пар; формальная проверка JSON 24/24, семантическая оценка ожидается. Индекс вызван один раз; преимущества не установлены. Свидетельства и команда проверки — `AGENT-LOG.md`. |
| Индекс, итог RS-0070 | 2027-01-01: [QA-0149](qa/0149.index-live-pilot.md), `gpt-6.3-astra`, 24/24 A/B на полном Linux, обе ветки 12/12; `idx` в 1/12 B. Порог расширения не достигнут, окупаемость не установлена. Итог [RS-0070](research/0070.index-effectiveness-methodology.md) §14 на рассмотрение Автору. |
| Индекс, перепроверка RS-0070 | 2027-01-01: [QA-0148](qa/0148.index-published-replay.md): `4d54ffdf` — полный тёплый Linux 60/60, конфигурация 30/30, независимые регрессы 15/15; обновления на A4 13/13. Холодная пара A5/A6 завершена за 30:38,330 и 30:06,715 с побайтно одинаковыми ответами `build`, `check`, `stats`; на момент отчёта живой повтор не запускался. |
| Готовность BL-0008 | PLAN-0131 остаётся черновиком: вопросы RS-0069 §7 открыты, подтверждения стенда нет. |
| Индекс, продолжение RS-0070 | 2027-01-01: [QA-0146](qa/0146.index-effectiveness-followup.md): A2 CLI полное Linux C+Rust 33:20,222, 64 985 файлов, свежий снимок; A3 воспроизвела потерю индексного тайм-аута внутри транзакции; после исправления запущена A4. BUG-0210–0212 исправлены и целевые регрессы независимо проверены; карточки открыты до полного гейта. |
| Голос, доказательства | 2027-01-01: BUG-0192 и BUG-0193 независимо перепроверены на `4512bd58` (§6a); границы живой приёмки не изменились. |
| Индекс, дефекты провайдеров (BUG-0196..0209) — ЗАКРЫТЫ | 2027-01-01: все 14 дефектов закрыты и независимо перепроверены `gpt-6.3-astra` (два круга: первый круг 6 PASS / 6 FAIL, второй круг 6/6 PASS) — [QA-0144](qa/0144.index-provider-defects-closure.md), записи ревью [AGENT-REVIEW-0196-0207](quality/AGENT-REVIEW-0196-0207.md) и [AGENT-REVIEW-0208-0209](quality/AGENT-REVIEW-0208-0209.md). Исправлено (исполнители `gpt-6.2-sol`, коммиты `e341073b`, `cba9b7d5`, `a601c3f1`): js-ts `namespace`/`module`, функциональные выражения (IIFE не даёт запись), `#name`-методы, `.tsx/.jsx/.mts/.cts` и парные JSX-теги без ложного `partial` (BUG-0196..0198); lua `M.f = function()` (BUG-0199); bash `export`/`readonly`/`local`/`declare` (BUG-0200); go методы интерфейсов и generic-ограничения `*int`/`~int` (BUG-0201); csharp `enum`/`struct`/`record`/`delegate` без ложных `record` из `using`-алиасов (BUG-0202); rust `type`/`const`/`static`/`union`/`macro_rules!` (BUG-0203); docs `.markdown/.mdx`, man 2/4/6/9 и HTML-комментарии Markdown (BUG-0204); python `.pyi` (BUG-0205); c-family `.hh/.hxx/.h++/.c++` с расширением токена расширения до `^[a-z0-9+]{1,16}$` в `pkg/ext`/`idxsvc`/`idxbroker` (BUG-0206); kotlin `constructor`/`init` и многострочное делегирование (BUG-0207); `owner` выведен в `idxsvc.Record`, SQL-выборки всех провайдеров, JSON-снимок и MCP, участвует в дедупликации (`D-332`, BUG-0208); табличный тест `TestExtIndexProviderPartialAndFalsePositives`, корпуса с ручной разметкой у всех десяти провайдеров и Lua-регрессы `partial`/ложных совпадений (BUG-0209). Трассировка: `REQ-IDX-008` и `AC-IDX-009` — `PASS` (`TRACE.tsv` перегенерирован); `make check` — PASS; остатков нет. |
| Lua, многофайловость и SQL-слой индекса (PLAN-0132) | 2027-01-01: [PLAN-0132](plans/0132.plan-lua-multifile-and-sql-layer.md) ВЫПОЛНЕНО по указанию Автора («пойти по длинному пути»: многофайловость Lua-расширений и вынос SQL-слоя). Песочный `require` в новом `internal/luaload` (только каталог расширения через `os.Root`, regular-файлы без симлинков, лимиты 1 МиБ/4 МиБ/64 модуля/глубина 8, детекция цикла, кэш на VM, `Reload` перечитывает модули; покрытие 94.6 %), регистрация в `pkg/ext` и харнессе `tools/luatest`; SQL-слой девяти `extensions/index-*` вынесен в `store.lua`, `main.lua` без SQL (0 вхождений), DDL и контракт `we.index` не менялись, батчи и границы транзакций сохранены. `REQ-EXT-075`, `AC-EXT-28` → PASS; [QA-0142](qa/0142.lua-multifile-sql-layer.md): замер 200k-фикстуры до/после — build 1.353→1.342 с, p95 135→133 мс, счётчики идентичны. Документы: [ADR-0095](adr/0095-lua-multifile-require.md), `D-331`, SPEC-D §5.9/SPEC-X/SPEC-Q/SPEC-H/TRACE, скил, manual RU/EN, handbook. Остаток: общий межрасширенческий Lua-модуль — вне границ (нужно решение по доверию). Push не выполнялся (`D-07`); приёмка — за Автором. |
| Индекс, эффективность (RS-0070) | 2027-01-01: [RS-0070](research/0070.index-effectiveness-methodology.md) §13, [QA-0145](qa/0145.index-effectiveness-current.md): ретроспектива, Go/Lua на полном `we`, размеченные Go/Lua/C/Rust срезы, контентная свежесть и CLI/MCP, 12 живых A/B/C ячеек; независимый разбор `gpt-6.3-astra`. Подтверждены открытые [BUG-0210](bugs/0210.index-quota-preservation.md), [BUG-0211](bugs/0211.index-false-capped-truncation.md), [BUG-0212](bugs/0212.index-refs-whitespace.md). Полные повторные серии Linux и преимущество агента не подтверждены. |
| TUI, `@`-дополнение каталога | [BUG-0195](bugs/0195.at-directory-completion-parity.md) ЗАКРЫТ (возвращён Автором и повторно закрыт 2027-01-01: `@~/work/li` + `Tab` не работал, потому что `walkAtEntries` обходил корень через `WalkDir`/`Lstat` и корень-символическая ссылка (`~/work` в этой среде) не листился; корень разыменовывается `EvalSymlinks`, ссылки внутри подкаталогов не разыменовываются, как `/cd`; регресс `TestAtCompletionTildeSymlinkedRootParityWithCD`, tmux `UI-112`, сверка 327 префиксов `~/work` — 0 расхождений по каталогам; `REQ-TUI-048`/`AC-TUI-09`, manual RU/EN, handbook): `@`-токен с каталоговой частью не дополнял каталог как `/cd`, потому что `computeAtCompletions` считал `Tab`-префикс по basename всех рекурсивных совпадений и файлы/вложенные совпадения блокировали (`@doc/ai/au` → `@doc/ai/audit` без `/`, `@doc/ai/d`/`p`/`l` не менялись); добавлен приоритет непосредственных подкаталогов введённого каталога (единственный — полное значение с `/`, несколько — общий префикс имён; при `adr/`/`audit/` без изменений, как `/cd`), файлы и вложенные совпадения остаются в меню; `REQ-TUI-048`/`REQ-TUI-024`/`AC-TUI-09` уточнены (`D-329`); регресс `TestAtCompletionTabDirectDirectoryParityWithCD`, tmux `UI-111`; 83 пробы каталогов `doc/ai` — 0 расхождений с `/cd`; `go test ./internal/tui` PASS; manual RU/EN и handbook обновлены. |
| Голос, остатки PLAN-0122/PLAN-0129 (QA-0141) | 2026-12-31: остатки `PARTIAL` закрыты насколько достижимо без Автора — [QA-0141](qa/0141.voice-acceptance-leftovers.md). Найдены и закрыты [BUG-0193](bugs/0193.voice-meter-dc-offset.md) (индикатор показывал −13 dBFS на тишине из-за DC-смещения микрофона +6900: `level` считает AC-RMS) и [BUG-0194](bugs/0194.voice-selftest-marker-race.md) (редкий ложный FAIL `--self-test` из-за неатомарной записи маркеров: `.tmp` + `os.replace`). Живые пробы: петля «Piper RU → динамик → микрофон» (WER 7,1 % по эталону Автора, 14 слов), tmux 100×30 и 80×24 (`/voice-level`/`/voice`/`/say-test`, `Alt+V`/`Alt+X` в `/tmp/accept` и в `/home/user` при `trust denied`), длинная запись 260 с, 100 циклов по файлу и 100 по реальному устройству, `SIGKILL` без сирот, `we say-select` меняет голос, EN TTS→STT совпал, `--lang mixed`, звук на приёмнике (`parec`-монитор), чистый профиль без `~/.we`. Трассировка: `REQ-VOICE-004/005/007/008/009/010` и `AC-VOICE-04/05/07/08/09/10` → `PASS`; `REQ-VOICE-001/002/003/006` и `AC-VOICE-01/02/03/06` остаются `PARTIAL` (слепое прослушивание человеком, чистая установка ОС, живая речь > 240 с, Windows — `BL-0008`). |
| Голос, PLAN-0129 / BL-0006 — ЗАКРЫТО | 2026-12-31: PLAN-0129 ВЫПОЛНЕНО по приёмке Автора (ответ «Закрывай»), `BL-0006` РЕАЛИЗОВАНО, `REQ-VOICE-011`/`AC-VOICE-11` PASS, [BUG-0192](bugs/0192.transcribe-interrupted-wav-header.md) закрыт; [QA-0140](qa/0140.plan-0129-voice-documents.md) §4b–4d. Живая приёмка с Автором: записи 10,375 с и 176,125 с (подтверждена Автором) → WAV/FLAC одинаковый текст 0600, исходники не изменены; отказы `output_exists`/`decode_failed`/`model_missing`, отмена CLI код 130; `/say --file long-doc.txt --out long-doc.wav` — 320,795 с, 0600; TUI `/transcribe` в tmux 100×30 с отменой `Escape`. Остатки `PARTIAL` вне закрытия: живая запись > 240 с, прослушивание длинного WAV слушателем, эталон WER на живой речи, нативная Windows. |
| Голос, PLAN-0129 / BL-0006 — живая приёмка с Автором | 2026-12-31: [QA-0140](qa/0140.plan-0129-voice-documents.md) §4b–4c, [BUG-0192](bugs/0192.transcribe-interrupted-wav-header.md) ЗАКРЫТ (`repaired_wav`: прерванный `arecord` WAV с завышенным размером `data` декодируется через приватную копию, регресс в `--self-test`). Живые записи Автора: `short-ru.wav` 10,375 с и `long-ru.wav` 176,125 с (подтверждена Автором) → WAV и FLAC дают одинаковый текст 0600, исходники не изменены; `output_exists`, `decode_failed`, отмена CLI код 130, путь по умолчанию, `--model small` → `model_missing`; синтетический 300-секундный WAV — 24,3 с; `/say --file long-doc.txt --out long-doc.wav` — 320,795 с, 0600; TUI `/transcribe` в tmux: `VOICE transcribing` → `Transcribed: … (191 B)`, `Escape` → `Voice stopped` без файла. Остаток: живая запись > 240 с, прослушивание слушателем, эталон WER, Windows; решение о приёмке — за Автором. |
| Голос, PLAN-0129 / BL-0006 | ВЫПОЛНЕНО со стороны исполнителя (приёмка Автора ожидается): `D-328`, [PLAN-0129](plans/0129.plan-voice-documents.md), [QA-0140](qa/0140.plan-0129-voice-documents.md). Команда `/transcribe` и CLI-паритет `we transcribe` (`extensions/voice/{main.lua,voice_helper.py,manifest.yaml,main_test.lua}`, `internal/cmd/{transcribe.go,transcribe_test.go,cmd.go,voice.go,help.go,say.go}`): WAV/FLAC → новый UTF-8-файл (по умолчанию `.txt`) через FFmpeg (моно PCM 16 кГц s16) и `whisper-cli` с Silero VAD; прогресс, отмена (`Escape`/`Alt+X`/`/voice-stop`, в CLI `Ctrl+C`/`Escape` → 130), атомарная запись 0600 без перезаписи (`output_exists`), отказ симлинков/совпадения путей/нехватки места, лимиты 1800 с и 4 МиБ, исходник не меняется, без микрофона/сети/хода модели. Текст → WAV — существующий `/say --file --out` (WAV 46,579 с из документа 1240 Б, 0600, исходник не изменён). Спецификация: `REQ-VOICE-011`, `AC-VOICE-11` (`PARTIAL`), `REQ-VOICE-006`, `SPEC-W`; `luatest extensions/voice` — 54 PASS, self-test OK, `TestTranscribe*` — ok, `TestCommandMap` — ok; остаток: эталон на живой речи и записи длиннее лимита диктовки, длинный файл > 5 мин, Windows; `BL-0006` остаётся В ПРОЦЕССЕ РЕАЛИЗАЦИИ. |
| Дата | 2027-01-01 |
| Ядро, BUG-0191 | [BUG-0191](bugs/0191.thinking-only-final-response-stops-run.md) ЗАКРЫТ: ответ модели с непустым `thinking`/`reasoning` и пустым видимым `text` без `tool_use` при обычном завершении (не `max_tokens`) завершал ход `protocol_error` (`core: model returned no text content`); добавлено ограниченное восстановление — до 2 повторов с `thinkingOnlyRetryPrompt`, сброс счётчика на обычном ответе, после исчерпания — `protocol_error` с числом попыток. Регрессы `TestRun_ThinkingOnlyResponseRecoversViaBoundedRetry`, `TestRun_ThinkingOnlyResponseExhaustsBoundedRetry`, `TestRun_TrulyEmptyResponseStillFailsImmediately` (FAIL до / PASS после, `dist/bugs/0191/`); `go test ./internal/core`, `-race`, `./internal/tui`, `./internal/cmd` PASS; `REQ-SEC-038`/`REQ-TUI-013`, `TRACE-MAP.tsv`/`TRACE.tsv`, `EVIDENCE.tsv` обновлены; независимый ревьюер `reviewer-0191` — код/SPEC/регресс PASS; коммит `4ee8a902`. |
| Голос, права: кэш проектного файла | [BUG-0190](bugs/0190.project-local-permissions-reparse-hang.md) ЗАКРЫТ: `loadProjectLocal()` (`internal/perm/service.go:696`) на каждом `List`/`Decide` перечитывал проектный `.we/permissions.yaml` (`/home/user/.we/permissions.yaml` — 8420 строк, 533 project-записи при `~/.we -> .we-work`); таймер `voice` (100 мс) через `capabilityGrant` занимал Lua VM, `waitShortcutVM` (50 мс) не успевал, `Alt+V` из `/home/user` зависал на `VOICE transcribing...`. `Decide`×100: 2,352 с → 7,96 мс. Кэш `projectLocalCache` (size+mtime, лимит 8) в `internal/perm/service.go`; регрессы `TestProjectLocalCacheAvoidsReparse` (FAIL до: `33750` аллокаций / PASS после: `4`, порог 50) и `TestProjectLocalCacheInvalidation` (внешняя правка подхватывается, allow игнорируется) в `internal/perm/project_cache_test.go`; `go test ./internal/perm` и `-race` PASS; живой TUI tmux 100×30 из `/home/user`: `Alt+V` → `REC ... dBFS` → `VOICE transcribing...` → `Voice: silence` без зависания. Документы: [QA-0139](qa/0139.project-local-permissions-cache.md); коммит `fix(perm): cache project-local permissions file` в `develop`. |
| Расширения, симлинк-алиас | [BUG-0189](bugs/0189.extension-symlink-alias-duplicate.md) ЗАКРЫТ: `~/.we -> .we-work` давал два пути к одному каталогу расширения при запуске из `/home/user` (`project voice` и `user voice`), `counts[voice] == 2` отключал capability/задачи/таймеры/`ShortcutHandlers`, и `Alt+V`/`/voice` не запускал голосовой ввод; дедупликация по реальному пути (`Clean` + `EvalSymlinks`) в `pkg/ext/ext.go` (`List`), `internal/cmd/ext_runtime.go` (`extensionDiscoveryInfosWithConfig`) и `internal/tui/resources.go` (`extensionResourceItems`); регрессы `TestListDeduplicatesSymlinkAlias`, `TestExtensionDiscoveryDeduplicatesSymlinkAlias`, `TestExtensionResourcesDeduplicateSymlinkAlias` — FAIL до / PASS после; живой TUI из `/home/user`: `Alt+V` → `REC 00:00/04:00 -12.9 dBFS` и `we-voice-helper stt`; `go test ./pkg/ext ./internal/tui ./internal/cmd` PASS. |
| Индекс, PLAN-0127 этап 3 (S0–S7) — закрыт со стороны исполнителя | S0–S7 и остатки закрыты ([QA-0137](qa/0137.index-stage3-closure.md), [QA-0138](qa/0138.index-stage3-leftovers-closure.md)): внешние index-провайдеры `extensions/index-{c-family,rust,go,docs,lua,bash,python,js-ts,csharp,kotlin}`, фасад `internal/idxsvc`, брокер `internal/idxbroker`, хранилище `internal/idxstore` (квота `index.quota-mb`/`WEIDX_QUOTA_MB` суммарно по провайдерам корня с sidecar), генератор карт `internal/idxmaps`/`tools/indexmaps`; `we idx …`, MCP, `doctor`, TUI `/idx` через фасад; инструмент `idx` только при активном провайдере; встроенные `internal/idx`, `internal/ext-idx`, `internal/tools/idx.go` удалены (`f9732529`). Конфигурация `index.quota-mb`/`index.priority`/`index.disabled`, `export` с записями провайдеров и `truncated`. Исправлены [BUG-0188](bugs/0188.index-bash-extensionless-shebang.md) (Bash без расширения по shebang) и ложный `partial` Markdown в `index-docs`. Замеры: Linux 7.3.11 C+Rust — 64 985 файлов, 7 346 006 записей, БД 1 972 920 320 Б, 0 `partial`, CLI `we idx build` 5,97 с / RSS 785 МиБ ([QA-0136](qa/0136.index-stage3-cfamily-linux.md), [QA-0138](qa/0138.index-stage3-leftovers-closure.md)); дерево `we` (Go+Lua+Markdown) — 2 305 файлов, 23 740 записей, 5,0 МБ, 0 `partial`, p95 90–204 мс; корпус 200k строк — 1,236 с, 184 320 Б, p95 120 мс; бинарь 25 948 320 → 25 309 344 Б, зависимостей 319 → 311. Трассировка IDX — `PASS` (исторические `AC-IDX-001..005` — `SKIP`); `make check`, `make test-race`, `make windows-check` PASS; `make pre-release-check` — см. QA-0138. Приёмка этапа 3 Автором — ожидается. |
| Расширения, симлинк agent-dir | [BUG-0186](bugs/0186.symlinked-agent-dir.md) ЗАКРЫТ: `installedSettings` отвергал установленное расширение, если `agentDir` (`~/.we -> .we-work`) или путь `<agentDir>/ext/<name>` содержит симлинк, — из-за этого `/say-test` в TUI возвращал `Voice: permission_denied`, `/say-list` показывал `espeak` вместо `piper`, `we ext config voice` — `expected a valid installed Lua extension`; симлинк-проверки пути установки удалены (`os.Stat` вместо `os.Lstat`, без `EvalSymlinks`), проверка формы пути и запрет симлинков для хранилища `ext-config` сохранены. Регресс `TestInstalledSettingsAndGrantThroughSymlinkedAgentDir` FAIL до / PASS после; живой TUI `/say-test` → `VOICE speaking`, `we say-settings` читает `piper`; `go test ./internal/cmd` (целевые) и `go test ./pkg/ext` PASS. |
| Песочница bash, симлинк-маски | [BUG-0187](bugs/0187.bwrap-symlink-mask.md) ЗАКРЫТ: `sandboxedCommand` передавал в bwrap `--tmpfs` на симлинк (`~/.we -> .we-work`, а также `WE_AGENT_DIR`/`$HOME/.ssh`), bubblewrap отказывался монтировать поверх симлинка — все bash-команды под строгой политикой падали (`bwrap: Can't mount on symlink destination /home/user/.we`), `Test_OS_SandboxLinuxBwrap`/`TestPrivGuardTUIUserShell` FAIL. Пути масок канонизируются (`EvalSymlinks`, дедупликация), при ошибке — исходный путь (fail-closed). Регресс `Test_OS_SandboxMaskSymlinkedAgentDir` FAIL до / PASS после; `go test ./internal/tools ./internal/cmd -count=1` PASS. Остаток: аналогичные маски в `pkg/ext/runtime.go` (Go/Python-песочница). |
| TUI, статус расширения | [BUG-0184](bugs/0184.extension-status-timeout.md) ЗАКРЫТ: `ui.setStatus`/статус расширения в футере получил TTL (`ui.status-timeout-seconds`, 0..3600, умолч. 5 с; `0` — без автoскрытия) — `UIHost` хранит `statusAt`/`statusTTL`, `snapshot` очищает истёкший статус, `runRawMode` перерисовывает кадр по `statusExpired`; пустой `setStatus("")` очищает сразу; ключ поддержан в конфиге/env/`/config`/дереве меню. Регрессы `TestUIHostStatusAutoHide`, `TestUIHostStatusExpiredRemovedFromFooter`, `TestStatusTimeoutFromConfig`, `Test_UIStatusTimeoutConfigValidation` PASS; `go test ./internal/config ./internal/tui` PASS; гейты config-coverage/docs-i18n/handbook/confdocs PASS. |
| Закрытие minillm (S0–S11) | PLAN-0128 ВЫПОЛНЕНО (S0–S11; приёмка Автором), [QA-0133](qa/0133.minillm-closure-review.md): независимое ревью `reviewer-minillm` — PASS по коду, тестам, живым прогонам и гейтам (модуль `minillm/...`, `internal/localllm`, `internal/config`, `internal/tui`, `internal/cmd`, `internal/core/selfhelp.go`; тесты слота `AC-MINILLM-04`, HTTPS/Lstat/права загрузки, зависимость `golem`; живой прогон Qwen3-0.6B, RPC; гейты PASS). Замечания D1–D7 учтены (статус плана, путь интеграции в SPEC §1.2, запись `AGENT-REVIEW.md`); остатки: `make install` от root — SKIP, 1.7B/4B не скачаны, REQ-MINILLM-051 подтверждён частично (D3), `[Extension: todo]` в компактном профиле (D5) — отдельная задача. |
| Индекс, BUG-0180 | [BUG-0180](bugs/0180.index-store-journal-limit.md) ЗАКРЫТ: журнал отката ограничен `storeJournalBound(db) = db + db/64 + 1 МиБ`, `storeMaxBytes` (2 ГиБ) и fail-closed сохранены; `TestBUG0180*` PASS (0,359 с) и в чистом worktree HEAD, поведенческий FAIL до подтверждён; независимое ревью `reviewer-0180` — PASS (`dist/recheck/0180-verdict.*`); `go test ./internal/idx` PASS. |
| Индекс, BUG-0170 | [BUG-0170](bugs/0170.index-mixed-build-time.md) ЗАКРЫТ: пул Lua-состояний встроенных анализаторов (`internal/ext-idx/analyze.go`); регрессы `TestEmbeddedAnalyzerPool*`/`TestEmbeddedAnalyzerStateIsolation` PASS (`-race`); независимый замер 20 серий на 4 корпусах и повторе большой смеси — 0/20 превышений 2 с (медиана 1,377–1,576 с, худшая 1 629 мс; до правки 9/20); независимое ревью `reviewer-0170` — PASS; остаточный риск — замер на текущем хосте, не на выделенном стенде. |
| Документы, BUG-0181 | [BUG-0181](bugs/0181.markdown-table-escaped-pipe.md) ЗАКРЫТ: добавлены `Перепроверка` и §6a; `ai-docs-check` — 0 находок; `idea-check` PASS (IDEA.pdf актуален). |
| TUI, вкладка субагента и статус расширения | [BUG-0183](bugs/0183.subagent-footer-extension-status.md) ЗАКРЫТ: `uiSnap.status`/working-строки добавлялись в конец `footerLines`, и нижний док брал их вместо строк футера наблюдения — `sub:s2` уходил над разделитель, статус под футер; дополнительные строки UI теперь вставляются выше разделителя/полосы вкладок (учтены `obsLine2Offset`/`badgeShift`), а `voice` `Alt+R` уведомляет через `notify` без залипающего `setStatus`. Регрессы `TestSubagentDockKeepsLayoutWithExtensionStatus` FAIL→PASS, `Test_Read_OptInAndAppend` PASS; `go test ./internal/tui -count=1` PASS; `luatest extensions/voice` PASS. |
| Рабочий `we/minillm` (компактный профиль) | `D-314`, [ADR-0097](../../minillm/doc/ai/adr/0097-minillm-compact-profile-and-model-catalog.md), [PLAN-0128](../../minillm/doc/ai/plans/0128.plan-minillm.md) (S10), [QA-0130](qa/0130.minillm-compact-profile-and-catalog.md): причина сбоя `we/minillm` — системный промпт 9712 токенов (`AGENTS.md` 7436 + навыки 1607) при лимите 8192. Компактный профиль по умолчанию для `we/minillm` (без `AGENTS.md`/навыков/инструментов; `/minillm --full` или `--minillm-full` — полный); окно контекста 16384 (`/minillm -c|--context N`, `--minillm-context N`, поле `context_window` в `/v1/models`, `serve -context` 16384); каталог Qwen3 `qwen3-0.6b` (по умолчанию)/`qwen3-1.7b`/`qwen3-4b` (`we-minillm models`, `download -model ID`, размеры/SHA-256 сверены с Hugging Face 2026-12-31); загрузка только с согласия (y/n в первом запуске TUI и `/minillm`; `we run` не скачивает); `we-minillm download` печатает URL, размер, SHA-256 и путь назначения, при сбое — подсказку ручной загрузки (`curl`/`wget`, прокси, `sha256sum`); overflow — HTTP 400 `context_length_exceeded`. SPEC `REQ-MINILLM-001/010/014/026/032/070-082`, `AC-MINILLM-11..14`. Проверка (QA-0130): `go test` пакетов `minillm/...`, `internal/localllm`, `internal/llm`, `internal/tui`, `internal/cmd` (minillm-тесты PASS; `TestPrivGuardTUIUserShell` — сбой окружения из-за симлинка `/home/user/.we`), `make test-minillm` PASS, гейты blanklines/tags/doc-ids/docs-i18n/man/handbook/readme/index/commands/command-map/code-docrefs/arch/secdev/safe-go-scan PASS (`idea-check` — предсуществующий stale `IDEA.pdf`); живой прогон: предпросмотр 1394 байта без AGENTS/навыков/инструментов, ответ `Привет!` за 1,69 с на 0.6B. |
| Компактная справка we/minillm | `D-315`, [ADR-0097](../../minillm/doc/ai/adr/0097-minillm-compact-profile-and-model-catalog.md), [PLAN-0128](../../minillm/doc/ai/plans/0128.plan-minillm.md) (S11), [QA-0132](qa/0132.minillm-compact-self-help.md): на вопрос «как настроить доступ к облачной модели из we?» `we/minillm` (Qwen3-0.6B) отвечал выдуманными шагами — в компактном профиле нет инструментов (включая `handbook`), навыков и `AGENTS.md`. В компактный профиль добавлен статический двуязычный блок `# we quick reference (English)` / `# we: краткая справка (русский)` (`internal/core/selfhelp.go`, `Options.CompactSelfHelp`): назначение `we`, три способа настройки облачной модели (`/models`, `we models provider add`/`model add`, `we auth set`, `we models default-model`, `~/.we/models.yaml`/`~/.we/auth.yaml`, переменные окружения), типы API, файлы состояния, режим `chat`, команды TUI, `we handbook`, запрет выдумывать команды; `# Tools`/инструменты/навыки/AGENTS не добавляются; `--system-prompt` заменяет блок; полный профиль не изменён; проброс в `we run`, RPC, TUI, preview, `BaseContextTokens`. SPEC `REQ-MINILLM-083`, `AC-MINILLM-15`, `D-315`, [BUG-0182](bugs/0182.minillm-compact-self-help.md). Проверка (QA-0132): `TestSystemPromptCompactSelfHelp`, `TestRunMinillmCompactSelfHelp` — FAIL до / PASS после; `go test ./internal/core ./internal/cmd` PASS; живой прогон Qwen3-0.6B (3 RU, 1 EN) и RPC — корректные команды/файлы (`/models`, `we models provider add`/`model add`/`default-model`, `~/.we/models.yaml`, `~/.we/auth.yaml`, CLI), без выдуманных команд; предпросмотр 1360 → 5444 байта; независимое ревью: `reviewer-0182` — код/тесты/прогон PASS, документы возврат (F1–F4); `reviewer-0182b` — код/тесты/прогон/гейты PASS, документы возврат (F5–F7); замечания исправлены; `reviewer-0182c` — PASS; запись — `doc/ai/quality/AGENT-REVIEW.md`. |
| Runtime-псевдомодель `we/minillm` | `D-313`, [ADR-0096](../../minillm/doc/ai/adr/0096-minillm-runtime-pseudo-model.md), [PLAN-0128](../../minillm/doc/ai/plans/0128.plan-minillm.md): runtime-only провайдер `we` с моделью `minillm` (`we/minillm`, API `openai-completions`, `baseURL` = loopback `WE_MINILLM_URL` + `/v1`, контекст 8192, `tools: false`) только в памяти (`config.RuntimeProviders`), не в `models.yaml`/`ListModels`/`/model`/`/models`/`we models list`, имя провайдера `we` зарезервировано; доступен только при запущенном или запускаемом `we-minillm`. TUI `/minillm [on|status|off]` (Models/settings), CLI `we minillm [status]` (код 0/1/2), флаги `we run --minillm` и `we tui --minillm` (при недоступности — stderr и код 2, без записи `last-model`), алиас модели `minillm` в API `we-minillm`; `WE_LOCAL_LLM=off` отключает только автоматический fallback; zero-config fallback при источнике `we-minillm` регистрирует `we/minillm` (Ollama/llama.cpp — `local/<модель>`); `make install` включает `build-minillm` и ставит `bin/we-minillm` (`uninstall` удаляет). SPEC `REQ-MINILLM-070..078`, `AC-MINILLM-09/10`. Проверка — [QA-0129](qa/0129.minillm-runtime-pseudo-model.md) (ПРОВЕДЁН): `go test ./internal/config ./internal/localllm ./internal/tui ./internal/cmd` PASS, `make coverage-check` ok (`internal/cmd` 80,03%), `make test-minillm` PASS, `safe-go-scan` errors=0, живые прогоны `we minillm`/`we run --minillm`/`/minillm` (reuse и spawn), `make -n install` с `we-minillm` (реальный `make install` — SKIP, не root); документационные гейты PASS (`doc-ids-check` findings=0, `docs-i18n-check`, `man-check`, `handbook-check`, `glossary-check`, `commands-check`). |
| Локальная модель `minillm`, запуск | `D-312`, [ADR-0095](../../minillm/doc/ai/adr/0095-minillm-local-llm.md), [PLAN-0128](../../minillm/doc/ai/plans/0128.plan-minillm.md), [QA-0128](qa/0128.minillm-live-and-reuse.md): `we-minillm` запускается только при пустом `models.yaml`, необходимости модели для `we` (`run`/`tui`) и если он ещё не запущен; уже запущенный обнаруживается по `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`, `GET /v1/models`, `owned_by: we-minillm`) и используется повторно без второго процесса и без остановки при выходе `we`. `we-minillm serve -addr` по умолчанию `127.0.0.1:11435`; SPEC `REQ-MINILLM-040..048`, `AC-MINILLM-06`. Проверки: `make build-minillm` (8,8 МиБ), `make test-minillm`, `go test ./internal/cmd -run 'LocalLLM|ProbeMinillm|Minillm|Loopback'`, живой прогон (serve/chat `OK.`, `we run` reuse и spawn — `OK.`), `we-minillm download` в песочнице `/tmp/ml-dl-sandbox` (PASS: 396 705 472 байта, SHA-256 совпадает, повтор без загрузки, права 0700/0600; QA-0128 дополнение). |
| Системный промпт | Ширина терминала в подсказке о рендеринге (`D-306`, `REQ-PRM-002`/`AC-PRM-02`): подсказка Mermaid в main-сессии TUI дополнена фактическим числом колонок и правилом раскладки диаграмм — ≥ 100 (`diagramLRMinCols`) горизонтальные (LR) допустимы, ниже вертикальные (TD) и короткие подписи; до первой отрисовки ширина не упоминается; ширина берётся из `viewCols`, обновляется при каждой перерисовке (raw/regular). Регресс `TestRenderHintTerminalWidth` PASS; SPEC-D §5.11, SPEC-Q, SPEC-H, manual/handbook RU+EN синхронизированы. |
| Права расширений и `/say-read` | `D-308`, [ADR-0093](adr/0093-zeroconfig-extension-grants-workspace-read.md), [QA-0122](qa/0122.voice-zero-config-workspace-read.md): объявленные capabilities уникальной установки `~/.we/ext/<name>` выдаются автоматически (zero-config), блокируют явные `deny`/`ask`; `~/.we/ext-state/*.json` читается без кэша под межпроцессной блокировкой; `/say-read` (`on`/`off`/`once`) хранится per-workspace в `~/.we/ext-state/voice.json`, `once` удаляет маркер, пустой файл удаляется; остальные настройки voice глобальны. Мигрированы `~/.we/ext/voice` и `~/.we/ext-config/voice.yaml`. |
| Граница trust и capability | `D-309`, [ADR-0094](adr/0094-installed-capability-independent-of-trust.md), [QA-0123](qa/0123.installed-capability-trust-boundary.md): trust workspace гейтит только проектные `.we/`-ресурсы и `.we/ext`; capability установленного пользовательского `~/.we/ext/<name>` от trust не зависит (проверяются установка, включённость, неизменность, managed policy, `permissions` deny/ask). `TestZeroConfigInstalledCapabilityGrant` и `TestProductionTimersGrantAndCutover` подтверждают работу при `trust.Denied`. |
| Остановка сессии | [BUG-0174](bugs/0174.agent-progress-stall-todo.md) ЗАКРЫТ, [QA-0131](qa/0131.bug-0174-live-recheck.md): причина `progress_stall` — подсказки расширения `todo` повторно предлагали вызвать `todo_write` при неизменном списке; исправлены `TOOL_REMINDER_OPEN`, `CONTEXT_REMINDER` и описание инструмента (`UNCHANGED_GUIDANCE`), ядро и порог 3 (`REQ-SEC-038`) не менялись; установленная `~/.we/ext/todo` синхронизирована (`we ext install --review-token`), `Test_Todo_Reminder` FAIL до / PASS после, `luatest` 12/12, живой повтор `we run` на локальной модели — `outcome.reason=completed` без `progress_stall`; независимое ревью `reviewer-0174` (код, тесты, живой повтор — PASS), запись — `doc/ai/quality/AGENT-REVIEW.md`. |
| Локальная модель `minillm` | `D-311`, [ADR-0095](../../minillm/doc/ai/adr/0095-minillm-local-llm.md), [PLAN-0128](../../minillm/doc/ai/plans/0128.plan-minillm.md), [RS-0001](../../minillm/doc/ai/research/0001.local-minillm-feasibility.md), [QA-0127](qa/0127.minillm-local-llm.md): подпроект `minillm` — отдельный модуль `minillm/` (`github.com/azorg/we-minillm`, бинарник `we-minillm`, `make build-minillm`/`make test-minillm`), pure-Go движок `golem` v0.58.2, модель Qwen3-0.6B Q4_K_M (Apache-2.0, 396 705 472 байта, SHA-256 `ac2d9771...524a`, контекст 8192). Команды `serve`/`download`/`version`/`help`; `serve` — только loopback (`-addr 127.0.0.1:0`, не-loopback — код 2), `/v1/chat/completions` (stream и не-stream), `/v1/models`, `/v1/models/{id}`, `/healthz`, один слот генерации, тело ≤ 4 МиБ; `download` — HTTPS с проверкой размера и SHA-256 и атомарным `rename`. Интеграция в `we` (`internal/cmd/local_llm.go`, вызовы из `run.go`/`tui.go`): при пустом `models.yaml` discovery Ollama → llama.cpp → `we-minillm` по loopback, провайдер `local`, `WE_LOCAL_LLM=auto|off|ollama|llamacpp|minillm`, дочерний процесс завершается вместе с `we`; в тестах `WE_LOCAL_LLM=off`. Только Linux: `GOOS=windows` сборка `we-minillm` падает в `golem` (`syscall.Mmap`, `purego.Dlopen`), корневой `go.mod` и Windows-цели `we` не затронуты. PASS: сборка модуля `CGO_ENABLED=0` (13 459 477 байт), `go vet`, отказ не-loopback, `go test ./internal/cmd -run Test_Main_RunUsageErrors`, `doc-ids-check` findings=0; Также PASS: `go test ./...` модуля `minillm` (backend, internal/cli, internal/modelinfo, server) и `go test ./internal/cmd -run 'TestProbe|TestApplyLocalLLMFallback'`; SKIP: `download` (веса не скачивались), живой `serve`/генерация, `make build-minillm`/`test-minillm`, сверка покрытия REQ-MINILLM-060/061. |
| CLI, цепочки команд | [BUG-0178](bugs/0178.then-single-dash.md) ЗАКРЫТ: `splitThenSegments` принимал только точный `--then`, вопреки контракту пакета `flag`; теперь `-then`/`--then` эквивалентны (`-then=x` и токен после `--` — операнды); аудит остальных парсеров опций нарушений не нашёл; регрессы `TestThenChainingAcceptsSingleDash` и др. PASS (до правки FAIL); SPEC/manual/man/handbook синхронизированы. |
| Markdown, таблицы | [BUG-0181](bugs/0181.markdown-table-escaped-pipe.md) ЗАКРЫТ: `splitTableRow` (`pkg/markdown/render.go`) резал строку по `strings.Split` и не снимал экранирование `\|` в GFM-ячейках; теперь разбор по неэкранированной `\|` с литералом `|` внутри ячейки (включая кодовый интервал); регресс `TestTableEscapedPipeInCodeSpan` FAIL → PASS. |
| CLI, голос и Markdown | [BUG-0177](bugs/0177.cli-voice-and-markdown-output.md): однократный CLI `we run`/`we <промпт>` озвучивает ответ через `voice` (`frontend=cli`) и ждёт до 5 минут завершения запущенной `response_presented` задачи расширения; при TTY stdout Markdown/Mermaid рендерятся (`pkg/markdown`), в не-TTY/JSON/RPC — исходный текст; регрессы `Test_TTS_CLIFrontendAndRejectedFrontends`, `TestCLIRunWaitsForPresentationTask`, `TestRenderCLIMarkdownAppliesMermaidAndWidth` PASS. |
| Права, тесты | [BUG-0173](bugs/0173.test-permissions-user-store.md) ЗАКРЫТ: `NewSessionService` хранит project/user-правила в памяти и не пишет пользовательский `permissions.yaml`; регрессы `TestNewSessionServiceKeepsRulesInMemory`, `TestDirectoryProjectGrantDoesNotTouchUserStore` PASS (до правки FAIL). |
| TUI, клик в промпте | [BUG-0169](bugs/0169.editor-click-wrap-hang.md): устранён бесконечный поиск строки. Курсор ставится по границам визуальных строк, включая прокрученное окно. UI-110 автоматизирован: ввод до и после resize 80×24 → 60×24. |
| Аудит, qwen4/bigpc | [AUDIT-0165](audit/0165.qwen4-bigpc-sessions-audit.md): 18 сессий с `bigpc-q4/qwen4-35b-a3b` — 17 `completed`, 1 idle-timeout при занятом engine (`--max-num-seqs 1`, штатное поведение `we`); регрессия `max-tokens: 32768` исправлена на `131072` (конфигурация, код не менялся); доступ ok на `node-midipc`, на `node-apc` нет `models.yaml`, `node-epc` недоступен — остатки §7. |
| TUI, Enter и автодополнение | [BUG-0166](bugs/0166.enter-selected-completion.md) ЗАКРЫТ, `D-286`: явный выбор стрелками/`PageUp/Down` применяется по `Enter` (`/thinking ` + `high` + `Enter` → `/thinking high`); без стрелок и `Tab` `Enter` отправляет введённый текст как есть; стрелки текст не меняют; tmux `UI-004` обновлён. |
| TUI, проект переноса выбора в редактор | [PLAN-0125](plans/0125.plan-tui-completion-preview.md) ОТМЕНЕНО 2026-12-30 (Автор решил не реализовывать); `D-285` (проект), [ADR-0089](adr/0089-enter-explicit-selection.md) ПРОЕКТ сохранён как историческая запись; действует `D-286`. |
| TUI, автодополнение `@` | [BUG-0165](bugs/0165.at-completion-fuzzy-prefix.md), `D-280`/`D-281`: `Tab` достраивает имя по общему префиксу basename совпадений-продолжений с сохранением набранного каталога (`@doc/C` → `@doc/CO` при `CODING...`/`CONFIG...`); подстрочные/fuzzy-совпадения не сужают префикс, единственное совпадение-продолжение подставляет полный путь (`REQ-TUI-048`). |
| TUI, ссылки | [BUG-0164](bugs/0164.transcript-link-fallback.md): в `auto`, если поддержка OSC 8 не определена, URL виден в тексте; `Alt+L` сохраняется. |
| TUI, темы | [BUG-0163](bugs/0163.theme-tab-picker.md): Tab после `/config theme` открывает меню, Enter применяет тему, Esc отменяет без записи. Регресс UI-044 проверен в tmux. |
| Ссылки FEATURES.pdf | Ссылки на файлы ведут в ветку develop на GitHub. При наличии pdfinfo `scaffold-check` проверяет PDF на локальные адреса. |
| Документация индекса | IDEA §1.11, FEATURES §2.10 и README RU/EN описывают встроенную поддержку десяти языков и расширение набора без пересборки. Kotlin — отдельный пример (ADR-0090). |
| Индекс, [PLAN-0127](plans/0127.plan-index-linux-external.md) | Этап 1 принят, BUG-0170/0171/0180 закрыты: [QA-0124](qa/0124.linux-final-runs.md) — три холодных прогона Linux 7.0.11 на `6431ad23`, 0 `partial`, глобальные `sym/search/stats`, `export` v2, `refs` 30/30 с GNU grep, свежесть 5/5; D-307 (вариант A из RS-0068). Бюджет 2 ГиБ принят Автором (D-310): это измеренный бюджет дерева, не потолок продукта. Этап 2 закрыт ([QA-0134](qa/0134.index-applicability-stage2.md)); открыты механизм настраиваемого бюджета и этап 3 (ADR-0092, ПРОЕКТ, не начат). |
| Индекс, этап 2 (применимость) | [QA-0134](qa/0134.index-applicability-stage2.md) ПРОВЕДЁН, этап 2 PLAN-0127 закрыт: свод [QA-0108](qa/0108.index-navigation-ab.md), [QA-0109](qa/0109.index-navigation-guidance.md), [QA-0110](qa/0110.index-file-outline.md), [QA-0114](qa/0114.index-applicability-pilot.md), [RS-0063](research/0063.index-value.md). Общее преимущество индекса по умолчанию не подтверждено (QA-0108/0109; CLI `idx` в 9–11 раз медленнее `grep` на точных запросах, порог дефолтной подсказки не пройден; модельный блок QA-0114 неполный — 5/12 полных пар, нет пары с двумя полными ответами, часть ответов `idx` с `partial`, таймауты/наложение). Подтверждена ограниченная польза `idx file` для карт функций при известном пути (QA-0110: повтор +3 полные карты B, снижение wall/токенов в большинстве пар с полным результатом; первым не предписывать). Статус индекса для этапа 3 — экспериментальный (по умолчанию не рекламировать/не предписывать первым, документация указывает нишу). Полная матрица без подтверждённого сигнала не запускалась; остаток — реплика на выделенном endpoint/другой модели при подтверждённом сигнале (≥3 повторов, независимая оценка), для этапа 3 не блокирует. |
| Индекс, этап 3 PLAN-0127 — S0 | Документы и контракты этапа 3 (внешние провайдеры индекса) обновлены по `D-316` и принятому [ADR-0092](adr/0092-index-as-external-extension.md): `REQ-IDX-001..REQ-IDX-011` переписаны под провайдеров с пометкой «Устарело (D-316, PLAN-0127 этап 3)» для прежнего встроенного текста, добавлены `REQ-IDX-012..REQ-IDX-020` (декларация `provides.index`, структурированный недоверенный контракт, фасад и агрегация, матрица `complete/partial/error`, файловый брокер, права, квота, независимость от языка реализации, расширяемость только провайдерами); `REQ-SEC-052` расширен на приватную БД провайдера, брокер, недоверенный ответ и права в точке использования; `SPEC-D` §2.4d/§5, `SPEC-Q` (`AC-IDX-001..005` помечены устаревшими, добавлены `AC-IDX-006..AC-IDX-012`), `SPEC-H`, `SPEC-R`, `TRACE-MAP.tsv` и `TRACE.tsv` синхронизированы; строки IDX в `TRACE-MAP.tsv` — `PLANNED` (S1–S7). `SPEC-X` (точные имена Lua-функций провайдера, брокера и приватной БД) отложен до S1: гейт `make lua-api-check` сверяет `SPEC-X` с VM. Следующий шаг — S1 (фасад и протокол). Замечание: `make trace-check` на `develop` падает из-за отсутствующих строк `REQ-MINILLM-079`/`REQ-MINILLM-083` в `TRACE-MAP.tsv` (дефект коммита minillm, не этапа 3) |
| Индекс, [RS-0063](research/0063.index-value.md) | Предложение Автора 1 → 2 → 3: Linux → проверка пользы → вынос всех схем индексации во внешние расширения. Бюджет до 1 ГиБ допустим; [PLAN-0127](plans/0127.plan-index-linux-external.md).; уточнено D-310: для Linux принят 2 ГиБ, пределы — измеренные бюджеты дерева. |
| Индекс, [QA-0111](qa/0111.linux-kernel-index.md) | Linux 7.3.11: 3/3 отказа сборки на заголовке с 1176 макросами ([BUG-0171](bugs/0171.index-linux-analysis.md)). NVMe: пропущен каталог исходников `target` ([BUG-0172](bugs/0172.index-target-source-skip.md)). |
| Индекс, QA-0108–QA-0110 | Повторены 92 запуска: [доступность](qa/0108.index-navigation-ab.md), [подсказка](qa/0109.index-navigation-guidance.md), [карты](qa/0110.index-file-outline.md). Устойчивого общего ускорения не выявлено. Прирост полных карт при готовых диапазонах сосредоточен в двух из шести файлов. Решение о поведении продукта не менялось. |
| Индекс, скорость сборки | [BUG-0170](bugs/0170.index-mixed-build-time.md): пул Lua-машин встроенных анализаторов (только после ответа `complete`), на GOMAXPROCS=2 большая смесь 0/20 превышений 2 с (1,33–1,52 с против 1,94–2,09 с и 9/20 до правки); остальные три корпуса 0/20; нужны независимое ревью и выделенный стенд. [QA-0115](qa/0115.linux-full-index.md) — прежние 10/20. |
| Индекс, PLAN-0123 | Закрыт по решению Автора 2026-12-29 (D-282, D-283, D-284): 10 языков и Markdown в рабочем SQLite-индексе (`SourceAnalyzer`/`idxlua.Builtin`), `we idx export`, матрица 7 действий × CLI/агент/MCP, интеграционные тесты `TestMain_IdxLanguagesIntegration` по каждому языку, корпус 44/44; BUG-0158/0159/0160/0162 закрыты. |
| Латентность индекса | [BUG-0158](bugs/0158.idx-many-files.md) ЗАКРЫТ 2026-12-29: D-282 — сторожевой барьер p95 ≤500 мс (50 мс не нормативны); на интеграционном снимке `TestPerformanceGuards` p95 41,6 мс, `TestMeasurePlan` MIX=1 в пределах 500 мс; оптимизации `fix/0123-latency` и регрессы проходят. |
| Индекс, обновление и перестроение | [QA-0125](qa/0125.linux-index-update-rebuild.md): на полном Linux 7.0.11 `idx check`/`idx docs` без изменений ~21 с, правка одного файла 36 с, удаление каталога (2698 файлов) 96 с, перестроение поверх БД 1114 с, сброс поколения 1104 с; пик суммы база+журнал ≤ 2,26 ГБ. Смежный [BUG-0180](bugs/0180.index-store-journal-limit.md) (лимит 2 ГиБ считал журнал отката по остатку бюджета) исправлен: `storeSizeError`, журнал ограничен размером восстанавливаемой базы; остаются ревью и выделенный стенд. |
| Хранилище индекса | D-279, REQ-IDX-010/AC-IDX-004 — PASS (PLAN-0123): SQLite-хранилище `internal/idx/store.go`/`store_linux.go` (поколения, безопасное Linux-открытие, лимиты, восстановление), свежесть по содержимому (`TestStorageFreshnessSameSizeAndMtime`), `we idx export`; [TD-031](debt/0031.index-sqlite-spec.md) закрыт 2026-12-29. Нативная Windows — отдельный план (D-283). |
| Индекс | D-278, [BL-0007](backlog/0007.polyglot-index.md) РЕАЛИЗОВАНО 2026-12-29: REQ-IDX-008…011 и AC-IDX-002…005 — PASS по свидетельствам PLAN-0123/QA-0107; Go AST, Markdown/TXT/man и 10 языков встроенными Lua-анализаторами; BUG-0160, BUG-0162 закрыты. |
| Пользовательские анализаторы индекса | D-289, [ADR-0090](adr/0090-lua-index-language-analyzer-contract.md), PLAN-0123 §11 — **устарело** (D-316, PLAN-0127 этап 3): `internal/ext-idx` и загрузка `~/.we/ext-idx/idx-*.lua` удалены, анализаторы поставляются только провайдерами-расширениями. Пилот Kotlin перенесён в эталонный провайдер `extensions/index-kotlin/` (id `kotlin`, `.kt`/`.kts`, анализатор встроен в `main.lua` с исправлением классов без тела и функций-расширений, `main_test.lua`, интеграционные тесты `TestExtIndexLanguages/index-kotlin`, `TestExtIndexKotlinPartial`, размеченный корпус `internal/cmd/testdata/index-kotlin` и тест `TestExtIndexKotlinCorpus` — [QA-0143](qa/0143.kotlin-index-corpus.md)); прежний `ext-idx/idx-kotlin.lua` удалён, мёртвая копия в `~/.we/ext-idx/` удалена. Остаток: пофайловый размеченный корпус `AC-IDX-009` для остальных девяти форматов — на решение Автора. |
| C | [RS-0046](research/0046.voice-stt-pilot.md): C.1, локальная синтетика. На тишине и шуме 12/12 непустых результатов без VAD, 0/12 с VAD. C.2: [RS-0047](research/0047.voice-corpus.md), готов стенд с отдельными дикторами dev/test; D-276: согласованы VAD, открытый корпус и дополнительные веса. [RS-0048](research/0048.voice-public-stt.md): открытая начитка validation, tiny/base/small; test не запускался. [RS-0049](research/0049.voice-warm-stt.md): пакетный CPU-пилот, GPU не измерен. |
| B | [RS-0042](research/0042.voice-capture.md): синтетический стенд; [RS-0043](research/0043.voice-live-input.md) — две разрешённые пробы микрофона, штатная остановка, повторное открытие и отмена. Аудио не сохранено. [RS-0044](research/0044.voice-ipc.md) — сравнение каналов и индикатор в двух TUI. D-274: интерактивные каналы Linux, в двух TUI проверены индикатор и остановка, отдельно — смена сессии и авария помощника на синтетике. [RS-0045](research/0045.voice-clock.md): на синтетике проверены границы с дрейфом и перенос меток NUT. D-275: переход к C принят, живую привязку проверить при приёмке. |
| A4 | [RS-0041](research/0041.voice-final-events.md): D-273: `response_presented` и `assistant_markdown` проверены без TTS. Далее B — изолированный захват звука. |
| A3.5 | D-272: `we.task.deliver` — адресная доставка stdout из текущего сочетания в пустой редактор. Не передаёт доступ редактора фоновому потоку. Далее A4. |
| A3.4 | D-271: ограниченный поток текста и итог модели проверены с локальным SSE. Предпросмотр не предназначен для TTS. Доставка процесса — A3.5. |
| A3.2–A3.3 | D-270: `we.net.requestAsync` и `we.model.completeAsync` используют `we.task`. Локальные HTTP, LLM и два WS-клиента проверены. Доставка HTTP и модели не предусмотрена. |
| A3.1 | D-269: `we.exec.start` и `we.task` — опрос, отмена, однократная выдача в текущей области. Отдельное разрешение `session-tasks`. |
| Диктовка | [RS-0040](research/0040.hex-dictation.md): проверены исходники Hex, в PLAN-0122 добавлены проверки R3–R5 и V3a. |
| Lua, A3/A4 | [RS-0039](research/0039.lua-async-acceptance.md): синхронная проба бота и временная инструкция в TUI проверены с подменой модели. Асинхронная приёмка впереди. |
| Журнал | ADR-0088: штатный `xlog.Config` с `rotate`, отдельная Lua-политика и возможность чтения старой схемы. Диагностика инструментов только DEBUG/TRACE. Артефакты — [PLAN-0124](plans/0124.plan-xlog.md); формальная приёмка остаётся PLANNED. |
| CLI | [BUG-0161](bugs/0161.prompt-log-level.md): обход через slog закрыт регрессом на xlog. [PLAN-0124](plans/0124.plan-xlog.md) закрыт по решению Автора 2026-12-28. Целевой `-race` и `make check` на изолированном снимке прошли, ширина TUI — SKIP без DISPLAY. Закрытие плана не заменяет формальную приёмку и независимое ревью. |
| Рабочий каталог | [PLAN-0106](plans/0106.plan-tui-cd-command.md) (`/cd`, `-C`/`--workdir`) закрыт по решению Автора 2026-12-28. При возникновении проблем с PLAN-0106 или PLAN-0124 соответствующий план переоткрывается либо оформляется отдельный дефект. |
| Пикер | [BUG-0154](bugs/0154.subagent-picker.md): пикер заменяет промпт задания, Alt+W закрывает завершённую наблюдаемую вкладку (UI-058). |
| Стиль Go | §17 версии 0.5: `blanklines-check` проверяет также документированные элементы групп `const`, `var`, `type` верхнего уровня. |
| Lua API | [SPEC-X](../SPEC/SPEC-X-lua-api.md), D-267: перечень и проверка VM. [RS-0038](research/0038.voice-output-format.md) — проект: весь ответ виден до начала звука, размечена только речь. Подсветка по предложениям/словам на исследовании. |
| Голос | [PLAN-0122](plans/0122.plan-voice.md) — D-268, BL-0005; 2026-12-30: C/D закрыты ([RS-0066](research/0066.voice-c-close.md), [RS-0067](research/0067.voice-tts.md), D-292/D-293), S0–S4 реализованы ([ADR-0091](adr/0091-voice-extension-local-helper.md), D-294, `extensions/voice`, `REQ-VOICE-001..006`, `AC-VOICE-01..06`, QA-0113). Добавлены TTS-команды `we say`/`/say` и плоские `we voice-*`/`/voice-*`, `say-*`/`/say-*` с паритетом CLI/TUI, голоса Piper и выбор голоса, тандем RU/EN (`--lang mixed`), `--out` для WAV/MP3/OGG, прерывание `Ctrl+C`/`Escape` в CLI и горячие клавиши с единой таблицей в SPEC-Y §9.1 (D-296–D-303, QA-0119). Голосовой ввод: `Alt+V` после распознавания доставляет текст в окно ввода — пустой редактор сразу отправляет в чат, непустой вставляет в позицию курсора с undo и разделяющими пробелами (ожидает `Enter`), `Escape` до применения отменяет (D-304; `we.session.requestEditorText`). Живой TUI/CLI, Piper и tmux-прогон доставки проверены. Проведены живые пробы: вывод в реальный динамик (поток `sink-input`), захват USB-микрофона (уровень −46…−25 dBFS, VAD и `whisper-cli` `base` RU — связный текст); на слух и эхо человеком не проверялось. PLAN-0122 закрыт 2026-12-31 (приёмка Автором, [QA-0135](qa/0135.plan-0122-closure.md)); живой речевой test и Windows остаются PARTIAL. |
| Звуковой сигнал | [BL-0004](backlog/0004.beep-subagent-pitch.md): один тон 1320 Гц при завершении субагента; двойной сигнал 880 Гц не изменился. Прослушивание и установка не подтверждены. |
| Автодополнение | D-264, [RS-0036](research/0036.tab-completion.md): Tab до развилки, выбор стрелками с принятием по Tab. |
| TUI | [BUG-0149](bugs/0149.prompt-selection.md): в истории Alt+Down работает выделение мышью, включая прокрученную панель (UI-072). |
| Выход TUI | [BUG-0151](bugs/0151.exit-banner-clipped.md): без моделей exit-транскрипт сохраняет баннер с версией целиком (UI-108). |
| Теги JSON/YAML | D-265 / REQ-CFG-023: `kebab-case` для собственных форматов и тегов, legacy-алиасы, `we config migrate`, гейт `make tags-check`, UI-109; конфиги пользователя мигрированы. |
| gosec | G115: проверка границ задержки (`TestDecimalDelayBounds`); G302: обоснованы `0644` для общего шаблона `we init`. `make gosec-check` прошёл. |
| Приёмка Linux | [QA-0105](qa/0105.windows-linux-acceptance.md): `make windows-linux-acceptance` проверяет сборку, Wine, TUI, CLI/JSON/RPC, процессы, расширения и вставку PNG в Xvfb с отправкой локальному провайдеру и разовым маскированием пути (L7); не заменяет S6. |
| Windows S2 | Подготовка на Linux завершена: границы записи проверены в Wine; тесты ACL и junction скомпилированы, не исполнены (S6). |
| Оболочки | [ADR-0085](adr/0085-windows-shell-contract.md) на рассмотрении. Под Wine проверен `cmd.exe`, пробы PowerShell 5.1/7 подготовлены для S6. |
| Windows S3 | [BUG-0150](bugs/0150.windows-job-cancel.md): встроенный `bash` в `windows/cmd/we` управляет деревом через Job Object; проверены отмена и тайм-аут в Wine, а также отказ CLI/TUI при недоступной обязательной изоляции. |
| Windows | [ADR-0084](adr/0084-windows-native.md) принят Автором (`D-263`), [PLAN-0121](plans/0121.plan-windows-native.md) в работе: S0a, сборка `we.exe` и Wine-тест перенесены в `windows/cmd/we`, добавлены проверки графов и ротации под Wine. S1 выполнен независимо: `make windows-test-build` собирает восемь тестовых EXE и сохраняет манифест. S2: под Wine проверены настройки, журналы, сессии, кэш индекса и пути. [BUG-0148](bugs/0148.wine-prefix-cleanup.md): профиль Wine из окружения больше не удаляется. S4: подключён терминал Windows; под Wine для resize и Esc используется `scripts/we-wine.py`. Файловые адаптеры ещё не перенесены: регистрация только в `main` не покрывает отдельные процессы тестов. Разработка на Linux с кросс-сборкой; нативная приёмка отложена, `OPEN-14` открыт. |
| Архитектура | В [§3а](../ARCHITECTURE.md) описаны цикл ReAct, рост контекста, лимит вывода инструмента, кэш и компакция. Поведение агента не менялось. |
| План | D-252/0116: [PLAN-0116](plans/0116.plan-provider-auto-resume.md) ВЫПОЛНЕНО, приёмка [QA-0099](qa/0099.provider-auto-resume-acceptance.md); D-253/0117: [PLAN-0117](plans/0117.plan-lua-deferred-recovery.md) ВЫПОЛНЕНО, приёмка [QA-0101](qa/0101.lua-deferred-recovery-acceptance.md); D-261/0119: [PLAN-0119](plans/0119.plan-agents-md-init.md) ВЫПОЛНЕНО, приёмка [QA-0104](qa/0104.agents-md-init.md) (`we init`/`/init`, ADR-0083 ПРИНЯТО). |
| Ручное сжатие | [BUG-0145](bugs/0145.compact-tui-freeze.md): спиннер, Esc и сохранение черновика; `UI-105` в fullscreen/regular. [QA-0102](qa/0102.compact-tui.md). |
| Защита Bash | D-262 / REQ-SEC-059: процессный переключатель CLI/TUI, проверен без повышения прав; [QA-0103](qa/0103.priv-guard.md). |
| Футер и отмена | Счётчик правил `perm:<N>`; [BUG-0115](bugs/0115.escape-idx.md) — встроенный `idx` учитывает отмену хода при обновлении индекса. |
| Ширина графем | D-232, REQ-TUI-006: стартовая калибровка ширины по CSI 6n; BUG-0116 исправлен, профили VS16/ZWJ/модификаторов и fallback; UI-098 — 7 эмуляторов PASS |
| Контекст main | D-230: до usage оценка с `~` включает системный промпт, инструменты и историю; затем сохраняется измерение последнего вызова. Проверка UI-097. |
| Версия | 0.0.2 (из `VERSION.txt`; 0.0.1 выпущен 2026-12-25, тег `v0.0.1`) |
| Стадия | 0.0.2 в разработке (`develop`) после выпуска 0.0.1 (тег `v0.0.1`, 2026-12-25): SPEC/реализация/TUI-паритет, индекс `we idx`, паритет с pi (`D-134`/`D-135`); техдолг 0 активных (все 30 записей закрыты — `TD-030` закрыт 2026-12-24: все 50 Go-пакетов ≥80%, baseline пуст; файлы `doc/ai/debt/0001..0030.*` и генерируемый реестр `TECH-DEBT.md`, `D-190`), `TD-013`/`TD-020`/`TD-021`/`TD-024`/`TD-026` ЗАКРЫТЫ 2026-12-23 |
| Перенос текста | BUG-0084: общий перенос по словам и Unicode, адаптивные Markdown-таблицы (UI-088, d7402d5); ограничения — [BUG-0084](bugs/0084.markdown-table-width.md) |
| Буфер обмена | D-149: встроенные X11, Wayland data-control и WinAPI; границы проверки — QA-0066 |
| Роль | публичный пилот каркаса `ai-rnd` (`D-06`) |
| Push | по явному указанию Автора (`D-07`); с 2026-12-22 — после закрытия каждого пункта техдолга (`commit && push`) и синхронизация пилотов `ai-rnd` |
| Правки Автора | включать в коммиты как есть (`D-08`) |
| Ветка разработки | `develop` (MR `develop`→`main` через merge-коммит, `D-10`) |
| Языки | комм./сообщения — English; доки RU+EN; `doc/ai` — русский (`D-11`) |
| Репозиторий | `github.com/azorg/we` (публичный, MIT) |
| Команда | `we`; полное имя **We Extend** (`D-01`) |

## Текущий контекст (передача сессии 2026-12-22, перед пересборкой/перезапуском `we`)

- **2026-12-26: малые остатки закрыты**: `/init` получил tmux-проверку `UI-107` (fullscreen/regular, отмена/подтверждение/`[Context]`/повторный отказ; `make tui-tmux-check` 93 PASS), все Go-файлы имеют маркеры `// File:`/`// EOF:`, `tools/confdocs` генерирует маркеры для `docs_gen.go`; обновлены QA-0104, PLAN-0119, SKILL `we-tui-testing`, TRACE/EVIDENCE.

- **2026-12-26**: цель `make pre-release-check`: полный предполётный прогон репозитория (sbom, release-check, race, e2e, redact corpus, ext-pilot, external modules, itest, firefox-tag тесты, доп. fuzz, windows/Linux arm64 cross-build, build-redact, docs); PATH дополняется `$(CURDIR)/bin`; описано в SPEC-M/SPEC-R/AGENTS.md; компоненты проверены в чистом worktree; push не выполнялся (`D-07`).

- **2026-12-26: RS-0035 / PLAN-0120 — ошибки инструментов и устойчивость**: контекстный shell guard (кавычки/heredoc, `$(`/backtick/`<(`/`$'`, шаблоны `grep`/`rg`), progress stall по повтору класса отказа (A/B-циклы), подсказки системного промпта/redaction/ошибок, handbook topics и описания plan/todo; SPEC `REQ-SEC-032/038/047`; подробности — [RS-0035](research/0035.tool-error-recovery-analysis.md), [PLAN-0120](plans/0120.plan-tool-error-recovery.md).

- **2026-12-26: `we init` и `/init` (`D-261`, [ADR-0083](adr/0083-agents-md-init.md), [PLAN-0119](plans/0119.plan-agents-md-init.md), [QA-0104](qa/0104.agents-md-init.md))**: проектные инструкции `AGENTS.md`/`CLAUDE.md` создаются явными хостовыми действиями (CLI `--yes`/TTY-подтверждение; TUI диалог `y/n` с перечитыванием контекста и `[Context]`), без перезаписи и без ослабления `REQ-SEC-030`; `REQ-CLI-010`/`REQ-TUI-049`/`AC-CLI-05`/`AC-TUI-10`; SPEC-D/F/V/W/Q, TRACE/EVIDENCE, manual/man/handbook/golden обновлены.

- **2026-12-26: единый синтаксис длинных флагов ([BUG-0146](bugs/0146.single-dash-long-flags.md), `REQ-CLI-009`)**: `-html` в `/export`, `-lang`/`-path`/`-scope`/`-defaults`/`-yes` и другие длинные флаги CLI/TUI/расширений принимаются с одним или двумя дефисами (`-name` ≡ `--name`, `-name=value` ≡ `--name=value`; `-` — операнд, `--` — конец опций). Ручные парсеры `internal/cmd`, `internal/config`, `internal/tui` переведены на `splitOption`; регресс `internal/{cmd,config,tui}/single_dash_flags_test.go`, до/после `dist/bugs/0146/{before,after}.log`; полный `PATH=$PWD/bin:$PATH make check` PASS; обновлены SPEC-D §2.5, manual RU/EN, handbook, TRACE; push не выполнялся (`D-07`).

- **2026-12-26: перенос остатков каркаса `ai-rnd` 0.0.3 из веток `chore/0081-*` ([AUDIT-0136](audit/0136.ai-process-audit.md))**: в `develop` не попали части коммита `00912580` (гейты реестра регрессий уже действуют в переписанной форме `c947119a`/`b0862b2b`). Перенесены отсутствовавшие: `SPEC-G` §6 (стыки компонентов и оценки моделей), `SPEC-M` §6 (детали статусов реестра), раздел «Решения и ревью» в `AGENTS.md`, раздел «Решения и ИИ-ревью» в `checklists/secure-development.md`, записи в `AGENT-LOG.md`/`STATE.md`; отчёт аудита перенесён под номером 0136 (0081 занят в `doc/ai/audit/`). Ветки `chore/0081-ai-rnd`, `chore/0081-integration`, `chore/0081-pr-update`, `fix/0108-cd-display-path`, `fix/0116-terminal-width-calibration` удалены (изменения в `develop` есть полностью или перенесены). Автоматический ИИ-рецензент не подключён; push не выполнялся (`D-07`).

- **2026-12-26: ENTER и автодополнение, перезапись через `/export` ([BUG-0143](bugs/0143.tui-export-overwrite.md), [BUG-0144](bugs/0144.tui-enter-autocomplete.md))**: `Enter` при открытом автодополнении подставлял кандидата (в т.ч. первый файл `AGENT-LOG.md`) и отправлял изменённую команду; `handleExport` затирал явный путь через `O_TRUNC`. Теперь `Enter` отправляет ровно введённый текст, только явные `Tab`/`Shift+Tab` меняют строку; явный путь TUI-экспорта создаётся с `O_EXCL|O_NOFOLLOW`; введены `REQ-TUI-048`, `AC-TUI-09`, `D-260`, [ADR-0082](adr/0082-tui-autocomplete-submit.md), [AUDIT-0082](audit/0082.tui-autocomplete-enter-audit.md); регресс `internal/tui/{enter_completion,export_overwrite}_test.go` и обновлённый tmux `UI-004` (FAIL до / PASS после, `dist/bugs/0143`, `dist/bugs/0144`); обновлены SPEC/SPEC-T/SPEC-Q/TRACE, handbook/manual/skill; остатки прогона (golden/prefix completion, `UI-004`, pty `/config` 69, llm textual gate, mcp errcheck/D-022, gosec G304) закрыты без техдолга; `tui-tmux-check` 90/90 PASS, `PATH=$PWD/bin:$PATH make check` PASS.

- **2026-12-26: HTML-обмен сессиями (`REQ-SES-003`, `D-258`, `D-259`, PLAN-0118)**: HTML-экспорт содержит скрытый канонический JSON payload (`<pre id="we-session-data" hidden>`) и импортируется обратно без разбора вёрстки; флаг `--html` для `we session export`/`import` и TUI `/export`/`/import` (вместо `--format`); CLI без файла — stdout, TUI без пути — `<id>.jsonl`/`<id>.html` в рабочем каталоге; изображения в HTML не встраиваются (`REQ-LLM-013`) — fail-closed с указанием JSONL; тесты `internal/session/html_interchange_test.go`, CLI/TUI; подробности — [QA-0100](qa/0100.session-html-interchange.md), [RS-0033](research/0033.session-interchange-format.md).

- **2026-12-26: CPU redaction vault ([BUG-0142](bugs/0142.redact-token-scan-cpu.md))**: `decodeEscapesLocked` -> `tokenAtLocked` перебирал весь `tokenTo` на каждый байт текста; добавлен ленивый байтовый trie и инвалидация в `registerLocked`/`ImportVault`; регресс `pkg/redact/token_index_test.go` (FAIL 7,76 с до / PASS 0,07 с после, `dist/bugs/0142/`).

- **2026-12-26: Enter внутри slash-команды ([BUG-0141](bugs/0141.tui-slash-enter-mid-token.md))**: после вставки `/` перед `ls` Enter запускает `/ls` без подстановки подсказки; регресс Go и `UI-056` прошли.

- **2026-12-26: разделитель меню ([BUG-0139](bugs/0139.tui-menu-transcript-gap.md))**: перед списком над полем ввода добавляется пустая строка; `UI-102` проверяет файл, модель и настройки, не меняя строку ввода в fullscreen.

- **2026-12-26: Lua-подкоманды (`D-257`)**: `register().commands[].subcommands` позволяет дополнить `/todo cle` и аналогичные команды без вызова Lua на Tab. Обновлены семь пилотов с фиксированными действиями; `UI-104` прошёл.

- **2026-12-25: `/clr` (`D-256`)**: локальная очистка основного транскрипта без сброса контекста и сессии; в `regular` сохраняется история терминала. Проверка `UI-103` и полный изолированный tmux-прогон — 89 проверок.

- **2026-12-25: автодополнение домашнего каталога ([BUG-0137](bugs/0137.tui-at-home-completion.md))**: поиск `@~/` учитывает прямых потомков каталога до обхода поддеревьев; регресс в Go и tmux `UI-024` подтвердил исправление.

- **2026-12-25: TODO-виджет: перевод строки (`BUG-0138`)**: в `internal/tui/layout.go` `editorWidgetLines` двойное экранирование `\n` не разделяло строки виджета; исправлено на реальный разделитель, регресс `TestWidgetNewlineSplitsRows` (`before.log` FAIL на `f150fd93` → `after.log` PASS); подробности — [BUG-0138](bugs/0138.todo-widget-newline.md).

- **2026-12-25: TODO-напоминания (`BUG-0136`, `we-todo-reminder`)**: `todo_write` получил короткое описание, строку-напоминание в результате и `request_append("context")` (`request-append: [context]`) при открытых пунктах; тесты `extensions/todo` 12/12 PASS, `--preview-request` показывает `[TODO]`; обновлены README/руководство RU/EN и все 13 установленных расширений в `~/.we/ext`; подробности — [BUG-0136](bugs/0136.todo-close-reminder.md). `tools/luaskill` lint-исправление — `a1e0e20f`. Событие `retry_ready` из параллельного изменения d252 требует обновления инвентаря SKILL по `REQ-EXT-071` в его коммите.

- **2026-12-25: SKILL внесён в SPEC, дрейф Lua API закрыт (`REQ-EXT-071`)**: `.agents/skills/we-ext-lua/SKILL.md` объявлен нормативным авторским скилом (`SPEC.md` §4.8, `SPEC-D` §5.9), содержит инвентарь Lua API (111 символов) и событий (37 имён); общий извлекатель `internal/extapi` используется `tools/handbook` и новым гейтом `tools/luaskill` (`make lua-skill-check` в `make lua-check`/`make check`). Тесты дрейфа добавления/удаления/переименования API и событий — `internal/extapi`, `tools/luaskill`; `95-reference-api` перегенерирован; подробности — [RS-0032](research/0032.lua-extension-skill.md) §2a. Гейты `lua-check`, `trace-check`, `handbook-check`, `readme-check`, `blanklines-check`, `scaffold-check`, `glossary-check`, `code-docrefs`, `secdev-check` PASS; push не выполнялся.

- **2026-12-25: автоскрытие полосы прокрутки отложено (`D-255`, `ADR-0078`)**: по решению Автора автоскрытие пока не реализуется, ADR сохранён на будущее; реализация `1a41441e` откатана (включая `fullscreen-scrollbar-idle-seconds`), сохранено исправление передачи событий перетаскивания мыши (`?1002`) и встроенного выделения без `Shift`. Проверка `UI-101` — `deferred`; тесты `TestMouseDragSelectionWithoutShift`, `TestTranscriptScrollbarDragKeepsGesture`.

- **2026-12-25: SKILL Lua-расширений и доказательная база (`we-ext-lua`)**: добавлен [`.agents/skills/we-ext-lua/SKILL.md`](../../.agents/skills/we-ext-lua/SKILL.md) (128 строк) по BUG-0064/0070/0102/0105/0111/0134/0135 и находкам пилота (контракт `commands`/строковый возврат, `provides`, `we.storage` ↔ `storage: true`, UTF-8-границы, сессии, тесты). Пилот на `bigpc-q4/qwen4-35b-a3b`: `todo-lite` и `notify-hook` × 3 прогона × control/skill; суммарно 20 ошибок против 6, скрытые проверки 24/36 против 35/36, `skill_read` 0/6 против 6/6; подробности и ограничения — [RS-0032](research/0032.lua-extension-skill.md), артефакты — `dist/lua-skill-eval/`. Гейты `ai-docs`, `glossary`, `scripts`, `blanklines`, `scaffold`, `index-check` PASS; push не выполнялся.
- **2026-12-25: Автоскрытие полосы прокрутки (`D-251`, ADR-0078)**: fullscreen по умолчанию показывает полосу после ручной прокрутки и гасит её через 5 секунд без изменения переносов; задержка `fullscreen-scrollbar-idle-seconds` (1..60), режимы `always`/`hidden` сохранены. SPEC и справка RU/EN обновлены; сценарий `UI-101` и unit-тесты описаны в [QA-0093](qa/0093.transcript-scrollbar-auto-hide.md). ADR на утверждении Автора.
- **2026-12-25: панели над редактором (`D-254`)**: списки и виджеты не сдвигают строку ввода в fullscreen. [ADR-0081](adr/0081-editor-panels-above.md) на утверждении Автора; `UI-102` и [QA-0094](qa/0094.editor-panels-above.md).

- **2026-12-25: `app.subagent.close` на main закрывает все завершённые вкладки одним нажатием (`D-250`, `BUG-0133`)**: по указанию Автора закрываются только вкладки завершившихся субагентов (`done`/`error`/`timeout`/`aborted`, включая вложенные с терминальным потомством); `running`-вкладки и родители с `running`-вложенными остаются; закрытые записи сохраняются в закрытой истории (≤32, старые вытесняются), черновик редактора, история/транскрипт и usage main не меняются; повторный `Alt+W` без завершённых — no-op. Поведение main уже соответствовало `REQ-TUI-036`/`D-167`; уточнены `REQ-TUI-036`, `SPEC-T` §2.1.9 е/§3 и исправлен `BUG-0133`: `keyAction` (`internal/tui/editor.go`) при явно загруженной карте привязок не откатывается к `defaultKeybindings`, поэтому переназначение/отключение (`[]`) действия убирает прежнюю комбинацию умолчания. Тесты `TestSubagentMainCloseAllFinishedTabs`, `TestSubagentMainCloseAllFinishedTabsHistoryCap`, `TestSubagentMainCloseKeybindingRemapAndDisable`, `TestKeyActionRespectsRemapAndDisable` (`build/bugs/0133/repro-before.log` FAIL → `repro-after.log` PASS), tmux `UI-100` PASS (87 проверок); `QA-0092`, `DECISIONS.md` (`D-250`), `BUG-0133`, `TUI-CHECKS.tsv`, TRACE/EVIDENCE/руководства/handbook обновлены; `go test ./internal/tui ./internal/config -count=1`, `make coverage-check`, `make tui-tmux-check`, `make trace-check`, `make index-check`, `make blanklines-check`, `make scaffold-check` PASS; локальный `make check` останавливается на `lint` из-за чужого untracked `internal/tui/zz_debug_test.go` (параллельная сессия), дифф чист по `golangci-lint run --new-from-rev=HEAD`; push не выполнялся (`D-07`).

- **2026-12-25: [BUG-0132](bugs/0132.tool-summary-newline-replacement.md) ИСПРАВЛЕН — перевод строки в многострочном промпте `[tool] agent` показывался как `�`**: `toolSummary` вызывал `truncateLine(sanitize(role+": "+prompt), 100)`, а `sanitize` заменял `\n` (C0) на `U+FFFD` до того, как `truncateLine` сворачивал переводы строк в пробел. Теперь `sanitize` отображает `\n` в пробел (как `\t`; `\r` по-прежнему удаляется, прочие контролы → `�`). Регресс: кейс `line feed becomes space` в `TestSanitizeStripsWholeAnsiSequences` и `TestTranscriptToolSummaryMultilinePromptNotReplacementChar` (FAIL до / PASS после, `build/bugs/0132/repro-*.log`); `go test ./internal/tui -count=1` PASS; push не выполнялся (`D-07`).

- **2026-12-25: [BUG-0131](bugs/0131.redaction-rescan-long-history.md) ИСПРАВЛЕН — redaction не пересканирует всю историю сессии на каждом шаге**: `pkg/redact/detect.(*Compiled).Scan` сканировал 82 шаблона последовательно по всему тексту (~22.9 с на 3.7 МБ), `PolicyMask` делал два полных прохода за шаг, кэша не было. Добавлены кэш сырых совпадений в `redact.Engine` (FIFO 4096/64 МиБ, инвалидация при смене библиотеки/опций), параллельный скан шаблонов для текста ≥64 КиБ и один проход маскировки для `PolicyMask`. Регресс `Test_ScanCacheReusesAndInvalidates` (FAIL до / PASS после), `Test_ScanParallelMatchesSequential`; замеры `build/bugs/0131/perf-*.log`: 22.89 с → 2.18 с (повторный скан 151 µs); `go test ./pkg/redact/... -race -count=1`, `go test ./internal/core -count=1` PASS; push не выполнялся (`D-07`).

- **2026-12-25: выпуск 0.0.1 и переход к 0.0.2 (`D-249`)**: пред-релизные проверки `make sbom`, `make release-check` (включая `make check`) и `make test-race` PASS на `1e0753a`; на релизный коммит `1e0753ac` (`main`=`develop`) поставлен аннотированный тег `v0.0.1`. В `develop` начата разработка 0.0.2: `VERSION.txt` `0.0.2`, версионные поля и заголовки документов (IDEA/FEATURES/SECURITY/GLOSSARY/FAQ/SPEC/SPEC-*/README/ARCHITECTURE/manual RU,EN/man), нормативные формулировки повышения версии (`SPEC`, `SPEC-M`, `SPEC-R`, `SPEC-Q`); пересобраны `IDEA.pdf`/`FEATURES.pdf`, handbook, карты индекса и SBOM. Push тега и коммитов не выполнялся (`D-07`).

- **2026-12-24: пред-релизная подготовка 0.0.1 (`D-248`)**: разобраны красные CI-прогоны `develop` (run 51664746527): E2E-013 падал в `gates`/`race-e2e` из-за отсутствия `bubblewrap` (процессные расширения fail-closed без ОС-песочницы), дjob `docs` — из-за отсутствия `libglib2.0-0`/`libfontconfig1` для импорта `weasyprint`. Исправлен `.github/workflows/ci.yml` (bubblewrap+userns в обоих дjobs, библиотеки и smoke-импорт в `docs`) и `scripts/build-docs.sh` (печать `weasy.log` при FAIL); код/тесты `we` не менялись. Правки Автора (удаление иконки из README RU/EN) включены как есть (`D-08`), встроенные handbook-топики и карты индекса пересобраны. Проверки: `make check` PASS (`we 0.0.1+7fb5c34`), `make release-check` PASS, `make test-race` PASS; `SPEC-R` §6 обновлён. Push/merge `develop`→`main` — по указанию Автора (`D-07`/`D-10`).

- **2026-12-24: остаточные стандарты `ai-rnd` (`D-247`, PLAN-0115)**: внедрены `doc/SPEC/NORM-MAP.tsv` + `scripts/check-norm-map.py` (`make norm-map-check` в `make check`); `scripts/sbom.py` (`make sbom`/`sbom-check`, `dist/sbom.json`); `checklists/agent-development.md`; реестр ИИ-инструментов `SPEC-R` §7–§8 (модели/агент/индексатор/MCP, ревизии не раскрываются, в поставку не входят; ИИ в сборке/выпуске не применяется); `scripts/check-regressions.py` + `doc/ai/quality/KNOWN-REGRESSIONS.tsv`; `scripts/check-agent-review.py`; `checklists/ai-review.md` (в 0.0.1 не применяется); `make release-check` (`check`, `sbom-check`, `regressions-check`, `agent-review-check`); `.agents/skills/full-project-audit/SKILL.md`; раздел «Процессы, сборка и поставка» в чек-листе; правило фактов решения в `DECISIONS.md` §1.4; обновлены `SPEC-F`/`SPEC-J`/`SPEC-M`/`SPEC-R`/`SPEC-N`/`SECURITY.md`/`templates/AGENT-REVIEW.md`/`secdev-check.py`. Проверки: `make check`, `make release-check` PASS; push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0129](bugs/0129.slash-command-history-direct-navigation.md) ИСПРАВЛЕН — `/`-строка листает историю команд по `Up/Down` напрямую**: в TUI `Up` на первом элементе открытого меню имён команд начинает историю команд (меню закрывается), `Up/Down` на краевой визуальной строке `/`-строки листают команды сразу без перехода курсора в начало и без `Esc`, `historyNext`/`split` не смешивают ветви; `SplitHistory.NextFor(current)` в line-режиме следует виду строки; меню аргументов и `Down`/`Tab`/`Shift+Tab`/`PageUp/PageDown` сохраняют выбор; регресс `TestEditorHistorySlashCommandMenuBoundary`/`...SlashCursorAndDown`/`TestSplitHistoryNextForUsesCurrentLineKind`/`TestLineEditorSlashDownDoesNotAdvancePromptHistory` (FAIL до / PASS после, `build/bugs/0129/repro-*.log`), tmux `UI-064` PASS; `REQ-TUI-012`/`SPEC-T` §2.1.4/manual RU/EN обновлены.
- **2026-12-24: [BUG-0130](bugs/0130.streaming-usage-zero-tokens.md) ИСПРАВЛЕН — стриминговый запрос OpenAI получает usage (`↑0 ↓0` в футере)**: `MessagesStream` в `internal/llm/openai.go` теперь передаёт `stream_options: {"include_usage": true}`; vLLM (`bigpc-q4/qwen4-35b-a3b`) отдаёт usage в стриме только по запросу, поэтому `Response.Usage` был пуст (`↑0 ↓0`, стоимость 0, контекст `~`-оценка). Регресс `TestOpenAIMessagesStreamRequestsUsage` FAIL до / PASS после (`build/bugs/0130/repro-*.log`); `go test ./internal/llm ./internal/core -count=1`, `go vet`, `make blanklines-check` PASS; push не выполнялся (`D-07`).
- **2026-12-24: CI GitHub Actions (`.github/workflows/ci.yml`, `D-245`, `SPEC-R` §6)**: jobs `gates` (`make check` + закреплённые `golangci-lint` v2.14.0 / `gosec` v2.29.0 / `govulncheck` v1.9.0, `tmux`/`poppler-utils`), `race-e2e` (`test-race`, `e2e-matrix-check`, `redact-corpus-check`, firefox-тег, доп. fuzz), `extensions` (`bubblewrap`, `ext-pilot-check`, `check-external`), `windows` (`wine`/`xvfb`, `windows-check`, `build-linux-arm64`), `docs` (`pandoc`/`weasyprint`/`pyphen`, `make docs`); в CI без приватного `../ai-rnd` `ai-docs-check`/`idea-check`/`debt-check`/`readme-check`/внешние ссылки печатают SKIP, `scripts/build-docs.sh` — SKIP MD-01, `tui-width-check` без эмуляторов SKIP; обновлены README RU/EN, `AGENTS.md`, `SPEC-R`, `DECISIONS` (`D-245`); push не выполнялся (`D-07`).
- **2026-12-24: сверка стандартов `ai-rnd`, рамка zero-trust и актуализация `doc/SECURITY.md` (`D-246`, PLAN-0114, `REQ-SEC-058`, `AC-SEC-07`)**: подтверждено, что `doc/SECURITY.md` до правки точно фиксировал отсутствие явной рамки zero-trust (`ai-rnd` REGULATION §6.9/`L-30`) в `we`. Внедрено без отдельного скила: `SPEC-F` §1.1 (рамка и матрица девяти границ: вход → актив → проверка в точке использования → отказ → нарушитель → abuse-тесты), `REQ-SEC-058`, §3/§4/§6, `AC-SEC-07` в `SPEC-Q`; ссылки в `SPEC-J`/`SPEC.md`/`SPEC-N`/`GLOSSARY`; `AGENTS.md` §0/§6 (zero-trust; ИИ-код и независимое ревью), `CODING-STANDARD` §14.4c/§14.7, `checklists/secure-development.md` (Zero-trust и закрытие находки прошлого аудита), скилы `safe-go`/`security-audit` (рамка, точка использования, перепроверка low-trust, структурированное решение, abuse-тесты/TOCTOU/fuzz, DoD), `templates/AGENT-REVIEW.md`; `scripts/secdev-check.py` проверяет токены рамки/матрицы/abuse/ИИ-ревью; `doc/SECURITY.md` §4 переведён в «внедрено» с матрицей; аудит §4a. Проверки: `make secdev-check`, `make trace-check`, `make glossary-check`, `make ai-docs-check`, `make scaffold-check`, `make check` — см. `AGENT-LOG.md`. Остаточные разрывы со стандартами `ai-rnd` (не внедрены, требуют решения Автора): `NORM-MAP.tsv`/`norm-map-check`, `sbom.py`/SBOM, `checklists/agent-development.md`, реестр ИИ-инструментов (`SPEC-R` §8), AI-review-гейт/`known-regressions`, скил `full-project-audit`.

- **2026-12-24: подсказка о рендеринге Mermaid в системном промпте TUI (`D-244`, `REQ-PRM-001`, `SPEC-D` §5.11, QA-0091)**: A/B-эксперимент (3 модели, 146 ответов) показал: Markdown и LaTeX модели выводят без подсказки (100 % baseline, 6/6), поэтому в промпт не включаются; короткая подсказка только о Mermaid (`Terminal rendering: Mermaid diagrams (```mermaid fenced blocks) are rendered.`) поднимает fenced `mermaid` на diagram-задаче с 74,3 % (26/35) до 100 % (35/35), p≈0,0022, и стоит +18 `input_tokens` (~0,3 % префикса) против +33 у полной. В `# Environment` main-сессии TUI (fullscreen и regular); при `markdown.mermaid: off` подсказки нет; `Options.RenderHint`/`tui.RenderHintFrom` (+ `/preview-request`, оценка контекста футера); в CLI/RPC и у субагентов её нет, `--system-prompt` заменяет. Обновлены SPEC, TRACE/EVIDENCE, руководство RU/EN, handbook `16-system-prompt.md`; тесты `TestRenderHintPromptDefaultOnly`, `TestRenderHintRequestPrompt`; ADR — `ADR-0077` (`doc/ai/adr/0077-render-hint-system-prompt.md`); push не выполнялся (`D-07`).
- **2026-12-24: стоимость сессии в футере — только строка 2, живое обновление в работе (`D-243`, `REQ-TUI-029`)**: по указанию Автора («Выводим стоимость ТОЛЬКО на второй строке… итоговая стоимость ВСЕЙ сессии… в процессе работы… обновляющаяся в реальном времени»; «Для субагентов стоимость отображать тоже суммарную») поле стоимости полного футера перенесено с строки 1 (busy) на строку 2 в обоих режимах: одно значение (суммарная стоимость сессии), одно место (строка 2, перед `[Esc abort]` в busy); live-наблюдение роста сохранено (`displayUsage`/`estimateLiveCost`), fit-or-drop по ширине; для футера/пикера субагента стоимость остаётся суммарной по субагенту (итого, не последнего вызова). Обновлены `REQ-TUI-029` (`SPEC.md`), `SPEC-T` §2.1.6/§5.7, `AC-TUI-01`, `SPEC-H`, TRACE/TRACE-MAP/EVIDENCE, manual RU/EN, handbook RU/EN, `TUI-CHECKS` (`UI-040`), тест `TestBusyFooterShowsSessionCostOnLine2Only` (вместо `TestBusyFooterShowsCostAfterModelOnlyWhenItFits`), tmux `UI-040`; `make check`, `go test ./internal/tui` PASS.
- **2026-12-24: [BUG-0128](bugs/0128.startup-query-swallows-input.md) ИСПРАВЛЕН — `queryTerminalCapabilities` больше не поглощает пользовательский ввод**: стартовый цикл опроса возможностей вырезает только полные ответы терминала (DA1/Kitty flags, cursor-position, OSC-палитра, Kitty graphics APC) и возвращает остальные байты через `pushBackInput`, выходя по ошибке чтения; регресс `TestQueryTerminalCapabilitiesPreservesUserInput`/`...WithoutDA1`/`...ConsumesTerminalReplies` (FAIL до / PASS после, `build/bugs/0128/repro-*.log`), `SPEC-T` §2 дополнен MUST-строкой; `go test ./internal/tui -count=1` PASS; push не выполнялся (`D-07`).
- **2026-12-24: полный аудит перед релизом 0.0.1 ([AUDIT-0081](audit/0081.full-audit-before-release.md))**: на `develop@40f6dfd0` все локальные гейты PASS (`make check` `we 0.0.1+40f6dfd`, `test-race`, `e2e-matrix-check`, `ext-pilot-check` 12/12, `windows-check`, `build-linux-arm64`, `docs`, `check-external`, `build-redact`, firefox-тег, доп. fuzz); исправлены [BUG-0127](bugs/0127.flaky-long-session-append-scaling.md) (флейк `TestLongSessionAppendScaling`: окно замера 200→20000 append, 60/60 PASS), дрейф `SAFE-GO-WARNINGS.md` (407→412, 5 новых классифицированы) и перечня внешних зависимостей в `AGENTS.md`/SPEC (`coder/websocket`, `clipperhouse/displaywidth`/`uax14`); остаток — релизная поставка/тег/merge/push (`D-07`/`D-10`), внешний аудит `D-170`, нет CI/живого коридора; push не выполнялся.
- **2026-12-24: [BUG-0125](bugs/0125.image-geometry-reply-race.md) ИСПРАВЛЕН — гонка ответа `CSI 16 t` и первого кадра**: стартовый `queryTerminalCapabilities` ждёт `CSI 6;h;wt` до 80 мс до первого кадра (с возвратом посторонних байтов в `rawReader`), поэтому изображение больше не раскладывается по запасной клетке 9x18; регресс `TestQueryTerminalCapabilitiesWaitsForCellGeometry` FAIL до / PASS после, `go test ./internal/tui -count=1`, `-race` на image-тестах, PTY-проверка PASS; `SPEC-T` §5.12 уточнён.
- **2026-12-24: точная подсказка системного промпта о форматах изображений терминала (`D-242`, `SPEC-T` §5.12б)**: подсказка в `# Environment` для main-сессии TUI называет протокол и точные локальные форматы (Kitty graphics — только PNG, iTerm2 — PNG/JPEG/GIF), синтаксис `![alt](path)` отдельной строкой и что остальные форматы не отображаются; в fullscreen — загрузка веб-изображения по клику/`Alt+I`, в `regular` — только локальный синтаксис; при недоступном протоколе, в CLI/RPC и у субагентов подсказки нет (промпт не дополняется); `imageGraphicsRows` для iTerm2 допускает только PNG/JPEG/GIF. Состав системного промпта и условная подсказка описаны в руководстве RU/EN (раздел «Системный промпт»/`System prompt`) и теме handbook `16-system-prompt.md`; тесты `TestInlineImageRequestHint`, `TestTranscriptInlineImageFallback`, `TestInlineImagePromptDefaultOnly`; push не выполнялся (`D-07`).
- **2026-12-24: видимые ссылки/фото, подсказка модели и `pkg/remoteimage` (`D-240`, ADR-0076, `REQ-TUI-047`, `AC-TUI-08`)**: в системный промпт main-сессии TUI при доступной графике передаётся короткая подсказка о `![alt](path)` и (во fullscreen) о загрузке web-картинки; видимые отдельные HTTP(S)-метки в fullscreen показывают действие «Загрузить фото (Alt+I)», клик/`Alt+I` загружают только видимую метку, при нескольких — меню выбора; обычные HTTP(S)-ссылки копируются кликом или `Alt+L` (меню при нескольких, plain — через внутренние OSC 8-маркеры с последующей очисткой); сетевой слой — `pkg/remoteimage` (`Fetch`/`Image`, публичные HTTP(S), DNS/Dial-проверка, запрет приватных сетей/редиректов/downgrade, без cookies/Referer/прокси, лимиты; PNG/JPEG/GIF → PNG). Обновлены SPEC-T §5.12б/§5.12в, SPEC-D, SPEC-H/Q, TRACE/EVIDENCE, ADR/plan, manual RU/EN, handbook, TUI-CHECKS (`UI-099`); тесты `pkg/remoteimage`, `internal/tui`, `internal/core`; push не выполнялся (`D-07`).
- **2026-12-24: [BUG-0124](bugs/0124.remote-image-load-timeout.md) ИСПРАВЛЕН — внешнее изображение не загружается (таймаут 12 с)**: `pkg/remoteimage.Fetch` переведён на фазы 120 с общий / 15 с idle чтения / 8 с заголовки вместо общего `http.Client.Timeout=12s`; таймаут больше не маппится в `unsupported image or dimensions` (`ErrTimeout`, `ErrTooLarge`, `ErrInvalidImage`); TUI показывает причину в строке повтора (`image.timeout`/`image.unsupported`/`image.invalid`); репро `https://cataas.com/cat` — 372 мс, 360x341 PNG (`build/bugs/0124/repro-after.log`); тесты `TestFetchSlowImageWithinIdleAndTotal`, `TestFetchTimeoutIsDistinctError`, `TestDecodePreviewErrorCategories`, `TestRemoteImageFailureShowsReason`, `TestRemoteImageErrorKey` PASS; SPEC-T §5.12б, manual RU/EN, handbook обновлены.
- **2026-12-24: размеры inline-изображений — натуральный размер малых и уменьшение крупных (`D-241`, `REQ-TUI-011`, `SPEC-T` §5.12/§5.12б)**: `calculateImageCellSize` ограничивает масштаб единицей — небольшое изображение (смайлик/эмоция) не растягивается сверх натурального размера (1 px источника = 1 px экрана, ячейки по геометрии), крупное уменьшается с сохранением пропорций до доступной ширины (`imageWidthCells=0` — ширина транскрипта; иначе `min(imageWidthCells, ширина)`, кламп 200) и предела высоты; правило применяется к вложениям, локальным markdown-изображениям и загруженным фото (`FullWidth` — верхняя граница); тесты `TestInlineImageNaturalSizeAndDownscale`, `TestInlineImageDefaultsToFullWidth` (c=45), `TestRemoteImagePreviewFitsWidth` (c=54/42, малое 2x1), `TestCalculateImageCellSizeCases` PASS; SPEC-T §5.12б/§5.12, REQ-TUI-011, manual RU/EN, config-описания, handbook, TRACE актуализированы.
- **2026-12-24: inline-изображения — ширина по умолчанию и полоса прокрутки (`D-239`, [BUG-0122](bugs/0122.tui-image-scrollbar-gap.md))**: `terminal.imageWidthCells` по умолчанию `0` — по всей доступной ширине транскрипта; при видимой полосе прокрутки её ячейка независимо перерисовывается на всех строках, покрытых изображением (включая якорь Kitty), регресс-тесты `internal/tui/terminal_image_test.go` PASS; SPEC-T §5.12, manual RU/EN, handbook/config README актуализированы.
- **2026-12-24: закрытие остатков AUDIT-0080 (QA-0088)**: Go обновлён до 1.27.5 (`go env -w GOTOOLCHAIN=go1.27.5`, `go.mod` `toolchain go1.27.5`), `govulncheck` — `No vulnerabilities found`; `gosec` 206→0 (исправления G112/G115/G602/G705, временный файл pack, `xargs -d`, 196 аннотаций `#nosec` с правилом и обоснованием), в `make check` включены `readme-check`, `lint`, `gosec-check`, `govulncheck-check`; 407 предупреждений `safe-go-scan` (errors=0) классифицированы в `SAFE-GO-WARNINGS.md`, `D-001w`/`D-020w` исправлены; опечатки `ChangeLog` исправлены, `tui.test`/`bench-main.log` удалены. `make check`, `test-race`, `e2e-matrix-check`, `ext-pilot-check` 12/12, `windows-check`, `docs`, `build-linux-arm64`, `lint`, `readme-check`, `gosec-check`, `govulncheck-check`, `redact-corpus-check` — PASS; тег `v0.0.1`, архивы, merge `develop`→`main` и push не выполнялись (`D-07`/`D-10`), ветка готова к MR по решению Автора.
- **2026-12-24: `doc/SECURITY.md` (`D-235`, `REQ-DOC-038`, `AC-DOC-09`)**: создан информативный обзор безопасности и safety (внедрённые функции и методологии, zero-trust — частично, план закрепления рамки `ai-rnd` REGULATION §6.9/L-30, линтеры/сканеры/гейты, скилы/чек-листы, планы и остаточные риски); включён в SPEC (`SPEC-N`/`SPEC-M`/`SPEC-Q`), `TRACE`/`EVIDENCE`, `scripts/check-scaffold.sh` (обязательный файл и версия), `make glossary-check`; обновлены `D-235`, `doc/ai/index/*`.
- **2026-12-24: аудит готовности и зрелости (`doc/ai/audit/0080.readiness-maturity-audit.md`)**: на `4e20bfe4` `make check`, `test-race`, `e2e-matrix-check`, `ext-pilot-check` 12/12, `windows-check`, `docs`, `redact-corpus-check`, `check-external` — PASS; обнаружены и исправлены падения `make lint` (5 замечаний `D-234`: `errcheck`/`staticcheck`/`unused`), `make readme-check` (устаревшие README `internal/tui` и `pkg/markdown`; doc-комментарий `IsImageLine` давал битую ссылку `![alt](src)` в README), расхождение `FEATURES.md` §2.14/`IDEA.md` `I-23` с SPEC по sixel (sixel-кодер не реализуется — текстовый fallback), устаревший `PLAN.md`, пропуск `REQ-TUI-045` в `EVIDENCE.tsv`; обновлены `SPEC-H`, PDF, handbook, README. Остаток: системный Go 1.27.4 уязвим по 4 stdlib (на `GOTOOLCHAIN=go1.27.5` `govulncheck` PASS), 206 находок `gosec`/403 предупреждения `safe-go-scan` не классифицированы, релизная поставка и тег — зона Автора (`D-07`/`D-10`). Внешний аудит — `D-170`.
- **2026-12-24: изображения в транскрипте (D-234, PLAN-0113, `I-23`)**: активная проба Kitty graphics в стартовом опросе (`ESC _G … a=q` → `OK`); markdown-изображения `![alt](src)` (локальные файлы, `file://`, `data:`-URI; без сети); fallback `[image: <alt>]`/`[image <mime>]` без графики и без OSC; `cterm` отвечает на `CSI 16 t` (`CSI 6;h;wt`). Обновлены `IDEA.md`, `FEATURES.md` §2.14, `SPEC-T` §5.12а, `REQ-TUI-011/017`, cterm `REQ-IMG-003`, manual RU/EN, handbook; тесты `pkg/markdown/image_test.go`, `internal/tui/markdown_image_test.go`, `../cterm/pkg/vt/parser_test.go`.
- **2026-12-24: диалог redaction approval показывает пары «значение → подстановка» (D-233, ADR-0074, PLAN-0112, QA-0087)**: TUI/CLI/RPC-меню `ask` локально показывает `KIND: "value" -> "replacement"` (до 4 уникальных пар на тип, без `***`), подстановка материализуется в vault перед показом и совпадает с фактической при `m`; `a` явно помечено как «raw values without replacement». `RedactionCandidateSummary.Previews` заменён на `Replacements`; RPC `redaction_ask` несёт `replacements`; строка решения в транскрипте использует только типы/количество. Пары диалога не пишутся в транскрипт/сессию/аудит/логи. Обновлены `REQ-SEC-050/051`, `AC-SEC-05/06`, `SPEC-C` §4.0a, `SPEC-D` §2.4b, `SPEC-T` §5.3a, руководство RU/EN, встроенный справочник, TRACE/EVIDENCE, unit-тесты `pkg/redact`/`internal/core`/`internal/cmd`/`internal/tui` и tmux `UI-059`; `make check` PASS.

- **2026-12-24: [BUG-0121](bugs/0121.redaction-as-is-prefix-not-configurable.md) ИСПРАВЛЕН — настраиваемый префикс обратного маркера `#as-is[`**: добавлен ключ `redaction.markers.as-is-prefix` (по умолчанию `#as-is[`) симметрично `redaction.markers.prefix` (`#hide[`): поле `RedactionMarkersConfig.AsIsPrefix`, `EffectiveRedactionMarkers` (5 значений), валидация непустоты/различимости/непересечения с `prefix`/`close`/`escape`, схема/дерево/строгий режим/CLI/TUI (`we config` и `/config`, `unset`, статус, предупреждение о Rust-атрибутах), `pkg/redact.Markers.AsIsPrefix` и `resolveMarkers`, вызовы в `internal/cmd`, `internal/tui`, `redact/config`; обновлены `REQ-SEC-046/057`, `AC-SEC-03`, `SPEC-B/C/D/W`, manual RU/EN, FAQ, FEATURES (+PDF), handbook, `TUI-CHECKS`/`CONFIG-INVARIANT-AUDIT` (LeafCount 274, 281 строка), `QA-0090`, `D-238`; регресс-тесты `Test_AsIsMarkerCustomPrefix`, `TestRedactionPreviewCustomAsIsPrefix` и round-trip/покрытие PASS; `make check` и `make tui-tmux-check` (86 проверок) PASS; push не выполнялся (`D-07`).
- **2026-12-24: сверка после 2ab1658.** BUG-0109–0112 и BUG-0114 отмечены исправленными по проверкам; [BUG-0113](bugs/0113.unstable-linux-test-matrix.md) открыт: таймаут Lua не объяснён. Сверка старых карточек не завершена (перечень в AGENT-LOG.md).

- **2026-12-24: повторная проверка готовности ограничена Linux** по указанию Автора. На пользовательском Go 1.27.5 `govulncheck` не нашёл проблем; системный симлинк требует прав администратора. Исправления и остающиеся находки AUDIT-0079 зафиксированы в [QA 0082](qa/0082.linux-readiness-follow-up.md); это не подтверждение релизной готовности.

- **2026-12-24: [BUG-0109](bugs/0109.handbook-search-and-footer.md)** — `/handbook` подсвечивает найденный текст инверсией; статус и яркие подсказки клавиш на разных строках. Проверено Go-регрессом и tmux 80×24 (`UI-096`); общий `make check` блокирует `safe-go-scan` вне правки.

- **2026-12-24: [BUG-0108](bugs/0108.tui-cd-display-path.md) — логический путь в футере**: запуск через оболочку или `-C`/`--workdir` и `/cd` через симлинк показывают один путь; `..` и `TAB` учитывают логический путь, инструменты/доверие/сохранение используют канонический. Регресс unit и `UI-093` проверены.

- **2026-12-24: встроенный справочник `we handbook` РЕАЛИЗОВАН (`D-228`, ADR-0072, PLAN-0111, QA-0081)**: `internal/handbook` (слой 1 тем RU/EN + сгенерированный референс + тема «Термины» из `doc/GLOSSARY.md` с колонкой «понимаемые разговорные формы» + слой 2 полных пользовательских руководств как есть; поиск с алиасами глоссария, `Section`, `Full`, `Export` md/txt, man); `tools/handbook` (генератор + гейт `make handbook-check` в `make check`); CLI `we handbook` (`list`/тема/`search`/слои 2/`full`/`all`/`export`, `--lang`, `--format`, `--json`, `--limit`); TUI `/handbook` — модальный read-only пейджер в области транскрипта с поиском/навигацией в стиле `less`; LLM-доступ только по запросу — read-only инструмент `handbook` (`list|search|read`, лимит 12 КиБ, без `full`/`export`) + тонкий скил `.agents/skills/we-handbook/SKILL.md`; тексты без жаргонизмов, запросы с жаргонизмами понимаются через алиасы. Обновлены SPEC (`REQ-CLI-008`, `REQ-DOC-035..037`, `REQ-TUI-046`, `REQ-TOOL-005`, `AC-DOC-08`, `AC-TUI-07`, `AC-TOOL-002`, `SPEC-D/V/W/N/M/Q`, `TRACE`/`EVIDENCE` PASS), IDEA/ROADMAP/FEATURES (+PDF), руководство RU/EN, man RU/EN, golden `/help`, `TUI-CHECKS.tsv` (`UI-096`), `STATE`/`AGENT-LOG`, `doc/ai/index/*`; push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0107](bugs/0107.footer-busy-usage-label-colors.md) ИСПРАВЛЕН — метки `↑ ↓ tx: rx:` в busy-футере (`REQ-TUI-004`, SPEC-T §2.1.6)**: busy-ветки `fullFooterLines`/`compactFooterLines` выводили всю группу одним сегментом `theme.Text`; вынесены общие `tokenUsageSegments`/`byteUsageSegments` (метки `muted`, значения `text`), применены в idle/busy полного и busy компактного футера; регресс `TestBusyFooterUsageLabelsUseMutedColor` FAIL до / PASS после (`build/bugs/0107/`), `go test ./internal/tui -count=1` PASS; plain/golden не изменились; push не выполнялся (`D-07`).

- **2026-12-24: встроенный двуязычный справочник `we handbook` — решение, ADR-0072, SPEC-дельта, IDEA/ROADMAP/FEATURES, PLAN-0111 (`D-224`..`D-227`)**: выбран вариант C — встраивание в единый исполняемый файл слоя 1 (компактные темы RU/EN + сгенерированный из реестров референс/API с однострочными сигнатурами и короткими примерами + генерируемая тема «Термины» с колонкой «понимаемые разговорные формы» из `doc/GLOSSARY.md`) и слоя 2 (полные пользовательские руководства как есть: manual, extensions, extension-user-guide, FAQ, FEATURES, README, ROADMAP, man RU/EN); внутренние нормативы (`doc/SPEC`, `doc/ai`, `doc/GLOSSARY.md`, AGENTS, CODING-STANDARD, checklists/templates) не встраиваются. CLI `we handbook` (список/тема/`search`/слои 2/`full`/`all`/`export` md/txt, `--lang ru|en`, `--json`); TUI `/handbook` — модальный read-only пейджер в области транскрипта с поиском/навигацией в стиле `less` (`/`, `Enter`, `n`/`N`, `?`, `j`/`k`, `Space`/`b`, `g`/`G`, `q`/`Esc`, подсветка); доступ LLM только по запросу (read-only инструмент `handbook` `list|search|read` + тонкий скил `we-handbook`, без инъекции в системный промпт, отключение `--no-skills`/`--tools`/`--exclude-tools`). Тексты handbook без жаргонизмов (скан глоссария), запросы пользователя с жаргонизмами понимаются через алиасы из глоссария. Замер: `bin/we` 21 897 376 байт; пользовательский набор 790 381 байт (gzip 241 229), пробный embed +684 КБ; ожидаемо +1,2–1,8 МБ (~5–8%). Внесено: ADR-0072 (`doc/ai/adr/0072-embedded-handbook.md`), `D-224`–`D-227`, `ROADMAP.md`, `FEATURES.md`/`FEATURES.pdf` (§2.13), `IDEA.md`/`IDEA.pdf`, `REQ-CLI-008`, `REQ-TUI-046`, `REQ-TOOL-005`, `REQ-DOC-035..037`, `AC-DOC-08`, `AC-TUI-07`, `AC-TOOL-002`, `SPEC-D` §2.3/§2.4b, `SPEC-V`, `SPEC-N`, `SPEC-M`, `SPEC-Q`, `TRACE-MAP`/`TRACE` (PLANNED=9), `EVIDENCE.tsv`, PLAN-0111 (`doc/ai/plans/0111.plan-embedded-handbook.md`). Реализация этапов S2–S9 впереди; push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0123](bugs/0123.transcript-carriage-return-replacement.md) ИСПРАВЛЕН — `\r` в транскрипте отображался как `�`**: `internal/tui.sanitize` заменял C0 `<0x20` (кроме `\t`) на `U+FFFD`, поэтому хвостовой `\r` CRLF-строк tool-вывода (разбиение по `\n`) давал `�` в конце каждой строки; теперь `\r` пропускается (не отображается), прочие контролы по-прежнему `�`; регресс `TestSanitizeStripsWholeAnsiSequences` (кейс CR) и `TestTranscriptCarriageReturnNotDisplayed` FAIL до / PASS после (`build/bugs/0123/`); `go test ./internal/tui ./pkg/markdown ./pkg/diff ./pkg/textwidth -count=1` PASS; push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0104](bugs/0104.ansi-escape-not-stripped-in-transcript.md) ИСПРАВЛЕН — полные ANSI escape-последовательности в санитайзерах**: `pkg/textwidth.StripANSI` вырезает CSI, OSC (вкл. OSC 8), DCS/SOS/PM/APC, короткие ESC и C1-формы целиком (с параметрами/терминаторами, включая незавершённые); подключён в `internal/tui.sanitize`, `pkg/markdown.sanitize`, `pkg/diff.sanitize`; уточнены `REQ-TUI-017`, `REQ-SEC-036`, `SPEC-T` §5.10; регресс-тесты `TestStripANSI`, `TestSanitizeStripsWholeAnsiSequences`, `TestRenderStripsWholeAnsiSequences`; `go test ./pkg/textwidth ./pkg/diff ./pkg/markdown ./internal/tui -count=1`, `make blanklines-check`, `make code-docrefs` PASS; код в `a1a28e7`, push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0106](bugs/0106.c1-control-chars-not-sanitized.md) ИСПРАВЛЕН — C1-управляющие символы не санитизировались**: `internal/tui/tui.go`, `pkg/markdown/render.go`, `pkg/diff/diff.go` теперь обрабатывают `0x7f–0x9f` (TUI → `�`, Markdown/diff → удаление); регресс-тесты `TestSanitizeStripsWholeAnsiSequences`/`TestRenderStripsC1Controls` FAIL до, PASS после (`build/bugs/0106/`); `go test ./internal/tui ./pkg/markdown ./pkg/diff ./pkg/textwidth -count=1` PASS; push не выполнялся (`D-07`).

- **2026-12-24: индикатор redaction в футере — `<policy>/<source>` (`D-223`, пересмотр `D-222`)**: формат `A/B` — например `mask/project`, `send/user`, `mask/session` (`A` — `send|mask`, `B` — `user|project|session` из `effective-source`); политика `ask` (дефолт) не показывается; `warning`, fit-or-drop и резерв контекста сохранены; обновлены `SPEC-F`/`SPEC-Q`/`SPEC-T`, `manual.{ru,en}.md`, `TRACE`/`EVIDENCE`/`TUI-CHECKS`, unit-тест и tmux `UI-059`/`UI-061`/`UI-095`; push не выполнялся (`D-07`).

- **2026-12-24: индикатор redaction в футере — без префикса `<policy>(<source>)` (`D-222`, пересмотр `D-221`)**: `!` убран (читался как ошибка/отрицание), теперь `mask(project)`/`send(user)`; источник `session|project|user` без `global`, `warning`, fit-or-drop и резерв контекста сохранены; обновлены `SPEC-F`/`SPEC-Q`/`SPEC-T`, `manual.{ru,en}.md`, `TRACE`/`EVIDENCE`/`TUI-CHECKS`, unit-тест и tmux `UI-059`/`UI-061`/`UI-095`; push не выполнялся (`D-07`).

- **2026-12-24: индикатор redaction в футере сокращён до `!<policy>(<source>)` (`D-221`)**: вместо `redaction:<policy>(<source>)` выводится `!mask(project)`/`!send(user)` (якорь `!`, экономия 9 колонок; источник `session|project|user` без `global`, fit-or-drop и резерв контекста сохранены); обновлены `SPEC-F`/`SPEC-Q`/`SPEC-T`, `manual.{ru,en}.md`, `TRACE`/`EVIDENCE`/`TUI-CHECKS`, unit-тест `TestRedactionFooterMarkerMatchesEffectiveSource` (узкий футер — 32 колонки) и tmux `UI-059`/`UI-061`/`UI-095`; статус и `[redaction]` не меняются; push не выполнялся (`D-07`).

- **2026-12-24: [BUG-0103](bugs/0103.release-pdf-build-md01.md) ИСПРАВЛЕН**: добавлены пустые строки перед списками в руководствах по эксплуатации RU/EN. `make docs` и контрольные суммы всех 12 файлов — PASS (`fb70333` с правкой, `build/bugs/0103/`); оба PDF руководства по расширениям выпускаются, пункт `ROADMAP.md` закрыт.

- **2026-12-24: BUG-0001 подпроекта `redact` ИСПРАВЛЕН (`D-220`) — длинные опции с одним дефисом**: `redact -render`, `-style`, `-dictionary`, `-strict` и остальные длинные опции принимаются наравне с `--render`/`--style` и т. д. (как в пакете `flag` Go); `isLongOption` + нормализация в `parseArgs`, короткие опции и слитные значения (`-d FILE`, `-Cproject`, `-w=24`) без изменений; обновлены `REQ-REDACT-013`, man RU/EN; регресс-тесты `TestParseArgsAcceptsSingleDashLongOptions`, `TestSingleDashLongRenderOption`; отчёт `redact/doc/ai/bugs/0001.single-dash-long-options.md`; `go test ./redact/... ./pkg/redact/... ./cmd/redact`, `go test -race ./redact/...`, `make blanklines-check`, `scripts/check-man.sh`, `make index-check` PASS; push не выполнялся (`D-07`).

- **2026-12-24: BUG-0099 ИСПРАВЛЕН (`D-219`) — индикатор redaction в футере**: единый резолвер `effectiveRedactionPolicy()` для `/redaction status`, `/redaction policy`, меню области и маркера; маркер `redaction:<policy>(<source>)` с источником `session|project|user` (без `global`), совпадает с `effective-source`; показывается в полном футере (строка 1) и в компактном футере перед контекстом (fit-or-drop, маркер и контекст резервируются, не вытесняются `think:`/`sess:`/стоимостью); тест `TestRedactionFooterMarkerMatchesEffectiveSource`, tmux `UI-095`; обновлены `REQ-SEC-051`/`AC-SEC-06`/`SPEC-T`, `manual.{ru,en}.md`, `TRACE`/`EVIDENCE`/`TUI-CHECKS`; `make check` PASS, push не выполнялся (`D-07`).

- **2026-12-24: жёсткое требование покрытия ≥80% (`REQ-TEST-011`, PLAN-0110, `D-218`)**: `SPEC-G` §2/§5 — покрытие операторов ≥80% на Go-пакет (`go test -covermode=count -coverprofile=…`) + строгий обход ветвей и контроль всех возвращаемых значений/ошибок/эффектов (`a=2, b=3` → утверждение `result == 6`; assertion-free вызов не PASS); гейт `make coverage-check` (`tools/coveragegate`: порог 80, ratchet `doc/ai/quality/COVERAGE-BASELINE.tsv`, stale-строка при ≥80 блокирует, новые пакеты без baseline/техдолга блокируются) в `make check`; на старте 29 пакетов ниже 80% записаны в `TD-030`, затем агенты `td030-*` подняли покрытие всех 50 пакетов ≥80% (минимум `internal/cmd` 80.06%, `internal/tui` 80.07%; `tools/coveragegate` 97.7%), baseline пуст, `TD-030` ЗАКРЫТ с доказательством; `SPEC-H`/`SPEC-R`, `TRACE`/`EVIDENCE`, `QA-0078`.

- **2026-12-23: утилита `redact` реализована (PLAN-0109, ADR-0071, `D-217`)**: основной код в `redact/cli` и `redact/config`, `cmd/redact` — только `main`; документы перенесены в `redact/doc/ai/{research,adr,plans,bugs}`; YAML-словарь основной/JSON запасной (0600, atomic, без шифрования), zero-config и общий с `we` маппинг `redaction`, `--render` только по опции, xlog-журнал (`LOG_*`/`-log-*`, stderr, INFO, tint без ANSI-цветов, только ошибки), 82 шаблона/42 вида (VIN, SERIAL/IMEI/MEID, PKI, SSH, `login@host`, страны RU/CN/US/JP, контрольные суммы), parity/round-trip/negative/fuzz/корпусные тесты (10 документов, 65 значений), `make install` устанавливает `redact` в общий `$(BINDIR)`, Windows-сборка. Проверки: `go test ./redact/... ./pkg/redact/...`, `make redact-corpus-check`, `scripts/check-man.sh`, `make build-redact`, Windows-сборка `redact.exe`; полный `make check` — после завершения параллельных правок дерева.

- **2026-12-23: подпроект `redact` оформлен (PLAN-0109, ADR-0071, `D-217` (оформление; реализовано))**: `redact/IDEA.md`, `redact/doc/SPEC/SPEC.md` (`INV-REDACT-001/002`, `REQ-REDACT-001..092`, `AC-REDACT-01..08`), исследование `redact/doc/ai/research/0001.redact-cli-and-template-coverage.md` (аналоги, полнота шаблонов RU/CN/US/EU/JP, VIN/SERIAL/PKI/SSH/`login@host`, корпус документов), man RU/EN `doc/man/redact.{1,ru.1}`, встроенная справка в SPEC/плане. Ключевые решения: YAML-словарь основной (JSON запасной), без шифрования; рендер только по `--render`; `surrogate` по умолчанию; zero-config `we-embedded`; консервативность (100 % — inline-маркер); полноценные тесты и широкий синтетический корпус. Далее реализовано по этапам S0–S6 PLAN-0109 (см. выше).

- **2026-12-23: BUG-0102 ИСПРАВЛЕН (`D-216`) — удалён `extensions/usage-status`**: виджет `usage-status` (`we.ui.setWidget("above", "Usage: …\nCost: …")` по умолчанию) дублировал Usage/Cost встроенного футера над строкой редактирования; удалён из репозитория и `~/.we/ext` (`we ext uninstall usage-status --yes`), встроенный TUI/футер без изменений (паритет pi, `D-16`/`D-42`/`D-44`); регресс-тест `TestBundledExtensionsNoUsageCostWidget`; BUG-0100 закрыт как ОТКЛОНЁН (неверная трактовка исходного сообщения); `QA-0077`.

- **2026-12-23: компактный футер и итоги сессии (`D-215`, `RS-0030`)**: подписи `dir:`/`git:`/`model:`/`ctx:`/`cost:`/`mode:` убраны; путь с веткой в скобках только в git (вне git скобок нет); `RXtok`/`TXtok` заменены на `↑`/`↓` (входные/выходные токены, суммарно за сессию, включая usage субагентов; не за один шаг); `TX:`/`RX:` — суммарные байты; один пробел между полями и на линиях `expand`/`hide`; `redaction`-маркер сохранён; единый порядок метрик `tok/s → ↑<in> → ↓<out> → TX: → RX: → стоимость`; обновлены `SPEC-T`, `SPEC.md` `REQ-TUI-013/029/031/032`, `REQ-LLM-012`, `SPEC-Q`/`SPEC-H`, `manual.{ru,en}.md` (раздел «Параметры футера»/«Footer parameters»), golden/unit/tmux/pty-тесты; заведён открытый `BUG-0100` (Usage/Cost над строкой редактирования — решение Автора; 2026-12-23 закрыт как ОТКЛОНЁН — неверная трактовка, фактический дефект — `BUG-0102`, расширение `usage-status` удалено, `D-216`); `make check` PASS, push не выполнялся (`D-07`).
- **2026-12-23: BUG-0101 ЗАКРЫТ — паритет TUI/CLI `/ext` (`REQ-TUI-045`, `AC-TUI-06`)**: в TUI `/ext` получил `list`/`ls`, `enable <name>`, `disable <name>`, `uninstall <name> --yes` (без `--yes` — подтверждение без удаления), `config` и authoring-подкоманды `new|lint|test|invoke|pack|export|install|import|keygen` через общий applet `runAppletOperation("ext", ...)` (`extApp{}.Run`), общие сообщения/state `we ext` и `(applies on next TUI start)`; `TAB`/help/usage в `command_registry.go`, `ExtensionNames`; нормы `SPEC.md`/`SPEC-D`/`SPEC-T`/`SPEC-V`/`SPEC-W`/`SPEC-Q`/`SPEC-H`, `TRACE` 322 строки, manual/extensions RU+EN, man RU/EN, tmux `UI-094`; тесты `TestTUIExtensionManagementParity`, `TestTUIExtensionCommandErrors`, `TestExtensionManagementCompletion`, `TestExtensionManagementCommandRouting`; коммит `b4f12b8` на `develop`, push не выполнялся (`D-07`); остаток — live-перезагрузка расширений вне объёма.
- **2026-12-23: отчёт о redaction по умолчанию (`REQ-SEC-056`, PLAN-0107, QA-0074)**: `Test_RedactionDemoReport` на `NewDefault()` с фиксированным зерном формирует `doc/release/redaction-demo.{ru,en}.md` (состояние `we-embedded`: 56 шаблонов/24 вида/0 словарей + SHA-256; 28 артефактов вход→вид→surrogate→что сохранено; сводный пример; ручной inline-маркер), golden-сверка RU/EN, проверки вида/формы/контрольных сумм/обратимости; PDF `redaction-demo*.pdf` собираются `make docs`; характерные примеры добавлены в `FEATURES.md`/`FEATURES.pdf`; `REQ-SEC-056`, `TRACE` 319 строк (312 PASS/7 PROC), `EVIDENCE`; `make check` PASS.
- **2026-12-23: обратный inline-маркер `#as-is[...]` (`REQ-SEC-057`, PLAN-0108, QA-0076)**: отключает redaction для заключённого вхождения (литерал в LLM без ограничителей, авто-детекторы/tags/hide внутри не применяются), экранирование `\#as-is[...]`, `]`/`\`, незакрытый/пустой литерал, `markers.enabled=false`; `pkg/redact` (`DefaultAsIsPrefix`, `MaskExplicitForScan`/`FinalizeAsIs`, `keepTo`), `internal/core` (ask/mask/send), CLI/TUI preview; тесты, manual RU/EN, FAQ, FEATURES, redaction-demo; `make check` PASS.
- **2026-12-23: `D-214` — линтер и SPEC ACTIVE**: `make lint` 0 issues (включая неограниченный прогон: 1072 `errcheck` + 7 `staticcheck`, а также `ineffassign`/`unused` закрыты; `go test ./...` PASS); `doc/SPEC` переведён `DRAFT`→`ACTIVE` (24 файла, 0 `DRAFT`); `EVIDENCE.tsv` дополнен 41 строкой (251 строка, 0 пропусков); внешний аудит отложен, внутренний аудит — с разными моделями; тег `v0.0.1` пока не ставится, подготовка продолжается.
- **2026-12-23: аудит готовности 0.0.1 (`D-213`, `doc/ai/audit/0078.release-readiness-0.0.1.md`)**: MUST/AC покрыты (`TRACE`: 318 строк, 311 PASS, 7 PROC, 0 пропусков; 238 REQ/9 INV/70 AC); `make check`, `test-race`, e2e, ext-pilot 12/12, Windows/Wine, docs/readme и сборки PASS; исправлены `[0084]`-ссылка, остаток `build/debt/td014`, флейк `TestRun_ParallelSubagents`, устаревшие MCP-команды `ext-pilot`, MD-01 и `FEATURES.md`/PDF (§2.11/§2.12); TODO очищен. Остаток: `make lint` 168 замечаний (вне `make check`), тег/merge/push/архивы/CHECKSUMS — Автор (`D-07`/`D-10`), `SPEC.md`/`SPEC-I` DRAFT и `/cd` — приёмка Автора, внешний аудит `D-170` — пересмотр при подготовке к релизу.

- **2026-12-23: TUI `/cd` и CLI `-C/--workdir` (D-206, ADR-0070, PLAN-0106, QA-0073)**: смена рабочего каталога/проекта в TUI (`/cd [path]`, `~`/`~/`, `TAB`-дополнение только каталогов, trust prompt, перезагрузка workspace-конфигурации/ресурсов/прав/trust/redaction, `Header.Cwd`), отказ во время `Working`; CLI-паритет `-C DIR`/`--workdir DIR`/`--workdir=DIR` для всех команд; `perm.Service.SetWorkspace`, `tui.Options.ChangeWorkDir`; SPEC (`REQ-TUI-044`, `REQ-CLI-007`, `AC-TUI-05`), руководства RU/EN, man RU/EN, golden `/help`; tmux `UI-093`; на момент реализации приёмка Автора оставалась открыта (план закрыт 2026-12-28). Вне объёма: перерегистрация MCP/расширений и Lua fs-root.

- **TD-024 ЗАКРЫТ (2026-12-23, `D-170`)**: по указанию Автора внешний аудит 0.0.1 отложен на неопределённый срок (этап разработки; пересмотр — при подготовке к релизу или по решению Автора); дата следующего квартального внутреннего аудита зафиксирована — не позднее 2027-03-31 (`doc/ai/audit/2026-12-internal-audit.md` статус/§4/§6). Красный флаг `DB-04` снят (`debt-check`: `active=2, findings=0`).
- **TD-026 ЗАКРЫТ (2026-12-23, `D-176`, `QA-0070`)**: TUI-путь звука проверен tmux `UI-091` (mock LLM + stub `paplay`: `subagent_end` → 2 × `pip.wav`, `agent_settled` → 1 × `beep.wav`, `--server=unix:<runtime>/pulse/native`, `--client-name=we-beep`, `--volume=32768` из `we ext config beep volume`, WAV в runtime-каталоге под `/run/user/<uid>` — манифест `beep` разрешает `fs` только под `/run/user`); зафиксированы громкость/приёмник (`volume` 0..65536, `PULSE_SINK` не наследуется, `--device` в `beep` нет) и звуки `error`/субагентов; API-кандидаты `0012` §8 закрыты как ОТМЕНЁННЫЕ (`0012` §10.4).
- **TD-013 ЗАКРЫТ (2026-12-23, `D-177`, `QA-0071`, приёмка Автора «PDF - ok»)**: `tools/build_idea_pdf.py` — `hyphens: auto` + `hyphenate-character: "-"` + `hyphenate-limit-chars: 6 3 3`, код/`pre`/штамп `hyphens: manual`; словарь `tools/hyphen/hyph_ru_RU.dic` (Debian `hyphen-ru`, LPPL-1.2, `LICENSE`/`README.md`, запись в `PROVENANCE.md`) регистрируется в Pyphen in-process (`WE_HYPHEN_RU_DIC` — переопределение); `FEATURES.pdf`/`IDEA.pdf` пересобраны (кириллических фрагментов с дефисом 166/121 против 15/1 без словаря; отпечатки совпадают); гейт `scripts/check-scaffold.sh` — обязательный словарь + активная русская гифенация (≥30 фрагментов) и прежняя проверка правого поля. Ручная приёмка PDF — Автор 2026-12-23 («PDF - ok»).
- **TD-020 ЗАКРЫТ (2026-12-23, `D-167`, вариант C' — только TUI)**: копирование промпта задания субагента (`app.subagent.copyPrompt`, умолч. `Alt+C`, цепочка clipboard как `app.message.copy`; подтверждения `copied subagent prompt`/`(OSC 52)`, в пикере — уведомление панели) и закрытая история вкладок в памяти TUI хода (≤32 записей, вне полосы вкладок и счётчика бейджа `sub:`, в пикере статус `closed`, read-only открытие по `Enter`, снятие `app.subagent.close`, сброс новым ходом); нормы `REQ-TUI-036` (обновлён)/`REQ-TUI-043` (новый), `SPEC-T` §2.1.9 а/б/в/е/з, `AC-TUI-04`; тесты `TestSubagentCopyPromptAction`/`TestSubagentClosedTabHistory`/`TestSubagentClosedHistoryCap`, tmux `UI-090` (новый) и обновлённый `UI-058`; `QA-0069`; вне объёма (не долг) — «редактирование»/follow-up промпта и отмена running-субагента (`0025` §4).

- Пилоты Lua (D-207/208): `extensions/handoff`, `git-commit`, `guard` (+ Go-тест guard), `model-router`, `git-checkpoint`; `make lua-check` PASS.
- [Стандарт Lua](../CODING-STANDARD-LUA.md) (D-150): luadoc, luatest, шаблон Lua и beep; таблицы TXT до 80 позиций, проверка make lua-check.
- Стандарт Lua ред. 0.2 (D-153): в `doc.lua` допустим многострочный обзор `--[[ ... ]]`/`--[=[ ... ]=]`, `luadoc` его поддерживает; раздел стандарта — в `doc/manual/extensions.{ru,en}.md`. Аудит Go (D-154): пустых `interface.go` нет; `tools/blanklines` ловит первое объявление после `package`; остаток долга — 76 файлов без `// EOF:` и пакеты без `doc.go`.
- Зрелость Lua API и пилот сообщества (D-155, `RS-0024`): `extensions/todo` (`todo_write`, `/todo`, виджет, `storage` по `session_id`), 9 Lua-тестов; популярные категории pi/opencode и блокеры API (хуки без результата → guardrails невозможны; таймаут/`config` манифеста, `exec.run`, сеть, время, контекст сессии) — в `doc/ai/research/0024.lua-api-maturity-pilot.md`.
- `ROADMAP.md` в корне (D-157, `REQ-DOC-033`, `AC-DOC-06`): Now/Next/Later + хронологическая история проекта; этап 1 — расширение Lua API для всех популярных расширений, этап 2 — `todo` (DONE) и `plan-mode` (NEXT), этап 3 — `handoff`/git/`guard`/`model-router` (LATER, ROADMAP, не техдолг); план также в `0024` §4.
- Lua, этап 1 (PLAN-0101): ADR-0046 утверждён, D-159 разрешает работу при DB-04. Реализован `tool_call_before`; таймауты манифеста и отмена реализованы (D-160). SQLite, HTTP(S) и WebSocket включены в этап 1. ADR-0047 принят, дополнения Lua реализованы (D-161). Параметры Lua и пилот beep реализованы ([ADR-0048](adr/0048-lua-extension-settings.md), D-164).
- SQLite Lua (ROADMAP NOW, PLAN-0105): ADR-0059 утверждён (D-185) — `permissions.db`, `limits.db-max-mb` (1..256, умолч. 32), `we.db.open/list` + handle `exec/query/transaction/user_version/set_user_version/close`, изоляция `ext-db/<ext>/`, `zombiezen.com/go/sqlite` v1.4.2 (без CGO, authorizer, FTS5); тесты `pkg/ext` и `internal/cmd`.
- Этап 2 Lua (`ROADMAP` NEXT): пилот `extensions/plan-mode` (DONE 2026-12-23) — read-only режим на `tool_call_before`, `/plan`, `plan_write`, `request_append`, branch-aware session state, виджет; 13 Lua-тестов, Go-интеграция, tmux `UI-092`.
- Lua ADR консолидированы: ADR-0068 (ядро), ADR-0069 (интеграции), D-205; старые ADR сохранены как история (ЗАМЕНЕНО).
- PLAN-0101: реализован ADR-0052 (процессы и время); ADR-0053 принят (D-169). ADR-0054 принят (D-174): `ctx.session_id`/`ctx.workdir`, `we.storage.delete/list/namespace`. Реализован и принят ADR-0056 (D-173, D-175): branch-aware `we.session.state`, `index`/tombstone и фильтрация `ForkPrefix`. Реализован и принят ADR-0057 (D-179, D-180): событие `usage` и `we.ui.clearWidget`. Реализован и принят ADR-0058 (D-181, D-182): `permissions.net-ask`. Реализован проект ADR-0060 (D-184, принят D-186): `we.model.list/current/select` и переключение модели TUI; остаются OAuth/динамические провайдеры. Conformance-набор Lua API (`extensions/conformance`, `TestLuaAPIConformance`, D-188) закрывает пункт «Проверки». Реализован и принят ADR-0061 (D-191, D-192): HTTP(S)-сервер Lua (`permissions.listen`, webhook, TLS, лимиты); клиент расширен и принят (ADR-0062, D-193, D-194: `timeout_ms`, `max_bytes`, base64-тела, `follow_redirects`). Реализован и принят ADR-0063 (D-195, D-196): WebSocket-клиент/сервер, `request_id`/`route`, очередь журналов 256. Реализован и принят ADR-0064 (D-197, D-198): `ws_subprotocols` и сжатие `off`/`context`/`no-context`. Реализован и принят ADR-0065 (D-199, D-200): динамические провайдеры и OAuth-хранилище. Реализован и принят ADR-0066 (D-201, D-202): OAuth device-flow/token/refresh. Реализован проект ADR-0067 (D-203): браузерный OAuth-PKCE flow (`authorize_start/poll/cancel`); остаётся обнаружение моделей у вендоров.
- Системный промпт (`REQ-PRM-001`, `AC-PRM-01`, `SPEC-D` §5.11, [ADR-0055](adr/0055-system-prompt.md), `D-171`, PLAN-0104): порядок секций «стабильные → изменчивые», новые `# Tools`/`# Model`/`# Environment`, экранирование `"` и санитизация значений, `Options.Provider`/`ModelName`/`Now`; сравнение с `pi 1.10.0`/`opencode v2.2.7`/`codewhale 0.10.4`; статус ADR — на согласовании; остаток — A/B-замер на локальных Qwen.

### Где мы
- Ветка `develop`, `origin/develop` синхронизирован (последние коммиты
  `23ec1ab`, `047b4d4`, `d97bbff`, `baa5863`, `284d72d`, `475b3b0`,
  `786fc33`), рабочее дерево чистое; пилоты `ai-rnd` (cterm, cnet,
  clear-ssh, xlog, aurora-ns220, ai-rnd) синхронизированы и запушены.
- `bin/we` пересобран (`make build`) из `develop`; перед сессией полезно
  `make brief` и сверить `git status`.
- Правки Автора/параллельных сессий в дереве включать как есть (`D-08`);
  при параллельных сессиях не делать `checkout/reset/stash` всего дерева,
  коммитить свои пути; `build/` — не в git (артефакты), `build/metric-order/
  stage` (чужая заготовка) ломает `go build ./...` — не наш дефект.

### Что сделано в этой сессии (2026-12-21…22)
- `OPEN-16` S3 ВЫПОЛНЕНО (2026-12-22; `D-148`, `PLAN-0099`) и `OPEN-16`
  ЗАКРЫТ: `pkg/mermaid` — полный порт `lovely-mermaid` 1.10.0/0.3.3
  (Apache-2.0, stdlib-only, 9 семейств, общие слои, `Render`/`SourceBox`/
  `DiagramKind`/`ToAnsi`, лимиты/границы, `FuzzRender`, 268 эталонных
  фикстур `testdata/oracle.json` + `ansi.json`, сверка 510 диаграмм — 0
  расхождений); `pkg/markdown/mermaid.go` — `markdown.mermaid`
  `off|final|streaming` (умолч. `streaming`), fallback + исходник при
  ошибке/ширине/типе, предупреждения завершённой диаграммы (pi),
  цвет/OSC 8/plain/`NO_COLOR`; TUI user/assistant/сводки, live-стриминг,
  thinking сырой; tmux `UI-085` (PASS; `UI-079` переведена на
  `markdown.mermaid: off`); `SPEC-T` §5.14, `REQ-TUI-011`, `SPEC-I`
  (`OPEN-16` закрыт), `QA-0067` (`doc/ai/qa/0067.terminal-rich-render.md`),
  `PROVENANCE`/`ARCHITECTURE`/`ARCH-RULES`, manual RU/EN, SKILL,
  `plans/README`; `pkg/mermaid` 9 519 строк Go (7 920 логика+API);
  проверки: `go test ./pkg/mermaid ./pkg/markdown ./internal/tui
  ./internal/cmd -count=1` PASS, `FuzzRender` 151k/3c PASS,
  `make safe-go-scan` errors=0, `make tui-tmux-check` 73 passed/1 failed
  (`UI-043` — параллельная сессия redaction; `UI-085` PASS), гейты
  PASS кроме `readme-check` (stale `lua-readme-check` — параллельная
  Lua-сессия) и `debt_check` `DB-04` (храповик).
- Redaction S1–S3 ВЫПОЛНЕНЫ (2026-12-22; `D-151`, ADR-0043/0045, план
  `0098` ВЫПОЛНЕН): `RS-0023`; `pkg/redact` — публичная
  stdlib-only библиотека (`detect` с `embedded.yaml` с комментариями на 53
  шаблона без словарей и внешними YAML/JSON/TXT, `transform` с правилами
  классов символов, контрольными суммами ИНН/СНИЛС/ОГРН/ОГРНИП/Луна/IBAN/
  счёт и структурными генераторами, `dict` только пользовательские
  словари, движок с vault/маркерами/политикой/`StreamDecoder`, default
  `surrogate`), интеграция в `we` (`internal/redact` удалён, default
  `surrogate` в CLI/TUI/config, контракт промпта surrogate/смешанный
  режим, `redaction.libraries`/`dictionaries`, `we redaction templates` /
  `/redaction templates`), приложение B и миграционные заметки в
  `doc/manual/manual.ru.md`/`manual.en.md`, `FAQ.md`/`FEATURES.md`,
  `REQ-SEC-053..055`, `TRACE-MAP.tsv`/`TRACE.tsv`, `ARCH-RULES.tsv`,
  `pkg/EXTERNAL.md`, `doc/ARCHITECTURE.md`, `QA-0066` §6–§7;
  проверки `go test ./...`, `make tui-tmux-check` 75/75, `arch-check`/
  `docs-i18n-check`/`code-docrefs`/`glossary-check`/`scaffold-check`/
  `config-coverage-check` PASS; вопрос 4.4 плана решён (guard ADR-0049);
  `BUG-0089` ИСПРАВЛЕН
  (упрочнение суррогатов: канадский индекс, лимит попыток/fallback для
  `keep`, запрет суррогата, содержащего исходник; фаззинг и стресс);
  встроенная библиотека расширена до 56 шаблонов (`address-uk`,
  `address-eu`, `address-ru-region`); ADR-0049/`D-162`: guard
  «изобретённых» surrogate-значений (`redaction.surrogate-guard:
  auto|off|warn|reject`, default `auto`, ADR-0075/`D-237`, BUG-0120) для
  `write`/`edit`/`bash` — корреляция с выданным контекстом, вероятность
  изобретения 0..100%, при >=80% вызов отменяется без исполнения,
  иначе предупреждение; пути `redacted-<n>-<hex>`, `.invalid`-домены
  вне vault, статус/конфиг/руководство;
  вопрос 4.4 `PLAN-0098` решён; ADR-0051/`D-165`: файл шаблонов
  `<agentDir>/redaction-templates.yaml` (копия embedded через `we redaction
  templates --write`, правка обычным редактором, embedded fallback).
- `OPEN-16` S2 ВЫПОЛНЕНО (2026-12-22; `D-148`, `PLAN-0099`): Unicode-рендер
  LaTeX — `pkg/latex` (полный порт `pi-tui/dist/latex.js`, MIT-атрибуция,
  `Render(source, Options) (string, bool)`, границы входа/вывода/глубины/
  узлов, `FuzzRender`), интеграция `pkg/markdown` по семантике
  токенизатора pi (`$...$`/`\(...\)` inline, `$$...$$`/`\[...]` block,
  pending/незакрытые → сырой текст, fallback исходником при ошибке/
  ширине, `Style.Width`, `RenderInlineMath`, fenced-блоки — код,
  `markdown.latex` не вводится — в pi 1.10.0 его нет); TUI рендерит math
  в user/assistant (thinking — сырой, plain/`NO_COLOR`, перерендер под
  ширину транскрипта), `SPEC-T` §5.13, tmux `UI-084` (73 checks PASS; ДО
  в worktree `738c7f0`: `72 passed, 1 failed`), `PROVENANCE.md`;
  остаётся S3 (Mermaid, `pkg/mermaid`, `QA-0066`).
- `OPEN-16` S1 ВЫПОЛНЕНО (2026-12-22; `D-148`, `PLAN-0099`): терминальные
  inline-изображения в TUI — детект возможностей по окружению (pi-матрица,
  tmux/screen → выключено), Kitty graphics (`ESC _G`, чанки 4096, `c=`/`r=`/
  `i=`) и iTerm2 (`ESC ]1337;File=`), запрос геометрии ячейки `CSI 16 t`
  (умолч. 9x18), ключи `terminal.showImages`/`imageWidthCells`/`images`
  управляют рантаймом (`D-134` закрыт), fallback `[image <mime>]`;
  `internal/tui/terminal_image.go` + тесты, tmux `UI-083` (72/72 PASS),
  PTY `inline-images`; остаются S2 (LaTeX) и S3 (Mermaid) — `PLAN-0099`.
- `BUG-0082` ИСПРАВЛЕН (2026-12-22; `D-147`, решение Автора «опция B»):
  `appendElement` больше не перестраивает весь плоский транскрипт —
  инкрементальный flat mirror (`flatElemCount`/`flatElemRows`/
  `flatElemRowCount`/`flatView`; префикс элементов + отдельный живой
  хвост сегментов потока; `flatMirror` — алиас `transcript`, проверка
  внешней правки O(1) вместо `equalLines`; полное перестроение —
  `rebuildMirror` для legacy-правок, смены настроек вида, welcome и
  сброса; `updateToolElement` → `refreshElementMirror`) в
  `internal/tui/{transcript,tui}.go`; тесты
  `TestFlatMirrorFollowsIncrementalAppends`,
  `TestLongSessionAppendScaling` (+ бюджет append 60 с → 1 с);
  `BenchmarkLongSessionAppend` 8,83 мс → 402 нс/op, отношение
  масштабирования 8,80 → 1,01, append 600 ходов 2,374 с → 5 мс;
  `QA-0064` §13, `doc/ai/bugs/0082...` §5/§6.
- `BUG-0081` ИСПРАВЛЕН (2026-12-22; `D-144`; указание Автора «Паритет
  функций с pi нарушать нельзя. Наш девиз: we - лучше pi»): буфер обмена
  в TUI с полным паритетом pi 1.10.0 — `app.input.paste` (`Ctrl+V`;
  `Alt+V` дополнительно на Windows/WSL, `config.UseWindowsKeybindings`/
  `IsWSL`), приоритет файлы → изображение → текст, чтение асинхронное:
  файлы (macOS `osascript`, Windows/WSL PowerShell `GetFileDropList` +
  `wslpath`, отклонение путей с управляющими символами), изображение
  (Wayland `wl-paste`, X11 `xclip -t TARGETS`, WSL/Windows PowerShell
  `GetImage()` → PNG, macOS `pngpaste`/`osascript`; MIME png/jpeg/webp/gif;
  пустой Wayland-буфер не проваливается в X11) → `we-clipboard-<rand>.<ext>`
  (0600, `llm.MaxImageBytes`) → `@<путь>` как вложение, текст (Termux,
  `wl-paste --type text`, `xclip`/`xsel`, PowerShell `Get-Clipboard -Raw`,
  `pbpaste`; 1 МиБ) → OSC 52-запрос (~150 мс, ввод не теряется) → подсказка
  `clipboard unavailable: use terminal paste (Ctrl+Shift+V)`; копирование
  (`Ctrl+X`, `/copy`, copy-on-select) — системная утилита (`pbcopy`,
  PowerShell `Set-Clipboard` через UTF-8 tmp-файл, `termux-clipboard-set`,
  `wl-copy`, `xclip`, `xsel`) + OSC 52 для удалённых/headless-сессий;
  `internal/tui/{clipboard,tui,selection,commands,editor}.go`,
  `internal/config/{keybindings,wsl}.go`; тесты `TestDefaultPasteBinding*`,
  `TestClipboard*` (50), `TestHandleCopyRoutesAndMessages`, tmux `UI-082`
  (текст, изображение, подсказка); `make tui-tmux-check` — 71/71 (ДО 70/71
  в worktree `5e04b60`); живой Xvfb+`xclip`/`xsel`/`wl-paste`; `xsel` и
  `wl-clipboard` установлены без sudo; SPEC-T/SPEC/manual RU+EN/man/TRACE/
  SKILL (`UI-001..082`)/`CONFIG-INVARIANT-AUDIT.tsv` (275 строк).
- `TD-027` ЗАКРЫТ (2026-12-22; `PLAN-0096`, протокол `doc/ai/qa/0064.terminal-stand-checks.md`,
  `D-143`): стендовые проверки терминальных возможностей TUI и длинных
  сессий — аудит 7 пунктов (inline-изображения не реализованы: метка
  `@path` + LLM image-блок, tmux `UI-079`; LaTeX/Mermaid — текстовый
  fallback `[<lang> text fallback]`, `UI-079`; OAuth: LLM OAuth нет по
  `D-51`, MCP OAuth — CLI-апплет, fail-closed пути проверены живьём;
  extension-диалоги/виджеты/оверлеи — `UI-080`/`UI-081`; Windows —
  `GOOS=windows go build ./...`/`go vet` PASS; медленный терминал — PTY
  slow-reader 512 Б/4 мс + `TestLongSessionSlowTerminalNoHang`; длинные
  сессии — `TestLongSessionRenderBudget`/`BenchmarkLongSession*`: 1200
  ходов ≈ 21,6 тыс. строк — кадр 80x24 170 µs, прокрутка 175 µs, cold
  wrap 49,9 мс, heap 5,9 МиБ, `appendElement` 8,31 мс/op (O(N²))).
  `make tui-tmux-check` — 70/70 PASS (`UI-079..UI-081`, ДО — 67/67),
  `make tui-pty-check` (slow-reader)/`make cli-pty-check` — PASS.
  Недостижимое живьём — `D-143` (пересмотр 2027-01-22), `OPEN-16`,
  `OPEN-14`. Попутно заведены `BUG-0081` (`Ctrl+V`/`Alt+V` вставка из
  буфера не реализована, `SPEC-T` §2.1.3/§3.2 — решение Автора) и
  `BUG-0082` (квадратичный `appendElement`).
- `WE-0103` / `PLAN-0097` (2026-12-22, `D-145`, ADR-0042, `REQ-CFG-021`,
  `AC-CFG-11`): явное отключение проверки TLS для самоподписанного шлюза —
  булев `tls-insecure` у провайдера `providers.<name>.tls-insecure` и модели
  `providers.<name>.models.<id>.tls-insecure` в `models.yaml` (по умолчанию
  `false`; эффективное значение — провайдер ИЛИ модель; глобального ключа и
  env нет; только LLM-транспорт, не `web_search`/`web_fetch`/MCP);
  `internal/llm` (`ProviderSpec.TLSInsecure`, `insecureTLSTransport`,
  однократный `warn`), CLI (`--tls-insecure`/`--provider-tls-insecure`,
  `we config models.providers.<name>[.models.<id>].tls-insecure`), TUI
  `/config`/`/models`/мастер, warning в `we doctor`, `we models list --json`;
  тесты `internal/config`, `internal/llm`, `internal/cmd`, `internal/tui`;
  tmux/PTY-скрипты и `CONFIG-INVARIANT-AUDIT.tsv` (276 строк) обновлены;
  протокол `doc/ai/qa/0065.tls-insecure.md`; `make check` — PASS, кроме
  предсуществующего красного флага `DB-04` (`debt-check`).
- Redaction-направление (2026-12-22, `D-146`/`D-151`/`D-162`,
  ADR-0043/0045/0049 — ПРИНЯТО): `RS-0022`/`0023`, `pkg/redact`
  (`detect` с `embedded.yaml` без словарей и внешними YAML/JSON/TXT,
  `transform` с контрольными суммами, `dict` только пользовательские
  словари, движок с default `surrogate`), приложение B в руководстве RU/EN,
  `REQ-SEC-053..055`, `REQ-ARCH-007` (PASS), `PLAN-0098` ВЫПОЛНЕН
  (S0–S3 + guard), `BUG-0083` (закрыт: surrogate default + guard), BUG
  `0089` (исправлен).
- `BUG-0080` (2026-12-22): разбор сессии `20261222-094` — **не дефект**;
  ход 2 (3 ч 21 мин, 76 шагов, 7 субагентских прогонов) отменён локально
  (`Esc` → `app.interrupt` → `execCancel()`,
  `internal/tui/editor.go:1351-1362`), `subagent error: llm: read stream:
  context canceled` — следствие отмены, не сбой провайдера и не таймаут;
  `user_aborted`/`aborted`, запрет ретрая `context.Canceled` и сохранение
  частичного результата — по контракту. Код, тесты и SPEC не менялись;
  предложение по формулировкам отмены (§5.3 BUG-0080: текст `tool_result`,
  `code=aborted` в аудите, остановка цикла по `context.Canceled`) — на
  решение Автора.
- `TD-028` ЗАКРЫТ (2026-12-22; PLAN-0090 S5–S6, `D-130`): `/models
  provider|model` маршрутизируются TUI через общий слой CLI-апплетов
  (`appletOperations["models"]`, `Options.AppletOperation`, `--path`
  адресованного файла), автодополнение групп/под-команд; tmux
  `UI-073..UI-078` (`/config redaction <TAB>` → `markers.prefix`,
  шаблоны `/models providers <TAB>`, `/redaction projects.<ws>.policy` и
  дерево, retired-hint `/config models`, проектные `--path`/`--scope
  project`, `/mcp enable|disable|expose` и `/permissions mode`), PTY
  `cli-pty-check`/`tui-pty-check`; `make tui-tmux-check` 67/67 PASS,
  `make config-coverage-check` PASS (274 строки), `make
  command-map-check`/`config-matrix-check` PASS; `INV-CFG-002` → PASS
  (`TRACE-MAP`/`TRACE`/`EVIDENCE`); документация RU/EN (`enabledModels`,
  `we help models`, man) сверена; протокол `qa/0061`; активный долг 7,
  красный флаг `DB-04` остаётся (`TD-024` заблокирован, 7 > 3).
- `WE-0097` (PLAN-0092, `D-139`, ADR-0041): единая панель промптов для
  вкладки main и вкладок субагентов (`REQ-TUI-042`, уточнение
  `REQ-TUI-035`): `internal/tui/prompt_panel.go` (общий компонент),
  нижняя линейка редактора main `─ expand  Alt+Down ─…`, развёрнутая
  панель `─ prompt ─…` / история промптов сессии / `─ hide  Alt+Down ─…`
  (редактор скрыт, черновик сохраняется, ввод не принимается), метки
  `expand  Alt+Down`/`hide  Alt+Down` у субагента, переключение
  `app.subagent.prompt`/клик, сброс при `/new`/`/resume`/`/import`/
  `/fork`/`/tree`; тесты `TestMainPromptPanel*`, tmux `UI-072`/`UI-057`,
  руководства RU/EN и man, протокол `qa/0060`; `make check` PASS.
- `WE-0098` (PLAN-0093, `D-140`, ADR-0041 §9): уточнение панели промптов
  — на main метка `─ expand  Alt+Down ─…` только пока агент работает (в
  обычном режиме ввода нижняя линейка редактора обычная, `Alt+Down`/клик
  — скрытое «пасхальное яйцо»; развёрнуто — `─ hide ─…`/`─ hide  Alt+Down ─…`
  при работе), прокрутка окна промптов во всех режимах (по умолчанию —
  начало чата, `Up`/`Down`/`PageUp`/`PageDown`/`Shift+Page*`/`Ctrl+Up/Down`/
  `Ctrl+Home`/`Ctrl+End`/колесо, зажим, сброс при разворачивании),
  нумерация `--- N ---` при >1 промптах (единственный — без номера);
  тесты `TestMainPrompt*`, `TestSubagentPromptPanelScrolling`, tmux
  `UI-072` обновлён (67/67 PASS), протокол `qa/0061`.
- `WE-0099` (PLAN-0094, `D-141`, ADR-0041 §10): полоса прокрутки панели
  промптов — трек `│`/бегунок `┃` в последнем столбце строк содержимого
  между линиями правил, геометрия `REQ-TUI-041` (`muted`/`accent`, plain
  без ANSI), показывается ТОЛЬКО если не все сообщения помещаются в окно
  (`total > viewport`), при показе содержимое переносится по `cols−1`;
  бегунок движется с прокруткой; проверены колесо мыши и `Ctrl+Up/Down`
  (tmux `UI-072`, unit `TestMainPromptPanelScrollbar`,
  `TestSubagentPromptPanelScrollbar`), протокол `qa/0062`.
- `WE-0100` (PLAN-0095, `D-142`, ADR-0041 §11): подсказка на линиях
  `expand`/`hide` панели промптов — динамическая: назначенная комбинация
  `app.subagent.prompt` (формат `Alt+Down`/`Alt+G`, несколько через `/`,
  отключено — без подсказки); `hide` показывает подсказку всегда (обычный
  режим и работа), `expand` на main — только при работе; тест
  `TestPromptPanelHintFollowsBinding`, tmux `UI-072`, протокол `qa/0063`.
- Закрыты: `TD-005` (грамматика `redaction policy`, BUG-0067, гейт
  `make command-map-check`), `TD-009` (S4 PLAN-0084: SSE MCP без
  суммарного таймаута, частичный текст при обрыве, `Outcome` в HTML,
  живой прогон TUI на `bigpc-q4`), `TD-016` (DISC-12..17, `REQ-TUI-037`
  PASS, tmux `UI-068`), `TD-018` (индекс `internal/idx`, `we idx`,
  инструмент `idx`, `we idx mcp`, удалён `tools/weidx`), `TD-019`
  (инструкции «Навигация по репозиторию» в руководстве/пилотах/ai-rnd,
  adoption 3/3 pi/opencode/codewhale, A/B протокол `qa/0057`),
  `TD-023` (53 error-находки `safe-go-scan` исправлены: `O_NOFOLLOW`,
  `CommandContext`, обработка/документированный best-effort ошибок;
  храповик `SAFE-GO-BASELINE.tsv` в 0, `make safe-go-scan` — `errors=0`).
- `D-134`: критерий паритета — паритет **возможностей**, не имён команд;
  `D-135`: класс B (не берём вообще) → `PARITY.tsv` `out-of-scope`
  (без `planned`/долга); класс C реализован: pi-совместимые ключи
  `packages`, `extensions.dir/paths/sources/catalogs/enabled/disabled/
  defaultPermissions`, `paths.agentDir/extensionDir` подключены к
  рантайму; `skills`/`prompts`/`themes` и флаги работают в `we run`;
  ведущие `/template`/`/skill:<name>` разворачиваются в text/json/rpc;
  блок `<available_skills>` в system prompt (при `read`-инструменте,
  `disable-model-invocation` исключает); `PARITY.tsv` — 49 строк
  (`match` 42, `out-of-scope` 7).
- Протоколы: `qa/0049` (TD-005), `qa/0051` (TD-009), `qa/0054` (TD-016),
  `qa/0055` (TD-018), `qa/0056` (D-135), `qa/0057` (TD-019); исследование
  `research/0020` (аудит поверхности команд pi 1.10.0).
- Руководство по эксплуатации RU/EN: подраздел «Рекомендации по
  эффективному использованию субагентов» / «Recommendations for effective
  use of subagents» в разделе «Субагенты» (`manual.{ru,en}.md`) — когда
  делегировать, роли, выбор модели, бюджеты, параллельный запуск,
  проверка результата, наблюдаемость, права/секреты; только документация
  (SPEC/код не менялись), `make docs-i18n-check glossary-check
  scaffold-check` PASS.
- Глоссарий RU/EN (`doc/GLOSSARY.md` §2): добавлены термины «транскрипт
  (transcript)», «редактор (editor)», «футер (footer)» (области TUI;
  определения по SPEC-T/SPEC); `make glossary-check` PASS (docs=61,
  rules=9).
- Имена исходников руководства приведены к релизным артефактам:
  `doc/manual/guide.{ru,en}.md` → `doc/manual/manual.{ru,en}.md`, все
  ссылки обновлены (`D-136`).
- `we idx`: `FEATURES.md` §2.10 + пересобран `FEATURES.pdf`; термин
  «индекс рабочего пространства (workspace index)» в глоссарии;
  исследование `research/0021.we-idx-vs-analogs.md` (сравнение с
  pi/opencode/codewhale); в руководстве раздел «Индекс рабочего
  пространства» уже был; колонка «Встроенный индекс кода/документов» в
  таблице §7.2 сравнения с другими агентами (номинация `we idx`,
  `FEATURES.pdf` пересобран, 20 стр.).
- FAQ: новый первый вопрос «Как начать работать?» (три способа
  подключения модели, ссылка на руководство), вопросы 2..17; в
  руководстве — раздел «Подключение облачной и локальной модели: три
  способа» (TUI-мастер, CLI, `models.yaml`/`auth.yaml`; примеры
  `deepseek.com`, `opencode.ai`, локальные `bigpc-q4`/`backpc-q4`).
- Футер TUI: `ctx:<used>%/<total>` на строке 1 после `model:` во всех
  состояниях, в компактном — в конец строки (fit-or-drop) (`D-137`);
  `TestFooterCtxAlwaysVisibleAndUnified`, чек `UI-070`.
- Пикер субагентов (`Alt+A`): BUG-0077 (строки панели переносились
  редактором — ширина строки панели теперь равна ширине области
  редактора, `pickerPanelWrap`/`pickerPanelItemWidth`, sweep для
  `subagents`/`session`/`tree`/общего пикера) и BUG-0078 (в TUI не
  работали цифры/`0` из подсказки, `Ctrl+C` не закрывал пикер, в
  заголовке не было счётчика — теперь `subagents> <i>/<N>`, цифры
  `1..9` выбирают элемент, `0` отменяет, `Esc`/`Ctrl+C` закрывают);
  тесты `TestSubagentPickerPanelLinesFitEditorWrap`,
  `TestSubagentPickerRawNumberAndCancelKeys`, tmux `UI-071` (80x24 и
  60x20); глоссарий — термины «пикер (picker)», «пикер субагентов
  (subagent picker)»; руководство RU/EN — раздел «Пикер субагентов»;
  `FAQ.md` вопрос 18; `REQ-TUI-015`/`REQ-TUI-031`/`SPEC-T` §2.1.9 в;
  протокол `qa/0058`.
- Футер наблюдения субагента: `ctx:<used>%/<total>` (контекст
  субагента — свой агент/история/`context-window`/компакция) сразу после
  `model:` на строке 1 полного футера и после статуса в компактном,
  присутствует всегда (`D-138`); значение — по событиям `usage`
  субагента (`AgentID`), после завершения — последний вызов; тесты
  `TestSubagentTabBarAndObservationFooter` (обновлены ожидания),
  `TestSubagentObservationFooterCtxLiveAndFinal`, tmux `UI-047`;
  `REQ-TUI-032`, `SPEC-T` §2.1.9, `AC-TUI-04`, ADR-0026 §9, руководства
  RU/EN.

### Техдолг сейчас: активно 0 (ОТКРЫТ 0, В РАБОТЕ 0, ЗАБЛОКИРОВАН 0)
Очередь FIFO: нет.
Красный флаг `DB-04` — НЕТ (`debt-check`: `active=0, findings=0`).
- ЗАКРЫТ 2026-12-23: `TD-013` (`D-177`, `QA-0071`, приёмка PDF Автором), `TD-020`
  (`D-167`, `QA-0069`), `TD-021` (`D-187`, `QA-0072`, живой повтор на
  модели инцидента + отчёт провайдеру), `TD-024` (`D-170`: внешний аудит отложен,
  внутренний — не позднее 2027-03-31), `TD-026` (`D-176`, `QA-0070`, tmux `UI-091`).
- Ждёт решения Автора: `OPEN-16` (объём inline-изображений и rich-рендера
  LaTeX/Mermaid; `D-143`, пересмотр 2027-01-22) — не техдолг.
- Открытые дефекты после `TD-027`: `BUG-0082` (`appendElement` — O(N²)
  на длинной сессии).

### Как работать дальше (договорённости с Автором 2026-12-22)
- **Продолжать устранять техдолг до конца** после перезапуска `we`
  (указание Автора 2026-12-22: «После перезапуска мы должны продолжить
  устранять тех.долг до конца с использованием субагентов») — брать
  пункты FIFO по одному и доводить до полного закрытия с доказательством;
  останавливаться только на пунктах, заблокированных решением Автора
  (`TD-024`) или требующих его решения (`TD-020`, `TD-021`,
  `TD-026` API-кандидаты, `TD-013` приёмка PDF), и на них явно
  запрашивать решение.
- Закрывать техдолг **по одному пункту** до полного закрытия; после
  каждого закрытого пункта — `commit && push` (в `we` и, если менялись,
  в пилотах/`ai-rnd`), синхронизация пилотов `ai-rnd` — `pull/commit/push`.
- Субагенты обязательны: основная работа по пункту — модель
  `opencode-go/deepseek-v4.1-flash` (`agent` tool), мелкие
  разведочные/read-only задачи — локальная `bigpc-q4/qwen4-35b-a3b`;
  результаты субагентов проверять самому (тесты/гейты/артефакты),
  промпт субагенту — с полным контекстом пункта, файлами, критериями
  закрытия и запретом commit/push (коммитит и пушит оркестратор).
- Не берём — значит не берём вообще: без `planned` и без техдолга
  (`D-135`); «форма без возможности» — дефект (`D-134`).
- Гейты перед коммитом: `gofmt -l -s internal pkg cmd tools`,
  `make blanklines-check commands-check command-map-check docs-i18n-check
  trace-check confdocs-check code-docrefs man-check readme-check parity`,
  `go test ./internal/... ./pkg/... ./cmd/... -count=1`; `make check`
  падает только на `debt-check` (`DB-04` красный флаг — ожидаемо, пока
  активный долг > 3 / `TD-024` заблокирован).
- Окружение: pi 1.10.0 (`/home/user/.local/bin/pi`), opencode v2.2.7
  (`/home/user/.opencode/bin/opencode`), codewhale 0.10.4
  (`/home/user/.local/bin/codewhale`), модель `opencode-go/deepseek-v4.1-flash`;
  их пользовательские MCP-конфиги `weidx` (`~/.pi/agent/mcp.json` с
  `exposure: direct`, `~/.config/opencode/opencode.jsonc`,
  `~/.codewhale/mcp.json` + `[extension_host] node` ≥22.19) — вне git;
  локальная модель `bigpc-q4/qwen4-35b-a3b` (`~/.we/models.yaml`).

## Сделано

- TD-021 ЗАКРЫТ (2026-12-23, `D-187`, `QA-0072`): живой повтор на модели
  инцидента `opencode-go/deepseek-v4.1-flash` — структурный `tool_call` `read`
  (`VERSION.txt` → `0.0.1`), сырой разметки нет, `reason=completed`
  (артефакт `build/qa/0072-live-replay.jsonl`); текст отчёта провайдеру
  подготовлен в протоколе §4, отправка отменена Автором 2026-12-23
  (`D-189`); техдолг — 0 активных, красного флага нет.
- TD-013 ЗАКРЫТ (2026-12-23, `D-177`, `QA-0071`): ручная визуальная приёмка
  `FEATURES.pdf`/`IDEA.pdf` — Автор 2026-12-23 («PDF - ok»); техдолг — 1 активный
  (`TD-021`), красного флага нет.
- TD-024, TD-026 ЗАКРЫТЫ и TD-013 в работе (2026-12-23): `D-170` —
  внешний аудит отложен на неопределённый срок, следующий квартальный
  внутренний — не позднее 2027-03-31; `D-176` + tmux `UI-091` — TUI-путь
  `beep` (2 × `pip.wav` + 1 × `beep.wav`, `--volume=32768`), disposition
  API-кандидатов `0012` §8 (`QA-0070`); `D-177` + `QA-0071` —
  автопереносы в PDF (`hyphens: auto`, словарь `tools/hyphen/hyph_ru_RU.dic`,
  LPPL-1.2, `PROVENANCE.md`; гейт `scripts/check-scaffold.sh` требует
  активную русскую гифенацию ≥30 фрагментов; пересобраны `FEATURES.pdf`
  и `IDEA.pdf`). Долг: 2 активных, красный флаг снят.
- TD-020 ЗАКРЫТ (2026-12-23, `D-167`, вариант C' — только TUI; протокол
  `0069.subagent-copy-closed-history.md`): `app.subagent.copyPrompt`
  (умолч. `Alt+C`) копирует маскированный `SubagentInfo.Prompt` задания
  субагента цепочкой clipboard (`app.message.copy`), цель — вкладка
  наблюдения или выбранный элемент пикера (включая закрытую историю);
  сообщения `copied subagent prompt`/`copied subagent prompt (OSC 52)`/
  `copy: …`, в пикере — уведомление панели. Закрытая вкладка остаётся
  записью закрытой истории в памяти TUI хода (≤32 записей, старые
  вытесняются): вне полосы вкладок и счётчика бейджа `sub:`, в пикере
  статус `closed` (`muted`), read-only открытие по `Enter` (транскрипт и
  промпт сохранены, футер `status:closed`), удаление `app.subagent.close`
  на открытой записи, сброс новым ходом main. Нормы: `REQ-TUI-036`
  (обновлён), `REQ-TUI-043` (новый), `SPEC-T` §2.1.9 а/б/в/е/з,
  `AC-TUI-04`, `TRACE-MAP.tsv`/`TRACE.tsv`; тесты
  `TestSubagentCopyPromptAction`/`TestSubagentClosedTabHistory`/
  `TestSubagentClosedHistoryCap`/`TestSubagentCloseFinishedTabs`/
  `TestSubagentObservationTabKeyHintAndMouseClose`/
  `TestSubagentKeybindingDefaults`, tmux `UI-090` (новый) и `UI-058`
  (обновлён под закрытую историю); руководства RU/EN. Вне объёма TD-020
  (не долг): «редактирование»/follow-up промпта субагенту и отмена
  running-субагента — отдельные решения/ADR при необходимости (`0025` §4).
- D-156 реализация (2026-12-23): `make install` кладёт
  `we-mcp-firefox`/`we-mcp-chromium` в `share/we/mcp` (`MCPDIR`),
  `pkg/mcp.ResolveCommand` ищет имя команды в `PATH` → `~/.we/mcp` →
  `share/we/mcp` (доки/решение закоммичены ранее, код — `56b4a53`).
- TD-014 ЗАКРЫТ (2026-12-22; решение Автора — вариант A, `D-158`):
  `/web on|off` во время `Working` применяется немедленно к текущему
  `Run` — набор инструментов вычисляется на каждом шаге из
  потокобезопасного переключателя (`tools.WebToolsSwitch` +
  `Registry.SetAvailability`; `Names`/`SortedNames`/`Get`/
  `ExecuteWithPolicy` и `toolDefinitions` учитывают флаг на каждом
  вызове), `/web on` печатает подтверждение о применении к следующему
  шагу и добавляет `web_search`/`web_fetch` в следующий запрос (включая
  steering-ход), `/web off` убирает их со следующего шага, поздний вызов
  отключённого инструмента отклоняется fail-closed (`tool disabled:
  web_search (web tools are off; use /web on)`) до approval-запроса; CLI
  `we run` без изменений; unit `TestRegistryAvailabilityFilterFollowsSwitch`/
  `TestRegistryAvailabilityFilterRaceFree`/`TestWebToolsSwitchContext`,
  `TestRun_WebToolsToggleAppliesToNextStep`/`TestRun_WebToolsEnabledFromStart`,
  `TestWithDynamicWebToolsFollowsSwitch`,
  `TestWebCommandDuringWorkingAppliesToCurrentRun`/
  `TestWebCommandNewSessionResetsSwitch`; tmux `UI-086` PASS
  (`make tui-tmux-check` — 75/75); ДО (`8f1c9d5`) `TestTD014Repro` FAIL и
  `request 2 tools` без web-инструментов; `SPEC.md` (`REQ-TOOL-004`),
  `SPEC-T`, `SPEC-V`, `SPEC-Q` (`AC-TOOL-001`), manual RU/EN; активный
  долг 5, красный флаг `DB-04` остаётся (`TD-024` заблокирован, 5 > 3).
- TD-028 ЗАКРЫТ (2026-12-22; PLAN-0090 S1–S6, `D-130`, `INV-CFG-002`):
  полная достижимость опций конфигурации в CLI и TUI — вложенные пути
  (полные точечные пути, нормализация сегментов), шаблонные листья
  (конкретные экземпляры), `config:models` → pi-алиас `enabledModels`
  (retired-hint без записи), `redaction.yaml` путь
  `projects.<workspace>.policy`/дерево/операции, проектные `--path FILE`
  и `--scope project [--project <ws>]` в CLI↔TUI (`.we/permissions.yaml`
  read-only), операции `/models provider|model`,
  `mcp:enable|disable|expose|probe|call|login|logout`,
  `permissions:mode` через общий слой CLI-апплетов; гейт `make
  config-coverage-check` (274 строки `CONFIG-INVARIANT-AUDIT.tsv`:
  247 PASS + 26 PASS-OP + 1 PASS-RO), `make command-map-check`, tmux
  `UI-073..UI-078` (`make tui-tmux-check` 67/67), PTY
  `cli-pty-check`/`tui-pty-check`, `INV-CFG-002` PASS в
  `TRACE-MAP`/`TRACE`/`EVIDENCE`; протоколы `qa/0050`, `qa/0061`;
  активный долг 7, красный флаг `DB-04` остаётся (`TD-024`
  заблокирован, 7 > 3).
- TD-029 ЗАКРЫТ (2026-12-22; BUG-0069): подсветка команд в транскрипте
  TUI ограничена элементами-подсказками/справкой
  (`transcriptElement.Hint`/`viewRow.hint`, `sayHint`,
  `isStartupBriefLine`) и матчингом по границе токена
  (`highlightHintLine`, `isHintSlashCommand`); произвольный текст
  LLM/пользователя/инструментов/сервиса больше не подсвечивается;
  регресс-тесты `TestTranscriptHighlightOnlyHintRows`,
  `TestHighlightHintLineTokenBoundaries`,
  `TestTranscriptHintAndHelpRowsKeepHighlight` (ДО фикса FAIL → ПОСЛЕ
  PASS); `go test ./internal/tui -count=1`, `gofmt -l -s internal pkg cmd
  tools`, `make blanklines-check` и doc-гейты PASS.
- TD-023 ЗАКРЫТ (2026-12-22): все 53 error-находки гейта `safe-go-scan`
  исправлены в коде — `D-001` 7 (`O_NOFOLLOW` в `os.OpenFile`:
  `internal/audit`, `internal/cmd/{diag,export,session}.go`,
  `internal/tui/commands.go`, переносимая константа `O_NOFOLLOW` по
  образцу `internal/idx`), `D-014` 10 (`exec.Command` →
  `exec.CommandContext(context.Background(), …)`), `D-022` 36
  (возврат/диагностика ошибок либо явно документированный best-effort:
  `restoreTermios`, `writeViewQuiet`, `writeTerminalQuiet`,
  `restoreRawQuiet`, `drainBody`, `writeCallbackQuiet`); регресс-тесты
  `TestOpenRejectsSymlinkJournal`, `TestSessionExportRejectsSymlinkTarget`,
  `TestHandleExportRejectsSymlinkTarget` (ДО фикса FAIL → ПОСЛЕ PASS),
  `TestReadSecretReturnsPromptWriteError`,
  `TestWriteTerminalQuietIgnoresWriteError`, `TestDrainBodyIgnoresReadError`,
  `TestWriteCallbackQuietIgnoresWriteError`; `SAFE-GO-BASELINE.tsv`
  перегенерирован (0 правил), `make safe-go-scan` — `findings=275
  errors=0 warnings=275`, exit 0, гейт не ослаблен; исключений
  `SAST-EXCEPTIONS.tsv` не потребовалось; `go test ./internal/...
  ./pkg/... ./cmd/... -count=1` — PASS (все пакеты; в ходе работы два
  теста `internal/tui` временно падали из-за незакоммиченной правки
  `internal/tui/footer.go` параллельной сессии — после её завершения
  PASS).
- BUG-0075 ИСПРАВЛЕН (2026-12-22, по итогам redaction-сессии 3b):
  контекстные проверки `internal/redact/patterns.go` — `validUserContext`
  (`@dataclass`/декораторы, в т.ч. в нумерованных строках `read`/`grep`),
  `validGeoContext` (пары дробей с >8 знаками после запятой),
  `validNumericContext` (digit-run, примыкающий к hex-букве — hex-дамп
  `.pyc`), `validBackslashPathContext` (`\n`/`\r`/`\t`/`\xNN`/`\uNNNN`
  escape-сегменты в экранированном коде), `geoMaxFractionDigits` в
  `const.go`; регресс-тесты `Test_DecoratorNotMaskedAsUser`,
  `Test_DecimalPairsNotMaskedAsGeo`, `Test_HexDumpNotMaskedAsCard`,
  `Test_EscapedCodeNotMaskedAsPath` (падали ДО — worktree `460dca7`);
  инвентаризация артефактов сессии 3b после фикса: остались только
  `PATH` (абсолютные пути вне workspace); повторный прогон задачи 04:
  `ask` 2/2 PASS (до фикса 0/3), `mask` 7.0 шага / 7 386 токенов (n=2;
  до фикса 13.7±6.4 / 14 520±11 755); `doc/ai/bugs/0075` — ИСПРАВЛЕН,
  протокол `doc/ai/qa/0043` §9.3/§9.4 обновлены.
- `TD-028` В РАБОТЕ (PLAN-0090, `D-130`): **S1** выполнен 2026-12-22 —
  TUI-автодополнение и грамматика путей (`internal/tui/config_menu.go`):
  вложенные листья предлагаются полным относительным точечным путём
  (`redaction.markers.prefix`, `limits.bash-timeout-ms`, `output.level`,
  `ui.lang`; 85 листьев), сегментная форма нормализуется в точечную
  (`redaction markers prefix` → `redaction.markers.prefix`),
  `unset <TAB>` покрывает вложенные листья; шаблонные листья (62)
  раскрываются в конкретные экземпляры (провайдеры/модели, MCP-серверы,
  провайдеры auth, trust-workspace, индексы правил) без литеральных
  `<name>`/`<id>`/`<provider>`/`<workspace>`/`rules[]`; тупиков нет;
  тесты `internal/tui/discoverability_test.go` (8 новых); S2–S6 впереди.
- `TD-028` В РАБОТЕ (PLAN-0090, `D-130`): **S2** выполнен 2026-12-22 —
  командные поверхности: `config:models` снят с дерева/`configScalarKeys`
  (pi-алиас `enabledModels`, слияние при загрузке и нормализация при
  записи, retired-hint `we config models`/`/config models` сохранён);
  `redaction.yaml` адресуется путём `projects.<workspace>.policy` в
  `MenuSource` (Get/Set/Unset, файл удаляется при пустом store), дерево
  файла (`BuildRedactionMenuTree`) и корень команды на TTY/TUI
  (`W-REQ-02`), `we redaction markers`/`style` — подсказка
  `use: we config redaction.markers.*`; операции
  `mcp:enable|disable|expose|probe|call|login|logout` и `permissions:mode`
  добавлены в `BuildMenuTree` и маршрутизируются TUI через общую
  реализацию CLI-апплетов (`Options.AppletOperation`);
  `command-map-check` сверяет множества операций CLI ↔ дерево ↔ TUI;
  `CONFIG-SURFACE.tsv` помечена исторической; S3–S6 впереди.
- `TD-028` В РАБОТЕ (PLAN-0090, `D-130`): **S3** выполнен 2026-12-22 —
  проектные аналоги: общая опция `--path FILE` для `config`/`models`/`mcp`
  в CLI и TUI (включая корень/дерево: `we config --path .we/config.yaml`,
  `/config --path .we/config.yaml`), `--scope project [--project <ws>]`
  для `mcp` (включая `edit`, пути `servers.<name>.*`, дерево; `--path`
  приоритетнее `--scope`), адресация `MenuSource.mcpPath`/`MCPTargetPath`
  (`internal/config/source_branches.go`), `mcp`-операции с `--path`
  (`list/add/remove/enable/disable/expose/probe/call/login/logout`);
  `.we/permissions.yaml` — read-only (`W-REQ-14` уточнён в SPEC-W);
  тесты `internal/cmd/config_project_test.go`,
  `internal/tui/config_project_test.go`,
  `TestMenuSourceMCPPathOverrideAndProjectScope`; обновлены
  `W-TREE-CLI/TUI`, help/man/manual RU/EN, `CONFIG-INVARIANT-AUDIT.tsv`
  (S4 — гейт `make config-coverage-check` и полная пересъёмка); S4–S6
  впереди. В коммит включены правки Автора (`agents/STATUS`,
  `doc/loop-prompt.md`, D-08) и перегенерённые README `internal/idx`
  + карты `doc/ai/index` (после `c862fa4`).
- `TD-028` В РАБОТЕ (PLAN-0090, `D-130`): **S4** выполнен 2026-12-22 —
  гейт `make config-coverage-check` (в `.PHONY` и в `check`): Go-тесты
  `TestConfigCoverage*` в `internal/config`/`internal/cmd`/`internal/tui`
  + верификатор `tools/configcoverage` (общая спецификация —
  `tools/configcoverage/covspec`, whitelist строго `W-REQ-14`); перебор
  267 листьев (`BuildMenuTree` 266 + `redaction.yaml`), проектных
  аналогов `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml`
  (`--path`/`--scope project`) и всех 46 операций дерева (включая
  `mcp:enable|disable|expose|probe|call|login|logout`,
  `permissions:mode`), CLI↔TUI паритет множеств операций, TAB-цепочка
  root → лист → значение и `unset <TAB>`; живая матрица
  `CONFIG-INVARIANT-AUDIT.tsv` переснята (274 строки, все
  `PASS`/`PASS-OP`/`PASS-RO`, `W-REQ-14`-цитаты). Исправлены остатки
  S1–S3: `unsetLeafItems` читал пользовательский файл вместо
  адресованного (`/mcp --scope project unset <TAB>` теперь даёт
  экземпляры шаблонов проектного файла, литеральный шаблон
  `servers.<name>.*` закрыт — строка `mcp.yaml (project .we/mcp.yaml)`
  PASS); `/keys <action> <TAB>` предлагал имена действий вместо
  `default|disable` (тупиковая подсказка `REQ-TUI-037`). `QA-0050`
  §5a.4; остаточная находка для S5–S6: `W-TREE-TUI` перечисляет для
  `/models` CLI-only под-операции `provider|model` (TUI их не
  маршрутизирует; листья и операции дерева достижимы); S5–S6 впереди
  (`INV-CFG-002` в `TRACE`/закрытие `TD-028`).
- BUG-0076 ИСПРАВЛЕН (2026-12-22, по сообщению Автора «Я не вижу, что
  значение ctx: меняется на футере в процессе работы»): `ctx:` в футере
  TUI обновляется во время хода по `core.EventUsage` — заполненность =
  контекст последнего вызова провайдера (дельта кумулятивного usage:
  вход+выход, без суммирования по шагам; `internal/tui/tui.go`
  `liveContext`/`noteLiveUsage`/`contextFillTokens`/`contextEstimate`),
  в покое/`picker`/approval/redaction — по закоммиченной истории как
  раньше; регресс-тесты `internal/tui/footer_ctx_live_test.go`
  (`TestFooterCtxUpdatesWhileBusyFromUsageEvents`,
  `TestContextFillTokensUsesLatestCallDelta`,
  `TestFooterCtxIdleAndPromptStatesIgnoreLiveValue`; ДО фикса в worktree
  HEAD `82d1197` `ctx:` был заморожен `0.8%` → `0.8%`, ПОСЛЕ
  `0.8%` → `3.9%` → `7.0%`); SPEC `REQ-TUI-029`/`SPEC-T` §2.1.6/5.7,
  руководство RU/EN, `doc/ai/bugs/0076`; контракты/DTO ядра не менялись;
  остаточный риск: кэшированные токены (`cache_read`) в `core.Usage` не
  переносятся, итог после хода считается по истории (см. §7.3 BUG-0076).
- `TD-017` ЗАКРЫТ (2026-12-22, PLAN-0087 Фазы 3b–4; протокол
  `doc/ai/qa/0043` §9): redaction-сессия 3b — 45 прогонов `we` (5 задач ×
  3 повтора × 3 политики `send`/`mask`/`ask`) в изолированных
  `WE_AGENT_DIR`; `send` 15/15 PASS, `mask` 15/15 PASS (оверхед
  12.1±4.7 шагов / 13 467±9 595 токенов на 02–05 против 10.1±6.7 /
  11 510±6 034), `ask` 10/15 PASS, `rc=0` 8/15 (7 обрывов fail-closed:
  `PATH` 4, `USER` 3); ложные срабатывания `USER` (`@dataclass`), `GEO` (пары дробей),
  `CARD` (hex-дамп `.pyc`), backslash-`PATH`
  (экранированный код `\word\word`) заведены как BUG-0075; харнесс `scripts/bench-agents-suite.py` +=
  `--we-agent-dir`/`--we-redaction-policy`; остаток TD-018/S4 (A/B
  агента `we` с инструментом `idx` против grep-базы) выполнен — протокол
  `doc/ai/qa/0055.workspace-index.md` §9 (A 9/9, B 8/9; выигрыш в
  точности, не в шагах/трафике); PLAN-0087 ВЫПОЛНЕНО; сводка
  долга: активный 10 (ОТКРЫТ 9, В РАБОТЕ 0, ЗАБЛОКИРОВАН 1), красный флаг
  `DB-04` — ДА (`TD-024`).
- `TD-019` ЗАКРЫТ (2026-12-22, PLAN-0089 S4–S5; протокол
  `doc/ai/qa/0057.index-other-agents.md`): S4 — руководство RU/EN
  (подключение opencode/pi/codewhale + шаблон «Навигация по
  репозиторию»), шаблон `ai-rnd/templates/NAVIGATION.md` (Makefile,
  REGULATION §7.5, DOCS-INVENTORY, `templates/AGENTS.md`), разделы
  «Навигация по репозиторию» в `AGENTS.md` пилотов cterm/cnet/clear-ssh/
  xlog/aurora-ns220; S5 — adoption 3/3: pi 1 вызов (`mcp__weidx__symbol`),
  opencode 1 (`weidx.symbol`), codewhale 1 (`mcp_weidx_symbol`, после
  ошибки имени), все ответили верно `pkg/fyneterm/widget.go:294`;
  A/B (pi, 3 вопроса × 3 варианта): A (индекс+инструкция) 3/3, шаги 2,00,
  21 448 токенов; B 3/3, 2,33, 4 829; C (только инструкция, `--no-mcp`)
  0 вызовов индекса, 2/3 — с индексом меньше шагов и точнее, но больше
  токенов (схемы MCP + `AGENTS.md`; n=1, вывод, не долг); артефакты
  `build/debt/td019-live/` (не коммитятся), пользовательские MCP-конфиги
  вне git; PLAN-0089 — ВЫПОЛНЕНО; сводка долга: активный 11 (ОТКРЫТ 8,
  В РАБОТЕ 2, ЗАБЛОКИРОВАН 1), красный флаг `DB-04` — ДА (`TD-024`
  заблокирован; 11 > 3).
- Паритет с pi 1.10.0: класс C реализован, класс B закрыт как
  `out-of-scope` (`D-135`, протокол
  `doc/ai/qa/0056.parity-gaps-class-c.md`): pi-совместимые ключи
  `config.yaml` подключены к рантайму (`packages` — локальные
  пакеты-ресурсы с `package.json` `pi`-манифестом/глобами/фильтрами/
  `autoload`, нелокальные источники пропускаются с предупреждением;
  `extensions.dir`/`paths`/`sources`/`catalogs`;
  `extensions.enabled`/`disabled` вместе с `~/.we/extensions.yaml`;
  `extensions.defaultPermissions`; `paths.agentDir`/`paths.extensionDir`),
  `skills`/`prompts`/`themes` и флаги `--skill/--prompt-template/--theme/
  --no-*` работают в `we run` (общий резолвер ресурсов; ведущие
  `/template args` и `/skill:<name> args` разворачиваются в text/json/rpc;
  тема — только интерактивный TUI), skills анонсируются модели блоком
  `<available_skills>` во всех режимах при наличии `read`-инструмента
  (`disable-model-invocation` исключает), `we doctor` показывает
  разрешённые каталоги/пакеты/счётчики; `PARITY.tsv` P-038 →
  `out-of-scope`, новые P-040..P-049 (`match` 42, `out-of-scope` 7, без
  `planned`/долга); тесты `internal/config/resources_test.go`,
  `internal/resources/resources_test.go`, `internal/core/skills_catalog_test.go`,
  `internal/cmd/parity_config_resources_test.go`,
  `internal/tui/parity_resources_test.go`, `pkg/ext/state_filter_test.go`;
  гейты `go test` (config/resources/cmd/tui/core/ext), `blanklines-check`,
  `commands-check`, `command-map-check`, `docs-i18n-check`, `trace-check`,
  `confdocs-check`, `code-docrefs`, `man-check`, `readme-check`, `parity` —
  PASS.
- Зафиксирован критерий паритета с аналогами (`D-134`, 2026-12-22, ответ
  Автора на вопрос об объёме паритета): паритет — паритет возможностей
  (capability parity), а не имён команд; возможность pi, обеспеченная в
  `we` более единообразной формой (`/settings` → `/config` + команды
  файлов состояния, `/hotkeys` → `/keys list`, `/login|/logout` → `/auth`,
  `pi install` → `we install` `.we-pack`), даёт `match`; возможность,
  отсутствующая в принципе, — `planned`/`accepted`/`out-of-scope`, но не
  `match`; объявленный в схеме ключ без реализации в рантайме — дефект
  «форма без возможности». Аудит поверхности команд pi 1.10.0 —
  `doc/ai/research/0020.parity-scope-pi-commands.md` (CLI-опции 42/42,
  подкоманды, 24 встроенных TUI slash-команды, встроенные расширения,
  настройки, RPC): класс A — паритет; класс B — осознанно вне 0.0.1
  (`/share`, `/bug`, `/llama` — `D-49`; расширенные RPC — `D-108`;
  `we update` — `P-038 accepted`; npm/git-пакеты — `D-48`;
  Windows-`powershell`; `notices.*`/`cacheWarming`/`transport=websocket`/
  `compaction.modelOverrides`); класс C — найденные пробелы (мёртвые
  pi-ключи `packages`/`extensions.*`/`paths.extensionDir`;
  `skills`/`prompts`/`themes` и флаги `--skill/--prompt-template/--theme/
  --no-*` в `we run`; анонс skills в system prompt; `codemode`) — списки
  B/C на подтверждении Автора, классификация `PARITY.tsv` — после него.
  `SPEC-C` §5, `SPEC-T` §4.2 обновлены.
- Индекс рабочего пространства в `we` (2026-12-21, `TD-018` ЗАКРЫТ,
  `PLAN-0088`, `ADR-0038`/`D-127`, `REQ-IDX-001..006`/`REQ-SEC-052`/
  `AC-IDX-001` — PASS): `internal/idx` (stdlib: Go AST-объявления,
  md/txt секции, карта пакетов; JSON-кэш `schema_version` 0600/0700 вне
  git `<hash>.json`, `O_NOFOLLOW`, атомарная запись, автосвежесть по
  размеру+`mtime`+git HEAD, инкрементальная пересборка, редакция
  секретов), CLI `we idx build|check|stats|search|sym|refs|file|map|docs|mcp`
  (`--root`/`--json`/`--limit`, `--maps` → `doc/ai/index`), read-only
  инструмент агента `idx`, stdio MCP `we idx mcp` (7 инструментов, эхо
  `protocolVersion`, `isError`), строка `we doctor`; `tools/weidx`
  удалён, `make index` → `we idx build --maps`, скилы `context-index`/
  `index-search` и `AGENTS.md` переписаны, руководства RU/EN + man + FAQ;
  тесты `internal/idx` (Go+md, симлинки, секреты, права кэша, свежесть,
  git HEAD, 200 тыс. строк, MCP raw+`pkg/mcp`), `internal/cmd`,
  `internal/tools`, `internal/perm`, `internal/core`; замеры P1: сборка
  0,178 с, кэш 1,53 МиБ, p95 in-process 45,45 мс (CLI p95 51,5 мс),
  стенд 200 тыс. строк: 35 мс/126 КБ/7,96 мс, полнота 5/5; протокол
  `doc/ai/qa/0055.workspace-index.md`; остаток: A/B агента `we` выполнен
  (`doc/ai/qa/0055` §9, 2026-12-22: A 9/9 / B 8/9); пилоты P2…P5 —
  инструкции `TD-019`, `ai-rnd` — вне репозитория.

- BUG-0072/0073 ИСПРАВЛЕНЫ (2026-12-22, по вопросу Автора о `Ctrl+Enter`):
  в TUI редакторе `Ctrl+Enter` не давал новую строку (декодировался, но не
  был привязан в `tui.input.newLine`, подсказки его не упоминали, поздний
  ответ Kitty-протокола не включал протокол), а `\`+Enter из `REQ-TUI-012`
  не был реализован. Фикс: дефолт `tui.input.newLine` +
  `ctrl+enter` (`internal/config/keybindings.go:172`), подсказки/справка/
  golden/SPEC/руководства (`internal/tui/tui.go`, `pkg/i18n/i18n.go`,
  `doc/SPEC/SPEC.md` `REQ-TUI-012`, `SPEC-T` §2.1.4/§5.3, `SPEC-C`,
  `doc/manual/manual.{ru,en}.md`), `enableLateKeyProtocol`
  (`internal/tui/lifecycle.go:78-87`) + распознавание `CSI ? <flags> u`
  (`internal/tui/editor.go:1661-1666`), `backslashLineContinuation`
  (`internal/tui/editor.go:1066-1091`); регресс-тесты
  `TestDefaultNewLineBindingIncludesCtrlEnter`,
  `TestNormalizeKeyNameCtrlEnter`, `TestCtrlEnterInsertsNewline`,
  `TestBackslashEnterContinuesLine`, `TestLateKittyReplyEnablesKeyProtocol`;
  `doc/ai/bugs/0072.tui-ctrl-enter-newline.md`,
  `doc/ai/bugs/0073.tui-backslash-enter-newline.md`; чек `UI-069`.
  Внешнее ограничение: без клавиатурного протокола терминала `Ctrl+Enter`
  неотличим от `Enter`, `Alt+Enter` приходит как `ESC+CR` (новая строка),
  `Ctrl+J` работает всегда. Бриф стартового экрана и `/help` (по
  замечанию Автора «Справка вводит в заблуждение») перечисляют только
  терминально-независимые клавиши: `Enter submit, Ctrl+J newline,
  Esc clear, Ctrl+C/Ctrl+D exit` и `Ctrl+J=newline (\+Enter too)`;
  `Shift+Enter`/`Ctrl+Enter` остаются в `/hotkeys` и руководствах с
  оговоркой о клавиатурном протоколе.
- BUG-0071 ИСПРАВЛЕН (2026-12-22, по сообщению Автора): цвет
  разделительной линейки истории/футера на вкладке субагентов не
  совпадал с главным окном — разделитель наблюдения (`─ expand ─…`/
  `─ hide ─…`) и верхняя линейка панели промпта красились `footer`-токеном,
  а линейки редактора main — `rule`. Фикс: `internal/tui/tui.go`
  (`renderRawAt`) красит их `s.ruleCode()`; `SPEC.md` (`REQ-TUI-034/035`),
  `SPEC-T` §2.1.9 б/д и `ADR-0026` приведены к цвету `rule`; регресс-тест
  `TestSubagentSeparatorRuleUsesEditorRuleColor` (падает ДО, проходит
  ПОСЛЕ); tmux `UI-047` сверяет SGR разделителя с линейкой main; протокол
  не заводился; `doc/ai/bugs/0071.subagent-separator-rule-color.md`.
- BUG-0074 ИСПРАВЛЕН (2026-12-22, по скриншотам Автора 10:15:05 и
  10:17:49): строка разделителя наблюдения субагента держала остаточные
  ячейки терминала — differential-рендерер (`internal/tui/tui.go`,
  `renderRawAt`) не переписывал строки-линейки дока (forced-redraw из
  BUG-0050 покрывал только две линейки редактора). Фикс: `ruleRows []int`
  включает линейку панели промпта и разделитель наблюдения; регресс-тесты
  `TestSubagentRuleRowsRedrawnInDifferentialFrames`
  (`internal/tui/subagent_test.go`) и
  `TestSubagentSeparatorSurvivesTabIndentedThinking`
  (`internal/tui/thinking_tab_width_test.go`); источник остаточных
  ячеек — literal TAB в thinking-тексте субагента (Δ=3/7/11/15 →
  `┃` в столбцах 2/6/10/14, класс BUG-0050; снимки со сборки старше
  `9aa6044`/`be24f03`/`2c6c2ce`);
  `doc/ai/bugs/0074.subagent-rule-rows-stale-artifact.md`.
- Единый порядок метрик в футере/пикере (2026-12-22, `D-132`,
  `REQ-TUI-027/031/032`, `SPEC-T` §2.1.9, `ADR-0026` §8): `<rate>tok/s` →
  `RXtok:` → `TXtok:` → `TX:` → `RX:` → `cost:` во всех поверхностях
  (`tok/s` перед `RXtok:`); переупорядочены полный/компактный футер
  наблюдения и пикер субагентов (`internal/tui/subagent.go`); тест
  `TestMetricOrderUniformAcrossFootersAndPicker`; `go test ./...` PASS,
  tmux 59/59 PASS.
- Интерактивная обнаруживаемость TUI: остаток `DISC-12..17` закрыт
  (`TD-016`, `PLAN-0083` S1/S3, `REQ-TUI-037` — PASS): глаголы `get`/`set`
  не в грамматике и не предлагаются completion (`W-REQ-07`/`W-INV-01`),
  голые формы открывают выбор/ввод — `/config unset` (дерево сбрасываемых
  листьев, completion только листья `config.ConfigOptionKeys`), `/auth
  set|login` (выбор провайдера + скрытый ввод), `/mcp add` (имя + endpoint),
  `/mcp edit|remove` (выбор сервера), `/permissions allow|deny` (выбор
  инструмента), `/permissions revoke` (выбор правила); `Esc` отменяет без
  записи; `internal/tui/command_picker.go`, `internal/tui/config_menu.go`,
  `internal/config/source.go`; unit-тесты `discoverability_test.go`
  (падают ДО, проходят ПОСЛЕ), tmux `UI-068` 59/59 PASS; матрица
  `TUI-DISCOVERABILITY-MATRIX.tsv` `DISC-01..18` PASS; manual RU/EN, FAQ,
  SPEC-T §5.3b, TRACE/EVIDENCE; протокол `doc/ai/qa/0054`.
- Наблюдение за субагентом (TUI): `Tab`/`Shift+Tab` в read-only вкладке
  переключают вкладки (включая `main`), полный футер показывает подсказку
  `read-only  Esc:back  Tab:next  Alt+W:close`, клик по `Alt+W:close`
  закрывает завершённую вкладку (`REQ-TUI-032`/`REQ-TUI-036`, `SPEC-T`
  §2.1.9; `internal/tui/{editor,subagent,tui}.go`; тесты
  `TestSubagentObservationTabKeyHintAndMouseClose`, tmux `UI-047`/`UI-057`/
  `UI-058` 58/58 PASS; протокол `doc/ai/qa/0053`, руководство RU/EN, man,
  скил `we-tui-testing`).
- Хуки расширений `subagent_start`/`subagent_end` и короткий «пип»
  расширения `beep` (2026-12-22, `D-131`, `PLAN-0091`, `WE-0095`,
  `SPEC-D` §5.6): `Agent.subagentCall` (`internal/core/agent.go`) создаёт
  sink при `SubagentEvents != nil || ExtensionEvent != nil` и эмитит
  `subagent_start`/`subagent_end` в `Options.ExtensionEvent` (включая
  `we run` без JSON-потока; payload `agent_id`/`agent_role`/`id`/
  `parent_id`/`role`/`model`/`depth`/`status`/`step`/`max_steps`, у
  `subagent_end` — `usage`) вне `subagentEmitMu`; расширение
  `extensions/beep` 0.2.0 подписано на `agent_settled` (двойной тон,
  `beep.wav`) и `subagent_end` (один короткий тон 880 Гц 0,16 с,
  `pip.wav`, `pip_relpath`, `beep_test` `{"sound":"subagent"}`);
  установленная копия `~/.we/ext/beep` обновлена; тесты
  `TestBeepExtensionSubagentEndEvent`/`TestBeepExtensionInvokeSubagentPip`
  (`pkg/ext/beep_extension_test.go`), `TestRun_SubagentExtensionHooks`
  (`internal/core/subagent_events_test.go`),
  `TestRunSubagentExtensionEvents` (`internal/cmd/ext_events_test.go`),
  `TestAgentSettledSoundExtensionInvokesPaplay` (`internal/cmd/ext_sound_test.go`),
  `E2E-017` (`e2e/sound_test.go`, фикстура `e2e/testdata/sound-notify`:
  `subagent_end` → `pip.wav`, затем `agent_settled` → `beep.wav`);
  живой прогон с двумя субагентами и реальным `paplay` (артефакт
  `build/ext-beep-pip/`).
- `BUG-0070` ИСПРАВЛЕН (2026-12-22): инструмент Lua-расширения без
  параметров (`schema = {type="object", properties={}}`, как в
  `extensions/beep`) пропускался с warning `has invalid schema:
  schema.properties: must be an object` — мост Lua кодирует пустую
  таблицу как `[]` (`pkg/ext/lua.go`), а схема валидировалась без
  приведения. Фикс: `normalizeToolSchema` (`internal/cmd/tool_schema.go`)
  — пустой массив в позициях schema-объекта трактуется как пустой
  объект; вызовы в `parseExtTools` и в регистрации MCP-инструментов;
  `REQ-EXT-040`; регресс-тесты
  `TestRegisterExtensionEmptyTableProperties`,
  `TestRegisterMCPNormalizesEmptyArrayProperties`,
  `TestNormalizeToolSchemaEmptyTableArrays`; протокол
  `doc/ai/qa/0052.lua-empty-table-tool-schema.md`.
- `BUG-0050` / `TD-006` ЗАКРЫТЫ (2026-12-22, по указанию Автора «Сделай
  исправление вне очереди тех.долга, пока знаешь как это сделать»):
  артефакт на строке верхней линейки редактора TUI (`─` заменялся на `┃`
  или старые ячейки) — первопричина: literal `\t` в thinking-строках
  модели (`thinkingViewRows` не санитизировал; `markdown.RuneWidth('\t')=4`
  против 8-колоночных tab stop терминала → фактическая ширина строки
  `cols+Δ`, Δ=1/5/7 на скриншотах 00:01/09:25/09:20), терминальный
  auto-wrap переносил хвост (`┃`) на строку линейки, differential-рендер
  пропускал неизменённую строку; фикс — `sanitize` в `thinkingViewRows`
  (`internal/tui/transcript.go`), `fitTerminalRow` (`\t`→4 пробела + кламп
  `VisibleWidth` до `cols`) для всех строк кадра fullscreen/regular
  (`internal/tui/tui.go`, `regular.go`), принудительная перерисовка строк
  верхней/нижней линеек; регресс-тесты
  `TestThinkingTabRowDoesNotSpillOntoRuleRow` (ДО FAIL → ПОСЛЕ PASS) и
  `TestFitTerminalRowExpandsTabsAndClamps`
  (`internal/tui/thinking_tab_width_test.go`, эмулятор tab stop 8);
  `go test ./internal/tui ./pkg/markdown -count=1` PASS;
  `debt_check.py --update/--check` — структурных находок нет, ожидаемый
  красный флаг `DB-04` (`TD-024` заблокирован, active=14 > 3).
- `TD-009` ЗАКРЫТ (2026-12-21, S4 PLAN-0084; протокол
  `doc/ai/qa/0051.http-partial-outcome-live.md`): (1) `pkg/mcp/http.go`
  без суммарного `http.Client.Timeout` для SSE — заголовки
  `ResponseHeaderTimeout`, JSON-тело суммарным таймером, поток
  idle-таймаутом (`idleTimeoutReader`), тесты
  `pkg/mcp/http_timeout_test.go`; probe/doctor/ext — короткие запросы,
  без изменений; (2) частичный текст оборванного потокового хода
  сохраняется в истории (маскированно), печатается `we run` (stdout /
  JSON `message: partial`) и остаётся в транскрипте TUI (`internal/core`,
  `internal/cmd/run.go`, `internal/tui/tui.go`), регрессы
  `TestRun_ProviderErrorKeepsPartialText`,
  `TestMainRunStreamAbortKeepsPartialText`,
  `TestAbortCommitsPartialAssistantText`; (3) `Outcome` в HTML-экспорте
  (`internal/session/html.go`, `TestSessionExportHTMLIncludesOutcome`),
  `we doctor` — без изменений; (4) живой длинный прогон TUI с реальным
  провайдером `bigpc-q4/qwen4-35b-a3b`: 3 хода, `Esc`-обрыв на потоке —
  частичный текст 920 символов остался на экране и в JSONL, `run-outcome`
  `user_aborted`, следующий ход `DONE`; артефакты
  `build/debt/td009-live/`; `go test ./internal/core ./internal/cmd
  ./internal/session ./pkg/mcp -count=1` PASS.
- `BUG-0069` заведён и отложен в `TD-029` (2026-12-21, по указанию
  Автора): автоподсветка команд в рендере транскрипта TUI
  (`internal/tui/transcript.go:1052` безусловно вызывает
  `highlightHintLine` для всех строк; `internal/tui/tui.go:424-444` ищет
  `strings.Contains` без границы токена и вида элемента) красит любой
  текст — LLM, пользователь, инструменты/утилиты, сервис — включая
  подстроки путей (`foo/config/bar` → подсвечен `/config`); нормативная
  область — только `/help` и подсказки (`REQ-TUI-025`). Подтверждено
  детерминированным репро `TestRepro0069` (FAIL; артефакт
  `build/bugs/0069/repro-before.txt`, исходник
  `build/bugs/0069/repro-test.go.txt`), происхождение `b4bff65`/
  `8a1d653`; активный долг 16 (ОТКРЫТ 12, В РАБОТЕ 2, ЗАБЛОКИРОВАН 2),
  `debt_check.py --update/--check` — только существующие `DB-04`
  (16 > 3, `TD-006`/`TD-024` заблокированы).
- `TD-005`/BUG-0067 ЗАКРЫТЫ (2026-12-21): восстановлена каноническая
  грамматика `we redaction policy [ask|mask|send] [--scope user|project]`
  и `/redaction policy [ask|mask|send] [session|project|global]` (без
  аргументов — показать; глаголы `get`/`set`/`show` — код 2 с подсказкой
  канона без записи; `internal/cmd/redaction.go`,
  `internal/tui/config_menu.go`); справка, реестр TUI, manual RU+EN, FAQ,
  SPEC-D §2.4b, `REQ-TUI-037`, TRACE, `UI-061` и матрица
  обнаруживаемости приведены к канону; введён гейт `make command-map-check`
  (`internal/cmd/command_map_test.go`: деревья `W-TREE-CLI`/`W-TREE-TUI`,
  операции, `W-BIND` по Go-структурам, запрет форм, отказ `get`/`set`
  для 8 файловых команд; цель в `make check`); `go test
  ./internal/cmd ./internal/tui -count=1`, `make command-map-check`,
  `make tui-tmux-check` (58/58, обновлённый `UI-061`), `make go-check`
  (включая `e2e`/`E2E-015`) — PASS; протокол
  `doc/ai/qa/0049.command-grammar-canonical.md`; сводка долга: активный
  15 (ОТКРЫТ 11, В РАБОТЕ 2, ЗАБЛОКИРОВАН 2) на момент закрытия, 16 после
  регистрации `TD-029`; красный флаг `DB-04` — ДА
  (`TD-006`, `TD-024` заблокированы, 16 > 3).
- Зафиксирован инвариант `INV-CFG-002` (2026-12-21, `SPEC.md` §3,
  `SPEC-W` `W-REQ-13`/`W-INV-06`): все опции конфигурационных файлов MUST
  быть доступны для просмотра, записи и сброса через команды CLI и TUI
  (путь/дерево/операция) без тупиков автодополнения. Контрпример —
  `redaction.markers.*`: `/redaction markers` и `we redaction markers`
  отклоняются, TUI-автодополнение `/config redaction markers prefix`
  падает (нужен точечный путь); ручной `we config redaction.markers.prefix`
  и дерево `/config` работают. Заведены `TD-028` (ОТКРЫТ) и план
  `0090` (ЧЕРНОВИК); `INV-CFG-002` в `TRACE-MAP.tsv`/`TRACE.tsv`/
  `EVIDENCE.tsv` — `FAIL` до исправления. Аудит всех параметров
  (2026-12-21, протокол `doc/ai/qa/0050.config-invariant-audit.md`,
  матрица `doc/ai/qa/CONFIG-INVARIANT-AUDIT.tsv`, 274 строки):
  267 листьев дерева + `redaction.yaml` + проектные аналоги; прямой путь
  CLI/TUI 266/267 (`config:models`), `MenuSource.Get` 267/267, полная
  запись/сброс 240; TUI-автодополнение — тупики 148/267 (85 вложенных
  config, 62 шаблонных, 1 коллизия); `redaction.*` (9) недоступны через
  команду redaction; лист `redaction.yaml` не адресуем; проектные
  `.we/*` — CLI частично/TUI нет; TUI `/mcp` (7 операций) и
  `/permissions mode` отклоняются. Решения приняты `D-130` (2026-12-21):
  `config:models` → pi-алиас `enabledModels` (retired-hint сохранён);
  `redaction` — вариант A (ADR-0034): `redaction.*` в `config`,
  `redaction.yaml` путь/дерево/операции команды `redaction`; проектные
  `.we/config.yaml`/`.we/models.yaml`/`.we/mcp.yaml` — `--path FILE`/
  `--scope project [--project <ws>]` в CLI+TUI, `.we/permissions.yaml` —
  read-only `W-REQ-14`; TUI-операции `mcp` (7) и `permissions mode`;
  `CONFIG-SURFACE.tsv` — историческая, живая матрица
  `CONFIG-INVARIANT-AUDIT.tsv`; `SPEC-W` `W-REQ-13/14/15`; `PLAN-0090`
  — ГОТОВ К ИСПОЛНЕНИЮ.
- `BUG-0068` ИСПРАВЛЕН и `TD-010` ЗАКРЫТ (2026-12-21, ADR-0040/`D-129`):
  `TimeoutError{Op:"stream response header"}` ретраится до первых дельт
  в пределах `retry.maxRetries`/backoff/context с эскалацией бюджета
  заголовков `base → base×2 → timeout.headerMaxMs` (по умолчанию
  300000 мс = 5 мин; база — `timeout.requestMs`/`limits.llm-timeout-seconds`,
  90 с); `stream idle` и ошибки после дельт не ретраятся; добавлен ключ
  `timeout.headerMaxMs` (валидация, дерево/CLI/TUI, `confdocs`),
  per-attempt override в `internal/llm/timeout.go`, `RetryClient.HeaderMaxTimeout`
  в `internal/llm/retry.go`/`internal/cmd/limits.go`; тесты
  `TestHeaderTimeoutRetryable`, `TestNextHeaderTimeout`,
  `TestRetryClientHeaderTimeoutEscalatesAndSucceeds`,
  `TestRetryClientHeaderTimeoutCapsAndStops`,
  `TestHeaderTimeoutRetryAllProviders`, `TestTimeoutErrorNotRetryable`;
  `go test ./internal/llm ./internal/config ./internal/cmd ./internal/tui
  -count=1` и `-race ./internal/llm` PASS; обновлены `REQ-LLM-010`,
  `doc/manual/manual.{ru,en}.md`, `TRACE-MAP.tsv`/`TRACE.tsv`,
  `EVIDENCE.tsv`, `CONFIG-SURFACE.tsv`, `doc/ai/qa/0048.llm-header-timeout-escalation.md`,
  `AGENT-LOG.md`; артефакты `build/bugs/0068/`; push не выполнялся (`D-07`).
- `TD-011` ЗАКРЫТ (2026-12-21): редактор TUI приведён к pi — word-aware
  мягкий перенос (`editorWrapLine`: разрыв по последнему пробелу перед
  словом, между CJK-рунами, принудительный для слов длиннее ширины) и
  ширина `cols-1` (79 на 80 колонках, колонка резервируется под курсор,
  виртуальная пустая строка снята); unit `TestEditorVisualRowsWordWrap`
  (сверено с pi `wordWrapLine`), `TestEditorWrapWidthReservesCursorColumn`,
  `TestSoftWrapWordAwareUpDown`, tmux `UI-067` (обновлены `UI-003`/`UI-041`,
  `make tui-tmux-check` — 58/58 PASS); `SPEC-T` §2.1.4, протокол
  `doc/ai/qa/0047.editor-word-wrap.md`, журнал BUG-0117 §12.
- `TD-012` ЗАКРЫТ (2026-12-21): tmux-чеки `UI-065` (окно прокрутки
  редактора: 25 строк через `Ctrl+J`, 19 видимых строк `line8..line25` +
  пустая строка `\n`, курсор `(0,bottom-1)`) и `UI-066` (ответ мастера
  `/models add` не попадает в историю; после отмены `Up` оставляет
  редактор пустым); `scripts/tui-tmux-test.py` — 57/57 PASS
  (`build/tui-tmux/report.json`); `doc/ai/qa/TUI-CHECKS.tsv`,
  `.agents/skills/we-tui-testing/SKILL.md` (`UI-001..066`),
  `doc/ai/qa/0001.tui-pi-parity.md`, журналы BUG-0118 §12 / BUG-0056 §12.
- `TD-007` ЗАКРЫТ (2026-12-21): валидация вложенных типов JSON Schema
  инструментов расширений/MCP при загрузке — `validateToolSchema`
  (`internal/cmd/tool_schema.go`; корневой `type: object`, рекурсивные
  `properties`/`required`/`items`/`additionalProperties`/`anyOf`/`allOf`/
  `oneOf`/`not`/`$defs`/`definitions`/`enum`), вызовы в
  `internal/cmd/ext_runtime.go` и `internal/cmd/mcp_runtime.go`; невалидный
  инструмент пропускается с предупреждением, валидные инструменты того же
  расширения/сервера регистрируются; unit `TestValidateToolSchemaValid`/
  `TestValidateToolSchemaInvalid`, интеграционные
  `TestRegisterExtensionRejectsInvalidToolSchema`/
  `TestRegisterMCPRejectsInvalidToolSchema`; `PARITY.tsv` `P-015` — `match`;
  `go test ./internal/cmd ./pkg/ext ./pkg/mcp ./internal/llm ./internal/tools`
  и `make blanklines-check` PASS; сводка долга: активный 18 (ОТКРЫТ 13,
  В РАБОТЕ 3, ЗАБЛОКИРОВАН 2), закрыто 9, красный флаг `DB-04` — ДА
  (18 > 3; `TD-006`, `TD-024`).
- Закрыты `TD-008`, `TD-015`, `TD-022`, `TD-025` (2026-12-21): лимит 100
  для TUI-истории (`recordHistory` → `cliui.DefaultHistoryLimit`, unit
  `TestEditorHistoryLimit` ДО FAIL → ПОСЛЕ PASS, tmux `UI-064`, 55/55 PASS),
  кэш обёрнутого транскрипта (TD-015, коммит `579dba6`), AUDIT-0076
  воспроизведён и закрыт (TD-022, §10), статус AUDIT-0072 актуализирован
  («ЗАКРЫТО 2026-12-21» + «ИСТОРИЧЕСКИЙ СНИМОК», TD-025); сводка долга:
  активный 19 (ОТКРЫТ 14, В РАБОТЕ 3, ЗАБЛОКИРОВАН 2), закрыто 8,
  красный флаг `DB-04` — ДА (19 > 3; `TD-006`, `TD-024`); структура/поля/
  сводка `debt-check` — без находок; `make scaffold-check`,
  `blanklines-check`, `confdocs-check`, `code-docrefs`, `go test
  ./internal/tui ./internal/cliui` PASS; `.agents/skills/we-tui-testing`
  обновлён (`UI-001..064`); журнал — `AGENT-LOG.md`, лог гейта —
  `build/debt/2026-12-21-check.log`.
- `BUG-0016 §9`/`TD-015`/`AUDIT-0076` ЗАКРЫТЫ (2026-12-21, коммит
  `fix(tui): cache transcript render for long sessions`): высокий CPU
  длинных TUI-сессий (~50%) устранён кэшем обёрнутого транскрипта по
  ширине (`transcriptRenderData`/`transcriptRenderSignature` в
  `internal/tui/transcript.go`, `transcriptCache` в `internal/tui/tui.go`):
  `buildTranscriptData` больше не пересобирает и не переносит
  (`markdown.Wrap`) весь транскрипт на каждом кадре спиннера/потока/до 3
  раз за `renderRawAt`; инвалидация по версии мутаций элементов
  (`appendElement`/`appendToolElement`/`updateToolElement`/`ensureElements`)
  и параметрам вида (тема, цвета, output/thinking/tools, expanded,
  revealed, язык); живые `streamSegments` оборачиваются отдельно поверх
  кэша. Регресс: `internal/tui/transcript_cache_test.go`
  (`TestTranscriptRenderCacheAvoidsFullRewrap`,
  `TestTranscriptRenderCacheInvalidatesOnMutations`); синтетический замер
  100 кадров (900 элементов): 2,44 с → 0,04 с wall (3,72 с → 0,03 с
  CPU-сэмплов), артефакты `build/bugs/0016/`; протокол
  `doc/ai/qa/0046.tui-transcript-cache.md`; `go test ./internal/tui
  ./pkg/markdown -race -count=1`, `make blanklines-check` PASS; полный
  `go test ./...` — все пакеты PASS, кроме `e2e`/`E2E-015`/`UI-064`
  (незавершённые правки параллельной сессии BUG-0066); push не
  выполнялся (`D-07`).
- Технический долг по факту (2026-12-21, по указанию Автора «Оформи ВСЕ
  недоделанные плана, баги, исследования, аудиты как технический долг по
  факту»): в `doc/ai/debt/TECH-DEBT.md` заведены `TD-005..TD-027`
  (23 активных: 17 ОТКРЫТ, 3 В РАБОТЕ, 3 ЗАБЛОКИРОВАН; 4 ранее закрытых):
  BUG-0067 (P1, В РАБОТЕ) и BUG-0050 (P2, ЗАБЛОКИРОВАН — нужно репро на
  стенде Автора), остатки BUG-0065/0066/0046/0055/0054/0037/0038/0056/0059/
  0040/0016, PLAN-0083/0087 (В РАБОТЕ), 0088/0089 (P1, ОТКРЫТ) и остатки
  0084 S4/0078/0079, AUDIT-0076 (ЗАБЛОКИРОВАН) / 0072 (статус устарел) /
  внутренний AUDIT-2026-12 (SAFE-GO ratchet 56 error-находок; внешний аудит
  и квартальный повтор — ЗАБЛОКИРОВАН решением Автора), исследования
  0012 §8 и 0005 §6; сводка пересчитана `debt_check.py --update`, красный
  флаг `DB-04` — ДА (активный долг 23 > 3, 3 заблокированных; закрытие
  поэтапно по FIFO), структура/поля/сводка — без находок; `TODO.md` очищен
  от закрытых пунктов и ссылается на `TD-016/TD-018/TD-019`; журнал —
  `AGENT-LOG.md`, лог гейта — `build/debt/2026-12-21-check.log`.
- `BUG-0063` (остаток, 2026-12-21): keyword-присваивания `PASSWORD`/`SECRET`/
  `LOGIN` не срабатывают на выражениях кода (`pwd = getcwd()`,
  `password = os.environ["X"]`, `pwd=$PWD`, `:=` Go) —
  `validCodeExpressionContext` (`internal/redact/patterns.go`); кавычки-
  литералы и обычные литералы остаются кандидатами; `REQ-SEC-044`,
  `SPEC-C` §4.0a, ADR-0037 §2.6; тесты
  `internal/redact/false_positive_test.go`
  (`Test_CodeAssignmentNotPassword`/`Test_PasswordLiteralStillDetected`),
  `internal/core/redaction_ask_test.go`
  (`TestRunRedactionAskIgnoresCodeAssignment`); `make check` PASS.
- `BUG-0060/0061/0062/0063` ИСПРАВЛЕНЫ (2026-12-21; ADR-0037, `D-126`,
  протокол `doc/ai/qa/0045.redaction-observability.md`): `we redaction
  status`/`/redaction status` показывают `redaction: enabled`,
  `effective-policy` и `effective-source: user|project|session`
  (`config.EffectiveRedactionPolicySource`, BUG-0061); неинтерактивный
  `ask` без approver'а — явная ошибка `core.ErrRedactionNoApprover` с
  типами кандидатов и подсказкой `--redaction-policy mask|send` (не
  «cancelled by user»), провайдер не вызывается; `we run
  --redaction-policy ask|mask|send` переопределяет политику только на
  запуск (не persist, `send` — предупреждение, неверное значение — код 2)
  (BUG-0060); `validNumericContext` отклоняет digit-run в дробных/
  экспоненциальных/hex-литералах до Luhn (CARD/INN/BANK, BUG-0062);
  `RedactionCandidateSummary.Previews` + `redact.PreviewValue` +
  `core.FormatRedactionCandidate` показывают маскированные превью
  кандидатов в меню `ask` CLI/TUI/RPC (`redaction_ask` — `previews`) без
  сырых значений (BUG-0063); `REQ-SEC-044/050/051`, `AC-SEC-06`,
  `SPEC-C` §4.0a, `SPEC-D` §2.2/§2.4b, `SPEC-T` §5.3a; тесты
  `internal/redact/{false_positive,preview}_test.go`,
  `internal/config/redaction_policy_test.go`,
  `internal/core/redaction_ask_test.go`,
  `internal/cmd/{redaction_policy,redaction_run_policy,redaction_approver}_test.go`,
  `internal/tui/redaction_prompt_test.go`; `make check` PASS (54 tmux).
- `BUG-0066` ИСПРАВЛЕН (2026-12-21): история ввода редактора разделена на
  две независимые ветви — запросы к LLM/агенту и `/`-команды
  (`internal/tui/editor.go`: `historyStream`/`cmdHist`, `internal/cliui`:
  `LineHistory`/`SplitHistory` в line-режиме); `Up/Down` листают ветвь по
  текущему вводу редактора без смешения, модальные ответы не пишутся ни в
  одну ветвь; `REQ-TUI-012`, `SPEC-T` §2.1.4/§3.1, `SPEC-C` §3; тесты
  `internal/tui/input_history_split_test.go`,
  `internal/cliui/split_history_test.go`, протокол
  `doc/ai/qa/0044.editor-history-split.md`; `make cli-pty-check`,
  `make tui-pty-check`, `make tui-tmux-check` PASS; `make check` — все
  гейты PASS, кроме `internal/redact` (чужие незакоммиченные правки
  BUG-0062).
- `BUG-0065` ИСПРАВЛЕН (2026-12-21): схемы инструментов нормализуются на
  границе `internal/llm` в корректный JSON Schema object во всех 4 провайдерах
  и в обоих путях (`internal/llm/tools_schemas.go`), `REQ-LLM-017`;
  тесты `internal/llm/tools_schemas*_test.go`, протокол
  `doc/ai/qa/0083.tool-schema-properties.md`; `make check` PASS.
- Инициализирован репозиторий we, подключён `origin`
  `git@github.com:azorg/we.git` поверх начального коммита `Initial commit`.
- Взят каркас `ai-rnd` (сценарий C, greenfield): `AGENTS.md`,
  `doc/CODING-STANDARD.md`, `doc/ai/`, `agents/`, `scripts/`, `.githooks/`,
  `pkg/EXTERNAL.md`, `doc/release/`, лицензия MIT.
- `doc/CODING-STANDARD.md` адаптирован: комментарии/go doc — English;
  пользовательская документация — RU+EN (i18n); рабочие документы — RU.
- Написана `IDEA.md` (информативный замысел) по шаблону ai-rnd:
  - принципы `I-01..I-16` (лёгкость/Go/CGO=0, SPEC-first, паритет с
    pi/opencode, расширения prompt/MCP/skill + Go/Lua/Python, YAML/JSON,
    облако+локально, субагенты/оркестрация, RU/EN i18n, CLI+TUI, полная
    ИИ-разработка, безопасность, заимствование с указанием, наблюдаемость,
    кросс-платформенность);
  - достаточность для SPEC, оценка эффективности с фактами (pi 1.10.0:
    103 663 строк кода; opencode v2.4.6: бинарь 261 МБ без исходников),
    альтернативы, ограничения, риски, история, карта `idea:spec-map`.
- Заведены `README.md` (RU), `README.en.md` (EN), `Makefile`,
  `scripts/check-scaffold.sh`, `TODO.md`, `PLAN.md`, `AGENT-LOG.md`.
- Версия продукта — `0.0.1` из `VERSION.txt`; IDEA.md/IDEA.pdf/SPEC
  используют версию `we`, а не `ai-rnd` (`tools/build_idea_pdf.py` берёт её
  из `VERSION.txt`; проверка в `scripts/check-scaffold.sh`).
- Решения владельца: `D-01` имя/команда `we` / We Extend; `D-02` Go,
  static `CGO_ENABLED=0`, stdlib-first; `D-03` YAML/JSON + TUI-мастер;
  `D-04` расширения Go/Lua/Python + prompt/MCP/skill, документация RU/EN;
  `D-05` единая версия `0.0.1` до первой пригодной к эксплуатации
  сборки, затем self-hosting (разработка ведётся самим `we`);
  `D-06` `we` — публичный пилот `ai-rnd`; вторичная миссия — по мере
  работы совершенствовать `ai-rnd` (правила/шаблоны/гейты/инструменты)
  отдельными изменениями/отчётами.

## SPEC 0.0.1 и архитектура (2026-12-19)

- Создана первая SPEC (`doc/SPEC/SPEC.md`, приложения A–U, включая
  `SPEC-T` — TUI-паритет pi), план `doc/ai/plans/0001.*`, анализ
  аналогов/архитектур `doc/ai/research/0001..0002`.
- Архитектура: `doc/ARCHITECTURE.md` (Go-пакеты/потоки/границы), ADR
  `doc/ai/adr/0001..0006`; SPEC — только требования (`D-17`).
- Решения/требования: `D-11` язык (код/сообщения English; SPEC русский, EN
  отложен), `D-12` xlog/yconf (+ утилиты cterm), `D-13` xterm-слой CLI/REPL,
  `D-14` идея CLI-апплетов cnet, `D-15/D-16` TUI уровня pi/нескромное
  повторение pi, `D-18` zero-config (установка — копирование `we` в PATH).
- Первый исполняемый каркас: пакет `version` (`github.com/azorg/we/version`,
  cterm-style), `cmd/we` + `internal/cmd` (диспетчер CLI-апплетов, `--help`/
  `--version`, команды `version`/`help`, коды 0/2, IO-потоки, тесты);
  `make build` → `bin/we` (1.6M), zero-config запуск проверен.
- Проверки: `make check` (scripts/scaffold/versions/links/idea-check/go test/
  check-external) — PASS; `plan_check.py` — PASS; IDEA.pdf пересобран.


- Первый рабочий вертикальный срез LLM: `internal/llm` (OpenCode Go
  Anthropic-compatible client: `x-api-key`, `x-opencode-session`, разбор
  text/thinking, ошибки без секретов) и `internal/cmd/run` (`we run`/`-p`,
  `--provider/--model/--base-url/--api-key/--max-tokens`); живой smoke
  opencode.ai (`deepseek-v4.1-flash`, «привет») — ответ получен, код 0.
- `make build` → `bin/we` (~6.4M); `make check` PASS; README пакетов
  обновлены (`make readme`).

- Агентный цикл: `internal/tools` (read/write/edit/bash/grep/find/ls) +
  `internal/core` (tool_use/tool_result, permissions, AGENTS.md-контекст);
  `we run/-p` работает как tool-using агент; live smoke opencode.ai:
  «привет» и сценарий read note.txt → write result.txt — PASS.

- Self-hosting smoke (live): `we run --auto` в temp-каталоге создал и
  запустил `main.go` (`fmt.Println("привет")`) — вывод `привет`, rc=0;
  read/write/bash-инструменты работают через агентный цикл.

- Ядро UI-agnostic (`ADR-0007`/`D-19`): `core.Run` возвращает
  `Result{Text,Messages}` и события `OnEvent`; сессии — `internal/session`
  (JSONL, `WE_SESSION_DIR`), CLI `run` сохраняет/продолжает сессии
  (`-c/--continue`, `--session`, `--no-session`). Будущие web/Fyne-GUI
  используют то же ядро; Fyne только в отдельном GUI-бинаре.

- Zero-config конфигурация/auth (`D-18`, `D-12`): `internal/config`
  (yconf YAML/JSON + комментарии, env `WE_*`, `auth.json` 0600),
  `internal/log` (xlog); CLI `we config ...`, `we auth ...`, top-level
  `--genconf*`/`--mkconf`/`--updateconf`/`--backup`/`--no-comments`/
  `--showconf`/`--reset`/`--agent-dir`; `we run` читает конфиг и auth.

- Спецификация мульти-провайдеров/моделей (`ADR-0008`/`D-20`): без
  жёсткого лимита числа моделей (приёмка ≥4 API × ≥16 моделей), разные
  API, CLI и TUI-мастер эквивалентны, субагенты наследуют текущую модель
  или используют заданную. Реализация — `TODO WE-0008`.

- Git-flow (`D-21`): текст коммитов — English/ASCII, проверка в
  `commit-msg`; история `main`/`develop` переписана (merge-сообщения
  английские), граф/петли сохранены.

- Мульти-провайдерная конфигурация/модели (`WE-0008` / PLAN-0002):
  `internal/config` (`providers`/`models`/`default-model`,
  `provider/model[:thinking]`, валидация, legacy-миграция, `Resolve`,
  `ListModels`, `ResolveAPIKey`, `Service`/`Wizard`), `internal/llm`
  (фабрика и адаптеры anthropic-messages / openai-completions /
  google-generative-ai / ollama), CLI `we config provider|model|wizard`,
  `we models`, выбор модели в `we run`; тесты ≥4 API × 16 моделей и
  mock-адаптеров PASS. Осталось: TUI-мастер (в `WE-0007`) и выбор модели
  субагентами.

- Директива Автора (`D-22`): справка CLI разделена на краткую
  (`-h`/`--h`, flag-стиль) и полную (`-help`/`--help`/`help`,
  английский, с описанием/env/флагами/примерами), man-страницы RU+EN;
  внесено в SPEC (`REQ-CLI-005`, `AC-CLI-04`), реализация — `WE-0009`.

- Справка CLI по `D-22` (PLAN-0003): краткая (`-h`/`--h`) и полная
  (`-help`/`--help`/`help`) для `we` и подкоманд, man-страницы RU+EN
  (`doc/man/we.1`, `doc/man/we.ru.1`), `make man-check` в `make check`,
  man в `make docs`; тесты справки PASS.

- Безопасность/права (`WE-0010`, PLAN-0004): `I-19`, `D-23/D-24`,
  `ADR-0009`, `RS-0003`; `internal/tools/guard.go` (symlink,
  protected/secret paths, su/sudo/деструктивные/сеть/env/полный invocation),
  `internal/perm` (единый сервис, `~/.we/permissions.json` 0600,
  проектный `.we/` только deny/ask), `internal/core` (default `chat`,
  fail-closed, rules/approver once/session/project/deny), CLI
  `we permissions`; `--full-access/--yolo/--auto`.
- Маскирование данных (`WE-0011`, PLAN-0005): `I-20`, `D-25`,
  `ADR-0010`, `RS-0004`; `internal/redact` (secret/PII/absolute
  path/теги, default-on), интеграция в `core`/`run`, маскированные
  сессии; тесты round-trip/границы PASS.
- Телеметрия отсутствует полностью (`IDEA` `I-13`, `REQ-SEC-025`) —
  без opt-in/сбора/отправки.

- Первый срез TUI (`WE-0007`, PLAN-0006): `internal/tui` (raw stdlib
  termios + line-режим), `/permissions`, `/mode`, `/full-access`, `/model`,
  `/redaction`, подтверждения once/session/project/deny, `we tui` =
  no-args на TTY; `we redaction status|preview|on|off`; тесты PASS.

- YAML по умолчанию для всех файлов конфигурации (`D-26`, PLAN-0007):
  `config.yaml`, `auth.yaml`, `permissions.yaml`, проектные `.we/*.yaml`,
  а также специфицированные `mcp.yaml`/`trust.yaml`/`keybindings.yaml`;
  JSON (`config.json`, `auth.json`, `permissions.json`, ...) — второй
  вариант/legacy с сохранением формата; код и тесты auth/permissions;
  `pkg/EXTERNAL.md` обновлён.

- Управление конфигурацией/темы (`WE-0013`, PLAN-0008): `D-27`,
  `REQ-CFG-009/010`, `REQ-TUI-004/005`; CLI `we config get/set/unset/
  theme`; TUI `theme` (13 встроенных + пользовательские YAML/JSON темы),
  SGR-окраска, `/theme`, `/settings`, `/reload`; `CODING-STANDARD.md`
  перенесён в `doc/`; добавлены `FEATURES.md`/`FEATURES.pdf` (`D-28`,
  `REQ-DOC-030`, `make features-pdf`, `FEATURES-SHA256`).
- Остатки PLAN-0008: полное меню/все секции, `make confdocs-check`,
  PTY/снимки тем, i18n.

- Релизные команды (`WE-0014`, PLAN-0009): `we session`
  list/show/export/import/delete/fork/rename; `we doctor` (безопасная
  диагностика, JSON, probes, --strict); тесты PASS.

- ОС-песочница (`WE-0015`, PLAN-0010): Linux bubblewrap для strict
  shell-команд (workspace-write, read-only root, masked secrets/agent-dir,
  network unshared), `we doctor` → `sandbox`, тесты PASS; Seatbelt/Windows —
  далее.

- Платформы (`D-29`, PLAN-0011, WE-0016): Linux (любой современный
  дистрибутив, без списков в доках); Windows — `build-windows` + Wine
  smoke (SKIP без wine); macOS — планы; README: ПО для сборки.

- Исправлены и оформлены дефекты TUI: `0001` скрытый курсор
  (`29f9d44`), `0002` отсутствие перерисовки при resize/SIGWINCH
  (`67adde1`); регресс-тесты `TestRawRenderShowsCursorAtEditor`,
  `TestRenderRawAdaptsToResize` PASS.

- Паритет TUI/model split (`D-30`, PLAN-0012): `models.yaml` (JSON второй)
  с миграцией; keybindings-файл + меню `/settings`; SGR mouse; редактор
  pi-клавиши, история, автодополнение, сессии, `/hotkeys`, футер.

- TUI-раскладка: без постоянного заголовка версии; 2-строчный футер
  (каталог/git/модель/режим/thinking/сессия/контекст/токены/стоимость/
  правила/mouse/тема), `core.Usage`, тесты PASS.

- TUI: асинхронный LLM-статус (`working`, спиннер/время/bytes/токены,
  очередь, Esc-abort), интерактивный выбор модели `/model`; тесты PASS.

- Публичные пакеты `pkg/markdown`/`pkg/diff` (PLAN-0013): markdown/diff
  рендер для TUI, ANSI-safe ширина/обрезка, санитизация; тесты PASS.

- MCP-конфигурация (`pkg/mcp`, PLAN-0014): `mcp.yaml`/`.we` overlay, CLI
  `we mcp list|add|remove|enable|disable|expose|login|logout`; транспорт/
  OAuth — далее.

- Паритет (`WE-0002`, PLAN-0015): `doc/ai/quality/PARITY.tsv` (38 строк)
  и `make parity` в `make check`; дифференциальные живые прогоны — далее.

- TUI-очереди steering/follow-up + dequeue + `/search` (PLAN-0016);
  keybindings/hotkeys обновлены; тесты PASS.

- Wine-дым отключён по умолчанию (`D-31`): `make check`/`go test`
  только Linux; дым — явная цель `make wine-smoke`/`WE_WINE_SMOKE=1`.

- Каркас расширений (`pkg/ext`, PLAN-0017): манифест/валидация/скаффолд
  для prompt/skill/lua/go/python/mcp, `we ext new|lint|list|test`; рантаймы/
  pack/пилот — далее.

- Упаковка расширений (PLAN-0018): `.we-pack` Pack/Install,
  checksum/traversal/secret-защиты, `we ext pack/install --yes`; тесты PASS.

- Skills/prompt discovery в `pkg/ext` и TUI `/skill:<name>`/`/<template>`
  (PLAN-0019); `/reload`; тесты PASS.

- Перенос длинных строк TUI/CLI (PLAN-0020, `D-32`): `pkg/markdown.Wrap`,
  transcript/help/footer wrap, CLI help wrap 80; подписи «pi-compatible»
  убраны из UI.

- Субагенты (`internal/agent`, PLAN-0021): роли `agents/*.md`, выбор
  модели explicit/role/parent/default, tool `agent` в core, runner в
  run/TUI; параллельная оркестрация/сессии субагентов — далее.

- `/compact` и `pkg/compaction` (PLAN-0022): локальное сжатие с архивом
  полной истории; тесты PASS.

- TUI `/wizard` (PLAN-0023): мастер провайдера/модели/credential через
  `config.Service`, credential без эха/логирования, live reload; тесты PASS.

- Проектное доверие (`pkg/trust`, PLAN-0024): `trust.yaml`/JSON, `we trust`,
  TUI `/trust`; gating проектных `.we/` ресурсов — следующий шаг.

- MCP stdio-клиент (`pkg/mcp`, PLAN-0025): initialize/list/call, `we mcp
  probe`; HTTP/OAuth/инструменты в ядре — далее.

- PTY-смоук TUI (`scripts/tui-pty-test.py`, `make tui-pty-check` в
  `make check`); BUG-0003 (picker cursor panic) закрыт.

- `we run --mode json` (PLAN-0027): JSONL-события, тесты; `--mode rpc` —
  далее.

- `we run --mode json` и `--mode rpc` (PLAN-0027/0028): JSONL-события и
  RPC-команды stdin/stdout, тесты; расширенные RPC-команды — OPEN.

- Процессные расширения (`pkg/ext` RuntimeClient, PLAN-0029): Go/Python
  JSON-RPC stdio; Lua (зависимость), песочница прав и интеграция в ядро —
  далее.

- MCP-инструменты в ядре (PLAN-0030): stdio/direct `mcp__…` tools в
  `run`/TUI, trust-гейт проектного `mcp.yaml`, `--no-mcp`; HTTP/OAuth/
  deferred — далее.

- Trust-гейт проектных skills/prompts в TUI (PLAN-0031).

- Стриминг Anthropic/OpenAI (PLAN-0032): SSE, redaction StreamDecoder,
  core deltas, JSONL `message_update`, TUI preview; Google/Ollama — далее.

- Стриминг всех 4 адаптеров (PLAN-0032): Anthropic/OpenAI SSE + Google
  SSE + Ollama NDJSON; redaction StreamDecoder; TUI/JSONL/RPC события.

- Trust-гейт AGENTS.md/CLAUDE.md и проектных ролей + `--no-context-files`
  (PLAN-0033).

- MCP-диагностика в `we doctor` (`--probe-mcp`, PLAN-0034).

- TUI сессии: подключён файловый store, `--session-dir`/`--no-session`
  (PLAN-0035).

- `we run @files` и stdin-промпт (PLAN-0036).

- `--system-prompt`/`--append-system-prompt` (PLAN-0037).

- Фильтры инструментов `--tools`/`--exclude-tools`/`--no-tools`/
  `--no-builtin-tools` (PLAN-0038).

- HTML-экспорт сессий и нормализация content blocks (PLAN-0039).

- TUI-паритет с pi (PLAN-0040): pi-лейаут, word-wrap, редактор/курсор,
  живое autocomplete `/`/`@`, скроллбар `│`/`┃`; BUG-0004–0007.
- TUI-тестирование (PLAN-0041): `scripts/tui-tmux-test.py`, реестр
  `TUI-CHECKS.tsv`, SKILL `.agents/skills/we-tui-testing`, `make
  tui-tmux-check` в `make check`, протокол `doc/ai/qa/0001.tui-pi-parity.md`.

- E2E-матрица (PLAN-0042, D-43): `e2e/`, 16 сценариев, `E2E-MATRIX.tsv`,
  `make e2e-matrix-check`, `0002.e2e-protocol.md`; 16/16 PASS.
- Стоимость LLM/энергии, тема `pi`, `~` в футере, directory-права
  (PLAN-0043, D-44..D-47); tmux 12/12.

- TUI-остатки (PLAN-0044): jump-to-latest, regular mode, undo/redo,
  RuneWidth/контраст, golden-снимки, mock streaming/queue; tmux 15/15.

- Retry LLM `RetryClient` (PLAN-0045, D-41).

- Thinking payload провайдерам и `--thinking` (PLAN-0046, D-39).

- Состояние расширений: `extensions.yaml`, `ext enable/disable/uninstall` (PLAN-0047, D-37).

- Lua-рантайм `pkg/ext` (gopher-lua, PLAN-0048, D-33).

## Анализ TUI pi и SPEC-T (2026-12-19)

- Проведён глубокий разбор TUI pi 1.10.0 по исходникам
  (`@earendil-works/pi-tui`, `@earendil-works/pi-coding-agent`, docs) и
  live-прогонам в tmux 80x24 (изолированные HOME/agent, PI_OFFLINE,
  mock OpenAI/SSE, `PI_TUI_WRITE_LOG`): компонентный рендер, differential/
  synchronized output, два рендерера, документ+док, редактор/
  autocomplete, очереди/pending-зона, встроенные Working/Retry/Compact,
  селекторы/settings/trust, footer/header, семантические токены и запрос
  палитры, content-компоненты, UI-API расширений. Отчёт:
  `doc/ai/research/0005.pi-tui-deep-analysis.md`, артефакты
  `build/pi-tui-probe/` (в git не входят).
- SPEC: добавлены `REQ-TUI-011..018` (`SPEC.md`), расширена `SPEC-T`
  (факты pi/осознанные отличия, клавиши, slash-команды с пометкой
  pi-native/we, потоки, очереди/статусы, селекторы/trust, настройки,
  темы/токены, UI-API, приёмка), синхронизированы `SPEC-D/G/H/Q/I`
  (`OPEN-16/17`), `TODO` (WE-0007), `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`).

## Синхронизация SKILL и гейт дрейфа (2026-12-19)

- BUG-0008: `.agents/skills/we-tui-testing/SKILL.md` синхронизирован
  с `REQ-TUI-001..018` (минимум проверок для `REQ-TUI-011..018`);
  `scripts/check-scaffold.sh` проверяет покрытие диапазонов `REQ-TUI`
  (SPEC) и `UI` (`TUI-CHECKS.tsv`) в SKILL; `make check` PASS.

## Проверки

На 2026-12-19 (SPEC 0.0.1/архитектура):

```bash
make check        # PASS: scripts/scaffold/links/versions/idea-check
make idea-pdf     # IDEA.pdf с IDEA-SHA256 (0.0.1)
python3 ../ai-rnd/tools/plan_check.py --check --since 1 --root .  # PASS
```

- Go-кода ещё нет: `go-check` честно печатает SKIP; живые LLM/расширения/
  TUI-прогоны не выполнялись (нет реализации).
- `idea-check`: principles=18, mapped=18 — PASS.
- Ссылок на закрытые/внешние пути и домашние каталоги в публичном дереве
  нет (проверка grep).
- 2026-12-19 анализ TUI pi/SPEC-T: `make check` PASS (вкл. `idea-check`,
  tmux-паритет 15/15, `go test ./...`).

## Открыто / следующий шаг

1. `doc/SPEC/SPEC.md` — нормативное ядро MVP (INV/REQ/AC) из `IDEA.md`:
   CLI/команды/паритет с pi/opencode, конфигурация+мастер, провайдеры
   облако/локально, расширения prompt/MCP/skill/Go/Lua/Python, сессии,
   субагенты/оркестрация, RU/EN-документация, безопасность, сборка.
   Версия SPEC — `0.0.1` (как `VERSION.txt`/IDEA).
2. Приложения SPEC (A–U) по мере необходимости; первый вертикальный срез.
3. Матрица паритета с pi/opencode и дифференциальный гейт.
4. Пилот «расширение с одного промпта» (RU/EN, Go/Lua/Python/prompt/MCP).
5. Довести `0.0.1` до первой рабочей сборки, пригодной для эксплуатации;
   после неё — self-hosting: разработка `we` ведётся самим `we` (`D-05`).
6. Вторичная миссия (`D-06`): обобщаемые уроки/шаблоны/гейты/инструменты
   передавать в `ai-rnd` отдельными изменениями/отчётами
   (включая отчёт пилота в `ai-rnd/pilot/`); не оставлять только в `we`.
7. Решить открытые вопросы §7 IDEA (протокол Go/Python-расширений,
   SQLite в MVP, перечень провайдеров MVP, объём TUI, права расширений).

## Остатки/диспозиция

- Техдолг: открытого нет (каркас без кода).
- Закрытых дефектов/аудитов нет.

## Сессия 2026-12-19: анализ SPEC, планы и продвижение этапа 2–3

- Проведён аудит соответствия SPEC → `doc/ai/audit/0049.spec-compliance-gap.md`;
  заведены PLAN-0050..0057`, техдолг `doc/ai/debt/TECH-DEBT.md`
  (`TD-001..003`, `make debt-check`), обновлены `TODO`/`plans/README`.
- Реализовано и проверено (каждый атомарный коммит в `develop`, без push):
  default-промпт `we <prompt>` и `--list-models`; `we config edit`;
  `we auth login/check/print-api-key/print-bearer-token`; TUI-режимы
  скроллбара `auto/always/hidden` (`UI-016`); `double-escape-action` и
  Ctrl+C 500мс (`UI-017`); MCP Streamable HTTP (JSON/SSE/session/headers);
  Lua-инструменты расширений в `run/TUI`; проектный overlay конфигурации
  `D-34` (`LoadWorkspace`, narrowing `permission-mode`/`redaction`,
  `--approve/-a`, `--no-approve/-na`); глобальный `--agent-dir`.
- Проверки: `make check` PASS, `go test ./...` PASS, tmux 17/17,
  `debt-check` active=3 findings=0.
- Остаётся: см. PLAN-0050–0057 / `TODO` (этап 3 расширения, TUI
  `REQ-TUI-011..018`, i18n/документация RU/EN, приёмка 0.0.1).

## Сессия 2026-12-19: эмблема и ASCII-приветствие

- Утверждена эмблема (`D-52`): `icon/we-ascii.ans`/`icon/we-ascii.txt`
  (блочный `WE` + `We Extend the commons`, без звезды; зелёный/красный/
  кремовый, ESC 256 цветов) и `icon/we-icon.svg` (круговое кольцо
  кооперации). Остальные варианты удалены; в `icon/` — единственный набор.
- Баннер вынесен в пакет `version` (`Banner(colors bool) []string`),
  покрыт `Test_Banner_*`; стартовое приветствие TUI (`startupWelcomeLines`)
  выводит цветной баннер, версию продукта `v<Version>+<GitHash>` (без времени
  сборки; `--version`/`-v` — полные) и краткую справку (`NO_COLOR`/plain — без
  SGR).
- SPEC: добавлен `REQ-TUI-019`, обновлены `SPEC-T/Q/G/H/D`, SKILL,
  `TUI-CHECKS.tsv` (`UI-019`), `TRACE-MAP/TRACE`, `scripts/tui-tmux-test.py`;
  протокол `doc/ai/qa/0001.tui-pi-parity.md`.
- Проверки: `go test ./...` PASS, `make tui-pty-check` PASS,
  `make tui-tmux-check` 19/19 PASS, `make check` — см. вывод сессии.

## Сессия 2026-12-19: TUI-оформление, сессии и эксплуатационная документация

- TUI (`D-57`): линейки редактора контрастно подсвечены цветом `rule`
  (контраст ≥4.5, явные `rule` у всех встроенных тем), футер —
  семантическая многоцветная раскраска по схеме; перед баннером — пустая
  строка; версия в приветствии `v<Version>+<GitHash>` без времени
  сборки (`D-55`; `--version`/`-v` — полные данные).
- Сессии и конфиги (`D-56`): явно закреплено `~/.we/sessions/<id>.jsonl`
  (`REQ-SES-001`, `SPEC-B/D`), переопределения `--session-dir` >
  `WE_SESSION_DIR` > `config.session-dir`; руководство по эксплуатации
  RU/EN документирует сессии и все файлы конфигурации/состояния (`Файлы`).
- Проверки: `go test ./...`, `make tui-pty-check`, `make tui-tmux-check`
  (20/20), `make docs` (manual/manual.en), `make check`.

## Сессия 2026-12-20: CLI-поверхность, `--export` и секции ресурсов TUI

- CLI (`WE-0057`, PLAN-0054): реализован полный набор опций `SPEC-D` §2.2
  (`--models`, `-r/--resume`, `--fork`, `-n/--name`, `-e/--extension`,
  `-ne/--no-extensions`, `--skill`, `-ns/--no-skills`, `--prompt-template`,
  `-np/--no-prompt-templates`, `--theme`, `--use-theme`, `--no-themes`,
  `-nc`, `--tui-mode`, `--verbose`, `--offline`, `-a/-na`), глобальный
  `--tui-mode`, `--export <file> [out]` (HTML/JSONL), фильтрация моделей и
  `Ctrl+P`, сессии `/resume` picker, `internal/cmd/session_flags.go`,
  `resource_flags.go`/`export.go`, `config.FilterModelsByPatterns`,
  `ext.LoadSkillPaths`/`LoadPromptPaths`, `tui.LoadThemePaths`.
- TUI (`REQ-TUI-021`, `D-57`, `UI-021`): секции `[Context]`/`[Extensions]`/
  `[Skill]` после баннера (области/`none`, без секретов),
  `quiet-startup: false|true|header` (конфиг/env `WE_QUIET_STARTUP`),
  `internal/tui/resources.go`; golden `startup-80x24`, tmux `UI-021`;
  `D-56` приоритет `--session-dir` > `WE_SESSION_DIR` > `config.session-dir`
  (`resolveSessionDir`).
- TUI-команды (`WE-0061`, `REQ-TUI-022`, `D-58`, PLAN-0058, `UI-022`):
  единый реестр `internal/tui/command_registry.go` управляет исполнением,
  `/`-меню, аргументным автодополнением и справкой `/help`,
  `/help <command>`, `/<command> -h|--help` (без выполнения), динамические
  `/skill:<name>`/шаблоны; неизвестная команда — подсказка ближайшей;
  `TestCommandRegistry*`, golden `help-80x24`.
- `we ls`/глобальный `--resume <id>`, `we pack`/`export`/`import`/`list`/
  `install`/`remove`/`uninstall`/`update` (fail-closed) — `D-58`/PLAN-0054
  3.2, тесты `session_shortcut_test.go`/`pack_surface_test.go`.
- Правки Автора (`D-54..D-58`, темы/футер/`cost:`/`ctx:`, approval-диалог,
  порядок приветствия, golden) включены в коммиты как есть.
- Проверки: `go test ./...`, `make tui-tmux-check` (22/22), `make trace`,
  `make confdocs-check`, `make check` PASS.

## Сессия 2026-12-20: мультимодальные `@path`/изображения

- `REQ-TUI-024`/`REQ-LLM-013` (`D-63`, ADR-0011): image content blocks в
  `internal/llm` (`ContentBlock{Type:"image",MediaType,Data}`), конвертация
  в Anthropic/OpenAI/Google/Ollama (обычные и streaming), лимит 5 MiB,
  `core.Options.Attachments`/`ModelInput`, вложения через `tui.Executor`
  и CLI `@path`, сохранение image-блоков в сессиях, HTML/compaction
  `[image <media>]`; тесты `image_test.go`/`attachments_test.go`/CLI.
- Включены правки Автора: `REQ-CFG-012` (`default-model` last/default/auto
  — SPEC/TRACE, реализация планируется) и README (WIP/ключевые слова).
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: `default-model` селекторы

- `REQ-CFG-012` (`D-64`, ADR-0012): `default-model` = явная ссылка |
  `last` | `default` | `auto`; `last-model` хранится в `models.yaml`
  (`RecordLastModel`), `Resolve("")`/`DefaultModelRef()` разворачивают
  селекторы, выбор в CLI/TUI сохраняет последнюю модель; `/settings` и
  мастер принимают специальные значения; субагенты используют `Resolve`.
- Тесты `default_model_test.go` в config/cmd/tui; TRACE `REQ-CFG-012` PASS;
  manual RU/EN, man, help.
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: интерактивный line-mode cliui

- `REQ-TERM-001` (остаток TAB/cancel): `cliui.ReadInteractiveLine` с
  raw-редактором строки, историей, TAB-дополнением и Ctrl+C-cancel; TUI
  line/regular mode использует его через `completeLine` (команды/аргументы/
  `@`); PTY-сценарий `cli-pty-check` проверяет TAB/историю/cancel.
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: структурированные логи xlog

- `REQ-OBS-001`/`REQ-E-040` (срез): xlog debug-логи `run`/`tui` в stderr
  через `--verbose`/`--log-level` (глобально и команды), `WE_LOG_LEVEL`,
  `config log-level` с валидацией; исправлен stdout-fallback `internal/log`;
  протокол `doc/ai/qa/0003.observability.md`.
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: полный `config get/set/unset` и `/settings` 14–22

- `REQ-CFG-009` (срез): CLI get/set/unset для всех полей `Config`
  (`tui-mode`, `quiet-startup`, `mouse`, `log-level`, лимиты, `session-dir`,
  `last-model`, `redaction.*`), `/settings` пункты 14–22, live
  `redact.Engine.SetOptions`, очистка omitempty-ключей в `Save`.
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: интерактивный `/tree` и форк от префикса

- `REQ-SES-002`/`D-38` (срез): `FileStore.ForkPrefix`, `/tree [filter]`
  picker с форком от выбранного сообщения, `/fork [message-index]`,
  `/clone`; тесты store/tree/registry; manual RU/EN, TRACE, PLAN-0056.
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).

## Сессия 2026-12-20: preview-request CLI/TUI

- `REQ-SEC-035` (срез): `core.PreviewRequest`, CLI `we run --preview-request`,
  TUI `/preview-request <prompt>` (маскированный запрос без отправки,
  `@path` вложения, без API-ключа); тесты core/cmd/tui; docs/SPEC-V/man/
  golden (34 команды).
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23).


## 2026-12-20 — финальное состояние 0.0.1

- Реализованы и проверены: TUI-движок pi-уровня (layout/редактор/графемы/
  вставки/kill-ring/внешний редактор/tool-thinking компоненты/retry/
  pending-зона/поиск-оверлей/дифференциальный DEC 2026/fullscreenExitOutput/
  trust-модал/UIHost-диалоги/настройки 1–32+limits+search/i18n RU/EN),
  расширения (prompt/skill/Lua/Go/Python/MCP, bwrap, tools/hooks/events/
  commands, Lua capability fs/exec/secrets, UI API, pack/signature/review
  token, пилот 12/12), безопасность (managed policy `/etc/we/policy.yaml` +
  `tool-call-before`, audit digest-only, snapshots/restore, content secret
  scan, hidden Unicode, safe Git env, kill process group, ulimit caps),
  конфигурация (strict unknown keys, `limits.*`, `default-project-trust`,
  `hide-thinking-block`, probe wizard, arm64/Windows сборки), наблюдаемость
  (`WE_LOG_FILE` ротация, `we diag`, `we audit`, `we snapshot`).
- Документация: manual/extensions/man RU+EN, provenance registry, NFR/
  zero-config/UX/observability/e2e/ext-pilot/release протоколы, `PARITY.tsv`
  обновлена (35 match/2 planned/1 accepted), `TRACE.tsv` — 168 строк
  (161 PASS, 7 PROC, 0 PARTIAL/OPEN/PLANNED).
- Гейты: `make check` PASS (включая tmux 23/23, PTY, docs-i18n, parity,
  trace, arch, code-docrefs, sast, idea-check), `make test-race` PASS,
  `make e2e-matrix-check` 16/16 PASS, `make ext-pilot-check` 12/12 PASS,
  `make windows-check` PASS (Wine smoke), `make build-linux-arm64` PASS.
- Релиз 0.0.1: `doc/ai/qa/0009.release-0.0.1.md`, артефакты/контрольные суммы в
  `dist/`, локальный тег `v0.0.1`; push/merge `develop`→`main` — по
  решению Автора (`D-07`, `D-10`).
- Отложено решениями SPEC-I: `OPEN-01` (Seatbelt/Windows sandbox),
  `OPEN-05` (`cterm/pkg/vt`), `OPEN-08`/`OPEN-16` (палитра/расширенные
  терминальные возможности), `D-50` (auto-роутинг).

## Подготовка коридорного тестирования 0.0.1 (2026-12-20)

- `~/.we` переименован в `~/.we-backup` (чистый старт), `~/.we`
  отсутствует.
- Проведено исследование `doc/ai/research/0007.llm-cost-energy.md`:
  цены DeepSeek API/OpenCode Go/Console на 2026-12-20, методики
  TDP×время и Дж/токен, предварительные замеры `qwen4-35b-a3b` на
  `backpc` (RTX 3070) и `node-bigpc` (RTX 3090).
- Оформлен проект ADR-0014 и `D-68` (ПРЕДЛОЖЕНО): поля
  `energy-j-per-token`, приоритет J/token над `power-watts`, команды
  `we models energy|calibrate` и TUI `/energy`, опциональный шаг
  тарифов/энергии в мастере.
- SPEC дополнена: `REQ-CFG-013/014`, `REQ-LLM-014`, `AC-CFG-06`,
  обновлены `REQ-CFG-011`, `REQ-LLM-012`, `SPEC-B/D/T/V/Q/H/I`;
  `TRACE-MAP.tsv`/`TRACE.tsv` — новые строки `PLANNED` (ожидают
  утверждения/реализации), `OPEN-18` (динамические тарифы/телеметрия).
- Заготовки планов: `doc/ai/plans/0060.plan-corridor-testing-0.0.1.md`
  (методика и этапы коридора, ожидает Автора) и
  `doc/ai/plans/0061.plan-model-cost-energy.md` (реализация до старта).
- Тег `v0.0.1` снят Автором; merge `develop`→`main` (`fac8fcd`)
  остаётся локально, push не выполнялся (`D-07`).

## Реализация PLAN-0061: тарифы/энергия и калибровка (2026-12-20)

- `D-68`/ADR-0014 приняты и реализованы: поле `energy-j-per-token`,
  приоритет J/token над `power-watts × duration`, `energy_kwh`/`cost_known`/
  футер (`REQ-CFG-013/014`, `REQ-LLM-014`, `AC-CFG-06`).
- CLI: флаги `we config model add|edit`/`config wizard` (`--input-cost`,
  `--output-cost`, `--cache-read-cost`, `--cache-write-cost`, `--currency`,
  `--power-watts`, `--energy-price-kwh`, `--energy-j-per-token`);
  `we models energy <ref>` (show/set/clear/`--json`); `we models calibrate
  <ref>` (needle-benchmark, проверка иглы, медиана, `--runs`,
  `--context-tokens`, `--benchmark`, `--json`).
- Сервис `internal/calibrate`: детерминированный needle-промпт,
  проверка ответа, usage input+output, медиана J/token, атомарная запись
  в `models.yaml` с комментариями; live smoke на `backpc` PASS.
- TUI: `/wizard` получил необязательный шаг Pricing/energy (облако/
  локально/пропуск; `n` сохраняет без смены default; пустой ввод
  обрабатывается), `/energy` — show/set/clear/calibrate и интерактивный
  ввод; registry/help/golden/manual/man обновлены (36 команд).
- Документация: manual RU/EN, man RU/EN, help, README пакетов, findings
  0061; `TRACE.tsv` 174 строки (167 PASS/7 PROC).
- Проверки: `go test ./...`, `make check` PASS (tmux 23/23, PTY,
  docs-i18n, glossary, trace, safe-go-scan, index-test); live smoke
  `we models calibrate` на `qwen4-35b-a3b` (backpc) PASS.
- В дерево включены параллельные правки Автора (директивы прав
  `read-all`/`all`, secdev/index/глоссарий) как есть.

## Сессия 2026-12-20: глоссарий RU/EN и запрет жаргонизмов

- По требованию Автора оформлен `doc/SPEC/SPEC-P-glossary.md`: пары
  терминов RU/EN, определения, допустимые синонимы, жаргонизмы чата
  (запрещены в документации), машинный блок; ключевые термины —
  «исполняемый файл», «файл конфигурации», «конфигурация», «управление
  конфигурацией», «опция», «флаг», «значение по умолчанию».
- Добавлен гейт `scripts/check-glossary.py`/`make glossary-check`
  (скан документации вне кода/команд + негативный `--self-test`), включён
  в `make check`; SPEC: `REQ-DOC-031`, `REQ-PROC-006`, `AC-DOC-03`,
  правила `SPEC-N/G/L/H`, `TRACE-MAP.tsv`/`TRACE.tsv` обновлены.
- Документация RU/EN очищена от жаргонизмов (`README`, `FEATURES`,
  `IDEA`, `AGENTS`, `PLAN`, `SPEC-*`, manual/man/release);
  `IDEA.pdf`/`FEATURES.pdf` соответствуют источникам; PLAN-0062,
  протокол `doc/ai/qa/0010.glossary.md`, решение `D-67`.
- Урок передан в `ai-rnd`: шаблон `SPEC-P-glossary.md`, скрипт
  `check-glossary.py`, цель Makefile, `P-19`/`Э1a`/`REQ-SELF-025`,
  плейбук C (C3a), чек-листы, FAQ §10.15, отчёт пилота.
- Проверки: `make glossary-check` PASS (self-test ok, docs=44, rules=9),
  `make check` PASS (tmux 23/23, trace 173 rows), `make trace-check` PASS.

### Дополнение 2026-12-20: `doc/GLOSSARY.md` — заявленный артефакт SPEC

- По требованию Автора глоссарий вынесен в `doc/GLOSSARY.md` (термины
  RU/EN, синонимы, жаргонизмы чата, сокращения, машинный блок
  `glossary:jargon`) и заявлен артефактом в SPEC: `SPEC-N`, `REQ-DOC-031`,
  `REQ-PROC-006`, `AC-DOC-03`, `SPEC-L`/`SPEC-H`; `SPEC-P-glossary.md`
  оставлен нормативным приложением с правилами и ссылками.
- `scripts/check-glossary.py`: кандидат по умолчанию — `doc/GLOSSARY.md`
  (fallback `SPEC-P`), self-test обновлён; `scripts/check-scaffold.sh`
  требует `doc/GLOSSARY.md`; ссылки `README.md`/`README.en.md` обновлены;
  PLAN-0062 дополнен разделом 6, протокол `doc/ai/qa/0010.glossary.md`,
  `TRACE-MAP.tsv`/`TRACE.tsv`, `D-67` дополнено.
- Проверки: `make glossary-check` PASS (self-test ok, docs=45, rules=9),
  `make trace-check`, `check-scaffold.sh`, `docs-i18n-check` PASS;
  `make check` PASS.

## Сессия 2026-12-20: FAQ.md — артефакт SPEC

- По предложению Автора добавлено требование `REQ-DOC-032 (MUST)` о
  корневом двуязычном `FAQ.md` (RU/EN в одном файле) и `AC-DOC-04`:
  установка/zero-config, файлы конфигурации и управление, провайдеры и
  модели, права/подтверждения и директивы, маскирование, сессии,
  расширения, диагностика, приватность и ссылки на документацию.
- `FAQ.md` заявлен в `SPEC-N`/`SPEC-M`/`SPEC-H`/`SPEC-Q`,
  `TRACE-MAP.tsv`/`TRACE.tsv`; `scripts/check-scaffold.sh` требует
  файл, `scripts/check-glossary.py` сканирует его, ссылки добавлены в
  `README.md`/`README.en.md`, `FAQ` внесён в сокращения
  `doc/GLOSSARY.md`; PLAN-0057 дополнен, протокол `doc/ai/qa/0013.faq.md`.
- Проверки: `make check` PASS, `make glossary-check` PASS, `make index`.

## Руководство пользователя 0.0.1 (2026-12-20)

- `doc/manual/manual.ru.md` и `doc/manual/manual.en.md`: добавлены
  «Введение» с паритетом TUI/CLI (TUI основной, CLI для сценариев и
  пакетной работы), «Быстрый старт» и раздел «Права доступа агента к
  ресурсам хоста» (режимы, подтверждения, правила/области, guardrails,
  trust, managed policy, песочница/сеть, аудит/снимки, логи); обновлены
  «Запуск задач» и вводный абзац «TUI».
- Проверки: `scripts/check-docs-i18n.sh --root .`,
  `scripts/commands-check.sh .`, `make check` — PASS.

## Сессия 2026-12-20: безопасная разработка на Go и индекс (перенос из ai-rnd)

- Перенесены скилы `.agents/skills/{safe-go,security-audit,context-index}`,
  чек-лист `checklists/secure-development.md`, шаблон `templates/bug.md`.
- `doc/SPEC/SPEC-F-security.md` §5–§6: классы C-01..C-12, class-sweep,
  валидация требования, Go-профиль, внутренний аудит всех ошибок;
  `SPEC-J` §4/§4a/§4b (NIST SSDF, OWASP ASVS), `SPEC-U` обновлён;
  `doc/ai/audit/2026-12-internal-audit.md` (первый проход).
- Гейты: `scripts/secdev-check.py` (`make secdev-check`),
  `tools/safe_go_scan.py` (`make safe-go-scan`, база-храповик
  `doc/ai/quality/SAFE-GO-BASELINE.tsv`: D-001=7, D-014=10, D-022=39);
  оба в `make check`.
- Индекс: `tools/weidx` (Go, stdlib; `index/search/sym/refs/file/map/
  docs/stats/check`, кэш вне git 0600, редактирование секретов),
  `make index`/`make index-test` (в `make check`), карты
  `doc/ai/index/{PACKAGES,DOCS,README}.txt` (пересобраны); `AGENTS.md`,
  `SPEC-R`, `CODING-STANDARD` обновлены.
- Урок возвращён в `ai-rnd` (`pilot/2026-12-20-we-secdev-index-lesson.md`,
  `doc/ai/bugs/0017`, плейбук C, шаблоны Makefile/скриптов).
- Проверки: `make secdev-check`, `make safe-go-scan`, `make index-test`,
  `make glossary-check`, `go run ./tools/weidx check`, цели
  `make check` (кроме затронутых параллельной работой /energy) — PASS;
  протокол `doc/ai/qa/0011.secdev-index.md` (полный `make check` в общем
  дереве ждёт завершения параллельной ветки /energy).

## Сессия 2026-12-20: короткие директивы прав `read-all`/`all` (WE-0066)

- По указанию Автора добавлены простые директивы выдачи прав:
  `read-all` (allow-правила `read`/`grep`/`find`/`ls` с ресурсом `**` на
  все файлы и подкаталоги) и `all` (все встроенные инструменты
  `read`/`write`/`edit`/`bash`/`grep`/`find`/`ls` с `**`); симметричные
  `deny`/`revoke`; режимы-алиасы `read-all`=`ask`, `all`=`full-access`.
  Guard hard-deny и managed policy сохраняются; полный доступ — режим
  `full-access`/`all` с предупреждением и ограничением managed policy.
- `internal/perm`: `ParseDirective`, `GrantDirective`, `RevokeDirective`,
  алиасы `ParseMode`; `internal/config`: нормализация `permission-mode`
  (`read-all`→`ask`, `all`→`full-access`), строгость проектных настроек;
  `internal/policy`: алиасы в managed policy; `internal/core`: нормализация
  режима запуска; CLI/TUI: подкоманды/аргументы директив, `/permissions
  read-all|all`, `/mode read-all|all`, справка/автодополнение/`/settings`.
- SPEC: `REQ-SEC-048`, `AC-SEC-04`, `SPEC.md`/`SPEC-B/C/D/F/H/P/Q/T/V`,
  `TRACE-MAP.tsv`/`TRACE.tsv`; руководство и man RU/EN; PLAN-0063, ADR-0015,
  решение `D-69`, протокол `doc/ai/qa/0012.permissions-directives.md`.
- Тесты: `Test_ParseDirectivesAndModeAliases`,
  `Test_ServiceGrantRevokeDirectives`, `Test_PermissionModeDirectiveAliases`,
  `TestLoadDirectiveModeAliases`, `TestRun_ModeDirectiveAliases`,
  `Test_Main_PermissionsDirectivesAndModeAliases`,
  `TestLineModePermissionDirectivesAndModeAliases`,
  `TestCommandArgumentCompletions` (дополнения).
- Проверки: `go test -count=1 ./...` PASS (все пакеты, включая e2e),
  `make check` PASS (tmux 23/23, PTY, docs-i18n, commands-check,
  confdocs-check, trace 174 строки, glossary, arch, secdev, safe-go-scan),
  `make readme`, `make index`, `make trace` — PASS.


## Сессия 2026-12-20: маскирование PII/секретов, inline-маркеры и escaping (WE-0011, этап 2)

- По решению Автора маскирование — собственная default-on функция `we`;
  `D-71`, `ADR-0017`, RS-0008; PLAN-0005 этап 2 выполнен.
- `internal/redact`: детекторы PHONE (RU/междунар.), EMAIL, URL, DOMAIN,
  PATH, FIO, ADDRESS, GEO, PASSPORT, SNILS (checksum), INN (checksum),
  CARD (Luhn), BANK (IBAN mod97/БИК/счёт), SECRET/PRIVATE_KEY, PASSWORD,
  LOGIN, USER; `redaction.style` `placeholder` (default) и `surrogate`
  (формат-сохраняющие обратимые подмены), generic streaming-декодер.
- Inline-маркеры: default `prefix: "#hide["` (включая `[`), `close: "]"`,
  `escape: "\"`, `markers.enabled: true`; `#hide[...]` force-mask,
  `\#hide[...]` передаёт маркер буквально без разбора (авто-детекторы
  работают), `\\`/`\]` — литералы; `Mask`/`MaskForProvider` +
  идемпотентность истории; `#[...]` — через `prefix: "#["` с
  предупреждением о Rust.
- Настройка: `redaction.markers.{enabled,prefix,close,escape}`,
  `redaction.style` (YAML/JSON, `we config get/set/unset`), CLI
  `we redaction markers|style`, TUI `/redaction markers|style`; help/man/
  manual RU/EN, IDEA/SPEC/FEATURES/FAQ обновлены; `FEATURES.pdf`/
  `IDEA.pdf` пересобраны.
- Тесты/проверки: `go test ./...` PASS; `make check` PASS; протокол
  `doc/ai/qa/0014.sensitive-data.md`.

## Сессия 2026-12-20: инверсия ключа маскирования `redaction.disable` (D-72)

- По указанию Автора ключ отключения маскирования инвертирован:
  `redaction.enabled` → `redaction.disable` (`RedactionConfig.Disable
  bool`, default `false` — маскирование включено); `config.Default()`
  больше не задаёт поле явно — нулевое значение Go означает
  default-on. `we redaction on|off`, `/redaction on|off`, `we config
  get/set/unset`, предупреждение при отключении и аудит переведены на
  `disable`; диагностические поля `enabled` показывают эффективное
  состояние (`!Disable`). Проектный overlay может только сужать:
  маскирование отключено, только если его отключили и пользователь, и
  проект (`current.Disable && project.Disable`).
- Обновлены `internal/config` (структура, unknown keys, docs_gen),
  `internal/cmd` (config_kv, redaction, doctor, diag, run, help),
  `internal/tui` (redaction options, `/redaction`), SPEC B/C/D/F,
  `FAQ.md`, `FEATURES.md`, руководство RU/EN, справка, тесты
  (`config_test`, `config_keys_test`, `redaction_markers_test`,
  `unknown_test`, fuzz).
- Решение: `D-72`, ADR-0018; протокол не требуется (изменение схемы
  конфигурации проверено модульными тестами и `make check`).
- Проверки: `go test -count=1 ./...` PASS, `make readme`, `make
  features-pdf`, `make index`, `make check` PASS.

## Сессия 2026-12-20: BUG-0010 — `step limit` терял историю/сессию

- Dogfood Автора (TD-001 в `we`): `we tui --full-access` за 20 шагов
  выполнил ~34 read-only инструмента и упал `error: core: step limit (20)
  exceeded`; `Result{}` терял `Messages`/`Usage`, TUI не сохранял
  сессию (`sess:memory`), следующий промпт начинал с нуля.
- Исправлено: `core.Run` возвращает частичные `Messages`/`Usage` на
  ошибках после старта цикла; `tui` применяет частичную историю/usage и
  сохраняет сессию в raw/line режимах; `we run`/RPC сохраняют частичную
  сессию; default `max-steps` 20→100 (`config.Default`/`core`).
- Регрессы: unit-тесты ядра/TUI/CLI/config (5 падали до фикса, проходят
  после), tmux `UI-026` (шаг-лимит mock, сохранение JSONL, продолжение
  с `tool_result`); `doc/ai/bugs/0010.step-limit-loses-session.md`;
  SPEC-F/SPEC-T, TRACE-MAP/TRACE, SKILL `UI-001..026`, протокол
  `0001.tui-pi-parity.md` (25/25).
- Остаток: в пользовательском `~/.we/config.yaml` сохранён явный
  `max-steps: 20`; для dogfood — `we config set max-steps 100`.
- Проверки: `go test -count=1 ./...`, `make check` (tmux 25/25, PTY,
  trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan) PASS.

- `/setup` переработан в интерактивный интерфейс по областям (план
  0064, `D-85`–`D-87`, `REQ-TUI-005`): запрос области с `TAB`-подсказками,
  мастер области в духе `/wizard` (`Enter`=текущее/умолчание, `TAB`,
  fail-closed, `Esc`/`cancel`), прямой ввод `/setup <area> <value>` и
  `/setup <area> <param> <value>`; все области/параметры конфигурации
  покрыты, аргументное автодополнение `/setup` в реестре команд.
- `/setup keys` (алиас `keybindings`): первый вызов создаёт
  `~/.we/keybindings.yaml`; мастер по всем действиям с просмотром
  привязок/описаний, вводом символических имён через запятую или
  захватом нажатой комбинации; `default`/`disable`, прямой ввод
  `/setup keys <action> <keys|default|disable>`,
  `/setup keys --defaults` без мастера; горячие клавиши не хранятся в
  `config.yaml`. Тесты `internal/tui/setup_test.go`; `make check` PASS.

## Сессия 2026-12-20: паритет TUI `/config` ↔ CLI `we config` (D-88)

- По замечанию Автора исправлен паритет имён: TUI-команда настроек —
  `/config` (эквивалент CLI `we config`), `/setup` и `/settings` —
  скрытые алиасы (`command_registry.go`, `setup.go`, `tui.go`,
  `editor.go`, `commands.go`); `/help` и автодополнение показывают
  только `/config`.
- Обновлены тесты (`TestSetupCommandAndHiddenSettingsAlias`,
  `TestCommandRegistry*`, `setup_test.go`), golden `help-80x24`,
  tmux `UI-002`, SPEC B/C/D/Q/T/V/SPEC.md, manual/man RU/EN, PLAN-0064,
  `D-88`, TRACE-MAP/TRACE.
- Проверки: `go test ./internal/tui ./internal/cmd` PASS; tmux 25/25
  PASS (UI-009 SKIP без pi в PATH).

## Сессия 2026-12-20: BUG-0011 — обрыв `max-tokens` останавливал задачу

- Dogfood Автора (TD-001): после 38 ходов ошибка `core: model returned
  no text content`; последний ответ — только `thinking` (7368 символов)
  с `stop_reason: max_tokens`, при запросе `max_tokens: 2048`; ядро
  игнорировало `Response.StopReason` и сохраняло оборванный turn.
- Воспроизведено в tmux (mock Anthropic SSE) и tmux-чеком `UI-027`.
- Исправлено: `core.Run` при `StopReason == "max_tokens"` возвращает
  явную ошибку `truncated by max-tokens limit (<N>); increase
  max-tokens`, не исполняет неполный `tool_use` и удаляет оборванный
  thinking-only/tool-turn из истории (частичный текст/usage
  сохраняются); default `max-tokens` 2048→8192.
- Регрессы: `TestRun_MaxTokensTruncatedThinkingOnlyReportsLimit`,
  `TestRun_MaxTokensTruncatedToolCallNotExecuted`,
  `Test_DefaultAndLoadMissing`, `TestRunThinkingFlagPayload` (падали до
  фикса), tmux `UI-027`; дефект
  `doc/ai/bugs/0011.max-tokens-truncation-stops-task.md`.
- Документы: SPEC-F/SPEC-T, TRACE-MAP/TRACE, `TUI-CHECKS.tsv`,
  `0001.tui-pi-parity.md` (26/26), SKILL `UI-001..027`.
- Проверки: `go test ./...` PASS, `make check` PASS (tmux 26/26, PTY,
  trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan).
- Остаток: локальный `~/.we/config.yaml` содержит явный
  `max-tokens: 2048`; для dogfood — `we config set max-tokens 8192`.

- BUG-0012 (ОТКРЫТ, P1): после `Ctrl+G` → vim → выход TUI остаётся
  пустым — `restoreTUI` не сбрасывает `lastFrame`, дифференциальный
  рендер пропускает неизменённые строки; воспроизведено в tmux 80x24
  (`build/bugs/0012/`), файл
  `doc/ai/bugs/0012.external-editor-blank-tui.md`.

## Сессия 2026-12-20: BUG-0013 — пустые строки вокруг служебных сообщений TUI

- По замечанию Автора служебные сообщения и вывод команд TUI
  (`/hotkeys`, `/config keys`, `/help`, статусы/подтверждения) теперь
  отделяются пустой строкой от соседних блоков транскрипта; статус
  `keybindings created:` отделён от списка. Введён helper `sayService`,
  переведены вызовы в `tui.go`/`editor.go`/`setup.go`/`trust_menu.go`/
  `commands.go`.
- Тесты: `TestServiceMessagesSeparatedByBlankLines`, tmux `UI-029`
  (27/27 PASS); `doc/ai/bugs/0013.*`, `REQ-TUI-023`, TRACE, SKILL,
  `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`).

## Сессия 2026-12-20: BUG-0012 — пустой TUI после Ctrl+G/vim (ИСПРАВЛЕН)

- `restoreTUI` (`internal/tui/editor.go`) сбрасывает кеш
  дифференциального кадра `lastFrame*` после возврата из внешнего
  редактора; следующий `renderRaw` полностью перерисовывает раскладку.
- Регрессы: `TestCtrlGExternalEditorRestoresFullFrame` (падал ДО, PASS
  ПОСЛЕ); tmux `UI-028` (падал ДО: `rules after external editor at rows
  []`, PASS ПОСЛЕ; 28/28); ручной tmux 80x24 с `EDITOR=vim`.
- Документы: `doc/ai/bugs/0012.external-editor-blank-tui.md`
  (ИСПРАВЛЕН, остатка нет), `TUI-CHECKS.tsv` (`UI-028`), SKILL,
  SPEC-T `REQ-TUI-012`, `0001.tui-pi-parity.md`, TRACE-MAP/TRACE.
- Проверки: `go test ./internal/tui` PASS; `make check` PASS (tmux 28/28,
  PTY, trace 179 строк, docs-i18n, glossary, secdev, safe-go-scan).

## Сессия 2026-12-20: закрытие долга TD-001 (движок TUI pi-уровня)

- По указанию Автора `TD-001` — `ЗАКРЫТ` (`doc/ai/debt/TECH-DEBT.md`,
  доказательство: PLAN-0052 выполнен, `REQ-TUI-011..018` PASS,
  tmux 28/28 PASS, `make check` PASS на ревизии `4563d23`).
- PLAN-0052 и `plans/README.md` — `ВЫПОЛНЕНО`; `REQ-TUI-011..018` и
  `AC-TUI-01/02/03` — PASS в `doc/SPEC/TRACE-MAP.tsv`, протокол
  `doc/ai/qa/0001.tui-pi-parity.md` (28/28).
- Терминальные расширения вне объёма закрытия — `OPEN-08`/`OPEN-16`
  (`SPEC-I`); активная очередь долга — `TD-002`, `TD-003`.
- Проверки: `make tui-tmux-check` 28/28 PASS; `make debt-check` PASS;
  `make check` PASS.

## Сессия 2026-12-20: BUG-0014 — trust-вопрос inline в поле ввода

- По замечанию Автора: стартовый вопрос доверия при запуске в новом
  каталоге печатался в транскрипте (вверху), а ответ нужно было вводить
  в поле ввода (внизу), причём вопроса в поле не было. Исправлено:
  вопрос и ответ теперь в одном месте — inline-prefix редактора
  (`inputPromptPrefix` + условие в `renderRawAt`), `maybeTrustPrompt`
  не пишет вопрос в транскрипт; невалидный ответ остаётся inline
  подсказкой; в чат попадает только итоговое решение
  `trust: trusted`/`trust: denied`.
- Регрессы: `TestTrustPromptOnStartup`,
  `TestTrustPromptQuestionInlineAtEditorNotTranscript`, tmux `UI-030`
  (29/29 PASS); `doc/ai/bugs/0014.trust-prompt-inline-input.md`;
  SPEC `REQ-TUI-015`, TRACE-MAP/TRACE, `TUI-CHECKS.tsv`, SKILL,
  `0001.tui-pi-parity.md`.
- Проверки: `go test ./...` PASS; `make check` PASS.

## Сессия 2026-12-20: BUG-0015 — `step limit (100) exceeded` после выполненной задачи

- По сообщению Автора: dogfood-сессия `we` по задаче 0014 упала с
  `error: core: step limit (100) exceeded` после выполнения правок и
  коммитов `6f0e7b2`/`4733218`; пользователь не получил итоговый ответ.
- Разбор сохранённой сессии `~/.we/sessions/20261220-123017-b9bbe609897d.jsonl`:
  100 assistant-шагов, 124 tool call, последний шаг — `git commit`;
  зацикливания/повторяющихся ошибок нет; локальный
  `~/.we/config.yaml` содержит `max-steps: 100`.
- Заведён `doc/ai/bugs/0015.step-limit-100-stops-completed-task.md`
  (ОТКРЫТ, P1): `internal/core/loop.go:119,274` завершает цикл после
  `MaxSteps` без финального ответа/подсказки продолжения; связано с
  0010. Артефакты: `build/bugs/0015/`. Код не менялся — нужен выбор
  варианта исправления (A/B/C).
- Проверки: `go test ./internal/core -run TestRun_MaxSteps -count=1` PASS.

## Сессия 2026-12-20: BUG-0015 — архитектурная причина подтверждена (pi/opencode)

- Сравнение с pi 1.10.0/opencode v2.4.6: у opencode `steps` — «Maximum
  number of agentic iterations before forcing text-only response»; у pi
  stateful turn-loop без жёсткого `maxSteps` с хуками
  `prepareRequest`/`transformContext`/`finishTurn`, очередями
  steering/follow-up и авто-компакцией между ходами; в `we` —
  stateless `core.Run` с жёстким `MaxSteps` (`internal/core/loop.go:119,274`),
  очереди/компакция в TUI, а не в ядре.
- Обновлён `doc/ai/bugs/0015.*` (§3.6, §5.1D, §10); создан проект
  `doc/ai/adr/0019-stateful-agent-core-loop.md` (ПРЕДЛОЖЕНО, проект
  `D-90`) и запись в `doc/ai/adr/README.md`; артефакт
  `build/bugs/0015/arch-comparison.txt`.
- Код не менялся: требуется решение Автора по ADR-0019 (этап 1 —
  финализация text-only, этап 2 — stateful turn-loop в ядре).

## Сессия 2026-12-20: исследование pi/opencode/codewhale для BUG-0015

- Изучены установленные pi 1.10.0, opencode v2.6.6, codewhale 0.10.4;
  отчёт `doc/ai/research/0010.agent-core-step-budgets.md`
  (артефакт `build/bugs/0015/arch-research.txt`).
- opencode: `steps` — число итераций до принудительного text-only
  ответа; codewhale: при исчерпании `effective_max_steps` — финальный
  ход с требованием итогового отчёта (`final_report_requested`),
  per-turn wall-clock, auto/emergency compaction; pi: stateful
  turn-loop без жёсткого `maxSteps` с хуками `prepareRequest`/
  `transformContext`/`finishTurn`, очередями steering/follow-up и
  авто-компакцией между ходами.
- Обновлены ADR-0019 (ПРЕДЛОЖЕНО, проект `D-90`) и `doc/ai/bugs/0015.*`
  с учётом трёх аналогов; код не менялся до решения Автора.

## Сессия 2026-12-20: BUG-0016 — ввод и спиннер Working под потоком дельт (AI-ассистент)

- По сообщению Автора о подвисании ввода и застывшем спиннере при
  обработке запроса заведён
  `doc/ai/bugs/0016.tui-stream-input-spinner-freeze.md` (P1, ИСПРАВЛЕН):
  цикл `runRaw` обрабатывал по одному событию `execEvents` с полной
  перерисовкой и инкрементировал спиннер только по таймауту
  `readInputByte(100ms)`.
- Исправление `internal/tui/tui.go`: батчи событий (64), троттлинг
  потоковых кадров 50 мс, опрос ввода 30 мс при активной работе,
  `advanceWorkingSpinner` по wall-clock 100 мс; эхо ввода/resize/
  approval/`execDone` рендерятся сразу.
- Регресс: `TestWorkingSpinnerAdvancesByWallClockWhileBusy`; tmux
  `UI-031` (`MockBurstStreamLLM`) — до фикса FAIL (эхо >1 с, 1 кадр),
  после PASS (эхо ~12 мс, 6 кадров); `go test ./internal/tui` PASS,
  `-race` PASS, tmux 30/30 PASS.
- Документы: `TUI-CHECKS.tsv`, `0001.tui-pi-parity.md`, SKILL
  `we-tui-testing`, `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-E-003`,
  `REQ-TUI-013`), `make trace` PASS.

## Сессия 2026-12-20: RS-0009 — сравнение we/pi/opencode на HumanEval

- Проведён малый стандартный замер (HumanEval/0..2, модель
  `opencode-go/deepseek-v4.1-flash`, `thinking off`): отчёт
  `doc/ai/research/0009.agent-overhead-humaneval.md`; все три агента
  3/3 PASS; базовый overhead `we` меньше `pi`/`opencode`.
- На `HumanEval/1` найден цикл `we` (14 tool calls / 24 с / 8374 токена
  против 3–5 шагов у `pi`/`we` redaction off): `DOMAIN`-детектор
  маскировал lowercase-идентификаторы кода как домены, placeholder-ы
  попадали в историю и модель переписывала файл.
- Методика сохранена в `scripts/bench-agents-humaneval.py`; отчёт
  фиксирует команды, метрики и ограничения.

## Сессия 2026-12-20: BUG-0017 — redaction DOMAIN и код (ИСПРАВЛЕН)

- Заведён `doc/ai/bugs/0017.redaction-domain-code-false-positives.md`
  (P1, ИСПРАВЛЕН, коммит `3d0d947`): redaction остаётся включённым;
  `DOMAIN` проверяет TLD (`internal/redact/tlds.go`) и контекст кода
  (`validDomainContext`), не маскирует `current.append(ch)`,
  `os.path.join`, `self.foo.bar()`, `s.theme`, `s.menu` и др., при этом
  реальные домены/email/URL маскируются.
- Регресс: `Test_DomainDetectorSkipsCodeIdentifiers`,
  `Test_DomainDetectorStillMasksRealDomains`,
  `TestRun_RedactionKeepsCodeIdentifiersInToolHistory`; `make check`
  PASS; повторный HumanEval: 25.7 с / 16 tool calls / 6730 токенов
  против 41.9 с / 23 / 12855 до фикса (`HumanEval/1`: 24.0 с → 8.3 с,
  8374 → 2239 токенов).

## Сессия 2026-12-20: D-90 — финализация на лимите шагов (этап 1 ADR-0019)

- Исправлен BUG-0015 (`c59fe1b`): `max-steps` больше не ошибка;
  финальный text-only вызов без tools + fallback-статус с подсказкой
  `continue`; история/usage сохраняются, `MaxSteps+1`/`REQ-SEC-038`
  сохранены. Тесты: `TestRun_MaxStepsFinalizesWithoutTools`,
  `TestRun_MaxStepsFallbackWhenFinalizationEmpty`,
  `Test_Main_RunStepLimitFinalizesAndSavesSession`, tmux `UI-026`;
  `make check` PASS.
- Обновлены `SPEC-F`/`SPEC-T`/TRACE, `D-90`, `ADR-0019` (этап 1),
  BUG-0015, руководства/man.

## Сессия 2026-12-20: постоянный процесс сравнения агентов

- Создан `doc/ai/qa/0015.agent-benchmark.md`: протокол многосессионного
  сравнения `we`/`pi`/`opencode`/`codewhale` (HumanEval-подвыборка,
  единая модель, изоляция, метрики, `--runs`, журнал сессий, артефакты).
- Research `doc/ai/research/0011.agent-long-task-persistence.md`:
  код-разбор устойчивости (pi обрывает на error/abort; opencode
  `steps`→text-only + SessionCompaction/retry; codewhale final report +
  stream retries/compaction; we после D-90 финализирует без ошибки).
- `scripts/bench-agents-humaneval.py` поддерживает 4 агентов, `--runs`,
  `--label`, `meta.json`, изолированные временные каталоги; сессия
  S-2026-12-20-01: все 4 агента 3/3 PASS (см. журнал в протоколе).

## Сессия 2026-12-20: нумерация QA-документов и старт этапа 2 ADR-0019

- В `AGENTS.md` §3 закреплено хронологическое `NNNN.<тема>.md` для
  документов `doc/ai/qa/`; 15 QA-документов мигрированы в `0001..0015`
  с обновлением ссылок (коммит `6a3d7f6`); реестры `TUI-CHECKS.tsv`/
  `E2E-MATRIX.tsv` оставлены с фиксированными именами.
- Этап 2 `ADR-0019` (ядро, коммит `512ea1d`): добавлен stateful
  `core.Agent` с `NewAgent`/`Run`/`Steer`/`FollowUp`, хуками
  `PrepareRequest`/`TransformContext`/`FinishTurn`/`BeforeToolCall`/
  `AfterToolCall`, очередями steering/follow-up и встроенной
  компакцией между запросами; `core.Run` — обёртка над свежим `Agent`;
  CLI/RPC/TUI/subagent передают настройки компакции.
- Тесты: `internal/core/agent_test.go`; `go test ./internal/core
  ./internal/cmd -count=1` PASS на чистом worktree коммита.
- Следующий срез этапа 2: перевод TUI на `Agent.Steer`/`FollowUp`/
  `QueuedPrompts` и удаление дублирующих очередей/компакции из TUI.


## Сессия 2026-12-20: scroll-lines 1..8/default 2 и стандарт defaults/const + пустые строки

- По указанию Автора `scroll-lines` по умолчанию равен 2, диапазон 1..8
  (`internal/config/defaults.go`/`const.go`, валидация, env, CLI/TUI,
  `Choices` и подсказки из констант; `D-91`); обновлены `SPEC-T`,
  `SPEC-B`, руководства RU/EN и тесты
  (`Test_ScrollLinesConfigValidation`, `TestScrollLinesBounds`,
  `TestMouseWheelScrollStepConfig`, `TestCtrlUpDownSmoothScroll`).
- В `doc/CODING-STANDARD.md` добавлены правила `defaults.go`/`const.go`,
  запрет магических чисел (3.1a/3.1b) и раздел 17 «Пустые строки перед
  комментариями» (заимствован из `cnet/doc/CODING-STANDARD.md` §14);
  `D-92`.
- Пакеты приведены к стандарту: добавлены `defaults.go`/`const.go`,
  значения по умолчанию и границы вынесены в константы, fallback/CLI/TUI
  используют константы владельца; пустые строки перед doc-комментариями
  исправлены в 23 файлах. Добавлен гейт `make blanklines-check`
  (`tools/blanklines`, входит в `make check`).
- Проверки: `go test ./...` PASS; `make check` PASS (включая
  `blanklines-check: ok`, tui-tmux 30/30, e2e); `make readme-check`,
  `make confdocs-check` PASS.

## Сессия 2026-12-20: этап 2 — TUI на очередях core.Agent

- Коммит `2287ab9`: TUI переведён на `QueueController`
  (`internal/cmd/tui_queue.go`) поверх `core.Agent`; собственные
  `queued`/`followUps` из TUI удалены; `Alt+Enter`/`Alt+Up`/`Esc`
  используют очередь ядра.
- Добавлены события ядра `EventTurnEnd`/`EventUserMessage`
  (`internal/core/agent_events.go`); TUI фиксирует потоковые ответы и
  доставленные очередь-сообщения по порядку, `finishExec` не запускает
  дублирующий Run.
- Тесты: `TestStreamTurnEndAndQueuedUserMessage`, `TestQueueAndSearch`,
  `TestRetryAndPendingZoneRender`; `go test ./internal/core
  ./internal/cmd ./internal/tui -count=1` PASS на чистом worktree;
  tmux `UI-015` PASS.
- Остаток этапа 2: свести TUI-суммаризацию компакции к
  `TransformContext`; retry/overflow/autoContinue по образцу opencode.

## Сессия 2026-12-20: этап 2 — overflow-recovery и единая компакция ядра

- Коммит `7b9d30b`: TUI-дублирующая авто-компакция удалена; встроенная
  компакция ядра включена через `Options.Compaction*`; ручной `/compact`
  с LLM-суммаризацией сохранён.
- В `internal/core/agent_model.go` добавлено однократное
  overflow-восстановление (компакция + повтор запроса без отправленных
  дельт); `llm.RetryClient` покрывает transient provider retry.
- Тесты: `TestAgentOverflowRecoveryCompactsAndRetriesOnce`,
  `TestAgentOverflowRecoveryStopsAfterOneRetry`; `make check` PASS
  (`we 0.0.1+7b9d30b`, tmux 30/30).
- Остаток: `autoContinue` при usage-limit — следующий шаг.

## Сессия 2026-12-20: ADR-0019 завершён — auto-continue usage-limit и retry-события

- Коммит `52f1319`: реализация D-93 и завершение ADR-0019.

- `D-93`/ADR-0019 этапы 2–3 выполнены по указанию Автора «Выполни
  ADR-0019 ДО КОНЦА».
- `internal/llm/limits.go`: классификация usage/quota/rate-limit и
  reset-подсказок (`HTTPError.RetryAfter`/`ResetAt`); адаптеры переведены
  на `newHTTPError`.
- `internal/core`: `Options.AutoContinueAtUsageLimit` (<=3 ожиданий,
  <=24h, отмена `context`, без повтора после дельт), `EventRetry` из
  `llm.WithRetryCallback` и usage-limit wait; JSONL событие `retry`.
- Конфигурация `auto-continue-at-usage-limit` (default `false`): CLI
  `config get/set/unset`, `/config auto-continue`, пункт 33 `/config`,
  передача в CLI/RPC/TUI/subagent.
- TUI: статус `Retrying (i/n) in Ns...` из `EventRetry`, очистка при
  ответе/ходе/завершении.
- Тесты: `TestNewHTTPErrorParsesRetryAndResetHeaders`,
  `TestUsageLimitClassificationAndBodyReset`,
  `TestAgentAutoContinueUsageLimit*`, `TestAgentRetryCallbackEmitsEventRetry`,
  `TestStreamRetryEventUpdatesAndClearsStatus`, tmux `UI-032`;
  `go test ./... -count=1` PASS; tmux 31/31 PASS.
- Обновлены `doc/ARCHITECTURE.md`, SPEC (`REQ-ARCH-006`, `REQ-LLM-010`,
  `REQ-SEC-038`, `REQ-TUI-013`), TRACE, руководства RU/EN, man, ADR-0019,
  DECISIONS, RS-0011, QA 0001.

## Сессия 2026-12-20: общий движок интерактивного управления конфигурацией CLI/TUI (ADR-0020, PLAN-0065)

- В коридоре 0.0.1 выявлен пробел: CLI не имел интерактивного режима,
  подобного TUI `/wizard`/`/config`; заведены `doc/ai/qa/0016.corridor-0.0.1.md`,
  `ADR-0020` (`D-94`) и `PLAN-0065` (WE-0068) как результат тестирования
  продукта и анализа удобства/обслуживаемости.
- Общий UI-независимый движок вынесен в `internal/config`
  (`wizard_flow.go`, `setup_flow.go`, константы/дефолты): `WizardState`,
  `WizardDefaults`, `SetupState`, `AreaDefs`, `ApplySetupKey`,
  `NormalizeSetupValue`, `ManagedModeError`, парсеры/redaction-хелперы;
  TUI `/wizard` и `/config` переведены на него без дублирования
  шагов/валидации; `internal/cmd/config_kv.go` использует общие хелперы.
- CLI: `we config wizard` на TTY без value-флагов или с `--interactive`
  проходит тот же мастер (`cliPrompter` поверх `cliui`: `TAB`, скрытый
  секрет, один буфер; `probe`, запись через `config.Service.Wizard`);
  `we config setup [<area> [<param>] [<value>]]` повторяет `/config`
  (область/мастер/прямой ввод), `keys` — мастер/прямой ввод/`--defaults`
  в `keybindings.yaml`; `--interactive` несовместим с value-флагами,
  не-TTY без флага — понятная ошибка, отмена/EOF не пишут файлы.
- SPEC: `REQ-CFG-017`, `AC-CFG-08`, `SPEC-D`/`SPEC-C`/`SPEC-Q`,
  `TRACE-MAP.tsv`/`TRACE.tsv` (180 строк, 173 PASS/7 PROC); руководство
  RU/EN, man RU/EN, READMEs пакетов, индекс.
- Тесты: `internal/config/flow_test.go`, `internal/cmd/config_interactive_test.go`,
  PTY `scripts/cli-pty-test.py` (CLI wizard на TTY, скрытый ключ),
  существующие TUI-тесты; `go test ./...` PASS; `make check` PASS
  (tmux 31/31).
- Остаток: захват комбинации клавиш в `keys` остаётся TUI-спецификой;
  коридор 0.0.1 продолжается (следующие этапы PLAN-0060).

## Сессия 2026-12-20: BUG-0018 — flood строки мастера setup (ИСПРАВЛЕН) и техдолг TD-004

- В коридорном тестировании CLI `we config setup --interactive` выявлен
  BUG-0018 (`doc/ai/bugs/0018.config-setup-wrapped-prompt-flood.md`,
  P1, ИСПРАВЛЕН): raw line-editor `internal/cliui/lineedit.go` очищал
  только текущую строку (`\r\x1b[K`), поэтому длинный промпт >80 колонок
  дублировался на каждый символ. В tmux 80x24 до фикса — 11 строк
  `Theme (`, после — один двухстрочный блок.
- Исправление `d39e58b`: `lineEditor` учитывает ширину терминала,
  хранит позиции строк/курсора, очищает блок с первой строки (`\r` +
  `\x1b[NA` + `\x1b[J`), корректно позиционирует курсор и `finishLine`;
  ошибки записи возвращаются. Регресс:
  `TestLineEditorWrappedPromptRedrawClearsPreviousRows` и tmux-проверка
  `setup_wrap_tmux_check` в `scripts/cli-pty-test.py`; артефакты
  `build/bugs/0018/`.
- По указанию Автора тестирование TUI/CLI конфигурации зафиксировано как
  техдолг `TD-004` (`doc/ai/debt/TECH-DEBT.md`, P2, ОТКРЫТ) и `PLAN-0066`
  (`doc/ai/plans/0066.plan-config-cli-tui-test-automation.md`, ЧЕРНОВИК,
  WE-0069): полная автоматизация способов управления конфигурацией,
  автодополнения, fuzz, корректности вывода (флуд, переносы, курсор) и
  подсказок (help/usage/реестр/руководства RU/EN/man).
- Проверки: `go test ./internal/cliui ./internal/config ./internal/cmd
  ./internal/tui -count=1` PASS; `make cli-pty-check` PASS; `make check`
  PASS; `debt-check` active=3 findings=0.

## Сессия 2026-12-20: BUG-0019 — мастер пишет `config.yaml` (ОТКРЫТ)

- По сообщению Автора проверен `bin/we config wizard` в tmux 80x24:
  при `WE_AGENT_DIR` с минимальным `config.yaml` (`theme: dark`, 12 байт)
  мастер после ввода `local`/`ollama`/`m1` переписал `config.yaml` до
  3174 байт (21 ключ по умолчанию + комментарии) и создал `models.yaml`;
  в выводе — `config written: .../config.yaml`. Артефакты
  `build/bugs/0019/`. Симметрично `we config set theme dark` создаёт
  `models.yaml` с `{}`.
- Первопричина: `config.Save` (`internal/config/config.go:721`) всегда
  пишет оба файла (`models.yaml` и нормализованный `config.yaml`), а
  `Service.Update`/`Wizard` вызывают его безусловно; целевой файл не
  разделён. Нарушает разделение `SPEC-B` §2.0a и `ADR-0012`/`ADR-0016`.
- Заведён `doc/ai/bugs/0019.config-wizard-rewrites-config-yaml.md`
  (P1, ОТКРЫТ); код пока не менялся; план — раздельные записи и регрессы
  на неизменность соседнего файла.

## Сессия 2026-12-20: BUG-0020 — /wizard предлагал старую модель новому провайдеру (ИСПРАВЛЕН)

- В этапе 3 коридора (добавление `bigpc-q4` через TUI `/wizard`) Автор
  обнаружил, что мастер предзаполняет новому провайдеру старую модель
  `deepseek-v4.1-flash` и поля `opencode-go` (API/URL/цены/лимиты).
- Заведён `doc/ai/bugs/0020.wizard-new-provider-keeps-old-model.md` (P1,
  ИСПРАВЛЕН): исправление `92898bc` — общий `WizardState` при изменении
  имени провайдера сбрасывает prefill оставшихся шагов к базовым
  значениям нового мастера (пустая модель требует ввода), при том же
  провайдере редактирование текущей модели сохраняется; TUI
  синхронизирует `wizardDefaults`.
- Тесты: `TestWizardStateProviderChangeResetsOldModelPrefill`,
  `TestTUIWizardNewProviderResetsOldModelDefaults`,
  `TestConfigWizardInteractiveNewProviderClearsOldPrefill`;
  `go test ./internal/config ./internal/tui ./internal/cmd -count=1` PASS;
  `REQ-CFG-016`/`TRACE-MAP.tsv`/`TRACE.tsv` обновлены; `make check` PASS.
- Коридор 0.0.1 продолжается: этап 3 можно повторить с вводом
  `bigpc-q4` (мастер теперь ожидает новую модель и базовые параметры).

## Сессия 2026-12-20: коридор 0.0.1 — этап 3 (bigpc-q4) сохранён и проверен

- Автор сохранил локальную модель `bigpc-q4/qwen4-35b-a3b` через TUI
  `/wizard` после исправления BUG-0020. Проверка ассистента
  (`build/corridor/2026-12-20-stage3-bigpc/`): `config validate` PASS;
  3 модели; `bigpc-q4` (api `openai-completions`, IPv6 endpoint,
  context-window 131072, `power-watts: 350`, `energy-price-kwh: 10`,
  `currency: RUB`, без цен облака), `default-model` остался
  `opencode-go/deepseek-v4.1-flash`, `last-model` —
  `bigpc-q4/qwen4-35b-a3b`; `auth.yaml` (0600) без записи `bigpc-q4`,
  секретов нет.
- Замечания протокола: `max-tokens` не задан; `thinking`/`tools` TUI
  `/wizard` не спрашивает (PLAN-0060 §2.6 п.4); `config.yaml` затронут
  (открытый BUG-0019). Оценка UX этапа 3 ждёт Автора; далее —
  этап 4 (`backpc-q4` через CLI).

## Сессия 2026-12-20: `D-95` — горячие клавиши меню Approval/Trust подсвечены темой

- Меню Approval/`/perm` и inline-вопрос доверия (`y`/`n`) подсвечивают
  горячие клавиши цветами темы: жирный `accent` для меню/справки,
  `success`/`error` для `y`/`n`; базовый текст меню — `text` темы;
  plain/`NO_COLOR` без ANSI.
- Проверки: `TestTrustMenuAndPromptHotkeysHighlightedByTheme`, tmux
  `UI-033` (32/32 PASS), `make check` PASS; `REQ-TUI-025/026`,
  `SPEC-T`, `TRACE*.tsv`, руководства RU/EN, `TUI-CHECKS.tsv`, `D-95`.

## Сессия 2026-12-20: BUG-0021/0022 мастера модели (ИСПРАВЛЕНЫ) и sandbox-этап 3

- По замечаниям Автора после этапа 3: `Enter` на `context-window`/
  `max-tokens` не применял указанное значение по умолчанию, а мастер не
  спрашивал `thinking`/`tools`.
- Исправление `2dfab88`: `DefaultWizardContextWindow=131072`,
  `DefaultWizardMaxTokens=32768` показываются в скобках для новой модели
  и принимаются по `Enter` (`0`/`none`/`-` — оставить незаданным;
  существующая модель сохраняет свои значения); добавлены шаги
  `thinking`/`tools` (true/false, Tab, default false), `WizardOptions`
  `ThinkingSet/ToolsSet`, очистка устаревшего `true` в `models.yaml`,
  CLI `--thinking`/`--tools[=false]`.
- Заведены `doc/ai/bugs/0021.wizard-enter-default-limits.md` (P1) и
  `doc/ai/bugs/0022.wizard-thinking-tools.md` (P2); SPEC
  `REQ-CFG-013/016`, TRACE, руководство RU/EN, PLAN-0060 обновлены.
- Тесты: `TestWizardNewModelDefaultsAndExplicitUnset`,
  `TestServiceWizardExplicitThinkingAndToolsFalse`,
  `TestConfigWizardFlagsThinkingToolsSetAndClear` + обновлённые TUI/CLI
  wizard-тесты; `go test ./internal/config ./internal/tui ./internal/cmd
  -count=1` PASS; `make check` PASS.
- Sandbox-проверка этапа 3 (`build/corridor/2026-12-20-stage3-sandbox/`):
  tmux 80x24 `/wizard` с Enter для context/max, thinking/tools=true,
  локальной энергией и save n; `config validate`/`models --json` PASS;
  отдельный sandbox `we run --model bigpc-q4/qwen4-35b-a3b --no-tools`
  вернул `OK.`; `make check` PASS. `QA-0016` §2.7.

## Сессия 2026-12-20: `D-97` — `tok/s` в статусе `Working`

- Добавлен показатель `<rate>tok/s` после `Working` в полном и компактном
  футере; скользящее окно `tps-window-seconds` (1..60, умолч. 5)
  настраивается через конфиг, `/config tps-window`, пункт 34 настроек и
  CLI `we config get/set/unset`; окно сбрасывается на запрос/завершение.
- Нормативно: `REQ-TUI-027` (`SPEC.md`, `SPEC-T`, `SPEC-B`, `SPEC-Q`),
  трассировка `REQ-TUI-027`, `QA-0001` (`UI-034`), руководства
  RU/EN и man RU/EN.
- Код/тесты: `internal/tui/tps.go` (+ `tps_test.go`), `footer.go`,
  `tui.go`, `internal/config/*`, `internal/cmd/config_kv.go`; tmux
  `UI-034` PASS; `go test ./...` PASS.

## Сессия 2026-12-20: BUG-0023 — capability `thinking` (ИСПРАВЛЕН)

- `Model.Thinking` теперь клампит запрошенный thinking-уровень для явно
  настроенных моделей: `thinking: false` → `off` без payload, `thinking:
  true` → payload; исправление `540adec` (`internal/cmd/thinking.go`,
  `run.go`, `tui.go`).
- Тесты: `TestRunThinkingClampedByModelCapability`,
  `TestClampThinkingModelCapability`; SPEC `REQ-LLM-001`, `SPEC-D` §6,
  руководства; дефект `doc/ai/bugs/0023.model-thinking-flag-not-enforced.md`
  (P1, ИСПРАВЛЕН). Артефакт `build/bugs/0023/test.log`.

## Сессия 2026-12-20: D-96 — удаление legacy single-provider (ADR-0021)

- Удалены legacy-поля `provider`/`model`/`base-url` из `Config`/
  `ModelsFile`, кода и `models.yaml` (включая `~/.we/models.yaml`);
  fallback селекторов `default-model` хранится в `default-ref`.
- `WE_PROVIDER`/`WE_MODEL`/`WE_BASE_URL` — runtime-переопределения;
  эфемерный провайдер по имени API сохранён для flag/env-only запуска;
  `config get provider|base-url` удалены, `config get default-ref` добавлен.
- Нормативно: `ADR-0021`, `D-96`, `SPEC-B` §2.0a/2.1, `REQ-CFG-012/015`,
  `SPEC-D` §6, `TRACE*.tsv`, руководства RU/EN; тесты
  `Test_LegacySingleProviderKeysRejected`,
  `Test_LegacySingleProviderKeysInModelsRejected`,
  `Test_SaveOmitsLegacySingleProviderKeys`; `make check` PASS.

## Сессия 2026-12-20: разбор прерывания сессии 145217, BUG-0024/0025 (ИСПРАВЛЕНЫ)

- Причина «сессия прерывается без ясной причины» в
  `20261220-145217-816aa3acabfa`: (а) неразрешённые redaction-плейсхолдеры
  (vault только в памяти; после возобновления старые токены не
  восстанавливались и исполнялись буквально) и отсутствие причины/длительности
  отмены bash; (б) `we tui --resume <id>` игнорировал ID, открывал picker и
  создавал новую сессию после Esc.
- `doc/ai/bugs/0024.task-failure-no-observability.md` — ИСПРАВЛЕН: отказ от
  исполнения инструмента с неразрешённым плейсхолдером (`IsError`, события),
  причина/длительность `handleBash`, `Event.DurationMs`, `duration_ms` в
  JSONL/логах, `SPEC-C` §4.0a; регрессы
  `TestUnmaskReportsUnresolvedPlaceholder`,
  `TestToolCallWithUnresolvedPlaceholderRejected`,
  `TestBashCancelResultIncludesCauseAndDuration`.
- `doc/ai/bugs/0025.tui-resume-explicit-id.md` — ИСПРАВЛЕН:
  `we tui --resume <id>` загружает указанную сессию без picker, лишние
  аргументы — код 2; регресс `TestTUIResumeExplicitIDLoadsSession`.
- Проверки: `go test ./internal/redact ./internal/core ./internal/tools
  ./internal/cmd ./internal/tui ./internal/session -count=1` PASS;
  `build/bugs/0024/test.log`; `make check` PASS.

## Сессия 2026-12-20: BUG-0026 — tool-вывод после итогового ответа (ИСПРАВЛЕН)

- `TUI`: `EventTurnEnd`/`EventUserMessage` сбрасывают накопленные
  `toolEntries` в `Intermediate:` до фиксации `Assistant:`-ответа;
  `finishExec` вычитывает очередь `execEvents` (`drainExecEvents`), чтобы
  события инструмента не терялись при гонке с `execDone`.
- Регрессы: `TestToolEntriesPrecedeAssistantAnswer`,
  `TestFinishExecDrainsQueuedEventsInOrder`, tmux `UI-035`; `REQ-TUI-023`,
  `SPEC-T` §2.1.3/§5.10 обновлены; `QA-0001` — 34/34 PASS.
- Дефект `doc/ai/bugs/0026.tui-tool-output-after-answer.md` (P1, ИСПРАВЛЕН).

## Сессия 2026-12-20: BUG-0027/0028 — TAB провайдеров в /wizard (ИСПРАВЛЕНЫ)

- `doc/ai/bugs/0027.wizard-provider-tab-completion.md` (P1, ИСПРАВЛЕН):
  шаг `provider` общего мастера по `TAB` циклически перебирает
  настроенных провайдеров (`Config.ProviderNames`,
  `WizardChoices("provider", ...)`, `WizardState.Providers`,
  `NewWizardStateForConfig`), показывает `Tab=complete`; новый провайдер
  по-прежнему вводится свободно; TUI `/wizard`/`/config provider` и CLI
  `config wizard` на общем движке.
- `doc/ai/bugs/0028.cli-completer-match-cycling.md` (P2, ИСПРАВЛЕН):
  `cliCompleter` кэширует набор совпадений, первый `TAB` выбирает первое
  совпадение (включая пустой префикс), повторный `TAB` циклически
  перебирает все, смена префикса пересобирает совпадения.
- Регрессы: `TestWizardProviderTabCompletionFromConfig`,
  `TestWizardChoicesProvidersFromConfig`,
  `TestCLICompleterCyclesMatchesFromEmptyPrefix`, PTY
  `wizard_provider_tab_pty_check`, tmux `UI-036`; `QA-0001` —
  35/35 PASS; `REQ-CFG-017`, `REQ-TUI-025`, `SPEC-T`, `TRACE*.tsv`,
  руководства/man RU/EN, `SKILL.md` (UI-001..036).
- Проверки: `go test ./...` PASS, `make check` PASS; коммиты `e3e3a7a`,
  `92d9e92` в `develop`, без push (`D-07`).

## Сессия 2026-12-20: BUG-0029 — подсветка `Assistant:` и фон строк до края (ИСПРАВЛЕН)

- В темах `dark`/`pi`: `AssistantMessageText: "38;5;231;1"` (яркий
  жирный), `AssistantMessageBg: "48;5;237"` — `Assistant:` как маркер
  категории «кто говорит» сопоставим с `You:`.
- В `renderRawAt` ANSI/markdown-строки групп с фоном дополняются
  фоновыми пробелами до `availWidth` (с учётом полосы прокрутки) через
  `fillMessageBackground`; plain-строки добиваются `paintMessageLine`.
- Регрессы: `TestAssistantThemeBrightHighlighted`,
  `TestMessageBackgroundFillsFullWidth`, tmux `UI-037` (36/36 PASS);
  `REQ-TUI-023`, `SPEC-T`, `TRACE*.tsv`, руководства RU/EN, протокол
  `0001`, `TUI-CHECKS.tsv`, `SKILL.md` (UI-001..037).
- Дефект `doc/ai/bugs/0029.tui-highlight-label-and-row-background.md`
  (P2, ИСПРАВЛЕН); `make check` PASS.

## Сессия 2026-12-20: BUG-0030 — библиотечный slog в TUI (ИСПРАВЛЕН)

- `doc/ai/bugs/0030.tui-log-message-corrupts-layout.md` (P1, ИСПРАВЛЕН):
  `yconf` пишет `INFO config file updated` через глобальный `log/slog` в
  stderr, который в raw-TUI попадал поверх редактора/футера и исчезал на
  перерисовке.
- `configureSlogSink(quiet)` (`internal/cmd/logging.go`, вызов в
  `internal/cmd/tui.go`) подавляет глобальный `slog` на время
  интерактивного TUI на TTY и восстанавливает после; line-mode/non-TTY и
  CLI сохраняют stderr-логи; `wizard saved`/`probe` остаются в транскрипте.
- Регрессы: `TestConfigureSlogSinkSuppressesTerminalLibraryLogs`, tmux
  `UI-038`; `REQ-TUI-011`, `SPEC-T` §2.2, `TRACE*.tsv`, `TUI-CHECKS.tsv`,
  `SKILL.md` (UI-001..038), `QA-0001`.

## Сессия 2026-12-20: BUG-0031 — регресс стиля Assistant после 0029 (ИСПРАВЛЕН)

- `doc/ai/bugs/0031.assistant-style-regression.md` (P1, ИСПРАВЛЕН):
  после 0029 весь ответ стал жирным `38;5;231;1` на фоне `48;5;237`;
  `Assistant:` не отличался от тела.
- Метки говорящего `You:`/`Assistant:` — общий яркий жирный стиль
  (`speakerLabelText`, цвет `UserMessageText`/`Prompt`) на фоне своей
  группы; тело ответа — обычный `assistantMessageText/Bg` без bold.
- `D-98`/`REQ-TUI-023`: иерархия ВОПРОС (контрастно) → ПРОМЕЖУТОЧНЫЙ
  ВЫВОД (бледно, muted, не контрастно) → ОТВЕТ (контрастно и отличимо);
  фон группы безусловно на всю строку целиком (пробелы + ячейка полосы
  прокрутки).
- Регрессы: `TestSpeakerLabelsShareBrightStyle`,
  `TestMessageContrastHierarchy`, `TestMessageBackgroundFillsFullWidth`,
  tmux `UI-037`; `QA-0001` (37/37 PASS); `SPEC-T`, `TRACE*.tsv`,
  `TUI-CHECKS.tsv`, `SKILL.md`, руководства RU/EN; артефакты
  `build/bugs/0031/`.
- `make check` PASS; коммит в `develop`, без push (`D-07`).

## Сессия 2026-12-20: BUG-0019 — область записи config.yaml/models.yaml (ИСПРАВЛЕН)

- `doc/ai/bugs/0019.config-wizard-rewrites-config-yaml.md` (P1, ИСПРАВЛЕН):
  `Service.Update` пишет только изменённую область через
  `SaveModels`/`SaveSettings`/`Save` (JSON-снимок `modelsPart`/`settingsPart`);
  модельные операции не трогают `config.yaml`, операции настроек не
  трогают `models.yaml`; `stripModelKeys` без legacy-ключей файл не
  переписывает; `config written:` в CLI-мастере указывает `models.yaml`;
  `Save`/`Migrate` сохранены для полной записи.
- Регрессы: `TestWizardDoesNotTouchConfigYAML`,
  `TestUpdateWritesOnlyChangedFileScope`, `TestSaveModelsAndSettingsTargets`,
  `TestSettingsUpdateDoesNotRewriteModelsYAML`,
  `TestSettingsSaveStripsLegacyModelKeys`, `TestTUIWizardWritesOnlyModelsFile`,
  `TestConfigWizardFlagsWriteOnlyModels`, `TestConfigSetDoesNotCreateModelsYAML`;
  PTY `wizard_pty_check`/`wizard_scope_clean_check`; `SPEC-B` §2.0a.
- Проверки: `go test ./...` PASS, `make check` PASS (37/37); коммит
  `6a56fd4` в `develop`, без push (`D-07`).

## Сессия 2026-12-20: коридор 0.0.1 — этапы 5–9 (функционально пройдены)

- Этап 5: default/selector CLI+TUI (last/auto/default/явная ссылка,
  `/model` Pro↔Flash, негатив bogus) PASS; BUG-0032
  (`default-ref` не удалялся `saveModelsFile`) исправлен, регресс
  `TestExplicitDefaultModelClearsPersistedDefaultRef`.
- Этап 6: темы TUI `/theme light` → CLI `config theme set dark`,
  validate PASS, негатив `nope`.
- Этап 7: права reset project → CLI `read-all` → TUI `allow write/edit
  '**'` (6 правил `**`), session не persisted; BUG-0033 (TUI
  slash-команды сохраняли quote-символы в аргументах) исправлен
  `splitCommandFields`, регресс `TestSplitCommandFieldsQuotedArgs`.
- Этап 8: `backpc-q4` CLI calibration 4096×3 PASS
  (`energy-j-per-token 0.0255437`); `bigpc-q4` TUI `/energy calibrate
  1024×1` PASS (`0.1282198`; 512×1 не получил иглу — замечание);
  `/energy show` `method: j-per-token`.
- Этап 9: validate/show/models/permissions/auth/secret scan PASS;
  6 моделей, 6 правил `**`, theme dark, default/last Flash, права
  0700/0640/0600, утечек секретов нет.
- Артефакты: `build/corridor/2026-12-20-stage5-selectors/` …
  `2026-12-20-stage9-final/`; протокол `doc/ai/qa/0016.corridor-0.0.1.md`
  §2.11–2.15; UX-оценка Автора и решение о готовности ожидают Автора.

## Сессия 2026-12-20: BUG-0034 — тема `light`, невидимый ввод (ИСПРАВЛЕН)

- В tmux воспроизведено: ввод в `light` (`38;5;235`) без фона на тёмном
  терминале невидим. Добавлены токен `Theme.Background` (YAML/JSON
  `background`), `light.Background = 48;5;255` и `applyBaseBackground`,
  покрывающий фоном все строки и пустые ячейки экрана с повторным
  применением после SGR-reset; `NO_COLOR`/plain не затронуты.
- Регрессы: `TestLightThemeBackgroundAndInputVisibility` (контраст ≥7,
  ширина 80), tmux `UI-039` (38/38 PASS); `REQ-TUI-016`, `SPEC-T`,
  `TRACE*.tsv`, руководства RU/EN, `TUI-CHECKS.tsv`, `SKILL.md`; дефект
  `doc/ai/bugs/0034.light-theme-input-invisible.md` (P1, ИСПРАВЛЕН);
  `make check` PASS.

## Сессия 2026-12-20: PLAN-0067 / ADR-0022 — единый `config` по схеме файлов (ПРЕДЛОЖЕНО)

- Указания Автора: одна настройка — один способ ввода; путь к опции
  одинаков в TUI, CLI и файле (`файл→секция→опция`); `setup`/`wizard`
  отдельно не нужны; `TAB`/`Enter`/`Esc`; паритет CLI/TUI; без обратной
  совместимости; сокращать код за счёт общих решений.
- Подготовлены `doc/ai/adr/0022-schema-addressed-config-command.md`
  (ПРЕДЛОЖЕНО) и `doc/ai/plans/0067.plan-config-schema-unified-commands.md`
  (WE-0070, ЧЕРНОВИК) с 3 проходами критического анализа; ADR/план в
  реестрах. Решение: меню — дерево с одним стволом `config` и ветками
  по файлам (`config`, `models`, `keys`, `mcp`, `permissions`, `trust`,
  `auth`), путь `<ветка>:<путь>`; `/config models` вместо `/wizard`;
  полный `TAB` на любом уровне (от голого `/config`), `Enter`/`Esc`;
  алиасы (включая `/theme`) удаляются; единый каталог/обход/
  `CompletionCycle`, паритет CLI/TUI, сокращение кода.
- Карта поверхности: `doc/ai/qa/CONFIG-SURFACE.tsv` (173 строки) +
  `doc/ai/qa/0017.config-surface.md` — все опции/поля и текущие/целевые
  способы get/set/list/show. Реализация не начата; ожидает утверждения
  Автора; SPEC-требование полного `TAB` будет внесено после завершения
  параллельной задачи lockdir (`REQ-TUI-028`/`REQ-CFG-019`).

## Сессия 2026-12-20: PLAN-0068 / ADR-0023 / D-100 — файлы блокировки конфигурации в `lock/` (ВЫПОЛНЕНО)

- Указание Автора 2026-12-20: «lock файлы конфигов в отдельном
  каталоге»; перенесены маркеры блокировки записи файлов конфигурации
  из `~/.we/` в `~/.we/lock/` (`config.yaml.lock`, `models.yaml.lock`);
  проектные — `.we/lock/`.
- Реализация: `internal/config/lock.go` (`withConfigLock` через
  `yconf.WithLock`, рабочая копия `lock/.work-*` для
  `Rewrite`/`Migrate`, `atomicWriteConfig` с владельцем/правами/`fsync`
  каталога, сохранение симлинков и `<file>.bak` рядом с файлом
  конфигурации), `atomic_unix.go`/`atomic_windows.go`;
  `Save*`/`Migrate`/`RecordLastModel` переведены на обёртку, устаревшие
  `*.lock`/`*.lock.held` удаляются при следующей записи.
- Спецификация: `REQ-CFG-018`, `AC-CFG-09`, `SPEC-B/D/Q`,
  `GLOSSARY.md`, `TRACE-MAP.tsv`/`TRACE.tsv` (182 rows), руководство и
  man RU/EN; PLAN-0068, `ADR-0023`, `D-100`, протокол
  `doc/ai/qa/0018.config-lock-directory.md`.
- Проверки: `go test ./... -count=1` PASS, `go test -race` (config)
  PASS, `make check` PASS (tmux 38/38), Windows/arm64 cross-build PASS;
  артефакт `build/lockdir/`. Push не выполнялся (`D-07`).

## Сессия 2026-12-20: ADR-0022/D-99 — старт реализации, этап 4.2 `pkg/menu` (В РАБОТЕ)

- Автор утвердил реализацию ADR-0022/PLAN-0067 и уточнил: `/theme`
  или `/lang` можно позже включить как алиасы к `/config theme` и
  `/config lang`; поддержку алиасов заложить в движок; CLI может
  использовать практически тот же синтаксис с `/`.
- Реализован публичный `pkg/menu` (stdlib-only, без `internal/*`/IO/
  ANSI/YAML): `Tree`/`Node`/`Kind`/`ValueKind`, валидация,
  `AddAlias`/`ResolveAlias`/`Resolve`, `NormalizeToken` (необязательный
  ведущий `/`), `Source`/`Selector`/`Actioner`, `Session`
  (`Goto/Enter/Back/Cancel/Input/Cycle/Submit/Unset`), структурированный
  `View`/`Item` с `(i/N)`, `TAB`-цикл без пробела/закрытия, fail-closed
  ошибки, скрытые секретные листья; black-box/fuzz-тесты
  `pkg/menu/menu_test.go`.
- Обновлены ADR-0022 (принят, round 5), PLAN-0067 (статус В РАБОТЕ,
  этап 4.2 выполнен), SPEC (`REQ-TUI-005`, `REQ-TUI-028`,
  `SPEC-T` §5.3b): активная поверхность без алиасов, движок готов к
  явным алиасам; следующий этап — каталог дерева/`Source` в
  `internal/config` и адаптеры CLI/TUI.

## Сессия 2026-12-20: SPEC/ADR — дерево `config` и полный `TAB` (ПРЕДЛОЖЕНО)

- ADR-0022 и PLAN-0067 уточнены по указаниям Автора: меню — **дерево**
  `config → ветка (файл: config, models, keys, mcp, permissions, trust,
  auth) → секция → опция/значение`; путь `<ветка>:<путь>` одинаков в
  TUI/CLI/файле; `/config models` — единый вход моделей/провайдеров/
  credential вместо `/wizard`/`/config provider`/`/energy`; `/theme` не
  алиас; `setup` отсутствует; полный `TAB` на любом уровне от голого
  `/config` (`TAB`/`Enter`/`Esc`), одинаково в TUI и интерактивном CLI.
- `doc/ai/qa/CONFIG-SURFACE.tsv` — 173 строки всех опций/полей с текущими
  (CLI/TUI) и целевыми get/set/list/show; сводка
  `doc/ai/qa/0017.config-surface.md`.
- SPEC: `REQ-TUI-005` переписано на дерево/пути/`TAB`, `REQ-TUI-022`
  дополнено, `SPEC-T` §5.3b и `SKILL.md` обновлены; коммит `4d9d544`
  (совмещён в дереве с lockdir-задачей `a3700be`). Реализация не начата;
  ожидает утверждения Автора (`D-99` проект). Push не выполнялся (`D-07`).

## Сессия 2026-12-20: ADR-0022 — `pkg/menu` и `/model` на общем ядре (ПРЕДЛОЖЕНО)

- Предложение Автора: обобщённый движок меню — отдельная публичная
  библиотека `pkg/menu` (переименована из `pkg/configmenu`, т.к. покрывает
  и меню действий). Только stdlib; без `internal/*`, IO/ANSI/YAML/
  секретов; дерево/узлы/`Session`/`TAB`-цикл/`View`/`Source`/формы/
  selection-режим. Схема/валидация/запись — `internal/config`, ввод/
  рендер — `internal/cliui`/`internal/tui`.
- `/model` использует `pkg/menu` в режиме выбора (не ручной picker),
  остаётся действием вне дерева `config`, меняет активную модель сессии/
  runtime `last-model`, не `models:default-model`; Ctrl+S-save-default
  удаляется. В перспективе тот же движок для `/thinking`/`/scoped-models`/
  `/resume`/`/tree`.
- Обновлены ADR-0022 (round 4), PLAN-0067 (этап 4.2, тесты/fuzz/риски/
  вопросы), `doc/ARCHITECTURE.md`; реализация не начата; ожидает
  утверждения Автора. Push не выполнялся (`D-07`).

## Сессия 2026-12-20: CODING-STANDARD §17 — наставление агентам

- Причина игнорирования §17: правила не было в обязательных входных
  инструкциях (`AGENTS.md` §2 только ссылался на стандарт,
  `doc/loop-prompt.md` перечислял лишь `go build/gofmt/go vet` без
  `make check`/`blanklines-check`, `agents/README.md` не требовал
  актуальной ветки); устаревший worktree `feat-tui-editor` не содержит
  §17/`tools/blanklines` (108 находок).
- Обновлены `AGENTS.md` (§2, §4, §5, §7 п.16, §9), `doc/loop-prompt.md`,
  `agents/README.md` (правило 9), сообщение `tools/blanklines` (ссылка на
  §17) и тест; `make check` PASS, `blanklines-check` — ok (384 файла).

## Сессия 2026-12-20: BUG-0035 — субагент не наследует модель родителя (ИСПРАВЛЕН)

- В сессии `we` инструмент `agent` без явной модели падал с
  `config: invalid model reference "deepseek-v4.1-flash" (want
  provider/model[:thinking], last, default, or auto)`: `core/loop.go`
  передаёт в `SubagentRequest.ParentModel` голый `core.Options.Model`,
  а `internal/cmd/subagent.go` отдавал его в `config.Resolve`, который
  ждёт `provider/model[:thinking]`.
- Исправление: `subagentParentRef` в `internal/cmd/subagent.go` (ссылки и
  селекторы `last`/`default`/`auto` как есть; голый идентификатор ищется
  по `cfg.ListModels()` с приоритетом провайдера `last-model` →
  `default-model`; ненайденный — явная ошибка). Контракты
  `SubagentRequest.ParentModel`/`core.Options.Model` не менялись.
- Регресс `TestSubagentRunnerInheritsBareParentModel` (падал ДО фикса,
  PASS после), `go test ./internal/cmd ./internal/core ./internal/agent`
  PASS, `make check` PASS; `REQ-AGENT-003` в `TRACE*.tsv` дополнен тестом.
- Дефект `doc/ai/bugs/0035.subagent-parent-model-bare-id.md` (P1,
  ИСПРАВЛЕН), артефакты `build/bugs/0035/`. Push не выполнялся (`D-07`).

## Сессия 2026-12-20: встроенный веб-поиск (D-102, ADR-0025)

- Зафиксировано документально/в SPEC (код ещё не менялся): встроенные
  `web_search`/`web_fetch` в базовом Go-коде, выключены по умолчанию,
  `/web on|/web off`, сессионное `web-tools-state`, поиск без API-ключей
  (DuckDuckGo HTML/опционально SearXNG), SSRF/лимиты/права/офлайн/прокси/
  redaction. См. `ADR-0025`, `D-102`, `REQ-TOOL-004`, `REQ-SEC-049`,
  `AC-TOOL-001`, IDEA `I-21`, FEATURES, FAQ; `PARITY.tsv` P-039 planned.
- Открыто: реализация Go-кода и тесты по `AC-TOOL-001`; `doc/ai/adr/`
  `0024`/`0025` приняты, `make check` — после завершения параллельных
  задач/синхронизации `TRACE*.tsv`.

## Сессия 2026-12-20: HTTP/SOCKS5 прокси (WE-0072, D-101, ADR-0024)

- Реализована поддержка HTTP и/или SOCKS5 прокси глобально
  (`http-proxy` в `config.yaml`), для провайдера
  (`providers.<name>.proxy`) и модели
  (`providers.<name>.models.<id>.proxy`) с приоритетом модель > провайдер
  > глобальный; форматы `http://[user:password@]host[:port]` (порт по
  умолчанию 3128) и `socks5://[user:password@]host[:port]` (1080),
  авторизация логином/паролем и анонимный прокси; пустые значения
  наследуют следующий уровень, при всех пустых действует
  `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`.
- Публичный stdlib-only `pkg/proxy` (SOCKS5-часть адаптирована из
  `cnet/pkg/proxy/socks5`, ревизия `ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee`):
  разбор/валидация/редактирование URL, HTTP-прокси через
  `http.Transport.Proxy` (обычные запросы и `CONNECT`, Basic
  `Proxy-Authorization`), SOCKS5 `CONNECT` RFC 1928/1929 (no-auth и
  username/password, `ATYP=domain`, `context`/таймауты, очистка дедлайна
  рукопожатия, ошибки без пароля/URL).
- `internal/config`: `Config.HTTPProxy`, `Provider.Proxy`, `Model.Proxy`,
  `Resolved.Proxy`, fail-closed валидация, YAML/JSON round-trip с
  комментариями, CLI/TUI-паритет (`config set/get/unset http-proxy`,
  `provider|model add|edit --proxy`, `config wizard --proxy/--provider-proxy`,
  шаги мастера `provider-proxy`/`proxy`, область `/config http-proxy`,
  подсказки форматов/портов/анонимного варианта, маскирование echo и
  чувствительных полей меню, redacted `get`).
- `internal/llm.ProviderSpec.Proxy`/`Resolved.Proxy` подключён во всех
  вызовах `NewClient` (run, субагенты, TUI executor/summarizer,
  калибровка); `WE_OFFLINE` блокирует не-loopback цели до прокси,
  TLS-проверка сохранена, custom `HTTPClient` имеет приоритет. Узкое
  исключение `internal/llm -> pkg/proxy` зафиксировано в
  `ARCH-RULES.tsv`/`doc/ARCHITECTURE.md`; новых внешних модулей нет.
- Обновлены IDEA, FEATURES/FAQ (RU/EN, кратко), SPEC (`REQ-CFG-020`,
  `REQ-LLM-015`, `REQ-SEC-024`, `AC-CFG-10`, `SPEC-B/C/D/F/T/Q`),
  `pkg/EXTERNAL.md`, руководства RU/EN, man-страницы, `ADR-0024`,
  `D-101`, `PLAN-0069`, протокол `doc/ai/qa/0019.http-socks5-proxy.md`;
  `IDEA.pdf`/`FEATURES.pdf` пересобраны.
- Проверки: профильные тесты `pkg/proxy`, `internal/config`,
  `internal/llm`, `internal/cmd`, `internal/tui`, `internal/calibrate` —
  PASS (`build/proxy/test.log`), `go test -race` этих пакетов — PASS
  (`build/proxy/race.log`), `go vet ./...`, `blanklines-check`,
  `confdocs-check`, `arch-check`, `check-external` — PASS. Полный
  `go test ./...`/`make check` в общем дереве пока упирается в
  параллельную незавершённую миграцию CLI/TUI-поверхности (`./e2e`
  E2E-015: `/perm`, `/wizard`, `/redaction`), к прокси не относящуюся;
  после слияния параллельных задач требуется повторный полный прогон.

## Сессия 2026-12-20: BUG-0036 — обрыв `max-tokens` терял работу (ИСПРАВЛЕН, вариант A)

- `doc/ai/bugs/0036.max-tokens-continuation-aborts-run.md` (P1,
  ИСПРАВЛЕН, `D-103`): при `StopReason == "max_tokens"` ядро больше не
  завершает ход фатальной ошибкой.
- `internal/core/agent.go`: видимый оборванный текст сохраняется в
  истории и продолжается в том же ходе без инструментов (служебный
  user-промпт, лимит `maxTruncatedContinuations = 8`, дельты/итог
  склеиваются, один `turn_end`); оборванный `tool_use` не исполняется,
  его `Input` санитизируется (`{}` при невалидном JSON), модель получает
  `tool_result` с `IsError: true` и указанием переиздать вызов частями,
  инструменты остаются доступны; thinking-only/пустой обрыв — прежняя
  явная ошибка без сохранения пустого turn; исчерпание лимита
  продолжений — явная ошибка с сохранением частичной истории/текста.
- Дефолт `max-tokens` поднят `8192 → 32768` (`internal/config/defaults.go`,
  `internal/core/defaults.go`, согласовано с `DefaultWizardMaxTokens`).
- Регрессы (`internal/core/loop_test.go`, `internal/config/config_test.go`,
  `internal/cmd/run_thinking_test.go`): `TestRun_MaxTokensPartialTextContinuesInSameRun`,
  `TestRun_MaxTokensContinuationBudgetBounded`,
  `TestRun_MaxTokensTruncatedToolCallReturnsToolErrorAndContinues`,
  `TestRun_MaxTokensTruncatedToolCallBudgetBounded`,
  `TestRun_MaxTokensTruncatedThinkingOnlyReportsLimit` (без изменений),
  `Test_DefaultMaxTokens`; артефакты `build/bugs/0036/`.
- `REQ-SEC-038`/`REQ-TUI-013` (`SPEC-F`/`SPEC-T`), `TRACE*.tsv`,
  руководства RU/EN, `DECISIONS.md` (`D-103`), `AGENT-LOG.md` обновлены.
- Проверки: `go test ./internal/core ./internal/config ./internal/cmd
  ./internal/tui ./internal/llm -count=1` PASS; `blanklines-check`,
  `confdocs-check` PASS; коммит `1c4ad83`; полный `make check`
  блокирован commands-check незавершённой параллельной миграцией
  команд ADR-0022; push не выполнялся (`D-07`).
## Сессия 2026-12-20: `cost:` после `model:` в `Working` и контракт строк футера (WE-0074)

- По указанию Автора реализовано: в полном футере (80x24+) во время
  работы модели (`Working`/`Retrying`) первая строка после `model:...`
  показывает `  cost:...` при настроенном тарифе и только если вся
  строка 1 вместе с полем помещается в ширину терминала без переноса/
  усечения; иначе (и без тарифа) поле на строке 1 отсутствует; в режиме
  ввода `cost:` остаётся на строке 2.
- Содержимое и порядок строк полного/компактного футера в режимах работы
  и ввода явно зафиксированы: `REQ-TUI-029`, `D-104`, `SPEC-T`
  §2.1.6/5.7, `AC-TUI-01`, `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv`
  (185 строк: 177 PASS/1 PLANNED/7 PROC), `TUI-CHECKS.tsv` (`UI-040`),
  SKILL, `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`), руководство RU/EN, план
  `0070`.
- Реализация/тесты: `internal/tui/footer.go` (`fullFooterLines`,
  `footerSegmentsWidth`), `TestBusyFooterShowsCostAfterModelOnlyWhenItFits`,
  tmux `UI-040`; `go test ./internal/tui -count=1`, `make build`,
  `python3 scripts/tui-tmux-test.py --bin bin/we --out build/tui-tmux`
  (39/39 PASS), `make trace-check`, `make glossary-check`,
  `docs-i18n-check`, `make blanklines-check`, полный `make check`
  (`AI_RND=/home/user/work/ai-rnd`) — PASS. Пуш не выполнялся (`D-07`).
- Остатков/открытых вопросов по задаче нет.

## Сессия 2026-12-20: реализация встроенного веб-поиска (D-102, ADR-0025)

- Реализованы `web_search`/`web_fetch` в `internal/tools` (SSRF/лимиты/
  DuckDuckGo/SearXNG/офлайн/прокси), `/web on|off` в TUI, сессионное
  `web-tools-state`, CLI `--tools +web_search,+web_fetch`; тесты
  `internal/tools`, `internal/session`, `internal/cmd`, `internal/tui`;
  `TRACE-MAP`/`PARITY` обновлены (`AC-TOOL-001` PASS, P-039 match).
- Остаточные/независимые проблемы: `make check`/`go test ./...` — E2E-015
  (параллельная задача TUI-команд/скрипта tmux) и manual/man removed-commands
  drift; push не выполнялся (`D-07`).

## Сессия 2026-12-20: BUG-0117/0038 — редактор: мягкий перенос и Ctrl+J (ИСПРАВЛЕНЫ)

- `doc/ai/bugs/0117.tui-editor-softwrap-arrows.md` (P1): `Up/Down` в поле
  ввода `we` не двигали курсор по мягко перенесённым визуальным строкам
  одной логической строки (работали только по `\n`); pi 1.10.0 в tmux
  двигает по визуальным строкам с «липкой» колонкой, `Up` на первой
  визуальной строке при колонке >0 → начало логической строки, `Down` на
  последней → конец логической строки/история.
- `doc/ai/bugs/0118.tui-editor-ctrl-j-newline.md` (P1): `Ctrl+J` вставлял
  `\n`, но `wrapEditorInput` терял завершающую пустую визуальную строку —
  курсор возвращался в начало строки, поле ввода не расширялось по
  вертикали; pi показывает пустую вторую визуальную строку и курсор на ней.
- Исправление: `internal/tui/layout.go` — общая карта визуальных строк
  (`editorVisualRows`, `editorCursorLayout`, завершающий `\n` сохраняет
  пустую строку, курсор на границе мягкого переноса — на следующей
  визуальной строке); `internal/tui/editor.go` — `moveUp`/`moveDown` по
  визуальным строкам с «липкой» колонкой (таблица pi), история только на
  первой/последней визуальной строке; `internal/tui/tui.go` — поля
  `preferredVisualCol`/`preferredVisualSet`.
- Тесты: `internal/tui/editor_visual_move_test.go`
  (`TestSoftWrapUpDownMovesVisualRows`, `TestSoftWrapStickyVisualColumn`,
  `TestSoftWrapUpDownHistory`, `TestSoftWrapDownMovesToLineEnd`,
  `TestCtrlJInsertsVisibleNewlineRow`, `TestWrapEditorInputCursorPositions`)
  — PASS; `go test ./internal/tui -count=1` PASS; tmux `UI-041` и `UI-042`
  PASS (паритет с pi 1.10.0), `UI-028` обновлён (внешний редактор с `\n` в
  конце файла → 2 визуальные строки, линейки `[18,21]`, курсор `(0,20)`).
- Артефакты: `build/bugs/0037/{repro-before,repro-after,pi-reference}.log`,
  `build/bugs/0038/{repro-before,repro-after}.log`,
  `build/tui-tmux/UI-041.*`, `UI-042.*`, `report.json`.
- Полный `make tui-tmux-check` на момент закрытия: падения несвязанных
  in-progress изменений других задач общего дерева (команда `/wizard`,
  `/redaction`, циклинг Tab-автодополнения); сам `make check` — см. отчёт
  сессии. Остаточное отличие: перенос редактора `we` по рунам, не
  word-aware (вне минимального диффа).

## Сессия 2026-12-20: ADR-0022/PLAN-0067 — синхронизация документации этапов 4.3–4.6 (4.7 в работе)

- Синхронизированы документы под реализованные этапы 4.2–4.6 ADR-0022:
  единое дерево `config` (ветки `config`/`models`/`keys`/`mcp`/
  `permissions`/`trust`/`auth`, путь `<ветка>:<путь>`, полный
  `TAB`/`Shift+Tab`/`Enter`/`Esc`), CLI `we config` (интерактивный обход,
  `get|set|unset <ветка:путь>` с необязательным ведущим `/`,
  `show|validate|reload`, ветки и операции), TUI `/config` (то же дерево,
  `/config models`, `/config keys`, скрытые секретные листья `/config
  auth`, `/model` на `pkg/menu` без изменения `models:default-model`).
  Удалены устаревшие упоминания `/theme`, `/lang`, `/wizard`, `/energy`,
  `/hotkeys`, `/perm`, `/mode`, `/full-access`, `/redaction`, `/trust`,
  `/mcp`, `/login`, `/logout`, `/setup`, `/settings`, `we models/perm/
  trust/auth/mcp/redaction`, `config wizard/setup/theme/provider/model`,
  `app.model.save`/Ctrl+S-сохранения default; активные алиасы пусты,
  движок поддерживает явные алиасы (`Tree.AddAlias`/`ResolveAlias`).
- Документы: `doc/SPEC/SPEC.md` (`REQ-CLI-003`, `REQ-TUI-001/002/005/
  012/015/025/026/027`, `REQ-CFG-007/009/011/013/014/016/017/020`,
  `REQ-LLM-011`, `REQ-SEC-003`), `SPEC-T` (§1.2/2.1.4/2.1.7/2.4/3.2/4.2/
  5.3a/5.3b/5.4–5.7/6/7), `SPEC-Q` (`AC-CFG-03/05/06/08/10`,
  `AC-TUI-02`, `AC-CLI-03`, `AC-SEC-02/04`), `SPEC-H` (без новых REQ/AC),
  `TRACE-MAP.tsv`/`TRACE.tsv` (`make trace`: 190 строк, PASS=183/PROC=7),
  `doc/ai/qa/0017.config-surface.md` и `CONFIG-SURFACE.tsv` (target-
  колонки, удалённая строка `app.model.save` сохранена как историческая),
  `PARITY.tsv` (строки P-001/007/010/016/018/019/021/027/032),
  `DECISIONS.md` (`D-99` — добавлена запись о 4.3–4.6 без переписывания
  истории), `plans/README.md`, PLAN-0067 (4.7 — в работе, известные
  результаты/остатки), ADR-0022 (статус исполнения/4.7), `adr/README.md`.
  Параллельные требования proxy/web-search/cost/lock/softwrap сохранены.
- Проверки этой сессии: `go test ./pkg/menu ./internal/config ./internal/tui
  ./internal/cmd -count=1` PASS; `make glossary-check`, `make docs-i18n-check`,
  `make man-check`, `make trace`, `make trace-check`, `make confdocs-check`,
  `make blanklines-check` PASS. По журналу задачи CLI/TUI PTY-тесты PASS;
  `tui-tmux-check`, синхронизация руководств RU+EN/man/golden и
  `commands-check` — финализируются в 4.7 (другие исполнители). Push не
  выполнялся (`D-07`), коммит — по решению Автора/оркестратора.

- Финализация 4.7 (2026-12-20): `scripts/tui-tmux-test.py`/`TUI-CHECKS.tsv`
  обновлены (43/43 PASS, добавлены UI-043/044 — дерево `/config` и
  `TAB`-цикл значений), руководства RU+EN/man синхронизированы,
  `commands-check` PASS (negative-check старых команд), `go test ./...`
  (включая `e2e` 17/17) PASS, `make check` PASS (включая tmux 43/43,
  PTY, docs-i18n, glossary, trace, arch, secdev, safe-go-scan); отчёт —
  PLAN-0067 §9, протокол `doc/ai/qa/0020.config-tree.md`; push не
  выполнялся (`D-07`).

- Доисправление консистентности (2026-12-20): TUI `/config config redaction status|preview` реализован и покрыт `TestConfigRedactionStatusAndPreview` (ранее документация обещала путь, а TUI возвращал `unknown config operation "redaction"`); статус/preview совпадают с CLI; `doc/ai/qa/0020.config-tree.md`, `0001.tui-pi-parity.md`, `SPEC-T` синхронизированы.

## Сессия 2026-12-20: закрытие остатка техдолга WE-0072 (HTTP/SOCKS5 прокси)

- После завершения параллельных задач (ревизия `11dbf43`, полный
  `make check` PASS) закрыт остаток WE-0072, ранее записанный в
  `TD-003`/`TD-004`: добавлены прямые mock-proxy тесты исполнения запроса
  в TUI line-mode и compaction-суммаризатора (`TestTUIExecutorAndCompactionSummarizerUseResolvedProxy`),
  `WE_OFFLINE` для SOCKS5 (`TestNewClientOfflineBlocksBeforeSOCKS5Proxy`),
  передача percent-encoded credentials HTTP-прокси в transport
  (`TestHTTPProxyPercentEncodedCredentialsTransport`).
- Записи об остатке WE-0072 удалены из описаний `TD-003`/`TD-004`,
  журнал `doc/ai/debt/TECH-DEBT.md` дополнен; сами `TD-003`/`TD-004`
  остаются активными по исходному (непрокси) объёму. Протокол
  `doc/ai/qa/0019.http-socks5-proxy.md` обновлён: полный `make check`
  PASS (tmux 43/43, e2e 17/17), профильные тесты и race PASS,
  `debt-check` PASS (`active=3`, `findings=0`).

## Сессия 2026-12-20: BUG-0039 — `cost:` в футере обновляется live

- Добавлено `core.EventUsage` (накопленный usage текущего Run после
  каждого вызова провайдера); TUI обновляет `cost:` в `Working` из
  `liveUsage` и оценки текущей итерации до точного usage, без двойного
  счёта после завершения Run. Документ `doc/ai/bugs/0039.tui-cost-live-update.md`;
  тесты `TestAgentEmitsUsageEventPerProviderCall`,
  `TestBusyCostUpdatesFromUsageEventsAndStreamEstimate`.

## Сессия 2026-12-21: автоматический коридорный прогон 0.0.1 (ADR-0022)

- По указанию Автора методика (PLAN-0060) и QA-0016 переписаны
  заново под единое дерево `config` без устаревших команд; прежние
  редакции — в истории git.
- Добавлен `scripts/corridor-test.py`: чистый старт, 3 облачные + 4
  локальные модели (TUI `/config models add` + CLI `config models add`),
  `default`/`last`/`auto` + `/model`, темы, права, энергия, живой smoke,
  финальная приёмка и скан секретов; ключи — только stdin.
- Автопрогон `build/corridor/2026-12-21-auto` — `CORRIDOR: PASS (26.1s)`
  на чистой сборке `we 0.0.1+0129bd5`: 7 моделей / 6 провайдеров,
  `default-model`/`last-model` = `opencode-go/deepseek-v4.1-flash`, 6
  project-правил `**`, темы light/dark, 4 локальные калибровки
  `energy-j-per-token > 0`, `secret_leaks: []`.
- Наблюдение: `deepseek/deepseek-flash` настроен и валиден, живой запрос
  вернул внешний HTTP 402 `Insufficient Balance`; OpenCode Go Flash/Pro и
  все 4 локальные модели ответили `OK`.
- Обновлены `TODO.md` (WE-0063 закрыт), `doc/ai/plans/README.md`,
  `AGENT-LOG.md`; push/тег/merge не выполнялись (`D-07`).

## Сессия 2026-12-21: BUG-0040 — курсор вне поля ввода при pending-зоне

- Исправлен `renderRawAt` (`internal/tui/tui.go`): позиция курсора и
  `editorRow`/`editorTop` учитывают pending-зону (`Steering:`/`Follow-up:`)
  и `widgetAbove` над редактором (`editorTop = visible + pendingHeight +
  widgetAboveHeight + 2`). Симптом: во время `Working` после `/web on` и
  постановки steering в очередь курсор уходил на строку
  `Alt+Up return queue · Esc abort` (tmux 80x24: `(0,18)` вместо
  `(0,20)`). Регресс `TestCursorRowWithPendingZoneAndWidgetAbove`; документ
  `doc/ai/bugs/0040.tui-cursor-outside-editor-pending-zone.md`, артефакты
  `build/bugs/0040/repro-{before,after}.log`; `go test ./...` PASS.

## Сессия 2026-12-21: промежуточный аудит SPEC 0.0.1 (0072) и догонный план (0073)

- Аудит `doc/ai/audit/0072.interim-spec-compliance-audit.md` (коммит
  `0129bd5`): зафиксированы пробелы SPEC — частичные MUST
  `REQ-TUI-011/014/015/016/017/018`, `REQ-EXT-001`, `REQ-TOOL-001`
  (`defaultTools`), `REQ-CFG-001/009`/`INV-CFG-001`, `REQ-CLI-005`
  (man подкоманд); 28 `AC-*` отсутствуют в `TRACE-MAP.tsv` из-за
  `-[0-9]{3}` в `tools/spectrace`; нет `PARTIAL/OPEN`-строк и
  `doc/ai/quality/EVIDENCE.tsv`; `PARITY.tsv`/`SPEC-I` устарели;
  `make check`/`go test ./...` при этом PASS.
- Заведён контрольный «догонный» план
  `doc/ai/plans/0073.plan-catchup-spec-gaps.md` (WE-0075): срезы
  S0–S6, контрольные счётчики C1–C16, порядок возврата после перерыва,
  журнал продвижения; `TODO.md` и `doc/ai/plans/README.md` обновлены.
- На `develop` `d59f660` ключевые пробелы аудита перепроверены —
  остаются (28 AC, `defaultTools`, OSC/Kitty/markdown, события
  расширений, man подкоманд, тег `v0.0.1` отсутствует).
## Сессия 2026-12-21: текстовые tool-call конверты и запрет «тихой остановки» (WE-0076)

- По указанию Автора доработано ядро: ответ модели без структурированных
  `tool_use`, весь текст которого — распознаваемый конверт
  `<tool_calls><tool_invoke name="..."><parameter name="...">`, больше не
  становится молча финальным ответом.
- Валидные вызовы нормализуются в структурированные `tool_use`
  (`internal/core/text_tool_calls.go`, XML-сущности, типы по JSON Schema,
  лимиты 1 MiB/64/128, уникальные id) и исполняются через обычные
  права/approval/redaction/лимиты; некорректный/неполный/неподдерживаемый
  конверт даёт явную ошибку `error: core: model returned textual tool-call
  markup ...; not executed: ...` без исполнения с сохранением
  usage/частичной истории. Обычный текст с тегами (не весь ответ —
  конверт) остаётся финальным ответом.
- TUI `EventTurnEnd` использует `ev.Delta` как источник истины: пустой
  Delta снимает стримленный конверт и не коммитит его в транскрипт.
- SPEC/учёт: `REQ-LLM-016`, `D-106`, `SPEC-T` §5.7, `SPEC-F`
  (`REQ-SEC-038`), `TRACE*.tsv` (191 строка: 184 PASS/7 PROC),
  `TUI-CHECKS.tsv` (`UI-046`), SKILL, `QA-0001` (`doc/ai/qa/0001.tui-pi-parity.md`)
  (45/45), `PLAN-0074`, `BUG-0041`, руководства RU/EN, `plans/README.md`.
- Проверки: `go test ./internal/core ./internal/tui -count=1`,
  `go test ./... -count=1`, tmux 45/45 PASS (`UI-046`),
  `AI_RND=/home/user/work/ai-rnd make check` PASS, `make trace-check` PASS.
  Пуш не выполнялся (`D-07`).
- Остаток: иные форматы текстовых конвертов (кроме `<tool_calls>`/
  `<tool_invoke>`) дают явную ошибку; восстановление только когда весь
  ответ — конверт.

## Сессия 2026-12-21: наблюдение за субагентами в TUI (WE-0075, PLAN-0072)

- Завершён `PLAN-0072` (ветка `fix/0037-subagent-usage`) после
  прерывания сессии `20261220-184831`: этапы 1–2 (`0634d49`) — события
  субагентов в `internal/core`/`internal/cmd`; этапы 3–10 реализованы в
  `internal/tui/subagent.go` + `tui.go`/`footer.go`/`editor.go`
  (bounded-транскрипт ≤2000 строк, бейдж `sub:` busy/input fit-or-drop,
  полоса вкладок с глифами/сворачиванием/hit-зонами, live-пикер
  `subagents>`, read-only вкладка с полным/компактным футером
  наблюдения, клавиши `app.subagent.*` и мышь), подключение
  `SubagentEvents` в `internal/cmd/tui.go` и JSONL
  `subagent_start`/`subagent_end`/`agent_id`/`agent_role`.
- Тесты: `internal/tui/subagent_test.go` (`TestFooterSubagentBadge*`,
  `TestSubagentView*/TabBar*/Picker*/KeybindingDefaults`),
  `internal/cmd/subagent_json_test.go`; tmux `UI-047`
  (`scripts/tui-tmux-test.py`, `TUI-CHECKS.tsv`).
- Документация: `TRACE-MAP.tsv`/`TRACE.tsv` (`REQ-AGENT-005`,
  `REQ-TUI-030..032` PASS; `AC-TUI-04` остаётся в догонном PLAN-0073),
  `SPEC-D` §7, руководства/man RU+EN, SKILL, протокол
  `doc/ai/qa/0022.subagent-observation.md`, `PLAN-0072` ВЫПОЛНЕНО.
- Проверки: `go test ./...`, `make trace-check`, `make tui-tmux-check`
  (45/45, 3 pi-SKIP при `--no-compare-pi`), `make check` PASS; push не
  выполнялся (`D-07`).

## Сессия 2026-12-21: PLAN-0072 — усиление качества наблюдения за субагентами

- Ядро (`0ae9631`): параллельные вызовы `agent` при не-nil `Approver` —
  последовательный preflight подтверждений/авторизации и выдачи id, затем
  параллельный запуск субагентов; тест
  `TestRun_ParallelSubagentsWithApprover`.
- TUI: live-потоки субагента ограничены 256 KiB, транскрипт ≤2000 строк;
  поиск по транскрипту активной вкладки (включая read-only субагента) и
  блокировка bracketed paste в наблюдении (`48fce0e`, `7e0dbe3`);
  детерминированный порядок вкладок/пикера по `id` при параллельных
  событиях (`f0d5565`); усиленные unit-тесты (`7d162b5`, `1c1b152`).
- tmux `UI-047` проверяет параллельный запуск (`sub:2/2` → `sub:1/2`,
  вкладки `●`/`✓`); документация: PLAN-0072 §6, ADR-0026 §6, протокол
  `0022`, `TUI-CHECKS`, `SPEC-T`, `TRACE*`, руководства/man RU/EN
  (`7076f9e`). Проверки: `go test ./internal/core ./internal/tui`,
  `make trace-check`, `UI-047` PASS; push не выполнялся (`D-07`).

## Сессия 2026-12-21: выполнение PLAN-0073 (S0–S6), закрытие пробелов SPEC 0.0.1

- S0: `tools/spectrace` `idRe` `-[0-9]{2,3}` + тест; 28 AC добавлены в
  `TRACE-MAP.tsv`/`TRACE.tsv`; создан `doc/ai/quality/EVIDENCE.tsv`;
  `SPEC-H` §3 дополнен `PARTIAL`/`OPEN`.
- S1: актуализированы `PARITY.tsv` (P-018 sandbox, P-023/P-029 match,
  0 planned), `SPEC-I` (`OPEN-02/09` закрыты фактами, `OPEN-03` —
  `D-107`), `PLAN-0067` §4.7 и `plans/README.md`.
- S2: `tools.defaultTools`/`allow`/`deny` (pi-правила, CLI-фильтр),
  полная схема `SPEC-B` §2/`SPEC-T` §6 с pi-алиасами и секциями
  (sessions/paths/extensions/retry/timeout/pi-настройки), 265 строк
  `CONFIG-SURFACE.tsv`, `make confdocs-check`/`commands-check`.
- S3: тема — полный набор семантических токенов, OSC 10/11/4/2031,
  auto-тема, dim; markdown — таблицы/italic/strike/подсветка/OSC 8/133/
  LaTeX-Mermaid fallback; OSC 133-переходы, half-page, выделение/
  copy-on-select/правый клик/scrollbar drag; `/resume` поиск/scope/
  sort/named/rename/delete и `/tree` метки/время/fold/фильтры/поиск;
  regular-рендер без alt-screen/правил, suspend/сигналы, Kitty 1+2+4 +
  modifyOtherKeys, software cursor/IME; custom overlays, renderers,
  multiline `ui.editor`, UI API Go/Python; `TUI-CHECKS.tsv` UI-048..055,
  `QA-0001`, SKILL; tmux 46/46 PASS.
- S4: capability-хост `internal/cmd/ext_host.go` для Lua/Go/Python;
  события `SPEC-D` §5.6 из core/cmd/TUI/RPC; `provides`/providers/
  renderers; long-флаги расширений в CLI (`REQ-CLI-004`); команды в
  `we run`; UI Go/Python; руководство автора RU/EN, `SPEC-D`.
- S5: RU+EN man-страницы подкоманд (`we-config/run/tui/session/ext/
  doctor/pack`), `scripts/check-man.sh --self-test`, `D-108`
  (расширенные RPC — после 0.0.1).
- S6: повторный аудит `doc/ai/audit/0075.final-spec-compliance-audit.md`
  (226 строк: 219 PASS/7 PROC, 38/38 AC, 0 PARTIAL/OPEN/PLANNED);
  `make check`, `make test-race`, `make e2e-matrix-check` 17/17,
  `make ext-pilot-check` 12/12, `make windows-check` PASS, `make docs`,
  `make readme-check`, `make man-check`, `make debt-check` active=0 —
  PASS; протокол `doc/ai/qa/0023.catchup-spec-gaps-s6.md`; локальный
  тег `v0.0.1`; push/MR не выполнялись (`D-07`/`D-10`).
- Техдолг: активных записей 0 (`debt-check`: active=0, findings=0);
  отложенные вопросы — `SPEC-I` (`OPEN-01/05/07/08/10/12/14/15/16/18`,
  `D-48/49/50/51`, `D-108`).
- SPEC/реализация (2026-12-21, `D-109`, PLAN-0073 S7 закрыт):
  `REQ-TUI-033` — `/ls [ls-аргументы...]` (argv без shell в системную
  `ls`, те же флаги/пути, `~/`, fallback, `-h/--help` не перехватываются,
  `/help /ls`, лимит 200 строк) и `/pwd`; `REQ-TUI-024` — рекурсивный
  fuzzy `@`-поиск по дереву проекта (pi-ранжирование, описание-путь,
  `@"..."`, скрытые, `.git`/`.gitignore`, ≤20, async-отмена/fallback);
  реестр 26 команд, golden/manual/man RU/EN, `UI-056`, тесты
  `TestLS*`/`TestPWDCommand`/`TestAtCompletionRecursive*`; `TRACE-MAP`/
  `EVIDENCE`/`PARITY` — PASS; `UI-047` FAIL от параллельных чужих
  незакоммиченных правок `renderRawAt` (не S7).
- Firefox MCP (2026-12-21, `D-110`, PLAN-0075, `WE-0077`,
  `REQ-MCP-002`/`AC-MCP-01`): `internal/firefox` (stdlib WebSocket/
  WebDriver BiDi, 9 инструментов `browser_*`, запуск Firefox с профилем
  0700 или attach по `--port`, headless/visible, закрытие по EOF);
  `we mcp-server firefox`; `we config mcp add firefox --builtin firefox`;
  расширения `runtime: mcp` загружают `entry` манифеста в `we run`/TUI/
  `we doctor` (пользовательские → доверенные проектные → явный
  `mcp.yaml`, `--no-extensions`); расширение `extensions/firefox`;
  руководства RU/EN, man, SPEC-D/SPEC-Q/TRACE. Проверки:
  `go test ./internal/firefox ./internal/cmd ./pkg/mcp ./pkg/ext` PASS
  (включая live Firefox 153.8.0esr), `ext lint/pack/install`,
  `doctor --probe-mcp` (9 tools), `config mcp probe/call browser_status`,
  `make blanklines-check/glossary-check/docs-i18n-check/arch-check/
  code-docrefs/commands-check/man-check/confdocs-check/parity/
  safe-go-scan` PASS; протокол `doc/ai/qa/0024.firefox-mcp.md`. Полный
  `make check` на момент проверки блокировался параллельными правками
  S7 (`REQ-TUI-034` в SKILL/TRACE-MAP), не относящимися к задаче.
- BUG-0044 (2026-12-21, `acda4f4`, P1, ИСПРАВЛЕН): обрыв хода сессии
  `20261220-230257-b92ac82e78df` (`bigpc-q4/qwen4-35b-a3b`) из-за
  DSML-конверта tool-call в тексте (`<｜DSML｜ calls>...`; строки 203/405
  без `tool_use`/`tool_result`). Причина: D-106/BUG-0041 поддерживали
  только XML `<tool_calls>`; DSML не распознавался и становился финальным
  ответом. `internal/core/text_tool_calls.go`: детектор полных `｜` и ASCII
  `<|DSML|`, парсер `calls/invoke/parameter` (сырые значения, self-closing,
  лимиты, malformed → явная `core:`-ошибка без исполнения), нормализация в
  `tool_use`; XML не изменён. Тесты DSML (парсер, `core.Run`, malformed,
  `-race`), `REQ-LLM-016`/`TRACE-MAP`, BUG-документ; `go test
  ./internal/core` PASS. `make trace` — ожидает параллельную строку
  `REQ-TUI-034` (S7).

## Сессия 2026-12-21: внешние MCP-расширения без модификации `we` (D-111, ADR-0027, PLAN-0076 S0–S1)

- По указаниям Автора встроенный MCP-сервер Firefox отключён от сборки
  `we` без удаления кода: `internal/firefox/*.go`,
  `internal/cmd/mcp_server.go`/`mcp_server_test.go` — build tag
  `we_firefox_mcp`; из `cmd.go`/`help.go`/`mcp.go` убраны подкоманда
  `mcp-server`, флаг `--builtin` и справка; тесты загрузки расширений
  вынесены в `internal/cmd/mcp_extension_test.go` (плюс регресс
  `TestBuiltinMCPServerNotInWe`).
- Решение: `we` — только MCP-клиент; MCP-расширение = `manifest.yaml` +
  `servers.yaml`/`entry` с внешним процессом/endpoint, без изменения и
  пересборки исполняемого файла `we`. Firefox выносится в отдельный
  внешний сервер `we-mcp-firefox` (stdlib Go, отдельный модуль/релиз, без
  импорта `we`), пакет `extensions/firefox` запускает его через
  `servers.yaml`; альтернатива — сторонний сервер (например
  `@playwright/mcp --browser firefox`).
- Документы: `doc/ai/research/0013.external-mcp-opencode-pi.md` (pi/opencode
  — только клиенты; Firefox в pi — внешний Playwright MCP),
  `doc/ai/adr/0027-external-mcp-extensions.md`, `D-111` (частично заменяет
  `D-110`), `PLAN-0076`, протокол `doc/ai/qa/0025.external-mcp-detach.md`,
  SPEC (`REQ-MCP-002`, `SPEC-D` §2.3/§5.4, `SPEC-Q` `AC-MCP-01`,
  `SPEC-H`), `TRACE-MAP/TRACE`, `EVIDENCE`, руководства/man RU/EN,
  `extensions/firefox`.
- Проверки: `make build` (`bin/we` 15M), `./bin/we help mcp-server` и
  `./bin/we config mcp add --builtin firefox` — ошибка (код 2), в
  `go list -deps ./cmd/we` нет `internal/firefox`, в `bin/we` нет строк
  Firefox MCP; `go test -tags we_firefox_mcp ./internal/firefox` PASS;
  профильные `go test ./internal/cmd ./pkg/mcp ./internal/config ./pkg/ext
  ./internal/tools` PASS; `make blanklines-check/docs-i18n-check/
  glossary-check/man-check/commands-check/trace-check/scaffold-check/
  parity/arch-check/code-docrefs/safe-go-scan` PASS. Полный
  `go test ./...` — PASS кроме `e2e` `E2E-015/UI-047` (параллельная
  незавершённая правка S7/BUG-0045).
- S2–S4 PLAN-0076 выполнены: внешний модуль `mcp/we-mcp-firefox`
  (`github.com/azorg/we-mcp-firefox`, свой `go.mod`, stdlib-only, без
  импорта `we`), цели `make build-mcp-firefox` (`bin/we-mcp-firefox`,
  4.9M) и `make test-mcp-firefox` (fake + live Firefox PASS, кросс-сборка
  Windows PASS); пакет `extensions/firefox` установлен и проверен через
  существующий `bin/we` без пересборки под сервер (`doctor --probe-mcp`
  9 tools, `config mcp probe/call browser_status`, живой Firefox
  153.8.0esr); протокол `doc/ai/qa/0026.external-mcp-firefox-live.md`.
  `internal/firefox` остаётся DEPRECATED-заготовкой за тегом
  `we_firefox_mcp`; push не выполнялся (`D-07`).

## Сессия 2026-12-21: закрытие начатых и незакрытых PLAN-0008, 0055, 0056

- По указанию Автора закрыты планы, остававшиеся не в финальном статусе
  (`scripts/brief.sh`: 1 «в работе» + 2 черновика):
  - `0008.plan-config-management-tui.md` → ВЫПОЛНЕНО 2026-12-21: остаток
    (полное меню `/settings`, предпросмотр тем/снимки/PTY, `--theme` CLI,
    RU/EN i18n, live-применение) закрыт PLAN-0051/0052/0064/0065/0067/
    0073; `/settings` заменён единым деревом `/config` (`ADR-0022`),
    `--theme`/`--use-theme`/`--no-themes` в CLI, `pkg/i18n`/`config:ui.lang`,
    14 встроенных тем; `TRACE-MAP.tsv`: `AC-CFG-05`, `AC-TUI-02`,
    `REQ-CFG-009/010/017`, `REQ-TUI-004/005` — PASS.
  - `0055.plan-security-observability-nfr.md` → ВЫПОЛНЕНО 2026-12-21:
    срезы 3.1–3.8 закрыты (managed policy ADR-0013, `internal/audit`,
    снапшоты, guard/лимиты/ulimit/kill process group, redaction/secret
    scan, bwrap, `internal/log` + `WE_LOG_FILE`, `we diag`, NFR-протокол);
    `TRACE-MAP.tsv`: `REQ-SEC-001..004/020/024/026/027/030..047`,
    `REQ-TOOL-002/003`, `REQ-OBS-001`, `REQ-E-001..004/010..012/040/041` —
    PASS; вне объёма — `OPEN-01/14`, шифрованный vault (`D-25`).
  - `0056.plan-subagents-sessions-compaction.md` → ВЫПОЛНЕНО 2026-12-21:
    параллельные субагенты (`limits.parallel-subagents`), аудит/debug-логи,
    depth/duration-лимиты, JSONL-сессии (`OPEN-03` → `D-107`), compaction/
    LLM-summary/архив/откат, branch summary, `/tree`/`/fork`, наблюдение в
    TUI (`UI-047`); `TRACE-MAP.tsv`: `AC-AGENT-01/02`,
    `REQ-AGENT-001..005`, `REQ-SES-001/002`, `REQ-SEC-042` — PASS; 3.2 —
    `D-50`; `OPEN-12` остаётся вопросом `SPEC-I`.
- Обновлены `doc/ai/plans/{0008,0055,0056}`, `doc/ai/plans/README.md`,
  создан протокол `doc/ai/qa/0027.close-open-plans.md`, пересобран
  `doc/ai/index/*` (`make index`).
- Гейт ссылок: обнаружен ложный отказ `scaffold-check` на
  сгенерированных `README.md` (угловые скобки вокруг цели ссылки
  `<file.go#L..>`, CommonMark) —
  исправлен `ai-rnd/tools/check-links.py` (снятие `<`/`>`), коммит
  `16ca728` в `ai-rnd` (вторичная миссия `D-06`).
- Проверки: `make check` PASS (tmux 46/46, scaffold-check 0 broken),
  `make test-race` PASS, `make readme-check` PASS, `make brief` —
  `TODO: 0 | debt: 0`, планов в работе/черновиков 0. Push не выполнялся
  (`D-07`).

## Сессия 2026-12-21: `REQ-TUI-034` — полоса вкладок субагентов на одном уровне и разделитель наблюдения (BUG-0047)

- Уточнение Автора (продолжение оборванной сессии `we 20261221-062`):
  полоса вкладок `1 main | 2 s1 …` MUST находиться на одной строке от
  низа на всех вкладках (main и субагент): третья снизу в полном футере
  80x24+ (под ней две строки футера), вторая — в компактном (<80x24,
  под ней одна строка); перенос строк футера main не сдвигает полосу
  (переполнение остаётся выше неё). На вкладке субагента MUST быть
  разделитель — одна полноширинная `─` непосредственно НАД полосой
  вкладок (`REQ-TUI-034`); на main его нет (только две редакторные
  линейки).
- Доделано: `internal/tui/tui.go` (нижний док-блок: `dockBelow` 2/1,
  разделитель только при `observing`, `tabOffset`/`badgeShift` для
  hit-зон вкладок и бейджа), `internal/tui/subagent_test.go` (тесты
  полного 80x24, переноса футера и компактного 60x20),
  `scripts/tui-tmux-test.py`/`TUI-CHECKS.tsv` (`UI-047`),
  `SPEC.md` (`REQ-TUI-032/034`), `SPEC-T` §2.1.9,
  `TRACE-MAP.tsv`/`TRACE.tsv`, `SKILL.md` (`we-tui-testing`),
  `doc/ai/bugs/0047.ui047-separator-check.md` (ИСПРАВЛЕН).
- Проверки: unit-тесты раскладки PASS; `UI-047` PASS (46/47 tmux;
  `UI-043` — отдельный открытый BUG-0048 про неявную ветку `config`),
  `make scripts-check`/`blanklines-check` PASS, `make trace` PASS.
  Прочие незакоммиченные правки параллельных сессий (0045/0046/0048,
  D-112) не откатывались и не входят в фикс 0047; push не выполнялся
  (`D-07`).

## Сессия 2026-12-21: промпт задания субагента и закрытие завершённых вкладок (`D-113`, ADR-0026 §7)

- По указанию Автора на вкладке наблюдения субагента добавлен промпт
  задания в области редактора: скрытый режим — одна линия `─ expand ─…`
  над полосой вкладок, развёрнутый — две линии `─ prompt ─…`/`─ hide ─…`
  с полным текстом между ними (перенос по `cols`, санитизация, префикс и
  `… +N more lines` при нехватке высоты); переключение `app.subagent.prompt`
  (умолч. `Alt+Down`) или клик по нижней линии; полоса вкладок/футер не
  сдвигаются.
- Добавлено закрытие вкладок полностью завершившихся субагентов
  (`app.subagent.close`, умолч. `Alt+W`): на вкладке субагента — закрыть
  и вернуться main, на main — закрыть все завершённые, `running`-вкладка
  не закрывается; вложенные терминальные закрываются вместе с родителем,
  бейдж/нумерация пересчитываются, пустой список скрывает полосу/бейдж.
- Данные: `core.SubagentInfo.Prompt` (redaction-маска) в lifecycle-событиях
  и JSONL `subagent.prompt`; debug-логи/audit без промпта.
- Документы: `REQ-AGENT-005`, `REQ-TUI-032/034/035/036`, `SPEC-T` §2.1.9
  д/е/§3.2, `SPEC-D` §7, `AC-TUI-04`, `TRACE` (232 rows), `TUI-CHECKS`
  `UI-057`/`UI-058`, `SKILL`, ADR-0026 §7, `D-113`, `PLAN-0078`, руководства
  RU/EN/man, `QA-0029`.
- Проверки: `go test ./... -count=1` PASS; tmux 49/49 PASS (`UI-047`,
  `UI-057`, `UI-058`); `make trace-check`/`scripts-check`/`blanklines-check`/
  `commands-check`/`docs-i18n-check`/`man-check` PASS; push не выполнялся
  (`D-07`). Правки параллельных сессий (BUG-0045/0046/0048, `D-112`) не
  затрагивались.

## Сессия 2026-12-21: SPEC/план — руководство автора расширений и API MCP (`D-117`, PLAN-0080)

- По указанию Автора внесены `REQ-DOC-011` (раздел об API MCP в manual:
  внешний MCP-процесс и Lua-расширения), `REQ-DOC-012` (отдельное
  руководство автора расширений `doc/manual/extensions.{ru,en}.md`, PDF
  `extensions.pdf`/`extensions.en.pdf` по `make docs` рядом с manual),
  `AC-DOC-05`; `SPEC-D` §5.4 дополнен контрактом внешнего MCP-сервера и
  Lua-путём; `SPEC-N`/`SPEC-M`/`SPEC-H`/`TRACE` согласованы.
- Созданы `D-117` (перенумеровано из `D-115`, номер занят BUG-0046),
  план `doc/ai/plans/0080.plan-extensions-mcp-guide.md` (`WE-0082`) и
  находки `0080.findings.md`; обновлены
  `doc/ai/plans/README.md`, `TODO.md`. Реализация документации/PDF — по
  PLAN-0080 после утверждения Автором.
- Проверки: `make trace-check`, `make docs-i18n-check`,
  `make glossary-check`, `plan_check.py` (0080) — PASS. Push не
  выполнялся (`D-07`); параллельные правки дерева не затрагивались.


## Сессия 2026-12-21: класс текстовых tool-call конвертов (PLAN-0079, `D-116`)

- Закрыт класс `BUG-0049`/`0044`/`0041` по PLAN-0079 (S0–S7):
  `internal/llm/textual_tool_calls.go` — единственный канонический
  нормализатор XML/DSML (серия `｜`/`|` любого числа, пробелы, ведущее
  пояснение; XML-сущности/сырые DSML-значения; пустой параметр; лимиты
  1 MiB/64/128; fail-loud), `NormalizeTextualToolCalls` и
  `textualToolCallStreamGate` (holdback).
- Все 4 адаптера (`anthropic`/`openai`/`google`/`ollama`) нормализуют
  `Response` в non-stream и streaming; `ContentBlock.Textual=true`
  (`json:"-"`), `Message`/`Request` не изменены. `internal/core`:
  coercion строковых аргументов по JSON Schema в общем пути `tool_use`,
  fail-loud guard `llm.TextualToolCallMarkupError`, узкий восстановитель
  удалён (нет повторного исполнения); usage сохраняется при ошибке.
- Артефакты: корпус `internal/llm/testdata/textual-toolcalls/` (24 файла
  + `manifest.tsv`), матрица `doc/ai/qa/TEXTUAL-TOOLCALL-MATRIX.tsv`
  (32 PASS), гейт `make textual-toolcall-check` (matrix +
  single-normalizer), `FuzzTextualToolCallNormalize` в fuzz-smoke,
  протокол `doc/ai/qa/0030.textual-toolcall-class.md`, ADR-0029,
  `D-116` (номер `D-114` занят BUG-0045), `REQ-LLM-016`/`AC-LLM-01`/
  `SPEC-D`/`SPEC-T`/`SPEC-F`/`TRACE` (236 rows), `README` планов,
  `TODO`, BUG-0049 (ИСПРАВЛЕН), `EVIDENCE`.
- Проверки: `go test ./... -count=1` PASS; `make check` PASS
  (`we 0.0.1+beb932d`, tmux 49/49, `UI-046`, fuzz-smoke 7, matrix 32);
  `make test-race` PASS. Живой повтор на модели инцидента и отчёт
  провайдеру — внешний остаток (нет ключа/сети); push не выполнялся
  (`D-07`), правки Автора/параллельных сессий не откатывались.

## Сессия 2026-12-21: интеграция D-112/ADR-0028 и закрытие BUG-0045/0046/0048 (продолжение `20261221-052`)

- Завершена оборванная сессия `20261221-052`: интегрированы правки
  `D-112`/ADR-0028 (неявная ветка `config` в `we config`/`/config`),
  закрыты `BUG-0048` (тестовый дрейф, протокол
  `doc/ai/qa/0028.config-branch-implicit.md`), `BUG-0045` (`D-114`) и
  `BUG-0046` (`D-115`).
- CLI-навигация: `Esc` на корне ветки, открытой точкой входа, закрывает
  меню без возврата к служебному корню семи веток; регресс
  `TestConfigImplicitBranchTreeAndEscCancelNoWrite`.
- Обновлены `scripts/cli-pty-test.py` (неявная ветка `(1/68)`, цикл,
  `Esc` без записи), `man` EN/RU, `FAQ.md`, `FEATURES.md`/`FEATURES.pdf`,
  `manual.{ru,en}.md`, `SKILL.md`, `CONFIG-TEST-MATRIX.tsv`.
- Проверки (чистый экспорт staged-дерева): `make check` PASS (49/49 tmux,
  e2e, `go test ./...`, trace/docs/blanklines/glossary/config-matrix,
  `tui-pty-check`/`cli-pty-check`/`fuzz-smoke`). Push не выполнялся
  (`D-07`). Незавершённые правки параллельных сессий по PLAN-0079` и
  `0080` не затрагивались.


## Сессия 2026-12-21: руководство автора расширений и API MCP (PLAN-0080, `D-117`, QA-0031)

- PLAN-0080 утверждён Автором; по указанию Автора работа ведётся в
  `develop`, PLAN-0077/0079 влиты merge-коммитом `e933ebb`; решение 0080
  перенумеровано в `D-117` (`D-115` занят BUG-0046, `D-116` — BUG-0049),
  протокол — `0031` (номер `0030` занят PLAN-0079).
- `doc/manual/extensions.{ru,en}.md`: добавлены «Способы расширения»
  (сравнительная таблица), «API MCP-сервера» (stdio/HTTP, методы
  `initialize`/`tools/list`/`tools/call`, `inputSchema`/`content`/`isError`,
  `mcp.yaml` и `runtime: mcp`, минимальный stdio-сервер,
  `we-mcp-firefox`, безопасность/OAuth/rug-pull, диагностика) и
  расширенный «Lua API» (манифест, permissions, жизненный цикл, полный
  пример, песочница/лимиты); согласованы Go/Python JSON-RPC, упаковка,
  рецепты и диагностика.
- `doc/manual/manual.{ru,en}.md`: подраздел «API MCP и способы расширения»
  (MCP-клиент, внешний сервер, Lua-путь, ссылка на руководство автора
  расширений); `doc/manual/README.md` отмечает отдельный документ и PDF.
- Сборка: `doc/release/release-docs.tsv` дополнен `extensions`/`extensions.en`
  (формат `pdf`); `scripts/check-docs-i18n.sh` требует пары extensions в
  манифесте (self-test 9 cases); `make docs` собрал 8 файлов в
  `dist/docs/0.0.1/` (`manual.*`, `extensions.pdf`, `extensions.en.pdf`,
  `MANIFEST.txt` `SKIP: none`/`FAIL: none`, `SHA256SUMS`).
- Трассировка: `AC-DOC-05`, `REQ-DOC-011`, `REQ-DOC-012` — `PASS` в
  `TRACE-MAP.tsv`/`TRACE.tsv` (236 rows), `EVIDENCE.tsv`; PLAN-0080 и
  `plans/README.md` — ВЫПОЛНЕНО; `TODO.md` закрыт; протокол
  `doc/ai/qa/0031.mcp-extensions-guide.md`.
- Проверки: `make check` PASS (`we 0.0.1+e933ebb`, tmux 49 checks, go test,
  fuzz-smoke 7, textual-toolcall, config-matrix); `make docs-i18n-check`
  PASS (`pairs=4, markdown=3, man=1, keys=322, manifest=4`);
  `make glossary-check` PASS; `make trace-check` PASS; `make man-check`/
  `commands-check`/`blanklines-check`/`scripts-check` PASS; `plan_check.py`
  по PLAN-0080 без замечаний. Push не выполнялся (`D-07`).

## Сессия 2026-12-21: подготовка ADR-0030, PLAN-0081 и SPEC по политике redaction ASK (`D-118`, BUG-0051)

- По указанию Автора подготовлены ADR-0030 (ПРЕДЛОЖЕНО) «Политика
  redaction ASK — подтверждение отправки, области решений и безопасные
  исключения», `D-118` (проект), `BUG-0051` (`doc/ai/bugs/0051.redaction-placeholder-opacity.md`), план
  `doc/ai/plans/0081.plan-redaction-ask-policy.md` (`WE-0083`, НА
  СОГЛАСОВАНИИ) и записи в реестрах ADR/планов/TODO.
- SPEC: `SPEC-F` §2.3 (`REQ-SEC-044/045/046/047`, новый
  `REQ-SEC-050`), `SPEC-C` §4.0a, `SPEC-B` (config `redaction.policy`,
  scoped-хранилище), `SPEC-D` §2.4a/§2.4b (CLI/TUI/RPC, единое меню
  approval), `SPEC-Q` (`AC-SEC-03`, новый `AC-SEC-05`), `SPEC-H`;
  трассировка `TRACE-MAP.tsv`/`TRACE.tsv` — изменённые требования
  `PARTIAL`, новые `PLANNED` (PLAN-0081).
- Политика: `redaction.policy: ask` по умолчанию; безусловно маскируются
  только явные `#hide[...]`/`tags`; кандидаты — высокоточные
  подозрительные сущности, рабочий контекст (workspace/cwd, пути,
  публичные URL/домены, код, имена инструментов, JSON-ключи, токены) не
  маскируется и не вызывает вопрос; меню `[redaction]` в стиле approval
  (`m`/`a`/`d` + область `1 once`/`2 session`/`3 project`/`4 global`;
  `maskAll`/`sendAll` в области, без глобального `redaction.disable`);
  неинтерактивный `ask` — отмена/ошибка; контракт placeholder-ов в
  системном промпте и декодирование tool args.
- Реализация кода/тестов не начата (PLAN-0081 ожидает утверждения
  Автором); после утверждения — волны S0–S6, протокол QA `0033`.

## Сессия 2026-12-21: браузерные MCP-расширения Firefox и Chromium, общий `pkg/mcpbrowser` (PLAN-0082, `D-119`, ADR-0031)

- По указаниям Автора (`WE-0084`, план
  `doc/ai/plans/0082.plan-external-mcp-chromium-parity.md`, ВЫПОЛНЕНО)
  разработано второе браузерное MCP-расширение — Chromium/Google Chrome
  (DevTools Protocol) — с условным паритетом с Firefox; общий код обоих
  серверов вынесен в `pkg/mcpbrowser`; оба сервера остаются внешними
  процессами и в сборку `we` не входят.
- `pkg/mcpbrowser` (модуль `we`, stdlib): WebSocket (`DialWS`/`WSConn`),
  stdio MCP-сервер (`ServeMCP`, 9 инструментов `browser_*`), жизненный
  цикл браузера (`Browser`), page-хелперы (snapshot JS, click/type/
  evaluate/wait, нормализация URL), интерфейсы `Driver`/`Session`; тест
  границы `TestNotLinkedIntoWeBinary` (`go list -deps ./cmd/we` не содержит
  пакет). `mcp/we-mcp-firefox` переведён на общий пакет (остался драйвер
  WebDriver BiDi, `go.mod` с `require we` + `replace ../..`); новый
  `mcp/we-mcp-chromium` — драйвер CDP (discovery `/json/version`,
  `Target.*`/`Page.*`/`Runtime.*`, flatten-сессии, `Page.loadEventFired` +
  `document.readyState`), запуск `chromium`/`chromium-browser`/
  `google-chrome`/`google-chrome-stable`/`chrome` с `--remote-debugging-port`
  и выделенным `--user-data-dir` (Chrome 136+), `--headless=new` без
  дисплея; `extensions/chromium` (`runtime: mcp`); Makefile
  `build-mcp-chromium`/`test-mcp-chromium` (+ в `go-check`).
- SPEC: `REQ-MCP-003`, уточнение `REQ-MCP-002`/`SPEC-D` §5.4, `AC-MCP-02`,
  `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (240 rows); ADR-0031, `D-119`,
  PLAN-0082, `plans/README.md`, `TODO.md`, протокол
  `doc/ai/qa/0032.external-mcp-chromium-parity.md`, руководство
  `doc/manual/extensions.{ru,en}.md` (оба сервера, паритет, `pkg/mcpbrowser`),
  README модулей/расширений.
- Конфигурация пользователя: `~/.we/mcp/{we-mcp-firefox,we-mcp-chromium}`
  (0700), `~/.we/mcp.yaml` — серверы `firefox` и `chromium` (абсолютные
  пути, `exposure: direct`), `~/.bashrc` — `PATH="$HOME/.we/mcp:$PATH"`,
  README каталога MCP-серверов.
- Проверки: `make build-mcp-firefox` (4.9M), `make build-mcp-chromium`
  (6.7M), `make test-mcp-firefox` PASS (fake BiDi/MCP + live Firefox
  153.7.0), `make test-mcp-chromium` PASS (fake CDP HTTP+WS/MCP + live
  Chromium 156.0.8078.79), `go test ./pkg/mcpbrowser` PASS,
  `we config mcp probe/call chromium|firefox` PASS (9 tools),
  `we doctor --probe-mcp --json` — оба `ok`, 9 tools; гейты:
  `blanklines-check`, `trace-check`, `docs-i18n-check`, `glossary-check`,
  `check-external`, `arch-check`, `fmt-check`, `vet`, `code-docrefs` —
  PASS; `bin/we` не пересобирался. Параллельные незавершённые правки
  дерева (PLAN-0081: `internal/redact`, `internal/core`, `internal/config`)
  в коммит не включены; push не выполнялся (`D-07`).

## Сессия 2026-12-21: реализация PLAN-0081 — политика redaction ASK, меню решений и контракт placeholder-ов (`D-118`, ADR-0030, BUG-0051)

- PLAN-0081 (`WE-0083`) утверждён Автором и выполнен S0–S6: политика
  `redaction.policy: ask|mask|send` (default `ask`, legacy `disable`),
  безопасные кандидаты и исключения рабочего контекста, единое меню
  `[redaction]` (`m/a/d` + область `1 once/2 session/3 project/4 global`,
  `maskAll`/`sendAll`), scoped-хранилище `~/.we/redaction.yaml` (0600),
  контракт placeholder-ов в системном промпте, fail-loud unresolved,
  аудит решений без сырых значений.
- Код: `internal/redact/policy.go`, `internal/core/redaction_gate.go`,
  `internal/config/redaction_policy.go`, CLI `we config redaction
  status|policy|reset|preview`, TUI `/config redaction ...` и inline-меню,
  интерактивный CLI-approver, RPC `redaction_ask`/`redaction`, субагенты;
  Raw/masked разделение истории (`Result.Messages` маскированы для
  сессий/UI).
- Тесты/протокол: `internal/redact/policy_test.go`,
  `internal/core/redaction_ask_test.go`, `internal/config/redaction_policy_test.go`,
  `internal/cmd/redaction_policy_test.go`, `internal/tui/redaction_prompt_test.go`,
  tmux `UI-059`, `e2e` E2E-010; протокол `doc/ai/qa/0033.redaction-ask-policy.md`
  (номер `0032` занят Chromium MCP-планом 0082).
- Гейты: `make check` PASS (tmux 50/50, e2e, confdocs, config-matrix,
  commands, man, docs-i18n, glossary, blanklines, secdev, safe-go-scan,
  fuzz-smoke); `make test-race` PASS; `make trace-check` PASS (240 rows:
  PASS=233, PROC=7); `docs-i18n` keys=326; `FEATURES.pdf` пересобран.
- Трассировка/реестры: `REQ-SEC-044/046/047/050`, `AC-SEC-03/05` — PASS;
  ADR-0030/`D-118` — ПРИНЯТО; PLAN-0081 — ВЫПОЛНЕНО; BUG-0051 — ИСПРАВЛЕН;
  обновлены `EVIDENCE`, `DECISIONS`, `TODO`, `plans/README`, `adr/README`,
  руководства RU/EN, FAQ, FEATURES, man/help, `STATE`/`AGENT-LOG`.

## Сессия 2026-12-21: TUI follow-end — пауза при ручной прокрутке, возобновление у конца (BUG-0052, план не требовался)

- По сообщению Автора «это BUG»: во время работы агента ручная прокрутка
  истории отключает автопрокрутку и закрепляет верхнюю видимую строку;
  новые/стримящиеся строки, завершение хода, отправка сообщения и
  изменение высоты дока не сдвигают вид; follow-end возобновляется только
  при возврате к концу (вниз до конца/`PageDown`/`Ctrl+End`/клик по
  индикатору/низ полосы). Поведение соответствует pi `ScrollView`.
- Код: `internal/tui/tui.go` (`followPaused`/`scrollAnchor` и снятие
  безусловных сбросов), `editor.go`, `scroll_nav.go` (`setScrollOffset`,
  `resetScrollFollow`), `commands.go`, `subagent.go`; unit
  `internal/tui/follow_end_test.go` (`TestFollowEnd*`).
- SPEC/доки: уточнены `REQ-TUI-014`, `SPEC-T` §2.1.1/2.1.3/5.9,
  `SPEC-Q` (`AC-TUI-01/03`), `manual.{ru,en}.md`; добавлен tmux `UI-060`
  (`scripts/tui-tmux-test.py`, `TUI-CHECKS.tsv`), SKILL
  `we-tui-testing` (`UI-001..060`), BUG-0052, протокол QA 0034,
  обновлены `TRACE-MAP`/`TRACE` и `EVIDENCE`.
- Проверки: старый бинарник `39ef8e3` воспроизвёл дефект (`UI-060` FAIL);
  новый `bin/we` — `make check` PASS (`we 0.0.1+8a09cde`, tmux 51/51
  включая `UI-060`), `go test ./internal/tui -count=1` PASS,
  `blanklines-check`/`scripts-check`/`docs-i18n-check`/`trace-check` PASS.
  Push не выполнялся (`D-07`).

## Сессия 2026-12-21: остановки в сессии `20261221-080` — ретрай stream error (BUG-0054), решение по max-steps (BUG-0055)

- По сообщению Автора разобрана сессия `20261221-080435-44db847a186f`:
  причины остановок — неклассифицированный `event: error` потока
  (`Network connection lost.`), timeout заголовков (по `D-115` без
  повтора), `max-steps: 100` на продуктивной задаче (100 шагов/125
  tool_use) с пустым финальным ответом, пользовательский Esc-abort.
- BUG-0054 ИСПРАВЛЕН: `internal/llm` — `streamError` с `transient()` и
  `Retryable`, адаптеры Anthropic/OpenAI/Google/Ollama возвращают
  типизированную ошибку (Ollama разбирает `error`-чанк); повтор до
  первой дельты по `REQ-LLM-010`; регресс
  `internal/llm/stream_error_test.go`; до фикса тест-репро падает
  (`requests=1`), после — PASS; `internal/llm` (+`-race`),
  `internal/core`/`internal/cmd`, `blanklines-check` PASS; протокол QA
  `0035.provider-stream-error-retry.md`.
- BUG-0055 ОТКРЫТ: поведение `max-steps`/пустой финализации
  соответствует `D-90`/`REQ-SEC-038`; требуется решение Автора
  (варианты A/B/C в BUG-файле). Push не выполнялся (`D-07`).

## Сессия 2026-12-21: интерактивная обнаруживаемость TUI — RS-0014, PLAN-0083, `REQ-TUI-037` (BUG-0053)

- По сообщению Автора о повторяющемся классе «пользователь не знает
  допустимые значения, идёт по меню TAB/стрелки/Enter, но после выбора
  `set` получает `value is required`» оформлены:
  - `doc/ai/research/0014.tui-discoverability-standards.md` — обзор
    WCAG 2.2 (SC 3.3.2/3.3.3/2.1.1/4.1.2), WAI-ARIA APG
    (Combobox/Listbox/Menu Button), ISO 9241-110:2020, clig.dev,
    эвристик Нильсена; принцип «знаю только `/` + TAB (и `/config` +
    TAB), дальше меню ведёт через `TAB`/стрелки/`Enter`/`Esc`»;
  - `doc/ai/plans/0083.plan-tui-discoverability.md` (`WE-0086`,
    НА СОГЛАСОВАНИИ) — S0–S5: аудит completion-путей, фикс `BUG-0053`,
    «подсказка = продолжение», unit/tmux-регресс, документация;
  - `BUG-0053` (`doc/ai/bugs/0053.tui-redaction-policy-set-no-value.md`) (ОТКРЫТ) —
    воспроизведён unit-путём (`build/bugs/0053/repro.log`), ссылки на
    `REQ-TUI-037`/0014/0083.
- SPEC: добавлен `REQ-TUI-037` (`SPEC.md`, `SPEC-T`, `SPEC-V`,
  `SPEC-Q` `AC-TUI-01`, `SPEC-H`); `TRACE-MAP.tsv`/`TRACE.tsv` —
  `PARTIAL` (241 строка: PASS=233, PARTIAL=1, PROC=7);
  `make trace-check` PASS. Реализация не начата (ждёт утверждения плана);
  push не выполнялся (`D-07`).

## Сессия 2026-12-21: удаление legacy redaction — `redaction.policy` и единый безопасный `Mask` (ADR-0032, D-120)

- По указанию Автора «Удали все legacy. Они только путают»: удалён
  `redaction.disable` (поле/лист/алиас/подсказки/предупреждения/аудит;
  старый ключ — unknown-key warning/ошибка в strict-config), алиас стиля
  `format`; `Engine.Mask`/`MaskForProvider` переведены на единый
  безопасный explicit+candidates путь (legacy `maskLocked` и
  `maskRequest`/`maskMessageProvider`/`maskJSON` удалены); preview при
  `send` — explicit-only.
- Обновлены код/CLI/TUI/RPC-совместимость, manual RU/EN, FAQ, FEATURES
  (+PDF), man/help, SPEC-F/C/B/D/Q/T, `TRACE-MAP`/`TRACE`, `EVIDENCE`,
  `CONFIG-SURFACE`, `TUI-CHECKS`/SKILL, скрипты tmux/PTY и тесты
  (`TestLegacyRedactionKeysRemoved`, `TestConfigRedactionPolicyOperations`,
  e2e/UI-059/US-060).
- Решения: ADR-0032 (ПРИНЯТО), `D-120`; `QA-0033` дополнен.
  Проверки: `make check` PASS, `make test-race` PASS, `make trace-check`
  PASS (240 rows), гейты документации/конфигурации PASS. Push не
  выполнялся (`D-07`).

## Сессия 2026-12-21: скил работы с браузерами через MCP (`.agents/skills/we-browser-mcp`)

- По предложению Автора оформлен проектный скил
  `.agents/skills/we-browser-mcp/SKILL.md`: работа с Firefox/Chromium через
  внешние MCP-серверы `we-mcp-firefox`/`we-mcp-chromium` — предусловия и
  быстрая проверка (`we config mcp list/probe`, `we doctor --probe-mcp`),
  дисплеи (`DISPLAY=:0` — видимый сеанс; Xvfb `:77…:168` — невидимые
  окна), сценарии A (вкладка в запущенном браузере), B (attach по
  `--port` к видимому окну с remote debugging), C (headless через
  `we config mcp call`/JSON-RPC-драйвер), 9 инструментов и лимиты,
  грабли (EOF закрывает браузер, занятый профиль, Chrome 136+
  `--user-data-dir`, placeholder-ы redaction в аргументах, опечатка
  домена, недоверенный контент), безопасность, чек-лист, ссылки.
- Проверка: `./bin/we ext lint .agents/skills/we-browser-mcp` —
  `skill ok: we-browser-mcp (.agents/skills/we-browser-mcp/SKILL.md)`;
  запись в журнал PLAN-0082 и `AGENT-LOG.md`. Push не выполнялся
  (`D-07`).

## Сессия 2026-12-21: TUI discoverability — BUG-0053 исправлен, `REQ-TUI-037` PARTIAL, PLAN-0083 В РАБОТЕ

- По указанию Автора «приступай» реализован срез PLAN-0083 по BUG
  `0053`: `/config redaction policy set` без значения открывает
  интерактивный выбор `ask|mask|send`, затем область
  `session|project|global` (TAB/Shift+Tab/Up/Down/Enter/Esc, запись
  только после области); completion после `policy set ` даёт значения,
  после значения — области; preview без текста открывает ввод;
  line-режим поддерживает `tab`/`shift+tab`/`enter` в редакторе; ложные
  TUI `--json` подсказки удалены.
- Тесты: `internal/tui/discoverability_test.go`,
  `config_menu_test.go`/`command_registry_test.go`/`setup_test.go`;
  tmux `UI-061` (52/52 PASS), протокол `doc/ai/qa/0036.tui-discoverability.md`;
  матрица `doc/ai/qa/TUI-DISCOVERABILITY-MATRIX.tsv` — redaction PASS,
  `DISC-12..17` OPEN (голые `/config get|set|unset`, `auth set|login`,
  `mcp add|edit|remove`, `permissions allow|deny|revoke`).
- Доки: manual RU/EN, FAQ, TUI-CHECKS, SKILL (`REQ-TUI-001..037`,
  `UI-001..061`), BUG-0053 — ИСПРАВЛЕН; `REQ-TUI-037` — `PARTIAL`;
  PLAN-0083 — В РАБОТЕ; обновлены EVIDENCE/TRACE/индекс.
- Проверки: `make check` PASS (`we 0.0.1+45f690e`, tmux 52/52, лог
  `build/bugs/0053/check.log`); `go test ./internal/tui
  ./internal/config ./internal/cmd -count=1` PASS; `make index` обновлён.
  Push не выполнялся (`D-07`).

## Сессия 2026-12-21: архитектурное исправление класса «агент остановился» — ADR-0033/`D-121`, PLAN-0084, BUG-0055 ИСПРАВЛЕН

- По разбору `doc/ai/research/0015` (14 BUG класса за 2026-12-20/21, 12
  повторных; pi/opencode/codewhale) и указанию Автора оформлены
  ADR-0033/`D-121` и `PLAN-0084` (`WE-0087`, ВЫПОЛНЕНО S0–S3).
- `max-steps` стал мягкой контрольной точкой: продуктивное окно
  продолжается автоматически следующим окном с инструментами
  (`EventStepCheckpoint`/`step_checkpoint`, статус `Step checkpoint
  (...)`, история/usage сохраняются); жёсткие пределы — ресурсные бюджеты
  (`session-max-tokens/cost/duration`), progress stall, ошибка провайдера
  после ретраев, отмена пользователем. Финальный text-only обрыв по
  `max-steps` как штатный конец удалён.
- Наблюдаемость/контракт: `core.Outcome`/`FinishReason` в `Result`
  (ошибка маскирована; счётчики steps/windows/tool_calls/retries/
  compactions/token_continuations/duration_ms), `agent_settled`;
  `session.CustomRunOutcome` (`run-outcome`) сохраняется TUI/CLI/RPC на
  успехе и ошибке/отмене; JSON `done`/`error` содержит `outcome`; `core`
  не классифицирует ошибки провайдера строками (`llm.IsContextOverflow`).
- SPEC/доки: `REQ-SEC-038`, `REQ-LLM-010`, `SPEC-T` §2.1.7, `SPEC-D`
  §5.6, `SPEC-A` `REQ-ARCH-006`, manual RU/EN, `TRACE-MAP`/`TRACE` (241
  rows), `EVIDENCE`, ADR/планы README, `D-121`, BUG-0055 (ИСПРАВЛЕН),
  протокол QA `0037.agent-run-controller.md`.
- Проверки: `go test ./internal/core ./internal/llm ./internal/session
  ./internal/cmd ./internal/tui -count=1` PASS; `-race` core/llm/session
  PASS; `make check` PASS (`we 0.0.1+9ebfa10`, tmux 52/52,
  `build/bugs/0055/check.log`). Коммит `e5557c8`; push не выполнялся
  (`D-07`).

## Сессия 2026-12-21: история ввода TUI — BUG-0056 ИСПРАВЛЕН

- По сообщению Автора «Выбор в меню мастера попадает в историю чата»
  заведён и исправлен BUG-0056 (P1): ответы мастера `/config models`
  (меню/`Tab`, скрытый `api-key`), energy/trust и навигационные строки
  line-режима попадали в общую историю ввода чата (`Up/Down`).
- Код: `internal/tui/editor.go` — `inputHistoryDisabled()` +
  фильтрация `recordHistory`/`historyPrevious`/`historyNext`;
  `internal/tui/tui.go` (`runLineLoop`) — `nil` вместо общего
  `cliui.History` для модальных промптов; `SPEC-T` §2.1.4 уточнена.
- Регресс: `internal/tui/input_history_test.go` (4 теста; до фикса FAIL
  `build/bugs/0056/repro.log`, после PASS `build/bugs/0056/after.log`);
  `go test ./internal/tui -count=1` PASS; `make check` PASS
  (`we 0.0.1+d0373cb`, tmux 52/52, `blanklines-check` PASS); tmux/PTY
  артефакты в `build/bugs/0056/`. Документ
  `doc/ai/bugs/0056.tui-wizard-answers-in-chat-history.md`. Push не
  выполнялся (`D-07`).

## Сессия 2026-12-21: исследование вывода pi vs we в tmux; ADR-0035, PLAN-0086, SPEC (`REQ-TUI-038/039`)

- Проведено эмпирическое сравнение `we` 0.0.1+f1042a9 и `pi` 1.8.0 в
  изолированном tmux 80x24/100x60 (`fullscreen`/`regular`, plain/ANSI/
  `NO_COLOR`, стандартный и error сценарии, mock-LLM, CLI `-p`/`--mode
  json`). Артефакты: `build/research/0017-output-tmux/`; документ
  `doc/ai/research/0017.pi-we-output-tmux.md`. Зафиксированы факты:
  `we` теряет thinking после `turn_end` (не сохраняет в истории,
  `Ctrl+T` в готовом транскрипте нечего раскрывать), маркирует
  промежуточный текст `Assistant:` (как финальный ответ), печатает сырой
  JSON аргументов в шапке `[tool]`, а `regular`-режим перерисовывает кадр
  в пределах экрана вместо append-only native scrollback (24 строки
  против 57 у `pi`). Сильные стороны `we` — явные маркеры категорий в
  plain/`NO_COLOR` — сохранены в решениях.
- Оформлены: `doc/ai/adr/0035-transcript-output-architecture.md`
  (ПРЕДЛОЖЕНО, `D-123`), план
  `doc/ai/plans/0086.plan-transcript-output.md` (`WE-0088`, черновик,
  S0 выполнен), `doc/ai/research/0016.tui-output-verbosity.md` (включён
  как концептуальная основа), обновлены реестры ADR/планов/решений и
  `.agents/skills/we-tui-testing/SKILL.md` (`REQ-TUI-001..039`).
- SPEC: уточнён `REQ-TUI-023` (типизированные блоки, постоянный
  thinking/`Ctrl+T`, `Assistant:` только финал, `NO_COLOR`-маркеры),
  добавлены `REQ-TUI-038` (типизированный упорядоченный транскрипт,
  per-tool рендерер, append-only `regular`) и `REQ-TUI-039` (`output.*`
  уровни/override/`hide-thinking-block`/live), обновлены
  `SPEC-T` §2.1.1/2.1.3/5.10/6, `SPEC-B` §2, `SPEC-Q` `AC-TUI-01`,
  `SPEC-H`, `TRACE-MAP.tsv`/`TRACE.tsv` (243 rows: `REQ-TUI-023`
  PARTIAL, `REQ-TUI-038/039` PLANNED), `EVIDENCE.tsv`.
- Проверки: `make trace-check` PASS (243 rows), `make blanklines-check`
  PASS, `make glossary-check` PASS, `make docs-i18n-check` PASS,
  `make commands-check` PASS, `make confdocs-check` PASS,
  `bash scripts/check-scaffold.sh .` PASS, `make parity` PASS,
  `make debt-check` PASS. Требования `REQ-TUI-038/039` — `PLANNED`
  (реализация S1–S5 PLAN-0086 не начата, ждёт утверждения ADR-0035).
  Коммит: docs/ADR-0035; push не выполнялся (`D-07`); чужие правки
  дерева не включались.

## Сессия 2026-12-21: утверждение ADR-0035/PLAN-0086 — вывод TUI

- Автор утвердил заключения по всем открытым вопросам («Заключения
  принимаются!»): ADR-0035/`D-123` — ПРИНЯТО, PLAN-0086 — УТВЕРЖДЁН.
- Зафиксированы решения: дефолты `output.*` (нормальный уровень, головы
  4/8, `steps+tools`), `hide-thinking-block` совместим с маркером
  `thinking: hidden (Ctrl+T to show)`, S1 — глобальные `Ctrl+T`/`Ctrl+O`
  + `expand-all` (per-block — S2), `normal` — итоговая строка-конспект +
  tool-длительности (per-step — `verbose`/`debug`/`full`), `regular` —
  append-only полные тела thinking/tool без preview-обрезки (кроме
  `quiet`/`hidden`), S1–S3 раньше S4/PLAN-0085, tool-детализация
  read/write/edit/bash, промежуточный текст без отдельной метки.
- ADR-0035 §3.2.2/§3.3/§3.5, PLAN-0086 §4/§6, `D-123`, реестры и
  SPEC (`REQ-TUI-038/039`, `SPEC-T`/`SPEC-B`) синхронизированы. S1–S5 не
  начаты; старт S1 — по команде Автора. Push не выполнялся (`D-07`).

## Сессия 2026-12-21: PLAN-0086 выполнен — типизированный вывод TUI

- S1–S5 PLAN-0086 / ADR-0035 / `D-123` реализованы: `internal/tui/
  transcript.go` (типизированные элементы user/thinking/tool/assistant/
  service, порядок, сохранение thinking после `turn_end`, `Ctrl+T`/
  скрытый маркер, `Assistant:` только финальный ответ), per-tool
  рендереры (read/write/edit/bash/grep/find/ls/MCP/agent/generic,
  сводка/превью/ошибка/время/`Ctrl+O`, без сырого JSON в шапке),
  `internal/tui/regular.go` (append-only native scrollback, полная
  история, `quiet`/`hidden` маркеры).
- `internal/config` секция `output.*` (level/thinking/tools/timings/
  preview-lines/thinking-lines/expand-all), fail-closed валидация,
  дефолты, env/aliases, legacy `hide-thinking-block`, `/config output.*`
  и `we config output.*`; `internal/core` аддитивные
  `EventTurnEnd.HasToolCalls/Final` и поля extension `turn_end`.
- Тесты: `transcript_output_test.go`, `config/output_test.go`,
  `core/turn_event_test.go`, `cmd/config_output_test.go`, tmux `UI-062`/
  `UI-063` (всего 54), обновлены 68→69 дерева `/config` в unit/PTY/tmux.
- Документы: руководства RU/EN, man `we-tui`, `TRACE-MAP`/`TRACE` и
  `EVIDENCE` (`REQ-TUI-023/038/039` PASS), PLAN-0086/реестр, протокол
  `doc/ai/qa/0038.transcript-output.md`, SKILL `we-tui-testing`.
- Гейты: `make check` PASS (we 0.0.1+ce90319), `make test-race` PASS;
  push по указанию Автора.


## Сессия 2026-12-21 (продолжение `20261221-103`): вычитка документации ADR-0034

- Завершена ручная вычитка после PLAN-0085: руководства RU/EN, FAQ,
  FEATURES (+PDF), README RU/EN, IDEA (+PDF), man `we-config`/`we-tui`/
  `we-run`/`we`, руководство расширений RU/EN и README браузерных
  расширений, `doc/ARCHITECTURE.md`, скилы `we-tui-testing`/
  `we-browser-mcp` — все формы приведены к восьми командам по файлам и
  грамматике `<команда> <путь> [<значение>]`/`unset <путь>`.
- SPEC (`SPEC`, `SPEC-B/C/D/F/H/Q/T/V`) и `TRACE-MAP/TRACE` (243 rows)
  синхронизированы с ADR-0034; справка CLI (`internal/cmd/help.go`) и
  пользовательские сообщения CLI/TUI переведены на канонические команды.
- Гейты: `make check` PASS (54 tmux, PTY, e2e, fuzz, trace/commands/
  docs-i18n/glossary/blanklines/sast/secdev/safe-go), `make test-race`
  PASS, `make index` обновлён. Push не выполнялся (`D-07`).


## Сессия 2026-12-21: ADR-0036 — LSP в `we` отложен (`D-124`)

- Решение Автора: LSP для лёгкого клиента вроде `we` на текущем этапе не
  реализуется («Пока откладываем»). `doc/ai/adr/0036-lsp-deferred.md`
  (ПРИНЯТО, реализации нет): разобраны клиент/языковые серверы/LSP-сервер
  для `we`, альтернативы A–D, основания отказа (узкая полезная доля,
  внешние тулчейны против `IDEA` §1.2, объём подсистемы, модель доверия,
  приоритеты; у `pi` встроенного LSP нет).
- Не создаются: `internal/lsp`, `lsp.yaml`, `we lsp`/`/lsp`, инструменты
  `lsp_*`, хуки диагностик от LSP. Языковые серверы — только внешние
  процессы вне сборки `we` (`D-111`/`D-119`); внешний процесс/MCP может
  давать диагностику через существующие инструменты/хуки без изменений
  ядра. Разрыв `FEATURES.md` («LSP и план-режим») — осознанный.
- SPEC/IDEA/код/тесты/`TRACE-MAP.tsv`/`pkg/EXTERNAL.md` — без изменений.
  Пересмотр — при явном запросе Автора или подтверждённом спросе
  (`IDEA` → `SPEC` → новый ADR → план → тесты → код).
- Записи: `D-124`, реестр `doc/ai/adr/README.md`, `AGENT-LOG.md`.
  Гейты: `make check` PASS; коммит в `develop`; push не выполнялся (`D-07`).

## Сессия 2026-12-21: полоса прокрутки TUI на строке индикатора перехода — BUG-0057 ИСПРАВЛЕН

- По сообщению Автора «во время работы Агента прокручиваю область вывода
  (колесом мыши) — вижу сбои на полосе прокрутки» заведён и исправлен
  BUG-0057 (P2): строка индикатора `↓ Jump to latest message · Ctrl+End`
  печаталась с ранним `continue` и оставалась без ячейки полосы (`│`/`┃`),
  а геометрия бегунка считалась по `visible-1` строкам, из-за чего при
  первой прокрутке вверх бегунок терял строку и сдвигался, а drag по треку
  был смещён на строку. Эталон pi 1.10.0 (`paintScrollbar`,
  `compositeScrollToEndIndicator`) красит полосу по всей высоте, включая
  строку индикатора, и центрирует метку левее столбца полосы.
- Код: `internal/tui/tui.go` (`renderRawAt`) — строка индикатора проходит
  общий путь добавления ячейки полосы, метка центрируется в `cols-1`
  ячейках, `barView = visible` (`viewForBar` удалён).
- Регресс: `internal/tui/scrollbar_jump_test.go` (2 теста; до фикса FAIL
  `build/bugs/0057/repro.log`, после PASS `build/bugs/0057/after.log`),
  golden `scrolled-80x24` перегенерирован (старая запись кодировала
  дефект), tmux `UI-007` проверяет все 19 строк при прокрутке; эталонный
  кадр pi — `build/bugs/0057/pi-scrolled-80x24.txt`.
- SPEC: `REQ-TUI-007` и `SPEC-T` §2.1.3 уточнены (полоса охватывает всю
  высоту области транскрипта, включая строку индикатора; метка не
  вытесняет столбец полосы). Документ
  `doc/ai/bugs/0057.tui-scrollbar-jump-row-gap.md`, протокол
  `doc/ai/qa/0039.tui-scrollbar-jump-row.md`.
- Остаток: формула бегунка отличается от pi (минимум 1 строка/floor vs
  минимум 2/`round`) — отдельной задачей по решению Автора. Ручная
  приёмка на терминале Автора. Push не выполнялся (`D-07`).

## Сессия 2026-12-21: контрастность всех встроенных тем — `REQ-TUI-040` (`D-125`)

- По указанию Автора («Нам нужен тест на контрастность ВСЕХ встроенных
  цветовых тем… контрастность тем — это требование спецификации,
  которое нужно зафиксировать; тест — проверка выполнения требований
  спецификации») введено нормативное требование `REQ-TUI-040 (MUST)`:
  все 14 встроенных тем и каждый семантический токен `Theme`
  (`REQ-TUI-016`) MUST иметь контраст ≥3.0 (WCAG 2.1) на эффективном
  фоне (`background` темы или тёмный фон терминала `16,16,16`), `rule` —
  ≥4.5 (`REQ-TUI-004`), пары «текст/фон» (`userMessage*`,
  `assistantMessage*`, `intermediate*`, `customMessage*`,
  `toolTitle`/`toolOutput` на `toolPendingBg`/`toolSuccessBg`, `error` на
  `toolErrorBg`, `text` на `selectedBg`) и составные токены с собственным
  фоном — ≥3.0.
- Тест `TestThemeContrastAllBuiltins`
  (`internal/tui/theme_contrast_test.go`) переписан: разбор 256/truecolor
  SGR, обход всех встроенных тем и всех строковых полей `Theme` через
  `reflect` (пропущенный токен/тема — FAIL), проверка пар «текст/фон».
- Исправлены выявленные нарушения: `light` (светлые `toolTitle` 25;1,
  `toolPendingBg` 253, `toolSuccessBg` 194, `toolErrorBg` 224,
  `syntaxKeyword` 127, `syntaxString` 28, `syntaxNumber` 130) и
  `toolSuccessBg` 48;5;236 для gost/green-unix/one-dark.
- Документы: SPEC/SPEC-T/SPEC-Q/SPEC-H, SKILL `we-tui-testing`
  (диапазон `REQ-TUI-001..040`), `TRACE-MAP.tsv`/`TRACE.tsv` (244 rows),
  `EVIDENCE.tsv`, `D-125`, протокол `doc/ai/qa/0040.theme-contrast.md`.
- Проверки: `go test ./internal/tui -run TestThemeContrastAllBuiltins -v`
  PASS (до фикса — FAIL по перечисленным темам), `go test ./internal/tui
  -count=1` PASS, `go test -race ./internal/tui -run TestTheme -count=1`
  PASS, `make check` PASS (`build/.../check.log`), push не выполнялся
  (`D-07`).

## Сессия 2026-12-21: геометрия бегунка полосы прокрутки как в pi — BUG-0058, `REQ-TUI-041`

- По указанию Автора («Реализуй план совершенствования бегунка. Оформи
  как BUG и как короткое требование спецификации») заведён и исправлен
  BUG-0058 (P3): размер бегунка считался `view*view/total` целочисленным
  делением (floor) с минимумом 1 строка, смещение — тоже floor; на длинном
  транскрипте бегунок вырождался в одну клетку (плохо видно и трудно
  попасть мышью) и систематически стоял на строку выше реальной пропорции.
  Эталон pi 1.10.0 (`getScrollbarGeometry`): `round(view²/total)` с
  минимумом `min(2, view)` строк и `round` для смещения.
- Код: `internal/tui/layout.go` — `roundDiv` (half up, как `Math.round`)
  и `scrollbarGlyph` (минимум `min(2, view)`, размер и смещение через
  `roundDiv`); `jumpScrollbar`, режимы полосы и поведение follow-end не
  менялись.
- SPEC: добавлено короткое требование `REQ-TUI-041 (MUST)` (`SPEC.md`) и
  §2.1.3 `SPEC-T` (формула бегунка, ссылка на `REQ-TUI-041`); диапазоны
  `REQ-TUI-001..041` синхронизированы (`SPEC-T`, `SPEC-Q` `AC-TUI-01`,
  `SPEC-H`, SKILL `we-tui-testing`), `TRACE-MAP.tsv`/`TRACE.tsv`
  пересобраны (245 rows, `REQ-TUI-041` — PASS).
- Регресс: `internal/tui/scrollbar_thumb_test.go`
  (`TestScrollbarThumbGeometryPiParity` — 11 кейсов,
  `TestScrollbarThumbContiguous` — перебор `total`/`start`,
  `TestScrollbarThumbGlyphWidth`); до фикса FAIL
  (`build/bugs/0058/repro.log`), после PASS
  (`build/bugs/0058/after.log`); golden `scrolled-80x24` не изменился.
- Документы: `doc/ai/bugs/0058.tui-scrollbar-thumb-geometry.md`, протокол
  `doc/ai/qa/0041.tui-scrollbar-thumb-geometry.md`; в BUG-0057 закрыт
  остаток §7.3/§9 (формула бегунка); `TUI-CHECKS.tsv` `UI-007` дополнен
  ожиданием геометрии бегунка.
- Проверки: `go test ./internal/tui -count=1` PASS; tmux `ok (54 checks)`;
  `make check` PASS (`we 0.0.1+4c82bcf`, лог `build/bugs/0058/check.log`);
  push не выполнялся (`D-07`).

- По сообщению Автора («BUG: FEATRURES.pdf - обрезана таблица, не влезает
  на страницу») исправлен BUG-0059: широкие таблицы `FEATURES.pdf`
  (7.1–7.4, раздел 8) выходили за правый край страницы — WeasyPrint 62.3
  не ужимал колонки с неразрывными `<code>`-токенами при процентных
  `<col width>`. `tools/build_idea_pdf.py`: `mark_wide_tables()` помечает
  широкие таблицы классом `wide` (>=5 колонок или 4 колонки с
  `<code>`-токеном > 24 символов), CSS `table.wide` — кегль 8pt,
  компактные паддинги, `overflow-wrap: anywhere` в ячейках,
  `word-break: break-all` для `<code>` ячеек. `FEATURES.pdf` пересобран
  (19 страниц, `FEATURES-SHA256` совпадает, `max xMax = 547.09pt` =
  полоса набора); `IDEA.pdf` не затронут (таблицы не `wide`, текст и
  раскладка совпадают).
- Гейт: `scripts/check-scaffold.sh` — `pdf_layout_check()` (слова за
  правым полем A4/17 мм в `FEATURES.pdf` и `IDEA.pdf` через
  `pdftotext -bbox`; FAIL на старом PDF 52.6pt, SKIP без утилиты).
- Документы: `doc/ai/bugs/0059.pdf-features-table-overflow.md`, протокол
  `doc/ai/qa/0042.pdf-features-table-overflow.md`.
- Проверки: `make features-pdf`, `scripts/check-scaffold.sh` (layout ok),
  `make check` PASS (лог `build/bugs/0059/check.log`).

## 2026-12-23: сверка каркаса (режим 1, плейбук B)

- Уточнены правила независимого ревью и участия ИИ в SPEC.
- Справка начала сессии учитывает незакрытые дефекты.
- Реестр долга не менялся.
- Стандарт кодирования и поведение продукта не менялись.

## 2026-12-24 — DOC-01

[Срез рабочих документов](quality/AI-DOCS.md): 412 из 501 требуют сверки. Открыты BUG-0113 и два аудита. Подключён make ai-docs-check, нужен комплект ai-rnd с изменениями L-31.

## 2026-12-24 — BUG-0119 / D-236 (контекст после auto-compaction)

Исправлено устаревшее значение заполненности контекста в футере после
автоматической компакции: ядро эмитит `core.EventCompact` (`auto`/`overflow`,
`ContextTokens`), TUI сбрасывает измерение и показывает локальную оценку `~`
до следующего usage (включая завершение хода без usage после сжатия),
субагентский observation footer сбрасывает `liveContext`. Регресс-тесты
`TestFooterCtxResetsOnAutoCompaction` и др. PASS; BUG-0119 ИСПРАВЛЕН,
QA-0089; `REQ-TUI-029`/`SPEC-T` уточнены, `D-236` принято.

## 2026-12-24 — BUG-0126 (вложенные fences) и `max-tokens` модели

- BUG-0126 ИСПРАВЛЕН: `pkg/markdown/render.go` учитывает длину бэктикового
  ограждения (CommonMark) — ` ```mermaid ` внутри ` ```` ` остаётся кодом;
  регрессы `pkg/markdown/fence_test.go`, `internal/tui/mermaid_test.go`;
  `go test ./pkg/markdown ./internal/tui ./internal/handbook -count=1` PASS.
- `max-tokens: 32768` (обрыв thinking-only ответа) — конфигурация локальной
  модели `bigpc-q4/qwen4-35b-a3b` (vLLM, ctx 262144, thinking включён
  сервером), не дефект кода: модель израсходовала 32768 токенов на
  reasoning без ответа; в `~/.we/models.yaml` исправлено на `max-tokens:
  131072` (живой `we run --model bigpc-q4/qwen4-35b-a3b --max-tokens 131072`
  PASS). Правки облачных моделей откатаны к 32768 как не относящиеся к
  инциденту. Требуется перезапуск TUI для перечитывания конфигурации.

## 2026-12-27: реестр backlog и строгие ID документов

- Введён бэклог `doc/ai/backlog/` (`BL-NNNN`, статусы-степени
  внедрения, живой документ; гейт `make backlog-check`); карточки
  BL-0001 (нативная приёмка Windows), BL-0002 (открытые вопросы SPEC-I),
  BL-0003 (дополнительные рантаймы и провайдеры) — В ПЛАНАХ.
- Введены строгие ID: ссылки на документы `doc/ai` с префиксом класса и
  номером (реестр `doc/ai/DOC-IDS.tsv`, гейт `make doc-ids-check`);
  существующие ссылки мигрированы, находок 0.
