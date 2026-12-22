// File: "input.go"

package cliui

import (
	"bufio"
	"errors"
	"io"
	"os"
	"strings"
)

// ReadLine prints prompt (when non-empty) to out and reads one line from r.
// The trailing CR/LF is stripped. At EOF without data it returns io.EOF.
func ReadLine(r *bufio.Reader, prompt string, out io.Writer) (string, error) {
	if r == nil {
		return "", errors.New("cliui: nil reader")
	}
	if out != nil && prompt != "" {
		if _, err := io.WriteString(out, prompt); err != nil {
			return "", err
		}
	}
	line, err := r.ReadString('\n')
	if err != nil {
		if errors.Is(err, io.EOF) {
			if line == "" {
				return "", io.EOF
			}
		} else {
			return "", err
		}
	}
	return strings.TrimRight(line, "\r\n"), nil
}

// ReadSecret reads a secret line from f without echoing it when f is a
// terminal. On non-terminal input it falls back to reading f as a stream.
func ReadSecret(f *os.File, out io.Writer, prompt string) (string, error) {
	if f == nil {
		return "", errors.New("cliui: nil input")
	}
	if out != nil && prompt != "" {
		if _, err := io.WriteString(out, prompt); err != nil {
			return "", err
		}
	}
	restore, err := disableEcho(f)
	if err != nil {
		data, rerr := io.ReadAll(f)
		if rerr != nil {
			return "", rerr
		}
		return strings.TrimSpace(string(data)), nil
	}
	defer restore()
	line, err := bufio.NewReader(f).ReadString('\n')
	if err != nil && !errors.Is(err, io.EOF) {
		return "", err
	}
	if out != nil {
		if _, err := io.WriteString(out, "\n"); err != nil {
			return "", err
		}
	}
	return strings.TrimSpace(line), nil
}

// EOF: "input.go"
