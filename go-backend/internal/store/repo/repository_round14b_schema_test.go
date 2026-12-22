package repo

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestRound14BSchemaIncompatibilityGuard(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "test_guard.db")
	r, err := Open(dbPath)
	if err != nil {
		t.Fatalf("open clean sqlite: %v", err)
	}
	defer r.Close()

	// Verify flavor recorded and node_takeover_task absent
	if r.DB().Migrator().HasTable("node_takeover_task") {
		t.Fatalf("Round 14B must NOT create node_takeover_task")
	}
	if r.DB().Migrator().HasColumn("node", "agent_epoch") || r.DB().Migrator().HasColumn("node", "sync_pending") {
		t.Fatalf("Round 14B must NOT create takeover columns on node")
	}

	// Simulate an archived cancelled takeover DB by creating node_takeover_task
	if err := r.DB().Exec("CREATE TABLE node_takeover_task (id INTEGER PRIMARY KEY)").Error; err != nil {
		t.Fatalf("create dummy table: %v", err)
	}
	err = migrateRound14BSchema(r.DB())
	if err == nil || !strings.Contains(err.Error(), "incompatible schema 21") {
		t.Fatalf("expected incompatibility guard error, got: %v", err)
	}
}
