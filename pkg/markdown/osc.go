// File: "osc.go"

package markdown

// OSC 133 prompt boundary markers used by TUI transcript navigation. They
// must only be emitted on interactive terminals and never in pipes/logs.
const (
	// OSC133A marks the prompt start.
	OSC133A = "\x1b]133;A\x07"

	// OSC133B marks the command/input start.
	OSC133B = "\x1b]133;B\x07"

	// OSC133C marks the command output/result start.
	OSC133C = "\x1b]133;C\x07"
)

// EOF: "osc.go"
