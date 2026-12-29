# We Extend (`we`)

```
   ██╗    ██╗ ███████╗
   ██║    ██║ ██╔════╝
   ██║ █╗ ██║ █████╗
   ██║███╗██║ ██╔══╝
   ╚███╔███╔╝ ███████╗
    ╚══╝╚══╝  ╚══════╝

 We Extend the commons
```

`we` — лёгкий локальный ИИ-агент для терминала на Go: один статический
исполняемый файл, облачные и локальные LLM (Anthropic, OpenAI-compatible,
Google, Ollama), инструменты с правами, маскирование данных, расширения
MCP/Lua/Python, CLI и TUI.

> **ПРОЕКТ ПОКА В РАЗРАБОТКЕ (WIP).** API, конфигурация, CLI/TUI и поведение
> могут меняться без обратной совместимости; проект не является готовым
> стабильным продуктом — используйте с осторожностью.

Агент `we`, вдохновлённый pi, использует простую файловую конфигурацию.
Настройки можно менять через CLI, в TUI или напрямую в YAML-файлах с
комментариями. YAML — основной формат, JSON — запасной.

- Возможности: [`FEATURES.md`](FEATURES.md) ([PDF](FEATURES.pdf))
- Замысел: [`IDEA.md`](IDEA.md) ([PDF](IDEA.pdf))
- Спецификация: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Глоссарий: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- FAQ: [`FAQ.md`](FAQ.md)
- Дорожная карта и история: [`ROADMAP.md`](ROADMAP.md)
- Руководство по эксплуатации: [`doc/manual/manual.ru.md`](doc/manual/manual.ru.md)
- Man-страницы: [`doc/man/we.ru.1`](doc/man/we.ru.1), [`doc/man/we.1`](doc/man/we.1)
- Состояние: [`doc/ai/STATE.md`](doc/ai/STATE.md)
- Правила агента: [`AGENTS.md`](AGENTS.md)
- Стандарт кода: [`doc/CODING-STANDARD.md`](doc/CODING-STANDARD.md)
- English: [`README.en.md`](README.en.md)
- Лицензия: [`LICENSE`](LICENSE) (MIT)

`we` — публичный пилот каркаса `ai-rnd` (`D-06`): вторичная миссия — по
мере работы возвращать обобщаемые уроки и улучшения в `ai-rnd`
отдельными изменениями/отчётами.

## Возможности (0.0.2, текущее состояние)

- Провайдеры: Anthropic Messages (включая OpenCode Go), OpenAI-compatible
  (облако/локально), Google Generative AI, Ollama; произвольное число
  провайдеров/моделей в конфигурации (`providers`/`default-model`,
  `provider/model[:thinking]`).
- Безопасность: режим по умолчанию `chat` (ничего без явного разрешения),
  подтверждения разово/сессия/проект/отказ, единый механизм
  `we permissions`, защита workspace/secret/protected-путей, запрет
  `su`/`sudo`/деструктивных/сетевых команд по умолчанию, санитизация env,
  простой полный доступ `--full-access`/`--yolo`, отсутствие телеметрии.
- Маскирование чувствительных данных (по умолчанию включено): секреты,
  токены, пароли, email, URL, ФИО, СНИЛС, ИНН, username, абсолютные пути и
  пользовательские теги — обратимо на границе LLM; настройки
  `redaction.*` в команде `we config`/`/config`.
- Конфигурация: YAML по умолчанию (`~/.we/config.yaml`, `auth.yaml`,
  `permissions.yaml`), JSON — второй вариант; восемь команд по файлам
  состояния `we config|models|keys|mcp|permissions|trust|auth|redaction`
  (на TTY — интерактивное дерево файла; `<команда> <путь>` — чтение,
  `<команда> <путь> <значение>` — запись, `<команда> unset <путь>` — сброс;
  `show|validate|reload` у `config`), `--genconf*`/`--mkconf`/`--updateconf`/`--showconf`/`--reset`.
- CLI/TUI: `we run`/`-p`, команды `we config|models|keys|mcp|permissions|trust|auth|redaction`,
  `we tui`; в TUI те же команды `/...` и активный выбор модели `/model`;
  справка `-h`/`--h` и `-help`/`--help`/`help`; man RU/EN.
- Навигация по проекту: `we idx` находит объявления в исходном коде на
  десяти языках и разделы документации. Поддержку других языков можно
  добавить с помощью анализаторов на Lua без пересборки `we`.
- Сессии: JSONL (`--session`, `-c/--continue`, `--no-session`).
- Справочник: встроенный двуязычный справочник `we handbook` (офлайн, без
  настроек): темы, референс CLI/TUI/конфигурации/API, словарь терминов и
  полные руководства RU/EN; `we handbook`, `/handbook` (пейджер) и
  инструмент `handbook` по запросу модели.

## Что нужно для сборки и проверок

- **Go 1.27.5+** — сборка и тесты (`CGO_ENABLED=0`, статический исполняемый файл);
- **make** — цели `make build/check/test/docs`;
- **git** — версия/хеш сборки, хуки, проверки;
- **bash** — скрипты проверок/хуков;
- **python3** — вспомогательные проверки и генерация документов;
- опционально: `pandoc`/`libreoffice`/`weasyprint` — релизные PDF/ODT;
  `bwrap` (bubblewrap) — ОС-песочница shell-команд в Linux;
  `tmux` — автоматизированные TUI-проверки/сравнение с pi (`make tui-tmux-check`, без tmux — SKIP);
  `wine` — дымовые тесты Windows-сборки только отдельной целью `make wine-smoke` (по умолчанию не запускаются);
  `golangci-lint`, `gosec`, `govulncheck` — линтер и security-проверки
  (входят в `make check` при наличии; обязательны в CI).
- Экспериментальный TUI под Wine: после `make build-windows` запустите
  `python3 scripts/we-wine.py --offline tui` в терминале Linux. Обёртка
  передаёт клавиши и размер окна без преобразования консолью Wine. Нужен
  стандартный диск Z: Wine. Для отдельного профиля задайте `WE_AGENT_DIR`
  в формате Windows. Проверка: `make wine-tui-check` (tmux).
- Windows: кросс-сборка (`make build-windows`), дым `make wine-smoke` при
  наличии wine; macOS — только в планах, не цель.

## Установка и быстрый старт

Для установки скопируйте статический исполняемый файл `bin/we` в каталог
из `PATH`. Перед первым запуском агента настройте провайдера и модель,
например через `we models add`:

```bash
make build
cp bin/we ~/.local/bin/we
we --help
we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1
we run "объясни структуру проекта"
we tui
```

Необязательная системная установка (только от root): `sudo make install`
(префикс по умолчанию `/usr/local`, переопределяется `PREFIX=`/`DESTDIR=`) —
устанавливает `we` в `bin`, внешние MCP-серверы в `share/we/mcp` (имя
команды без `/` ищется в `PATH`, затем в `~/.we/mcp` и `share/we/mcp`),
расширения и SKILL'ы в `share/we/{extensions,skills}`,
man-страницы в `share/man/man1`, документацию в `share/doc/we`;
удаление — `sudo make uninstall`.

Ключи провайдеров хранятся в `~/.we/auth.yaml` (0600) или переменных
окружения; в файл конфигурации не пишутся.

## Разработка

```bash
make brief       # сводка состояния
make check       # L0/L1 проверки (скрипты/каркас/man/go/idea-check)
make build       # bin/we (CGO_ENABLED=0)
make test        # go test ./...
make docs        # релизные TXT/ODT/PDF + man RU/EN
make idea-pdf    # IDEA.md -> IDEA.pdf
```

### CI (GitHub Actions)

`.github/workflows/ci.yml` запускается на `ubuntu-24.04` для `develop`, `main` и pull request:

- `make check` — L0/L1-гейты (закреплённые `golangci-lint` v2.14.0, `gosec` v2.29.0, `govulncheck` v1.9.0);
- `make test-race`, `make e2e-matrix-check`, `make redact-corpus-check`, тесты с `-tags we_firefox_mcp`, дополнительные fuzz-цели;
- `make ext-pilot-check` (bubblewrap) и `make check-external`;
- `make windows-check` (кросс-сборка Windows + Wine smoke) и `make build-linux-arm64`;
- `make docs` (TXT/ODT/PDF через `pandoc` и `weasyprint`).

Приватный комплект `../ai-rnd` в CI недоступен, поэтому `ai-docs-check`, `idea-check`, `debt-check`, `readme-check` и проверка внешних Markdown-ссылок печатают явный `SKIP` (локально с `../ai-rnd` они выполняются). `make tui-width-check` в CI без эмуляторов — `SKIP`.
