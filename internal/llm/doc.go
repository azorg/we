// File: "doc.go"

// Package llm implements LLM provider clients for We Extend.
//
// The initial slice provides the OpenCode Go provider using the Anthropic
// Messages-compatible endpoint at
// opencode.ai/inference/go/anthropic. Requests are plain JSON over HTTPS and
// require both x-api-key and x-opencode-session headers.
//
// The package is transport-only: it does not read configuration files,
// persist sessions, or log secrets. Callers supply credentials and model
// selection and should not include API keys in error messages or logs.
package llm

// EOF: "doc.go"
