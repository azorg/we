---
id: api
title: API расширений: обзор и примеры
summary: Однострочные сигнатуры API, события, хуки, Lua и мост Go/Python
tags: [api, lua, go, python, события, хуки, capability]
---

# API расширений: обзор и примеры

Полный индекс API — тема `reference-api`; полные параметры,
схемы и рецепты — полное руководство `extensions`.

## Capability API

Вызовы возможностей проверяются по `permissions` манифеста до выполнения;
при отсутствии права или обработчика — структурированная ошибка. Основные
группы:

- конфигурация: `we.config.get/set/schema`;
- сеть и серверы: `we.net.request`, `we.http.serve`, `we.ws.connect`;
- модели и провайдеры: `we.model.*`, `we.providers.*`, `we.oauth.*`;
- данные: `we.db.*` (SQLite), `we.storage.*`, `we.session.state.*`;
- процесс и файлы: `we.exec.capture/run`, `we.fs.*`, `we.secrets.get`;
- UI и события: `we.ui.*`, `we.events.emit`, `on(event, handler)`;
- агент и сессия: `we.agent.spawn`, `we.session.messages`.

## События и хуки

- `on(event, handler)` в Lua; в Go/Python — подписка через JSON-RPC.
- События: `message_end`, `turn_end`, `tool_call`, `tool_call_before`,
  `tool_start`, `tool_end`, `error`, `agent_settled`, `step_checkpoint`,
  `subagent_start`, `subagent_end`, `session_before_compact`, `retry`,
  `text_delta`, `thinking_delta`.
- Хук `tool_call_before` может отклонить вызов инструмента;
  `request_append` дополняет запрос (`input`, `context`,
  `session_before_compact`).

## Короткие примеры

**Lua: инструмент и событие**

```lua
registerTool{
  name = "wordcount",
  description = "Count words in text",
  schema = {type = "object", properties = {text = {type = "string"}}, required = {"text"}},
  handler = function(args)
    local n = 0
    for _ in string.gmatch(args.text or "", "%S+") do n = n + 1 end
    return {count = n}
  end,
}
on("agent_settled", function() we.ui.notify("done") end)
```

**Lua: сеть с правом**

```yaml
permissions:
  net: [example.com]
```

```lua
local r = we.net.request("https://example.com/", {method = "GET"})
we.log("status", r.status)
```

**Go/Python (JSON-RPC мост):**

```json
{"jsonrpc":"2.0","id":1,"method":"config.get","params":{"key":"ui.lang"}}
```

Ответ и события передаются построчными JSON-сообщениями; ошибки не содержат
секретов.

## UI-мост TUI

`we.ui.notify`, `setStatus`, `setWidget`, `clearWidget`, `setHeader`,
`setFooter`, `setWorkingMessage`, `setWorkingIndicator`,
`setHiddenThinkingLabel`, `select`, `confirm`, `input`, `editor`,
`custom`/`removeCustom`. Диалоги требуют TUI в raw-режиме; ошибка или
отсутствие UI не роняют расширение.

## MCP-сервер (внешний процесс)

- Транспорт stdio: построчный JSON-RPC 2.0, stdout — только протокол,
  диагностика — в stderr.
- Методы: `initialize`, `tools/list`, `tools/call`; HTTP — `POST /rpc`,
  OAuth login/logout.
- Манифест `runtime: mcp` указывает `entry` (например `servers.yaml`).

Подробные сигнатуры и схемы — `reference-api` и `extensions`.
