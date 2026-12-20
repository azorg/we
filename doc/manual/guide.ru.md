# Руководство по эксплуатации We Extend (`we`) 0.0.1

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
| Модель и мастер | `/model`, `/wizard` | `we models`, `we config model default <ref>`, `we config wizard` |
| Тарифы и энергия | `/energy` | `we models energy`, `we models calibrate` |
| Постановка задачи | ввод в редакторе TUI | `we run "<промпт>"`, `we -p "<промпт>"` |
| Права и режим | `/perm`, `/mode`, `/full-access` | `we perm ...`, `we run --permission-mode ...`, `--full-access`/`--auto`/`--yolo` |
| Доверие проекту | `/trust` | `we trust ...`, `--approve`/`--no-approve` |
| Маскирование | `/redaction`, `/preview-request` | `we redaction ...`, `we run --preview-request` |
| MCP | `/mcp` | `we mcp ...` |
| Сессии | `/session`, `/resume`, `/export`, `/import` | `we --resume`, `we session ...` |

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

## Быстрый старт

Кратчайший путь от установленного `we` до первой задачи в TUI:

1. Соберите и установите исполняемый файл (см. «Установка»).
2. Запустите `we` в каталоге проекта:

   ```bash
   cd /path/to/project
   we
   ```

   На TTY без аргументов `we` открывает TUI. При пустой конфигурации TUI
   показывает предупреждение и подсказки; выполните `/wizard` (или
   `we config wizard ...`), чтобы настроить провайдера и модель. Мастер не
   запускается автоматически; `/help` доступен сразу.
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
5. Основные команды TUI: `/help` (справка), `/model` (выбор модели),
   `/mode` (режим прав), `/perm` (правила), `/trust` (доверие),
   `/settings` (настройки).
6. Для сценария или пакетной работы используйте CLI, например:

   ```bash
   we run --mode json "проверь тесты и верни JSONL-события"
   ```

## Первый запуск и конфигурация

Без конфигурации используются безопасные умолчания: режим прав `chat`,
маскирование чувствительных данных включено, а провайдер и модель не
заданы (конфигурация пустая). Выполните `we config wizard` или `/wizard` в
TUI, чтобы добавить провайдера и модель.

Создать конфигурацию:

```bash
we config init                    # ~/.we/config.yaml (YAML по умолчанию)
we config init --format json      # JSON — второй вариант
we --genconf                      # шаблон YAML в stdout
we config validate
we config edit                  # открыть $VISUAL/$EDITOR (по умолчанию vi) и проверить
```

Все конфигурационные файлы `we` по умолчанию YAML; JSON поддерживается как
второй вариант (`config.json`, `auth.json`, `permissions.json`). Существующий
JSON читается и сохраняет формат при обновлении. Неизвестные ключи
конфигурации дают предупреждение (показывается `we config validate/show`) и
сохраняются при записи; `strict-config: true` или
`WE_STRICT_CONFIG=true` включает fail-closed ошибку вместо предупреждения.

### Провайдеры и модели

```bash
we config provider add local --api ollama --base-url http://localhost:11434
we config model add local llama3.1 --name "Llama 3.1" --tools
we config model default local/llama3.1
we config model default last       # последняя выбранная модель (хранится как last-model)
we config model default default    # явная ссылка по умолчанию (без встроенной модели)
we config model default auto       # первая настроенная модель в детерминированном порядке
we models
we models --json
we --list-models local   # быстрый поиск модели (как we models)

# Мастер (credential читается из stdin, без эха и без записи в файл конфигурации)
we auth check --json        # проверить наличие ключей провайдеров
- В 0.0.1 `we auth` управляет API-ключами в `auth.yaml` (0600); `we auth login` сохраняет API-ключ, `print-bearer-token` печатает эффективный ключ. На TTY `we auth set/login` запрашивает ключ скрыто (без эха, `internal/cliui.ReadSecret`); для пайпа используйте `--api-key-stdin`. OAuth-потоки LLM-провайдеров и refresh отложены после 0.0.1 (`D-51`); MCP OAuth остаётся по `D-35`.
we auth print-api-key --provider anthropic   # явный вывод, без логов
echo "$OPENAI_API_KEY" | we config wizard \
  --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin
we config wizard ... --probe   # опциональная проверка доступности после сохранения (TUI-мастер тоже проверяет)
```

Ссылка на модель: `provider/model[:thinking]`. Секреты хранятся в
`~/.we/auth.yaml` (0600) или переменных окружения провайдеров
(`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`
или собственной `api-key-env`).

### Тарифы и энергия моделей

Цены облачных моделей и параметры энергии локальных моделей задаются в
`models.yaml` (и дублируются в `we models --json`): `input-cost`,
`output-cost`, `cache-read-cost`, `cache-write-cost` — цена за 1M токенов;
`currency` — код валюты (по умолчанию USD); `power-watts` — мощность
GPU/CPU или измеренная мощность; `energy-price-kwh` — цена электроэнергии
за кВт·ч; `energy-j-per-token` — калиброванное потребление в Дж/токен.
Поля можно задать флагами `we config model add|edit` или опциональным
шагом мастера `/wizard`, а также командами `we models energy` и `/energy`.
Мастер `/wizard` также спрашивает необязательные `context-window`
(токены контекста) и `max-tokens` (максимум выхода); пустой ввод оставляет
поле незаданным, а подсказки цен явно означают цену за 1M токенов (не
окно контекста).
Калибровка `we models calibrate` выполняет детерминированный
needle-benchmark, проверяет ответ, считает медиану
`power-watts × duration / total_tokens` и сохраняет её в `models.yaml`.
Если задан `energy-j-per-token`, энергия считается по токенам и имеет
приоритет над `power-watts`; при наличии `energy-price-kwh` энергия
переводится в валюту. Для облачных моделей длительность калибровки
включает сеть, поэтому она предназначена для локальных моделей.

```bash
we config model add cloud m1 --input-cost 0.30 --output-cost 1.20 --currency USD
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
через `we config get/set/unset limits.<ключ>`:

```yaml
limits:
  bash-timeout-ms: 30000          # таймаут shell по умолчанию (timeout_ms может изменить до 10m)
  bash-max-output-bytes: 65536    # лимит вывода shell (буферизация с ограничением)
  read-max-bytes: 262144          # лимит инструмента read
  search-max-lines: 200           # лимит совпадений grep
  llm-timeout-seconds: 90         # HTTP-таймаут провайдера
  extension-timeout-seconds: 5    # таймаут start/register/invoke расширений
  session-max-tokens: 0           # 0 = без лимита; остановка с явной ошибкой
  session-max-cost: 0             # 0 = без лимита (в настроенной валюте)
  session-max-duration-seconds: 0 # 0 = без лимита wall-clock
  parallel-subagents: 4           # параллельные вызовы agent (1 = последовательно)
  bash-memory-mb: 0               # 0 = без лимита; ulimit -v для shell-команд
  bash-process-max: 0             # 0 = без лимита; ulimit -u для shell-команд
  bash-file-size-mb: 0            # 0 = без лимита; ulimit -f для записи shell
```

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
# В TUI ответы Anthropic/OpenAI приходят потоково (thinking/text видны по мере поступления; /mode json — message_update)
```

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
| `ask` | чтение в workspace (`read`, `grep`, `find`, `ls`) | исследование и чтение кода |
| `accept-edits` | чтение и правка файлов (`write`, `edit`) в workspace | активная работа с кодом, команды под подтверждением |
| `full-access` | все инструменты, подтверждения и guardrails обходятся (кроме managed policy) | только осознанно, в изолированном окружении |
| `all` | то же, что `full-access` | краткая директива-алиас `full-access` |
| `read-all` | то же, что `ask`: все операции чтения (`read`, `grep`, `find`, `ls`) без подтверждения, запись/команды требуют подтверждения | краткая директива-алиас `ask` |

Режим задается так:

- в TUI: `/mode <режим>` меняет режим текущей сессии, `/perm mode
  <режим>` сохраняет его в файл конфигурации, `/full-access` включает
  `full-access` на сессию; пункт 1 `/settings` также меняет режим;
- в CLI: `we perm mode <режим>` сохраняет `permission-mode`,
  `we run --permission-mode <режим>` и `we tui --permission-mode <режим>`
  задают режим запуска; `--full-access`, `--yolo` и `--auto` равны
  `full-access` для запуска (с предупреждением);
- алиасы-директивы: `read-all` равен `ask`, `all` равен `full-access`;
  они принимаются в `/mode`, `we perm mode`, `--permission-mode`,
  `WE_PERMISSION_MODE` и `permission-mode` файла конфигурации (в
  конфигурации нормализуются к `ask`/`full-access`);
- переменная `WE_PERMISSION_MODE` переопределяет режим для запуска;
- `we config get/set/unset permission-mode` работает с теми же
  значениями и алиасами.

### Подтверждения действий в TUI

Когда выбранный режим или правило требует подтверждения, TUI открывает
общее меню доверия с `[approval] allow <инструмент> "<ресурс>"?`:

- доступ: для `read/grep/find/ls` выберите `r` только чтение или `w`
  чтение+запись; для `write/edit` чтение+запись выбирается автоматически;
  для `bash` shell выбирается автоматически (шага файлов нет);
- область: `1` разово (только текущий вызов), `2` сессия,
  `3` проект (`~/.we/permissions.yaml`), `4` глобально (все проекты);
- файлы (только read/write, кроме `1`): `c` только этот ресурс (точный
  ресурс из текущего запроса), `a` все файлы и подкаталоги (`**`);
- `d` запрещает, `Esc` возвращает назад, `?` показывает полную справку.

Область и покрытие меню доверия:

- `1` разово — только текущий вызов, в файл не сохраняется.
- `2` сессия — правило в памяти до конца сессии.
- `3` проект — правило для текущего workspace в `~/.we/permissions.yaml`.
- `4` глобально — правило для всех проектов пользователя.
- `r` только чтение — `read/grep/find/ls`; `w` чтение+запись — они же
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

`/perm` без аргументов открывает то же меню для управления правилами
(`l`=список, `x`=отзыв, `0`=сброс, `m`=режим); ответ Approval показывает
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
`we perm read-all` и `we perm all` (те же имена работают
как аргумент `allow`/`deny`/`revoke` и в TUI `/perm read-all`/`all`).
`read-all` раскрывается в `allow`-правила для `read`, `grep`, `find`, `ls`
с ресурсом `**` (все файлы и подкаталоги workspace); `all` — для всех
встроенных инструментов (`read`, `write`, `edit`, `bash`, `grep`, `find`,
`ls`) с `**`. Область задаётся `--scope session|project|user` (по
умолчанию `project`); `revoke read-all`/`all` удаляет такие правила,
`deny` создаёт запреты. Guard hard-deny (секреты, защищённые пути,
повышение привилегий) и managed policy продолжают действовать; для
полного обхода используйте режим `all`/`full-access` с предупреждением.

Проектный `.we/permissions.yaml` (после доверия проекту) может только
сужать права: допустимы `deny`/`ask`, правила `allow` игнорируются.
Managed policy имеет высший приоритет и перекрывает пользовательские и
проектные правила и `full-access`; проектные `permission-mode` и
`redaction` могут только ужесточать пользовательские настройки.

В TUI:

- `/perm` или `/perm list` — показать workspace, режим и
  правила с источником;
- `/perm allow read README.md` и `/perm deny bash "rm -rf *"`
  — добавить правило (по умолчанию область `project`);
- `/perm read-all` и `/perm all` — выдать директиву (все
  чтения или все встроенные инструменты на файлы и подкаталоги `**`);
- `/perm revoke <id|tool> [resource]` и `/perm reset [scope]`
  — отозвать или сбросить (область `--scope session|project|user`);
- `/perm mode <режим>` — сохранить режим; `/mode` меняет режим
  текущей сессии; `/full-access` — полный доступ на сессию.

В CLI те же операции выполняет `we perm`:

```bash
we perm list                 # активные правила и источник
we perm allow read README.md
we perm allow bash "git status *" --scope project
we perm deny bash "rm -rf *"
we perm revoke bash "git status *"
we perm reset --scope project
we perm mode full-access     # или chat|ask|read-all|accept-edits|full-access|all
we perm read-all             # read/grep/find/ls на все файлы и подкаталоги
we perm all --scope session  # все встроенные инструменты на файлы и подкаталоги
we perm revoke read-all
```

### Границы workspace и защитные механизмы

Рабочий каталог — корень workspace; файловые инструменты ограничены им,
выход за его пределы через symlink блокируется. Даже при подтверждении
(кроме явного `full-access`) запрещены:

- повышение привилегий (`su`, `sudo`, `doas`, `pkexec`, setuid и т.п.);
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
  `/trust [status|allow|deny|reset]`.
- В CLI: `we trust status|allow|deny|reset|list` (решение хранится в
  `~/.we/trust.yaml`/`trust.json`); разовые флаги запуска — `--approve`
  (`-a`) доверять и `--no-approve` (`-na`) не доверять без записи в
  хранилище.
- Настройка `default-project-trust: ask|trusted|denied` (по умолчанию
  `ask`) задает поведение при отсутствии сохраненного решения; пункт 31
  `/settings` или `we config set default-project-trust <значение>`.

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

`we perm list` и `/perm` показывают правила `managed`;
попытка поднять режим выше cap отклоняется в CLI и TUI. Ошибка чтения
или неверный файл политики — fail-closed.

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
- Структурированные логи идут через `xlog` только в stderr (stdout в
  JSON/RPC и TUI не загрязняется): `--verbose` включает debug-диагностику,
  `--log-level debug|info|warn|error` (глобально или у `run`/`tui`),
  `WE_LOG_LEVEL` и `config.yaml: log-level` задают уровень; `WE_LOG_FILE`
  включает ротируемые 0600 logfmt-логи в файл вместо stderr; промпты,
  секреты и аргументы инструментов не логируются.

## Маскирование чувствительных данных

По умолчанию включено (`redaction.disable: false`): перед отправкой в LLM
маскируются секреты/токены/пароли/ключи, логины/username, email, URL и
доменные имена, телефоны, ФИО, адреса, GPS-координаты, паспорт, СНИЛС
(контрольное число), ИНН (checksum), банковские реквизиты (IBAN/БИК/счёт),
банковские карты (Luhn), абсолютные пути и значения, помеченные тегом;
при получении ответа и перед исполнением инструментов значения
восстанавливаются. Vault хранится только локально в памяти;
сессии/логи/аудит — маскированы.

Явный inline-маркер `#hide[...]` принудительно скрывает значение
(например, логин/пароль, токен, JWT, телефон): в LLM уходит обратимая
подмена, в ответе восстанавливается исходное. Экранирование
`\#hide[...]` передаёт маркер буквально без разбора (авто-детекторы
продолжают работать); `\\` — литеральный `\`, `\]` — литеральная `]`.
`prefix` (`#hide[` включая открывающую скобку), `close` (`]`) и `escape`
(`\`) настраиваются в файле конфигурации, CLI и TUI; `#[...]` доступно через
`prefix: "#["` с предупреждением о Rust-атрибутах. Стиль подстановки —
`placeholder` (по умолчанию, opaque-токены) или `surrogate`
(формат-сохраняющая подмена).

```bash
we redaction status
we redaction preview "mail alice@example.com path /home/alice/project"
we redaction preview "use #hide[my-login] and \#hide[literal]"
we redaction markers prefix "#["   # с предупреждением о Rust
we redaction markers close "]"
we redaction markers escape "\"
we redaction style surrogate
we redaction off    # если мешает (с предупреждением)
we redaction on
we run --preview-request "проверь @README.md"   # маскированный запрос без отправки
```

Настройки в файле конфигурации:

```yaml
redaction:
  disable: false
  style: placeholder   # или surrogate
  entities: []         # пусто = все типы по умолчанию
  allowlist: []        # значения, которые не маскировать
  tags:                # произвольные значения -> тег
    "кодовое-имя": CUSTOM
  markers:
    enabled: true
    prefix: "#hide["   # включает открывающую скобку
    close: "]"
    escape: "\\"
```

В TUI: `/redaction [status|preview TEXT|on|off|markers ...|style ...]`,
`/preview-request`. Те же ключи доступны через
`we config get/set/unset redaction.markers.*` и `redaction.style`;
проектные настройки redaction только сужают пользовательские.

`we "<промпт>"` — сокращение для `we run "<промпт>"`: если первый аргумент
не является зарегистрированной командой, он считается промптом (для
промпта, начинающегося с дефиса, используйте `--`). Сессии: `we ls`
(список сохранённых сессий, `--json`), `we --resume <id> "<промпт>"` или
`we --resume <id> run ...` (продолжить сохранённую сессию), `we session ...`.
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

## TUI

TUI — основной пользовательский интерфейс; паритет его команд с CLI
описан во «Введении». `we tui` (или `we` на TTY) открывает интерактивный экран
(заголовок/транскрипт/редактор/футер). Slash-команды: `/help`, `/quit`,
`/mode`, `/full-access`, `/model`, `/perm`, `/redaction` и др.
Полный список команд — `/help` (группы Models/settings, Permissions,
Privacy, Sessions, Context, General, Custom); `/help <команда>` и
`/<команда> -h|--help` показывают usage/описание/аргументы/примеры без
выполнения. Аргументы и подкоманды (`/model`, `/thinking`, `/perm`,
`/redaction`, `/theme`, `/mode`, `/trust`, `/mcp`, `/resume`, `/export`,
`/import`, `/login`, `/logout`, `/energy` и др.) поддерживают живое автодополнение;
неизвестная команда предлагает ближайшие; динамические `/skill:<name>` и
шаблоны входят в тот же реестр. Скилы `SKILL.md` валидируются
(`we ext lint <путь>`: frontmatter `name`/`description`, непустое тело);
невалидные скилы пропускаются с предупреждением; `enable-skill-commands:
false` (`WE_ENABLE_SKILL_COMMANDS=false` или `we config set
enable-skill-commands false`) отключает регистрацию/исполнение
`/skill:<name>`, оставляя скилы загруженными как ресурс. Полный перечень
TUI-команд (`/help`, `SPEC-V-tui-commands.md`): Models/settings —
`/model`, `/thinking`, `/scoped-models`, `/settings`, `/lang`, `/wizard`, `/energy`, `/theme`,
`/hotkeys`; Permissions — `/perm`, `/mode`, `/full-access`; Privacy —
`/redaction`, `/preview-request`; Sessions — `/new`, `/session`, `/name`, `/resume`, `/fork`,
`/clone`, `/export`, `/import`; Context — `/compact`, `/tree`, `/reload`,
`/trust`, `/mcp`, `/login`, `/logout`, `/copy`, `/changelog`; General —
`/help`, `/search`, `/debug`, `/quit`, `/exit`; Custom — `/skill:<name>`,
`/<prompt-template>`. Без TTY используется построчный режим; при TTY на
stdin построчный/regular-редактор поддерживает правку курсором, историю
(Up/Down), TAB-дополнение команд/аргументов/`@`-путей и отмену по Ctrl+C.
`/lang [auto|ru|en]` переключает язык TUI (`ui.lang`, по умолчанию `en`; `auto` определяет по `WE_LANG`/`LC_ALL`/`LC_MESSAGES`/`LANG`), пункт 27 `/settings` редактирует его; `/tree [фильтр]` открывает интерактивный выбор сообщения истории
(`default|all|user|assistant|noTools|tools`); выбор сообщения форкает
сессию от этого префикса, `/fork <index>` форкает явно.

В raw-режиме во время запроса к LLM строка статуса показывает спиннер и
`Working` (как в pi) со счётчиками текущей итерации `RX tokens`, `TX tokens`,
`RX bytes`, `TX bytes` (сбрасываются на каждый запрос/итерацию; накопленные
итоги сессии — в футере); ввод можно продолжать (Enter ставит сообщение в
очередь), Esc прерывает.
`--tui-mode regular` запускает TUI без alternate screen (нативный scrollback,
построчный ввод/prompt); Ctrl+Z отменяет правку редактора, Ctrl+Shift+Z
повторяет; Ctrl+Home/End — в начало/конец транскрипта; при прокрутке внизу
виден индикатор `↓ Jump to latest message · Ctrl+End`; клик мыши по нему
(или Ctrl+End) возвращает к последнему сообщению.
`--thinking high` (или суффикс модели `provider/model:high`) включает
reasoning/thinking payload провайдера; уровни `off|minimal|low|medium|high|xhigh|max`.
`/model` открывает интерактивный выбор модели (стрелки/vim j/k, Enter, Esc).

Выделение истории (`REQ-TUI-023`, `D-66`) различает запросы пользователя
(`> `), сворачиваемые thinking-блоки, markdown ассистента, tool-компоненты
(`[tool]` accent/error) и очереди (`Steering:`/`Follow-up:`) маркерами и
цветами темы; plain/`NO_COLOR` читаем. Лейаут соответствует pi: транскрипт с отступом и переносом по словам,
редактор обрамлён двумя линейками `─` без префикса `> `, длинные строки
редактора переносятся вместе с курсором, а под редактором показывается
живое автодополнение `/` (команды) и `@` (файлы/каталоги): `Tab` принимает,
`Up/Down`/`PageUp/PageDown` выбирают, `Esc` закрывает меню, `Enter`
принимает и отправляет. Вставка нормализуется (CRLF/tab/control-символы),
большие вставки (>10 строк или >1000 символов) вставляются атомарным
маркером `[paste #N <N> lines]` и раскрываются при отправке; `Ctrl+Y`/`Alt+Y`
листают kill-ring, `Ctrl+G` открывает буфер во внешнем редакторе
(`$VISUAL`/`$EDITOR`, иначе `vi`). `@` срабатывает на границе токена (начало/пробел/
`([{<``), поддерживает fuzzy-поиск, `~/`, кавычки `@"путь с пробелами"` и
несколько упоминаний; при отправке содержимое существующего текстового
файла или изображение (image content block, до 5 MiB, если модель
поддерживает `image` в `input`) прикрепляется к сообщению/контексту
модели (отсутствующий путь — ошибка).
При переполнении транскрипта справа появляется полоса прокрутки (`│`/`┃`),
бегунок двигается PageUp/PageDown/колесом, а Ctrl+Up/Down — плавно на шаг
`scroll-lines` (1..3, по умолчанию 3; `we config set scroll-lines 2`);
когда всё помещается, полоса скрыта. Режим полосы задаётся `fullscreen-scrollbar: auto|always|hidden`
(по умолчанию `always`; `auto` показывает её кратковременно при прокрутке)
в файле конфигурации или `we config set fullscreen-scrollbar <mode>` / `/settings`. `double-escape-action: tree|fork|none` (по умолчанию `tree`) задаёт действие двойного Esc на пустом редакторе; Ctrl+C завершает только при двух нажатиях в пределах 500 мс. В `/settings` также переключаются `skill commands` (`enable-skill-commands`) и шаг колеса `scroll-lines` (1..3). Пункт 2 редактирует `default-model` и принимает `provider/model[:thinking]`, `last`, `default` или `auto`; мастер в ответе о сохранении также принимает `last`/`default`/`auto`, а выбор модели в CLI/TUI обновляет `last-model`. Пункты 14–22 задают `quiet-startup`, `tui-mode`, `log-level`, `max-tokens`, `max-steps`, `session-dir` и redaction entities/allowlist/tags; пункты 23–26 — compaction (`compaction.enabled`, `reserve-tokens`, `keep-recent-tokens`, `branch-summary`); пункт 27 — `ui.lang`, пункт 28 — `subagent-max-depth`, пункт 29 открывает подменю лимитов ресурсов (`limits.*`), пункт 30 переключает `strict-config`, пункт 31 задаёт `default-project-trust` (`ask|trusted|denied`, по умолчанию `ask`), пункт 32 переключает `hide-thinking-block`, а `search <text>` фильтрует меню настроек по ключевому слову. Вызовы/результаты инструментов показываются сворачиваемыми компонентами (`Ctrl+O` разворачивает вывод инструмента), thinking-блоки сворачиваются/разворачиваются `Ctrl+T` (или скрываются `hide-thinking-block: true`), `Ctrl+S` сохраняет текущую модель/thinking как `default-model`, а `!команда`/`!!команда` выполняют ограниченный пользовательский shell-компонент (`!!` также отправляет вывод модели). `we config get/set/unset` поддерживает те же ключи и применяет redaction на лету; авто-компакция срабатывает перед запросом при превышении `context-window − reserve-tokens`, а `/compact` использует LLM-суммаризацию (с архивом и откатом при ошибке).
Цены моделей можно задать в `models.yaml` (`input-cost`, `output-cost`,
`cache-read-cost`, `cache-write-cost`, `currency`, за 1M токенов); для
локальных моделей — `power-watts`, `energy-price-kwh` и
`energy-j-per-token` (команды `we models energy`, `we models calibrate`,
TUI `/energy`; приоритет Дж/токен над мощностью × время). Поле `cost:` в
футере выводится **только если тариф указан в настройках модели**
(`cost:$...`); без тарифа оно отсутствует.
В JSON/RPC `usage` есть `cost`, `cost_known`, `currency`, `energy_kwh`,
`duration_ms`. Контекст в футере показывается как
`ctx:<использовано>%/<всего>` с множителями `K`/`M` (например,
`12.5%/128K`); `всего` — `context-window` модели, а при его отсутствии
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
нижних строках футера: каталог/git/модель и
сессия/контекст/токены/стоимость/режим/thinking/правила (режим и тема —
в `/settings` и `/hotkeys`); значения футера раскрашены семантическими
цветами активной темы, а линейки редактора — контрастным цветом `rule`.

В футере путь внутри `$HOME` показывается как `~`/`~/...`, вне дома —
полный путь. Встроенная тема `pi` — pi-вдохновлённая палитра с цветовыми
и фоновыми акцентами (цвета задаются темой; доступны темы `dark`…`pi`).

История — структурированный диалог человек↔LLM (`REQ-TUI-023`, `D-66`):
три группы, разделённые пустыми строками, — ваш вопрос (`You:` + `> `),
промежуточный вывод между вопросом и ответом (thinking, инструменты,
approval, статусы, ошибки, очереди) и итоговый ответ ассистента
(`Assistant:` + markdown). Тема задаёт тон и фон вопроса и ответа
(`userMessageText`/`userMessageBg`, `assistantMessageText`/`assistantMessageBg`);
промежуточный вывод приглушается менее контрастным цветом темы
(`intermediateText`/`intermediateBg`, fallback `muted`). Маркеры читаемы
без цвета; plain/`NO_COLOR` остаётся читаемым. Раскладка адаптируется к размеру терминала (`REQ-TUI-020`): 80x24 и
больше сохраняют полный двухстрочный футер; малые терминалы вплоть до
40x10 используют компактный однострочный футер с сокращённым каталогом и
именем модели (дополнительные поля убираются по мере сужения), сохраняя
редактор, курсор, транскрипт и ввод. Автопроверки TUI: `make tui-tmux-check` (tmux 80x24, сравнение с pi при
наличии) и `make tui-pty-check`; методика — SKILL
`.agents/skills/we-tui-testing/SKILL.md`, реестр `doc/ai/qa/TUI-CHECKS.tsv`,
протокол `doc/ai/qa/tui-pi-parity.md`.

## Расширения

`we ext new|lint|test|pack|install|export|import|list|enable|disable|uninstall`.
Lua-расширения исполняются встроенным pure-Go `gopher-lua` в песочнице
(без `os/io/require`), с `json.encode/decode`, `we.log`, `we.permission`
и таймаутом; `we ext test` выполняет lint и runtime smoke: Lua init/register, Go/Python initialize/register внутри sandbox (исходный код Go нужно собрать, например `go build -o main main.go`); `we ext invoke <path> <tool> [json]` напрямую вызывает зарегистрированный Lua/Go/Python инструмент для диагностики; шаблоны `we ext new` — рабочие минимальные примеры для всех рантаймов.
Флаг включения хранится в `~/.we/extensions.yaml` (JSON `extensions.json` —
второй формат; 0600, по умолчанию enabled). `we ext uninstall <name> --yes
[--dir]` удаляет только каталог установленного расширения после проверки
манифеста (симлинки/чужое имя отклоняются).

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
Проектный `.we/mcp.yaml` загружается только после `we trust allow`.
`we mcp probe <имя>` выполняет initialize/tools/list, а `we mcp call <имя> <tool> [json]` вызывает инструмент; `we run` и TUI
регистрируют прямые инструменты `mcp__<server>__<tool>`; серверы с `exposure: deferred`/`codemode` доступны через мета-инструмент `tool_search`, который включает найденные инструменты для следующего шага модели. OAuth login/logout (`D-35`): `we mcp login <имя>` запускает authorization-code + PKCE flow с локальным callback, при отсутствии client-id автоматически регистрирует клиента и сохраняет access-token в `auth.yaml` (0600, не печатается); `we mcp logout <имя>` удаляет его. Если сервер использует явные заголовки — применяйте `--header`.

## Справка и man

```bash
we -h            # краткий список опций (flag-стиль)
we --help        # полная английская справка (описание/env/флаги/примеры)
we help run
we help config provider
man we           # doc/man/we.1 (EN), doc/man/we.ru.1 (RU)
```

## Файлы

Каталог агента по умолчанию — `~/.we/` (переопределяется `WE_AGENT_DIR`
или глобальным `--agent-dir`). Все файлы конфигурации — YAML по
умолчанию; JSON — второй вариант (файл `*.json`). Точные списки ключей —
`we --genconf` / `SPEC-B` §2.

- `~/.we/config.yaml` (`config.json`) — настройки: тема, права,
  маскирование, лимиты, TUI/мышь, `session-dir`;
- `~/.we/models.yaml` (`models.json`) — провайдеры и модели
  (`default-model`, `last-model`, `providers`, цены/энергия); `default-model`
  принимает `provider/model[:thinking]`, `last`, `default` или `auto`;
- `~/.we/auth.yaml` (`auth.json`, 0600) — ключи/токены провайдеров и MCP;
- `~/.we/permissions.yaml` (`permissions.json`, 0600) — правила и гранты
  прав (ключ — канонический путь workspace);
- `~/.we/mcp.yaml` (`mcp.json`) — MCP-серверы (stdio/HTTP/OAuth);
- `~/.we/mcp-hashes.yaml` — хэши определений инструментов MCP для
  rug-pull проверки (удалите запись сервера для повторного одобрения);
- `~/.we/snapshots/<id>/` — снимки файлов до изменения (0600) для
  операций write/edit; просмотр/откат — `we snapshot list|restore`;
- `~/.we/audit/audit.jsonl` (0600) — append-only журнал аудита
  нормализованных решений инструментов (digest аргументов/ресурса, режим,
  правило, подтвердивший, результат), запусков субагентов и изменений
  безопасности (configuration/redaction/trust/permissions); сырые аргументы и
  секреты не хранятся; просмотр/экспорт — `we audit list|export`
  (`WE_AUDIT_DIR` переопределяет каталог);
- `~/.we/trust.yaml` (`trust.json`) — решения доверия проектам;
- `~/.we/keybindings.yaml` (`keybindings.json`) — горячие клавиши TUI;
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
  пользовательские настройки.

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
| `we models [--json]` | список/поиск настроенных моделей; `energy <ref>` и `calibrate <ref>` — энергопараметры и калибровка |
| `we config ...` | `init/show/validate/migrate/path/reset/edit/get/set/unset/theme/provider/model/wizard` |
| `we auth ...` | `status/set/login/logout/check/print-api-key/print-bearer-token` |
| `we perm ...` | `list/allow/deny/revoke/reset/mode/read-all/all` |
| `we audit ...` | `list/export/path` (локальный журнал аудита) |
| `we diag` | `--output FILE` (диагностический пакет без секретов) |
| `we snapshot ...` | `list/restore <id>` (снимки файлов до изменения) |
| `we redaction ...` | `status/preview TEXT/on/off/markers/style` |
| `we trust ...` | `status/allow/deny/reset/list` |
| `we session ...` | `list/show/export/import/delete/fork/rename` |
| `we mcp ...` | `list/add/remove/enable/disable/expose/probe/login/logout` |
| `we ext ...` | `new/lint/test/pack/install/export/import/list/enable/disable/uninstall/keygen` |
| `we doctor` | диагностика конфигурации, провайдеров, прав и путей |
| `we help [команда]` | полная справка |

### Основные опции

| Опция | Назначение |
|---|---|
| `-h`, `--h` | краткий список опций (flag-стиль) |
| `-help`, `--help`, `help` | полная английская справка: описание, env, флаги, примеры |
| `-v`, `--version`, `-version`, `version` | версия, git-хеш и время сборки |
| `-p`, `--print` | печатный режим одного промпта |
| `--mode text|json|rpc` | формат вывода `we run` (JSONL для `json`/`rpc`) |
| `--provider`, `--model` | провайдер и модель (`provider/model[:thinking]`) |
| `-c`, `--continue`, `--session`, `--no-session` | сессии (продолжить/выбрать/не сохранять) |
| `--approve`, `--no-approve` | доверие проектным ресурсам на запуск (разово) |
| `--auto`, `--full-access`, `--yolo` | полный доступ к инструментам (с предупреждением) |
| `--tools`, `--exclude-tools`/`-xt`, `--no-tools`/`-nt` | allowlist/исключения/отключение инструментов |
| `--no-context-files` | не читать `AGENTS.md`/`CLAUDE.md` |
| `--system-prompt`, `--append-system-prompt` | системный промпт (текст/файл) |
| `--list-models [текст]` | список моделей с фильтром и выход |
| `--agent-dir DIR` | каталог состояния/конфигурации до команды |
| `-genconf`, `-genconf-yaml`, `-genconf-json`, `-mkconf`, `-updateconf`, `-backup`, `-no-comments`, `-showconf`, `-reset` | генерация/обновление/просмотр/сброс конфигурации |
| `WE_AGENT_DIR` | каталог агента (по умолчанию `~/.we`) |
| `WE_PROVIDER`, `WE_MODEL`, `WE_BASE_URL` | переопределение провайдера/модели/URL |
| `WE_PERMISSION_MODE`, `WE_MAX_TOKENS`, `WE_MAX_STEPS` | режим прав и лимиты запуска |
| `WE_SESSION_DIR`, `WE_LOG_LEVEL` | каталог сессий и уровень логов |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`, `GEMINI_API_KEY` | ключи провайдеров (или `~/.we/auth.yaml`, 0600, или своя `api-key-env`) |
