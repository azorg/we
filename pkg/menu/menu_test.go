// File: "menu_test.go"

package menu_test

import (
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/azorg/we/pkg/menu"
)

type fakeSource struct {
	values  map[string]string
	choices map[string][]menu.Choice
	sets    int
	unsets  int
	selects int
	actions int
	failSet bool
	lastVal string
}

func (f *fakeSource) Get(path string) (string, error) { return f.values[path], nil }
func (f *fakeSource) Set(path, value string) error {
	f.sets++
	f.lastVal = value
	if f.failSet {
		return errors.New("validation failed")
	}
	if f.values == nil {
		f.values = map[string]string{}
	}
	f.values[path] = value
	return nil
}
func (f *fakeSource) Unset(path string) error {
	f.unsets++
	delete(f.values, path)
	return nil
}
func (f *fakeSource) Choices(path string) ([]menu.Choice, error) {
	return f.choices[path], nil
}
func (f *fakeSource) Select(path, value string) (string, error) {
	f.selects++
	f.lastVal = value
	return "selected: " + value, nil
}
func (f *fakeSource) RunAction(path string) (string, error) {
	f.actions++
	return "ran: " + path, nil
}

func testTree(t *testing.T) *menu.Tree {
	t.Helper()
	tr := menu.NewTree()
	if _, err := tr.AddBranch("config", "Configuration", "settings"); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddOption("config", "theme", "Theme", "color theme", menu.ValueEnum); err != nil {
		t.Fatal(err)
	}
	sec, err := tr.AddSection("config", "ui", "UI", "interface")
	if err != nil {
		t.Fatal(err)
	}
	if sec.Path != "config:ui" {
		t.Fatalf("section path = %q", sec.Path)
	}
	if _, err := tr.AddOption(sec.Path, "lang", "Language", "interface language", menu.ValueEnum); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddBranch("models", "Models", "providers and models"); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddOption("models", "default-model", "Default model", "selector", menu.ValueString); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddSelection("models", "pick", "Pick model", "active session model"); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddOperation("models", "calibrate", "Calibrate", "energy calibration"); err != nil {
		t.Fatal(err)
	}
	if err := tr.AddAlias("/lang", "config:ui.lang"); err != nil {
		t.Fatal(err)
	}
	return tr
}

func TestTreePathsAliasesAndValidation(t *testing.T) {
	tr := testTree(t)
	if err := tr.Validate(); err != nil {
		t.Fatalf("Validate: %v", err)
	}
	if len(tr.Paths()) != 8 {
		t.Fatalf("paths = %v", tr.Paths())
	}
	node, err := tr.Resolve("config:ui.lang")
	if err != nil || node.ID != "lang" {
		t.Fatalf("Resolve canonical = %+v err=%v", node, err)
	}
	node, err = tr.Resolve("/lang")
	if err != nil || node.Path != "config:ui.lang" {
		t.Fatalf("Resolve alias = %+v err=%v", node, err)
	}
	node, err = tr.Resolve("lang")
	if err != nil || node.Path != "config:ui.lang" {
		t.Fatalf("Resolve bare alias = %+v err=%v", node, err)
	}
	if _, err := tr.Resolve("/config:theme"); err != nil {
		t.Fatalf("Resolve slash canonical: %v", err)
	}
	if _, err := tr.Resolve("missing:path"); err == nil {
		t.Fatal("unknown path resolved")
	}
	// A future explicit alias like /theme points to the same canonical leaf.
	if err := tr.AddAlias("/theme", "config:theme"); err != nil {
		t.Fatal(err)
	}
	if node, err := tr.Resolve("/theme"); err != nil || node.Path != "config:theme" {
		t.Fatalf("future alias resolve = %+v err=%v", node, err)
	}
	if err := tr.AddAlias("config:theme", "config:ui.lang"); err == nil {
		t.Fatal("alias shadowing canonical path accepted")
	}
	if err := tr.AddAlias("/theme", "config:ui.lang"); err == nil {
		t.Fatal("duplicate alias accepted")
	}
	if err := tr.AddAlias("/bad", "no:such"); err == nil {
		t.Fatal("alias to missing target accepted")
	}
	if _, err := tr.AddBranch("config", "dup", ""); err == nil {
		t.Fatal("duplicate branch accepted")
	}
	if _, err := tr.AddOption("config:theme", "x", "x", "", menu.ValueString); err == nil {
		t.Fatal("child under leaf accepted")
	}
	if err := tr.Validate(); err != nil {
		t.Fatalf("Validate after aliases: %v", err)
	}
}

// TestTreeAllowsAbsolutePathSegmentIDs pins workspace keys of redaction.yaml:
// absolute paths are valid node IDs while ":" and whitespace stay rejected.
func TestTreeAllowsAbsolutePathSegmentIDs(t *testing.T) {
	tr := menu.NewTree()
	if _, err := tr.AddBranch("redaction", "Redaction", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddSection("redaction", "projects", "Projects", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := tr.AddSection("redaction:projects", "/tmp/we-ws", "/tmp/we-ws", ""); err != nil {
		t.Fatalf("absolute path node id rejected: %v", err)
	}
	if _, err := tr.AddOption("redaction:projects./tmp/we-ws", "policy", "Policy", "", menu.ValueEnum); err != nil {
		t.Fatal(err)
	}
	node, err := tr.Find("redaction:projects./tmp/we-ws.policy")
	if err != nil || node == nil || node.Kind != menu.KindOption {
		t.Fatalf("find absolute path leaf = %+v err=%v", node, err)
	}
	if _, err := tr.AddSection("redaction:projects", "bad:id", "Bad", ""); err == nil {
		t.Fatal("colon in node id accepted")
	}
	if _, err := tr.AddSection("redaction:projects", "bad id", "Bad", ""); err == nil {
		t.Fatal("space in node id accepted")
	}
}

func TestSessionNavigationCycleEnterBackCancel(t *testing.T) {
	tr := testTree(t)
	src := &fakeSource{}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	v := s.View()
	if v.Path != "" || len(v.Items) != 2 || v.Items[0].Value != "config" || v.Items[1].Value != "models" {
		t.Fatalf("root view = %+v", v)
	}
	// TAB cycles candidates and wraps without closing or adding spaces.
	v = s.Cycle(true)
	if v.Selected != 0 || v.Items[0].Selected == false || v.Position != "(1/2)" {
		t.Fatalf("cycle 1 = %+v", v)
	}
	v = s.Cycle(true)
	if v.Selected != 1 || v.Position != "(2/2)" {
		t.Fatalf("cycle 2 = %+v", v)
	}
	v = s.Cycle(true)
	if v.Selected != 0 {
		t.Fatalf("cycle wrap = %+v", v)
	}
	v = s.Cycle(false)
	if v.Selected != 1 {
		t.Fatalf("cycle back wrap = %+v", v)
	}
	// Filter resets cycle and narrows children.
	v = s.Input("conf")
	if len(v.Items) != 1 || v.Items[0].Value != "config" || v.Selected != -1 {
		t.Fatalf("filter view = %+v", v)
	}
	v, err = s.Enter()
	if err != nil || v.Path != "config" || len(v.Items) != 2 {
		t.Fatalf("enter config = %+v err=%v", v, err)
	}
	v, err = s.Enter() // defaults to first child theme
	if err != nil || v.Path != "config:theme" || !v.Editing {
		t.Fatalf("enter theme = %+v err=%v", v, err)
	}
	v = s.Back()
	if v.Editing || v.Path != "config" {
		t.Fatalf("back from edit = %+v", v)
	}
	v = s.Back()
	if v.Path != "" {
		t.Fatalf("back to root = %+v", v)
	}
	if src.sets != 0 {
		t.Fatalf("navigation called Set %d times", src.sets)
	}
}

func TestSessionOptionCyclesChoicesAndFailClosed(t *testing.T) {
	tr := testTree(t)
	src := &fakeSource{
		values: map[string]string{"config:theme": "dark"},
		choices: map[string][]menu.Choice{
			"config:theme": {{Value: "dark", Label: "Dark"}, {Value: "light", Label: "Light"}, {Value: "pi", Label: "Pi"}},
		},
	}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Goto("config:theme"); err != nil {
		t.Fatal(err)
	}
	v, err := s.Enter()
	if err != nil || !v.Editing || v.Input != "dark" || len(v.Items) != 3 {
		t.Fatalf("enter theme = %+v err=%v", v, err)
	}
	v = s.Cycle(true)
	if v.Input != "light" || v.Selected != 1 {
		t.Fatalf("cycle choices = %+v", v)
	}
	v = s.Cycle(true)
	if v.Input != "pi" {
		t.Fatalf("cycle choices 2 = %+v", v)
	}
	v, err = s.Submit()
	if err != nil || src.sets != 1 || src.values["config:theme"] != "pi" || v.Done {
		t.Fatalf("submit = %+v err=%v src=%+v", v, err, src)
	}
	// Invalid value is fail-closed and remains in editing state.
	src.failSet = true
	v, _ = s.Enter()
	_ = v
	v = s.Input("bogus")
	v, err = s.Submit()
	if err == nil || !strings.Contains(err.Error(), "validation failed") {
		t.Fatalf("invalid submit err = %v", err)
	}
	if !v.Editing || v.Error == "" || src.values["config:theme"] != "pi" {
		t.Fatalf("fail-closed view = %+v", v)
	}
	// Cancel/Back never call Set.
	before := src.sets
	_ = s.Back()
	_ = s.Cancel()
	if src.sets != before {
		t.Fatalf("cancel called Set")
	}
}

func TestSessionSensitiveAndSelectionAndOperation(t *testing.T) {
	tr := testTree(t)
	if _, err := tr.AddBranch("auth", "Auth", "credentials"); err != nil {
		t.Fatal(err)
	}
	sec, err := tr.AddOption("auth", "api-key", "API key", "", menu.ValueSecret)
	if err != nil {
		t.Fatal(err)
	}
	sec.Sensitive = true
	src := &fakeSource{
		values: map[string]string{},
		choices: map[string][]menu.Choice{
			"models:pick": {{Value: "p1/m1", Description: "current", Current: true}, {Value: "p2/m2", Description: "other"}},
		},
	}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Goto(sec.Path); err != nil {
		t.Fatal(err)
	}
	_, _ = s.Enter()
	v := s.Input("top-secret-value")
	if !v.Sensitive || v.Input != "" || strings.Contains(fmt.Sprintf("%+v", v), "top-secret-value") {
		t.Fatalf("secret leaked in view: %+v", v)
	}
	_, err = s.Submit()
	if err != nil || src.values["auth:api-key"] != "top-secret-value" {
		t.Fatalf("secret submit err=%v", err)
	}
	v = s.View()
	if strings.Contains(fmt.Sprintf("%+v", v), "top-secret-value") {
		t.Fatalf("secret leaked after submit: %+v", v)
	}

	if _, err := s.Goto("models:pick"); err != nil {
		t.Fatal(err)
	}
	v, err = s.Enter()
	if err != nil || !v.Editing || len(v.Items) != 2 {
		t.Fatalf("pick enter = %+v err=%v", v, err)
	}
	v = s.Cycle(true)
	v = s.Input("p2")
	v, err = s.Submit()
	if err != nil || src.selects != 1 || src.lastVal != "p2/m2" || !v.Done {
		t.Fatalf("select = %+v err=%v src=%+v", v, err, src)
	}

	if _, err := s.Goto("models:calibrate"); err != nil {
		t.Fatal(err)
	}
	v, err = s.Enter()
	if err != nil || src.actions != 1 || !v.Done {
		t.Fatalf("operation = %+v err=%v actions=%d", v, err, src.actions)
	}
}

func TestSessionUnsetAndDirectSelect(t *testing.T) {
	tr := testTree(t)
	src := &fakeSource{values: map[string]string{"config:theme": "dark"}}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Goto("config:theme"); err != nil {
		t.Fatal(err)
	}
	if _, err := s.Unset(); err != nil || src.unsets != 1 {
		t.Fatalf("unset err=%v unsets=%d", err, src.unsets)
	}
}

func FuzzResolve(f *testing.F) {
	for _, s := range []string{"", "/", "config", "config:theme", "/lang", "a:b.c", "::", "../x"} {
		f.Add(s)
	}
	tr := menu.NewTree()
	_, _ = tr.AddBranch("config", "Configuration", "")
	_, _ = tr.AddOption("config", "theme", "Theme", "", menu.ValueEnum)
	_ = tr.AddAlias("/theme", "config:theme")
	f.Fuzz(func(t *testing.T, token string) {
		_, _ = tr.Resolve(token)
		_, _ = tr.ResolveAlias(token)
		_ = menu.NormalizeToken(token)
	})
}

type featureSource struct {
	fakeSource
	childrenPath string
	formPath     string
	actionPath   string
	actionArgs   []string
	err          error
}

func (f *featureSource) Children(path string) ([]menu.Node, error) {
	f.childrenPath = path
	return []menu.Node{{ID: " "}, {ID: "current", Description: "Installed version", ValueKind: menu.ValueString}}, f.err
}

func (f *featureSource) Form(path string) (*menu.Form, error) {
	f.formPath = path
	if f.err != nil {
		return nil, f.err
	}
	return &menu.Form{Path: path, Title: "Calibration", Steps: []menu.Step{{ID: "level", ValueKind: menu.ValueInt}}}, nil
}

func (f *featureSource) RunActionArgs(path string, args []string) (string, error) {
	f.actionPath, f.actionArgs = path, args
	return "calibrated", f.err
}

func TestSessionDynamicChildrenAndRoot(t *testing.T) {
	tr := testTree(t)
	branch, err := tr.AddBranch("versions", "Versions", "")
	if err != nil {
		t.Fatal(err)
	}
	src := &featureSource{fakeSource: fakeSource{values: map[string]string{"versions:current": "1.2"}}}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	v, err := s.Goto("versions")
	if err != nil || v.Path != "versions" || src.childrenPath != "versions" || len(v.Items) != 1 || v.Items[0] != (menu.Item{Value: "current", Label: "current", Description: "Installed version", Index: 1, Total: 1}) {
		t.Fatalf("dynamic branch = %+v, %v; provider path = %q", v, err, src.childrenPath)
	}
	if s.Tree() != tr || s.Current() != branch || s.CandidateCount() != 1 {
		t.Fatalf("unexpected tree/current/count: %p, %p, %d", s.Tree(), s.Current(), s.CandidateCount())
	}
	if v := s.Input("not present"); len(v.Items) != 0 || v.Selected != -1 {
		t.Fatalf("unmatched filter = %+v", v)
	}
	if v, err := s.Enter(); err != nil || v.Path != "versions" || len(v.Items) != 0 || v.Editing {
		t.Fatalf("enter without candidates = %+v, %v", v, err)
	}
	if v := s.Cycle(false); v.Selected != -1 || v.Position != "" {
		t.Fatalf("cycle without candidates = %+v", v)
	}
	if v := s.Input(" INSTALLED "); len(v.Items) != 1 || v.Items[0].Value != "current" {
		t.Fatalf("filter by description = %+v", v)
	}
	v, err = s.Enter()
	if err != nil || v.Path != "versions:current" || v.Kind != menu.KindOption || !v.Editing || v.Input != "1.2" || v.Prompt != v.Path || strings.Join(v.Breadcrumb, "/") != "Versions/current" {
		t.Fatalf("dynamic option = %+v, %v", v, err)
	}
	if s.Current().Parent != branch || len(branch.Children) != 0 {
		t.Fatal("dynamic option has wrong parent or mutated the static tree")
	}
	if v := s.Root(); v.Path != "" || v.Editing || v.Input != "" || v.Selected != -1 || len(v.Items) != 3 || src.sets != 0 {
		t.Fatalf("reset to root = %+v, Set calls = %d", v, src.sets)
	}
	src.err = errors.New("versions unavailable")
	if v, err := s.Goto("versions"); err != nil || v.Path != "versions" || len(v.Items) != 0 {
		t.Fatalf("failed provider returned candidates: %+v, %v", v, err)
	}
}

func TestSessionOperationFormAndDispatch(t *testing.T) {
	const path = "models:calibrate"
	tr := testTree(t)
	src := &featureSource{}
	s, err := menu.NewSession(tr, src)
	if err != nil {
		t.Fatal(err)
	}
	if v, err := s.Select(path); err != nil || v.Path != path || v.Editing || v.Done || src.actionPath != "" {
		t.Fatalf("direct navigation ran operation: %+v, %v; dispatch path = %q", v, err, src.actionPath)
	}
	form, err := s.Form()
	if err != nil || form == nil || form.Path != path || form.Title != "Calibration" || len(form.Steps) != 1 || form.Steps[0].ID != "level" || form.Steps[0].ValueKind != menu.ValueInt || src.formPath != path {
		t.Fatalf("form = %+v, %v; provider path = %q", form, err, src.formPath)
	}
	src.err = errors.New("operation unavailable")
	if form, err := s.Form(); form != nil || !errors.Is(err, src.err) {
		t.Errorf("unavailable form = %+v, %v", form, err)
	}
	if v, err := s.Submit(); !errors.Is(err, src.err) || v.Path != path || v.Error != src.err.Error() || v.Done || v.Message != "" {
		t.Fatalf("failed operation = %+v, %v", v, err)
	}
	src.err = nil
	if v, err := s.Enter(); err != nil || v.Path != path || v.Error != "" || !v.Done || v.Message != "calibrated" {
		t.Fatalf("operation = %+v, %v", v, err)
	}
	if src.actionPath != path || src.actionArgs != nil || src.actions != 0 || src.sets != 0 {
		t.Fatalf("unexpected action dispatch: %+v", src)
	}
}

func TestSessionDirectSelectByAlias(t *testing.T) {
	const path = "config:ui.lang"
	src := &fakeSource{values: map[string]string{path: "en"}}
	s, err := menu.NewSession(testTree(t), src)
	if err != nil {
		t.Fatal(err)
	}
	if form, err := s.Form(); form != nil || !errors.Is(err, menu.ErrNotFound) {
		t.Errorf("form without provider = %+v, %v", form, err)
	}
	if v, err := s.Select("/lang"); err != nil || v.Path != path || !v.Editing || v.Input != "en" || src.sets != 0 {
		t.Fatalf("direct alias select = %+v, %v; Set calls = %d", v, err, src.sets)
	}
	if v, err := s.Select("missing"); err == nil || err.Error() != `menu: unknown path "missing"` || v.Path != path || !v.Editing || v.Error != err.Error() || src.sets != 0 {
		t.Fatalf("direct select of unknown path = %+v, %v; Set calls = %d", v, err, src.sets)
	}
	if v := s.Input("ru"); v.Input != "ru" || v.Error != "" || !v.Editing {
		t.Fatalf("replacement input = %+v", v)
	}
	if v, err := s.Enter(); err != nil || v.Editing || v.Error != "" || v.Message != "applied: "+path || src.sets != 1 || src.values[path] != "ru" {
		t.Fatalf("apply alias edit = %+v, %v; source = %+v", v, err, src)
	}
}

// EOF: "menu_test.go"
