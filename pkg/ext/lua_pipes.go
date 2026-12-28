// File: "lua_pipes.go"

package ext

import (
	"context"
	"errors"
	"io"
	"os"
	"os/exec"
	"strings"
	"sync"
	"time"
)

const (
	pipeWriteLimit = 16 << 10
	pipeReadLimit  = 64 << 10
)

// Channel previews are byte streams, not messages. After loss, never splice
// a later suffix to the retained prefix. Final capture has its own budget.
type pipeOutput struct {
	mu    sync.Mutex
	data  strings.Builder
	limit int
	eof   bool
	lost  bool
}

func (p *pipeOutput) Write(data []byte) (int, error) {
	p.mu.Lock()
	defer p.mu.Unlock()
	if !p.lost {
		n := min(len(data), p.limit-p.data.Len())
		p.data.Write(data[:n])
		p.lost = n < len(data)
	}
	return len(data), nil
}

func (p *pipeOutput) read() (string, bool, bool) {
	p.mu.Lock()
	defer p.mu.Unlock()
	data := p.data.String()
	p.data.Reset()
	return data, p.eof, p.lost
}

func (p *pipeOutput) drain(src *os.File, final io.Writer) error {
	_, err := io.Copy(io.MultiWriter(p, final), src)
	p.mu.Lock()
	p.eof = true
	p.lost = p.lost || err != nil
	p.mu.Unlock()
	return err
}

type processPipes struct {
	mu          sync.Mutex
	input       chan string
	sealed      bool
	out, stderr pipeOutput
}

func newProcessPipes(limit int) *processPipes {
	p := &processPipes{input: make(chan string, 4)}
	p.out.limit = min(limit, pipeReadLimit)
	p.stderr.limit = p.out.limit
	return p
}

func (p *processPipes) seal() bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return false
	}
	p.sealed = true
	close(p.input)
	return true
}

func (p *processPipes) enqueue(data string) string {
	p.mu.Lock()
	defer p.mu.Unlock()
	if p.sealed {
		return "input_closed"
	}
	select {
	case p.input <- strings.Clone(data):
		return ""
	default:
		return "would_block"
	}
}

// run owns all descriptors: Wait never closes a reader while it is draining.
// A child can close either output before it exits. Descendants which keep an
// inherited descriptor open cannot hold the task beyond the pipe grace period.
func (p *processPipes) run(ctx context.Context, cmd *exec.Cmd, out, stderr io.Writer) error {
	defer p.seal()
	closePipe := func(f *os.File) { _ = f.Close() }
	in, w, err := os.Pipe()
	if err != nil {
		return err
	}
	defer closePipe(in)
	defer closePipe(w)
	stdout, ow, err := os.Pipe()
	if err != nil {
		return err
	}
	defer closePipe(stdout)
	defer closePipe(ow)
	diagnostics, ew, err := os.Pipe()
	if err != nil {
		return err
	}
	defer closePipe(diagnostics)
	defer closePipe(ew)
	cmd.Stdin, cmd.Stdout, cmd.Stderr = in, ow, ew
	if err = cmd.Start(); err != nil {
		return err
	}
	_ = in.Close()
	_ = ow.Close()
	_ = ew.Close()
	outputDone := make(chan error, 2)
	go func() { outputDone <- p.out.drain(stdout, out) }()
	go func() { outputDone <- p.stderr.drain(diagnostics, stderr) }()
	inputDone := make(chan struct{})
	go func() {
		defer close(inputDone)
		defer p.seal()
		defer closePipe(w)
		for data := range p.input {
			if ctx.Err() != nil {
				return
			}
			if _, err := io.WriteString(w, data); err != nil {
				return
			}
		}
	}()
	err = cmd.Wait()
	p.seal()
	_ = w.Close()
	timer := time.AfterFunc(luaPipeGrace, func() { _ = stdout.Close(); _ = diagnostics.Close() })
	defer timer.Stop()
	<-inputDone
	first, second := <-outputDone, <-outputDone
	if first != nil || second != nil {
		return errors.New("interactive process output interrupted")
	}
	return err
}

// pipeOperation holds the scheduler lock only for in-memory state changes.
func pipeOperation(j *luaTask, op, data string) (any, string) {
	p := j.pipes
	if p == nil {
		return nil, "not_interactive"
	}
	active := j.status == "running" && !j.cancelling && j.ctx.Err() == nil
	switch op {
	case "write":
		if !active || j.finished {
			return nil, "input_closed"
		}
		if code := p.enqueue(data); code != "" {
			return nil, code
		}
		return true, ""
	case "closeInput":
		return active && !j.finished && p.seal(), ""
	default:
		stream := &p.out
		if op == "readError" {
			stream = &p.stderr
		}
		var chunk string
		var eof, lost bool
		if j.status == "completed" || (active && !j.finished) {
			chunk, eof, lost = stream.read()
		} else if j.status != "running" {
			eof = true
		}
		return map[string]any{"data": chunk, "eof": eof, "truncated": lost, "status": j.status}, ""
	}
}

// EOF: "lua_pipes.go"
