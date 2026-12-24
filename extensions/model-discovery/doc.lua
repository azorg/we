-- File: "doc.lua"

--[[
# Model discovery `/model-discovery`

The `model-discovery` extension is the pilot for vendor model discovery
(ROADMAP `NOW`, ADR-0065/0066/0067). It signs the user in to an OAuth vendor
with the host OAuth helpers (RFC 8628 device flow or browser authorization
code + PKCE), stores the access token in `auth.yaml` through
`we.auth.set`, reads the vendor OpenAI-compatible model list with
`we.net.request` and registers the fixed in-memory provider `dynoauth`
through `we.providers.register`. After a successful run
`we.model.list()` shows `dynoauth/<model>` references.

## Commands

- `/model-discovery` or `/model-discovery status` - provider name, stored
  credential state (`stored/oauth`, `missing`, `unavailable`), the pending
  flow, every setting with its source (`default`, `user`, `temporary`), the
  discovery URL rule and the registered `dynoauth/*` references from
  `we.model.list()`.
- `/model-discovery start` - device flow: `we.oauth.device_start` against
  `device_endpoint` with `client_id` and optional `scope`; prints `user_code`
  and `verification_uri` (and `verification_uri_complete` when returned).
- `/model-discovery login` - browser flow: `we.oauth.authorize_start` with
  `issuer` metadata discovery (and the host loopback callback with PKCE
  S256); prints the authorization URL, `redirect_uri` and whether the browser
  was opened (`opened`).
- `/model-discovery poll` - polls the pending flow: `we.oauth.token` for the
  device flow, `we.oauth.authorize_poll` for the browser flow. Pending
  answers (`authorization_pending`, `slow_down`, `pending=true`) are reported
  as "still pending" and are not errors. The first answer with an access
  token stores it, runs discovery and registers the provider.
- `/model-discovery cancel` - forgets the pending flow and calls
  `we.oauth.authorize_cancel` for a browser flow. A device flow has no host
  state to cancel, so the local pending entry is dropped.
- `/model-discovery remove` - removes the dynamic provider with
  `we.providers.remove("dynoauth")`; the stored token in `auth.yaml` stays.

There is no `discover <token>` command: a token is never accepted as a
command argument (it would end up in command history). Discovery runs only
right after an OAuth login inside `poll`. `start`, `login`, `poll`, `cancel`
and `remove` take no arguments; `discover` and unknown actions fail with a
usage message.

## Settings

The manifest declares read-only settings (`we.settings.get`); the extension
never calls `we.settings.set`, so it does not request
`permissions.settings-write`. Change them with
`we ext config model-discovery <key> <value>` or `/ext config` in the TUI.

| Key | Type | Default | Meaning |
|---|---|---|---|
| `issuer` | string | `""` | OAuth issuer URL for `login`: the host reads `/.well-known/oauth-authorization-server` metadata from it |
| `client_id` | string | `""` | OAuth client id: required by `start`, optional for `login` (empty lets the host register a client dynamically) |
| `scope` | string | `""` | Optional OAuth scope for both flows |
| `api` | string | `"openai-completions"` | Provider API adapter passed to `we.providers.register`; empty falls back to `openai-completions` |
| `base_url` | string | `""` | Provider API base URL passed as `base-url` to `we.providers.register`; also the discovery base (`base_url + "/models"`) when `models_url` is empty. Required by `start` and `login` |
| `models_url` | string | `""` | Explicit OpenAI-compatible model list URL; overrides `base_url + "/models"` for discovery |
| `device_endpoint` | string | `""` | Device authorization endpoint for `start`; empty means the device flow is not configured |
| `token_endpoint` | string | `""` | Token endpoint polled by `poll` after `start`; empty means the device flow is not configured |

Settings are read on every command; a change applies to the next command.
`start` requires `device_endpoint`, `token_endpoint`, `client_id` and
`base_url`; `login` requires `issuer` and `base_url`. `models_url` is
optional and, when set, must be an `http(s)` URL. An empty or non-`http(s)`
URL fails with a hint naming the setting to configure, so the user learns
what is missing before any browser or device step.

`base_url` is required rather than derived: a provider registered without
`base-url` would silently fall back to the API adapter default endpoint
(`https://api.openai.com/v1` for `openai-completions`), which is wrong for a
custom vendor. The OAuth issuer is an authorization server, not an API base,
so it is not used for discovery either: only `models_url` and `base_url`
define the model list URL.

## Flow

1. `/model-discovery start` (or `login`) validates the settings, drops a
   previous pending flow (cancelling its browser handle on the host), starts
   the OAuth flow with `provider = "dynoauth"` and keeps the pending state in
   process memory: `device_code`, `client_id`, `token_endpoint` (device) or
   the host `handle` (browser), plus the expiry computed from `expires_in`
   with `we.time.unix_ms()`.
2. The user confirms the code in the browser or completes the browser
   sign-in, then runs `/model-discovery poll`. While the authorization is
   pending the command answers `still pending, retry /model-discovery poll
   later` (device `slow_down` adds a hint to wait longer; the browser flow
   answers `still pending, finish the browser sign-in and retry`).
3. On the first access token the extension calls
   `we.auth.set("dynoauth", "oauth", token)` first, then `GET` on the
   discovery URL with `Authorization: Bearer <token>` and
   `Accept: application/json`, parses the OpenAI-compatible answer
   (`{data = [{id = ...}, ...]}` or a plain array of ids or of `{id = ...}`
   objects), validates the ids and calls
   `we.providers.register({name = "dynoauth", api = api, ["base-url"] =
   base_url, models = ids})`. The command then prints
   `registered dynoauth/N models` plus the discovery source, the auth note
   and the number of skipped invalid or excess entries.
4. Fatal OAuth answers (`access_denied`, `expired_token`, `invalid_grant`,
   ...) and an expired pending flow (checked against `we.time.unix_ms()`)
   drop the pending state and fail with a hint to run `start`/`login` again.
   Transport errors keep the pending state so a retry is possible.

Discovery URL rule (first match wins):

1. `models_url` when it is set;
2. `base_url` with trailing slashes removed plus `/models`.

The provider is always registered with `base-url = base_url`, even when
discovery used an explicit `models_url`.

A discovered model id is accepted when it is a string of 1..200 bytes without
whitespace or control characters; duplicates collapse, the ids are sorted and
at most 500 models are registered per discovery. `we.providers.register`
rejects a warning list, so the extension passes the ids as a plain list.

## Error handling and redaction

- OAuth helpers return `{error = code}` for protocol errors; `poll` treats
  `authorization_pending`/`slow_down` as "still pending" and everything else
  as a terminal failure that clears the pending flow.
- Discovery failures report only the HTTP status and the host name
  (`discovery failed: HTTP 401 from api.example`); response bodies are never
  echoed, truncated or logged. A truncated, empty or non-JSON body is
  reported without the decoder message.
- Error texts from `we.oauth.*`, `we.net.request`, `we.auth.set` and
  `we.providers.register` are flattened to one line, with the access token
  and the device code replaced by `***`, and cut at 160 bytes before they
  are shown.
- `json.decode` failures are caught with `pcall`; OAuth codes are reduced to
  `[A-Za-z0-9_.-]`, at most 64 characters, before appearing in a message.

## Permissions and security

- `net-ask: true` and no static `net` list: OAuth and discovery hosts are
  arbitrary vendor hosts, so the host asks for confirmation per unlisted host
  in the interactive TUI and denies them in non-interactive runs. This
  permission pair is the reason the extension can work with any vendor
  endpoint without hardcoding host names.
- `auth: [dynoauth]` - the allowlist admits exactly one provider name.
- `providers: true` - `we.providers.register`/`remove` for the dynamic
  provider.
- `model: true` - read-only `we.model.list()` in `status` to show the
  `dynoauth/*` references (`we.model.complete` and `we.model.select` are not
  used).

The access token is written to `auth.yaml` (0600) only through
`we.auth.set` and is never returned by the extension, printed in command
output, written to `we.storage` or `we.session.state`, or included in errors.
The device code is a polling secret and stays in Lua process memory. Nothing
from the OAuth exchange is persisted by the extension itself besides the
credential entry in `auth.yaml`.

## Limitations

- **Fixed provider name.** The `auth` permission allowlist is static in the
  manifest, so the provider is always `dynoauth`; settings change the issuer,
  endpoints, client id, scope, API adapter and discovery URL, but not the
  provider name. Registering several vendors would need one extension (or
  one manifest) per provider name.
- **Pending state is in process memory.** The device code, the browser
  handle and the expiry are Lua locals. They survive commands inside one
  `we` process but not a restart, so after a restart `poll` answers `no
  pending login; run /model-discovery start (device) or /model-discovery
  login (browser) first`. A second `start`/`login` replaces the pending flow.
- **`net-ask` needs the interactive TUI.** Without a UI confirmation host
  (CLI runs, scripts, `we ext test`) an unlisted host is denied, so OAuth and
  discovery fail until the host allowlist or a UI is available.
- **No token refresh.** The extension uses the access token returned by the
  current login; `refresh_token` is not stored in `auth.yaml` and
  `we.oauth.token` with `grant_type = "refresh_token"` is not automated. When
  the vendor token expires, run `login` or `start` again.
- **OpenAI-compatible `/models` only.** Discovery parses
  `{data = [{id = ...}]}` or an id array; vendor-specific model catalogs,
  capability metadata and pricing are ignored (the registered model entries
  carry ids only). The provider must speak an API adapter accepted by the
  host (`openai-completions`, `anthropic-messages`,
  `google-generative-ai`, `ollama`).
- **One pending flow.** `start` and `login` share a single pending slot; a
  new start replaces (and cancels, for browser) the previous flow.
- **No persistence of the dynamic provider.** The registered provider lives
  in process memory until `remove` or restart, as in ADR-0065; rerun the
  login after a restart to register it again.

## Example

```text
we ext config model-discovery issuer https://auth.example.com
we ext config model-discovery client_id my-client
we ext config model-discovery scope "openid profile"
we ext config model-discovery base_url https://api.example.com/v1
we ext config model-discovery api openai-completions

# browser flow in the TUI
/model-discovery login
/model-discovery poll

# or the device flow with explicit endpoints
we ext config model-discovery device_endpoint https://auth.example.com/device
we ext config model-discovery token_endpoint https://auth.example.com/token
/model-discovery start
/model-discovery poll

/model-discovery status
/model-discovery remove
```

`login` opens the authorization URL through the host browser opener; in a
headless environment the printed `url` can be copied manually. `poll` is a
separate command because the user confirms the sign-in in a browser while
the Lua call is bounded by its timeout.
]]

-- EOF: "doc.lua"
