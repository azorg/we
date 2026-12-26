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

	"github.com/azorg/cterm/pkg/expandhome"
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

	// DisableExpandHome treats a leading ~ in file tool paths as a literal
	// workspace path instead of expanding it to the home directory
	// (config tools.expandHome=false).
	DisableExpandHome bool
}

// StrictPolicy returns the default guard policy (everything restricted).
func StrictPolicy() Policy { return Policy{} }

// AllowAllPolicy returns the full-access policy (explicit --full-access/--yolo).
// The built-in Bash tool independently enforces the operator's privilege guard.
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
// network, and destructive commands are allowed. Protected config writes and
// secret reads still require full-access; the Bash privilege guard is independent.
func ApprovedPolicy() Policy {
	return Policy{
		AllowOutsideWorkspace: true,
		AllowDestructive:      true,
		AllowNetwork:          true,
	}
}

func (p Policy) fullAccess() bool {
	return p.AllowPrivilegeEscalation && p.allOtherChecksOff()
}

func (p Policy) allOtherChecksOff() bool {
	return p.AllowOutsideWorkspace && p.AllowProtectedWrites &&
		p.AllowDestructive && p.AllowNetwork && p.AllowSecretReads
}

// CallResource extracts the permission resource (command or path) from a
// tool call's JSON input.
func CallResource(tool string, input json.RawMessage) string {
	var in struct {
		Path    string `json:"path"`
		Command string `json:"command"`
		Query   string `json:"query"`
		URL     string `json:"url"`
	}
	_ = json.Unmarshal(input, &in)
	switch tool {
	case "bash":
		return strings.TrimSpace(in.Command)
	case "read", "write", "edit":
		return strings.TrimSpace(in.Path)
	case "grep", "find", "ls", "idx":
		if strings.TrimSpace(in.Path) == "" {
			return "."
		}
		return strings.TrimSpace(in.Path)
	case "handbook":
		return "."
	case WebSearchToolName:
		return strings.TrimSpace(in.Query)
	case WebFetchToolName:
		return strings.TrimSpace(in.URL)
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
	// Expand a leading ~ to the user's home directory (Linux/macOS and
	// Windows %USERPROFILE% via cterm expandhome) before resolving, matching
	// the expansion already done for shell commands (isDangerousTarget).
	// The config option tools.expandHome=false disables the expansion and
	// keeps ~ as a literal workspace path component.
	if !pol.DisableExpandHome {
		expanded, err := expandhome.ExpandHome(clean)
		if err != nil {
			return "", err
		}
		clean = filepath.Clean(expanded)
	}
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

func isAssignmentToken(tok string) bool {
	idx := strings.Index(tok, "=")
	return idx > 0 && !strings.ContainsAny(tok[:idx], "/\\")
}

// shellCmdName strips shell grouping/negation punctuation around a command
// token before reducing it to a command basename.
func shellCmdName(tok string) string {
	t := strings.TrimSpace(tok)
	t = strings.TrimLeft(t, "({!")
	t = strings.TrimRight(t, ")}")
	return baseCmd(t)
}

var wrapperCommands = map[string]bool{
	"time": true, "nohup": true, "command": true, "builtin": true,
	"exec": true, "env": true, "nice": true, "timeout": true,
	"setsid": true, "stdbuf": true, "ionice": true, "xargs": true,
	"busybox": true, "sudo": true, "doas": true, "pkexec": true, "runas": true,
	"gosu": true, "setpriv": true, "chroot": true, "nsenter": true,
	"unshare": true,
}

var shellCommands = map[string]bool{
	"bash": true, "sh": true, "zsh": true, "dash": true,
	"ksh": true, "ash": true, "fish": true,
}

func obfuscatedShellError(construct string) error {
	return fmt.Errorf("command rejected: dynamic/obfuscated shell construct %q cannot be inspected safely; rewrite without it or use dedicated file tools (retrying variants will be denied)", construct)
}

func isHexDigit(c byte) bool {
	return (c >= '0' && c <= '9') || (c >= 'a' && c <= 'f') || (c >= 'A' && c <= 'F')
}

func hasHexEscape(s string) bool {
	for i := 0; i+3 < len(s); i++ {
		if s[i] == '\\' && (s[i+1] == 'x' || s[i+1] == 'X') &&
			isHexDigit(s[i+2]) && isHexDigit(s[i+3]) {
			return true
		}
	}
	return false
}

func checkForbiddenShellTargets(command string) error {
	lower := strings.ToLower(command)
	targets := []struct {
		pat   string
		label string
	}{
		{"169.254.169.254", "cloud metadata endpoint"},
		{"169.254.170.2", "cloud metadata endpoint"},
		{"100.100.100.200", "cloud metadata endpoint"},
		{"fd00:ec2::254", "cloud metadata endpoint"},
		{"metadata.google.internal", "cloud metadata endpoint"},
		{"metadata.goog", "cloud metadata endpoint"},
		{"/var/run/docker.sock", "privileged socket"},
		{"/run/docker.sock", "privileged socket"},
		{"/var/run/podman/podman.sock", "privileged socket"},
		{"/run/podman/podman.sock", "privileged socket"},
		{"/var/run/containerd/containerd.sock", "privileged socket"},
		{"/run/containerd/containerd.sock", "privileged socket"},
		{"ssh_auth_sock", "ssh agent reference"},
		{"ssh-agent", "ssh agent reference"},
		{"ssh-add", "ssh agent reference"},
		{"credential.helper", "credential helper reference"},
		{"git credential", "credential helper reference"},
	}
	for _, t := range targets {
		if strings.Contains(lower, t.pat) {
			return fmt.Errorf("command rejected: %s %q is denied (use --full-access only if intended)", t.label, t.pat)
		}
	}
	return nil
}

func checkShellObfuscation(lower, original string) error {
	for _, pat := range []string{
		"base64 -d", "base64 --decode", "base32 -d",
		"xxd -r", "xxd --revert",
	} {
		if strings.Contains(lower, pat) {
			return obfuscatedShellError(pat)
		}
	}
	active := scanActiveShellConstructs(original)
	switch {
	case active.dollarParen:
		return obfuscatedShellError("$(")
	case active.backtick:
		return obfuscatedShellError("`")
	case active.processSub:
		return obfuscatedShellError("<(")
	case active.ansiCQuote:
		return obfuscatedShellError("$'")
	}
	if construct := shellPipeToShellConstruct(original); construct != "" {
		return obfuscatedShellError(construct)
	}
	if (strings.Contains(lower, "printf") || strings.Contains(lower, "echo -e")) && hasHexEscape(original) {
		return obfuscatedShellError(`\xNN hex escape`)
	}
	return nil
}

// shellPipeToShellConstruct returns the pipe operator and the shell command
// it feeds (for example "| sh") when a pipe runs a shell interpreter that
// would execute script text the guard cannot inspect. The scan honours quotes
// and backslash escapes: a pipe character inside a quoted argument or escaped
// as "\|" is a literal character (for example grep BRE alternation
// "\|shutdown") and pipes nothing, so it is not reported.
func shellPipeToShellConstruct(command string) string {
	inSingle, inDouble, escaped := false, false, false
	for i := 0; i < len(command); i++ {
		c := command[i]
		if escaped {
			escaped = false
			continue
		}
		if c == '\\' {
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
		if inSingle || inDouble || c != '|' {
			continue
		}
		// Consume the pipe operator ("|" or "||", plus bash "|&") and read
		// the following command token.
		start := i
		for i+1 < len(command) && command[i+1] == '|' {
			i++
		}
		if i == start && i+1 < len(command) && command[i+1] == '&' {
			i++
		}
		j := i + 1
		for j < len(command) && (command[j] == ' ' || command[j] == '\t') {
			j++
		}
		var tok strings.Builder
		for j < len(command) && !strings.ContainsRune(" \t\r\n;|&<>()", rune(command[j])) {
			if command[j] != '\'' && command[j] != '"' && command[j] != '\\' {
				tok.WriteByte(command[j])
			}
			j++
		}
		if name := strings.ToLower(baseCmd(tok.String())); name != "" && shellCommands[name] {
			return command[start:j]
		}
		i = j - 1
	}
	return ""
}

func isObfuscationDecoder(cmdName string, args []string) bool {
	switch cmdName {
	case "base64", "base32":
		for _, a := range args {
			if a == "--decode" || a == "-d" || a == "-D" {
				return true
			}
			if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") &&
				len(a) > 1 && strings.ContainsAny(a[1:], "dD") {
				return true
			}
		}
	case "xxd":
		for _, a := range args {
			if a == "--revert" || a == "-r" {
				return true
			}
			if strings.HasPrefix(a, "-") && !strings.HasPrefix(a, "--") &&
				len(a) > 1 && strings.Contains(a[1:], "r") {
				return true
			}
		}
	}
	return false
}

func hasCommandQueryFlag(tokens []string) bool {
	for _, t := range tokens {
		if t == "--" {
			return false
		}
		if t == "-v" || t == "-V" {
			return true
		}
		if strings.HasPrefix(t, "-") && !strings.HasPrefix(t, "--") &&
			len(t) > 1 && strings.ContainsAny(t[1:], "vV") {
			return true
		}
	}
	return false
}

// advanceWrapper skips options and assignments belonging to a wrapper command
// and returns the index of the wrapped command token.
func advanceWrapper(name string, tokens []string, idx int) int {
	takesValue := func(arg string) bool {
		if strings.HasPrefix(arg, "--") && strings.Contains(arg, "=") {
			return false
		}
		switch name {
		case "env":
			switch arg {
			case "-u", "-C", "-S", "--unset", "--chdir", "--split-string":
				return true
			}
		case "timeout":
			switch arg {
			case "-s", "-k", "--signal", "--kill-after":
				return true
			}
		case "time":
			switch arg {
			case "-o", "--output", "--format":
				return true
			}
		case "nice":
			switch arg {
			case "-n", "--adjustment":
				return true
			}
		case "sudo":
			switch arg {
			case "-u", "-g", "-C", "-h", "-p", "-r", "-t", "-T", "-U", "-D", "-R", "-a":
				return true
			}
		case "pkexec":
			return arg == "--user"
		case "doas":
			switch arg {
			case "-C", "-u":
				return true
			}
		case "exec":
			if arg == "-a" {
				return true
			}
		case "ionice":
			switch arg {
			case "-c", "-n":
				return true
			}
		case "xargs":
			switch arg {
			case "-I", "-n", "-P", "-L", "-s", "-d", "-E", "-a", "-R",
				"--arg-file", "--delimiter", "--eof", "--max-args",
				"--max-procs", "--max-chars", "--replace":
				return true
			}
		case "chroot":
			switch arg {
			case "--userspec", "--groups":
				return true
			}
		case "setpriv":
			switch arg {
			case "--reuid", "--regid", "--ruid", "--rgid", "--groups",
				"--inh-caps", "--ambient-caps", "--bounding-set", "--securebits":
				return true
			}
		case "stdbuf":
			switch arg {
			case "-i", "-o", "-e", "--input", "--output", "--error":
				return true
			}
		case "nsenter":
			switch arg {
			case "-t", "--target", "-S", "--setuid", "-G", "--setgid",
				"-r", "--root", "-w", "--wd":
				return true
			}
		case "unshare":
			switch arg {
			case "--propagation", "--setgroups", "--map-user", "--map-group",
				"--map-users", "--map-groups", "-S", "-G", "-R", "-w":
				return true
			}
		}
		return false
	}
	for idx < len(tokens) {
		t := tokens[idx]
		if t == "--" {
			return idx + 1
		}
		if isAssignmentToken(t) {
			idx++
			continue
		}
		if strings.HasPrefix(t, "-") && t != "-" {
			idx++
			if takesValue(t) {
				idx++
			}
			continue
		}
		break
	}
	if name == "timeout" && idx < len(tokens) {
		// timeout DURATION COMMAND...
		idx++
	}
	return idx
}

func shellCommandString(args []string) (string, bool, error) {
	for i := 0; i < len(args); i++ {
		a := args[i]
		if a == "--" || a == "-" {
			return "", false, nil
		}
		if strings.HasPrefix(a, "--") {
			if a == "--command" {
				if i+1 < len(args) {
					return args[i+1], true, nil
				}
				return "", true, errors.New("missing command string after --command")
			}
			if strings.HasPrefix(a, "--command=") {
				return strings.TrimPrefix(a, "--command="), true, nil
			}
			continue
		}
		if strings.HasPrefix(a, "-") && len(a) > 1 {
			switch a {
			case "-o", "+o", "-O", "+O", "--rcfile", "--init-file":
				i++
				continue
			}
			if strings.Contains(a[1:], "c") {
				if i+1 < len(args) {
					return args[i+1], true, nil
				}
				return "", true, errors.New("missing command string after -c")
			}
			continue
		}
		return "", false, nil
	}
	return "", false, nil
}

func shellFlagValue(args []string, names ...string) (string, bool) {
	for i, a := range args {
		for _, n := range names {
			if a == n {
				if i+1 < len(args) {
					return args[i+1], true
				}
				return "", true
			}
			if strings.HasPrefix(a, n+"=") {
				return strings.TrimPrefix(a, n+"="), true
			}
		}
	}
	return "", false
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
	// Cloud metadata endpoints, privileged sockets, and agent/credential
	// references are denied even under one-shot approval; only full-access
	// bypasses the guard.
	if !pol.allOtherChecksOff() {
		if err := checkForbiddenShellTargets(command); err != nil {
			return err
		}
	}
	// Decode/obfuscation patterns and command substitution are not safely
	// inspectable; fail closed unless full access.
	if err := checkShellObfuscation(lowerRaw, command); err != nil {
		return err
	}
	segments := splitShellSegments(command)
	if len(segments) == 0 {
		return errors.New("command rejected: empty or unparseable command")
	}
	absWork, _ := filepath.Abs(workDir)
	canonWork := canonicalPath(absWork)
	for _, seg := range segments {
		// Handle leading env assignments, grouping punctuation, and wrappers.
		tokens := seg.tokens
		idx := 0
		for {
			for idx < len(tokens) && (isAssignmentToken(tokens[idx]) || shellCmdName(tokens[idx]) == "") {
				idx++
			}
			if idx >= len(tokens) {
				break
			}
			name := shellCmdName(tokens[idx])
			if privilegeCommands[name] && !pol.AllowPrivilegeEscalation {
				return fmt.Errorf("command rejected: privilege escalation %q is denied by priv-guard", name)
			}
			if name == "command" && hasCommandQueryFlag(tokens[idx+1:]) {
				break
			}
			if !wrapperCommands[name] {
				break
			}
			next := advanceWrapper(name, tokens, idx+1)
			if next <= idx {
				break
			}
			idx = next
		}
		if idx >= len(tokens) {
			for _, r := range seg.redirect {
				if err := checkShellPath(canonWork, workDir, r, true, pol); err != nil {
					return fmt.Errorf("redirection rejected: %w", err)
				}
			}
			continue
		}
		cmdName := shellCmdName(tokens[idx])
		args := tokens[idx+1:]
		if isObfuscationDecoder(cmdName, args) {
			return obfuscatedShellError(cmdName + " decode flag")
		}

		if privilegeCommands[cmdName] && !pol.AllowPrivilegeEscalation {
			return fmt.Errorf("command rejected: privilege escalation %q is denied by priv-guard", cmdName)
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
		if shellCommands[cmdName] {
			script, hasScript, err := shellCommandString(args)
			if err != nil {
				return fmt.Errorf("%s rejected: %w", cmdName, err)
			}
			if hasScript {
				if err := checkBashCommand(workDir, script, pol); err != nil {
					return fmt.Errorf("%s -c rejected: %w", cmdName, err)
				}
			}
		}
		if cmdName == "eval" {
			script := strings.Join(args, " ")
			if strings.TrimSpace(script) != "" {
				if err := checkBashCommand(workDir, script, pol); err != nil {
					return fmt.Errorf("eval rejected: %w", err)
				}
			}
		}
		if cmdName == "su" {
			if script, ok := shellFlagValue(args, "-c", "--command"); ok {
				if err := checkBashCommand(workDir, script, pol); err != nil {
					return fmt.Errorf("su rejected: %w", err)
				}
			}
		}
		if cmdName == "printf" {
			for _, a := range args {
				if hasHexEscape(a) {
					return obfuscatedShellError(`\xNN hex escape`)
				}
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
		case "cd", "pushd":
			targets := 0
			for _, a := range args {
				if a == "--" || (strings.HasPrefix(a, "-") && a != "-") {
					continue
				}
				if a == "-" {
					if !pol.AllowOutsideWorkspace {
						return fmt.Errorf("%s rejected: previous directory is outside workspace control", cmdName)
					}
					targets++
					continue
				}
				targets++
			}
			if targets == 0 {
				if err := checkShellPath(canonWork, workDir, "~", false, pol); err != nil {
					return fmt.Errorf("%s rejected: %w", cmdName, err)
				}
			}
		case "popd":
			if !pol.AllowOutsideWorkspace {
				return errors.New("popd rejected: directory stack change requires approval or full-access")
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
		// Scan arguments (not the executable token unless it is a path target).
		// grep/rg patterns are not paths; only pattern files and search paths
		// are checked against the secret-path policy.
		for _, a := range shellPathCheckArgs(cmdName, args) {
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
	// Safe Git consumer defaults (REQ-SEC-041): disable pager/fsmonitor,
	// external hooks, interactive prompts and implicit bare repositories.
	out = append(out,
		"GIT_PAGER=cat", "PAGER=cat", "GIT_TERMINAL_PROMPT=0",
		"GIT_CONFIG_COUNT=4",
		"GIT_CONFIG_KEY_0=core.fsmonitor", "GIT_CONFIG_VALUE_0=false",
		"GIT_CONFIG_KEY_1=core.pager", "GIT_CONFIG_VALUE_1=cat",
		"GIT_CONFIG_KEY_2=safe.bareRepository", "GIT_CONFIG_VALUE_2=explicit",
		"GIT_CONFIG_KEY_3=core.hooksPath", "GIT_CONFIG_VALUE_3=/dev/null",
	)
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
