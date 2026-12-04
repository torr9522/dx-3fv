package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestSaveBusinessHealthIfNewerRejectsStaleGeneration(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "business-health.db"))
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	newer := &model.BusinessHealth{
		BusinessType: "forward", BusinessID: 10, Status: "healthy",
		DetailsJSON: "[]", Generation: 20, CheckedTime: 2000,
		CreatedTime: 2000, UpdatedTime: 2000,
	}
	updated, err := r.SaveBusinessHealthIfNewer(newer)
	if err != nil || !updated {
		t.Fatalf("save newer: updated=%v err=%v", updated, err)
	}
	stale := *newer
	stale.Status = "timeout"
	stale.Generation = 10
	stale.CheckedTime = 1000
	updated, err = r.SaveBusinessHealthIfNewer(&stale)
	if err != nil {
		t.Fatalf("save stale: %v", err)
	}
	if updated {
		t.Fatal("stale generation was accepted")
	}
	stored, err := r.GetBusinessHealth("forward", 10)
	if err != nil {
		t.Fatalf("get: %v", err)
	}
	if stored == nil || stored.Status != "healthy" || stored.Generation != 20 {
		t.Fatalf("stored = %#v", stored)
	}
}
