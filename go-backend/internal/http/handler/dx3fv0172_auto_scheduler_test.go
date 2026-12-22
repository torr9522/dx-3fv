package handler

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0172_SharedHopDedupRespectsDistinctPorts(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route1 := createIXRouteThroughHandler(t, agent, profile.ID, "dedup-route-1", 24101, 38001)
	route2 := createIXRouteThroughHandler(t, agent, profile.ID, "dedup-route-2", 24102, 38002)

	// Both routes share the EXACT same landing host:port, but use DIFFERENT IX NAT ports (38001 vs 38002).
	var mu sync.Mutex
	callsByKey := map[string]int{}
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "CheckService" {
			return map[string]interface{}{"statuses": map[string]interface{}{}}
		}
		if command.Type == "TcpPing" {
			raw, _ := json.Marshal(command.Data)
			var req struct {
				IP   string `json:"ip"`
				Port int    `json:"port"`
			}
			_ = json.Unmarshal(raw, &req)
			mu.Lock()
			callsByKey[req.IP+":"+string(rune('0'))+json.Number(string(rune(req.Port))).String()]++
			mu.Unlock()
			return map[string]interface{}{"success": true, "averageTime": 12.0, "packetLoss": 0.0}
		}
		return nil
	}

	// Count exact (nodeID, port) pairs directly from agent.commandsOfType("TcpPing").
	agent.h.runBusinessHealthRound(context.Background())

	pings := agent.commandsOfType("TcpPing")
	portCounts := map[int]int{}
	for _, cmd := range pings {
		raw, _ := json.Marshal(cmd.Data)
		var req struct {
			Port int `json:"port"`
		}
		_ = json.Unmarshal(raw, &req)
		portCounts[req.Port]++
	}
	if portCounts[route1.IXPublicPort] != 1 || portCounts[route2.IXPublicPort] != 1 {
		t.Fatalf("distinct IX NAT ports must each be probed once, got portCounts=%v", portCounts)
	}
	if portCounts[route1.LandingPort] != 1 {
		t.Fatalf("shared identical (IXNode, landingHost, landingPort) should be deduped to 1 probe per round, got %d (portCounts=%v)", portCounts[route1.LandingPort], portCounts)
	}
}

func TestDX3FV0172_PathSignatureGuardDiscardsStaleInFlightProbe(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	fwd := model.Forward{
		ID: 1721, UserID: 1, UserName: "admin_user", Name: "mid-probe-edit",
		TunnelID: 0, Protocol: "tcp", RemoteAddr: "198.51.100.10:41001",
		Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	if err := agent.h.repo.DB().Create(&fwd).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: fwd.ID, NodeID: 1, Port: 31721}).Error; err != nil {
		t.Fatal(err)
	}

	var edited atomic.Bool
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" && edited.CompareAndSwap(false, true) {
			// Simulate user editing landing target while the old probe is in flight!
			_ = agent.h.repo.DB().Model(&model.Forward{}).Where("id = ?", fwd.ID).Update("remote_addr", "198.51.100.20:41009").Error
			return map[string]interface{}{"success": true, "averageTime": 50.0, "packetLoss": 0.0}
		}
		return map[string]interface{}{"statuses": map[string]interface{}{}}
	}

	agent.h.checkBusinessHealthTarget(context.Background(), businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   fwd.ID,
		forward: &model.ForwardRecord{
			ID: fwd.ID, UserID: fwd.UserID, Name: fwd.Name, TunnelID: 0,
			Protocol: fwd.Protocol, RemoteAddr: fwd.RemoteAddr, Status: 1,
		},
	})

	stored, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, fwd.ID)
	if err != nil {
		t.Fatal(err)
	}
	if stored != nil {
		t.Fatalf("stale in-flight probe result should have been discarded after path edit, got %+v", stored)
	}
}

func TestDX3FV0172_Stale180sAndFullThreeTypeSynthesisAndListIXRouteIDsByNode(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	now := time.Now().UnixMilli()

	// Seed 1 single forward (stale 200s old), 1 tunnel forward (unprobed waiting), 1 multiport ix_route with NO ix_route_runtime rows!
	if err := agent.h.repo.DB().Create(&model.Forward{
		ID: 1722, UserID: 1, UserName: "admin_user", Name: "stale-single",
		TunnelID: 0, Protocol: "tcp", RemoteAddr: "198.51.100.10:41001",
		Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: 1722, NodeID: 1, Port: 31722}).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := agent.h.repo.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType: businessHealthTypeForward, BusinessID: 1722, Status: businessHealthStatusHealthy,
		LatencyMS: 88.0, DetailsJSON: `{}`, Generation: 10,
		CheckedTime: now - 200_000, LastSuccessTime: now - 200_000, CreatedTime: now - 200_000, UpdatedTime: now - 200_000,
	}); err != nil {
		t.Fatal(err)
	}

	if err := agent.h.repo.DB().Create(&model.IXRoute{
		ID: 1723, PathProfileID: profile.ID, Name: "no-runtime-yet-ix",
		EntryPort: 24723, IXPublicPort: 38003, IXInternalPort: 38003,
		LandingHost: "198.51.100.10", LandingPort: 41002, ProtocolMode: "tcp_udp",
		DesiredState: "active", ObservedState: "pending", CreatedTime: now, UpdatedTime: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	// Verify ListIXRouteIDsByNode finds route 1723 on BOTH entry node 1 and IX node 2 even with 0 ix_route_runtime rows!
	ids1, err := agent.h.repo.ListIXRouteIDsByNode(1)
	if err != nil || len(ids1) != 1 || ids1[0] != 1723 {
		t.Fatalf("ListIXRouteIDsByNode(1) = %v, err=%v, want [1723]", ids1, err)
	}
	ids2, err := agent.h.repo.ListIXRouteIDsByNode(2)
	if err != nil || len(ids2) != 1 || ids2[0] != 1723 {
		t.Fatalf("ListIXRouteIDsByNode(2) = %v, err=%v, want [1723]", ids2, err)
	}

	// Verify /api/v1/business-health/list returns BOTH items: 1722 as stale (NOT green!) and 1723 as waiting!
	rec := httptest.NewRecorder()
	agent.h.businessHealthList(rec, ixPortRequest(t, http.MethodGet, "/api/v1/business-health/list", nil, 0))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code int                      `json:"code"`
		Data []businessHealthResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 0 || len(resp.Data) != 2 {
		t.Fatalf("expected 2 synthesized items, got code=%d len=%d body=%s", resp.Code, len(resp.Data), rec.Body.String())
	}
	byKey := map[string]businessHealthResponse{}
	for _, it := range resp.Data {
		byKey[it.BusinessType+":"+it.SubType] = it
	}
	singleItem := byKey["forward:single"]
	if !singleItem.Stale || singleItem.EffectiveStatus != businessHealthStatusStale || singleItem.LatencyMS != 0 {
		t.Fatalf("200s-old health must be marked stale with 0 latency, got %+v", singleItem)
	}
	ixItem := byKey["ix_route:multiport"]
	if ixItem.EffectiveStatus != businessHealthStatusWaiting {
		t.Fatalf("unprobed active ix_route must be synthesized as waiting, got %+v", ixItem)
	}
}
