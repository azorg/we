-- File: "doc.lua"

--[[
# Git checkpoints for the agent workspace

The `git-checkpoint` extension saves a named snapshot of the uncommitted
tracked state of the workspace before the agent changes anything further, so
the user can inspect the saved state later and roll back deliberately. The
user runs `/checkpoint create` to take a snapshot, and the optional
`agent_settled` hook repeats the same step automatically after each agent run
while the `auto` setting is `true`. Every git call goes through
`we.exec.capture` with an explicit argv list, so no shell is involved and only
the `git` executable is requested in the manifest.

## Usage

- `/checkpoint` or `/checkpoint status` - one line with the stored checkpoint
  count, the `max` limit, the `auto` flag and the number of changed paths;
- `/checkpoint create` - snapshot the tracked working tree changes and print
  the new checkpoint id, or `nothing to checkpoint`;
- `/checkpoint list` - up to `max` newest checkpoints with the label time in
  UTC, one per line (`id  timestamp`);
- `/checkpoint show <id>` - header line plus `git stash show --stat <commit>`
  of the checkpoint; it changes nothing in the repository;
- `/checkpoint restore <id>` - apply the checkpoint to a clean working tree;
- `/checkpoint drop <id>` - delete one `we-checkpoint` stash entry.

A checkpoint id is a hexadecimal commit prefix of at least four characters
(`/checkpoint list` shows the first twelve). A prefix that matches no
checkpoint or more than one checkpoint is rejected. Anything that is not a
hexadecimal prefix is refused before git runs.

## Storage model: stash entries, not tags

`/checkpoint create` calls `git stash create`, which builds a stash commit
object from the tracked changes and prints its hash without touching the
index, the history, `refs/stash` or the files in the working tree. The
extension then runs `git stash store -m "we-checkpoint: <unix_ms>" <hash>` so
that the snapshot becomes a normal stash entry with a `we-checkpoint: ` label
and is visible in `git stash list`. Untracked files are not part of the
snapshot: `git stash create` does not accept `--include-untracked`, so a tree
with only untracked files reports `nothing to checkpoint (untracked files are
not included)`.

Stash entries were chosen over tags because the checkpoint then lives in the
same list as the user's own stashes, `git stash apply` restores it natively,
and tags are not created that a plain `git push --tags` could publish. The
price is that a stash entry is addressed by its reflog selector
(`stash@{n}`), which shifts when stash entries are added or dropped: the
extension resolves the id to `stash@{n}` from one `git stash list` snapshot
right before `git stash drop`. Only entries whose reflog subject starts with
`we-checkpoint: ` are ever listed, resolved or dropped; a manual stash of the
user is invisible to this extension and cannot be dropped by mistake.

The `max` setting (1..50, default 5) bounds the number of checkpoints: after a
successful create, older `we-checkpoint` entries are dropped from the highest
stash index down. Trimming is best effort: a failing `git stash drop` does not
undo the created checkpoint and does not raise an error.

## Restore safety

`/checkpoint restore <id>` never runs `git reset`, `git checkout`, `git stash
pop` or `git stash drop`. It first reads `git status --porcelain
--untracked-files=no` and refuses to continue when the working tree has
uncommitted tracked changes, so uncommitted work is not overwritten silently;
untracked files are ignored by that guard because a checkpoint never contains
them. Then `git stash apply --index <commit>` reinstates both the file changes
and the staged state. A failing apply is reported with the git exit code and
the first output line, and the message states that the checkpoint was kept and
the working tree may be partially updated. Restoring never deletes the
checkpoint: `/checkpoint drop <id>` is a separate, explicit step.

## Auto checkpoints

The `agent_settled` hook runs only while the boolean `auto` setting is `true`
(default `false`). It reads `git status --porcelain`, does nothing for a clean
tree, and otherwise creates and trims a checkpoint exactly like `/checkpoint
create`. Every failure (no repository, missing git, a denied or cancelled
capture, an unreadable setting, a failing git call) is swallowed so the hook
never breaks the agent run. A successful auto checkpoint emits one short TUI
notice; runs without a UI skip the notice. `agent_settled` is used instead of
`turn_end` because it fires once when all work of the run is finished
(after retries, compaction and continuation) rather than after every step.

Settings live in the manifest `config` schema and are read through
`we.settings.get` (read-only: the extension has no `settings-write`
permission):

```sh
we ext config git-checkpoint auto true
we ext config git-checkpoint max 10
we ext config git-checkpoint --unset auto
```

The same operations exist in the TUI as `/ext config git-checkpoint auto true`
and `/ext config git-checkpoint max 10`.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, `exec: [git]` permission, `auto`/`max` config schema, `checkpoint` command, `agent_settled` hook |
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
  permission: the extension writes nothing except what git itself writes in
  the repository, and it does not log at all (there is no `log` permission, so
  no git output reaches log files).

Every argument that reaches git is either a constant of this file, a
hexadecimal id that passed validation, a full 40-character hash read back from
git, a reflog selector formatted by git, or a timestamp produced by
`we.time.unix_ms`. User text is never concatenated into a command line.
`git` runs with the sanitized environment of `we.exec.capture` plus the
`LANG`/`LC_ALL` locale pinned to `C`, which keeps diagnostics in English and
stable. Diagnostics quote at most one cleaned, length-capped output line, so a
long or multi-line git message cannot flood the result.

## Limitations

- Only tracked changes are captured; untracked files are outside a stash
  commit created by `git stash create`.
- The capture environment is cleaned (`HOME=/tmp`), so the user's global
  `~/.gitconfig` is not read: `git stash create` needs a commit identity from
  the repository configuration (or git's own system-level detection). When
  neither applies, `git stash create` fails with `Author identity unknown`,
  which the extension reports verbatim.
- A checkpoint is stored in `refs/stash` and is visible to the user in `git
  stash list`; `git stash pop`, `git stash clear` or a manual `git stash drop`
  of that entry removes it outside this extension. The extension does not
  check that a restored or dropped entry is still present at the same reflog
  index: a concurrent stash push between the list snapshot and the drop can
  make the selector point at another entry.
- `restore` requires a clean tracked working tree and uses `--index`, so a
  staged state that no longer applies cleanly fails with a git error instead
  of being merged automatically; resolve conflicts or reset the tree manually
  and restore again.
- Checkpoints are never pruned by age and are not pushed anywhere; trimming
  happens only after a create, so lowering `max` does not remove existing
  entries until the next checkpoint is created.
- `list` and `show` output is bounded (`max` lines and 4000 characters of
  stat output); a very large diff is truncated in the display, not in the
  repository.
- The extension exposes no tool, so the model cannot create, list, restore or
  drop checkpoints on its own; only the user command and the opt-in
  `agent_settled` hook act.
- A very large repository may exceed the Lua call timeout; the host then
  cancels the git process group and the call fails with a capture error.

## Automated checks

Run the Lua unit tests and the documentation check from the repository root:

```sh
go run ./tools/luadoc extensions/git-checkpoint/
go run ./tools/luatest extensions/git-checkpoint
go run ./cmd/we ext lint extensions/git-checkpoint
```

The tests use in-memory `we.exec`, `we.settings`, `we.time` and `we.ui` stubs;
they never start `git`, touch a repository or write settings.
]]

-- EOF: "doc.lua"
