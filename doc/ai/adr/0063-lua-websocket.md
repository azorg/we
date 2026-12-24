# ADR-0063 — WebSocket Lua, request_id и очередь журналов

2026-12-23 · **ПРИНЯТО** (реализовано; D-195, D-196) ·
[План 0101](../plans/0101.plan-lua-api.md) · [ROADMAP](../../../ROADMAP.md)

## Задача

После HTTP(S)-сервера и клиента оставались WebSocket и серверная
наблюдаемость: расширения не могли держать WebSocket-соединения, а
входящие запросы не имели коррелирующего `request_id`, шаблона маршрута и
ограниченной очереди журналов (отложено из ADR-0053).

## Предложение

- Зависимость `github.com/coder/websocket` v1.8.15 (ISC, pure Go) — тот же
  транспорт, что в наработках `cnet/conn/link/scheme/ws`; адаптированы
  `Dial`/`Accept`, лимиты чтения, TLS и обработка закрытия, без копирования
  `net.Conn`/link-обвязки.
- Клиент Lua `we.ws.connect(url, opts?)`:
  - схемы `ws`/`wss`, проверка `permissions.net` (или `net-ask` с тем же
    подтверждением/динамическим allowlist, что у `net.request`);
  - опции `headers`, `subprotocols` (до 16), `timeout_ms` (меньший из
    запрошенного и таймаута вызова), `max_bytes` (1..1 МиБ, по умолчанию
    1 МиБ), `tls={insecure?, server_name?, ca?, cert?, key?}` (только `wss`);
  - прокси/offline из конфигурации, безопасный запрет non-loopback offline;
  - объект соединения (colon-методы): `send(data, {binary?})`,
    `receive({timeout_ms?})` → `{type="text"|"binary", data}`, `close(code?,
    reason?)` (коды 1000..1003/1007..1014/3000..4999, reason ≤123 байт,
    best-effort), `subprotocol()`. Размер сообщения — до `max_bytes`.
  - `Shutdown`/`Close`/`Reload` закрывают клиентские соединения.
- Сервер: в `we.http.serve` добавлена таблица `ws = {["/path"] = fn}` (до 64,
  конфликт с HTTP-путём запрещён; `permissions.listen`, `token` и `tls`
  действуют как для HTTP):
  - `fn(event, conn, payload)`: `open` — поля запроса (`method`, `path`,
    `query`, `headers`, `request_id`, `route`); `message` — `{type, data}`;
    `close` — `{code, reason}`;
  - `conn` — `send`, `close`, `subprotocol`; `receive` на сервере недоступна;
  - лимит сообщения 1 МиБ; ошибка обработчика закрывает соединение кодом
    1011; `stop()`/`Shutdown`/`Close` закрывают активные соединения.
- `request_id` и `route`: каждый HTTP/WS запрос получает `req-<hex>` (ответ
  несёт `X-Request-ID`); `req.request_id`/`req.route` и `ctx.request_id`/
  `ctx.route` доступны в обработчике; `we.logger.*` получает доверенные
  `request_id`/`route` (internal-поля `_we_*` перезаписываются рантаймом и не
  доступны для подделки), хост пишет их верхнеуровневыми полями.
- Очередь журналов: на расширение канал 256 записей без Lua-объектов;
  переполнение/rate-limit увеличивают счётчик `dropped`; один worker пишет
  файл; при выгрузке очередь докачивается до 2 с.

## Вне этой правки

WebSocket-сжатие, серверные `subprotocols`, постоянное хранение
динамического allowlist и потоковая загрузка тел остаются вне объёма.

## Проверки

`TestLuaWebSocketServer`, `TestLuaWebSocketClient`, `TestLuaHTTPServe`,
`TestLuaHTTPServeShutdownAndTLS` (`pkg/ext`); `TestHostWSDialAndNetAsk`,
`TestHostWSDialTLSAndLimits`, `TestExtensionLogSinkQueueDeliversRequestFields`,
`TestLuaAPIConformance` (`internal/cmd`). Спецификация — `REQ-EXT-066`,
`AC-EXT-18`.

**Утверждено Автором 2026-12-23 (`D-196`):** ADR-0063 принят целиком;
серверные subprotocols и сжатие WebSocket вынесены в ADR-0064.
