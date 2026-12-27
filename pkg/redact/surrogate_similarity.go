// File: "surrogate_similarity.go"

package redact

import (
	"fmt"
	"math"
	"regexp"
	"strings"
)

// Surrogate invention probability priors (0..1) and scoring limits.
const (
	// surrogatePathPrior is the base invention probability for an unresolved
	// path-shaped surrogate (redacted-<index>-<hex> in a path).
	surrogatePathPrior = 0.85

	// surrogateInvalidPrior is the base invention probability for an
	// unresolved email or domain in the reserved .invalid zone. The .invalid
	// zone is common in documentation and tests, so correlation with issued
	// surrogates decides whether it crosses the blocking threshold.
	surrogateInvalidPrior = 0.30

	// surrogateSimilarityMaxInput caps the bytes compared by the edit-distance
	// similarity so a pathological tool argument cannot make the guard slow.
	surrogateSimilarityMaxInput = 256
)

// surrogateSegmentRE matches one generated path segment redacted-<index>-<hex>.
var surrogateSegmentRE = regexp.MustCompile(`^redacted-[0-9]+-[0-9a-fA-F]{4,}$`)

// SurrogateFinding is one unresolved surrogate-shaped value with its
// estimated invention probability in percent (0..100).
type SurrogateFinding struct {
	// Value is the surrogate-shaped token found in tool arguments.
	Value string

	// Probability is the estimated probability in percent that the model
	// invented the value instead of using what was issued to it.
	Probability int
}

// MarkIssuedSurrogates records surrogate-shaped values and known substitutions
// in text as presented to the model (system prompt, user input, tool results,
// tool definitions). Later unresolved surrogate-shaped values are correlated
// with this set to estimate whether the model invented them.
func (e *Engine) MarkIssuedSurrogates(text string) {
	if e == nil || text == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return
	}
	e.markIssuedSubstitutionsLocked(text)
	if e.issued == nil {
		e.issued = make(map[string]bool)
	}
	for _, f := range surrogateShapeMatches(text) {
		value := trimSurrogateValue(f.value)
		if value != "" {
			e.issued[value] = true
		}
	}
}

// MarkIssuedSubstitutions records only known substitution tokens present in
// text. It is used for replayed assistant messages, whose own invented
// surrogate-shaped literals must not be mistaken for values issued to the
// model by the runtime.
func (e *Engine) MarkIssuedSubstitutions(text string) {
	if e == nil || text == "" {
		return
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return
	}
	e.markIssuedSubstitutionsLocked(text)
}

// markIssuedSubstitutionsLocked adds the vault substitutions found in text to
// the issued set; the caller holds e.mu.
func (e *Engine) markIssuedSubstitutionsLocked(text string) {
	if text == "" || len(e.tokenTo) == 0 {
		return
	}
	if e.issued == nil {
		e.issued = make(map[string]bool)
	}
	for token := range e.tokenTo {
		if token != "" && strings.Contains(text, token) {
			e.issued[token] = true
		}
	}
}

// SurrogateSimilarity returns the best similarity in percent (0..100) between
// value and surrogate-shaped values previously issued to the model. It is the
// correlation step used by SurrogateInventionProbability.
func (e *Engine) SurrogateSimilarity(value string) int {
	if e == nil || value == "" {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled || len(e.issued) == 0 {
		return 0
	}
	value = trimSurrogateValue(value)
	if value == "" {
		return 0
	}
	return probabilityPercent(e.surrogateSimilarityScoreLocked(value))
}

// surrogateSimilarityScoreLocked returns the best similarity in [0,1] between
// value and issued surrogate-shaped values; the caller holds e.mu.
func (e *Engine) surrogateSimilarityScoreLocked(value string) float64 {
	if value == "" || len(e.issued) == 0 {
		return 0
	}
	if e.issued[value] {
		return 1
	}
	best := 0.0
	for issued := range e.issued {
		if issued == "" || issued == value {
			continue
		}
		if s := surrogatePairSimilarity(value, issued); s > best {
			best = s
			if best >= 1 {
				break
			}
		}
	}
	return best
}

// SurrogateInventionProbability returns an estimated probability in percent
// (0..100) that value was invented by the model rather than being a known
// substitution or a literal value previously presented to it. Known
// substitutions, allowlisted values and exact issued literals score 0.
func (e *Engine) SurrogateInventionProbability(value string) int {
	if e == nil || value == "" {
		return 0
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if !e.enabled {
		return 0
	}
	return e.surrogateInventionProbabilityLocked(trimSurrogateValue(value))
}

// surrogateInventionProbabilityLocked estimates invention probability in
// percent; the caller holds e.mu.
func (e *Engine) surrogateInventionProbabilityLocked(value string) int {
	if value == "" {
		return 0
	}
	if _, known := e.tokenTo[value]; known {
		return 0
	}
	if e.allowlist[value] || e.issued[value] {
		return 0
	}
	if _, ok := parsePathSurrogateShape(value); ok {
		sim := e.surrogateSimilarityScoreLocked(value)
		return probabilityPercent(surrogatePathPrior + (1-surrogatePathPrior)*sim)
	}
	if _, ok := parseInvalidSurrogateShape(value); ok {
		sim := e.surrogateSimilarityScoreLocked(value)
		return probabilityPercent(surrogateInvalidPrior + (1-surrogateInvalidPrior)*sim)
	}
	return 0
}

// probabilityPercent converts a [0,1] probability to rounded percent 0..100.
func probabilityPercent(p float64) int {
	if p <= 0 {
		return 0
	}
	if p >= 1 {
		return 100
	}
	return int(math.Round(p * 100))
}

// surrogatePathSegment is one parsed path segment.
type surrogatePathSegment struct {
	literal bool
	hidden  bool
	ext     string
	text    string
}

// surrogatePathShape captures the structure of a path containing at least one
// generated redacted-<index>-<hex> segment.
type surrogatePathShape struct {
	prefix        string
	sep           byte
	segments      []surrogatePathSegment
	trailing      bool
	skeleton      string
	nonEmpty      int
	surrogates    int
	hiddenMask    string
	extension     string
	literalJoined string
}

// parsePathSurrogateShape parses value into its generated-path structure. It
// returns false when the value is not path-shaped or contains no generated
// redacted-<index>-<hex> segment.
func parsePathSurrogateShape(value string) (surrogatePathShape, bool) {
	var shape surrogatePathShape
	if value == "" || strings.ContainsAny(value, "\r\n\t ") {
		return shape, false
	}
	prefix := ""
	sep := byte('/')
	rest := value
	switch {
	case strings.HasPrefix(rest, "~/"):
		prefix, sep, rest = "~/", '/', rest[2:]
	case strings.HasPrefix(rest, "./"):
		prefix, sep, rest = "./", '/', rest[2:]
	case len(rest) >= 3 && isASCIIAlpha(rest[0]) && rest[1] == ':' && (rest[2] == '\\' || rest[2] == '/'):
		prefix, sep, rest = rest[:3], rest[2], rest[3:]
	case strings.HasPrefix(rest, `\\`):
		prefix, sep, rest = `\\`, '\\', rest[2:]
	case strings.HasPrefix(rest, `\`):
		prefix, sep, rest = `\`, '\\', rest[1:]
	case strings.HasPrefix(rest, "/"):
		prefix, sep, rest = "/", '/', rest[1:]
	}
	if rest == "" {
		return shape, false
	}
	trailing := false
	if strings.HasSuffix(rest, string(sep)) {
		trailing = true
		rest = strings.TrimSuffix(rest, string(sep))
	}
	if rest == "" {
		return shape, false
	}
	rawSegments := strings.Split(rest, string(sep))
	lastNonEmpty := -1
	for i, raw := range rawSegments {
		if raw != "" {
			lastNonEmpty = i
		}
	}
	if lastNonEmpty < 0 {
		return shape, false
	}
	shape = surrogatePathShape{prefix: prefix, sep: sep, trailing: trailing}
	var skeletonParts []string
	var hidden strings.Builder
	var literals []string
	for i, raw := range rawSegments {
		if raw == "" {
			shape.segments = append(shape.segments, surrogatePathSegment{literal: true})
			skeletonParts = append(skeletonParts, "")
			hidden.WriteByte('0')
			continue
		}
		shape.nonEmpty++
		if raw == "." || raw == ".." {
			shape.segments = append(shape.segments, surrogatePathSegment{literal: true, text: raw})
			skeletonParts = append(skeletonParts, raw)
			hidden.WriteByte('0')
			literals = append(literals, raw)
			continue
		}
		isHidden := strings.HasPrefix(raw, ".")
		base := strings.TrimLeft(raw, ".")
		ext := ""
		if i == lastNonEmpty && !trailing {
			if dot := strings.LastIndexByte(base, '.'); dot > 0 && dot < len(base)-1 {
				ext = base[dot:]
				base = base[:dot]
			}
		}
		if surrogateSegmentRE.MatchString(base) {
			shape.surrogates++
			shape.segments = append(shape.segments, surrogatePathSegment{hidden: isHidden, ext: ext})
			seg := "S" + ext
			if isHidden {
				seg = "." + seg
			}
			skeletonParts = append(skeletonParts, seg)
			if i == lastNonEmpty {
				shape.extension = ext
			}
			if isHidden {
				hidden.WriteByte('1')
			} else {
				hidden.WriteByte('0')
			}
			continue
		}
		shape.segments = append(shape.segments, surrogatePathSegment{literal: true, text: raw})
		skeletonParts = append(skeletonParts, raw)
		hidden.WriteByte('0')
		literals = append(literals, raw)
	}
	if shape.surrogates == 0 {
		return surrogatePathShape{}, false
	}
	shape.skeleton = prefix + strings.Join(skeletonParts, string(sep))
	if trailing {
		shape.skeleton += string(sep)
	}
	shape.hiddenMask = hidden.String()
	shape.literalJoined = strings.Join(literals, "\x00")
	return shape, true
}

// isASCIIAlpha reports whether b is an ASCII letter.
func isASCIIAlpha(b byte) bool {
	return (b >= 'a' && b <= 'z') || (b >= 'A' && b <= 'Z')
}

// surrogateInvalidShape captures the structure of an email or domain in the
// reserved .invalid zone.
type surrogateInvalidShape struct {
	kind     string
	labels   int
	skeleton string
}

// parseInvalidSurrogateShape parses value into its .invalid email/domain
// structure. It returns false when value is not in the reserved zone.
func parseInvalidSurrogateShape(value string) (surrogateInvalidShape, bool) {
	var shape surrogateInvalidShape
	if value == "" || strings.ContainsAny(value, "\r\n\t ") {
		return shape, false
	}
	lower := strings.ToLower(value)
	if !strings.HasSuffix(lower, ".invalid") {
		return shape, false
	}
	kind := "domain"
	domain := value
	local := ""
	if at := strings.LastIndexByte(value, '@'); at >= 0 {
		if at == 0 || at == len(value)-1 {
			return shape, false
		}
		local = value[:at]
		domain = value[at+1:]
		kind = "email"
	}
	labels := strings.Split(domain, ".")
	if len(labels) < 2 {
		return shape, false
	}
	for i := 0; i < len(labels)-1; i++ {
		if labels[i] == "" {
			return shape, false
		}
	}
	if !strings.EqualFold(labels[len(labels)-1], "invalid") {
		return shape, false
	}
	var b strings.Builder
	if kind == "email" {
		b.WriteString(charClassSignature(local))
		b.WriteByte('@')
	}
	for i, label := range labels {
		if i > 0 {
			b.WriteByte('.')
		}
		if i == len(labels)-1 {
			b.WriteString("invalid")
			continue
		}
		b.WriteString(charClassSignature(label))
	}
	shape = surrogateInvalidShape{kind: kind, labels: len(labels), skeleton: b.String()}
	return shape, true
}

// charClassSignature renders the character-class/length signature of a token
// (for example a domain label), preserving class runs and lengths.
func charClassSignature(value string) string {
	var b strings.Builder
	for i := 0; i < len(value); {
		class := tokenCharClass(value[i])
		j := i + 1
		for j < len(value) && tokenCharClass(value[j]) == class {
			j++
		}
		fmt.Fprintf(&b, "%c%d", class, j-i)
		i = j
	}
	return b.String()
}

// tokenCharClass maps one byte to its signature class symbol.
func tokenCharClass(b byte) byte {
	switch {
	case b >= 'a' && b <= 'z':
		return 'a'
	case b >= 'A' && b <= 'Z':
		return 'A'
	case b >= '0' && b <= '9':
		return 'd'
	default:
		return b
	}
}

// surrogatePairSimilarity returns the similarity in [0,1] between two
// surrogate-shaped values of the same structural class.
func surrogatePairSimilarity(a, b string) float64 {
	if pa, oka := parsePathSurrogateShape(a); oka {
		if pb, okb := parsePathSurrogateShape(b); okb {
			return pathShapeSimilarity(a, b, pa, pb)
		}
		return 0
	}
	if ia, oka := parseInvalidSurrogateShape(a); oka {
		if ib, okb := parseInvalidSurrogateShape(b); okb {
			return invalidShapeSimilarity(a, b, ia, ib)
		}
	}
	return 0
}

// pathShapeSimilarity combines structural correspondence and lexical
// similarity of two generated-path shapes.
func pathShapeSimilarity(aValue, bValue string, a, b surrogatePathShape) float64 {
	structScore := 0.0
	if a.skeleton == b.skeleton {
		structScore = 1
	} else {
		var sum, total float64
		add := func(weight, value float64) {
			total += weight
			sum += weight * value
		}
		add(1.5, boolSimilarity(a.prefix == b.prefix))
		add(0.5, boolSimilarity(a.sep == b.sep))
		add(1.5, lengthRatio(a.nonEmpty, b.nonEmpty))
		add(1.0, lengthRatio(a.surrogates, b.surrogates))
		add(1.0, boolSimilarity(a.hiddenMask == b.hiddenMask))
		add(1.3, boolSimilarity(strings.EqualFold(a.extension, b.extension)))
		add(0.5, boolSimilarity(a.trailing == b.trailing))
		add(0.7, boolSimilarity(a.literalJoined == b.literalJoined))
		if total > 0 {
			structScore = sum / total
		}
	}
	lex := levenshteinRatio(strings.ToLower(aValue), strings.ToLower(bValue))
	return 0.75*structScore + 0.25*lex
}

// invalidShapeSimilarity combines structural correspondence and lexical
// similarity of two .invalid surrogate-shaped values.
func invalidShapeSimilarity(aValue, bValue string, a, b surrogateInvalidShape) float64 {
	structScore := 0.0
	if a.skeleton == b.skeleton {
		structScore = 1
	} else if a.kind == b.kind {
		structScore = 0.4*boolSimilarity(a.kind == b.kind) +
			0.3*lengthRatio(a.labels, b.labels) +
			0.3*levenshteinRatio(a.skeleton, b.skeleton)
	}
	lex := levenshteinRatio(strings.ToLower(aValue), strings.ToLower(bValue))
	return 0.25*structScore + 0.75*lex
}

// boolSimilarity converts a match flag to 1 or 0.
func boolSimilarity(match bool) float64 {
	if match {
		return 1
	}
	return 0
}

// lengthRatio returns closeness in [0,1] for two non-negative counts.
func lengthRatio(a, b int) float64 {
	if a < 0 {
		a = -a
	}
	if b < 0 {
		b = -b
	}
	maxLen := a
	if b > maxLen {
		maxLen = b
	}
	if maxLen == 0 {
		return 1
	}
	diff := a - b
	if diff < 0 {
		diff = -diff
	}
	return 1 - float64(diff)/float64(maxLen)
}

// levenshteinRatio returns normalized edit similarity in [0,1] for two byte
// strings, bounded by surrogateSimilarityMaxInput bytes per side.
func levenshteinRatio(a, b string) float64 {
	if a == "" || b == "" {
		return 0
	}
	if len(a) > surrogateSimilarityMaxInput {
		a = a[:surrogateSimilarityMaxInput]
	}
	if len(b) > surrogateSimilarityMaxInput {
		b = b[:surrogateSimilarityMaxInput]
	}
	if a == b {
		return 1
	}
	prev := make([]int, len(b)+1)
	cur := make([]int, len(b)+1)
	for j := range prev {
		prev[j] = j
	}
	for i := 1; i <= len(a); i++ {
		cur[0] = i
		ai := a[i-1]
		for j := 1; j <= len(b); j++ {
			cost := 1
			if ai == b[j-1] {
				cost = 0
			}
			best := prev[j] + 1
			if insert := cur[j-1] + 1; insert < best {
				best = insert
			}
			if replace := prev[j-1] + cost; replace < best {
				best = replace
			}
			cur[j] = best
		}
		prev, cur = cur, prev
	}
	maxLen := len(a)
	if len(b) > maxLen {
		maxLen = len(b)
	}
	ratio := 1 - float64(prev[len(b)])/float64(maxLen)
	if ratio < 0 {
		return 0
	}
	if ratio > 1 {
		return 1
	}
	return ratio
}

// EOF: "surrogate_similarity.go"
