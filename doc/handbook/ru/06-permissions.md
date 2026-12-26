---
id: permissions
title: Права доступа, подтверждения и доверие
summary: Режимы прав, правила allow/ask/deny, доверие проекту, внешняя политика
tags: [права, разрешения, подтверждения, trust, политика, безопасность]
---

# Права доступа, подтверждения и доверие

## Режимы прав

| Режим | Что разрешено |
|---|---|
| `chat` (по умолчанию) | ничего без явного разрешения; неинтерактивно — запрет |
| `ask` / `read-all` | чтение разрешено, изменения требуют подтверждения |
| `accept-edits` | правка файлов в workspace разрешена |
| `full-access` / `all` | полный доступ без подтверждений |

- Смена режима: `we permissions mode <режим>`, `/permissions mode <режим>`,
  `we config permission-mode <режим>` или `--full-access`/`--yolo`.
- Директивы `read-all` и `all` раскрываются в правила для инструментов.

## Подтверждения в TUI

- Меню доверия: `r` — чтение, `w` — запись, `b` — bash; область `1` once,
  `2` session, `3` project, `4` global, `deny` — отказ.
- `c` — точный ресурс запроса, `a` — всё поддерево (`**`).
- `?` — справка по клавишам; `Esc` — отказ без изменения состояния.
- Проектные гранты хранятся в пользовательском `~/.we/permissions.yaml`
  и привязаны к каноническому пути workspace.

## Правила allow/ask/deny

- `we permissions list|allow|deny|revoke|reset` и те же действия в
  `/permissions`.
- Правило задаёт инструмент и ресурс (путь, домен, команду) и эффект;
  проектное `.we/permissions.yaml` может только сужать пользовательские
  правила.
- `we permissions read-all` и `we permissions all` — короткие директивы.

## Доверие проекту

- Проектные `.we/`-ресурсы (конфигурация, расширения, скилы, промпты)
  загружаются только после решения о доверии (`we trust status|allow|deny|reset|list`).
- `--approve`/`--no-approve` задают решение на один запуск без записи.

## Внешняя политика и защитные механизмы

- Managed policy: `/etc/we/policy.yaml` или `WE_MANAGED_POLICY` перекрывает
  пользовательские правила; хуки политики работают fail-closed.
- Защита `bash` от повышения привилегий включена даже в `full-access`.
  `--priv-guard-off` при запуске или `/priv-guard-off` в TUI отключает её
  до конца процесса. `/priv-guard` показывает состояние без изменений,
  `/priv-guard-on` включает защиту снова. Ключа конфигурации нет.
  Подтверждения, managed policy и ограничения ОС по-прежнему действуют.
- `we audit` — журнал решений и действий (`~/.we/audit/audit.jsonl`) с
  digest аргументов без секретов; `we snapshot` — снимки файлов до правки.

## Примеры

```bash
we permissions mode ask
we permissions allow read "src/**"
we permissions deny bash "rm -rf *"
we permissions list
we trust status
we audit tail
```
