# ADR-0064 — WebSocket Lua: subprotocols и сжатие

| Поле | Значение |
|---|---|
| Статус | **ПРИНЯТО** (реализовано; `D-197`, `D-198`) |
| Дата | 2026-12-23 |
| Связанные | [ADR-0063](0063-lua-websocket.md), [PLAN-0101](../plans/0101.plan-lua-api.md), [ROADMAP](../../../ROADMAP.md) |

## 1. Контекст

ADR-0063 добавил в `we` WebSocket-клиент `we.ws.connect` и серверные
`ws`-маршруты `we.http.serve` на транспорте `github.com/coder/websocket`
v1.8.15 (тот же пакет, что в наработках `cnet/conn/link/scheme/ws`).
Вне объёма ADR-0063 остались две возможности, без которых практические
интеграции неполны:

- **Согласование subprotocol** (`Sec-WebSocket-Protocol`): браузерные
  клиенты и многие серверы (чат, JSON-RPC, MQTT-подобные протоколы)
  выбирают протокол приложения при handshake; без явного списка сервер
  отвечает пустым выбором, и строгий клиент отклоняет соединение.
- **Сжатие `permessage-deflate`**: долгоживущие соединения с текстовыми
  сообщениями выигрывают по трафику, но сжатие стоит CPU/памяти и требует
  защиты от decompression bomb.

## 2. Требования

1. Сервер MUST принимать явный список допустимых subprotocol и возвращать
   выбранный через `conn:subprotocol()` (клиент и сервер).
2. Сервер и клиент MUST поддерживать режимы сжатия `off`, `context`,
   `no-context`; по умолчанию — `off`.
3. Неверные значения MUST отклоняться до `listen`/dial, без частично
   поднятого сервера или соединения.
4. Лимит сообщения 1 МиБ MUST действовать и для сжатых сообщений (по
   распакованному размеру).
5. Поведение по умолчанию и существующий контракт ADR-0063 MUST NOT
   меняться.

## 3. Рассмотренные варианты

| Вариант | Решение | Причина |
|---|---|---|
| Всегда включать сжатие | отклонено | CPU/память на каждом сообщении; у `coder/websocket` рекомендация — только после бенчмарка; `cnet ws` также не включает сжатие по умолчанию |
| Только `context` или только `no-context` | оба режима | `context` эффективнее для повторяющегося текста (чат), `no-context` использует меньше памяти на сообщение; выбор за пользователем |
| Расписание subprotocol по маршрутам | отклонено в этой правке | глобальный `ws_subprotocols` на сервер проще и покрывает типовой случай; per-route можно добавить без ломки контракта |
| Автовыбор subprotocol без списка | отклонено | сервер не должен молча соглашаться на произвольный протокол клиента |
| Добавить порог сжатия в API | отложено | библиотечные значения (128 Б для `context`, 512 Б для `no-context`) разумны; отдельный параметр не нужен для пилота |
| Своя реализация RFC 6455 | отклонено | дублирование проверенного кода; `coder/websocket` — pure Go, ISC, уже используется в `cnet ws` |
| `gorilla/websocket`/`nhooyr` | отклонено | `coder/websocket` уже выбран в cnet ws, поддержка контекста и `SetReadLimit` |

## 4. Решение и контракт

### 4.1. Сервер `we.http.serve`

| Опция | Тип | По умолчанию | Правила |
|---|---|---|---|
| `ws_subprotocols` | массив строк | пусто | до 16 токенов; непустые, ≤64 байт, ASCII 0x21..0x7e, без пробелов, запятых и управляющих символов |
| `ws_compression` | строка | `"off"` | `off`, `context`, `no-context`; иное — ошибка Lua |

- Значения передаются в `websocket.AcceptOptions{Subprotocols, CompressionMode}`.
- Выбранный протокол доступен в Lua как `conn:subprotocol()` (и
  `conn:subprotocol()` на клиенте).
- Валидация выполняется до `net.Listen`, поэтому при ошибке порт не
  занимается.
- `Sec-WebSocket-Extensions` и согласование deflate выполняет библиотека;
  параметры расширения из Lua не задаются.

### 4.2. Клиент `we.ws.connect`

| Опция | Тип | По умолчанию | Правила |
|---|---|---|---|
| `compression` | строка | `"off"` | `off`, `context`, `no-context`; иное — ошибка до dial |

- Передаётся в `websocket.DialOptions.CompressionMode`.
- `subprotocols` (ADR-0063) остаётся массивом строк ≤16; выбор сервера
  возвращает `conn:subprotocol()` (пустая строка, если сервер не выбрал).

### 4.3. Лимиты и ошибки

- `SetReadLimit(1 МиБ)` применяется к сообщению после распаковки (в
  `coder/websocket` `limitReader` оборачивает `flateReader`); превышение
  закрывает соединение кодом 1009 и возвращает ошибку в `receive`.
- Клиентский `max_bytes` (1..1 МиБ) ограничивает и запись, и чтение.
- Ошибка HTTP/WS handshake у клиента маскируется redaction, как в
  `net.request`/`ws.connect` ADR-0063.
- Сжатие не влияет на проверку `token` (Bearer), TLS 1.2+ и
  `permissions.listen`/`permissions.net`/`net-ask`.

## 5. Безопасность и ресурсы

- **Decompression bomb:** лимит на распакованный размер останавливает
  чтение на 1 МиБ + 1 байт; соединение закрывается, память не растёт
  пропорционально сжатому потоку. Сжатие по умолчанию выключено.
- **CPU/память:** включение `context`/`no-context` — осознанное решение
  автора расширения/пользователя; `context` держит 32 КБ окно на соединение,
  `no-context` — пул flate.Writer/Reader. Документировано в руководстве.
- **Subprotocol:** только явный список; wildcard и произвольные токены
  отклоняются, сервер не соглашается на неизвестный протокол.
- **Origin:** проверка `Origin` библиотекой остаётся включённой (браузерные
  cross-origin запросы отклоняются по умолчанию); non-browser клиенты без
  `Origin` допускаются, как в ADR-0063.
- **Секреты:** handshake-заголовки и сообщения не логируются; `token`
  constant-time, как в ADR-0063.

## 6. Совместимость и влияние

- Расширения без новых опций работают как раньше: сжатие выключено,
  `ws_subprotocols` пуст, `conn:subprotocol()` возвращает `""`.
- Rust/Go/Python-рантаймы и process-расширения не затрагиваются: это
  Lua-capability сервера/клиента.
- Новых зависимостей нет (`coder/websocket` уже в `go.mod` по ADR-0063).

## 7. Реализация

- `pkg/ext/lua_http.go`: поля `wsSubprotocols`, `wsCompression` у
  `luaHTTPServer`; разбор `ws_subprotocols`/`ws_compression` в `httpServe`;
  `validWSProtocol`; передача в `websocket.Accept` в `serveWebSocket`.
- `internal/cmd/ext_host.go`: разбор `compression` в `wsDial` и передача в
  `websocket.DialOptions`.
- `pkg/ext/lua_ws.go`: `conn:subprotocol()` уже возвращает negotiated
  значение для клиента и сервера; изменений контракта методов нет.
- Документация: `SPEC-D` `REQ-EXT-067`, `SPEC-Q` `AC-EXT-19`,
  `doc/manual/extensions.{ru,en}.md`, `TRACE-MAP`/`TRACE`, `ROADMAP`,
  PLAN-0101, `DECISIONS`.

## 8. Проверки

| Сценарий | Тест |
|---|---|
| Сервер `chat`/`json`, `context`, выбран `chat`, сжатое эхо 110 КБ | `TestLuaWebSocketServer` (`pkg/ext`) |
| Отклонение неверных `ws_compression`/`ws_subprotocols` до listen | `TestLuaHTTPServeWSSubprotocolOptions` (`pkg/ext`) |
| Клиент `compression=context`, выбранный `chat`, сжатое эхо 5 КБ | `TestHostWSDialAndNetAsk` (`internal/cmd`) |
| TLS + `no-context`, отклонение неверного `compression` | `TestHostWSDialTLSAndLimits` (`internal/cmd`) |
| Регресс ADR-0063 (токен, сообщения, закрытие, лимиты) | `TestLuaWebSocketServer`, `TestHostWSDialAndNetAsk` |

## 9. Риски и остаток

- Per-route `subprotocols`, порог сжатия и потоковая передача больших
  сообщений (фрагментация) не входят; при необходимости — отдельным ADR.
- Постоянное хранение динамического allowlist сети остаётся вне объёма.
- Сжатие не заменяет TLS и не рекомендуется для уже сжатых бинарных данных
  (двойное сжатие); это ответственность автора расширения.
