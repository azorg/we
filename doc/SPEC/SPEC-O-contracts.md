# SPEC-O — Контракты, границы пакетов, зависимости

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-O-contracts.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |

## 1. Границы пакетов (целевые)

`cmd/we` → `internal/cmd`; `internal/tui`/`internal/cliui` → `internal/core`
(общие действия/события) + config/i18n; `internal/core` → `llm`/`tools`/
`ext`/`config`/`session`; `internal/llm` не зависит от UI; `internal/ext`
использует только capability/события и не импортирует `tui/cliui`;
`internal/tools` проверяет permissions; `internal/config` не хранит
секреты; `internal/secrets` — отдельно; `internal/diag` — read-only.

`REQ-CONTR-001 (MUST)` Нарушение направлений зависимостей/границ —
дефект; проверка `scripts/arch-check.sh` (`doc/ai/quality/ARCH-RULES.tsv`)
после появления кода; исключения — ADR/решение.

## 2. Версионирование контрактов

| Контракт | Версия/правило |
|---|---|
| CLI/подкоманды/флаги | матрица `SPEC-C/D`; обратная совместимость, изменения — через SPEC/ADR |
| JSONL-события (`json`/`rpc`) | поле `version`/`type`; новые поля аддитивно (`omitempty` осознанно) |
| Файл конфигурации YAML/JSON | `version`/миграции (yconf), сохранение комментариев/неизвестных ключей |
| Сессии JSONL | `version`/типы записей (`SPEC-B` §3), миграции/чтение старых |
| Манифест/пакет расширения | `api_version: "1"`; несовместимое — новая версия |
| Протокол Go/Python-рантайма | JSON-RPC 2.0 (`initialize/register/invoke/event/shutdown`), `api_version` |
| MCP | спецификация MCP, файл конфигурации mcp.yaml (JSON mcp.json — второй вариант; global/project) |
| Внешние модули | `pkg/EXTERNAL.md` — единственный реестр; версии в `go.mod` |

## 3. Внешние модули (минимальный набор по `D-12`/`D-13`)

`github.com/azorg/xlog` (логи), `github.com/azorg/cterm/pkg/{yconf,confdoc,
genconf}` (+ `goccy/go-yaml`, `go.yaml.in/yaml/v3`) — файл конфигурации,
`atomicwrite`/`duration`/`expandhome`/`flagoptional` — утилиты,
`github.com/yuin/gopher-lua` — Lua, `zombiezen.com/go/sqlite` (pure Go) —
изолированные SQLite Lua-расширений, `github.com/coder/websocket` —
WebSocket-клиент/сервер (RFC 6455), `github.com/clipperhouse/displaywidth`
и `uax14` — графемы и переносы, `golang.org/x/term`/`github.com/creack/pty` —
CLI/REPL/PTY-тесты. Локальные копии запрещены; Fyne/cgo не используются.

## 4. Контракты, не входящие в MVP

`serve`/HTTP API/web/desktop, ACP, machine/pair, sandbox ОС, SQLite-бэкенд
(OPEN-03), каталог/реестр расширений — `SPEC-I`; при добавлении — ADR +
требования SPEC.
