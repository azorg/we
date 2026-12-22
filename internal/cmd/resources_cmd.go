// File: "resources_cmd.go"

package cmd

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
)

// printWarnings prints unique warning lines to stderr prefixed with the command name.
func printWarnings(streams IO, prog string, warnings []string) {
	seen := map[string]bool{}
	for _, w := range warnings {
		w = strings.TrimSpace(w)
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		fmt.Fprintf(streams.Stderr, "%s: %s\n", prog, w)
	}
}

// loadDefaultConfig loads the effective user configuration, falling back to
// defaults on a configuration error.
func loadDefaultConfig() config.Config {
	cfg, err := config.Load("")
	if err != nil {
		return config.Default()
	}
	return cfg
}

// auditDirFor returns the audit subdirectory inside an agent directory.
func auditDirFor(agentDir string) string {
	return filepath.Join(agentDir, audit.DefaultSubdirName)
}

// appendUniqueStrings appends non-empty values not already present.
func appendUniqueStrings(dst []string, values ...string) []string {
	for _, v := range values {
		v = strings.TrimSpace(v)
		if v == "" {
			continue
		}
		found := false
		for _, existing := range dst {
			if existing == v {
				found = true
				break
			}
		}
		if !found {
			dst = append(dst, v)
		}
	}
	return dst
}

// EOF: "resources_cmd.go"
