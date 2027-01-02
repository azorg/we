// File: "idx_output_test.go"

package cmd

import (
	"context"
	"encoding/json"
	"fmt"
	"slices"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/azorg/we/internal/core"
	"github.com/azorg/we/internal/idxsvc"
	"github.com/azorg/we/internal/llm"
	"github.com/azorg/we/internal/tools"
	"github.com/azorg/we/pkg/redact"
)

const idxOutputMarker = "...[truncated]"

func callIdxOutput(t *testing.T, reg *tools.Registry, ws, input string, budget int) tools.Result {
	t.Helper()
	ctx := tools.WithLimits(t.Context(), tools.Limits{MaxOutputBytes: budget})
	got, err := reg.Execute(ctx, ws, "idx", json.RawMessage(input))
	if err != nil {
		t.Fatal(err)
	}
	return got
}

func wantIdxOutput(t *testing.T, got tools.Result, want string) {
	t.Helper()
	if got.IsError || got.Output != want || !utf8.ValidString(got.Output) {
		t.Errorf("got (%q, error=%t), want %q", got.Output, got.IsError, want)
	}
}

func TestIdxOutputWholeRecords(t *testing.T) {
	for _, tc := range []struct {
		id, suffix, source string
		line               int
	}{
		{"bash", ".sh", "Probe() { :; }\n", 1},
		{"c-family", ".c", "int Probe(void) { return 0; }\n", 1},
		{"csharp", ".cs", "class Probe {}\n", 1},
		{"docs", ".md", "# Probe\n", 1},
		{"go", ".go", "package probe\nfunc Probe() {}\n", 2},
		{"js-ts", ".js", "function Probe() {}\n", 1},
		{"kotlin", ".kt", "fun Probe() {}\n", 1},
		{"lua", ".lua", "function Probe() end\n", 1},
		{"python", ".py", "def Probe():\n    pass\n", 1},
		{"rust", ".rs", "fn Probe() {}\n", 1},
	} {
		t.Run(tc.id, func(t *testing.T) {
			home, ws := setupIndexCapTest(t)
			copyIdxFacadeExtension(t, home+"/ext", "index-"+tc.id)
			stem := "/é-probe-with-a-long-name"
			const left, right = "alpha-directory-with-a-long-name", "beta-directory-with-a-long-name"
			for _, dir := range []string{left, right} {
				indexLangWriteFile(t, ws, dir+stem+tc.suffix, tc.source)
			}
			reg, res := loadIndexToolRegistry(t, ws)
			if !slices.Equal(res.indexRegistry.IDs(), []string{tc.id}) {
				t.Fatal(res.indexRegistry.IDs())
			}
			first := fmt.Sprintf("%s%s%s:%d", left, stem, tc.suffix, tc.line)
			full := first + "\n" + right + first[len(left):]
			cut := first + "\n" + idxOutputMarker
			const two = `{"action":"refs","query":"Probe","limit":2}`
			const one = `{"action":"refs","query":"Probe","limit":1}`
			wantIdxOutput(t, callIdxOutput(t, reg, ws, two, len(full)), full)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, two, len(full)-1), cut)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, two, len(cut)), cut)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, two, len(cut)-1), idxOutputMarker)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, two, len(idxOutputMarker)+1+len(left)+2), idxOutputMarker)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, one, 0), cut)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, one, len(cut)-1), idxOutputMarker)
			wantIdxOutput(t, callIdxOutput(t, reg, ws, `{"action":"refs","query":"Absent"}`, 10), "no matches")

			outline := `{"action":"sym","query":"Probe"}`
			if tc.id == "docs" {
				outline = `{"action":"docs","query":"Probe"}`
			}
			inputs := []string{outline, `{"action":"search","query":"Probe"}`,
				fmt.Sprintf(`{"action":"file","path":%q}`, left+stem+tc.suffix)}
			if tc.id == "go" {
				inputs = append(inputs, `{"action":"map","filter":"probe"}`)
			}
			for _, input := range inputs {
				got := callIdxOutput(t, reg, ws, input, 0)
				if got.IsError || got.Output == "no matches" || got.Output == "" {
					t.Fatalf("%s: %+v", input, got)
				}
				line, _, _ := strings.Cut(got.Output, "\n")
				wantIdxOutput(t, callIdxOutput(t, reg, ws, input, len(line)-1), idxOutputMarker)
			}
		})
	}
}

func TestIdxOutputPartialPriority(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	for _, id := range []string{"go", "docs"} {
		copyIdxFacadeExtension(t, home+"/ext", "index-"+id)
	}
	indexLangWriteFile(t, ws, "a-long-fixture-name.md", "# Probe\n\nProbe\n")
	indexLangWriteFile(t, ws, "cut.md", docsPartialSource)
	indexLangWriteFile(t, ws, "b.go", "package probe\nfunc Probe() {}\n")
	indexLangWriteFile(t, ws, "broken.go", "package probe\nfunc broken() {\n")
	reg, _ := loadIndexToolRegistry(t, ws)
	for _, action := range []string{"refs", "search"} {
		for _, providers := range []string{"", "docs"} {
			t.Run(action+"/"+providers, func(t *testing.T) {
				footer := "\npartial: docs: partial\npartial: docs: record incomplete"
				if providers == "" {
					footer += "\npartial: go: partial\npartial: go: record incomplete"
				}
				input := fmt.Sprintf(`{"action":%q,"query":"Probe","provider":%q,"limit":20}`, action, providers)
				full := callIdxOutput(t, reg, ws, input, 0)
				if full.IsError || !strings.HasSuffix(full.Output, footer) || strings.Contains(full.Output, idxOutputMarker) {
					t.Fatalf("full: %+v", full)
				}
				wantIdxOutput(t, callIdxOutput(t, reg, ws, input, len(full.Output)), full.Output)
				wantIdxOutput(t, callIdxOutput(t, reg, ws, input, len(idxOutputMarker+footer)), idxOutputMarker+footer)
				first, _, _ := strings.Cut(full.Output, "\n")
				one := strings.Replace(input, `"limit":20`, `"limit":1`, 1)
				oneFull := callIdxOutput(t, reg, ws, one, 0)
				_, oneFooter, _ := strings.Cut(oneFull.Output, "\n"+idxOutputMarker)
				if !strings.Contains(oneFooter, "partial: docs: partial") || (providers == "" && !strings.Contains(oneFooter, "partial: go: partial")) {
					t.Fatalf("missing number-cut diagnostics: %+v", oneFull)
				}
				noRecords := idxOutputMarker + oneFooter
				want := first + "\n" + noRecords
				wantIdxOutput(t, callIdxOutput(t, reg, ws, one, len(want)), want)
				wantIdxOutput(t, callIdxOutput(t, reg, ws, one, len(want)-1), noRecords)
			})
		}
	}
	input := `{"action":"sym","query":"Probe"}`
	fail := callIdxOutput(t, reg, ws, input, 0)
	if !fail.IsError || !strings.Contains(fail.Output, "docs: partial") || !strings.Contains(fail.Output, "go: partial") {
		t.Fatalf("structural: %+v", fail)
	}
	const stats = `{"action":"stats"}`
	full := callIdxOutput(t, reg, ws, stats, 0)
	first, tail, _ := strings.Cut(full.Output, "\n")
	if !strings.Contains(tail, "docs: status=complete state=fresh") || !strings.Contains(tail, "go: status=complete state=fresh") {
		t.Fatalf("stats: %+v", full)
	}
	want := first + "\n" + idxOutputMarker
	wantIdxOutput(t, callIdxOutput(t, reg, ws, stats, len(want)), want)

	for _, tc := range []struct {
		stdin string
		args  []string
		want  []string
	}{
		{"", []string{"refs", "Probe", "--root", ws}, []string{"partial: docs: partial", "partial: go: partial"}},
		{"", []string{"refs", "Probe", "--root", ws, "--json"}, []string{`"status":"partial"`, `"message":"docs: partial; docs: record incomplete; go: partial; go: record incomplete"`}},
		{`{"jsonrpc":"2.0","id":1,"method":"tools/call","params":{"name":"refs","arguments":{"query":"Probe"}}}` + "\n",
			[]string{"mcp", "--root", ws}, []string{`"isError":false`, "partial: docs: partial", "partial: go: partial"}},
	} {
		code, text, stderr := runIdxFacade(t, tc.stdin, tc.args...)
		if code != 0 || stderr != "" {
			t.Fatalf("%v: %d %q %q", tc.args, code, text, stderr)
		}
		for _, want := range tc.want {
			if !strings.Contains(text, want) {
				t.Errorf("%v missing %q: %q", tc.args, want, text)
			}
		}
	}
}

type idxOutputProvider struct {
	id, message string
	records     []idxsvc.Record
}

func (p idxOutputProvider) Decl() idxsvc.Decl {
	return idxsvc.Decl{ID: p.id, Contract: idxsvc.ContractVersion,
		Languages: map[string][]string{p.id: {strings.ReplaceAll(p.id, "-", "")}}, Kinds: []string{"section"}, Actions: []string{"query"}}
}

func (p idxOutputProvider) Call(_ context.Context, _ string, _ map[string]any) (json.RawMessage, error) {
	return json.Marshal(map[string]any{"status": "partial", "message": p.message, "records": p.records})
}

// idxOutputClient supplies a tool call and captures the subsequent model request.

type idxOutputClient struct {
	requests []llm.Request
	input    string
}

func (c *idxOutputClient) Messages(_ context.Context, req llm.Request) (*llm.Response, error) {
	c.requests = append(c.requests, req)
	if len(c.requests) == 1 {
		return &llm.Response{Content: []llm.ContentBlock{{Type: "tool_use", ID: "idx-call", Name: "idx", Input: json.RawMessage(c.input)}}}, nil
	}
	return &llm.Response{Content: []llm.ContentBlock{{Type: "text", Text: "done"}}}, nil
}

func modelIdxOutput(t *testing.T, reg *tools.Registry, ws, input string, re *redact.Engine) llm.ContentBlock {
	t.Helper()
	return modelIdxOutputWithLimit(t, reg, ws, input, re, 0)
}

func modelIdxOutputWithLimit(t *testing.T, reg *tools.Registry, ws, input string, re *redact.Engine, limit int) llm.ContentBlock {
	t.Helper()
	client := &idxOutputClient{input: input}
	if _, err := core.Run(t.Context(), core.Options{WorkDir: ws, Model: "probe", Mode: core.PermissionFullAccess,
		Client: client, Registry: reg, Redaction: re, ToolLimits: tools.Limits{MaxOutputBytes: limit}}, "probe index"); err != nil {
		t.Fatal(err)
	}
	if len(client.requests) != 2 {
		t.Fatalf("requests=%d", len(client.requests))
	}
	for _, msg := range client.requests[1].Messages {
		blocks, _ := msg.Content.([]llm.ContentBlock)
		for _, b := range blocks {
			if b.Type == "tool_result" && b.ToolUseID == "idx-call" {
				return b
			}
		}
	}
	t.Fatal("model request did not contain the idx result")
	return llm.ContentBlock{}
}

func TestIdxOutputDefaultModelBoundary(t *testing.T) {
	home, ws := setupIndexCapTest(t)
	copyIdxFacadeExtension(t, home+"/ext", "index-docs")
	var rows []string
	for i := 0; i < 100; i++ {
		path := fmt.Sprintf("fixture/%03d-é%s.md", i, strings.Repeat("a", 170))
		indexLangWriteFile(t, ws, path, "# Probe\n")
		rows = append(rows, path+":1")
	}
	indexLangWriteFile(t, ws, "z-broken.md", docsPartialSource)
	reg, _ := loadIndexToolRegistry(t, ws)
	const budget = 16 * 1024
	const footer = idxOutputMarker + "\npartial: docs: partial\npartial: docs: record incomplete"
	n := (budget - len(footer)) / (len(rows[0]) + 1)
	want := strings.Join(rows[:n], "\n") + "\n" + footer
	for _, limit := range []int{100, 99} {
		input := fmt.Sprintf(`{"action":"refs","query":"Probe","limit":%d}`, limit)
		b := modelIdxOutput(t, reg, ws, input, nil)
		if b.IsError || b.Content != want {
			t.Errorf("limit=%d model bytes=%d, want exact %d bytes (%d whole rows and footer); valid UTF-8=%t, markers=%d, diagnostic=%t", limit,
				len(b.Content), len(want), n, utf8.ValidString(b.Content), strings.Count(b.Content, idxOutputMarker), strings.Contains(b.Content, "partial: docs: partial"))
		}
	}
}

func TestIdxOutputOverflowDiagnostics(t *testing.T) {
	const budget = 16 * 1024
	ws := t.TempDir()
	idx := idxsvc.NewRegistry(idxsvc.Options{})
	for i := range 6 {
		p := idxOutputProvider{id: fmt.Sprintf("fixture-%d", i), message: "password=synthetic-value " + strings.Repeat("é", 1990) + "\n" + idxOutputMarker,
			records: []idxsvc.Record{{Path: fmt.Sprintf("fixture/%d.md", i), Line: 1, Start: 1, Kind: "section"}}}
		if err := idx.Add(p); err != nil {
			t.Fatal(err)
		}
	}
	reg := tools.NewRegistry()
	registerIndexTool(reg, idx)
	for _, action := range []string{"refs", "search", "sym"} {
		t.Run(action, func(t *testing.T) {
			input := fmt.Sprintf(`{"action":%q,"query":"Probe"}`, action)
			b := modelIdxOutput(t, reg, ws, input, nil)
			if b.IsError != (action == "sym") || len(b.Content) > budget || !utf8.ValidString(b.Content) ||
				strings.Contains(b.Content, "synthetic-value") || !strings.Contains(b.Content, "multiple providers") ||
				!strings.Contains(b.Content, "details omitted") || strings.Count("\n"+b.Content+"\n", "\n"+idxOutputMarker+"\n") != 1 {
				t.Errorf("model bytes=%d error=%t valid UTF-8=%t markers=%d summary=%t", len(b.Content), b.IsError,
					utf8.ValidString(b.Content), strings.Count(b.Content, idxOutputMarker), strings.Contains(b.Content, "details omitted"))
			}
			for line := range strings.SplitSeq(b.Content, "\n") {
				if strings.Contains(line, "password=") && (!strings.Contains(line, "password=[redacted]") || !strings.HasSuffix(line, strings.Repeat("é", 1990)+`\n`+idxOutputMarker)) {
					t.Errorf("cut or unmasked diagnostic: bytes=%d", len(line))
				}
			}
		})
	}
}

func TestIdxOutputAfterOutboundRedaction(t *testing.T) {
	const budget = 16 * 1024
	ws := t.TempDir()
	idx := idxsvc.NewRegistry(idxsvc.Options{})
	p := idxOutputProvider{id: "fixture", message: "fixture is incomplete"}
	for i := range 100 {
		p.records = append(p.records, idxsvc.Record{Path: fmt.Sprintf("fixture/%03d-%s-markme.md", i, strings.Repeat("é", 85)),
			Line: 1, Kind: "section", Status: idxsvc.StatusComplete})
	}
	if err := idx.Add(p); err != nil {
		t.Fatal(err)
	}
	reg := tools.NewRegistry()
	registerIndexTool(reg, idx)
	re := redact.New(redact.Options{Enabled: true, Policy: redact.PolicySend, Style: redact.PlaceholderStyle,
		Tags: map[string]string{"markme": "CUSTOM"}})
	const input = `{"action":"refs","query":"Probe"}`
	b := modelIdxOutput(t, reg, ws, input, re)
	rows, _, _ := strings.Cut(b.Content, "\n"+idxOutputMarker)
	lines := strings.Split(rows, "\n")
	if b.IsError || len(b.Content) > budget || strings.Count(b.Content, idxOutputMarker) != 1 ||
		!strings.HasSuffix(b.Content, "\npartial: fixture: fixture is incomplete") || strings.Contains(b.Content, "markme") ||
		len(b.Content)+len(lines[0])+1 <= budget {
		t.Fatalf("invalid masked model output: bytes=%d rows=%d marker=%t diagnostic=%t", len(b.Content), len(lines),
			strings.Contains(b.Content, idxOutputMarker), strings.Contains(b.Content, "partial: fixture: fixture is incomplete"))
	}
	for i, line := range lines {
		if !strings.HasPrefix(line, fmt.Sprintf("fixture/%03d-%s-", i, strings.Repeat("é", 85))) || !strings.HasSuffix(line, ".md:1") {
			t.Errorf("invalid row %d: %q", i, line)
		}
	}
}

func TestIdxOutputRedactionStageBudgets(t *testing.T) {
	const budget = 16 * 1024
	const input = `{"action":"refs","query":"Probe"}`
	const shrinkingName = "long-redaction-fixture-name-that-shrinks-when-masked"
	ws := t.TempDir()
	for _, tc := range []struct {
		name, tag   string
		rows, limit int
	}{
		{"shrink already clipped", shrinkingName, 100, budget - 1024},
		{"grow already clipped", "Q", 100, budget},
		{"grow previously complete", "Q", 79, budget},
	} {
		t.Run(tc.name, func(t *testing.T) {
			idx := idxsvc.NewRegistry(idxsvc.Options{})
			p := idxOutputProvider{id: "docs", message: "docs fixture incomplete"}
			for i := range tc.rows {
				name := fmt.Sprintf("partial: notes-%03d-%s-%s.md", i, strings.Repeat("é", 87), tc.tag)
				p.records = append(p.records, idxsvc.Record{Path: name, Line: 1, Kind: "section", Status: idxsvc.StatusComplete})
			}
			for _, provider := range []idxOutputProvider{p, {id: "other-docs", message: "other fixture incomplete"}} {
				if err := idx.Add(provider); err != nil {
					t.Fatal(err)
				}
			}
			reg := tools.NewRegistry()
			registerIndexTool(reg, idx)
			const footer = "\npartial: docs: docs fixture incomplete\npartial: other-docs: other fixture incomplete"
			tool := callIdxOutput(t, reg, ws, input, tc.limit)
			data, ok := strings.CutSuffix(tool.Output, footer)
			if !ok || tool.IsError || len(tool.Output) > tc.limit {
				t.Fatalf("bad tool result: bytes=%d error=%t footer=%t", len(tool.Output), tool.IsError, ok)
			}
			data, cut := strings.CutSuffix(data, "\n"+idxOutputMarker)
			if cut != (tc.rows == 100) {
				t.Fatalf("tool cut=%t", cut)
			}
			re := redact.New(redact.Options{Enabled: true, Policy: redact.PolicySend, Style: redact.PlaceholderStyle,
				Tags: map[string]string{tc.tag: "CUSTOM"}})
			masked := re.MaskForProvider(tool.Output)
			b := modelIdxOutputWithLimit(t, reg, ws, input, re, tc.limit)
			want := masked
			if tc.tag == shrinkingName {
				if len(masked) >= len(tool.Output) {
					t.Fatal("fixture did not shrink")
				}
			} else {
				if len(masked) <= budget {
					t.Fatal("fixture did not exceed the outbound budget")
				}
				want = idxOutputMarker + footer
				var kept []string
				used := len(want)
				for row := range strings.SplitSeq(data, "\n") {
					line := re.MaskForProvider(row)
					if used+len(line)+1 > budget {
						break
					}
					kept = append(kept, line)
					used += len(line) + 1
				}
				want = strings.Join(kept, "\n") + "\n" + want
			}
			if b.IsError || b.Content != want {
				t.Errorf("model bytes=%d, want %d; error=%t; provider footer intact=%t", len(b.Content), len(want), b.IsError, strings.HasSuffix(b.Content, footer))
			}
		})
	}
}

func TestIdxOutputCoordinateDiagnosticsAfterMaskGrowth(t *testing.T) {
	const input = `{"action":"refs","query":"Probe"}`
	const budget = idxsvc.AgentOutputBytes
	for _, tc := range []struct {
		name  string
		count int
	}{
		{"single provider", 1},
		{"multiple providers", 2},
	} {
		t.Run(tc.name, func(t *testing.T) {
			ws := t.TempDir()
			idx := idxsvc.NewRegistry(idxsvc.Options{})
			p := idxOutputProvider{id: "docs", message: "missing notes.md:3"}
			var rows []string
			for i := range 77 {
				path := fmt.Sprintf("partial: docs: notes-%03d-%s-Q.md", i, strings.Repeat("é", 87))
				p.records = append(p.records, idxsvc.Record{Path: path, Line: 1, Kind: "section", Status: idxsvc.StatusComplete})
				rows = append(rows, path+":1")
			}
			providers := []idxOutputProvider{p, {id: "other-docs", message: "missing Q/notes.md:4-6"}}
			var rawFooter, footer string
			for _, provider := range providers[:tc.count] {
				if err := idx.Add(provider); err != nil {
					t.Fatal(err)
				}
				line := "\npartial: " + provider.id + ": " + provider.message
				rawFooter += line
				footer += line + "."
			}
			reg := tools.NewRegistry()
			registerIndexTool(reg, idx)
			data := strings.Join(rows, "\n")
			full := data + footer
			tool := callIdxOutput(t, reg, ws, input, len(full))
			if tool.IsError || tool.Output != full {
				t.Errorf("tool should fit all rows and the disambiguated footer: bytes=%d, want %d; error=%t", len(tool.Output), len(full), tool.IsError)
			}
			cut := callIdxOutput(t, reg, ws, input, len(full)-1)
			if want := strings.Join(rows[:len(rows)-1], "\n") + "\n" + idxOutputMarker + footer; cut.IsError || cut.Output != want {
				t.Errorf("tool one byte under should drop one row: bytes=%d, want %d; error=%t", len(cut.Output), len(want), cut.IsError)
			}
			facade, err := idx.Run(t.Context(), idxsvc.Request{Action: "refs", Query: "Probe"})
			if err != nil || facade.Text != data+rawFooter {
				t.Errorf("facade changed: bytes=%d, error=%v", len(facade.Text), err)
			}

			re := redact.New(redact.Options{Enabled: true, Policy: redact.PolicySend, Style: redact.PlaceholderStyle,
				Tags: map[string]string{"Q": "CUSTOM"}})
			if masked := re.MaskForProvider(tool.Output); len(tool.Output) > budget || len(masked) <= budget || strings.Contains(tool.Output, idxOutputMarker) {
				t.Fatalf("fixture must overflow only after masking: tool=%d masked=%d", len(tool.Output), len(masked))
			}
			want := idxOutputMarker + re.MaskForProvider(footer)
			var kept []string
			used := len(want)
			for _, row := range rows {
				line := re.MaskForProvider(row)
				if used+len(line)+1 > budget {
					break
				}
				kept = append(kept, line)
				used += len(line) + 1
			}
			want = strings.Join(kept, "\n") + "\n" + want
			b := modelIdxOutputWithLimit(t, reg, ws, input, re, len(full))
			if b.IsError || b.Content != want {
				t.Errorf("model should retain the masked diagnostic footer and whole data rows: bytes=%d, want %d; error=%t; footer intact=%t",
					len(b.Content), len(want), b.IsError, strings.HasSuffix(b.Content, re.MaskForProvider(footer)))
			}
		})
	}
}

func TestIdxOutputRedactionMasksStructuralError(t *testing.T) {
	const input = `{"action":"sym","query":"Probe"}`
	const value = "fixture@example.test"
	const budget = 16 * 1024
	ws := t.TempDir()
	// The longer messages fit at the tool stage but overflow after masking.
	for _, n := range []int{1, 193} {
		t.Run(fmt.Sprintf("%d contacts per provider", n), func(t *testing.T) {
			idx := idxsvc.NewRegistry(idxsvc.Options{})
			for i := range 4 {
				id := fmt.Sprintf("fixture-%d", i)
				if err := idx.Add(idxOutputProvider{id: id, message: "contact " + strings.Repeat(value+" ", n)}); err != nil {
					t.Fatal(err)
				}
			}
			reg := tools.NewRegistry()
			registerIndexTool(reg, idx)
			re := redact.New(redact.Options{Enabled: true, Policy: redact.PolicySend, Style: redact.PlaceholderStyle,
				Tags: map[string]string{value: "EMAIL"}})
			tool := callIdxOutput(t, reg, ws, input, 0)
			masked := re.MaskForProvider(tool.Output)
			b := modelIdxOutput(t, reg, ws, input, re)
			if !tool.IsError || !b.IsError || !strings.Contains(tool.Output, value) || strings.Contains(b.Content, value) || len(b.Content) > budget {
				t.Fatalf("structural error was not preserved and masked; tool error=%t, model error=%t, bytes=%d", tool.IsError, b.IsError, len(b.Content))
			}
			if n == 1 {
				if b.Content != masked {
					t.Fatal("masked error changed despite fitting the budget")
				}
			} else if len(masked) <= budget || strings.Count(b.Content, idxOutputMarker) != 1 ||
				!strings.HasSuffix(b.Content, "partial: multiple providers incomplete; details omitted") {
				t.Fatalf("overflowing masked error: masked=%d model=%d markers=%d summary=%t", len(masked), len(b.Content),
					strings.Count(b.Content, idxOutputMarker), strings.HasSuffix(b.Content, "partial: multiple providers incomplete; details omitted"))
			}
		})
	}
}

// EOF: "idx_output_test.go"
