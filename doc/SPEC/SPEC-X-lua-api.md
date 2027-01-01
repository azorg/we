# СПЕЦИФИКАЦИЯ: ПРИЛОЖЕНИЕ X — ПУБЛИЧНЫЙ LUA API

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-X-lua-api.md` |
| Проект | We Extend (`we`) |
| Версия | 0.0.2 |
| Дата | 2026-12-27 |
| Статус | ACTIVE (нормативное приложение) |
| Основание | `REQ-EXT-001`, `REQ-EXT-071`, `SPEC-D` §5, D-267 |

## 1. Границы контракта

Эталон имён и типов публичных точек входа хоста для `api_version: "1"`.
Имена регистрозависимы. Запись функции здесь не выдаёт права на её вызов.
Сигнатуры, проверки разрешений, жизненный цикл и семантика — [SPEC-D](SPEC-D-interfaces.md) §5.
Стандартная библиотека Lua, код самого расширения и проектируемые методы не входят в реестр.
`register`, `invoke`, `event`, `shutdown`, `tool_call_before` и `request_append` —
обратные вызовы, определяемые расширением, а не функции, предоставляемые хостом.
События и этапы вызова проверяются отдельно (`make lua-skill-check`).
`response_presented` — событие фронтенда; `assistant_markdown` — имя для
`registerMessageRenderer`, а не новая функция. Оба контракта в SPEC-D §5.

## 2. Функции хоста

<!-- lua-functions:begin -->
| Назначение | Полные имена |
|---|---|
| Глобальные функции регистрации, событий и вывода | `log` `on` `print` `registerCommand` `registerEntryRenderer` `registerFlag` `registerMessageRenderer` `registerProvider` `registerRenderer` `registerShortcut` `registerTool` `registerToolRenderer` |
| Загрузка модулей расширения | `require` |
| Глобальный JSON | `json.decode` `json.encode` |
| Базовые функции | `we.log` `we.permission` |
| Запуск субагента | `we.agent.spawn` |
| Учётные данные провайдера | `we.auth.delete` `we.auth.set` `we.auth.status` |
| Конфигурация хоста | `we.config.get` `we.config.schema` `we.config.set` |
| SQLite | `we.db.list` `we.db.open` |
| События | `we.events.emit` `we.events.on` |
| Фоновые процессы и задачи | `we.exec.start` `we.task.status` `we.task.cancel` `we.task.deliver` `we.task.write` `we.task.closeInput` `we.task.readError` `we.task.read` `we.task.result` |
| Синхронное исполнение | `we.exec.capture` `we.exec.run` |
| Файлы рабочей области | `we.fs.list` `we.fs.read` `we.fs.write` |
| HTTP(S) и WebSocket-сервер | `we.http.serve` |
| JSON | `we.json.decode` `we.json.encode` |
| Структурированные записи журнала | `we.logger.debug` `we.logger.error` `we.logger.flood` `we.logger.info` `we.logger.trace` `we.logger.warn` |
| Модели и запросы | `we.model.complete` `we.model.completeAsync` `we.model.current` `we.model.list` `we.model.select` `we.model.stream` |
| HTTP(S)-клиент | `we.net.request` `we.net.requestAsync` |
| OAuth device flow и авторизация в браузере | `we.oauth.authorize_cancel` `we.oauth.authorize_poll` `we.oauth.authorize_start` `we.oauth.device_start` `we.oauth.token` |
| Динамические провайдеры | `we.providers.register` `we.providers.remove` |
| Индекс (провайдер) | `we.index.db.open` `we.index.db.size` `we.index.register` `we.index.workspace.fingerprint` `we.index.workspace.read` `we.index.workspace.scan` |
| Разрешённые значения окружения | `we.secrets.get` |
| История и буквальная отправка | `we.session.cancelEditorText` `we.session.editorTextStatus` `we.session.messages` `we.session.requestEditorText` `we.session.submitText` |
| Состояние ветви | `we.session.state.delete` `we.session.state.get` `we.session.state.list` `we.session.state.set` |
| Таймеры текущей области | `we.session.timer.after` `we.session.timer.cancel` |
| Параметры расширения | `we.settings.get` `we.settings.schema` `we.settings.set` |
| Хранилище расширения | `we.storage.delete` `we.storage.get` `we.storage.list` `we.storage.namespace` `we.storage.set` |
| Часы и пауза | `we.time.monotonic_ms` `we.time.sleep_ms` `we.time.unix_ms` |
| UI, виджеты, диалоги и основной редактор | `we.ui.clearWidget` `we.ui.confirm` `we.ui.custom` `we.ui.editor` `we.ui.getEditorText` `we.ui.input` `we.ui.insertEditorText` `we.ui.notify` `we.ui.removeCustom` `we.ui.select` `we.ui.setEditorText` `we.ui.setFooter` `we.ui.setHeader` `we.ui.setHiddenThinkingLabel` `we.ui.setStatus` `we.ui.setWidget` `we.ui.setWorkingIndicator` `we.ui.setWorkingMessage` |
| WebSocket-клиент | `we.ws.connect` |
<!-- lua-functions:end -->

## 3. Таблицы и контекст

<!-- lua-tables:begin -->
`ctx` `json` `we` `we.agent` `we.auth` `we.config` `we.db` `we.events` `we.exec` `we.fs` `we.http` `we.index` `we.index.db` `we.index.workspace` `we.json` `we.logger` `we.model` `we.net` `we.oauth` `we.providers` `we.secrets` `we.session` `we.session.state` `we.session.timer` `we.settings` `we.storage` `we.task` `we.time` `we.ui` `we.ws`
<!-- lua-tables:end -->

Данные вызова (не методы):

<!-- lua-context:begin -->
`ctx.session_id` `ctx.workdir` `ctx.timeout_ms` `ctx.request_id` `ctx.route`
<!-- lua-context:end -->

Глобальные `json` и `we.json` доступны
по обоим путям. Для `we.ui.getEditorText`, `we.ui.setEditorText`,
`we.ui.insertEditorText`, `we.session.submitText` наличие функции в VM не
означает наличия активного пользовательского сочетания или разрешения.
`we.session.requestEditorText` (только из таймера, с правами
`editor-submit` и `editor-write` и явными разрешениями установки) ставит
один проверенный буквальный текст в очередь ввода: пустой редактор — сразу
отправка, непустой — вставка в позицию курсора с разделяющими пробелами;
`we.session.editorTextStatus` возвращает
`pending`/`submitted`/`inserted`/`cancelled`/`failed`/`unknown`,
`we.session.cancelEditorText` отзывает ожидающий запрос. Наличие методов
также не означает разрешения.

## 4. Методы объектов

Префикс — условное имя экземпляра. Точка и двоеточие показывают способ вызова.

<!-- lua-methods:begin -->
| Источник | Методы |
|---|---|
| Результат открытия БД | `db:close` `db:exec` `db:query` `db:set_user_version` `db:transaction` `db:user_version` |
| Аргумент обработчика транзакции | `tx:exec` `tx:query` `tx:set_user_version` `tx:user_version` |
| Пространство имён хранилища | `ns.delete` `ns.get` `ns.list` `ns.set` |
| HTTP-сервер | `srv:port` `srv:stop` `srv:url` |
| Клиентское соединение WebSocket | `client:close` `client:receive` `client:send` `client:subprotocol` |
| Серверное соединение WebSocket | `conn:close` `conn:receive` `conn:send` `conn:subprotocol` |
<!-- lua-methods:end -->

`conn:receive` — только заглушка с ошибкой: сообщения сервера доставляются
событием `message`. Для чтения на клиенте применяется `client:receive`.
Транзакция не предоставляет `close` или вложенную `transaction`.

## 5. Правило изменения

При добавлении, удалении, переносе или переименовании функции в том же изменении
обновляются настоящий перечень, контракт SPEC-D, скил, справка RU/EN и
руководство `doc/manual/extensions.{ru,en}.md` (`REQ-EXT-074`),
проверяется совместимость существующих расширений. `make lua-api-check` сравнивает
таблицы и функции с установленным API VM, а методы — с таблицами объектов,
и проверяет, что каждое имя настоящего приложения встречается в руководстве
RU и EN (`TestLuaAPISpecManualCompleteness`).
Лишнее, отсутствующее или повторное имя, смена типа и потеря маркеров — ошибка.
Нельзя заменять эталон автоматической перезаписью из реализации. Проверка имён
не доказывает совместимость аргументов, результатов, полномочий или тайм-аутов:
для них нужны контрактные тесты и `make lua-check`.
