# We Extend (`we`) 0.0.2 Operating Manual

## Introduction

`we` (We Extend) is a local AI agent in one static executable file: it
reads and edits files in the working directory, runs shell commands, works
with MCP servers and extensions, and uses cloud and local models. The
agent acts on behalf of the user, so access to host resources is
restricted by default (see "Agent access rights to host resources").

### TUI and CLI: interface parity

The primary user interface is the interactive TUI: `we` on a TTY or
`we tui`. It provides the transcript, editor, hints, approval dialogs,
model and settings selection, and commands entered with `/`. The CLI is an
additional interface for scripts, batch processing, CI and automation:
the same operations are available non-interactively through subcommands
and flags, and `we run` supports machine-readable output.

Most capabilities are equivalent in the TUI and CLI:

| Task | TUI | CLI |
|---|---|---|
| Help | `/help`, `/help <command>` | `we --help`, `we help <command>` |
| Per-file commands | `/config`, `/models`, `/keys`, `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction` | `we <command>` (tree of its own file on a TTY), `we <command> <path>` (read), `we <command> <path> <value>` (write), `we <command> unset <path>` (reset), `we config show\|validate\|reload` |
| Model and wizard | `/model`, `/models` | `we models`, `we models list`, `we models default-model <ref>` |
| Pricing and energy | `/models energy`, `/models calibrate` | `we models energy`, `we models calibrate` |
| Task input | typing in the TUI editor | `we run "<prompt>"`, `we -p "<prompt>"` |
| Permissions and mode | `/permissions`, `/config permission-mode <mode>` | `we permissions ...`, `we config permission-mode <mode>`, `we run --permission-mode ...`, `--full-access`/`--auto`/`--yolo` |
| Project trust | `/trust` | `we trust ...`, `--approve`/`--no-approve` |
| Masking | `/redaction`, `/preview-request` | `we redaction ...`, `we run --preview-request` |
| MCP | `/mcp` | `we mcp ...` |
| Keys | `/keys` | `we keys ...` |
| Sessions | `/session`, `/resume`, `/export`, `/import` | `we --resume`, `we session ...` |
| Working directory/project | `/cd [path]` | `we -C DIR ...`, `we --workdir DIR ...` |
| Extensions | `/ext list`, `/ext enable`, `/ext disable`, `/ext uninstall`, `/ext config` | `we ext list`, `we ext enable\|disable`, `we ext uninstall <name> --yes`, `we ext config ...` |
| Workspace index | `/idx build\|check\|stats\|search\|sym\|refs\|file\|map\|docs\|export` | `we idx build\|check\|stats\|search\|sym\|refs\|file\|map\|docs\|export` (`/idx mcp` is CLI-only: `we idx mcp`) |

The differences are presentation and interactivity: the TUI shows dialogs,
history and hints and asks for approval on each action; the
non-interactive CLI has no approving interface and denies actions that
require `ask`/approval (fail-closed) unless a rule or the `full-access`
mode covers them. Sessions, history, model, permissions and configuration
files are shared by the TUI and CLI. The full slash-command list is in the
"TUI" section and `/help`; CLI commands are in Appendix A.

## Installation

`we` is one static executable file. Install = copy `bin/we` into a directory on
`PATH` (for example `~/.local/bin`); no installer, mandatory configuration files or
external runtimes are required (zero-config).

```bash
make build
cp bin/we ~/.local/bin/we
we --version
```

Optional system-wide installation (root only): `sudo make install` (default
prefix `/usr/local`, overridden by `PREFIX=`/`DESTDIR=`) installs `we` into
`bin`, the external MCP servers into `share/we/mcp` (a bare command name is
looked up in `PATH`, then `~/.we/mcp` and `share/we/mcp`), extensions and
SKILLs into `share/we/{extensions,skills}`, man pages into `share/man/man1`,
documentation into `share/doc/we`; removal is `sudo make uninstall`.

### Sound input and output (Linux)

Sound in `we` is the optional `voice` extension (local dictation and spoken
answers); the `we` core needs no audio packages. For sound input and output
on Linux, including Debian/Ubuntu, install:

```sh
sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl
# optional native PipeWire player:
sudo apt install pipewire-bin
```

Player: `paplay` for PulseAudio/PipeWire-Pulse, `aplay` for ALSA or `pw-play`
for native PipeWire (select with `we say-player`). Put helper
`we-voice-helper` from `extensions/voice/voice_helper.py` on `PATH`, for
example `~/.local/bin/we-voice-helper`; `whisper-cli` with Silero VAD and the
`ggml-base.bin` and `ggml-silero-v6.2.0.bin` weights (cache `~/.cache/we-voice`)
are installed separately — read-aloud alone (`we say`, `we say-test`) does not
need them, while audio-file transcription (`/transcribe`, `we transcribe`)
needs them together with `ffmpeg`. Checks: `we-voice-helper doctor`, `we say-test`, `we voice-level`,
`we transcribe --help`; details in the `SKILL.md` of the `voice` extension. Declared capabilities of
the unique `~/.we/ext/voice` installation are granted automatically
(zero-config); the `/say-read` mode (`on`/`off`/`once`) is stored per workspace
in `~/.we/ext-state/voice.json`. Audio-file transcription:
`/transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] FILE` in
the TUI (the same form in the CLI — `we transcribe …`) locally transcribes a
regular WAV/FLAC file into a new UTF-8 file (default next to the input with a
`.txt` suffix) with progress and cancellation; an existing target is never
overwritten and the source stays unchanged. Speaking a text file into WAV
without playback — `/say --file FILE --out FILE.wav` (CLI `we say`).

## Quick start

The shortest path from an installed `we` to the first task in the TUI:

1. Build and install the executable (see "Installation").
2. Run `we` in the project directory:

   ```bash
   cd /path/to/project
   we
   ```

   On a TTY with no arguments `we` opens the TUI. With an empty
   configuration the TUI shows a setup warning and hints; run
   `/models` to configure a provider and model (interactive
   wizard, the key is entered hidden). The wizard is not started
   automatically; `/help` works first.
3. If the project contains `.we/`, `AGENTS.md`/`CLAUDE.md` or `agents/`,
   the TUI asks whether to trust it: type `y` or `n` (see "Project
   trust"). Project resources are not loaded without trust.
4. Describe the task in the editor and press Enter. When the agent needs
   a tool, the shared trust menu appears (`[approval] allow ...?`):
   `r` read-only / `w` read+write / `b` shell, then `1` once,
   `2` session, `3` project, `4` global; for `r`/`w` choose `c` (this
   resource only) or `a` (all files + subdirectories `**`). `d` denies,
   `Esc` goes back, `?` shows help. See "Action approvals in TUI".
5. Core TUI commands: `/help` (help), `/model` (active session model),
   `/config` (`config.yaml`), `/models` (providers/models), `/keys` (hot
   keys), `/mcp`, `/permissions`, `/trust`, `/auth`, `/redaction`.
6. For scripts or batch work use the CLI, for example:

   ```bash
   we run --mode json "run the tests and return JSONL events"
   ```

## First run and configuration

Without configuration, safe defaults apply: permission mode `chat`,
sensitive-data masking enabled, and no provider or model is preconfigured
(configuration is empty). Run `/models` in the TUI or
`we models` in the CLI to add a provider and model.

Settings and state are split into eight commands, one per file: `config` (`config.yaml`),
`models` (`models.yaml`), `keys` (`keybindings.yaml`), `mcp` (`mcp.yaml`),
`permissions` (`permissions.yaml`), `trust` (`trust.yaml`), `auth`
(`auth.yaml`), `redaction` (`redaction.yaml`). In the CLI they are
`we <command>`; in the TUI `/<command>`; without arguments on a TTY the
interactive tree of that file opens. A leaf path is given inside its own
command, without a prefix, matching the file schema exactly:
`we config theme`, `we config ui.lang`, `we config permission-mode`,
`we config limits.bash-timeout-ms`, `we config redaction.policy`,
`we config http-proxy`, `we models default-model`,
`we models providers.<name>.api`, `we keys app.model.select`,
`we mcp servers.<name>.url`, `we permissions user.rules[].effect`,
`we trust decisions.<workspace>.decision`,
`we auth entries.<provider>.type`. An optional leading `/` is accepted.
In separate TUI and CLI menus, `TAB`/`Shift+Tab` cycle candidates
with `(i/N)`, `Enter` opens/applies, `Esc` goes back/cancels without
writing, and typing filters. Old commands and aliases are inactive:
`we config models ...`, `we config get <branch:path>`, `/config models`,
`/config config ...` return an error with a hint to the canonical command
without executing it; the engine supports explicit aliases for possible
future activation by a separate decision.

Direct CLI forms (no `get`/`set` verbs): `we <command> <path>` reads,
`we <command> <path> <value>` writes (values with spaces need quotes; an
empty string is a value, not a reset), `we <command> unset <path>` resets;
`TAB` on a path hints the schema path, `TAB` on a value lists the allowed
values (`/config ui.lang <TAB>` -> `auto|ru|en`). `we config show [target]`,
`we config validate [target]`, and `we config reload`. Command operations:
`we config show|validate|reload`;
`we models list|add|edit|remove|provider|model|energy|calibrate`;
`we keys list|reset|--defaults|<action> <keys|default|disable>`;
`we mcp list|add|edit|remove|enable|disable|expose|probe|call|login|logout`;
`we permissions list|allow|deny|revoke|reset|read-all|all|mode`;
`we trust status|allow|deny|reset|list`;
`we auth status|set|login|logout|check|print-api-key|print-bearer-token`.
Secrets in `auth` and `mcp` are not shown by general `get`/`show`/`list`;
explicit credential output is only via `print-api-key`/`print-bearer-token`.

The interactive CLI mirrors the TUI master on the shared engine: on a
TTY `we models` without flags (or with `--interactive`) runs the
provider/model configuration steps (prefilled values, `Enter` keeps the
current value, `K/M` suffix sizes, hidden API-key input, pricing/energy
steps, default selector, probe; on the `provider` step `TAB` suggests
configured providers, and a new name can still be typed). On a TTY,
bare `we keys` opens the interactive keybinding editor. Without a TTY
and without `--interactive`, commands never wait for input and return an
error.

Create configuration:

```bash
we config init                    # ~/.we/config.yaml (YAML is the default)
we config init --format json      # JSON is the second format
we config path                    # configuration file path
we --genconf                      # YAML template to stdout
we config migrate                 # add new keys preserving values and comments
we config validate
we config edit                  # open $VISUAL/$EDITOR (default vi) and validate
we config reset                   # remove configuration files from the agent directory
```

File operations (`init`, `path`, `migrate`, `edit`, `reset`) stay in the
CLI as file maintenance; option and command operations are available in
both the CLI and the TUI. Global flags (`--agent-dir`, `-C`/`--workdir`,
`--tui-mode`, `--offline`, `--verbose`, `--log-level`, `--resume`) work
before a command; `-C DIR`/`--workdir DIR` changes the command working
directory (TUI `/cd` parity: `~`/`~/` expand, `~user` is rejected, the
target must be an existing directory, errors exit 2).

All `we` configuration files default to YAML; JSON is supported as the
second format (`config.json`, `auth.json`, `permissions.json`). An existing
JSON file is read and keeps its format when updated. Unknown configuration
keys produce a warning (shown by `we config validate/show`) and are preserved
on save; set `strict-config: true` or `WE_STRICT_CONFIG=true` to fail closed
with an error instead.

Project-owned YAML/JSON files use `kebab-case` keys and struct tags
(`config.yaml`, `models.yaml`, themes, extension manifests, redaction
libraries). Legacy `camelCase`/`snake_case` keys are accepted as read aliases
and rewritten to canonical `kebab-case` by `we config migrate` or on the next
save; values and comments are preserved.

### pi-compatible resource settings

`config.yaml` accepts pi-compatible resource keys and applies them at runtime
in `we run`, `we tui`, `we ext ...`, `we mcp ...` and `we doctor`:
`extensions.dir` and `paths.extension-dir` override the user extension
discovery directory (`extensions.dir` wins), `extensions.paths` adds explicit
local extension files/directories with `-e/--extension` semantics,
`extensions.sources` and `extensions.catalogs` add local discovery roots,
`extensions.enabled`/`extensions.disabled` filter enabled extensions together
with `extensions.yaml` (`disabled` wins; a non-empty `enabled` list enables
only those extensions), and `extensions.default-permissions` grants the listed
capability names (`fs`, `net`, `exec`, `secrets`, `model`, `agent`, `session`,
`storage`, `events`, `ui`, `config`) in addition to manifest permissions
(manifest entries win; unknown names warn and are ignored). Non-local sources
(`npm:`, `git:`, `http(s)://`, `ssh://`) are skipped with a warning because
`we` never fetches packages or runs Node (`D-48`). `paths.agent-dir` sets the
effective agent directory for resources, state, sessions and diagnostics when
`--agent-dir`/`WE_AGENT_DIR` is unset; the configuration file location itself
stays where it was loaded.

`packages` lists local package directories resolved relative to the agent
directory (with `~` and absolute paths supported): conventional `extensions/`,
`skills/`, `prompts/` and `themes/` subdirectories are discovered, a
`package.json` `pi` object (with simple `*` globs) is honored, `autoload: false`
skips automatic loading, and the per-package `extensions`, `skills`, `prompts`
and `themes` lists filter that package's resources. `skills`, `prompts` and
`themes` add explicit local resource paths for both `we run` and `we tui`.

### Providers and models

```bash
we models provider add local --api ollama --base-url http://localhost:11434
we models model add local llama3.1 --name "Llama 3.1" --tools
we models model default local/llama3.1
we models default-model last       # last selected model (last-model)
we models default-model default    # explicit default reference (no built-in model)
we models default-model auto       # first configured model in deterministic order
we models list
we models list --json
we --list-models local   # one-shot model search, same filters as we models list

# Wizard and credentials (secret read hidden or from stdin, never echoed or written to the configuration file)
we auth status --json       # provider credential status
we auth check --json        # verify configured provider credentials
echo "$OPENAI_API_KEY" | we auth set --provider openai --api-key-stdin
we auth print-api-key --provider anthropic   # explicit, never logs
echo "$OPENAI_API_KEY" | we models add \
  --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin
we models add ... --probe   # optional reachability probe after save (TUI wizard probes too)
```

In 0.0.1 the `auth` command manages API keys in `auth.yaml` (0600);
`we auth set`/`login` stores an API key, `print-bearer-token`
prints the effective key, `print-api-key` prints the API key. On a TTY
`set`/`login` prompts for the key with hidden input (no echo via
`internal/cliui.ReadSecret`); use `--api-key-stdin` for pipes;
`status`/`check` and general `show`/`list` never show secrets. In the
TUI secrets are entered hidden via `/auth`. OAuth flows for LLM
providers and refresh are deferred beyond 0.0.1 (`D-51`); MCP OAuth
remains per `D-35`.

Model reference: `provider/model[:thinking]`. Credentials live in
`~/.we/auth.yaml` (0600) or provider environment variables
(`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`,
or a custom `api-key-env`).

### Connecting a cloud or local model: three ways

There are three ways to give `we` access to a model; the result is the
same — the provider and model in `~/.we/models.yaml`, the key in
`~/.we/auth.yaml` (0600) or an environment variable.

#### TUI wizard

Start `we` and run `/models` (or `/models add`): the interactive
`Setup wizard` asks in order for `provider` (provider name; `TAB`
completes configured ones), `api` (`anthropic-messages`,
`openai-completions`, `google-generative-ai`, `ollama`), `base-url`,
`provider-proxy`, `provider-tls-insecure`, `model`, `proxy`,
`tls-insecure`, `name`, `context-window`,
`max-tokens`, `thinking`, `tools`, `api_key` (hidden input; empty keeps
the existing key), `pricing` (1 — cloud tariff, 2 — local energy, 3 —
skip), then `save` (`Y`/`last`/`default`/`auto`/`n`). `Enter` accepts
the suggested value in brackets, `Esc` cancels the step without writing;
after saving the wizard probes reachability and prints the result in the
transcript.

#### CLI commands

```bash
# opencode.ai — Anthropic Messages API
echo "$OPENCODE_GO_API_KEY" | we auth set --provider opencode-go --api-key-stdin
we models provider add opencode-go --api anthropic-messages \
  --base-url https://opencode.ai/inference/go/anthropic
we models model add opencode-go deepseek-v4.1-flash --name "DeepSeek V4.1 Flash" \
  --context-window 1M --max-tokens 32K --thinking --tools

# deepseek.com — OpenAI-compatible API
echo "$DEEPSEEK_API_KEY" | we auth set --provider deepseek --api-key-stdin
we models provider add deepseek --api openai-completions \
  --base-url https://api.deepseek.com
we models model add deepseek deepseek-chat --name "DeepSeek Chat" \
  --context-window 128K --max-tokens 8K --tools

# local OpenAI-compatible server on the LAN (example: bigpc and backpc)
we models provider add bigpc-q4 --api openai-completions \
  --base-url http://[fd00::20]:18020/v1
we models model add bigpc-q4 qwen4-35b-a3b --name "Qwen4-35B-A3B (bigpc)" \
  --context-window 256K --max-tokens 32K --thinking --tools
we models provider add backpc-q4 --api openai-completions \
  --base-url http://[fd00::21]:18030/v1
we models model add backpc-q4 qwen4-35b-a3b --name "Qwen4-35B-A3B (backpc)" \
  --context-window 128K --max-tokens 32K --thinking --tools

# default model and checks
we models default-model opencode-go/deepseek-v4.1-flash
we models list
we auth check
```

#### Editing models.yaml and auth.yaml

The same result is achieved by editing the files by hand (format follows
the go doc comments; `we config validate` checks the schema):

```yaml
default-model: deepseek/deepseek-chat
providers:
  opencode-go:
    api: anthropic-messages
    base-url: https://opencode.ai/inference/go/anthropic
    models:
      deepseek-v4.1-flash:
        name: DeepSeek V4.1 Flash (opencode.ai)
        context-window: 1000000
        max-tokens: 32768
        thinking: true
        tools: true
  deepseek:
    api: openai-completions
    base-url: https://api.deepseek.com
    api-key-env: DEEPSEEK_API_KEY
    models:
      deepseek-chat:
        name: DeepSeek Chat (deepseek.com)
        context-window: 128000
        max-tokens: 8192
        tools: true
  bigpc-q4:
    api: openai-completions
    base-url: http://[fd00::20]:18020/v1
    models:
      qwen4-35b-a3b:
        name: Qwen4-35B-A3B (bigpc, LAN)
        context-window: 262144
        max-tokens: 32768
        thinking: true
        tools: true
  backpc-q4:
    api: openai-completions
    base-url: http://[fd00::21]:18030/v1
    models:
      qwen4-35b-a3b:
        name: Qwen4-35B-A3B (backpc, LAN)
        context-window: 131072
        max-tokens: 32768
        thinking: true
        tools: true
```

Cloud provider keys live in `~/.we/auth.yaml` (0600), one entry per
provider (`opencode-go`, `deepseek`):

```yaml
deepseek:
  type: api_key
  key: <secret>
```

Instead of `auth.yaml` you can set an environment variable (`api-key-env`
or the standard `DEEPSEEK_API_KEY`/`OPENCODE_GO_API_KEY`). Local
OpenAI-compatible servers on the LAN usually need no key; the addresses
`[fd00::20]`/`[fd00::21]` and names `bigpc`/`backpc` are illustrative
placeholders. `we models list` and `we auth check` show the result without
secrets.

#### Zero-config local model

When `~/.we/models.yaml` has no configured models, `we` picks a local LLM on
loopback and registers the provider `local`:

1. Ollama — probes `GET /api/tags` on `WE_OLLAMA_URL` (default
   `http://127.0.0.1:11434`);
2. OpenAI-compatible server (llama.cpp) — probes `GET /v1/models` on
   `WE_LLAMACPP_URL` (default `http://127.0.0.1:8080/v1`);
3. A running `we-minillm` — probes `GET /v1/models` on `WE_MINILLM_URL`
   (default `http://127.0.0.1:11435`); a server answering with
   `owned_by: we-minillm` is reused and no second process is started;
4. `we-minillm serve` — spawned as a child process only when `we-minillm` is
   not running, the `we-minillm` executable (`WE_MINILLM_BIN`, next to `we`
   or in `PATH`) and the weights `WE_MINILLM_MODEL`, or the newest catalog
   `*.gguf` in `<agentDir>/models` / `~/.we/models` (`Qwen3-0.6B-Q4_K_M.gguf`,
   `Qwen3-1.7B-Q4_K_M.gguf`, `Qwen3-4B-Q4_K_M.gguf`), exist.

`WE_LOCAL_LLM` selects the mode: `auto` (default), `off` (disable the
automatic fallback), `ollama`, `llamacpp`, `minillm`. Only loopback
addresses are probed. When the selected source is `we-minillm` (already
running or spawned), `default-model` (when empty) is filled with
`we/minillm` and the model is available as the runtime pseudo-model
`we/minillm`; Ollama and llama.cpp sources still register the provider
`local/<model>`.

```bash
make build-minillm                  # bin/we-minillm (separate module, Linux only)
we-minillm models                   # model catalog: qwen3-0.6b, qwen3-1.7b, qwen3-4b
we-minillm download                 # Qwen3-0.6B Q4_K_M weights (Apache-2.0) to ~/.we/models
we-minillm download -model qwen3-1.7b
we-minillm serve                    # OpenAI-compatible API on 127.0.0.1, context 16384
```

`we-minillm download` prints the source URL, size, SHA-256 and target path;
on failure it prints manual download instructions (the same URL, target and
`sha256sum` check) so the file can be fetched with `curl`/`wget` (optionally
via a proxy) and placed into the models directory.

#### Explicit choice of `we/minillm`

The runtime pseudo-model `we/minillm` (provider `we`, API
`openai-completions`, context 16384 by default) lives only in process
memory: it is never written to `~/.we/models.yaml` and never appears in
`/model`, `/models` or `we models list`; the provider name `we` is reserved
in `models.yaml`. The pseudo-model resolves only while `we-minillm` is
available (already running or startable from the executable file and the weights).

```bash
we minillm               # availability of we/minillm and we-minillm (exit 0/1)
we run --minillm "..."   # explicitly select we/minillm regardless of models.yaml
we tui --minillm         # same for the TUI
we run --minillm --minillm-full --minillm-context 16384 "..."
```

- `/minillm [on|status|off] [-c N|--context N] [--full]` in the TUI: `on` or
  no arguments activates `we/minillm` in the current session (starting
  `we-minillm serve` with the requested context when needed); `status`
  reports availability without starting a process; `off` returns to the
  configured default model; `models.yaml` and `last-model` are not modified.
- **Compact prompt profile by default.** While `we/minillm` is active, `we`
  does not send `AGENTS.md`/`CLAUDE.md`, the skill catalog or tool schemas —
  the static prompt is ~0.7K tokens instead of ~9.7K (it includes a short
  bilingual we self-help reference: cloud model setup, state files, TUI
  commands and `we handbook`); `--full` (TUI) or `--minillm-full`
  (`we run`/`we tui`) restores the full prompt.
  `-c N`/`--context N` and `--minillm-context N` (512..32768) set the context
  window (default 16384; an already running server keeps its own).
- **Download only with consent.** When the `we-minillm` executable exists but
  the weights are missing, `/minillm` asks `y/N` (`y` — the default model,
  number `2`/`3` — `qwen3-1.7b`/`qwen3-4b`, `n` — skip); the first `we tui`
  launch with an empty `models.yaml` asks the same question once.
  Non-interactive `we run` never downloads the weights.
- `WE_LOCAL_LLM=off` disables only the automatic fallback: explicit
  `/minillm`, `we minillm` and `--minillm` keep working.
- `we-minillm` accepts the model id `minillm` as an alias of the served
  model (`/v1/chat/completions` and `/v1/models/minillm`); `/v1/models`
  includes the `context_window` field.
- `make install` builds and installs `we-minillm` next to `we`
  (`$(BINDIR)/we-minillm`), `make uninstall` removes it (Linux only); a
  spawned `we-minillm` is terminated when `we` exits, an already running
  one is reused and not stopped; `we run --preview-request --minillm` does
  not spawn a process.

### HTTP and SOCKS5 proxies

Proxies can be set globally (`http-proxy` in `config.yaml`), per provider
(`providers.<name>.proxy`) or per model
(`providers.<name>.models.<id>.proxy`); priority: model > provider >
global, and an empty value inherits the next level. Formats:
`http://user:password@host:port` (default port 3128) and
`socks5://user:password@host:port` (default port 1080); an anonymous proxy
omits `user:password@`. Without any configured proxy,
`HTTP_PROXY`/`HTTPS_PROXY`/`NO_PROXY` apply. TUI `/models` and `/config`
show the formats and default ports and never echo the password.

```bash
we config http-proxy http://user:password@proxy.example:3128
we models provider edit cloud --proxy socks5://user:password@proxy.example:1080
we models model edit cloud gpt-4o-mini --proxy http://127.0.0.1:3128
we models add --provider cloud --model gpt-4o-mini --proxy socks5://127.0.0.1:1080
```

### TLS verification for a self-signed gateway (`tls-insecure`)

When an internal LLM gateway is reachable only over HTTPS with a
self-signed certificate, certificate verification can be disabled
**explicitly** for one provider or model: the boolean key `tls-insecure`
(default `false`) in `models.yaml` — `providers.<name>.tls-insecure` and
`providers.<name>.models.<id>.tls-insecure`. The effective value is
provider OR model (the provider flag is inherited by its models). There
is no global key in `config.yaml` and no environment variable; the flag
applies only to LLM requests of that provider/model (not to
`web_search`/`web_fetch` or MCP). When enabled, `we` logs a warning and
`we doctor` reports it, and `we models list --json` shows `tls-insecure`.

```bash
we models provider edit gw --tls-insecure
we models model edit gw gpt-6.3-astra --tls-insecure
we models add --provider gw --model gpt-6.3-astra --provider-tls-insecure --tls-insecure
we config models.providers.gw.tls-insecure true
we config unset models.providers.gw.tls-insecure
```

### Model pricing and energy

Cloud model prices and local model energy parameters are stored in
`models.yaml` (and exposed by `we models list --json`): `input-cost`,
`output-cost`, `cache-read-cost`, `cache-write-cost` — price per 1M tokens;
`currency` — currency code (USD by default); `power-watts` — GPU/CPU or
measured power; `energy-price-kwh` — electricity price per kWh;
`energy-j-per-token` — calibrated energy in joules per token. Set fields
with `we models model add|edit` flags (or `we models add|edit`),
the interactive `/models` wizard, or `we models energy`
and `/models energy`. The `/models` wizard also asks
optional `context-window` (tokens), `max-tokens` (max output tokens),
`thinking` and `tools` (boolean capabilities); sizes accept `K`/`M`
suffixes case-insensitively (for example `130K`, `1M`, `1.5M`) in the
wizard and in `we models model add|edit`/`we models add|edit`
flags. For a new model `context-window`/`max-tokens` show defaults
`131072`/`32768` in brackets — `Enter` accepts them, while `0`/`none`/`-`
leaves the field unset; `thinking`/`tools` default to `false`, `Enter`
accepts the shown value, and explicit `true`/`false` sets/clears the
capability. Existing models are prefilled with current values (`Enter`
keeps them). Pricing prompts explicitly mean price per 1M tokens (not the
context window). Running `/models` again (or `/models edit`)
edits the current model: prompts are prefilled with current values, `Enter`
keeps the old value, a new value updates only that field, an empty API key
keeps the existing credential, and a `last`/`default`/`auto` selector is
preserved on `Enter`. Calibration `we models calibrate`
runs a deterministic needle benchmark, verifies the answer, computes the
median `power-watts × duration / total_tokens`, and saves it to
`models.yaml`. When `energy-j-per-token` is set, energy is computed from
tokens and takes precedence over `power-watts`; with `energy-price-kwh`
energy is converted to currency. For cloud models calibration duration
includes network latency, so it is intended for local models.

```bash
we models model add cloud m1 --input-cost 0.30 --output-cost 1.20 --currency USD
we models energy backpc-q4/qwen4-35b-a3b --power-watts 220 --energy-price-kwh 0.15 --currency USD
we models energy backpc-q4/qwen4-35b-a3b --energy-j-per-token 4.2
we models calibrate backpc-q4/qwen4-35b-a3b --power-watts 220 --runs 3
```

| Field | Purpose |
|---|---|
| `input-cost`, `output-cost`, `cache-read-cost`, `cache-write-cost` | price per 1M tokens (input, output, cache read/write) |
| `currency` | currency code for cost accounting (USD by default) |
| `power-watts` | power used to estimate energy from call duration |
| `energy-price-kwh` | electricity price per kWh |
| `energy-j-per-token` | calibrated energy per token (J/token) |

### Resource limits

Configurable limits live under `limits` in `config.yaml` and can be changed
with `we config limits.<key>` (read), `we config limits.<key> <value>`
(write) and `we config unset limits.<key>` (reset):

```yaml
limits:
  bash-timeout-ms: 30000          # default shell timeout (timeout_ms may lower/raise up to 10m)
  bash-max-output-bytes: 65536    # captured shell output cap (streamed into a bounded buffer)
  read-max-bytes: 262144          # read tool cap
  search-max-lines: 200           # grep match cap
  llm-timeout-seconds: 90         # provider: total budget (non-streaming), header/idle budget (streaming)
  extension-timeout-seconds: 5    # extension start/register/invoke timeout
  session-max-tokens: 0           # 0 = unlimited; stops the run with a clear error
  session-max-cost: 0             # 0 = unlimited (configured currency)
  session-max-duration-seconds: 0 # 0 = unlimited wall-clock cap
  parallel-subagents: 4           # concurrent agent tool calls (1 = sequential)
  bash-memory-mb: 0               # 0 = unlimited; ulimit -v for shell commands
  bash-process-max: 0             # 0 = unlimited; ulimit -u for shell commands
  bash-file-size-mb: 0            # 0 = unlimited; ulimit -f for shell writes
```

`limits.llm-timeout-seconds` (or `timeout.request-ms`) sets the total budget
for a non-streaming request and, for streaming, the base connect/response-header
and idle budget between stream events: an active stream with incoming deltas
is not cut by total elapsed time; `timeout.connect-ms` bounds connect/TLS,
`timeout.idle-ms` bounds silence between events (0 = request budget), and
`timeout.header-max-ms` caps response-header timeout escalation (0 = 300000 ms).
A response-header timeout before the first bytes/deltas is retried within
`retry.max-retries` (default 2) with backoff/cancellation; after each
header timeout the header budget doubles up to `timeout.header-max-ms`
(default 300000 ms = 300 s); stream idle and errors after the first delta
are not retried. `max-steps` is a soft step checkpoint: reaching the window continues
productive work automatically in the next tool-enabled window (status
`Step checkpoint (...)`), instead of stopping; hard limits are
`session-max-tokens`/`cost`/`duration`, tool limits, progress stall, a
provider error after retries, and user abort. Every run finishes with a typed
outcome (`completed`, `progress_stall`, `budget_exhausted`, `session_limit`,
`provider_error`, `protocol_error`, `user_aborted`, `error`) persisted in the
session (`run-outcome`); provider errors are classified at the
`internal/llm` boundary.

After short retries, provider auto-resume retries only the current prepared request
when the provider is temporarily unavailable and no output (including hidden thinking,
tool fragments or usage) was received. It does not rerun tools, continue an interrupted
stream or recover a stopped process. A provider may charge for more than one attempt.
Local waits default to 1, 2, 4, then 5 minutes; a later server retry time takes priority.
CLI and RPC without another deadline admit retries for up to 15 minutes from the
first eligible failure in a turn. Already admitted requests keep their normal timeouts.
TUI waits can be cancelled with Esc (return to the main tab first if observing a child),
CLI with Ctrl+C, and RPC with `abort`. Text status goes to stderr; JSONL/RPC use
`retry` with `phase: provider_auto_resume`.

In the user configuration only, `provider-auto-resume.delay` and `provider-auto-resume.max-delay`
accept durations with units (1s to 24h, initial delay no greater than the maximum).
Omission, numeric `0`, and strings `"0"` and `"0s"` select the respective 1m/5m defaults.
To opt out, run `we config config:provider-auto-resume.disable true` or
`/config provider-auto-resume.disable true`, then restart `we`; `reload` is not enough.
`retry.enabled: false` disables both short and long retries. A server-directed wait
above 30 seconds skips the short retry, even if `retry.max-delay-ms` or
`retry.provider.max-retry-delay-ms` is set higher. The next eligible phase honors
that deadline without shortening it. The independent `auto-continue-at-usage-limit`
option remains off unless enabled explicitly.

## Running tasks

```bash
we -p "explain the project structure"
we run "run the tests and fix failures"
we run --model local/llama3.1 --auto "clean up the code"  # --auto = full-access
we run -c "continue the previous session"
we run --no-session "one-off question"
we run @README.md "summarize this file"  # @file and stdin prompt input
we run --system-prompt prompt.txt --append-system-prompt "Be concise" "question"
we run --tools read,grep "question"  # allowlist; -bash / --exclude-tools; --no-tools
we run --no-context-files "question"  # skip project AGENTS.md/CLAUDE.md files
we run --mode json "emit JSONL events"  # machine-readable output (JSONL only on stdout)
# RPC: JSONL initialize/prompt/abort/shutdown commands on stdin, responses/events on stdout
# In TUI, Anthropic/OpenAI responses stream incrementally (thinking/text preview; --mode json emits message_update)
```

In terminal output (TTY) the `we run` answer Markdown is rendered to the
terminal width, including Mermaid Unicode art per `markdown.mermaid`; in
pipes, files and `--mode json`/`rpc` the original text is printed without
rendering. When an extension subscribed to `response_presented` starts a local
task (for example spoken answers after `we say-read on`), a one-shot CLI run
waits up to 5 minutes for it to finish so playback is not cut off by exit.

Several commands in one command line run sequentially through `-then`/`--then`
(one or two leading dashes, as the Go `flag` package accepts):
`we say-read once --then say-test`. When a command returns a non-zero exit
code, the next one does not run; the final exit code is the code of the first
failing segment. After `--` the `-then`/`--then` token is an ordinary argument.

Long options of built-in CLI commands and TUI slash commands follow the Go
`flag` package convention: one or two leading dashes are equivalent
(`-html` is the same as `--html`, `-path FILE`/`-path=FILE` as
`--path FILE`/`--path=FILE`). A single `-` remains an operand and `--` ends
option parsing.

### System prompt

The core assembles the system prompt from sections in a fixed order:

1. Preamble — role, the “read before editing” rule and the concise summary rule.
2. `# Tools` — short rules for the tools actually available; tool schemas are not duplicated (they live in the request `tools` field).
3. `# Project instructions` — the contents of `AGENTS.md`/`CLAUDE.md` from the working directory upward; `--no-context-files` disables them.
4. The `--append-system-prompt` addition (when set).
5. `# Skills` — the `<available_skills>` catalog with each skill name, description and location when the `read` tool is available.
6. `# Model` — one line with the model name, id and provider.
7. `# Environment` — `Working directory`, `Platform`, `Date` (`YYYY-MM-DD`). Only the main TUI session with an available inline-image protocol appends one short hint here: the `![alt]` syntax with a path or URL in parentheses, the exact protocol and formats — Kitty graphics supports PNG only, iTerm2 supports PNG/JPEG/GIF — and that other formats are not displayed; in fullscreen it also mentions loading a web image by click or `Alt+I`. Without graphics support, in CLI/RPC and for subagents this line is absent — the system prompt is not extended with image instructions. The main TUI session (fullscreen and regular) also adds one short rendering hint: Mermaid diagrams in fenced `mermaid` blocks are rendered (with `markdown.mermaid: off` the hint is absent). When the terminal width is known the hint also states the actual number of columns and a layout rule: at `100` columns or more horizontal (LR) diagram layouts fit, below it vertical (TD) layouts and short labels are preferred; until the first draw the width is not mentioned. Markdown and LaTeX math are rendered as well, but are not mentioned in the prompt because models already emit them without a hint (protocol `0091`). In CLI/RPC and for subagents the rendering hint is absent; `--system-prompt` replaces both hints.
8. `# Redaction` — the substitution contract when masking is enabled: pass substitutions verbatim in tool arguments and do not try to guess or invent values.

`--system-prompt` replaces the built-in block (items 1–3, 6–7) while keeping the addition, skills and `# Redaction`. The exact request without sending it is shown by `we run --preview-request` in the CLI and `/preview-request` in the TUI.

Startup tools can be configured with `tools.default-tools` (or the pi-compatible top-level `default-tools`): plain tool names replace the built-in selection, `+name`/`-name` entries add or remove tools and cannot be mixed with plain names; `tools.allow`/`tools.deny` adjust the selection, while `--tools` overrides or adjusts it per run (`we config tools.default-tools read,bash`).

By default permission mode is `chat`: no tool (read/write/shell/network/
extensions) runs without explicit approval. In the interactive TUI
(`we tui`) each action offers: once (`o`), until session end (`s`), for this
project (`p`), globally (`g`), or deny (`d`); see "Agent access rights to
host resources" for details. Non-interactive runs without an approver fail
closed.

## Agent access rights to host resources

The agent acts on behalf of the user, so access to host resources (files,
shell commands, the network, extensions and MCP) is restricted and requires
approval by default. Permissions are shared by the TUI and CLI; rules and
settings can be inspected and changed in both interfaces.

### Permission modes

| Mode | Allowed without approval | When to use |
|---|---|---|
| `chat` (default) | nothing; every tool requires an explicit rule or approval | first steps, untrusted projects |
| `ask` | workspace reads (`read`, `grep`, `find`, `ls`, `idx`, `handbook`) | exploring and reading code |
| `accept-edits` | workspace reads and edits (`write`, `edit`) | active coding, commands still ask |
| `full-access` | all tools without approvals; the privilege guard and managed policy still apply | deliberately, in an isolated environment |
| `all` | same as `full-access` | short directive alias for `full-access` |
| `read-all` | same as `ask`: all reads (`read`, `grep`, `find`, `ls`, `idx`, `handbook`) without approval, writes/commands still ask | short directive alias for `ask` |

The mode can be set as follows:

- in the TUI: `/config permission-mode <mode>` persists and immediately applies the mode (the same setting is available in the `/config` tree);
- in the CLI: `we permissions mode <mode>` and `we config permission-mode <mode>` persist `permission-mode`, `we run --permission-mode <mode>` and `we tui --permission-mode <mode>` set the run mode; `--full-access`, `--yolo` and `--auto` mean `full-access` for the run (with a warning);
- mode aliases: `read-all` equals `ask`, `all` equals `full-access`; they are accepted in `--permission-mode`, `we permissions mode`, `we config permission-mode`, `WE_PERMISSION_MODE` and the `permission-mode` configuration key (normalized to `ask`/`full-access` in configuration);
- the `WE_PERMISSION_MODE` environment variable overrides the mode for a run;
- `we config permission-mode` (read/write/`unset`) accepts the same values and aliases.

### Action approvals in TUI

When the selected mode or a rule requires approval, the TUI opens the shared
trust menu with `[approval] allow <tool> "<resource>"?`:

- access: for `read/grep/find/ls/idx/handbook` choose `r` read-only or `w` read+write;
  for `write/edit` read+write is selected automatically; for `bash` shell
  is selected automatically (no files step);
- scope: `1` once (current call only), `2` session, `3` project
  (`~/.we/permissions.yaml`), `4` global (all projects);
- files (read/write only, not `1`): `c` this resource only (the exact
  resource from the current request), `a` all files and subdirectories
  (`**`);
- `d` denies, `Esc` goes back, `?` shows the complete in-TUI help;
  hotkeys in the menu itself, in that help (`r`/`w`/`b`, `1`..`4`,
  `c`/`a`, `d`, `Esc`, `?`, `l`/`x`/`0`/`m`) and the trust prompt `y`/`n`
  answers are highlighted with contrasting theme colors (bold `accent`
  for menu/help keys, `success`/`error` for `y`/`n`); the colors come
  from the active theme, and plain/`NO_COLOR` stays readable without
  ANSI.

Coverage and scope of the trust menu:

- `1` once allows only the current call and is never persisted.
- `2` session stores the rule in memory until the session ends.
- `3` project stores the rule for the current workspace in
  `~/.we/permissions.yaml`.
- `4` global stores the rule for all user projects.
- `r` read-only covers `read/grep/find/ls/idx/handbook`; `w` read+write covers those
  plus `write/edit`; `b` shell covers `bash`.
- For `r`/`w` with scope `2`/`3`/`4`: `c` grants only the exact resource
  from the request (for example `src/a.txt` or `src`), without other files
  or subdirectories; `a` grants `**` — all files and subdirectories of the
  workspace/project unconditionally within the selected scope (`4` global
  covers all user projects).
- For `bash` there is no files step: scope `2`/`3`/`4` grants `bash *`
  (all bash commands) for session/project/global; commands run in the
  project workspace and its subdirectories (`4` global covers all user
  projects). `1` runs only the current command once.
- Hard-deny guards and managed policy still apply; project
  `.we/permissions.yaml` can only narrow permissions.

`/permissions` opens the rules command (`permissions.yaml`)
(`list|allow|deny|revoke|reset|read-all|all`); approval answers show the
chosen scheme and apply it through the same service, so the next matching
call does not ask again.

In a non-interactive run (`we run`, redirected input) there is no one to
approve, so actions requiring `ask` are denied (fail-closed): define an
`allow` rule, select a suitable mode, or use `--full-access`.

### allow/ask/deny rules and scopes

A rule specifies a tool (name or `*`/`?` wildcard), a resource (command,
path, host; wildcards) and an effect: `allow` permits without asking, `ask`
asks, `deny` blocks. When several rules match, precedence is `deny` > `ask`
> `allow`. Storage scopes:

- `once` — one call only (never written to disk);
- `session` — until the end of the current session (in memory);
- `project` — for one workspace (canonical path) in `~/.we/permissions.yaml` (`permissions.json`, 0600);
- `user` — for all user projects (same store).

Short directives for typical work:
`we permissions read-all` and `we permissions all` (the same names
work as an argument of `allow`/`deny`/`revoke` and in the TUI
`/permissions read-all`/`all`).
`read-all` expands to `allow` rules for `read`, `grep`, `find`, `ls`, `idx`, `handbook` with
resource `**` (all workspace files and subdirectories); `all` covers all
built-in tools (`read`, `write`, `edit`, `bash`, `grep`, `find`, `ls`, `idx`, `handbook`)
with `**`. The scope is set by `--scope session|project|user` (default
`project`); `revoke read-all`/`all` removes such rules, `deny` creates
denials. The `idx` tool is registered only while at least one enabled index
provider is active; see the Workspace index section.
Guard hard-denies (secrets, protected paths, privilege escalation)
and managed policy still apply; use the `all`/`full-access` mode with a
warning to bypass guards completely.

The project-local `.we/permissions.yaml` (after trusting the project) may
only narrow permissions: it accepts `deny`/`ask`, while `allow` rules are
ignored. Managed policy has the highest priority and overrides user and
project rules and `full-access`; project `permission-mode` and `redaction`
can only tighten user settings.

In the TUI:

- `/permissions list` shows the workspace, mode and rules with their source;
- `/permissions allow read README.md` and `/permissions deny bash "rm -rf *"` add a rule (default scope `project`);
- `/permissions read-all` and `/permissions all` grant a directive (all reads or all built-in tools on files and subdirectories `**`);
- `/permissions revoke <id|tool> [resource]` and `/permissions reset [scope]` remove or reset rules (`--scope session|project|user`);
- `/config permission-mode <mode>` persists and applies the mode (including `full-access`; with a warning).

The CLI provides the same operations through the `we permissions` command:

```bash
we permissions list                 # active rules and sources
we permissions allow read README.md
we permissions allow bash "git status *" --scope project
we permissions deny bash "rm -rf *"
we permissions revoke bash "git status *"
we permissions reset --scope project
we permissions mode full-access     # or chat|ask|read-all|accept-edits|full-access|all
we permissions read-all             # read/grep/find/ls/idx/handbook on all files and subdirectories
we permissions all --scope session  # all built-in tools on files and subdirectories
we permissions revoke read-all
```

### Workspace boundaries and guardrails

The working directory is the workspace root; file tools are confined to it
and symlink escapes are blocked. Even with an explicit approval (except
explicit `full-access`) the following are denied:

- writes to protected paths: `.we/`, `.git/`, rules and instructions (`AGENTS.md`, `CLAUDE.md`, `*.rules`), hooks, CI (`.github/workflows`, GitLab CI), secrets (`.env`, `*.pem`, `*.key`, `id_rsa*`, `auth.yaml`);
- reads of known secret paths (`~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/.config/gcloud`, keychain);
- destructive commands (`rm -rf`, `dd`, `mkfs`, `git reset --hard`, `git push --force`, history rewriting);
- network and exfiltration commands (`curl`, `wget`, `nc`, `ssh`, `scp`, etc.) by default; cloud metadata, privileged sockets and SSH/credential helper access are blocked;
- dynamic/obfuscated constructs (`base64 -d`, `| sh`, `$(...)`, backticks) require explicit approval or `full-access`.

The built-in `bash` privilege guard (`su`, `sudo`, `doas`, `pkexec`, etc.)
starts ON even in `full-access`. Use `we --priv-guard-off` on a terminal,
`we tui --priv-guard-off`, or `we run --priv-guard-off <prompt>` to start
with it OFF. In the TUI, `/priv-guard` and `/priv-guard status` report the
state without changing it, `/priv-guard off` turns it off with a warning, and `/priv-guard on`
restores it for subsequent shell calls. There is no configuration key and
the setting does not survive restart. Disabling it neither grants tool
approval nor bypasses managed policy or the OS sandbox; the shell tool does
not provide an interactive TTY for password prompts. Uninspectable shell
syntax is rejected when the privilege guard is ON, even in `full-access`.

Shell commands run in a sanitized environment (secrets and `WE_*`
removed) with time/output/memory/process limits (see "Resource limits");
the process tree is terminated on limit exceedance or cancellation.

### Project trust

Project resources (`.we/`, `.we/config.yaml`, `.we/models.yaml`,
`.we/permissions.yaml`, `.we/mcp.yaml`, `.we/ext`, `.we/skills/`,
`.we/prompts/`, `agents/`, `AGENTS.md`/`CLAUDE.md`) are untrusted until
the user decides and are loaded only after trust. This protects against
instructions and rules from a foreign repository.

- In the TUI, startup in a project with such files prompts for trust: `y` trusts, `n` denies; later use `/trust status|allow|deny|reset|list` (the `/trust` command).
- In the CLI: `we trust status|allow|deny|reset|list` (the decision is stored in `~/.we/trust.yaml`/`trust.json`); one-run flags are `--approve` (`-a`) to trust and `--no-approve` (`-na`) to deny without writing the store.
- The `default-project-trust: ask|trusted|denied` setting (default `ask`) controls behavior without a stored decision; `/config default-project-trust <value>` or `we config default-project-trust <value>`.

### Managed policy

The administrator policy has the highest priority: `/etc/we/policy.yaml`
(JSON when the extension is `.json`) or a path from `WE_MANAGED_POLICY`.
It overrides user and project rules and even `full-access`: it can cap
`permission-mode`, deny tools and resources, require an OS sandbox and run
a fail-closed hook before a tool call.

```yaml
version: 1
permission-mode: ask          # mode cap
deny-tools: [bash]            # deny tools completely
deny-resources:
  - tool: read
    resource: "~/.ssh/**"
require-sandbox: true         # fail closed without a sandbox
tool-call-before:
  command: "/usr/local/bin/we-policy-hook"
  timeout-seconds: 5
```

`we permissions list` and the `/permissions` command show
`managed` rules; CLI and TUI reject raising the mode above the cap. An
unreadable or invalid policy file is fail-closed.

### Network, sandbox and extensions

- OS sandbox: when Linux bubblewrap is available (`linux-bwrap`), shell commands run with a read-only root, write access only to the workspace, private `/tmp`, `/proc`, `/dev`, no network (unless allowed) and masking of `~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/.we`, `~/.config/gcloud`; `we doctor`/`we diag` report `sandbox.kind` (`linux-bwrap` or `none`).
- Go/Python extensions run inside Linux bubblewrap with a sanitized environment and network only when the manifest explicitly permits it; without bubblewrap they are unavailable. Lua extensions run in the pure-Go `gopher-lua` sandbox without `os/io/require`; `we.fs`/`we.exec`/`we.secrets` enforce manifest permissions.
- MCP servers and their tools follow the same permission and approval rules as built-in tools; project `.we/mcp.yaml` is loaded only after trust.
- The network is disabled by the `--offline` flag or `WE_OFFLINE=1`: non-loopback provider HTTP requests and MCP server startup are blocked; network shell commands are denied by default (see above).
- Subagents inherit the parent's permission mode, rules, guardrails, sandbox and workspace and cannot expand its permissions; nesting is limited by `subagent-max-depth`.
- Resource limits from the `limits` section (time/output/memory/processes) and data masking before sending to the LLM also constrain host resources (see "Resource limits" and "Sensitive-data masking").

### Audit, snapshots and diagnostics

- `~/.we/audit/audit.jsonl` (0600, directory overridden by `WE_AUDIT_DIR`) — append-only journal of normalized tool decisions (argument/resource digests, mode, rule, approver, result), subagent runs and security changes; raw arguments and secrets are never stored. View/export: `we audit list [--decision ...] [--json]`, `we audit export <file> [--format json]`, `we audit path`.
- `~/.we/snapshots/<id>/` (0600) — pre-change file snapshots for `write`/`edit`; `we snapshot list` and `we snapshot restore <id>` revert a change (or remove a created file).
- `we diag --output FILE` creates a diagnostic bundle (version, platform, settings summary, credential presence without values, sandbox kind, recent audit entries) without secrets or session contents; `we doctor` checks configuration, providers, permissions, trust and paths.

### Logs and telemetry

- No telemetry: `we` collects and sends no analytics.
- `xlog` defaults to `tint`. Use `-log-format=logfmt` for the previous format or `-log-format=json` for JSON records. All `xlog` options use `-log-*` or `--log-*` (globally or on `run`/`tui`); command flags override global flags, then `WE_LOG_*`, `logger.yaml`/JSON and `config.yaml`. `--verbose` selects debug unless an explicit level wins. Example: `we -log-level=error "Hello"`.
- In `tint` format, terminal output and the TUI transcript use color by default. Core log files are plain unless you explicitly enable color with `-log-color=true` or `WE_LOG_COLOR=true`; use `-log-color=false` or `WE_LOG_COLOR=false` to turn off color on terminal output and in the transcript. Lua extension log files never use color.
- Logs go to stderr or, in interactive TUI, to the transcript, not the conversation. `WE_LOG_FILE` or `-log-file` selects a private (0600) rotated file instead. Protocol stdout is reserved; stdout-only formats and unsafe file modes are rejected. Prompts, credentials and tool argument values are not logged.

`logger.yaml` or `logger.json` in the agent directory holds the native `xlog.Config` fields. Use `rotate` (`enable`, `max-size` in MB, `max-age` in days, `max-backups`) for core file rotation. Debug diagnostics for tool starts list declared argument names only, not values.

## Sensitive-data masking

The default policy is `redaction.policy: ask`: before every provider request
candidates are checked (secrets/tokens/passwords/keys, email, phones, full
names, addresses, GPS, passports/SNILS/INN, cards and bank details,
logins/usernames, URLs with credentials or secret parameters, absolute paths
outside the workspace). When candidates are found the request is **not
sent** until the user decides in the shared approval-style menu: `m` — mask
and send, `a` — send as is, `d`/`Esc` — cancel sending; then scope `1 once`
(this request) / `2 session` / `3 project` (this workspace) / `4 global`
(all projects). `m`/`a` with scope `2/3/4` sets `maskAll`/`sendAll`: no
more questions in that scope without globally disabling redaction.
`project`/`global` decisions are stored on the user side
(`~/.we/redaction.yaml`, 0600, keyed by canonical workspace); project
`.we/config.yaml` may only narrow (`ask`/`mask`), never `send`; `session`
lives in memory. Without an interactive approver, `ask` fails with an
explicit error (reason: no interactive approver, candidate kinds and the
`--redaction-policy mask|send` hint) without calling the provider; explicit
`mask`/`send` policies need no dialog. `we run --redaction-policy
ask|mask|send` overrides the policy for this run only (never persisted;
`send` warns) — convenient for CI/benchmarks without editing
`~/.we/config.yaml`. The `ask` menu locally shows up to four distinct
"what is replaced -> what replaces it" pairs per candidate kind without
asterisk masking — for example `PASSWORD: "old-value" -> "new-value"`; `m`
sends exactly the shown replacements, while `a` sends raw values without
replacement. The pairs exist only in this local dialog and are never written
to the transcript, session, audit or logs. `we redaction status` prints `redaction:
enabled`, `effective-policy` and `effective-source: user|project` (a
project entry narrowed the user policy).

Operational context is neither masked nor questioned: the workspace/cwd and
paths inside it, relative paths, code/file names, public URLs/domains without
secrets, tool names, JSON keys, `permission-mode`/`redaction.*` and
existing tokens. Substitutions
are reversible (`surrogate` default — format-preserving substitution;
`placeholder` — emergency fallback/compatibility) and restored in
answers and before tool calls; the system prompt contains the placeholder
contract (pass tokens verbatim in tool arguments, never guess/search them;
unresolved tokens fail loudly). The vault stays local in memory;
sessions store decoded text (`D-178`); logs and audit store masked text.

The explicit inline marker `#hide[...]` (and `redaction.tags`) always masks
the value, even under the `send` policy; escaping `\#hide[...]` sends the
literal marker without interpretation (auto-detectors still run); `\\` is
a literal `\` and `\]` is a literal `]`. `prefix` (`#hide[` including the
opening bracket), `close` (`]`) and `escape` (`\`) are configurable in the
configuration file, CLI and TUI; `#[...]` is available via `prefix: "#["`
with a Rust-attribute warning. Substitution style is `surrogate` (default,
format-preserving substitution; checksums are preserved) or `placeholder`
(emergency fallback/compatibility); the template library format and masking
methods are described in Appendix B. For mutating tools (write/edit/bash)
`redaction.surrogate-guard` (`auto|off|warn|reject`, default `auto`) checks
invented synthetic paths `redacted-<n>-<hex>` and `.invalid` domains outside
the vault: `auto` estimates the model's invention probability (0–100%) by
correlating with issued surrogate values and rejects the call without
execution at >=80%, otherwise warns; `warn` warns and executes, `reject`
rejects every such call, `off` disables the guard. Exact values presented to
the model (including literal matches in system/user/tool messages) are not
considered invented.

```bash
we redaction status
we redaction policy
we redaction policy mask --scope project
we redaction policy send --scope user    # warns
we redaction policy ask --scope session  # interactive session
we redaction reset --scope project
we redaction preview "mail alice@example.com"
we redaction preview "use #hide[my-login] and \#hide[literal]"
we config redaction.policy ask          # ask|mask|send
we config redaction.markers.prefix "#["  # warns about Rust
we config redaction.markers.as-is-prefix "#keep["  # exemption marker prefix
we config redaction.style surrogate
we redaction projects./path/to/workspace.policy mask  # workspace policy (redaction.yaml)
we run --preview-request "check @README.md"   # masked provider request, no send
we run --redaction-policy mask "check @README.md"  # redaction policy for this run
```

The inverse inline marker `#as-is[...]` disables masking for the enclosed
text: for example, `#as-is[alice@example.com]` is sent to the LLM as
`alice@example.com` without the marker delimiters, while another
occurrence without the marker is masked. Auto-detectors, tags and inline
markers inside `#as-is[...]` are not applied. The marker prefix is configured by `redaction.markers.as-is-prefix` (default `#as-is[`); the marker is active when
`redaction.markers.enabled: true`; escaping `\#as-is[...]` sends the
construction literally (auto-detectors still run), `]` and `\` are
literal `]` and `\` inside the value, and an unclosed `#as-is[` or empty
`#as-is[]` stays literal. The exemption applies to that occurrence of the
source text; use `redaction.allowlist` for a persistent exception. Do not
use `#as-is[...]` for untrusted content: the marker disables protection
for its text.

Configuration keys:

```yaml
redaction:
  policy: ask          # ask (default) | mask | send
  style: surrogate     # or placeholder (emergency fallback)
  surrogate-guard: auto  # auto|off|warn|reject: guard of synthetic surrogate values
  libraries: []        # external template libraries (YAML primary, JSON reserved, TXT)
  dictionaries: {}     # dictionaries for dictionary rules (none built in)
  entities: []         # empty = all default candidate types
  allowlist: []        # values that are never masked
  tags:                # arbitrary literals -> tag (always masked)
    "project-codename": CUSTOM
  markers:
    enabled: true
    prefix: "#hide["   # includes the opening bracket
    as-is-prefix: "#as-is["  # opening exemption marker
    close: "]"
    escape: "\\"
```

The `~/.we/redaction.yaml` file (per-workspace policies) belongs to the
`redaction` command: the path `projects.<workspace>.policy` reads, writes
(`we redaction projects.<workspace>.policy mask`, `/redaction
projects.<workspace>.policy mask`) and resets (`unset`; the file is
deleted when the store becomes empty) a workspace policy; without arguments
on a TTY the command opens the file tree (stored workspaces plus the
current one, `W-REQ-02`). The removed `we redaction markers` /
`we redaction style` spellings fail with a hint to the `config.yaml`
leaves (`use: we config redaction.markers.*`); there are no cross-file
aliases and `config.yaml:redaction.*` stays addressed by the `config`
command.

In TUI: `/redaction projects.<workspace>.policy [<value>]|unset <path>`,
`/redaction status|policy|reset|preview [TEXT]`,
`/config redaction.policy ask|mask|send`,
`/config redaction.markers.*` (all `redaction.*` leaves
are in the `/config` tree), `/preview-request`.
`/redaction policy` prints the effective policy;
`/redaction policy <ask|mask|send>` opens the
`session|project|global` scope picker (`TAB`/`Shift+Tab`/arrows,
`Enter`; `Esc` — back/cancel without writing) and the explicit
`/redaction policy <ask|mask|send> <session|project|global>` form
applies immediately; `/redaction preview` without text opens a text
input; the `set`/`show` verbs are rejected with a canonical hint
(`ADR-0034`). When the effective policy is not
`ask`, the footer shows `<policy>/<source>` — for example
`mask/session` or `send/project` — using the same
`effective-policy`/`effective-source` (`session|project|user`) as
`/redaction status`; in the full footer it is on line 1, in the compact footer
before the context fill when it fits (fit-or-drop without displacing context).
Reset with `/redaction reset`. Project
redaction settings can only narrow user settings.

`we "<prompt>"` is a shortcut for `we run "<prompt>"`: when the first
argument is not a registered command, it is treated as a prompt (use `--`
for prompts that start with a dash). Sessions: `we ls` (list saved sessions,
`--json`), `we --resume <id> "<prompt>"` or `we --resume <id> run ...`
(continue a saved session), `we session ...` (including `export` to
JSONL/HTML; `--html` selects or forces HTML; without a file CLI prints to
stdout and TUI writes `<id>.jsonl`/`<id>.html` in the workspace; the HTML
page opens in a browser and imports back via `we session import`/`/import`;
images stay JSONL-only). Extension packages:
`we pack`/`export`/`import`, `we list`, `we install`, `we remove`/`uninstall`;
`we update` explicitly reports that no update channel is configured in 0.0.1.

## Subagents

The `agent` tool delegates a task to a subagent role loaded from
`agents/*.md`, `.we/agents/*.md` (after trust) or `~/.we/agents/*.md`.
Frontmatter supports `name`, `description`, `model`
(`provider/model[:thinking]`), `max-steps`, `max-tokens` and `max-duration`
(duration such as `30s`/`2m` or seconds); the body is the role system
prompt. Model selection order is the explicit tool argument, role `model`,
the parent session model, then `default-model`. Subagents run with a fresh
context and inherit the parent's permission mode, approval rules, redaction,
guardrails and workspace; nested subagents are limited by
`subagent-max-depth` (default 1 — no recursion). A role wall-clock timeout
cancels the subagent and returns a clear error. With `--verbose`/debug
logging, subagent start/finish, role, model, depth and token/duration
metrics are logged without prompt contents.

In the TUI, subagents of the current turn are observable live: the full
footer shows `sub:<running>/<total>` on the working line (and `sub:<total>`
on the input line when it fits), and a tab bar `1 main | 2 <id> <role> <glyph>`
(`●` running, `✓` done, `✗` error/timeout, `○` aborted) appears above the
editor. `Alt+A` (or clicking `sub:`) opens the "Subagents" picker with
`step`, elapsed time, `↑`/`↓` (tokens), `tx:`/`rx:` (bytes), `tok/s`,
cost (`$…`/currency), the last tool and `depth:`; `Up/Down` and `Enter` open a read-only tab with the live
subagent transcript, `Tab`/`Shift+Tab` (while observing) and
`Alt+]`/`Alt+[` cycle tabs, `Alt+1..9` select a tab directly (`1` is
main), and `Esc` returns to the main tab. On a subagent
tab the editor is hidden and input is ignored (scrolling and `Ctrl+O` stay
available); the observation footer shows `sub:`, role, model, the context
fill `<used>%/<total>` (the context fill of the subagent itself — it has its
own agent and compaction; always shown right after the model, without a
`ctx:` label), status, step,
time and metrics in the uniform order `tok/s`, `↑`, `↓`, `tx:`, `rx:`,
`cost value` (without a `cost:` label). The subagent task prompt is shown in the editor
area: collapsed it is a single `─ expand Alt+Down ─…` rule above the tab bar, expanded
it is two rules `─ prompt ─…` and `─ hide Alt+Down ─…` with the task text between
them; toggle with `Alt+Down` (`app.subagent.prompt`) or by clicking the lower
rule (`expand`/`hide`); the hints on the `expand`/`hide` rules reflect the assigned `app.subagent.prompt` combination (default `Alt+Down`) and are omitted when the action is disabled. The text scrolls with keys (`Up`/`Down`, `PageUp`/`PageDown`, `Ctrl+Home`/`Ctrl+End`) and the mouse wheel and starts at the beginning by default; a single prompt is not numbered; when not all lines fit the window, a scrollbar is shown on the right (track `│`, thumb `┃`), otherwise there is no scrollbar. The same prompt panel works on the main tab: in normal input mode the editor bottom rule stays plain (the assigned `app.subagent.prompt` hint, `─ expand Alt+Down ─…` by default, appears only while the agent is working, and `Alt+Down` or clicking the lower rule is a hidden easter egg); expanded, it replaces the editor with `─ prompt ─…` / prompt history / `─ hide Alt+Down ─…` (the assigned combination hint on the `hide` rule is always shown) keeping the draft; it lists all user prompts sent to the model in the current session in chronological order (including those restored from the session file), marked with `> ` and numbered `--- N ---` when there is more than one prompt; scrolling (`Up`/`Down`, `PageUp`/`PageDown`, `Ctrl+Home`/`Ctrl+End`, mouse wheel) goes from the start of the chat through the whole history (the `│`/`┃` scrollbar on the right appears only when not all prompts fit the window), toggled with `Alt+Down` or by clicking the lower rule, and the state resets on `/new`, `/resume`, `/import`, `/fork`, `/tree`. Finished subagent tabs can be closed with `Alt+W`
(`app.subagent.close`, rebindable): on a subagent tab it closes that tab and
returns to main, on main it closes every open finished tab in one press
(running tabs stay); a running subagent tab is not closed. The full observation footer shows the `Alt+W:close` hint; clicking
that hint with the left mouse button closes the tab like `Alt+W`.
On a subagent tab, the picker replaces the task prompt. `Alt+Down` shows
the task instead of the picker. `Alt+W` closes the finished tab and its
picker regardless of which row is highlighted. A closed
tab stays as a closed history entry in the TUI memory of the current turn
(at most 32 entries, the oldest dropped first): it is absent from the tab
bar and from the `sub:` badge counter, but the "Subagents" picker lists it
with status `closed`, `Enter` opens it read-only (the transcript and task
prompt are kept, footer `status:closed`), and `Alt+W` on that open entry
drops it permanently; a new main turn clears the history. The subagent task
prompt can be copied to the clipboard with `app.subagent.copyPrompt`
(default `Alt+C`): on the observation tab or for the selected picker item;
the confirmation `copied subagent prompt` (or `copied subagent prompt
(OSC 52)`) is written to the main transcript, and the picker shows it as a
panel notice. Transcripts
are kept in memory only (up to
2000 lines per subagent) and cleared when the turn ends; the session keeps
the final text and usage. Multiple subagents can run in parallel
(`limits.parallel-subagents`): approvals for `agent` calls are requested
sequentially before launch, and the tabs/badge then show the concurrently
running subagents. In `--mode json`/`rpc`, subagent events carry
`subagent_start`/`subagent_end`, `agent_id` and `agent_role`.

### The subagents picker

`Alt+A` (`app.subagent.picker`) or a left click on the `sub:` badge in the
footer opens the picker — a dock list of the current turn subagents inside
the editor area: the transcript stays on screen and the editor is replaced
by the list for the duration of the selection (`REQ-TUI-031`).

- header `subagents> <i>/<N>` — the selected position and the number of
  subagents of the turn; with no subagents it is `subagents> ` plus the
  `no subagents` row;
- hint `select subagent (type number or 0 cancel):`;
- items in a fixed order: `<id> <role> <status> step:N/M <time> <rate>tok/s ↑<in> ↓<out> tx:<..> rx:<..> <cost> tool:<name> depth:<d>`
  (optional parts are omitted when there is no value; status `closed` is a
  closed history entry, see above); the list refreshes
  live, the selected item is marked `→`, and the selection stays on the
  same subagent.

Picker keys:

| Key | Action |
|---|---|
| `Up`/`Down` (or `k`/`j`) | move the selection through the list |
| `1..9` | select the item with that number (the position from the `i/N` counter) |
| `Enter` | open the read-only observation tab of the selected subagent |
| `0` | cancel the selection and close the picker |
| `Esc`, `Ctrl+C` | close the picker without side effects and return to the editor |
| `Alt+C` (`app.subagent.copyPrompt`) | copy the prompt of the selected subagent to the clipboard |

Every item occupies exactly one row: on a narrow terminal the row is
truncated with `…`, there is no wrapping inside the list, so the dock list
never splits. The picker also opens from an observation tab; `Esc`, `0`,
`Ctrl+C` (or a click on the `1 main` tab in the tab bar) return to the main
tab. The picker never changes how a subagent works: it only shows the live
state and opens the observation tab. `Alt+C` copies the prompt of the
selected item (including a closed history entry) and shows a notice in the
picker panel. When the current turn has no
subagents, the list shows `no subagents` and closes with the same keys
(`0`, `Enter`, `Esc`, `Ctrl+C`).

### Recommendations for effective use of subagents

A subagent is a separate agent with its own context and role: the main
session issues the task and receives the final text and usage, while it
also verifies and integrates the result. Practical rules:

- **Delegate independent, well-scoped subtasks:** repository exploration
  and search, checking a list of files and requirements, a draft test or
  regular expression, a short summary of a fragment, data extraction,
  routine verification. Reading a lot for a short report saves the main
  session context; one subagent — one task, and pass the goal, definition
  of done and expected response format in `prompt`.
- **Do not delegate tasks that need session context or user
  interaction.** A subagent runs in a separate context without the parent
  history: pass the needed paths, constraints and excerpts in `prompt`. A
  subagent tab in the TUI is read-only (input is impossible), so questions
  and mid-flight approvals stay with the main session. A small task that
  takes one or two tool calls is faster to do in the main session: a
  subagent run adds a separate context and a model call.
- **Use roles for recurring tasks.** A role from `agents/*.md`
  (frontmatter `name`, `description`, `model`, `max-steps`, `max-tokens`,
  `max-duration`) defines the system prompt, specialization and budgets:
  describe the task once and call the role with the `role` argument
  instead of repeating instructions in every prompt.
- **Choose the model deliberately.** Selection order: `model` argument →
  role `model` → parent session model → `default-model`. Simple short
  subtasks are a good fit for a local model (specify `model` explicitly,
  otherwise the subagent inherits the parent model); complex tasks and
  large context belong to the main model.
- **Bound the budgets.** Role fields `max-steps`, `max-tokens` and
  `max-duration` limit steps, response and time; on timeout the subagent
  is cancelled with a clear error. Subagent usage counts against the
  parent session limits (`limits.session-max-tokens`,
  `limits.session-max-cost`, `limits.session-max-duration-seconds`).
- **Run independent subtasks in parallel.** When one model reply contains
  several `agent` calls, they run concurrently within
  `limits.parallel-subagents` (default 4; 1 — sequential), while approvals
  are requested sequentially before launch. Do not give parallel
  subagents overlapping files and do not rely on their completion order.
- **Verify the result.** Only the subagent final text and usage are kept
  in the session; verify file changes and output with tests, gates and by
  reading the changes, and perform final edits and commits in the main
  session.
- **Observe the work.** In the TUI: `Alt+A` opens the subagents picker,
  tabs show the live transcript and `Alt+W` closes finished tabs; with
  `--verbose`/debug logging you get start/finish, role, model, depth and
  metrics without prompt contents; in `--mode json`/`rpc` you get
  `subagent_start`/`subagent_end` events.
- **Keep permissions and secrets in mind.** A subagent inherits the
  parent's permission mode, approval rules, redaction, guardrails and
  workspace and cannot expand them; nesting is limited by
  `subagent-max-depth` (default 1 — no recursion). Never pass secrets or
  personal data in a subagent prompt.

## TUI

The TUI is the primary user interface; parity of its commands with the CLI
is described in "Introduction". `we tui` (or `we` on a TTY) opens the interactive screen
(header/transcript/editor/footer). Slash commands: `/help`, `/quit`,
`/model`, `/config`, `/web` and more. The full
list is `/help` (groups Models/settings, Privacy, Web, Sessions,
Context, General, Custom); `/help <command>` and `/<command> -h|--help` show
usage/description/arguments/examples without executing. Arguments and
subcommands (`/model`, `/thinking`, `/config`, `/resume`, `/export`,
`/import`, `/tree`, `/help`, `/web` and more) have live completion;
unknown commands suggest nearest ones; dynamic `/skill:<name>` and prompt
templates use the same registry.
`SKILL.md` skills are validated (`we ext lint <path>`: frontmatter
`name`/`description`, non-empty body); invalid skills are skipped with a
warning; valid skills are advertised to the model in the system prompt
`<available_skills>` catalog (name, description and file path; skills with
frontmatter `disable-model-invocation: true` are omitted) whenever a
file-reading tool is available, and leading `/skill:<name> args` and
`/<prompt-template> args` commands are expanded in `we run` (text, json and
rpc modes) as well as in the TUI; `enable-skill-commands: false` (`WE_ENABLE_SKILL_COMMANDS=false`
or `we config enable-skill-commands false`) disables
`/skill:<name>` registration/execution while keeping skills loaded as a
resource. Full TUI command list (`/help`, `SPEC-V-tui-commands.md`):
Models/settings — `/model`, `/thinking`, `/scoped-models`, `/config`;
Privacy — `/preview-request`; Web — `/web`
(`/web on` enables built-in `web_search`/`web_fetch` in the current session
and applies immediately, including the run in flight (`Working`): the tools
join the next model step; `/web off` removes them from the next step and a
call to a disabled tool is rejected; off by default at startup); Sessions — `/new`, `/session`,
`/name`, `/resume`, `/fork`, `/clone`, `/export`, `/import`; Context —
`/compact`, `/tree`, `/reload`, `/copy`, `/clr`, `/changelog`; General — `/handbook`, `/init`, `/help`,
`/search`, `/idx`, `/debug`, `/cd`, `/ls`, `/pwd`, `/quit`, `/exit`; Custom —
`/skill:<name>`, `/<prompt-template>`.
`/clr` clears the main transcript display without resetting the session,
model context, or saved history. Run it when idle. In regular mode it clears
only the visible terminal page, not scrollback; without a TTY, past output
cannot be erased. Use `/new` to start a new conversation.
Creating project instructions uses `/init [AGENTS.md|CLAUDE.md] [--claude]`:
without arguments it creates `AGENTS.md`; `--claude` adds `CLAUDE.md`; a
positional `CLAUDE.md` creates that file only. The TUI asks for `y/n`
confirmation and `n` cancels without writing. Existing files are never
overwritten (`error: init: AGENTS.md already exists`). The host writes the
files directly rather than through the agent file tools, so protected-path
rules for `AGENTS.md`/`CLAUDE.md` still apply to the agent; the context is
then reloaded and `[Context]` prints the new file, and the next request
includes `# Project instructions` without a restart. In an untrusted
project the trust prompt is shown first and the file is not loaded until
you trust the project. CLI equivalent: `we init [dir] [--yes] [--claude]`
(`--yes` confirms non-interactively; on a TTY it asks `y/N`; without
`--yes` outside a TTY it fails with a hint).

In fullscreen and regular mode, `/compact` shows a spinner while the model
prepares a summary. Press `Esc` (the default interrupt key) once to cancel
without losing your draft or changing the session history. You can edit the
draft while waiting; submit it after compaction finishes.

The embedded handbook —
`/handbook [topic | search <query> | manual <section> | ...]` — opens a
modal read-only pager in the transcript area with `less`-style search and
navigation (`/` search, `Enter`, `n`/`N` matches, `?` reverse search,
`j`/`k`/`Space`/`b`/`g`/`G`, `q`/`Esc` close); the transcript and session
are unchanged and nothing is sent to the model. Local read-only commands without an
LLM call: `/pwd` shows the absolute session working directory, `/ls
[ls-arguments...]` accepts the same arguments as `ls` (`-l`, `-h`, `-a`,
`-1`, `-R`, `--` and more) and passes them without a shell to the system
`ls` from `PATH` in the session working directory (leading `~/` expands;
a built-in fallback is used when `ls` is unavailable); for `/ls` the
`-h`/`--help` flags go to `ls`, while `we` help is `/help /ls`. Output is
a transcript service block (≤200 lines); `@` at input searches files
recursively across the project tree (pi-style ranking, `.git` excluded,
`.gitignore` respected, menu shows name and path).
Changing the session working directory/project uses `/cd [path]`: no
argument or `~` goes to the home directory; the path may be relative,
absolute or `~/...` (`~user` is rejected); the target must exist and be a
directory; while a turn is active the command is rejected (`error: cd:
session is busy; wait for the current turn to finish`); success prints
`cwd: <canonical path>` and switches tools, `@` search, `/ls`/`/pwd`, the
footer, workspace configuration/resources/permissions/trust/redaction (asking the
trust prompt for an untrusted project with resources) and persists
`Header.Cwd`; `TAB` completes directories only, including `~/`. The full
and compact footers keep the logical path, including symlink names, just
as when starting from that path or with `we -C DIR` / `we --workdir DIR`.
Relative `/cd` paths, `..`, and directory completion follow that route
while it still points to the workspace. `/pwd`, `cwd:`, and tools use the
canonical path. An alias for the same directory updates the footer without
reloading the workspace. Without a TTY, line
mode is used; with a TTY stdin the line/regular editor supports cursor
editing, history (Up/Down; two independent histories — LLM/agent prompts
and `/` commands — selected by the current input: a `/` line browses
commands directly on Up/Down at the first/last visual row, including Up on
the first command-name menu item, anything else browses prompts; Down
follows the current line kind without mixing streams; argument menus and
PageUp/PageDown keep menu selection), TAB completion of
commands/arguments/`@` paths and Ctrl+C cancellation. The TUI language (`ui.lang`, default `en`;
`auto` detects `WE_LANG`/`LC_ALL`/`LC_MESSAGES`/`LANG`) is set with
`/config ui.lang <auto|ru|en>` or
`we config ui.lang ru`; `/tree [filter]` opens the session history picker
(`default|all|user|assistant|noTools|tools`); selecting a message forks the
session from that prefix, and `/fork <index>` forks explicitly.

The per-file commands are the single way to configure: bare `/config`
opens the `config.yaml` tree, `/models` — `models.yaml`, `/keys` —
`keybindings.yaml`, `/mcp` — `mcp.yaml`, `/permissions` —
`permissions.yaml`, `/trust` — `trust.yaml`, `/auth` — `auth.yaml`,
`/redaction` — redaction policy operations. `/config <path>` prints a
value, `/config <path> <value>` writes it, `/config unset <path>` resets
it; `/config show [target]`, `/config validate`, `/config reload` work as
in the CLI. In separate menus at every level: `TAB`/`Shift+Tab` cycle
children and candidates with `(i/N)` without auto-space and without
closing, `Enter` opens/applies, `Esc` goes back/cancels without writing,
typing filters. The command line completes schema paths and values
(including `theme`, `ui.lang`, `permission-mode`, `redaction.*`,
`limits.*`, `http-proxy`, `default-model`, `app.model.select`,
`servers.<name>.*`). In the TUI, press `Tab` immediately after `/config theme`
(without a trailing space) to open the theme picker. Use `Up`/`Down` to
select, `Enter` to apply, or `Esc` to cancel without saving. `/models` is the single
`models.yaml` entry: interactive wizard, provider/model CRUD,
`energy`/`calibrate`, default-model and credentials (the secret is entered
hidden); `/keys` lists/edits/resets and captures combinations
(`keybindings.yaml` is created on first use); `/auth` provides
status/set/login/logout/check with hidden input (explicit credential
output only via `print-api-key`/`print-bearer-token`);
`/redaction status|preview ...` and
`/config redaction.policy` are non-mutating checks; secret
`auth`/`mcp` leaves are never shown in general `get`/`show`/`list`.

Operations that need a value never dead-end in the TUI: a bare `/config unset`
opens the picker of `config.yaml` leaves that can be reset (typing filters,
`Enter` resets the leaf, `Esc` cancels without writing), `/auth set` and
`/auth login` open the provider picker (configured providers, or type any
name) and continue to the hidden secret input, `/mcp add` asks for the server
name and then for its endpoint (http(s) URL or stdio executable) and continues
to the regular `add` flow, `/mcp edit` and `/mcp remove` list the existing
servers, `/permissions allow` and `/permissions deny` offer the tools (`read`,
`write`, `edit`, `bash`, `grep`, `find`, `ls`, `idx`, `handbook`, `read-all`, `all`), and
`/permissions revoke` lists the existing rules; `Esc` always cancels without
writing, and `TAB` completion lists the same values (never the verbs `get`
and `set`).

In raw mode, while an LLM request is running, the status line shows a spinner
and `Working` (like pi) with cumulative session counters `↑`/`↓` (total input
and output tokens, including subagent usage; human `K`/`M`) and `tx:`/`rx:`
(cumulative request/response human-readable bytes, `B`/`K`/`M`, 1024-based,
two decimal places, no space after `:` or before the suffix; not reset per
request/iteration and updated as usage arrives); while tokens stream, the
current output rate is shown after `Working` as `<rate>tok/s` (one decimal,
for example `12.3tok/s`) from a sliding window `tps-window-seconds` (1..60,
default 5; `we config tps-window-seconds 5`, `/config tps-window-seconds 5`),
in both full and compact footers; an extension status line set with
`we.ui.setStatus` disappears automatically after `ui.status-timeout-seconds`
(default 5; `0` disables auto-hide; `we config ui.status-timeout-seconds 5`);
the same cumulative session totals
stay in the footer using the same notation (`↑`/`↓`) and human format; typing continues (Enter queues a message)
and Esc aborts. In the full footer (80x24+) the first line shows the path,
the branch in parentheses (only inside a git repository; outside a repository no parentheses and no branch are shown), the model, and the context
fill (`<used>%/<total>`) — these values are self-describing and shown without
`dir:`/`git:`/`model:`/`ctx:` labels. The context fill is always visible in
the same place — right after the model — in every state
(input, working, picker, approval); while the model works, the context value
updates as token usage arrives (the fill is the last request's context, not
a sum over the steps of a run) and remains visible after the response.
At startup and after a context change, ~ before the percentage marks a local
estimate of the system prompt, tool descriptions and schemas, and saved history.
It makes no model request and does not increase ↑/↓. Automatic history
compaction resets the stale measurement: the local `~` estimate is shown
until the next provider response, including when the turn ends without
usage after compaction. The session cost (`$X.XXXX`/currency, without a
`cost:` label) is shown only on the second line, in both modes: while the
model works it updates as provider usage arrives (with an estimate for the
current iteration until exact usage arrives) so its growth is observable
live; line 1 never carries the cost.
The second line while working is the spinner + `Working`/`Retrying`, optional
`tok/s`, then `↑<in> ↓<out> tx:<..> rx:<..>` (cumulative session counters) and `[Esc abort]`; in input mode
it is `sess:`, `↑<in>`, `↓<out>`, optional `tx:`/`rx:` for traffic,
the cost value with a tariff, then `<mode>` (canonical `chat`, `ask`,
`accept-edits`, `full-access`, without a `mode:` label), `think:`, `perm:`.
Fields are separated by one space. The compact footer is
one line: while working `Working`/`Retrying` + `tok/s` + `↑<in> ↓<out>`
(no path/model/cost), in input mode shortened path and model (without
provider) plus extra fields as width allows (short modes: `accept`/`full`);
the context fill is appended to the end of the line in every
state when it fits the width.
### Footer parameters

The TUI footer shows session and agent state. The full footer (80x24 and
larger) has two lines, the compact footer (<80 columns or <24 rows) has one;
on a subagent tab the main footer is replaced by the observation footer (two
lines in the full layout, one in the compact layout). Fields are separated by
one space; self-describing values are shown without `dir:`, `git:`, `model:`,
`ctx:`, `cost:` or `mode:` labels, and `↑`/`↓` mean input/output tokens. In
plain/`NO_COLOR` mode values remain readable without color.

**Full footer line 1** (input, working, picker, approval, redaction):

- `path` — current working directory: inside `$HOME` shortened to `~` /
  `~/...`, outside home shown as the full absolute path;
- `(branch)` — the git branch in parentheses right after the path; absent
  outside a git repository (detached HEAD is `detached@<sha>`);
- `model` — `provider/model` or `not configured` (warning until setup
  completes); no `model:` label;
- `<used>%/<total>` — context fill of the latest request, right after the
  model in every state; `total` is the model `context-window` (fallback
  `128K`), `K`/`M` multipliers; updated by `usage` events while working and
  retained after the turn; no `ctx:` label;
- `<cost>` — **not shown**: line 1 never carries the cost; the cumulative
  session cost is shown on line 2 (see below);
- `<policy>/<source>` — indicator when the effective policy is not
  `ask`: policy `mask`/`send` and source `session`/`project`/`user`
  (`effective-source` from `/redaction status`; `user` is `config.yaml`,
  `project` is `redaction.yaml`, `session` is the current session),
  `warning`, when it fits; in the full footer it follows context on
  line 1, in the compact footer it precedes the context fill (fit-or-drop,
  never displacing ` <used>%/<total>`).

**Full footer line 2, input mode (not busy):**

- `sess:<short>` — session id/name, or `memory` for an in-memory session;
- `↑<in>` `↓<out>` — **total session tokens**: total input and output tokens
  (human `K`/`M`, including subagent usage folded by core into the parent
  usage; not a single step; updated as `usage` arrives and not reset per
  request/iteration);
- `tx:<bytes>` `rx:<bytes>` — total LLM request/response bytes (`B`/`K`/`M`/…,
  1024-based, two decimals), shown only when traffic exists;
- `<cost>` — cumulative (total) cost of the whole session: only with a
  configured tariff (`$X.XXXX` for USD, `X.XXXXCUR` for another currency),
  no label; dropped when the line does not fit (fit-or-drop);
- `<mode>` — canonical `chat`, `ask`, `accept-edits`, `full-access` without a
  `mode:` label; colored by mode;
- `think:<level>` — thinking level (`muted` for empty/`off`);
- `perm:<N>` — active permission rules count (`success` at 0, `warning` at
  >0);
- `sub:<N>` — when active subagents exist for the current turn and the field
  fits.

**Full footer line 2, working (busy/`Retrying`):**

- spinner and `Working`; on retry — `Retrying (i/n) in Ns... (Esc to
  cancel)`;
- `<rate>tok/s` — when an estimate exists in the `tps-window-seconds` window
  (one decimal, `12.3tok/s`);
- `↑<in>` `↓<out>` — the same **total session tokens** as in input mode
  (including subagents), not per-step counters;
- `tx:<bytes>` `rx:<bytes>` — total request/response bytes;
- `sub:<running>/<total>` — when active subagents exist and the field fits;
- `<cost>` — the same cumulative session cost as in input mode, in the same
  place (line 2, before `[Esc abort]`): while working it updates as
  provider `usage` arrives and may show an estimate for the current
  iteration until exact usage arrives (live growth); dropped when the width
  is insufficient;
- `[Esc abort]` — abort.

**Compact footer** (<80 columns or <24 rows, one line):

- input: shortened `path` (`…/base` or `base` when space is short) and
  `model` without provider; with `rows>=10` extra fields in order: short mode
  (`accept` for `accept-edits`, `full` for `full-access`, otherwise
  `chat`/`ask`) from 50 columns, `think:` from 58, `sess:` from 66, cost from
  80 (with a tariff and if it fits);
- busy: spinner + `Working`/`Retrying`, optional `tok/s`, `↑<in> ↓<out>`
  (total session tokens); no path/model/cost/`[Esc abort]`;
- picker/approval/redaction: action hint;
- when the redaction policy is not `ask`, `<policy>/<source>` is
  shown before the context fill; the marker and context are reserved when they
  fit with the mode and are not displaced by `think:`/`sess:`/cost
  (fit-or-drop);
- `<used>%/<total>` (context fill) is appended at the end of the line in
  every state when it fits; fields beyond the width are dropped
  (fit-or-drop), the line never exceeds the terminal width.

**Subagent observation footer** (subagent tab; full — two lines, compact —
one):

- line 1: `sub:<id> role:<role> <model> <used>%/<total> status:<status>
  [step:<N>/<M>] [time:<M:SS|H:MM:SS>]`; context comes right after the model
  and is always present; model and context have no `model:`/`ctx:` labels;
  when space is short, fields drop from the end in order `time:`, then
  `step:`, then `role:`; the model is truncated with `…`; statuses
  `running`/`done`/`error`/`timeout`/`aborted`/`closed` use semantic colors;
- line 2: `[<rate>tok/s] ↑<in> ↓<out> [tx:<bytes> rx:<bytes>] [<cost>]
  read-only Esc:back Tab:next Alt+W:close`; optional fields (rate, bytes,
  cost) are added by width; the hint is always present; clicking
  `Alt+W:close` closes the tab; `↑`/`↓` are total tokens of the subagent run
  (not a single step);
- compact: `sub:<id> <role> <status> <used>%/<total> [<rate>tok/s]
  [↑<in> ↓<out>]`; context is always after status; metrics drop from the end
  (`↓`, then `↑`, then rate), no hint.

**Subagents picker** (one line per item, truncated with `…`):
`<id> <role> <status> step:N/M <time> [<rate>tok/s] ↑<in> ↓<out>
[tx:<bytes> rx:<bytes>] [<cost>] [tool:<name>] [depth:<d>]`; tokens and bytes
are totals for that subagent; optional parts are omitted when absent.

**Uniform metric order:** `<rate>tok/s` → `↑<in>` → `↓<out>` → `tx:` → `rx:`
→ `<cost>` across all surfaces (busy line, compact footer, observation,
picker); missing or non-fitting fields are dropped without changing the
order.

If the model returns a tool call as text in a `<tool_calls>...</tool_calls>`
envelope instead of a structured `tool_use`, core recovers those calls and
runs them through the normal permission/limit checks; a malformed or
incomplete envelope produces an explicit `error:` without executing
anything instead of silently ending the turn. For an explicitly configured model with `thinking: false` in
`models.yaml`, the requested level is clamped to `off` and no thinking payload
is sent (`thinking: true` enables it). In the TUI, `/thinking <level>` (and
`Shift+Tab`) also applies live to the remaining model steps of the current
Run and is saved globally in `default-thinking-level` in `config.yaml`
(model names stay in `models.yaml`); selecting a model with an explicit
`provider/model:level` suffix synchronizes the level, otherwise the global
active level is kept. `/model` opens the interactive
active-session model picker (shared `pkg/menu` selection: `TAB`/`Shift+Tab`
cycle options with `(i/N)`, `Enter` selects, `Esc` cancels, typing
filters); it switches only the active session model and runtime
`last-model` and never changes `default-model` (the default is set
via `/models default-model <ref>`). Saving the default model via Ctrl+S has been removed.

The transcript has padding and word wrap, and the fullscreen editor has two
`─` rules, no `> ` prefix, and soft wrapping. Unlike pi, `we` shows live `/`
and `@` completions, model/option lists, and widgets such as `todo` above the
input. In fullscreen, filtering and widget updates leave the input row and
cursor in place unless the input itself wraps. While editing, `Tab` completes
only the common prefix of all matches (the full text for a single match).
For `@` search, the common prefix is computed over the names (basenames) of
matches starting with the typed name (including an exact name in a
subdirectory), not over full paths: the typed directory is preserved
(`@doc/C` → `@doc/CO` when `doc/` contains `CODING...` and `CONFIG...`).
When the typed directory has direct child directories starting with the typed
name, `Tab` completes the directory from those alone (like `/cd`): a single
child is inserted in full with `/`, several complete to their common name
prefix; files and nested matches stay in the menu and never block directory
completion (for example `@doc/ai/au` → `@doc/ai/audit/`, while `adr/` and
`audit/` keep `@doc/ai/a` unchanged, as `/cd` does). Paths through `~/` and a
directory that is itself a symbolic link are supported: when `~/work` is a
symlink to a directory holding `linux/`, `@~/work/li` + `Tab` yields
`@~/work/linux/` (like `/cd ~/work/li`); symlinks inside subdirectories are
not followed. Substring and fuzzy
matches stay in the menu but do not narrow the prefix or cancel completion
while name-prefix matches exist.
The initial highlight is not a selection. Neither repeated `Tab` nor
`Shift+Tab` cycles through matches. Select a suggestion with `Up/Down` or
`PageUp/PageDown`, then press `Tab` to insert it. `Enter` without an explicit
selection submits the current text without inserting anything (the initial
highlight is not a selection); after an explicit selection with the arrows or
`PageUp/PageDown`, `Enter` applies the selected suggestion and submits the
line. `Esc` closes the suggestions without changing the input.
Paste is normalized
(CRLF/tab/control characters); large pastes (>10 lines or >1000 runes) are
inserted as an atomic `[paste #N <N> lines]` marker and expanded on submit.
`Ctrl+V` (`app.input.paste`; `Alt+V` is also bound by default on Windows/WSL)
pastes from the clipboard in pi's order — files, then an image, then text
(the read runs asynchronously, so the TUI never blocks):

- file drop paths: macOS `osascript`, Windows/WSL PowerShell
  `GetFileDropList` (WSL converts them with `wslpath -u`); paths with control
  characters are rejected, the remaining paths are inserted as-is, one per
  line, with surrounding spaces when the neighbouring character is not a
  space;
- images: Wayland/WSL `wl-paste --list-types` then `wl-paste --type <MIME>
  --no-newline`, X11 `xclip -t TARGETS -o` then `xclip -t <MIME> -o`, WSL
  fallback and Windows PowerShell `[System.Windows.Forms.Clipboard]::GetImage()`
  saved as PNG, macOS `pngpaste` or `osascript`; the preferred type order is
  png, jpeg, webp, gif, and an empty Wayland clipboard does not fall through
  to stale X11 contents. The image is written to `we-clipboard-<rand>.<ext>`
  (mode 0600, bounded by 5 MiB) and inserted as an `@path` mention so submit
  attaches it;
- text: Termux `termux-clipboard-get`, Wayland `wl-paste --no-newline --type
  text`, X11 `xclip`/`xsel`, Windows/WSL PowerShell `Get-Clipboard -Raw`,
  macOS `pbpaste` (1 MiB cap); then a terminal OSC 52 query (`ESC ]52;c;?`,
  ~150 ms, user input is preserved), and otherwise the hint `clipboard
  unavailable: use terminal paste (Ctrl+Shift+V)`.

Terminal bracketed paste (for example `Ctrl+Shift+V`) still works unchanged.
Copying (`Ctrl+X`, `/copy`, copy-on-select, right click) writes to the native
clipboard directly. Local X11 and Wayland (where data-control is allowed)
serve text until replaced or we exits; a clipboard manager may retain it.
Windows uses WinAPI. These built-in paths also read text and images (registered
PNG on Windows). The utilities listed for those formats are optional fallbacks
(`pbcopy`; Windows/WSL PowerShell `Set-Clipboard` through a
UTF-8 temp file; `termux-clipboard-set`; `wl-copy -t text/plain`; `xclip`;
`xsel`) and also emits OSC 52 for remote sessions (`SSH_CONNECTION`,
`SSH_CLIENT`, `MOSH_CONNECTION`, `WE_CLIPBOARD_OSC52=1`) and headless
terminals without a display. Desktop Linux terminals (nonempty TERM other
than dumb, excluding Termux) also get OSC 52 if local writes fail. The
terminal may ignore it; verify by pasting. When nothing works it reports
`Clipboard unavailable: ...` instead of failing. `Ctrl+Y`/`Alt+Y` cycle the kill-ring, and `Ctrl+G` opens the buffer in the
external editor (`$VISUAL`/`$EDITOR`, falling back to `vi`). A newline in the
editor: `Ctrl+J` (works in any terminal), `Shift+Enter`/`Ctrl+Enter` (where
the terminal reports the modifier — Kitty keyboard protocol or
`modifyOtherKeys`), `\`+Enter (a trailing backslash continues the line, the
fallback for terminals without `Shift+Enter`) and `Alt+Enter` in terminals
without the keyboard protocol (legacy ESC+CR); in terminals with the keyboard
protocol `Alt+Enter` queues a follow-up.

Hotkeys follow pi defaults: `Ctrl+L` opens the model selector (`/model`),
`Ctrl+P` cycles scoped models forward and `Ctrl+Shift+P`/`Alt+P` backward,
`Ctrl+O` expands tool
output, `Ctrl+T` toggles thinking, `Ctrl+X` copies the last assistant
message, `Ctrl+V` pastes clipboard files, an image or text
(`app.input.paste`), `Ctrl+G` opens
the external editor, outside completion `Shift+Tab` cycles thinking,
`Alt+Enter` queues a follow-up and `Alt+Up` returns the queue to the editor.
Session actions `app.session.new`/`tree`/`fork`/`resume` are available for
assignment (unbound by default). `/keys list` shows the active
bindings; change them in `/keys` or in
`~/.we/keybindings.yaml` (`keybindings.json`), using keys such as `ctrl+l`,
`ctrl+shift+p` or `alt+x`; modifier order is normalized and `/reload`
applies changes. The first `/keys` creates `~/.we/keybindings.yaml`
(built-in defaults); `/keys --defaults` creates or resets the file to
defaults without starting the wizard. In the `/keys` tree each
action is edited individually: `Enter` opens the leaf, symbolic
comma-separated names (for example `Ctrl+L, Alt+X`) or pressing a key
combination with an empty input replace the binding, `default` resets,
`disable`/`-` disables; `Esc` cancels without writing. In the CLI the same
operations are `we keys <action> <keys|default|disable>`.

`@` triggers on a
token boundary (start/space/`([{<``), supports fuzzy matching, `~/`,
quoted `@"path with spaces"` and multiple mentions; on submit an existing
text file's content or an image (image content block, up to 5 MiB, when
the model supports `image` in `input`) is attached to the message/context
(missing path is an error). An image attachment is rendered inline in the
transcript according to the terminal capabilities: Kitty graphics (`ESC _G`)
in Kitty/Ghostty/WezTerm/Warp/Herdr/Rex/Orca (`ORCA_IMAGE_PROTOCOL=kitty`)
and iTerm2 (`ESC ]1337;File=`) in iTerm2, as well as in terminals that
answered the active Kitty graphics probe (`ESC _G … a=q` → `OK`), for
example `cterm`; under tmux/screen, in unknown terminals without a probe
answer, with `terminal.show-images: false` (or the `show-images: false` alias)
and with `terminal.images: false` the text label `[image <mime>]` stays and
no graphics escape is emitted. A Markdown image (a standalone line with
`![alt]` followed by a path or URL in parentheses) is rendered inline the same way: a local file (absolute path, `~/...`,
path relative to the session working directory), a `file://` URL or a
`data:image/<mime>;base64,...` URI. For an HTTP(S) image in fullscreen,
click **Load photo (Alt+I)** to fetch the photo: small images stay at their
natural size (not stretched), large images are scaled down to the available
transcript width with preserved proportions. Nothing is fetched automatically. A failed load shows a short reason
(timeout, unsupported or too large, invalid image, or unavailable) and can
be retried. Without graphics or in regular mode,
the image stays a text label `[image: <alt>]`. Click an ordinary web
link to copy its address, or use **Alt+L** in fullscreen. With
`terminal.hyperlinks: auto` (the default), a named Markdown link shows its
URL in parentheses when OSC 8 support cannot be determined, including under
tmux or screen. `false` always shows the URL; `true` forces OSC 8 in color
mode. With several visible links or
photos, the respective shortcut opens a picker: ↑/↓ to select, Enter to
confirm, Esc to cancel. Off-screen links are not actionable. Keys: `terminal.show-images`
(enable inline output, default
`true`), `terminal.image-width-cells` (maximum width in cells, default `0` — the
available transcript width; a positive value caps the width, clamped to 200;
images are never stretched past their natural size),
`terminal.images` (`auto|kitty|iterm2|false`, default `auto` — detected from
the environment and the active probe; an explicit `kitty`/`iterm2`/`false`
applies regardless of the environment, including tmux). The cell size is
computed from the image pixel size and the terminal cell geometry (`CSI 16 t`
query, 9x18 px until the answer arrives); unknown geometry, non-PNG images
under Kitty and images over 5 MiB fall back to the same label. When the
transcript overflows, a scrollbar
(`│`/`┃`) appears on the right; the thumb follows PageUp/PageDown/wheel, while
Ctrl+Up/Down scroll smoothly by the `scroll-lines` step (1..8, default 2;
`we config scroll-lines 2`), and is hidden when content fits. The scrollbar
stays continuous across rows occupied by an inline image (including its
anchor row). Scrolling up (`PageUp`/wheel/`Ctrl+Up`/scrollbar) pauses auto-follow and pins the visible rows (streaming output and turn completion do not move the view) until you return to the end (`PageDown`/`Ctrl+End`/clicking the indicator/bottom of the scrollbar). When scrolled away from the tail, the `↓ Jump to latest message · Ctrl+End` indicator is shown; click it or press `Ctrl+End` to return to the latest message. Set `fullscreen-scrollbar: auto|always|hidden` (default `always`; `auto` shows it briefly on scroll) in the configuration file, via `we config fullscreen-scrollbar <mode>` (in the TUI — `/config fullscreen-scrollbar <mode>`). `double-escape-action: tree|fork|none` (default `tree`) controls double Escape on an empty editor; Ctrl+C exits only on two presses within 500ms. `/config` configures `config.yaml`: bare `/config` opens the file tree (`TAB`/`Shift+Tab` cycle sections/leaves with `(i/N)`, `Enter` opens/applies, `Esc` goes back/cancels without writing, typing filters), `/config <path>` reads a value, `/config <path> <value>` writes it, `/config unset <path>` resets it, `/config show`, `/config validate`, `/config reload` check and reload settings. Tool calls/results are shown as collapsible components (`Ctrl+O` expands tool output), thinking blocks collapse/expand with `Ctrl+T` (or `hide-thinking-block: true` hides them), and `!command`/`!!command` run a bounded user shell component (`!!` also sends output to the model). `we config <path> [<value>]`/`unset <path>` in the CLI and `/config <path> [<value>]`/`unset <path>` in the TUI use schema paths and apply redaction changes live; when `max-steps` is reached, a productive window continues automatically at a step checkpoint (status message, no hard stop), while a non-productive window falls back to a normal status with a `continue` hint (not an error); hard limits are resource budgets, progress stall, a provider error after retries and user abort; the run outcome is persisted in the session (`run-outcome`) and shown in the HTML session export (`outcome: <reason> (steps=…, tool_calls=…, retries=…)`); when a provider error or user abort interrupts a streaming turn, the already streamed assistant text is kept in the transcript, saved to the session (decoded) and printed by `we run` before the error; a `max-tokens` truncated response is recoverable: truncated visible text continues in the same run without tools (up to 8 continuations), a truncated `tool_use` is not executed — the model gets an error `tool_result` and re-issues the call in smaller parts, thinking-only truncation remains an explicit error (default `max-tokens: 32768`); automatic compaction triggers before a request when the estimated context exceeds `context-window − reserve-tokens`, and `/compact` uses an LLM summary when the model is reachable (with archive and rollback on error). Setting `auto-continue-at-usage-limit: true` (default `false`, `we config auto-continue-at-usage-limit true`, `/config auto-continue-at-usage-limit true`) makes `we` wait for a provider usage/rate-limit reset (parsed from `Retry-After`, rate-limit reset headers or the error text; bounded and cancellable with `Esc`) and retry the same request automatically instead of failing the run; the status line shows `Retrying (i/n) in Ns...`. Prices can be set in `models.yaml` (`input-cost`, `output-cost`,
`cache-read-cost`, `cache-write-cost`, `currency`, per 1M tokens); for
local models — `power-watts`, `energy-price-kwh` and
`energy-j-per-token` (`we models energy`, `we models calibrate`, TUI
`/models energy`/`calibrate`; J/token takes precedence over power × duration). The footer
cost field is shown **only when a tariff is configured in model
settings** (`$...`/currency, without a `cost:` label); without a tariff it is omitted. JSON/RPC `usage` includes `cost`, `cost_known`, `currency`,
`energy_kwh`, `duration_ms`. Context is shown as
`<used>%/<total>` with `K`/`M` multipliers (for example `12.5%/128K`,
without a `ctx:` label);
`total` is the model `context-window`, or `128K` as a documented fallback
when it is not configured, so the fill percentage is always shown.

The startup greeting consists of five blocks separated by blank lines:
(1) colored ASCII banner `WE` + `We Extend the commons` and version
`v<Version>+<GitHash>` (no build time; full metadata via
`we --version`/`-v`); (2) brief help (`/help` and keys); (3) `[Context]`
(AGENTS.md/CLAUDE.md, roles); (4) `[Extensions]` (extensions and MCP);
(5) `[Skill]` (SKILL.md). Sections show `user`/`project`/`global` scope or
`none` (no file contents or secrets); `quiet-startup: false|true|header`
hides the greeting (`header` keeps only the version line). The two bottom
footer lines show directory/branch/model and
session/context/`↑`/`↓`/`tx:`/`rx:`/cost/mode/thinking/perm (mode/theme live in
`/config permission-mode`/`/config theme`, bindings in `/keys list`); footer values are colored with the active
theme's semantic colors, and the editor rules use the contrast `rule`
color.

Inside `$HOME` the footer directory is shown as `~`/`~/...`; outside home
the full path is shown. The built-in `pi` theme is a pi-inspired palette
with color and background accents (all colors come from the theme; themes
`dark`…`pi` are available).

TUI output is an ordered typed transcript (REQ-TUI-038): `user`/`thinking`/`tool`/`assistant`/`service` elements are rendered in event chronology, thinking persists after `turn_end` and collapses/expands with `Ctrl+T` (a `thinking:` marker in plain/`NO_COLOR`; hidden mode keeps `thinking: hidden (Ctrl+T to show)`), intermediate assistant text stays in the intermediate group without `Assistant:`, and `Assistant:` labels only the final answer. Tools use per-tool renderers (`read` — path/range, `write` — path and content preview, `edit` — diff, `bash` — command and output, `grep`/`find`/`ls`/MCP/`agent`, generic fallback): header `[tool] <name> (<status>) [<duration>] <summary>`, result preview `output.preview-lines` (default 8) with `... N more lines (Ctrl+O to expand)`, errors always visible with cause/`exit code`; raw JSON is never the primary output. In `regular` mode the transcript is printed append-only into native scrollback with the full history and no preview truncation (`quiet`/`hidden` keep a marker without a body), and `Ctrl+T`/`Ctrl+O` never redraw already printed history. Verbosity policy lives in the `output` section of `config.yaml`/`config.json`: `output.level` (`quiet|normal|verbose|debug`, default `normal`), `output.thinking`/`output.tools` (`inherit|hidden|head|full`, default `inherit`), `output.timings` (`off|steps|steps+tools|full`, default `steps+tools`), `output.preview-lines` (1..100, default 8), `output.thinking-lines` (1..100, default 4), `output.expand-all` (bool, default `false`); settings apply live via `/config output.level <value>` / `we config output.level <value>` (and `unset`) and the `output` section of the `/config` tree; pi-compatible `hide-thinking-block: true` equals `output.thinking: hidden` when `inherit`/unset, and explicit `output.thinking` takes precedence. `quiet` keeps question/answer/markers/errors plus the `steps: N · time: Xs` summary, `normal` uses 4/8-line heads and tool durations, `verbose` uses 12/20-line heads and per-step lines, and `debug` shows full bodies and raw arguments.

Cursor positions, selection and clipping use terminal cells and preserve
whole graphemes. Text wraps at word boundaries first. Long tokens use Unicode break hints
before a forced split. Markdown tables wrap headers and values inside each
column. Resizing the full-screen view reflows the table. Very narrow views
remove padding and show columns in groups, without clipping the text. At startup the width of emoji and composite graphemes is measured in your terminal through cursor position, so table borders and padding match actual cells; if the terminal does not answer, the standard calculation is used. The source message text is unchanged.

LaTeX math in the transcript (`SPEC-T` §5.13, `D-148`): inline
`$...$`/`\(...\)` and display `$$...$$`/`\[...]` in user and assistant
messages render as Unicode (Greek letters, operators, fractions, roots,
matrices/`cases`, limits, `\text`) with no external programs and no
separate setting (pi 1.10.0 has no `markdown.latex`; rendering is on by
default like pi). Unsupported or malformed formulas, layouts wider than
the available width, and unterminated formulas while streaming stay as
raw LaTeX; fenced code blocks stay code (for `latex|math|tex` the
`[<lang> text fallback]` + source text fallback is kept); thinking stays
raw; plain/`NO_COLOR` is safe and rows never exceed the terminal width.

Mermaid diagrams in the transcript (`SPEC-T` §5.14, `D-148`): fenced
`mermaid` blocks (flowchart/graph with `subgraph`, sequence, class,
state, ER, pie, mindmap, timeline, gitGraph) in user messages, assistant
answers and final summaries render as Unicode art (`pkg/mermaid`, a port
of `lovely-mermaid` with no external programs; thinking is not
rendered). The `markdown.mermaid` setting in `config.yaml` selects the
mode (`off` — always the `[mermaid text fallback]` + source text,
`final` — only completed blocks, `streaming` — the default, including
during streaming when an unterminated block updates as it arrives). A
horizontal graph-family diagram (flowchart/graph with `LR`/`RL`, state,
class, ER with a horizontal `direction`) that does not fit the width is
automatically re-laid out vertically (`TD`) and shown as that layout's
art; if the vertical art also does not fit, or on a render error, or on
a completed diagram with parser warnings, the text fallback is shown
(warnings add a `Mermaid diagram not rendered: <warning>` line); in color mode
roles (borders, text, lines, edge labels, title) and `classDef`/`click`
links are styled with the transcript theme; plain/`NO_COLOR` is safe and
rows never exceed the terminal width.

History is a structured human↔LLM dialogue (`REQ-TUI-023`, `D-66`):
three groups separated by blank lines — your question (under `You:`, without a `> ` prefix),
intermediate output between question and answer (thinking, tools, approval,
statuses, errors, queues) and the final assistant answer (`Assistant:` +
markdown). The theme sets tone and background for question and answer
(`user-message-text`/`user-message-bg`, `assistant-message-text`/`assistant-message-bg`).
The `light` theme also sets its own light base background (`background`) and
paints it across the whole screen so dark input text stays readable on any
terminal background.
Contrast hierarchy: the user question is clearly contrasting; intermediate
output (thinking, tools, approvals, statuses, queues) is muted and less
prominent, never contrasting; the final model answer is clearly contrasting
and distinguishable from intermediate output (normal readable theme text, no
forced bold). The speaker labels `You:` and `Assistant:` share one bright
bold colored style for the "who is speaking" category on their group
background. When a group has a background, it covers the entire row —
including trailing spaces and the scrollbar cell;
intermediate output is muted with a lower-contrast theme color
(`intermediate-text`/`intermediate-bg`, fallback `muted`). Markers stay
readable without color; plain/`NO_COLOR` remains readable. The layout adapts to terminal size (`REQ-TUI-020`): 80x24 and larger keep
the full two-line footer; small terminals down to 40x10 use a compact
one-line footer with the shortened directory and model name (extra fields
are dropped as space shrinks), keeping the editor, cursor, transcript and
input usable. TUI automated checks: `make tui-tmux-check` (tmux 80x24, pi comparison when
available) and `make tui-pty-check`; methodology — SKILL
`.agents/skills/we-tui-testing/SKILL.md`, registry
`doc/ai/qa/TUI-CHECKS.tsv`, protocol `doc/ai/qa/0001.tui-pi-parity.md`.

## Extensions

`we ext new|lint|test|pack|install|export|import|list|enable|disable|uninstall`.
Lua extensions run in the pure-Go embedded `gopher-lua` sandbox (no
`os/io/require`) with `json.encode/decode`, `we.log`, `we.permission` and a
call timeout; `we ext test` runs lint plus runtime smoke: Lua init/register, Go/Python sandboxed initialize/register (Go source must be built first, e.g. `go build -o main main.go`); `we ext invoke <path> <tool> [json]` calls a registered Lua/Go/Python tool directly for diagnostics; scaffolds from `we ext new` are working minimal examples for all runtimes.
The enabled flag is stored in `~/.we/extensions.yaml` (JSON `extensions.json`
is the second format; 0600, default enabled). `we ext uninstall <name> --yes
[--dir]` removes only the installed extension directory after validating the
manifest (symlinks/name mismatch refused). In the TUI the same management
commands are available through `/ext`: `/ext list`/`ls`, `/ext enable <name>`,
`/ext disable <name>`, `/ext uninstall <name> --yes` (without `--yes` — a
`confirm: run /ext uninstall <name> --yes` prompt and no removal),
`/ext config ...` and the authoring subcommands
`new|lint|test|invoke|pack|export|install|import|keygen`; changes to enabled
or removed already-loaded extensions apply on the next TUI start
(`REQ-TUI-045`).

`.we-pack` verification (D-48): `we ext keygen --out ./signer` creates an
Ed25519 key pair (`signer.key` 0600, `signer.pub`), `we ext pack <dir> --sign`
(or `--sign-key ./signer.key`) adds detached `MANIFEST.sig`; with `--sign`
the default key is auto-generated at `~/.we/keys/we-signing.key` when missing
and the user is told the paths/fingerprint (zero-config), and `we ext install
<pack>` prints `review-hash`/signature/permissions before requiring `--yes`;
put trusted `.pub` keys in `~/.we/trusted-keys` (or `--trusted-keys DIR`).
An untrusted or absent key requires explicit `--yes`; a tampered file or
invalid signature is rejected. `--review-token sha256:<hash>` pins the
reviewed package hash.

Go and Python extensions are JSON-RPC 2.0 stdio processes launched by `we run`/TUI inside Linux bubblewrap with sanitized env, host secret/agent-store masking and network disabled unless declared (`D-36`); without bubblewrap they are unavailable with an explicit error. For Go, build `go build -o main main.go`; the built sibling `main` is used automatically when the manifest entry is `main.go`. `we ext test` validates manifests/entries and Lua loading; `we ext invoke <path> <tool> [json]` calls a registered Lua/Go/Python tool directly.

Enabled Lua extensions installed under `~/.we/ext/<name>` (and trusted `.we/ext/<name>`) are loaded by `we run` and the TUI: their `register()` tools are registered beside built-in/MCP tools and invoked through `invoke(name, args)` with timeout limits; registered `hooks` receive lifecycle/agent events (`agent_start/end`, `tool_call`, `tool_execution_start/end`, `tool_result`, `message_update`, `error`) with isolated errors, and registered `commands` appear as TUI `/<name>` commands; Lua capability helpers `we.fs`/`we.exec`/`we.secrets` enforce manifest permissions. Disabled extensions and conflicting tool names are skipped. Project extensions require `we trust allow`.

## MCP

`we mcp add <name> --command ...` configures stdio servers; `--url https://...`
configures Streamable HTTP (JSON or SSE responses, custom headers via
`--header`). The `mcp` command supports operations
`list|add|edit|remove|enable|disable|expose|probe|call|login|logout`
(in the TUI — `/mcp`). Project `.we/mcp.yaml` is loaded only after `we trust allow`.
`we mcp probe <name>` runs initialize/tools/list and `we mcp call <name> <tool> [json]` invokes one tool; `we run` and TUI register
direct `mcp__<server>__<tool>` tools; `exposure: deferred`/`codemode` servers are searchable through the `tool_search` meta-tool, which enables matching tools for the next model step. OAuth login/logout (D-35): `we mcp login <server>` runs an authorization-code + PKCE browser flow with a local callback, auto-registers the OAuth client when no client-id is configured, and stores the access token in `auth.yaml` (0600, never printed); `we mcp logout <server>` removes it. For servers with explicit headers use `--header` instead; secrets are not shown in general `get`/`show`/`list`.

Extensions with `runtime: mcp` are loaded by `we run`, the TUI and `we doctor`: an enabled extension reads its manifest `entry` (`mcp.yaml`/`mcp.json` or another name such as `servers.yaml`) as MCP server configuration. Servers from user extensions (`~/.we/ext`), then trusted project extensions (`.we/ext`) are added alongside explicit `~/.we/mcp.yaml`/`.we/mcp.yaml`; the explicit file overrides an extension server with the same name, `--no-extensions` disables extension servers and `--no-mcp` disables all MCP servers. An invalid extension server is skipped with a warning.

External Firefox servers: `we` is an MCP client and does not contain built-in MCP servers (`we mcp-server`/`--builtin` are absent). Firefox is connected as an external server: a separate executable file `we-mcp-firefox` (build `make build-mcp-firefox`, stdlib Go, WebDriver BiDi on `127.0.0.1`, tools `browser_status`, `browser_tabs`, `browser_navigate`, `browser_snapshot`, `browser_click`, `browser_type`, `browser_evaluate`, `browser_screenshot`, `browser_wait`) through `servers.yaml` of the `runtime: mcp` extension (`we ext pack extensions/firefox`, then `we ext install firefox-0.1.0.we-pack --yes`) or an `mcp.yaml` entry (`we mcp add firefox --command we-mcp-firefox`). An alternative is any third-party external MCP server, for example `npx -y @playwright/mcp --browser firefox`, listed in `servers.yaml`/`mcp.yaml`. Connecting or replacing the server requires neither changing nor rebuilding the `we` executable file. Limitations: only Firefox with WebDriver BiDi is controlled; an active foreign BiDi session on the same port produces an explicit error; page content is untrusted input and its instructions must not change `we` permissions or policy.

### MCP API and extension methods

The `we` MCP client is configured by `~/.we/mcp.yaml` (or `mcp.json`),
project `.we/mcp.yaml` and the `we mcp`/`/mcp` command
(`list`, `add`, `edit`, `remove`, `enable`, `disable`, `expose`, `probe`,
`call`, `login`, `logout`); `exposure` selects `direct`, `codemode` or
`deferred`, OAuth tokens live in `~/.we/auth.yaml` (0600), and `we doctor`
and `we mcp probe` show server status without secrets.

An external MCP server is a separate process or HTTP endpoint: stdio
(line-delimited JSON-RPC 2.0, stdout carries only protocol messages, stderr
is diagnostics) or Streamable HTTP/SSE; required methods are `initialize`,
`tools/list`, `tools/call`; a tool is described by
`name`/`description`/`inputSchema`, a result by `content`/`isError`.
Tools are registered as `mcp__<server>__<tool>` (or via `tool_search` for
`codemode` and `deferred`) and obey `we` permissions, approvals and masking.
Example — external `we-mcp-firefox` (`browser_*`): build with
`make build-mcp-firefox`, the `extensions/firefox` package with `runtime: mcp`
or `we mcp add firefox --command we-mcp-firefox`; rebuilding the `we`
executable file is not required. `we` remains an MCP client: there is no
built-in MCP server and no `we mcp-server` subcommand.

The second extension method is a Lua extension (`runtime: lua`): the
`manifest.yaml` with permissions (deny by default), functions `register`,
`invoke`, `event`, `shutdown`, tools/commands/hooks/flags and the
capability API (`we.fs`, `we.exec`, `we.secrets`, `we.config`, `we.net`,
`we.model`, `we.agent`, `we.session`, `we.storage`, `we.events`, `we.ui`).
Both methods, formats and examples are described in detail in the
[extension author guide](extensions.en.md).

## Workspace index

`we` does not contain a built-in indexer. Workspace indexing is done by
external index provider extensions: the reference providers in
`extensions/index-*` cover Bash, C/C++ (with headers), C#, Markdown/TXT/man,
Go, JavaScript/TypeScript, Lua, Python and Rust. Each provider declares
`provides.index` in its manifest, owns its analyzer and keeps its own private
SQLite database; the core only provides the registry, selection, file broker,
private store, validation, merging, limits, redaction and formatting. Install
a provider as an ordinary extension (`we ext pack extensions/index-go`,
`we ext install <pack> --yes`, `we ext enable index-go`); details are in the
[extension user guide](extension-user-guide.en.md) and the
[extension author guide](extensions.en.md). Without an enabled provider,
`we idx` prints `no index provider available (install and enable an index
provider extension, for example index-go, index-c-family, index-rust,
index-docs)` and exits 1; `we doctor` shows the same diagnostic and the
read-only `idx` agent tool is not registered. No model call, workspace scan or
cache access happens in that case; `--no-extensions` or a revoked grant
removes the tool the same way.

Each provider stores one private SQLite database per provider and canonical
workspace root under `$WEIDX_STORE_DIR` or
`${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/<provider>.sqlite` (directory
0700, file 0600, `O_NOFOLLOW`), outside git; the legacy single-store locations
`${XDG_CACHE_HOME:-~/.cache}/we-idx-db/` and `we-idx/` are not used. The quota
defaults to 64 MiB for all provider databases of one root together and is
overridden by `WEIDX_QUOTA_MB` (1..8192 MiB); it counts all databases and
their `-journal`, `-wal` and `-shm` sidecars, and a write that would exceed it rolls back without damaging the
published snapshot. The quota can also be set with the configuration key
`index.quota-mb` (1..8192, default 64); `WEIDX_QUOTA_MB` wins over
`index.quota-mb`, which wins over the default. The provider order is set by
`index.priority` (a list of provider ids), and `index.disabled` keeps a
provider registered but never selected — the explicit way to resolve a
coverage conflict; the same id in both lists is a configuration error.
Freshness is defined by the provider: the reference
providers compare the scan with content `sha256` fingerprints before every
query, re-analyze only changed files and publish a generation in one
transaction. Directories named `target` follow the usual indexing rules and
may include generated source code.

- CLI: `we idx build|check|stats|search <text>|sym <name>|refs <name>|file <path>|map [filter]|docs [filter]|export|mcp`; options `--root DIR`, `--json`, `--limit N` (default 200, max 500), `--language LANG`, `--provider ID`, `--path FILE`, and with `build` the option `--maps` regenerating `doc/ai/index/{PACKAGES,DOCS,README}.txt` through the standalone deterministic generator (`make index`, gate `make index-check`). Exit codes: 0 success; 1 missing or stale `check`, empty query result, no matching provider or provider failure; 2 usage error.
- Output: declarations and sections use compact `path:start-end` ranges, references `path:line`; the facade validates untrusted provider replies, merges and deduplicates records from several providers, applies limits and redacts secret-like values before CLI, JSON, tool and MCP output.
- Partial and error matrix: a provider reply is `complete`, `partial` or `error`; the aggregate reply names the partial or failed provider and never drops it silently. Structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed; `refs` and `search` return a marked partial result when a provider is partial.
- Agent tool `idx` (read-only): registered only when at least one enabled, trusted and non-revoked provider is active; actions `search|sym|refs|file|map|docs|stats`, input `action`/`query`/`name`/`path`/`filter`/`limit`/`language`/`provider`; it belongs to the read-only permission class (`ask`/`accept-edits`/`full-access`, `read-all`/`all` directives, read directory grants).
- Other agents: `we idx mcp` runs a stdio JSON-RPC 2.0 MCP server (`initialize` echoing protocolVersion, `ping`, `tools/list`, `tools/call`) with tools `search|symbol|refs|file|map|docs|stats` and no network ports; without a provider the bridge still starts and tool calls return the explicit diagnostic as an error; `we idx export [--root DIR]` prints a JSON snapshot from one transaction with secret masking and refuses partial input: it carries up to `--limit` records per provider, `truncated` marks that more records exist, and derived `refs`/`map` views are not part of the snapshot.
- Security: the workspace broker never follows symlinks and refuses non-text files, secret-like names, paths outside the workspace root and oversized files; the `index` grant is rechecked at every call; private database files are checked by owner, type, mode, link count and size; secret-like values are redacted in CLI/JSON/tool/MCP output; structural answers and export refuse partial analysis.
- `we doctor` and `we idx stats` show per-provider status, contract version and counters, or the no-provider diagnostic.
- TUI: `/idx <build|check|stats|search|sym|refs|file|map|docs|export> [args]` runs the same subcommands and flags through the index provider facade and prints the output in the transcript without a model call or approval; without arguments it prints the usage hint, `TAB` completes the ten subcommands and the flags (`--maps` after `build`), and `/help /idx` (or `/idx --help`) shows the command help. Without an installed or enabled provider it returns the explicit no-provider diagnostic (`error: we idx: no index provider available ...`) with no scan or cache access; `/idx mcp` is rejected in the TUI because the stdio MCP bridge is CLI-only (`we idx mcp`).

```bash
we idx build
we idx search "workspace index"
we idx sym ServeMCP
we idx refs ParseDirective
we idx check
we idx export
we idx mcp
```

### Connecting other agents (opencode, pi, codewhale)

There is one bridge — `we idx mcp`; it lives in the agent configuration
(MCP stdio, no ports, no server installed into the project):

- **opencode** — `~/.config/opencode/opencode.jsonc`, branch `mcp.servers`
  (`opencode mcp add weidx --global -- we idx mcp`):

```jsonc
"mcp": { "servers": { "weidx": { "type": "local", "command": ["/path/to/we", "idx", "mcp"] } } }
```

- **pi** — `~/.pi/agent/mcp.json` (global) or `.pi/mcp.json` in a trusted
  project; `"exposure":"direct"` gives `mcp__weidx__<tool>` tools (default is
  `codemode`), check with `pi mcp list`:

```json
{"mcpServers":{"weidx":{"command":"/path/to/we","args":["idx","mcp"],"exposure":"direct"}}}
```

- **codewhale** — `~/.codewhale/mcp.json` (global) or `.codewhale/mcp.json` in
  the project; check with `codewhale mcp tools weidx`:

```json
{"mcpServers":{"weidx":{"command":"/path/to/we","args":["idx","mcp"]}}}
```

- **CLI baseline** (no MCP, no agent configuration) — the same queries in a
  shell: `we idx search <text>`, `we idx sym <name>`, `we idx refs <name>`,
  `we idx file <path>`, `we idx map [filter]`, `we idx docs [filter]`,
  `we idx stats`; `we idx check` reports index freshness (exit 1 — the index
  is missing or stale; the next query refreshes it automatically).

### Repository navigation (template for the project `AGENTS.md` section)

```markdown
## Repository navigation

- "Where is this / who calls it" — use the `we` index first, then `grep`/`find`:
  1. `we idx search "<text>"` — declarations and documents;
  2. `we idx sym <name>` / `we idx refs <name>` — declaration and mentions;
  3. `we idx file <path>`, `we idx map [filter]`, `we idx docs [filter]`,
     `we idx stats` — file, package map, documents, provider state.
- MCP `weidx` is connected — the same actions as tools `search`, `symbol`,
  `refs`, `file`, `map`, `docs`, `stats` (names depend on the agent:
  `mcp__weidx__symbol`, `weidx.symbol`, `mcp_weidx_symbol`): call them,
  not only the CLI.
- `we idx check` — index freshness; each active provider refreshes its store
  before a query.
  Cite `file:line` in the answer; `grep`/`find`/full reads are the fallback.
```

### When a navigation result is incomplete

- Agent `idx`: the model receives up to 16 KiB, with `partial` diagnostics
  taking priority over whole result lines. `...[truncated]` means records
  were omitted, not that a provider is partial. A complete empty result is
  `no matches`; a structural action that depends on a partial provider
  still fails. The text limit does not apply to `we idx`, `/idx`, MCP or
  JSON. For example, ask the agent to search for `ServeMCP` again with
  `path` set to `internal/cmd`, then read the returned range.
- Agent `grep`: `limits.search-max-lines` is shared across the entire call.
  `...[truncated]` appears only if another allowed match was found within
  the existing 5,000-entry traversal limit. Without a marker, do not assume
  the search visited the whole tree; retry in a specific directory or file.
- Agent `read`: `offset` counts from line 1 and `limit` counts lines. The
  tool selects the source range before applying `limits.read-max-bytes`.
  If `...[truncated]` appears, ask for fewer lines, for example
  `offset: 32770, limit: 10`. A confirmed end of file is not an error. If the tool
  cannot check the whole file or the file exceeds the larger of 16 MiB and
  `limits.read-max-bytes`, it returns an error without content, even for the
  first line.

## Help and man pages

```bash
we -h            # short option list (flag style)
we --help        # full English help (description/env/flags/examples)
we help run
we help models
man we           # doc/man/we.1 (EN), doc/man/we.ru.1 (RU)
```

## Files

The default agent directory is `~/.we/` (overridden by `WE_AGENT_DIR` or
the global `--agent-dir`). All configuration files are YAML by default;
JSON is the second format (`*.json` file). Exact key lists: `we --genconf`
/ `SPEC-B` §2.

- `~/.we/config.yaml` (`config.json`) — settings: theme, permissions,
  redaction, limits, TUI/mouse, `session-dir`; the pi alias `models` is
  an input-only alias of `enabled-models` (merged on load, written back
  as `enabled-models`; it has no separate leaf or command);
- `~/.we/models.yaml` (`models.json`) — providers and models
  (`default-model`, `default-ref`, `last-model`, `providers`, cost/energy);
  `default-model` accepts `provider/model[:thinking]`, `last`, `default`
  or `auto` (explicit selector fallback is `default-ref`);
- `~/.we/auth.yaml` (`auth.json`, 0600) — provider and MCP keys/tokens;
- `~/.we/permissions.yaml` (`permissions.json`, 0600) — permission rules
  and grants (keyed by canonical workspace path);
- `~/.we/mcp.yaml` (`mcp.json`) — MCP servers (stdio/HTTP/OAuth);
- `~/.we/mcp-hashes.yaml` — MCP tool-definition hashes for rug-pull checks
  (remove a server entry to re-approve changed tools);
- `~/.we/lock/` (0700) — write-lock files for configuration files
  (`config.yaml.lock`, `models.yaml.lock`, mode 0600; project files use
  `.we/lock/`); `*.lock` files are not created in configuration
  directories, and legacy `*.lock` files are removed on the next write;
- `~/.we/snapshots/<id>/` — pre-change file snapshots (0600) for write/edit
  operations; list/restore with `we snapshot list|restore`;
- `~/.we/audit/audit.jsonl` (0600) — append-only audit journal of normalized
  tool decisions (argument/resource digests, mode, rule, approver, result),
  subagent runs and security-sensitive configuration/redaction/trust/permission
  changes; raw arguments and secrets are never stored; view/export with
  `we audit list|export` (`WE_AUDIT_DIR` overrides);
- `~/.we/trust.yaml` (`trust.json`) — project trust decisions;
- `~/.we/keybindings.yaml` (`keybindings.json`) — TUI hotkeys (created
  on the first `/keys` or `/keys --defaults`; built-in
  defaults apply until then);
- `~/.we/extensions.yaml` (`extensions.json`) — extension enabled flags;
- `~/.we/themes/*.yaml` (`*.json`) — user TUI themes;
- `~/.we/sessions/` — **JSONL sessions** (`<id>.jsonl`); the directory is
  overridden by `WE_SESSION_DIR`, `--session-dir`, or the `session-dir` key
  in `config.yaml`; `--no-session` disables session persistence;
- `~/.we/ext/<name>/` — installed extensions; `~/.we/keys/we-signing.key` —
  Ed25519 signing key (0600); `~/.we/trusted-keys/*.pub` — trusted package
  verification keys;
- `~/.we/skills/`, `~/.we/prompts/`, `~/.we/agents/` — user skills,
  prompt templates and subagent roles (`agents/*.md` with `model`,
  `max-steps`, `max-tokens`, `max-duration`; plus compatible `~/.agents/skills/`);
- project files (loaded only after `we trust allow`): `.we/config.yaml`,
  `.we/models.yaml`, `.we/permissions.yaml`, `.we/mcp.yaml`, `.we/ext/`,
  `.we/skills/`, `.we/prompts/`, `agents/`, `AGENTS.md`/`CLAUDE.md`;
  project `permission-mode` and `redaction` can only narrow user settings.
  The editable project files are addressed with the shared options
  `--path FILE` (`config`, `models`, `mcp`, including the tree root:
  `we config --path .we/config.yaml ...`, `we models --path
  .we/models.yaml ...`) and `--scope project [--project <ws>]` (`mcp`,
  including `edit`, the `servers.<name>.*` paths and the tree: `we mcp
  --scope project ...`); `--path FILE` wins over `--scope`, `--scope
  global` is the default user file and the default workspace is the
  current directory. The TUI takes the same options after the slash command
  (`/config --path .we/config.yaml ...`, `/mcp --scope project ...`).
  Project `.we/permissions.yaml` is a read-only narrowing policy: commands
  never write it, grants go to the user `permissions.yaml` keyed by
  workspace and `we permissions list --project <ws>` shows the project-file
  rules.

## Appendix A. Command and option reference

Quick reference. Full descriptions: `we --help`, `we help <command>`,
`we <command> -h`/`--help`, and the man pages `doc/man/we.1` / `doc/man/we.ru.1`.

### Commands

| Command | Purpose |
|---|---|
| `we [options] [--] [@files...] [prompt...]` | default task (same as `we run`) |
| `we run [options] <prompt...>` | one tool-using agent run; `-p` — print mode |
| `we tui` | interactive TUI (`fullscreen`/`regular`) |
| `we version` | version, git hash and build time |
| `we config ...` | `config.yaml` tree: `we config <path>` (read), `we config <path> <value>` (write), `we config unset <path>`, `show\|validate\|reload`; file ops `init/path/migrate/edit/reset`; `--path FILE` addresses another file (`.we/config.yaml`); bare on a TTY — interactive tree |
| `we redaction ...` | `status\|policy\|reset\|preview` (settings are `redaction.*` leaves in `config.yaml`: `we config redaction.policy`) |
| `we models ...` | wizard on a TTY or with `--interactive`; `list/add/edit/remove/provider/model/energy/calibrate`; `--path FILE` addresses another file (`.we/models.yaml`) |
| `we keys ...` | `list/reset/--defaults/<action> <keys\|default\|disable>`; interactive editor on a TTY |
| `we mcp ...` | `list/add/edit/remove/enable/disable/expose/probe/call/login/logout`; `--scope project [--project <ws>]` edits the project `.we/mcp.yaml`, `--path FILE` an explicit file |
| `we permissions ...` | `list/allow/deny/revoke/reset/mode/read-all/all` (the project `.we/permissions.yaml` is read-only) |
| `we trust ...` | `status/allow/deny/reset/list` |
| `we auth ...` | `status/set/login/logout/check/print-api-key/print-bearer-token` (secrets hidden) |
| `we audit ...` | `list/export/path` (local audit journal) |
| `we diag` | `--output FILE` (secret-free diagnostic bundle) |
| `we snapshot ...` | `list/restore <id>` (pre-change file snapshots) |
| `we session ...` | `list/show/export/import/delete/fork/rename` |
| `we ext ...` | `new/lint/test/pack/install/export/import/list/enable/disable/uninstall/keygen` |
| `we doctor` | diagnose configuration, providers, permissions and paths |
| `we idx ...` | workspace index: `build/check/stats/search/sym/refs/file/map/docs/export/mcp` (per-provider SQLite store outside git, refreshed on demand) |
| `we handbook ...` | embedded bilingual handbook: `list`, `<topic>`, `search <query>`, `manual/extensions/faq/features/readme/roadmap/man`, `full/all`, `export`, `--lang`, `--format`, `--json` |
| `we init [dir] [--yes] [--claude]` | create project instructions `AGENTS.md` (and `CLAUDE.md` with `--claude`); explicit confirmation, no overwrite |
| `we voice ... | we say ...` (flat commands) | voice commands: `we voice`, `voice-stop`, `voice-level`, `voice-lang`, `voice-model`, `voice-settings` — input; `say [--lang auto\|ru\|en\|mixed] [--file FILE] [--out FILE] [TEXT...]`, `say-test`, `say-list`, `say-select`, `say-read`, `say-engine`, `say-player`, `say-settings`, `say-stop` — output; `transcribe [--lang auto\|ru\|en] [--model base\|small] [--out FILE] FILE` — file mode: WAV/FLAC to UTF-8 transcription (`/transcribe`); `voice-shortcuts [NAME [KEY]\|reset\|--defaults]` and `voice-shortcuts-wizard` — `voice`/`say` hotkeys (single defaults table — SPEC-Y §9.1, also editable in `~/.we/ext-config/voice.yaml`); names match TUI `/voice-*`, `/say-*` and `/transcribe` |
| `we help [command]` | full help |

### Main options

| Option | Purpose |
|---|---|
| `-h`, `--h` | short option list (flag style) |
| `-help`, `--help`, `help` | full English help: description, env, flags, examples |
| `-v`, `--version`, `-version`, `version` | version, git hash and build time |
| `-p`, `--print` | print mode for one prompt |
| `--mode text\|json\|rpc` | `we run` output mode (JSONL for `json`/`rpc`) |
| `--provider`, `--model` | provider and model (`provider/model[:thinking]`) |
| `-c`, `--continue`, `--session`, `--no-session` | sessions (continue/select/do not save) |
| `--approve`, `--no-approve` | one-run project trust/deny |
| `--auto`, `--full-access`, `--yolo` | full tool access (with warning) |
| `--tools`, `--exclude-tools`/`-xt`, `--no-tools`/`-nt` | tool allowlist/exclusions/disable |
| `--no-context-files` | do not read `AGENTS.md`/`CLAUDE.md` |
| `--system-prompt`, `--append-system-prompt` | system prompt (text/file) |
| `--list-models [text]` | list models matching text and exit |
| `--agent-dir DIR` | global state/configuration directory before a command |
| `-C DIR`, `--workdir DIR` | global command working directory before the command (`~`/`~/` expand; `/cd` parity) |
| `--tui-mode fullscreen\|regular` | global TUI mode before a command |
| `--offline` | disable startup network operations (same as `WE_OFFLINE=1`) |
| `--verbose` | enable verbose diagnostics and debug logging |
| `--log-level debug\|info\|warn\|error` | global logger level before a command |
| `--resume ID` | resume a session (TUI or prompt/command) |
| `--export FILE [out]` | export a session to HTML/JSONL and exit |
| `--genconf`, `--genconf-yaml`, `--genconf-json`, `--mkconf`, `--updateconf`, `--backup`, `--no-comments`, `--showconf`, `--reset` | generate/update/show/reset configuration |
| `WE_AGENT_DIR` | agent directory (default `~/.we`) |
| `WE_PROVIDER`, `WE_MODEL`, `WE_BASE_URL` | provider/model/base URL overrides |
| `WE_PERMISSION_MODE`, `WE_MAX_TOKENS`, `WE_MAX_STEPS` | permission mode and run limits |
| `WE_SESSION_DIR`, `WE_LOG_LEVEL` | session directory and logger level |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`, `GEMINI_API_KEY` | provider keys (or `~/.we/auth.yaml`, 0600, or custom `api-key-env`) |

## Appendix B. Redaction template library format

The template library describes what counts as a sensitive fragment and how
to replace it. A template defines a complex expression, the sensitive part
inside it (one or more captures), validators and a replacement rule. The
embedded library (`pkg/redact/detect/embedded.yaml`, 56 templates) works
without configuration; external YAML, JSON or TXT libraries are merged over
it by template `id`.

### B.1. Template

| Field | Purpose |
|---|---|
| `id` | Unique template identifier; an external template with the same `id` overrides the embedded one |
| `kind` | Entity kind (`INN`, `PASSPORT`, `PATH`, `EMAIL`, ...) |
| `description` | Diagnostic description |
| `pattern` | RE2 expression of the complex context (for example, `паспорт ... (серия) ... (номер)`) |
| `capture` | Group number or name to replace; the `secret` group is used by default, otherwise the whole match |
| `captures` | List of groups (numbers/names) for several sensitive parts of one expression |
| `validators` | Named value/context validators (checksums, format, false-positive rejection) |
| `validate-full` | Run `validators` on the full match (needed for expressions with several `capture` items) |
| `context` | Declarative context checks: `window`, `before-any`, `after-any`, `reject-before`, `reject-after` |
| `replace` | Replacement rule (`transform.Rule`, see B.2) |
| `priority` | Priority for equal spans (higher wins) |
| `disabled` | Disable a template (including an embedded one) |
| `dictionary` | Dictionary name for a word-list template (when `pattern` is empty) |
| `ignore-case` | Case-insensitive matching for a word-list template |
| `words` | Inline word list for a word-list template (external templates; not used by the embedded library) |

Example of a template with a sensitive part inside a complex expression:

```yaml
- id: ru-passport
  kind: PASSPORT
  description: Russian internal passport series and number
  pattern: '(?i)паспорт[^\n]{0,60}?(?P<series>\d{2}\s?\d{2})\D{0,20}?(?P<number>\d{6})(?:[^\d]|$)'
  captures: ["series", "number"]
  validate-full: true
  validators: ["passport_rf"]
  replace:
    kind: chars
    classes:
      "0-9": "0-9"
```

### B.2. Replacement rule (transform.Rule)

| Field | Purpose |
|---|---|
| `kind` | Generator: `auto`, `chars`, `digits`, `letters`, `path`, `url`, `email`, `domain`, `uuid`, `ip`, `ipv4`, `ipv6`, `mac`, `secret`, `password`, `pem`, `geo`, `address`, `phone`, `person`, `login`, `bik`, `iban`, `account`, `bank`, `inn`, `snils`, `card`, `ogrn`, `ogrnip`, `dictionary`, `keep` |
| `classes` | Mapping "source class -> target class" (for example, `"0-9": "0-9"`, `"A-Z": "A-Z"`, `"А-Я": "А-Я"`); characters outside classes are preserved |
| `preserve` | Literal characters that are always preserved |
| `checksum` | Which checksum to recalculate: `inn`, `inn10`, `inn12`, `snils`, `luhn`, `iban`, `ogrn`, `ogrnip`, `account` |
| `dictionary` | Dictionary name for the `dictionary` rule |
| `bik` | Explicit BIK for the bank account control key (otherwise the BIK is searched in the surrounding text) |

Named character classes: `digit`/`digits`, `latin_lower`, `latin_upper`,
`latin`, `cyrillic_lower`, `cyrillic_upper`, `cyrillic`, `greek_lower`,
`greek_upper`, `hex_lower`, `hex_upper`, `alnum`, `alpha`, `word`; ranges
and literals (`0-9`, `a-z`, `А-Я`, `0-9A-F`) are also accepted. Case,
script and punctuation are preserved; digits become digits, Cyrillic stays
Cyrillic and Latin stays Latin. When no structural substitution applies, a
same-script/same-length/same-case/same-punctuation gibberish substitute is
used; a placeholder token `__WE_<nonce>_<KIND>_<n>__` is only the last-resort
fallback. Checksums (INN 10/12, SNILS, OGRN/OGRNIP, Luhn, IBAN, the Russian
bank account control key derived from the BIK) remain valid; the BIK
substitute keeps its last three digits so the account pair stays valid.

### B.3. External YAML/JSON/TXT libraries

An external library provides `version`, `name`, `templates`, `dictionaries`
and is loaded through `pkg/redact/detect.Load`/`LoadFile`/`Merge`,
`Options.Libraries`/`Options.Library`, `Engine.LoadLibraryFile` or
`Engine.LoadLibrary`; unknown fields, duplicate `id` values, invalid templates,
rules and exceeded limits are rejected (fail-closed), and the file is read as
a regular non-symlink file only. YAML supports a restricted subset: block
mappings and sequences, plain and quoted scalars, comments, empty `[]`/`{}`;
anchors, aliases, tags and block scalars are not supported.

```yaml
version: 1
name: my-templates
dictionaries:
  names: ["Иван", "Пётр", "Сергей"]
templates:
  - id: my-name
    kind: FIO
    dictionary: names
    replace:
      kind: dictionary
      dictionary: names
  - id: my-number
    kind: CUSTOM
    pattern: 'ID-(\d{6})'
    capture: 1
    replace:
      kind: digits
```

```json
{"version":1,"templates":[{"id":"my-email","kind":"EMAIL","pattern":"[a-z]+@example\.org","replace":{"kind":"email"}}]}
```

```text
SECRET	my-literal-token
CUSTOM	ID-([0-9]{6})	1	digits
```

TXT format: one line per template; fields are tab-separated; `#` starts a
comment; form 1: `KIND<TAB>literal` (exact value with word boundaries);
form 2: `KIND<TAB>regex<TAB>[capture][<TAB>rule][<TAB>validators]`.

### B.4. Embedded library, dictionaries, style and disabling

- The embedded library (`embedded.yaml`) covers Russian documents and
  requisites (INN, SNILS, Russian passports, birth/marriage certificates,
  BIK, bank account, KPP, OGRN/OGRNIP, IBAN, postal index), international
  identifiers and contacts (cards, email, URLs and URL passwords, phones,
  addresses, postal codes, GPS, UUID, IP, MAC), Linux/macOS/Windows/UNC
  paths, secrets/tokens/JWT/Bearer/Basic, passwords and PEM keys.
- No dictionaries of names, surnames, cities, languages or car brands are
  embedded; dictionaries are supplied by an external library
  (`dictionaries`) or configuration (`Options.Dictionaries`) and used by the
  `dictionary` rule; the substitute picks another dictionary word and keeps
  the original case pattern.
- The default style is `surrogate` (format-preserving reversible
  substitution); `placeholder` is the emergency fallback and legacy session
  compatibility mode (sessions saved before the default changed contain
  old placeholder tokens: on resume they stay in the history, and unknown
  ones fail the tool call loudly with an `unresolved redaction placeholder`
  error asking you to repeat the value; nothing is guessed); emergency
  disabling/rollback is `redaction.style:
  placeholder`, `redaction.policy: send`, `Enabled: false`.
- The vault (`value <-> substitution`) stays in process memory only;
  `Unmask`, `StreamDecoder` and `Unresolved` support both styles; a
  substitution is deterministic within the engine, unique, never equal to the
  source, and repeated masking is idempotent.
- Arbitrary user fragments are masked by the inline marker
  (`prefix`/`close`/`escape`), `redaction.tags`, and in the API by
  `MaskValue`/`MaskFragments`; `UnmaskValue` restores one substitution.

### B.5. Dumping and editing the template library

The embedded library (`pkg/redact/detect/embedded.yaml`, 56 commented
templates) is built into the executable file (`go:embed`) and is used when
the settings directory has no `redaction-templates.yaml` file (directory:
`WE_AGENT_DIR`, `paths.agent-dir` or `~/.we`). The settings file is the main customization
path: when present it replaces the embedded library as the base (so deleting
a template from the file really removes the rule), while `redaction.libraries`
still merges additional libraries over it.

Create the defaults file (a copy of the embedded library) and edit it in a
normal editor:

```bash
we redaction templates --write            # create ~/.we/redaction-templates.yaml
we redaction templates --write --force    # overwrite an existing file with defaults
/redaction templates write                # the same in the TUI
we redaction templates                   # print the embedded YAML to stdout
we redaction preview "mail alice@example.com"  # check the result without sending
```

- Editing is done in a normal editor (`$EDITOR`, `vim`, ...) only: the full
  CLI/TUI configuration accessibility requirement (`INV-CFG-002`) does not
  apply to this file; CLI/TUI only create the embedded copy and print it.
- Delete a rule by removing the `- id: ...` item from `templates`; disable it
  without deleting via `disabled: true`; add a rule by adding an `- id: ...`
  item with `pattern`, `capture`, `validators`/`context` and `replace`.
- After editing, validate the file via `we redaction preview`; invalid input
  (invalid regex, unknown field, exceeded limits) is an explicit error, never
  silently ignored.
- To return to the embedded library, delete the `redaction-templates.yaml`
  file (or recreate it with `--force`).

Risk reduction: start with `we redaction templates --write`, remove or disable
templates that cause false positives in your context, add your own rules; for
sensitive data use `redaction.allowlist`, `redaction.surrogate-guard: reject`
to deny all unresolved surrogate shapes when needed (`warn`/`off` relax the
guard), and `we redaction preview` before real tasks. JSON/TXT
remain reserved formats for external libraries.
