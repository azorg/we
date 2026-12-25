---
name: we-ext-lua
description: 'Разработка и правка Lua-расширений we: scaffold, контракт register/invoke/event, схема инструмента, хранилище сессии, корректный UTF-8, хуки agent_settled, права, тесты и luadoc. Использовать при создании или исправлении Lua-расширения.'
---

# Lua-расширение `we`

Нормы: `doc/CODING-STANDARD-LUA.md`, `doc/manual/extensions.ru.md`
(§Lua API). Образцы: `extensions/todo`, `extensions/plan-mode`,
`extensions/beep`.

## Порядок

1. Начать со scaffold, не писать манифест руками:
   `we ext new --runtime lua --dir DIR NAME` (флага `--name` нет).
2. Реализовать `register()`, `invoke(name, args)`, при необходимости
   `event(name, payload)` и `shutdown()`; в `manifest.yaml` обновить
   `provides` (tools/commands/hooks) и минимальные `permissions`.
3. Написать `main_test.lua`, затем проверить:
   `we ext lint PATH`, `we ext test PATH`,
   `we ext invoke PATH <tool> '<json>'`, `go run ./tools/luatest PATH`.
4. Обновить `doc.lua` и аннотации, затем
   `go run ./tools/luadoc PATH` и `go run ./tools/luadoc -check PATH`.
   README руками не править.

## Обязательные правила

- **Контракт.** `register()` возвращает `{tools, commands, hooks}`.
  `tools` — `{name, description, schema}`, `commands` — только
  `{name, description}` (строки вроде `{"todo"}` хост пропускает), `hooks`
  — имена строк. `invoke(name, args)` принимает имя команды
  `"command:<name>"`; команда возвращает **строку**, не таблицу;
  инструмент — строку/таблицу по контракту. Неизвестное имя —
  `error(...)`. Хук вызывается, только если он объявлен в `hooks`.
- **События.** Завершение работы агента — `agent_settled`, а не
  `agent_end` (последний завершает лишь низкоуровневый run). Для
  субагента — `subagent_end`. Проверять смену сессии по
  `session_start`/`session_info_changed`.
- **Схема инструмента.** Всегда `type = "object"`; свойства —
  `properties[name] = {type = ...}`, обязательные — `required = {...}`.
  Инструмент без параметров: `schema = {type = "object", properties = {}}`
  (пустая Lua-таблица приходит как `[]`; хост нормализует её по
  `REQ-EXT-040`). Не класть в схему строки/функции вместо схем. Проверять
  регистрацию через `we ext test` и вызов инструмента.
- **UTF-8.** `#s` и `string.sub` — байтовые. Для лимитов и обрезки
  пользовательского текста считать кодовые точки (байт `< 0x80` или
  `>= 0xC0`; продолжения пропускать) и резать только перед целым
  символом:

  ```lua
  local function utf8_len(s)
    local n = 0
    for i = 1, #s do
      local b = string.byte(s, i)
      if b < 128 or b >= 192 then n = n + 1 end
    end
    return n
  end

  local function utf8_cut(s, limit)
    local n, i = 0, 1
    while i <= #s do
      if n == limit then return string.sub(s, 1, i - 1) end
      n = n + 1
      local b = string.byte(s, i)
      if b >= 240 then i = i + 4
      elseif b >= 224 then i = i + 3
      elseif b >= 192 then i = i + 2
      else i = i + 1 end
    end
    return s
  end
  ```

  Лимит — константа (`MAX_TEXT_CHARS` и т.п.); проверять `utf8_len` до
  записи, обрезать `utf8_cut` на `limit - #suffix`. Лимит строки виджета
  (`80`) — это длина **всей строки** с префиксом (`[ ] `/`[x] `), а не
  только текста: резать `utf8_cut(line, limit - #suffix) .. suffix`. В
  тестах — кириллица и эмодзи на границах `limit-1/limit/limit+1`,
  результат должен быть валидным UTF-8 без `\239\191\189` (`U+FFFD`).
- **Сессия и состояние.** Ключ `we.storage` включать `session_id` из
  payload; без него — именно `default`, а не предыдущая сессия. На
  `session_start`/`session_info_changed` загружать список этой сессии,
  валидировать записи и обновлять виджет; ошибка записи не должна портить
  прежний список. Описание инструмента прямо говорит модели передавать
  полный список, отмечать `done = true` и очищать выполненное.
- **UI.** Встроенный футер уже показывает `Usage:`/`Cost:`/`Energy:`;
  виджет расширения не должен их дублировать. Вызывать `we.ui.*` только
  после проверки наличия моста и через `pcall`; в `we run` UI нет.
- **Права и ввод.** `we.storage` требует `storage: true` в манифесте;
  `we.log` работает без `permissions.log`, а `permissions.log: true` нужен
  только для `we.logger.*`. Только минимальные явные права, без `*`.
  Проверять типы, `nil`/`false`, массивы (только целые ключи `1..n` без
  дыр; map/строку отклонять), лимиты; не логировать секреты и сырой ввод.
  В песочнице нет `os`, `io`, `require` — использовать `we.*`.
- **Код и документация.** В каждом `.lua` (включая `doc.lua` и тест) —
  маркеры `-- File: "<имя>"` / `-- EOF: "<имя>"` с пустыми строками;
  комментарии, сообщения и README — по-английски; имена `snake_case`,
  типы `UpperCamelCase`, константы `UPPER_SNAKE_CASE`. Перед
  doc-комментарием пустая строка, между блоком и объявлением — нет.
  `doc.lua` — только комментарии; изменять `doc.lua`/аннотации и
  перегенерировать оба README.
- **Тесты.** В `main_test.lua` функции `Test_<Тема>_<Случай>()` без
  аргументов; каждый тест в чистой VM, заглушки `we.*` ставить в тесте.
  Покрыть успех, границы (включая UTF-8), неверный ввод, отказ прав и
  смену сессии. В неверном вводе проверить не-таблицу, map вместо
  массива, пустой/пробельный текст, лимит+1, >max элементов, неверный
  boolean и неизвестное действие; после каждой ошибки прежний список не
  изменился. Проверить `register().commands[i].name` и строковый возврат
  команды.

## DoD

- [ ] `we ext lint`, `we ext test`, `we ext invoke` — PASS.
- [ ] `go run ./tools/luatest PATH` — все тесты PASS, включая UTF-8.
- [ ] `go run ./tools/luadoc PATH` и `luadoc -check` — PASS.
- [ ] `agent_settled` (не `agent_end`), нет дубля футера, права минимальны.
- [ ] `commands` — таблицы с `name`, `invoke` команды возвращает строку;
      `storage: true` при использовании `we.storage`.
- [ ] В манифесте/коде нет заглушек, секретов и недокументированных
      глобальных имён.

## Ссылки

- `../../doc/CODING-STANDARD-LUA.md`
- `../../doc/manual/extensions.ru.md`
- Дефекты-основания: `doc/ai/bugs/0064`, `0070`, `0102`, `0105`,
  `0111`, `0134`, `0135` (файлы `*.md` в `doc/ai/bugs/`).
