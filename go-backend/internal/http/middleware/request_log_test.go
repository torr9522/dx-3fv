package middleware

import "testing"

func TestDX3FV0159_RequestLogNoiseReduction(t *testing.T) {
	t.Setenv("DX3FV_VERBOSE_LOG", "")
	if shouldLogHTTPRequest("/flow/upload", 200) {
		t.Fatalf("expected routine 200 /flow/upload suppressed by default")
	}
	if shouldLogHTTPRequest("/flow/config", 200) {
		t.Fatalf("expected routine 200 /flow/config suppressed by default")
	}
	if !shouldLogHTTPRequest("/flow/upload", 500) {
		t.Fatalf("expected error 500 /flow/upload to remain logged")
	}
	if !shouldLogHTTPRequest("/api/v1/forward/create", 200) {
		t.Fatalf("expected mutating API request to be logged")
	}
	for _, quietPath := range []string{"/api/v1/config/list", "/api/v1/node/list", "/api/v1/forward/list", "/api/v1/ix-route/list", "/api/v1/business-health/list", "/system-info"} {
		if shouldLogHTTPRequest(quietPath, 200) {
			t.Fatalf("expected routine 200 polling path %s to be suppressed by default", quietPath)
		}
		if !shouldLogHTTPRequest(quietPath, 500) {
			t.Fatalf("expected error status on %s to still be logged", quietPath)
		}
	}
	t.Setenv("DX3FV_VERBOSE_LOG", "1")
	if !shouldLogHTTPRequest("/flow/upload", 200) {
		t.Fatalf("expected verbose mode to log /flow/upload")
	}
}

func TestDX3FV0168_SystemInfoWebSocketNotLoggedAsSlow(t *testing.T) {
	t.Setenv("DX3FV_VERBOSE_LOG", "")
	if shouldLogHTTPRequest("/system-info", 200) {
		t.Fatalf("expected 200 /system-info suppressed")
	}
	if !shouldLogHTTPRequest("/system-info", 401) {
		t.Fatalf("expected 401 /system-info logged")
	}
}
