# TODO — только открытые/текущие задачи

Формат: `[ ]`/`[~]`/`[x]` ID, суть; ссылка. `[x]` удалять при следующей
правке. История — git, планы, `AGENT-LOG.md`.

- [ ] `WE-0084` (план `0082`) закрыт 2026-12-21 — второе браузерное
  MCP-расширение Chromium/Google Chrome (`mcp/we-mcp-chromium`, CDP,
  `extensions/chromium`) и условный паритет с Firefox: общий код серверов
  вынесен в `pkg/mcpbrowser` (в сборку `we` не входит,
  `TestNotLinkedIntoWeBinary`), `mcp/we-mcp-firefox` переведён на общий
  пакет; `REQ-MCP-003`, `AC-MCP-02`, ADR-0031, `D-119`, протокол
  `doc/ai/qa/0032.external-mcp-chromium-parity.md`; `bin/we` не
  пересобирался; `make test-mcp-firefox`/`make test-mcp-chromium` (fake +
  live Firefox 153.7.0 / Chromium 156.0.8078.79) PASS, `we config mcp
  probe/call chromium|firefox`, `we doctor --probe-mcp` — ok.
- [ ] `WE-0083` (план `0081`, статус НА СОГЛАСОВАНИИ) — политика redaction `ASK` по умолчанию: безопасные кандидаты и исключения рабочего контекста, единое меню `m/a/d` + области `once/session/project/global` (`maskAll`/`sendAll`), контракт placeholder-ов; ADR-0030, `D-118`, BUG `0051`, `REQ-SEC-044..047/050`, `AC-SEC-03/05`; SPEC/трассировка обновлены, реализация — по плану 0081.
- [ ] Ранее: `WE-0082` (план `0080`) закрыт 2026-12-21 — руководство
  автора расширений (внешний MCP-сервер и Lua), раздел API MCP в manual,
  PDF `extensions.pdf`/`extensions.en.pdf` по `make docs` рядом с
  `manual.pdf` (RU+EN); `REQ-DOC-011/012`, `AC-DOC-05`, `D-117`, протокол
  `doc/ai/qa/0031.mcp-extensions-guide.md`.
- [ ] Ранее: `WE-0075` (план `0073`, срезы S0–S7) закрыт
  2026-12-21 — пробелы SPEC 0.0.1 по аудиту `0072` устранены,
  повторный аудит `doc/ai/audit/0075.final-spec-compliance-audit.md`,
  протокол `doc/ai/qa/0023.catchup-spec-gaps-s6.md`, срез S7 (`D-109`:
  `/ls [ls-аргументы...]`/`/pwd`, рекурсивный `@`-поиск, `UI-056`),
  локальный тег `v0.0.1`; push/MR — по указанию Автора (`D-07`, `D-10`).

Ранее закрытые задачи `WE-0002..WE-0064` (включая `WE-0063` —
автоматический коридорный прогон, протокол
`doc/ai/qa/0016.corridor-0.0.1.md`) отражены в
`doc/SPEC/TRACE-MAP.tsv`, `doc/ai/plans/0050..0059`, `doc/ai/STATE.md` и
`AGENT-LOG.md`. Отложенные вопросы (`OPEN-01/05/08/16/18`, `D-50`)
зафиксированы в `doc/SPEC/SPEC-I-open-issues.md`; релиз 0.0.1 подготовлен
(`doc/ai/qa/0009.release-0.0.1.md`), локальный тег `v0.0.1` снят Автором до
завершения коридорного тестирования.
