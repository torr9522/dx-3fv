package handler

import (
	"database/sql"
	"sync"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestBuildBusinessHealthSnapshotFailureAndRecoveryHysteresis(t *testing.T) {
	target := businessHealthTarget{businessType: businessHealthTypeForward, businessID: 9}
	failure := businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "timeout", details: []interface{}{}}

	first, err := buildBusinessHealthSnapshot(nil, target, failure, 1, 1000)
	if err != nil {
		t.Fatalf("first failure: %v", err)
	}
	if first.Status != businessHealthStatusDegraded || first.FailureStreak != 1 {
		t.Fatalf("first failure = %#v", first)
	}

	second, err := buildBusinessHealthSnapshot(first, target, failure, 2, 2000)
	if err != nil {
		t.Fatalf("second failure: %v", err)
	}
	if second.Status != businessHealthStatusTimeout || second.FailureStreak != 2 {
		t.Fatalf("second failure = %#v", second)
	}

	pass := businessProbeObservation{result: "pass", latencyMS: 12.5, details: map[string]interface{}{"ok": true}}
	recovering, err := buildBusinessHealthSnapshot(second, target, pass, 3, 3000)
	if err != nil {
		t.Fatalf("first recovery: %v", err)
	}
	if recovering.Status != businessHealthStatusRecovering || recovering.SuccessStreak != 1 {
		t.Fatalf("first recovery = %#v", recovering)
	}

	healthy, err := buildBusinessHealthSnapshot(recovering, target, pass, 4, 4000)
	if err != nil {
		t.Fatalf("second recovery: %v", err)
	}
	if healthy.Status != businessHealthStatusHealthy || healthy.SuccessStreak != 2 || healthy.RecoveredTime != 4000 {
		t.Fatalf("second recovery = %#v", healthy)
	}
}

func TestBuildBusinessHealthSnapshotKeepsUDPUnverifiedDistinct(t *testing.T) {
	target := businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: 5}
	item, err := buildBusinessHealthSnapshot(nil, target, businessProbeObservation{
		result: "unverified", details: []model.IXRouteDiagnosis{},
	}, 1, 1000)
	if err != nil {
		t.Fatalf("build: %v", err)
	}
	if item.Status != businessHealthStatusUnverified || item.Status == businessHealthStatusHealthy {
		t.Fatalf("unexpected status: %s", item.Status)
	}
}

func TestObservationFromForwardDiagnosisUsesTCPPassWhenUDPIsUnverified(t *testing.T) {
	payload := map[string]interface{}{"results": []map[string]interface{}{
		{"protocol": "tcp", "status": "PASS", "success": true, "averageTime": 10.0},
		{"protocol": "udp", "status": "UNVERIFIED", "success": false},
	}}
	observation := observationFromForwardDiagnosis(payload)
	if observation.result != "pass" {
		t.Fatalf("result = %q", observation.result)
	}
}

func TestObservationFromForwardDiagnosisIgnoresUDPFailure(t *testing.T) {
	payload := map[string]interface{}{"results": []map[string]interface{}{
		{"protocol": "tcp", "status": "PASS", "success": true, "averageTime": 7.0},
		{"protocol": "udp", "status": "FAIL", "success": false, "message": "UDP timeout"},
	}}
	observation := observationFromForwardDiagnosis(payload)
	if observation.result != "pass" || observation.latencyMS != 7 {
		t.Fatalf("observation = %#v", observation)
	}
}

func TestObservationFromForwardDiagnosisDoesNotInventTCPResult(t *testing.T) {
	payload := map[string]interface{}{"results": []map[string]interface{}{
		{"protocol": "udp", "status": "PASS", "success": true, "averageTime": 7.0},
	}}
	observation := observationFromForwardDiagnosis(payload)
	if observation.result != "unverified" || observation.failureReason != "TCP 全链路未返回可验证结果" {
		t.Fatalf("observation = %#v", observation)
	}
}

func TestObservationFromForwardDiagnosisKeepsUnverifiedTCPLegUnverified(t *testing.T) {
	payload := map[string]interface{}{"results": []map[string]interface{}{
		{"protocol": "tcp", "status": "PASS", "success": true, "averageTime": 7.0},
		{"protocol": "tcp", "status": "UNVERIFIED", "success": false},
	}}
	observation := observationFromForwardDiagnosis(payload)
	if observation.result != "unverified" || observation.failureReason != "TCP 全链路未返回可验证结果" {
		t.Fatalf("observation = %#v", observation)
	}
}

func TestObservationFromIXDiagnosisUsesOnlyTCPLegs(t *testing.T) {
	result := &ixRouteDiagnosisResult{Legs: []ixRouteProbeLeg{
		{Protocol: "tcp", Leg: "gz_to_ix", Status: ixProbePass, LatencyMS: 4},
		{Protocol: "tcp", Leg: "ix_to_landing", Status: ixProbePass, LatencyMS: 8},
		{Protocol: "udp", Leg: "end_to_end", Status: ixProbeFail, Error: "UDP timeout"},
	}}
	observation := observationFromIXDiagnosis(result)
	if observation.result != "pass" || observation.latencyMS != 12 {
		t.Fatalf("observation = %#v, want summed TCP hop latency 12", observation)
	}
}

func TestAutomaticBusinessProbeLeavesUDPOnlyUnverifiedWithoutCommands(t *testing.T) {
	agent := newCleanupAgent(t)
	observation := agent.h.probeBusinessHealth(t.Context(), businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   93,
		forward: &model.ForwardRecord{
			ID: 93, Name: "udp-only", Protocol: "udp", Status: 1,
		},
	})
	if observation.result != "unverified" || observation.failureReason != "TCP 不适用/未检测" {
		t.Fatalf("observation = %#v", observation)
	}
	if len(agent.commandsOfType("TcpPing")) != 0 || len(agent.commandsOfType("UdpPing")) != 0 || len(agent.commandsOfType("EchoProbe")) != 0 {
		t.Fatal("UDP-only automatic health must not dispatch network probes")
	}
}

func TestAutomaticIXRouteProbeDispatchesOnlyTCP(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "automatic-tcp-only", 24001, 38001)
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" {
			return map[string]interface{}{"success": true, "averageTime": 5.0, "packetLoss": 0.0}
		}
		return nil
	}

	observation := agent.h.probeBusinessHealth(t.Context(), businessHealthTarget{
		businessType: businessHealthTypeIXRoute,
		businessID:   route.ID,
		ixRoute:      route,
	})
	if observation.result != "pass" {
		t.Fatalf("observation = %#v", observation)
	}
	if got := len(agent.commandsOfType("TcpPing")); got != 2 {
		t.Fatalf("TCP commands = %d, want 2 real-network-hop legs (no loopback)", got)
	}
	if observation.latencyMS != 10.0 {
		t.Fatalf("estimated chain latency = %v, want 10.0 (sum of 5+5ms hops)", observation.latencyMS)
	}
	if len(agent.commandsOfType("UdpPing")) != 0 || len(agent.commandsOfType("EchoProbe")) != 0 {
		t.Fatal("automatic IX route health dispatched UDP/Echo work")
	}
	if result, err := agent.h.repo.GetLatestIXRouteDiagnosis(route.ID); err != nil || result != nil {
		t.Fatalf("automatic health wrote manual history: result=%#v err=%v", result, err)
	}
}

func TestAutomaticAndManualIXDiagnosisKeepStateAndResourcesIndependent(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "concurrent-isolation", 24001, 38001)
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		switch command.Type {
		case "TcpPing":
			return map[string]interface{}{"success": true, "averageTime": 5.0, "packetLoss": 0.0}
		case "EchoProbe":
			return map[string]interface{}{"success": true, "latencyMs": 9.0}
		default:
			return nil
		}
	}

	count := func(value interface{}) int64 {
		t.Helper()
		var total int64
		if err := agent.h.repo.DB().Model(value).Count(&total).Error; err != nil {
			t.Fatal(err)
		}
		return total
	}
	runtimesBefore := count(&model.IXRouteRuntime{})
	leasesBefore := count(&model.IXPortLease{})

	var wg sync.WaitGroup
	manualErr := make(chan error, 1)
	wg.Add(2)
	go func() {
		defer wg.Done()
		_, err := agent.h.runIXRouteDiagnosis(route.ID)
		manualErr <- err
	}()
	go func() {
		defer wg.Done()
		agent.h.checkBusinessHealthTarget(t.Context(), businessHealthTarget{
			businessType: businessHealthTypeIXRoute,
			businessID:   route.ID,
			ixRoute:      route,
		})
	}()
	wg.Wait()
	if err := <-manualErr; err != nil {
		t.Fatal(err)
	}

	var manualRows int64
	if err := agent.h.repo.DB().Model(&model.IXRouteDiagnosis{}).Where("route_id = ?", route.ID).Count(&manualRows).Error; err != nil {
		t.Fatal(err)
	}
	if manualRows != 1 {
		t.Fatalf("manual history rows=%d want=1", manualRows)
	}
	latest, err := agent.h.repo.GetLatestIXRouteDiagnosis(route.ID)
	if err != nil || latest == nil || latest.Diagnosis.PayloadEcho {
		t.Fatalf("manual evidence missing after concurrent auto check: latest=%#v err=%v", latest, err)
	}
	health, err := agent.h.repo.GetBusinessHealth(businessHealthTypeIXRoute, route.ID)
	if err != nil || health == nil || health.Status != businessHealthStatusHealthy {
		t.Fatalf("automatic health missing after concurrent manual check: health=%#v err=%v", health, err)
	}
	if count(&model.IXRouteRuntime{}) != runtimesBefore || count(&model.IXPortLease{}) != leasesBefore {
		t.Fatal("diagnosis changed Runtime or Lease ownership")
	}
	if len(agent.commandsOfType("UdpPing")) != 0 {
		t.Fatal("concurrent diagnosis dispatched legacy UDP dial probe")
	}
}

func TestAutomaticTunnelProbeSkipsUDPTransportProbeAndUsesTCPBusinessPath(t *testing.T) {
	agent, _ := setupIXRouteControlPlane(t)
	now := time.Now().UnixMilli()
	tunnel := model.Tunnel{ID: 94, Name: "quic-relay", Type: 2, Protocol: "quic", Flow: 1, TrafficRatio: 1, Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := agent.h.repo.DB().Create(&tunnel).Error; err != nil {
		t.Fatal(err)
	}
	chains := []model.ChainTunnel{
		{TunnelID: tunnel.ID, ChainType: "1", NodeID: 1, Protocol: sql.NullString{String: "quic", Valid: true}},
		{TunnelID: tunnel.ID, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38001, Valid: true}, Protocol: sql.NullString{String: "quic", Valid: true}},
	}
	if err := agent.h.repo.DB().Create(&chains).Error; err != nil {
		t.Fatal(err)
	}
	forward := model.Forward{ID: 94, UserID: 1, UserName: "admin_user", Name: "tcp-over-quic", TunnelID: tunnel.ID, Protocol: "tcp", RemoteAddr: "127.0.0.1:8080", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := agent.h.repo.DB().Create(&forward).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 39094}).Error; err != nil {
		t.Fatal(err)
	}
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" {
			return map[string]interface{}{"success": true, "averageTime": 4.0, "packetLoss": 0.0}
		}
		return nil
	}

	observation := agent.h.probeBusinessHealth(t.Context(), businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   forward.ID,
		forward: &model.ForwardRecord{
			ID: forward.ID, Name: forward.Name, TunnelID: forward.TunnelID,
			Protocol: forward.Protocol, RemoteAddr: forward.RemoteAddr, Status: forward.Status,
		},
	})
	if observation.result != "pass" {
		t.Fatalf("observation = %#v", observation)
	}
	if len(agent.commandsOfType("UdpPing")) != 0 || len(agent.commandsOfType("EchoProbe")) != 0 {
		t.Fatal("automatic tunnel health dispatched UDP/Echo work")
	}
	if got := len(agent.commandsOfType("TcpPing")); got != 1 {
		t.Fatalf("TCP commands = %d, want 1 real-network landing hop (no loopback entry dial)", got)
	}
}

func TestAutomaticBusinessProbeDoesNotChangeTrafficCounters(t *testing.T) {
	agent := newCleanupAgent(t)
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" {
			return map[string]interface{}{"success": true, "averageTime": 4.5, "packetLoss": 0.0}
		}
		return nil
	}
	now := time.Now().UnixMilli()
	forward := model.Forward{
		ID: 90, UserID: 1, UserName: "admin_user", Name: "health-flow-isolation",
		TunnelID: 0, Protocol: "tcp", RemoteAddr: "192.0.2.90:443", Strategy: "fifo",
		InFlow: 1234, OutFlow: 5678, CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	if err := agent.h.repo.DB().Create(&forward).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 39090}).Error; err != nil {
		t.Fatal(err)
	}

	target := businessHealthTarget{businessType: businessHealthTypeForward, businessID: forward.ID, forward: &model.ForwardRecord{
		ID: forward.ID, UserID: forward.UserID, UserName: forward.UserName, Name: forward.Name,
		TunnelID: forward.TunnelID, Protocol: forward.Protocol, RemoteAddr: forward.RemoteAddr,
		Strategy: forward.Strategy, Status: forward.Status,
	}}
	agent.h.checkBusinessHealthTarget(t.Context(), target)

	var stored model.Forward
	if err := agent.h.repo.DB().First(&stored, forward.ID).Error; err != nil {
		t.Fatal(err)
	}
	if stored.InFlow != forward.InFlow || stored.OutFlow != forward.OutFlow {
		t.Fatalf("health probe changed traffic from %d/%d to %d/%d", forward.InFlow, forward.OutFlow, stored.InFlow, stored.OutFlow)
	}
	if health, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, forward.ID); err != nil || health == nil {
		t.Fatalf("health snapshot missing after probe: health=%#v err=%v", health, err)
	}
}

func TestNodeOfflineOnlyDegradesDependentBusiness(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	if err := agent.h.repo.DB().Create(&model.Node{ID: 2, Name: "other-node", Secret: "other", ServerIP: "127.0.0.2", Port: "30001", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	forwards := []model.Forward{
		{ID: 91, UserID: 1, UserName: "admin_user", Name: "dependent", Protocol: "tcp", RemoteAddr: "192.0.2.91:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		{ID: 92, UserID: 1, UserName: "admin_user", Name: "independent", Protocol: "tcp", RemoteAddr: "192.0.2.92:443", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
	}
	if err := agent.h.repo.DB().Create(&forwards).Error; err != nil {
		t.Fatal(err)
	}
	ports := []model.ForwardPort{{ForwardID: 91, NodeID: 1, Port: 39091}, {ForwardID: 92, NodeID: 2, Port: 39092}}
	if err := agent.h.repo.DB().Create(&ports).Error; err != nil {
		t.Fatal(err)
	}
	for _, id := range []int64{91, 92} {
		item := &model.BusinessHealth{BusinessType: businessHealthTypeForward, BusinessID: id, Status: businessHealthStatusHealthy, DetailsJSON: `{}`, Generation: id, CheckedTime: now, LastSuccessTime: now, CreatedTime: now, UpdatedTime: now}
		if _, err := agent.h.repo.SaveBusinessHealthIfNewer(item); err != nil {
			t.Fatal(err)
		}
	}

	agent.h.onNodeOffline(1)
	dependent, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, 91)
	if err != nil {
		t.Fatal(err)
	}
	independent, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, 92)
	if err != nil {
		t.Fatal(err)
	}
	if dependent == nil || dependent.Status != businessHealthStatusDegraded || dependent.FailureStage != "entry_offline" && dependent.FailureStage != "agent" {
		t.Fatalf("dependent health=%#v", dependent)
	}
	if independent == nil || independent.Status != businessHealthStatusHealthy || independent.Generation != 92 {
		t.Fatalf("independent health changed=%#v", independent)
	}
}
