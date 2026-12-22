# ADR-0018: Инверсия ключа отключения маскирования (`redaction.disable`)

| Поле | Значение |
|---|---|
| Номер | ADR-0018 |
| Файл | `doc/ai/adr/0018-redaction-disable-key.md` |
| Дата | 2026-12-20 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (указание Автора 2026-12-20) |
| Решение | `D-72` |
| Область | `internal/config`, `internal/cmd`, `internal/tui`, SPEC, FAQ, FEATURES, руководство RU/EN |
| Заменяет | — (уточняет ключ отключения из ADR-0010/0017) |
| Заменён | — |
| Основание | требование Автора 2026-12-20; `REQ-SEC-044..047`, `AC-SEC-03` |
| Согласовано | Автор, 2026-12-20 |

## 1. Контекст

1.1. Маскирование чувствительных данных включено по умолчанию
(`D-25`, ADR-0010, `D-71`, ADR-0017). Ключ конфигурации имел вид
`redaction.enabled: true`, поэтому Go-поле `Enabled bool` с нулевым
значением `false` приходилось явно переопределять в `config.Default()`
в `true`. Это противоречит принципу нулевого значения Go и создавало
расхождение между zero-config и явным `Default()`.

1.2. Автор указал инвертировать ключ: `redaction.enabled` →
`redaction.disable`, чтобы нулевое значение `false` означало
включённое по умолчанию маскирование.

## 2. Альтернативы

| Вариант | Плюсы | Минусы/риск |
|---|---|---|
| A. Оставить `redaction.enabled: true` и `Default()` | привычное имя | нулевое значение Go противоположно смыслу; дрейф при копировании структуры/десериализации |
| B. `Enabled *bool` (nil = включено) | явное имя | указатель, nil-проверки в CLI/TUI/валидации, лишняя сложность |
| C. `Disable bool` (`redaction.disable`, default `false`) (выбран) | нулевое значение Go = маскирование включено; простая схема и сериализация | миграция существующего ключа; обратная совместимость имени не сохраняется |

## 3. Решение

3.1. `RedactionConfig.Disable bool` с тегами `yaml:"disable"`,
`json:"disable"`; `config.Default()` не задаёт поле явно. Эффективное
состояние маскирования — `!cfg.Redaction.Disable`.

3.2. Ключ конфигурации/CLI — `redaction.disable` (`true` — отключить
маскирование, `false` по умолчанию — включено). `we redaction on|off` и
`/redaction on|off` записывают `Disable = !enabled`. `we config unset
redaction.disable` сбрасывает поле в `false`.

3.3. Проектный слой `.we/config.yaml` может только сужать
пользовательские настройки: маскирование остаётся отключённым, только
если его отключили и пользователь, и проект (`current.Disable &&
project.Disable`); проект не может отключить маскирование,
включённое пользователем.

3.4. Публичные диагностические поля `enabled` (`redaction status
--json`, `doctor`, `diag`) по-прежнему сообщают эффективное состояние
маскирования (`!Disable`). Предупреждение и запись в аудит при
отключении сохраняются.

3.5. Старый ключ `redaction.enabled` удаляется из схемы (версия 0.0.1
не выпущена); в strict-режиме он считается неизвестным ключом.

## 4. Последствия

- Код: `internal/config` (`RedactionConfig.Disable`, `narrowerRedaction`,
  unknown keys, сгенерированные комментарии), `internal/cmd`
  (`config_kv`, `redaction`, `doctor`, `diag`, `run`),
  `internal/tui` (`/redaction`, live options).
- SPEC: `SPEC-B` §2, `SPEC-D` §2.4b, `SPEC-C` §4.0a, `SPEC-F`
  `REQ-SEC-044/046`.
- Документация: `FAQ.md`, `FEATURES.md`, `doc/manual/manual.ru.md`,
  `doc/manual/manual.en.md`, справка CLI.
- Тесты: default `disable=false`, round-trip `redaction.disable`,
  предупреждение при `true`, запрет проектного отключения, отклонение
  старого ключа.
- Безопасность: поведение по умолчанию (маскирование включено) не
  меняется; отключение по-прежнему явное, с предупреждением и аудитом.

## 4a. Архитектурные представления

- Логическое: `Config.Redaction.Disable` → `!Disable` → `redact.Options.
  Enabled` → движок маскирования.
- Процессное: загрузка YAML/JSON → `RedactionConfig` → CLI/TUI/config
  service; проектный overlay сужает только в сторону включения.
- Данные: `redaction.disable` (bool, default `false`) в `config.yaml`/
  JSON; vault и формат подстановок не меняются.
- Развёртывание: без новых зависимостей; zero-config даёт включённое
  маскирование без явного значения в `Default()`.

## 5. Риск и пересмотр

Риск: старые конфигурации с `redaction.enabled` получат предупреждение
или ошибку strict-режима — приемлемо для невыпущенной 0.0.1; при
необходимости миграция будет отдельным решением. Пересмотр — при
появлении внешних потребителей схемы конфигурации.

## 6. Ссылки

`doc/ai/adr/0010-sensitive-data-masking.md`,
`doc/ai/adr/0017-sensitive-masking-markers.md`,
`doc/SPEC/SPEC-B-data-model.md`, `doc/SPEC/SPEC-D-interfaces.md`,
`doc/SPEC/SPEC-F-security.md`, `doc/ai/quality/DECISIONS.md` (`D-72`).
