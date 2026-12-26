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
we session export <id> [файл.html|.jsonl] [--html]
we session import <файл.jsonl|.html> [--html]
we session fork <id> [индекс]
we session rename <id> <имя>
we session delete <id>
we --resume <id> -p "продолжи"
```

- В TUI: `/new`, `/session`, `/name`, `/resume`, `/fork`, `/clone`,
  `/export`, `/import`.
- `we session export <id> out.html` (или `--html`) создаёт автономный HTML
  для просмотра в браузере; скрытый блок `<pre id="we-session-data"
  hidden>` с каноническим JSON позволяет импортировать файл обратно
  (`we session import out.html` / `--html`, или `/import out.html`),
  сохраняя сообщения и состояние сессии. Без файла: CLI печатает в stdout,
  TUI сохраняет `<id>.jsonl` или `<id>.html` в рабочем каталоге.
  Изображения в HTML не встраиваются (нужен JSONL для полной точности).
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
- **Как перенести диалог?** `we session export` и `we session import`
  (`--html` выбирает HTML; без файла CLI — stdout, TUI — `<id>.jsonl`
  или `<id>.html` в рабочем каталоге; HTML открывается в браузере и
  импортируется обратно, JSONL — полная точность, включая изображения).
- **Как начать с чистого листа?** `/new` или `we --no-session`.
