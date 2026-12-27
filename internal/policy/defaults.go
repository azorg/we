// File: "defaults.go"

package policy

import "time"

// Default managed-policy values.
const (
	// DefaultPolicyFileName is the managed policy filename.
	DefaultPolicyFileName = "policy.yaml"

	// DefaultPolicyDiskPath is the system managed policy path.
	DefaultPolicyDiskPath = "/etc/we"

	// DefaultHookTimeout bounds a managed tool_call_before hook.
	DefaultHookTimeout = 5 * time.Second
)

// EOF: "defaults.go"
