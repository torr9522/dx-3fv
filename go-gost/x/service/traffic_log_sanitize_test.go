package service

import (
	"errors"
	"net/url"
	"strings"
	"testing"
	"time"
)

func TestSanitizeReportErrorRedactsURLSecret(t *testing.T) {
	rawSecret := "super-secret-node-token-998877"
	uErr := &url.Error{
		Op:  "Post",
		URL: "https://panel.example.com/flow/upload?secret=" + rawSecret + "&foo=1",
		Err: errors.New("dial tcp 127.0.0.1:443: connect: connection refused"),
	}
	got := sanitizeReportError(uErr)
	if strings.Contains(got, rawSecret) {
		t.Fatalf("raw secret leaked in sanitized error: %s", got)
	}
	if !strings.Contains(got, "connection refused") {
		t.Fatalf("expected underlying cause preserved, got: %s", got)
	}

	plain := errors.New(`failed POST https://a.example/flow/upload?secret=` + rawSecret + `&token=tok123`)
	gotPlain := sanitizeReportError(plain)
	if strings.Contains(gotPlain, rawSecret) || strings.Contains(gotPlain, "tok123") {
		t.Fatalf("raw secret/token leaked in plain error: %s", gotPlain)
	}
}

func TestOutboxErrorLogThrottlingAggregatesRepeatedErrors(t *testing.T) {
	mgr := &GlobalTrafficManager{}
	err := errors.New("dial tcp 127.0.0.1:1: connect: connection refused")

	mgr.logOutboxUploadFailure(err)
	if !mgr.inOutboxErrorState || mgr.suppressedOutboxErrors != 0 {
		t.Fatalf("expected first error logged immediately with 0 suppressed, got state=%v suppressed=%d", mgr.inOutboxErrorState, mgr.suppressedOutboxErrors)
	}
	mgr.logOutboxUploadFailure(err)
	mgr.logOutboxUploadFailure(err)
	if mgr.suppressedOutboxErrors != 2 {
		t.Fatalf("expected 2 suppressed duplicate errors within throttle window, got %d", mgr.suppressedOutboxErrors)
	}
	// Simulate throttle interval elapsed
	mgr.lastOutboxErrAt = time.Now().Add(-outboxErrorLogThrottleInterval - time.Second)
	mgr.logOutboxUploadFailure(err)
	if mgr.suppressedOutboxErrors != 0 {
		t.Fatalf("expected suppressed counter reset after throttle summary, got %d", mgr.suppressedOutboxErrors)
	}
	mgr.logOutboxUploadRecovered()
	if mgr.inOutboxErrorState {
		t.Fatalf("expected error state cleared on recovery")
	}
}
