# SPEC-U — Источники и нормативные ссылки

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-U-normative-refs.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | DRAFT |

## 1. Аналоги и документация (доступ 2026-12-19)

| Источник | Версия/URL | Использование |
|---|---|---|
| pi (установленный пакет) | 1.10.0, `@earendil-works/pi-coding-agent`, docs/ (49 md) | главный ориентир CLI/TUI/API, паритет |
| pi docs web | `https://docs.pi.dev/`, `/cli`, `/slash-commands`, `/keybindings`, `/settings`, `/extensions`, `/mcp`, `/rpc`, `/sdk` | сверка/ссылки |
| opencode (исполняемый файл/help) | v2.4.6 | CLI/субкоманды/фичи (что берём) |
| opencode docs web | `https://opencode.ai/docs/`, `/docs/cli/`, `/docs/agents/`, `/docs/permissions/`, `/docs/plugins/`, `/docs/config/` | сверка/ссылки |
| codewhale (пакет/исполняемый файл) | 0.10.4 | permission-mode/receipts/doctor/файл конфигурации |
| codewhale README | `https://github.com/codewhale-hq/Codewhale` (raw README) | обзор возможностей |
| `ai-rnd` | установленный локально (REGULATION/шаблоны) | регламент/каркас/ADR/планы |
| `xlog` | `github.com/azorg/xlog` v1.5.0 | штатный логгер (`D-12`) |
| `cterm` | `github.com/azorg/cterm` (`pkg/yconf`, `confdoc`, `genconf`, `atomicwrite`, `duration`, `expandhome`, `flagoptional`, `pkg/vt` кандидат) | файл конфигурации/утилиты (`D-12`) |
| `cnet` | `pkg/xterm`, `internal/cmd` (CLI-апплеты) | CLI/REPL-слой и диспетчер (`D-13`, `D-14`) |
| `cdialog` | `github.com/azorg/cdialog` | PTY-тесты/матрица паритета (подход) |

## 2. Стандарты

RFC 2119/8174 (термины MUST/SHOULD/MAY), SemVer 2.0.0, Conventional
Commits 1.0.0, MCP (спецификация; версия по мере подключения), OAuth 2.0
(провайдеры/MCP), MIT License; OWASP ASVS/SSDF — ориентир.

## 3. Внутренние источники

`IDEA.md`, `doc/SPEC/SPEC.md` + приложения A–U, `doc/ARCHITECTURE.md`,
`doc/ai/adr/0001..0006`, `doc/ai/research/0001..0002`,
`doc/ai/plans/0001.*`, `doc/ai/quality/DECISIONS.md` (`D-01..D-18`),
`pkg/EXTERNAL.md`.

## 4. Правила

Ссылки проверяются `make check` (относительные) и ревью (внешние);
версии/даты фиксируются; закрытые пилоты и внешние пути не упоминаются;
новые источники — через этот файл/ADR.
