package service

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"
	"time"
)

func TestPostJSONWithFallbackRedactsSecretInErrors(t *testing.T) {
	origDo := reportDo
	defer func() { reportDo = origDo }()

	secretVal := "super-secret-node-token-987654"
	reportDo = func(_ context.Context, _ *http.Request, _ time.Duration) (*http.Response, error) {
		return nil, errors.New("502 Bad Gateway")
	}

	var pref string
	ok, err := postJSONWithFallback(
		context.Background(),
		[]string{
			"https://panel.example.com/flow/upload?secret=" + secretVal,
			"http://panel.example.com/flow/upload?secret=" + secretVal,
		},
		[]byte(`{}`),
		"test-agent",
		time.Second,
		&pref,
		nil,
	)
	if ok || err == nil {
		t.Fatalf("expected failure, got ok=%v err=%v", ok, err)
	}
	if strings.Contains(err.Error(), secretVal) {
		t.Fatalf("secret leaked in error message: %s", err.Error())
	}
	if !strings.Contains(err.Error(), "secret=%2A%2A%2A") && !strings.Contains(err.Error(), "secret=***") {
		t.Fatalf("expected redacted secret placeholder in error: %s", err.Error())
	}
}
