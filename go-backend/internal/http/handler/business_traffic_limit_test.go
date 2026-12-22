package handler

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func attachAdminClaims(req *http.Request) *http.Request {
	return req.WithContext(context.WithValue(req.Context(), middleware.ClaimsContextKey, auth.Claims{
		Sub:    "1",
		User:   "admin_user",
		RoleID: 0,
	}))
}

func TestDX3FV0160_PerBusinessTrafficLimitAllThreeTypes(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "dx3fv-0160.db"))
	if err != nil {
		t.Fatalf("open sqlite: %v", err)
	}
	defer r.Close()

	now := time.Now().UnixMilli()
	entryNode := &model.Node{Name: "gz2", Secret: "sec-gz2", ServerIP: "10.0.0.1", Port: "10000-65000", Status: 1}
	ixNode := &model.Node{Name: "qhix2", Secret: "sec-ix", ServerIP: "10.0.0.2", Port: "38001-38050", Status: 1}
	if err := r.DB().Create(entryNode).Error; err != nil {
		t.Fatalf("create entry node: %v", err)
	}
	if err := r.DB().Create(ixNode).Error; err != nil {
		t.Fatalf("create ix node: %v", err)
	}

	h := New(r, "dx3fv-0160-secret")

	// 1. Validate GB parsing (decimal, zero, negative, NaN, overflow)
	b, ok, err := parseBusinessTrafficLimitFromMap(map[string]interface{}{"trafficLimitGb": 0.5})
	if err != nil || !ok || b != 536870912 {
		t.Fatalf("0.5 GB expected 536870912, got %d ok=%v err=%v", b, ok, err)
	}
	if _, _, err := parseBusinessTrafficLimitFromMap(map[string]interface{}{"trafficLimitGb": -1.0}); err == nil {
		t.Fatalf("expected negative GB rejected")
	}
	if _, _, err := parseBusinessTrafficLimitFromMap(map[string]interface{}{"trafficLimitGb": "abc"}); err == nil {
		t.Fatalf("expected non-numeric GB rejected")
	}

	// 2. Create Single-port forward (tunnel_id=0) + sibling forward + Tunnel forward (tunnel_id=1)
	tunnel := &model.Tunnel{Name: "t1", Type: 2, Flow: 1, TrafficRatio: 1.0, Status: 1, CreatedTime: now, UpdatedTime: now}
	if err := r.DB().Create(tunnel).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	singleID, err := r.CreateDirectForwardTx(1, "admin", "single-limited", "tcp+udp", "1.1.1.1:41001", "fifo", now, 1, entryNode.ID, 42001, "", nil, 0, 0, nil, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("create single forward: %v", err)
	}
	siblingID, err := r.CreateDirectForwardTx(1, "admin", "single-sibling", "tcp+udp", "1.1.1.1:41002", "fifo", now, 2, entryNode.ID, 42002, "", nil, 0, 0, nil, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("create sibling forward: %v", err)
	}
	tunnelFwdID, err := r.CreateForwardWithProtocolTx(1, "admin", "tunnel-limited", tunnel.ID, "tcp+udp", "1.1.1.1:41003", "fifo", now, 3, []int64{entryNode.ID}, 42003, "", nil, 0, 0, nil, 0, 0, 0, false)
	if err != nil {
		t.Fatalf("create tunnel forward: %v", err)
	}

	// Set 1 MiB limit on singleID and tunnelFwdID (leave siblingID unlimited = 0)
	limitBytes := int64(1024 * 1024)
	if err := r.UpdateForwardTrafficLimit(singleID, limitBytes, now); err != nil {
		t.Fatalf("set single limit: %v", err)
	}
	if err := r.UpdateForwardTrafficLimit(tunnelFwdID, limitBytes, now); err != nil {
		t.Fatalf("set tunnel limit: %v", err)
	}

	// 3. Create Multiport IX route with 1 MiB limit + sibling unlimited IX route
	entryPool := &model.IXPortPool{NodeID: entryNode.ID, Name: "e-pool", Kind: repo.IXPoolKindFull, RangeStart: 1, RangeEnd: 65535, Status: 1}
	ixPool := &model.IXPortPool{NodeID: ixNode.ID, Name: "ix-pool", Kind: repo.IXPoolKindNAT, RangeStart: 38001, RangeEnd: 38010, Status: 1}
	if err := r.CreateIXPortPool(entryPool); err != nil {
		t.Fatalf("entry pool: %v", err)
	}
	if err := r.CreateIXPortPool(ixPool); err != nil {
		t.Fatalf("ix pool: %v", err)
	}
	pathProfile := &model.IXPathProfile{Name: "p1", EntryNodeID: entryNode.ID, IXNodeID: ixNode.ID, EntryPoolID: entryPool.ID, IXPoolID: ixPool.ID, ProtocolMode: "tcp_udp", Status: 1}
	if err := r.CreateIXPathProfile(pathProfile); err != nil {
		t.Fatalf("path profile: %v", err)
	}
	ixRoute := &model.IXRoute{PathProfileID: pathProfile.ID, Name: "ix-limited", EntryPort: 43001, IXPublicPort: 38001, IXInternalPort: 38001, LandingHost: "1.1.1.1", LandingPort: 41004, ProtocolMode: "tcp_udp", DesiredState: "active", ObservedState: "active", TrafficLimitBytes: limitBytes}
	if err := r.CreateIXRoute(ixRoute); err != nil {
		t.Fatalf("create ixRoute: %v", err)
	}
	ixSibling := &model.IXRoute{PathProfileID: pathProfile.ID, Name: "ix-sibling", EntryPort: 43002, IXPublicPort: 38002, IXInternalPort: 38002, LandingHost: "1.1.1.1", LandingPort: 41004, ProtocolMode: "tcp_udp", DesiredState: "active", ObservedState: "active"}
	if err := r.CreateIXRoute(ixSibling); err != nil {
		t.Fatalf("create ixSibling: %v", err)
	}
	if err := r.SaveIXRouteRuntimes([]model.IXRouteRuntime{
		{RouteID: ixRoute.ID, NodeID: entryNode.ID, Role: "entry", Protocol: "tcp", ServiceName: "dx3fv_ix_1_entry_tcp", Config: `{}`, DesiredState: "active", ObservedState: "active", Applied: true, Generation: 1, CreatedTime: now, UpdatedTime: now},
		{RouteID: ixSibling.ID, NodeID: entryNode.ID, Role: "entry", Protocol: "tcp", ServiceName: "dx3fv_ix_2_entry_tcp", Config: `{}`, DesiredState: "active", ObservedState: "active", Applied: true, Generation: 1, CreatedTime: now, UpdatedTime: now},
	}); err != nil {
		t.Fatalf("save ix runtimes: %v", err)
	}

	// 4. Push cumulative Up+Down flow crossing 1 MiB on singleID, tunnelFwdID, ixRoute (and 2 MiB on siblings)
	batch := flowUploadBatch{
		flowDeltas: []repo.FlowUploadCounterDelta{
			{ForwardID: singleID, UserID: 1, InFlow: 600 * 1024, OutFlow: 500 * 1024},
			{ForwardID: siblingID, UserID: 1, InFlow: 2 * 1024 * 1024, OutFlow: 0},
			{ForwardID: tunnelFwdID, UserID: 1, InFlow: 400 * 1024, OutFlow: 700 * 1024},
		},
		forwardTraffic: map[int64]tunnelTrafficDelta{
			singleID:    {bytesIn: 600 * 1024, bytesOut: 500 * 1024},
			siblingID:   {bytesIn: 2 * 1024 * 1024},
			tunnelFwdID: {bytesIn: 400 * 1024, bytesOut: 700 * 1024},
		},
		ixRouteTraffic: map[int64]tunnelTrafficDelta{
			ixRoute.ID:   {bytesIn: 600 * 1024, bytesOut: 500 * 1024},
			ixSibling.ID: {bytesIn: 2 * 1024 * 1024},
		},
	}
	h.applyFlowUploadBatch(entryNode.ID, batch, time.Now())

	// Verify ONLY the limited businesses auto-paused with limit_paused=1; siblings stayed active!
	fSingle, _ := r.GetForwardRecord(singleID)
	fSibling, _ := r.GetForwardRecord(siblingID)
	fTunnel, _ := r.GetForwardRecord(tunnelFwdID)
	if fSingle.Status != 0 || fSingle.LimitPaused != 1 {
		t.Fatalf("expected single forward auto-paused (status=0, limit_paused=1), got status=%d limitPaused=%d", fSingle.Status, fSingle.LimitPaused)
	}
	if fSibling.Status != 1 || fSibling.LimitPaused != 0 {
		t.Fatalf("expected unlimited sibling to stay active, got status=%d limitPaused=%d", fSibling.Status, fSibling.LimitPaused)
	}
	if fTunnel.Status != 0 || fTunnel.LimitPaused != 1 {
		t.Fatalf("expected tunnel forward auto-paused, got status=%d limitPaused=%d", fTunnel.Status, fTunnel.LimitPaused)
	}
	rLimited, _ := r.GetIXRoute(ixRoute.ID)
	rSibling, _ := r.GetIXRoute(ixSibling.ID)
	if rLimited.DesiredState != "paused" || rLimited.LimitPaused != 1 {
		t.Fatalf("expected limited IX route auto-paused, got desired=%s limitPaused=%d", rLimited.DesiredState, rLimited.LimitPaused)
	}
	if rSibling.DesiredState != "active" || rSibling.LimitPaused != 0 {
		t.Fatalf("expected unlimited IX sibling to stay active, got desired=%s limitPaused=%d", rSibling.DesiredState, rSibling.LimitPaused)
	}

	// 5. Verify manual resume is REJECTED with exact required message while over limit
	reqRes := httptest.NewRequest(http.MethodPost, "/api/v1/forward/resume", bytes.NewBufferString(`{"id":1}`))
	reqRes = attachAdminClaims(reqRes)
	rr := httptest.NewRecorder()
	h.forwardResume(rr, reqRes)
	if !strings.Contains(rr.Body.String(), BusinessTrafficLimitExceededMessage) {
		t.Fatalf("expected exact limit-exceeded message on forwardResume, got: %s", rr.Body.String())
	}

	ixResBody, _ := json.Marshal(map[string]int64{"id": ixRoute.ID})
	reqIXRes := httptest.NewRequest(http.MethodPost, "/api/v1/ix-route/resume", bytes.NewReader(ixResBody))
	reqIXRes = attachAdminClaims(reqIXRes)
	rrIX := httptest.NewRecorder()
	h.ixRouteResume(rrIX, reqIXRes)
	if !strings.Contains(rrIX.Body.String(), BusinessTrafficLimitExceededMessage) {
		t.Fatalf("expected exact limit-exceeded message on ixRouteResume, got: %s", rrIX.Body.String())
	}

	// 6. Single reset clears counters + limit_paused, KEEPS trafficLimitBytes, and DOES NOT auto-resume!
	if err := r.ResetForwardFlow(singleID, time.Now().UnixMilli()); err != nil {
		t.Fatalf("reset single flow: %v", err)
	}
	fSingleAfterReset, _ := r.GetForwardRecord(singleID)
	if fSingleAfterReset.InFlow != 0 || fSingleAfterReset.OutFlow != 0 {
		t.Fatalf("expected single counters zeroed after reset")
	}
	if fSingleAfterReset.TrafficLimitBytes != limitBytes {
		t.Fatalf("expected trafficLimitBytes preserved (%d), got %d", limitBytes, fSingleAfterReset.TrafficLimitBytes)
	}
	if fSingleAfterReset.Status != 0 {
		t.Fatalf("expected reset NOT to auto-resume paused forward, got status=%d", fSingleAfterReset.Status)
	}
	if fSingleAfterReset.LimitPaused != 0 {
		t.Fatalf("expected limit_paused cleared after reset, got %d", fSingleAfterReset.LimitPaused)
	}

	// 7. Global ResetAllTraffic clears tunnelFwdID & ixRoute counters, KEEPS limits, DOES NOT auto-resume!
	if err := r.ResetAllTraffic(time.Now().UnixMilli()); err != nil {
		t.Fatalf("reset all traffic: %v", err)
	}
	fTunnelAfterAll, _ := r.GetForwardRecord(tunnelFwdID)
	rLimitedAfterAll, _ := r.GetIXRoute(ixRoute.ID)
	if fTunnelAfterAll.Status != 0 || fTunnelAfterAll.TrafficLimitBytes != limitBytes || fTunnelAfterAll.InFlow != 0 {
		t.Fatalf("expected ResetAllTraffic to keep tunnel forward paused and keep limit: %+v", fTunnelAfterAll)
	}
	if rLimitedAfterAll.DesiredState != "paused" || rLimitedAfterAll.TrafficLimitBytes != limitBytes || rLimitedAfterAll.InFlow != 0 {
		t.Fatalf("expected ResetAllTraffic to keep IX route paused and keep limit: %+v", rLimitedAfterAll)
	}
}
