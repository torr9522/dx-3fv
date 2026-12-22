package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
)

func withAdminClaims(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{
		Sub:    "1",
		User:   "admin_user",
		RoleID: 0,
	}))
}

func TestPausedEditResumeAppliesUpdatedForwardTarget(t *testing.T) {
	a := newCleanupAgent(t)
	a.h.jwtSecret = "test-jwt-secret"
	now := time.Now().UnixMilli()
	// user id=1 (admin_user) is seeded by repo.Open
	if err := a.h.repo.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"port": "20000-20010", "status": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward(id, user_id, user_name, name, tunnel_id, remote_addr, strategy, in_flow, out_flow, created_time, updated_time, status, inx, protocol, traffic_limit_bytes, limit_paused)
		VALUES(101, 1, 'admin_user', 'paused-edit-fwd', 0, '198.51.100.10:41002', 'fifo', 0, 0, ?, ?, 0, 0, 'tcp', 0, 0)
	`, now, now).Error; err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.DB().Exec(`
		INSERT INTO forward_port(id, forward_id, node_id, port, in_ip) VALUES(1, 101, 1, 20001, '')
	`).Error; err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string]interface{}{"id": 101})
	req := withAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/forward/resume", bytes.NewReader(body)))
	rec := httptest.NewRecorder()
	a.h.forwardResume(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("unexpected http status %d: %s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code int    `json:"code"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Code != 0 {
		t.Fatalf("resume failed: %s", rec.Body.String())
	}
	updates := a.commandsOfType("UpdateService")
	if len(updates) == 0 {
		t.Fatalf("expected UpdateService on forwardResume to apply edited target, got commands=%+v", a.commands)
	}
	if !strings.Contains(string(updates[len(updates)-1].Data), "198.51.100.10:41002") {
		t.Fatalf("UpdateService payload did not contain edited landing 198.51.100.10:41002: %s", string(updates[len(updates)-1].Data))
	}
	if pauses := a.commandsOfType("PauseService"); len(pauses) != 0 {
		t.Fatalf("forwardResume must not re-pause resumed service after UpdateService, got PauseService=%+v", pauses)
	}
}

func TestPausedEditResumeRebuildsIXRouteRuntime(t *testing.T) {
	a := newCleanupAgent(t)
	a.h.jwtSecret = "test-jwt-secret"
	now := time.Now().UnixMilli()
	if err := a.h.repo.DB().Model(&model.Node{}).Where("id = ?", 1).Updates(map[string]interface{}{
		"server_ip": "127.0.0.1", "port": "20000-20020", "status": 1,
	}).Error; err != nil {
		t.Fatal(err)
	}
	// Node 2 is Entry, Node 1 (connected WS mock agent) is IX so reconcileIXRoute sends IX lane UpdateService to Node 1 first.
	if err := a.h.repo.DB().Create(&model.Node{ID: 2, Name: "entry-node", Secret: "entry-sec", ServerIP: "127.0.0.1", Port: "20000-20010", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	entryPool := &model.IXPortPool{NodeID: 2, Name: "entry-pool", Kind: "full", RangeStart: 20000, RangeEnd: 20010, NextPort: 20005, Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := a.h.repo.CreateIXPortPool(entryPool); err != nil {
		t.Fatal(err)
	}
	ixPool := &model.IXPortPool{NodeID: 1, Name: "ix-pool", Kind: "nat", RangeStart: 20011, RangeEnd: 20020, NextPort: 20011, Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := a.h.repo.CreateIXPortPool(ixPool); err != nil {
		t.Fatal(err)
	}
	entryRes := &model.IXPortResource{PoolID: entryPool.ID, NodeID: 2, PublicIP: "127.0.0.1", PublicPort: 20005, InternalPort: 20005, TCPMapped: true, UDPMapped: false, VerificationStatus: "verified", CreatedTime: now, UpdatedTime: now}
	if err := a.h.repo.SaveIXPortResource(entryRes); err != nil {
		t.Fatal(err)
	}
	ixRes := &model.IXPortResource{PoolID: ixPool.ID, NodeID: 1, PublicIP: "127.0.0.1", PublicPort: 20011, InternalPort: 20011, TCPMapped: true, UDPMapped: false, VerificationStatus: "verified", CreatedTime: now, UpdatedTime: now}
	if err := a.h.repo.SaveIXPortResource(ixRes); err != nil {
		t.Fatal(err)
	}
	profile := &model.IXPathProfile{Name: "p1", EntryNodeID: 2, IXNodeID: 1, EntryPoolID: entryPool.ID, IXPoolID: ixPool.ID, ProtocolMode: "tcp", Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := a.h.repo.CreateIXPathProfile(profile); err != nil {
		t.Fatal(err)
	}
	route := &model.IXRoute{
		Name: "paused-ix", PathProfileID: profile.ID,
		EntryPort: 20005, IXPublicPort: 20011, IXInternalPort: 20011,
		LandingHost: "198.51.100.1", LandingPort: 41004, ProtocolMode: "tcp",
		DesiredState: "paused", ObservedState: "paused", CreatedTime: now, UpdatedTime: now,
	}
	if err := a.h.repo.CreateIXRoute(route); err != nil {
		t.Fatal(err)
	}
	if err := a.h.repo.SetIXRouteState(route.ID, "paused", "paused", ""); err != nil {
		t.Fatal(err)
	}
	if _, err := a.h.repo.AllocateIXPorts(ixRoutePortAllocationRequest(entryPool.ID, 20005, []string{"tcp"}, ixRouteOwnerEntry, route.ID, true)); err != nil {
		t.Fatal(err)
	}
	if _, err := a.h.repo.AllocateIXPorts(ixRoutePortAllocationRequest(ixPool.ID, 20011, []string{"tcp"}, ixRouteOwnerIX, route.ID, false)); err != nil {
		t.Fatal(err)
	}
	initialRuntimes, err := a.h.buildIXRouteRuntimes(route, profile, *entryRes, *ixRes, []string{"tcp"})
	if err != nil {
		t.Fatal(err)
	}
	for i := range initialRuntimes {
		initialRuntimes[i].DesiredState = "paused"
		initialRuntimes[i].ObservedState = "paused"
	}
	if err := a.h.repo.SaveIXRouteRuntimes(initialRuntimes); err != nil {
		t.Fatal(err)
	}

	// Edit landing while paused: 198.51.100.1:41004 -> 198.51.100.2:41002
	updBody, _ := json.Marshal(map[string]interface{}{
		"id": route.ID, "name": "paused-ix", "pathProfileId": profile.ID,
		"entryPort": 20005, "ixPort": 20011,
		"landingHost": "198.51.100.2", "landingPort": 41002, "protocolMode": "tcp",
	})
	updReq := withAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/ix/route/update", bytes.NewReader(updBody)))
	updRec := httptest.NewRecorder()
	a.h.ixRouteUpdate(updRec, updReq)
	if !strings.Contains(updRec.Body.String(), `"code":0`) {
		t.Fatalf("paused ixRouteUpdate failed: %s", updRec.Body.String())
	}
	if len(a.commandsOfType("UpdateService")) != 0 {
		t.Fatalf("paused edit must not push UpdateService before resume: %+v", a.commands)
	}
	// Resume must push rebuilt config pointing to 198.51.100.2:41002
	resBody, _ := json.Marshal(map[string]interface{}{"id": route.ID})
	resReq := withAdminClaims(httptest.NewRequest(http.MethodPost, "/api/v1/ix/route/resume", bytes.NewReader(resBody)))
	resRec := httptest.NewRecorder()
	a.h.ixRouteResume(resRec, resReq)
	if !strings.Contains(resRec.Body.String(), `"code":0`) {
		t.Fatalf("ixRouteResume failed: %s", resRec.Body.String())
	}
	updates := a.commandsOfType("UpdateService")
	foundNewLanding := false
	for _, cmd := range updates {
		if strings.Contains(string(cmd.Data), "198.51.100.2:41002") {
			foundNewLanding = true
		}
	}
	if !foundNewLanding {
		t.Fatalf("ixRouteResume did not apply updated landing 198.51.100.2:41002; updates=%+v", updates)
	}
}
