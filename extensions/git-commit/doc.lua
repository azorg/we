-- File: "doc.lua"

--[[
# Git commit for the agent workspace

The `git-commit` extension turns finished agent work into a git commit. The
user runs `/git-commit [message]` to stage the whole working tree and commit
it, and the extension can repeat the same step automatically after the agent
settles (`agent_settled` hook) when the `auto` setting is `true`. Every git
call goes through `we.exec.capture` with an explicit argv list, so no shell is
involved and only the `git` executable is requested in the manifest.

## Usage

- `/git-commit` - commit with the `message` setting (default
  `chore: agent changes`);
- `/git-commit fix: drop stale cache` - join the words of the argument into
  one message and commit with it.

The command validates the message first: it must be non-empty, a single line
without control characters and at most 200 characters. Then it runs
`git status --porcelain`, and

- a non-zero exit code (outside a repository, an unreadable index, no `git`
  in `PATH`, a sandbox denial) is reported as an error with the exit code and
  the first output line;
- an empty listing reports `nothing to commit` and stops without staging;
- otherwise `git add -A`, `git commit -m <message>` and, best effort,
  `git rev-parse --short HEAD` run in order, and the command returns a compact
  line: `committed <hash> (<N> files): <message>` (the hash is omitted when
  git cannot report it).

The `agent_settled` hook does the same work only while the boolean `auto`
setting is `true`. Errors of any kind (no repository, missing `git`, denied
execution, an invalid `message` setting, a failing commit) are swallowed so an
auto-commit problem never breaks the agent run, and a successful auto-commit
emits a short TUI notice (skipped without a UI). `auto` is `false` by default,
so the hook is inert until the user opts in.

Settings live in the manifest `config` schema and are read through
`we.settings.get` (read-only: the extension has no `settings-write`
permission):

```sh
we ext config git-commit auto true
we ext config git-commit message "chore: agent changes"
we ext config git-commit --unset message
```

The same operations exist in the TUI as `/ext config git-commit auto true` and
`/ext config git-commit message "..."`.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, `exec: [git]` permission, `auto`/`message` config schema, `git-commit` command, `agent_settled` hook |
| `main.lua` | Lua entry point: `register()`, `invoke()`, `event()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest is deny-by-default and requests a single capability:

- `exec: [git]` - the only executable the extension may run, always with an
  explicit argv list, never through a shell;
- no filesystem, network, storage, session-state, secret, log, model or agent
  permission: the extension writes nothing except what git itself writes in the
  repository, and it does not log at all (there is no `log` permission, so no
  git output reaches log files).

`git` runs with the sanitized environment of `we.exec.capture` plus the
`LANG`/`LC_ALL` locale pinned to `C`, which keeps diagnostics in English and
stable. Diagnostics quote at most one cleaned, length-capped output line, so a
long or multi-line git message cannot flood the result; the message itself is
validated before it reaches argv.

## Limitations

- The capture environment is cleaned (`HOME=/tmp`), so the user's global
  `~/.gitconfig` is not read: the commit identity comes from the repository
  configuration or from git's own system-level detection (git prints a notice
  about it on stderr), and when neither applies `git commit` fails with
  `Author identity unknown`, which the extension reports verbatim.
- `git add -A` stages every change, including untracked files; ignored paths
  stay ignored, but there is no way to select individual paths, amend a commit,
  sign it or push it. Pushing is out of scope (`D-07` keeps pushes manual).
- The commit message is a single line: multi-line bodies and trailers are
  rejected by validation.
- The extension exposes no tool, so the model cannot commit on its own; only
  the user command and the opt-in `agent_settled` hook trigger commits.
- The `agent_settled` hook is best effort: a failed auto-commit is silent, and
  a stale index or a commit hook that rejects the commit leaves the worktree
  uncommitted until the user runs `/git-commit` again.
- A very large repository may exceed the Lua call timeout; the host then
  cancels the git process group and the call fails with a capture error.
- The extension does not read `we.time`: the result carries no timestamps, and
  there is no debounce beyond the `auto` setting itself.

## Automated checks

Run the Lua unit tests and the documentation check from the repository root:

```sh
go run ./tools/luadoc extensions/git-commit/
go run ./tools/luatest extensions/git-commit
make lua-check
```

The tests use in-memory `we.exec`, `we.settings`, `we.time` and `we.ui` stubs;
they never start `git`, touch a repository or write settings.
]]

-- EOF: "doc.lua"
