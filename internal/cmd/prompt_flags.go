// File: "prompt_flags.go"

package cmd

import (
	"flag"
	"os"
	"strings"
)

// stringListFlag collects a repeatable string flag.
type stringListFlag []string

func (f *stringListFlag) String() string { return strings.Join(*f, ",") }
func (f *stringListFlag) Set(v string) error {
	*f = append(*f, v)
	return nil
}

// promptValue resolves a CLI prompt text-or-file value: if the value names an
// existing regular file its contents are used, otherwise the string itself.
func promptValue(value string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return ""
	}
	if info, err := os.Stat(value); err == nil && info.Mode().IsRegular() {
		if data, err := os.ReadFile(value); err == nil {
			return strings.TrimRight(string(data), "\n")
		}
	}
	return value
}

func loadPromptFlag(value string) (string, error) {
	value = strings.TrimSpace(value)
	if value == "" {
		return "", nil
	}
	if info, err := os.Stat(value); err == nil && info.Mode().IsRegular() {
		data, err := os.ReadFile(value)
		if err != nil {
			return "", err
		}
		return strings.TrimRight(string(data), "\n"), nil
	}
	return value, nil
}

func joinAppendPrompts(values []string) (string, error) {
	var parts []string
	for _, v := range values {
		text, err := loadPromptFlag(v)
		if err != nil {
			return "", err
		}
		if strings.TrimSpace(text) != "" {
			parts = append(parts, text)
		}
	}
	return strings.Join(parts, "\n\n"), nil
}

var _ flag.Value = (*stringListFlag)(nil)

// EOF: "prompt_flags.go"
