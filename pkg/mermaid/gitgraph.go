// File: "gitgraph.go"

package mermaid

import (
	"fmt"
	"regexp"
	"strings"
)

// gitCommit is one commit on a branch lane.
type gitCommit struct {
	// lane is the branch lane index.
	lane int

	// id is the commit id text.
	id string

	// tag is the optional tag text.
	tag *string

	// mergeFrom is the merged lane index, or -1.
	mergeFrom int
}

// gitAttrs are the parsed commit/merge attributes.
type gitAttrs struct {
	// id is the optional commit id.
	id *string

	// tag is the optional tag.
	tag *string
}

// gitAttrRe matches `id: "x"` and `tag: "v1"` attribute pairs.
var gitAttrRe = regexp.MustCompile(`(?i)(id|tag)\s*:\s*"([^"]*)"`)

// commitAttrs parses trailing `id: "x" tag: "v1"` pairs.
func commitAttrs(rest string) gitAttrs {
	var out gitAttrs
	for _, m := range gitAttrRe.FindAllStringSubmatch(rest, -1) {
		value := fitLabel(cleanLabel(m[2]), MAX_LABEL)
		switch strings.ToLower(m[1]) {
		case "id":
			v := value
			out.id = &v
		case "tag":
			v := value
			out.tag = &v
		}
	}
	return out
}

// nameToken parses the first branch-name token; quotes keep spaces/keywords.
func nameToken(rest string) (*string, string) {
	if strings.HasPrefix(rest, `"`) {
		close := strings.Index(rest[1:], `"`)
		if close != -1 {
			name := rest[1 : 1+close]
			return &name, rest[2+close:]
		}
	}
	w := words(rest)
	if len(w) == 0 {
		return nil, rest
	}
	name := w[0]
	return &name, rest[len(w[0]):]
}

// parseGitGraph parses a gitGraph source.
func parseGitGraph(src string) (branches []string, commits []gitCommit, forkAt []int, warnings []string, ok bool) {
	statements := statementsOf(src)
	kind := headerKind(statements)
	if kind != "gitgraph" && kind != "gitgraph:" {
		return nil, nil, nil, nil, false
	}
	branches = []string{"main"}
	forkAt = []int{-1}
	heads := []int{-1}
	cur := 0
	auto := 0
	truncated := false
	for _, st := range statements[1:] {
		if len(commits) >= MAX_EDGES {
			truncated = true
			break
		}
		w := words(st)
		first := ""
		firstLen := 0
		if len(w) > 0 {
			first = strings.ToLower(w[0])
			firstLen = len(w[0])
		}
		rest := strings.TrimSpace(st[firstLen:])
		switch first {
		case "commit":
			attrs := commitAttrs(rest)
			heads[cur] = len(commits)
			id := ""
			if attrs.id != nil {
				id = *attrs.id
			} else {
				id = fmt.Sprintf("c%d", auto)
				auto++
			}
			commits = append(commits, gitCommit{lane: cur, id: id, tag: attrs.tag, mergeFrom: -1})
		case "branch":
			name, _ := nameToken(rest)
			fork := heads[cur]
			if fork == -1 {
				fork = forkAt[cur]
			}
			if name == nil || containsString(branches, *name) || fork == -1 {
				warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
				continue
			}
			branches = append(branches, *name)
			forkAt = append(forkAt, fork)
			heads = append(heads, -1)
			cur = len(branches) - 1
		case "checkout", "switch":
			name, _ := nameToken(rest)
			lane := -1
			if name != nil {
				lane = indexString(branches, *name)
			}
			if lane == -1 {
				warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
				continue
			}
			cur = lane
		case "merge":
			name, after := nameToken(rest)
			lane := -1
			if name != nil {
				lane = indexString(branches, *name)
			}
			if lane == -1 || lane == cur {
				warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
				continue
			}
			attrs := commitAttrs(after)
			heads[cur] = len(commits)
			id := ""
			if attrs.id != nil {
				id = *attrs.id
			}
			commits = append(commits, gitCommit{lane: cur, id: id, tag: attrs.tag, mergeFrom: lane})
		case "cherry-pick":
			attrs := commitAttrs(rest)
			heads[cur] = len(commits)
			id := ""
			if attrs.id == nil {
				id = fmt.Sprintf("c%d", auto)
				auto++
			} else {
				id = "⟲ " + *attrs.id
			}
			commits = append(commits, gitCommit{lane: cur, id: id, tag: attrs.tag, mergeFrom: -1})
		default:
			warnings = append(warnings, `dropped, unreadable statement: "`+st+`"`)
		}
	}
	if truncated {
		warnings = append(warnings, fmt.Sprintf("diagram truncated: commit cap (%d) reached", MAX_EDGES))
	}
	if len(commits) == 0 {
		return nil, nil, nil, nil, false
	}
	return branches, commits, forkAt, warnings, true
}

// containsString reports whether list contains s.
func containsString(list []string, s string) bool {
	return indexString(list, s) != -1
}

// indexString returns the index of s in list, or -1.
func indexString(list []string, s string) int {
	for i, v := range list {
		if v == s {
			return i
		}
	}
	return -1
}

// gitRowKind selects the git graph row type.
type gitRowKind int

// Git graph row kinds.
const (
	gitCommitRow gitRowKind = iota
	gitOpenRow
	gitCloseRow
)

// gitRow is one row of the git graph layout.
type gitRow struct {
	// kind is the row kind.
	kind gitRowKind

	// at is the commit index for commit rows.
	at int

	// parent and lane are the lane indices for open/close rows.
	parent int

	// lane is the child/merged lane.
	lane int
}

// layoutGitGraph renders a gitGraph as commit lanes.
func layoutGitGraph(src string) (*Canvas, []string, bool) {
	branches, commits, forkAt, warnings, ok := parseGitGraph(src)
	if !ok {
		return nil, nil, false
	}
	headOf := map[int]int{}
	for i, c := range commits {
		headOf[c.lane] = i
	}
	var rows []gitRow
	used := make([]bool, len(branches))
	for lane := range branches {
		found := lane == 0
		if !found {
			for _, c := range commits {
				if c.lane == lane || c.mergeFrom == lane {
					found = true
					break
				}
			}
		}
		used[lane] = found
	}
	for i := len(commits) - 1; i >= 0; i-- {
		c := commits[i]
		rows = append(rows, gitRow{kind: gitCommitRow, at: i})
		if c.mergeFrom != -1 {
			rows = append(rows, gitRow{kind: gitOpenRow, parent: c.lane, lane: c.mergeFrom})
		}
		for lane := len(branches) - 1; lane > 0; lane-- {
			if forkAt[lane] == i-1 && used[lane] {
				rows = append(rows, gitRow{kind: gitCloseRow, parent: commits[i-1].lane, lane: lane})
			}
		}
	}
	laneX := func(lane int) int { return lane * 2 }
	graphW := len(branches) * 2
	type labelPart struct {
		text string
		role roleCode
	}
	labels := make([][]labelPart, len(rows))
	maxPartsW := 0
	for i, row := range rows {
		if row.kind != gitCommitRow {
			continue
		}
		c := commits[row.at]
		var parts []labelPart
		if c.id != "" {
			parts = append(parts, labelPart{c.id, rcText})
		}
		if h, ok := headOf[c.lane]; ok && h == row.at {
			parts = append(parts, labelPart{"(" + branches[c.lane] + ")", rcEdgeLabel})
		}
		if c.tag != nil {
			parts = append(parts, labelPart{"[" + *c.tag + "]", rcEdgeLabel})
		}
		if c.mergeFrom != -1 {
			parts = append(parts, labelPart{"⇐ " + branches[c.mergeFrom], rcEdgeLabel})
		}
		labels[i] = parts
		w := -1
		for _, p := range parts {
			w += stringWidth(p.text) + 1
		}
		if w > maxPartsW {
			maxPartsW = w
		}
	}
	width := graphW + maxInt(1, maxPartsW)
	canvas := newCanvas(width, len(rows))
	live := map[int]bool{}
	for y, row := range rows {
		if row.kind == gitCommitRow {
			c := commits[row.at]
			live[c.lane] = true
			for lane := len(branches) - 1; lane >= 0; lane-- {
				if live[lane] && lane != c.lane {
					canvas.addBits(laneX(lane), y, U|D, rcEdge)
				}
			}
			canvas.set(laneX(c.lane), y, "●", rcEdge)
			x := graphW
			for _, part := range labels[y] {
				drawText(canvas, part.text, x, y, part.role)
				x += stringWidth(part.text) + 1
			}
			continue
		}
		parent, lane := row.parent, row.lane
		rejoins := row.kind == gitOpenRow && live[lane]
		if row.kind == gitOpenRow {
			live[lane] = true
		}
		for l := range live {
			if l != parent && l != lane {
				canvas.addBits(laneX(l), y, U|D, rcEdge)
			}
		}
		if row.kind == gitOpenRow {
			canvas.addBits(laneX(parent), y, U|D, rcEdge)
		} else {
			bits := D
			if live[parent] {
				bits |= U
			}
			canvas.addBits(laneX(parent), y, bits, rcEdge)
		}
		live[parent] = true
		canvas.segH(y, laneX(parent), laneX(lane))
		bits := U
		if row.kind == gitOpenRow {
			bits = D
		}
		if rejoins {
			bits |= U
		}
		canvas.addBits(laneX(lane), y, bits, rcEdge)
		if row.kind == gitCloseRow {
			delete(live, lane)
		}
	}
	canvas.finalizeMask()
	return canvas, warnings, true
}

// EOF: "gitgraph.go"
