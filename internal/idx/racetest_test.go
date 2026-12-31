//go:build race

// File: "racetest_test.go"

package idx

// testRaceEnabled reports whether the race detector instruments the test
// binary (BUG-0181).
const testRaceEnabled = true
