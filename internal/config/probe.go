// File: "probe.go"

package config

import (
	"fmt"
	"net/http"
	"net/url"
	"os"
	"strings"
)

// ProbeEndpoint performs a short unauthenticated HTTP GET against baseURL and
// reports reachability without sending credentials. It is used by the setup
// wizard connection check (REQ-CFG-007).
func ProbeEndpoint(baseURL string) (bool, string) {
	base := strings.TrimSpace(baseURL)
	if base == "" {
		return false, "empty base-url"
	}
	u, err := url.Parse(base)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return false, "invalid base-url"
	}
	if v := strings.ToLower(strings.TrimSpace(os.Getenv("WE_OFFLINE"))); v == "1" || v == "true" || v == "yes" || v == "on" {
		if !strings.EqualFold(u.Hostname(), "localhost") && u.Hostname() != "127.0.0.1" && u.Hostname() != "::1" {
			return false, "offline"
		}
	}
	client := &http.Client{Timeout: ProbeTimeout}
	resp, err := client.Get(base)
	if err != nil {
		return false, "unreachable"
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode >= ProbeServerErrorMin {
		return false, fmt.Sprintf("HTTP %d", resp.StatusCode)
	}
	return true, fmt.Sprintf("HTTP %d", resp.StatusCode)
}

// EOF: "probe.go"
