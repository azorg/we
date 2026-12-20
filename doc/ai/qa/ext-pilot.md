# Протокол пилота расширений (`REQ-TEST-005`, `AC-EXT-01`)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Ревизия | `develop` @ `17e8b5e` |
| Команда | `make build && bash scripts/ext-pilot.sh` (или `make ext-pilot-check`) |
| Стенд | Linux, Go 1.27+, python3, bubblewrap (`/usr/bin/bwrap`) |
| Документация | `doc/manual/extensions.ru.md`, `doc/manual/extensions.en.md` |
| Критерий | `we ext lint` + `we ext test` + загрузка/вызов инструмента (Lua/Go/Python — `we ext invoke`; prompt/skill — `ext list`; MCP — `mcp add/probe/call`) |
| Цель | ≥12 задач, ≥80% PASS |

## Результаты

| ID | Runtime | Язык | Задача | lint | test | load/invoke | Итог |
|---|---|---|---|---|---|---|---|
| EXT-01 | prompt | EN | Summarize the repository changes | ok | ok | ok | PASS |
| EXT-02 | prompt | RU | Кратко опиши изменения репозитория | ok | ok | ok | PASS |
| EXT-03 | skill | EN | Review a patch for security issues | ok | ok | ok | PASS |
| EXT-04 | skill | RU | Проверь патч на проблемы безопасности | ok | ok | ok | PASS |
| EXT-05 | lua | EN | Echo text through a sandboxed Lua tool | ok | ok | ok | PASS |
| EXT-06 | lua | RU | Верни текст через Lua-инструмент в песочнице | ok | ok | ok | PASS |
| EXT-07 | go | EN | Echo text through a Go JSON-RPC tool | ok | ok | ok | PASS |
| EXT-08 | go | RU | Верни текст через Go JSON-RPC инструмент | ok | ok | ok | PASS |
| EXT-09 | python | EN | Echo text through a Python sandboxed tool | ok | ok | ok | PASS |
| EXT-10 | python | RU | Верни текст через Python-инструмент в песочнице | ok | ok | ok | PASS |
| EXT-11 | mcp | EN | Call an MCP echo tool | ok | ok | ok | PASS |
| EXT-12 | mcp | RU | Вызови MCP-инструмент echo | ok | ok | ok | PASS |

Итог: **12/12 PASS (100%)**, цель ≥80% выполнена.

## Методика и артефакты

- Скрипт `scripts/ext-pilot.sh` создаёт изолированные `WE_AGENT_DIR`,
  `WE_SESSION_DIR`, `WE_AUDIT_DIR` и workspace во временном каталоге;
  секреты/ключи не используются.
- Каждая задача: `we ext new --runtime <rt>` → правка промпта/скила (RU/EN)
  → для Go `CGO_ENABLED=0 go build -o main main.go` → `we ext lint` →
  `we ext test`.
- Вызов/загрузка: Lua/Go/Python — `we ext invoke <dir> <name>_echo
  '{"text":"hi"}'` (проверяется ответ инструмента); prompt/skill —
  `we ext list --json` (расширение обнаружено); MCP — `we mcp add <name>
  --command python3 --arg <mock>` + `we mcp probe` + `we mcp call <name>
  echo '{"text":"hi"}'` (ответ `echo:hi`).
- Машиночитаемая диагностика: `we ext lint --json`, `we ext list --json`;
  ошибки пилота сохраняются в `$TMP/<task>.*.err` при `--keep`.

## Остатки

- Автоматическое создание расширения моделью «с одного промпта» с живой
  LLM-генерацией не входит в детерминированный прогон (требует внешнего
  провайдера/ключей); пилот проверяет поставляемую документацию, команды и
  все рантаймы на фиксированных задачах.
- Go-исходник требует явной сборки (`go build -o main main.go`); собранный
  `main` подхватывается автоматически при `entry: main.go`.
