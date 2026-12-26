// File: "spec.go"

package covspec

import (
	"strings"

	"github.com/azorg/we/pkg/menu"
)

// Fixture instances used to expand template schema leaves: one provider with
// one model, one stdio MCP server, one HTTP MCP server and one credential
// provider. The gate tests seed exactly these names.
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

// LeafCount is the number of option leaves of the live matrix: 276 leaves of
// config.BuildMenuTree() (config 141, models 33, keys 66, mcp 13,
// permissions 17, trust 3, auth 3) plus the redaction.yaml leaf
// projects.<workspace>.policy.
const LeafCount = 277

// TemplateLeafCount is the number of schema leaves with template segments
// (<name>, <id>, <provider>, <workspace>, rules[]).
const TemplateLeafCount = 64

// Rule describes the accessibility exception of one leaf that is exempt from
// the full read+write+reset contract of INV-CFG-002. The only allowed
// exceptions are fixed by SPEC-W W-REQ-14; anything else fails the gate.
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

// whitelist is the ONLY allowed exception set for INV-CFG-002 (SPEC-W
// W-REQ-14). Keys are canonical menu paths with template placeholders left
// in place; every entry documents its W-REQ-14 reason.
var whitelist = map[string]Rule{
	// W-REQ-14: runtime last model, managed by /model selection.
	"models:last-model": {OpOnly: true},
	// W-REQ-14: internal fallback reference derived from default-model.
	"models:default-ref": {SetBlocked: true},
	// W-REQ-14: required provider endpoint kind, managed by model operations.
	"models:providers.<name>.api": {UnsetBlocked: true},
	// W-REQ-14: mcp server transport fields are required and mutually
	// exclusive (validation constraint, not an accessibility gap).
	"mcp:servers.<name>.url":     {Transport: true},
	"mcp:servers.<name>.command": {Transport: true},
	// W-REQ-14: credential type is derived from the set/login secret kind.
	"auth:entries.<provider>.type": {SetBlocked: true},
	// W-REQ-14: trust timestamp metadata, managed by allow/deny/reset.
	"trust:decisions.<workspace>.updated": {SetBlocked: true},
	// W-REQ-14: telemetry is always disabled; only "false"/reset is accepted.
	"config:telemetry": {Telemetry: true},
	// W-REQ-14: internal store format versions (metadata, read-only).
	"permissions:version": {OpOnly: true},
	"trust:version":       {OpOnly: true},
}

// permissionRuleFields are the 16 permission rule fields (W-REQ-14): rule
// fields are managed by allow/deny/revoke/reset, and id/created/source/
// workspace are read-only metadata.
var permissionRuleFields = []string{"id", "tool", "resource", "effect", "scope", "created", "source", "workspace"}

func init() {
	for _, field := range permissionRuleFields {
		whitelist["permissions:user.rules[]."+field] = Rule{OpOnly: true}
		whitelist["permissions:projects.<workspace>.rules[]."+field] = Rule{OpOnly: true}
	}
}

// Whitelist returns a copy of the W-REQ-14 exception set (path -> rule).
func Whitelist() map[string]Rule {
	out := make(map[string]Rule, len(whitelist))
	for path, rule := range whitelist {
		out[path] = rule
	}
	return out
}

// RuleFor returns the W-REQ-14 rule of a schema leaf path, if any.
func RuleFor(path string) (Rule, bool) {
	rule, ok := whitelist[path]
	return rule, ok
}

// SetAllowed reports whether a leaf must be writable (W-REQ-14 leaves may
// reject set; the telemetry leaf is asserted separately because it accepts
// only "false").
func (r Rule) SetAllowed() bool { return !r.OpOnly && !r.SetBlocked }

// UnsetAllowed reports whether a leaf must be resettable (W-REQ-14 leaves may
// reject unset).
func (r Rule) UnsetAllowed() bool { return !r.OpOnly && !r.UnsetBlocked && !r.Transport }

// ConcretePath expands the template placeholders of a schema leaf path to the
// fixture instances: provider "p1", model "m1", stdio server "srv1", HTTP
// server "srv2" (url and oauth leaves), auth provider "p1", workspace ws and
// rule index 0. The path may be branch-relative or canonical <branch>:<path>;
// the branch prefix is preserved when present.
func ConcretePath(path, workspace string) string {
	branch, rel, hasBranch := strings.Cut(path, ":")
	if !hasBranch {
		rel, branch = path, ""
	}
	rel = strings.ReplaceAll(rel, "<workspace>", workspace)
	rel = strings.ReplaceAll(rel, "<provider>", AuthProvider)
	rel = strings.ReplaceAll(rel, "rules[]", "rules[0]")
	rel = strings.ReplaceAll(rel, "<id>", ModelID)
	if branch == "mcp" || strings.Contains(rel, "servers.<name>") {
		name := MCPServerStdio
		if strings.Contains(rel, ".url") || strings.Contains(rel, ".oauth.") {
			name = MCPServerHTTP
		}
		rel = strings.ReplaceAll(rel, "<name>", name)
	} else {
		rel = strings.ReplaceAll(rel, "<name>", ProviderName)
	}
	if hasBranch {
		return branch + ":" + rel
	}
	return rel
}

// appletRoutedOps lists the operation nodes whose implementation lives in the
// CLI applets shared with the TUI routing layer (SPEC-W W-REQ-13, D-130 5.5)
// instead of the menu source; the CLI and TUI gates assert them directly.
var appletRoutedOps = map[string]bool{
	"mcp:enable": true, "mcp:disable": true, "mcp:expose": true,
	"mcp:probe": true, "mcp:call": true, "mcp:login": true, "mcp:logout": true,
	"permissions:mode":    true,
	"redaction:status":    true,
	"redaction:policy":    true,
	"redaction:reset":     true,
	"redaction:preview":   true,
	"redaction:templates": true,
}

// AppletRoutedOps returns a copy of the operation nodes routed by the shared
// CLI/TUI applet layer rather than the menu source.
func AppletRoutedOps() map[string]bool {
	out := make(map[string]bool, len(appletRoutedOps))
	for path := range appletRoutedOps {
		out[path] = true
	}
	return out
}

// fallbackValues pins probe values for leaves whose default value is empty or
// whose setter validates the value shape, so the write reaches the real
// domain setter instead of failing on parsing.
var fallbackValues = map[string]string{
	"config:provider-auto-resume.delay":                 "90s",
	"config:provider-auto-resume.max-delay":             "6m",
	"config:defaultProvider":                            "p1",
	"config:defaultThinkingLevel":                       "low",
	"config:thinkingBudgets":                            "high=8192",
	"config:modelThinkingLevels":                        "p1/m1=high",
	"config:extensions.dir":                             "extensions",
	"config:extensions.paths":                           "extensions/one",
	"config:extensions.sources":                         "extensions/a",
	"config:extensions.catalogs":                        "extensions/catalog",
	"config:extensions.enabled":                         "one",
	"config:extensions.disabled":                        "two",
	"config:extensions.defaultPermissions":              "read",
	"config:paths.extensionDir":                         "extensions",
	"config:paths.agentDir":                             "agent",
	"config:externalEditor":                             "vi",
	"config:shellPath":                                  "/bin/sh",
	"config:shellCommandPrefix":                         "true",
	"config:httpIdleTimeoutMs":                          "1000",
	"config:http-proxy":                                 "",
	"config:session-dir":                                "default",
	"config:sessionDir":                                 "default",
	"config:sessions.dir":                               "default",
	"config:paths.sessionDir":                           "default",
	"config:packages":                                   "pack/one",
	"config:skills":                                     "skills/one",
	"config:prompts":                                    "prompts/one",
	"config:themes":                                     "themes/one",
	"config:enabledModels":                              "p1/m1",
	"config:defaultTools":                               "read",
	"config:tools.defaultTools":                         "read",
	"config:tools.allow":                                "read",
	"config:tools.deny":                                 "bash",
	"config:redaction.entities":                         "EMAIL",
	"config:redaction.allowlist":                        "literal",
	"config:redaction.tags":                             "EMAIL:em",
	"models:default-model":                              "p1/m1",
	"models:providers.<name>.base-url":                  "http://127.0.0.1:2",
	"models:providers.<name>.proxy":                     "http://127.0.0.1:3128",
	"models:providers.<name>.headers":                   "X-Test=1",
	"models:providers.<name>.models.<id>.base-url":      "http://127.0.0.1:2",
	"models:providers.<name>.models.<id>.proxy":         "http://127.0.0.1:3128",
	"models:providers.<name>.models.<id>.headers":       "X-Test=1",
	"models:providers.<name>.models.<id>.compat":        "k=v",
	"models:providers.<name>.models.<id>.input":         "text",
	"models:providers.<name>.models.<id>.output":        "text",
	"models:providers.<name>.models.<id>.currency":      "USD",
	"mcp:servers.<name>.url":                            "https://example.org/mcp",
	"mcp:servers.<name>.command":                        "/bin/true",
	"mcp:servers.<name>.args":                           "--flag",
	"mcp:servers.<name>.env":                            "KEY=VALUE",
	"mcp:servers.<name>.cwd":                            "/tmp",
	"mcp:servers.<name>.headers":                        "X-Test=1",
	"mcp:servers.<name>.oauth.client-id":                "client-id",
	"mcp:servers.<name>.oauth.client-secret":            "client-secret",
	"mcp:servers.<name>.oauth.callback-port":            "8765",
	"mcp:servers.<name>.oauth.auth-server-metadata-url": "https://example.com/.well-known/oauth-authorization-server",
	"mcp:servers.<name>.oauth.scope":                    "mcp",
	"auth:entries.<provider>.key":                       "sk-coverage-value",
	"auth:entries.<provider>.token":                     "token-coverage-value",
	"trust:decisions.<workspace>.decision":              "denied",
	"redaction:projects.<workspace>.policy":             "send",
}

// ProbeValue returns the pinned probe value of a schema leaf path and
// reports whether the path has one.
func ProbeValue(path string) (string, bool) {
	value, ok := fallbackValues[path]
	return value, ok
}

// ProbeSource is the minimal menu source surface needed to pick a probe
// value for a leaf.
type ProbeSource interface {
	Get(path string) (string, error)
	Choices(path string) ([]menu.Choice, error)
}

// Probe returns a value accepted by Set for the schema leaf: a menu choice
// different from the current value when one exists, then the pinned fallback
// value of the schema path, then a value derived from the value kind.
// concrete is the addressable path with template instances expanded, schema
// is the canonical menu path with template placeholders.
func Probe(src ProbeSource, concrete, schema string, kind menu.ValueKind) string {
	current := ""
	if src != nil {
		if v, err := src.Get(concrete); err == nil {
			current = v
		}
		if choices, cerr := src.Choices(concrete); cerr == nil && len(choices) > 0 {
			for _, ch := range choices {
				if ch.Value != current {
					return ch.Value
				}
			}
			return choices[0].Value
		}
	}
	if v, ok := fallbackValues[schema]; ok {
		return v
	}
	switch kind {
	case menu.ValueBool:
		if current == "true" {
			return "false"
		}
		return "true"
	case menu.ValueInt, menu.ValueFloat:
		if current != "" {
			return current
		}
		return "1"
	case menu.ValueList:
		if current != "" {
			return current
		}
		return "x"
	case menu.ValueMap:
		if current != "" {
			return current
		}
		return "k=v"
	case menu.ValueSecret:
		return "coverage-secret-value"
	default:
		if current != "" {
			return current
		}
		return "value"
	}
}

// EOF: "spec.go"
