# Спецификация подпроекта `minillm`

| Поле | Значение |
|---|---|
| Файл | `minillm/doc/SPEC/README.md` |
| Проект | `minillm` (подпроект We Extend) |
| Версия | 0.0.3 |
| Дата | 2026-12-31 |
| Статус | ACTIVE (базовое ядро, runtime-псевдомодель и компактный профиль реализованы, PLAN-0128) |

## Состав

| Путь | Назначение |
|---|---|
| `minillm/doc/SPEC/SPEC.md` | нормативное ядро подпроекта: модель и целостность загрузки, loopback и API `we-minillm`, слот генерации и лимиты, интеграция в `we`, жизненный цикл процесса, наблюдаемость, платформа, безопасность, runtime-псевдомодель `we/minillm` (§8), приёмка |

## Правила

1. Требования подпроекта имеют идентификаторы `REQ-MINILLM-*`, инварианты
   `INV-MINILLM-*`, критерии приёмки `AC-MINILLM-*`. Они не заменяют
   требования корневого `doc/SPEC/` для `we`.
2. Нормативные документы подпроекта — на русском; сообщения CLI, справка,
   флаги, имена переменных окружения и JSON-поля — на английском.
3. IDEA (`minillm/IDEA.md`) информативная; при расхождении действует этот
   SPEC.
4. Изменения поведения начинаются с требования; архитектурные решения —
   ADR-0095, ADR-0096, ADR-0097 и последующие ADR.

## Ссылки

- `minillm/IDEA.md`
- [RS-0001](../ai/research/0001.local-minillm-feasibility.md)
- [ADR-0095](../ai/adr/0095-minillm-local-llm.md)
- [ADR-0096](../ai/adr/0096-minillm-runtime-pseudo-model.md)
- [ADR-0097](../ai/adr/0097-minillm-compact-profile-and-model-catalog.md)
- [PLAN-0128](../ai/plans/0128.plan-minillm.md)
- [QA-0127](../../../doc/ai/qa/0127.minillm-local-llm.md)
- [QA-0129](../../../../doc/ai/qa/0129.minillm-runtime-pseudo-model.md) — протокол проверки runtime-псевдомодели `we/minillm`
- [QA-0130](../../../../doc/ai/qa/0130.minillm-compact-profile-and-catalog.md) — протокол проверки компактного профиля, каталога моделей и загрузки с согласия
