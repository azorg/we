// File: "run.go"

package cmd

import (
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/localllm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/resources"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/i18n"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/we/version"
)

// runApp implements the one-shot prompt command (we run / we -p).
type runApp struct{}

// Name implements App.
func (runApp) Name() string { return "run" }

// Description implements App.
func (runApp) Description() string { return "run one prompt (with tools) and print the assistant text" }

// Run implements App.
func (runApp) Run(ctx context.Context, streams IO, args []string) int {
	if handled, code := handleHierHelp(streams, "run", args); handled {
		printExtensionManifestHelp(streams.Stdout, args)
		return code
	}
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(io.Discard)
	privGuardOff := bindPrivGuard(ctx, fs)
	var provider, model, baseURL, apiKey, mode, permission, systemPrompt, thinkingFlag string
	var redactionPolicy string
	var appendPrompts stringListFlag
	var sessionDir, modelsPatterns, tuiMode string
	var sessSel sessionSelection
	var resFlags resourceFlags
	var auto, fullAccess, yolo, noMCP, noContextFiles, previewRequest bool
	var approveProject, noApproveProject bool
	var toolkit, excludeTools stringListFlag
	var noTools, noBuiltinTools bool
	var maxTokens, maxSteps int
	var listModels, minillm, minillmFull bool
	var minillmContext int
	fs.StringVar(&provider, "provider", "", "provider name")
	fs.StringVar(&model, "model", "", "model identifier")
	fs.StringVar(&model, "m", "", "alias for --model")
	fs.StringVar(&baseURL, "base-url", "", "provider API base URL override")
	fs.StringVar(&apiKey, "api-key", "", "API key override (prefer --api-key-stdin or env)")
	fs.StringVar(&mode, "mode", "text", "output mode: text, json (JSONL events), rpc (JSONL stdin/stdout)")
	fs.StringVar(&systemPrompt, "system-prompt", "", "system prompt text or file path (overrides default)")
	fs.StringVar(&thinkingFlag, "thinking", "", "thinking level: off, minimal, low, medium, high, xhigh, max")
	fs.Var(&appendPrompts, "append-system-prompt", "append text or file path to the system prompt (repeatable)")
	fs.StringVar(&permission, "permission-mode", "", "permission mode: chat, ask|read-all, accept-edits, full-access|all")
	fs.StringVar(&redactionPolicy, "redaction-policy", "", "redaction policy for this run: ask, mask, send (overrides config)")
	fs.BoolVar(&auto, "auto", false, "allow all tools (same as --permission-mode full-access)")
	fs.BoolVar(&fullAccess, "full-access", false, "skip tool approvals for this run (same as --permission-mode full-access)")
	fs.BoolVar(&yolo, "yolo", false, "alias for --full-access")
	sessSel.bind(fs)
	resFlags.bind(fs)
	fs.StringVar(&sessionDir, "session-dir", "", "session storage directory (default ~/.we/sessions)")
	fs.StringVar(&modelsPatterns, "models", "", "comma-separated model patterns for /model and Ctrl+P cycling")
	fs.StringVar(&tuiMode, "tui-mode", "", "TUI mode: fullscreen or regular (validated for compatibility)")
	fs.BoolVar(&noMCP, "no-mcp", false, "do not start configured MCP servers")
	fs.BoolVar(&noContextFiles, "no-context-files", false, "do not load AGENTS.md/CLAUDE.md context files")
	fs.BoolVar(&noContextFiles, "nc", false, "alias for --no-context-files")
	fs.BoolVar(&previewRequest, "preview-request", false, "print the masked provider request and exit without sending")
	fs.Var(&toolkit, "t", "tool allowlist or +name/-name adjustments (repeatable/comma list)")
	fs.Var(&toolkit, "tools", "tool allowlist or +name/-name adjustments (repeatable/comma list)")
	fs.Var(&excludeTools, "xt", "exclude tools by name/glob (repeatable/comma list)")
	fs.Var(&excludeTools, "exclude-tools", "exclude tools by name/glob (repeatable/comma list)")
	fs.BoolVar(&noTools, "nt", false, "disable all tools")
	fs.BoolVar(&noTools, "no-tools", false, "disable all tools")
	fs.BoolVar(&noBuiltinTools, "nbt", false, "disable built-in tools (MCP tools remain)")
	fs.BoolVar(&noBuiltinTools, "no-builtin-tools", false, "disable built-in tools (MCP tools remain)")
	fs.BoolVar(&listModels, "list-models", false, "list configured models matching optional search text and exit")
	fs.BoolVar(&approveProject, "approve", false, "trust project resources for this run only (no trust store write)")
	fs.BoolVar(&approveProject, "a", false, "alias for --approve")
	fs.BoolVar(&noApproveProject, "no-approve", false, "do not trust project resources for this run only")
	fs.BoolVar(&noApproveProject, "na", false, "alias for --no-approve")
	fs.IntVar(&maxTokens, "max-tokens", 0, "maximum response tokens per model call (0: config/default)")
	fs.IntVar(&maxSteps, "max-steps", 0, "maximum tool/model steps (0: config/default)")
	fs.BoolVar(&minillm, "minillm", false, "use the runtime we/minillm pseudo-model (requires we-minillm)")
	fs.BoolVar(&minillmFull, "minillm-full", false, "with --minillm: use the full prompt profile (AGENTS.md, skills, tools) instead of the compact one")
	fs.IntVar(&minillmContext, "minillm-context", 0, "with --minillm: context window in tokens (default 16384)")
	cleanArgs, extFlagVals, ferr := extractExtensionFlags(fs, args, false)
	if ferr != nil {
		outWritef(streams.Stderr, "we run: %v (try --help)\n", ferr)
		return 2
	}
	if err := fs.Parse(cleanArgs); err != nil {
		outWritef(streams.Stderr, "we run: %v (try --help)\n", err)
		return 2
	}
	prompt := strings.Join(fs.Args(), " ")
	if minillm && (strings.TrimSpace(provider) != "" || strings.TrimSpace(model) != "") {
		outWriteln(streams.Stderr, "we run: cannot combine --minillm with --provider/--model")
		return 2
	}
	if (minillmFull || minillmContext != 0) && !minillm {
		outWriteln(streams.Stderr, "we run: --minillm-full and --minillm-context require --minillm")
		return 2
	}
	if minillmContext != 0 && (minillmContext < 512 || minillmContext > 32768) {
		outWriteln(streams.Stderr, "we run: --minillm-context must be an integer in 512..32768")
		return 2
	}
	if mode != "text" && mode != "json" && mode != "rpc" {
		outWritef(streams.Stderr, "we run: unsupported --mode %q (supported: text, json, rpc)\n", mode)
		return 2
	}
	if approveProject && noApproveProject {
		outWriteln(streams.Stderr, "we run: --approve and --no-approve cannot be combined")
		return 2
	}
	if !sessSel.validate("we run", streams) {
		return 2
	}
	if !resFlags.validate("we run", streams) {
		return 2
	}
	restoreProcessFlags := resFlags.applyProcessFlags()
	defer restoreProcessFlags()
	if tuiMode != "" && tuiMode != "fullscreen" && tuiMode != "regular" {
		outWritef(streams.Stderr, "we run: invalid --tui-mode %q (fullscreen|regular)\n", tuiMode)
		return 2
	}
	redactionPolicy = strings.ToLower(strings.TrimSpace(redactionPolicy))
	if redactionPolicy != "" && redactionPolicy != string(redact.PolicyAsk) &&
		redactionPolicy != string(redact.PolicyMask) && redactionPolicy != string(redact.PolicySend) {
		outWritef(streams.Stderr, "we run: invalid --redaction-policy %q (ask|mask|send)\n", redactionPolicy)
		return 2
	}
	modelPatterns := config.ParseModelPatterns(modelsPatterns)
	workDir, err := os.Getwd()
	if err != nil {
		outWritef(streams.Stderr, "we run: determine working directory: %v\n", err)
		return 1
	}
	workDir, err = perm.CanonicalWorkspace(workDir)
	if err != nil {
		outWritef(streams.Stderr, "we run: resolve working directory: %v\n", err)
		return 1
	}
	trustedProject, err := resolveProjectTrust(workDir, approveProject, noApproveProject)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 2
	}
	cfg, err := config.LoadWorkspace("", workDir, trustedProject)
	if err != nil {
		return printConfigError(streams, "we run", err)
	}
	restoreOffline := applyConfigOffline(cfg)
	defer restoreOffline()
	logger, restoreLog, err := startCommandLog(ctx, cfg, streams, resFlags.logFlags, nil)
	if err != nil {
		outWritef(streams.Stderr, "we: logging: %v\n", err)
		return 2
	}
	defer restoreLog()
	agentDir := cfg.EffectiveAgentDir()
	cmdRes := resources.Resolve(resources.Options{
		Config:      cfg,
		WorkDir:     workDir,
		Trusted:     trustedProject,
		SkillPaths:  []string(resFlags.skillPaths),
		NoSkills:    resFlags.noSkills,
		PromptPaths: []string(resFlags.promptPaths),
		NoPrompts:   resFlags.noPrompts,
		ThemePaths:  []string(resFlags.themePaths),
		NoThemes:    resFlags.noThemes,
	})
	printWarnings(streams, "we run", cmdRes.Warnings)
	if strings.TrimSpace(modelsPatterns) == "" {
		modelPatterns = cfg.EffectiveModelPatterns()
	}

	extTimeout := extensionTimeoutFromConfig(cfg)
	host := newExtHost(workDir, trustedProject, extTimeout, nil)
	if !noTools && !sessSel.noSession && !previewRequest {
		host.enableSessionTimers()
	}
	if !noTools {
		for _, w := range applyManifestProvidersToConfig(&cfg, workDir, trustedProject, resFlags.extensionPaths, resFlags.noExtensions) {
			outWritef(streams.Stderr, "we run: %s\n", w)
		}
	}
	rt := localllm.NewRuntime(agentDir)
	if minillmContext > 0 {
		rt.SetContext(minillmContext)
	}
	if minillm {
		if previewRequest {
			if !rt.Available() {
				outWritef(streams.Stderr, "we run: we/minillm is not available: %v\n", errors.New("need the we-minillm executable and the model weights; run we-minillm download"))
				return 2
			}
			rt.Register(&cfg)
		} else {
			if _, err := rt.Ensure(); err != nil {
				outWritef(streams.Stderr, "we run: we/minillm is not available: %v\n", err)
				return 2
			}
			defer rt.Close()
			rt.Register(&cfg)
			outWritef(streams.Stderr, "we run: using runtime model %s\n", localllm.RuntimeRef)
		}
	} else {
		note, stopLocalLLM := localllm.ApplyFallback(&cfg, agentDir, !previewRequest)
		defer stopLocalLLM()
		if note != "" {
			outWritef(streams.Stderr, "we run: %s\n", note)
		}
	}

	if permission == "" {
		permission = cfg.PermissionMode
	}
	parsedMode, modeErr := perm.ParseMode(permission)
	if modeErr != nil {
		outWritef(streams.Stderr, "we run: invalid --permission-mode %q (chat|ask|read-all|accept-edits|full-access|all)\n", permission)
		return 2
	}
	permMode := core.PermissionMode(parsedMode)
	if auto || fullAccess || yolo {
		permMode = core.PermissionFullAccess
	}
	ctx = startPrivGuard(ctx, *privGuardOff, streams, "we run")
	managed, ok := loadManagedPolicy(streams, "we run")
	if !ok {
		return 1
	}
	if managed != nil {
		if capped := managed.CapMode(string(permMode)); capped != string(permMode) {
			outWritef(streams.Stderr, "we run: managed policy caps permission-mode to %s\n", capped)
			permMode = core.PermissionMode(capped)
		}
	}
	systemText, err := loadPromptFlag(systemPrompt)
	if err != nil {
		outWritef(streams.Stderr, "we run: system-prompt: %v\n", err)
		return 1
	}
	appendText, err := joinAppendPrompts(appendPrompts)
	if err != nil {
		outWritef(streams.Stderr, "we run: append-system-prompt: %v\n", err)
		return 1
	}
	redaction, err := redact.NewChecked(redactionOptionsForWorkspace(cfg, workDir))
	if err != nil {
		outWritef(streams.Stderr, "we run: redaction configuration: %v\n", err)
		return 1
	}
	if redactionPolicy != "" {
		redaction.SetPolicy(redact.Policy(redactionPolicy))
		if redactionPolicy == string(redact.PolicySend) {
			outWriteln(streams.Stderr, "we run: warning: redaction policy send for this run (candidates are sent to the provider unmasked)")
		}
	}
	redApprover := newCLIRedactionApprover(streams)
	permSvc, err := perm.NewService(agentDir, workDir)
	if err != nil {
		outWritef(streams.Stderr, "we run: permissions: %v\n", err)
		return 1
	}
	auditRec, auditErr := audit.Open(auditDirFor(agentDir))
	if auditErr != nil {
		outWritef(streams.Stderr, "we run: audit: %v\n", auditErr)
	} else {
		defer func() { _ = auditRec.Close() }()
	}
	if permMode == core.PermissionFullAccess {
		outWriteln(streams.Stderr, "we run: warning: full-access granted (tool approvals bypassed; priv-guard is independent)")
	}
	roles := loadAgentRolesWithTrust(workDir, trustedProject)
	noContext := noContextFiles || !trustedProject
	subagents := makeSubagentRunner(cfg, workDir, permMode, permSvc, redaction, redApprover, roles, noContext, trustedProject, logger, auditRec, host.recoverySource())
	registry := tools.NewBuiltins()
	mcpCleanup := func() {}
	if !noMCP && !noTools {
		var mcpWarnings []string
		mcpCleanup, mcpWarnings, err = registerMCPToolsWithOptions(registry, workDir, trustedProject, resFlags.noExtensions)
		if err != nil {
			outWritef(streams.Stderr, "we run: mcp config: %v\n", err)
			return 1
		}
		for _, w := range mcpWarnings {
			outWritef(streams.Stderr, "we run: %s\n", w)
		}
	}
	defer mcpCleanup()
	host.redaction = redaction
	host.subagents = subagents
	host.roles = roles
	host.mode = permMode
	host.perms = permSvc
	host.logger = logger
	host.audit = auditRec
	var sess *session.Session
	// Expose a stable snapshot during a run; persist the completed result only
	// after closing timer admission. RPC updates history independently.
	host.session = func() *session.Session { return sess }
	extRes := &extLoadResult{cleanup: func() {}, flags: map[string]*extFlagDecl{}, host: host, dispatch: func(context.Context, string, any) {}}
	if !noTools {
		extRes, err = registerExtensionToolsFullHost(registry, workDir, trustedProject, resFlags.extensionPaths, resFlags.noExtensions, extTimeout, host)
		if err != nil {
			outWritef(streams.Stderr, "we run: extensions: %v\n", err)
			return 1
		}
		defer extRes.cleanup()
		for _, w := range extRes.warnings {
			outWritef(streams.Stderr, "we run: %s\n", w)
		}
		for _, w := range host.applyProvidersToConfig(&cfg) {
			outWritef(streams.Stderr, "we run: %s\n", w)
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
	if code, ok := validateExtensionFlagConflicts(extRes, fs, "we run", streams); !ok {
		return code
	}
	if code, ok := applyExtensionFlags(ctx, extRes, fs, extFlagVals, "we run", streams); !ok {
		return code
	}
	// Session lifecycle and resource discovery events are emitted once the
	// extension hosts are attached.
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
	if listModels {
		entries := config.FilterModels(cfg.ListModels(), strings.Join(fs.Args(), " "))
		entries = filterModelsByProvider(entries, provider)
		entries = config.FilterModelsByPatterns(entries, modelPatterns)
		printModelEntries(streams.Stdout, entries)
		return 0
	}
	if mode != "rpc" && strings.TrimSpace(prompt) == "" {
		prompt = readPromptStdin(streams)
	}
	if mode != "rpc" && strings.TrimSpace(prompt) != "" {
		if out, ok, cerr := executeExtensionCommand(ctx, extRes.commands, prompt); ok {
			if cerr != nil {
				outWritef(streams.Stderr, "we run: %v\n", cerr)
				return 1
			}
			if mode == "json" {
				jsonOut := newJSONEventWriter(streams.Stdout)
				jsonOut.emit("message", map[string]any{"role": "assistant", "text": out})
				jsonOut.emit("done", map[string]any{"text": out})
			} else {
				outWriteln(streams.Stdout, out)
			}
			emit("session_shutdown", map[string]any{"reason": "command"})
			return 0
		}
	}
	if mode != "rpc" {
		if expanded, ok := resources.ExpandCommand(prompt, cmdRes.Skills, cmdRes.Prompts, cfg.EnableSkillCommands); ok {
			prompt = expanded
		}
	}
	if mode != "rpc" && strings.TrimSpace(prompt) == "" {
		outWriteln(streams.Stderr, "we run: missing prompt (usage: we run [flags] <prompt...>)")
		return 2
	}
	var ref string
	if minillm {
		ref = localllm.RuntimeRef
	} else {
		ref, err = resolveRunRef(cfg, provider, model)
		if err != nil {
			outWritef(streams.Stderr, "we run: %v\n", err)
			return 2
		}
	}
	resolved, err := cfg.Resolve(ref)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		if len(cfg.ListModels()) == 0 {
			outWriteln(streams.Stderr, "we run: hint: no providers or models configured; run `we models` or `we tui`")
		}
		return 2
	}
	compactMinillm := minillmCompactProfile(resolved.Ref, minillmFull)
	if !minillm && (strings.TrimSpace(model) != "" || strings.TrimSpace(provider) != "") {
		_ = config.RecordLastModel(agentDir, resolved.Ref)
	}
	if baseURL != "" {
		resolved.BaseURL = baseURL
	}
	thinking := resolved.Thinking
	if thinking == "" {
		thinking = cfg.EffectiveDefaultThinkingLevel(resolved.Provider, resolved.Model)
	}
	if thinkingFlag != "" {
		norm := llm.NormalizeThinking(thinkingFlag)
		if norm == "" {
			outWritef(streams.Stderr, "we run: invalid --thinking %q (off|minimal|low|medium|high|xhigh|max)\n", thinkingFlag)
			return 2
		}
		thinking = norm
	}
	thinking = clampThinking(cfg, resolved, thinking)
	host.modelRef = resolved.Ref
	if maxTokens <= 0 {
		maxTokens = cfg.MaxTokens
		if resolved.MaxTokens > 0 {
			maxTokens = resolved.MaxTokens
		}
	}
	if maxSteps <= 0 {
		maxSteps = cfg.MaxSteps
	}
	sessionDir = resolveSessionDir(sessionDir, cfg)
	key := apiKey
	if !previewRequest {
		if key == "" {
			resolvedKey, err := config.ResolveAPIKey(resolved, agentDir)
			if err != nil {
				outWritef(streams.Stderr, "we run: resolve credentials: %v\n", err)
				return 1
			}
			key = resolvedKey
		}
		if key == "" && llm.APIRequiresKey(resolved.API) {
			envHint := resolved.APIKeyEnv
			if envHint == "" {
				envHint = "the provider API key env"
			}
			outWritef(streams.Stderr, "we run: missing API key for %s (set %s, pass --api-key, or run we auth set)\n", resolved.Ref, envHint)
			outWritef(streams.Stderr, "we run: hint: no provider credential is configured; run `we models` (CLI), `we tui`, or `we auth set --provider %s --api-key-stdin`\n", resolved.Provider)
			return 2
		}
	}
	emit("model_select", map[string]any{"model": resolved.Ref, "provider": resolved.Provider, "thinking": thinking})
	emit("thinking_level_select", map[string]any{"thinking": thinking, "model": resolved.Ref})

	var attachments []llm.ContentBlock
	if mode != "rpc" {
		expanded, att, err := expandAtInput(prompt, workDir)
		if err != nil {
			outWritef(streams.Stderr, "we run: %v\n", err)
			return 1
		}
		prompt = expanded
		attachments = att
	}

	store := session.NewFileStore(sessionDir)
	var history []llm.Message
	if !sessSel.noSession {
		sess, err = resolveSessionSelection(ctx, store, workDir, resolved.Ref, sessSel)
		if err != nil {
			outWritef(streams.Stderr, "we run: %v\n", err)
			return 1
		}
		if sess == nil {
			sess = &session.Session{Header: session.Header{Cwd: workDir, Model: resolved.Ref}}
			if sessSel.sessionID != "" {
				sess.Header.ID = sessSel.sessionID
			} else if sessSel.session != "" && !strings.ContainsRune(sessSel.session, os.PathSeparator) {
				sess.Header.ID = sessSel.session
			}
			if sess.Header.ID == "" {
				sess.Header.ID = session.NewID()
			}
		}
		if strings.TrimSpace(sessSel.name) != "" {
			sess.Header.Name = strings.TrimSpace(sessSel.name)
		}
		history = sess.Messages
		if sess.WebToolsEnabled() && len(splitToolSpecs(toolkit)) == 0 {
			toolkit = append(toolkit, "+web_search,+web_fetch")
		}
	}
	sessionID := ""
	if sess != nil {
		sessionID = sess.Header.ID
	}
	sigCtx, stop := signal.NotifyContext(ctx, os.Interrupt, syscall.SIGTERM)
	defer stop()
	defer host.watchTimerShutdown(sigCtx)()
	// Explicit session selection can load a session from a different workspace.
	// Do not grant its timers authority over this workspace's host capabilities.
	timerSessionAllowed := sigCtx.Err() == nil && sess != nil && sess.Header.Cwd == workDir
	if timerSessionAllowed {
		host.setTimerSession(sessionID)
	}
	emit("session_start", map[string]any{
		"session_id": sessionID, "workdir": workDir, "model": resolved.Ref,
		"no_session": sessSel.noSession, "resumed": sessSel.resume || sessSel.continueLatest,
		"forked": sessSel.fork != "", "name": func() string {
			if sess != nil {
				return sess.Header.Name
			}
			return ""
		}(),
	})
	if sessSel.fork != "" {
		emit("session_tree", map[string]any{"session_id": sessionID, "source": sessSel.fork, "kind": "fork"})
	}
	defer func() {
		host.stopSessionTimers()
		emit("session_shutdown", map[string]any{"session_id": sessionID, "reason": "run"})
	}()
	toolSelection, err := effectiveToolSelection(cfg, toolkit)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 2
	}
	registry, err = filterToolRegistry(registry, builtinToolNames(), toolSelection, excludeTools, noTools, noBuiltinTools)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 2
	}
	if noTools {
		subagents = nil
	}
	skills := resources.SkillCatalog(cmdRes.Skills)
	if compactMinillm {
		registry = tools.NewRegistry()
		subagents = nil
		noContext = true
		skills = nil
	}
	printVerboseStartup(streams, "we run", resolved.Ref, workDir, len(registry.SortedNames()))
	logger.Debug("run start", "model", resolved.Ref, "workdir", workDir, "mode", string(permMode), "tools", len(registry.SortedNames()), "offline", offlineMode())
	if previewRequest {
		req, err := core.PreviewRequestContext(ctx, core.Options{
			RequestAppenders:           extRes.appenders,
			ContextWindow:              resolved.ContextWindow,
			CompactionEnabled:          cfg.Compaction.Enabled,
			CompactionReserveTokens:    cfg.Compaction.ReserveTokens,
			CompactionKeepRecentTokens: cfg.Compaction.KeepRecentTokens,

			WorkDir:            workDir,
			Model:              resolved.Model,
			Provider:           resolved.Provider,
			ModelName:          resolved.ModelConfig.Name,
			MaxTokens:          maxTokens,
			Mode:               permMode,
			Registry:           registry,
			History:            history,
			Redaction:          redaction,
			SystemPrompt:       systemText,
			AppendSystemPrompt: appendText,
			Skills:             skills,
			Subagents:          subagents,
			NoContextFiles:     noContext,
			CompactSelfHelp:    compactMinillm,
			Thinking:           thinking,
			Attachments:        attachments,
			ModelInput:         resolved.ModelConfig.Input,
		}, prompt)
		if err != nil {
			outWritef(streams.Stderr, "we run: preview: %v\n", err)
			return 1
		}
		data, err := json.MarshalIndent(req, "", "  ")
		if err != nil {
			outWritef(streams.Stderr, "we run: preview: %v\n", err)
			return 1
		}
		outWriteln(streams.Stdout, string(data))
		return 0
	}
	client, err := newProviderClient(cfg, llm.ProviderSpec{
		API:         resolved.API,
		BaseURL:     resolved.BaseURL,
		APIKey:      key,
		Headers:     resolved.Headers,
		Proxy:       resolved.Proxy,
		TLSInsecure: resolved.TLSInsecure,
		Timeout:     llmTimeoutFromConfig(cfg),
	}, resolved.Model)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 2
	}
	sigCtx, err = withWebTransport(sigCtx, cfg)
	if err != nil {
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 2
	}
	extensionEvent := func(name string, payload map[string]any) {
		extDispatch(sigCtx, name, payload)
	}
	sigCtx = core.WithHeadlessProviderResume(sigCtx)
	if mode == "rpc" {
		var rpcHistory []llm.Message
		if sess != nil {
			rpcHistory = sess.Messages
		}
		rs := &rpcSession{
			extHost:   host,
			appenders: extRes.appenders,
			filters:   extRes.filters,
			ctx:       sigCtx, streams: streams, model: resolved.Model, modelRef: resolved.Ref,
			provider: resolved.Provider, modelName: resolved.ModelConfig.Name,
			workDir: workDir, maxTokens: maxTokens, maxSteps: maxSteps, mode: permMode,
			client: client, registry: registry, permissions: permSvc,
			redaction: redaction, subagents: subagents, sess: sess, store: store,
			noSession: sessSel.noSession, noContext: noContext, compactSelfHelp: compactMinillm, systemPrompt: systemText,
			appendSystem: appendText, pricing: pricingFromModel(resolved.ModelConfig), thinking: thinking, history: rpcHistory, audit: auditRec,
			toolLimits: toolLimitsFromConfig(cfg), disableToolHomeExpansion: !cfg.Tools.ExpandHome, maxSessionTokens: cfg.Limits.SessionMaxTokens,
			maxSessionCost: cfg.Limits.SessionMaxCost, maxSessionDuration: sessionMaxDurationFromConfig(cfg), managed: managed, extDispatch: extDispatch, maxParallelSubagents: cfg.Limits.ParallelSubagents,
			compactionEnabled: cfg.Compaction.Enabled, contextWindow: resolved.ContextWindow,
			compactionReserveTokens: cfg.Compaction.ReserveTokens, compactionKeepRecentTokens: cfg.Compaction.KeepRecentTokens,
			autoContinueAtUsageLimit: cfg.AutoContinueAtUsageLimit,
			providerResume:           providerResumePolicy(cfg),
			recoveryProposals:        host.recoverySource(),
			skills:                   cmdRes.Skills, prompts: cmdRes.Prompts,
			enableSkillCommands: cfg.EnableSkillCommands,
			skillCatalog:        skills,
		}
		return rs.run()
	}
	jsonSessionID := ""
	if sess != nil {
		jsonSessionID = sess.Header.ID
	}
	var jsonOut *jsonEventWriter
	var textEventMu sync.Mutex
	onEvent := func(ev core.Event) {
		switch ev.Type {
		case core.EventToolStart:
			logToolStart(logger, "tool start", registry, ev)
		case core.EventToolEnd:
			logToolEnd(logger, "tool end", ev)
		}
		if jsonOut != nil {
			jsonOut.event(ev)
			return
		}
		textEventMu.Lock()
		defer textEventMu.Unlock()
		switch {
		case ev.Type == core.EventToolStart && ev.AgentID == "":
			outWritef(streams.Stderr, "[tool] %s\n", ev.Tool)
		case ev.Type == core.EventRetry && ev.RetryPhase == core.ProviderResumePhase:
			status := i18n.T(i18n.Resolve(cfg.UI.Lang), "provider_retry.cli", time.Duration(ev.DelayMs)*time.Millisecond)
			if ev.AgentID != "" {
				status = "[" + ev.AgentID + "] " + status
			}
			outWriteln(streams.Stderr, status)
		}
	}
	if mode == "json" {
		jsonOut = newJSONEventWriter(streams.Stdout)
		jsonOut.emit("header", map[string]any{
			"version":   version.BuildInfo(),
			"model":     resolved.Ref,
			"cwd":       workDir,
			"sessionId": jsonSessionID,
		})
		jsonOut.emit("message", map[string]any{"role": "user", "text": prompt})
	}
	res, err := core.Run(sigCtx, core.Options{
		WorkDir:                    workDir,
		Model:                      resolved.Model,
		Provider:                   resolved.Provider,
		ModelName:                  resolved.ModelConfig.Name,
		MaxTokens:                  maxTokens,
		MaxSteps:                   maxSteps,
		Mode:                       permMode,
		Registry:                   registry,
		Client:                     client,
		History:                    history,
		Permissions:                permSvc,
		Redaction:                  redaction,
		RedactionApprover:          redApprover,
		RedactionPolicyUpdate:      redactionPolicyUpdate(workDir),
		SystemPrompt:               systemText,
		AppendSystemPrompt:         appendText,
		Skills:                     skills,
		Subagents:                  subagents,
		SubagentEvents:             onEvent,
		NoContextFiles:             noContext,
		CompactSelfHelp:            compactMinillm,
		Pricing:                    pricingFromModel(resolved.ModelConfig),
		Thinking:                   thinking,
		OnEvent:                    onEvent,
		RequestAppenders:           extRes.appenders,
		ToolFilters:                extRes.filters,
		ExtensionEvent:             extensionEvent,
		Attachments:                attachments,
		ModelInput:                 resolved.ModelConfig.Input,
		Audit:                      auditRec,
		AuditActor:                 "main",
		SessionID:                  jsonSessionID,
		ManagedPolicy:              managed,
		ToolLimits:                 toolLimitsFromConfig(cfg),
		DisableToolHomeExpansion:   !cfg.Tools.ExpandHome,
		SessionMaxTokens:           cfg.Limits.SessionMaxTokens,
		SessionMaxCost:             cfg.Limits.SessionMaxCost,
		SessionMaxDuration:         sessionMaxDurationFromConfig(cfg),
		MaxParallelSubagents:       cfg.Limits.ParallelSubagents,
		CompactionEnabled:          cfg.Compaction.Enabled,
		ContextWindow:              resolved.ContextWindow,
		CompactionReserveTokens:    cfg.Compaction.ReserveTokens,
		CompactionKeepRecentTokens: cfg.Compaction.KeepRecentTokens,
		AutoContinueAtUsageLimit:   cfg.AutoContinueAtUsageLimit,
		ProviderResume:             providerResumePolicy(cfg),
		RecoveryProposals:          host.recoverySource(),
	}, prompt)
	// Pause timer/task admission while the completed session snapshot is
	// updated: an admitted callback may still be using the old snapshot.
	// The host is re-armed below for the post-run presentation event.
	host.pauseSessionTimers()
	if err != nil {
		logger.Debug("run error", "model", resolved.Ref)
		if !sessSel.noSession && sess != nil && len(res.Messages) > 0 {
			sess.Header.Cwd = workDir
			sess.Header.Model = resolved.Ref
			sess.Messages = res.Messages
			if res.Outcome.Reason != "" {
				_ = sess.SetRunOutcome(res.Outcome)
			}
			if saveErr := store.Save(ctx, sess); saveErr != nil {
				outWritef(streams.Stderr, "we run: save session: %v\n", saveErr)
			}
		}
		if jsonOut != nil {
			if strings.TrimSpace(res.Text) != "" {
				jsonOut.emit("message", map[string]any{"role": "assistant", "text": res.Text, "partial": true})
			}
			jsonOut.emit("error", map[string]any{"source": "run", "message": err.Error(), "outcome": res.Outcome})
		} else if strings.TrimSpace(res.Text) != "" {
			// Keep the streamed partial answer visible before the error (TD-009).
			outWriteln(streams.Stdout, res.Text)
		}
		outWritef(streams.Stderr, "we run: %v\n", err)
		return 1
	}
	logger.Debug("run finish", "model", resolved.Ref, "input_tokens", res.Usage.InputTokens, "output_tokens", res.Usage.OutputTokens, "duration_ms", res.Usage.DurationMs)
	if !sessSel.noSession && sess != nil {
		sess.Header.Cwd = workDir
		sess.Header.Model = resolved.Ref
		sess.Messages = res.Messages
		if res.Outcome.Reason != "" {
			_ = sess.SetRunOutcome(res.Outcome)
		}
		if err := store.Save(ctx, sess); err != nil {
			if jsonOut != nil {
				jsonOut.emit("error", map[string]any{"source": "session", "message": err.Error()})
			}
			outWritef(streams.Stderr, "we run: save session: %v\n", err)
			return 1
		}
		emit("session_info_changed", map[string]any{
			"session_id": sess.Header.ID, "name": sess.Header.Name,
			"cwd": sess.Header.Cwd, "model": sess.Header.Model,
		})
	}
	if jsonOut != nil {
		jsonOut.emit("message", map[string]any{"role": "assistant", "text": res.Text})
		jsonOut.emit("usage", usageJSON(res.Usage))
		jsonOut.emit("done", map[string]any{"text": res.Text, "outcome": res.Outcome})
		return 0
	}
	// Re-arm the timer/task scope for the presentation event so subscribed
	// extensions (for example local voice playback) can start work on it.
	if timerSessionAllowed && sigCtx.Err() == nil {
		host.setTimerSession(sessionID)
	}
	display := host.renderAssistantMarkdown(sigCtx, res.Text)
	rendered := renderCLIAnswer(streams.Stdout, display, cfg.Markdown.Mermaid)
	line := rendered + "\n"
	n, writeErr := io.WriteString(streams.Stdout, line)
	if writeErr == nil && n == len(line) && sigCtx.Err() == nil && res.Outcome.Reason == core.FinishCompleted && strings.TrimSpace(res.Text) != "" {
		extensionEvent(ext.ResponsePresentedHook, map[string]any{"session_id": sessionID, "turn_id": rand.Text(), "text": res.Text, "display_text": display, "reason": string(res.Outcome.Reason), "frontend": "cli"})
		waitForExtensionPresentation(sigCtx, host, cliPresentationWait)
	}
	return 0
}

// resolveRunRef builds a provider/model[:thinking] reference from CLI flags
// and configuration defaults.
func resolveRunRef(cfg config.Config, provider, model string) (string, error) {
	provider = strings.TrimSpace(provider)
	model = strings.TrimSpace(model)
	defaultProvider := strings.TrimSpace(cfg.DefaultProvider)
	if defaultProvider == "" {
		if p, _, _, err := config.ParseModelRef(cfg.DefaultModel); err == nil {
			defaultProvider = p
		} else if p, _, _, err := config.ParseModelRef(cfg.DefaultRef); err == nil {
			defaultProvider = p
		} else if r, err := cfg.Resolve(""); err == nil {
			defaultProvider = r.Provider
		}
	}
	if model != "" && strings.Contains(model, "/") {
		return model, nil
	}
	if provider != "" && model != "" {
		return provider + "/" + model, nil
	}
	if model != "" {
		if defaultProvider == "" {
			return "", errors.New("cannot determine provider for --model " + model)
		}
		return defaultProvider + "/" + model, nil
	}
	if provider != "" {
		if p, m, _, err := config.ParseModelRef(cfg.DefaultModel); err == nil && p == provider {
			return p + "/" + m, nil
		}
		if p, m, _, err := config.ParseModelRef(cfg.DefaultRef); err == nil && p == provider {
			return p + "/" + m, nil
		}
		if p, ok := cfg.Providers[provider]; ok && len(p.Models) == 1 {
			for id := range p.Models {
				return provider + "/" + id, nil
			}
		}
		return "", fmt.Errorf("provider %q selected without --model", provider)
	}
	if ref, err := cfg.DefaultModelRef(); err == nil {
		return ref, nil
	}
	if strings.TrimSpace(cfg.DefaultModel) != "" {
		return cfg.DefaultModel, nil
	}
	return "", errors.New("no model configured (set default-model, pass --model, or run `we models` / `we tui`)")
}

// EOF: "run.go"
