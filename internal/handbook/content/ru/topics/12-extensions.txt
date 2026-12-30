---
id: extensions-guide
title: Расширения: типы, манифест, установка и примеры
summary: prompt, skill, MCP, Go, Lua, Python; манифест, права, упаковка, команды
tags: [расширения, манифест, skill, prompt, Lua, Go, Python, we-pack]
---

# Расширения: типы, манифест, установка и примеры

## Типы и рантаймы

| Рантайм | Что это |
|---|---|
| `prompt` | шаблон промпта/команды (Markdown) |
| `skill` | навык `SKILL.md` (инструкция + front matter) |
| `mcp` | внешний MCP-сервер через манифест (`entry`) |
| `lua` | скрипт на Lua (API `we`, `on`, `register*`) |
| `go` | внешний процесс Go, JSON-RPC мост к хосту |
| `python` | внешний процесс Python, JSON-RPC мост к хосту |

Права расширений — явные, по умолчанию запрещены: `permissions.fs`,
`net`, `exec`, `secrets`, `model`, `tools`, `providers`, `auth`, `db`,
`listen`, `log`, `limits` и др.

## Манифест

```yaml
name: hello
version: 0.1.0
api-version: "1"
runtime: lua
entry: main.lua
description: {ru: "Пример", en: "Example"}
permissions:
  log: true
config:
  volume:
    type: integer
    default: 100
provides:
  tools: [hello]
```

Поля и их назначение — тема `reference-tools` и полное руководство
`extensions`.

## Команды управления

```bash
we ext new --runtime lua --dir . hello
we ext lint ./hello
we ext test ./hello
we ext pack ./hello
```

Просмотрите сведения командой `we ext install ./hello-0.1.0.we-pack`.
Она не устанавливает пакет и возвращает код 2. Если всё в порядке:

```bash
we ext install --yes ./hello-0.1.0.we-pack
we ext list
we ext enable hello
we ext disable hello
we ext uninstall hello --yes
```

- Упаковка/обмен: `.we-pack` (архив + манифест + SHA-256).
- В TUI: `/ext list|enable|disable|uninstall|config|new|lint|test|pack|...`.
- Установленные расширения: `~/.we/ext`, пакеты — `we pack export|import`.

## Короткие примеры

**Prompt-шаблон** (`prompts/review.md`):

```markdown
---
name: review
description: Code review checklist
---
Review the diff for bugs, security and missing tests.
```

**Skill** (`skills/review/SKILL.md`):

```markdown
---
name: review
description: Review changes for bugs
---
Read the diff, check edge cases and report findings with file:line.
```

**Lua-расширение**:

```lua
registerTool{
  name = "echo",
  description = "Echo text",
  schema = {type = "object", properties = {text = {type = "string"}}},
  handler = function(args) return args.text end,
}
on("agent_settled", function(ev) we.log("done") end)
```

**Таймеры Lua-сессии** используют `we.session.timer.after(ms, fn)` и `cancel(id)`.
Нужны `permissions.session-timers: true`; для уникальной пользовательской
установки (`~/.we/ext/<name>`) объявленное право выдаётся автоматически
(zero-config), а явные `deny`/`ask`, managed policy или отключение блокируют
его. Доверие workspace относится к проектным ресурсам и не блокирует capability
установленного расширения. Таймеры не переносятся в другую сессию и
отменяются при завершении хоста. Лимиты и условия отмены — в разделе
**Таймеры сессии** руководства `extensions`.

**Предложение при восстановлении** (`permissions.recovery-proposal: true`,
`provides.hooks: [provider_recovery_proposal]`, файл `recovery.lua`) может
только отложить или запретить уже допустимый Go-повтор; объявленное право
выдаётся автоматически для уникальной пользовательской установки (явные
`deny`/`ask` блокируют). Он не получает `ctx` и эффектов, а невалидный
активный хук закрывает автоматическую попытку. Подробности и пример — в
руководстве `extensions`.

**Go/Python**: внешний процесс, обменивается с хостом JSON-RPC строками
(методы `config.get`, `net.request`, `model.complete`, `ui.notify` и др.);
протокол описан в полном руководстве `extensions`, поля — в `reference-api`.

## Звуковой ввод и вывод

Звук в `we` — необязательное расширение `voice`; ядру аудио-пакеты не нужны.
Для Linux, в том числе Debian/Ubuntu, установите:

```sh
sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl
# необязательный нативный проигрыватель PipeWire:
sudo apt install pipewire-bin
```

Проигрыватель: `paplay` (PulseAudio/PipeWire-Pulse), `aplay` (ALSA) или
`pw-play` (чистый PipeWire); выбор — `we say-player`. Помощник
`we-voice-helper` из `extensions/voice/voice_helper.py` поместите в `PATH`
(например, `~/.local/bin`). `whisper-cli` с Silero VAD и веса
`ggml-base.bin` и `ggml-silero-v6.2.0.bin` в `~/.cache/we-voice` ставятся
отдельно; для озвучивания (`we say`, `we say-test`) они не нужны. Проверка:
`we-voice-helper doctor`, `we say-test`, `we voice-level`. Объявленные
возможности уникальной пользовательской установки выдаются автоматически
(zero-config) в любом текущем каталоге агента; trust workspace относится только к проектным ресурсам. Per-workspace режим `/say-read` (`on`/`off`/`once`) хранится в
`~/.we/ext-state/voice.json` (`read-enabled:<workdir>`/`read-once:<workdir>`),
поэтому разные экземпляры `we` в разных workspace независимы, а потреблённый
маркер `once` удаляется (пустой файл состояния удаляется). Подробности —
руководство `extension-user-guide` и `SKILL.md` расширения `voice`.

## Безопасность и отладка

- `we ext lint` проверяет манифест, права и точки входа.
- Логи расширений — `~/.we/logs/ext/<имя>.log` с маскированием.
- Ошибки прав/таймауты возвращаются структурированно, не роняя ядро.
- Подробности: полное руководство `extensions` (способы расширения,
  Capability API, Lua API, MCP, Go/Python, упаковка, рецепты).
