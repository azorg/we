// File: "priv_guard.go"

package cmd

import (
	"context"
	"flag"
	"strconv"

	"github.com/azorg/we/internal/tools"
)

const privGuardOffFlag = "priv-guard-off"
const privGuardOffHelp = "disable the shell privilege guard for this process"

func bindPrivGuard(ctx context.Context, fs *flag.FlagSet) *bool {
	return fs.Bool(privGuardOffFlag, tools.PrivGuardFrom(ctx).Off(), privGuardOffHelp)
}

func parseGlobalPrivGuard(arg string) (matched, off bool, err error) {
	name, value, hasValue, ok := splitOption(arg)
	if !ok || name != privGuardOffFlag {
		return false, false, nil
	}
	if !hasValue {
		return true, true, nil
	}
	off, err = strconv.ParseBool(value)
	return true, off, err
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
