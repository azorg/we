// File: "fs_commands.go"

package tui

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/azorg/cterm/pkg/expandhome"
)

const (
	// lsOutputLimitBytes bounds captured ls stdout/stderr.
	lsOutputLimitBytes = 256 * 1024

	// lsOutputMaxLines bounds lines shown in the transcript block.
	lsOutputMaxLines = 200
)

var errLSTimeout = errors.New("timed out")

// lsWorkDir returns the absolute session working directory.
func (s *session) lsWorkDir() (string, error) {
	wd := s.opts.WorkDir
	if wd == "" {
		var err error
		wd, err = os.Getwd()
		if err != nil {
			return "", err
		}
	}
	return filepath.Abs(wd)
}

// handlePWD implements /pwd and outputs the absolute session working directory.
func (s *session) handlePWD(args []string) string {
	if len(args) > 0 {
		return "error: pwd: no arguments accepted (usage: /pwd)"
	}
	wd, err := s.lsWorkDir()
	if err != nil {
		return "error: pwd: " + err.Error()
	}
	return wd
}

// currentWorkDir returns the session working directory or the process cwd.
func (s *session) currentWorkDir() string {
	if wd := strings.TrimSpace(s.opts.WorkDir); wd != "" {
		return wd
	}
	if wd, err := os.Getwd(); err == nil && wd != "" {
		return wd
	}
	return "."
}

// footerWorkDir shows the logical route without using it as a workspace root.
func (s *session) footerWorkDir() string {
	dir := s.logicalWorkDir
	if dir == "" {
		dir = s.opts.WorkDir
	}
	return sanitize(displayHomePath(dir))
}

// cdBaseDir uses the logical route only while it still identifies the workspace.
func (s *session) cdBaseDir() string {
	physical := s.currentWorkDir()
	if logical := s.logicalWorkDir; logical != "" && logical != physical {
		alias, err := os.Stat(logical)
		if err == nil {
			actual, err := os.Stat(physical)
			if err == nil && os.SameFile(alias, actual) {
				return logical
			}
		}
	}
	return physical
}

// handleCD implements /cd [path]: switch the session working directory and
// reload workspace-dependent state. Without a path it changes to $HOME.
func (s *session) handleCD(args []string) string {
	if s.busy {
		return "error: cd: session is busy; wait for the current turn to finish"
	}
	if len(args) > 1 {
		return "error: cd: too many arguments (usage: /cd [path])"
	}
	raw := ""
	if len(args) == 1 {
		raw = args[0]
	}
	var expanded string
	if raw == "" {
		home, err := os.UserHomeDir()
		if err != nil || strings.TrimSpace(home) == "" {
			return "error: cd: cannot determine home directory"
		}
		expanded = home
	} else {
		var err error
		expanded, err = expandhome.ExpandHome(raw)
		if err != nil {
			return "error: cd: " + err.Error()
		}
	}
	target := expanded
	if !filepath.IsAbs(target) {
		target = filepath.Join(s.cdBaseDir(), target)
	}
	target, err := filepath.Abs(target)
	if err != nil {
		return "error: cd: " + err.Error()
	}
	info, err := os.Stat(target)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return fmt.Sprintf("error: cd: %s: no such file or directory", raw)
		}
		return "error: cd: " + err.Error()
	}
	if !info.IsDir() {
		return fmt.Sprintf("error: cd: %s: not a directory", raw)
	}
	canonical, err := s.switchWorkDir(target)
	if err != nil {
		return "error: cd: " + err.Error()
	}
	return "cwd: " + canonical
}

// expandTildeArg expands a leading ~/ (or bare ~) in one ls path argument.
func expandTildeArg(arg string) string {
	if arg == "~" || strings.HasPrefix(arg, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			if arg == "~" {
				return home
			}
			return filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(arg, "~/")))
		}
	}
	return arg
}

func (s *session) lsTimeout() time.Duration {
	if s.cfg.Limits.BashTimeoutMS > 0 {
		return time.Duration(s.cfg.Limits.BashTimeoutMS) * time.Millisecond
	}
	return shellFallbackTimeout
}

// boundedOutput captures output up to a byte limit without failing writes.
type boundedOutput struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *boundedOutput) Write(p []byte) (int, error) {
	if b.limit <= 0 {
		b.limit = lsOutputLimitBytes
	}
	rem := b.limit - b.buf.Len()
	if rem > 0 {
		if len(p) > rem {
			b.buf.Write(p[:rem])
			b.truncated = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return len(p), nil
}

// runSystemLS executes the system ls binary with argv (no shell) in workDir.
// A start error or timeout is returned; non-zero exit codes are returned in
// code with any captured output.
func runSystemLS(workDir, lsPath string, args []string, timeout time.Duration) (string, int, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	var stdout, stderr boundedOutput
	// #nosec G204 -- ls path resolved from PATH for the /ls command
	cmd := exec.CommandContext(ctx, lsPath, args...)
	cmd.Dir = workDir
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	out := strings.TrimRight(stdout.buf.String(), "\n")
	errText := strings.TrimRight(stderr.buf.String(), "\n")
	combined := joinLSOutput(out, errText)
	if err == nil {
		return combined, 0, nil
	}
	if ctx.Err() == context.DeadlineExceeded {
		return combined, 124, errLSTimeout
	}
	var ee *exec.ExitError
	if errors.As(err, &ee) {
		return combined, ee.ExitCode(), nil
	}
	return combined, 0, err
}

func joinLSOutput(stdout, stderr string) string {
	switch {
	case stdout == "":
		return stderr
	case stderr == "":
		return stdout
	default:
		return stdout + "\n" + stderr
	}
}

// limitLSOutput trims trailing newlines and caps the transcript block at
// lsOutputMaxLines lines with a trailing "... +N more" marker.
func limitLSOutput(out string) string {
	out = strings.TrimRight(out, "\n")
	if out == "" {
		return ""
	}
	lines := strings.Split(out, "\n")
	if len(lines) > lsOutputMaxLines {
		extra := len(lines) - lsOutputMaxLines
		kept := append([]string(nil), lines[:lsOutputMaxLines]...)
		kept = append(kept, fmt.Sprintf("... +%d more", extra))
		return strings.Join(kept, "\n")
	}
	return out
}

// handleLS implements /ls [ls-arguments...]: the same arguments as ls are
// passed as argv (no shell) to the system ls in the session working directory.
// When ls is unavailable a built-in read-only fallback supports common flags.
func (s *session) handleLS(args []string) string {
	wd, err := s.lsWorkDir()
	if err != nil {
		return "error: ls: " + err.Error()
	}
	outArgs := make([]string, len(args))
	for i, a := range args {
		outArgs[i] = expandTildeArg(a)
	}
	lsPath, lookErr := exec.LookPath("ls")
	if lookErr == nil {
		out, code, runErr := runSystemLS(wd, lsPath, outArgs, s.lsTimeout())
		if runErr == nil {
			if code != 0 {
				msg := strings.TrimSpace(out)
				if msg == "" {
					msg = fmt.Sprintf("exit status %d", code)
				} else {
					msg += fmt.Sprintf(" (exit %d)", code)
				}
				return "error: ls: " + limitLSOutput(msg)
			}
			return limitLSOutput(out)
		}
		if errors.Is(runErr, errLSTimeout) {
			return "error: ls: " + runErr.Error()
		}
		// The binary could not be started; fall through to the built-in.
	}
	out, fbErr := builtinLS(outArgs, wd)
	if fbErr != nil {
		if strings.TrimSpace(out) != "" {
			return "error: ls: " + fbErr.Error() + "\n" + limitLSOutput(out)
		}
		return "error: ls: " + fbErr.Error()
	}
	return limitLSOutput(out)
}

type lsFlags struct {
	long, human, all, almostAll, classify bool
	recursive, byTime, bySize, reverse    bool
	dirOnly                               bool
}

type lsItem struct {
	name  string
	info  fs.FileInfo
	isDir bool
}

// parseLSArgs parses the fallback flag subset; unknown flags are errors.
func parseLSArgs(args []string) (lsFlags, []string, error) {
	var f lsFlags
	var paths []string
	end := false
	for _, a := range args {
		if end || a == "" || a == "-" || !strings.HasPrefix(a, "-") {
			paths = append(paths, a)
			continue
		}
		if a == "--" {
			end = true
			continue
		}
		if strings.HasPrefix(a, "--") {
			return f, nil, fmt.Errorf("unsupported option %q", a)
		}
		for _, r := range a[1:] {
			switch r {
			case 'l':
				f.long = true
			case 'h':
				f.human = true
			case 'a':
				f.all = true
			case 'A':
				f.almostAll = true
			case '1':
			case 'F':
				f.classify = true
			case 'R':
				f.recursive = true
			case 't':
				f.byTime = true
			case 'r':
				f.reverse = true
			case 'S':
				f.bySize = true
			case 'd':
				f.dirOnly = true
			default:
				return f, nil, fmt.Errorf("unsupported option -%c", r)
			}
		}
	}
	return f, paths, nil
}

// builtinLS is the stdlib fallback used when no ls binary is available.
func builtinLS(args []string, workDir string) (string, error) {
	flags, paths, err := parseLSArgs(args)
	if err != nil {
		return "", err
	}
	if len(paths) == 0 {
		paths = []string{"."}
	}
	multi := len(paths) > 1
	var out []string
	var errs []string
	for _, p := range paths {
		full := p
		if !filepath.IsAbs(full) {
			full = filepath.Join(workDir, full)
		}
		info, serr := os.Stat(full)
		if serr != nil {
			errs = append(errs, fmt.Sprintf("cannot access '%s': %v", p, serr))
			continue
		}
		if !info.IsDir() || flags.dirOnly {
			items := []lsItem{{name: p, info: info, isDir: info.IsDir()}}
			out = append(out, formatLSItems(items, flags)...)
			continue
		}
		header := flags.recursive || multi
		walkBuiltinLS(full, p, flags, header, &out, &errs)
	}
	text := strings.Join(out, "\n")
	if len(errs) > 0 {
		return text, errors.New(strings.Join(errs, "\n"))
	}
	return text, nil
}

func walkBuiltinLS(dirFull, display string, flags lsFlags, header bool, out *[]string, errs *[]string) {
	entries, err := os.ReadDir(dirFull)
	if err != nil {
		*errs = append(*errs, fmt.Sprintf("cannot open directory '%s': %v", display, err))
		return
	}
	items := buildLSItems(dirFull, entries, flags)
	if header {
		if len(*out) > 0 {
			*out = append(*out, "")
		}
		*out = append(*out, display+":")
	}
	*out = append(*out, formatLSItems(items, flags)...)
	if !flags.recursive {
		return
	}
	for _, it := range items {
		if !it.isDir || it.name == "." || it.name == ".." {
			continue
		}
		child := filepath.Join(dirFull, it.name)
		if fi, lerr := os.Lstat(child); lerr == nil && fi.Mode()&os.ModeSymlink != 0 {
			continue
		}
		walkBuiltinLS(child, filepath.Join(display, it.name), flags, true, out, errs)
	}
}

func buildLSItems(dir string, entries []fs.DirEntry, flags lsFlags) []lsItem {
	includeHidden := flags.all || flags.almostAll
	items := make([]lsItem, 0, len(entries)+2)
	if flags.all {
		if info, err := os.Stat(dir); err == nil {
			items = append(items, lsItem{name: ".", info: info, isDir: true})
		}
		if info, err := os.Stat(filepath.Join(dir, "..")); err == nil {
			items = append(items, lsItem{name: "..", info: info, isDir: true})
		}
	}
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !includeHidden {
			continue
		}
		info, err := e.Info()
		if err != nil {
			continue
		}
		items = append(items, lsItem{name: name, info: info, isDir: e.IsDir()})
	}
	sort.SliceStable(items, func(i, j int) bool {
		a, b := items[i], items[j]
		if flags.byTime && !a.info.ModTime().Equal(b.info.ModTime()) {
			return a.info.ModTime().After(b.info.ModTime())
		}
		if flags.bySize && a.info.Size() != b.info.Size() {
			return a.info.Size() > b.info.Size()
		}
		return a.name < b.name
	})
	if flags.reverse {
		for i, j := 0, len(items)-1; i < j; i, j = i+1, j-1 {
			items[i], items[j] = items[j], items[i]
		}
	}
	return items
}

func formatLSItems(items []lsItem, flags lsFlags) []string {
	lines := make([]string, 0, len(items))
	for _, it := range items {
		name := it.name + lsClassifySuffix(it, flags)
		if !flags.long {
			lines = append(lines, name)
			continue
		}
		size := fmt.Sprintf("%d", it.info.Size())
		if flags.human {
			size = humanLSSize(it.info.Size())
		}
		mod := it.info.ModTime().Format("Jan _2 15:04")
		lines = append(lines, fmt.Sprintf("%s %3d %8s %s %s", it.info.Mode().String(), 1, size, mod, name))
	}
	return lines
}

func lsClassifySuffix(it lsItem, flags lsFlags) string {
	if !flags.classify {
		return ""
	}
	if it.isDir {
		return "/"
	}
	if it.info.Mode()&os.ModeSymlink != 0 {
		return "@"
	}
	if it.info.Mode()&0o111 != 0 {
		return "*"
	}
	return ""
}

func humanLSSize(n int64) string {
	if n < 1024 {
		return fmt.Sprintf("%d", n)
	}
	units := []string{"K", "M", "G", "T", "P"}
	v := float64(n)
	u := 0
	for v >= 1024 && u < len(units) {
		v /= 1024
		u++
	}
	if u < 1 || u > len(units) {
		return fmt.Sprintf("%.0f", v)
	}
	if v >= 10 {
		// #nosec G602 -- u is 1..len(units) after the loop guard; units[u-1] is safe
		return fmt.Sprintf("%.0f%s", v, units[u-1])
	}
	// #nosec G602 -- u is 1..len(units) after the loop guard; units[u-1] is safe
	return fmt.Sprintf("%.1f%s", v, units[u-1])
}

var lsFlagCompletions = []struct {
	value string
	desc  string
}{
	{"-l", "long listing format"},
	{"-h", "human-readable sizes with -l"},
	{"-a", "include hidden entries"},
	{"-A", "include hidden except . and .."},
	{"-1", "one entry per line"},
	{"-F", "classify entries with / * @"},
	{"-R", "list subdirectories recursively"},
	{"-t", "sort by modification time"},
	{"-r", "reverse order"},
	{"-S", "sort by size"},
	{"-d", "list directories themselves"},
	{"--", "end of options"},
}

// completeDirArg offers directory-only completions for /cd: relative to the
// session working directory, absolute, or with a leading tilde.
func (s *session) completeDirArg(prefix string) []completionItem {
	if prefix == "~" {
		return []completionItem{commandItem("~/", "home dir")}
	}
	if strings.HasPrefix(prefix, "~") && !strings.HasPrefix(prefix, "~/") {
		return nil
	}
	baseDir := s.cdBaseDir()
	dirPrefix, namePrefix := "", prefix
	if idx := strings.LastIndex(prefix, "/"); idx >= 0 {
		dirPrefix = prefix[:idx+1]
		namePrefix = prefix[idx+1:]
	}
	searchDir := dirPrefix
	if strings.HasPrefix(dirPrefix, "~/") {
		if home, err := os.UserHomeDir(); err == nil && home != "" {
			searchDir = filepath.Join(home, filepath.FromSlash(strings.TrimPrefix(dirPrefix, "~/")))
		}
	}
	fsDir := filepath.FromSlash(searchDir)
	if !filepath.IsAbs(fsDir) {
		fsDir = filepath.Join(baseDir, fsDir)
	}
	entries, err := os.ReadDir(fsDir)
	if err != nil {
		return nil
	}
	var out []completionItem
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") && !strings.HasPrefix(namePrefix, ".") {
			continue
		}
		if !strings.HasPrefix(name, namePrefix) {
			continue
		}
		isDir := e.IsDir()
		if !isDir && e.Type()&os.ModeSymlink != 0 {
			if info, serr := os.Stat(filepath.Join(fsDir, name)); serr == nil && info.IsDir() {
				isDir = true
			}
		}
		if !isDir {
			continue
		}
		out = append(out, commandItem(dirPrefix+name+"/", "dir"))
	}
	return out
}

// completeLSArgs offers common ls flags and path completions for /ls.
func (s *session) completeLSArgs(_ []string, prefix string) []completionItem {
	var out []completionItem
	for _, f := range lsFlagCompletions {
		if prefix == "" || strings.HasPrefix(f.value, prefix) {
			out = append(out, completionItem{Value: f.value, Label: f.value, Desc: f.desc})
		}
	}
	if !strings.HasPrefix(prefix, "-") {
		out = append(out, s.completePathArg(prefix)...)
	}
	return out
}

// EOF: "fs_commands.go"
