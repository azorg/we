// File: "timeline.go"

package mermaid

import (
	"fmt"
	"math"
	"strings"
)

// timelineRow is one output row of a timeline.
type timelineRow struct {
	// period is the period cell, blank on continuations.
	period string

	// event is the event text.
	event string

	// section marks a section header row.
	section bool
}

// timelineClean trims and truncates a timeline cell.
func timelineClean(s string) string {
	return fitLabel(decodeHTMLEntities(strings.TrimSpace(s)), MAX_LABEL)
}

// parseTimeline parses a timeline source.
func parseTimeline(src string) (title *string, rows []timelineRow, warnings []string, ok bool) {
	statements := statementsOf(src)
	if headerKind(statements) != "timeline" {
		return nil, nil, nil, false
	}
	truncated := false
	lastPeriod := false
	for _, st := range statements[1:] {
		if len(rows) >= MAX_EDGES {
			truncated = true
			break
		}
		first := ""
		if w := words(st); len(w) > 0 {
			first = strings.ToLower(w[0])
		}
		lowerSt := strings.ToLower(st)
		if first == "title" {
			idx := strings.Index(lowerSt, "title")
			title = nonEmpty(strings.TrimSpace(st[idx+5:]))
			continue
		}
		if first == "section" {
			idx := strings.Index(lowerSt, "section")
			name := strings.TrimSpace(st[idx+7:])
			rows = append(rows, timelineRow{period: "", event: timelineClean(name), section: true})
			lastPeriod = false
			continue
		}
		rawParts := strings.Split(st, ":")
		parts := make([]string, len(rawParts))
		for i, p := range rawParts {
			parts[i] = timelineClean(p)
		}
		period := parts[0]
		parts = parts[1:]
		if period == "" && len(parts) > 0 && lastPeriod {
			for _, event := range parts {
				rows = append(rows, timelineRow{period: "", event: event})
			}
			continue
		}
		if period != "" && len(parts) == 0 {
			rows = append(rows, timelineRow{period: period, event: ""})
			lastPeriod = true
			continue
		}
		bad := period == ""
		for _, p := range parts {
			if p == "" {
				bad = true
			}
		}
		if bad {
			warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
			continue
		}
		for i, event := range parts {
			p := ""
			if i == 0 {
				p = period
			}
			rows = append(rows, timelineRow{period: p, event: event})
		}
		lastPeriod = true
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("diagram truncated: event cap (%d) reached", MAX_EDGES))
	}
	if len(rows) == 0 {
		return nil, nil, nil, false
	}
	return title, rows, warnings, true
}

// layoutTimeline renders a timeline as a vertical list.
func layoutTimeline(src string) (*Canvas, []string, bool) {
	title, rows, warnings, ok := parseTimeline(src)
	if !ok {
		return nil, nil, false
	}
	periodW := 0
	for _, r := range rows {
		if r.section {
			continue
		}
		if w := stringWidth(r.period); w > periodW {
			periodW = w
		}
	}
	top := 0
	if title != nil {
		top = 1
	}
	width := 0
	if title != nil {
		width = stringWidth(*title) + 6
	}
	for _, r := range rows {
		w := periodW + 3 + stringWidth(r.event)
		if r.section {
			w = stringWidth(r.event)
		}
		if w > width {
			width = w
		}
	}
	canvas := newCanvas(width, top+len(rows))
	if title != nil {
		t := " " + *title + " "
		x := int(math.Floor(float64(width-stringWidth(t)-4) / 2))
		if x < 0 {
			x = 0
		}
		drawText(canvas, "──", x, 0, rcEdge)
		drawText(canvas, t, x+2, 0, rcTitle)
		drawText(canvas, "──", x+2+stringWidth(t), 0, rcEdge)
	}
	for i, row := range rows {
		y := top + i
		if row.section {
			drawText(canvas, row.event, 0, y, rcTitle)
			continue
		}
		drawText(canvas, row.period, 0, y, rcText)
		if row.event == "" {
			continue
		}
		drawText(canvas, "─", periodW+1, y, rcEdge)
		drawText(canvas, row.event, periodW+3, y, rcEdgeLabel)
	}
	return canvas, warnings, true
}

// EOF: "timeline.go"
