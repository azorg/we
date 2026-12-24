// File: "public.go"

package main

import (
	"regexp"
	"strings"
	"unicode"
)

// Match repository paths, not arbitrary mentions of user project instructions.
var internalPath = regexp.MustCompile(`(?i)(?:[.]{1,2}/)*(?:doc/(?:ai|SPEC|release)\b(?:/[a-z0-9_./*-]*)?|(?:doc/)?(?:GLOSSARY|CODING-STANDARD(?:-LUA)?|SPEC-[a-z]-[a-z-]+)\.md|(?:checklists|templates)/[a-z0-9_./*-]+)`)
var localLink = regexp.MustCompile(`\[([^\]\n]+)\]\(([^)\n]+)\)`)
var agentLink = regexp.MustCompile(`(?i)\]\((?:[.]{1,2}/)*AGENTS\.md(?:[)#])`)

// publicCopy drops private destinations while retaining meaningful link text.
func publicCopy(text, lang string) string {
	if !internalPath.MatchString(text) && !agentLink.MatchString(text) {
		return text
	}
	label := "project documentation"
	if lang == "ru" {
		label = "документация проекта"
	}
	text = localLink.ReplaceAllStringFunc(text, func(link string) string {
		parts := localLink.FindStringSubmatch(link)
		if !internalPath.MatchString(parts[2]) && !agentLink.MatchString(link) {
			return link
		}
		return parts[1]
	})
	var out strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if strings.HasPrefix(line, "- ") && strings.Contains(line, ": ") {
			_, value, _ := strings.Cut(line, ": ")
			value = strings.Trim(value, " `\n\r")
			if value == "AGENTS.md" || (value != "" && internalPath.FindString(value) == value) {
				continue
			}
		}
		if !internalPath.MatchString(line) {
			out.WriteString(line)
			continue
		}
		if strings.HasPrefix(line, "Ссылки: `IDEA.md`, `doc/SPEC/") {
			line = "Ссылки: `IDEA.md`.\n"
		} else if strings.HasPrefix(line, "`doc/ai/research/") || strings.HasPrefix(line, "`doc/ai/quality/") || strings.HasPrefix(line, "`doc/SPEC/SPEC-T-") {
			continue
		}
		line = strings.ReplaceAll(line, " `doc/ai/index/*`", "")
		line = strings.ReplaceAll(line, " `doc/ai/index/`", "")
		line = strings.ReplaceAll(line, " (`doc/SPEC`, `doc/ai`)", "")
		name := label
		if strings.ContainsFunc(line, func(r rune) bool { return unicode.Is(unicode.Cyrillic, r) }) {
			name = "документация проекта"
		}
		out.WriteString(internalPath.ReplaceAllString(line, name))
	}
	return out.String()
}

// EOF: "public.go"
