# ROADMAP — We Extend (we)

## 2026-12-19

- [x] Каркас проекта: IDEA → SPEC 0.0.1, ARCHITECTURE, ADR, CODING-STANDARD,
  git-flow `develop` → `main`
- [x] Первый рабочий контур: статический исполняемый файл, LLM-клиент, цикл
  инструментов с правами, TUI, конфигурация, сессии, `we doctor`
- [x] Расширения как первый класс: манифест, скилы, MCP, Go/Python/Lua,
  `.we-pack`, матрица паритета с pi
- [x] Self-hosting smoke: агент написал и запустил Go-программу

## 2026-12-20

- [x] Zero-config мастер CLI/TUI, дерево конфигурации, i18n RU/EN,
  man-страницы, гейт `docs-i18n`
- [x] Единая модель прав и возможностей: capability API Lua, UI/диалоги/
  виджеты, команды и хуки, песочница Go/Python, MCP HTTP/OAuth, подпись
  `.we-pack`
- [x] Ядро агента: хуки, компакция, субагенты, лимиты и аудит,
  `web_search`/`web_fetch`, прокси, провайдеры, стоимость и энергия
- [x] Redaction PII, secdev-скилы и гейты

## 2026-12-21

- [x] Параллельные наблюдаемые субагенты, расширение `beep`
- [x] TUI-паритет с pi: Markdown, темы, поиск, дерево сессий, копирование,
  оверлеи, типизированный транскрипт и regular scrollback
- [x] MCP-браузеры Firefox/Chromium, redaction `ASK`, `/ls`, `/pwd`

## 2026-12-22

- [x] `we idx` — встроенный индекс рабочего пространства
- [x] Inline-изображения, LaTeX Unicode, Mermaid (`OPEN-16`)
- [x] `pkg/redact` — формат-сохраняющая маскировка
- [x] Lua API этап 1: базовые хуки и дополнения запроса, `luadoc`/`luatest`,
  стандарт Lua, пилот `extensions/todo`
- [x] Паритет с pi, Unicode-перенос и адаптивные таблицы

## 2026-12-23

- [x] Lua API этап 1 завершён: контекст, состояние сессии, модель,
  провайдеры и OAuth, журналирование, наблюдаемость, сеть, conformance
  ([ADR-0068](doc/ai/adr/0068-lua-api-core.md),
  [ADR-0069](doc/ai/adr/0069-lua-api-integrations.md))
- [x] Lua-интеграции: SQLite, HTTP(S)-клиент и сервер, WebSocket,
  обнаружение моделей
- [x] Параметры расширений, `we.exec.capture`/`we.time`, системный промпт
- [x] Пилоты расширений: `plan-mode`, `handoff`, `git-checkpoint`,
  `git-commit`, `guard`, `model-router`, `prompt-rules` (`usage-status`
  удалён 2026-12-23: дублировал Usage/Cost встроенного футера — BUG 0102)

## 2026-12-24

- [x] Исчерпывающее руководство пользователя RU/EN по всем входящим Lua- и
  MCP-расширениям (`extensions/*`: `beep`, `conformance`, `git-checkpoint`,
  `git-commit`, `guard`, `handoff`, `model-discovery`, `model-router`,
  `plan-mode`, `prompt-rules`, `todo`; `mcp/we-mcp-*`: `firefox`,
  `chromium`): по каждому — назначение, ближайший аналог у других агентов,
  как пользоваться, лайфхаки и советы, как настраивать, как подключить и
  отключить; включить в `make docs` с PDF-артефактами RU и EN
- [x] Встроенный двуязычный справочник `we handbook`: компактные темы и
  сгенерированный референс (CLI/TUI/конфигурация/API расширений) + полные
  руководства RU/EN в едином исполняемом файле, команда `we handbook` и TUI
  `/handbook`, доступ LLM только по запросу, гейт `handbook-check`
  ([ADR-0072](doc/ai/adr/0072-embedded-handbook.md))

## 2026-12-25

- [x] Выпуск 0.0.1: пред-релизные проверки PASS, аннотированный тег
  `v0.0.1` на релизном коммите `1e0753ac`
- [x] Переход `develop` к разработке 0.0.2 (`VERSION.txt` `0.0.2`)

## 2026-12-27 — 2027-01-01

- [x] Локальный голосовой ввод и вывод в Linux: диктовка в TUI,
  озвучивание ответов и документов, расшифровка WAV/FLAC в CLI и TUI.
  Планирование началось 27 декабря, основные функции реализованы 30–31 декабря,
  последние исправления влиты 1 января (`1573cda9`).
