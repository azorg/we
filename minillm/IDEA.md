# `minillm` — ИДЕЯ подпроекта (информативный артефакт)

| Поле | Значение |
|---|---|
| Файл | `minillm/IDEA.md` |
| Проект | `minillm` — подпроект We Extend (`we`) |
| Версия | 0.0.2 (из `VERSION.txt`) |
| Дата | 2026-12-30 |
| Автор | Автор + AI-ассистент |
| Статус | ИНФОРМАТИВНЫЙ; нормативные требования — в `minillm/doc/SPEC/SPEC.md`; базовое ядро реализовано (PLAN-0128) |
| Основание | Запрос Автора 2026-12-30: компактная локальная мини-LLM в комплекте `we`, работающая на CPU без CGO, с OpenAI-совместимым API на loopback и автоматическим подключением в `we` при отсутствии настроенных моделей |
| Связанные документы | `minillm/doc/SPEC/README.md`, `minillm/doc/SPEC/SPEC.md`, [RS-0001](doc/ai/research/0001.local-minillm-feasibility.md), [ADR-0095](doc/ai/adr/0095-minillm-local-llm.md), [ADR-0096](doc/ai/adr/0096-minillm-runtime-pseudo-model.md), [PLAN-0128](doc/ai/plans/0128.plan-minillm.md), `D-311`, `D-312`, `D-313` |

## 1. Назначение

1.1. `minillm` — автономный бинарник `we-minillm` из состава проекта
We Extend (`we`): компактная локальная языковая модель (Qwen3-0.6B
Q4_K_M GGUF) на CPU, доступная по OpenAI-совместимому HTTP API на
loopback-адресе, плюс команда загрузки весов.

1.2. Подпроект решает три задачи:
- **serve** — загрузить GGUF-веса в pure-Go движок `golem` и поднять
  HTTP-сервер на loopback: `/v1/chat/completions` (stream и не-stream),
  `/v1/models`, `/v1/models/{id}`, `/healthz`;
- **download** — скачать веса Qwen3-0.6B Q4_K_M с зеркала Hugging Face
  в `~/.we/models`, проверив размер и SHA-256 до атомарной публикации;
- **интеграция в `we`** — если в `models.yaml` нет ни одной модели,
  `we` сам находит или запускает локальный LLM (Ollama → OpenAI-совместимый
  сервер → `we-minillm serve`) и регистрирует провайдер `local`.

1.3. Основные сценарии:
- `we-minillm download` — один раз скачать веса (396 705 472 байта);
- `we-minillm serve` (по умолчанию `127.0.0.1:11435`; `-addr 127.0.0.1:0`
  — эфемерный порт) — сервер для `we` или любого
  OpenAI-совместимого клиента;
- `we run`/`we tui` без `models.yaml` — `we` сам поднимает `we-minillm` и
  отвечает локальной моделью; отключение — `WE_LOCAL_LLM=off`.

## 2. Принципы и границы

2.1. **Автономность и приватность.** Сервер слушает только loopback
(`127.0.0.1`, `::1`, `localhost`); не-loopback адрес отклоняется до
открытия сокета. Запросы не уходят во внешнюю сеть, телеметрии нет.
Единственный сетевой выход — загрузка весов по HTTPS (`download`) с
проверкой размера и SHA-256.

2.2. **Секретов не требуется.** Веса модели публичные (Apache-2.0),
движок `golem` — MIT. API-ключи, токены и учётные записи не нужны ни для
сборки, ни для загрузки, ни для обслуживания; ключи не читаются из
окружения и не печатаются.

2.3. **Один слот генерации.** Один процесс обслуживает одну генерацию за
раз (один KV-кэш); остальные запросы ждут слот, а не получают ошибку.
Ограничения: тело запроса до 4 МиБ, суммарный текст диалога до 1 МиБ,
ответ по умолчанию до 512 токенов и не более 2048 токенов.

2.4. **Целостность весов.** `download` проверяет совпадение размера и
SHA-256, пишет во временный файл в каталоге моделей и публикует его
атомарным `rename`; каталог моделей создаётся с правами 0700. Редиректы
ограничены пятью переходами и только на HTTPS.

2.5. **Только Linux (текущая область).** Движок `golem` использует
`syscall.Mmap`/`syscall.Munmap` и `purego.Dlopen`, поэтому
`GOOS=windows` сборка `we-minillm` не собирается; `we` при этом собирается
под Windows как прежде, а `minillm/` исключён из Windows-целей.

2.6. **Не входит в первую версию:** GPU/ускорение,
квантование/конвертация GGUF, tool-calls (`tools: false` у провайдера
`local`), авторизация и мультипользовательский режим, Windows/macOS-сборка,
менеджер весов, собственный движок инференса. Каталог моделей
(`qwen3-0.6b`/`1.7b`/`4b`) и выбор модели (`we-minillm models`,
`download -model`, `serve -model`/`-model-id`/`WE_MINILLM_MODEL`) с S10
входят (`D-314`, ADR-0097); контекст по умолчанию — 16384 (`serve
-context`, `/minillm -c N`/`--minillm-context N`).

## 3. Функциональность

3.1. Команды: `serve`, `download`, `version`, `help`
(плюс `-h`/`--h`, `-v`/`--version`). Неизвестная команда/опция — код 2 и
диагностика в stderr.

3.2. `serve`:
- флаги `-model PATH`, `-models-dir DIR`, `-model-id ID` (по умолчанию
  `qwen3-0.6b`), `-context N` (по умолчанию `16384`), `-addr HOST:PORT`
  (по умолчанию `127.0.0.1:11435` — фиксированный loopback-адрес для
  обнаружения уже запущенного сервера; `127.0.0.1:0` — эфемерный порт);
- `-addr` принимается только как loopback; иное — код 2 до `net.Listen`;
- каталог моделей: `-models-dir` → `WE_MINILLM_MODELS_DIR` → `~/.we/models`;
- путь к весам: `-model` → `WE_MINILLM_MODEL` → `<models-dir>/Qwen3-0.6B-Q4_K_M.gguf`;
  отсутствие файла — код 1 и подсказка `we-minillm download`;
- после успешного `listen` печатает в stdout строку `listening on http://<адрес>`,
  по которой `we` узнаёт эфемерный порт;
- `SIGINT`/`SIGTERM` — корректная остановка (код 0), таймаут 5 с.

3.3. HTTP API (`server`):
- `GET /healthz` → `{"status":"ok"}`;
- `GET /v1/models` → список из одной модели (`owned_by: we-minillm`);
- `GET /v1/models/{id}` → объект модели или 404 `not_found`;
- `POST /v1/chat/completions` → OpenAI-совместимый ответ: `messages`
  (строка или массив text-частей; `developer`→`system`, `tool`→`user`),
  `max_tokens`/`max_completion_tokens`, `temperature`, `top_p`, `top_k`,
  `stop` (строка или массив), `stream`, `stream_options.include_usage`;
- stream — SSE: чанки `data: {...}` с `delta`, финальный чанк с
  `finish_reason`, чанк `usage` и `data: [DONE]`; ошибка до отдачи чанков —
  в обычном JSON-конверте;
- ошибки — JSON `{"error":{"type":...,"message":...}}` с кодом
  `method_not_allowed`, `invalid_request_error`, `model_not_found`,
  `shutting_down`, `server_error`;
- неизвестный `model` в запросе — 404 `model_not_found` (пустой — допустим);
- `Close()` переводит сервер в состояние «закрыт»: новые запросы получают
  503 `shutting_down`.

3.4. `download`:
- флаги `-models-dir DIR`, `-force`;
- URL, имя файла, размер и SHA-256 берутся из `minillm/internal/modelinfo`
  (`github.com/unsloth/Qwen3-0.6B-GGUF`, `Qwen3-0.6B-Q4_K_M.gguf`,
  396 705 472 байта,
  `ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a`);
- существующий файл с верными размером и SHA-256 переиспользуется без
  загрузки (если не задан `-force`);
- временный файл `Qwen3-0.6B-Q4_K_M.gguf.*.part` в каталоге моделей,
  `Sync` и `Close` перед проверкой, атомарный `rename`;
- прогресс — в stderr не чаще раза в 2 с; успех — `model ready: <путь>`
  в stdout и код 0.

3.5. Интеграция в `we` (`internal/localllm` — discovery, проба, запуск и
регистрация runtime-провайдера; `internal/cmd/local_llm.go` — тонкая
обёртка; точки входа `run.go`, `tui.go` и CLI-апплет `we minillm`):
- срабатывает только когда `cfg.ListModels()` пуст и провайдера `local`
  ещё нет; режим `WE_LOCAL_LLM=off` отключает всё;
- порядок в `auto`: опрос Ollama (`GET /api/tags`, `WE_OLLAMA_URL`, по
  умолчанию `http://127.0.0.1:11434`) → опрос OpenAI-совместимого сервера
  (`GET /v1/models`, `WE_LLAMACPP_URL`, по умолчанию
  `http://127.0.0.1:8080/v1`) → проба уже запущенного `we-minillm`
  (`GET /v1/models`, `WE_MINILLM_URL`, по умолчанию
  `http://127.0.0.1:11435`, признак `owned_by: we-minillm`) → запуск
  `we-minillm serve` дочерним процессом, только если проба не нашла
  запущенный экземпляр;
  **условия запуска `we-minillm`:** нет моделей в `models.yaml`, модель
  нужна для работоспособности `we` и `we-minillm` ещё не запущен;
- `WE_LOCAL_LLM=ollama|llamacpp|minillm` принудительно выбирает источник
  (значения `on/1/true/yes` — `auto`, `off/0/false/no/disabled` — `off`);
- бинарник ищется в `WE_MINILLM_BIN`, рядом с исполняемым файлом `we`,
  затем в `PATH`; веса — `WE_MINILLM_MODEL`,
  `<agentDir>/models/Qwen3-0.6B-Q4_K_M.gguf`,
  `~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`;
- дочерний процесс запускается как `serve -addr <host:port из
  WE_MINILLM_URL, по умолчанию 127.0.0.1:11435> -model <путь>`;
  ожидание строки `listening on` — до 30 с; адрес обязан быть loopback;
  найденный уже работающий `we-minillm` при завершении `we` не
  останавливается;
- регистрируется runtime-псевдомодель `we/minillm` для источника
  `we-minillm` (Ollama и llama.cpp по-прежнему получают провайдер `local`
  с моделью `local/<модель>`); пустой `default-model` заполняется
  `we/minillm`;
- при завершении `we` дочерний процесс убивается (`Kill` + `Wait`);
  `we run --preview` (без реального запуска) процесс не порождает;
- в stderr печатается одна диагностическая строка о найденном источнике и
  подсказка отключения; молчаливого обращения к удалённой модели нет.

3.6. Наблюдаемость. `we-minillm` пишет диагностику в stderr, строку
адреса — в stdout; `we` повторяет найденный источник в stderr
(`we run: ...` / `we tui: ...`). Журнал xlog в `we-minillm` не
подключается (минимальный бинарник), формат сообщений простой и стабильный.

3.7. Runtime-псевдомодель `we/minillm` (`D-313`, ADR-0096):
- провайдер `we` с моделью `minillm` (`we/minillm`): API
  `openai-completions`, `baseURL` = loopback `WE_MINILLM_URL` (по
  умолчанию `http://127.0.0.1:11435`) + `/v1`, контекст 16384
  (`serve -context`, `/minillm -c N`/`--minillm-context N`), `tools: false`;
  хранится только в памяти (`config.RuntimeProviders`), не
  пишется в `models.yaml` и не появляется в `ListModels`, `/model`,
  `/models`, `we models list`; имя провайдера `we` в `models.yaml`
  зарезервировано (ошибка валидации);
- доступность: уже запущенный `we-minillm` (проба `GET /v1/models` по
  `WE_MINILLM_URL`, `owned_by: we-minillm`) или запускаемый (бинарник и
  веса); при недоступности `we/minillm` не резолвится;
- TUI `/minillm [on|status|off]` (Models/settings): `on`/без аргументов
  обеспечивает доступность, регистрирует runtime-провайдер и переключает
  модель сессии на `we/minillm`; `status` — без запуска процесса; `off` —
  возврат к настроенной модели; без записи `models.yaml` и `last-model`;
- CLI: `we minillm [status]` (код 0/1/2, `-h/--help`);
  `we run --minillm` и `we tui --minillm` — явный выбор `we/minillm`
  независимо от `models.yaml`, при недоступности — stderr и код 2;
- `WE_LOCAL_LLM=off` отключает только автоматический fallback: явные
  `/minillm`, `we minillm` и `--minillm` работают;
- `we-minillm` принимает `minillm` как алиас модели
  (`/v1/chat/completions`, `/v1/models/minillm`);
- установка: `make install` включает `build-minillm` и ставит
  `bin/we-minillm` в `$(BINDIR)/we-minillm`, `make uninstall` удаляет.

## 4. Место в проекте

4.1. Подпроект — **отдельный Go-модуль** `minillm/`
(`github.com/azorg/we-minillm`): движок `golem` тянет собственные
транзитивные зависимости (purego, аудио-декодеры, x/image) и не входит в
корневой `go.mod`; в корневом реестре зависимостей он описан как
зависимость отдельного модуля (`pkg/EXTERNAL.md`).

4.2. Структура кода: `minillm/cmd/we-minillm` (только `main`),
`minillm/internal/cli` (команды и разбор флагов), `minillm/internal/modelinfo`
(дескриптор модели), `minillm/backend` (контракт `Backend` и реализация на
`golem`), `minillm/server` (HTTP API). Интеграция в `we` — пакет
`internal/localllm` (discovery, проба, запуск, регистрация
runtime-провайдера) и тонкая обёртка `internal/cmd/local_llm.go`; точки
входа `run.go`, `tui.go` и CLI-апплет `we minillm`; TUI-команда
`/minillm` (`internal/tui/minillm.go`), runtime-провайдер —
`config.RuntimeProviders`.

4.3. Нормативные требования — только в `minillm/doc/SPEC/SPEC.md`;
архитектурное решение — ADR-0095, ADR-0096, ADR-0097; этапы — PLAN-0128;
исследование — RS-0001; протоколы испытаний — QA-0127, QA-0128,
QA-0129 (runtime-псевдомодель `we/minillm`), QA-0130 (компактный профиль
и каталог моделей).

4.4. Документы подпроекта размещены по структуре, аналогичной родителю и
подпроекту `redact`: `minillm/doc/SPEC/`, `minillm/doc/ai/research/`,
`minillm/doc/ai/adr/`, `minillm/doc/ai/plans/`.

4.5. Сборка — отдельная цель `make build-minillm` (`CGO_ENABLED=0`,
статический `bin/we-minillm`, Linux); тесты — `make test-minillm`;
`make install` собирает и устанавливает `we-minillm` в
`$(BINDIR)/we-minillm`, `make uninstall` удаляет (только Linux,
`we-minillm` вне Windows-целей).

## 5. Критерии успеха (информативно)

- `we-minillm download` на чистом каталоге даёт файл точного размера и
  SHA-256; повторный запуск не перекачивает; битый/неполный файл
  перекачивается; каталог моделей 0700;
- `we-minillm serve` отказывается слушать не-loopback адрес (код 2),
  печатает `listening on http://127.0.0.1:<порт>` и отвечает на `/healthz`,
  `/v1/models`, `/v1/chat/completions` (stream и не-stream);
- один слот генерации: параллельные запросы ждут, а не падают; тело
  больше 4 МиБ отклоняется с JSON-ошибкой;
- `we` без `models.yaml` сам находит локальный LLM по порядку
  Ollama → llama.cpp → `we-minillm`, печатает понятную диагностику и
  регистрирует `we/minillm` для источника `we-minillm` (иначе `local`);
  `WE_LOCAL_LLM=off` отключает только автоматический fallback;
  `/minillm`, `we minillm` и `--minillm` явно выбирают `we/minillm` без
  записи `models.yaml` и `last-model`;
- дочерний процесс `we-minillm` завершается вместе с `we`;
- секретов нигде не требуется; Windows-сборка `we` не затронута.

## 6. Риски и вопросы

- скорость CPU-инференса на слабых машинах: 0.6B Q4_K_M — компромисс между
  качеством и отзывчивостью; время первого токена зависит от длины
  промпта (батч префилла 32 токена);
- качество компактной модели ограничено: tool-calls не поддерживаются,
  длинные контексты дорогие; это осознанная цена zero-config локального
  запуска;
- Linux-only: Windows-сборка `we-minillm` заблокирована upstream
  (`syscall.Munmap`/`purego.Dlopen` в `golem`); при необходимости —
  отдельный ADR и обход (отдельный backend или внешний сервер);
- зависимость от одного внешнего движка (`golem` v0.58.2, MIT): контракт
  `minillm/backend.Backend` изолирует его, замена движка — отдельный
  backend без изменения HTTP-слоя;
- зеркало весов (Hugging Face, `unsloth/Qwen3-0.6B-GGUF`) может быть
  недоступно: `download` завершается ошибкой без частичной публикации
  файла; альтернативный источник — ручная загрузка того же файла с
  проверкой SHA-256.

## 7. Обновление 2026-12-31 (`D-314`, ADR-0097)

Причина отказа `we/minillm` на «Привет!» в репозитории `we`: системный
промпт 9712 токенов (`AGENTS.md` 7436, каталог навыков 1607) при лимите
8192 (прежний лимит по умолчанию); ошибка переполнения отдавалась как
HTTP 500 и ретраилась.

- **Компактный профиль по умолчанию:** для `we/minillm` без
  `--full`/`--minillm-full` не отправляются `AGENTS.md`/`CLAUDE.md`,
  каталог навыков и определения инструментов; полный профиль возвращает
  `--full` (TUI `/minillm --full`) или `--minillm-full` (`we run`/`we tui`).
- **Окно контекста 16384** по умолчанию (`we-minillm serve -context`,
  `modelinfo`, runtime-модель); `/v1/models` отдаёт `context_window`;
  переопределение — `/minillm -c N|--context N` и `--minillm-context N`
  (512..32768); уже запущенный сервер сохраняет своё окно.
- **Каталог моделей:** `qwen3-0.6b` (по умолчанию, 397 МБ),
  `qwen3-1.7b` (1,1 ГБ), `qwen3-4b` (2,5 ГБ), Apache-2.0, зеркало
  `unsloth/*-GGUF`; команда `we-minillm models`; `download -model ID`;
  `serve` выбирает `-model` → `WE_MINILLM_MODEL` → файл по умолчанию →
  самый свежий каталоговый GGUF.
- **Загрузка только с согласия:** первый запуск `we tui` при пустом
  `models.yaml` и отсутствии локального источника и весов спрашивает y/n
  (y — модель по умолчанию, 2..N — большая); `/minillm` при отсутствии
  весов спрашивает так же; неинтерактивные `we run`/RPC/предпросмотр не
  скачивают (код 2 и подсказка); загрузка в TUI асинхронная (прогресс,
  отмена Ctrl+C), после успеха `we/minillm` выбирается автоматически.
- **Переполнение контекста:** `we-minillm` отдаёт 400
  `invalid_request_error`/`context_length_exceeded` (в потоке — error-чанк),
  `we` распознаёт маркер `context limit` и не ретраит как временный сбой.
- Нормативно: `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-070..082`,
  `AC-MINILLM-11..14`), ADR-0097, PLAN-0128 (S10), QA-0130.
