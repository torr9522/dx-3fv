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

func TestSchema12UpgradeCreatesHealthAndLivenessTables(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "schema-12-health.db")
	r, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open initial database: %v", err)
	}
	if err := r.DB().Migrator().DropTable(&model.BusinessHealth{}, &model.NodeLiveness{}); err != nil {
		t.Fatalf("remove v13 tables: %v", err)
	}
	if err := r.DB().Exec("UPDATE schema_version SET version = 12").Error; err != nil {
		t.Fatalf("set schema 12: %v", err)
	}
	if err := r.Close(); err != nil {
		t.Fatalf("close schema 12 database: %v", err)
	}

	upgraded, err := Open(dbPath)
	if err != nil {
		t.Fatalf("upgrade schema 12 database: %v", err)
	}
	t.Cleanup(func() { _ = upgraded.Close() })
	if !upgraded.DB().Migrator().HasTable(&model.BusinessHealth{}) || !upgraded.DB().Migrator().HasTable(&model.NodeLiveness{}) {
		t.Fatal("schema 12 upgrade did not create both v13 state tables")
	}
	var version int
	if err := upgraded.DB().Raw("SELECT version FROM schema_version LIMIT 1").Scan(&version).Error; err != nil {
		t.Fatalf("read upgraded schema version: %v", err)
	}
	if currentSchemaVersion < 16 {
		t.Fatalf("release schema target=%d, want >= 16", currentSchemaVersion)
	}
	if version != currentSchemaVersion {
		t.Fatalf("schema version=%d, want %d", version, currentSchemaVersion)
	}
}
