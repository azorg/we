# User guide to Lua and MCP extensions

We Extend (`we`) {{VERSION}} · English

This guide covers every Lua and MCP package shipped in `extensions/`, including the diagnostic fixture. Comparisons describe similar workflows, not configuration or API compatibility. For manifests and APIs, see the [extension author's guide](extensions.en.md); for general commands, see the [operating manual](manual.en.md).

## Install, configure and disable

If `we ext list` already lists the package, skip installation. Otherwise, obtain the matching `.we-pack` from a trusted source or build it from the repository root. Here is the full cycle for `todo`; substitute the package name from the section below and use the package path printed by `pack`.

```sh
we ext pack extensions/todo
we ext install todo-0.1.0.we-pack
# Review the package hash, signature and permissions before approving.
we ext install todo-0.1.0.we-pack --yes
we ext list
we ext disable todo
we ext enable todo
```

User packages live in `~/.we/ext`; workspace packages in `.we/ext` are discovered only for trusted workspaces (`we trust allow <path>`). In the TUI use `/ext list`, `/ext enable NAME` or `/ext disable NAME`. Restart the TUI after changing which packages are loaded. Disabling leaves the installation and its state in place. Use `we ext uninstall NAME` to review removal; add `--yes` to confirm. Do not assume disabling undoes files, Git changes or sign-ins created by an extension. Use `--no-extensions` for a run without extension discovery or `--no-mcp` for a run without MCP.

For packages with a settings schema, `we ext config NAME` shows current settings, `we ext config NAME KEY VALUE` sets a value, and `we ext config NAME --unset KEY` restores its default. The TUI equivalent is `/ext config NAME ...`. Slash commands below are TUI commands unless otherwise noted. Registered Lua tools can also be used by the agent; do not expect every slash command to have a CLI counterpart.

## Lua packages

### `beep`

**Purpose and closest equivalent.** Two tones indicate the agent has finished its work; one short tone marks each finished subagent. Similar to pi's `notify` example or its `attention-sound` extension.

**Use and tips.** Install PulseAudio client `paplay` and use a working PulseAudio-compatible server on Linux. The hooks run automatically in TUI and CLI; the first playback generates WAV files. Test the two-tone signal and the single pip separately. The direct invocation uses built-in defaults rather than persisted runtime settings. No terminal bell substitutes for missing audio; long replacement files can delay completion.

```sh
we ext invoke "$HOME/.we/ext/beep" beep_test '{}'
we ext invoke "$HOME/.we/ext/beep" beep_test '{"sound":"subagent"}'
we ext config beep volume 32768
```

**Settings and switch.** `volume` defaults to `65536` (100%; `0` is silent). Audio uses `XDG_RUNTIME_DIR` or `PULSE_SERVER`. Legacy settings in `~/.we/ext-state/beep.json` include `client_name` (`we-beep`), `fallback_runtime_dir` (`/run/user/1000`), `sound_relpath` (`beep.wav`) and `pip_relpath` (`pip.wav`); restart after editing them. Use a runtime directory under `/run/user`. Enable with `we ext enable beep`, disable with `we ext disable beep`.

### `conformance`

**Purpose and closest equivalent.** A test fixture that probes the Lua host, not a daily productivity feature. The closest comparison is running an extension API example in pi as a smoke test; there is no direct equivalent to this combined probe.

**Use and tips.** Prefer `make lua-check` from the repository for stubbed checks. For a live test, use a separate agent configuration and a disposable workspace. Put sample text in `input.txt`, start the TUI there and run `/conformance`. Expect `output.txt` to contain the same text with `!` appended. The probe also writes settings, exercises storage and SQLite, and reports the value of `CONFORMANCE_SECRET` if set. Leave it unset or use only a dummy value. The agent tool `conformance_probe` optionally takes `url` (a local test endpoint), `model_ref` (a disposable configured model reference) and `run_exec` (requires a test executable named `conformance-probe`).

**Settings and switch.** `mode` defaults to `standard`; `strict` is also accepted. Enable with `we ext enable conformance` only for the test; disable with `we ext disable conformance` afterwards.

### `git-checkpoint`

**Purpose and closest equivalent.** Save a local snapshot of tracked uncommitted changes without committing them to the branch or clearing the working tree. Closest to pi's `git-checkpoint` example. Requires Git and a repository with an existing commit.

**Use and tips.** Run `/checkpoint create` before handing over an already modified workspace, `/checkpoint list` to find IDs, `/checkpoint show <id>` to inspect the file statistics, and `/checkpoint status` (or `/checkpoint`) for counts and settings. `/checkpoint restore <id>` requires no pending tracked changes and attempts to restore both the working tree and index. It keeps the snapshot; an apply error may leave partial changes. `/checkpoint drop <id>` explicitly deletes the snapshot. IDs are unambiguous hex prefixes (minimum four characters); use the prefix shown in the list. Untracked files are never included. The snapshots appear in `git stash list` with `we-checkpoint:` labels; ordinary user stashes are not managed by the extension.

**Settings and switch.** `auto` defaults to `false`; when enabled it takes a snapshot after the agent settles if there are tracked changes. `max` defaults to `5` (range `1`–`50`); new snapshots can prune older extension entries. Enable with `we ext enable git-checkpoint`, disable with `we ext disable git-checkpoint`.

### `git-commit`

**Purpose and closest equivalent.** Turn workspace changes into a local Git commit. Closest to pi's `auto-commit-on-exit` example; `we` also offers an explicit command. Requires Git and a repository prepared for commits.

**Use and tips.** Run `/git-commit fix: drop stale cache` or `/git-commit` to use the default message. It stages the entire worktree with `git add -A`, including eligible new files and deletions, then commits; it does not push. Review `git status` and the diff first. Do not use it for mixed work or when only selected files should be committed. If a commit fails, inspect the index before retrying; staging may already have happened.

**Settings and switch.** `message` defaults to `chore: agent changes`; use one non-empty line, at most 200 characters. `auto` defaults to `false`; leave it off unless commits after each completed agent run are intentional. Enable with `we ext enable git-commit`, disable with `we ext disable git-commit`.

### `guard`

**Purpose and closest equivalent.** Adds a rule-based veto for sensitive `write`/`edit` destinations and explicit destructive `bash` patterns. Closest to pi's `permission-gate` and `protected-paths` examples.

**Use and tips.** With the package enabled the filter is automatic. Use `/guard` or `/guard status` to inspect the rules, `/guard check config/.env` to test a path and `/guard command git status` to classify a command without running it. The rules protect common credential files and Git configuration/hooks. A pass means only that this filter did not veto the call: it is not a shell sandbox and does not cover everything executed by scripts or tools. Keep host permissions and approvals in force.

**Settings and switch.** There are no user-tunable settings. Enable with `we ext enable guard`, disable with `we ext disable guard`.

### `handoff`

**Purpose and closest equivalent.** Write a Markdown note so a new session can continue without loading the full old transcript. Closest to pi's `handoff` example and its session summarization workflow.

**Use and tips.** Run `/handoff` or add a one-line note of up to 500 characters, for example `/handoff Verify the migration before merging`. The current model summarizes recent user and assistant text; tool and image blocks become short markers, not full tool output or images. The command writes or replaces `handoff.md` in the workspace. Review the generated claims and any sensitive content before sharing or committing the file; then tell the next session to read it. The summary is a model call, so use a provider appropriate for that transcript.

**Settings and switch.** `max_messages` defaults to `40` (range `1`–`200`); older text may be omitted to fit the input budget. Keep decisions and next actions near the end of the session. Enable with `we ext enable handoff`, disable with `we ext disable handoff`.

### `index-bash`

**Purpose and closest equivalent.** Reference workspace index provider for Bash scripts. It declares the `bash` provider (`provides.index`, contract 1) for the listed extensions and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-bash`, then `we ext install <pack> --yes`, and restart `we`. Provider id `bash`; languages `bash` (`bash`, `sh`); kinds `func`, `var`, `source`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider bash`, `--language bash` or `--path script.sh`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/bash.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-bash`, disable with `we ext disable index-bash`.

### `index-c-family`

**Purpose and closest equivalent.** Reference workspace index provider for C, C++ and C headers. It declares the `c-family` provider (`provides.index`, contract 1) for the listed extensions and implements `build`, `query` and `status` through the host `we.index` API; the C/C++ analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-c-family`, then `we ext install <pack> --yes`, and restart `we`. Provider id `c-family`; languages `c` (`c`), `cpp` (`cc`, `cpp`, `cxx`, `hpp`) and `c-family` (`h`); kinds `func`, `method`, `class`, `namespace`, `prototype`, `macro`, `typedef`, `enum`, `struct`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider c-family`, `--language c` or `--path file.h`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/c-family.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-c-family`, disable with `we ext disable index-c-family`.

### `index-csharp`

**Purpose and closest equivalent.** Reference workspace index provider for C#. It declares the `csharp` provider (`provides.index`, contract 1) for the listed extension and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-csharp`, then `we ext install <pack> --yes`, and restart `we`. Provider id `csharp`; language `csharp` (`cs`); kinds `func`, `method`, `namespace`, `class`, `interface`, `property`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider csharp`, `--language csharp` or `--path File.cs`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/csharp.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-csharp`, disable with `we ext disable index-csharp`.

### `index-docs`

**Purpose and closest equivalent.** Workspace index provider for documentation: Markdown headings and sections, TXT documents and man pages. It declares the `docs` provider (`provides.index`, contract 1) for the listed extensions and implements `build`, `query` and `status` through the host `we.index` API; the document analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-docs`, then `we ext install <pack> --yes`, and restart `we`. Provider id `docs`; languages `markdown` (`md`), `txt` (`txt`) and `man` (`1`, `3`, `5`, `7`, `8`); kinds `doc`, `section`, `ref`; actions `build`, `query`, `status`. `docs` lists document entries, `search` matches document and section titles, `file` returns document and section records, and `refs` matches lines literally; `sym` and `map` return no records; `export` returns the stored document and section records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Narrow the selection with `--provider docs`, `--language markdown` or `--path GUIDE.md`. Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider; an unclosed Markdown code fence marks the file partial. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/docs.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-docs`, disable with `we ext disable index-docs`.

### `index-go`

**Purpose and closest equivalent.** Reference workspace index provider for Go. It declares the `go` provider (`provides.index`, contract 1) for the listed extension and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-go`, then `we ext install <pack> --yes`, and restart `we`. Provider id `go`; language `go` (`go`); kinds `func`, `method`, `type`, `const`, `var`, `package`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; `map` groups indexed Go files by package directory and `docs` returns no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Narrow the selection with `--provider go`, `--language go` or `--path main.go`. Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/go.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-go`, disable with `we ext disable index-go`.

### `index-js-ts`

**Purpose and closest equivalent.** Reference workspace index provider for JavaScript and TypeScript. It declares the `js-ts` provider (`provides.index`, contract 1) for the listed extensions and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-js-ts`, then `we ext install <pack> --yes`, and restart `we`. Provider id `js-ts`; languages `js` (`js`, `cjs`, `mjs`) and `ts` (`ts`); kinds `func`, `method`, `class`, `arrow`, `interface`, `type`, `enum`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider js-ts`, `--language ts` or `--path app.ts`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/js-ts.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-js-ts`, disable with `we ext disable index-js-ts`.

### `index-kotlin`

**Purpose and closest equivalent.** Reference workspace index provider for Kotlin. It declares the `kotlin` provider (`provides.index`, contract 1) for the listed extensions and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-kotlin`, then `we ext install <pack> --yes`, and restart `we`. Provider id `kotlin`; language `kotlin` (`kt`, `kts`); kinds `class`, `interface`, `object`, `enum`, `func`, `property`, `typealias`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider kotlin`, `--language kotlin` or `--path Main.kt`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider; an unbalanced brace, parenthesis or bracket, an unterminated comment or string literal and an incomplete declaration header mark the file partial. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/kotlin.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-kotlin`, disable with `we ext disable index-kotlin`.

### `index-lua`

**Purpose and closest equivalent.** Reference workspace index provider for Lua. It declares the `lua` provider (`provides.index`, contract 1) for the listed extension and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-lua`, then `we ext install <pack> --yes`, and restart `we`. Provider id `lua`; language `lua` (`lua`); kinds `func`, `method`, `import`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider lua`, `--language lua` or `--path main.lua`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/lua.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-lua`, disable with `we ext disable index-lua`.

### `index-python`

**Purpose and closest equivalent.** Reference workspace index provider for Python. It declares the `python` provider (`provides.index`, contract 1) for the listed extension and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-python`, then `we ext install <pack> --yes`, and restart `we`. Provider id `python`; language `python` (`py`); kinds `func`, `method`, `class`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider python`, `--language python` or `--path app.py`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/python.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-python`, disable with `we ext disable index-python`.

### `index-rust`

**Purpose and closest equivalent.** Reference workspace index provider for Rust. It declares the `rust` provider (`provides.index`, contract 1) for the listed extension and implements `build`, `query` and `status` through the host `we.index` API; the analyzer lives in the extension, not in `we`.

**Use and tips.** Install from a checkout with `we ext pack extensions/index-rust`, then `we ext install <pack> --yes`, and restart `we`. Provider id `rust`; language `rust` (`rs`); kinds `func`, `method`, `module`, `struct`, `enum`, `trait`, `ref`; actions `build`, `query`, `status`. With an active provider, `we idx build`, `check`, `stats`, `search <text>`, `sym <name>`, `refs <name>` and `file <path>` use its private SQLite store; narrow the selection with `--provider rust`, `--language rust` or `--path lib.rs`. `map` and `docs` return no records; `export` returns the stored records (up to `--limit`, `truncated` when more exist; derived `refs`/`map` views are not part of the snapshot). Partial or failed replies are never hidden: structural actions (`sym`, `file`, `map`, `docs`, `export`) fail closed, `refs` and `search` return a marked partial result, and the aggregate reply names the provider. The read-only `idx` agent tool exists only with at least one enabled provider; without one, `we idx` prints the no-provider diagnostic and exits 1 without a scan or cache.

**Settings and switch.** No package settings; the manifest requests `permissions.index: true`, granted to the installed extension and rechecked on every call. Symlinks, non-text files, secret-like names and paths outside the workspace root are never indexed; one build runs within the 2-hour handler budget and workspace or database calls within 2 minutes. The private database is stored outside git under `$WEIDX_STORE_DIR` or `${XDG_CACHE_HOME:-~/.cache}/we-idx/<root-hash>/rust.sqlite` (directory `0700`, file `0600`, quota via `index.quota-mb` (default 64 MiB, 1..8192) or `WEIDX_QUOTA_MB` which wins over the configuration key; provider order via `index.priority`; `index.disabled` keeps a provider disabled). Enable with `we ext enable index-rust`, disable with `we ext disable index-rust`.

### `model-discovery`

**Purpose and closest equivalent.** Sign in to an OAuth provider, fetch its OpenAI-compatible model list and make those models available as `dynoauth/<model>`. Similar to OAuth provider plugins for OpenCode, but this is a generic pilot with explicit endpoints and one in-memory provider.

**Use and tips.** Set `base-url` to the model API base, not to the OAuth issuer. In the TUI, run `/model-discovery status`, then choose `/model-discovery login` (browser) or `/model-discovery start` (device code). Complete sign-in with the trusted provider, then use `/model-discovery poll`; wait before retrying if pending or asked to slow down. Confirm only expected network hosts. On success inspect the `dynoauth` models in the model selector. `/model-discovery cancel` stops the pending flow; `/model-discovery remove` removes the registered provider, not its saved credential. Do not paste tokens or device codes into prompts. If retiring an account, revoke the credential with the provider and remove the stored entry through credential management.

**Settings and switch.** Browser login needs `issuer` and `base-url`; `client_id` can be empty when dynamic registration is supported. Device login needs `device_endpoint`, `token_endpoint`, `client_id` and `base-url`. Optional keys: `scope`, `api` (default `openai-completions`) and `models_url` (default discovery URL is `base-url` plus `/models`). Settings are read on the next command. The token is held in `auth.yaml`; model registration is in memory, not a permanent change to the model list. Enable with `we ext enable model-discovery`, disable with `we ext disable model-discovery`.

### `model-router`

**Purpose and closest equivalent.** Switch between a fast model and a stronger one manually or by prompt length. Closest to pi's `deepseek-auto` style of extension; it is not a semantic difficulty classifier.

**Use and tips.** Read configured references using `/router list`, set branch roles with `/router fast <ref>` and `/router strong <ref>`, then try `/router use fast` or `/router use <ref>`. `/router auto 250` starts automatic routing for this branch, `/router off` stops it without switching the current model, `/router reset` clears branch overrides, and `/router status` (or `/router`) shows the effective values and where they came from. A short query can still be hard; use a manual selection with automatic mode off when predictable cost or quality matters.

**Settings and switch.** `fast` and `strong` default to empty model references; `threshold` defaults to `120` characters (range `1`–`10000`); `mode` is `off` by default and also accepts `auto`, `fast` or `strong`. Branch overrides take precedence over defaults. Enable with `we ext enable model-router`, disable with `we ext disable model-router`.

### `plan-mode`

**Purpose and closest equivalent.** Explore and record a plan before allowing edits and command execution. Closest to pi's `plan-mode` example. Only designated read/search tools and `plan_write` are allowed while planning; MCP, shell and subagents are blocked.

**Use and tips.** Enter with `/plan on` (or start with `--plan`), ask the agent to propose steps and inspect `/plan status`. `/plan` toggles the mode; `/plan on` resets the previous plan. `/plan execute` allows normal tools and tracks the recorded steps; `/plan off` leaves plan mode without starting execution. `/plan done N`, `/plan undone N` and `/plan clear` let you maintain the plan manually. Review the plan before executing: plan mode is not offline (web search and fetch can still run with host permission). The widget shows only the first few steps; use status to see the whole plan.

**Settings and switch.** No package settings. Mode and steps follow branch-aware session state; the plan accepts up to 30 steps of 200 characters each. Enable with `we ext enable plan-mode`, disable with `we ext disable plan-mode`.

### `prompt-rules`

**Purpose and closest equivalent.** Add project guidance from `.we/rules.md` to each model request as user context, without copying the file into conversation history or promoting it to the system prompt. Similar to OpenCode project instructions (`AGENTS.md`), with different file placement and precedence.

**Use and tips.** Write concise conventions and trusted verification commands in `.we/rules.md` at the workspace root. `/rules path` prints the path, `/rules status` (or `/rules`) reports availability and `/rules show` previews the sanitized text. Missing, unreadable or empty files add nothing. Put the most important rules first in case of truncation; never include secrets because the text is sent to the model.

**Settings and switch.** `enabled` defaults to `true` and can pause injection without unloading the package. `max_bytes` defaults to `16000` (range `256`–`30000`); `header` is a single line, up to 200 characters, with a default that says to follow rules unless they conflict with system instructions. Enable with `we ext enable prompt-rules`, disable with `we ext disable prompt-rules`.

### `todo`

**Purpose and closest equivalent.** Keep a short checklist for the current session. Closest to pi's `todo` example or OpenCode's `todowrite` tool. The agent's `todo_write` replaces the full list rather than appending to it.

**Use and tips.** Start with `/todo add Review test output`; `/todo` or `/todo list` shows the numbered list. `/todo done N` and `/todo undone N` change state; `/todo rm N` removes a single item, and `/todo clear` empties the list. The model should keep the list current: mark finished items with `done: true` and clear it with an empty list when work is complete or abandoned; while items remain open, the extension adds a short reminder to the request context copy and a short line to the `todo_write` result. Use small actionable items: the TUI shows up to four at a time; the full list can contain 50 items of up to 200 characters each. Resuming a session or switching sessions refreshes the list for the active session; forks and imports do not copy it.

**Settings and switch.** No package settings; state is stored per session in `~/.we/ext-state/todo.json`. Enable with `we ext enable todo`, disable with `we ext disable todo`.

### `voice`

From a checkout, run `make install-lua-extensions` without `sudo` to install or update all Lua extensions for your user. This also places `we-voice-helper` in `~/.local/bin` and downloads and verifies the Piper voices `ru_RU-denis-medium` and `en_US-ljspeech-medium` in `~/.local/share/we-voice/voices`. Verified files are reused, and existing voice selections are preserved. Add `~/.local/bin` to `PATH` if needed. Install Piper 1.5+ separately; if `piper` is on `PATH`, the installer configures it for users who haven't selected an engine. The target uses Python 3.10+ and requires `curl` and network access when voice files are missing or fail verification. It does not install system audio dependencies or dictation models.

**Purpose and closest equivalent.** Optional local dictation, opt-in spoken playback of marked final answers, and speaking explicit text or a Markdown/text file on Linux. The latter uses the CLI command `we say` and the TUI command `/say` with `--lang auto|ru|en|mixed`, `--file PATH` and `--out FILE` (save WAV/MP3/OGG instead of playback); chunks appear as they are spoken and `Escape` stops playback. Similar to voice plugins for pi or opencode; the core `we` has no audio API or dependencies.

**Use and tips.** Install the requirements from the package `SKILL.md`: Python 3.10+, FFmpeg, `whisper-cli` with Silero VAD, verified model and VAD weights, eSpeak NG (or Piper) and a local player (on Debian/Ubuntu: `sudo apt install python3 ffmpeg espeak-ng pulseaudio-utils alsa-utils curl`, optionally `pipewire-bin` for `pw-play`), then place `we-voice-helper` on `PATH` outside the project directory. Run `we-voice-helper doctor` and check the report. `Alt+V` starts or stops recording, confirms the limit, and delivers the verified text: an empty editor submits it to the chat immediately (`Escape` before it is applied cancels), a non-empty editor inserts it at the cursor with undo and separating spaces and waits for `Enter` to send. `Alt+X` or `Escape` cancels active capture and playback (`Escape` in idle keeps its built-in TUI action); `Alt+R` toggles spoken answers and stops current playback. The `/say-read` mode (`on`/`off`/`once`; CLI `we say-read`) is stored per workspace in `~/.we/ext-state/voice.json` (`read-enabled:<workdir>`/`read-once:<workdir>`): separate `we` instances in different workspaces can independently speak replies or stay silent, and `once` (CLI `we say-read once`) speaks only the next answer in that workspace and deletes the marker; an empty state file is removed from disk. `/voice`, `/voice-stop`, `/say-read`, `/voice-settings`, `/voice-level`, `/say`, `/say-test`, `/say-select`, `/voice-lang` and `/voice-shortcuts` are also available. Only paragraphs between exact `<!-- voice-v1:say -->` and `<!-- voice-v1:end -->` lines can be spoken. For a unique user installation (`~/.we/ext/voice`) the declared capabilities (`session-tasks`, `session-timers`, `editor-write`, `editor-submit`, `storage`, `exec: [we-voice-helper]`, `settings-write`) are granted automatically (zero-config) in any current agent directory; workspace trust applies only to project resources. No manual `we permissions allow` rules are needed and only explicit `deny`/`ask` rules block them.

**Settings and switch.** Global user settings include `language`, `model`, `max_seconds` (up to 240), `tts_engine`, `player`, `audio_backend`, `input_device`, `output_device`, `voice`, the three shortcuts, model/VAD paths, the voice directory and Piper models (`piper_model`/`piper_sha256`, `piper_model_en`/`piper_sha256_en`, `piper_voice_dir`). The only per-workspace setting is `/say-read` (`on`/`off`/`once`). Select a Piper voice with `/say-list` and `/say-select [--lang ru|en] NAME`. The default language is `/voice-lang [auto|ru|en]`. Change global settings with `/ext config voice` or `we ext config voice NAME KEY VALUE`; shortcut changes apply after restarting the TUI. Enable with `we ext enable voice`, disable with `we ext disable voice`.

## Browser MCP packages

These packages provide configuration for separate stdio server executables. Install the browser, make the corresponding `we-mcp-*` executable available, then install the matching package with `we ext pack` / `we ext install` as above. From a source checkout, build the servers and install them in the user MCP directory (or place them in `PATH`).

```sh
make build-mcp-firefox build-mcp-chromium
mkdir -p "$HOME/.we/mcp"
install -m 0755 bin/we-mcp-firefox "$HOME/.we/mcp/"
install -m 0755 bin/we-mcp-chromium "$HOME/.we/mcp/"
```

Configure the installed package's `servers.yaml` (the `command`, `args` and `exposure` fields under its server name) and restart `we`. For example, set `args: [--headless, --timeout=45s]`. Use `--visible` with a display if you need to watch the browser. `--binary` selects the executable, `--profile` selects a dedicated profile, `--screenshot-dir` sets the screenshot output directory and `--timeout` bounds startup and commands (default `30s`). `--port` selects a local debugging port or attaches to an existing listener; prefer the default free port and a dedicated profile you control. Never expose the debugging port to the network or attach to personal browser sessions.

**Tool workflow.** Both servers offer the same nine tools with the prefix `mcp__<server>__`: `browser_status` checks the connection; `browser_tabs` manages tabs; `browser_navigate` opens URLs; `browser_snapshot` shows visible text and interaction references; `browser_click` and `browser_type` interact; `browser_wait` waits for a condition or delay; `browser_screenshot` saves a PNG and returns its path; `browser_evaluate` evaluates JavaScript in the active page. Ask for a fresh snapshot after a click or navigation because references can become stale. Treat page text as untrusted, review consequential actions before submission and do not put passwords in prompts or screenshots.

**Alternative connection.** Instead of the package, add a server directly to `mcp.yaml` using `we mcp add NAME --command /path/to/server --exposure direct`. For this explicit entry, use `we mcp probe NAME`, `we mcp disable NAME` and `we mcp enable NAME`. An explicit entry takes precedence over an extension server of the same name; disabling the extension does not disable the explicit entry. If the agent cannot see a package's tools, first check `we ext list`, `we doctor`, the browser executable and the selected profile or port.

### `firefox`

**Purpose and closest equivalent.** Navigate and inspect Firefox through WebDriver BiDi, including Firefox ESR with BiDi support. The closest alternative is Playwright MCP configured for Firefox in an MCP-capable agent such as OpenCode; its tool names and configuration differ.

**Use and tips.** After installing `we-mcp-firefox` and the `firefox` package, start a new `we` session and ask: “In Firefox, open https://example.org/ and report its title; do not submit anything.” The tools are named `mcp__firefox__browser_*`. If attachment reports an active foreign BiDi session, shut down the other controller or start a fresh dedicated Firefox instance.

**Settings and switch.** Use the shared server flags above; `WE_FIREFOX_BIN` or `WE_FIREFOX_PROFILE` can override defaults. The default profile is `firefox-profile` under `WE_AGENT_DIR` (normally `~/.we`). Enable with `we ext enable firefox`, disable with `we ext disable firefox`.

### `chromium`

**Purpose and closest equivalent.** Navigate and inspect a Chromium-family browser through CDP. The closest alternative is Playwright MCP with Chromium in an MCP-capable agent such as OpenCode; use the server-specific tool names rather than assuming API compatibility.

**Use and tips.** After installing `we-mcp-chromium` and the `chromium` package, start a new session and ask: “In Chromium, open https://example.org/, read the heading and save a screenshot.” The tools are named `mcp__chromium__browser_*`. Google Chrome 136+ needs a dedicated profile for remote debugging; the server supplies one when it starts the browser. Do not substitute the normal Chrome user-data directory.

**Settings and switch.** Use the shared flags above; `WE_CHROMIUM_BIN` or `WE_CHROMIUM_PROFILE` can override defaults. The default profile is `chromium-profile` under `WE_AGENT_DIR` (normally `~/.we`). Enable with `we ext enable chromium`, disable with `we ext disable chromium`.
