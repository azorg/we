# Планы работ we

| Номер | Файл | Тема | Статус | Дата |
|---|---|---|---|---|
| 0001 | `0001.plan-first-spec.md` | Первая SPEC 0.0.1, анализ аналогов, архитектура/ADR | ВЫПОЛНЕНО | 2026-12-19 |
| 0002 | `0002.plan-multi-provider-models.md` | Мульти-провайдерная конфигурация и модели (WE-0008) | ВЫПОЛНЕНО | 2026-12-19 |
| 0003 | `0003.plan-cli-help-man.md` | Справка CLI (D-22) и man-страницы RU/EN (WE-0009) | ВЫПОЛНЕНО | 2026-12-19 |
| 0004 | `0004.plan-agent-security-permissions.md` | Ограничение прав агента, guardrails и единые разрешения (WE-0010) | ВЫПОЛНЕНО (MVP) | 2026-12-19 |
| 0005 | `0005.plan-sensitive-data-masking.md` | Маскирование/демаскирование чувствительных данных (WE-0011) | ВЫПОЛНЕНО (ядро) | 2026-12-19 |
| 0006 | `0006.plan-tui-first-slice.md` | Первый вертикальный срез TUI (WE-0007) | ВЫПОЛНЕНО (срез) | 2026-12-19 |
| 0007 | `0007.plan-yaml-default-configs.md` | YAML по умолчанию для всех файлов конфигурации (WE-0012) | ВЫПОЛНЕНО | 2026-12-19 |
| 0008 | `0008.plan-config-management-tui.md` | Управление конфигурацией CLI/TUI, go doc комментарии и темы (WE-0013) | В РАБОТЕ (срез) | 2026-12-19 |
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
| 0050 | `0050.plan-spec-traceability-gates.md` | Трассировка SPEC, доказательства, гейты и программа 0050–0057 (WE-0053) | ЧЕРНОВИК | 2026-12-19 |
| 0051 | `0051.plan-config-settings-i18n.md` | Полная конфигурация, `/settings`, i18n RU/EN и UX-приёмка (WE-0054) | В РАБОТЕ | 2026-12-19 |
| 0052 | `0052.plan-tui-engine-pi-parity.md` | Движок TUI pi, редактор/контент, селекторы, токены, UI-API (WE-0055) | В РАБОТЕ | 2026-12-19 |
| 0053 | `0053.plan-extensions-capabilities-mcp.md` | Расширения, capability-API, рантаймы, MCP, пилот (WE-0056) | В РАБОТЕ | 2026-12-19 |
| 0054 | `0054.plan-cli-surface.md` | Полная CLI-поверхность, вывод, man и `internal/cliui` (WE-0057) | В РАБОТЕ | 2026-12-19 |
| 0055 | `0055.plan-security-observability-nfr.md` | Безопасность, receipts/managed policy, наблюдаемость, NFR (WE-0058) | ЧЕРНОВИК | 2026-12-19 |
| 0056 | `0056.plan-subagents-sessions-compaction.md` | Субагенты/оркестрация, сессии, compaction и дерево (WE-0059) | ЧЕРНОВИК | 2026-12-19 |
| 0057 | `0057.plan-docs-ux-parity-release.md` | Документация RU/EN, UX, паритет, релиз 0.0.1 и ai-rnd (WE-0060) | ЧЕРНОВИК | 2026-12-19 |

Файлы 0016–0048 заведены в каталоге `doc/ai/plans/` (история — git и `AGENT-LOG.md`).
