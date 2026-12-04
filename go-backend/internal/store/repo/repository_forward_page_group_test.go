package repo

import (
	"errors"
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestForwardPageGroupMigrationBackfillsStableIdentities(t *testing.T) {
	path := filepath.Join(t.TempDir(), "forward-page-groups.db")
	r, err := Open(path)
	if err != nil {
		t.Fatal(err)
	}
	now := int64(1000)
	for _, value := range []interface{}{
		&model.Node{ID: 10, Name: "GZ old", Secret: "gz", ServerIP: "127.0.0.1", Port: "30000", Status: 1, CreatedTime: now},
		&model.Node{ID: 11, Name: "IX old", Secret: "ix", ServerIP: "127.0.0.2", Port: "30001", Status: 1, CreatedTime: now},
		&model.Tunnel{ID: 20, Name: "GZ to IX old", Type: 2, Protocol: "tls", Flow: 1, TrafficRatio: 1, Status: 1, CreatedTime: now, UpdatedTime: now},
		&model.ChainTunnel{TunnelID: 20, ChainType: "1", NodeID: 10},
		&model.ChainTunnel{TunnelID: 20, ChainType: "2", NodeID: 11},
		&model.Forward{ID: 30, UserID: 1, UserName: "admin", Name: "direct", TunnelID: 0, RemoteAddr: "127.0.0.1:80", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		&model.ForwardPort{ForwardID: 30, NodeID: 10, Port: 20000},
		&model.Forward{ID: 31, UserID: 1, UserName: "admin", Name: "tunnel", TunnelID: 20, RemoteAddr: "127.0.0.1:81", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
	} {
		if err := r.DB().Create(value).Error; err != nil {
			t.Fatalf("seed %#v: %v", value, err)
		}
	}
	if err := r.DB().Migrator().DropTable(&model.ForwardPageGroup{}); err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Exec("UPDATE schema_version SET version = 13").Error; err != nil {
		t.Fatal(err)
	}
	if err := r.Close(); err != nil {
		t.Fatal(err)
	}

	r, err = Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	if !r.DB().Migrator().HasColumn(&model.Forward{}, "TrafficResetAt") || !r.DB().Migrator().HasColumn(&model.IXRoute{}, "TrafficResetAt") {
		t.Fatal("schema 15 traffic reset markers were not migrated")
	}
	single, err := r.ListForwardPageGroups(ForwardPageGroupSingle)
	if err != nil || len(single) != 1 || single[0].EntryNodeID != 10 || single[0].BusinessCount != 1 {
		t.Fatalf("unexpected single groups: %#v err=%v", single, err)
	}
	tunnels, err := r.ListForwardPageGroups(ForwardPageGroupTunnel)
	if err != nil || len(tunnels) != 1 || tunnels[0].TunnelID != 20 || tunnels[0].EntryNodeID != 10 || tunnels[0].IXNodeID != 11 || tunnels[0].BusinessCount != 1 {
		t.Fatalf("unexpected tunnel groups: %#v err=%v", tunnels, err)
	}

	if err := r.DB().Model(&model.Node{}).Where("id = 10").Update("name", "GZ renamed").Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Model(&model.Tunnel{}).Where("id = 20").Update("name", "Tunnel renamed").Error; err != nil {
		t.Fatal(err)
	}
	singleAfter, _ := r.ListForwardPageGroups(ForwardPageGroupSingle)
	tunnelAfter, _ := r.ListForwardPageGroups(ForwardPageGroupTunnel)
	if singleAfter[0].ID != single[0].ID || singleAfter[0].EntryNodeID != 10 || singleAfter[0].EntryNodeName != "GZ renamed" {
		t.Fatalf("node rename changed group identity: before=%#v after=%#v", single[0], singleAfter[0])
	}
	if tunnelAfter[0].ID != tunnels[0].ID || tunnelAfter[0].TunnelID != 20 || tunnelAfter[0].Name != "GZ to IX old" {
		t.Fatalf("tunnel rename changed group identity/name: before=%#v after=%#v", tunnels[0], tunnelAfter[0])
	}
}

func TestForwardPageGroupDeleteProtectionAndScopeValidation(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "forward-page-groups-delete.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })
	now := int64(1000)
	if err := r.DB().Create(&model.Node{ID: 10, Name: "GZ", Secret: "gz", ServerIP: "127.0.0.1", Port: "30000", Status: 1, CreatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	group, err := r.CreateForwardPageGroup(ForwardPageGroupSingle, "GZ group", 10, 0, now)
	if err != nil {
		t.Fatal(err)
	}
	if err := r.ValidateForwardPageGroup(group.ID, ForwardPageGroupSingle, 10); err != nil {
		t.Fatalf("valid identity rejected: %v", err)
	}
	if err := r.ValidateForwardPageGroup(group.ID, ForwardPageGroupSingle, 11); err == nil {
		t.Fatal("mismatched entry node accepted")
	}
	if err := r.DB().Create(&model.Forward{ID: 30, UserID: 1, UserName: "admin", Name: "direct", TunnelID: 0, RemoteAddr: "127.0.0.1:80", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.ForwardPort{ForwardID: 30, NodeID: 10, Port: 20000}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteForwardPageGroup(group.ID); !errors.Is(err, ErrForwardPageGroupNotEmpty) {
		t.Fatalf("delete with business error=%v, want ErrForwardPageGroupNotEmpty", err)
	}
	if err := r.DB().Where("id = ?", 30).Delete(&model.Forward{}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DeleteForwardPageGroup(group.ID); err != nil {
		t.Fatalf("delete empty group: %v", err)
	}
}
