-- File: "main_test.lua"

local hooks = _index_rust

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_Rust_Classify()
  eq(hooks.classify("src/lib.rs"), "rust", "rs")
  eq(hooks.classify("a.RS"), "rust", "uppercase")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify(nil), nil, "non-string")
  local exts = hooks.extensions()
  eq(table.concat(exts, ","), "rs", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- split_lines and count_lines agree on LF, CRLF and missing newlines.
function Test_Rust_SplitLines()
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

-- The embedded analyzer emits validated rows for a small Rust fixture.
function Test_Rust_AnalyzeRows()
  local status, rows = hooks.analyze("rust",
    "pub fn helper(x: i32) -> i32 { x + 1 }\npub struct Probe { pub v: i32 }\n", 100)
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
  local partial = hooks.analyze("rust", "fn kept() {}\nconst VALUE: i32 =", 100)
  eq(partial, "partial", "partial status")
  local ok = pcall(hooks.normalize_rows, {{"func", "", "", 1, 1}})
  eq(ok, false, "empty name rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 2, 1}})
  eq(ok, false, "reversed range rejected")
  ok = pcall(hooks.normalize_rows, {{"func", "x", "", 0, 1}})
  eq(ok, false, "zero start rejected")
end

-- Item declarations keep their owners and ranges without opening macro token trees.
function Test_Rust_ItemKinds()
  local status, rows = hooks.analyze("rust", [[
pub type Alias<T> = Vec<T>;
pub union Bits { a: u32, b: f32 }
impl Bits {
  const COUNT: usize = if 1 < 2 { 1 } else { 2 };
  pub const fn kept() {}
}
extern "C" { static mut GLOBAL: i32; }
/// Public macro.
macro_rules! exported {
  () => { fn not_declared() {} };
}
fn union() -> *const Bits { loop {} }
]], 100)
  eq(status, "complete", "item status")
  local expected = {
    {"type", "Alias", "", 1, 1},
    {"union", "Bits", "", 2, 2},
    {"const", "COUNT", "Bits", 4, 4},
    {"method", "kept", "Bits", 5, 5},
    {"var", "GLOBAL", "", 7, 7},
    {"macro", "exported", "", 8, 11},
    {"func", "union", "", 12, 12},
  }
  eq(#rows, #expected, "item count")
  for i, row in ipairs(expected) do
    for j, value in ipairs(row) do
      eq(rows[i][j], value, "item " .. i .. " field " .. j)
    end
  end

  local partial, kept = hooks.analyze("rust", "const A: i32 = 1; macro_rules! cut {", 100)
  eq(partial, "partial", "unclosed macro status")
  eq(#kept, 1, "confirmed item count")
  eq(kept[1][2], "A", "confirmed const")
end

-- Registration is gated on the host index API and exposes the contract ops.
function Test_Rust_RegistryGating()
  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "rust", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- Comment and string contents must not produce declarations.
function Test_Rust_FalsePositives()
  local status, rows = hooks.analyze("rust", [[// fn hidden_comment() {}
const TEXT: &str = r#"
fn hidden_string() {}
"#;
]], 100)
  eq(status, "complete", "status with comments and strings")
  eq(#rows, 1, "declaration count")
  eq(rows[1][2], "TEXT", "real declaration")
end

-- EOF: "main_test.lua"
