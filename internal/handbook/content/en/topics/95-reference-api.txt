---
id: reference-api
title: Extension API reference
summary: One-line signatures of Lua API, Go/Python bridge, events and MCP
tags: [api, lua, go, python, mcp, расширения, reference]
---

# Extension API reference

One-line signatures with short descriptions; full parameters and examples are in topic `extensions-guide` and the full `extensions` manual.

## Lua API (main)

- `registerTool{name, description, schema, handler}` — register an extension tool
- `registerCommand{name, description, handler}` — register a /<name> command
- `registerShortcut(key, {description, handler})` — register a shortcut key
- `registerFlag{name, description, handler}` — register a long flag
- `registerProvider{name, ...}` — register a dynamic provider (permissions.providers)
- `registerRenderer{kind, ...} / registerMessageRenderer / registerEntryRenderer / registerToolRenderer` — custom UI renderer
- `on(event, handler)` — subscribe to an event/hook such as response_presented
- `we.permission(name)` — check a manifest permission
- `we.config.get(key) / set(key, value) / schema()` — read/write we configuration by schema
- `we.net.requestAsync({url=..., ...})` — background HTTP → ID (net and session-tasks, no net-ask)
- `we.model.stream(messages, opts) / we.task.read(id)` — stream preview, full reply via task.result
- `we.model.completeAsync(messages, {model=..., ...})` — model request → ID (model and session-tasks)
- `we.net.request(url|opts)` — HTTP(S) request (permissions.net / net-ask)
- `we.http.serve(opts) -> url(), port(), stop()` — HTTP(S)/WebSocket server (permissions.listen)
- `we.ws.connect(url, opts) -> send, receive, close, subprotocol` — WebSocket client
- `we.db.open(name) / we.db.list(); handle: exec, query, transaction, user_version, set_user_version, close` — SQLite in an isolated directory (permissions.db)
- `we.model.complete(messages, opts) / list() / current() / select(ref)` — synchronous completion, response .text (permissions.model)
- `we.providers.register(spec) / remove(name)` — in-memory dynamic providers
- `we.auth.set(provider, type, secret) / status(provider) / delete(provider)` — provider credentials (permissions.auth)
- `we.oauth.device_start / token; authorize_start / authorize_poll / authorize_cancel` — OAuth device flow and browser PKCE
- `we.agent.spawn(role, prompt, opts)` — spawn a subagent by role (permissions.agent)
- `we.session.messages() / we.session.state.get|set|delete|list(key)` — session messages and branch session state
- `we.session.timer.after(ms, fn) / we.session.timer.cancel(id)` — one-shot live session timers with an explicit grant
- `we.storage.get|set|delete|list|namespace` — extension storage ~/.we/ext-state/<name>.json (0600)
- `we.settings.get(key)` — extension setting value from manifest config
- `we.fs.read(path) / write(path, content) / list(path)` — file operations in workspace (permissions.fs)
- `we.task.write(id, data) / we.task.closeInput(id)` — queue stdin and signal EOF (interactive, Linux)
- `we.task.read(id) / we.task.readError(id)` — stdout and stderr bytes (interactive, Linux)
- `we.exec.start(command, argv, opts?)` — background process → ID (exec and explicit session-tasks)
- `we.task.deliver(id, mode)` — reserve stdout in the current shortcut (insert or submit)
- `we.task.status(id) / we.task.cancel(id) / we.task.result(id)` — status, cancellation request and single-use result
- `we.exec.capture(command, argv, opts) / we.exec.run(command, args)` — shell-free command execution (permissions.exec)
- `we.secrets.get(name)` — environment value by allowlist (permissions.secrets)
- `we.time.unix_ms() / monotonic_ms() / sleep_ms(n)` — time and sleep
- `we.log(...) / we.logger.{flood,trace,debug,info,warn,error}(message, fields)` — extension logging (permissions.log)
- `we.events.emit(name, payload)` — emit an internal event
- `we.ui.notify / setStatus / setWidget / clearWidget / setHeader / setFooter / setWorkingMessage / setWorkingIndicator / setHiddenThinkingLabel / select / confirm / input / editor` — TUI UI bridge: notifications, widgets, dialogs
- `we.ui.getEditorText()` — original draft in shortcut handler (editor-read)
- `we.ui.setEditorText(text) / we.ui.insertEditorText(text)` — replace or insert with undo (editor-write)
- `we.session.submitText(text)` — literal prompt from an empty editor (editor-submit)
- `we.ui.custom / removeCustom` — custom UI overlay
- `json.encode(value) / json.decode(text)` — JSON helpers
- `ctx.session_id / ctx.workdir / ctx.timeout_ms / ctx.request_id / ctx.route` — call context (read-only)

## Extracted Lua symbols

<!-- lua-symbols:begin -->
- `ctx` — Lua API function/field (details in `extensions`)
- `json` — Lua API function/field (details in `extensions`)
- `json.decode` — Lua API function/field (details in `extensions`)
- `json.encode` — Lua API function/field (details in `extensions`)
- `log` — Lua API function/field (details in `extensions`)
- `on` — Lua API function/field (details in `extensions`)
- `print` — Lua API function/field (details in `extensions`)
- `registerCommand` — Lua API function/field (details in `extensions`)
- `registerEntryRenderer` — Lua API function/field (details in `extensions`)
- `registerFlag` — Lua API function/field (details in `extensions`)
- `registerMessageRenderer` — Lua API function/field (details in `extensions`)
- `registerProvider` — Lua API function/field (details in `extensions`)
- `registerRenderer` — Lua API function/field (details in `extensions`)
- `registerShortcut` — Lua API function/field (details in `extensions`)
- `registerTool` — Lua API function/field (details in `extensions`)
- `registerToolRenderer` — Lua API function/field (details in `extensions`)
- `require` — Lua API function/field (details in `extensions`)
- `we` — Lua API function/field (details in `extensions`)
- `we.agent` — Lua API function/field (details in `extensions`)
- `we.agent.spawn` — Lua API function/field (details in `extensions`)
- `we.auth` — Lua API function/field (details in `extensions`)
- `we.auth.delete` — Lua API function/field (details in `extensions`)
- `we.auth.set` — Lua API function/field (details in `extensions`)
- `we.auth.status` — Lua API function/field (details in `extensions`)
- `we.config` — Lua API function/field (details in `extensions`)
- `we.config.get` — Lua API function/field (details in `extensions`)
- `we.config.schema` — Lua API function/field (details in `extensions`)
- `we.config.set` — Lua API function/field (details in `extensions`)
- `we.db` — Lua API function/field (details in `extensions`)
- `we.db.list` — Lua API function/field (details in `extensions`)
- `we.db.open` — Lua API function/field (details in `extensions`)
- `we.events` — Lua API function/field (details in `extensions`)
- `we.events.emit` — Lua API function/field (details in `extensions`)
- `we.events.on` — Lua API function/field (details in `extensions`)
- `we.exec` — Lua API function/field (details in `extensions`)
- `we.exec.capture` — Lua API function/field (details in `extensions`)
- `we.exec.run` — Lua API function/field (details in `extensions`)
- `we.exec.start` — Lua API function/field (details in `extensions`)
- `we.fs` — Lua API function/field (details in `extensions`)
- `we.fs.list` — Lua API function/field (details in `extensions`)
- `we.fs.read` — Lua API function/field (details in `extensions`)
- `we.fs.write` — Lua API function/field (details in `extensions`)
- `we.http` — Lua API function/field (details in `extensions`)
- `we.http.serve` — Lua API function/field (details in `extensions`)
- `we.index` — Lua API function/field (details in `extensions`)
- `we.index.db` — Lua API function/field (details in `extensions`)
- `we.index.db.open` — Lua API function/field (details in `extensions`)
- `we.index.db.size` — Lua API function/field (details in `extensions`)
- `we.index.register` — Lua API function/field (details in `extensions`)
- `we.index.workspace` — Lua API function/field (details in `extensions`)
- `we.index.workspace.fingerprint` — Lua API function/field (details in `extensions`)
- `we.index.workspace.read` — Lua API function/field (details in `extensions`)
- `we.index.workspace.scan` — Lua API function/field (details in `extensions`)
- `we.json` — Lua API function/field (details in `extensions`)
- `we.json.decode` — Lua API function/field (details in `extensions`)
- `we.json.encode` — Lua API function/field (details in `extensions`)
- `we.log` — Lua API function/field (details in `extensions`)
- `we.logger` — Lua API function/field (details in `extensions`)
- `we.logger.debug` — Lua API function/field (details in `extensions`)
- `we.logger.error` — Lua API function/field (details in `extensions`)
- `we.logger.flood` — Lua API function/field (details in `extensions`)
- `we.logger.info` — Lua API function/field (details in `extensions`)
- `we.logger.trace` — Lua API function/field (details in `extensions`)
- `we.logger.warn` — Lua API function/field (details in `extensions`)
- `we.model` — Lua API function/field (details in `extensions`)
- `we.model.complete` — Lua API function/field (details in `extensions`)
- `we.model.completeAsync` — Lua API function/field (details in `extensions`)
- `we.model.current` — Lua API function/field (details in `extensions`)
- `we.model.list` — Lua API function/field (details in `extensions`)
- `we.model.select` — Lua API function/field (details in `extensions`)
- `we.model.stream` — Lua API function/field (details in `extensions`)
- `we.net` — Lua API function/field (details in `extensions`)
- `we.net.request` — Lua API function/field (details in `extensions`)
- `we.net.requestAsync` — Lua API function/field (details in `extensions`)
- `we.oauth` — Lua API function/field (details in `extensions`)
- `we.oauth.authorize_cancel` — Lua API function/field (details in `extensions`)
- `we.oauth.authorize_poll` — Lua API function/field (details in `extensions`)
- `we.oauth.authorize_start` — Lua API function/field (details in `extensions`)
- `we.oauth.device_start` — Lua API function/field (details in `extensions`)
- `we.oauth.token` — Lua API function/field (details in `extensions`)
- `we.permission` — Lua API function/field (details in `extensions`)
- `we.providers` — Lua API function/field (details in `extensions`)
- `we.providers.register` — Lua API function/field (details in `extensions`)
- `we.providers.remove` — Lua API function/field (details in `extensions`)
- `we.secrets` — Lua API function/field (details in `extensions`)
- `we.secrets.get` — Lua API function/field (details in `extensions`)
- `we.session` — Lua API function/field (details in `extensions`)
- `we.session.cancelEditorText` — Lua API function/field (details in `extensions`)
- `we.session.editorTextStatus` — Lua API function/field (details in `extensions`)
- `we.session.messages` — Lua API function/field (details in `extensions`)
- `we.session.requestEditorText` — Lua API function/field (details in `extensions`)
- `we.session.state` — Lua API function/field (details in `extensions`)
- `we.session.state.delete` — Lua API function/field (details in `extensions`)
- `we.session.state.get` — Lua API function/field (details in `extensions`)
- `we.session.state.list` — Lua API function/field (details in `extensions`)
- `we.session.state.set` — Lua API function/field (details in `extensions`)
- `we.session.submitText` — Lua API function/field (details in `extensions`)
- `we.session.timer` — Lua API function/field (details in `extensions`)
- `we.session.timer.after` — Lua API function/field (details in `extensions`)
- `we.session.timer.cancel` — Lua API function/field (details in `extensions`)
- `we.settings` — Lua API function/field (details in `extensions`)
- `we.settings.get` — Lua API function/field (details in `extensions`)
- `we.settings.schema` — Lua API function/field (details in `extensions`)
- `we.settings.set` — Lua API function/field (details in `extensions`)
- `we.storage` — Lua API function/field (details in `extensions`)
- `we.storage.delete` — Lua API function/field (details in `extensions`)
- `we.storage.get` — Lua API function/field (details in `extensions`)
- `we.storage.list` — Lua API function/field (details in `extensions`)
- `we.storage.namespace` — Lua API function/field (details in `extensions`)
- `we.storage.set` — Lua API function/field (details in `extensions`)
- `we.task` — Lua API function/field (details in `extensions`)
- `we.task.cancel` — Lua API function/field (details in `extensions`)
- `we.task.closeInput` — Lua API function/field (details in `extensions`)
- `we.task.deliver` — Lua API function/field (details in `extensions`)
- `we.task.read` — Lua API function/field (details in `extensions`)
- `we.task.readError` — Lua API function/field (details in `extensions`)
- `we.task.result` — Lua API function/field (details in `extensions`)
- `we.task.status` — Lua API function/field (details in `extensions`)
- `we.task.write` — Lua API function/field (details in `extensions`)
- `we.time` — Lua API function/field (details in `extensions`)
- `we.time.monotonic_ms` — Lua API function/field (details in `extensions`)
- `we.time.sleep_ms` — Lua API function/field (details in `extensions`)
- `we.time.unix_ms` — Lua API function/field (details in `extensions`)
- `we.ui` — Lua API function/field (details in `extensions`)
- `we.ui.clearWidget` — Lua API function/field (details in `extensions`)
- `we.ui.confirm` — Lua API function/field (details in `extensions`)
- `we.ui.custom` — Lua API function/field (details in `extensions`)
- `we.ui.editor` — Lua API function/field (details in `extensions`)
- `we.ui.getEditorText` — Lua API function/field (details in `extensions`)
- `we.ui.input` — Lua API function/field (details in `extensions`)
- `we.ui.insertEditorText` — Lua API function/field (details in `extensions`)
- `we.ui.notify` — Lua API function/field (details in `extensions`)
- `we.ui.removeCustom` — Lua API function/field (details in `extensions`)
- `we.ui.select` — Lua API function/field (details in `extensions`)
- `we.ui.setEditorText` — Lua API function/field (details in `extensions`)
- `we.ui.setFooter` — Lua API function/field (details in `extensions`)
- `we.ui.setHeader` — Lua API function/field (details in `extensions`)
- `we.ui.setHiddenThinkingLabel` — Lua API function/field (details in `extensions`)
- `we.ui.setStatus` — Lua API function/field (details in `extensions`)
- `we.ui.setWidget` — Lua API function/field (details in `extensions`)
- `we.ui.setWorkingIndicator` — Lua API function/field (details in `extensions`)
- `we.ui.setWorkingMessage` — Lua API function/field (details in `extensions`)
- `we.ws` — Lua API function/field (details in `extensions`)
- `we.ws.connect` — Lua API function/field (details in `extensions`)
<!-- lua-symbols:end -->

## Go/Python bridge (JSON-RPC)

- `config.get / config.set / config.schema`
- `net.request`
- `model.complete`
- `agent.spawn`
- `session.messages`
- `storage.get / storage.set`
- `events.emit`
- `permission`
- `ui.notify / ui.status / ui.widget / ui.header / ui.footer / ui.workingMessage / ui.workingIndicator / ui.hiddenThinkingLabel / ui.select / ui.confirm / ui.input / ui.editor`

## MCP — server contract

- `initialize`
- `tools/list`
- `tools/call`
- `stdio: JSON-RPC 2.0 line-delimited on stdin/stdout`
- `http: POST /rpc (JSON-RPC 2.0), OAuth login/logout`

