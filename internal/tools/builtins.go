// File: "builtins.go"

package tools

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// NewBuiltins returns a registry with read, write, edit, bash, grep, find
// and ls. Web tools are optional and inactive by default; use
// NewDefaultBuiltins when only default-active tools are wanted. The idx tool
// is registered by the command layer only while an index provider is active.
func NewBuiltins() *Registry {
	r := NewRegistry()
	r.Register(Tool{
		Name:        "read",
		Description: "Read a text file from the working directory. Paths are relative to the working directory.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":   map[string]any{"type": "string", "description": "File path relative to cwd."},
				"offset": map[string]any{"type": "integer", "description": "Optional 1-based first line."},
				"limit":  map[string]any{"type": "integer", "description": "Optional maximum number of lines."},
			},
			"required": []any{"path"},
		},
		Handler: handleRead,
	})
	r.Register(Tool{
		Name:        "write",
		Description: "Write a file (create parent directories and overwrite existing content).",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":    map[string]any{"type": "string", "description": "File path relative to cwd."},
				"content": map[string]any{"type": "string", "description": "File content."},
			},
			"required": []any{"path", "content"},
		},
		Handler: handleWrite,
	})
	r.Register(Tool{
		Name:        "edit",
		Description: "Replace an exact text fragment in a file. Fails if the old text is missing or ambiguous.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path":        map[string]any{"type": "string", "description": "File path relative to cwd."},
				"old":         map[string]any{"type": "string", "description": "Exact text to replace."},
				"new":         map[string]any{"type": "string", "description": "Replacement text."},
				"replace_all": map[string]any{"type": "boolean", "description": "Replace all occurrences."},
			},
			"required": []any{"path", "old", "new"},
		},
		Handler: handleEdit,
	})
	r.Register(Tool{
		Name:        "bash",
		Description: "Run a shell command in the working directory and return combined stdout/stderr and exit code. Use timeout_ms for long-running commands; grep/rg exit code 1 means no matches.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"command":    map[string]any{"type": "string", "description": "Shell command to run."},
				"timeout_ms": map[string]any{"type": "integer", "description": fmt.Sprintf("Timeout in milliseconds (default %d).", int(DefaultBashTimeout/time.Millisecond))},
			},
			"required": []any{"command"},
		},
		Handler: handleBash,
	})
	r.Register(Tool{
		Name:        "grep",
		Description: "Search file contents with a regular expression from the working directory.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern": map[string]any{"type": "string", "description": "Go regular expression."},
				"path":    map[string]any{"type": "string", "description": "Optional subdirectory or file."},
			},
			"required": []any{"pattern"},
		},
		Handler: handleGrep,
	})
	r.Register(Tool{
		Name:        "find",
		Description: "Find file paths under the working directory matching a substring or glob pattern.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"pattern": map[string]any{"type": "string", "description": "Substring or glob matched against relative path."},
				"path":    map[string]any{"type": "string", "description": "Optional subdirectory."},
			},
			"required": []any{"pattern"},
		},
		Handler: handleFind,
	})
	r.Register(Tool{
		Name:        "ls",
		Description: "List directory entries under the working directory.",
		Schema: map[string]any{
			"type": "object",
			"properties": map[string]any{
				"path": map[string]any{"type": "string", "description": "Optional directory path relative to cwd."},
			},
		},
		Handler: handleLS,
	})
	registerHandbookTool(r)
	registerWebTools(r)
	return r
}

// NewDefaultBuiltins returns the default-active built-in tools without
// optional tools such as web_search/web_fetch (off by default, REQ-TOOL-004).
func NewDefaultBuiltins() *Registry {
	all := NewBuiltins()
	out := NewRegistry()
	optional := map[string]bool{}
	for _, name := range OptionalBuiltinNames() {
		optional[name] = true
	}
	for _, name := range all.Names() {
		if optional[name] {
			continue
		}
		if tool, ok := all.Get(name); ok {
			out.Register(tool)
		}
	}
	return out
}

type readInput struct {
	Path   string `json:"path"`
	Offset int    `json:"offset"`
	Limit  int    `json:"limit"`
}

func handleRead(ctx context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in readInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	path, err := resolvePath(workDir, in.Path, pol, false)
	if err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	budget := limitsFrom(ctx).maxReadBytes()
	data, err := readForValidation(path, max(16<<20, budget))
	if err != nil {
		return Result{Output: fmt.Sprintf("read %s: %v", in.Path, err), IsError: true}, nil
	}
	if !pol.AllowSecretReads && ContainsSecretContent(data) {
		return Result{Output: fmt.Sprintf("secret content detected in %s: read denied (secret content is not sent to the model by default)", in.Path), IsError: true}, nil
	}
	data = readLineRange(data, in.Offset, in.Limit)
	if len(data) <= budget {
		return Result{Output: string(data)}, nil
	}
	// Back up only if the chosen byte boundary bisects a valid UTF-8 rune.
	start := budget
	for start > 0 && budget-start < utf8.UTFMax && !utf8.RuneStart(data[start]) {
		start--
	}
	if _, size := utf8.DecodeRune(data[start:]); size > budget-start {
		budget = start
	}
	if budget == 0 {
		return Result{Output: "...[truncated]"}, nil
	}
	return Result{Output: string(data[:budget]) + "\n...[truncated]"}, nil
}

func readForValidation(path string, ceiling int) ([]byte, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if !before.Mode().IsRegular() {
		return nil, errors.New("not a regular file")
	}
	// #nosec G304 -- workspace path resolved and permission-checked by resolvePath
	f, err := os.OpenFile(path, os.O_RDONLY|readOpenFlags, 0)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(before, info) {
		return nil, errors.New("file changed before reading")
	}
	tooLarge := fmt.Errorf("file exceeds read validation limit of %d bytes", ceiling)
	if info.Size() > int64(ceiling) {
		return nil, tooLarge
	}
	data, err := io.ReadAll(io.LimitReader(f, int64(ceiling)))
	if err != nil {
		return nil, err
	}
	if len(data) == ceiling {
		// Probe for EOF separately so even a maximum int budget cannot overflow.
		var extra [1]byte
		if _, err := io.ReadFull(f, extra[:]); err == nil {
			return nil, tooLarge
		} else if !errors.Is(err, io.EOF) {
			return nil, err
		}
	}
	return data, nil
}

func readLineRange(data []byte, offset, limit int) []byte {
	// Count down rather than adding offset and limit, which are untrusted ints.
	for ; offset > 1; offset-- {
		_, rest, found := bytes.Cut(data, []byte("\n"))
		if !found {
			return nil
		}
		data = rest
	}
	for rest := data; limit > 0; limit-- {
		_, next, found := bytes.Cut(rest, []byte("\n"))
		if !found {
			break
		}
		if limit == 1 {
			return data[:len(data)-len(next)-1]
		}
		rest = next
	}
	return data
}

type writeInput struct {
	Path    string `json:"path"`
	Content string `json:"content"`
}

func handleWrite(ctx context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in writeInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	path, err := resolvePath(workDir, in.Path, pol, true)
	if err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	// #nosec G301 -- workspace directory created for a tool write (0755 tool default)
	if err := os.MkdirAll(filepath.Dir(path), dirPerm); err != nil {
		return Result{Output: fmt.Sprintf("mkdir %s: %v", in.Path, err), IsError: true}, nil
	}
	if _, err := snapshotBeforeWrite(path, workDir, limitsFrom(ctx).SnapshotDir); err != nil {
		return Result{Output: fmt.Sprintf("snapshot %s: %v", in.Path, err), IsError: true}, nil
	}
	// #nosec G306 -- workspace file written by the write tool (0644 default)
	if err := os.WriteFile(path, []byte(in.Content), filePerm); err != nil {
		return Result{Output: fmt.Sprintf("write %s: %v", in.Path, err), IsError: true}, nil
	}
	return Result{Output: fmt.Sprintf("wrote %d bytes to %s", len(in.Content), in.Path)}, nil
}

type editInput struct {
	Path       string `json:"path"`
	Old        string `json:"old"`
	New        string `json:"new"`
	ReplaceAll bool   `json:"replace_all"`
}

func handleEdit(ctx context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in editInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	if in.Old == "" {
		return Result{Output: "old text is empty", IsError: true}, nil
	}
	path, err := resolvePath(workDir, in.Path, pol, false)
	if err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	// #nosec G304 -- workspace path resolved and permission-checked by resolvePath
	data, err := os.ReadFile(path)
	if err != nil {
		return Result{Output: fmt.Sprintf("read %s: %v", in.Path, err), IsError: true}, nil
	}
	text := string(data)
	count := strings.Count(text, in.Old)
	if count == 0 {
		return Result{Output: fmt.Sprintf("edit %s: old text not found; read the file or relevant lines and retry once with the exact text", in.Path), IsError: true}, nil
	}
	if count > 1 && !in.ReplaceAll {
		return Result{Output: fmt.Sprintf("edit %s: old text occurs %d times (use replace_all)", in.Path, count), IsError: true}, nil
	}
	if in.ReplaceAll {
		text = strings.ReplaceAll(text, in.Old, in.New)
	} else {
		text = strings.Replace(text, in.Old, in.New, 1)
	}
	info, _ := os.Stat(path)
	perm := os.FileMode(filePerm)
	if info != nil {
		perm = info.Mode().Perm()
	}
	if _, err := snapshotBeforeWrite(path, workDir, limitsFrom(ctx).SnapshotDir); err != nil {
		return Result{Output: fmt.Sprintf("snapshot %s: %v", in.Path, err), IsError: true}, nil
	}
	// #nosec G703 -- workspace path resolved and permission-checked by resolvePath
	if err := os.WriteFile(path, []byte(text), perm); err != nil {
		return Result{Output: fmt.Sprintf("write %s: %v", in.Path, err), IsError: true}, nil
	}
	return Result{Output: fmt.Sprintf("edited %s (%d replacement(s))", in.Path, count)}, nil
}

type bashInput struct {
	Command   string `json:"command"`
	TimeoutMS int    `json:"timeout_ms"`
}

func handleBash(ctx context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in bashInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	if strings.TrimSpace(in.Command) == "" {
		return Result{Output: "command is required", IsError: true}, nil
	}
	pol.AllowPrivilegeEscalation = PrivGuardFrom(ctx).Off()
	if err := checkBashCommand(workDir, in.Command, pol); err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	timeout := limitsFrom(ctx).bashTimeout()
	if in.TimeoutMS > 0 {
		timeout = time.Duration(in.TimeoutMS) * time.Millisecond
		if timeout > maxBashTimeout {
			timeout = maxBashTimeout
		}
	}
	runCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	limits := limitsFrom(ctx)
	shellCommand := in.Command
	if limits.MemoryMB > 0 {
		shellCommand = fmt.Sprintf("ulimit -v %d 2>/dev/null || exit %d; %s", limits.MemoryMB*ulimitKBPerMB, shellUlimitFailExit, shellCommand)
	}
	if limits.ProcessMax > 0 {
		shellCommand = fmt.Sprintf("ulimit -u %d 2>/dev/null || exit %d; %s", limits.ProcessMax, shellUlimitFailExit, shellCommand)
	}
	if limits.FileSizeMB > 0 {
		shellCommand = fmt.Sprintf("ulimit -f %d 2>/dev/null || exit %d; %s", limits.FileSizeMB*ulimitBlocksPerMB, shellUlimitFailExit, shellCommand)
	}
	prog, args := sandboxedCommand(workDir, shellCommand, pol)
	// #nosec G204 -- bash tool explicitly runs the guarded shell command
	cmd := exec.CommandContext(runCtx, prog, args...)
	// Bound the wait for inherited stdout/stderr pipes after cancellation so
	// background children cannot keep the tool call hanging past its timeout.
	cmd.WaitDelay = bashWaitDelay
	if prog == "bash" {
		cmd.Dir = workDir
	}
	cmd.Env = sanitizedEnv()
	limit := limitsFrom(ctx).maxOutputBytes()
	buf := &limitedBuffer{limit: limit}
	cmd.Stdout = buf
	cmd.Stderr = buf
	start := time.Now()
	// Kill the whole process group on timeout/cancel so background children do
	// not survive the tool call (REQ-SEC-033/038).
	err := shellRunner(cmd)
	elapsed := time.Since(start).Round(time.Millisecond)
	output := buf.String()
	if errors.Is(runCtx.Err(), context.DeadlineExceeded) {
		return Result{Output: fmt.Sprintf("command timed out after %s (elapsed %s, cause: %v); process group killed\n%s\nhint: for long-running commands set timeout_ms explicitly or split the command into smaller steps.", timeout, elapsed, runCtx.Err(), output), IsError: true}, nil
	}
	if runCtx.Err() != nil {
		return Result{Output: fmt.Sprintf("command canceled after %s (cause: %v); process group killed\n%s", elapsed, runCtx.Err(), output), IsError: true}, nil
	}
	if err != nil {
		code := -1
		var ee *exec.ExitError
		if errors.As(err, &ee) {
			code = ee.ExitCode()
		}
		result := fmt.Sprintf("exit code %d\n%s", code, output)
		if strings.TrimSpace(output) == "" && shellHasOutputRedirect(in.Command) {
			result += "\nhint: command exited non-zero with no output; if output was redirected to a file, read that log or rerun without redirecting output."
		}
		return Result{Output: result, IsError: true}, nil
	}
	return Result{Output: output}, nil
}

type grepInput struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
}

func handleGrep(ctx context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in grepInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	re, err := regexp.Compile(in.Pattern)
	if err != nil {
		return Result{Output: "invalid regexp: " + err.Error(), IsError: true}, nil
	}
	root := workDir
	if in.Path != "" {
		p, err := resolvePath(workDir, in.Path, pol, false)
		if err != nil {
			return Result{Output: err.Error(), IsError: true}, nil
		}
		root = p
	}
	var out []string
	limit := limitsFrom(ctx).maxSearchLines()
	truncated := false
	walkFiles(root, func(path string) bool {
		abs, err := filepath.Abs(path)
		if err != nil {
			return true
		}
		target, err := resolvePath(workDir, abs, pol, false)
		if err != nil {
			return true
		}
		// #nosec G304 -- each file is resolved and permission-checked by resolvePath
		data, err := os.ReadFile(target)
		if err != nil || bytes.IndexByte(data, 0) >= 0 {
			return true
		}
		if !pol.AllowSecretReads && ContainsSecretContent(data) {
			return true
		}
		rel, _ := filepath.Rel(workDir, path)
		lineNumber := 0
		for line := range bytes.SplitSeq(data, []byte("\n")) {
			lineNumber++
			if re.Match(line) {
				if len(out) == limit {
					truncated = true
					return false
				}
				out = append(out, fmt.Sprintf("%s:%d:%s", rel, lineNumber, line))
			}
		}
		return true
	})
	if truncated {
		out = append(out, "...[truncated]")
	}
	if len(out) == 0 {
		return Result{Output: "no matches"}, nil
	}
	return Result{Output: strings.Join(out, "\n")}, nil
}

type findInput struct {
	Pattern string `json:"pattern"`
	Path    string `json:"path"`
}

func handleFind(_ context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in findInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	if in.Pattern == "" {
		return Result{Output: "pattern is required", IsError: true}, nil
	}
	root := workDir
	if in.Path != "" {
		p, err := resolvePath(workDir, in.Path, pol, false)
		if err != nil {
			return Result{Output: err.Error(), IsError: true}, nil
		}
		root = p
	}
	var out []string
	walkPaths(root, func(path string) bool {
		rel, _ := filepath.Rel(workDir, path)
		if strings.Contains(rel, in.Pattern) {
			out = append(out, rel)
		} else if ok, _ := filepath.Match(in.Pattern, filepath.Base(path)); ok {
			out = append(out, rel)
		}
		return true
	})
	if len(out) == 0 {
		return Result{Output: "no matches"}, nil
	}
	return Result{Output: strings.Join(out, "\n")}, nil
}

type lsInput struct {
	Path string `json:"path"`
}

func handleLS(_ context.Context, workDir string, raw json.RawMessage, pol Policy) (Result, error) {
	var in lsInput
	if err := json.Unmarshal(raw, &in); err != nil {
		return Result{Output: "invalid input: " + err.Error(), IsError: true}, nil
	}
	path, err := resolvePath(workDir, defaultPath(in.Path, "."), pol, false)
	if err != nil {
		return Result{Output: err.Error(), IsError: true}, nil
	}
	entries, err := os.ReadDir(path)
	if err != nil {
		return Result{Output: fmt.Sprintf("ls %s: %v", path, err), IsError: true}, nil
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		name := e.Name()
		if e.IsDir() {
			name += "/"
		}
		names = append(names, name)
	}
	sort.Strings(names)
	if len(names) == 0 {
		return Result{Output: "(empty directory)"}, nil
	}
	return Result{Output: strings.Join(names, "\n")}, nil
}

func defaultPath(value, fallback string) string {
	if strings.TrimSpace(value) == "" {
		return fallback
	}
	return value
}

// limitedBuffer keeps at most limit bytes and discards the rest so huge
// command output cannot exhaust memory.
type limitedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.limit = DefaultMaxOutputBytes
	}
	if remaining := b.limit - b.buf.Len(); remaining > 0 {
		if len(p) <= remaining {
			b.buf.Write(p)
		} else {
			b.buf.Write(p[:remaining])
			b.truncated = true
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

func (b *limitedBuffer) String() string {
	if b.truncated {
		return b.buf.String() + "\n...[truncated]"
	}
	return b.buf.String()
}

func shouldSkipDir(name string) bool {
	switch name {
	case ".git", "node_modules", "bin", "dist", "vendor", ".cache":
		return true
	default:
		return false
	}
}

func walkFiles(root string, visit func(path string) bool) {
	walkPaths(root, func(path string) bool {
		if info, err := os.Stat(path); err == nil && !info.IsDir() {
			return visit(path)
		}
		return true
	})
}

func walkPaths(root string, visit func(path string) bool) {
	visited := 0
	_ = filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() && shouldSkipDir(d.Name()) {
			return filepath.SkipDir
		}
		visited++
		if visited > maxWalkFiles {
			return fs.SkipAll
		}
		if path != root && !visit(path) {
			return fs.SkipAll
		}
		return nil
	})
}

// EOF: "builtins.go"
