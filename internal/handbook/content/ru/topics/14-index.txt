---
id: index
title: Индекс рабочего пространства (we idx)
summary: Поиск по коду и документам, кэш, инструментальный доступ и MCP-мост
tags: [индекс, idx, поиск, символы, mcp, навигация]
---

# Индекс рабочего пространства (`we idx`)

## Что это

Встроенный локальный индекс файлов, объявлений Go и разделов Markdown/TXT
рабочего пространства. Кэш хранится вне git
(`${XDG_CACHE_HOME:-~/.cache}/we-idx/<хэш>.json`, режим 0600) и обновляется
автоматически по размеру/времени файлов и git HEAD перед каждым запросом.

## Команды

```bash
we idx check
we idx stats
we idx search "handbook"
we idx sym ParseDirective
we idx refs ParseDirective
we idx file internal/idx
we idx map internal/cmd
we idx docs SPEC
we idx build --maps
we idx mcp
```

- `build` — полная пересборка (с `--maps` обновляет статические карты);
  `check` — код 1 при устаревшем или отсутствующем кэше.
- Результаты в компактных диапазонах `path:start-end`; затем читается
  только нужный диапазон.
- Символьные ссылки, бинарные и секретные файлы не индексируются;
  секретоподобные значения маскируются в выводе.

## Доступ из агента

- Встроенный инструмент `idx` (`action` = `search|sym|refs|file|map|docs|stats`).
- Рекомендуется вызывать `idx` до `grep` для навигации по коду и
  документации.

## MCP-мост для других агентов

- `we idx mcp` — stdio JSON-RPC 2.0 (`initialize`, `ping`, `tools/list`,
  `tools/call`) с инструментами `search`, `symbol`, `refs`, `file`, `map`,
  `docs`, `stats`.
- Используется opencode/pi/codewhale через MCP-конфигурацию без изменения
  их кода.

## Ограничения

- Индекс — карта, а не истина: поведение проверяется в коде, тестах и SPEC.
- Кэш не коммитится; статические карты `doc/ai/index/*` обновляются
  `make index`.
