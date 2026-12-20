# Протокол: короткие директивы прав `read-all` и `all` (WE-0066)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Ревизия | рабочее дерево `develop` поверх `93b36d1` (+ параллельные правки Автора) |
| Основание | указание Автора 2026-12-20; план 0063; ADR-0015 (`D-69`); `REQ-SEC-048`, `AC-SEC-04` |
| Статус | PASS |

## 1. Что проверено

- `internal/perm`: `ParseMode("read-all")=ask`, `ParseMode("all")=full-access`;
  `ParseDirective("read-all")` → `read/grep/find/ls`, `all` → все 7
  встроенных инструментов, ресурс `**`; `GrantDirective`/`RevokeDirective`
  атомарны для project/user, `deny` > `allow`, неизвестные директивы
  отклоняются; тесты `Test_ParseDirectivesAndModeAliases`,
  `Test_ServiceGrantRevokeDirectives`.
- `internal/config`: `permission-mode: read-all|all` читается, валидируется
  и нормализуется в `ask`/`full-access`; проектные настройки с алиасами
  только сужают; `Test_PermissionModeDirectiveAliases`.
- `internal/policy`: managed policy принимает алиасы и корректно ограничивает
  режим; `TestLoadDirectiveModeAliases`.
- `internal/core`: `PermissionMode("read-all")` разрешает чтение без
  подтверждения (включая подкаталог), `PermissionMode("all")` разрешает
  shell; `TestRun_ModeDirectiveAliases`.
- `internal/cmd`: `we permissions read-all|all`, `allow|deny|revoke
  read-all|all`, `mode read-all|all`, `we config set/get permission-mode
  read-all`; `Test_Main_PermissionsDirectivesAndModeAliases`.
- `internal/tui`: `/permissions read-all`, `/permissions allow read-all`,
  `/permissions revoke read-all`, `/permissions mode read-all`, `/mode
  read-all`, `/mode all`; подсказки реестра и `/help`; тесты
  `TestLineModePermissionDirectivesAndModeAliases`,
  `TestCommandArgumentCompletions`.
- Документация: SPEC (`REQ-SEC-048`, `AC-SEC-04`, `SPEC-B/C/D/F/H/P/Q/T/V`,
  `SPEC.md`), `TRACE-MAP.tsv`/`TRACE.tsv`, руководство RU/EN, man RU/EN;
  `make trace`, `make confdocs-check`, `scripts/check-docs-i18n.sh`,
  `scripts/commands-check.sh`, `scripts/check-glossary.py --self-test`.

## 2. Команды и результаты

```text
$ go test -count=1 ./...
ok   github.com/azorg/we/internal/perm
ok   github.com/azorg/we/internal/config
ok   github.com/azorg/we/internal/policy
ok   github.com/azorg/we/internal/core
ok   github.com/azorg/we/internal/tui
ok   github.com/azorg/we/internal/cmd
... (все пакеты PASS)

$ make trace
trace: 174 rows (PASS=167, PROC=7)

$ make check
check: PASS (we 0.0.1+93b36d1)
  tmux 23/23, PTY, docs-i18n, commands-check, confdocs-check,
  trace-check, glossary-check, arch-check, secdev-check,
  safe-go-scan (195 findings / 56 errors — в пределах базы),
  go test ./... (включая e2e), idea-check — PASS
```

## 3. Наблюдения и остатки

- `revoke read-all`/`all` удаляет совпадающие правила по инструментам и
  ресурсу `**` (схема store не хранит источник директивы); это отражено в
  ADR-0015 и документации; `reset` сбрасывает всё в области.
- Guard hard-deny (секреты, защищённые пути, повышение привилегий) и
  managed policy при директивах-правилах не обходятся; режим `all`/`full-access`
  сохраняет предупреждение и ограничивается managed policy.
