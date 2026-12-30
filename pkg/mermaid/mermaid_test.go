// File: "mermaid_test.go"

package mermaid

import (
	"encoding/json"
	"os"
	"strconv"
	"strings"
	"testing"
)

// TestStringWidthCases checks grapheme cluster width handling.
func TestStringWidthCases(t *testing.T) {
	cases := []struct {
		in   string
		want int
	}{
		{"abc", 3},
		{"日本語", 6},
		{"👨‍👩‍👧", 2},
		{"🇺🇸", 2},
		{"e\u0301", 1},
		{"\u00ad", 0},
		{"x\ufe0f", 2},
		{"❤️", 2},
		{"１", 2},
		{"é", 1},
		{"e\u0301\u0302", 1},
		{"a\tb", 3},
		{"👩🏽", 2},
		{"🏳️‍🌈", 2},
		{"가", 2},
		{"가", 2},
	}
	for _, tc := range cases {
		if got := stringWidth(tc.in); got != tc.want {
			t.Errorf("stringWidth(%q) = %d, want %d", tc.in, got, tc.want)
		}
	}
}

// TestRenderBasics checks Render/DiagramKind for the core contract.
func TestRenderBasics(t *testing.T) {
	if _, ok := Render("", Options{}); ok {
		t.Error("empty source rendered")
	}
	if _, ok := Render("   \n\t\n", Options{}); ok {
		t.Error("blank source rendered")
	}
	if _, ok := Render("gantt\n  title X", Options{}); ok {
		t.Error("unsupported diagram rendered")
	}
	if kind, ok := DiagramKind("gantt\n  title X"); ok || kind != "" {
		t.Errorf("DiagramKind unsupported = %q/%v", kind, ok)
	}
	for src, want := range map[string]string{
		"graph TD\nA-->B":            "flowchart",
		"flowchart LR\nA-->B":        "flowchart",
		"sequenceDiagram\nA->>B: hi": "sequence",
		"classDiagram\nA --> B":      "class",
		"stateDiagram-v2\nA --> B":   "state",
		"erDiagram\nA ||--|| B : x":  "er",
		"pie\n\"A\": 1":              "pie",
		"mindmap\n  root":            "mindmap",
		"timeline\n  2000 : x":       "timeline",
		"gitGraph\n  commit":         "gitgraph",
	} {
		if kind, ok := DiagramKind(src); !ok || kind != want {
			t.Errorf("DiagramKind(%q) = %q/%v, want %q", src, kind, ok, want)
		}
	}
	art, ok := Render("graph LR\nA --> B", Options{})
	if !ok || art.Kind != "flowchart" || len(art.Plain) == 0 || art.Width <= 0 {
		t.Fatalf("Render = %+v ok=%v", art, ok)
	}
	// Width option rejects art wider than the available space.
	if _, ok := Render("graph LR\nA --> B", Options{Width: 5}); ok {
		t.Error("over-wide render accepted")
	}
	if _, ok := Render("graph LR\nA --> B", Options{Width: art.Width}); !ok {
		t.Error("fitting render rejected")
	}
	// Input bound.
	big := "graph TD\n" + strings.Repeat("A --> B\n", maxSourceBytes/8+1)
	if _, ok := Render(big, Options{}); ok {
		t.Error("oversized source rendered")
	}
}

// TestRenderReorientsHorizontalToVertical checks an over-wide horizontal
// graph-family diagram retries in a vertical layout before failing, while
// vertical diagrams and other families keep the width rejection.
func TestRenderReorientsHorizontalToVertical(t *testing.T) {
	lr := "graph LR\nA[First long node label] --> B[Second long node label]"
	art, ok := Render(lr, Options{Width: 30})
	if !ok {
		t.Fatal("over-wide LR diagram did not reorient")
	}
	joined := strings.Join(art.Plain, "\n")
	for _, want := range []string{"First long node label", "Second long node label", "▼"} {
		if !strings.Contains(joined, want) {
			t.Errorf("reoriented art missing %q:\n%s", want, joined)
		}
	}
	if strings.Contains(joined, "▶") {
		t.Errorf("reoriented art kept LR arrows:\n%s", joined)
	}
	if art.Width > 30 {
		t.Errorf("reoriented width = %d, want <= 30", art.Width)
	}
	if art.Kind != "flowchart" {
		t.Errorf("reoriented kind = %q", art.Kind)
	}

	// Still too wide after reorientation: fail closed to the source fallback.
	if _, ok := Render(lr, Options{Width: 10}); ok {
		t.Error("diagram over-wide even vertically was accepted")
	}

	// Already-vertical layouts never reorient.
	td := "graph TD\nA[First long node label] --> B[Second long node label]"
	if _, ok := Render(td, Options{Width: 10}); ok {
		t.Error("over-wide vertical diagram was accepted")
	}

	// State and class diagrams accept a horizontal direction and reorient too.
	for _, src := range []string{
		"stateDiagram-v2\ndirection LR\nA[First long state label] --> B[Second long state label]",
		"classDiagram\ndirection LR\nclass A[\"First long class label\"]\nclass B[\"Second long class label\"]\nA --> B",
	} {
		art, ok := Render(src, Options{Width: 30})
		if !ok {
			t.Fatalf("over-wide horizontal graph %q did not reorient", src)
		}
		if strings.Contains(strings.Join(art.Plain, "\n"), "▶") || art.Width > 30 {
			t.Errorf("reoriented %q has width %d or horizontal arrows:\n%s", src, art.Width, strings.Join(art.Plain, "\n"))
		}
	}
}

// TestRenderFrontmatterTitle checks title centering above the art.
func TestRenderFrontmatterTitle(t *testing.T) {
	art, ok := Render("---\ntitle: Hello\n---\ngraph TD\nA --> B", Options{})
	if !ok {
		t.Fatal("render failed")
	}
	if len(art.Plain) < 3 || !strings.Contains(art.Plain[0], "Hello") || art.Plain[1] != "" {
		t.Fatalf("title rows = %q", art.Plain[:minInt(3, len(art.Plain))])
	}
	if art.Width < stringWidth("Hello") {
		t.Errorf("width %d < title width", art.Width)
	}
}

// TestRenderWarnings checks best-effort parse warnings.
func TestRenderWarnings(t *testing.T) {
	art, ok := Render("graph TD\nA -->\nB\njunk ???\nC-->D", Options{})
	if !ok {
		t.Fatal("render failed")
	}
	if len(art.Warnings) < 2 {
		t.Errorf("warnings = %q", art.Warnings)
	}
	joined := strings.Join(art.Warnings, "\n")
	if !strings.Contains(joined, "dropped") {
		t.Errorf("missing drop warning: %q", art.Warnings)
	}
}

// TestRenderCaps checks size caps truncate with warnings and stay bounded.
func TestRenderCaps(t *testing.T) {
	var nodes strings.Builder
	nodes.WriteString("graph TD\n")
	for i := 0; i < MAX_NODES+5; i++ {
		nodes.WriteString("N" + strconv.Itoa(i) + "\n")
	}
	art, ok := Render(nodes.String(), Options{})
	if !ok {
		t.Fatal("node-cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "node cap") {
		t.Errorf("node cap warning missing: %q", art.Warnings)
	}
	if len(art.Plain) == 0 {
		t.Error("node-cap render emptied")
	}

	var groups strings.Builder
	groups.WriteString("flowchart TD\nA\n")
	for i := 0; i < MAX_GROUPS+4; i++ {
		idx := strconv.Itoa(i)
		groups.WriteString("subgraph g" + idx + "\nN" + idx + "\nend\n")
	}
	art, ok = Render(groups.String(), Options{})
	if !ok {
		t.Fatal("group-cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "subgraph cap") {
		t.Errorf("group cap warning missing: %q", art.Warnings)
	}

	var mm strings.Builder
	mm.WriteString("mindmap\n root\n")
	for i := 0; i < MAX_NODES+5; i++ {
		mm.WriteString("  n" + strconv.Itoa(i) + "\n")
	}
	art, ok = Render(mm.String(), Options{})
	if !ok {
		t.Fatal("mindmap cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "node cap") {
		t.Errorf("mindmap cap warning missing: %q", art.Warnings)
	}

	var tl strings.Builder
	tl.WriteString("timeline\n")
	for i := 0; i < MAX_EDGES+5; i++ {
		tl.WriteString(" 2000 : e\n")
	}
	art, ok = Render(tl.String(), Options{})
	if !ok {
		t.Fatal("timeline cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "event cap") {
		t.Errorf("timeline cap warning missing: %q", art.Warnings)
	}

	var sp strings.Builder
	sp.WriteString("sequenceDiagram\n")
	for i := 0; i < MAX_NODES+5; i++ {
		sp.WriteString("participant P" + strconv.Itoa(i) + "\n")
	}
	art, ok = Render(sp.String(), Options{})
	if !ok {
		t.Fatal("sequence participant cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "participant cap") {
		t.Errorf("sequence cap warning missing: %q", art.Warnings)
	}

	var gg strings.Builder
	gg.WriteString("gitGraph\n")
	for i := 0; i < MAX_EDGES+5; i++ {
		gg.WriteString("commit\n")
	}
	art, ok = Render(gg.String(), Options{})
	if !ok {
		t.Fatal("gitgraph cap render failed")
	}
	if !strings.Contains(strings.Join(art.Warnings, "|"), "commit cap") {
		t.Errorf("gitgraph cap warning missing: %q", art.Warnings)
	}

	// Class member cap elides with an ellipsis.
	var cm strings.Builder
	cm.WriteString("classDiagram\nclass A {\n")
	for i := 0; i < MAX_MEMBERS+4; i++ {
		cm.WriteString("  +m" + strconv.Itoa(i) + "\n")
	}
	cm.WriteString("}\n")
	art, ok = Render(cm.String(), Options{})
	if !ok {
		t.Fatal("class member render failed")
	}
	if !strings.Contains(strings.Join(art.Plain, "\n"), "…") {
		t.Errorf("class member elision missing:\n%s", strings.Join(art.Plain, "\n"))
	}
}

// TestSourceBoxBounds checks SourceBox wraps, frames and bounds huge input.
func TestSourceBoxBounds(t *testing.T) {
	box := SourceBox("graph TD\nA-->B", 20)
	if len(box.Plain) < 4 || !strings.Contains(box.Plain[0], "mermaid: graph") {
		t.Fatalf("source box = %q", box.Plain)
	}
	for _, line := range box.Plain {
		if strings.Contains(line, "\t") || strings.Contains(line, "\x1b") {
			t.Errorf("source box line has control bytes: %q", line)
		}
	}
	huge := strings.Repeat("x", maxSourceBytes+100)
	box = SourceBox(huge, 0)
	if box.Width <= 0 || len(box.Plain) == 0 {
		t.Errorf("huge source box empty: %+v", box)
	}
	if !strings.Contains(strings.Join(box.Plain, ""), "xxxx") {
		t.Error("huge source truncated away")
	}
}

// TestToAnsi checks theme coloring, class styles and OSC 8 links against
// lovely-mermaid toAnsi output (testdata/ansi.json, see testdata/ORACLE.md).
func TestToAnsi(t *testing.T) {
	data, err := os.ReadFile("testdata/ansi.json")
	if err != nil {
		t.Fatal(err)
	}
	var want struct {
		Flow  []string
		Class []string
	}
	if err := json.Unmarshal(data, &want); err != nil {
		t.Fatal(err)
	}
	art, ok := Render("flowchart TD\nA[Alpha]:::hot --> B\nclassDef hot fill:#f96,stroke:#333,color:#fff\nclick A \"https://example.com\"", Options{})
	if !ok {
		t.Fatal("render failed")
	}
	got := ToAnsi(art, DEFAULT_THEME)
	if strings.Join(got, "\n") != strings.Join(want.Flow, "\n") {
		t.Errorf("toAnsi mismatch\n--- got ---\n%q\n--- want ---\n%q", got, want.Flow)
	}
	art2, ok := Render("classDiagram\nclass A:::c\nclassDef c color:rgb(1,2,3),font-weight:bold\nA --> B", Options{})
	if !ok {
		t.Fatal("render class failed")
	}
	got2 := ToAnsi(art2, DEFAULT_THEME)
	if strings.Join(got2, "\n") != strings.Join(want.Class, "\n") {
		t.Errorf("class toAnsi mismatch\n--- got ---\n%q\n--- want ---\n%q", got2, want.Class)
	}
}

// TestClassStyleHelpers checks color normalization and class merging.
func TestClassStyleHelpers(t *testing.T) {
	if v, ok := normalizeColor("#abc"); !ok || v != "#aabbcc" {
		t.Errorf("normalizeColor(#abc) = %q/%v", v, ok)
	}
	if v, ok := normalizeColor("rgb(300, 16, 0)"); !ok || v != "#ff1000" {
		t.Errorf("normalizeColor(rgb) = %q/%v", v, ok)
	}
	if v, ok := normalizeColor("Rebec ca"); ok || v != "" {
		t.Errorf("normalizeColor(bad) = %q/%v", v, ok)
	}
	if v, ok := normalizeColor("rebeccapurple"); !ok || v != "#663399" {
		t.Errorf("normalizeColor(name) = %q/%v", v, ok)
	}
	if contrastOn("#eeeeee") != "#000000" || contrastOn("#111111") != "#ffffff" {
		t.Error("contrastOn wrong")
	}
	sty := resolveClassStyle([]string{"a", "b"}, map[string]map[string]string{
		"a": {"fill": "#000", "stroke": "#fff"},
		"b": {"color": "red", "font-weight": "bolder"},
	})
	if sty == nil || sty.Fill != "#000000" || sty.Stroke != "#ffffff" || sty.Color != "#ff0000" || !sty.Bold {
		t.Errorf("resolveClassStyle = %+v", sty)
	}
	if resolveClassStyle(nil, map[string]map[string]string{}) != nil {
		t.Error("nil classes styled")
	}
}

// FuzzRender checks Render never panics and stays bounded on arbitrary input.
func FuzzRender(f *testing.F) {
	seeds := []string{
		"graph TD\nA-->B", "sequenceDiagram\nA->>B: hi", "classDiagram\nA <|-- B",
		"stateDiagram\n[*] --> A", "erDiagram\nA ||--o{ B : x", "pie\n\"A\": 1",
		"mindmap\n root\n  child", "timeline\n 2000 : x", "gitGraph\n commit",
		"---\ntitle: T\n---\nflowchart LR\nsubgraph x\nA[🎉]:::c --> B\nend",
		"graph TD\nA -->|" + strings.Repeat("x", 100) + "| B",
	}
	for _, s := range seeds {
		f.Add(s)
	}
	f.Fuzz(func(t *testing.T, src string) {
		art, ok := Render(src, Options{})
		if !ok {
			return
		}
		if len(art.Plain) > maxOutputLines || art.Width < 0 {
			t.Fatalf("unbounded output: lines=%d width=%d", len(art.Plain), art.Width)
		}
		_ = ToAnsi(art, DEFAULT_THEME)
		_ = SourceBox(src, 40)
	})
}

// EOF: "mermaid_test.go"
