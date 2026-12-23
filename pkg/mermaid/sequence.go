// File: "sequence.go"

package mermaid

import (
	"fmt"
	"strings"
	"unicode"
)

// seqOp is one sequence message operator.
type seqOp struct {
	// op is the operator text.
	op string

	// dashed marks a dashed arrow.
	dashed bool

	// head is the arrowhead kind.
	head seqHead
}

// seqOps are the message operators, longest-first.
var seqOps = []seqOp{
	{"-->>", true, seqArrow},
	{"->>", false, seqArrow},
	{"--x", true, seqCross},
	{"-x", false, seqCross},
	{"--)", true, seqArrow},
	{"-)", false, seqArrow},
	{"-->", true, seqArrow},
	{"->", false, seqArrow},
}

// MAX_SEQ_OP is the longest sequence operator length.
const MAX_SEQ_OP = 4

// seqNote is a parsed note statement.
type seqNote struct {
	// text is the note text.
	text string

	// anchor is where the note sits.
	anchor noteAnchor
}

// parseSequence parses a sequenceDiagram source.
func parseSequence(src string) *Sequence {
	statements := statementsOf(src)
	if headerKind(statements) != "sequencediagram" {
		return nil
	}
	seq := newSequence()
	autonumber := false
	msgCount := 0
	var blocks []bool
	ignored := map[string]bool{
		"create": true, "destroy": true, "title": true, "acctitle": true,
		"accdescr": true, "links": true, "link": true, "properties": true,
	}
	blockKeywords := map[string]bool{
		"loop": true, "alt": true, "opt": true, "par": true, "critical": true,
		"break": true, "else": true, "and": true, "option": true,
	}
	continueKeywords := map[string]bool{"else": true, "and": true, "option": true}

	for _, st := range statements[1:] {
		first := firstWord(st)
		lower := asciiLower(first)
		switch {
		case lower == "participant" || lower == "actor":
			rest := strings.TrimSpace(st[len(first):])
			if rest == "" {
				seq.drop(st)
			} else if as := splitOnce(rest, " as "); as != nil {
				label := cleanLabel(as[1])
				seq.participant(strings.TrimSpace(as[0]), &label)
			} else {
				seq.participant(rest, nil)
			}
		case lower == "autonumber":
			autonumber = true
		case lower == "activate" || lower == "deactivate":
			who, ok := seq.Index[strings.TrimSpace(st[len(first):])]
			if ok && len(seq.Items) > 0 {
				if lower == "activate" {
					seq.activate(who, len(seq.Items)-1)
				} else {
					seq.deactivate(who, len(seq.Items)-1)
				}
			}
		case ignored[lower]:
			// No layout meaning.
		case lower == "note":
			rest := strings.TrimSpace(st[len(first):])
			note, ok := parseSeqNote(rest, seq)
			if !ok {
				seq.drop(st)
			} else {
				text := note.text
				seq.pushItem(seqItem{kind: itemNote, text: &text, anchor: note.anchor})
			}
		case blockKeywords[lower]:
			continues := continueKeywords[lower]
			if !continues {
				blocks = append(blocks, true)
			}
			if !continues || (len(blocks) > 0 && blocks[len(blocks)-1]) {
				text := decodeHTMLEntities(st)
				seq.pushItem(seqItem{kind: itemDivider, text: &text})
			}
		case lower == "rect" || lower == "box":
			blocks = append(blocks, false)
		case lower == "end":
			if len(blocks) > 0 {
				last := blocks[len(blocks)-1]
				blocks = blocks[:len(blocks)-1]
				if last {
					text := "end"
					seq.pushItem(seqItem{kind: itemDivider, text: &text})
				}
			}
		default:
			msg, ok := parseSeqMessage(st, seq)
			if !ok {
				seq.drop(st)
				break
			}
			text := msg.text
			if autonumber {
				msgCount++
				if text == nil {
					t := fmt.Sprintf("%d.", msgCount)
					text = &t
				} else {
					t := fmt.Sprintf("%d. %s", msgCount, *text)
					text = &t
				}
			}
			item := len(seq.Items)
			seq.pushItem(seqItem{
				kind: itemMessage, from: msg.from, to: msg.to,
				text: text, dashed: msg.dashed, head: msg.head,
			})
			if len(seq.Items) == item+1 {
				if strings.Contains(msg.marks, "+") {
					seq.activate(msg.to, item)
				}
				if strings.Contains(msg.marks, "-") {
					seq.deactivate(msg.from, item)
				}
			}
		}
		if seq.Truncated != "" {
			seq.Warnings = append(seq.Warnings, "diagram truncated: "+seq.Truncated)
			break
		}
	}
	if len(seq.Labels) == 0 {
		return nil
	}
	return seq
}

// parseSeqNote parses `over A,B : text` / `left of A : text` notes.
func parseSeqNote(rest string, seq *Sequence) (seqNote, bool) {
	lower := asciiLower(rest)
	var kind int
	var idsAndText string
	switch {
	case strings.HasPrefix(lower, "over "):
		kind = anchorOver
		idsAndText = rest[len("over "):]
	case strings.HasPrefix(lower, "left of "):
		kind = anchorLeft
		idsAndText = rest[len("left of "):]
	case strings.HasPrefix(lower, "right of "):
		kind = anchorRight
		idsAndText = rest[len("right of "):]
	default:
		return seqNote{}, false
	}
	split := splitOnce(idsAndText, ":")
	if split == nil {
		return seqNote{}, false
	}
	text := decodeHTMLEntities(strings.TrimSpace(split[1]))
	var parts []string
	for _, p := range strings.Split(split[0], ",") {
		if t := strings.TrimSpace(p); t != "" {
			parts = append(parts, t)
		}
	}
	if len(parts) == 0 {
		return seqNote{}, false
	}
	a, ok := seq.participant(parts[0], nil)
	if !ok {
		return seqNote{}, false
	}
	if kind != anchorOver {
		return seqNote{text: text, anchor: noteAnchor{kind: kind, at: a}}, true
	}
	b := a
	if len(parts) > 1 {
		second, ok := seq.participant(parts[1], nil)
		if !ok {
			return seqNote{}, false
		}
		b = second
	}
	return seqNote{text: text, anchor: noteAnchor{kind: anchorOver, from: minInt(a, b), to: maxInt(a, b)}}, true
}

// seqMessage is a parsed message statement.
type seqMessage struct {
	// from and to are the participant indices.
	from int

	// to is the target participant index.
	to int

	// text is the message text, nil when absent.
	text *string

	// dashed marks a dashed arrow.
	dashed bool

	// head is the arrowhead kind.
	head seqHead

	// marks are the leading +/- activation marks.
	marks string
}

// parseSeqMessage parses one message statement.
func parseSeqMessage(st string, seq *Sequence) (seqMessage, bool) {
	chars := []rune(st)
	found := -1
	foundOp := seqOp{}
	for pos := 0; pos < len(chars); pos++ {
		for _, op := range seqOps {
			if !runesHavePrefix(chars, pos, op.op) {
				continue
			}
			after := flowChar(chars, pos+len([]rune(op.op)))
			if (strings.HasSuffix(op.op, "x") || strings.HasSuffix(op.op, ")")) && (after == '-' || after == '>') {
				continue
			}
			found = pos
			foundOp = op
			break
		}
		if found != -1 {
			break
		}
	}
	if found == -1 {
		return seqMessage{}, false
	}
	fromID := strings.TrimSpace(string(chars[:found]))
	if fromID == "" {
		return seqMessage{}, false
	}
	afterOp := strings.TrimLeftFunc(string(chars[found+len([]rune(foundOp.op)):]), unicode.IsSpace)
	marksLen := 0
	for marksLen < len(afterOp) && (afterOp[marksLen] == '+' || afterOp[marksLen] == '-') {
		marksLen++
	}
	marks := afterOp[:marksLen]
	rest := afterOp[marksLen:]
	split := splitOnce(rest, ":")
	var toID string
	var text *string
	if split != nil {
		toID = strings.TrimSpace(split[0])
		text = nonEmpty(decodeHTMLEntities(strings.TrimSpace(split[1])))
	} else {
		toID = strings.TrimSpace(rest)
	}
	if toID == "" {
		return seqMessage{}, false
	}
	from, ok := seq.participant(fromID, nil)
	if !ok {
		return seqMessage{}, false
	}
	to, ok := seq.participant(toID, nil)
	if !ok {
		return seqMessage{}, false
	}
	return seqMessage{from: from, to: to, text: text, dashed: foundOp.dashed, head: foundOp.head, marks: marks}, true
}

// EOF: "sequence.go"
