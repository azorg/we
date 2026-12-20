// File: "limits.go"

package cmd

import (
	"fmt"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/tools"
	"path/filepath"
)

func toolLimitsFromConfig(cfg config.Config) tools.Limits {
	l := cfg.Limits
	return tools.Limits{
		BashTimeout:    time.Duration(l.BashTimeoutMS) * time.Millisecond,
		MaxOutputBytes: l.BashMaxOutputBytes,
		MaxReadBytes:   l.ReadMaxBytes,
		MaxSearchLines: l.SearchMaxLines,
		SnapshotDir:    filepath.Join(config.DefaultDir(), "snapshots"),
		MemoryMB:       l.BashMemoryMB,
		ProcessMax:     l.BashProcessMax,
		FileSizeMB:     l.BashFileSizeMB,
	}
}

func llmTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.LLMTimeoutSeconds > 0 {
		return time.Duration(cfg.Limits.LLMTimeoutSeconds) * time.Second
	}
	return time.Duration(config.DefaultLLMTimeoutSeconds) * time.Second
}

func extensionTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.ExtensionTimeoutSeconds > 0 {
		return time.Duration(cfg.Limits.ExtensionTimeoutSeconds) * time.Second
	}
	return time.Duration(config.DefaultExtensionTimeoutSeconds) * time.Second
}

func sessionMaxDurationFromConfig(cfg config.Config) time.Duration {
	if cfg.Limits.SessionMaxDurationSeconds > 0 {
		return time.Duration(cfg.Limits.SessionMaxDurationSeconds) * time.Second
	}
	return 0
}

func loadManagedPolicy(streams IO, prefix string) (*policy.Policy, bool) {
	p, err := policy.Load()
	if err != nil {
		fmt.Fprintf(streams.Stderr, "%s: %v\n", prefix, err)
		return nil, false
	}
	if p != nil && p.RequireSandbox && tools.SandboxKind() == "none" {
		fmt.Fprintf(streams.Stderr, "%s: managed policy requires an OS sandbox, but none is available\n", prefix)
		return nil, false
	}
	return p, true
}

// EOF: "limits.go"
