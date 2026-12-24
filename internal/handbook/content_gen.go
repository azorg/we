// File: "content_gen.go"

package handbook

import "embed"

// contentFS embeds the generated bilingual handbook content (layer-1 topics,
// layer-2 documents, man pages and the glossary alias table).
//
//go:embed content
var contentFS embed.FS

// EOF: "content_gen.go"
