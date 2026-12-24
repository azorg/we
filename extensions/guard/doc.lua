-- File: "doc.lua"

--[[
# Guard tool calls

The `guard` extension is a permission gate implemented as a synchronous
`tool_call_before` filter. It blocks writes and edits to sensitive paths and
blocks `bash` commands with explicit destructive patterns. The decision is
deterministic and fail-closed: sensitive names are normalized before matching,
a missing or invalid `write`/`edit` resource is blocked, and the filter only
returns `pass` or `block` (`ask` is never used).

## Usage

The filter runs on every tool call after the host masks the call metadata.
`write` and `edit` calls are classified by `call.resource` (the path);
`bash` calls are classified by `call.resource` (the trimmed command string
from `command` in the tool input). All other tools pass through unchanged.

The user command inspects the same rules without modifying any files:

- `/guard` or `/guard status` - list the active rules and fail-closed policy;
- `/guard check <path>` - show whether a `write`/`edit` path is blocked;
- `/guard command <command>` - show whether a bash command is blocked;
- `/guard <path|command>` - classify the argument as a path or a command.

Examples:

```text
/guard status
/guard check config/.env
/guard check .env.example
/guard command git push --force origin main
```

## Rules

Path normalization for `write`/`edit` replaces backslashes with slashes,
drops empty and `.` segments, resolves `..` against preceding segments, and
lowercases all segments before matching. The following basenames and path
patterns are blocked:

- `.env` and `.env.*`, except the exact names `.env.example` and `.env.sample`;
- `*.pem`, `*.key`, `*.p12`, `*.pfx`, `id_rsa`, `id_ed25519`;
- `credentials*` and `secrets*` (case-insensitive basename prefix);
- `.git/config` and any file under `.git/hooks/` at any depth.

A missing, non-string or empty `write`/`edit` resource is blocked
fail-closed. Ordinary paths such as `note.txt`, `src/main.go` or
`docs/config.yaml` pass.

For `bash`, the resource is the command string, so the filter tokenizes it
into simple commands (whitespace and shell separators outside quotes split
tokens; quoted text remains one token) and blocks only explicit patterns:

- recursive forced `rm` (`-rf`, `-fr`, `-r -f`, `--recursive --force`)
  against the root `/`, the home tree `~`/`~/...`, or the parent tree
  `..`/`../...`;
- `git push` with `--force` or a short flag containing `-f` when the same
  command explicitly names `main` or `develop` as a branch/refspec token.

`--force-with-lease` is not treated as `--force`. A missing, empty or
non-string `bash` resource passes, and ordinary commands such as `ls -la`,
`rm -rf build`, `git status` or `git push origin main` pass.

## Files

| File | Purpose |
|---|---|
| `manifest.yaml` | Extension manifest: `lua` runtime, no permissions, `guard` command, `tool_call_before` hook |
| `main.lua` | Lua entry point: `tool_call_before()`, `register()`, `invoke()`, `shutdown()` |
| `doc.lua` | This overview |
| `main_test.lua` | Lua unit tests run by `luatest` |
| `README.txt` | Generated plain-text documentation (do not edit) |
| `README.md` | Generated Markdown documentation (do not edit) |

## Permissions and security

The manifest requests no permissions (`permissions: {}`): no filesystem,
network, process, model, secrets, storage or session-state access. The
extension cannot read or write files, including during `/guard`. The filter
receives only copies of the call id, tool name and host-masked resource; it
does not see tool input arguments, working directory, environment or the
current git branch. A filter error would fail closed in the host, and this
implementation avoids raising errors on malformed call tables.

## Limitations

- This is a policy filter, not a sandbox and not a replacement for the
  host's permission policy or OS-level isolation. It only runs on tool calls
  made through the agent loop; commands typed by the user in a shell, code
  executed by other tools, or operations inside scripts are not covered.
- Only `write`, `edit` and `bash` are inspected. `read`, `grep`, `find`,
  `ls`, `idx`, web tools, subagents and MCP tools always pass; bash
  redirections (`> .env`) are not path-classified.
- The host applies redaction masking before calling the filter. Workspace
  relative paths are preserved, but absolute, root or home paths can be
  replaced by shape-preserving surrogate paths whose basenames no longer
  match the original name; name-based rules cannot match a masked basename.
  Missing or invalid resources are still blocked fail-closed, but a masked
  sensitive path may look like an ordinary path.
- Bash matching is a deterministic token heuristic for simple commands. It
  does not expand variables, aliases, globs, `$HOME`, command substitution,
  or scripts, and it does not inspect nested shells (`bash -c "..."`),
  `xargs`, pipes feeding a shell, or encoded payloads.
- `rm` detection requires both recursive and force flags and only guards the
  explicit roots `/`, `~` and `..`; paths such as `/tmp/foo`, `./build` or
  variable targets pass. Other destructive commands (`dd`, `mkfs`,
  `git reset --hard`, `chmod`, `truncate`, `find -delete`, etc.) are not
  classified.
- `git push --force` is blocked only when `main` or `develop` appears
  explicitly in the command. The filter does not know the current branch,
  so `git push --force` without an explicit branch and force pushes to other
  branches pass; remote names or refspecs that obscure the branch are not
  fully parsed.
- Rules are fixed in the extension; there is no configuration or runtime
  rule editing. `/guard` reports decisions but cannot change them.

## Automated checks

Run the Lua unit tests and documentation generation from the repository
root:

```sh
go run ./tools/luatest extensions/guard
go run ./tools/luadoc extensions/guard/
```

The unit tests exercise the filter and command with in-memory values only;
they never touch the filesystem or network.
]]

-- EOF: "doc.lua"
