---
id: reference-api
title: Референс API расширений
summary: Однострочные сигнатуры API Lua, Go/Python-моста, событий и MCP
tags: [api, lua, go, python, mcp, расширения, reference]
---

# Референс API расширений

Однострочные сигнатуры с кратким описанием; полные параметры и примеры — в теме `extensions-guide` и полном руководстве `extensions`.

## Lua API (основное)

- `registerTool{name, description, schema, handler}` — зарегистрировать инструмент расширения (tools)
- `registerCommand{name, description, handler}` — зарегистрировать команду /<name>
- `registerShortcut(key, {description, handler})` — зарегистрировать горячую клавишу
- `registerFlag{name, description, handler}` — зарегистрировать длинную опцию
- `registerProvider{name, ...}` — зарегистрировать провайдера (permissions.providers)
- `registerRenderer{kind, ...} / registerMessageRenderer / registerEntryRenderer / registerToolRenderer` — пользовательский рендерер UI
- `on(event, handler)` — подписаться на событие/хук (message_end, turn_end, tool_call, tool_call_before, agent_settled, response_presented, subagent_start, subagent_end, session_before_compact, ...)
- `we.permission(name)` — проверить право из манифеста
- `we.config.get(key) / set(key, value) / schema()` — чтение/запись настроек we по схеме
- `we.net.requestAsync({url=..., ...})` — фоновый HTTP → ID (net и session-tasks, без net-ask)
- `we.model.stream(messages, opts) / we.task.read(id)` — потоковый предпросмотр, полный ответ через task.result
- `we.model.completeAsync(messages, {model=..., ...})` — запрос модели → ID (model и session-tasks)
- `we.net.request(url|opts)` — HTTP(S)-запрос (permissions.net / net-ask)
- `we.http.serve(opts) -> url(), port(), stop()` — HTTP(S)/WebSocket-сервер (permissions.listen)
- `we.ws.connect(url, opts) -> send, receive, close, subprotocol` — WebSocket-клиент
- `we.db.open(name) / we.db.list(); handle: exec, query, transaction, user_version, set_user_version, close` — SQLite в изолированном каталоге (permissions.db)
- `we.model.complete(messages, opts) / list() / current() / select(ref)` — синхронный вызов модели, ответ .text (permissions.model)
- `we.providers.register(spec) / remove(name)` — динамические провайдеры в памяти
- `we.auth.set(provider, type, secret) / status(provider) / delete(provider)` — учётные данные провайдеров (permissions.auth)
- `we.oauth.device_start / token; authorize_start / authorize_poll / authorize_cancel` — OAuth device-flow и браузерный PKCE
- `we.agent.spawn(role, prompt, opts)` — запустить субагента по роли (permissions.agent)
- `we.session.messages() / we.session.state.get|set|delete|list(key)` — сообщения сессии и состояние ветви сессии
- `we.session.timer.after(ms, fn) / we.session.timer.cancel(id)` — одноразовые таймеры живой сессии с явным разрешением
- `we.storage.get|set|delete|list|namespace` — хранилище расширения ~/.we/ext-state/<name>.json (0600)
- `we.settings.get(key)` — значение параметра расширения из манифеста config
- `we.fs.read(path) / write(path, content) / list(path)` — файловые операции в workspace (permissions.fs)
- `we.task.write(id, data) / we.task.closeInput(id)` — очередь stdin и EOF (interactive, Linux)
- `we.task.read(id) / we.task.readError(id)` — байты stdout и stderr (interactive, Linux)
- `we.exec.start(command, argv, opts?)` — фоновый процесс → ID (exec и явное session-tasks)
- `we.task.deliver(id, mode)` — резервирование stdout в текущем сочетании (insert или submit)
- `we.task.status(id) / we.task.cancel(id) / we.task.result(id)` — состояние, запрос отмены и однократное получение результата
- `we.exec.capture(command, argv, opts) / we.exec.run(command, args)` — запуск команды без оболочки (permissions.exec)
- `we.secrets.get(name)` — значение окружения по allowlist (permissions.secrets)
- `we.time.unix_ms() / monotonic_ms() / sleep_ms(n)` — время и пауза
- `we.log(...) / we.logger.{flood,trace,debug,info,warn,error}(message, fields)` — журналирование расширения (permissions.log)
- `we.events.emit(name, payload)` — отправить внутреннее событие
- `we.ui.notify / setStatus / setWidget / clearWidget / setHeader / setFooter / setWorkingMessage / setWorkingIndicator / setHiddenThinkingLabel / select / confirm / input / editor` — UI-мост TUI: уведомления, виджеты, диалоги
- `we.ui.getEditorText()` — исходный черновик в обработчике клавиши (editor-read)
- `we.ui.setEditorText(text) / we.ui.insertEditorText(text)` — замена или вставка с undo (editor-write)
- `we.session.submitText(text)` — буквальный запрос при пустом редакторе (editor-submit)
- `we.ui.custom / removeCustom` — пользовательский оверлей UI
- `json.encode(value) / json.decode(text)` — JSON-помощники
- `ctx.session_id / ctx.workdir / ctx.timeout_ms / ctx.request_id / ctx.route` — контекст вызова (только чтение)

## Извлечённые символы Lua

<!-- lua-symbols:begin -->
- `ctx` — функция/поле Lua API (подробнее — `extensions`)
- `json` — функция/поле Lua API (подробнее — `extensions`)
- `json.decode` — функция/поле Lua API (подробнее — `extensions`)
- `json.encode` — функция/поле Lua API (подробнее — `extensions`)
- `log` — функция/поле Lua API (подробнее — `extensions`)
- `on` — функция/поле Lua API (подробнее — `extensions`)
- `print` — функция/поле Lua API (подробнее — `extensions`)
- `registerCommand` — функция/поле Lua API (подробнее — `extensions`)
- `registerEntryRenderer` — функция/поле Lua API (подробнее — `extensions`)
- `registerFlag` — функция/поле Lua API (подробнее — `extensions`)
- `registerMessageRenderer` — функция/поле Lua API (подробнее — `extensions`)
- `registerProvider` — функция/поле Lua API (подробнее — `extensions`)
- `registerRenderer` — функция/поле Lua API (подробнее — `extensions`)
- `registerShortcut` — функция/поле Lua API (подробнее — `extensions`)
- `registerTool` — функция/поле Lua API (подробнее — `extensions`)
- `registerToolRenderer` — функция/поле Lua API (подробнее — `extensions`)
- `require` — функция/поле Lua API (подробнее — `extensions`)
- `we` — функция/поле Lua API (подробнее — `extensions`)
- `we.agent` — функция/поле Lua API (подробнее — `extensions`)
- `we.agent.spawn` — функция/поле Lua API (подробнее — `extensions`)
- `we.auth` — функция/поле Lua API (подробнее — `extensions`)
- `we.auth.delete` — функция/поле Lua API (подробнее — `extensions`)
- `we.auth.set` — функция/поле Lua API (подробнее — `extensions`)
- `we.auth.status` — функция/поле Lua API (подробнее — `extensions`)
- `we.config` — функция/поле Lua API (подробнее — `extensions`)
- `we.config.get` — функция/поле Lua API (подробнее — `extensions`)
- `we.config.schema` — функция/поле Lua API (подробнее — `extensions`)
- `we.config.set` — функция/поле Lua API (подробнее — `extensions`)
- `we.db` — функция/поле Lua API (подробнее — `extensions`)
- `we.db.list` — функция/поле Lua API (подробнее — `extensions`)
- `we.db.open` — функция/поле Lua API (подробнее — `extensions`)
- `we.events` — функция/поле Lua API (подробнее — `extensions`)
- `we.events.emit` — функция/поле Lua API (подробнее — `extensions`)
- `we.events.on` — функция/поле Lua API (подробнее — `extensions`)
- `we.exec` — функция/поле Lua API (подробнее — `extensions`)
- `we.exec.capture` — функция/поле Lua API (подробнее — `extensions`)
- `we.exec.run` — функция/поле Lua API (подробнее — `extensions`)
- `we.exec.start` — функция/поле Lua API (подробнее — `extensions`)
- `we.fs` — функция/поле Lua API (подробнее — `extensions`)
- `we.fs.list` — функция/поле Lua API (подробнее — `extensions`)
- `we.fs.read` — функция/поле Lua API (подробнее — `extensions`)
- `we.fs.write` — функция/поле Lua API (подробнее — `extensions`)
- `we.http` — функция/поле Lua API (подробнее — `extensions`)
- `we.http.serve` — функция/поле Lua API (подробнее — `extensions`)
- `we.index` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.db` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.db.open` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.db.size` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.register` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.workspace` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.workspace.fingerprint` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.workspace.read` — функция/поле Lua API (подробнее — `extensions`)
- `we.index.workspace.scan` — функция/поле Lua API (подробнее — `extensions`)
- `we.json` — функция/поле Lua API (подробнее — `extensions`)
- `we.json.decode` — функция/поле Lua API (подробнее — `extensions`)
- `we.json.encode` — функция/поле Lua API (подробнее — `extensions`)
- `we.log` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.debug` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.error` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.flood` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.info` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.trace` — функция/поле Lua API (подробнее — `extensions`)
- `we.logger.warn` — функция/поле Lua API (подробнее — `extensions`)
- `we.model` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.complete` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.completeAsync` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.current` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.list` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.select` — функция/поле Lua API (подробнее — `extensions`)
- `we.model.stream` — функция/поле Lua API (подробнее — `extensions`)
- `we.net` — функция/поле Lua API (подробнее — `extensions`)
- `we.net.request` — функция/поле Lua API (подробнее — `extensions`)
- `we.net.requestAsync` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth.authorize_cancel` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth.authorize_poll` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth.authorize_start` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth.device_start` — функция/поле Lua API (подробнее — `extensions`)
- `we.oauth.token` — функция/поле Lua API (подробнее — `extensions`)
- `we.permission` — функция/поле Lua API (подробнее — `extensions`)
- `we.providers` — функция/поле Lua API (подробнее — `extensions`)
- `we.providers.register` — функция/поле Lua API (подробнее — `extensions`)
- `we.providers.remove` — функция/поле Lua API (подробнее — `extensions`)
- `we.secrets` — функция/поле Lua API (подробнее — `extensions`)
- `we.secrets.get` — функция/поле Lua API (подробнее — `extensions`)
- `we.session` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.cancelEditorText` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.editorTextStatus` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.messages` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.requestEditorText` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.state` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.state.delete` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.state.get` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.state.list` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.state.set` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.submitText` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.timer` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.timer.after` — функция/поле Lua API (подробнее — `extensions`)
- `we.session.timer.cancel` — функция/поле Lua API (подробнее — `extensions`)
- `we.settings` — функция/поле Lua API (подробнее — `extensions`)
- `we.settings.get` — функция/поле Lua API (подробнее — `extensions`)
- `we.settings.schema` — функция/поле Lua API (подробнее — `extensions`)
- `we.settings.set` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage.delete` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage.get` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage.list` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage.namespace` — функция/поле Lua API (подробнее — `extensions`)
- `we.storage.set` — функция/поле Lua API (подробнее — `extensions`)
- `we.task` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.cancel` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.closeInput` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.deliver` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.read` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.readError` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.result` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.status` — функция/поле Lua API (подробнее — `extensions`)
- `we.task.write` — функция/поле Lua API (подробнее — `extensions`)
- `we.time` — функция/поле Lua API (подробнее — `extensions`)
- `we.time.monotonic_ms` — функция/поле Lua API (подробнее — `extensions`)
- `we.time.sleep_ms` — функция/поле Lua API (подробнее — `extensions`)
- `we.time.unix_ms` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.clearWidget` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.confirm` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.custom` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.editor` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.getEditorText` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.input` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.insertEditorText` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.notify` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.removeCustom` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.select` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setEditorText` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setFooter` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setHeader` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setHiddenThinkingLabel` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setStatus` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setWidget` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setWorkingIndicator` — функция/поле Lua API (подробнее — `extensions`)
- `we.ui.setWorkingMessage` — функция/поле Lua API (подробнее — `extensions`)
- `we.ws` — функция/поле Lua API (подробнее — `extensions`)
- `we.ws.connect` — функция/поле Lua API (подробнее — `extensions`)
<!-- lua-symbols:end -->

## Мост Go/Python (JSON-RPC)

- `config.get / config.set / config.schema`
- `net.request`
- `model.complete`
- `agent.spawn`
- `session.messages`
- `storage.get / storage.set`
- `events.emit`
- `permission`
- `ui.notify / ui.status / ui.widget / ui.header / ui.footer / ui.workingMessage / ui.workingIndicator / ui.hiddenThinkingLabel / ui.select / ui.confirm / ui.input / ui.editor`

## MCP — контракт сервера

- `initialize`
- `tools/list`
- `tools/call`
- `stdio: JSON-RPC 2.0 line-delimited on stdin/stdout`
- `http: POST /rpc (JSON-RPC 2.0), OAuth login/logout`

