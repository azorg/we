# Протокол NFR и ресурсов (`REQ-E-001/002/003/004`, `REQ-E-010`)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Ревизия | `develop` @ `be5ed8e` (измерения после `make build`) |
| Стенд | Linux amd64, Go 1.27+, `bin/we` статический (`CGO_ENABLED=0`), tmux 3.5a |
| Команда | `make build`, Python-замеры ниже, `make test-race`, `make tui-tmux-check` |
| Статус | PASS |

## Измерения

| Показатель | Бюджет (`SPEC-E`) | Измерено | Команда/метод |
|---|---|---|---|
| Холодный старт `we --version` | ≤ 150 мс | median 3.97 мс, p95 5.22 мс, max 6.15 мс (20 прогонов) | `time.perf_counter()` вокруг `bin/we --version` |
| Холодный старт `we --help` | ≤ 150 мс | median 4.08 мс, p95 4.43 мс, max 4.57 мс (20 прогонов) | `time.perf_counter()` вокруг `bin/we --help` |
| Размер статического бинаря Linux amd64 | ≤ 20 МБ | 12 546 208 байт (~12.0 МиБ) | `stat -c %s bin/we` |
| Запуск TUI до первого рендера | ≤ 500 мс | 28.3 мс (tmux 80x24, изолированный HOME) | опрос `tmux capture-pane` |
| Память TUI в простое | ≤ 100 МБ | VmRSS 17 508 kB (~17.1 МиБ) | `/proc/<pane_pid>/status` |
| Гонки | 0 | PASS все пакеты | `make test-race` (2026-12-20) |

## Функциональные проверки NFR

- **Таймауты/лимиты (`REQ-E-004`, `REQ-SEC-033/038`):** секция
  `limits.*` (bash timeout/output, read/grep caps, LLM/extension timeouts,
  session-max-tokens/cost/duration), ограниченный буфер вывода shell,
  отмена через context; тесты `internal/tools/limits_test.go`,
  `internal/core/limits_test.go`, `internal/cmd/limits_test.go`,
  `internal/cmd/subagent_runner_test.go`. Остаточные ограничения:
  process-group kill и memory/disk caps не реализованы (отмечено в
  `TRACE-MAP.tsv` как PARTIAL для соответствующих REQ).
- **Офлайн/локальные LLM (`REQ-E-012`):** `--offline` блокирует
  non-loopback HTTP в `internal/llm` (тест
  `TestDefaultHTTPClientOfflineBlocksRemoteAllowsLoopback`), локальный
  endpoint без токена поддержан (`ollama`).
- **Терминал/PTY (`REQ-E-011`):** `make tui-pty-check` PASS,
  `make cli-pty-check` PASS, `make tui-tmux-check` PASS (23 проверки,
  включая 40x10 и 80x24, resize, scrollbar, NO_COLOR/plain, курсор).
- **Кроссплатформенность (`REQ-E-010`):** `GOOS=linux GOARCH=arm64
  CGO_ENABLED=0 go build ./cmd/we` и `GOOS=windows GOARCH=amd64
  CGO_ENABLED=0 go build ./cmd/we` проверяются целью `make build-windows`
  / кросс-сборкой; `make windows-check` выполняет Wine smoke при наличии
  wine (иначе SKIP с причиной).

## Воспроизведение

```bash
make build
python3 - <<'PY'
import subprocess, time, statistics
ts=[]
for _ in range(20):
    t=time.perf_counter(); subprocess.run(['./bin/we','--version'],stdout=subprocess.DEVNULL); ts.append((time.perf_counter()-t)*1000)
print(statistics.median(ts))
PY
make test-race
make tui-pty-check cli-pty-check tui-tmux-check
```

## Остатки

Нет блокирующих для 0.0.1. Память/диск/число процессов как отдельные
конфигурируемые caps и kill process-group — в `REQ-SEC-033/038` (PARTIAL,
не входит в MUST-критерии выхода 0.0.1 без явного требования Автора).
