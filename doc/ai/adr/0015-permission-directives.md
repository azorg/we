# ADR-0015: Короткие директивы прав `read-all` и `all`

| Поле | Значение |
|---|---|
| Номер | ADR-0015 |
| Файл | `doc/ai/adr/0015-permission-directives.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО |
| Решение | `D-69` |
| Область | `internal/perm`, `internal/config`, `internal/policy`, `internal/core`, `internal/cmd`, `internal/tui` |
| Заменяет | — |
| Заменён | — |
| Основание | указание Автора 2026-12-20; `REQ-SEC-003/043`, `ADR-0009`; потребность в коротких командах для типовой работы |
| Согласовано | Автор |

## 1. Контекст

Лимитированная выдача прав (`we permissions allow <tool> [resource]`)
хороша для точных правил, но для типовой работы требует нескольких
команд и ручного перечисления путей/инструментов. Автор запросил
простые директивы вида `read-all` и `all`: все операции чтения
(`read`, `grep`, `find`, `ls`) и полный доступ к файлам и подкаталогам,
а также все операции — без ослабления существующих guardrails,
managed policy и аудита.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Директивы в `internal/perm` раскрываются в обычные правила с ресурсом `**`; отдельно алиасы режимов `read-all`=`ask`, `all`=`full-access`; CLI/TUI/конфигурация используют один сервис | прозрачно в `list`/`revoke`/`reset`, ноль изменений схемы store, совместимость с правилами/проектным сужением/managed policy; hard-deny сохраняется | директивы создают несколько строк правил; `revoke read-all` удаляет совпадающие правила других директив с тем же ресурсом |
| B. Новый тип правила/схема с полем `directive` | точное различение источника | меняет DTO/store, миграции, конфликт с «минимальным диффом» и существующими reader'ами |
| C. Директива как новый `full-access`-подобный режим только в CLI/TUI | короче код | не работает как сохраняемое разрешение для проекта/пользователя в default `chat`; дублирует движок правил |

## 3. Решение

Выбран A.

- `read-all`: правила `allow` для `read`, `grep`, `find`, `ls`, ресурс
  `**` (все файлы и подкаталоги), область по умолчанию `project`;
  поддерживаются `--scope session|project|user`, `--resource`, `deny` и
  `revoke`.
- `all`: то же для всех встроенных инструментов (`read`, `write`, `edit`,
  `bash`, `grep`, `find`, `ls`); это «все инструменты по правилам», а не
  обход guard — hard-deny (секреты, защищённые пути, повышение
  привилегий) и managed policy остаются.
- Режимы: `ParseMode` принимает `read-all`/`read-all`-варианты и `all`
  как алиасы `ask`/`full-access`, нормализуя значение в канонические
  `ask`/`full-access`; `Config.Normalize`/`Validate`, `policy.LoadPath`/
  `modeRank`/`CapMode`, CLI-флаги и TUI используют `perm.ParseMode`.
- CLI: `we permissions read-all|all` (эквивалент `allow`),
  `allow|deny|revoke read-all|all`, `mode read-all|all`,
  `--permission-mode read-all|all`.
- TUI: `/permissions read-all|all`, `allow|deny|revoke read-all|all`,
  `mode read-all|all`, `/mode read-all|all`, подсказки и справка
  реестра команд.
- Конфигурация: `permission-mode: read-all|all` принимается и
  нормализуется к `ask`/`full-access`; `we config get/set/unset
  permission-mode` и `/settings` эквивалентны; проектные настройки только
  сужают (строгость учитывает алиасы).
- Безопасность/аудит: выдача/отзыв пишут событие `permission`;
  неизвестная директива — ошибка/код 2; `list` показывает развёрнутые
  правила с источником; `full-access`-алиас `all` сохраняет
  предупреждение и managed cap.

## 4. Последствия

- `REQ-SEC-048`, `AC-SEC-04`; обновлены `SPEC.md`, `SPEC-B/C/D/F/H/P/Q/T/V`,
  `TRACE-MAP.tsv`/`TRACE.tsv`, руководство и man RU/EN, справка CLI,
  реестр TUI.
- Тесты `internal/perm`, `internal/config`, `internal/policy`,
  `internal/core`, `internal/cmd`, `internal/tui`; генерация
  `internal/config/docs_gen.go`/README из go doc.
- Схема `~/.we/permissions.yaml` и проектных файлов не меняется.

## 5. Риск и пересмотр

Риск: `revoke read-all` может затронуть правила инструментов чтения с
ресурсом `**`, созданные другой директивой (`all`), поскольку схема не
хранит источник директивы; это документируется и приемлемо для
прозрачного сброса/отзыва (`reset` доступен). Риск неверного понимания
`all` как обхода guard: документация и справка явно разделяют директиву
`all` (правила) и режим `full-access`/алиас `all` (предупреждение,
managed cap). Пересмотр — при расширении групп инструментов или
потребности в точном источнике директив (тогда ADR с полем `directive`).

## 6. Ссылки

`doc/ai/adr/0009-permissions-and-approval.md`, `doc/SPEC/SPEC-F-security.md`
(`REQ-SEC-003/043/048`), `doc/SPEC/SPEC-Q-acceptance.md` (`AC-SEC-04`),
`doc/ai/plans/0063.plan-permission-directives.md`,
`doc/ai/quality/DECISIONS.md` (`D-69`).
