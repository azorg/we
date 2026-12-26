// File: "handbook.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/handbook"
	"github.com/azorg/we/version"
)

// handbookApp implements `we handbook` (embedded bilingual handbook).
type handbookApp struct{}

// Name implements App.
func (handbookApp) Name() string { return "handbook" }

// Description implements App.
func (handbookApp) Description() string {
	return "read the embedded bilingual handbook (topics, reference, manuals, terms, export)"
}

// handbookDefaultLang resolves the handbook language from ui.lang and locale.
func handbookDefaultLang() string {
	setting := ""
	if cfg, err := config.Load(config.DefaultPath(config.DefaultDir())); err == nil {
		setting = cfg.UI.Lang
	}
	return handbook.ResolveLang(setting)
}

// Run implements App.
func (handbookApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "handbook", args); handled {
		return code
	}
	langFlag := ""
	format := "md"
	jsonOut := false
	limit := 10
	var pos []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" {
			pos = append(pos, args[i+1:]...)
			break
		}
		name, value, hasValue, isOption := splitOption(a)
		if !isOption {
			if strings.HasPrefix(a, "-") && a != "-" {
				outWritef(streams.Stderr, "we handbook: unknown option %s\n", a)
				return 2
			}
			pos = append(pos, a)
			continue
		}
		switch name {
		case "lang":
			if hasValue {
				langFlag = value
				continue
			}
			if i+1 >= len(args) {
				outWriteln(streams.Stderr, "we handbook: --lang requires ru or en")
				return 2
			}
			i++
			langFlag = args[i]
		case "format":
			if hasValue {
				format = value
				continue
			}
			if i+1 >= len(args) {
				outWriteln(streams.Stderr, "we handbook: --format requires md or txt")
				return 2
			}
			i++
			format = args[i]
		case "json":
			if hasValue {
				outWritef(streams.Stderr, "we handbook: unknown option %s\n", a)
				return 2
			}
			jsonOut = true
		case "limit":
			raw := value
			if !hasValue {
				if i+1 >= len(args) {
					outWriteln(streams.Stderr, "we handbook: --limit requires a number")
					return 2
				}
				i++
				raw = args[i]
			}
			if _, err := fmt.Sscanf(raw, "%d", &limit); err != nil || limit <= 0 {
				outWriteln(streams.Stderr, "we handbook: invalid --limit")
				return 2
			}
		default:
			outWritef(streams.Stderr, "we handbook: unknown option %s\n", a)
			return 2
		}
	}
	lang := handbookDefaultLang()
	if langFlag != "" {
		norm := handbook.NormalizeLang(langFlag)
		if norm == "" {
			outWritef(streams.Stderr, "we handbook: invalid language %q (use ru or en)\n", langFlag)
			return 2
		}
		lang = norm
	}
	if len(pos) == 0 || (len(pos) == 1 && pos[0] == "list") {
		entries := handbook.List(lang)
		if jsonOut {
			return writeHandbookJSON(streams, entries)
		}
		for _, e := range entries {
			outWritef(streams.Stdout, "%s\t%s\t%s\n", e.Kind, e.ID, e.Title)
		}
		return 0
	}
	sub := strings.ToLower(pos[0])
	rest := pos[1:]
	switch sub {
	case "full", "all":
		outWritestr(streams.Stdout, handbook.Full(lang, version.BuildInfo()))
		return 0
	case "export":
		return handbookExport(streams, lang, format, rest)
	case "search":
		query := strings.Join(rest, " ")
		if strings.TrimSpace(query) == "" {
			outWriteln(streams.Stderr, "we handbook: search requires a query")
			return 2
		}
		hits := handbook.Search(lang, query, limit)
		if jsonOut {
			return writeHandbookJSON(streams, hits)
		}
		for _, h := range hits {
			outWritef(streams.Stdout, "%s (%s) — %s\n", h.ID, h.Kind, h.Title)
			for _, line := range h.Lines {
				outWritef(streams.Stdout, "  %s\n", line)
			}
		}
		if len(hits) == 0 {
			outWriteln(streams.Stdout, "no matches")
		}
		return 0
	case "man":
		page := strings.Join(rest, " ")
		content, ok := handbook.ManContent(lang, page)
		if !ok {
			outWritef(streams.Stderr, "we handbook: unknown man page %q\n", page)
			return 2
		}
		outWritestr(streams.Stdout, content)
		if !strings.HasSuffix(content, "\n") {
			outWriteln(streams.Stdout)
		}
		return 0
	case "manual", "extensions", "extension-user-guide", "faq", "features", "readme", "roadmap":
		content, ok := handbook.Show(lang, sub)
		if !ok {
			outWritef(streams.Stderr, "we handbook: document %q is unavailable\n", sub)
			return 1
		}
		if len(rest) > 0 {
			filtered := handbook.Section(content, strings.Join(rest, " "))
			if filtered == "" {
				outWritef(streams.Stderr, "we handbook: section %q not found in %s\n", strings.Join(rest, " "), sub)
				return 1
			}
			content = filtered
		}
		if jsonOut {
			return writeHandbookJSON(streams, map[string]any{"id": sub, "lang": lang, "kind": "doc", "content": content})
		}
		outWritestr(streams.Stdout, content)
		if !strings.HasSuffix(content, "\n") {
			outWriteln(streams.Stdout)
		}
		return 0
	default:
		id := pos[0]
		content, ok := handbook.Show(lang, id)
		if !ok {
			outWritef(streams.Stderr, "we handbook: unknown topic %q (run `we handbook` for the list)\n", id)
			return 2
		}
		title := id
		kind := "topic"
		for _, e := range handbook.List(lang) {
			if e.ID == id {
				title = e.Title
				kind = e.Kind
				break
			}
		}
		if jsonOut {
			return writeHandbookJSON(streams, map[string]any{"id": id, "lang": lang, "kind": kind, "title": title, "content": content})
		}
		outWritestr(streams.Stdout, content)
		if !strings.HasSuffix(content, "\n") {
			outWriteln(streams.Stdout)
		}
		return 0
	}
}

// writeHandbookJSON writes v as indented JSON to stdout.
func writeHandbookJSON(streams IO, v any) int {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		outWritef(streams.Stderr, "we handbook: %v\n", err)
		return 1
	}
	outWriteln(streams.Stdout, string(data))
	return 0
}

// handbookExport writes the full handbook as markdown or text.
func handbookExport(streams IO, lang, format string, args []string) int {
	format = strings.ToLower(strings.TrimSpace(format))
	if format != "md" && format != "txt" {
		outWritef(streams.Stderr, "we handbook: invalid format %q (use md or txt)\n", format)
		return 2
	}
	data, ext := handbook.Export(lang, format, version.BuildInfo())
	if len(args) > 0 && args[0] == "-" {
		outWritestr(streams.Stdout, string(data))
		return 0
	}
	name := "we-handbook-" + lang + "." + ext
	target := name
	if len(args) > 0 {
		p := args[0]
		info, err := os.Stat(p)
		if err == nil && info.IsDir() {
			target = filepath.Join(p, name)
		} else if err == nil && !info.IsDir() {
			target = p
		} else if strings.HasSuffix(strings.ToLower(p), ".md") || strings.HasSuffix(strings.ToLower(p), ".txt") {
			target = p
		} else {
			// #nosec G301 -- handbook export creates a user-requested directory (0755)
			if err := os.MkdirAll(p, 0o755); err != nil {
				outWritef(streams.Stderr, "we handbook: %v\n", err)
				return 1
			}
			target = filepath.Join(p, name)
		}
	}
	// #nosec G306 -- handbook export writes a user-requested documentation file (0644)
	if err := os.WriteFile(target, data, 0o644); err != nil {
		outWritef(streams.Stderr, "we handbook: %v\n", err)
		return 1
	}
	outWriteln(streams.Stdout, target)
	return 0
}

// EOF: "handbook.go"
