// File: "priv_guard.go"

package tools

import (
	"context"
	"sync/atomic"
)

// PrivGuard carries the operator's process-local shell privilege setting.
// Its zero value, or an absent guard, keeps the protection on.
type PrivGuard struct{ off atomic.Bool }

// Off reports whether the operator disabled the application-level check.
func (g *PrivGuard) Off() bool { return g != nil && g.off.Load() }

// SetOff updates the guard for subsequent shell calls.
func (g *PrivGuard) SetOff(off bool) { g.off.Store(off) }

// WithPrivGuard carries the guard to the shell execution boundary.
func WithPrivGuard(ctx context.Context, g *PrivGuard) context.Context {
	return context.WithValue(ctx, privGuardKey{}, g)
}

// PrivGuardFrom returns the guard carried by ctx, or nil for the default.
func PrivGuardFrom(ctx context.Context) *PrivGuard {
	g, _ := ctx.Value(privGuardKey{}).(*PrivGuard)
	return g
}

type privGuardKey struct{}

// EOF: "priv_guard.go"
