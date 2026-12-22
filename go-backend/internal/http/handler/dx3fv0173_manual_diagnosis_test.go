package handler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0173_ManualDiagnosis5SamplesSumLatencyFaultLocalizationAndAutoIsolation(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "manual-5-sample-ix", 24731, 38001)

	// Pre-seed a healthy auto-probe snapshot to prove manual failure NEVER mutates auto-probe state!
	seedTime := time.Now().UnixMilli() - 5000
	if _, err := agent.h.repo.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType:    businessHealthTypeIXRoute,
		BusinessID:      route.ID,
		Status:          businessHealthStatusHealthy,
		LatencyMS:       150.0,
		DetailsJSON:     `{"ok":true}`,
		Generation:      777,
		CheckedTime:     seedTime,
		LastSuccessTime: seedTime,
		CreatedTime:     seedTime,
		UpdatedTime:     seedTime,
	}); err != nil {
		t.Fatal(err)
	}

	// Case 1: All hops succeed -> verify 5 samples per hop, summed latency 7.5 + 152.5 = 160.0, zero raw tokens.
	var counts []int
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "CheckService" {
			return map[string]interface{}{"statuses": map[string]interface{}{}}
		}
		if command.Type == "TcpPing" {
			raw, _ := json.Marshal(command.Data)
			var req struct {
				Port  int `json:"port"`
				Count int `json:"count"`
			}
			_ = json.Unmarshal(raw, &req)
			counts = append(counts, req.Count)
			if req.Port == route.IXPublicPort {
				return map[string]interface{}{"success": true, "averageTime": 7.5, "packetLoss": 0.0, "successCount": 5, "totalCount": 5}
			}
			return map[string]interface{}{"success": true, "averageTime": 152.5, "packetLoss": 20.0, "successCount": 4, "totalCount": 5}
		}
		return nil
	}

	res, err := agent.h.runIXRouteDiagnosis(route.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(counts) != 2 || counts[0] != 5 || counts[1] != 5 {
		t.Fatalf("expected 5 TCP Connect samples per real hop, got counts=%v", counts)
	}
	if res.OverallStatus != ixProbePass || res.EstimatedLatencyMS != 160.0 || res.TotalHops != 2 || res.SuccessHops != 2 || res.FailedHops != 0 {
		t.Fatalf("unexpected manual pass summary: %+v", res)
	}
	rawJSON, _ := json.Marshal(res)
	for _, forbidden := range []string{"controlled_payload_required", "udp_nonce_echo_required", "node_1"} {
		if strings.Contains(string(rawJSON), forbidden) {
			t.Fatalf("manual diagnosis JSON leaked forbidden token %q: %s", forbidden, string(rawJSON))
		}
	}

	// Case 2: Landing hop fails -> verify clean Chinese fault localization AND auto-probe state completely unchanged!
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "CheckService" {
			return map[string]interface{}{"statuses": map[string]interface{}{}}
		}
		if command.Type == "TcpPing" {
			raw, _ := json.Marshal(command.Data)
			var req struct {
				Port int `json:"port"`
			}
			_ = json.Unmarshal(raw, &req)
			if req.Port == route.IXPublicPort {
				return map[string]interface{}{"success": true, "averageTime": 7.5, "packetLoss": 0.0, "successCount": 5, "totalCount": 5}
			}
			return map[string]interface{}{"success": false, "errorMessage": "dial tcp 192.0.2.50:41002: connect: connection refused", "packetLoss": 100.0, "successCount": 0, "totalCount": 5}
		}
		return nil
	}

	failRes, err := agent.h.runIXRouteDiagnosis(route.ID)
	if err != nil {
		t.Fatal(err)
	}
	if failRes.OverallStatus != ixProbeFail || failRes.EstimatedLatencyMS != 0 || failRes.FailedHops != 1 {
		t.Fatalf("unexpected fail summary: %+v", failRes)
	}
	if !strings.Contains(failRes.FaultLocation, "→ 目标落地") || failRes.FaultReason != "目标端口拒绝连接" {
		t.Fatalf("unexpected Chinese fault localization: loc=%q reason=%q", failRes.FaultLocation, failRes.FaultReason)
	}

	// Verify auto-probe business_health record was NOT touched by manual diagnosis!
	afterHealth, err := agent.h.repo.GetBusinessHealth(businessHealthTypeIXRoute, route.ID)
	if err != nil || afterHealth == nil {
		t.Fatalf("GetBusinessHealth failed: %v", err)
	}
	if afterHealth.Status != businessHealthStatusHealthy || afterHealth.Generation != 777 || afterHealth.CheckedTime != seedTime || afterHealth.FailureStreak != 0 {
		t.Fatalf("manual diagnosis contaminated auto-probe state: %+v", afterHealth)
	}
}

func TestDX3FV0173_SingleForwardManualDiagnosisUses5SamplesAndUDPOnlyNotApplicable(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	fwdTCP := model.Forward{
		ID: 1731, UserID: 1, UserName: "admin_user", Name: "single-manual-tcp",
		TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "198.51.100.10:41002",
		Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	fwdUDP := model.Forward{
		ID: 1732, UserID: 1, UserName: "admin_user", Name: "single-manual-udp-only",
		TunnelID: 0, Protocol: "udp", RemoteAddr: "198.51.100.10:41002",
		Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	for _, f := range []model.Forward{fwdTCP, fwdUDP} {
		if err := agent.h.repo.DB().Create(&f).Error; err != nil {
			t.Fatal(err)
		}
		if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: f.ID, NodeID: 1, Port: 30000 + int(f.ID)}).Error; err != nil {
			t.Fatal(err)
		}
	}

	gotCount := 0
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "TcpPing" {
			raw, _ := json.Marshal(command.Data)
			var req struct {
				Count int `json:"count"`
			}
			_ = json.Unmarshal(raw, &req)
			gotCount = req.Count
			return map[string]interface{}{"success": true, "averageTime": 168.4, "packetLoss": 0.0, "successCount": 5, "totalCount": 5}
		}
		return nil
	}

	payload, err := agent.h.diagnoseForwardRuntime(context.Background(), &forwardRecord{
		ID: fwdTCP.ID, Name: fwdTCP.Name, TunnelID: 0, Protocol: fwdTCP.Protocol, RemoteAddr: fwdTCP.RemoteAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if gotCount != 5 {
		t.Fatalf("expected 5 TCP samples for single forward manual diagnosis, got %d", gotCount)
	}
	if payload["overallStatus"] != "PASS" || numberFromCommand(payload, "estimatedLatencyMs") != 168.4 {
		t.Fatalf("unexpected single forward manual summary: %+v", payload)
	}

	udpPayload, err := agent.h.diagnoseForwardRuntime(context.Background(), &forwardRecord{
		ID: fwdUDP.ID, Name: fwdUDP.Name, TunnelID: 0, Protocol: fwdUDP.Protocol, RemoteAddr: fwdUDP.RemoteAddr,
	})
	if err != nil {
		t.Fatal(err)
	}
	if udpPayload["overallStatus"] != "TCP_NOT_APPLICABLE" || !asBool(udpPayload["tcpNotApplicable"], false) {
		t.Fatalf("expected TCP_NOT_APPLICABLE for UDP-only single forward, got %+v", udpPayload)
	}
}
