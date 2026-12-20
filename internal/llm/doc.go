// File: "doc.go"

// Package llm implements LLM provider clients for We Extend.
//
// Adapters cover the Anthropic Messages API, OpenAI-compatible endpoints,
// Google Generative AI and Ollama. Requests are plain JSON over HTTPS;
// provider selection, base URLs, models and credentials come from
// configuration, flags or environment.
//
// The package is transport-only: it does not read configuration files,
// persist sessions, or log secrets. Callers supply credentials and model
// selection and should not include API keys in error messages or logs.
package llm

// EOF: "doc.go"
