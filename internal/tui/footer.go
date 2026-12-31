// File: "footer.go"

package tui

import (
	"fmt"
	"strings"
	"time"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/pkg/bytesize"
	"github.com/azorg/we/pkg/markdown"
)

type footerSegment struct {
	text string
	fg   string
}

func (s *session) providerRetryStatus(at time.Time, abortHint bool) string {
	remaining := max(0, time.Until(at))
	rounded := remaining.Round(time.Second)
	if rounded < remaining {
		rounded += time.Second
	}
	status := s.tr("provider_retry.status", rounded)
	if abortHint {
		status += " [" + s.tr("provider_retry.cancel") + "]"
	}
	return status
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

// formatTokenCount formats a token count with K/M multipliers (128K, 1.5M).
func formatTokenCount(n int) string {
	if n <= 0 {
		return "0"
	}
	if n >= tokensPerMega {
		v := float64(n) / tokensPerMega
		if v < compactNumberThreshold {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + "M"
		}
		return fmt.Sprintf("%.0fM", v)
	}
	if n >= tokensPerKilo {
		v := float64(n) / tokensPerKilo
		if v < compactNumberThreshold {
			return strings.TrimSuffix(fmt.Sprintf("%.1f", v), ".0") + "K"
		}
		return fmt.Sprintf("%.0fK", v)
	}
	return fmt.Sprintf("%d", n)
}

// DefaultContextWindow is the fallback model context window (tokens) used
// when models.yaml does not set context-window. The footer always reports a
// percentage of context fill; set context-window for an exact denominator.
// formatContextUsage formats context usage as "used% / total human" (pi
// style), for example "12.5%/128K"; without a configured window the default
// 128K fallback is used so the percentage is always shown.
func formatContextUsage(used, limit int) string {
	if limit <= 0 {
		limit = DefaultContextWindow
	}
	pct := float64(used) / float64(limit) * percentScale
	return fmt.Sprintf("%.1f%%/%s", pct, formatTokenCount(limit))
}

func (s *session) contextWindowLimit() int {
	if r, err := s.cfg.Resolve(s.effectiveModelRef()); err == nil && r.ContextWindow > 0 {
		return r.ContextWindow
	}
	return DefaultContextWindow
}

func (s *session) contextUsageText() string {
	used := s.contextEstimate()
	text := formatContextUsage(used, s.contextWindowLimit())
	if s.opts.BaseContextTokens != nil && s.lastContext == 0 && s.liveContext == 0 {
		return "~" + text
	}
	return text
}

func (s *session) pricing() (core.Pricing, bool) {
	r, err := s.cfg.Resolve(s.effectiveModelRef())
	if err != nil {
		return core.Pricing{}, false
	}
	m := r.ModelConfig
	p := core.Pricing{
		InputCost: m.InputCost, OutputCost: m.OutputCost,
		CacheReadCost: m.CacheReadCost, CacheWriteCost: m.CacheWriteCost,
		Currency: m.Currency, PowerWatts: m.PowerWatts, EnergyPriceKWh: m.EnergyPriceKWh,
		EnergyJPerToken: m.EnergyJPerToken,
	}
	return p, p.HasMonetaryTariff()
}

// addUsageForDisplay merges completed-session usage with the current Run's
// cumulative usage for footer display without mutating either value.
func addUsageForDisplay(base, live core.Usage) core.Usage {
	out := base
	out.InputTokens += live.InputTokens
	out.OutputTokens += live.OutputTokens
	out.TotalTokens += live.TotalTokens
	out.RequestBytes += live.RequestBytes
	out.ResponseBytes += live.ResponseBytes
	out.DurationMs += live.DurationMs
	out.EnergyKWh += live.EnergyKWh
	out.Cost += live.Cost
	if live.CostKnown {
		out.CostKnown = true
		out.Currency = live.Currency
	}
	return out
}

// estimateLiveCost provides a provisional token/energy cost while a request
// is streaming before the provider reports exact usage.
func (s *session) estimateLiveCost(p core.Pricing) (float64, bool) {
	in, out := s.iterTXToks, s.iterRXToks
	if in == 0 && out == 0 {
		return 0, false
	}
	cost := 0.0
	if p.HasTokenPricing() {
		cost += (float64(in)*p.InputCost + float64(out)*p.OutputCost) / 1e6
	}
	if p.EnergyPriceKWh > 0 {
		var kwh float64
		if p.EnergyJPerToken > 0 {
			kwh = float64(in+out) * p.EnergyJPerToken / 3_600_000
		} else if p.PowerWatts > 0 && !s.busyStart.IsZero() {
			kwh = p.PowerWatts * time.Since(s.busyStart).Seconds() / 3_600_000
		}
		if kwh > 0 {
			cost += kwh * p.EnergyPriceKWh
		}
	}
	if cost == 0 && !p.HasTokenPricing() && p.EnergyPriceKWh == 0 {
		return 0, false
	}
	return cost, true
}

// displayUsage returns cumulative session usage plus current-run usage while
// busy (with a provisional streaming estimate until exact usage arrives).
func (s *session) displayUsage() core.Usage {
	u := s.usage
	if !s.busy {
		return u
	}
	u = addUsageForDisplay(u, s.liveUsage)
	if !s.liveUsage.CostKnown {
		if p, ok := s.pricing(); ok {
			if est, ok := s.estimateLiveCost(p); ok {
				u.Cost += est
				u.CostKnown = true
				if strings.TrimSpace(u.Currency) == "" {
					u.Currency = p.CurrencyOrDefault()
				}
			}
		}
	}
	return u
}

// costText returns the footer cost text only when a tariff/pricing is
// configured in settings; otherwise cost is omitted entirely.
func (s *session) costText() (string, bool) {
	p, ok := s.pricing()
	if !ok {
		return "", false
	}
	u := s.displayUsage()
	if !u.CostKnown {
		u.CostKnown = true
		u.Cost = 0
	}
	if strings.TrimSpace(u.Currency) == "" {
		u.Currency = p.CurrencyOrDefault()
	}
	return formatCost(u), true
}

func (s *session) footerCostFG() string {
	if s.displayUsage().CostKnown {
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

// footerModel returns the model label shown in the footer. Until setup is
// complete the built-in default model is not usable, so the footer must not
// present it as the active model.
func (s *session) footerModel() (string, string) {
	if s.setupIncomplete {
		return "not configured", s.theme.Warning
	}
	if strings.TrimSpace(s.modelRef) == "" {
		return "not configured", s.theme.Warning
	}
	return s.modelRef, s.theme.Prompt
}

// footerSegmentsWidth returns the visible width of plain footer segment text.
func footerSegmentsWidth(segs []footerSegment) int {
	width := 0
	for _, seg := range segs {
		width += markdown.VisibleWidth(seg.text)
	}
	return width
}

// tokenUsageSegments renders the session token counters with muted arrows
// and text values (REQ-TUI-004).
func (s *session) tokenUsageSegments(u core.Usage) []footerSegment {
	return []footerSegment{
		{" ↑", s.theme.Muted}, {formatTokenCount(u.InputTokens), s.theme.Text},
		{" ↓", s.theme.Muted}, {formatTokenCount(u.OutputTokens), s.theme.Text},
	}
}

// byteUsageSegments renders the LLM byte counters with muted labels and text
// values (REQ-TUI-004).
func (s *session) byteUsageSegments(u core.Usage) []footerSegment {
	return []footerSegment{
		{" tx:", s.theme.Muted}, {bytesize.Format(int64(u.RequestBytes)), s.theme.Text},
		{" rx:", s.theme.Muted}, {bytesize.Format(int64(u.ResponseBytes)), s.theme.Text},
	}
}

func (s *session) workingSpinnerFrame() string {
	frames := [...]string{"⠋", "⠙", "⠹", "⠸", "⠼", "⠴", "⠦", "⠧", "⠇", "⠏"}
	return frames[s.spinner%len(frames)]
}

// minillmDownloadFooter renders the active we/minillm model download status.
func (s *session) minillmDownloadFooter(cols int) string {
	status := "downloading we/minillm model"
	if s.minillmProgress != "" {
		status = s.minillmProgress
	}
	if s.minillmRun != nil && s.minillmRun.ctx.Err() != nil {
		status = "cancelling we/minillm model download"
	} else {
		status += " · Ctrl+C cancels"
	}
	return markdown.Truncate(s.renderFooterLine([]footerSegment{{s.workingSpinnerFrame() + " " + status, s.theme.Accent}}), cols)
}

func (s *session) compactionFooter(cols int) string {
	status := s.tr("compact.working")
	if s.compacting.ctx.Err() != nil {
		status = s.tr("compact.cancelling")
	} else {
		keys := defaultKeybindings["app.interrupt"]
		if s.bindings != nil && s.bindings.Bindings != nil {
			keys = s.bindings.Bindings["app.interrupt"]
		}
		if len(keys) > 0 {
			status += " " + s.tr("compact.cancel_hint", formatKeyHint(keys[0]))
		}
	}
	return markdown.Truncate(s.renderFooterLine([]footerSegment{{s.workingSpinnerFrame() + " " + status, s.theme.Accent}}), cols)
}

// fullFooterLines builds the two-line 80x24+ footer with semantic colors from
// the active theme (labels muted, values highlighted; status-specific colors).
// Self-describing values are shown without labels: path (branch), model,
// context, and cost; sess:/think:/perm:/sub: and byte labels remain
// explicit; input/output tokens use pi-style arrows (↑ input, ↓ output).
func (s *session) fullFooterLines(cols int) []string {
	s.subBadgeRow, s.subBadgeCol, s.subBadgeWidth = 0, 0, 0
	s.subBadgeFooterLine = 0
	ctxText := s.contextUsageText()
	path := s.footerWorkDir()
	branch := strings.TrimSpace(s.gitBranch())
	modelText, modelFG := s.footerModel()
	line1Segs := []footerSegment{{path, s.theme.Header}}
	if branch != "" {
		line1Segs = append(line1Segs,
			footerSegment{" (", s.theme.Muted},
			footerSegment{branch, s.theme.Success},
			footerSegment{")", s.theme.Muted},
		)
	}
	line1Segs = append(line1Segs,
		footerSegment{" ", s.theme.Muted}, footerSegment{modelText, modelFG},
		footerSegment{" ", s.theme.Muted}, footerSegment{ctxText, s.theme.Text},
	)
	if markerSegs := s.redactionMarkerSegments(); len(markerSegs) > 0 {
		if footerSegmentsWidth(line1Segs)+footerSegmentsWidth(markerSegs) <= cols {
			line1Segs = append(line1Segs, markerSegs...)
		}
	}
	line1 := s.renderFooterLine(line1Segs)
	badgeCol := 0
	badgeWidth := 0
	subBadgeSegs := func(running, total int) []footerSegment {
		valueFG := s.theme.Text
		if running > 0 {
			valueFG = s.theme.Accent
		}
		return []footerSegment{
			{" sub:", s.theme.Muted},
			{fmt.Sprintf("%d/%d", running, total), valueFG},
		}
	}
	var line2 string
	switch {
	case s.picker != "":
		line2 = s.renderFooterLine([]footerSegment{{"Up/Down select, Enter confirm, Esc cancel", s.theme.Prompt}})
	case s.pendingRedaction != nil:
		line2 = s.renderFooterLine([]footerSegment{{redactionFooterHint(s.redactionStage), s.theme.Warning}})
	case s.pendingApproval != nil:
		text := s.approvalFooterHint(s.pendingApproval.req)
		line2 = s.renderFooterLine([]footerSegment{{text, s.theme.Warning}})
	case s.busy:
		frame := s.workingSpinnerFrame()
		prefix := fmt.Sprintf("%s Working", frame)
		if !s.providerRetryAt.IsZero() {
			prefix = frame + " " + s.providerRetryStatus(s.providerRetryAt, true)
		} else if s.retryTotal > 0 {
			prefix = fmt.Sprintf("%s Retrying (%d/%d) in %s... (Esc to cancel)", frame, s.retryAttempt, s.retryTotal, s.retryDelay.Round(time.Second))
		}
		u := s.displayUsage()
		segs := []footerSegment{{prefix, s.theme.Accent}}
		if rate := s.tokenRateText(time.Now()); rate != "" {
			segs = append(segs, footerSegment{" " + rate, s.theme.Text})
		}
		segs = append(segs, s.tokenUsageSegments(u)...)
		segs = append(segs, s.byteUsageSegments(u)...)
		// Session cost stays on line 2 in both modes (REQ-TUI-029): the
		// same cumulative value, live-updated while busy, fit-or-drop.
		if cost, ok := s.costText(); ok {
			costSegs := []footerSegment{{" ", s.theme.Muted}, {cost, s.footerCostFG()}}
			if footerSegmentsWidth(segs)+footerSegmentsWidth(costSegs) <= cols {
				segs = append(segs, costSegs...)
			}
		}
		abortSeg := footerSegment{" [Esc abort]", s.theme.Text}
		if !s.providerRetryAt.IsZero() {
			abortSeg.text = ""
		}
		total := s.activeSubagentCount()
		if total > 0 {
			badge := subBadgeSegs(s.subagentRunningCount(), total)
			bw := footerSegmentsWidth(badge)
			aw := markdown.VisibleWidth(abortSeg.text)
			if footerSegmentsWidth(segs)+bw+aw <= cols {
				badgeCol = footerSegmentsWidth(segs) + 1
				badgeWidth = bw
				segs = append(segs, badge...)
			}
		}
		segs = append(segs, abortSeg)
		line2 = s.renderFooterLine(segs)
	default:
		rules := s.ruleCount()
		rulesFG := s.theme.Success
		if rules > 0 {
			rulesFG = s.theme.Warning
		}
		u := s.displayUsage()
		segs := []footerSegment{
			{"sess:", s.theme.Muted}, {s.sessionShort(), s.theme.Accent},
		}
		segs = append(segs, s.tokenUsageSegments(u)...)
		if u.RequestBytes > 0 || u.ResponseBytes > 0 {
			segs = append(segs, s.byteUsageSegments(u)...)
		}
		if cost, ok := s.costText(); ok {
			segs = append(segs, footerSegment{" ", s.theme.Muted}, footerSegment{cost, s.footerCostFG()})
		}
		segs = append(segs,
			footerSegment{" ", s.theme.Muted}, footerSegment{string(s.mode), s.footerModeFG()},
			footerSegment{" think:", s.theme.Muted}, footerSegment{s.thinking, s.footerThinkingFG()},
			footerSegment{" perm:", s.theme.Muted}, footerSegment{fmt.Sprintf("%d", rules), rulesFG},
		)
		total := s.activeSubagentCount()
		if total > 0 {
			valueFG := s.theme.Text
			if s.subagentRunningCount() > 0 {
				valueFG = s.theme.Accent
			}
			badge := []footerSegment{
				{" sub:", s.theme.Muted},
				{fmt.Sprintf("%d", total), valueFG},
			}
			if footerSegmentsWidth(segs)+footerSegmentsWidth(badge) <= cols {
				badgeCol = footerSegmentsWidth(segs) + 1
				badgeWidth = footerSegmentsWidth(badge)
				segs = append(segs, badge...)
			}
		}
		line2 = s.renderFooterLine(segs)
	}
	line1Wrapped := markdown.Wrap(line1, cols)
	line2Wrapped := markdown.Wrap(line2, cols)
	if badgeWidth > 0 {
		s.subBadgeFooterLine = len(line1Wrapped)
		s.subBadgeCol = badgeCol
		s.subBadgeWidth = badgeWidth
	}
	lines := append(line1Wrapped, line2Wrapped...)
	return footerResetLines(lines, s.colors)
}

// compactFooterLines builds the adaptive single-line footer for small
// terminals with semantic colors. The context suffix is appended uniformly
// in every state when the line with it still fits cols.
func (s *session) compactFooterLines(cols, rows int) []string {
	s.subBadgeRow, s.subBadgeCol, s.subBadgeWidth = 0, 0, 0
	s.subBadgeFooterLine = 0
	var line string
	switch {
	case s.picker != "":
		line = s.renderFooterLine(s.withCompactCtx(cols, []footerSegment{{"Up/Down Enter Esc", s.theme.Prompt}}))
	case s.pendingRedaction != nil:
		line = s.renderFooterLine(s.withCompactCtx(cols, []footerSegment{{redactionFooterHint(s.redactionStage), s.theme.Warning}}))
	case s.pendingApproval != nil:
		line = s.renderFooterLine(s.withCompactCtx(cols, []footerSegment{{s.approvalFooterHint(s.pendingApproval.req), s.theme.Warning}}))
	case s.busy:
		frame := s.workingSpinnerFrame()
		prefix := fmt.Sprintf("%s Working", frame)
		if !s.providerRetryAt.IsZero() {
			prefix = frame + " " + s.providerRetryStatus(s.providerRetryAt, true)
		} else if s.retryTotal > 0 {
			prefix = fmt.Sprintf("%s Retrying (%d/%d) in %s...", frame, s.retryAttempt, s.retryTotal, s.retryDelay.Round(time.Second))
		}
		u := s.displayUsage()
		segs := []footerSegment{{prefix, s.theme.Accent}}
		if rate := s.tokenRateText(time.Now()); rate != "" {
			segs = append(segs, footerSegment{" " + rate, s.theme.Text})
		}
		segs = append(segs, s.tokenUsageSegments(u)...)
		line = s.renderFooterLine(s.withCompactCtx(cols, segs))
	default:
		line = s.renderFooterLine(s.compactFooterSegments(cols, rows))
	}
	return []string{markdown.Truncate(line, cols)}
}

// withCompactCtx appends the redaction marker when it does not displace the
// unified context suffix, then the context suffix when it fits in cols;
// fields that do not fit are dropped (fit-or-drop).
func (s *session) withCompactCtx(cols int, segs []footerSegment) []footerSegment {
	ctx := []footerSegment{{" ", s.theme.Muted}, {s.contextUsageText(), s.theme.Text}}
	ctxW := footerSegmentsWidth(ctx)
	width := footerSegmentsWidth(segs)
	if marker := s.redactionMarkerSegments(); len(marker) > 0 {
		markerW := footerSegmentsWidth(marker)
		if width+markerW+ctxW <= cols || (width+ctxW > cols && width+markerW <= cols) {
			segs = append(segs, marker...)
			width += markerW
		}
	}
	if width+ctxW <= cols {
		return append(segs, ctx...)
	}
	return segs
}

// footerModeShort returns the compact mode label used in the small-terminal
// footer; the full footer keeps the canonical mode value.
func footerModeShort(mode core.PermissionMode) string {
	switch mode {
	case core.PermissionAcceptEdits:
		return "accept"
	case core.PermissionFullAccess:
		return "full"
	default:
		return string(mode)
	}
}

// footerSegmentsPlain concatenates footer segments without ANSI styling.
func footerSegmentsPlain(segs []footerSegment) string {
	var b strings.Builder
	for _, seg := range segs {
		b.WriteString(seg.text)
	}
	return b.String()
}

// EOF: "footer.go"
