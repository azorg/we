// File: "init.go"

package tui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/core"
)

// initRequest is the pending creation of project instruction files awaiting
// confirmation from the operator.
type initRequest struct {
	names []string
	dir   string
}

// handleInit implements /init [AGENTS.md|CLAUDE.md] [--claude] [--yes].
// The files are written by the TUI host after explicit confirmation; agent
// file tools keep their protected-path denial for AGENTS.md/CLAUDE.md.
func (s *session) handleInit(args []string) string {
	const usage = "usage: /init [AGENTS.md|CLAUDE.md] [--claude]"
	if s.busy || s.compacting != nil {
		return "error: init: session is busy; wait for the current turn to finish"
	}
	yes := false
	claude := false
	target := ""
	for _, arg := range args {
		if name, _, hasValue, ok := splitOption(arg); ok {
			if hasValue {
				return usage
			}
			switch name {
			case "yes", "y":
				yes = true
			case "claude":
				claude = true
			default:
				return "error: init: unknown option " + arg + " (" + usage + ")"
			}
			continue
		}
		if target != "" {
			return usage
		}
		target = arg
	}
	names := []string{"AGENTS.md"}
	if target != "" {
		switch strings.ToUpper(target) {
		case "AGENTS.MD":
			names = []string{"AGENTS.md"}
		case "CLAUDE.MD":
			names = []string{"CLAUDE.md"}
		default:
			return usage
		}
	}
	if claude && (len(names) == 0 || names[0] != "CLAUDE.md") {
		names = append(names, "CLAUDE.md")
	}
	dir := s.opts.WorkDir
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	for _, name := range names {
		if _, err := os.Lstat(filepath.Join(dir, name)); err == nil {
			return "error: init: " + name + " already exists"
		}
	}
	if yes {
		return s.completeInit(names, dir)
	}
	s.initPrompt = &initRequest{names: append([]string(nil), names...), dir: dir}
	return fmt.Sprintf("confirm: create %s in %s? Type y to create, or n to cancel. [y/n]",
		strings.Join(names, ", "), dir)
}

// answerInit resolves the pending /init confirmation from a typed line or a
// raw y/n key press.
func (s *session) answerInit(line string) string {
	req := s.initPrompt
	if req == nil {
		return ""
	}
	switch strings.ToLower(strings.TrimSpace(line)) {
	case "y", "yes":
		s.initPrompt = nil
		return s.completeInit(req.names, req.dir)
	case "n", "no":
		s.initPrompt = nil
		return "init: cancelled"
	default:
		return fmt.Sprintf("Please answer y (create) or n (cancel). Create %s in %s? [y/n]",
			strings.Join(req.names, ", "), req.dir)
	}
}

// completeInit writes the requested files, refreshes resources and reports
// the loaded [Context] section (or requests the project trust decision first).
func (s *session) completeInit(names []string, dir string) string {
	created, err := core.CreateProjectInstructions(dir, names...)
	if err != nil {
		return "error: init: " + err.Error()
	}
	s.loadResources()
	lines := make([]string, 0, len(created)+2)
	for _, path := range created {
		lines = append(lines, "created: "+path)
	}
	if s.projectTrusted() {
		lines = append(lines, formatResourceSection("Context", s.contextResourceItems()))
		return strings.Join(lines, "\n")
	}
	s.contextAfterTrust = true
	s.maybeTrustPrompt()
	if s.trustPrompt {
		lines = append(lines, "init: trust this project to load "+strings.Join(names, ", ")+" into context")
	} else {
		lines = append(lines, "init: "+strings.Join(names, ", ")+" is not loaded while the project is not trusted")
	}
	return strings.Join(lines, "\n")
}

// EOF: "init.go"
