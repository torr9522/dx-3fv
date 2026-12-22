package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
)

func TestFullPoolSkipsAlreadyLeasedPorts(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	node := &model.Node{Name: "gz2", Secret: "s1", Port: "10000-65535", Status: 1}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatal(err)
	}
	pool := &model.IXPortPool{NodeID: node.ID, Name: "full", Kind: IXPoolKindFull, Status: 1}
	if err := r.CreateIXPortPool(pool); err != nil {
		t.Fatal(err)
	}
	first, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: pool.ID, RequestedPort: 10000, Protocols: []string{"tcp", "udp"},
		OwnerType: "ix_route_entry", OwnerID: 1, Manual: true,
	})
	if err != nil || first.Resource.InternalPort != 10000 {
		t.Fatalf("initial lease failed: %v", err)
	}
	if err := r.DB().Model(&model.IXPortPool{}).Where("id = ?", pool.ID).Update("next_port", 10000).Error; err != nil {
		t.Fatal(err)
	}
	second, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: pool.ID, AutoMinPort: 10000, Protocols: []string{"tcp", "udp"},
		OwnerType: "ix_route_entry", OwnerID: 2,
	})
	if err != nil {
		t.Fatalf("full pool falsely failed when NextPort hit leased port: %v", err)
	}
	if second.Resource.InternalPort == 10000 {
		t.Fatalf("allocated duplicate leased port 10000")
	}
}

func TestUsedPortSetIncludesActiveIXPortLeases(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	node := &model.Node{Name: "gz2", Secret: "s2", Port: "12000-12005", Status: 1}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatal(err)
	}
	pool := &model.IXPortPool{NodeID: node.ID, Name: "full", Kind: IXPoolKindFull, Status: 1}
	if err := r.CreateIXPortPool(pool); err != nil {
		t.Fatal(err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{
		PoolID: pool.ID, RequestedPort: 12001, Protocols: []string{"tcp"},
		OwnerType: "ix_route_entry", OwnerID: 10, Manual: true,
	}); err != nil {
		t.Fatal(err)
	}
	err = r.DB().Transaction(func(tx *gorm.DB) error {
		used, err := r.usedPortSetTx(tx, node.ID, 0, 0)
		if err != nil {
			return err
		}
		if !used[12001] {
			t.Fatalf("expected active IXPortLease port 12001 in usedPortSetTx, got %v", used)
		}
		_, selErr := r.selectForwardPortTx(tx, []int64{node.ID}, 12001, 0, false)
		if selErr == nil {
			t.Fatalf("expected selectForwardPortTx to reject IX-leased port 12001")
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
}
