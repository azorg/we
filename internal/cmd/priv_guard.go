// File: "priv_guard.go"

package cmd

import (
	"context"
	"flag"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/tools"
)

const privGuardOffFlag = "priv-guard-off"
const privGuardOffHelp = "disable the shell privilege guard for this process"

func bindPrivGuard(ctx context.Context, fs *flag.FlagSet) *bool {
	return fs.Bool(privGuardOffFlag, tools.PrivGuardFrom(ctx).Off(), privGuardOffHelp)
}

func parseGlobalPrivGuard(arg string) (matched, off bool, err error) {
	flagName := "--" + privGuardOffFlag
	if arg == flagName {
		return true, true, nil
	}
	if value, ok := strings.CutPrefix(arg, flagName+"="); ok {
		off, err := strconv.ParseBool(value)
		return true, off, err
	}
	return false, false, nil
}

func withPrivGuard(ctx context.Context, off bool) context.Context {
	guard := &tools.PrivGuard{}
	guard.SetOff(off)
	return tools.WithPrivGuard(ctx, guard)
}

func startPrivGuard(ctx context.Context, off bool, streams IO, prefix string) context.Context {
	if off {
		outWritef(streams.Stderr, "%s: warning: priv-guard is OFF for this process\n", prefix)
	}
	return withPrivGuard(ctx, off)
}

// EOF: "priv_guard.go"
