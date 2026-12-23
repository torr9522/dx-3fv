package handler

import (
	"database/sql"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func setupR18HandlerFixture(t *testing.T, entryPortSpec string) (*cleanupAgent, int64, int64, int64) {
	t.Helper()
	var ixNodeID, pathID, tunnelID int64
	agent := newCleanupAgent(t, func(r *repo.Repository) {
		now := time.Now().UnixMilli()
		if err := r.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
			"port": entryPortSpec,
			"role": repo.NodeRoleEntry,
		}).Error; err != nil {
			t.Fatal(err)
		}
		ix := &model.Node{
			Name: "R18-IX", Secret: "ix-sec", ServerIP: "198.51.100.2",
			Port: "1000-65535", Role: repo.NodeRoleIX, Status: 1,
			TCPListenAddr: "0.0.0.0", UDPListenAddr: "0.0.0.0", ForwardMode: "agent",
			CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
		}
		if err := r.DB().Create(ix).Error; err != nil {
			t.Fatal(err)
		}
		ixNodeID = ix.ID

		tun := &model.Tunnel{Name: "R18-Tunnel", Type: 1, Protocol: "tcp", Flow: 1, TrafficRatio: 1, Status: 1, CreatedTime: now, UpdatedTime: now}
		if err := r.DB().Create(tun).Error; err != nil {
			t.Fatal(err)
		}
		tunnelID = tun.ID
		if err := r.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "1", NodeID: 1, Protocol: sql.NullString{String: "tcp", Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
			t.Fatal(err)
		}

		entryPool := &model.IXPortPool{NodeID: 1, Name: "EntryFull", Kind: repo.IXPoolKindFull, RangeStart: 1, RangeEnd: 65535, NextPort: 10000, Status: 1, CreatedTime: now, UpdatedTime: now}
		if err := r.DB().Create(entryPool).Error; err != nil {
			t.Fatal(err)
		}
		ixPool := &model.IXPortPool{NodeID: ix.ID, Name: "IXNat", Kind: repo.IXPoolKindNAT, RangeStart: 34710, RangeEnd: 34740, NextPort: 34710, Status: 1, CreatedTime: now, UpdatedTime: now}
		if err := r.DB().Create(ixPool).Error; err != nil {
			t.Fatal(err)
		}
		for p := 34710; p <= 34740; p++ {
			if err := r.DB().Create(&model.IXPortResource{
				PoolID: ixPool.ID, NodeID: ix.ID, PublicPort: p, InternalPort: p,
				TCPMapped: true, UDPMapped: true, VerificationStatus: "verified",
				CreatedTime: now, UpdatedTime: now,
			}).Error; err != nil {
				t.Fatal(err)
			}
		}
		path := &model.IXPathProfile{
			Name: "R18-MultiPath", EntryNodeID: 1, IXNodeID: ix.ID,
			EntryPoolID: entryPool.ID, IXPoolID: ixPool.ID,
			ProtocolMode: "tcp_udp", Status: 1, CreatedTime: now, UpdatedTime: now,
		}
		if err := r.DB().Create(path).Error; err != nil {
			t.Fatal(err)
		}
		pathID = path.ID
	})
	return agent, ixNodeID, pathID, tunnelID
}

func TestDX3FV0278UnifiedBoundaryMatrixAllThreeTypesAndLandingLowPorts(t *testing.T) {
	agent, _, pathID, tunnelID := setupR18HandlerFixture(t, "10001-65535")

	forbidden := []int{1, 22, 53, 80, 443, 9998, 9999, 10000, 65536, -1}
	for _, p := range forbidden {
		recSF := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"name": "sf-bad", "tunnelId": 0, "entryNodeId": 1, "inPort": p, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
		})
		if code := ixPortResponseCode(t, recSF); code == 0 {
			t.Fatalf("single-port MUST reject forbidden entry port %d, got %s", p, recSF.Body.String())
		}
		recTF := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"name": "tf-bad", "tunnelId": tunnelID, "inPort": p, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
		})
		if code := ixPortResponseCode(t, recTF); code == 0 {
			t.Fatalf("tunnel MUST reject forbidden entry port %d, got %s", p, recTF.Body.String())
		}
		recMP := ixPortRequestRecorder(t, agent.h.ixRouteCreate, "/api/v1/ix-route/create", map[string]interface{}{
			"pathProfileId": pathID, "name": "mp-bad", "entryPort": p, "ixPort": 0,
			"landingHost": "198.51.100.99", "landingPort": 443, "protocolMode": "tcp_udp",
		})
		if code := ixPortResponseCode(t, recMP); code == 0 {
			t.Fatalf("multiport MUST reject forbidden entry port %d, got %s", p, recMP.Body.String())
		}
	}

	for _, badRaw := range []interface{}{10001.5, "abc", "-10"} {
		rec := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"name": "sf-badraw", "tunnelId": 0, "entryNodeId": 1, "inPort": badRaw, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
		})
		if code := ixPortResponseCode(t, rec); code == 0 {
			t.Fatalf("forwardCreate MUST reject invalid raw port %v", badRaw)
		}
		recMP := ixPortRequestRecorder(t, agent.h.ixRouteCreate, "/api/v1/ix-route/create", map[string]interface{}{
			"pathProfileId": pathID, "name": "mp-badraw", "entryPort": badRaw, "ixPort": 0,
			"landingHost": "198.51.100.99", "landingPort": 443, "protocolMode": "tcp_udp",
		})
		if code := ixPortResponseCode(t, recMP); code == 0 {
			t.Fatalf("ixRouteCreate MUST reject invalid raw port %v", badRaw)
		}
	}

	var routeCount int64
	if err := agent.h.repo.DB().Model(&model.IXRoute{}).Count(&routeCount).Error; err != nil {
		t.Fatal(err)
	}
	if routeCount != 0 {
		t.Fatalf("expected 0 junk ix_route rows after early rejections, got %d", routeCount)
	}

	// Allowed entry ports WITH low landing ports (80, 443, 53) MUST succeed across all 3 types!
	if rec := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
		"name": "sf-10001-low80", "tunnelId": 0, "entryNodeId": 1, "inPort": 10001, "remoteAddr": "198.51.100.99:80", "protocol": "tcp",
	}); ixPortResponseCode(t, rec) != 0 {
		t.Fatalf("single-port 10001 -> landing 80 failed: %s", rec.Body.String())
	}
	if rec := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
		"name": "tf-10002-low443", "tunnelId": tunnelID, "inPort": 10002, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
	}); ixPortResponseCode(t, rec) != 0 {
		t.Fatalf("tunnel 10002 -> landing 443 failed: %s", rec.Body.String())
	}
	for _, tc := range []struct {
		name    string
		entry   int
		landing int
	}{
		{"mp-20000-low53", 20000, 53},
		{"mp-65534-low80", 65534, 80},
		{"mp-65535-low443", 65535, 443},
	} {
		rec := ixPortRequestRecorder(t, agent.h.ixRouteCreate, "/api/v1/ix-route/create", map[string]interface{}{
			"pathProfileId": pathID, "name": tc.name, "entryPort": tc.entry, "ixPort": 0,
			"landingHost": "198.51.100.99", "landingPort": tc.landing, "protocolMode": "tcp_udp",
		})
		if ixPortResponseCode(t, rec) != 0 {
			t.Fatalf("multiport %s failed: %s", tc.name, rec.Body.String())
		}
	}
}

func TestDX3FV0278DiscontinuousRangeHandlerAndEditProtection(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	if err := agent.h.repo.DB().Model(&model.Node{}).Where("id = ?", profile.EntryNodeID).Update("port", "10001,12000-12005,20000-20002").Error; err != nil {
		t.Fatal(err)
	}
	now := time.Now().UnixMilli()
	tun := &model.Tunnel{Name: "R18-DiscTun", Type: 1, Protocol: "tcp", Flow: 1, TrafficRatio: 1, Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := agent.h.repo.DB().Create(tun).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ChainTunnel{TunnelID: tun.ID, ChainType: "1", NodeID: profile.EntryNodeID, Protocol: sql.NullString{String: "tcp", Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}}).Error; err != nil {
		t.Fatal(err)
	}

	// Hole ports MUST be rejected for single-port, tunnel, and multiport!
	for _, hole := range []int{10000, 10002, 11999, 12006, 16000, 19999, 20003} {
		recSF := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"name": "sf-hole", "tunnelId": 0, "entryNodeId": profile.EntryNodeID, "inPort": hole, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
		})
		if ixPortResponseCode(t, recSF) == 0 {
			t.Fatalf("single-port MUST reject hole port %d", hole)
		}
		recTF := ixPortRequestRecorder(t, agent.h.forwardCreate, "/api/v1/forward/create", map[string]interface{}{
			"name": "tf-hole", "tunnelId": tun.ID, "inPort": hole, "remoteAddr": "198.51.100.99:443", "protocol": "tcp",
		})
		if ixPortResponseCode(t, recTF) == 0 {
			t.Fatalf("tunnel MUST reject hole port %d", hole)
		}
		recMP := ixPortRequestRecorder(t, agent.h.ixRouteCreate, "/api/v1/ix-route/create", map[string]interface{}{
			"pathProfileId": profile.ID, "name": "mp-hole", "entryPort": hole, "ixPort": 0,
			"landingHost": "198.51.100.99", "landingPort": 443, "protocolMode": "tcp_udp",
		})
		if ixPortResponseCode(t, recMP) == 0 {
			t.Fatalf("multiport MUST reject hole port %d", hole)
		}
	}

	// Create active multiport route on 12000, then verify illegal edit to 9999/10000/16000 leaves live route & leases 100% untouched!
	route := createIXRouteThroughHandler(t, agent, profile.ID, "mp-valid-12000", 12000, 38001)
	if route.EntryPort != 12000 || route.ObservedState != "active" {
		t.Fatalf("expected active route on 12000, got %+v", route)
	}
	for _, badPort := range []int{9999, 10000, 16000} {
		recEdit := ixPortRequestRecorder(t, agent.h.ixRouteUpdate, "/api/v1/ix-route/update", map[string]interface{}{
			"id": route.ID, "pathProfileId": profile.ID, "name": "mp-valid-12000",
			"entryPort": badPort, "ixPort": route.IXPublicPort,
			"landingHost": route.LandingHost, "landingPort": route.LandingPort, "protocolMode": "tcp_udp",
		})
		if ixPortResponseCode(t, recEdit) == 0 {
			t.Fatalf("multiport edit to illegal port %d MUST fail", badPort)
		}
	}
	stored, err := agent.h.repo.GetIXRoute(route.ID)
	if err != nil || stored == nil || stored.EntryPort != 12000 || stored.ObservedState != "active" {
		t.Fatalf("original route must stay intact at 12000/active, got %+v err=%v", stored, err)
	}
	var migCount int64
	_ = agent.h.repo.DB().Model(&model.IXRouteMigration{}).Where("route_id = ?", route.ID).Count(&migCount).Error
	if migCount != 0 {
		t.Fatalf("expected 0 migration rows created for early-rejected illegal edits, got %d", migCount)
	}
	var badLeases int64
	_ = agent.h.repo.DB().Model(&model.IXPortLease{}).Where("owner_type = ?", ixRouteMigrationOwnerEntry).Count(&badLeases).Error
	if badLeases != 0 {
		t.Fatalf("expected 0 orphan migration leases, got %d", badLeases)
	}

	// Node range shrink guard via HTTP API
	recShrink := ixPortRequestRecorder(t, agent.h.nodeUpdate, "/api/v1/node/update", map[string]interface{}{
		"id": profile.EntryNodeID, "name": "node-1", "serverIp": "198.51.100.1", "port": "20000-20002",
	})
	if ixPortResponseCode(t, recShrink) == 0 || !strings.Contains(recShrink.Body.String(), "12000") {
		t.Fatalf("nodeUpdate shrink MUST fail naming port 12000, got %s", recShrink.Body.String())
	}
	_ = http.StatusOK
}

func TestDX3FV0278RuntimeConflictRetryStaysInsideNarrowNodePortRange(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	// Narrow entry host to ONLY 10001-10002; first auto attempt hits bind conflict -> retry MUST pick the other port in {10001,10002}, NEVER 10000!
	if err := agent.h.repo.DB().Model(&model.Node{}).Where("id = ?", profile.EntryNodeID).Update("port", "10001-10002").Error; err != nil {
		t.Fatal(err)
	}
	failedPort := 0
	agent.responseHook = func(command cleanupAgentCommand) (bool, string) {
		if command.Type == "UpdateService" && strings.Contains(string(command.Data), "_entry_tcp") && failedPort == 0 {
			var services []struct {
				Addr string `json:"addr"`
			}
			if err := json.Unmarshal(command.Data, &services); err != nil {
				t.Fatal(err)
			}
			_, portText, err := net.SplitHostPort(services[0].Addr)
			if err != nil {
				t.Fatal(err)
			}
			_, _ = fmt.Sscanf(portText, "%d", &failedPort)
			return false, "listen tcp: bind: address already in use"
		}
		return true, ""
	}
	route := createIXRouteThroughHandler(t, agent, profile.ID, "narrow-retry", 0, 38001)
	if failedPort != 10001 && failedPort != 10002 {
		t.Fatalf("first auto attempt chose %d outside 10001-10002", failedPort)
	}
	if (route.EntryPort != 10001 && route.EntryPort != 10002) || route.EntryPort == failedPort {
		t.Fatalf("retry chose %d (failed=%d), expected the other port in 10001-10002", route.EntryPort, failedPort)
	}
}
