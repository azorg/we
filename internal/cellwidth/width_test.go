// File: "width_test.go"

package cellwidth

import "testing"

func TestProfiles(t *testing.T) {
	t.Cleanup(func() { SetProfile(Profile{}) })
	SetProfile(Profile{})
	if got := StringWidth("⚠️"); got != 2 {
		t.Fatalf("default warning = %d", got)
	}
	SetProfile(Profile{IgnoreVariationSelector16: true, AdditiveZWJ: true, AdditiveModifiers: true})
	for s, want := range map[string]int{"⚠️": 1, "⚠": 1, "✅": 2, "🖥️": 1, "🏳️‍🌈": 3, "👩‍💻": 4, "👍🏽": 4, "🇯🇵": 2} {
		if got := StringWidth(s); got != want {
			t.Errorf("legacy profile %q = %d, want %d", s, got, want)
		}
	}
	SetProfile(Profile{AdditiveZWJ: true})
	for s, want := range map[string]int{"⚠️": 2, "👩‍💻": 4, "👍🏽": 2, "🏳️‍🌈": 4} {
		if got := StringWidth(s); got != want {
			t.Errorf("kitty profile %q = %d, want %d", s, got, want)
		}
	}
}

// EOF: "width_test.go"
