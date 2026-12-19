// File: "tui_test.go"

package tui

import (
	"bytes"
	"context"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/perm"
	"github.com/azorg/we/internal/redact"
)

func TestLineModePermissionsModeAndRedactionCommands(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	cfg := config.Default()
	svc, err := perm.NewService(agentDir, ws)
	if err != nil {
		t.Fatal(err)
	}
	engine := redact.NewDefault()
	input := strings.Join([]string{
		"/help",
		"/permissions allow read README.md",
		"/permissions list",
		"/permissions deny bash rm -rf *",
		"/permissions revoke bash",
		"/permissions list",
		"/mode full-access",
		"/full-access",
		"/redaction status",
		"/redaction preview mail alice@example.com",
		"/model local/llama3.1",
		"/redaction off",
		"/quit",
	}, "\n") + "\n"
	var out bytes.Buffer
	err = New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      cfg,
		Permissions: svc,
		Redaction:   engine,
		ModelRef:    "opencode-go/deepseek-v4.1-flash",
		Mode:        core.PermissionChat,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	text := out.String()
	for _, want := range []string{
		"Commands:", "rule added: [project] allow read \"README.md\"",
		"allow read \"README.md\"", "rules removed: 1",
		"warning: full-access granted", "mode: full-access",
		"redaction: enabled", "__WE_", "model: local/llama3.1",
		"warning: redaction disabled",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("output missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "alice@example.com") {
		t.Errorf("redaction preview leaked email:\n%s", text)
	}
}

func TestLineModeExecutorAndApprovalPrompt(t *testing.T) {
	agentDir := t.TempDir()
	ws := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	svc, _ := perm.NewService(agentDir, ws)
	var calls int
	var gotPrompt, gotMode string
	var decision core.ApprovalDecision
	executor := func(ctx context.Context, prompt string, history []llm.Message, mode core.PermissionMode, modelRef string, approver core.Approver) (core.Result, error) {
		calls++
		gotPrompt = prompt
		gotMode = string(mode)
		if approver != nil {
			d, err := approver.Approve(ctx, core.ApprovalRequest{Tool: "bash", Resource: "echo hi"})
			if err != nil {
				return core.Result{}, err
			}
			decision = d
		}
		return core.Result{Text: "reply text", Messages: []llm.Message{{Role: "assistant", Content: "reply text"}}}, nil
	}
	input := "hello world\no\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams:     Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir:     ws,
		Config:      config.Default(),
		Permissions: svc,
		Redaction:   redact.NewDefault(),
		ModelRef:    "m",
		Mode:        core.PermissionChat,
		Executor:    executor,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if calls != 1 || gotPrompt != "hello world" || gotMode != "chat" {
		t.Errorf("executor calls=%d prompt=%q mode=%q", calls, gotPrompt, gotMode)
	}
	if decision != core.ApprovalOnce {
		t.Errorf("approval decision = %q, want once", decision)
	}
	if !strings.Contains(out.String(), "reply text") || !strings.Contains(out.String(), "[approval]") {
		t.Errorf("output = %q", out.String())
	}
}

// EOF: "tui_test.go"
