// File: "doc.go"

// Package mcpbrowser is the shared core of the external browser MCP servers
// (we-mcp-firefox and we-mcp-chromium): the stdio Model Context Protocol
// server, the browser lifecycle (launch or attach, profile, screenshots),
// the page helpers (snapshot, click, type, evaluate, wait) and a WebSocket
// client. Protocol specifics live in the small Driver/Session implementations
// of the separate server modules (WebDriver BiDi for Firefox, CDP for
// Chromium).
//
// The package is not linked into the we executable: only the external MCP
// server modules import it.
package mcpbrowser

// EOF: "doc.go"
