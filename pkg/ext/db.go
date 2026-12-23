// File: "db.go"

package ext

import (
	"context"
	"math"
)

// DBHandle is one isolated SQLite handle exposed to a Lua extension through
// we.db.open. The host implements SQL isolation, permissions, quotas,
// transactions and statement limits; the Lua runtime only validates and
// converts values.
type DBHandle interface {
	// Exec runs one statement that returns no rows and reports changes and
	// the last inserted row id.
	Exec(ctx context.Context, query string, args []any) (changes int64, lastInsertID int64, err error)

	// Query runs one SELECT-like statement and returns up to maxRows rows as
	// column-name/value maps.
	Query(ctx context.Context, query string, args []any, maxRows int) ([]map[string]any, error)

	// Begin starts an immediate transaction on the handle.
	Begin(ctx context.Context) error

	// Commit commits the active transaction.
	Commit(ctx context.Context) error

	// Rollback rolls back the active transaction.
	Rollback(ctx context.Context) error

	// UserVersion returns PRAGMA user_version for migrations.
	UserVersion(ctx context.Context) (int64, error)

	// SetUserVersion sets PRAGMA user_version to a non-negative 31-bit value.
	SetUserVersion(ctx context.Context, version int64) error

	// Close closes the connection; further calls return an error.
	Close() error
}

// ManifestDBMaxMBDefault is the default per-extension SQLite quota in MiB.
const ManifestDBMaxMBDefault = 32

// ManifestDBMaxMBMax is the maximum allowed per-extension SQLite quota.
const ManifestDBMaxMBMax = 256

// ManifestDBMaxMB parses permissions.limits.db-max-mb. The boolean result is
// false for an invalid value; an absent field returns the default and true.
func ManifestDBMaxMB(m Manifest) (int, bool) {
	raw, present := m.Permissions["limits"]
	if !present {
		return ManifestDBMaxMBDefault, true
	}
	limits, ok := raw.(map[string]any)
	if !ok {
		return 0, false
	}
	value, present := limits["db-max-mb"]
	if !present {
		return ManifestDBMaxMBDefault, true
	}
	var mb int64
	switch n := value.(type) {
	case int:
		mb = int64(n)
	case int64:
		mb = n
	case uint64:
		if n > math.MaxInt64 {
			return 0, false
		}
		mb = int64(n)
	case float64:
		if n != math.Trunc(n) || n < 1 || n > ManifestDBMaxMBMax {
			return 0, false
		}
		mb = int64(n)
	default:
		return 0, false
	}
	if mb < 1 || mb > ManifestDBMaxMBMax {
		return 0, false
	}
	return int(mb), true
}

// EOF: "db.go"
