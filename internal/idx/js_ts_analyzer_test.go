// File: "js_ts_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/azorg/we/internal/ext-idx"
)

func TestJSTSAnalyzerHoldout(t *testing.T) {
	js, err := idxlua.NewJavaScript()
	if err != nil {
		t.Fatal(err)
	}
	ts, err := idxlua.NewTypeScript()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, path, source string
		partial            bool
		want               []analysisRow
	}{
		// These first two sources and positions are from RS-0060.
		{"message", "message.js", "// Keep braces in the displayed message.\nfunction formatMessage(name, options = {}) {\n" +
			"    if (options.verbose) {\n        return `User {${name}} is online`;\n    }\n    return name || 'anonymous';\n}\n",
			false, []analysisRow{{"func", "formatMessage", "", 2, 7}}},
		{"lookup", "lookup.ts", `export function firstPresent<T>(
    values: readonly (T | null | undefined)[],
    fallback: T,
): T {
    for (const value of values) {
        if (value != null) {
            return value;
        }
    }
    return fallback;
}
`, false, []analysisRow{{"func", "firstPresent", "", 1, 11}}},
		{"slash and template contexts", "contexts.CJS", "throw new Error('source must not run');\r\n" +
			"const view = `function Ghost() {} ${ `class Fake {} ${ /[}\\]/]/.test('}') }` }`;\r\n" +
			"export function ratio(total) {\r\n" +
			"  if (total) /[{}]/u.test(view);\r\n" +
			"  return (total) / 2 / (total + 1);\r\n" +
			"}\r\nconst n = {} / 2;\r\n" +
			"const next = value => value / 3;\r\n" +
			"function last() {}",
			false, []analysisRow{{"func", "ratio", "", 3, 6}, {"arrow", "next", "", 8, 8}, {"func", "last", "", 9, 9}}},
		{"regexp after class declaration", "declaration.js", `export default class Public {
  method() {}
}
/;function Ghost() {}/.test('');
function Visible() {}
`, false, []analysisRow{{"class", "Public", "", 1, 3}, {"method", "method", "Public", 2, 2}, {"func", "Visible", "", 5, 5}}},
		{"division after function expression", "expression.js", `const Ratio = async function* Hidden() {} / 2;
const Other = function Inner(value = function Nested() {}) {} / 3;
function Visible() {}
`, false, []analysisRow{{"func", "Visible", "", 3, 3}}},
		{"regexp after class heritage call", "declaration.js", `class Public extends mixin(class {}) {}
/;function Ghost() {}/.test('');
function Visible() {}
`, false, []analysisRow{{"class", "Public", "", 1, 1}, {"func", "Visible", "", 3, 3}}},
		{"division after class and arrow expressions", "expression.js", `const Ratio = class Hidden {} / 2;
const Arrow = () => {};
const Other = (() => {}) / 2;
function Visible() {}
`, false, []analysisRow{{"arrow", "Arrow", "", 2, 2}, {"func", "Visible", "", 4, 4}}},
		{"regexp after function and control blocks", "declaration.js", `async function* Named() {}
/function Ghost() {}/.test('');
if (true) {}
/function Fake() {}/.test('');
function Visible() {}
`, false, []analysisRow{{"func", "Named", "", 1, 1}, {"func", "Visible", "", 5, 5}}},
		{"truncated initializer", "cut.js", "function Kept() {}\nconst Lost =", true,
			[]analysisRow{{"func", "Kept", "", 1, 1}}},
		{"typed arrow binding", "arrows.ts", `export const convert: (v: number) => { value: number } =
  (v: number): { value: number } => ({ value: v });
function Visible() {}
`, false, []analysisRow{{"arrow", "convert", "", 1, 2}, {"func", "Visible", "", 3, 3}}},
		{"multiline instanceof", "arrows.js", `const IsBox = (item) => item
  instanceof
  /[{}]/.constructor;
const Member = (item) => item.instanceof
function Visible() {}
`, false, []analysisRow{{"arrow", "IsBox", "", 1, 3}, {"arrow", "Member", "", 4, 4}, {"func", "Visible", "", 5, 5}}},
		{"statement boundary", "arrows.mjs", `#!/usr/bin/env node
const wrapper = function hidden() {}
const thing = { method() {} }
export const read = async (item) =>
    item.get()
      .trim()
log(read)
export const done = x => ({ x })
export default function* names() { yield 'x' }
`, false, []analysisRow{{"arrow", "read", "", 4, 6}, {"arrow", "done", "", 8, 8}, {"func", "names", "", 9, 9}}},
		{"typed members and overloads", "types.ts", `export type Shape<T> =
    | { data: T }
    | ReadonlyArray<T>
@sealed()
export class Box<T extends Map<string, { value: number }>> {
    static cache = { get() {} };
    @trace('fetch')
    public async fetch<U>(v: U): Promise<{value: U}> {
        return { value: v };
    }
}
function select(x: string): {value: string};
function select(x: number): {value: number};
function select(x: unknown): {value: unknown} { return { value: x }; }
export const convert = <T>(v: T): T => v;
`, false, []analysisRow{
			{"type", "Shape", "", 1, 3}, {"class", "Box", "", 4, 11}, {"method", "fetch", "Box", 7, 10},
			{"func", "select", "", 12, 12}, {"func", "select", "", 13, 13}, {"func", "select", "", 14, 14},
			{"arrow", "convert", "", 15, 15},
		}},
		{"comments and ASI", "decoys.js", `/* function Ghost() {} */
const text = 'class Fake {}'; // function Bait() {}
const re = /function Ghost\(\) [{}]/;
if (true) /[{}]/.test(text);
export class Actual {
  static {}
  get value() { return '}' }
  *items() { yield /[/]/ }
}
`, false, []analysisRow{{"class", "Actual", "", 5, 9}, {"method", "value", "Actual", 7, 7}, {"method", "items", "Actual", 8, 8}}},
		{"typescript only", "types.cjs", "interface Hidden {}\ntype Ghost = number;\nenum False {}\nfunction visible() {}", false,
			[]analysisRow{{"func", "visible", "", 4, 4}}},
		{"no semicolon signature", "ambient.ts", "declare function open():\n  Promise<string>\nexport class Next {}", false,
			[]analysisRow{{"func", "open", "", 1, 2}, {"class", "Next", "", 3, 3}}},
		{"unclosed interpolation", "cut.js", "function kept() {}\nconst text = `a ${ /[{}]/.test('}') && `b ${ 1 }`\nfunction hidden() {}", true,
			[]analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed regexp", "cut.js", "function kept() {}\nconst pattern = /[}/\nfunction hidden() {}", true,
			[]analysisRow{{"func", "kept", "", 1, 1}}},
		{"unclosed comment", "cut.ts", "interface Kept {}\n/*\ntype Hidden = number", true,
			[]analysisRow{{"interface", "Kept", "", 1, 1}}},
		{"truncated arrow", "cut.ts", "type Kept = number;\nconst lost = (n: number) =>\n n +", true,
			[]analysisRow{{"type", "Kept", "", 1, 1}}},
		{"truncated type", "cut.ts", "interface Kept {}\ntype Lost = Map<string,", true,
			[]analysisRow{{"interface", "Kept", "", 1, 1}}},
		{"incomplete body", "cut.js", "function kept() {}\nclass Lost { method() {", true,
			[]analysisRow{{"func", "kept", "", 1, 1}}},
		{"missing implementation body", "cut.ts", "interface Kept {}\nfunction lost(): void", true,
			[]analysisRow{{"interface", "Kept", "", 1, 1}}},
		{"repaired implementation", "fixed.ts", "interface Kept {}\nfunction lost(): void {}", false,
			[]analysisRow{{"interface", "Kept", "", 1, 1}, {"func", "lost", "", 2, 2}}},
		{"BOM and escaped newline", "escaped.mjs", "\uFEFF#!/usr/bin/env node\nconst text = 'line \\\r\nfunction Ghost() {}';\nfunction kept() {}", false,
			[]analysisRow{{"func", "kept", "", 4, 4}}},
		{"complete empty", "empty.ts", "// empty", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			language := classifySource(tc.path, tc.source)
			script := js
			if language == "ts" {
				script = ts
			}
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeAnalysis(raw, language, countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
			if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("got %+v, %v; want partial=%v, rows=%+v", got, err, tc.partial, tc.want)
			}
		})
	}
}

func TestJSTSAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewJavaScript()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "function kept() {}"); !errors.Is(err, context.Canceled) || raw != nil {
		t.Fatalf("canceled analysis returned %d bytes, error %v", len(raw), err)
	}
	ctx, cancel = context.WithCancel(t.Context())
	defer cancel()
	longSource := "function kept() {}\nconst text = `" + strings.Repeat("${0}", 500000) + "`;"
	timer := time.AfterFunc(25*time.Millisecond, cancel)
	defer timer.Stop()
	if raw, err := script.Analyze(ctx, longSource); !errors.Is(err, context.Canceled) || raw != nil {
		t.Fatalf("interrupted analysis returned %d bytes, error %v", len(raw), err)
	}
	for _, source := range []string{
		strings.Repeat("function f() {}\n", idxlua.MaxRows+1),
		strings.Repeat("`x${", 300) + "0" + strings.Repeat("}`", 300),
		strings.Repeat("x;", 40000),
	} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || raw != nil {
			t.Fatalf("limit failure returned %d bytes, error %v", len(raw), err)
		}
	}
	if raw, err := script.Analyze(t.Context(), "function kept() {}"); err != nil || len(raw) == 0 {
		t.Fatalf("analysis after failure returned %d bytes, error %v", len(raw), err)
	}
}

// EOF: "js_ts_analyzer_test.go"
