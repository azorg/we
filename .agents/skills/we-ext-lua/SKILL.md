---
name: we-ext-lua
description: 'Разработка и правка Lua-расширений we: scaffold, контракт register/invoke/event, схема инструмента, хранилище сессии, корректный UTF-8, хуки agent_settled, права, тесты и luadoc. Использовать при создании или исправлении Lua-расширения.'
---

# Lua-расширение `we`

Нормы: `doc/CODING-STANDARD-LUA.md`, `doc/manual/extensions.ru.md`
(§Lua API), `SPEC-D` §5.2/§5.6/§5.9, `REQ-EXT-071`. Образцы: `extensions/todo`, `extensions/plan-mode`,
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
- **Вывод ответа.** Для действия после записи финального ответа подписаться
  на `response_presented` в `provides.hooks`. `text` — оригинал,
  `display_text` — версия для отображения. `message:assistant_markdown`
  принимает `args.input.text`, возвращает Markdown, не ANSI. Для обычного
  уведомления об окончании работы остаётся `agent_settled`.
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
- **Доставка.** Только внутри текущего shortcut и при пустом редакторе:
  `we.task.deliver(id, "insert")` для нового процесса из этого же вызова.
  `submit` требует отдельно `editor-submit`, не заменяет `insert`. После
  резервирования результат принадлежит TUI; следующий ввод отменяет доставку.
  Не использовать для задач HTTP и модели.
- **Поток модели.** `we.model.stream` → `we.task.read(id)` для предварительного
  текста. При `truncated` не склеивать через пропуск. `we.task.result(id)`
  заменяет, а не дополняет предварительный текст. Не озвучивать дельты.
- **Фоновые запросы.** `we.net.requestAsync({url=...})` — статический
  `net`, без `net-ask`; `we.model.completeAsync(messages, {model=...})` —
  право `model` и явная модель. Оба требуют отдельного `session-tasks`.
  Получать `we.task.result(id)` позже; для HTTP проверять `value.status`
  и `value.truncated`. Не путать итоговый ответ со стримом.
- **Интерактивный процесс (Linux).** `we.exec.start` с `interactive=true`
  без `stdin`. `we.task.write(id, bytes)` ставит целую порцию; при
  `would_block` вернуться и повторить позже. `we.task.closeInput(id)` —
  штатный EOF. `read` и `readError` отдают `data` как байты: собрать строку
  до LF перед JSON-декодированием, на `truncated` остановить разбор.
  Не ждать данных в цикле Lua и не отправлять протокол через `deliver`.
- **Фоновые процессы.** `we.exec.start` требует `exec` и отдельное
  `session-tasks: true` с точным разрешением. Сохранять ID в памяти VM,
  опрашивать `we.task.result(id)` из следующего вызова, не ждать в цикле.
  После `cancel` дождаться терминального статуса, результат забрать один раз.
  `completed` не означает нулевой `exit_code`. Смена области аннулирует ID.
- **Таймеры сессии (REQ-EXT-072).** `we.session.timer.after(ms, fn)`
  возвращает непрозрачный ID или `nil, {code=...}`; `cancel(id)` отменяет
  только ожидающий таймер. Нужны `permissions.session-timers: true`, доверие
  к проекту и точный пользовательский `allow` для пути установленного
  расширения. Не считать постановку гарантией вызова. Таймер не переживает
  смену сессии, ветви или рабочего каталога, отзыв и завершение процесса;
  не заменяет `we.time.sleep_ms` или восстановление провайдера.
- **Предложение при восстановлении (REQ-EXT-073).** При
  `permissions.recovery-proposal: true` и
  `provides.hooks: [provider_recovery_proposal]` укажите
  `provides.recovery-proposal: recovery.lua` (имя файла относительно
  каталога расширения). Файл — только тело функции `function(input)` до
  2 КиБ без вызовов, циклов, глобальных имён, замыканий, строковой
  конкатенации и динамических таблиц. Доступны `input.reason`
  (`network`, `header_timeout`, `provider_unavailable`) и
  `input.attempt`; ответ — `nil` (воздержание), `{kind="deny"}` или
  `{kind="delay", delay_ms=N}` (1…300000). Нужно точное пользовательское
  `we permissions allow recovery-proposal --resource <путь установки>`.
  Хук только откладывает или запрещает уже допустимый Go-повтор и не
  заменяет его; ошибка или невалидный файл закрывают автопуть.
- **UI.** Встроенный футер уже показывает `Usage:`/`Cost:`/`Energy:`;
  виджет расширения не должен их дублировать. Вызывать `we.ui.*` только
  после проверки наличия моста и через `pcall`; в `we run` UI нет.
- **Права и ввод.** `we.storage` требует `storage: true` в манифесте;
  `we.log` работает без `permissions.log`, а `permissions.log: true` нужен
  только для `we.logger.*`. Только минимальные явные права, без `*`.
  Проверять типы, `nil`/`false`, массивы (только целые ключи `1..n` без
  дыр; map/строку отклонять), лимиты; не логировать секреты и сырой ввод.
  В песочнице нет `os`, `io`, `package`, `dofile`, `loadfile`, `load`,
  `loadstring`, `module` — только `we.*` и песочный `require(name)` внутри
  каталога расширения (`REQ-EXT-075`). `require` принимает относительное имя
  (`[A-Za-z0-9_-]`/`/`, суффикс `.lua` необязателен), симлинки и выход за
  каталог отклоняются, лимиты: 1 МиБ на модуль, 4 МиБ суммарно, 64 модуля,
  глубина 8; цикл — ошибка; модули кэшируются до `/reload`.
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

- **Редактор (SPEC-X).** Только в `registerShortcut(key, {handler=...})`:
  права `editor-read`, `editor-write`, `editor-submit` независимы. Один
  эффект после успешного возврата, при ошибке откат. Не передавать черновики
  модели автоматически. Перед изменением API — `make lua-api-check`.

## Инвентарь Lua API и событий (гейт `make lua-skill-check`)

Блоки ниже MUST совпадать с публичными Lua-символами `pkg/ext/*.go` и
событиями `internal/core`; при добавлении, удалении или переименовании
Lua API обновите правила выше и этот инвентарь. Норматив — `SPEC-D`
§5.2/§5.6/§5.9, `REQ-EXT-071`; проверка — `make lua-skill-check`.

<!-- lua-api:begin -->
`ctx` `json` `json.decode` `json.encode` `log` `on`
`print` `registerCommand` `registerEntryRenderer` `registerFlag` `registerMessageRenderer` `registerProvider`
`registerRenderer` `registerShortcut` `registerTool` `registerToolRenderer` `require` `we` `we.agent`
`we.agent.spawn` `we.auth` `we.auth.delete` `we.auth.set` `we.auth.status` `we.config`
`we.config.get` `we.config.schema` `we.config.set` `we.db` `we.db.list` `we.db.open`
`we.events` `we.events.emit` `we.events.on` `we.exec` `we.exec.capture` `we.exec.run` `we.exec.start`
`we.fs` `we.fs.list` `we.fs.read` `we.fs.write` `we.http` `we.http.serve`
`we.index` `we.index.db` `we.index.db.open` `we.index.db.size` `we.index.register` `we.index.workspace` `we.index.workspace.fingerprint`
`we.index.workspace.read` `we.index.workspace.scan` `we.json` `we.json.decode` `we.json.encode` `we.log` `we.logger` `we.logger.debug`
`we.logger.error` `we.logger.flood` `we.logger.info` `we.logger.trace` `we.logger.warn` `we.model`
`we.model.complete` `we.model.completeAsync` `we.model.current` `we.model.list` `we.model.select` `we.model.stream` `we.net` `we.net.request` `we.net.requestAsync`
`we.oauth` `we.oauth.authorize_cancel` `we.oauth.authorize_poll` `we.oauth.authorize_start` `we.oauth.device_start` `we.oauth.token`
`we.permission` `we.providers` `we.providers.register` `we.providers.remove` `we.secrets` `we.secrets.get`
`we.session` `we.session.messages` `we.session.state` `we.session.state.delete` `we.session.state.get` `we.session.state.list`
`we.session.cancelEditorText` `we.session.editorTextStatus` `we.session.requestEditorText` `we.session.state.set` `we.session.submitText` `we.session.timer` `we.session.timer.after` `we.session.timer.cancel` `we.settings` `we.settings.get`
`we.settings.schema` `we.settings.set` `we.storage`
`we.storage.delete` `we.storage.get` `we.storage.list` `we.storage.namespace` `we.storage.set` `we.task` `we.task.cancel` `we.task.closeInput` `we.task.deliver` `we.task.read` `we.task.readError` `we.task.write` `we.task.result` `we.task.status` `we.time`
`we.time.monotonic_ms` `we.time.sleep_ms` `we.time.unix_ms` `we.ui` `we.ui.clearWidget` `we.ui.confirm`
`we.ui.custom` `we.ui.editor` `we.ui.getEditorText` `we.ui.input` `we.ui.insertEditorText` `we.ui.notify` `we.ui.removeCustom` `we.ui.select`
`we.ui.setEditorText` `we.ui.setFooter` `we.ui.setHeader` `we.ui.setHiddenThinkingLabel` `we.ui.setStatus` `we.ui.setWidget` `we.ui.setWorkingIndicator`
`we.ui.setWorkingMessage` `we.ws` `we.ws.connect`
<!-- lua-api:end -->

<!-- lua-events:begin -->
`after_provider_response` `agent_end` `agent_settled` `agent_start` `before_agent_start` `before_provider_request`
`compact` `context` `context_with_system` `error` `finalization_fallback` `input`
`message_end` `message_start` `message_update` `provider_recovery_proposal` `provider_stream_event` `response_presented` `retry` `retry_ready` `session_before_compact`
`session_compact` `session_compact_failed` `step_checkpoint` `subagent_end` `subagent_start` `text_delta`
`thinking_delta` `tool_call` `tool_call_before` `tool_end` `tool_execution_end` `tool_execution_start`
`tool_execution_update` `tool_result` `tool_start` `turn_end` `turn_start` `usage`
`user_message`
<!-- lua-events:end -->

## DoD

- [ ] `we ext lint`, `we ext test`, `we ext invoke` — PASS.
- [ ] `go run ./tools/luatest PATH` — все тесты PASS, включая UTF-8.
- [ ] `go run ./tools/luadoc PATH` и `luadoc -check` — PASS.
- [ ] `agent_settled` (не `agent_end`), нет дубля футера, права минимальны.
- [ ] `commands` — таблицы с `name`, `invoke` команды возвращает строку;
      `storage: true` при использовании `we.storage`.
- [ ] `make lua-skill-check` PASS: инвентарь API/событий совпадает с
      исходниками, обязательные якоря на месте.
- [ ] В манифесте/коде нет заглушек, секретов и недокументированных
      глобальных имён.

## Ссылки

- `../../doc/CODING-STANDARD-LUA.md`
- `../../doc/manual/extensions.ru.md`
- Дефекты-основания: `doc/ai/bugs/0064`, `0070`, `0102`, `0105`,
  `0111`, `0134`, `0135` (файлы `*.md` в `doc/ai/bugs/`).
