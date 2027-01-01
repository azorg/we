-- File: "main_test.lua"

local hooks = _index_c_family

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_CFamily_Classify()
  eq(hooks.classify("a.c"), "c", "c")
  eq(hooks.classify("inc/b.h"), "c-family", "header")
  eq(hooks.classify("sub/c.cpp"), "cpp", "cpp")
  eq(hooks.classify("x.cc"), "cpp", "cc")
  eq(hooks.classify("x.cxx"), "cpp", "cxx")
  eq(hooks.classify("x.hh"), "cpp", "hh")
  eq(hooks.classify("x.hpp"), "cpp", "hpp")
  eq(hooks.classify("x.hxx"), "cpp", "hxx")
  for _, ext in ipairs({"h++", "c++"}) do
    eq(hooks.classify("x." .. ext), "cpp", ext)
  end
  eq(hooks.classify("A.C"), "c", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "c,c++,cc,cpp,cxx,h,h++,hh,hpp,hxx", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- split_lines and count_lines agree on LF, CRLF and missing newlines.
function Test_CFamily_SplitLines()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("one\ntwo\n"), 2, "count trailing newline")
  local crlf = hooks.split_lines("a\r\nb")
  eq(#crlf, 2, "crlf count")
  eq(crlf[1], "a", "crlf line 1")
  eq(crlf[2], "b", "second line")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(#hooks.split_lines(""), 0, "empty lines")
  eq(hooks.count_lines(""), 0, "empty count")
  eq(#hooks.split_lines("only"), 1, "single line")
  eq(hooks.count_lines("only"), 1, "single count")
end

-- The embedded analyzer emits validated rows for a small C fixture.
function Test_CFamily_AnalyzeRows()
  local status, rows = hooks.analyze("c", "int Probe(void) { return 0; }\n#define MAX_ITEMS 10\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 2, "expected at least two rows, got " .. tostring(#rows))
  eq(rows[1][1], "func", "first kind")
  eq(rows[1][2], "Probe", "first name")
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

-- Registration is gated on the host index API and exposes the contract ops.
function Test_CFamily_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "c-family", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- An unfinished declaration marks the file partial without losing earlier declarations.
function Test_CFamily_Partial()
  local status, rows = hooks.analyze("c", [[int kept(void) { return 1; }
int unfinished(void) {
]], 100)
  eq(status, "partial", "unfinished declaration status")
  eq(rows[1][2], "kept", "confirmed declaration")
end

-- Comment and string contents must not produce declarations.
function Test_CFamily_FalsePositives()
  local status, rows = hooks.analyze("c", [[/* int hiddenComment(void) { return 0; } */
static const char *message = "int hiddenString(void) { return 0; }";
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 0, "declaration count")
end

-- EOF: "main_test.lua"
