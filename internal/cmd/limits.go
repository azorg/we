// File: "limits.go"

package cmd

import (
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/tools"
)

func toolLimitsFromConfig(cfg config.Config) tools.Limits {
	l := cfg.Limits
	return tools.Limits{
		BashTimeout:    time.Duration(l.BashTimeoutMS) * time.Millisecond,
		MaxOutputBytes: l.BashMaxOutputBytes,
		MaxReadBytes:   l.ReadMaxBytes,
		MaxSearchLines: l.SearchMaxLines,
	}
}

func llmTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.LLMTimeoutSeconds > 0 {
		return time.Duration(cfg.Limits.LLMTimeoutSeconds) * time.Second
	}
	return 90 * time.Second
}

func extensionTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.ExtensionTimeoutSeconds > 0 {
		return time.Duration(cfg.Limits.ExtensionTimeoutSeconds) * time.Second
	}
	return 5 * time.Second
}

func sessionMaxDurationFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.SessionMaxDurationSeconds > 0 {
		return time.Duration(cfg.Limits.SessionMaxDurationSeconds) * time.Second
	}
	return 0
}

// EOF: "limits.go"
