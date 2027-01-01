# Независимое ревью BUG-0196..BUG-0207

| Поле | Значение |
|---|---|
| Задача/ID | BUG-0196..BUG-0207, эталонные провайдеры индекса |
| Роль агента | Исполнители — субагенты; независимый ревьюер — `we/review-index` |
| Модель/версия | Исполнители `gpt-6.2-sol`; ревьюер `gpt-6.3-astra` |
| Инструменты/MCP | `bash`, Git, Go, Python, `bin/we`, `tools/luatest`; MCP — нет |
| Скилы/правила | `AGENTS.md`, `doc/CODING-STANDARD.md` §17 на `e341073b` |
| Дата/снимок | 2027-01-01, `develop`, `e341073b0a7b4b41d123c6a4a4b7b4691f22b47b` |
| Режим ревью | Агент, независимая проверка без правки реализации |
| Rubric/скрипт | `templates/AGENT-REVIEW.md` на `e341073b`, инварианты карточек и дополнительные CLI-пробы; не автогейт |

## 1. Вход и ограничения

1.1. Проверить двенадцать исправлений, не меняя код, тесты, фикстуры и исходные свидетельства. Запись только в карточки и этот отчёт. Отдельный бюджет не задан.

1.2. Исходные утверждения §3/§6 сверены с диффом, журналами до исправления и независимыми прогонами. Сведения исполнителей сами по себе не основание для закрытия.

## 2. Действия и свидетельства

2.1. `git show --stat HEAD`, `git show HEAD -- extensions internal/cmd` по затронутым файлам, `git diff --check 27314d23 e341073b -- extensions internal/cmd`. Изменения анализаторов и списков расширений локальны; новые комментарии к коду на английском. Новых зависимостей и изменений контракта не обнаружено. Привязки к строкам, входы и результаты приведены в §6a карточек.

2.2. Linux, кандидат `e341073b`:

* `go test -c -o <tmp>/cmd.test ./internal/cmd`, затем `<tmp>/cmd.test -test.run '<12 имён через |>'` из `<tmp>/internal/cmd` с фикстурами Kotlin кандидата и манифестами и Lua-файлами провайдеров из `git show 27314d23:<путь>`. Воспроизведены 12 ожидаемых FAIL по существу проверок; имена и причины совпали с журналами ниже. Предварительный запуск без `store.lua` не учитывался.
* `go test ./internal/cmd -run '<имя из таблицы>' -count=1` по отдельности — 12/12 PASS. `go test ./internal/cmd -run 'TestExtIndex' -count=1` — `ok` (0.540s).
* `go run ./tools/luatest extensions/index-<имя>` для десяти провайдеров — 50 тестов PASS. `make lua-check` — exit 0; `make blanklines-check` — `ok (1115 files)`.
* `make build`, затем `bin/we idx build --root <ws>` и `bin/we idx export --root <ws> --json --limit 500`. Под `/tmp` отдельные рабочие каталоги, `WE_AGENT_DIR` с копиями `extensions/index-*` в `ext/`, `WEIDX_STORE_DIR`, `WE_MANAGED_POLICY`. После `partial` на сборной пробе файлы прогнаны раздельно. Сохранённое свидетельство дополнительных проб — входы и наблюдения в §6a; временные каталоги не требуются для повторения.

## 3. Независимое ревью

3.1. Автор: субагенты-исполнители `gpt-6.2-sol`. Ревьюер: `gpt-6.3-astra`, 2027-01-01. Проверенный снимок: `e341073b`. Снимок кандидата: `e341073b`. Решение: **FAIL** (6 PASS, 6 FAIL). Приёмка всей серии не рекомендована.

3.2. Регрессы в таблице прошли после исправления; вердикт учитывает также дополнительные пробы и инварианты.

| Карточка, §6a | Вердикт | Регресс и свидетельство до исправления |
|---|---|---|
| [BUG-0196](../bugs/0196.index-js-ts-namespace.md#6a-независимая-перепроверка) | PASS | `TestExtIndexJSTSDeclarations` · [0196.before.txt](../qa/evidence/0196.before.txt) |
| [BUG-0197](../bugs/0197.index-js-ts-function-expressions.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexJSTSExpressions` · [0197.before.txt](../qa/evidence/0197.before.txt) |
| [BUG-0198](../bugs/0198.index-js-ts-tsx-extensions.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexJSTSExtensions` · [0198.before.txt](../qa/evidence/0198.before.txt) |
| [BUG-0199](../bugs/0199.index-lua-assignment-functions.md#6a-независимая-перепроверка) | PASS | `TestExtIndexLuaAssignmentFunctions` · [0199.before.txt](../qa/evidence/0199.before.txt) |
| [BUG-0200](../bugs/0200.index-bash-prefixed-assignments.md#6a-независимая-перепроверка) | PASS | `TestExtIndexBashPrefixedAssignments` · [0200.before.txt](../qa/evidence/0200.before.txt) |
| [BUG-0201](../bugs/0201.index-go-interface-methods.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexGoInterfaceMethods` · [0201.before.txt](../qa/evidence/0201.before.txt) |
| [BUG-0202](../bugs/0202.index-csharp-type-declarations.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexCSharpTypeDeclarations` · [0202.before.txt](../qa/evidence/0202.before.txt) |
| [BUG-0203](../bugs/0203.index-rust-item-kinds.md#6a-независимая-перепроверка) | PASS | `TestExtIndexRustItemKinds` · [0203.before.txt](../qa/evidence/0203.before.txt) |
| [BUG-0204](../bugs/0204.index-docs-markdown-man-extensions.md#6a-независимая-перепроверка) | PASS | `TestExtIndexDocsExtensions` · [0204.before.txt](../qa/evidence/0204.before.txt) |
| [BUG-0205](../bugs/0205.index-python-pyi-stubs.md#6a-независимая-перепроверка) | PASS | `TestExtIndexPythonStubs` · [0205.before.txt](../qa/evidence/0205.before.txt) |
| [BUG-0206](../bugs/0206.index-c-family-header-extensions.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexCFamilyHeaders` · [0206.before.txt](../qa/evidence/0206.before.txt) |
| [BUG-0207](../bugs/0207.index-kotlin-constructor-init.md#6a-независимая-перепроверка) | FAIL | `TestExtIndexKotlinConstructors` · [0207.before.txt](../qa/evidence/0207.before.txt) |

## 4. Остаток и следующий шаг

4.1. Полный `make check` — у координатора, в этом ревью не запускался. Проверка не распространяется на последующие изменения рабочего дерева. Окончательная приёмка — у Автора.

4.2. До повторной приёмки исполнителям разобрать BUG-0197 (результат вызова принят за функцию), BUG-0198 (закрывающий тег вызывает `partial`), BUG-0201 (пропуск метода при ограничении `*int`), BUG-0202 (поле принято за `record`), BUG-0207 (обрезан диапазон конструктора). По BUG-0206 Автору согласовать требование `.h++` с контрактом расширений. После изменений требуется повторное ревью нового снимка.
