// File: "ext_timer_host.go"

package cmd

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"os"
	"path/filepath"
	"strings"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/policy"
	"github.com/azorg/we/pkg/ext"
	"github.com/azorg/we/pkg/trust"
)

const sessionTimerCapability = "session-timers"

// enableSessionTimers is called only by the main frontends, before loading Lua.
func (h *extHost) enableSessionTimers() {
	h.timers = &ext.LuaTimerHost{}
	h.recovery = &ext.LuaRecoveryHost{}
}

func (h *extHost) setTimerSession(id string) {
	allowed := h.capabilityTrusted()
	if h.timers != nil {
		// Each active branch in FileStore is a separate session; reopening the
		// same file still creates a new timer generation.
		h.timers.SetScope(id, id, h.workspace, allowed)
	}
	if h.recovery != nil {
		h.recovery.SetScope(id, id, h.workspace, allowed)
	}
}

// capabilityTrusted reports whether user-installed extension capabilities may
// run in the current workspace. Absent trust state is the zero-config default:
// installed extensions are trusted until an explicit deny decision or a denied
// project-trust default says otherwise. Project extensions never receive
// automatic grants because capabilityGrant requires a user installation.
func (h *extHost) capabilityTrusted() bool {
	if h == nil {
		return false
	}
	agentDir := loadDefaultConfig().EffectiveAgentDir()
	return capabilityAllowed(agentDir, h.workspace)
}

func capabilityAllowed(agentDir, workspace string) bool {
	decision, err := trust.Get(agentDir, workspace)
	if err != nil || decision == trust.Denied {
		return false
	}
	if decision == trust.Trusted {
		return true
	}
	cfg := loadDefaultConfig()
	return !strings.EqualFold(strings.TrimSpace(cfg.DefaultProjectTrust), "denied")
}

// autoCapabilityGrantID returns a stable synthetic grant identity for a
// declared capability of a unique user installation. It changes only with the
// capability or installation path, not with permission file rewrites.
func autoCapabilityGrantID(capability, path string) string {
	sum := sha256.Sum256([]byte(capability + "\x00" + path))
	return "auto:" + hex.EncodeToString(sum[:16])
}

// pauseSessionTimers clears the live timer/task scope and drains admitted work
// without closing the host. The host can be re-armed later with a fresh scope
// (for example for the post-run presentation event).
func (h *extHost) pauseSessionTimers() {
	if h.timers != nil {
		h.timers.SetScope("", "", "", false)
	}
	if h.recovery != nil {
		h.recovery.SetScope("", "", "", false)
	}
}

func (h *extHost) stopSessionTimers() {
	if h.timers != nil {
		h.timers.Close()
	}
	if h.recovery != nil {
		h.recovery.Close()
	}
}

func (h *extHost) timerGrant(agentDir, path string, m ext.Manifest) func(string) string {
	if h.timers == nil {
		return nil
	}
	return h.capabilityGrant(agentDir, path, m, sessionTimerCapability)
}

func (h *extHost) recoveryGrant(agentDir, path string, m ext.Manifest) (string, func(string) string) {
	if h.recovery == nil {
		return "", nil
	}
	grant := h.capabilityGrant(agentDir, path, m, ext.LuaRecoveryPermission)
	if grant == nil {
		return "", nil
	}
	id := grant(h.workspace)
	if id == "" {
		return "", nil
	}
	return id, grant
}

// capabilityGrant builds the grant callback shared by session timers, recovery
// proposals, tasks and editor operations. For a unique user installation an
// explicit deny or ask rule blocks the capability; an exact allow rule returns
// its rule identity; otherwise the declared capability is auto-granted. Trust,
// installation identity and managed policy are rechecked on every call.
func (h *extHost) capabilityGrant(agentDir, path string, m ext.Manifest, capability string) func(string) string {
	if m.Permissions[capability] != true || !installedSettings(agentDir, path, m) {
		return nil
	}
	identity, err := os.Stat(path)
	if err != nil {
		return nil
	}
	entryPath := filepath.Join(path, filepath.FromSlash(m.Entry))
	entry, err := os.Stat(entryPath)
	if err != nil || !entry.Mode().IsRegular() {
		return nil
	}
	permDir := perm.DefaultDir()
	autoID := autoCapabilityGrantID(capability, path)
	return func(workspace string) string {
		// Use only the captured user installation and workspace. Never consult
		// mutable frontend callbacks to authorize an older invocation.
		if !capabilityAllowed(agentDir, workspace) {
			return ""
		}
		if !ext.IsEnabled(agentDir, m.Name) {
			return ""
		}
		current, err := os.Stat(path)
		if err != nil || !os.SameFile(identity, current) || !installedSettings(agentDir, path, m) {
			return ""
		}
		currentEntry, err := os.Stat(entryPath)
		if err != nil || !os.SameFile(entry, currentEntry) || entry.Size() != currentEntry.Size() || !entry.ModTime().Equal(currentEntry.ModTime()) {
			return ""
		}
		managed, err := policy.Load()
		if err != nil || (managed != nil && (managed.RequireSandbox || managed.ToolCallBefore != nil)) {
			return ""
		}
		if allowed, _ := managed.Check(capability, path); !allowed {
			return ""
		}
		svc, err := perm.NewService(permDir, workspace)
		if err != nil {
			return ""
		}
		if effect, _, ok := svc.Decide(capability, path); ok && (effect == perm.Deny || effect == perm.Ask) {
			return ""
		}
		if effect, rule, ok := svc.DecideExplicit(capability, path); ok && effect == perm.Allow {
			return rule.ID
		}
		return autoID
	}
}

func (h *extHost) recoverySource() core.RecoveryProposalSource {
	if h == nil || h.recovery == nil {
		return nil
	}
	host := h.recovery
	return func(ctx context.Context) (core.RecoveryProposalSnapshot, error) {
		snapshot, err := host.Snapshot(ctx)
		if err != nil {
			return core.RecoveryProposalSnapshot{}, err
		}
		calls := make([]func(context.Context, core.RecoveryProposalInput) (core.RecoveryProposalDecision, error), len(snapshot.Calls))
		for i, call := range snapshot.Calls {
			if call == nil {
				continue
			}
			call := call
			calls[i] = func(ctx context.Context, input core.RecoveryProposalInput) (core.RecoveryProposalDecision, error) {
				kind, delay, err := call(ctx, input.Reason, input.Attempt)
				if err != nil {
					return core.RecoveryProposalDecision{}, err
				}
				return core.RecoveryProposalDecision{Kind: kind, DelayMS: delay}, nil
			}
		}
		return core.RecoveryProposalSnapshot{Current: snapshot.Current, Calls: calls}, nil
	}
}

func (h *extHost) watchTimerShutdown(ctx context.Context) func() {
	if h.timers == nil && h.recovery == nil {
		return func() {}
	}
	stop := context.AfterFunc(ctx, h.stopSessionTimers)
	return func() { stop() }
}

func (h *extHost) setModelRef(ref string) {
	h.mu.Lock()
	h.modelRef = ref
	h.mu.Unlock()
}

func (h *extHost) getModelRef() string {
	h.mu.Lock()
	defer h.mu.Unlock()
	return h.modelRef
}

// EOF: "ext_timer_host.go"
