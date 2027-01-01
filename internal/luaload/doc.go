// File: "doc.go"

// Package luaload provides the sandboxed require loader for in-process Lua
// extensions (SPEC REQ-EXT-075).
//
// Modules resolve only inside the extension directory: names are relative
// slash-separated segments of [A-Za-z0-9_-], files are opened through an
// os.Root handle and must be regular files (symlinks are refused), each module
// and the total loaded size are bounded, the number of modules and the require
// nesting depth are bounded, circular dependencies are rejected and loaded
// modules are cached for the runtime lifetime. No bytecode, no paths outside
// the extension directory and no filesystem APIs beyond this loader are
// exposed to the Lua environment.
package luaload

// EOF: "doc.go"
