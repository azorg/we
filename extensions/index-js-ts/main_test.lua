-- File: "main_test.lua"

local hooks = _index_js_ts

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_JsTs_Classify()
  eq(hooks.classify("src/app.js"), "js", "js")
  eq(hooks.classify("src/app.cjs"), "js", "cjs")
  eq(hooks.classify("src/app.mjs"), "js", "mjs")
  eq(hooks.classify("src/app.ts"), "ts", "ts")
  eq(hooks.classify("A.TS"), "ts", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "cjs,js,mjs,ts", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- line helpers and the embedded analyzer agree on small JS and TS fixtures.
function Test_JsTs_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("js",
    "function helper(x) { return x; }\nclass Probe { run() {} }\nfunction Probe2() {}\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 4, "expected at least four rows, got " .. tostring(#rows))
  eq(rows[1][1], "func", "first kind")
  eq(rows[1][2], "helper", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 1, "first end")
  local tsStatus, tsRows = hooks.analyze("ts",
    "interface Probe { v: number }\nclass Probe2 { run(): void {} }\nfunction helper(): void {}\n", 100)
  eq(tsStatus, "complete", "ts analyzer status")
  assert(#tsRows >= 4, "expected at least four ts rows, got " .. tostring(#tsRows))
  eq(tsRows[1][1], "interface", "ts first kind")
  eq(tsRows[1][2], "Probe", "ts first name")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].kind, "func", "normalized kind")
  eq(normalized[1].finish, 1, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_JsTs_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "js-ts", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- EOF: "main_test.lua"
