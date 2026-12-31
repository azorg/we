// File: "service.go"

package perm

import (
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	yaml "github.com/goccy/go-yaml"
)

// DefaultDir returns the agent directory (WE_AGENT_DIR or ~/.we).
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return dir
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return DefaultAgentDirName
	}
	return filepath.Join(home, ".we")
}

// StorePath returns the permission store path in dir. Existing stores are
// reused in YAML-first order (permissions.yaml/.yml/.json); new stores
// default to YAML (permissions.yaml).
func StorePath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	for _, name := range []string{DefaultPermissionsFile, PermissionsAltYAMLFile, PermissionsJSONFile} {
		path := filepath.Join(dir, name)
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return path
		}
	}
	return filepath.Join(dir, DefaultPermissionsFile)
}

// File is the persistent permission store format.
type File struct {
	Version  int                     `json:"version" yaml:"version"`
	Projects map[string]ProjectRules `json:"projects,omitempty" yaml:"projects,omitempty"`
	User     ProjectRules            `json:"user" yaml:"user"`
}

// ProjectRules is the rule list for a workspace or the user scope.
type ProjectRules struct {
	Rules []Rule `json:"rules" yaml:"rules"`
}

// CanonicalWorkspace resolves a workspace path to a canonical absolute path
// (following symlinks where the path already exists).
func CanonicalWorkspace(path string) (string, error) {
	if strings.TrimSpace(path) == "" {
		wd, err := os.Getwd()
		if err != nil {
			return "", err
		}
		path = wd
	}
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if resolved, err := filepath.EvalSymlinks(abs); err == nil {
		abs = resolved
	} else if parent, perr := filepath.EvalSymlinks(filepath.Dir(abs)); perr == nil {
		abs = filepath.Join(parent, filepath.Base(abs))
	}
	return filepath.Clean(abs), nil
}

// Service manages session, project, and user permission rules.
type Service struct {
	// Dir is the agent directory holding the permission store (permissions.yaml, or permissions.json as the second format).
	Dir string

	// Workspace is the canonical absolute workspace root.
	Workspace string

	mu           sync.Mutex
	sessionRules []Rule

	// memory holds the persisted-scope rules of a test service; nil means
	// the store is the file in Dir.
	memory *File
}

// NewService creates a Service for dir and workspace.
func NewService(dir, workspace string) (*Service, error) {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	ws, err := CanonicalWorkspace(workspace)
	if err != nil {
		return nil, err
	}
	return &Service{Dir: dir, Workspace: ws}, nil
}

// SetWorkspace switches the canonical workspace used for subsequent
// permission decisions without replacing the service pointer. Callers MUST
// NOT switch while an agent run is using the service.
func (s *Service) SetWorkspace(workspace string) error {
	if s == nil {
		return errors.New("perm: nil service")
	}
	ws, err := CanonicalWorkspace(workspace)
	if err != nil {
		return err
	}
	s.mu.Lock()
	s.Workspace = ws
	s.mu.Unlock()
	return nil
}

// NewSessionService creates an in-memory Service for tests. It keeps project
// and user rules in memory and never reads or writes the user permission store.
func NewSessionService(workspace string) *Service {
	ws, err := CanonicalWorkspace(workspace)
	if err != nil {
		ws = filepath.Clean(workspace)
	}
	return &Service{
		Workspace: ws,
		memory:    &File{Version: permissionStoreVersion, Projects: map[string]ProjectRules{}},
	}
}

// cloneFile returns a deep copy of a permission store file so an in-memory
// service can hand out rules without sharing slices with the store.
func cloneFile(f File) File {
	out := File{
		Version:  f.Version,
		Projects: make(map[string]ProjectRules, len(f.Projects)),
		User:     ProjectRules{Rules: append([]Rule(nil), f.User.Rules...)},
	}
	for ws, pr := range f.Projects {
		out.Projects[ws] = ProjectRules{Rules: append([]Rule(nil), pr.Rules...)}
	}
	return out
}

// storeFileCache holds the parsed user store. Entries are validated by file
// size and modification time on every lookup, and saveFile invalidates the
// entry explicitly; any change to the permissions file reloads it.
type storeFileCacheEntry struct {
	modTime time.Time
	size    int64
	file    File
}

// projectLocalCache holds parsed project-local .we/permissions.yaml rules.
// The project file is read-only for we (W-REQ-14), so there is no save-side
// invalidation: every lookup revalidates size and modification time, and any
// external change reloads the file.
type projectLocalCacheEntry struct {
	modTime time.Time
	size    int64
	rules   []Rule
}

var storeFileCache = struct {
	sync.Mutex
	entries map[string]storeFileCacheEntry
}{entries: map[string]storeFileCacheEntry{}}

var projectLocalCache = struct {
	sync.Mutex
	entries map[string]projectLocalCacheEntry
}{entries: map[string]projectLocalCacheEntry{}}

const storeFileCacheLimit = 8

const projectLocalCacheLimit = 8

func cachedProjectLocal(path string, info os.FileInfo) ([]Rule, bool) {
	projectLocalCache.Lock()
	defer projectLocalCache.Unlock()
	entry, ok := projectLocalCache.entries[path]
	if !ok || entry.size != info.Size() || !entry.modTime.Equal(info.ModTime()) {
		return nil, false
	}
	return append([]Rule(nil), entry.rules...), true
}

func rememberProjectLocal(path string, info os.FileInfo, rules []Rule) {
	if info == nil {
		return
	}
	projectLocalCache.Lock()
	defer projectLocalCache.Unlock()
	if _, exists := projectLocalCache.entries[path]; !exists && len(projectLocalCache.entries) >= projectLocalCacheLimit {
		for key := range projectLocalCache.entries {
			delete(projectLocalCache.entries, key)
			break
		}
	}
	projectLocalCache.entries[path] = projectLocalCacheEntry{modTime: info.ModTime(), size: info.Size(), rules: append([]Rule(nil), rules...)}
}

func cachedStoreFile(path string, info os.FileInfo) (File, bool) {
	storeFileCache.Lock()
	defer storeFileCache.Unlock()
	entry, ok := storeFileCache.entries[path]
	if !ok || entry.size != info.Size() || !entry.modTime.Equal(info.ModTime()) {
		return File{}, false
	}
	return cloneFile(entry.file), true
}

func rememberStoreFile(path string, info os.FileInfo, f File) {
	if info == nil {
		return
	}
	storeFileCache.Lock()
	defer storeFileCache.Unlock()
	if _, exists := storeFileCache.entries[path]; !exists && len(storeFileCache.entries) >= storeFileCacheLimit {
		for key := range storeFileCache.entries {
			delete(storeFileCache.entries, key)
			break
		}
	}
	storeFileCache.entries[path] = storeFileCacheEntry{modTime: info.ModTime(), size: info.Size(), file: cloneFile(f)}
}

func forgetStoreFile(path string) {
	storeFileCache.Lock()
	delete(storeFileCache.entries, path)
	storeFileCache.Unlock()
}

func (s *Service) loadFile() (File, error) {
	if s.memory != nil {
		f := cloneFile(*s.memory)
		if f.Version == 0 {
			f.Version = permissionStoreVersion
		}
		if f.Projects == nil {
			f.Projects = map[string]ProjectRules{}
		}
		return f, nil
	}
	path := StorePath(s.Dir)
	if info, err := os.Stat(path); err == nil {
		if f, ok := cachedStoreFile(path, info); ok {
			return f, nil
		}
	}
	// #nosec G304 -- permissions file path under the fixed user/project store
	file, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return File{Version: permissionStoreVersion, Projects: map[string]ProjectRules{}}, nil
		}
		return File{}, fmt.Errorf("perm: read %s: %w", path, err)
	}
	defer func() { _ = file.Close() }()
	info, statErr := file.Stat()
	data, err := io.ReadAll(file)
	if err != nil {
		return File{}, fmt.Errorf("perm: read %s: %w", path, err)
	}
	var f File
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &f); err != nil {
			return File{}, fmt.Errorf("perm: decode %s: %w", path, err)
		}
	} else {
		if err := yaml.Unmarshal(data, &f); err != nil {
			return File{}, fmt.Errorf("perm: decode %s: %w", path, err)
		}
	}
	if f.Version == 0 {
		f.Version = permissionStoreVersion
	}
	if f.Projects == nil {
		f.Projects = map[string]ProjectRules{}
	}
	if statErr == nil {
		rememberStoreFile(path, info, f)
	}
	return f, nil
}

func (s *Service) saveFile(f File) error {
	f.Version = permissionStoreVersion
	if f.Projects == nil {
		f.Projects = map[string]ProjectRules{}
	}
	if s.memory != nil {
		cp := cloneFile(f)
		s.memory = &cp
		return nil
	}
	path := StorePath(s.Dir)
	if err := os.MkdirAll(filepath.Dir(path), permissionDirPerm); err != nil {
		return fmt.Errorf("perm: mkdir: %w", err)
	}
	var data []byte
	var err error
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		data, err = json.MarshalIndent(f, "", "  ")
		if err != nil {
			return err
		}
		data = append(data, '\n')
	} else {
		data, err = yaml.Marshal(f)
		if err != nil {
			return err
		}
		if len(data) == 0 || data[len(data)-1] != '\n' {
			data = append(data, '\n')
		}
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, permissionFilePerm); err != nil {
		return err
	}
	if err := os.Chmod(tmp, permissionFilePerm); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	if err := os.Rename(tmp, path); err != nil {
		_ = os.Remove(tmp)
		return err
	}
	forgetStoreFile(path)
	return nil
}

// ParseScope validates a scope string.
func ParseScope(value string) (Scope, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "once":
		return Once, nil
	case "session":
		return Session, nil
	case "project", "":
		return Project, nil
	case "user", "global":
		return User, nil
	default:
		return "", fmt.Errorf("perm: invalid scope %q (once|session|project|user)", value)
	}
}

// ParseEffect validates an effect string.
func ParseEffect(value string) (Effect, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "allow":
		return Allow, nil
	case "ask":
		return Ask, nil
	case "deny":
		return Deny, nil
	default:
		return "", fmt.Errorf("perm: invalid effect %q (allow|ask|deny)", value)
	}
}

// ParseMode validates a permission mode string. The short directives
// "read-all" (alias ask) and "all" (alias full-access) normalize to the
// canonical mode values.
func ParseMode(value string) (Mode, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "", "chat":
		return ModeChat, nil
	case "ask", "read-all", "read_all", "readall":
		return ModeAsk, nil
	case "accept-edits", "acceptedits":
		return ModeAcceptEdits, nil
	case "full-access", "fullaccess", "yolo", "auto", "all":
		return ModeFullAccess, nil
	default:
		return "", fmt.Errorf("perm: invalid mode %q (chat|ask|read-all|accept-edits|full-access|all)", value)
	}
}

// ParseDirective parses a permission directive name (read-all or all).
func ParseDirective(value string) (Directive, bool) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "read-all", "read_all", "readall":
		return Directive{
			Name:     DirectiveReadAll,
			Tools:    []string{"read", "grep", "find", "ls", "idx", "handbook"},
			Resource: DirectiveResource,
		}, true
	case "all":
		return Directive{
			Name:     DirectiveAll,
			Tools:    []string{"read", "write", "edit", "bash", "grep", "find", "ls", "idx", "handbook"},
			Resource: DirectiveResource,
		}, true
	default:
		return Directive{}, false
	}
}

func newRuleID() string {
	var b [ruleIDBytes]byte
	if _, err := rand.Read(b[:]); err != nil {
		return fallbackRuleID
	}
	return "r-" + hex.EncodeToString(b[:])
}

// Grant adds a rule for tool/resource/effect in scope.
func (s *Service) Grant(scope Scope, tool, resource string, effect Effect) (Rule, error) {
	if s == nil {
		return Rule{}, errors.New("perm: nil service")
	}
	tool = strings.TrimSpace(tool)
	if tool == "" {
		return Rule{}, errors.New("perm: tool is required")
	}
	if strings.TrimSpace(resource) == "" {
		resource = defaultRuleResource
	}
	effect = Effect(strings.ToLower(strings.TrimSpace(string(effect))))
	switch effect {
	case Allow, Ask, Deny:
	default:
		return Rule{}, fmt.Errorf("perm: invalid effect %q", effect)
	}
	rule := Rule{
		ID:       newRuleID(),
		Tool:     tool,
		Resource: resource,
		Effect:   effect,
		Scope:    scope,
		Created:  time.Now().UTC().Format(time.RFC3339),
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch scope {
	case Once:
		return rule, nil
	case Session:
		s.sessionRules = append(s.sessionRules, rule)
		return rule, nil
	case Project, User:
		f, err := s.loadFile()
		if err != nil {
			return Rule{}, err
		}
		if scope == Project {
			// A project-local .we policy may only narrow; project grants are
			// stored centrally in the user-owned file.
			pr := f.Projects[s.Workspace]
			pr.Rules = append(pr.Rules, rule)
			f.Projects[s.Workspace] = pr
		} else {
			f.User.Rules = append(f.User.Rules, rule)
		}
		if err := s.saveFile(f); err != nil {
			return Rule{}, err
		}
		return rule, nil
	default:
		return Rule{}, fmt.Errorf("perm: invalid scope %q", scope)
	}
}

// GrantDirective adds all rules of a permission directive (read-all or all)
// atomically to scope. An empty resource uses the directive's recursive
// default ("**": all files and subdirectories). It returns the added rules.
func (s *Service) GrantDirective(scope Scope, directive, resource string, effect Effect) ([]Rule, error) {
	if s == nil {
		return nil, errors.New("perm: nil service")
	}
	dir, ok := ParseDirective(directive)
	if !ok {
		return nil, fmt.Errorf("perm: unknown permission directive %q (read-all|all)", directive)
	}
	resource = strings.TrimSpace(resource)
	if resource == "" {
		resource = dir.Resource
	}
	effect = Effect(strings.ToLower(strings.TrimSpace(string(effect))))
	switch effect {
	case Allow, Ask, Deny:
	default:
		return nil, fmt.Errorf("perm: invalid effect %q", effect)
	}
	now := time.Now().UTC().Format(time.RFC3339)
	rules := make([]Rule, 0, len(dir.Tools))
	for _, tool := range dir.Tools {
		rules = append(rules, Rule{
			ID:       newRuleID(),
			Tool:     tool,
			Resource: resource,
			Effect:   effect,
			Scope:    scope,
			Created:  now,
		})
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	switch scope {
	case Once:
		return rules, nil
	case Session:
		s.sessionRules = append(s.sessionRules, rules...)
		return rules, nil
	case Project, User:
		f, err := s.loadFile()
		if err != nil {
			return nil, err
		}
		if scope == Project {
			pr := f.Projects[s.Workspace]
			pr.Rules = append(pr.Rules, rules...)
			f.Projects[s.Workspace] = pr
		} else {
			f.User.Rules = append(f.User.Rules, rules...)
		}
		if err := s.saveFile(f); err != nil {
			return nil, err
		}
		return rules, nil
	default:
		return nil, fmt.Errorf("perm: invalid scope %q", scope)
	}
}

// RevokeDirective removes the rules created by a permission directive in scope
// (empty scope searches all scopes). A custom resource pattern may be given;
// empty uses the directive default ("**"). It returns the number removed.
func (s *Service) RevokeDirective(scope Scope, directive, resource string) (int, error) {
	if s == nil {
		return 0, errors.New("perm: nil service")
	}
	dir, ok := ParseDirective(directive)
	if !ok {
		return 0, fmt.Errorf("perm: unknown permission directive %q (read-all|all)", directive)
	}
	resource = strings.TrimSpace(resource)
	if resource == "" {
		resource = dir.Resource
	}
	removed := 0
	for _, tool := range dir.Tools {
		n, err := s.Revoke(scope, "", tool, resource)
		removed += n
		if err != nil {
			return removed, err
		}
	}
	return removed, nil
}

// Revoke removes rules matching id or tool/resource across the given scope
// (empty scope searches all scopes). It returns the number removed.
func (s *Service) Revoke(scope Scope, id, tool, resource string) (int, error) {
	if s == nil {
		return 0, errors.New("perm: nil service")
	}
	id = strings.TrimSpace(id)
	tool = strings.TrimSpace(tool)
	resource = strings.TrimSpace(resource)
	if id == "" && tool == "" {
		return 0, errors.New("perm: revoke requires id or tool")
	}
	match := func(r Rule) bool {
		if id != "" {
			return r.ID == id
		}
		if r.Tool != tool {
			return false
		}
		if resource != "" && r.Resource != resource {
			return false
		}
		return true
	}
	all := scope == ""
	removed := 0
	s.mu.Lock()
	defer s.mu.Unlock()
	if all || scope == Session {
		kept := s.sessionRules[:0]
		for _, r := range s.sessionRules {
			if match(r) {
				removed++
				continue
			}
			kept = append(kept, r)
		}
		s.sessionRules = kept
	}
	if all || scope == Project || scope == User {
		f, err := s.loadFile()
		if err != nil {
			return removed, err
		}
		changed := false
		if all || scope == Project {
			pr := f.Projects[s.Workspace]
			kept := pr.Rules[:0]
			for _, r := range pr.Rules {
				if match(r) {
					removed++
					changed = true
					continue
				}
				kept = append(kept, r)
			}
			pr.Rules = kept
			if len(pr.Rules) == 0 {
				delete(f.Projects, s.Workspace)
			} else {
				f.Projects[s.Workspace] = pr
			}
		}
		if all || scope == User {
			kept := f.User.Rules[:0]
			for _, r := range f.User.Rules {
				if match(r) {
					removed++
					changed = true
					continue
				}
				kept = append(kept, r)
			}
			f.User.Rules = kept
		}
		if changed {
			if err := s.saveFile(f); err != nil {
				return removed, err
			}
		}
	}
	return removed, nil
}

// Reset removes all rules in scope for the current workspace (scope empty or
// "all" resets session, project workspace entry, and user rules).
func (s *Service) Reset(scope Scope) (int, error) {
	if s == nil {
		return 0, errors.New("perm: nil service")
	}
	removed := 0
	s.mu.Lock()
	defer s.mu.Unlock()
	all := scope == "" || scope == Scope("all")
	if all || scope == Session {
		removed += len(s.sessionRules)
		s.sessionRules = nil
	}
	if all || scope == Project || scope == User {
		f, err := s.loadFile()
		if err != nil {
			return removed, err
		}
		changed := false
		if all || scope == Project {
			if pr, ok := f.Projects[s.Workspace]; ok {
				removed += len(pr.Rules)
				delete(f.Projects, s.Workspace)
				changed = true
			}
		}
		if all || scope == User {
			if len(f.User.Rules) > 0 {
				removed += len(f.User.Rules)
				f.User.Rules = nil
				changed = true
			}
		}
		if changed {
			if err := s.saveFile(f); err != nil {
				return removed, err
			}
		}
	}
	return removed, nil
}

// loadProjectLocal loads .we/permissions.yaml (or .json as the second format)
// in the workspace, accepting only deny/ask rules (project files may narrow,
// never widen).
func (s *Service) loadProjectLocal() []Rule {
	var path string
	var info os.FileInfo
	for _, name := range []string{DefaultPermissionsFile, PermissionsAltYAMLFile, PermissionsJSONFile} {
		cand := filepath.Join(s.Workspace, ".we", name)
		if st, err := os.Stat(cand); err == nil && !st.IsDir() {
			path, info = cand, st
			break
		}
	}
	if path == "" {
		return nil
	}
	if rules, ok := cachedProjectLocal(path, info); ok {
		return rules
	}
	// #nosec G304 -- permissions file path under the fixed user/project store
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var doc struct {
		Rules []Rule `json:"rules" yaml:"rules"`
	}
	if strings.HasSuffix(strings.ToLower(path), ".json") {
		if err := json.Unmarshal(data, &doc); err != nil {
			return nil
		}
	} else {
		if err := yaml.Unmarshal(data, &doc); err != nil {
			return nil
		}
	}
	var out []Rule
	for _, r := range doc.Rules {
		e := Effect(strings.ToLower(strings.TrimSpace(string(r.Effect))))
		if e != Deny && e != Ask {
			continue // allow rules in a project file are ignored
		}
		r.Effect = e
		r.Scope = Project
		r.Source = "project-file"
		out = append(out, r)
	}
	rememberProjectLocal(path, info, out)
	return out
}

// List returns all effective rules for the current workspace.
func (s *Service) List() ([]ListEntry, error) {
	if s == nil {
		return nil, nil
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	var out []ListEntry
	add := func(scope Scope, source string, rules []Rule) {
		for _, r := range rules {
			r.Scope = scope
			r.Source = source
			out = append(out, ListEntry{Rule: r, Workspace: s.Workspace})
		}
	}
	add(Session, "session", append([]Rule(nil), s.sessionRules...))
	f, err := s.loadFile()
	if err != nil {
		return nil, err
	}
	if pr, ok := f.Projects[s.Workspace]; ok {
		add(Project, "project", pr.Rules)
	}
	add(User, "user", f.User.Rules)
	add(Project, "project-file", s.loadProjectLocal())
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Source != out[j].Source {
			return out[i].Source < out[j].Source
		}
		if out[i].Tool != out[j].Tool {
			return out[i].Tool < out[j].Tool
		}
		return out[i].Resource < out[j].Resource
	})
	return out, nil
}

// Decide evaluates all active rules for a tool call. Deny always wins over
// ask, and ask wins over allow. A rule with scope Once is never persisted.
// The last matching allow/ask/deny rule is reported for display.
func (s *Service) Decide(tool, resource string) (Effect, Rule, bool) {
	return s.decide(tool, resource, false)
}

// DecideExplicit applies the same deny and ask rules as Decide, but requires
// an exact allow with a stored rule identity. Wildcards cannot grant access.
func (s *Service) DecideExplicit(tool, resource string) (Effect, Rule, bool) {
	return s.decide(tool, resource, true)
}

func (s *Service) decide(tool, resource string, explicit bool) (Effect, Rule, bool) {
	if s == nil {
		return "", Rule{}, false
	}
	entries, err := s.List()
	if err != nil {
		return Deny, Rule{Tool: tool, Resource: resource, Effect: Deny, Source: "error"}, true
	}
	var denyRule, askRule, allowRule Rule
	hasDeny, hasAsk, hasAllow := false, false, false
	for _, e := range entries {
		r := e.Rule
		if !matchPattern(r.Tool, tool) || !matchPattern(r.Resource, resource) {
			continue
		}
		switch r.Effect {
		case Deny:
			denyRule, hasDeny = r, true
		case Ask:
			askRule, hasAsk = r, true
		case Allow:
			if !explicit || (r.Tool == tool && r.Resource == resource && r.ID != "") {
				allowRule, hasAllow = r, true
			}
		}
	}
	if hasDeny {
		return Deny, denyRule, true
	}
	if hasAsk {
		return Ask, askRule, true
	}
	if hasAllow {
		return Allow, allowRule, true
	}
	return "", Rule{}, false
}

// matchPattern matches a whole value using * (zero or more chars, including
// path separators) and ? (one char), case-insensitively on Windows. A
// trailing "/**" additionally matches the directory itself ("dir" and
// "dir/...").
func matchPattern(pattern, value string) bool {
	if pattern == "*" || pattern == "" && value == "" {
		return true
	}
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		if value == prefix || strings.HasPrefix(value, prefix+"/") {
			return true
		}
	}
	// Dynamic programming wildcard match: * matches any sequence, ? one char.
	p := []rune(pattern)
	v := []rune(value)
	dp := make([][]bool, len(p)+1)
	for i := range dp {
		dp[i] = make([]bool, len(v)+1)
	}
	dp[0][0] = true
	for i := 1; i <= len(p); i++ {
		if p[i-1] == '*' {
			dp[i][0] = dp[i-1][0]
		}
	}
	for i := 1; i <= len(p); i++ {
		for j := 1; j <= len(v); j++ {
			switch p[i-1] {
			case '*':
				dp[i][j] = dp[i-1][j] || dp[i][j-1]
			case '?':
				dp[i][j] = dp[i-1][j-1]
			default:
				dp[i][j] = dp[i-1][j-1] && p[i-1] == v[j-1]
			}
		}
	}
	return dp[len(p)][len(v)]
}

// EOF: "service.go"
