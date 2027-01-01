-- File: "main_test.lua"

local hooks = _index_csharp

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extension only.
function Test_CSharp_Classify()
  eq(hooks.classify("src/App.cs"), "csharp", "cs")
  eq(hooks.classify("A.CS"), "csharp", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "cs", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- line helpers and the embedded analyzer agree on a small C# fixture.
function Test_CSharp_LinesAndRows()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("a\r\nb"), 2, "count crlf")
  eq(hooks.count_lines(""), 0, "empty count")
  local status, rows = hooks.analyze("csharp",
    "namespace N { class Probe { public int Run() { return 1; } } }\n", 100)
  eq(status, "complete", "analyzer status")
  assert(#rows >= 3, "expected at least three rows, got " .. tostring(#rows))
  eq(rows[1][1], "namespace", "first kind")
  eq(rows[1][2], "N", "first name")
  eq(rows[1][3], "", "first owner")
  eq(rows[1][4], 1, "first start")
  eq(rows[1][5], 1, "first end")
  local normalized = hooks.normalize_rows(rows)
  eq(normalized[1].owner, rows[1][3], "normalized owner")
  eq(normalized[1].kind, "namespace", "normalized kind")
  eq(normalized[1].finish, 1, "normalized end")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Additional type forms keep ranges, immediate owners, and member outlining.
function Test_CSharp_TypeDeclarations()
  local status, rows = hooks.analyze("csharp", [[namespace N {
  enum Mode {
    Off, On
  }
  class Container {
    public readonly ref struct Point {
      public int X { get; }
    }
    public record Person(string Name);
    public record class Item(int Id) {
      public void Run() {}
    }
    public record struct Key(int Id);
    public delegate T Handler<T>(T value)
      where T : class;
    public interface I { void M(); }
    private System.Action f = delegate { };
    private delegate*<void> pointer;
  }
}
]], 100)
  eq(status, "complete", "type declarations status")
  local want = {
    {"namespace", "N", "", 1, 20},
    {"enum", "Mode", "N", 2, 4},
    {"class", "Container", "N", 5, 19},
    {"struct", "Point", "Container", 6, 8},
    {"property", "X", "Point", 7, 7},
    {"record", "Person", "Container", 9, 9},
    {"record", "Item", "Container", 10, 12},
    {"method", "Run", "Item", 11, 11},
    {"record", "Key", "Container", 13, 13},
    {"delegate", "Handler", "Container", 14, 15},
    {"interface", "I", "Container", 16, 16},
    {"method", "M", "I", 16, 16},
  }
  eq(#rows, #want, "type declaration row count")
  for i, expected in ipairs(want) do
    eq(table.concat(rows[i], ":"), table.concat(expected, ":"), "type declaration row " .. i)
  end
end

-- A contextual record alias does not make its field uses into declarations.
function Test_CSharp_ContextualRecord()
  local status, rows = hooks.analyze("csharp", [[using record = System.Int32;

public class Number {
    public record Value = 3;
}

public record Person(string Name);
record struct Pair(int X);
]], 100)
  eq(status, "complete", "contextual record status")
  local want = {"class:Number::3:5", "record:Person::7:7", "record:Pair::8:8"}
  local got = {}
  for i, row in ipairs(rows) do got[i] = table.concat(row, ":") end
  eq(table.concat(got, "\n"), table.concat(want, "\n"), "contextual declarations")
end

-- An unfinished struct is partial and only completed declarations are emitted.
function Test_CSharp_PartialStruct()
  local status, rows = hooks.analyze("csharp", "enum Mode { A }\nstruct Open {\n", 100)
  eq(status, "partial", "unfinished struct status")
  eq(#rows, 1, "confirmed row count")
  eq(rows[1][2], "Mode", "confirmed declaration")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_CSharp_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "csharp", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- Comment and string contents must not produce declarations.
function Test_CSharp_FalsePositives()
  local status, rows = hooks.analyze("csharp", [[// class HiddenComment {}
class Visible {
    string text = "class HiddenString {}";
}
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 1, "declaration count")
  eq(rows[1][2], "Visible", "real declaration")
end

-- EOF: "main_test.lua"
