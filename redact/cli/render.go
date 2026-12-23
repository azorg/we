// File: "render.go"

package redactcli

import (
	"io"
	"os"
	"strings"

	"github.com/azorg/we/pkg/markdown"
)

// renderBytes renders Markdown for terminal display. It is called only when
// the separate --render option is enabled.
func renderBytes(text string, opts options, tty bool) []byte {
	if text == "" {
		return nil
	}
	colors := renderColors(opts, tty)
	width := 80
	if tty {
		width = terminalWidth()
	}
	if opts.widthSet {
		width = opts.width
	}
	style := markdown.DefaultStyle(colors)
	style.Width = width
	style.Mermaid = opts.mermaid
	style.MermaidStreaming = false
	lines := markdown.Render(text, style)
	if len(lines) == 0 {
		return nil
	}
	if len(lines) == 1 && lines[0] == "" {
		return nil
	}
	return []byte(strings.Join(lines, "\n") + "\n")
}

// renderColors resolves --color with auto detection and environment overrides.
func renderColors(opts options, tty bool) bool {
	mode := opts.color
	if opts.noColor {
		mode = "never"
	}
	switch mode {
	case "always":
		return true
	case "never":
		return false
	default:
		if !tty {
			return false
		}
		if _, ok := os.LookupEnv("NO_COLOR"); ok {
			return false
		}
		if strings.EqualFold(strings.TrimSpace(os.Getenv("TERM")), "dumb") {
			return false
		}
		return true
	}
}

// outputTTY reports whether the chosen output destination is a terminal.
func outputTTY(path string, stdout io.Writer) bool {
	if path != "" && path != "-" {
		return false
	}
	return isTerminalWriter(stdout)
}

// EOF: "render.go"
