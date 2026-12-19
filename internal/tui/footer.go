// File: "footer.go"

package tui

import (
	"fmt"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/markdown"
)

type footerSegment struct {
	text string
	fg   string
}

// footerSGR combines the base footer style (including any background) with a
// semantic foreground style. Later foreground parameters win in SGR.
func (s *session) footerSGR(fg string) string {
	base := strings.TrimSpace(s.footerCode())
	fg = strings.TrimSpace(fg)
	if base == "" {
		base = strings.TrimSpace(s.theme.Muted)
	}
	if fg == "" {
		return base
	}
	if base == "" {
		return fg
	}
	return base + ";" + fg
}

// renderFooterLine renders semantic footer segments; when colors are
// disabled it returns the exact plain text.
func (s *session) renderFooterLine(segs []footerSegment) string {
	var plain strings.Builder
	for _, seg := range segs {
		plain.WriteString(seg.text)
	}
	if !s.colors {
		return plain.String()
	}
	var b strings.Builder
	for _, seg := range segs {
		if seg.text == "" {
			continue
		}
		if code := s.footerSGR(seg.fg); code != "" {
			b.WriteString("\x1b[" + code + "m")
		}
		b.WriteString(seg.text)
	}
	b.WriteString("\x1b[0m")
	return b.String()
}

func footerResetLines(lines []string, colors bool) []string {
	if !colors {
		return lines
	}
	for i, line := range lines {
		if strings.Contains(line, "\x1b[") && !strings.HasSuffix(line, "\x1b[0m") {
			lines[i] = line + "\x1b[0m"
		}
	}
	return lines
}

func (s *session) footerModeFG() string {
	switch string(s.mode) {
	case string(core.PermissionFullAccess):
		return s.theme.Error
	case string(core.PermissionAcceptEdits):
		return s.theme.Success
	case string(core.PermissionAsk):
		return s.theme.Warning
	case string(core.PermissionChat):
		return s.theme.Accent
	default:
		return s.theme.Text
	}
}

func (s *session) footerCostFG() string {
	if s.usage.CostKnown {
		return s.theme.Success
	}
	return s.theme.Muted
}

func (s *session) footerThinkingFG() string {
	if strings.TrimSpace(s.thinking) == "" || s.thinking == "off" {
		return s.theme.Muted
	}
	return s.theme.Prompt
}

// fullFooterLines builds the two-line 80x24+ footer with semantic colors from
// the active theme (labels muted, values highlighted; status-specific colors).
func (s *session) fullFooterLines(cols int) []string {
	ctxEst := s.contextEstimate()
	ctxLimit := 0
	if r, err := s.cfg.Resolve(s.effectiveModelRef()); err == nil {
		ctxLimit = r.ContextWindow
	}
	ctxText := fmt.Sprintf("~%d", ctxEst)
	if ctxLimit > 0 {
		ctxText += fmt.Sprintf("/%d", ctxLimit)
	}
	path := sanitize(displayHomePath(s.opts.WorkDir))
	branch := displayOr(s.gitBranch(), "-")
	line1 := s.renderFooterLine([]footerSegment{
		{"dir:", s.theme.Muted}, {path, s.theme.Header},
		{"  git:", s.theme.Muted}, {branch, s.theme.Success},
		{"  model:", s.theme.Muted}, {s.modelRef, s.theme.Prompt},
	})
	var line2 string
	switch {
	case s.picker != "":
		line2 = s.renderFooterLine([]footerSegment{{"Up/Down select, Enter confirm, Esc cancel", s.theme.Prompt}})
	case s.pendingApproval != nil:
		req := s.pendingApproval.req
		text := "o/s/p/g=once/session/project/global  d=deny"
		if cap := core.DirectoryCapability(req.Tool); cap != "" {
			text = "o/s/p/g=exact  O/S/P/G=dir-" + cap + " subtree  d=deny"
		}
		line2 = s.renderFooterLine([]footerSegment{{text, s.theme.Warning}})
	case s.busy:
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		prefix := fmt.Sprintf("%s Working", frames[s.spinner%len(frames)])
		rest := fmt.Sprintf("  RX tokens: %d  TX tokens: %d  RX bytes: %d  TX bytes: %d  [Esc abort]",
			s.iterRXToks, s.iterTXToks, s.iterRXBytes, s.iterTXBytes)
		line2 = s.renderFooterLine([]footerSegment{{prefix, s.theme.Accent}, {rest, s.theme.Text}})
	default:
		rules := s.ruleCount()
		rulesFG := s.theme.Success
		if rules > 0 {
			rulesFG = s.theme.Warning
		}
		segs := []footerSegment{
			{"sess:", s.theme.Muted}, {s.sessionShort(), s.theme.Accent},
			{"  ctx:", s.theme.Muted}, {ctxText, s.theme.Text},
			{"  tok:", s.theme.Muted}, {fmt.Sprintf("%d/%d", s.usage.InputTokens, s.usage.OutputTokens), s.theme.Text},
			{"  cost:", s.theme.Muted}, {formatCost(s.usage), s.footerCostFG()},
			{"  mode:", s.theme.Muted}, {string(s.mode), s.footerModeFG()},
			{"  think:", s.theme.Muted}, {s.thinking, s.footerThinkingFG()},
			{"  rules:", s.theme.Muted}, {fmt.Sprintf("%d", rules), rulesFG},
		}
		if s.usage.RequestBytes > 0 || s.usage.ResponseBytes > 0 {
			segs = append(segs,
				footerSegment{"  bytes:", s.theme.Muted},
				footerSegment{fmt.Sprintf("%d/%d", s.usage.RequestBytes, s.usage.ResponseBytes), s.theme.Text},
			)
		}
		line2 = s.renderFooterLine(segs)
	}
	lines := append(markdown.Wrap(line1, cols), markdown.Wrap(line2, cols)...)
	return footerResetLines(lines, s.colors)
}

func (s *session) compactFooterValueFG(label string) string {
	switch label {
	case "dir:":
		return s.theme.Header
	case "model:":
		return s.theme.Prompt
	case "mode:":
		return s.footerModeFG()
	case "think:":
		return s.footerThinkingFG()
	case "sess:":
		return s.theme.Accent
	case "ctx:":
		return s.theme.Text
	case "cost:":
		return s.footerCostFG()
	default:
		return s.theme.Text
	}
}

func (s *session) styleFooterCompact(line string) string {
	if !s.colors || line == "" {
		return line
	}
	parts := strings.Split(line, "  ")
	var segs []footerSegment
	for i, part := range parts {
		if i > 0 {
			segs = append(segs, footerSegment{"  ", s.theme.Muted})
		}
		idx := strings.Index(part, ":")
		if idx < 0 {
			segs = append(segs, footerSegment{part, s.theme.Text})
			continue
		}
		label := part[:idx+1]
		segs = append(segs,
			footerSegment{label, s.theme.Muted},
			footerSegment{part[idx+1:], s.compactFooterValueFG(label)},
		)
	}
	return s.renderFooterLine(segs)
}

// compactFooterLines builds the adaptive single-line footer for small
// terminals with semantic colors.
func (s *session) compactFooterLines(cols, rows int) []string {
	var line string
	switch {
	case s.picker != "":
		line = s.renderFooterLine([]footerSegment{{"Up/Down Enter Esc", s.theme.Prompt}})
	case s.pendingApproval != nil:
		line = s.renderFooterLine([]footerSegment{{"o/s/p/g approve  d deny", s.theme.Warning}})
	case s.busy:
		frames := []string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
		prefix := fmt.Sprintf("%s Working", frames[s.spinner%len(frames)])
		rest := fmt.Sprintf(" RX:%d TX:%d", s.iterRXToks, s.iterTXToks)
		line = s.renderFooterLine([]footerSegment{{prefix, s.theme.Accent}, {rest, s.theme.Text}})
	default:
		line = s.styleFooterCompact(s.compactFooterLine(cols, rows))
	}
	return []string{markdown.Truncate(line, cols)}
}

// EOF: "footer.go"
