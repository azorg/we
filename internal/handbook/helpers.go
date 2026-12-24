// File: "helpers.go"

package handbook

import (
	"fmt"
	"strings"
)

// ListMarkdown renders the topic and document list as markdown for the TUI
// and CLI helpers.
func ListMarkdown(lang string) string {
	lang = normalizeLang(lang)
	hint := "Use `/handbook <topic>` or `/handbook search <query>`."
	if lang == "ru" {
		hint = "Используйте `/handbook <тема>` или `/handbook search <запрос>`."
	}
	var b strings.Builder
	b.WriteString("# we handbook\n\n")
	b.WriteString(hint + "\n\n")
	for _, e := range List(lang) {
		fmt.Fprintf(&b, "- `%s` (%s) — %s", e.ID, e.Kind, e.Title)
		if e.Summary != "" {
			fmt.Fprintf(&b, ": %s", e.Summary)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// SearchMarkdown renders search hits as markdown.
func SearchMarkdown(lang, query string, limit int) string {
	lang = normalizeLang(lang)
	title := "Handbook search: " + query
	if lang == "ru" {
		title = "Поиск по справочнику: " + query
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n\n")
	hits := Search(lang, query, limit)
	if len(hits) == 0 {
		if lang == "ru" {
			b.WriteString("Ничего не найдено. Уточните запрос или откройте список тем `/handbook`.\n")
		} else {
			b.WriteString("No matches. Refine the query or open the topic list with `/handbook`.\n")
		}
		return b.String()
	}
	for _, h := range hits {
		fmt.Fprintf(&b, "## `%s` — %s\n\n", h.ID, h.Title)
		for _, line := range h.Lines {
			fmt.Fprintf(&b, "- %s\n", line)
		}
		b.WriteString("\n")
	}
	return b.String()
}

// EOF: "helpers.go"
