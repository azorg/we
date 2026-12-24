-- File: "main_test.lua"

---Test_Register_Tool verifies the conformance tool registration.
function Test_Register_Tool()
  local spec = register()
  assert(#spec.tools == 1, "expected one tool")
  assert(spec.tools[1].name == "conformance_probe", "tool name mismatch")
end

---Test_Register_Hooks verifies command and lifecycle hook registration.
function Test_Register_Hooks()
  local spec = register()
  assert(#spec.commands == 1 and spec.commands[1].name == "conformance", "command mismatch")
  assert(table.concat(spec.hooks, ",") == "session_start,usage,agent_settled", "hooks mismatch")
end

---Test_Event_And_Unknown_Invoke verifies event recording and unknown dispatch.
function Test_Event_And_Unknown_Invoke()
  event("usage", {usage = {total_tokens = 7}})
  event("agent_settled", {reason = "completed"})
  local out = invoke("unknown", {})
  assert(type(out) == "table" and string.find(out.error, "unknown invocation", 1, true), "unknown invoke")
end

-- EOF: "main_test.lua"
