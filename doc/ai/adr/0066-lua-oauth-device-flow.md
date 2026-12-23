# ADR-0066 — OAuth device-flow, token и refresh для Lua

| Поле | Значение |
|---|---|
| Статус | **ПРИНЯТО** (реализовано; `D-201`, `D-202`) |
| Дата | 2026-12-23 |
| Связанные | [ADR-0065](0065-lua-dynamic-providers-auth.md), [план 0101](../plans/0101.plan-lua-api.md), [ROADMAP](../../../ROADMAP.md) |

## 1. Контекст

ADR-0065 дал Lua динамическую регистрацию провайдеров (`we.providers`) и
запись OAuth-токена в `auth.yaml` (`we.auth.set`), но расширение должно было
само выполнять OAuth-обмен через `we.net.request`: собирать
`application/x-www-form-urlencoded`, разбирать ответы token endpoint,
различать `authorization_pending`/`slow_down` и не логировать секреты.
Device-flow (RFC 8628) и refresh — базовые сценарии OAuth-провайдеров
(класс Antigravity/Cursor Auth из исследования `0024`), которым нужен
безопасный типовой помощник.

## 2. Требования

1. `we.oauth.device_start(opts)` MUST выполнять POST к
   `device_authorization_endpoint` (form `client_id`, опционально `scope`) и
   возвращать только `device_code`, `user_code`, `verification_uri`,
   `verification_uri_complete`, `expires_in`, `interval` (или `error`).
2. `we.oauth.token(opts)` MUST поддерживать `grant_type`:
   `refresh_token`, `urn:ietf:params:oauth:grant-type:device_code`,
   `authorization_code`, `client_credentials`; возвращать только
   `access_token`, `token_type`, `scope`, `refresh_token`, `id_token`,
   `expires_in` (или `error`).
3. Оба метода MUST требовать `permissions.auth` для имени провайдера и
   `permissions.net` для хоста endpoint; без прав — ошибка Lua.
4. Endpoint — только `http`/`https`; offline-режим блокирует non-loopback;
   proxy из конфигурации, same-host редиректы, лимит ответа 64 КиБ.
5. Ответы с `error` (400/401/…) MUST возвращаться таблицей `{error=code}`
   без утечки тела/секрета, чтобы устройство/refresh-цикл мог обработать
   `authorization_pending`, `slow_down`, `invalid_grant`.
6. Секреты (`client_secret`, токены) MUST NOT попадать в ошибки/логи;
   ошибки сети маскируются redaction, как в `net.request`.

## 3. Рассмотренные варианты

| Вариант | Решение | Причина |
|---|---|---|
| Оставить OAuth-обмен полностью на `we.net.request` | отклонено | дублирование form/JSON/ошибок в каждом расширении; ошибки легко логируют secret |
| Встроить браузерный PKCE-flow в этот ADR | отложено | требует открытия браузера и callback-сервера; device-flow не блокирует VM и покрывает CLI/headless; PKCE — отдельный шаг |
| Автоматически сохранять токен в `auth.yaml` | отклонено | расширению нужно использовать/обновить refresh_token; запись — явным `we.auth.set` по allowlist |
| Возвращать весь JSON token endpoint | отклонено | лишние поля могут содержать чувствительные данные; возвращается whitelist |
| Поддержать любые `grant_type` строкой | отклонено | неизвестные grant не должны уходить произвольно; список фиксирован |
| Автоматический polling с паузой | отклонено | блокировало бы VM; расширение само выбирает момент вызова `token` (команда/событие) |

## 4. Контракт

### 4.1. `we.oauth.device_start(opts)`

| Поле | Тип | Обязательно | Правила |
|---|---|---|---|
| `provider` | string | да | имя из `permissions.auth` (≤64, без `/` и пробелов) |
| `endpoint` или `device_authorization_endpoint` | string | да | `http(s)://`, хост в `permissions.net` |
| `client_id` | string | да | непустой |
| `scope` | string | нет | передаётся в form |

Ответ: таблица с whitelisted полями; при OAuth-ошибке — `{error=...}`;
отсутствие обязательных полей без `error` — ошибка Lua `invalid response`.

### 4.2. `we.oauth.token(opts)`

| Поле | Тип | Обязательно | Правила |
|---|---|---|---|
| `provider` | string | да | allowlist `permissions.auth` |
| `endpoint` или `token_endpoint` | string | да | `http(s)://`, хост в `permissions.net` |
| `client_id` | string | да | непустой |
| `grant_type` | string | да | `refresh_token`, `urn:ietf:params:oauth:grant-type:device_code`, `authorization_code`, `client_credentials` |
| `client_secret` | string | нет | ≤8192 байт, без управляющих; не логируется |
| `refresh_token` / `device_code` / `code` | string | по grant | обязательны для соответствующего grant |
| `redirect_uri` / `code_verifier` | string | нет | для `authorization_code` |

Ответ: whitelisted `access_token`, `token_type`, `scope`, `refresh_token`,
`id_token`, `expires_in`; при OAuth-ошибке — `{error=code}`. Без
`access_token` и без `error` — ошибка `invalid response`.

### 4.3. Права, сеть и ошибки

- Проверка `auth` и `net` — в Lua до вызова хоста; хост дополнительно
  проверяет URL/offline/прокси/лимиты.
- Хост POST-ит форму с `Content-Type: application/x-www-form-urlencoded`,
  `Accept: application/json`; ответ читается не более 64 КиБ.
- При HTTP ≥400 и JSON `error` (≤128 байт, без CR/LF/NUL) возвращается
  `{error=code}`; иначе ошибка `oauth: HTTP <status> from <redacted host>`.
- Тело ответа и form-значения не попадают в сообщения об ошибках; сетевые
  ошибки маскируются redaction.

## 5. Безопасность и ресурсы

- **Секреты:** `client_secret`, `refresh_token`, `access_token` передаются
  только между Lua и хостом; в логи/ошибки не пишутся. Возврат токена в Lua
  — явное право `permissions.auth` для конкретного провайдера; далее
  расширение сохраняет его через `we.auth.set` (ADR-0065).
- **Сеть:** endpoint только http/https, хост — из `permissions.net`;
  offline блокирует non-loopback; прокси и same-host редиректы — как у
  `net.request`; ответ ограничен 64 КиБ.
- **DoS:** один POST на вызов, таймаут вызова Lua/хоста; нет фонового
  polling внутри ядра.
- **Ошибки:** различаются OAuth-коды (`authorization_pending`, `slow_down`,
  `invalid_grant`) и транспортные ошибки; описание ошибки (`error_description`)
  не возвращается, чтобы не утекали детали.

## 6. Влияние и совместимость

- Новых прав и зависимостей нет: используются `permissions.auth` и
  `permissions.net` из ADR-0065/0058. Существующие API не меняются.
- `LuaCapabilities.OAuthPostForm` — внутренний контракт хоста;
  process-рантаймы не затрагиваются.

## 7. Реализация

- `pkg/ext/lua_oauth.go`: разбор опций, проверка provider/net, сбор form,
  whitelisting ответов, `{error=...}`.
- `pkg/ext/lua.go`: `LuaCapabilities.OAuthPostForm`, таблица `we.oauth`
  (`device_start`, `token`).
- `internal/cmd/ext_host.go`: `oauthPostForm` — form POST, offline/proxy,
  same-host редиректы, лимит 64 КиБ, JSON-разбор, OAuth error → `{error}`,
  маскирование ошибок.
- Документация: `SPEC-D` `REQ-EXT-069`, `SPEC-Q` `AC-EXT-21`,
  `doc/manual/extensions.{ru,en}.md`, `TRACE-MAP`/`TRACE`, `ROADMAP`,
  план 0101, `DECISIONS`.

## 8. Проверки

| Сценарий | Тест |
|---|---|
| device_start/token, form-поля, whitelisting, pending/error, refresh, права/URL/grant | `TestLuaOAuthDeviceAndToken` (`pkg/ext`) |
| Реальный HTTP: device → pending → token → refresh, form на сервере, права auth+net, скрытые поля не возвращаются | `TestHostOAuthDeviceAndRefresh` (`internal/cmd`) |

## 9. Вне этой правки и риски

- Браузерный authorization-code + PKCE-flow с локальным callback и
  динамической регистрацией клиента (как в `pkg/mcp/oauth.go`) и
  автоматическое обнаружение моделей у вендоров остаются следующим шагом;
  для него нужен UI-вызов открытия браузера и отдельный ADR.
- Риск: расширение с `permissions.auth` получает access/refresh-токен в
  Lua-памяти — это необходимо для OAuth-клиента; секрет не должен
  логироваться, а доступ ограничен allowlist провайдеров.

## 10. Утверждение

**Утверждено Автором 2026-12-23 (`D-202`):** ADR-0066 принят целиком;
браузерный PKCE-flow вынесен в ADR-0067.
