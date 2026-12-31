# ADR-0096: Runtime-псевдомодель `we/minillm`, команды `/minillm`, `we minillm` и флаги `--minillm`

| Поле | Значение |
|---|---|
| Номер | ADR-0096 |
| Файл | `minillm/doc/ai/adr/0096-minillm-runtime-pseudo-model.md` |
| Дата | 2026-12-30 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (реализовано, PLAN-0128) |
| Решение | `D-313` (ПРИНЯТО; см. `doc/ai/quality/DECISIONS.md`) |
| Область | подпроект `minillm` и корневой `we`: `internal/config` (`RuntimeProviders`), `internal/localllm`, `internal/cmd` (`we minillm`, `--minillm`, `we-minillm`), `internal/tui` (`/minillm`), `minillm/server`, `Makefile` |
| Заменяет | — |
| Заменён | — |
| Основание | Запрос Автора 2026-12-30: локальная мини-LLM должна быть явно доступна как `we/minillm` в CLI и TUI без записи в `models.yaml` и без загрязнения списка моделей; [ADR-0095](0095-minillm-local-llm.md), [PLAN-0128](../plans/0128.plan-minillm.md) |
| Согласовано | Автор (указание 2026-12-30); ревью — по регламенту проекта |

## 1. Контекст

1.1. По ADR-0095 и `D-311`/`D-312` `we-minillm` подключается как
zero-config fallback: при пустом `models.yaml` `we` находит или запускает
`we-minillm` и регистрирует провайдер `local` с моделью
`local/<модель>`. Пользователь не может (а) явно выбрать локальную
мини-LLM при настроенных других моделях, (б) увидеть, доступна ли она,
(в) выключить/включить её в текущей сессии TUI без правки `models.yaml`.

1.2. Регистрация провайдера `local` для `we-minillm` конфликтует с
пользовательским провайдером `local` (Ollama/llama.cpp) и затрудняет
отличие источника «мини-LLM `we`» от произвольного локального сервера.
Запись `we-minillm` в `models.yaml` недопустима: это runtime-сервис, а не
файловый провайдер (порт, доступность, жизненный цикл процесса).

1.3. Ограничения: `we/minillm` не должен появляться в списках
настроенных моделей (`/model`, `/models`, `we models list`) и не должен
ломать `models.yaml` (валидация, round-trip, комментарии); секреты не
нужны (loopback); `we` под Windows не должен зависеть от `we-minillm`.

## 1a. Факты и источники

| # | Факт | Источник | Дата сверки | Уверенность |
|---|---|---|---|---|
| 1 | Zero-config fallback регистрирует провайдер `local` с моделью `local/<модель>` и заполняет пустой `default-model` | `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-040`, `REQ-MINILLM-045`), `internal/cmd/local_llm.go` (до правки) | 2026-12-30 | высокая |
| 2 | `we-minillm` отдаёт `/v1/models` с `owned_by: we-minillm` и `/v1/chat/completions` с проверкой `model` | `minillm/server/server.go`, `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-030`, `REQ-MINILLM-031`) | 2026-12-30 | высокая |
| 3 | Уже запущенный `we-minillm` обнаруживается по `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`) и переиспользуется без остановки | `minillm/doc/SPEC/SPEC.md` (`REQ-MINILLM-048`), `internal/cmd/local_llm.go` (`probeMinillm`) | 2026-12-30 | высокая |
| 4 | Плоские CLI-апплеты `say-*`/`voice-*` — существующий образец «одна команда верхнего уровня» | `doc/SPEC/SPEC-W-command-map.md` (`W-TREE-CLI`), `internal/cmd/{say.go,voice.go}` | 2026-12-30 | высокая |
| 5 | Конфигурация `config.Config` — значение, сохраняемое в `models.yaml`; runtime-поля с тегами `yaml:"-"` не сериализуются | `internal/config/config.go` (`RuntimeProviders`) | 2026-12-30 | высокая |
| 6 | `make install` до правки устанавливал `we` и `redact`, но не `we-minillm` | `Makefile` (`install`, `uninstall`, до правки) | 2026-12-30 | высокая |

## 2. Альтернативы

2.1. **Пункт меню `we/minillm` в `/model` и `/models`.** Плюсы: виден в
существующем выборе. Минусы: загрязняет список настроенных моделей,
требует исключений в сериализации/валидации `models.yaml`, путает
пользователя при выборе модели в `/models` (редактирование файла).
Отклонено.

2.2. **`we/minillm` только как переменная окружения/автоматический
fallback.** Плюсы: минимальный код. Минусы: при настроенных моделях
локальную мини-LLM нельзя выбрать без удаления настроек; нет статуса
доступности; нет явного переключения в сессии TUI. Отклонено.

2.3. **Новый провайдер `minillm`, сохраняемый в `models.yaml`.**
Плюсы: обычный файловый провайдер. Минусы: требует ручной настройки
(путь к бинарнику/весам, порт, жизненный цикл), ломает zero-config и
round-trip `models.yaml`, ведёт к записи runtime-состояния в файл.
Отклонено.

2.4. **Runtime-only псевдомодель `we/minillm` + `/minillm` + `we minillm`
+ `--minillm`.** Плюсы: одна каноническая ссылка `we/minillm`; только в
памяти (`config.RuntimeProviders`), вне `models.yaml` и списков моделей;
явный выбор в TUI и CLI; статус доступности; согласовано с `D-312`
(уже запущенный сервер переиспользуется). Минусы: нужно исключить `we` из
пользовательских провайдеров (зарезервированное имя) и поддержать
runtime-провайдер в резолвере/`MissingSetup`/субагентах. **Выбрано.**

2.5. **Оставить как есть.** Плюсы: нулевая стоимость. Минусы: не решает
задачу Автора. Отклонено.

## 3. Решение

3.1. **Runtime-провайдер `we` с единственной моделью `minillm`.** Поля:
провайдер `we`, модель `minillm`, API `openai-completions`, `baseURL` =
loopback `WE_MINILLM_URL` (по умолчанию `http://127.0.0.1:11435`) + `/v1`,
контекст 8192, `tools: false`. Хранится только в памяти процесса
(`config.RuntimeProviders`), не сериализуется в `models.yaml`, не входит в
`ListModels`/`/model`/`/models`/`we models list`, не проверяется как
файловый провайдер. Имя провайдера `we` зарезервировано: `providers.we` в
`models.yaml` — ошибка валидации. Провайдер регистрируется только при
доступном `we-minillm`. Разрешение ссылки и `MissingSetup` учитывают
runtime-провайдер; субагенты и перечитывание конфигурации (`/config
reload`, между ходами) сохраняют его, пока модель активна.

3.2. **Доступность.** `we-minillm` доступен, если он уже запущен (проба
`GET <WE_MINILLM_URL>/v1/models`, `owned_by: we-minillm`) или запускаем
(бинарник в `WE_MINILLM_BIN`/рядом с `we`/`PATH` и веса в
`WE_MINILLM_MODEL`/`<agentDir>/models/Qwen3-0.6B-Q4_K_M.gguf`/`~/.we/models/Qwen3-0.6B-Q4_K_M.gguf`).
Логика discovery/пробы/запуска/регистрации вынесена в пакет
`internal/localllm`; `internal/cmd/local_llm.go` — тонкая обёртка.

3.3. **TUI `/minillm [on|status|off]`** (категория Models/settings): без
аргументов/`on` — обеспечить доступность (проба или запуск `we-minillm
serve`), зарегистрировать runtime-провайдер в конфигурации сессии,
переключить активную модель сессии на `we/minillm` и выдать событие
`model_select`; ошибка — `error: minillm unavailable: <причина>` без
смены модели. `status` — отчёт без запуска. `off` — возврат к
настроенной по умолчанию модели (`error: no configured default model to
switch to (use /model <ref>)`, если её нет). Неизвестные аргументы —
`error: usage: /minillm [on|status|off]`; нет контроллера — `error:
minillm is not available in this session`. Команда не пишет `models.yaml`
и `last-model`.

3.4. **CLI.** `we minillm [status]` — плоский апплет: статус доступности
`we/minillm` и `we-minillm`, код 0 — доступно (запущено или запускаемо),
1 — недоступно, 2 — ошибка использования; `-h`/`--help`. Флаги
`we run --minillm` и `we tui --minillm` явно выбирают `we/minillm`
независимо от `models.yaml`; при недоступности — stderr
`we run: we/minillm is not available: <причина>` (или `we tui: ...`) и код
2; явный выбор пропускает zero-config fallback и не пишет `last-model`.

3.5. **Алиас модели `minillm`.** `we-minillm` принимает `minillm` как
алиас обслуживаемой модели в `POST /v1/chat/completions` и `GET
/v1/models/minillm`; прочие неизвестные идентификаторы — 404
`model_not_found`.

3.6. **`WE_LOCAL_LLM=off`.** Отключает только автоматический zero-config
fallback; явные `/minillm`, `we minillm` и `--minillm` остаются
доступными.

3.7. **Zero-config fallback.** При выборе источника `we-minillm`
(запущенного или порождённого) регистрируется `we/minillm` (а не
`local/<модель>`), пустой `default-model` заполняется `we/minillm`;
Ollama/llama.cpp по-прежнему дают провайдер `local/<модель>`; настроенный
`local` подавляет fallback.

3.8. **Жизненный цикл.** Порождённый дочерний `we-minillm` завершается
вместе с `we`; уже работающий — переиспользуется и не останавливается;
`we run --preview-request --minillm` процесс не порождает.

3.9. **Установка.** `make install` включает `build-minillm` и ставит
`bin/we-minillm` в `$(BINDIR)/we-minillm`; `make uninstall` его удаляет.
`we-minillm` не входит в Windows-цели кросс-сборки.

3.10. **Не входит:** запись `we/minillm` в `models.yaml`, пункт в
`/model`/`/models`, выбор другой модели/порта через `models.yaml`,
секреты/авторизация, Windows-сборка `we-minillm`, управление несколькими
экземплярами и версиями весов.

### Пункты решения и действия

1. `internal/config`: `RuntimeProviders`, резерв `we`, резолв и
   `MissingSetup` — отв. AI-ассистент — ВЫПОЛНЕНО (PLAN-0128 S8).
2. `internal/localllm`: discovery, проба, запуск, регистрация runtime-
   провайдера; `internal/cmd/local_llm.go` — обёртка — отв.
   AI-ассистент — ВЫПОЛНЕНО (S8).
3. TUI `/minillm [on|status|off]` — отв. AI-ассистент — ВЫПОЛНЕНО (S8).
4. CLI `we minillm [status]`, флаги `--minillm` (`run`/`tui`) — отв.
   AI-ассистент — ВЫПОЛНЕНО (S8).
5. `we-minillm` — алиас модели `minillm` в API — отв. AI-ассистент —
   ВЫПОЛНЕНО (S8).
6. `Makefile` `install`/`uninstall` для `we-minillm` — отв. AI-ассистент —
   ВЫПОЛНЕНО (S9).
7. SPEC `REQ-MINILLM-070..078`/`AC-MINILLM-09/10`, ADR-0096, `D-313`,
   PLAN-0128 S8–S9, handbook/manual/man RU+EN — отв. AI-ассистент —
   ВЫПОЛНЕНО (S9); протокол [QA-0129](../../../../doc/ai/qa/0129.minillm-runtime-pseudo-model.md)
   проведён (ПРОВЕДЁН, PASS; реальный `make install` — SKIP, нужен root).

## 3a. Возражения/особое мнение

- Нет. Зарезервированное имя провайдера `we` принято как следствие
  выбора канонической ссылки `we/minillm`.

## 4. Последствия

4.1. Положительные:
- `we/minillm` можно выбрать явно в TUI и CLI при любых настройках
  `models.yaml`; `models.yaml` и списки моделей не загрязняются;
- статус доступности виден через `/minillm status` и `we minillm status`;
- уже запущенный `we-minillm` переиспользуется, порождённый — завершается;
- `make install` доставляет `we-minillm` вместе с `we`.

4.2. Отрицательные и риски:
- зарезервированное имя провайдера `we` (пользовательский `providers.we`
  теперь ошибка валидации);
- runtime-провайдер требуется учитывать в резолвере, `MissingSetup`,
  сериализации и субагентах — расширяет поверхность тестирования;
- `WE_LOCAL_LLM=off` больше не отключает явный `we/minillm`;
- Linux-only `we-minillm` сохраняется.

4.3. Совместимость и миграция: настроенные `models.yaml` с иными
провайдерами работают без изменений; поведение fallback меняется только
для источника `we-minillm` (`we/minillm` вместо `local/qwen3-0.6b`).
Откат — не использовать `/minillm`/`--minillm`/`we minillm` и/или
`WE_LOCAL_LLM=off`; `models.yaml` не содержит runtime-данных.

4.4. Безопасность: новых секретов нет; `we/minillm` работает только с
loopback `WE_MINILLM_URL` (`INV-MINILLM-001`); runtime-провайдер не
сериализуется и не попадает в файлы; JSON-ошибки — без секретов.

4.5. Архитектурное представление (логическое): `internal/localllm`
(доступность, проба, запуск, регистрация) → `config.RuntimeProviders`
(`we`/`minillm`) → `internal/tui` (`/minillm`), `internal/cmd`
(`we minillm`, `--minillm`), `internal/core`/субагенты (резолв через
конфигурацию сессии); `we-minillm` — отдельный процесс/модуль.

4.6. Проверка: тесты добавляются в том же изменении; результаты проверки
и приёмка — в протоколе [QA-0129](../../../../doc/ai/qa/0129.minillm-runtime-pseudo-model.md)
(ПРОВЕДЁН, PASS; реальный `make install` — SKIP, нужен root).

## 5. Влияние и риск

Потребители: пользователи CLI/TUI `we`, установщик (`make install`),
субагенты и `/config reload`. Остаточный риск — расхождение
документации/реестра TUI с реализацией при последующих правках: контроль
через `make commands-check`, `make command-map-check`, `make doc-ids-check`
и `make handbook-check`. Пересмотр — при изменении контракта
`we/minillm`, HTTP API `we-minillm` или условий fallback, не позднее
2027-03-30.
