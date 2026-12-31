package covspec // import "github.com/azorg/we/tools/configcoverage/covspec"

Package covspec carries the shared specification of the configuration coverage
gate (INV-CFG-002, SPEC-W W-REQ-13/14/15): the W-REQ-14 exception whitelist, the
fixture instances used to expand template leaves, the operation-node exclusions
shared with the CLI applets and the probe values that make every schema leaf
writable.

The package is imported by the gate tool (tools/configcoverage) and by the
package tests of internal/config, internal/cmd and internal/tui, so all surfaces
assert the same specification.

CONSTANTS

const (
	// ProviderName is the fixture provider name (models.yaml).
	ProviderName = "p1"

	// ModelID is the fixture model id under ProviderName (models.yaml).
	ModelID = "m1"

	// MCPServerStdio is the fixture stdio MCP server name (mcp.yaml).
	MCPServerStdio = "srv1"

	// MCPServerHTTP is the fixture HTTP MCP server name (mcp.yaml).
	MCPServerHTTP = "srv2"

	// AuthProvider is the fixture auth.yaml entry provider.
	AuthProvider = "p1"
)
    Fixture instances used to expand template schema leaves: one provider with
    one model, one stdio MCP server, one HTTP MCP server and one credential
    provider. The gate tests seed exactly these names.

const LeafCount = 264
    LeafCount is the number of option leaves of the live matrix:
    263 leaves of config.BuildMenuTree() (config 128, models 33, keys 66,
    mcp 13, permissions 17, trust 3, auth 3) plus the redaction.yaml leaf
    projects.<workspace>.policy.

const TemplateLeafCount = 64
    TemplateLeafCount is the number of schema leaves with template segments
    (<name>, <id>, <provider>, <workspace>, rules[]).


FUNCTIONS

func AppletRoutedOps() map[string]bool
    AppletRoutedOps returns a copy of the operation nodes routed by the shared
    CLI/TUI applet layer rather than the menu source.

func ConcretePath(path, workspace string) string
    ConcretePath expands the template placeholders of a schema leaf path to
    the fixture instances: provider "p1", model "m1", stdio server "srv1", HTTP
    server "srv2" (url and oauth leaves), auth provider "p1", workspace ws and
    rule index 0. The path may be branch-relative or canonical <branch>:<path>;
    the branch prefix is preserved when present.

func Probe(src ProbeSource, concrete, schema string, kind menu.ValueKind) string
    Probe returns a value accepted by Set for the schema leaf: a menu choice
    different from the current value when one exists, then the pinned fallback
    value of the schema path, then a value derived from the value kind.
    concrete is the addressable path with template instances expanded, schema is
    the canonical menu path with template placeholders.

func ProbeValue(path string) (string, bool)
    ProbeValue returns the pinned probe value of a schema leaf path and reports
    whether the path has one.

func Whitelist() map[string]Rule
    Whitelist returns a copy of the W-REQ-14 exception set (path -> rule).


TYPES

type ProbeSource interface {
	Get(path string) (string, error)
	Choices(path string) ([]menu.Choice, error)
}
    ProbeSource is the minimal menu source surface needed to pick a probe value
    for a leaf.

type Rule struct {
	// OpOnly leaves are managed by command operations: get works, set and
	// unset are rejected with a managed-by hint (W-REQ-14).
	OpOnly bool

	// SetBlocked leaves are read+reset reachable, but set is rejected
	// because the value is derived or fixed (W-REQ-14).
	SetBlocked bool

	// UnsetBlocked leaves are read+write reachable, but unset is rejected
	// because the field is required (W-REQ-14).
	UnsetBlocked bool

	// Telemetry is the fixed-false setting: set accepts only "false" and
	// unset resets it (W-REQ-14).
	Telemetry bool

	// Transport marks the mcp server transport fields (url/command): they
	// are required and mutually exclusive, so one direction is rejected per
	// server transport (W-REQ-14 validation constraint).
	Transport bool
}
    Rule describes the accessibility exception of one leaf that is exempt
    from the full read+write+reset contract of INV-CFG-002. The only allowed
    exceptions are fixed by SPEC-W W-REQ-14; anything else fails the gate.

func RuleFor(path string) (Rule, bool)
    RuleFor returns the W-REQ-14 rule of a schema leaf path, if any.

func (r Rule) SetAllowed() bool
    SetAllowed reports whether a leaf must be writable (W-REQ-14 leaves may
    reject set; the telemetry leaf is asserted separately because it accepts
    only "false").

func (r Rule) UnsetAllowed() bool
    UnsetAllowed reports whether a leaf must be resettable (W-REQ-14 leaves may
    reject unset).

