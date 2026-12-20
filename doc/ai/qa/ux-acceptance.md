# Протокол UX-приёмки (`AC-UX-001`, `REQ-UX-001`)

| Поле | Значение |
|---|---|
| Дата | 2026-12-20 |
| Ревизия | `develop` @ `be5ed8e` |
| Стенд | Linux, изолированный HOME, Go 1.27+, tmux 3.5a, mock HTTP |
| Статус | PASS (чек-лист заполнен; финальное утверждение — за Автором) |

## Чек-лист

| Пункт | Проверка | Результат |
|---|---|---|
| Установка копированием бинаря | `doc/ai/qa/zero-config.md`, `E2E-001` | PASS |
| `--version`/`--help` на пустом HOME | `bin/we --version`, `--help` | PASS (код 0) |
| Мастер первого запуска: облако + локально | `we config wizard` (local/ollama + cloud/openai-completions с `--api-key-stdin`), TUI `/wizard`; тесты `Test_Main_ConfigWizardModelsAndCRUD`, `TestTUIWizardAcceptsLastSelector` | PASS; credential не эхо/не в конфиге, `auth.yaml` 0600 |
| Базовый сценарий с mock-провайдером | `we -p hello --no-session` + mock; e2e `E2E-002..016` | PASS (16/16) |
| Переключение RU/EN | `we config set ui.lang ru` → `ru`; `/lang ru|en|auto`; `pkg/i18n` каталоги; `docs-i18n-check` | PASS; RU/EN руководства/man/extensions |
| Ошибки понятные и без секретов | `we run` при недоступном endpoint: код 1, сообщение с URL/причиной без ключей; `TestLogLevelFlagAndStructuredLogs`, `TestDiagBundleSanitized` | PASS |
| Доступность: клавиатура, контраст, узкий терминал | `make tui-tmux-check` UI-001..024 (80x24, 40x10, plain/NO_COLOR, контраст, курсор), `make tui-pty-check`, `/hotkeys` | PASS |
| Отсутствие платных/следящих барьеров | нет телеметрии/аккаунтов (`REQ-SEC-025`), MIT, офлайн-режим | PASS |
| Переносимые данные | JSONL-сессии, экспорт HTML/JSONL, конфиг YAML/JSON, `.we-pack` | PASS |
| Документация RU/EN | `README.md`/`README.en.md`, `doc/manual/guide.*`, `doc/manual/extensions.*`, `doc/man/we*.1`, `FEATURES.md/PDF` | PASS (`make docs-i18n-check`) |

## Команды

```bash
make check
make e2e-matrix-check
make tui-pty-check cli-pty-check tui-tmux-check
bash scripts/check-docs-i18n.sh --root .
```

## Остатки

- Экранные дикторы/изображения в терминале — по возможностям терминала
  (`OPEN-07`), явно зафиксировано в `SPEC-I`; клавиатурное управление,
  контраст и узкий терминал покрыты.
- Финальное утверждение приёмки — Автор (`REQ-ROLE-002`).
