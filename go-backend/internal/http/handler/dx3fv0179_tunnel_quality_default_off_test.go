package handler

import (
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/store/repo"
)

func TestTunnelQualityMonitoringDisabledByDefaultAndReversible(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	h := New(r, "test-jwt-secret")
	if h.isTunnelQualityMonitoringEnabled() {
		t.Fatalf("expected tunnel quality monitoring disabled by default in personal mode")
	}

	now := time.Now().UnixMilli()
	if err := r.UpsertConfig(monitorTunnelQualityEnabledConfigKey, "true", now); err != nil {
		t.Fatalf("upsert config: %v", err)
	}
	if !h.isTunnelQualityMonitoringEnabled() {
		t.Fatalf("expected tunnel quality monitoring enabled when explicitly configured true")
	}

	if err := r.UpsertConfig(monitorTunnelQualityEnabledConfigKey, "false", now+1); err != nil {
		t.Fatalf("upsert config false: %v", err)
	}
	if h.isTunnelQualityMonitoringEnabled() {
		t.Fatalf("expected tunnel quality monitoring disabled when configured false")
	}
}
