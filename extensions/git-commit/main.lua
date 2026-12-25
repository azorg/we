-- File: "main.lua"

-- Git commit extension: /git-commit stages the whole working tree of the
-- workspace and commits it with a validated single-line message; the optional
-- agent_settled hook repeats the same step automatically while the "auto"
-- setting is true. Only git is executed, never through a shell, and every
-- call goes through we.exec.capture with an explicit argv list.
-- Permissions: exec [git].

---Executable name passed to we.exec.capture (the only exec permission).
---@type string
local GIT = "git"

---Capture options: a stable English diagnostic locale for git messages.
---@type table<string, unknown>
local GIT_OPTIONS = {env = {LC_ALL = "C", LANG = "C"}}

---Commit message used when the "message" setting is absent or unreadable.
---@type string
local DEFAULT_MESSAGE = "chore: agent changes"

---Setting key that enables the automatic commit on agent_settled.
---@type string
local SETTING_AUTO = "auto"

---Setting key that holds the default commit message.
---@type string
local SETTING_MESSAGE = "message"

---Maximum number of characters (code points) in one commit message.
---@type integer
local MAX_MESSAGE_CHARS = 200

---Maximum bytes of git output quoted in one diagnostic line.
---@type integer
local MAX_EXCERPT_BYTES = 200

---Result table returned by we.exec.capture.
---@class GitExecResult
---@field exit_code integer Exit status; -1 for a signal or a local timeout.
---@field stdout string Captured standard output, possibly truncated.
---@field stderr string Captured standard error, possibly truncated.

---git-commit command registration descriptor.
---@class GitCommitCommand
---@field name string Slash command name without the slash.
---@field description string Short command description shown in help.

---Host bindings returned by register().
---@class GitCommitRegistration
---@field tools table[] Empty list; the extension registers no tools.
---@field commands GitCommitCommand[] Registered commands.
---@field hooks string[] Lifecycle hook names that call event().

---Trim leading and trailing ASCII whitespace from a value.
---@param raw unknown Value to trim; non-strings become an empty string.
---@return string Trimmed text or an empty string.
local function trim_text(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local s = string.gsub(raw, "^%s+", "")
  s = string.gsub(s, "%s+$", "")
  return s
end

---Cut valid UTF-8 text to at most a byte limit without splitting a character.
---@param text string Valid UTF-8 text.
---@param limit integer Maximum number of bytes to keep.
---@return string Text of at most limit bytes without a broken sequence.
local function cut_utf8_bytes(text, limit)
  if limit <= 0 then
    return ""
  end
  if #text <= limit then
    return text
  end
  local cut = limit
  while cut > 0 do
    local byte = string.byte(text, cut + 1)
    if byte == nil or byte < 0x80 or byte > 0xBF then
      break
    end
    cut = cut - 1
  end
  return string.sub(text, 1, cut)
end

---Clip text to one bounded line: control bytes become spaces, length is capped.
---@param raw unknown Text to clean; non-strings become an empty string.
---@return string Trimmed single-line excerpt.
local function excerpt(raw)
  if type(raw) ~= "string" then
    return ""
  end
  local head = cut_utf8_bytes(raw, MAX_EXCERPT_BYTES)
  local cleaned = string.gsub(head, "%c", " ")
  return trim_text(cleaned)
end

---Return the first non-blank line of git output, cleaned and clipped.
---@param raw unknown Captured output; non-strings produce an empty string.
---@return string Bounded one-line excerpt or an empty string.
local function first_line(raw)
  if type(raw) ~= "string" then
    return ""
  end
  for line in string.gmatch(raw, "[^\n]+") do
    local text = excerpt(line)
    if text ~= "" then
      return text
    end
  end
  return ""
end

---Count UTF-8 characters by skipping continuation bytes.
---@param text string Text to measure.
---@return integer Number of code points in the text.
local function text_chars(text)
  local count = 0
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 0x80 or byte > 0xBF then
      count = count + 1
    end
  end
  return count
end

---Validate a commit message: non-empty, single line, within the size limit.
---@param raw string Candidate message text.
---@return string Trimmed message ready for git commit -m.
local function validate_message(raw)
  local text = trim_text(raw)
  if text == "" then
    error("git-commit: message is required; pass a message or set the \"message\" setting")
  end
  if string.find(text, "%c") ~= nil then
    error("git-commit: message must be a single line without control characters")
  end
  if text_chars(text) > MAX_MESSAGE_CHARS then
    error(string.format("git-commit: message exceeds %d characters", MAX_MESSAGE_CHARS))
  end
  return text
end

---Read one typed extension setting, falling back to a default value.
---Missing settings API, host errors and values of another type yield the default.
---@param name string Setting key declared in the manifest config schema.
---@param fallback unknown Value returned when the host has no usable value.
---@param kind string Expected Lua type name of the setting value.
---@return unknown Setting value of the expected type or the fallback.
local function read_setting(name, fallback, kind)
  if type(we) ~= "table" or type(we.settings) ~= "table"
      or type(we.settings.get) ~= "function" then
    return fallback
  end
  local ok, value = pcall(we.settings.get, name)
  if not ok or type(value) ~= kind then
    return fallback
  end
  return value
end

---Report whether the automatic commit on agent_settled is enabled.
---@return boolean True only when the boolean "auto" setting is true.
local function auto_enabled()
  return read_setting(SETTING_AUTO, false, "boolean") == true
end

---Return the configured default commit message, without validating it.
---@return string Raw message text from the "message" setting or the built-in default.
local function default_message()
  return read_setting(SETTING_MESSAGE, DEFAULT_MESSAGE, "string")
end

---Run one git subcommand through we.exec.capture without a shell.
---Non-zero exit codes are returned as results, not raised as Lua errors.
---@param argv string[] Dense list of git arguments after the executable.
---@return GitExecResult Capture result with exit_code, stdout and stderr.
local function run_git(argv)
  if type(we) ~= "table" or type(we.exec) ~= "table"
      or type(we.exec.capture) ~= "function" then
    error("git-commit: exec.capture is unavailable")
  end
  local ok, result = pcall(we.exec.capture, GIT, argv, GIT_OPTIONS)
  if not ok then
    error("git-commit: cannot run git: " .. excerpt(tostring(result)))
  end
  if type(result) ~= "table" then
    error("git-commit: git returned no capture result")
  end
  return result
end

---Describe a failed git call in one compact line with code and output.
---@param result GitExecResult Capture result of the failed call.
---@return string Text carrying the exit code and the first output line.
local function failure_text(result)
  local code = result.exit_code
  if type(code) ~= "number" then
    code = -1
  end
  local detail = first_line(result.stderr)
  if detail == "" then
    detail = first_line(result.stdout)
  end
  if detail == "" then
    return string.format("exit %d", code)
  end
  return string.format("exit %d: %s", code, detail)
end

---Read the pending changes of the working tree with git status --porcelain.
---A non-zero git status raises a Lua error; outside a repository this is
---reported instead of looking like a clean tree.
---@return string Trimmed porcelain listing; an empty string means a clean tree.
local function changed_entries()
  local result = run_git({"status", "--porcelain"})
  if result.exit_code ~= 0 then
    error("git-commit: git status failed: " .. failure_text(result))
  end
  if type(result.stdout) ~= "string" then
    error("git-commit: git status returned no output")
  end
  return trim_text(result.stdout)
end

---Count the changed paths listed by git status --porcelain.
---@param listing string Trimmed porcelain listing.
---@return integer Number of non-empty listing lines.
local function entry_count(listing)
  local count = 0
  for line in string.gmatch(listing, "[^\n]+") do
    if trim_text(line) ~= "" then
      count = count + 1
    end
  end
  return count
end

---Read the short commit hash of HEAD, best effort after a successful commit.
---@return string Short hash or an empty string when git cannot report it.
local function head_hash()
  local result = run_git({"rev-parse", "--short", "HEAD"})
  if result.exit_code ~= 0 then
    return ""
  end
  local hash = trim_text(result.stdout)
  if string.find(hash, "%c") ~= nil or text_chars(hash) > 64 then
    return ""
  end
  return hash
end

---Stage the whole tree and commit it with one compact result line.
---@param message string Validated single-line commit message.
---@param listing string Non-empty porcelain listing of the pending changes.
---@return string Text with the short hash, the changed file count and the message.
local function commit_changes(message, listing)
  local add = run_git({"add", "-A"})
  if add.exit_code ~= 0 then
    error("git-commit: git add -A failed: " .. failure_text(add))
  end
  local commit = run_git({"commit", "-m", message})
  if commit.exit_code ~= 0 then
    error("git-commit: git commit failed: " .. failure_text(commit))
  end
  local count = entry_count(listing)
  local suffix = ""
  if count ~= 1 then
    suffix = "s"
  end
  local summary = string.format("%d file%s", count, suffix)
  local hash = head_hash()
  if hash == "" then
    return string.format("committed (%s): %s", summary, message)
  end
  return string.format("committed %s (%s): %s", hash, summary, message)
end

---Resolve the commit message of a command call: argument text or the setting.
---@param args table|nil Command payload with the args string list from the host.
---@return string Validated single-line commit message.
local function command_message(args)
  local words = {}
  if type(args) == "table" and type(args.args) == "table" then
    for index = 1, #args.args do
      words[#words + 1] = tostring(args.args[index])
    end
  end
  local text = trim_text(table.concat(words, " "))
  if text == "" then
    text = default_message()
  end
  return validate_message(text)
end

---Execute /git-commit: validate the message, check the tree and commit it.
---@param args table|nil Command payload with the args string list from the host.
---@return string Compact commit result or "nothing to commit" for a clean tree.
local function git_commit_command(args)
  local message = command_message(args)
  local listing = changed_entries()
  if listing == "" then
    return "nothing to commit"
  end
  return commit_changes(message, listing)
end

---Show a short TUI notice; UI-less runs skip it silently.
---@param text string Notice text.
local function notify(text)
  if type(we) ~= "table" or type(we.ui) ~= "table"
      or type(we.ui.notify) ~= "function" then
    return
  end
  pcall(we.ui.notify, text)
end

---Commit pending changes from the agent_settled hook while "auto" is true.
---Every failure (missing git, no repository, bad setting, sandbox error) is
---swallowed: the hook must never break the agent run.
local function auto_commit()
  if not auto_enabled() then
    return
  end
  local ok, result = pcall(function()
    local listing = changed_entries()
    if listing == "" then
      return nil
    end
    return commit_changes(validate_message(default_message()), listing)
  end)
  if ok and type(result) == "string" then
    notify(result)
  end
end

---Register the /git-commit command and the agent_settled hook.
---@return GitCommitRegistration Host bindings for the command and the hook.
function register()
  return {
    tools = {},
    commands = {{
      name = "git-commit",
      description = "Commit all workspace changes: /git-commit [message]",
    }},
    hooks = {"agent_settled"},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:git-commit).
---@param args table|nil Arguments supplied by the host.
---@return string Command output or an unknown-invocation notice.
function invoke(name, args)
  if name == "command:git-commit" then
    return git_commit_command(args)
  end
  return "git-commit: unknown invocation " .. tostring(name)
end

---Handle lifecycle events; agent_settled runs the optional automatic commit.
---@param name string Lifecycle hook name.
---@param payload unknown Host event data, unused by this extension.
function event(name, payload)
  local _ = payload
  if name == "agent_settled" then
    auto_commit()
  end
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
