# Протокол: глоссарий RU/EN и запрет жаргонизмов

| Поле | Значение |
|---|---|
| Документ | `doc/ai/qa/glossary.md` |
| Дата | 2026-12-20 |
| Основание | требование Автора 2026-12-20, `D-67`, `REQ-DOC-031`, `AC-DOC-03` |
| Область | `we` 0.0.1, ветка `develop` |
| Основа | `doc/GLOSSARY.md`, `doc/SPEC/SPEC-P-glossary.md` |

## 1. Что проверено

1.1. Глоссарий RU/EN `doc/GLOSSARY.md` (заявленный артефакт
`SPEC-N`, `REQ-DOC-031`, `AC-DOC-03`) содержит пары терминов,
определения, допустимые синонимы, жаргонизмы чата и машинный блок для
гейта; нормативные правила — `doc/SPEC/SPEC-P-glossary.md`.

1.2. Нормативная и пользовательская документация очищена от жаргонизмов:
`README.md`, `README.en.md`, `FEATURES.md`, `IDEA.md`, `AGENTS.md`,
`PLAN.md`, `doc/ARCHITECTURE.md`, `doc/CODING-STANDARD.md`,
`doc/SPEC/*.md` (кроме примеров в самом `SPEC-P`), `doc/manual/*.md`,
`doc/man/we*.1`, `doc/release/*.md`.

1.3. `scripts/check-glossary.py` читает машинный блок из
`doc/GLOSSARY.md` (кандидат по умолчанию; fallback — `SPEC-P`),
игнорирует код/команды/инлайн-код и блоки кода, печатает
`файл:строка: жаргонизм -> нормативный термин`.

## 2. Доказательства

```bash
python3 scripts/check-glossary.py --self-test
# glossary-check self-test: ok

make glossary-check
# glossary-check: PASS (docs=44, rules=9)

make trace-check
# trace-check: ok (trace: 173 rows ...)
```

Негативный контроль (`--self-test`) проверяет три случая: чистая
документация — PASS; жаргонизм в тексте — FAIL с нормативной заменой;
жаргонизм внутри inline/блока кода — PASS; плюс английский `config`
вне кода — FAIL.

## 3. Передача в ai-rnd

Урок и заготовки перенесены в `~/work/ai-rnd`:
`templates/SPEC-P-glossary.md`, `templates/GLOSSARY.md`,
`templates/scripts/check-glossary.py`, цель `glossary-check` в
`templates/Makefile`, правило в `REGULATION.md`/плейбуке C/чек-листах,
отчёт `pilot/2026-12-20-we-glossary-lesson.md`.
