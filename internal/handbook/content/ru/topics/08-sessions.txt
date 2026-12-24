---
id: sessions
title: Сессии, контекст и сжатие
summary: Хранение сессий, возобновление, ветвление, экспорт, компакция
tags: [сессии, контекст, сжатие, resume, fork, экспорт]
---

# Сессии, контекст и сжатие

## Хранение и жизнь сессии

- Сессии сохраняются в JSONL в `~/.we/sessions` (каталог переопределяется
  `WE_SESSION_DIR`, `--session-dir` или `sessions.*`).
- Каждый ход пишет сообщения, вызовы инструментов, usage и состояние
  расширений; секреты маскируются.
- `--no-session` отключает запись; `-c`/`--continue` продолжает последнюю;
  `--session <id>` открывает выбранную.

## Управление сессиями

```bash
we session list
we session show <id>
we session export <id> [файл.md|.jsonl]
we session import <файл.jsonl>
we session fork <id> [индекс]
we session rename <id> <имя>
we session delete <id>
we --resume <id> -p "продолжи"
```

- В TUI: `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`,
  `/export`, `/import`.
- `we ls` — короткий список сессий; дерево сообщений — `/tree`.

## Сжатие контекста

- Автоматическое сжатие при достижении порога (`compaction.*`) и ручное
  `/compact`; архив полной истории сохраняется. После сжатия футер
  показывает оценку `~` до следующего ответа провайдера.
- Сводка строится моделью; настройки — `compaction` в `config.yaml`
  (`enabled`, `reserve`, `keep-recent`, порог).
- Ветвление и форк сохраняют состояние расширений на выбранном сообщении.

## Лимиты и стоимость

- Лимиты сессии: `sessions.session-max-tokens`, `sessions.session-max-cost`
  и лимиты ресурсов (`limits.*`).
- Стоимость и токены отображаются в футере (`used% / total`, `↑/↓`,
  стоимость) и учитываются в том числе для субагентов.

## Частые вопросы

- **Где лежат сессии?** `~/.we/sessions` (`we config path`).
- **Как перенести диалог?** `we session export` и `we session import`.
- **Как начать с чистого листа?** `/new` или `we --no-session`.
