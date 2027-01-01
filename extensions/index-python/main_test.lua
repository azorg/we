-- File: "main_test.lua"

local hooks = _index_python

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extension only.
function Test_Python_Classify()
  eq(hooks.classify("pkg/mod.py"), "python", "py")
  eq(hooks.classify("stub.pyi"), "python", "pyi")
  eq(hooks.classify("A.PY"), "python", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "py,pyi", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- line helpers and the embedded analyzer agree on a small Python fixture.
function Test_Python_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("python",
    "def helper(x):\n    return x\n\ndef Probe():\n    return helper(1)\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 2, "expected at least two rows, got " .. tostring(#rows))
  eq(rows[1][1], "func", "first kind")
  eq(rows[1][2], "helper", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 2, "first end")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].owner, rows[1][3], "normalized owner")
  eq(normalized[1].kind, "func", "normalized kind")
  eq(normalized[1].finish, 2, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Ellipsis suites complete both typed function and class stubs.
function Test_Python_Stubs()
  local status, rows = hooks.analyze(hooks.classify("stub.pyi"),
    "def helper(x: int) -> int: ...\nclass Shape: ...\n", 100)
  eq(status, "complete", "stub status")
  eq(#rows, 2, "stub row count")
  eq(rows[1][1], "func", "function kind")
  eq(rows[1][2], "helper", "function name")
  eq(rows[1][5], 1, "function end")
  eq(rows[2][1], "class", "class kind")
  eq(rows[2][2], "Shape", "class name")
  eq(rows[2][5], 2, "class end")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Python_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "python", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- An unfinished declaration marks the file partial without losing earlier declarations.
function Test_Python_Partial()
  local status, rows = hooks.analyze("python", [[def kept():
    return 1

def unfinished():
]], 100)
  eq(status, "partial", "unfinished declaration status")
  eq(rows[1][2], "kept", "confirmed declaration")
end

-- Comment and string contents must not produce declarations.
function Test_Python_FalsePositives()
  local status, rows = hooks.analyze("python", [[# def hiddenComment(): pass
"""
def hiddenString(): pass
"""
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 0, "declaration count")
end

-- EOF: "main_test.lua"
