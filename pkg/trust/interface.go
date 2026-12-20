// File: "interface.go"

package trust

// Decision is a saved project trust decision.
type Decision string

const (
	// Ask requires a decision (default).
	Ask Decision = "ask"
	// Trusted loads project resources.
	Trusted Decision = "trusted"
	// Denied blocks project resources.
	Denied Decision = "denied"
)

// Entry is one saved trust record.
type Entry struct {
	Path     string   `json:"path" yaml:"path"`
	Decision Decision `json:"decision" yaml:"decision"`
	Updated  string   `json:"updated,omitempty" yaml:"updated,omitempty"`
}

// EOF: "interface.go"
