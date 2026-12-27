// File: "store_test.go"

package session

import (
	"context"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/llm"
)

func TestFileStore_SaveLoadLatest(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx := context.Background()
	s1 := &Session{
		Header:   Header{Cwd: "/a", Model: "m1"},
		Messages: []llm.Message{{Role: "user", Content: "hi"}, {Role: "assistant", Content: "hello"}},
	}
	if err := store.Save(ctx, s1); err != nil {
		t.Fatalf("save: %v", err)
	}
	if s1.Header.ID == "" {
		t.Fatal("save did not assign ID")
	}
	loaded, err := store.Load(ctx, s1.Header.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.Header.Cwd != "/a" || len(loaded.Messages) != 2 || loaded.Messages[1].Content != "hello" {
		t.Errorf("loaded = %+v", loaded)
	}
	time.Sleep(time.Millisecond)
	s2 := &Session{Header: Header{Cwd: "/a", Model: "m2"}}
	if err := store.Save(ctx, s2); err != nil {
		t.Fatalf("save2: %v", err)
	}
	latest, err := store.Latest(ctx, "/a")
	if err != nil || latest.Header.ID != s2.Header.ID {
		t.Errorf("latest = %+v err=%v, want %s", latest, err, s2.Header.ID)
	}
	infos, err := store.List(ctx)
	if err != nil || len(infos) != 2 {
		t.Errorf("list = %+v err=%v", infos, err)
	}
}

func TestFileStore_SaveLoadImageMessage(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx := context.Background()
	sess := &Session{
		Header: Header{Cwd: "/a", Model: "m1"},
		Messages: []llm.Message{{
			Role: "user",
			Content: []llm.ContentBlock{
				{Type: "text", Text: "see image"},
				{Type: "image", MediaType: "image/png", Data: "UE5HREFUQQ=="},
			},
		}},
	}
	if err := store.Save(ctx, sess); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.Load(ctx, sess.Header.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	blocks, ok := loaded.Messages[0].Content.([]llm.ContentBlock)
	if !ok || len(blocks) != 2 || blocks[1].Type != "image" || blocks[1].MediaType != "image/png" || blocks[1].Data != "UE5HREFUQQ==" {
		t.Errorf("loaded image blocks = %#v", loaded.Messages[0].Content)
	}
}

func TestFileStore_ForkPrefix(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx := context.Background()
	sess := &Session{
		Header: Header{Cwd: "/a", Model: "m1"},
		Messages: []llm.Message{
			{Role: "user", Content: "one"},
			{Role: "assistant", Content: "two"},
			{Role: "user", Content: "three"},
			{Role: "assistant", Content: "four"},
		},
	}
	if err := store.Save(ctx, sess); err != nil {
		t.Fatal(err)
	}
	fork, err := store.ForkPrefix(ctx, sess.Header.ID, "prefix fork", 2)
	if err != nil {
		t.Fatal(err)
	}
	if fork.Header.ID == sess.Header.ID || fork.Header.Name != "prefix fork" || len(fork.Messages) != 2 {
		t.Errorf("fork = %+v", fork)
	}
	loaded, err := store.Load(ctx, fork.Header.ID)
	if err != nil || len(loaded.Messages) != 2 {
		t.Errorf("loaded fork = %+v err=%v", loaded, err)
	}
	full, err := store.ForkPrefix(ctx, sess.Header.ID, "", 0)
	if err != nil || len(full.Messages) != 4 {
		t.Errorf("full fork = %+v err=%v", full, err)
	}
}

func TestFileStore_EmptyDir(t *testing.T) {
	store := NewFileStore(t.TempDir())
	infos, err := store.List(context.Background())
	if err != nil || len(infos) != 0 {
		t.Errorf("empty list = %+v err=%v", infos, err)
	}
	if _, err := store.Latest(context.Background(), "/none"); !os.IsNotExist(err) {
		t.Errorf("latest error = %v, want not exist", err)
	}
}

// EOF: "store_test.go"

func TestFileStore_CustomEntriesWebToolsState(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx := context.Background()
	sess := &Session{
		Header:   Header{Cwd: "/a", Model: "m1"},
		Messages: []llm.Message{{Role: "user", Content: "hi"}},
	}
	if sess.WebToolsEnabled() {
		t.Fatal("new session must have web tools disabled by default")
	}
	if err := sess.SetWebToolsEnabled(true); err != nil {
		t.Fatalf("set web state: %v", err)
	}
	if err := store.Save(ctx, sess); err != nil {
		t.Fatalf("save: %v", err)
	}
	loaded, err := store.Load(ctx, sess.Header.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if !loaded.WebToolsEnabled() || len(loaded.Custom) != 1 || loaded.Custom[0].Type != "custom" || loaded.Custom[0].CustomType != CustomWebToolsState {
		t.Fatalf("loaded custom state = %+v enabled=%v", loaded.Custom, loaded.WebToolsEnabled())
	}
	fork, err := store.ForkPrefix(ctx, sess.Header.ID, "fork", 1)
	if err != nil || !fork.WebToolsEnabled() {
		t.Fatalf("fork custom state = %+v err=%v", fork, err)
	}
	var buf strings.Builder
	if err := store.Export(ctx, sess.Header.ID, &buf); err != nil {
		t.Fatalf("export: %v", err)
	}
	if !strings.Contains(buf.String(), `"custom-type":"web-tools-state"`) {
		t.Errorf("export missing custom state: %s", buf.String())
	}
}

func TestSessionSearchFilterAndSort(t *testing.T) {
	store := NewFileStore(t.TempDir())
	ctx := context.Background()
	for _, sess := range []*Session{
		{Header: Header{ID: "one", Cwd: "/work/a", Name: "Alpha fix", Model: "m1"}, Messages: []llm.Message{{Role: "user", Content: "first"}}},
		{Header: Header{ID: "two", Cwd: "/work/b", Name: "Beta feature", Model: "m2"}, Messages: []llm.Message{{Role: "user", Content: "a"}, {Role: "assistant", Content: "b"}}},
		{Header: Header{ID: "three", Cwd: "/work/a", Model: "m3"}},
	} {
		if err := store.Save(ctx, sess); err != nil {
			t.Fatal(err)
		}
	}
	if got, err := store.Search(ctx, SearchOptions{NamedOnly: true}); err != nil || len(got) != 2 {
		t.Fatalf("named = %+v err=%v", got, err)
	}
	if got, err := store.Search(ctx, SearchOptions{Query: "re:^alp"}); err != nil || len(got) != 1 || got[0].ID != "one" {
		t.Fatalf("regexp = %+v err=%v", got, err)
	}
	if got, err := store.Search(ctx, SearchOptions{Query: `"FEATURE"`}); err != nil || len(got) != 1 || got[0].ID != "two" {
		t.Fatalf("phrase = %+v err=%v", got, err)
	}
	if _, err := store.Search(ctx, SearchOptions{Query: "re:["}); err == nil {
		t.Fatalf("invalid regexp accepted")
	}
	if got, err := store.Search(ctx, SearchOptions{CurrentOnly: true, CurrentCwd: "/work/a"}); err != nil || len(got) != 2 {
		t.Fatalf("current = %+v err=%v", got, err)
	}
	got, err := store.Search(ctx, SearchOptions{Sort: "messages"})
	if err != nil || len(got) != 3 || got[0].ID != "two" || got[0].Path == "" {
		t.Fatalf("messages sort = %+v err=%v", got, err)
	}
	if rev, err := store.Search(ctx, SearchOptions{Sort: "-messages"}); err != nil || len(rev) != 3 || rev[0].ID != "three" {
		t.Fatalf("reverse messages sort = %+v err=%v", rev, err)
	}
}
