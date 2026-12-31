---
id: models
title: Модели, провайдеры и стоимость
summary: Подключение облачных и локальных моделей, ключи, цены, энергия, прокси
tags: [модели, провайдеры, llm, стоимость, энергия, прокси, ключи]
---

# Модели, провайдеры и стоимость

## Типы API и способы настройки

Поддерживаются `anthropic-messages`, `openai-completions`,
`google-generative-ai`, `ollama` (локальный сервер). Модель задаётся
ссылкой `<провайдер>/<модель>[:thinking]`. Настроить можно тремя способами:

1. **Мастер в TUI:** `/models` — провайдер, API, базовый URL, модель, ключ
   (скрыто), цены и способности, проверка доступности, модель по умолчанию.
2. **Команды CLI:**
   ```bash
   we models provider add local --api openai-completions --base-url http://127.0.0.1:8000/v1
   we models model add local qwen --tools --context-window 128K
   echo "$KEY" | we auth set --provider local --api-key-stdin
   we models default-model local/qwen
   we doctor --probe-local
   ```
3. **Файлы:** провайдер и модель — в `~/.we/models.yaml`, ключ — в
   `~/.we/auth.yaml` (0600) или переменная окружения (`OPENAI_API_KEY`,
   `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`).

## Модель по умолчанию и thinking

- `we models default-model <ссылка>`; селекторы `last`, `default`, `auto`.
- `WE_PROVIDER` и `WE_MODEL` переопределяют выбор; `WE_BASE_URL` — адрес.
- Уровень thinking: `/thinking <level>` или суффикс ссылки `:thinking`;
  допустимые уровни — `off`, `minimal`, `low`, `medium`, `high`, `max`.
- В сессии `/model` переключает только активную модель, не меняя
  `default-model`.

## Стоимость, энергия и калибровка

- Тарифы модели: `input-cost`, `output-cost`, `cache-*`, `currency`;
  задаются `we models model edit` или мастером.
- Энергия локальных моделей: `power-watts`, `energy-price-kwh`,
  `energy-j-per-token`; `we models calibrate` измеряет Дж/токен.
- Футер показывает `used% / total` контекста, стоимость и токены сессии.

## Прокси и TLS

- HTTP/SOCKS5 прокси: глобально `http-proxy`, у провайдера
  `providers.<имя>.proxy`, у модели `providers.<имя>.models.<модель>.proxy`;
  приоритет — модель > провайдер > глобально. Формат
  `http://[user:pass@]host[:port]` (порт по умолчанию 3128) или
  `socks5://...` (порт 1080).
- Для шлюза с самоподписанным сертификатом — явный opt-in `tls-insecure`
  у провайдера или модели (по умолчанию false); предупреждение в логе и
  `we doctor`.

## Локальная модель без настройки

Если в `~/.we/models.yaml` не настроено ни одной модели, `we` подбирает
локальный LLM на loopback:

1. Ollama — опрос `GET /api/tags` по `WE_OLLAMA_URL` (по умолчанию
   `http://127.0.0.1:11434`).
2. OpenAI-совместимый сервер (llama.cpp) — опрос `GET /v1/models` по
   `WE_LLAMACPP_URL` (по умолчанию `http://127.0.0.1:8080/v1`).
3. Уже запущенный `we-minillm` — опрос `GET /v1/models` по
   `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`); сервер с
   `owned_by: we-minillm` используется повторно как runtime-псевдомодель
   `we/minillm`, второй процесс не запускается.
4. `we-minillm serve` — запускается как дочерний процесс, только если
   `we-minillm` ещё не запущен, найден исполняемый файл `we-minillm`
   (`WE_MINILLM_BIN`, рядом с `we` или в `PATH`) и веса
   `WE_MINILLM_MODEL` или самый свежий каталоговый `*.gguf` в
   `<agentDir>/models` / `~/.we/models` (`Qwen3-0.6B-Q4_K_M.gguf`,
   `Qwen3-1.7B-Q4_K_M.gguf`, `Qwen3-4B-Q4_K_M.gguf`).

Режим задаёт `WE_LOCAL_LLM`: `auto` (по умолчанию), `off` (отключить
автоматический fallback), `ollama`, `llamacpp`, `minillm`. Опросам
доступны только loopback-адреса. Источник `we-minillm` даёт
runtime-псевдомодель `we/minillm` (пустой `default-model` заполняется
`we/minillm`); Ollama и llama.cpp дают провайдер `local/<модель>`.

### Явный выбор `we/minillm`

Runtime-псевдомодель `we/minillm` (провайдер `we`, API
`openai-completions`, контекст 16384 по умолчанию) живёт только в памяти
процесса: она не пишется в `models.yaml` и не попадает в `/model`,
`/models` и `we models list`; имя провайдера `we` в `models.yaml`
зарезервировано. Псевдомодель резолвится только при доступном
`we-minillm` (запущенном или запускаемом из исполняемого файла и весов).

```bash
we minillm               # статус доступности we/minillm (код 0/1)
we run --minillm "..."   # явно выбрать we/minillm
we tui --minillm         # явно выбрать we/minillm в TUI
we run --minillm --minillm-full --minillm-context 16384 "..."
```

- `/minillm [on|status|off] [-c N|--context N] [--full]` в TUI: `on` (или
  без аргументов) включает `we/minillm` в текущей сессии, `status`
  показывает доступность без запуска процесса, `off` возвращает
  настроенную модель; `models.yaml` и `last-model` не изменяются.
- Компактный профиль по умолчанию: для `we/minillm` не отправляются
  `AGENTS.md`/`CLAUDE.md`, каталог навыков и схемы инструментов; вместо них
  в промпт входит краткая двуязычная справка о `we` с командами настройки
  облачной модели и `we handbook`; полный профиль — `--full` или
  `--minillm-full`; окно контекста — `-c N` / `--minillm-context N`
  (512..32768, по умолчанию 16384).
- Загрузка только с согласия: `/minillm` без весов и первый запуск
  `we tui` при пустом `models.yaml` спрашивают `y/N` (y — модель по
  умолчанию, 2/3 — `qwen3-1.7b`/`qwen3-4b, n — отказ); `we run` веса не
  скачивает.
- `WE_LOCAL_LLM=off` отключает только автоматический fallback: явные
  `/minillm`, `we minillm` и `--minillm` работают.
- `we-minillm` принимает `minillm` как алиас модели
  (`/v1/chat/completions`, `/v1/models/minillm`); `/v1/models` содержит
  `context_window`.
- `make install` собирает и устанавливает `we-minillm` рядом с `we`
  (`make uninstall` удаляет, только Linux).

```bash
make build-minillm                  # bin/we-minillm (отдельный модуль, только Linux)
we-minillm models                   # каталог: qwen3-0.6b, qwen3-1.7b, qwen3-4b
we-minillm download                 # веса Qwen3-0.6B Q4_K_M (Apache-2.0) в ~/.we/models
we-minillm download -model qwen3-1.7b
we-minillm serve                    # OpenAI-совместимый API на 127.0.0.1, контекст 16384
```

`we-minillm download` печатает URL источника, размер, SHA-256 и путь
назначения; при сбое — ту же информацию и подсказку ручной загрузки
(`curl`/`wget`, при необходимости через прокси, проверка `sha256sum`).

## Локальные модели и диагностика

- Ollama: `we models provider add local --api ollama --base-url http://127.0.0.1:11434`.
- OpenAI-совместимый сервер (llama.cpp, vLLM): `--api openai-completions` и
  базовый URL с `/v1`.
- Проверки: `we models list`, `we models list --json`, `we doctor`,
  `we doctor --probe-local`, `we doctor --probe-api`.
- Ошибки авторизации/доступа не содержат секретов; ключи не печатаются.
