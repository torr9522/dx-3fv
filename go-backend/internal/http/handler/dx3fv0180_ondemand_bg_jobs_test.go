package handler

import (
	"context"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/health"
	"go-backend/internal/store/repo"
)

func TestOnDemandBackgroundJobsSkipIdleCommercialAndEmptyScans(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	// Seed an orphan node_liveness row and verify startup init cleans it up.
	if err := r.DB().Exec(`INSERT INTO node_liveness(node_id, state, generation, created_time, updated_time) VALUES (9999, 'online', 1, 1000, 1000)`).Error; err != nil {
		t.Fatalf("seed orphan liveness: %v", err)
	}
	if err := r.InitializeLocalNodeLiveness(time.Now().UnixMilli()); err != nil {
		t.Fatalf("init liveness: %v", err)
	}
	var orphanCount int64
	if err := r.DB().Raw(`SELECT COUNT(*) FROM node_liveness WHERE node_id = 9999`).Scan(&orphanCount).Error; err != nil {
		t.Fatalf("count orphan: %v", err)
	}
	if orphanCount != 0 {
		t.Fatalf("expected orphan node_liveness cleaned up, got %d", orphanCount)
	}

	// License job exits immediately when no commercial license_key is set.
	h := New(r, "test-jwt-secret")
	h.jobsWG.Add(1)
	done := make(chan struct{})
	go func() {
		h.runValidateLicenseJob(context.Background())
		close(done)
	}()
	select {
	case <-done:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected runValidateLicenseJob to exit immediately when no license_key is configured")
	}

	// Health checker sleeps cleanly when 0 monitors exist and wakes on NotifyChanged + exits cleanly on cancel.
	checker := health.NewChecker(r, nil)
	ctx, cancel := context.WithCancel(context.Background())
	cDone := make(chan struct{})
	go func() {
		checker.Start(ctx)
		close(cDone)
	}()
	time.Sleep(50 * time.Millisecond)
	checker.NotifyChanged()
	cancel()
	select {
	case <-cDone:
	case <-time.After(2 * time.Second):
		t.Fatalf("expected on-demand health.Checker to stop cleanly")
	}
}
