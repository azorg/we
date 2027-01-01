Git commit for the agent workspace

The git-commit extension turns finished agent work into a git commit. The
user runs /git-commit [message] to stage the whole working tree and commit
it, and the extension can repeat the same step automatically after the agent
settles (agent_settled hook) when the auto setting is true. Every git
call goes through we.exec.capture with an explicit argv list, so no shell is
involved and only the git executable is requested in the manifest.

Usage

- /git-commit - commit with the message setting (default
  chore: agent changes);
- /git-commit fix: drop stale cache - join the words of the argument into
  one message and commit with it.

The command validates the message first: it must be non-empty, a single line
without control characters and at most 200 characters. Then it runs
git status --porcelain, and

- a non-zero exit code (outside a repository, an unreadable index, no git
  in PATH, a sandbox denial) is reported as an error with the exit code and
  the first output line;
- an empty listing reports nothing to commit and stops without staging;
- otherwise git add -A, git commit -m <message> and, best effort,
  git rev-parse --short HEAD run in order, and the command returns a compact
  line: committed <hash> (<N> files): <message> (the hash is omitted when
  git cannot report it).

The agent_settled hook does the same work only while the boolean auto
setting is true. Errors of any kind (no repository, missing git, denied
execution, an invalid message setting, a failing commit) are swallowed so an
auto-commit problem never breaks the agent run, and a successful auto-commit
emits a short TUI notice (skipped without a UI). auto is false by default,
so the hook is inert until the user opts in.

Settings live in the manifest config schema and are read through
we.settings.get (read-only: the extension has no settings-write
permission):


we ext config git-commit auto true
we ext config git-commit message "chore: agent changes"
we ext config git-commit --unset message


The same operations exist in the TUI as /ext config git-commit auto true and
/ext config git-commit message "...".

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, exec: [git] permission,     |
|               | auto/message config schema, git-commit command,              |
|               | agent_settled hook                                           |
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
  permission: the extension writes nothing except what git itself writes in the
  repository, and it does not log at all (there is no log permission, so no
  git output reaches log files).

git runs with the sanitized environment of we.exec.capture plus the
LANG/LC_ALL locale pinned to C, which keeps diagnostics in English and
stable. Diagnostics quote at most one cleaned, length-capped output line, so a
long or multi-line git message cannot flood the result; the message itself is
validated before it reaches argv.

Limitations

- The capture environment is cleaned (HOME=/tmp), so the user's global
  ~/.gitconfig is not read: the commit identity comes from the repository
  configuration or from git's own system-level detection (git prints a notice
  about it on stderr), and when neither applies git commit fails with
  Author identity unknown, which the extension reports verbatim.
- git add -A stages every change, including untracked files; ignored paths
  stay ignored, but there is no way to select individual paths, amend a commit,
  sign it or push it. Pushing is out of scope (D-07 keeps pushes manual).
- The commit message is a single line: multi-line bodies and trailers are
  rejected by validation.
- The extension exposes no tool, so the model cannot commit on its own; only
  the user command and the opt-in agent_settled hook trigger commits.
- The agent_settled hook is best effort: a failed auto-commit is silent, and
  a stale index or a commit hook that rejects the commit leaves the worktree
  uncommitted until the user runs /git-commit again.
- A very large repository may exceed the Lua call timeout; the host then
  cancels the git process group and the call fails with a capture error.
- The extension does not read we.time: the result carries no timestamps, and
  there is no debounce beyond the auto setting itself.

Automated checks

Run the Lua unit tests and the documentation check from the repository root:


go run ./tools/luadoc extensions/git-commit/
go run ./tools/luatest extensions/git-commit
make lua-check


The tests use in-memory we.exec, we.settings, we.time and we.ui stubs;
they never start git, touch a repository or write settings.

Types

GitExecResult

Result table returned by we.exec.capture.

- @field exit_code integer Exit status; -1 for a signal or a local timeout.
- @field stdout string Captured standard output, possibly truncated.
- @field stderr string Captured standard error, possibly truncated.

GitCommitCommand

git-commit command registration descriptor.

- @field name string Slash command name without the slash.
- @field description string Short command description shown in help.

GitCommitRegistration

Host bindings returned by register().

- @field tools table[] Empty list; the extension registers no tools.
- @field commands GitCommitCommand[] Registered commands.
- @field hooks string[] Lifecycle hook names that call event().

Constants and variables

local GIT

Executable name passed to we.exec.capture (the only exec permission).

- @type string

local GIT_OPTIONS

Capture options: a stable English diagnostic locale for git messages.

- @type table<string, unknown>

local DEFAULT_MESSAGE

Commit message used when the "message" setting is absent or unreadable.

- @type string

local SETTING_AUTO

Setting key that enables the automatic commit on agent_settled.

- @type string

local SETTING_MESSAGE

Setting key that holds the default commit message.

- @type string

local MAX_MESSAGE_CHARS

Maximum number of characters (code points) in one commit message.

- @type integer

local MAX_EXCERPT_BYTES

Maximum bytes of git output quoted in one diagnostic line.

- @type integer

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

local text_chars(text)

Count UTF-8 characters by skipping continuation bytes.

- @param text string Text to measure.
- @return integer Number of code points in the text.

local validate_message(raw)

Validate a commit message: non-empty, single line, within the size limit.

- @param raw string Candidate message text.
- @return string Trimmed message ready for git commit -m.

local read_setting(name, fallback, kind)

Read one typed extension setting, falling back to a default value.
Missing settings API, host errors and values of another type yield the default.

- @param name string Setting key declared in the manifest config schema.
- @param fallback unknown Value returned when the host has no usable value.
- @param kind string Expected Lua type name of the setting value.
- @return unknown Setting value of the expected type or the fallback.

local auto_enabled()

Report whether the automatic commit on agent_settled is enabled.

- @return boolean True only when the boolean "auto" setting is true.

local default_message()

Return the configured default commit message, without validating it.

- @return string Raw message text from the "message" setting or the built-in default.

local run_git(argv)

Run one git subcommand through we.exec.capture without a shell.
Non-zero exit codes are returned as results, not raised as Lua errors.

- @param argv string[] Dense list of git arguments after the executable.
- @return GitExecResult Capture result with exit_code, stdout and stderr.

local failure_text(result)

Describe a failed git call in one compact line with code and output.

- @param result GitExecResult Capture result of the failed call.
- @return string Text carrying the exit code and the first output line.

local changed_entries()

Read the pending changes of the working tree with git status --porcelain.
A non-zero git status raises a Lua error; outside a repository this is
reported instead of looking like a clean tree.

- @return string Trimmed porcelain listing; an empty string means a clean tree.

local entry_count(listing)

Count the changed paths listed by git status --porcelain.

- @param listing string Trimmed porcelain listing.
- @return integer Number of non-empty listing lines.

local head_hash()

Read the short commit hash of HEAD, best effort after a successful commit.

- @return string Short hash or an empty string when git cannot report it.

local commit_changes(message, listing)

Stage the whole tree and commit it with one compact result line.

- @param message string Validated single-line commit message.
- @param listing string Non-empty porcelain listing of the pending changes.
- @return string Text with the short hash, the changed file count and the message.

local command_message(args)

Resolve the commit message of a command call: argument text or the setting.

- @param args table|nil Command payload with the args string list from the host.
- @return string Validated single-line commit message.

local git_commit_command(args)

Execute /git-commit: validate the message, check the tree and commit it.

- @param args table|nil Command payload with the args string list from the host.
- @return string Compact commit result or "nothing to commit" for a clean tree.

local notify(text)

Show a short TUI notice; UI-less runs skip it silently.

- @param text string Notice text.

local auto_commit()

Commit pending changes from the agent_settled hook while "auto" is true.
Every failure (missing git, no repository, bad setting, sandbox error) is
swallowed: the hook must never break the agent run.

register()

Register the /git-commit command and the agent_settled hook.

- @return GitCommitRegistration Host bindings for the command and the hook.

invoke(name, args)

Dispatch command invocations from the host.

- @param name string Host invocation name (command:git-commit).
- @param args table|nil Arguments supplied by the host.
- @return string Command output or an unknown-invocation notice.

event(name, payload)

Handle lifecycle events; agent_settled runs the optional automatic commit.

- @param name string Lifecycle hook name.
- @param payload unknown Host event data, unused by this extension.

shutdown()

Release extension resources (none held).
