// File: "format.go"

package bytesize

import (
	"fmt"
	"math"
)

const (
	// formatScale converts the two-decimal rounding threshold.
	formatScale = 100
)

var units = [...]string{"B", "K", "M", "G", "T", "P", "E"}

// FormatUint formats a non-negative byte count with human-readable units.
// Counts below Base are printed as integer bytes; larger values are scaled to
// K/M/G/T/P/E with two decimal places.
func FormatUint(n uint64) string {
	if n < Base {
		return fmt.Sprintf("%d%s", n, units[0])
	}
	value := float64(n)
	unit := 0
	for value >= Base && unit < len(units)-1 {
		value /= Base
		unit++
	}
	// Avoid showing e.g. "1024.00 K" when rounding reaches the next unit.
	if unit < len(units)-1 && math.Round(value*formatScale)/formatScale >= Base {
		value /= Base
		unit++
	}
	return fmt.Sprintf("%.2f%s", value, units[unit])
}

// Format formats a signed byte count with human-readable units. Negative
// counts keep a leading minus sign.
func Format(n int64) string {
	if n < 0 {
		// #nosec G115 -- uint64(-(n+1))+1 avoids signed overflow for MinInt64
		u := uint64(-(n + 1)) + 1
		return "-" + FormatUint(u)
	}
	return FormatUint(uint64(n))
}

// EOF: "format.go"
