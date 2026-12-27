package trust // import "github.com/azorg/we/pkg/trust"


CONSTANTS

const (
	// DefaultAgentDirName is the fallback agent directory name.
	DefaultAgentDirName = ".we"

	// DefaultTrustFile is the default trust store filename.
	DefaultTrustFile = "trust.yaml"
)
    Default trust store locations.


FUNCTIONS

func Canonical(workspace string) (string, error)
    Canonical resolves a workspace path to a canonical absolute path.

func DefaultDir() string
    DefaultDir returns the agent directory.

func Path(dir string) string
    Path returns the trust store path in dir (trust.yaml default, trust.json
    second/legacy).

func Reset(dir, workspace string) error
    Reset removes a saved decision for workspace.

func Set(dir, workspace string, d Decision) error
    Set saves a trusted/denied decision for workspace.


TYPES

type Decision string
    Decision is a saved project trust decision.

const (
	// Ask requires a decision (default).
	Ask Decision = "ask"

	// Trusted loads project resources.
	Trusted Decision = "trusted"

	// Denied blocks project resources.
	Denied Decision = "denied"
)
    Decision is a saved project trust decision.

func Get(dir, workspace string) (Decision, error)
    Get returns the decision for workspace (Ask when none saved).

type Entry struct {
	Path     string   `json:"path" yaml:"path"`
	Decision Decision `json:"decision" yaml:"decision"`
	Updated  string   `json:"updated,omitempty" yaml:"updated,omitempty"`
}
    Entry is one saved trust record.

func List(dir string) ([]Entry, error)
    List returns all decisions sorted by path.

