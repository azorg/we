// File: "config_menu.go"

package tui

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/pkg/menu"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/redact/detect"
	"github.com/azorg/we/pkg/trust"
)

// configMenuState holds the active interactive /config tree session.
type configMenuState struct {
	tree           *menu.Tree
	source         *tuiConfigSource
	sess           *menu.Session
	top            string
	input          []rune
	inputEdited    bool
	directEdit     bool
	redactionFlow  string
	redactionValue string
	unsetMode      bool
	pickApply      func(value string) string
	pickCancel     string
	pickHeader     string
}

// tuiConfigSource adapts config.MenuSource to the TUI session so mutations
// apply live state and branch operations can reuse TUI wizard/energy flows.
type tuiConfigSource struct {
	base         *config.MenuSource
	s            *session
	authProvider string
}

func newTUIConfigBase(s *session) *config.MenuSource {
	base := config.NewMenuSource(config.NewService(config.DefaultDir()))
	base.SetThemes(s.themeNames())
	base.Workspace = s.opts.WorkDir
	if strings.TrimSpace(s.configFilePath) != "" {
		// The per-file command addressed another file (--path FILE or
		// --scope project; W-REQ-15).
		base.Service().Path = s.configFilePath
	}
	return base
}

// configFileTarget holds the file addressing options of one per-file command
// invocation (W-REQ-15): --path FILE for config/models/mcp and --scope
// project [--project <ws>] for mcp.
type configFileTarget struct {
	path    string
	scope   string
	project string
}

// extractConfigFileTarget pulls the addressing options out of the arguments
// of a per-file command so the path/operation forms and the interactive tree
// address the same file. The options are recognised for config, models and
// mcp only; other commands keep --scope/--project as operation flags.
func extractConfigFileTarget(branch string, args []string) ([]string, configFileTarget, error) {
	var target configFileTarget
	if branch != config.BranchConfig && branch != config.BranchModels && branch != config.BranchMCP {
		return args, target, nil
	}
	var rest []string
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--path":
			if i+1 >= len(args) {
				return nil, target, errors.New("--path requires a value")
			}
			i++
			target.path = args[i]
		case strings.HasPrefix(a, "--path="):
			target.path = strings.TrimPrefix(a, "--path=")
		case branch == config.BranchMCP && a == "--scope":
			if i+1 >= len(args) {
				return nil, target, errors.New("--scope requires a value (global|project)")
			}
			i++
			target.scope = args[i]
		case branch == config.BranchMCP && strings.HasPrefix(a, "--scope="):
			target.scope = strings.TrimPrefix(a, "--scope=")
		case branch == config.BranchMCP && a == "--project":
			if i+1 >= len(args) {
				return nil, target, errors.New("--project requires a workspace path")
			}
			i++
			target.project = args[i]
		case branch == config.BranchMCP && strings.HasPrefix(a, "--project="):
			target.project = strings.TrimPrefix(a, "--project=")
		default:
			rest = append(rest, a)
		}
	}
	switch strings.ToLower(strings.TrimSpace(target.scope)) {
	case "", "global", "project":
	default:
		return nil, target, fmt.Errorf("invalid --scope %q (want global|project)", target.scope)
	}
	return rest, target, nil
}

// targetPath resolves the addressed configuration file ("" keeps the default
// user file).
func (s *session) configTargetPath(target configFileTarget) string {
	if strings.TrimSpace(target.path) != "" {
		return target.path
	}
	if strings.EqualFold(strings.TrimSpace(target.scope), "project") {
		ws := strings.TrimSpace(target.project)
		if ws == "" {
			ws = strings.TrimSpace(s.opts.WorkDir)
		}
		if ws == "" {
			ws, _ = os.Getwd()
		}
		return config.MCPTargetPath("", "", "project", ws)
	}
	return ""
}

func (a *tuiConfigSource) mapPath(path string) string {
	p := menu.NormalizeToken(path)
	if a.authProvider != "" {
		prefix := "auth:entries.<provider>."
		if strings.HasPrefix(p, prefix) {
			return "auth:entries." + a.authProvider + "." + strings.TrimPrefix(p, prefix)
		}
	}
	return p
}

func (a *tuiConfigSource) Get(path string) (string, error) {
	return a.base.Get(a.mapPath(path))
}

func (a *tuiConfigSource) Set(path, value string) error {
	realPath := a.mapPath(path)
	if a.authProvider == "" && strings.Contains(realPath, "<provider>") && strings.HasPrefix(realPath, "auth:") {
		return errors.New("config: auth credential path requires a provider (use /auth set <provider>)")
	}
	if err := a.base.Set(realPath, value); err != nil {
		return err
	}
	a.s.afterConfigMutation(realPath, value)
	return nil
}

func (a *tuiConfigSource) Unset(path string) error {
	realPath := a.mapPath(path)
	if err := a.base.Unset(realPath); err != nil {
		return err
	}
	a.s.afterConfigMutation(realPath, "")
	return nil
}

func (a *tuiConfigSource) Choices(path string) ([]menu.Choice, error) {
	return a.base.Choices(a.mapPath(path))
}

func (a *tuiConfigSource) Select(path, value string) (string, error) {
	return a.base.Select(a.mapPath(path), value)
}

func (a *tuiConfigSource) RunAction(path string) (string, error) {
	return a.RunActionArgs(path, nil)
}

func (a *tuiConfigSource) RunActionArgs(path string, args []string) (string, error) {
	return a.s.runTUIConfigAction(a, path, args)
}

// redactionMenuSource backs the interactive /redaction policy flow.
// It stores the pending value/scope without writing until the final Enter.
type redactionMenuSource struct {
	s     *session
	stage string
	value string
}

func (r *redactionMenuSource) currentScope() string {
	if r != nil && r.s != nil {
		if r.s.redaction != nil && r.s.redaction.SessionPolicy() != "" {
			return "session"
		}
		if proj, err := config.ProjectRedactionPolicy(r.s.agentDir(), r.s.opts.WorkDir); err == nil && proj != "" {
			return "project"
		}
	}
	return "global"
}

func (r *redactionMenuSource) Get(path string) (string, error) {
	path = menu.NormalizeToken(path)
	switch path {
	case "config:redaction.scope":
		return r.currentScope(), nil
	case "config:redaction.preview":
		return "", nil
	default:
		return "", fmt.Errorf("config: unknown interactive redaction path %q", path)
	}
}

func (r *redactionMenuSource) Set(path, value string) error {
	path = menu.NormalizeToken(path)
	value = strings.ToLower(strings.TrimSpace(value))
	switch path {
	case "config:redaction.scope":
		if r.stage != "scope" {
			return errors.New("config: redaction scope stage mismatch")
		}
		switch value {
		case "session", "project", "global":
			return nil
		default:
			return fmt.Errorf("config: invalid redaction policy scope %q (session|project|global)", value)
		}
	case "config:redaction.preview":
		if r.stage != "preview" {
			return errors.New("config: redaction preview stage mismatch")
		}
		r.value = value
		return nil
	default:
		return fmt.Errorf("config: unknown interactive redaction path %q", path)
	}
}

func (r *redactionMenuSource) Unset(path string) error {
	return fmt.Errorf("config: interactive redaction path %q cannot be unset", path)
}

func (r *redactionMenuSource) Choices(path string) ([]menu.Choice, error) {
	path = menu.NormalizeToken(path)
	var values []string
	current := ""
	switch path {
	case "config:redaction.scope":
		values = []string{"session", "project", "global"}
		current = r.currentScope()
	case "config:redaction.preview":
		return nil, nil
	default:
		return nil, fmt.Errorf("config: unknown interactive redaction path %q", path)
	}
	out := make([]menu.Choice, 0, len(values))
	for _, v := range values {
		out = append(out, menu.Choice{Value: v, Label: v, Current: v == current})
	}
	return out, nil
}

func redactionMenuTree(stage string) (*menu.Tree, string, error) {
	tr := menu.NewTree()
	if _, err := tr.AddBranch(config.BranchConfig, "Configuration", "redaction policy settings"); err != nil {
		return nil, "", err
	}
	if _, err := tr.AddSection(config.BranchConfig, "redaction", "Redaction", "reversible masking of sensitive data"); err != nil {
		return nil, "", err
	}
	switch stage {
	case "scope":
		if _, err := tr.AddOption("config:redaction", "scope", "Scope", "apply redaction policy to this session, workspace (project) or all workspaces (global)", menu.ValueEnum); err != nil {
			return nil, "", err
		}
		return tr, "config:redaction.scope", nil
	case "preview":
		if _, err := tr.AddOption("config:redaction", "preview", "Preview", "text to mask for the provider without sending", menu.ValueString); err != nil {
			return nil, "", err
		}
		return tr, "config:redaction.preview", nil
	default:
		return nil, "", fmt.Errorf("config: unknown interactive redaction stage %q", stage)
	}
}

// isConfigBranch reports whether name is a top-level configuration branch.
func isConfigBranch(name string) bool {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case config.BranchConfig, config.BranchModels, config.BranchKeys, config.BranchMCP,
		config.BranchPermissions, config.BranchTrust, config.BranchAuth:
		return true
	}
	return false
}

// configBranchNames returns the canonical selectable branch order; the
// config.yaml branch is implicit (the /config root) and is not listed.
func configBranchNames() []string {
	return []string{
		config.BranchModels, config.BranchKeys,
		config.BranchMCP, config.BranchPermissions, config.BranchTrust, config.BranchAuth,
	}
}

func matchTemplateChild(id, seg string) bool {
	if id == seg {
		return true
	}
	if strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") {
		return seg != ""
	}
	if strings.HasSuffix(id, "[]") {
		return strings.HasPrefix(seg, strings.TrimSuffix(id, "[]"))
	}
	return false
}

func isConfigTemplateID(id string) bool {
	return (strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">")) || strings.HasSuffix(id, "[]")
}

func templatePlaceholder(id string) string {
	if strings.HasPrefix(id, "<") && strings.HasSuffix(id, ">") {
		return strings.TrimSuffix(strings.TrimPrefix(id, "<"), ">")
	}
	return ""
}

func resolveConfigSegments(n *menu.Node, segs []string) (*menu.Node, map[string]string) {
	if n == nil {
		return nil, nil
	}
	if len(segs) == 0 {
		return n, map[string]string{}
	}
	for _, child := range n.Children {
		if isConfigTemplateID(child.ID) {
			for k := 1; k <= len(segs); k++ {
				seg := strings.Join(segs[:k], ".")
				if !matchTemplateChild(child.ID, seg) {
					continue
				}
				if k == len(segs) {
					ctx := map[string]string{}
					if name := templatePlaceholder(child.ID); name != "" {
						ctx[name] = seg
					}
					return child, ctx
				}
				if resolved, ctx := resolveConfigSegments(child, segs[k:]); resolved != nil {
					if name := templatePlaceholder(child.ID); name != "" {
						if ctx == nil {
							ctx = map[string]string{}
						}
						ctx[name] = seg
					}
					return resolved, ctx
				}
			}
			continue
		}
		if child.ID != segs[0] {
			continue
		}
		if len(segs) == 1 {
			return child, map[string]string{}
		}
		if resolved, ctx := resolveConfigSegments(child, segs[1:]); resolved != nil {
			return resolved, ctx
		}
	}
	return nil, nil
}

func matchNodeSegments(n *menu.Node, segs []string) *menu.Node {
	resolved, _ := resolveConfigSegments(n, segs)
	return resolved
}

// resolveConfigNode resolves a branch-relative concrete path against the
// schema tree and returns the matched template values by placeholder name.
func resolveConfigNode(tree *menu.Tree, branch, rel string) (*menu.Node, map[string]string) {
	if tree == nil {
		return nil, nil
	}
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return nil, nil
	}
	rel = strings.TrimSpace(rel)
	if rel == "" {
		return node, map[string]string{}
	}
	segs := strings.Split(rel, ".")
	for _, seg := range segs {
		if seg == "" {
			return nil, nil
		}
	}
	return resolveConfigSegments(node, segs)
}

// nodeForConfigPath finds an exact tree node or matches a concrete path
// against the schema template nodes.
func nodeForConfigPath(tree *menu.Tree, path string) *menu.Node {
	if tree == nil {
		return nil
	}
	norm := menu.NormalizeToken(path)
	if n, err := tree.Find(norm); err == nil {
		return n
	}
	branch, rest, ok := strings.Cut(norm, ":")
	if !ok {
		return nil
	}
	node, _ := resolveConfigNode(tree, branch, rest)
	return node
}

// isSensitiveConfigPath reports whether a concrete path names a secret leaf.
func isSensitiveConfigPath(path string) bool {
	p := menu.NormalizeToken(path)
	if strings.HasPrefix(p, "auth:entries.") && (strings.HasSuffix(p, ".key") || strings.HasSuffix(p, ".token")) {
		return true
	}
	if strings.HasPrefix(p, "mcp:servers.") && (strings.HasSuffix(p, ".env") || strings.HasSuffix(p, ".headers") || strings.HasSuffix(p, ".oauth.client-secret")) {
		return true
	}
	if strings.Contains(p, ".headers") || strings.HasSuffix(p, ".client-secret") || strings.HasSuffix(p, ".proxy") || p == "config:http-proxy" {
		return true
	}
	return false
}

// buildConcretePathTree builds a minimal navigation tree for a concrete path
// not present verbatim in the schema (for example auth:entries.openai.key).
func buildConcretePathTree(path string) (*menu.Tree, string, error) {
	norm := menu.NormalizeToken(path)
	branch, rest, ok := strings.Cut(norm, ":")
	if !ok || branch == "" || rest == "" || !isConfigBranch(branch) {
		return nil, "", fmt.Errorf("unknown config path %q (want <branch>:<path>)", path)
	}
	tr := menu.NewTree()
	if _, err := tr.AddBranch(branch, branch, ""); err != nil {
		return nil, "", err
	}
	segs := strings.Split(rest, ".")
	parent := branch
	for i, seg := range segs {
		if strings.TrimSpace(seg) == "" {
			return nil, "", fmt.Errorf("invalid config path %q", path)
		}
		last := i == len(segs)-1
		if last {
			kind := menu.ValueString
			if isSensitiveConfigPath(norm) {
				kind = menu.ValueSecret
			}
			_, err := tr.Add(parent, menu.Node{
				ID: seg, Kind: menu.KindOption, ValueKind: kind,
				Title: seg, Sensitive: kind == menu.ValueSecret,
			})
			if err != nil {
				return nil, "", err
			}
			parent = parent + "." + seg
			continue
		}
		_, err := tr.Add(parent, menu.Node{ID: seg, Kind: menu.KindSection, Title: seg})
		if err != nil {
			return nil, "", err
		}
		if parent == branch {
			parent = branch + ":" + seg
		} else {
			parent = parent + "." + seg
		}
	}
	if err := tr.Validate(); err != nil {
		return nil, "", err
	}
	return tr, norm, nil
}

func (s *session) openConfigMenu(path string, edit bool) (string, error) {
	path = menu.NormalizeToken(path)
	var tree *menu.Tree
	resolved := path
	if path == "" {
		tree = config.BuildMenuTree()
	} else {
		tree = config.BuildMenuTree()
		if _, err := tree.Find(path); err != nil {
			concreteTree, concretePath, cerr := buildConcretePathTree(path)
			if cerr != nil {
				return "", cerr
			}
			tree = concreteTree
			resolved = concretePath
		}
	}
	base := newTUIConfigBase(s)
	src := &tuiConfigSource{base: base, s: s}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "", err
	}
	var view menu.View
	if resolved == "" {
		view = sess.Root()
	} else {
		view, err = sess.Goto(resolved)
		if err != nil {
			return "", err
		}
	}
	st := &configMenuState{tree: tree, source: src, sess: sess, top: resolved}
	s.cfgMenu = st
	if edit {
		view, err = sess.Enter()
		if err != nil {
			return "", err
		}
		if view.Kind == menu.KindOperation {
			view, err = sess.Enter()
			if err != nil {
				return "", err
			}
		}
	}
	st.syncInput(view, true)
	if view.Error != "" {
		return s.configMenuText(view), errors.New(view.Error)
	}
	return s.configMenuText(view), nil
}

// openRedactionPicker opens the interactive scope or preview selector used by
// /redaction policy <ask|mask|send> without a scope and /redaction preview
// without text.
func (s *session) openRedactionPicker(stage, value string) (string, error) {
	tree, path, err := redactionMenuTree(stage)
	if err != nil {
		return "", err
	}
	src := &redactionMenuSource{s: s, stage: stage, value: value}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "", err
	}
	if _, err := sess.Goto(path); err != nil {
		return "", err
	}
	view, err := sess.Enter()
	if err != nil {
		return "", err
	}
	s.closeConfigMenu()
	st := &configMenuState{
		tree:           tree,
		sess:           sess,
		top:            path,
		directEdit:     true,
		redactionFlow:  stage,
		redactionValue: value,
	}
	s.cfgMenu = st
	st.syncInput(view, true)
	if view.Error != "" {
		return s.configMenuText(view), errors.New(view.Error)
	}
	return s.configMenuText(view), nil
}

func (st *configMenuState) syncInput(view menu.View, reset bool) {
	if !reset {
		return
	}
	st.inputEdited = false
	if view.Editing && !view.Sensitive {
		st.input = []rune(view.Input)
		return
	}
	if view.Editing && view.Sensitive {
		st.input = nil
		return
	}
	st.input = nil
}

func (st *configMenuState) syncInputFromView(view menu.View) {
	if view.Editing && !view.Sensitive {
		st.input = []rune(view.Input)
		st.inputEdited = true
	}
}

func (s *session) closeConfigMenu() {
	if s.cfgMenu != nil && s.cfgMenu.source != nil {
		s.cfgMenu.source.authProvider = ""
	}
	s.cfgMenu = nil
}

func (s *session) configMenuView() menu.View {
	if s.cfgMenu == nil || s.cfgMenu.sess == nil {
		return menu.View{}
	}
	return s.cfgMenu.sess.View()
}

func (s *session) configMenuText(view menu.View) string {
	return strings.Join(s.configMenuPanelLines(view, 0, 24), "\n")
}

func configMaskedSecret() string {
	return config.WizardMaskedSecret + " (hidden)"
}

func configMenuClip(line string, cols int) string {
	if cols <= 0 {
		return line
	}
	return markdownTruncatePlain(line, cols)
}

func (s *session) configMenuPanelLines(view menu.View, cols, rows int) []string {
	if cols > 0 && cols < minPopupWidth {
		cols = minPopupWidth
	}
	if rows < minLayoutRows {
		rows = minLayoutRows
	}
	pos := view.Position
	if len(view.Items) > 0 && pos == "" {
		pos = "(1/" + fmt.Sprintf("%d)", len(view.Items))
	}
	prefix := "[config]"
	if s.cfgMenu != nil && strings.TrimSpace(s.cfgMenu.pickHeader) != "" {
		prefix = s.cfgMenu.pickHeader
	}
	header := prefix + " " + strings.Join(view.Breadcrumb, " / ")
	if view.Path != "" && (s.cfgMenu == nil || s.cfgMenu.pickApply == nil) {
		header += " (" + view.Path + ")"
	}
	if pos != "" {
		header += " " + pos
	}
	lines := []string{configMenuClip(header, cols)}
	if view.Description != "" {
		lines = append(lines, configMenuClip("  "+view.Description, cols))
	}
	if view.Error != "" {
		lines = append(lines, configMenuClip("  error: "+view.Error, cols))
	} else if view.Message != "" {
		lines = append(lines, configMenuClip("  "+view.Message, cols))
	}
	if s.cfgMenu != nil && !view.Editing && len(s.cfgMenu.input) > 0 {
		lines = append(lines, configMenuClip("  filter: "+string(s.cfgMenu.input), cols))
	}
	if view.Editing {
		if view.Sensitive || view.ValueKind == menu.ValueSecret {
			lines = append(lines, "  value> "+configMaskedSecret()+" [hidden]")
		} else {
			input := view.Input
			if s.cfgMenu != nil {
				input = string(s.cfgMenu.input)
			}
			lines = append(lines, configMenuClip("  value> "+input, cols))
		}
	}
	maxItems := rows / maxPopupHeightDivisor
	if maxItems < minPopupHeight {
		maxItems = minPopupHeight
	}
	if len(lines) > 0 {
		maxItems -= len(lines)
	}
	if maxItems < 2 {
		maxItems = 2
	}
	selected := view.Selected
	if len(view.Items) > 0 {
		if selected < 0 {
			for i, it := range view.Items {
				if it.Selected || it.Current {
					selected = i
					break
				}
			}
		}
		start := 0
		if selected >= maxItems {
			start = selected - maxItems + 1
		}
		end := start + maxItems
		if end > len(view.Items) {
			end = len(view.Items)
		}
		for i := start; i < end; i++ {
			item := view.Items[i]
			mark := "  "
			if i == selected {
				mark = "→ "
			} else if item.Current {
				mark = "* "
			}
			label := item.Value
			if !view.Editing && s.cfgMenu != nil && view.Path != "" {
				if cur := s.cfgMenu.sess.Current(); cur != nil && cur.Kind == menu.KindBranch {
					label = view.Path + ":" + item.Value
				} else {
					label = view.Path + "." + item.Value
				}
			} else if item.Label != "" && item.Label != item.Value {
				label += " — " + item.Label
			}
			if item.Current {
				label += " (current)"
			}
			if item.Description != "" {
				label += ": " + item.Description
			}
			line := fmt.Sprintf("%s%d) %s", mark, item.Index, label)
			lines = append(lines, configMenuClip(line, cols))
		}
	}
	hint := "TAB/Shift+Tab cycle, Enter open, Esc back"
	if s.cfgMenu != nil && s.cfgMenu.unsetMode && !view.Editing {
		hint = "TAB/Shift+Tab cycle, Enter unset, Esc cancel"
	}
	if view.Editing {
		if len(view.Items) > 0 {
			hint = "TAB/Shift+Tab cycle, Enter apply, Esc cancel"
		} else {
			hint = "Enter apply, Esc cancel"
		}
	}
	lines = append(lines, configMenuClip("  "+hint, cols))
	return lines
}

// cancelMessage returns the transcript message reported when the menu or
// picker is cancelled with Esc or Ctrl+C.
func (st *configMenuState) cancelMessage() string {
	if st != nil && strings.TrimSpace(st.pickCancel) != "" {
		return st.pickCancel
	}
	return "config cancelled"
}

// configMenuKey handles one special key in the interactive config tree. It
// returns text destined for the service transcript when the menu completes,
// reports an error, or cancels.
func (s *session) configMenuKey(key string) string {
	if s.cfgMenu == nil {
		return ""
	}
	st := s.cfgMenu
	key = normalizeKeyName(key)
	view := st.sess.View()
	switch key {
	case "ctrl+c":
		s.closeConfigMenu()
		return st.cancelMessage()
	case "escape":
		if st.directEdit {
			s.closeConfigMenu()
			return st.cancelMessage()
		}
		if !view.Editing && (view.Path == "" || st.sess.Current() == st.tree.Root() || view.Path == st.top) {
			s.closeConfigMenu()
			return st.cancelMessage()
		}
		v := st.sess.Back()
		st.syncInput(v, true)
		return ""
	case "tab":
		v := st.sess.Cycle(true)
		st.syncInputFromView(v)
		return ""
	case "shift+tab", "up":
		v := st.sess.Cycle(false)
		st.syncInputFromView(v)
		return ""
	case "down":
		v := st.sess.Cycle(true)
		st.syncInputFromView(v)
		return ""
	case "backspace", "delete":
		if len(st.input) > 0 {
			st.inputEdited = true
			st.input = st.input[:len(st.input)-1]
			st.sess.Input(string(st.input))
		}
		return ""
	case "enter":
		return s.configMenuEnter()
	}
	if view.Editing && strings.HasPrefix(view.Path, "keys:") && isCapturableSetupKey(key) {
		norm := normalizeKeyName(key)
		if err := validateSetupKeyCombo(norm); err != nil {
			return "error: " + err.Error()
		}
		st.input = []rune(norm)
		st.inputEdited = true
		st.sess.Input(norm)
		return s.configMenuEnter()
	}
	if rs := []rune(key); len(rs) == 1 && rs[0] >= 32 && rs[0] != 127 {
		s.configMenuChar(rs[0])
	}
	return ""
}

// configMenuChar handles a printable character typed while the config menu
// is active (filtering in navigation or editing a value).
func (s *session) configMenuChar(r rune) bool {
	if s.cfgMenu == nil {
		return false
	}
	st := s.cfgMenu
	if view := st.sess.View(); view.Editing && !st.inputEdited && !view.Sensitive {
		st.input = nil
		st.sess.Input("")
	}
	st.inputEdited = true
	st.input = append(st.input, r)
	st.sess.Input(string(st.input))
	return true
}

func (s *session) configMenuEnter() string {
	st := s.cfgMenu
	if st == nil {
		return ""
	}
	view := st.sess.View()
	if st.unsetMode && view.Kind == menu.KindOption {
		return s.configMenuUnset(view.Path)
	}
	if view.Editing {
		return s.configMenuInputValue(st, view)
	}
	if view.Kind == menu.KindOperation {
		v, err := st.sess.Enter()
		if err != nil && v.Error == "" {
			return "error: " + err.Error()
		}
		if v.Error != "" {
			return "error: " + v.Error
		}
		if v.Done {
			return s.configMenuOperationResult(st, v)
		}
		st.syncInput(v, true)
		return ""
	}
	v, err := st.sess.Enter()
	if err != nil && v.Error == "" {
		return "error: " + err.Error()
	}
	if v.Error != "" {
		return "error: " + v.Error
	}
	if st.unsetMode && v.Editing && v.Kind == menu.KindOption {
		return s.configMenuUnset(v.Path)
	}
	if v.Kind == menu.KindOperation && !v.Done {
		v2, err2 := st.sess.Enter()
		if err2 != nil && v2.Error == "" {
			return "error: " + err2.Error()
		}
		if v2.Error != "" {
			return "error: " + v2.Error
		}
		if v2.Done {
			return s.configMenuOperationResult(st, v2)
		}
		v = v2
	}
	if v.Done {
		return s.configMenuOperationResult(st, v)
	}
	st.syncInput(v, true)
	return ""
}

// configMenuUnset applies the unset of the selected leaf and closes the menu.
func (s *session) configMenuUnset(path string) string {
	realPath := path
	var src *tuiConfigSource
	if s.cfgMenu != nil && s.cfgMenu.source != nil {
		realPath = s.cfgMenu.source.mapPath(path)
		src = s.cfgMenu.source
	}
	s.closeConfigMenu()
	return s.configUnsetWith(src, realPath)
}

func (s *session) configMenuInputValue(st *configMenuState, view menu.View) string {
	view, err := st.sess.Submit()
	if err != nil || view.Error != "" {
		msg := view.Error
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return "error: " + msg
	}
	if st.pickApply != nil {
		value := strings.TrimSpace(view.Input)
		if value == "" {
			value = strings.TrimSpace(string(st.input))
		}
		apply := st.pickApply
		s.closeConfigMenu()
		return apply(value)
	}
	if st.redactionFlow != "" {
		chosen := strings.ToLower(strings.TrimSpace(view.Input))
		if chosen == "" {
			chosen = strings.ToLower(strings.TrimSpace(string(st.input)))
		}
		switch st.redactionFlow {
		case "scope":
			value := st.redactionValue
			s.closeConfigMenu()
			return s.configRedactionPolicy([]string{value, chosen})
		case "preview":
			text := strings.TrimSpace(string(st.input))
			if strings.TrimSpace(view.Input) != "" {
				text = strings.TrimSpace(view.Input)
			}
			if text == "" {
				return "error: /redaction preview: text is required"
			}
			s.closeConfigMenu()
			return s.configRedactionOperation([]string{"preview", text})
		}
	}
	realPath := st.source.mapPath(view.Path)
	out := s.configAppliedOutput(realPath, st.source.base)
	s.closeConfigMenu()
	return out
}

func (s *session) configMenuOperationResult(st *configMenuState, view menu.View) string {
	if view.Error != "" {
		return "error: " + view.Error
	}
	path := st.source.mapPath(view.Path)
	if view.Message != "" {
		if shouldReloadAfterAction(path) {
			s.applyAfterConfigAction(path)
		}
	}
	wasWizard := s.wizard || s.energyWizard
	_ = wasWizard
	s.closeConfigMenu()
	return view.Message
}

// handleConfigMenuKey is the raw/fullscreen key hook. It returns true when the
// key was consumed.
func (s *session) handleConfigMenuKey(key string) bool {
	if s.cfgMenu == nil {
		return false
	}
	out := s.configMenuKey(key)
	if out != "" {
		s.sayService(out)
	}
	return true
}

// handleConfigMenuLine processes one input line in line-mode config menu.
func (s *session) handleConfigMenuLine(line string) string {
	if s.cfgMenu == nil {
		return ""
	}
	st := s.cfgMenu
	trimmed := strings.TrimSpace(line)
	lower := strings.ToLower(trimmed)
	if lower == "/quit" || lower == "/exit" {
		s.closeConfigMenu()
		s.exited = true
		return ""
	}
	if lower == "cancel" || lower == "/cancel" {
		s.closeConfigMenu()
		return "config cancelled"
	}
	view := st.sess.View()
	if view.Editing {
		if lower == "esc" || lower == "escape" {
			out := s.configMenuKey("escape")
			if s.cfgMenu != nil {
				if out != "" {
					return out + "\n" + s.configMenuText(s.configMenuView())
				}
				return s.configMenuText(s.configMenuView())
			}
			return out
		}
		if lower == "back" {
			out := s.configMenuKey("escape")
			if s.cfgMenu != nil {
				if out != "" {
					return out + "\n" + s.configMenuText(s.configMenuView())
				}
				return s.configMenuText(s.configMenuView())
			}
			return out
		}
		if lower == "tab" || lower == "next" {
			s.configMenuKey("tab")
			if s.cfgMenu == nil {
				return ""
			}
			return s.configMenuText(s.configMenuView())
		}
		if lower == "shift+tab" || lower == "prev" || lower == "previous" {
			s.configMenuKey("shift+tab")
			if s.cfgMenu == nil {
				return ""
			}
			return s.configMenuText(s.configMenuView())
		}
		if lower == "" || lower == "enter" {
			out := s.configMenuEnter()
			if s.cfgMenu != nil {
				if out != "" {
					return out + "\n" + s.configMenuText(s.configMenuView())
				}
				return s.configMenuText(s.configMenuView())
			}
			return out
		}
		if trimmed != "" {
			st.input = []rune(trimmed)
			st.inputEdited = true
			st.sess.Input(trimmed)
		}
		out := s.configMenuEnter()
		if s.cfgMenu != nil {
			if out != "" {
				return out + "\n" + s.configMenuText(s.configMenuView())
			}
			return s.configMenuText(s.configMenuView())
		}
		return out
	}
	if lower == "" || lower == "enter" {
		if out := s.configMenuKey("enter"); out != "" {
			if s.cfgMenu == nil {
				return out
			}
			return out + s.configMenuText(s.configMenuView())
		}
	} else if lower == "tab" || lower == "next" {
		s.configMenuKey("tab")
	} else if lower == "shift+tab" || lower == "prev" || lower == "previous" {
		s.configMenuKey("shift+tab")
	} else if lower == "esc" || lower == "escape" || lower == "back" {
		out := s.configMenuKey("escape")
		if s.cfgMenu == nil {
			return out
		}
		if out != "" {
			return out + "\n" + s.configMenuText(s.configMenuView())
		}
	} else {
		items := view.Items
		idx := -1
		if n := atoiPositive(trimmed); n >= 1 && n <= len(items) {
			idx = n - 1
		}
		if idx < 0 {
			var prefixMatches []int
			for i, it := range items {
				if strings.EqualFold(it.Value, trimmed) || strings.EqualFold(it.Label, trimmed) {
					idx = i
					break
				}
				hay := strings.ToLower(it.Value + " " + it.Label + " " + it.Description)
				if strings.HasPrefix(hay, lower) {
					prefixMatches = append(prefixMatches, i)
				}
			}
			if idx < 0 && len(prefixMatches) == 1 {
				idx = prefixMatches[0]
			}
			if idx < 0 && len(items) > 0 {
				var subMatches []int
				for i, it := range items {
					hay := strings.ToLower(it.Value + " " + it.Label + " " + it.Description)
					if strings.Contains(hay, lower) {
						subMatches = append(subMatches, i)
					}
				}
				if len(subMatches) == 1 {
					idx = subMatches[0]
				}
			}
		}
		if idx >= 0 && idx < len(items) {
			item := items[idx]
			var childPath string
			if view.Path == "" {
				childPath = item.Value
			} else if st.sess.Current() != nil && st.sess.Current().Kind == menu.KindBranch {
				childPath = view.Path + ":" + item.Value
			} else {
				childPath = view.Path + "." + item.Value
			}
			node := nodeForConfigPath(st.tree, childPath)
			if _, err := st.sess.Goto(childPath); err == nil {
				if node != nil && (node.Kind == menu.KindOption || node.Kind == menu.KindOperation) {
					if out := s.configMenuKey("enter"); out != "" {
						if s.cfgMenu == nil {
							return out
						}
						return out + s.configMenuText(s.configMenuView())
					}
				}
				if s.cfgMenu == nil {
					return ""
				}
				return s.configMenuText(s.configMenuView())
			}
		}
		if view.Path != "" {
			childPath := view.Path
			if st.sess.Current() != nil && st.sess.Current().Kind == menu.KindBranch {
				childPath += ":" + trimmed
			} else {
				childPath += "." + trimmed
			}
			if _, err := st.sess.Goto(childPath); err == nil {
				node := nodeForConfigPath(st.tree, childPath)
				if node != nil && (node.Kind == menu.KindOption || node.Kind == menu.KindOperation) {
					if out := s.configMenuKey("enter"); out != "" {
						if s.cfgMenu == nil {
							return out
						}
						return out + s.configMenuText(s.configMenuView())
					}
				}
				if s.cfgMenu == nil {
					return ""
				}
				return s.configMenuText(s.configMenuView())
			}
		}
		st.input = []rune(trimmed)
		st.sess.Input(trimmed)
	}
	if s.cfgMenu == nil {
		return ""
	}
	return s.configMenuText(s.configMenuView())
}

func atoiPositive(s string) int {
	if s == "" {
		return 0
	}
	n := 0
	for _, r := range s {
		if r < '0' || r > '9' {
			return 0
		}
		n = n*10 + int(r-'0')
	}
	return n
}

// handleConfigCommand implements the /config command (config.yaml) with the
// per-file grammar of ADR-0034.
func (s *session) handleConfigCommand(args []string) string {
	return s.handleFileCommand(config.BranchConfig, args)
}

// redactionRetiredHints maps removed /redaction marker spellings to the
// config.yaml path that replaces them (D-130 5.2, ADR-0034).
var redactionRetiredHints = map[string]string{
	"markers": "/config redaction.markers.* (for example /config redaction.markers.prefix)",
	"style":   "/config redaction.style",
}

// handleRedactionFileCommand implements /redaction for redaction.yaml: bare
// /redaction opens the workspace policy tree (W-REQ-02), a path
// projects.<workspace>.policy reads/writes/unsets a stored workspace policy
// and status|policy|reset|preview run the policy operations (D-130 5.2).
func (s *session) handleRedactionFileCommand(args []string) string {
	if len(args) == 0 {
		s.closeConfigMenu()
		out, err := s.openRedactionMenu()
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	first := strings.ToLower(strings.TrimSpace(args[0]))
	if hint, ok := redactionRetiredHints[first]; ok {
		return fmt.Sprintf("error: /redaction %s: command removed; use: %s", args[0], hint)
	}
	switch first {
	case "status", "policy", "reset", "preview":
		return s.configRedactionOperation(args)
	case "templates":
		if len(args) > 1 && strings.EqualFold(args[1], "write") {
			force := len(args) > 2 && strings.EqualFold(args[2], "force")
			path := config.RedactionTemplatesPath(s.cfg.EffectiveAgentDir())
			if !force {
				if _, err := os.Lstat(path); err == nil {
					return fmt.Sprintf("error: %s already exists (use /redaction templates write force)", path)
				}
			}
			if err := detect.WriteEmbeddedYAML(path); err != nil {
				return "error: " + err.Error()
			}
			return "redaction templates written: " + path
		}
		out := detect.EmbeddedYAML()
		if out == "" {
			return "error: embedded template library is unavailable"
		}
		return out
	case "unset":
		if len(args) < 2 {
			return "error: usage: /redaction unset <path>"
		}
		rel, _ := s.normalizeRedactionPath(args[1:])
		if rel == "" {
			return fmt.Sprintf("error: unknown operation or path %q (operations: status, policy, reset, preview; path: projects.<workspace>.policy)", args[1])
		}
		return s.configUnset(config.BranchRedaction + ":" + rel)
	case "get", "set":
		return fmt.Sprintf("error: /redaction %s: the %s verb is not supported (ADR-0034); use /redaction <path> [<value>] (reset: /redaction unset <path>); operations: status, policy, reset, preview",
			args[0], first)
	}
	rel, rest := s.normalizeRedactionPath(args)
	if rel == "" {
		return fmt.Sprintf("error: unknown operation or path %q (operations: status, policy, reset, preview; path: projects.<workspace>.policy)", args[0])
	}
	path := config.BranchRedaction + ":" + rel
	if len(rest) == 0 {
		return s.configGet(path)
	}
	return s.configSetDirect(path, strings.Join(rest, " "))
}

// redactionTree returns the redaction.yaml menu tree of the live session:
// stored workspaces plus the current workspace.
func (s *session) redactionTree() *menu.Tree {
	return config.BuildRedactionMenuTree(s.agentDir(), s.opts.WorkDir)
}

// normalizeRedactionPath maps a dotted or space-separated redaction.yaml path
// (projects.<workspace>.policy) to the canonical branch-relative path and
// returns the remaining value arguments.
func (s *session) normalizeRedactionPath(args []string) (string, []string) {
	tree := s.redactionTree()
	src := s.configSource()
	for n := len(args); n >= 1; n-- {
		candidate := strings.TrimSpace(strings.Join(args[:n], "."))
		if candidate == "" {
			continue
		}
		node, _ := resolveConfigNode(tree, config.BranchRedaction, candidate)
		if node == nil || node.Kind != menu.KindOption {
			if !redactionPathShape(candidate) {
				continue
			}
		}
		if _, err := src.base.Get(config.BranchRedaction + ":" + candidate); err != nil {
			continue
		}
		return candidate, args[n:]
	}
	return "", args
}

// redactionPathShape reports whether candidate has the redaction.yaml leaf
// shape projects.<workspace>.policy (workspaces outside the tree are still
// addressable, like in the CLI).
func redactionPathShape(candidate string) bool {
	if !strings.HasPrefix(candidate, "projects.") || !strings.HasSuffix(candidate, ".policy") {
		return false
	}
	ws := strings.TrimSuffix(strings.TrimPrefix(candidate, "projects."), ".policy")
	return strings.TrimSpace(ws) != ""
}

// openRedactionMenu opens the interactive redaction.yaml tree (W-REQ-02).
func (s *session) openRedactionMenu() (string, error) {
	tree := s.redactionTree()
	base := newTUIConfigBase(s)
	src := &tuiConfigSource{base: base, s: s}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "", err
	}
	view, err := sess.Goto(config.BranchRedaction)
	if err != nil {
		return "", err
	}
	st := &configMenuState{tree: tree, source: src, sess: sess, top: config.BranchRedaction}
	s.cfgMenu = st
	st.syncInput(view, true)
	if view.Error != "" {
		return s.configMenuText(view), errors.New(view.Error)
	}
	return s.configMenuText(view), nil
}

// handleFileCommand implements the per-file slash commands (ADR-0034):
//
//	/<cmd>                     open the tree of the state file
//	/<cmd> <path>              print the value
//	/<cmd> <path> <value>      set the value
//	/<cmd> unset <path>        reset the value
//	/<cmd> <operation> [args]  run a command operation
func (s *session) handleFileCommand(branch string, args []string) string {
	name := branch
	if branch == config.BranchRedaction {
		return s.handleRedactionFileCommand(args)
	}
	args, target, terr := extractConfigFileTarget(branch, args)
	if terr != nil {
		return fmt.Sprintf("error: /%s: %v", name, terr)
	}
	if targetPath := s.configTargetPath(target); targetPath != "" {
		prev := s.configFilePath
		s.configFilePath = targetPath
		defer func() { s.configFilePath = prev }()
	}
	if len(args) == 0 {
		s.closeConfigMenu()
		if branch == config.BranchKeys {
			kb, created, err := s.ensureKeybindingsFile()
			if err != nil {
				return "error: " + err.Error()
			}
			if kb != nil {
				s.bindings = kb
			}
			out, oerr := s.openConfigMenu(branch, false)
			if oerr != nil {
				return "error: " + oerr.Error()
			}
			if created {
				return "keybindings created: " + kb.Path + "\n\n" + out
			}
			return out
		}
		out, err := s.openConfigMenu(branch, false)
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	first := strings.ToLower(strings.TrimSpace(args[0]))
	if first == "unset" {
		if len(args) < 2 {
			if branch == config.BranchConfig {
				return s.openUnsetMenu()
			}
			return "error: usage: /" + name + " unset <path>"
		}
		return s.configUnset(branch + ":" + strings.Join(args[1:], "."))
	}
	if branch == config.BranchConfig && (isConfigBranch(first) ||
		(first == "redaction" && !configSegmentPathResolvable(config.BuildMenuTree(), config.BranchConfig, args))) {
		return s.handleRetiredBranchCommand(first)
	}
	if branch == config.BranchModels && modelsAppletOperations[first] {
		// /models provider|model are CLI applet sub-operations without a
		// menu tree node (W-TREE-TUI, D-130 5.5).
		out, err := s.runTUIConfigAction(s.configSource(), branch+":"+first, args[1:])
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	if branch == config.BranchConfig {
		switch first {
		case "show":
			if len(args) == 1 {
				return s.configShow("")
			}
			return s.configShow(args[1])
		case "validate":
			return s.configActionDirect("config:validate", args[1:])
		case "reload":
			return s.configActionDirect("config:reload", args[1:])
		}
	}
	if branch == config.BranchKeys && strings.HasPrefix(first, "-") {
		return s.configKeysOperation(args)
	}
	if op, ok := s.fileOperationNode(branch, first); ok {
		if branch == config.BranchKeys {
			return s.configKeysOperation(args)
		}
		if branch == config.BranchAuth && (first == "set" || first == "login") {
			if len(args) == 1 {
				return s.openAuthProviderPicker(first)
			}
			return s.startAuthHiddenInput(args[1:])
		}
		if len(args) == 1 {
			if out, handled := s.openOperationPicker(branch, first); handled {
				return out
			}
		}
		return s.configActionDirect(op, args[1:])
	}
	if first == "get" || first == "set" {
		return fmt.Sprintf("error: /%s %s: the %s verb is not supported (ADR-0034); use /%s <path> [<value>] (reset: /%s unset <path>)",
			name, first, first, name, name)
	}
	relPath, rest := s.normalizeFileCommandPath(branch, args)
	path := branch + ":" + relPath
	if len(rest) == 0 {
		return s.configGet(path)
	}
	return s.configSetDirect(path, strings.Join(rest, " "))
}

// configSegmentPathResolvable reports whether a space-separated segment
// spelling names a concrete path in the branch schema (for example
// "redaction markers prefix" -> "redaction.markers.prefix").
func configSegmentPathResolvable(tree *menu.Tree, branch string, args []string) bool {
	for n := len(args); n >= 2; n-- {
		candidate := strings.Join(args[:n], ".")
		if node, _ := resolveConfigNode(tree, branch, candidate); node != nil {
			return true
		}
	}
	return false
}

// normalizeFileCommandPath maps the canonical dotted path or a space-separated
// segment path to the concrete branch-relative path accepted by MenuSource,
// preserving the remaining arguments as the value.
func (s *session) normalizeFileCommandPath(branch string, args []string) (string, []string) {
	if len(args) == 0 {
		return "", nil
	}
	tree := config.BuildMenuTree()
	src := s.configSource()
	resolve := func(leafOnly bool) (string, []string, bool) {
		for n := len(args); n >= 1; n-- {
			candidate := strings.TrimSpace(strings.Join(args[:n], "."))
			if candidate == "" {
				continue
			}
			node, _ := resolveConfigNode(tree, branch, candidate)
			if node == nil || (leafOnly && node.Kind != menu.KindOption) {
				continue
			}
			if _, err := src.base.Get(branch + ":" + candidate); err != nil {
				continue
			}
			return candidate, args[n:], true
		}
		return "", nil, false
	}
	if candidate, rest, ok := resolve(true); ok {
		return candidate, rest
	}
	if candidate, rest, ok := resolve(false); ok {
		return candidate, rest
	}
	return strings.TrimSpace(args[0]), args[1:]
}

// fileOperationNode reports whether the token names an operation node of the
// branch tree.
func (s *session) fileOperationNode(branch, token string) (string, bool) {
	path := branch + ":" + token
	tree := config.BuildMenuTree()
	node, err := tree.Find(path)
	if err != nil || node == nil || node.Kind != menu.KindOperation {
		return "", false
	}
	return path, true
}

// handleRetiredBranchCommand reports the removed `/config <branch>` spelling
// with the canonical top-level command hint.
func (s *session) handleRetiredBranchCommand(branch string) string {
	return fmt.Sprintf("error: /config %s: the config branch was removed (ADR-0034); use /%s", branch, branch)
}

func (s *session) configSource() *tuiConfigSource {
	base := newTUIConfigBase(s)
	return &tuiConfigSource{base: base, s: s}
}

func (s *session) configGet(rawPath string) string {
	path := menu.NormalizeToken(rawPath)
	if path == "" {
		return "error: empty config path"
	}
	src := s.configSource()
	if isSensitiveConfigPath(path) {
		if _, err := src.base.Get(path); err != nil {
			return "error: " + err.Error()
		}
		return path + "=" + configMaskedSecret()
	}
	val, err := src.base.Get(path)
	if err != nil {
		return "error: " + err.Error()
	}
	return path + "=" + val
}

func (s *session) configSetDirect(rawPath, value string) string {
	path := menu.NormalizeToken(rawPath)
	if path == "" {
		return "error: empty config path"
	}
	src := s.configSource()
	if err := src.Set(path, value); err != nil {
		return "error: " + err.Error()
	}
	return s.configAppliedOutput(path, src.base)
}

func (s *session) configUnset(rawPath string) string {
	return s.configUnsetWith(nil, rawPath)
}

// configUnsetWith resets a leaf through src (the source bound to the
// addressed file) and reports the canonical path.
func (s *session) configUnsetWith(src *tuiConfigSource, rawPath string) string {
	path := menu.NormalizeToken(rawPath)
	if path == "" {
		return "error: empty config path"
	}
	if src == nil {
		src = s.configSource()
	}
	if err := src.Unset(path); err != nil {
		return "error: " + err.Error()
	}
	return "unset: " + path
}

func (s *session) configActionDirect(path string, args []string) string {
	src := s.configSource()
	out, err := src.RunActionArgs(path, args)
	if err != nil {
		return "error: " + err.Error()
	}
	if strings.HasPrefix(out, "error: ") {
		return out
	}
	return out
}

func (s *session) configShow(target string) string {
	src := s.configSource()
	base := src.base
	target = strings.TrimSpace(target)
	if target == "" {
		out, err := base.RunAction("config:show")
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	// File names map to branches.
	for branch, file := range config.BranchFiles {
		if strings.EqualFold(target, file) {
			return s.configShowBranch(base, branch)
		}
	}
	norm := menu.NormalizeToken(target)
	if isConfigBranch(strings.ToLower(norm)) {
		return s.configShowBranch(base, strings.ToLower(norm))
	}
	tree := config.BuildMenuTree()
	if node := nodeForConfigPath(tree, norm); node != nil {
		if node.Kind == menu.KindBranch || node.Kind == menu.KindSection {
			return s.configNodeShow(base, node)
		}
		if node.Kind == menu.KindOperation {
			return fmt.Sprintf("%s: %s", node.Path, node.Description)
		}
	}
	if isSensitiveConfigPath(norm) {
		if _, err := base.Get(norm); err != nil {
			return "error: " + err.Error()
		}
		return norm + "=" + configMaskedSecret()
	}
	val, err := base.Get(norm)
	if err != nil {
		return "error: " + err.Error()
	}
	return norm + "=" + val
}

func (s *session) configShowBranch(base *config.MenuSource, branch string) string {
	if branch == config.BranchConfig {
		out, err := base.RunAction("config:show")
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	op := branch + ":list"
	if branch == config.BranchAuth {
		op = branch + ":status"
	}
	out, err := base.RunAction(op)
	if err != nil {
		return "error: " + err.Error()
	}
	return out
}

func (s *session) configBranchShow(base *config.MenuSource, branch string) string {
	tree := config.BuildMenuTree()
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return "error: unknown config branch " + branch
	}
	return s.configNodeShow(base, node)
}

func (s *session) configNodeShow(base *config.MenuSource, node *menu.Node) string {
	var lines []string
	file, _ := config.BranchFile(strings.Split(node.Path, ":")[0])
	if file != "" {
		lines = append(lines, fmt.Sprintf("%s (%s):", node.Path, file))
	}
	var walk func(n *menu.Node)
	walk = func(n *menu.Node) {
		for _, child := range n.Children {
			switch child.Kind {
			case menu.KindOption:
				if child.Sensitive || child.ValueKind == menu.ValueSecret || isSensitiveConfigPath(child.Path) {
					lines = append(lines, child.Path+"="+configMaskedSecret())
					continue
				}
				if val, err := base.Get(child.Path); err == nil {
					lines = append(lines, child.Path+"="+val)
				}
			case menu.KindOperation:
				lines = append(lines, fmt.Sprintf("%s (operation): %s", child.Path, child.Description))
			default:
				walk(child)
			}
		}
	}
	walk(node)
	if len(lines) == 0 {
		return "error: no settings under " + node.Path
	}
	return strings.Join(lines, "\n")
}

func shouldReloadAfterAction(path string) bool {
	path = menu.NormalizeToken(path)
	switch path {
	case "config:show", "config:validate",
		"models:list", "keys:list",
		"mcp:list", "permissions:list",
		"trust:list", "trust:status",
		"auth:status", "auth:check", "auth:print-api-key", "auth:print-bearer-token",
		"models:energy":
		return false
	}
	switch {
	case strings.HasPrefix(path, "config:"), strings.HasPrefix(path, "models:"),
		strings.HasPrefix(path, "keys:"):
		return !strings.HasSuffix(path, ":list") && !strings.HasSuffix(path, ":show") && !strings.HasSuffix(path, ":validate") && !strings.HasSuffix(path, ":status")
	}
	return false
}

func (s *session) applyAfterConfigAction(path string) {
	path = menu.NormalizeToken(path)
	switch {
	case strings.HasPrefix(path, "keys:"):
		s.bindings = LoadKeybindings(keybindingsPath())
	case strings.HasPrefix(path, "config:"), strings.HasPrefix(path, "models:"):
		if path == "config:reload" {
			_ = s.reloadConfig()
		} else {
			s.refreshConfigFromDisk(path)
		}
	}
}

func (s *session) afterConfigMutation(path, value string) {
	path = menu.NormalizeToken(path)
	switch {
	case strings.HasPrefix(path, "config:"), strings.HasPrefix(path, "models:"):
		s.refreshConfigFromDisk(path)
	case strings.HasPrefix(path, "keys:"):
		s.bindings = LoadKeybindings(keybindingsPath())
	}
}

func (s *session) configAppliedOutput(realPath string, base *config.MenuSource) string {
	path := menu.NormalizeToken(realPath)
	tree := config.BuildMenuTree()
	node := nodeForConfigPath(tree, path)
	sensitive := isSensitiveConfigPath(path) || node != nil && (node.Sensitive || node.ValueKind == menu.ValueSecret)
	value := ""
	if !sensitive && base != nil {
		if v, err := base.Get(path); err == nil {
			value = v
		}
	}
	display := value
	if sensitive {
		display = configMaskedSecret()
	} else if display == "" {
		display = "(empty)"
	}
	out := "applied: " + path + "=" + display
	var warning string
	switch {
	case path == "config:permission-mode" && (value == "full-access" || value == "all"):
		warning = "warning: full-access granted (all approvals and guardrails bypassed)"
	case path == "config:redaction.policy" && strings.EqualFold(value, "send"):
		warning = "warning: redaction policy send; sensitive data may be sent to the LLM provider without prompting"
	case path == "config:redaction.markers.prefix" && (value == "#" || value == "#["):
		warning = "warning: prefix conflicts with Rust attributes (#[...]); escape literal markers with \\\\"
	}
	if node != nil && node.RestartRequired && !node.Live {
		out += " (next start)"
	}
	if warning != "" {
		out = warning + "\n" + out
	}
	return out
}

func (s *session) startAuthHiddenInput(args []string) string {
	var provider string
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if strings.HasPrefix(a, "--provider=") {
			provider = strings.TrimPrefix(a, "--provider=")
			continue
		}
		if a == "--provider" {
			if i+1 < len(args) {
				i++
				provider = args[i]
			}
			continue
		}
		if strings.HasPrefix(a, "-") || strings.HasPrefix(a, "--") {
			return "error: auth secret input is hidden; use /auth set <provider>"
		}
		if provider == "" {
			provider = a
			continue
		}
		return "error: auth secret input is hidden; use /auth set <provider>"
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return "error: usage: /auth set <provider> [--type api_key|oauth]"
	}
	field := "key"
	for i := 0; i < len(args); i++ {
		a := strings.TrimSpace(args[i])
		if a == "--type" && i+1 < len(args) {
			if strings.EqualFold(args[i+1], "oauth") {
				field = "token"
			}
		}
		if strings.HasPrefix(a, "--type=") && strings.EqualFold(strings.TrimPrefix(a, "--type="), "oauth") {
			field = "token"
		}
	}
	templatePath := "auth:entries.<provider>." + field
	tree := config.BuildMenuTree()
	base := newTUIConfigBase(s)
	src := &tuiConfigSource{base: base, s: s, authProvider: provider}
	sess, err := menu.NewSession(tree, src)
	if err != nil {
		return "error: " + err.Error()
	}
	if _, err := sess.Goto(templatePath); err != nil {
		return "error: " + err.Error()
	}
	view, err := sess.Enter()
	if err != nil {
		return "error: " + err.Error()
	}
	st := &configMenuState{tree: tree, source: src, sess: sess}
	s.cfgMenu = st
	st.syncInput(view, true)
	return s.configMenuText(view)
}

// configRedactionOperation implements /redaction status|policy|reset|preview
// using the live session configuration and redaction engine.
func (s *session) configRedactionOperation(args []string) string {
	if len(args) == 0 {
		return "error: usage: /redaction <status|policy|reset|preview> [args]"
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		cfg := s.cfg
		markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
		style := strings.ToLower(strings.TrimSpace(cfg.Redaction.Style))
		if style != "placeholder" {
			style = "surrogate"
		}
		effective, effectiveSource := config.EffectiveRedactionPolicySource(cfg, s.agentDir(), s.opts.WorkDir)
		if s.redaction != nil && s.redaction.SessionPolicy() != "" {
			effective = string(s.redaction.SessionPolicy())
			effectiveSource = "session"
		}
		lines := []string{
			"redaction: " + enabledWord(true),
			"policy: " + cfg.Redaction.EffectivePolicy(),
			"effective-policy: " + effective,
			"effective-source: " + effectiveSource,
			"entities: " + strings.Join(cfg.Redaction.Entities, ","),
			fmt.Sprintf("allowlist: %d", len(cfg.Redaction.Allowlist)),
			fmt.Sprintf("tags: %d", len(cfg.Redaction.Tags)),
			"style: " + style,
			"surrogate-guard: " + redact.NormalizeSurrogateGuard(cfg.Redaction.SurrogateGuard),
			fmt.Sprintf("markers: %s prefix=%q close=%q escape=%q",
				enabledWord(markersEnabled), prefix, closeSeq, escape),
		}
		if proj, err := config.ProjectRedactionPolicy(s.agentDir(), s.opts.WorkDir); err == nil && proj != "" {
			lines = append(lines, "project-policy: "+proj)
		}
		if s.redaction != nil {
			if sp := string(s.redaction.SessionPolicy()); sp != "" {
				lines = append(lines, "session-policy: "+sp)
			}
		}
		return strings.Join(lines, "\n")
	case "policy":
		return s.configRedactionPolicy(args[1:])
	case "reset":
		return s.configRedactionReset(args[1:])
	case "preview":
		text := ""
		if len(args) >= 2 {
			text = strings.Join(args[1:], " ")
		}
		if strings.TrimSpace(text) == "" {
			out, err := s.openRedactionPicker("preview", "")
			if err != nil {
				return "error: " + err.Error()
			}
			return out
		}
		if s.redaction == nil {
			return text
		}
		if s.cfg.Redaction.EffectivePolicy() == config.RedactionPolicySend {
			return s.redaction.MaskExplicitForProvider(text)
		}
		return s.redaction.MaskForProvider(text)
	case "on", "off", "markers", "style":
		return fmt.Sprintf("error: /redaction %s: unknown operation; use /redaction status|policy|reset|preview", sub)
	default:
		return fmt.Sprintf("error: unknown redaction operation %q (operations: status, policy, reset, preview)", args[0])
	}
}

// configRedactionPolicy implements /redaction policy [<ask|mask|send> [<scope>]].
// Without arguments it prints the effective policy; a value without a scope
// opens the interactive scope picker; an explicit scope applies immediately.
func (s *session) configRedactionPolicy(args []string) string {
	const usage = "use: /redaction policy [ask|mask|send] [session|project|global]"
	cfg := s.cfg
	effective, effectiveSource := config.EffectiveRedactionPolicySource(cfg, s.agentDir(), s.opts.WorkDir)
	if s.redaction != nil && s.redaction.SessionPolicy() != "" {
		effective = string(s.redaction.SessionPolicy())
		effectiveSource = "session"
	}
	show := func(prefix string) string {
		lines := []string{
			prefix + "policy: " + cfg.Redaction.EffectivePolicy(),
			prefix + "effective-policy: " + effective,
			prefix + "effective-source: " + effectiveSource,
		}
		if proj, err := config.ProjectRedactionPolicy(s.agentDir(), s.opts.WorkDir); err == nil && proj != "" {
			lines = append(lines, prefix+"project-policy: "+proj)
		}
		if s.redaction != nil {
			if sp := string(s.redaction.SessionPolicy()); sp != "" {
				lines = append(lines, prefix+"session-policy: "+sp)
			}
		}
		return strings.Join(lines, "\n")
	}
	if len(args) == 0 {
		return show("")
	}
	first := strings.ToLower(strings.TrimSpace(args[0]))
	switch first {
	case "get", "set", "show":
		return fmt.Sprintf("error: /redaction policy %s: the %s verb is not supported (ADR-0034); %s", args[0], first, usage)
	}
	value := first
	switch value {
	case "ask", "mask", "send":
	default:
		return fmt.Sprintf("error: invalid redaction policy %q (ask|mask|send); %s", args[0], usage)
	}
	if len(args) == 1 {
		out, err := s.openRedactionPicker("scope", value)
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	scope := strings.ToLower(strings.TrimSpace(args[1]))
	switch scope {
	case "session":
		if s.redaction != nil {
			if value == "ask" {
				s.redaction.SetSessionPolicy("")
			} else {
				s.redaction.SetSessionPolicy(redact.Policy(value))
			}
		}
	case "project":
		if err := config.SetProjectRedactionPolicy(s.agentDir(), s.opts.WorkDir, value); err != nil {
			return "error: " + err.Error()
		}
		if s.redaction != nil {
			s.redaction.SetOptions(redactionOptionsForWorkspace(cfg, s.opts.WorkDir))
		}
	case "global", "user":
		svc := config.NewService(config.DefaultDir())
		newCfg, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Policy = value
			return nil
		})
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = newCfg
		if s.redaction != nil {
			s.applyRedactionOptions(newCfg)
		}
	default:
		return fmt.Sprintf("error: invalid redaction policy scope %q (session|project|global)", scope)
	}
	return fmt.Sprintf("redaction policy %s set (%s)", value, scope)
}

func (s *session) configRedactionReset(args []string) string {
	scope := "all"
	if len(args) > 0 && strings.TrimSpace(args[0]) != "" {
		scope = strings.ToLower(strings.TrimSpace(args[0]))
	}
	switch scope {
	case "all", "session", "project", "global", "user":
	default:
		return fmt.Sprintf("error: invalid redaction reset scope %q (session|project|global|all)", scope)
	}
	if (scope == "all" || scope == "session") && s.redaction != nil {
		s.redaction.SetSessionPolicy("")
	}
	if scope == "all" || scope == "project" {
		if err := config.ResetProjectRedactionPolicy(s.agentDir(), s.opts.WorkDir); err != nil {
			return "error: " + err.Error()
		}
	}
	if scope == "all" || scope == "global" || scope == "user" {
		svc := config.NewService(config.DefaultDir())
		newCfg, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Policy = ""
			return nil
		})
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = newCfg
	}
	if s.redaction != nil {
		s.applyRedactionOptions(s.cfg)
	}
	return "redaction policy reset: " + scope
}

func (s *session) configKeysOperation(args []string) string {
	if len(args) == 0 {
		return "error: usage: /keys [list|reset|--defaults|<action> [<keys|default|disable>]]"
	}
	first := strings.TrimSpace(args[0])
	lower := strings.ToLower(first)
	if first == "--defaults" {
		if len(args) > 1 {
			return "error: usage: /keys --defaults"
		}
		return s.setupKeysDefaults()
	}
	if lower == "list" || lower == "reset" {
		return s.configActionDirect("keys:"+lower, args[1:])
	}
	if !isKnownAction(first) {
		return fmt.Sprintf("error: unknown keybinding action or operation %q (use /keys to browse; actions: %s)", first, strings.Join(keyActions, ", "))
	}
	if len(args) == 1 {
		s.closeConfigMenu()
		kb, _, err := s.ensureKeybindingsFile()
		if err != nil {
			return "error: " + err.Error()
		}
		if kb != nil {
			s.bindings = kb
		}
		out, oerr := s.openConfigMenu("keys:"+first, true)
		if oerr != nil {
			return "error: " + oerr.Error()
		}
		return out
	}
	value := strings.Join(args[1:], " ")
	src := s.configSource()
	if err := src.Set("keys:"+first, value); err != nil {
		return "error: " + err.Error()
	}
	return s.configAppliedOutput("keys:"+first, src.base)
}

// mcpAppletOperations lists the mcp.yaml operations implemented by the CLI
// applet and shared with the TUI through Options.AppletOperation so the tree
// and the command behave identically (W-REQ-13, D-130 5.5).
var mcpAppletOperations = map[string]bool{
	"enable": true, "disable": true, "expose": true, "probe": true,
	"call": true, "login": true, "logout": true,
}

// modelsAppletOperations lists the models.yaml sub-operations implemented by
// the CLI applet (W-TREE-TUI `/models`) and routed through
// Options.AppletOperation so both surfaces behave identically (W-REQ-13,
// D-130 5.5).
var modelsAppletOperations = map[string]bool{
	"provider": true, "model": true,
}

// withAddressedPathFlag appends --path for the file addressed by the current
// command (W-REQ-15) so CLI applet operations act on the same file as the
// tree.
func (s *session) withAddressedPathFlag(src *tuiConfigSource, args []string) []string {
	if svc := src.base.Service(); svc != nil && strings.TrimSpace(svc.Path) != "" {
		return append(append([]string(nil), args...), "--path="+svc.Path)
	}
	return args
}

// runAppletOperation runs one per-file command operation through the shared
// CLI applet hook; without a hook the operation fails closed.
func (s *session) runAppletOperation(command, op string, args []string) (string, error) {
	if s == nil || s.opts.AppletOperation == nil {
		return "", fmt.Errorf("%s %s: operation is not available in this session", command, op)
	}
	return s.opts.AppletOperation(command, op, args)
}

// runTUIRedactionOperation routes redaction tree operations to the live
// session redaction flow (scope picker and preview input).
func (s *session) runTUIRedactionOperation(op string, args []string) (string, error) {
	switch op {
	case "status", "policy", "reset", "preview":
		out := s.configRedactionOperation(append([]string{op}, args...))
		if strings.HasPrefix(out, "error: ") {
			return "", errors.New(strings.TrimPrefix(out, "error: "))
		}
		return out, nil
	default:
		return "", fmt.Errorf("unknown redaction operation %q (operations: status, policy, reset, preview)", op)
	}
}

// runTUIConfigAction executes a tree operation through MenuSource with TUI
// hooks for the unified models/keys flows.
func (s *session) runTUIConfigAction(src *tuiConfigSource, path string, args []string) (string, error) {
	norm := menu.NormalizeToken(path)
	branch, rest, ok := strings.Cut(norm, ":")
	if !ok {
		return "", fmt.Errorf("config: invalid menu path %q", path)
	}
	switch {
	case branch == config.BranchConfig && rest == "reload":
		if _, err := src.base.RunActionArgs(norm, args); err != nil {
			return "", err
		}
		return s.reloadConfig(), nil
	case branch == config.BranchModels:
		if modelsAppletOperations[rest] {
			// The CLI applet sub-operations address the same file as the
			// tree (W-TREE-TUI, W-REQ-15).
			return s.runAppletOperation("models", rest, s.withAddressedPathFlag(src, args))
		}
		switch rest {
		case "add", "edit":
			if len(args) == 0 {
				s.startWizardForRef("")
				return "", nil
			}
			out, err := src.base.RunActionArgs(norm, args)
			if err != nil {
				return "", err
			}
			s.applyAfterConfigAction(norm)
			return out, nil
		case "calibrate":
			out := s.runModelsCalibrateBranch(args)
			if strings.HasPrefix(out, "error: ") {
				return "", errors.New(strings.TrimPrefix(out, "error: "))
			}
			return out, nil
		case "energy":
			out := s.runModelsEnergyBranch(src.base, args)
			if strings.HasPrefix(out, "error: ") {
				return "", errors.New(strings.TrimPrefix(out, "error: "))
			}
			return out, nil
		}
		out, err := src.base.RunActionArgs(norm, args)
		if err != nil {
			return "", err
		}
		if shouldReloadAfterAction(norm) {
			s.applyAfterConfigAction(norm)
		}
		return out, nil
	case branch == config.BranchKeys:
		out, err := src.base.RunActionArgs(norm, args)
		if err != nil {
			return "", err
		}
		if rest == "reset" {
			s.bindings = LoadKeybindings(keybindingsPath())
		}
		return out, nil
	case branch == config.BranchAuth && (rest == "set" || rest == "login") && len(args) == 0:
		return "", errors.New("auth " + rest + ": provider is required (use /auth " + rest + " <provider>)")
	case branch == config.BranchRedaction:
		// Redaction operations keep the live session flow (scope picker,
		// preview input) and share the redaction command grammar (D-130 5.2).
		return s.runTUIRedactionOperation(rest, args)
	case branch == config.BranchMCP && mcpAppletOperations[rest]:
		// The CLI applet addresses the same file as the tree (W-REQ-15).
		return s.runAppletOperation("mcp", rest, s.withAddressedPathFlag(src, args))
	case branch == config.BranchPermissions && rest == "mode":
		out, err := s.runAppletOperation("permissions", rest, args)
		if err == nil {
			s.applyAfterConfigAction("config:permission-mode")
		}
		return out, err
	default:
		out, err := src.base.RunActionArgs(norm, args)
		if err != nil {
			return "", err
		}
		if shouldReloadAfterAction(norm) {
			s.applyAfterConfigAction(norm)
		}
		return out, nil
	}
}

type configCompletionLeaf struct {
	rel  string
	node *menu.Node
}

// configCompletionData holds the concrete template instances known to the
// current session, used to expand schema template paths (<name>, <id>,
// <provider>, <workspace>, rules[]) into executable concrete paths.
type configCompletionData struct {
	providers               map[string][]string
	providerNames           []string
	mcpServers              []string
	authProviders           []string
	trustWorkspaces         []string
	permissionWorkspaces    []string
	permissionUserCount     int
	permissionProjectCounts map[string]int
}

func uniqueSortedStrings(in []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(in))
	for _, raw := range in {
		v := strings.TrimSpace(raw)
		if v == "" || seen[v] {
			continue
		}
		seen[v] = true
		out = append(out, v)
	}
	sort.Strings(out)
	return out
}

func newConfigCompletionData(s *session, base *config.MenuSource) *configCompletionData {
	d := &configCompletionData{
		providers:               map[string][]string{},
		permissionProjectCounts: map[string]int{},
	}
	addProviders := func(cfg config.Config) {
		for name, provider := range cfg.Providers {
			models, ok := d.providers[name]
			if !ok {
				models = []string{}
			}
			seen := map[string]bool{}
			for _, id := range models {
				seen[id] = true
			}
			for id := range provider.Models {
				if !seen[id] {
					models = append(models, id)
					seen[id] = true
				}
			}
			sort.Strings(models)
			d.providers[name] = models
		}
	}
	if base != nil && base.Service() != nil {
		if cfg, err := base.Service().Load(); err == nil {
			addProviders(cfg)
		}
	}
	if s != nil {
		addProviders(s.cfg)
	}
	for name := range d.providers {
		d.providerNames = append(d.providerNames, name)
	}
	d.providerNames = uniqueSortedStrings(d.providerNames)
	if base != nil {
		if choices, err := base.Choices("mcp:servers"); err == nil {
			for _, ch := range choices {
				d.mcpServers = append(d.mcpServers, ch.Value)
			}
		}
	}
	d.mcpServers = uniqueSortedStrings(d.mcpServers)
	dir := config.DefaultDir()
	if base != nil && base.Service() != nil && strings.TrimSpace(base.Service().Dir) != "" {
		dir = base.Service().Dir
	}
	if rows, err := config.AuthStatus(dir); err == nil {
		for _, row := range rows {
			d.authProviders = append(d.authProviders, row.Provider)
		}
	}
	d.authProviders = append(d.authProviders, d.providerNames...)
	d.authProviders = uniqueSortedStrings(d.authProviders)
	if entries, err := trust.List(dir); err == nil {
		for _, entry := range entries {
			d.trustWorkspaces = append(d.trustWorkspaces, entry.Path)
		}
	}
	if s != nil && strings.TrimSpace(s.opts.WorkDir) != "" {
		ws := strings.TrimSpace(s.opts.WorkDir)
		if canon, err := trust.Canonical(ws); err == nil && canon != "" {
			ws = canon
		}
		d.trustWorkspaces = append(d.trustWorkspaces, ws)
	}
	d.trustWorkspaces = uniqueSortedStrings(d.trustWorkspaces)
	if s != nil {
		if svc, err := perm.NewService(dir, s.opts.WorkDir); err == nil && svc != nil {
			if entries, lerr := svc.List(); lerr == nil {
				for _, entry := range entries {
					if entry.Scope == perm.User {
						d.permissionUserCount++
					}
					if entry.Scope == perm.Project && entry.Workspace == svc.Workspace {
						d.permissionProjectCounts[svc.Workspace]++
					}
				}
			}
			if strings.TrimSpace(svc.Workspace) != "" {
				d.permissionWorkspaces = append(d.permissionWorkspaces, svc.Workspace)
			}
		}
	}
	d.permissionWorkspaces = uniqueSortedStrings(d.permissionWorkspaces)
	return d
}

func configContextValue(ctx map[string]string, key string) string {
	if ctx == nil {
		return ""
	}
	return ctx[key]
}

func configChildContext(ctx map[string]string, name *menu.Node, seg string) map[string]string {
	placeholder := templatePlaceholder(name.ID)
	if placeholder == "" {
		return ctx
	}
	out := make(map[string]string, len(ctx)+1)
	for k, v := range ctx {
		out[k] = v
	}
	out[placeholder] = seg
	return out
}

func validCompletionSegment(seg string) bool {
	if seg == "" || strings.ContainsAny(seg, " \t\r\n") {
		return false
	}
	return !strings.ContainsAny(seg, "<>") && !strings.Contains(seg, "[]")
}

func (d *configCompletionData) templateInstances(n *menu.Node, ctx map[string]string) []string {
	if n == nil {
		return nil
	}
	switch n.Path {
	case "models:providers.<name>":
		return append([]string(nil), d.providerNames...)
	case "models:providers.<name>.models.<id>":
		return append([]string(nil), d.providers[configContextValue(ctx, "name")]...)
	case "mcp:servers.<name>":
		return append([]string(nil), d.mcpServers...)
	case "auth:entries.<provider>":
		return append([]string(nil), d.authProviders...)
	case "trust:decisions.<workspace>":
		return append([]string(nil), d.trustWorkspaces...)
	case "permissions:projects.<workspace>":
		return append([]string(nil), d.permissionWorkspaces...)
	default:
		return nil
	}
}

func (d *configCompletionData) childSegments(n *menu.Node, ctx map[string]string) []string {
	if n == nil {
		return nil
	}
	if strings.HasPrefix(n.ID, "<") && strings.HasSuffix(n.ID, ">") {
		return d.templateInstances(n, ctx)
	}
	if strings.HasSuffix(n.ID, "[]") {
		count := 0
		switch n.Path {
		case "permissions:user.rules[]":
			count = d.permissionUserCount
		case "permissions:projects.<workspace>.rules[]":
			count = d.permissionProjectCounts[configContextValue(ctx, "workspace")]
		}
		prefix := strings.TrimSuffix(n.ID, "[]")
		out := make([]string, 0, count)
		for i := 0; i < count; i++ {
			out = append(out, fmt.Sprintf("%s[%d]", prefix, i))
		}
		return out
	}
	return []string{n.ID}
}

func (d *configCompletionData) collectLeaves(node *menu.Node, rel string, ctx map[string]string, out *[]configCompletionLeaf) {
	if node == nil {
		return
	}
	for _, ch := range node.Children {
		if ch.Kind == menu.KindOperation {
			continue
		}
		for _, seg := range d.childSegments(ch, ctx) {
			if !validCompletionSegment(seg) {
				continue
			}
			nextRel := seg
			if rel != "" {
				nextRel = rel + "." + seg
			}
			nextCtx := configChildContext(ctx, ch, seg)
			switch ch.Kind {
			case menu.KindOption:
				*out = append(*out, configCompletionLeaf{rel: nextRel, node: ch})
			case menu.KindSection, menu.KindBranch, menu.KindCollection:
				d.collectLeaves(ch, nextRel, nextCtx, out)
			}
		}
	}
}

func configNodeCompletionDesc(n *menu.Node) string {
	if n == nil {
		return ""
	}
	if n.Description != "" {
		return n.Description
	}
	return n.Title
}

func (d *configCompletionData) leafItems(node *menu.Node, rel string, ctx map[string]string) []completionItem {
	var leaves []configCompletionLeaf
	d.collectLeaves(node, rel, ctx, &leaves)
	out := make([]completionItem, 0, len(leaves))
	seen := map[string]bool{}
	for _, leaf := range leaves {
		value := leaf.rel
		if rel != "" {
			value = strings.TrimPrefix(leaf.rel, rel+".")
		}
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		out = append(out, commandItem(value, configNodeCompletionDesc(leaf.node)))
	}
	return out
}

func (d *configCompletionData) sectionContextKnown(node *menu.Node, ctx map[string]string) bool {
	if node == nil {
		return true
	}
	switch {
	case strings.HasPrefix(node.Path, "models:providers."):
		name := configContextValue(ctx, "name")
		models, ok := d.providers[name]
		if !ok {
			return false
		}
		if strings.Contains(node.Path, "<id>") {
			id := configContextValue(ctx, "id")
			for _, model := range models {
				if model == id {
					return true
				}
			}
			return false
		}
	case strings.HasPrefix(node.Path, "mcp:servers."):
		name := configContextValue(ctx, "name")
		for _, server := range d.mcpServers {
			if server == name {
				return true
			}
		}
		return false
	}
	return true
}

func (d *configCompletionData) sectionItems(base *config.MenuSource, branch string, node *menu.Node, rel string, ctx map[string]string) []completionItem {
	if !d.sectionContextKnown(node, ctx) {
		return nil
	}
	out := d.leafItems(node, rel, ctx)
	seen := map[string]bool{}
	for _, item := range out {
		seen[item.Value] = true
	}
	for _, ch := range node.Children {
		if ch.Kind == menu.KindOperation || ch.Kind == menu.KindOption {
			continue
		}
		for _, seg := range d.childSegments(ch, ctx) {
			if !validCompletionSegment(seg) || seen[seg] {
				continue
			}
			nextRel := seg
			if rel != "" {
				nextRel = rel + "." + seg
			}
			nextCtx := configChildContext(ctx, ch, seg)
			var leaves []configCompletionLeaf
			d.collectLeaves(ch, nextRel, nextCtx, &leaves)
			if len(leaves) == 0 || base == nil {
				continue
			}
			if _, err := base.Get(branch + ":" + nextRel); err != nil {
				continue
			}
			seen[seg] = true
			out = append(out, commandItem(seg, configNodeCompletionDesc(ch)))
		}
	}
	return out
}

func (s *session) configRootCompletionItems(tree *menu.Tree, base *config.MenuSource, branch string) []completionItem {
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return nil
	}
	data := newConfigCompletionData(s, base)
	var out []completionItem
	seen := map[string]bool{}
	add := func(item completionItem) {
		if item.Value == "" || seen[item.Value] {
			return
		}
		seen[item.Value] = true
		out = append(out, item)
	}
	for _, ch := range node.Children {
		if ch.Kind == menu.KindOperation {
			add(commandItem(ch.ID, configNodeCompletionDesc(ch)))
		}
	}
	var leaves []configCompletionLeaf
	data.collectLeaves(node, "", map[string]string{}, &leaves)
	for _, leaf := range leaves {
		add(commandItem(leaf.rel, configNodeCompletionDesc(leaf.node)))
	}
	add(commandItem("unset", "reset an option to its default"))
	// Addressing options of the project state files (W-REQ-15).
	if branch == config.BranchConfig || branch == config.BranchModels || branch == config.BranchMCP {
		file, _ := config.BranchFile(branch)
		add(commandItem("--path", "edit FILE instead of the user file (for example .we/"+file+")"))
	}
	if branch == config.BranchMCP {
		add(commandItem("--scope", "configuration scope: global or project (.we/mcp.yaml)"))
		add(commandItem("--project", "workspace path for --scope project"))
	}
	if branch == config.BranchModels {
		// CLI applet sub-operation groups documented by W-TREE-TUI.
		add(commandItem("provider", "manage providers (list|add|edit|remove)"))
		add(commandItem("model", "manage models (list|add|edit|remove|default)"))
	}
	return out
}

// completeConfigArgs returns live completions for /config arguments routed
// through the schema tree and MenuSource choices.
// completeFileArgs completes arguments of a per-file command (ADR-0034):
// operations of the branch, branch-relative concrete leaf paths and option
// values.
func (s *session) completeFileArgs(branch string, prior []string, prefix string) []completionItem {
	tree := config.BuildMenuTree()
	base := newTUIConfigBase(s)
	if branch == "" || branch == config.BranchRedaction {
		return s.completeRedactionArgs(prior)
	}
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return nil
	}
	// Addressing options (W-REQ-15) complete in place: --path takes a file,
	// --scope/--project take their values; after them the command completes
	// as if the options were not typed, on the addressed file.
	if items, ok := s.fileTargetCompletionItems(branch, prior, prefix); ok {
		return items
	}
	if targetPath := s.configTargetPath(fileTargetFromArgs(branch, prior)); targetPath != "" {
		if svc := base.Service(); svc != nil {
			svc.Path = targetPath
		}
	}
	prior = stripFileTargetArgs(branch, prior)
	if len(prior) == 0 {
		return s.configRootCompletionItems(tree, base, branch)
	}
	first := strings.ToLower(strings.TrimSpace(prior[0]))
	if first == "unset" {
		if len(prior) == 1 {
			return s.unsetLeafItems(base, branch)
		}
		return nil
	}
	if branch == config.BranchConfig {
		switch first {
		case "show", "validate", "reload":
			return nil
		}
	}
	if branch == config.BranchKeys {
		if len(prior) == 1 && isKnownAction(prior[0]) {
			// Value completion of a keybinding action: default|disable.
			return s.configChoiceItems(base, "keys:"+prior[0])
		}
		if len(prior) == 1 {
			out := configChildItems(node)
			out = append(out, commandItem("--defaults", "write built-in keybinding defaults"))
			return out
		}
		return nil
	}
	if branch == config.BranchAuth && len(prior) >= 1 {
		op := strings.ToLower(prior[0])
		switch op {
		case "set", "login", "status", "logout", "check", "print-api-key", "print-bearer-token":
			if len(prior) == 1 {
				return s.configProviderItems()
			}
			return nil
		}
	}
	if branch == config.BranchModels && modelsAppletOperations[first] {
		if len(prior) == 1 {
			return configModelsSubOperationItems(first)
		}
		return nil
	}
	rel := strings.Join(prior, ".")
	cur, ctx := resolveConfigNode(tree, branch, rel)
	if cur == nil {
		if len(prior) == 1 {
			return s.configChoiceItems(base, branch+":"+prior[0])
		}
		return nil
	}
	switch cur.Kind {
	case menu.KindOption, menu.KindSelection, menu.KindCollection:
		concrete := branch + ":" + rel
		if choices, cerr := base.Choices(concrete); cerr == nil && len(choices) > 0 {
			out := make([]completionItem, 0, len(choices))
			for _, ch := range choices {
				desc := ch.Description
				if desc == "" {
					desc = cur.Title
				}
				if ch.Current {
					desc += " (current)"
				}
				label := ch.Label
				if label == "" {
					label = ch.Value
				}
				out = append(out, completionItem{Value: ch.Value, Label: label, Desc: desc})
			}
			return out
		}
		if cur.ValueKind == menu.ValueBool {
			return []completionItem{commandItem("true", "enabled"), commandItem("false", "disabled")}
		}
		return nil
	case menu.KindOperation:
		return configOperationArgItems(branch, cur.ID, len(prior))
	default:
		data := newConfigCompletionData(s, base)
		return data.sectionItems(base, branch, cur, rel, ctx)
	}
}

// fileTargetCompletionItems completes the values of the addressing options
// --path FILE (config/models/mcp) and --scope/--project (mcp) and reports
// whether the request addressed one of them (W-REQ-15).
func (s *session) fileTargetCompletionItems(branch string, prior []string, prefix string) ([]completionItem, bool) {
	flag := ""
	value := prefix
	if len(prior) > 0 {
		flag = prior[len(prior)-1]
	}
	if strings.HasPrefix(prefix, "--") {
		// The option and its value are one token (--path=FILE).
		flag, value = prefix, ""
		if name, rest, ok := strings.Cut(prefix, "="); ok {
			flag, value = name+"=", rest
		}
	}
	switch {
	case flag == "--path" || flag == "--path=":
		items := s.pathTargetItems(value)
		if flag == "--path=" {
			for i := range items {
				items[i].Value = "--path=" + items[i].Value
			}
		}
		return items, true
	case branch == config.BranchMCP && (flag == "--scope" || flag == "--scope="):
		items := []completionItem{
			commandItem("global", "user mcp.yaml"),
			commandItem("project", "project .we/mcp.yaml"),
		}
		if flag == "--scope=" {
			for i := range items {
				items[i].Value = "--scope=" + items[i].Value
			}
		}
		return items, true
	case branch == config.BranchMCP && (flag == "--project" || flag == "--project="):
		items := s.completePathArg(value)
		if flag == "--project=" {
			for i := range items {
				items[i].Value = "--project=" + items[i].Value
			}
		}
		return items, true
	}
	return nil, false
}

// pathTargetItems completes the file addressed by --path: the project state
// files of the workspace plus the directory entries.
func (s *session) pathTargetItems(prefix string) []completionItem {
	var out []completionItem
	for _, name := range []string{"config.yaml", "models.yaml", "mcp.yaml"} {
		rel := ".we/" + name
		if _, err := os.Stat(filepath.Join(s.opts.WorkDir, filepath.FromSlash(rel))); err == nil {
			out = append(out, commandItem(rel, "project state file"))
		}
	}
	return append(out, s.completePathArg(prefix)...)
}

// fileTargetFromArgs collects the addressing options typed in the command
// line (W-REQ-15) so completion reads the same file as the command. Missing
// option values are ignored instead of reported: completion runs on partial
// input.
func fileTargetFromArgs(branch string, args []string) configFileTarget {
	var target configFileTarget
	if branch != config.BranchConfig && branch != config.BranchModels && branch != config.BranchMCP {
		return target
	}
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "--path" && i+1 < len(args):
			i++
			target.path = args[i]
		case strings.HasPrefix(a, "--path="):
			target.path = strings.TrimPrefix(a, "--path=")
		case branch == config.BranchMCP && a == "--scope" && i+1 < len(args):
			i++
			target.scope = args[i]
		case branch == config.BranchMCP && strings.HasPrefix(a, "--scope="):
			target.scope = strings.TrimPrefix(a, "--scope=")
		case branch == config.BranchMCP && a == "--project" && i+1 < len(args):
			i++
			target.project = args[i]
		case branch == config.BranchMCP && strings.HasPrefix(a, "--project="):
			target.project = strings.TrimPrefix(a, "--project=")
		}
	}
	return target
}

// stripFileTargetArgs removes the addressing options and their values from
// the completed command arguments (W-REQ-15).
func stripFileTargetArgs(branch string, prior []string) []string {
	if branch != config.BranchConfig && branch != config.BranchModels && branch != config.BranchMCP {
		return prior
	}
	out := make([]string, 0, len(prior))
	for i := 0; i < len(prior); i++ {
		a := prior[i]
		switch {
		case a == "--path":
			i++
		case strings.HasPrefix(a, "--path="):
		case branch == config.BranchMCP && (a == "--scope" || a == "--project"):
			i++
		case branch == config.BranchMCP && (strings.HasPrefix(a, "--scope=") || strings.HasPrefix(a, "--project=")):
		default:
			out = append(out, a)
		}
	}
	return out
}

// redactionPathItems returns the concrete redaction.yaml leaf paths
// (projects.<workspace>.policy) for stored workspaces and the current one.
func (s *session) redactionPathItems() []completionItem {
	node, err := s.redactionTree().Find(config.BranchRedaction)
	if err != nil || node == nil {
		return nil
	}
	base := newTUIConfigBase(s)
	data := newConfigCompletionData(s, base)
	var leaves []configCompletionLeaf
	data.collectLeaves(node, "", map[string]string{}, &leaves)
	out := make([]completionItem, 0, len(leaves))
	seen := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.rel == "" || seen[leaf.rel] {
			continue
		}
		seen[leaf.rel] = true
		out = append(out, commandItem(leaf.rel, configNodeCompletionDesc(leaf.node)))
	}
	return out
}

// completeRedactionArgs completes the /redaction operations, the
// projects.<workspace>.policy path leaf and its value choices.
func (s *session) completeRedactionArgs(prior []string) []completionItem {
	if len(prior) == 0 {
		out := []completionItem{
			commandItem("status", "show redaction status"),
			commandItem("policy", "show or set redaction policy"),
			commandItem("reset", "reset redaction policy in a scope"),
			commandItem("preview", "mask text for the provider without sending it"),
		}
		// The concrete projects.<workspace>.policy leaf stays in the visible
		// part of the menu (five rows) before the trailing operations.
		out = append(out, s.redactionPathItems()...)
		out = append(out, commandItem("templates", "print the embedded redaction templates YAML"))
		return append(out, commandItem("unset", "reset a workspace policy to its default"))
	}
	if strings.ToLower(strings.TrimSpace(prior[0])) == "unset" {
		if len(prior) == 1 {
			return s.redactionPathItems()
		}
		return nil
	}
	// projects.<workspace>.policy: complete the leaf path and its values.
	if node, _ := resolveConfigNode(s.redactionTree(), config.BranchRedaction, strings.Join(prior, ".")); node != nil && node.Kind == menu.KindOption {
		return s.configChoiceItems(newTUIConfigBase(s), config.BranchRedaction+":"+strings.Join(prior, "."))
	}
	switch strings.ToLower(prior[0]) {
	case "policy":
		switch len(prior) {
		case 1:
			return []completionItem{
				commandItem("ask", "ask before sending redaction candidates"),
				commandItem("mask", "mask redaction candidates silently"),
				commandItem("send", "send redaction candidates as is"),
			}
		case 2:
			return []completionItem{
				commandItem("session", "for this session"),
				commandItem("project", "for this workspace"),
				commandItem("global", "for all workspaces"),
			}
		}
	case "reset":
		if len(prior) == 1 {
			return []completionItem{
				commandItem("session", "clear session override"),
				commandItem("project", "clear project policy"),
				commandItem("global", "clear user policy"),
				commandItem("all", "clear all scopes"),
			}
		}
	case "templates":
		if len(prior) == 1 {
			return []completionItem{
				commandItem("write", "write the embedded templates file to the settings directory"),
			}
		}
		if len(prior) == 2 && strings.EqualFold(strings.TrimSpace(prior[1]), "write") {
			return []completionItem{commandItem("force", "overwrite an existing templates file")}
		}
	}
	return nil
}

// unsetLeafItems returns the leaves that /<branch> unset accepts: the
// config.yaml option keys for /config and the concrete option leaves of the
// branch for the other per-file commands. Operations, sections and literal
// template paths (<name>, <workspace>, rules[]) are never offered. base is
// the menu source of the addressed file (--path/--scope), so the template
// instances are expanded from that file (W-REQ-15).
func (s *session) unsetLeafItems(base *config.MenuSource, branch string) []completionItem {
	tree := config.BuildMenuTree()
	if branch == config.BranchConfig {
		keys := config.ConfigOptionKeys()
		out := make([]completionItem, 0, len(keys))
		for _, key := range keys {
			desc := "reset to default"
			if node := nodeForConfigPath(tree, config.BranchConfig+":"+key); node != nil {
				switch {
				case node.Description != "":
					desc = node.Description
				case node.Title != "":
					desc = node.Title
				}
			}
			out = append(out, commandItem(key, desc))
		}
		return out
	}
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return nil
	}
	if base == nil {
		base = newTUIConfigBase(s)
	}
	data := newConfigCompletionData(s, base)
	var leaves []configCompletionLeaf
	data.collectLeaves(node, "", map[string]string{}, &leaves)
	out := make([]completionItem, 0, len(leaves))
	seen := map[string]bool{}
	for _, leaf := range leaves {
		if leaf.rel == "" || seen[leaf.rel] {
			continue
		}
		seen[leaf.rel] = true
		out = append(out, commandItem(leaf.rel, configNodeCompletionDesc(leaf.node)))
	}
	return out
}

func configPathItems(tree *menu.Tree, optionsOnly bool) []completionItem {
	var out []completionItem
	for _, path := range tree.Paths() {
		node, err := tree.Find(path)
		if err != nil || node == nil {
			continue
		}
		if optionsOnly && node.Kind != menu.KindOption {
			continue
		}
		desc := node.Description
		if desc == "" {
			desc = node.Title
		}
		out = append(out, completionItem{Value: path, Label: path, Desc: desc})
	}
	return out
}

func configChildItems(node *menu.Node) []completionItem {
	out := make([]completionItem, 0, len(node.Children))
	for _, ch := range node.Children {
		desc := ch.Description
		if desc == "" {
			desc = ch.Title
		}
		out = append(out, commandItem(ch.ID, desc))
	}
	return out
}

func (s *session) configChoiceItems(base *config.MenuSource, path string) []completionItem {
	choices, err := base.Choices(menu.NormalizeToken(path))
	if err != nil || len(choices) == 0 {
		return nil
	}
	out := make([]completionItem, 0, len(choices))
	for _, ch := range choices {
		label := ch.Label
		if label == "" {
			label = ch.Value
		}
		desc := ch.Description
		if desc == "" {
			desc = "value"
		}
		if ch.Current {
			desc += " (current)"
		}
		out = append(out, completionItem{Value: ch.Value, Label: label, Desc: desc})
	}
	return out
}

func (s *session) configProviderItems() []completionItem {
	names := make([]string, 0, len(s.cfg.Providers))
	for name := range s.cfg.Providers {
		names = append(names, name)
	}
	sort.Strings(names)
	out := make([]completionItem, 0, len(names))
	for _, name := range names {
		out = append(out, commandItem(name, "provider"))
	}
	return out
}

// configModelsSubOperationItems completes the sub-commands of the /models
// provider and /models model operation groups implemented by the CLI applet
// (W-TREE-TUI, W-REQ-13).
func configModelsSubOperationItems(op string) []completionItem {
	subs := []string{"list", "add", "edit", "remove"}
	if op == "model" {
		subs = append(subs, "default")
	}
	out := make([]completionItem, 0, len(subs))
	for _, sub := range subs {
		out = append(out, commandItem(sub, "models "+op+" "+sub))
	}
	return out
}

func configOperationArgItems(branch, op string, priorLen int) []completionItem {
	switch branch {
	case config.BranchPermissions:
		if priorLen <= 2 {
			var out []completionItem
			for _, tool := range permissionToolChoices() {
				out = append(out, commandItem(tool, "tool or directive"))
			}
			return out
		}
		if strings.EqualFold(op, "reset") || strings.EqualFold(op, "allow") || strings.EqualFold(op, "deny") || strings.EqualFold(op, "revoke") {
			var out []completionItem
			for _, flag := range []string{"--scope", "--project", "--json"} {
				out = append(out, commandItem(flag, "permissions option"))
			}
			return out
		}
	case config.BranchModels:
		if op == "provider" || op == "model" {
			return configModelsSubOperationItems(op)
		}
		if op == "add" || op == "edit" || op == "remove" || op == "energy" || op == "calibrate" {
			var out []completionItem
			for _, flag := range []string{"--provider", "--model", "--api", "--base-url", "--auth-ref", "--api-key-env", "--context-window", "--max-tokens", "--default-model"} {
				out = append(out, commandItem(flag, "models option"))
			}
			return out
		}
	case config.BranchMCP:
		var out []completionItem
		for _, flag := range []string{"--name", "--url", "--command", "--args", "--header", "--env", "--transport", "--project", "--json"} {
			out = append(out, commandItem(flag, "mcp option"))
		}
		return out
	case config.BranchTrust:
		var out []completionItem
		for _, flag := range []string{"--workspace", "--json"} {
			out = append(out, commandItem(flag, "trust option"))
		}
		return out
	case config.BranchAuth:
		var out []completionItem
		for _, flag := range []string{"--provider", "--type", "--json"} {
			out = append(out, commandItem(flag, "auth option"))
		}
		return out
	}
	return nil
}

// EOF: "config_menu.go"
