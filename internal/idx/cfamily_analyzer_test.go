// File: "cfamily_analyzer_test.go"

package idx

import (
	"context"
	"errors"
	"slices"
	"strings"
	"testing"

	"github.com/azorg/we/internal/ext-idx"
)

func TestCFamilyAnalyzerCases(t *testing.T) {
	for _, tc := range []struct {
		name, path, source string
		partial            bool
		want               []analysisRow
	}{
		// Hand-labeled synthetic holdouts from RS-0060, with kinds and owners added.
		{"RS-0060 count", "count.c", `/* Count digits before the first colon. */
static int count_digits(
    const char *text)
{
    int count = 0;
    while (*text && *text != ':') {
        if (*text >= '0' && *text <= '9') {
            ++count;
        }
        ++text;
    }
    return count;
}
`, false, []analysisRow{{"func", "count_digits", "", 2, 13}}},
		{"RS-0060 trim", "trim.cpp", `#include <string>

std::string trim_prefix(
    const std::string& text,
    const std::string& prefix)
{
    if (text.compare(0, prefix.size(), prefix) == 0) {
        return text.substr(prefix.size());
    }
    return text;
}
`, false, []analysisRow{{"func", "trim_prefix", "", 3, 11}}},
		{"declarators not calls", "decls.c", `typedef struct Node {
    int value;
    struct Node *next;
} Node, *NodePtr;
typedef int (*Callback)(int);
static int (*slot)(int);
_Static_assert(1, "int phantom(void);");
int real(void) { return slot(0); }
`, false, []analysisRow{
			{"struct", "Node", "", 1, 4}, {"typedef", "Node", "", 1, 4}, {"typedef", "NodePtr", "", 1, 4},
			{"typedef", "Callback", "", 5, 5}, {"func", "real", "", 8, 8},
		}},
		{"mixed header and overloads", "shared API.H", `extern "C" {
int ping(void);
}
namespace demo {
  template <class T>
  struct Box {
  public:
    [[nodiscard]]
    T read() const & noexcept;
    Box(int v) : value{v} {}
    ~Box() = default;
    int value;
  };
  template <class T>
  auto Box<T>::read() const & noexcept -> T { return T{}; }
  int pick(int);
  int pick(double);
}
`, false, []analysisRow{
			{"prototype", "ping", "", 2, 2}, {"namespace", "demo", "", 4, 18}, {"struct", "Box", "demo", 5, 13},
			{"method", "read", "Box", 8, 9}, {"method", "Box", "Box", 10, 10}, {"method", "~Box", "Box", 11, 11},
			{"method", "read", "Box", 14, 15}, {"prototype", "pick", "demo", 16, 16}, {"prototype", "pick", "demo", 17, 17},
		}},
		{"preprocessing and literals", "literals.CXX", strings.ReplaceAll("\uFEFF"+`/* leading comment */ # define DECL \
  int phantom(); \
  struct Ghost {};
// int hidden1(); \
int hidden2();
const char *text = u8R"tag(
namespace Ghost { int hidden3(); }
)tag";
const char *quote = "\"}";
int f() { return '}' + 1'000; }
#define AFTER 1
`, "\n", "\r\n"), false, []analysisRow{
			{"macro", "DECL", "", 1, 3}, {"func", "f", "", 10, 10}, {"macro", "AFTER", "", 11, 11},
		}},
		{"conditional branches and initializers", "branch.cpp", `#if SWITCH
int set(int x = 7);
#else
int set(double);
#endif
Widget first(4), second(8);
Widget text("string");
Widget result = make(0);
int last() { return 1; } int last(int x) { return x; }
`, false, []analysisRow{
			{"prototype", "set", "", 2, 2}, {"prototype", "set", "", 4, 4},
			{"func", "last", "", 9, 9}, {"func", "last", "", 9, 9},
		}},
		{"conditional alternative aggregate heads", "branch.h", `#if KERNEL
struct kernel_regs {
#elif DEBUG
struct debug_regs {
#else
struct user_regs {
#endif
    int value;
};
int kept(void);
`, false, []analysisRow{
			{"struct", "kernel_regs", "", 2, 9}, {"struct", "debug_regs", "", 4, 9}, {"struct", "user_regs", "", 6, 9},
			{"prototype", "kept", "", 10, 10},
		}},
		{"conditional initializer boundary", "branch.c", `int table[][2] = {{
    1,
#if SPLIT
}, {
#endif
    2,
}};
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 8, 8}}},
		{"correlated conditional braces", "guard.c", `int guarded(void) {
#if defined(FEATURE)
    if (enabled()) {
#endif
    work();
#ifdef FEATURE
    }
#endif
    return 0;
}
int kept(void);
`, false, []analysisRow{{"func", "guarded", "", 1, 10}, {"prototype", "kept", "", 11, 11}}},
		{"nested compound conditional braces", "guard.c", `#ifdef OUTER
int guarded(void) {
#if !defined(__ARCH_A__) && !defined(__ARCH_B__)
    if (enabled()) {
#endif
#define LOCAL_VALUE 1
    work();
#if !defined __ARCH_A__ && !defined __ARCH_B__
    }
#endif
    return 0;
}
#endif
int kept(void);
`, false, []analysisRow{{"func", "guarded", "", 2, 12}, {"macro", "LOCAL_VALUE", "", 6, 6}, {"prototype", "kept", "", 14, 14}}},
		{"correlated disjunctive guard", "guard.c", `int guarded(void) {
#if defined(ALPHA) || defined(BETA)
    if (enabled()) {
#endif
    work();
#if (defined ALPHA || defined BETA)
    }
#endif
    return 0;
}
`, false, []analysisRow{{"func", "guarded", "", 1, 10}}},
		{"local write changes a nested compound guard", "guard.c", `#ifdef OUTER
int run(void) {
#if !defined(__ARCH_A__) && !defined(__ARCH_B__)
    if (enabled()) {
#endif
#define __ARCH_B__ 1
#if !defined(__ARCH_A__) && !defined(__ARCH_B__)
    }
#endif
    return 0;
}
#else
int fallback(void);
#endif
`, false, []analysisRow{{"prototype", "fallback", "", 13, 13}}},
		{"truncated nested compound guard remains partial", "cut.c", `#ifdef OUTER
int cut(void) {
#if !defined(__ARCH_A__) && !defined(__ARCH_B__)
    if (enabled()) {
#endif
#if !defined(__ARCH_A__) && !defined(__ARCH_B__)
    }
#endif
#else
int cut(void) {
#endif
`, true, nil},
		{"correlated conditional linkage", "guard.h", `#ifdef __cplusplus
extern "C" {
#endif
int kept(void);
#if defined(__cplusplus)
}
#endif
`, false, []analysisRow{{"prototype", "kept", "", 4, 4}}},
		{"independent linkage guards allow a balanced default", "guard.h", `#ifdef FIRST
extern "C" {
#endif
int kept(void);
#ifdef SECOND
}
#endif
`, false, []analysisRow{{"prototype", "kept", "", 4, 4}}},
		{"disabled delimiters", "disabled.c", `#if 0
int dead(void) ) {
#else
int live(void) { return 1; }
#endif
int kept(void);
`, false, []analysisRow{{"func", "live", "", 4, 4}, {"prototype", "kept", "", 6, 6}}},
		{"local undef is not an external choice", "cut.c", "#define FEATURE 1\n#if FEATURE\nint cut(void) {\n#endif\n#undef FEATURE\n#if FEATURE\n}\n#endif", true, []analysisRow{{"macro", "FEATURE", "", 1, 1}}},
		{"truncated correlated guard remains partial", "cut.c", "#if FEATURE\nint cut(void) {\n#else\nint also_cut(void) {\n#endif\n#if FEATURE\nreturn 0;\n#endif", true, nil},
		{"conditional cannot borrow delimiters from sibling", "cut.c", "#if A\nint cut(\n#else\n);\n#endif", true, nil},
		{"conditional implicit empty alternative can be bypassed consistently", "guard.c", "#if A\nint selected(void) {\n#endif\n}", false,
			[]analysisRow{{"func", "selected", "", 2, 4}}},
		{"unclosed conditional", "cut.c", "#if A\nint kept(void);", true, []analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"unclosed preprocessor expression", "cut.c", "#if (A\nint kept(void);\n#endif", true, []analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"conditional unterminated comment", "cut.c", "#if A\n/* open\n#else\nint kept(void);\n#endif", true, nil},
		{"conditional unterminated string", "cut.c", "#if A\nint cut(const char *arg = \"open\n#else\nint kept(void);\n#endif", true, nil},
		{"outline macro boundaries", "macros.h", `#define make_defs(x) x
make_defs(a)
IMPORTED_DEFS(b)
int kept(void) { return 1; }
IMPORTED_DEFS(c) { return 2; }
int next(int);
IMPORTED_DEFS(d)
`, false, []analysisRow{
			{"macro", "make_defs", "", 1, 1}, {"func", "kept", "", 4, 4}, {"prototype", "next", "", 6, 6},
		}},
		{"interleaved declarator attributes", "annotated.c", `static __printf(1, 2) void info(const char *fmt, ...) {}
static void __section(".early") boot(void) {}
void __attribute((constructor)) setup(void) {}
`, false, []analysisRow{{"func", "info", "", 1, 1}, {"func", "boot", "", 2, 2}, {"func", "setup", "", 1 + 2, 1 + 2}}},
		{"partial interleaved attribute", "cut.c", `static void __section(".early") boot(void)`, true, nil},
		{"legacy C function definitions", "legacy.c", `implicitly_typed(int n) { return n; }
static int old_style(left, right)
int *left, right;
{
    return *left + right;
}
int kept(void);
`, false, []analysisRow{{"func", "implicitly_typed", "", 1, 1}, {"func", "old_style", "", 2, 6}, {"prototype", "kept", "", 7, 7}}},
		{"truncated legacy C body", "cut.c", "static int cut(left, right)\nint *left, right;\n{", true, nil},
		{"missing legacy C body", "cut.c", "static int cut(left, right)\nint *left, right;", true, nil},
		{"truncated legacy C parameter declarations", "cut.c", "static int cut(left, right)\nint *left;", true, nil},
		{"function returning a function pointer", "callback.c", `int (*select_callback(int key))(void) { return 0; }
int (*slot)(int);
int (*lookup(int key))(void);
`, false, []analysisRow{{"func", "select_callback", "", 1, 1}, {"prototype", "lookup", "", 1 + 2, 1 + 2}}},
		{"partial function returning a function pointer", "cut.c", `int (*select_callback(int key))(void)`, true, nil},
		{"macro-computed function name", "template.c", `void XOR_FUNC_NAME(2)(unsigned long size) {}
int kept(void);`, false, []analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"partial macro-computed function name", "cut.c", `void XOR_FUNC_NAME(2)(unsigned long size)`, true, nil},
		{"explicit initializer entries", "table.h", `#if FEATURE
UNUSUAL_DEV(1, "device"),
UNUSUAL_DEV(2, "second"),
#endif
{ .value = 2 },
0, 4,
__NR_open,
`, false, nil},
		{"partial initializer macro group", "cut.h", `UNUSUAL_DEV(1, "device"`, true, nil},
		{"partial initializer after entry", "cut.h", "{ .value = 2 },\nint cut(void)", true, nil},
		{"partial initializer without separator", "cut.h", "{ .value = 2 }", true, nil},
		{"aggregate member substitution", "members.h", `struct Named {
    unsigned count;
    BPMP_ABI_EMPTY
};
struct Box { struct { int value; } class; };`, false, []analysisRow{{"struct", "Named", "", 1, 4}, {"struct", "Box", "", 1 + 4, 1 + 4}}},
		{"member substitution cannot end a field", "cut.h", "struct Cut {\n    int field\n    BPMP_ABI_EMPTY\n};", true,
			[]analysisRow{{"struct", "Cut", "", 1, 4}}},
		{"aggregate attribute suffix", "aggregate.h", `struct Named { int x; } __packed __aligned(8);
struct { int x; } saved __attribute((common));
int kept(void);
`, false, []analysisRow{{"struct", "Named", "", 1, 1}, {kind: "prototype", name: "kept", start: 1 + 2, end: 1 + 2}}},
		{"section and verifier annotations", "annotated.c", `struct Named { int key; } object SEC(".maps");
SEC("socket")
__failure __msg("expected")
__naked int run(void) { return 0; }
`, false, []analysisRow{{"struct", "Named", "", 1, 1}, {"func", "run", "", 2, 4}}},
		{"SEC can be a function name", "section.c", "int SEC(int);\nstruct Cut { int x; }\nWord SEC(int);", true,
			[]analysisRow{{"prototype", "SEC", "", 1, 1}, {"prototype", "SEC", "", 1 + 2, 1 + 2}}},
		{"partial section suffix", "cut.c", "struct Cut { int x; } obj SEC(\".maps\");\nSEC(\"socket\")\n__failure __msg(\"expected\")", true,
			[]analysisRow{{"struct", "Cut", "", 1, 1}}},
		{"section attribute missing terminator", "cut.c", "struct Cut { int x; } obj SEC(\".maps\")", true, nil},
		{"machine descriptors", "board.c", `DT_MACHINE_START(board, "board")
    .init = START(1, 2),
    .compatible = names,
MACHINE_END
MACHINE_START(other, "other")
    .init = init_board,
MACHINE_END
int kept(void) { return 0; }
`, false, []analysisRow{{"func", "kept", "", 8, 8}}},
		{"partial machine descriptor", "cut.c", "DT_MACHINE_START(board, \"board\")\n.init = init_board,", true, nil},
		{"machine descriptor missing end before declaration", "cut.c", "MACHINE_START(board, \"board\")\n.init = init_board,\nint not_a_field(void);", true, nil},
		{"machine descriptor missing initializer", "cut.c", "MACHINE_START(board, \"board\")\n.init = ,\nMACHINE_END", true, nil},
		{"linker sections", "module.lds.h", "#if CONFIG\nSECTIONS { .code : { BYTE(0) } }\n#endif", false, nil},
		{"partial linker sections", "module.lds.h", "SECTIONS { .code : { BYTE(0) }", true, nil},
		{"cplusplus linkage guards", "drm.h", "#if defined(__cplusplus)\nextern \"C\" {\n#endif\nstruct drm_a { int x; };\n#if defined(__cplusplus)\n}\n#endif\nint kept(void);\n", false, []analysisRow{
			{"struct", "drm_a", "", 4, 4}, {"prototype", "kept", "", 8, 8},
		}},
		{"unclosed linkage in explicit C++ remains partial", "cut.cpp", "#if defined(__cplusplus)\nextern \"C\" {\n#endif\nint kept(void);\n", true, []analysisRow{{"prototype", "kept", "", 4, 4}}},
		{"assembly macros", "assembly.h", `#ifdef __ASSEMBLER__
.macro save reg
  .irp n, 0, 1
    move \reg[\n
  .endr
  /*
  .endm
  */
.endm /* real terminator */
#else
int kept(void);
#endif
`, false, []analysisRow{{"prototype", "kept", "", 11, 11}}},
		{"assembly directive boundaries", "assembly.h", `#ifdef __ASSEMBLER__
.equ .Lreg, 12
reg .req x12
.cfi_sections .eh_frame, .debug_frame
#else
int kept(void);
#endif
`, false, []analysisRow{{"prototype", "kept", "", 6, 6}}},
		{"boot header defaults to the C arm", "boot.h", `#ifdef __ASSEMBLER__
#include <mach/boot.txt>
    mov.l 1f, r0
    icbi @r0
    .align 2
1:  .long 0x1000
2:
#else
static inline void progress(int nr) {}
#endif
`, false, []analysisRow{{"func", "progress", "", 9, 9}}},
		{"boot header cannot hide an unclosed assembly macro", "cut.h", `#ifdef __ASSEMBLER__
.macro boot
    mov.l 1f, r0
#else
static inline void progress(int nr) {}
#endif
`, true, []analysisRow{{"func", "progress", "", 5, 5}}},
		{"boot header cannot hide an unclosed assembly operand", "cut.h", `#ifdef __ASSEMBLER__
    mov.l @(4, r0
#else
static inline void progress(int nr) {}
#endif
`, true, nil},
		{"boot header cannot hide an unclosed assembly function", "cut.h", `#ifdef __ASSEMBLER__
FUNC_START(boot)
    blr
#else
static inline void progress(int nr) {}
#endif
`, true, nil},
		{"boot header still requires a complete C arm", "cut.h", `#ifdef __ASSEMBLY__
.align 2
#else
static inline void progress(int nr) {
#endif
`, true, nil},
		{"partial assembly equate", "cut.h", "#ifdef __ASSEMBLER__\n.equ .Lreg,\n#endif", true, nil},
		{"template guard is unset before substitution", "trace.h", `#ifdef CONFIG_MON_%%MODEL_UP%%
#define CONDITIONALLY_GENERATED 1
DEFINE_EVENT(event_%%MODEL%%, %%ARGUMENTS%%);
#endif
`, false, nil},
		{"template guard still requires endif", "cut.h", "#ifdef CONFIG_MON_%%MODEL_UP%%\nDEFINE_EVENT(%%EVENT%%);\n", true, nil},
		{"unfinished template guard operand", "cut.h", "#ifdef CONFIG_MON_%%MODEL_UP%\n#endif\n", true, nil},
		{"template guard still takes exactly one operand", "cut.h", "#ifdef CONFIG_MON_%%MODEL_UP%% EXTRA\n#endif\n", true, nil},
		{"assembly directive cannot terminate a C declaration", "cut.h", "int cut(void)\n.equ .Lreg, 12\nint kept(void);", true,
			[]analysisRow{{"prototype", "kept", "", 1 + 2, 1 + 2}}},
		{"assembly alternative macro heads", "assembly.h", `#ifndef BIG_ENDIAN
.macro regs_to_64, rd, a, b
#else
.macro regs_to_64, rd, b, a
#endif
orr \rd, \a, \b
.endm
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 8, 8}}},
		{"assembly macro straddling conditional branches", "cut.h", "#if SWITCH\n.macro save reg\n#else\n.endm\n#endif", true, nil},
		{"partial assembly macro", "cut.h", "int kept(void);\n.macro save reg\n/* .endm */", true,
			[]analysisRow{{"prototype", "kept", "", 1, 1}}},
		{"partial assembly repeat", "cut.h", ".macro save reg\n.irp n, 0, 1\n.endm", true, nil},
		{"assembly macro without a name", "cut.h", ".macro\n.endm", true, nil},
		{"assembly macro cannot straddle alternatives", "cut.h", "#if SWITCH\n.macro save reg\n#else\n.endm\n#endif", true, nil},
		{"assembly does not terminate C declaration", "cut.h", "int cut(void)\n.macro save reg\n.endm\nint kept(void);", true,
			[]analysisRow{{"prototype", "kept", "", 4, 4}}},
		{"included function body", "body.c", "{ int n = 0; if (ready()) { n++; } return n; }", false, nil},
		{"included body missing brace", "body.c", "{ int n = 0; return n;", true, nil},
		{"included body missing paren", "body.c", "{ int n = f(0; return n; }", true, nil},
		{"included body missing semicolon", "body.c", "{ return n }", true, nil},
		{"included body with truncated declaration", "body.c", "{ int n }", true, nil},
		{"included body followed by truncated declaration", "body.c", "{ return 0; }\nint cut(void)", true, nil},
		{"included body with unclosed comment", "body.c", "{ return 0; /* }", true, nil},
		{"included body with unclosed quote", "body.c", "{ return \"open; }", true, nil},
		{"included body with unclosed conditional", "body.c", "{\n#if FEATURE\nreturn 0;\n}", true, nil},
		{"local member list", "layout.c", `#define fields \
  int x; \
  union { int y; char z; };
struct Layout {
  fields
};
`, false, []analysisRow{{"macro", "fields", "", 1, 2 + 1}, {"struct", "Layout", "", 4, 6}}},
		{"unbalanced local member list", "cut.c", "#define fields union { int x;\nstruct Layout { fields\n};", true,
			[]analysisRow{{"macro", "fields", "", 1, 1}, {"struct", "Layout", "", 2, 2 + 1}}},
		{"undefined local member list", "cut.c", "#define fields int x;\n#undef fields\nstruct Layout { fields\n};", true,
			[]analysisRow{{"macro", "fields", "", 1, 1}, {"struct", "Layout", "", 1 + 2, 4}}},
		{"GAS same-line macro end", "assembly.h", ".macro load reg=0 ; .endm\nint kept(void);", false,
			[]analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"GAS quoted same-line end is not a terminator", "cut.h", ".macro load reg=\"; .endm\"", true, nil},
		{"GAS same-line end cannot hide trailing tokens", "cut.h", ".macro load ; .endm int cut(", true, nil},
		{"GAS generated macro name", "assembly.h", ".macro outer name\n.macro \\name\\()_entry n\n.endm\n.endm", false, nil},
		{"GAS generated macro name requires identifier", "cut.h", ".macro outer name\n.macro \\()\n.endm\n.endm", true, nil},
		{"GAS instruction comments", "assembly.h", `.macro load reg
  ; assembler comment
  move reg, other ; don't use the stack
  # that's a separate comment
.endm
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 6, 6}}},
		{"GAS unclosed preprocessing inside macro", "cut.h", ".macro load reg\n#ifdef FEATURE\n  move reg, other\n.endm\n", true, nil},
		{"GAS duplicate else inside macro", "cut.h", ".macro load reg\n#ifdef FEATURE\n#else\n#else\n#endif\n.endm\n", true, nil},
		{"GAS unclosed quote", "cut.h", ".macro load reg\n.string \"open\n.endm", true, nil},
		{"m68k equate table", "assembly.h", `|
| assembler comment with an apostrophe: it's not a character literal
.set offset, base + 8 | trailing assembler comment
`, false, nil},
		{"m68k equate table with truncated C tail", "cut.h", "|\n.set offset, base + 8\nint cut(void)", true, nil},
		{"m68k equate without operand", "cut.h", ".set offset, base + | comment", true, nil},
		{"PA-RISC register alias", "assembly.h", ";! Register aliases\narg0: .reg %r26", false, nil},
		{"PA-RISC register alias with trailing C", "cut.h", "arg0: .reg %r26 int cut(", true, nil},
		{"PA-RISC preprocessor rejection line", "flags.h", `#ifdef __NO_PA_HDRS
PA header file -- do not include this header file for non-PA builds.
#endif
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 4, 4}}},
		{"PA-RISC rejection line cannot hide truncated C", "cut.h", `#ifdef __NO_PA_HDRS
PA header file -- do not include this header file for non-PA builds. int cut(void)
#endif
`, true, nil},
		{"assembler alternatives keep C rows", "mixed.h", `#ifndef __ASSEMBLER__
int kept(void);
#else
.globl symbol
.level 2.0w
.align 8
reg .req r7 // comment
symbol = offset(BASE)
.if LEVEL < 8
.set offset, 0
.else
.set offset, 4
.endif
#endif
`, false, []analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"assembly-only header after rejecting C inclusion", "assembly.h", `#ifndef __ASSEMBLY__
#error assembler only
#endif
THUMB( frame .req r7 )
`, false, nil},
		{"assembler conditional without close", "cut.h", "#ifdef __ASSEMBLER__\n.if FLAG\n.set flag, 1\n#endif", true, nil},
		{"assembler conditional cannot swallow C", "cut.h", "#ifdef __ASSEMBLER__\n.if FLAG\nint cut(void)\n.endif\n#endif", true, nil},
		{"assembler assignment with unclosed paren", "cut.h", "#ifdef __ASSEMBLER__\nsymbol = offset(BASE\n#else\nint cut(\n#endif", true, nil},
		{"assembler macro branches disagree", "cut.h", "#if SWITCH\n.macro first\n#else\n.rept 2\n#endif\n.endm", true, nil},
		{"assembler macro opener cannot leave a branch alone", "cut.h", "#if SWITCH\n.macro first\n#endif\n.endm", true, nil},
		{"assembly register alias cannot close C", "cut.h", "int cut(void)\nreg .req r7 // comment", true, nil},
		{"assembler and C symbol boundaries", "mixed.h", `#ifdef __ASSEMBLER__
.align ENTRY_ALIGN
SYM_CODE_START(entry)
vector = FIRST_VECTOR
.rept SIZE
 nop
.endr
SYM_CODE_END(entry)
#endif
FUNC_START(load)
 lxvd2x vs20,r2,r0
 ld r14,0(r0)
 blr
FUNC_END(load)
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 14 + 1, 14 + 1}}},
		{"assembler symbol body must be a repeat block", "cut.h", "SYM_CODE_START(entry)\n.set not_a_body, 1\nSYM_CODE_END(entry)", true, nil},
		{"assembler function name mismatch", "cut.h", "FUNC_START(load)\n blr\nFUNC_END(store)", true, nil},
		{"assembler function body cannot swallow C", "cut.h", "FUNC_START(load)\n int cut(void)\nFUNC_END(load)", true, nil},
		{"assembler function body cannot swallow an unclosed argument", "cut.h", "FUNC_START(load)\n ld r14,0(r0\nFUNC_END(load)", true, nil},
		{"assembler function requires terminator", "cut.h", "FUNC_START(load)\n blr", true, nil},
		{"nested included body with truncated declaration", "body.c", "{ if (ready()) { int n } return 0; }", true, nil},
		{"enum sentinel cannot survive local undef", "cut.h", `#ifndef ITEM
#define ITEM(arg) item_##arg,
#define LOCAL_ITEM
 enum {
#else
 enum {
#endif
ITEM(one)
#undef LOCAL_ITEM
#ifdef LOCAL_ITEM
};
#endif
`, true, []analysisRow{{"macro", "ITEM", "", 2, 2}, {"macro", "LOCAL_ITEM", "", 2 + 1, 2 + 1}}},
		{"truncated function inside the single inclusion", "cut.cc", `#ifndef HEADER_H
#define HEADER_H
#ifdef __cplusplus
extern "C" {
#endif
int inside(void)
#endif
#ifdef __cplusplus
}
#endif
`, true, []analysisRow{{"macro", "HEADER_H", "", 2, 2}}},
		{"conditional class tail defaults to the complete arm", "class.h", `class Shell {
#ifndef OMIT
 int a;
};
#else
 int b;
#endif
`, false, []analysisRow{{"class", "Shell", "", 1, 4}}},
		{"generator callback guard defaults to the complete arm", "generator.h", `namespace {
class Pass {
#ifndef OMIT_CALLBACK
    int callback() { return 1; }
};
}
#else
int factory();
#endif
`, false, []analysisRow{{"class", "Pass", "", 2, 5}, {"method", "callback", "Pass", 4, 4}}},
		{"diff hunk with an extra added line remains partial", "cut.c", "@@ -4 +4 @@\n )\n+ int extra;", true, nil},
		{"cpp arrow operator", "operator.cpp", "struct Link { Link* operator->() const { return ptr; } };", false,
			[]analysisRow{{"struct", "Link", "", 1, 1}, {"method", "operator->", "Link", 1, 1}}},
		{"partial macro invocation", "cut.h", "int ready();\nIMPORTED_DEFS(a", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}}},
		{"partial function declaration", "cut.c", "int ready();\nint cut(void)", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}}},
		{"partial namespace", "cut.hpp", "int ready();\nnamespace sample {\nint kept() { return 1; }\nclass Lost {", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}, {"func", "kept", "sample", 3, 3}}},
		{"partial raw string", "cut.cpp", "int ready();\nconst auto s = R\"x(\nint fake();", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}}},
		{"partial macro", "cut.h", "#define KEPT 1\n#define CUT \\\n", true,
			[]analysisRow{{"macro", "KEPT", "", 1, 1}}},
		{"partial comment", "cut.c", "int ready();\n/* int fake();", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}}},
		{"partial aggregate", "cut.c", "struct Cut { int x; }", true, nil},
		{"missing aggregate terminator before builtin type", "cut.c", "struct Cut { int x; }\nint kept(void);", true,
			[]analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"missing aggregate terminator before typedef name", "cut.c", "struct Cut { int x; }\nWord kept(void);", true,
			[]analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"missing aggregate terminator before pointer return", "cut.c", "struct Cut { int x; }\nWord *kept(void);", true,
			[]analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"C aggregate with trailing storage specifiers", "decls.c", `struct Entry { int value; } static const entries[] = {{1}};
int kept(void);
`, false, []analysisRow{{"struct", "Entry", "", 1, 1}, {"prototype", "kept", "", 2, 2}}},
		{"missing C aggregate terminator before static declaration", "cut.c", `struct Cut { int value; }
static int kept(void);
`, true, []analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"aggregate with function declarator", "decls.c", "struct Full { int x; }\nmake(void);\nint kept(void);", false,
			[]analysisRow{{"struct", "Full", "", 1, 2}, {"prototype", "kept", "", 3, 3}}},
		{"multiline aggregate declarators", "decls.c", "struct Full { int x; }\nvalue = {1}, *ptr;\nint kept(void);", false,
			[]analysisRow{{"struct", "Full", "", 1, 2}, {"prototype", "kept", "", 3, 3}}},
		{"default comparison", "default.cpp", "void f(bool b = 0 < 1);\nvoid kept();", false,
			[]analysisRow{{"prototype", "f", "", 1, 1}, {"prototype", "kept", "", 2, 2}}},
		{"identifier comparison and template default", "default.cpp", "void f(bool b = low < high, int n = pick<int, 2>());\nvoid kept();", false,
			[]analysisRow{{"prototype", "f", "", 1, 1}, {"prototype", "kept", "", 2, 2}}},
		{"comparisons in direct initializer", "default.cpp", "Widget value(low < high, 1 > 0);\nvoid kept();", false,
			[]analysisRow{{"prototype", "kept", "", 2, 2}}},
		{"template default with comma", "default.cpp", "void f(int n = pick<int, 2>());\nvoid kept();", false,
			[]analysisRow{{"prototype", "f", "", 1, 1}, {"prototype", "kept", "", 2, 2}}},
		{"template parameter type", "default.cpp", "void f(Box<int, 2> value);\nvoid kept();", false,
			[]analysisRow{{"prototype", "f", "", 1, 1}, {"prototype", "kept", "", 2, 2}}},
		// RS-0068, Author-approved variant A: a recovered outline uses one
		// consistent context, not every possible include or command-line setup.
		{"include preserves locally defined union guards", "layout.c", `#define FEATURE
#include <config.h>
struct Layout {
#if defined(FEATURE)
    union {
#endif
        int field;
    } value;
};
`, false, []analysisRow{{"macro", "FEATURE", "", 1, 1}, {"struct", "Layout", "", 3, 9}}},
		{"truncated local union", "cut.c", `#define FEATURE
#include <config.h>
struct Layout {
#if defined(FEATURE)
    union {
#endif
        int field;
    } value;
`, true, []analysisRow{{"macro", "FEATURE", "", 1, 1}}},
		{"default enum defines its callback and sentinel", "events.h", `#ifndef EVENTS_H
#define EVENTS_H
#include <types.h>
#ifndef ITEM
#define ITEM(arg) item_##arg,
#define LOCAL_ITEM
 enum Table {
#endif
ITEM(one)
#ifdef LOCAL_ITEM
};
#undef ITEM
#undef LOCAL_ITEM
#endif
#endif
`, false, []analysisRow{{"macro", "EVENTS_H", "", 2, 2}, {"macro", "ITEM", "", 5, 5}, {"macro", "LOCAL_ITEM", "", 6, 6}, {"enum", "Table", "", 7, 11}}},
		{"an include preserves both union flags", "layout.c", `#define FEATURE_A
#define FEATURE_B
#include <config.h>
struct Layout {
#if defined FEATURE_A || defined FEATURE_B
    union {
        int field;
#endif
    } value;
};
`, false, []analysisRow{{"macro", "FEATURE_A", "", 1, 1}, {"macro", "FEATURE_B", "", 2, 2}, {"struct", "Layout", "", 4, 10}}},
		{"pass template requires a name and defaults to execute", "pass.h", `#ifndef PASS_NAME
#error PASS_NAME required
#else
namespace {
class PASS_NAME {
#ifndef NO_GATE
    int gate() { return 1; }
#endif
#ifndef NO_EXECUTE
    int execute() { return 0; }
};
}
int make_pass() { return 0; }
#else
#define UNUSED 1
int not_selected() { return 1; }
#endif
#undef PASS_NAME
#undef NO_GATE
#undef NO_EXECUTE
#endif
`, false, []analysisRow{{"class", "PASS_NAME", "", 5, 11}, {"method", "gate", "PASS_NAME", 7, 7},
			{"method", "execute", "PASS_NAME", 10, 10}, {"func", "make_pass", "", 13, 13}}},
		{"pass template with a truncated class", "pass.h", `#ifndef PASS_NAME
#error PASS_NAME required
#else
namespace {
class PASS_NAME {
#ifndef NO_GATE
    int gate() { return 1; }
#ifndef NO_EXECUTE
    int execute() { return 0; }
#endif
#else
int make_pass() { return 1; }
#endif
#endif
`, true, nil},
		{"only consistent non-default context closes the declaration", "fallback.c", `#if FLAG
#define SELECTED 1
int selected(void) {
#elifdef FLAG
#define WRONG 1
int wrong(void) {
#endif
#if FLAG
    return 1;
#else
    if (1) {
#endif
}
`, false, []analysisRow{{"macro", "SELECTED", "", 2, 2}, {"func", "selected", "", 3, 13}}},
		{"path must be lexically complete after delimiter matching", "fallback.c", `#if FLAG
int cut(void) {
}
int incomplete(void)
#else
int kept(void) {
#endif
#if !FLAG
}
#endif
`, false, []analysisRow{{"func", "kept", "", 6, 9}}},
		{"single inclusion keeps both C++ linkage delimiters", "api.cc", `#ifndef API_H
#define API_H
#ifdef __cplusplus
extern "C" {
#endif
int inside(void);
#endif
#ifdef __cplusplus
}
#endif
`, false, []analysisRow{{"macro", "API_H", "", 2, 2}, {"prototype", "inside", "", 6, 6}}},
		{"header can require the C++ context", "guard.h", `#ifdef __cplusplus
extern "C" {
#else
#error C++ required
#endif
int inside(void);
}
`, false, []analysisRow{{"prototype", "inside", "", 6, 6}}},
		{"single inclusion cannot hide a truncated header", "cut.h", `#ifndef API_H
#define API_H
int cut(void) {
#endif
`, true, []analysisRow{{"macro", "API_H", "", 2, 2}}},
		{"parenthesized local value selects a complete path", "guard.c", `#define ENABLED (1)
#if ENABLED
int selected(void) {
#endif
}
`, false, []analysisRow{{"macro", "ENABLED", "", 1, 1}, {"func", "selected", "", 3, 5}}},
		{"locally guarded X macro item missing its delimiter", "cut.h", `#ifndef ITEM
#define ITEM(arg) item_##arg,
#define LOCAL_ITEM
 enum {
#endif
ITEM(one
#ifdef LOCAL_ITEM
};
#undef ITEM
#undef LOCAL_ITEM
#endif
`, true, []analysisRow{{"macro", "ITEM", "", 2, 2}, {"macro", "LOCAL_ITEM", "", 2 + 1, 2 + 1}}},
		{"bare assembler assignments before a closed macro", "asm.h", `first = 0
second = 1
| assembler comment
.macro save reg
 mov reg, r0
.endm
int kept(void);
`, false, []analysisRow{{"prototype", "kept", "", 7, 7}}},
		{"assembler equates still require a closed macro", "cut.h", "offset = 0\n.macro save reg\n", true, nil},
		{"assembler conditional uses a bare assignment", "asm.h", `#ifndef ASM_H
#define ASM_H
#define BEGIN .if enabled
enabled = 1
#endif
`, false, []analysisRow{{"macro", "ASM_H", "", 2, 2}, {"macro", "BEGIN", "", 2 + 1, 2 + 1}}},
		{"bare assembler assignment requires assembler context", "cut.h", "value = 1\n", true, nil},
		{"assembler conditional definition must still be in effect", "cut.h", `#define BEGIN .if enabled
#undef BEGIN
enabled = 1
`, true, []analysisRow{{"macro", "BEGIN", "", 1, 1}}},
		{"assembler assignment cannot close truncated C", "cut.h", `#define BEGIN .if enabled
int cut(void)
enabled = 1
`, true, []analysisRow{{"macro", "BEGIN", "", 1, 1}}},
		{"complete unified diff hunks are non-C text", "fixture.c", `@@ -2 +2,2 @@
 {
+  added();
@@ -10 +11 @@ function
-}
+  } /* new */
`, false, nil},
		{"unified diff hunk cannot hide a C suffix", "cut.c", "@@ -2 +2 @@\n-old();\n+newer();\nint broken(\n", true, nil},
		{"real truncated C remains partial", "cut.c", "int ready(void);\nint broken(void) {\n", true,
			[]analysisRow{{"prototype", "ready", "", 1, 1}}},
		{"empty", "empty.h", "/* no declaration */\n#include <file.h>\n", false, nil},
	} {
		t.Run(tc.name, func(t *testing.T) {
			lang := classifySource(tc.path, tc.source)
			script, err := idxlua.NewCFamily(lang)
			if err != nil {
				t.Fatal(err)
			}
			for _, shift := range []int{0, 2} {
				// Keep a leading BOM at byte zero when checking shifted positions.
				source := strings.Repeat("\n", shift) + tc.source
				if tail, ok := strings.CutPrefix(tc.source, "\uFEFF"); ok {
					source = "\uFEFF" + strings.Repeat("\n", shift) + tail
				}
				want := slices.Clone(tc.want)
				for i := range want {
					want[i].start += shift
					want[i].end += shift
				}
				raw, err := script.Analyze(t.Context(), source)
				if err != nil {
					t.Fatal(err)
				}
				got, err := decodeAnalysis(raw, lang, countLines([]byte(source)), idxlua.MaxReplyBytes, idxlua.MaxRows)
				if err != nil || got.partial != tc.partial || !slices.Equal(got.rows, want) {
					t.Fatalf("shift %d: got %+v, %v; want partial=%v, rows=%+v", shift, got, err, tc.partial, want)
				}
			}
		})
	}
}

func TestCFamilyDiffRefsAndTruncatedC(t *testing.T) {
	root := t.TempDir()
	t.Setenv("WEIDX_CACHE", t.TempDir())
	writeFile(t, root, "fixture.c", "@@ -20 +20 @@\n-old_call();\n+fixture_marker();\n")
	if _, err := Build(root); err != nil {
		t.Fatalf("build with diff fixture: %v", err)
	}
	if resp, err := Run(root, "sym", "fixture_marker", DefaultLimit); err != nil || resp.Count != 0 {
		t.Fatalf("diff fixture must not yield declarations: response=%+v, err=%v", resp, err)
	}
	if resp, err := Run(root, "refs", "fixture_marker", DefaultLimit); err != nil || len(resp.Hits) != 1 ||
		resp.Hits[0].Path != "fixture.c" || resp.Hits[0].Line != 2+1 {
		t.Fatalf("diff text missing from refs: response=%+v, err=%v", resp, err)
	}
	writeFile(t, root, "broken.c", "int kept(void);\nint broken(void) {\n")
	if resp, err := Run(root, "sym", "kept", DefaultLimit); !errors.Is(err, ErrPartial) || len(resp.Hits) != 0 {
		t.Fatalf("truncated C must block structural queries: response=%+v, err=%v", resp, err)
	}
}

func TestCFamilyAnalyzerLimits(t *testing.T) {
	if _, err := idxlua.NewCFamily("unknown"); err == nil {
		t.Fatal("unknown language accepted")
	}
	script, err := idxlua.NewCFamily("c")
	if err != nil {
		t.Fatal(err)
	}
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if raw, err := script.Analyze(ctx, "int kept(void);"); !errors.Is(err, context.Canceled) || len(raw) != 0 {
		t.Fatalf("cancelled call returned %d bytes, error %v", len(raw), err)
	}
	for _, tc := range []struct{ source, reason string }{
		{strings.Repeat("x", MaxSourceBytes+1), "source size limit"},
		{strings.Repeat("(", 4097), "delimiter nesting limit"},
	} {
		if raw, err := script.Analyze(t.Context(), tc.source); err == nil || len(raw) != 0 || !strings.Contains(err.Error(), tc.reason) {
			t.Fatalf("wanted %s, got %d bytes, error %v", tc.reason, len(raw), err)
		}
	}
	// Check that both the old lexer budget and the new nesting boundary are accepted.
	source := strings.Repeat(";", 100001) + strings.Repeat("(", 4096) + strings.Repeat(")", 4096) + ";int kept(void);"
	raw, err := script.Analyze(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := decodeAnalysis(raw, "c", 1, idxlua.MaxReplyBytes, idxlua.MaxRows)
	if err != nil || reply.partial || !slices.Equal(reply.rows, []analysisRow{{"prototype", "kept", "", 1, 1}}) {
		t.Fatalf("valid call after failures returned %+v, %v", reply, err)
	}
}

func TestCFamilyAnalyzerScopeLimit(t *testing.T) {
	script, err := idxlua.NewCFamily("c-family")
	if err != nil {
		t.Fatal(err)
	}
	// Generated and self-test C headers can have over 64 aggregate scopes.
	const limit = 80
	for _, n := range []int{66, limit, limit + 1} {
		source := strings.Repeat("struct Nested {\n", n) + "int leaf;\n" + strings.Repeat("};\n", n)
		raw, err := script.Analyze(t.Context(), source)
		if n > limit {
			if raw != nil || err == nil || !strings.Contains(err.Error(), "scope nesting limit") {
				t.Fatalf("scope depth %d: got %d bytes, %v", n, len(raw), err)
			}
			continue
		}
		if err != nil {
			t.Fatalf("scope depth %d: %v", n, err)
		}
		reply, err := decodeAnalysis(raw, "c-family", 2*n+1, maxAnalysisReplyBytes, maxAnalysisRows)
		if err != nil || reply.partial || len(reply.rows) != n {
			t.Fatalf("scope depth %d: decoded %d rows, partial=%v, error %v", n, len(reply.rows), reply.partial, err)
		}
	}
}

func TestCFamilyAnalyzerLargeHeader(t *testing.T) {
	// Generated Linux headers can contain nearly 200,000 macro declarations.
	// The race detector multiplies the per-row Lua VM cost ~8 times, so the
	// race build keeps the same boundary checks on a bounded row count
	// instead of exceeding the analyzer time limit (BUG-0181).
	rows := 194444
	if testRaceEnabled {
		rows = 50000
	}
	source := strings.Repeat("#define MASK 0x0000ff00L\n", rows-1) + "#define LAST_MASK 1\n"
	script, err := idxlua.NewCFamily("c-family")
	if err != nil {
		t.Fatal(err)
	}
	raw, err := script.Analyze(t.Context(), source)
	if err != nil {
		t.Fatal(err)
	}
	reply, err := decodeAnalysis(raw, "c-family", rows, maxAnalysisReplyBytes, maxAnalysisRows)
	if err != nil || reply.partial || len(reply.rows) != rows {
		t.Fatalf("large header: decoded %d rows, partial=%v, error %v", len(reply.rows), reply.partial, err)
	}
	if reply.rows[0] != (analysisRow{"macro", "MASK", "", 1, 1}) ||
		reply.rows[rows-1] != (analysisRow{"macro", "LAST_MASK", "", rows, rows}) {
		t.Fatal("large header lost or reordered boundary declarations")
	}
}

// EOF: "cfamily_analyzer_test.go"
