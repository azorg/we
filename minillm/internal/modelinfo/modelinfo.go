// File: "modelinfo.go"

// Package modelinfo describes the compact local models that the we-minillm
// binary downloads and serves. The default model is Qwen3-0.6B quantized to
// Q4_K_M (Apache-2.0 weights) from the unsloth GGUF mirror on Hugging Face;
// larger Qwen3 models from the same mirror are offered as opt-in downloads.
package modelinfo

// DefaultID is the identifier of the default compact model.
const DefaultID = "qwen3-0.6b"

// DefaultContextWindow is the default serving context length in tokens.
const DefaultContextWindow = 16384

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

// catalog lists every downloadable model in presentation order with the
// default model first.
func catalog() []Model {
	return []Model{
		{
			ID:            DefaultID,
			Filename:      "Qwen3-0.6B-Q4_K_M.gguf",
			URL:           "https://huggingface.co/unsloth/Qwen3-0.6B-GGUF/resolve/main/Qwen3-0.6B-Q4_K_M.gguf",
			SHA256:        "ac2d97712095a558e31573f62f466a3f9d93990898b0ec79d7c974c1780d524a",
			Size:          396705472,
			ContextWindow: DefaultContextWindow,
			License:       "Apache-2.0",
		},
		{
			ID:            "qwen3-1.7b",
			Filename:      "Qwen3-1.7B-Q4_K_M.gguf",
			URL:           "https://huggingface.co/unsloth/Qwen3-1.7B-GGUF/resolve/main/Qwen3-1.7B-Q4_K_M.gguf",
			SHA256:        "b139949c5bd74937ad8ed8c8cf3d9ffb1e99c866c823204dc42c0d91fa181897",
			Size:          1107409472,
			ContextWindow: DefaultContextWindow,
			License:       "Apache-2.0",
		},
		{
			ID:            "qwen3-4b",
			Filename:      "Qwen3-4B-Q4_K_M.gguf",
			URL:           "https://huggingface.co/unsloth/Qwen3-4B-GGUF/resolve/main/Qwen3-4B-Q4_K_M.gguf",
			SHA256:        "f6f851777709861056efcdad3af01da38b31223a3ba26e61a4f8bf3a2195813a",
			Size:          2497281312,
			ContextWindow: DefaultContextWindow,
			License:       "Apache-2.0",
		},
	}
}

// Default returns the default compact model descriptor.
func Default() Model {
	return catalog()[0]
}

// Models returns the full download catalog with the default model first.
func Models() []Model {
	return catalog()
}

// Lookup returns the catalog model with the given identifier.
func Lookup(id string) (Model, bool) {
	for _, m := range catalog() {
		if m.ID == id {
			return m, true
		}
	}
	return Model{}, false
}

// IDForFile returns the catalog model identifier whose Filename equals name,
// or "" when the file name is not part of the catalog.
func IDForFile(name string) string {
	for _, m := range catalog() {
		if m.Filename == name {
			return m.ID
		}
	}
	return ""
}

// EOF: "modelinfo.go"
