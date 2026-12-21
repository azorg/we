// File: "doc.go"

// Package proxy implements parsing, validation and transport construction for
// HTTP and SOCKS5 LLM proxies using only the Go standard library.
//
// The package supports proxy URLs of the form
// http://[user:password@]host[:port] (default port 3128) and
// socks5://[user:password@]host[:port] (default port 1080). Anonymous proxies
// omit the userinfo component. Parsing is fail-closed and error messages never
// contain a proxy password or the full raw URL.
//
// The SOCKS5 client protocol adaptation in socks5.go is derived from the
// public cnet/pkg/proxy/socks5 package at revision
// ff43d2bd5d908f3ab5ea8395f32a034b3363a2ee, adapted to the local coding
// standard with no external dependencies.
package proxy

// EOF: "doc.go"
