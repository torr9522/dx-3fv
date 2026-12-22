package handler

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0166_EditPausedForwardDoesNotRestartOfflineAgentService(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "paused_edit.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	// Node is offline (status=0, no WS connected); if forwardUpdate tried to sync runtime it would fail!
	node := &model.Node{Name: "gz-offline", Secret: "s1", ServerIP: "10.0.0.1", ServerIPV4: sql.NullString{String: "10.0.0.1", Valid: true}, Port: "10000-65535", CreatedTime: now, Status: 0}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}
	fwd := &model.Forward{
		UserID: 1, UserName: "admin_user", Name: "paused-single",
		TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "192.0.2.10:41001",
		Strategy: "fifo", InFlow: 300 * 1024 * 1024, OutFlow: 0,
		TrafficLimitBytes: 100 * 1024 * 1024, LimitPaused: 1,
		CreatedTime: now, Status: 0,
	}
	if err := r.DB().Create(fwd).Error; err != nil {
		t.Fatalf("create forward: %v", err)
	}
	fp := &model.ForwardPort{ForwardID: fwd.ID, NodeID: node.ID, Port: 21001}
	if err := r.DB().Create(fp).Error; err != nil {
		t.Fatalf("create forward_port: %v", err)
	}

	h := New(r, "test-jwt-secret")
	_ = auth.GenerateToken

	// Edit name, landing addr, and raise limit to 1 GB while paused
	body, _ := json.Marshal(map[string]interface{}{
		"id":             fwd.ID,
		"name":           "paused-single-renamed",
		"tunnelId":       0,
		"entryNodeId":    node.ID,
		"inPort":         21001,
		"protocol":       "tcp+udp",
		"remoteAddr":     "192.0.2.20:41002",
		"strategy":       "fifo",
		"trafficLimitGb": 1,
	})
	req := attachAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/forward/update", bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.forwardUpdate(rec, req)

	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected paused forward update to succeed without contacting agent, got code=%d msg=%s", resp.Code, resp.Msg)
	}

	var stored model.Forward
	if err := r.DB().First(&stored, fwd.ID).Error; err != nil {
		t.Fatalf("reload forward: %v", err)
	}
	if stored.Status != 0 {
		t.Fatalf("expected forward to stay paused (status=0), got %d", stored.Status)
	}
	if stored.LimitPaused != 0 {
		t.Fatalf("expected limit_paused cleared when raising limit above used traffic, got %d", stored.LimitPaused)
	}
	if stored.Name != "paused-single-renamed" || stored.RemoteAddr != "192.0.2.20:41002" {
		t.Fatalf("unexpected updated fields: name=%q remote=%q", stored.Name, stored.RemoteAddr)
	}
}

func TestDX3FV0166_EditPausedIXRouteLandingAndLimitPreservesPause(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "paused_ix.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	route := &model.IXRoute{
		PathProfileID:     1,
		Name:              "paused-ix",
		EntryPort:         23001,
		IXPublicPort:      38001,
		IXInternalPort:    38001,
		LandingHost:       "192.0.2.10",
		LandingPort:       41001,
		ProtocolMode:      "tcp_udp",
		DesiredState:      "paused",
		ObservedState:     "paused",
		InFlow:            300 * 1024 * 1024,
		TrafficLimitBytes: 100 * 1024 * 1024,
		LimitPaused:       1,
		CreatedTime:       now,
		UpdatedTime:       now,
	}
	if err := r.DB().Create(route).Error; err != nil {
		t.Fatalf("create route: %v", err)
	}

	h := New(r, "test-jwt-secret")
	body, _ := json.Marshal(map[string]interface{}{
		"id":             route.ID,
		"pathProfileId":  1,
		"name":           "paused-ix-renamed",
		"entryPort":      23001,
		"ixPort":         38001,
		"landingHost":    "192.0.2.99",
		"landingPort":    41004,
		"protocolMode":   "tcp_udp",
		"trafficLimitGb": 1,
	})
	req := attachAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/ix-route/update", bytes.NewReader(body)))
	req.Header.Set("Content-Type", "application/json")
	rec := httptest.NewRecorder()
	h.ixRouteUpdate(rec, req)

	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected paused IX route update to succeed, got code=%d msg=%s", resp.Code, resp.Msg)
	}
	stored, err := r.GetIXRoute(route.ID)
	if err != nil {
		t.Fatalf("reload route: %v", err)
	}
	if stored.DesiredState != "paused" || stored.LimitPaused != 0 || stored.LandingHost != "192.0.2.99" || stored.LandingPort != 41004 || stored.EntryPort != 23001 || stored.IXPublicPort != 38001 {
		t.Fatalf("unexpected paused IX route state: %+v", stored)
	}
}
