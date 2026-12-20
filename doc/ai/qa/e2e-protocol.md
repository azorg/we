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

- Актуальный прогон 2026-12-20 (`make e2e-matrix-check`): 16/16 PASS,
  0 FAIL, 0 SKIP; `build/e2e/report.json` (`passed=16`).
- TUI-слой: `UI-001..UI-024` (23 проверки) в `make tui-tmux-check`, включая
  `~`, тему `pi`, regular, undo, streaming/queue, scrollbar modes, 40x10,
  команды/help/completion, `@` attachments.
- Исправлено в Makefile: `WE_E2E_BIN`/`WE_E2E_OUT` передаются абсолютными
  путями (`$(CURDIR)/...`), иначе `go test ./e2e` искал `e2e/bin/we`.
- Остатки: живые smoke облачных провайдеров (по наличию ключей, SKIP с
  причиной); детерминированная матрица покрывает mock HTTP/SSE/MCP/TUI.
