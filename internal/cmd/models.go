// File: "models.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/azorg/we/internal/config"
)

// modelsApp implements the `we models` command.
type modelsApp struct{}

// Name implements App.
func (modelsApp) Name() string { return "models" }

// Description implements App.
func (modelsApp) Description() string { return "list or search configured models" }

// Run implements App.
func (modelsApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "models", args); handled {
		return code
	}
	if len(args) > 0 {
		switch args[0] {
		case "energy":
			return runModelsEnergy(streams, args[1:])
		case "calibrate":
			return runModelsCalibrate(ctx, streams, args[1:])
		}
	}
	fs := flag.NewFlagSet("models", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var path, provider string
	var asJSON bool
	fs.StringVar(&path, "path", "", "config file path")
	fs.StringVar(&provider, "provider", "", "filter by provider name")
	fs.BoolVar(&asJSON, "json", false, "print JSON")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we models: %v\n", err)
		return 2
	}
	cfg, err := loadConfigForCLI(path)
	if err != nil {
		return printConfigError(streams, "we models", err)
	}
	query := strings.Join(fs.Args(), " ")
	entries := config.FilterModels(cfg.ListModels(), query)
	entries = filterModelsByProvider(entries, provider)
	if asJSON {
		return writeJSON(streams, entries)
	}
	printModelEntries(streams.Stdout, entries)
	return 0
}

// EOF: "models.go"
