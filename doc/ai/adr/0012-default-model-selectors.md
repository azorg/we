# ADR-0012: Селекторы `default-model` (`last`/`default`/`auto`) и `last-model`

| Поле | Значение |
|---|---|
| Номер | ADR-0012 |
| Файл | `doc/ai/adr/0012-default-model-selectors.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (частично заменено ADR-0016 в части встроенной модели по умолчанию) |
| Решение | `D-64` |
| Область | `internal/config`, `internal/cmd`, `internal/tui`, `internal/agent` |
| Заменяет | — |
| Заменён | — |
| Основание | требование Автора `REQ-CFG-012`/`AC-CFG-03`; `SPEC-B` §2.1, `SPEC-C` §7 |
| Согласовано | Автор |

## 1. Контекст

`default-model` ранее поддерживал только явную ссылку
`provider/model[:thinking]`. Требование `REQ-CFG-012` расширяет его
специальными селекторами: `last` (последняя выбранная пользователем модель
с откатом к модели по умолчанию), `default` (явная ссылка по умолчанию или
встроенная модель) и `auto` (первая доступная настроенная модель в
детерминированном порядке). Нужно сохранять последнюю выбранную модель
между запусками и учитывать селектор в CLI/TUI/субагентах, настройках и
мастере.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Хранить селектор в `models.yaml: default-model`, последнюю выбранную — в `models.yaml: last-model`, явную ссылку по умолчанию — в legacy `provider`/`model` | один файл моделей, round-trip yconf, явный fallback, без новых файлов состояния | расширение схемы `models.yaml` на одно поле |
| B. Хранить `last-model` в отдельном файле состояния | не трогает схему | новый файл в `~/.we`, нужно документировать и чистить |
| C. Хранить только в памяти/сессии | минимально | не переживает перезапуск, не закрывает `last` |

## 3. Решение

Выбран A.

- `Config.DefaultModel`/`ModelsFile.DefaultModel` — селектор: явная ссылка
  или `last`/`default`/`auto` (регистр нормализуется, неизвестные значения
  отклоняются с подсказкой).
- `ModelsFile.LastModel` (`last-model`) хранит последнюю выбранную модель;
  `Config.RecordLastModel(dir, ref)` атомарно обновляет `models.yaml`
  (yconf сохраняет комментарии/неизвестные ключи), не создавая
  `config.yaml`.
- Явная ссылка по умолчанию хранится в legacy `provider`/`model`; при
  установке специального селектора `SetDefaultModel` сохраняет её как
  fallback, а `Wizard` с селектором использует добавляемую модель как
  fallback.
- `Resolve("")` разворачивает селектор: `last` → `LastModel` (если
  резолвится) иначе fallback `default`; `default` → явная ссылка/встроенная
  `opencode-go/deepseek-v4.1-flash`; `auto` → первая модель в
  отсортированном порядке провайдеров/моделей (legacy-провайдер при пустой
  карте). `DefaultModelRef()` возвращает конкретную ссылку.
- CLI/TUI: явный `--model`/`--provider` и выбор модели в TUI (`/model`,
  пикер, Ctrl+P, настройки, сессия) записывают `last-model`; `/settings`
  (п. 2) и мастер (`save` = `Y|last|default|auto`, `--default-model`)
  отображают/редактируют селектор; `we config model default`/`config set
  default-model` принимают специальные значения; субагенты резолвят
  селектор через `Config.Resolve`.

## 4. Последствия

`SPEC.md` `REQ-CFG-012`, `SPEC-B` §2.1, `SPEC-C` §7, `SPEC-Q`
`AC-CFG-03`, `TRACE`; `internal/config` (`models.go`, `service.go`,
`config.go`, `split.go`, `docs_gen.go`), `internal/cmd` (`run.go`,
`tui.go`, `config_models.go`, `help.go`), `internal/tui`
(`editor.go`, `commands.go`, `tui.go`), тесты
`internal/config/default_model_test.go`,
`internal/cmd/default_model_test.go`,
`internal/tui/default_model_test.go`; руководство RU/EN, man.

## 4a. Архитектурные представления

- Логическое: конфиг (`default-model`/`last-model`) → `Config.Resolve` →
  CLI/TUI/субагенты; выбор UI → `RecordLastModel`.
- Процессное: `--model`/`/model`/пикер/настройки → валидация → запись
  `models.yaml` → следующий запуск с `default-model: last` берёт
  `last-model`.
- Данные: `models.yaml` (`default-model`, `last-model`, `provider`, `model`,
  `providers`); `config.yaml` не содержит модельных ключей.
- Развёртывание: без новых зависимостей.

## 5. Риск и пересмотр

Риск: неожиданная смена модели при `last`, если `last-model` указывает на
удалённую/недоступную модель — предусмотрен откат к `default`; риск
перезаписи комментариев — yconf `RewriteCommented`; риск гонок при
одновременных запусках — атомарная запись yconf. Пересмотр — при
добавлении иных источников выбора модели (роутинг `D-50`).

## 6. Ссылки

`doc/SPEC/SPEC.md` (`REQ-CFG-012`), `doc/SPEC/SPEC-B-data-model.md` §2.1,
`doc/SPEC/SPEC-C-domain-rules.md` §7, `doc/SPEC/SPEC-Q-acceptance.md`
(`AC-CFG-03`), `D-20`, `D-64`.
