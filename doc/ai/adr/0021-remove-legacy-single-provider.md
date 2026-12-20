# ADR-0021: Удаление legacy single-provider полей `provider`/`model`/`base-url`

| Поле | Значение |
|---|---|
| Номер | ADR-0021 |
| Файл | `doc/ai/adr/0021-remove-legacy-single-provider.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО |
| Решение | `D-96` |
| Область | `internal/config`, `internal/cmd`, `internal/tui`, SPEC, руководства |
| Заменяет | часть ADR-0008 и ADR-0012 (хранение fallback и legacy-поля) |
| Заменён | — |
| Основание | указание Автора 2026-12-20: «legacy single-provider выпиливай из кода и всех models.yaml. Это замусоривание кода и конфигов» |
| Согласовано | Автор |

## 1. Контекст

1.1. В `config.yaml`/`models.yaml` долгое время сохранялись
top-level-поля `provider`, `model`, `base-url` — наследие
single-provider-эпохи. После перехода на `providers`/`default-model` они
дублировали данные (`provider`/`model` = части `default-model`,
`base-url` = `providers.<p>.base-url`), засоряли пользовательские
`models.yaml` и требовали ветвей в `Save`/`Load`/`Normalize`/`Resolve`/
`applyEnv`/CLI/TUI.

1.2. `models.yaml` пользователя содержит `providers`, `default-model`,
`last-model`; legacy-поля там только дублируют их.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Удалить legacy single-provider поля из схемы/кода/конфигов; fallback селекторов хранить в `default-ref` | чистая схема и код, нет скрытых дублей; `default-model: last/default/auto` сохраняет явный fallback | одно новое необязательное поле `default-ref` (пишется только при активном селекторе) |
| B. Оставить поля как deprecated и писать только при миграции | совместимость старых файлов | дубли и ветви кода остаются («замусоривание») |
| C. Хранить fallback селекторов только в памяти | минимум полей | не переживает перезапуск, `last`/`default` теряют fallback |

Выбран A по указанию Автора.

## 3. Решение

- Из `Config` и `ModelsFile` удалены `Provider`, `Model`, `BaseURL`.
- В `models.yaml`/`ModelsFile` добавлен `default-ref`: явная ссылка
  `provider/model[:thinking]`, используемая как fallback при `default-model:
  last|default|auto`; при явном `default-model` поле пустое. `SetDefaultModel`
  при установке селектора сохраняет текущую явную ссылку в `DefaultRef`,
  при установке явной ссылки очищает `DefaultRef`.
- `Resolve`: убраны fallback на legacy-поля; селектор `last` берёт
  `last-model`, затем `default-ref`; `default` — `default-ref`; `auto` —
  первая настроенная модель.
- `ListProviders`/`ListModels` показывают настроенные `providers` (плюс
  эфемерный провайдер, названный по типу API, если `default-model`
  указывает на него и он не настроен — для flag/env-only запуска).
- `WE_PROVIDER`/`WE_MODEL` переопределяют `default-model` (разбор явной
  ссылки), `WE_BASE_URL` применяется runtime-override'ом
  (`envBaseURL`, не пишется в файлы).
- `config get/default-model`, `config unset default-model/default-ref`
  работают с новой схемой; `config get provider|base-url` удалены.
- Legacy-ключи в старых `config.yaml`/`models.yaml` теперь неизвестны
  (`checkUnknownKeys`: warning, в strict — ошибка) и не пишутся при
  сохранении; `stripModelKeys` по-прежнему переносит модельные ключи из
  `config.yaml` в `models.yaml`.
- Реальные `~/.we/models.yaml` очищены от legacy-полей и комментариев.

## 4. Последствия

- Нормативно: `SPEC-B` §2.0a/2.1, `SPEC.md` (`REQ-CFG-012`,
  `REQ-CFG-015`), `SPEC-D` §6, `SPEC/TRACE*.tsv`; `D-96`.
- Код: `internal/config/{config,models,service,split,unknown}.go`,
  `internal/cmd/{run,config_kv,help}.go`, `internal/tui/command_registry.go`,
  `internal/config/docs_gen.go`; тесты `config_test.go`, `models_test.go`,
  `default_model_test.go`, `setup_test.go`, `components_test.go`.
- Документация: руководство RU/EN; реестр ADR.
- Старые конфигурации только с `provider`/`model`/`base-url` не
  поддерживаются автоматически: нужен `providers` + `default-model`
  (мастер или `we config provider/model add`). Это осознанное решение
  Автора (`D-96`).

## 4a. Архитектурные представления

- Логическое: `Config`/`ModelsFile` (`providers`, `default-model`,
  `default-ref`, `last-model`) → `Resolve` → CLI/TUI/субагенты.
- Процессное: мастер/`config model default` → `SetDefaultModel` →
  `default-model`/`default-ref`/`last-model` в `models.yaml`.
- Данные: `~/.we/models.yaml` без `provider`/`model`/`base-url`;
  `config.yaml` без модельных ключей.
- Развёртывание: без новых зависимостей; формат YAML/JSON не меняется.

## 5. Риск и пересмотр

Риск: пользователи старых конфигов получат warning/ошибку и должны
перейти на `providers`/`default-model` (либо использовать мастер);
`default-ref` отсутствует в старых файлах, но при явном `default-model`
он не нужен. Пересмотр — при появлении внешнего каталога/импорта старых
конфигураций.

## 6. Ссылки

`doc/SPEC/SPEC-B-data-model.md` §2.0a/2.1,
`doc/SPEC/SPEC.md` (`REQ-CFG-012`, `REQ-CFG-015`),
`doc/SPEC/SPEC-D-interfaces.md` §6, `doc/ai/adr/0008-multi-provider-models.md`,
`doc/ai/adr/0012-default-model-selectors.md`,
`doc/ai/quality/DECISIONS.md` (`D-96`).
