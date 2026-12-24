# Реестр происхождения и заимствований (`REQ-DOC-020`)

| Поле | Значение |
|---|---|
| Файл | `doc/ai/quality/PROVENANCE.md` |
| Дата | 2026-12-20 |
| Владелец | Автор (утверждение), AI (ведение) |
| Основание | `SPEC-U`, `SPEC-N` §3, `AGENTS.md` §6 |
| Проверка | ревью, `make check-external`, `make sast-gate` |

Правило: код `we` не копирует чужие исходники; внешние модули используются
только через `go.mod` и `pkg/EXTERNAL.md`. Аналоги (pi/opencode/codewhale)
используются как ориентиры поведения и паритета; заимствованные идеи
оформляются через `SPEC-U`/ADR с указанием источника, версии и ревизии.

## 1. Аналоги и внешние ориентиры

| Источник | Версия/ревизия | Лицензия | Использование в `we` | Заимствование кода |
|---|---|---|---|---|
| pi (`@earendil-works/pi-coding-agent`) | 1.10.0 (локальная установка `~/.pi/agent/install/releases/1.10.0`, проверено 2026-12-19) | в install `package.json` не указана; код не копировался | главный ориентир CLI/TUI/API/паритета, `SPEC-T`, research 0001/0005; локальное внешнее расширение `~/.pi/agent/extensions/web.ts` — ориентир поведения встроенного веб-поиска (`web_search`/`web_fetch`, `/web on|off`, ADR-0025) | нет (идеи/поведение, собственная Go-реализация) |
| pi-tui (`@earendil-works/pi-tui`, `dist/latex.js`, `components/markdown.js`) | 1.10.0 (локальная установка `~/.pi/agent/install/releases/1.10.0`, проверено 2026-12-22) | MIT (заголовок/атрибуция в `pkg/latex/doc.go`) | Unicode-рендерер LaTeX и семантика токенизатора math в markdown (`pkg/latex`, `pkg/markdown/math.go`), `OPEN-16` S2, `D-148`, план `0099` | да: порт с атрибуцией MIT (Copyright (c) pi authors), решение Автора `D-148`; исходники не копируются вне `pkg/latex` |
| `lovely-mermaid` (зависимость pi 1.10.0, `dist/index.js`, `src/**`) | 1.10.0 (пакет 0.3.3; локальная установка `~/.pi/agent/install/releases/1.10.0`, проверено 2026-12-22) | Apache-2.0 (Copyright 2023-2026 SpaceXAI, Copyright 2026 Alexey Zaytsev; атрибуция в `pkg/mermaid/doc.go`) | Unicode-рендерер Mermaid-диаграмм (9 семейств, canvas/layout/labels/width/source-box/class-style/ANSI) и интеграция `markdown.mermaid` (`pkg/mermaid`, `pkg/markdown/mermaid.go`, `internal/tui/mermaid.go`), `OPEN-16` S3, `D-148`, план `0099` | да: полный порт с атрибуцией Apache-2.0, решение Автора `D-148`; исходники не копируются вне `pkg/mermaid` |
| `ruhyphal` (`hyph_ru_RU.dic`, Debian `hyphen-ru` 20030310-1.2) | 20030310-1.2 (извлечён из `/usr/share/hyphen/hyph_ru_RU.dic`, проверено 2026-12-23) | LPPL-1.2 (Copyright 1999-2003 Alexander I. Lebedev; текст лицензии — `tools/hyphen/LICENSE`) | словарь переносов русского языка для сборки PDF (`tools/build_idea_pdf.py`, `tools/hyphen/hyph_ru_RU.dic`, `TD-013`, `D-177`) | да: данные без изменений, атрибуция и лицензия рядом (`tools/hyphen/README.md`) |
| opencode | v2.6.6 (бинарь, проверено 2026-12-20; исследование 0003 — v2.4.6) | в бинаре не зафиксирована; код не копировался | ориентир CLI/субкоманд/прав/расширений, `SPEC-C` §5; встроенные `websearch`/`webfetch` — ориентир ADR-0025 | нет |
| codewhale | 0.10.4 (48669ad108fa, локальный пакет) | MIT (`package.json`) | ориентир permission-mode/receipts/doctor/конфига | нет |
| `ai-rnd` | локальная установка (REGULATION/шаблоны) | внутренний каркас | регламент/планы/ADR/гейты | шаблоны/правила по `D-06` |
| `cnet` | локальный пилот (`pkg/xterm`, `internal/cmd`) | см. репозиторий cnet | идеи CLI-апплетов и терминального слоя (`D-13`, `D-14`) | нет; `internal/cliui` — самостоятельная stdlib-реализация |
| `cdialog` | локальный пилот | см. репозиторий cdialog | подход к PTY-тестам/матрице паритета | нет |
| `cterm` | модуль `github.com/azorg/cterm` v0.0.6 | MIT | `pkg/yconf` (конфиг/комментарии/миграция), темы-палитры как ориентир | модуль импортируется, не копируется |

## 2. Внешние Go-модули

Единственный источник истины по зависимостям — `pkg/EXTERNAL.md`;
дублирование версий здесь не допускается. Лицензии проверены в модульном
кэше:

| Модуль | Версия | Лицензия | Использование |
|---|---|---|---|
| `github.com/azorg/xlog` | v1.5.0 | MIT | логи (`internal/log`) |
| `github.com/azorg/cterm` | v0.0.6 | MIT | `pkg/yconf` (`internal/config`, `pkg/mcp`, `internal/cmd`) |
| `github.com/goccy/go-yaml` | v1.19.2 | MIT | YAML (`internal/config`, `internal/perm`, `pkg/ext`) |
| `go.yaml.in/yaml/v3` | v3.0.6 | MIT/Apache-2.0 (dual) | YAML-дерево (`internal/config/split.go`, `unknown.go`) |
| `gopkg.in/natefinch/lumberjack.v2` | v2.2.1 | MIT | косвенная ротация xlog |
| `github.com/yuin/gopher-lua` | v1.1.1 | MIT | Lua-рантайм (`pkg/ext`) |

## 3. Внутренние заимствования и стандарты

| Источник | Ревизия/дата | Использование |
|---|---|---|
| `IDEA.md`, `doc/SPEC/` | 0.0.1, 2026-12-19 | требования/AC |
| `doc/ai/adr/0001..0012` | 2026-12-19..20 | архитектурные решения |
| `doc/ai/research/0001..0005` | 2026-12-19..20 | анализ аналогов/TUI/безопасности |
| RFC 2119/8174, SemVer 2.0.0, Conventional Commits 1.0.0, MCP/OAuth 2.0, MIT, OWASP ASVS/SSDF | — | стандарты/ориентиры (`SPEC-U`) |

## 4. Правила обновления

1. Новый аналог/источник идей — добавить строку в §1 и ссылку в `SPEC-U`.
2. Новая внешняя зависимость — сначала `pkg/EXTERNAL.md` (решение Автора),
   затем `go.mod`; после `go mod tidy` проверить лицензию в модульном кэше.
3. Прямое копирование кода из аналога запрещено; при необходимости —
   отдельный ADR с лицензией/атрибуцией и ревью Автора.
4. Закрытые пилоты/внешние пути в реестре не упоминаются (`AGENTS.md` §0).
