# ADR-0049: Guard «изобретённых» surrogate-значений в изменяющих инструментах

| Поле | Значение |
|---|---|
| Номер | ADR-0049 |
| Файл | `doc/ai/adr/0049-surrogate-guard.md` |
| Дата | 2026-12-22 |
| Автор | AI-ассистент |
| Статус | ПРИНЯТО (решение Автора 2026-12-22: «Давай сделаем как рекомендуешь ты») |
| Решение | `D-162` |
| Область | `pkg/redact` (`UnresolvedSurrogates`, `Options.SurrogateGuard`), `internal/core` (`surrogate_guard.go`, `agent.go`), `internal/config` (`redaction.surrogate-guard`), SPEC-F/D/W, руководство, FAQ/FEATURES |
| Основание | открытый вопрос 4.4 плана `0098`; исследование `0023` §7; BUG `0083`; обсуждение вариантов A–E и рекомендация от 2026-12-22 |

## 1. Контекст

1.1. Surrogate-значения намеренно неотличимы от настоящих данных по форме
(путь той же вложенности, email/домен в `.invalid`, ИНН/СНИЛС/карта с
валидной контрольной суммой и т.д.). `Unresolved` ловит только
placeholder-форму `__WE_<nonce>_<KIND>_<n>__`; выдуманное моделью
surrogate-значение не обнаруживается и уходит в инструмент как обычная
строка.

1.2. Полная проверка всех surrogate-паттернов (вариант B) даёт высокий
риск ложных срабатываний (`.invalid` и документационные IP — обычная
практика тестов/документации) и возвращает класс BUG `0083` (массовые
отказы и потерянные шаги). Маркировка/HMAC (вариант E) ломает
формат-сохраняющую сущность surrogate. Мягкое предупреждение (вариант D)
не предотвращает запись по выдуманному пути.

## 2. Решение

2.1. **Узкий guard (вариант C) только для изменяющих инструментов**
(`write`, `edit`, `bash`): в аргументах ищутся только
высокоспецифичные синтетические признаки, которые генерирует встроенная
библиотека:
- путь с сегментом `redacted-<index>-<hex>` (`surrogatePathRE`);
- email/домен в зарезервированной зоне `.invalid` (`surrogateInvalidRE`).

2.2. **Vault-aware и allowlist:** значения, произведённые текущим
движком (находятся в vault/protected intervals), и значения из
`redaction.allowlist` не считаются подозрительными; placeholder-токены
по-прежнему проверяет `Unresolved` (fail-closed без изменений).

2.3. **Режимы `redaction.surrogate-guard`: `off|warn|reject`, default
`warn`.** `warn` исполняет инструмент и добавляет в tool result
предупреждение с найденными значениями (до 4 значений, каждое до 120
символов); `reject` не исполняет вызов и возвращает явную ошибку
`unresolved redaction surrogate(s) ...; tool not executed (ask the user
to repeat the value)`; `off` отключает guard. В API `pkg/redact` —
`Options.SurrogateGuard`, `Engine.SurrogateGuard()`,
`Engine.UnresolvedSurrogates(text)` и `FormatSurrogateFindings`.

2.4. **Контракт промпта усилен:** модель не должна выдумывать
синтетические значения; если нужного значения нет в контексте — спросить
пользователя (текст контракта `internal/core/redaction_gate.go` уже
содержит «Do not try to discover, reveal, guess or invent substituted
values»).

2.5. **Конфигурация:** `redaction.surrogate-guard` добавлен в
`RedactionConfig`, дерево `we config`, `we redaction status`/JSON,
руководство RU/EN, FAQ/FEATURES, `SPEC-W` (W-BIND) и
`CONFIG-INVARIANT-AUDIT.tsv`.

## 3. Последствия

Положительные: предотвращается запись по выдуманному синтетическому пути
и использование выдуманного `.invalid`-адреса; нет массовых отказов
(режим `warn` по умолчанию), есть явный opt-in `reject`; ложные
срабатывания ограничены (документационные IP не проверяются, известные
surrogate и allowlist исключены).

Отрицательные/риски: `.invalid` и `redacted-*` могут быть легитимными
значениями пользователя — в `warn` это только предупреждение, в `reject`
нужен allowlist; UUID/ИНН/СНИЛС/карты/имена/пароли и др. неотличимы от
обычных значений и guard не покрывает; guard не заменяет fail-closed
проверку placeholder-токенов; `UnresolvedSurrogates` — эвристика,
расширять паттерны следует с тестами на ложные срабатывания.

## 4. Ссылки

`doc/ai/plans/0098.plan-format-preserving-redaction.md` (вопрос 4.4),
`doc/ai/adr/0043-format-preserving-redaction.md`,
`doc/ai/adr/0045-redaction-template-library.md`,
`doc/ai/qa/0066.format-preserving-redaction.md` §9,
`doc/ai/bugs/0083.redaction-invented-placeholder-mass-reject.md`,
`pkg/redact/surrogate_guard.go`, `internal/core/surrogate_guard.go`,
`REQ-SEC-045/047`, `AC-SEC-03`.
