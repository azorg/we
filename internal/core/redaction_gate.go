// File: "redaction_gate.go"

package core

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

const redactionSystemContract = "\n# Redaction\n" +
	"Some values may be replaced by reversible synthetic analogues of the same shape " +
	"(for example a path of the same nesting, an email in a reserved domain, a number of the same length " +
	"with a valid checksum) or, in the emergency fallback style, by placeholder tokens such as " +
	"__WE_<nonce>_<KIND>_<n>__. Use substituted values as they are: pass them verbatim in tool arguments " +
	"where the original value is needed; the runtime restores the original before executing tools and " +
	"before showing the final answer. Literal values you already know are allowed. Do not try to discover, " +
	"reveal, guess, alter, or invent substituted values or placeholder tokens; never change digits, hex, " +
	"or suffixes of a synthetic value. If a call is rejected because a value is unresolved or invented, " +
	"do not retry with another guessed variant: use the literal value given in the user message or tool " +
	"output, or ask the user to repeat it.\n"

// ErrRedactionCancelled is returned when the user cancels an outbound request
// at the redaction prompt. The provider is not called.
var ErrRedactionCancelled = errors.New("core: redaction cancelled by user")

// ErrRedactionNoApprover is returned when policy ask has candidates but no
// interactive approver is configured (headless/CI run). The provider is not
// called; the caller must choose mask/send explicitly (BUG 0060).
var ErrRedactionNoApprover = errors.New("core: redaction requires an interactive approver")

// prepareOutboundRequest applies explicit markers/tags and the active redaction
// policy to one outbound provider request. With policy ask it asks the
// configured RedactionApprover; nil approver fails closed (request not sent).
func (a *Agent) prepareOutboundRequest(ctx context.Context, req llm.Request) (llm.Request, error) {
	out, err := a.redactOutboundRequest(ctx, req)
	if err == nil {
		boundOutboundIndexResults(req, &out)
	}
	return out, err
}

// redactOutboundRequest applies the redaction policy before the model boundary.
func (a *Agent) redactOutboundRequest(ctx context.Context, req llm.Request) (llm.Request, error) {
	re := a.re
	if re == nil || !re.Enabled() {
		return req, nil
	}
	prepared := maskExplicitRequest(re, req)
	policy := re.EffectivePolicy()
	if policy == redact.PolicySend {
		return finalizeAsIsRequest(re, prepared), nil
	}
	if policy == redact.PolicyMask {
		return finalizeAsIsRequest(re, maskRequestCandidates(re, prepared, nil)), nil
	}
	candidates := scanRequestCandidates(re, prepared)
	if len(candidates) == 0 {
		return finalizeAsIsRequest(re, prepared), nil
	}
	// Policy ask: skip candidates already decided in this session.
	unique := map[string]redact.Candidate{}
	var ask []redact.Candidate
	for _, c := range candidates {
		if _, ok := unique[c.Value]; ok {
			continue
		}
		unique[c.Value] = c
		if re.Decision(c.Value) == "" {
			ask = append(ask, c)
		}
	}
	if len(ask) == 0 {
		maskValues := map[string]bool{}
		for _, c := range candidates {
			if re.Decision(c.Value) == string(RedactionActionMask) {
				maskValues[c.Value] = true
			}
		}
		include := func(c redact.Candidate) bool { return maskValues[c.Value] }
		return finalizeAsIsRequest(re, maskRequestCandidates(re, prepared, include)), nil
	}
	if a.opts.RedactionApprover == nil {
		kinds := candidateKinds(ask)
		return llm.Request{}, fmt.Errorf("%w for %s (policy ask, non-interactive); use --redaction-policy mask|send or set redaction.policy", ErrRedactionNoApprover, kinds)
	}
	// Materialize the exact substitutions for this request before showing the
	// dialog. tokenFor registers each value in the vault, so choosing mask
	// afterwards reuses exactly the replacements the user saw; the temporary
	// masked request is discarded.
	_ = maskRequestCandidates(re, prepared, nil)
	decision, err := a.opts.RedactionApprover.ApproveRedaction(ctx, buildRedactionRequest(ask, re))
	if err != nil {
		return llm.Request{}, fmt.Errorf("core: redaction decision: %w", err)
	}
	action := decision.Action
	if action == "" {
		action = RedactionActionCancel
	}
	scope := decision.Scope
	if scope == "" {
		scope = RedactionScopeOnce
	}
	recordRedactionAudit(a.opts, "decision", string(action), string(scope), candidateKinds(ask))
	switch action {
	case RedactionActionCancel:
		return llm.Request{}, ErrRedactionCancelled
	case RedactionActionMask, RedactionActionSend:
	default:
		return llm.Request{}, fmt.Errorf("core: invalid redaction action %q", action)
	}
	for _, c := range ask {
		re.RememberDecision(c.Value, string(action))
	}
	if scope != RedactionScopeOnce {
		var target redact.Policy
		if action == RedactionActionMask {
			target = redact.PolicyMask
		} else {
			target = redact.PolicySend
		}
		re.SetSessionPolicy(target)
		if scope == RedactionScopeProject || scope == RedactionScopeGlobal {
			if a.opts.RedactionPolicyUpdate != nil {
				if err := a.opts.RedactionPolicyUpdate(scope, target); err != nil {
					return llm.Request{}, fmt.Errorf("core: persist redaction policy: %w", err)
				}
			}
			if scope == RedactionScopeGlobal {
				re.SetPolicy(target)
			}
		}
	}
	maskValues := map[string]bool{}
	for _, c := range candidates {
		if re.Decision(c.Value) == string(RedactionActionMask) {
			maskValues[c.Value] = true
		}
	}
	include := func(c redact.Candidate) bool { return maskValues[c.Value] }
	return finalizeAsIsRequest(re, maskRequestCandidates(re, prepared, include)), nil
}

func candidateKinds(cands []redact.Candidate) string {
	seen := map[string]bool{}
	names := make([]string, 0, len(cands))
	for _, c := range cands {
		if !seen[c.Kind] {
			seen[c.Kind] = true
			names = append(names, c.Kind)
		}
	}
	sort.Strings(names)
	return strings.Join(names, ", ")
}

// redactionReplacementMax caps distinct value -> replacement pairs shown per
// candidate kind in the local ask dialog.
const redactionReplacementMax = 4

// FormatRedactionCandidate renders one candidate kind for the local ask dialog:
// kind, count when greater than one, and explicit value -> replacement pairs
// (never masked with asterisks).
func FormatRedactionCandidate(c RedactionCandidateSummary) string {
	var b strings.Builder
	b.WriteString(c.Kind)
	if c.Count > 1 {
		fmt.Fprintf(&b, " x%d", c.Count)
	}
	if len(c.Replacements) > 0 {
		pairs := make([]string, 0, len(c.Replacements))
		for _, r := range c.Replacements {
			pairs = append(pairs, strconv.Quote(r.Value)+" -> "+strconv.Quote(r.Replacement))
		}
		b.WriteString(": ")
		b.WriteString(strings.Join(pairs, "; "))
	}
	return b.String()
}

// FormatRedactionSummaryLines renders the candidate list header and one line
// per kind for TUI/CLI local dialogs. The returned text contains raw candidate
// values and their replacements; callers must keep it in the local dialog and
// out of transcripts, sessions, audit and logs.
func FormatRedactionSummaryLines(req RedactionRequest) []string {
	header := fmt.Sprintf("[redaction] found %d candidate(s):", req.Total)
	if len(req.Candidates) == 0 {
		return []string{header + " none"}
	}
	lines := make([]string, 0, len(req.Candidates)+1)
	lines = append(lines, header)
	for _, c := range req.Candidates {
		lines = append(lines, "  "+FormatRedactionCandidate(c))
	}
	return lines
}

// FormatRedactionKinds renders candidate kinds and counts without values for
// transcript, session and audit-safe decision summaries.
func FormatRedactionKinds(req RedactionRequest) string {
	if len(req.Candidates) == 0 {
		return "none"
	}
	parts := make([]string, 0, len(req.Candidates))
	for _, c := range req.Candidates {
		part := c.Kind
		if c.Count > 1 {
			part = fmt.Sprintf("%s x%d", part, c.Count)
		}
		parts = append(parts, part)
	}
	return strings.Join(parts, ", ")
}

func buildRedactionRequest(cands []redact.Candidate, re *redact.Engine) RedactionRequest {
	counts := map[string]int{}
	replacements := map[string][]RedactionReplacement{}
	seenValue := map[string]map[string]bool{}
	total := 0
	for _, c := range cands {
		counts[c.Kind]++
		total++
		if re == nil {
			continue
		}
		replacement, ok := re.Replacement(c.Value)
		if !ok || replacement == "" {
			continue
		}
		if seenValue[c.Kind] == nil {
			seenValue[c.Kind] = map[string]bool{}
		}
		if seenValue[c.Kind][c.Value] {
			continue
		}
		seenValue[c.Kind][c.Value] = true
		replacements[c.Kind] = append(replacements[c.Kind], RedactionReplacement{Value: c.Value, Replacement: replacement})
	}
	kinds := make([]string, 0, len(counts))
	for k := range counts {
		kinds = append(kinds, k)
	}
	sort.Strings(kinds)
	summaries := make([]RedactionCandidateSummary, 0, len(kinds))
	for _, k := range kinds {
		rs := replacements[k]
		sort.Slice(rs, func(i, j int) bool { return rs[i].Value < rs[j].Value })
		if len(rs) > redactionReplacementMax {
			rs = rs[:redactionReplacementMax]
		}
		summaries = append(summaries, RedactionCandidateSummary{Kind: k, Count: counts[k], Replacements: rs})
	}
	return RedactionRequest{Candidates: summaries, Total: total}
}

func recordRedactionAudit(opts Options, action, decision, scope, kinds string) {
	if opts.Audit == nil {
		return
	}
	actor := opts.AuditActor
	if actor == "" {
		actor = "main"
	}
	_ = opts.Audit.Record(audit.Entry{
		Kind:       "redaction",
		Session:    opts.SessionID,
		Actor:      actor,
		Tool:       "redaction",
		Rule:       scope,
		Decision:   decision,
		Approver:   "user",
		Code:       "redaction_" + action,
		ArgsDigest: audit.Digest(kinds),
		Workspace:  audit.Digest(opts.WorkDir),
	})
}

// maskExplicitRequest masks explicit #hide markers, #as-is exemptions and
// configured tags across the provider request without touching automatic
// candidates. #as-is contents stay opaque until finalizeAsIsRequest so the
// candidate scan and masking stages cannot select them.
func maskExplicitRequest(re *redact.Engine, req llm.Request) llm.Request {
	out := req
	out.System = re.MaskExplicitForScan(req.System)
	if len(req.Messages) > 0 {
		out.Messages = make([]llm.Message, len(req.Messages))
		for i, msg := range req.Messages {
			out.Messages[i] = mapMessageStrings(re, msg, re.MaskExplicitForScan)
		}
	}
	if len(req.Tools) > 0 {
		out.Tools = make([]llm.Tool, len(req.Tools))
		for i, t := range req.Tools {
			t.Description = re.MaskExplicitForScan(t.Description)
			out.Tools[i] = t
		}
	}
	return out
}

// finalizeAsIsRequest restores literal #as-is[...] content in the final
// outbound request after all masking stages have completed.
func finalizeAsIsRequest(re *redact.Engine, req llm.Request) llm.Request {
	if re == nil {
		return req
	}
	fn := re.FinalizeAsIs
	out := req
	out.System = fn(req.System)
	if len(req.Messages) > 0 {
		out.Messages = make([]llm.Message, len(req.Messages))
		for i, msg := range req.Messages {
			out.Messages[i] = mapMessageStrings(re, msg, fn)
		}
	}
	if len(req.Tools) > 0 {
		out.Tools = make([]llm.Tool, len(req.Tools))
		for i, t := range req.Tools {
			t.Description = fn(t.Description)
			out.Tools[i] = t
		}
	}
	return out
}

func maskRequestCandidates(re *redact.Engine, req llm.Request, include func(redact.Candidate) bool) llm.Request {
	fn := func(s string) string { return re.MaskCandidatesWhere(s, include) }
	out := req
	out.System = fn(req.System)
	if len(req.Messages) > 0 {
		out.Messages = make([]llm.Message, len(req.Messages))
		for i, msg := range req.Messages {
			out.Messages[i] = mapMessageStrings(re, msg, fn)
		}
	}
	if len(req.Tools) > 0 {
		out.Tools = make([]llm.Tool, len(req.Tools))
		for i, t := range req.Tools {
			t.Description = fn(t.Description)
			out.Tools[i] = t
		}
	}
	return out
}

func mapMessageStrings(re *redact.Engine, msg llm.Message, fn func(string) string) llm.Message {
	out := msg
	switch content := msg.Content.(type) {
	case string:
		out.Content = fn(content)
	case []llm.ContentBlock:
		blocks := make([]llm.ContentBlock, len(content))
		for i, b := range content {
			if b.Text != "" {
				b.Text = fn(b.Text)
			}
			if b.Thinking != "" {
				b.Thinking = fn(b.Thinking)
			}
			if b.Content != "" {
				b.Content = fn(b.Content)
			}
			if len(b.Input) > 0 {
				b.Input = mapJSONStringValues(b.Input, fn)
			}
			blocks[i] = b
		}
		out.Content = blocks
	}
	return out
}

func mapJSONStringValues(raw json.RawMessage, fn func(string) string) json.RawMessage {
	if len(raw) == 0 {
		return raw
	}
	var value any
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	if !json.Valid(raw) || dec.Decode(&value) != nil {
		return json.RawMessage(fn(string(raw)))
	}
	value = mapJSONStrings(value, fn)
	data, err := json.Marshal(value)
	if err != nil {
		return raw
	}
	return data
}

func scanRequestCandidates(re *redact.Engine, req llm.Request) []redact.Candidate {
	var out []redact.Candidate
	scan := func(s string) {
		if s == "" {
			return
		}
		out = append(out, re.ScanCandidates(s)...)
	}
	scan(req.System)
	for _, msg := range req.Messages {
		switch content := msg.Content.(type) {
		case string:
			scan(content)
		case []llm.ContentBlock:
			for _, b := range content {
				scan(b.Text)
				scan(b.Thinking)
				scan(b.Content)
				if len(b.Input) > 0 {
					scanJSONStrings(b.Input, scan)
				}
			}
		}
	}
	for _, t := range req.Tools {
		scan(t.Description)
	}
	return out
}

func scanJSONStrings(raw json.RawMessage, scan func(string)) {
	if len(raw) == 0 {
		return
	}
	var value any
	if err := json.Unmarshal(raw, &value); err != nil {
		scan(string(raw))
		return
	}
	var walk func(any)
	walk = func(v any) {
		switch x := v.(type) {
		case string:
			scan(x)
		case []any:
			for _, item := range x {
				walk(item)
			}
		case map[string]any:
			for _, item := range x {
				walk(item)
			}
		}
	}
	walk(value)
}

// unmaskMessage restores known placeholders in history loaded by a UI layer.
func unmaskMessage(re *redact.Engine, msg llm.Message) llm.Message {
	if re == nil {
		return msg
	}
	return mapMessageStrings(re, msg, re.Unmask)
}

func maskBlocksForOutput(re *redact.Engine, blocks []llm.ContentBlock) []llm.ContentBlock {
	if len(blocks) == 0 {
		return blocks
	}
	out := make([]llm.ContentBlock, len(blocks))
	for i, b := range blocks {
		if re != nil && b.Content != "" {
			b.Content = re.Mask(b.Content)
		}
		out[i] = b
	}
	return out
}

// maskMessagesForOutput returns a masked copy of messages for extension
// hooks and audit payloads while the agent keeps the raw conversation
// internally.
func maskMessagesForOutput(re *redact.Engine, messages []llm.Message) []llm.Message {
	if re == nil {
		return copyMessages(messages)
	}
	out := make([]llm.Message, len(messages))
	for i, msg := range messages {
		out[i] = maskMessage(re, msg)
	}
	return out
}

// unmaskMessagesForOutput returns a decoded copy of messages for session
// storage and UI history (D-176): known redaction substitutions are restored
// so a saved session keeps the user's real prompts, commands and results. The
// agent keeps the same raw conversation internally and masks every outbound
// provider request in prepareOutboundRequest, so decoding the stored copy
// never widens what leaves the process.
func unmaskMessagesForOutput(re *redact.Engine, messages []llm.Message) []llm.Message {
	if re == nil || !re.Enabled() {
		return copyMessages(messages)
	}
	out := make([]llm.Message, len(messages))
	for i, msg := range messages {
		out[i] = unmaskMessage(re, msg)
	}
	return out
}

// EOF: "redaction_gate.go"
