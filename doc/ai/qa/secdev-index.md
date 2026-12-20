# Протокол: безопасная разработка на Go и индекс кода/документации

| Поле | Значение |
|---|---|
| Документ | `doc/ai/qa/secdev-index.md` |
| Дата | 2026-12-20 |
| Основание | требование Автора 2026-12-20; `D-06`, `AGENTS.md` §0 |
| Область | `we` 0.0.1, ветка `develop` |
| Методика | `.agents/skills/safe-go`, `.agents/skills/context-index`, `checklists/secure-development.md` |

## 1. Что перенесено из `ai-rnd` и `cterm`

1.1. Скилы безопасной разработки и навигации:
`.agents/skills/safe-go/SKILL.md`, `.agents/skills/security-audit/SKILL.md`,
`.agents/skills/context-index/SKILL.md`.

1.2. Требования и контроль безопасной разработки:
`doc/SPEC/SPEC-F-security.md` §5 (классы C-01..C-12, Go-профиль, class-
sweep, валидация требования) и §6 (внутренний аудит всех ошибок);
`doc/SPEC/SPEC-J-external-norms.md` §4/§4a/§4b (NIST SSDF, OWASP ASVS,
классы); `doc/SPEC/SPEC-U-normative-refs.md` (ISO 9001, ГОСТ Р 56939,
NIST SSDF, OWASP ASVS, CWE); `checklists/secure-development.md`;
`templates/bug.md`; внутренний аудит
`doc/ai/audit/2026-12-internal-audit.md`.

1.3. Гейты: `scripts/secdev-check.py` (`make secdev-check`),
`tools/safe_go_scan.py` (`make safe-go-scan`, база-храповик
`doc/ai/quality/SAFE-GO-BASELINE.tsv`); оба входят в `make check`.

1.4. Индекс кода и документации: `tools/weidx` (Go, только стандартная
библиотека; команды `index/reindex`, `search`, `sym`, `refs`, `file`,
`map`, `docs`, `stats`, `check`), цели `make index` и `make index-test`
(в `make check`), генерируемые карты
`doc/ai/index/{PACKAGES,DOCS,README}.txt`. Кэш —
`${XDG_CACHE_HOME:-~/.cache}/we-idx/index.json` (0600, вне git),
симлинки/бинарники не индексируются, секретоподобные значения в
выводе `refs` редактируются. Подход `cterm` (`tools/ctermidx`) взят
как Go-образец; из предложения `ai-rnd` добавлены `check` и `file`,
безопасное чтение обычных файлов и редактирование секретов.

## 2. Команды и доказательства

```bash
make index          # >>> index: ... decls, ... docs, ... packages
make index-test     # ok github.com/azorg/we/tools/weidx
go run ./tools/weidx check   # weidx: index ok (...)
make secdev-check   # secdev-check: ok
make safe-go-scan   # self-test ok; findings=195 errors=56 warnings=139 (ratchet PASS)
make glossary-check # PASS (docs=44, rules=9)
```

Дополнительно проверены цели `make check`, не затронутые параллельной
незавершённой работой по /energy: `scripts-check`, `scaffold-check`,
`man-check`, `confdocs-check`, `docs-i18n-check`, `glossary-check`,
`parity`, `debt-check`, `trace-check`, `arch-check`, `code-docrefs`,
`sast-gate`, `secdev-check`, `safe-go-scan`, `index-test`, `idea-check` —
PASS. Полный `make check` в общем рабочем дереве упирается в
параллельные незавершённые правки /energy (`commands-check` —
отсутствие /energy в документации; `go test` — незавершённый пакет
`internal/calibrate`), не относящиеся к переносу безопасной разработки и
индекса.

## 3. Негативные проверки

- `Test_ReadRegularFile_RejectsSymlink` — симлинк отвергается.
- `Test_CmdRefs_Redacts` — секретоподобное значение не попадает в
  вывод.
- `safe_go_scan.py --self-test` — хорошие файлы не дают находок,
  `math/rand`/`exec.Command`/`InsecureSkipVerify`/игнорирование
  ошибки дают D-008/D-014/D-006/D-022.
- `scripts/secdev-check.py` падал ДО добавления C-01..C-12/SSDF/ASVS
  в SPEC-F/J и чек-листа; PASS ПОСЛЕ.

## 4. Передача урока в `ai-rnd`

Урок и исправление плейбука возвращены в `~/work/ai-rnd`:
`pilot/2026-12-20-we-secdev-index-lesson.md`,
`doc/ai/bugs/0017.skeleton-secdev.md`,
`playbooks/C-greenfield.md`, `templates/Makefile`,
`templates/scripts/secdev-check.py`,
`templates/scripts/safe-go-scan.py`.

## 5. Остатки

- 56 известных error-находок `safe-go-scan` зафиксированы в
  `doc/ai/quality/SAFE-GO-BASELINE.tsv` как храповик (рост запрещён);
  разбор — по плановым дефектам 0.0.2.
- Внешний аудит не проводился (решение Автора).
