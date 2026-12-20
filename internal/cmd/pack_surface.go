// File: "pack_surface.go"

package cmd

import (
	"context"
	"flag"
	"fmt"
	"io"
)

// packApp implements `we pack [export|import|pack] ...` as the top-level
// extension packaging/import surface (REQ-CLI-003, SPEC-D section 2.3).
type packApp struct{}

// Name implements App.
func (packApp) Name() string { return "pack" }

// Description implements App.
func (packApp) Description() string { return "pack, export or import extension packages" }

// Run implements App.
func (packApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "pack", args); handled {
		return code
	}
	if len(args) == 0 {
		fmt.Fprintln(streams.Stderr, "usage: we pack <path> [out] | we pack export <path> [out] | we pack import <pack> --yes")
		return 2
	}
	switch args[0] {
	case "export", "pack":
		return runExtPack(streams, args[0], args[1:])
	case "import":
		return runExtInstall(streams, "import", args[1:])
	default:
		return runExtPack(streams, "pack", args)
	}
}

// listApp implements `we list` as an alias for `we ext list`.
type listApp struct{}

// Name implements App.
func (listApp) Name() string { return "list" }

// Description implements App.
func (listApp) Description() string { return "list installed extensions and sources" }

// Run implements App.
func (listApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "list", args); handled {
		return code
	}
	return extApp{}.Run(ctx, streams, append([]string{"list"}, args...))
}

// installApp implements `we install` as an alias for `we ext install`.
type installApp struct{}

// Name implements App.
func (installApp) Name() string { return "install" }

// Description implements App.
func (installApp) Description() string {
	return "install an extension .we-pack (same as we ext install)"
}

// Run implements App.
func (installApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "install", args); handled {
		return code
	}
	return extApp{}.Run(ctx, streams, append([]string{"install"}, args...))
}

// removeApp implements `we remove` as an alias for `we ext uninstall`.
type removeApp struct{}

// Name implements App.
func (removeApp) Name() string { return "remove" }

// Description implements App.
func (removeApp) Description() string {
	return "remove an installed extension (same as we ext uninstall)"
}

// Run implements App.
func (removeApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "remove", args); handled {
		return code
	}
	return extApp{}.Run(ctx, streams, append([]string{"uninstall"}, args...))
}

// uninstallApp implements `we uninstall` as an alias for `we ext uninstall`.
type uninstallApp struct{}

// Name implements App.
func (uninstallApp) Name() string { return "uninstall" }

// Description implements App.
func (uninstallApp) Description() string {
	return "remove an installed extension directory (same as we ext uninstall)"
}

// Run implements App.
func (uninstallApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "uninstall", args); handled {
		return code
	}
	return extApp{}.Run(ctx, streams, append([]string{"uninstall"}, args...))
}

// updateApp implements `we update` with an explicit fail-closed diagnostic
// because no update channel is configured in 0.0.1.
type updateApp struct{}

// Name implements App.
func (updateApp) Name() string { return "update" }

// Description implements App.
func (updateApp) Description() string {
	return "check for updates (no update channel configured in 0.0.1)"
}

// Run implements App.
func (updateApp) Run(_ context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "update", args); handled {
		return code
	}
	fs := flag.NewFlagSet("update", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	var extensions, models, all, force, self bool
	fs.BoolVar(&extensions, "extensions", false, "update installed extensions")
	fs.BoolVar(&models, "models", false, "update the model catalog")
	fs.BoolVar(&all, "all", false, "update everything")
	fs.BoolVar(&force, "force", false, "force update even when versions match")
	fs.BoolVar(&self, "self", false, "update we itself")
	if err := parseInterspersed(fs, args); err != nil {
		fmt.Fprintf(streams.Stderr, "we update: %v\n", err)
		return 2
	}
	_, _, _, _, _ = extensions, models, all, force, self
	fmt.Fprintln(streams.Stderr, "we update: no update channel configured (updates are not available in 0.0.1; self-hosting/update channel is an open decision)")
	return 1
}

// EOF: "pack_surface.go"
