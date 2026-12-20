// File: "trust_menu.go"

package tui

import (
	"fmt"
	"os"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
)

// trustMenu is the shared permission/approval menu state used by Approval
// and by the /perm interactive menu.
type trustMenu struct {
	mode     string // "approval" or "manage"
	req      core.ApprovalRequest
	stage    string // access|scope|files|resource|main|revoke|reset|mode
	access   string // read|readwrite|shell
	scope    perm.Scope
	resource string
	list     []perm.ListEntry
	message  string
}

func trustAccessLabel(access string) string {
	switch access {
	case "read":
		return "read-only"
	case "readwrite":
		return "read+write"
	case "shell":
		return "shell"
	default:
		return access
	}
}

func trustScopeLabel(scope perm.Scope) string {
	switch scope {
	case perm.Session:
		return "session"
	case perm.Project:
		return "project"
	case perm.User:
		return "global"
	case perm.Once:
		return "once"
	default:
		return string(scope)
	}
}

func trustAccessTools(access string) []string {
	switch access {
	case "read":
		return []string{"read", "grep", "find", "ls"}
	case "readwrite":
		return []string{"read", "grep", "find", "ls", "write", "edit"}
	case "shell":
		return []string{"bash"}
	default:
		return nil
	}
}

func trustAccessCovers(access, tool string) bool {
	for _, t := range trustAccessTools(access) {
		if t == tool {
			return true
		}
	}
	return false
}

func trustAccessLabelFor(access string) string {
	if access == "tool" {
		return "this tool"
	}
	return trustAccessLabel(access)
}

func (s *session) trustAccessToolsFor(access string) []string {
	if access == "tool" && s.trustMenu != nil {
		return []string{s.trustMenu.req.Tool}
	}
	return trustAccessTools(access)
}

func newApprovalTrustMenu(req core.ApprovalRequest) *trustMenu {
	m := &trustMenu{mode: "approval", req: req, stage: "access"}
	switch {
	case req.Tool == "bash":
		m.access = "shell"
		m.stage = "scope"
	case trustAccessCovers("read", req.Tool):
		// read/grep/find/ls: choose read-only or read+write
	case trustAccessCovers("readwrite", req.Tool):
		m.access = "readwrite"
		m.stage = "scope"
	default:
		m.access = "tool"
		m.stage = "scope"
	}
	return m
}

func (s *session) trustMenuRuleCount() int {
	if s.permissions == nil {
		return 0
	}
	entries, err := s.permissions.List()
	if err != nil {
		return 0
	}
	return len(entries)
}

func trimMenuLine(line string, max int) string {
	if max < 1 {
		return ""
	}
	rs := []rune(line)
	if len(rs) <= max {
		return line
	}
	if max <= 1 {
		return string(rs[:max])
	}
	return string(rs[:max-1]) + "…"
}

func (s *session) trustMenuLines() []string {
	m := s.trustMenu
	if m == nil {
		return nil
	}
	var lines []string
	switch m.stage {
	case "access":
		lines = []string{
			fmt.Sprintf("[approval] allow %s %q?", m.req.Tool, m.req.Resource),
			"access: r=read-only  w=read+write",
			"keys: d=deny  ?=help",
		}
	case "scope":
		if m.mode == "approval" {
			keys := "keys: Esc=back  d=deny  ?=help"
			if m.access == "shell" || m.access == "readwrite" || m.access == "tool" {
				keys = "keys: Esc=deny  d=deny  ?=help"
			}
			scopeLines := []string{
				fmt.Sprintf("[approval] %s %q · access=%s", m.req.Tool, m.req.Resource, trustAccessLabelFor(m.access)),
				"scope: 1=once 2=session 3=project 4=global",
				keys,
			}
			if m.access == "shell" {
				scopeLines = append(scopeLines[:2], "note: all bash commands (bash *); workspace incl. subdirs; no files step", keys)
			}
			lines = scopeLines
		} else {
			lines = []string{
				"Permissions · add access=" + trustAccessLabel(m.access),
				"scope: 2=session 3=project 4=global",
				"keys: Esc=back  ?=help",
			}
		}
	case "files":
		if m.mode == "approval" {
			lines = []string{
				fmt.Sprintf("[approval] %s %q · access=%s scope=%s", m.req.Tool, m.req.Resource, trustAccessLabel(m.access), trustScopeLabel(m.scope)),
				"files: c=this resource only  a=all files + subdirs (**)",
				"note: a applies to all files/subdirs in chosen scope",
				"keys: Esc=back  d=deny  ?=help",
			}
		} else {
			lines = []string{
				"Permissions · add access=" + trustAccessLabel(m.access) + " scope=" + trustScopeLabel(m.scope),
				"files: c=this resource only  a=all files + subdirs (**)",
				"note: a applies to all files/subdirs in chosen scope",
				"keys: Esc=back  ?=help",
			}
		}
	case "main":
		lines = []string{
			fmt.Sprintf("Permissions · mode: %s · rules: %d", string(s.mode), s.trustMenuRuleCount()),
			"add: r=read-only  w=read+write  b=shell",
			"manage: l=list  x=revoke  0=reset  m=mode  ?=help  Esc=close",
		}
	case "revoke":
		lines = []string{"Permissions · revoke rule (press number, Esc=back):"}
		if len(m.list) == 0 {
			lines = append(lines, "  rules: none")
		}
		for i, e := range m.list {
			if i >= 9 {
				lines = append(lines, "  …")
				break
			}
			lines = append(lines, trimMenuLine(fmt.Sprintf("  %d) [%s] %s %s %q id=%s", i+1, e.Source, e.Effect, e.Tool, e.Resource, e.ID), menuWrapWidth))
		}
	case "reset":
		lines = []string{
			"Permissions · reset rules",
			"scope: p=project  s=session  u=user  a=all  Esc=back",
		}
	case "mode":
		lines = []string{
			"Permissions · mode: " + string(s.mode),
			"set: c=chat  a=ask/read-all  e=accept-edits  f=full-access  Esc=back",
		}
	}
	if m.message != "" {
		lines = append(lines, trimMenuLine("note: "+m.message, menuWrapWidth))
	}
	return lines
}

func (s *session) openManageTrustMenu() string {
	s.trustMenu = &trustMenu{mode: "manage", stage: "main"}
	s.editBuffer = nil
	s.cursor = 0
	if s.rawMode {
		return ""
	}
	return strings.Join(s.trustMenuLines(), "\n")
}

func (s *session) trustGrant(access string, scope perm.Scope, resource string) (string, int, error) {
	if s.permissions == nil {
		return "", 0, fmt.Errorf("permissions service unavailable")
	}
	if strings.TrimSpace(resource) == "" {
		return "", 0, fmt.Errorf("resource is required")
	}
	tools := s.trustAccessToolsFor(access)
	if len(tools) == 0 {
		return "", 0, fmt.Errorf("unknown access type %q", access)
	}
	for _, tool := range tools {
		if _, err := s.permissions.Grant(scope, tool, resource, perm.Allow); err != nil {
			return "", 0, err
		}
	}
	return fmt.Sprintf("%s, %s, %s", trustAccessLabelFor(access), trustScopeLabel(scope), resource), len(tools), nil
}

func (s *session) trustSchemeMessage(access string, scope perm.Scope, resource string) string {
	if access == "shell" {
		return fmt.Sprintf("%s, %s, all bash commands", trustAccessLabel(access), trustScopeLabel(scope))
	}
	if access == "tool" {
		return fmt.Sprintf("this tool, %s, all calls", trustScopeLabel(scope))
	}
	if resource == "**" {
		return fmt.Sprintf("%s, %s, all files + subdirs (**)", trustAccessLabel(access), trustScopeLabel(scope))
	}
	return fmt.Sprintf("%s, %s, %s", trustAccessLabel(access), trustScopeLabel(scope), resource)
}

func (s *session) trustApplyApproval(access string, scope perm.Scope, resource string) (string, error) {
	summary := s.trustSchemeMessage(access, scope, resource)
	if _, _, err := s.trustGrant(access, scope, resource); err != nil {
		return "", err
	}
	return fmt.Sprintf("approved: %s — %s %q", summary, s.trustMenu.req.Tool, s.trustMenu.req.Resource), nil
}

func (s *session) trustApplyManage(access string, scope perm.Scope, resource string) (string, error) {
	summary, n, err := s.trustGrant(access, scope, resource)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("granted: %s (%d rules)", summary, n), nil
}

func (s *session) handleTrustMenuKey(rawKey string) (done bool, decision core.ApprovalDecision, output string, close bool) {
	m := s.trustMenu
	if m == nil {
		return false, core.ApprovalDeny, "", true
	}
	key := strings.ToLower(strings.TrimSpace(rawKey))
	m.message = ""
	if key == "?" || key == "h" || key == "help" {
		if m.mode == "approval" {
			return false, core.ApprovalDeny, approvalHelpText(m.req), false
		}
		return false, core.ApprovalDeny, permissionsMenuHelpText(), false
	}
	deny := func() (bool, core.ApprovalDecision, string, bool) {
		return true, core.ApprovalDeny, approvalDecisionLine(core.ApprovalDeny, m.req), false
	}
	switch m.mode {
	case "approval":
		switch m.stage {
		case "access":
			switch key {
			case "r", "w":
				access := map[string]string{"r": "read", "w": "readwrite"}[key]
				if !trustAccessCovers(access, m.req.Tool) {
					m.message = fmt.Sprintf("%s does not cover %q; choose another or d=deny", trustAccessLabel(access), m.req.Tool)
					return false, core.ApprovalDeny, "", false
				}
				m.access = access
				m.stage = "scope"
			case "d":
				return deny()
			case "esc", "escape":
				return deny()
			default:
				m.message = "press r, w, d or ?"
			}
		case "scope":
			switch key {
			case "1", "2", "3", "4":
				scope := map[string]perm.Scope{"1": perm.Once, "2": perm.Session, "3": perm.Project, "4": perm.User}[key]
				if scope == perm.Once {
					return true, core.ApprovalOnce, approvalDecisionLine(core.ApprovalOnce, m.req), false
				}
				m.scope = scope
				if m.access == "shell" || m.access == "tool" {
					out, err := s.trustApplyApproval(m.access, scope, "*")
					if err != nil {
						m.message = "error: " + err.Error()
						return false, core.ApprovalDeny, "", false
					}
					return true, core.ApprovalOnce, out, false
				}
				m.stage = "files"
			case "d":
				return deny()
			case "esc", "escape":
				if m.access == "shell" || m.access == "readwrite" || m.access == "tool" {
					return deny()
				}
				m.stage = "access"
			default:
				m.message = "press 1, 2, 3, 4, Esc or d"
			}
		case "files":
			resource := ""
			switch key {
			case "c":
				resource = strings.TrimSpace(m.req.Resource)
				if resource == "" {
					resource = "*"
				}
			case "a":
				resource = "**"
			case "d":
				return deny()
			case "esc", "escape":
				m.stage = "scope"
				return false, core.ApprovalDeny, "", false
			default:
				m.message = "press c, a, Esc or d"
				return false, core.ApprovalDeny, "", false
			}
			out, err := s.trustApplyApproval(m.access, m.scope, resource)
			if err != nil {
				m.message = "error: " + err.Error()
				return false, core.ApprovalDeny, "", false
			}
			return true, core.ApprovalOnce, out, false
		}
	case "manage":
		switch m.stage {
		case "main":
			switch key {
			case "r", "w", "b":
				m.access = map[string]string{"r": "read", "w": "readwrite", "b": "shell"}[key]
				m.stage = "scope"
			case "l":
				output = s.handlePermissions([]string{"list"})
			case "x":
				entries, err := s.permissions.List()
				if err != nil {
					m.message = "error: " + err.Error()
					break
				}
				filtered := entries[:0]
				for _, e := range entries {
					if e.Source != "managed" {
						filtered = append(filtered, e)
					}
				}
				if len(filtered) == 0 {
					m.message = "no rules to revoke"
					break
				}
				m.list = filtered
				m.stage = "revoke"
			case "0":
				m.stage = "reset"
			case "m":
				m.stage = "mode"
			case "esc", "escape":
				return false, core.ApprovalDeny, "", true
			default:
				m.message = "press r, w, b, l, x, 0, m, ? or Esc"
			}
		case "scope":
			switch key {
			case "1":
				m.message = "once is available only in Approval"
			case "2", "3", "4":
				m.scope = map[string]perm.Scope{"2": perm.Session, "3": perm.Project, "4": perm.User}[key]
				if m.access == "shell" {
					out, err := s.trustApplyManage("shell", m.scope, "*")
					if err != nil {
						m.message = "error: " + err.Error()
						break
					}
					output = out
					m.stage = "main"
					break
				}
				m.stage = "files"
			case "esc", "escape":
				m.stage = "main"
			default:
				m.message = "press 2, 3, 4 or Esc"
			}
		case "files":
			switch key {
			case "a":
				out, err := s.trustApplyManage(m.access, m.scope, "**")
				if err != nil {
					m.message = "error: " + err.Error()
					break
				}
				output = out
				m.stage = "main"
			case "c":
				m.stage = "resource"
				s.editBuffer = nil
				s.cursor = 0
			case "esc", "escape":
				m.stage = "scope"
			default:
				m.message = "press c, a or Esc"
			}
		case "revoke":
			if key == "esc" || key == "escape" {
				m.stage = "main"
				return false, core.ApprovalDeny, "", false
			}
			if len(key) != 1 {
				m.message = "press rule number 1..9 or Esc"
				return false, core.ApprovalDeny, "", false
			}
			idx := int(key[0] - '1')
			if idx < 0 || idx >= len(m.list) || idx >= 9 {
				m.message = "press rule number 1..9 or Esc"
				return false, core.ApprovalDeny, "", false
			}
			entry := m.list[idx]
			if _, err := s.permissions.Revoke("", entry.ID, "", ""); err != nil {
				m.message = "error: " + err.Error()
				break
			}
			output = fmt.Sprintf("rule removed: id=%s", entry.ID)
			m.stage = "main"
		case "reset":
			if key == "esc" || key == "escape" {
				m.stage = "main"
				return false, core.ApprovalDeny, "", false
			}
			var scope perm.Scope
			switch key {
			case "p":
				scope = perm.Project
			case "s":
				scope = perm.Session
			case "u":
				scope = perm.User
			case "a":
				scope = ""
			default:
				m.message = "press p, s, u, a or Esc"
				return false, core.ApprovalDeny, "", false
			}
			removed, err := s.permissions.Reset(scope)
			if err != nil {
				m.message = "error: " + err.Error()
				break
			}
			output = fmt.Sprintf("rules reset: %d", removed)
			m.stage = "main"
		case "mode":
			if key == "esc" || key == "escape" {
				m.stage = "main"
				return false, core.ApprovalDeny, "", false
			}
			mode := map[string]string{"c": "chat", "a": "ask", "e": "accept-edits", "f": "full-access"}[key]
			if mode == "" {
				m.message = "press c, a, e, f or Esc"
				return false, core.ApprovalDeny, "", false
			}
			output = s.handlePermissions([]string{"mode", mode})
			m.stage = "main"
		}
	}
	return false, core.ApprovalDeny, output, false
}

func (s *session) handleTrustMenuResource(line string) (output string, done bool, decision core.ApprovalDecision, close bool) {
	m := s.trustMenu
	if m == nil {
		return "", false, core.ApprovalDeny, true
	}
	resource := strings.TrimSpace(line)
	if resource == "" {
		m.stage = "files"
		m.message = "resource cancelled"
		return "", false, core.ApprovalDeny, false
	}
	out, err := s.trustApplyManage(m.access, m.scope, resource)
	if err != nil {
		m.message = "error: " + err.Error()
		return "", false, core.ApprovalDeny, false
	}
	m.stage = "main"
	m.message = ""
	return out, false, core.ApprovalDeny, false
}

func (s *session) finishTrustApproval(decision core.ApprovalDecision, output string) {
	call := s.pendingApproval
	if output != "" {
		s.sayService(output)
	}
	s.pendingApproval = nil
	s.trustMenu = nil
	if call != nil {
		select {
		case call.resp <- decision:
		default:
		}
	}
}

func (s *session) handleTrustMenuRawByte(b byte, fd uintptr, out *os.File) {
	if b == 27 {
		next, ok, err := readInputByte(s.rawReader, fd, inputReadTimeout)
		if err != nil || !ok {
			done, decision, output, close := s.handleTrustMenuKey("esc")
			s.applyTrustMenuResult(done, decision, output, close, "esc")
			return
		}
		if next == '[' || next == 'O' {
			seq := s.readEscapeTail(fd)
			if strings.HasPrefix(seq, "<") {
				if btn, x, y, press, ok := parseSGRMouse(seq); ok {
					s.handleMouse(btn, x, y, press, out)
				}
			}
			return
		}
		return
	}
	if b < 32 || b == 127 {
		return
	}
	done, decision, output, close := s.handleTrustMenuKey(string(b))
	s.applyTrustMenuResult(done, decision, output, close, string(b))
}

func (s *session) trustHelpKeyCode() string {
	return joinSGR(s.theme.Accent, "1")
}

// trustKeySpan marks a byte range in a menu/help line that should be painted
// with a dedicated hotkey color.
type trustKeySpan struct {
	start int
	end   int
	code  string
}

// styleTrustLine paints the line using base for ordinary text and span codes
// for highlighted hotkey tokens. Plain mode returns the line unchanged.
func (s *session) styleTrustLine(line, base string, spans []trustKeySpan) string {
	if !s.colors || line == "" {
		return line
	}
	var b strings.Builder
	pos := 0
	for _, sp := range spans {
		if sp.start < pos || sp.end > len(line) || sp.start >= sp.end {
			continue
		}
		if sp.start > pos {
			b.WriteString(Paint(line[pos:sp.start], base, true))
		}
		b.WriteString(Paint(line[sp.start:sp.end], sp.code, true))
		pos = sp.end
	}
	if pos < len(line) {
		b.WriteString(Paint(line[pos:], base, true))
	}
	return b.String()
}

// trustMenuKeySpans locates hotkeys in interactive approval/trust menu lines:
// key tokens followed by '=', Esc/Enter/Tab, slash commands and numbered
// revoke entries.
func (s *session) trustMenuKeySpans(line string) []trustKeySpan {
	keyCode := s.trustHelpKeyCode()
	var spans []trustKeySpan
	add := func(start, end int) {
		if start < end {
			spans = append(spans, trustKeySpan{start: start, end: end, code: keyCode})
		}
	}
	for i := 0; i < len(line); {
		if line[i] == '/' && (i == 0 || isSlashCommandBoundary(line[i-1])) &&
			i+1 < len(line) && (line[i+1] == '?' || (line[i+1] >= 'a' && line[i+1] <= 'z') || (line[i+1] >= 'A' && line[i+1] <= 'Z') || line[i+1] == '<') {
			j := i + 1
			for j < len(line) && isSlashCommandChar(line[j]) {
				j++
			}
			add(i, j)
			i = j
			continue
		}
		if line[i] >= '0' && line[i] <= '9' && (i == 0 || line[i-1] == ' ') &&
			i+1 < len(line) && line[i+1] == ')' && strings.TrimSpace(line[:i]) == "" {
			add(i, i+1)
			i++
			continue
		}
		matchedWord := false
		for _, word := range []string{"Enter", "Tab", "Esc"} {
			if strings.HasPrefix(line[i:], word) {
				beforeOK := i == 0 || isTrustHelpBoundary(line[i-1])
				after := i + len(word)
				afterOK := after >= len(line) || isTrustHelpBoundary(line[after])
				if beforeOK && afterOK {
					add(i, after)
					i = after
					matchedWord = true
					break
				}
			}
		}
		if matchedWord {
			continue
		}
		ch := line[i]
		isKey := (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '?'
		beforeOK := i == 0 || isTrustHelpBoundary(line[i-1])
		if isKey && beforeOK && i+1 < len(line) && line[i+1] == '=' {
			add(i, i+1)
			i++
			continue
		}
		i++
	}
	return spans
}

// styleTrustMenuLine highlights hotkeys in an interactive trust menu line and
// paints the rest of the line with base, preserving theme contrast.
func (s *session) styleTrustMenuLine(line, base string) string {
	if !s.colors || line == "" {
		return line
	}
	return s.styleTrustLine(line, base, s.trustMenuKeySpans(line))
}

// styleTrustPromptLine highlights y/n answers in the inline project trust
// prompt line with the theme success/error colors.
func (s *session) styleTrustPromptLine(line, base string) string {
	if !s.colors || line == "" {
		return line
	}
	var spans []trustKeySpan
	for i := 0; i < len(line); i++ {
		ch := line[i]
		if ch != 'y' && ch != 'n' {
			continue
		}
		beforeOK := i == 0 || isTrustHelpBoundary(line[i-1])
		afterOK := i+1 >= len(line) || isTrustHelpBoundary(line[i+1])
		if !beforeOK || !afterOK {
			continue
		}
		code := s.theme.Error
		if ch == 'y' {
			code = s.theme.Success
		}
		spans = append(spans, trustKeySpan{start: i, end: i + 1, code: code})
	}
	return s.styleTrustLine(line, base, spans)
}

func isTrustHelpKeyChar(b byte) bool {
	switch b {
	case 'r', 'w', 'b', '1', '2', '3', '4', 'c', 'a', 'd', 'l', 'x', '0', 'm', 'h':
		return true
	}
	return false
}

func isTrustHelpBoundary(b byte) bool {
	switch b {
	case ' ', '\t', '(', ')', '[', ']', '{', '}', '/', '|', ':', '=', ',', ';':
		return true
	}
	return false
}

// highlightTrustHelpLine paints menu keys and slash commands with a
// high-contrast theme accent so interactive help is easy to scan.
func (s *session) highlightTrustHelpLine(line string) string {
	if !s.colors || line == "" {
		return line
	}
	code := s.trustHelpKeyCode()
	paint := func(tok string) string { return Paint(tok, code, true) }
	var b strings.Builder
	for i := 0; i < len(line); {
		// Slash commands (/perm, /help, /mode, /full-access).
		if line[i] == '/' && (i == 0 || isSlashCommandBoundary(line[i-1])) &&
			i+1 < len(line) && (line[i+1] == '?' || (line[i+1] >= 'a' && line[i+1] <= 'z') || (line[i+1] >= 'A' && line[i+1] <= 'Z') || line[i+1] == '<') {
			j := i + 1
			for j < len(line) && isSlashCommandChar(line[j]) {
				j++
			}
			b.WriteString(paint(line[i:j]))
			i = j
			continue
		}
		// Multi-letter key names (Esc, Enter, Tab) at token boundaries.
		matchedWord := false
		for _, word := range []string{"Enter", "Tab", "Esc"} {
			if strings.HasPrefix(line[i:], word) {
				beforeOK := i == 0 || isTrustHelpBoundary(line[i-1])
				after := i + len(word)
				afterOK := after >= len(line) || isTrustHelpBoundary(line[after])
				if beforeOK && afterOK {
					b.WriteString(paint(word))
					i = after
					matchedWord = true
					break
				}
			}
		}
		if matchedWord {
			continue
		}
		// Single-character keys (r/w/b, 1..4, c/a, d, l, x, 0, m, h, ?).
		if (isTrustHelpKeyChar(line[i]) || line[i] == '?') &&
			(i == 0 || isTrustHelpBoundary(line[i-1])) {
			after := i + 1
			if after >= len(line) || isTrustHelpBoundary(line[after]) {
				b.WriteString(paint(line[i:after]))
				i = after
				continue
			}
		}
		b.WriteByte(line[i])
		i++
	}
	return b.String()
}

func (s *session) sayHighlightedTrustHelp(text string) {
	if strings.TrimSpace(text) == "" {
		return
	}
	s.ensureBlankLine()
	s.separateWelcome()
	for _, line := range strings.Split(text, "\n") {
		clean := sanitize(line)
		if s.colors {
			clean = s.highlightTrustHelpLine(clean)
		}
		s.transcript = append(s.transcript, clean)
	}
}

func isTrustHelpOutput(output string) bool {
	return strings.HasPrefix(output, "Approval help") || strings.HasPrefix(output, "Permissions menu help")
}

func (s *session) applyTrustMenuResult(done bool, decision core.ApprovalDecision, output string, close bool, key string) {
	if output != "" {
		if isTrustHelpOutput(output) {
			s.sayHighlightedTrustHelp(output)
		} else {
			s.sayService(output)
		}
	}
	if close {
		s.trustMenu = nil
		return
	}
	if done {
		if s.trustMenu != nil && s.trustMenu.mode == "approval" {
			s.finishTrustApproval(decision, "")
		} else {
			s.trustMenu = nil
		}
		return
	}
	if s.trustMenu != nil && !s.rawMode {
		s.sayService(strings.Join(s.trustMenuLines(), "\n"))
	}
}

func permissionsMenuHelpText() string {
	lines := []string{
		"Permissions menu help",
		"Add a trust rule:",
		"  r=read-only  w=read+write  b=shell",
		"  scope: 2=session 3=project 4=global",
		"  files (r/w): c=this resource only  a=all files + subdirs (**)",
		"  a covers all files/subdirs unconditionally in chosen scope",
		"  b (shell): all bash commands (bash *), workspace incl. subdirs",
		"Manage: l=list  x=revoke 0=reset m=mode ?=help Esc=close",
		"Scopes: session=memory, project=~/.we/permissions.yaml, global=all projects",
		"Approval uses the same menu with an extra 1=once option.",
		"CLI equivalents: we perm list|allow|deny|revoke|reset|mode|read-all|all",
		"  /perm allow bash --scope session",
		"  /perm allow read README.md --scope project",
		"  /perm read-all --scope project",
		"  /perm all --scope session",
		"  /mode chat|ask|accept-edits|full-access",
		"  /full-access",
	}
	return strings.Join(lines, "\n")
}
