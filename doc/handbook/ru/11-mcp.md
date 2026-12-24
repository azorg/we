---
id: mcp
title: MCP: подключение внешних серверов
summary: Что такое MCP, как настроить серверы, авторизация, инструменты и API
tags: [mcp, сервер, инструменты, stdio, http, oauth, расширения]
---

# MCP: подключение внешних серверов

## Что такое MCP

MCP (Model Context Protocol) — стандарт подключения внешних серверов с
инструментами. `we` работает как MCP-клиент: запускает внешние stdio-серверы
или подключается к HTTP-endpoint'ам; встроенного MCP-сервера в `we` нет.
Сервер — отдельный процесс или endpoint; подключение не требует пересборки
исполняемого файла.

## Настройка

```bash
we mcp list
we mcp add local-tools --transport stdio --command npx --arg -y --arg my-mcp-server
we mcp add remote --transport http --url https://example.com/mcp
we mcp probe local-tools
we mcp call local-tools my_tool '{"arg":1}'
we mcp enable local-tools
we mcp disable remote
```

- Файл `~/.we/mcp.yaml` (проектный — `.we/mcp.yaml` после доверия).
- Поля сервера: транспорт (`stdio`/`http`), `command`/`args`/`env`/`cwd`
  или `url`, `headers`, `exposure`, права и таймауты.
- `exposure` управляет тем, какие инструменты сервера видны модели.

## Авторизация и OAuth

- HTTP-серверы: заголовки, Bearer-токены, OAuth login/logout
  (`we mcp login <сервер>`, `we mcp logout <сервер>`).
- Секреты хранятся в `auth.yaml` (0600/защищённые права) и не выводятся в
  логах; токены маскируются.

## Инструменты и права

- Инструменты MCP вызываются моделью как `mcp__<сервер>__<инструмент>`;
  на них распространяются права, подтверждения, guardrails, лимиты и
  маскирование.
- Ошибки сервера возвращаются модели структурированно, без секретов.
- Отключение: `we mcp disable <сервер>` или флаг `--no-mcp`/`--no-extensions`.

## MCP-расширения и внешние серверы

- Расширение с `runtime: mcp` описывает манифест и точку входа
  (`entry`), например браузерные серверы `we-mcp-firefox` и
  `we-mcp-chromium` (пакеты `mcp/we-mcp-*`).
- Порядок: `manifest.yaml` → `entry` → настройки сервера; Server запускается
  как отдельный процесс (`we ext list`, `we ext enable/disable`).
- Для разработки собственного MCP-сервера: stdio с построчным JSON-RPC 2.0
  (`initialize`, `tools/list`, `tools/call`), диагностика — в stderr.
- Примеры и полный протокол — полное руководство `extensions` и тема `api`.
