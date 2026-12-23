# ADR-0060 — API модели Lua: список, текущая и переключение

2026-12-23 · **ПРИНЯТО** (реализовано; D-184, D-185) ·
[План 0101](../plans/0101.plan-lua-api.md) · [ROADMAP](../../../ROADMAP.md)

## Задача

`model-router` и подобным расширениям нужен маршрут по моделям, но Lua
видел только `we.model.complete(..., {model=ref})`: не было способа узнать
настроенные модели, текущую модель и переключить её на следующем ходу.

## Предложение

- `we.model.list()` — массив таблиц с несекретными метаданными моделей из
  конфигурации: `ref`, `provider`, `model`, `name`, `api`, `context_window`,
  `max_tokens`, `thinking`, `tools`, `input`, `default`. Без base-url,
  заголовков, ключей и цен.
- `we.model.current()` — строка текущего ref (в TUI — выбранная модель, в
  CLI-запуске — модель, с которой запущен процесс).
- `we.model.select(ref)` — переключение активной модели для следующих ходов
  в интерактивном TUI: ref проверяется через `config.Resolve`, обновляются
  `modelRef`/`Session.Header.Model`, отправляется событие `model_select`
  (`model`, `provider`, `source: "extension"`), возвращается `true`. Вне TUI
  (CLI `we run`) — ошибка `model.select: unavailable outside interactive TUI`.
- Все три метода требуют `permissions.model: true` (как `model.complete`);
  пустой ref, неизвестная модель, ошибка конфигурации — ошибка Lua.
- Хост: `LuaCapabilities.ModelList/ModelCurrent/ModelSelect`; TUI передаёт
  мост `tui.ModelState` (`Options.ExtensionModelState`) по аналогии с
  состоянием сессии; CLI-хост использует собственный `modelRef`.

## Вне этой правки

OAuth-провайдеры и динамическое обнаружение моделей (класс Antigravity/
Cursor Auth) не входят: они требуют отдельного контракта авторизации и
реестра провайдеров.

## Проверки

`TestLuaModelAPI` (`pkg/ext`), `TestExtensionModelAPIHost` (`internal/cmd`),
`TestSessionModelStateBridge` (`internal/tui`). Спецификация — `REQ-EXT-061`,
`AC-EXT-13`.

**Утверждено Автором 2026-12-23 (`D-185`):** ADR-0060 принят целиком;
OAuth/динамические провайдеры остаются отдельным шагом.
