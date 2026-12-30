// File: "limits_overflow_test.go"

package llm

import (
	"errors"
	"testing"
)

func TestIsContextOverflow(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"nil", nil, false},
		{"400 context length", &HTTPError{StatusCode: 400, Body: "context length exceeded"}, true},
		{"400 context limit", &HTTPError{StatusCode: 400, Body: "prompt is 10 tokens, context limit is 8"}, true},
		{"413 too many tokens", &HTTPError{StatusCode: 413, Body: "too many tokens"}, true},
		{"422 max context", &HTTPError{StatusCode: 422, Body: "maximum context length exceeded"}, true},
		{"500 context window not overflow candidate", &HTTPError{StatusCode: 500, Body: "context window exceeded"}, false},
		{"generic marker", errors.New("provider: prompt is too long"), true},
		{"unrelated", errors.New("connection refused"), false},
	}
	for _, tc := range cases {
		if got := IsContextOverflow(tc.err); got != tc.want {
			t.Errorf("%s: IsContextOverflow = %v, want %v", tc.name, got, tc.want)
		}
	}
}

// EOF: "limits_overflow_test.go"
