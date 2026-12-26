# ADR-0067 — Браузерный OAuth-PKCE flow для Lua

| Поле | Значение |
|---|---|
| Статус | **ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md)** (D-205); **ПРИНЯТО И РЕАЛИЗОВАНО** (D-203, D-204; подтверждено Автором 2026-12-26) |
| Дата | 2026-12-23 |
| Связанные | [ADR-0065](0065-lua-dynamic-providers-auth.md), [ADR-0066](0066-lua-oauth-device-flow.md), [план 0101](../plans/0101.plan-lua-api.md), [ROADMAP](../../../ROADMAP.md) |

## 1. Контекст

ADR-0066 дал Lua `we.oauth.device_start/token` (device-flow и refresh), но
интерактивный вход через браузер (authorization code + PKCE, динамическая
регистрация клиента, metadata discovery) — типовой сценарий OAuth-провайдеров
вроде Antigravity/Cursor Auth — оставался вне объёма. Блокирующий вызов
браузерного flow в Lua недопустим: VM и вызов расширения ограничены таймаутом
(обычно 5 с), а пользователь может входить минуты.

## 2. Требования

1. Flow MUST быть неблокирующим: `authorize_start` возвращает handle и URL,
   `authorize_poll` опрашивает результат, `authorize_cancel` отменяет.
2. `authorize_start(opts)` MUST:
   - требовать `permissions.auth` для `provider`;
   - поддерживать явные `authorization_endpoint`/`token_endpoint` либо
     `metadata_url`/`issuer` (metadata `/.well-known/oauth-authorization-server`);
   - проверять `permissions.net` для metadata, authorization, token,
     registration endpoint'ов;
   - при отсутствии `client_id` выполнять динамическую регистрацию
     (`registration_endpoint`, JSON, `client_name="we"`, redirect URI);
   - поднимать локальный callback только на `127.0.0.1` (порт 0 или
     `callback_port`), проверять `state` constant-time;
   - генерировать PKCE S256 (`code_verifier` 32 случайных байта) и открывать
     authorization URL через штатный browser opener; ошибка opener не
     отменяет flow (`opened=false`, URL возвращается).
3. `authorize_poll(handle)` MUST возвращать `{pending=true}` пока нет
   callback; при `error` — `{error=code}`; при `code` — обменять его на токен
   (`grant_type=authorization_code`, `code_verifier`, `redirect_uri`,
   `client_id`, `client_secret?`) и вернуть whitelisted поля токена
   (`access_token`, `token_type`, `scope`, `refresh_token`, `id_token`,
   `expires_in`).
4. Flow MUST истекать по таймауту (100..900000 мс, по умолчанию 300000) и
   освобождать loopback-порт/горутину при истечении, отмене, завершении или
   `authorize_cancel`.
5. Секреты (`client_secret`, `code`, `code_verifier`, токены) MUST NOT
   попадать в ошибки/логи; размер metadata/registration/token ответов — до
   64 КиБ; offline/proxy/same-host редиректы и redaction ошибок как в
   `net.request`/`oauth`.

## 3. Рассмотренные варианты

| Вариант | Решение | Причина |
|---|---|---|
| Блокирующий `we.oauth.authorize` | отклонено | превышает таймаут вызова Lua и блокирует VM/другие расширения на минуты |
| Опрос внутри ядра/фоновая горутина с вызовом Lua | отклонено | усложняет жизненный цикл VM и порядок событий; расширение само выбирает момент poll (команда/событие) |
| Callback на фиксированном порту | отклонено как умолчание | конфликт портов; по умолчанию эфемерный `127.0.0.1:0`, явный порт — по запросу |
| Открывать браузер только расширением | отклонено | у хоста уже есть штатный opener (`openBrowserURL`) и окружение TUI/CLI |
| Автоматически сохранять токен в `auth.yaml` | отклонено | единый контракт ADR-0065/0066: сохранение — явным `we.auth.set` |
| Поддержать произвольные metadata URL/redirect | отклонено | только `http(s)`, хост из `permissions.net`, same-host редиректы |

## 4. Контракт

### 4.1. `we.oauth.authorize_start(opts)`

| Поле | Тип | Обязательно | Правила |
|---|---|---|---|
| `provider` | string | да | allowlist `permissions.auth` |
| `authorization_endpoint`, `token_endpoint` | string | пара | `http(s)` и хост в `permissions.net` |
| `issuer` / `metadata_url` | string | если нет пары | metadata GET; `issuer + /.well-known/oauth-authorization-server` |
| `registration_endpoint` | string | нет | берётся из metadata; нужен при пустом `client_id` |
| `client_id`, `client_secret` | string | client_id — если нет регистрации | секрет ≤8192 байт без управляющих |
| `scope` | string | нет | в authorization URL |
| `callback_port` | int | нет | 0..65535, по умолчанию 0 (loopback) |
| `timeout_ms` | int | нет | 100..900000, по умолчанию 300000 |

Результат: `{handle, url, redirect_uri, opened, expires_in}`. `handle` —
случайный идентификатор потока в памяти хоста; `url` — authorization URL с
`response_type=code`, `client_id`, `redirect_uri`, `state`,
`code_challenge`, `code_challenge_method=S256`, `scope?`.

### 4.2. `we.oauth.authorize_poll(handle)`

- Нет callback: `{pending=true}`.
- Callback с `error`: `{error=code}` (код ≤128 ASCII, иначе `oauth_error`).
- Callback с `code`: одноразовый обмен на token endpoint; результат —
  whitelisted поля токена или `{error=code}`; после обмена flow удаляется.
- Неизвестный/истёкший/использованный handle — ошибка Lua
  `oauth.authorize_poll: unknown or expired flow`; ошибка токен-обмена
  возвращается ошибкой Lua.

### 4.3. `we.oauth.authorize_cancel(handle)`

- Закрывает callback-сервер, удаляет flow; неизвестный handle — ошибка Lua.

## 5. Безопасность и ресурсы

- **CSRF/state:** случайный 128-битный state, сравнение constant-time;
  несовпадение state не завершает flow и не раскрывает код.
- **PKCE:** S256, verifier 32 случайных байта; `code_verifier` хранится только
  в памяти хоста и отправляется на token endpoint.
- **Callback:** только `127.0.0.1`; один маршрут `/callback`; таймауты
  чтения/записи 10 с; `MaxHeaderBytes` 32 КиБ; `code` ≤4096 байт без CR/LF.
- **Сеть:** metadata/registration/token http(s), хост из `permissions.net`;
  offline блокирует non-loopback; proxy из конфигурации; same-host
  редиректы; ответы ≤64 КиБ; ошибки маскируются redaction; тела не
  логируются.
- **Секреты:** `client_secret`, `code`, `code_verifier`, токены не пишутся
  в журналы/ошибки; токен возвращается только инициатору с
  `permissions.auth` и сохраняется явным `we.auth.set`.
- **Ресурсы:** один listener и одна горутина на активный flow; удаление по
  истечении/отмене/завершении/poll; handle случаен (128 бит).

## 6. Влияние и совместимость

- Новых прав и зависимостей нет: используются `permissions.auth` и
  `permissions.net`; старые `we.oauth.device_start/token` не меняются.
- `LuaCapabilities` получает `OAuthAuthorizeStart/Poll/Cancel`; process-
  рантаймы не затрагиваются.
- Хост получает `openURL` (по умолчанию `openBrowserURL`), тесты могут
  подменить opener.

## 7. Реализация

- `pkg/ext/lua_oauth.go`, `lua.go`: `we.oauth.authorize_start/poll/cancel`,
  разбор опций, whitelisting результатов, экспорт `PermissionAllowsName/
  Host` для проверок хоста.
- `internal/cmd/ext_oauth_flow.go`: `oauthAuthFlow`, metadata/registration
  JSON-запросы, PKCE/state, loopback callback-сервер, opener, таймер,
  `oauthDrop`, poll с token-обменом через `oauthPostForm`.
- Документация: `SPEC-D` `REQ-EXT-070`, `SPEC-Q` `AC-EXT-22`,
  `doc/manual/extensions.{ru,en}.md`, `TRACE-MAP`/`TRACE`, `ROADMAP`,
  план 0101, `DECISIONS`.

## 8. Проверки

| Сценарий | Тест |
|---|---|
| Metadata discovery → динамическая регистрация → PKCE S256 → callback → токен; pending; cancel; callback error; удаление flow; запрет без `permissions.net` | `TestHostOAuthBrowserPKCE` (`internal/cmd`, `-race`) |
| Регресс device-flow/token/refresh ADR-0066 | `TestLuaOAuthDeviceAndToken`, `TestHostOAuthDeviceAndRefresh` |

## 9. Вне этой правки и риски

- Автоматическое обнаружение моделей у вендоров (Antigravity/Cursor Auth)
  остаётся следующим шагом: расширение выполняет discovery через
  `we.net.request`/`we.oauth` и регистрирует провайдера через
  `we.providers.register` (ADR-0065).
- Риск: `openBrowserURL` запускает системный opener; URL не содержит
  секретов, только state/challenge/redirect_uri. В headless-среде
  пользователь копирует `url` вручную (`opened=false`).
