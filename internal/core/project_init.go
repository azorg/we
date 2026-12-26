// File: "project_init.go"

package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// ProjectInstructionsTemplate is the starting content of a new project
// instructions file created by `we init` and the TUI /init command.
const ProjectInstructionsTemplate = `# Project instructions

Guidance for AI coding agents working in this repository.

## Overview

Describe what this project does and who uses it.

## Build, test and run

List the commands for building, testing and running the project.

## Conventions

Record project-specific rules and constraints here.
`

// CreateProjectInstructions creates the named project instruction files
// (AGENTS.md and/or CLAUDE.md) in dir without overwriting existing files.
// When names is empty, AGENTS.md is created. It returns the created paths.
// The caller performs this as an explicit host action; agent file tools keep
// their protected-path denial for these files.
func CreateProjectInstructions(dir string, names ...string) ([]string, error) {
	if strings.TrimSpace(dir) == "" {
		dir = "."
	}
	dir = filepath.Clean(dir)
	info, err := os.Stat(dir)
	if err != nil {
		return nil, err
	}
	if !info.IsDir() {
		return nil, fmt.Errorf("%s: not a directory", dir)
	}
	if len(names) == 0 {
		names = []string{"AGENTS.md"}
	}
	cleaned := make([]string, 0, len(names))
	seen := map[string]bool{}
	for _, name := range names {
		if name != "AGENTS.md" && name != "CLAUDE.md" {
			return nil, fmt.Errorf("unsupported instruction file %q", name)
		}
		if seen[name] {
			continue
		}
		seen[name] = true
		path := filepath.Join(dir, name)
		if _, err := os.Lstat(path); err == nil {
			return nil, fmt.Errorf("%s already exists", name)
		} else if !errors.Is(err, os.ErrNotExist) {
			return nil, err
		}
		cleaned = append(cleaned, name)
	}
	created := make([]string, 0, len(cleaned))
	cleanup := func() {
		for _, path := range created {
			_ = os.Remove(path)
		}
	}
	for _, name := range cleaned {
		path := filepath.Join(dir, name)
		// #nosec G302 G304 -- Shared project documentation uses a static, non-sensitive template and exclusive creation with O_EXCL|O_NOFOLLOW.
		f, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL|O_NOFOLLOW, 0o644)
		if err != nil {
			cleanup()
			if errors.Is(err, os.ErrExist) {
				return nil, fmt.Errorf("%s already exists", name)
			}
			return nil, err
		}
		if _, err := f.WriteString(ProjectInstructionsTemplate); err != nil {
			_ = f.Close()
			_ = os.Remove(path)
			cleanup()
			return nil, err
		}
		if err := f.Close(); err != nil {
			_ = os.Remove(path)
			cleanup()
			return nil, err
		}
		created = append(created, path)
	}
	return created, nil
}

// ContextFiles returns the AGENTS.md/CLAUDE.md project instructions loaded
// from workDir and its parents, limited as in the system prompt.
func ContextFiles(workDir string) string {
	return loadContextFiles(workDir)
}

// EOF: "project_init.go"
