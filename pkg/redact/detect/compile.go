// File: "compile.go"

package detect

import (
	"errors"
	"regexp"
	"runtime"
	"sort"
	"strings"
	"sync"

	"github.com/azorg/we/pkg/redact/dict"
	"github.com/azorg/we/pkg/redact/transform"
)

// maxTemplateDictionaryWords bounds the number of dictionary words compiled
// into one word-list template regular expression.
const maxTemplateDictionaryWords = 2048

// Match is one detected sensitive span.
type Match struct {
	// TemplateID identifies the matched template.
	TemplateID string

	// Kind is the entity kind.
	Kind string

	// Start and End are byte offsets of the sensitive span in the scanned
	// text.
	Start int
	End   int

	// Value is the sensitive text text[Start:End].
	Value string

	// Rule is the compiled replacement rule for this template.
	Rule *transform.Compiled

	// Priority is the template priority.
	Priority int

	// FullStart and FullEnd delimit the whole template match.
	FullStart int
	FullEnd   int
}

// ScanOptions filters candidate matches.
type ScanOptions struct {
	// Kinds limits matches to the listed kinds when non-empty.
	Kinds map[string]bool
}

// Compiled is a compiled template library ready for scanning.
type Compiled struct {
	templates []compiledTemplate
}

type compiledTemplate struct {
	tpl          Template
	re           *regexp.Regexp
	groups       []int
	rule         *transform.Compiled
	validators   []validatorFunc
	context      *ContextSpec
	wordBoundary bool
}

// Compile validates a library and returns a compiled matcher.
func Compile(lib Library, dicts *dict.Set) (*Compiled, error) {
	if err := validateLibrary(&lib); err != nil {
		return nil, err
	}
	out := &Compiled{templates: make([]compiledTemplate, 0, len(lib.Templates))}
	for i := range lib.Templates {
		t := lib.Templates[i]
		if t.Disabled {
			continue
		}
		ct, err := compileTemplate(t, lib, dicts)
		if err != nil {
			return nil, err
		}
		out.templates = append(out.templates, ct)
	}
	return out, nil
}

func compileTemplate(t Template, lib Library, dicts *dict.Set) (compiledTemplate, error) {
	ct := compiledTemplate{tpl: t, context: t.Context}
	pattern := t.Pattern
	if pattern == "" {
		words := t.Words
		if len(words) == 0 && t.Dictionary != "" {
			if dicts != nil {
				words = dicts.Words(t.Dictionary)
			}
			if len(words) == 0 {
				words = lib.Dictionaries[t.Dictionary]
			}
		}
		if len(words) == 0 {
			return ct, errors.New("detect: template " + t.ID + " has no pattern or dictionary words")
		}
		if len(words) > maxTemplateDictionaryWords {
			return ct, errors.New("detect: template " + t.ID + " dictionary is too large")
		}
		pattern = wordListPattern(words, t.IgnoreCase)
		ct.wordBoundary = true
	}
	if len(pattern) > MaxPatternLen {
		return ct, errors.New("detect: template " + t.ID + " pattern is too long")
	}
	re, err := regexp.Compile(pattern)
	if err != nil {
		return ct, errors.New("detect: template " + t.ID + " has an invalid pattern")
	}
	ct.re = re
	groups, err := resolveGroups(re, t)
	if err != nil {
		return ct, errors.New("detect: template " + t.ID + " " + err.Error())
	}
	ct.groups = groups
	for _, name := range t.Validators {
		v, ok := validatorRegistry[name]
		if !ok {
			return ct, errors.New("detect: template " + t.ID + " has an unknown validator " + name)
		}
		ct.validators = append(ct.validators, v)
	}
	if t.Context != nil {
		if err := validateContext(t.ID, t.Context); err != nil {
			return ct, err
		}
	}
	rule, err := transform.Compile(t.Replace, t.Kind)
	if err != nil {
		return ct, errors.New("detect: template " + t.ID + " has an invalid replacement rule: " + err.Error())
	}
	ct.rule = rule
	return ct, nil
}

func validateContext(id string, c *ContextSpec) error {
	if c.Window < 0 || c.Window > MaxContextWindow {
		return errors.New("detect: template " + id + " has an invalid context window")
	}
	for _, list := range [][]string{c.BeforeAny, c.AfterAny, c.RejectBefore, c.RejectAfter} {
		for _, w := range list {
			if w == "" || len(w) > MaxYAMLValueLen {
				return errors.New("detect: template " + id + " has an invalid context word")
			}
		}
	}
	return nil
}

func wordListPattern(words []string, ignoreCase bool) string {
	clean := make([]string, 0, len(words))
	seen := make(map[string]bool, len(words))
	for _, w := range words {
		w = strings.TrimSpace(w)
		if w == "" || seen[w] {
			continue
		}
		seen[w] = true
		clean = append(clean, w)
	}
	sort.Slice(clean, func(i, j int) bool {
		if len(clean[i]) != len(clean[j]) {
			return len(clean[i]) > len(clean[j])
		}
		return clean[i] < clean[j]
	})
	parts := make([]string, 0, len(clean))
	for _, w := range clean {
		parts = append(parts, regexp.QuoteMeta(w))
	}
	body := "(?:" + strings.Join(parts, "|") + ")"
	if ignoreCase {
		return "(?i:" + body + ")"
	}
	return body
}

func resolveGroups(re *regexp.Regexp, t Template) ([]int, error) {
	var refs []Capture
	switch {
	case len(t.Captures) > 0:
		refs = t.Captures
	case t.Capture != nil:
		refs = []Capture{*t.Capture}
	default:
		if idx := re.SubexpIndex(DefaultCaptureName); idx >= 0 {
			return []int{idx}, nil
		}
		return []int{0}, nil
	}
	out := make([]int, 0, len(refs))
	for _, c := range refs {
		if !c.IsSet() {
			return nil, errors.New("has an unset capture")
		}
		idx := 0
		if c.Name() != "" {
			idx = re.SubexpIndex(c.Name())
			if idx < 0 {
				return nil, errors.New("capture group is not defined")
			}
		} else {
			idx = c.Group()
			if idx < 0 || idx > re.NumSubexp() {
				return nil, errors.New("capture group index is out of range")
			}
		}
		out = append(out, idx)
	}
	if len(out) == 0 {
		return nil, errors.New("has no capture groups")
	}
	return out, nil
}

// Scan finds all template matches in text. Matches are returned in document
// order with longer spans first at the same start offset. Large inputs scan
// templates in parallel; the result is identical to sequential scanning.
func (c *Compiled) Scan(text string, opts ScanOptions) []Match {
	if c == nil || text == "" {
		return nil
	}
	indices := make([]int, 0, len(c.templates))
	for i := range c.templates {
		if len(opts.Kinds) > 0 && !opts.Kinds[c.templates[i].tpl.Kind] {
			continue
		}
		indices = append(indices, i)
	}
	if len(indices) == 0 {
		return nil
	}
	var out []Match
	if len(text) >= parallelScanMinBytes && len(indices) > 1 && runtime.GOMAXPROCS(0) > 1 {
		out = c.scanParallel(indices, text)
	} else {
		for _, i := range indices {
			out = c.templates[i].scan(text, out)
		}
	}
	sortMatches(out)
	return out
}

// scanParallel distributes template scans across workers for large inputs.
func (c *Compiled) scanParallel(indices []int, text string) []Match {
	workers := runtime.GOMAXPROCS(0)
	if workers > len(indices) {
		workers = len(indices)
	}
	if workers < 1 {
		workers = 1
	}
	jobs := make(chan int, len(indices))
	for _, i := range indices {
		jobs <- i
	}
	close(jobs)
	parts := make([][]Match, workers)
	var wg sync.WaitGroup
	for w := 0; w < workers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			var local []Match
			for i := range jobs {
				local = c.templates[i].scan(text, local)
			}
			parts[w] = local
		}(w)
	}
	wg.Wait()
	total := 0
	for _, part := range parts {
		total += len(part)
	}
	out := make([]Match, 0, total)
	for _, part := range parts {
		out = append(out, part...)
	}
	return out
}

// scan finds all matches for one template in text and appends them to out.
func (ct *compiledTemplate) scan(text string, out []Match) []Match {
	locs := ct.re.FindAllStringSubmatchIndex(text, -1)
	if len(locs) == 0 {
		return out
	}
	for _, loc := range locs {
		fullStart, fullEnd := loc[0], loc[1]
		for _, g := range ct.groups {
			pair := 2 * g
			if pair+1 >= len(loc) {
				continue
			}
			start, end := loc[pair], loc[pair+1]
			if start < 0 || end < 0 || start >= end || end > len(text) {
				continue
			}
			if ct.wordBoundary && !wordBoundaryOK(text, start, end) {
				continue
			}
			if !ct.matchAllowed(text, fullStart, fullEnd, start, end) {
				continue
			}
			out = append(out, Match{
				TemplateID: ct.tpl.ID,
				Kind:       ct.tpl.Kind,
				Start:      start,
				End:        end,
				Value:      text[start:end],
				Rule:       ct.rule,
				Priority:   ct.tpl.Priority,
				FullStart:  fullStart,
				FullEnd:    fullEnd,
			})
		}
	}
	return out
}

// sortMatches orders matches by position, span length, priority and template.
func sortMatches(out []Match) {
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Start != out[j].Start {
			return out[i].Start < out[j].Start
		}
		if out[i].End != out[j].End {
			return out[i].End > out[j].End
		}
		if out[i].Priority != out[j].Priority {
			return out[i].Priority > out[j].Priority
		}
		return out[i].TemplateID < out[j].TemplateID
	})
}

func (ct *compiledTemplate) matchAllowed(text string, fullStart, fullEnd, start, end int) bool {
	for _, vf := range ct.validators {
		vs, ve := start, end
		if ct.tpl.ValidateFull {
			vs, ve = fullStart, fullEnd
		}
		if !vf(text, vs, ve) {
			return false
		}
	}
	return contextAllowed(ct.context, text, start, end)
}

func wordBoundaryOK(text string, start, end int) bool {
	if start > 0 {
		if r, ok := leadingWordRune(text, start); ok && isWordRune(r) {
			return false
		}
	}
	if end < len(text) {
		if r, ok := trailingWordRune(text, end); ok && isWordRune(r) {
			return false
		}
	}
	return true
}

// Templates returns the IDs of compiled templates in library order.
func (c *Compiled) Templates() []string {
	if c == nil {
		return nil
	}
	ids := make([]string, 0, len(c.templates))
	for i := range c.templates {
		ids = append(ids, c.templates[i].tpl.ID)
	}
	return ids
}

// EOF: "compile.go"
