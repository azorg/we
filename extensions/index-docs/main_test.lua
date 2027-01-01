-- File: "main_test.lua"

local hooks = _index_docs

local function eq(actual, expected, label)
  assert(actual == expected,
    (label or "value") .. ": expected " .. tostring(expected) .. ", got " .. tostring(actual))
end

-- classify resolves the analyzer language from the owned extensions only.
function Test_Docs_Classify()
  eq(hooks.classify("README.md"), "markdown", "md")
  eq(hooks.classify("GUIDE.markdown"), "markdown", "markdown")
  eq(hooks.classify("components.mdx"), "markdown", "mdx")
  for _, section in ipairs({"2", "4", "6", "9"}) do
    eq(hooks.classify("doc/tool." .. section), "man", "man " .. section)
  end
  eq(hooks.classify("notes.TXT"), "txt", "uppercase txt")
  eq(hooks.classify("doc/we.1"), "man", "man 1")
  eq(hooks.classify("doc/we.8"), "man", "man 8")
  eq(hooks.classify("main.go"), nil, "foreign extension")
  eq(hooks.classify("Makefile"), nil, "no extension")
  eq(hooks.classify(nil), nil, "non-string")
  eq(table.concat(hooks.extensions(), ","), "1,2,3,4,5,6,7,8,9,markdown,md,mdx,txt", "extensions")
  eq(hooks.version, tostring(hooks.version), "version is a string")
  eq(hooks.max_rows, 220000, "max rows")
end

-- split_lines and count_lines agree on LF, CRLF and missing newlines.
function Test_Docs_SplitLines()
  local lines = hooks.split_lines("one\ntwo\n")
  eq(#lines, 2, "trailing newline count")
  eq(lines[1], "one", "line 1")
  eq(lines[2], "two", "line 2")
  eq(hooks.count_lines("one\ntwo\n"), 2, "count trailing newline")
  local crlf = hooks.split_lines("a\r\nb")
  eq(#crlf, 2, "crlf count")
  eq(crlf[1], "a", "crlf line 1")
  eq(hooks.count_lines("a\r\nb"), 2, "count missing newline")
  eq(#hooks.split_lines(""), 0, "empty lines")
  eq(hooks.count_lines(""), 0, "empty count")
  eq(#hooks.split_lines("only"), 1, "single line")
  eq(hooks.count_lines("only"), 1, "single count")
end

-- Markdown analysis handles ATX, setext, fences and unclosed fences.
function Test_Docs_Markdown()
  local status, rows = hooks.analyze("markdown",
    "# Project\n\nintro\n\n## Install\n\nsteps\n", 100, "README.md")
  eq(status, "complete", "analyzer status")
  eq(#rows, 3, "row count")
  eq(rows[1].kind, "doc", "doc kind")
  eq(rows[1].name, "Project", "doc title")
  eq(rows[1].start, 1, "doc start")
  eq(rows[1]["end"], 7, "doc end")
  eq(rows[2].kind, "section", "first section kind")
  eq(rows[2].name, "Project", "first section name")
  eq(rows[2].level, 1, "first section level")
  eq(rows[2]["end"], 7, "first section end")
  eq(rows[3].kind, "section", "section kind")
  eq(rows[3].name, "Install", "section name")
  eq(rows[3].level, 2, "section level")
  eq(rows[3].start, 5, "section start")
  eq(rows[3]["end"], 7, "section end")

  local fenced, frows = hooks.parse_markdown(
    "Title\n=====\n\n```\n# not a heading\n```\n\nSub\n---\n", "x.md")
  eq(fenced, "complete", "fenced status")
  eq(#frows, 3, "fenced row count")
  eq(frows[1].name, "Title", "setext doc title")
  eq(frows[2].name, "Title", "setext level 1")
  eq(frows[2].level, 1, "level 1")
  eq(frows[2]["end"], 9, "level 1 end")
  eq(frows[3].name, "Sub", "setext level 2")
  eq(frows[3].level, 2, "level 2")
  eq(frows[3]["end"], 9, "level 2 end")

  local closed, crows = hooks.parse_markdown("## A ##\ntext\n", "a.md")
  eq(closed, "complete", "closed status")
  eq(crows[1].name, "A", "closing hashes stripped")
  eq(crows[2].name, "A", "closing hashes section")

  local partial, prows = hooks.analyze("markdown", "# Cut\n\n```\nkept\n", 100, "cut.md")
  eq(partial, "partial", "unclosed fence status")
  eq(#prows, 2, "unclosed fence rows")
  eq(prows[1].name, "Cut", "unclosed fence title")
  eq(prows[2]["end"], 4, "unclosed fence section end")

  -- A backtick run with a backtick in its info string is inline text, not a
  -- fence opener (CommonMark); the following fenced block stays balanced.
  local inline, irows = hooks.parse_markdown(
    "## Info\n\n```` ```mermaid ```` and more\n\n```bash\necho ok\n```\n\n## Next\n", "i.md")
  eq(inline, "complete", "inline backticks are not a fence")
  eq(irows[2].name, "Info", "inline info section")
  eq(irows[2]["end"], 8, "inline info section end")
  eq(irows[3].name, "Next", "section after inline info")

  local ok = pcall(hooks.normalize_rows,
    {{kind = "section", name = "x", start = 2, ["end"] = 1, level = 2}})
  eq(ok, false, "reversed range rejected")
end

-- JSX component markup does not hide the next Markdown heading in MDX.
function Test_Docs_MDX()
  local path = "components.mdx"
  local status, rows = hooks.analyze(hooks.classify(path), [[
# Components

<Note tone={"info"}>
  <Badge />
</Note>

## Usage
]], 100, path)
  eq(status, "complete", "MDX status")
  eq(#rows, 3, "MDX row count")
  eq(rows[3].name, "Usage", "heading after JSX")
end

-- TXT and man files yield one document row; registration is host gated.
function Test_Docs_TextAndRegistryGating()
  local status, rows = hooks.analyze("txt", "\n  Notes title  \nbody\n", 100, "notes.txt")
  eq(status, "complete", "txt status")
  eq(#rows, 1, "txt row count")
  eq(rows[1].kind, "doc", "txt kind")
  eq(rows[1].name, "Notes title", "txt title")
  eq(rows[1].start, 1, "txt start")
  eq(rows[1]["end"], 3, "txt end")

  local manStatus, manRows = hooks.analyze("man", "\nWE(1)\n\nNAME\n  we - tool\n", 100, "doc/we.1")
  eq(manStatus, "complete", "man status")
  eq(#manRows, 1, "man row count")
  eq(manRows[1].name, "WE(1)", "man title")
  eq(manRows[1]["end"], 5, "man end")

  local _, fallback = hooks.analyze("txt", "\n\n", 100, "notes.txt")
  eq(fallback[1].name, "notes.txt", "basename fallback")

  local saved = we
  we = {}
  eq(hooks.register_provider(), false, "no host index API")
  local captured
  we = {index = {register = function(decl) captured = decl end}}
  eq(hooks.register_provider(), true, "host index API present")
  eq(captured.id, "docs", "registered id")
  eq(captured.contract, 1, "registered contract")
  eq(type(captured.build), "function", "build handler")
  eq(type(captured.query), "function", "query handler")
  eq(type(captured.status), "function", "status handler")
  we = saved
end

-- HTML comment blocks and inline code must not be confused with headings.
function Test_Docs_CommentAndCodeHeadings()
  local status, rows = hooks.analyze("markdown", [[# Visible

<!--
# HiddenComment
```
-->

`# HiddenString`

## Next
]], 100, "comments.md")
  eq(status, "complete", "comment with a fence marker")
  eq(#rows, 3, "document and visible headings")
  eq(rows[2].name, "Visible", "first heading")
  eq(rows[3].name, "Next", "heading after comment")

  local partial, confirmed = hooks.analyze("markdown", "# Kept\n\n<!--\n# Hidden\n", 100, "open.md")
  eq(partial, "partial", "unclosed comment")
  eq(#confirmed, 2, "document and visible heading")
  eq(confirmed[2].name, "Kept", "confirmed heading")
end

-- EOF: "main_test.lua"
