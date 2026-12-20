# Протокол наблюдаемости и логирования (`REQ-OBS-001`, `REQ-E-040`)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Ревизия | `develop` после `feat(cmd): wire xlog logging and log-level` |
| Область | `internal/log`, `internal/cmd` (`run`, `tui`, `cmd`, `config`) |
| Статус | PASS (stderr-логи; файловая ротация не включена) |

## Проверяемые требования

- `we --version`/`-v` печатает версию, git hash и build time; молчаливый
  успех при ошибке запрещён (коды 0/1/2, диагностика в stderr).
- Структурированные логи — через `github.com/azorg/xlog` (формат
  `logfmt`, уровни `debug|info|warn|error`), только в переданный
  writer (`stderr`), без секретов/PII; stdout JSON/RPC и TUI не
  загрязняются.
- `--verbose` (глобально/`run`/`tui`), `--log-level` (глобально/`run`/`tui`),
  `WE_LOG_LEVEL` и `config.yaml: log-level` (валидация в
  `config.Validate`); `--verbose` включает `debug`.
- `we doctor [--json] [--probe-api] [--probe-mcp]` отдаёт состояние без
  секретов; `--offline` блокирует сетевые проверки.
- Телеметрии нет.

## Команды и результаты

| Проверка | Команда/тест | Результат |
|---|---|---|
| Версия/метаданные | `bin/we --version` | `we 0.0.1+... (build ...)` |
| xlog только в writer | `go test ./internal/log -run TestNewWritesOnlyToProvidedWriter` | PASS (stdout пуст) |
| Debug-логи `run` в stderr, JSON stdout чист | `TestLogLevelFlagAndStructuredLogs` | PASS (`level=DEBUG`, `run start/finish`, промпт/ключ не в логах) |
| Debug-логи `tui` line-mode | `TestTUIExecutorStructuredLogs` | PASS (`tui request`, `model=mock/m1`, промпт не в логах) |
| Неверный уровень | `we --log-level bogus ...`, `we config set log-level bogus` | код 2/1, понятная ошибка |
| Конфиг | `we config set log-level debug && we config get log-level` | `debug` |
| Doctor без секретов | `we doctor --json` | JSON без ключей; `--offline` пропускает probe |

## Остаток

Файловый sink и ротация (`xlog.Rotate`) не включены: логи пишутся только в
`stderr`; при добавлении файлового лога ротация настраивается через xlog
без изменения контракта.
