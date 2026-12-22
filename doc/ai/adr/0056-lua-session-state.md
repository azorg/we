# ADR-0056 — Branch-aware состояние сессии Lua

2026-12-23 · **ПРОЕКТ РЕАЛИЗОВАН**, требуется решение Автора · D-173 ·
[План 0101](../plans/0101.plan-lua-api.md) · [ROADMAP](../../../ROADMAP.md)

## Задача

Состояние расширений (`todo`, будущий `plan-mode`) должно принадлежать
сессии и ветви, а не глобальному файлу расширения. При `/fork` на индексе
сообщения состояние должно откатываться к точке ветвления, а удаление ключа
не должно терять прежнее значение в более ранней ветви.

## Предложение

- `CustomEntry` получает необязательные поля `index` (число сообщений в
  момент записи; 0 — legacy-запись, всегда общая) и `deleted` (tombstone).
  Формат JSONL обратно совместим (`omitempty`), экспорт/импорт сохраняют
  поля.
- `Session.SetCustomState(type, value)` добавляет запись с `index =
  len(Messages)`; `CustomState` возвращает последнее значение (tombstone —
  отсутствие); `DeleteCustomState` добавляет tombstone, если ключ есть;
  `CustomStateKeys(prefix)` возвращает отсортированные эффективные ключи.
- `ForkPrefix(keep)` копирует только записи с `index <= keep` (legacy с
  `index == 0` — всегда); полный fork/clone сохраняет всё. Так ветвь видит
  состояние на момент fork, включая откат удаления.
- Lua API `we.session.state.get(key)`, `.set(key, value)`, `.delete(key)`,
  `.list()` требует `permissions.session-state: true` (boolean в манифесте).
  Ключ — непустая строка до 128 байт без управляющих символов; значение —
  JSON до 64 КиБ; пустой ключ/превышение/отсутствие права — ошибка Lua.
- Записи хранятся как `custom` с типом `ext-state:<extension>:<key>`.
  Хост (`LuaCapabilities.SessionStateGet/Set/Delete/List`):
  - CLI `we run` — активная сессия (`extHost.session()`), сохранение в конце
    запуска;
  - TUI — мост `tui.SessionState` (Options.ExtensionSessionState), методы
    сессии пишут в `s.sess.Custom` и сохраняют файл через store;
  - без сессии (`--no-session`/нет моста) — ошибка `session state unavailable`.

## Вне этой правки

Полное дерево записей pi с `parentId` и выбором активной ветви внутри одной
сессии не вводится: ветвление остаётся fork-префиксом (`/fork N`), а
`index` задаёт точку ветви. Текущий `we.storage` остаётся глобальным.

## Проверки

`TestCustomStateAndBranch` (`internal/session`), `TestLuaSessionState`
(`pkg/ext`), `TestExtensionSessionStateHost` (`internal/cmd`),
`TestSessionExtensionStateBridge` (`internal/tui`). Спецификация —
`REQ-EXT-058`, `AC-EXT-10`.
