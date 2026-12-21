// File: "stream.go"

package llm

import (
	"bufio"
	"context"
	"fmt"
	"io"
	"strings"
)

type countingReader struct {
	r io.Reader
	n int
}

func (c *countingReader) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	c.n += n
	return n, err
}

// readSSE parses a text/event-stream response and invokes fn for each event.
// It returns the number of wire bytes consumed.
func readSSE(r io.Reader, fn func(event, data string) error) (int, error) {
	cr := &countingReader{r: r}
	sc := bufio.NewScanner(cr)
	sc.Buffer(make([]byte, 0, sseInitialBuffer), sseMaxBuffer)
	var event string
	var dataLines []string
	dispatch := func() error {
		if len(dataLines) == 0 {
			event = ""
			return nil
		}
		data := strings.Join(dataLines, "\n")
		err := fn(event, data)
		event = ""
		dataLines = nil
		return err
	}
	for sc.Scan() {
		line := strings.TrimSuffix(sc.Text(), "\r")
		if line == "" {
			if err := dispatch(); err != nil {
				return cr.n, err
			}
			continue
		}
		if strings.HasPrefix(line, ":") {
			continue
		}
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			d := strings.TrimPrefix(line, "data:")
			d = strings.TrimPrefix(d, " ")
			dataLines = append(dataLines, d)
		}
	}
	if err := sc.Err(); err != nil {
		return cr.n, fmt.Errorf("llm: read stream: %w", err)
	}
	if err := dispatch(); err != nil {
		return cr.n, err
	}
	return cr.n, nil
}

// isEventStream reports whether the response should be parsed as SSE.
func isEventStream(contentType string) bool {
	return strings.Contains(strings.ToLower(contentType), "text/event-stream")
}

var _ = context.Background

// EOF: "stream.go"
