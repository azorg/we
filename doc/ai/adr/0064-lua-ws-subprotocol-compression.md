# ADR-0064 — WebSocket Lua: subprotocols и сжатие

2026-12-23 · **ПРОЕКТ РЕАЛИЗОВАН**, требуется решение Автора · D-197 ·
[План 0101](../plans/0101.plan-lua-api.md) · [ROADMAP](../../../ROADMAP.md)

## Задача

ADR-0063 оставил вне объёма серверные subprotocols и сжатие WebSocket.
Браузерные/внешние клиенты и стандартные серверы часто требуют согласования
`Sec-WebSocket-Protocol` и поддерживают `permessage-deflate`; без этого
WebSocket Lua оставался неполным для практических интеграций.

## Предложение

- Сервер `we.http.serve`:
  - `ws_subprotocols = {"chat", "json"}` — до 16 токенов (непустые,
    ≤64 байт, ASCII 0x21..0x7e, без пробелов/запятых/управляющих);
    передаются в `websocket.AcceptOptions.Subprotocols`, выбранный протокол
    возвращает `conn:subprotocol()`.
  - `ws_compression = "off" | "context" | "no-context"` (по умолчанию `off`) —
    `CompressionDisabled`, `CompressionContextTakeover`,
    `CompressionNoContextTakeover` из `coder/websocket`.
  - Неверные значения отклоняются до `listen`; лимит сообщения 1 МиБ
    действует и для сжатых сообщений.
- Клиент `we.ws.connect`:
  - `opts.compression = "off" | "context" | "no-context"` (по умолчанию
    `off`) — `DialOptions.CompressionMode`; `subprotocols` уже передавались.
  - Неверное значение — ошибка до dial.
- Сжатие включено только по явному запросу (CPU/память, decompression
  bombs ограничены лимитом чтения); `subprotocols` остаются явным списком.

## Вне этой правки

Постоянное хранение динамического allowlist сети и потоковая загрузка тел
остаются вне объёма.

## Проверки

`TestLuaWebSocketServer` (сервер `chat`/`json`, `ws_compression=context`,
сжатое эхо 110 КБ), `TestLuaHTTPServeWSSubprotocolOptions` (отклонение
неверных опций), `TestHostWSDialAndNetAsk` (клиент `compression=context`,
выбранный `chat`, большое эхо), `TestHostWSDialTLSAndLimits` (неверный
`compression`). Спецификация — `REQ-EXT-067`, `AC-EXT-19`.
