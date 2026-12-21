package agent // import "github.com/azorg/we/internal/agent"


FUNCTIONS

func ResolveModel(callModel, roleModel, parentModel, defaultModel string) string
    ResolveModel applies the subagent model priority: explicit call model > role
    model > parent model > default model.


TYPES

type Role struct {
	// Name is the role identifier.
	Name string `json:"name"`

	// Description is a short role summary.
	Description string `json:"description,omitempty"`

	// Model is the optional provider/model[:thinking] override.
	Model string `json:"model,omitempty"`

	// MaxSteps and MaxTokens are optional per-role limits.
	MaxSteps  int `json:"max-steps,omitempty"`
	MaxTokens int `json:"max-tokens,omitempty"`

	// MaxDurationSeconds is an optional per-role wall-clock limit.
	MaxDurationSeconds int `json:"max-duration-seconds,omitempty"`

	// SystemPrompt is the markdown body after frontmatter.
	SystemPrompt string `json:"-"`

	// Path is the source file path.
	Path string `json:"path,omitempty"`
}
    Role describes a subagent role loaded from agents/*.md.

func FindRole(roles []Role, name string) (Role, bool)
    FindRole returns the role by name.

func LoadRoles(roots ...string) []Role
    LoadRoles discovers agents/*.md roles under roots. Frontmatter keys: name,
    description, model, max-steps, max-tokens.

