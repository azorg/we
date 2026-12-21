// File: "command_picker.go"

package tui

import (
	"errors"
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/menu"
)

// pickerBranchID and pickerOptionID are the tree identifiers of the generic
// interactive argument picker: one branch holding a single enum leaf whose
// choices are the allowed values.
const (
	pickerBranchID = "pick"
	pickerOptionID = "value"
)

// pickerSource backs the generic interactive argument picker: the single
// option node exposes the allowed values and the picked value is applied by
// the caller after Enter. It never writes anything on its own.
type pickerSource struct {
	choices []menu.Choice
	free    bool
}

func (p *pickerSource) Get(path string) (string, error) {
	return "", nil
}

func (p *pickerSource) Set(path, value string) error {
	value = strings.TrimSpace(value)
	if value == "" {
		return errors.New("a value is required (TAB cycles, Esc cancels)")
	}
	if p.free {
		if strings.ContainsAny(value, " \t") {
			return fmt.Errorf("invalid value %q (no spaces)", value)
		}
		return nil
	}
	for _, c := range p.choices {
		if strings.EqualFold(c.Value, value) {
			return nil
		}
	}
	var prefix []string
	for _, c := range p.choices {
		if strings.HasPrefix(strings.ToLower(c.Value), strings.ToLower(value)) {
			prefix = append(prefix, c.Value)
		}
	}
	if len(prefix) == 1 {
		return nil
	}
	if len(prefix) > 1 {
		return fmt.Errorf("%q is ambiguous (%s)", value, strings.Join(prefix, ", "))
	}
	return fmt.Errorf("unknown value %q (allowed: %s)", value, choiceValuesList(p.choices))
}

func (p *pickerSource) Unset(path string) error {
	return errors.New("interactive pickers cannot unset a value")
}

func (p *pickerSource) Choices(path string) ([]menu.Choice, error) {
	return p.choices, nil
}

// choiceValuesList joins the choice values for hints and errors.
func choiceValuesList(choices []menu.Choice) string {
	values := make([]string, 0, len(choices))
	for _, c := range choices {
		values = append(values, c.Value)
	}
	return strings.Join(values, ", ")
}

// openValuePicker opens the generic interactive value picker: TAB/Shift+Tab
// cycles the choices (or type a value directly), Enter applies the value
// through apply, Esc cancels without writing. free allows a typed value that
// is not in choices; an empty choice list is a free-text prompt.
func (s *session) openValuePicker(prefix, heading, title, description string, choices []menu.Choice, free bool, cancel string, apply func(value string) string) string {
	tree := menu.NewTree()
	if _, err := tree.AddBranch(pickerBranchID, heading, description); err != nil {
		return "error: " + err.Error()
	}
	if _, err := tree.Add(pickerBranchID, menu.Node{
		ID: pickerOptionID, Kind: menu.KindOption, ValueKind: menu.ValueEnum,
		Title: title, Description: description,
	}); err != nil {
		return "error: " + err.Error()
	}
	src := &pickerSource{choices: choices, free: free}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "error: " + err.Error()
	}
	if _, err := sess.Goto(pickerBranchID + ":" + pickerOptionID); err != nil {
		return "error: " + err.Error()
	}
	view, err := sess.Enter()
	if err != nil {
		return "error: " + err.Error()
	}
	s.closeConfigMenu()
	st := &configMenuState{
		tree:       tree,
		sess:       sess,
		top:        pickerBranchID,
		directEdit: true,
		pickApply:  apply,
		pickCancel: cancel,
		pickHeader: prefix,
	}
	s.cfgMenu = st
	st.syncInput(view, true)
	if view.Error != "" {
		return "error: " + view.Error
	}
	return s.configMenuText(view)
}

// providerChoices lists the configured providers as picker choices (the same
// source as /auth completion).
func (s *session) providerChoices() []menu.Choice {
	items := s.configProviderItems()
	out := make([]menu.Choice, 0, len(items))
	for _, it := range items {
		out = append(out, menu.Choice{Value: it.Value, Label: it.Label, Description: "provider"})
	}
	return out
}

// openAuthProviderPicker opens the provider picker for bare /auth set|login;
// the chosen provider continues to the hidden secret input flow.
func (s *session) openAuthProviderPicker(op string) string {
	desc := "provider name: TAB cycles configured providers; type any provider name"
	return s.openValuePicker("[auth]", "Auth", "Provider", desc, s.providerChoices(), true,
		"/auth "+op+" cancelled", func(value string) string {
			return s.startAuthHiddenInput([]string{value})
		})
}

// openOperationPicker opens the interactive picker or prompt for a bare
// operation that requires a value: /mcp add|edit|remove and
// /permissions allow|deny|revoke. It reports handled=false for operations
// that run without arguments.
func (s *session) openOperationPicker(branch, op string) (string, bool) {
	switch branch {
	case config.BranchMCP:
		switch op {
		case "add":
			return s.openMCPAddPrompt(0, ""), true
		case "edit", "remove":
			return s.openMCPServerPicker(op), true
		}
	case config.BranchPermissions:
		switch op {
		case "allow", "deny":
			return s.openPermissionToolPicker(op), true
		case "revoke":
			return s.openPermissionRevokePicker(), true
		}
	}
	return "", false
}

// mcpServerChoices lists the configured MCP server names as picker choices.
func (s *session) mcpServerChoices() []menu.Choice {
	base := newTUIConfigBase(s)
	choices, err := base.Choices(config.BranchMCP + ":servers")
	if err != nil {
		return nil
	}
	return choices
}

// openMCPServerPicker opens the existing-server picker for bare /mcp edit and
// /mcp remove.
func (s *session) openMCPServerPicker(op string) string {
	choices := s.mcpServerChoices()
	if len(choices) == 0 {
		return "mcp: no servers configured (add one with /mcp add <name> --url <endpoint>|--command <executable>)"
	}
	desc := "existing MCP server name: TAB cycles, Enter applies, Esc cancels"
	return s.openValuePicker("[mcp]", "MCP", "Server", desc, choices, false,
		"/mcp "+op+" cancelled", func(value string) string {
			return s.configActionDirect(config.BranchMCP+":"+op, []string{value})
		})
}

// openMCPAddPrompt asks for the new MCP server name and then for its endpoint
// (http(s) URL or stdio command); the collected values continue to the
// existing /mcp add operation.
func (s *session) openMCPAddPrompt(step int, name string) string {
	if step == 0 {
		desc := "new MCP server name (type a name); Esc cancels"
		return s.openValuePicker("[mcp]", "MCP", "New server name", desc, nil, true,
			"/mcp add cancelled", func(value string) string {
				return s.openMCPAddPrompt(1, value)
			})
	}
	desc := fmt.Sprintf("endpoint of %q: http(s) URL or stdio executable; Esc cancels", name)
	return s.openValuePicker("[mcp]", "MCP", "Server endpoint", desc, nil, true,
		"/mcp add cancelled", func(value string) string {
			args := []string{name}
			if strings.HasPrefix(strings.ToLower(value), "http://") || strings.HasPrefix(strings.ToLower(value), "https://") {
				args = append(args, "--url", value)
			} else {
				args = append(args, "--command", value)
			}
			return s.configActionDirect(config.BranchMCP+":add", args)
		})
}

// permissionToolChoices lists the tools and directives accepted by
// /permissions allow|deny (the same source as completion).
func permissionToolChoices() []string {
	return []string{"read", "write", "edit", "bash", "grep", "find", "ls", "idx", "read-all", "all"}
}

// openPermissionToolPicker opens the tool picker for bare /permissions
// allow|deny; the chosen tool/directive is granted in the default scope.
func (s *session) openPermissionToolPicker(effect string) string {
	tools := permissionToolChoices()
	choices := make([]menu.Choice, 0, len(tools))
	for _, tool := range tools {
		desc := "tool"
		if tool == "read-all" || tool == "all" {
			desc = "directive"
		}
		choices = append(choices, menu.Choice{Value: tool, Label: tool, Description: desc})
	}
	desc := "tool or directive: TAB cycles; type another tool name; Enter applies, Esc cancels"
	title := "Allow tool"
	if effect == "deny" {
		title = "Deny tool"
	}
	return s.openValuePicker("[permissions]", "Permissions", title, desc, choices, true,
		"/permissions "+effect+" cancelled", func(value string) string {
			return s.configActionDirect(config.BranchPermissions+":"+effect, []string{value})
		})
}

// permissionService returns the permission service for the session workspace.
func (s *session) permissionService() (*perm.Service, error) {
	if s.permissions != nil {
		return s.permissions, nil
	}
	ws := strings.TrimSpace(s.opts.WorkDir)
	if ws == "" {
		if wd, err := os.Getwd(); err == nil {
			ws = wd
		}
	}
	return perm.NewService(config.DefaultDir(), ws)
}

// permissionRuleChoices lists the revocable rules (rule id, or tool name when
// the rule has no id) as picker choices.
func (s *session) permissionRuleChoices() []menu.Choice {
	svc, err := s.permissionService()
	if err != nil {
		return nil
	}
	entries, err := svc.List()
	if err != nil {
		return nil
	}
	out := make([]menu.Choice, 0, len(entries))
	for _, e := range entries {
		if strings.TrimSpace(e.Source) == "project-file" {
			// Project-local policy files are read-only for the commands.
			continue
		}
		value := strings.TrimSpace(e.ID)
		if value == "" {
			value = strings.TrimSpace(e.Tool)
		}
		if value == "" {
			continue
		}
		label := strings.TrimSpace(e.Tool)
		if res := strings.TrimSpace(e.Resource); res != "" {
			label += " " + res
		}
		desc := strings.TrimSpace(string(e.Effect) + " " + string(e.Scope) + " (" + e.Source + ")")
		out = append(out, menu.Choice{Value: value, Label: label, Description: desc})
	}
	return out
}

// openPermissionRevokePicker opens the existing-rule picker for bare
// /permissions revoke.
func (s *session) openPermissionRevokePicker() string {
	choices := s.permissionRuleChoices()
	if len(choices) == 0 {
		return "permissions: no rules to revoke (see /permissions list)"
	}
	desc := "existing rule id or tool: TAB cycles; Enter revokes, Esc cancels"
	return s.openValuePicker("[permissions]", "Permissions", "Revoke rule", desc, choices, true,
		"/permissions revoke cancelled", func(value string) string {
			return s.configActionDirect(config.BranchPermissions+":revoke", []string{value})
		})
}

// hasUnsetLeaf reports whether node contains at least one unsettable
// config.yaml leaf.
func hasUnsetLeaf(node *menu.Node, keys map[string]bool) bool {
	if node == nil {
		return false
	}
	for _, child := range node.Children {
		switch child.Kind {
		case menu.KindOption:
			if keys[strings.TrimPrefix(child.Path, config.BranchConfig+":")] {
				return true
			}
		case menu.KindSection:
			if hasUnsetLeaf(child, keys) {
				return true
			}
		}
	}
	return false
}

// unsetMenuTree returns the configuration tree pruned to the leaves that
// /config unset accepts: operations, non-unsettable leaves and sections
// without unsettable leaves are dropped.
func unsetMenuTree() (*menu.Tree, error) {
	src := config.BuildMenuTree()
	keys := make(map[string]bool)
	for _, key := range config.ConfigOptionKeys() {
		keys[key] = true
	}
	root, err := src.Find(config.BranchConfig)
	if err != nil || root == nil {
		return nil, fmt.Errorf("config: missing %s branch", config.BranchConfig)
	}
	tr := menu.NewTree()
	if _, err := tr.AddBranch(config.BranchConfig, root.Title, root.Description); err != nil {
		return nil, err
	}
	var copyChildren func(parent *menu.Node) error
	copyChildren = func(parent *menu.Node) error {
		for _, child := range parent.Children {
			switch child.Kind {
			case menu.KindOption:
				if !keys[strings.TrimPrefix(child.Path, config.BranchConfig+":")] {
					continue
				}
			case menu.KindSection:
				if !hasUnsetLeaf(child, keys) {
					continue
				}
			default:
				continue
			}
			if _, err := tr.Add(parent.Path, menu.Node{
				ID: child.ID, Kind: child.Kind, ValueKind: child.ValueKind,
				Title: child.Title, Description: child.Description,
				Live: child.Live, RestartRequired: child.RestartRequired,
				Sensitive: child.Sensitive,
			}); err != nil {
				return err
			}
			if child.Kind == menu.KindSection {
				if err := copyChildren(child); err != nil {
					return err
				}
			}
		}
		return nil
	}
	if err := copyChildren(root); err != nil {
		return nil, err
	}
	if err := tr.Validate(); err != nil {
		return nil, err
	}
	return tr, nil
}

// openUnsetMenu opens the interactive picker for bare /config unset: the
// configuration tree pruned to unsettable leaves, where Enter unsets the
// selected leaf and Esc cancels without writing.
func (s *session) openUnsetMenu() string {
	tree, err := unsetMenuTree()
	if err != nil {
		return "error: " + err.Error()
	}
	base := newTUIConfigBase(s)
	src := &tuiConfigSource{base: base, s: s}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "error: " + err.Error()
	}
	view, err := sess.Goto(config.BranchConfig)
	if err != nil {
		return "error: " + err.Error()
	}
	s.closeConfigMenu()
	st := &configMenuState{
		tree:       tree,
		source:     src,
		sess:       sess,
		top:        config.BranchConfig,
		unsetMode:  true,
		pickCancel: "/config unset cancelled",
	}
	s.cfgMenu = st
	st.syncInput(view, true)
	if view.Error != "" {
		return "error: " + view.Error
	}
	return s.configMenuText(view)
}

// EOF: "command_picker.go"
