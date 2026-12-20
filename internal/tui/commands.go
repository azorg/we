// File: "commands.go"

package tui

import (
	"context"
	"encoding/base64"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/llm"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/pkg/compaction"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/version"
)

func baseName(p string) string {
	if p == "" {
		return "."
	}
	b := filepath.Base(p)
	if b == "." || b == "/" {
		return p
	}
	return b
}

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

func (s *session) handleLang(args []string) string {
	if len(args) == 0 {
		return s.tr("lang.status", s.cfg.UI.Lang, string(i18n.Resolve(s.cfg.UI.Lang)))
	}
	m := strings.ToLower(strings.TrimSpace(args[0]))
	if m != "auto" && m != "ru" && m != "en" {
		return s.tr("lang.invalid", args[0])
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	updated, err := svc.Update(func(c *config.Config) error { c.UI.Lang = m; return nil })
	if err != nil {
		return "error: " + err.Error()
	}
	s.cfg = updated
	s.lang = i18n.Resolve(m)
	return s.tr("lang.applied", m)
}

func (s *session) debugText() string {
	trustState := "ask"
	if s.projectTrusted() {
		trustState = "trusted"
	} else if s.opts.WorkDir != "" {
		if d, err := trust.Get(config.DefaultDir(), s.opts.WorkDir); err == nil && d == trust.Denied {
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

func (s *session) hotkeysText() string {
	return strings.Join([]string{
		"Active keybindings:",
		"  tui.editor.cursorLeft       left, ctrl+b",
		"  tui.editor.cursorRight      right, ctrl+f",
		"  tui.editor.cursorWordLeft   ctrl+left/alt+b (word delete: ctrl+w, alt+backspace)",
		"  tui.editor.cursorLineStart  home, ctrl+a",
		"  tui.editor.cursorLineEnd    end, ctrl+e",
		"  tui.editor.deleteCharBackward backspace",
		"  tui.editor.deleteCharForward  delete, ctrl+d",
		"  tui.editor.deleteWordForward  alt+d",
		"  tui.editor.deleteToLineStart  ctrl+u",
		"  tui.editor.deleteToLineEnd    ctrl+k",
		"  tui.editor.yank               ctrl+y, alt+y (repeat cycles kill ring)",
		"  tui.input.submit              enter",
		"  tui.input.newLine             shift+enter, ctrl+j",
		"  tui.input.tab                 tab (slash commands, @files)",
		"  tui.altScreen.pageUp/pageDown pageup, pagedown",
		"  tui.select.up/down (history)  up, down",
		"  app.interrupt                 escape",
		"  app.clear                     ctrl+c (clear editor, then exit)",
		"  app.exit                      ctrl+d (empty editor)",
		"  app.model.select              /model (Ctrl+P cycles scoped models)",
		"  app.model.cycle               ctrl+p (models filtered by --models patterns)",
		"  app.thinking.cycle            shift+tab",
		"  app.message.followUp          alt+enter (queue follow-up)",
		"  app.message.dequeue           alt+up (return queued to editor)",
		"  app.editor.external           ctrl+g ($VISUAL/$EDITOR)",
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

func (s *session) handleNewSession() string {
	s.history = nil
	s.scroll = 0
	if s.store != nil {
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: s.opts.WorkDir, Model: s.modelRef}}
	}
	return "new session started (history cleared)"
}

func (s *session) saveCurrentSession(ctx context.Context) {
	if s.store == nil || s.sess == nil {
		return
	}
	s.sess.Header.Cwd = s.opts.WorkDir
	s.sess.Header.Model = s.modelRef
	s.sess.Messages = s.history
	if err := s.store.Save(ctx, s.sess); err != nil {
		s.say("warning: save session: " + err.Error())
	}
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
	return "name: " + s.sess.Header.Name
}

func (s *session) ensureSession() *sessionpkg.Session {
	if s.sess == nil {
		s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: s.opts.WorkDir, Model: s.modelRef}}
	}
	return s.sess
}

func (s *session) handleExport(args []string) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	cur := s.ensureSession()
	cur.Header.Cwd = s.opts.WorkDir
	cur.Header.Model = s.modelRef
	cur.Messages = s.history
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
		w, err = os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
		if err != nil {
			return "error: " + err.Error()
		}
		defer w.Close()
		lower := strings.ToLower(path)
		if strings.HasSuffix(lower, ".html") || strings.HasSuffix(lower, ".htm") {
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
	// Without a path export to a default file in the workspace.
	path := filepath.Join(s.opts.WorkDir, "we-session-"+cur.Header.ID+".jsonl")
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return "error: " + err.Error()
	}
	defer f.Close()
	if err := s.store.Export(context.Background(), cur.Header.ID, f); err != nil {
		return "error: " + err.Error()
	}
	return "session exported: " + path
}

func (s *session) handleImport(args []string) string {
	if len(args) == 0 {
		return "usage: /import <path>"
	}
	if s.store == nil {
		return "error: session store not configured"
	}
	path := args[0]
	if !filepath.IsAbs(path) {
		path = filepath.Join(s.opts.WorkDir, path)
	}
	sess, err := s.store.Import(context.Background(), path, false)
	if err != nil {
		return "error: " + err.Error()
	}
	s.sess = sess
	s.history = sess.Messages
	s.modelRef = sess.Header.Model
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
	if err := s.store.Save(context.Background(), cur); err != nil {
		return "error: " + err.Error()
	}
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
	s.sess = fork
	s.history = fork.Messages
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
		return s.openSessionPicker()
	}
	return s.loadSessionRef(args[0])
}

func (s *session) loadSessionRef(ref string) string {
	if s.store == nil {
		return "error: session store not configured"
	}
	sess, err := s.store.Load(context.Background(), ref)
	if err != nil {
		return "error: " + err.Error()
	}
	s.sess = sess
	s.history = sess.Messages
	if sess.Header.Model != "" {
		s.modelRef = sess.Header.Model
	}
	if sess.Header.Cwd != "" {
		s.opts.WorkDir = sess.Header.Cwd
	}
	return fmt.Sprintf("resumed session: %s (messages: %d)", sess.Header.ID, len(s.history))
}

func (s *session) handleCopy() string {
	if s.lastResp == "" {
		return "copy: no assistant message yet"
	}
	if s.rawMode {
		// OSC 52 clipboard (supported by many terminals); silently ignored otherwise.
		enc := base64.StdEncoding.EncodeToString([]byte(s.lastResp))
		_, _ = fmt.Fprintf(s.out, "\x1b]52;c;%s\x07", enc)
		return "copied last assistant message (OSC 52)"
	}
	return "copy: OSC 52 clipboard is available in TUI raw mode; use /export in line mode"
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
	if len([]rune(preview)) > 60 {
		preview = string([]rune(preview)[:60]) + "…"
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

func (s *session) treeEntries(filter string) ([]int, []string, error) {
	f := strings.ToLower(strings.TrimSpace(filter))
	switch f {
	case "", "default", "all", "user", "useronly", "assistant", "notools", "tools":
	default:
		return nil, nil, fmt.Errorf("unknown tree filter %q (default|all|user|assistant|noTools|tools)", filter)
	}
	var indices []int
	var entries []string
	for i, m := range s.history {
		include := true
		switch f {
		case "user", "useronly":
			include = m.Role == "user" && !messageHasToolBlock(m)
		case "assistant":
			include = m.Role == "assistant"
		case "notools":
			include = !messageHasToolBlock(m)
		case "tools":
			include = messageHasToolBlock(m)
		}
		if !include {
			continue
		}
		indices = append(indices, i+1)
		entries = append(entries, fmt.Sprintf("%d %-9s %s", i+1, m.Role, messageTreePreview(m)))
	}
	return indices, entries, nil
}

func (s *session) treeText() string {
	if len(s.history) == 0 {
		return "tree: empty session"
	}
	var lines []string
	lines = append(lines, "session tree (linear):")
	for i, m := range s.history {
		lines = append(lines, fmt.Sprintf("  %2d %-9s %s", i+1, m.Role, messageTreePreview(m)))
	}
	lines = append(lines, "we "+version.BuildInfo())
	return strings.Join(lines, "\n")
}

func (s *session) openTreePicker(filter string) string {
	if len(s.history) == 0 {
		return "tree: empty session"
	}
	indices, entries, err := s.treeEntries(filter)
	if err != nil {
		return "error: " + err.Error()
	}
	if len(entries) == 0 {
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
	out, err := s.opts.Previewer(expanded, attachments, s.history, s.effectiveModelRef())
	if err != nil {
		return "error: " + err.Error()
	}
	return out
}

func (s *session) handleCompact(args []string) string {
	if s.busy {
		return "compact: wait for the current request to finish"
	}
	before := len(s.history)
	if s.cfg.Compaction.KeepRecentTokens <= 0 && before <= 6 {
		return fmt.Sprintf("compact: nothing to compact (messages: %d, keep: 6)", before)
	}
	opts := compaction.Options{
		KeepRecent:       6,
		KeepRecentTokens: s.cfg.Compaction.KeepRecentTokens,
		Instructions:     strings.Join(args, " "),
	}
	if opts.KeepRecentTokens > 0 {
		opts.KeepRecent = 0
	}
	preview := compaction.Compact(s.history, opts)
	if preview.Removed == 0 {
		return "compact: nothing to compact"
	}
	archive := ""
	if s.store != nil {
		cur := s.ensureSession()
		cur.Header.Cwd = s.opts.WorkDir
		cur.Header.Model = s.modelRef
		cur.Messages = s.history
		if cur.Header.ID == "" {
			cur.Header.ID = sessionpkg.NewID()
		}
		if err := s.store.Save(context.Background(), cur); err != nil {
			return "compact: save session: " + err.Error()
		}
		path := filepath.Join(s.store.Dir, cur.Header.ID+".archive-"+fmt.Sprint(time.Now().Unix())+".jsonl")
		f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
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
	s.history = res.Messages
	s.scroll = 0
	s.saveCurrentSession(context.Background())
	if archive != "" {
		return fmt.Sprintf("compacted: removed=%d kept=%d archived=%s", res.Removed, res.Kept, archive)
	}
	return fmt.Sprintf("compacted: removed=%d kept=%d (no session archive configured)", res.Removed, res.Kept)
}

const wizardKeyStep = 7

type wizardStep struct {
	key      string
	prompt   string
	def      string
	required bool
}

var wizardSteps = []wizardStep{
	{"provider", "Provider name [local]:", "local", true},
	{"api", "API (anthropic|openai|google|ollama) [ollama]:", "ollama", true},
	{"base-url", "Base URL [http://localhost:11434]:", "http://localhost:11434", true},
	{"model", "Model id (e.g. llama3.1):", "", true},
	{"name", "Model name (optional):", "", false},
	{"context-window", "Context window tokens (optional; empty=unset, e.g. 1000000):", "", false},
	{"max-tokens", "Max output tokens (optional; empty=unset, e.g. 32768):", "", false},
	{"api-key", "API key (optional, hidden; empty=skip):", "", false},
	{"pricing", "Pricing (1=cloud, 2=local, 3=skip) [3]:", "3", false},
	{"save", "Save and set default? [Y/last/default/auto/n]:", "Y", false},
}

var cloudPricingSteps = []wizardStep{
	{"input-cost", "Input price per 1M tokens (optional; empty=skip):", "", false},
	{"output-cost", "Output price per 1M tokens (optional; empty=skip):", "", false},
	{"cache-read-cost", "Cache read price per 1M tokens (optional; empty=skip):", "", false},
	{"cache-write-cost", "Cache write price per 1M tokens (optional; empty=skip):", "", false},
	{"currency", "Currency [USD]:", "USD", false},
}

var localEnergySteps = []wizardStep{
	{"power-watts", "Power draw watts (optional):", "", false},
	{"energy-price-kwh", "Electricity price per kWh (optional):", "", false},
	{"currency", "Currency [USD]:", "USD", false},
	{"energy-j-per-token", "Energy J/token (optional):", "", false},
}

func (s *session) startWizard() string {
	s.wizard = true
	s.wizardStep = 0
	s.wizardData = map[string]string{}
	s.wizardDefaults = s.wizardDefaultsFromConfig()
	s.wizardSteps = s.prepareWizardSteps(wizardSteps)
	s.menu = false
	s.editBuffer = nil
	s.cursor = 0
	s.wizardTabMatches = nil
	s.wizardTabIdx = 0
	s.wizardTabLast = ""
	return ""
}

// prepareWizardSteps returns a copy of base with defaults and prompts
// filled from the current configuration. Pressing Enter keeps an existing
// value; typing a new value updates it.
func (s *session) prepareWizardSteps(base []wizardStep) []wizardStep {
	out := make([]wizardStep, len(base))
	for i, st := range base {
		if v, ok := s.wizardDefaults[st.key]; ok {
			st.def = v
		}
		st.prompt = wizardPrompt(st.key, st.def)
		out[i] = st
	}
	return out
}

func wizardFloatString(v float64) string {
	if v <= 0 {
		return ""
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// wizardDefaultsFromConfig builds default answers for /wizard from the
// current model/provider so Enter preserves existing values and editing
// updates only the fields the user changes.
func (s *session) wizardDefaultsFromConfig() map[string]string {
	d := map[string]string{
		"provider":           "local",
		"api":                "ollama",
		"base-url":           "http://localhost:11434",
		"model":              "",
		"name":               "",
		"context-window":     "",
		"max-tokens":         "",
		"api-key":            "",
		"pricing":            "3",
		"input-cost":         "",
		"output-cost":        "",
		"cache-read-cost":    "",
		"cache-write-cost":   "",
		"currency":           "USD",
		"power-watts":        "",
		"energy-price-kwh":   "",
		"energy-j-per-token": "",
		"save":               "Y",
	}
	cfg := s.cfg
	if _, err := cfg.Resolve(s.effectiveModelRef()); err != nil {
		if loaded, lerr := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted()); lerr == nil {
			cfg = loaded
		}
	}
	r, err := cfg.Resolve(s.effectiveModelRef())
	if err != nil {
		r, err = cfg.Resolve("")
	}
	if err != nil {
		return d
	}
	d["provider"] = r.Provider
	d["api"] = r.API
	if strings.TrimSpace(r.BaseURL) != "" {
		d["base-url"] = r.BaseURL
	}
	d["model"] = r.Model
	m := r.ModelConfig
	if strings.TrimSpace(m.Name) != "" {
		d["name"] = m.Name
	}
	if m.ContextWindow > 0 {
		d["context-window"] = strconv.Itoa(m.ContextWindow)
	}
	if m.MaxTokens > 0 {
		d["max-tokens"] = strconv.Itoa(m.MaxTokens)
	}
	d["input-cost"] = wizardFloatString(m.InputCost)
	d["output-cost"] = wizardFloatString(m.OutputCost)
	d["cache-read-cost"] = wizardFloatString(m.CacheReadCost)
	d["cache-write-cost"] = wizardFloatString(m.CacheWriteCost)
	d["power-watts"] = wizardFloatString(m.PowerWatts)
	d["energy-price-kwh"] = wizardFloatString(m.EnergyPriceKWh)
	d["energy-j-per-token"] = wizardFloatString(m.EnergyJPerToken)
	if strings.TrimSpace(m.Currency) != "" {
		d["currency"] = strings.ToUpper(strings.TrimSpace(m.Currency))
	}
	if m.InputCost > 0 || m.OutputCost > 0 || m.CacheReadCost > 0 || m.CacheWriteCost > 0 {
		d["pricing"] = "1"
	} else if m.PowerWatts > 0 || m.EnergyPriceKWh > 0 || m.EnergyJPerToken > 0 {
		d["pricing"] = "2"
	}
	if strings.TrimSpace(cfg.DefaultModel) != "" {
		if _, special := config.NormalizeDefaultModelSpecial(cfg.DefaultModel); special {
			// Preserve last/default/auto selectors on Enter.
			d["save"] = "n"
		} else if rr, rerr := cfg.Resolve(""); rerr == nil && rr.Provider == r.Provider && rr.Model == r.Model {
			d["save"] = "Y"
		} else {
			d["save"] = "n"
		}
	}
	return d
}

// wizardPrompt renders the prompt for a wizard step, showing the current
// default value when one exists.
func wizardPrompt(key, def string) string {
	switch key {
	case "provider":
		if def == "" {
			def = "local"
		}
		return fmt.Sprintf("Provider name [%s]:", def)
	case "api":
		if def == "" {
			def = "ollama"
		}
		return fmt.Sprintf("API (anthropic|openai|google|ollama) [%s]:", def)
	case "base-url":
		if def == "" {
			def = "http://localhost:11434"
		}
		return fmt.Sprintf("Base URL [%s]:", def)
	case "model":
		if def != "" {
			return fmt.Sprintf("Model id [%s]:", def)
		}
		return "Model id (e.g. llama3.1):"
	case "name":
		if def != "" {
			return fmt.Sprintf("Model name (optional) [%s]:", def)
		}
		return "Model name (optional):"
	case "context-window":
		if def != "" {
			return fmt.Sprintf("Context window tokens [%s] (Enter=keep; K/M ok):", def)
		}
		return "Context window tokens (optional; empty=unset; e.g. 1M or 130K):"
	case "max-tokens":
		if def != "" {
			return fmt.Sprintf("Max output tokens [%s] (Enter=keep; K/M ok):", def)
		}
		return "Max output tokens (optional; empty=unset; e.g. 32768 or 32K):"
	case "api-key":
		return "API key (optional, hidden; empty=keep/skip):"
	case "pricing":
		if def == "" {
			def = "3"
		}
		return fmt.Sprintf("Pricing (1=cloud, 2=local, 3=skip) [%s]:", def)
	case "input-cost":
		if def != "" {
			return fmt.Sprintf("Input price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Input price per 1M tokens (optional; empty=skip):"
	case "output-cost":
		if def != "" {
			return fmt.Sprintf("Output price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Output price per 1M tokens (optional; empty=skip):"
	case "cache-read-cost":
		if def != "" {
			return fmt.Sprintf("Cache read price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Cache read price per 1M tokens (optional; empty=skip):"
	case "cache-write-cost":
		if def != "" {
			return fmt.Sprintf("Cache write price per 1M tokens [%s] (Enter=keep):", def)
		}
		return "Cache write price per 1M tokens (optional; empty=skip):"
	case "currency":
		if def == "" {
			def = "USD"
		}
		return fmt.Sprintf("Currency [%s]:", def)
	case "power-watts":
		if def != "" {
			return fmt.Sprintf("Power draw watts [%s] (Enter=keep):", def)
		}
		return "Power draw watts (optional):"
	case "energy-price-kwh":
		if def != "" {
			return fmt.Sprintf("Electricity price per kWh [%s] (Enter=keep):", def)
		}
		return "Electricity price per kWh (optional):"
	case "energy-j-per-token":
		if def != "" {
			return fmt.Sprintf("Energy J/token [%s] (Enter=keep):", def)
		}
		return "Energy J/token (optional):"
	case "save":
		if def == "" {
			def = "Y"
		}
		return fmt.Sprintf("Save and set default? [Y/last/default/auto/n] [%s]:", def)
	default:
		return key
	}
}

// wizardChoices returns Tab-completion candidates for a wizard step.
func wizardChoices(key string) []string {
	switch key {
	case "api":
		return []string{"anthropic-messages", "openai-completions", "google-generative-ai", "ollama"}
	case "pricing":
		return []string{"1", "2", "3"}
	case "save":
		return []string{"Y", "last", "default", "auto", "n"}
	case "currency":
		return []string{"USD"}
	default:
		return nil
	}
}

func (s *session) currentInputChoices() []string {
	if s.wizard && s.wizardStep >= 0 && s.wizardStep < len(s.wizardSteps) {
		return wizardChoices(s.wizardSteps[s.wizardStep].key)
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
	if cur == "" {
		return false
	}
	var matches []string
	if cur == s.wizardTabLast && len(s.wizardTabMatches) > 0 {
		matches = s.wizardTabMatches
		s.wizardTabIdx = (s.wizardTabIdx + 1) % len(matches)
	} else {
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
	next := matches[s.wizardTabIdx]
	s.editBuffer = []rune(next)
	s.cursor = len(s.editBuffer)
	s.wizardTabLast = next
	return true
}

// wizardEcho formats the answered wizard line shown in the transcript; the
// API key is never echoed.
func wizardEcho(prompt, key, val string) string {
	if key == "api-key" {
		if strings.TrimSpace(val) == "" {
			return prompt + " (skipped)"
		}
		return prompt + " ********"
	}
	if strings.TrimSpace(val) == "" {
		return prompt + " (empty)"
	}
	return prompt + " " + val
}

func insertWizardSteps(steps []wizardStep, at int, extra []wizardStep) []wizardStep {
	if at < 0 || at > len(steps) {
		at = len(steps)
	}
	out := make([]wizardStep, 0, len(steps)+len(extra))
	out = append(out, steps[:at]...)
	out = append(out, extra...)
	out = append(out, steps[at:]...)
	return out
}

func parseWizardFloat(key, value string) (float64, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, true
	}
	v, err := strconv.ParseFloat(strings.TrimSpace(value), 64)
	if err != nil || v < 0 {
		return 0, false
	}
	return v, true
}

func parseWizardPositiveInt(value string) (int, bool) {
	if strings.TrimSpace(value) == "" {
		return 0, true
	}
	v, err := config.ParseTokenCount(value)
	if err != nil || v <= 0 {
		return 0, false
	}
	return v, true
}

func (s *session) handleWizardInput(line string) string {
	if s.wizardStep < 0 || s.wizardStep >= len(s.wizardSteps) {
		s.wizard = false
		return ""
	}
	step := s.wizardSteps[s.wizardStep]
	if strings.EqualFold(strings.TrimSpace(line), "cancel") || strings.TrimSpace(line) == "/cancel" {
		s.wizard = false
		return "wizard cancelled"
	}
	val := strings.TrimSpace(line)
	if val == "" {
		val = step.def
	}
	if step.required && val == "" {
		return "error: value is required"
	}
	switch step.key {
	case "input-cost", "output-cost", "cache-read-cost", "cache-write-cost",
		"power-watts", "energy-price-kwh", "energy-j-per-token":
		if _, ok := parseWizardFloat(step.key, val); !ok {
			return "error: " + step.key + " must be a non-negative number"
		}
	case "context-window", "max-tokens":
		if _, ok := parseWizardPositiveInt(val); !ok {
			return "error: " + step.key + " must be a positive integer"
		}
	}
	s.wizardData[step.key] = val
	s.wizardTabMatches = nil
	s.wizardTabIdx = 0
	s.wizardTabLast = ""
	echo := ""
	if s.rawMode {
		echo = wizardEcho(step.prompt, step.key, val)
	}
	s.wizardStep++
	if step.key == "pricing" {
		switch val {
		case "1":
			s.wizardSteps = insertWizardSteps(s.wizardSteps, s.wizardStep, s.prepareWizardSteps(cloudPricingSteps))
		case "2":
			s.wizardSteps = insertWizardSteps(s.wizardSteps, s.wizardStep, s.prepareWizardSteps(localEnergySteps))
		}
	}
	if s.wizardStep < len(s.wizardSteps) {
		return echo
	}
	s.wizard = false
	save := strings.ToLower(s.wizardData["save"])
	noDefault := save == "n" || save == "no"
	if save == "" {
		noDefault = false
	}
	svc := &config.Service{Dir: config.DefaultDir()}
	opts := config.WizardOptions{
		Provider:   s.wizardData["provider"],
		API:        s.wizardData["api"],
		BaseURL:    s.wizardData["base-url"],
		Model:      s.wizardData["model"],
		Name:       s.wizardData["name"],
		SetDefault: !noDefault,
		APIKey:     s.wizardData["api-key"],
		Currency:   strings.ToUpper(strings.TrimSpace(s.wizardData["currency"])),
	}
	if v, ok := parseWizardPositiveInt(s.wizardData["context-window"]); ok {
		opts.ContextWindow = v
	}
	if v, ok := parseWizardPositiveInt(s.wizardData["max-tokens"]); ok {
		opts.MaxTokens = v
	}
	for _, key := range []string{"input-cost", "output-cost", "cache-read-cost", "cache-write-cost", "power-watts", "energy-price-kwh", "energy-j-per-token"} {
		if v, ok := parseWizardFloat(key, s.wizardData[key]); ok {
			switch key {
			case "input-cost":
				opts.InputCost = v
			case "output-cost":
				opts.OutputCost = v
			case "cache-read-cost":
				opts.CacheReadCost = v
			case "cache-write-cost":
				opts.CacheWriteCost = v
			case "power-watts":
				opts.PowerWatts = v
			case "energy-price-kwh":
				opts.EnergyPriceKWh = v
			case "energy-j-per-token":
				opts.EnergyJPerToken = v
			}
		}
	}
	if !noDefault {
		if special := strings.ToLower(strings.TrimSpace(s.wizardData["save"])); special == config.DefaultModelLast || special == config.DefaultModelDefault || special == config.DefaultModelAuto {
			opts.DefaultModel = special
		}
	}
	if _, err := svc.Wizard(opts); err != nil {
		if echo != "" {
			return echo + "\nerror: wizard: " + err.Error()
		}
		return "error: wizard: " + err.Error()
	}
	// Security: never include the API key in output; reload config live.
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

func (s *session) handleTrust(args []string) string {
	dir := config.DefaultDir()
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	sub := "status"
	if len(args) > 0 {
		sub = strings.ToLower(args[0])
	}
	switch sub {
	case "status":
		d, err := trust.Get(dir, ws)
		if err != nil {
			return "error: " + err.Error()
		}
		canon, _ := trust.Canonical(ws)
		return fmt.Sprintf("trust: %s (workspace: %s)", d, canon)
	case "allow", "trust":
		if err := trust.Set(dir, ws, trust.Trusted); err != nil {
			return "error: " + err.Error()
		}
		return "trust: trusted " + ws
	case "deny":
		if err := trust.Set(dir, ws, trust.Denied); err != nil {
			return "error: " + err.Error()
		}
		return "trust: denied " + ws
	case "reset":
		if err := trust.Reset(dir, ws); err != nil {
			return "error: " + err.Error()
		}
		return "trust: reset " + ws
	default:
		return "usage: /trust [status|allow|deny|reset]"
	}
}

// EOF: "commands.go"
