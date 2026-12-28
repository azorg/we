// File: "attachments_test.go"

package tui

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/azorg/we/internal/config"
	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/pkg/redact"
)

func TestExpandAtMentions(t *testing.T) {
	ws := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	if err := os.WriteFile(filepath.Join(ws, "note.txt"), []byte("NOTE-BODY"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "my file.txt"), []byte("SPACE-BODY"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(ws, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "home.txt"), []byte("HOME-BODY"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "pic.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}

	out, atts, err := expandAtMentions("see @note.txt and @\"my file.txt\" plus @~/home.txt", ws)
	if err != nil {
		t.Fatalf("expandAtMentions: %v", err)
	}
	if len(atts) != 0 {
		t.Errorf("text mentions attachments = %+v", atts)
	}
	for _, want := range []string{"NOTE-BODY", "SPACE-BODY", "HOME-BODY", "--- file: note.txt ---", `--- file: my file.txt ---`} {
		if !strings.Contains(out, want) {
			t.Errorf("expanded prompt missing %q:\n%s", want, out)
		}
	}
	// Email-like @ is not a token boundary and stays literal.
	email := "contact a@b.com about @note.txt"
	out, _, err = expandAtMentions(email, ws)
	if err != nil || !strings.Contains(out, "a@b.com") || !strings.Contains(out, "NOTE-BODY") {
		t.Errorf("email expansion = %q err=%v", out, err)
	}
	if _, _, err := expandAtMentions("see @missing.txt", ws); err == nil || !strings.Contains(err.Error(), "file not found") {
		t.Errorf("missing file err = %v", err)
	}
	out, atts, err = expandAtMentions("see @pic.png", ws)
	if err != nil {
		t.Fatalf("image mention err = %v", err)
	}
	if !strings.Contains(out, "@pic.png") {
		t.Errorf("image mention prompt = %q, want visible @pic.png label", out)
	}
	if len(atts) != 1 || atts[0].Type != "image" || atts[0].MediaType != "image/png" || atts[0].Data != "UE5HREFUQQ==" {
		t.Errorf("image attachments = %+v", atts)
	}
	out, _, err = expandAtMentions("dir @sub here", ws)
	if err != nil || !strings.Contains(out, "@sub") {
		t.Errorf("directory mention = %q err=%v", out, err)
	}
}

func TestLineModeAtExpansionAndMissingError(t *testing.T) {
	ws := t.TempDir()
	agentDir := t.TempDir()
	t.Setenv("WE_AGENT_DIR", agentDir)
	if err := os.WriteFile(filepath.Join(ws, "note.txt"), []byte("LINE-NOTE-BODY"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(ws, "pic.png"), []byte("PNGDATA"), 0o644); err != nil {
		t.Fatal(err)
	}
	var got []string
	var gotAtts [][]llm.ContentBlock
	executor := func(_ context.Context, prompt string, attachments []llm.ContentBlock, _ []llm.Message, _ core.PermissionMode, _ string, _ core.Approver, _ func(core.Event)) (core.Result, error) {
		got = append(got, prompt)
		gotAtts = append(gotAtts, attachments)
		return core.Result{Text: "ok"}, nil
	}
	input := "@note.txt explain this\n@pic.png describe\n@missing.txt oops\n/quit\n"
	var out bytes.Buffer
	err := New().Run(context.Background(), Options{
		Streams: Streams{Stdin: strings.NewReader(input), Stdout: &out, Stderr: &out},
		WorkDir: ws, Config: config.Default(), Redaction: redact.NewDefault(),
		ModelRef: "m", Mode: core.PermissionChat, Executor: executor, SkipSetupWizard: true,
	})
	if err != nil {
		t.Fatalf("Run: %v", err)
	}
	if len(got) != 2 || !strings.Contains(got[0], "LINE-NOTE-BODY") || !strings.Contains(got[0], "explain this") {
		t.Fatalf("executor prompts = %q", got)
	}
	if len(gotAtts) != 2 || len(gotAtts[0]) != 0 {
		t.Fatalf("first attachments = %+v", gotAtts)
	}
	if !strings.Contains(got[1], "@pic.png") || len(gotAtts[1]) != 1 || gotAtts[1][0].Type != "image" || gotAtts[1][0].Data != "UE5HREFUQQ==" {
		t.Fatalf("image prompt/attachments = %q / %+v", got[1], gotAtts[1])
	}
	text := out.String()
	if !strings.Contains(text, "You:"+string('\n')+"@note.txt explain this") || strings.Contains(text, "> @note.txt explain this") {
		t.Errorf("transcript should show original mention:\n%s", text)
	}
	if !strings.Contains(text, "@missing.txt: file not found") {
		t.Errorf("missing @ error not shown:\n%s", text)
	}
}

func TestLineModeCompleteLine(t *testing.T) {
	ws := t.TempDir()
	if err := os.WriteFile(filepath.Join(ws, "alpha.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: ws}, cfg: config.Default()}
	line, cursor, ok := s.completeLine("/thi", 4)
	if !ok || line != "/thinking" || cursor != len([]rune("/thinking")) {
		t.Fatalf("completeLine /thi = %q cursor=%d ok=%v", line, cursor, ok)
	}
	// Repeated TAB cycles through all matches and wraps without spaces.
	line, cursor, ok = s.completeLine("/thi", 4)
	if !ok || !strings.HasPrefix(line, "/") {
		t.Fatalf("completeLine reset = %q cursor=%d ok=%v", line, cursor, ok)
	}
	line, cursor, ok = s.completeLine("@al", 3)
	if !ok || line != "@alpha.txt" || cursor != len([]rune("@alpha.txt")) {
		t.Fatalf("completeLine @al = %q cursor=%d ok=%v", line, cursor, ok)
	}
	if _, _, ok := s.completeLine("hello", 5); ok {
		t.Fatalf("completeLine plain text unexpectedly completed")
	}
}

func TestAtCompletionBoundaryFuzzyQuotedAndTilde(t *testing.T) {
	ws := t.TempDir()
	home := t.TempDir()
	t.Setenv("HOME", home)
	for _, name := range []string{"alpha.txt", "my file.txt"} {
		if err := os.WriteFile(filepath.Join(ws, name), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	if err := os.MkdirAll(filepath.Join(ws, "sub"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(home, "home.txt"), []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	s := &session{opts: Options{WorkDir: ws}}
	set := func(text string) []completionItem {
		s.editBuffer = []rune(text)
		s.cursor = len(s.editBuffer)
		s.completionKey = ""
		s.completionDismissed = false
		s.completionIdx = 0
		return s.computeCompletions()
	}
	if items := set("(@al"); len(items) == 0 || items[0].Value != "@alpha.txt" {
		t.Errorf("boundary (@al = %+v", items)
	}
	s.editBuffer = []rune("(@al")
	s.cursor = 4
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if string(s.editBuffer) != "(@alpha.txt" {
		t.Errorf("boundary tab completion lost wrapper: %q", string(s.editBuffer))
	}
	if items := set("a@b"); len(items) != 0 {
		t.Errorf("email a@b should not complete: %+v", items)
	}
	if items := set("@at"); len(items) == 0 || items[0].Value != "@alpha.txt" {
		t.Errorf("fuzzy @at = %+v", items)
	}
	if items := set(`@"my f`); len(items) == 0 || items[0].Value != `@"my file.txt"` {
		t.Errorf("quoted completion = %+v", items)
	}
	if items := set("@~/"); len(items) == 0 || items[0].Value != "@~/home.txt" {
		t.Errorf("tilde completion = %+v", items)
	}
	if items := set("@su"); len(items) == 0 || items[0].Value != "@sub/" {
		t.Errorf("dir completion = %+v", items)
	}
	s.editBuffer = []rune("@su")
	s.cursor = 3
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
	s.handleKeyName(context.Background(), "tab", 0, nil)
	if string(s.editBuffer) != "@sub/" {
		t.Errorf("dir tab accept should not add space: %q", string(s.editBuffer))
	}

	// PageUp/PageDown move selection by 5 in the @ completion list.
	for i := 0; i < 12; i++ {
		if err := os.WriteFile(filepath.Join(ws, "f"+string(rune('a'+i))+".txt"), []byte("x"), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	s.editBuffer = []rune("@")
	s.cursor = 1
	s.completionKey = ""
	s.completionDismissed = false
	s.completionIdx = 0
	s.handleKeyName(context.Background(), "pagedown", 0, nil)
	if s.completionIdx != 5 {
		t.Errorf("PageDown completionIdx = %d, want 5", s.completionIdx)
	}
	s.handleKeyName(context.Background(), "pageup", 0, nil)
	if s.completionIdx != 0 {
		t.Errorf("PageUp completionIdx = %d, want 0", s.completionIdx)
	}
}

// EOF: "attachments_test.go"
