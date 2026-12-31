---
id: reference-config
title: Configuration reference
summary: All we configuration paths and their purpose
tags: [конфигурация, ключи, config, models, mcp, permissions, reference]
---

# Configuration reference

A path is addressed as `<command> <path>` (for example `we config ui.lang ru`, in TUI `/config ui.lang ru`); reset with `unset <path>`.

## `config`

- `config theme` — TUI color theme
- `config tui-mode` — fullscreen or regular TUI
- `config quiet-startup` — startup banner: false, true or header
- `config enable-skill-commands` — expose SKILL.md resources as commands
- `config fullscreen-scrollbar` — fullscreen scrollbar visibility
- `config scroll-lines` — transcript lines per wheel notch (1..8)
- `config tps-window-seconds` — sliding window for tokens/sec (1..60)
- `config double-escape-action` — action on double Escape
- `config hide-thinking-block` — hide streaming thinking blocks
- `config mouse` — enable SGR mouse reporting
- `config permission-mode` — permission posture (managed policy may cap)
- `config max-tokens` — model response token limit
- `config max-steps` — step checkpoint interval (auto-continues productive windows)
- `config auto-continue-at-usage-limit` — continue after provider usage-limit reset
- `config session-dir` — session storage directory override
- `config default-project-trust` — untrusted project default: ask, trusted or denied
- `config subagent-max-depth` — nested subagent recursion depth
- `config log-level` — CLI diagnostics log level
- `config strict-config` — treat unknown keys as errors
- `config http-proxy` — global HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; em…
- `config provider-auto-resume.disable` — disable long provider retries only
- `config provider-auto-resume.delay` — duration with units (default 1m)
- `config provider-auto-resume.max-delay` — duration with units (default 5m)
- `config output.level` — verbosity: quiet, normal, verbose or debug
- `config output.thinking` — reasoning visibility: inherit, hidden, head or full
- `config output.tools` — tool result visibility: inherit, hidden, head or full
- `config output.timings` — timing detail: off, steps, steps+tools or full
- `config output.preview-lines` — tool result head preview lines (1..100)
- `config output.thinking-lines` — reasoning head preview lines (1..100)
- `config output.expand-all` — start with thinking and tool blocks expanded
- `config ui.lang` — interface language: auto, ru or en
- `config ui.status-timeout-seconds` — auto-hide extension status lines (0 disables, default 5)
- `config index.quota-mb` — per-provider private index database quota (1..8192, default 64)
- `config index.priority` — explicit index provider order (comma-separated ids)
- `config index.disabled` — index provider ids that stay disabled (comma-separated ids)
- `config redaction.policy` — redaction policy: ask, mask or send
- `config redaction.entities` — auto-detected entity types (comma-separated)
- `config redaction.allowlist` — literal values never masked
- `config redaction.tags` — literal:TAG mapping
- `config redaction.style` — replacement style: placeholder or surrogate
- `config redaction.surrogate-guard` — synthetic surrogate guard: auto, off, warn or reject
- `config redaction.markers.enabled` — enable inline masking markers
- `config redaction.markers.prefix` — opening marker sequence
- `config redaction.markers.as-is-prefix` — opening exemption marker sequence
- `config redaction.markers.close` — closing marker sequence
- `config redaction.markers.escape` — escape sequence for literal markers
- `config compaction.enabled` — enable automatic compaction
- `config compaction.reserve-tokens` — context reserve kept for response
- `config compaction.keep-recent-tokens` — recent message budget (0=default)
- `config compaction.branch-summary` — include branch summary when forking
- `config branch-summary.enabled` — include branch summary when forking
- `config branch-summary.reserve-tokens` — tokens reserved for prompt and response
- `config branch-summary.keep-recent-tokens` — recent token budget for branch summaries
- `config branch-summary.skip-prompt` — skip branch summary confirmation prompt
- `config default-provider` — fallback provider for bare model references
- `config default-thinking-level` — default thinking level when no model suffix or flag is set
- `config thinking-budgets` — custom token budgets per thinking level (level=tokens)
- `config model-thinking-levels` — per-model thinking levels (provider/model=level)
- `config enabled-models` — model patterns for CLI/TUI model cycling
- `config offline` — disable startup network operations
- `config telemetry` — telemetry is always disabled
- `config steering-mode` — queued steering delivery: one-at-a-time or all
- `config follow-up-mode` — queued follow-up delivery: one-at-a-time or all
- `config external-editor` — command for Ctrl+G external editor
- `config tree-filter-mode` — default /tree filter preset
- `config fullscreen-exit-output` — transcript or resume-hint after leaving fullscreen
- `config fullscreen-copy-on-select` — copy-on-select in fullscreen mode
- `config fullscreen-wheel-scroll-lines` — fullscreen wheel scroll step: auto or 1..100
- `config editor-padding-x` — horizontal editor padding (0..3)
- `config output-pad` — horizontal transcript padding (0 or 1)
- `config autocomplete-max-visible` — maximum visible autocomplete items (3..20)
- `config show-hardware-cursor` — show terminal cursor while positioning for IME
- `config clear-on-shrink` — clear empty rows when terminal content shrinks
- `config show-terminal-progress` — show OSC 9;4 terminal progress indicators
- `config shell-path` — shell executable for bash tool commands
- `config shell-command-prefix` — prefix prepended to every bash command
- `config http-idle-timeout-ms` — HTTP idle timeout in milliseconds or disabled
- `config show-images` — show images when terminal supports them
- `config packages` — package sources (comma-separated)
- `config skills` — local skill files or directories
- `config prompts` — local prompt template files or directories
- `config themes` — local theme files or directories
- `config tools.default-tools` — pi-compatible default tool selection (plain names or +name/-name)
- `config tools.allow` — tool names/patterns added to the default selection
- `config tools.deny` — tool names/patterns removed from the default selection
- `config tools.expand-home` — expand leading ~ in file tool paths to the home directory
- `config extensions.dir` — extension discovery catalog directory
- `config extensions.paths` — additional local extension files or directories
- `config extensions.sources` — package or catalog sources
- `config extensions.catalogs` — extension catalog locations
- `config extensions.enabled` — explicitly enabled extension names
- `config extensions.disabled` — explicitly disabled extension names
- `config extensions.default-permissions` — default capability names granted to extensions
- `config paths.extension-dir` — extension discovery directory
- `config paths.agent-dir` — user agent directory
- `config retry.enabled` — enable automatic provider retries
- `config retry.max-retries` — number of additional provider attempts
- `config retry.base-delay-ms` — first exponential-backoff delay in milliseconds
- `config retry.max-delay-ms` — upper bound for retry delays in milliseconds
- `config retry.max-agent-delay-ms` — agent usage-limit wait bound in milliseconds
- `config retry.provider.timeout-ms` — provider request timeout in milliseconds
- `config retry.provider.max-retries` — provider SDK retry count
- `config retry.provider.max-retry-delay-ms` — maximum server-requested retry delay
- `config timeout.request-ms` — provider request timeout in milliseconds
- `config timeout.connect-ms` — connection timeout in milliseconds
- `config timeout.idle-ms` — HTTP idle timeout in milliseconds
- `config timeout.header-max-ms` — maximum streaming response-header timeout in milliseconds
- `config images.auto-resize` — resize large images for model compatibility
- `config images.block-images` — prevent images from being sent to LLM providers
- `config markdown.code-block-indent` — indentation prefix for code blocks
- `config markdown.mermaid` — Mermaid mode: off, final or streaming
- `config terminal.show-images` — show images when terminal supports them
- `config terminal.image-width-cells` — max inline image width in cells (0 = available width)
- `config terminal.clear-on-shrink` — clear empty rows when content shrinks
- `config terminal.show-terminal-progress` — show OSC 9;4 terminal progress indicators
- `config terminal.hyperlinks` — OSC 8 hyperlinks: auto, true or false
- `config terminal.images` — image protocol: auto, kitty, iterm2 or false
- `config terminal.true-color` — true-color output: auto, true or false
- `config limits.bash-timeout-ms` — shell command timeout in milliseconds
- `config limits.bash-max-output-bytes` — shell output cap in bytes
- `config limits.read-max-bytes` — read tool byte cap
- `config limits.search-max-lines` — grep match cap
- `config limits.llm-timeout-seconds` — provider HTTP timeout in seconds
- `config limits.extension-timeout-seconds` — extension timeout in seconds
- `config limits.session-max-tokens` — session token cap (0=unlimited)
- `config limits.session-max-cost` — session cost cap (0=unlimited)
- `config limits.session-max-duration-seconds` — session duration cap in seconds (0=unlimited)
- `config limits.parallel-subagents` — concurrent subagent cap
- `config limits.bash-memory-mb` — shell memory cap (0=unlimited)
- `config limits.bash-process-max` — shell process cap (0=unlimited)
- `config limits.bash-file-size-mb` — shell file size cap (0=unlimited)

## `models`

- `models default-model` — default model selector/reference
- `models default-ref` — internal fallback reference managed by default-model
- `models last-model` — runtime last model managed by /model
- `models providers.<name>.api` — provider API type
- `models providers.<name>.base-url` — provider API base URL override
- `models providers.<name>.auth-ref` — credential entry name in auth.yaml
- `models providers.<name>.api-key-env` — environment variable holding credential
- `models providers.<name>.proxy` — provider HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; …
- `models providers.<name>.tls-insecure` — disable TLS certificate verification for this provider LLM requests (explicit opt-in for a self-signed gateway; default false; inherited by models; no…
- `models providers.<name>.headers` — extra HTTP headers (sensitive values)
- `models providers.<name>.models.<id>.name` — human-readable model name
- `models providers.<name>.models.<id>.api` — model API override
- `models providers.<name>.models.<id>.base-url` — model API base URL override
- `models providers.<name>.models.<id>.auth-ref` — credential entry override
- `models providers.<name>.models.<id>.api-key-env` — credential env override
- `models providers.<name>.models.<id>.proxy` — model HTTP/SOCKS5 proxy: http://user:password@host:port or socks5://user:password@host:port (anonymous omits credentials; default ports 3128/1080; emp…
- `models providers.<name>.models.<id>.tls-insecure` — disable TLS certificate verification for this model LLM requests (explicit opt-in for a self-signed gateway; default false; effective value is provide…
- `models providers.<name>.models.<id>.headers` — extra HTTP headers (sensitive values)
- `models providers.<name>.models.<id>.context-window` — model context size in tokens
- `models providers.<name>.models.<id>.max-tokens` — model output limit
- `models providers.<name>.models.<id>.input` — supported input modalities
- `models providers.<name>.models.<id>.output` — supported output modalities
- `models providers.<name>.models.<id>.thinking` — supports thinking/reasoning
- `models providers.<name>.models.<id>.tools` — supports tool calls
- `models providers.<name>.models.<id>.compat` — provider-specific compatibility flags
- `models providers.<name>.models.<id>.input-cost` — price per 1M input tokens
- `models providers.<name>.models.<id>.output-cost` — price per 1M output tokens
- `models providers.<name>.models.<id>.cache-read-cost` — price per 1M cached input tokens
- `models providers.<name>.models.<id>.cache-write-cost` — price per 1M cache write tokens
- `models providers.<name>.models.<id>.currency` — pricing currency code
- `models providers.<name>.models.<id>.power-watts` — local model power draw
- `models providers.<name>.models.<id>.energy-price-kwh` — electricity price per kWh
- `models providers.<name>.models.<id>.energy-j-per-token` — calibrated joules per token

## `keys`

- `keys tui.editor.cursorUp` — move cursor up / history previous
- `keys tui.editor.cursorDown` — move cursor down / history next
- `keys tui.editor.cursorLeft` — move cursor left
- `keys tui.editor.cursorRight` — move cursor right
- `keys tui.editor.cursorWordLeft` — move cursor word left
- `keys tui.editor.cursorWordRight` — move cursor word right
- `keys tui.editor.cursorLineStart` — move to line start
- `keys tui.editor.cursorLineEnd` — move to line end
- `keys tui.editor.deleteCharBackward` — delete character backward
- `keys tui.editor.deleteCharForward` — delete character forward
- `keys tui.editor.deleteWordBackward` — delete word backward
- `keys tui.editor.deleteWordForward` — delete word forward
- `keys tui.editor.deleteToLineStart` — delete to line start
- `keys tui.editor.deleteToLineEnd` — delete to line end
- `keys tui.editor.yank` — yank deleted text (repeat/alt+y cycles kill ring)
- `keys tui.editor.undo` — undo editor change
- `keys tui.editor.redo` — redo editor change
- `keys tui.input.submit` — submit input
- `keys tui.input.newLine` — insert newline
- `keys tui.input.tab` — tab / autocomplete
- `keys tui.select.up` — history previous
- `keys tui.select.down` — history next
- `keys tui.altScreen.pageUp` — scroll transcript up
- `keys tui.altScreen.pageDown` — scroll transcript down
- `keys tui.altScreen.lineUp` — scroll transcript up by one step (scroll-lines)
- `keys tui.altScreen.lineDown` — scroll transcript down by one step (scroll-lines)
- `keys tui.altScreen.halfPageUp` — scroll transcript up half a page
- `keys tui.altScreen.halfPageDown` — scroll transcript down half a page
- `keys tui.altScreen.promptUp` — jump to previous prompt boundary (OSC 133)
- `keys tui.altScreen.promptDown` — jump to next prompt boundary (OSC 133)
- `keys app.scroll.top` — scroll transcript to top (ctrl+home)
- `keys app.scroll.bottom` — scroll transcript to bottom (ctrl+end)
- `keys app.interrupt` — escape: clear editor / close overlay
- `keys app.clear` — ctrl+c: clear editor, then exit
- `keys app.exit` — ctrl+d: exit when editor empty
- `keys app.input.paste` — paste files on macOS, images, or text from clipboard
- `keys app.thinking.cycle` — cycle thinking level
- `keys app.message.followUp` — queue follow-up message (alt+enter)
- `keys app.message.dequeue` — return queued messages to editor (alt+up)
- `keys app.model.select` — open model selector (/model, ctrl+l)
- `keys app.model.cycle` — cycle scoped models forward (ctrl+p)
- `keys app.model.cycleBackward` — cycle scoped models backward (ctrl+shift+p / alt+p)
- `keys app.message.copy` — copy last assistant message (ctrl+x)
- `keys app.session.new` — start a new session (/new)
- `keys app.session.tree` — open session tree navigator (/tree)
- `keys app.session.fork` — fork current session (/fork)
- `keys app.session.resume` — open session resume picker (/resume)
- `keys app.editor.external` — edit buffer in external editor ($VISUAL/$EDITOR)
- `keys app.tool.toggle` — toggle tool output expansion (ctrl+o)
- `keys app.thinking.toggle` — toggle thinking block expansion (ctrl+t)
- `keys app.search` — search transcript overlay (ctrl+shift+f / alt+s)
- `keys app.subagent.picker` — open subagent picker (alt+a)
- `keys app.subagent.next` — next subagent tab (alt+])
- `keys app.subagent.prev` — previous subagent tab (alt+[)
- `keys app.subagent.tab1` — switch to main tab (alt+1)
- `keys app.subagent.tab2` — switch to subagent tab 2 (alt+2)
- `keys app.subagent.tab3` — switch to subagent tab 3 (alt+3)
- `keys app.subagent.tab4` — switch to subagent tab 4 (alt+4)
- `keys app.subagent.tab5` — switch to subagent tab 5 (alt+5)
- `keys app.subagent.tab6` — switch to subagent tab 6 (alt+6)
- `keys app.subagent.tab7` — switch to subagent tab 7 (alt+7)
- `keys app.subagent.tab8` — switch to subagent tab 8 (alt+8)
- `keys app.subagent.tab9` — switch to subagent tab 9 (alt+9)
- `keys app.subagent.prompt` — toggle prompt panel (alt+down)
- `keys app.subagent.close` — close finished subagent tab(s) (alt+w)
- `keys app.subagent.copyPrompt` — copy subagent prompt (alt+c)

## `mcp`

- `mcp servers.<name>.command` — stdio executable
- `mcp servers.<name>.args` — stdio command arguments
- `mcp servers.<name>.env` — stdio environment variables (sensitive values)
- `mcp servers.<name>.cwd` — stdio working directory
- `mcp servers.<name>.url` — HTTP/SSE endpoint
- `mcp servers.<name>.headers` — HTTP headers (sensitive values)
- `mcp servers.<name>.enabled` — server active state (default true)
- `mcp servers.<name>.exposure` — tool exposure: direct, codemode or deferred
- `mcp servers.<name>.oauth.client-id` — OAuth client id
- `mcp servers.<name>.oauth.client-secret` — OAuth client secret (never displayed)
- `mcp servers.<name>.oauth.callback-port` — fixed OAuth callback port (0=free)
- `mcp servers.<name>.oauth.auth-server-metadata-url` — OAuth authorization server metadata URL
- `mcp servers.<name>.oauth.scope` — OAuth scope

## `permissions`

- `permissions version` — internal store format version
- `permissions user.rules[].id` — rule id
- `permissions user.rules[].tool` — tool/action name
- `permissions user.rules[].resource` — resource pattern
- `permissions user.rules[].effect` — rule effect: allow, ask or deny
- `permissions user.rules[].scope` — rule scope: project, user or session
- `permissions user.rules[].created` — creation timestamp
- `permissions user.rules[].source` — effective rule source
- `permissions user.rules[].workspace` — canonical workspace path
- `permissions projects.<workspace>.rules[].id` — rule id
- `permissions projects.<workspace>.rules[].tool` — tool/action name
- `permissions projects.<workspace>.rules[].resource` — resource pattern
- `permissions projects.<workspace>.rules[].effect` — rule effect: allow, ask or deny
- `permissions projects.<workspace>.rules[].scope` — rule scope: project, user or session
- `permissions projects.<workspace>.rules[].created` — creation timestamp
- `permissions projects.<workspace>.rules[].source` — effective rule source
- `permissions projects.<workspace>.rules[].workspace` — canonical workspace path

## `trust`

- `trust version` — internal store format version
- `trust decisions.<workspace>.decision` — stored trust decision: trusted or denied
- `trust decisions.<workspace>.updated` — timestamp of last decision change

## `auth`

- `auth entries.<provider>.type` — credential type: api_key or oauth
- `auth entries.<provider>.key` — stored API key (never displayed)
- `auth entries.<provider>.token` — stored OAuth token (never displayed)

