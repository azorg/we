-- File: "main_test.lua"

-- In-memory tests for the guard extension. Each test runs in a fresh Lua VM;
-- no host stubs are needed because the extension is pure classification.

---Return the filter action for one tool call.
---@param tool string Tool name.
---@param resource unknown Resource value.
---@return string Action string returned by tool_call_before.
local function action_of(tool, resource)
  local result = tool_call_before({tool = tool, resource = resource})
  assert(type(result) == "table", "filter result must be a table")
  assert(result.action == "pass" or result.action == "block",
    "unexpected action: " .. tostring(result.action))
  return result.action
end

---Assert that a tool call is blocked.
---@param tool string Tool name.
---@param resource unknown Resource value.
local function assert_blocked(tool, resource)
  assert(action_of(tool, resource) == "block",
    "expected block for " .. tostring(tool) .. ": " .. tostring(resource))
end

---Assert that a tool call passes.
---@param tool string Tool name.
---@param resource unknown Resource value.
local function assert_passed(tool, resource)
  assert(action_of(tool, resource) == "pass",
    "expected pass for " .. tostring(tool) .. ": " .. tostring(resource))
end

---Test_Paths_Allowed verifies ordinary paths and documented env exceptions pass.
function Test_Paths_Allowed()
  assert_passed("write", "note.txt")
  assert_passed("edit", "src/main.go")
  assert_passed("write", "docs/config.yaml")
  assert_passed("write", "pkg/ext/lua.go")
  assert_passed("edit", "README.md")
  assert_passed("write", ".env.example")
  assert_passed("edit", "config/.env.sample")
  assert_passed("write", "./.env.example")
  assert_passed("write", "env.example")
end

---Test_Sensitive_Blocked verifies every guarded name blocks write and edit.
function Test_Sensitive_Blocked()
  assert_blocked("write", ".env")
  assert_blocked("edit", "config/.env")
  assert_blocked("write", ".env.local")
  assert_blocked("edit", ".env.production")
  assert_blocked("write", "server.pem")
  assert_blocked("edit", "certs/tls.key")
  assert_blocked("write", "bundle.p12")
  assert_blocked("edit", "bundle.pfx")
  assert_blocked("write", "id_rsa")
  assert_blocked("edit", ".ssh/id_ed25519")
  assert_blocked("write", ".git/config")
  assert_blocked("edit", "repo/.git/config")
  assert_blocked("write", ".git/hooks/pre-commit")
  assert_blocked("edit", "repo/.git/hooks/post-merge")
  assert_blocked("write", "secrets.json")
  assert_blocked("edit", "credentials.txt")
  assert_blocked("write", "credentials")
  assert_blocked("edit", "secrets.yaml")
end

---Test_Env_ExampleAllowed verifies only exact example/sample names are exempt.
function Test_Env_ExampleAllowed()
  assert_passed("write", ".env.example")
  assert_passed("write", ".env.sample")
  assert_passed("edit", "app/.env.example")
  assert_passed("edit", "app/.env.sample")
  assert_blocked("write", ".env.example.local")
  assert_blocked("edit", ".env.sample.production")
  assert_blocked("write", ".env.example.pem")
end

---Test_Path_NormalizationBypass verifies normalization catches path bypasses.
function Test_Path_NormalizationBypass()
  assert_blocked("write", "./.env")
  assert_blocked("edit", "a/../.env")
  assert_blocked("write", "dir\\.env")
  assert_blocked("edit", "dir\\sub\\.env.local")
  assert_blocked("write", ".ENV")
  assert_blocked("edit", "CONFIG/.Env.Local")
  assert_blocked("write", ".GIT/config")
  assert_blocked("edit", "repo/.GIT/Hooks/pre-commit")
  assert_blocked("write", "foo/../../.env")
  assert_blocked("edit", "dir/./sub/../.env")
  assert_passed("write", "./notes/todo.txt")
  assert_passed("edit", "a/../notes.txt")
  assert_passed("write", "dir\\notes.txt")
end

---Test_Bash_DangerousBlocked verifies explicit dangerous bash patterns.
function Test_Bash_DangerousBlocked()
  assert_blocked("bash", "rm -rf /")
  assert_blocked("bash", "sudo rm -rf ~")
  assert_blocked("bash", "rm -rf ..")
  assert_blocked("bash", "rm -fr /")
  assert_blocked("bash", "rm -r -f /")
  assert_blocked("bash", "rm --recursive --force ~/")
  assert_blocked("bash", "rm -rf ../data")
  assert_blocked("bash", "echo ok && rm -rf /")
  assert_blocked("bash", "git push --force origin main")
  assert_blocked("bash", "git push -f origin develop")
  assert_blocked("bash", "git -C repo push --force origin refs/heads/main")
end

---Test_Bash_BenignPass verifies ordinary commands and quoted text pass.
function Test_Bash_BenignPass()
  assert_passed("bash", "rm -rf build")
  assert_passed("bash", "rm -rf ./tmp")
  assert_passed("bash", "rm -rf /tmp/guard-test")
  assert_passed("bash", "git push origin main")
  assert_passed("bash", "git push --force origin feature")
  assert_passed("bash", "git push --force-with-lease origin main")
  assert_passed("bash", "git status")
  assert_passed("bash", "go test ./...")
  assert_passed("bash", "ls -la")
  assert_passed("bash", "echo hello")
  assert_passed("bash", "echo \"rm -rf /\"")
end

---Test_Unknown_FailClosed verifies other tools pass and bad write input blocks.
function Test_Unknown_FailClosed()
  assert_passed("read", ".env")
  assert_passed("grep", ".env")
  assert_passed("find", "secrets.json")
  assert_passed("mcp_tool", "rm -rf /")
  assert_passed("unknown", nil)
  assert_passed("bash", "")
  assert_passed("bash", nil)
  assert_blocked("write", nil)
  assert_blocked("write", "")
  assert_blocked("write", "   ")
  assert_blocked("write", 42)
  assert_blocked("edit", nil)
  assert_blocked("edit", "")
  assert_blocked("edit", {})
  assert(tool_call_before(nil).action == "pass", "nil call must pass")
end

---Test_Command_StatusAndCheck verifies /guard status, check, command and register.
function Test_Command_StatusAndCheck()
  local spec = register()
  assert(#spec.tools == 0, "expected no tools")
  assert(#spec.commands == 1, "expected one command")
  assert(spec.commands[1].name == "guard", "command name")
  assert(type(tool_call_before) == "function", "filter function missing")

  local status = invoke("command:guard", {args = {"status"}})
  assert(status == invoke("command:guard", {}), "empty args must show status")
  assert(string.find(status, "fail-closed", 1, true), "status missing policy: " .. status)
  assert(string.find(status, ".env", 1, true), "status missing env rule")
  assert(string.find(status, "bash", 1, true), "status missing bash rule")

  local blocked = invoke("command:guard", {args = {"check", ".env"}})
  assert(string.find(blocked, "blocked", 1, true), "check .env must block: " .. blocked)
  local allowed = invoke("command:guard", {args = {"check", "note.txt"}})
  assert(string.find(allowed, "allowed", 1, true), "check note.txt must pass: " .. allowed)
  local bypass = invoke("command:guard", {args = {"check", "a/../.env"}})
  assert(string.find(bypass, "blocked", 1, true), "check bypass must block: " .. bypass)
  local example = invoke("command:guard", {args = {"check", ".env.example"}})
  assert(string.find(example, "allowed", 1, true), "check example must pass: " .. example)

  local bash_blocked = invoke("command:guard", {args = {"command", "rm", "-rf", "/"}})
  assert(string.find(bash_blocked, "blocked command", 1, true),
    "command rm must block: " .. bash_blocked)
  local bash_allowed = invoke("command:guard", {args = {"command", "ls", "-la"}})
  assert(string.find(bash_allowed, "allowed command", 1, true),
    "command ls must pass: " .. bash_allowed)

  local direct = invoke("command:guard", {args = {"rm", "-rf", "/"}})
  assert(string.find(direct, "blocked command", 1, true),
    "direct dangerous command must block: " .. direct)
  local missing = invoke("command:guard", {args = {"check"}})
  assert(string.find(missing, "usage", 1, true), "check without path must show usage: " .. missing)

  assert(invoke("command:guard", {args = {"unknown"}}) ~= nil, "unknown guard action returns text")
  assert(string.find(invoke("other:name", {}), "unknown invocation", 1, true),
    "unknown invocation must be reported")
end

-- EOF: "main_test.lua"
