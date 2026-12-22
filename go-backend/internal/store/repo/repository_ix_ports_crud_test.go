package repo

import (
	"database/sql"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0272IXPortPoolAndResourceCRUDWithDependencyGuards(t *testing.T) {
	r := openIXPortTestRepo(t)
	now := time.Now().UnixMilli()
	nullNow := sql.NullInt64{Int64: now, Valid: true}

	// Seed entry node & IX node
	entry := &model.Node{Name: "entry-1", Secret: "s1", ServerIP: "203.0.113.10", Role: NodeRoleEntry, Status: 1, CreatedTime: now, UpdatedTime: nullNow}
	ix := &model.Node{Name: "ix-1", Secret: "s2", ServerIP: "198.51.100.10", Role: NodeRoleIX, Status: 1, CreatedTime: now, UpdatedTime: nullNow}
	if err := r.db.Create(entry).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.db.Create(ix).Error; err != nil {
		t.Fatal(err)
	}
	// Configure custom SSH port 34700 on IX node
	if err := r.db.Create(&model.NodeSSHConfig{NodeID: ix.ID, Host: "198.51.100.10", Port: 34700, Username: "root", AuthType: "password", CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}

	pool := createIXTestPool(t, r, ix.ID, "nat-pool-1", IXPoolKindNAT, 34700, 34799)

	// 1. Register idle NAT resource -> edit -> duplicate guard -> delete -> re-add
	res1 := &model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 34710,
		InternalIP: "0.0.0.0", InternalPort: 34710, TCPMapped: true, UDPMapped: false,
		VerificationStatus: "unverified",
	}
	if err := r.SaveIXPortResource(res1); err != nil {
		t.Fatalf("create resource 34710: %v", err)
	}
	// Duplicate public/internal port on new create must fail with clear Chinese error
	dup := &model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 34710,
		InternalIP: "0.0.0.0", InternalPort: 34710, TCPMapped: true, VerificationStatus: "verified",
	}
	if err := r.SaveIXPortResource(dup); err == nil || !strings.Contains(err.Error(), "已登记") {
		t.Fatalf("expected duplicate port Chinese error, got %v", err)
	}
	// Edit idle resource: enable UDP, mark verified, update NAT IP
	res1.UDPMapped = true
	res1.VerificationStatus = "verified"
	res1.PublicIP = "198.51.100.11"
	if err := r.SaveIXPortResource(res1); err != nil {
		t.Fatalf("edit idle resource 34710: %v", err)
	}
	// Mark reserved -> delete blocked -> unreserve -> delete succeeds -> re-add succeeds
	res1.Excluded = true
	res1.ReservedReason = "维护预留"
	if err := r.SaveIXPortResource(res1); err != nil {
		t.Fatalf("mark reserved: %v", err)
	}
	if err := r.DeleteIXPortResource(res1.ID); err == nil || !strings.Contains(err.Error(), "保留") {
		t.Fatalf("expected reserved delete block, got %v", err)
	}
	res1.Excluded = false
	res1.ReservedReason = ""
	if err := r.SaveIXPortResource(res1); err != nil {
		t.Fatalf("unreserve: %v", err)
	}
	if err := r.DeleteIXPortResource(res1.ID); err != nil {
		t.Fatalf("delete idle resource: %v", err)
	}
	// Re-add 34710 after delete
	res1Again := &model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 34710,
		InternalIP: "0.0.0.0", InternalPort: 34710, TCPMapped: true, UDPMapped: true,
		VerificationStatus: "verified",
	}
	if err := r.SaveIXPortResource(res1Again); err != nil {
		t.Fatalf("re-add 34710: %v", err)
	}

	// 2. Custom SSH port 34700 protection: auto-excluded, cannot un-exclude, cannot delete
	sshRes := &model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 34700,
		InternalIP: "0.0.0.0", InternalPort: 34700, TCPMapped: true, VerificationStatus: "verified",
	}
	if err := r.SaveIXPortResource(sshRes); err != nil {
		t.Fatalf("save ssh resource: %v", err)
	}
	if !sshRes.Excluded {
		t.Fatalf("expected custom SSH port 34700 to be forced excluded")
	}
	sshRes.Excluded = false
	if err := r.SaveIXPortResource(sshRes); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected SSH un-exclude guard, got %v", err)
	}
	if err := r.DeleteIXPortResource(sshRes.ID); err == nil || !strings.Contains(err.Error(), "SSH") {
		t.Fatalf("expected SSH delete guard, got %v", err)
	}

	// 3. Active multiport route lease guard (blocks delete & breaking NAT IP/port edits)
	route := &model.IXRoute{Name: "日本01", PathProfileID: 1, EntryPort: 31001, IXPublicPort: 34710, IXInternalPort: 34710, LandingHost: "1.1.1.1", LandingPort: 443, ProtocolMode: "tcp_udp", DesiredState: "active", CreatedTime: now, UpdatedTime: now}
	if err := r.db.Create(route).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.AllocateIXPorts(IXPortAllocationRequest{PoolID: pool.ID, RequestedPort: 34710, Protocols: []string{"tcp", "udp"}, OwnerType: "ix_route_ix", OwnerID: route.ID, Manual: true}); err != nil {
		t.Fatalf("allocate 34710: %v", err)
	}
	if err := r.DeleteIXPortResource(res1Again.ID); err == nil || !strings.Contains(err.Error(), "日本01") {
		t.Fatalf("expected active route dependency block naming 日本01, got %v", err)
	}
	res1Again.PublicIP = "198.51.100.99"
	if err := r.SaveIXPortResource(res1Again); err == nil || !strings.Contains(err.Error(), "日本01") {
		t.Fatalf("expected breaking edit block on in-use resource, got %v", err)
	}
	// Paused route still retains active lease -> must remain blocked!
	r.db.Model(&model.IXRoute{}).Where("id = ?", route.ID).Update("desired_state", "paused")
	if err := r.DeleteIXPortResource(res1Again.ID); err == nil || !strings.Contains(err.Error(), "已暂停") {
		t.Fatalf("expected paused route dependency block, got %v", err)
	}

	// 4. Dedicated speedtest port guard
	resST := &model.IXPortResource{
		PoolID: pool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 34799,
		InternalIP: "0.0.0.0", InternalPort: 34799, TCPMapped: true, VerificationStatus: "verified",
	}
	if err := r.SaveIXPortResource(resST); err != nil {
		t.Fatal(err)
	}
	r.db.Model(&model.Node{}).Where("id = ?", ix.ID).Update("speedtest_port", 34799)
	if err := r.DeleteIXPortResource(resST.ID); err == nil || !strings.Contains(err.Error(), "测速专用端口") {
		t.Fatalf("expected speedtest port delete block, got %v", err)
	}

	// 5. Tunnel fixed port guard + Pool range shrink guard
	tun := &model.Tunnel{Name: "广州到前海隧道", Type: 2, Status: 1, CreatedTime: now, UpdatedTime: now}
	r.db.Create(tun)
	r.db.Create(&model.ChainTunnel{TunnelID: tun.ID, NodeID: ix.ID, ChainType: "3", Port: sql.NullInt64{Int64: 34750, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}})
	if _, err := r.UpdateIXPortPoolGuarded(&model.IXPortPool{ID: pool.ID, Name: "nat-pool-1", RangeStart: 34700, RangeEnd: 34740, Status: 1}); err == nil {
		t.Fatalf("expected pool range shrink blocked by registered resource / tunnel fixed port")
	}

	// 6. Pool delete blocked while active leases / path / resources exist
	if err := r.DeleteIXPortPool(pool.ID); err == nil {
		t.Fatalf("expected pool delete blocked when leases/resources active")
	}

	// 7. Create independent empty pool -> edit name & range -> delete cleanly with ZERO orphans
	tmpPool := createIXTestPool(t, r, ix.ID, "temp-pool", IXPoolKindNAT, 35000, 35050)
	tmpRes := &model.IXPortResource{
		PoolID: tmpPool.ID, NodeID: ix.ID, PublicIP: "198.51.100.10", PublicPort: 35010,
		InternalIP: "0.0.0.0", InternalPort: 35010, TCPMapped: true, VerificationStatus: "verified",
	}
	if err := r.SaveIXPortResource(tmpRes); err != nil {
		t.Fatal(err)
	}
	if _, err := r.UpdateIXPortPoolGuarded(&model.IXPortPool{ID: tmpPool.ID, Name: "temp-pool-renamed", RangeStart: 35000, RangeEnd: 35020, Status: 1}); err != nil {
		t.Fatalf("valid pool edit failed: %v", err)
	}
	// Delete pool with idle unreferenced resource -> succeeds cleanly with 0 orphan resources!
	if err := r.DeleteIXPortPool(tmpPool.ID); err != nil {
		t.Fatalf("delete unreferenced pool failed: %v", err)
	}
	var orphanCount int64
	r.db.Model(&model.IXPortResource{}).Where("pool_id = ?", tmpPool.ID).Count(&orphanCount)
	if orphanCount != 0 {
		t.Fatalf("expected 0 orphan resources after pool delete, got %d", orphanCount)
	}
}
