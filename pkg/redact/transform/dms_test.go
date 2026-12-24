// File: "dms_test.go"

package transform

import "testing"

func Test_ApplyDMSAtDegreeLimits(t *testing.T) {
	const input = `12° 34′ 56,78″ N; 123° 45' 06.7" W`
	for _, tc := range []struct {
		name string
		seq  int
		want string
	}{
		{"longitude_180_west", 16, `19° 10′ 12,68″ N; 180° 00' 00.0" W`},
		{"latitude_90_north", 46, `90° 00′ 00,00″ N; 107° 17' 11.3" W`},
	} {
		t.Run(tc.name, func(t *testing.T) {
			got, err := Apply(Rule{Kind: KindGeo}, input, Context{Seq: tc.seq})
			// At the degree limit, minutes and seconds must be zero without changing the format.
			if err != nil || got != tc.want {
				t.Errorf("Apply geo with Seq %d = (%q, %v), want (%q, nil)", tc.seq, got, err, tc.want)
			}
		})
	}
}

// EOF: "dms_test.go"
