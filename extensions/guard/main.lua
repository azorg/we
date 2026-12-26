-- File: "main.lua"

-- Guard extension: a fail-closed tool_call_before filter that blocks writes
-- and edits to sensitive paths and bash commands with explicit destructive
-- patterns. It has no permissions and never touches files, network or state.
-- The /guard command reports the rules and checks a path or command through
-- the same classification functions used by the filter.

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

---Check whether a string starts with a prefix.
---@param value string String to inspect.
---@param prefix string Prefix to look for.
---@return boolean True when value starts with prefix.
local function has_prefix(value, prefix)
  return string.sub(value, 1, #prefix) == prefix
end

---Check whether a string ends with a suffix.
---@param value string String to inspect.
---@param suffix string Suffix to look for.
---@return boolean True when value ends with suffix.
local function has_suffix(value, suffix)
  return #value >= #suffix and string.sub(value, #value - #suffix + 1) == suffix
end

---Normalize a path for matching: backslashes become slashes, empty and "."
---segments are dropped, ".." pops the previous segment, and segments are
---lowercased for case-insensitive name rules.
---@param raw unknown Path text to normalize.
---@return string|nil Normalized slash-separated path, or nil for invalid input.
---@return string[] Lowercase path segments of the normalized path.
local function normalize_path(raw)
  if type(raw) ~= "string" then
    return nil, {}
  end
  local text = trim_text(raw)
  if text == "" then
    return nil, {}
  end
  text = string.gsub(text, "\\", "/")
  local segments = {}
  for part in string.gmatch(text, "[^/]+") do
    if part ~= "." then
      if part == ".." then
        local count = #segments
        if count > 0 and segments[count] ~= ".." then
          segments[count] = nil
        else
          segments[#segments + 1] = ".."
        end
      else
        segments[#segments + 1] = string.lower(part)
      end
    end
  end
  return table.concat(segments, "/"), segments
end

---Classify a write/edit resource path against the guarded rules. Missing or
---invalid input is blocked fail-closed.
---@param raw unknown Resource string of a write/edit tool call.
---@return boolean blocked True when the path must be blocked.
---@return string reason Deterministic reason text or an empty string.
---@return string normalized Normalized path or an empty string.
local function classify_path(raw)
  local normalized, segments = normalize_path(raw)
  if normalized == nil then
    return true, "missing or invalid write/edit resource", ""
  end
  if normalized == "" then
    return true, "invalid empty path", ""
  end
  local base = segments[#segments]
  if base == ".env" then
    return true, "env file", normalized
  end
  if has_prefix(base, ".env.") then
    if base ~= ".env.example" and base ~= ".env.sample" then
      return true, "env file", normalized
    end
  end
  if has_suffix(base, ".pem") or has_suffix(base, ".key")
      or has_suffix(base, ".p12") or has_suffix(base, ".pfx")
      or base == "id_rsa" or base == "id_ed25519" then
    return true, "private key material", normalized
  end
  if has_prefix(base, "credentials") then
    return true, "credentials file", normalized
  end
  if has_prefix(base, "secrets") then
    return true, "secrets file", normalized
  end
  for index = 1, #segments - 1 do
    if segments[index] == ".git" then
      if segments[index + 1] == "config" then
        return true, "git config", normalized
      end
      if segments[index + 1] == "hooks" and index + 2 <= #segments then
        return true, "git hook", normalized
      end
    end
  end
  return false, "", normalized
end

---Split a shell command into simple commands of lowercase tokens. Whitespace
---and shell separators end a token/command outside quotes; quoted text stays
---inside one token so quoted patterns are not treated as executable words.
---@param command string Command text to split.
---@return string[][] List of token arrays, one per simple command.
local function parse_commands(command)
  local commands = {}
  local tokens = {}
  local token = {}
  local quote = nil
  local escaped = false
  local function flush_token()
    if #token > 0 then
      tokens[#tokens + 1] = string.lower(table.concat(token))
      token = {}
    end
  end
  local function flush_command()
    flush_token()
    if #tokens > 0 then
      commands[#commands + 1] = tokens
      tokens = {}
    end
  end
  local index = 1
  local length = #command
  while index <= length do
    local ch = string.sub(command, index, index)
    if escaped then
      token[#token + 1] = ch
      escaped = false
    elseif quote ~= nil then
      if ch == quote then
        quote = nil
      elseif ch == "\\" and quote == '"' then
        escaped = true
      else
        token[#token + 1] = ch
      end
    elseif ch == "'" or ch == '"' then
      quote = ch
    elseif ch == "\\" then
      escaped = true
    elseif ch == " " or ch == "\t" or ch == "\r" then
      flush_token()
    elseif ch == "\n" or ch == ";" or ch == "|" or ch == "&" then
      flush_command()
    else
      token[#token + 1] = ch
    end
    index = index + 1
  end
  if escaped then
    token[#token + 1] = "\\"
  end
  flush_command()
  return commands
end

---Check whether an rm target is one of the guarded destructive roots: the
---filesystem root, the home tree or the parent tree.
---@param token string Lowercase target token.
---@return boolean True when the target is a guarded destructive root.
local function dangerous_rm_target(token)
  if token == "/" or token == "//" or token == "/*" then
    return true
  end
  if token == "~" or token == "~/" or token == "~/*" or has_prefix(token, "~/") then
    return true
  end
  if token == ".." or token == "../" or token == "../*" or has_prefix(token, "../") then
    return true
  end
  return false
end

---Detect a recursive forced rm against a guarded destructive root in one
---simple command.
---@param tokens string[] Lowercase tokens of one simple command.
---@return string|nil Reason text when a dangerous rm is found, or nil.
local function rm_force_reason(tokens)
  local index = 1
  while index <= #tokens do
    if tokens[index] == "rm" then
      local recursive = false
      local force = false
      local cursor = index + 1
      while cursor <= #tokens do
        local option = tokens[cursor]
        if string.sub(option, 1, 1) == "-" and option ~= "-" then
          if option == "--recursive" then
            recursive = true
          elseif option == "--force" then
            force = true
          elseif string.sub(option, 1, 2) ~= "--" then
            if string.find(option, "r", 2, true) ~= nil then
              recursive = true
            end
            if string.find(option, "f", 2, true) ~= nil then
              force = true
            end
          end
          cursor = cursor + 1
        else
          break
        end
      end
      if recursive and force and cursor <= #tokens then
        if dangerous_rm_target(tokens[cursor]) then
          return "recursive forced delete of " .. tokens[cursor]
        end
      end
      index = cursor
    else
      index = index + 1
    end
  end
  return nil
end

---Check whether a token mentions a branch name as an exact name, a slash
---suffix (refs/heads/main), a colon suffix (HEAD:main) or a plus refspec.
---@param token string Lowercase command token.
---@param branch string Branch name to look for.
---@return boolean True when the token names the branch.
local function mentions_branch(token, branch)
  if token == branch or token == "+" .. branch then
    return true
  end
  return has_suffix(token, "/" .. branch) or has_suffix(token, ":" .. branch)
end

---Detect an explicit forced git push naming main or develop in one simple
---command. Force flags are --force and short clusters containing -f;
-----force-with-lease is intentionally not treated as --force.
---@param tokens string[] Lowercase tokens of one simple command.
---@return string|nil Reason text when a forced push to main/develop is found.
local function git_push_force_reason(tokens)
  local index = 1
  while index <= #tokens do
    if tokens[index] == "git" then
      local cursor = index + 1
      while cursor <= #tokens and string.sub(tokens[cursor], 1, 1) == "-" do
        if tokens[cursor] == "-c" then
          cursor = cursor + 1
        end
        cursor = cursor + 1
      end
      if cursor <= #tokens and tokens[cursor] == "push" then
        local force = false
        local branch = false
        local arg = cursor + 1
        while arg <= #tokens do
          local token = tokens[arg]
          if token == "--force" then
            force = true
          elseif string.sub(token, 1, 1) == "-" and string.sub(token, 1, 2) ~= "--" then
            if string.find(token, "f", 2, true) ~= nil then
              force = true
            end
          end
          if mentions_branch(token, "main") or mentions_branch(token, "develop") then
            branch = true
          end
          arg = arg + 1
        end
        if force and branch then
          return "forced git push to main/develop"
        end
      end
      index = cursor + 1
    else
      index = index + 1
    end
  end
  return nil
end

---Classify a bash command resource against the explicit destructive
---patterns. Empty or missing resources pass because bash is not fail-closed.
---@param raw unknown Resource string of a bash tool call.
---@return boolean blocked True when the command must be blocked.
---@return string reason Deterministic reason text or an empty string.
local function classify_bash(raw)
  if type(raw) ~= "string" then
    return false, ""
  end
  local text = trim_text(raw)
  if text == "" then
    return false, ""
  end
  local commands = parse_commands(text)
  for index = 1, #commands do
    local tokens = commands[index]
    local rm_reason = rm_force_reason(tokens)
    if rm_reason ~= nil then
      return true, rm_reason
    end
    local git_reason = git_push_force_reason(tokens)
    if git_reason ~= nil then
      return true, git_reason
    end
  end
  return false, ""
end

---Build the /guard status text listing the active rules.
---@return string Deterministic rule summary.
local function format_status()
  return table.concat({
    "guard: active (fail-closed tool_call_before)",
    "write/edit blocked paths (normalized, case-insensitive): .env, .env.* "
      .. "(except .env.example/.env.sample), *.pem, *.key, *.p12, *.pfx, "
      .. "id_rsa, id_ed25519, credentials*, secrets*, .git/config, .git/hooks/*",
    "write/edit missing or invalid resource: block",
    "bash blocked patterns: rm -rf /, rm -rf ~, rm -rf .., "
      .. "git push --force/-f with explicit main or develop",
    "other tools: pass; action ask is never returned",
  }, "\n")
end

---Render the /guard check result for one path.
---@param raw string Path text to classify.
---@return string Human-readable decision text.
local function format_path_check(raw)
  local blocked, reason = classify_path(raw)
  if blocked then
    return string.format("guard: blocked: %s (%s)", raw, reason)
  end
  return string.format("guard: allowed: %s", raw)
end

---Join command arguments from an index into one space-separated string.
---@param argv string[] Command argument array.
---@param first integer First index to include.
---@return string Trimmed joined text or an empty string.
local function join_args(argv, first)
  local parts = {}
  for index = first, #argv do
    parts[#parts + 1] = tostring(argv[index])
  end
  return trim_text(table.concat(parts, " "))
end

---Execute the /guard command without modifying any files.
---@param args table|nil Command payload with args string[] from the host.
---@return string Command output shown to the user.
local function guard_command(args)
  local argv = {}
  if type(args) == "table" and type(args.args) == "table" then
    argv = args.args
  end
  local first = ""
  if argv[1] ~= nil then
    first = string.lower(trim_text(tostring(argv[1])))
  end
  if first == "" or first == "status" or first == "rules" or first == "help" then
    return format_status()
  end
  if first == "check" or first == "path" then
    local target = join_args(argv, 2)
    if target == "" then
      return "guard: usage: /guard check <path>"
    end
    return format_path_check(target)
  end
  if first == "bash" or first == "command" or first == "sh" then
    local command = join_args(argv, 2)
    if command == "" then
      return "guard: usage: /guard command <shell command>"
    end
    local blocked, reason = classify_bash(command)
    if blocked then
      return string.format("guard: blocked command: %s (%s)", command, reason)
    end
    return string.format("guard: allowed command: %s", command)
  end
  local target = join_args(argv, 1)
  local path_blocked, path_reason = classify_path(target)
  if path_blocked then
    return string.format("guard: blocked: %s (%s)", target, path_reason)
  end
  local command_blocked, command_reason = classify_bash(target)
  if command_blocked then
    return string.format("guard: blocked command: %s (%s)", target, command_reason)
  end
  return string.format("guard: allowed: %s", target)
end

---Synchronous tool filter: block sensitive write/edit paths and dangerous
---bash commands. Returns only pass or block; ask is never used.
---@param call table|nil Tool call copy with id, tool and masked resource; no input.
---@return table Decision table with the single action field.
function tool_call_before(call)
  local tool = ""
  local resource = nil
  if type(call) == "table" then
    if type(call.tool) == "string" then
      tool = call.tool
    end
    resource = call.resource
  end
  if tool == "write" or tool == "edit" then
    local blocked = classify_path(resource)
    if blocked then
      return {action = "block"}
    end
    return {action = "pass"}
  end
  if tool == "bash" then
    local blocked = classify_bash(resource)
    if blocked then
      return {action = "block"}
    end
    return {action = "pass"}
  end
  return {action = "pass"}
end

---Register the /guard command and declare the tool filter hook.
---@return table Host bindings with tools, commands and hooks.
function register()
  return {
    tools = {},
    commands = {{
      name = "guard",
      description = "Inspect guard rules without executing commands",
      subcommands = {
        {name = "status", description = "Show active guard rules"},
        {name = "rules", description = "Alias for status"},
        {name = "help", description = "Alias for status"},
        {name = "check", description = "Check a path: check <path>"},
        {name = "path", description = "Alias for check"},
        {name = "command", description = "Classify a shell command: command <text>"},
        {name = "bash", description = "Alias for command"},
        {name = "sh", description = "Alias for command"},
      },
    }},
    hooks = {},
  }
end

---Dispatch command invocations from the host.
---@param name string Host invocation name (command:guard).
---@param args table|nil Arguments supplied by the host.
---@return string Command output text.
function invoke(name, args)
  if name == "command:guard" then
    return guard_command(args)
  end
  return "guard: unknown invocation " .. tostring(name)
end

---Release extension resources (none held).
function shutdown()
end

-- EOF: "main.lua"
