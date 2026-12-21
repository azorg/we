// File: "config_menu.go"

package tui

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/pkg/menu"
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
	return base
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
		return errors.New("config: auth credential path requires a provider (use /config auth set <provider>)")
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

// redactionMenuSource backs the interactive /config redaction policy flow.
// It stores the pending value/scope without writing until the final Enter.
type redactionMenuSource struct {
	s     *session
	stage string
	value string
}

func (r *redactionMenuSource) currentPolicy() string {
	if r != nil && r.s != nil {
		if p := r.s.cfg.Redaction.EffectivePolicy(); p != "" {
			return p
		}
	}
	return config.RedactionPolicyAsk
}

func (r *redactionMenuSource) currentScope() string {
	if r != nil && r.s != nil {
		if r.s.redaction != nil && r.s.redaction.SessionPolicy() != "" {
			return "session"
		}
		if proj, err := config.ProjectRedactionPolicy(config.DefaultDir(), r.s.opts.WorkDir); err == nil && proj != "" {
			return "project"
		}
	}
	return "global"
}

func (r *redactionMenuSource) Get(path string) (string, error) {
	path = menu.NormalizeToken(path)
	switch path {
	case "config:redaction.policy":
		return r.currentPolicy(), nil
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
	case "config:redaction.policy":
		if r.stage != "policy" {
			return errors.New("config: redaction policy stage mismatch")
		}
		switch value {
		case "ask", "mask", "send":
			r.value = value
			return nil
		default:
			return fmt.Errorf("config: invalid redaction policy %q (ask|mask|send)", value)
		}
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
	case "config:redaction.policy":
		values = []string{"ask", "mask", "send"}
		current = r.currentPolicy()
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
	case "policy":
		if _, err := tr.AddOption("config:redaction", "policy", "Policy", "redaction policy: ask, mask or send", menu.ValueEnum); err != nil {
			return nil, "", err
		}
		return tr, "config:redaction.policy", nil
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

func matchNodeSegments(n *menu.Node, segs []string) *menu.Node {
	if n == nil {
		return nil
	}
	if len(segs) == 0 {
		return n
	}
	for _, child := range n.Children {
		if !matchTemplateChild(child.ID, segs[0]) {
			continue
		}
		if len(segs) == 1 {
			return child
		}
		if res := matchNodeSegments(child, segs[1:]); res != nil {
			return res
		}
	}
	return nil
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
	node, err := tree.Find(branch)
	if err != nil || node == nil {
		return nil
	}
	return matchNodeSegments(node, strings.Split(rest, "."))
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

// openRedactionPicker opens the interactive policy or scope selector used by
// ubiquitous /config redaction policy set without a value.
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
	header := "[config] " + strings.Join(view.Breadcrumb, " / ")
	if view.Path != "" {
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
		return "config cancelled"
	case "escape":
		if st.directEdit {
			s.closeConfigMenu()
			return "config cancelled"
		}
		if !view.Editing && (view.Path == "" || st.sess.Current() == st.tree.Root() || view.Path == st.top) {
			s.closeConfigMenu()
			return "config cancelled"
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

func (s *session) configMenuInputValue(st *configMenuState, view menu.View) string {
	view, err := st.sess.Submit()
	if err != nil || view.Error != "" {
		msg := view.Error
		if msg == "" && err != nil {
			msg = err.Error()
		}
		return "error: " + msg
	}
	if st.redactionFlow != "" {
		chosen := strings.ToLower(strings.TrimSpace(view.Input))
		if chosen == "" {
			chosen = strings.ToLower(strings.TrimSpace(string(st.input)))
		}
		switch st.redactionFlow {
		case "policy":
			out, oerr := s.openRedactionPicker("scope", chosen)
			if oerr != nil {
				return "error: " + oerr.Error()
			}
			return out
		case "scope":
			value := st.redactionValue
			s.closeConfigMenu()
			return s.configRedactionPolicy([]string{"set", value, chosen})
		case "preview":
			text := strings.TrimSpace(string(st.input))
			if strings.TrimSpace(view.Input) != "" {
				text = strings.TrimSpace(view.Input)
			}
			if text == "" {
				return "error: /config redaction preview: text is required"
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

// handleConfigCommand implements the unified /config command grammar. The
// config.yaml branch is the implicit default branch: bare /config opens its
// tree and its operations are invoked without repeating the "config" token.
func (s *session) handleConfigCommand(args []string) string {
	if len(args) == 0 {
		s.closeConfigMenu()
		out, err := s.openConfigMenu(config.BranchConfig, false)
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	first := strings.ToLower(strings.TrimSpace(args[0]))
	switch first {
	case "get":
		if len(args) < 2 {
			return "error: usage: /config get <branch:path>"
		}
		return s.configGet(args[1])
	case "set":
		if len(args) < 2 {
			return "error: usage: /config set <branch:path> [<value>]"
		}
		if len(args) == 2 {
			return s.configSetInteractive(args[1])
		}
		return s.configSetDirect(args[1], strings.Join(args[2:], " "))
	case "unset":
		if len(args) < 2 {
			return "error: usage: /config unset <branch:path>"
		}
		return s.configUnset(args[1])
	case "show":
		if len(args) == 1 {
			return s.configShow("")
		}
		return s.configShow(args[1])
	case "validate":
		return s.configActionDirect("config:validate", args[1:])
	case "reload":
		return s.configActionDirect("config:reload", args[1:])
	case "redaction":
		return s.configRedactionOperation(args[1:])
	}
	if first == config.BranchConfig {
		return "error: /config config: the config branch is the default; use /config <operation> (show|validate|reload|redaction) or /config set <branch:path> <value>"
	}
	branch := first
	if isConfigBranch(branch) {
		s.closeConfigMenu()
		if len(args) == 1 {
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
		if branch == config.BranchKeys {
			return s.configKeysOperation(args[1:])
		}
		if branch == config.BranchAuth {
			if op := strings.ToLower(args[1]); op == "set" || op == "login" {
				return s.startAuthHiddenInput(args[2:])
			}
		}
		path := branch + ":" + strings.ToLower(args[1])
		tree := config.BuildMenuTree()
		if node, err := tree.Find(path); err != nil || node == nil || node.Kind != menu.KindOperation {
			return fmt.Sprintf("error: unknown %s operation %q (use /config %s to browse, or /config set <branch:path> <value>)", branch, args[1], branch)
		}
		return s.configActionDirect(path, args[2:])
	}
	if hint := oldConfigAreaHint(first); hint != "" {
		return fmt.Sprintf("error: /config %s is no longer an area; %s", args[0], hint)
	}
	return fmt.Sprintf("error: unknown config branch or command %q\nbranches: %s (config is the default branch)\ndirect form: /config get|set|unset <branch:path> [value]", args[0], strings.Join(configBranchNames(), ", "))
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

func (s *session) configSetInteractive(rawPath string) string {
	path := menu.NormalizeToken(rawPath)
	if path == "" {
		return "error: empty config path"
	}
	s.closeConfigMenu()
	out, err := s.openConfigMenu(path, true)
	if err != nil {
		return "error: " + err.Error()
	}
	if s.cfgMenu != nil {
		s.cfgMenu.directEdit = true
	}
	return out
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
	path := menu.NormalizeToken(rawPath)
	if path == "" {
		return "error: empty config path"
	}
	src := s.configSource()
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
			return "error: auth secret input is hidden; use /config auth set <provider>"
		}
		if provider == "" {
			provider = a
			continue
		}
		return "error: auth secret input is hidden; use /config auth set <provider>"
	}
	provider = strings.TrimSpace(provider)
	if provider == "" {
		return "error: usage: /config auth set <provider> [--type api_key|oauth]"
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

// configRedactionOperation implements /config redaction status|policy|reset|preview
// using the live session configuration and redaction engine.
func (s *session) configRedactionOperation(args []string) string {
	if len(args) == 0 {
		return "error: usage: /config redaction <status|policy|reset|preview> [args]"
	}
	sub := strings.ToLower(strings.TrimSpace(args[0]))
	switch sub {
	case "status":
		cfg := s.cfg
		markersEnabled, prefix, closeSeq, escape := cfg.Redaction.EffectiveRedactionMarkers()
		style := strings.ToLower(strings.TrimSpace(cfg.Redaction.Style))
		if style != "surrogate" {
			style = "placeholder"
		}
		effective := config.EffectiveRedactionPolicy(cfg, config.DefaultDir(), s.opts.WorkDir)
		if s.redaction != nil && s.redaction.SessionPolicy() != "" {
			effective = string(s.redaction.SessionPolicy())
		}
		lines := []string{
			"redaction: " + enabledWord(cfg.Redaction.EffectivePolicy() != config.RedactionPolicySend),
			"policy: " + cfg.Redaction.EffectivePolicy(),
			"effective-policy: " + effective,
			"entities: " + strings.Join(cfg.Redaction.Entities, ","),
			fmt.Sprintf("allowlist: %d", len(cfg.Redaction.Allowlist)),
			fmt.Sprintf("tags: %d", len(cfg.Redaction.Tags)),
			"style: " + style,
			fmt.Sprintf("markers: %s prefix=%q close=%q escape=%q",
				enabledWord(markersEnabled), prefix, closeSeq, escape),
		}
		if proj, err := config.ProjectRedactionPolicy(config.DefaultDir(), s.opts.WorkDir); err == nil && proj != "" {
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
		return fmt.Sprintf("error: /config redaction %s is not an operation; use /config set config:redaction.<field> <value>", sub)
	default:
		return fmt.Sprintf("error: unknown redaction operation %q (operations: status, policy, reset, preview)", args[0])
	}
}

func (s *session) configRedactionPolicy(args []string) string {
	cfg := s.cfg
	effective := config.EffectiveRedactionPolicy(cfg, config.DefaultDir(), s.opts.WorkDir)
	if s.redaction != nil && s.redaction.SessionPolicy() != "" {
		effective = string(s.redaction.SessionPolicy())
	}
	show := func(prefix string) string {
		lines := []string{
			prefix + "policy: " + cfg.Redaction.EffectivePolicy(),
			prefix + "effective-policy: " + effective,
		}
		if proj, err := config.ProjectRedactionPolicy(config.DefaultDir(), s.opts.WorkDir); err == nil && proj != "" {
			lines = append(lines, prefix+"project-policy: "+proj)
		}
		if s.redaction != nil {
			if sp := string(s.redaction.SessionPolicy()); sp != "" {
				lines = append(lines, prefix+"session-policy: "+sp)
			}
		}
		return strings.Join(lines, "\n")
	}
	if len(args) == 0 || strings.EqualFold(args[0], "show") {
		return show("")
	}
	if !strings.EqualFold(args[0], "set") {
		return "error: usage: /config redaction policy [show|set <ask|mask|send> [session|project|global]]"
	}
	if len(args) < 2 {
		out, err := s.openRedactionPicker("policy", "")
		if err != nil {
			return "error: " + err.Error()
		}
		return out
	}
	value := strings.ToLower(strings.TrimSpace(args[1]))
	switch value {
	case "ask", "mask", "send":
	default:
		return fmt.Sprintf("error: invalid redaction policy %q (ask|mask|send)", args[1])
	}
	scope := "global"
	if len(args) >= 3 {
		scope = strings.ToLower(strings.TrimSpace(args[2]))
	}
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
		if err := config.SetProjectRedactionPolicy(config.DefaultDir(), s.opts.WorkDir, value); err != nil {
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
		if err := config.ResetProjectRedactionPolicy(config.DefaultDir(), s.opts.WorkDir); err != nil {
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
		return "error: usage: /config keys [list|reset|--defaults|<action> [<keys|default|disable>]]"
	}
	first := strings.TrimSpace(args[0])
	lower := strings.ToLower(first)
	if first == "--defaults" {
		if len(args) > 1 {
			return "error: usage: /config keys --defaults"
		}
		return s.setupKeysDefaults()
	}
	if lower == "list" || lower == "reset" {
		return s.configActionDirect("keys:"+lower, args[1:])
	}
	if !isKnownAction(first) {
		return fmt.Sprintf("error: unknown keybinding action or operation %q (use /config keys to browse; actions: %s)", first, strings.Join(keyActions, ", "))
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

func oldConfigAreaHint(name string) string {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "theme":
		return "use /config set config:theme <name> (or /config)"
	case "lang":
		return "use /config set config:ui.lang <auto|ru|en> (or /config)"
	case "mode":
		return "use /config set config:permission-mode <mode> (or /config)"
	case "model", "provider", "wizard":
		return "use /config models (models/providers/credential/default/energy)"
	case "energy":
		return "use /config models energy (or /config models calibrate)"
	case "limits":
		return "use /config set config:limits.<field> <value> (or /config)"
	case "compaction":
		return "use /config set config:compaction.<field> <value> (or /config)"
	case "keys":
		return "use /config keys"
	case "permissions", "perm":
		return "use /config permissions"
	case "trust":
		return "use /config trust"
	case "mcp":
		return "use /config mcp"
	case "auth", "login", "logout":
		return "use /config auth"
	}
	return ""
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
		return "", errors.New("auth " + rest + ": provider is required (use /config auth " + rest + " <provider>)")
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

// completeConfigArgs returns live completions for /config arguments routed
// through the schema tree and MenuSource choices.
func (s *session) completeConfigArgs(prior []string, _ string) []completionItem {
	tree := config.BuildMenuTree()
	base := newTUIConfigBase(s)
	if len(prior) == 0 {
		out := []completionItem{
			commandItem("get", "show effective value for a branch:path"),
			commandItem("set", "set an option value (interactive when omitted)"),
			commandItem("unset", "reset an option to its default"),
			commandItem("show", "show effective configuration or a branch/path"),
			commandItem("validate", "validate configuration files"),
			commandItem("reload", "reload configuration from disk"),
			commandItem("redaction", "redaction status|policy|reset|preview (default config branch)"),
		}
		for _, branch := range tree.Root().Children {
			if branch.ID == config.BranchConfig {
				continue // implicit default branch: opened by bare /config
			}
			out = append(out, commandItem(branch.ID, branch.Description))
		}
		return out
	}
	first := strings.ToLower(strings.TrimSpace(prior[0]))
	switch first {
	case "get", "unset":
		if len(prior) == 1 {
			return configPathItems(tree, false)
		}
		return nil
	case "set":
		if len(prior) == 1 {
			return configPathItems(tree, true)
		}
		if len(prior) == 2 {
			return s.configChoiceItems(base, prior[1])
		}
		return nil
	case "show":
		if len(prior) == 1 {
			return configPathItems(tree, false)
		}
		return nil
	case "validate", "reload":
		return nil
	case "redaction":
		if len(prior) == 1 {
			return []completionItem{
				commandItem("status", "show redaction status"),
				commandItem("policy", "show or set redaction policy"),
				commandItem("reset", "reset redaction policy in a scope"),
				commandItem("preview", "mask text for the provider without sending it"),
			}
		}
		if len(prior) == 2 && strings.EqualFold(prior[1], "policy") {
			return []completionItem{
				commandItem("show", "show effective redaction policy"),
				commandItem("set", "set redaction policy ask|mask|send"),
			}
		}
		if len(prior) == 3 && strings.EqualFold(prior[1], "policy") && strings.EqualFold(prior[2], "set") {
			return []completionItem{
				commandItem("ask", "ask before sending redaction candidates"),
				commandItem("mask", "mask redaction candidates silently"),
				commandItem("send", "send redaction candidates as is"),
			}
		}
		if len(prior) == 4 && strings.EqualFold(prior[1], "policy") && strings.EqualFold(prior[2], "set") {
			return []completionItem{
				commandItem("session", "for this session"),
				commandItem("project", "for this workspace"),
				commandItem("global", "for all workspaces"),
			}
		}
		if len(prior) == 2 && strings.EqualFold(prior[1], "reset") {
			return []completionItem{
				commandItem("session", "clear session override"),
				commandItem("project", "clear project policy"),
				commandItem("global", "clear user policy"),
				commandItem("all", "clear all scopes"),
			}
		}
		return nil
	case config.BranchConfig:
		return nil // the config branch token is implicit and no longer accepted
	}
	if !isConfigBranch(first) {
		return nil
	}
	node, err := tree.Find(first)
	if err != nil || node == nil {
		return nil
	}
	if first == config.BranchKeys {
		if len(prior) == 1 {
			out := configChildItems(node)
			out = append(out, commandItem("--defaults", "write built-in keybinding defaults"))
			return out
		}
		if len(prior) == 2 && isKnownAction(prior[1]) {
			return s.configChoiceItems(base, "keys:"+prior[1])
		}
		if len(prior) == 2 && strings.EqualFold(prior[1], "list") {
			return []completionItem{commandItem("--json", "print JSON")}
		}
		if len(prior) == 2 && strings.EqualFold(prior[1], "reset") {
			return nil
		}
		return nil
	}
	if first == config.BranchAuth && len(prior) >= 2 {
		op := strings.ToLower(prior[1])
		if op == "set" || op == "login" || op == "status" || op == "logout" || op == "check" || op == "print-api-key" || op == "print-bearer-token" {
			if len(prior) == 2 {
				return s.configProviderItems()
			}
			return nil
		}
	}
	if len(prior) == 1 {
		return configChildItems(node)
	}
	cur := node
	for _, tok := range prior[1:] {
		var child *menu.Node
		for _, ch := range cur.Children {
			if strings.EqualFold(ch.ID, tok) {
				child = ch
				break
			}
		}
		if child == nil {
			// Try path resolution for concrete branch:path style tokens.
			if len(prior) == 2 {
				return s.configChoiceItems(base, cur.Path+":"+tok)
			}
			return nil
		}
		cur = child
	}
	switch cur.Kind {
	case menu.KindOption, menu.KindSelection, menu.KindCollection:
		if choices, err := base.Choices(cur.Path); err == nil && len(choices) > 0 {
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
		return configOperationArgItems(first, cur.ID, len(prior))
	default:
		return configChildItems(cur)
	}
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

func configOperationArgItems(branch, op string, priorLen int) []completionItem {
	switch branch {
	case config.BranchPermissions:
		if priorLen <= 2 {
			var out []completionItem
			for _, tool := range []string{"read", "write", "edit", "bash", "grep", "find", "ls", "read-all", "all"} {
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
