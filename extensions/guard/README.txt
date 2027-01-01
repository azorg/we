Guard tool calls

The guard extension is a permission gate implemented as a synchronous
tool_call_before filter. It blocks writes and edits to sensitive paths and
blocks bash commands with explicit destructive patterns. The decision is
deterministic and fail-closed: sensitive names are normalized before matching,
a missing or invalid write/edit resource is blocked, and the filter only
returns pass or block (ask is never used).

Usage

The filter runs on every tool call after the host masks the call metadata.
write and edit calls are classified by call.resource (the path);
bash calls are classified by call.resource (the trimmed command string
from command in the tool input). All other tools pass through unchanged.

The user command inspects the same rules without modifying any files:

- /guard or /guard status - list the active rules and fail-closed policy;
- /guard check <path> - show whether a write/edit path is blocked;
- /guard command <command> - show whether a bash command is blocked;
- /guard <path|command> - classify the argument as a path or a command.

Examples:


/guard status
/guard check config/.env
/guard check .env.example
/guard command git push --force origin main


Rules

Path normalization for write/edit replaces backslashes with slashes,
drops empty and . segments, resolves .. against preceding segments, and
lowercases all segments before matching. The following basenames and path
patterns are blocked:

- .env and .env.*, except the exact names .env.example and .env.sample;
- *.pem, *.key, *.p12, *.pfx, id_rsa, id_ed25519;
- credentials* and secrets* (case-insensitive basename prefix);
- .git/config and any file under .git/hooks/ at any depth.

A missing, non-string or empty write/edit resource is blocked
fail-closed. Ordinary paths such as note.txt, src/main.go or
docs/config.yaml pass.

For bash, the resource is the command string, so the filter tokenizes it
into simple commands (whitespace and shell separators outside quotes split
tokens; quoted text remains one token) and blocks only explicit patterns:

- recursive forced rm (-rf, -fr, -r -f, --recursive --force)
  against the root /, the home tree ~/~/..., or the parent tree
  ../../...;
- git push with --force or a short flag containing -f when the same
  command explicitly names main or develop as a branch/refspec token.

--force-with-lease is not treated as --force. A missing, empty or
non-string bash resource passes, and ordinary commands such as ls -la,
rm -rf build, git status or git push origin main pass.

Files

+---------------+--------------------------------------------------------------+
| File          | Purpose                                                      |
+---------------+--------------------------------------------------------------+
| manifest.yaml | Extension manifest: lua runtime, no permissions, guard       |
|               | command, tool_call_before hook                               |
| main.lua      | Lua entry point: tool_call_before(), register(), invoke(),   |
|               | shutdown()                                                   |
| doc.lua       | This overview                                                |
| main_test.lua | Lua unit tests run by luatest                                |
| README.txt    | Generated plain-text documentation (do not edit)             |
| README.md     | Generated Markdown documentation (do not edit)               |
+---------------+--------------------------------------------------------------+

Permissions and security

The manifest requests no permissions (permissions: {}): no filesystem,
network, process, model, secrets, storage or session-state access. The
extension cannot read or write files, including during /guard. The filter
receives only copies of the call id, tool name and host-masked resource; it
does not see tool input arguments, working directory, environment or the
current git branch. A filter error would fail closed in the host, and this
implementation avoids raising errors on malformed call tables.

Limitations

- This is a policy filter, not a sandbox and not a replacement for the
  host's permission policy or OS-level isolation. It only runs on tool calls
  made through the agent loop; commands typed by the user in a shell, code
  executed by other tools, or operations inside scripts are not covered.
- Only write, edit and bash are inspected. read, grep, find,
  ls, idx, web tools, subagents and MCP tools always pass; bash
  redirections (> .env) are not path-classified.
- The host applies redaction masking before calling the filter. Workspace
  relative paths are preserved, but absolute, root or home paths can be
  replaced by shape-preserving surrogate paths whose basenames no longer
  match the original name; name-based rules cannot match a masked basename.
  Missing or invalid resources are still blocked fail-closed, but a masked
  sensitive path may look like an ordinary path.
- Bash matching is a deterministic token heuristic for simple commands. It
  does not expand variables, aliases, globs, $HOME, command substitution,
  or scripts, and it does not inspect nested shells (bash -c "..."),
  xargs, pipes feeding a shell, or encoded payloads.
- rm detection requires both recursive and force flags and only guards the
  explicit roots /, ~ and ..; paths such as /tmp/foo, ./build or
  variable targets pass. Other destructive commands (dd, mkfs,
  git reset --hard, chmod, truncate, find -delete, etc.) are not
  classified.
- git push --force is blocked only when main or develop appears
  explicitly in the command. The filter does not know the current branch,
  so git push --force without an explicit branch and force pushes to other
  branches pass; remote names or refspecs that obscure the branch are not
  fully parsed.
- Rules are fixed in the extension; there is no configuration or runtime
  rule editing. /guard reports decisions but cannot change them.

Automated checks

Run the Lua unit tests and documentation generation from the repository
root:


go run ./tools/luatest extensions/guard
go run ./tools/luadoc extensions/guard/


The unit tests exercise the filter and command with in-memory values only;
they never touch the filesystem or network.

Functions and methods

local trim_text(raw)

Trim leading and trailing ASCII whitespace from a value.

- @param raw unknown Value to trim; non-strings become an empty string.
- @return string Trimmed text or an empty string.

local has_prefix(value, prefix)

Check whether a string starts with a prefix.

- @param value string String to inspect.
- @param prefix string Prefix to look for.
- @return boolean True when value starts with prefix.

local has_suffix(value, suffix)

Check whether a string ends with a suffix.

- @param value string String to inspect.
- @param suffix string Suffix to look for.
- @return boolean True when value ends with suffix.

local normalize_path(raw)

Normalize a path for matching: backslashes become slashes, empty and "."
segments are dropped, ".." pops the previous segment, and segments are
lowercased for case-insensitive name rules.

- @param raw unknown Path text to normalize.
- @return string|nil Normalized slash-separated path, or nil for invalid input.
- @return string[] Lowercase path segments of the normalized path.

local classify_path(raw)

Classify a write/edit resource path against the guarded rules. Missing or
invalid input is blocked fail-closed.

- @param raw unknown Resource string of a write/edit tool call.
- @return boolean blocked True when the path must be blocked.
- @return string reason Deterministic reason text or an empty string.
- @return string normalized Normalized path or an empty string.

local parse_commands(command)

Split a shell command into simple commands of lowercase tokens. Whitespace
and shell separators end a token/command outside quotes; quoted text stays
inside one token so quoted patterns are not treated as executable words.

- @param command string Command text to split.
- @return string[][] List of token arrays, one per simple command.

local dangerous_rm_target(token)

Check whether an rm target is one of the guarded destructive roots: the
filesystem root, the home tree or the parent tree.

- @param token string Lowercase target token.
- @return boolean True when the target is a guarded destructive root.

local rm_force_reason(tokens)

Detect a recursive forced rm against a guarded destructive root in one
simple command.

- @param tokens string[] Lowercase tokens of one simple command.
- @return string|nil Reason text when a dangerous rm is found, or nil.

local mentions_branch(token, branch)

Check whether a token mentions a branch name as an exact name, a slash
suffix (refs/heads/main), a colon suffix (HEAD:main) or a plus refspec.

- @param token string Lowercase command token.
- @param branch string Branch name to look for.
- @return boolean True when the token names the branch.

local git_push_force_reason(tokens)

Detect an explicit forced git push naming main or develop in one simple
command. Force flags are --force and short clusters containing -f;
--force-with-lease is intentionally not treated as --force.

- @param tokens string[] Lowercase tokens of one simple command.
- @return string|nil Reason text when a forced push to main/develop is found.

local classify_bash(raw)

Classify a bash command resource against the explicit destructive
patterns. Empty or missing resources pass because bash is not fail-closed.

- @param raw unknown Resource string of a bash tool call.
- @return boolean blocked True when the command must be blocked.
- @return string reason Deterministic reason text or an empty string.

local format_status()

Build the /guard status text listing the active rules.

- @return string Deterministic rule summary.

local format_path_check(raw)

Render the /guard check result for one path.

- @param raw string Path text to classify.
- @return string Human-readable decision text.

local join_args(argv, first)

Join command arguments from an index into one space-separated string.

- @param argv string[] Command argument array.
- @param first integer First index to include.
- @return string Trimmed joined text or an empty string.

local guard_command(args)

Execute the /guard command without modifying any files.

- @param args table|nil Command payload with args string[] from the host.
- @return string Command output shown to the user.

tool_call_before(call)

Synchronous tool filter: block sensitive write/edit paths and dangerous
bash commands. Returns only pass or block; ask is never used.

- @param call table|nil Tool call copy with id, tool and masked resource; no input.
- @return table Decision table with the single action field.

register()

Register the /guard command and declare the tool filter hook.

- @return table Host bindings with tools, commands and hooks.

invoke(name, args)

Dispatch command invocations from the host.

- @param name string Host invocation name (command:guard).
- @param args table|nil Arguments supplied by the host.
- @return string Command output text.

shutdown()

Release extension resources (none held).
