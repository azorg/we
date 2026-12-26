// File: "probe_test.go"

package config

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestProbeEndpoint(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()
	if ok, detail := ProbeEndpoint(srv.URL); !ok || !strings.Contains(detail, "200") {
		t.Errorf("probe ok = %v %q", ok, detail)
	}
	bad := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusInternalServerError)
	}))
	defer bad.Close()
	if ok, detail := ProbeEndpoint(bad.URL); ok || !strings.Contains(detail, "500") {
		t.Errorf("probe 500 = %v %q", ok, detail)
	}
	if ok, detail := ProbeEndpoint("not-a-url"); ok || detail != "invalid base-url" {
		t.Errorf("probe invalid = %v %q", ok, detail)
	}
}

// EOF: "probe_test.go"
