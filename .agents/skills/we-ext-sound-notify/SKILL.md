---
name: we-ext-sound-notify
description: 'Звуковые уведомления в `we` через расширения (Lua/Python/Go): два коротких сигнала по событию `agent_settled` (завершение работы), один короткий «пип» по `subagent_end` (завершение субагента) или иной звук по другим хукам; выбор рантайма, права, PulseAudio (`paplay --server`), терминальный BEL, проверка без реального аудио. Использовать при создании/отладке расширений со звуком и уведомлениями о завершении агента.'
---

# Звуковые уведомления расширением `we`

Исследование и доказательства: `doc/ai/research/0012.ext-sound-lua-pulseaudio.md`.
API расширений: `doc/manual/extensions.ru.md`, `doc/manual/extensions.en.md`.
Расширение со звуком — **пользовательское/тестовое**, не в комплекте
поставки `we` (решение Автора 2026-12-20).

## Когда использовать

- нужен звук/сигнал при завершении работы агента (`agent_settled`; не `agent_end` — он лишь завершает один низкоуровневый run), при завершении субагента (`subagent_end`, один короткий «пип») или другом
  событии хука (`agent_start`, `tool_call`, `tool_result`, `error`);
- выбор: Lua (`we.exec.run`) vs Python/Go (bwrap) vs терминальный BEL
  (`/dev/tty`) vs текстовое `we.ui.notify`;
- проверка/отладка такого расширения без реального аудио (stub `paplay`);
- НЕ для встроенного звука в ядре: для этого нужны `REQ`/`D-*`/SPEC.

## Ключевые факты API (проверено, см. research 0012)

- События доставляются только расширениям, объявившим имя в `hooks`
  результата `register()`; `provides.hooks` в манифесте — информационно.
- `agent_settled`/`agent_end` dispatch: `core.Agent.Run` (`internal/core/agent.go:307-313`)
  через `Options.ExtensionEvent` (`internal/cmd/run.go`, `internal/cmd/tui.go`,
  `internal/cmd/run_rpc.go`); `agent_start`: там же. Ошибки хука изолированы.
  Для уведомлений о завершении использовать `agent_settled` (работа завершена,
  есть `reason`/`error`), а не `agent_end` (низкоуровневый конец run).
- `subagent_start`/`subagent_end` dispatch: `Agent.subagentCall`
  (`internal/core/agent.go`, sink субагента) через тот же
  `Options.ExtensionEvent`; доставляются и в `we run` без JSON-потока
  (`Options.SubagentEvents == nil`); payload — `agent_id`/`agent_role`/`id`/
  `parent_id`/`role`/`model`/`depth`/`status`/`step`/`max_steps` (+`usage` у
  `subagent_end`). Один короткий «пип» на завершение субагента —
  подписка на `subagent_end` (SPEC-D §5.6).
- Таймауты: контекст dispatch — `DefaultLuaTimeout = 2s`
  (`internal/cmd/defaults.go:17`), но Lua `we.exec.run` его НЕ наследует:
  у него свой `context.Background()` с extension timeout (по умолчанию
  `5s`, `internal/config/defaults.go:86`). Хук блокирует завершение и
  следующие хуки (dispatch последовательный) — звук держать коротким
  (0,5–1 с).
- Lua-рантайм (`pkg/ext/lua.go`): in-process, без `os`/`io`/`require`;
  capability API: `we.exec.run(cmd, args)` (точное имя команды из
  `permissions.exec`, запуск на хосте, `Dir` = workspace/каталог
  расширения), `we.secrets.get(name)` (`os.Getenv` только для имён из
  `permissions.secrets`), `we.fs.read/write/list` (только workspace и
  явные пути), `we.ui.*` (TUI; в `we run` — `ui unavailable`), `we.log`,
  `json.encode/decode`.
- `we.exec.run` НЕ наследует `XDG_RUNTIME_DIR`, `PULSE_SERVER`, `DISPLAY`:
  окружение фиксировано `PATH`, `HOME=/tmp`, `TMPDIR=/tmp`, `LANG=C.UTF-8`
  (`lua.go:301`). Поэтому PulseAudio-клиенту нужен явный
  `--server=unix:<XDG_RUNTIME_DIR>/pulse/native`.
- Громкость/приёмник (`TD-026`, research `0012` §10.2): `volume` — параметр
  расширения (0..65536, `we.settings`/`we.storage` → `--volume=<N>`;
  меняется `we ext config beep volume <N>` без запуска Lua); `PULSE_SINK`
  не наследуется — выбор sink только `paplay --device=<sink>` (в `beep`
  параметра нет, sink по умолчанию); сервер — `PULSE_SERVER` (секрет
  манифеста) или `--server`.
- TUI-путь проверен tmux-чеком `UI-091` (mock LLM + stub `paplay`:
  2 × `pip.wav` на `subagent_end` и 1 × `beep.wav` на `agent_settled`;
  `XDG_RUNTIME_DIR` — под `/run/user/<uid>`, манифест `beep` разрешает `fs`
  read/write только под `/run/user`).
- API-кандидаты `0012` §8 закрыты (`D-176`): `we.env.get`, `we.dir`,
  `we.exec.spawn`, hooks `question`/`permission`, capability «звук/бип»,
  `XDG_RUNTIME_DIR`/`PULSE_SERVER` в `we.exec.run` — не заводятся.
- В Lua нет `getenv`/`getuid`/каталога расширения: путь к WAV — через
  `we.secrets.get("HOME")` (объявив `HOME` в `permissions.secrets`) или
  абсолютный путь в скрипте.
- Go/Python-рантайм (`pkg/ext/runtime.go`): обязательный `bwrap`
  (`--unshare-all`, read-only `/`, `--dev /dev`, `--tmpfs /tmp`, очищенное
  окружение); pathname-сокет PulseAudio доступен из песочницы, `uid`
  виден (`os.getuid()`), `paplay` есть в унаследованном `PATH`, но
  `--server` тоже обязателен. Плюсы: `__file__`/`os.Args[0]` — каталог
  расширения; `register` → `hooks`, `event` — JSON-RPC-уведомление без
  `id` (обрабатывать в цикле чтения stdin!).
- Права deny-by-default; `*` запрещён. Проектные расширения
  (`.we/ext/<name>`) — только после `we trust allow <workspace>`;
  пользовательские (`~/.we/ext/<name>`) включены, если не отключены.
- Прямой ALSA (`aplay`) при работающем PulseAudio не годится
  (`Device or resource busy`); при отсутствии PulseAudio —
  fallback: BEL `\a` в `/dev/tty` (в bwrap доступен на запись) или
  только `we.ui.notify`.

## Порядок (Lua-рецепт, проверенный)

1. Каталог `~/.we/ext/beep` (или `we ext new --runtime lua beep` затем
   заменить `main.lua`).
2. `manifest.yaml`:
   ```yaml
   name: beep
   version: 0.1.0
   api_version: "1"
   runtime: lua
   description:
     en: Two short beeps when the agent finishes
     ru: Два коротких сигнала при завершении работы агента
   entry: main.lua
   permissions:
     exec: [paplay]
     secrets: [HOME, XDG_RUNTIME_DIR]
   provides:
     hooks: [agent_settled, subagent_end]
   ```
3. `main.lua`: `register()` возвращает
   `{tools = {...}, commands = {}, hooks = {"agent_settled", "subagent_end"}}`;
   `event(name, payload)` при `name == "agent_settled"` вызывает
   `we.exec.run("paplay", {"--server=unix:" .. we.secrets.get("XDG_RUNTIME_DIR") .. "/pulse/native", "--client-name=we-beep", we.secrets.get("HOME") .. "/.we/ext/beep/beep.wav"})`;
   при `name == "subagent_end"` — короткий «пип» выше основного сигнала
   (один тон 1320 Гц 0,16 с, отдельный `pip.wav`); `invoke(other, args)` — для smoke-инструмента
   `beep_test`.
4. WAV: два тона 880 Гц по 0,16 с, пауза 0,18 с, 44,1 кГц моно 16 бит
   (~44 КБ, 0,5 с) — генерация python3 stdlib (`wave`, `math`, `struct`);
   см. листинг в research 0012 §4. Не делать сигнал короче 0,1 с.
5. Проверка (без реального звука — stub `paplay` первым в `PATH`,
   пишущий argv и env в лог в `/tmp`):
   ```bash
   we ext lint ~/.we/ext/beep && we ext test ~/.we/ext/beep
   we ext invoke ~/.we/ext/beep beep_test '{}'   # реальный звук; XDG_RUNTIME_DIR в env we
   ```
   e2e события: `we run --provider anthropic-messages --model m1
   --base-url http://127.0.0.1:<port> --api-key test-key "ping"` против
   локального mock-сервера (`/v1/messages`, ответ
   `{"id":"msg_1","type":"message","role":"assistant","model":"m1","content":[{"type":"text","text":"ok"}]}`),
   `WE_OFFLINE=1`, изолированные `HOME`/`WE_AGENT_DIR`; в логе stub —
   один вызов `paplay` после `agent_settled`.
6. Артефакты — `build/research/NNNN/` (в git не входит); реальный звук
   подтверждает Автор на слух.

Готовый пример в репозитории: фикстура `e2e/testdata/sound-notify/`
(`manifest.yaml`, `main.lua`), e2e-кейс `E2E-017` (`e2e/sound_test.go`,
реестр `doc/ai/qa/E2E-MATRIX.tsv`) и unit-регресс
`internal/cmd/ext_sound_test.go` (stub `paplay` + `agent_settled`, без
реального аудио).

## Альтернатива: Python/Go (bwrap)

- `server = "unix:/run/user/%d/pulse/native" % os.getuid()`;
  WAV рядом с расширением: `os.path.join(os.path.dirname(os.path.abspath(__file__)), "beep.wav")`;
- `paplay` запускать с `--server=...`; без `--server` — `Connection refused`;
- `register` возвращает `hooks: ["agent_settled"]`; `event` приходит
  JSON-RPC-уведомлением без `id` (`{"jsonrpc":"2.0","method":"event","params":{"event":"agent_settled","payload":{...}}}`) —
  не игнорировать строки без `id`;
- `we ext test` требует `bwrap` и `python3`.

## Запреты и подводные камни

- Не давать `permissions.exec: [sh]`/`[bash]` и произвольные пути ради
  звука: только `paplay` (или конкретный плеер) и узкие аргументы.
- Не использовать `secrets` для реальных секретов; `HOME`/
  `XDG_RUNTIME_DIR` — вынужденный компромисс текущего API (отмечен в
  research 0012 §6).
- Не полагаться на `$XDG_RUNTIME_DIR`/`$PULSE_SERVER` внутри
  `we.exec.run` — их нет; передавать `--server`.
- Не блокировать `agent_settled` длинным звуком/сном (хук синхронный, до
  extension timeout 5 с; тест `sleep 3` задержал `we run` на 3 с).
- Не менять ядро/контракты ради звука без `REQ`/`D-*`/SPEC; не добавлять
  расширение в комплект поставки.
- Не проверять звук только «на слух»: обязательны lint/test/invoke и
  stub-лог для автотеста.

## DoD

- [ ] `we ext lint` и `we ext test` — PASS.
- [ ] `we ext invoke` со stub-`paplay`: аргументы содержат
      `--server=unix:...`, путь к WAV; env потомка без
      `XDG_RUNTIME_DIR`/`PULSE_SERVER` (подтверждено логом).
- [ ] `we run` e2e с mock-LLM: ровно один вызов `paplay` на `agent_settled`
      (`e2e/testdata/sound-notify/`, `E2E-017`); при субагенте — один
      короткий «пип» на `subagent_end` до финального сигнала.
- [ ] TUI-путь: tmux `UI-091` (`scripts/tui-tmux-test.py`: stub `paplay`,
      `--volume` из параметра расширения, WAV в runtime-каталоге).
- [ ] Реальный звук (короткий, ≤ 1 с) подтверждён Автором.
- [ ] Права минимальны (`exec: [paplay]`, `secrets: [HOME,
      XDG_RUNTIME_DIR]`); секретов/путей вне нужды нет.
- [ ] Изменения — только `~/.we/ext/...` и артефакты `build/`; ядро/SPEC
      не тронуты (иначе — `D-*`/план).

## Ссылки

- `../../doc/ai/research/0012.ext-sound-lua-pulseaudio.md`
- `../../doc/manual/extensions.ru.md`, `../../doc/manual/extensions.en.md`
- `../../pkg/ext/lua.go`, `../../pkg/ext/runtime.go`,
  `../../internal/cmd/ext_runtime.go`, `../../internal/cmd/run.go`,
  `../../internal/cmd/tui.go`
- `../we-tui-testing/SKILL.md` (tmux-проверки TUI), `../safe-go/SKILL.md`
