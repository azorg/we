// File: "tui.go"

package tui

import (
	"bufio"
	"context"
	"crypto/rand"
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
	"github.com/azorg/we/internal/resources"
	sessionpkg "github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/markdown"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/pkg/textwidth"
	"github.com/azorg/we/pkg/trust"
	"github.com/azorg/we/version"
)

type session struct {
	pendingPresentation   map[string]any
	presentationDone      <-chan struct{}
	presentedSource       string
	lastDisplay           string
	frameFailed           bool
	delivery              *ext.TaskDelivery
	opts                  Options
	logicalWorkDir        string
	out                   io.Writer
	transcript            []string
	elements              []transcriptElement
	flatMirror            []string
	flatElemCount         int
	flatElemRows          int
	flatElemRowCount      []int
	flatView              flatMirrorView
	streamSegments        []streamSegment
	turnSteps             int
	turnStart             time.Time
	regularElementIdx     int
	regularStarted        bool
	regularClearPending   bool
	regularBottomRows     int
	regularEditorIndex    int
	thinkingRevealed      bool
	toolsRevealed         bool
	history               []llm.Message
	mode                  core.PermissionMode
	modelRef              string
	webToolsEnabled       bool
	webSwitch             *tools.WebToolsSwitch
	thinkingSwitch        *core.ThinkingSwitch
	privGuard             *tools.PrivGuard
	setupIncomplete       bool
	lang                  i18n.Lang
	cfg                   config.Config
	permissions           *perm.Service
	redaction             *redact.Engine
	exited                bool
	rawReader             *bufio.Reader
	lineReader            *bufio.Reader
	kittyKeys             bool
	modifyOtherKeys       bool
	terminalPalette       TerminalPalette
	imageCell             ImageCellSize
	imageProbeKitty       bool
	imageEscapes          map[imageEscapeKey]string
	lastImageBlocks       []frameImageBlock
	themeName             string
	theme                 Theme
	colors                bool
	viewCols              int
	cursor                int
	preferredVisualCol    int
	preferredVisualSet    bool
	hist                  []string
	histIdx               int
	draft                 string
	cmdHist               []string
	cmdHistIdx            int
	cmdDraft              string
	scroll                int
	followPaused          bool
	scrollAnchor          int
	scrollbarMode         string
	scrollbarVisibleUntil time.Time
	scrollbarDragging     bool
	welcomeSeparator      bool
	doubleEscapeAction    string
	lastEscape            time.Time
	thinking              string
	rawMode               bool
	regularMode           bool
	store                 *sessionpkg.FileStore
	sess                  *sessionpkg.Session
	pendingSessionID      string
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
	clipboard             clipboardPlatform
	clipboardPasteCh      chan clipboardPaste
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
	usage                 core.Usage
	liveUsage             core.Usage
	childUsage            core.Usage
	liveContext           int
	lastContext           int
	compactedContext      int
	compactionPending     bool
	compactObserved       bool
	baseTokens            int
	baseModel             string
	baseWeb               bool
	baseImageHint         string
	baseRenderHint        string
	baseReady             bool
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
	providerRetryAt       time.Time
	approvalCh            chan approvalCall
	redactionCh           chan redactionCall
	pendingRedaction      *redactionCall
	redactionStage        string
	redactionAction       core.RedactionAction
	execDone              chan execOutcome
	execCancel            context.CancelFunc
	compacting            *compactRun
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
	subClosedSeq          uint64
	observing             string
	subBadgeRow           int
	subBadgeCol           int
	subBadgeWidth         int
	subBadgeFooterLine    int
	tabHits               []tabHitZone
	mainPrompt            promptPanel
	subPrompt             promptPanel
	promptHistory         []string
	subCloseHintRow       int
	subCloseHintCol       int
	subCloseHintWidth     int
	wizard                bool
	wizardStep            int
	wizardData            map[string]string
	wizardSteps           []wizardStep
	wizardDefaults        map[string]string

	energyWizard     bool
	energyMode       string
	energyModelRef   string
	energyData       map[string]string
	energySteps      []energyPrompt
	energyStep       int
	execEvents       chan core.Event
	streamText       string
	streamCommitted  bool
	chatGroup        string
	intermediateOpen bool
	streamThinking   string
	toolEntries      []toolEntry
	toolExpanded     bool
	thinkingExpanded bool
	hideThinking     bool
	atMu             sync.Mutex
	stateMu          sync.Mutex
	atCache          *atCache
	atForceSync      bool

	extCompletionMu    sync.Mutex
	extCompletionCache map[string]extCompletionEntry

	completionKey          string
	completionIdx          int
	completionDismissed    bool
	completionChoice       string
	cfgMenu                *configMenuState
	configFilePath         string
	modelMenu              *modelMenuState
	editorTop              int
	undoStack              []editSnapshot
	redoStack              []editSnapshot
	trustPrompt            bool
	trustRetry             bool
	initPrompt             *initRequest
	minillmOffer           *minillmOffer
	minillmRun             *minillmDownloadRun
	minillmProgress        string
	contextAfterTrust      bool
	ui                     *UIHost
	searchOpen             bool
	searchQuery            string
	searchMatches          []int
	searchIdx              int
	handbookPager          *handbookPager
	lastFrame              []string
	lastFrameCols          int
	lastFrameRows          int
	renderedAll            []string
	renderedHistory        []string
	visibleLinks           []transcriptLink
	renderedViews          []viewRow
	renderedHasOverlay     bool
	remoteImages           remoteImageState
	linkClick              bool
	mouseClick             mouseClickState
	editorSel              editorSelection
	editorTopRow           int
	editorRowsRendered     int
	editorWinStartRendered int
	editorLinesRendered    []string
	renderedStart          int
	renderedVisible        int
	renderedPromptLines    []int
	renderedCols           int
	transcriptRenderVer    uint64
	transcriptCacheSig     transcriptRenderSignature
	transcriptCache        map[int]transcriptRenderData
	liveTranscriptCache    map[int]*liveTranscriptCache
	scrollbarShown         bool
	selection              textSelection
	modelPatterns          []string
	skillPaths             []string
	noSkills               bool
	promptPaths            []string
	noPrompts              bool
	themePaths             []string
	noThemes               bool
	extraThemes            map[string]Theme
	skillsChanged          func([]core.SkillCatalogEntry)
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
	guard := tools.PrivGuardFrom(ctx)
	if guard == nil {
		guard = &tools.PrivGuard{}
	}
	thinkingLevel := strings.TrimSpace(opts.Thinking)
	if thinkingLevel == "" {
		thinkingLevel = "off"
	}
	s := &session{
		privGuard:      guard,
		opts:           opts,
		logicalWorkDir: opts.DisplayWorkDir,
		queue:          opts.Queue,
		out:            opts.Streams.Stdout,
		mode:           opts.Mode,
		modelRef:       opts.ModelRef,
		lang:           i18n.Resolve(opts.Config.UI.Lang),
		cfg:            opts.Config,
		permissions:    opts.Permissions,
		redaction:      opts.Redaction,
		thinking:       thinkingLevel,
		// The switch publishes /thinking changes to runs in flight, so the
		// level applies to the remaining steps of the current Run.
		thinkingSwitch:     core.NewThinkingSwitch(thinkingLevel),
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
		skillsChanged:      opts.SkillsChanged,
		// The switch starts disabled and is published to runs in flight, so
		// /web on|off during Working reaches the current Run (TD-014, D-158).
		webSwitch: tools.NewWebToolsSwitch(false),
	}
	if opts.ExtensionSessionState != nil {
		opts.ExtensionSessionState(s)
	}
	if opts.ExtensionModelState != nil {
		opts.ExtensionModelState(s)
	}
	if s.ui == nil {
		s.ui = NewUIHost()
	}
	s.ui.setStatusTimeout(statusTimeoutFromConfig(s.cfg))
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
			s.syncPromptHistory()
			if strings.TrimSpace(s.modelRef) == "" && s.sess.Header.Model != "" {
				s.modelRef = s.sess.Header.Model
				s.syncThinkingFromModelRef(s.modelRef)
			}
		} else {
			s.sess = &sessionpkg.Session{Header: sessionpkg.Header{Cwd: opts.WorkDir, Model: opts.ModelRef}}
			s.pendingSessionID = strings.TrimSpace(opts.NewSessionID)
			if s.pendingSessionID == "" {
				s.pendingSessionID = sessionpkg.NewID()
			}
		}
		if strings.TrimSpace(opts.SessionName) != "" {
			s.ensureSession().Header.Name = strings.TrimSpace(opts.SessionName)
		}
		if s.sess != nil {
			s.setWebTools(s.sess.WebToolsEnabled())
		}
	} else {
		// Ephemeral sessions keep a live extension scope id without persistence.
		s.pendingSessionID = strings.TrimSpace(opts.NewSessionID)
		if s.pendingSessionID == "" {
			s.pendingSessionID = sessionpkg.NewID()
		}
	}
	if opts.Executor != nil && !opts.SkipSetupWizard {
		if issue := config.MissingSetup(s.cfg, s.agentDir()); issue != nil {
			s.setupIncomplete = true
			s.say("warning: LLM is not configured.")
			if issue.Kind != "models" && issue.Reason != "" {
				for _, line := range markdown.Wrap("  Reason: "+issue.Reason+".", menuWrapWidth) {
					s.say(line)
				}
			}
			s.sayHint("  TUI: /models — connect a provider and model (cancel to skip)")
			s.sayHint("  CLI: we models add --provider <name> --model <id> --api-key-stdin")
			s.sayHint("  CLI: we auth set --provider <name> --api-key-stdin")
			s.sayHint("Type /models to start, or /help for all commands.")
		}
	}
	// LLM access comes first: do not mix the project trust question into
	// first-run setup. It is asked after setup completes (for example after
	// /models saves a working provider/model).
	if !s.setupIncomplete {
		s.maybeTrustPrompt()
	}
	if s.opts.MinillmOffer && s.opts.Minillm != nil && s.opts.Minillm.NeedsDownload() {
		s.offerMinillmDownload(0, false)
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
	if s.lastFlatLineNonEmpty() {
		s.appendElement(transcriptElement{Kind: entryService, Lines: []string{""}})
	}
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
// from surrounding text without changing the plain-text transcript. Commands
// match only at token boundaries so path parts such as foo/config/bar stay
// plain; callers apply it only to hint/help rows (REQ-TUI-025).
func (s *session) highlightHintLine(line string) string {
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
			if token := line[i:j]; isHintSlashCommand(token) &&
				(j >= len(line) || (!isSlashCommandChar(line[j]) && line[j] != '/')) {
				b.WriteString(Paint(token, s.theme.Prompt, true))
				i = j
				continue
			}
		}
		if (i == 0 || isSlashCommandBoundary(line[i-1])) && strings.HasPrefix(line[i:], "we ") {
			matched := false
			for _, cmd := range []string{"we models", "we auth", "we config"} {
				if !strings.HasPrefix(line[i:], cmd) {
					continue
				}
				end := i + len(cmd)
				if end < len(line) && (isSlashCommandChar(line[end]) || line[end] == '/') {
					continue
				}
				b.WriteString(Paint(cmd, s.theme.Accent, true))
				i = end
				matched = true
				break
			}
			if matched {
				continue
			}
		}
		b.WriteByte(line[i])
		i++
	}
	out := b.String()
	if strings.Contains(out, "Trust this project?") {
		out = strings.ReplaceAll(out,
			"Type y to allow, or n to deny.",
			"Type "+Paint("y", s.theme.Success, true)+" to allow, or "+Paint("n", s.theme.Error, true)+" to deny.")
	}
	return out
}

// isHintSlashCommand reports whether token is a slash command highlighted in
// hint/help rows.
func isHintSlashCommand(token string) bool {
	switch token {
	case "/config", "/help", "/models", "/keys", "/mcp", "/permissions", "/trust", "/auth", "/redaction":
		return true
	}
	return false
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
	var lines, roles []string
	for _, line := range strings.Split(text, "\n") {
		clean := sanitize(line)
		if s.colors {
			clean = s.highlightSlashCommands(clean)
		}
		lines = append(lines, clean)
		roles = append(roles, classifyServiceRole(clean))
	}
	s.appendElement(transcriptElement{Kind: entryService, Lines: lines, Roles: roles, Level: levelsFromLines(lines)})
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
	case s.initPrompt != nil:
		return "Init project instructions · type y or n", s.theme.Warning
	case s.minillmOffer != nil:
		return "Download we/minillm model · type y, a model number, or n", s.theme.Warning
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
	case s.initPrompt != nil:
		prompt = fmt.Sprintf("Create %s in %s? Type y to create, or n to cancel. [y/n]:", strings.Join(s.initPrompt.names, ", "), s.initPrompt.dir)
	case s.minillmOffer != nil:
		prompt = s.minillmDownloadPrompt()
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
	// Inline image rows carry graphics escapes: padding or repainting them
	// would corrupt the sequence.
	if isTerminalImageRow(row) {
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

// terminalTabWidth matches markdown.RuneWidth's tab cell width so expanding a
// literal tab keeps the row width the transcript wrapper computed.
const terminalTabWidth = 4

// fitTerminalRow expands literal tabs and clamps a rendered row to cols
// visible cells so the terminal cannot auto-wrap the row onto the next line
// (BUG 0050).
func fitTerminalRow(row string, cols int) string {
	// Inline image rows are variable-length escapes, not text: measuring or
	// truncating them would corrupt the sequence.
	if isTerminalImageRow(row) {
		return row
	}
	if strings.ContainsRune(row, '\t') {
		row = strings.ReplaceAll(row, "\t", strings.Repeat(" ", terminalTabWidth))
	}
	if cols > 0 && markdown.VisibleWidth(row) > cols {
		row = markdown.Truncate(row, cols)
	}
	return row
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
		for j < len(s) && (s[j] < 0x40 || s[j] > 0x7e) {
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
	return sanitizeControls(textwidth.StripANSI(s), false)
}

func sanitizeControls(s string, keepEscape bool) string {
	var b strings.Builder
	for _, r := range s {
		if keepEscape && r == 0x1b {
			b.WriteRune(r)
			continue
		}
		if r == '\r' {
			continue
		}
		if r == '\n' || r == '\t' {
			b.WriteByte(' ')
			continue
		}
		if r < 0x20 || (r >= 0x7f && r <= 0x9f) {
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
	return s.handleCommandContext(context.Background(), line)
}

func (s *session) handleCommandContext(ctx context.Context, line string) string {
	if s.compacting != nil {
		return s.tr("compact.wait")
	}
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
	if cmd == "/compact" {
		out := s.runCompact(ctx, args)
		s.invalidateExtensionCompletions()
		return out
	}
	out := spec.Handler(s, args)
	s.invalidateExtensionCompletions()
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
		if err := trust.Set(s.agentDir(), s.opts.WorkDir, trust.Trusted); err != nil {
			s.sayService("error: trust: " + err.Error())
			return
		}
		v := true
		s.opts.ProjectTrusted = &v
		s.trustPrompt = false
		s.trustRetry = false
		s.sayService(s.reloadConfig())
		s.syncHostWorkDir(true)
		s.sayService("trust: trusted " + s.opts.WorkDir)
		if s.contextAfterTrust {
			s.contextAfterTrust = false
			s.sayService(formatResourceSection("Context", s.contextResourceItems()))
		}
	case "n", "no", "deny":
		_ = trust.Set(s.agentDir(), s.opts.WorkDir, trust.Denied)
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
	if s.compacting != nil {
		s.sayService(s.tr("compact.wait"))
		return
	}
	line = strings.TrimSpace(line)
	if line == "" && !s.wizard && !s.energyWizard && s.trustMenu == nil && s.cfgMenu == nil && s.modelMenu == nil && s.initPrompt == nil && s.minillmOffer == nil {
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
	if s.initPrompt != nil {
		if out := s.answerInit(line); out != "" {
			s.sayService(out)
		}
		return
	}
	if s.minillmOffer != nil {
		if out := s.answerMinillmDownload(line); out != "" {
			s.sayService(out)
		}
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
				s.runPromptMode(ctx, expanded, false)
				return
			}
		}
		if out := s.handleCommandContext(ctx, line); out != "" {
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
	raw, _ := json.Marshal(map[string]string{"command": cmd})
	limits := tools.Limits{
		BashTimeout:    timeout,
		MaxOutputBytes: s.cfg.Limits.BashMaxOutputBytes,
		MaxReadBytes:   s.cfg.Limits.ReadMaxBytes,
		MaxSearchLines: s.cfg.Limits.SearchMaxLines,
	}
	start := time.Now()
	res, err := s.executeUserBash(ctx, limits, cmd, raw)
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
	s.appendToolElement(e)
	s.flushToolEntries()
	if sendToModel && !e.IsError {
		s.runPromptMode(ctx, "Shell output:\n"+e.Output, false)
	}
}

// runPrompt submits one user prompt: it is recorded in the session prompt
// history (REQ-TUI-042) and executed.
func (s *session) runPrompt(ctx context.Context, line string) {
	s.runPromptMode(ctx, line, true)
}

// runPromptMode executes a prompt; record controls whether the line is added
// to the session prompt history (false for expanded slash templates and `!!`
// shell output, REQ-TUI-042).
func (s *session) runPromptMode(ctx context.Context, line string, record bool) {
	if s.opts.Executor == nil {
		s.sayService("error: no executor configured")
		return
	}
	if s.rawMode && s.approvalCh != nil {
		if s.busy {
			s.queueInput(line, false)
			return
		}
		if record {
			s.recordPrompt(line)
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
	if record {
		s.recordPrompt(line)
	}
	s.beginUserGroup(line)
	s.appendUserImages(attachments)
	approver := &tuiApprover{session: s}
	ctx = s.requestContext(ctx)
	res, err := s.opts.Executor(ctx, expanded, attachments, s.history, s.mode, s.effectiveModelRef(), approver, nil)
	if err != nil {
		s.applyExecPartialResult(ctx, res)
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.applyExecResult(ctx, res)
}

// webContext carries the session web-tools state into the executor together
// with the thread-safe switch that runs in flight read on every model step, so
// /web on|off during Working applies to the current Run (TD-014, D-158).
func (s *session) webContext(ctx context.Context) context.Context {
	ctx = tools.WithWebTools(ctx, s.webToolsEnabled)
	if s.webSwitch != nil {
		ctx = tools.WithWebToolsSwitch(ctx, s.webSwitch)
	}
	return ctx
}

// setWebTools records the session web-tools flag and publishes it to the
// switch shared with runs in flight.
func (s *session) setWebTools(enabled bool) {
	s.webToolsEnabled = enabled
	if s.webSwitch == nil {
		s.webSwitch = tools.NewWebToolsSwitch(enabled)
		return
	}
	s.webSwitch.Set(enabled)
}

func (s *session) projectTrusted() bool {
	return s.projectTrustedAt(s.opts.WorkDir)
}

func (s *session) projectTrustedAt(workDir string) bool {
	ws := workDir
	if ws == "" {
		ws = "."
	}
	if s.opts.ProjectTrusted != nil {
		return *s.opts.ProjectTrusted
	}
	decision, err := trust.Get(s.agentDir(), ws)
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
	decision, err := trust.Get(s.agentDir(), s.opts.WorkDir)
	if err != nil || decision != trust.Ask {
		return
	}
	if cfg, cerr := config.Load(""); cerr == nil && strings.TrimSpace(cfg.DefaultProjectTrust) != "" && strings.ToLower(strings.TrimSpace(cfg.DefaultProjectTrust)) != "ask" {
		return
	}
	s.trustPrompt = true
	s.trustRetry = false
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
	s.baseReady = false
	s.lastContext = 0
	res := resources.Resolve(resources.Options{
		Config:      s.cfg,
		WorkDir:     s.opts.WorkDir,
		Trusted:     s.projectTrusted(),
		SkillPaths:  s.skillPaths,
		NoSkills:    s.noSkills,
		PromptPaths: s.promptPaths,
		NoPrompts:   s.noPrompts,
		ThemePaths:  s.opts.ThemePaths,
		NoThemes:    s.noThemes,
	})
	for _, w := range res.Warnings {
		s.say("warning: " + w)
	}
	s.skills = res.Skills
	s.prompts = res.Prompts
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
	s.themePaths = res.ThemePaths
	s.loadExtraThemes()
	if s.skillsChanged != nil {
		s.skillsChanged(resources.SkillCatalog(s.skills))
	}
}

func (s *session) expandCustomCommand(line string) (string, bool) {
	return resources.ExpandCommand(line, s.skills, s.prompts, s.cfg.EnableSkillCommands)
}

func (s *session) startExec(ctx context.Context, line string) {
	expanded, attachments, err := expandAtMentions(line, s.opts.WorkDir)
	s.beginUserGroup(line)
	if err != nil {
		s.ensureIntermediateGroup()
		s.say("error: " + err.Error())
		return
	}
	s.startPreparedExec(ctx, line, expanded, attachments)
}

func (s *session) startPreparedExec(ctx context.Context, line, expanded string, attachments []llm.ContentBlock) {
	s.appendUserImages(attachments)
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
	s.childUsage = core.Usage{}
	s.liveUsage = core.Usage{}
	s.liveContext = 0
	s.compactedContext = 0
	s.compactionPending = false
	s.compactObserved = false
	s.tps.Reset()
	execCtx, cancel := context.WithCancel(ctx)
	execCtx = s.requestContext(execCtx)
	s.execCancel = cancel
	approver := &tuiApprover{session: s}
	history := s.history
	mode := s.mode
	ref := s.effectiveModelRef()
	events := make(chan core.Event, streamEventBatch)
	s.execEvents = events
	s.streamText = ""
	s.streamThinking = ""
	s.streamSegments = nil
	s.streamCommitted = false
	s.frameFailed = false
	s.lastDisplay = ""
	s.presentedSource = ""
	s.turnSteps = 0
	s.turnStart = time.Now()
	s.clearRetryStatus()
	onEvent := func(ev core.Event) {
		// Fast path: never drop an event while the channel has room.
		select {
		case events <- ev:
			return
		default:
		}
		if ev.Type == core.EventTurnEnd {
			// The partial turn_end of an aborted run must reach the transcript
			// (TD-009); the main loop keeps draining execEvents until execDone.
			select {
			case events <- ev:
			case <-time.After(2 * time.Second):
			}
			return
		}
		select {
		case events <- ev:
		case <-execCtx.Done():
		}
	}
	go func() {
		defer core.GuardPanic()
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
	s.providerRetryAt = time.Time{}
	s.retryAttempt = 0
	s.retryTotal = 0
	s.retryDelay = 0
}

func (s *session) handleStreamEvent(ev core.Event) {
	if ev.Type == core.EventSubagentStart || ev.Type == core.EventSubagentEnd || ev.AgentID != "" {
		if ev.Type == core.EventSubagentEnd && ev.Subagent != nil && ev.Subagent.Depth == 1 {
			// The next parent usage includes these calls, but its context does not.
			u := ev.Subagent.Usage
			s.childUsage.InputTokens += u.InputTokens
			s.childUsage.OutputTokens += u.OutputTokens
			s.childUsage.TotalTokens += u.TotalTokens
		}
		s.handleSubagentEvent(ev)
		return
	}
	switch ev.Type {
	case core.EventRetry:
		if ev.RetryPhase == core.ProviderResumePhase {
			s.providerRetryAt = time.Now().Add(time.Duration(ev.DelayMs) * time.Millisecond)
		}
		s.retryAttempt = ev.RetryAttempt
		s.retryTotal = ev.RetryTotal
		s.retryDelay = time.Duration(ev.DelayMs) * time.Millisecond
	case core.EventRetryReady:
		s.clearRetryStatus()
	case core.EventStepCheckpoint:
		s.clearRetryStatus()
		s.flushToolEntries()
		if strings.TrimSpace(ev.Delta) != "" {
			s.sayService(ev.Delta)
		}
	case core.EventTextDelta:
		s.clearRetryStatus()
		s.streamText += ev.Delta
		s.appendStreamDelta(entryAssistant, ev.Delta)
	case core.EventThinkingDelta:
		s.clearRetryStatus()
		s.ensureIntermediateGroup()
		s.streamThinking += ev.Delta
		s.appendStreamDelta(entryThinking, ev.Delta)
	case core.EventUsage:
		s.noteLiveUsage(ev.Usage)
	case core.EventCompact:
		s.noteCompaction(ev)
	case core.EventTurnEnd:
		s.handleTurnEnd(ev)
	case core.EventUserMessage:
		s.flushToolEntries()
		if strings.TrimSpace(ev.Delta) != "" {
			// Queued steering/follow-up prompts are recorded when they are
			// actually sent to the model (REQ-TUI-042).
			s.recordPrompt(ev.Delta)
			s.beginUserGroup(ev.Delta)
		}
	case core.EventToolStart:
		s.clearRetryStatus()
		s.ensureIntermediateGroup()
		e := toolEntry{Name: ev.Tool, Input: s.decodeToolInputForDisplay(ev.Input), Running: true, Start: time.Now()}
		s.toolEntries = append(s.toolEntries, e)
		s.appendToolElement(e)
	case core.EventToolEnd:
		var updated *toolEntry
		for i := len(s.toolEntries) - 1; i >= 0; i-- {
			e := &s.toolEntries[i]
			if e.Name == ev.Tool && e.Running {
				e.Output = s.unmaskForDisplay(ev.Output)
				e.IsError = ev.IsError
				e.Running = false
				if ev.DurationMs > 0 {
					e.Duration = time.Duration(ev.DurationMs) * time.Millisecond
				} else {
					e.Duration = time.Since(e.Start)
				}
				cp := *e
				updated = &cp
				break
			}
		}
		if updated == nil {
			cp := toolEntry{Name: ev.Tool, Input: s.decodeToolInputForDisplay(ev.Input), Output: s.unmaskForDisplay(ev.Output), IsError: ev.IsError, Duration: time.Duration(ev.DurationMs) * time.Millisecond}
			updated = &cp
		}
		if updated.Duration == 0 {
			updated.Duration = time.Millisecond
		}
		s.updateToolElement(*updated)
	}
	if ev.Delta != "" && (ev.Type == core.EventTextDelta || ev.Type == core.EventThinkingDelta) {
		s.iterRXBytes += len([]byte(ev.Delta))
		s.iterRXToks = s.approxTokens(len([]byte(s.streamText + s.streamThinking)))
		s.tps.AddBytes(time.Now(), len([]byte(ev.Delta)), s.tpsWindow())
	}
}

func (s *session) handleTurnEnd(ev core.Event) {
	s.clearRetryStatus()
	s.flushToolEntries()
	// Commit reasoning segments persisted in history at their chronological place.
	for _, seg := range s.liveSegments() {
		if seg.Kind == entryThinking && strings.TrimSpace(seg.Text) != "" {
			s.appendThinkingElement(seg.Text)
		}
	}
	text := ev.Delta
	s.streamText = ""
	s.streamThinking = ""
	s.streamSegments = nil
	if strings.TrimSpace(text) == "" {
		s.turnSteps++
		return
	}
	s.lastResp = text
	s.turnSteps++
	if s.timingsShowSteps() {
		s.sayService(fmt.Sprintf("step %d · %s", s.turnSteps, formatDuration(time.Since(s.turnStart))))
	}
	if ev.HasToolCalls && !ev.Final {
		s.ensureIntermediateGroup()
		s.chatGroup = "intermediate"
		s.sayMarkdown(text)
		s.ensureBlankLine()
		s.streamCommitted = true
		return
	}
	s.beginAssistantGroup()
	s.sayMarkdown(text)
	s.ensureBlankLine()
	s.streamCommitted = true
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
	if s.compactionPending || (out.res.Outcome.Compactions > 0 && !s.compactObserved) {
		// A compaction invalidated the previous usage measurement and no new
		// usage arrived after it: fall back to the committed-history estimate.
		s.lastContext = 0
	} else {
		s.lastContext = s.liveContext
	}
	s.childUsage = core.Usage{}
	s.liveUsage = core.Usage{}
	s.liveContext = 0
	s.compactedContext = 0
	s.compactionPending = false
	s.compactObserved = false
	s.execEvents = nil
	s.streamText = ""
	s.streamThinking = ""
	s.streamSegments = nil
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
	if s.timingsShowSummary() && s.turnSteps > 0 {
		elapsed := time.Since(s.turnStart)
		if s.turnStart.IsZero() {
			elapsed = 0
		}
		s.sayService(fmt.Sprintf("steps: %d · time: %s", s.turnSteps, formatDuration(elapsed)))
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
	if ctx.Err() == nil && res.Outcome.Reason == core.FinishCompleted && strings.TrimSpace(res.Text) != "" && s.opts.ExtensionEvent != nil && !s.frameFailed && s.lastDisplay != "" && s.presentedSource == res.Text {
		frontend := "line"
		if s.rawMode {
			frontend = "fullscreen"
			if s.regularMode {
				frontend = "regular"
			}
		}
		s.presentationDone = ctx.Done()
		s.pendingPresentation = map[string]any{"session_id": s.effectiveSessionID(), "turn_id": rand.Text(), "text": res.Text, "display_text": s.lastDisplay, "reason": string(res.Outcome.Reason), "frontend": frontend}
	}
	s.recordRunOutcome(res)
	s.saveCurrentSession(ctx)
}

// agentDir returns the effective agent directory for state, sessions and resources.
func (s *session) agentDir() string {
	return s.cfg.EffectiveAgentDir()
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
	// Re-register the runtime provider so a reloaded config keeps resolving
	// we/minillm while the runtime pseudo-model is active.
	if s.opts.Minillm != nil {
		s.opts.Minillm.Register(&s.cfg)
	}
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
		s.syncThinkingFromModelRef(s.modelRef)
	} else if cfg.DefaultModel != "" {
		s.modelRef = cfg.DefaultModel
		s.syncThinkingFromModelRef(s.modelRef)
	}
	s.setupIncomplete = config.MissingSetup(cfg, cfg.EffectiveAgentDir()) != nil
	if m, err := perm.ParseMode(cfg.PermissionMode); err == nil {
		s.mode = core.PermissionMode(m)
	}
	if s.redaction != nil {
		s.applyRedactionOptions(cfg)
	}
	s.scrollbarMode = normalizeScrollbarMode(cfg.FullscreenScrollbar)
	s.doubleEscapeAction = normalizeDoubleEscapeAction(cfg.DoubleEscapeAction)
	s.hideThinking = cfg.HideThinkingBlock
	if s.ui != nil {
		s.ui.setStatusTimeout(statusTimeoutFromConfig(cfg))
	}
	return fmt.Sprintf("reloaded: theme=%s mode=%s redaction=%s model=%s skills=%d prompts=%d", s.themeName, s.mode, enabledWord(s.redaction.Enabled()), s.modelRef, len(s.skills), len(s.prompts))
}

// statusTimeoutFromConfig converts the configured extension status timeout to
// a duration; zero or negative means auto-hide is disabled.
func statusTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.UI.StatusTimeoutSeconds <= 0 {
		return 0
	}
	return time.Duration(cfg.UI.StatusTimeoutSeconds) * time.Second
}

func (s *session) applyRedactionOptions(cfg config.Config) {
	if s.redaction == nil {
		return
	}
	s.redaction.SetOptions(redactionOptionsForWorkspace(cfg, s.opts.WorkDir))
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
		uiOutWriteln(s.out, strings.Join(s.trustMenuLines(), "\n"))
		uiOutWritestr(s.out, "approval> ")
		line, err := s.lineReader.ReadString('\n')
		if err != nil && line == "" {
			return core.ApprovalDeny, err
		}
		line = strings.TrimSpace(line)
		done, decision, output, close := s.handleTrustMenuKey(line)
		if output != "" {
			uiOutWriteln(s.out, output)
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

// finishPresentation consumes the pending signal even on failed output.
func (s *session) finishPresentation(ok bool) {
	payload := s.pendingPresentation
	s.pendingPresentation = nil
	done := s.presentationDone
	s.presentationDone = nil
	select {
	case <-done:
		return
	default:
	}
	if ok && payload != nil && !s.exited && payload["session_id"] == s.effectiveSessionID() {
		s.emitExtension(ext.ResponsePresentedHook, payload)
	}
}

func (s *session) writeFrame(out io.Writer, frame string) {
	n, err := io.WriteString(out, frame)
	if (err != nil || n != len(frame)) && s.presentedSource != "" {
		s.frameFailed = true
	}
	s.finishPresentation(!s.frameFailed)
}

func (s *session) runLineLoop(ctx context.Context, inFile *os.File) error {
	flush := func() {
		ok := true
		for _, t := range s.transcript {
			line := t + "\n"
			if n, err := io.WriteString(s.out, line); err != nil || n != len(line) {
				ok = false
			}
		}
		s.finishPresentation(ok && ctx.Err() == nil)
		s.transcript = nil
		s.elements = nil
		s.flatMirror = nil
		s.resetFlatMirror()
		s.invalidateTranscriptRender()
	}
	flush()
	history := cliui.NewSplitHistory(0)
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
			var hist cliui.LineHistory = history
			if s.inputHistoryDisabled() {
				hist = nil
			}
			line, err = cliui.ReadInteractiveLineWithChoices(inFile, s.lineReader, s.out, prompt, hist, s.completeLine, s.lineChoices)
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
		return "Введите /help для команд, /config для настроек; Enter — отправить, Ctrl+J — новая строка, Esc — очистить, Ctrl+C/Ctrl+D — выход."
	}
	return "Type /help for commands, /config for settings; Enter submit, Ctrl+J newline, Esc clear, Ctrl+C/Ctrl+D exit."
}

// isStartupBriefLine reports whether line is the startup brief help line
// (English or Russian) that may highlight slash commands (REQ-TUI-025).
func isStartupBriefLine(line string) bool {
	return line == startupBrief(i18n.EN) || line == startupBrief(i18n.RU)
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
	if !s.busy && s.compacting == nil && s.pendingApproval == nil && s.pendingRedaction == nil && !s.scrollbarExpired() {
		return now, false
	}
	s.spinner++
	return now, true
}

// writeTerminalQuiet writes s to a terminal stream and drops the error:
// escape sequences, cursor control and teardown output are best-effort, and a
// vanished terminal must not abort a render or teardown path.
func writeTerminalQuiet(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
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
		writeTerminalQuiet(out, "\x1b[?1049h\x1b[?25h\x1b[?2004h")
		if s.mouse {
			writeTerminalQuiet(out, "\x1b[?1002h\x1b[?1006h")
		}
	} else {
		writeTerminalQuiet(out, "\x1b[?25h\x1b[?2004h")
	}
	defer func() {
		s.writeTerminalTeardown(out, regular)
		if !regular {
			// fullscreen-exit-output: leave a compact transcript tail and resume hint
			// on the normal screen after leaving the alternate screen.
			sid := "memory"
			if s.sess != nil && s.sess.Header.ID != "" {
				sid = s.sess.Header.ID
			}
			writeTerminalQuiet(out, s.fullscreenExitOutput(sid))
		}
	}()
	s.colors = os.Getenv("NO_COLOR") == "" && os.Getenv("TERM") != "dumb"
	s.rawMode = true
	defer s.cancelDelivery()
	s.rawReader = rawInputReader(in)
	s.rawIn = in
	s.rawOut = out
	s.restoreTerminal = restore
	core.SetPanicHook(s.panicRestore(out, restore, regular))
	defer core.SetPanicHook(nil)
	s.queryTerminalCapabilities()
	defer textwidth.SetTerminalProfile(textwidth.TerminalProfile{})
	if s.ui != nil {
		s.ui.SetInteractive(true)
		defer s.ui.SetInteractive(false)
	}
	s.approvalCh = make(chan approvalCall, 1)
	s.redactionCh = make(chan redactionCall, 1)
	s.clipboardPasteCh = make(chan clipboardPaste, 1)
	s.execDone = make(chan execOutcome, 1)
	imageCtx, cancelImages := context.WithCancel(ctx)
	defer cancelImages()
	s.remoteImages = remoteImageState{ctx: imageCtx, done: make(chan remoteImageResult, 1)}
	defer func() {
		if s.execCancel != nil {
			s.execCancel()
		}
		if s.compacting != nil {
			s.compacting.cancel()
		}
		if s.minillmRun != nil {
			s.minillmRun.cancel()
		}
	}()
	// Welcome window: colored ASCII-art banner, build version and brief help.
	// The banner itself lives in the version package; the fixed footer keeps
	// working directory, model, mode, theme and redaction.
	if regular {
		s.say(s.tr("regular.banner", welcomeVersionLine()))
	}
	welcome := s.startupWelcomeLines(s.colors)
	if len(welcome) > 0 {
		s.ensureElements()
		s.transcript = prependWelcome(welcome, s.transcript)
		s.elements = elementsFromLegacyLines(s.transcript)
		s.flatMirror = s.transcript
		s.resetFlatMirror()
		s.regularElementIdx = 0
		s.invalidateTranscriptRender()
	}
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
		return s.busy || s.compacting != nil || s.minillmRun != nil || s.pendingApproval != nil || s.pendingRedaction != nil || s.scrollbarExpired()
	}
	var compactReady *compactOutcome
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
			case res := <-s.clipboardPasteCh:
				s.applyClipboardPaste(in.Fd(), res)
				renderDue(true)
			case result := <-s.remoteImages.done:
				s.finishRemoteImage(result)
				renderDue(true)
			case result := <-s.compactDone():
				compactReady = &result
			case line := <-s.minillmProgressChan():
				s.minillmProgress = line
				dirty = true
			case out := <-s.minillmDone():
				s.finishMinillmDownload(out)
				renderDue(true)
			case done := <-s.execDone:
				s.finishExec(ctx, done)
				renderDue(true)
			default:
				break drain
			}
		}
		if s.atNotifyPending() || s.ui.widgetPending() {
			dirty = true
		}
		if s.ui != nil && s.ui.statusExpired(time.Now()) {
			dirty = true
		}
		if s.ui.editorTextPending() {
			// Consume a queued extension editor text promptly.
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
		// Give an already pending key (in particular Escape) a chance to
		// cancel a ready summary before committing it to the session.
		if compactReady != nil {
			wait = 0
		}
		b, ok, err := readInputByte(s.rawReader, in.Fd(), wait)
		if err != nil {
			return nil
		}
		if !ok && s.delivery != nil {
			if commit := s.prepareDelivery(ctx); commit != nil {
				b, ok, err = readInputByte(s.rawReader, in.Fd(), 0)
				if err != nil {
					return nil
				}
				if !ok && ctx.Err() == nil && s.deliveryAllowed() {
					commit()
					renderDue(true)
				}
			}
		}
		if !ok && s.ui != nil && s.ui.editorTextPending() {
			if commit, id, submit, valid := s.prepareAsyncEditorText(ctx); commit != nil {
				b, ok, err = readInputByte(s.rawReader, in.Fd(), 0)
				if err != nil {
					return nil
				}
				if !ok {
					req, current := s.ui.editorTextRequestSnapshot()
					if ctx.Err() == nil && valid && current && req.id == id && s.editorTextAllowed() &&
						req.valid != nil && req.valid(submit) {
						commit()
						status := "inserted"
						if submit {
							status = "submitted"
						}
						s.ui.finishEditorText(id, status)
						renderDue(true)
					} else {
						s.ui.finishEditorText(id, "cancelled")
					}
				}
			} else if s.ui.editorTextPending() {
				// An unconsumable request (draft/state conflict, denied grant)
				// is reported as failed so the extension can keep the preview.
				if req, ok := s.ui.editorTextRequestSnapshot(); ok {
					s.ui.finishEditorText(req.id, "failed")
				}
			}
		}
		if !ok {
			if compactReady != nil {
				s.finishCompaction(*compactReady)
				compactReady = nil
				renderDue(true)
			}
			continue
		}
		s.cancelDelivery()
		s.cancelPendingEditorText()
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
	s.viewCols = cols
	s.visibleLinks = s.visibleLinks[:0]
	s.jumpRow, s.jumpCol, s.jumpWidth = 0, 0, 0
	s.tabHits = nil
	s.mainPrompt.ruleRow = 0
	s.renderedHistory = nil
	s.subPrompt.ruleRow = 0
	s.subCloseHintRow, s.subCloseHintCol, s.subCloseHintWidth = 0, 0, 0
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
	var menuLines []string
	var menuInput string
	if s.cfgMenu != nil {
		menuLines = s.configMenuPanel(s.configMenuView(), editorWrapWidthFor(cols), rows, &menuInput)
		input = []rune(menuInput)
		displayCursor = len(input)
	} else if s.modelMenu != nil {
		menuLines = s.modelMenuPanel(s.modelMenuView(), editorWrapWidthFor(cols), rows, &menuInput)
		input = []rune(menuInput)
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
			s.appendNotification(n)
		}
	}
	if uiSnap.dialog != nil {
		lines := uiSnap.dialog.lines()
		input = []rune(strings.Join(lines, "\n"))
		displayCursor = len([]rune(lines[len(lines)-1]))
	}
	if menuOverlay || s.searchOpen || uiSnap.dialog != nil {
		menuLines = nil
	}
	prefix := ""
	if (s.trustPrompt || s.initPrompt != nil || s.minillmOffer != nil || s.wizard || s.energyWizard || (s.trustMenu != nil && s.trustMenu.stage == "resource")) && s.picker == "" && s.pendingApproval == nil && s.pendingRedaction == nil && !s.searchOpen && uiSnap.dialog == nil {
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
	if s.regularMode {
		s.renderRegularRawAt(out, inputRunes, cur, cols, rows, uiSnap, menuLines)
		return
	}

	obsState := s.observationSubagent()
	observing := obsState != nil
	pager := s.handbookPager != nil
	// editorOverlay reports whether an overlay/modal owns the editor area;
	// the prompt panels (REQ-TUI-035, REQ-TUI-042) are hidden while it is
	// open.
	editorOverlay := s.picker != "" || menuOverlay || s.cfgMenu != nil || s.modelMenu != nil ||
		s.trustPrompt || s.initPrompt != nil || s.minillmOffer != nil || s.wizard || s.energyWizard || s.searchOpen || uiSnap.dialog != nil || s.trustMenu != nil
	// mainPanel shows the session prompt history in the editor area on the
	// main tab (REQ-TUI-042).
	mainPanel := !observing && !pager && s.mainPrompt.expanded && !editorOverlay
	// Do not show live suggestions when another panel owns the input.
	compItems := s.syncCompletions()
	if s.picker != "" || s.pendingApproval != nil || s.pendingRedaction != nil || s.trustMenu != nil || s.initPrompt != nil || s.cfgMenu != nil || s.modelMenu != nil || observing || pager || mainPanel {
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
	if s.hasSubagentTabs() && !pager {
		tabLine, tabZones = s.buildSubagentTabBar(cols)
	}
	tabHeight := 0

	// Footer: 80x24+ keeps the two-line pi-style footer; smaller terminals
	// adaptively reduce extra info down to a shortened dir + model name.
	var footerLines []string
	hasSubagents := s.hasSubagentTabs()
	if pager {
		footerLines = []string{s.handbookStatusLine(cols), s.handbookKeyLine(cols)}
	} else if observing {
		footerLines = s.observationFooterLines(cols, rows)
	} else if fullLayout {
		footerLines = s.fullFooterLines(cols)
	} else {
		footerLines = s.compactFooterLines(cols, rows)
	}
	if s.compacting != nil {
		footerLines[len(footerLines)-1] = s.compactionFooter(cols)
	}
	if s.minillmRun != nil && len(footerLines) > 0 {
		footerLines[len(footerLines)-1] = s.minillmDownloadFooter(cols)
	}
	if uiSnap.footer != "" && !hasSubagents && !pager && s.compacting == nil && s.minillmRun == nil {
		footerLines = strings.Split(uiSnap.footer, "\n")
	}
	var extraFooterLines []string
	if uiSnap.status != "" {
		extraFooterLines = append(extraFooterLines, " "+uiSnap.status)
	}
	if s.busy && !observing && !pager && (uiSnap.workingMessage != "" || uiSnap.workingIndicator != "") {
		line := strings.TrimSpace(uiSnap.workingIndicator + " " + uiSnap.workingMessage)
		extraFooterLines = append(extraFooterLines, " "+line)
	}
	if len(extraFooterLines) > 0 && (!hasSubagents || pager) {
		footerLines = append(footerLines, extraFooterLines...)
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
	obsLine2Offset := -1
	badgeShift := 0
	if hasSubagents && !pager {
		dockBelow := 2
		if !fullLayout {
			dockBelow = 1
		}
		if dockBelow > len(footerLines) {
			dockBelow = len(footerLines)
		}
		split := len(footerLines) - dockBelow
		dock := make([]string, 0, len(footerLines)+len(extraFooterLines)+2)
		dock = append(dock, footerLines[:split]...)
		dock = append(dock, extraFooterLines...)
		extraCount := len(extraFooterLines)
		inserted := 0
		if observing && s.picker != "subagents" {
			label := promptPanelLabelExpand
			if s.subPrompt.expanded {
				label = promptPanelLabelHide
			}
			sepOffset = len(dock)
			// The observation separator uses the editor rule color so the
			// line above the footer matches the main window (REQ-TUI-004).
			dock = append(dock, Paint(promptPanelRuleLine(cols, promptPanelToggleLabel(label, s.promptPanelToggleHintText())), s.ruleCode(), s.colors))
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
		if observing && len(footerLines) > 0 && fullLayout {
			obsLine2Offset = extraCount + inserted + 1
		}
		if s.subBadgeFooterLine >= split {
			badgeShift = extraCount + inserted
		}
	}
	footerHeight := len(footerLines)

	// Editor visual lines (soft-wrap, correct visual cursor position).
	// The unified prompt panel occupies the editor area: on the observation
	// tab it replaces the hidden editor (REQ-TUI-035), on the main tab it
	// replaces the editor while expanded (REQ-TUI-042).
	editorHidden := (observing || pager) && !editorOverlay
	if s.selection.history && (!mainPanel || cols != s.renderedCols) {
		s.clearSelection()
	}
	// The editor selection gesture ends when the editor is hidden or the
	// buffer is replaced: the stored rows no longer match the screen.
	if editorHidden || (len(s.editBuffer) == 0 && s.editorSel.active) {
		s.editorSel = editorSelection{}
	}
	var promptBlock []string
	var promptRules map[int]bool
	var promptStyled map[int]bool
	appendPromptRule := func(label string) {
		if promptRules == nil {
			promptRules = map[int]bool{}
		}
		promptRules[len(promptBlock)] = true
		promptBlock = append(promptBlock, promptPanelRuleLine(cols, label))
	}
	// appendPromptContent lays out the prompt panel content window and shows
	// the scrollbar only when not all content fits (REQ-TUI-035,
	// REQ-TUI-042): when the content overflows, the wrap width is reduced by
	// one column so the scrollbar never truncates the text.
	appendPromptContent := func(p *promptPanel, content func(width int) []string, maxPromptLines int) {
		lines := content(cols)
		if len(lines) > maxPromptLines && cols > 1 {
			lines = content(cols - 1)
		}
		start, end := p.window(len(lines), maxPromptLines)
		visible := lines[start:end]
		if mainPanel {
			s.renderedHistory = lines
			if s.selection.history {
				// Highlight only content, before adding the scrollbar.
				visible = append([]string(nil), visible...)
				for i, line := range visible {
					visible[i] = s.highlightSelectionLine(line, start+i)
				}
			}
		}
		if p.total > p.viewport {
			visible = s.promptPanelScrollbarLines(visible, p.scroll, p.viewport, p.total, cols)
			if promptStyled == nil {
				promptStyled = map[int]bool{}
			}
			for _, ln := range visible {
				promptStyled[len(promptBlock)] = true
				promptBlock = append(promptBlock, ln)
			}
			return
		}
		promptBlock = append(promptBlock, visible...)
	}
	if mainPanel {
		editorHidden = true
		maxPromptLines := rows - footerHeight - 3
		if maxPromptLines < 1 {
			maxPromptLines = 1
		}
		appendPromptRule(promptPanelLabelPrompt)
		appendPromptContent(&s.mainPrompt, s.mainPromptPanelContentLines, maxPromptLines)
		appendPromptRule(promptPanelToggleLabel(promptPanelLabelHide, s.promptPanelToggleHintText()))
	}
	if editorHidden && observing && s.subPrompt.expanded {
		maxPromptLines := rows - footerHeight - 3
		if maxPromptLines < 1 {
			maxPromptLines = 1
		}
		appendPromptRule(promptPanelLabelPrompt)
		appendPromptContent(&s.subPrompt, func(width int) []string {
			return s.subagentPromptContentLines(obsState, width)
		}, maxPromptLines)
	}
	editorWinStart := 0
	editorHeight := 0
	cursorRow, cursorCol := 0, 0
	var editorLines []string
	if !editorHidden {
		editorLines, cursorRow, cursorCol = wrapEditorInput(inputRunes, cur, editorWrapWidthFor(cols))
		// Reserve the editor before auxiliary panels, including both rules
		// and one transcript row.
		maxEditor := max(1, rows-2-footerHeight-tabHeight-1)
		editorHeight = len(editorLines)
		if editorHeight > maxEditor {
			editorHeight = maxEditor
		}
		if editorHeight < 1 {
			editorHeight = 1
		}
		// Keep the clicked line under the pointer for dragging and repeated
		// clicks instead of snapping it to the bottom of a scrolled editor.
		if s.editorSel.active && cursorRow == s.editorSel.aRow &&
			cursorRow >= s.editorWinStartRendered && cursorRow < s.editorWinStartRendered+editorHeight {
			editorWinStart = s.editorWinStartRendered
		} else if cursorRow >= editorHeight {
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
	editorBlock := len(promptBlock)
	var widgetLines, panelLines []string
	panelGap := 0
	if !editorHidden {
		editorBlock = 2 + editorHeight
		panelLines = menuLines
		if panelLines == nil {
			panelLines = s.completionDisplayLines(compItems, cols)
		}
		available := max(0, rows-editorBlock-footerHeight-tabHeight-1)
		pendingLines = pendingLines[:min(len(pendingLines), available)]
		available -= len(pendingLines)
		if len(panelLines) > 0 && available >= 2 {
			panelGap = 1
			available--
		}
		panelLines = panelLines[:min(len(panelLines), available)]
		widgetLines = editorWidgetLines(uiSnap, available-len(panelLines))
	}
	visible := rows - (editorBlock + len(panelLines) + panelGap + footerHeight + len(widgetLines) + len(pendingLines) + tabHeight)
	if visible < 1 {
		visible = 1
	}

	// Transcript wrapping with output padding 1 and optional scrollbar column.
	var promptStarts []int
	buildTranscript := func(width int) ([]string, []string, []viewRow) {
		if width < 1 {
			width = 1
		}
		promptStarts = nil
		if pager {
			return s.handbookPagerBuild(width)
		}
		if observing && obsState != nil {
			var all, groups []string
			for i, item := range s.subagentTranscriptLines(obsState, uiSnap.hiddenThinkingText) {
				line := item.text
				if s.searchOpen && strings.TrimSpace(s.searchQuery) != "" && strings.Contains(strings.ToLower(line), strings.ToLower(s.searchQuery)) {
					line = Paint(line, s.theme.Warning, s.colors)
				}
				if s.searchOpen && len(s.searchMatches) > 0 && i == s.searchMatches[s.searchIdx] {
					line = Paint(line, s.theme.Prompt, s.colors)
				}
				for _, part := range strings.Split(line, "\n") {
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
							groups = append(groups, item.group)
						}
					}
				}
			}
			return all, groups, nil
		}
		all, groups, views, starts := s.buildTranscriptData(width, false)
		promptStarts = starts
		if uiSnap.header != "" {
			var hAll, hGroups []string
			var hViews []viewRow
			for _, part := range strings.Split(uiSnap.header, "\n") {
				if part == "" {
					hAll = append(hAll, "")
					hGroups = append(hGroups, "")
					hViews = append(hViews, viewRow{})
					continue
				}
				for _, wl := range markdown.Wrap(part, width) {
					if wl == "" {
						hAll = append(hAll, "")
						hGroups = append(hGroups, "")
						hViews = append(hViews, viewRow{})
					} else {
						hAll = append(hAll, " "+wl)
						hGroups = append(hGroups, "")
						hViews = append(hViews, viewRow{text: wl, role: roleHeader})
					}
				}
			}
			offset := len(hAll)
			if len(starts) > 0 {
				shifted := make([]int, len(starts))
				for i, v := range starts {
					shifted[i] = v + offset
				}
				starts = shifted
				promptStarts = starts
			}
			all = append(hAll, all...)
			groups = append(hGroups, groups...)
			views = append(hViews, views...)
		}
		return all, groups, views
	}
	mode := normalizeScrollbarMode(s.scrollbarMode)
	all, allGroups, allViews := buildTranscript(cols - 1)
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
		all, allGroups, allViews = buildTranscript(cols - 2)
		showScroll = len(all) > visible || s.scroll > 0
	} else if overflow {
		// Without a visible scrollbar use the full transcript width.
		all, allGroups, allViews = buildTranscript(cols)
	}
	if !pager {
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
	}
	var start, end int
	if pager {
		hp := s.handbookPager
		hp.visible = visible
		maxOff := len(all) - visible
		if maxOff < 0 {
			maxOff = 0
		}
		if hp.offset > maxOff {
			hp.offset = maxOff
		}
		if hp.offset < 0 {
			hp.offset = 0
		}
		start = hp.offset
		end = start + visible
		if end > len(all) {
			end = len(all)
		}
	} else {
		end = len(all) - s.scroll
		if end > len(all) {
			end = len(all)
		}
		if end < 0 {
			end = 0
		}
		start = end - visible
		if start < 0 {
			start = 0
		}
	}
	s.renderedAll = all
	s.renderedStart = start
	s.renderedVisible = visible
	s.renderedCols = cols
	s.scrollbarShown = showScroll
	s.renderedPromptLines = append([]int(nil), promptStarts...)
	lines := all[start:end]
	var lineGroups []string
	if len(allGroups) == len(all) {
		lineGroups = allGroups[start:end]
	}
	var lineViews []viewRow
	if len(allViews) == len(all) {
		lineViews = allViews[start:end]
	}
	s.renderedViews = append(s.renderedViews[:0], lineViews...)
	s.renderedHasOverlay = false
	for _, overlay := range uiSnap.overlays {
		if overlay.Visible {
			s.renderedHasOverlay = true
			break
		}
	}

	var outRows []string
	// Rule rows (editor rules, prompt panel rule, observation separator) are
	// always rewritten in differential frames so a stale cell left there can
	// never persist (BUG 0050, BUG 0074).
	var ruleRows []int
	paintRuleRow := func(row string) string {
		ruleRows = append(ruleRows, len(outRows))
		return row
	}
	showJump := !pager && s.scroll > 0 && visible >= 2
	// The scrollbar track spans the whole transcript viewport, including the
	// jump-to-latest row, so its geometry never depends on the indicator.
	barView := visible
	if barView < 1 {
		barView = 1
	}
	scrollCell := func(row int) (string, string) {
		glyph := s.scrollbarGlyph(row, barView, len(all), start)
		color := s.theme.Muted
		if glyph == "┃" {
			color = s.theme.Accent
		}
		return glyph, color
	}
	for i := 0; i < visible; i++ {
		line := ""
		group := ""
		rowBG := ""
		if showJump && i == visible-1 {
			// The jump indicator is centred within the cells left of the
			// scrollbar column so the track/thumb cell stays on the row.
			jump := "↓ Jump to latest message · Ctrl+End"
			avail := cols
			if showScroll {
				avail = cols - 1
			}
			if markdown.VisibleWidth(jump) > avail {
				jump = markdown.Truncate(jump, avail)
			}
			pad := (avail - markdown.VisibleWidth(jump)) / 2
			if pad < 0 {
				pad = 0
			}
			line = strings.Repeat(" ", pad) + jump
			if s.colors {
				line = Paint(line, s.theme.Muted, true)
			}
			s.jumpRow = visible
			s.jumpCol = pad + 1
			s.jumpWidth = markdown.VisibleWidth(jump)
		} else {
			if i < len(lines) {
				line = lines[i]
			}
			if i < len(lineGroups) {
				group = lineGroups[i]
			}
			// Style transcript text from typed view metadata before appending
			// scrollbar escapes so the glyph carries the row background.
			if line != "" && s.colors && !isTerminalImageRow(line) {
				var vr viewRow
				if i < len(lineViews) {
					vr = lineViews[i]
				}
				line, rowBG = s.styleTranscriptLine(line, vr, group, cols)
			}
			if s.selection.active && !s.selection.history && line != "" && !isTerminalImageRow(line) {
				line = s.highlightSelectionLine(line, start+i)
			}
		}
		// Inline image rows keep the full row: they are neither padded nor
		// truncated for the scrollbar column (D-148).
		if showScroll && !isTerminalImageRow(line) {
			gap := cols - 1 - markdown.VisibleWidth(line)
			if gap > 0 {
				line += strings.Repeat(" ", gap)
			}
			glyph, color := scrollCell(i)
			glyphCode := color
			if rowBG != "" {
				glyphCode = joinSGR(color, rowBG)
			}
			line = markdown.Truncate(line, cols-1) + Paint(glyph, glyphCode, s.colors)
		} else if !isTerminalImageRow(line) && markdown.VisibleWidth(line) > cols {
			line = markdown.Truncate(line, cols)
		}
		outRows = append(outRows, line)
	}
	s.collectVisibleLinks(outRows, lineViews, visible, uiSnap.overlays)
	outRows = append(outRows, pendingLines...)
	outRows = append(outRows, widgetLines...)
	if panelGap > 0 {
		outRows = append(outRows, "")
	}
	for _, line := range panelLines {
		if menuLines == nil {
			line = s.paintCompletionLine(line)
		}
		outRows = append(outRows, line)
	}
	if len(promptBlock) > 0 {
		for i, pl := range promptBlock {
			if markdown.VisibleWidth(pl) > cols {
				pl = markdown.Truncate(pl, cols)
			}
			if promptRules[i] {
				// Prompt panel rules share the editor rule color (REQ-TUI-004).
				outRows = append(outRows, paintRuleRow(Paint(pl, s.ruleCode(), s.colors)))
				if mainPanel && i == len(promptBlock)-1 {
					s.mainPrompt.ruleRow = len(outRows)
				}
				continue
			}
			if promptStyled[i] {
				// Scrollbar rows are already painted (text + track/thumb).
				outRows = append(outRows, pl)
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
	editorTop := 0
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
		outRows = append(outRows, paintRuleRow(Paint(topRule, ruleColor, s.colors)))
		editorTop = len(outRows) + 1
		// Snapshot the rendered editor rows for the click selection gesture:
		// screen cells are resolved against this window until the next frame.
		s.editorTopRow = editorTop
		s.editorRowsRendered = editorHeight
		s.editorWinStartRendered = editorWinStart
		s.editorLinesRendered = append([]string(nil), editorLines...)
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
				case s.initPrompt != nil:
					text = s.styleTrustPromptLine(text, editorColor)
				case s.minillmOffer != nil:
					text = s.styleTrustPromptLine(text, editorColor)
				default:
					text = Paint(text, editorColor, s.colors)
				}
			}
			if s.editorSel.active && !menuOverlay {
				text = s.highlightEditorSelectionLine(text, s.editorWinStartRendered+i)
			}
			outRows = append(outRows, text)
		}
		if !s.regularMode {
			bottomRule := strings.Repeat("─", cols)
			toggleShown := !observing && !editorOverlay
			if toggleShown && s.busy {
				// Keep the working prompt-panel action on the bottom rule.
				bottomRule = promptPanelRuleLine(cols, promptPanelToggleLabel(promptPanelLabelExpand, s.promptPanelToggleHintText()))
			}
			if hint := s.visibleLinksHint(); hint != "" && toggleShown {
				if s.busy {
					top := len(outRows) - editorHeight - 1
					outRows[top] = Paint(promptPanelRuleLine(cols, hint), ruleColor, s.colors)
				} else {
					bottomRule = promptPanelRuleLine(cols, hint)
				}
			}
			outRows = append(outRows, paintRuleRow(Paint(bottomRule, ruleColor, s.colors)))
			if toggleShown {
				s.mainPrompt.ruleRow = len(outRows)
			}
		}
	}
	footerStartRow := len(outRows) + 1
	if observing && sepOffset >= 0 {
		s.subPrompt.ruleRow = footerStartRow + sepOffset
		// The observation separator is a docked rule row: rewrite it in every
		// differential frame so terminal-side residue cannot stick to it.
		ruleRows = append(ruleRows, footerStartRow-1+sepOffset)
	}
	if observing && obsLine2Offset >= 0 && s.subCloseHintWidth > 0 {
		s.subCloseHintRow = footerStartRow + obsLine2Offset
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
		outRows[i] = fitTerminalRow(s.applyBaseBackground(outRows[i], cols), cols)
	}
	if !s.terminalHyperlinks() {
		for i := range outRows {
			outRows[i] = stripLinkMetadata(outRows[i])
		}
	}
	// Inline image placements (D-148): Kitty placements are sent after every
	// text row so no clear or text write intersects them (terminals that store
	// images in the cells they cover erase that part on EL); iTerm2 placements
	// are written inline on their anchor row, since iTerm2 draws upward.
	imageBlocks := frameImageLayout(all, outRows, start, visible)
	kittyBlocks := kittyImageBlocks(imageBlocks)
	// drawKittyImages sends the Kitty placements of this frame.
	drawKittyImages := func(b *strings.Builder) {
		for _, blk := range kittyBlocks {
			if blk.Line == "" {
				continue
			}
			fmt.Fprintf(b, "\x1b[%d;1H%s", blk.Anchor+1, blk.Line)
		}
	}
	// Image rows keep the right scrollbar column intact: paint its cell after
	// the text rows and Kitty placements, outside the image escape itself.
	writeImageScrollbar := func(b *strings.Builder) {
		if !showScroll || len(imageBlocks) == 0 {
			return
		}
		seen := make([]bool, visible)
		for _, blk := range imageBlocks {
			for row := blk.First; row <= blk.Last; row++ {
				if row < 0 || row >= visible || row >= len(seen) || seen[row] {
					continue
				}
				seen[row] = true
				glyph, color := scrollCell(row)
				if glyph == "" {
					continue
				}
				fmt.Fprintf(b, "\x1b[%d;%dH%s", row+1, cols, Paint(glyph, color, s.colors))
			}
		}
	}
	var b strings.Builder
	// Differential line renderer with DEC 2026 synchronized output when the
	// frame size is unchanged; full clear on first frame/resize.
	if s.rawMode && s.lastFrame != nil && s.lastFrameCols == cols && s.lastFrameRows == rows {
		b.WriteString("\x1b[?2026h")
		changed := make([]bool, len(outRows))
		for i, row := range outRows {
			prev := ""
			if i < len(s.lastFrame) {
				prev = s.lastFrame[i]
			}
			forced := false
			for _, rr := range ruleRows {
				if rr == i {
					forced = true
					break
				}
			}
			changed[i] = row != prev || forced
		}
		// A placement is re-sent when the image layout changed or when any row it
		// covers changed; an unchanged frame never re-sends an image.
		redrawImages := !frameImageBlocksEqual(imageBlocks, s.lastImageBlocks)
		for _, blk := range kittyBlocks {
			if frameImageRedraw(blk, changed) {
				redrawImages = true
			}
		}
		if redrawImages && (len(kittyBlocks) > 0 || len(kittyImageBlocks(s.lastImageBlocks)) > 0) {
			// Placements are dropped before the text rows and re-sent after them so
			// no placement survives at a stale position (including when the image
			// scrolled out of the viewport).
			b.WriteString(deleteAllKittyPlacements)
		}
		for i, row := range outRows {
			if !changed[i] {
				continue
			}
			if frameImageSuppressed(imageBlocks, i) {
				// The row is covered by an inline image placement: clear it and let
				// the placement draw over it.
				fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K", i+1)
				continue
			}
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K%s", i+1, row)
		}
		for i := len(outRows); i < len(s.lastFrame); i++ {
			fmt.Fprintf(&b, "\x1b[%d;1H\x1b[2K", i+1)
		}
		if redrawImages {
			drawKittyImages(&b)
		}
		writeImageScrollbar(&b)
		b.WriteString("\x1b[?2026l")
	} else {
		b.WriteString("\x1b[?2026h")
		if s.regularMode {
			b.WriteString(strings.Join(outRows, "\r\n"))
		} else {
			if len(kittyBlocks) > 0 {
				b.WriteString(deleteAllKittyPlacements)
			}
			b.WriteString("\x1b[2J\x1b[H")
			b.WriteString(strings.Join(blankKittyImageRows(outRows, imageBlocks), "\r\n"))
			drawKittyImages(&b)
			writeImageScrollbar(&b)
		}
		b.WriteString("\x1b[?2026l")
	}
	s.lastImageBlocks = imageBlocks
	s.lastFrame = append([]string(nil), outRows...)
	s.lastFrameCols = cols
	s.lastFrameRows = rows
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
		s.editorRowsRendered = 0
		s.editorLinesRendered = nil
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
	s.writeFrame(out, b.String())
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

// limitExitTranscriptLines bounds the exit transcript to maxResourceLines
// lines while keeping the startup banner/version block intact and retaining
// the newest conversation lines.
func limitExitTranscriptLines(lines []string) []string {
	if len(lines) <= maxResourceLines {
		return lines
	}
	header := 0
	for i, l := range lines {
		if isWelcomeVersionLine(l) {
			header = i + 1
			break
		}
	}
	if header <= 0 {
		return lines[len(lines)-maxResourceLines:]
	}
	keep := maxResourceLines - header
	if keep <= 0 {
		return lines[:header]
	}
	tail := lines[len(lines)-keep:]
	out := make([]string, 0, header+keep)
	out = append(out, lines[:header]...)
	if keep > 1 && strings.TrimSpace(tail[0]) != "" {
		out = append(out, "")
		tail = tail[1:]
	}
	out = append(out, tail...)
	return out
}

func (s *session) fullscreenExitOutput(sid string) string {
	mode := s.cfg.FullscreenExitOutput
	if s.terminalHyperlinks() || strings.EqualFold(strings.TrimSpace(mode), "resume-hint") {
		return formatFullscreenExitOutputMode(s.transcript, sid, mode)
	}
	if !s.mirrorBase() {
		return stripLinkMetadata(formatFullscreenExitOutputMode(s.transcript, sid, mode))
	}
	// Links saved before a setting change may carry only a label in the flat
	// mirror. Re-render those elements before removing the internal markers.
	var lines []string
	start := 0
	for i, n := range s.flatElemRowCount {
		el := s.elements[i]
		end := start + n
		if (el.Kind == entryUser || el.Kind == entryAssistant) &&
			(hasLinkCandidate(el.Markdown) || hasLinkCandidate(el.DisplayMarkdown)) {
			for _, row := range s.elementViewRowsAt(el, false, max(1, s.markdownWidth())) {
				lines = append(lines, row.text)
			}
		} else {
			lines = append(lines, s.transcript[start:end]...)
		}
		start = end
	}
	lines = append(lines, s.transcript[start:]...)
	return stripLinkMetadata(formatFullscreenExitOutputMode(lines, sid, mode))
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
// A leading blank line separates the exit transcript (banner) from the shell
// prompt line the command was launched from.
func formatFullscreenExitOutputMode(lines []string, sid, mode string) string {
	var b strings.Builder
	if !strings.EqualFold(strings.TrimSpace(mode), "resume-hint") {
		lines = limitExitTranscriptLines(filterExitTranscriptLines(lines))
		if len(lines) > 0 {
			b.WriteString("\r\n")
		}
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
				// #nosec G304 -- .git file under the repository root discovered from the workdir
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
			// #nosec G304 G703 -- HEAD file under the .git directory resolved from the workdir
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

// noteLiveUsage records the context fill of the current Run from a cumulative
// core.EventUsage value, excluding intervening subagent calls.
func (s *session) noteLiveUsage(u core.Usage) {
	s.refreshBaseContext()
	prev := addUsageForDisplay(s.liveUsage, s.childUsage)
	s.childUsage = core.Usage{}
	s.liveContext = contextFillTokens(prev, u)
	s.lastContext = 0
	s.compactedContext = 0
	s.compactionPending = false
	s.liveUsage = u
}

// noteCompaction resets the context measurement after an automatic compaction
// replaced the history: the previous provider call no longer describes the
// current context, so the footer shows the local estimate until the next
// usage event arrives (REQ-TUI-029).
func (s *session) noteCompaction(ev core.Event) {
	s.liveContext = 0
	s.lastContext = 0
	s.compactedContext = 0
	s.compactionPending = true
	s.compactObserved = true
	s.refreshBaseContext()
	s.compactedContext = s.baseTokens + ev.ContextTokens
}

// contextFillTokens returns the context tokens of a single provider call from
// the previous and current cumulative Run usage: the latest request input
// plus its output (pi-style context fill); total_tokens is the fallback for
// providers that report only the total.
func contextFillTokens(prev, cur core.Usage) int {
	in := cur.InputTokens - prev.InputTokens
	out := cur.OutputTokens - prev.OutputTokens
	if in < 0 {
		in = 0
	}
	if out < 0 {
		out = 0
	}
	if fill := in + out; fill > 0 {
		return fill
	}
	if total := cur.TotalTokens - prev.TotalTokens; total > 0 {
		return total
	}
	return 0
}

// refreshBaseContext caches the prefix until resources, model or tools change.
func (s *session) refreshBaseContext() {
	if s.opts.BaseContextTokens == nil {
		return
	}
	ref := s.effectiveModelRef()
	imageHint := s.inlineImageHint()
	renderHint := s.renderingHint()
	if s.baseReady && s.baseModel == ref && s.baseWeb == s.webToolsEnabled && s.baseImageHint == imageHint && s.baseRenderHint == renderHint {
		return
	}
	s.baseTokens = s.opts.BaseContextTokens(ref, s.webToolsEnabled, imageHint, renderHint)
	s.baseModel, s.baseWeb, s.baseReady, s.baseImageHint, s.baseRenderHint = ref, s.webToolsEnabled, true, imageHint, renderHint
	s.lastContext, s.liveContext, s.compactedContext = 0, 0, 0
}

// contextEstimate prefers the latest call even when smaller than the estimate.
func (s *session) contextEstimate() int {
	s.refreshBaseContext()
	if s.busy && s.liveContext > 0 {
		return s.liveContext
	}
	if s.lastContext > 0 {
		return s.lastContext
	}
	if s.busy && s.compactedContext > 0 {
		return s.compactedContext
	}
	return s.baseTokens + s.historyContextTokens()
}

// historyContextTokens estimates the committed history size in tokens
// (4 characters per token).
func (s *session) historyContextTokens() int {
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
