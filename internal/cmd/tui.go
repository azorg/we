// File: "tui.go"

package cmd

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"sync"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/localllm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/internal/tui"
	"github.com/azorg/we/pkg/redact"
)

// tuiApp implements the `we tui` (and no-args on a TTY) interactive UI.
type tuiApp struct {
	displayWorkDir string
}

// Name implements App.
func (tuiApp) Name() string { return "tui" }

// Description implements App.
func (tuiApp) Description() string { return "start the interactive terminal UI" }

// Run implements App.
func (a tuiApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "tui", args); handled {
		printExtensionManifestHelp(streams.Stdout, args)
		return code
	}
	fs := flag.NewFlagSet("tui", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	privGuardOff := bindPrivGuard(ctx, fs)
	var modelRef, permission, sessionDir, systemPrompt, tuiMode, thinkingFlag, modelsPatterns string
	var appendPrompts stringListFlag
	var sessSel sessionSelection
	var resFlags resourceFlags
	var noMCP, noContextFiles, noTools, noBuiltinTools bool
	var approveProject, noApproveProject, fullAccess, yolo, auto, minillm, minillmFull bool
	var minillmContext int
	var toolkit, excludeTools stringListFlag
	fs.StringVar(&modelRef, "model", "", "model reference provider/model[:thinking]")
	fs.StringVar(&permission, "permission-mode", "", "permission mode: chat, ask|read-all, accept-edits, full-access|all")
	fs.BoolVar(&fullAccess, "full-access", false, "skip tool approvals for this TUI run (same as --permission-mode full-access)")
	fs.BoolVar(&yolo, "yolo", false, "alias for --full-access")
	fs.BoolVar(&auto, "auto", false, "alias for --full-access")
	fs.StringVar(&tuiMode, "tui-mode", "", "TUI mode: fullscreen (default) or regular (native scrollback)")
	fs.StringVar(&thinkingFlag, "thinking", "", "initial thinking level: off, minimal, low, medium, high, xhigh, max")
	fs.StringVar(&modelsPatterns, "models", "", "comma-separated model patterns for /model and Ctrl+P cycling")
	fs.BoolVar(&noMCP, "no-mcp", false, "do not start configured MCP servers")
	fs.BoolVar(&noContextFiles, "no-context-files", false, "do not load AGENTS.md/CLAUDE.md context files")
	fs.BoolVar(&noContextFiles, "nc", false, "alias for --no-context-files")
	fs.StringVar(&systemPrompt, "system-prompt", "", "system prompt text or file path (overrides default)")
	fs.Var(&appendPrompts, "append-system-prompt", "append text or file path to the system prompt (repeatable)")
	fs.StringVar(&sessionDir, "session-dir", "", "session storage directory (default: config session-dir or ~/.we/sessions)")
	sessSel.bind(fs)
	resFlags.bind(fs)
	fs.Var(&toolkit, "t", "tool allowlist or +name/-name adjustments (repeatable/comma list)")
	fs.Var(&toolkit, "tools", "tool allowlist or +name/-name adjustments (repeatable/comma list)")
	fs.Var(&excludeTools, "xt", "exclude tools by name/glob (repeatable/comma list)")
	fs.Var(&excludeTools, "exclude-tools", "exclude tools by name/glob (repeatable/comma list)")
	fs.BoolVar(&noTools, "nt", false, "disable all tools")
	fs.BoolVar(&noTools, "no-tools", false, "disable all tools")
	fs.BoolVar(&noBuiltinTools, "nbt", false, "disable built-in tools (MCP tools remain)")
	fs.BoolVar(&noBuiltinTools, "no-builtin-tools", false, "disable built-in tools (MCP tools remain)")
	fs.BoolVar(&approveProject, "approve", false, "trust project resources for this TUI run only (no trust store write)")
	fs.BoolVar(&approveProject, "a", false, "alias for --approve")
	fs.BoolVar(&noApproveProject, "no-approve", false, "do not trust project resources for this TUI run only")
	fs.BoolVar(&noApproveProject, "na", false, "alias for --no-approve")
	fs.BoolVar(&minillm, "minillm", false, "use the runtime we/minillm pseudo-model (requires we-minillm)")
	fs.BoolVar(&minillmFull, "minillm-full", false, "with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one")
	fs.IntVar(&minillmContext, "minillm-context", 0, "with --minillm: context window in tokens (default 16384)")
	cleanArgs, extFlagVals, ferr := extractExtensionFlags(fs, args, true)
	if ferr != nil {
		outWritef(streams.Stderr, "we tui: %v\n", ferr)
		return 2
	}
	if err := parseInterspersed(fs, cleanArgs); err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 2
	}
	if args := fs.Args(); len(args) > 0 {
		// The exit hint prints "we tui --resume <id>"; accept a single session
		// id after --resume as a direct resume instead of opening the picker.
		if len(args) == 1 && sessSel.resume && sessSel.session == "" && sessSel.sessionID == "" && sessSel.fork == "" && !sessSel.continueLatest && !sessSel.noSession {
			id := strings.TrimSpace(args[0])
			if id == "" {
				outWriteln(streams.Stderr, "we tui: --resume requires a session id")
				return 2
			}
			sessSel.session = id
			sessSel.resume = false
		} else {
			outWritef(streams.Stderr, "we tui: unexpected argument %q\n", args[0])
			return 2
		}
	}
	if approveProject && noApproveProject {
		outWriteln(streams.Stderr, "we tui: --approve and --no-approve cannot be combined")
		return 2
	}
	if minillm && strings.TrimSpace(modelRef) != "" {
		outWriteln(streams.Stderr, "we tui: cannot combine --minillm with --model")
		return 2
	}
	if (minillmFull || minillmContext != 0) && !minillm {
		outWriteln(streams.Stderr, "we tui: --minillm-full and --minillm-context require --minillm")
		return 2
	}
	if minillmContext != 0 && (minillmContext < 512 || minillmContext > 32768) {
		outWriteln(streams.Stderr, "we tui: --minillm-context must be an integer in 512..32768")
		return 2
	}
	if !sessSel.validate("we tui", streams) {
		return 2
	}
	if !resFlags.validate("we tui", streams) {
		return 2
	}
	restoreProcessFlags := resFlags.applyProcessFlags()
	defer restoreProcessFlags()
	modelPatterns := config.ParseModelPatterns(modelsPatterns)
	workDir, err := os.Getwd()
	if err != nil {
		outWritef(streams.Stderr, "we tui: determine working directory: %v\n", err)
		return 1
	}
	displayWorkDir := a.displayWorkDir
	if displayWorkDir == "" {
		displayWorkDir = workDir
	}
	workDir, err = perm.CanonicalWorkspace(workDir)
	if err != nil {
		outWritef(streams.Stderr, "we tui: resolve working directory: %v\n", err)
		return 1
	}
	trustedProject, err := resolveProjectTrust(workDir, approveProject, noApproveProject)
	if err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 2
	}
	cfg, err := config.LoadWorkspace("", workDir, trustedProject)
	if err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 1
	}
	restoreOffline := applyConfigOffline(cfg)
	defer restoreOffline()
	agentDir := cfg.EffectiveAgentDir()
	var skillCatalogMu sync.RWMutex
	var skillCatalog []core.SkillCatalogEntry
	if strings.TrimSpace(modelsPatterns) == "" {
		modelPatterns = cfg.EffectiveModelPatterns()
	}
	extTimeout := extensionTimeoutFromConfig(cfg)
	uiHost := tui.NewUIHost()
	logger, restoreLog, err := startCommandLog(ctx, cfg, streams, resFlags.logFlags, uiHost)
	if err != nil {
		outWritef(streams.Stderr, "we: logging: %v\n", err)
		return 2
	}
	defer restoreLog()
	host := newExtHost(workDir, trustedProject, extTimeout, uiHost)
	if !noTools {
		host.enableSessionTimers()
		defer host.watchTimerShutdown(ctx)()
	}
	if !noTools {
		for _, w := range applyManifestProvidersToConfig(&cfg, workDir, trustedProject, resFlags.extensionPaths, resFlags.noExtensions) {
			outWritef(streams.Stderr, "we tui: %s\n", w)
		}
	}
	rt := localllm.NewRuntime(agentDir)
	defer rt.Close()
	minillmOffer := false
	if minillm {
		if minillmContext > 0 {
			rt.SetContext(minillmContext)
		}
		if _, err := rt.Ensure(); err != nil {
			outWritef(streams.Stderr, "we tui: we/minillm is not available: %v\n", err)
			return 2
		}
	} else {
		note, stopLocalLLM := localllm.ApplyFallback(&cfg, agentDir, true)
		defer stopLocalLLM()
		if note != "" {
			outWritef(streams.Stderr, "we tui: %s\n", note)
		} else if len(cfg.ListModels()) == 0 && localllm.MinillmNeedsDownload(agentDir) {
			minillmOffer = true
		}
	}
	rt.Register(&cfg)
	if minillm {
		modelRef = localllm.RuntimeRef
	}
	controller := &minillmController{rt: rt, workDir: workDir, trustedProject: trustedProject}
	if minillm {
		controller.SetOptions(minillmContext, minillmFull)
	}
	if thinkingFlag != "" && llm.NormalizeThinking(thinkingFlag) == "" {
		outWritef(streams.Stderr, "we tui: invalid --thinking %q (off|minimal|low|medium|high|xhigh|max)\n", thinkingFlag)
		return 2
	}
	if tuiMode == "" {
		tuiMode = cfg.TuiMode
		if tuiMode == "" {
			tuiMode = "fullscreen"
		}
	}
	tuiMode = strings.ToLower(strings.TrimSpace(tuiMode))
	if tuiMode != "fullscreen" && tuiMode != "regular" {
		outWritef(streams.Stderr, "we tui: invalid --tui-mode %q (fullscreen|regular)\n", tuiMode)
		return 2
	}
	if permission == "" {
		permission = cfg.PermissionMode
	}
	mode := core.PermissionChat
	parsedMode, modeErr := perm.ParseMode(permission)
	if modeErr != nil {
		outWritef(streams.Stderr, "we tui: invalid --permission-mode %q (chat|ask|read-all|accept-edits|full-access|all)\n", permission)
		return 2
	}
	mode = core.PermissionMode(parsedMode)
	if fullAccess || yolo || auto {
		mode = core.PermissionFullAccess
		outWriteln(streams.Stderr, "we tui: warning: full-access granted (tool approvals bypassed; priv-guard is independent)")
	}
	ctx = startPrivGuard(ctx, *privGuardOff, streams, "we tui")
	managed, ok := loadManagedPolicy(streams, "we tui")
	if !ok {
		return 1
	}
	if managed != nil {
		if capped := managed.CapMode(string(mode)); capped != string(mode) {
			outWritef(streams.Stderr, "we tui: managed policy caps permission-mode to %s\n", capped)
			mode = core.PermissionMode(capped)
		}
	}
	permSvc, err := perm.NewService(agentDir, workDir)
	if err != nil {
		outWritef(streams.Stderr, "we tui: permissions: %v\n", err)
		return 1
	}
	systemText, err := loadPromptFlag(systemPrompt)
	if err != nil {
		outWritef(streams.Stderr, "we tui: system-prompt: %v\n", err)
		return 1
	}
	appendText, err := joinAppendPrompts(appendPrompts)
	if err != nil {
		outWritef(streams.Stderr, "we tui: append-system-prompt: %v\n", err)
		return 1
	}
	roles := loadAgentRolesWithTrust(workDir, trustedProject)
	noContext := noContextFiles || !trustedProject
	engine, err := redact.NewChecked(redactionOptionsForWorkspace(cfg, workDir))
	if err != nil {
		outWritef(streams.Stderr, "we tui: redaction configuration: %v\n", err)
		return 1
	}
	auditRec, auditErr := audit.Open(auditDirFor(agentDir))
	if auditErr != nil {
		outWritef(streams.Stderr, "we tui: audit: %v\n", auditErr)
	} else {
		defer func() { _ = auditRec.Close() }()
	}
	fullRegistry := tools.NewBuiltins()
	registry := fullRegistry
	if !noMCP && !noTools {
		cleanup, warnings, err := registerMCPToolsWithOptions(registry, workDir, trustedProject, resFlags.noExtensions)
		if err != nil {
			outWritef(streams.Stderr, "we tui: mcp config: %v\n", err)
			return 1
		}
		defer cleanup()
		for _, w := range warnings {
			outWritef(streams.Stderr, "we tui: %s\n", w)
		}
	}
	// Recovery is restart-only, including the common retry veto. Take a
	// process snapshot before workspace changes and per-prompt config reads.
	resumeConfig, resumeVeto := cfg.ProviderAutoResume, cfg.Retry.Enabled
	withStartupResume := func(c config.Config) config.Config {
		c.ProviderAutoResume = resumeConfig
		c.Retry.Enabled = resumeVeto
		return c
	}
	newSubagents := func(runMode core.PermissionMode, redApprover core.RedactionApprover) core.SubagentRunner {
		if noTools {
			return nil
		}
		return makeSubagentRunner(withStartupResume(cfg), workDir, runMode, permSvc, engine, redApprover, roles, noContext, trustedProject, logger, auditRec, host.recoverySource())
	}
	host.redaction = engine
	host.subagents = newSubagents(mode, nil)
	host.roles = roles
	host.mode = mode
	host.perms = permSvc
	host.logger = logger
	host.audit = auditRec
	var sessionMu sync.RWMutex
	var currentHistory []llm.Message
	var currentSessionID string
	var sessionWorkDir = workDir
	var sessionModelRef = modelRef
	var sessionStateMu sync.RWMutex
	var sessionStateBridge extensionSessionState
	host.sessionState = func() extensionSessionState {
		sessionStateMu.RLock()
		defer sessionStateMu.RUnlock()
		return sessionStateBridge
	}
	var modelStateMu sync.RWMutex
	var modelStateBridge extensionModelState
	host.modelState = func() extensionModelState {
		modelStateMu.RLock()
		defer modelStateMu.RUnlock()
		return modelStateBridge
	}
	host.session = func() *session.Session {
		sessionMu.RLock()
		h := append([]llm.Message(nil), currentHistory...)
		id, cwd, ref := currentSessionID, sessionWorkDir, sessionModelRef
		sessionMu.RUnlock()
		if id == "" && len(h) == 0 {
			return nil
		}
		return &session.Session{Header: session.Header{ID: id, Cwd: cwd, Model: ref}, Messages: h}
	}
	publishSession := func(id, cwd string, history []llm.Message) {
		// Close admission and drain old effects before rebinding the host sinks.
		host.setTimerSession("")
		sessionMu.Lock()
		currentSessionID, sessionWorkDir = id, cwd
		currentHistory = append([]llm.Message(nil), history...)
		sessionMu.Unlock()
		// Sessions loaded from a different workspace do not have an equivalent
		// host workspace binding until an explicit workspace transition.
		if cwd == host.workspace {
			host.setTimerSession(id)
		}
	}
	extRes := &extLoadResult{cleanup: func() {}, flags: map[string]*extFlagDecl{}, host: host, dispatch: func(context.Context, string, any) {}}
	if !noTools {
		extRes, err = registerExtensionToolsFullHost(registry, workDir, trustedProject, resFlags.extensionPaths, resFlags.noExtensions, extTimeout, host)
		if err != nil {
			outWritef(streams.Stderr, "we tui: extensions: %v\n", err)
			return 1
		}
		defer extRes.cleanup()
		for _, w := range extRes.warnings {
			outWritef(streams.Stderr, "we tui: %s\n", w)
		}
		for _, w := range host.applyProvidersToConfig(&cfg) {
			outWritef(streams.Stderr, "we tui: %s\n", w)
		}
		registerIndexTool(registry, extRes.indexRegistry)
	}
	extDispatch := extRes.dispatch
	if extDispatch == nil {
		extDispatch = func(context.Context, string, any) {}
	}
	emit := func(name string, payload map[string]any) {
		extDispatch(ctx, name, payload)
	}
	changeWorkDir := func(dir string, trusted bool) error {
		canonical, err := perm.CanonicalWorkspace(dir)
		if err != nil {
			return err
		}
		newCfg, err := config.LoadWorkspace("", canonical, trusted)
		if err != nil {
			return err
		}
		host.setTimerSession("")
		_ = host.applyProvidersToConfig(&newCfg)
		if permSvc != nil {
			if err := permSvc.SetWorkspace(canonical); err != nil {
				return err
			}
		}
		workDir = canonical
		trustedProject = trusted
		controller.workDir = canonical
		controller.trustedProject = trusted
		cfg = newCfg
		noContext = noContextFiles || !trusted
		roles = loadAgentRolesWithTrust(canonical, trusted)
		if engine != nil {
			engine.SetOptions(redactionOptionsForWorkspace(cfg, canonical))
		}
		host.workspace = canonical
		host.trusted = trusted
		host.roles = roles
		host.perms = permSvc
		host.subagents = newSubagents(mode, nil)
		emit("project_trust", map[string]any{"workdir": canonical, "trusted": trusted})
		emit("resources_discover", map[string]any{
			"workdir": canonical, "trusted": trusted,
			"tools": len(registry.Names()), "offline": offlineMode(),
		})
		return nil
	}
	if code, ok := validateExtensionFlagConflicts(extRes, fs, "we tui", streams); !ok {
		return code
	}
	if code, ok := applyExtensionFlags(ctx, extRes, fs, extFlagVals, "we tui", streams); !ok {
		return code
	}
	emit("project_trust", map[string]any{"workdir": workDir, "trusted": trustedProject})
	emit("resources_discover", map[string]any{
		"workdir": workDir, "trusted": trustedProject,
		"tools": len(registry.Names()), "offline": offlineMode(),
	})
	if sessSel.fork != "" {
		emit("session_before_fork", map[string]any{"source": sessSel.fork, "workdir": workDir})
	}
	if sessSel.resume || sessSel.continueLatest || sessSel.session != "" || sessSel.sessionID != "" {
		emit("session_before_switch", map[string]any{
			"resume": sessSel.resume, "continue": sessSel.continueLatest,
			"session": sessSel.session, "session_id": sessSel.sessionID, "workdir": workDir,
		})
	}
	defer func() {
		host.stopSessionTimers()
		sessionMu.RLock()
		id := currentSessionID
		sessionMu.RUnlock()
		emit("session_shutdown", map[string]any{"session_id": id, "reason": "tui"})
	}()

	explicitModel := strings.TrimSpace(modelRef) != ""
	if modelRef == "" {
		modelRef = cfg.DefaultModel
	}
	if strings.TrimSpace(modelRef) != "" || len(cfg.ListModels()) > 0 {
		resolvedModel, err := cfg.Resolve(modelRef)
		if err != nil {
			outWritef(streams.Stderr, "we tui: %v\n", err)
			return 2
		}
		modelRef = resolvedModel.Ref
		if explicitModel {
			if prov, _, _, perr := config.ParseModelRef(modelRef); perr != nil || !cfg.IsRuntimeProvider(prov) {
				_ = config.RecordLastModel(agentDir, modelRef)
			}
		}
	}
	host.setModelRef(modelRef)
	sessionModelRef = modelRef
	initialThinking := llm.NormalizeThinking(thinkingFlag)
	if initialThinking == "" {
		if p, m, th, perr := config.ParseModelRef(modelRef); perr == nil {
			if th != "" {
				initialThinking = th
			} else {
				initialThinking = cfg.EffectiveDefaultThinkingLevel(p, m)
			}
		}
	}
	if strings.TrimSpace(modelRef) != "" {
		emit("model_select", map[string]any{"model": modelRef, "thinking": initialThinking})
	}
	emit("thinking_level_select", map[string]any{"thinking": initialThinking, "model": modelRef})
	lastModelRef := modelRef
	lastThinking := initialThinking

	toolSelection, err := effectiveToolSelection(cfg, toolkit)
	if err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 2
	}
	registry, err = filterToolRegistry(fullRegistry, builtinToolNames(), toolSelection, excludeTools, noTools, noBuiltinTools)
	if err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 2
	}
	webRegistry := withOptionalWebTools(registry, fullRegistry, toolSelection, excludeTools, noTools, noBuiltinTools)
	printVerboseStartup(streams, "we tui", modelRef, workDir, len(registry.SortedNames()))
	previewer := func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, ref string) (string, error) {
		curCfg, err := config.LoadWorkspace("", workDir, trustedProject)
		if err != nil {
			return "", err
		}
		_ = host.applyProvidersToConfig(&curCfg)
		rt.Register(&curCfg)
		ctx, err = withWebTransport(ctx, curCfg)
		if err != nil {
			return "", err
		}
		activeRegistry := registry
		if tools.WebToolsEnabled(ctx) {
			activeRegistry = webRegistry
		}
		resolved, err := curCfg.Resolve(ref)
		if err != nil {
			return "", err
		}
		maxTokens := curCfg.MaxTokens
		if resolved.MaxTokens > 0 {
			maxTokens = resolved.MaxTokens
		}
		skillCatalogMu.RLock()
		catalog := append([]core.SkillCatalogEntry(nil), skillCatalog...)
		skillCatalogMu.RUnlock()
		compactPreview := minillmCompactProfile(resolved.Ref, controller.Full())
		noContextPreview := noContext
		if compactPreview {
			activeRegistry = tools.NewRegistry()
			catalog = nil
			noContextPreview = true
		}
		req, err := core.PreviewRequestContext(ctx, core.Options{
			RequestAppenders:           extRes.appenders,
			ContextWindow:              resolved.ContextWindow,
			CompactionEnabled:          curCfg.Compaction.Enabled,
			CompactionReserveTokens:    curCfg.Compaction.ReserveTokens,
			CompactionKeepRecentTokens: curCfg.Compaction.KeepRecentTokens,

			WorkDir:            workDir,
			Model:              resolved.Model,
			Provider:           resolved.Provider,
			ModelName:          resolved.ModelConfig.Name,
			MaxTokens:          maxTokens,
			Mode:               core.PermissionChat,
			Registry:           activeRegistry,
			History:            history,
			Redaction:          engine,
			SystemPrompt:       systemText,
			AppendSystemPrompt: appendText,
			RenderHint:         tui.RenderHintFrom(ctx),
			InlineImageHint:    tui.InlineImageHintFrom(ctx),
			Skills:             catalog,
			Subagents:          newSubagents(core.PermissionChat, nil),
			NoContextFiles:     noContextPreview,
			CompactSelfHelp:    compactPreview,
			Thinking:           clampThinking(curCfg, resolved, resolved.Thinking),
			Attachments:        attachments,
			ModelInput:         resolved.ModelConfig.Input,
		}, prompt)
		if err != nil {
			return "", err
		}
		data, err := json.MarshalIndent(req, "", "  ")
		if err != nil {
			return "", err
		}
		return string(data), nil
	}
	summarizer := func(ctx context.Context, ref, prompt string) (string, error) {
		curCfg, err := config.LoadWorkspace("", workDir, trustedProject)
		if err != nil {
			return "", err
		}
		_ = host.applyProvidersToConfig(&curCfg)
		rt.Register(&curCfg)
		if isRuntimeMinillmRef(ref) {
			if _, err := rt.Ensure(); err != nil {
				return "", err
			}
			rt.Register(&curCfg)
		}
		resolved, err := curCfg.Resolve(ref)
		if err != nil {
			return "", err
		}
		key, err := config.ResolveAPIKey(resolved, curCfg.EffectiveAgentDir())
		if err != nil {
			return "", err
		}
		if key == "" && llm.APIRequiresKey(resolved.API) {
			return "", fmt.Errorf("missing API key for %s (set %s or run /models to configure provider/model)", resolved.Ref, resolved.APIKeyEnv)
		}
		client, err := newProviderClient(curCfg, llm.ProviderSpec{
			API:         resolved.API,
			BaseURL:     resolved.BaseURL,
			APIKey:      key,
			Headers:     resolved.Headers,
			Proxy:       resolved.Proxy,
			TLSInsecure: resolved.TLSInsecure,
			Timeout:     llmTimeoutFromConfig(curCfg),
		}, resolved.Model)
		if err != nil {
			return "", err
		}
		resp, err := client.Messages(ctx, llm.Request{
			Model:     resolved.Model,
			MaxTokens: llm.DefaultMaxTokens,
			Messages:  []llm.Message{{Role: "user", Content: engine.Mask(prompt)}},
		})
		if err != nil {
			return "", err
		}
		return engine.Mask(resp.Text()), nil
	}
	queueCtrl := &tuiAgentQueue{}
	executor := func(ctx context.Context, prompt string, attachments []llm.ContentBlock, history []llm.Message, runMode core.PermissionMode, ref string, approver core.Approver, onEvent func(core.Event)) (core.Result, error) {
		curCfg, err := config.LoadWorkspace("", workDir, trustedProject)
		if err != nil {
			return core.Result{}, err
		}
		_ = host.applyProvidersToConfig(&curCfg)
		rt.Register(&curCfg)
		if isRuntimeMinillmRef(ref) {
			if _, err := rt.Ensure(); err != nil {
				return core.Result{}, err
			}
			rt.Register(&curCfg)
		}
		ctx, err = withWebTransport(ctx, curCfg)
		if err != nil {
			return core.Result{}, err
		}
		// The TUI session carries a mutable web-tools switch (TD-014, D-158):
		// the registry then evaluates /web on|off on every model step of this
		// run, so a toggle during Working applies to the current Run.
		activeRegistry := registry
		if sw := tools.WebToolsSwitchFrom(ctx); sw != nil {
			activeRegistry = withDynamicWebTools(webRegistry, sw)
		} else if tools.WebToolsEnabled(ctx) {
			activeRegistry = webRegistry
		}
		resolved, err := curCfg.Resolve(ref)
		if err != nil {
			return core.Result{}, err
		}
		key, err := config.ResolveAPIKey(resolved, curCfg.EffectiveAgentDir())
		if err != nil {
			return core.Result{}, err
		}
		if key == "" && llm.APIRequiresKey(resolved.API) {
			return core.Result{}, fmt.Errorf("missing API key for %s (set %s or run /models to configure provider/model)", resolved.Ref, resolved.APIKeyEnv)
		}
		cfg = curCfg
		host.setModelRef(resolved.Ref)
		sessionMu.Lock()
		sessionModelRef = resolved.Ref
		currentHistory = append([]llm.Message(nil), history...)
		sessionMu.Unlock()
		client, err := newProviderClient(withStartupResume(cfg), llm.ProviderSpec{
			API:         resolved.API,
			BaseURL:     resolved.BaseURL,
			APIKey:      key,
			Headers:     resolved.Headers,
			Proxy:       resolved.Proxy,
			TLSInsecure: resolved.TLSInsecure,
			Timeout:     llmTimeoutFromConfig(cfg),
		}, resolved.Model)
		if err != nil {
			return core.Result{}, err
		}
		maxTokens := cfg.MaxTokens
		if resolved.MaxTokens > 0 {
			maxTokens = resolved.MaxTokens
		}
		if resolved.Ref != lastModelRef {
			lastModelRef = resolved.Ref
			extDispatch(ctx, "model_select", map[string]any{"model": resolved.Ref, "provider": resolved.Provider})
		}
		effectiveThinking := clampThinking(curCfg, resolved, resolved.Thinking)
		if effectiveThinking != lastThinking {
			lastThinking = effectiveThinking
			extDispatch(ctx, "thinking_level_select", map[string]any{"thinking": effectiveThinking, "model": resolved.Ref})
		}
		// A /thinking change during Working is read at each model step and
		// clamped by the resolved model capabilities (like /web on|off).
		ctx = withLiveThinking(ctx, curCfg, resolved)
		logger.Debug("tui request", "model", resolved.Ref, "mode", string(runMode), "history", len(history), "attachments", len(attachments))
		wrappedEvent := func(ev core.Event) {
			switch ev.Type {
			case core.EventToolStart:
				logToolStart(logger, "tool start", activeRegistry, ev)
			case core.EventToolEnd:
				logToolEnd(logger, "tool end", ev)
			}
			if onEvent != nil {
				onEvent(ev)
			}
		}
		subagentEvent := func(ev core.Event) {
			if onEvent != nil {
				onEvent(ev)
			}
		}
		extensionEvent := func(name string, payload map[string]any) {
			extDispatch(ctx, name, payload)
		}
		var redApprover core.RedactionApprover
		if ra, ok := approver.(core.RedactionApprover); ok {
			redApprover = ra
		}
		runSubagents := newSubagents(runMode, redApprover)
		skillCatalogMu.RLock()
		catalog := append([]core.SkillCatalogEntry(nil), skillCatalog...)
		skillCatalogMu.RUnlock()
		compactRun := minillmCompactProfile(resolved.Ref, controller.Full())
		noContextRun := noContext
		if compactRun {
			activeRegistry = tools.NewRegistry()
			catalog = nil
			runSubagents = nil
			noContextRun = true
		}
		agent, agentErr := core.NewAgent(core.Options{
			WorkDir:                    workDir,
			Model:                      resolved.Model,
			Provider:                   resolved.Provider,
			ModelName:                  resolved.ModelConfig.Name,
			MaxTokens:                  maxTokens,
			MaxSteps:                   cfg.MaxSteps,
			Mode:                       runMode,
			Registry:                   activeRegistry,
			Client:                     client,
			History:                    history,
			Permissions:                permSvc,
			Approver:                   approver,
			Redaction:                  engine,
			RedactionPolicyUpdate:      redactionPolicyUpdate(workDir),
			SystemPrompt:               systemText,
			AppendSystemPrompt:         appendText,
			RenderHint:                 tui.RenderHintFrom(ctx),
			InlineImageHint:            tui.InlineImageHintFrom(ctx),
			Skills:                     catalog,
			Subagents:                  runSubagents,
			RedactionApprover:          redApprover,
			SubagentEvents:             subagentEvent,
			NoContextFiles:             noContextRun,
			CompactSelfHelp:            compactRun,
			Pricing:                    pricingFromModel(resolved.ModelConfig),
			Thinking:                   effectiveThinking,
			OnEvent:                    wrappedEvent,
			RequestAppenders:           extRes.appenders,
			ToolFilters:                extRes.filters,
			ExtensionEvent:             extensionEvent,
			Attachments:                attachments,
			ModelInput:                 resolved.ModelConfig.Input,
			Audit:                      auditRec,
			AuditActor:                 "main",
			ManagedPolicy:              managed,
			ToolLimits:                 toolLimitsFromConfig(cfg),
			DisableToolHomeExpansion:   !cfg.Tools.ExpandHome,
			SessionMaxTokens:           cfg.Limits.SessionMaxTokens,
			SessionMaxCost:             cfg.Limits.SessionMaxCost,
			SessionMaxDuration:         sessionMaxDurationFromConfig(cfg),
			MaxParallelSubagents:       cfg.Limits.ParallelSubagents,
			CompactionEnabled:          curCfg.Compaction.Enabled,
			ContextWindow:              resolved.ContextWindow,
			CompactionReserveTokens:    curCfg.Compaction.ReserveTokens,
			CompactionKeepRecentTokens: curCfg.Compaction.KeepRecentTokens,
			AutoContinueAtUsageLimit:   curCfg.AutoContinueAtUsageLimit,
			ProviderResume:             providerResumePolicy(withStartupResume(curCfg)),
			RecoveryProposals:          host.recoverySource(),
		})
		if agentErr != nil {
			return core.Result{}, agentErr
		}
		queueCtrl.attach(agent)
		defer queueCtrl.detach(agent)
		res, runErr := agent.Run(ctx, prompt, attachments)
		if runErr == nil {
			sessionMu.Lock()
			currentHistory = append([]llm.Message(nil), res.Messages...)
			sid := currentSessionID
			sessionMu.Unlock()
			extDispatch(ctx, "session_info_changed", map[string]any{
				"session_id": sid, "cwd": workDir, "model": resolved.Ref,
			})
		}
		return res, runErr
	}
	sessionDir = resolveSessionDir(sessionDir, cfg)
	var store *session.FileStore
	var initialSess *session.Session
	pendingSessionID := ""
	if !sessSel.noSession {
		store = session.NewFileStore(sessionDir)
		if sessSel.fork != "" || sessSel.continueLatest || sessSel.session != "" || sessSel.sessionID != "" {
			initialSess, err = resolveSessionSelection(ctx, store, workDir, modelRef, sessSel)
			if err != nil {
				outWritef(streams.Stderr, "we tui: %v\n", err)
				return 1
			}
			if initialSess != nil && strings.TrimSpace(sessSel.name) != "" {
				initialSess.Header.Name = strings.TrimSpace(sessSel.name)
			}
		}
		if initialSess == nil {
			pendingSessionID = session.NewID()
		}
	} else {
		// An ephemeral session still owns a live extension scope; only persistence is disabled.
		pendingSessionID = session.NewID()
	}
	if initialSess != nil {
		publishSession(initialSess.Header.ID, initialSess.Header.Cwd, initialSess.Messages)
	} else if pendingSessionID != "" {
		publishSession(pendingSessionID, workDir, nil)
	}
	emit("session_start", map[string]any{
		"session_id": currentSessionID, "workdir": workDir, "model": modelRef,
		"no_session": sessSel.noSession, "resumed": sessSel.resume || sessSel.continueLatest,
		"forked": sessSel.fork != "", "name": func() string {
			if initialSess != nil {
				return initialSess.Header.Name
			}
			return ""
		}(),
	})
	if sessSel.fork != "" {
		emit("session_tree", map[string]any{"session_id": currentSessionID, "source": sessSel.fork, "kind": "fork"})
	}
	var mcpResources []string
	if !noMCP && !noTools {
		mcpResources = mcpResourceSummary(workDir, trustedProject)
	}
	skillPaths := append([]string(nil), resFlags.skillPaths...)
	promptPaths := append([]string(nil), resFlags.promptPaths...)
	themePaths := append([]string(nil), resFlags.themePaths...)
	err = tui.New().Run(ctx, tui.Options{
		Streams:        tui.Streams{Stdin: streams.Stdin, Stdout: streams.Stdout, Stderr: streams.Stderr},
		WorkDir:        workDir,
		DisplayWorkDir: displayWorkDir,
		Config:         cfg,
		Permissions:    permSvc,
		ManagedPolicy:  managed,
		Redaction:      engine,
		ModelRef:       modelRef,
		TuiMode:        tuiMode,
		Thinking:       initialThinking,
		Mode:           mode,
		Executor:       executor,
		Minillm:        controller,
		MinillmOffer:   minillmOffer,
		ChangeWorkDir:  changeWorkDir,
		Queue:          queueCtrl,
		Previewer:      previewer,
		Summarizer:     summarizer,
		BaseContextTokens: func(ref string, webEnabled bool, imageHint, renderHint string) int {
			active := registry
			if webEnabled {
				active = webRegistry
			}
			if isRuntimeMinillmRef(ref) {
				if _, err := rt.Ensure(); err == nil {
					rt.Register(&cfg)
				}
			}
			resolved, _ := cfg.Resolve(ref)
			skillCatalogMu.RLock()
			catalog := append([]core.SkillCatalogEntry(nil), skillCatalog...)
			skillCatalogMu.RUnlock()
			noContextBase := noContext
			compactBase := minillmCompactProfile(resolved.Ref, controller.Full())
			subagentsBase := newSubagents(core.PermissionChat, nil)
			if compactBase {
				active = tools.NewRegistry()
				catalog = nil
				subagentsBase = nil
				noContextBase = true
			}
			return core.BaseContextTokens(core.Options{
				WorkDir: workDir, Registry: active, Redaction: engine,
				Model: resolved.Model, Provider: resolved.Provider, ModelName: resolved.ModelConfig.Name,
				SystemPrompt: systemText, AppendSystemPrompt: appendText, NoContextFiles: noContextBase,
				CompactSelfHelp: compactBase,
				InlineImageHint: imageHint, RenderHint: renderHint,
				Skills: catalog, Subagents: subagentsBase,
			})
		},

		RequestAppenders:   extRes.appenders,
		ExtensionSettings:  extensionSettings,
		ExtensionChoices:   extensionSettingsChoices,
		ExtensionNames:     extensionManagementNames,
		ExtensionShortcuts: extRes.shortcuts,
		VoiceReadShortcut:  extRes.voiceReadShortcut,
		ExtensionCommands: func() []tui.ExtensionCommand {
			out := make([]tui.ExtensionCommand, 0, len(extRes.commands))
			for _, c := range extRes.commands {
				out = append(out, tui.ExtensionCommand{Name: c.Name, Description: c.Description, Subcommands: c.Subcommands, Complete: c.Complete, Run: c.Run})
			}
			return out
		}(),
		UIHost: uiHost,
		ExtensionEvent: func(name string, payload map[string]any) {
			extDispatch(ctx, name, payload)
		},
		ExtensionSessionScope: publishSession,
		ExtensionSessionState: func(st tui.SessionState) {
			sessionStateMu.Lock()
			sessionStateBridge = st
			sessionStateMu.Unlock()
		},
		ExtensionModelState: func(st tui.ModelState) {
			modelStateMu.Lock()
			modelStateBridge = st
			modelStateMu.Unlock()
		},
		SessionStore:   store,
		InitialSession: initialSess,
		NewSessionID:   pendingSessionID,
		SessionName:    sessSel.name,
		Resume:         sessSel.resume,
		ModelsPatterns: modelPatterns,
		ExtensionPaths: []string(resFlags.extensionPaths),
		NoExtensions:   resFlags.noExtensions,
		SkillPaths:     skillPaths,
		NoSkills:       resFlags.noSkills,
		PromptPaths:    promptPaths,
		NoPrompts:      resFlags.noPrompts,
		ThemePaths:     themePaths,
		NoThemes:       resFlags.noThemes,
		InitialTheme:   resFlags.useTheme,
		SkillsChanged: func(entries []core.SkillCatalogEntry) {
			skillCatalogMu.Lock()
			skillCatalog = append([]core.SkillCatalogEntry(nil), entries...)
			skillCatalogMu.Unlock()
		},
		NoMCP:          noMCP,
		NoTools:        noTools,
		NoContextFiles: noContextFiles,
		MCPResources:   mcpResources,
		AppletOperation: func(command, op string, args []string) (string, error) {
			return runAppletOperation(ctx, command, op, args)
		},
		IndexOperation: func(args []string) (string, error) {
			return runTUIIndexOperation(ctx, args)
		},
		ProjectTrusted: func() *bool {
			if approveProject || noApproveProject {
				v := trustedProject
				return &v
			}
			return nil
		}(),
	})
	if err != nil {
		outWritef(streams.Stderr, "we tui: %v\n", err)
		return 1
	}
	return 0
}

// maybeStart starts the TUI for `we` with no arguments only when both
// stdin and stdout are terminals; otherwise returns false so help is shown.
func (a tuiApp) maybeStart(ctx context.Context, streams IO, args []string) (bool, int) {
	in, ok1 := streams.Stdin.(*os.File)
	out, ok2 := streams.Stdout.(*os.File)
	if !ok1 || !ok2 || !tui.IsTerminal(in) || !tui.IsTerminal(out) {
		return false, 0
	}
	return true, a.Run(ctx, streams, args)
}

// EOF: "tui.go"
