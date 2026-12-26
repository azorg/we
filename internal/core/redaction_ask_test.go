// File: "redaction_ask_test.go"

package core

import (
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"

	"github.com/azorg/we/internal/audit"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func askTestEngine() *redact.Engine {
	return redact.New(redact.Options{Enabled: true, Policy: redact.PolicyAsk})
}

func TestRunRedactionAskMaskSendCancel(t *testing.T) {
	dir := t.TempDir()
	t.Run("mask once", func(t *testing.T) {
		engine := askTestEngine()
		asked := 0
		var capture captureClient
		capture.next = func(n int, req llm.Request) *llm.Response {
			return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
		}
		approver := RedactionApproverFunc(func(_ context.Context, req RedactionRequest) (RedactionDecision, error) {
			asked++
			if req.Total != 1 || len(req.Candidates) != 1 || req.Candidates[0].Kind != "EMAIL" || req.Candidates[0].Count != 1 {
				t.Errorf("redaction request = %+v", req)
			}
			return RedactionDecision{Action: RedactionActionMask, Scope: RedactionScopeOnce}, nil
		})
		_, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
			Redaction: engine, RedactionApprover: approver,
		}, "mail alice@example.com please")
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		if asked != 1 {
			t.Fatalf("ask count = %d, want 1", asked)
		}
		raw, _ := json.Marshal(capture.reqs[0].Messages)
		if strings.Contains(string(raw), "alice@example.com") {
			t.Fatalf("mask decision leaked raw email: %s", raw)
		}
		if !strings.Contains(capture.reqs[0].System, "# Redaction") || !strings.Contains(capture.reqs[0].System, "placeholder tokens") || !strings.Contains(capture.reqs[0].System, "do not retry with another guessed variant") {
			t.Errorf("system prompt missing redaction contract")
		}
		if engine.Decision("alice@example.com") != "mask" {
			t.Errorf("value decision not remembered")
		}
	})
	t.Run("send as is", func(t *testing.T) {
		engine := askTestEngine()
		var capture captureClient
		capture.next = func(n int, req llm.Request) *llm.Response {
			return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
		}
		approver := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
			return RedactionDecision{Action: RedactionActionSend, Scope: RedactionScopeOnce}, nil
		})
		_, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
			Redaction: engine, RedactionApprover: approver,
		}, "mail alice@example.com and #hide[my-login]")
		if err != nil {
			t.Fatalf("Run: %v", err)
		}
		raw, _ := json.Marshal(capture.reqs[0].Messages)
		if !strings.Contains(string(raw), "alice@example.com") {
			t.Fatalf("send decision did not send raw candidate: %s", raw)
		}
		if strings.Contains(string(raw), "my-login") {
			t.Fatalf("explicit #hide was not masked under send: %s", raw)
		}
	})
	t.Run("cancel", func(t *testing.T) {
		engine := askTestEngine()
		calls := 0
		capture := captureClient{next: func(int, llm.Request) *llm.Response {
			calls++
			return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
		}}
		approver := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
			return RedactionDecision{Action: RedactionActionCancel, Scope: RedactionScopeOnce}, nil
		})
		_, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
			Redaction: engine, RedactionApprover: approver,
		}, "mail alice@example.com")
		if !errors.Is(err, ErrRedactionCancelled) {
			t.Fatalf("err = %v, want ErrRedactionCancelled", err)
		}
		if calls != 0 {
			t.Fatalf("provider called %d times after cancel", calls)
		}
	})
	t.Run("no approver fails closed", func(t *testing.T) {
		engine := askTestEngine()
		calls := 0
		capture := captureClient{next: func(int, llm.Request) *llm.Response {
			calls++
			return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
		}}
		_, err := Run(context.Background(), Options{
			WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
			Redaction: engine,
		}, "mail alice@example.com")
		if !errors.Is(err, ErrRedactionNoApprover) || !strings.Contains(err.Error(), "EMAIL") ||
			!strings.Contains(err.Error(), "--redaction-policy") || strings.Contains(err.Error(), "cancelled by user") {
			t.Fatalf("err = %v", err)
		}
		if calls != 0 {
			t.Fatalf("provider called %d times without approver", calls)
		}
	})
}

func TestRunRedactionAskScopesAndDedup(t *testing.T) {
	dir := t.TempDir()
	for _, tc := range []struct {
		name  string
		act   RedactionAction
		scope RedactionScope
	}{
		{"mask session", RedactionActionMask, RedactionScopeSession},
		{"send session", RedactionActionSend, RedactionScopeSession},
		{"mask project", RedactionActionMask, RedactionScopeProject},
		{"send global", RedactionActionSend, RedactionScopeGlobal},
	} {
		t.Run(tc.name, func(t *testing.T) {
			engine := askTestEngine()
			asked := 0
			persisted := 0
			approver := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
				asked++
				return RedactionDecision{Action: tc.act, Scope: tc.scope}, nil
			})
			capture := captureClient{next: func(int, llm.Request) *llm.Response {
				return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
			}}
			opts := Options{
				WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
				Redaction: engine, RedactionApprover: approver,
				RedactionPolicyUpdate: func(scope RedactionScope, policy redact.Policy) error {
					persisted++
					if scope != tc.scope {
						t.Errorf("persist scope = %q, want %q", scope, tc.scope)
					}
					return nil
				},
			}
			if _, err := Run(context.Background(), opts, "mail alice@example.com"); err != nil {
				t.Fatalf("first Run: %v", err)
			}
			if asked != 1 {
				t.Fatalf("asks = %d, want 1", asked)
			}
			// A different value in the same scope must not ask again.
			capture.next = func(int, llm.Request) *llm.Response {
				return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
			}
			if _, err := Run(context.Background(), opts, "mail bob@example.com"); err != nil {
				t.Fatalf("second Run: %v", err)
			}
			if asked != 1 {
				t.Fatalf("scope decision did not disable asks: %d", asked)
			}
			if (tc.scope == RedactionScopeProject || tc.scope == RedactionScopeGlobal) && persisted != 1 {
				t.Fatalf("persist calls = %d, want 1", persisted)
			}
			if tc.act == RedactionActionMask {
				raw, _ := json.Marshal(capture.reqs[len(capture.reqs)-1].Messages)
				if strings.Contains(string(raw), "bob@example.com") {
					t.Errorf("maskAll leaked email: %s", raw)
				}
			}
		})
	}
}

func TestRunRedactionAskOperationalContextAndAudit(t *testing.T) {
	dir := t.TempDir()
	engine := askTestEngine()
	var capture captureClient
	capture.next = func(int, llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	approver := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
		t.Fatalf("operational context must not trigger ask")
		return RedactionDecision{Action: RedactionActionSend}, nil
	})
	prompt := "open https://yandex.ru/pogoda/moscow and read " + filepath.Join(dir, "note.txt")
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
		Redaction: engine, RedactionApprover: approver,
	}, prompt); err != nil {
		t.Fatalf("Run operational context: %v", err)
	}
	raw, _ := json.Marshal(capture.reqs[0].Messages)
	if !strings.Contains(string(raw), "https://yandex.ru/pogoda/moscow") || !strings.Contains(string(raw), filepath.Join(dir, "note.txt")) {
		t.Errorf("operational context was altered: %s", raw)
	}

	// Audit records decision metadata without raw values.
	auditDir := t.TempDir()
	rec, err := audit.Open(auditDir)
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = rec.Close() }()
	engine2 := askTestEngine()
	capture2 := captureClient{next: func(int, llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}}
	approver2 := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
		return RedactionDecision{Action: RedactionActionMask, Scope: RedactionScopeOnce}, nil
	})
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture2,
		Redaction: engine2, RedactionApprover: approver2, Audit: rec, AuditActor: "main", SessionID: "s1",
	}, "secret alice@example.com"); err != nil {
		t.Fatalf("Run audit: %v", err)
	}
	entries, err := audit.Read(auditDir)
	if err != nil || len(entries) == 0 {
		t.Fatalf("audit entries = %v err=%v", entries, err)
	}
	found := false
	data, _ := os.ReadFile(filepath.Join(auditDir, "audit.jsonl"))
	if strings.Contains(string(data), "alice@example.com") {
		t.Errorf("audit leaked raw value: %s", data)
	}
	for _, e := range entries {
		if e.Kind == "redaction" && e.Decision == "mask" {
			found = true
		}
	}
	if !found {
		t.Errorf("redaction audit entry missing: %+v", entries)
	}
}

// TestRunRedactionAskRequestPreviews is the BUG 0063 and redaction approval
// dialog regression: the ask request carries explicit value -> replacement
// pairs (never asterisk-masked previews) and the shown replacement is exactly
// the one used when the user chooses mask.
func TestRunRedactionAskRequestPreviews(t *testing.T) {
	dir := t.TempDir()
	engine := askTestEngine()
	var capture captureClient
	capture.next = func(int, llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	var got RedactionRequest
	approver := RedactionApproverFunc(func(_ context.Context, req RedactionRequest) (RedactionDecision, error) {
		got = req
		return RedactionDecision{Action: RedactionActionMask, Scope: RedactionScopeOnce}, nil
	})
	prompt := "password: hunter2 mail alice@example.com"
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
		Redaction: engine, RedactionApprover: approver,
	}, prompt); err != nil {
		t.Fatalf("Run: %v", err)
	}
	byKind := map[string]RedactionCandidateSummary{}
	for _, c := range got.Candidates {
		byKind[c.Kind] = c
	}
	pw, ok := byKind["PASSWORD"]
	if !ok || len(pw.Replacements) != 1 || pw.Replacements[0].Value != "hunter2" || pw.Replacements[0].Replacement == "" {
		t.Fatalf("PASSWORD summary = %+v", pw)
	}
	mail, ok := byKind["EMAIL"]
	if !ok || len(mail.Replacements) != 1 || mail.Replacements[0].Value != "alice@example.com" || mail.Replacements[0].Replacement == "" {
		t.Fatalf("EMAIL summary = %+v", mail)
	}
	for _, c := range got.Candidates {
		for _, r := range c.Replacements {
			if strings.Contains(r.Replacement, "***") || r.Replacement == r.Value {
				t.Errorf("replacement = %q for %q", r.Replacement, r.Value)
			}
		}
	}
	rawSent, _ := json.Marshal(capture.reqs[0].Messages)
	sent := string(rawSent)
	for _, r := range append(pw.Replacements, mail.Replacements...) {
		if !strings.Contains(sent, r.Replacement) {
			t.Errorf("sent request does not contain shown replacement %q: %s", r.Replacement, sent)
		}
		if strings.Contains(sent, r.Value) {
			t.Errorf("sent request leaked raw value %q: %s", r.Value, sent)
		}
	}
	wantPW := "PASSWORD: " + strconv.Quote(pw.Replacements[0].Value) + " -> " + strconv.Quote(pw.Replacements[0].Replacement)
	if line := FormatRedactionCandidate(pw); !strings.Contains(line, wantPW) {
		t.Errorf("formatted candidate = %q, want %q", line, wantPW)
	}
	wantMail := "EMAIL: " + strconv.Quote(mail.Replacements[0].Value) + " -> " + strconv.Quote(mail.Replacements[0].Replacement)
	if line := FormatRedactionCandidate(mail); !strings.Contains(line, wantMail) {
		t.Errorf("formatted candidate = %q, want %q", line, wantMail)
	}
	summary := strings.Join(FormatRedactionSummaryLines(got), "\n")
	if strings.Contains(summary, "***") || !strings.Contains(summary, "hunter2") || !strings.Contains(summary, "alice@example.com") {
		t.Errorf("summary = %q", summary)
	}
	if kinds := FormatRedactionKinds(got); kinds != "EMAIL, PASSWORD" {
		t.Errorf("kinds = %q, want EMAIL, PASSWORD", kinds)
	}
}

// TestRunRedactionAskIgnoresCodeAssignment is the BUG 0063 end-to-end
// regression: a code assignment such as "pwd = getcwd()" is not a credential,
// so policy ask neither prompts nor blocks the run.
func TestRunRedactionAskIgnoresCodeAssignment(t *testing.T) {
	dir := t.TempDir()
	engine := askTestEngine()
	asked := 0
	var capture captureClient
	capture.next = func(int, llm.Request) *llm.Response {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "ok"}}}
	}
	approver := RedactionApproverFunc(func(_ context.Context, _ RedactionRequest) (RedactionDecision, error) {
		asked++
		return RedactionDecision{Action: RedactionActionCancel, Scope: RedactionScopeOnce}, nil
	})
	prompt := "pwd = getcwd()\npassword = os.environ[\"PW\"]\nprint(pwd)"
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture,
		Redaction: engine, RedactionApprover: approver,
	}, prompt); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if asked != 0 {
		t.Fatalf("redaction ask invoked %d times for code expressions", asked)
	}
	if len(capture.reqs) != 1 {
		t.Fatalf("provider requests = %d, want 1", len(capture.reqs))
	}
}

// EOF: "redaction_ask_test.go"
