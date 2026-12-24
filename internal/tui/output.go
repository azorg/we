// File: "output.go"

package tui

import (
	"fmt"
	"io"
)

func uiOutWriteln(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		return
	}
}

func uiOutWritestr(w io.Writer, s string) {
	if _, err := fmt.Fprint(w, s); err != nil {
		return
	}
}

// EOF: "output.go"
