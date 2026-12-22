package handler

import (
	"context"
	"encoding/json"
	"strings"
	"testing"
	"time"

	"go-backend/internal/monitoring"
	"go-backend/internal/store/model"
)

func TestDX3FV0171_NoLoopbackAndSummedRealHopLatency(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	route := createIXRouteThroughHandler(t, agent, profile.ID, "r7-sum-latency", 24011, 38001)

	var probedPorts []int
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
			probedPorts = append(probedPorts, req.Port)
			if req.Port == route.IXPublicPort {
				return map[string]interface{}{"success": true, "averageTime": 7.5, "packetLoss": 0.0, "successCount": 1, "totalCount": 1}
			}
			return map[string]interface{}{"success": true, "averageTime": 152.5, "packetLoss": 0.0, "successCount": 1, "totalCount": 1}
		}
		return nil
	}

	obs := agent.h.probeBusinessHealth(context.Background(), businessHealthTarget{
		businessType: businessHealthTypeIXRoute,
		businessID:   route.ID,
		ixRoute:      route,
	})
	if obs.result != "pass" {
		t.Fatalf("expected pass, got %+v", obs)
	}
	if len(probedPorts) != 2 {
		t.Fatalf("expected 2 real-hop TcpPing calls, got %d (%v)", len(probedPorts), probedPorts)
	}
	for _, port := range probedPorts {
		if port == route.EntryPort {
			t.Fatalf("forbidden local entry-port loopback probe detected: %v", probedPorts)
		}
	}
	if obs.latencyMS != 160.0 {
		t.Fatalf("expected summed latency 160.0 (7.5 + 152.5), got %v", obs.latencyMS)
	}
}

func TestDX3FV0171_MissingEntryListenerFailsWithoutLoopbackDial(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()
	forward := model.Forward{
		ID: 171, UserID: 1, UserName: "admin_user", Name: "missing-listener-single",
		TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "198.51.100.10:41002",
		Strategy: "fifo", CreatedTime: now, UpdatedTime: now, Status: 1,
	}
	if err := agent.h.repo.DB().Create(&forward).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: forward.ID, NodeID: 1, Port: 31171}).Error; err != nil {
		t.Fatal(err)
	}
	agent.responseDataHook = func(command cleanupAgentCommand) map[string]interface{} {
		if command.Type == "CheckService" {
			raw, _ := json.Marshal(command.Data)
			var req struct {
				Names []string `json:"names"`
			}
			_ = json.Unmarshal(raw, &req)
			st := map[string]interface{}{}
			for _, n := range req.Names {
				st[n] = false
			}
			return map[string]interface{}{"statuses": st}
		}
		return map[string]interface{}{"success": true, "averageTime": 100.0, "packetLoss": 0.0}
	}

	obs := agent.h.probeBusinessHealth(context.Background(), businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   forward.ID,
		forward: &model.ForwardRecord{
			ID: forward.ID, UserID: forward.UserID, Name: forward.Name,
			TunnelID: 0, Protocol: forward.Protocol, RemoteAddr: forward.RemoteAddr, Status: 1,
		},
	})
	if obs.result != "fail" || obs.failureStage != "runtime" || !strings.Contains(obs.failureReason, "监听服务未运行") {
		t.Fatalf("expected runtime listener failure, got %+v", obs)
	}
	if got := len(agent.commandsOfType("TcpPing")); got != 0 {
		t.Fatalf("must not dial TcpPing when entry listener is down, got %d", got)
	}
}

func TestDX3FV0171_ThrottledBackgroundMonitorDefaults(t *testing.T) {
	if monitoring.DefaultTunnelQualityProbeIntervalSec < 60 {
		t.Fatalf("DefaultTunnelQualityProbeIntervalSec=%d, want >= 60", monitoring.DefaultTunnelQualityProbeIntervalSec)
	}
	limits := monitoring.DefaultServiceMonitorLimits()
	if limits.CheckerScanIntervalSec < 30 {
		t.Fatalf("CheckerScanIntervalSec=%d, want >= 30", limits.CheckerScanIntervalSec)
	}
}
