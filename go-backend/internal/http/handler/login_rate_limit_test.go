package handler

import (
	"testing"
	"time"
)

func TestLoginFailureRateLimiterWindowAndClear(t *testing.T) {
	h := New(nil, "secret")
	base := time.Now()
	for i := 0; i < loginRateLimitMaxFailures; i++ {
		if h.isLoginRateLimited("198.51.100.1", base) {
			t.Fatalf("rate limited too early at %d", i)
		}
		h.recordLoginFailure("198.51.100.1", base)
	}
	if !h.isLoginRateLimited("198.51.100.1", base.Add(time.Minute)) {
		t.Fatalf("expected IP to be rate limited after %d failures", loginRateLimitMaxFailures)
	}
	if h.isLoginRateLimited("198.51.100.1", base.Add(loginRateLimitWindow+time.Second)) {
		t.Fatalf("expected rate limit to expire after window")
	}
	h.recordLoginFailure("198.51.100.2", base)
	h.clearLoginFailures("198.51.100.2")
	if h.isLoginRateLimited("198.51.100.2", base) {
		t.Fatalf("expected cleared IP not rate limited")
	}
}
