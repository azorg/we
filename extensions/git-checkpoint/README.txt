Git checkpoints for the agent workspace

The git-checkpoint extension saves a named snapshot of the uncommitted
tracked state of the workspace before the agent changes anything further, so
the user can inspect the saved state later and roll back deliberately. The
user runs /checkpoint create to take a snapshot, and the optional
agent_settled hook repeats the same step automatically after each agent run
while the auto setting is true. Every git call goes through
we.exec.capture with an explicit argv list, so no shell is involved and only
the git executable is requested in the manifest.

Usage

- /checkpoint or /checkpoint status - one line with the stored checkpoint
  count, the max limit, the auto flag and the number of changed paths;
- /checkpoint create - snapshot the tracked working tree changes and print
  the new checkpoint id, or nothing to checkpoint;
- /checkpoint list - up to max newest checkpoints with the label time in
  UTC, one per line (id  timestamp);
- /checkpoint show <id> - header line plus git stash show --stat <commit>
  of the checkpoint; it changes nothing in the repository;
- /checkpoint restore <id> - apply the checkpoint to a clean working tree;
- /checkpoint drop <id> - delete one we-checkpoint stash entry.

A checkpoint id is a hexadecimal commit prefix of at least four characters
(/checkpoint list shows the first twelve). A prefix that matches no
checkpoint or more than one checkpoint is rejected. Anything that is not a
hexadecimal prefix is refused before git runs.

Storage model: stash entries, not tags

/checkpoint create calls git stash create, which builds a stash commit
object from the tracked changes and prints its hash without touching the
index, the history, refs/stash or the files in the working tree. The
extension then runs git stash store -m "we-checkpoint: <unix_ms>" <hash> so
that the snapshot becomes a normal stash entry with a we-checkpoint:  label
and is visible in git stash list. Untracked files are not part of the
snapshot: git stash create does not accept --include-untracked, so a tree
with only untracked files reports nothing to checkpoint (untracked files are
not included).

Stash entries were chosen over tags because the checkpoint then lives in the
same list as the user's own stashes, git stash apply restores it natively,
and tags are not created that a plain git push --tags could publish. The
price is that a stash entry is addressed by its reflog selector
(stash@{n}), which shifts when stash entries are added or dropped: the
extension resolves the id to stash@{n} from one git stash list snapshot
right before git stash drop. Only entries whose reflog subject starts with
we-checkpoint:  are ever listed, resolved or dropped; a manual stash of the
user is invisible to this extension and cannot be dropped by mistake.

The max setting (1..50, default 5) bounds the number of checkpoints: after a
successful create, older we-checkpoint entries are dropped from the highest
stash index down. Trimming is best effort: a failing git stash drop does not
undo the created checkpoint and does not raise an error.

Restore safety

/checkpoint restore <id> never runs git reset, git checkout, git stash
pop or git stash drop. It first reads git status --porcelain
--untracked-files=no and refuses to continue when the working tree has
uncommitted tracked changes, so uncommitted work is not overwritten silently;
untracked files are ignored by that guard because a checkpoint never contains
them. Then git stash apply --index <commit> reinstates both the file changes
and the staged state. A failing apply is reported with the git exit code and
the first output line, and the message states that the checkpoint was kept and
the working tree may be partially updated. Restoring never deletes the
checkpoint: /checkpoint drop <id> is a separate, explicit step.

Auto checkpoints

The agent_settled hook runs only while the boolean auto setting is true
(default false). It reads git status --porcelain, does nothing for a clean
tree, and otherwise creates and trims a checkpoint exactly like /checkpoint
create. Every failure (no repository, missing git, a denied or cancelled
capture, an unreadable setting, a failing git call) is swallowed so the hook
never breaks the agent run. A successful auto checkpoint emits one short TUI
notice; runs without a UI skip the notice. agent_settled is used instead of
turn_end because it fires once when all work of the run is finished
(after retries, compaction and continuation) rather than after every step.

Settings live in the manifest config schema and are read through
we.settings.get (read-only: the extension has no settings-write
permission):


we ext config git-checkpoint auto true
we ext config git-checkpoint max 10
we ext config git-checkpoint --unset auto


The same operations exist in the TUI as /ext config git-checkpoint auto true
and /ext config git-checkpoint max 10.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, exec: [git] permission,     |
|               | auto/max config schema, checkpoint command, agent_settled    |
|               | hook                                                         |
| main.lua      | Lua entry point: register(), invoke(), event(), shutdown()   |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest is deny-by-default and requests a single capability:

- exec: [git] - the only executable the extension may run, always with an
  explicit argv list, never through a shell;
- no filesystem, network, storage, session-state, secret, log, model or agent
  permission: the extension writes nothing except what git itself writes in
  the repository, and it does not log at all (there is no log permission, so
  no git output reaches log files).

Every argument that reaches git is either a constant of this file, a
hexadecimal id that passed validation, a full 40-character hash read back from
git, a reflog selector formatted by git, or a timestamp produced by
we.time.unix_ms. User text is never concatenated into a command line.
git runs with the sanitized environment of we.exec.capture plus the
LANG/LC_ALL locale pinned to C, which keeps diagnostics in English and
stable. Diagnostics quote at most one cleaned, length-capped output line, so a
long or multi-line git message cannot flood the result.

Limitations

- Only tracked changes are captured; untracked files are outside a stash
  commit created by git stash create.
- The capture environment is cleaned (HOME=/tmp), so the user's global
  ~/.gitconfig is not read: git stash create needs a commit identity from
  the repository configuration (or git's own system-level detection). When
  neither applies, git stash create fails with Author identity unknown,
  which the extension reports verbatim.
- A checkpoint is stored in refs/stash and is visible to the user in git
  stash list; git stash pop, git stash clear or a manual git stash drop
  of that entry removes it outside this extension. The extension does not
  check that a restored or dropped entry is still present at the same reflog
  index: a concurrent stash push between the list snapshot and the drop can
  make the selector point at another entry.
- restore requires a clean tracked working tree and uses --index, so a
  staged state that no longer applies cleanly fails with a git error instead
  of being merged automatically; resolve conflicts or reset the tree manually
  and restore again.
- Checkpoints are never pruned by age and are not pushed anywhere; trimming
  happens only after a create, so lowering max does not remove existing
  entries until the next checkpoint is created.
- list and show output is bounded (max lines and 4000 characters of
  stat output); a very large diff is truncated in the display, not in the
  repository.
- The extension exposes no tool, so the model cannot create, list, restore or
  drop checkpoints on its own; only the user command and the opt-in
  agent_settled hook act.
- A very large repository may exceed the Lua call timeout; the host then
  cancels the git process group and the call fails with a capture error.

Automated checks

Run the Lua unit tests and the documentation check from the repository root:


go run ./tools/luadoc extensions/git-checkpoint/
go run ./tools/luatest extensions/git-checkpoint
go run ./cmd/we ext lint extensions/git-checkpoint


The tests use in-memory we.exec, we.settings, we.time and we.ui stubs;
they never start git, touch a repository or write settings.

Types

GitExecResult

Result table returned by we.exec.capture.

- @field exit_code integer Exit status; -1 for a signal or a local timeout.
- @field stdout string Captured standard output, possibly truncated.
- @field stderr string Captured standard error, possibly truncated.

CheckpointEntry

One checkpoint entry found in the git stash list.

- @field sha string Full hash of the stash commit created by git stash create.
- @field ref string Reflog selector like stash@{0} accepted by git stash drop.
- @field ms integer|nil Unix milliseconds parsed from the reflog label; nil when unreadable.

GitCheckpointCommand

git-checkpoint command registration descriptor.

- @field name string Slash command name without the slash.
- @field description string Short command description shown in help.

GitCheckpointRegistration

Host bindings returned by register().

- @field tools table[] Empty list; the extension registers no tools.
- @field commands GitCheckpointCommand[] Registered commands.
- @field hooks string[] Lifecycle hook names that call event().

Constants and variables

local GIT

Executable name passed to we.exec.capture (the only exec permission).

- @type string

local GIT_OPTIONS

Capture options: a stable English diagnostic locale for git messages.

- @type table<string, unknown>

local LABEL_PREFIX

Reflog message prefix that marks a stash entry as a checkpoint of this extension.

- @type string

local LIST_FORMAT

List format of git stash list: hash, reflog selector, reflog subject.

- @type string

local ID_CHARS

Number of hex characters shown and accepted as a short checkpoint id.

- @type integer

local MIN_ID_CHARS

Smallest accepted checkpoint id prefix.

- @type integer

local FULL_SHA_CHARS

Length in characters of a full hexadecimal git object hash.

- @type integer

local SETTING_AUTO

Setting key that enables the automatic checkpoint on agent_settled.

- @type string

local SETTING_MAX

Setting key that caps the number of kept checkpoints.

- @type string

local DEFAULT_MAX

Checkpoint limit used when the "max" setting is absent or unreadable.

- @type integer

local MIN_MAX

Smallest accepted checkpoint limit.

- @type integer

local MAX_MAX

Largest accepted checkpoint limit.

- @type integer

local MAX_EXCERPT_BYTES

Maximum bytes of git output quoted in one diagnostic line.

- @type integer

local MAX_SHOW_CHARS

Maximum characters of git output returned by /checkpoint show.

- @type integer

local USAGE

Command usage text shared by the help line and unknown-action errors.

- @type string

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local cut_utf8_bytes(text, limit)

Cut valid UTF-8 text to at most a byte limit without splitting a character.

- @param text string Valid UTF-8 text.
- @param limit integer Maximum number of bytes to keep.
- @return string Text of at most limit bytes without a broken sequence.

local excerpt(raw)

Clip text to one bounded line: control bytes become spaces, length is capped.

- @param raw unknown Text to clean; non-strings become an empty string.
- @return string Trimmed single-line excerpt.

local first_line(raw)

Return the first non-blank line of git output, cleaned and clipped.

- @param raw unknown Captured output; non-strings produce an empty string.
- @return string Bounded one-line excerpt or an empty string.

local char_count(text)

Count UTF-8 characters by skipping continuation bytes.

- @param text string Text to measure.
- @return integer Number of code points in the text.

local cut_chars(text, limit)

Keep at most limit UTF-8 characters of a text without splitting a character.

- @param text string Text to cut.
- @param limit integer Maximum number of characters to keep.
- @return string Text with at most limit characters.

local utc_text(ms)

Format unix milliseconds as a UTC timestamp.

- @param ms integer Unix time in milliseconds.
- @return string Timestamp like "2026-12-23 12:00:00 UTC".

local time_label(ms)

Describe the label timestamp of a checkpoint for list and show output.

- @param ms integer|nil Unix milliseconds parsed from the reflog label.
- @return string UTC timestamp or "unknown time" when the label carried no time.

local now_ms()

Read the host clock in unix milliseconds; 0 when we.time is unavailable.

- @return integer Unix time in milliseconds.

local read_setting(name, fallback, kind)

Read one typed extension setting, falling back to a default value.
Missing settings API, host errors and values of another type yield the default.

- @param name string Setting key declared in the manifest config schema.
- @param fallback unknown Value returned when the host has no usable value.
- @param kind string Expected Lua type name of the setting value.
- @return unknown Setting value of the expected type or the fallback.

local auto_enabled()

Report whether the automatic checkpoint on agent_settled is enabled.

- @return boolean True only when the boolean "auto" setting is true.

local max_checkpoints()

Return the configured checkpoint limit clamped to the allowed range.

- @return integer Number of checkpoints kept after a create.

local run_git(argv)

Run one git subcommand through we.exec.capture without a shell.
Non-zero exit codes are returned as results, not raised as Lua errors.

- @param argv string[] Dense list of git arguments after the executable.
- @return GitExecResult Capture result with exit_code, stdout and stderr.

local failure_text(result)

Describe a failed git call in one compact line with code and output.

- @param result GitExecResult Capture result of the failed call.
- @return string Text carrying the exit code and the first output line.

local status_entries(tracked_only)

Read the working tree status with git status --porcelain.
A non-zero exit (no repository, unreadable index, missing git) raises an error.

- @param tracked_only boolean When true, untracked files are ignored.
- @return string Trimmed porcelain listing; an empty string means no changes.

local entry_count(listing)

Count the changed paths listed by git status --porcelain.

- @param listing string Trimmed porcelain listing.
- @return integer Number of non-empty listing lines.

local only_untracked(listing)

Report whether a status listing contains untracked paths only.

- @param listing string Non-empty trimmed porcelain listing.
- @return boolean True when every listed path is untracked.

local is_full_sha(text)

Report whether a text is a full hexadecimal git object hash.

- @param text string Candidate hash from git stash create.
- @return boolean True for exactly 40 lowercase hexadecimal characters.

local ref_index(ref)

Extract the numeric position of a stash reflog selector.

- @param ref string Reflog selector like stash@{2}.
- @return integer Stash index or 0 when the selector carries no number.

local list_checkpoints()

List the checkpoint entries of the stash list, newest first.

- @return CheckpointEntry[] Checkpoints ordered like git stash list.

local normalize_id(raw)

Validate a checkpoint id argument: a lowercase hex prefix of a stash commit.

- @param raw unknown Argument supplied to show, restore or drop.
- @return string Lowercase hexadecimal id ready for prefix matching.

local resolve_checkpoint(raw)

Resolve a user supplied id to exactly one checkpoint entry.

- @param raw unknown Checkpoint id prefix supplied by the user.
- @return CheckpointEntry Matching checkpoint entry.

local drop_entry(entry)

Drop one checkpoint entry from the stash list by its reflog selector.

- @param entry CheckpointEntry Entry taken from a previous stash list snapshot.

local trim_checkpoints(limit)

Drop the oldest checkpoints beyond the configured limit; failures are ignored.
Entries are dropped from the highest stash index down so the remaining
selectors of the snapshot stay valid.

- @param limit integer Maximum number of checkpoints to keep.
- @return integer Number of checkpoint entries dropped.

local create_checkpoint()

Snapshot the tracked working tree changes into a labelled stash entry.
git stash create makes a commit object without touching the index, the
history, the stash list or the working tree; git stash store adds the
reflog label that makes the snapshot addressable and visible in git stash
list. Older checkpoints beyond the "max" setting are trimmed afterwards.

- @return string Result line: created id, or the reason nothing was saved.
- @return boolean True when a checkpoint was created.

local list_text()

Format the checkpoint list shown by /checkpoint list.

- @return string Up to "max" newest checkpoints, one per line.

local show_text(raw)

Format the stat summary of one checkpoint without touching the tree.

- @param raw unknown Checkpoint id prefix supplied by the user.
- @return string Header line with the label time and the git stat output.

local restore_text(raw)

Apply one checkpoint to a clean working tree without dropping it.
The command refuses a dirty tree instead of overwriting uncommitted work
and never runs git reset, checkout or stash pop.

- @param raw unknown Checkpoint id prefix supplied by the user.
- @return string Confirmation line reporting that the checkpoint was kept.

local drop_text(raw)

Delete one we-checkpoint entry; stash entries of other tools are rejected.

- @param raw unknown Checkpoint id prefix supplied by the user.
- @return string Confirmation line with the dropped id.

local status_text()

Describe the checkpoint state of the workspace.

- @return string One line with the checkpoint count, the limit, the auto flag and changed paths.

local checkpoint_command(args)

Execute /checkpoint with its action argument.

- @param args table|nil Command payload with the args string list from the host.
- @return string Command output shown to the user.

local notify(text)

Show a short TUI notice; UI-less runs skip it silently.

- @param text string Notice text.

local auto_checkpoint()

Create a checkpoint from the agent_settled hook while "auto" is true.
Every failure (missing git, no repository, bad setting, sandbox error, a
failed git call) is swallowed: the hook must never break the agent run.

register()

Register the /checkpoint command and the agent_settled hook.

- @return GitCheckpointRegistration Host bindings for the command and the hook.

invoke(name, args)

Dispatch command invocations from the host.

- @param name string Host invocation name (command:checkpoint).
- @param args table|nil Arguments supplied by the host.
- @return string Command output or an unknown-invocation notice.

event(name, payload)

Handle lifecycle events; agent_settled runs the optional automatic checkpoint.

- @param name string Lifecycle hook name.
- @param payload unknown Host event data, unused by this extension.

shutdown()

Release extension resources (none held).
