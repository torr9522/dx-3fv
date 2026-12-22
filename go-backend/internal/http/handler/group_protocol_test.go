package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0154_GroupProtocolUnificationAndLocking(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "group_proto.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	// Seed entry node (agent mode) and tunnel
	if err := r.DB().Create(&model.Node{ID: 1, Name: "GZ1", Secret: "s1", ServerIP: "198.51.100.1", Port: "10000-60000", Status: 1, ForwardMode: "agent", CreatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.Node{ID: 2, Name: "IX1", Secret: "s2", ServerIP: "198.51.100.2", Port: "38001-38099", Status: 1, ForwardMode: "agent", CreatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.Tunnel{ID: 10, Name: "GZ1-IX1-TCP", Type: 2, Protocol: "tcp", Status: 1, CreatedTime: now, UpdatedTime: now}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.ChainTunnel{TunnelID: 10, NodeID: 1, ChainType: "1", Protocol: sql.NullString{String: "tcp", Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r.DB().Create(&model.ChainTunnel{TunnelID: 10, NodeID: 2, ChainType: "3", Protocol: sql.NullString{String: "tcp", Valid: true}, Inx: sql.NullInt64{Int64: 2, Valid: true}}).Error; err != nil {
		t.Fatal(err)
	}

	// 1. Same node & same tunnel can create separate TCP and TCP+UDP groups without conflict
	gSingleTCP, err := r.CreateForwardPageGroup(repo.ForwardPageGroupSingle, "GZ1 / TCP", 1, 0, now, "tcp")
	if err != nil || gSingleTCP.Protocol != "tcp" {
		t.Fatalf("create single TCP group failed: %+v %v", gSingleTCP, err)
	}
	gSingleBoth, err := r.CreateForwardPageGroup(repo.ForwardPageGroupSingle, "GZ1 / TCP+UDP", 1, 0, now, "tcp+udp")
	if err != nil || gSingleBoth.Protocol != "tcp+udp" {
		t.Fatalf("create single TCP+UDP group on same node failed: %+v %v", gSingleBoth, err)
	}
	gTunTCP, err := r.CreateForwardPageGroup(repo.ForwardPageGroupTunnel, "GZ1->IX1 / TCP", 0, 10, now, "tcp")
	if err != nil || gTunTCP.Protocol != "tcp" {
		t.Fatalf("create tunnel TCP group failed: %+v %v", gTunTCP, err)
	}
	gTunBoth, err := r.CreateForwardPageGroup(repo.ForwardPageGroupTunnel, "GZ1->IX1 / TCP+UDP", 0, 10, now, "tcp+udp")
	if err != nil || gTunBoth.Protocol != "tcp+udp" {
		t.Fatalf("create tunnel TCP+UDP group sharing same tunnel failed: %+v %v", gTunBoth, err)
	}

	// 2. Empty group allows protocol edit
	if err := r.UpdateForwardPageGroup(gSingleTCP.ID, "GZ1 / UDP", "udp", true, now+1); err != nil {
		t.Fatalf("empty group should allow protocol edit: %v", err)
	}
	if err := r.UpdateForwardPageGroup(gSingleTCP.ID, "GZ1 / TCP", "tcp", true, now+2); err != nil {
		t.Fatalf("restore empty group protocol failed: %v", err)
	}

	// 3. Add a PAUSED business to gTunTCP -> protocol MUST now be locked with exact message
	fid, err := r.CreateForwardWithProtocolTx(1, "admin", "tun-tcp-1", 10, "tcp", "203.0.113.10:443", "fifo", now, 1, []int64{1}, 21001, "", nil, 0, 0, nil, 0, 0, 0, true)
	if err != nil {
		t.Fatalf("create forward failed: %v", err)
	}
	if err := r.SetForwardPageGroupID(fid, gTunTCP.ID); err != nil {
		t.Fatal(err)
	}
	// Mark paused (status=0) -> paused businesses still count as existing businesses!
	if err := r.DB().Model(&model.Forward{}).Where("id = ?", fid).Update("status", 0).Error; err != nil {
		t.Fatal(err)
	}

	err = r.UpdateForwardPageGroup(gTunTCP.ID, "GZ1->IX1 / TCP", "tcp+udp", true, now+3)
	if err == nil || !strings.Contains(err.Error(), "当前分组下已有业务，不能直接修改协议") {
		t.Fatalf("expected protocol lock error when paused business exists, got: %v", err)
	}
	// Renaming without changing protocol is still allowed
	if err := r.UpdateForwardPageGroup(gTunTCP.ID, "GZ1->IX1 / TCP Renamed", "tcp", true, now+4); err != nil {
		t.Fatalf("rename with same protocol should succeed: %v", err)
	}
	// Sibling empty group sharing the same tunnel still has 0 businesses and allows protocol change
	if err := r.UpdateForwardPageGroup(gTunBoth.ID, "GZ1->IX1 / UDP", "udp", true, now+5); err != nil {
		t.Fatalf("sibling empty group on same tunnel should allow protocol edit: %v", err)
	}

	// 4. Handler-level IXPathProfile protocol lock & inheritance check
	agent, profile := setupIXRouteControlPlane(t)
	// Default protocolMode on newly created path profile is tcp_udp
	if profile.ProtocolMode != "tcp_udp" {
		t.Fatalf("expected default IXPathProfile protocolMode=tcp_udp, got %q", profile.ProtocolMode)
	}
	// Creating a route with conflicting protocolMode ("tcp") inside a "tcp_udp" path MUST be rejected (409)
	rec := httptest.NewRecorder()
	body, _ := json.Marshal(map[string]interface{}{
		"pathProfileId": profile.ID, "name": "mismatch", "entryPort": 0, "ixPort": 0,
		"landingHost": "203.0.113.10", "landingPort": 443, "protocolMode": "tcp",
	})
	req := ixPortRequest(t, http.MethodPost, "/api/v1/ix-route/create", map[string]interface{}{
		"pathProfileId": profile.ID, "name": "mismatch", "entryPort": 0, "ixPort": 0,
		"landingHost": "203.0.113.10", "landingPort": 443, "protocolMode": "tcp",
	}, 0)
	_ = bytes.NewReader(body)
	agent.h.ixRouteCreate(rec, req)
	if code := ixPortResponseCode(t, rec); code != 409 {
		t.Fatalf("expected 409 for mismatched route protocolMode, got code=%d body=%s", code, rec.Body.String())
	}

	// Creating route with omitted protocolMode inherits profile.ProtocolMode (tcp_udp)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "inherited-route", 24001, 38001)
	if route.ProtocolMode != "tcp_udp" {
		t.Fatalf("expected inherited protocolMode=tcp_udp, got %q", route.ProtocolMode)
	}

	// Attempting to change path profile protocol while route exists MUST return 409 lock error
	recUpd := httptest.NewRecorder()
	agent.h.ixPathUpdate(recUpd, ixPortRequest(t, http.MethodPost, "/api/v1/ix-path/update", map[string]interface{}{
		"id": profile.ID, "name": profile.Name, "entryNodeId": profile.EntryNodeID,
		"ixNodeId": profile.IXNodeID, "entryPoolId": profile.EntryPoolID, "ixPoolId": profile.IXPoolID,
		"protocolMode": "tcp", "status": 1,
	}, 0))
	if code := ixPortResponseCode(t, recUpd); code != 409 || !strings.Contains(recUpd.Body.String(), "当前分组下已有业务，不能直接修改协议") {
		t.Fatalf("expected 409 protocol lock on ixPathUpdate, got code=%d body=%s", code, recUpd.Body.String())
	}
}
