// File: "geometry_test.go"

package mermaid

import "testing"

func TestLabelGeometry(t *testing.T) {
	for _, s := range []string{"가", "👩‍💻", "👍🏽", "🇯🇵", "✅"} {
		got := measured(s)
		if len(got) != 1 || got[0].width != 2 || got[0].text != s {
			t.Errorf("cluster %q: %+v", s, got)
		}
	}
}

// EOF: "geometry_test.go"
