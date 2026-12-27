package policy // import "github.com/azorg/we/internal/policy"


CONSTANTS

const (
	// DefaultPolicyFileName is the managed policy filename.
	DefaultPolicyFileName = "policy.yaml"

	// DefaultPolicyDiskPath is the system managed policy path.
	DefaultPolicyDiskPath = "/etc/we"

	// DefaultHookTimeout bounds a managed tool_call_before hook.
	DefaultHookTimeout = 5 * time.Second
)
    Default managed-policy values.


FUNCTIONS

func DefaultPath() string
    DefaultPath returns the managed policy path: WE_MANAGED_POLICY when set,
    otherwise /etc/we/policy.yaml.


TYPES

type DenyRule struct {
	Tool     string `yaml:"tool" json:"tool"`
	Resource string `yaml:"resource,omitempty" json:"resource,omitempty"`
}
    DenyRule denies one tool/resource pattern (wildcards * and ? supported).

type HookConfig struct {
	Command        string `yaml:"command" json:"command"`
	TimeoutSeconds int    `yaml:"timeout-seconds,omitempty" json:"timeout-seconds,omitempty"`
}
    HookConfig configures the fail-closed tool_call_before managed hook.

type Policy struct {
	Version        int         `yaml:"version" json:"version"`
	PermissionMode string      `yaml:"permission-mode,omitempty" json:"permission-mode,omitempty"`
	DenyTools      []string    `yaml:"deny-tools,omitempty" json:"deny-tools,omitempty"`
	DenyResources  []DenyRule  `yaml:"deny-resources,omitempty" json:"deny-resources,omitempty"`
	RequireSandbox bool        `yaml:"require-sandbox,omitempty" json:"require-sandbox,omitempty"`
	ToolCallBefore *HookConfig `yaml:"tool-call-before,omitempty" json:"tool-call-before,omitempty"`

	// Source is the file path the policy was loaded from (not serialized).
	Source string `yaml:"-" json:"-"`
}
    Policy is the highest-priority managed policy loaded from a system path or
    WE_MANAGED_POLICY. It can only tighten behavior, never widen it.

func Load() (*Policy, error)
    Load reads the managed policy. A missing file returns (nil, nil); an invalid
    policy is an error (fail-closed).

func LoadPath(path string) (*Policy, error)
    LoadPath reads a policy from path.

func (p *Policy) CapMode(current string) string
    CapMode returns the stricter of current and the managed policy cap. An empty
    policy or cap leaves current unchanged.

func (p *Policy) Check(tool, resource string) (bool, string)
    Check reports whether tool/resource is allowed by deny
    lists. The returned reason is a stable machine code
    (managed_tool_denied/managed_resource_denied).

func (p *Policy) RunHook(ctx context.Context, tool, resource string, input []byte, workDir, mode string) error
    RunHook executes the managed tool_call_before hook. Any error, timeout or
    non-zero exit is a denial (fail-closed, REQ-SEC-034).

