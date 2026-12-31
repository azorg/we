# SPEC-B — Данные, конфигурация, сессии, манифесты

| Поле | Значение |
|---|---|
| Файл | `doc/SPEC/SPEC-B-data-model.md` |
| Версия | 0.0.2 |
| Дата | 2026-12-19 |
| Статус | ACTIVE |

## 1. Общие правила

- Версионирование форматов: поле `version`/`api-version`; обратная
  совместимость — по возможности, миграции сохраняют данные.
- **Имена ключей и тегов (`REQ-CFG-023`):** ключи собственных YAML/JSON-
  форматов `we` (конфигурация, манифесты расширений, темы, библиотеки
  redaction, манифест/кэш/сессии) и Go-теги `yaml`/`json` MUST быть в
  `kebab-case` (`[a-z0-9]+(-[a-z0-9]+)*`); исключение — поля внешних
  wire-протоколов/API (адаптеры LLM-провайдеров, MCP, CDP, JSON-RPC) и
  JSON Schema аргументов инструментов LLM, где имена заданы внешним
  контрактом. Legacy-ключи `camelCase`/`snake_case` принимаются только
  как алиасы на чтение и MUST мигрировать при записи/`we config migrate`
  (миграция текущих конфигураций пользователя); значения и комментарии
  сохраняются. Проверка — `make tags-check`, регресс-тесты миграции.
- Секреты не хранятся в файлах конфигурации/сессиях/манифестах в открытом виде;
  ссылки на секреты — только по имени/ключу (`SPEC-F`).
- Данные пользователя — в `~/.we/` (user) и `<project>/.we/` (project);
  состояние/кэш — `~/.local/state/we`/`~/.cache/we` (XDG, при наличии).

## 2. Конфигурация (YAML по умолчанию, JSON поддерживается)

2.0a. **Формат файлов конфигурации (`D-26`):** все конфигурационные и
policy/credential-файлы `we` по умолчанию — **YAML**; JSON — второй
вариант (явный `.json` путь/формат или существующий legacy-файл).
- `~/.we/config.yaml` (JSON `config.json`) — настройки (тема, права,
  redaction, лимиты, пути, UI/mouse); проект `.we/config.yaml` (JSON
  `config.json`);
- `~/.we/models.yaml` (JSON `models.json`) — провайдеры/модели
  (`providers`, `default-model`, `default-ref`, `last-model`),
  проектный `.we/models.yaml` (JSON второй); при `Save`/`Migrate` эти
  ключи удаляются из `config.yaml` и переносятся в `models.yaml`;
  модельные операции команды `models` (`we models ...`, селекторы
  `default-model`/`last-model`) MUST записывать только
  `models.yaml` и не создавать/не менять `config.yaml`; операции листьев и
  операций команды `config` (`we config <путь> [<значение>]`/`unset`,
  `/config <путь> [<значение>]`/`unset`, настройки permissions через
  `permission-mode`, redaction через `redaction.*`) MUST записывать только
  `config.yaml` и не создавать/не менять `models.yaml`; `we config show`
  показывает эффективную объединённую конфигурацию;
- `~/.we/auth.yaml` (JSON `auth.json`; 0600) — ключи/токены провайдеров
  и MCP OAuth;
- `~/.we/permissions.yaml` + проектный `.we/permissions.yaml` (JSON
  `permissions.json`; 0600);
- MCP: `~/.we/mcp.yaml` + проектный `.we/mcp.yaml` (JSON `mcp.json`);
- trust: `~/.we/trust.yaml` (JSON `trust.json`);
- keybindings: `~/.we/keybindings.yaml` (JSON `keybindings.json`, в т.ч.
  импорт pi-совместимого JSON) — отдельный файл для горячих клавиш;
  они MUST NOT храниться/дублироваться в `config.yaml`, настройка и
  просмотр — команда `keys` (`we keys ...`, `/keys`); при
  первом `/keys` файл создаётся с текущими/встроенными привязками,
  `/keys --defaults` создаёт или перезаписывает его встроенными
  значениями по умолчанию без мастера; до создания файла действуют
  встроенные значения по умолчанию; действие `app.model.save` (Ctrl+S)
  удалено;
- extensions state: `~/.we/extensions.yaml` (JSON `extensions.json`;
  enabled-флаги по имени);
- `~/.we/logger.yaml` (JSON `logger.json`; опционально) — штатные настройки `xlog.Config` ядра, включая `rotate` (`REQ-E-040`);
- `~/.we/logger-policy.yaml` (JSON `logger-policy.json`; опционально) —
  политика Lua-журналов и общий дисковый предел (`REQ-EXT-056`);
- журналы (данные, не конфигурация): `~/.we/logs/we.log` и
  `~/.we/logs/ext/<name>.log` с ротацией, каталоги 0700, файлы/архивы 0600,
  общий предел `~/.we/logs`;
- темы: `~/.we/themes/*.yaml` (JSON `*.json` — второй вариант);
- данные/каталоги состояния (не файлы конфигурации): `~/.we/sessions/`,
  `~/.we/ext/<name>/`, `~/.we/keys/we-signing.key`, `~/.we/trusted-keys/`,
  `~/.we/skills/`, `~/.we/prompts/`, `~/.we/agents/`, `~/.we/lock/`; проектные
  `.we/ext/`, `.we/skills/`, `.we/prompts/`, `agents/` (после trust),
  `.we/lock/`.
- файлы блокировки записи файлов конфигурации (`REQ-CFG-018`): для файла
  `<dir>/<file>` — `<dir>/lock/<file>.lock` (`~/.we/lock/config.yaml.lock`,
  `~/.we/lock/models.yaml.lock`, проектные `.we/lock/<file>.lock`);
  каталог `lock/` — 0700, файл блокировки — 0600; в каталоге файлов
  конфигурации `*.lock` не создаются; устаревшие `<file>.lock` /
  `<file>.lock.held` удаляются при следующей записи; файл блокировки не
  удаляется после освобождения (Unix); временные рабочие файлы записи
  удаляются.
Правило: новые файлы создаются в YAML; существующий YAML/JSON сохраняет
свой формат при обновлении (JSON остаётся поддержанным вторым вариантом);
legacy `.json` читается; писатель по умолчанию — YAML. Данные (сессии —
JSONL) не являются конфигурацией.

2.0b. **Команды по файлам состояния (ADR-0034; `pkg/menu`).** Управление
конфигурацией/состоянием — восемь команд верхнего уровня (CLI `we ...`,
TUI `/...`), по одной на файл: `config`→`config.yaml`,
`models`→`models.yaml`, `keys`→`keybindings.yaml`, `mcp`→`mcp.yaml`,
`permissions`→`permissions.yaml`, `trust`→`trust.yaml`, `auth`→`auth.yaml`,
`redaction`→`redaction.yaml`. Путь листа — `<путь-по-схеме>` внутри
дерева своей команды, без префикса команды (`theme`, `ui.lang`,
`permission-mode`, `redaction.*`, `limits.*`, `http-proxy`,
`default-model`, `providers.<name>...`, `<action>` (keys),
`servers.<name>...` (mcp), `user.rules...` (permissions),
`decisions.<workspace>.decision` (trust), `entries.<provider>.type`
(auth)); соответствие «команда → файл → схема» сохраняется для
SPEC/документации/`show`; секретные листья (`auth` key/token,
`mcp...secret/env/headers`, `*.headers`, `*.proxy`, `http-proxy`)
не показывают значение в общем get/show, явные `print-api-key`/
`print-bearer-token` — отдельные операции команды `auth`.

Грамматика CLI и TUI общая (общий разбор токена `pkg/menu.NormalizeToken`
допускает необязательный ведущий `/`): `we <команда>` на TTY открывает
интерактивный обход дерева своего файла; `we <команда> <путь>` (чтение) / `<путь> <значение>` (запись) /
`unset <путь>` (сброс), `we config show|validate|reload [<цель>]`, операции
команд: `config` (`show|validate|reload`, файловые операции хоста
`init|path|migrate|edit|reset` — CLI-only), `models`
(`list|add|edit|remove|provider|model|energy|calibrate`), `keys`
(`list|reset|--defaults|<action> <keys|default|disable>`), `mcp`
(`list|add|remove|enable|disable|expose|probe|call|login|logout`),
`permissions` (`list|allow|deny|revoke|reset|read-all|all|mode`), `trust`
(`status|allow|deny|reset|list`), `auth`
(`status|set|login|logout|check|print-api-key|print-bearer-token`),
`redaction` (`status|preview`);
TUI `/<команда>` поддерживает корень/`<путь> [<значение>]`/`unset`/операции,
в отдельном меню — полный цикл `TAB`/`Shift+Tab` с `(i/N)`, `Enter` —
вход/применение, `Esc` — назад/отмена, фильтрацию вводом. Глобальные
флаги `--genconf*`/`--mkconf`/`--updateconf`/`--showconf`/`--reset`
сохраняются. Старые формы (`/config <ветка>`, `we config <ветка>`,
`<ветка>:<путь>`) и
алиасы удалены без исполнения (legacy не поддерживается); неизвестное
старое имя возвращает подсказку канонической команды. Активная карта
алиасов в `pkg/menu` пуста;
движок поддерживает явные алиасы (`Tree.AddAlias`/`ResolveAlias`) для
возможного включения отдельным решением. Общий UI-независимый движок
дерева/сессий/`TAB`/`View` — `pkg/menu` (stdlib-only, без `internal/*`,
IO/ANSI/YAML/секретов); каталог схемы и `Source` — в `internal/config`.

2.0. **Zero-config (D-18):** отсутствие файлов конфигурации — нормальное
состояние: используются умолчания (+env/флаги). Создание файла — явная
процедура через `we` (`--genconf[-yaml|-json][=FILE]`, `--mkconf`);
обновление/миграция (`--updateconf`, `--backup`, `--no-comments`);
просмотр эффективной конфигурации (`--showconf`); сброс (`--reset` —
удалить файл конфигурации/состояние с подтверждением/флагом); `we config ...`/
TUI-мастер — те же операции. Каталоги `~/.we`/`.we` создаются только при
необходимости записи.


Файлы: `~/.we/config.yaml` (YAML по умолчанию; JSON `config.json` —
второй вариант), `<project>/.we/config.yaml` (JSON вторым вариантом),
`~/.we/auth.yaml` (JSON `auth.json`; 0600). Приоритет: flags > env (`WE_*`) > project > user >
defaults. Неизвестные ключи — предупреждение (или ошибка в strict);
некорректные значения — fail-closed.

Обязательные группы полей MVP (детали — `SPEC-D` §4):
- `default-provider`, `default-model`, `default-thinking-level`, `models`
  (паттерны/список), `thinking-budgets`, `model-thinking-levels`;
- `providers`/`modelsConfig`: endpoint/baseUrl, apiKey/env/secret-ref,
  headers, capabilities, context/output limits, streaming;
- `mouse`: SGR mouse reporting (click/wheel) в raw TUI (по умолчанию
  `true`, отключается в `/config` или `we config mouse false`);
- `theme`: имя встроенной или пользовательской темы TUI (по умолчанию
  `dark`; встроенные — light/gost/green-unix/youth/cyberpunk/dracula/
  gruvbox/nord/catppuccin/tokyo-night/one-dark/one-half/pi; пользовательские
  темы — YAML `~/.we/themes/*.yaml`, JSON — второй вариант; необязательные
  `rule`/`footer` SGR с фоном, а также `user-message-text/Bg`,
  `assistant-message-text/Bg`, `intermediate-text/Bg` для групп диалога
  вопрос/промежуточно/ответ); смена темы применяется «на лету»;
- `redaction`: `policy` (`ask` default | `mask` | `send`), `entities`,
  `allowlist`, `tags`, `style` (`placeholder`
  default | `surrogate`), `markers.{enabled,prefix,as-is-prefix,close,escape}` (default
  `true`/`#hide[`/`]`/`\`) — обратимое маскирование секретов/PII/путей и
  inline-маркеры на границе LLM с политикой `ASK`/решениями
  `once/session/project/global` (`REQ-SEC-044..047/050`, ADR-0010/0017/
  ADR-0030); проектные решения хранятся на стороне пользователя
  (`~/.we/redaction.yaml`, 0600, по каноническому workspace), проектный
  `.we/config.yaml` только ужесточает (`ask`/`mask`); сессии хранят
  демаскированный текст (`D-178`);
- `permission-mode`: `chat` (по умолчанию, zero-config), `ask`
  (алиас-директива `read-all`), `accept-edits`, `full-access`
  (алиас-директива `all`; при чтении алиасы нормализуются к
  `ask`/`full-access`); правила/гранты — `~/.we/permissions.yaml`
  (JSON `permissions.json` — второй вариант; 0600/0700, ключ по
  каноническому пути workspace; `once`/`session` не persist); проектный
  `.we/permissions.yaml` (JSON второй; после trust) только deny/ask;
  managed policy — высший приоритет (`REQ-SEC-003/043`);
- `tools`: `default-tools` (read/bash/edit/write/...), allow/deny, `expand-home`
  (bool, default true; раскрытие ведущего `~` в путях файловых инструментов,
  `REQ-SEC-030`);
- `sessions`: dir, compaction (`enabled`, `reserve-tokens`,
  `keep-recent-tokens`), branch summary;
- `ui`: `tui-mode` (fullscreen|regular), тема, язык (`ru|en|auto`),
  quiet-startup, show-images, scrollback/мышь/вставка; `scroll-lines` (1..8,
  умолч. 2) — шаг плавной прокрутки колесом и `Ctrl+Up/Down`;
  `tps-window-seconds` (1..60, умолч. 5) — окно скользящего среднего
  для показателя `<rate>tok/s` в статусе `Working` (`REQ-TUI-027`);
  `ui.status-timeout-seconds` (0..3600, умолч. 5; `0` — без автoскрытия) —
  время показа статусной строки расширения в футере (`SPEC-T` §5.11);
- `index`: `quota-mb` (1..8192, умолч. 64) — квота приватной БД индекса на
  провайдера в МиБ; `priority` — явный порядок id провайдеров индекса (до 64
  записей, без дублей); `disabled` — id провайдеров, остающихся
  зарегистрированными, но не выбираемыми; id в обоих списках — ошибка
  fail-closed. `WEIDX_QUOTA_MB` (1..8192) приоритетнее `index.quota-mb`,
  который приоритетнее умолчания (`REQ-IDX-012`, `REQ-IDX-018`);
- `output`: `level` (`quiet|normal|verbose|debug`, умолч. `normal`),
  `thinking`/`tools` (`inherit|hidden|head|full`, умолч. `inherit`),
  `timings` (`off|steps|steps+tools|full`, умолч. `steps+tools`),
  `preview-lines` (1..100, умолч. 8), `thinking-lines` (1..100, умолч. 4),
  `expand-all` (bool, умолч. `false`) — политика вывода TUI
  (`REQ-TUI-039`, `SPEC-T` §5.10); pi-совместимый `hide-thinking-block`
  эквивалентен `output.thinking: hidden` при `inherit`/незаданном,
  явный `output.thinking` приоритетнее; при скрытии в TUI остаётся
  маркер `thinking: hidden (Ctrl+T to show)`; `timings`:
  `off|steps|steps+tools|full` (`normal` — итоговая строка-конспект +
  tool-длительности, per-step — `verbose`/`debug`/`full`); в `regular`
  thinking/tool печатаются полными телами без preview-обрезки (кроме
  `quiet`/`hidden`); значения валидируются fail-closed и применяются «на
  лету»;
- `extensions`: источники/пакеты/каталоги, включение/отключение
  (`~/.we/extensions.yaml`, JSON второй, enabled по имени), permissions по
  умолчанию;
- `mcp`: серверы/транспорт/OAuth/exposure;
- `retry`/`timeout`/`httpProxy` (`http-proxy` в `config.yaml`)/`offline`/
  `telemetry` (телеметрия отсутствует/выключена всегда);
  `auto-continue-at-usage-limit` (bool, по умолчанию `false`) — ожидать
  сброс лимита провайдера и продолжать запрос автоматически
  (`REQ-LLM-010`); глобальный HTTP/SOCKS5 прокси `http-proxy` (пусто —
  переменные окружения `HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY`; форматы
  `http://[user:password@]host[:port]` с портом по умолчанию 3128 и
  `socks5://[user:password@]host[:port]` с портом по умолчанию 1080,
  `REQ-CFG-020`);
- `provider-auto-resume` (`REQ-CFG-022`): необязательный объект только
  с `disable` (bool, по умолчанию `false`), `delay` и `max-delay`.
  Отсутствие поля длительности, числовой литерал `0` (JSON number или YAML
  `!!int` с лексемой `0`), строки `"0"` и `"0s"` означают соответственно
  `1m` и `5m`. Иначе MUST приниматься только строки с единицами в строгом
  формате `time.ParseDuration` (например `"1.5m"`), без тримминга или
  числовой нормализации; эффективные значения `1s…24h`, `delay ≤ max-delay`.
  MUST отклоняться неизвестные ключи, `null`, неверные типы, прочие числа
  и числовые строки, другие нулевые формы, отрицательные и непредставимые
  сроки. Проверка до преобразования лексем, в том числе при `disable: true`;
  YAML alias/merge не обходят проверку. Длительности записываются строками
  с единицами; `github.com/azorg/cterm/pkg/duration` из закреплённой версии
  используется после строгой входной проверки, не вместо неё.
- `paths`: session-dir, extension-dir, agent-dir.

2.1. **Мульти-провайдеры и модели (ADR-0008/D-20).** Допускается
произвольное число провайдеров/моделей (без жёсткого лимита; приёмка —
≥4 типа API и ≥16 моделей). Пример полей:

- `default-model`: `provider/model[:thinking] | last | default | auto` (`last` — последняя выбранная или модель по умолчанию, сохраняется в `last-model`; `default` — явная модель по умолчанию (без встроенной модели); `auto` — первая доступная в детерминированном порядке; `REQ-CFG-012`);
- `providers.<name>`: `api` (`anthropic-messages|openai-completions|
  google-generative-ai|...`), `base-url`, `auth-ref`/`api-key-env`,
  `headers`, `proxy` (HTTP/SOCKS5 прокси провайдера; пусто — глобальный
  `http-proxy`; `REQ-CFG-020`), `tls-insecure` (булев явный opt-in:
  отключить проверку сертификата TLS для LLM-запросов провайдера, по
  умолчанию `false`; наследуется моделями; `REQ-CFG-021`), `models` (карта/список: `id`, `name`,
  `proxy` (прокси модели; пусто — прокси провайдера/глобальный,
  приоритет модель > провайдер > глобальный, `REQ-CFG-020`),
  `tls-insecure` (булев opt-in модели; эффективное значение — провайдер ИЛИ
  модель; `REQ-CFG-021`),
  `context-window`, `max-tokens`, `input/output/thinking/tools`,
  `compat`, `input-cost`/`output-cost`/`cache-read-cost`/`cache-write-cost`
  (цена за 1M токенов), `currency` (USD по умолчанию), `power-watts`/
  `energy-price-kwh`/`energy-j-per-token` (Вт, цена/кВт·ч и Дж/токен для
  локальных моделей; `REQ-CFG-011/013/014`, `REQ-LLM-014`));
- `models`/`model-thinking-levels` — совместимые алиасы/настройки;
- `default-ref` — явная ссылка модели по умолчанию для fallback при
  селекторах `default-model: last|default|auto`; legacy single-provider
  поля `provider`/`model`/`base-url` удалены (`D-96`); секреты — только
  auth-ref/env.
- `we models list|add|edit|remove|provider|model|energy|calibrate ...`
  и TUI `/models` меняют одну схему эквивалентно (yconf, атомарно,
  комментарии сохраняются); `we models default-model <ref>` (и
  `/models default-model <ref>`) задаёт значение по умолчанию, `/model`
  меняет только активную модель сессии;
  `energy-j-per-token` сохраняется калибровкой `REQ-CFG-014`.

`REQ-CFG-003` (yconf): сохранение комментариев/порядка/неизвестных ключей
при миграции/перезаписи; атомарная запись; `--mkconf`/`--updateconf`
аналоги через `we config init/migrate/validate`.

Мастер быстрого старта (TUI): провайдер (облако/локально) → baseUrl/
credential (без эха) → выбор/проверка модели → язык/тема → запись
файла конфигурации (валидный, с комментариями) → smoke-вызов.

## 3. Сессии и состояние

- **Путь хранения сессий (явно):** по умолчанию каталог
  `~/.we/sessions/`, файлы `<id>.jsonl` (один файл на сессию, 0600).
  Каталог переопределяется `WE_SESSION_DIR`, флагом `--session-dir` или
  ключом `session-dir` в `config.yaml` (приоритет: `--session-dir` >
  `WE_SESSION_DIR` > `config.session-dir` > `~/.we/sessions/`); при
  `--no-session` сессия эфемерна и файл не создаётся.
- Формат хранения: JSONL-файлы (по умолчанию) с заголовком `version`,
  `id`, `cwd`, `created`, `model`, `entries[]`; типы записей:
  message, tool_call, tool_result, model_change, thinking_change, usage,
  compaction, branch_summary, label, custom. Аналог pi session-format
  (см. RS-0001), но собственный стабильный контракт.
  Состояние встроенных веб-инструментов (`web_search`/`web_fetch`)
  хранится обратно совместимой записью `custom` с ключом
  `web-tools-state` и полем `enabled` (bool); отсутствие записи означает
  выключенное состояние (`REQ-TOOL-004`). Глобальные файлы конфигурации
  `/web on|off` не изменяют. Записи `custom` могут нести необязательные
  `index` (число сообщений при записи; 0 — legacy) и `deleted` (tombstone)
  для branch-aware состояния расширений (`REQ-EXT-058`); `ForkPrefix(keep)`
  сохраняет записи с `index <= keep`.
- SQLite — для сессий опционально/после MVP (`OPEN-03`); экспорт/импорт
  JSONL обязателен. SQLite расширений — отдельно: изолированные файлы
  `<agentDir>/ext-db/<имя-расширения>/<name>.sqlite` (0700/0600, право
  `permissions.db`, `REQ-EXT-062`).
- **HTML-обмен (`REQ-SES-003`, `D-258`):** HTML-экспорт — автономный
  просмотровый документ (inline CSS, без исполняемых скриптов/внешних
  ресурсов) плюс скрытый `<pre id="we-session-data" hidden>` с
  каноническим JSON `{format:"we-session", version:1, header, messages,
  custom, images-omitted}` (поля/типы те же, что в JSONL; `header.type`
  = `header`, `header.version` = 1; `images-omitted: true`, если
  base64-изображения пропущены по `REQ-LLM-013`). Экспорт без файла:
  CLI — stdout, TUI — `<id>.jsonl` или `<id>.html` в рабочем каталоге
  (как имя файла в каталоге сессий, с расширением формата); флаг `--html`
  выбирает/принудительно задаёт HTML вместо `--format`. Импорт находит ровно
  один блок, декодирует HTML-сущности, строго разбирает JSON (версия 1,
  запрет неизвестных полей сверх `encoding/json`-полей, лимит файла
  64 МиБ, regular file без symlink), восстанавливает типизированные
  content blocks; при `images-omitted`/image без data — явная ошибка
  (нужен JSONL). Вёрстка HTML не исполняется и не разбирается. Формат
  хранения остаётся JSONL; HTML — формат обмена/просмотра.
- Действия: continue/resume/session-id/fork/clone/name/import/export/
  compact; `--no-session` — эфемерная сессия.
- История/состояние TUI (вкладки, настройки отображения) — локально,
  без секретов и без обязательной телеметрии.

## 4. Манифест расширения

Каталог расширения (или zip-пакет):
```text
manifest.yaml|json        # имя, версия, api-version, runtime, permissions, entry
prompts/                  # промпты/шаблоны/команды (prompt-рантайм)
tools/*.lua|*.go|*.py     # скрипты/модули рантаймов
skills/<name>/SKILL.md    # скилы
README.md / docs/         # документация RU/EN (для автора/пользователя)
```
Поля манифеста (минимум): `name`, `version` (SemVer), `api-version`,
`runtime` (`prompt|lua|go|python|mcp|skill`), `description` (en/ru),
`permissions` (fs/net/exec/secrets/model/tools/db), `limits`, `entry`,
`capabilities`/`provides`, `dependencies`, `ui` (если есть), `hash`/
`signature` (в пакете). Схема/валидация — `we ext lint`; неизвестные поля —
ошибка/предупреждение по api-version.

Lua: `config` — карта имён параметров в описания. Поля `type`
(`boolean`, `string`, `integer`, `number`) и типизированное `default`
обязательны. Допустимы `description`, непустой `enum` без повторов,
для чисел — включительные `minimum` и `maximum`. Числа конечны, целые
в безопасном диапазоне Lua (±(2⁵³−1)). Повторы, неизвестные поля и
некорректные значения отклоняются. Переопределения пользователя —
`ext-config/<name>.yaml` (альтернатива JSON), отдельно от `ext-state`.
Для `beep.volume` приоритет: явное значение, прежнее корректное значение
до первого изменения или сброса, затем умолчание. Признак миграции
не зависит от наличия значения. REQ-EXT-054.

Права (`permissions`) по умолчанию пустые (deny); записи:
- `fs`: `read`/`write` с путями/префиксами (только workspace/разрешённые);
- `net`: домены/адреса/allowlist; по умолчанию нет сети;
- `exec`: разрешённые команды/аргументы; по умолчанию нет;
- `secrets`: имена секретов/ключей (не значения);
- `model`: разрешение обращаться к модели/провайдеру;
- `tools`: список инструментов/групп;
- `limits`: cpu/инструкции/память/таймаут/вывод.

## 5. Пакет/обмен

`.we-pack` (tar.gz/zip) с манифестом, содержимым, `MANIFEST.sha256` и
опциональной подписью; экспорт/импорт без автозапуска; при установке
показываются права и запрашивается подтверждение; секреты не входят в
пакет. `api-version` определяет совместимость; каталог/индекс — по
желанию/позже (`SPEC-I`).

## 6. Миграции

Изменение схемы файла конфигурации/сессии/манифеста — новая версия + миграция
(сохранение/бэкап `.bak`/предпросмотр), тест миграции; старые данные
читаются; удаление истории запрещено.
