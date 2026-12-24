# ADR-0075: Вероятностная оценка изобретённых surrogate-значений по корреляции с выданным контекстом

| Поле | Значение |
|---|---|
| Номер | ADR-0075 |
| Файл | `doc/ai/adr/0075-surrogate-invention-probability.md` |
| Дата | 2026-12-24 |
| Автор | ИИ-ассистент (по указанию Автора) |
| Статус | ПРИНЯТО |
| Решение | `D-237` |
| Область | `pkg/redact` (`MarkIssuedSurrogates`, `MarkIssuedSubstitutions`, `SurrogateSimilarity`, `SurrogateInventionProbability`, `UnresolvedSurrogateFindings`, `SurrogateInventionThreshold`), `internal/core` (`surrogate_guard.go`, `agent.go`, `agent_model.go`), `internal/config` (`redaction.surrogate-guard`), SPEC-F/D, руководство RU/EN, FAQ/FEATURES/SECURITY |
| Основание | сообщение Автора 2026-12-24 о выдуманных/искажённых surrogate-путях в `bash`; требование корреляции ответа LLM с отправленными запросами в `pkg/redact`; порог 80% должен отменять вызов инструмента; BUG 0083, BUG 0120, ADR-0049 |

## 1. Контекст

1.1. Surrogate-подстановки формат-сохраняющие: путь `redacted-<n>-<hex>` и
`.invalid`-домен намеренно неотличимы от обычных данных по форме. Модель,
получив `/redacted-1-8038/redacted-2-4bd0.log`, может «сочинить» похожий
`/redacted-1-1155/redacted-2-92ac.log` или изменить `.invalid`-адрес.
Guard ADR-0049 ловил только форму и не знал, что именно было отправлено
модели; в `warn` (прежний default) такой вызов всё равно исполнялся
(BUG 0120). Полный запрет всех surrogate-форм давал массовые отказы
(BUG 0083), а `.invalid` и пути `redacted-*` встречаются в документации и
тестах.

1.2. Требование Автора: метод корреляции ответов LLM с отправленными
запросами должен жить в `pkg/redact`; оценка — вероятностная, в процентах;
если правдоподобие изобретения >= 80%, вызов инструмента отменяется (а не
только пишется `warn`); пользователь может изменить политику работы с
`/redacted` (включая отключение). Обязательны тесты с набором реальной
статистики.

## 2. Решение

2.1. **Учёт выданного контекста.** `Engine.issued` хранит surrogate-значения,
которые были предоставлены модели:
- `MarkIssuedSurrogates(text)` вызывается для system prompt, описаний
  инструментов и не-assistant сообщений (`user`/tool results): записывает
  известные vault-substitutions и извлечённые surrogate-формы (точные
  литералы, выданные пользователем/окружением, тоже считаются выданными);
- `MarkIssuedSubstitutions(text)` вызывается для replayed assistant-сообщений:
  записывает только известные vault-substitutions; собственные литералы
  модели в её прошлом выводе не становятся «выданными»;
- `internal/core.markIssuedRequest` вызывается в `callProvider` перед каждым
  запросом к провайдеру.

2.2. **Корреляция `SurrogateSimilarity(value)` (0..100%).** Для кандидата и
каждого выданного surrogate-значения того же класса вычисляется похожесть:
- путь: нормализованный skeleton (prefix `~`/`./`/`/`/drive, разделитель,
  число непустых сегментов, число/позиции surrogate-сегментов
  `redacted-<n>-<hex>`, скрытые сегменты, расширение последнего сегмента,
  trailing separator, равенство литеральных сегментов); `structScore=1`
  при равенстве skeleton, иначе взвешенное среднее признаков;
  лексическая похожесть — `1 - Levenshtein/maxLen` по нижнему регистру,
  вход ограничен 256 байтами; `sim = 0.75*struct + 0.25*lex`;
- `.invalid` email/domain: skeleton из классов/длин символов локальной части
  и меток домена (`@`, `.`, TLD `invalid` фиксированы); `structScore=1`
  при равенстве skeleton, иначе комбинация типа/числа меток/Levenshtein;
  `sim = 0.25*struct + 0.75*lex` (случайные `.invalid`-адреса из
  документации лексически далеки и не блокируются);
- берётся максимум по выданным значениям, точное равенство — 100%, нет
  сопоставимых — 0%.

2.3. **Вероятность изобретения
`SurrogateInventionProbability(value)` (0..100%).**
- известное vault-значение, allowlist, точное выданное значение, не
  относящееся к формам guard, — 0%;
- путь с сегментом `redacted-<n>-<hex>`: `P = round(100 * (0.85 + 0.15*sim))`
  (базовая вероятность 85% — путь такой формы сам по себе высокоспецифичен;
  порог 80% достигается всегда, корреляция повышает до 100%);
- email/domain `.invalid`: `P = round(100 * (0.30 + 0.70*sim))` (базовые 30%
  не блокируют документационные примеры; сильная корреляция, например
  изменение одного символа выданного адреса, даёт >= 80%).

2.4. **Порог и режимы `redaction.surrogate-guard`.** Добавлен режим `auto`
(default), значения: `auto|off|warn|reject`. `auto`: для `write`/`edit`/`bash`
при `P >= 80` (`SurrogateInventionThreshold = 80`) вызов MUST быть отклонён
без исполнения с явной ошибкой `invented redaction surrogate(s) ...; tool
not executed`; при `P < 80` исполняется с предупреждением в tool result.
`warn` только предупреждает и исполняет, `reject` отклоняет все
неразрешённые surrogate-формы, `off` отключает guard. Пользователь может
ослабить политику (`warn`/`off`), ужесточить (`reject`) или внести
легитимное значение в `redaction.allowlist`.

2.5. **Исправление разбора аргументов.** В `internal/core` guard читает
декодированные JSON string values (`walkJSONStringValues`), а не сырой JSON,
поэтому escape-последовательности (`\n`, кавычки, разметка) не попадают в
finding; ключи JSON не сканируются. `UnresolvedSurrogateFindings` обрезает
ведущие markdown-обёртки и завершающую пунктуацию/закрывающие скобки.

2.6. **Наблюдаемость и API.** `SurrogateFinding{Value, Probability}`,
`UnresolvedSurrogateFindings`, `InventedSurrogates`,
`MarkIssuedSurrogates`, `MarkIssuedSubstitutions`, `SurrogateSimilarity`,
`SurrogateInventionProbability`, `SurrogateInventionThreshold` — в `pkg/redact`.

## 3. Альтернативы

- **Только форма (до 80%)** — отклоняет `.invalid`-примеры документации и
  тестов (BUG 0083), либо при `warn` пропускает выдуманные пути (BUG 0120).
- **Только корреляция без structural prior** — новый путь без ранее
  выданных значений прошёл бы в `bash`/`write`, хотя имеет высокоспецифичную
  сигнатуру `redacted-<n>-<hex>`.
- **Маркировка/HMAC в токене** — ломает формат-сохраняющую подстановку и
  меняет контракт surrogate (ADR-0043/0049).
- **Всегда `reject`** — массовые отказы на документационных `.invalid` и
  легитимных файлах с `redacted-*` (BUG 0083); оставлен как opt-in.

## 4. Последствия и риски

Положительные: выдуманные пути и мутированные выданные surrogate-значения
отклоняются до исполнения; выданные точные литералы и документационные
`.invalid` с низкой корреляцией не блокируются; вероятностная оценка
в процентах доступна публично и настраиваема политикой; ошибки разбора
JSON-хвоста устранены.

Отрицательные/остатки: легитимный файл с именем полностью в форме
`redacted-<n>-<hex>` без выдачи модели/allowlist будет отклонён в `auto`
(ослабление — `warn`/`off` или `allowlist`); `.invalid` с низкой
корреляцией лишь предупреждается в `auto`; другие surrogate-виды
(телефоны, ИНН/СНИЛС, UUID, секреты) не покрыты узкими шаблонами; vault
по-прежнему только в памяти (`REQ-SEC-045`); эвристика не является
калиброванной вероятностью, порог 80 — политика, а не статистическая
гарантия.

## 5. Валидация реальной статистикой

Проверены журналы 14 сессий 2026-12-22..24: 63 предупреждения, 93
уникальных значения; 88 вхождений путей, 20 `.invalid`, 4 прочих; 76
самопереиспользованных/выдуманных значений, 9 новых в том же вызове, 8
скопированных из выданного вывода. Тест
`Test_SurrogateGuardRealStatistics` (`pkg/redact/surrogate_similarity_test.go`)
воспроизводит это распределение: 85/85 выдуманных определены при пороге
80%, 8/8 скопированных выданных значений не заблокированы, случайный
документационный `.invalid` остаётся ниже порога (warn). Интеграционные
тесты `internal/core/surrogate_guard_auto_test.go` проверяют отмену `bash`
с мутированным `.invalid`, блокировку пути и предупреждение+исполнение
низковероятного `.invalid`.

## 6. Архитектурные представления

- **Логическое:** `Engine` (vault, `issued`, оценки) →
  `UnresolvedSurrogateFindings`/`SurrogateInventionProbability` →
  `internal/core.surrogateGuardFindings` → `surrogateGuardBlocked` →
  `inventedSurrogateResult`/`appendSurrogateWarning`.
- **Процессное:** `prepareOutboundRequest` → `callProvider` (mark issued) →
  ответ LLM → проверка `write`/`edit`/`bash` → исполнение или отмена;
  assistant-литералы не считаются выданными, точные выданные литералы
  исключаются guard.
- **Данные:** `issued map[string]bool` в памяти; `SurrogateFinding{Value,
  Probability int}`; нового формата файлов/контрактов сессии нет.
- **Развёртывание:** без новых зависимостей; конфигурация
  `redaction.surrogate-guard` получает значение `auto` и default `auto`.

## 7. Пересмотр

Пересмотр при появлении новых surrogate-форм с измеримой структурированной
сигнатурой, при переходе к персистентному vault или при изменении порога/
калибровке на новой статистике сессий.

## 8. Ссылки

BUG 0120, BUG 0083, ADR-0049, ADR-0043, `REQ-SEC-045`, `REQ-SEC-047`,
`pkg/redact/surrogate_similarity.go`, `pkg/redact/surrogate_guard.go`,
`internal/core/surrogate_guard.go`, `internal/core/surrogate_guard_auto_test.go`,
`pkg/redact/surrogate_similarity_test.go`.
