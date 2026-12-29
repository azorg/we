// File: "csharp_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func TestCSharpAnalyzerHoldout(t *testing.T) {
	script, err := idxlua.NewCSharp()
	if err != nil {
		t.Fatal(err)
	}
	// DisplayName comes from RS-0060; the other snippets are separately
	// hand-annotated regression inputs, not an independently reviewed sample.
	for _, tc := range []struct {
		name, source string
		partial      bool
		want         []analysisRow
	}{
		{"RS-0060 Display.cs", `// Top-level local function.
static string DisplayName(
    string? name, bool quoted)
{
    if (string.IsNullOrWhiteSpace(name))
    {
        return "(unknown)";
    }
    return quoted ? $"\"{name}\"" : name;
}
`, false, []analysisRow{{"func", "DisplayName", "", 2, 10}}},
		{"file scope, overloads and attributes", strings.ReplaceAll(`using System;
namespace App.Model;
[AttributeUsage(AttributeTargets.All)]
public class Reader<T> where T : class
{
    [Obsolete("[{}]")]
    public T Read<U>(U input) where U : class => default!;
    public T Read() { Helper(); return default!; }
    public string Name => "Reader";
    public interface IInner { void Check(); }
}`, "\n", "\r\n"), false, []analysisRow{
			{"namespace", "App.Model", "", 2, 11}, {"class", "Reader", "App.Model", 3, 11},
			{"method", "Read", "Reader", 6, 7}, {"method", "Read", "Reader", 8, 8},
			{"property", "Name", "Reader", 9, 9}, {"interface", "IInner", "Reader", 10, 10},
			{"method", "Check", "IInner", 10, 10},
		}},
		{"literal masks and initializer", `namespace Demo {
class Reader {
    string a = @"""}
       class Hidden { }";
    string b = $@"{Format("}")} class Fake {{ }}";
    string c = @$"{Format($"{1}")}";
    string d = """
       interface Ghost { }
       """;
    string e = $$"""
       {{Format("}")}} class Phantom { }
       """;
    char mark = '}';
    public object Value { get; init; } =
        new Box { Text = "class Nope {}" };
    // public void NotAMethod() {}
    void Found() { if (true) { Call(); } }
}
}`, false, []analysisRow{
			{"namespace", "Demo", "", 1, 19}, {"class", "Reader", "Demo", 2, 18},
			{"property", "Value", "Reader", 14, 15}, {"method", "Found", "Reader", 17, 17},
		}},
		{"skip executable statements", `throw new Exception("must not execute");
var f = Make(() => { classText(); });
Foo.Bar(1);
static int Found() => 42;
`, false, []analysisRow{{"func", "Found", "", 4, 4}}},
		{"partial body with confirmed prefix and member", `class Kept {}
class Cut {
    void Found() {}
    void Unfinished() {
`, true, []analysisRow{{"class", "Kept", "", 1, 1}, {"method", "Found", "Cut", 3, 3}}},
		{"partial comment", "class Kept {}\n/* interface Ghost {}", true, []analysisRow{{"class", "Kept", "", 1, 1}}},
		{"unknown conditional branches", "#nullable enable\nclass Kept {}\n#if FEATURE\nclass First {}\n#else\nclass Other {}\n#endif", true,
			[]analysisRow{{"class", "Kept", "", 2, 2}}},
		{"BOM and escaped identifiers", "\uFEFFclass Café { string \u0040class => \"ok\"; }", false, []analysisRow{
			{"class", "Café", "", 1, 1}, {"property", "class", "Café", 1, 1},
		}},
		{"partial raw literal", "class Kept {}\nvar x = \"\"\"\nclass Ghost {}", true, []analysisRow{{"class", "Kept", "", 1, 1}}},
		{"partial initializer", "class C {\nint Value { get; } =", true, nil},
		{"empty accessor initializer", "class C { int Kept() => 1; int Lost { get; } = ; }", true,
			[]analysisRow{{"method", "Kept", "C", 1, 1}}},
		{"empty expression body", "class C { int Kept() => 1; int Lost => ; }", true,
			[]analysisRow{{"method", "Kept", "C", 1, 1}}},
		{"explicit interface implementation", `interface IPort { void Send(); }
class C : IPort {
    void IPort.Send() {}
}`, false, []analysisRow{
			{"interface", "IPort", "", 1, 1}, {"method", "Send", "IPort", 1, 1},
			{"class", "C", "", 2, 4}, {"method", "Send", "C", 3, 3},
		}},
		{"partial file namespace", "namespace Demo;\nclass Kept {}\nclass Cut {", true, []analysisRow{{"class", "Kept", "Demo", 2, 2}}},
		{"repaired body", "class Kept {}\nclass Cut {\n    void Found() {}\n    void Unfinished() {}\n}", false, []analysisRow{
			{"class", "Kept", "", 1, 1}, {"class", "Cut", "", 2, 5},
			{"method", "Found", "Cut", 3, 3}, {"method", "Unfinished", "Cut", 4, 4},
		}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeAnalysis(raw, "csharp", countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
			if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("got %+v, %v; want partial=%v, rows=%+v", got, err, tc.partial, tc.want)
			}
		})
	}
}

func TestCSharpAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewCSharp()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "class C {}"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("cancelled analysis returned %q, %v", raw, err)
	}
	for _, source := range []string{
		strings.Repeat("class C {}\n", idxlua.MaxRows+1),
		"class C { void F() {" + strings.Repeat("{", 300) + strings.Repeat("}", 302),
	} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || len(raw) != 0 {
			t.Fatalf("limit failure returned %d bytes, error %v", len(raw), err)
		}
	}
	if _, err := script.Analyze(t.Context(), "class C {}"); err != nil {
		t.Fatalf("new call after limit failure: %v", err)
	}
}

// EOF: "csharp_analyzer_test.go"
