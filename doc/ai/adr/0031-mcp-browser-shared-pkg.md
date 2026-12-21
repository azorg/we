# ADR-0031: Общий пакет `pkg/mcpbrowser` и второе браузерное MCP-расширение (Chromium)

| Поле | Значение |
|---|---|
| Номер | ADR-0031 |
| Файл | `doc/ai/adr/0031-mcp-browser-shared-pkg.md` |
| Дата | 2026-12-21 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО; реализовано 2026-12-21 (план 0082) |
| Решение | `D-119` |
| Область | `pkg/mcpbrowser`, `mcp/we-mcp-firefox`, `mcp/we-mcp-chromium`, `extensions/firefox`, `extensions/chromium`, Makefile, SPEC/документация/тесты |
| Заменяет | — |
| Заменён | — |
| Уточняет | ADR-0027 (`D-111`) в части общего кода браузерных серверов |
| Основание | указания Автора 2026-12-21: «Можем ли разработать еще MCP сервер для Chromium?»; «Это два популярных браузера в Debian»; «Вносим MCP расширения для Firefox и Chromium в спецификацию, пишем план и реализуем? Стараемся добиться условного партитета двух расширений. …мы не должны помещать расширения в состав бинарного файла we. Оба браузерных расширения — это внешний процесс»; «Если оба расширения имеют общий код, то я бы его вынес в pkg» |
| Согласовано | Автор (указания) |

## 1. Контекст

1.1. По ADR-0027/`D-111` MCP-серверы `we` — только внешние процессы:
`we` — MCP-клиент, встроенных серверов и браузерной автоматизации в
исполняемом файле `we` нет. Первый браузерный сервер — `we-mcp-firefox`
(WebDriver BiDi, `mcp/we-mcp-firefox`, расширение `extensions/firefox`).

1.2. Автор поставил вторую задачу — MCP-сервер для Chromium (второй
популярный браузер Debian; заодно работает с Google Chrome и другими
Chromium-браузерами через DevTools Protocol, CDP) с условным паритетом
двух расширений.

1.3. Код сервера Firefox состоит из протокольно-независимой части
(WebSocket-клиент ~250 строк, stdio MCP-сервер и 9 инструментов `browser_*`
~520 строк, жизненный цикл браузера, snapshot/click/type/evaluate/wait/refs
~700 строк) и протокольного драйвера WebDriver BiDi (~400 строк). Копия
общей части во второй модуль дала бы дублирование ~1,5 тыс. строк и
расхождение контракта инструментов.

1.4. Ограничения: `we` остаётся лёгким статическим исполняемым файлом
(`I-01`), браузерные расширения — внешние процессы без Node/Python
рантаймов, `we` не пересобирается для подключения/замены сервера
(`REQ-MCP-002`), публичность, `doc/CODING-STANDARD.md` §17, гейты
`make check`.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Дублировать общий код в `mcp/we-mcp-firefox` и `mcp/we-mcp-chromium` | модули полностью независимы, stdlib-only | ~1,5 тыс. строк дубля, дрейф контракта `browser_*`, исправления в двух местах |
| B. Слить оба браузера в один модуль/исполняемый файл | один бинарник | противоречит «два расширения — два внешних процесса», один сбой/зависимость на оба браузера |
| C. Встроить общий код в `we` (`internal/…`) | нет отдельного пакета | прямо запрещено `REQ-MCP-002`/ADR-0027 (браузерная автоматизация не входит в `we`) |
| D. Вынести общий код в `pkg/mcpbrowser` основного модуля; `mcp/we-mcp-firefox` и `mcp/we-mcp-chromium` — отдельные модули с драйверами BiDi/CDP, импортируют только `pkg/mcpbrowser` через локальный `replace` (выбран) | один контракт инструментов и один код; `we` не линкует пакет (нет импорта из `cmd/we`/`internal`); драйверы маленькие и независимые | `pkg/mcpbrowser` живёт в модуле `we` (но не в его бинарнике); модули серверов зависят от локального `replace` основного модуля |
| E. Общий код в отдельном модуле `mcp/mcpbrowser` | серверы не зависят от модуля `we` | Автор указал место — `pkg`; ломает ожидаемую структуру `pkg/‑пакетов` проекта |

Выбран **D**.

## 3. Решение

3.1. **Общий пакет `pkg/mcpbrowser`** (модуль `we`, только стандартная
библиотека): WebSocket-клиент (`DialWS`/`WSConn`), протокол MCP над stdio
(`ServeMCP`, 9 инструментов `browser_*`, `initialize`/`tools/list`/
`tools/call`, сервер `we-mcp-<driver>`), жизненный цикл браузера
(запуск/attach, профиль 0700, порт, таймауты, скриншоты, refs), общие
page-хелперы (snapshot JS, click/type/evaluate/wait, нормализация URL,
форматирование результата), интерфейсы `Driver` (имя движка, имена
бинарников, env, профиль, аргументы запуска, `Connect`) и `Session`
(версия, вкладки, навигация, `EvalJSON`, скриншот, закрытие).

3.2. **Драйверы — в модулях серверов.** `mcp/we-mcp-firefox` (модуль
`…/we-mcp-firefox`, `go.mod` с `require …/we` + `replace => ../..`) содержит
`NewDriver()` WebDriver BiDi и `main.go`; `mcp/we-mcp-chromium` (модуль
`…/we-mcp-chromium`) — `NewDriver()` CDP (HTTP discovery `/json/version.`,
`Target.*`/`Page.*`/`Runtime.*` с flatten-сессиями, `--headless=new`,
`--remote-debugging-port`, выделенный `--user-data-dir` для Chrome 136+) и
`main.go`. Ни один сервер не импортирует `cmd/we`/`internal/` и не входит в
сборку `we`; `pkg/mcpbrowser` не импортируется из `cmd/we`/`internal`
(проверяется тестом).

3.3. **Условный паритет.** Оба сервера предоставляют одинаковые 9
инструментов (`browser_status`, `browser_tabs`, `browser_navigate`,
`browser_snapshot`, `browser_click`, `browser_type`, `browser_evaluate`,
`browser_screenshot`, `browser_wait`) с одинаковыми схемами аргументов и
форматом вывода общих операций; различия только в движке (BiDi/CDP),
списке имён браузерных бинарников и env-переменных (`WE_FIREFOX_BIN`/
`WE_CHROMIUM_BIN`, `WE_FIREFOX_PROFILE`/`WE_CHROMIUM_PROFILE`).

3.4. **Расширения.** `extensions/firefox` (как было) и новое
`extensions/chromium` (`manifest.yaml` `runtime: mcp`, `servers.yaml` с
`command: we-mcp-chromium`, права `exec` на браузерные бинарники и
`we-mcp-chromium`, `net: 127.0.0.1`); глобальная регистрация — `we config
mcp add chromium --command …` в `mcp.yaml`. Сборка/тесты — `make
build-mcp-chromium`, `make test-mcp-chromium`.

3.5. **Нормативные требования.** `REQ-MCP-003` (два внешних браузерных
MCP-расширения, условный паритет, общий код в `pkg/mcpbrowser`, вне сборки
`we`), `AC-MCP-02`; `REQ-MCP-002`/`SPEC-D` §5.4 уточнены в части
`pkg/mcpbrowser` и Chromium.

## 4. Последствия и представления

- Логическое: `mcp/we-mcp-firefox` → `pkg/mcpbrowser` ← `mcp/we-mcp-chromium`;
  `pkg/mcpbrowser` не входит в граф зависимостей `cmd/we`.
- Процессное: `we` запускает `we-mcp-firefox`/`we-mcp-chromium` как внешние
  stdio-процессы; каждый сервер сам запускает свой браузер (или
  подключается к `--port`) и закрывает его на EOF.
- Данные: профили `~/.we/firefox-profile` и `~/.we/chromium-profile` (0700);
  скриншоты по умолчанию `build/firefox`/`build/chromium`.
- Развёртывание: серверы собираются отдельно и кладутся в отдельный
  каталог MCP-серверов (`~/.we/mcp/`), подключаются через `mcp.yaml` или
  расширение; пересборка `we` не требуется.

## 5. Риски и пересмотр

- Риск: `pkg/mcpbrowser` в модуле `we` может случайно попасть в бинарник
  `we` — контроль тестом зависимостей и `REQ-MCP-002`.
- Риск: различия CDP между версиями Chromium/Chrome (события загрузки,
  сессии) — live-тест на установленном Chromium, fake-CDP тесты, запасной
  критерий готовности документа по `readyState`.
- Пересмотр: при появлении третьего браузерного движка — новый драйвер в
  отдельном модуле и расширении без изменения `pkg/mcpbrowser`.

## 6. Ссылки

`doc/SPEC/SPEC.md` (`REQ-MCP-002/003`), `doc/SPEC/SPEC-D-interfaces.md`
§5.4, `doc/SPEC/SPEC-Q-acceptance.md` (`AC-MCP-02`), `doc/ai/plans/0082.plan-external-mcp-chromium-parity.md`,
`doc/ai/qa/0032.external-mcp-chromium-parity.md`, ADR-0027, `D-111`, `D-119`.
