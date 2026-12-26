// File: "limits.go"

package cmd

import (
	"path/filepath"
	"time"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/internal/tools"
)

func toolLimitsFromConfig(cfg config.Config) tools.Limits {
	l := cfg.Limits
	return tools.Limits{
		BashTimeout:    time.Duration(l.BashTimeoutMS) * time.Millisecond,
		MaxOutputBytes: l.BashMaxOutputBytes,
		MaxReadBytes:   l.ReadMaxBytes,
		MaxSearchLines: l.SearchMaxLines,
		SnapshotDir:    filepath.Join(cfg.EffectiveAgentDir(), "snapshots"),
		MemoryMB:       l.BashMemoryMB,
		ProcessMax:     l.BashProcessMax,
		FileSizeMB:     l.BashFileSizeMB,
	}
}

func llmTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Timeout.RequestMs > 0 {
		return time.Duration(cfg.Timeout.RequestMs) * time.Millisecond
	}
	if cfg.Limits.LLMTimeoutSeconds > 0 {
		return time.Duration(cfg.Limits.LLMTimeoutSeconds) * time.Second
	}
	return time.Duration(config.DefaultLLMTimeoutSeconds) * time.Second
}

func llmConnectTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Timeout.ConnectMs > 0 {
		return time.Duration(cfg.Timeout.ConnectMs) * time.Millisecond
	}
	return 0
}

func llmIdleTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Timeout.IdleMs > 0 {
		return time.Duration(cfg.Timeout.IdleMs) * time.Millisecond
	}
	return 0
}

func llmHeaderMaxTimeoutFromConfig(cfg config.Config) time.Duration {
	if cfg.Timeout.HeaderMaxMs > 0 {
		return time.Duration(cfg.Timeout.HeaderMaxMs) * time.Millisecond
	}
	return time.Duration(config.DefaultLLMHeaderMaxMs) * time.Millisecond
}

// newProviderClient constructs a provider client and applies the configured
// timeout budgets and retry policy from timeout.*/retry.* settings.
func newProviderClient(cfg config.Config, spec llm.ProviderSpec, model string) (llm.MessagesClient, error) {
	if spec.Timeout <= 0 {
		spec.Timeout = llmTimeoutFromConfig(cfg)
	}
	if spec.ConnectTimeout <= 0 {
		spec.ConnectTimeout = llmConnectTimeoutFromConfig(cfg)
	}
	if spec.IdleTimeout <= 0 {
		spec.IdleTimeout = llmIdleTimeoutFromConfig(cfg)
	}
	client, err := llm.NewClient(spec, model)
	if err != nil {
		return nil, err
	}
	if rc, ok := client.(*llm.RetryClient); ok {
		_, maxRetries, baseDelay := cfg.RetryClientPolicy()
		rc.MaxRetries = maxRetries
		serverDelay := cfg.Retry.MaxDelayMs
		if cfg.Retry.Provider != nil && cfg.Retry.Provider.MaxRetryDelayMs > 0 {
			serverDelay = cfg.Retry.Provider.MaxRetryDelayMs
		}
		if serverDelay > 0 && int64(serverDelay) <= int64(time.Duration(1<<63-1)/time.Millisecond) {
			rc.MaxServerDelay = time.Duration(serverDelay) * time.Millisecond
		}
		if baseDelay > 0 {
			rc.BaseDelay = baseDelay
		}
		rc.HeaderMaxTimeout = llmHeaderMaxTimeoutFromConfig(cfg)
	}
	return client, nil
}

func providerResumePolicy(cfg config.Config) core.ProviderResumePolicy {
	if cfg.ProviderAutoResume.Disable || !cfg.Retry.Enabled {
		return core.ProviderResumePolicy{}
	}
	delay, limit := cfg.ProviderAutoResume.Delays()
	return core.ProviderResumePolicy{Delay: delay, MaxDelay: limit}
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
		outWritef(streams.Stderr, "%s: %v\n", prefix, err)
		return nil, false
	}
	if p != nil && p.RequireSandbox && tools.SandboxKind() == "none" {
		outWritef(streams.Stderr, "%s: managed policy requires an OS sandbox, but none is available\n", prefix)
		return nil, false
	}
	return p, true
}

// EOF: "limits.go"
