// File: "tui.go"

package tui

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/redact"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/version"
)

type session struct {
	opts                  Options
	out                   io.Writer
	transcript            []string
	history               []llm.Message
	mode                  core.PermissionMode
	modelRef              string
	setupIncomplete       bool
	lang                  i18n.Lang
	cfg                   config.Config
	permissions           *perm.Service
	redaction             *redact.Engine
	exited                bool
	rawReader             *bufio.Reader
	lineReader            *bufio.Reader
	themeName             string
	theme                 Theme
	colors                bool
	menu                  bool
	menuStage             string
	cursor                int
	hist                  []string
	histIdx               int
	draft                 string
	scroll                int
	scrollbarMode         string
	scrollbarVisibleUntil time.Time
	welcomeSeparator      bool
	doubleEscapeAction    string
	lastEscape            time.Time
	thinking              string
	rawMode               bool
	store                 *sessionpkg.FileStore
	sess                  *sessionpkg.Session
	lastResp              string
	lastCtrlC             time.Time
	yank                  string
	killRing              []string
	yankIdx               int
	yankStart             int
	yankLen               int
	yankActive            bool
	pastes                map[int]string
	pasteSeq              int
	rawIn                 *os.File
	rawOut                *os.File
	restoreTerminal       func()
	editBuffer            []rune
	bindings              *Keybindings
	mouse                 bool
	editorRow             int
	editorCol             int
	jumpRow               int
	jumpCol               int
	jumpWidth             int
	pendingKeyAction      string
	usage                 core.Usage
	skills                []ext.Skill
	prompts               []ext.Prompt
	busy                  bool
	busyStart             time.Time
	busySent              int
	iterTXBytes           int
	iterRXBytes           int
	iterTXToks            int
	iterRXToks            int
	tps                   tokenRateTracker
	spinner               int
	retryAttempt          int
	retryTotal            int
	retryDelay            time.Duration
	approvalCh            chan approvalCall
	execDone              chan execOutcome
	execCancel            context.CancelFunc
	pendingApproval       *approvalCall
	trustMenu             *trustMenu
	queue                 QueueController
	picker                string
	pickerItems           []string
	pickerTree            []int
	pickerIdx             int
	wizard                bool
	wizardStep            int
	wizardData            map[string]string
	wizardSteps           []wizardStep
	wizardDefaults        map[string]string
	wizardTabMatches      []string
	wizardTabIdx          int
	wizardTabLast         string
	setupAreaPrompt       bool
	setupArea             string
	setupSteps            []setupStep
	setupStep             int
	setupData             map[string]string
	energyWizard          bool
	energyMode            string
	energyModelRef        string
	energyData            map[string]string
	energySteps           []energyPrompt
	energyStep            int
	execEvents            chan core.Event
	streamText            string
	streamCommitted       bool
	chatGroup             string
	intermediateOpen      bool
	streamThinking        string
	toolEntries           []toolEntry
	toolExpanded          bool
	thinkingExpanded      bool
	hideThinking          bool
	completionKey         string
	completionIdx         int
	completionDismissed   bool
	editorTop             int
	undoStack             []editSnapshot
	redoStack             []editSnapshot
	trustPrompt           bool
	trustRetry            bool
	ui                    *UIHost
	searchOpen            bool
	searchQuery           string
	searchMatches         []int
	searchIdx             int
	lastFrame             []string
	lastFrameCols         int
	lastFrameRows         int
	modelPatterns         []string
	skillPaths            []string
	noSkills              bool
	promptPaths           []string
	noPrompts             bool
	themePaths            []string
	noThemes              bool
	extraThemes           map[string]Theme
}

type toolEntry struct {
	Name     string
	Input    string
	Output   string
	IsError  bool
	Running  bool
	Start    time.Time
	Duration time.Duration
}

type editSnapshot struct {
	buf    []rune
	cursor int
}

type approvalCall struct {
	req  core.ApprovalRequest
	resp chan core.ApprovalDecision
}

type execOutcome struct {
	line string
	res  core.Result
	err  error
}

// New returns the default TUI App implementation.
func New() App { return app{} }

type app struct{}

// Run implements App.
func (app) Run(ctx context.Context, opts Options) error {
	if opts.Streams.Stdin == nil {
		opts.Streams.Stdin = os.Stdin
	}
	if opts.Streams.Stdout == nil {
		opts.Streams.Stdout = os.Stdout
	}
	if opts.Streams.Stderr == nil {
		opts.Streams.Stderr = os.Stderr
	}
	if opts.Mode == "" {
		opts.Mode = core.PermissionChat
	}
	if opts.Redaction == nil {
		opts.Redaction = redact.New(redactionOptionsFromConfig(opts.Config))
	}
	s := &session{
		opts:        opts,
		queue:       opts.Queue,
		out:         opts.Streams.Stdout,
		mode:        opts.Mode,
		modelRef:    opts.ModelRef,
		lang:        i18n.Resolve(opts.Config.UI.Lang),
		cfg:         opts.Config,
		permissions: opts.Permissions,
		redaction:   opts.Redaction,
		thinking: func() string {
			if v := strings.TrimSpace(opts.Thinking); v != "" {
				return v
			}
			return "off"
		}(),
		store:              opts.SessionStore,
		ui:                 opts.UIHost,
		hideThinking:       opts.Config.HideThinkingBlock,
		bindings:           LoadKeybindings(""),
		mouse:              opts.Config.Mouse,
		scrollbarMode:      normalizeScrollbarMode(opts.Config.FullscreenScrollbar),
		doubleEscapeAction: normalizeDoubleEscapeAction(opts.Config.DoubleEscapeAction),
		modelPatterns:      append([]string(nil), opts.ModelsPatterns...),
		skillPaths:         append([]string(nil), opts.SkillPaths...),
		noSkills:           opts.NoSkills,
		promptPaths:        append([]string(nil), opts.PromptPaths...),
		noPrompts:          opts.NoPrompts,
		themePaths:         append([]string(nil), opts.ThemePaths...),
		noThemes:           opts.NoThemes,
	}
	if s.ui == nil {
		s.ui = NewUIHost()
	}
	s.loadResources()
	themeName := opts.Config.Theme
	if strings.TrimSpace(opts.InitialTheme) != "" {
		themeName = opts.InitialTheme
	}
	if themeName == "" {
		themeName = "dark"
	}
	theme, ok := s.lookupTheme(themeName)
	if !ok {
		themeName = "dark"
		theme, _ = s.lookupTheme("dark")
	}
	s.themeName = themeName
	s.theme = theme
	if opts.SessionStore != nil {
		if opts.InitialSession != nil {
			s.sess = opts.InitialSession
			s.history = append([]llm.Message(nil), opts.InitialSession.Messages...)
			if strings.TrimSpace(s.modelRef) == "" && s.sess.Header.Model != "" {
				s.modelRef = s.sess.Header.Model
			}
		} else {
			s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: opts.WorkDir, Model: opts.ModelRef}}
		}
		if strings.TrimSpace(opts.SessionName) != "" {
			s.ensureSession().Header.Name = strings.TrimSpace(opts.SessionName)
		}
	}
	if opts.Executor != nil && !opts.SkipSetupWizard {
		if issue := config.MissingSetup(s.cfg, config.DefaultDir()); issue != nil {
			s.setupIncomplete = true
			s.say("warning: LLM is not configured.")
			if issue.Kind != "models" && issue.Reason != "" {
				for _, line := range markdown.Wrap("  Reason: "+issue.Reason+".", menuWrapWidth) {
					s.say(line)
				}
			}
			s.say("  TUI: /wizard — connect a provider and model (cancel to skip)")
			s.say("  CLI: we config wizard --provider <name> --model <id> --api-key-stdin")
			s.say("  CLI: we auth set --provider <name> --api-key-stdin")
			s.say("Type /wizard to start, or /help for all commands.")
		}
	}
	// LLM access comes first: do not mix the project trust question into
	// first-run setup. It is asked after setup completes (for example after
	// /wizard saves a working provider/model).
	if !s.setupIncomplete {
		s.maybeTrustPrompt()
	}
	inFile, inOK := opts.Streams.Stdin.(*os.File)
	outFile, outOK := opts.Streams.Stdout.(*os.File)
	if inOK && outOK && IsTerminal(inFile) && IsTerminal(outFile) {
		if strings.EqualFold(strings.TrimSpace(opts.TuiMode), "regular") {
			return s.runRegular(ctx, inFile, outFile)
		}
		return s.runRaw(ctx, inFile, outFile)
	}
	return s.runLine(ctx)
}

func (s *session) separateWelcome() {
	if !s.welcomeSeparator {
		return
	}
	s.welcomeSeparator = false
	if n := len(s.transcript); n > 0 && strings.TrimSpace(s.transcript[n-1]) != "" {
		s.transcript = append(s.transcript, "")
	}
}

func (s *session) say(text string) {
	s.separateWelcome()
	for _, line := range strings.Split(text, "\n") {
		s.transcript = append(s.transcript, sanitize(line))
	}
}

// sayService writes a standalone service/status message block, separated
// from the preceding transcript content by one blank line.
func (s *session) sayService(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.ensureBlankLine()
	s.say(text)
}

// prependWelcome puts the startup welcome before messages collected during
// startup and separates them with a blank line so the last welcome section
// (for example [Skill]) does not visually run into a hint.
func prependWelcome(welcome, existing []string) []string {
	if len(welcome) == 0 {
		return existing
	}
	out := append([]string(nil), welcome...)
	if len(existing) > 0 {
		out = append(out, "")
		out = append(out, existing...)
	}
	return out
}

// highlightHintLine colors key actions in startup hints so they stand out
// from surrounding text without changing the plain-text transcript.
func (s *session) highlightHintLine(line string) string {
	if !s.colors || strings.Contains(line, "\x1b[") {
		return line
	}
	if strings.Contains(line, "Trust this project?") {
		line = strings.ReplaceAll(line,
			"Type y to allow, or n to deny.",
			"Type "+Paint("y", s.theme.Success, true)+" to allow, or "+Paint("n", s.theme.Error, true)+" to deny.")
	}
	for _, cmd := range []string{"/wizard", "/help", "/hotkeys"} {
		if strings.Contains(line, cmd) {
			line = strings.ReplaceAll(line, cmd, Paint(cmd, s.theme.Prompt, true))
		}
	}
	for _, cmd := range []string{"we config wizard", "we auth set", "we config provider add", "we config model add"} {
		if strings.Contains(line, cmd) {
			line = strings.ReplaceAll(line, cmd, Paint(cmd, s.theme.Accent, true))
		}
	}
	return line
}

func isHelpInvocation(line string) bool {
	fields := splitCommandFields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return false
	}
	if fields[0] == "/?" || fields[0] == "/help" {
		return true
	}
	return hasHelpFlag(fields[1:])
}

func isSlashCommandChar(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z') ||
		(b >= '0' && b <= '9') || b == '_' || b == '-' || b == ':' || b == '<' || b == '>'
}

func isSlashCommandBoundary(b byte) bool {
	return b == ' ' || b == '\t' || b == '(' || b == '[' || b == '{' || b == ',' || b == ';'
}

// highlightSlashCommands paints /commands in help output with the theme accent
// color so commands stand out from descriptions and editor keys.
func (s *session) highlightSlashCommands(line string) string {
	if !s.colors || strings.Contains(line, "\x1b[") {
		return line
	}
	var b strings.Builder
	for i := 0; i < len(line); {
		if line[i] == '/' && (i == 0 || isSlashCommandBoundary(line[i-1])) &&
			i+1 < len(line) && (line[i+1] == '?' || (line[i+1] >= 'a' && line[i+1] <= 'z') || (line[i+1] >= 'A' && line[i+1] <= 'Z') || line[i+1] == '<') {
			j := i + 1
			for j < len(line) && isSlashCommandChar(line[j]) {
				j++
			}
			b.WriteString(Paint(line[i:j], s.theme.Accent, true))
			i = j
			continue
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func (s *session) sayHighlightedCommands(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.ensureBlankLine()
	s.separateWelcome()
	for _, line := range strings.Split(text, "\n") {
		clean := sanitize(line)
		if s.colors {
			clean = s.highlightSlashCommands(clean)
		}
		s.transcript = append(s.transcript, clean)
	}
}

// inputModeIndicator returns the mode label and theme color for the editor
// frame so modal input modes are visibly distinct from the normal prompt.
func (s *session) inputModeIndicator() (string, string) {
	switch {
	case s.setupAreaPrompt:
		return "Config area · Enter=ok, Esc=cancel, Tab=complete", s.theme.Prompt
	case s.setupWizardActive():
		step := s.setupSteps[s.setupStep]
		label := fmt.Sprintf("Config wizard %s %d/%d · %s · Enter=ok, Esc=cancel",
			s.setupArea, s.setupStep+1, len(s.setupSteps), step.Key)
		if len(step.Choices) > 0 {
			label += ", Tab=complete"
		}
		return label, s.theme.Prompt
	case s.wizard:
		key := "question"
		total := len(s.wizardSteps)
		step := s.wizardStep + 1
		if total > 0 && s.wizardStep >= 0 && s.wizardStep < total {
			if s.wizardSteps[s.wizardStep].Key != "" {
				key = s.wizardSteps[s.wizardStep].Key
			}
		} else {
			total = 1
			step = 1
		}
		label := fmt.Sprintf("Setup wizard %d/%d · %s · Enter=ok, Esc=cancel", step, total, key)
		if len(wizardChoices(key, s.wizardProviderNames()...)) > 0 {
			label += ", Tab=complete"
		}
		return label, s.theme.Prompt
	case s.energyWizard:
		key := "question"
		total := len(s.energySteps)
		step := s.energyStep + 1
		if total > 0 && s.energyStep >= 0 && s.energyStep < total {
			if s.energySteps[s.energyStep].key != "" {
				key = s.energySteps[s.energyStep].key
			}
		} else {
			total = 1
			step = 1
		}
		mode := s.energyMode
		if mode == "" {
			mode = "setup"
		}
		return fmt.Sprintf("Energy %s %d/%d · %s · Enter=ok, Esc=cancel", mode, step, total, key), s.theme.Prompt
	case s.trustPrompt:
		return "Trust project · type y or n", s.theme.Warning
	case s.picker != "":
		return "Picker · arrows/Enter select, Esc cancel", s.theme.Accent
	case s.trustMenu != nil:
		if s.trustMenu.mode == "approval" {
			return "Approval · " + s.trustMenu.stage + " · ?=help", s.theme.Warning
		}
		return "Permissions · " + s.trustMenu.stage + " · ?=help", s.theme.Accent
	case s.pendingApproval != nil:
		return "Approval · ?=help", s.theme.Warning
	case s.searchOpen:
		return "Search · Enter next, Esc close", s.theme.Accent
	case s.menuStage != "":
		return "Settings · " + s.menuStage, s.theme.Accent
	default:
		return "", ""
	}
}

// inputPromptPrefix returns the active wizard question shown before the
// input text in the editor (and as the line-mode prompt). Questions are
// displayed inline at the input line instead of at the top of the transcript.
func (s *session) inputPromptPrefix() string {
	var prompt string
	switch {
	case s.setupAreaPrompt:
		prompt = "Config area (Tab=complete, Enter=select, Esc=cancel):"
	case s.setupWizardActive():
		prompt = s.setupStepPrompt(s.setupSteps[s.setupStep])
	case s.wizard && s.wizardStep >= 0 && s.wizardStep < len(s.wizardSteps):
		prompt = s.wizardSteps[s.wizardStep].Prompt
	case s.energyWizard && s.energyStep >= 0 && s.energyStep < len(s.energySteps):
		prompt = s.energySteps[s.energyStep].prompt
	case s.trustPrompt:
		prompt = fmt.Sprintf("Project resources found in %s: .we/, AGENTS.md/CLAUDE.md, agents/. Trust this project? Type y to allow, or n to deny. [y/n]:", s.opts.WorkDir)
		if s.trustRetry {
			prompt = "Please answer y (trust) or n (deny). " + prompt
		}
	case s.trustMenu != nil && s.trustMenu.stage == "resource":
		prompt = fmt.Sprintf("resource for %s %s [empty=cancel]:", trustAccessLabel(s.trustMenu.access), trustScopeLabel(s.trustMenu.scope))
	case s.trustMenu != nil:
		if s.trustMenu.mode == "approval" {
			prompt = "approval>"
		} else {
			prompt = "perm>"
		}
	}
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return ""
	}
	if !strings.HasSuffix(prompt, " ") {
		prompt += " "
	}
	return prompt
}

func (s *session) ensureBlankLine() {
	if len(s.transcript) > 0 && strings.TrimSpace(s.transcript[len(s.transcript)-1]) != "" {
		s.transcript = append(s.transcript, "")
	}
}

func (s *session) beginUserGroup(line string) {
	s.ensureBlankLine()
	s.say("You:")
	s.say("> " + line)
	s.chatGroup = "user"
	s.intermediateOpen = false
}

func (s *session) ensureIntermediateGroup() {
	if s.intermediateOpen {
		return
	}
	s.ensureBlankLine()
	s.say("Intermediate:")
	s.chatGroup = "intermediate"
	s.intermediateOpen = true
}

func (s *session) beginAssistantGroup() {
	s.ensureBlankLine()
	s.say("Assistant:")
	s.chatGroup = "assistant"
}

func (s *session) userMessageCodes() (string, string) {
	text := s.theme.UserMessageText
	if text == "" {
		text = s.theme.Prompt
	}
	return text, s.theme.UserMessageBg
}

func (s *session) assistantMessageCodes() (string, string) {
	text := s.theme.AssistantMessageText
	if text == "" {
		text = s.theme.Text
	}
	return text, s.theme.AssistantMessageBg
}

func (s *session) intermediateMessageCodes() (string, string) {
	text := s.theme.IntermediateText
	if text == "" {
		text = s.theme.Muted
	}
	return text, s.theme.IntermediateBg
}

func (s *session) paintMessageLine(line, text, bg string, width int) string {
	code := joinSGR(text, bg)
	if code == "" {
		return line
	}
	if bg != "" && width > 0 {
		if gap := width - markdown.VisibleWidth(line); gap > 0 {
			line += strings.Repeat(" ", gap)
		}
	}
	return Paint(line, code, true)
}

func (s *session) messageGroupCodes(group string) (string, string) {
	switch group {
	case "user":
		return s.userMessageCodes()
	case "assistant":
		return s.assistantMessageCodes()
	case "intermediate":
		return s.intermediateMessageCodes()
	}
	return "", ""
}

func boldSGR(code string) string {
	code = strings.TrimSpace(code)
	if code == "" {
		return "1"
	}
	for _, p := range strings.Split(code, ";") {
		if strings.TrimSpace(p) == "1" {
			return code
		}
	}
	return code + ";1"
}

// speakerLabelText returns the bright bold foreground shared by the You: and
// Assistant: speaker labels (the same "who is speaking" category).
func (s *session) speakerLabelText() string {
	text, _ := s.userMessageCodes()
	return boldSGR(text)
}

// applyBaseBackground paints the theme base background across every screen
// row (including blank cells) when the theme defines Background, so light
// themes stay readable even on a dark terminal background.
func (s *session) applyBaseBackground(row string, cols int) string {
	bg := strings.TrimSpace(s.theme.Background)
	if !s.colors || bg == "" {
		return row
	}
	seq := "\x1b[" + bg + "m"
	row = strings.ReplaceAll(row, "\x1b[0m", "\x1b[0m"+seq)
	if gap := cols - markdown.VisibleWidth(row); gap > 0 {
		row += strings.Repeat(" ", gap)
	}
	return seq + row + "\x1b[0m"
}

// fillMessageBackground extends an already ANSI-styled line with background
// spaces up to width so the highlight reaches the end of the row.
func (s *session) fillMessageBackground(line, bg string, width int) string {
	if !s.colors || bg == "" || width <= 0 {
		return line
	}
	if gap := width - markdown.VisibleWidth(line); gap > 0 {
		return line + Paint(strings.Repeat(" ", gap), bg, true)
	}
	return line
}

func (s *session) sayMarkdown(text string) {
	s.separateWelcome()
	style := markdown.DefaultStyle(s.colors && s.rawMode)
	style.Text, style.Background = s.assistantMessageCodes()
	style.Heading = s.theme.Header
	style.Code = s.theme.Warning
	style.CodeBlock = s.theme.Text
	style.Link = s.theme.Prompt
	style.Muted = s.theme.Muted
	style.Plus = s.theme.Success
	style.Minus = s.theme.Error
	style.Hunk = s.theme.Prompt
	for _, line := range markdown.Render(text, style) {
		s.transcript = append(s.transcript, line)
	}
}

func sanitize(s string) string {
	var b strings.Builder
	for _, r := range s {
		if r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || r == 0x7f {
			b.WriteRune('�')
			continue
		}
		if markdown.HiddenRune(r) {
			continue
		}
		b.WriteRune(r)
	}
	return b.String()
}

func (s *session) handleCommand(line string) string {
	fields := splitCommandFields(line)
	if len(fields) == 0 {
		return ""
	}
	cmd := fields[0]
	if cmd == "/?" {
		cmd = "/help"
	}
	args := fields[1:]
	if strings.HasPrefix(cmd, "/skill:") && !s.cfg.EnableSkillCommands {
		return "error: skill commands are disabled (enable-skill-commands: false; enable with `we config set enable-skill-commands true` and /reload)"
	}
	if hasHelpFlag(args) {
		return s.commandHelpText(cmd)
	}
	spec, ok := s.lookupCommand(cmd)
	if !ok {
		return s.unknownCommandText(cmd)
	}
	if spec.Handler == nil {
		return s.unknownCommandText(cmd)
	}
	return spec.Handler(s, args)
}

func managedModeError(mode string) string {
	return config.ManagedModeError(mode)
}

func (s *session) handlePermissions(args []string) string {
	if s.permissions == nil {
		return "error: permissions service unavailable"
	}
	if len(args) > 0 && args[0] == "help" {
		return s.commandHelpText("/perm")
	}
	if len(args) == 0 || args[0] == "menu" {
		return s.openManageTrustMenu()
	}
	if args[0] == "list" {
		entries, err := s.permissions.List()
		if err != nil {
			return "error: " + err.Error()
		}
		if mp, perr := policy.Load(); perr == nil && mp != nil {
			for _, tool := range mp.DenyTools {
				entries = append(entries, perm.ListEntry{Rule: perm.Rule{Tool: tool, Resource: "*", Effect: perm.Deny, Scope: perm.Scope("managed"), Source: "managed", Created: mp.Source}})
			}
			for _, rule := range mp.DenyResources {
				entries = append(entries, perm.ListEntry{Rule: perm.Rule{Tool: rule.Tool, Resource: rule.Resource, Effect: perm.Deny, Scope: perm.Scope("managed"), Source: "managed", Created: mp.Source}})
			}
		}
		var lines []string
		lines = append(lines, "workspace: "+s.permissions.Workspace)
		lines = append(lines, "mode: "+string(s.mode))
		if len(entries) == 0 {
			lines = append(lines, "rules: none")
			return strings.Join(lines, "\n")
		}
		lines = append(lines, "rules:")
		for _, e := range entries {
			lines = append(lines, fmt.Sprintf("  [%s] %s %s %q id=%s", e.Source, e.Effect, e.Tool, e.Resource, e.ID))
		}
		return strings.Join(lines, "\n")
	}
	sub := args[0]
	rest := args[1:]
	scope := perm.Project
	scopeSet := false
	var filtered []string
	for i := 0; i < len(rest); i++ {
		if rest[i] == "--scope" && i+1 < len(rest) {
			sc, err := perm.ParseScope(rest[i+1])
			if err != nil {
				return "error: " + err.Error()
			}
			scope = sc
			scopeSet = true
			i++
			continue
		}
		filtered = append(filtered, rest[i])
	}
	rest = filtered
	switch sub {
	case "allow", "deny":
		if len(rest) == 0 {
			return "usage: /perm " + sub + " <tool|read-all|all> [resource] [--scope project|user|session]"
		}
		tool := rest[0]
		resource := ""
		explicitResource := false
		if len(rest) > 1 {
			resource = rest[1]
			explicitResource = true
		}
		effect := perm.Allow
		if sub == "deny" {
			effect = perm.Deny
		}
		if _, ok := perm.ParseDirective(tool); ok {
			rules, err := s.permissions.GrantDirective(scope, tool, resource, effect)
			if err != nil {
				return "error: " + err.Error()
			}
			lines := make([]string, 0, len(rules))
			for _, rule := range rules {
				lines = append(lines, fmt.Sprintf("rule added: [%s] %s %s %q id=%s", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID))
			}
			return strings.Join(lines, "\n")
		}
		if !explicitResource {
			resource = "*"
		}
		rule, err := s.permissions.Grant(scope, tool, resource, effect)
		if err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("rule added: [%s] %s %s %q id=%s", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
	case "read-all", "all":
		resource := ""
		if len(rest) > 0 {
			resource = rest[0]
		}
		rules, err := s.permissions.GrantDirective(scope, sub, resource, perm.Allow)
		if err != nil {
			return "error: " + err.Error()
		}
		lines := make([]string, 0, len(rules))
		for _, rule := range rules {
			lines = append(lines, fmt.Sprintf("rule added: [%s] %s %s %q id=%s", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID))
		}
		return strings.Join(lines, "\n")
	case "revoke":
		if len(rest) == 0 {
			return "usage: /perm revoke <id|tool> [resource]"
		}
		target := rest[0]
		resource := ""
		if len(rest) > 1 {
			resource = rest[1]
		}
		var scopeArg perm.Scope
		if scopeSet {
			scopeArg = scope
		}
		tool := target
		if entries, err := s.permissions.List(); err == nil {
			for _, e := range entries {
				if e.ID == target {
					removed, err := s.permissions.Revoke(scopeArg, target, "", "")
					if err != nil {
						return "error: " + err.Error()
					}
					return fmt.Sprintf("rules removed: %d", removed)
				}
			}
		}
		var removed int
		var err error
		if _, ok := perm.ParseDirective(tool); ok {
			removed, err = s.permissions.RevokeDirective(scopeArg, tool, resource)
		} else {
			removed, err = s.permissions.Revoke(scopeArg, "", tool, resource)
		}
		if err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("rules removed: %d", removed)
	case "reset":
		scopeArg := scope
		if len(rest) > 0 {
			if strings.EqualFold(rest[0], "all") {
				scopeArg = ""
			} else if sc, err := perm.ParseScope(rest[0]); err == nil {
				scopeArg = sc
			} else {
				return "error: " + err.Error()
			}
		}
		removed, err := s.permissions.Reset(scopeArg)
		if err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("rules reset: %d", removed)
	case "mode":
		if len(rest) == 0 {
			return "mode: " + string(s.mode)
		}
		m, err := perm.ParseMode(rest[0])
		if err != nil {
			return "error: " + err.Error()
		}
		if msg := managedModeError(string(m)); msg != "" {
			return msg
		}
		s.mode = core.PermissionMode(m)
		svc := &config.Service{Dir: config.DefaultDir()}
		if _, err := svc.Update(func(c *config.Config) error {
			c.PermissionMode = string(m)
			return nil
		}); err != nil {
			return "error: " + err.Error()
		}
		return "permission-mode: " + string(s.mode)
	default:
		return fmt.Sprintf("unknown /perm subcommand %q", sub)
	}
}

func (s *session) handleRedaction(args []string) string {
	if len(args) == 0 || args[0] == "status" {
		return fmt.Sprintf("redaction: %s", enabledWord(s.redaction.Enabled()))
	}
	switch args[0] {
	case "on", "off":
		enabled := args[0] == "on"
		s.redaction.SetEnabled(enabled)
		svc := &config.Service{Dir: config.DefaultDir()}
		if _, err := svc.Update(func(c *config.Config) error {
			c.Redaction.Disable = !enabled
			return nil
		}); err != nil {
			return "error: " + err.Error()
		}
		if !enabled {
			return "warning: redaction disabled; sensitive data may be sent to the LLM provider\nredaction: disabled"
		}
		return "redaction: enabled"
	case "preview":
		text := strings.Join(args[1:], " ")
		if text == "" {
			return "usage: /redaction preview TEXT"
		}
		return s.redaction.MaskForProvider(text)
	case "style":
		if len(args) < 2 {
			return "redaction.style: " + effectiveRedactionStyle(s.cfg.Redaction.Style)
		}
		st := strings.ToLower(strings.TrimSpace(args[1]))
		if st != "placeholder" && st != "surrogate" {
			return "error: usage: /redaction style placeholder|surrogate"
		}
		updated, err := s.updateRedactionConfig(func(c *config.Config) {
			c.Redaction.Style = st
		})
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		s.applyRedactionOptions(updated)
		return "redaction.style: " + effectiveRedactionStyle(updated.Redaction.Style)
	case "markers":
		return s.handleRedactionMarkers(args[1:])
	default:
		return fmt.Sprintf("unknown /redaction subcommand %q", args[0])
	}
}

func effectiveRedactionStyle(style string) string {
	style = strings.ToLower(strings.TrimSpace(style))
	if style == "surrogate" || style == "format" {
		return "surrogate"
	}
	return "placeholder"
}

func (s *session) updateRedactionConfig(fn func(*config.Config)) (config.Config, error) {
	svc := &config.Service{Dir: config.DefaultDir()}
	return svc.Update(func(c *config.Config) error {
		fn(c)
		return nil
	})
}

func (s *session) handleRedactionMarkers(args []string) string {
	sub := "show"
	if len(args) > 0 {
		sub = strings.ToLower(strings.TrimSpace(args[0]))
	}
	show := func() string {
		enabled, prefix, closeSeq, escape := s.cfg.Redaction.EffectiveRedactionMarkers()
		return fmt.Sprintf("markers: %s prefix=%q close=%q escape=%q", enabledWord(enabled), prefix, closeSeq, escape)
	}
	if sub == "show" || sub == "" {
		return show()
	}
	value := ""
	if len(args) > 1 {
		value = strings.Join(args[1:], " ")
	}
	updated, err := s.updateRedactionConfig(func(c *config.Config) {
		if c.Redaction.Markers == nil {
			c.Redaction.Markers = &config.RedactionMarkersConfig{}
		}
		switch sub {
		case "on", "off":
			b := sub == "on"
			c.Redaction.Markers.Enabled = &b
		case "prefix":
			c.Redaction.Markers.Prefix = value
		case "close":
			c.Redaction.Markers.Close = value
		case "escape":
			c.Redaction.Markers.Escape = value
		}
	})
	if err != nil || (sub != "on" && sub != "off" && value == "") {
		if err != nil {
			return "error: " + err.Error()
		}
		return "error: usage: /redaction markers [show|on|off|prefix X|close X|escape X]"
	}
	if sub != "on" && sub != "off" && sub != "prefix" && sub != "close" && sub != "escape" {
		return fmt.Sprintf("unknown /redaction markers subcommand %q", sub)
	}
	s.cfg = updated
	s.applyRedactionOptions(updated)
	out := show()
	if sub == "prefix" && (updated.Redaction.Markers.Prefix == "#[" || updated.Redaction.Markers.Prefix == "#") {
		out = "warning: prefix conflicts with Rust attributes (#[...]); escape literal markers with \\\\\n" + out
	}
	return out
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

// answerTrust resolves the project trust prompt from a typed line or a raw
// y/n key press.
func (s *session) answerTrust(line string) {
	ans := strings.ToLower(strings.TrimSpace(line))
	switch ans {
	case "y", "yes", "allow", "trust":
		if err := trust.Set(config.DefaultDir(), s.opts.WorkDir, trust.Trusted); err != nil {
			s.sayService("error: trust: " + err.Error())
			return
		}
		v := true
		s.opts.ProjectTrusted = &v
		s.trustPrompt = false
		s.trustRetry = false
		s.sayService(s.reloadConfig())
		s.sayService("trust: trusted " + s.opts.WorkDir)
	case "n", "no", "deny":
		_ = trust.Set(config.DefaultDir(), s.opts.WorkDir, trust.Denied)
		v := false
		s.opts.ProjectTrusted = &v
		s.trustPrompt = false
		s.trustRetry = false
		s.sayService("trust: denied " + s.opts.WorkDir)
	default:
		s.trustRetry = true
	}
}

func (s *session) submit(ctx context.Context, line string) {
	line = strings.TrimSpace(line)
	if line == "" && !s.wizard && !s.energyWizard && !s.setupActive() && s.trustMenu == nil {
		return
	}
	line = s.expandPastes(line)
	if s.ui != nil && s.ui.hasDialog() {
		s.ui.handleDialogLine(line)
		return
	}
	if s.trustMenu != nil {
		if s.trustMenu.stage == "resource" {
			out, done, decision, close := s.handleTrustMenuResource(line)
			s.applyTrustMenuResult(done, decision, out, close, line)
			return
		}
		done, decision, output, close := s.handleTrustMenuKey(line)
		s.applyTrustMenuResult(done, decision, output, close, line)
		return
	}
	if s.trustPrompt {
		s.answerTrust(line)
		return
	}
	if s.wizard {
		out := s.handleWizardInput(line)
		if out != "" {
			s.sayService(out)
		}
		if strings.Contains(out, "wizard saved:") && !s.setupIncomplete {
			s.maybeTrustPrompt()
		}
		return
	}
	if s.energyWizard {
		if out := s.handleEnergyInput(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.setupActive() {
		if out := s.handleSetupInput(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.picker != "" {
		if out := s.handlePickerInput(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.menu {
		if out := s.handleMenu(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if strings.HasPrefix(line, "!") {
		s.runUserBash(ctx, line)
		return
	}
	if strings.HasPrefix(line, "/") {
		fields := splitCommandFields(line)
		if len(fields) > 0 && !isBuiltinCommand(fields[0]) {
			if spec, ok := s.lookupCommand(fields[0]); ok && spec.Dynamic && hasHelpFlag(fields[1:]) {
				s.sayService(s.commandHelpText(fields[0]))
				return
			}
			if expanded, ok := s.expandCustomCommand(line); ok {
				s.sayService("> " + line)
				s.runPrompt(ctx, expanded)
				return
			}
		}
		if out := s.handleCommand(line); out != "" {
			if isHelpInvocation(line) {
				s.sayHighlightedCommands(out)
			} else {
				s.sayService(out)
			}
		}
		return
	}
	s.runPrompt(ctx, line)
}

func (s *session) runUserBash(ctx context.Context, line string) {
	cmd := strings.TrimPrefix(line, "!")
	sendToModel := false
	if strings.HasPrefix(cmd, "!") {
		sendToModel = true
		cmd = strings.TrimPrefix(cmd, "!")
	}
	cmd = strings.TrimSpace(cmd)
	if cmd == "" {
		return
	}
	timeout := time.Duration(s.cfg.Limits.BashTimeoutMS) * time.Millisecond
	if timeout <= 0 {
		timeout = shellFallbackTimeout
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	raw, _ := json.Marshal(map[string]string{"command": cmd})
	limits := tools.Limits{
		BashTimeout:    timeout,
		MaxOutputBytes: s.cfg.Limits.BashMaxOutputBytes,
		MaxReadBytes:   s.cfg.Limits.ReadMaxBytes,
		MaxSearchLines: s.cfg.Limits.SearchMaxLines,
	}
	start := time.Now()
	res, err := tools.NewBuiltins().ExecuteWithPolicy(tools.WithLimits(runCtx, limits), s.opts.WorkDir, "bash", raw, tools.StrictPolicy())
	e := toolEntry{Name: "bash (!)", Input: cmd, Start: start}
	if err != nil {
		e.Output = err.Error()
		e.IsError = true
	} else {
		e.Output = res.Output
		e.IsError = res.IsError
	}
	e.Running = false
	e.Duration = time.Since(start)
	s.toolEntries = append(s.toolEntries, e)
	s.flushToolEntries()
	if sendToModel && !e.IsError {
		s.runPrompt(ctx, "Shell output:\n"+e.Output)
	}
}

func (s *session) runPrompt(ctx context.Context, line string) {
	if s.opts.Executor == nil {
		s.sayService("error: no executor configured")
		return
	}
	if s.rawMode && s.approvalCh != nil {
		if s.busy {
			s.queueInput(line, false)
			return
		}
		s.startExec(ctx, line)
		return
	}
	expanded, attachments, err := expandAtMentions(line, s.opts.WorkDir)
	if err != nil {
		s.beginUserGroup(line)
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.beginUserGroup(line)
	approver := &tuiApprover{session: s}
	res, err := s.opts.Executor(ctx, expanded, attachments, s.history, s.mode, s.effectiveModelRef(), approver, nil)
	if err != nil {
		s.applyExecPartialResult(ctx, res)
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.applyExecResult(ctx, res)
}

func (s *session) projectTrusted() bool {
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	if s.opts.ProjectTrusted != nil {
		return *s.opts.ProjectTrusted
	}
	decision, err := trust.Get(config.DefaultDir(), ws)
	if err == nil && decision == trust.Trusted {
		return true
	}
	if err != nil || decision == trust.Ask {
		if cfg, cerr := config.Load(""); cerr == nil {
			switch strings.ToLower(strings.TrimSpace(cfg.DefaultProjectTrust)) {
			case "trusted":
				return true
			case "denied":
				return false
			}
		}
	}
	return false
}

func projectHasResources(workDir string) bool {
	if strings.TrimSpace(workDir) == "" {
		return false
	}
	for _, rel := range []string{".we", "AGENTS.md", "CLAUDE.md", "agents"} {
		if _, err := os.Stat(filepath.Join(workDir, rel)); err == nil {
			return true
		}
	}
	return false
}

func (s *session) maybeTrustPrompt() {
	if s.opts.ProjectTrusted != nil || !projectHasResources(s.opts.WorkDir) {
		return
	}
	decision, err := trust.Get(config.DefaultDir(), s.opts.WorkDir)
	if err != nil || decision != trust.Ask {
		return
	}
	if cfg, cerr := config.Load(""); cerr == nil && strings.TrimSpace(cfg.DefaultProjectTrust) != "" && strings.ToLower(strings.TrimSpace(cfg.DefaultProjectTrust)) != "ask" {
		return
	}
	s.trustPrompt = true
	s.trustRetry = false
}

func mergeSkills(base, extra []ext.Skill) []ext.Skill {
	byName := map[string]ext.Skill{}
	for _, sk := range base {
		byName[sk.Name] = sk
	}
	for _, sk := range extra {
		byName[sk.Name] = sk
	}
	out := make([]ext.Skill, 0, len(byName))
	for _, sk := range byName {
		out = append(out, sk)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func mergePrompts(base, extra []ext.Prompt) []ext.Prompt {
	byName := map[string]ext.Prompt{}
	for _, pr := range base {
		byName[pr.Name] = pr
	}
	for _, pr := range extra {
		byName[pr.Name] = pr
	}
	out := make([]ext.Prompt, 0, len(byName))
	for _, pr := range byName {
		out = append(out, pr)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Name < out[j].Name })
	return out
}

func (s *session) loadExtraThemes() {
	extra := map[string]Theme{}
	for _, t := range LoadThemePaths(s.themePaths...) {
		if _, exists := extra[t.Name]; !exists {
			extra[t.Name] = t
		}
	}
	s.extraThemes = extra
}

func (s *session) lookupTheme(name string) (Theme, bool) {
	if t, ok := s.extraThemes[name]; ok {
		return t, true
	}
	if s.noThemes {
		t, ok := builtinThemes[name]
		return t, ok
	}
	return LookupTheme(name)
}

func (s *session) themeNames() []string {
	seen := map[string]bool{}
	var out []string
	add := func(names []string) {
		for _, n := range names {
			if n != "" && !seen[n] {
				seen[n] = true
				out = append(out, n)
			}
		}
	}
	if !s.noThemes {
		add(ThemeNames())
	} else {
		add(BuiltinThemeNames)
	}
	for n := range s.extraThemes {
		add([]string{n})
	}
	sort.Strings(out)
	return out
}

func (s *session) loadResources() {
	agentDir := config.DefaultDir()
	ws := s.opts.WorkDir
	if ws == "" {
		ws = "."
	}
	var skillRoots []string
	var promptRoots []string
	if !s.noSkills {
		skillRoots = append(skillRoots,
			filepath.Join(agentDir, "skills"),
			filepath.Join(agentDir, "ext"),
		)
		// Agent Skills (.agents/skills) are compatible with pi. User-level
		// skills are always available; project-level only for trusted workspaces.
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			skillRoots = append(skillRoots, filepath.Join(home, ".agents", "skills"))
		}
	}
	if !s.noPrompts {
		promptRoots = append(promptRoots, filepath.Join(agentDir, "prompts"))
	}
	if s.projectTrusted() {
		if !s.noSkills {
			skillRoots = append(skillRoots,
				filepath.Join(ws, ".agents", "skills"),
				filepath.Join(ws, ".we", "skills"),
				filepath.Join(ws, ".we", "ext"),
			)
		}
		if !s.noPrompts {
			promptRoots = append(promptRoots, filepath.Join(ws, ".we", "prompts"))
		}
	}
	baseSkills := ext.LoadSkills(skillRoots...)
	basePrompts := ext.LoadPrompts(promptRoots...)
	s.skills = mergeSkills(baseSkills, ext.LoadSkillPaths(s.skillPaths...))
	s.prompts = mergePrompts(basePrompts, ext.LoadPromptPaths(s.promptPaths...))
	validSkills := make([]ext.Skill, 0, len(s.skills))
	for _, sk := range s.skills {
		if strings.TrimSpace(sk.Path) != "" {
			_, ds, err := ext.ValidateSkill(sk.Path)
			if err != nil || len(ds) > 0 {
				reason := ""
				if err != nil {
					reason = err.Error()
				} else {
					reason = ds[0].Field + ": " + ds[0].Message
				}
				s.say(fmt.Sprintf("warning: skill %q skipped: %s", sk.Name, reason))
				continue
			}
		}
		validSkills = append(validSkills, sk)
	}
	s.skills = validSkills
	for _, sk := range s.skills {
		if isBuiltinCommand("/skill:" + sk.Name) {
			s.say("warning: custom command /skill:" + sk.Name + " conflicts with a built-in command; built-in wins")
		}
	}
	for _, pr := range s.prompts {
		if isBuiltinCommand("/" + pr.Name) {
			s.say("warning: custom command /" + pr.Name + " conflicts with a built-in command; built-in wins")
		}
	}
	s.loadExtraThemes()
}

func (s *session) expandCustomCommand(line string) (string, bool) {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return "", false
	}
	cmd := fields[0]
	args := strings.TrimSpace(strings.TrimPrefix(line, cmd))
	if strings.HasPrefix(cmd, "/skill:") {
		if !s.cfg.EnableSkillCommands {
			return "", false
		}
		name := strings.TrimPrefix(cmd, "/skill:")
		for _, sk := range s.skills {
			if sk.Name == name {
				text := sk.Content
				if args != "" {
					text += "\n\n" + args
				}
				return text, true
			}
		}
		return "", false
	}
	name := strings.TrimPrefix(cmd, "/")
	for _, pr := range s.prompts {
		if pr.Name == name {
			return ext.ExpandPrompt(pr.Content, args), true
		}
	}
	return "", false
}

func (s *session) startExec(ctx context.Context, line string) {
	expanded, attachments, err := expandAtMentions(line, s.opts.WorkDir)
	s.beginUserGroup(line)
	if err != nil {
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.busy = true
	s.busyStart = time.Now()
	s.busySent = len([]byte(expanded))
	for _, a := range attachments {
		s.busySent += len([]byte(a.Data))
	}
	for _, m := range s.history {
		s.busySent += len([]byte(fmt.Sprint(m.Content)))
	}
	s.iterTXBytes = s.busySent
	s.iterRXBytes = 0
	s.iterTXToks = s.approxTokens(s.busySent)
	s.iterRXToks = 0
	s.tps.Reset()
	execCtx, cancel := context.WithCancel(ctx)
	s.execCancel = cancel
	approver := &tuiApprover{session: s}
	history := s.history
	mode := s.mode
	ref := s.effectiveModelRef()
	events := make(chan core.Event, streamEventBatch)
	s.execEvents = events
	s.streamText = ""
	s.streamThinking = ""
	s.streamCommitted = false
	s.retryAttempt = 0
	s.retryTotal = 0
	s.retryDelay = 0
	onEvent := func(ev core.Event) {
		select {
		case events <- ev:
		case <-execCtx.Done():
		}
	}
	go func() {
		res, err := s.opts.Executor(execCtx, expanded, attachments, history, mode, ref, approver, onEvent)
		s.execDone <- execOutcome{line: line, res: res, err: err}
	}()
}

func (s *session) approxTokens(bytes int) int {
	if bytes <= 0 {
		return 0
	}
	return (bytes + 3) / 4
}

func (s *session) clearRetryStatus() {
	s.retryAttempt = 0
	s.retryTotal = 0
	s.retryDelay = 0
}

func (s *session) handleStreamEvent(ev core.Event) {
	switch ev.Type {
	case core.EventRetry:
		s.retryAttempt = ev.RetryAttempt
		s.retryTotal = ev.RetryTotal
		s.retryDelay = time.Duration(ev.DelayMs) * time.Millisecond
	case core.EventTextDelta:
		s.clearRetryStatus()
		s.streamText += ev.Delta
	case core.EventThinkingDelta:
		s.clearRetryStatus()
		s.ensureIntermediateGroup()
		s.streamThinking += ev.Delta
	case core.EventTurnEnd:
		s.clearRetryStatus()
		s.flushToolEntries()
		text := s.streamText
		if strings.TrimSpace(text) == "" {
			text = ev.Delta
		}
		s.streamText = ""
		s.streamThinking = ""
		if strings.TrimSpace(text) != "" {
			s.lastResp = text
			s.beginAssistantGroup()
			s.sayMarkdown(text)
			s.ensureBlankLine()
			s.streamCommitted = true
		}
	case core.EventUserMessage:
		s.flushToolEntries()
		if strings.TrimSpace(ev.Delta) != "" {
			s.beginUserGroup(ev.Delta)
		}
	case core.EventToolStart:
		s.clearRetryStatus()
		s.ensureIntermediateGroup()
		s.toolEntries = append(s.toolEntries, toolEntry{Name: ev.Tool, Input: ev.Input, Running: true, Start: time.Now()})
	case core.EventToolEnd:
		for i := len(s.toolEntries) - 1; i >= 0; i-- {
			e := &s.toolEntries[i]
			if e.Name == ev.Tool && e.Running {
				e.Output = ev.Output
				e.IsError = ev.IsError
				e.Running = false
				if ev.DurationMs > 0 {
					e.Duration = time.Duration(ev.DurationMs) * time.Millisecond
				} else {
					e.Duration = time.Since(e.Start)
				}
				break
			}
		}
	}
	if ev.Delta != "" && (ev.Type == core.EventTextDelta || ev.Type == core.EventThinkingDelta) {
		s.iterRXBytes += len([]byte(ev.Delta))
		s.iterRXToks = s.approxTokens(len([]byte(s.streamText + s.streamThinking)))
		s.tps.AddBytes(time.Now(), len([]byte(ev.Delta)), s.tpsWindow())
	}
}

func (s *session) drainExecEvents() {
	for s.execEvents != nil {
		select {
		case ev := <-s.execEvents:
			s.handleStreamEvent(ev)
		default:
			return
		}
	}
}

func (s *session) finishExec(ctx context.Context, out execOutcome) {
	// All executor events are sent before execDone; drain any queued events
	// first so tool entries and streamed text keep their chronological order.
	s.drainExecEvents()
	if out.err == nil {
		if out.res.Usage.RequestBytes > 0 {
			s.iterTXBytes = out.res.Usage.RequestBytes
		}
		if out.res.Usage.ResponseBytes > 0 {
			s.iterRXBytes = out.res.Usage.ResponseBytes
		}
		if out.res.Usage.InputTokens > 0 {
			s.iterTXToks = out.res.Usage.InputTokens
		} else if s.iterTXToks == 0 {
			s.iterTXToks = s.approxTokens(s.iterTXBytes)
		}
		if out.res.Usage.OutputTokens > 0 {
			s.iterRXToks = out.res.Usage.OutputTokens
		}
	}
	s.busy = false
	s.execEvents = nil
	s.streamText = ""
	s.streamThinking = ""
	s.tps.Reset()
	s.clearRetryStatus()
	if s.execCancel != nil {
		s.execCancel()
		s.execCancel = nil
	}
	s.pendingApproval = nil
	s.flushToolEntries()
	if out.err != nil {
		s.applyExecPartialResult(ctx, out.res)
		s.ensureIntermediateGroup()
		if strings.Contains(out.err.Error(), "context canceled") {
			s.say("aborted")
		} else {
			s.say("error: " + out.err.Error())
		}
		s.ensureBlankLine()
	} else {
		s.applyExecResult(ctx, out.res)
	}
	s.scroll = 0
}

func (s *session) queueInput(line string, followUp bool) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if s.queue == nil {
		s.sayService("error: queue unavailable")
		return
	}
	expanded, attachments, err := expandAtMentions(line, s.opts.WorkDir)
	if err != nil {
		s.sayService("error: " + err.Error())
		return
	}
	if followUp {
		if err := s.queue.FollowUp(expanded, attachments); err != nil {
			s.sayService("error: " + err.Error())
			return
		}
		s.say("queued follow-up: " + line)
		return
	}
	if err := s.queue.Steer(expanded, attachments); err != nil {
		s.sayService("error: " + err.Error())
		return
	}
	s.say("queued steering: " + line)
}

func (s *session) hasQueued() bool {
	if s.queue == nil {
		return false
	}
	steering, followUps := s.queue.QueuedPrompts()
	return len(steering) > 0 || len(followUps) > 0
}

func (s *session) dequeueToEditor() string {
	n := 0
	var parts []string
	if len(s.editBuffer) > 0 {
		parts = append(parts, string(s.editBuffer))
	}
	if s.queue != nil {
		steering, followUps := s.queue.DequeueQueues()
		for _, q := range steering {
			parts = append(parts, q)
			n++
		}
		for _, q := range followUps {
			parts = append(parts, q)
			n++
		}
	}
	if n == 0 {
		return "queue: empty"
	}
	text := strings.Join(parts, "\n")
	s.editBuffer = []rune(text)
	s.cursor = len(s.editBuffer)
	return fmt.Sprintf("returned %d queued message(s) to editor", n)
}

func (s *session) pendingZoneLines() []string {
	var lines []string
	if s.queue != nil {
		steering, followUps := s.queue.QueuedPrompts()
		if len(steering) > 0 {
			lines = append(lines, fmt.Sprintf("Steering: %s", steering[0]))
		}
		if len(followUps) > 0 {
			lines = append(lines, fmt.Sprintf("Follow-up: %s", followUps[0]))
		}
	}
	if len(lines) > 0 {
		lines = append(lines, "Alt+Up return queue · Esc abort")
	}
	return lines
}

func truncateLine(s string, max int) string {
	s = strings.ReplaceAll(strings.ReplaceAll(s, "\r", ""), "\n", " ")
	if max > 0 && len([]rune(s)) > max {
		return string([]rune(s)[:max-1]) + "…"
	}
	return s
}

func (s *session) renderToolEntry(e toolEntry) []string {
	status := "running"
	if !e.Running {
		if e.IsError {
			status = "error"
		} else {
			status = "ok"
		}
	}
	head := "[tool] " + e.Name + " (" + status + ")"
	if !e.Running && e.Duration > 0 {
		head += fmt.Sprintf(" %dms", e.Duration.Milliseconds())
	}
	if strings.TrimSpace(e.Input) != "" {
		head += " " + truncateLine(sanitize(e.Input), maxDebugInputRunes)
	}
	lines := []string{head}
	if strings.TrimSpace(e.Output) == "" {
		return lines
	}
	body := strings.Split(strings.TrimRight(e.Output, "\n"), "\n")
	limit := 8
	if s.toolExpanded {
		limit = len(body)
	}
	for i := 0; i < len(body) && i < limit; i++ {
		lines = append(lines, "  "+sanitize(body[i]))
	}
	if len(body) > limit {
		lines = append(lines, fmt.Sprintf("  ... %d more lines (Ctrl+O to expand)", len(body)-limit))
	}
	return lines
}

func (s *session) flushToolEntries() {
	if len(s.toolEntries) == 0 {
		return
	}
	s.ensureIntermediateGroup()
	for _, e := range s.toolEntries {
		for _, line := range s.renderToolEntry(e) {
			s.transcript = append(s.transcript, line)
		}
	}
	s.toolEntries = nil
}

func (s *session) accountUsage(u core.Usage) {
	s.usage.InputTokens += u.InputTokens
	s.usage.OutputTokens += u.OutputTokens
	s.usage.TotalTokens += u.TotalTokens
	s.usage.RequestBytes += u.RequestBytes
	s.usage.ResponseBytes += u.ResponseBytes
	s.usage.DurationMs += u.DurationMs
	s.usage.EnergyKWh += u.EnergyKWh
	s.usage.Cost += u.Cost
	if u.CostKnown {
		s.usage.CostKnown = true
		s.usage.Currency = u.Currency
	}
}

func (s *session) applyExecPartialResult(ctx context.Context, res core.Result) {
	if len(res.Messages) > 0 {
		s.history = res.Messages
	}
	s.accountUsage(res.Usage)
	if len(res.Messages) > 0 {
		s.scroll = 0
		s.saveCurrentSession(ctx)
	}
}

func (s *session) applyExecResult(ctx context.Context, res core.Result) {
	s.history = res.Messages
	s.accountUsage(res.Usage)
	if res.Text != "" {
		s.lastResp = res.Text
		if !s.streamCommitted {
			s.beginAssistantGroup()
			s.sayMarkdown(res.Text)
			s.ensureBlankLine()
		}
	}
	s.scroll = 0
	s.saveCurrentSession(ctx)
}

func (s *session) handleTheme(args []string) string {
	if len(args) == 0 {
		return "theme: " + s.themeName + "\navailable: " + strings.Join(s.themeNames(), ", ")
	}
	name := strings.TrimSpace(args[0])
	t, ok := s.lookupTheme(name)
	if !ok {
		return fmt.Sprintf("error: unknown theme %q (available: %s)", name, strings.Join(s.themeNames(), ", "))
	}
	s.themeName = name
	s.theme = t
	svc := &config.Service{Dir: config.DefaultDir()}
	if _, err := svc.Update(func(c *config.Config) error {
		c.Theme = name
		return nil
	}); err != nil {
		return "error: " + err.Error()
	}
	return "theme: " + name
}

func (s *session) language() i18n.Lang {
	if s.lang == "" {
		return i18n.EN
	}
	return s.lang
}

func (s *session) tr(key string, args ...any) string {
	return i18n.T(s.language(), key, args...)
}

func (s *session) reloadConfig() string {
	cfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted())
	if err != nil {
		return "error: " + err.Error()
	}
	s.cfg = cfg
	s.lang = i18n.Resolve(cfg.UI.Lang)
	s.loadResources()
	if strings.TrimSpace(cfg.Theme) != "" {
		if t, ok := s.lookupTheme(cfg.Theme); ok {
			s.themeName = cfg.Theme
			s.theme = t
		}
	}
	if ref, err := cfg.DefaultModelRef(); err == nil {
		s.modelRef = ref
	} else if cfg.DefaultModel != "" {
		s.modelRef = cfg.DefaultModel
	}
	s.setupIncomplete = config.MissingSetup(cfg, config.DefaultDir()) != nil
	if m, err := perm.ParseMode(cfg.PermissionMode); err == nil {
		s.mode = core.PermissionMode(m)
	}
	if s.redaction != nil {
		s.applyRedactionOptions(cfg)
	}
	s.scrollbarMode = normalizeScrollbarMode(cfg.FullscreenScrollbar)
	s.doubleEscapeAction = normalizeDoubleEscapeAction(cfg.DoubleEscapeAction)
	s.hideThinking = cfg.HideThinkingBlock
	return fmt.Sprintf("reloaded: theme=%s mode=%s redaction=%s model=%s skills=%d prompts=%d", s.themeName, s.mode, enabledWord(s.redaction.Enabled()), s.modelRef, len(s.skills), len(s.prompts))
}

func (s *session) settingsMenuText() string {
	redactState := "disabled"
	if s.redaction != nil {
		redactState = enabledWord(s.redaction.Enabled())
	}
	selector := s.cfg.DefaultModel
	if selector == "" {
		selector = s.modelRef
	}
	return strings.Join([]string{
		s.tr("settings.title"),
		"  1  Permission mode  [" + string(s.mode) + "]   chat|ask|read-all|accept-edits|full-access|all",
		"  2  Default model    [" + selector + "]   provider/model[:thinking]|last|default|auto",
		"  3  Theme            [" + s.themeName + "]   built-in and user YAML themes",
		"  4  Toggle redaction [" + redactState + "]",
		"  5  Show effective configuration (YAML)",
		"  6  Reload configuration from disk",
		"  7  Keybindings      hotkeys/menu editor",
		"  8  Mouse capture    [" + enabledWord(s.mouse) + "] click/wheel in TUI",
		"  9  Provider wizard  add provider/model and credential (no echo in raw mode)",
		"  10 Scrollbar mode   [" + s.scrollbarMode + "]   auto|always|hidden",
		"  11 Double Esc       [" + s.doubleEscapeAction + "]   tree|fork|none",
		"  12 Skill commands   [" + enabledWord(s.cfg.EnableSkillCommands) + "]   /skill:<name>",
		"  13 Scroll lines     [" + fmt.Sprintf("%d", s.scrollStep()) + "]   wheel step " + fmt.Sprintf("%d..%d", config.MinScrollLines, config.MaxScrollLines),
		"  14 Quiet startup    [" + s.cfg.QuietStartup + "]   false|true|header",
		"  15 TUI mode         [" + s.cfg.TuiMode + "]   fullscreen|regular",
		"  16 Log level        [" + s.cfg.LogLevel + "]   debug|info|warn|error",
		"  17 Max tokens       [" + fmt.Sprintf("%d", s.cfg.MaxTokens) + "]",
		"  18 Max steps        [" + fmt.Sprintf("%d", s.cfg.MaxSteps) + "]",
		"  19 Session dir      [" + s.cfg.SessionDir + "]",
		"  20 Redaction entities  [" + strings.Join(s.cfg.Redaction.Entities, ",") + "]",
		"  21 Redaction allowlist [" + strings.Join(s.cfg.Redaction.Allowlist, ",") + "]",
		"  22 Redaction tags      [" + formatRedactionTags(s.cfg.Redaction.Tags) + "]",
		"  23 Compaction         [" + enabledWord(s.cfg.Compaction.Enabled) + "]   auto context compaction",
		"  24 Compaction reserve [" + fmt.Sprintf("%d", s.cfg.Compaction.ReserveTokens) + "]   tokens",
		"  25 Compaction keep    [" + fmt.Sprintf("%d", s.cfg.Compaction.KeepRecentTokens) + "]   recent tokens (0=6 msgs)",
		"  26 Branch summary     [" + enabledWord(s.cfg.Compaction.BranchSummary) + "]   on fork",
		"  27 Language           [" + s.cfg.UI.Lang + "]   auto|ru|en",
		"  28 Subagent max depth [" + fmt.Sprintf("%d", s.cfg.SubagentMaxDepth) + "]",
		"  29 Resource limits    [bash=" + fmt.Sprintf("%d", s.cfg.Limits.BashTimeoutMS) + "ms, llm=" + fmt.Sprintf("%d", s.cfg.Limits.LLMTimeoutSeconds) + "s, session-tokens=" + fmt.Sprintf("%d", s.cfg.Limits.SessionMaxTokens) + "]",
		"  30 Strict config     [" + enabledWord(s.cfg.StrictConfig) + "]   unknown keys fail closed",
		"  31 Project trust     [" + s.cfg.DefaultProjectTrust + "]   ask|trusted|denied",
		"  32 Hide thinking     [" + enabledWord(s.cfg.HideThinkingBlock) + "]   hide streaming thinking blocks",
		"  33 Auto-continue     [" + enabledWord(s.cfg.AutoContinueAtUsageLimit) + "]   wait for usage-limit reset and continue",
		"  34 Tokens/sec window [" + fmt.Sprintf("%d", s.cfg.TpsWindowSeconds) + "]   Working tok/s sliding window " + fmt.Sprintf("%d..%d", config.MinTpsWindowSeconds, config.MaxTpsWindowSeconds) + "s",
		"  search <text>       filter settings by keyword",
		"  0  Back",
	}, "\n")
}

func (s *session) handleMenu(line string) string {
	line = strings.TrimSpace(line)
	if line == "" {
		return s.settingsMenuText()
	}
	if strings.HasPrefix(strings.ToLower(line), "search ") {
		q := strings.ToLower(strings.TrimSpace(line[len("search "):]))
		if q == "" {
			return "usage: search <keyword>"
		}
		var matches []string
		for _, l := range strings.Split(s.settingsMenuText(), "\n") {
			if strings.Contains(strings.ToLower(l), q) {
				matches = append(matches, l)
			}
		}
		if len(matches) == 0 {
			return "settings search: no matches"
		}
		return "settings matches:\n" + strings.Join(matches, "\n")
	}
	if s.menuStage == "keys" || s.menuStage == "keyaction" || s.menuStage == "keyedit" {
		return s.handleKeybindingsMenu(line)
	}
	if s.menuStage == "limits" {
		s.menuStage = ""
		switch line {
		case "0", "q", "back":
			return s.settingsMenuText()
		case "1":
			s.menuStage = "limit_bash_timeout"
			return "enter limits.bash-timeout-ms (positive integer):"
		case "2":
			s.menuStage = "limit_bash_output"
			return "enter limits.bash-max-output-bytes (positive integer):"
		case "3":
			s.menuStage = "limit_read_bytes"
			return "enter limits.read-max-bytes (positive integer):"
		case "4":
			s.menuStage = "limit_search_lines"
			return "enter limits.search-max-lines (positive integer):"
		case "5":
			s.menuStage = "limit_llm_timeout"
			return "enter limits.llm-timeout-seconds (positive integer):"
		case "6":
			s.menuStage = "limit_ext_timeout"
			return "enter limits.extension-timeout-seconds (positive integer):"
		case "7":
			s.menuStage = "limit_session_tokens"
			return "enter limits.session-max-tokens (0 = unlimited):"
		case "8":
			s.menuStage = "limit_session_cost"
			return "enter limits.session-max-cost (0 = unlimited):"
		case "9":
			s.menuStage = "limit_session_duration"
			return "enter limits.session-max-duration-seconds (0 = unlimited):"
		case "10":
			s.menuStage = "limit_parallel_subagents"
			return "enter limits.parallel-subagents (positive integer):"
		case "11":
			s.menuStage = "limit_bash_memory"
			return "enter limits.bash-memory-mb (0 = unlimited):"
		case "12":
			s.menuStage = "limit_bash_processes"
			return "enter limits.bash-process-max (0 = unlimited):"
		case "13":
			s.menuStage = "limit_bash_file_size"
			return "enter limits.bash-file-size-mb (0 = unlimited):"
		default:
			return "unknown limit item " + line
		}
	}
	if strings.HasPrefix(s.menuStage, "limit_") {
		stage := s.menuStage
		s.menuStage = ""
		if out, ok := s.applyLimitSetting(stage, line); ok {
			return out
		}
	}
	if s.menuStage != "" {
		stage := s.menuStage
		s.menuStage = ""
		switch stage {
		case "mode":
			m, err := perm.ParseMode(line)
			if err != nil {
				return "error: " + err.Error()
			}
			if msg := managedModeError(string(m)); msg != "" {
				return msg
			}
			s.mode = core.PermissionMode(m)
			svc := &config.Service{Dir: config.DefaultDir()}
			if _, err := svc.Update(func(c *config.Config) error { c.PermissionMode = string(m); return nil }); err != nil {
				return "error: " + err.Error()
			}
			return "applied: mode=" + string(s.mode)
		case "model":
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { return c.SetDefaultModel(line) })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			if ref, err := updated.DefaultModelRef(); err == nil {
				s.modelRef = ref
			}
			return "applied: model=" + s.modelRef
		case "theme":
			return s.handleTheme([]string{line})
		case "scrollbar":
			m := normalizeScrollbarMode(line)
			if m != "auto" && m != "always" && m != "hidden" {
				return "error: invalid scrollbar mode (auto|always|hidden)"
			}
			s.scrollbarMode = m
			svc := &config.Service{Dir: config.DefaultDir()}
			if _, err := svc.Update(func(c *config.Config) error { c.FullscreenScrollbar = m; return nil }); err != nil {
				return "error: " + err.Error()
			}
			return "applied: scrollbar=" + m
		case "doubleescape":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "tree" && m != "fork" && m != "none" {
				return "error: invalid double-escape-action (tree|fork|none)"
			}
			s.doubleEscapeAction = m
			svc := &config.Service{Dir: config.DefaultDir()}
			if _, err := svc.Update(func(c *config.Config) error { c.DoubleEscapeAction = m; return nil }); err != nil {
				return "error: " + err.Error()
			}
			return "applied: double-escape-action=" + m
		case "scrolllines":
			n := 0
			if _, err := fmt.Sscanf(line, "%d", &n); err != nil || n < config.MinScrollLines || n > config.MaxScrollLines {
				return fmt.Sprintf("error: invalid scroll-lines (%d..%d)", config.MinScrollLines, config.MaxScrollLines)
			}
			s.cfg.ScrollLines = n
			svc := &config.Service{Dir: config.DefaultDir()}
			if _, err := svc.Update(func(c *config.Config) error { c.ScrollLines = n; return nil }); err != nil {
				return "error: " + err.Error()
			}
			return fmt.Sprintf("applied: scroll-lines=%d", n)
		case "tpswindow":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n < config.MinTpsWindowSeconds || n > config.MaxTpsWindowSeconds {
				return fmt.Sprintf("error: invalid tps-window-seconds (%d..%d)", config.MinTpsWindowSeconds, config.MaxTpsWindowSeconds)
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.TpsWindowSeconds = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: tps-window-seconds=%d", n)
		case "quietstartup":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "false" && m != "true" && m != "header" {
				return "error: invalid quiet-startup (false|true|header)"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.QuietStartup = m; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return "applied: quiet-startup=" + m
		case "tuimode":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "fullscreen" && m != "regular" {
				return "error: invalid tui-mode (fullscreen|regular)"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.TuiMode = m; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return "applied: tui-mode=" + m + " (next start)"
		case "loglevel":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "debug" && m != "info" && m != "warn" && m != "error" {
				return "error: invalid log-level (debug|info|warn|error)"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.LogLevel = m; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return "applied: log-level=" + m
		case "maxtokens":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n <= 0 {
				return "error: max-tokens must be a positive integer"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.MaxTokens = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: max-tokens=%d", n)
		case "maxsteps":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n <= 0 {
				return "error: max-steps must be a positive integer"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.MaxSteps = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: max-steps=%d", n)
		case "sessiondir":
			dir := strings.TrimSpace(line)
			if strings.EqualFold(dir, "default") || dir == "-" {
				dir = ""
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.SessionDir = dir; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			if dir == "" {
				dir = "default"
			}
			return "applied: session-dir=" + dir + " (next start)"
		case "redentities":
			list := splitSettingList(line)
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.Redaction.Entities = list; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			s.applyRedactionOptions(updated)
			return "applied: redaction.entities=" + strings.Join(list, ",")
		case "redallowlist":
			list := splitSettingList(line)
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.Redaction.Allowlist = list; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			s.applyRedactionOptions(updated)
			return "applied: redaction.allowlist=" + strings.Join(list, ",")
		case "redtags":
			tags := parseRedactionTags(line)
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.Redaction.Tags = tags; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			s.applyRedactionOptions(updated)
			return "applied: redaction.tags=" + formatRedactionTags(tags)
		case "compactionreserve":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n < 0 {
				return "error: compaction reserve-tokens must be a non-negative integer"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.Compaction.ReserveTokens = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: compaction.reserve-tokens=%d", n)
		case "compactionkeep":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n < 0 {
				return "error: compaction keep-recent-tokens must be a non-negative integer"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.Compaction.KeepRecentTokens = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: compaction.keep-recent-tokens=%d", n)
		case "lang":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "auto" && m != "ru" && m != "en" {
				return "error: invalid language (auto|ru|en)"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.UI.Lang = m; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			s.lang = i18n.Resolve(m)
			return s.tr("lang.applied", m)
		case "projecttrust":
			m := strings.ToLower(strings.TrimSpace(line))
			if m != "ask" && m != "trusted" && m != "denied" {
				return "error: invalid default-project-trust (ask|trusted|denied)"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.DefaultProjectTrust = m; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return "applied: default-project-trust=" + m
		case "subagentdepth":
			n, err := strconv.Atoi(strings.TrimSpace(line))
			if err != nil || n < 1 {
				return "error: subagent-max-depth must be >= 1"
			}
			svc := &config.Service{Dir: config.DefaultDir()}
			updated, err := svc.Update(func(c *config.Config) error { c.SubagentMaxDepth = n; return nil })
			if err != nil {
				return "error: " + err.Error()
			}
			s.cfg = updated
			return fmt.Sprintf("applied: subagent-max-depth=%d", n)
		}
	}
	switch line {
	case "0", "q", "back", "/config", "/setup", "/settings":
		s.menu = false
		return ""
	case "1":
		s.menuStage = "mode"
		return "select mode [chat|ask|read-all|accept-edits|full-access|all]:"
	case "2":
		s.menuStage = "model"
		return "enter default-model (provider/model[:thinking]|last|default|auto):"
	case "3":
		s.menuStage = "theme"
		return "select theme (" + strings.Join(s.themeNames(), ", ") + "):"
	case "4":
		if s.redaction != nil && s.redaction.Enabled() {
			return s.handleRedaction([]string{"off"})
		}
		return s.handleRedaction([]string{"on"})
	case "5":
		cfg, err := config.LoadWorkspace("", s.opts.WorkDir, s.projectTrusted())
		if err != nil {
			return "error: " + err.Error()
		}
		data, err := config.Render(cfg, "yaml", false)
		if err != nil {
			return "error: " + err.Error()
		}
		return string(data)
	case "6":
		return s.reloadConfig()
	case "7":
		s.menuStage = "keys"
		return s.keybindingsMenuText()
	case "9":
		s.menu = false
		return s.startWizard()
	case "10", "s":
		s.menuStage = "scrollbar"
		return "select scrollbar mode [auto|always|hidden]:"
	case "11":
		s.menuStage = "doubleescape"
		return "select double Escape action [tree|fork|none]:"
	case "12":
		s.cfg.EnableSkillCommands = !s.cfg.EnableSkillCommands
		svc := &config.Service{Dir: config.DefaultDir()}
		if _, err := svc.Update(func(c *config.Config) error {
			c.EnableSkillCommands = s.cfg.EnableSkillCommands
			return nil
		}); err != nil {
			return "error: " + err.Error()
		}
		return "skill commands: " + enabledWord(s.cfg.EnableSkillCommands)
	case "13":
		s.menuStage = "scrolllines"
		return fmt.Sprintf("select scroll-lines [%d..%d]:", config.MinScrollLines, config.MaxScrollLines)
	case "14":
		s.menuStage = "quietstartup"
		return "select quiet-startup [false|true|header]:"
	case "15":
		s.menuStage = "tuimode"
		return "select tui-mode [fullscreen|regular]:"
	case "16":
		s.menuStage = "loglevel"
		return "select log-level [debug|info|warn|error]:"
	case "17":
		s.menuStage = "maxtokens"
		return "enter max-tokens (positive integer):"
	case "18":
		s.menuStage = "maxsteps"
		return "enter max-steps (positive integer):"
	case "19":
		s.menuStage = "sessiondir"
		return "enter session directory (or 'default' to clear):"
	case "20":
		s.menuStage = "redentities"
		return "enter redaction entities (comma-separated, 'none' to clear):"
	case "21":
		s.menuStage = "redallowlist"
		return "enter redaction allowlist (comma-separated, 'none' to clear):"
	case "22":
		s.menuStage = "redtags"
		return "enter redaction tags (literal:TAG, comma-separated, 'none' to clear):"
	case "23":
		s.cfg.Compaction.Enabled = !s.cfg.Compaction.Enabled
		svc := &config.Service{Dir: config.DefaultDir()}
		updated, err := svc.Update(func(c *config.Config) error { c.Compaction.Enabled = s.cfg.Compaction.Enabled; return nil })
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		return "compaction: " + enabledWord(s.cfg.Compaction.Enabled)
	case "24":
		s.menuStage = "compactionreserve"
		return "enter compaction reserve-tokens (non-negative integer):"
	case "25":
		s.menuStage = "compactionkeep"
		return "enter compaction keep-recent-tokens (0 = keep 6 messages):"
	case "26":
		s.cfg.Compaction.BranchSummary = !s.cfg.Compaction.BranchSummary
		svc := &config.Service{Dir: config.DefaultDir()}
		updated, err := svc.Update(func(c *config.Config) error { c.Compaction.BranchSummary = s.cfg.Compaction.BranchSummary; return nil })
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		return "branch summary: " + enabledWord(s.cfg.Compaction.BranchSummary)
	case "27":
		s.menuStage = "lang"
		return "select language [auto|ru|en]:"
	case "28":
		s.menuStage = "subagentdepth"
		return "enter subagent-max-depth (>= 1):"
	case "29":
		s.menuStage = "limits"
		return s.limitsMenuText()
	case "31":
		s.menuStage = "projecttrust"
		return "select default-project-trust [ask|trusted|denied]:"
	case "32":
		s.hideThinking = !s.hideThinking
		svc := &config.Service{Dir: config.DefaultDir()}
		updated, err := svc.Update(func(c *config.Config) error { c.HideThinkingBlock = s.hideThinking; return nil })
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		return "hide-thinking-block: " + enabledWord(s.hideThinking)
	case "33":
		s.cfg.AutoContinueAtUsageLimit = !s.cfg.AutoContinueAtUsageLimit
		svc := &config.Service{Dir: config.DefaultDir()}
		updated, err := svc.Update(func(c *config.Config) error { c.AutoContinueAtUsageLimit = s.cfg.AutoContinueAtUsageLimit; return nil })
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		return "auto-continue-at-usage-limit: " + enabledWord(s.cfg.AutoContinueAtUsageLimit)
	case "34":
		s.menuStage = "tpswindow"
		return fmt.Sprintf("enter tps-window-seconds (%d..%d):", config.MinTpsWindowSeconds, config.MaxTpsWindowSeconds)
	case "30":
		s.cfg.StrictConfig = !s.cfg.StrictConfig
		svc := &config.Service{Dir: config.DefaultDir()}
		updated, err := svc.Update(func(c *config.Config) error { c.StrictConfig = s.cfg.StrictConfig; return nil })
		if err != nil {
			return "error: " + err.Error()
		}
		s.cfg = updated
		return "strict-config: " + enabledWord(s.cfg.StrictConfig)
	case "8":
		s.mouse = !s.mouse
		svc := &config.Service{Dir: config.DefaultDir()}
		if _, err := svc.Update(func(c *config.Config) error { c.Mouse = s.mouse; return nil }); err != nil {
			return "error: " + err.Error()
		}
		if s.rawMode {
			if s.mouse {
				_, _ = fmt.Fprint(s.out, "\x1b[?1000h\x1b[?1006h")
			} else {
				_, _ = fmt.Fprint(s.out, "\x1b[?1006l\x1b[?1000l")
			}
		}
		return "mouse: " + enabledWord(s.mouse)
	default:
		return "unknown menu item " + line + "\n" + s.settingsMenuText()
	}
}

func (s *session) limitsMenuText() string {
	return strings.Join([]string{
		"Resource limits:",
		"  1  bash-timeout-ms              [" + fmt.Sprintf("%d", s.cfg.Limits.BashTimeoutMS) + "]",
		"  2  bash-max-output-bytes        [" + fmt.Sprintf("%d", s.cfg.Limits.BashMaxOutputBytes) + "]",
		"  3  read-max-bytes               [" + fmt.Sprintf("%d", s.cfg.Limits.ReadMaxBytes) + "]",
		"  4  search-max-lines             [" + fmt.Sprintf("%d", s.cfg.Limits.SearchMaxLines) + "]",
		"  5  llm-timeout-seconds          [" + fmt.Sprintf("%d", s.cfg.Limits.LLMTimeoutSeconds) + "]",
		"  6  extension-timeout-seconds    [" + fmt.Sprintf("%d", s.cfg.Limits.ExtensionTimeoutSeconds) + "]",
		"  7  session-max-tokens           [" + fmt.Sprintf("%d", s.cfg.Limits.SessionMaxTokens) + "]",
		"  8  session-max-cost             [" + fmt.Sprintf("%g", s.cfg.Limits.SessionMaxCost) + "]",
		"  9  session-max-duration-seconds [" + fmt.Sprintf("%d", s.cfg.Limits.SessionMaxDurationSeconds) + "]",
		"  10 parallel-subagents          [" + fmt.Sprintf("%d", s.cfg.Limits.ParallelSubagents) + "]",
		"  11 bash-memory-mb              [" + fmt.Sprintf("%d", s.cfg.Limits.BashMemoryMB) + "]",
		"  12 bash-process-max            [" + fmt.Sprintf("%d", s.cfg.Limits.BashProcessMax) + "]",
		"  13 bash-file-size-mb           [" + fmt.Sprintf("%d", s.cfg.Limits.BashFileSizeMB) + "]",
		"  0  Back",
	}, "\n")
}

func (s *session) applyLimitSetting(stage, line string) (string, bool) {
	line = strings.TrimSpace(line)
	svc := &config.Service{Dir: config.DefaultDir()}
	var updated config.Config
	var err error
	key := ""
	switch stage {
	case "limit_bash_timeout":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.bash-timeout-ms must be a positive integer", true
		}
		key = "limits.bash-timeout-ms"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.BashTimeoutMS = n; return nil })
	case "limit_bash_output":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.bash-max-output-bytes must be a positive integer", true
		}
		key = "limits.bash-max-output-bytes"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.BashMaxOutputBytes = n; return nil })
	case "limit_read_bytes":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.read-max-bytes must be a positive integer", true
		}
		key = "limits.read-max-bytes"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.ReadMaxBytes = n; return nil })
	case "limit_search_lines":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.search-max-lines must be a positive integer", true
		}
		key = "limits.search-max-lines"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.SearchMaxLines = n; return nil })
	case "limit_llm_timeout":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.llm-timeout-seconds must be a positive integer", true
		}
		key = "limits.llm-timeout-seconds"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.LLMTimeoutSeconds = n; return nil })
	case "limit_ext_timeout":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.extension-timeout-seconds must be a positive integer", true
		}
		key = "limits.extension-timeout-seconds"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.ExtensionTimeoutSeconds = n; return nil })
	case "limit_session_tokens":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 0 {
			return "error: limits.session-max-tokens must be a non-negative integer", true
		}
		key = "limits.session-max-tokens"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.SessionMaxTokens = n; return nil })
	case "limit_session_cost":
		f, perr := strconv.ParseFloat(line, 64)
		if perr != nil || f < 0 {
			return "error: limits.session-max-cost must be a non-negative number", true
		}
		key = "limits.session-max-cost"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.SessionMaxCost = f; return nil })
	case "limit_session_duration":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 0 {
			return "error: limits.session-max-duration-seconds must be a non-negative integer", true
		}
		key = "limits.session-max-duration-seconds"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.SessionMaxDurationSeconds = n; return nil })
	case "limit_parallel_subagents":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 1 {
			return "error: limits.parallel-subagents must be a positive integer", true
		}
		key = "limits.parallel-subagents"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.ParallelSubagents = n; return nil })
	case "limit_bash_memory":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 0 {
			return "error: limits.bash-memory-mb must be a non-negative integer", true
		}
		key = "limits.bash-memory-mb"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.BashMemoryMB = n; return nil })
	case "limit_bash_processes":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 0 {
			return "error: limits.bash-process-max must be a non-negative integer", true
		}
		key = "limits.bash-process-max"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.BashProcessMax = n; return nil })
	case "limit_bash_file_size":
		n, perr := strconv.Atoi(line)
		if perr != nil || n < 0 {
			return "error: limits.bash-file-size-mb must be a non-negative integer", true
		}
		key = "limits.bash-file-size-mb"
		updated, err = svc.Update(func(c *config.Config) error { c.Limits.BashFileSizeMB = n; return nil })
	default:
		return "", false
	}
	if err != nil {
		return "error: " + err.Error(), true
	}
	s.cfg = updated
	return "applied: " + key + "=" + line, true
}

func (s *session) applyRedactionOptions(cfg config.Config) {
	if s.redaction == nil {
		return
	}
	s.redaction.SetOptions(redactionOptionsFromConfig(cfg))
}

func splitSettingList(raw string) []string {
	return config.SplitList(raw)
}

func parseRedactionTags(raw string) map[string]string {
	return config.ParseRedactionTags(raw)
}

func formatRedactionTags(tags map[string]string) string {
	return config.FormatRedactionTags(tags)
}

// tuiApprover implements core.Approver using the session input.
type tuiApprover struct {
	session *session
}

// Approve implements core.Approver. In raw mode it reads one key; in line
// mode it prints the shared trust menu and reads one answer line at a time.
func (a *tuiApprover) Approve(_ context.Context, req core.ApprovalRequest) (core.ApprovalDecision, error) {
	if a.session.approvalCh != nil {
		resp := make(chan core.ApprovalDecision, 1)
		a.session.approvalCh <- approvalCall{req: req, resp: resp}
		d, ok := <-resp
		if !ok {
			return core.ApprovalDeny, nil
		}
		return d, nil
	}
	s := a.session
	s.trustMenu = newApprovalTrustMenu(req)
	defer func() { s.trustMenu = nil }()
	for {
		fmt.Fprintln(s.out, strings.Join(s.trustMenuLines(), "\n"))
		fmt.Fprint(s.out, "approval> ")
		line, err := s.lineReader.ReadString('\n')
		if err != nil && line == "" {
			return core.ApprovalDeny, err
		}
		line = strings.TrimSpace(line)
		done, decision, output, close := s.handleTrustMenuKey(line)
		if output != "" {
			fmt.Fprintln(s.out, output)
		}
		if done {
			return decision, nil
		}
		if close {
			return core.ApprovalDeny, nil
		}
	}
}

// runRegular runs the interactive regular TUI mode on a TTY without the
// alternate screen: native terminal scrollback, plain prompt, slash commands
// and line-oriented approvals/pickers.
func (s *session) runRegular(ctx context.Context, in, out *os.File) error {
	if out != nil {
		s.out = out
	}
	s.lineReader = bufio.NewReader(in)
	s.colors = false
	s.say(s.tr("regular.banner", version.BuildInfo()))
	if s.opts.Resume {
		if msg := s.openSessionPicker(); msg != "" {
			s.say(msg)
		}
	}
	return s.runLineLoop(ctx, in)
}

// runLine runs the degraded/scriptable line mode (no TTY).
func (s *session) runLine(ctx context.Context) error {
	s.lineReader = bufio.NewReader(s.opts.Streams.Stdin)
	s.say(s.tr("line.banner", version.BuildInfo()))
	if s.opts.Resume {
		if msg := s.openSessionPicker(); msg != "" {
			s.say(msg)
		}
	}
	var inFile *os.File
	if f, ok := s.opts.Streams.Stdin.(*os.File); ok && cliui.IsTerminal(f) {
		inFile = f
	}
	return s.runLineLoop(ctx, inFile)
}

func (s *session) runLineLoop(ctx context.Context, inFile *os.File) error {
	flush := func() {
		for _, t := range s.transcript {
			fmt.Fprintln(s.out, t)
		}
		s.transcript = nil
	}
	flush()
	history := cliui.NewHistory(0)
	for !s.exited {
		var (
			line string
			err  error
		)
		prompt := "> "
		if p := s.inputPromptPrefix(); p != "" {
			prompt = p
		}
		if inFile != nil {
			line, err = cliui.ReadInteractiveLine(inFile, s.lineReader, s.out, prompt, history, s.completeLine)
		} else {
			line, err = cliui.ReadLine(s.lineReader, prompt, s.out)
		}
		if err != nil {
			if errors.Is(err, cliui.ErrInterrupted) {
				continue
			}
			if err == io.EOF {
				break
			}
			return err
		}
		s.submit(ctx, line)
		flush()
	}
	return nil
}

func welcomeVersionLine() string {
	welcomeVersion := "v" + version.Version
	if version.GitHash != "" {
		welcomeVersion += "+" + version.GitHash
	}
	return welcomeVersion
}

// isWelcomeVersionLine reports whether line is the startup version line.
// The version is highlighted with the theme header color like the former
// "we <version>" welcome line.
func isWelcomeVersionLine(line string) bool {
	return strings.TrimSpace(line) == welcomeVersionLine()
}

// startupWelcomeLines builds the default TUI welcome window with empty
// resource sections (used by golden tests and compatibility helpers).
func startupWelcomeLines(colors bool) []string {
	return buildStartupWelcome(colors, []string{
		"[Context] none",
		"[Extensions] none",
		"[Skill] none",
	})
}

// buildStartupWelcome assembles the startup blocks in the required order,
// separated by blank lines: (1) ASCII banner + version, (2) brief help,
// (3) [Context], (4) [Extensions], (5) [Skill].
func buildStartupWelcome(colors bool, sections []string) []string {
	return buildStartupWelcomeLang(colors, sections, i18n.EN)
}

func buildStartupWelcomeLang(colors bool, sections []string, lang i18n.Lang) []string {
	lines := append([]string{""}, version.Banner(colors)...)
	lines = append(lines, " "+welcomeVersionLine(), "", i18n.T(lang, "welcome.brief"))
	for _, section := range sections {
		lines = append(lines, "", section)
	}
	return lines
}

// startupWelcomeLines returns the session startup block honoring quietStartup
// and listing loaded resources (REQ-TUI-021).
func (s *session) startupWelcomeLines(colors bool) []string {
	switch strings.ToLower(strings.TrimSpace(s.cfg.QuietStartup)) {
	case "true", "1", "yes", "on":
		return nil
	case "header":
		return []string{welcomeVersionLine()}
	default:
		return buildStartupWelcomeLang(colors, s.resourceSections(), s.language())
	}
}

// advanceWorkingSpinner advances the Working braille spinner when
// spinnerTickInterval elapsed since lastTick and a working indicator is
// active. Ticks are wall-clock based, not tied to input poll timeouts, so the
// spinner keeps moving while stream events or keystrokes arrive continuously.
func (s *session) advanceWorkingSpinner(now, lastTick time.Time) (time.Time, bool) {
	if now.Sub(lastTick) < spinnerTickInterval {
		return lastTick, false
	}
	if !s.busy && s.pendingApproval == nil && !s.scrollbarExpired() {
		return now, false
	}
	s.spinner++
	return now, true
}

// runRaw runs the full-screen-ish raw mode (alternate screen, simple render).
func (s *session) runRaw(ctx context.Context, in, out *os.File) error {
	restore, err := makeRaw(in)
	if err != nil {
		return err
	}
	defer restore()
	_, _ = out.WriteString("\x1b[?1049h\x1b[?25h\x1b[?2004h")
	if s.mouse {
		_, _ = out.WriteString("\x1b[?1000h\x1b[?1006h")
	}
	defer func() {
		_, _ = out.WriteString("\x1b[?2004l")
		if s.mouse {
			_, _ = out.WriteString("\x1b[?1006l\x1b[?1000l")
		}
		_, _ = out.WriteString("\x1b[?25h\x1b[?1049l")
		// fullscreenExitOutput: leave a compact transcript tail and resume hint
		// on the normal screen after leaving the alternate screen.
		lines := s.transcript
		if len(lines) > maxResourceLines {
			lines = lines[len(lines)-maxResourceLines:]
		}
		sid := "memory"
		if s.sess != nil && s.sess.Header.ID != "" {
			sid = s.sess.Header.ID
		}
		_, _ = out.WriteString(formatFullscreenExitOutput(lines, sid))
	}()
	s.colors = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	s.rawMode = true
	s.rawReader = bufio.NewReader(in)
	s.rawIn = in
	s.rawOut = out
	s.restoreTerminal = restore
	if s.ui != nil {
		s.ui.SetInteractive(true)
		defer s.ui.SetInteractive(false)
	}
	s.approvalCh = make(chan approvalCall, 1)
	s.execDone = make(chan execOutcome, 1)
	defer func() {
		if s.execCancel != nil {
			s.execCancel()
		}
	}()
	// Welcome window: colored ASCII-art banner, build version and brief help.
	// The banner itself lives in the version package; the fixed footer keeps
	// working directory, model, mode, theme and redaction.
	welcome := s.startupWelcomeLines(s.colors)
	s.transcript = prependWelcome(welcome, s.transcript)
	s.welcomeSeparator = len(welcome) > 0
	if s.opts.Resume {
		if msg := s.openSessionPicker(); msg != "" {
			s.say(msg)
		}
	}
	resizeCh, stopResize := notifyResize()
	defer stopResize()
	s.cursor = 0
	s.renderRaw(out, nil)
	lastTick := time.Now()
	lastRender := lastTick
	dirty := false
	renderFrame := func() {
		s.renderRaw(out, s.editBuffer)
		lastRender = time.Now()
		dirty = false
	}
	renderDue := func(force bool) {
		if s.exited {
			return
		}
		if !force && !dirty {
			return
		}
		if !force && time.Since(lastRender) < streamFrameInterval {
			return
		}
		renderFrame()
	}
	workActive := func() bool {
		return s.busy || s.pendingApproval != nil || s.scrollbarExpired()
	}
	for !s.exited {
		tick, advanced := s.advanceWorkingSpinner(time.Now(), lastTick)
		lastTick = tick
		if advanced {
			dirty = true
		}
		events := 0
		backlog := false
	drain:
		for {
			select {
			case <-resizeCh:
				renderDue(true)
			case call := <-s.approvalCh:
				s.pendingApproval = &call
				s.trustMenu = newApprovalTrustMenu(call.req)
				renderDue(true)
			case ev := <-s.execEvents:
				s.handleStreamEvent(ev)
				events++
				dirty = true
				if events >= streamEventBatch {
					backlog = true
					break drain
				}
			case done := <-s.execDone:
				s.finishExec(ctx, done)
				renderDue(true)
			default:
				break drain
			}
		}
		renderDue(false)
		wait := notificationPollWait
		if backlog {
			wait = 0
		} else if workActive() {
			wait = inputPollTimeout
		}
		if dirty {
			if remaining := streamFrameInterval - time.Since(lastRender); remaining < wait {
				if remaining < 0 {
					remaining = 0
				}
				wait = remaining
			}
		}
		if workActive() {
			if remaining := spinnerTickInterval - time.Since(lastTick); remaining < wait {
				if remaining < 0 {
					remaining = 0
				}
				wait = remaining
			}
		}
		b, ok, err := readInputByte(s.rawReader, in.Fd(), wait)
		if err != nil {
			return nil
		}
		if !ok {
			continue
		}
		if s.pendingApproval != nil {
			s.handleApprovalInput(b, in.Fd(), out)
			renderDue(true)
			continue
		}
		s.handleRawKey(ctx, b, in.Fd(), out)
		renderDue(true)
	}
	return nil
}

func (s *session) updateSearchMatches() {
	s.searchMatches = nil
	q := strings.ToLower(strings.TrimSpace(s.searchQuery))
	if q == "" {
		return
	}
	for i, l := range s.transcript {
		if strings.Contains(strings.ToLower(l), q) {
			s.searchMatches = append(s.searchMatches, i)
		}
	}
	if s.searchIdx >= len(s.searchMatches) {
		s.searchIdx = len(s.searchMatches) - 1
	}
	if s.searchIdx < 0 {
		s.searchIdx = 0
	}
}

func (s *session) handleRawSearchByte(b byte) {
	switch b {
	case 27:
		s.searchOpen = false
		s.searchQuery = ""
		s.searchMatches = nil
	case 13, 10:
		if len(s.searchMatches) > 0 {
			s.searchIdx = (s.searchIdx + 1) % len(s.searchMatches)
			s.scrollToTranscriptLine(s.searchMatches[s.searchIdx])
		}
	case 127, 8:
		rs := []rune(s.searchQuery)
		if len(rs) > 0 {
			s.searchQuery = string(rs[:len(rs)-1])
			s.updateSearchMatches()
		}
	case 16: // ctrl+p previous match
		if len(s.searchMatches) > 0 {
			s.searchIdx = (s.searchIdx - 1 + len(s.searchMatches)) % len(s.searchMatches)
			s.scrollToTranscriptLine(s.searchMatches[s.searchIdx])
		}
	default:
		if b >= 32 && b < 127 {
			s.searchQuery += string(rune(b))
			s.updateSearchMatches()
		}
	}
}

func (s *session) scrollToTranscriptLine(idx int) {
	if idx < 0 {
		idx = 0
	}
	if idx >= len(s.transcript) {
		idx = len(s.transcript) - 1
	}
	// Approximate scroll offset from the bottom; exact wrapping is applied on
	// the next render, so keep a conservative offset.
	linesFromBottom := len(s.transcript) - 1 - idx
	if linesFromBottom > 0 {
		s.scroll = linesFromBottom
	} else {
		s.scroll = 0
	}
}

func (s *session) renderRaw(out *os.File, input []rune) {
	cols, rows := termSize(out)
	s.renderRawAt(out, input, cols, rows)
}

func (s *session) renderRawAt(out *os.File, input []rune, cols, rows int) {
	s.jumpRow, s.jumpCol, s.jumpWidth = 0, 0, 0
	if cols < minTerminalCols {
		cols = minTerminalCols
	}
	if rows < 6 {
		rows = 6
	}
	// Overlays replace the editor display without mutating the edit buffer.
	displayCursor := -1
	if s.picker != "" {
		lines := s.pickerPanelLines(cols, rows)
		input = []rune(strings.Join(lines, "\n"))
		if len(lines) > 0 {
			displayCursor = len([]rune(lines[0]))
		} else {
			displayCursor = 0
		}
	}
	menuOverlay := false
	if s.trustMenu != nil && s.trustMenu.stage != "resource" {
		label := strings.Join(s.trustMenuLines(), "\n")
		input = []rune(label)
		displayCursor = len(input)
		menuOverlay = true
	} else if s.pendingApproval != nil {
		label := strings.Join(approvalPromptLines(s.pendingApproval.req), "\n")
		input = []rune(label)
		displayCursor = len(input)
		menuOverlay = true
	}
	if s.wizard && s.wizardStep == wizardKeyStep {
		masked := strings.Repeat("*", len([]rune(string(input))))
		input = []rune(masked)
		displayCursor = len(input)
	}
	if s.searchOpen {
		label := fmt.Sprintf("search> %s  (%d/%d)", s.searchQuery, func() int {
			if len(s.searchMatches) == 0 {
				return 0
			}
			return s.searchIdx + 1
		}(), len(s.searchMatches))
		input = []rune(label)
		displayCursor = len(input)
	}
	var uiSnap uiSnapshot
	if s.ui != nil {
		uiSnap = s.ui.snapshot()
		for _, n := range uiSnap.notifications {
			s.say(n)
		}
	}
	if uiSnap.dialog != nil {
		lines := uiSnap.dialog.lines()
		input = []rune(strings.Join(lines, "\n"))
		displayCursor = len([]rune(lines[len(lines)-1]))
	}
	prefix := ""
	if (s.trustPrompt || s.wizard || s.energyWizard || s.setupActive() || (s.trustMenu != nil && s.trustMenu.stage == "resource")) && s.picker == "" && s.pendingApproval == nil && !s.searchOpen && uiSnap.dialog == nil {
		prefix = s.inputPromptPrefix()
	}
	prefixRunes := []rune(prefix)
	inputRunes := []rune(string(input))
	cur := s.cursor
	if displayCursor >= 0 {
		cur = displayCursor
	}
	if len(prefixRunes) > 0 {
		inputRunes = append(append([]rune(nil), prefixRunes...), inputRunes...)
		cur += len(prefixRunes)
	}
	if cur < 0 {
		cur = 0
	}
	if cur > len(inputRunes) {
		cur = len(inputRunes)
	}

	// Completion popup (pi-style live suggestions below the editor box).
	compItems := s.syncCompletions()
	if s.picker != "" || s.pendingApproval != nil || s.trustMenu != nil || s.wizard || s.setupActive() || s.menu {
		compItems = nil
	}
	fullLayout := cols >= fullTerminalCols && rows >= fullTerminalRows

	// Footer: 80x24+ keeps the two-line pi-style footer; smaller terminals
	// adaptively reduce extra info down to a shortened dir + model name.
	var footerLines []string
	if fullLayout {
		footerLines = s.fullFooterLines(cols)
	} else {
		footerLines = s.compactFooterLines(cols, rows)
	}
	if uiSnap.footer != "" {
		footerLines = strings.Split(uiSnap.footer, "\n")
	}
	if uiSnap.status != "" {
		footerLines = append(footerLines, " "+uiSnap.status)
	}
	if s.busy && (uiSnap.workingMessage != "" || uiSnap.workingIndicator != "") {
		line := strings.TrimSpace(uiSnap.workingIndicator + " " + uiSnap.workingMessage)
		footerLines = append(footerLines, " "+line)
	}
	footerHeight := len(footerLines)

	compLines := s.completionDisplayLines(compItems, cols)
	maxComp := rows - (2 + 1 + footerHeight)
	if maxComp < 0 {
		maxComp = 0
	}
	if len(compLines) > maxComp {
		compLines = compLines[:maxComp]
	}

	// Editor visual lines (soft-wrap, correct visual cursor position).
	editorLines, cursorRow, cursorCol := wrapEditorInput(inputRunes, cur, cols)
	baseFixed := 2 + len(compLines) + footerHeight + 1 // rules + completion + footer + transcript min
	maxEditor := rows - baseFixed
	if maxEditor < 1 {
		maxEditor = 1
	}
	editorHeight := len(editorLines)
	if editorHeight > maxEditor {
		editorHeight = maxEditor
	}
	if editorHeight < 1 {
		editorHeight = 1
	}
	if cursorRow >= editorHeight {
		// windowed vertical scroll inside editor
	}
	editorWinStart := 0
	if cursorRow >= editorHeight {
		editorWinStart = cursorRow - editorHeight + 1
	}
	if editorWinStart+editorHeight > len(editorLines) {
		editorWinStart = len(editorLines) - editorHeight
	}
	if editorWinStart < 0 {
		editorWinStart = 0
	}
	pendingLines := s.pendingZoneLines()
	pendingHeight := len(pendingLines)
	widgetHeight := 0
	if uiSnap.widgetAbove != "" {
		widgetHeight += len(strings.Split(uiSnap.widgetAbove, "\n"))
	}
	if uiSnap.widgetBelow != "" {
		widgetHeight += len(strings.Split(uiSnap.widgetBelow, "\n"))
	}
	visible := rows - (2 + editorHeight + len(compLines) + footerHeight + widgetHeight + pendingHeight)
	if visible < 1 {
		visible = 1
	}

	// Transcript wrapping with output padding 1 and optional scrollbar column.
	buildTranscript := func(width int) ([]string, []string) {
		if width < 1 {
			width = 1
		}
		var all []string
		var groups []string
		appendLines := func(text, group string) {
			for _, part := range strings.Split(text, "\n") {
				if part == "" {
					all = append(all, "")
					groups = append(groups, "")
					continue
				}
				for _, wl := range markdown.Wrap(part, width) {
					if wl == "" {
						all = append(all, "")
						groups = append(groups, "")
					} else {
						all = append(all, " "+wl)
						groups = append(groups, group)
					}
				}
			}
		}
		if uiSnap.header != "" {
			appendLines(uiSnap.header, "")
		}
		group := ""
		for i, l := range s.transcript {
			switch strings.TrimSpace(l) {
			case "You:":
				group = "user"
			case "Intermediate:":
				group = "intermediate"
			case "Assistant:":
				group = "assistant"
			}
			line := s.highlightHintLine(l)
			if s.searchOpen && strings.TrimSpace(s.searchQuery) != "" && strings.Contains(strings.ToLower(line), strings.ToLower(s.searchQuery)) {
				line = Paint(line, s.theme.Warning, s.colors)
			}
			if s.searchOpen && len(s.searchMatches) > 0 && i == s.searchMatches[s.searchIdx] {
				line = Paint(line, s.theme.Prompt, s.colors)
			}
			appendLines(line, group)
		}
		for _, e := range s.toolEntries {
			for _, l := range s.renderToolEntry(e) {
				appendLines(l, "intermediate")
			}
		}
		if strings.TrimSpace(s.streamThinking) != "" && !s.hideThinking {
			tlines := strings.Split(strings.TrimSpace(s.streamThinking), "\n")
			if !s.thinkingExpanded && len(tlines) > 4 {
				hidden := len(tlines) - 4
				tlines = append(tlines[:4], fmt.Sprintf("... %d more lines (Ctrl+T to expand)", hidden))
			}
			label := "thinking:"
			if uiSnap.hiddenThinkingText != "" {
				label = uiSnap.hiddenThinkingText
			}
			appendLines(label+" "+strings.Join(tlines, "\n"), "intermediate")
		}
		if s.streamText != "" {
			if len(s.transcript) == 0 || strings.TrimSpace(s.transcript[len(s.transcript)-1]) != "Assistant:" {
				if len(s.transcript) > 0 && strings.TrimSpace(s.transcript[len(s.transcript)-1]) != "" {
					appendLines("", "")
				}
				appendLines("Assistant:", "assistant")
			}
			appendLines(s.streamText, "assistant")
		}
		return all, groups
	}
	mode := normalizeScrollbarMode(s.scrollbarMode)
	all, allGroups := buildTranscript(cols - 1)
	overflow := len(all) > visible || s.scroll > 0
	showScroll := overflow && mode != "hidden"
	if showScroll && mode == "auto" {
		showScroll = !s.scrollbarVisibleUntil.IsZero() && time.Now().Before(s.scrollbarVisibleUntil)
		if !showScroll {
			s.scrollbarVisibleUntil = time.Time{}
		}
	}
	if showScroll {
		all, allGroups = buildTranscript(cols - 2)
		showScroll = len(all) > visible || s.scroll > 0
	} else if overflow {
		// Without a visible scrollbar use the full transcript width.
		all, allGroups = buildTranscript(cols)
	}
	maxScroll := len(all) - visible
	if maxScroll < 0 {
		maxScroll = 0
	}
	if s.scroll < 0 {
		s.scroll = 0
	}
	if s.scroll > maxScroll {
		s.scroll = maxScroll
	}
	end := len(all) - s.scroll
	if end > len(all) {
		end = len(all)
	}
	if end < 0 {
		end = 0
	}
	start := end - visible
	if start < 0 {
		start = 0
	}
	lines := all[start:end]
	lineGroups := allGroups[start:end]

	var outRows []string
	showJump := s.scroll > 0 && visible >= 2
	viewForBar := visible
	if showJump {
		viewForBar = visible - 1
	}
	for i := 0; i < visible; i++ {
		if showJump && i == visible-1 {
			jump := "↓ Jump to latest message · Ctrl+End"
			if markdown.VisibleWidth(jump) > cols {
				jump = markdown.Truncate(jump, cols)
			}
			pad := (cols - markdown.VisibleWidth(jump)) / 2
			if pad < 0 {
				pad = 0
			}
			line := strings.Repeat(" ", pad) + jump
			if s.colors {
				line = Paint(line, s.theme.Muted, true)
			}
			s.jumpRow = visible
			s.jumpCol = pad + 1
			s.jumpWidth = markdown.VisibleWidth(jump)
			outRows = append(outRows, line)
			continue
		}
		line := ""
		group := ""
		if i < len(lines) {
			line = lines[i]
		}
		if i < len(lineGroups) {
			group = lineGroups[i]
		}
		// Style transcript text before appending scrollbar escapes: the
		// scrollbar SGR must not hide plain lines from the styling switch.
		rowBG := ""
		if line != "" && s.colors {
			availWidth := cols
			if _, bg := s.messageGroupCodes(group); bg != "" {
				rowBG = bg
			}
			if strings.Contains(line, "\x1b[") {
				if rowBG != "" {
					line = s.fillMessageBackground(line, rowBG, availWidth)
				}
			} else {
				trimmed := strings.TrimLeft(line, " ")
				label := strings.TrimSpace(line)
				switch {
				case label == "You:" || label == "Assistant:":
					if _, bg := s.messageGroupCodes(group); bg != "" {
						line = s.paintMessageLine(line, s.speakerLabelText(), bg, availWidth)
					} else {
						line = Paint(line, s.speakerLabelText(), true)
					}
				case group == "user" || group == "assistant" || group == "intermediate":
					text, bg := s.messageGroupCodes(group)
					line = s.paintMessageLine(line, text, bg, availWidth)
				default:
					switch {
					case strings.HasPrefix(trimmed, "we "), isWelcomeVersionLine(trimmed):
						line = Paint(line, s.theme.Header, true)
					case trimmed == "You:":
						line = Paint(line, s.theme.Prompt, true)
					case trimmed == "Intermediate:":
						line = Paint(line, s.theme.Warning, true)
					case trimmed == "Assistant:":
						line = Paint(line, s.theme.Success, true)
					case strings.HasPrefix(trimmed, "error:"):
						line = Paint(line, s.theme.Error, true)
					case strings.HasPrefix(trimmed, "warning:"):
						line = Paint(line, s.theme.Warning, true)
					case strings.HasPrefix(trimmed, "> "):
						line = Paint(line, s.theme.Prompt, true)
					case strings.HasPrefix(trimmed, "thinking:"):
						line = Paint(line, s.theme.Muted, true)
					case strings.HasPrefix(trimmed, "approved:"):
						line = Paint(line, s.theme.Success, true)
					case strings.HasPrefix(trimmed, "denied:"):
						line = Paint(line, s.theme.Error, true)
					case strings.HasPrefix(trimmed, "[tool]"):
						if strings.Contains(trimmed, "(error)") {
							line = Paint(line, s.theme.Error, true)
						} else {
							line = Paint(line, s.theme.Accent, true)
						}
					case strings.HasPrefix(trimmed, "Steering:") || strings.HasPrefix(trimmed, "Follow-up:"):
						line = Paint(line, s.theme.Warning, true)
					case strings.HasPrefix(trimmed, "Alt+Up"):
						line = Paint(line, s.theme.Muted, true)
					}
				}
			}
		}
		if showScroll {
			barView := visible
			if showJump {
				barView = viewForBar
			}
			if barView < 1 {
				barView = 1
			}
			gap := cols - 1 - markdown.VisibleWidth(line)
			if gap > 0 {
				line += strings.Repeat(" ", gap)
			}
			glyph := s.scrollbarGlyph(i, barView, len(all), start)
			color := s.theme.Muted
			if glyph == "┃" {
				color = s.theme.Accent
			}
			glyphCode := color
			if rowBG != "" {
				glyphCode = joinSGR(color, rowBG)
			}
			line = markdown.Truncate(line, cols-1) + Paint(glyph, glyphCode, s.colors)
		} else if markdown.VisibleWidth(line) > cols {
			line = markdown.Truncate(line, cols)
		}
		outRows = append(outRows, line)
	}
	for _, pl := range pendingLines {
		outRows = append(outRows, pl)
	}
	if uiSnap.widgetAbove != "" {
		for _, wl := range strings.Split(uiSnap.widgetAbove, "\n") {
			outRows = append(outRows, wl)
		}
	}
	modeLabel, modeColor := s.inputModeIndicator()
	ruleColor := s.ruleCode()
	topRule := strings.Repeat("─", cols)
	if modeLabel != "" {
		prefix := "─ " + modeLabel + " "
		if markdown.VisibleWidth(prefix) >= cols {
			topRule = markdown.Truncate(prefix, cols)
		} else {
			topRule = prefix + strings.Repeat("─", cols-markdown.VisibleWidth(prefix))
		}
		if modeColor != "" {
			ruleColor = modeColor
		}
	}
	editorColor := s.theme.Text
	if modeColor != "" && !menuOverlay {
		editorColor = modeColor
	}
	outRows = append(outRows, Paint(topRule, ruleColor, s.colors))
	for i := 0; i < editorHeight; i++ {
		idx := editorWinStart + i
		text := ""
		if idx < len(editorLines) {
			text = editorLines[idx]
		}
		if markdown.VisibleWidth(text) > cols {
			text = markdown.Truncate(text, cols)
		}
		if text != "" {
			switch {
			case menuOverlay:
				text = s.styleTrustMenuLine(text, editorColor)
			case s.trustPrompt:
				text = s.styleTrustPromptLine(text, editorColor)
			default:
				text = Paint(text, editorColor, s.colors)
			}
		}
		outRows = append(outRows, text)
	}
	outRows = append(outRows, Paint(strings.Repeat("─", cols), ruleColor, s.colors))
	if uiSnap.widgetBelow != "" {
		for _, wl := range strings.Split(uiSnap.widgetBelow, "\n") {
			outRows = append(outRows, wl)
		}
	}
	for i, cl := range compLines {
		if markdown.VisibleWidth(cl) > cols {
			cl = markdown.Truncate(cl, cols)
		}
		selected := i == 0 && strings.HasPrefix(cl, "→")
		if i < len(compLines) {
			// Selected item may wrap; approximate style by arrow prefix.
			selected = strings.HasPrefix(cl, "→")
		}
		if selected {
			cl = Paint(cl, s.theme.Prompt, s.colors)
		} else {
			cl = Paint(cl, s.theme.Muted, s.colors)
		}
		outRows = append(outRows, cl)
	}
	for _, fl := range footerLines {
		if s.colors && !strings.Contains(fl, "\x1b[") {
			fl = Paint(fl, s.footerCode(), true)
		}
		outRows = append(outRows, fl)
	}
	if len(outRows) > rows {
		outRows = outRows[:rows]
	}
	for i := range outRows {
		outRows[i] = s.applyBaseBackground(outRows[i], cols)
	}
	var b strings.Builder
	// Differential line renderer with DEC 2026 synchronized output when the
	// frame size is unchanged; full clear on first frame/resize.
	if s.rawMode && s.lastFrame != nil && s.lastFrameCols == cols && s.lastFrameRows == rows {
		b.WriteString("\x1b[?2026h")
		for i, row := range outRows {
			prev := ""
			if i < len(s.lastFrame) {
				prev = s.lastFrame[i]
			}
			if row == prev {
				continue
			}
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K%s", i+1, row)
		}
		for i := len(outRows); i < len(s.lastFrame); i++ {
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K", i+1)
		}
		b.WriteString("\x1b[?2026l")
	} else {
		b.WriteString("\x1b[?2026h\x1b[2J\x1b[H")
		b.WriteString(strings.Join(outRows, "\r\n"))
		b.WriteString("\x1b[?2026l")
	}
	s.lastFrame = append([]string(nil), outRows...)
	s.lastFrameCols = cols
	s.lastFrameRows = rows
	cursorRowAbs := visible + 2 + (cursorRow - editorWinStart)
	if cursorRowAbs < 1 {
		cursorRowAbs = 1
	}
	if cursorRowAbs > rows {
		cursorRowAbs = rows
	}
	cursorColAbs := 1 + cursorCol
	if cursorColAbs < 1 {
		cursorColAbs = 1
	}
	if cursorColAbs > cols {
		cursorColAbs = cols
	}
	s.editorRow = cursorRowAbs
	s.editorCol = cursorColAbs
	s.editorTop = visible + 2
	cursorShow := "\x1b[?25h"
	if s.pendingApproval != nil || (s.trustMenu != nil && s.trustMenu.stage != "resource") {
		cursorShow = "\x1b[?25l"
	}
	fmt.Fprintf(&b, "\x1b[%d;%dH%s", cursorRowAbs, cursorColAbs, cursorShow)
	_, _ = out.WriteString(b.String())
}

// filterExitTranscriptLines drops startup help/resource sections from the
// exit transcript while keeping the banner/version and conversation.
func filterExitTranscriptLines(lines []string) []string {
	briefEN := i18n.T(i18n.EN, "welcome.brief")
	briefRU := i18n.T(i18n.RU, "welcome.brief")
	out := make([]string, 0, len(lines))
	for _, l := range lines {
		t := strings.TrimSpace(l)
		if t == briefEN || t == briefRU {
			continue
		}
		if strings.HasPrefix(t, "[Context]") || strings.HasPrefix(t, "[Extensions]") || strings.HasPrefix(t, "[Skill]") {
			continue
		}
		if t == "" && len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
			continue
		}
		out = append(out, l)
	}
	for len(out) > 0 && strings.TrimSpace(out[0]) == "" {
		out = out[1:]
	}
	for len(out) > 0 && strings.TrimSpace(out[len(out)-1]) == "" {
		out = out[:len(out)-1]
	}
	return out
}

// formatFullscreenExitOutput renders the transcript tail and resume hint
// shown on the normal screen after leaving the alternate screen. Startup
// help and resource sections are omitted; a blank line separates the
// transcript from the resume hint.
func formatFullscreenExitOutput(lines []string, sid string) string {
	lines = filterExitTranscriptLines(lines)
	var b strings.Builder
	for _, l := range lines {
		b.WriteString(l)
		b.WriteString("\r\n")
	}
	if len(lines) > 0 {
		b.WriteString("\r\n")
	}
	fmt.Fprintf(&b, "resume: we tui --resume %s\r\n", sid)
	return b.String()
}

func formatCost(u core.Usage) string {
	if !u.CostKnown {
		return "unknown"
	}
	cur := strings.ToUpper(strings.TrimSpace(u.Currency))
	if cur == "" {
		cur = "USD"
	}
	if cur == "USD" {
		return fmt.Sprintf("$%.4f", u.Cost)
	}
	return fmt.Sprintf("%.4f%s", u.Cost, cur)
}

func (s *session) ruleCode() string {
	if strings.TrimSpace(s.theme.Rule) != "" {
		return s.theme.Rule
	}
	if strings.TrimSpace(s.theme.Accent) != "" {
		return s.theme.Accent
	}
	return s.theme.Muted
}

func (s *session) footerCode() string {
	if strings.TrimSpace(s.theme.Footer) != "" {
		return s.theme.Footer
	}
	return s.theme.Muted
}

func (s *session) ruleCount() int {
	if s.permissions == nil {
		return 0
	}
	entries, err := s.permissions.List()
	if err != nil {
		return 0
	}
	return len(entries)
}

func displayOr(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}

func (s *session) gitBranch() string {
	dir := s.opts.WorkDir
	if dir == "" {
		dir = "."
	}
	cur, err := filepath.Abs(dir)
	if err != nil {
		return ""
	}
	for {
		gitPath := filepath.Join(cur, ".git")
		info, err := os.Stat(gitPath)
		if err == nil {
			head := filepath.Join(gitPath, "HEAD")
			if !info.IsDir() {
				// Git worktree/submodule: .git is a file with "gitdir: ...".
				data, rerr := os.ReadFile(gitPath)
				if rerr != nil {
					return ""
				}
				line := strings.TrimSpace(string(data))
				if strings.HasPrefix(line, "gitdir:") {
					gd := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
					if !filepath.IsAbs(gd) {
						gd = filepath.Join(cur, gd)
					}
					head = filepath.Join(gd, "HEAD")
				}
			}
			data, rerr := os.ReadFile(head)
			if rerr != nil {
				return ""
			}
			ref := strings.TrimSpace(string(data))
			if strings.HasPrefix(ref, "ref: refs/heads/") {
				return strings.TrimPrefix(ref, "ref: refs/heads/")
			}
			if len(ref) >= 7 {
				return "detached@" + ref[:7]
			}
			return ref
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			return ""
		}
		cur = parent
	}
}

func (s *session) contextEstimate() int {
	chars := 0
	for _, m := range s.history {
		switch c := m.Content.(type) {
		case string:
			chars += len(c)
		default:
			chars += len(fmt.Sprint(c))
		}
	}
	return chars / 4
}

// EOF: "tui.go"
