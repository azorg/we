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
  eq(hooks.classify("src/app.jsx"), "js", "jsx")
  eq(hooks.classify("src/app.ts"), "ts", "ts")
  eq(hooks.classify("src/app.tsx"), "ts", "tsx")
  eq(hooks.classify("src/app.mts"), "ts", "mts")
  eq(hooks.classify("src/app.cts"), "ts", "cts")
  eq(hooks.classify("A.TS"), "ts", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "cjs,cts,js,jsx,mjs,mts,ts,tsx", "extensions")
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

function Test_JsTs_Namespaces()
  local status, rows = hooks.analyze("ts", [[export namespace Outer {
  export namespace A.B { export class Probe { run() {} } }
}
declare module 'pkg' {
  export function load(): void
}
]], 100)
  eq(status, "complete", "namespace status")
  eq(#rows, 6, "namespace rows")
  eq(table.concat(rows[1], ":"), "namespace:Outer::1:3", "outer namespace")
  eq(table.concat(rows[2], ":"), "namespace:A.B:Outer:2:2", "nested namespace")
  eq(table.concat(rows[3], ":"), "class:Probe:A.B:2:2", "class owner")
  eq(table.concat(rows[4], ":"), "method:run:Probe:2:2", "method owner")
  eq(table.concat(rows[5], ":"), "namespace:pkg::4:6", "ambient module")
  eq(table.concat(rows[6], ":"), "func:load:pkg:5:5", "ambient function")
  status = hooks.analyze("ts", "namespace Broken {\n  function f() {}\n", 100)
  eq(status, "partial", "unclosed namespace")
end

function Test_JsTs_FunctionExpressions()
  local status, rows = hooks.analyze("ts", [[const f = function inner() {};
const g = async function* () {};
module.exports = function exported() {};
exports.x = function named() {};
class Probe { static async *#priv() {} }
exports.x = function () {};
other.x = function ignored() {};
]], 100)
  eq(status, "complete", "function expression status")
  eq(#rows, 6, "function expression rows")
  eq(table.concat(rows[1], ":"), "func:f::1:1", "assignment name")
  eq(table.concat(rows[2], ":"), "func:g::2:2", "anonymous assignment")
  eq(table.concat(rows[3], ":"), "func:exported::3:3", "module export name")
  eq(table.concat(rows[4], ":"), "func:named::4:4", "property export name")
  eq(table.concat(rows[6], ":"), "method:#priv:Probe:5:5", "private method name")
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

-- Comment and string contents must not produce declarations.
function Test_JsTs_FalsePositives()
  local status, rows = hooks.analyze("js", [[// function hiddenComment() {}
void `
function hiddenString() {}
`;
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 0, "declaration count")
end

-- EOF: "main_test.lua"
