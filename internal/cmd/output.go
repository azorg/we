// File: "output.go"

package cmd

import (
	"fmt"
	"io"
)

func outWritef(w io.Writer, format string, args ...any) {
	if _, err := fmt.Fprintf(w, format, args...); err != nil {
		return
	}
}

func outWriteln(w io.Writer, args ...any) {
	if _, err := fmt.Fprintln(w, args...); err != nil {
		return
	}
}

func outWritestr(w io.Writer, s string) {
	if _, err := fmt.Fprint(w, s); err != nil {
		return
	}
}

// EOF: "output.go"
