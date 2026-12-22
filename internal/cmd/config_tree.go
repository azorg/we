// File: "config_tree.go"

package cmd

import (
	"bufio"
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/azorg/we/internal/cliui"
	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/pkg/menu"
)

const configEscapeTimeout = 30 * time.Millisecond

// configKeyReader abstracts interactive key input so the tree/session loop can
// be tested without a real terminal.
type configKeyReader interface {
	Next() (string, error)
	ReadSecret(prompt string) (string, error)
	Close()
	Interactive() bool
}

type ttyConfigKeyReader struct {
	f       *os.File
	r       *bufio.Reader
	out     io.Writer
	restore func()
}

func newTTYConfigKeyReader(streams IO) (*ttyConfigKeyReader, error) {
	f, ok := streams.Stdin.(*os.File)
	if !ok || !cliui.IsTerminal(f) {
		return nil, errors.New("interactive input requires a TTY")
	}
	restore, err := cliui.MakeRaw(f)
	if err != nil {
		return nil, err
	}
	out := streams.Stdout
	if out == nil {
		out = io.Discard
	}
	return &ttyConfigKeyReader{f: f, r: bufio.NewReader(f), out: out, restore: restore}, nil
}

func (k *ttyConfigKeyReader) Interactive() bool { return true }

func (k *ttyConfigKeyReader) Close() {
	if k != nil && k.restore != nil {
		k.restore()
		k.restore = nil
	}
}

func (k *ttyConfigKeyReader) ReadSecret(prompt string) (string, error) {
	k.Close()
	secret, err := cliui.ReadSecret(k.f, k.out, prompt)
	if restore, rerr := cliui.MakeRaw(k.f); rerr == nil {
		k.restore = restore
		k.r = bufio.NewReader(k.f)
	}
	return secret, err
}

func (k *ttyConfigKeyReader) Next() (string, error) {
	b, err := k.r.ReadByte()
	if err != nil {
		return "", err
	}
	switch b {
	case '\r', '\n':
		return "enter", nil
	case '\t':
		return "tab", nil
	case 0x7f, 0x08:
		return "backspace", nil
	case 0x03:
		return "ctrl+c", nil
	case 0x04:
		return "ctrl+d", nil
	case 0x1b:
		b2, ok, err := cliui.ReadByteTimeout(k.r, k.f.Fd(), configEscapeTimeout)
		if err != nil || !ok {
			return "escape", nil
		}
		if b2 != '[' && b2 != 'O' {
			return "escape", nil
		}
		b3, ok, err := cliui.ReadByteTimeout(k.r, k.f.Fd(), configEscapeTimeout)
		if err != nil || !ok {
			return "escape", nil
		}
		switch b3 {
		case 'A':
			return "up", nil
		case 'B':
			return "down", nil
		case 'C':
			return "right", nil
		case 'D':
			return "left", nil
		case 'H':
			return "home", nil
		case 'F':
			return "end", nil
		case 'Z':
			return "shift+tab", nil
		case '3':
			if b4, ok, _ := cliui.ReadByteTimeout(k.r, k.f.Fd(), configEscapeTimeout); ok && b4 == '~' {
				return "delete", nil
			}
		case '1', '7':
			if b4, ok, _ := cliui.ReadByteTimeout(k.r, k.f.Fd(), configEscapeTimeout); ok && b4 == '~' {
				if b3 == '1' {
					return "home", nil
				}
				return "end", nil
			}
		}
		return "escape", nil
	}
	if b < 0x20 {
		return "", nil
	}
	if b < 0x80 {
		return string(rune(b)), nil
	}
	n := 1
	switch {
	case b&0xE0 == 0xC0:
		n = 2
	case b&0xF0 == 0xE0:
		n = 3
	case b&0xF8 == 0xF0:
		n = 4
	}
	raw := []byte{b}
	for len(raw) < n {
		nb, rerr := k.r.ReadByte()
		if rerr != nil {
			break
		}
		raw = append(raw, nb)
	}
	r, _ := utf8.DecodeRune(raw)
	if r == utf8.RuneError {
		return "", nil
	}
	return string(r), nil
}

func trimLastRune(s string) string {
	if s == "" {
		return ""
	}
	_, size := utf8.DecodeLastRuneInString(s)
	if size <= 0 {
		return ""
	}
	return s[:len(s)-size]
}

func renderConfigView(w io.Writer, v menu.View, clear bool) {
	if w == nil {
		return
	}
	if clear {
		fmt.Fprint(w, "\r\x1b[J")
	}
	var b strings.Builder
	path := v.Path
	if path == "" {
		path = "config"
	}
	if v.Title != "" && v.Title != path {
		fmt.Fprintf(&b, "%s  [%s]\n", v.Title, path)
	} else {
		fmt.Fprintf(&b, "%s\n", path)
	}
	if len(v.Breadcrumb) > 1 {
		fmt.Fprintf(&b, "path: %s\n", strings.Join(v.Breadcrumb, " > "))
	}
	if v.Description != "" {
		fmt.Fprintf(&b, "%s\n", v.Description)
	}
	if v.Usage != "" {
		fmt.Fprintf(&b, "usage: %s\n", v.Usage)
	}
	for _, item := range v.Items {
		marker := " "
		if item.Selected {
			marker = ">"
		}
		label := item.Label
		if label == "" {
			label = item.Value
		}
		desc := ""
		if item.Description != "" {
			desc = " - " + item.Description
		}
		current := ""
		if item.Current {
			current = " *"
		}
		fmt.Fprintf(&b, "%s (%d/%d) %s%s%s\n", marker, item.Index, item.Total, label, desc, current)
	}
	if v.Position != "" && len(v.Items) > 0 {
		fmt.Fprintf(&b, "selected: %s\n", v.Position)
	}
	if v.Editing {
		prompt := v.Prompt
		if prompt == "" {
			prompt = "value"
		}
		if v.Sensitive {
			fmt.Fprintf(&b, "%s: [hidden]\n", prompt)
		} else {
			fmt.Fprintf(&b, "%s: %s\n", prompt, v.Input)
		}
	}
	if v.Message != "" {
		fmt.Fprintf(&b, "%s\n", v.Message)
	}
	if v.Error != "" {
		fmt.Fprintf(&b, "error: %s\n", v.Error)
	}
	if v.Hint != "" {
		fmt.Fprintf(&b, "hint: %s\n", v.Hint)
	}
	writeViewQuiet(w, b.String())
}

// writeViewQuiet writes a rendered configuration view to w. The interactive
// tree repaints on the next key press, so a failed write is intentionally not
// reported; a vanished terminal surfaces as a read error in the input loop.
func writeViewQuiet(w io.Writer, s string) {
	if _, err := io.WriteString(w, s); err != nil {
		return
	}
}

// runConfigTreeInteractive opens the root configuration tree on a TTY.
func runConfigTreeInteractive(streams IO, svc *config.Service, startToken string) int {
	kr, err := newTTYConfigKeyReader(streams)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config: %v\n", err)
		return 1
	}
	defer kr.Close()
	return runConfigTreeWithKeys(streams, svc, startToken, kr)
}

// runRedactionTreeInteractive opens the redaction.yaml tree on a TTY
// (W-REQ-02): stored workspaces plus the current workspace.
func runRedactionTreeInteractive(streams IO) int {
	kr, err := newTTYConfigKeyReader(streams)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we redaction: %v\n", err)
		return 1
	}
	defer kr.Close()
	return runRedactionTreeWithKeys(streams, kr)
}

// runRedactionTreeWithKeys drives the redaction.yaml tree from key events.
func runRedactionTreeWithKeys(streams IO, kr configKeyReader) int {
	ws, _ := os.Getwd()
	tree := config.BuildRedactionMenuTree(config.DefaultDir(), ws)
	return runMenuTreeWithKeys(streams, tree, newConfigService("", false), config.BranchRedaction, kr)
}

// treeConfigSource binds MenuSource to the interactive tree and routes
// redaction.yaml operations to the command handlers so the tree and the
// command share one behavior (W-REQ-13, D-130 5.2).
type treeConfigSource struct {
	*config.MenuSource
	streams IO
}

// newTreeConfigSource wraps a MenuSource for the interactive tree.
func newTreeConfigSource(svc *config.Service, streams IO) *treeConfigSource {
	return &treeConfigSource{MenuSource: config.NewMenuSource(svc), streams: streams}
}

func (s *treeConfigSource) RunAction(path string) (string, error) {
	return s.RunActionArgs(path, nil)
}

func (s *treeConfigSource) RunActionArgs(path string, args []string) (string, error) {
	branch, rest, ok := strings.Cut(menu.NormalizeToken(path), ":")
	if !ok || branch != config.BranchRedaction {
		return s.MenuSource.RunActionArgs(path, args)
	}
	switch rest {
	case "status", "policy", "reset", "preview", "templates":
		var out, errOut bytes.Buffer
		io := IO{Stdin: s.streams.Stdin, Stdout: &out, Stderr: &errOut}
		if code := runConfigRedactionBranch(io, append([]string{rest}, args...)); code != 0 {
			msg := strings.TrimSpace(errOut.String())
			if msg == "" {
				msg = fmt.Sprintf("we redaction %s failed (code %d)", rest, code)
			}
			return "", errors.New(msg)
		}
		return strings.TrimRight(out.String(), "\n"), nil
	}
	return s.MenuSource.RunActionArgs(path, args)
}

// runConfigTreeWithKeys drives a menu.Session from key events.
func runConfigTreeWithKeys(streams IO, svc *config.Service, startToken string, kr configKeyReader) int {
	return runMenuTreeWithKeys(streams, config.BuildMenuTree(), svc, startToken, kr)
}

// runMenuTreeWithKeys drives a menu.Session of tree from key events.
func runMenuTreeWithKeys(streams IO, tree *menu.Tree, svc *config.Service, startToken string, kr configKeyReader) int {
	src := newTreeConfigSource(svc, streams)
	session, err := menu.NewSession(tree, src)
	if err != nil {
		fmt.Fprintf(streams.Stderr, "we config: %v\n", err)
		return 1
	}
	if strings.TrimSpace(startToken) != "" {
		if _, gerr := session.Goto(startToken); gerr != nil {
			fmt.Fprintf(streams.Stderr, "we config: %v\n", gerr)
			return 2
		}
	}
	out := streams.Stdout
	if out == nil {
		out = io.Discard
	}
	top := session.Current().Path
	filter := ""
	view := session.View()
	renderConfigView(out, view, kr.Interactive())
	for {
		key, kerr := kr.Next()
		if kerr != nil {
			if errors.Is(kerr, io.EOF) || errors.Is(kerr, cliui.ErrInterrupted) {
				fmt.Fprintln(out, "config cancelled")
				return 0
			}
			fmt.Fprintf(streams.Stderr, "we config: %v\n", kerr)
			return 1
		}
		if key == "" {
			continue
		}
		exit := false
		switch key {
		case "tab", "down":
			view = session.Cycle(true)
		case "shift+tab", "up":
			view = session.Cycle(false)
		case "ctrl+c":
			session.Cancel()
			fmt.Fprintln(out, "config cancelled")
			return 0
		case "escape":
			filter = ""
			// Esc at the entry branch root closes the menu without exposing the
			// service root with all branches (D-112/ADR-0028).
			if !view.Editing && (view.Path == "" || session.Current() == tree.Root() || view.Path == top) {
				session.Cancel()
				fmt.Fprintln(out, "config cancelled")
				return 0
			}
			view = session.Back()
		case "enter":
			filter = ""
			if view.Editing && view.Sensitive {
				prompt := view.Prompt
				if prompt == "" {
					prompt = view.Path
				}
				secret, serr := kr.ReadSecret(prompt + " (input hidden): ")
				if serr != nil {
					if errors.Is(serr, io.EOF) || errors.Is(serr, cliui.ErrInterrupted) {
						session.Cancel()
						fmt.Fprintln(out, "config cancelled")
						return 0
					}
					fmt.Fprintf(streams.Stderr, "we config: %v\n", serr)
					return 1
				}
				session.Input(secret)
				v, verr := session.Submit()
				view = v
				if verr != nil {
					view = session.View()
				}
				break
			}
			v, eerr := session.Enter()
			view = v
			if eerr != nil {
				view = session.View()
			}
			if view.Editing && view.Sensitive {
				prompt := view.Prompt
				if prompt == "" {
					prompt = view.Path
				}
				secret, serr := kr.ReadSecret(prompt + " (input hidden): ")
				if serr != nil {
					if errors.Is(serr, io.EOF) || errors.Is(serr, cliui.ErrInterrupted) {
						session.Cancel()
						fmt.Fprintln(out, "config cancelled")
						return 0
					}
					fmt.Fprintf(streams.Stderr, "we config: %v\n", serr)
					return 1
				}
				session.Input(secret)
				v2, verr := session.Submit()
				view = v2
				if verr != nil {
					view = session.View()
				}
			}
			if view.Done && !view.Editing {
				exit = true
			}
		case "backspace":
			if view.Editing && !view.Sensitive {
				view = session.Input(trimLastRune(view.Input))
			} else if !view.Editing {
				filter = trimLastRune(filter)
				view = session.Input(filter)
			}
		default:
			if view.Editing && !view.Sensitive {
				view = session.Input(view.Input + key)
			} else if !view.Editing {
				filter += key
				view = session.Input(filter)
			}
		}
		renderConfigView(out, view, kr.Interactive())
		if exit {
			return 0
		}
	}
}

// runConfigValueInteractive prompts for a scalar option value on a TTY using
// menu.Session when the canonical path is a static tree node and
// cliui.CompletionCycle for dynamic paths.
func runConfigValueInteractive(streams IO, src *config.MenuSource, canonical string) (string, bool, error) {
	tree := config.BuildMenuTree()
	node, treeErr := tree.Resolve(canonical)
	if treeErr == nil && node.Kind == menu.KindOption {
		return runConfigValueSession(streams, src, canonical)
	}
	return runConfigValueCycle(streams, src, canonical)
}

func runConfigValueSession(streams IO, src *config.MenuSource, canonical string) (string, bool, error) {
	tree := config.BuildMenuTree()
	session, err := menu.NewSession(tree, src)
	if err != nil {
		return "", false, err
	}
	if _, err := session.Goto(canonical); err != nil {
		return "", false, err
	}
	view, err := session.Enter()
	if err != nil {
		return "", false, err
	}
	if !view.Editing {
		return "", false, fmt.Errorf("%s is not editable", canonical)
	}
	kr, err := newTTYConfigKeyReader(streams)
	if err != nil {
		return "", false, err
	}
	defer kr.Close()
	return runConfigValueSessionWithKeys(streams, session, view, kr)
}

func runConfigValueSessionWithKeys(streams IO, session *menu.Session, view menu.View, kr configKeyReader) (string, bool, error) {
	out := streams.Stdout
	if out == nil {
		out = io.Discard
	}
	renderConfigView(out, view, true)
	for {
		key, kerr := kr.Next()
		if kerr != nil {
			if errors.Is(kerr, io.EOF) || errors.Is(kerr, cliui.ErrInterrupted) {
				session.Cancel()
				return "", true, nil
			}
			return "", false, kerr
		}
		if key == "" {
			continue
		}
		switch key {
		case "tab", "down":
			view = session.Cycle(true)
		case "shift+tab", "up":
			view = session.Cycle(false)
		case "escape", "ctrl+c":
			session.Cancel()
			return "", true, nil
		case "backspace":
			if view.Editing {
				view = session.Input(trimLastRune(view.Input))
			}
		case "enter":
			value := view.Input
			session.Cancel()
			return value, false, nil
		default:
			if view.Editing {
				view = session.Input(view.Input + key)
			}
		}
		renderConfigView(out, view, kr.Interactive())
	}
}

func runConfigValueCycle(streams IO, src *config.MenuSource, canonical string) (string, bool, error) {
	current, err := src.Get(canonical)
	if err != nil {
		return "", false, err
	}
	choices, _ := src.Choices(canonical)
	values := make([]string, 0, len(choices))
	for _, c := range choices {
		values = append(values, c.Value)
	}
	kr, err := newTTYConfigKeyReader(streams)
	if err != nil {
		return "", false, err
	}
	defer kr.Close()
	out := streams.Stdout
	if out == nil {
		out = io.Discard
	}
	input := current
	filterPrefix := ""
	cycling := false
	var cycle cliui.CompletionCycle
	render := func(i, total int) {
		if kr.Interactive() {
			fmt.Fprint(out, "\r\x1b[J")
		}
		fmt.Fprintf(out, "%s (current: %s)\n", canonical, current)
		if len(values) > 0 {
			fmt.Fprintf(out, "choices: %s\n", strings.Join(values, ", "))
			if total > 0 {
				fmt.Fprintf(out, "position: (%d/%d)\n", i, total)
			}
		}
		fmt.Fprintf(out, "value: %s\nhint: TAB cycles choices, Enter applies, Esc cancels\n", input)
	}
	render(0, 0)
	for {
		key, kerr := kr.Next()
		if kerr != nil {
			if errors.Is(kerr, io.EOF) || errors.Is(kerr, cliui.ErrInterrupted) {
				return "", true, nil
			}
			return "", false, kerr
		}
		if key == "" {
			continue
		}
		switch key {
		case "tab", "down", "shift+tab", "up":
			delta := 1
			if key == "shift+tab" || key == "up" {
				delta = -1
			}
			prefix := input
			if !cycling {
				prefix = input
				if input == current {
					prefix = ""
				}
				filterPrefix = prefix
				cycle.Reset()
			} else {
				prefix = filterPrefix
			}
			if next, i, total, ok := cycle.Next(prefix, values, delta); ok {
				input = next
				cycling = true
				render(i, total)
				continue
			}
		case "escape", "ctrl+c":
			return "", true, nil
		case "backspace":
			input = trimLastRune(input)
			cycling = false
			filterPrefix = input
			cycle.Reset()
		case "enter":
			return input, false, nil
		default:
			input += key
			cycling = false
			filterPrefix = input
			cycle.Reset()
		}
		render(0, 0)
	}
}

func readConfigSecret(streams IO, canonical string) (string, error) {
	f, ok := streams.Stdin.(*os.File)
	if !ok || !cliui.IsTerminal(f) {
		return "", errors.New("secret input requires a TTY")
	}
	secret, err := cliui.ReadSecret(f, streams.Stdout, canonical+" (input hidden): ")
	if err != nil {
		return "", err
	}
	if strings.TrimSpace(secret) == "" {
		return "", errors.New("secret is empty")
	}
	return secret, nil
}

func configInputError(streams IO, cmd string, err error) int {
	if errors.Is(err, cliui.ErrInterrupted) || errors.Is(err, io.EOF) {
		fmt.Fprintf(streams.Stderr, "%s: cancelled\n", cmd)
		return 1
	}
	fmt.Fprintf(streams.Stderr, "%s: %v\n", cmd, err)
	return 1
}

// EOF: "config_tree.go"
