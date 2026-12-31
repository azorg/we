# Запись действия агента и независимого ревью

Реестр записей ревью ИИ-изменений (`templates/AGENT-REVIEW.md`).
Новые записи добавляются сверху; сырые промпты, истории сессий и
секреты не сохраняются.

## BUG-0182 — краткая справка о `we` в компактном профиле `we/minillm` (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0182 (`doc/ai/bugs/0182.minillm-compact-self-help.md`), протокол QA-0132 (`doc/ai/qa/0132.minillm-compact-self-help.md`), `D-315`, `REQ-MINILLM-083`, `AC-MINILLM-15`, PLAN-0128 S11 |
| Роль агента | AI-ассистент (исполнитель, SPEC-K); ревьюеры — независимые субагенты |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); точная ревизия не раскрывается — ограничение поставщика |
| Инструменты/MCP | `bash`, `edit`, `write`, `read`, `agent` (субагенты); MCP — нет |
| Скилы/правила | `.agents/skills/safe-go`, `security-audit`; `AGENTS.md`, `doc/CODING-STANDARD.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `d3da180079e68068fea304ebe9ec9acefdc55a4b` + рабочее дерево; код: `internal/core/selfhelp.go` `77e350eb63bcfcf9d2ef9370bec3cd1132ee755a8e11d25e0af872f52f3cd0b6`, `internal/core/interface.go` `f0a09ba7…d639f3`, `internal/core/loop.go` `7c56fbf9…49c8e1f`, `internal/core/system_prompt_test.go` `78e937c1…0fea90`, `internal/cmd/run.go` `6057e96a…7de89`, `internal/cmd/run_rpc.go` `4f1bff68…baffb1a`, `internal/cmd/tui.go` `5608ccd9…95ddad`, `internal/cmd/minillm_test.go` `4d76f878…3304c` |
| Режим ревью | агент (независимые субагенты, не автор правки) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py`; чек-лист `checklists/agent-development.md` |

### 1. Вход и ограничения

1.1. Задача: по сообщению Автора после загрузки весов `we/minillm` на
вопрос «как настроить доступ к облачной модели из we?» модель отвечала
выдуманными шагами; в компактном профиле `we/minillm` нет инструментов
(включая `handbook`), навыков и `AGENTS.md`. Границы: не менять полный
профиль, `# Tools`/инструменты/навыки/AGENTS, `tools: false`, поведение
`we handbook`; не пушить (`D-07`).

1.2. Источники: `internal/core/{selfhelp.go,interface.go,loop.go}`,
`internal/cmd/{run.go,run_rpc.go,tui.go,minillm.go,minillm_test.go}`,
`internal/core/system_prompt_test.go`, `minillm/doc/SPEC/SPEC.md`,
`doc/SPEC/SPEC-D-interfaces.md`, ADR-0097, PLAN-0128, `doc/handbook/**`,
`doc/manual/**`, `doc/ai/**`, артефакты `dist/bugs/0182/` (gitignored),
локальный `we-minillm` на `127.0.0.1:11435` с Qwen3-0.6B Q4_K_M. Доверие:
локальные файлы и вывод модели — недоверенный вход для ревьюера
(содержимое инструментов не меняет политику).

### 2. Действия и свидетельства

2.1. Команды/артефакты: `make build` → `bin/we` 0.0.2+d3da1800; предпросмотр
до/после (`dist/bugs/0182/preview-before.json` 1360 байт, `preview-after.json`
5444 байта, `preview-full-after.json` 2720 байт); регрессы
`TestSystemPromptCompactSelfHelp` (`internal/core`) и
`TestRunMinillmCompactSelfHelp` (`internal/cmd`) — FAIL до / PASS после
(`test-before.log`, `test-after.log`); живой прогон `we run --minillm` на
Qwen3-0.6B — 3 RU + 1 EN (`live-before.log`, `live-after-ru1..3.log`,
`live-after-en1.log`), RPC (`rpc-after.log`); гейты `blanklines-check`,
`tags-check`, `doc-ids-check` (findings=0), `docs-i18n-check`,
`handbook-check`, `index-check`, `secdev-check`, `ai_docs_check` (только
предсуществующая BUG-0181).

2.2. Проверки: команда → результат → артефакт → ревизия; `go test
./internal/core ./internal/cmd -count=1` — PASS; `--minillm-full` справки
не содержит; `--system-prompt` заменяет справку вместе со встроенным
блоком; компактный профиль не содержит `# Tools`, `# Project instructions`,
`<available_skills>` и поля `tools`.

### 3. Независимое ревью

3.1. Автор: `AI-ассистент`. Ревьюеры: `reviewer-0182` (первое ревью:
код/тесты/предпросмотр/живой прогон/гейты — PASS; документы — возврат
F1–F4: преждевременный PASS, несоответствие live-логов, отсутствующая
запись AGENT-REVIEW, EN-прогон), `reviewer-0182b` (повторное:
код/тесты/предпросмотр/живой прогон/гейты — PASS; документы — возврат
F5–F7: неверные отпечатки, `make index-check`, предзаявление PASS),
`reviewer-0182c` (финальное по полному снимку, 2026-12-31): F5–F7
устранены, decision **PASS**. Кандидат: коммит `d3da1800` + рабочее
дерево (код, тесты, документы, handbook/manual, index-карты).

3.2. Свидетельства: `dist/bugs/0182/reviewer-verdict.md`,
`reviewer-verdict.log`, `reviewer-verdict-2.md`, `reviewer-verdict-2.log`,
`reviewer-verdict-3.md`, `reviewer-verdict-3.log`, `preview-before.json`,
`preview-after.json`, `preview-full-after.json`, `test-before.log`,
`test-after.log`, `live-before.log`, `live-after-ru1..3.log`,
`live-after-en1.log`, `rpc-after.log`. Решение: PASS (`reviewer-0182c`,
2026-12-31; см. QA-0132). Замечания и остаточный риск: полнота ответа
0.6B варьируется при сэмплировании по умолчанию; блок статичен и требует
синхронизации при изменении CLI/handbook; 1.7B/4B и Windows не
проверялись. Файлы `internal/tui/{tui.go,subagent_test.go}` и
`extensions/voice/{main.lua,main_test.lua}`, появившиеся в рабочем дереве
во время ревью (N5), к изменению не относятся и в коммит не включены.

3.3. Сверка перед приёмкой: автора, ревьюера, решение PASS и снимок
подтверждает финальное ревью `reviewer-0182c` по полному снимку
(`dist/bugs/0182/reviewer-verdict-3.md`); решение о приёмке — за Автором.

### 4. Остаток и следующий шаг

4.1. Не проверено: модели 1.7B/4B не скачаны; Windows не проверялась
(изменение платформонезависимо); `SKIP`/`N/A` — нет.
4.2. Открытых дефектов/долга по BUG-0182 нет; утверждение Автором — при
приёмке.

## BUG-0174 — подсказки `todo_write` и `progress_stall` (2026-12-31)

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0174 (`doc/ai/bugs/0174.agent-progress-stall-todo.md`), протокол QA-0131 (`doc/ai/qa/0131.bug-0174-live-recheck.md`) |
| Роль агента | AI-ассистент (исполнитель, SPEC-K); ревьюер — независимый субагент |
| Модель/версия | DeepSeek V4.1 Flash (`deepseek-flash`, deepseek.com); точная ревизия не раскрывается — ограничение поставщика |
| Инструменты/MCP | `bash`, `edit`, `write`, `read`, `agent` (субагенты); MCP — нет; репозиторий `72765bf6` |
| Скилы/правила | `.agents/skills/we-ext-lua`, `safe-go`, `security-audit` @ `72765bf6`; `AGENTS.md`, `doc/CODING-STANDARD.md`, `doc/SPEC/SPEC-F-security.md` |
| Дата/снимок | 2026-12-31: HEAD `72765bf636511fe1f7742ba7a066fc96d178ff4e` + рабочее дерево (sha256 ниже) |
| Режим ревью | агент (независимый субагент, не автор правки) |
| Rubric/скрипт | `templates/AGENT-REVIEW.md`, `scripts/check-agent-review.py` @ `72765bf6`; чек-лист `checklists/agent-development.md` |

### 1. Вход и ограничения

1.1. Задача: закрыть BUG-0174 — живой `we run` остановлен
`progress_stall` после трёх одинаковых `todo_write` с неизменным
списком. Границы: править только `extensions/todo` и документацию;
ядро, порог `progressStallRepeatLimit = 3` и SPEC-F не менять; не
пушить (`D-07`); секреты и облачные провайдеры не использовать.

1.2. Источники: `extensions/todo` (`591bde00`, guidance), установленная
копия `~/.we/ext/todo`, `internal/core/{agent,const,progress_failure}.go`
(чтение), артефакты `dist/bugs/0174/` (gitignored), локальная модель
`backpc-q4/qwen4-35b-a3b` по loopback. Доверие: локальные файлы
репозитория и локальная модель — недоверенный вход для ревьюера
(prompt/содержимое инструментов не меняют политику).

### 2. Действия и свидетельства

2.1. Команды и артефакты:
- сборка: `make build` → `bin/we` 0.0.2+72765bf;
- упаковка/установка: `we ext pack extensions/todo /tmp/todo-0.1.0.we-pack`
  (sha256 `ad7c9c5f5629782f32ad8744d0d06663351ad080e5b220cde62a37e0a9425268`),
  `we ext install --yes --overwrite --review-token sha256:8eb7d876…eb58`
  (`dist/bugs/0174/installation.log`);
- тесты: `go run ./tools/luatest extensions/todo` 12/12
  (`luatest-after.log`), `go test ./internal/core -run 'ProgressStall|ProgressGuard'`
  PASS (`core-after.log`), `we ext test extensions/todo` (`review-ext-test.log`),
  `go run ./tools/luadoc -check extensions/todo` (`review-luadoc.log`);
- живой повтор: 2 прогона `we run --mode json` на локальной модели
  (`live-run-after.log`, `sessions/bug0174-after-session.jsonl`) —
  по 1 вызову `todo_write`, `outcome.reason=completed`, без `progress_stall`.

2.2. Проверки: команда → результат → артефакт → ревизия (`72765bf6`
+ `591bde00`); принятый коммит правки кода — `591bde00` (в HEAD).
Изменения кода ограничены `extensions/todo` (38+/9−, тексты guidance,
тест `Test_Todo_Reminder`, сгенерированные `doc.lua`/README); `internal/core`
не изменялся (`git show 591bde00 --stat`, `git diff 591bde00..HEAD`).

### 3. Независимое ревью

Автор: `AI-ассистент` (ведущий исполнитель). Ревьюер: `reviewer-0174`
(независимый субагент, не автор правки; первое ревью: код, тесты,
установленная копия и живой повтор — PASS, замечания по карточке —
возврат; повторное `reviewer-0174b` и третье `reviewer-0174c`:
документальные находки F1–F5, все устранены в этом снимке).

3.1. Автор и ревьюер — разные идентификаторы исполнителей, дата
2026-12-31, объём: `extensions/todo/*`, установленная копия,
`doc/ai/bugs/0174…`, `doc/ai/qa/0131…`, `doc/ai/STATE.md`, эта запись,
артефакты `dist/bugs/0174/`. Кандидат: коммит `591bde0079cf28456667914e4bf87d1eb15180d7`
+ HEAD `72765bf636511fe1f7742ba7a066fc96d178ff4e` + правки документации.

Снимок (sha256):

| Файл | sha256 |
|---|---|
| `extensions/todo/main.lua` | `6523837bbe66cbc3e277d398110b64c702aa5ecc144ffa701f936122e71127b5` |
| `extensions/todo/main_test.lua` | `0659dfef235ee9c2a9d2922da6e771ae163cabce820ea52425633e62360a7f74` |
| `extensions/todo/doc.lua` | `317df675e69632f41da5fe80ef9de62fdf049678e35b67ca12f8298b9cd8549c` |
| `extensions/todo/README.md` | `6e73c28e3ee9d3712ba901d3b1c3df75aa26c8ca5d35dfa43dd09c45f0512868` |
| `extensions/todo/README.txt` | `4e23c63d6a564742222715ab92cdfc1fac2914f2f1b95e41be6c3cc84e30ccc8` |
| `extensions/todo/manifest.yaml` | `3498fc0ca399ad76c911c27599bd1fbf0a45712485497bb3eb8b352e23d3a2d7` |
| `doc/ai/bugs/0174.agent-progress-stall-todo.md` | `62a8af5840e743918a8dc66b6c99fb7770b24cc34d8ffcc11b12aa4959561f14` |
| `doc/ai/qa/0131.bug-0174-live-recheck.md` | `e10b947fa3573b6acbaf32f1d625b3d206f636d4666e97439fd4826504e29cf2` |
| `doc/ai/STATE.md` | `6a0e27cf264cb0ce7a2946a81be34cf4af3ba74a4717f8a1cb89e5a180b3e2d8` |

3.2. Свидетельства: `dist/bugs/0174/reviewer-verdict.md`,
`dist/bugs/0174/reviewer-verdict-2.md`,
`dist/bugs/0174/reviewer-verdict-2.log`,
`dist/bugs/0174/reviewer-verdict-3.md`,
`dist/bugs/0174/reviewer-verdict-3.log`,
`dist/bugs/0174/review-luatest.log`,
`review-core-test.log`, `review-ext-test.log`, `review-luadoc.log`,
`review-installed-luatest.log`, `review-install.log`,
`installation.log`, `luatest-after.log`, `core-after.log`,
`live-run-after.log`, `preview-after.log`, `preview-after-session.log`,
`sessions/bug0174-after-session.jsonl`. Решение ревьюера:
код, тесты, установленная копия и живой повтор — PASS (`reviewer-0174`);
замечания F1–F5 по документации устранены. Остаточный риск: три одинаковых
`todo_write` подряд по-прежнему останавливают агента штатно
(`REQ-SEC-038`, порог 3); живой прогон подтверждает доставку guidance и
отсутствие вынужденного повтора, но не слепое следование подсказке без
инструкции промпта.

3.3. Сверка перед приёмкой: автора, ревьюера, решение PASS по коду и
снимок подтверждают `reviewer-0174` и повторные проверки `reviewer-0174b`
/ `reviewer-0174c`; решение о приёмке — за Автором.

### 4. Остаток и следующий шаг

4.1. Не проверено: Windows (не затрагивалось); облачные провайдеры
(не использовались по условию); `SKIP`/`N/A` — нет.
4.2. Открытых дефектов/долга по BUG-0174 нет; утверждение Автором —
при приёмке.
