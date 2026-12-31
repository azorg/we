# SPEC-R — Инструменты, сборка, окружение

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-R-tools.md` |
| Версия | 0.0.2 |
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
| внешние расширения-провайдеры индекса (D-316) | индекс кода/документации через `we idx` (фасад в ядре; эталонные провайдеры — отдельные расширения); встроенного индекса в ядре после этапа 3 нет (`REQ-IDX-001`); `tools/indexmaps`/`make index` — статические карты | для навигации/гейтов |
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
  (статические карты `doc/ai/index/`; этап 3, D-316: встроенного кэша
  `internal/idx` в ядре нет — хранилище провайдеров вне git, `REQ-IDX-010`);
  `make sbom`/`sbom-check` (детерминированный CycloneDX-like SBOM
  `dist/sbom.json` по `go.mod`; артефакт вне git); `make regressions-check`
  (`doc/ai/quality/KNOWN-REGRESSIONS.tsv`); `make agent-review-check`
  (self-test проверки полей записи ревью); `make release-check`
  (предполётная проверка выпуска: `check`, `sbom-check`,
  `regressions-check`, `agent-review-check`); `make pre-release-check`
  (полный предполётный прогон: `sbom`, `release-check`, race/e2e/redact
  corpus/extension pilot/external modules/itest, firefox-tag тесты,
  дополнительные fuzz-цели, windows/Linux arm64 cross-build, `build-redact`
  и `docs`).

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

- `gates`: системные `tmux`, `poppler-utils` и `bubblewrap` (E2E-013
  запускает процессное расширение в ОС-песочнице), закреплённые
  `golangci-lint` v2.14.0, `gosec` v2.29.0, `govulncheck` v1.9.0;
  цель `make check` (L0/L1).
- `race-e2e`: `make test-race`, `make e2e-matrix-check`,
  `make redact-corpus-check`, тесты с `-tags we_firefox_mcp`, дополнительные
  fuzz-цели (`FuzzRender`, `FuzzLoadLibrary`, `FuzzMaskRoundTrip`);
  системные `gcc`, `tmux` и `bubblewrap` (E2E-013).
- `extensions`: `bubblewrap` (при необходимости разрешение user namespaces),
  `make ext-pilot-check` (12 задач, RU/EN), `make check-external`.
- `windows`: `wine` и `xvfb`, `make windows-check` (кросс-сборка Windows и
  Wine smoke), `make build-linux-arm64`.
- `docs`: `pandoc`, `weasyprint`, `pyphen` и системные библиотеки
  Pango/GLib/Fontconfig (импорт `weasyprint`); `make docs` (TXT/ODT/PDF).

Приватный комплект `../ai-rnd` в GitHub-раннере недоступен: `ai-docs-check`,
`idea-check`, `debt-check`, `readme-check` и проверка внешних Markdown-ссылок
печатают явный `SKIP`; локально с `../ai-rnd` они выполняются без изменений.
`make tui-width-check` без `DISPLAY`/эмуляторов печатает `SKIP`. Секреты в
workflow не используются; инструменты ставятся закреплёнными версиями.

Локальный эквивалент всех перечисленных jobs (включая `make sbom` и
`make release-check`) — `make pre-release-check`.

## 7. Обновление инструментов

7.1. Новая утилита/инструмент → строка в §1 или §8 и проверка в скрипте/гейте.
7.2. Мажорное обновление утилиты/модели → проверка совместимости, запись в
`AGENT-LOG.md`.
7.3. Удаление утилиты → статус DEPRECATED, дата и замена; история не удаляется.

## 8. Инструментальный реестр ИИ

8.1. Реестр обязателен для моделей, инструментов агента и MCP-серверов,
используемых в разработке `we`. Поля: ID, тип, название/ID, поставщик и
проверяемый источник, версия или ревизия, назначение, обязательность,
лицензия или условия использования, владелец и дата пересмотра. Источник и
условия подтверждаются до допуска; если поставщик не раскрывает ревизию,
указывается доступный ID, дата и ограничение. Секреты в реестр не вносятся.
Позиции, уже описанные в `pkg/EXTERNAL.md` или SBOM, не дублируются, а
связываются ссылкой. R не заменяет реестры зависимостей и состава поставки.

8.2. Текущие позиции (состояние на 2026-12-24):

| ID | Тип | Название/ID | Поставщик и источник | Версия/ревизия | Назначение | Обязательность | Лицензия/условия | Владелец/пересмотр |
|---|---|---|---|---|---|---|---|---|
| `R-AI-01` | модель | `opencode-go/deepseek-v4.1-flash` | opencode.ai, API `https://opencode.ai/inference/go/...` | rolling ID провайдера; ревизия не раскрывается (2026-12-24) | основной AI-ассистент разработки `we` | разработка | условия сервиса opencode.ai; в поставку `we` не входит | Автор / 2027-03-31 |
| `R-AI-02` | модель | `opencode-go/deepseek-v4-pro` | opencode.ai, API `https://opencode.ai/inference/go/...` | rolling ID провайдера; ревизия не раскрывается (2026-12-24) | A/B-эксперименты, отдельные проверки | опционально | условия сервиса opencode.ai; в поставку `we` не входит | Автор / 2027-03-31 |
| `R-AI-03` | модель | `bigpc-q4/qwen4-35b-a3b` | локальный vLLM-endpoint стенда `bigpc-q4` | `qwen4-35b-a3b`; ревизия не раскрывается (2026-12-24) | локальные A/B, субагенты, прогоны на стенде | опционально | локальный запуск; лицензия модели — по источнику загрузки; в поставку `we` не входит | Автор / 2027-03-31 |
| `R-AI-04` | агент/рантайм | `we` | `github.com/azorg/we` (публичный репозиторий), MIT | `VERSION.txt` `0.0.2` | self-hosting, разработка и проверки `we` | для self-hosting | MIT | Автор / 2027-03-31 |
| `R-AI-05` | инструмент агента | `we idx` / `we idx mcp` | фасад `idx` в ядре + внешние расширения-провайдеры (`provides.index`, D-316; `internal/idx` — устарело для этапа 3), `github.com/azorg/we` | `VERSION.txt` `0.0.2` | локальный индекс и stdio MCP-мост для навигации агентов; без провайдера инструмента `idx` нет | опционально | MIT | Автор / 2027-03-31 |
| `R-AI-06` | MCP | `we-mcp-firefox`, `we-mcp-chromium` | `mcp/`, `extensions/firefox`, `extensions/chromium`; проект `we` | `VERSION.txt` `0.0.2` | внешние браузерные MCP-расширения для live-проверок | опционально | MIT; собираются отдельно, в поставку `we` не входят | Автор / 2027-03-31 |

8.3. MCP-серверы общего назначения в обязательном контуре разработки `we`
не используются; подключение нового MCP требует строки в §8.2 и проверки
прав/секретов/сети по `checklists/agent-development.md`.

8.4. ИИ в сборке и выпуске `we` не применяется: CI (`SPEC-R` §6) и
`make release-check` используют детерминированные инструменты; при
подключении ИИ-шага обязательны владелец, источник уведомлений, срок
следующей проверки, ограничения среды и запись допуска. Автоматический
ИИ-ревью-гейт в 0.0.1 не применяется; при включении — решение `D-*`/CR и
`checklists/ai-review.md` (rubric/скрипт из защищённой ветки, fail-safe,
блокировка только «Must fix», не замена независимого ревью; внешний бот —
advisory). Модели и сервисы из §8.2 в поставку `we` не входят; в документации
выпуска внешние сервисы эксплуатации не требуются.

8.5. Проверка: `make secdev-check` (наличие §8 и полей), ревью записи
`templates/AGENT-REVIEW.md`, пересмотр не позднее 2027-03-31 или при смене
поставщика/модели/инструмента/MCP/прав/границ доверия.
