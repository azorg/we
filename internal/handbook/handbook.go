// File: "handbook.go"

package handbook

import (
	"io/fs"
	"path"
	"sort"
	"strings"

	"github.com/azorg/we/pkg/i18n"
)

// layer2Docs lists the embedded layer-2 documents in display order.
var layer2Docs = []struct {
	// id is the stable document identifier.
	id string

	// title is the localized title.
	title map[string]string

	// summary is the localized one-line description.
	summary map[string]string
}{
	{"manual", map[string]string{"ru": "Руководство по эксплуатации", "en": "User manual"},
		map[string]string{"ru": "Полное руководство по эксплуатации we (RU)", "en": "Complete we user manual (EN)"}},
	{"extensions", map[string]string{"ru": "Руководство автора расширений", "en": "Extension author guide"},
		map[string]string{"ru": "Внешние MCP-серверы, Lua/Go/Python, prompt и skill", "en": "External MCP servers, Lua/Go/Python, prompt and skill"}},
	{"extension-user-guide", map[string]string{"ru": "Руководство пользователя расширений", "en": "Extension user guide"},
		map[string]string{"ru": "Встроенные расширения-пилоты и способы их использования", "en": "Bundled pilot extensions and how to use them"}},
	{"faq", map[string]string{"ru": "Частые вопросы (FAQ)", "en": "FAQ"},
		map[string]string{"ru": "Короткие ответы на частые вопросы", "en": "Short answers to frequent questions"}},
	{"features", map[string]string{"ru": "Возможности и изюминки", "en": "Features"},
		map[string]string{"ru": "Перечень возможностей, отличий и достоинств", "en": "Feature, difference and advantage list"}},
	{"readme", map[string]string{"ru": "README", "en": "README"},
		map[string]string{"ru": "Обзор проекта и быстрый старт", "en": "Project overview and quick start"}},
	{"roadmap", map[string]string{"ru": "Дорожная карта", "en": "Roadmap"},
		map[string]string{"ru": "Хронология крупных целей продукта", "en": "Chronology of major product goals"}},
	{"man", map[string]string{"ru": "Man-страницы", "en": "Man pages"},
		map[string]string{"ru": "Справочные man-страницы we и подкоманд (RU/EN)", "en": "Reference man pages for we and subcommands (RU/EN)"}},
}

// Languages returns the supported handbook languages in display order.
func Languages() []string { return []string{"ru", "en"} }

// NormalizeLang returns "ru" or "en" for recognized raw values, else "".
func NormalizeLang(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "ru", "russian", "рус", "русский":
		return "ru"
	case "en", "english", "англ", "английский":
		return "en"
	default:
		return ""
	}
}

// ResolveLang resolves an explicit setting (auto/ru/en) with WE_LANG and
// locale fallback to "ru" or "en".
func ResolveLang(setting string) string {
	return string(i18n.Resolve(setting))
}

// normalizeLang maps empty or unknown values to the English fallback.
func normalizeLang(lang string) string {
	if l := NormalizeLang(lang); l != "" {
		return l
	}
	return "en"
}

// parseFrontMatter splits a leading YAML-like front matter block from body.
func parseFrontMatter(data string) (map[string]string, string) {
	meta := map[string]string{}
	if !strings.HasPrefix(data, "---\n") {
		return meta, data
	}
	rest := data[len("---\n"):]
	end := strings.Index(rest, "\n---\n")
	if end < 0 {
		return meta, data
	}
	block := rest[:end]
	body := rest[end+len("\n---\n"):]
	for _, line := range strings.Split(block, "\n") {
		key, val, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		key = strings.TrimSpace(key)
		val = strings.TrimSpace(val)
		if strings.HasPrefix(val, "[") && strings.HasSuffix(val, "]") {
			val = strings.TrimSpace(val[1 : len(val)-1])
		}
		meta[key] = val
	}
	return meta, body
}

// parseTags splits a comma-separated tag list.
func parseTags(raw string) []string {
	var out []string
	for _, part := range strings.Split(raw, ",") {
		if tag := strings.TrimSpace(part); tag != "" {
			out = append(out, tag)
		}
	}
	return out
}

// loadTopics reads and parses layer-1 topics for lang.
func loadTopics(lang string) []Topic {
	lang = normalizeLang(lang)
	dir := path.Join("content", lang, "topics")
	entries, err := fs.ReadDir(contentFS, dir)
	if err != nil {
		return nil
	}
	var topics []Topic
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		name := entry.Name()
		if !strings.HasSuffix(name, ".txt") && !strings.HasSuffix(name, ".md") {
			continue
		}
		data, err := fs.ReadFile(contentFS, path.Join(dir, name))
		if err != nil {
			continue
		}
		meta, body := parseFrontMatter(string(data))
		id := strings.TrimSpace(meta["id"])
		if id == "" {
			id = strings.TrimSuffix(strings.TrimSuffix(name, ".txt"), ".md")
			if i := strings.Index(id, "-"); i >= 0 {
				id = id[i+1:]
			}
		}
		topics = append(topics, Topic{
			ID:      id,
			Title:   strings.TrimSpace(meta["title"]),
			Summary: strings.TrimSpace(meta["summary"]),
			Tags:    parseTags(meta["tags"]),
			Content: strings.TrimSpace(body) + "\n",
		})
	}
	return topics
}

// Topics returns the layer-1 topics for lang in display order.
func Topics(lang string) []Topic {
	return loadTopics(lang)
}

// TopicsFor returns the layer-1 topics for a language argument with fallback.
func topicByID(lang, id string) (Topic, bool) {
	for _, t := range loadTopics(lang) {
		if t.ID == id {
			return t, true
		}
	}
	return Topic{}, false
}

// docs returns the layer-2 document entries for lang.
func docs(lang string) []Entry {
	lang = normalizeLang(lang)
	out := make([]Entry, 0, len(layer2Docs))
	for _, d := range layer2Docs {
		title := d.title[lang]
		if title == "" {
			title = d.title["en"]
		}
		summary := d.summary[lang]
		if summary == "" {
			summary = d.summary["en"]
		}
		out = append(out, Entry{ID: d.id, Title: title, Kind: "doc", Summary: summary})
	}
	return out
}

// List returns all layer-1 topics and layer-2 documents for lang.
func List(lang string) []Entry {
	lang = normalizeLang(lang)
	var out []Entry
	for _, t := range loadTopics(lang) {
		out = append(out, Entry{ID: t.ID, Title: t.Title, Kind: "topic", Summary: t.Summary})
	}
	out = append(out, docs(lang)...)
	return out
}

// Show returns the markdown content of a topic or layer-2 document.
func Show(lang, id string) (string, bool) {
	lang = normalizeLang(lang)
	id = strings.TrimSpace(id)
	if t, ok := topicByID(lang, id); ok {
		return t.Content, true
	}
	for _, d := range layer2Docs {
		if d.id != id {
			continue
		}
		if id == "man" {
			return manListMarkdown(lang), true
		}
		for _, ext := range []string{".txt", ".md"} {
			data, err := fs.ReadFile(contentFS, path.Join("content", lang, "docs", id+ext))
			if err == nil {
				return string(data), true
			}
		}
		return "", false
	}
	return "", false
}

// manFiles returns the man page file names visible for lang, sorted.
func manFiles(lang string) []string {
	lang = normalizeLang(lang)
	entries, err := fs.ReadDir(contentFS, "content/man")
	if err != nil {
		return nil
	}
	var names []string
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".1") {
			continue
		}
		isRU := strings.HasSuffix(name, ".ru.1")
		if lang == "ru" && !isRU {
			continue
		}
		if lang == "en" && isRU {
			continue
		}
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

// manPageName maps a man file name to its page identifier.
func manPageName(file, lang string) string {
	if lang == "ru" {
		return strings.TrimSuffix(file, ".ru.1")
	}
	return strings.TrimSuffix(file, ".1")
}

// ManPages returns the available man page identifiers for lang.
func ManPages(lang string) []string {
	lang = normalizeLang(lang)
	files := manFiles(lang)
	out := make([]string, 0, len(files))
	for _, f := range files {
		out = append(out, manPageName(f, lang))
	}
	return out
}

// manListMarkdown renders the man page list as markdown.
func manListMarkdown(lang string) string {
	lang = normalizeLang(lang)
	title := "Man pages"
	if lang == "ru" {
		title = "Man-страницы"
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n\n")
	for _, page := range ManPages(lang) {
		b.WriteString("- `" + page + "`\n")
	}
	b.WriteString("\n")
	return b.String()
}

// ManContent returns the roff content of a man page for lang.
func ManContent(lang, page string) (string, bool) {
	lang = normalizeLang(lang)
	page = strings.TrimSpace(page)
	page = strings.TrimSuffix(page, ".1")
	page = strings.TrimSuffix(page, ".ru")
	if page == "" {
		return manListMarkdown(lang), true
	}
	name := page + ".1"
	if lang == "ru" {
		name = page + ".ru.1"
	}
	data, err := fs.ReadFile(contentFS, path.Join("content", "man", name))
	if err != nil {
		return "", false
	}
	return string(data), true
}

// loadAliases reads the generated alias table content/aliases.tsv.
func loadAliases() map[string]map[string]string {
	out := map[string]map[string]string{}
	data, err := fs.ReadFile(contentFS, "content/aliases.tsv")
	if err != nil {
		return out
	}
	for _, line := range strings.Split(string(data), "\n") {
		parts := strings.Split(line, "\t")
		if len(parts) != 3 {
			continue
		}
		lang, alias, canonical := strings.TrimSpace(parts[0]), strings.ToLower(strings.TrimSpace(parts[1])), strings.TrimSpace(parts[2])
		if lang == "" || alias == "" || canonical == "" {
			continue
		}
		if out[lang] == nil {
			out[lang] = map[string]string{}
		}
		out[lang][alias] = canonical
	}
	return out
}

// queryTerms expands a user query with glossary aliases (jargon and
// synonyms) and returns lowercased search terms.
func queryTerms(lang, query string, aliases map[string]string) []string {
	query = strings.ToLower(strings.TrimSpace(query))
	if query == "" {
		return nil
	}
	terms := []string{query}
	seen := map[string]bool{query: true}
	add := func(s string) {
		s = strings.ToLower(strings.TrimSpace(s))
		if s != "" && !seen[s] {
			seen[s] = true
			terms = append(terms, s)
		}
	}
	words := strings.FieldsFunc(query, func(r rune) bool {
		return r == ' ' || r == '\t' || r == ',' || r == '.' || r == ':' || r == ';' || r == '"' || r == '«' || r == '»' || r == '?'
	})
	for _, w := range words {
		if len([]rune(w)) > 1 {
			add(w)
		}
		if c, ok := aliases[w]; ok {
			add(c)
			for _, cw := range strings.Fields(c) {
				add(cw)
			}
		}
	}
	if c, ok := aliases[query]; ok {
		add(c)
	}
	return terms
}

// matchLines returns up to max matching plain lines of text for terms.
func matchLines(text string, terms []string, max int) []string {
	lower := strings.ToLower(text)
	if !containsAny(lower, terms) {
		return nil
	}
	var out []string
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "---") {
			continue
		}
		low := strings.ToLower(line)
		if containsAny(low, terms) {
			if rs := []rune(line); len(rs) > 160 {
				line = string(rs[:160]) + "…"
			}
			out = append(out, line)
			if len(out) >= max {
				break
			}
		}
	}
	return out
}

// containsAny reports whether s contains any of terms.
func containsAny(s string, terms []string) bool {
	for _, t := range terms {
		if t != "" && strings.Contains(s, t) {
			return true
		}
	}
	return false
}

// Search searches layer-1 topics and layer-2 documents for query, expanding
// glossary aliases (for example "бинарь" -> "исполняемый файл").
func Search(lang, query string, limit int) []Hit {
	lang = normalizeLang(lang)
	if limit <= 0 {
		limit = 10
	}
	aliases := loadAliases()[lang]
	terms := queryTerms(lang, query, aliases)
	if len(terms) == 0 {
		return nil
	}
	type scored struct {
		hit   Hit
		score int
	}
	var results []scored
	for _, t := range loadTopics(lang) {
		hay := strings.ToLower(t.Title + "\n" + t.Summary + "\n" + strings.Join(t.Tags, " ") + "\n" + t.Content)
		score := 0
		for _, term := range terms {
			if strings.Contains(strings.ToLower(t.Title), term) {
				score += 4
			}
			if strings.Contains(strings.ToLower(t.Summary+" "+strings.Join(t.Tags, " ")), term) {
				score += 2
			}
			if strings.Contains(hay, term) {
				score++
			}
		}
		if score == 0 {
			continue
		}
		lines := matchLines(t.Content, terms, 3)
		if len(lines) == 0 {
			lines = []string{t.Summary}
		}
		results = append(results, scored{Hit{ID: t.ID, Title: t.Title, Kind: "topic", Lines: lines}, score})
	}
	for _, d := range docs(lang) {
		if d.ID == "man" {
			continue
		}
		data, err := fs.ReadFile(contentFS, path.Join("content", lang, "docs", d.ID+".txt"))
		if err != nil {
			continue
		}
		lines := matchLines(string(data), terms, 3)
		if len(lines) == 0 {
			continue
		}
		results = append(results, scored{Hit{ID: d.ID, Title: d.Title, Kind: "doc", Lines: lines}, 1})
	}
	sort.SliceStable(results, func(i, j int) bool {
		if results[i].score != results[j].score {
			return results[i].score > results[j].score
		}
		return results[i].hit.ID < results[j].hit.ID
	})
	if len(results) > limit {
		results = results[:limit]
	}
	out := make([]Hit, 0, len(results))
	for _, r := range results {
		out = append(out, r.hit)
	}
	return out
}

// section extracts markdown sections whose heading contains filter
// (case-insensitive); an empty filter returns content unchanged.
func Section(content, filter string) string {
	filter = strings.ToLower(strings.TrimSpace(filter))
	if filter == "" {
		return content
	}
	lines := strings.Split(content, "\n")
	var out []string
	level := 0
	inFence := false
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
		}
		if !inFence && strings.HasPrefix(trimmed, "#") {
			lvl := 0
			for lvl < len(trimmed) && trimmed[lvl] == '#' {
				lvl++
			}
			heading := strings.ToLower(strings.TrimSpace(trimmed[lvl:]))
			if level > 0 && lvl <= level {
				level = 0
			}
			if level == 0 && strings.Contains(heading, filter) {
				level = lvl
			}
		}
		if level > 0 {
			out = append(out, line)
		}
	}
	if len(out) == 0 {
		return ""
	}
	return strings.TrimSpace(strings.Join(out, "\n")) + "\n"
}

// SectionText extracts a matching section from a topic or document, or ""
// when the filter does not match.
func SectionText(lang, id, filter string) string {
	content, ok := Show(lang, id)
	if !ok {
		return ""
	}
	return Section(content, filter)
}

// Full builds the complete handbook for lang (layer 1 + layer 2) with a
// deterministic header and table of contents.
func Full(lang, versionInfo string) string {
	lang = normalizeLang(lang)
	title := "We Extend (we) — handbook (EN)"
	tocTitle := "Contents"
	layerTitle := "Full documentation"
	if lang == "ru" {
		title = "We Extend (we) — справочник (RU)"
		tocTitle = "Содержание"
		layerTitle = "Полная документация"
	}
	var b strings.Builder
	b.WriteString("# " + title + "\n\n")
	b.WriteString("Version: we " + versionInfo + "\n\n")
	b.WriteString("## " + tocTitle + "\n\n")
	for _, t := range loadTopics(lang) {
		b.WriteString("- `" + t.ID + "` — " + t.Title + "\n")
	}
	for _, d := range docs(lang) {
		b.WriteString("- `" + d.ID + "` — " + d.Title + "\n")
	}
	b.WriteString("\n---\n\n")
	for _, t := range loadTopics(lang) {
		b.WriteString(t.Content)
		b.WriteString("\n---\n\n")
	}
	b.WriteString("# " + layerTitle + "\n\n")
	for _, d := range docs(lang) {
		content, ok := Show(lang, d.ID)
		if !ok {
			continue
		}
		b.WriteString("<!-- doc:" + d.ID + " -->\n\n")
		if d.ID == "man" {
			for _, page := range ManPages(lang) {
				body, _ := ManContent(lang, page)
				b.WriteString("## " + page + "(1)\n\n```roff\n" + body + "\n```\n\n")
			}
			continue
		}
		b.WriteString(content)
		if !strings.HasSuffix(content, "\n") {
			b.WriteString("\n")
		}
		b.WriteString("\n---\n\n")
	}
	return b.String()
}

// PlainText converts markdown to a readable plain-text form for export.
func PlainText(md string) string {
	var b strings.Builder
	inFence := false
	for _, line := range strings.Split(md, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "```") || strings.HasPrefix(trimmed, "~~~") {
			inFence = !inFence
			continue
		}
		if inFence {
			b.WriteString(line)
			b.WriteString("\n")
			continue
		}
		line = strings.TrimLeft(line, " ")
		for strings.HasPrefix(line, "#") {
			line = strings.TrimPrefix(line, "#")
		}
		line = strings.TrimLeft(line, " ")
		line = strings.ReplaceAll(line, "**", "")
		line = strings.ReplaceAll(line, "`", "")
		line = strings.ReplaceAll(line, "*", "")
		b.WriteString(line)
		b.WriteString("\n")
	}
	return b.String()
}

// Export renders the full handbook in md or txt format.
func Export(lang, format, versionInfo string) ([]byte, string) {
	lang = normalizeLang(lang)
	body := Full(lang, versionInfo)
	if strings.EqualFold(strings.TrimSpace(format), "txt") {
		return []byte(PlainText(body)), "txt"
	}
	return []byte(body), "md"
}

// EOF: "handbook.go"
