# Планы работ we

| Номер | Файл | Тема | Статус | Дата |
|---|---|---|---|---|
| 0001 | `0001.plan-first-spec.md` | Первая SPEC 0.0.1, анализ аналогов, архитектура/ADR | ВЫПОЛНЕНО | 2026-12-19 |
| 0002 | `0002.plan-multi-provider-models.md` | Мульти-провайдерная конфигурация и модели (WE-0008) | ВЫПОЛНЕНО | 2026-12-19 |
| 0003 | `0003.plan-cli-help-man.md` | Справка CLI (D-22) и man-страницы RU/EN (WE-0009) | ВЫПОЛНЕНО | 2026-12-19 |
| 0004 | `0004.plan-agent-security-permissions.md` | Ограничение прав агента, guardrails и единые разрешения (WE-0010) | ВЫПОЛНЕНО (MVP) | 2026-12-19 |
| 0005 | `0005.plan-sensitive-data-masking.md` | Маскирование/демаскирование чувствительных данных (WE-0011) | ВЫПОЛНЕНО (ядро + этап 2) | 2026-12-20 |
| 0006 | `0006.plan-tui-first-slice.md` | Первый вертикальный срез TUI (WE-0007) | ВЫПОЛНЕНО (срез) | 2026-12-19 |
| 0007 | `0007.plan-yaml-default-configs.md` | YAML по умолчанию для всех файлов конфигурации (WE-0012) | ВЫПОЛНЕНО | 2026-12-19 |
| 0008 | `0008.plan-config-management-tui.md` | Управление конфигурацией CLI/TUI, go doc комментарии и темы (WE-0013) | ВЫПОЛНЕНО (срез + остаток 0051/0052/0067/0073) | 2026-12-21 |
| 0009 | `0009.plan-session-doctor.md` | Сессии (`we session`) и диагностика (`we doctor`) (WE-0014) | ВЫПОЛНЕНО | 2026-12-19 |
| 0010 | `0010.plan-os-sandbox.md` | ОС-песочница Linux bubblewrap для shell (WE-0015) | ВЫПОЛНЕНО | 2026-12-19 |
| 0011 | `0011.plan-platform-windows.md` | Платформы: Linux/Windows(Wine smoke)/macOS(планы) (WE-0016) | ВЫПОЛНЕНО | 2026-12-19 |
| 0012 | `0012.plan-tui-parity-models-split.md` | Паритет TUI (ключи/меню/сессии/mouse) и models.yaml (WE-0017) | ВЫПОЛНЕНО (срез) | 2026-12-19 |
| 0013 | `0013.plan-pkg-markdown-diff.md` | Публичные пакеты markdown/diff и рендер в TUI (WE-0018) | ВЫПОЛНЕНО | 2026-12-19 |
| 0014 | `0014.plan-mcp-config.md` | Пакет pkg/mcp и CLI we mcp (WE-0019) | ВЫПОЛНЕНО (конфиг) | 2026-12-19 |
| 0015 | `0015.plan-parity-matrix-gate.md` | Матрица и гейт паритета make parity (WE-0002) | ВЫПОЛНЕНО (начальный) | 2026-12-19 |

Правила: один план — один файл `NNNN.plan-<тема>.md`, находки —
`NNNN.findings.md`; `NNNN` не переиспользуется; нормативные требования —
только в `doc/SPEC/`; архитектурные решения — в `doc/ai/adr/`.
| 0050 | `0050.plan-spec-traceability-gates.md` | Трассировка SPEC, доказательства, гейты и программа 0050–0057 (WE-0053) | ВЫПОЛНЕНО | 2026-12-20 |
| 0051 | `0051.plan-config-settings-i18n.md` | Полная конфигурация, `/settings`, i18n RU/EN и UX-приёмка (WE-0054) | ВЫПОЛНЕНО | 2026-12-20 |
| 0052 | `0052.plan-tui-engine-pi-parity.md` | Движок TUI pi, редактор/контент, селекторы, токены, UI-API (WE-0055) | ВЫПОЛНЕНО | 2026-12-20 |
| 0053 | `0053.plan-extensions-capabilities-mcp.md` | Расширения, capability-API, рантаймы, MCP, пилот (WE-0056) | ВЫПОЛНЕНО | 2026-12-20 |
| 0054 | `0054.plan-cli-surface.md` | Полная CLI-поверхность, вывод, man и `internal/cliui` (WE-0057) | ВЫПОЛНЕНО | 2026-12-20 |
| 0055 | `0055.plan-security-observability-nfr.md` | Безопасность, receipts/managed policy, наблюдаемость, NFR (WE-0058) | ВЫПОЛНЕНО (OPEN-01/14 и vault — SPEC-I/D-25) | 2026-12-21 |
| 0056 | `0056.plan-subagents-sessions-compaction.md` | Субагенты/оркестрация, сессии, compaction и дерево (WE-0059) | ВЫПОЛНЕНО (OPEN-12 — SPEC-I, D-50) | 2026-12-21 |
| 0057 | `0057.plan-docs-ux-parity-release.md` | Документация RU/EN, UX, паритет, релиз 0.0.1 и ai-rnd (WE-0060) | ВЫПОЛНЕНО | 2026-12-20 |
| 0060 | `0060.plan-corridor-testing-0.0.1.md` | Автоматический коридорный прогон развёртывания 0.0.1 (WE-0063) | ВЫПОЛНЕНО (автопрогон PASS, QA-0016) | 2026-12-21 |
| 0061 | `0061.plan-model-cost-energy.md` | Тарифы моделей, энергия локальных LLM и калибровка (WE-0064) | ВЫПОЛНЕНО (ADR-0014 подтверждено Автором) | 2026-12-20 |
| 0062 | `0062.plan-glossary-ru-en.md` | Глоссарий RU/EN, запрет жаргонизмов и контроль качества (WE-0065) | ВЫПОЛНЕНО | 2026-12-20 |
| 0063 | `0063.plan-permission-directives.md` | Короткие директивы прав `read-all`/`all` (WE-0066) | ВЫПОЛНЕНО | 2026-12-20 |
| 0064 | `0064.plan-setup-area-wizard.md` | Интерактивный `/config` по областям, мастер и `/config keys` (WE-0067) | ВЫПОЛНЕНО | 2026-12-20 |
| 0065 | `0065.plan-config-interactive-cli.md` | Интерактивный CLI управления конфигурацией на общем движке (WE-0068) | ВЫПОЛНЕНО | 2026-12-20 |
| 0066 | `0066.plan-config-cli-tui-test-automation.md` | Полная автоматизация тестирования управления конфигурацией TUI/CLI, автодополнения, fuzz и вывода/подсказок (WE-0069) | ВЫПОЛНЕНО | 2026-12-20 |
| 0067 | `0067.plan-config-schema-unified-commands.md` | Единый `config` по схеме файлов, один путь на настройку и паритет CLI/TUI (WE-0070) | ВЫПОЛНЕНО | 2026-12-21 |
| 0068 | `0068.plan-config-lock-directory.md` | Файлы блокировки конфигурации в отдельном каталоге `lock/` (WE-0071) | ВЫПОЛНЕНО | 2026-12-20 |
| 0069 | `0069.plan-http-socks5-proxy.md` | HTTP/SOCKS5 прокси глобально, для провайдера и модели (WE-0072) | ВЫПОЛНЕНО | 2026-12-20 |
| 0071 | `0071.plan-tui-status-footer.md` | Строки футера в работе/вводе и `cost:` после `model:` при `Working` (WE-0074) | ВЫПОЛНЕНО | 2026-12-20 |
| 0072 | `0072.plan-subagent-observation-tabs.md` | Наблюдение за субагентами в TUI: события, бейдж `sub:`, полоса вкладок, пикер, read-only вкладка и футер наблюдения (WE-0075) | ВЫПОЛНЕНО | 2026-12-21 |
| 0073 | `0073.plan-catchup-spec-gaps.md` | Догонный план закрытия пробелов SPEC 0.0.1 по аудиту 0072 (WE-0075) | ВЫПОЛНЕНО | 2026-12-21 |
| 0074 | `0074.plan-core-textual-toolcall.md` | Восстановление текстовых tool-call конвертов и запрет тихой остановки (WE-0076) | ВЫПОЛНЕНО | 2026-12-21 |
| 0075 | `0075.plan-firefox-mcp.md` | Firefox MCP-расширение: встроенный сервер WebDriver BiDi, `runtime: mcp`, инструменты `browser_*` (WE-0077) | ВЫПОЛНЕНО (встроенный сервер заменён D-111/PLAN-0076) | 2026-12-21 |
| 0076 | `0076.plan-external-mcp-firefox.md` | Внешние MCP-расширения без модификации `we` (пример Firefox): отключение встроенного сервера, внешний `we-mcp-firefox`, пакет расширения (WE-0078) | ВЫПОЛНЕНО | 2026-12-21 |
| 0077 | `0077.plan-config-branch-implicit.md` | Неявная ветка `config` в дереве `we config`/`/config`: `/config redaction ...` вместо `/config config redaction ...` (WE-0079) | ВЫПОЛНЕНО | 2026-12-21 |
| 0078 | `0078.plan-subagent-prompt-view.md` | Промпт задания субагента в наблюдении (`expand`/`prompt`/`hide`) и закрытие завершённых вкладок (`Alt+W`) (WE-0080) | ВЫПОЛНЕНО | 2026-12-21 |
| 0079 | `0079.plan-textual-toolcall-class.md` | Текстовые tool-call конверты: устранение класса (повтор 0041/0044/0049) — нормализация на границе `internal/llm`, fail-loud, корпус/матрица/гейты (WE-0081) | ВЫПОЛНЕНО | 2026-12-21 |
| 0080 | `0080.plan-extensions-mcp-guide.md` | Руководство автора расширений и API MCP в документации: раздел в manual, отдельное руководство (внешний MCP-процесс и Lua), PDF рядом с manual (WE-0082) | ВЫПОЛНЕНО | 2026-12-21 |
| 0081 | `0081.plan-redaction-ask-policy.md` | Политика redaction ASK: безопасные кандидаты, меню `m/a/d` + области, `maskAll`/`sendAll`, контракт placeholder-ов, SPEC/ADR-0030 (WE-0083) | ВЫПОЛНЕНО | 2026-12-21 |
| 0082 | `0082.plan-external-mcp-chromium-parity.md` | Второе браузерное MCP-расширение Chromium (CDP) и общий `pkg/mcpbrowser`, условный паритет с Firefox (WE-0084) | ВЫПОЛНЕНО | 2026-12-21 |
| 0083 | `0083.plan-tui-discoverability.md` | Интерактивная обнаруживаемость TUI: «знаю только `/` + TAB», меню ведёт к допустимым значениям; BUG-0053 исправлен, остаток `DISC-12..17` (WE-0086) | ВЫПОЛНЕНО | 2026-12-21 |
| 0084 | `0084.plan-agent-run-controller.md` | Устранение класса «агент остановился»: мягкий `max-steps` checkpoint, `Outcome`/`FinishReason`, `run-outcome`, ресурсные бюджеты и события (WE-0087) | ВЫПОЛНЕНО | 2026-12-21 |
| 0085 | `0085.plan-top-level-config-commands.md` | Команды верхнего уровня по файлам конфигурации (`config|models|permissions|redaction|trust|auth|mcp|keys`), пути без префикса, legacy-формы с подсказкой (ADR-0034, `D-122`) | ВЫПОЛНЕНО | 2026-12-26 |
| 0086 | `0086.plan-transcript-output.md` | Упорядоченный типизированный вывод TUI: элементы транскрипта, thinking/`Ctrl+T`, per-tool рендерер, `Assistant:` только финал, append-only `regular`, политика `output.*` (WE-0088) | ВЫПОЛНЕНО | 2026-12-21 |
| 0087 | `0087.plan-agent-benchmark-protocol.md` | Бенчмарк-протокол агентов `we`/`pi`/`opencode`/`codewhale`: 5 задач трёх уровней, харнесс с прокси-счётчиком, серии `main` (60 прогонов) и `redaction` (45 прогонов), протокол `qa/0043` (WE-0096) | ВЫПОЛНЕНО | 2026-12-22 |
| 0088 | `0088.plan-workspace-index.md` | Индекс рабочего пространства в `we` (`internal/idx`, `we idx`, инструмент `idx`, `we idx mcp`), вывод пилотов из локальных индексаторов, статические карты — во все пилоты (WE-0092) | ВЫПОЛНЕНО (`we`; A/B агента `we` — `QA-0055` §9, пилоты P2…P5 — инструкции `TD-019`) | 2026-12-22 |
| 0089 | `0089.plan-index-other-agents.md` | Доступ opencode/pi/codewhale к индексу `we`: MCP-мост `we idx mcp`, CLI-baseline, инструкция «Навигация», документация RU/EN и замеры adoption (WE-0093) | ВЫПОЛНЕНО (`we` 2026-12-22: S0–S5; протокол `qa/0057`; замер A/B — n=1, расширение — в остатках) | 2026-12-22 |
| 0090 | `0090.plan-config-option-accessibility.md` | Полная достижимость опций конфигурации через команды CLI и TUI (`INV-CFG-002`): аудит всех 267 листьев + `redaction.yaml` + проектных аналогов; вложенные/шаблонные пути, автодополнение без тупиков, `--path`/`--scope project`, гейт покрытия листьев (WE-0094; решения `D-130`) | ВЫПОЛНЕНО | 2026-12-22 |

| 0091 | `0091.plan-subagent-ext-events-beep.md` | Хуки расширений `subagent_start`/`subagent_end` и короткий «пип» расширения `beep` при завершении субагента (WE-0095; решение `D-131`) | ВЫПОЛНЕНО | 2026-12-22 |
| 0092 | `0092.plan-main-prompt-panel.md` | Панель промптов сессии на вкладке main (`expand`/`hide`, `Alt+Down`/клик), подсказка `Alt+Down` на линиях `expand`/`hide`, единый компонент панели промптов main и вкладок субагентов (WE-0097; решения `D-139`, ADR-0041) | ВЫПОЛНЕНО | 2026-12-22 |
| 0093 | `0093.plan-prompt-panel-scroll.md` | Уточнение панели промптов: подсказка `expand  Alt+Down` на main только пока агент работает (в обычном режиме — «пасхальное яйцо»), прокрутка окна промптов во всех режимах (по умолчанию — начало чата), нумерация `--- N ---` при >1 промптах (WE-0098; решение `D-140`, ADR-0041 §9) | ВЫПОЛНЕНО | 2026-12-22 |
| 0094 | `0094.plan-prompt-panel-scrollbar.md` | Полоса прокрутки панели промптов (`│`/`┃`, геометрия `REQ-TUI-041`) только если не все сообщения помещаются в окно; подтверждение прокрутки колесом и `Ctrl+Up/Down` (WE-0099; решение `D-141`, ADR-0041 §10) | ВЫПОЛНЕНО | 2026-12-22 |
| 0095 | `0095.plan-prompt-panel-dynamic-hint.md` | Подсказка на линиях `hide`/`expand` панели промптов — фактически назначенная комбинация `app.subagent.prompt` (формат `Alt+Down`/`Alt+G`, несколько через `/`, отключено — без подсказки); `hide` показывает подсказку всегда (WE-0100; решение `D-142`, ADR-0041 §11) | ВЫПОЛНЕНО | 2026-12-22 |
| 0096 | `0096.plan-terminal-stand-checks.md` | Стендовые проверки терминальных возможностей TUI и производительности длинных сессий (TD-027): аудит inline-изображений/LaTeX/Mermaid/OAuth/extension-UI/Windows-WSL/медленных линий, замеры 5–20 тыс. строк, PTY slow-reader, tmux `UI-079..UI-081`, кросс-сборка Windows, недостижимое — `D-143`/`OPEN-16` (WE-0101) | ВЫПОЛНЕНО | 2026-12-22 |

| 0097 | `0097.plan-tls-insecure.md` | Явное отключение проверки TLS для шлюза с самоподписанным сертификатом: булев `tls-insecure` у провайдера и модели (`models.yaml`), дизъюнкция уровней, только LLM-транспорт, `warn`/`we doctor`, CLI/TUI/мастер (WE-0103; решение `D-145`, ADR-0042) | ВЫПОЛНЕНО | 2026-12-22 |
| 0098 | `0098.plan-format-preserving-redaction.md` | Формат-сохраняющая маскировка redaction (обезличивание), публичная библиотека `pkg/redact` (`detect`/`transform`/`dict`), шаблонная библиотека (сложное выражение + capture + правило замены, YAML основной/JSON резервный/TXT, zero-config без словарей), контрольные суммы, default surrogate, интеграция в `we`, `we redaction templates` (WE-0104; `D-146`, `D-151`, ADR-0043/0045 — ПРИНЯТО) | ВЫПОЛНЕНО (S0–S3 + guard ADR-0049; вопрос 4.4 решён) | 2026-12-22 |
| 0099 | `0099.plan-open16-terminal-rich.md` | Терминальные rich-возможности TUI: inline-изображения Kitty/iTerm2 (S1), Unicode-рендер LaTeX (S2), порт `lovely-mermaid` в `pkg/mermaid` (S3) — закрытие `OPEN-16` в 0.0.1 (WE-0105; `D-148`) | ВЫПОЛНЕНО (S1–S3) | 2026-12-22 |
| 0100 | `0100.plan-native-clipboard.md` | Буфер обмена без обязательных утилит (D-149) | РЕАЛИЗОВАН (DB-04) | 2026-12-22 |
| 0101 | [0101.plan-lua-api.md](0101.plan-lua-api.md) | Lua API, todo и plan-mode (D-157) | ВЫПОЛНЕНО (этапы 1–2; этап 3 — ROADMAP; Автор 2026-12-26) | 2026-12-22 |
| 0102 | [0102.plan-textwidth.md](0102.plan-textwidth.md) | Геометрия терминала, ADR-0050 | РЕАЛИЗОВАН, проверка 0068 | 2026-12-22 |

| 0109 | [PLAN-0109: redact CLI](../../../redact/doc/ai/plans/0109.plan-redact-cli.md) | Подпроект `redact`: обратимый CLI-фильтр `mask`/`restore`, опция `--render`, человекочитаемый YAML-словарь (JSON запасной; без шифрования), zero-config `we-embedded`, man RU/EN и справка как в `we`, страновые шаблоны + VIN/SERIAL/PKI/SSH/`login@host`, консервативность (100 % — inline-маркер), полноценные тесты и широкий синтетический корпус документов (`INV-REDACT-001/002`, `REQ-REDACT-001..092`, `AC-REDACT-01..08`, ADR-0071, `D-217`) | ВЫПОЛНЕНО (базовое ядро; остаток — расширенные страновые пакеты) | 2026-12-23 |

Файлы 0016–0048 заведены в каталоге `doc/ai/plans/` (история — git и `AGENT-LOG.md`).
| 0103 | `0103.plan-redaction-templates-settings-file.md` | Файл шаблонов redaction в каталоге настроек: копия embedded, редактор, embedded fallback, исключение `INV-CFG-002` (WE-0106; ADR-0051, `D-165`) | ВЫПОЛНЕНО | 2026-12-23 |
| 0104 | `0104.plan-system-prompt.md` | Системный промпт — секции `# Tools`, `# Model`, `# Environment`; гибридная разметка и санитизация (`REQ-PRM-001`, `AC-PRM-01`, ADR-0055, `D-171`) | ВЫПОЛНЕНО (ADR-0055 утверждено Автором 2026-12-26) | 2026-12-23 |
| 0105 | [0105.plan-lua-sqlite.md](0105.plan-lua-sqlite.md) | SQLite для Lua-расширений: изолированные базы, квота, authorizer, FTS5 (`REQ-EXT-062`, `AC-EXT-14`, ADR-0059, `D-185`) | ВЫПОЛНЕНО | 2026-12-23 |
| 0106 | [0106.plan-tui-cd-command.md](0106.plan-tui-cd-command.md) | Команда `/cd` в TUI, `TAB` по каталогам и `~`, CLI-паритет `-C`/`--workdir` (`REQ-TUI-044`, `REQ-CLI-007`, `AC-TUI-05`, ADR-0070, `D-206`) | ВЫПОЛНЕНО | 2026-12-23 |
| 0107 | [0107.plan-redaction-demo-report.md](0107.plan-redaction-demo-report.md) | Проверяемый отчёт о состоянии шаблонов redaction и подстановках по умолчанию (RU/EN Markdown + PDF по `make docs`), примеры в `FEATURES.md`/`FEATURES.pdf` (`REQ-SEC-056`) | ВЫПОЛНЕНО | 2026-12-23 |
| 0108 | [0108.plan-asis-inline-marker.md](0108.plan-asis-inline-marker.md) | Обратный inline-маркер `#as-is[...]`: отключение redaction для вхождения, `pkg/redact`/`core`/CLI/TUI, документация RU/EN (`REQ-SEC-057`, QA-0076) | ВЫПОЛНЕНО | 2026-12-23 |
| 0110 | [0110.plan-test-coverage-gate.md](0110.plan-test-coverage-gate.md) | Жёсткий минимум покрытия тестами ≥80% на Go-пакет, явные требования к ветвям и контролю результатов, гейт `make coverage-check` с ratchet-baseline; `TD-030` закрыт — все 50 пакетов ≥80% (`REQ-TEST-011`, `D-218`) | ВЫПОЛНЕНО | 2026-12-24 |
| 0111 | [0111.plan-embedded-handbook.md](0111.plan-embedded-handbook.md) | Встроенный двуязычный справочник `we handbook` (ADR-0072, `D-224`..`D-227`): слой 1 тем + референс + тема «Термины», слой 2 полных руководств как есть, CLI `we handbook`, TUI `/handbook` (модальный пейджер в стиле `less`), доступ LLM только по запросу, гейт `handbook-check` (`REQ-CLI-008`, `REQ-DOC-035..037`, `REQ-TUI-046`, `REQ-TOOL-005`, `AC-DOC-08`, `AC-TUI-07`, `AC-TOOL-002`) | ВЫПОЛНЕНО (S0–S9; QA-0081) | 2026-12-24 |
| 0112 | [0112.plan-redaction-ask-value-replacement.md](0112.plan-redaction-ask-value-replacement.md) | Диалог redaction approval в TUI/CLI/RPC: пары «значение → подстановка» без `***`, точная подстановка активного стиля, понятные действия `m`/`a`/`d`, RPC `replacements` (`REQ-SEC-050/051`, `AC-SEC-05/06`, ADR-0074, `D-233`) | ВЫПОЛНЕНО | 2026-12-24 |
| 0113 | [0113.plan-transcript-images.md](0113.plan-transcript-images.md) | Изображения в транскрипте: активная проба Kitty graphics (cterm и др.), markdown-изображения `![alt](src)` (локальные файлы, `file://`, `data:`-URI), текстовая деградация без графики/без OSC, ответ cterm на `CSI 16 t` (`REQ-TUI-011`, `REQ-TUI-017`, `SPEC-T` §5.12а, cterm `REQ-IMG-003`, `D-234`) | ВЫПОЛНЕНО (S0–S6) | 2026-12-24 |
| 0114 | [0114.plan-zero-trust.md](0114.plan-zero-trust.md) | Внедрение рамки zero-trust и матрицы границ (`SPEC-F` §1.1, `REQ-SEC-058`, `AC-SEC-07`), обновление чек-листа/скилов/гейта, сверка стандартов `ai-rnd` и актуализация `doc/SECURITY.md` (`D-246`) | ВЫПОЛНЕНО | 2026-12-24 |
| 0115 | [0115.plan-ai-rnd-standards-remaining.md](0115.plan-ai-rnd-standards-remaining.md) | Остаточные стандарты `ai-rnd`: `NORM-MAP.tsv`/гейт, SBOM, чек-лист агентских изменений, реестр ИИ-инструментов `SPEC-R` §8, известные регрессии, проверка записи ревью, AI-review-чек-лист, скил `full-project-audit`, процессы/0020 (`D-247`) | ВЫПОЛНЕНО | 2026-12-24 |
| 0116 | [0116.plan-provider-auto-resume.md](0116.plan-provider-auto-resume.md) | Встроенное автовозобновление запроса к провайдеру (`D-252`, ADR-0079) | ВЫПОЛНЕНО; [QA-0099](../qa/0099.provider-auto-resume-acceptance.md) | 2026-12-26 |
| 0117 | [0117.plan-lua-deferred-recovery.md](0117.plan-lua-deferred-recovery.md) | Сессионные Lua-таймеры и предложения при восстановлении (`D-253`, ADR-0080) | ВЫПОЛНЕНО; [QA-0101](../qa/0101.lua-deferred-recovery-acceptance.md) | 2026-12-26 |
| 0118 | [0118.plan-session-html-interchange.md](0118.plan-session-html-interchange.md) | HTML-обмен сессиями: скрытый канонический payload, устойчивый импорт, без новых команд (`REQ-SES-003`, `AC-SES-001`, `D-258`) | ВЫПОЛНЕНО | 2026-12-26 |
| 0119 | [0119.plan-agents-md-init.md](0119.plan-agents-md-init.md) | Команда инициализации проектных инструкций: CLI `we init` и TUI `/init` — создание `AGENTS.md` с подтверждением и перечитыванием контекста без ослабления защиты `REQ-SEC-030` (`D-261`, ADR-0083, RS-0034) | ВЫПОЛНЕНО; [QA-0104](../qa/0104.agents-md-init.md) | 2026-12-26 |
| 0120 | [0120.plan-tool-error-recovery.md](0120.plan-tool-error-recovery.md) | Доработки по RS-0035: контекстный shell guard для литералов/heredoc и шаблонов `grep`/`rg`, progress guard повторяющегося класса отказа/цикла, подсказки системного промпта и сообщений, контракт redaction, handbook/расширения; SPEC `REQ-SEC-032/038/047`, `SPEC-D` §5.11 | ВЫПОЛНЕНО | 2026-12-26 |
| 0121 | [0121.plan-windows-native.md](0121.plan-windows-native.md) | Нативная поддержка Windows (ADR-0084), приёмка отложена | В РАБОТЕ | 2026-12-26 |
| 0122 | [0122.plan-voice.md](0122.plan-voice.md) | BL-0005: Lua API, захват, распознавание RU/EN, синтез и воспроизведение, голосовое расширение (`D-292`–`D-294`, ADR-0091) | В РАБОТЕ — C/D закрыты, S0–S4 реализованы и проверены автоматически (V1–V9), S5/живые устройства ожидают (QA-0113) | 2026-12-30 |
| 0123 | [0123.plan-polyglot-index.md](0123.plan-polyglot-index.md) | BL-0007: индекс 10 языков и Markdown, исследования, ADR, миграция и приёмка | ВЫПОЛНЕНО | 2026-12-29 |
| 0124 | [0124.plan-xlog.md](0124.plan-xlog.md) | ADR-0088: единая настройка xlog | ВЫПОЛНЕНО | 2026-12-28 |
| 0125 | [0125.plan-tui-completion-preview.md](0125.plan-tui-completion-preview.md) | ОТМЕНЕНО 2026-12-30: перенос выбранного стрелками значения в область ввода (`ADR-0089` ПРОЕКТ, `D-285` проект) Автор решил не реализовывать | ОТМЕНЕНО | 2026-12-29 |
| 0126 | [0126.plan-lua-index-language-analyzer.md](0126.plan-lua-index-language-analyzer.md) | ОТОЗВАНО 2026-12-29; содержание перенесено в PLAN-0123 §11 и ADR-0090 | ОТОЗВАНО | 2026-12-29 |
| 0127 | [0127.plan-index-linux-external.md](0127.plan-index-linux-external.md) | RS-0063: работоспособность на Linux, проверка пользы и при сохранении — внешний поиск для всех языков | В РАБОТЕ (§2.1, QA-0112) | 2026-12-29 |
| 0128 | [PLAN-0128: minillm](../../../minillm/doc/ai/plans/0128.plan-minillm.md) | Подпроект `minillm`: компактная локальная мини-LLM на CPU (модуль `minillm/` `github.com/azorg/we-minillm`, бинарник `we-minillm`), pure-Go движок `golem`, модель Qwen3-0.6B Q4_K_M (Apache-2.0), загрузка с проверкой размера/SHA-256, loopback OpenAI-совместимый API с одним слотом генерации, zero-config подключение в `we` (`WE_LOCAL_LLM`), только Linux (`REQ-MINILLM-001..062`, `INV-MINILLM-001..004`, `AC-MINILLM-01..08`, ADR-0095, `D-311`) | В РАБОТЕ (S0–S3, S5; S4 тесты модуля и S6 живой прогон открыты) | 2026-12-30 |
