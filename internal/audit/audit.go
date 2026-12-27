// File: "audit.go"

package audit

import (
	"bufio"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// Entry is one normalized audit-journal record. It intentionally stores
// digests instead of raw tool arguments/resources so secrets never reach the
// journal.
type Entry struct {
	Time           string `json:"time"`
	Kind           string `json:"kind"`
	Session        string `json:"session,omitempty"`
	Actor          string `json:"actor,omitempty"`
	Tool           string `json:"tool,omitempty"`
	CallIDDigest   string `json:"call-id-digest,omitempty"`
	ResourceDigest string `json:"resource-digest,omitempty"`
	ArgsDigest     string `json:"args-digest,omitempty"`
	Workspace      string `json:"workspace-digest,omitempty"`
	Mode           string `json:"mode,omitempty"`
	Rule           string `json:"rule,omitempty"`
	Decision       string `json:"decision"`
	Approver       string `json:"approver,omitempty"`
	Code           string `json:"code,omitempty"`
}

// DefaultDir returns the audit directory. WE_AUDIT_DIR overrides the default
// ~/.we/audit location (tests and isolated deployments).
func DefaultDir() string {
	if dir := strings.TrimSpace(os.Getenv("WE_AUDIT_DIR")); dir != "" {
		return dir
	}
	if dir := strings.TrimSpace(os.Getenv("WE_AGENT_DIR")); dir != "" {
		return filepath.Join(dir, "audit")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(DefaultAgentDirName, DefaultSubdirName)
	}
	return filepath.Join(home, DefaultAgentDirName, DefaultSubdirName)
}

// FilePath returns the journal path for dir (DefaultDir when empty).
func FilePath(dir string) string {
	if strings.TrimSpace(dir) == "" {
		dir = DefaultDir()
	}
	return filepath.Join(dir, DefaultJournalFileName)
}

// Digest returns the SHA-256 hex digest of s.
func Digest(s string) string {
	sum := sha256.Sum256([]byte(s))
	return hex.EncodeToString(sum[:])
}

// NormalizeArgs canonicalizes JSON tool arguments (sorted object keys, compact
// form) and returns a digest; invalid/non-JSON input is digested verbatim.
func NormalizeArgs(raw []byte) string {
	trimmed := strings.TrimSpace(string(raw))
	if trimmed == "" {
		return Digest("")
	}
	var v any
	if err := json.Unmarshal([]byte(trimmed), &v); err != nil {
		return Digest(trimmed)
	}
	canonical, err := json.Marshal(v)
	if err != nil {
		return Digest(trimmed)
	}
	return Digest(string(canonical))
}

// Recorder appends entries to the audit journal. It is safe for concurrent use.
type Recorder struct {
	mu   sync.Mutex
	path string
	f    *os.File
}

// Open opens (creating if needed) the audit journal in dir.
func Open(dir string) (*Recorder, error) {
	path := FilePath(dir)
	if err := os.MkdirAll(filepath.Dir(path), auditDirPerm); err != nil {
		return nil, fmt.Errorf("audit: mkdir: %w", err)
	}
	// #nosec G302 -- audit directory is private 0700; Chmod enforces the directory mode
	_ = os.Chmod(filepath.Dir(path), auditDirPerm)
	// #nosec G304 -- audit journal path is fixed under the agent audit directory
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND|O_NOFOLLOW, auditFilePerm)
	if err != nil {
		return nil, fmt.Errorf("audit: open %s: %w", path, err)
	}
	_ = os.Chmod(path, auditFilePerm)
	return &Recorder{path: path, f: f}, nil
}

// Path returns the journal file path.
func (r *Recorder) Path() string {
	if r == nil {
		return ""
	}
	return r.path
}

// Record appends one entry, filling time when empty.
func (r *Recorder) Record(e Entry) error {
	if r == nil {
		return nil
	}
	if strings.TrimSpace(e.Time) == "" {
		e.Time = time.Now().UTC().Format(time.RFC3339Nano)
	}
	data, err := json.Marshal(e)
	if err != nil {
		return err
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return errors.New("audit: recorder is closed")
	}
	_, err = r.f.Write(append(data, '\n'))
	return err
}

// Close closes the journal file.
func (r *Recorder) Close() error {
	if r == nil {
		return nil
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.f == nil {
		return nil
	}
	err := r.f.Close()
	r.f = nil
	return err
}

// RecordFile appends a single entry without keeping the journal open.
func RecordFile(dir string, e Entry) error {
	rec, err := Open(dir)
	if err != nil {
		return err
	}
	err = rec.Record(e)
	if cerr := rec.Close(); err == nil {
		err = cerr
	}
	return err
}

// Read returns all valid journal entries in append order.
func Read(dir string) ([]Entry, error) {
	path := FilePath(dir)
	// #nosec G304 -- audit journal path is fixed under the agent audit directory
	f, err := os.Open(path)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, nil
		}
		return nil, fmt.Errorf("audit: read %s: %w", path, err)
	}
	defer func() { _ = f.Close() }()
	var out []Entry
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, scanInitialBuffer), scanMaxBuffer)
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if line == "" {
			continue
		}
		var e Entry
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			continue
		}
		// Accept legacy snake_case digest keys in existing append-only journals.
		var legacy map[string]json.RawMessage
		if err := json.Unmarshal([]byte(line), &legacy); err == nil {
			changed := false
			for from, to := range map[string]string{
				"call_id_digest":   "call-id-digest",
				"resource_digest":  "resource-digest",
				"args_digest":      "args-digest",
				"workspace_digest": "workspace-digest",
			} {
				if v, ok := legacy[from]; ok {
					if _, exists := legacy[to]; !exists {
						legacy[to] = v
					}
					delete(legacy, from)
					changed = true
				}
			}
			if changed {
				if normalized, merr := json.Marshal(legacy); merr == nil {
					var ne Entry
					if uerr := json.Unmarshal(normalized, &ne); uerr == nil {
						e = ne
					}
				}
			}
		}
		out = append(out, e)
	}
	if err := sc.Err(); err != nil {
		return out, err
	}
	return out, nil
}

// Filter selects entries by kind/tool/decision (empty means any) and limits
// the result to the most recent limit entries (0 means all).
func Filter(entries []Entry, kind, tool, decision string, limit int) []Entry {
	var out []Entry
	for _, e := range entries {
		if kind != "" && e.Kind != kind {
			continue
		}
		if tool != "" && e.Tool != tool {
			continue
		}
		if decision != "" && e.Decision != decision {
			continue
		}
		out = append(out, e)
	}
	if limit > 0 && len(out) > limit {
		out = out[len(out)-limit:]
	}
	return out
}

// FormatEntry renders one entry as a compact single-line human record.
func FormatEntry(e Entry) string {
	parts := []string{e.Time, e.Kind, e.Decision}
	if e.Tool != "" {
		parts = append(parts, "tool="+e.Tool)
	}
	if e.Actor != "" {
		parts = append(parts, "actor="+e.Actor)
	}
	if e.Mode != "" {
		parts = append(parts, "mode="+e.Mode)
	}
	if e.Rule != "" {
		parts = append(parts, "rule="+e.Rule)
	}
	if e.Approver != "" {
		parts = append(parts, "approver="+e.Approver)
	}
	if e.Code != "" {
		parts = append(parts, "code="+e.Code)
	}
	if e.ResourceDigest != "" {
		d := e.ResourceDigest
		if len(d) > digestPreviewLen {
			d = d[:digestPreviewLen]
		}
		parts = append(parts, "resource="+d)
	}
	if e.ArgsDigest != "" {
		d := e.ArgsDigest
		if len(d) > digestPreviewLen {
			d = d[:digestPreviewLen]
		}
		parts = append(parts, "args="+d)
	}
	return strings.Join(parts, " ")
}

// SortedKeys returns map keys in deterministic order (helper for tests/tools).
func SortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

// EOF: "audit.go"
