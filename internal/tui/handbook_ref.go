// File: "handbook_ref.go"

package tui

import (
	"sort"

	"github.com/azorg/we/internal/handbook"
)

// HandbookCommandRefs returns the built-in TUI slash command metadata for
// the embedded handbook reference generator.
func HandbookCommandRefs() []handbook.TUICommand {
	specs := builtinCommandSpecs()
	sort.SliceStable(specs, func(i, j int) bool {
		if specs[i].Category != specs[j].Category {
			return specs[i].Category < specs[j].Category
		}
		return specs[i].Name < specs[j].Name
	})
	out := make([]handbook.TUICommand, 0, len(specs))
	for _, sp := range specs {
		args := make([][2]string, 0, len(sp.Args))
		for _, a := range sp.Args {
			args = append(args, [2]string{a.Name, a.Description})
		}
		out = append(out, handbook.TUICommand{
			Name:        sp.Name,
			Category:    sp.Category,
			Short:       sp.Short,
			Description: sp.Description,
			Usage:       sp.Usage,
			Args:        args,
			Examples:    sp.Examples,
		})
	}
	return out
}

// EOF: "handbook_ref.go"
