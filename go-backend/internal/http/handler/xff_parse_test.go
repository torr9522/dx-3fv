package handler

import "testing"

func TestParseForwardedForSkipsTrustedProxiesFromRight(t *testing.T) {
	ip := parseForwardedFor("1.2.3.4, 203.0.113.9, 127.0.0.1, 10.0.0.2")
	if ip == nil || ip.String() != "203.0.113.9" {
		t.Fatalf("expected 203.0.113.9, got %v", ip)
	}
}
