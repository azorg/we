-- File: "main_test.lua"

local hooks = _index_lua

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extension only.
function Test_Lua_Classify()
  eq(hooks.classify("src/app.lua"), "lua", "lua")
  eq(hooks.classify("A.LUA"), "lua", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "lua", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- line helpers and the embedded analyzer agree on a small Lua fixture.
function Test_Lua_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("lua",
    "local function helper(x) return x end\nfunction Probe() return helper(1) end\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 2, "expected at least two rows, got " .. tostring(#rows))
  eq(rows[1][1], "func", "first kind")
  eq(rows[1][2], "helper", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 1, "first end")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].owner, rows[1][3], "normalized owner")
  eq(normalized[1].kind, "func", "normalized kind")
  eq(normalized[1].finish, 1, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Direct assignments retain qualified owners and reuse the function body parser.
function Test_Lua_AssignmentFunctions()
  local status, rows = hooks.analyze("lua", [[local M = {}
M.fn = function(x)
  return x
end
M.sub.deep = function() end
local t = { field = function() end, nested = { inner = function() end } }
function M.plain() end
function M:m() end
local value = "fake = function() end"
-- skipped = function() end
return { function() end, other = function() end }
]], 100)
  eq(status, "complete", "analyzer status")
  local expected = {
    {"func", "fn", "M", 2, 4},
    {"func", "deep", "M.sub", 5, 5},
    {"func", "field", "t", 6, 6},
    {"func", "inner", "t.nested", 6, 6},
    {"func", "plain", "M", 7, 7},
    {"method", "m", "M", 8, 8},
    {"func", "other", "", 11, 11},
  }
  eq(#rows, #expected, "row count")
  for i, want in ipairs(expected) do
    for j, value in ipairs(want) do eq(rows[i][j], value, "row " .. i .. " column " .. j) end
  end
  status, rows = hooks.analyze("lua", "M.kept = function() end\nM.cut = function()\n", 100)
  eq(status, "partial", "incomplete assignment")
  eq(#rows, 1, "only confirmed assignment")
  eq(rows[1][2], "kept", "confirmed name")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Lua_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "lua", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- EOF: "main_test.lua"
