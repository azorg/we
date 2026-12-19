// File: "tui.go"

package tui

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"os"
	"strings"
	"unicode/utf8"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
	"github.com/azorg/we/version"
)

type session struct {
	opts        Options
	out         io.Writer
	transcript  []string
	history     []llm.Message
	mode        core.PermissionMode
	modelRef    string
	cfg         config.Config
	permissions *perm.Service
	redaction   *redact.Engine
	exited      bool
	rawReader   *bufio.Reader
	lineReader  *bufio.Reader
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
		opts.Redaction = redact.New(redact.Options{
			Enabled:   opts.Config.Redaction.Enabled,
			Entities:  opts.Config.Redaction.Entities,
			Allowlist: opts.Config.Redaction.Allowlist,
			Tags:      opts.Config.Redaction.Tags,
		})
	}
	s := &session{
		opts:        opts,
		out:         opts.Streams.Stdout,
		mode:        opts.Mode,
		modelRef:    opts.ModelRef,
		cfg:         opts.Config,
		permissions: opts.Permissions,
		redaction:   opts.Redaction,
	}
	inFile, inOK := opts.Streams.Stdin.(*os.File)
	outFile, outOK := opts.Streams.Stdout.(*os.File)
	if inOK && outOK && IsTerminal(inFile) && IsTerminal(outFile) {
		return s.runRaw(ctx, inFile, outFile)
	}
	return s.runLine(ctx)
}

func (s *session) say(text string) {
	for _, line := range strings.Split(text, "\n") {
		s.transcript = append(s.transcript, sanitize(line))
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
		b.WriteRune(r)
	}
	return b.String()
}

func (s *session) handleCommand(line string) string {
	fields := strings.Fields(line)
	if len(fields) == 0 {
		return ""
	}
	cmd := fields[0]
	args := fields[1:]
	switch cmd {
	case "/quit", "/exit":
		s.exited = true
		return ""
	case "/help":
		return strings.Join([]string{
			"Commands:",
			"  /help                              show this help",
			"  /quit                              exit",
			"  /mode [chat|ask|accept-edits|full-access]  show/set permission mode",
			"  /full-access                       grant all powers for this session",
			"  /permissions list                  list effective rules",
			"  /permissions allow <tool> [res] [--scope project|user|session]",
			"  /permissions deny <tool> [res] [--scope project|user|session]",
			"  /permissions revoke <id|tool> [res]",
			"  /permissions reset [scope]",
			"  /model [provider/model[:thinking]] show/set model",
			"  /redaction [status|preview TEXT|on|off]",
		}, "\n")
	case "/full-access":
		s.mode = core.PermissionFullAccess
		return "warning: full-access granted (all approvals and guardrails bypassed)\nmode: full-access"
	case "/mode":
		if len(args) == 0 {
			return "mode: " + string(s.mode)
		}
		m, err := perm.ParseMode(args[0])
		if err != nil {
			return "error: " + err.Error()
		}
		s.mode = core.PermissionMode(m)
		if s.mode == core.PermissionFullAccess {
			return "warning: full-access granted (all approvals and guardrails bypassed)\nmode: full-access"
		}
		return "mode: " + string(s.mode)
	case "/model":
		if len(args) == 0 {
			return "model: " + s.modelRef
		}
		s.modelRef = args[0]
		return "model: " + s.modelRef
	case "/permissions":
		return s.handlePermissions(args)
	case "/redaction":
		return s.handleRedaction(args)
	default:
		return fmt.Sprintf("unknown command %q (try /help)", cmd)
	}
}

func (s *session) handlePermissions(args []string) string {
	if s.permissions == nil {
		return "error: permissions service unavailable"
	}
	if len(args) == 0 || args[0] == "list" {
		entries, err := s.permissions.List()
		if err != nil {
			return "error: " + err.Error()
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
			return "usage: /permissions " + sub + " <tool> [resource] [--scope project|user|session]"
		}
		tool := rest[0]
		resource := "*"
		if len(rest) > 1 {
			resource = rest[1]
		}
		effect := perm.Allow
		if sub == "deny" {
			effect = perm.Deny
		}
		rule, err := s.permissions.Grant(scope, tool, resource, effect)
		if err != nil {
			return "error: " + err.Error()
		}
		return fmt.Sprintf("rule added: [%s] %s %s %q id=%s", rule.Scope, rule.Effect, rule.Tool, rule.Resource, rule.ID)
	case "revoke":
		if len(rest) == 0 {
			return "usage: /permissions revoke <id|tool> [resource]"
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
		removed, err := s.permissions.Revoke(scopeArg, "", tool, resource)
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
		return fmt.Sprintf("unknown /permissions subcommand %q", sub)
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
			c.Redaction.Enabled = enabled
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
		return s.redaction.Mask(text)
	default:
		return fmt.Sprintf("unknown /redaction subcommand %q", args[0])
	}
}

func enabledWord(v bool) string {
	if v {
		return "enabled"
	}
	return "disabled"
}

func (s *session) submit(ctx context.Context, line string) {
	line = strings.TrimSpace(line)
	if line == "" {
		return
	}
	if strings.HasPrefix(line, "/") {
		if out := s.handleCommand(line); out != "" {
			s.say(out)
		}
		return
	}
	if s.opts.Executor == nil {
		s.say("error: no executor configured")
		return
	}
	s.say("> " + line)
	approver := &tuiApprover{session: s}
	res, err := s.opts.Executor(ctx, line, s.history, s.mode, s.modelRef, approver)
	if err != nil {
		s.say("error: " + err.Error())
		return
	}
	s.history = res.Messages
	if res.Text != "" {
		s.say(res.Text)
	}
}

// tuiApprover implements core.Approver using the session input.
type tuiApprover struct {
	session *session
}

// Approve implements core.Approver. In raw mode it reads one key; in line
// mode it asks for a one-letter answer on stdin.
func (a *tuiApprover) Approve(_ context.Context, req core.ApprovalRequest) (core.ApprovalDecision, error) {
	prompt := fmt.Sprintf("[approval] %s %q — [o]nce [s]ession [p]roject [d]eny: ", req.Tool, req.Resource)
	fmt.Fprint(a.session.out, prompt)
	var answer string
	if a.session.rawReader != nil {
		b, err := a.session.rawReader.ReadByte()
		if err != nil {
			return core.ApprovalDeny, err
		}
		answer = string(b)
	} else {
		line, err := a.session.lineReader.ReadString('\n')
		if err != nil && line == "" {
			return core.ApprovalDeny, err
		}
		answer = strings.TrimSpace(line)
	}
	answer = strings.ToLower(strings.TrimSpace(answer))
	fmt.Fprintln(a.session.out)
	switch answer {
	case "o", "once", "y", "yes":
		return core.ApprovalOnce, nil
	case "s", "session":
		return core.ApprovalSession, nil
	case "p", "project":
		return core.ApprovalProject, nil
	default:
		return core.ApprovalDeny, nil
	}
}

// runLine runs the degraded/scriptable line mode (no TTY).
func (s *session) runLine(ctx context.Context) error {
	s.lineReader = bufio.NewReader(s.opts.Streams.Stdin)
	s.say(fmt.Sprintf("we %s — line mode (non-TTY); type /help", version.BuildInfo()))
	for !s.exited {
		fmt.Fprint(s.out, "> ")
		line, err := s.lineReader.ReadString('\n')
		if err != nil && line == "" {
			if err == io.EOF {
				break
			}
			return err
		}
		s.submit(ctx, strings.TrimRight(line, "\r\n"))
		for _, t := range s.transcript {
			fmt.Fprintln(s.out, t)
		}
		s.transcript = nil
	}
	return nil
}

// runRaw runs the full-screen-ish raw mode (alternate screen, simple render).
func (s *session) runRaw(ctx context.Context, in, out *os.File) error {
	restore, err := makeRaw(in)
	if err != nil {
		return err
	}
	defer restore()
	_, _ = out.WriteString("\x1b[?1049h\x1b[?25l")
	defer func() { _, _ = out.WriteString("\x1b[?25h\x1b[?1049l") }()
	s.rawReader = bufio.NewReader(in)
	var input []rune
	s.renderRaw(out, input)
	for !s.exited {
		b, err := s.rawReader.ReadByte()
		if err != nil {
			return nil
		}
		switch b {
		case 3: // Ctrl+C
			if len(input) == 0 {
				s.exited = true
			}
			input = nil
		case 4: // Ctrl+D
			if len(input) == 0 {
				s.exited = true
			}
		case 13, 10: // Enter
			line := string(input)
			input = nil
			if strings.HasPrefix(strings.TrimSpace(line), "/") && strings.TrimSpace(line) == "/quit" {
				s.exited = true
				break
			}
			s.submit(ctx, line)
		case 8, 127: // Backspace
			if len(input) > 0 {
				input = input[:len(input)-1]
			}
		case 27: // Esc sequence: consume arrows minimally
			_, _ = s.rawReader.ReadByte()
			_, _ = s.rawReader.ReadByte()
			input = nil
		default:
			if b >= 32 && b < 127 || b >= 0xC0 {
				// Handle UTF-8 continuation bytes via rune decoding from a small buffer.
				// Collect the byte and try to decode when valid.
				r := rune(b)
				if b >= 0xC0 {
					n := 1
					switch {
					case b&0xE0 == 0xC0:
						n = 1
					case b&0xF0 == 0xE0:
						n = 2
					case b&0xF8 == 0xF0:
						n = 3
					}
					buf := []byte{b}
					for i := 0; i < n; i++ {
						cb, err := s.rawReader.ReadByte()
						if err != nil {
							break
						}
						buf = append(buf, cb)
					}
					if rr, size := utf8.DecodeRune(buf); rr != utf8.RuneError || size > 1 {
						r = rr
					}
				}
				if r >= 32 {
					input = append(input, r)
				}
			}
		}
		s.renderRaw(out, input)
	}
	return nil
}

func (s *session) renderRaw(out *os.File, input []rune) {
	cols, rows := termSize(out)
	if cols < 20 {
		cols = 20
	}
	if rows < 6 {
		rows = 6
	}
	var b strings.Builder
	b.WriteString("\x1b[2J\x1b[H")
	header := fmt.Sprintf("we %s | %s | mode:%s | model:%s | redaction:%s",
		version.BuildInfo(), sanitize(s.opts.WorkDir), s.mode, s.modelRef, enabledWord(s.redaction.Enabled()))
	if len([]rune(header)) > cols {
		header = string([]rune(header)[:cols])
	}
	b.WriteString("\x1b[1m" + header + "\x1b[0m\r\n")
	// Reserve header + 2 editor lines + footer.
	visible := rows - 4
	if visible < 1 {
		visible = 1
	}
	lines := s.transcript
	if len(lines) > visible {
		lines = lines[len(lines)-visible:]
	}
	for _, l := range lines {
		runes := []rune(l)
		if len(runes) > cols {
			l = string(runes[:cols])
		}
		b.WriteString(l + "\r\n")
	}
	for i := len(lines); i < visible; i++ {
		b.WriteString("\r\n")
	}
	b.WriteString(strings.Repeat("─", cols) + "\r\n")
	editor := "> " + string(input)
	er := []rune(editor)
	if len(er) > cols {
		editor = string(er[len(er)-cols:])
	}
	b.WriteString(editor + "\r\n")
	footer := fmt.Sprintf("rules:%d  /help  /permissions  /mode  /full-access  /redaction  /quit", s.ruleCount())
	if len([]rune(footer)) > cols {
		footer = string([]rune(footer)[:cols])
	}
	b.WriteString("\x1b[2m" + footer + "\x1b[0m")
	_, _ = out.WriteString(b.String())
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

// EOF: "tui.go"
