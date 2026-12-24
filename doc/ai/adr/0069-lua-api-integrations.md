# ADR-0069 — Lua API расширений: сеть, HTTP/WebSocket, SQLite и OAuth-провайдеры

| Поле | Значение |
|---|---|
| Статус | **ДЕЙСТВУЕТ** (консолидация; `D-205`) |
| Дата | 2026-12-23 |
| Заменяет | ADR-0059, ADR-0061, ADR-0062, ADR-0063, ADR-0064, ADR-0065, ADR-0066, ADR-0067 |
| Связанные | [ADR-0068](0068-lua-api-core.md), [план 0101](../plans/0101.plan-lua-api.md), [ROADMAP](../../../ROADMAP.md) |

Объединяет контракты интеграций Lua: SQLite, HTTP(S)-клиент/сервер,
WebSocket, динамические провайдеры и OAuth. Детали — в заменённых ADR.

## 1. SQLite (`permissions.db: true`)

- `we.db.open(name)`/`we.db.list()`; handle (colon-методы): `exec`, `query`,
  `transaction(fn)`, `user_version`, `set_user_version`, `close`.
- Изолированный каталог `~/.we/ext-db/NAME/` (0700/0600, без симлинков);
  квота `limits.db-max-mb` 1..256 (по умолчанию 32); драйвер
  `zombiezen.com/go/sqlite` v1.4.2 (pure Go, `CGO_ENABLED=0`).
- Запрещены `ATTACH`/`DETACH`/`VACUUM`/`PRAGMA`/`load_extension` и
  несколько операторов в одном вызове; `exec` → `{changes,last_insert_id}`,
  `query` → строки-мапы (лимит строк 1..5000, по умолчанию 500); ошибки не
  содержат значений параметров; FTS5/миграции через `user_version`.

## 2. HTTP(S)-клиент (`permissions.net`/`net-ask`)

- `we.net.request(url, opts?)` или `net.request({method,url,body,headers,...})`:
  `timeout_ms` (целое >0, меньший из запрошенного и таймаута вызова),
  `max_bytes` (1..1294576, по умолчанию 1294576; превышение →
  `truncated=true`), `encoding` (`text` по умолчанию с redaction;
  `base64` — сырые байты без redaction), `body_base64` (взаимоисключимо с
  `body`), `follow_redirects` (по умолчанию true; false → 3xx без перехода).
- Ответ `{status, headers, body, truncated}`; заголовки маскируются;
  неверные опции отклоняются до запроса; same-host редиректы (≤10),
  offline блокирует non-loopback, proxy из конфигурации; сетевые ошибки
  маскируются redaction.

## 3. HTTP(S)-сервер (`permissions.listen`)

- `we.http.serve({host?, port?, token?, tls?, routes, ws?, ws_subprotocols?,
  ws_compression?})`; по умолчанию `127.0.0.1:0`; `permissions.listen: true`
  — только loopback, любой порт; список `host:port` — точные адреса
  (`port 0` — только эфемерный), non-loopback только явным списком; wildcard
  запрещён; `we ext lint` проверяет.
- `routes`: `["METHOD /path"] = function(req)` (GET/POST/PUT/PATCH/DELETE/
  HEAD/OPTIONS/`ANY`), до 64, точный путь; 404/405+`Allow`.
  Запрос `{method,path,query,headers,body,request_id,route}` (заголовки в
  нижнем регистре), ответ `{status?,headers?,body?}` (100..599, ≤32
  заголовков без CR/LF); ошибка обработчика → 500 `internal error`.
- Bearer `token` (constant-time, 401 до Lua), TLS 1.2+ из PEM (`tls={cert,key}`),
  лимиты: тело запроса/ответа 1 МиБ (413), заголовки 64 КиБ, таймауты
  5/10/10/30 с; `url()`, `port()`, `stop()`; остановка при `stop()`/
  `Shutdown`/`Close`/`Reload`.
- `request_id` (`req-<hex>`, `X-Request-ID`), `req.route`/`ctx.route`,
  `ctx.request_id`; ошибки без деталей/секретов.

## 4. WebSocket

- Клиент `we.ws.connect(url, opts?)` (`ws`/`wss`; `permissions.net`/
  `net-ask`): `headers`, `subprotocols` (≤16), `compression` (`off` по
  умолчанию/`context`/`no-context`), `timeout_ms`, `max_bytes` (1..1 МиБ),
  `tls={insecure?,server_name?,ca?,cert?,key?}` (только `wss`), proxy/offline;
  подключение (colon-методы): `send(data,{binary?})`, `receive({timeout_ms?})`
  → `{type="text"|"binary",data}`, `close(code?,reason?)` (коды
  1000..1003/1007..1014/3000..4999, reason ≤123 Б, best-effort),
  `subprotocol()`; закрытие при `Shutdown`/`Close`/`Reload`.
- Сервер: `we.http.serve` опция `ws = {["/path"]=fn}` (≤64, без конфликта с
  HTTP-путём, Bearer/TLS/listen действуют); события
  `fn(event, conn, payload)`: `open` (поля запроса), `message` (`{type,data}`),
  `close` (`{code,reason}`); `conn`: `send`/`close`/`subprotocol`, `receive`
  недоступна; лимит сообщения 1 МиБ (после распаковки), ошибка обработчика —
  1011; `ws_subprotocols` (≤16 токенов ASCII 0x21..0x7e), `ws_compression`
  (`off`/`context`/`no-context`, по умолчанию off).
- Транспорт `github.com/coder/websocket` v1.8.15 (ISC, pure Go; адаптация
  идей `cnet/conn/link/scheme/ws`), origin-проверка библиотеки сохранена.

## 5. Динамические провайдеры и учётные данные

- `we.providers.register(spec)`/`remove(name)` (`permissions.providers:
  true`): провайдер в памяти процесса по правилам `provides.providers`
  (строгая проверка; конфликт с настроенным/чужим владельцем запрещён;
  повторная регистрация тем же расширением заменяет); `we.model.list()` и
  `we.model.complete` применяют динамических провайдеров к копии конфигурации.
- `we.auth.set(provider,type,secret)`/`status(provider)`/`delete(provider)`:
  `permissions.auth` — allowlist имён; `type` `oauth`|`api_key`; secret
  непустой ≤8192 Б без управляющих; запись в `auth.yaml` (0600) через
  штатное хранилище; `status` возвращает только `{provider,stored,type}`
  без секрета; ошибки не раскрывают секреты.

## 6. OAuth

- Device/token: `we.oauth.device_start(opts)` и `we.oauth.token(opts)` —
  `permissions.auth` (provider) + `permissions.net` (endpoint); form POST;
  device_start → whitelisted `device_code,user_code,verification_uri,
  verification_uri_complete,expires_in,interval`; token поддерживает grant
  `refresh_token`, `urn:ietf:params:oauth:grant-type:device_code`,
  `authorization_code`, `client_credentials` и возвращает whitelisted
  `access_token,token_type,scope,refresh_token,id_token,expires_in`;
  OAuth-ошибка → `{error=code}`, ответ ≤64 КиБ, секреты не в ошибках/логах.
- Браузерный PKCE (неблокирующий): `we.oauth.authorize_start(opts)` —
  metadata discovery (`metadata_url`/`issuer`), динамическая регистрация
  клиента при пустом `client_id`, loopback callback `127.0.0.1:0|
  callback_port`, `state` constant-time, PKCE S256, opener (`opened=false`
  при ошибке), таймаут 100..900000 мс (по умолчанию 300000), результат
  `{handle,url,redirect_uri,opened,expires_in}`; `authorize_poll(handle)` →
  `{pending=true}`/`{error=code}`/токен (одноразовый обмен
  `authorization_code` с `code_verifier`); `authorize_cancel(handle)`.

## 7. Реализация и проверки

- `pkg/ext` (`lua_http.go`, `lua_ws.go`, `lua_oauth.go`, `db.go`, `db_lua.go`),
  `internal/cmd` (`ext_host.go`, `ext_oauth_flow.go`, `ext_db.go`, `ext_logger.go`).
- Тесты: `TestLuaCapture`, `TestLuaHTTPServe*`, `TestLuaWebSocket*`,
  `TestHostWSDial*`, `TestNetRequestClientOptions`, `TestLuaProvidersAndAuth`,
  `TestDynamicProviderAndAuthHost`, `TestLuaOAuthDeviceAndToken`,
  `TestHostOAuthDeviceAndRefresh`, `TestHostOAuthBrowserPKCE`,
  `TestLuaAPIConformance`, `make lua-check`; спецификация —
  `REQ-EXT-062..070`, `AC-EXT-14..22`.
