-- File: "main_test.lua"

local hooks = _index_kotlin

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_Kotlin_Classify()
  eq(hooks.classify("src/Main.kt"), "kotlin", "kt")
  eq(hooks.classify("A.KT"), "kotlin", "uppercase")
  eq(hooks.classify("build.gradle.kts"), "kotlin", "kts")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "kt,kts", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- line helpers and the embedded analyzer agree on a small Kotlin fixture.
function Test_Kotlin_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("kotlin",
    "class Probe {\n  fun run(): Int {\n    return 1\n  }\n}\n", 100)
  eq(status, "complete", "analyzer status")
  eq(#rows, 2, "row count")
  eq(rows[1][1], "class", "first kind")
  eq(rows[1][2], "Probe", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 5, "first end")
  eq(rows[2][1], "func", "second kind")
  eq(rows[2][2], "run", "second name")
  eq(rows[2][3], "Probe", "second owner")
  eq(rows[2][4], 2, "second start")
  eq(rows[2][5], 4, "second end")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].kind, "class", "normalized kind")
  eq(normalized[1].finish, 5, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- bodyless classes and extension functions keep their declared names.
function Test_Kotlin_Declarations()
  local status, rows = hooks.analyze("kotlin",
    "sealed class Shape\n"
    .. "data class Circle(val r: Double) : Shape()\n"
    .. "fun <T> List<T>.second(): T = this[1]\n", 100)
  eq(status, "complete", "status")
  eq(#rows, 3, "row count")
  eq(rows[1][1], "class", "base kind")
  eq(rows[1][2], "Shape", "base name")
  eq(rows[1][4], 1, "base start")
  eq(rows[1][5], 1, "base end")
  eq(rows[2][1], "class", "data class kind")
  eq(rows[2][2], "Circle", "data class name")
  eq(rows[2][4], 2, "data class start")
  eq(rows[2][5], 2, "data class end")
  eq(rows[3][1], "func", "extension kind")
  eq(rows[3][2], "second", "extension name")
  eq(rows[3][4], 3, "extension start")
  eq(rows[3][5], 3, "extension end")
  local incomplete, partial_rows = hooks.analyze("kotlin", "class Open {\n  fun x() {}\n", 100)
  eq(incomplete, "partial", "unclosed class marks partial")
  eq(#partial_rows, 1, "partial rows")
  eq(partial_rows[1][2], "x", "partial row name")
  local nested_status, nested = hooks.analyze("kotlin",
    "class Outer {\n"
    .. "  class Inner {\n"
    .. "    fun run() {}\n"
    .. "  }\n"
    .. "  fun top() {}\n"
    .. "}\n", 100)
  eq(nested_status, "complete", "nested status")
  eq(#nested, 4, "nested row count")
  eq(nested[2][2], "Inner", "nested class name")
  eq(nested[2][3], "Outer", "nested class owner")
  eq(nested[3][2], "run", "nested function name")
  eq(nested[3][3], "Inner", "nested function owner")
  eq(hooks.normalize_rows(nested)[3].owner, "Inner", "normalized nested function owner")
  eq(nested[4][3], "Outer", "outer function owner")
end

-- Secondary constructors and initializer blocks use function ranges and owners.
function Test_Kotlin_ConstructorsAndInit()
  local status, rows = hooks.analyze("kotlin", [[class Service(val id: Int) {
  private constructor() : this(0) {
    val localValue = 1
  }
  constructor(
    flag: Boolean
  )
  : this(1) {
  }
  init {
    val localValue = 2
    if (id == 0) {
      println("}")
    }
  }
  companion object Factory {
    init {
    }
  }
}
expect class Platform {
  constructor()
}
interface Outline {
  constructor()
}
fun outside() {
  constructor()
  init {}
}
]], 100)
  eq(status, "complete", "status")
  local expected = {
    "class:Service::1:20",
    "func:constructor:Service:2:4",
    "func:constructor:Service:5:9",
    "func:init:Service:10:15",
    "object:Factory:Service:16:19",
    "func:init:Factory:17:18",
    "class:Platform::21:23",
    "func:constructor:Platform:22:22",
    "interface:Outline::24:26",
    "func:constructor:Outline:25:25",
    "func:outside::27:30",
  }
  eq(#rows, #expected, "row count")
  for i, row in ipairs(rows) do
    eq(table.concat(row, ":"), expected[i], "row " .. i)
  end
end

-- A trailing colon keeps the constructor open through delegation and its body.
function Test_Kotlin_MultilineConstructor()
  local status, rows = hooks.analyze("kotlin", [[class Token(val x:Int) {
    constructor(s: String) :
    this(s.length) {
        println(s)
    }
    init { println(x) }
}
fun ok() {}
class Platform(x: Int) {
    constructor() :
        this(0)
}
]], 100)
  eq(status, "complete", "status")
  local want = {
    "class:Token::1:7", "func:constructor:Token:2:5", "func:init:Token:6:6", "func:ok::8:8",
    "class:Platform::9:12", "func:constructor:Platform:10:11",
  }
  local got = {}
  for i, row in ipairs(rows) do got[i] = table.concat(row, ":") end
  eq(table.concat(got, "\n"), table.concat(want, "\n"), "delegating constructors")
end

-- An unclosed initializer leaves only confirmed ranges in a partial outline.
function Test_Kotlin_UnclosedInit()
  local status, rows = hooks.analyze("kotlin",
    "class Open {\n  constructor() {}\n  init {\n    val localValue = 1\n", 100)
  eq(status, "partial", "status")
  eq(#rows, 1, "confirmed row count")
  eq(table.concat(rows[1], ":"), "func:constructor:Open:2:2", "confirmed constructor")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Kotlin_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "kotlin", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- Comment and string contents must not produce declarations.
function Test_Kotlin_FalsePositives()
  local status, rows = hooks.analyze("kotlin", [[// fun hiddenComment() {}
/* class HiddenBlock */
fun kept() = """
class HiddenString
"""
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 1, "declaration count")
  eq(rows[1][2], "kept", "real declaration")
end

-- EOF: "main_test.lua"
