// File: "surrogate_guard_auto_test.go"

package core

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func coreEmail(local, label string) string {
	return local + "@" + label + ".invalid"
}

func coreSurPath(parts ...string) string {
	return strings.Join(parts, "")
}

var invalidEmailRE = regexp.MustCompile(`[A-Za-z0-9._%+\-]+@[A-Za-z0-9.\-]+\.invalid`)

func Test_SurrogateGuardAutoRejectsInventedEmailAndCancelsTool(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardAuto})
	e.SetWorkspace(dir)
	rawEmail := coreEmail("wvpn", "xqjk")
	var maskedEmail, candidate string
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			data, _ := json.Marshal(req.Messages)
			maskedEmail = invalidEmailRE.FindString(string(data))
			if maskedEmail != "" && maskedEmail != rawEmail {
				at := strings.IndexByte(maskedEmail, '@')
				local := []byte(maskedEmail[:at])
				if local[0] == 'a' {
					local[0] = 'b'
				} else {
					local[0] = 'a'
				}
				candidate = string(local) + maskedEmail[at:]
			}
			input, _ := json.Marshal(map[string]string{"command": "printf ok > blocked.txt # " + candidate})
			return &llm.Response{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "bash", Input: input}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture, Redaction: e,
	}, "contact "+rawEmail); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if maskedEmail == "" || maskedEmail == rawEmail {
		t.Fatalf("first request did not contain a masked email: %q", maskedEmail)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	second, _ := json.Marshal(capture.reqs[1].Messages)
	if !strings.Contains(string(second), "invented redaction surrogate") || !strings.Contains(string(second), "tool not executed") || !strings.Contains(string(second), "do not retry with modified values") {
		t.Fatalf("second request lacks auto rejection: %s", second)
	}
	if _, err := os.Stat(filepath.Join(dir, "blocked.txt")); !os.IsNotExist(err) {
		t.Fatalf("invented-surrogate bash command was executed (err=%v)", err)
	}
}

func Test_SurrogateGuardAutoBlocksUncorrelatedPath(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardAuto})
	e.SetWorkspace(dir)
	path := coreSurPath("redacted-", "1-", "a9c4", "/note.txt")
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			input, _ := json.Marshal(map[string]string{"path": path, "content": "ok"})
			return &llm.Response{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "write", Input: input}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture, Redaction: e,
	}, "write note"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	second, _ := json.Marshal(capture.reqs[1].Messages)
	if !strings.Contains(string(second), "invented redaction surrogate") {
		t.Fatalf("second request lacks auto rejection: %s", second)
	}
	if _, err := os.Stat(filepath.Join(dir, "redacted-1-a9c4", "note.txt")); !os.IsNotExist(err) {
		t.Fatalf("path with invented surrogate was written (err=%v)", err)
	}
}

func Test_SurrogateGuardAutoWarnsAndExecutesLowProbability(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardAuto})
	e.SetWorkspace(dir)
	docEmail := coreEmail("qazx", "plmk")
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			input, _ := json.Marshal(map[string]string{"path": "out.txt", "content": "example " + docEmail})
			return &llm.Response{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "write", Input: input}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture, Redaction: e,
	}, "write note"); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	second, _ := json.Marshal(capture.reqs[1].Messages)
	if !strings.Contains(string(second), "warning: redaction surrogate(s) not found in the vault") {
		t.Fatalf("second request lacks low-probability warning: %s", second)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "out.txt")); err != nil || string(got) != "example "+docEmail {
		t.Fatalf("low-probability write not executed: %q err=%v", got, err)
	}
}

func Test_SurrogateGuardAutoAllowsExactGivenLiteral(t *testing.T) {
	dir := t.TempDir()
	e := redact.New(redact.Options{Enabled: true, Policy: redact.PolicyMask, SurrogateGuard: redact.SurrogateGuardAuto})
	e.SetWorkspace(dir)
	path := coreSurPath("redacted-", "1-", "a9c4", "/note.txt")
	if err := os.MkdirAll(filepath.Join(dir, "redacted-1-a9c4"), 0o755); err != nil {
		t.Fatal(err)
	}
	var capture captureClient
	capture.next = func(n int, req llm.Request) *llm.Response {
		if n == 1 {
			input, _ := json.Marshal(map[string]string{"path": path, "content": "ok"})
			return &llm.Response{Content: []llm.ContentBlock{{Type: "tool_use", ID: "c1", Name: "write", Input: input}}}
		}
		return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}
	}
	if _, err := Run(context.Background(), Options{
		WorkDir: dir, Model: "m1", Mode: PermissionFullAccess, Client: &capture, Redaction: e,
	}, "write "+path); err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(capture.reqs) != 2 {
		t.Fatalf("requests = %d, want 2", len(capture.reqs))
	}
	second, _ := json.Marshal(capture.reqs[1].Messages)
	if strings.Contains(string(second), "redaction surrogate") {
		t.Fatalf("exact given literal was guarded: %s", second)
	}
	if got, err := os.ReadFile(filepath.Join(dir, "redacted-1-a9c4", "note.txt")); err != nil || string(got) != "ok" {
		t.Fatalf("given literal write not executed: %q err=%v", got, err)
	}
}

func Test_MarkIssuedRequestRolesAndKnownSubstitutions(t *testing.T) {
	e := redact.NewDefault()
	userPath := coreSurPath("/redacted-", "1-", "1111", "/redacted-", "2-", "2222", ".log")
	assistantPath := coreSurPath("/redacted-", "1-", "3333", "/redacted-", "2-", "4444", ".log")
	masked := e.Mask("mail " + coreEmail("unkum", "mpijonv"))
	email := strings.TrimSpace(strings.TrimPrefix(masked, "mail "))
	input, _ := json.Marshal(map[string]string{"command": "printf %s " + email})
	req := llm.Request{
		System: "system note",
		Tools:  []llm.Tool{{Description: "tool description"}},
		Messages: []llm.Message{
			{Role: "user", Content: "see " + userPath},
			{Role: "assistant", Content: []llm.ContentBlock{
				{Type: "thinking", Thinking: "maybe " + assistantPath},
				{Type: "tool_use", Name: "bash", Input: input},
			}},
		},
	}
	markIssuedRequest(e, req)
	if got := e.UnresolvedSurrogates(userPath); len(got) != 0 {
		t.Fatalf("user-provided path reported: %v", got)
	}
	if got := e.UnresolvedSurrogates(assistantPath); len(got) != 1 {
		t.Fatalf("assistant literal not reported: %v", got)
	}
	if got := e.SurrogateInventionProbability(assistantPath); got == 0 {
		t.Fatalf("assistant literal treated as issued: probability 0")
	}
	if got := e.SurrogateInventionProbability(userPath); got != 0 {
		t.Fatalf("user-provided path probability = %d%%, want 0", got)
	}
	if got := e.SurrogateSimilarity(email); got != 100 {
		t.Fatalf("known assistant substitution similarity = %d%%, want 100%%", got)
	}
}

func Test_SurrogateGuardFindingsDecodesJSONStringValues(t *testing.T) {
	e := redact.NewDefault()
	path := coreSurPath("/redacted-", "1-", "a1b2", "/redacted-", "2-", "c3d4", ".log")
	raw, err := json.Marshal(map[string]string{"new": "run `" + path + "`\n```\nnext line"})
	if err != nil {
		t.Fatal(err)
	}
	findings := surrogateGuardFindings(e, "edit", raw)
	if len(findings) != 1 {
		t.Fatalf("findings = %+v, want 1", findings)
	}
	if findings[0].Value != path {
		t.Fatalf("finding value = %q, want %q", findings[0].Value, path)
	}
	if strings.ContainsAny(findings[0].Value, "\n`") {
		t.Fatalf("finding contains JSON/escape tail: %q", findings[0].Value)
	}
	if findings[0].Probability < redact.SurrogateInventionThreshold {
		t.Fatalf("path probability = %d%%, want >= %d%%", findings[0].Probability, redact.SurrogateInventionThreshold)
	}
	// Tool argument keys are not scanned as values.
	key := coreSurPath("/redacted-", "1-", "5555", "/redacted-", "2-", "6666", ".log")
	rawKey, _ := json.Marshal(map[string]string{key: "ok"})
	if got := surrogateGuardFindings(e, "edit", rawKey); len(got) != 0 {
		t.Fatalf("JSON key treated as value: %+v", got)
	}
}

// EOF: "surrogate_guard_auto_test.go"
