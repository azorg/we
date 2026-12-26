-- File: "main.lua"

-- Working tree checkpoint extension: /checkpoint create snapshots the
-- uncommitted tracked state of the workspace into a git stash entry labelled
-- "we-checkpoint: <ms>" without touching the index, the history or the
-- working tree files; /checkpoint list|show|restore|drop|status manage those
-- entries and the optional agent_settled hook repeats the snapshot while the
-- "auto" setting is true. Only git is executed, never through a shell, and
-- every call goes through we.exec.capture with an explicit argv list.
-- Permissions: exec [git].

---Executable name passed to we.exec.capture (the only exec permission).
---@type string
local GIT = "git"

---Capture options: a stable English diagnostic locale for git messages.
---@type table<string, unknown>
local GIT_OPTIONS = {env = {LC_ALL = "C", LANG = "C"}}

---Reflog message prefix that marks a stash entry as a checkpoint of this extension.
---@type string
local LABEL_PREFIX = "we-checkpoint: "

---List format of git stash list: hash, reflog selector, reflog subject.
---@type string
local LIST_FORMAT = "%H%x09%gd%x09%gs"

---Number of hex characters shown and accepted as a short checkpoint id.
---@type integer
local ID_CHARS = 12

---Smallest accepted checkpoint id prefix.
---@type integer
local MIN_ID_CHARS = 4

---Length in characters of a full hexadecimal git object hash.
---@type integer
local FULL_SHA_CHARS = 40

---Setting key that enables the automatic checkpoint on agent_settled.
---@type string
local SETTING_AUTO = "auto"

---Setting key that caps the number of kept checkpoints.
---@type string
local SETTING_MAX = "max"

---Checkpoint limit used when the "max" setting is absent or unreadable.
---@type integer
local DEFAULT_MAX = 5

---Smallest accepted checkpoint limit.
---@type integer
local MIN_MAX = 1

---Largest accepted checkpoint limit.
---@type integer
local MAX_MAX = 50

---Maximum bytes of git output quoted in one diagnostic line.
---@type integer
local MAX_EXCERPT_BYTES = 200

---Maximum characters of git output returned by /checkpoint show.
---@type integer
local MAX_SHOW_CHARS = 4000

---Command usage text shared by the help line and unknown-action errors.
---@type string
local USAGE = "/checkpoint [create|list|show <id>|restore <id>|drop <id>|status]"

---Result table returned by we.exec.capture.
---@class GitExecResult
---@field exit_code integer Exit status; -1 for a signal or a local timeout.
---@field stdout string Captured standard output, possibly truncated.
---@field stderr string Captured standard error, possibly truncated.

---One checkpoint entry found in the git stash list.
---@class CheckpointEntry
---@field sha string Full hash of the stash commit created by git stash create.
---@field ref string Reflog selector like stash@{0} accepted by git stash drop.
---@field ms integer|nil Unix milliseconds parsed from the reflog label; nil when unreadable.

---git-checkpoint command registration descriptor.
---@class GitCheckpointCommand
---@field name string Slash command name without the slash.
---@field description string Short command description shown in help.

---Host bindings returned by register().
---@class GitCheckpointRegistration
---@field tools table[] Empty list; the extension registers no tools.
---@field commands GitCheckpointCommand[] Registered commands.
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
local function char_count(text)
  local count = 0
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 0x80 or byte > 0xBF then
      count = count + 1
    end
  end
  return count
end

---Keep at most limit UTF-8 characters of a text without splitting a character.
---@param text string Text to cut.
---@param limit integer Maximum number of characters to keep.
---@return string Text with at most limit characters.
local function cut_chars(text, limit)
  if char_count(text) <= limit then
    return text
  end
  local count = 0
  for index = 1, #text do
    local byte = string.byte(text, index)
    if byte < 0x80 or byte > 0xBF then
      count = count + 1
      if count > limit then
        return string.sub(text, 1, index - 1)
      end
    end
  end
  return text
end

---Format unix milliseconds as a UTC timestamp.
---@param ms integer Unix time in milliseconds.
---@return string Timestamp like "2026-12-23 12:00:00 UTC".
local function utc_text(ms)
  local seconds = math.floor(ms / 1000)
  local days = math.floor(seconds / 86400)
  local rest = seconds - days * 86400
  local hour = math.floor(rest / 3600)
  rest = rest - hour * 3600
  local minute = math.floor(rest / 60)
  local second = rest - minute * 60
  local shifted = days + 719468
  local era = math.floor(shifted / 146097)
  local doe = shifted - era * 146097
  local yoe = math.floor((doe - math.floor(doe / 1460) + math.floor(doe / 36524) - math.floor(doe / 146096)) / 365)
  local year = yoe + era * 400
  local doy = doe - (365 * yoe + math.floor(yoe / 4) - math.floor(yoe / 100))
  local mp = math.floor((5 * doy + 2) / 153)
  local day = doy - math.floor((153 * mp + 2) / 5) + 1
  local month = mp + 3
  if mp >= 10 then
    month = mp - 9
    year = year + 1
  end
  return string.format("%04d-%02d-%02d %02d:%02d:%02d UTC", year, month, day, hour, minute, second)
end

---Describe the label timestamp of a checkpoint for list and show output.
---@param ms integer|nil Unix milliseconds parsed from the reflog label.
---@return string UTC timestamp or "unknown time" when the label carried no time.
local function time_label(ms)
  if type(ms) ~= "number" then
    return "unknown time"
  end
  return utc_text(ms)
end

---Read the host clock in unix milliseconds; 0 when we.time is unavailable.
---@return integer Unix time in milliseconds.
local function now_ms()
  if type(we) ~= "table" or type(we.time) ~= "table"
      or type(we.time.unix_ms) ~= "function" then
    return 0
  end
  local ok, value = pcall(we.time.unix_ms)
  if not ok or type(value) ~= "number" then
    return 0
  end
  return math.floor(value)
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

---Report whether the automatic checkpoint on agent_settled is enabled.
---@return boolean True only when the boolean "auto" setting is true.
local function auto_enabled()
  return read_setting(SETTING_AUTO, false, "boolean") == true
end

---Return the configured checkpoint limit clamped to the allowed range.
---@return integer Number of checkpoints kept after a create.
local function max_checkpoints()
  local value = math.floor(read_setting(SETTING_MAX, DEFAULT_MAX, "number"))
  if value < MIN_MAX then
    return MIN_MAX
  end
  if value > MAX_MAX then
    return MAX_MAX
  end
  return value
end

---Run one git subcommand through we.exec.capture without a shell.
---Non-zero exit codes are returned as results, not raised as Lua errors.
---@param argv string[] Dense list of git arguments after the executable.
---@return GitExecResult Capture result with exit_code, stdout and stderr.
local function run_git(argv)
  if type(we) ~= "table" or type(we.exec) ~= "table"
      or type(we.exec.capture) ~= "function" then
    error("git-checkpoint: exec.capture is unavailable")
  end
  local ok, result = pcall(we.exec.capture, GIT, argv, GIT_OPTIONS)
  if not ok then
    error("git-checkpoint: cannot run git: " .. excerpt(tostring(result)))
  end
  if type(result) ~= "table" then
    error("git-checkpoint: git returned no capture result")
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

---Read the working tree status with git status --porcelain.
---A non-zero exit (no repository, unreadable index, missing git) raises an error.
---@param tracked_only boolean When true, untracked files are ignored.
---@return string Trimmed porcelain listing; an empty string means no changes.
local function status_entries(tracked_only)
  local argv = {"status", "--porcelain"}
  if tracked_only then
    argv[#argv + 1] = "--untracked-files=no"
  end
  local result = run_git(argv)
  if result.exit_code ~= 0 then
    error("git-checkpoint: git status failed: " .. failure_text(result))
  end
  if type(result.stdout) ~= "string" then
    error("git-checkpoint: git status returned no output")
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

---Report whether a status listing contains untracked paths only.
---@param listing string Non-empty trimmed porcelain listing.
---@return boolean True when every listed path is untracked.
local function only_untracked(listing)
  local seen = false
  for line in string.gmatch(listing, "[^\n]+") do
    local text = trim_text(line)
    if text ~= "" then
      if string.sub(text, 1, 2) ~= "??" then
        return false
      end
      seen = true
    end
  end
  return seen
end

---Report whether a text is a full hexadecimal git object hash.
---@param text string Candidate hash from git stash create.
---@return boolean True for exactly 40 lowercase hexadecimal characters.
local function is_full_sha(text)
  return #text == FULL_SHA_CHARS and string.find(text, "^[0-9a-f]+$") ~= nil
end

---Extract the numeric position of a stash reflog selector.
---@param ref string Reflog selector like stash@{2}.
---@return integer Stash index or 0 when the selector carries no number.
local function ref_index(ref)
  local number = tonumber(string.match(tostring(ref), "%d+"))
  if number == nil then
    return 0
  end
  return number
end

---List the checkpoint entries of the stash list, newest first.
---@return CheckpointEntry[] Checkpoints ordered like git stash list.
local function list_checkpoints()
  local result = run_git({"stash", "list", "--format=" .. LIST_FORMAT})
  if result.exit_code ~= 0 then
    error("git-checkpoint: git stash list failed: " .. failure_text(result))
  end
  local entries = {}
  for line in string.gmatch(tostring(result.stdout), "[^\n]+") do
    local sha, ref, subject = string.match(line, "^([^\t]+)\t([^\t]+)\t(.*)$")
    if sha ~= nil and string.sub(subject, 1, #LABEL_PREFIX) == LABEL_PREFIX then
      local ms = tonumber(string.match(subject, "^we%-checkpoint:%s*(%d+)"))
      entries[#entries + 1] = {sha = string.lower(sha), ref = ref, ms = ms}
    end
  end
  return entries
end

---Validate a checkpoint id argument: a lowercase hex prefix of a stash commit.
---@param raw unknown Argument supplied to show, restore or drop.
---@return string Lowercase hexadecimal id ready for prefix matching.
local function normalize_id(raw)
  local text = string.lower(trim_text(tostring(raw or "")))
  if text == "" then
    error("git-checkpoint: checkpoint id is required; use " .. USAGE)
  end
  if string.find(text, "^[0-9a-f]+$") == nil then
    error("git-checkpoint: invalid checkpoint id: " .. excerpt(text))
  end
  if #text < MIN_ID_CHARS or #text > FULL_SHA_CHARS then
    error(string.format("git-checkpoint: invalid checkpoint id length: %d hex characters", #text))
  end
  return text
end

---Resolve a user supplied id to exactly one checkpoint entry.
---@param raw unknown Checkpoint id prefix supplied by the user.
---@return CheckpointEntry Matching checkpoint entry.
local function resolve_checkpoint(raw)
  local id = normalize_id(raw)
  local entries = list_checkpoints()
  local found = nil
  local matches = 0
  for index = 1, #entries do
    local entry = entries[index]
    if string.sub(entry.sha, 1, #id) == id then
      found = entry
      matches = matches + 1
    end
  end
  if matches == 0 then
    error("git-checkpoint: checkpoint not found: " .. id)
  end
  if matches > 1 then
    error("git-checkpoint: ambiguous checkpoint id: " .. id .. " (use more hex characters)")
  end
  return found
end

---Drop one checkpoint entry from the stash list by its reflog selector.
---@param entry CheckpointEntry Entry taken from a previous stash list snapshot.
local function drop_entry(entry)
  local result = run_git({"stash", "drop", entry.ref})
  if result.exit_code ~= 0 then
    error("git-checkpoint: git stash drop failed: " .. failure_text(result))
  end
end

---Drop the oldest checkpoints beyond the configured limit; failures are ignored.
---Entries are dropped from the highest stash index down so the remaining
---selectors of the snapshot stay valid.
---@param limit integer Maximum number of checkpoints to keep.
---@return integer Number of checkpoint entries dropped.
local function trim_checkpoints(limit)
  local entries = list_checkpoints()
  if #entries <= limit then
    return 0
  end
  local drops = {}
  for index = limit + 1, #entries do
    drops[#drops + 1] = entries[index]
  end
  table.sort(drops, function(left, right)
    return ref_index(left.ref) > ref_index(right.ref)
  end)
  local dropped = 0
  for index = 1, #drops do
    local ok = pcall(drop_entry, drops[index])
    if ok then
      dropped = dropped + 1
    end
  end
  return dropped
end

---Snapshot the tracked working tree changes into a labelled stash entry.
---git stash create makes a commit object without touching the index, the
---history, the stash list or the working tree; git stash store adds the
---reflog label that makes the snapshot addressable and visible in git stash
---list. Older checkpoints beyond the "max" setting are trimmed afterwards.
---@return string Result line: created id, or the reason nothing was saved.
---@return boolean True when a checkpoint was created.
local function create_checkpoint()
  local listing = status_entries(false)
  if listing == "" then
    return "nothing to checkpoint", false
  end
  local created = run_git({"stash", "create"})
  if created.exit_code ~= 0 then
    error("git-checkpoint: git stash create failed: " .. failure_text(created))
  end
  local sha = string.lower(trim_text(created.stdout))
  if sha == "" then
    if only_untracked(listing) then
      return "nothing to checkpoint (untracked files are not included)", false
    end
    return "nothing to checkpoint", false
  end
  if not is_full_sha(sha) then
    error("git-checkpoint: unexpected git stash create output: " .. excerpt(sha))
  end
  local ms = now_ms()
  local stored = run_git({"stash", "store", "-m", LABEL_PREFIX .. string.format("%d", ms), sha})
  if stored.exit_code ~= 0 then
    error("git-checkpoint: git stash store failed: " .. failure_text(stored))
  end
  local id = string.sub(sha, 1, ID_CHARS)
  local dropped = trim_checkpoints(max_checkpoints())
  if dropped > 0 then
    return string.format("checkpoint %s created (dropped %d oldest)", id, dropped), true
  end
  return string.format("checkpoint %s created", id), true
end

---Format the checkpoint list shown by /checkpoint list.
---@return string Up to "max" newest checkpoints, one per line.
local function list_text()
  local entries = list_checkpoints()
  if #entries == 0 then
    return "no checkpoints"
  end
  local limit = max_checkpoints()
  local lines = {}
  local shown = 0
  for index = 1, #entries do
    if index > limit then
      break
    end
    local entry = entries[index]
    lines[#lines + 1] = string.format("%s  %s", string.sub(entry.sha, 1, ID_CHARS), time_label(entry.ms))
    shown = index
  end
  if #entries > shown then
    lines[#lines + 1] = string.format("... and %d more (max %d)", #entries - shown, limit)
  end
  return table.concat(lines, "\n")
end

---Format the stat summary of one checkpoint without touching the tree.
---@param raw unknown Checkpoint id prefix supplied by the user.
---@return string Header line with the label time and the git stat output.
local function show_text(raw)
  local entry = resolve_checkpoint(raw)
  local result = run_git({"stash", "show", "--stat", entry.sha})
  if result.exit_code ~= 0 then
    error("git-checkpoint: git stash show failed: " .. failure_text(result))
  end
  local header = string.format("checkpoint %s (%s)", string.sub(entry.sha, 1, ID_CHARS), time_label(entry.ms))
  local stat = trim_text(result.stdout)
  if stat == "" then
    return header .. "\n(no tracked file changes)"
  end
  return header .. "\n" .. cut_chars(stat, MAX_SHOW_CHARS)
end

---Apply one checkpoint to a clean working tree without dropping it.
---The command refuses a dirty tree instead of overwriting uncommitted work
---and never runs git reset, checkout or stash pop.
---@param raw unknown Checkpoint id prefix supplied by the user.
---@return string Confirmation line reporting that the checkpoint was kept.
local function restore_text(raw)
  local entry = resolve_checkpoint(raw)
  local id = string.sub(entry.sha, 1, ID_CHARS)
  local dirty = status_entries(true)
  if dirty ~= "" then
    error(string.format(
      "git-checkpoint: working tree has %d uncommitted change(s); commit them or run /checkpoint create before restoring %s",
      entry_count(dirty), id))
  end
  local applied = run_git({"stash", "apply", "--index", entry.sha})
  if applied.exit_code ~= 0 then
    error(string.format(
      "git-checkpoint: git stash apply failed: %s; checkpoint %s was kept and the working tree may be partially updated",
      failure_text(applied), id))
  end
  return string.format("checkpoint %s applied to the working tree (checkpoint kept)", id)
end

---Delete one we-checkpoint entry; stash entries of other tools are rejected.
---@param raw unknown Checkpoint id prefix supplied by the user.
---@return string Confirmation line with the dropped id.
local function drop_text(raw)
  local entry = resolve_checkpoint(raw)
  drop_entry(entry)
  return string.format("checkpoint %s dropped", string.sub(entry.sha, 1, ID_CHARS))
end

---Describe the checkpoint state of the workspace.
---@return string One line with the checkpoint count, the limit, the auto flag and changed paths.
local function status_text()
  local entries = list_checkpoints()
  local auto = "off"
  if auto_enabled() then
    auto = "on"
  end
  local changed = entry_count(status_entries(false))
  return string.format("%d checkpoint(s) of max %d, auto %s, %d changed path(s)",
    #entries, max_checkpoints(), auto, changed)
end

---Execute /checkpoint with its action argument.
---@param args table|nil Command payload with the args string list from the host.
---@return string Command output shown to the user.
local function checkpoint_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local action = string.lower(trim_text(tostring(argv[1] or "")))
  if action == "" or action == "status" then
    return status_text()
  end
  if action == "create" then
    local text = create_checkpoint()
    return text
  end
  if action == "list" then
    return list_text()
  end
  if action == "show" then
    return show_text(argv[2])
  end
  if action == "restore" then
    return restore_text(argv[2])
  end
  if action == "drop" then
    return drop_text(argv[2])
  end
  error("git-checkpoint: unknown action " .. excerpt(action) .. "; use " .. USAGE)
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

---Create a checkpoint from the agent_settled hook while "auto" is true.
---Every failure (missing git, no repository, bad setting, sandbox error, a
---failed git call) is swallowed: the hook must never break the agent run.
local function auto_checkpoint()
  if not auto_enabled() then
    return
  end
  local ok, result = pcall(function()
    local text, created = create_checkpoint()
    if not created then
      return nil
    end
    return text
  end)
  if ok and type(result) == "string" then
    notify(result)
  end
end

---Register the /checkpoint command and the agent_settled hook.
---@return GitCheckpointRegistration Host bindings for the command and the hook.
function register()
  return {
    tools = {},
    commands = {{
      name = "checkpoint",
      description = "Manage working tree checkpoints with /checkpoint",
      subcommands = {
        {name = "create", description = "Create a checkpoint"},
        {name = "list", description = "List checkpoints"},
        {name = "show", description = "Show a checkpoint: show <id>"},
        {name = "restore", description = "Restore a checkpoint: restore <id>"},
        {name = "drop", description = "Delete a checkpoint: drop <id>"},
        {name = "status", description = "Show checkpoint status"},
      },
    }},
    hooks = {"agent_settled"},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:checkpoint).
---@param args table|nil Arguments supplied by the host.
---@return string Command output or an unknown-invocation notice.
function invoke(name, args)
  if name == "command:checkpoint" then
    return checkpoint_command(args)
  end
  return "git-checkpoint: unknown invocation " .. tostring(name)
end

---Handle lifecycle events; agent_settled runs the optional automatic checkpoint.
---@param name string Lifecycle hook name.
---@param payload unknown Host event data, unused by this extension.
function event(name, payload)
  local _ = payload
  if name == "agent_settled" then
    auto_checkpoint()
  end
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
