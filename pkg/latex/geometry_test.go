// File: "geometry_test.go"

package latex

import "testing"

func TestTerminalCellGeometry(t *testing.T) {
	if RuneWidth('✅') != 2 || VisibleWidth("✅👩‍💻👍🏽") != 6 || VisibleWidth("🖥") != 1 {
		t.Fatal("inconsistent math text width")
	}
}

// EOF: "geometry_test.go"
