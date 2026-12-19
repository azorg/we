# AGENT-LOG — журнал ИИ-агента (we)

Ведётся агентом по каждому законченному изменению; не нормативный.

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

- Создан публичный репозиторий `~/work/we` (каркас ai-rnd, сценарий C):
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
