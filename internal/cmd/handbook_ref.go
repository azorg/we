// File: "handbook_ref.go"

package cmd

import (
	"sort"

	"github.com/azorg/we/internal/handbook"
)

// HandbookCLIHelp returns the CLI help metadata sorted by command name for
// the embedded handbook reference generator.
func HandbookCLIHelp() []handbook.CLIHelp {
	specs := helpSpecs()
	names := make([]string, 0, len(specs))
	for name := range specs {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]handbook.CLIHelp, 0, len(names))
	for _, name := range names {
		sp := specs[name]
		flags := make([]handbook.CLIFlag, 0, len(sp.Flags))
		for _, f := range sp.Flags {
			flags = append(flags, handbook.CLIFlag{Name: f.Name, Type: f.Type, Default: f.Default, Desc: f.Desc})
		}
		out = append(out, handbook.CLIHelp{
			Name:        name,
			Usage:       sp.Usage,
			Summary:     sp.Summary,
			Description: sp.Description,
			Commands:    sp.Commands,
			Env:         sp.Env,
			Flags:       flags,
			Examples:    sp.Examples,
		})
	}
	return out
}

// EOF: "handbook_ref.go"
