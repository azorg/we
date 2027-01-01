# RS-0074: офлайн-посредник / Offline mediator

## Интерфейс

`Mediator(scope, sources, index=None)` создаёт один последовательный сеанс.
Доверенный раннер передаёт `scope` из манифеста задачи и обычный словарь
`{path: utf8_bytes}` ровно для этих путей. Сам посредник не открывает файлы и
не проверяет ревизию/хеши: это обязанность подготовки по [README](README.md).
`index=None` отключает структуру (A). Для B/C/D доверенный адаптер заранее
передаёт список или кортеж словарей `{path, start, end, symbol}`; никаких
колбэков, сниппетов или stdout. Снимок проверяется на область, схему и
координаты, но смысловую корректность и паритет вариантов проверяет раннер.

| `call(operation, args)` | Аргументы | Элемент `results` |
|---|---|---|
| `list` | `{}` | `{path}` |
| `search` | `{query}` или `{query, path}` | `{path, line, text}` |
| `read` | `{path, start, end}` | `{path, line, text}` |
| `structure` | `{query}` или `{query, path}` | `{path, start, end, symbol}` |

Поиск — непустая буквальная подстрока с учётом регистра, до 3 600 байт UTF-8;
в структуре ищется только по символу. Символ — до 256 букв/цифр и знаков
`_:.#<>`. Порядок: путь, затем номер строки (для структуры — начало, конец,
символ). Пути сравниваются буквально. Строки разделены LF, нумерация с 1,
диапазоны включительны; CR внутри строки сохраняется.

Раннер передаёт модели **точно** возвращённые компактные UTF-8 JSON-байты:
`{"results":[...],"truncated":0}` (`1` при отсечении) либо `{"error":"..."}`.
Не добавлять видимые обёртки/пояснения и не пересериализовывать. Сохраняется
максимальный префикс целых записей; исходная строка никогда не режется
посередине. Ошибки и повторные показы учитываются. Лимиты из замороженного
README: 18 вызовов; 3 600/12 000 байт и 48/180 строк на ответ/сеанс; 120 с;
4 096 байт ответа. Если даже пустой ответ с маркером или ошибка не помещается,
истёк дедлайн либо поступил 19-й вызов, `Stopped` завершает попытку **без
выдачи модели**. После 18-го ответа финал всё ещё допустим. `finish(bytes)`
принимает финальный UTF-8 один раз; формат и значения проверяет оценщик.

На стороне наблюдателя `trace()` даёт события в порядке вызовов, с
нормализованными аргументами, показанными диапазонами, структурной метадатой,
байтами, строками, длительностью и исходом. `citation_evidence(field,
(path, start, end))` после `finish` проверяет, что финальная ссылка поля
покрывает выбранный оценщиком якорь и что все строки якоря были реально
выданы (возможно, несколькими ответами). Второй флаг требует, чтобы
показанный структурный диапазон покрывал якорь **до первого показа любой
его строки**. Это свидетельство порядка, не доказательство причинности.

## Runner boundary

This is an offline library, not a model runner or an isolation boundary.
Pass only decoded JSON tool arguments to `call` and deliver its returned
bytes exactly once, unchanged. Keep the session, trace, grader/keys, corpus
mapping and index builder out of model reach. `Stopped` is observer-only:
record it and end the attempt without a tool reply. The monotonic session
clock starts after local validation; the runner must enforce deadlines at
actual delivery and final receipt (including waits outside Python), account
for cold index setup separately, and enforce model input/generation/series
budgets and tool parity before any live comparison.

Run the offline controls from the repository root:

```bash
python3 -B bench/index-navigation/rs0074/mediator_test.py -v
```
