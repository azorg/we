// File: "store_boundary_test.go"

package session

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"

	"github.com/azorg/we/internal/llm"
)

func TestFileStoreForkRenameDelete(t *testing.T) {
	ctx := context.Background()
	store := NewFileStore(t.TempDir())
	source := &Session{
		Header: Header{ID: "source", Name: "Original", Cwd: t.TempDir(), Model: "example"},
		Messages: []llm.Message{
			{Role: "user", Content: "question"},
			{Role: "assistant", Content: "answer"},
		},
	}
	if err := store.Save(ctx, source); err != nil {
		t.Fatal(err)
	}
	fork, err := store.Fork(ctx, source.Header.ID, "  Copy  ")
	if err != nil || fork == nil {
		t.Fatalf("Fork = %+v, %v", fork, err)
	}
	if fork.Header.ID == "" || fork.Header.ID == source.Header.ID || fork.Header.Name != "Copy" ||
		fork.Header.Cwd != source.Header.Cwd || fork.Header.Model != source.Header.Model ||
		!reflect.DeepEqual(fork.Messages, source.Messages) {
		t.Fatalf("unexpected fork: %+v", fork)
	}

	renamed, err := store.Rename(ctx, fork.Header.ID, "  Renamed  ")
	if err != nil || renamed == nil {
		t.Fatalf("Rename = %+v, %v", renamed, err)
	}
	if renamed.Header.ID != fork.Header.ID || renamed.Header.Name != "Renamed" ||
		renamed.Header.Created != fork.Header.Created || !reflect.DeepEqual(renamed.Messages, source.Messages) {
		t.Fatalf("unexpected renamed fork: %+v", renamed)
	}
	loaded, err := store.Load(ctx, fork.Header.ID)
	if err != nil || !reflect.DeepEqual(loaded, renamed) {
		t.Fatalf("Load after Rename = %+v, %v; want %+v", loaded, err, renamed)
	}

	if err := store.Delete(ctx, " \t"); err == nil || !strings.Contains(err.Error(), "id is required") {
		t.Errorf("Delete(blank) error = %v; want required ID error", err)
	}
	if err := store.Delete(ctx, fork.Header.ID); err != nil {
		t.Fatal(err)
	}
	if err := store.Delete(ctx, fork.Header.ID); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Delete twice error = %v; want not exist", err)
	}
	if got, err := store.Rename(ctx, fork.Header.ID, "Missing"); got != nil || !errors.Is(err, os.ErrNotExist) {
		t.Errorf("Rename after Delete = %+v, %v; want nil and not exist", got, err)
	}
	if got, err := store.Load(ctx, source.Header.ID); err != nil || !reflect.DeepEqual(got, source) {
		t.Errorf("source after fork deletion = %+v, %v; want %+v", got, err, source)
	}
}

func TestFileStoreLoadRejectsMalformedJSONL(t *testing.T) {
	const header = "{\"type\":\"header\",\"id\":\"record\"}\n"
	ctx := context.Background()
	store := NewFileStore(t.TempDir())
	for _, tc := range []struct {
		name string
		data string
		want string
	}{
		{name: "blank file", data: " \n\t\n", want: "empty session file"},
		{name: "broken header JSON", data: "{\n", want: "decode header"},
		{name: "wrong header type", data: `{"type":"custom"}`, want: "invalid header"},
		{name: "broken entry JSON", data: header + "{\n", want: "decode entry"},
		{name: "invalid custom payload", data: header + `{"type":"custom","index":"one"}`, want: "decode custom entry"},
		{name: "blank custom type", data: header + `{"type":"custom","customType":" "}`, want: "missing custom-type"},
		{name: "invalid message role", data: header + `{"role":42,"content":"hello"}`, want: "decode message"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(t.TempDir(), "record.jsonl")
			if err := os.WriteFile(path, []byte(tc.data), 0o600); err != nil {
				t.Fatal(err)
			}
			if got, err := store.Load(ctx, path); got != nil || err == nil || !strings.Contains(err.Error(), tc.want) {
				t.Errorf("Load = %+v, %v; want nil and error containing %q", got, err, tc.want)
			}
		})
	}
}

// EOF: "store_boundary_test.go"
