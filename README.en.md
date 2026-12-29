# We Extend (`we`)

```
   ██╗    ██╗ ███████╗
   ██║    ██║ ██╔════╝
   ██║ █╗ ██║ █████╗
   ██║███╗██║ ██╔══╝
   ╚███╔███╔╝ ███████╗
    ╚══╝╚══╝  ╚══════╝

 We Extend the commons
```

`we` is a lightweight local AI coding agent for the terminal written in Go: a
single static executable, cloud and local LLMs (Anthropic, OpenAI-compatible,
Google, Ollama), permissioned tools, data masking, MCP/Lua/Python extensions,
CLI and TUI.

> **PROJECT IS UNDER DEVELOPMENT (WIP).** APIs, configuration, CLI/TUI and
> behavior may change without backward compatibility; this is not a stable
> production-ready product — use with caution.

Inspired by pi, `we` uses straightforward file-based configuration. Manage
settings through the CLI or TUI, or edit the commented YAML files directly.
YAML is the primary format; JSON is the fallback.

- Features: [`FEATURES.md`](FEATURES.md) ([PDF](FEATURES.pdf))
- Concept: [`IDEA.md`](IDEA.md) ([PDF](IDEA.pdf))
- Specification: [`doc/SPEC/README.md`](doc/SPEC/README.md)
- Glossary: [`doc/GLOSSARY.md`](doc/GLOSSARY.md)
- FAQ: [`FAQ.md`](FAQ.md)
- Roadmap and history: [`ROADMAP.md`](ROADMAP.md)
- Operating manual: [`doc/manual/manual.en.md`](doc/manual/manual.en.md)
- Man pages: [`doc/man/we.1`](doc/man/we.1), [`doc/man/we.ru.1`](doc/man/we.ru.1)
- State: [`doc/ai/STATE.md`](doc/ai/STATE.md)
- Agent rules: [`AGENTS.md`](AGENTS.md)
- Coding standard: [`doc/CODING-STANDARD.md`](doc/CODING-STANDARD.md)
- Русский: [`README.md`](README.md)
- License: [`LICENSE`](LICENSE) (MIT)

`we` is a public pilot of the `ai-rnd` framework (`D-06`): the secondary
mission is to feed generalized lessons and improvements back into
`ai-rnd` as separate changes/reports.

## Features (0.0.2, current state)

- Providers: Anthropic Messages (including OpenCode Go), OpenAI-compatible
  (cloud/local), Google Generative AI, Ollama; arbitrary providers/models in
  configuration (`providers`/`default-model`, `provider/model[:thinking]`).
- Security: default `chat` mode (nothing runs without explicit approval),
  once/session/project/deny approvals, unified `we permissions`,
  workspace/secret/protected-path confinement, su/sudo/destructive/network
  command guards, sanitized environment, one-step full access
  `--full-access`/`--yolo`, no telemetry.
- Sensitive-data masking (enabled by default): secrets, tokens, passwords,
  email, URLs, full names, SNILS, INN, usernames, absolute paths and custom
  tags — reversible at the LLM boundary; `redaction.*` leaves in the
  `we config`/`/config` command.
- Configuration: YAML by default (`~/.we/config.yaml`, `auth.yaml`,
  `permissions.yaml`), JSON as the second format; eight per-file commands
  `we config|models|keys|mcp|permissions|trust|auth|redaction` (tree of the
  file on a TTY; `<command> <path>` reads, `<command> <path> <value>` writes,
  `<command> unset <path>` resets; `show|validate|reload` on `config`),
  `--genconf*`/`--mkconf`/`--updateconf`/`--showconf`/`--reset`.
- CLI/TUI: `we run`/`-p`, `we config|models|keys|mcp|permissions|trust|auth|redaction`,
  `we tui`; the TUI exposes the same `/...` commands and active session
  model selection `/model`; help `-h`/`--h` and `-help`/`--help`/`help`;
  RU/EN man pages.
- Code navigation: `we idx` finds declarations in ten programming languages
  and sections in project documentation. Add support for other languages
  with Lua analyzers without rebuilding `we`.
- Sessions: JSONL (`--session`, `-c/--continue`, `--no-session`).
- Handbook: embedded bilingual `we handbook` (offline, zero-config): topics,
  CLI/TUI/configuration/API reference, terms glossary and full RU/EN manuals;
  `we handbook`, `/handbook` (pager) and the `handbook` tool on model request.

## Build and test requirements

- **Go 1.27.5+** — build and tests (`CGO_ENABLED=0`, static executable);
- **make** — `make build/check/test/docs` targets;
- **git** — version/hash, hooks, checks;
- **bash** — check/hook scripts;
- **python3** — auxiliary checks and document generation;
- optional: `pandoc`/`libreoffice`/`weasyprint` — release PDF/ODT;
  `bwrap` (bubblewrap) — Linux shell-command OS sandbox;
  `tmux` — automated TUI checks/pi parity (`make tui-tmux-check`, SKIP without tmux);
  `wine` — Windows build smoke tests only via explicit target `make wine-smoke` (not run by default);
  `golangci-lint`, `gosec`, `govulncheck` — linter and security checks
  (run by `make check` when installed; required in CI).
- Experimental Wine TUI: after `make build-windows`, run
  `python3 scripts/we-wine.py --offline tui` in a Linux terminal. The wrapper
  forwards keys and window size without Wine console translation. It needs
  the standard Wine Z: drive. Use a Windows path in `WE_AGENT_DIR` for a
  separate profile. Test with `make wine-tui-check` (tmux).
- Windows: cross-build (`make build-windows`), smoke `make wine-smoke` when
  wine is installed; macOS is planned only, not a target.

## Install and quick start

To install, copy the static `bin/we` executable into a directory on `PATH`.
Before running the agent for the first time, configure a provider and model,
for example with `we models add`:

```bash
make build
cp bin/we ~/.local/bin/we
we --help
we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1
we run "explain the project structure"
we tui
```

Optional system-wide installation (root only): `sudo make install` (default
prefix `/usr/local`, overridden by `PREFIX=`/`DESTDIR=`) installs `we` into
`bin`, the external MCP servers into `share/we/mcp` (a bare command name is
looked up in `PATH`, then `~/.we/mcp` and `share/we/mcp`), extensions and
SKILLs into `share/we/{extensions,skills}`, man pages into `share/man/man1`,
documentation into `share/doc/we`; removal is `sudo make uninstall`.

Provider keys live in `~/.we/auth.yaml` (0600) or environment variables;
they are never written to the configuration file.

## Development

```bash
make brief       # state summary
make check       # L0/L1 checks (scripts/scaffold/man/go/idea-check)
make build       # bin/we (CGO_ENABLED=0)
make test        # go test ./...
make docs        # release TXT/ODT/PDF + RU/EN man pages
make idea-pdf    # IDEA.md -> IDEA.pdf
```

### CI (GitHub Actions)

`.github/workflows/ci.yml` runs on `ubuntu-24.04` for `develop`, `main` and pull requests:

- `make check` — L0/L1 gates (pinned `golangci-lint` v2.14.0, `gosec` v2.29.0, `govulncheck` v1.9.0);
- `make test-race`, `make e2e-matrix-check`, `make redact-corpus-check`, tests with `-tags we_firefox_mcp`, extra fuzz targets;
- `make ext-pilot-check` (bubblewrap) and `make check-external`;
- `make windows-check` (Windows cross-build + Wine smoke) and `make build-linux-arm64`;
- `make docs` (TXT/ODT/PDF via `pandoc` and `weasyprint`).

The private `../ai-rnd` kit is not available in CI, so `ai-docs-check`, `idea-check`, `debt-check`, `readme-check` and external Markdown link checks print an explicit `SKIP` (locally with `../ai-rnd` they run). `make tui-width-check` in CI without emulators is `SKIP`.
