# Руководство по эксплуатации We Extend (`we`) 0.0.2

## Введение

`we` (We Extend) — локальный ИИ-агент в одном статическом исполняемом
файле: он читает и изменяет файлы рабочего каталога, запускает
shell-команды, работает с MCP-серверами и расширениями, использует
облачные и локальные модели. Агент действует от имени пользователя,
поэтому доступ к ресурсам хоста ограничен по умолчанию (см. «Права
доступа агента к ресурсам хоста»).

### TUI и CLI: паритет интерфейсов

Основной интерфейс для пользователя — интерактивный TUI: `we` на TTY
или `we tui`. В нем есть транскрипт, редактор, подсказки, диалоги
подтверждения, выбор модели и настроек, а команды вводятся с `/`.
CLI — дополнительный интерфейс для сценариев, пакетной обработки, CI и
автоматизации: те же операции доступны без интерактива через подкоманды
и флаги, а `we run` поддерживает машиночитаемый вывод.

Большая часть возможностей эквивалентна в TUI и CLI:

| Задача | TUI | CLI |
|---|---|---|
| Справка | `/help`, `/help <команда>` | `we --help`, `we help <команда>` |
| Команды по файлам | `/config`, `/models`, `/keys`, `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction` | `we <команда>` (дерево своего файла на TTY), `we <команда> <путь>` (чтение), `we <команда> <путь> <значение>` (запись), `we <команда> unset <путь>` (сброс), `we config show\|validate\|reload` |
| Модель и мастер | `/model`, `/models` | `we models`, `we models list`, `we models default-model <ref>` |
| Тарифы и энергия | `/models energy`, `/models calibrate` | `we models energy`, `we models calibrate` |
| Постановка задачи | ввод в редакторе TUI | `we run "<промпт>"`, `we -p "<промпт>"` |
| Права и режим | `/permissions`, `/config permission-mode <режим>` | `we permissions ...`, `we config permission-mode <режим>`, `we run --permission-mode ...`, `--full-access`/`--auto`/`--yolo` |
| Доверие проекту | `/trust` | `we trust ...`, `--approve`/`--no-approve` |
| Маскирование | `/redaction`, `/preview-request` | `we redaction ...`, `we run --preview-request` |
| MCP | `/mcp` | `we mcp ...` |
| Ключи | `/keys` | `we keys ...` |
| Сессии | `/session`, `/resume`, `/export`, `/import` | `we --resume`, `we session ...` |
| Рабочий каталог/проект | `/cd [путь]` | `we -C DIR ...`, `we --workdir DIR ...` |
| Расширения | `/ext list`, `/ext enable`, `/ext disable`, `/ext uninstall`, `/ext config` | `we ext list`, `we ext enable\|disable`, `we ext uninstall <имя> --yes`, `we ext config ...` |
| Индекс рабочего пространства | `/idx build\|check\|stats\|search\|sym\|refs\|file\|map\|docs\|export` | `we idx build\|check\|stats\|search\|sym\|refs\|file\|map\|docs\|export` (`/idx mcp` — только CLI: `we idx mcp`) |

Различия — в представлении и интерактивности: TUI показывает диалоги,
историю и подсказки и запрашивает подтверждение на каждое действие;
неинтерактивный CLI без подтверждающего интерфейса запрещает действия,
которые требуют `ask`/подтверждения (fail-closed), если для них нет
правила или режима `full-access`. Сессии, история, модель, права и
файлы конфигурации у TUI и CLI общие. Полный перечень slash-команд —
в разделе «TUI» и `/help`; команды CLI — в приложении A.

## Установка

`we` — один статический исполняемый файл. Установка = копирование `bin/we` в
каталог из `PATH` (например `~/.local/bin`); установщик, обязательные
файлы конфигурации и внешние рантаймы не требуются (zero-config).

```bash
make build
cp bin/we ~/.local/bin/we
we --version
```

Необязательная системная установка (только от root): `sudo make install`
(префикс по умолчанию `/usr/local`, переопределяется `PREFIX=`/`DESTDIR=`) —
устанавливает `we` в `bin`, внешние MCP-серверы в `share/we/mcp` (имя
команды без `/` ищется в `PATH`, затем в `~/.we/mcp` и `share/we/mcp`),
расширения и SKILL'ы в `share/we/{extensions,skills}`, man-страницы в
`share/man/man1`, документацию в `share/doc/we`; удаление —
`sudo make uninstall`.

### Звуковой ввод и вывод (Linux)

Звук в `we` — необязательное расширение `voice` (локальная диктовка и
озвучивание ответов); ядру `we` аудио-пакеты не нужны. Для звукового ввода
и вывода на Linux, в том числе в Debian/Ubuntu, установите:

```sh
sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl
# необязательный нативный проигрыватель PipeWire:
sudo apt install pipewire-bin
```

Проигрыватель: `paplay` для PulseAudio/PipeWire-Pulse, `aplay` для ALSA или
`pw-play` для чистого PipeWire (выбор — `we say-player`). Помощник
`we-voice-helper` из `extensions/voice/voice_helper.py` поместите в `PATH`,
например в `~/.local/bin/we-voice-helper`; `whisper-cli` с Silero VAD и
веса `ggml-base.bin` и `ggml-silero-v6.2.0.bin` (кэш `~/.cache/we-voice`)
устанавливаются отдельно — для одного озвучивания (`we say`, `we say-test`)
они не нужны, а для расшифровки аудиофайла (`/transcribe`, `we transcribe`)
нужны вместе с `ffmpeg`. Проверка: `we-voice-helper doctor`, `we say-test`,
`we voice-level`, `we transcribe --help`; подробности — в `SKILL.md` расширения `voice`. Объявленные
права уникальной установки `~/.we/ext/voice` выдаются автоматически
(zero-config); режим `/say-read` (`on`/`off`/`once`) хранится отдельно для
каждого workspace в `~/.we/ext-state/voice.json`. Расшифровка аудиофайла:
`/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] FILE` в
TUI (та же форма в CLI — `we transcribe …`) локально расшифровывает обычный
WAV/FLAC в новый UTF-8-файл (по умолчанию рядом с входом с суффиксом `.txt`)
с показом хода работы и отменой; существующий файл не перезаписывается,
исходный файл не изменяется. Озвучивание текстового файла в WAV без
воспроизведения — `/say --file FILE --out FILE.wav` (CLI `we say`).

## Быстрый старт

Кратчайший путь от установленного `we` до первой задачи в TUI:

1. Соберите и установите исполняемый файл (см. «Установка»).
2. Запустите `we` в каталоге проекта:

   ```bash
   cd /path/to/project
   we
   ```

   На TTY без аргументов `we` открывает TUI. При пустой конфигурации TUI
   показывает предупреждение и подсказки; выполните `/models`,
   чтобы настроить провайдера и модель (интерактивный мастер, ключ
   вводится скрыто). Мастер не запускается автоматически; `/help` доступен
   сразу.
3. Если в проекте есть `.we/`, `AGENTS.md`/`CLAUDE.md` или `agents/`,
   TUI спросит, доверять ли проекту: введите `y` или `n` (см. «Доверие к
   проекту»). Проектные ресурсы не загружаются без доверия.
4. Опишите задачу в редакторе и нажмите Enter. Когда агенту понадобится
   инструмент, появится общее меню доверия (`[approval] allow ...?`):
   `r` только чтение / `w` чтение+запись / `b` shell, затем `1` разово,
   `2` сессия, `3` проект, `4` глобально; для `r`/`w` выберите `c`
   (только этот ресурс) или `a` (все файлы и подкаталоги `**`).
   `d` запрещает, `Esc` назад, `?` справка. Подробнее — «Подтверждения
   действий в TUI».
5. Основные команды TUI: `/help` (справка), `/model` (активная модель
   сессии), `/config` (`config.yaml`), `/models` (провайдеры/модели),
   `/keys` (горячие клавиши), `/mcp`, `/permissions`, `/trust`, `/auth`,
   `/redaction`.
6. Для сценария или пакетной работы используйте CLI, например:

   ```bash
   we run --mode json "проверь тесты и верни JSONL-события"
   ```

## Первый запуск и конфигурация

Без конфигурации используются безопасные умолчания: режим прав `chat`,
маскирование чувствительных данных включено, а провайдер и модель не
заданы (конфигурация пустая). Выполните `/models` в TUI или
`we models` в CLI, чтобы добавить провайдера и модель.

Все настройки и состояние разложены по восьми командам, по одной на файл:
`config` (`config.yaml`), `models` (`models.yaml`), `keys`
(`keybindings.yaml`), `mcp` (`mcp.yaml`), `permissions`
(`permissions.yaml`), `trust` (`trust.yaml`), `auth` (`auth.yaml`),
`redaction` (`redaction.yaml`). В CLI это `we <команда>`, в TUI —
`/<команда>`; без аргументов на TTY открывается интерактивное дерево
своего файла (без TTY команда печатает usage и не зависает).
Путь листа даётся внутри своей команды, без префикса, ровно по схеме
файла: `we config theme`, `we config ui.lang`,
`we config permission-mode`, `we config limits.bash-timeout-ms`,
`we config redaction.policy`, `we config http-proxy`,
`we models default-model`, `we models providers.<name>.api`,
`we keys app.model.select`, `we mcp servers.<name>.url`,
`we permissions user.rules[].effect`,
`we trust decisions.<workspace>.decision`,
`we auth entries.<provider>.type`. Необязательный ведущий `/`
допускается.
В отдельных меню TUI и CLI на каждом уровне `TAB`/`Shift+Tab` циклически перебирают
варианты с `(i/N)`, `Enter` открывает/применяет, `Esc` возвращает/отменяет
без записи, ввод фильтрует. Старые команды и алиасы не активны:
`we config models ...`, `we config get <ветка:путь>`, `/config models`,
`/config config ...` возвращают ошибку с подсказкой канонической команды
без выполнения; движок поддерживает явные алиасы для возможного будущего
включения отдельным решением.

Прямые формы CLI (без глаголов `get`/`set`): `we <команда> <путь>` —
чтение, `we <команда> <путь> <значение>` — запись (значение с пробелами —
в кавычках; пустая строка — значение, не сброс), `we <команда> unset
<путь>` — сброс; `TAB` на пути подсказывает путь из каталога схемы, `TAB`
на значении показывает допустимые значения (`/config ui.lang <TAB>` →
`auto|ru|en`). `we config show [цель]`, `we config validate [цель]`,
`we config reload`. Операции команд: `we config
show|validate|reload`; `we models
list|add|edit|remove|provider|model|energy|calibrate`; `we keys
list|reset|--defaults|<action> <keys|default|disable>`; `we mcp
list|add|edit|remove|enable|disable|expose|probe|call|login|logout`;
`we permissions list|allow|deny|revoke|reset|read-all|all|mode`;
`we trust status|allow|deny|reset|list`; `we auth
status|set|login|logout|check|print-api-key|print-bearer-token`. Секреты
`auth` и `mcp` не показываются в общем `get`/`show`/`list`; явный вывод
credential — только операции `print-api-key`/`print-bearer-token`.

Интерактивный CLI повторяет мастер TUI на общем движке: на TTY
`we models` без аргументов (или с `--interactive`) проходит шаги
настройки провайдера и модели (предзаполнение, `Enter` сохраняет текущее
значение, `K/M`, скрытый ввод API key, цены/энергия, селектор по
умолчанию, probe; на шаге `provider` `TAB` предлагает
настроенные провайдеры, новое имя можно ввести свободно). На TTY
`we keys` без аргументов открывает интерактивный редактор
привязок. Вне TTY без `--interactive` команды не ждут ввода и возвращают
ошибку.

Создать конфигурацию:

```bash
we config init                    # ~/.we/config.yaml (YAML по умолчанию)
we config init --format json      # JSON — второй вариант
we config path                    # путь файла конфигурации
we --genconf                      # шаблон YAML в stdout
we config migrate                 # добавить новые ключи, сохранив значения и комментарии
we config validate
we config edit                  # открыть $VISUAL/$EDITOR (по умолчанию vi) и проверить
we config reset                   # удалить файлы конфигурации из каталога агента
```

Файловые операции (`init`, `path`, `migrate`, `edit`, `reset`) остаются в
CLI как обслуживание файлов; операции над опциями и командами доступны в
CLI и TUI. Глобальные флаги (`--agent-dir`, `-C`/`--workdir`, `--tui-mode`,
`--offline`, `--verbose`, `--log-level`, `--resume`) работают до команды;
`-C DIR`/`--workdir DIR` меняет рабочий каталог команды (паритет `/cd` в
TUI: `~`/`~/` раскрываются, `~user` отклоняется, цель — существующий
каталог, ошибка — код 2).

Все конфигурационные файлы `we` по умолчанию YAML; JSON поддерживается как
второй вариант (`config.json`, `auth.json`, `permissions.json`). Существующий
JSON читается и сохраняет формат при обновлении. Неизвестные ключи
конфигурации дают предупреждение (показывается `we config validate/show`) и
сохраняются при записи; `strict-config: true` или
`WE_STRICT_CONFIG=true` включает fail-closed ошибку вместо предупреждения.

Собственные YAML/JSON-файлы используют ключи и теги в `kebab-case`
(`config.yaml`, `models.yaml`, темы, манифесты расширений, библиотеки
redaction). Старые ключи `camelCase`/`snake_case` принимаются как алиасы на
чтение и переписываются в канонический `kebab-case` командой `we config
migrate` или при следующей записи; значения и комментарии сохраняются.

### pi-совместимые настройки ресурсов

`config.yaml` принимает pi-совместимые ключи ресурсов и применяет их в
рантайме в `we run`, `we tui`, `we ext ...`, `we mcp ...` и `we doctor`:
`extensions.dir` и `paths.extension-dir` переопределяют каталог обнаружения
пользовательских расширений (побеждает `extensions.dir`), `extensions.paths`
добавляет явные локальные файлы/каталоги расширений с семантикой
`-e/--extension`, `extensions.sources` и `extensions.catalogs` добавляют
локальные корни обнаружения, `extensions.enabled`/`extensions.disabled`
фильтруют включённые расширения вместе с `extensions.yaml` (побеждает
`disabled`; непустой `enabled` включает только перечисленные расширения), а
`extensions.default-permissions` предоставляет перечисленные имена
способностей (`fs`, `net`, `exec`, `secrets`, `model`, `agent`, `session`,
`storage`, `events`, `ui`, `config`) дополнительно к правам манифеста (записи
манифеста приоритетнее; неизвестные имена дают предупреждение и игнорируются).
Нелокальные источники (`npm:`, `git:`, `http(s)://`, `ssh://`) пропускаются
с предупреждением, потому что `we` никогда не скачивает пакеты и не запускает
Node (`D-48`). `paths.agent-dir` задаёт эффективный каталог агента для
ресурсов, состояния, сессий и диагностики, когда `--agent-dir`/`WE_AGENT_DIR`
не заданы; расположение самого файла конфигурации остаётся прежним.

`packages` перечисляет локальные каталоги пакетов, разрешаемые относительно
каталога агента (поддерживаются `~` и абсолютные пути): обнаруживаются
стандартные подкаталоги `extensions/`, `skills/`, `prompts/` и `themes/`,
учитывается объект `pi` в `package.json` (с простыми шаблонами `*`),
`autoload: false` пропускает автоматическую загрузку, а списки
`extensions`, `skills`, `prompts` и `themes` пакета фильтруют его ресурсы.
`skills`, `prompts` и `themes` добавляют явные локальные пути ресурсов как для
`we run`, так и для `we tui`.

### Провайдеры и модели

```bash
we models provider add local --api ollama --base-url http://localhost:11434
we models model add local llama3.1 --name "Llama 3.1" --tools
we models model default local/llama3.1
we models default-model last       # последняя выбранная модель (last-model)
we models default-model default    # явная ссылка по умолчанию (без встроенной модели)
we models default-model auto       # первая настроенная модель в детерминированном порядке
we models list
we models list --json
we --list-models local   # быстрый поиск модели (как we models list)

# Мастер и credentials (секрет читается скрыто или из stdin, без эха и без записи в файл конфигурации)
we auth status --json       # статус ключей провайдеров
we auth check --json        # проверить наличие ключей провайдеров
echo "$OPENAI_API_KEY" | we auth set --provider openai --api-key-stdin
we auth print-api-key --provider anthropic   # явный вывод, без логов
echo "$OPENAI_API_KEY" | we models add \
  --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin
we models add ... --probe   # опциональная проверка доступности после сохранения (TUI-мастер тоже проверяет)
```

В 0.0.1 команда `auth` управляет API-ключами в `auth.yaml` (0600);
`we auth set`/`login` сохраняет API-ключ, `print-bearer-token`
печатает эффективный ключ, `print-api-key` — API-ключ. На TTY `set`/`login`
запрашивает ключ скрыто (без эха, `internal/cliui.ReadSecret`); для пайпа
используйте `--api-key-stdin`; `status`/`check` и общий `show`/`list`
секреты не показывают. В TUI секреты вводятся скрыто через `/auth`.
OAuth-потоки LLM-провайдеров и refresh отложены после 0.0.1 (`D-51`); MCP
OAuth остаётся по `D-35`.

Ссылка на модель: `provider/model[:thinking]`. Секреты хранятся в
`~/.we/auth.yaml` (0600) или переменных окружения провайдеров
(`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`
или собственной `api-key-env`).

### Подключение облачной и локальной модели: три способа

Доступ к модели добавляется любым из трёх способов; результат одинаков —
провайдер и модель в `~/.we/models.yaml`, ключ в `~/.we/auth.yaml` (0600)
или переменной окружения.

#### Мастер в TUI

Запустите `we` и выполните `/models` (или `/models add`): интерактивный
мастер `Setup wizard` последовательно спрашивает `provider` (имя
провайдера; `TAB` подставляет настроенные), `api` (`anthropic-messages`,
`openai-completions`, `google-generative-ai`, `ollama`), `base-url`,
`provider-proxy`, `provider-tls-insecure`, `model`, `proxy`,
`tls-insecure`, `name`, `context-window`,
`max-tokens`, `thinking`, `tools`, `api_key` (скрытый ввод; пусто —
сохранить существующий ключ), `pricing` (1 — облачный тариф, 2 —
локальная энергия, 3 — пропустить), затем `save` (`Y`/`last`/`default`/
`auto`/`n`). `Enter` принимает предложенное значение в скобках, `Esc`
отменяет шаг без записи; после сохранения мастер проверяет достижимость
(`probe`) и печатает итог в транскрипте.

#### Команды CLI

```bash
# opencode.ai — API Anthropic Messages
echo "$OPENCODE_GO_API_KEY" | we auth set --provider opencode-go --api-key-stdin
we models provider add opencode-go --api anthropic-messages \
  --base-url https://opencode.ai/inference/go/anthropic
we models model add opencode-go deepseek-v4.1-flash --name "DeepSeek V4.1 Flash" \
  --context-window 1M --max-tokens 32K --thinking --tools

# deepseek.com — OpenAI-совместимый API
echo "$DEEPSEEK_API_KEY" | we auth set --provider deepseek --api-key-stdin
we models provider add deepseek --api openai-completions \
  --base-url https://api.deepseek.com
we models model add deepseek deepseek-chat --name "DeepSeek Chat" \
  --context-window 128K --max-tokens 8K --tools

# локальный OpenAI-совместимый сервер в локальной сети (пример: bigpc и backpc)
we models provider add bigpc-q4 --api openai-completions \
  --base-url http://[fd00::20]:18020/v1
we models model add bigpc-q4 qwen4-35b-a3b --name "Qwen4-35B-A3B (bigpc)" \
  --context-window 256K --max-tokens 32K --thinking --tools
we models provider add backpc-q4 --api openai-completions \
  --base-url http://[fd00::21]:18030/v1
we models model add backpc-q4 qwen4-35b-a3b --name "Qwen4-35B-A3B (backpc)" \
  --context-window 128K --max-tokens 32K --thinking --tools

# модель по умолчанию и проверка
we models default-model opencode-go/deepseek-v4.1-flash
we models list
we auth check
```

#### Правка models.yaml и auth.yaml

Тот же результат достигается ручной правкой файлов (формат — по
комментариям из go doc, `we config validate` проверит схему):

```yaml
default-model: deepseek/deepseek-chat
providers:
  opencode-go:
    api: anthropic-messages
    base-url: https://opencode.ai/inference/go/anthropic
    models:
      deepseek-v4.1-flash:
        name: DeepSeek V4.1 Flash (opencode.ai)
        context-window: 1000000
        max-tokens: 32768
        thinking: true
        tools: true
  deepseek:
    api: openai-completions
    base-url: https://api.deepseek.com
    api-key-env: DEEPSEEK_API_KEY
    models:
      deepseek-chat:
        name: DeepSeek Chat (deepseek.com)
        context-window: 128000
        max-tokens: 8192
        tools: true
  bigpc-q4:
    api: openai-completions
    base-url: http://[fd00::20]:18020/v1
    models:
      qwen4-35b-a3b:
        name: Qwen4-35B-A3B (bigpc, локальная сеть)
        context-window: 262144
        max-tokens: 32768
        thinking: true
        tools: true
  backpc-q4:
    api: openai-completions
    base-url: http://[fd00::21]:18030/v1
    models:
      qwen4-35b-a3b:
        name: Qwen4-35B-A3B (backpc, локальная сеть)
        context-window: 131072
        max-tokens: 32768
        thinking: true
        tools: true
```

Ключи облачных провайдеров — в `~/.we/auth.yaml` (0600), по записи на
провайдера (`opencode-go`, `deepseek`):

```yaml
deepseek:
  type: api_key
  key: <секрет>
```

Вместо `auth.yaml` можно задать переменную окружения (`api-key-env` или
стандартную `DEEPSEEK_API_KEY`/`OPENCODE_GO_API_KEY`). Локальным
OpenAI-совместимым серверам в локальной сети ключ обычно не нужен;
адреса `[fd00::20]`/`[fd00::21]` и имена `bigpc`/`backpc` — условный
пример. `we models list` и `we auth check` показывают итог без секретов.

#### Локальная модель без настройки

Если в `~/.we/models.yaml` нет ни одной модели, `we` сам подбирает
локальный LLM на loopback и регистрирует провайдер `local`:

1. Ollama — опрос `GET /api/tags` по `WE_OLLAMA_URL` (по умолчанию
   `http://127.0.0.1:11434`);
2. OpenAI-совместимый сервер (llama.cpp) — опрос `GET /v1/models` по
   `WE_LLAMACPP_URL` (по умолчанию `http://127.0.0.1:8080/v1`);
3. Уже запущенный `we-minillm` — опрос `GET /v1/models` по
   `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`); сервер с
   `owned_by: we-minillm` используется повторно, второй процесс не
   запускается;
4. `we-minillm serve` — запускается как дочерний процесс, только если
   `we-minillm` ещё не запущен, найден исполняемый файл `we-minillm`
   (`WE_MINILLM_BIN`, рядом с `we` или в `PATH`) и веса
   `WE_MINILLM_MODEL` или самый свежий каталоговый `*.gguf` в
   `<agentDir>/models` / `~/.we/models` (`Qwen3-0.6B-Q4_K_M.gguf`,
   `Qwen3-1.7B-Q4_K_M.gguf`, `Qwen3-4B-Q4_K_M.gguf`).

`WE_LOCAL_LLM` задаёт режим: `auto` (по умолчанию), `off` (отключить
автоматический fallback), `ollama`, `llamacpp`, `minillm`. Опросам
доступны только loopback-адреса. Если выбран источник `we-minillm`
(уже запущенный или порождённый), `default-model` (когда пуст)
заполняется ссылкой `we/minillm`, а сама модель доступна как
runtime-псевдомодель `we/minillm`; источники Ollama и llama.cpp
по-прежнему дают провайдер `local/<модель>`.

```bash
make build-minillm                  # bin/we-minillm (отдельный модуль, только Linux)
we-minillm models                   # каталог моделей: qwen3-0.6b, qwen3-1.7b, qwen3-4b
we-minillm download                 # веса Qwen3-0.6B Q4_K_M (Apache-2.0) в ~/.we/models
we-minillm download -model qwen3-1.7b
we-minillm serve                    # OpenAI-совместимый API на 127.0.0.1, контекст 16384
```

`we-minillm download` печатает источник (URL), размер, SHA-256 и путь
назначения; при сбое — подсказку ручной загрузки: тот же URL, путь и
проверку `sha256sum`, чтобы файл можно было скачать `curl`/`wget` (при
необходимости через прокси) и положить в каталог моделей.

#### Явный выбор `we/minillm`

Runtime-псевдомодель `we/minillm` (провайдер `we`, API
`openai-completions`, контекст 16384 по умолчанию) живёт только в памяти
процесса: она не записывается в `~/.we/models.yaml` и не появляется в
`/model`, `/models` и `we models list`; имя провайдера `we` в
`models.yaml` зарезервировано. Псевдомодель резолвится только при
доступном `we-minillm` (уже запущенном или запускаемом из исполняемого
файла и весов).

```bash
we minillm               # статус доступности we/minillm и we-minillm (код 0/1)
we run --minillm "..."   # явно выбрать we/minillm, независимо от models.yaml
we tui --minillm         # то же для TUI
we run --minillm --minillm-full --minillm-context 16384 "..."
```

- `/minillm [on|status|off] [-c N|--context N] [--full]` в TUI: `on` или
  без аргументов включает `we/minillm` в текущей сессии (при
  необходимости запускает `we-minillm serve` с выбранным контекстом),
  `status` показывает доступность без запуска процесса, `off` возвращает
  настроенную по умолчанию модель; `models.yaml` и `last-model` не
  изменяются.
- **Компактный профиль по умолчанию.** Пока активна `we/minillm`, `we` не
  отправляет `AGENTS.md`/`CLAUDE.md`, каталог навыков и схемы инструментов —
  статический промпт занимает ~0,7 тыс. токенов вместо ~9,7 тыс. (вместе с
  краткой двуязычной справкой о `we`: настройка облачной модели, файлы
  состояния, команды TUI и `we handbook`); полный профиль возвращает
  `--full` (TUI) или `--minillm-full` (`we run`/`we tui`).
  `-c N`/`--context N` и `--minillm-context N` (512..32768) задают окно
  контекста (по умолчанию 16384; уже запущенный сервер сохраняет своё).
- **Загрузка только с согласия.** Если исполняемый файл `we-minillm` есть,
  а веса не скачаны, `/minillm` спрашивает `y/N` (`y` — модель по
  умолчанию, номер `2`/`3` — `qwen3-1.7b`/`qwen3-4b`, `n` — отказ); первый
  запуск `we tui` при пустом `models.yaml` задаёт тот же вопрос один раз.
  Неинтерактивный `we run` веса не скачивает.
- `WE_LOCAL_LLM=off` отключает только автоматический fallback: явные
  `/minillm`, `we minillm` и `--minillm` продолжают работать.
- `we-minillm` принимает идентификатор модели `minillm` как алиас
  обслуживаемой модели (`/v1/chat/completions` и `/v1/models/minillm`);
  `/v1/models` содержит поле `context_window`.
- `make install` собирает и устанавливает `we-minillm` рядом с `we`
  (`$(BINDIR)/we-minillm`), `make uninstall` удаляет его (только Linux);
  порождённый `we-minillm` завершается при выходе `we`, уже запущенный —
  переиспользуется и не останавливается; `we run --preview-request
  --minillm` процесс не запускает.

### HTTP и SOCKS5 прокси

Прокси можно задать глобально (`http-proxy` в `config.yaml`), для
провайдера (`providers.<name>.proxy`) или для модели
(`providers.<name>.models.<id>.proxy`); приоритет: модель > провайдер >
глобальный, пустое значение наследует следующий уровень. Форматы:
`http://user:password@host:port` (порт по умолчанию 3128) и
`socks5://user:password@host:port` (порт по умолчанию 1080); анонимный
прокси — без `user:password@`. Если прокси не задан, действуют
`HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`. В TUI `/models` и `/config`
показывают форматы и порты по умолчанию, пароль не эхоится.

```bash
we config http-proxy http://user:password@proxy.example:3128
we models provider edit cloud --proxy socks5://user:password@proxy.example:1080
we models model edit cloud gpt-4o-mini --proxy http://127.0.0.1:3128
we models add --provider cloud --model gpt-4o-mini --proxy socks5://127.0.0.1:1080
```

### Проверка TLS для самоподписанного шлюза (`tls-insecure`)

Если внутренний шлюз LLM доступен только по HTTPS с самоподписанным
сертификатом, проверку сертификата можно отключить **явно** для
конкретного провайдера или модели: булев ключ `tls-insecure` (по
умолчанию `false`) в `models.yaml` — `providers.<name>.tls-insecure`
и `providers.<name>.models.<id>.tls-insecure`. Эффективное значение —
провайдер ИЛИ модель (флаг провайдера наследуется его моделями).
Глобального ключа в `config.yaml` и переменных окружения нет; флаг
действует только на LLM-запросы этого провайдера/модели (не на
`web_search`/`web_fetch` и MCP). При включённом флаге `we` пишет
предупреждение в лог и в `we doctor`, а `we models list --json`
показывает `tls-insecure`.

```bash
we models provider edit gw --tls-insecure
we models model edit gw gpt-6.3-astra --tls-insecure
we models add --provider gw --model gpt-6.3-astra --provider-tls-insecure --tls-insecure
we config models.providers.gw.tls-insecure true
we config unset models.providers.gw.tls-insecure
```

### Тарифы и энергия моделей

Цены облачных моделей и параметры энергии локальных моделей задаются в
`models.yaml` (и дублируются в `we models list --json`): `input-cost`,
`output-cost`, `cache-read-cost`, `cache-write-cost` — цена за 1M токенов;
`currency` — код валюты (по умолчанию USD); `power-watts` — мощность
GPU/CPU или измеренная мощность; `energy-price-kwh` — цена электроэнергии
за кВт·ч; `energy-j-per-token` — калиброванное потребление в Дж/токен.
Поля можно задать флагами `we models model add|edit` (или
`we models add|edit`), интерактивным мастером `/models` и
командами `we models energy` и `/models energy`.
Мастер `/models` также спрашивает необязательные `context-window`
(токены контекста), `max-tokens` (максимум выхода), `thinking` и `tools`
(булевы способности); размеры принимают суффиксы `K`/`M` без учёта
регистра (например `130K`, `1M`, `1.5M`) в мастере и во флагах
`we models model add|edit`/`we models add|edit`. Для новой модели
`context-window`/`max-tokens` показывают значения по умолчанию
`131072`/`32768` в скобках — `Enter` принимает их, а `0`/`none`/`-`
оставляет поле незаданным; `thinking`/`tools` по умолчанию `false`,
`Enter` принимает значение, явный `true`/`false` задаёт/снимает
способность. Для существующей модели поля предзаполнены текущими
значениями (`Enter` сохраняет). Подсказки цен явно означают цену за 1M
токенов (не окно контекста). Повторный `/models` (или
`/models edit`) редактирует текущую модель: поля
предзаполнены текущими значениями, `Enter` сохраняет старое значение,
новый ввод обновляет только это поле, пустой API key сохраняет
существующий credential, а селектор `last`/`default`/`auto` при `Enter`
не заменяется явной ссылкой.
Калибровка `we models calibrate` выполняет детерминированный
needle-benchmark, проверяет ответ, считает медиану
`power-watts × duration / total_tokens` и сохраняет её в `models.yaml`.
Если задан `energy-j-per-token`, энергия считается по токенам и имеет
приоритет над `power-watts`; при наличии `energy-price-kwh` энергия
переводится в валюту. Для облачных моделей длительность калибровки
включает сеть, поэтому она предназначена для локальных моделей.

```bash
we models model add cloud m1 --input-cost 0.30 --output-cost 1.20 --currency USD
we models energy backpc-q4/qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15 --currency USD
we models energy backpc-q4/qwen4-35b-a3b --energy-j-per-token 4.2
we models calibrate backpc-q4/qwen4-35b-a3b --power-watts 220 --runs 3
```

| Поле | Назначение |
|---|---|
| `input-cost`, `output-cost`, `cache-read-cost`, `cache-write-cost` | цена за 1M токенов (вход, выход, чтение/запись кэша) |
| `currency` | код валюты для расчёта стоимости (по умолчанию `USD`) |
| `power-watts` | мощность для оценки энергии по длительности вызова |
| `energy-price-kwh` | цена электроэнергии за кВт·ч |
| `energy-j-per-token` | калиброванная энергия на токен (Дж/токен) |

### Лимиты ресурсов

Настраиваемые лимиты задаются секцией `limits` в `config.yaml` и меняются
через `we config limits.<ключ>` (чтение), `we config limits.<ключ>
<значение>` (запись) и `we config unset limits.<ключ>` (сброс):

```yaml
limits:
  bash-timeout-ms: 30000          # таймаут shell по умолчанию (timeout_ms может изменить до 10m)
  bash-max-output-bytes: 65536    # лимит вывода shell (буферизация с ограничением)
  read-max-bytes: 262144          # лимит инструмента read
  search-max-lines: 200           # лимит совпадений grep
  llm-timeout-seconds: 90         # провайдер: суммарный бюджет (не-streaming), ожидание заголовков/idle потока (streaming)
  extension-timeout-seconds: 5    # таймаут start/register/invoke расширений
  session-max-tokens: 0           # 0 = без лимита; остановка с явной ошибкой
  session-max-cost: 0             # 0 = без лимита (в настроенной валюте)
  session-max-duration-seconds: 0 # 0 = без лимита wall-clock
  parallel-subagents: 4           # параллельные вызовы agent (1 = последовательно)
  bash-memory-mb: 0               # 0 = без лимита; ulimit -v для shell-команд
  bash-process-max: 0             # 0 = без лимита; ulimit -u для shell-команд
  bash-file-size-mb: 0            # 0 = без лимита; ulimit -f для записи shell
```

`limits.llm-timeout-seconds` (или `timeout.request-ms`) задаёт суммарный
бюджет не-streaming запроса, а для streaming — базовый бюджет ожидания
подключения/заголовков и простоя между событиями потока: активный поток с
идущими дельтами не обрывается по суммарному времени; `timeout.connect-ms`
ограничивает подключение/TLS, `timeout.idle-ms` — простой между событиями
(0 = бюджет запроса), `timeout.header-max-ms` — потолок эскалации бюджета
заголовков (0 = 300000 мс). Таймаут ожидания заголовков до получения
первых байт/дельт повторяется в пределах `retry.max-retries` (по умолчанию 2)
с backoff/отменой; после каждого header-таймаута бюджет заголовков
удваивается до `timeout.header-max-ms` (по умолчанию 300000 мс = 300 с);
простой потока (`stream idle`) и ошибки после первой дельты не
повторяются. `max-steps` — мягкая контрольная точка шагов: при
достижении окна продуктивная работа продолжается автоматически следующим
окном с инструментами (статус `Step checkpoint (...)`), а не
останавливается; жёсткие пределы — `session-max-tokens`/`cost`/`duration`,
лимиты инструментов, progress stall, ошибка провайдера после ретраев и
отмена пользователем. Каждый ход завершается типизированным исходом
(`completed`, `progress_stall`, `budget_exhausted`, `session_limit`,
`provider_error`, `protocol_error`, `user_aborted`, `error`) и сохраняет
его в сессии (`run-outcome`); ошибки провайдера классифицируются на
границе `internal/llm`.

После коротких повторов автовозобновление повторяет только текущий подготовленный
запрос при временной недоступности провайдера и отсутствии вывода (включая скрытые
рассуждения, фрагменты вызова инструмента и статистику использования). Оно не
перезапускает инструменты, не продолжает оборванный поток и не восстанавливает ход
после остановки процесса. Провайдер может тарифицировать несколько попыток.
Локальные интервалы по умолчанию — 1, 2, 4 и далее 5 минут; более поздний срок
провайдера имеет приоритет. CLI и RPC без другого дедлайна допускают повторы в
течение 15 минут от первого подходящего сбоя за ход. Уже допущенные запросы
сохраняют штатные таймауты. Отмена: Esc в TUI (из вкладки субагента сначала
вернитесь в основную), Ctrl+C в CLI, `abort` в RPC. Текстовый статус идёт в stderr;
JSONL/RPC передают `retry` с `phase: provider_auto_resume`.

Только в пользовательском файле конфигурации `provider-auto-resume.delay` и
`provider-auto-resume.max-delay` принимают длительности с единицами (от 1s до 24h,
начальный интервал не больше максимума). Пропуск, числовой `0` и строки `"0"`
и `"0s"` дают соответственно значения по умолчанию 1m/5m. Отключение:
`we config config:provider-auto-resume.disable true` или
`/config provider-auto-resume.disable true`, затем перезапуск `we`; `reload`
недостаточно. `retry.enabled: false` отключает короткие и длинные повторы.
Если провайдер требует ждать больше 30 секунд, короткий повтор пропускается,
даже если `retry.max-delay-ms` или `retry.provider.max-retry-delay-ms` заданы выше.
Следующая допустимая фаза соблюдает этот срок без сокращения.
Независимая настройка `auto-continue-at-usage-limit` по умолчанию выключена.

## Запуск задач

```bash
we -p "объясни структуру проекта"
we run "запусти тесты и исправь ошибки"
we run --model local/llama3.1 --auto "приведи код в порядок"  # --auto = full-access
we run -c "продолжи последнюю сессию"
we run --no-session "разовый вопрос"
we run @README.md "кратко опиши файл"  # @file и stdin как источник промпта
we run --system-prompt prompt.txt --append-system-prompt "Be concise" "вопрос"
we run --tools read,grep "вопрос"  # allowlist; -bash / --exclude-tools; --no-tools
we run --no-context-files "вопрос"  # не читать AGENTS.md/CLAUDE.md проекта
we run --mode json "дай JSONL-события"  # машиночитаемый вывод (stdout — только JSONL)
# RPC: JSONL-команды initialize/prompt/abort/shutdown на stdin, ответы/события на stdout
# В TUI ответы Anthropic/OpenAI приходят потоково (thinking/text видны по мере поступления; при --mode json — message_update)
```

В текстовом выводе `we run` в терминал (TTY) Markdown ответа рендерится по
ширине терминала, включая Unicode-арт Mermaid по режиму `markdown.mermaid`;
в пайпах, файлах и режимах `--mode json/rpc` выводится исходный текст без
рендеринга. Если расширение подписано на событие `response_presented` и
запустило локальную задачу (например, озвучивание ответа при `we say-read on`),
однократный CLI-запуск ждёт её завершения до 5 минут, чтобы звук не обрывался
выходом процесса.

Несколько команд в одной командной строке выполняются последовательно через
`-then`/`--then` (один или два ведущих дефиса — соглашение пакета `flag` Go):
`we say-read once --then say-test`. При ненулевом коде возврата
предыдущей команды следующая не запускается; итоговый код — код первого
неуспешного сегмента. После `--` токен `-then`/`--then` считается обычным
аргументом.

Длинные опции встроенных CLI-команд и TUI slash-команд следуют
соглашению пакета `flag` Go: один или два ведущих дефиса эквивалентны
(`-html` то же, что `--html`, `-path FILE`/`-path=FILE` — что
`--path FILE`/`--path=FILE`). Одиночный `-` остаётся операндом, `--`
завершает разбор опций.

### Системный промпт

Системный промпт собирается ядром из секций в фиксированном порядке:

1. Преамбула — роль, правило «читать перед правкой», краткий итог.
2. `# Tools` — короткие правила по фактическому набору инструментов; схемы инструментов не дублируются (они в поле `tools` запроса).
3. `# Project instructions` — содержимое `AGENTS.md`/`CLAUDE.md` от рабочего каталога вверх; `--no-context-files` отключает.
4. Дополнение `--append-system-prompt` (если задано).
5. `# Skills` — каталог `<available_skills>` с именем, описанием и путём скила при наличии инструмента `read`.
6. `# Model` — одна строка с именем, id и провайдером модели.
7. `# Environment` — `Working directory`, `Platform`, `Date` (`YYYY-MM-DD`). Только main-сессия TUI при доступном протоколе inline-изображений добавляет сюда одну короткую подсказку: синтаксис `![alt]` с путём или URL в круглых скобках, точный протокол и форматы — для Kitty graphics только PNG, для iTerm2 PNG/JPEG/GIF — и что остальные форматы не отображаются; в полноэкранном режиме также загрузку веб-изображения по клику или `Alt+I`. Без поддержки графики, в CLI/RPC и у субагентов этой строки нет — системный промпт изображениями не дополняется. Main-сессия TUI (fullscreen и regular) также добавляет одну короткую подсказку о рендеринге: Mermaid-диаграммы в fenced-блоках `mermaid` отображаются отрендеренными (при `markdown.mermaid: off` подсказки нет). При известной ширине терминала подсказка дополнительно называет фактическое число колонок и правило раскладки: при `100` колонках и более умещаются горизонтальные раскладки (LR), ниже — предпочтительны вертикальные (TD) и короткие подписи; до первой отрисовки ширина не упоминается. Markdown и LaTeX-математика тоже рендерятся, но в промпте не упоминаются — модели выводят их без подсказки (протокол `0091`). В CLI/RPC и у субагентов подсказки о рендеринге нет; `--system-prompt` заменяет обе подсказки.
8. `# Redaction` — контракт подстановок при включённом маскировании: подстановки передаются в аргументах инструментов дословно, без попыток угадать или придумать значения.

`--system-prompt` заменяет встроенный блок (пп. 1–3, 6–7), сохраняя дополнение, скилы и `# Redaction`. Точный запрос без отправки показывает `we run --preview-request` в CLI и `/preview-request` в TUI.

Инструменты на старте задаются `tools.default-tools` (или pi-совместимым верхнеуровневым `default-tools`): обычные имена заменяют встроенный набор, записи `+name`/`-name` добавляют или убирают инструменты и не смешиваются с обычными именами; `tools.allow`/`tools.deny` корректируют выбор, а `--tools` переопределяет или уточняет его на запуск (`we config tools.default-tools read,bash`).

По умолчанию действует режим `chat`: ни один инструмент (чтение/запись/
команды/сеть/расширения) не выполняется без явного разрешения. В
интерактивном TUI (`we tui`) на действие предлагается выбор: разово (`o`),
до конца сессии (`s`), для проекта (`p`), глобально (`g`) или отказ (`d`);
подробности — в разделе «Права доступа агента к ресурсам хоста». В
неинтерактивном режиме без подтверждения действия запрещаются.

## Права доступа агента к ресурсам хоста

Агент выполняет действия от имени пользователя, поэтому доступ к
ресурсам хоста (файлам, shell-командам, сети, расширениям и MCP)
ограничен и по умолчанию требует подтверждения. Права общие для TUI и
CLI; настройки и правила можно смотреть и менять в обоих интерфейсах.

### Режимы прав

| Режим | Что разрешено без подтверждения | Когда использовать |
|---|---|---|
| `chat` (по умолчанию) | ничего; каждый инструмент требует явного правила или подтверждения | первое знакомство, недоверенные проекты |
| `ask` | чтение в workspace (`read`, `grep`, `find`, `ls`, `idx`, `handbook`) | исследование и чтение кода |
| `accept-edits` | чтение и правка файлов (`write`, `edit`) в workspace | активная работа с кодом, команды под подтверждением |
| `full-access` | все инструменты без подтверждений; защита от повышения привилегий и managed policy сохраняются | только осознанно, в изолированном окружении |
| `all` | то же, что `full-access` | краткая директива-алиас `full-access` |
| `read-all` | то же, что `ask`: все операции чтения (`read`, `grep`, `find`, `ls`, `idx`, `handbook`) без подтверждения, запись/команды требуют подтверждения | краткая директива-алиас `ask` |

Режим задаётся так:

- в TUI: `/config permission-mode <режим>` сохраняет и сразу
  применяет режим (та же настройка доступна в дереве `/config`);
- в CLI: `we permissions mode <режим>` и
  `we config permission-mode <режим>` сохраняют
  `permission-mode`, `we run --permission-mode <режим>` и
  `we tui --permission-mode <режим>` задают режим запуска;
  `--full-access`, `--yolo` и `--auto` равны `full-access` для запуска
  (с предупреждением);
- алиасы-директивы: `read-all` равен `ask`, `all` равен `full-access`;
  они принимаются в `--permission-mode`, `we permissions mode`,
  `we config permission-mode`, `WE_PERMISSION_MODE` и
  `permission-mode` файла конфигурации (в конфигурации нормализуются к
  `ask`/`full-access`);
- переменная `WE_PERMISSION_MODE` переопределяет режим для запуска;
- `we config permission-mode` (чтение/запись/`unset`) работает с теми же
  значениями и алиасами.

### Подтверждения действий в TUI

Когда выбранный режим или правило требует подтверждения, TUI открывает
общее меню доверия с `[approval] allow <инструмент> "<ресурс>"?`:

- доступ: для `read/grep/find/ls/idx/handbook` выберите `r` только чтение или `w`
  чтение+запись; для `write/edit` чтение+запись выбирается автоматически;
  для `bash` shell выбирается автоматически (шага файлов нет);
- область: `1` разово (только текущий вызов), `2` сессия,
  `3` проект (`~/.we/permissions.yaml`), `4` глобально (все проекты);
- файлы (только read/write, кроме `1`): `c` только этот ресурс (точный
  ресурс из текущего запроса), `a` все файлы и подкаталоги (`**`);
- `d` запрещает, `Esc` возвращает назад, `?` показывает полную справку;
  горячие клавиши в самом меню, в этой справке (`r`/`w`/`b`, `1`..`4`,
  `c`/`a`, `d`, `Esc`, `?`, `l`/`x`/`0`/`m`) и ответы `y`/`n` в вопросе
  доверия выделяются контрастными цветами темы (жирный `accent` для
  клавиш меню/справки, `success`/`error` для `y`/`n`); цвета берутся из
  активной темы, plain/`NO_COLOR` остаётся читаемым без ANSI.

Область и покрытие меню доверия:

- `1` разово — только текущий вызов, в файл не сохраняется.
- `2` сессия — правило в памяти до конца сессии.
- `3` проект — правило для текущего workspace в `~/.we/permissions.yaml`.
- `4` глобально — правило для всех проектов пользователя.
- `r` только чтение — `read/grep/find/ls/idx/handbook`; `w` чтение+запись — они же
  плюс `write/edit`; `b` shell — `bash`.
- Для `r`/`w` с областью `2`/`3`/`4`: `c` разрешает только точный ресурс
  из запроса (например, `src/a.txt` или `src`), без других файлов и
  подкаталогов; `a` разрешает `**` — все файлы и подкаталоги
  workspace/проекта безусловно в выбранной области (`4` глобально — все
  проекты пользователя).
- Для `bash` шага файлов нет: область `2`/`3`/`4` разрешает `bash *`
  (все bash-команды) на сессию/проект/глобально; команды выполняются в
  workspace проекта и его подкаталогах (`4` глобально — все проекты
  пользователя). `1` выполняет только текущую команду один раз.
- Guard hard-deny и managed policy продолжают действовать; проектный
  `.we/permissions.yaml` может только сужать права.

`/permissions` открывает команду правил (`permissions.yaml`)
(`list|allow|deny|revoke|reset|read-all|all`); ответ Approval показывает
выбранную схему и применяет её через тот же сервис, поэтому следующий
подходящий вызов не спрашивает снова.

В неинтерактивном запуске (`we run`, перенаправленный ввод) подтверждать
некому, поэтому действия, которым нужен `ask`, запрещаются
(fail-closed): задайте правило `allow`, выберите подходящий режим или
используйте `--full-access`.

### Правила allow/ask/deny и области

Правило задает инструмент (имя или маску `*`/`?`), ресурс (команду,
путь, хост; маски) и эффект: `allow` — разрешить без вопроса, `ask` —
спрашивать, `deny` — запретить. Если совпало несколько правил, действует
порядок `deny` > `ask` > `allow`. Области хранения:

- `once` — только один вызов (в файл не пишется);
- `session` — до конца текущей сессии (в памяти);
- `project` — для конкретного workspace (канонический путь) в
  `~/.we/permissions.yaml` (`permissions.json`, 0600);
- `user` — для всех проектов пользователя (там же).

Короткие директивы для типовой работы:
`we permissions read-all` и `we permissions all` (те же имена
работают как аргумент `allow`/`deny`/`revoke` и в TUI
`/permissions read-all`/`all`).
`read-all` раскрывается в `allow`-правила для `read`, `grep`, `find`, `ls`, `idx`, `handbook`
с ресурсом `**` (все файлы и подкаталоги workspace); `all` — для всех
встроенных инструментов (`read`, `write`, `edit`, `bash`, `grep`, `find`,
`ls`, `idx`, `handbook`) с `**`. Область задаётся `--scope session|project|user` (по
умолчанию `project`); `revoke read-all`/`all` удаляет такие правила,
`deny` создаёт запреты. Инструмент `idx` регистрируется только при хотя бы
одном включённом провайдере индекса; см. раздел «Индекс рабочего пространства».
Guard hard-deny (секреты, защищённые пути,
повышение привилегий) и managed policy продолжают действовать; для
полного обхода используйте режим `all`/`full-access` с предупреждением.

Проектный `.we/permissions.yaml` (после доверия проекту) может только
сужать права: допустимы `deny`/`ask`, правила `allow` игнорируются.
Managed policy имеет высший приоритет и перекрывает пользовательские и
проектные правила и `full-access`; проектные `permission-mode` и
`redaction` могут только ужесточать пользовательские настройки.

В TUI:

- `/permissions list` — показать
  workspace, режим и правила с источником;
- `/permissions allow read README.md` и
  `/permissions deny bash "rm -rf *"` — добавить правило (по
  умолчанию область `project`);
- `/permissions read-all` и `/permissions all` — выдать
  директиву (все чтения или все встроенные инструменты на файлы и
  подкаталоги `**`);
- `/permissions revoke <id|tool> [resource]` и
  `/permissions reset [scope]` — отозвать или сбросить (область
  `--scope session|project|user`);
- `/config permission-mode <режим>` — сохранить и применить
  режим (в том числе `full-access`; с предупреждением).

В CLI те же операции выполняет команда `we permissions`:

```bash
we permissions list                 # активные правила и источник
we permissions allow read README.md
we permissions allow bash "git status *" --scope project
we permissions deny bash "rm -rf *"
we permissions revoke bash "git status *"
we permissions reset --scope project
we permissions mode full-access     # или chat|ask|read-all|accept-edits|full-access|all
we permissions read-all             # read/grep/find/ls/idx/handbook на все файлы и подкаталоги
we permissions all --scope session  # все встроенные инструменты на файлы и подкаталоги
we permissions revoke read-all
```

### Границы workspace и защитные механизмы

Рабочий каталог — корень workspace; файловые инструменты ограничены им,
выход за его пределы через symlink блокируется. Даже при подтверждении
(кроме явного `full-access`) запрещены:

- запись в защищенные пути: `.we/`, `.git/`, правила и инструкции
  (`AGENTS.md`, `CLAUDE.md`, `*.rules`), hooks, CI (`.github/workflows`,
  GitLab CI), секреты (`.env`, `*.pem`, `*.key`, `id_rsa*`, `auth.yaml`);
- чтение известных секретных путей (`~/.ssh`, `~/.aws`, `~/.gnupg`,
  `~/.kube`, `~/.config/gcloud`, keychain);
- деструктивные команды (`rm -rf`, `dd`, `mkfs`, `git reset --hard`,
  `git push --force`, переписывание истории);
- сетевые и эксфильтрационные команды (`curl`, `wget`, `nc`, `ssh`,
  `scp` и т.п.) по умолчанию; обращения к cloud metadata, privileged
  sockets и SSH/credential helper заблокированы;
- динамические/обфусцированные конструкции (`base64 -d`, `| sh`,
  `$(...)`, backticks) требуют явного подтверждения или `full-access`.

Защита встроенного `bash` от повышения привилегий (`su`, `sudo`, `doas`,
`pkexec` и др.) изначально включена даже в `full-access`. Запустить без
неё: `we --priv-guard-off` (legacy-алиас `--priv-guard off`) в терминале,
`we tui --priv-guard-off` или `we run --priv-guard-off <промпт>`. В TUI
`/priv-guard` и `/priv-guard status` показывают состояние без изменений,
`/priv-guard off` выключает защиту с предупреждением, а `/priv-guard on`
восстанавливает её для следующих
вызовов. Ключа конфигурации нет, при перезапуске защита снова включена.
Отключение не заменяет подтверждения вызовов и не обходит managed policy
или песочницу ОС; интерактивного TTY для пароля нет. С включённой защитой
непроверяемый синтаксис shell отклоняется даже в `full-access`.

Shell-команды выполняются в санитизированном окружении (секреты и
`WE_*` удалены) с лимитами времени/вывода/памяти/процессов (см. «Лимиты
ресурсов»); дерево процессов завершается при превышении лимита или
отмене.

### Доверие к проекту

Проектные ресурсы (`.we/`, `.we/config.yaml`, `.we/models.yaml`,
`.we/permissions.yaml`, `.we/mcp.yaml`, `.we/ext`, `.we/skills/`,
`.we/prompts/`, `agents/`, `AGENTS.md`/`CLAUDE.md`) считаются
недоверенными до решения пользователя и загружаются только после
доверия. Это защищает от инструкций и правил из чужого репозитория.

- В TUI при старте в проекте с такими файлами появляется запрос доверия:
  `y` — доверять, `n` — запретить; позже доступно
  `/trust status|allow|deny|reset|list` (команда `/trust`).
- В CLI: `we trust status|allow|deny|reset|list` (решение хранится в
  `~/.we/trust.yaml`/`trust.json`); разовые флаги запуска — `--approve`
  (`-a`) доверять и `--no-approve` (`-na`) не доверять без записи в
  хранилище.
- Настройка `default-project-trust: ask|trusted|denied` (по умолчанию
  `ask`) задает поведение при отсутствии сохраненного решения;
  `/config default-project-trust <значение>` или
  `we config default-project-trust <значение>`.

### Управляемая политика (managed policy)

Высший приоритет имеет политика администратора: `/etc/we/policy.yaml`
(JSON — при расширении `.json`) или путь из `WE_MANAGED_POLICY`. Она
перекрывает пользовательские и проектные правила и даже `full-access`:
может ограничить `permission-mode`, запретить инструменты и ресурсы,
потребовать ОС-песочницу и выполнить fail-closed hook перед вызовом
инструмента.

```yaml
version: 1
permission-mode: ask          # потолок режима (cap)
deny-tools: [bash]            # полностью запретить инструменты
deny-resources:
  - tool: read
    resource: "~/.ssh/**"
require-sandbox: true         # без песочницы запуск запрещен
tool-call-before:
  command: "/usr/local/bin/we-policy-hook"
  timeout-seconds: 5
```

`we permissions list` и команда `/permissions` показывают
правила `managed`; попытка поднять режим выше cap отклоняется в CLI и
TUI. Ошибка чтения или неверный файл политики — fail-closed.

### Сеть, песочница и расширения

- Песочница ОС: при наличии Linux bubblewrap (`linux-bwrap`) shell-команды
  запускаются с read-only root, записью только в workspace, приватными
  `/tmp`, `/proc`, `/dev`, без сети (если она не разрешена) и с
  маскированием `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/.we`,
  `~/.config/gcloud`; `we doctor`/`we diag` показывают `sandbox.kind`
  (`linux-bwrap` или `none`).
- Go/Python-расширения исполняются в Linux bubblewrap с очищенным
  окружением и сетью только при явном разрешении манифеста; без
  bubblewrap они недоступны. Lua-расширения работают в pure-Go
  `gopher-lua` без `os/io/require`; `we.fs`/`we.exec`/`we.secrets`
  проверяют права манифеста.
- MCP-серверы и их инструменты подчиняются тем же правилам прав и
  подтверждений, что и встроенные инструменты; проектный `.we/mcp.yaml`
  загружается только после доверия.
- Сеть отключается флагом `--offline` или переменной `WE_OFFLINE=1`: блокируются
  не-loopback HTTP-запросы провайдеров и запуск MCP-серверов; сетевые
  shell-команды по умолчанию запрещены (см. выше).
- Субагенты наследуют режим прав, правила, guardrails, песочницу и
  workspace родителя и не могут расширять его права; вложенность
  ограничена `subagent-max-depth`.
- Ограничивать ресурсы хоста также помогают лимиты из секции `limits`
  (время/вывод/память/процессы) и маскирование данных перед отправкой в
  LLM (см. «Лимиты ресурсов» и «Маскирование чувствительных данных»).

### Аудит, снимки и диагностика

- `~/.we/audit/audit.jsonl` (0600, каталог переопределяется
  `WE_AUDIT_DIR`) — append-only журнал нормализованных решений
  инструментов (дайджесты аргументов/ресурса, режим, правило,
  подтвердивший, результат), запусков субагентов и изменений
  безопасности; сырые аргументы и секреты не записываются.
  Просмотр/экспорт: `we audit list [--decision ...] [--json]`,
  `we audit export <file> [--format json]`, `we audit path`.
- `~/.we/snapshots/<id>/` (0600) — снимки файлов до изменения
  инструментами `write`/`edit`; `we snapshot list` и
  `we snapshot restore <id>` откатывают изменение (или удаляют
  созданный файл).
- `we diag --output FILE` собирает диагностический пакет (версия,
  платформа, сводка настроек, наличие ключей без значений, тип песочницы,
  последние записи аудита) без секретов и содержимого сессий;
  `we doctor` проверяет конфигурацию, провайдеров, права, доверие и пути.

### Логи и телеметрия

- Телеметрии нет: `we` не собирает и не отправляет аналитику.
- Формат `xlog` по умолчанию — `tint`. Для прежнего формата задайте
  `-log-format=logfmt`, для JSON — `-log-format=json`. Все опции `xlog` доступны
  как `-log-*` или `--log-*` глобально и у `run`/`tui`. Приоритет по убыванию:
  флаги команды, глобальные флаги, `WE_LOG_*`, `logger.yaml`/JSON, `config.yaml`.
  `--verbose` включает debug, если уровень не задан флагом явно.
  Пример: `we -log-level=error "Привет!"`.
- В формате `tint` терминал и транскрипт TUI по умолчанию цветные. Для
  файла журнала ядра цвет включается только явно: `-log-color=true` или
  `WE_LOG_COLOR=true`; `-log-color=false` или `WE_LOG_COLOR=false` отключают
  цвет в терминале и транскрипте. Файлы журналов Lua-расширений всегда без
  цвета.
- Журнал идёт в stderr, а в интерактивном TUI — в транскрипт, не в историю
  диалога. `WE_LOG_FILE` или `-log-file` направляет его вместо этого в файл
  с ротацией и правами 0600. Протокольный stdout зарезервирован; форматы
  только для stdout и небезопасные права отклоняются. Промпты, секреты и
  значения аргументов инструментов не логируются.

`logger.yaml` или `logger.json` в каталоге агента содержит штатные поля `xlog.Config`. Ротация файла ядра задаётся в `rotate` (`enable`, `max-size` в МБ, `max-age` в днях, `max-backups`). Диагностика запуска инструмента на DEBUG перечисляет только объявленные имена аргументов, без значений.

## Маскирование чувствительных данных

По умолчанию действует политика `redaction.policy: ask`: перед отправкой
запроса провайдеру проверяются кандидаты (секреты/токены/пароли/ключи,
email, телефоны, ФИО, адреса, GPS, паспорт/СНИЛС/ИНН, карты и банковские
реквизиты, логины/username, URL с credentials или секретными параметрами,
абсолютные пути вне workspace). Если кандидаты найдены, запрос **не
отправляется** до решения пользователя в едином меню в стиле approval:
`m` — замаскировать и отправить, `a` — отправить как есть, `d`/`Esc` —
отменить отправку; затем область `1 once` (текущий запрос) / `2 session`
(до конца сессии) / `3 project` (данный workspace) / `4 global` (все
проекты). Выбор `m`/`a` с областью `2/3/4` задаёт `maskAll`/`sendAll`:
вопросы в области больше не задаются, без глобального отключения
redaction. Решения `project`/`global` хранятся на стороне пользователя
(`~/.we/redaction.yaml`, 0600, по каноническому workspace), проектный
`.we/config.yaml` может только ужесточать (`ask`/`mask`), но не `send`;
`session` — в памяти. В неинтерактивном режиме без approver'а политика
`ask` завершается явной ошибкой без вызова провайдера (причина — нет
интерактивного approver'а, типы кандидатов и подсказка
`--redaction-policy mask|send`); явно выбранные `mask`/`send` работают без
диалога. Флаг `we run --redaction-policy ask|mask|send` переопределяет
политику только на этот запуск (не пишется в конфигурацию; `send` — с
предупреждением) — удобно для CI/бенчмарков без правки
`~/.we/config.yaml`. Меню `ask` локально показывает для каждого типа до четырёх
уникальных пар «что заменяется → чем заменяется» без маскировки
звёздочками — например `PASSWORD: "old-value" -> "new-value"`; при `m`
провайдер получит ровно показанные подстановки, при `a` значения уходят
как есть без замены. Пары показываются только в этом диалоге и не
записываются в транскрипт, сессию, аудит или логи.
`we redaction status` печатает `redaction: enabled`, `effective-policy` и
`effective-source: user|project` (проектная запись сузила пользовательскую
политику).

Рабочий контекст не маскируется и не вызывает вопрос: workspace/cwd и
пути внутри него, относительные пути, код/имена файлов, публичные
URL/домены без секретов, имена инструментов, JSON-ключи,
`permission-mode`/`redaction.*` и уже существующие токены. Подстановки обратимы (`surrogate` по умолчанию — формат-сохраняющая
подмена; `placeholder` — аварийный fallback/совместимость), восстанавливаются в ответе и перед исполнением tool calls;
в системном промпте задан контракт: токен передаётся дословно в аргументы
инструментов, искать/угадывать его нельзя, неразрешённый токен — явная
ошибка. Vault хранится только локально в памяти; сессии хранят
демаскированный текст (`D-178`); логи и аудит маскированы.

Явный inline-маркер `#hide[...]` (и теги `redaction.tags`) маскирует
значение безусловно, даже при политике `send`; экранирование
`\#hide[...]` передаёт маркер буквально без разбора (авто-детекторы
продолжают работать); `\\` — литеральный `\`, `\]` — литеральная `]`.
`prefix` (`#hide[` включая открывающую скобку), `close` (`]`) и `escape`
(`\`) настраиваются в файле конфигурации, CLI и TUI; `#[...]` доступно
через `prefix: "#["` с предупреждением о Rust-атрибутах. Стиль подстановки — `surrogate`
(по умолчанию, формат-сохраняющая подмена; контрольные суммы сохраняются)
или `placeholder` (аварийный fallback/совместимость); формат библиотеки
шаблонов и способы маскировки — приложение B. Для изменяющих инструментов
(write/edit/bash) `redaction.surrogate-guard` (`auto|off|warn|reject`, default
`auto`) проверяет выдуманные синтетические пути `redacted-<n>-<hex>` и
`.invalid`-домены вне vault: `auto` оценивает вероятность изобретения
моделью (0–100%) по корреляции с выданными ей surrogate-значениями и
отклоняет вызов без исполнения при >=80%, иначе предупреждает; `warn`
добавляет предупреждение и исполняет, `reject` отклоняет все такие вызовы,
`off` отключает guard. Точные значения, выданные модели (включая буквальные
совпадения в system/user/tool-сообщениях), не считаются изобретёнными.

```bash
we redaction status
we redaction policy
we redaction policy mask --scope project
we redaction policy send --scope user   # с предупреждением
we redaction policy ask --scope session # в интерактивной сессии
we redaction reset --scope project
we redaction preview "mail alice@example.com"
we redaction preview "use #hide[my-login] and \#hide[literal]"
we config redaction.policy ask         # ask|mask|send
we config redaction.markers.prefix "#["  # с предупреждением о Rust
we config redaction.markers.as-is-prefix "#keep["  # префикс обратного маркера
we config redaction.style surrogate
we redaction projects./path/to/workspace.policy mask  # политика workspace (redaction.yaml)
we run --preview-request "проверь @README.md"    # маскированный запрос без отправки
we run --redaction-policy mask "проверь @README.md"  # политика redaction на запуск
```

Обратный inline-маркер `#as-is[...]` наоборот отключает маскирование
для заключённого текста: например, `#as-is[alice@example.com]`
передаётся в LLM как `alice@example.com` без ограничителей маркера,
тогда как другое вхождение без маркера маскируется. Авто-детекторы,
теги и inline-маркеры внутри `#as-is[...]` не применяются. Маркер
префикс маркера настраивается `redaction.markers.as-is-prefix` (по умолчанию `#as-is[`); действует при `redaction.markers.enabled: true`; экранирование
`\#as-is[...]` передаёт конструкцию буквально (авто-детекторы при этом
продолжают работать), `]` и `\` — литеральные `]` и `\` внутри
значения, незакрытый `#as-is[` и пустой `#as-is[]` остаются
литералом. Исключение относится к конкретному вхождению исходного
текста; для постоянного исключения используйте `redaction.allowlist`.
Не применяйте `#as-is[...]` к недоверенному содержимому: маркер
отключает защиту для своего текста.

Настройки в файле конфигурации:

```yaml
redaction:
  policy: ask          # ask (default) | mask | send
  style: surrogate     # или placeholder (аварийный fallback)
  surrogate-guard: auto  # auto|off|warn|reject: guard синтетических surrogate-значений
  libraries: []        # внешние библиотеки шаблонов (YAML основной, JSON резервный, TXT)
  dictionaries: {}     # словари для правил dictionary (встроенных нет)
  entities: []         # пусто = все типы кандидатов
  allowlist: []        # значения, которые не маскировать
  tags:                # произвольные значения -> тег (маскируются всегда)
    "кодовое-имя": CUSTOM
  markers:
    enabled: true
    prefix: "#hide["   # включает открывающую скобку
    as-is-prefix: "#as-is["  # префикс обратного маркера
    close: "]"
    escape: "\\"
```

Файл `~/.we/redaction.yaml` (политики по workspace) принадлежит команде
`redaction`: путь `projects.<workspace>.policy` читает, записывает
(`we redaction projects.<workspace>.policy mask`, `/redaction
projects.<workspace>.policy mask`) и сбрасывает (`unset`; запись
удаляется, когда store становится пустым) политику workspace; без
аргументов на TTY команда открывает дерево файла (существующие
workspace и текущий, `W-REQ-02`). Прежние формы `we redaction markers` /
`we redaction style` — ошибка с подсказкой на листья `config.yaml`
(`use: we config redaction.markers.*`); кросс-файловых алиасов нет, а
`config.yaml:redaction.*` адресуются командой `config`.

В TUI: `/redaction projects.<workspace>.policy [<value>]|unset <path>`,
`/redaction status|policy|reset|preview [TEXT]`,
`/config redaction.policy ask|mask|send`,
`/config redaction.markers.*` (все листья `redaction.*`
доступны в дереве `/config`), `/preview-request`.
`/redaction policy` печатает эффективную политику;
`/redaction policy <ask|mask|send>` открывает выбор области
`session|project|global` (`TAB`/`Shift+Tab`/стрелки, `Enter`;
`Esc` — назад/отмена без записи), а явная форма
`/redaction policy <ask|mask|send> <session|project|global>`
применяется сразу; `/redaction preview` без текста открывает ввод
текста; глаголы `set`/`show` отклоняются с подсказкой канона
(`ADR-0034`). При политике, отличной от `ask`, футер
показывает индикатор `<политика>/<источник>` — например
`mask/session` или `send/project` — с тем же
`effective-policy`/`effective-source` (`session|project|user`), что и
`/redaction status`; в полном футере он выводится на строке 1, в компактном —
перед заполненностью контекста, если помещается в ширину (fit-or-drop, не
вытесняя контекст). Сброс — `/redaction reset`. Проектные
настройки redaction только сужают пользовательские.

`we "<промпт>"` — сокращение для `we run "<промпт>"`: если первый аргумент
не является зарегистрированной командой, он считается промптом (для
промпта, начинающегося с дефиса, используйте `--`). Сессии: `we ls`
(список сохранённых сессий, `--json`), `we --resume <id> "<промпт>"` или
`we --resume <id> run ...` (продолжить сохранённую сессию), `we session ...`
(`export` в JSONL/HTML; `--html` выбирает/принудительно задаёт HTML; без
файла CLI печатает в stdout, TUI сохраняет `<id>.jsonl`/`<id>.html` в
рабочем каталоге; HTML открывается в браузере и импортируется обратно
через `we session import`/`/import`, изображения — только JSONL).
Пакеты расширений: `we pack`/`export`/`import`, `we list`, `we install`,
`we remove`/`uninstall`; `we update` в 0.0.1 явно сообщает об отсутствии
канала обновлений.

## Субагенты

Инструмент `agent` делегирует задачу роли субагента из `agents/*.md`,
`.we/agents/*.md` (после trust) или `~/.we/agents/*.md`. Frontmatter
поддерживает `name`, `description`, `model` (`provider/model[:thinking]`),
`max-steps`, `max-tokens` и `max-duration` (длительность вида `30s`/`2m`
или секунды); тело — системный промпт роли. Порядок выбора модели: явный
аргумент инструмента, `model` роли, модель родительской сессии, затем
`default-model`. Субагент работает в отдельном контексте и наследует режим
прав, правила подтверждений, redaction, guardrails и workspace родителя;
вложенность ограничена `subagent-max-depth` (по умолчанию 1 — без
рекурсии). Таймаут роли отменяет субагента и возвращает явную ошибку. При
`--verbose`/debug-логировании пишутся старт/финиш, роль, модель, глубина и
метрики токенов/длительности без содержимого промпта.

В TUI работа субагентов текущего хода видна в реальном времени: полный
футер показывает `sub:<running>/<total>` в строке работы (и `sub:<total>` в
строке ввода, если поле помещается), а над редактором появляется полоса
вкладок `1 main | 2 <id> <роль> <глиф>` (`●` — выполняется, `✓` — готов,
`✗` — ошибка/таймаут, `○` — прерван). `Alt+A` (или клик по `sub:`)
открывает пикер «Субагенты» с полями `step`, время, `↑`/`↓` (токены),
`tx:`/`rx:` (байты), `tok/s`, стоимость (`$…`/валюта), последний инструмент
и `depth:`; `Up/Down` и
`Enter` открывают read-only вкладку с живым транскриптом субагента,
`Tab`/`Shift+Tab` (в наблюдении), `Alt+]`/`Alt+[` переключают вкладки,
`Alt+1..9` выбирают напрямую (`1` — main), `Esc` возвращает в основную
вкладку. На вкладке субагента редактор
скрыт и ввод невозможен (доступны прокрутка и `Ctrl+O`), футер наблюдения
показывает `sub:`, роль, модель, `<использовано>%/<всего>` (заполненность
контекста субагента — у него собственный агент и своя компакция; всегда
идёт сразу после модели, без подписи `ctx:`), статус, шаг, время и метрики
в едином порядке `tok/s`, `↑`, `↓`, `tx:`, `rx:`, стоимость. Промпт задания субагента показывается в области редактора:
в скрытом режиме это одна линия `─ expand Alt+Down ─…` над полосой вкладок, в
развёрнутом — две линии `─ prompt ─…` и `─ hide Alt+Down ─…` с текстом задания
между ними; переключение — `Alt+Down` (`app.subagent.prompt`) или клик
левой кнопкой мыши по нижней линии (`expand`/`hide`); подсказки на линиях `expand`/`hide` отражают назначенную комбинацию `app.subagent.prompt` (по умолчанию `Alt+Down`) и опускаются, если действие отключено. Текст прокручивается клавишами (`Up`/`Down`, `PageUp`/`PageDown`, `Ctrl+Home`/`Ctrl+End`) и колесом мыши, по умолчанию показывается начало; единственный промпт не нумеруется; если не все строки помещаются в окно, справа показывается полоса прокрутки (трек `│`, бегунок `┃`), иначе полосы нет. Та же панель промптов работает и на вкладке main: в обычном режиме ввода нижняя линейка редактора остаётся обычной (метка-подсказка назначенной комбинации `app.subagent.prompt`, по умолчанию `─ expand Alt+Down ─…`, появляется только пока агент работает, а `Alt+Down` и клик по нижней линии — скрытое «пасхальное яйцо»), развёрнутый режим заменяет редактор панелью `─ prompt ─…` / история промптов / `─ hide Alt+Down ─…` (подсказка назначенной комбинации на линии `hide` выводится всегда) с сохранением черновика; показываются все пользовательские промпты, отправленные в модель в текущей сессии, в хронологическом порядке (включая восстановленные из файла сессии), с маркером `> ` и нумерацией `--- N ---` при количестве промптов больше одного; прокрутка (`Up`/`Down`, `PageUp`/`PageDown`, `Ctrl+Home`/`Ctrl+End`, колесо мыши) идёт с начала чата ко всей истории (полоса прокрутки `│`/`┃` справа — только если не все промпты помещаются в окно), переключение — `Alt+Down` или клик по нижней линии, состояние сбрасывается при `/new`, `/resume`, `/import`, `/fork`, `/tree`. Вкладки полностью
завершившихся субагентов закрываются `Alt+W` (`app.subagent.close`,
действие переназначаемо): на вкладке субагента — закрыть её и вернуться
на main, на main — одним нажатием закрыть все открытые завершённые
вкладки (выполняющиеся остаются); вкладка выполняющегося субагента не
закрывается. В полном
футере наблюдения действие показано подсказкой `Alt+W:close`; клик левой
кнопкой мыши по этой подсказке закрывает вкладку так же, как `Alt+W`.
На вкладке субагента пикер заменяет промпт задания. `Alt+Down` показывает
задание вместо пикера. `Alt+W` закрывает завершённую вкладку вместе с
пикером, независимо от того, какая строка выделена.
Закрытая вкладка остаётся записью закрытой истории в памяти TUI текущего
хода (не более 32 записей, самые старые вытесняются): в полосе вкладок и в
счётчике бейджа `sub:` её нет, но в пикере «Субагенты» она видна со
статусом `closed`, открывается оттуда по `Enter` в read-only режим
(сохранённые транскрипт и промпт задания, футер `status:closed`) и
окончательно удаляется нажатием `Alt+W` на открытой записи; новый ход
main очищает историю. Скопировать текст задания субагента в буфер обмена
можно действием `app.subagent.copyPrompt` (по умолчанию `Alt+C`): на
вкладке наблюдения или для выбранного элемента пикера; подтверждение
`copied subagent prompt` (или `copied subagent prompt (OSC 52)`) выводится
в транскрипте main, а в пикере — уведомлением панели.
Транскрипты
хранятся только в памяти (≤2000 строк на субагента)
и очищаются по завершении хода; в сессию сохраняются итоговый текст и
usage. Несколько субагентов могут выполняться параллельно
(`limits.parallel-subagents`): подтверждения для вызовов `agent`
запрашиваются последовательно до запуска, затем вкладки/бейдж показывают
одновременно работающих субагентов. В `--mode json`/`rpc` события
субагента сопровождаются `subagent_start`/`subagent_end`, `agent_id` и
`agent_role`.

### Пикер субагентов

`Alt+A` (`app.subagent.picker`) или клик левой кнопкой мыши по бейджу
`sub:` в футере открывают пикер — dock-список субагентов текущего хода в
области редактора: транскрипт остаётся на экране, а редактор на время
выбора заменяется списком (`REQ-TUI-031`).

- заголовок `subagents> <i>/<N>` — позиция выбранного элемента и число
  субагентов хода; при отсутствии субагентов — `subagents> ` и строка
  `no subagents`;
- подсказка `select subagent (type number or 0 cancel):`;
- элементы в фиксированном порядке: `<id> <роль> <статус> step:N/M <время> <rate>tok/s ↑<in> ↓<out> tx:<..> rx:<..> <стоимость> tool:<имя> depth:<d>`
  (необязательные части опускаются, если значения нет; статус `closed` —
  запись закрытой истории, см. выше); список
  обновляется в реальном времени, выбранный элемент помечен `→`, а
  позиция выбора сохраняется за тем же субагентом.

Клавиши пикера:

| Клавиша | Действие |
|---|---|
| `Up`/`Down` (или `k`/`j`) | переместить выбор по списку |
| `1..9` | выбрать элемент с этим номером (позиция из счётчика `i/N`) |
| `Enter` | открыть read-only вкладку наблюдения выбранного субагента |
| `0` | отменить выбор и закрыть пикер |
| `Esc`, `Ctrl+C` | закрыть пикер без побочных эффектов и вернуть редактор |
| `Alt+C` (`app.subagent.copyPrompt`) | скопировать промпт выбранного субагента в буфер обмена |

Каждый элемент занимает ровно одну строку: на узком терминале строка
усекается с `…`, переносов внутри списка нет, поэтому док-список не
разрывается. Пикер вызывается и с вкладки наблюдения; `Esc`, `0`,
`Ctrl+C` (или клик по вкладке `1 main` в полосе вкладок) возвращают
основную вкладку. Пикер ничего не меняет в работе субагента: он только
показывает живое состояние и открывает вкладку наблюдения. `Alt+C`
копирует промпт выбранного элемента (включая запись закрытой истории) и
показывает уведомление в панели пикера. Если
субагентов в текущем ходу нет, список показывает `no subagents`, и
закрывается теми же клавишами (`0`, `Enter`, `Esc`, `Ctrl+C`).

### Рекомендации по эффективному использованию субагентов

Субагент — отдельный агент со своим контекстом и ролью: основная сессия
ставит задачу, получает итоговый текст и расход, а проверку и сборку
результата делает сама. Практические правила:

- **Делегируйте независимые и хорошо ограниченные подзадачи:** разведку
  по репозиторию и поиск, сверку списка файлов и требований, черновик
  теста или регулярного выражения, краткое резюме фрагмента, извлечение
  данных, рутинную проверку. Объёмное чтение с кратким отчётом экономит
  контекст основной сессии; один субагент — одна задача, а цель,
  критерий готовности и желаемый формат ответа указывайте в `prompt`.
- **Не делегируйте задачи, требующие контекста сессии или участия
  пользователя.** Субагент работает в отдельном контексте без истории
  родителя: нужные пути, ограничения и выдержки передавайте в `prompt`.
  Вкладка субагента в TUI — read-only (ввод невозможен), поэтому вопросы
  и подтверждения по ходу остаются за основной сессией. Мелкую задачу в
  один-два вызова инструментов быстрее выполнить в основной сессии:
  запуск субагента добавляет отдельный контекст и вызов модели.
- **Используйте роли для повторяющихся задач.** Роль из `agents/*.md`
  (frontmatter `name`, `description`, `model`, `max-steps`, `max-tokens`,
  `max-duration`) задаёт системный промпт, специализацию и бюджеты:
  опишите задачу один раз и вызывайте роль аргументом `role` вместо
  повторения инструкций в каждом промпте.
- **Выбирайте модель осознанно.** Порядок выбора: аргумент `model` →
  `model` роли → модель родительской сессии → `default-model`. Простые
  короткие подзадачи выгодно отдавать локальной модели (указывайте
  `model` явно, иначе субагент унаследует модель родителя), сложные
  задачи и большой контекст — основной модели.
- **Ограничивайте бюджеты.** Поля роли `max-steps`, `max-tokens` и
  `max-duration` ограничивают шаги, ответ и время; по таймауту субагент
  отменяется с явной ошибкой. Расход субагента входит в лимиты
  родительской сессии (`limits.session-max-tokens`,
  `limits.session-max-cost`, `limits.session-max-duration-seconds`).
- **Запускайте независимые подзадачи параллельно.** Если в одном ответе
  модели несколько вызовов `agent`, они выполняются одновременно в
  пределах `limits.parallel-subagents` (по умолчанию 4; 1 —
  последовательно), а подтверждения запрашиваются последовательно до
  запуска. Не давайте параллельным субагентам пересекающиеся файлы и не
  полагайтесь на порядок их завершения.
- **Проверяйте результат.** В сессию сохраняются только итоговый текст и
  расход субагента; изменения в файлах и выводы проверяйте тестами,
  гейтами и чтением изменений, а финальные правки и коммит выполняйте в
  основной сессии.
- **Наблюдайте за работой.** В TUI: `Alt+A` — пикер субагентов, вкладки
  с живым транскриптом и `Alt+W` для закрытия завершённых; при
  `--verbose`/debug-логировании пишутся старт/финиш, роль, модель,
  глубина и метрики без содержимого промпта; в `--mode json`/`rpc`
  приходят события `subagent_start`/`subagent_end`.
- **Помните о правах и секретах.** Субагент наследует режим прав, правила
  подтверждений, redaction, guardrails и workspace родителя и не может их
  расширить; вложенность ограничена `subagent-max-depth` (по умолчанию 1
  — без рекурсии). Секреты и персональные данные в промпт субагента не
  передавайте.

## TUI

TUI — основной пользовательский интерфейс; паритет его команд с CLI
описан во «Введении». `we tui` (или `we` на TTY) открывает интерактивный экран
(заголовок/транскрипт/редактор/футер). Slash-команды: `/help`, `/quit`,
`/model`, `/config`, `/web` и др.
Полный список команд — `/help` (группы Models/settings, Privacy, Web,
Sessions, Context, General, Custom); `/help <команда>` и
`/<команда> -h|--help` показывают usage/описание/аргументы/примеры без
выполнения. Аргументы и подкоманды (`/model`, `/thinking`, `/config`,
`/resume`, `/export`, `/import`, `/tree`, `/help`, `/web` и др.)
поддерживают живое автодополнение; неизвестная команда предлагает ближайшие;
динамические `/skill:<name>` и шаблоны входят в тот же реестр. Скилы
`SKILL.md` валидируются (`we ext lint <путь>`: frontmatter
`name`/`description`, непустое тело); невалидные скилы пропускаются с
предупреждением; валидные скилы анонсируются модели в системном промпте
каталогом `<available_skills>` (имя, описание и путь к файлу; скилы с
frontmatter `disable-model-invocation: true` исключаются), когда доступен
инструмент чтения файлов, а ведущие команды `/skill:<name> args` и
`/<prompt-template> args` раскрываются в `we run` (режимы text, json и rpc),
как и в TUI; `enable-skill-commands: false`
(`WE_ENABLE_SKILL_COMMANDS=false` или `we config enable-skill-commands
false`) отключает регистрацию/исполнение
`/skill:<name>`, оставляя скилы загруженными как ресурс. Полный перечень
TUI-команд (`/help`, `SPEC-V-tui-commands.md`): Models/settings —
`/model`, `/thinking`, `/scoped-models`, `/config`; Privacy —
`/preview-request`; Web — `/web` (`/web on` включает
встроенные `web_search`/`web_fetch` в текущей сессии и применяется
немедленно, включая идущий ход (`Working`): инструменты появляются в
следующем шаге модели, `/web off` отключает их с того же следующего шага,
вызов отключённого инструмента отклоняется; по умолчанию при старте выключено); Sessions — `/new`, `/session`, `/name`, `/resume`, `/fork`,
`/clone`, `/export`, `/import`; Context — `/compact`, `/tree`, `/reload`,
`/copy`, `/clr`, `/changelog`; General — `/handbook`, `/init`, `/help`, `/search`, `/idx`, `/debug`, `/cd`,
`/ls`, `/pwd`, `/quit`, `/exit`; Custom — `/skill:<name>`,
`/<prompt-template>`.
`/clr` очищает отображение основного транскрипта, не сбрасывая сессию,
контекст модели и сохранённую историю. Команда доступна между ходами.
В режиме `regular` она очищает видимую страницу терминала, но не историю
прокрутки; без TTY уже выведенный текст не стирается. Для нового диалога
используйте `/new`.
Создание проектных инструкций — `/init [AGENTS.md|CLAUDE.md] [--claude]`:
без аргументов создаёт `AGENTS.md`; `--claude` добавляет `CLAUDE.md`;
позиционный `CLAUDE.md` создаёт только этот файл. TUI запрашивает
подтверждение `y/n`, а `n` отменяет без записи. Существующие файлы не
перезаписываются (`error: init: AGENTS.md already exists`). Файлы пишет
хост напрямую, не через файловые инструменты агента, поэтому защита
`AGENTS.md`/`CLAUDE.md` для агента сохраняется; затем контекст
перечитывается, выводится `[Context]` с новым файлом, и следующий запрос
содержит `# Project instructions` без перезапуска. В недоверенном проекте
сначала показывается запрос доверия, и файл не загружается до решения.
CLI-эквивалент: `we init [dir] [--yes] [--claude]` (`--yes` подтверждает
без диалога; на TTY спрашивает `y/N`; без `--yes` вне TTY — ошибка с
подсказкой).

В fullscreen и regular `/compact` показывает спиннер, пока модель готовит
сводку. Одно нажатие `Esc` (клавиша прерывания по умолчанию) отменяет
сжатие, не меняя историю сессии и не очищая черновик. Во время ожидания
можно редактировать черновик, а отправить его — после завершения сжатия.

Встроенный справочник — `/handbook [тема | search <запрос> | manual <раздел> | ...]`:
открывает в области транскрипта модальный read-only пейджер с поиском и
навигацией в стиле `less` (`/` — поиск, `Enter`, `n`/`N` — совпадения,
`?` — обратный поиск, `j`/`k`/`Space`/`b`/`g`/`G`, `q`/`Esc` — закрыть);
транскрипт и сессия не изменяются, содержимое в модель не отправляется.
Локальные read-only команды без обращения к LLM: `/pwd` выводит
абсолютный путь рабочей папки сессии, `/ls [аргументы ls...]` принимает
те же аргументы, что и `ls` (`-l`, `-h`, `-a`, `-1`, `-R`, `--` и др.) и
передаёт их без shell системной `ls` из `PATH` в рабочем каталоге сессии
(ведущий `~/` в путях раскрывается; при отсутствии `ls` — встроенный
fallback); для `/ls` флаги `-h`/`--help` передаются `ls`, а справка `we` —
`/help /ls`. Вывод — служебный блок транскрипта (≤200 строк); `@` при
вводе ищет файлы рекурсивно по дереву проекта (ранжирование как в pi,
`.git` исключён, `.gitignore` соблюдается, меню — имя и путь).
Смена рабочего каталога/проекта — `/cd [путь]`: без аргумента или `~` —
домашний каталог; путь относительный/абсолютный или `~/...` (`~user`
отклоняется); цель должна существовать и быть каталогом; во время
активного хода команда отклоняется (`error: cd: session is busy; wait for
the current turn to finish`); успех печатает `cwd: <канонический путь>`
и переключает инструменты, `@`-поиск, `/ls`/`/pwd`, футер, workspace-
конфигурацию/ресурсы/права/trust/redaction (для непроверенного проекта с
ресурсами — trust prompt), сохраняя `Header.Cwd`; `TAB` дополняет только
каталоги, включая `~/`. Полный и компактный футер сохраняют логический
путь с именами симлинков, как при запуске из этого каталога или с
`we -C DIR` / `we --workdir DIR`. Относительные пути `/cd`, `..` и
автодополнение используют этот путь, пока он указывает на рабочий
каталог. `/pwd`, `cwd:` и инструменты используют канонический путь.
Другое имя того же каталога обновляет футер без перезагрузки проекта.
Без TTY используется построчный режим; при TTY на
stdin построчный/regular-редактор поддерживает правку курсором, историю
(Up/Down; две независимые истории — запросы к LLM/агенту и `/`-команды —
выбираются по текущему вводу: строка с `/` листает команды сразу по
Up/Down на краевой визуальной строке, в том числе Up на первом элементе
меню имён команд, остальное — запросы; Down по текущей строке не смешивает
ветви; меню аргументов и PageUp/PageDown сохраняют выбор),
TAB-дополнение команд/аргументов/`@`-путей и отмену по Ctrl+C.
Язык TUI (`ui.lang`, по умолчанию `en`; `auto` определяет по
`WE_LANG`/`LC_ALL`/`LC_MESSAGES`/`LANG`) задаётся через
`/config ui.lang <auto|ru|en>` или
`we config ui.lang ru`; `/tree [фильтр]` открывает интерактивный выбор сообщения истории
(`default|all|user|assistant|noTools|tools`); выбор сообщения форкает
сессию от этого префикса, `/fork <index>` форкает явно.

Команды по файлам — единый способ настройки: `/config` без аргументов
открывает дерево `config.yaml`, `/models` — `models.yaml`, `/keys` —
`keybindings.yaml`, `/mcp` — `mcp.yaml`, `/permissions` —
`permissions.yaml`, `/trust` — `trust.yaml`, `/auth` — `auth.yaml`,
`/redaction` — операции политики маскирования. `/config <путь>` печатает
значение, `/config <путь> <значение>` записывает, `/config unset <путь>`
сбрасывает; `/config show [цель]`, `/config validate`, `/config reload`
работают как в CLI. В отдельном меню на каждом уровне: `TAB`/`Shift+Tab`
циклически перебирают детей и кандидатов с `(i/N)` без автопробела и
закрытия, `Enter` открывает/применяет, `Esc` возвращает/отменяет без
записи, ввод фильтрует. В строке команды подсказываются пути и значения
из каталога схемы (включая `theme`, `ui.lang`, `permission-mode`,
`redaction.*`, `limits.*`, `http-proxy`, `default-model`,
`app.model.select`, `servers.<name>.*`). В TUI нажмите `Tab` сразу после
`/config theme` (без пробела в конце), чтобы открыть меню тем. Стрелки
выбирают тему, `Enter` применяет её, `Esc` отменяет выбор без записи.
`/models` — единый вход файла `models.yaml`: интерактивный мастер, CRUD
провайдеров и моделей, `energy`/`calibrate`, default-model и credentials
(секрет вводится скрыто); `/keys` — список, правка, `--defaults` и
захват комбинации (`keybindings.yaml` создаётся при первом вызове);
`/auth` — статус/set/login/logout/check со скрытым вводом
(явный вывод credential — только операциями `print-api-key`/
`print-bearer-token`); `/redaction status|preview ...` и
`/config redaction.policy` — не меняющие настройку проверки;
секретные листья `auth`/`mcp` в общем `get`/`show`/`list` не показываются.

Операции, требующие значение, в TUI не заводят в тупик: `/config unset`
без аргументов открывает выбор листьев `config.yaml`, которые можно
сбросить (ввод фильтрует, `Enter` сбрасывает лист, `Esc` отменяет без
записи), `/auth set` и `/auth login` открывают выбор провайдера
(настроенные провайдеры или любое введённое имя) и продолжают скрытым
вводом секрета, `/mcp add` спрашивает имя сервера и затем его endpoint
(http(s) URL или исполняемый файл stdio) и продолжает обычным потоком
`add`, `/mcp edit` и `/mcp remove` показывают список существующих
серверов, `/permissions allow` и `/permissions deny` предлагают
инструменты (`read`, `write`, `edit`, `bash`, `grep`, `find`, `ls`, `idx`,
`handbook`, `read-all`, `all`), а `/permissions revoke` показывает существующие
правила; `Esc` всегда отменяет без записи, а `TAB`-дополнение предлагает
те же значения (никогда — глаголы `get`/`set`).

В raw-режиме во время запроса к LLM строка статуса показывает спиннер и
`Working` (как в pi) с суммарными счётчиками сессии `↑`/`↓` (общее число
входных и выходных токенов, включая usage субагентов; human-токены `K`/`M`)
и `tx:`/`rx:` (суммарные human-байты запросов/ответов, `B`/`K`/`M`,
основание 1024, 2 знака после запятой, без пробела после `:` и перед
суффиксом; не сбрасываются на каждый запрос/итерацию и обновляются по мере
поступления usage); пока идут токены,
после `Working` показывается текущая скорость вывода `<rate>tok/s` (одно
десятичное, например `12.3tok/s`) по скользящему окну
`tps-window-seconds` (1..60, по умолчанию 5; `we config tps-window-seconds
5`, `/config tps-window-seconds 5`) в полном и компактном
футере; статусная строка расширения (`we.ui.setStatus`) автоматически
исчезает через `ui.status-timeout-seconds` (по умолчанию 5; `0` отключает
автоскрытие; `we config ui.status-timeout-seconds 5`); накопленные итоги
сессии — в футере той же нотацией (`↑`/`↓`) и в том же human-формате; ввод можно продолжать (Enter ставит сообщение в
очередь), Esc прерывает. В полном футере (80x24+) первая строка содержит
путь, ветку в скобках (только внутри git-репозитория; вне него скобки и ветка не выводятся), модель, заполненность контекста
(`<использовано>%/<всего>`) — значения самодостаточны и выводятся без
подписей `dir:`/`git:`/`model:`/`ctx:`. Заполненность контекста
всегда видна в одном и том же месте — сразу после модели — во всех
состояниях (ввод, работа, выбор, подтверждение); во время работы модели
она обновляется по мере поступления данных о расходе токенов
(заполненность — контекст последнего запроса, без суммирования по шагам
хода). После ответа сохраняется значение последнего вызова. При старте
и после смены контекста знак ~ перед процентом означает локальную оценку
системного промпта, описаний и схем инструментов и сохранённой истории.
Она не требует запроса к модели и не увеличивает счётчики ↑/↓. При
автоматическом сжатии истории устаревшее измерение сбрасывается: до
следующего ответа провайдера показывается локальная оценка `~`, в том
числе если ход завершился без usage после сжатия. Стоимость сессии
(`$X.XXXX`/валюта, без подписи `cost:`) выводится только на второй строке
в обоих режимах: во время работы она обновляется по мере поступления usage
от провайдера (с оценкой по текущей итерации до получения точного usage),
поэтому её рост наблюдаем в реальном времени; на первой строке стоимости
нет.
Вторая строка в работе — спиннер + `Working`/`Retrying`, необязательный
`tok/s`, затем `↑<in> ↓<out> tx:<..> rx:<..>` (суммарные счётчики сессии),
при тарифе стоимость и `[Esc abort]`; в режиме
ввода — `sess:`, `↑<in>`, `↓<out>`, при наличии трафика `tx:`/`rx:`,
при тарифе стоимость (то же место, вторая строка), затем `<режим>` (каноническое `chat`, `ask`,
`accept-edits`, `full-access`, без подписи `mode:`), `think:`, `perm:`.
Поля разделяются одним пробелом. В компактном футере
одна строка: в работе — `Working`/`Retrying` + `tok/s` + `↑<in> ↓<out>`
(без пути/модели и стоимости), в вводе — сокращённые путь и модель (без
провайдера) и дополнительные поля по доступной ширине (режим коротко:
`accept`/`full`); заполненность контекста добавляется в конец строки
в любом состоянии, если помещается в ширину.
### Параметры футера

Футер TUI показывает состояние сессии и агента. Полный футер (80x24 и
больше) занимает две строки, компактный (<80 колонок или <24 строк) — одну;
на вкладке субагента основной футер заменяется футером наблюдения (две
строки в полном режиме, одна в компактном). Поля разделяются одним
пробелом; самодостаточные значения выводятся без подписей `dir:`, `git:`,
`model:`, `ctx:`, `cost:`, `mode:`, а `↑`/`↓` обозначают входные/выходные
токены. В plain/`NO_COLOR` значения остаются читаемыми без цвета.

**Строка 1 полного футера** (ввод, работа, выбор, подтверждение, redaction):

- `путь` — текущий рабочий каталог: внутри `$HOME` сокращается до `~` /
  `~/...`, вне дома — полный абсолютный путь;
- `(ветка)` — ветка git в скобках сразу после пути; скобки и значение
  отсутствуют вне git-репозитория (отсоединённая голова — `detached@<sha>`);
- `модель` — `provider/model` или `not configured` (предупреждение, пока
  настройка не завершена); подписи `model:` нет;
- `<использовано>%/<всего>` — заполненность контекста последнего запроса
  сразу после модели во всех состояниях; `всего` — `context-window` модели
  (fallback `128K`), множители `K`/`M`; во время работы обновляется по
  событиям `usage`, после хода сохраняется; подписи
  `ctx:` нет;
- `<стоимость>` — **не выводится**: на строке 1 стоимость отсутствует
  всегда; суммарная стоимость сессии показывается на строке 2 (см. ниже);
- `<политика>/<источник>` — индикатор, если действующая политика
  не `ask`: политика `mask`/`send` и источник `session`/`project`/`user`
  (`effective-source` из `/redaction status`; `user` — `config.yaml`,
  `project` — `redaction.yaml`, `session` — текущая сессия), `warning`,
  если помещается; в полном футере — на строке 1 после контекста,
  в компактном — перед заполненностью контекста (fit-or-drop, не вытесняет
  ` <использовано>%/<всего>`).

**Строка 2 полного футера, ввод (не busy):**

- `sess:<кратко>` — сессия (id/имя, `memory` для сессии в памяти);
- `↑<вход>` `↓<выход>` — **суммарные токены сессии**: общее число входных и
  выходных токенов (human `K`/`M`, включая usage субагентов, учтённый ядром
  в usage родителя; не одного шага; обновляются по мере поступления
  `usage` и не сбрасываются на запрос/итерацию);
- `tx:<байты>` `rx:<байты>` — суммарные байты запросов/ответов LLM
  (`B`/`K`/`M`/…, 1024-основание, 2 знака), только при наличии трафика;
- `<стоимость>` — суммарная (итоговая) стоимость всей сессии: только при
  настроенном тарифе (`$X.XXXX` для USD, `X.XXXXCUR` для иной валюты), без
  подписи; если строка не помещается, поле опускается (fit-or-drop);
- `<режим>` — каноническое `chat`, `ask`, `accept-edits`, `full-access` без
  подписи `mode:`; цвет зависит от режима;
- `think:<уровень>` — уровень thinking (`muted` для пустого/`off`);
- `perm:<N>` — число активных правил прав (`success` при 0, `warning` при
  >0);
- `sub:<N>` — при наличии субагентов в текущем ходу и если поле помещается.

**Строка 2 полного футера, работа (busy/`Retrying`):**

- спиннер и `Working`; при повторе — `Retrying (i/n) in Ns... (Esc to
  cancel)`;
- `<скорость>tok/s` — при наличии оценки в окне `tps-window-seconds`
  (одно десятичное, `12.3tok/s`);
- `↑<вход>` `↓<выход>` — те же **суммарные токены сессии**, что и в режиме
  ввода (включая субагентов), не счётчики одного шага;
- `tx:<байты>` `rx:<байты>` — суммарные байты запросов/ответов;
- `sub:<running>/<total>` — при наличии субагентов и если помещается;
- `<стоимость>` — та же суммарная стоимость сессии, что и в режиме ввода,
  в том же месте (строка 2, перед `[Esc abort]`): во время работы
  обновляется по мере поступления `usage` от провайдера и может показывать
  оценку по текущей итерации до получения точного usage (наблюдение роста
  в реальном времени); при нехватке ширины опускается;
- `[Esc abort]` — прерывание.

**Компактный футер** (<80 колонок или <24 строк, одна строка):

- ввод: сокращённые `путь` (`…/base` или `base` при нехватке места) и
  `модель` без провайдера; при `rows>=10` дополнительные поля в порядке:
  режим коротко (`accept` для `accept-edits`, `full` для `full-access`,
  иначе `chat`/`ask`) от 50 колонок, `think:` от 58, `sess:` от 66,
  стоимость от 80 (при тарифе и если помещается);
- busy: спиннер + `Working`/`Retrying`, необязательный `tok/s`,
  `↑<вход> ↓<выход>` (суммарные токены сессии); пути/модели/стоимости/
  `[Esc abort]` нет;
- picker/подтверждение/redaction: подсказка действий;
- при политике redaction ≠ `ask` перед заполненностью контекста выводится
  `<политика>/<источник>`; маркер и контекст резервируются, когда
  помещаются вместе с режимом, и не вытесняются полями `think:`/`sess:`/
  стоимостью (fit-or-drop);
- в конце строки в любом состоянии добавляется `<использовано>%/<всего>`
  (заполненность контекста), если помещается; поля сверх ширины опускаются
  (fit-or-drop), строка не шире терминала.

**Футер наблюдения субагента** (вкладка субагента; полный — две строки,
компактный — одна):

- строка 1: `sub:<id> role:<роль> <модель> <использовано>%/<всего>
  status:<статус> [step:<N>/<M>] [time:<M:SS|H:MM:SS>]`; контекст идёт сразу
  после модели и присутствует всегда; модель и контекст без подписей
  `model:`/`ctx:`; при нехватке ширины с конца опускаются `time:`, затем
  `step:`, затем `role:`; модель усекается с `…`; статусы `running`/`done`/
  `error`/`timeout`/`aborted`/`closed` — с семантическим цветом;
- строка 2: `[<rate>tok/s] ↑<вход> ↓<выход> [tx:<байты> rx:<байты>]
  [<стоимость>] read-only Esc:back Tab:next Alt+W:close`; необязательные
  поля (rate, байты, стоимость) добавляются по ширине; подсказка всегда;
  клик по `Alt+W:close` закрывает вкладку; `↑`/`↓` — суммарные токены
  субагента за его запуск (не одного шага);
- компактный: `sub:<id> <роль> <статус> <использовано>%/<всего>
  [<rate>tok/s] [↑<вход> ↓<выход>]`; контекст всегда после статуса;
  метрики опускаются с конца (`↓`, затем `↑`, затем rate), подсказки нет.

**Пикер «Субагенты»** (одна строка на элемент, усечение `…`):
`<id> <роль> <статус> step:N/M <время> [<rate>tok/s] ↑<вход> ↓<выход>
[tx:<байты> rx:<байты>] [<стоимость>] [tool:<имя>] [depth:<d>]`; токены и
байты — суммарные для этого субагента; необязательные части опускаются при
отсутствии значения.

**Единый порядок метрик:** `<rate>tok/s` → `↑<in>` → `↓<out>` → `tx:` →
`rx:` → `<стоимость>` во всех поверхностях (busy-строка, компактный футер,
наблюдение, пикер); отсутствующие/не помещающиеся поля опускаются без
изменения порядка.

Если модель вернёт вызов инструмента текстом в конверте
`<tool_calls>...</tool_calls>` вместо структурированного `tool_use`, ядро
восстановит такие вызовы и выполнит их по обычным правилам/лимитам;
некорректный или неполный конверт завершится понятной ошибкой `error:`
без исполнения, а не тихим окончанием хода.
`--tui-mode regular` запускает TUI без alternate screen (нативный scrollback,
построчный ввод/prompt); Ctrl+Z отменяет правку редактора, Ctrl+Shift+Z
повторяет; Ctrl+Home/End — в начало/конец транскрипта; ручная прокрутка вверх
(`PageUp`/колесо/`Ctrl+Up`/полоса) отключает автопрокрутку и закрепляет
видимую область (новые строки потока и завершение хода её не сдвигают), пока
вы не вернётесь к концу (`PageDown`/Ctrl+End/клик по индикатору/низ полосы);
при прокрутке внизу виден индикатор `↓ Jump to latest message · Ctrl+End`;
клик мыши по нему (или Ctrl+End) возвращает к последнему сообщению.
`--thinking high` (или суффикс модели `provider/model:high`) включает
reasoning/thinking payload провайдера; уровни `off|minimal|low|medium|high|xhigh|max`.
Для явно настроенной модели с `thinking: false` в `models.yaml` запрошенный
уровень клампится к `off` и thinking-payload не отправляется (`thinking: true`
разрешает его). В TUI `/thinking <level>` (и `Shift+Tab`) дополнительно
применяется на лету к оставшимся шагам модели текущего Run и сохраняется
глобально в `default-thinking-level` (`config.yaml`; имена моделей остаются
в `models.yaml`); при выборе модели с явным суффиксом `provider/model:level`
уровень синхронизируется, иначе сохраняется выбранный глобальный уровень.
`/model` открывает интерактивный выбор активной модели сессии (общее
меню выбора `pkg/menu`: `TAB`/`Shift+Tab` циклически перебирают
варианты с `(i/N)`, `Enter` выбирает, `Esc` отменяет, ввод фильтрует);
он переключает только активную модель сессии и runtime `last-model` и не
меняет `default-model` (значение по умолчанию задаётся через
`/models default-model <ref>` или команду `/models`).
Сохранение модели по умолчанию через Ctrl+S удалено.

Выделение истории (`REQ-TUI-023`, `D-66`, `D-98`) различает запросы
пользователя (`> `), сворачиваемые thinking-блоки, markdown ассистента,
tool-компоненты (`[tool]`) и очереди (`Steering:`/`Follow-up:`) маркерами
и цветами темы. Светлая тема (`light`) задаёт собственный светлый фон
(`background`) и покрывает им весь экран, чтобы тёмный текст ввода был
читаем на любом фоне терминала. Иерархия контраста: сообщение пользователя — достаточно
контрастное; промежуточный вывод (thinking, tool-компоненты, статусы,
подтверждения, очереди) — более бледный и менее заметный, не контрастный;
итоговый ответ модели — снова достаточно контрастный и отличимый от
промежуточного (тело ответа — обычный читаемый текст темы). Метки `You:` и
`Assistant:` — единый яркий жирный цветной стиль категории «кто говорит» на
фоне своей группы. При наличии фона у группы фон заполняет всю строку
целиком (включая пробелы после текста и ячейку полосы прокрутки);
plain/`NO_COLOR` читаем. Транскрипт с отступом и переносом по словам;
в fullscreen у редактора две линейки `─`, мягкий перенос и нет префикса
`> `. В отличие от pi, подсказки `/` и `@`, списки моделей и опций и
виджеты (например, `todo`) находятся над полем ввода. В fullscreen
фильтрация и обновление виджетов не сдвигают поле и курсор, если сам
ввод не переносится. При редактировании `Tab` дополняет ввод только
до общего префикса совпадений (единственное совпадение — целиком).
Для `@`-поиска общий префикс считается по именам (basename) совпадений,
начинающихся с введённого имени (включая точное имя в подкаталоге), а не по
полным путям: набранный каталог сохраняется (`@doc/C` → `@doc/CO`, если под
`doc/` есть `CODING...` и `CONFIG...`). Если в набранном каталоге есть
непосредственные подкаталоги с таким началом имени, `Tab` дополняет каталог
только по ним (как `/cd`): единственный подкаталог подставляется целиком с
`/`, несколько — до общего префикса имён; файлы и совпадения из вложенных
каталогов остаются в меню и не блокируют дополнение каталога (например,
`@doc/ai/au` → `@doc/ai/audit/`, а при двух каталогах `adr/` и `audit/`
ввод `@doc/ai/a` не меняется — как `/cd`). Пути через `~/` и каталог,
который сам является символической ссылкой, поддерживаются: при `~/work` →
ссылка на каталог с `linux/` ввод `@~/work/li` + `Tab` даёт `@~/work/linux/`
(как `/cd ~/work/li`); символические ссылки внутри подкаталогов не
разыменовываются. Совпадения по подстроке и нечёткие
совпадения остаются в меню, но не сужают префикс и не отменяют дополнение,
пока есть совпадения по началу имени.
Начальная подсветка не считается выбором. Повторный `Tab` и `Shift+Tab`
не перебирают варианты. Выберите подсказку стрелками `Up/Down` или
`PageUp/PageDown` и нажмите `Tab`, чтобы вставить её. `Enter` без явного
выбора отправляет текущий текст без подстановки (начальная подсветка не
считается выбором); после явного выбора стрелками или `PageUp/PageDown`
`Enter` применяет выбранный вариант и отправляет строку.
`Esc` закрывает подсказки, сохраняя ввод.
Вставка нормализуется (CRLF/tab/control-символы),
большие вставки (>10 строк или >1000 символов) вставляются атомарным
маркером `[paste #N <N> lines]` и раскрываются при отправке. `Ctrl+V`
(`app.input.paste`; `Alt+V` также назначен по умолчанию на Windows/WSL)
вставляет из буфера обмена в порядке pi — файлы, затем изображение, затем
текст (чтение идёт асинхронно, цикл событий TUI не блокируется):

- пути файлов (file drop): macOS `osascript`, Windows/WSL PowerShell
  `GetFileDropList` (в WSL пути конвертируются `wslpath -u`); пути с
  управляющими символами отклоняются, остальные вставляются как есть, по
  одному в строке, с окружающими пробелами, если соседний символ не
  пробельный;
- изображения: Wayland/WSL `wl-paste --list-types` → `wl-paste --type <MIME>
  --no-newline`, X11 `xclip -t TARGETS -o` → `xclip -t <MIME> -o`,
  WSL-фолбэк и Windows PowerShell `[System.Windows.Forms.Clipboard]::GetImage()`
  с сохранением PNG, macOS `pngpaste` или `osascript`; приоритет типов —
  png, jpeg, webp, gif; пустой Wayland-буфер не проваливается в устаревший
  X11. Изображение сохраняется в `we-clipboard-<rand>.<ext>` (права 0600,
  лимит 5 МиБ) и вставляется упоминанием `@path`, чтобы отправка
  прикрепила его;
- текст: Termux `termux-clipboard-get`, Wayland `wl-paste --no-newline
  --type text`, X11 `xclip`/`xsel`, Windows/WSL PowerShell `Get-Clipboard
  -Raw`, macOS `pbpaste` (лимит 1 МиБ); затем запрос OSC 52
  (`ESC ]52;c;?`, ~150 мс, ввод пользователя сохраняется), иначе подсказка
  `clipboard unavailable: use terminal paste (Ctrl+Shift+V)`.

Bracketed paste терминала (например, `Ctrl+Shift+V`) работает без
изменений. Копирование (`Ctrl+X`, `/copy`, copy-on-select, правый клик)
сначала пишет в системный буфер напрямую. На локальном X11 и Wayland
(если разрешён data-control) текст доступен до замены или выхода из we;
менеджер буфера может сохранить его дольше. Windows использует WinAPI.
Встроенные механизмы также читают текст и изображения (в Windows —
зарегистрированный PNG). Утилиты для этих форматов — необязательный резерв
(`pbcopy`; Windows/WSL PowerShell
`Set-Clipboard` через временный файл UTF-8; `termux-clipboard-set`;
`wl-copy -t text/plain`; `xclip`; `xsel`), а также отправляет OSC 52 для
удалённых сессий (`SSH_CONNECTION`, `SSH_CLIENT`, `MOSH_CONNECTION`,
`WE_CLIPBOARD_OSC52=1`) и headless-терминалов без дисплея. В графической сессии
Linux (кроме Termux; непустой TERM, не dumb) при отказе локальной
записи также отправляется OSC 52. Терминал может проигнорировать запрос;
проверьте результат вставкой. Если ничего не
сработало — сообщение `Clipboard unavailable: ...` без падения. `Ctrl+Y`/`Alt+Y`
листают kill-ring, `Ctrl+G` открывает буфер во внешнем редакторе
(`$VISUAL`/`$EDITOR`, иначе `vi`). Новая строка в редакторе: `Ctrl+J`
(работает в любом терминале), `Shift+Enter`/`Ctrl+Enter` (когда терминал
передаёт модификатор — Kitty keyboard protocol или `modifyOtherKeys`),
`\`+Enter (обратная косая черта в конце строки — обход терминалов без
`Shift+Enter`) и `Alt+Enter` в терминалах без клавиатурного протокола
(легаси ESC+CR); в терминалах с клавиатурным протоколом `Alt+Enter` ставит
follow-up в очередь.

Горячие клавиши следуют умолчаниям pi: `Ctrl+L` открывает выбор модели
(`/model`), `Ctrl+P` переключает модели вперёд, `Ctrl+Shift+P`/`Alt+P` —
назад, `Ctrl+O`
разворачивает вывод инструментов, `Ctrl+T` переключает thinking, `Ctrl+X`
копирует последний ответ ассистента, `Ctrl+V` вставляет файлы, изображение
или текст из буфера обмена (`app.input.paste`), `Ctrl+G` открывает внешний
редактор, вне автодополнения `Shift+Tab` переключает thinking, `Alt+Enter` ставит follow-up
в очередь, `Alt+Up` возвращает очередь в редактор. Действия сессий
`app.session.new`/`tree`/`fork`/`resume` доступны для назначения (по
умолчанию без клавиш). `/keys list` показывает фактические
привязки; менять их можно в `/keys` или в `~/.we/keybindings.yaml`
(`keybindings.json`), например `ctrl+l`, `ctrl+shift+p`, `alt+x`; порядок
модификаторов нормализуется, `/reload` применяет изменения. Первый вызов
`/keys` создаёт `~/.we/keybindings.yaml` (встроенные привязки по
умолчанию); `/keys --defaults` создаёт или перезаписывает файл
умолчаниями без запуска мастера. В дереве `/keys` действия
редактируются по одному: `Enter` открывает лист, символические имена через
запятую (например `Ctrl+L, Alt+X`) или нажатие комбинации при пустом поле
ввода заменяют привязку, `default` сбрасывает, `disable`/`-` отключает;
`Esc` отменяет без записи. В CLI те же действия выполняет
`we keys <action> <keys|default|disable>`.

(`@` срабатывает на границе токена (начало/пробел/
`([{<``), поддерживает fuzzy-поиск, `~/`, кавычки `@"путь с пробелами"` и
несколько упоминаний; при отправке содержимое существующего текстового
файла или изображение (image content block, до 5 MiB, если модель
поддерживает `image` в `input`) прикрепляется к сообщению/контексту
модели (отсутствующий путь — ошибка). Вложение-изображение выводится в
транскрипте inline по возможностям терминала: Kitty graphics (`ESC _G`) в
Kitty/Ghostty/WezTerm/Warp/Herdr/Rex/Orca (`ORCA_IMAGE_PROTOCOL=kitty`) и
iTerm2 (`ESC ]1337;File=`) в iTerm2, а также в терминалах, ответивших на
активную пробу Kitty graphics (`ESC _G … a=q` → `OK`), например в `cterm`;
в tmux/screen, неизвестных терминалах без ответа на пробу,
при `terminal.show-images: false` (или алиасе `show-images: false`) и
`terminal.images: false` остаётся текстовая метка `[image <mime>]` без
графических escape. Изображение в Markdown (отдельная строка вида
`![alt]` + путь или URL в круглых скобках) выводится так же inline: локальный файл (абсолютный путь,
`~/...`, путь относительно рабочего каталога сессии), `file://`-URL или
`data:image/<mime>;base64,...`. В полноэкранном режиме нажмите
**Загрузить фото (Alt+I)**, чтобы скачать HTTP(S)-фото и показать его:
небольшое — в натуральном размере (без растягивания), крупное — уменьшить
по доступной ширине транскрипта с сохранением пропорций. Автоматической загрузки нет. При ошибке метка показывает
краткую причину (таймаут, слишком большое или неподдерживаемое изображение,
повреждённое изображение либо недоступность), повтор возможен. Без графики или в режиме
`regular` остаётся текстовая метка `[image: <alt>]`. Обычная веб-ссылка
копируется кликом или **Alt+L** в полноэкранном режиме. При
`terminal.hyperlinks: auto` (по умолчанию) адрес Markdown-ссылки виден в
скобках, если поддержка OSC 8 не определена, в том числе в tmux и screen.
`false` всегда показывает адрес, `true` принудительно включает OSC 8 в
цветном режиме. Если видно несколько ссылок или фото,
соответствующая клавиша открывает меню: ↑/↓ — выбор, Enter — подтвердить,
Esc — отменить. Ссылки за пределами экрана недоступны. Ключи: `terminal.show-images`
(включить вывод, умолч.
`true`), `terminal.image-width-cells` (предельная ширина в ячейках, умолч. `0` —
доступная ширина транскрипта; положительное значение ограничивает
ширину, кламп 200; изображение не растягивается сверх натурального размера),
`terminal.images` (`auto|kitty|iterm2|false`, умолч. `auto` — определение по
окружению и активной пробе; явное `kitty`/`iterm2`/`false` действует
независимо от окружения, включая tmux). Размер в ячейках считается из
пиксельных размеров изображения и геометрии ячейки терминала (запрос
`CSI 16 t`, до ответа — 9x18 px); при неизвестной геометрии, не-PNG под
Kitty и превышении 5 MiB выводится та же метка.
При переполнении транскрипта справа появляется полоса прокрутки (`│`/`┃`),
бегунок двигается PageUp/PageDown/колесом, а Ctrl+Up/Down — плавно на шаг
`scroll-lines` (1..8, по умолчанию 2; `we config scroll-lines 2`);
когда всё помещается, полоса скрыта. Полоса остаётся непрерывной и на
строках выводимого inline-изображения (включая его якорную строку). Режим полосы задаётся `fullscreen-scrollbar: auto|always|hidden`
(по умолчанию `always`; `auto` показывает её кратковременно при прокрутке)
в файле конфигурации или через `we config fullscreen-scrollbar <mode>` (в TUI — `/config fullscreen-scrollbar <mode>`). `double-escape-action: tree|fork|none` (по умолчанию `tree`) задаёт действие двойного Esc на пустом редакторе; Ctrl+C завершает только при двух нажатиях в пределах 500 мс. `/config` настраивает `config.yaml`: без аргументов открывает дерево файла (`TAB`/`Shift+Tab` циклически перебирают секции/листья с `(i/N)`, `Enter` открывает/применяет, `Esc` возвращает/отменяет без записи, ввод фильтрует), `/config <путь>` читает значение, `/config <путь> <значение>` записывает, `/config unset <путь>` сбрасывает, `/config show`, `/config validate`, `/config reload` проверяют и перечитывают настройки. Вызовы/результаты инструментов показываются сворачиваемыми компонентами (`Ctrl+O` разворачивает вывод инструмента), thinking-блоки сворачиваются/разворачиваются `Ctrl+T` (или скрываются `hide-thinking-block: true`), а `!команда`/`!!команда` выполняют ограниченный пользовательский shell-компонент (`!!` также отправляет вывод модели). `we config <путь> [<значение>]`/`unset <путь>` в CLI и `/config <путь> [<значение>]`/`unset <путь>` в TUI работают с путями схемы и применяют redaction на лету; при достижении `max-steps` продуктивное окно продолжается автоматически (контрольная точка со статусом, без финального обрыва), а непродуктивное окно завершается статусным fallback с подсказкой `continue` (не ошибка); жёсткие пределы — ресурсные бюджеты/застой/ошибка провайдера/отмена; исход хода сохраняется в сессии (`run-outcome`) и показывается в HTML-экспорте сессии (`outcome: <reason> (steps=…, tool_calls=…, retries=…)`); если ошибка провайдера или отмена прервали потоковый ход, уже полученный текст ассистента остаётся в транскрипте, сохраняется в сессии (в демаскированном виде) и печатается `we run` перед ошибкой; обрыв ответа по `max-tokens` обрабатывается как восстановимый ход: оборванный видимый текст продолжается в том же ходе без инструментов (не более 8 продолжений), неполный `tool_use` не исполняется — модель получает ошибку `tool_result` и переиздаёт вызов частями, thinking-only обрыв остаётся явной ошибкой (по умолчанию `max-tokens: 32768`); авто-компакция срабатывает перед запросом при превышении `context-window − reserve-tokens`, а `/compact` использует LLM-суммаризацию (с архивом и откатом при ошибке). Параметр `auto-continue-at-usage-limit: true` (по умолчанию `false`, `we config auto-continue-at-usage-limit true`, `/config auto-continue-at-usage-limit true`) заставляет `we` дождаться сброса лимита провайдера (из `Retry-After`, заголовков reset или текста ошибки; ожидание ограничено и отменяется `Esc`) и автоматически повторить тот же запрос вместо ошибки; статусная строка показывает `Retrying (i/n) in Ns...`.
Цены моделей можно задать в `models.yaml` (`input-cost`, `output-cost`,
`cache-read-cost`, `cache-write-cost`, `currency`, за 1M токенов); для
локальных моделей — `power-watts`, `energy-price-kwh` и
`energy-j-per-token` (команды `we models energy`,
`we models calibrate`, TUI `/models energy`/`calibrate`;
приоритет Дж/токен над мощностью × время). Поле стоимости в
футере выводится **только если тариф указан в настройках модели**
(`$...`/валюта, без подписи `cost:`); без тарифа оно отсутствует.
В JSON/RPC `usage` есть `cost`, `cost_known`, `currency`, `energy_kwh`,
`duration_ms`. Контекст в футере показывается как
`<использовано>%/<всего>` с множителями `K`/`M` (например,
`12.5%/128K`; без подписи `ctx:`); `всего` — `context-window` модели, а при его отсутствии
используется документированный fallback `128K`, поэтому процент
заполненности выводится всегда.

В стартовом приветствии пять блоков, разделённых пустыми строками:
(1) цветной ASCII-баннер `WE` + `We Extend the commons` и версия
`v<Version>+<GitHash>` (без времени сборки; полные данные —
`we --version`/`-v`); (2) краткая справка (`/help` и клавиши);
(3) `[Context]` (AGENTS.md/CLAUDE.md, роли); (4) `[Extensions]`
(расширения и MCP); (5) `[Skill]` (SKILL.md). В секциях указывается
область `user`/`project`/`global` или `none` (без содержимого и
секретов); `quiet-startup: false|true|header` скрывает приветствие
(`header` оставляет только строку версии). В двух
нижних строках футера: каталог/ветка/модель и
сессия/контекст/`↑`/`↓`/`tx:`/`rx:`/стоимость/режим/thinking/правила (режим и тема —
в `/config permission-mode`/`/config theme` и `/keys list`); значения футера раскрашены семантическими
цветами активной темы, а линейки редактора — контрастным цветом `rule`.

В футере путь внутри `$HOME` показывается как `~`/`~/...`, вне дома —
полный путь. Встроенная тема `pi` — pi-вдохновлённая палитра с цветовыми
и фоновыми акцентами (цвета задаются темой; доступны темы `dark`…`pi`).

Вывод TUI — упорядоченный типизированный транскрипт (REQ-TUI-038): элементы `user`/`thinking`/`tool`/`assistant`/`service` выводятся в хронологическом порядке событий, thinking сохраняется после `turn_end` и сворачивается/раскрывается `Ctrl+T` (маркер `thinking:` в plain/`NO_COLOR`; скрытый режим оставляет `thinking: hidden (Ctrl+T to show)`), промежуточный текст ассистента идёт в промежуточной группе без `Assistant:`, а `Assistant:` помечает только финальный ответ. Инструменты рендерятся по типу (`read` — путь/диапазон, `write` — путь и превью содержимого, `edit` — diff, `bash` — команда и вывод, `grep`/`find`/`ls`/MCP/`agent`, generic fallback): шапка `[tool] <name> (<status>) [<duration>] <сводка>`, превью результата `output.preview-lines` (по умолчанию 8) с `... N more lines (Ctrl+O to expand)`, ошибки всегда видны с причиной/`exit code`; сырой JSON не является основным выводом. В `regular` режиме транскрипт печатается append-only в нативный scrollback полной историей без preview-обрезки (`quiet`/`hidden` оставляют маркер без тела), `Ctrl+T`/`Ctrl+O` не перерисовывают уже напечатанное. Политика шумности — секция `output` в `config.yaml`/`config.json`: `output.level` (`quiet|normal|verbose|debug`, умолч. `normal`), `output.thinking`/`output.tools` (`inherit|hidden|head|full`, умолч. `inherit`), `output.timings` (`off|steps|steps+tools|full`, умолч. `steps+tools`), `output.preview-lines` (1..100, умолч. 8), `output.thinking-lines` (1..100, умолч. 4), `output.expand-all` (bool, умолч. `false`); настройка применяется на лету через `/config output.level <значение>` / `we config output.level <значение>` (и `unset`) и секцию `output` дерева `/config`; pi-совместимый `hide-thinking-block: true` эквивалентен `output.thinking: hidden` при `inherit`/незаданном, явный `output.thinking` приоритетнее. `quiet` оставляет вопрос/ответ/маркеры/ошибки и конспект `steps: N · time: Xs`, `normal` — головы 4/8 строк и длительности tool, `verbose` — головы 12/20 и per-step строки, `debug` — полные тела и сырые аргументы.

Положение курсора, выделение и усечение учитывают ширину в ячейках
терминала и сохраняют целые графемы. Текст переносится прежде всего по словам. Для длинных фрагментов без
пробелов перед принудительным разрывом учитываются границы Unicode.
В Markdown-таблицах заголовки и значения переносятся внутри столбцов.
При изменении размеров полноэкранного окна таблица перестраивается.
Ширина emoji и составных графем при запуске измеряется в вашем терминале
через позицию курсора, поэтому рамки таблиц и отступы совпадают с
фактическими ячейками; если терминал не ответил, используется стандартный
расчёт. Исходный текст сообщений при этом не изменяется.
В очень узком окне исчезают отступы, столбцы выводятся группами без усечения.

LaTeX-математика в транскрипте (`SPEC-T` §5.13, `D-148`): inline
`$...$`/`\(...\)` и display `$$...$$`/`\[...]` в сообщениях
пользователя и ассистента рендерятся в Unicode (греческие буквы,
операторы, дроби, корни, матрицы/`cases`, пределы, `\text`) без внешних
программ и без отдельного ключа конфигурации (в pi 1.10.0 нет
`markdown.latex`; рендер включён как у pi). Неподдерживаемая/ошибочная
формула, превышение доступной ширины или незакрытая формула во время
стриминга показываются исходным LaTeX; fenced-блоки кода остаются кодом
(для `latex|math|tex` сохраняется текстовый fallback `[<lang> text
fallback]` + исходный текст); thinking остаётся сырым; plain/`NO_COLOR`
безопасен и строки не выходят за ширину терминала.

Mermaid-диаграммы в транскрипте (`SPEC-T` §5.14, `D-148`):
fenced-блоки `mermaid` (flowchart/graph с `subgraph`, sequence, class,
state, ER, pie, mindmap, timeline, gitGraph) в сообщениях пользователя,
ассистента и итоговых сводках рендерятся Unicode-артом (`pkg/mermaid`,
порт `lovely-mermaid` без внешних программ; thinking не
рендерится). Режим задаёт `markdown.mermaid` в `config.yaml` (`off` —
всегда текстовый fallback `[mermaid text fallback]` + исходный код,
`final` — только завершённые блоки, `streaming` — по умолчанию, в том
числе во время стриминга, когда незакрытый блок обновляется по мере
поступления). Горизонтальная диаграмма семейства графов (flowchart/
graph с `LR`/`RL`, state, class, ER с горизонтальным `direction`), не
помещающаяся по ширине, автоматически перестраивается в вертикальную
раскладку (`TD`) и показывается артом этой раскладки; если и она не
помещается, а также при ошибке рендера или завершённой диаграмме с
предупреждениями парсера показывается текстовый fallback (для
предупреждений добавляется строка `Mermaid diagram not
rendered: <warning>`); в цветном режиме роли (рамки, текст, линии,
подписи, заголовок) и `classDef`/`click`-ссылки стилизуются темой
транскрипта; plain/`NO_COLOR` безопасен и строки не выходят за ширину
терминала.

История — структурированный диалог человек↔LLM (`REQ-TUI-023`, `D-66`):
три группы, разделённые пустыми строками, — ваш вопрос (под `You:`, без префикса `> `),
промежуточный вывод между вопросом и ответом (thinking, инструменты,
approval, статусы, ошибки, очереди) и итоговый ответ ассистента
(`Assistant:` + markdown). Тема задаёт тон и фон вопроса и ответа
(`user-message-text`/`user-message-bg`, `assistant-message-text`/`assistant-message-bg`);
промежуточный вывод приглушается менее контрастным цветом темы
(`intermediate-text`/`intermediate-bg`, fallback `muted`). Маркеры читаемы
без цвета; plain/`NO_COLOR` остаётся читаемым. Раскладка адаптируется к размеру терминала (`REQ-TUI-020`): 80x24 и
больше сохраняют полный двухстрочный футер; малые терминалы вплоть до
40x10 используют компактный однострочный футер с сокращённым каталогом и
именем модели (дополнительные поля убираются по мере сужения), сохраняя
редактор, курсор, транскрипт и ввод. Автопроверки TUI: `make tui-tmux-check` (tmux 80x24, сравнение с pi при
наличии) и `make tui-pty-check`; методика — SKILL
`.agents/skills/we-tui-testing/SKILL.md`, реестр `doc/ai/qa/TUI-CHECKS.tsv`,
протокол `doc/ai/qa/0001.tui-pi-parity.md`.

## Расширения

`we ext new|lint|test|pack|install|export|import|list|enable|disable|uninstall`.
Lua-расширения исполняются встроенным pure-Go `gopher-lua` в песочнице
(без `os/io/require`), с `json.encode/decode`, `we.log`, `we.permission`
и таймаутом; `we ext test` выполняет lint и runtime smoke: Lua init/register, Go/Python initialize/register внутри sandbox (исходный код Go нужно собрать, например `go build -o main main.go`); `we ext invoke <path> <tool> [json]` напрямую вызывает зарегистрированный Lua/Go/Python инструмент для диагностики; шаблоны `we ext new` — рабочие минимальные примеры для всех рантаймов.
Флаг включения хранится в `~/.we/extensions.yaml` (JSON `extensions.json` —
второй формат; 0600, по умолчанию enabled). `we ext uninstall <name> --yes
[--dir]` удаляет только каталог установленного расширения после проверки
манифеста (симлинки/чужое имя отклоняются). В TUI те же команды управления
доступны через `/ext`: `/ext list`/`ls`, `/ext enable <name>`,
`/ext disable <name>`, `/ext uninstall <name> --yes` (без `--yes` —
подтверждение `confirm: run /ext uninstall <name> --yes` без удаления),
`/ext config ...` и authoring-подкоманды
`new|lint|test|invoke|pack|export|install|import|keygen`; изменения
включённости/удаления уже загруженных расширений применяются со следующего
запуска TUI (`REQ-TUI-045`).

Проверка `.we-pack` (`D-48`): `we ext keygen --out ./signer` создаёт пару
ключей Ed25519 (`signer.key` 0600, `signer.pub`), `we ext pack <dir> --sign`
(или `--sign-key ./signer.key`) добавляет detached `MANIFEST.sig`; при `--sign`
ключ по умолчанию автоматически создаётся в `~/.we/keys/we-signing.key` при
отсутствии, а пользователю сообщаются пути/отпечаток (zero-config), а `we ext install
<pack>` печатает `review-hash`/подпись/permissions до требования `--yes`;
доверенные `.pub`-ключи кладутся в `~/.we/trusted-keys` (или `--trusted-keys
DIR`). Без доверенного ключа требуется явный `--yes`; подменённый файл или
неверная подпись отклоняются. `--review-token sha256:<hash>` фиксирует
проверенный хэш пакета.

Go- и Python-расширения — JSON-RPC 2.0 stdio-процессы, запускаемые `we run`/TUI внутри Linux bubblewrap с очищенным env, маскированием секретов/agent-store и сетью только при явном разрешении (`D-36`); без bubblewrap они недоступны с явной ошибкой. Для Go соберите `go build -o main main.go`; собранный соседний `main` используется автоматически, если entry манифеста — `main.go`. `we ext test` проверяет манифесты/entry и загрузку Lua; `we ext invoke <path> <tool> [json]` напрямую вызывает зарегистрированный Lua/Go/Python инструмент.

Включённые Lua-расширения из `~/.we/ext/<name>` (и доверенных `.we/ext/<name>`) загружаются в `we run` и TUI: инструменты из `register()` регистрируются рядом со встроенными/MCP и вызываются через `invoke(name, args)` с таймаутом; объявленные `hooks` получают события жизненного цикла/агента (`agent_start/end`, `tool_call`, `tool_execution_start/end`, `tool_result`, `message_update`, `error`) с изоляцией ошибок, а объявленные `commands` появляются как TUI-команды `/<name>`; Lua capability-помощники `we.fs`/`we.exec`/`we.secrets` проверяют права манифеста. Отключённые расширения и конфликты имён пропускаются. Проектные расширения требуют `we trust allow`.

## MCP

`we mcp add <имя> --command ...` настраивает stdio-серверы; `--url https://...`
— Streamable HTTP (JSON или SSE-ответы, заголовки через `--header`).
Ветка `mcp` поддерживает операции `list|add|edit|remove|enable|disable|expose|probe|call|login|logout`
(в TUI — `/mcp`).
Проектный `.we/mcp.yaml` загружается только после `we trust allow`.
`we mcp probe <имя>` выполняет initialize/tools/list, а `we mcp call <имя> <tool> [json]` вызывает инструмент; `we run` и TUI
регистрируют прямые инструменты `mcp__<server>__<tool>`; серверы с `exposure: deferred`/`codemode` доступны через мета-инструмент `tool_search`, который включает найденные инструменты для следующего шага модели. OAuth login/logout (`D-35`): `we mcp login <имя>` запускает authorization-code + PKCE flow с локальным callback, при отсутствии client-id автоматически регистрирует клиента и сохраняет access-token в `auth.yaml` (0600, не печатается); `we mcp logout <имя>` удаляет его. Если сервер использует явные заголовки — применяйте `--header`; секреты в общем `get`/`show`/`list` не показываются.

Расширения с `runtime: mcp` загружаются в `we run`, TUI и `we doctor`: включённое расширение читает `entry` манифеста (`mcp.yaml`/`mcp.json` или иное имя, например `servers.yaml`) как конфигурацию MCP-серверов. Серверы пользовательских расширений (`~/.we/ext`), затем доверенных проектных (`.we/ext`) добавляются к явным `~/.we/mcp.yaml`/`.we/mcp.yaml`; явный файл переопределяет одноимённый сервер расширения, `--no-extensions` отключает серверы расширений, `--no-mcp` — все MCP-серверы. Невалидный сервер расширения пропускается с предупреждением.

Внешние серверы Firefox: `we` — MCP-клиент и не содержит встроенных MCP-серверов (`we mcp-server`/`--builtin` отсутствуют). Firefox подключается как внешний сервер: отдельный исполняемый файл `we-mcp-firefox` (сборка `make build-mcp-firefox`, stdlib Go, WebDriver BiDi на `127.0.0.1`, инструменты `browser_status`, `browser_tabs`, `browser_navigate`, `browser_snapshot`, `browser_click`, `browser_type`, `browser_evaluate`, `browser_screenshot`, `browser_wait`) через `servers.yaml` расширения `runtime: mcp` (`we ext pack extensions/firefox`, затем `we ext install firefox-0.1.0.we-pack --yes`) или запись `mcp.yaml` (`we mcp add firefox --command we-mcp-firefox`). Альтернатива — любой сторонний внешний MCP-сервер, например `npx -y @playwright/mcp --browser firefox`, указанный в `servers.yaml`/`mcp.yaml`. Подключение и замена сервера не требуют изменения и пересборки исполняемого файла `we`. Ограничения: управляется только Firefox с WebDriver BiDi; при активной чужой BiDi-сессии на том же порту будет явная ошибка; содержимое страниц — недоверенный ввод, его инструкции не должны менять права или политику `we`.

### API MCP и способы расширения

MCP-клиент `we` настраивается файлом `~/.we/mcp.yaml` (или `mcp.json`),
проектным `.we/mcp.yaml` и командой `we mcp`/`/mcp`
(`list`, `add`, `edit`, `remove`, `enable`, `disable`, `expose`, `probe`,
`call`, `login`, `logout`); `exposure` задаёт `direct`, `codemode` или
`deferred`, OAuth-токены хранятся в `~/.we/auth.yaml` (0600), а `we doctor`
и `we mcp probe` показывают состояние серверов без секретов.

Внешний MCP-сервер — отдельный процесс или HTTP-endpoint: stdio
(построчный JSON-RPC 2.0, stdout только протокол, stderr — диагностика)
или Streamable HTTP/SSE; обязательные методы `initialize`, `tools/list`,
`tools/call`, инструмент описывается `name`/`description`/`inputSchema`,
результат — `content`/`isError`. Инструменты регистрируются как
`mcp__<server>__<tool>` (или через `tool_search` для `codemode` и
`deferred`) и подчиняются правам, подтверждениям и маскированию `we`.
Пример — внешний `we-mcp-firefox` (`browser_*`): сборка
`make build-mcp-firefox`, пакет `extensions/firefox` с `runtime: mcp`
или `we mcp add firefox --command we-mcp-firefox`; пересборка
исполняемого файла `we` не требуется. `we` остаётся MCP-клиентом:
встроенного MCP-сервера и подкоманды `we mcp-server` нет.

Второй способ расширения — Lua-расширение (`runtime: lua`): манифест
`manifest.yaml` с permissions (запрет по умолчанию), функции `register`,
`invoke`, `event`, `shutdown`, инструменты/команды/хуки/флаги и
capability-API (`we.fs`, `we.exec`, `we.secrets`, `we.config`, `we.net`,
`we.model`, `we.agent`, `we.session`, `we.storage`, `we.events`, `we.ui`).
Подробное описание обоих способов, форматов и примеров — в
[руководстве автора расширений](extensions.ru.md).

## Индекс рабочего пространства

В `we` нет встроенного индексатора. Индексацию рабочего пространства
выполняют внешние расширения-провайдеры индекса: эталонные провайдеры в
`extensions/index-*` покрывают Bash, C/C++ (с заголовками), C#,
Markdown/TXT/man, Go, JavaScript/TypeScript, Lua, Python и Rust. Каждый
провайдер объявляет `provides.index` в манифесте, владеет своим анализатором
и держит собственную приватную базу SQLite; ядро предоставляет только
реестр, выбор, файловый брокер, приватное хранилище, проверку, объединение,
лимиты, маскирование и форматирование. Установите провайдера как обычное
расширение (`we ext pack extensions/index-go`, `we ext install <pack> --yes`,
`we ext enable index-go`); подробности — в
[руководстве пользователя расширений](extension-user-guide.ru.md) и
[руководстве автора расширений](extensions.ru.md). Без включённого
провайдера `we idx` печатает `no index provider available (install and
enable an index provider extension, for example index-go, index-c-family,
index-rust, index-docs)` и завершается с кодом 1; `we doctor` показывает ту же
диагностику, а read-only инструмент агента `idx` не регистрируется. В этом
случае нет вызова модели, сканирования рабочего пространства и доступа к
кэшу; `--no-extensions` или отозванный грант убирают инструмент так же.

Каждый провайдер хранит одну приватную базу SQLite на провайдера и
канонический корень рабочего пространства в `$WEIDX_STORE_DIR` или
`${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/<provider>.sqlite` (каталог
0700, файл 0600, `O_NOFOLLOW`), вне git; прежние единые расположения
`${XDG_CACHE_HOME:-~/.cache}/we-idx-db/` и `we-idx/` не используются. Квота
по умолчанию — 64 МиБ на все базы провайдеров одного корня суммарно,
переопределение — `WEIDX_QUOTA_MB` (1..8192 МиБ); она учитывает все базы и
их вспомогательные файлы `-journal`, `-wal` и `-shm`, а запись сверх квоты откатывается без повреждения
опубликованного снимка. Квоту также можно задать ключом конфигурации
`index.quota-mb` (1..8192, по умолчанию 64); `WEIDX_QUOTA_MB` приоритетнее
`index.quota-mb`, который приоритетнее умолчания. Порядок провайдеров
задаёт `index.priority` (список id), а `index.disabled` оставляет
провайдера зарегистрированным, но невыбираемым — это штатный способ
разрешить конфликт покрытия; id в обоих списках одновременно — ошибка
конфигурации. Свежесть определяет провайдер: эталонные провайдеры
сверяют скан с отпечатками содержимого `sha256` перед каждым запросом,
повторно разбирают только изменённые файлы и публикуют поколение одной
транзакцией. Каталоги `target` обрабатываются на общих основаниях и могут
включать сгенерированный исходный код.

- CLI: `we idx build|check|stats|search <text>|sym <name>|refs <name>|file <path>|map [filter]|docs [filter]|export|mcp`; опции `--root DIR`, `--json`, `--limit N` (по умолчанию 200, максимум 500), `--language LANG`, `--provider ID`, `--path FILE`, а у `build` — опция `--maps`, пересобирающая `doc/ai/index/{PACKAGES,DOCS,README}.txt` отдельным детерминированным генератором (`make index`, гейт `make index-check`). Коды: 0 — успех; 1 — отсутствующий или устаревший `check`, пустой результат запроса, нет подходящего провайдера или сбой провайдера; 2 — ошибка использования.
- Вывод: объявления и секции — компактные диапазоны `path:start-end`, упоминания — `path:line`; фасад проверяет недоверенные ответы провайдеров, объединяет и дедуплицирует записи нескольких провайдеров, применяет лимиты и маскирует секретоподобные значения до вывода CLI, JSON, инструмента и MCP.
- Матрица части и ошибок: ответ провайдера — `complete`, `partial` или `error`; сводный ответ называет неполного или упавшего провайдера и никогда не отбрасывает его молча. Структурные действия (`sym`, `file`, `map`, `docs`, `export`) отказывают по fail-closed; `refs` и `search` при частичном провайдере возвращают явно помеченный частичный результат.
- Инструмент агента `idx` (только чтение): регистрируется только при хотя бы одном включённом, доверенном и неотозванном провайдере; действия `search|sym|refs|file|map|docs|stats`, вход `action`/`query`/`name`/`path`/`filter`/`limit`/`language`/`provider`; входит в read-only класс прав (`ask`/`accept-edits`/`full-access`, директивы `read-all`/`all`, read-гранты каталогов).
- Другие агенты: `we idx mcp` запускает stdio JSON-RPC 2.0 MCP-сервер (`initialize` с эхом protocolVersion, `ping`, `tools/list`, `tools/call`) с инструментами `search|symbol|refs|file|map|docs|stats` и без сетевых портов; без провайдера мост всё равно запускается, а вызовы инструментов возвращают явную диагностику как ошибку; `we idx export [--root DIR]` печатает JSON-снимок из одной транзакции с маскировкой секретов и отказывает при неполном разборе: снимок содержит до `--limit` записей на провайдера, `truncated` отмечает, что записей больше, а производные представления (`refs`, `map`) в снимок не входят.
- Безопасность: файловый брокер рабочего пространства никогда не переходит по симлинкам и отклоняет двоичные файлы, секретоподобные имена, пути за пределами корня рабочего пространства и слишком большие файлы; грант `index` перепроверяется при каждом вызове; приватные файлы базы проверяются по владельцу, типу, режиму, числу ссылок и размеру; секретоподобные значения редактируются в выводе CLI/JSON/инструмента/MCP; структурные ответы и экспорт отказывают при неполном разборе.
- `we doctor` и `we idx stats` показывают состояние, версию контракта и счётчики каждого провайдера либо диагностику об отсутствии провайдера.
- TUI: `/idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]` выполняет те же подкоманды и флаги через фасад провайдеров индекса и печатает вывод в транскрипте без вызова модели и approval; без аргументов печатает подсказку usage, `TAB` дополняет десять подкоманд и флаги (`--maps` после `build`), а `/help /idx` (или `/idx --help`) показывает справку команды. Без установленного или включённого провайдера возвращается явная диагностика (`error: we idx: no index provider available ...`) без скана и доступа к кэшу; `/idx mcp` в TUI отклоняется, так как stdio MCP-мост — только CLI (`we idx mcp`).

```bash
we idx build
we idx search "workspace index"
we idx sym ServeMCP
we idx refs ParseDirective
we idx check
we idx export
we idx mcp
```

### Подключение других агентов (opencode, pi, codewhale)

Мост один — `we idx mcp`; настраивается в конфигурации агента (MCP stdio,
без портов и без установки сервера в проект):

- **opencode** — `~/.config/opencode/opencode.jsonc`, ветка `mcp.servers`
  (`opencode mcp add weidx --global -- we idx mcp`):

```jsonc
"mcp": { "servers": { "weidx": { "type": "local", "command": ["/path/to/we", "idx", "mcp"] } } }
```

- **pi** — `~/.pi/agent/mcp.json` (глобально) или `.pi/mcp.json` в доверенном
  проекте; `"exposure":"direct"` даёт инструменты `mcp__weidx__<tool>`
  (по умолчанию `codemode`), проверка — `pi mcp list`:

```json
{"mcpServers":{"weidx":{"command":"/path/to/we","args":["idx","mcp"],"exposure":"direct"}}}
```

- **codewhale** — `~/.codewhale/mcp.json` (глобально) или `.codewhale/mcp.json`
  в проекте; проверка — `codewhale mcp tools weidx`:

```json
{"mcpServers":{"weidx":{"command":"/path/to/we","args":["idx","mcp"]}}}
```

- **CLI-baseline** (без MCP и настройки агента) — те же запросы в shell:
  `we idx search <text>`, `we idx sym <name>`, `we idx refs <name>`,
  `we idx file <path>`, `we idx map [filter]`, `we idx docs [filter]`,
  `we idx stats`; `we idx check` — свежесть индекса (код 1 — индекса нет или он
  устарел; следующий запрос обновит его сам).

### Навигация по репозиторию (шаблон раздела `AGENTS.md` проекта)

```markdown
## Навигация по репозиторию

- «Где это / кто вызывает» — сначала индекс `we`, потом `grep`/`find`:
  1. `we idx search "<текст>"` — объявления и документы;
  2. `we idx sym <имя>` / `we idx refs <имя>` — объявление и упоминания;
  3. `we idx file <путь>`, `we idx map [фильтр]`, `we idx docs [фильтр]`,
     `we idx stats` — файл, карта пакетов, документы, состояние провайдеров.
- MCP `weidx` подключён — те же действия инструментами `search`, `symbol`,
  `refs`, `file`, `map`, `docs`, `stats` (имена зависят от агента:
  `mcp__weidx__symbol`, `weidx.symbol`, `mcp_weidx_symbol`): вызывать их,
  а не только CLI.
- `we idx check` — свежесть индекса; каждый активный провайдер обновляет
  свою базу перед запросом.
  В ответе указывать `файл:строка`; `grep`/`find`/чтение целиком — запасной
  путь.
```

### Если результат навигации неполный

- Инструмент `idx`: модель получает до 16 КиБ текста; диагностика `partial`
  важнее целых строк с результатами. `...[truncated]` означает, что записи
  не вошли в ответ, а не то, что провайдер дал неполный результат. Полный
  пустой результат — `no matches`; структурное действие, которое зависит
  от неполного провайдера, по-прежнему завершается ошибкой. Предел текста
  не применяется к `we idx`, `/idx`, MCP или JSON. Например, попросите
  агента снова найти `ServeMCP` с `path` равным `internal/cmd`, затем
  прочитать найденный диапазон.
- Инструмент `grep`: `limits.search-max-lines` — общий лимит на вызов.
  `...[truncated]` появляется, только если в пределах прежнего обхода
  (до 5000 элементов) найдено ещё одно разрешённое совпадение. Отсутствие
  маркера не означает, что поиск охватил всё дерево; повторите его в
  конкретном каталоге или файле.
- Инструмент `read`: `offset` — номер первой строки (с единицы), `limit` —
  число строк. Инструмент выбирает диапазон до применения
  `limits.read-max-bytes`. Если видите `...[truncated]`, запросите меньше
  строк, например `offset: 32770, limit: 10`. Подтверждённый конец файла —
  не ошибка. Если весь файл нельзя проверить или он больше предела
  (большего из 16 МиБ и `limits.read-max-bytes`), инструмент вернёт ошибку
  без содержимого даже при запросе первой строки.

## Справка и man

```bash
we -h            # краткий список опций (flag-стиль)
we --help        # полная английская справка (описание/env/флаги/примеры)
we help run
we help models
man we           # doc/man/we.1 (EN), doc/man/we.ru.1 (RU)
```

## Файлы

Каталог агента по умолчанию — `~/.we/` (переопределяется `WE_AGENT_DIR`
или глобальным `--agent-dir`). Все файлы конфигурации — YAML по
умолчанию; JSON — второй вариант (файл `*.json`). Точные списки ключей —
`we --genconf` / `SPEC-B` §2.

- `~/.we/config.yaml` (`config.json`) — настройки: тема, права,
  маскирование, лимиты, TUI/мышь, `session-dir`; pi-алиас `models` —
  только входной алиас `enabled-models` (сливается при загрузке,
  записывается как `enabled-models`; отдельного листа и команды нет);
- `~/.we/models.yaml` (`models.json`) — провайдеры и модели
  (`default-model`, `default-ref`, `last-model`, `providers`, цены/энергия);
  `default-model` принимает `provider/model[:thinking]`, `last`, `default`
  или `auto` (явный fallback селекторов — `default-ref`);
- `~/.we/auth.yaml` (`auth.json`, 0600) — ключи/токены провайдеров и MCP;
- `~/.we/permissions.yaml` (`permissions.json`, 0600) — правила и гранты
  прав (ключ — канонический путь workspace);
- `~/.we/mcp.yaml` (`mcp.json`) — MCP-серверы (stdio/HTTP/OAuth);
- `~/.we/mcp-hashes.yaml` — хэши определений инструментов MCP для
  rug-pull проверки (удалите запись сервера для повторного одобрения);
- `~/.we/lock/` (0700) — файлы блокировки записи файлов конфигурации
  (`config.yaml.lock`, `models.yaml.lock`, режим 0600; для проектных
  файлов — `.we/lock/`); в каталогах файлов конфигурации `*.lock` не
  создаются, устаревшие `*.lock` удаляются при следующей записи;
- `~/.we/snapshots/<id>/` — снимки файлов до изменения (0600) для
  операций write/edit; просмотр/откат — `we snapshot list|restore`;
- `~/.we/audit/audit.jsonl` (0600) — append-only журнал аудита
  нормализованных решений инструментов (digest аргументов/ресурса, режим,
  правило, подтвердивший, результат), запусков субагентов и изменений
  безопасности (configuration/redaction/trust/permissions); сырые аргументы и
  секреты не хранятся; просмотр/экспорт — `we audit list|export`
  (`WE_AUDIT_DIR` переопределяет каталог);
- `~/.we/trust.yaml` (`trust.json`) — решения доверия проектам;
- `~/.we/keybindings.yaml` (`keybindings.json`) — горячие клавиши TUI
  (создаётся при первом `/keys` или `/keys --defaults`; до
  этого действуют встроенные умолчания);
- `~/.we/extensions.yaml` (`extensions.json`) — флаги включения
  расширений;
- `~/.we/themes/*.yaml` (`*.json`) — пользовательские темы TUI;
- `~/.we/sessions/` — **сессии JSONL** (`<id>.jsonl`); каталог
  переопределяется `WE_SESSION_DIR`, `--session-dir` или ключом
  `session-dir` в `config.yaml`; `--no-session` отключает сохранение
  сессии;
- `~/.we/ext/<name>/` — установленные расширения; `~/.we/keys/we-signing.key` —
  ключ подписи Ed25519 (0600); `~/.we/trusted-keys/*.pub` — доверенные
  ключи проверки пакетов;
- `~/.we/skills/`, `~/.we/prompts/`, `~/.we/agents/` — пользовательские
  скилы, шаблоны промптов и роли субагентов (`agents/*.md` с `model`,
  `max-steps`, `max-tokens`, `max-duration`; также совместимый каталог
  `~/.agents/skills/`);
- проектные файлы (загружаются только после `we trust allow`): `.we/config.yaml`,
  `.we/models.yaml`, `.we/permissions.yaml`, `.we/mcp.yaml`, `.we/ext/`,
  `.we/skills/`, `.we/prompts/`, `agents/`, `AGENTS.md`/`CLAUDE.md`;
  проектные `permission-mode` и `redaction` могут только сужать
  пользовательские настройки. Редактируемые проектные файлы адресуются
  общими опциями `--path FILE` (`config`, `models`, `mcp`, включая корень
  дерева: `we config --path .we/config.yaml ...`, `we models --path
  .we/models.yaml ...`) и `--scope project [--project <ws>]` (`mcp`,
  включая `edit`, пути `servers.<name>.*` и дерево: `we mcp --scope
  project ...`); `--path FILE` приоритетнее `--scope`, `--scope global` —
  пользовательский файл по умолчанию, workspace по умолчанию — текущий
  каталог. В TUI те же опции ставятся после slash-команды (`/config --path
  .we/config.yaml ...`, `/mcp --scope project ...`). Проектный
  `.we/permissions.yaml` — политика сужения только для чтения: команды
  его не пишут, выдачи идут в пользовательский `permissions.yaml` по
  workspace, а `we permissions list --project <ws>` показывает правила из
  проектного файла.

## Приложение A. Справочник по командам и опциям

Краткий справочник. Полные описания — `we --help`, `we help <команда>`,
`we <команда> -h`/`--help` и man-страницы `doc/man/we.ru.1` / `doc/man/we.1`.

### Команды

| Команда | Назначение |
|---|---|
| `we [опции] [--] [@files...] [prompt...]` | задача по умолчанию (то же, что `we run`) |
| `we run [опции] <prompt...>` | один запуск агента с инструментами; `-p` — печатный режим |
| `we tui` | интерактивный TUI (`fullscreen`/`regular`) |
| `we version` | версия, git-хеш и время сборки |
| `we config ...` | дерево `config.yaml`: `we config <путь>` (чтение), `we config <путь> <значение>` (запись), `we config unset <путь>`, `show\|validate\|reload`; файловые `init/path/migrate/edit/reset`; `--path FILE` адресует другой файл (`.we/config.yaml`); без аргументов на TTY — интерактивное дерево |
| `we redaction ...` | `status\|policy\|reset\|preview` (настройки — листья `redaction.*` в `config.yaml`: `we config redaction.policy`) |
| `we models ...` | мастер на TTY или с `--interactive`; `list/add/edit/remove/provider/model/energy/calibrate`; `--path FILE` адресует другой файл (`.we/models.yaml`) |
| `we keys ...` | `list/reset/--defaults/<action> <keys\|default\|disable>`; на TTY — интерактивный редактор |
| `we mcp ...` | `list/add/edit/remove/enable/disable/expose/probe/call/login/logout`; `--scope project [--project <ws>]` правит проектный `.we/mcp.yaml`, `--path FILE` — явный файл |
| `we permissions ...` | `list/allow/deny/revoke/reset/mode/read-all/all` (проектный `.we/permissions.yaml` — только чтение) |
| `we trust ...` | `status/allow/deny/reset/list` |
| `we auth ...` | `status/set/login/logout/check/print-api-key/print-bearer-token` (секреты скрыты) |
| `we audit ...` | `list/export/path` (локальный журнал аудита) |
| `we diag` | `--output FILE` (диагностический пакет без секретов) |
| `we snapshot ...` | `list/restore <id>` (снимки файлов до изменения) |
| `we session ...` | `list/show/export/import/delete/fork/rename` |
| `we ext ...` | `new/lint/test/pack/install/export/import/list/enable/disable/uninstall/keygen` |
| `we doctor` | диагностика конфигурации, провайдеров, прав и путей |
| `we idx ...` | индекс рабочего пространства: `build/check/stats/search/sym/refs/file/map/docs/export/mcp` (приватная SQLite-база провайдеров вне git, обновление по запросу) |
| `we handbook ...` | встроенный двуязычный справочник: `list`, `<тема>`, `search <запрос>`, `manual/extensions/faq/features/readme/roadmap/man`, `full/all`, `export`, `--lang`, `--format`, `--json` |
| `we init [dir] [--yes] [--claude]` | создать проектные инструкции `AGENTS.md` (и `CLAUDE.md` при `--claude`); явное подтверждение, без перезаписи |
| `we voice ... | we say ...` (плоские команды) | голосовые команды: `we voice`, `voice-stop`, `voice-level`, `voice-lang`, `voice-model`, `voice-settings` — ввод; `say [--lang auto\|ru\|en\|mixed] [--file FILE] [--out FILE] [TEXT...]`, `say-test`, `say-list`, `say-select`, `say-read`, `say-engine`, `say-player`, `say-settings`, `say-stop` — вывод; `transcribe [--lang auto\|ru\|en] [--model base\|small] [--out FILE] FILE` — файловый режим: расшифровка WAV/FLAC в UTF-8 (`/transcribe`); `voice-shortcuts [NAME [KEY]\|reset\|--defaults]` и `voice-shortcuts-wizard` — горячие клавиши `voice`/`say` (единая таблица умолчаний — SPEC-Y §9.1, настройка также правкой `~/.we/ext-config/voice.yaml`); имена совпадают с TUI `/voice-*`, `/say-*` и `/transcribe` |
| `we help [команда]` | полная справка |

### Основные опции

| Опция | Назначение |
|---|---|
| `-h`, `--h` | краткий список опций (flag-стиль) |
| `-help`, `--help`, `help` | полная английская справка: описание, env, флаги, примеры |
| `-v`, `--version`, `-version`, `version` | версия, git-хеш и время сборки |
| `-p`, `--print` | печатный режим одного промпта |
| `--mode text\|json\|rpc` | формат вывода `we run` (JSONL для `json`/`rpc`) |
| `--provider`, `--model` | провайдер и модель (`provider/model[:thinking]`) |
| `-c`, `--continue`, `--session`, `--no-session` | сессии (продолжить/выбрать/не сохранять) |
| `--approve`, `--no-approve` | доверие проектным ресурсам на запуск (разово) |
| `--auto`, `--full-access`, `--yolo` | полный доступ к инструментам (с предупреждением) |
| `--tools`, `--exclude-tools`/`-xt`, `--no-tools`/`-nt` | allowlist/исключения/отключение инструментов |
| `--no-context-files` | не читать `AGENTS.md`/`CLAUDE.md` |
| `--system-prompt`, `--append-system-prompt` | системный промпт (текст/файл) |
| `--list-models [текст]` | список моделей с фильтром и выход |
| `--agent-dir DIR` | глобальный каталог состояния/конфигурации до команды |
| `-C DIR`, `--workdir DIR` | глобальный рабочий каталог команды до команды (`~`/`~/` раскрываются; паритет `/cd`) |
| `--tui-mode fullscreen\|regular` | глобальный режим TUI до команды |
| `--offline` | отключить сетевые операции запуска (как `WE_OFFLINE=1`) |
| `--verbose` | включить подробную диагностику и debug-логи |
| `--log-level debug\|info\|warn\|error` | глобальный уровень логов до команды |
| `--resume ID` | продолжить сессию (TUI или промпт/команда) |
| `--export FILE [out]` | экспорт сессии в HTML/JSONL и выход |
| `--genconf`, `--genconf-yaml`, `--genconf-json`, `--mkconf`, `--updateconf`, `--backup`, `--no-comments`, `--showconf`, `--reset` | генерация/обновление/просмотр/сброс конфигурации |
| `WE_AGENT_DIR` | каталог агента (по умолчанию `~/.we`) |
| `WE_PROVIDER`, `WE_MODEL`, `WE_BASE_URL` | переопределение провайдера/модели/URL |
| `WE_PERMISSION_MODE`, `WE_MAX_TOKENS`, `WE_MAX_STEPS` | режим прав и лимиты запуска |
| `WE_SESSION_DIR`, `WE_LOG_LEVEL` | каталог сессий и уровень логов |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`, `GEMINI_API_KEY` | ключи провайдеров (или `~/.we/auth.yaml`, 0600, или своя `api-key-env`) |

## Приложение B. Формат библиотеки шаблонов redaction

Библиотека шаблонов описывает, что считать чувствительным фрагментом и как
его заменить. Один шаблон задаёт сложное выражение, чувствительную часть
внутри него (одну или несколько), проверки и правило замены. Встроенная
библиотека (`pkg/redact/detect/embedded.yaml`, 56 шаблонов) работает без
настройки; внешние библиотеки подключаются из YAML, JSON или TXT и
сливаются с встроенной по полю `id`.

### B.1. Шаблон (Template)

| Поле | Назначение |
|---|---|
| `id` | Уникальный идентификатор шаблона; внешний шаблон с тем же `id` переопределяет встроенный |
| `kind` | Вид сущности (`INN`, `PASSPORT`, `PATH`, `EMAIL`, ...) |
| `description` | Описание для диагностики |
| `pattern` | RE2-выражение сложного контекста (например, `паспорт ... (серия) ... (номер)`) |
| `capture` | Номер или имя группы, которую нужно заменить; по умолчанию группа `secret`, иначе всё совпадение |
| `captures` | Список групп (номеров/имён) для нескольких чувствительных частей одного выражения |
| `validators` | Именованные проверки значения/контекста (контрольные суммы, формат, отсев ложных срабатываний) |
| `validate-full` | Проверять `validators` на полном совпадении (нужно для выражения с несколькими `capture`) |
| `context` | Декларативные проверки контекста: `window`, `before-any`, `after-any`, `reject-before`, `reject-after` |
| `replace` | Правило замены (`transform.Rule`, см. B.2) |
| `priority` | Приоритет при совпадающих диапазонах (больше — раньше) |
| `disabled` | Отключить шаблон (в том числе встроенный) |
| `dictionary` | Имя словаря для слово-шаблона (когда `pattern` пуст) |
| `ignore-case` | Регистронезависимое совпадение слово-шаблона |
| `words` | Встроенный список слов слово-шаблона (во внешнем шаблоне; во встроенной библиотеке не используется) |

Пример шаблона с чувствительной частью внутри сложного выражения:

```yaml
- id: ru-passport
  kind: PASSPORT
  description: Russian internal passport series and number
  pattern: '(?i)паспорт[^\n]{0,60}?(?P<series>\d{2}\s?\d{2})\D{0,20}?(?P<number>\d{6})(?:[^\d]|$)'
  captures: ["series", "number"]
  validate-full: true
  validators: ["passport_rf"]
  replace:
    kind: chars
    classes:
      "0-9": "0-9"
```

### B.2. Правило замены (transform.Rule)

| Поле | Назначение |
|---|---|
| `kind` | Генератор: `auto`, `chars`, `digits`, `letters`, `path`, `url`, `email`, `domain`, `uuid`, `ip`, `ipv4`, `ipv6`, `mac`, `secret`, `password`, `pem`, `geo`, `address`, `phone`, `person`, `login`, `bik`, `iban`, `account`, `bank`, `inn`, `snils`, `card`, `ogrn`, `ogrnip`, `dictionary`, `keep` |
| `classes` | Таблица «класс источника → класс назначения» (например, `"0-9": "0-9"`, `"A-Z": "A-Z"`, `"А-Я": "А-Я"`); символы вне классов сохраняются |
| `preserve` | Литеральные символы, которые всегда сохраняются |
| `checksum` | Какой контрольный разряд пересчитать: `inn`, `inn10`, `inn12`, `snils`, `luhn`, `iban`, `ogrn`, `ogrnip`, `account` |
| `dictionary` | Имя словаря для правила `dictionary` |
| `bik` | Явный БИК для контрольного ключа счёта (иначе БИК ищется в окружающем тексте) |

Именованные классы символов: `digit`/`digits`, `latin_lower`,
`latin_upper`, `latin`, `cyrillic_lower`, `cyrillic_upper`, `cyrillic`,
`greek_lower`, `greek_upper`, `hex_lower`, `hex_upper`, `alnum`, `alpha`,
`word`; можно задавать диапазоны и литералы (`0-9`, `a-z`, `А-Я`, `0-9A-F`).
Регистр, алфавит и пунктуация сохраняются; цифры заменяются цифрами,
кириллица — кириллицей, латиница — латиницей. Если для значения нет
структурной подстановки, применяется «аналогичная белеберда» того же
скрипта/длины/регистра/пунктуации; placeholder-токен
`__WE_<nonce>_<KIND>_<n>__` — только крайний fallback. Контрольные суммы
(ИНН 10/12, СНИЛС, ОГРН/ОГРНИП, Луна, IBAN, контрольный ключ банковского
счёта по БИК) остаются валидными; БИК-подстановка сохраняет последние три
цифры для парной валидности счёта.

### B.3. Внешние библиотеки YAML/JSON/TXT

Внешняя библиотека задаёт `version`, `name`, `templates`, `dictionaries`
и загружается через `pkg/redact/detect.Load`/`LoadFile`/`Merge`,
`Options.Libraries`/`Options.Library`, `Engine.LoadLibraryFile` или
`Engine.LoadLibrary`; неизвестные поля, дубли `id`, невалидные шаблоны,
правила и превышение лимитов отклоняются (fail-closed), файл читается
только как обычный (без симлинков). YAML поддерживает ограниченное
подмножество: блочные отображения и последовательности, простые и
кавычечные скаляры, комментарии, пустые `[]`/`{}`; якоря, алиасы, теги и
блочные скаляры не поддерживаются.

```yaml
version: 1
name: my-templates
dictionaries:
  names: ["Иван", "Пётр", "Сергей"]
templates:
  - id: my-name
    kind: FIO
    dictionary: names
    replace:
      kind: dictionary
      dictionary: names
  - id: my-number
    kind: CUSTOM
    pattern: 'ID-(\d{6})'
    capture: 1
    replace:
      kind: digits
```

```json
{"version":1,"templates":[{"id":"my-email","kind":"EMAIL","pattern":"[a-z]+@example\\.org","replace":{"kind":"email"}}]}
```

```text
SECRET	my-literal-token
CUSTOM	ID-([0-9]{6})	1	digits
```

TXT-формат: одна строка — один шаблон; поля разделяются табуляцией;
`#` — комментарий; форма 1: `KIND<TAB>литерал` (точное значение с
границами слова); форма 2:
`KIND<TAB>regex<TAB>[capture][<TAB>rule][<TAB>validators]`.

### B.4. Встроенная библиотека, словари, стиль и отключение

- Встроенная библиотека (`embedded.yaml`) покрывает российские документы и
  реквизиты (ИНН, СНИЛС, паспорт РФ, свидетельства о рождении/браке, БИК,
  банковский счёт, КПП, ОГРН/ОГРНИП, IBAN, почтовый индекс), международные
  идентификаторы и контакты (карты, email, URL и пароли в URL, телефоны,
  адреса, почтовые индексы, GPS, UUID, IP, MAC), пути Linux/macOS/Windows/UNC,
  секреты/токены/JWT/Bearer/Basic, пароли и PEM-ключи.
- Встроенных словарей имён, фамилий, городов, языков и марок нет; словари
  подключаются внешней библиотекой (`dictionaries`) или конфигурацией
  (`Options.Dictionaries`) и используются правилом `dictionary`; подмена
  выбирает другое слово словаря и сохраняет регистр.
- Стиль по умолчанию — `surrogate` (формат-сохраняющая обратимая подмена);
  `placeholder` — аварийный fallback и совместимость старых сессий;
  сессии, сохранённые до смены стиля по умолчанию, содержат старые
  placeholder-токены: при возобновлении они остаются в истории, а
  неизвестные (vault в памяти не переживает перезапуск) дают явную
  ошибку инструмента (`unresolved redaction placeholder`) с просьбой
  повторить значение; угадывания нет;
  аварийное отключение/откат — `redaction.style: placeholder`,
  `redaction.policy: send`, `Enabled: false`.
- Vault (`значение ↔ подстановка`) хранится только в памяти процесса;
  `Unmask`, `StreamDecoder` и `Unresolved` поддерживают оба стиля;
  подстановка детерминирована в пределах движка, уникальна, не совпадает с
  исходным значением, повторное маскирование идемпотентно.
- Произвольные фрагменты пользователя маскируются inline-маркером
  (`prefix`/`close`/`escape`), тегами `redaction.tags`, а в API —
  `MaskValue`/`MaskFragments`; `UnmaskValue` восстанавливает подстановку.

### B.5. Получение и правка библиотеки шаблонов

Встроенная библиотека (`pkg/redact/detect/embedded.yaml`, 56 шаблонов с
комментариями) встроена в исполняемый файл (`go:embed`) и используется, если в
каталоге настроек нет файла `redaction-templates.yaml` (каталог: `WE_AGENT_DIR`,
`paths.agent-dir` или `~/.we`). Файл в каталоге настроек — основной способ
настройки: при его наличии он заменяет встроенную библиотеку как базовую
(поэтому удаление шаблона из файла действительно удаляет правило), а
`redaction.libraries` по-прежнему подключает дополнительные библиотеки поверх.

Создать файл с умолчаниями (копию embedded) и затем править его в обычном
редакторе:

```bash
we redaction templates --write            # создать ~/.we/redaction-templates.yaml
we redaction templates --write --force    # перезаписать существующий файл умолчаниями
/redaction templates write                # то же в TUI
we redaction templates                   # напечатать встроенный YAML в stdout
we redaction preview "mail alice@example.com"  # проверить результат без отправки
```

- Редактирование — только обычным редактором (`$EDITOR`, `vim`, ...):
  требования полной доступности настроек из TUI/CLI (`INV-CFG-002`) на этот
  файл не распространяются; CLI/TUI только создают копию embedded и печатают её.
- Удалить правило — удалить элемент `- id: ...` из `templates`; отключить без
  удаления — добавить `disabled: true`; добавить правило — добавить элемент
  `- id: ...` с `pattern`, `capture`, `validators`/`context` и `replace`.
- После правки проверьте файл через `we redaction preview`; ошибка в файле
  (невалидный regex, неизвестное поле, превышение лимитов) — явная ошибка,
  а не тихое игнорирование.
- Чтобы вернуться к встроенной библиотеке, удалите файл
  `redaction-templates.yaml` (или пересоздайте его через `--force`).

Снижение рисков: начните с `we redaction templates --write`, удалите или
отключите шаблоны, дающие ложные срабатывания в вашем контексте, добавьте
свои правила; для чувствительных данных используйте `redaction.allowlist`,
при необходимости `redaction.surrogate-guard: reject` (запрещать все
неразрешённые surrogate-формы; `warn`/`off` ослабляют guard) и
`we redaction preview` перед реальными задачами. JSON/TXT остаются
резервными форматами внешних библиотек.
