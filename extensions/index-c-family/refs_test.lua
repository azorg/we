-- File: "refs_test.lua"

-- Compare the query path against split-and-find, including the facade's extra match.
function Test_CFamily_RefsLiteralLines()
  local store = require("store")
  local fixtures = {
    ["a.c"] = "",
    ["b.c"] = "\n[.] [.]\r\nleft\r\nright\n \t \r\n\r\r\nlast\r",
    ["c.c"] = "[.]\n.\n[.]\r\n[.]\n",
    ["d.c"] = "[.]",
  }
  local paths = {"a.c", "b.c", "c.c", "d.c"}
  local scanned, indexed = {}, {}
  for _, path in ipairs(paths) do
    scanned[#scanned + 1] = {path = path, size = #fixtures[path], mtime = 1, sha256 = path}
    indexed[path] = {size = #fixtures[path], mtime = 1, sha = path, language = "c", status = "complete"}
  end
  indexed["d.c"].status = "skipped"
  store.ensure_schema = function() end
  store.read_meta = function() return {state = "ready", version = _index_c_family.version} end
  store.load_files = function() return indexed end
  store.summary = function() return {partial = 0} end
  store.refs_page = function(last)
    for i, path in ipairs(paths) do
      if path > last then
        return {{path = path, status = indexed[path].status, language = "c"}}, i < #paths
      end
    end
    return {}, false
  end
  local provider, reads
  we = {index = {
    register = function(value) provider = value end,
    workspace = {
      scan = function() return {files = scanned} end,
      fingerprint = function() return {files = scanned} end,
      read = function(path)
        assert(indexed[path].status ~= "skipped", "skipped file read")
        reads[#reads + 1] = path
        return fixtures[path]
      end,
    },
  }}
  assert(_index_c_family.register_provider())
  for _, literal in ipairs({"", "absent", "[.]", "[.] ", " \t ", "\n", "\r", "\r\n", "left\r\nright", "last\r", "last"}) do
    local expected = {}
    if literal ~= "" then
      for _, path in ipairs(paths) do
        if indexed[path].status ~= "skipped" then
          for no, line in ipairs(_index_c_family.split_lines(fixtures[path])) do
            if line:find(literal, 1, true) then
              expected[#expected + 1] = {path = path, line = no}
            end
          end
        end
      end
    end
    for _, limit in ipairs({1, 2, 500}) do
      reads = {}
      local reply = provider.query({action = "refs", query = literal, limit = limit})
      assert(reply.status == "complete" and reply.truncated == false)
      assert(#reply.records == math.min(#expected, limit + 1), "unexpected count for " .. literal)
      for i, row in ipairs(reply.records) do
        assert(row.path == expected[i].path and row.line == expected[i].line, "unexpected anchor")
        assert(row.start == row.line and row["end"] == row.line and row.name == literal and
          row.kind == "ref" and row.language == "c", "unexpected record")
      end
      if literal == "" then
        assert(#reads == 0, "empty query read files")
      elseif literal == "[.]" and limit == 1 then
        assert(table.concat(reads, ",") == "a.c,b.c,c.c", "unexpected capped read order")
      end
    end
  end
end

-- EOF: "refs_test.lua"
