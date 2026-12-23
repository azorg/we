# ADR-0059 — Изолированные SQLite-базы для Lua-расширений

2026-12-23 · **ПРОЕКТ РЕАЛИЗОВАН, на согласовании** ·
[Исследование 0028](../research/0028.sqlite-extension-api.md) ·
[План 0105](../plans/0105.plan-lua-sqlite.md) ·
[План 0101](../plans/0101.plan-lua-api.md) · [ROADMAP](../../../ROADMAP.md)

## Задача

`ROADMAP.md` (NOW SQLite) и план `0101` §4 требуют дать Lua-расширениям
изолированные базы SQLite: параметры запросов, транзакции, миграции, квоты
и полнотекстовый поиск (FTS5), — при `CGO_ENABLED=0` и без доступа к чужим
файлам. Исследование `0028` показало: `mattn/go-sqlite3` требует CGO и
динамической libc; прямой `modernc.org/sqlite` v1.60.1 собирается без CGO,
но не даёт authorizer и пропускает `ATTACH DATABASE`; обёртка
`zombiezen.com/go/sqlite` v1.4.2 (ISC, внутри `modernc.org/sqlite` v1.37.1,
SQLite 3.49.2) собирается без CGO (≈5,6 МБ stripped, RSS ≈11,6 МБ) и
предоставляет `SetAuthorizer`, `SetDefensive`, `SetInterrupt`, `Limit`,
`SetBusyTimeout`.

## Решение (предлагается)

### Драйвер и зависимость

Выбрать `zombiezen.com/go/sqlite` v1.4.2 (ISC) с транзитивным
`modernc.org/sqlite` v1.37.1 (BSD-3-Clause, SQLite public domain) только
для нового файла `internal/cmd/ext_db.go` (без отдельного пакета).
Зависимость добавляется в `go.mod`/`go.sum` и фиксируется в
`pkg/EXTERNAL.md` (версия, лицензия, размер/память, Linux/Windows).
Прямой `modernc.org/sqlite` v1.60.1 отклонён из-за отсутствия authorizer;
`github.com/mattn/go-sqlite3` — из-за CGO.

### Права, изоляция, квота

- `permissions.db: true` (boolean, deny-by-default; иное значение отклоняет
  `we ext lint`). Без права любой `we.db.*` — ошибка Lua
  `permission denied: db`.
- Каталог экземпляра: `<agentDir>/ext-db/<имя-расширения>/` (0700, файлы
  0600), отдельно от `ext-state/*.json`; имя расширения — `ext.ValidateName`,
  каталоги/файлы проверяются `Lstat` (симлинк/не-regular — отказ), открытие
  через `os.OpenRoot` там, где возможно; выход из каталога запрещён.
- Имя базы: `^[a-z0-9][a-z0-9_-]{0,31}$`, файл `<каталог>/<имя>.sqlite`.
  `ATTACH/DETACH`, `VACUUM`, `VACUUM INTO`, произвольные `PRAGMA` и
  `load_extension` запрещены: `SetAuthorizer` (OpAttach/OpDetach/OpPragma
  кроме `user_version`, OpFunction-blocklist `load_extension`/`writefile`/
  `readfile`/`fts3_tokenizer`/`zipfile`, OpCreateVTable только `fts5`),
  проверка одного SQL-оператора (`PrepareTransient` trailing bytes == 0) и
  запрет ключевых слов `VACUUM`/`ATTACH`/`DETACH` вне строк/комментариев;
  `SetDefensive(true)`, DQS отключён драйвером.
- Хостовые настройки: `foreign_keys=ON`, `journal_mode=WAL`,
  `temp_store=MEMORY`, `busy_timeout` ≤ 1000 мс (в пределах срока вызова),
  `LimitLength`/`LimitSQLLength`/`LimitAttached=0`/`LimitVariableNumber`/etc;
  отмена/таймаут расширения — `SetInterrupt(ctx.Done())`.
- Квота: `permissions.limits.db-max-mb` (целое 1..256, по умолчанию 32) на
  каталог экземпляра. При открытии `PRAGMA max_page_count = quota/page_size`;
  после записи проверяется суммарный размер файлов `*.sqlite*` (включая
  `-wal`/`-shm`); превышение — ошибка Lua, данные не портятся.
- Не более 4 открытых баз на расширение; повторный `we.db.open(name)`
  возвращает тот же handle; `close()` закрывает и удаляет его из кэша;
  выгрузка/`shutdown()`/`Close()` рантайма закрывают все соединения.

### Lua API

- `we.db.open(name)` → handle; `we.db.list()` → отсортированный массив имён
  существующих баз экземпляра.
- `handle:exec(sql, params?)` → `{changes=..., last_insert_id=...}`;
  один оператор без возврата строк; параметры — Lua-массив скаляров
  (`nil`/boolean/number/string), позиционные `?`; несоответствие числа
  параметров — ошибка.
- `handle:query(sql, params?, max_rows?)` → массив строк-таблиц
  `{column=value}`; `max_rows` по умолчанию 500 (1..5000), суммарный размер
  результата ≤ 4 МиБ; превышение — ошибка без частичного результата.
  Значения: NULL — отсутствующее поле (`row.col == nil`), целое в пределах
  ±(2^53−1) — Lua number, больше — десятичная строка, real — number,
  text — Lua string, BLOB — Lua string с сырыми байтами. Параметры: `nil`,
  boolean, number (целое в пределах int64 — integer bind, иначе real),
  string (BLOB-параметры не поддерживаются).
- `handle:transaction(fn)` — `BEGIN IMMEDIATE`, передаёт `tx` с теми же
  `exec`/`query`/`user_version`/`set_user_version`; успешный возврат `fn` —
  `COMMIT`, ошибка/отмена — `ROLLBACK`; возвращает результат `fn`; вложенная
  транзакция — ошибка.
- `handle:user_version()` / `handle:set_user_version(n)` (0..2^31−1) —
  миграции; `PRAGMA user_version` в SQL разрешён только через эти методы
  (authorizer допускает лишь pragma `user_version`).
- `handle:close()`; любые вызовы после закрытия — ошибка.
- Ошибки Lua: `db.open: ...`, `db.exec: ...`, `db.query: ...`,
  `db.transaction: ...`; SQL и параметры в журнал/аудит не пишутся.

### Нормативные требования

- `REQ-EXT-062` (`SPEC-D` §5), `AC-EXT-14` (`SPEC-Q`), обновление
  `SPEC-B` (SQLite расширений отдельно от `OPEN-03`), `SPEC-D` — права и
  capability-таблица, `TRACE-MAP.tsv`/`TRACE.tsv`, `pkg/EXTERNAL.md`,
  `doc/manual/extensions.ru.md`/`extensions.en.md` (раздел Lua API, таблица
  прав), `doc/ai/quality/PROVENANCE.md` при необходимости.
- Пилот/пример: при реализации показать расширение с FTS5-поиском или
  пример в руководстве; `we ext lint` проверяет `permissions.db` и
  `limits.db-max-mb`.

### Проверки

- `pkg/ext`: fake `DBHandle` — право `db`, отказ без права, все методы,
  типы значений/параметров, `max_rows`/лимит результата, транзакции
  commit/rollback, `user_version`, `close`, ошибки, validation манифеста.
- `internal/cmd`: реальный SQLite — путь/права файлов, изоляция, симлинк,
  `ATTACH`/`VACUUM`/`PRAGMA`/`load_extension` отклонены, FTS5, транзакции,
  миграции, квота (1..256 МБ), `SetInterrupt`/таймаут, лимиты строк/байт,
  закрытие на выгрузке, отказ без права.
- Гейты: `go test ./pkg/ext ./internal/cmd`, `make check-external`,
  `make blanklines-check`, `make check` (по готовности дерева),
  `make readme`/`confdocs-check` при изменении README пакетов.

## Открытые вопросы Автору

1. Согласовать драйвер `zombiezen.com/go/sqlite` v1.4.2 и API (имена
   методов, квота по умолчанию 32 МБ, лимит 4 открытых баз, максимум
   500/5000 строк, 4 МиБ результата).
2. Нужен ли `we.db.memory()` (эфемерная база) и пилотное расширение с FTS5
   в `extensions/` (или только пример в руководстве).
3. Подтвердить значения: NULL как отсутствующее поле, большие целые
   строками, BLOB как Lua-строка байт.
