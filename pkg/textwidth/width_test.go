// File: "width_test.go"

package textwidth

import (
	"strconv"
	"strings"
	"testing"
)

func TestGeometry(t *testing.T) {
	for _, s := range []string{"✅", "⚠️", "1️⃣", "👍🏽", "🇯🇵", "👩‍💻", "가"} {
		if Width(s) != 2 || RuneIndex(s+"X", 1) != 0 || RuneIndex(s+"X", 2) != len([]rune(s)) {
			t.Errorf("bad geometry for %q", s)
		}
	}
	if got := Width("A\tB"); got != 6 {
		t.Errorf("tab width = %d", got)
	}
	if got := strings.Join(Wrap("中文。测试", 4), "|"); got != "中|文。|测试" {
		t.Errorf("CJK punctuation: %q", got)
	}
	for _, s := range []string{"A" + string(rune(27)) + "B", "abc" + string(rune(27)) + "[", strings.Repeat("x", 131072)} {
		if got := strings.Join(Wrap(s, 1), ""); got != s {
			t.Fatalf("lost content: %d / %d", len(got), len(s))
		}
	}
}

func BenchmarkLongToken(b *testing.B) {
	for _, n := range []int{8192, 32768, 131072} {
		b.Run("x"+strconv.Itoa(n), func(b *testing.B) {
			s := strings.Repeat("x", n)
			b.SetBytes(int64(n))
			for b.Loop() {
				Wrap(s, 78)
			}
		})
	}
}

// EOF: "width_test.go"
