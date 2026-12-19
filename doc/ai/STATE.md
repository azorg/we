# we — СОСТОЯНИЕ РАЗРАБОТКИ

| Поле | Значение |
|---|---|
| Дата | 2026-12-19 |
| Версия | 0.0.1 (из `VERSION.txt`) |
| Стадия | каркас + IDEA; SPEC — следующий шаг |
| Репозиторий | `github.com/azorg/we` (публичный, MIT) |
| Команда | `we`; полное имя **We Extend** (`D-01`) |

## Сделано

- Инициализирован репозиторий `~/work/we`, подключён `origin`
  `git@github.com:azorg/we.git` поверх начального коммита `Initial commit`.
- Взят каркас `ai-rnd` (сценарий C, greenfield): `AGENTS.md`,
  `CODING-STANDARD.md`, `doc/ai/`, `agents/`, `scripts/`, `.githooks/`,
  `pkg/EXTERNAL.md`, `doc/release/`, лицензия MIT.
- `CODING-STANDARD.md` адаптирован: комментарии/go doc — English;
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
  сборки, затем self-hosting (разработка ведётся самим `we`).

## Проверки

Ожидаемые/выполненные на 2026-12-19:

```bash
make check      # scripts-check + scaffold-check + go-check(SKIP) + idea-check(SKIP)
make idea-pdf   # IDEA.pdf с IDEA-SHA256
```

- Go-кода ещё нет: `go-check` и `idea-check` (SPEC) честно печатают SKIP;
  цели активируются при появлении `*.go` и `doc/SPEC/SPEC.md`.
- Живые прогоны LLM/расширений не выполнялись (нет реализации).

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
6. Решить открытые вопросы §7 IDEA (протокол Go/Python-расширений,
   SQLite в MVP, перечень провайдеров MVP, объём TUI, права расширений).

## Остатки/диспозиция

- Техдолг: открытого нет (каркас без кода).
- Закрытых дефектов/аудитов нет.
