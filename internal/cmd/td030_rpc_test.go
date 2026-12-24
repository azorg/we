// File: "td030_rpc_test.go"

package cmd

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/session"
	"github.com/azorg/we/internal/tools"
)

type rpcFixtureClient func(context.Context, llm.Request) (*llm.Response, error)

func (f rpcFixtureClient) Messages(ctx context.Context, req llm.Request) (*llm.Response, error) {
	return f(ctx, req)
}

type rpcTestResponse struct {
	OK     bool                            `json:"ok"`
	Error  *struct{ Code, Message string } `json:"error"`
	Result map[string]any                  `json:"result"`
}

func readRPCResponses(t *testing.T, raw string) map[string]rpcTestResponse {
	t.Helper()
	responses := map[string]rpcTestResponse{}
	sc := bufio.NewScanner(strings.NewReader(raw))
	for sc.Scan() {
		var row struct {
			Type string
			ID   json.RawMessage
			rpcTestResponse
		}
		if err := json.Unmarshal(sc.Bytes(), &row); err != nil {
			t.Fatalf("JSONL entry %q: %v", sc.Bytes(), err)
		}
		if row.Type == "response" {
			key := string(row.ID)
			if _, ok := responses[key]; ok {
				t.Fatalf("duplicate response for %s", key)
			}
			responses[key] = row.rpcTestResponse
		}
	}
	if err := sc.Err(); err != nil {
		t.Fatal(err)
	}
	return responses
}

func TestRPCRejectsMalformedRequestsAndStopsAtShutdown(t *testing.T) {
	var out, stderr bytes.Buffer
	input := ` 
{
{"id":1,"method":"prompt","params":true}
{"id":2,"method":"prompt","params":{"text":" "}}
{"id":3,"command":"absent"}
{"id":4,"command":"abort"}
{"id":5,"method":"shutdown"}
{"id":6,"method":"initialize"}
`
	s := rpcSession{ctx: t.Context(), streams: IO{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &stderr}}
	if code := s.run(); code != 0 || stderr.Len() != 0 {
		t.Fatalf("RPC = %d, %q", code, stderr.String())
	}
	responses := readRPCResponses(t, out.String())
	if len(responses) != 6 {
		t.Fatalf("responses = %s", out.String())
	}
	for _, tc := range []struct{ id, code, message string }{
		{"null", "bad_request", "invalid JSON: unexpected end of JSON input"},
		{"1", "bad_request", "invalid params: json: cannot unmarshal bool into Go value of type struct { Prompt string \"json:\\\"prompt\\\"\"; Text string \"json:\\\"text\\\"\" }"},
		{"2", "invalid_params", "prompt is required"},
		{"3", "unknown_method", "unknown method: absent"},
	} {
		r := responses[tc.id]
		if r.OK || r.Result != nil || r.Error == nil || r.Error.Code != tc.code || r.Error.Message != tc.message {
			t.Fatalf("response %s = %+v (output %s)", tc.id, r, out.String())
		}
	}
	for id, want := range map[string]map[string]any{"4": {"aborted": false}, "5": {"shutdown": true}} {
		r := responses[id]
		if !r.OK || r.Error != nil || !reflect.DeepEqual(r.Result, want) {
			t.Fatalf("response %s = %+v", id, r)
		}
	}
}

func TestRPCFailedPromptPersistsPartialSession(t *testing.T) {
	work := t.TempDir()
	store := session.NewFileStore(t.TempDir())
	var out, stderr bytes.Buffer
	client := rpcFixtureClient(func(_ context.Context, req llm.Request) (*llm.Response, error) {
		if req.Model != "m" || len(req.Messages) != 1 || !reflect.DeepEqual(req.Messages[0], llm.Message{Role: "user", Content: "Enter a notebook title"}) {
			t.Errorf("provider request = %#v", req)
		}
		return nil, errors.New("model not available")
	})
	s := rpcSession{
		ctx: t.Context(), streams: IO{Stdin: strings.NewReader(`{"id":"note","method":"prompt","params":{"text":"Enter a notebook title"}}` + "\n"), Stdout: &out, Stderr: &stderr},
		model: "m", modelRef: "local/m", provider: "local", workDir: work, mode: core.PermissionChat, client: client, registry: tools.NewRegistry(), noContext: true,
		sess: &session.Session{Header: session.Header{ID: "partial"}}, store: store,
	}
	if code := s.run(); code != 0 || stderr.Len() != 0 {
		t.Fatalf("RPC = %d, %q", code, stderr.String())
	}
	responses := readRPCResponses(t, out.String())
	r := responses[`"note"`]
	if len(responses) != 1 || r.OK || r.Result != nil || r.Error == nil || r.Error.Code != "prompt_failed" || r.Error.Message != "model not available" {
		t.Fatalf("RPC output: %s", out.String())
	}
	saved, err := store.Load(t.Context(), "partial")
	if err != nil || saved.Header.Model != "local/m" || saved.Header.Cwd != work || !reflect.DeepEqual(saved.Messages, []llm.Message{{Role: "user", Content: "Enter a notebook title"}}) || len(saved.Custom) != 1 || saved.Custom[0].CustomType != "run-outcome" {
		t.Fatalf("partial session = %#v, %v", saved, err)
	}
	var outcome struct{ Reason, Error string }
	if err := json.Unmarshal(saved.Custom[0].Data, &outcome); err != nil || outcome.Reason != "error" || outcome.Error != "model not available" {
		t.Fatalf("partial outcome = %+v, %v", outcome, err)
	}
	if _, err := os.Stat(filepath.Join(store.Dir, "partial.jsonl.tmp")); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("partial save left a temporary file: %v", err)
	}
}

// EOF: "td030_rpc_test.go"
