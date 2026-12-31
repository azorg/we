---
id: reference-cli
title: CLI reference
summary: All we commands, subcommands, options and environment variables
tags: [cli, команды, флаги, env, reference]
---

# CLI reference

## `we audit`

- usage: `we audit <list|export|path> [options]`
- View or export the local audit journal
- Reads the append-only audit journal (~/.we/audit/audit.jsonl, 0600; WE_AUDIT_DIR overrides). Entries record normalized tool calls (resource and argument digests, mode, rule, approver, decision), subagent runs, and security-sensitive configuration changes; raw arguments and secrets are never stored.
- subcommands:
  - `list` — list recent journal entries (--json, --limit, --kind, --tool, --decision)
  - `ls` — alias for list
  - `export [file]` — export the journal as JSONL or JSON (--format json, --output)
  - `path` — print the journal file path
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--json <bool>` — print JSON
  - `--limit <int>` — show only the most recent N entries
  - `--kind <string>` — filter by entry kind
  - `--tool <string>` — filter by tool name
  - `--decision <string>` — filter by decision
  - `--format <string>` — export format: jsonl|json
  - `--output <string>` — export output file
- examples:
  - `we audit list`
  - `we audit list --limit 20 --decision deny`
  - `we audit list --json`
  - `we audit export audit.jsonl`
  - `we audit export --format json`

## `we auth`

- usage: `we auth <status|set|login|logout|check|print-api-key|print-bearer-token> [options]`
- Manage provider credentials in auth.yaml
- Stores and checks provider API keys in ~/.we/auth.yaml (JSON auth.json is the second format), mode 0600. Environment variables are preferred for automation; stdin avoids exposing secrets in argv. Secret values are never shown by status/check/list; explicit print-api-key/print-bearer-token are the only commands that print credentials.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--provider <string>` — provider name (required for single-provider subcommands)
  - `--api-key <string>` — API key (prefer --api-key-stdin or env; visible in process args)
  - `--api-key-stdin <bool>` — read API key from stdin
  - `--json <bool>` — print JSON (status/check)
- examples:
  - `echo "$ANTHROPIC_API_KEY" | we auth set --provider anthropic --api-key-stdin`
  - `echo "$OPENAI_API_KEY" | we auth login --provider openai --api-key-stdin`
  - `we auth check --json`
  - `we auth status --provider local`
  - `we auth logout --provider anthropic`

## `we config`

- usage: `we config [--path FILE] [<path> [<value>] | unset <path> | show|validate|reload ...] [options]`
- Edit config.yaml (per-file configuration commands)
- Every state file has its own top-level command: config (config.yaml), models (models.yaml), keys (keybindings.yaml), mcp (mcp.yaml), permissions (permissions.yaml), trust (trust.yaml), auth (auth.yaml) and redaction (redaction.yaml workspace policies and policy operations); the same commands exist in the TUI with a leading slash. A leaf path is given inside its own command without a prefix (for example theme, ui.lang, permission-mode, http-proxy, default-model). Grammar: <command> <path> prints a value, <command> <path> <value> sets it, <command> unset <path> resets it; TAB completes paths and cycles allowed values. Without arguments on a TTY the interactive tree of the command file opens (TAB/Shift+Tab cycle, Enter opens/applies, Esc backs up/cancels, typing filters); without a TTY it prints usage. Project state files are addressed with the shared options --path FILE (config, models, mcp: the given file is read and written, including the tree root) and --scope project [--project <ws>] (mcp: the project .we/mcp.yaml; the default workspace is the current directory); the project .we/permissions.yaml is read-only (W-REQ-14). Removed forms (we config <branch>, <branch>:<path>, the get/set verbs) return a canonical hint without executing.
- subcommands:
  - `<path>` — print one effective value (for example theme or ui.lang)
  - `<path> <value>` — set one value (values with spaces need quotes; an empty string is a value)
  - `unset <path>` — reset one optional value to its default
  - `show [target]` — print effective configuration, a file or a path value
  - `validate [target]` — validate configuration files, a file or a path
  - `reload` — reload and validate configuration from disk
  - `init` — create a configuration file with defaults (CLI-only file op)
  - `path` — print the configuration file path (CLI-only file op)
  - `migrate` — add new keys while preserving values/comments (CLI-only file op)
  - `edit` — open the configuration file in $VISUAL/$EDITOR and validate it
  - `reset` — remove configuration files from the agent directory
  - `models ...` — separate command for models.yaml (list/add/edit/remove/provider/model/energy/calibrate)
  - `keys ...` — separate command for keybindings.yaml (list/reset/--defaults/<action>)
  - `mcp ...` — separate command for mcp.yaml (list/add/remove/enable/disable/expose/probe/call/login/logout)
  - `permissions ...` — separate command for permissions.yaml (list/allow/deny/revoke/reset/read-all/all/mode)
  - `trust ...` — separate command for trust.yaml (status/allow/deny/reset/list)
  - `auth ...` — separate command for auth.yaml (status/set/login/logout/check/print-*)
  - `redaction ...` — separate command for redaction.yaml (projects.<workspace>.policy, status/policy/reset/preview/templates)
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--path <string>` — configuration file path
  - `--no-comments <bool>` — do not add generated YAML comments
- examples:
  - `we config`
  - `we config theme`
  - `we config theme gost`
  - `we config ui.lang ru`
  - `we config permission-mode ask`
  - `we config unset theme`
  - `we models default-model local/llama3.1`
  - `we keys app.model.select "ctrl+l, alt+x"`
  - `we config show`
  - `we config show --format json`
  - `we config show theme`
  - `we config validate`
  - `we config reload`
  - `we config --path .we/config.yaml theme gost`
  - `we models`
  - `we models list --json`
  - `we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1`
  - `we keys --defaults`
  - `we mcp list`
  - `we permissions list`
  - `we trust status`
  - `we auth status --provider anthropic`
  - `we redaction status --json`
  - `we redaction preview "alice@example.com"`

## `we config show`

- usage: `we config show [branch | branch:path | file] [--path FILE] [--format yaml|json]`
- Show effective configuration, a branch summary or one canonical value
- With no target prints the effective configuration (yaml or json). A branch name prints that branch summary without secrets; branch:path prints one value (secrets masked); a file path is treated as the configuration file.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--path <string>` — configuration file path
  - `--format <string>` — output format: yaml|json
  - `--no-comments <bool>` — do not add generated YAML comments
- examples:
  - `we config show`
  - `we config show --format json`
  - `we config show models`
  - `we config show theme`
  - `we config show /path/to/config.yaml`

## `we config unset`

- usage: `we config unset [--path FILE] [--no-comments] <path>`
- Reset one optional configuration/state value to its default
- Resets a leaf path of config.yaml through config.Service/menu.Source; unknown paths and removed forms are rejected with a canonical suggestion.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--path <string>` — configuration file path
  - `--no-comments <bool>` — do not add generated YAML comments
- examples:
  - `we config unset theme`
  - `we config unset ui.lang`
  - `we config unset redaction.markers.prefix`

## `we config validate`

- usage: `we config validate [branch | branch:path | file] [--path FILE]`
- Validate configuration files, a branch or one canonical path
- Validates the effective configuration and reports warnings; an optional branch, branch:path or file limits validation to that target.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--path <string>` — configuration file path
- examples:
  - `we config validate`
  - `we config validate config`
  - `we config validate models`
  - `we config validate theme`

## `we diag`

- usage: `we diag [--output FILE]`
- Create a secret-free diagnostic bundle for bug reports
- Explicitly creates a .tar.gz bundle with version/platform, a sanitized report (config summary, provider/MCP names, credential presence booleans, permission rule count, sandbox kind, redaction flags), and recent normalized audit entries. Prints a warning and never includes API keys, prompts, raw tool arguments, session contents or log files.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--output <string>` — output .tar.gz path (default we-diag-<timestamp>.tar.gz)
- examples:
  - `we diag`
  - `we diag --output /tmp/we-diag.tar.gz`

## `we doctor`

- usage: `we doctor [flags]`
- Diagnose configuration, providers, credentials, permissions and paths
- Prints a safe diagnostic report (never prints secret values). Checks configuration validity, provider/model resolution, credential presence, permissions store/rules, redaction state, session directory and sandbox availability. Optional probes (--probe-local/--probe-api) perform a short unauthenticated HTTP request to configured base URLs.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--config <string>` — configuration file path
  - `--session-dir <string>` — session storage directory override
  - `--json <bool>` — print JSON
  - `--probe-local <bool>` — probe local provider endpoints
  - `--probe-api <bool>` — probe configured API endpoints (no credentials)
  - `--strict <bool>` — exit 1 when warnings are present
- examples:
  - `we doctor`
  - `we doctor --json`
  - `we doctor --probe-local`
  - `we doctor --strict`

## `we ext`

- usage: `we ext <new|lint|test|invoke|config|list|pack|install|export|import|enable|disable|uninstall|keygen> [options]`
- Scaffold, lint and list extensions
- Creates, validates, verifies and installs extension directories (manifest.yaml/json, runtime prompt|skill|lua|go|python|mcp, deny-by-default permissions). .we-pack carries MANIFEST.sha256/review-hash, optional detached Ed25519 MANIFEST.sig and is installed without executing its code; trusted keys live in ~/.we/trusted-keys (--trusted-keys). Enabled Lua extensions run in-process; Go/Python extensions run as JSON-RPC stdio processes inside Linux bubblewrap (D-36).
- subcommands:
  - `config NAME [KEY [VALUE] | --unset KEY]` — manage installed Lua settings without running code
  - `new <name>` — create extension scaffold (--runtime, --dir)
  - `lint <path>` — validate manifest/entry/permissions (--json)
  - `list` — list discovered extensions (--dir, --json)
  - `test <path>` — lint plus runtime smoke (Lua init/register, Go/Python sandboxed initialize/register)
  - `invoke <path> <tool> [json]` — invoke a tool from a Lua/Go/Python extension (--timeout)
  - `pack <path> [out]` — create .we-pack (tar.gz + MANIFEST.sha256; optional --sign-key)
  - `install <pack> --yes` — inspect review-hash/signature/permissions, then verify/extract (no execution; --overwrite, --trusted-keys, --review-token)
  - `keygen [--out PREFIX]` — generate Ed25519 signing key pair for .we-pack (PREFIX.key 0600, PREFIX.pub 0644)
  - `export/import` — aliases for pack/install
  - `enable/disable <name>` — persist enabled flag in ~/.we/extensions.yaml
  - `uninstall <name> --yes` — remove installed extension directory (~/.we/ext, --dir override)
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--runtime <string> = prompt` — runtime: prompt|skill|lua|go|python|mcp
  - `--dir <string>` — extensions root directory (default ~/.we/ext)
  - `--json <bool>` — print JSON
  - `--out <string>` — output .we-pack path (pack)
  - `--yes <bool>` — confirm install after reviewing package/permissions
  - `--overwrite <bool>` — overwrite existing extension on install
  - `--sign <bool>` — sign with default key (auto-generates Ed25519 key pair when missing)
  - `--sign-key <string>` — Ed25519 private key PEM for detached MANIFEST.sig (auto-generated when missing)
  - `--trusted-keys <string>` — directory with trusted .pub keys (install; default ~/.we/trusted-keys)
  - `--review-token <string>` — expected package review hash sha256:<hex> or <hex> (install)
  - `--timeout <duration>` — invoke timeout (default 5s)
- examples:
  - `we ext new hello --runtime prompt`
  - `we ext pack ~/.we/ext/hello`
  - `we ext keygen --out ./signer`
  - `we ext pack ~/.we/ext/hello --sign-key ./signer.key`
  - `we ext install hello-0.1.0.we-pack --yes --trusted-keys ~/.we/trusted-keys`
  - `we ext new calc --runtime lua --dir ~/.we/ext`
  - `we ext lint ~/.we/ext/hello`
  - `we ext test ~/.we/ext/hello --json`
  - `we ext invoke ~/.we/ext/calc calc_echo '{"text":"hi"}'`
  - `we ext list`

## `we handbook`

- usage: `we handbook [<topic> | search <query> | manual|extensions|faq|features|readme|roadmap|man [section] | full|all | export [dir|file]] [--lang ru|en] [--format md|txt] [--json]`
- Read the embedded bilingual we handbook
- Reads the handbook embedded in the executable file: compact layer-1 topics (features, concepts, how-to, reference, extension API), the generated terms glossary with understood colloquial forms, and full layer-2 user manuals (manual, extensions, extension-user-guide, FAQ, FEATURES, README, ROADMAP, man pages) in Russian and English. Works offline without configuration files or network. Export produces a deterministic markdown or plain-text document with the build version and table of contents.
- subcommands:
  - `<topic>` — show a layer-1 topic (overview, cli, tui, config, models, permissions, redaction, sessions, subagents, tools, mcp, extensions, api, index, troubleshooting, terms, reference-*)
  - `search <query>` — search topics and documents, expanding glossary colloquial forms
  - `manual [section]` — show the full user manual or a matching section
  - `extensions [section]` — show the full extension author guide
  - `extension-user-guide [section]` — show the bundled extensions user guide
  - `faq | features | readme | roadmap` — show the corresponding full document
  - `man [page]` — list man pages or show a man page
  - `full | all` — print the complete handbook with a table of contents
  - `export [dir|file]` — write the complete handbook to markdown or plain text
- options:
  - `--lang <ru|en>` — language (default from ui.lang and locale, fallback en)
  - `--format <md|txt> = md` — export format
  - `--json <bool>` — print JSON metadata/content
  - `--limit <int> = 10` — maximum search results
- examples:
  - `we handbook`
  - `we handbook redaction`
  - `we handbook search "proxy"`
  - `we handbook manual "Providers"`
  - `we handbook full > we-handbook.md`
  - `we handbook export ./docs --format md --lang ru`
  - `we handbook man we`

## `we help`

- usage: `we help [command [subcommand...]]`
- Show full help for we or a command
- Prints full English help. Use -h/--h on a command for the short flag list.
- examples:
  - `we help`
  - `we help run`
  - `we help models`
  - `we help keys`

## `we idx`

- usage: `we idx <build|check|stats|search|sym|refs|file|map|docs|export|mcp> [options]`
- Build and query the workspace index (code and documents)
- Builds and queries the workspace index through external index provider extensions (for example index-go, index-c-family, index-rust, index-docs). Each provider owns its language analyzers and private SQLite store outside git; the host selects providers by action and filters, validates untrusted provider replies, merges and deduplicates records and redacts secret-like values. Results use compact path:start-end ranges (refs use path:line); symlinks, binary and secret files are not indexed. Subcommands: build (refresh the provider index; --maps regenerates static package/document maps), check (exit 1 when the index is missing or stale), stats, search <text>, sym <name>, refs <name>, file <path>, map [filter], docs [filter], export (print a JSON snapshot), mcp (stdio JSON-RPC 2.0 MCP server for other agents with tools search, symbol, refs, file, map, docs, stats). Without an enabled index provider the command prints an explicit diagnostic and exits 1.
- subcommands:
  - `build` — refresh the provider index (--maps writes static index maps)
  - `check` — exit 1 when the index is missing or stale
  - `stats` — show per-provider state, contract version and counters
  - `search <text>` — search declarations and documents
  - `sym <name>` — declarations of a symbol (func/type/const/var)
  - `refs <name>` — all mentions in indexed sources and documents
  - `file <path>` — declarations, sections and document entry of a file
  - `map [filter]` — package map (files, tests, lines)
  - `docs [filter]` — document index (path, lines, title)
  - `export` — print a JSON snapshot of the index
  - `mcp` — run the stdio JSON-RPC 2.0 index MCP server
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--root <string>` — workspace root directory (default: nearest go.mod/.git or cwd)
  - `--json <bool>` — print JSON
  - `--limit <int> = 200` — maximum number of hits (max 500)
  - `--language <string>` — restrict to providers declaring this language
  - `--provider <string>` — restrict to one provider id
  - `--path <string>` — restrict to providers owning this path extension
  - `--maps <bool>` — with build: regenerate static index maps
- examples:
  - `we idx build`
  - `we idx check`
  - `we idx stats`
  - `we idx search workspace index`
  - `we idx sym ServeMCP`
  - `we idx refs ServeMCP`
  - `we idx file internal/idxsvc`
  - `we idx map internal/cmd`
  - `we idx docs SPEC`
  - `we idx export`
  - `we idx mcp`

## `we init`

- usage: `we init [dir] [--yes] [--claude]`
- Create project instructions (AGENTS.md)
- Creates AGENTS.md (and CLAUDE.md with --claude) from a starter template in the current or given directory. This is an explicit host action: agent file tools still refuse to write AGENTS.md/CLAUDE.md, and existing files are never overwritten (error and exit code 1). On a terminal the command asks for y/N confirmation; non-interactive use requires --yes.
- options:
  - `--yes <bool>` — confirm creating the files without an interactive prompt
  - `--claude <bool>` — also create CLAUDE.md
- examples:
  - `we init`
  - `we init --yes`
  - `we init ./project --yes --claude`

## `we install`

- usage: `we install <pack> --yes [--overwrite] [--trusted-keys DIR]`
- Install an extension package
- Reviews and installs a .we-pack archive without executing extension code; requires --yes after reviewing the review hash, permissions and signature. Alias for we ext install.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--dir <string>` — destination extensions root (default ~/.we/ext)
  - `--yes <bool>` — confirm install after review
  - `--overwrite <bool>` — overwrite existing extension
  - `--trusted-keys <string>` — directory with trusted .pub keys
  - `--review-token <string>` — expected review hash sha256:<hex>
- examples:
  - `we install hello-0.1.0.we-pack --yes`

## `we keys`

- usage: `we keys [<list|reset|--defaults> | <action> <keys|default|disable> | --interactive]`
- View or edit keybindings.yaml action bindings
- Lists or edits action bindings in keybindings.yaml using internal/config keybindings. Without arguments on a TTY it opens the interactive editor (Enter keeps current, default/disable or key combinations apply, cancel aborts). --defaults resets all actions to built-in defaults; <action> <keys|default|disable> applies one binding.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--json <bool>` — print JSON (list)
  - `--defaults <bool>` — write built-in keybinding defaults
  - `--interactive <bool>` — run the interactive editor (also for piped input)
- examples:
  - `we keys`
  - `we keys list --json`
  - `we keys reset`
  - `we keys --defaults`
  - `we keys app.model.select "Ctrl+L, Alt+X"`
  - `we keys app.model.select default`
  - `we keys app.model.select disable`

## `we list`

- usage: `we list [--dir DIR] [--json]`
- List installed extensions and sources
- Lists discovered extension directories (user, project and --dir) with name, version, runtime, state and path; alias for we ext list.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--dir <string>` — extensions root directory
  - `--json <bool>` — print JSON
- examples:
  - `we list`
  - `we list --json`

## `we ls`

- usage: `we ls [--json] [--session-dir DIR]`
- List saved sessions
- Lists saved JSONL sessions (shortcut for we session list) with ID, updated time, model, message count, working directory and optional name. The default session directory is ~/.we/sessions.
- subcommands:
  - `list` — list all saved sessions (alias: we session list)
- options:
  - `--json <bool>` — print JSON
  - `--session-dir <string>` — session storage directory
- examples:
  - `we ls`
  - `we ls --json`
  - `we say-read once --then say-test`
  - `we --resume <session-id>`

## `we mcp`

- usage: `we mcp [--scope project|global] [--project <ws>] [--path FILE] <list|add|edit|remove|enable|disable|expose|probe|call|login|logout> [options]`
- Manage MCP servers in mcp.yaml
- Manages external MCP servers in ~/.we/mcp.yaml (JSON mcp.json second/legacy) and project .we/mcp.yaml overlays (project entries override user entries). Supports stdio servers (command/args/env/cwd) and Streamable HTTP endpoints; runtime: mcp extensions can ship server configuration; secrets/header values are not printed by list. Addressing (W-REQ-15): --scope project [--project <ws>] makes the operations (including edit), the servers.<name>.* paths and the interactive tree read and write the project .we/mcp.yaml (default workspace: the current directory); --scope global is the default user file; --path FILE addresses an explicit file and wins over --scope.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--name <string>` — server name (also positional)
  - `--command <string>` — stdio executable
  - `--arg <string>` — stdio argument (repeatable)
  - `--env <string>` — env KEY=VALUE (repeatable)
  - `--url <string>` — HTTP/SSE endpoint
  - `--exposure <string> = direct` — tool exposure: direct|codemode|deferred
  - `--scope <string> = global` — scope: global|project (project: .we/mcp.yaml)
  - `--project <string>` — workspace path for project scope (default: current directory)
  - `--path <string>` — MCP configuration file path (wins over --scope)
  - `--json <bool>` — print JSON (list/probe/call)
- examples:
  - `we mcp list`
  - `we mcp add local --command /path/to/mcp-server --arg --stdio --env API_KEY=secret`
  - `we mcp add docs --url https://mcp.example/v1 --exposure deferred`
  - `we mcp --scope project --project /path/to/workspace add docs --url https://mcp.example/v1`
  - `we mcp --scope project servers.docs.exposure deferred`
  - `we mcp add firefox --command we-mcp-firefox --exposure direct`
  - `we mcp disable local`
  - `we mcp expose docs codemode`
  - `we mcp probe local --json`
  - `we mcp call local echo '{"text":"hi"}'`
  - `we mcp remove local`

## `we minillm`

- usage: `we minillm [status]`
- Show the runtime we/minillm pseudo-model status
- Flat form of /minillm status: probes the loopback we-minillm server and reports whether the runtime we/minillm pseudo-model is running, startable or unavailable. It never starts we-minillm and never writes models.yaml. Exit 0 when available (running or startable), 1 when unavailable, 2 on a usage error.
- options:
  - `--status <status>` — report we/minillm availability without starting it
- examples:
  - `we minillm`
  - `we minillm status`
  - `we run --minillm "explain go.mod"`
  - `we tui --minillm`

## `we models`

- usage: `we models [--path FILE] [--interactive] | we models <list|add|edit|remove|provider|model|energy|calibrate> ...`
- Manage providers, models, default-model and energy in models.yaml
- The single entry for model/provider management: interactive wizard on a TTY (or --interactive), list/search, add/edit with provider/model flags, remove, provider/model sub-operations, and energy show/set/clear/calibrate. Proxy URLs accept http://user:password@host:port (default port 3128) or socks5://user:password@host:port (default port 1080), anonymous proxies omit credentials; priority is model proxy > provider proxy > global http-proxy; empty inherits the next level and proxies are not needed by default. Credentials are stored only in auth.yaml (0600) via hidden input or --api-key-stdin and are never echoed or written to models.yaml; proxy passwords are never echoed.
- subcommands:
  - `list` — list or search models (--provider, --json)
  - `add` — add or update a provider/model (wizard flags, --api-key-stdin, --probe)
  - `edit` — edit an existing provider/model (wizard flags)
  - `remove` — remove a provider/model
  - `provider` — provider sub-operations: add, edit, remove, list
  - `model` — model sub-operations: add, edit, remove, list, default
  - `energy` — show, set or clear local energy fields for provider/model
  - `calibrate` — run needle benchmark and save energy-j-per-token
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--provider <string>` — provider name
  - `--api <string> = anthropic-messages` — API type for a new provider
  - `--base-url <string>` — provider API base URL
  - `--proxy <string>` — model HTTP/SOCKS5 proxy URL (empty clears; formats http://user:password@host:port or socks5://user:password@host:port; anonymous omits credentials; default ports 3128/1080)
  - `--provider-proxy <string>` — provider HTTP/SOCKS5 proxy URL (empty clears; formats http://user:password@host:port or socks5://user:password@host:port; anonymous omits credentials; default ports 3128/1080)
  - `--tls-insecure <bool>` — disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false)
  - `--provider-tls-insecure <bool>` — disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false)
  - `--model <string>` — model identifier
  - `--name <string>` — human-readable model name
  - `--context-window <int>` — context window size in tokens (K/M suffixes accepted)
  - `--max-tokens <int>` — maximum output tokens (K/M suffixes accepted)
  - `--thinking <bool>` — model supports thinking/reasoning
  - `--tools <bool>` — model supports tool calls
  - `--input-cost <float>` — API price per 1M uncached input tokens
  - `--output-cost <float>` — API price per 1M output tokens
  - `--currency <string>` — pricing currency code (default USD)
  - `--power-watts <float>` — local model power draw in watts
  - `--energy-price-kwh <float>` — electricity price per kWh for local models
  - `--energy-j-per-token <float>` — calibrated energy per token in joules
  - `--no-default <bool>` — do not change default-model
  - `--api-key-stdin <bool>` — read the API key from stdin (never echoed)
  - `--probe <bool>` — probe the provider base URL reachability after saving
  - `--interactive <bool>` — start the interactive model/provider wizard
  - `--json <bool>` — print JSON (list/energy)
  - `--path <string>` — configuration file path
  - `--no-comments <bool>` — do not add generated YAML comments
- examples:
  - `we models`
  - `we models list --json`
  - `we models add local llama3.1 --api ollama --base-url http://localhost:11434 --tools`
  - `echo "$OPENAI_API_KEY" | we models add --provider openai --api openai-completions --model gpt-4o-mini --api-key-stdin`
  - `we models provider add local --api ollama --base-url http://localhost:11434`
  - `we models provider edit local --proxy http://proxy.example:3128`
  - `we models model edit local llama3.1 --proxy socks5://user:password@127.0.0.1:1080`
  - `we models model list --provider local --json`
  - `we models model default local/llama3.1`
  - `we models remove local old-model`
  - `we models energy local/q --power-watts 220 --energy-price-kwh 0.15`
  - `we models calibrate local/q --power-watts 220 --runs 3 --json`
  - `we models --path .we/models.yaml list`

## `we pack`

- usage: `we pack <path> [out] | we pack export <path> [out] | we pack import <pack> --yes`
- Pack, export or import extension packages
- Top-level alias for extension packaging: packs an extension directory into a .we-pack archive (optional Ed25519 signature), or imports/installs a reviewed package. Installation never executes extension code and requires explicit --yes after reviewing the package hash/permissions.
- subcommands:
  - `pack <path> [out]` — create a .we-pack archive (alias: export)
  - `export <path> [out]` — create a .we-pack archive
  - `import <pack> --yes` — review and install a .we-pack archive
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--out <string>` — output .we-pack path
  - `--sign <bool>` — sign with the default Ed25519 key
  - `--sign-key <string>` — Ed25519 private key PEM for detached MANIFEST.sig
  - `--yes <bool>` — confirm install after reviewing package/permissions
  - `--overwrite <bool>` — overwrite existing extension on install
  - `--trusted-keys <string>` — directory with trusted .pub keys
  - `--review-token <string>` — expected review hash sha256:<hex>
- examples:
  - `we pack ~/.we/ext/hello`
  - `we pack export ~/.we/ext/hello out.we-pack`
  - `we pack import out.we-pack --yes`

## `we permissions`

- usage: `we permissions <list|allow|deny|revoke|reset|mode|read-all|all> [options]`
- View and manage permission rules and the default mode
- Single service for permission grants and revocations used by the CLI and TUI. Rules are stored by scope: session (memory), project (central ~/.we/permissions.yaml keyed by canonical workspace path), user (global). Directives read-all and all expand to allow/deny rules for all read tools or all built-in tools on every file and subdirectory (resource **); guard hard-denies and managed policy still apply. The project file .we/permissions.yaml is a read-only narrowing policy (W-REQ-14): commands never write it and only deny/ask rules apply; every grant or revoke writes the user permissions.yaml for the workspace (list with --project <ws> shows the project-file rules).
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--project <string>` — workspace path (default: current directory)
  - `--scope <string> = project` — rule scope: session, project, user, all
  - `--resource <string>` — resource pattern (command, path, host; default * or directive **)
  - `--id <string>` — rule id to revoke
  - `--tool <string>` — tool/action name to revoke
  - `--json <bool>` — print JSON
- examples:
  - `we permissions list`
  - `we permissions allow read README.md`
  - `we permissions deny bash "rm -rf *"`
  - `we permissions revoke bash "git status *"`
  - `we permissions reset --scope project`
  - `we permissions mode full-access`
  - `we permissions read-all`
  - `we permissions all --scope session`

## `we redaction`

- usage: `we redaction [<path> [<value>] | unset <path> | <operations>] [options]`
- Redaction policy: redaction.yaml paths, status, policy, reset and masked preview
- Owns redaction.yaml (workspace-scope policy decisions): we redaction projects.<workspace>.policy prints the stored policy, we redaction projects.<workspace>.policy <ask|mask|send> stores it, we redaction unset projects.<workspace>.policy removes the entry (the file is deleted when the store becomes empty); without arguments on a TTY the interactive tree of redaction.yaml opens (stored workspaces plus the current one); a removed markers/style spelling points at the config.yaml leaves (we config redaction.markers.*). Operations on config.yaml leaves: status prints effective masking settings and policy; policy prints the effective policy, policy <ask|mask|send> [--scope user|project] sets it (verbs like show/set are rejected with a hint); reset clears project/user policy; preview masks text for the provider without sending it; templates prints the embedded template library as YAML so it can be edited and loaded as an external library. Redaction settings use redaction.* leaves (we config redaction.policy ...).
- subcommands:
  - `<path>` — print a stored workspace policy (projects.<workspace>.policy)
  - `<path> <value>` — store a workspace policy (ask|mask|send)
  - `unset <path>` — remove a stored workspace policy
  - `status` — print effective masking settings and policy
  - `policy [ask|mask|send]` — print or set the effective policy (--scope user|project)
  - `reset [--scope project|user|all]` — clear project/user policy
  - `preview [<text>]` — mask text for the provider without sending it
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--json <bool>` — print JSON (redaction status/preview)
- examples:
  - `we redaction`
  - `we redaction projects./path/to/workspace.policy mask`
  - `we redaction projects./path/to/workspace.policy`
  - `we redaction unset projects./path/to/workspace.policy`
  - `we redaction status --json`
  - `we redaction policy`
  - `we redaction policy mask --scope project`
  - `we redaction reset --scope project`
  - `we redaction preview "alice@example.com"`

## `we remove`

- usage: `we remove <name> --yes [--dir DIR]`
- Remove an installed extension
- Removes an installed extension directory and its enabled flag; requires explicit --yes. Alias for we ext uninstall.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--dir <string>` — extensions root directory (default ~/.we/ext)
  - `--yes <bool>` — confirm removing the extension directory
- examples:
  - `we remove hello --yes`

## `we run`

- usage: `we run [flags] <prompt...>`
- Run one prompt through the tool-using agent loop
- Sends a prompt to the selected provider/model, runs built-in tools when requested by the model, saves the session and prints the final assistant text.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--provider <string>` — provider name (default: config default provider)
  - `--model <string>` — model identifier or provider/model[:thinking]
  - `--m <string>` — alias for --model
  - `--base-url <string>` — provider API base URL override
  - `--api-key <string>` — API key override (prefer env or we auth set)
  - `--mode <string> = text` — output mode: text, json (JSONL events) or rpc (JSONL stdin/stdout)
  - `--permission-mode <string> = chat` — permission mode: chat, ask (alias read-all), accept-edits, full-access (alias all)
  - `--priv-guard-off <bool>` — disable the shell privilege guard for this process
  - `--full-access <bool>` — skip tool approvals for this run (same as --permission-mode full-access)
  - `--yolo <bool>` — alias for --full-access
  - `--auto <bool>` — allow all tools (same as --permission-mode full-access)
  - `--continue <bool>` — continue the latest session for this directory
  - `--c <bool>` — alias for --continue
  - `--resume <bool>` — resume the latest session for this directory (interactive picker in TUI)
  - `--r <bool>` — alias for --resume
  - `--session <string>` — session path or ID to open or create
  - `--session-id <string>` — use this session ID (create it when missing)
  - `--fork <string>` — fork a session by path or ID into the current directory
  - `--name <string>` — set the session display name
  - `--n <string>` — alias for --name
  - `--models <string>` — comma-separated model patterns for /model and Ctrl+P cycling
  - `--tui-mode <string>` — TUI mode: fullscreen or regular (validated for compatibility)
  - `--session-dir <string>` — session storage directory (default ~/.we/sessions)
  - `--no-session <bool>` — do not load or save a session
  - `--no-mcp <bool>` — do not start configured MCP servers
  - `--no-context-files <bool>` — do not load AGENTS.md/CLAUDE.md context files (alias -nc)
  - `--preview-request <bool>` — print the masked provider request and exit without sending
  - `--redaction-policy <string>` — redaction policy for this run: ask, mask, send (overrides config)
  - `--verbose <bool>` — force verbose startup diagnostics and debug logging
  - `--log-level <string>` — xlog level (all -log-* options supported)
  - `--offline <bool>` — disable startup network operations (same as WE_OFFLINE=1)
  - `--extension <string>` — load an extension directory or manifest (repeatable; alias -e)
  - `--no-extensions <bool>` — disable extension discovery (explicit paths still load; alias -ne)
  - `--skill <string>` — load a skill file or directory (repeatable)
  - `--no-skills <bool>` — disable skill discovery (explicit paths still load; alias -ns)
  - `--prompt-template <string>` — load a prompt template file or directory (repeatable)
  - `--no-prompt-templates <bool>` — disable prompt template discovery (alias -np)
  - `--theme <string>` — load a theme file or directory (repeatable; interactive TUI only)
  - `--use-theme <string>` — set the initial interactive theme (interactive TUI only; validated here)
  - `--no-themes <bool>` — disable user theme discovery (interactive TUI only)
  - `--approve <bool>` — trust project resources for this run only (no trust store write); alias -a
  - `--no-approve <bool>` — do not trust project resources for this run only; alias -na
  - `--system-prompt <string>` — system prompt text or file path (overrides default)
  - `--thinking <string>` — thinking level: off, minimal, low, medium, high, xhigh, max
  - `--append-system-prompt <string>` — append text or file path to the system prompt (repeatable)
  - `--t <string>` — tool allowlist or +name/-name adjustments (repeatable; alias --tools)
  - `--tools <string>` — tool allowlist or +name/-name adjustments (repeatable)
  - `--xt <string>` — exclude tools by name/glob (repeatable; alias --exclude-tools)
  - `--exclude-tools <string>` — exclude tools by name/glob (repeatable)
  - `--nt <bool>` — disable all tools (alias --no-tools)
  - `--no-tools <bool>` — disable all tools
  - `--nbt <bool>` — disable built-in tools (alias --no-builtin-tools)
  - `--no-builtin-tools <bool>` — disable built-in tools (MCP tools remain)
  - `--list-models <bool>` — list configured models matching optional search text and exit
  - `--max-tokens <int> = config/default` — maximum tokens per model response
  - `--max-steps <int> = config/default` — step checkpoint interval (productive windows continue automatically)
  - `--minillm <bool>` — use the runtime we/minillm pseudo-model (requires we-minillm)
  - `--minillm-full <bool>` — with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one
  - `--minillm-context <int> = 16384` — with --minillm: context window in tokens (512..32768)
- examples:
  - `we run "read README.md and summarize it"`
  - `we run --model local/llama3.1 --auto "fix the failing test"`
  - `we run --yolo "run the full test suite and clean up"`
  - `we run --provider openai --model gpt-4o-mini "explain go.mod"`
  - `we run -c "continue the previous session"`
  - `we run @README.md "summarize this file"`
  - `printf "explain go.mod" | we run`

## `we say`

- usage: `we say [--lang auto|ru|en|mixed] [--file FILE] [--out FILE] [--] [TEXT...]`
- Speak text or a Markdown/text file with the local voice helper
- Speaks explicit text, a Markdown or plain-text file, or the current-language test phrase when no text is given, printing readable chunks to stdout progressively. With --out FILE the synthesized audio is saved to a new .wav, .mp3 or .ogg file instead of being played; an existing target is refused. Requires the optional we-voice-helper on PATH. Flags: --file/-f/-file/--f, --lang/-l/-lang/--l (auto|ru|en|mixed; mixed = RU/EN tandem), --out/-out/--wav/-wav/-o.
- options:
  - `--file <FILE>` — read Markdown or plain text from a regular UTF-8 file (aliases -f, -file, --f)
  - `--lang <auto|ru|en|mixed>` — speech language; mixed = two-voice RU/EN tandem (aliases -l, -lang, --l)
  - `--out <FILE>` — save synthesized speech to a new .wav/.mp3/.ogg file instead of playing (aliases -out, --wav, -wav, -o)
- examples:
  - `we say "Проверка связи"`
  - `we say --file notes.md`
  - `we say --lang en --file README.md`
  - `we say --out /tmp/speech.wav "Проверка связи"`

## `we say-engine`

- usage: `we say-engine [espeak|piper]`
- Show or set the speech engine
- Flat form of /say-engine: shows or sets the local TTS engine.
- options:
  - `--espeak|piper <espeak|piper>` — TTS engine

## `we say-lang`

- usage: `we say-lang [auto|ru|en|mixed]`
- Show or set the saved output language
- Flat form of /say-lang: shows or sets the saved speech-output language. auto follows the shared /voice-lang language; ru/en force one voice; mixed enables the two-voice RU/EN tandem. A per-command --lang flag on we say takes priority over this setting.
- options:
  - `--auto|ru|en|mixed <auto|ru|en|mixed>` — output language (mixed = RU/EN tandem)

## `we say-list`

- usage: `we say-list`
- List installed narrator voices
- Flat form of /say-list: lists Piper voices from piper_voice_dir, or the eSpeak voice.

## `we say-player`

- usage: `we say-player [paplay|aplay|pw-play]`
- Show or set the local audio player
- Flat form of /say-player: shows or sets the local player used to play synthesized speech.
- options:
  - `--paplay|aplay|pw-play <paplay|aplay|pw-play>` — local player

## `we say-read`

- usage: `we say-read [on|off|once|toggle|status]`
- Show or set spoken answers
- Flat form of /say-read: enables, disables, toggles or reports spoken playback of final answers for the current workspace (stored in ~/.we/ext-state/voice.json). once speaks only the next completed answer in that workspace and then removes the one-shot marker; separate we instances in different workspaces are independent.
- options:
  - `--on|off|once|toggle|status <on|off|once|toggle|status>` — reading state (once = speak the next answer, then off)

## `we say-select`

- usage: `we say-select [--lang ru|en] NAME`
- Select an installed narrator voice
- Flat form of /say-select: verifies a .onnx/.json voice pair and its SHA-256, then saves piper_model/piper_sha256 (or the _en pair) and tts_engine=piper; for eSpeak saves voice.
- options:
  - `--lang <ru|en>` — voice language (aliases -l, -lang, --l)

## `we say-settings`

- usage: `we say-settings`
- Show output settings and diagnostics
- Flat form of /say-settings: prints speech output settings and runs the helper doctor diagnostic.

## `we say-stop`

- usage: `we say-stop`
- Stop active playback
- Flat form of /say-stop: stops active speech playback.

## `we say-test`

- usage: `we say-test [--lang auto|ru|en]`
- Speak a deterministic voice test phrase
- Speaks the deterministic test phrase in the configured dictation language (or the explicit --lang): the Russian phrase or its English counterpart. Equivalent to /say-test in the TUI; no model request is made.
- options:
  - `--lang <auto|ru|en>` — speech language (aliases -l, -lang, --l)
- examples:
  - `we say-test`
  - `we say-test --lang en`

## `we session`

- usage: `we session <list|ls|show|export|import|delete|fork|rename> [options]`
- Manage saved JSONL sessions
- Lists, shows, exports, imports, deletes, forks and renames local sessions stored as JSONL (default ~/.we/sessions, overridden by WE_SESSION_DIR/config session-dir/--session-dir).
- subcommands:
  - `list` — list sessions (--json for machine output)
  - `ls` — alias for list (shortcut: we ls)
  - `show` — show session metadata/messages (--json)
  - `export <id> [file]` — export a session as JSONL (default) or HTML for browser viewing/import (--html / .html)
  - `import <file>` — import a JSONL or HTML session (--html forces HTML, --overwrite)
  - `delete` — delete a session by id
  - `fork` — fork a session with a new id (--name)
  - `rename` — rename a session
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--session-dir <string>` — session storage directory
  - `--json <bool>` — print JSON (list/show)
  - `--html <bool>` — use HTML format for export/import
  - `--overwrite <bool>` — overwrite existing session on import
  - `--name <string>` — name for fork
- examples:
  - `we session list`
  - `we ls`
  - `we session list --json`
  - `we session show <id> --json`
  - `we session export <id> session.jsonl`
  - `we session export --html <id> session.html`
  - `we session import session.jsonl --overwrite`
  - `we session import --html session.html`
  - `we session fork <id> --name experiment`
  - `we session rename <id> "my task"`
  - `we session delete <id>`

## `we snapshot`

- usage: `we snapshot <list|restore> [options]`
- List or restore pre-change file snapshots
- Write/edit tool calls save the previous file content under ~/.we/snapshots/<id>/ before changing it. Use list to inspect snapshots and restore <id> to undo a change (overwrites existing files atomically or removes files created by the operation).
- subcommands:
  - `list` — list saved snapshots (--json)
  - `restore <id>` — restore one snapshot
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--json <bool>` — print JSON (list)
- examples:
  - `we snapshot list`
  - `we snapshot restore 20261220T041500.000000000-abcd1234`

## `we transcribe`

- usage: `we transcribe [--lang auto|ru|en] [--model base|small] [--out FILE] [--] FILE`
- Transcribe a WAV or FLAC audio file to a UTF-8 text file
- Transcribes a WAV or FLAC audio file to a UTF-8 text file without audio playback. Equivalent to /transcribe in the TUI; output defaults to the input path with the extension replaced by .txt and an existing target is refused. Requires the optional we-voice-helper on PATH; no model request is made. Flags: --lang/-l/-lang/--l (auto|ru|en), --model/-model base|small, --out/-o/-out FILE.
- options:
  - `--lang <auto|ru|en>` — transcription language (aliases -l, -lang, --l)
  - `--model <base|small>` — recognition model (aliases -model, --m)
  - `--out <FILE>` — write UTF-8 text to FILE; an existing target is refused (aliases -o, -out)
- examples:
  - `we transcribe meeting.wav`
  - `we transcribe --lang en --model small --out notes.txt meeting.flac`
  - `we transcribe -- ./recording.wav`

## `we trust`

- usage: `we trust <status|allow|deny|reset|list> [workspace] [--json]`
- Manage project trust decisions in trust.yaml
- Saves project trust decisions in ~/.we/trust.yaml keyed by canonical workspace path. Project resources (.we/ config/models/mcp/ext/skills/prompts/AGENTS.md/roles) load only after a trusted decision; --approve/-a and --no-approve/-na override it for one run without writing the trust store.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--json <bool>` — print JSON
- examples:
  - `we trust status`
  - `we trust allow /path/to/project`
  - `we trust deny /path/to/project`
  - `we trust reset /path/to/project`
  - `we trust list`

## `we tui`

- usage: `we tui [flags]`
- Start the interactive terminal UI
- Opens the interactive TUI with transcript, editor and footer. Supports slash commands for help, sessions, model selection and per-file configuration commands (/config, /models, /keys, /mcp, /permissions, /trust, /auth, /redaction); falls back to line mode when stdin/stdout is not a TTY. Running we with no arguments on a TTY also starts the TUI.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--model <string>` — model reference provider/model[:thinking]
  - `--models <string>` — comma-separated model patterns for /model and Ctrl+P cycling
  - `--permission-mode <string> = chat` — permission mode: chat, ask (alias read-all), accept-edits, full-access (alias all)
  - `--priv-guard-off <bool>` — disable the shell privilege guard for this process
  - `--full-access <bool>` — skip tool approvals for this TUI run (same as --permission-mode full-access)
  - `--yolo <bool>` — alias for --full-access
  - `--auto <bool>` — alias for --full-access
  - `--tui-mode <string> = fullscreen` — TUI mode: fullscreen (alternate screen) or regular (native scrollback)
  - `--thinking <string>` — initial thinking level: off, minimal, low, medium, high, xhigh, max
  - `--no-mcp <bool>` — do not start configured MCP servers
  - `--no-context-files <bool>` — do not load AGENTS.md/CLAUDE.md context files (alias -nc)
  - `--verbose <bool>` — force verbose startup diagnostics and debug logging
  - `--log-level <string>` — xlog level (all -log-* options supported)
  - `--offline <bool>` — disable startup network operations (same as WE_OFFLINE=1)
  - `--extension <string>` — load an extension directory or manifest (repeatable; alias -e)
  - `--no-extensions <bool>` — disable extension discovery (explicit paths still load; alias -ne)
  - `--skill <string>` — load a skill file or directory (repeatable)
  - `--no-skills <bool>` — disable skill discovery (explicit paths still load; alias -ns)
  - `--prompt-template <string>` — load a prompt template file or directory (repeatable)
  - `--no-prompt-templates <bool>` — disable prompt template discovery (alias -np)
  - `--theme <string>` — load a theme file or directory (repeatable; interactive TUI only)
  - `--use-theme <string>` — set the initial interactive theme (interactive TUI only; validated here)
  - `--no-themes <bool>` — disable user theme discovery (interactive TUI only)
  - `--continue <bool>` — continue the latest session for this directory; alias -c
  - `--resume <bool>` — open the session picker on startup; alias -r
  - `--session <string>` — session path or ID to open or create
  - `--session-id <string>` — use this session ID (create it when missing)
  - `--fork <string>` — fork a session by path or ID into the current directory
  - `--name <string>` — set the session display name; alias -n
  - `--approve <bool>` — trust project resources for this TUI run only (no trust store write); alias -a
  - `--no-approve <bool>` — do not trust project resources for this TUI run only; alias -na
  - `--session-dir <string>` — session storage directory (default: config or ~/.we/sessions)
  - `--no-session <bool>` — disable local session persistence in the TUI
  - `--system-prompt <string>` — system prompt text or file path (overrides default)
  - `--append-system-prompt <string>` — append text or file path to the system prompt (repeatable)
  - `--t <string>` — tool allowlist or +name/-name adjustments (alias --tools)
  - `--tools <string>` — tool allowlist or +name/-name adjustments
  - `--xt <string>` — exclude tools by name/glob (alias --exclude-tools)
  - `--exclude-tools <string>` — exclude tools by name/glob
  - `--no-tools <bool>` — disable all tools
  - `--no-builtin-tools <bool>` — disable built-in tools (MCP tools remain)
  - `--minillm <bool>` — use the runtime we/minillm pseudo-model (requires we-minillm)
  - `--minillm-full <bool>` — with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one
  - `--minillm-context <int> = 16384` — with --minillm: context window in tokens (512..32768)
- examples:
  - `we tui`
  - `we tui --permission-mode full-access`
  - `we tui --model local/llama3.1`

## `we uninstall`

- usage: `we uninstall <name> --yes [--dir DIR]`
- Remove an installed extension
- Alias for we remove / we ext uninstall: removes the installed extension directory and its enabled flag after explicit --yes.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--dir <string>` — extensions root directory (default ~/.we/ext)
  - `--yes <bool>` — confirm removing the extension directory
- examples:
  - `we uninstall hello --yes`

## `we update`

- usage: `we update [self|source] [--extensions] [--models] [--all] [--force] [--self]`
- Check for updates
- Update entry point for we, extensions and the model catalog. In 0.0.1 no update channel is configured, so the command fails closed with an explicit error instead of pretending success.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--extensions <bool>` — update installed extensions
  - `--models <bool>` — update the model catalog
  - `--all <bool>` — update everything
  - `--force <bool>` — force update even when versions match
  - `--self <bool>` — update we itself
- examples:
  - `we update`
  - `we update --all`

## `we version`

- usage: `we version`
- Print version and build metadata
- Prints the product version, git hash and build time compiled into the binary.
- options:
  - `--v` — alias at top level for we version
  - `--version` — alias at top level for we version
- examples:
  - `we version`
  - `we --version`

## `we voice`

- usage: `we voice [stop|level|lang|model|settings]`
- Start or stop local dictation in the TUI
- Voice input group (TUI /voice): without arguments starts or stops dictation. Flat commands voice-stop, voice-level, voice-lang, voice-model and voice-settings provide the same actions for CLI/TUI parity.
- examples:
  - `we voice`
  - `we voice-stop`
  - `we voice-lang auto`

## `we voice-lang`

- usage: `we voice-lang [auto|ru|en]`
- Show or set the shared input/output language
- Flat form of /voice-lang: shows or sets the saved language used by dictation and as the default speech output language.
- options:
  - `--auto|ru|en <auto|ru|en>` — language value

## `we voice-level`

- usage: `we voice-level`
- Toggle the microphone level probe
- Flat form of /voice-level: toggles the microphone level probe without recognition or a model request.

## `we voice-model`

- usage: `we voice-model [base|small]`
- Show or set the dictation model
- Flat form of /voice-model: shows or sets the dictation recognition model.
- options:
  - `--base|small <base|small>` — dictation model

## `we voice-settings`

- usage: `we voice-settings`
- Show input settings and diagnostics
- Flat form of /voice-settings: prints dictation settings and runs the helper doctor diagnostic.

## `we voice-shortcuts`

- usage: `we voice-shortcuts [NAME [KEY]|reset|--defaults]`
- List, set or reset voice/say shortcuts
- Shows default and current hotkeys for dictation, cancel and read-answers, or sets one shortcut. Keys must be ctrl+[a-z] or alt+[a-z] and distinct. Escape is the fixed TUI interrupt key and is not configurable. Changes are stored in ~/.we/ext-config/voice.yaml and apply after restarting the TUI.
- examples:
  - `we voice-shortcuts`
  - `we voice-shortcuts dictation alt+d`
  - `we voice-shortcuts --defaults`

## `we voice-shortcuts-wizard`

- usage: `we voice-shortcuts-wizard`
- Step-by-step voice/say shortcuts wizard
- Prompts for dictation, cancel and read-answers shortcuts one by one, validates uniqueness and saves them at the end. Blank keeps the current value; cancel aborts.
- examples:
  - `we voice-shortcuts-wizard`

## `we voice-stop`

- usage: `we voice-stop`
- Cancel active dictation
- Flat form of /voice-stop: cancels active dictation and clears the preview.

## `we we`

- usage: `we [options] [--] [@files...] [messages...] | we [global flags] <command> [args...]`
- We Extend (we) — lightweight local AI coding agent
- we runs cloud and local LLM providers for terminal coding tasks. It supports one-shot prompts with tools, sessions, YAML/JSON configuration, credential storage and multiple provider APIs. Without a registered command, the first non-option argument is treated as a prompt for the default run command (same as we run); use -- to pass a prompt that starts with a dash. Several commands can run sequentially in one line through the -then/--then separator (one or two leading dashes, as the flag package accepts); execution stops at the first non-zero exit code.
- env:
  - `WE_AGENT_DIR` — agent directory (default ~/.we)
  - `WE_LOG_FILE` — optional private log file (default: stderr or interactive transcript)
  - `WE_PROVIDER` — override default provider name
  - `WE_MODEL` — override default model identifier
  - `WE_BASE_URL` — override provider API base URL
  - `WE_PERMISSION_MODE` — tool permission mode (chat|ask|read-all|accept-edits|full-access|all)
  - `WE_MAX_TOKENS` — maximum tokens per model response
  - `WE_MAX_STEPS` — maximum model/tool steps per run
  - `WE_SESSION_DIR` — session storage directory override
  - `WE_LOG_LEVEL` — xlog level; WE_LOG_* configures xlog (default format: tint)
  - `WE_OFFLINE` — disable startup network operations (1/true)
  - `WE_VERBOSE` — force verbose startup diagnostics (1/true)
  - `OPENAI_API_KEY` — credential for OpenAI-compatible providers
  - `ANTHROPIC_API_KEY` — credential for Anthropic Messages providers
  - `GOOGLE_API_KEY` — credential for Google Generative AI providers
  - `GEMINI_API_KEY` — fallback credential for Google Generative AI
- options:
  - `--h` — show the short option list
  - `--h-alias` — alias: --h
  - `--help` — show full help with description, environment, flags and examples
  - `--help-alias` — alias: --help (also: we help [command])
  - `--v` — print version and build metadata
  - `--version` — print version and build metadata
  - `--genconf` — print a commented YAML configuration template to stdout
  - `--genconf-yaml <FILE>` — write a YAML configuration template to FILE
  - `--genconf-json <FILE>` — write a JSON configuration template to FILE
  - `--mkconf` — create the configuration file with defaults
  - `--updateconf` — add new keys to the configuration file preserving existing values
  - `--backup` — keep a .bak copy with --updateconf
  - `--no-comments` — do not add generated YAML key comments
  - `--showconf` — print the effective configuration
  - `--reset` — remove configuration files from the agent directory
  - `--agent-dir <DIR>` — override the agent directory before the command (same as WE_AGENT_DIR; also --agent-dir=DIR)
  - `--priv-guard-off <bool>` — disable the shell privilege guard for this process
  - `--workdir <DIR>` — change the working directory before the command; leading tilde expands (alias -C)
  - `--C <DIR>` — alias for --workdir
  - `--tui-mode <string>` — TUI mode before the command: fullscreen (default) or regular
  - `--resume <ID>` — resume a saved session by ID: opens the TUI by default, or runs a prompt/command on it
  - `--verbose` — force verbose startup diagnostics and debug logging
  - `--log-level <string>` — xlog level; all -log-* options are available before the command
  - `--offline` — disable startup network operations (same as WE_OFFLINE=1)
  - `--export <FILE [out]>` — export a session file or ID to HTML (or JSONL by .jsonl extension) and exit
  - `--p` — print mode: run one prompt and print the assistant text
  - `--print` — print mode: run one prompt and print the assistant text
- examples:
  - `we "explain internal/cmd"`
  - `we --no-session -- "-leading dash prompt"`
  - `we --list-models local`
  - `we -p "explain internal/cmd"`
  - `we run --model local/llama3.1 "list Go files"`
  - `we models add --provider local --api ollama --base-url http://localhost:11434 --model llama3.1`
  - `we models list --json`
  - `we ls`
  - `we say-read once --then say-test`
  - `we --resume <session-id>`
  - `we --export session.jsonl out.html`
  - `we --export session.jsonl`
  - `we -h`
  - `we --help`

