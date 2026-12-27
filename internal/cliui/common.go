// File: "common.go"

package cliui

import "strings"

// CommonCompletion completes a case-insensitive prefix without choosing a branch.
func CommonCompletion(prefix string, values []string) string {
	low := strings.ToLower(prefix)
	matches := make([]string, 0, len(values))
	for _, value := range values {
		if strings.HasPrefix(strings.ToLower(value), low) {
			matches = append(matches, value)
		}
	}
	return CommonCandidates(prefix, matches)
}

// CommonCandidates keeps every prefiltered alternative, including fuzzy hits.
func CommonCandidates(prefix string, matches []string) string {
	if len(matches) == 0 {
		return prefix
	}
	if len(matches) == 1 {
		return matches[0]
	}
	common := []rune(matches[0])
	for _, match := range matches[1:] {
		i := 0
		for _, r := range match {
			if i == len(common) || common[i] != r {
				break
			}
			i++
		}
		common = common[:i]
	}
	if result := string(common); strings.HasPrefix(result, prefix) {
		return result
	}
	return prefix
}

// EOF: "common.go"
