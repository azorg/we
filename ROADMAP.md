# ROADMAP — We Extend (we)

| Поле | Значение |
|---|---|
| Обновлено | 2026-12-23 |
| Статус | действует; закреплён `REQ-DOC-033`, `AC-DOC-06` (`doc/SPEC`) |
| Формат | хронология: вехи от первого дня по датам, затем `NOW` → `NEXT` → `LATER` (исходы, без жёстких дат будущего, краткость) |
| Источники | [исследование 0024](doc/ai/research/0024.lua-api-maturity-pilot.md), [решения](doc/ai/quality/DECISIONS.md) (`D-155`, `D-157`) |

Один файл: что сделано и когда, что делаем сейчас (обязательно), что дальше
(обязательно), что по возможности. Порядок всегда хронологический: прошлое
по датам, затем `NOW`, `NEXT`, `LATER`. Правила: статус пункта —
`DONE <дата>`, `NOW`, `NEXT`, `LATER`; дата ставится в день закрытия, новый
закрытый пункт вносится в раздел своей даты; пункт `LATER` — это ROADMAP, а
не техдолг; требования — только в `doc/SPEC/`, здесь план и факты (ссылки на
решения/исследования); файл обновляется при закрытии этапа или пункта.

## 2026-12-19 — от замысла к работающему агенту

- **DONE 2026-12-19** Замысел доведён до SPEC за один день: `IDEA.md` →
  `SPEC 0.0.1` (приложения A–U), `ARCHITECTURE.md`, ADR,
  `CODING-STANDARD.md` 0.1, git-flow `develop`→`main` (`D-10`).
- **DONE 2026-12-19** Первый рабочий контур: один статический
  исполняемый файл (`CGO_ENABLED=0`), LLM-клиент, цикл инструментов с
  правами и песочницей bubblewrap, TUI-срез, конфигурация YAML/JSON,
  сессии и `we doctor`.
- **DONE 2026-12-19** Расширения как первый класс: манифест/скилы/MCP,
  рантаймы Go, Python (JSON-RPC) и Lua (песочница), `.we-pack` с упаковкой
  и проверяемой установкой; матрица паритета с pi и гейт `make parity`.
- **DONE 2026-12-19** Замысел проверен собой: self-hosting smoke `we run
  --auto` — агент сам написал и запустил Go-программу.

## 2026-12-20 — экосистема расширений, нулевая конфигурация, ядро

- **DONE 2026-12-20** Zero-config мастер CLI/TUI, дерево конфигурации,
  pi-совместимые настройки и клавиши, i18n RU/EN, man-страницы RU/EN,
  гейт `docs-i18n`.
- **DONE 2026-12-20** Единая модель возможностей и прав расширений:
  capability API Lua, UI/диалоги/виджеты, команды и lifecycle-хуки;
  песочница Go/Python (bubblewrap); MCP HTTP/OAuth; подпись Ed25519 и
  проверяемая установка `.we-pack`.
- **DONE 2026-12-20** Ядро агента: хуки, очереди, компакция и восстановление
  после переполнения контекста; субагенты и учёт их расхода;
  лимиты/аудит/политики; встроенные `web_search`/`web_fetch` (`D-102`);
  прокси HTTP/SOCKS5; облачные и локальные провайдеры; стоимость и энергия.
- **DONE 2026-12-20** Redaction PII, secdev-скилы и гейты.

## 2026-12-21 — наблюдаемые субагенты и TUI-паритет с pi

- **DONE 2026-12-21** Параллельные субагенты с наблюдением в TUI
  (вкладки/пикер, read-only), события `subagent_*`; расширение `beep`.
- **DONE 2026-12-21** TUI: markdown-таблицы, подсветка и OSC, темы, поиск и
  дерево сессий, выделение и копирование (Kitty-протокол), оверлеи,
  типизированный транскрипт и regular scrollback.
- **DONE 2026-12-21** Внешние MCP-браузеры Firefox/Chromium, redaction
  `ASK`-политика, `/ls` и `/pwd`, `max-steps` outcome.

## 2026-12-22 — индекс, рендеринг, redaction, Lua API, паритет с pi

- **DONE 2026-12-22** `we idx` — встроенный индекс рабочего пространства
  (CLI, инструмент агента, MCP; гейт `make index-check`).
- **DONE 2026-12-22** `OPEN-16`: inline-изображения (Kitty/iTerm2), LaTeX
  Unicode и Mermaid — полный порт `lovely-mermaid` со сверкой по 268
  эталонным фикстурам (0 расхождений).
- **DONE 2026-12-22** `pkg/redact` — публичная stdlib-only библиотека
  формат-сохраняющей маскировки: surrogate-подстановки, vault, контрольные
  суммы, 56 шаблонов; guard «изобретённых» значений (`ADR-0049`).
- **DONE 2026-12-22** Lua API этап 1: veto `tool_call_before`, таймауты и
  отмена, текстовые хуки; `luadoc`/`luatest`, стандарт Lua; пилот
  `extensions/todo`.
- **DONE 2026-12-22** Паритет с pi по критерию (`D-134`/`D-135`),
  Unicode-перенос и адаптивные таблицы, `CODING-STANDARD.md` 0.3,
  `ROADMAP.md` закреплён в SPEC (`REQ-DOC-033`, `D-157`).

## 2026-12-23 — параметры расширений, системный промпт

- **DONE 2026-12-23** Единая схема Lua `we.settings`, `we ext config` и
  `/ext config`, пилот `beep.volume` (`ADR-0048`).
- **DONE 2026-12-23** Lua: `we.exec.capture` и `we.time` ([ADR-0052](doc/ai/adr/0052-lua-exec-time.md)).
- **DONE 2026-12-23** Системный промпт: секции `# Tools`, `# Model`, `# Environment`, гибридная разметка и экранирование, сравнение с `pi`/`opencode`/`codewhale` ([ADR-0055](doc/ai/adr/0055-system-prompt.md), `D-171`).

## 2026-12-23+ — Lua API для популярных расширений (NOW, обязательно)

> Решения по Lua API консолидированы в [ADR-0068](doc/ai/adr/0068-lua-api-core.md) и [ADR-0069](doc/ai/adr/0069-lua-api-integrations.md) (`D-205`); ссылки на ADR-00xx ниже — исторические.

Цель этапа 1 — снять блокеры из [исследования 0024](doc/ai/research/0024.lua-api-maturity-pilot.md), чтобы на Lua стали возможны **все**
популярные расширения pi/opencode, отмеченные в исследовании (guardrails,
handoff/память, git, model-router, правила/контекст, статус/стоимость,
OAuth-провайдеры).

- [x] **DONE 2026-12-22** Фильтр `tool_call_before`: `block`/`ask`/`pass`
  перед исполнением (`ADR-0046`, `D-159`); `tool_call` остаётся уведомлением.
- [x] **DONE 2026-12-22** Дополнения `input`/`context`/`session_before_compact` (`ADR-0047`).
- [x] **DONE 2026-12-23** Контекст и хранилище Lua: `ctx.session_id`/`ctx.workdir`
  в обработчиках, `we.storage.delete/list/namespace`
  ([ADR-0054](doc/ai/adr/0054-lua-context-storage.md), `D-170`, принят `D-174`).
- [x] **DONE 2026-12-23** Состояние сессии: branch-aware session entries,
  `we.session.state.get/set/delete/list` и фильтрация `ForkPrefix`
  ([ADR-0056](doc/ai/adr/0056-lua-session-state.md), `D-173`, принят `D-175`).
- [x] **DONE 2026-12-23** Модель Lua: `we.model.list/current/select`,
  переключение активной модели TUI для model-router
  ([ADR-0060](doc/ai/adr/0060-lua-model-api.md), `D-184`, принят `D-186`).
- [x] **DONE 2026-12-23** Динамические провайдеры и OAuth-хранилище Lua:
  `we.providers.register/remove`, `we.auth.set/status/delete`,
  `permissions.providers`/`permissions.auth`, `auth.yaml` 0600;
  `model.list`/`model.complete` видят динамических провайдеров
  ([ADR-0065](doc/ai/adr/0065-lua-dynamic-providers-auth.md), `D-199`, принят `D-200`).
- [x] **DONE 2026-12-23** OAuth device-flow, token и refresh для Lua:
  `we.oauth.device_start/token` (`permissions.auth` + `permissions.net`,
  whitelisted поля, `{error=code}`, refresh) ([ADR-0066](doc/ai/adr/0066-lua-oauth-device-flow.md), `D-201`, принят `D-202`).
- [x] **DONE 2026-12-23** Браузерный OAuth-PKCE flow Lua:
  `we.oauth.authorize_start/poll/cancel`, metadata discovery, динамическая
  регистрация клиента, loopback callback, PKCE S256, неблокирующий таймаут
  ([ADR-0067](doc/ai/adr/0067-lua-oauth-pkce-browser.md), `D-203`).
- [x] **DONE 2026-12-23** Обнаружение моделей у вендоров:
  `extensions/model-discovery` (OAuth device/browser flow → токен →
  `we.auth.set` → OpenAI-совместимый `/models` → `we.providers.register`),
  `permissions.net-ask` для OAuth-хостов (общий allowlist с net/ws), 9
  Lua-тестов (`D-208`). Ограничения: фиксированное имя `dynoauth`,
  pending в памяти процесса, без refresh/не-OpenAI каталогов.
- [x] **DONE 2026-12-23 SQLite.** Изолированные базы расширений: драйвер
  `zombiezen.com/go/sqlite` v1.4.2 (pure Go, ≈5,6 МБ, SQLite 3.49.2),
  `permissions.db`, квота `limits.db-max-mb` (1..256, умолч. 32),
  `we.db.open/list` и `exec/query/transaction/user_version/close`,
  authorizer, FTS5, миграции ([ADR-0059](doc/ai/adr/0059-lua-sqlite.md),
  `D-185`, исследование 0028, план 0105).
- [x] **DONE 2026-12-23** Журнал Lua: `logger.yaml`/JSON, раздельные
  журналы ядра и расширений, уровни, формат, ротация, общий предел 100 МБ и
  маскирование ([ADR-0053](doc/ai/adr/0053-lua-logging.md), `D-168`, принят
  `D-169`); до сервера — `request_id` и очередь в составе HTTP(S)-пункта.
- [x] **DONE 2026-12-23** HTTP(S)-сервер Lua: `permissions.listen`, маршруты и
  webhook, Bearer-токен, TLS 1.2+, лимиты, `stop()` и остановка при выгрузке
  ([ADR-0061](doc/ai/adr/0061-lua-http-server.md), `D-191`, принят `D-192`).
- [x] **DONE 2026-12-23** HTTP(S)-клиент Lua: `timeout_ms`, `max_bytes`,
  `encoding=base64`, `body_base64`, `follow_redirects`
  ([ADR-0062](doc/ai/adr/0062-lua-http-client.md), `D-193`, принят `D-194`).
- [x] **DONE 2026-12-23** WebSocket Lua: `we.ws.connect` (клиент) и
  `ws`-маршруты `we.http.serve` (сервер), TLS, Bearer, лимиты 1 МиБ;
  `X-Request-ID`/`ctx.request_id`/`ctx.route`; журнал с `request_id`/`route`
  и ограниченной очередью 256
  ([ADR-0063](doc/ai/adr/0063-lua-websocket.md), `D-195`, принят `D-196`);
  серверные subprotocols и сжатие `off`/`context`/`no-context`
  ([ADR-0064](doc/ai/adr/0064-lua-ws-subprotocol-compression.md), `D-197`, принят `D-198`).
- [x] **DONE 2026-12-23** Наблюдаемость Lua: событие `usage` с расходом и
  стоимостью, `we.ui.clearWidget` ([ADR-0057](doc/ai/adr/0057-lua-usage-widgets.md), `D-179`, принят `D-180`).
- [x] **DONE 2026-12-23** Сеть Lua: `permissions.net-ask` — подтверждение
  неизвестного хоста через UI и динамический allowlist процесса
  ([ADR-0058](doc/ai/adr/0058-lua-net-ask.md), `D-181`, принят `D-182`).
- [x] **DONE 2026-12-23** Проверки Lua: conformance-расширение
  `extensions/conformance`, `TestLuaAPIConformance`, `luatest`-фикстуры;
  `SPEC-D` §5 и `doc/manual/extensions.*` обновлены по ADR-0046..0060
  (`REQ-EXT-063`, `AC-EXT-15`, `D-188`).

## Далее — расширения первой необходимости (NEXT, обязательно)

- [x] **DONE 2026-12-22 `todo`** — `extensions/todo`: `todo_write`, `/todo`,
  виджет, хранение по сессии; 9 Lua-тестов (`D-155`).
- [x] **DONE 2026-12-23 `plan-mode`** — `extensions/plan-mode`: режим
  только для чтения (`tool_call_before` блокирует `write`/`edit`/`bash`/
  `agent`/MCP/неизвестные инструменты fail-closed), `/plan`
  (`on|off|execute|clear|status|done N|undone N`), инструмент `plan_write`,
  виджет над редактором, branch-aware `we.session.state`, флаг `--plan`,
  `[DONE:n]`; 13 Lua-тестов, Go-интеграция `TestRunPlanModeBlocksWriteTools`,
  tmux `UI-092`.

## Потом — популярные расширения сообщества (LATER, ROADMAP — не техдолг)

- [x] **DONE 2026-12-23 `handoff`** — `extensions/handoff`: `/handoff [заметка]`,
  `session.messages` → `model.complete` → `handoff.md` (≤1 МиБ), редакция
  секретов, лимиты, 6 Lua-тестов (`D-207`).
- [x] **DONE 2026-12-23 `git-checkpoint`** — `extensions/git-checkpoint`:
  `git stash create/store` с меткой `we-checkpoint`, `/checkpoint
  create|list|show|restore|drop|status` (restore только на чистом дереве,
  `stash apply --index`, без reset/pop), opt-in `auto` на `agent_settled` и
  лимит `max`, 8 Lua-тестов + 26 smoke-проверок (`D-208`).
- [x] **DONE 2026-12-23 `git-commit`** — `extensions/git-commit`: `/git-commit
  [сообщение]`, `git add -A`/`commit` через argv без shell, opt-in
  `auto` на `agent_settled`, очистка ошибок, 7 Lua-тестов + smoke на
  scratch-репо (`D-207`).
- [x] **DONE 2026-12-23 `guard`** — `extensions/guard`: fail-closed
  `tool_call_before` для write/edit (`.env*`, ключи, `.git/config`,
  `credentials*`/`secrets*`, обходы путей) и опасных bash (`rm -rf /|~|..`,
  force-push main/develop), `/guard check|command|status`, 8 Lua-тестов
  (`D-207`).
- [x] **DONE 2026-12-23 `model-router`** — `extensions/model-router`:
  `/router status|list|use|fast|strong|auto|off|reset`, настройки
  `fast`/`strong`/`threshold`/`mode`, branch-оверрайды в `we.session.state`,
  авто-маршрут по длине промпта в `before_agent_start` (влияет на следующий
  ход; вне TUI select недоступен), 8 Lua-тестов (`D-208`).
- [x] **DONE 2026-12-23 `usage-status`** — `extensions/usage-status`:
  событие `usage` → виджет `above`/`below` (токены/стоимость/энергия),
  `/usage status|reset|on|off`, `session_shutdown`, 8 Lua-тестов (`D-208`).
- [x] **DONE 2026-12-23 `prompt-rules`** — `extensions/prompt-rules`:
  `.we/rules.md` → `request_append("context")` (только копия запроса, не
  история), UTF-8-усечение, `/rules status|show|path`, 8 Lua-тестов (`D-209`).
- [x] **DONE 2026-12-23 web-инструменты** — встроенные `web_search`/
  `web_fetch` уже покрывают категорию; Lua-обёртка не требуется.
- [ ] **LATER Прочее из [исследования 0024](doc/ai/research/0024.lua-api-maturity-pilot.md)**
  — вендорские OAuth-адаптеры сверх generic `model-discovery`/OAuth API.
