# ADR-0013: Managed policy и fail-closed hooks

| Поле | Значение |
|---|---|
| Файл | `doc/ai/adr/0013-managed-policy.md` |
| Дата | 2026-12-20 |
| Статус | ПРИНЯТО |
| Основание | `REQ-SEC-001/034/040/043`, `SPEC-F` §2.2, `D-65` |

## Контекст

SPEC-F требует managed policy с высшим приоритетом над пользовательскими,
проектными и сессионными правилами, fail-closed hook `tool_call_before`,
запрет повышения режима прав политикой и fail-closed проверку sandbox при
`require-sandbox`. До этого решения managed policy отсутствовала: правила
хранились только в `~/.we/permissions.yaml` и проектном overlay, которые
контролирует пользователь/агент.

## Альтернативы

| Вариант | Плюсы | Минусы |
|---|---|---|
| A. Не реализовывать в 0.0.1, оставить `OPEN-04` | меньше кода | MUST-требования `REQ-SEC-034/043` остаются незакрытыми, корпоративный запрет не работает |
| B. Встроить политику в `permissions.yaml` | один файл | файл в agent-writable зоне, агент/пользователь может изменить; нет внешнего trust boundary |
| C. Отдельный системный файл `/etc/we/policy.yaml` + `WE_MANAGED_POLICY` | вне workspace/agent store, fail-closed, тестируемо | нужен формат/ADR и проверка в CLI/TUI |

## Решение

Выбран C:

- `internal/policy` читает `/etc/we/policy.yaml` (или путь из
  `WE_MANAGED_POLICY`; отсутствие файла = политики нет, ошибка разбора =
  fail-closed).
- Формат v1: `version`, `permission-mode` (максимально допустимый режим),
  `deny-tools`, `deny-resources` (`tool`/`resource` с `*`/`?`), `require-sandbox`,
  `tool-call-before: {command, timeout-seconds}`.
- `deny-*` проверяются до full-access, правил и подтверждений; hook
  выполняется до правил/подтверждений, получает JSON на stdin
  (`tool`, `resource`, `input`, `workdir`, `mode`), ограничен таймаутом;
  ошибка/таймаут/ненулевой exit = отказ (`managed_hook_denied`).
- `permission-mode` только сужает режим; `require-sandbox` при
  `tools.SandboxKind()=="none"` даёт fail-closed ошибку запуска.
- `we permissions list` показывает синтетические правила с источником
  `managed`; `we permissions mode` и TUI `/mode`/`/full-access` отклоняют
  повышение выше cap.
- Аудит фиксирует отказ/подтверждение с `rule=managed|managed-hook`.

## Последствия

- `REQ-SEC-034/043` закрыты; `REQ-SEC-040` получает fail-closed managed
  sandbox-требование на Linux (Seatbelt/Windows остаются `OPEN-01`).
- Политика не расширяет права и не хранит секреты; hook получает точный
  payload, но его stdout/stderr не логируются и не попадают в ошибки.
- Тесты: `internal/policy/policy_test.go`,
  `internal/core/managed_policy_test.go`, `internal/cmd/managed_policy_test.go`.

## Пересмотр

При появлении внешнего policy-сервиса/подписи политики или managed
sandbox на других ОС — новый ADR; формат v1 остаётся обратно совместимым.
