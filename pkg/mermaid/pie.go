// File: "pie.go"

package mermaid

import (
	"fmt"
	"math"
	"strconv"
	"strings"
)

// BAR_W is the full-scale bar width in columns.
const BAR_W = 20

// eighths are the fractional block glyphs refining a bar below one cell.
var eighths = []string{"", "▏", "▎", "▍", "▌", "▋", "▊", "▉"}

// pieSlice is one parsed pie slice.
type pieSlice struct {
	// label is the slice label.
	label string

	// value is the slice value.
	value float64
}

// pieRow is a slice with its computed share and suffix.
type pieRow struct {
	// pieSlice is the underlying slice.
	pieSlice

	// share is the fraction of the total.
	share float64

	// suffix is the percentage and optional data column text.
	suffix string
}

// parsePie parses a pie diagram source.
func parsePie(src string) (title *string, slices []pieSlice, showData bool, warnings []string, ok bool) {
	statements := statementsOf(src)
	if headerKind(statements) != "pie" {
		return nil, nil, false, nil, false
	}
	head := words(statements[0])
	for _, w := range head {
		if strings.ToLower(w) == "showdata" {
			showData = true
		}
	}
	inlineTitle := -1
	for i, w := range head {
		if strings.ToLower(w) == "title" {
			inlineTitle = i
			break
		}
	}
	if inlineTitle != -1 && inlineTitle+1 < len(head) {
		title = nonEmpty(strings.Join(head[inlineTitle+1:], " "))
	}
	truncated := false
	for _, st := range statements[1:] {
		lowerSt := strings.ToLower(st)
		if first := words(st); len(first) > 0 && strings.ToLower(first[0]) == "title" {
			idx := strings.Index(lowerSt, "title")
			title = nonEmpty(strings.TrimSpace(st[idx+5:]))
			continue
		}
		slice, parsed := parsePieSlice(st)
		if !parsed {
			warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
			continue
		}
		if len(slices) >= MAX_NODES {
			truncated = true
			break
		}
		slices = append(slices, slice)
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("diagram truncated: slice cap (%d) reached", MAX_NODES))
	}
	if len(slices) == 0 {
		return nil, nil, false, nil, false
	}
	return title, slices, showData, warnings, true
}

// parsePieSlice parses `"Label" : 42.5`.
func parsePieSlice(st string) (pieSlice, bool) {
	chars := []rune(st)
	quoted := quoteMask(chars)
	colon := -1
	for i, c := range chars {
		if c == ':' && !quoted[i] {
			colon = i
			break
		}
	}
	if colon == -1 {
		return pieSlice{}, false
	}
	label := fitLabel(cleanLabel(string(chars[:colon])), 24)
	raw := strings.TrimSpace(string(chars[colon+1:]))
	value := 0.0
	if raw != "" {
		parsed, err := strconv.ParseFloat(raw, 64)
		if err != nil {
			return pieSlice{}, false
		}
		value = parsed
	}
	if label == "" || math.IsNaN(value) || math.IsInf(value, 0) || value < 0 {
		return pieSlice{}, false
	}
	return pieSlice{label: label, value: value}, true
}

// jsNumber formats a float64 like JavaScript template interpolation.
func jsNumber(v float64) string {
	if v == math.Trunc(v) && math.Abs(v) < 1e21 {
		return strconv.FormatFloat(v, 'f', -1, 64)
	}
	return strconv.FormatFloat(v, 'f', -1, 64)
}

// layoutPie renders a pie diagram as a labelled bar list.
func layoutPie(src string) (*Canvas, []string, bool) {
	title, slices, showData, warnings, ok := parsePie(src)
	if !ok {
		return nil, nil, false
	}
	labelW := 0
	for _, s := range slices {
		if w := stringWidth(s.label); w > labelW {
			labelW = w
		}
	}
	total := 0.0
	for _, s := range slices {
		total += s.value
	}
	rows := make([]pieRow, len(slices))
	maxSuffix := 0
	for i, s := range slices {
		share := 0.0
		if total != 0 {
			share = s.value / total
		}
		pct := fmt.Sprintf("%d%%", jsRound(share*100))
		for len(pct) < 4 {
			pct = " " + pct
		}
		data := ""
		if showData {
			data = "  (" + jsNumber(s.value) + ")"
		}
		suffix := pct + data
		if w := stringWidth(suffix); w > maxSuffix {
			maxSuffix = w
		}
		rows[i] = pieRow{pieSlice: s, share: share, suffix: suffix}
	}
	barX := labelW + 2
	suffixX := barX + BAR_W + 1
	width := suffixX + maxSuffix
	top := 0
	if title != nil {
		top = 1
	}
	canvas := newCanvas(width, top+len(rows))
	if title != nil {
		tx := (width - stringWidth(*title)) / 2
		if tx < 0 {
			tx = 0
		}
		drawText(canvas, *title, tx, 0, rcTitle)
	}
	for i, row := range rows {
		y := top + i
		drawText(canvas, row.label, 0, y, rcText)
		count := jsRound(row.share * BAR_W * 8)
		bar := strings.Repeat("█", count/8) + eighths[count%8]
		if bar == "" && row.value > 0 {
			bar = "▏"
		}
		drawText(canvas, bar, barX, y, rcEdge)
		drawText(canvas, strings.Repeat("░", BAR_W-stringWidth(bar)), barX+stringWidth(bar), y, rcBorder)
		drawText(canvas, row.suffix, suffixX, y, rcEdgeLabel)
	}
	return canvas, warnings, true
}

// EOF: "pie.go"
