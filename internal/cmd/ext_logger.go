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
	"github.com/azorg/xlog"
)

// extLogSink writes validated Lua log records to one extension log file.
// Writes are synchronous, masked, sanitized, rate limited and inter-process safe.
type extLogSink struct {
	name      string
	runtime   string
	logger    *xlog.Logger
	redactor  *redact.Engine
	sessionID func() string
	mu        sync.Mutex
	tokens    float64
	last      time.Time
	dropped   atomic.Int64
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
	return sink, nil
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

// Log implements ext.LuaCapabilities.Log.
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
	keys := make([]string, 0, len(fields))
	for k := range fields {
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
	msg := s.clean(message, 4096)
	switch level {
	case "flood":
		s.logger.Flood(msg, args...)
	case "trace":
		s.logger.Trace(msg, args...)
	case "debug":
		s.logger.Debug(msg, args...)
	case "info":
		s.logger.Info(msg, args...)
	case "warn":
		s.logger.Warn(msg, args...)
	case "error":
		s.logger.Error(msg, args...)
	}
	return nil
}

// EOF: "ext_logger.go"
