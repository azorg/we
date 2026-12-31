# Реестр архитектурных решений (ADR)

| Поле | Значение |
|---|---|
| Каталог | `doc/ai/adr/` |
| Дата | 2026-12-19 |
| Статус | действует |

Правило: архитектурные решения (`границы`, пакеты, зависимости, стек,
контракты, потоки данных) оформляются ADR по шаблону
`ai-rnd/templates/adr.md`; краткая запись — `D-*` в
`doc/ai/quality/DECISIONS.md` (ссылка на ADR). SPEC (`doc/SPEC/`) содержит
требования, а не архитектурные решения; декомпозиция/потоки —
`doc/ARCHITECTURE.md`.

## Реестр

| Номер | Файл | Тема | Статус | Решение |
|---|---|---|---|---|
| ADR-0001 | `0001-go-binary-and-layout.md` | статический Go-бинарь и слои/пакеты | ПРИНЯТО | `D-02`, `D-17` |
| ADR-0002 | `0002-xlog-yconf.md` | xlog и yconf (логи/конфиг) | ПРИНЯТО | `D-12`, `D-17` |
| ADR-0003 | `0003-extension-model-runtimes.md` | единая модель расширений, рантаймы | ПРИНЯТО | `D-04`, `D-17` |
| ADR-0004 | `0004-cli-applets-xterm.md` | CLI-апплеты и xterm-слой | ПРИНЯТО | `D-13`, `D-14`, `D-17` |
| ADR-0005 | `0005-llm-sessions-config.md` | провайдеры, сессии, конфиг | ПРИНЯТО | `D-03`, `D-12`, `D-17` |
| ADR-0006 | `0006-tui-stack-pi-parity.md` | TUI-стек и паритет pi | ПРИНЯТО | `D-15`, `D-16`, `D-17` |
| ADR-0007 | `0007-core-ui-separation.md` | ядро без UI; CLI/TUI, web, Fyne GUI | ПРИНЯТО | `D-17`, `D-19` |
| ADR-0008 | `0008-multi-provider-models.md` | мульти-провайдеры/модели, разные API, субагенты | ПРИНЯТО | `D-20` |
| ADR-0009 | `0009-permissions-and-approval.md` | права и подтверждения | ПРИНЯТО | `D-21` |
| ADR-0010 | `0010-sensitive-data-masking.md` | обратимое маскирование на границе LLM | ПРИНЯТО | `D-25` |
| ADR-0011 | `0011-multimodal-image-content-blocks.md` | image content blocks и вложения `@path` | ПРИНЯТО | `D-63` |
| ADR-0012 | `0012-default-model-selectors.md` | селекторы `default-model` (`last`/`default`/`auto`) и `last-model` | ПРИНЯТО (частично заменено ADR-0016) | `D-64` |
| ADR-0013 | `0013-managed-policy.md` | managed policy и fail-closed hooks | ПРИНЯТО | `D-65` |
| ADR-0014 | `0014-model-cost-energy.md` | тарифы моделей и энергия локальных LLM | ПРИНЯТО | `D-68` |
| ADR-0015 | `0015-permission-directives.md` | короткие директивы прав `read-all`/`all` | ПРИНЯТО | `D-69` |
| ADR-0016 | `0016-empty-default-config.md` | пустая конфигурация по умолчанию (без встроенных провайдера/модели) | ПРИНЯТО | `D-70` |
| ADR-0017 | `0017-sensitive-masking-markers.md` | inline-маркеры `#hide[...]`, escaping и стиль подстановки | ПРИНЯТО | `D-71` |
| ADR-0018 | `0018-redaction-disable-key.md` | инверсия ключа отключения маскирования на `redaction.disable` | ПРИНЯТО | `D-72` |
| ADR-0019 | `0019-stateful-agent-core-loop.md` | stateful turn-based агент в ядре: финализация, хуки, очереди, компакция | ПРИНЯТО (этапы 1–3 выполнены) | `D-90`, `D-93` |
| ADR-0020 | `0020-shared-interactive-config-cli.md` | общий движок интерактивного управления конфигурацией для CLI и TUI | ПРИНЯТО | `D-94` |
| ADR-0021 | `0021-remove-legacy-single-provider.md` | удаление legacy single-provider полей `provider`/`model`/`base-url` | ПРИНЯТО | `D-96` |
| ADR-0022 | `0022-schema-addressed-config-command.md` | единое дерево `config` для CLI и TUI, путь по схеме файлов, `pkg/menu` | ПРИНЯТО (этапы 4.2–4.6 реализованы; 4.7 — паритет/документация/гейты — в работе) | `D-99` |
| ADR-0023 | `0023-config-lock-directory.md` | файлы блокировки конфигурации в отдельном каталоге `lock/` | ПРИНЯТО | `D-100` |
| ADR-0024 | `0024-http-socks5-proxy.md` | HTTP/SOCKS5 прокси глобально/провайдер/модель | ПРИНЯТО | `D-101` |
| ADR-0025 | `0025-builtin-web-search.md` | встроенный веб-поиск/чтение страниц в базовом Go-коде, выкл. по умолчанию, `/web on|off` | ПРИНЯТО | `D-102` |
| ADR-0026 | `0026-subagent-observation.md` | наблюдение за субагентами: события `AgentID`/`SubagentInfo`, read-only вкладки/пикер в TUI, форматы футеров, промпт задания и закрытие завершённых вкладок (`REQ-AGENT-005`, `REQ-TUI-030..036`) | ПРИНЯТО (реализовано, PLAN-0072 ВЫПОЛНЕНО, дополнение `D-113`/PLAN-0078, tmux `UI-047`/`UI-057`/`UI-058`) | `D-105`, `D-113` |
| ADR-0027 | `0027-external-mcp-extensions.md` | внешние MCP-серверы и `runtime: mcp` расширения без модификации исполняемого файла `we` (пример Firefox); встроенный `mcp-server` отключён от сборки | ПРИНЯТО (реализовано, PLAN-0076 ВЫПОЛНЕНО) | `D-111` |
| ADR-0028 | `0028-config-branch-implicit.md` | неявная ветка `config` в дереве `we config`/`/config`: `/config redaction ...` вместо `/config config redaction ...`, токен ветки `config` в вводе удалён | ПРИНЯТО (реализовано, PLAN-0077 ВЫПОЛНЕНО) | `D-112` |

| ADR-0029 | `0029-textual-toolcall-llm-boundary.md` | нормализация текстовых tool-call конвертов на границе `internal/llm`, `ContentBlock.Textual`, streaming holdback и fail-loud guard в `core` | ПРИНЯТО (реализовано, PLAN-0079 ВЫПОЛНЕНО) | `D-116` |
| ADR-0030 | `0030-redaction-ask-policy.md` | политика redaction `ASK` по умолчанию, безопасные кандидаты/исключения рабочего контекста, меню `m/a/d` в стиле approval с областями `once/session/project/global` (`maskAll`/`sendAll`), контракт placeholder-ов | ПРИНЯТО (реализовано, PLAN-0081 ВЫПОЛНЕНО; `QA-0033`; дополнено ADR-0032) | `D-118` |
| ADR-0031 | `0031-mcp-browser-shared-pkg.md` | общий пакет `pkg/mcpbrowser` (WebSocket, stdio MCP-сервер, жизненный цикл браузера, page-хелперы, `Driver`/`Session`) и второе браузерное MCP-расширение Chromium (CDP, `we-mcp-chromium`, `extensions/chromium`), условный паритет Firefox/Chromium, вне сборки `we` | ПРИНЯТО (реализовано, PLAN-0082 ВЫПОЛНЕНО) | `D-119` |
| ADR-0032 | `0032-remove-redaction-legacy.md` | удаление legacy redaction: единственный ключ `redaction.policy`, стиль `placeholder|surrogate`, единый безопасный `Mask`/`MaskForProvider` без безусловного маскирования | ПРИНЯТО (реализовано) | `D-120` |
| ADR-0033 | `0033-run-controller-outcome-architecture.md` | `RunController`/мягкий `max-steps` checkpoint, типизированный `Outcome`/`FinishReason`, ресурсно-прогрессные бюджеты, персистентный исход (`run-outcome`), события `step_checkpoint`/`agent_settled` | ПРИНЯТО (реализовано, PLAN-0084 ВЫПОЛНЕНО) | `D-121` |
| ADR-0034 | `0034-top-level-config-file-commands.md` | команды верхнего уровня по файлам конфигурации (`config|models|permissions|redaction|trust|auth|mcp|keys`) вместо единого ствола `config`; пути листьев без префикса команды; legacy не поддерживается | ПРИНЯТО (PLAN-0085 — впереди) | `D-122` |
| ADR-0035 | `0035-transcript-output-architecture.md` | упорядоченный типизированный вывод TUI: элементы `user/thinking/tool/assistant/service`, маркеры категорий, per-tool рендерер, постоянный thinking/`Ctrl+T`, финальный `Assistant:` только у ответа, append-only `regular`, политика `output.*` | ПРИНЯТО (2026-12-21; PLAN-0086 — S1–S5 впереди) | `D-123` |
| ADR-0036 | `0036-lsp-deferred.md` | LSP в `we` отложен: языковые серверы — внешние процессы, встроенного LSP-клиента/сервера нет; разрыв в `FEATURES.md` осознанный | ПРИНЯТО 2026-12-21 (реализации нет, отложено) | `D-124` |
| ADR-0037 | `0037-redaction-observability-and-headless.md` | наблюдаемость redaction: статус с `effective-source`, запуск-локальный `--redaction-policy`, явная ошибка headless `ask`, маскированные превью кандидатов в меню `ask` (CLI/TUI/RPC), числовые литералы не кандидаты CARD/INN/BANK | ПРИНЯТО 2026-12-21 (реализовано, `QA-0045`) | `D-126` |
| ADR-0038 | `0038-workspace-index-in-we.md` | индекс файлов рабочего пространства как встроенная подсистема `we` (`internal/idx`, `we idx`, инструмент агента `idx`), открытый JSON-формат кэша вне git, MCP-мост `we idx mcp` для других агентов; локальные индексаторы пилотов убираются, статические карты — во все пилоты | ПРИНЯТО 2026-12-21 (PLAN-0088 — S0) | `D-127` |
| ADR-0039 | `0039-index-for-other-agents.md` | доступ opencode/pi/codewhale к индексу `we`: один stdio MCP-мост `we idx mcp` (7 инструментов), CLI-baseline `we idx …`, обязательная инструкция «Навигация» в проекте, открытый JSON-кэш; отдельный бинарь `we-mcp-index` — запасной вариант | ПРИНЯТО 2026-12-21 (PLAN-0089 — S0) | `D-128` |
| ADR-0040 | `0040-llm-stream-header-timeout-retry.md` | ретрай `TimeoutError` фазы заголовков streaming-ответа до дельт с эскалацией бюджета `base → base×2 → timeout.headerMaxMs` (по умолчанию 5 мин), bounded-retry по `retry.maxRetries`/backoff/context; `stream idle` и после дельт без повтора | ПРИНЯТО 2026-12-21 (реализовано, BUG-0068 закрыт) | `D-129` |
| ADR-0041 | `0041-unified-prompt-panel.md` | единая панель промптов для вкладки main (история промптов сессии, `REQ-TUI-042`) и вкладок субагентов (`REQ-TUI-035`): один компонент, динамическая подсказка назначенной комбинации `app.subagent.prompt` на линиях `expand`/`hide` (`hide` всегда; `expand` на main — только пока агент работает, в обычном режиме «пасхальное яйцо»; отключено — без подсказки), прокрутка окна промптов, полоса прокрутки `│`/`┃` только при переполнении, нумерация `--- N ---` при >1 промптах, `app.subagent.prompt` на обеих вкладках, состояние main в пределах TUI-сессии | ПРИНЯТО 2026-12-22 (реализовано, PLAN-0092–0095 выполнены, tmux `UI-072`) | `D-139`, `D-140`, `D-141`, `D-142` |
| ADR-0042 | `0042-tls-insecure-opt-in.md` | явное отключение проверки TLS только по opt-in `tls-insecure` (bool, по умолчанию `false`) у провайдера `providers.<name>.tls-insecure` и модели `providers.<name>.models.<id>.tls-insecure` в `models.yaml` (`REQ-CFG-021`): эффективное значение — дизъюнкция уровней, без глобального ключа/env/авто-детекта, только LLM-транспорт (не `web_search`/`web_fetch`/MCP), `warn` в лог и `we doctor`; альтернативы `tls.ca-cert`/глобальный ключ/fail-open отклонены | ПРИНЯТО 2026-12-22 (реализовано, PLAN-0097, `QA-0065`) | `D-145` |
| ADR-0043 | `0043-format-preserving-redaction.md` | формат-сохраняющая маскировка (обезличивание) как основной режим redaction: подстановка сохраняет форму и категорию значения (PATH — вложенность/расширение, URL — сегменты/имена query-параметров, ФИО/имя — человеческое имя, UUID — та же версия, токен доступа — тот же префикс/длина/алфавит, ИНН/карта/СНИЛС — валидная контрольная сумма), fallback — «аналогичная белеберда» того же алфавита/длины/регистра, placeholder — крайний случай; `internal/redact` → публичная библиотека `pkg/redact` (`detect`/`transform`/`dict`, stdlib-only); default `surrogate`, контрольные суммы сохраняются, аварийное отключение — опциями | ПРИНЯТО 2026-12-22 (решение Автора; PLAN-0098) | `D-146` |
| ADR-0044 | `0044-native-clipboard.md` | Встроенный буфер обмена | ПРИНЯТО | D-149 |
| ADR-0045 | `0045-redaction-template-library.md` | шаблонная библиотека redaction: шаблон = сложное выражение + чувствительный capture(ы) + валидаторы/контекст + правило замены (классы символов, preserve, контрольные суммы, структурные генераторы); встроенная zero-config библиотека без словарей; внешние YAML/JSON/TXT библиотеки; словари — только пользовательские; формат документируется в руководстве (приложение B) и проверяется SPEC | ПРИНЯТО 2026-12-22 (решение Автора) | `D-151` |
| ADR-0046 | [0046-lua-tool-call-decisions.md](0046-lua-tool-call-decisions.md) | Решение Lua перед вызовом инструмента | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-159 |
| ADR-0047 | [0047-lua-context-hooks.md](0047-lua-context-hooks.md) | Дополнения Lua к запросу и компакции | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-161 |
| ADR-0048 | [0048-lua-extension-settings.md](0048-lua-extension-settings.md) | Параметры Lua-расширений | ПРИНЯТО | D-164 |
| ADR-0049 | `0049-surrogate-guard.md` | guard «изобретённых» surrogate-значений в изменяющих инструментах: высокоспецифичные пути `redacted-<n>-<hex>` и `.invalid`-домены не из vault; `redaction.surrogate-guard: off|warn|reject` (default `warn`), `reject` fail-closed, vault-aware/allowlist, placeholder-`Unresolved` без изменений | ПРИНЯТО 2026-12-22 | `D-162` |
| ADR-0051 | `0051-redaction-templates-settings-file.md` | файл шаблонов redaction в каталоге настроек (`redaction-templates.yaml`): копия embedded через `we redaction templates --write`/`/redaction templates write`, при наличии заменяет embedded, при отсутствии — embedded (`go:embed`); правка только обычным редактором (`INV-CFG-002` не применяется) | ПРИНЯТО 2026-12-23 | `D-165` |
| ADR-0052 | [0052-lua-exec-time.md](0052-lua-exec-time.md) | Структурированный запуск процессов и время в Lua | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-166 |
| ADR-0053 | [0053-lua-logging.md](0053-lua-logging.md) | Журналы Lua через логгер хоста | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-169, PLAN-0101 |
| ADR-0054 | [0054-lua-context-storage.md](0054-lua-context-storage.md) | Контекст вызова и расширенное хранилище Lua | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-174, PLAN-0101 |
| ADR-0055 | [0055-system-prompt.md](0055-system-prompt.md) | Системный промпт: гибридная разметка, секции `# Tools`/`# Model`/`# Environment`, порядок «стабильные → изменчивые», сравнение с pi/opencode/codewhale | ПРИНЯТО (реализовано, PLAN-0104 ВЫПОЛНЕНО) | D-171, PLAN-0104 |
| ADR-0056 | [0056-lua-session-state.md](0056-lua-session-state.md) | Branch-aware состояние сессии Lua | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-173, D-175, PLAN-0101 |
| ADR-0057 | [0057-lua-usage-widgets.md](0057-lua-usage-widgets.md) | Событие usage и очистка виджетов Lua | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-179, D-180, PLAN-0101 |
| ADR-0058 | [0058-lua-net-ask.md](0058-lua-net-ask.md) | Подтверждение и динамический allowlist сети Lua | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-181, D-182, PLAN-0101 |
| ADR-0059 | [0059-lua-sqlite.md](0059-lua-sqlite.md) | Изолированные SQLite-базы для Lua-расширений: драйвер без CGO, право `db`, квота, authorizer, FTS5 | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-185, PLAN-0105, RS-0028 |
| ADR-0060 | [0060-lua-model-api.md](0060-lua-model-api.md) | API модели Lua: список, текущая и переключение | ЗАМЕНЕНО [ADR-0068](0068-lua-api-core.md) | D-184, D-186, PLAN-0101 |
| ADR-0061 | [0061-lua-http-server.md](0061-lua-http-server.md) | HTTP(S)-сервер Lua | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-191, D-192, PLAN-0101 |
| ADR-0062 | [0062-lua-http-client.md](0062-lua-http-client.md) | HTTP(S)-клиент Lua: таймаут, лимит и бинарные тела | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-193, D-194, PLAN-0101 |
| ADR-0063 | [0063-lua-websocket.md](0063-lua-websocket.md) | WebSocket Lua, request_id и очередь журналов | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-195, D-196, PLAN-0101 |
| ADR-0064 | [0064-lua-ws-subprotocol-compression.md](0064-lua-ws-subprotocol-compression.md) | WebSocket Lua: subprotocols и сжатие | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-197, D-198, PLAN-0101 |
| ADR-0065 | [0065-lua-dynamic-providers-auth.md](0065-lua-dynamic-providers-auth.md) | Динамические провайдеры и OAuth-хранилище для Lua | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-199, D-200, PLAN-0101 |
| ADR-0066 | [0066-lua-oauth-device-flow.md](0066-lua-oauth-device-flow.md) | OAuth device-flow, token и refresh для Lua | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) | D-201, D-202, PLAN-0101 |
| ADR-0067 | [0067-lua-oauth-pkce-browser.md](0067-lua-oauth-pkce-browser.md) | Браузерный OAuth-PKCE flow для Lua | ЗАМЕНЕНО [ADR-0069](0069-lua-api-integrations.md) (D-205); реализовано (D-203, D-204) | D-203, PLAN-0101 |
| ADR-0068 | [0068-lua-api-core.md](0068-lua-api-core.md) | Lua API расширений: ядро, контекст, состояние и наблюдаемость (консолидация 0046–0060) | ДЕЙСТВУЕТ | D-205 |
| ADR-0069 | [0069-lua-api-integrations.md](0069-lua-api-integrations.md) | Lua API расширений: сеть, HTTP/WebSocket, SQLite и OAuth-провайдеры (консолидация 0059–0067) | ДЕЙСТВУЕТ | D-205 |
| ADR-0070 | [0070-tui-workdir-switch.md](0070-tui-workdir-switch.md) | Смена рабочего каталога в TUI (`/cd`) и CLI (`-C`/`--workdir`) | ПРИНЯТО (реализовано, PLAN-0106 ВЫПОЛНЕНО) | D-206, PLAN-0106 |

| ADR-0071 | [ADR-0071: redact CLI](../../../redact/doc/ai/adr/0071-redact-cli-subproject.md) | Подпроект `redact`: обратимый CLI-фильтр (mask/restore), рендер Markdown только по `--render`, YAML-словарь (JSON запасной, без шифрования), zero-config `we-embedded`, справка/man RU+EN, расширение шаблонов (страны, VIN/SERIAL, PKI, SSH, `login@host`), консервативность и тесты на широком корпусе документов | ПРИНЯТО (базовое ядро реализовано, PLAN-0109) | D-217, PLAN-0109, исследование `redact/doc/ai/research/0001` |
| ADR-0072 | [0072-embedded-handbook.md](0072-embedded-handbook.md) | Встроенный двуязычный (RU/EN) справочник `we handbook`: компактный слой тем + сгенерированный референс из реестров + полные пользовательские руководства как есть (manual/extensions/FAQ/FEATURES/README/ROADMAP/man), команда CLI/TUI `/handbook` в транскрипт, экспорт markdown/txt, гейт `handbook-check`; внутренние нормативы не публикуются | ПРИНЯТО (реализовано, PLAN-0111 ВЫПОЛНЕНО) | `D-224`, PLAN-0111 |

| ADR-0073 | [ADR-0073](0073-handbook-public-links.md) | Очистка внутренних ссылок при встраивании, уточнение ADR-0072 | ПРИНЯТО | D-229 |
| ADR-0074 | [0074-redaction-ask-value-replacement.md](0074-redaction-ask-value-replacement.md) | Диалог redaction approval: пары «значение → подстановка» без `***`, точная подстановка активного стиля, RPC `replacements` | ПРИНЯТО | D-233, PLAN-0112, QA-0087 |
| ADR-0075 | [ADR-0075](0075-surrogate-invention-probability.md) | Вероятностная оценка изобретённых surrogate-значений (0..100%) по корреляции с выданным контекстом; `auto` default: порог 80% отменяет вызов инструмента | ПРИНЯТО | D-237, BUG-0120, ADR-0049, BUG-0083 |

| ADR-0076 | [0076-visible-transcript-links.md](0076-visible-transcript-links.md) | Действия для видимых ссылок: копирование, загрузка фото, общий пикер | ПРИНЯТО | D-234/D-240, REQ-TUI-047 |

| ADR-0077 | [0077-render-hint-system-prompt.md](0077-render-hint-system-prompt.md) | Подсказка о рендеринге Mermaid в системном промпте TUI (только main-сессия; Markdown/LaTeX не дублируются по A/B-эксперименту) | ПРИНЯТО | `D-244`, QA-0091 |

| ADR-0081 | [0081-editor-panels-above.md](0081-editor-panels-above.md) | Списки и виджеты над полем ввода TUI | ПРИНЯТО (реализовано) | `D-254` |
| ADR-0082 | [0082-tui-autocomplete-submit.md](0082-tui-autocomplete-submit.md) | ENTER отправляет строку редактора без применения автодополнения; Tab/Shift+Tab — явное принятие | ПРИНЯТО | `D-260`, `REQ-TUI-048` |

| ADR-0083 | [0083-agents-md-init.md](0083-agents-md-init.md) | Создание проектных инструкций `AGENTS.md`: CLI `we init` и TUI `/init` с подтверждением; защита `REQ-SEC-030` не ослабляется | ПРИНЯТО (реализовано, PLAN-0119 ВЫПОЛНЕНО, QA-0104) | `D-261`, PLAN-0119 |
| ADR-0084 | [0084-windows-native.md](0084-windows-native.md) | Нативная Windows: кросс-сборка на Linux, отложенная приёмка | ПРИНЯТО | `D-263`, PLAN-0121 |
| ADR-0085 | [0085-windows-shell-contract.md](0085-windows-shell-contract.md) | Контракт PowerShell без подмены Bash | ПРОЕКТ | На рассмотрении, PLAN-0121 |

| ADR-0078 | [0078-transcript-scrollbar-auto-hide.md](0078-transcript-scrollbar-auto-hide.md) | Автоскрытие полосы прокрутки транскрипта | ОТЛОЖЕНО (не реализуется пока) | `D-251`, `D-255` |
| ADR-0079 | [0079-provider-auto-resume.md](0079-provider-auto-resume.md) | Встроенное автовозобновление после временного сбоя провайдера | ПРИНЯТО (реализовано, PLAN-0116 ВЫПОЛНЕНО, QA-0099) | `D-252`, PLAN-0116 |
| ADR-0080 | [0080-lua-deferred-recovery.md](0080-lua-deferred-recovery.md) | Сессионные Lua-таймеры и хук предложений при восстановлении | ПРИНЯТО (реализовано, PLAN-0117 ВЫПОЛНЕНО, QA-0101) | `D-253`, PLAN-0117 |

## Правила

1. Новый ADR — новый номер `NNNN`; принятый не переписывается, замена —
   новый ADR + статус `ЗАМЕНЕНО`.
2. Каждый ADR содержит контекст, альтернативы, решение, последствия,
   архитектурные представления (логическое/процессное/данные/развёртывание),
   риски, пересмотр и ссылки.
3. Изменение границ/контрактов без ADR — находка ревью архитектуры.
4. Нормативные требования, вытекающие из ADR, оформляются в SPEC
   (`REQ/INV/AC`), а не в ADR.
5. `doc/ARCHITECTURE.md` — сводная архитектура/декомпозиция; ADR —
   история и обоснование решений.

## Ссылки

`doc/ARCHITECTURE.md`, `doc/SPEC/SPEC-A-architecture.md`,
`doc/ai/quality/DECISIONS.md`, `doc/ai/research/0002.analog-architectures.md`.
| ADR-0086 | [0086-index-analyzers.md](0086-index-analyzers.md) | Языковые анализаторы и результаты индекса | ПРИНЯТО | PLAN-0123 |
| ADR-0087 | [0087-index-snapshot.md](0087-index-snapshot.md) | Актуальность, стоимость и миграция индекса | ПРИНЯТО | PLAN-0123 |
| ADR-0088 | [0088-xlog.md](0088-xlog.md) | Единая настройка xlog | ПРОЕКТ | D-277, PLAN-0124 |
| ADR-0089 | [0089-enter-explicit-selection.md](0089-enter-explicit-selection.md) | Перенос выбранного стрелками значения в редактор | ПРОЕКТ | `D-285` (проект), PLAN-0125 |
| ADR-0090 | [0090-lua-index-language-analyzer-contract.md](0090-lua-index-language-analyzer-contract.md) | Единый контракт языковых Lua-анализаторов индекса (встроенные в `internal/ext-idx`, пользовательские из `~/.we/ext-idx`, приоритет пользователя и fallback на встроенный), отдельный от API обычных расширений | ПРИНЯТО | `D-289`, PLAN-0123 |
| ADR-0091 | [0091-voice-extension-local-helper.md](0091-voice-extension-local-helper.md) | Необязательное голосовое Lua-расширение с локальным помощником для Linux TUI | ПРИНЯТО для S0 по делегированию | `D-294`, PLAN-0122 |
| ADR-0092 | [0092-index-as-external-extension.md](0092-index-as-external-extension.md) | Индекс как внешние расширения-провайдеры: единый `idx` и тонкий фасад в ядре, реестр провайдеров (`provides.index`), структурированный контракт `build/query/status`, файловый брокер, приватная БД на провайдера и корень, Linux-first проверка и Lua-стенд с запасным Go-провайдером | ПРИНЯТО | `D-316`, PLAN-0127 |
| ADR-0095 | [ADR-0095: minillm](../../../minillm/doc/ai/adr/0095-minillm-local-llm.md) | Подпроект `minillm`: компактная локальная мини-LLM на CPU — pure-Go движок `golem` v0.58.2 (MIT), модель Qwen3-0.6B Q4_K_M GGUF (Apache-2.0, 396 705 472 байта, SHA-256), loopback OpenAI-совместимый API (`/v1/chat/completions`, `/v1/models`, `/healthz`), один слот генерации, лимиты 4 МиБ/1 МиБ, загрузка с проверкой размера и SHA-256 и атомарным `rename`, zero-config fallback в `we` (Ollama → llama.cpp → `we-minillm`, `WE_LOCAL_LLM`), только Linux (`GOOS=windows` падает в `golem`) | ПРИНЯТО (базовое ядро реализовано, PLAN-0128) | `D-311`, PLAN-0128, RS-0001 |
| ADR-0096 | [ADR-0096: minillm runtime pseudo-model](../../../minillm/doc/ai/adr/0096-minillm-runtime-pseudo-model.md) | Runtime-псевдомодель `we/minillm` (провайдер `we` только в памяти `config.RuntimeProviders`, имя `we` зарезервировано, вне `models.yaml` и списков моделей), доступность через пробу/запуск `we-minillm`, TUI `/minillm [on|status|off]`, CLI `we minillm [status]` и флаги `--minillm` у `run`/`tui`, алиас модели `minillm` в API `we-minillm`, `WE_LOCAL_LLM=off` отключает только авто-fallback, fallback регистрирует `we/minillm`, `make install` ставит `we-minillm` | ПРИНЯТО (реализовано, PLAN-0128) | `D-313`, PLAN-0128 |
| ADR-0097 | [ADR-0097: minillm compact profile and model catalog](../../../minillm/doc/ai/adr/0097-minillm-compact-profile-and-model-catalog.md) | Рабочий `we/minillm`: компактный профиль промпта по умолчанию (без `AGENTS.md`, каталога навыков и инструментов; `--full`/`--minillm-full` возвращает полный), окно контекста 16384 (`-c`/`--context`, `--minillm-context`, `context_window` в `/v1/models`), каталог Qwen3 0.6B/1.7B/4B (`we-minillm models`, `download -model`), загрузка весов только с согласия (y/n в первом запуске TUI и `/minillm`; `we run` не скачивает), переполнение контекста — 400 `context_length_exceeded` | ПРИНЯТО (реализовано, PLAN-0128 S10) | `D-314`, PLAN-0128 |
