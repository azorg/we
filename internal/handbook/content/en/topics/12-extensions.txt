---
id: extensions-guide
title: Extensions: types, manifest, installation and examples
summary: prompt, skill, MCP, Go, Lua, Python; manifest, permissions, packaging, commands
tags: [extensions, manifest, skill, prompt, Lua, Go, Python, we-pack]
---

# Extensions: types, manifest, installation and examples

## Types and runtimes

| Runtime | What it is |
|---|---|
| `prompt` | prompt/command template (Markdown) |
| `skill` | `SKILL.md` skill (instruction + front matter) |
| `mcp` | external MCP server through a manifest (`entry`) |
| `lua` | Lua script (API `we`, `on`, `register*`) |
| `go` | external Go process, JSON-RPC bridge to the host |
| `python` | external Python process, JSON-RPC bridge to the host |

Extension permissions are explicit and denied by default: `permissions.fs`,
`net`, `exec`, `secrets`, `model`, `tools`, `providers`, `auth`, `db`,
`listen`, `log`, `limits` and others.

## Manifest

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

Fields and their purpose: topic `reference-tools` and the full `extensions`
manual.

## Management commands

```bash
we ext new --runtime lua --dir . hello
we ext lint ./hello
we ext test ./hello
we ext pack ./hello
```

Review the package with `we ext install ./hello-0.1.0.we-pack`.
This does not install it and returns exit code 2. After reviewing:

```bash
we ext install --yes ./hello-0.1.0.we-pack
we ext list
we ext enable hello
we ext disable hello
we ext uninstall hello --yes
```

- Packaging/sharing: `.we-pack` (archive + manifest + SHA-256).
- In the TUI: `/ext list|enable|disable|uninstall|config|new|lint|test|pack|...`.
- Installed extensions: `~/.we/ext`, packages — `we pack export|import`.

## Short examples

**Prompt template** (`prompts/review.md`):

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

**Lua extension**:

```lua
registerTool{
  name = "echo",
  description = "Echo text",
  schema = {type = "object", properties = {text = {type = "string"}}},
  handler = function(args) return args.text end,
}
on("agent_settled", function(ev) we.log("done") end)
```

**Lua session timers** use `we.session.timer.after(ms, fn)` and `cancel(id)`.
They need `permissions.session-timers: true`; for a unique user installation
(`~/.we/ext/<name>`) the declared capability is granted automatically
(zero-config), while explicit `deny`/`ask` rules, managed policy or disabling
the extension block it. Workspace trust applies to project resources and does
not gate capabilities of an installed extension. No timers are carried across
session changes or shutdown. See **Session timers** in the full `extensions`
manual for limits and cancellation semantics.

**Recovery proposals** (`permissions.recovery-proposal: true`,
`provides.hooks: [provider_recovery_proposal]`, `recovery.lua`) can only delay or
forbid an already eligible Go retry; the declared permission is granted
automatically for a unique user installation (explicit `deny`/`ask` blocks it).
The hook has no `ctx` or host effects, and an invalid active hook fails closed.
See the `extensions` manual for the example and details.

**Go/Python**: an external process exchanging JSON-RPC lines with the host
(methods `config.get`, `net.request`, `model.complete`, `ui.notify`, etc.);
protocol in the full `extensions` manual, fields in `reference-api`.

## Sound input and output

Sound in `we` is the optional `voice` extension; the core needs no audio
packages. On Linux, including Debian/Ubuntu, install:

```sh
sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl
# optional native PipeWire player:
sudo apt install pipewire-bin
```

Player: `paplay` (PulseAudio/PipeWire-Pulse), `aplay` (ALSA) or `pw-play`
(native PipeWire); select with `we say-player`. Put helper `we-voice-helper`
from `extensions/voice/voice_helper.py` on `PATH` (for example,
`~/.local/bin`). `whisper-cli` with Silero VAD and the `ggml-base.bin` and
`ggml-silero-v6.2.0.bin` weights in `~/.cache/we-voice` are installed
separately; read-aloud (`we say`, `we say-test`) does not need them. Checks:
`we-voice-helper doctor`, `we say-test`, `we voice-level`. Declared capabilities
of a unique user installation are granted automatically (zero-config) in any
current agent directory; workspace trust applies only to project resources. The
workspace-scoped `/say-read` mode (`on`/`off`/`once`) lives in
`~/.we/ext-state/voice.json` (`read-enabled:<workdir>`/`read-once:<workdir>`),
so separate `we` instances in different workspaces are independent, and a
consumed `once` marker is deleted (an empty state file is removed). Details:
the `extension-user-guide` manual and the `SKILL.md` of the `voice` extension.

## Security and debugging

- `we ext lint` checks the manifest, permissions and entry points.
- Extension logs: `~/.we/logs/ext/<name>.log` with masking.
- Permission errors and timeouts are structured and never crash the core.
- Details: full `extensions` manual (extension paths, Capability API, Lua API,
  MCP, Go/Python, packaging, recipes).
