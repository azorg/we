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
	"strings"
	"sync"
	"time"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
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
	webToolsEnabled       bool
	setupIncomplete       bool
	lang                  i18n.Lang
	cfg                   config.Config
	permissions           *perm.Service
	redaction             *redact.Engine
	exited                bool
	rawReader             *bufio.Reader
	lineReader            *bufio.Reader
	kittyKeys             bool
	terminalPalette       TerminalPalette
	themeName             string
	theme                 Theme
	colors                bool
	cursor                int
	preferredVisualCol    int
	preferredVisualSet    bool
	hist                  []string
	histIdx               int
	draft                 string
	scroll                int
	followPaused          bool
	scrollAnchor          int
	scrollbarMode         string
	scrollbarVisibleUntil time.Time
	welcomeSeparator      bool
	doubleEscapeAction    string
	lastEscape            time.Time
	thinking              string
	rawMode               bool
	regularMode           bool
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
	liveUsage             core.Usage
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
	redactionCh           chan redactionCall
	pendingRedaction      *redactionCall
	redactionStage        string
	redactionAction       core.RedactionAction
	execDone              chan execOutcome
	execCancel            context.CancelFunc
	pendingApproval       *approvalCall
	trustMenu             *trustMenu
	queue                 QueueController
	picker                string
	pickerItems           []string
	pickerRefs            []string
	pickerTree            []int
	pickerSubagentIDs     []string
	pickerIdx             int
	pickerSessionQuery    string
	pickerSessionCurrent  bool
	pickerSessionNamed    bool
	pickerSessionSort     string
	pickerSessionPaths    bool
	pickerMode            string
	pickerConfirmID       string
	pickerRenameID        string
	pickerRenameInput     []rune
	pickerNotice          string
	treeFilterMode        string
	treeFold              bool
	treeShowTime          bool
	treeQuery             string
	treeLabels            map[int]string
	treeLabelTimes        map[int]string
	subagents             map[string]*subagentState
	subagentOrder         []string
	observing             string
	subBadgeRow           int
	subBadgeCol           int
	subBadgeWidth         int
	subBadgeFooterLine    int
	tabHits               []tabHitZone
	subPromptExpanded     bool
	subPromptRuleRow      int
	wizard                bool
	wizardStep            int
	wizardData            map[string]string
	wizardSteps           []wizardStep
	wizardDefaults        map[string]string
	wizardTabMatches      []string
	wizardTabIdx          int
	wizardTabLast         string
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
	atMu                  sync.Mutex
	atCache               *atCache
	atForceSync           bool

	completionKey         string
	completionIdx         int
	completionDismissed   bool
	completionCycle       cliui.CompletionCycle
	completionCycleActive bool
	completionCyclePrefix string
	completionCycleBase   string
	completionCycleSuffix string
	completionCycleStart  int
	completionCycleToken  string
	completionCycleItems  []completionItem
	completionCycleAll    []completionItem
	cfgMenu               *configMenuState
	modelMenu             *modelMenuState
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
	renderedAll           []string
	renderedStart         int
	renderedVisible       int
	renderedPromptLines   []int
	renderedCols          int
	scrollbarShown        bool
	selection             textSelection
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
		opts.Redaction = redact.New(redactionOptionsForWorkspace(opts.Config, opts.WorkDir))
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
	autoTheme := strings.EqualFold(themeName, "auto") || strings.EqualFold(themeName, "automatic")
	lookupName := themeName
	if autoTheme {
		lookupName = "dark"
	}
	theme, ok := s.lookupTheme(lookupName)
	if !ok {
		lookupName = "dark"
		theme, _ = s.lookupTheme("dark")
		if !autoTheme {
			themeName = "dark"
		}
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
		if s.sess != nil {
			s.webToolsEnabled = s.sess.WebToolsEnabled()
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
			s.say("  TUI: /models — connect a provider and model (cancel to skip)")
			s.say("  CLI: we models add --provider <name> --model <id> --api-key-stdin")
			s.say("  CLI: we auth set --provider <name> --api-key-stdin")
			s.say("Type /models to start, or /help for all commands.")
		}
	}
	// LLM access comes first: do not mix the project trust question into
	// first-run setup. It is asked after setup completes (for example after
	// /models saves a working provider/model).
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
	for _, cmd := range []string{"/config", "/help", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth", "/redaction"} {
		if strings.Contains(line, cmd) {
			line = strings.ReplaceAll(line, cmd, Paint(cmd, s.theme.Prompt, true))
		}
	}
	for _, cmd := range []string{"we models", "we auth", "we config"} {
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
	if fields[0] == "/ls" {
		return false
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
	case s.cfgMenu != nil:
		view := s.configMenuView()
		label := "Config"
		if view.Path != "" {
			label += " " + view.Path
		}
		if view.Editing {
			label += " · TAB cycle, Enter apply, Esc cancel"
		} else {
			label += " · TAB cycle, Enter open, Esc back"
		}
		return label, s.theme.Accent
	case s.modelMenu != nil:
		return "Model · TAB cycle, Enter select, Esc cancel", s.theme.Accent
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
		return "Approval · " + s.trustMenu.stage + " · ?=help", s.theme.Warning
	case s.pendingRedaction != nil:
		return "Redaction · " + s.redactionStage + " · ?=help", s.theme.Warning
	case s.pendingApproval != nil:
		return "Approval · ?=help", s.theme.Warning
	case s.searchOpen:
		return "Search · Enter next, Esc close", s.theme.Accent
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
	case s.cfgMenu != nil:
		view := s.configMenuView()
		if view.Editing {
			prompt = fmt.Sprintf("config %s value (TAB cycle, Enter=apply, Esc=cancel):", view.Path)
		} else if view.Path != "" {
			prompt = fmt.Sprintf("config %s>", view.Path)
		} else {
			prompt = "config>"
		}
	case s.modelMenu != nil:
		prompt = "model>"
	case s.wizard && s.wizardStep >= 0 && s.wizardStep < len(s.wizardSteps):
		prompt = s.wizardSteps[s.wizardStep].Prompt
	case s.energyWizard && s.energyStep >= 0 && s.energyStep < len(s.energySteps):
		prompt = s.energySteps[s.energyStep].prompt
	case s.trustPrompt:
		prompt = fmt.Sprintf("Project resources found in %s: .we/, AGENTS.md/CLAUDE.md, agents/. Trust this project? Type y to allow, or n to deny. [y/n]:", s.opts.WorkDir)
		if s.trustRetry {
			prompt = "Please answer y (trust) or n (deny). " + prompt
		}
	case s.pendingRedaction != nil:
		prompt = "redaction>"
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

func insertSoftwareCursor(line string, col int) string {
	rs := []rune(line)
	if col < 0 {
		col = 0
	}
	if col >= len(rs) {
		rs = append(rs, ' ')
		col = len(rs) - 1
	}
	before := string(rs[:col])
	ch := string(rs[col])
	after := string(rs[col+1:])
	return before + "\x1b[7m" + ch + "\x1b[27m" + after
}

func (s *session) sayMarkdown(text string) {
	s.separateWelcome()
	if s.ui != nil {
		if r, ok := s.ui.LookupRenderer("message", "assistant"); ok && r.Render != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			out, err := r.Render(ctx, map[string]any{"role": "assistant", "text": text})
			cancel()
			if err == nil && strings.TrimSpace(out) != "" {
				for _, line := range strings.Split(strings.TrimRight(out, "\n"), "\n") {
					s.transcript = append(s.transcript, sanitize(line))
				}
				return
			}
		}
	}
	style := markdown.DefaultStyle(s.colors && s.rawMode)
	style.Text, style.Background = s.assistantMessageCodes()
	style.Heading = firstNonEmpty(s.theme.MDHeading, s.theme.Header)
	style.Bold = firstNonEmpty(s.theme.MDBold, style.Bold)
	style.Italic = firstNonEmpty(s.theme.MDItalic, style.Italic)
	style.Strike = firstNonEmpty(s.theme.MDStrike, style.Strike)
	style.Code = firstNonEmpty(s.theme.MDCode, s.theme.Warning)
	style.CodeBlock = firstNonEmpty(s.theme.MDCodeBlock, s.theme.Text)
	style.Link = firstNonEmpty(s.theme.MDLink, s.theme.Prompt)
	style.Muted = firstNonEmpty(s.theme.MDQuote, s.theme.Muted)
	style.Plus = firstNonEmpty(s.theme.ToolDiffAdded, s.theme.Success)
	style.Minus = firstNonEmpty(s.theme.ToolDiffRemoved, s.theme.Error)
	style.Hunk = firstNonEmpty(s.theme.ToolDiffContext, s.theme.Prompt)
	style.SyntaxKeyword = firstNonEmpty(s.theme.SyntaxKeyword, style.SyntaxKeyword)
	style.SyntaxString = firstNonEmpty(s.theme.SyntaxString, style.SyntaxString)
	style.SyntaxComment = firstNonEmpty(s.theme.SyntaxComment, style.SyntaxComment)
	style.SyntaxNumber = firstNonEmpty(s.theme.SyntaxNumber, style.SyntaxNumber)
	style.Hyperlinks = s.colors && s.rawMode
	for _, line := range markdown.Render(text, style) {
		s.transcript = append(s.transcript, line)
	}
}

func stripOSCPrefix(s string) string {
	for strings.HasPrefix(s, "\x1b]") {
		end := -1
		for j := 2; j < len(s); j++ {
			if s[j] == 0x07 {
				end = j + 1
				break
			}
			if s[j] == 0x1b && j+1 < len(s) && s[j+1] == '\\' {
				end = j + 2
				break
			}
		}
		if end < 0 {
			break
		}
		s = s[end:]
	}
	return s
}

func containsSGR(s string) bool {
	for i := 0; i+1 < len(s); i++ {
		if s[i] != 0x1b || s[i+1] != '[' {
			continue
		}
		j := i + 2
		for j < len(s) && !(s[j] >= 0x40 && s[j] <= 0x7e) {
			j++
		}
		if j < len(s) && s[j] == 'm' {
			return true
		}
	}
	return false
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if strings.TrimSpace(v) != "" {
			return v
		}
	}
	return ""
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
		return "error: skill commands are disabled (enable-skill-commands: false; enable with `we config set config:enable-skill-commands true` and /config reload)"
	}
	if hasHelpFlag(args) && cmd != "/ls" {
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
	if line == "" && !s.wizard && !s.energyWizard && s.trustMenu == nil && s.cfgMenu == nil && s.modelMenu == nil {
		return
	}
	line = s.expandPastes(line)
	if s.ui != nil && s.ui.hasDialog() {
		s.ui.handleDialogLine(line)
		return
	}
	if s.cfgMenu != nil {
		if out := s.handleConfigMenuLine(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.modelMenu != nil {
		if out := s.handleModelMenuLine(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.trustMenu != nil {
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
	if s.picker != "" {
		if out := s.handlePickerInput(line); out != "" {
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
	s.emitExtension("user_bash", map[string]any{
		"command": cmd, "send_to_model": sendToModel, "workdir": s.opts.WorkDir,
	})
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
	s.resetSubagents()
	expanded, attachments, err := expandAtMentions(line, s.opts.WorkDir)
	if err != nil {
		s.beginUserGroup(line)
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.beginUserGroup(line)
	approver := &tuiApprover{session: s}
	ctx = s.webContext(ctx)
	res, err := s.opts.Executor(ctx, expanded, attachments, s.history, s.mode, s.effectiveModelRef(), approver, nil)
	if err != nil {
		s.applyExecPartialResult(ctx, res)
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.applyExecResult(ctx, res)
}

func (s *session) webContext(ctx context.Context) context.Context {
	return tools.WithWebTools(ctx, s.webToolsEnabled)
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
	s.resetSubagents()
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
	s.liveUsage = core.Usage{}
	s.tps.Reset()
	execCtx, cancel := context.WithCancel(ctx)
	execCtx = s.webContext(execCtx)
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
	if ev.Type == core.EventSubagentStart || ev.Type == core.EventSubagentEnd || ev.AgentID != "" {
		s.handleSubagentEvent(ev)
		return
	}
	switch ev.Type {
	case core.EventRetry:
		s.retryAttempt = ev.RetryAttempt
		s.retryTotal = ev.RetryTotal
		s.retryDelay = time.Duration(ev.DelayMs) * time.Millisecond
	case core.EventStepCheckpoint:
		s.clearRetryStatus()
		s.flushToolEntries()
		if strings.TrimSpace(ev.Delta) != "" {
			s.sayService(ev.Delta)
		}
	case core.EventTextDelta:
		s.clearRetryStatus()
		s.streamText += ev.Delta
	case core.EventThinkingDelta:
		s.clearRetryStatus()
		s.ensureIntermediateGroup()
		s.streamThinking += ev.Delta
	case core.EventUsage:
		s.liveUsage = ev.Usage
	case core.EventTurnEnd:
		s.clearRetryStatus()
		s.flushToolEntries()
		// EventTurnEnd.Delta is authoritative: an empty delta deliberately
		// suppresses streamed text that the core normalized into tool calls.
		text := ev.Delta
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
	s.liveUsage = core.Usage{}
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
	s.pendingRedaction = nil
	s.redactionStage = ""
	s.redactionAction = ""
	s.flushToolEntries()
	if out.err != nil {
		s.applyExecPartialResult(ctx, out.res)
		s.ensureIntermediateGroup()
		switch {
		case strings.Contains(out.err.Error(), "redaction cancelled by user"):
			s.say("redaction cancelled: request not sent")
		case strings.Contains(out.err.Error(), "context canceled"):
			s.say("aborted")
		default:
			s.say("error: " + out.err.Error())
		}
		s.ensureBlankLine()
	} else {
		s.applyExecResult(ctx, out.res)
	}
	s.resetSubagents()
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
	if s.ui != nil {
		if r, ok := s.ui.LookupRenderer("tool", e.Name); ok && r.Render != nil {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			out, err := r.Render(ctx, map[string]any{
				"tool": e.Name, "input": e.Input, "output": e.Output,
				"is_error": e.IsError, "running": e.Running,
			})
			cancel()
			if err == nil && strings.TrimSpace(out) != "" {
				return strings.Split(strings.TrimRight(out, "\n"), "\n")
			}
		}
	}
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
	s.recordRunOutcome(res)
	if len(res.Messages) > 0 {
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
	s.recordRunOutcome(res)
	s.saveCurrentSession(ctx)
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

func (s *session) applyRedactionOptions(cfg config.Config) {
	if s.redaction == nil {
		return
	}
	s.redaction.SetOptions(redactionOptionsForWorkspace(cfg, s.opts.WorkDir))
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
	return s.runRawMode(ctx, in, out, true)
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
			hist := history
			if s.inputHistoryDisabled() {
				hist = nil
			}
			line, err = cliui.ReadInteractiveLine(inFile, s.lineReader, s.out, prompt, hist, s.completeLine)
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

func startupBrief(lang i18n.Lang) string {
	if i18n.Resolve(string(lang)) == i18n.RU {
		return "Введите /help для команд, /config для настроек; Enter — отправить, Shift+Enter/Ctrl+J — новая строка, Esc — очистить, Ctrl+C/Ctrl+D — выход."
	}
	return "Type /help for commands, /config for settings; Enter submit, Shift+Enter/Ctrl+J newline, Esc clear, Ctrl+C/Ctrl+D exit."
}

func buildStartupWelcomeLang(colors bool, sections []string, lang i18n.Lang) []string {
	lines := append([]string{""}, version.Banner(colors)...)
	lines = append(lines, " "+welcomeVersionLine(), "", startupBrief(lang))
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
	if !s.busy && s.pendingApproval == nil && s.pendingRedaction == nil && !s.scrollbarExpired() {
		return now, false
	}
	s.spinner++
	return now, true
}

// runRaw runs the full-screen-ish raw mode (alternate screen, simple render).
func (s *session) runRaw(ctx context.Context, in, out *os.File) error {
	return s.runRawMode(ctx, in, out, false)
}

func (s *session) runRawMode(ctx context.Context, in, out *os.File, regular bool) error {
	restore, err := makeRaw(in)
	if err != nil {
		return err
	}
	defer restore()
	s.regularMode = regular
	if !regular {
		_, _ = out.WriteString("\x1b[?1049h\x1b[?25h\x1b[?2004h")
		if s.mouse {
			_, _ = out.WriteString("\x1b[?1000h\x1b[?1006h")
		}
	} else {
		_, _ = out.WriteString("\x1b[?25h\x1b[?2004h")
	}
	defer func() {
		_, _ = out.WriteString(KeyProtocolDisable(s.kittyKeys))
		_, _ = out.WriteString("\x1b[?2004l")
		if s.mouse && !regular {
			_, _ = out.WriteString("\x1b[?1006l\x1b[?1000l")
		}
		_, _ = out.WriteString("\x1b[?25h")
		if !regular {
			_, _ = out.WriteString("\x1b[?1049l")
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
			_, _ = out.WriteString(formatFullscreenExitOutputMode(lines, sid, s.cfg.FullscreenExitOutput))
		}
	}()
	s.colors = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	s.rawMode = true
	s.rawReader = bufio.NewReader(in)
	s.rawIn = in
	s.rawOut = out
	s.restoreTerminal = restore
	s.queryTerminalCapabilities()
	if s.ui != nil {
		s.ui.SetInteractive(true)
		defer s.ui.SetInteractive(false)
	}
	s.approvalCh = make(chan approvalCall, 1)
	s.redactionCh = make(chan redactionCall, 1)
	s.execDone = make(chan execOutcome, 1)
	defer func() {
		if s.execCancel != nil {
			s.execCancel()
		}
	}()
	// Welcome window: colored ASCII-art banner, build version and brief help.
	// The banner itself lives in the version package; the fixed footer keeps
	// working directory, model, mode, theme and redaction.
	if regular {
		s.say(s.tr("regular.banner", welcomeVersionLine()))
	}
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
	termCh, stopTerm := notifyTerminate()
	defer stopTerm()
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
		return s.busy || s.pendingApproval != nil || s.pendingRedaction != nil || s.scrollbarExpired()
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
			case <-ctx.Done():
				s.exited = true
				break drain
			case <-termCh:
				s.exited = true
				break drain
			case <-resizeCh:
				renderDue(true)
			case call := <-s.approvalCh:
				s.pendingApproval = &call
				s.trustMenu = newApprovalTrustMenu(call.req)
				renderDue(true)
			case call := <-s.redactionCh:
				s.pendingRedaction = &call
				s.redactionStage = "action"
				s.redactionAction = ""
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
		if s.atNotifyPending() {
			dirty = true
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
		if ctx.Err() != nil {
			break
		}
		b, ok, err := readInputByte(s.rawReader, in.Fd(), wait)
		if err != nil {
			return nil
		}
		if !ok {
			continue
		}
		if s.pendingRedaction != nil {
			s.handleRedactionInput(b, in.Fd(), out)
			renderDue(true)
			continue
		}
		if s.pendingApproval != nil {
			s.handleApprovalInput(b, in.Fd(), out)
			renderDue(true)
			continue
		}
		if s.ui != nil && s.ui.OverlayBlocking() && s.pendingApproval == nil && s.pendingRedaction == nil && s.trustMenu == nil && s.picker == "" && !s.ui.hasDialog() && s.cfgMenu == nil && s.modelMenu == nil {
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
	for i, l := range s.searchSourceLines() {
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
	sourceLen := len(s.searchSourceLines())
	if idx < 0 {
		idx = 0
	}
	if idx >= sourceLen {
		idx = sourceLen - 1
	}
	// Approximate scroll offset from the bottom; exact wrapping is applied on
	// the next render, so keep a conservative offset.
	linesFromBottom := sourceLen - 1 - idx
	if linesFromBottom > 0 {
		s.setScrollOffset(linesFromBottom)
	} else {
		s.setScrollOffset(0)
	}
}

func (s *session) renderRaw(out *os.File, input []rune) {
	cols, rows := termSize(out)
	s.renderRawAt(out, input, cols, rows)
}

func (s *session) renderRawAt(out *os.File, input []rune, cols, rows int) {
	s.jumpRow, s.jumpCol, s.jumpWidth = 0, 0, 0
	s.tabHits = nil
	s.subPromptRuleRow = 0
	if s.picker == "subagents" {
		s.refreshSubagentPicker("")
	}
	if cols < minTerminalCols {
		cols = minTerminalCols
	}
	if rows < 6 {
		rows = 6
	}
	// Overlays replace the editor display without mutating the edit buffer.
	displayCursor := -1
	if s.cfgMenu != nil {
		lines := s.configMenuPanelLines(s.configMenuView(), cols, rows)
		input = []rune(strings.Join(lines, "\n"))
		displayCursor = len(input)
	} else if s.modelMenu != nil {
		lines := s.modelMenuPanelLines(s.modelMenuView(), cols, rows)
		input = []rune(strings.Join(lines, "\n"))
		displayCursor = len(input)
	} else if s.picker != "" {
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
	} else if s.pendingRedaction != nil {
		label := strings.Join(redactionPromptLines(s.pendingRedaction.req, s.redactionStage, s.redactionAction), "\n")
		input = []rune(label)
		displayCursor = len(input)
		menuOverlay = true
	} else if s.pendingApproval != nil {
		label := strings.Join(approvalPromptLines(s.pendingApproval.req), "\n")
		input = []rune(label)
		displayCursor = len(input)
		menuOverlay = true
	}
	if s.wizard && s.wizardStep >= 0 && s.wizardStep < len(s.wizardSteps) && wizardStepIsSecret(s.wizardSteps[s.wizardStep].Key) {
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
	if (s.trustPrompt || s.wizard || s.energyWizard || (s.trustMenu != nil && s.trustMenu.stage == "resource")) && s.picker == "" && s.pendingApproval == nil && s.pendingRedaction == nil && !s.searchOpen && uiSnap.dialog == nil {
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

	obsState := s.observationSubagent()
	observing := obsState != nil
	// Completion popup (pi-style live suggestions below the editor box).
	compItems := s.syncCompletions()
	if s.picker != "" || s.pendingApproval != nil || s.pendingRedaction != nil || s.trustMenu != nil || s.wizard || s.cfgMenu != nil || s.modelMenu != nil || observing {
		compItems = nil
	}
	fullLayout := cols >= fullTerminalCols && rows >= fullTerminalRows

	// Subagent tab bar. When subagents exist, the tab bar is part of the
	// bottom-docked block (tab bar + footer, plus the observation separator
	// on a subagent tab) at a fixed row from the bottom on every tab
	// (SPEC-T §2.1.9); it is rendered inside footerLines, so tabHeight
	// stays 0 (the block is already accounted for by footerHeight).
	tabLine := ""
	var tabZones []tabHitZone
	if len(s.subagentOrder) > 0 || s.observing != "" {
		tabLine, tabZones = s.buildSubagentTabBar(cols)
	}
	tabHeight := 0

	// Footer: 80x24+ keeps the two-line pi-style footer; smaller terminals
	// adaptively reduce extra info down to a shortened dir + model name.
	var footerLines []string
	hasSubagents := len(s.subagentOrder) > 0 || s.observing != ""
	if observing {
		footerLines = s.observationFooterLines(cols, rows)
	} else if fullLayout {
		footerLines = s.fullFooterLines(cols)
	} else {
		footerLines = s.compactFooterLines(cols, rows)
	}
	if uiSnap.footer != "" && !hasSubagents {
		footerLines = strings.Split(uiSnap.footer, "\n")
	}
	if uiSnap.status != "" {
		footerLines = append(footerLines, " "+uiSnap.status)
	}
	if s.busy && !observing && (uiSnap.workingMessage != "" || uiSnap.workingIndicator != "") {
		line := strings.TrimSpace(uiSnap.workingIndicator + " " + uiSnap.workingMessage)
		footerLines = append(footerLines, " "+line)
	}
	// Bottom-docked subagent block (SPEC-T §2.1.9): the tab bar sits at the
	// same row from the bottom on every tab, so exactly dockBelow footer
	// rows (the height of the observation footer: 2 in the full layout, 1
	// in the compact one) stay below it and any wrapped footer overflow goes
	// above it. The observation tab separates the transcript from the tab
	// bar with a full-width rule directly above it (REQ-TUI-034); the main
	// tab has no such rule.
	tabOffset := -1
	sepOffset := -1
	badgeShift := 0
	if hasSubagents {
		dockBelow := 2
		if !fullLayout {
			dockBelow = 1
		}
		if dockBelow > len(footerLines) {
			dockBelow = len(footerLines)
		}
		split := len(footerLines) - dockBelow
		dock := make([]string, 0, len(footerLines)+2)
		dock = append(dock, footerLines[:split]...)
		inserted := 0
		if observing {
			label := "expand"
			if s.subPromptExpanded {
				label = "hide"
			}
			sepOffset = len(dock)
			dock = append(dock, subagentPromptRuleLine(cols, label))
			inserted++
		}
		if tabLine != "" {
			tabOffset = len(dock)
			dock = append(dock, tabLine)
			inserted++
		}
		dock = append(dock, footerLines[split:]...)
		footerLines = dock
		tabLine = "" // rendered as part of the bottom-docked block
		if s.subBadgeFooterLine >= split {
			badgeShift = inserted
		}
	}
	footerHeight := len(footerLines)

	compLines := s.completionDisplayLines(compItems, cols)
	maxComp := rows - (2 + 1 + footerHeight + tabHeight + len(compLines))
	if maxComp < 0 {
		maxComp = 0
	}
	if len(compLines) > maxComp {
		compLines = compLines[:maxComp]
	}

	// Editor visual lines (soft-wrap, correct visual cursor position).
	editorHidden := observing && s.picker == "" && !menuOverlay && s.cfgMenu == nil && s.modelMenu == nil &&
		!s.trustPrompt && !s.wizard && !s.energyWizard && !s.searchOpen && uiSnap.dialog == nil
	var promptBlock []string
	if editorHidden && observing && s.subPromptExpanded {
		maxPromptLines := rows - footerHeight - 3
		if maxPromptLines < 1 {
			maxPromptLines = 1
		}
		promptBlock = append(promptBlock, subagentPromptRuleLine(cols, "prompt"))
		promptBlock = append(promptBlock, s.subagentPromptContentLines(obsState, cols, maxPromptLines)...)
	}
	editorWinStart := 0
	editorHeight := 0
	cursorRow, cursorCol := 0, 0
	var editorLines []string
	if !editorHidden {
		editorLines, cursorRow, cursorCol = wrapEditorInput(inputRunes, cur, cols)
		rulesHeight := 2
		if s.regularMode {
			rulesHeight = 0
		}
		baseFixed := rulesHeight + len(compLines) + footerHeight + tabHeight + 1 // rules + completion + footer + transcript min
		maxEditor := rows - baseFixed
		if maxEditor < 1 {
			maxEditor = 1
		}
		editorHeight = len(editorLines)
		if editorHeight > maxEditor {
			editorHeight = maxEditor
		}
		if editorHeight < 1 {
			editorHeight = 1
		}
		if cursorRow >= editorHeight {
			editorWinStart = cursorRow - editorHeight + 1
		}
		if editorWinStart+editorHeight > len(editorLines) {
			editorWinStart = len(editorLines) - editorHeight
		}
		if editorWinStart < 0 {
			editorWinStart = 0
		}
	}
	pendingLines := s.pendingZoneLines()
	if observing {
		pendingLines = nil
	}
	pendingHeight := len(pendingLines)
	widgetHeight := 0
	widgetAboveHeight := 0
	showWidgets := !editorHidden
	if showWidgets {
		if uiSnap.widgetAbove != "" {
			widgetAboveHeight = len(strings.Split(uiSnap.widgetAbove, "\n"))
			widgetHeight += widgetAboveHeight
		}
		if uiSnap.widgetBelow != "" {
			widgetHeight += len(strings.Split(uiSnap.widgetBelow, "\n"))
		}
	}
	editorBlock := 0
	if !editorHidden {
		if s.regularMode {
			editorBlock = editorHeight
		} else {
			editorBlock = 2 + editorHeight
		}
	} else if len(promptBlock) > 0 {
		editorBlock = len(promptBlock)
	}
	visible := rows - (editorBlock + len(compLines) + footerHeight + widgetHeight + pendingHeight + tabHeight)
	if visible < 1 {
		visible = 1
	}

	// Transcript wrapping with output padding 1 and optional scrollbar column.
	var promptStarts []int
	buildTranscript := func(width int) ([]string, []string) {
		if width < 1 {
			width = 1
		}
		promptStarts = nil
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
		if observing && obsState != nil {
			for i, item := range s.subagentTranscriptLines(obsState, uiSnap.hiddenThinkingText) {
				line := item.text
				if s.searchOpen && strings.TrimSpace(s.searchQuery) != "" && strings.Contains(strings.ToLower(line), strings.ToLower(s.searchQuery)) {
					line = Paint(line, s.theme.Warning, s.colors)
				}
				if s.searchOpen && len(s.searchMatches) > 0 && i == s.searchMatches[s.searchIdx] {
					line = Paint(line, s.theme.Prompt, s.colors)
				}
				appendLines(line, item.group)
			}
			return all, groups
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
			if s.colors {
				switch strings.TrimSpace(l) {
				case "You:":
					promptStarts = append(promptStarts, len(all))
					line = markdown.OSC133A + markdown.OSC133B + line
				case "Assistant:", "Intermediate:":
					line = markdown.OSC133C + line
				}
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
	if s.regularMode {
		showScroll = false
	}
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
	if s.followPaused && len(s.renderedAll) > 0 {
		// Manual scroll pins the top transcript line while new output or dock
		// changes alter the visible height (pi ScrollView semantics).
		s.scroll = len(all) - s.scrollAnchor - visible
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
	if s.scroll == 0 {
		// Reaching the end restores follow-end (pi ScrollView semantics).
		s.followPaused = false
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
	s.renderedAll = all
	s.renderedStart = start
	s.renderedVisible = visible
	s.renderedCols = cols
	s.scrollbarShown = showScroll
	s.renderedPromptLines = append([]int(nil), promptStarts...)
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
			if containsSGR(line) {
				if rowBG != "" {
					line = s.fillMessageBackground(line, rowBG, availWidth)
				}
			} else {
				plainLine := stripOSCPrefix(strings.TrimLeft(line, " "))
				trimmed := strings.TrimLeft(plainLine, " ")
				label := strings.TrimSpace(plainLine)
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
						line = Paint(line, firstNonEmpty(s.theme.ThinkingText, s.theme.Muted), true)
					case strings.HasPrefix(trimmed, "approved:"):
						line = Paint(line, s.theme.Success, true)
					case strings.HasPrefix(trimmed, "denied:"):
						line = Paint(line, s.theme.Error, true)
					case strings.HasPrefix(trimmed, "[tool]"):
						fg := firstNonEmpty(s.theme.ToolTitle, s.theme.Accent)
						bg := ""
						if strings.Contains(trimmed, "(error)") {
							fg = s.theme.Error
							bg = s.theme.ToolErrorBg
						} else if strings.Contains(trimmed, "(running)") {
							bg = s.theme.ToolPendingBg
						} else if strings.Contains(trimmed, "(ok)") {
							bg = s.theme.ToolSuccessBg
						}
						line = Paint(line, joinSGR(fg, bg), true)
					case strings.HasPrefix(trimmed, "Steering:") || strings.HasPrefix(trimmed, "Follow-up:"):
						line = Paint(line, s.theme.Warning, true)
					case strings.HasPrefix(trimmed, "Alt+Up"):
						line = Paint(line, s.theme.Muted, true)
					case strings.HasPrefix(trimmed, "[subagent]"):
						line = Paint(line, s.theme.Muted, true)
					}
				}
			}
		}
		if s.selection.active && line != "" {
			line = s.highlightSelectionLine(line, start+i)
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
	if showWidgets && uiSnap.widgetAbove != "" {
		for _, wl := range strings.Split(uiSnap.widgetAbove, "\n") {
			outRows = append(outRows, wl)
		}
	}
	if len(promptBlock) > 0 {
		for i, pl := range promptBlock {
			if markdown.VisibleWidth(pl) > cols {
				pl = markdown.Truncate(pl, cols)
			}
			if i == 0 {
				outRows = append(outRows, Paint(pl, s.footerCode(), s.colors))
				continue
			}
			if s.colors && pl != "" {
				pl = Paint(pl, s.theme.Text, true)
			}
			outRows = append(outRows, pl)
		}
	}
	if tabLine != "" {
		outRows = append(outRows, tabLine)
		row := len(outRows)
		hits := make([]tabHitZone, 0, len(tabZones))
		for _, z := range tabZones {
			z.Row = row
			hits = append(hits, z)
		}
		s.tabHits = hits
	}
	if !editorHidden {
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
		if strings.HasPrefix(strings.TrimSpace(string(inputRunes)), "!") && s.theme.BashMode != "" {
			ruleColor = s.theme.BashMode
			modeColor = s.theme.BashMode
		}
		editorColor := s.theme.Text
		if modeColor != "" && !menuOverlay {
			editorColor = modeColor
		}
		if !s.regularMode {
			outRows = append(outRows, Paint(topRule, ruleColor, s.colors))
		}
		for i := 0; i < editorHeight; i++ {
			idx := editorWinStart + i
			text := ""
			if idx < len(editorLines) {
				text = editorLines[idx]
			}
			if markdown.VisibleWidth(text) > cols {
				text = markdown.Truncate(text, cols)
			}
			if idx == cursorRow && !s.cfg.ShowHardwareCursor && !menuOverlay && s.colors {
				text = insertSoftwareCursor(text, cursorCol)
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
		if !s.regularMode {
			outRows = append(outRows, Paint(strings.Repeat("─", cols), ruleColor, s.colors))
		}
	}
	if showWidgets && uiSnap.widgetBelow != "" {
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
	footerStartRow := len(outRows) + 1
	if observing && sepOffset >= 0 {
		s.subPromptRuleRow = footerStartRow + sepOffset
	}
	if uiSnap.footer != "" && !observing {
		s.subBadgeRow, s.subBadgeCol, s.subBadgeWidth = 0, 0, 0
	}
	for _, fl := range footerLines {
		if s.colors && !strings.Contains(fl, "\x1b[") {
			fl = Paint(fl, s.footerCode(), true)
		}
		outRows = append(outRows, fl)
	}
	// The subagent tab bar is part of the bottom-docked footer block;
	// compute its hit-zone row from the rendered footer grid.
	if hasSubagents && tabOffset >= 0 {
		row := footerStartRow + tabOffset
		hits := make([]tabHitZone, 0, len(tabZones))
		for _, z := range tabZones {
			z.Row = row
			hits = append(hits, z)
		}
		s.tabHits = hits
	}
	if s.subBadgeWidth > 0 {
		s.subBadgeRow = footerStartRow + s.subBadgeFooterLine + badgeShift
	}
	if len(outRows) > rows {
		outRows = outRows[:rows]
	}
	for _, ov := range uiSnap.overlays {
		if !ov.Visible {
			continue
		}
		boxLines, x, y := RenderOverlayBox(ov, cols, rows, false, "")
		for i, bl := range boxLines {
			row := y - 1 + i
			if row < 0 || row >= rows {
				continue
			}
			for len(outRows) <= row {
				outRows = append(outRows, "")
			}
			outRows[row] = composeOverlayLine(outRows[row], bl, x-1, cols)
		}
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
		b.WriteString("\x1b[?2026h")
		if s.regularMode {
			b.WriteString(strings.Join(outRows, "\r\n"))
		} else {
			b.WriteString("\x1b[2J\x1b[H")
			b.WriteString(strings.Join(outRows, "\r\n"))
		}
		b.WriteString("\x1b[?2026l")
	}
	s.lastFrame = append([]string(nil), outRows...)
	s.lastFrameCols = cols
	s.lastFrameRows = rows
	// The editor sits below the visible transcript, the pending queue zone,
	// extension widgetAbove lines, the subagent tab bar and the top rule.
	editorTop := visible + pendingHeight + widgetAboveHeight + tabHeight + 2
	if s.regularMode {
		editorTop = visible + pendingHeight + widgetAboveHeight + tabHeight + 1
	}
	cursorRowAbs := editorTop + (cursorRow - editorWinStart)
	if editorHidden {
		cursorRowAbs = rows
	}
	if cursorRowAbs < 1 {
		cursorRowAbs = 1
	}
	if cursorRowAbs > rows {
		cursorRowAbs = rows
	}
	cursorColAbs := 1 + cursorCol
	if editorHidden {
		cursorColAbs = 1
	}
	if cursorColAbs < 1 {
		cursorColAbs = 1
	}
	if cursorColAbs > cols {
		cursorColAbs = cols
	}
	if editorHidden {
		s.editorRow = 0
		s.editorCol = 0
		s.editorTop = 0
	} else {
		s.editorRow = cursorRowAbs
		s.editorCol = cursorColAbs
		s.editorTop = editorTop
	}
	cursorShow := "\x1b[?25h"
	if editorHidden || s.pendingApproval != nil || s.pendingRedaction != nil || (s.trustMenu != nil && s.trustMenu.stage != "resource") || (!s.cfg.ShowHardwareCursor && s.colors) {
		cursorShow = "\x1b[?25l"
	}
	fmt.Fprintf(&b, "\x1b[%d;%dH%s", cursorRowAbs, cursorColAbs, cursorShow)
	_, _ = out.WriteString(b.String())
}

// filterExitTranscriptLines drops startup help/resource sections from the
// exit transcript while keeping the banner/version and conversation.
func filterExitTranscriptLines(lines []string) []string {
	briefEN := startupBrief(i18n.EN)
	briefRU := startupBrief(i18n.RU)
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
	return formatFullscreenExitOutputMode(lines, sid, "transcript")
}

// formatFullscreenExitOutputMode renders transcript+resume hint (transcript)
// or only the resume hint (resume-hint) after leaving fullscreen mode.
func formatFullscreenExitOutputMode(lines []string, sid, mode string) string {
	var b strings.Builder
	if !strings.EqualFold(strings.TrimSpace(mode), "resume-hint") {
		lines = filterExitTranscriptLines(lines)
		for _, l := range lines {
			b.WriteString(l)
			b.WriteString("\r\n")
		}
		if len(lines) > 0 {
			b.WriteString("\r\n")
		}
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
