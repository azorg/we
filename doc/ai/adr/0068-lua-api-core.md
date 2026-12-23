# ADR-0068 — Lua API расширений: ядро, контекст, состояние и наблюдаемость

| Поле | Значение |
|---|---|
| Статус | **ДЕЙСТВУЕТ** (консолидация; `D-205`) |
| Дата | 2026-12-23 |
| Заменяет | ADR-0046, ADR-0047, ADR-0294, ADR-0052, ADR-0053, ADR-0054, ADR-0056, ADR-0057, ADR-0058, ADR-0060 |
| Связанные | [план 0101](../plans/0101.plan-lua-api.md), [ROADMAP](../../../ROADMAP.md), исследование `0024` |

Документ объединяет решения по ядру Lua API для популярных расширений
pi/opencode. Детали и история обоснований остаются в заменённых ADR.

## 1. Хуки с результатом и контекст запроса

- `tool_call_before` (`permissions` opt-in, `provides.hooks`): получает
  `{id, tool, resource}` после маскирования, без аргументов; возвращает
  `pass`, `block` или `ask`. Фильтры только сужают права; `block` исключает
  исполнение, `ask` требует одноразового подтверждения после всех фильтров,
  ошибка/таймаут/неизвестный ответ — fail-closed; аудит без аргументов.
- Дополнения запроса `input`/`context`/`session_before_compact` через
  `permissions.request-append` и `request_append(stage, data)` → `{append=...}`
  (≤32 КиБ на этап, порядок загрузки, маскирование, предпросмотр, без
  исполнения как команд/инструментов); `input` дописывается один раз,
  `context` — только в копию запроса, инструкции — в сводку.
- `ctx.session_id`, `ctx.workdir`, `ctx.timeout_ms`, `ctx.request_id`,
  `ctx.route` обновляются хостом перед каждым вызовом (tool/command/flag/
  renderer/event/filter/request_append/HTTP/WS); изменение таблицы из Lua
  хост не меняет.

## 2. Права, таймауты, процессы и параметры

- Права deny-by-default; wildcard `*` в `fs`/`net`/`exec`/`secrets`
  запрещён; `limits.timeout-seconds` сужает таймаут хоста (меньший из двух),
  отмена доходит до сети/процессов/субагентов.
- `we.exec.capture(command, argv, opts?)` — без оболочки, только
  `permissions.exec`, `stdin` ≤128 Б, `env` только `LANG`/`LC_ALL`/`TZ`,
  `timeout_ms`; результат `exit_code` (−1 сигнал/таймаут), `stdout`/`stderr`
  каждый ≤1 МиБ с `truncated`, `timed_out`, `duration_ms`; Linux завершает
  группу процессов; `we.exec.run` сохраняет строковый контракт.
- `we.time.unix_ms()/monotonic_ms()/sleep_ms(n)` — отменяемые целые мс.
- `we.settings.get/schema` и `set` (только `permissions.settings-write`):
  типизированная схема `manifest.config` (boolean/integer/number/string,
  default, enum, границы, ≤64 КиБ), значения в `~/.we/ext-config/NAME.yaml`,
  приоритет default → manifest → overrides, CLI/TUI `we ext config`,
  изоляция проектных/внешних копий.
- `we.storage` `get/set/delete/list/namespace`: per-extension файл
  `~/.we/ext-state/NAME.json` (0600), `list(prefix)` сортирован,
  `namespace(name)` — префикс `name:`.
- `we.session.state.get/set/delete/list` (`permissions.session-state`):
  branch-aware записи `ext-state:<ext>:<key>` с `index` и tombstone;
  `ForkPrefix(keep)` сохраняет `index <= keep`; ключ ≤128 Б, JSON ≤64 КиБ;
  CLI/TUI-мост сохраняет в сессию.
- `we.model.list/current/select` (`permissions.model`): несекретные
  метаданные, текущий ref, переключение активной модели TUI (`model_select`,
  `Session.Header.Model`); вне TUI select недоступен.

## 3. Журналирование, наблюдаемость и сеть

- `we.logger.flood/trace/debug/info/warn/error(message, fields?)` только с
  `permissions.log`: сообщение ≤4096 Б, ≤32 полей, значения ≤1024 Б;
  хост добавляет `extension/runtime/session_id/request_id/route`, удаляет
  чувствительные имена, маскирует redaction, очищает управляющие символы;
  файл `~/.we/logs/ext/NAME.log` лениво (0700/0600, без симлинков), ротация
  10 МБ/10 дней/5 архивов, общий предел `~/.we/logs` 100 МБ
  (`rotation.max-total-mb`), очередь 256 без Lua-объектов с докачкой до 2 с;
  `logger.yaml|json` (`core`, `rotation`, `extensions.defaults/overrides`),
  приоритет built-in → manifest hints (`info/warn/error`, `logfmt/json`) →
  defaults → overrides; без файла — прежние `stderr`/`WE_LOG_FILE`.
- Событие `usage` после каждого ответа провайдера: `session_id`, `model`,
  накопительные токены/стоимость/энергия/байты/длительность; `we.ui.clearWidget
  (position?)` очищает `above`/`below`; без UI — `ui unavailable`.
- `permissions.net` — статический allowlist; `permissions.net-ask: true`
  подтверждает неизвестный хост через UI один раз на процесс (отказ/без UI —
  отказ; allowlist в памяти, на диск не пишется).

## 4. Реализация и проверки

- `pkg/ext` (`lua.go`, `settings.go`, `lua_logger.go`, `lua_ws.go` и др.),
  `internal/cmd/ext_host.go`, `internal/cmd/ext_logger.go`,
  `internal/core`, `internal/session`, `internal/tui`, `internal/log`.
- Тесты: `TestLuaManifestTimeout`, `TestLuaCapture`, `TestLuaTime`,
  `TestLuaSettings`, `TestLuaContextAndStorageExtensions`,
  `TestCustomStateAndBranch`, `TestLuaSessionState`, `TestLuaLogger`,
  `TestExtensionLogSink*`, `TestUsageExtensionEvent`, `TestLuaUIClearWidget`,
  `TestLuaNetAskPermission`, `TestLuaModelAPI`, `TestLuaAPIConformance`,
  `make lua-check`. Спецификация — `REQ-EXT-051..061`, `AC-EXT-03..15`.

## 5. Границы

- OAuth-провайдеры, сеть/WebSocket/HTTP, SQLite и динамические провайдеры —
  в ADR-0069. Системный промпт (ADR-0055), redaction (ADR-0043/0045/0049/
  0051) и TUI-паритет (ADR-0050 и др.) остаются отдельными решениями.
