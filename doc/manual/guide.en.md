# We Extend (`we`) 0.0.1 Operating Manual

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
| Model and wizard | `/model`, `/wizard` | `we models`, `we config model default <ref>`, `we config wizard` (interactive on a TTY or with `--interactive`) |
| Pricing and energy | `/energy` | `we models energy`, `we models calibrate` |
| Task input | typing in the TUI editor | `we run "<prompt>"`, `we -p "<prompt>"` |
| Permissions and mode | `/perm`, `/mode`, `/full-access` | `we perm ...`, `we run --permission-mode ...`, `--full-access`/`--auto`/`--yolo` |
| Project trust | `/trust` | `we trust ...`, `--approve`/`--no-approve` |
| Masking | `/redaction`, `/preview-request` | `we redaction ...`, `we run --preview-request` |
| MCP | `/mcp` | `we mcp ...` |
| Sessions | `/session`, `/resume`, `/export`, `/import` | `we --resume`, `we session ...` |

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

## Quick start

The shortest path from an installed `we` to the first task in the TUI:

1. Build and install the executable (see "Installation").
2. Run `we` in the project directory:

   ```bash
   cd /path/to/project
   we
   ```

   On a TTY with no arguments `we` opens the TUI. With an empty
   configuration the TUI shows a setup warning and hints; run `/wizard`
   (or `we config wizard ...`) to configure a provider and model. The
   wizard is not started automatically; `/help` works first.
3. If the project contains `.we/`, `AGENTS.md`/`CLAUDE.md` or `agents/`,
   the TUI asks whether to trust it: type `y` or `n` (see "Project
   trust"). Project resources are not loaded without trust.
4. Describe the task in the editor and press Enter. When the agent needs
   a tool, the shared trust menu appears (`[approval] allow ...?`):
   `r` read-only / `w` read+write / `b` shell, then `1` once,
   `2` session, `3` project, `4` global; for `r`/`w` choose `c` (this
   resource only) or `a` (all files + subdirectories `**`). `d` denies,
   `Esc` goes back, `?` shows help. See "Action approvals in TUI".
5. Core TUI commands: `/help` (help), `/model` (model selection),
   `/mode` (permission mode), `/perm` (rules), `/trust` (trust),
   `/config` (settings).
6. For scripts or batch work use the CLI, for example:

   ```bash
   we run --mode json "run the tests and return JSONL events"
   ```

## First run and configuration

Without configuration, safe defaults apply: permission mode `chat`,
sensitive-data masking enabled, and no provider or model is preconfigured
(configuration is empty). Run `we config wizard` or `/wizard` in the TUI to
add a provider and model.

The interactive CLI mirrors the TUI wizards on the same shared engine: on
a TTY `we config wizard` without flags (or with `--interactive`) runs the
same steps as `/wizard` (prefilled values, `Enter` keeps the current
value, `K/M` suffix sizes, hidden API-key input, pricing/energy steps,
default selector, probe; on the `provider` step `TAB` cycles configured
providers, and a new name can still be typed); `we config setup` prompts for an area and runs
its wizard, while `we config setup <area> <value>` and
`we config setup <area> <param> <value>` apply a value directly (like
`/config`); `we config setup keys --defaults` resets `keybindings.yaml`,
and `we config setup keys` edits hotkeys (CLI accepts symbolic names; key
combination capture stays in the TUI). Without a TTY and without
`--interactive`, commands never wait for input and return an error.

Create configuration:

```bash
we config init                    # ~/.we/config.yaml (YAML is the default)
we config init --format json      # JSON is the second format
we --genconf                      # YAML template to stdout
we config validate
we config edit                  # open $VISUAL/$EDITOR (default vi) and validate
```

All `we` configuration files default to YAML; JSON is supported as the
second format (`config.json`, `auth.json`, `permissions.json`). An existing
JSON file is read and keeps its format when updated. Unknown configuration
keys produce a warning (shown by `we config validate/show`) and are preserved
on save; set `strict-config: true` or `WE_STRICT_CONFIG=true` to fail closed
with an error instead.

### Providers and models

```bash
we config provider add local --api ollama --base-url http://localhost:11434
we config model add local llama3.1 --name "Llama 3.1" --tools
we config model default local/llama3.1
we config model default last       # last selected model (persisted as last-model)
we config model default default    # explicit default reference (no built-in model)
we config model default auto       # first configured model in deterministic order
we models
we models --json
we --list-models local   # one-shot model search, same filters as we models

# Wizard (credential read from stdin, never echoed or written to the configuration file)
we auth check --json        # verify configured provider credentials
- In 0.0.1 `we auth` manages API-key credentials in `auth.yaml` (0600); `we auth login` stores an API key and `print-bearer-token` prints the effective key. On a TTY `we auth set/login` prompts for the key with hidden input (no echo via `internal/cliui.ReadSecret`); use `--api-key-stdin` for pipes. OAuth flows for LLM providers and refresh are deferred beyond 0.0.1 (`D-51`); MCP OAuth remains per `D-35`.
we auth print-api-key --provider anthropic   # explicit, never logs
echo "$OPENAI_API_KEY" | we config wizard \
  --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin
we config wizard ... --probe   # optional reachability probe after save (TUI wizard probes too)
```

Model reference: `provider/model[:thinking]`. Credentials live in
`~/.we/auth.yaml` (0600) or provider environment variables
(`OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`/`GEMINI_API_KEY`,
or a custom `api-key-env`).

### Model pricing and energy

Cloud model prices and local model energy parameters are stored in
`models.yaml` (and exposed by `we models --json`): `input-cost`,
`output-cost`, `cache-read-cost`, `cache-write-cost` — price per 1M tokens;
`currency` — currency code (USD by default); `power-watts` — GPU/CPU or
measured power; `energy-price-kwh` — electricity price per kWh;
`energy-j-per-token` — calibrated energy in joules per token. Set fields
with `we config model add|edit` flags, the optional `/wizard` step,
`we models energy`, or TUI `/energy`. The `/wizard` also asks optional
`context-window` (tokens), `max-tokens` (max output tokens), `thinking`
and `tools` (boolean capabilities); sizes accept `K`/`M` suffixes
case-insensitively (for example `130K`, `1M`, `1.5M`) in the wizard and
in `we config model add|edit` flags or `we config wizard`. For a new
model `context-window`/`max-tokens` show defaults `131072`/`32768` in
brackets — `Enter` accepts them, while `0`/`none`/`-` leaves the field
unset; `thinking`/`tools` default to `false`, `Enter` accepts the shown
value, and explicit `true`/`false` sets/clears the capability. Existing
models are prefilled with current values (`Enter` keeps them). Pricing
prompts explicitly mean price per 1M tokens (not the context window). Running `/wizard` again edits the
current model: prompts are prefilled with current values, `Enter` keeps
the old value, a new value updates only that field, an empty API key
keeps the existing credential, and a `last`/`default`/`auto` selector is
preserved on `Enter`. Calibration `we models calibrate`
runs a deterministic needle benchmark, verifies the answer, computes the
median `power-watts × duration / total_tokens`, and saves it to
`models.yaml`. When `energy-j-per-token` is set, energy is computed from
tokens and takes precedence over `power-watts`; with `energy-price-kwh`
energy is converted to currency. For cloud models calibration duration
includes network latency, so it is intended for local models.

```bash
we config model add cloud m1 --input-cost 0.30 --output-cost 1.20 --currency USD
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
with `we config get/set/unset limits.<key>`:

```yaml
limits:
  bash-timeout-ms: 30000          # default shell timeout (timeout_ms may lower/raise up to 10m)
  bash-max-output-bytes: 65536    # captured shell output cap (streamed into a bounded buffer)
  read-max-bytes: 262144          # read tool cap
  search-max-lines: 200           # grep match cap
  llm-timeout-seconds: 90         # provider HTTP timeout
  extension-timeout-seconds: 5    # extension start/register/invoke timeout
  session-max-tokens: 0           # 0 = unlimited; stops the run with a clear error
  session-max-cost: 0             # 0 = unlimited (configured currency)
  session-max-duration-seconds: 0 # 0 = unlimited wall-clock cap
  parallel-subagents: 4           # concurrent agent tool calls (1 = sequential)
  bash-memory-mb: 0               # 0 = unlimited; ulimit -v for shell commands
  bash-process-max: 0             # 0 = unlimited; ulimit -u for shell commands
  bash-file-size-mb: 0            # 0 = unlimited; ulimit -f for shell writes
```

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
| `ask` | workspace reads (`read`, `grep`, `find`, `ls`) | exploring and reading code |
| `accept-edits` | workspace reads and edits (`write`, `edit`) | active coding, commands still ask |
| `full-access` | all tools, approvals and guardrails bypassed (except managed policy) | deliberately, in an isolated environment |
| `all` | same as `full-access` | short directive alias for `full-access` |
| `read-all` | same as `ask`: all reads (`read`, `grep`, `find`, `ls`) without approval, writes/commands still ask | short directive alias for `ask` |

The mode can be set as follows:

- in the TUI: `/mode <mode>` changes the current session mode, `/perm mode <mode>` persists it to the configuration file, `/full-access` enables `full-access` for the session; `/config mode <mode>` also changes the mode;
- in the CLI: `we perm mode <mode>` persists `permission-mode`, `we run --permission-mode <mode>` and `we tui --permission-mode <mode>` set the run mode; `--full-access`, `--yolo` and `--auto` mean `full-access` for the run (with a warning);
- mode aliases: `read-all` equals `ask`, `all` equals `full-access`; they are accepted in `/mode`, `we perm mode`, `--permission-mode`, `WE_PERMISSION_MODE` and the `permission-mode` configuration key (normalized to `ask`/`full-access` in configuration);
- the `WE_PERMISSION_MODE` environment variable overrides the mode for a run;
- `we config get/set/unset permission-mode` accepts the same values and aliases.

### Action approvals in TUI

When the selected mode or a rule requires approval, the TUI opens the shared
trust menu with `[approval] allow <tool> "<resource>"?`:

- access: for `read/grep/find/ls` choose `r` read-only or `w` read+write;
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
- `r` read-only covers `read/grep/find/ls`; `w` read+write covers those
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

`/perm` without arguments opens the same menu for managing rules
(`l`=list, `x`=revoke, `0`=reset, `m`=mode); approval answers show the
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
`we perm read-all` and `we perm all` (the same names work
as an argument of `allow`/`deny`/`revoke` and in the TUI `/perm read-all`/`all`).
`read-all` expands to `allow` rules for `read`, `grep`, `find`, `ls` with
resource `**` (all workspace files and subdirectories); `all` covers all
built-in tools (`read`, `write`, `edit`, `bash`, `grep`, `find`, `ls`)
with `**`. The scope is set by `--scope session|project|user` (default
`project`); `revoke read-all`/`all` removes such rules, `deny` creates
denials. Guard hard-denies (secrets, protected paths, privilege escalation)
and managed policy still apply; use the `all`/`full-access` mode with a
warning to bypass guards completely.

The project-local `.we/permissions.yaml` (after trusting the project) may
only narrow permissions: it accepts `deny`/`ask`, while `allow` rules are
ignored. Managed policy has the highest priority and overrides user and
project rules and `full-access`; project `permission-mode` and `redaction`
can only tighten user settings.

In the TUI:

- `/perm` or `/perm list` shows the workspace, mode and rules with their source;
- `/perm allow read README.md` and `/perm deny bash "rm -rf *"` add a rule (default scope `project`);
- `/perm read-all` and `/perm all` grant a directive (all reads or all built-in tools on files and subdirectories `**`);
- `/perm revoke <id|tool> [resource]` and `/perm reset [scope]` remove or reset rules (`--scope session|project|user`);
- `/perm mode <mode>` persists the mode; `/mode` changes the current session mode; `/full-access` grants full access for the session.

The CLI provides the same operations through `we perm`:

```bash
we perm list                 # active rules and sources
we perm allow read README.md
we perm allow bash "git status *" --scope project
we perm deny bash "rm -rf *"
we perm revoke bash "git status *"
we perm reset --scope project
we perm mode full-access     # or chat|ask|read-all|accept-edits|full-access|all
we perm read-all             # read/grep/find/ls on all files and subdirectories
we perm all --scope session  # all built-in tools on files and subdirectories
we perm revoke read-all
```

### Workspace boundaries and guardrails

The working directory is the workspace root; file tools are confined to it
and symlink escapes are blocked. Even with an explicit approval (except
explicit `full-access`) the following are denied:

- privilege escalation (`su`, `sudo`, `doas`, `pkexec`, setuid, etc.);
- writes to protected paths: `.we/`, `.git/`, rules and instructions (`AGENTS.md`, `CLAUDE.md`, `*.rules`), hooks, CI (`.github/workflows`, GitLab CI), secrets (`.env`, `*.pem`, `*.key`, `id_rsa*`, `auth.yaml`);
- reads of known secret paths (`~/.ssh`, `~/.aws`, `~/.gnupg`, `~/.kube`, `~/.config/gcloud`, keychain);
- destructive commands (`rm -rf`, `dd`, `mkfs`, `git reset --hard`, `git push --force`, history rewriting);
- network and exfiltration commands (`curl`, `wget`, `nc`, `ssh`, `scp`, etc.) by default; cloud metadata, privileged sockets and SSH/credential helper access are blocked;
- dynamic/obfuscated constructs (`base64 -d`, `| sh`, `$(...)`, backticks) require explicit approval or `full-access`.

Shell commands run in a sanitized environment (secrets and `WE_*`
removed) with time/output/memory/process limits (see "Resource limits");
the process tree is terminated on limit exceedance or cancellation.

### Project trust

Project resources (`.we/`, `.we/config.yaml`, `.we/models.yaml`,
`.we/permissions.yaml`, `.we/mcp.yaml`, `.we/ext`, `.we/skills/`,
`.we/prompts/`, `agents/`, `AGENTS.md`/`CLAUDE.md`) are untrusted until
the user decides and are loaded only after trust. This protects against
instructions and rules from a foreign repository.

- In the TUI, startup in a project with such files prompts for trust: `y` trusts, `n` denies; later use `/trust [status|allow|deny|reset]`.
- In the CLI: `we trust status|allow|deny|reset|list` (the decision is stored in `~/.we/trust.yaml`/`trust.json`); one-run flags are `--approve` (`-a`) to trust and `--no-approve` (`-na`) to deny without writing the store.
- The `default-project-trust: ask|trusted|denied` setting (default `ask`) controls behavior without a stored decision; `/config project-trust <value>` or `we config set default-project-trust <value>`.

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

`we perm list` and `/perm` show `managed` rules; CLI and TUI
reject raising the mode above the cap. An unreadable or invalid policy file
is fail-closed.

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
- Structured logs use `xlog` on stderr only (never stdout in JSON/RPC or TUI): `--verbose` enables debug diagnostics, `--log-level debug|info|warn|error` (global or on `run`/`tui`), `WE_LOG_LEVEL` and `config.yaml: log-level` select the level; set `WE_LOG_FILE` to write rotated 0600 logfmt logs to a file instead of stderr; prompts, credentials and tool arguments are not logged.

## Sensitive-data masking

Enabled by default (`redaction.disable: false`): secrets/tokens/passwords/
keys, logins/usernames, email, URLs and domain names, phones, full names,
addresses, GPS coordinates, passports, SNILS (checksum), INN (checksum),
bank details (IBAN/BIK/account), bank cards (Luhn), absolute file paths and
custom-tagged values are masked before sending to the LLM and restored on
receive and before tool execution. The vault is kept locally in memory;
sessions/logs/audit store masked text.

The explicit inline marker `#hide[...]` force-masks a value (for example a
login/password, token, JWT, or phone): the LLM receives a reversible
substitution and the original value is restored in the answer. Escaping
`\#hide[...]` sends the literal marker without interpretation
(auto-detectors still run); `\\` is a literal `\` and `\]` is a literal
`]`. `prefix` (`#hide[` including the opening bracket), `close` (`]`) and
`escape` (`\`) are configurable in the configuration file, CLI and TUI;
`#[...]` is available via `prefix: "#["` with a Rust-attribute warning.
Substitution style is `placeholder` (default, opaque tokens) or `surrogate`
(format-preserving reversible substitution).

```bash
we redaction status
we redaction preview "mail alice@example.com path /home/alice/project"
we redaction preview "use #hide[my-login] and \#hide[literal]"
we redaction markers prefix "#["   # warns about Rust
we redaction markers close "]"
we redaction markers escape "\"
we redaction style surrogate
we redaction off    # if it interferes (prints a warning)
we redaction on
we run --preview-request "check @README.md"   # masked provider request, no send
```

Configuration keys:

```yaml
redaction:
  disable: false
  style: placeholder   # or surrogate
  entities: []         # empty = all default entity types
  allowlist: []        # values that are never masked
  tags:                # arbitrary literals -> tag
    "project-codename": CUSTOM
  markers:
    enabled: true
    prefix: "#hide["   # includes the opening bracket
    close: "]"
    escape: "\\"
```

In TUI: `/redaction [status|preview TEXT|on|off|markers ...|style ...]`,
`/preview-request`. The same keys are available via
`we config get/set/unset redaction.markers.*` and `redaction.style`;
project redaction settings can only narrow user settings.

`we "<prompt>"` is a shortcut for `we run "<prompt>"`: when the first
argument is not a registered command, it is treated as a prompt (use `--`
for prompts that start with a dash). Sessions: `we ls` (list saved sessions,
`--json`), `we --resume <id> "<prompt>"` or `we --resume <id> run ...`
(continue a saved session), `we session ...`. Extension packages:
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

## TUI

The TUI is the primary user interface; parity of its commands with the CLI
is described in "Introduction". `we tui` (or `we` on a TTY) opens the interactive screen
(header/transcript/editor/footer). Slash commands: `/help`, `/quit`, `/mode`,
`/full-access`, `/model`, `/perm`, `/redaction` and more. The full
list is `/help` (groups Models/settings, Permissions, Privacy, Sessions,
Context, General, Custom); `/help <command>` and `/<command> -h|--help` show
usage/description/arguments/examples without executing. Arguments and
subcommands (`/model`, `/thinking`, `/perm`, `/redaction`, `/theme`,
`/mode`, `/trust`, `/mcp`, `/resume`, `/export`, `/import`, `/login`,
`/logout`, `/energy` and more) have live completion; unknown commands suggest nearest
ones; dynamic `/skill:<name>` and prompt templates use the same registry.
`SKILL.md` skills are validated (`we ext lint <path>`: frontmatter
`name`/`description`, non-empty body); invalid skills are skipped with a
warning; `enable-skill-commands: false` (`WE_ENABLE_SKILL_COMMANDS=false`
or `we config set enable-skill-commands false`) disables
`/skill:<name>` registration/execution while keeping skills loaded as a
resource. Full TUI command list (`/help`, `SPEC-V-tui-commands.md`):
Models/settings — `/model`, `/thinking`, `/scoped-models`, `/config`,
`/lang`, `/wizard`, `/energy`, `/theme`, `/hotkeys`; Permissions — `/perm`, `/mode`,
`/full-access`; Privacy — `/redaction`, `/preview-request`; Sessions — `/new`, `/session`,
`/name`, `/resume`, `/fork`, `/clone`, `/export`, `/import`; Context —
`/compact`, `/tree`, `/reload`, `/trust`, `/mcp`, `/login`, `/logout`,
`/copy`, `/changelog`; General — `/help`, `/search`, `/debug`, `/quit`,
`/exit`; Custom — `/skill:<name>`, `/<prompt-template>`. Without a TTY, line
mode is used; with a TTY stdin the line/regular editor supports cursor
editing, history (Up/Down), TAB completion of commands/arguments/`@` paths
and Ctrl+C cancellation. `/lang [auto|ru|en]` switches the TUI language (`ui.lang`, default `en`; `auto` detects `WE_LANG`/`LC_ALL`/`LC_MESSAGES`/`LANG`), and `/config lang` (or `/config lang ru`) sets it; `/tree [filter]` opens the session history picker
(`default|all|user|assistant|noTools|tools`); selecting a message forks the
session from that prefix, and `/fork <index>` forks explicitly.

In raw mode, while an LLM request is running, the status line shows a spinner
and `Working` (like pi) with current-iteration `RXtok:`/`TXtok:` human
token counters (`K`/`M`) and `TX:`/`RX:` human-readable byte counters
(`B`/`K`/`M`, 1024-based, two decimal places, no space after `:` or before
the suffix; reset for every request/iteration); while tokens stream, the
current output rate is shown after `Working` as `<rate>tok/s` (one decimal,
for example `12.3tok/s`) from a sliding window `tps-window-seconds` (1..60,
default 5; `we config set tps-window-seconds 5`, `/config tps-window 5`),
in both full and compact footers; cumulative session totals
stay in the footer using the same labels and human format; typing continues (Enter queues a message)
and Esc aborts. In the full footer (80x24+) the first line shows
`dir:`/`git:`/`model:`; while the model works, `cost:` is shown after
`model:` only when a tariff is configured and the whole line with the field
fits the terminal width (otherwise the field is omitted and not wrapped).
The second line while working is the spinner + `Working`/`Retrying`, optional
`tok/s`, then `RXtok:`/`TXtok:`/`TX:`/`RX:` and `[Esc abort]`; in input mode
it is `sess:`/`ctx:`/`RXtok:`/`TXtok:`, optional `TX:`/`RX:` for traffic,
`cost:` with a tariff, then `mode:`/`think:`/`rules:`. The compact footer is
one line: while working `Working`/`Retrying` + `tok/s` + `RXtok:`/`TXtok:`
(no `model:`/`cost:`), in input mode shortened `dir:`/`model:` plus extra
fields as width allows. For an explicitly configured model with `thinking: false` in
`models.yaml`, the requested level is clamped to `off` and no thinking payload
is sent (`thinking: true` enables it). `/model` opens an
interactive model picker (arrows or j/k, Enter, Esc).

The layout matches pi: transcript with padding and word wrap, editor framed by
two `─` rules without a `> ` prefix, long editor lines soft-wrap with the
cursor at the visual cell, and live `/` (commands) and `@` (files/dirs)
autocomplete below the editor: `Tab` accepts, Up/Down and PageUp/PageDown
select, Esc closes the menu, Enter accepts and submits. Paste is normalized
(CRLF/tab/control characters); large pastes (>10 lines or >1000 runes) are
inserted as an atomic `[paste #N <N> lines]` marker and expanded on submit;
`Ctrl+Y`/`Alt+Y` cycle the kill-ring, and `Ctrl+G` opens the buffer in the
external editor (`$VISUAL`/`$EDITOR`, falling back to `vi`).

Hotkeys follow pi defaults: `Ctrl+L` opens the model selector (`/model`),
`Ctrl+P` cycles scoped models forward and `Ctrl+Shift+P`/`Alt+P` backward,
`Ctrl+S` saves the current model/thinking as default, `Ctrl+O` expands tool
output, `Ctrl+T` toggles thinking, `Ctrl+X` copies the last assistant
message, `Ctrl+G` opens the external editor, `Shift+Tab` cycles thinking,
`Alt+Enter` queues a follow-up and `Alt+Up` returns the queue to the editor.
Session actions `app.session.new`/`tree`/`fork`/`resume` are available for
assignment (unbound by default). Run `/hotkeys` to see the active bindings;
change them interactively in `/config keys` or in
`~/.we/keybindings.yaml` (`keybindings.json`), using keys such as `ctrl+l`,
`ctrl+shift+p` or `alt+x`; modifier order is normalized and `/reload`
applies changes. The first `/config keys` creates `~/.we/keybindings.yaml`
(built-in defaults); `/config keys --defaults` creates or resets the file to
defaults without starting the wizard. The wizard walks every action:
`Enter` keeps the binding, symbolic comma-separated names (for example
`Ctrl+L, Alt+X`) or pressing a key combination with an empty input replace
it, `default` resets, `disable`/`-` disables; `Esc` cancels.

`@` triggers on a
token boundary (start/space/`([{<``), supports fuzzy matching, `~/`,
quoted `@"path with spaces"` and multiple mentions; on submit an existing
text file's content or an image (image content block, up to 5 MiB, when
the model supports `image` in `input`) is attached to the message/context
(missing path is an error). When the transcript overflows, a scrollbar
(`│`/`┃`) appears on the right; the thumb follows PageUp/PageDown/wheel, while
Ctrl+Up/Down scroll smoothly by the `scroll-lines` step (1..8, default 2;
`we config set scroll-lines 2`), and is hidden when content fits. When scrolled away from the tail, the `↓ Jump to latest message · Ctrl+End` indicator is shown; click it or press `Ctrl+End` to return to the latest message. Set `fullscreen-scrollbar: auto|always|hidden` (default `always`; `auto` shows it briefly on scroll) in the configuration file, via `we config set fullscreen-scrollbar <mode>` or via `/config scrollbar <mode>`. `double-escape-action: tree|fork|none` (default `tree`) controls double Escape on an empty editor; Ctrl+C exits only on two presses within 500ms. `/config` configures settings by area: bare `/config` prompts for an area (`TAB` completion and variant hints), `/config <area>` runs a `/wizard`-style step-by-step master (`Enter` keeps the current/default value, typed input replaces it, `TAB` completes, `Esc`/`cancel` cancels without writing), `/config <area> <value>` (for example `/config lang ru`, `/config theme pi`, `/config scrollbar hidden`) and `/config <area> <param> <value>` (for example `/config limits bash-timeout-ms 60000`) apply immediately. Areas: `lang`, `mode`, `model` (`provider/model[:thinking]|last|default|auto`), `theme`, `redaction` (`disable`, `entities`, `allowlist`, `tags`), `keys`, `mouse`, `provider` (provider wizard), `scrollbar`, `double-escape`, `skills` (`enable-skill-commands`), `scroll-lines`, `tps-window` (`tps-window-seconds`, 1..60, default 5), `quiet-startup`, `tui-mode`, `log-level`, `max-tokens`, `max-steps`, `auto-continue` (`auto-continue-at-usage-limit`), `session-dir`, `compaction` (`enabled`, `reserve-tokens`, `keep-recent-tokens`, `branch-summary`), `subagent-max-depth`, `limits` (`limits.*`), `strict-config`, `project-trust` (`default-project-trust`), `hide-thinking` (`hide-thinking-block`); `/config keys` is the all-hotkeys master. Tool calls/results are shown as collapsible components (`Ctrl+O` expands tool output), thinking blocks collapse/expand with `Ctrl+T` (or `hide-thinking-block: true` hides them), `Ctrl+S` saves the current model/thinking as `default-model`, and `!command`/`!!command` run a bounded user shell component (`!!` also sends output to the model). `we config get/set/unset` supports the same keys and applies redaction changes live; when `max-steps` is reached, `we` makes one final text-only model call with tools disabled and shows its summary (or a normal "continue" status) instead of an error; a `max-tokens` truncated response is recoverable: truncated visible text continues in the same run without tools (up to 8 continuations), a truncated `tool_use` is not executed — the model gets an error `tool_result` and re-issues the call in smaller parts, thinking-only truncation remains an explicit error (default `max-tokens: 32768`); automatic compaction triggers before a request when the estimated context exceeds `context-window − reserve-tokens`, and `/compact` uses an LLM summary when the model is reachable (with archive and rollback on error). Setting `auto-continue-at-usage-limit: true` (default `false`, `we config set auto-continue-at-usage-limit true`, `/config auto-continue true`) makes `we` wait for a provider usage/rate-limit reset (parsed from `Retry-After`, rate-limit reset headers or the error text; bounded and cancellable with `Esc`) and retry the same request automatically instead of failing the run; the status line shows `Retrying (i/n) in Ns...`. Prices can be set in `models.yaml` (`input-cost`, `output-cost`,
`cache-read-cost`, `cache-write-cost`, `currency`, per 1M tokens); for
local models — `power-watts`, `energy-price-kwh` and
`energy-j-per-token` (`we models energy`, `we models calibrate`, TUI
`/energy`; J/token takes precedence over power × duration). The footer
`cost:` field is shown **only when a tariff is configured in model
settings** (`cost:$...`); without a tariff it is omitted. JSON/RPC `usage` includes `cost`, `cost_known`, `currency`,
`energy_kwh`, `duration_ms`. Context is shown as
`ctx:<used>%/<total>` with `K`/`M` multipliers (for example `12.5%/128K`);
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
footer lines show directory/git/model and
session/context/`RXtok:`/`TXtok:`/`TX:`/`RX:`/cost/mode/thinking/rules (mouse/theme live in
`/config mouse`/`/config theme` and `/hotkeys`); footer values are colored with the active
theme's semantic colors, and the editor rules use the contrast `rule`
color.

Inside `$HOME` the footer directory is shown as `~`/`~/...`; outside home
the full path is shown. The built-in `pi` theme is a pi-inspired palette
with color and background accents (all colors come from the theme; themes
`dark`…`pi` are available).

History is a structured human↔LLM dialogue (`REQ-TUI-023`, `D-66`):
three groups separated by blank lines — your question (`You:` + `> `),
intermediate output between question and answer (thinking, tools, approval,
statuses, errors, queues) and the final assistant answer (`Assistant:` +
markdown). The theme sets tone and background for question and answer
(`userMessageText`/`userMessageBg`, `assistantMessageText`/`assistantMessageBg`).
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
(`intermediateText`/`intermediateBg`, fallback `muted`). Markers stay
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
manifest (symlinks/name mismatch refused).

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
`--header`). Project `.we/mcp.yaml` is loaded only after `we trust allow`.
`we mcp probe <name>` runs initialize/tools/list and `we mcp call <name> <tool> [json]` invokes one tool; `we run` and TUI register
direct `mcp__<server>__<tool>` tools; `exposure: deferred`/`codemode` servers are searchable through the `tool_search` meta-tool, which enables matching tools for the next model step. OAuth login/logout (D-35): `we mcp login <server>` runs an authorization-code + PKCE browser flow with a local callback, auto-registers the OAuth client when no client-id is configured, and stores the access token in `auth.yaml` (0600, never printed); `we mcp logout <server>` removes it. For servers with explicit headers use `--header` instead.

## Help and man pages

```bash
we -h            # short option list (flag style)
we --help        # full English help (description/env/flags/examples)
we help run
we help config provider
man we           # doc/man/we.1 (EN), doc/man/we.ru.1 (RU)
```

## Files

The default agent directory is `~/.we/` (overridden by `WE_AGENT_DIR` or
the global `--agent-dir`). All configuration files are YAML by default;
JSON is the second format (`*.json` file). Exact key lists: `we --genconf`
/ `SPEC-B` §2.

- `~/.we/config.yaml` (`config.json`) — settings: theme, permissions,
  redaction, limits, TUI/mouse, `session-dir`;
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
  on the first `/config keys` or `/config keys --defaults`; built-in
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
| `we models [--json]` | list/search configured models; `energy <ref>` and `calibrate <ref>` manage energy and calibration |
| `we config ...` | `init/show/validate/migrate/path/reset/edit/get/set/unset/theme/provider/model/wizard/setup` |
| `we auth ...` | `status/set/login/logout/check/print-api-key/print-bearer-token` |
| `we perm ...` | `list/allow/deny/revoke/reset/mode/read-all/all` |
| `we audit ...` | `list/export/path` (local audit journal) |
| `we diag` | `--output FILE` (secret-free diagnostic bundle) |
| `we snapshot ...` | `list/restore <id>` (pre-change file snapshots) |
| `we redaction ...` | `status/preview TEXT/on/off/markers/style` |
| `we trust ...` | `status/allow/deny/reset/list` |
| `we session ...` | `list/show/export/import/delete/fork/rename` |
| `we mcp ...` | `list/add/remove/enable/disable/expose/probe/login/logout` |
| `we ext ...` | `new/lint/test/pack/install/export/import/list/enable/disable/uninstall/keygen` |
| `we doctor` | diagnose configuration, providers, permissions and paths |
| `we help [command]` | full help |

### Main options

| Option | Purpose |
|---|---|
| `-h`, `--h` | short option list (flag style) |
| `-help`, `--help`, `help` | full English help: description, env, flags, examples |
| `-v`, `--version`, `-version`, `version` | version, git hash and build time |
| `-p`, `--print` | print mode for one prompt |
| `--mode text|json|rpc` | `we run` output mode (JSONL for `json`/`rpc`) |
| `--provider`, `--model` | provider and model (`provider/model[:thinking]`) |
| `-c`, `--continue`, `--session`, `--no-session` | sessions (continue/select/do not save) |
| `--approve`, `--no-approve` | one-run project trust/deny |
| `--auto`, `--full-access`, `--yolo` | full tool access (with warning) |
| `--tools`, `--exclude-tools`/`-xt`, `--no-tools`/`-nt` | tool allowlist/exclusions/disable |
| `--no-context-files` | do not read `AGENTS.md`/`CLAUDE.md` |
| `--system-prompt`, `--append-system-prompt` | system prompt (text/file) |
| `--list-models [text]` | list models matching text and exit |
| `--agent-dir DIR` | state/configuration directory before a command |
| `-genconf`, `-genconf-yaml`, `-genconf-json`, `-mkconf`, `-updateconf`, `-backup`, `-no-comments`, `-showconf`, `-reset` | generate/update/show/reset configuration |
| `WE_AGENT_DIR` | agent directory (default `~/.we`) |
| `WE_PROVIDER`, `WE_MODEL`, `WE_BASE_URL` | provider/model/base URL overrides |
| `WE_PERMISSION_MODE`, `WE_MAX_TOKENS`, `WE_MAX_STEPS` | permission mode and run limits |
| `WE_SESSION_DIR`, `WE_LOG_LEVEL` | session directory and logger level |
| `OPENAI_API_KEY`, `ANTHROPIC_API_KEY`, `GOOGLE_API_KEY`, `GEMINI_API_KEY` | provider keys (or `~/.we/auth.yaml`, 0600, or custom `api-key-env`) |
