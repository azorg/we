// File: "modelinfo.go"

// Package modelinfo describes the default compact local model that the
// we-minillm binary serves. The model is Qwen3-0.6B quantized to Q4_K_M
// (Apache-2.0 weights) from the unsloth GGUF mirror on Hugging Face.
package modelinfo

// Model describes one downloadable GGUF checkpoint.
type Model struct {
	// ID is the OpenAI-compatible model identifier served by we-minillm.
	ID string

	// Filename is the local file name under the models directory.
	Filename string

	// URL is the HTTPS download URL.
	URL string

	// SHA256 is the expected hex digest of the complete file.
	SHA256 string

	// Size is the expected file size in bytes.
	Size int64

	// ContextWindow is the default context length in tokens.
	ContextWindow int

	// License is the SPDX license identifier of the model weights.
	License string
}

// Default returns the default compact model descriptor.
func Default() Model {
	return Model{
		ID:            "qwen3-0.6b",
		Filename:      "Qwen3-0.6B-Q4_K_M.gguf",
		URL:           "https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf",
		SHA256:        "ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a",
		Size:          396705472,
		ContextWindow: 8192,
		License:       "Apache-2.0",
	}
}

// EOF: "modelinfo.go"
