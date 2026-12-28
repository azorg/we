// File: "ext_logger.go"

package cmd

import (
	"math"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	welog "github.com/azorg/we/internal/log"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/redact"
	"github.com/azorg/xlog/logx"
)

const (
	extLogQueueSize    = 256
	extLogDrainTimeout = 2 * time.Second
)

type extLogRecord struct {
	level string
	msg   string
	args  []any
}

// extLogSink writes validated Lua log records to one extension log file.
// Records are masked, sanitized, rate limited, queued (bounded) and written
// by one worker with inter-process safe rotation.
type extLogSink struct {
	name      string
	runtime   string
	logger    *logx.Logger
	redactor  *redact.Engine
	sessionID func() string
	mu        sync.Mutex
	tokens    float64
	last      time.Time
	dropped   atomic.Int64

	queueMu sync.RWMutex
	closed  bool
	ch      chan extLogRecord
	wg      sync.WaitGroup
}

func newExtensionLogSink(agentDir string, m ext.Manifest, cfg welog.Config, sessionID func() string) (*extLogSink, error) {
	hintLevel, hintFormat := ext.LoggerHint(m)
	settings := cfg.ResolveExtension(m.Name, hintLevel, hintFormat)
	sink := &extLogSink{
		name:      m.Name,
		runtime:   "lua",
		redactor:  redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask}),
		sessionID: sessionID,
		tokens:    float64(DefaultExtensionLogBurst),
	}
	if !settings.Enabled {
		return sink, nil
	}
	logsDir := filepath.Join(agentDir, "logs")
	writer, err := welog.NewRotatingWriterBudget(filepath.Join(logsDir, "ext"), m.Name+".log", settings.Rotation, logsDir)
	if err != nil {
		return nil, err
	}
	sink.logger = welog.NewWriterLogger(settings.Level, settings.Format, writer)
	sink.ch = make(chan extLogRecord, extLogQueueSize)
	sink.wg.Add(1)
	go sink.worker()
	return sink, nil
}

func (s *extLogSink) worker() {
	defer s.wg.Done()
	for rec := range s.ch {
		s.write(rec)
	}
}

func (s *extLogSink) write(rec extLogRecord) {
	defer func() { _ = recover() }()
	switch rec.level {
	case "flood":
		s.logger.Flood(rec.msg, rec.args...)
	case "trace":
		s.logger.Trace(rec.msg, rec.args...)
	case "debug":
		s.logger.Debug(rec.msg, rec.args...)
	case "info":
		s.logger.Info(rec.msg, rec.args...)
	case "warn":
		s.logger.Warn(rec.msg, rec.args...)
	case "error":
		s.logger.Error(rec.msg, rec.args...)
	}
}

// Close stops accepting records, drains the queue and waits up to timeout.
func (s *extLogSink) Close(timeout time.Duration) {
	if s == nil || s.ch == nil {
		return
	}
	s.queueMu.Lock()
	if !s.closed {
		s.closed = true
		close(s.ch)
	}
	s.queueMu.Unlock()
	if timeout <= 0 {
		timeout = extLogDrainTimeout
	}
	done := make(chan struct{})
	go func() {
		s.wg.Wait()
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(timeout):
	}
}

func (s *extLogSink) allow() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	now := time.Now()
	if !s.last.IsZero() {
		s.tokens = math.Min(float64(DefaultExtensionLogBurst), s.tokens+now.Sub(s.last).Seconds()*float64(DefaultExtensionLogRate))
	}
	s.last = now
	if s.tokens < 1 {
		s.dropped.Add(1)
		return false
	}
	s.tokens--
	return true
}

// Dropped reports records dropped by the rate limiter.
func (s *extLogSink) Dropped() int64 { return s.dropped.Load() }

func (s *extLogSink) clean(text string, limit int) string {
	if s.redactor != nil {
		text = s.redactor.Mask(text)
	}
	var b strings.Builder
	for _, r := range text {
		if r < 0x20 || r == 0x7f || (r >= 0x80 && r <= 0x9f) {
			b.WriteByte(' ')
			continue
		}
		b.WriteRune(r)
	}
	out := b.String()
	if limit > 0 && len(out) > limit {
		out = strings.ToValidUTF8(out[:limit], "")
	}
	return out
}

func sensitiveLogKey(key string) bool {
	k := strings.ToLower(key)
	for _, bad := range []string{"password", "passwd", "secret", "token", "authorization", "cookie", "api_key", "apikey", "credential", "private_key", "body", "payload", "header", "query", "args", "argv"} {
		if strings.Contains(k, bad) {
			return true
		}
	}
	return false
}

// Log implements ext.LuaCapabilities.Log by enqueueing one bounded record.
func (s *extLogSink) Log(level, message string, fields map[string]any) error {
	if s == nil || s.logger == nil {
		return nil
	}
	if !s.allow() {
		return nil
	}
	args := []any{"extension", s.name, "runtime", s.runtime}
	if s.sessionID != nil {
		if sid := strings.TrimSpace(s.sessionID()); sid != "" {
			args = append(args, "session_id", s.clean(sid, 128))
		}
	}
	requestID, _ := fields["_we_request_id"].(string)
	route, _ := fields["_we_route"].(string)
	if requestID != "" {
		args = append(args, "request_id", s.clean(requestID, 128))
	}
	if route != "" {
		args = append(args, "route", s.clean(route, 256))
	}
	keys := make([]string, 0, len(fields))
	for k := range fields {
		if strings.HasPrefix(k, "_we_") {
			continue
		}
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if sensitiveLogKey(k) {
			continue
		}
		switch x := fields[k].(type) {
		case string:
			args = append(args, "ext."+k, s.clean(x, 1024))
		case float64:
			args = append(args, "ext."+k, x)
		case bool:
			args = append(args, "ext."+k, x)
		}
	}
	rec := extLogRecord{level: level, msg: s.clean(message, 4096), args: args}
	s.queueMu.RLock()
	if s.closed {
		s.queueMu.RUnlock()
		return nil
	}
	select {
	case s.ch <- rec:
	default:
		s.dropped.Add(1)
	}
	s.queueMu.RUnlock()
	return nil
}

// EOF: "ext_logger.go"
