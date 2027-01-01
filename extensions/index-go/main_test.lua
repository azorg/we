-- File: "main_test.lua"

local hooks = _index_go

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

local function find_row(rows, name)
  for _, row in ipairs(rows) do
    if row[2] == name then
      return row
    end
  end
  return nil
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_Go_Classify()
  eq(hooks.classify("main.go"), "go", "go")
  eq(hooks.classify("pkg/Util.GO"), "go", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("src/lib.rs"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  eq(table.concat(hooks.extensions(), ","), "go", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- split_lines and count_lines agree on LF, CRLF and missing newlines.
function Test_Go_SplitLines()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("one\ntwo\n"), 2, "count trailing newline")
  local crlf = hooks.split_lines("a\r\nb")
  eq(#crlf, 2, "crlf count")
  eq(crlf[1], "a", "crlf line 1")
  eq(crlf[2], "b", "second line")
  eq(#hooks.split_lines(""), 0, "empty lines")
  eq(hooks.count_lines(""), 0, "empty count")
end

local goFixture = [[package main

import "fmt"

// func ignored() {}
const (
	Max = 10
	Min = 1
)

var Global = []int{1, 2}

type Config struct {
	Name string
}

type Runner interface {
	Run() error
}

func helper(x int) int {
	s := "func in string {"
	return x + 1
}

func (c *Config) Name2() string {
	return c.Name
}

func Assembly(a, b int) (r int)
]]

-- The analyzer emits validated func, method, type, const and var rows and
-- ignores keywords in comments and strings.
function Test_Go_AnalyzeDeclarations()
  local status, rows, pkg = hooks.parse("go", goFixture, 1000)
  eq(status, "complete", "analyzer status")
  eq(pkg, "main", "package name")
  assert(find_row(rows, "ignored") == nil, "comment declaration emitted")
  local max = find_row(rows, "Max")
  assert(max ~= nil, "const Max missing")
  eq(max[1], "const", "Max kind")
  eq(max[4], 7, "Max start")
  eq(max[5], 7, "Max end")
  local min = find_row(rows, "Min")
  assert(min ~= nil, "const Min missing")
  eq(min[1], "const", "Min kind")
  local global = find_row(rows, "Global")
  assert(global ~= nil, "var Global missing")
  eq(global[1], "var", "Global kind")
  eq(global[4], 11, "Global start")
  eq(global[5], 11, "Global end")
  local config = find_row(rows, "Config")
  assert(config ~= nil, "type Config missing")
  eq(config[1], "type", "Config kind")
  eq(config[4], 13, "Config start")
  eq(config[5], 15, "Config end")
  local runner = find_row(rows, "Runner")
  assert(runner ~= nil, "type Runner missing")
  eq(runner[1], "type", "Runner kind")
  eq(runner[4], 17, "Runner start")
  eq(runner[5], 19, "Runner end")
  local helper = find_row(rows, "helper")
  assert(helper ~= nil, "func helper missing")
  eq(helper[1], "func", "helper kind")
  eq(helper[3], "", "helper owner")
  eq(helper[4], 21, "helper start")
  eq(helper[5], 24, "helper end")
  local name2 = find_row(rows, "Name2")
  assert(name2 ~= nil, "method Name2 missing")
  eq(name2[1], "method", "Name2 kind")
  eq(name2[3], "Config", "Name2 owner")
  eq(name2[4], 26, "Name2 start")
  eq(name2[5], 28, "Name2 end")
  local assembly = find_row(rows, "Assembly")
  assert(assembly ~= nil, "bodyless func missing")
  eq(assembly[1], "func", "Assembly kind")
  eq(assembly[4], 30, "Assembly start")
  eq(assembly[5], 30, "Assembly end")
  local analyzed_status, analyzed_rows = hooks.analyze("go", goFixture, 1000)
  eq(analyzed_status, "complete", "analyze status")
  assert(#analyzed_rows == #rows, "analyze row count")
  eq(hooks.normalize_rows({name2})[1].owner, "Config", "normalized method owner")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].kind, "const", "normalized kind")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  local groupStatus, groupRows = hooks.analyze("go",
    "package p\ntype (\n\tA int\n\tB struct {\n\t\tX int\n\t}\n)\nvar (\n\tX, Y = 1, 2\n\tZ = 3\n)\n", 100)
  eq(groupStatus, "complete", "group status")
  local ta = find_row(groupRows, "A")
  assert(ta ~= nil, "type group A missing")
  eq(ta[1], "type", "A kind")
  eq(ta[4], 3, "A start")
  eq(ta[5], 3, "A end")
  local tb = find_row(groupRows, "B")
  assert(tb ~= nil, "type group B missing")
  eq(tb[4], 4, "B start")
  eq(tb[5], 6, "B end")
  local gx = find_row(groupRows, "X")
  assert(gx ~= nil, "var group X missing")
  eq(gx[1], "var", "X kind")
  eq(gx[4], 9, "X start")
  local gy = find_row(groupRows, "Y")
  assert(gy ~= nil, "var group Y missing")
  eq(gy[4], 9, "Y start")
  local gz = find_row(groupRows, "Z")
  assert(gz ~= nil, "var group Z missing")
  eq(gz[4], 10, "Z start")
end

-- Direct interface methods carry the interface owner and full signature range.
function Test_Go_InterfaceMethods()
  local status, rows = hooks.analyze("go", [[package p

type Reader interface{ Read(p []byte) (int, error) }
type (
  Combined[T any] interface {
    Reader; io.Closer
    Generic[T]
    ~int | ~string
    (Reader)
    chan (T)
    interface{ Hidden() }
    Close() error; Flush()
    Transform(
      f func(T) T,
    ) *
      interface{ HiddenResult() }
  }
  Array [N]interface{ HiddenArray() }
)
]], 100)
  eq(status, "complete", "interface status")
  local want = {
    {"type", "Reader", "", 3, 3},
    {"method", "Read", "Reader", 3, 3},
    {"type", "Combined", "", 5, 17},
    {"method", "Close", "Combined", 12, 12},
    {"method", "Flush", "Combined", 12, 12},
    {"method", "Transform", "Combined", 13, 16},
    {"type", "Array", "", 18, 18},
  }
  eq(#rows, #want, "interface row count")
  for i, expected in ipairs(want) do
    eq(table.concat(rows[i], ":"), table.concat(expected, ":"), "interface row " .. i)
  end
end

-- Parameter constraints must not hide methods or turn array elements into owners.
function Test_Go_InterfaceConstraintTypes()
  local status, rows = hooks.analyze("go", [[package p

type Queue[T *int,] interface { Push(T) }
type Number[T ~int] interface { Add(T) }
type Constrained[T interface{ Hidden() }] interface { Use(T) }
type Slice[E any, T []E] interface { Append(T) }
type Mapping[K comparable, V any, T map[K]V] interface { Set(T) }
type Channel[T chan int] interface { Send(T) }
type Receiver[T <-chan int] interface { Receive(T) }
type Struct[T struct{ X int }] interface { Store(T) }
type Function[T func(int) int] interface { Apply(T) }
type PointerSlice[T *[]int] interface { Load(T) }
const N = 2
type Array [N * N]interface{ HiddenArray() }
]], 100)
  eq(status, "complete", "constraint status")
  local want = {
    "method:Push:Queue:3:3", "method:Add:Number:4:4", "method:Use:Constrained:5:5",
    "method:Append:Slice:6:6", "method:Set:Mapping:7:7", "method:Send:Channel:8:8",
    "method:Receive:Receiver:9:9", "method:Store:Struct:10:10", "method:Apply:Function:11:11",
    "method:Load:PointerSlice:12:12",
  }
  local methods = {}
  for _, row in ipairs(rows) do
    if row[1] == "method" then methods[#methods + 1] = table.concat(row, ":") end
  end
  eq(table.concat(methods, "\n"), table.concat(want, "\n"), "constraint methods")
end

-- Incomplete input is marked partial.
function Test_Go_Partial()
  local status, rows = hooks.analyze("go", "package main\n\nfunc broken() {\n", 100)
  eq(status, "partial", "unclosed body")
  local broken = find_row(rows, "broken")
  assert(broken ~= nil, "broken record missing")
  eq(broken[5], 3, "broken end")
  local raw = hooks.analyze("go", "package main\nvar s = `open\n", 100)
  eq(raw, "partial", "unclosed raw string")
  local comment = hooks.analyze("go", "package main\n/* open\n", 100)
  eq(comment, "partial", "unclosed block comment")
  local group = hooks.analyze("go", "package main\nconst (\n\tA = 1\n", 100)
  eq(group, "partial", "unclosed const group")
  local extra = hooks.analyze("go", "package main\n}\n", 100)
  eq(extra, "partial", "unbalanced closing brace")
end

-- The map helper groups files rows by directory into package records.
function Test_Go_MapPackages()
  local files = {
    {path = "main.go", pkg = "main"},
    {path = "pkg/util.go", pkg = "util"},
    {path = "pkg/util_test.go", pkg = "util"},
  }
  local records = hooks.map_packages(files, "", 10)
  eq(#records, 2, "package count")
  eq(records[1].path, ".", "root package path")
  eq(records[1].name, "main", "root package name")
  eq(records[1].kind, "package", "root package kind")
  eq(records[1].start, 0, "root package start")
  eq(records[1]["end"], 0, "root package end")
  eq(records[1].language, "go", "package language")
  eq(records[2].path, "pkg", "sub package path")
  eq(records[2].name, "util", "sub package name")
  local filtered = hooks.map_packages(files, "util", 10)
  eq(#filtered, 1, "filtered count")
  eq(filtered[1].path, "pkg", "filtered path")
  local dirFiltered = hooks.map_packages(files, "main", 10)
  eq(#dirFiltered, 1, "dir filtered count")
  eq(dirFiltered[1].path, ".", "dir filtered path")
  eq(#hooks.map_packages(files, "", 1), 1, "map limit")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Go_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "go", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- EOF: "main_test.lua"
