// File: "workdir.go"

package cmd

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"

	"github.com/azorg/cterm/pkg/expandhome"
	"github.com/azorg/we/internal/perm"
)

// chdirWorkDir changes the process working directory for the CLI invocation.
// It applies the same tilde expansion and directory validation as the TUI
// /cd command: leading ~ or ~/ expands to home, relative paths resolve
// against the current directory, ~user is rejected, and the target must be
// an existing directory. It returns the logical path for TUI display.
func chdirWorkDir(raw string) (string, error) {
	expanded, err := expandhome.ExpandHome(raw)
	if err != nil {
		return "", err
	}
	abs, err := filepath.Abs(expanded)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(abs)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", fmt.Errorf("%s: no such file or directory", raw)
		}
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("%s: not a directory", raw)
	}
	canonical, err := perm.CanonicalWorkspace(abs)
	if err != nil {
		return "", err
	}
	if err := os.Chdir(canonical); err != nil {
		return "", err
	}
	return abs, nil
}

// EOF: "workdir.go"
