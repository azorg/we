# Протокол e2e-матрицы `we` (реальный бинарь, вариант A)

| Поле | Значение |
|---|---|
| Файл | `doc/ai/qa/e2e-protocol.md` |
| Дата | 2026-12-19 |
| Ревизия | текущая `develop` после D-43..D-47 |
| Стенд | Linux, Go 1.27+, mock HTTP/SSE, tmux 3.5a (для TUI-кейса), python3 |
| Команда | `make e2e-matrix-check` / `go test ./e2e -count=1 -v` |
| Реестр | `doc/ai/qa/E2E-MATRIX.tsv` (`E2E-001..E2E-016`, дрейф-гейт ID↔тесты) |
| Артефакты | `build/e2e/report.json`, `build/e2e/E2E-NNN.json`, `build/e2e/E2E-015-tui/` |

## Покрытие первого среза

- CLI: `--version`, `-h`, `--help` на пустом HOME; `run` text/json/rpc;
  stdin/@file/system-prompt; ошибки и коды возврата; секреты не в stdout/
  stderr/логах.
- Провайдеры: Anthropic (SSE/JSON), OpenAI, Google, Ollama через
  `models.yaml`/`default-model`; HTTP 500 → JSON error event + exit 1.
- Сессии: JSONL save/show/fork/export HTML+JSONL/list; HTML экранирован.
- Права/безопасность: chat deny записи, `--full-access` с предупреждением;
  redaction outbound/inbound и маскированная сессия; trust ask/allow/reset
  для AGENTS.md и trust.yaml 0600.
- Расширения/агенты: MCP stdio tool call, ext new/lint/pack/install/list/
  test, субагент с ролью и отдельной моделью.
- TUI: tmux-харнесс `UI-001..UI-012` (12 проверок) как отдельный слой.
- Конфиг: 4 API × 16 моделей, theme round-trip, doctor без секретов.

## Результаты и остатки

- Первый срез: 16/16 PASS (TUI 15/15 PASS); артефакты в `build/e2e`.
- TUI-слой: 15/15 (`UI-001..UI-015`, включая `~`, тему `pi`, regular, undo, streaming/queue).
- Остатки: TUI approvals/очереди/стриминг через mock-LLM в e2e-матрице,
  retry/429/timeout, MCP HTTP/OAuth, реальные Go/Lua/Python runtime
  вызовы, regular TUI mode, живые smoke (SKIP с причиной).
