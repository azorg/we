// File: "handbook_test.go"

package handbook

import (
	"io/fs"
	"strings"
	"testing"
	"unicode/utf8"
)

func TestLanguagesAndLangNormalization(t *testing.T) {
	if got := Languages(); len(got) != 2 || got[0] != "ru" || got[1] != "en" {
		t.Fatalf("Languages() = %v", got)
	}
	cases := map[string]string{
		"ru": "ru", "RU": "ru", "рус": "ru", "en": "en", "english": "en",
		"de": "", "": "", "  ": "",
	}
	for in, want := range cases {
		if got := NormalizeLang(in); got != want {
			t.Errorf("NormalizeLang(%q) = %q, want %q", in, got, want)
		}
	}
	t.Setenv("WE_LANG", "ru")
	if got := ResolveLang(""); got != "ru" {
		t.Errorf("ResolveLang fallback = %q, want ru", got)
	}
	if got := ResolveLang("en"); got != "en" {
		t.Errorf("ResolveLang explicit = %q, want en", got)
	}
	if got := normalizeLang("unknown"); got != "en" {
		t.Errorf("normalizeLang unknown = %q, want en", got)
	}
	if got := normalizeLang("ru"); got != "ru" {
		t.Errorf("normalizeLang ru = %q, want ru", got)
	}
}

func TestTopicsListAndShow(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		topics := Topics(lang)
		if len(topics) < 15 {
			t.Fatalf("%s topics = %d, want >= 15", lang, len(topics))
		}
		seen := map[string]bool{}
		for _, tp := range topics {
			if tp.ID == "" || tp.Title == "" || tp.Content == "" {
				t.Errorf("%s topic incomplete: %+v", lang, tp)
			}
			if seen[tp.ID] {
				t.Errorf("%s duplicate topic %q", lang, tp.ID)
			}
			seen[tp.ID] = true
		}
		for _, id := range []string{"overview", "redaction", "subagents", "api", "terms", "reference-cli", "reference-config"} {
			if !seen[id] {
				t.Errorf("%s missing required topic %q", lang, id)
			}
		}
		entries := List(lang)
		if len(entries) < len(topics)+8 {
			t.Errorf("%s List entries = %d, want topics + layer2 docs", lang, len(entries))
		}
		for _, e := range entries {
			if e.ID == "" || e.Title == "" || e.Kind == "" {
				t.Errorf("%s incomplete entry %+v", lang, e)
			}
			if _, ok := Show(lang, e.ID); !ok {
				t.Errorf("%s Show(%q) not found", lang, e.ID)
			}
		}
		if content, ok := Show(lang, "redaction"); !ok || !strings.Contains(content, "# ") {
			t.Errorf("%s Show(redaction) = ok %v", lang, ok)
		}
		if content, ok := Show(lang, "manual"); !ok || len(content) < 1000 {
			t.Errorf("%s Show(manual) = ok %v len %d", lang, ok, len(content))
		}
		if content, ok := Show(lang, "extensions"); !ok || !strings.Contains(content, "manifest") && !strings.Contains(content, "манифест") {
			t.Errorf("%s Show(extensions) does not return the full extensions manual", lang)
		}
		if content, ok := Show(lang, "extensions-guide"); !ok || !strings.Contains(content, "manifest") && !strings.Contains(content, "манифест") {
			t.Errorf("%s Show(extensions-guide) does not return the compact topic", lang)
		}
		if full, okFull := Show(lang, "extensions"); okFull {
			topic, _ := Show(lang, "extensions-guide")
			if full == topic {
				t.Errorf("%s extensions and extensions-guide must be distinct", lang)
			}
		}
		if content, ok := Show(lang, "man"); !ok || !strings.Contains(content, "we") {
			t.Errorf("%s Show(man) = ok %v content %q", lang, ok, content)
		}
		if _, ok := Show(lang, "no-such-topic"); ok {
			t.Errorf("%s Show(no-such-topic) unexpectedly ok", lang)
		}
	}
}

func TestManPagesAndContent(t *testing.T) {
	for _, lang := range []string{"ru", "en"} {
		pages := ManPages(lang)
		if len(pages) == 0 {
			t.Fatalf("%s ManPages empty", lang)
		}
		found := false
		for _, p := range pages {
			if p == "we" {
				found = true
			}
			if strings.HasSuffix(p, ".ru") || strings.HasSuffix(p, ".1") {
				t.Errorf("%s man page name not normalized: %q", lang, p)
			}
		}
		if !found {
			t.Errorf("%s ManPages missing we: %v", lang, pages)
		}
		content, ok := ManContent(lang, "we")
		if !ok || !strings.Contains(content, "we") {
			t.Errorf("%s ManContent(we) = ok %v", lang, ok)
		}
		if _, ok := ManContent(lang, "we.1"); !ok {
			t.Errorf("%s ManContent(we.1) not found", lang)
		}
		if _, ok := ManContent(lang, "no-such-page"); ok {
			t.Errorf("%s ManContent(no-such-page) unexpectedly ok", lang)
		}
		if list, ok := ManContent(lang, ""); !ok || !strings.Contains(list, "we") {
			t.Errorf("%s ManContent(empty) = ok %v", lang, ok)
		}
	}
	if got := manPageName("we.ru.1", "ru"); got != "we" {
		t.Errorf("manPageName ru = %q", got)
	}
	if got := manPageName("we.1", "en"); got != "we" {
		t.Errorf("manPageName en = %q", got)
	}
	// Wrong language suffix is not visible.
	if _, ok := ManContent("ru", "we"); !ok {
		t.Fatal("ru we page missing")
	}
}

func TestSearchAliasesAndMarkdown(t *testing.T) {
	hits := Search("ru", "бинарь", 5)
	if len(hits) == 0 {
		t.Fatalf("Search(бинарь) returned no hits; aliases must expand colloquial forms")
	}
	foundTerms := false
	for _, h := range hits {
		if h.ID == "terms" {
			foundTerms = true
		}
		if h.ID == "" || h.Title == "" || len(h.Lines) == 0 {
			t.Errorf("incomplete hit %+v", h)
		}
	}
	if !foundTerms {
		t.Errorf("Search(бинарь) did not find terms topic: %+v", hits)
	}
	if hits := Search("en", "redaction", 3); len(hits) == 0 || len(hits) > 3 {
		t.Errorf("Search(en, redaction, 3) = %d hits", len(hits))
	}
	if hits := Search("en", "", 3); hits != nil {
		t.Errorf("Search empty query = %v", hits)
	}
	if hits := Search("en", "zzzz-no-match-zzzz", 3); len(hits) != 0 {
		t.Errorf("Search no-match = %v", hits)
	}
	if hits := Search("en", "redaction", 1); len(hits) != 1 {
		t.Errorf("Search limit 1 = %d hits", len(hits))
	}
	if hits := Search("en", "config", 5); len(hits) == 0 {
		t.Errorf("Search(en, config) no hits")
	}
	// Search for a term unique to a layer-2 document finds the doc hit.
	if hits := Search("en", "Quick start", 20); len(hits) == 0 {
		t.Errorf("Search layer-2 no hits")
	}
	list := ListMarkdown("ru")
	if !strings.Contains(list, "overview") || !strings.Contains(list, "handbook") {
		t.Errorf("ListMarkdown ru missing content: %q", list)
	}
	if en := ListMarkdown("en"); !strings.Contains(en, "Use ") {
		t.Errorf("ListMarkdown en missing hint: %q", en)
	}
	md := SearchMarkdown("en", "redaction", 3)
	if !strings.Contains(md, "Handbook search") || !strings.Contains(md, "`") {
		t.Errorf("SearchMarkdown en = %q", md)
	}
	mdRU := SearchMarkdown("ru", "redaction", 3)
	if !strings.Contains(mdRU, "Поиск по справочнику") {
		t.Errorf("SearchMarkdown ru = %q", mdRU)
	}
	none := SearchMarkdown("ru", "zzzz-no-match-zzzz", 3)
	if !strings.Contains(none, "Ничего не найдено") {
		t.Errorf("SearchMarkdown no match ru = %q", none)
	}
	noneEN := SearchMarkdown("en", "zzzz-no-match-zzzz", 3)
	if !strings.Contains(noneEN, "No matches") {
		t.Errorf("SearchMarkdown no match en = %q", noneEN)
	}
}

func TestSectionAndSectionText(t *testing.T) {
	md := "# Top\n\ntext top\n\n## Alpha\n\nalpha body\n\n### Sub\n\nsub body\n\n## Beta\n\nbeta body\n\n```\n# not a heading\n```\n"
	if got := Section(md, ""); got != md {
		t.Errorf("Section empty filter changed content")
	}
	alpha := Section(md, "alpha")
	if !strings.Contains(alpha, "alpha body") || !strings.Contains(alpha, "sub body") || strings.Contains(alpha, "beta body") || strings.Contains(alpha, "text top") {
		t.Errorf("Section(alpha) = %q", alpha)
	}
	beta := Section(md, "BETA")
	if !strings.Contains(beta, "beta body") || strings.Contains(beta, "alpha body") {
		t.Errorf("Section(BETA) = %q", beta)
	}
	if sub := Section(md, "sub"); !strings.Contains(sub, "sub body") || strings.Contains(sub, "alpha body") {
		t.Errorf("Section(sub) = %q", sub)
	}
	if got := Section(md, "missing"); got != "" {
		t.Errorf("Section(missing) = %q, want empty", got)
	}
	if got := SectionText("ru", "manual", "Провайдеры"); !strings.Contains(got, "Провайдеры") {
		t.Errorf("SectionText ru manual = %q", got)
	}
	if got := SectionText("en", "no-such", "x"); got != "" {
		t.Errorf("SectionText unknown = %q", got)
	}
	if got := SectionText("en", "overview", "zzzz-no-section"); got != "" {
		t.Errorf("SectionText missing section = %q", got)
	}
}

func TestFullPublicHandbook(t *testing.T) {
	for _, lang := range Languages() {
		full := Full(lang, "test")
		for _, page := range ManPages(lang) {
			body, ok := ManContent(lang, page)
			if !ok || body == "" || !strings.Contains(full, body) {
				t.Errorf("%s: missing page %s", lang, page)
			}
		}
	}
}

func TestFullExportAndPlainText(t *testing.T) {
	full := Full("ru", "0.0.1+abc1234")
	if !strings.HasPrefix(full, "# We Extend") || !strings.Contains(full, "0.0.1+abc1234") || !strings.Contains(full, "Содержание") {
		t.Errorf("Full ru header wrong: %q", full[:120])
	}
	if !strings.Contains(full, "<!-- doc:manual -->") || !strings.Contains(full, "## ") {
		t.Errorf("Full ru missing layer-2/body")
	}
	fullEN := Full("en", "0.0.1+abc1234")
	if !strings.Contains(fullEN, "Contents") || !strings.Contains(fullEN, "Full documentation") {
		t.Errorf("Full en header missing")
	}
	data, ext := Export("ru", "md", "0.0.1+abc")
	if ext != "md" || !strings.HasPrefix(string(data), "# We Extend") {
		t.Errorf("Export md ext=%q", ext)
	}
	dataTXT, ext := Export("en", "txt", "0.0.1+abc")
	if ext != "txt" || strings.HasPrefix(string(dataTXT), "# ") || !strings.Contains(string(dataTXT), "Contents") {
		t.Errorf("Export txt ext=%q header not converted", ext)
	}
	plain := PlainText("# Head\n\n- item **bold** `code`\n\n```\nraw\n```\n*em*")
	if strings.Contains(plain, "#") || strings.Contains(plain, "**") || strings.Contains(plain, "`") || !strings.Contains(plain, "raw") {
		t.Errorf("PlainText = %q", plain)
	}
}

func TestUnexportedHelpers(t *testing.T) {
	meta, body := parseFrontMatter("---\nid: x\ntitle: T\ntags: [a, b]\n---\nbody\n")
	if meta["id"] != "x" || meta["title"] != "T" || body != "body\n" {
		t.Errorf("parseFrontMatter = %+v %q", meta, body)
	}
	if m, b := parseFrontMatter("plain"); len(m) != 0 || b != "plain" {
		t.Errorf("parseFrontMatter plain = %+v %q", m, b)
	}
	if m, b := parseFrontMatter("---\nid: x\nno end"); len(m) != 0 || !strings.Contains(b, "no end") {
		t.Errorf("parseFrontMatter malformed = %+v %q", m, b)
	}
	tags := parseTags(" a , b,, c ")
	if len(tags) != 3 || tags[0] != "a" || tags[2] != "c" {
		t.Errorf("parseTags = %v", tags)
	}
	aliases := loadAliases()
	if len(aliases["ru"]) == 0 || len(aliases["en"]) == 0 {
		t.Errorf("aliases not loaded: %+v", aliases)
	}
	if terms := queryTerms("ru", "бинарь", aliases["ru"]); len(terms) < 2 {
		t.Errorf("queryTerms alias expansion = %v", terms)
	}
	if terms := queryTerms("ru", "  ", aliases["ru"]); terms != nil {
		t.Errorf("queryTerms empty = %v", terms)
	}
	if lines := matchLines("hello\n\nworld match\n---\nother", []string{"match"}, 2); len(lines) != 1 || !strings.Contains(lines[0], "match") {
		t.Errorf("matchLines = %v", lines)
	}
	if lines := matchLines("hello", []string{"none"}, 2); lines != nil {
		t.Errorf("matchLines no match = %v", lines)
	}
	long := "match " + strings.Repeat("я", 200)
	if lines := matchLines(long, []string{"match"}, 1); len(lines) != 1 || !utf8.ValidString(lines[0]) || !strings.HasSuffix(lines[0], "…") {
		t.Errorf("matchLines long rune split = %q", lines)
	}
	if !containsAny("abc", []string{"x", "bc"}) || containsAny("abc", []string{"", "z"}) {
		t.Errorf("containsAny mismatch")
	}
	if t1, ok := topicByID("ru", "overview"); !ok || t1.ID != "overview" {
		t.Errorf("topicByID = %+v %v", t1, ok)
	}
	if _, ok := topicByID("ru", "zzz"); ok {
		t.Errorf("topicByID unknown ok")
	}
	// contentFS must embed the alias table and layer-2 docs.
	if _, err := fs.ReadFile(contentFS, "content/aliases.tsv"); err != nil {
		t.Errorf("embedded aliases.tsv: %v", err)
	}
}

// EOF: "handbook_test.go"
