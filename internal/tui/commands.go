// File: "commands.go"

package tui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/compaction"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/version"
)

func (s *session) sessionShort() string {
	if s.sess != nil && s.sess.Header.ID != "" {
		id := s.sess.Header.ID
		if len(id) > 12 {
			id = id[:12]
		}
		if s.sess.Header.Name != "" {
			return s.sess.Header.Name + "(" + id + ")"
		}
		return id
	}
	return "memory"
}

func (s *session) helpText() string {
	lines := []string{s.tr("help.commands")}
	specs := s.commandRegistry()
	for _, category := range commandCategories {
		var parts []string
		for _, spec := range specs {
			if spec.Category == category {
				parts = append(parts, spec.Name)
			}
		}
		if len(parts) == 0 {
			continue
		}
		lines = append(lines, "  "+category+": "+strings.Join(parts, " "))
	}
	lines = append(lines, "", s.customCommandsHelp(), "",
		s.tr("help.editor_keys"),
		s.tr("help.editor_keys_2"),
		s.tr("help.editor_keys_3"),
		s.tr("help.help_hint"))
	return strings.Join(lines, "\n")
}

func (s *session) debugText() string {
	trustState := "ask"
	if s.projectTrusted() {
		trustState = "trusted"
	} else if s.opts.WorkDir != "" {
		if d, err := trust.Get(s.agentDir(), s.opts.WorkDir); err == nil && d == trust.Denied {
			trustState = "denied"
		}
	}
	redaction := "disabled"
	if s.redaction != nil && s.redaction.Enabled() {
		redaction = "enabled"
	}
	sessionID := "memory"
	if s.sess != nil && s.sess.Header.ID != "" {
		sessionID = s.sess.Header.ID
	}
	return strings.Join([]string{
		"debug:",
		"  version: " + version.BuildInfo(),
		"  model: " + s.modelRef,
		"  session: " + sessionID,
		"  cwd: " + s.opts.WorkDir,
		"  mode: " + string(s.mode),
		"  theme: " + s.themeName,
		"  thinking: " + s.thinking,
		"  redaction: " + redaction,
		"  scroll-lines: " + fmt.Sprintf("%d", s.scrollStep()),
		"  trust: " + trustState,
		"  skills: " + fmt.Sprintf("%d", len(s.skills)),
		"  prompts: " + fmt.Sprintf("%d", len(s.prompts)),
	}, "\n")
}

func (s *session) handleThinking(args []string) string {
	if len(args) == 0 {
		return "thinking: " + s.thinking + " (available: " + strings.Join(thinkingLevels, "|") + ")"
	}
	level := strings.ToLower(strings.TrimSpace(args[0]))
	for _, l := range thinkingLevels {
		if l == level {
			s.thinking = l
			s.emitExtension("thinking_level_select", map[string]any{
				"thinking": l, "model": s.effectiveModelRef(),
			})
			return "thinking: " + l
		}
	}
	return fmt.Sprintf("error: invalid thinking level %q (available: %s)", args[0], strings.Join(thinkingLevels, "|"))
}

func (s *session) handleScopedModels() string {
	rows := s.filteredModels()
	if len(rows) == 0 {
		return "models: none configured"
	}
	var lines []string
	lines = append(lines, "models:")
	for _, m := range rows {
		mark := " "
		if m.Ref == s.modelRef {
			mark = "*"
		}
		lines = append(lines, fmt.Sprintf("  %s %s (%s)", mark, m.Ref, m.API))
	}
	return strings.Join(lines, "\n")
}

func (s *session) clearExtensionSessionScope() {
	if f := s.opts.ExtensionSessionScope; f != nil {
		f("", s.opts.WorkDir, nil)
	}
}

func (s *session) publishExtensionSessionScope() {
	if f := s.opts.ExtensionSessionScope; f != nil {
		id := ""
		if s.store != nil && s.sess != nil {
			id = s.effectiveSessionID()
		}
		f(id, s.opts.WorkDir, s.history)
	}
}

func (s *session) handleNewSession() string {
	s.clearExtensionSessionScope()
	s.lastContext = 0
	s.history = nil
	s.syncPromptHistory()
	s.resetMainPromptPanel()
	s.resetScrollFollow()
	s.setWebTools(false)
	if s.store != nil {
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: s.opts.WorkDir, Model: s.modelRef}}
		s.pendingSessionID = sessionpkg.NewID()
	} else {
		s.pendingSessionID = ""
	}
	id, name := "", ""
	if s.sess != nil {
		id = s.effectiveSessionID()
		name = s.sess.Header.Name
	}
	s.publishExtensionSessionScope()
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": id, "name": name, "cwd": s.opts.WorkDir, "model": s.modelRef,
	})
	return "new session started (history cleared)"
}

func (s *session) handleWebCommand(args []string) string {
	if len(args) == 0 || strings.EqualFold(args[0], "status") {
		if s.webToolsEnabled {
			return "web tools: ON (web_search, web_fetch)"
		}
		return "web tools: OFF (default). Use /web on to enable web_search, web_fetch"
	}
	var enabled bool
	switch strings.ToLower(strings.TrimSpace(args[0])) {
	case "on", "enable":
		enabled = true
	case "off", "disable":
		enabled = false
	default:
		return "usage: /web on|off"
	}
	s.setWebTools(enabled)
	cur := s.ensureSession()
	if !enabled {
		cur.Custom = removeLastCustom(cur.Custom, sessionpkg.CustomWebToolsState)
	}
	if err := cur.SetWebToolsEnabled(enabled); err != nil {
		return "error: save web tools state: " + err.Error()
	}
	if s.store != nil {
		s.saveCurrentSession(context.Background())
	}
	if enabled {
		if s.busy {
			return "web tools ON: web_search + web_fetch enabled for this session and applied to the next model step of the current run (network permissions still apply)"
		}
		return "web tools ON: web_search + web_fetch enabled for this session (network permissions still apply)"
	}
	if s.busy {
		return "web tools OFF: web_search + web_fetch disabled for this session and removed from the next model step of the current run"
	}
	return "web tools OFF: web_search + web_fetch disabled for this session"
}

func removeLastCustom(entries []sessionpkg.CustomEntry, customType string) []sessionpkg.CustomEntry {
	out := make([]sessionpkg.CustomEntry, 0, len(entries))
	for _, e := range entries {
		if e.CustomType == customType {
			continue
		}
		out = append(out, e)
	}
	return out
}

// recordRunOutcome stores the typed run outcome in the current session so
// postmortem/recovery do not depend on the process transcript (ADR-0033).
func (s *session) recordRunOutcome(res core.Result) {
	if s.sess == nil || res.Outcome.Reason == "" {
		return
	}
	if err := s.sess.SetRunOutcome(res.Outcome); err != nil {
		s.sayService("warning: save run outcome: " + err.Error())
	}
}

// effectiveSessionID returns the saved session id or the reserved id of a
// new session before its first save.
func (s *session) effectiveSessionID() string {
	if s == nil {
		return ""
	}
	if s.sess != nil && s.sess.Header.ID != "" {
		return s.sess.Header.ID
	}
	return s.pendingSessionID
}

// applyPendingSessionID binds the reserved id to the session before saving,
// keeping session_start/session_info_changed and the saved file consistent.
func (s *session) applyPendingSessionID() {
	if s == nil || s.sess == nil || s.sess.Header.ID != "" || s.pendingSessionID == "" {
		return
	}
	s.sess.Header.ID = s.pendingSessionID
	s.pendingSessionID = ""
}

func (s *session) saveCurrentSession(ctx context.Context) {
	if s.store == nil || s.sess == nil {
		return
	}
	s.applyPendingSessionID()
	s.sess.Header.Cwd = s.opts.WorkDir
	s.sess.Header.Model = s.modelRef
	s.sess.Messages = s.history
	if err := s.store.Save(ctx, s.sess); err != nil {
		s.sayService("warning: save session: " + err.Error())
		return
	}
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": s.sess.Header.ID, "name": s.sess.Header.Name,
		"cwd": s.sess.Header.Cwd, "model": s.sess.Header.Model,
	})
}

func (s *session) sessionInfo() string {
	id := "memory"
	name := ""
	file := "in-memory (session store not configured)"
	created, updated := "", ""
	if s.store != nil {
		file = filepath.Join(s.store.Dir, "(unsaved until first message or /export)")
	}
	if s.sess != nil && s.sess.Header.ID != "" {
		id = s.sess.Header.ID
		name = s.sess.Header.Name
		created, updated = s.sess.Header.Created, s.sess.Header.Updated
		if s.store != nil {
			file = filepath.Join(s.store.Dir, id+".jsonl")
		}
	}
	lines := []string{
		"session: " + id,
		"file: " + file,
		"cwd: " + s.opts.WorkDir,
		"model: " + s.modelRef,
		"messages: " + fmt.Sprintf("%d", len(s.history)),
	}
	if name != "" {
		lines = append(lines, "name: "+name)
	}
	if created != "" {
		lines = append(lines, "created: "+created)
	}
	if updated != "" {
		lines = append(lines, "updated: "+updated)
	}
	return strings.Join(lines, "\n")
}

func (s *session) handleName(args []string) string {
	if len(args) == 0 {
		if s.sess != nil && s.sess.Header.Name != "" {
			return "name: " + s.sess.Header.Name
		}
		return "name: (unnamed)"
	}
	if s.sess == nil {
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: s.opts.WorkDir, Model: s.modelRef}}
	}
	s.sess.Header.Name = strings.Join(args, " ")
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": s.effectiveSessionID(), "name": s.sess.Header.Name,
		"cwd": s.sess.Header.Cwd, "model": s.modelRef,
	})
	return "name: " + s.sess.Header.Name
}

func (s *session) ensureSession() *sessionpkg.Session {
	if s.sess == nil {
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: s.opts.WorkDir, Model: s.modelRef}}
	}
	return s.sess
}

// switchWorkDir switches the session working directory to an existing
// directory, applies the host runtime callback, reloads workspace-dependent
// config/resources/trust/redaction and persists the session cwd.
func (s *session) switchWorkDir(target string) (string, error) {
	if s.busy {
		return "", errors.New("session is busy; wait for the current turn to finish")
	}
	canonical, err := perm.CanonicalWorkspace(target)
	if err != nil {
		return "", err
	}
	if canonical == s.opts.WorkDir {
		s.logicalWorkDir = target
		if s.sess != nil {
			s.sess.Header.Cwd = canonical
		}
		return canonical, nil
	}
	trusted := s.projectTrustedAt(canonical)
	if _, err := config.LoadWorkspace("", canonical, trusted); err != nil {
		return "", err
	}
	s.clearExtensionSessionScope()
	if s.opts.ChangeWorkDir != nil {
		if err := s.opts.ChangeWorkDir(canonical, trusted); err != nil {
			s.publishExtensionSessionScope()
			return "", err
		}
	}
	oldDir := s.opts.WorkDir
	s.opts.WorkDir = canonical
	if s.sess != nil {
		s.sess.Header.Cwd = canonical
	}
	if msg := s.reloadConfig(); strings.HasPrefix(msg, "error: ") {
		s.opts.WorkDir = oldDir
		if s.sess != nil {
			s.sess.Header.Cwd = oldDir
		}
		if s.opts.ChangeWorkDir != nil {
			_ = s.opts.ChangeWorkDir(oldDir, s.projectTrustedAt(oldDir))
		}
		_ = s.reloadConfig()
		s.publishExtensionSessionScope()
		return "", errors.New(strings.TrimPrefix(msg, "error: "))
	}
	s.logicalWorkDir = target
	s.publishExtensionSessionScope()
	if s.store != nil && s.sess != nil {
		s.saveCurrentSession(context.Background())
	} else {
		id, name := "", ""
		if s.sess != nil {
			id, name = s.effectiveSessionID(), s.sess.Header.Name
		}
		s.emitExtension("session_info_changed", map[string]any{
			"session_id": id, "name": name, "cwd": canonical, "model": s.modelRef,
		})
	}
	s.maybeTrustPrompt()
	return canonical, nil
}

// syncHostWorkDir propagates the current directory and trust decision to the
// host runtime after an interactive trust prompt decision.
func (s *session) syncHostWorkDir(trusted bool) {
	if s.opts.ChangeWorkDir == nil {
		return
	}
	s.clearExtensionSessionScope()
	if err := s.opts.ChangeWorkDir(s.opts.WorkDir, trusted); err != nil {
		s.sayService("warning: workdir: " + err.Error())
		return
	}
	s.publishExtensionSessionScope()
}

// takeHTMLFlag extracts the --html switch from session transfer arguments
// and returns the remaining positional arguments.
func takeHTMLFlag(args []string) ([]string, bool) {
	rest := make([]string, 0, len(args))
	asHTML := false
	for _, arg := range args {
		if arg == "--html" {
			asHTML = true
			continue
		}
		rest = append(rest, arg)
	}
	return rest, asHTML
}

func (s *session) handleExport(args []string) string {
	args, asHTML := takeHTMLFlag(args)
	if len(args) > 1 {
		return "usage: /export [--html] [path]"
	}
	if s.store == nil {
		return "error: session store not configured"
	}
	cur := s.ensureSession()
	cur.Header.Cwd = s.opts.WorkDir
	cur.Header.Model = s.modelRef
	cur.Messages = s.history
	s.applyPendingSessionID()
	if cur.Header.ID == "" {
		cur.Header.ID = sessionpkg.NewID()
	}
	if err := s.store.Save(context.Background(), cur); err != nil {
		return "error: " + err.Error()
	}
	var w *os.File
	var err error
	if len(args) > 0 {
		path := args[0]
		if !filepath.IsAbs(path) {
			path = filepath.Join(s.opts.WorkDir, path)
		}
		// #nosec G304 -- config/state path under the fixed agent config directory with O_NOFOLLOW
		w, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_EXCL|O_NOFOLLOW, configFilePerm)
		if err != nil {
			if errors.Is(err, os.ErrExist) {
				return "error: refusing to overwrite existing file: " + path
			}
			return "error: " + err.Error()
		}
		defer func() { _ = w.Close() }()
		lower := strings.ToLower(path)
		if asHTML || strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
			if err := sessionpkg.ExportHTML(cur, w); err != nil {
				return "error: " + err.Error()
			}
			return "session exported (html): " + path
		}
		if err := s.store.Export(context.Background(), cur.Header.ID, w); err != nil {
			return "error: " + err.Error()
		}
		return "session exported: " + path
	}
	// Without a path export to <id>.jsonl or <id>.html in the workspace,
	// matching the session file name stored in the session directory.
	ext := ".jsonl"
	if asHTML {
		ext = ".html"
	}
	path := filepath.Join(s.opts.WorkDir, cur.Header.ID+ext)
	// #nosec G304 -- config/state path under the fixed agent config directory with O_NOFOLLOW
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|O_NOFOLLOW, configFilePerm)
	if err != nil {
		return "error: " + err.Error()
	}
	defer func() { _ = f.Close() }()
	if asHTML {
		if err := sessionpkg.ExportHTML(cur, f); err != nil {
			return "error: " + err.Error()
		}
		return "session exported (html): " + path
	}
	if err := s.store.Export(context.Background(), cur.Header.ID, f); err != nil {
		return "error: " + err.Error()
	}
	return "session exported: " + path
}

func (s *session) handleImport(args []string) string {
	args, asHTML := takeHTMLFlag(args)
	if len(args) == 0 || len(args) > 1 {
		return "usage: /import [--html] <path>"
	}
	if s.store == nil {
		return "error: session store not configured"
	}
	path := args[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.opts.WorkDir, path)
	}
	format := ""
	if asHTML {
		format = sessionpkg.ImportFormatHTML
	}
	s.emitExtension("session_before_switch", map[string]any{"import": path, "workdir": s.opts.WorkDir})
	sess, err := s.store.ImportFormat(context.Background(), path, format, false)
	if err != nil {
		return "error: " + err.Error()
	}
	s.clearExtensionSessionScope()
	s.sess = sess
	s.pendingSessionID = ""
	s.lastContext = 0
	s.history = sess.Messages
	s.syncPromptHistory()
	s.resetMainPromptPanel()
	s.modelRef = sess.Header.Model
	s.setWebTools(sess.WebToolsEnabled())
	s.publishExtensionSessionScope()
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": sess.Header.ID, "name": sess.Header.Name,
		"cwd": s.opts.WorkDir, "model": s.modelRef,
	})
	return "session imported: " + sess.Header.ID + " (messages: " + fmt.Sprintf("%d", len(s.history)) + ")"
}

func (s *session) handleFork(kind string, args []string) string {
	keep := 0
	if kind == "fork" && len(args) > 0 {
		idx := 0
		if _, err := fmt.Sscanf(strings.TrimSpace(args[0]), "%d", &idx); err != nil {
			return "usage: /fork [message-index]"
		}
		if idx < 1 || idx > len(s.history) {
			return fmt.Sprintf("fork: message index out of range (1..%d)", len(s.history))
		}
		keep = idx
	}
	return s.forkSessionPrefix(kind, keep)
}

func (s *session) forkSessionPrefix(kind string, keep int) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	cur := s.ensureSession()
	cur.Header.Cwd = s.opts.WorkDir
	cur.Header.Model = s.modelRef
	cur.Messages = s.history
	s.applyPendingSessionID()
	if err := s.store.Save(context.Background(), cur); err != nil {
		return "error: " + err.Error()
	}
	s.emitExtension("session_before_fork", map[string]any{
		"session_id": cur.Header.ID, "kind": kind, "keep": keep, "workdir": s.opts.WorkDir,
	})
	name := ""
	if s.sess != nil && s.sess.Header.Name != "" {
		name = s.sess.Header.Name + " fork"
	}
	fork, err := s.store.ForkPrefix(context.Background(), cur.Header.ID, name, keep)
	if err != nil {
		return "error: " + err.Error()
	}
	if s.cfg.Compaction.BranchSummary && keep > 0 && keep < len(cur.Messages) {
		removed := cur.Messages[keep:]
		summary := ""
		if s.opts.Summarizer != nil {
			if text, serr := s.opts.Summarizer(context.Background(), s.effectiveModelRef(), compaction.SummaryPrompt(removed, "branch summary")); serr == nil {
				summary = strings.TrimSpace(text)
			}
		}
		if summary == "" {
			summary = strings.TrimSpace(compaction.Compact(removed, compaction.Options{KeepRecent: 1}).Summary)
		}
		if summary != "" {
			fork.Messages = append(fork.Messages, llm.Message{Role: "user", Content: "[Branch summary]\n" + summary})
			if err := s.store.Save(context.Background(), fork); err != nil {
				return "error: " + err.Error()
			}
		}
	}
	s.clearExtensionSessionScope()
	s.sess = fork
	s.pendingSessionID = ""
	s.lastContext = 0
	s.history = fork.Messages
	s.syncPromptHistory()
	s.resetMainPromptPanel()
	s.setWebTools(fork.WebToolsEnabled())
	s.publishExtensionSessionScope()
	s.emitExtension("session_tree", map[string]any{
		"session_id": fork.Header.ID, "parent_id": cur.Header.ID, "kind": kind, "keep": keep,
	})
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": fork.Header.ID, "name": fork.Header.Name,
		"cwd": s.opts.WorkDir, "model": s.modelRef,
	})
	action := "forked"
	if kind == "clone" {
		action = "cloned"
	}
	return action + " session: " + fork.Header.ID
}

func (s *session) handleResume(args []string) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	if len(args) == 0 {
		return s.openSessionPickerQuery("")
	}
	switch args[0] {
	case "rename":
		if len(args) < 3 {
			return "usage: /resume rename <id> <name>"
		}
		id := args[1]
		name := strings.Join(args[2:], " ")
		sess, err := s.store.Rename(context.Background(), id, name)
		if err != nil {
			return "error: " + err.Error()
		}
		if s.sess != nil && s.sess.Header.ID == id {
			s.sess.Header.Name = sess.Header.Name
		}
		return "renamed session: " + id
	case "delete":
		if len(args) < 2 {
			return "usage: /resume delete <id> --yes"
		}
		id := args[1]
		confirmed := len(args) >= 3 && (args[2] == "--yes" || args[2] == "-y")
		if !confirmed {
			return fmt.Sprintf("confirm: run `/resume delete %s --yes`", id)
		}
		current := s.sess != nil && s.sess.Header.ID == id
		if current {
			s.clearExtensionSessionScope()
		}
		if err := s.store.Delete(context.Background(), id); err != nil {
			if current {
				s.publishExtensionSessionScope()
			}
			return "error: " + err.Error()
		}
		if current {
			s.sess = nil
			s.pendingSessionID = ""
			s.lastContext = 0
			s.history = nil
			s.syncPromptHistory()
			s.resetMainPromptPanel()
			s.publishExtensionSessionScope()
		}
		return "deleted session: " + id
	}
	ref := strings.Join(args, " ")
	if strings.HasPrefix(ref, "re:") || strings.HasPrefix(ref, `"`) || strings.Contains(ref, " ") || strings.HasPrefix(ref, "-") {
		return s.openSessionPickerQuery(ref)
	}
	return s.loadSessionRef(ref)
}

func (s *session) loadSessionRef(ref string) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	s.emitExtension("session_before_switch", map[string]any{"session": ref, "workdir": s.opts.WorkDir})
	sess, err := s.store.Load(context.Background(), ref)
	if err != nil {
		return "error: " + err.Error()
	}
	s.clearExtensionSessionScope()
	s.sess = sess
	s.pendingSessionID = ""
	s.lastContext = 0
	s.history = sess.Messages
	s.syncPromptHistory()
	s.resetMainPromptPanel()
	s.setWebTools(sess.WebToolsEnabled())
	if sess.Header.Model != "" {
		s.modelRef = sess.Header.Model
	}
	if sess.Header.Cwd != "" && sess.Header.Cwd != s.opts.WorkDir {
		s.opts.WorkDir = sess.Header.Cwd
		s.logicalWorkDir = ""
	}
	s.publishExtensionSessionScope()
	s.emitExtension("session_info_changed", map[string]any{
		"session_id": sess.Header.ID, "name": sess.Header.Name,
		"cwd": s.opts.WorkDir, "model": s.modelRef,
	})
	return fmt.Sprintf("resumed session: %s (messages: %d)", sess.Header.ID, len(s.history))
}

func (s *session) handleCopy() string {
	if s.lastResp == "" {
		return "copy: no assistant message yet"
	}
	if !s.rawMode {
		return "copy: clipboard copy is available in TUI raw mode; use /export in line mode"
	}
	res, err := s.copyToClipboardResult(s.lastResp)
	if err != nil {
		return "copy: " + err.Error()
	}
	if res.Native {
		return "copied last assistant message"
	}
	return "copied last assistant message (OSC 52)"
}

func messageTreePreview(m llm.Message) string {
	preview := ""
	switch c := m.Content.(type) {
	case string:
		preview = c
	case []llm.ContentBlock:
		var parts []string
		for _, b := range c {
			switch b.Type {
			case "text":
				if b.Text != "" {
					parts = append(parts, b.Text)
				}
			case "thinking":
				if b.Thinking != "" {
					parts = append(parts, "thinking: "+b.Thinking)
				}
			case "tool_use":
				parts = append(parts, "tool:"+b.Name)
			case "tool_result":
				if b.Content != "" {
					parts = append(parts, "result: "+b.Content)
				}
			case "image":
				parts = append(parts, "[image "+b.MediaType+"]")
			}
		}
		preview = strings.Join(parts, " ")
	default:
		if len(fmt.Sprint(c)) > 0 {
			preview = fmt.Sprint(c)
		}
	}
	preview = strings.Join(strings.Fields(preview), " ")
	if len([]rune(preview)) > maxPreviewRunes {
		preview = string([]rune(preview)[:maxPreviewRunes]) + "…"
	}
	return preview
}

func messageHasToolBlock(m llm.Message) bool {
	blocks, ok := m.Content.([]llm.ContentBlock)
	if !ok {
		return false
	}
	for _, b := range blocks {
		if b.Type == "tool_use" || b.Type == "tool_result" {
			return true
		}
	}
	return false
}

func (s *session) openTreePicker(filter string) string {
	if len(s.history) == 0 {
		return "tree: empty session"
	}
	s.resetMainPromptPanel()
	s.emitExtension("session_before_tree", map[string]any{"filter": filter, "messages": len(s.history)})
	effective := s.effectiveTreeFilter(filter)
	s.treeFilterMode = effective
	indices, entries, err := s.treeEntriesFiltered(effective)
	if err != nil {
		return "error: " + err.Error()
	}
	if len(entries) == 0 {
		s.picker = ""
		s.pickerItems = nil
		s.pickerTree = nil
		return "tree: no matching messages"
	}
	s.picker = "tree"
	s.pickerItems = entries
	s.pickerTree = indices
	s.pickerIdx = 0
	if s.rawMode {
		return ""
	}
	var lines []string
	lines = append(lines, s.pickerPrompt())
	for i, item := range entries {
		lines = append(lines, fmt.Sprintf("  %d) %s", i+1, item))
	}
	return strings.Join(lines, "\n")
}

func (s *session) handleSearch(args []string) string {
	q := strings.ToLower(strings.TrimSpace(strings.Join(args, " ")))
	if q == "" {
		return "usage: /search <text>"
	}
	var lines []string
	for i, l := range s.transcript {
		if strings.Contains(strings.ToLower(l), q) {
			lines = append(lines, fmt.Sprintf("%d: %s", i+1, l))
		}
	}
	if len(lines) == 0 {
		return "search: no matches"
	}
	lines = append([]string{fmt.Sprintf("search matches (%d):", len(lines))}, lines...)
	return strings.Join(lines, "\n")
}

func (s *session) customCommandsHelp() string {
	var parts []string
	for _, spec := range s.commandRegistry() {
		if spec.Dynamic {
			parts = append(parts, spec.Name)
		}
	}
	if len(parts) == 0 {
		return "Custom commands: none discovered (check ~/.we/skills, ~/.we/prompts, .we/)"
	}
	return "Custom commands: " + strings.Join(parts, " ")
}

func (s *session) handlePreviewRequest(args []string) string {
	text := strings.Join(args, " ")
	if strings.TrimSpace(text) == "" {
		return "usage: /preview-request <prompt...>"
	}
	if s.opts.Previewer == nil {
		return "error: request preview is not configured"
	}
	expanded, attachments, err := expandAtMentions(text, s.opts.WorkDir)
	if err != nil {
		return "error: " + err.Error()
	}
	out, err := s.opts.Previewer(s.requestContext(context.Background()), expanded, attachments, s.history, s.effectiveModelRef())
	if err != nil {
		return "error: " + err.Error()
	}
	return out
}

func (s *session) handleCompact(args []string) (result string) {
	s.emitExtension("session_before_compact", map[string]any{
		"messages": len(s.history), "instructions": strings.Join(args, " "),
	})
	defer func() {
		switch {
		case strings.HasPrefix(result, "compacted:"):
			s.emitExtension("session_compact", map[string]any{
				"output": result, "messages": len(s.history),
			})
		case strings.HasPrefix(result, "compact:") || strings.HasPrefix(result, "error:"):
			s.emitExtension("session_compact_failed", map[string]any{"error": result})
		}
	}()
	if s.busy {
		return "compact: wait for the current request to finish"
	}
	before := len(s.history)
	if s.cfg.Compaction.KeepRecentTokens <= 0 && before <= compaction.DefaultKeepRecent {
		return fmt.Sprintf("compact: nothing to compact (messages: %d, keep: %d)", before, compaction.DefaultKeepRecent)
	}
	opts := compaction.Options{
		KeepRecent:       compaction.DefaultKeepRecent,
		KeepRecentTokens: s.cfg.Compaction.KeepRecentTokens,
		Instructions:     strings.Join(args, " "),
	}
	if opts.KeepRecentTokens > 0 {
		opts.KeepRecent = 0
	}
	preview, instructions, appendErr := s.opts.RequestAppenders.Compact(context.Background(), s.history, opts, "manual", s.contextWindowLimit())
	if appendErr != nil {
		return "compact: " + appendErr.Error()
	}
	opts.Instructions = instructions
	if preview.Removed == 0 {
		return "compact: nothing to compact"
	}
	archive := ""
	if s.store != nil {
		cur := s.ensureSession()
		cur.Header.Cwd = s.opts.WorkDir
		cur.Header.Model = s.modelRef
		cur.Messages = s.history
		s.applyPendingSessionID()
		if cur.Header.ID == "" {
			cur.Header.ID = sessionpkg.NewID()
		}
		if err := s.store.Save(context.Background(), cur); err != nil {
			return "compact: save session: " + err.Error()
		}
		path := filepath.Join(s.store.Dir, cur.Header.ID+".archive-"+fmt.Sprint(time.Now().Unix())+".jsonl")
		// #nosec G304 -- config/state path under the fixed agent config directory with O_NOFOLLOW
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC|O_NOFOLLOW, configFilePerm)
		if err != nil {
			return "compact: archive: " + err.Error()
		}
		err = s.store.Export(context.Background(), cur.Header.ID, f)
		_ = f.Close()
		if err != nil {
			return "compact: archive: " + err.Error()
		}
		archive = path
	}
	res := preview
	if s.opts.Summarizer != nil {
		prompt := compaction.SummaryPrompt(preview.RemovedMessages, opts.Instructions)
		summary, err := s.opts.Summarizer(context.Background(), s.effectiveModelRef(), prompt)
		if err != nil {
			return "compact: summarize: " + err.Error()
		}
		if strings.TrimSpace(summary) == "" {
			return "compact: summarize: empty summary"
		}
		opts.Summary = strings.TrimSpace(summary)
		res = compaction.Compact(s.history, opts)
	}
	s.lastContext = 0
	s.history = res.Messages
	s.resetScrollFollow()
	s.saveCurrentSession(context.Background())
	if archive != "" {
		return fmt.Sprintf("compacted: removed=%d kept=%d archived=%s", res.Removed, res.Kept, archive)
	}
	return fmt.Sprintf("compacted: removed=%d kept=%d (no session archive configured)", res.Removed, res.Kept)
}

type wizardStep = config.WizardStep

func wizardStepIsSecret(key string) bool {
	return key == "api-key" || key == "provider-proxy" || key == "proxy"
}

var wizardSteps = config.BaseWizardSteps()

func (s *session) startWizard() string {
	return s.startWizardForRef("")
}

func (s *session) startWizardForRef(ref string) string {
	s.wizard = true
	s.wizardStep = 0
	s.wizardData = map[string]string{}
	s.wizardDefaults = s.wizardDefaultsFromConfigForRef(ref)
	s.wizardSteps = s.prepareWizardSteps(wizardSteps)
	s.editBuffer = nil
	s.cursor = 0
	s.wizardTabMatches = nil
	s.wizardTabIdx = 0
	s.wizardTabLast = ""
	return ""
}

func (s *session) prepareWizardSteps(base []wizardStep) []wizardStep {
	return config.PrepareWizardSteps(base, s.wizardDefaults)
}

func (s *session) wizardConfig() config.Config {
	cfg := s.cfg
	if _, err := cfg.Resolve(s.effectiveModelRef()); err != nil {
		if loaded, lerr := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted()); lerr == nil {
			cfg = loaded
		}
	}
	return cfg
}

func (s *session) wizardDefaultsFromConfigForRef(ref string) map[string]string {
	if strings.TrimSpace(ref) == "" {
		ref = s.effectiveModelRef()
	}
	return config.WizardDefaults(s.wizardConfig(), ref)
}

func (s *session) wizardProviderNames() []string {
	return s.wizardConfig().ProviderNames()
}

func wizardChoices(key string, providers ...string) []string {
	return config.WizardChoices(key, providers...)
}

func wizardEcho(prompt, key, val string) string {
	return config.WizardEcho(prompt, key, val)
}

func (s *session) currentInputChoices() []string {
	if s.wizard && s.wizardStep >= 0 && s.wizardStep < len(s.wizardSteps) {
		return wizardChoices(s.wizardSteps[s.wizardStep].Key, s.wizardProviderNames()...)
	}
	if s.energyWizard && s.energyStep >= 0 && s.energyStep < len(s.energySteps) {
		return nil
	}
	return nil
}

// completeWizardInput applies prefix Tab completion for the current wizard
// step; repeated Tab cycles through multiple matching choices.
func (s *session) completeWizardInput() bool {
	choices := s.currentInputChoices()
	if len(choices) == 0 {
		return false
	}
	cur := strings.TrimSpace(string(s.editBuffer))
	if cur == s.wizardTabLast && len(s.wizardTabMatches) > 0 {
		matches := s.wizardTabMatches
		s.wizardTabIdx = (s.wizardTabIdx + 1) % len(matches)
	} else {
		var matches []string
		for _, c := range choices {
			if strings.HasPrefix(strings.ToLower(c), strings.ToLower(cur)) {
				matches = append(matches, c)
			}
		}
		if len(matches) == 0 {
			s.wizardTabMatches = nil
			s.wizardTabLast = ""
			return false
		}
		s.wizardTabMatches = matches
		s.wizardTabIdx = 0
	}
	next := s.wizardTabMatches[s.wizardTabIdx]
	s.editBuffer = []rune(next)
	s.cursor = len(s.editBuffer)
	s.wizardTabLast = next
	return true
}

func (s *session) handleWizardInput(line string) string {
	state := &config.WizardState{
		Steps:     s.wizardSteps,
		Step:      s.wizardStep,
		Data:      s.wizardData,
		Defaults:  s.wizardDefaults,
		Providers: s.wizardProviderNames(),
	}
	if state.Data == nil {
		state.Data = map[string]string{}
	}
	echo, done, err := state.Submit(line)
	s.wizardSteps, s.wizardStep, s.wizardData = state.Steps, state.Step, state.Data
	s.wizardDefaults = state.Defaults
	if errors.Is(err, config.ErrFlowCancelled) {
		s.wizard = false
		return "wizard cancelled"
	}
	if err != nil {
		return "error: " + err.Error()
	}
	if !done {
		if s.rawMode {
			return echo
		}
		return ""
	}
	s.wizard = false
	opts := state.Options()
	svc := &config.Service{Dir: config.DefaultDir()}
	if _, err := svc.Wizard(opts); err != nil {
		if echo != "" {
			return echo + "\nerror: wizard: " + err.Error()
		}
		return "error: wizard: " + err.Error()
	}
	out := s.reloadConfig()
	if s.CfgDefault() != "" {
		s.modelRef = s.CfgDefault()
	}
	probeLine := ""
	if resolved, rerr := s.cfg.Resolve(s.modelRef); rerr == nil {
		ok, detail := config.ProbeEndpoint(resolved.BaseURL)
		status := "unreachable"
		if ok {
			status = "reachable"
		}
		probeLine = fmt.Sprintf("\nprobe: %s (%s)", status, detail)
	}
	prefix := ""
	if echo != "" {
		prefix = echo + "\n"
	}
	return fmt.Sprintf("%swizard saved: provider=%s api=%s model=%s default=%s%s\n%s",
		prefix, opts.Provider, opts.API, opts.Model, s.modelRef, probeLine, out)
}

func (s *session) CfgDefault() string {
	if cfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted()); err == nil {
		if ref, err := cfg.DefaultModelRef(); err == nil {
			return ref
		}
		return cfg.DefaultModel
	}
	return ""
}

// EOF: "commands.go"
