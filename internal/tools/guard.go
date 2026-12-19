// File: "guard.go"

package tools

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
)

// Policy controls the application-level safety guard for one tool call.
// The zero value is the strict default deny policy.
type Policy struct {
	// AllowOutsideWorkspace permits paths outside the workspace root.
	AllowOutsideWorkspace bool
	// AllowProtectedWrites permits writes to agent config/rules/Git/CI paths.
	AllowProtectedWrites bool
	// AllowPrivilegeEscalation permits su/sudo/doas/pkexec/setuid actions.
	AllowPrivilegeEscalation bool
	// AllowDestructive permits destructive commands (rm -rf, dd, reset --hard).
	AllowDestructive bool
	// AllowNetwork permits network/exfiltration commands.
	AllowNetwork bool
	// AllowSecretReads permits reading known secret paths (.env, ~/.ssh, ...).
	AllowSecretReads bool
}

// StrictPolicy returns the default guard policy (everything restricted).
func StrictPolicy() Policy { return Policy{} }

// AllowAllPolicy returns the full-access policy (explicit --full-access/--yolo).
func AllowAllPolicy() Policy {
	return Policy{
		AllowOutsideWorkspace:    true,
		AllowProtectedWrites:     true,
		AllowPrivilegeEscalation: true,
		AllowDestructive:         true,
		AllowNetwork:             true,
		AllowSecretReads:         true,
	}
}

// ApprovedPolicy returns the policy for an explicitly approved action: paths,
// network, and destructive commands are allowed, while privilege escalation,
// protected config writes, and secret reads still require full-access.
func ApprovedPolicy() Policy {
	return Policy{
		AllowOutsideWorkspace: true,
		AllowDestructive:      true,
		AllowNetwork:          true,
	}
}

func (p Policy) fullAccess() bool {
	return p.AllowOutsideWorkspace && p.AllowProtectedWrites &&
		p.AllowPrivilegeEscalation && p.AllowDestructive &&
		p.AllowNetwork && p.AllowSecretReads
}

// CallResource extracts the permission resource (command or path) from a
// tool call's JSON input.
func CallResource(tool string, input json.RawMessage) string {
	var in struct {
		Path    string `json:"path"`
		Command string `json:"command"`
	}
	_ = json.Unmarshal(input, &in)
	switch tool {
	case "bash":
		return strings.TrimSpace(in.Command)
	case "read", "write", "edit":
		return strings.TrimSpace(in.Path)
	case "grep", "find", "ls":
		if strings.TrimSpace(in.Path) == "" {
			return "."
		}
		return strings.TrimSpace(in.Path)
	default:
		return ""
	}
}

// canonicalPath resolves symlinks for path or its nearest existing ancestor.
func canonicalPath(path string) string {
	if resolved, err := filepath.EvalSymlinks(path); err == nil {
		return filepath.Clean(resolved)
	}
	dir := filepath.Dir(path)
	base := filepath.Base(path)
	if resolved, err := filepath.EvalSymlinks(dir); err == nil {
		return filepath.Clean(filepath.Join(resolved, base))
	}
	return filepath.Clean(path)
}

func withinRoot(root, target string) bool {
	if root == "" {
		return false
	}
	if runtime.GOOS == "windows" {
		root = strings.ToLower(root)
		target = strings.ToLower(target)
	}
	rel, err := filepath.Rel(root, target)
	if err != nil {
		return false
	}
	return rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)))
}

// resolvePath resolves a path relative to workDir and keeps it inside workDir.
// It follows symlinks (including parent symlinks) and enforces protected paths.
func resolvePath(workDir, path string, pol Policy, write bool) (string, error) {
	if strings.TrimSpace(path) == "" {
		return "", errors.New("path is required")
	}
	if workDir == "" {
		workDir = "."
	}
	absWork, err := filepath.Abs(workDir)
	if err != nil {
		return "", err
	}
	canonWork := canonicalPath(absWork)
	clean := filepath.Clean(path)
	target := clean
	if !filepath.IsAbs(clean) {
		target = filepath.Join(absWork, clean)
	}
	absTarget, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	canonTarget := canonicalPath(absTarget)
	if !withinRoot(canonWork, canonTarget) {
		if !pol.AllowOutsideWorkspace {
			return "", fmt.Errorf("path escapes working directory: %s", path)
		}
	} else {
		rel, err := filepath.Rel(canonWork, canonTarget)
		if err == nil {
			if err := checkWorkspacePath(rel, write, pol); err != nil {
				return "", err
			}
		}
	}
	if !withinRoot(canonWork, canonTarget) {
		if err := checkExternalPath(canonTarget, write, pol); err != nil {
			return "", err
		}
	}
	return canonTarget, nil
}

func pathComponents(rel string) []string {
	rel = filepath.ToSlash(rel)
	parts := strings.Split(rel, "/")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if p == "" || p == "." {
			continue
		}
		if runtime.GOOS == "windows" {
			p = strings.ToLower(p)
		}
		out = append(out, p)
	}
	return out
}

func containsAnyComponent(parts []string, names ...string) bool {
	for _, p := range parts {
		for _, n := range names {
			if runtime.GOOS == "windows" {
				n = strings.ToLower(n)
			}
			if p == n {
				return true
			}
		}
	}
	return false
}

func hasSequence(parts []string, seq ...string) bool {
	for i := 0; i+len(seq) <= len(parts); i++ {
		ok := true
		for j, s := range seq {
			if runtime.GOOS == "windows" {
				s = strings.ToLower(s)
			}
			if parts[i+j] != s {
				ok = false
				break
			}
		}
		if ok {
			return true
		}
	}
	return false
}

func isProtectedWritePath(rel string, parts []string) bool {
	if containsAnyComponent(parts, ".we", ".pi", ".claude", ".cursor", ".codewhale", ".git", ".ssh", ".aws", ".gnupg", ".kube", ".circleci") {
		return true
	}
	if hasSequence(parts, ".github", "workflows") {
		return true
	}
	base := ""
	if len(parts) > 0 {
		base = strings.ToLower(parts[len(parts)-1])
	}
	switch base {
	case "agents.md", "claude.md", "agents.override.md", ".cursorrules",
		".gitlab-ci.yml", ".gitlab-ci.yaml", "jenkinsfile", "auth.json",
		"auth.yaml", "auth.yml", "permissions.json", "permissions.yaml",
		"permissions.yml", "permissions.toml", "mcp.yaml", "mcp.yml",
		"mcp.json", "trust.yaml", "trust.yml", "trust.json", ".npmrc", ".netrc":
		return true
	}
	if strings.HasSuffix(base, ".rules") {
		return true
	}
	if isSecretName(base) {
		return true
	}
	_ = rel
	return false
}

func isSecretName(base string) bool {
	lower := strings.ToLower(base)
	if lower == ".env.example" {
		return false
	}
	if lower == ".env" || strings.HasPrefix(lower, ".env.") {
		return true
	}
	switch {
	case strings.HasSuffix(lower, ".pem"), strings.HasSuffix(lower, ".key"),
		strings.HasSuffix(lower, ".p12"), strings.HasSuffix(lower, ".pfx"):
		return true
	case lower == "id_rsa", lower == "id_ed25519", lower == "id_ecdsa",
		strings.HasPrefix(lower, "id_rsa."), strings.HasPrefix(lower, "id_ed25519."):
		return true
	case lower == "credentials", lower == "credentials.json", lower == "auth.json",
		lower == "auth.yaml", lower == "auth.yml":
		return true
	}
	return false
}

func isSecretPath(rel string, parts []string) bool {
	if containsAnyComponent(parts, ".ssh", ".aws", ".gnupg", ".kube") {
		return true
	}
	if len(parts) > 0 && isSecretName(parts[len(parts)-1]) {
		return true
	}
	if hasSequence(parts, ".config", "gcloud") {
		return true
	}
	_ = rel
	return false
}

func checkWorkspacePath(rel string, write bool, pol Policy) error {
	parts := pathComponents(rel)
	if write {
		if isProtectedWritePath(rel, parts) && !pol.AllowProtectedWrites {
			return fmt.Errorf("protected path: write to %s is denied", filepath.ToSlash(rel))
		}
	} else {
		if isSecretPath(rel, parts) && !pol.AllowSecretReads {
			return fmt.Errorf("secret path: read of %s is denied", filepath.ToSlash(rel))
		}
	}
	return nil
}

func checkExternalPath(canonTarget string, write bool, pol Policy) error {
	lower := strings.ToLower(filepath.ToSlash(canonTarget))
	if !pol.AllowSecretReads {
		for _, marker := range []string{"/.ssh/", "/.aws/", "/.gnupg/", "/.kube/", "/.config/gcloud", "/etc/shadow", "/etc/sudoers"} {
			if strings.Contains(lower, marker) || strings.HasSuffix(lower, strings.TrimSuffix(marker, "/")) {
				return fmt.Errorf("secret path: access to %s is denied", canonTarget)
			}
		}
		if base := strings.ToLower(filepath.Base(canonTarget)); isSecretName(base) {
			return fmt.Errorf("secret path: access to %s is denied", canonTarget)
		}
	}
	if write && !pol.AllowProtectedWrites {
		if strings.HasPrefix(lower, "/etc/") || strings.HasPrefix(lower, "/usr/") ||
			strings.HasPrefix(lower, "/bin/") || strings.HasPrefix(lower, "/sbin/") ||
			strings.HasPrefix(lower, "/boot/") || strings.HasPrefix(lower, "/system/") ||
			strings.Contains(lower, "/.git/") || strings.Contains(lower, "/.we/") {
			return fmt.Errorf("protected path: write to %s is denied", canonTarget)
		}
	}
	return nil
}

// ---- Shell command guard ----

type shellSegment struct {
	tokens   []string
	redirect []string
}

// splitShellSegments tokenizes a shell command into simple command segments
// separated by ;, &&, ||, |, newlines, and background &. It strips quotes and
// records redirection targets. Unknown/complex syntax is still scanned by the
// raw-text checks before this function is called.
func splitShellSegments(command string) []shellSegment {
	var segments []shellSegment
	var cur shellSegment
	var tok strings.Builder
	inSingle, inDouble, escaped := false, false, false
	flushTok := func() {
		if tok.Len() > 0 {
			cur.tokens = append(cur.tokens, tok.String())
			tok.Reset()
		}
	}
	flushSeg := func() {
		flushTok()
		if len(cur.tokens) > 0 || len(cur.redirect) > 0 {
			segments = append(segments, cur)
		}
		cur = shellSegment{}
	}
	for i := 0; i < len(command); i++ {
		c := command[i]
		if escaped {
			tok.WriteByte(c)
			escaped = false
			continue
		}
		if c == '\\' && !inSingle {
			escaped = true
			continue
		}
		if c == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if c == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if inSingle || inDouble {
			tok.WriteByte(c)
			continue
		}
		switch c {
		case ' ', '\t', '\r':
			flushTok()
		case '\n', ';':
			flushSeg()
		case '&':
			if i+1 < len(command) && command[i+1] == '&' {
				flushSeg()
				i++
				continue
			}
			if tok.Len() == 0 && len(cur.tokens) == 0 {
				// redirection like 2>&1
				tok.WriteByte(c)
				continue
			}
			flushSeg()
		case '|':
			if i+1 < len(command) && command[i+1] == '|' {
				i++
			}
			flushSeg()
		case '>':
			flushTok()
			if i+1 < len(command) && command[i+1] == '>' {
				i++
			}
			// skip optional fd digit already tokenized (e.g. 2>)
			if len(cur.tokens) > 0 && isDigits(cur.tokens[len(cur.tokens)-1]) {
				cur.tokens = cur.tokens[:len(cur.tokens)-1]
			}
			// read target (allow spaces after >)
			for i+1 < len(command) && (command[i+1] == ' ' || command[i+1] == '\t') {
				i++
			}
			var t strings.Builder
			j := i + 1
			for j < len(command) && !strings.ContainsRune(" \t\r\n;|&<>", rune(command[j])) {
				t.WriteByte(command[j])
				j++
			}
			if t.Len() > 0 {
				cur.redirect = append(cur.redirect, t.String())
			}
			i = j - 1
		case '<':
			flushTok()
			var t strings.Builder
			j := i + 1
			for j < len(command) && !strings.ContainsRune(" \t\r\n;|&<>", rune(command[j])) {
				t.WriteByte(command[j])
				j++
			}
			if t.Len() > 0 {
				cur.redirect = append(cur.redirect, t.String())
			}
			i = j - 1
		default:
			tok.WriteByte(c)
		}
	}
	flushSeg()
	return segments
}

func isDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func baseCmd(token string) string {
	t := strings.TrimSpace(token)
	if t == "" {
		return ""
	}
	// strip env assignment prefix
	if idx := strings.Index(t, "="); idx > 0 && !strings.ContainsAny(t[:idx], "/\\") {
		return ""
	}
	t = strings.Trim(t, "\"'")
	if i := strings.LastIndexAny(t, "/\\"); i >= 0 {
		t = t[i+1:]
	}
	if runtime.GOOS == "windows" {
		t = strings.ToLower(strings.TrimSuffix(strings.TrimSuffix(t, ".exe"), ".cmd"))
	}
	return t
}

var privilegeCommands = map[string]bool{
	"sudo": true, "sudoedit": true, "su": true, "doas": true, "pkexec": true,
	"runas": true, "gosu": true, "setpriv": true, "chroot": true,
	"mount": true, "umount": true, "nsenter": true, "unshare": true,
}

var networkCommands = map[string]bool{
	"curl": true, "wget": true, "nc": true, "ncat": true, "netcat": true,
	"socat": true, "ssh": true, "scp": true, "sftp": true, "ftp": true,
	"telnet": true, "rsync": true, "httpx": true, "http": true,
}

var destructiveCommands = map[string]bool{
	"dd": true, "mkfs": true, "mkfs.ext2": true, "mkfs.ext3": true,
	"mkfs.ext4": true, "mkfs.xfs": true, "mkfs.btrfs": true, "mkfs.vfat": true,
	"fdisk": true, "parted": true, "wipefs": true, "shred": true,
	"shutdown": true, "reboot": true, "halt": true, "poweroff": true,
	"init": true, "telinit": true, "kill": true, "killall": true, "pkill": true,
	"eval": true,
}

func checkBashCommand(workDir, command string, pol Policy) error {
	command = strings.TrimSpace(command)
	if command == "" {
		return errors.New("command is required")
	}
	if pol.fullAccess() {
		return nil
	}
	lowerRaw := strings.ToLower(command)
	// Decode/obfuscation patterns and command substitution are not safely
	// inspectable; fail closed unless destructive/full access covers them.
	if !pol.AllowDestructive {
		for _, pat := range []string{"base64 -d", "base64 --decode", "base64 -D", "| sh", "| bash", "| zsh", "$(", "`"} {
			if strings.Contains(lowerRaw, strings.ToLower(pat)) {
				return fmt.Errorf("command rejected: dynamic/obfuscated shell construct %q requires explicit approval or full-access", pat)
			}
		}
	}
	segments := splitShellSegments(command)
	if len(segments) == 0 {
		return errors.New("command rejected: empty or unparseable command")
	}
	absWork, _ := filepath.Abs(workDir)
	canonWork := canonicalPath(absWork)
	for _, seg := range segments {
		// Handle leading env assignments and wrappers.
		tokens := seg.tokens
		idx := 0
		for idx < len(tokens) && strings.Contains(tokens[idx], "=") && !strings.HasPrefix(tokens[idx], "-") {
			idx++
		}
		for idx < len(tokens) {
			b := baseCmd(tokens[idx])
			switch b {
			case "time", "nohup", "command", "builtin", "exec", "env", "nice":
				idx++
				// skip env flags/assignments
				for idx < len(tokens) && (strings.HasPrefix(tokens[idx], "-") || strings.Contains(tokens[idx], "=")) {
					idx++
				}
				continue
			case "timeout":
				idx += 2
				continue
			}
			break
		}
		if idx >= len(tokens) {
			continue
		}
		cmdName := baseCmd(tokens[idx])
		args := tokens[idx+1:]

		if privilegeCommands[cmdName] {
			if !pol.AllowPrivilegeEscalation {
				return fmt.Errorf("command rejected: privilege escalation %q is denied (use --full-access only if intended)", cmdName)
			}
		}
		if strings.HasPrefix(cmdName, "mkfs") || destructiveCommands[cmdName] {
			if !pol.AllowDestructive {
				return fmt.Errorf("command rejected: destructive command %q is denied", cmdName)
			}
		}
		if networkCommands[cmdName] {
			if !pol.AllowNetwork {
				return fmt.Errorf("command rejected: network command %q is denied by default", cmdName)
			}
		}
		switch cmdName {
		case "rm":
			recursive := false
			for _, a := range args {
				if a == "--recursive" || (strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") && (strings.Contains(a, "r") || strings.Contains(a, "R"))) {
					recursive = true
				}
			}
			if recursive && !pol.AllowDestructive {
				return errors.New("command rejected: recursive delete requires explicit approval or full-access")
			}
			targets := 0
			for _, a := range args {
				if strings.HasPrefix(a, "-") {
					continue
				}
				targets++
				if err := checkShellPath(canonWork, workDir, a, true, pol); err != nil {
					return fmt.Errorf("rm rejected: %w", err)
				}
				if recursive && isDangerousTarget(canonWork, workDir, a) && !pol.AllowDestructive {
					return fmt.Errorf("command rejected: recursive delete of %q is denied", a)
				}
			}
			if targets == 0 {
				return errors.New("rm rejected: missing target")
			}
		case "chmod", "chown", "chgrp":
			for _, a := range args {
				if strings.Contains(a, "s") || strings.Contains(a, "+s") || strings.HasPrefix(a, "4") {
					if !pol.AllowPrivilegeEscalation {
						return fmt.Errorf("command rejected: setuid/setgid change via %s is denied", cmdName)
					}
				}
			}
		case "git":
			if len(args) > 0 {
				sub := args[0]
				joined := strings.ToLower(strings.Join(args, " "))
				switch sub {
				case "reset":
					if strings.Contains(joined, "--hard") && !pol.AllowDestructive {
						return errors.New("command rejected: git reset --hard is denied")
					}
				case "clean":
					if (strings.Contains(joined, "-f") || strings.Contains(joined, "--force")) && !pol.AllowDestructive {
						return errors.New("command rejected: git clean -f is denied")
					}
				case "push":
					if (strings.Contains(joined, "--force") || strings.Contains(joined, " -f")) && !pol.AllowDestructive {
						return errors.New("command rejected: git push --force is denied")
					}
					if !pol.AllowNetwork {
						return errors.New("command rejected: git push requires network/full-access")
					}
				case "filter-branch", "filter-repo":
					if !pol.AllowDestructive {
						return fmt.Errorf("command rejected: destructive git %s is denied", sub)
					}
				}
			}
		case "apt", "apt-get", "dpkg", "yum", "dnf", "pacman", "apk", "pip", "pip3", "npm", "yarn", "pnpm":
			joined := strings.ToLower(strings.Join(args, " "))
			if strings.Contains(joined, "install") || strings.Contains(joined, "remove") || strings.Contains(joined, "uninstall") {
				if !pol.AllowNetwork {
					return fmt.Errorf("command rejected: package installation via %q requires network/full-access", cmdName)
				}
				if !pol.AllowDestructive {
					return fmt.Errorf("command rejected: package changes via %q are denied", cmdName)
				}
			}
		}
		// Scan arguments (not the executable token unless it is a path target)
		for _, a := range args {
			if strings.HasPrefix(a, "-") && !strings.Contains(a, "/") {
				continue
			}
			if err := checkShellPath(canonWork, workDir, a, false, pol); err != nil {
				return err
			}
		}
		for _, r := range seg.redirect {
			if err := checkShellPath(canonWork, workDir, r, true, pol); err != nil {
				return fmt.Errorf("redirection rejected: %w", err)
			}
		}
	}
	return nil
}

func isDangerousTarget(canonWork, workDir, raw string) bool {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return true
	}
	expanded := raw
	if strings.HasPrefix(raw, "~/") || raw == "~" {
		if home, err := os.UserHomeDir(); err == nil {
			expanded = home + strings.TrimPrefix(raw, "~")
		}
	}
	target := expanded
	if !filepath.IsAbs(target) {
		target = filepath.Join(workDir, target)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return true
	}
	canon := canonicalPath(abs)
	// Deleting root, home, workspace root, or outside workspace is dangerous.
	if canon == string(filepath.Separator) || canon == "." || canon == canonWork {
		return true
	}
	home, _ := os.UserHomeDir()
	if home != "" && canon == canonicalPath(home) {
		return true
	}
	if !withinRoot(canonWork, canon) {
		return true
	}
	if rel, err := filepath.Rel(canonWork, canon); err == nil && (rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator))) {
		return true
	}
	return false
}

func checkShellPath(canonWork, workDir, raw string, write bool, pol Policy) error {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	// Ignore URLs, flags, flags with values, and shell globs that are not paths.
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "-") {
		return nil
	}
	// Strip common option prefix like of=/dev/sda or --file=/etc/x
	if idx := strings.Index(raw, "="); idx > 0 && !strings.HasPrefix(raw, "/") {
		if strings.HasPrefix(raw[:idx], "-") || len(raw[:idx]) <= 3 {
			raw = raw[idx+1:]
		}
	}
	if raw == "" {
		return nil
	}
	if raw == "/dev/null" || raw == "/dev/zero" || raw == "/dev/urandom" || raw == "/dev/random" {
		return nil
	}
	if strings.HasPrefix(raw, "~") {
		home, err := os.UserHomeDir()
		if err == nil {
			if raw == "~" {
				raw = home
			} else if strings.HasPrefix(raw, "~/") {
				raw = filepath.Join(home, raw[2:])
			}
		}
	}
	if strings.ContainsAny(raw, "*?[]") && !strings.Contains(raw, "/") {
		// glob in cwd is inside workspace
		return nil
	}
	var target string
	if filepath.IsAbs(raw) {
		target = raw
	} else {
		target = filepath.Join(workDir, raw)
	}
	abs, err := filepath.Abs(target)
	if err != nil {
		return err
	}
	canon := canonicalPath(abs)
	if !withinRoot(canonWork, canon) {
		if !pol.AllowOutsideWorkspace {
			return fmt.Errorf("path %q escapes working directory", raw)
		}
		return checkExternalPath(canon, write, pol)
	}
	rel, err := filepath.Rel(canonWork, canon)
	if err != nil {
		return nil
	}
	return checkWorkspacePath(rel, write, pol)
}

func sanitizedEnv() []string {
	var out []string
	for _, kv := range os.Environ() {
		key, _, _ := strings.Cut(kv, "=")
		if keepEnvKey(key) {
			out = append(out, kv)
		}
	}
	return out
}

func keepEnvKey(key string) bool {
	upper := strings.ToUpper(key)
	if strings.HasPrefix(upper, "WE_") {
		return false
	}
	switch upper {
	case "PATH", "HOME", "USER", "LOGNAME", "SHELL", "LANG", "LANGUAGE", "TERM",
		"TMPDIR", "TEMP", "TMP", "PWD", "COLORTERM", "NO_COLOR", "TZ":
		return true
	}
	if strings.HasPrefix(upper, "LC_") {
		return true
	}
	// Drop credential-like environment variables by name.
	for _, marker := range []string{"KEY", "TOKEN", "SECRET", "PASS", "PASSWORD", "CREDENTIAL", "AUTH", "COOKIE", "SESSION"} {
		if strings.Contains(upper, marker) {
			return false
		}
	}
	return false
}

// EOF: "guard.go"
