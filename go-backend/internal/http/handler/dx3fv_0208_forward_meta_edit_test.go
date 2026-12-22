package handler

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0208_MetadataOnlyForwardUpdateSkipsAgentRPCAndPreservesHealth(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()

	fwd := &model.Forward{
		UserID:      1,
		UserName:    "admin_user",
		Name:        "S-Original",
		TunnelID:    0,
		RemoteAddr:  "127.0.0.1:41011",
		Strategy:    "fifo",
		Status:      1,
		Protocol:    "tcp+udp",
		CreatedTime: now,
		UpdatedTime: now,
	}
	if err := agent.h.repo.DB().Create(fwd).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: fwd.ID, NodeID: 1, Port: 30000}).Error; err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.BusinessHealth{
		BusinessType: businessHealthTypeForward,
		BusinessID:   fwd.ID,
		Status:       businessHealthStatusHealthy,
		LatencyMS:    42,
		CheckedTime:  now,
		UpdatedTime:  now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	beforeCmds := len(agent.commandsOfType("UpdateService"))
	req := ixPortRequest(t, http.MethodPost, "/api/v1/forward/update", map[string]interface{}{
		"id":             fwd.ID,
		"name":           "S-Renamed",
		"tunnelId":       0,
		"entryNodeId":    1,
		"inPort":         30000,
		"remoteAddr":     "127.0.0.1:41011",
		"protocol":       "tcp+udp",
		"trafficLimitGb": 10,
	}, 0)
	rec := httptest.NewRecorder()
	agent.h.forwardUpdate(rec, req)
	if code := ixPortResponseCode(t, rec); code != 0 {
		t.Fatalf("metadata-only update failed code=%d body=%s", code, rec.Body.String())
	}

	if got := len(agent.commandsOfType("UpdateService")); got != beforeCmds {
		t.Fatalf("expected 0 UpdateService RPCs on metadata-only edit, got %d", got-beforeCmds)
	}
	health, err := agent.h.repo.GetBusinessHealth(businessHealthTypeForward, fwd.ID)
	if err != nil || health == nil || health.Status != businessHealthStatusHealthy || health.LatencyMS != 42 {
		t.Fatalf("expected existing business_health preserved on metadata-only edit, got %+v err=%v", health, err)
	}
	updated, err := agent.h.getForwardRecord(fwd.ID)
	if err != nil || updated.Name != "S-Renamed" {
		t.Fatalf("expected updated name S-Renamed, got %+v err=%v", updated, err)
	}

	// Real landing change MUST still dispatch Agent RPC!
	req2 := ixPortRequest(t, http.MethodPost, "/api/v1/forward/update", map[string]interface{}{
		"id":             fwd.ID,
		"name":           "S-Renamed",
		"tunnelId":       0,
		"entryNodeId":    1,
		"inPort":         30000,
		"remoteAddr":     "127.0.0.1:41012",
		"protocol":       "tcp+udp",
		"trafficLimitGb": 10,
	}, 0)
	rec2 := httptest.NewRecorder()
	agent.h.forwardUpdate(rec2, req2)
	if code := ixPortResponseCode(t, rec2); code != 0 {
		t.Fatalf("landing edit failed code=%d body=%s", code, rec2.Body.String())
	}
	if len(agent.commandsOfType("UpdateService")) <= beforeCmds {
		t.Fatalf("expected UpdateService RPC on landing change, got none")
	}
}
