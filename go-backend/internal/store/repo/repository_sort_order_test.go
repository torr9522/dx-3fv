package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestDX3FV0155_DeterministicCreationTimeSorting(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "sort.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	// Insert forwards with intentionally scrambled inx and tied created_time
	rows := []model.Forward{
		{ID: 10, UserID: 1, UserName: "admin", Name: "later", TunnelID: 0, RemoteAddr: "203.0.113.1:443", CreatedTime: 2000, UpdatedTime: 2000, Status: 1, Inx: 1},
		{ID: 12, UserID: 1, UserName: "admin", Name: "tie-b", TunnelID: 0, RemoteAddr: "203.0.113.1:443", CreatedTime: 1000, UpdatedTime: 1000, Status: 1, Inx: 2},
		{ID: 11, UserID: 1, UserName: "admin", Name: "tie-a", TunnelID: 0, RemoteAddr: "203.0.113.1:443", CreatedTime: 1000, UpdatedTime: 1000, Status: 1, Inx: 99},
	}
	for i := range rows {
		if err := r.DB().Create(&rows[i]).Error; err != nil {
			t.Fatal(err)
		}
	}
	listed, err := r.ListForwards()
	if err != nil {
		t.Fatal(err)
	}
	if len(listed) != 3 {
		t.Fatalf("expected 3 forwards, got %d", len(listed))
	}
	gotIDs := []int64{listed[0]["id"].(int64), listed[1]["id"].(int64), listed[2]["id"].(int64)}
	wantIDs := []int64{11, 12, 10}
	for i := range wantIDs {
		if gotIDs[i] != wantIDs[i] {
			t.Fatalf("ListForwards order=%v, want %v (created_time ASC, id ASC)", gotIDs, wantIDs)
		}
	}
}
