-- File: "main_test.lua"

local hooks = _index_bash

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_Bash_Classify()
  eq(hooks.classify("scripts/build.sh"), "bash", "sh")
  eq(hooks.classify("lib/util.bash"), "bash", "bash")
  eq(hooks.classify("A.SH"), "bash", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "bash,sh", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- classify probes the shebang of extensionless files; extension wins over it.
function Test_Bash_ClassifyShebang()
  eq(hooks.classify("scripts/hook", "#!/bin/sh\necho ok\n"), "bash", "sh shebang")
  eq(hooks.classify("scripts/hook", "#!/bin/bash\necho ok\n"), "bash", "bash shebang")
  eq(hooks.classify("scripts/hook", "#!/usr/bin/env bash\necho ok\n"), "bash", "env bash")
  eq(hooks.classify("scripts/hook", "#!/usr/bin/env sh\necho ok\n"), "bash", "env sh")
  eq(hooks.classify("scripts/hook", "#!/bin/sh\r\necho ok\n"), "bash", "sh crlf")
  eq(hooks.classify("scripts/hook", "#!/bin/shx\necho ok\n"), nil, "sh prefix rejected")
  eq(hooks.classify("scripts/hook", "#!/usr/bin/env python3\n"), nil, "foreign shebang")
  eq(hooks.classify("scripts/hook", "plain text\n"), nil, "no shebang")
  eq(hooks.classify("scripts/hook", ""), nil, "empty content")
  eq(hooks.classify("scripts/hook"), nil, "no content")
  eq(hooks.classify("scripts/build.sh", "#!/usr/bin/env python3\n"), "bash",
    "known extension wins over shebang")
  eq(hooks.classify(nil, "#!/bin/sh\n"), nil, "non-string path")
end

-- line helpers and the embedded analyzer agree on a small Bash fixture.
function Test_Bash_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("bash",
    "helper() { echo ok; }\nProbe() { helper; }\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 2, "expected at least two rows, got " .. tostring(#rows))
  eq(rows[1][1], "func", "first kind")
  eq(rows[1][2], "helper", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 1, "first end")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].owner, "", "normalized ownerless declaration")
  eq(normalized[1].kind, "func", "normalized kind")
  eq(normalized[1].finish, 1, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Declaration commands accept flags, compound values and simple word lists.
function Test_Bash_PrefixedAssignments()
  local status, rows = hooks.analyze("bash", [[export A=1 B=2
readonly C=3
worker() {
  local x=$(printf '%s' 'hidden=1')
  declare -g -r D=4
  local -a arr=(1 2)
  declare -A map=([k]=v)
  export -- E=4
  export F='quoted fake=1' ignored=2
  export NO_VALUE
  declare -f worker
  echo "export hidden=1"
}
]], 100)
  eq(status, "complete", "analyzer status")
  local expected = {"A:1", "B:1", "C:2", "x:4", "D:5", "arr:6", "map:7", "E:8", "F:9"}
  eq(#rows, #expected + 1, "row count")
  for i, want in ipairs(expected) do
    eq(rows[i][1], "var", "row kind")
    eq(rows[i][2] .. ":" .. rows[i][4], want, "assignment")
    eq(rows[i][4], rows[i][5], "single-line assignment")
  end
  eq(rows[#rows][1], "func", "function kind")
  eq(rows[#rows][4], 3, "function start")
  eq(rows[#rows][5], 13, "function end")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Bash_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "bash", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- An unfinished declaration marks the file partial without losing earlier declarations.
function Test_Bash_Partial()
  local status, rows = hooks.analyze("bash", [[kept() { echo ok; }
unfinished() {
]], 100)
  eq(status, "partial", "unfinished declaration status")
  eq(rows[1][2], "kept", "confirmed declaration")
end

-- Comment and string contents must not produce declarations.
function Test_Bash_FalsePositives()
  local status, rows = hooks.analyze("bash", [[# hiddenComment() { :; }
printf '%s\n' '
hiddenString() { :; }
'
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 0, "declaration count")
end

-- EOF: "main_test.lua"
