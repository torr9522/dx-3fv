package handler

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestCheckTunnelNodePortAvailabilityAndAutoPick(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "tunnel_port.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	db := r.DB()

	db.Create(&model.Node{ID: 2, Name: "QHIX2-前海NAT", ServerIP: "203.0.113.20", Port: "38001-38099", Status: 1, Role: repo.NodeRoleIX})
	db.Create(&model.Tunnel{ID: 1, Name: "Existing-Tunnel", Type: 2, Status: 1})
	db.Create(&model.ChainTunnel{TunnelID: 1, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38051, Valid: true}})
	db.Create(&model.IXPortResource{PoolID: 2, NodeID: 2, PublicIP: "203.0.113.20", PublicPort: 38055, InternalPort: 38055, Excluded: true})
	db.Create(&model.IXPortLease{PoolID: 2, ResourceID: 1, NodeID: 2, InternalPort: 38010, Protocol: "tcp", LeaseKey: "k-38010", OwnerType: "ix_route", OwnerID: 1, State: "active"})
	db.Create(&model.ForwardPort{ForwardID: 99, NodeID: 2, Port: 38011})

	// 1. Out of allowed range (SSH 38000)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38000, 0); err == nil || !strings.Contains(err.Error(), "超出") {
		t.Fatalf("expected range rejection for 38000, got %v", err)
	}
	// 2. Occupied by another tunnel (38051)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38051, 0); err == nil || !strings.Contains(err.Error(), "其他隧道") {
		t.Fatalf("expected tunnel collision for 38051, got %v", err)
	}
	// 3. Allowed when editing same tunnel (excludeTunnelID=1)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38051, 1); err != nil {
		t.Fatalf("expected self-port 38051 allowed on edit, got %v", err)
	}
	// 4. Excluded NAT port (38055)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38055, 0); err == nil || !strings.Contains(err.Error(), "保留或排除") {
		t.Fatalf("expected excluded rejection for 38055, got %v", err)
	}
	// 5. Active multiport lease (38010)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38010, 0); err == nil || !strings.Contains(err.Error(), "租约") {
		t.Fatalf("expected lease rejection for 38010, got %v", err)
	}
	// 6. Forward port collision (38011)
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38011, 0); err == nil || !strings.Contains(err.Error(), "转发") {
		t.Fatalf("expected forward collision for 38011, got %v", err)
	}
	// 7. Free port (38052) accepted
	if err := r.CheckTunnelNodePortAvailabilityTx(db, 2, 38052, 0); err != nil {
		t.Fatalf("expected 38052 available, got %v", err)
	}
	// 8. Auto-pick skips all busy/excluded ports
	for i := 0; i < 30; i++ {
		allocated := map[int64]int{}
		picked, err := r.PickRandomNodePortTx(db, 2, allocated, 0)
		if err != nil {
			t.Fatalf("PickRandomNodePortTx failed: %v", err)
		}
		if picked == 38000 || picked == 38051 || picked == 38055 || picked == 38010 || picked == 38011 {
			t.Fatalf("auto-pick returned forbidden/occupied port %d", picked)
		}
	}
}
