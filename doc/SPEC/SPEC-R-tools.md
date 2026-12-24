# SPEC-R — Инструменты, сборка, окружение

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-R-tools.md` |
| Версия | 0.0.1 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |

## 1. Тулчейн

| Инструмент | Версия/назначение | Обязательность |
|---|---|---|
| Go | 1.27+ (сборка, тесты) | обязателен |
| make | цели/гейты | обязателен |
| git | версии/ветки/хуки | обязателен |
| bash | скрипты/гейты (Linux; Windows — WSL/Git Bash) | обязателен |
| wine | дымовые тесты Windows-сборки ТОЛЬКО явной целью `make wine-smoke` (по умолчанию выключены; нет wine — SKIP); `make check`/`go test` wine не запускают | опционален |
| python3 | вспомогательные проверки/локализация/pdf | для гейтов/доков |
| gofmt/go vet/test/race | качество Go | обязателен |
| golangci-lint | линтер (если установлен/CI) | обязателен в CI |
| xlog, yconf/confdoc/genconf, YAML-пакеты, gopher-lua, SQLite (zombiezen), coder/websocket, displaywidth/uax14, x/term/pty | зависимости по `pkg/EXTERNAL.md` | по этапам |
| pandoc/weasyprint/libreoffice | PDF/документы | для релизных доков |
| creack/pty + PTY | тесты CLI/TUI | для тестов |
| python3 `tools/safe_go_scan.py`, `scripts/secdev-check.py` | гейты безопасной разработки | для гейтов |
| Go `internal/idx` | встроенный индекс кода/документации (`we idx`, `make index` для карт) | для навигации/гейтов |
| Go `tools/coveragegate` | покрытие ≥80% на пакет + ratchet-baseline (`REQ-TEST-011`) | для гейта `make coverage-check` |

## 2. Сборка

`CGO_ENABLED=0 go build -trimpath -ldflags "-s -w -X github.com/azorg/we/version.Version=$(VERSION)" -o bin/we ./cmd/we`;
кросс-сборка Linux amd64/arm64 + Windows amd64 (`bin/we.exe`), дым в Wine
при наличии (иначе SKIP); macOS — только планы, не цель; артефакты — `bin/`, `dist/`; внешние модули — только `pkg/EXTERNAL.md`
(`make check-external`).

## 3. Гейты

- `make check`: скрипты/каркас/ссылки/версии/`idea-check` (SPEC/IDEA/
  PDF), `check-external`; после кода — `fmt-check`, `vet`, `test`,
  `coverage-check` (`REQ-TEST-011`: ≥80% на пакет или baseline+`TD-NNN`),
  `secdev-check`, `safe-go-scan`, `index-test`, `readme-check`, `lint`,
  `gosec-check` (аннотации `#nosec` с правилом и обоснованием),
  `govulncheck-check` (при наличии инструментов; обязательны в CI).
- `go test ./...`, `go test -race -count=1 ./...`, PTY/TUI/паритет/пилоты
  расширений, секрет-скан/SAST (по этапам), `plan_check.py`.
- `make docs` (релизные документы), `make readme`/`readme-check` (после
  пакетов), `make parity`/`trace-check` (после кода), `make index`
  (кэш `internal/idx` и карты `doc/ai/index/`; кэш вне git).

## 4. Окружение разработки/эксплуатации

Linux (любой современный дистрибутив, без списка в документации); Windows —
кросс-сборка + Wine smoke (SKIP без wine); macOS — только планы; без Node/Python venv в
рантайме (Python — только для Python-рантайма расширений при наличии
системного `python3`); локальные LLM endpoint'ы — через файл конфигурации;
секреты — вне репозитория; закрытые пилоты/внешние пути/запрещённые
термины не упоминаются.

## 5. Lua-расширения проекта

- REQ-EXT-050 (MUST) Каталог Lua-расширения проекта и шаблон we ext new
  для Lua MUST соответствовать [профилю Lua](../CODING-STANDARD-LUA.md):
  обзор doc.lua (только комментарии), аннотации функций, таблиц, полей и
  переменных, маркеры файлов, модульные тесты *_test.lua. Утилита luadoc MUST
  статически генерировать README.txt и README.md без тестовых файлов,
  -check — сверять оба без записи. В README.txt таблицы Markdown вне блоков
  кода MUST выравниваться пробелами и укладываться в 80 экранных позиций
  вместе с рамкой. Перенос — по словам; слово длиннее колонки делится
  без потери символов. В README.md сохраняется разметка таблиц.
  Утилита luatest MUST запускать тесты
  по одному в чистой ограниченной VM с тайм-аутом. Это инструменты
  разработки, не условие загрузки сторонних расширений. Проверка: AC-EXT-02.

## 6. CI (GitHub Actions)

Конфигурация: `.github/workflows/ci.yml`; запуск на `ubuntu-24.04` по push и
pull request в `develop`/`main`, права только `contents: read`.

- `gates`: системные `tmux` и `poppler-utils`, закреплённые `golangci-lint`
  v2.14.0, `gosec` v2.29.0, `govulncheck` v1.9.0; цель `make check` (L0/L1).
- `race-e2e`: `make test-race`, `make e2e-matrix-check`,
  `make redact-corpus-check`, тесты с `-tags we_firefox_mcp`, дополнительные
  fuzz-цели (`FuzzRender`, `FuzzLoadLibrary`, `FuzzMaskRoundTrip`).
- `extensions`: `bubblewrap` (при необходимости разрешение user namespaces),
  `make ext-pilot-check` (12 задач, RU/EN), `make check-external`.
- `windows`: `wine` и `xvfb`, `make windows-check` (кросс-сборка Windows и
  Wine smoke), `make build-linux-arm64`.
- `docs`: `pandoc`, `weasyprint`, `pyphen`; `make docs` (TXT/ODT/PDF).

Приватный комплект `../ai-rnd` в GitHub-раннере недоступен: `ai-docs-check`,
`idea-check`, `debt-check`, `readme-check` и проверка внешних Markdown-ссылок
печатают явный `SKIP`; локально с `../ai-rnd` они выполняются без изменений.
`make tui-width-check` без `DISPLAY`/эмуляторов печатает `SKIP`. Секреты в
workflow не используются; инструменты ставятся закреплёнными версиями.
