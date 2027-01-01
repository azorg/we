// File: "validate.go"

package idxsvc

import (
	"bytes"
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"strings"
)

// Validation limits for declarations and untrusted provider replies.
const (
	maxReplyBytes = 16 << 20
	maxFieldLen   = 4096
	maxWarnings   = 64
)

// identifier patterns for declarations.
var (
	declIDRe      = regexp.MustCompile(`^[a-z][a-z0-9-]{0,63}$`)
	declTokenRe   = regexp.MustCompile(`^[a-z0-9+]{1,16}$`)
	declKindRe    = regexp.MustCompile(`^[a-z][a-z0-9-]{0,31}$`)
	contractOps   = map[string]bool{"build": true, "query": true, "status": true}
	recordStatus  = map[Status]bool{StatusComplete: true, StatusPartial: true, StatusError: true}
	structuralAct = map[string]bool{"sym": true, "file": true, "map": true, "docs": true, "build": true, "export": true}
)

// reply is the untrusted JSON reply of one provider call.
type reply struct {
	Status    Status          `json:"status"`
	Records   json.RawMessage `json:"records"`
	Truncated bool            `json:"truncated"`
	Warnings  []string        `json:"warnings"`
	Message   string          `json:"message"`
	Files     int             `json:"files"`
	DBBytes   int64           `json:"db-bytes"`
	Contract  int             `json:"contract-version"`
	State     string          `json:"state"`

	// items are the decoded records of a query reply.
	items []Record

	// count is the reported record count of a build or status reply.
	count int
}

// validateDecl checks a provider declaration fail-closed.
func validateDecl(d Decl) error {
	if !declIDRe.MatchString(d.ID) {
		return fmt.Errorf("invalid provider id %q", d.ID)
	}
	if d.Contract != ContractVersion {
		return fmt.Errorf("provider %q: unsupported contract version %d", d.ID, d.Contract)
	}
	if len(d.Languages) == 0 {
		return fmt.Errorf("provider %q: languages are required", d.ID)
	}
	seenExt := make(map[string]string, len(d.Languages))
	for lang, exts := range d.Languages {
		if !declIDRe.MatchString(lang) {
			return fmt.Errorf("provider %q: invalid language name %q", d.ID, lang)
		}
		if len(exts) == 0 {
			return fmt.Errorf("provider %q: language %q has no extensions", d.ID, lang)
		}
		for _, ext := range exts {
			if !declTokenRe.MatchString(ext) || strings.Trim(ext, "+") == "" {
				return fmt.Errorf("provider %q: invalid extension %q", d.ID, ext)
			}
			if owner, ok := seenExt[ext]; ok {
				return fmt.Errorf("provider %q: extension %q declared by both %q and %q", d.ID, ext, owner, lang)
			}
			seenExt[ext] = lang
		}
	}
	if len(d.Kinds) == 0 {
		return fmt.Errorf("provider %q: kinds are required", d.ID)
	}
	for _, kind := range d.Kinds {
		if !declKindRe.MatchString(kind) {
			return fmt.Errorf("provider %q: invalid kind %q", d.ID, kind)
		}
	}
	if len(d.Actions) == 0 {
		return fmt.Errorf("provider %q: actions are required", d.ID)
	}
	seenAct := make(map[string]bool, len(d.Actions))
	for _, act := range d.Actions {
		if !contractOps[act] {
			return fmt.Errorf("provider %q: unknown action %q", d.ID, act)
		}
		if seenAct[act] {
			return fmt.Errorf("provider %q: duplicate action %q", d.ID, act)
		}
		seenAct[act] = true
	}
	return nil
}

// parseReply validates and sanitizes one untrusted provider reply.
func parseReply(raw json.RawMessage, id string, decl Decl, action string, opts Options) (reply, error) {
	var rp reply
	if len(bytes.TrimSpace(raw)) == 0 {
		return rp, fmt.Errorf("empty provider reply")
	}
	if len(raw) > maxReplyBytes {
		return rp, fmt.Errorf("provider reply exceeds %d bytes", maxReplyBytes)
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	if err := dec.Decode(&rp); err != nil {
		return rp, fmt.Errorf("malformed provider reply: %v", err)
	}
	if rp.Status == "" {
		rp.Status = StatusError
	}
	if !recordStatus[rp.Status] {
		return rp, fmt.Errorf("unknown provider status")
	}
	warnings, err := sanitizeList(rp.Warnings, opts.MaxRecordBytes)
	if err != nil {
		return rp, fmt.Errorf("warnings: %w", err)
	}
	rp.Warnings = warnings
	rp.Message = clipText(RedactText(rp.Message), opts.MaxRecordBytes)
	rp.State = clipText(RedactText(rp.State), opts.MaxRecordBytes)
	if rp.Files < 0 {
		rp.Files = 0
	}
	if rp.DBBytes < 0 {
		rp.DBBytes = 0
	}
	if err := decodeRecords(&rp, action, opts); err != nil {
		return rp, err
	}
	// Record queries need validated raw identities for the global cap.
	// Export retains its separate, provider-capped snapshot path.
	prepareRecord := validateRecord
	if action == "export" {
		prepareRecord = sanitizeRecord
	}
	for i := range rp.items {
		if err := prepareRecord(&rp.items[i], id, decl, rp.Status, action, opts); err != nil {
			return rp, fmt.Errorf("record %d: %w", i, err)
		}
	}
	return rp, nil
}

// decodeRecords decodes the polymorphic "records" reply field: an array of
// records for query operations and a count for build and status operations.
func decodeRecords(rp *reply, action string, opts Options) error {
	raw := bytes.TrimSpace(rp.Records)
	if len(raw) == 0 || string(raw) == "null" {
		return nil
	}
	if actionOps[action] == "query" {
		if raw[0] != '[' {
			return fmt.Errorf("records must be an array")
		}
		var items []struct {
			Record
			Owner json.RawMessage `json:"owner"`
		}
		if err := json.Unmarshal(raw, &items); err != nil {
			return fmt.Errorf("malformed records: %v", err)
		}
		if len(items) > opts.MaxRecordsPerProvider {
			return fmt.Errorf("too many records: %d", len(items))
		}
		rp.items = make([]Record, len(items))
		for i, item := range items {
			if item.Owner != nil {
				if err := json.Unmarshal(item.Owner, &item.Record.Owner); err != nil || item.Record.Owner == "" {
					return fmt.Errorf("record %d: owner must be a non-empty string", i)
				}
			}
			rp.items[i] = item.Record
		}
		rp.count = len(rp.items)
		return nil
	}
	if err := json.Unmarshal(raw, &rp.count); err != nil {
		return fmt.Errorf("records must be a number")
	}
	if rp.count < 0 {
		return fmt.Errorf("negative record count")
	}
	return nil
}

// sanitizeRecord validates and masks a record for export.
func sanitizeRecord(r *Record, id string, decl Decl, replyStatus Status, action string, opts Options) error {
	if err := validateRecord(r, id, decl, replyStatus, action, opts); err != nil {
		return err
	}
	redactRecord(r)
	return nil
}

// validateRecord validates one untrusted record and fills facade-owned fields.
func validateRecord(r *Record, id string, decl Decl, replyStatus Status, action string, opts Options) error {
	if err := validateRecordPath(r.Path); err != nil {
		// Package map records identify a directory; the workspace root is ".".
		if action != "map" || r.Kind != "package" || r.Path != "." {
			return err
		}
	}
	for _, field := range []struct {
		name  string
		value string
	}{
		{"name", r.Name}, {"owner", r.Owner}, {"kind", r.Kind}, {"language", r.Language},
	} {
		if len(field.value) > opts.MaxRecordBytes {
			return fmt.Errorf("%s too long", field.name)
		}
	}
	if len(r.Path) > opts.MaxRecordBytes {
		return fmt.Errorf("path too long")
	}
	if r.Start < 0 || r.End < 0 || r.Line < 0 {
		return fmt.Errorf("negative line range")
	}
	if r.End > 0 && (r.Start <= 0 || r.Start > r.End) {
		return fmt.Errorf("invalid line range %d-%d", r.Start, r.End)
	}
	if action == "refs" && r.Line <= 0 {
		return fmt.Errorf("refs record without line")
	}
	if r.Status == "" {
		r.Status = replyStatus
	}
	if !recordStatus[r.Status] {
		return fmt.Errorf("unknown record status")
	}
	if r.Provider != "" && r.Provider != id {
		return fmt.Errorf("record provider mismatch")
	}
	r.Provider = id
	if r.Language == "" {
		r.Language = languageFor(decl, r.Path)
	}
	warnings, err := sanitizeList(r.Warnings, opts.MaxRecordBytes)
	if err != nil {
		return fmt.Errorf("warnings: %w", err)
	}
	r.Warnings = warnings
	return nil
}

// redactRecords masks record identities after raw merging, ordering and limits.
func redactRecords(records []Record) {
	for i := range records {
		redactRecord(&records[i])
	}
}

// redactRecord masks a record before publication.
func redactRecord(r *Record) {
	r.Path = RedactText(r.Path)
	r.Name = RedactText(r.Name)
	r.Owner = RedactText(r.Owner)
	r.Kind = RedactText(r.Kind)
	r.Language = RedactText(r.Language)
}

// validateRecordPath rejects unsafe, non-clean and secret-like record paths.
func validateRecordPath(p string) error {
	if p == "" {
		return fmt.Errorf("empty record path")
	}
	if strings.ContainsRune(p, '\\') {
		return fmt.Errorf("record path must use forward slashes")
	}
	for _, r := range p {
		if r < 0x20 || r == 0x7f {
			return fmt.Errorf("record path contains control characters")
		}
	}
	if strings.HasPrefix(p, "/") {
		return fmt.Errorf("record path must be relative")
	}
	if len(p) >= 2 && p[1] == ':' {
		return fmt.Errorf("record path must be relative")
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("record path is not clean")
		}
		if secretFileName(seg) {
			return fmt.Errorf("secret-like file name rejected")
		}
	}
	return nil
}

// sanitizeList enforces the warning count limit, field length and redaction.
func sanitizeList(in []string, max int) ([]string, error) {
	if len(in) == 0 {
		return nil, nil
	}
	if len(in) > maxWarnings {
		return nil, fmt.Errorf("too many entries: %d", len(in))
	}
	out := make([]string, 0, len(in))
	for _, item := range in {
		out = append(out, clipText(RedactText(item), max))
	}
	return out, nil
}

// clipText truncates s to max bytes, cutting on a rune boundary.
func clipText(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	cut := max
	for cut > 0 && !utf8Start(s[cut]) {
		cut--
	}
	return s[:cut]
}

// utf8Start reports whether b starts a UTF-8 sequence.
func utf8Start(b byte) bool {
	return b&0xC0 != 0x80
}

// languageFor returns the declared language owning the path extension.
func languageFor(decl Decl, p string) string {
	ext := strings.TrimPrefix(strings.ToLower(path.Ext(p)), ".")
	if ext == "" {
		return ""
	}
	for _, lang := range sortedKeys(decl.Languages) {
		for _, e := range decl.Languages[lang] {
			if e == ext {
				return lang
			}
		}
	}
	return ""
}

// supportsOp reports whether the declaration covers a contract operation.
func supportsOp(d Decl, op string) bool {
	for _, act := range d.Actions {
		if act == op {
			return true
		}
	}
	return false
}

// declaresLanguage reports whether the declaration covers a language name.
func declaresLanguage(d Decl, lang string) bool {
	_, ok := d.Languages[lang]
	return ok
}

// declaresExtension reports whether the declaration covers a file extension.
func declaresExtension(d Decl, ext string) bool {
	for _, exts := range d.Languages {
		for _, e := range exts {
			if e == ext {
				return true
			}
		}
	}
	return false
}

// coverageKeys returns the language and extension keys owned by a declaration.
func coverageKeys(d Decl) (langs, exts []string) {
	for _, lang := range sortedKeys(d.Languages) {
		langs = append(langs, lang)
		exts = append(exts, d.Languages[lang]...)
	}
	return langs, exts
}

// EOF: "validate.go"
