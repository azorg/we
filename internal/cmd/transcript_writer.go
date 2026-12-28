// File: "transcript_writer.go"

package cmd

import (
	"github.com/azorg/xlog"
	"strings"
)

// TranscriptWriter queues formatted records for the TUI service transcript.
type TranscriptWriter struct {
	notify func(string)
}

var _ xlog.Writer = TranscriptWriter{}

// Write leaves terminal sanitization and rendering to the UI event loop.
func (w TranscriptWriter) Write(p []byte) (int, error) {
	if line := strings.TrimRight(string(p), "\r\n"); line != "" {
		w.notify(line)
	}
	return len(p), nil
}

// IsRotatable reports that the transcript is not a file.
func (TranscriptWriter) IsRotatable() bool { return false }

// Rotate has no effect on a transcript.
func (TranscriptWriter) Rotate() error { return nil }

// Close leaves ownership of the UI with the command.
func (TranscriptWriter) Close() error { return nil }

// EOF: "transcript_writer.go"
