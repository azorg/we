# ADR-0095: Локальная мини-LLM `we-minillm` на pure-Go движке и zero-config подключение в `we`

| Поле | Значение |
|---|---|
| Номер | ADR-0095 |
| Файл | `minillm/doc/ai/adr/0095-minillm-local-llm.md` |
| Дата | 2026-12-30 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (базовое ядро реализовано, PLAN-0128) |
| Решение | `D-311` (ПРИНЯТО; см. `doc/ai/quality/DECISIONS.md`) |
| Область | подпроект `minillm`: отдельный Go-модуль `minillm/`, бинарник `we-minillm`, интеграция в `we` (`internal/cmd/local_llm.go`) |
| Заменяет | — |
| Заменён | — |
| Основание | Запрос Автора 2026-12-30: компактная локальная мини-LLM в комплекте `we` без CGO и внешних сервисов; [RS-0001](../research/0001.local-minillm-feasibility.md) |
| Согласовано | Автор (указание на реализацию 2026-12-30); ревью — по регламенту проекта |

## 1. Контекст

1.1. `we` умеет работать с облачными провайдерами и с локальными
OpenAI-совместимыми серверами, настроенными вручную (`models.yaml`). При
этом на «чистой» машине без настроенных моделей `we` ничего не может
сделать: нет ни модели, ни провайдера.

1.2. Нужна компактная модель, работающая на CPU без CGO, без системных
библиотек, без ключей и без внешних сервисов, с OpenAI-совместимым API на
loopback, и zero-config подключение её к `we`, когда `models.yaml` пуст.

1.3. Ограничения: принцип `D-02` (статический бинарник,
`CGO_ENABLED=0`), zero-trust и минимум прав (`SPEC-F`), запрет на тихое
обращение к удалённым моделям, запрет секретов в коде/логах/argv.
Движок `golem` тянет собственные зависимости и не может войти в корневой
`go.mod`; значит, нужен отдельный модуль.

## 1a. Факты и источники

| # | Факт | Источник | Дата сверки | Уверенность |
|---|---|---|---|---|
| 1 | Модель `Qwen3-0.6B` (базовая) — `license: apache-2.0`, `gated: false` | https://huggingface.co/api/models/Qwen/Qwen3-0.6B | 2026-12-30 | высокая |
| 2 | Зеркало GGUF `unsloth/Qwen3-0.6B-GGUF` — `license: apache-2.0`, `gated: false`, содержит один файл `Qwen3-0.6B-Q4_K_M.gguf` | https://huggingface.co/api/models/unsloth/Qwen3-0.6B-GGUF | 2026-12-30 | высокая |
| 3 | Размер весов `396705472` байта; SHA-256 `ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a` совпадает с `x-linked-etag` CDN и с `modelinfo.Default()` | ответ `HEAD https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf`; `minillm/internal/modelinfo/modelinfo.go:33-43` | 2026-12-30 | высокая |
| 4 | Движок `github.com/ThiraSoft/golem` v0.58.2 (2026-12-25) — лицензия MIT (`LICENSE`, Copyright (c) 2026 Ricardo Carmona) | `go.mod` `minillm/go.mod:5`; `proxy.golang.org/github.com/!thira!soft/golem/@latest`; локальный кэш модуля `golem@v0.58.2/LICENSE` | 2026-12-30 | высокая |
| 5 | Модуль `minillm/` собирается на Linux с `CGO_ENABLED=0`; бинарник 13 459 477 байт | `CGO_ENABLED=0 go build -o /tmp/we-minillm-qa ./cmd/we-minillm` (2026-12-30) | 2026-12-30 | высокая |
| 6 | Кросс-сборка под Windows (`GOOS=windows GOARCH=amd64`) падает: `syscall.Mmap`/`Munmap`/`PROT_READ`/`MAP_SHARED` в `golem/tensors/mmap.go` и `safetensors.go`, `purego.Dlopen`/`RTLD_NOW`/`RTLD_GLOBAL` в `golem/vk/vulkan.go` | `GOOS=windows GOARCH=amd64 go build ./cmd/we-minillm` (код 1, 14 строк ошибок; QA-0127) | 2026-12-30 | высокая |
| 7 | `serve` отклоняет не-loopback `-addr` кодом 2 до `net.Listen` | `minillm/internal/cli/main.go:167-175`; прогон `we-minillm serve -addr 0.0.0.0:8080` (код 2) | 2026-12-30 | высокая |
| 8 | Один слот генерации реализован семафором ёмкостью 1; тело запроса ограничено 4 МиБ | `minillm/server/server.go:23-24,31-45,272-274` | 2026-12-30 | высокая |
| 9 | Альтернативные движки: `gotzmann/llama.go` — последний релиз v1.4.0 (2023-04-28); `hybridgroup/yzma` v1.36.0 и `ardanlabs/kronk` v1.33.5 требуют нативные библиотеки llama.cpp (purego/FFI, `yzma` в `go.mod` kronk) | `proxy.golang.org/.../@latest`; `yzma@v1.36.0/README.md` («install llama.cpp libraries»); `kronk@v1.33.5.mod` | 2026-12-30 | высокая |
| 10 | Gemma 3 270M и FunctionGemma 270M gated (`gated: manual`, лицензия `gemma`); LFM2.5-230M/350M — `license: lfm1.0`, `gated: false` | https://huggingface.co/api/models/google/gemma-3-270m, .../google/functiongemma-270m-it, .../LiquidAI/LFM2.5-230M, .../LFM2.5-350M | 2026-12-30 | высокая |

## 2. Альтернативы

2.1. **Встроить llama.cpp через CGO.** Плюсы: зрелый движок, высокая
скорость, GPU. Минусы: ломает `CGO_ENABLED=0` (`D-02`), требует C++
тулчейн и системные библиотеки, кросс-сборка усложняется, бинарник
тяжелеет. Отклонено; llama.cpp остаётся внешним источником discovery
(`WE_LLAMACPP_URL`).

2.2. **Полагаться на внешний Ollama.** Плюсы: ничего не пишем. Минусы:
требует отдельной установки и демона; на «чистой» машине модели нет;
поставка `we` не становится самодостаточной. Отклонено как единственное
решение; Ollama остаётся первым источником в порядке discovery.

2.3. **Взять pure-Go движок `golem` + отдельный модуль `minillm/`.**
Плюсы: `CGO_ENABLED=0`, один прямой модуль (MIT), активные релизы, API
`engine`/`chat`/`sample` закрывает чат-инференс, отдельный модуль держит
транзитивные зависимости вне корневого `go.mod`. Минусы: Linux-only
(`syscall.Munmap`, `purego.Dlopen`), скорость CPU ниже, чем у llama.cpp, и
один слот генерации. **Выбрано.**

2.4. **Другая модель (Gemma 3 270M, FunctionGemma 270M, LFM2.5).**
Плюсы: меньше по размеру. Минусы: Gemma/FunctionGemma — gated под Gemma
Terms (нужен токен Hugging Face → противоречит REQ-MINILLM-004),
FunctionGemma ориентирована на tool-calls, которых `we-minillm` не
поддерживает; LFM2.5 — лицензия `lfm1.0`, не Apache-2.0/MIT. Отклонено.

2.5. **Оставить как есть (нет локальной модели).** Плюсы: нулевая
стоимость. Минусы: не решает задачу Автора. Отклонено.

2.6. **Сделать `we-minillm` подкомандой `we`.** Плюсы: один бинарник.
Минусы: тянет `golem` и его зависимости в корневой `go.mod`, ломает
Windows-сборку `we` (REQ-MINILLM-005) и раздувает `we`. Отклонено: отдельный
модуль и отдельный бинарник.

## 3. Решение

3.1. **Отдельный модуль и бинарник.** `minillm/` —
`github.com/azorg/we-minillm` с единственной прямой зависимостью
`github.com/ThiraSoft/golem` v0.58.2. Бинарник `we-minillm`
(`minillm/cmd/we-minillm`, только `main`; логика — `minillm/internal/cli`,
`minillm/internal/modelinfo`, `minillm/backend`, `minillm/server`) собирается
целью `make build-minillm` (`CGO_ENABLED=0`, Linux). В корневой `go.mod`
модуль не входит; зависимость описана в `pkg/EXTERNAL.md`.

3.2. **Модель.** Qwen3-0.6B Q4_K_M GGUF (`qwen3-0.6b`,
`Qwen3-0.6B-Q4_K_M.gguf`, 396 705 472 байта, SHA-256
`ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a`,
контекст 8192, Apache-2.0) с зеркала `unsloth/Qwen3-0.6B-GGUF`. Параметры
модели заданы только в `minillm/internal/modelinfo`. Веса в репозиторий и
бинарник не входят; каталог по умолчанию `~/.we/models` (0700).

3.3. **Загрузка (`download`).** Только HTTPS, не более 5 редиректов и
каждый — только на HTTPS; проверка размера и SHA-256; временный файл в
каталоге назначения, `Sync`/`Close`, атомарный `rename`; существующий
корректный файл переиспользуется (если не `-force`); при ошибке временный
файл удаляется, целевой файл не повреждается (INV-MINILLM-002).

3.4. **Сервер (`serve`).** OpenAI-совместимый API на loopback:
`/v1/chat/completions` (stream и не-stream), `/v1/models`,
`/v1/models/{id}`, `/healthz`. Флаги `-model`, `-models-dir`, `-model-id`,
`-context`, `-addr` (по умолчанию `127.0.0.1:0`). Не-loopback `-addr` —
код 2 до `net.Listen`. После `listen` печатается `listening on http://<addr>`.
Один слот генерации (семафор 1), лимиты: тело 4 МиБ, суммарный текст
диалога 1 МиБ, ответ 512 токенов по умолчанию и не более 2048 (и не более
остатка контекста). Единый конверт ошибок
`{"error":{"type":...,"message":...}}`. Отмена контекста запроса
прекращает генерацию; закрытие сервера — 503 `shutting_down`.

3.5. **Интеграция в `we` (zero-config fallback).** `internal/cmd/local_llm.go`
вызывается из `run.go` и `tui.go`: если `models.yaml` не содержит ни одной
модели и провайдера `local` ещё нет, выполняется discovery по порядку
Ollama (`WE_OLLAMA_URL`, `/api/tags`) → OpenAI-совместимый сервер
(`WE_LLAMACPP_URL`, `/v1/models`) → запуск `we-minillm serve` дочерним
процессом. Режим — `WE_LOCAL_LLM=auto|off|ollama|llamacpp|minillm`
(`on/1/true/yes` = `auto`, `off/0/false/no/disabled` = `off`, неизвестное
значение = `auto`). `off` полностью отключает fallback. Пробы — только
loopback (`INV-MINILLM-001`), таймаут 400 мс, ответ не более 1 МиБ.
Бинарник ищется в `WE_MINILLM_BIN`, рядом с `we`, в `PATH`; веса —
`WE_MINILLM_MODEL`, `<agentDir>/models/Qwen3-0.6B-Q4_K_M.gguf`,
`~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`. Регистрируется провайдер `local` с
одной моделью; пустой `default-model` заполняется `local/<модель>`.
Дочерний процесс завершается вместе с `we`; `we run --preview` его не
запускает. В stderr печатается одна диагностическая строка об источнике и
подсказка `WE_LOCAL_LLM=off`.

3.6. **Платформа.** Только Linux: `we-minillm` не входит в Windows-цели и
не собирается под `GOOS=windows` (факт 6). `we` под Windows собирается как
прежде, `internal/cmd/local_llm.go` при этом работает только с внешними
источниками (Ollama/llama.cpp), а запуск `we-minillm` на Windows невозможен
из-за отсутствия бинарника.

3.7. **Секреты и наблюдаемость.** Ключи не нужны и не читаются
(REQ-MINILLM-004). Диагностика `we-minillm` — stderr, строка адреса —
stdout; `we` печатает источник в stderr. Тихая подмена локального
источника облаком запрещена (INV-MINILLM-003).

3.8. **Не входит:** GPU, несколько моделей и их выбор в `serve`,
квантование/конвертация, tool-calls, авторизация, Windows/macOS-сборка,
менеджер версий весов, встроенный движок инференса.

### Пункты решения и действия

1. Модуль `minillm/`, бинарник `we-minillm`, `backend`/`server`/`cli` —
   отв. AI-ассистент — ВЫПОЛНЕНО (PLAN-0128 S0–S2).
2. Загрузка весов с проверкой размера и SHA-256 — отв. AI-ассистент —
   ВЫПОЛНЕНО (PLAN-0128 S2).
3. Интеграция zero-config fallback в `we` (`run.go`, `tui.go`) — отв.
   AI-ассистент — ВЫПОЛНЕНО (PLAN-0128 S3); тесты интеграции —
   ВЫПОЛНЕНО (QA-0127/0128/0129).
4. Документы подпроекта (IDEA, SPEC, RS-0001, ADR-0095, PLAN-0128), QA-0127,
   `D-311` — отв. AI-ассистент — ВЫПОЛНЕНО (2026-12-30).
5. Живой прогон генерации на скачанных весах — отв. Автор/AI-ассистент —
   ВЫПОЛНЕНО (QA-0128, QA-0129, QA-0130 — живой прогон на локальных весах
   0.6B; загрузка 1.7B/4B не выполнялась — SKIP).

## 3a. Возражения/особое мнение

- Нет. Ограничение Linux-only принято как факт upstream-движка; при
  потребности в Windows-сборке — новое решение (отдельный backend или
  внешний сервер).

## 4. Последствия

4.1. Положительные:
- `we` получает zero-config локальную модель без ключей и без CGO;
- `minillm/` изолирован: его зависимости не попадают в корневой `go.mod` и
  не ломают Windows-сборку `we`;
- единый loopback-контракт: пробы, сервер и запуск ограничены loopback;
- модель и движок с открытыми лицензиями (Apache-2.0 / MIT).

4.2. Отрицательные и риски:
- Linux-only бинарник `we-minillm`; на Windows доступны только внешние
  источники (Ollama/llama.cpp);
- одна модель, один слот генерации, без tool-calls;
- качество и скорость 0.6B-модели ограничены;
- зависимость от одного внешнего движка и зеркала весов;
- новый внешний модуль и новый бинарник расширяют матрицу сборки.

4.3. Совместимость и миграция: `WE_LOCAL_LLM=off` возвращает прежнее
поведение; настроенные `models.yaml` имеют приоритет, fallback не
срабатывает. Откат — не собирать `we-minillm` и/или выставить
`WE_LOCAL_LLM=off`; корневой `we` при этом не меняется.

4.4. Безопасность: новых секретов нет; входы HTTP API недоверенные и
ограничены размерами; сервер недоступен вне loopback; загрузка — только
HTTPS с проверкой целостности.

## 4a. Архитектурные представления (ISO/IEC/IEEE 42010)

* **Логическое.** `we` (`internal/cmd/local_llm.go`) — discovery и запуск;
  `we-minillm` (`internal/cli` → `internal/modelinfo`/`backend`/`server`) —
  загрузка весов и обслуживание; `backend.Backend` — контракт генерации,
  `GolemBackend` — реализация на `golem`.

  | Компонент | Обязанность | Зависит от |
  |---|---|---|
  | `internal/cmd/local_llm.go` | discovery, регистрация провайдера `local`, жизненный цикл дочернего процесса | `internal/config`, `internal/llm` |
  | `minillm/internal/cli` | команды `serve`/`download`/`version`/`help`, разбор флагов, коды возврата | `backend`, `server`, `modelinfo` |
  | `minillm/internal/modelinfo` | дескриптор модели (ID, файл, URL, размер, SHA-256, контекст, лицензия) | — |
  | `minillm/backend` | контракт `Backend`; `GolemBackend` (GGUF, шаблон чата, сэмплирование) | `golem/engine`, `golem/chat`, `golem/sample` |
  | `minillm/server` | OpenAI-совместимый HTTP API, один слот генерации, лимиты, конверт ошибок | `backend` |

* **Процессное.** `we` → проба Ollama → проба llama.cpp → `exec` `we-minillm
  serve -addr 127.0.0.1:0 -model <путь>` → чтение строки `listening on` (до
  30 с) → регистрация `local` → запросы `we` к `/v1/chat/completions` →
  слот генерации → поток/ответ; при выходе `we` — `Kill` + `Wait`.
* **Данные.** Веса: `~/.we/models/Qwen3-0.6B-Q4_K_M.gguf` (396 705 472
  байта, SHA-256 из `modelinfo`), временный файл `*.part` в том же каталоге;
  конфигурация `models.yaml` не изменяется — провайдер `local` живёт только
  в памяти процесса `we`.
* **Развёртывание.** Один узел: `we` и (опционально) `we-minillm` рядом
  (`bin/`) или в `PATH`; сеть — только loopback (`127.0.0.1`); внешняя сеть
  нужна единожды — при `we-minillm download` (HTTPS).

## 5. Влияние и риск

5.1. Потребители: пользователь `we` (zero-config локальная модель),
скрипты/клиенты OpenAI-совместимого API (через `we-minillm serve`),
пакетная сборка (`make build-minillm`, `make test-minillm`,
`pre-release-check`).

5.2. Остаточные риски и компенсации:
- Linux-only — компенсация: внешние источники (Ollama/llama.cpp) на всех
  платформах; `WE_LOCAL_LLM` управляет выбором;
- падение `we-minillm` — `we` не получает локальную модель и ведёт себя
  как при пустой конфигурации; дочерний процесс убивается при выходе;
- большое тело запроса/диалога — лимиты 4 МиБ/1 МиБ и 413/400;
- несовпадение весов — SHA-256 и размер проверяются до публикации;
- зависимость от внешнего движка — контракт `backend.Backend` изолирует
  замену.

## 6. Пересмотр

При появлении потребности в Windows/macOS-сборке, смене модели или
движка, изменении контракта HTTP API `we-minillm` или порядка discovery,
при инциденте безопасности — не позднее 2027-03-30.

## 7. Ссылки

- `minillm/IDEA.md`
- `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-001..082`, `INV-MINILLM-001..004`,
  `AC-MINILLM-01..14`)
- [RS-0001](../research/0001.local-minillm-feasibility.md)
- [ADR-0096](0096-minillm-runtime-pseudo-model.md),
  [ADR-0097](0097-minillm-compact-profile-and-model-catalog.md)
- [PLAN-0128](../plans/0128.plan-minillm.md)
- [QA-0127](../../../../doc/ai/qa/0127.minillm-local-llm.md),
  [QA-0128](../../../../doc/ai/qa/0128.minillm-live-and-reuse.md),
  [QA-0129](../../../../doc/ai/qa/0129.minillm-runtime-pseudo-model.md),
  [QA-0130](../../../../doc/ai/qa/0130.minillm-compact-profile-and-catalog.md)
- `D-311`, `D-312`, `D-313`, `D-314`, `D-02`, `D-07`, `D-10`
- `pkg/EXTERNAL.md`

## 7a. Исполнение

- Код и интеграция — `minillm/{backend,cmd,internal,server}/*`,
  `internal/cmd/{local_llm.go,run.go,tui.go}` — 2026-12-30 (см. PLAN-0128).
- Проверки — [QA-0127](../../../../doc/ai/qa/0127.minillm-local-llm.md) —
  2026-12-30 (сборка, `go vet`, отказ не-loopback, падение
  `GOOS=windows`, тест интеграции `we`; живая генерация — SKIP).

## Раунды ревью

| Раунд | Дата | Что изменилось | Что **не** менялось |
|---|---|---|---|
| 1 | 2026-12-30 | Первичная запись решения по фактам RS-0001 и прогонам QA-0127 | — |

Правило: у повторного ревью видно, что осталось прежним — иначе
обсуждение ходит по кругу (`PR-12`).
