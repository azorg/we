// File: "python_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/ext-idx"
)

func TestPythonAnalyzerHoldout(t *testing.T) {
	hunks, err := os.ReadFile("../../scripts/_hunks.py")
	if err != nil {
		t.Fatal(err)
	}
	script, err := idxlua.NewPython()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source string
		partial      bool
		want         []analysisRow
	}{
		// RS-0060 ranges, with kind and owner annotated against each source.
		{"hunks", string(hunks), false, []analysisRow{{"func", "hunks_for", "", 3, 14}}},
		{"labels", `# Normalize nonempty labels.
def join_labels(
    values, separator=', '
):
    return separator.join(
        value.strip() for value in values
        if value.strip()
    )
`, false, []analysisRow{{"func", "join_labels", "", 2, 8}}},
		{"decorators and suites", `@decorate(
    factory({"k": nested(1, 2)}),  # : def Wrong():
)
# Still attached.
@another
class Reader[T](Base[T]):
    if enabled:
        @classmethod
        async def fetch(cls, value=call({"x": ")"})) -> tuple[T, str]:
            def clean(): return value; noop()
            return clean()
    class Nested: pass

    # Not part of the final suite range.
class Reader: pass
`, false, []analysisRow{
			{"class", "Reader", "", 1, 12}, {"method", "fetch", "Reader", 8, 11},
			{"func", "clean", "fetch", 10, 10}, {"class", "Nested", "Reader", 12, 12},
			{"class", "Reader", "", 15, 15},
		}},
		{"BOM, CRLF, tabs and explicit joins", "\uFEFF#!/ignored\r\nclass C:\r\n\t@tag\r\n\tasync \\\r\n\t def méthode():\r\n\t\tpass\r\n# ignored\r\ndef next(): pass", false,
			[]analysisRow{{"class", "C", "", 2, 6}, {"method", "méthode", "C", 3, 6}, {"func", "next", "", 8, 8}}},
		{"literals and continuations", `raise RuntimeError("must not execute")
X = r'''triple \'
def wrong(): pass
'''
Y = f"""{ """
class Hidden: pass
""" }"""
Z = f"{f"{2:{3}}"}"
M = (
    r"def fake(): pass"  # ) ] }
    "class AlsoFake: pass"
)
def real(): return '''start
class NotReal: pass
end'''
`, false, []analysisRow{{"func", "real", "", 13, 15}}},
		{"match, lambda and annotation", `def root() -> Callable[[int], int]:
    match data:
        case {"key": value} if accept(value):
            def inner() -> (lambda: None):
                return lambda arg: arg
            return inner
`, false, []analysisRow{{"func", "root", "", 1, 6}, {"func", "inner", "root", 4, 5}}},
		{"clean EOF", "def f():\n    pass\n\n# trailing", false, []analysisRow{{"func", "f", "", 1, 2}}},
		{"no declarations", "import os\nfrom pkg import *  # not a multiplication\n# def nope(): pass", false, nil},
		{"incomplete suite", "def kept(): pass\n@tag\nclass Broken:\n    # waiting", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"confirmed dedent before broken header", "def kept():\n    pass\ndef missing(x=lambda: (", true, []analysisRow{{"func", "kept", "", 1, 2}}},
		{"confirmed inner range", "def outer():\n    def kept():\n        pass\n    x = '''unterminated\nclass Hidden: pass", true,
			[]analysisRow{{"func", "kept", "outer", 2, 3}}},
		{"incomplete decorator", "def kept(): pass\n@wrap(\n    options", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"detached decorator", "@wrap\nx = 1\ndef wrong(): pass", true, nil},
		{"unterminated short string", "def f():\n    x = 'bad\n    def wrong(): pass", true, nil},
		{"unmatched delimiter", "def f(): return ([)]", true, nil},
		{"bad dedent", "class C:\n    def f():\n        pass\n  def wrong(): pass", true, nil},
		{"ambiguous tab indentation", "class C:\n\tpass\n        def wrong(): pass", true, nil},
		{"missing inline statement", "def f(): ;", true, nil},
		{"unfinished async", "def f():\n    async", true, nil},
		{"truncated inline expression", "def f(): return x +", true, nil},
		{"truncated explicit join", "def f(): return x \\\n", true, nil},
		{"unfinished nested suite", "def f():\n    if enabled:\n        # waiting", true, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeAnalysis(raw, "python", countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
			if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("got %+v, %v; want partial=%v, rows=%+v", got, err, tc.partial, tc.want)
			}
		})
	}
}

func TestPythonAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewPython()
	if err != nil {
		t.Fatal(err)
	}
	var deepSuite strings.Builder
	for depth := 0; depth < 130; depth++ {
		deepSuite.WriteString(strings.Repeat(" ", depth) + "if enabled:\n")
	}
	for _, source := range []string{
		deepSuite.String(),
		strings.Repeat("def f(): pass\n", idxlua.MaxRows+1),
		"def f(): return " + strings.Repeat("(", 300) + "0" + strings.Repeat(")", 300),
		"def " + strings.Repeat("a", 4097) + "(): pass",
	} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || len(raw) != 0 {
			t.Fatalf("limit failure returned %d bytes, error %v", len(raw), err)
		}
	}
}

func TestPythonAnalyzerCancelDuringWork(t *testing.T) {
	script, err := idxlua.NewPython()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	defer cancel()
	source := "def kept(): pass\n" + strings.Repeat("value = ('text', 2, 3)\n", 170000)
	timer := time.AfterFunc(25*time.Millisecond, cancel)
	defer timer.Stop()
	if raw, err := script.Analyze(ctx, source); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("interrupted analysis returned %d bytes, error %v", len(raw), err)
	}
	if raw, err := script.Analyze(t.Context(), "def after(): pass"); err != nil ||
		string(raw) != `{"version":1,"status":"complete","rows":[["func","after","",1,1]]}` {
		t.Fatalf("analysis after cancellation returned %s, %v", raw, err)
	}
}

// EOF: "python_analyzer_test.go"
