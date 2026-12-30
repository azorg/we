// File: "rust_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func TestRustAnalyzerHoldout(t *testing.T) {
	script, err := idxlua.NewRust()
	if err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		name, source string
		partial      bool
		want         []analysisRow
	}{
		// The range case comes from RS-0060; the other cases are independent of that corpus.
		{"range", `pub fn first_even(
    values: &[i32],
) -> Option<i32> {
    for &value in values {
        // Ignore negative entries.
        if value >= 0 && value % 2 == 0 {
            return Some(value);
        }
    }
    None
}`, false, []analysisRow{{"func", "first_even", "", 1, 11}}},
		{"attributes and item forms", "\uFEFF" + `#!/usr/bin/env rust-script
#![allow(dead_code)]
/// Stored separately.
#[path = "{foo}.rs"]
pub(crate) mod data;
/** Value type. */
#[cfg_attr(any(test, feature = "try"), derive(Debug))]
pub(in crate::data) struct Pair<T>(T,
    T) where T: Copy;
struct Unit;
pub const unsafe extern "C" fn probe() {}
unsafe extern "C" {
    fn foreign(x: i32) -> i32;
}`, false, []analysisRow{
			{"module", "data", "", 3, 5}, {"struct", "Pair", "", 6, 9},
			{"struct", "Unit", "", 10, 10}, {"func", "probe", "", 11, 11}, {"func", "foreign", "", 13, 13},
		}},
		{"gen identifier in earlier editions", "#[allow(dead_code)]\nmod gen { fn inside() {} }\nfn after() {}", false,
			[]analysisRow{{"module", "gen", "", 1, 2}, {"func", "inside", "gen", 2, 2}, {"func", "after", "", 1 + 2, 1 + 2}}},
		{"owners and generics", `mod a {
    pub trait Read<'a> {
        #[allow(dead_code)]
        fn read(&'a self) -> &'a str;
        fn fallback() {}
    }
    impl<'a, T: Copy> Read<'a> for crate::a::Buffer<T, { 1 + 2 }>
    where T: for<'b> From<&'b str>,
    {
        fn read(&'a self) -> &'a str {
            fn helper() {}
            "fallback"
        }
    }
    impl Buffer<u8, 4> { fn read(&self) {} }
    struct Buffer<T, const N: usize>([T; N]);
}`, false, []analysisRow{
			{"module", "a", "", 1, 17}, {"trait", "Read", "a", 2, 6},
			{"method", "read", "Read", 3, 4}, {"method", "fallback", "Read", 5, 5},
			{"method", "read", "Buffer", 10, 13}, {"func", "helper", "read", 11, 11},
			{"method", "read", "Buffer", 15, 15}, {"struct", "Buffer", "a", 16, 16},
		}},
		{"literals and token trees", strings.ReplaceAll(`/* /*! nested /* fn Ghost() {} */ */ struct Missing; */
macro_rules! emit { () => { fn Generated() {} } }
emit! { pub fn Generated() {} }
const CODE: &str = r###" "## fn Bogus() {} "###;
const BYTES: &[u8] = br#" \" fn Bogus() {} "#;
const CSTR: &CStr = cr"fn Bogus() {}";
const PTR: fn() = || {};
fn r#type<'a>(x: &'a str) {
    'retry: loop { let _ = (b'}', '\'', 'é', '\u{7b}', "}\"fn Bogus(){}"); break 'retry; }
    let _ = b"fn Bogus() {}";
    let _ = c"fn Bogus() {}";
    let _ = "continued\
    fn Bogus() {}";
}
fn café() -> ! { loop {} }`, "\n", "\r\n"), false, []analysisRow{{"func", "type", "", 8, 14}, {"func", "café", "", 15, 15}}},
		{"type macros and pointer signatures", `fn maker() -> for<'a> fn(&'a [u8]) -> &'a [u8] { |x| x }
fn made() -> types::ty! { fn Ghost() {} }
{
    panic!("not run")
}
impl Trait for (u8, u8) { fn pair() {} }
impl Trait for fn(u8) -> u8 { fn pointer() {} }`, false, []analysisRow{
			{"func", "maker", "", 1, 1}, {"func", "made", "", 2, 5},
			{"method", "pair", "", 6, 6}, {"method", "pointer", "", 7, 7},
		}},
		{"macro statement boundaries", `mod parent {
    call! { fn Ghost() {} }
    fn after_braces() {}
    call!(fn Ghost() {});
    fn after_parens() {
        if !{ fn local() {} true } {}
    }
    fn last() {}
}`, false, []analysisRow{
			{"module", "parent", "", 1, 9}, {"func", "after_braces", "parent", 3, 3},
			{"func", "after_parens", "parent", 5, 7}, {"func", "local", "after_parens", 6, 6},
			{"func", "last", "parent", 8, 8},
		}},
		{"long raw string", "const S: &str = r#\"" + strings.Repeat("\"fn Hidden() {}\n", 8192) +
			"\"#;\nfn kept() {}", false, []analysisRow{{"func", "kept", "", 8194, 8194}}},
		{"empty", "#![no_std]\n// only a comment", false, nil},
		{"truncated const initializer", "fn kept() {}\nconst VALUE: i32 =", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"repaired const initializer", "fn kept() {}\nconst VALUE: i32 = 1;", false, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open literal", "fn kept() {}\nconst S: &str = r##\"\nfn hidden() {}\n\"#", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open string", "fn kept() {}\nconst S: &str = \"\nfn hidden() {}", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open comment", "fn kept() {}\n/* /* closed */ fn hidden() {}", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open attribute", "fn kept() {}\n#[cfg(feature = \"x\"", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"attribute without item", "#[inline]", true, nil},
		{"impl with open body", "impl Buffer {\nfn kept() {}\nfn cut() {", true, []analysisRow{{"method", "kept", "Buffer", 2, 2}}},
		{"mismatched delimiters", "fn kept() {}\nfn cut() { let _ = (]; }\nfn later() {}", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open type arguments", "fn kept() {}\nfn cut<T: From<U>() {}", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"open type macro", "fn kept() {}\nfn cut() -> ty! { Thing }", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"missing return type", "fn kept() {}\nfn cut() -> { }", true, []analysisRow{{"func", "kept", "", 1, 1}}},
		{"repaired impl", "impl Buffer {\nfn kept() {}\nfn cut() {}\n}", false, []analysisRow{{"method", "kept", "Buffer", 2, 2}, {"method", "cut", "Buffer", 3, 3}}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			raw, err := script.Analyze(t.Context(), tc.source)
			if err != nil {
				t.Fatal(err)
			}
			got, err := decodeAnalysis(raw, "rust", countLines([]byte(tc.source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
			if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, tc.want) {
				t.Fatalf("got %+v, %v; want partial=%v, rows=%+v", got, err, tc.partial, tc.want)
			}
		})
	}
}

func TestRustAnalyzerLimits(t *testing.T) {
	script, err := idxlua.NewRust()
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "fn kept() {}"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("cancelled analysis returned %q, %v", raw, err)
	}
	for _, source := range []string{
		"fn " + strings.Repeat("x", 4097) + "() {}",
		"const S: &str = r" + strings.Repeat("#", 256) + `""`,
		strings.Repeat("{", 300) + strings.Repeat("}", 300),
		strings.Repeat("#[a(", 300) + strings.Repeat(")]", 300) + "fn f() {}",
		strings.Repeat("/*", 300) + strings.Repeat("*/", 300),
		"fn f<T: " + strings.Repeat("X<", 300) + "U" + strings.Repeat(">", 301) + ">() {}",
	} {
		if raw, err := script.Analyze(t.Context(), source); err == nil || len(raw) != 0 {
			t.Fatalf("limit failure returned %d bytes, error %v", len(raw), err)
		}
	}
}

// EOF: "rust_analyzer_test.go"
