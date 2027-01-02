// File: "execute.go"

package idxsvc

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strings"
	"sync"
	"time"
)

// actionOps maps facade actions to contract operations.
var actionOps = map[string]string{
	"build":  "build",
	"check":  "status",
	"stats":  "status",
	"search": "query",
	"sym":    "query",
	"refs":   "query",
	"file":   "query",
	"map":    "query",
	"docs":   "query",
	"export": "query",
}

// maxWorkers bounds provider fan-out concurrency.
const maxWorkers = 4

// actionError reports that a structural action cannot be completed.
type actionError struct {
	// Action is the normalized action.
	Action string

	// Reasons lists redacted per-provider reasons in call order.
	Reasons []string

	// Failed is true when at least one provider failed.
	Failed bool
}

// Error implements the error interface.
func (e *actionError) Error() string {
	msg := fmt.Sprintf("idx %s: incomplete result", e.Action)
	if len(e.Reasons) > 0 {
		msg += ": " + strings.Join(e.Reasons, "; ")
	}
	return msg
}

// Unwrap exposes the partial and provider-failure sentinels.
func (e *actionError) Unwrap() []error {
	if e.Failed {
		return []error{ErrPartial, ErrProviderFailed}
	}
	return []error{ErrPartial}
}

// newActionError builds the fail-closed error of a structural action.
func newActionError(action string, reasons []string, failed bool) error {
	return &actionError{Action: action, Reasons: append([]string(nil), reasons...), Failed: failed}
}

// callOutcome is the result of one provider call.
type callOutcome struct {
	status ProviderStatus
	reply  reply
	failed bool
	diags  []Diagnostic
}

// exportDoc is the wire document of the export action.
type exportDoc struct {
	SchemaVersion int              `json:"schema-version"`
	Root          string           `json:"root"`
	Partial       bool             `json:"partial"`
	Truncated     bool             `json:"truncated,omitempty"`
	Providers     []exportProvider `json:"providers"`
}

// exportProvider is one provider snapshot inside an export document.
// Items holds up to the requested limit records; Truncated reports that the
// provider has more records than were returned.
type exportProvider struct {
	ProviderStatus
	Items     []Record `json:"items,omitempty"`
	Truncated bool     `json:"truncated,omitempty"`
}

// queryEnvelope is the wire envelope of a record action.
type queryEnvelope struct {
	Status    Status   `json:"status"`
	Records   []Record `json:"records"`
	Truncated bool     `json:"truncated"`
	Warnings  []string `json:"warnings,omitempty"`
	Message   string   `json:"message,omitempty"`
}

// Run executes one facade action: selection, budgeted fan-out, reply
// validation, merging/deduplication/ordering/limits, the completeness matrix,
// redaction and formatting.
func (r *Registry) Run(ctx context.Context, req Request) (Result, error) {
	return r.run(ctx, req, false)
}

// run executes a facade call, optionally labeling owners in outline text.
func (r *Registry) run(ctx context.Context, req Request, showOwner bool) (Result, error) {
	return r.runFormatted(ctx, req, showOwner, 0)
}

// runFormatted selects the agent-only presentation when agentBytes is positive.
func (r *Registry) runFormatted(ctx context.Context, req Request, showOwner bool, agentBytes int) (Result, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	action := strings.ToLower(strings.TrimSpace(req.Action))
	op, ok := actionOps[action]
	if !ok {
		return Result{Action: action}, fmt.Errorf("%w: %q", ErrInvalidAction, RedactText(req.Action))
	}
	limit := req.Limit
	if limit < 0 {
		return Result{Action: action}, fmt.Errorf("%w: limit must not be negative", ErrInvalidArgument)
	}
	if limit == 0 {
		limit = DefaultLimit
	}
	if limit > MaxLimit {
		limit = MaxLimit
	}
	query := req.Query
	if action != "refs" {
		query = strings.TrimSpace(query)
	}
	filePath := strings.TrimSpace(req.Path)
	if err := checkArgs(action, &query, filePath); err != nil {
		return Result{Action: action}, err
	}
	if err := ctx.Err(); err != nil {
		return Result{Action: action}, err
	}
	providers, diags := r.Select(op, Filters{
		Language: strings.TrimSpace(req.Language),
		Provider: strings.TrimSpace(req.Provider),
		Path:     filePath,
	})
	if len(providers) == 0 {
		return Result{Action: action, Diagnostics: diags},
			fmt.Errorf("%w: idx %s: %s", ErrNoProvider, action, diagnosticSummary(diags))
	}

	opts := r.options()
	providerTimeout, totalTimeout := r.budgets(action)
	r.mu.RLock()
	root := r.root
	r.mu.RUnlock()

	totalCtx := ctx
	cancelTotal := func() {}
	if totalTimeout > 0 {
		totalCtx, cancelTotal = context.WithTimeout(ctx, totalTimeout)
	}
	defer cancelTotal()

	outcomes := make([]callOutcome, len(providers))
	sem := make(chan struct{}, maxWorkers)
	var wg sync.WaitGroup
	for i, p := range providers {
		wg.Add(1)
		go func(i int, p Provider) {
			defer wg.Done()
			sem <- struct{}{}
			defer func() { <-sem }()
			outcomes[i] = callProvider(totalCtx, p, root, op, action, query, filePath, limit, providerTimeout, opts)
		}(i, p)
	}
	wg.Wait()
	if err := ctx.Err(); err != nil {
		return Result{Action: action, Diagnostics: diags}, err
	}

	return assemble(action, op, root, providers, outcomes, diags, limit, showOwner, agentBytes)
}

// checkArgs validates action-specific arguments.
func checkArgs(action string, query *string, filePath string) error {
	switch action {
	case "search", "sym", "refs":
		if strings.TrimSpace(*query) == "" {
			return fmt.Errorf("%w: idx %s requires a query", ErrInvalidArgument, action)
		}
	case "file":
		if *query == "" {
			*query = filePath
		}
		if *query == "" {
			return fmt.Errorf("%w: idx file requires a path", ErrInvalidArgument)
		}
	}
	return nil
}

// callParams builds the per-provider operation parameters.
func callParams(root, op, action, query, filePath string, limit int) map[string]any {
	params := map[string]any{"action": action, "root": root}
	switch op {
	case "query":
		params["query"] = query
		params["path"] = filePath
		params["limit"] = limit
	default:
		params["limit"] = limit
	}
	return params
}

// callProvider runs one provider call within its budget and validates the reply.
// A zero providerTimeout leaves the call bounded only by ctx.
func callProvider(ctx context.Context, p Provider, root, op, action, query, filePath string, limit int, providerTimeout time.Duration, opts Options) callOutcome {
	decl := p.Decl()
	out := callOutcome{status: ProviderStatus{ID: decl.ID}}
	if err := ctx.Err(); err != nil {
		out.failed = true
		out.status.Status = StatusError
		out.status.Message = RedactText(err.Error())
		out.diags = append(out.diags, Diagnostic{Provider: decl.ID, Code: "cancelled", Message: out.status.Message})
		return out
	}
	pctx := ctx
	cancel := func() {}
	if providerTimeout > 0 {
		pctx, cancel = context.WithTimeout(ctx, providerTimeout)
	}
	defer cancel()
	raw, err := p.Call(pctx, op, callParams(root, op, action, query, filePath, limit))
	if err != nil {
		code := "provider-error"
		switch {
		case errors.Is(err, ErrPermissionDenied):
			code = "permission-denied"
		case errors.Is(err, context.DeadlineExceeded):
			code = "timeout"
		case errors.Is(err, context.Canceled):
			code = "cancelled"
		}
		out.failed = true
		out.status.Status = StatusError
		out.status.Message = RedactText(err.Error())
		out.diags = append(out.diags, Diagnostic{Provider: decl.ID, Code: code, Message: out.status.Message})
		return out
	}
	rp, verr := parseReply(raw, decl.ID, decl, action, opts)
	if verr != nil {
		out.failed = true
		out.status.Status = StatusError
		out.status.Message = RedactText(verr.Error())
		out.diags = append(out.diags, Diagnostic{Provider: decl.ID, Code: "invalid-response", Message: out.status.Message})
		return out
	}
	out.reply = rp
	out.status = ProviderStatus{
		ID:       decl.ID,
		Status:   rp.Status,
		Message:  rp.Message,
		Files:    rp.Files,
		Records:  rp.count,
		DBBytes:  rp.DBBytes,
		State:    rp.State,
		Warnings: rp.Warnings,
	}
	for _, w := range rp.Warnings {
		out.diags = append(out.diags, Diagnostic{Provider: decl.ID, Code: "warning", Message: w})
	}
	return out
}

// assemble merges provider outcomes into a Result and applies the error matrix.
func assemble(action, op, root string, providers []Provider, outcomes []callOutcome, selDiags []Diagnostic, limit int, showOwner bool, agentBytes int) (Result, error) {
	statuses := make([]ProviderStatus, 0, len(outcomes))
	diagnostics := append([]Diagnostic(nil), selDiags...)
	var records []Record
	var warnings []string
	var reasons []string
	var truncReasons []string
	items := make([][]Record, len(outcomes))
	providerTrunc := make([]bool, len(outcomes))
	failed := false
	incomplete := false
	providerTruncated := false
	contract := ContractVersion

	for i, o := range outcomes {
		id := providers[i].Decl().ID
		if o.status.ID == "" {
			o.status.ID = id
		}
		statuses = append(statuses, o.status)
		diagnostics = append(diagnostics, o.diags...)
		warnings = append(warnings, o.status.Warnings...)
		if o.failed {
			incomplete = true
			failed = true
			reasons = appendPartial(reasons, fmt.Sprintf("%s: %s", id, reasonOf(o.status)))
			continue
		}
		if o.status.Status != StatusComplete {
			incomplete = true
			reasons = appendPartial(reasons, fmt.Sprintf("%s: %s", id, reasonOf(o.status)))
		}
		if o.reply.Truncated {
			providerTruncated = true
			providerTrunc[i] = true
			if action != "export" {
				truncReasons = appendPartial(truncReasons, fmt.Sprintf("%s: truncated", id))
			}
		}
		if o.reply.Contract > 0 {
			contract = o.reply.Contract
		}
		recIncomplete := false
		for _, rec := range o.reply.items {
			if rec.Status == StatusError {
				failed = true
			}
			if rec.Status != StatusComplete {
				recIncomplete = true
			}
			if rec.Truncated {
				providerTruncated = true
				providerTrunc[i] = true
				if action != "export" {
					recIncomplete = true
					truncReasons = appendPartial(truncReasons, fmt.Sprintf("%s: record truncated", id))
				}
			}
		}
		if recIncomplete {
			incomplete = true
			reasons = appendPartial(reasons, fmt.Sprintf("%s: record incomplete", id))
		}
		if op == "query" {
			records = append(records, o.reply.items...)
			items[i] = append(items[i], o.reply.items...)
			sortRecords(items[i])
		}
	}
	if len(truncReasons) > 0 {
		incomplete = true
		for _, r := range truncReasons {
			reasons = appendPartial(reasons, r)
		}
	}

	switch action {
	case "build", "check", "stats":
		summary := summarize(action, root, statuses, warnings, contract)
		if agentBytes > 0 && action == "stats" {
			return Result{Text: formatAgentOutput(summaryLines(summary, agentLine), reasons, providerTruncated, agentBytes)}, nil
		}
		summary.Partial = incomplete
		doc, _ := json.Marshal(summary)
		res := Result{
			Action:      action,
			Text:        summaryText(summary),
			JSON:        doc,
			Partial:     incomplete,
			Truncated:   providerTruncated,
			Providers:   statuses,
			Diagnostics: diagnostics,
		}
		if action == "build" && incomplete {
			return res, newActionError(action, reasons, failed)
		}
		return res, nil
	case "export":
		return assembleExport(root, statuses, items, providerTrunc, diagnostics, records, providerTruncated, incomplete, reasons, failed)
	default:
		return assembleRecords(action, statuses, diagnostics, records, warnings, limit, providerTruncated, incomplete, reasons, failed, showOwner, agentBytes)
	}
}

// assembleExport builds the export snapshot and fails closed on incompleteness.
func assembleExport(root string, statuses []ProviderStatus, items [][]Record, providerTrunc []bool,
	diagnostics []Diagnostic, records []Record, truncated, incomplete bool, reasons []string, failed bool) (Result, error) {
	merged := mergeRecords(records)
	res := Result{
		Action:      "export",
		Records:     merged,
		Partial:     incomplete,
		Truncated:   truncated,
		Providers:   statuses,
		Diagnostics: diagnostics,
	}
	if incomplete {
		return res, newActionError("export", reasons, failed)
	}
	doc := exportDoc{
		Root:          root,
		SchemaVersion: 1,
		Partial:       false,
		Truncated:     truncated,
		Providers:     make([]exportProvider, 0, len(statuses)),
	}
	for i, st := range statuses {
		ep := exportProvider{ProviderStatus: st}
		if i < len(items) {
			ep.Items = items[i]
		}
		if i < len(providerTrunc) {
			ep.Truncated = providerTrunc[i]
		}
		doc.Providers = append(doc.Providers, ep)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return res, fmt.Errorf("%w: export: %v", ErrInvalidArgument, err)
	}
	res.JSON = raw
	res.Text = string(raw)
	return res, nil
}

// assembleRecords merges record outcomes for the record actions.
func assembleRecords(action string, statuses []ProviderStatus, diagnostics []Diagnostic, records []Record,
	warnings []string, limit int, truncated, incomplete bool, reasons []string, failed, showOwner bool, agentBytes int) (Result, error) {
	merged := mergeRecords(records)
	limitTruncated := len(merged) > limit
	truncated = truncated || limitTruncated
	res := Result{
		Action:      action,
		Partial:     incomplete,
		Truncated:   truncated,
		Providers:   statuses,
		Diagnostics: diagnostics,
	}
	if limitTruncated {
		merged = merged[:limit]
	}
	redactRecords(merged)
	// Publish only the redacted prefix, without spare capacity.
	res.Records = merged[:len(merged):len(merged)]
	if structuralAct[action] && incomplete {
		return res, newActionError(action, reasons, failed)
	}
	if agentBytes > 0 {
		return Result{Text: formatAgentOutput(recordLines(action, merged, showOwner), reasons, truncated, agentBytes)}, nil
	}
	text := renderRecords(action, merged, truncated, showOwner)
	if incomplete && len(reasons) > 0 {
		text = appendPartials(text, reasons)
	}
	status := StatusComplete
	message := ""
	if incomplete {
		status = StatusPartial
		message = strings.Join(reasons, "; ")
	}
	env, _ := json.Marshal(queryEnvelope{
		Status:    status,
		Records:   res.Records,
		Truncated: truncated,
		Warnings:  warnings,
		Message:   message,
	})
	res.Text = text
	res.JSON = env
	return res, nil
}

// summarize aggregates statuses into a build/check/stats summary.
func summarize(action, root string, statuses []ProviderStatus, warnings []string, contract int) BuildSummary {
	sum := BuildSummary{
		Root:      root,
		Action:    action,
		Contract:  contract,
		Warnings:  warnings,
		Providers: statuses,
	}
	stale := false
	for _, st := range statuses {
		sum.Files += st.Files
		sum.Records += st.Records
		sum.DBBytes += st.DBBytes
		if action == "check" && (st.Status != StatusComplete || st.State != "fresh") {
			stale = true
		}
	}
	sum.Stale = stale
	return sum
}

// summaryText renders a compact redacted summary for build, check and stats.
func summaryText(s BuildSummary) string {
	return strings.Join(summaryLines(s, func(s string) string { return s }), "\n")
}

// summaryLines renders one header and one whole line per provider.
func summaryLines(s BuildSummary, display func(string) string) []string {
	var header string
	switch s.Action {
	case "build":
		header = fmt.Sprintf("build: providers=%d files=%d records=%d db-bytes=%d",
			len(s.Providers), s.Files, s.Records, s.DBBytes)
	case "check":
		header = fmt.Sprintf("check: providers=%d stale=%t", len(s.Providers), s.Stale)
	default:
		header = fmt.Sprintf("stats: providers=%d files=%d records=%d db-bytes=%d contract=%d",
			len(s.Providers), s.Files, s.Records, s.DBBytes, s.Contract)
	}
	lines := make([]string, 1, len(s.Providers)+1)
	lines[0] = header
	for _, st := range s.Providers {
		line := fmt.Sprintf("  %s: status=%s", st.ID, st.Status)
		if st.State != "" {
			line += " state=" + display(RedactText(st.State))
		}
		line += fmt.Sprintf(" files=%d records=%d db-bytes=%d", st.Files, st.Records, st.DBBytes)
		if st.Message != "" {
			line += " message=" + display(RedactText(st.Message))
		}
		lines = append(lines, line)
	}
	return lines
}

// appendPartial adds a reason unless the same text is already present.
func appendPartial(reasons []string, reason string) []string {
	for _, r := range reasons {
		if r == reason {
			return reasons
		}
	}
	return append(reasons, reason)
}

// reasonOf returns the redacted reason of an incomplete provider status.
func reasonOf(st ProviderStatus) string {
	if st.Message != "" {
		return st.Message
	}
	if st.Status == "" {
		return "incomplete"
	}
	return string(st.Status)
}

// appendPartials appends "partial: <id>: <reason>" footer lines.
func appendPartials(text string, reasons []string) string {
	var b strings.Builder
	b.WriteString(text)
	for _, r := range reasons {
		b.WriteString("\npartial: ")
		b.WriteString(RedactText(r))
	}
	return b.String()
}

// diagnosticSummary joins selection diagnostics into one redacted message.
func diagnosticSummary(diags []Diagnostic) string {
	if len(diags) == 0 {
		return "no matching provider"
	}
	parts := make([]string, 0, len(diags))
	for _, d := range diags {
		part := d.Code
		if d.Provider != "" {
			part = d.Provider + ": " + part
		}
		if d.Message != "" {
			part += ": " + d.Message
		}
		parts = append(parts, RedactText(part))
	}
	return strings.Join(parts, "; ")
}

// recordKey is the deduplication identity of a record.
type recordKey struct {
	Path     string
	Start    int
	End      int
	Line     int
	Kind     string
	Name     string
	Owner    string
	Language string
	Provider string
}

// mergeRecords deduplicates and deterministically orders records.
func mergeRecords(in []Record) []Record {
	if len(in) == 0 {
		return nil
	}
	out := make([]Record, 0, len(in))
	seen := make(map[recordKey]bool, len(in))
	for _, r := range in {
		key := recordKey{r.Path, r.Start, r.End, r.Line, r.Kind, r.Name, r.Owner, r.Language, r.Provider}
		if seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, r)
	}
	sortRecords(out)
	return out
}

// sortRecords orders records deterministically by path, range, kind, name, owner and provider.
func sortRecords(recs []Record) {
	sort.SliceStable(recs, func(i, j int) bool {
		a, b := recs[i], recs[j]
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		if a.Start != b.Start {
			return a.Start < b.Start
		}
		if a.End != b.End {
			return a.End < b.End
		}
		if a.Line != b.Line {
			return a.Line < b.Line
		}
		if a.Kind != b.Kind {
			return a.Kind < b.Kind
		}
		if a.Name != b.Name {
			return a.Name < b.Name
		}
		if a.Owner != b.Owner {
			return a.Owner < b.Owner
		}
		return a.Provider < b.Provider
	})
}

// EOF: "execute.go"
