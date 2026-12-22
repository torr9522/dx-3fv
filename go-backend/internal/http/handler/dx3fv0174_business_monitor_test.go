package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"
	"time"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0174_FaultIncidentDedupRestartLifecycleAnd7DayPrune(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "dx3fv0174.db")
	r1, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open db: %v", err)
	}
	h1 := New(r1, "jwt-secret-0174")
	now := time.Now().UnixMilli()

	// Seed node + single forward
	if err := r1.DB().Create(&model.Node{
		ID: 1, Name: "GZ2-测试前置", ServerIP: "198.51.100.10", Secret: "s1", Status: 1,
		CreatedTime: now, UpdatedTime: sql.NullInt64{Int64: now, Valid: true},
	}).Error; err != nil {
		t.Fatal(err)
	}
	fwd := model.Forward{
		ID: 1741, UserID: 1, UserName: "admin_user", Name: "incident-line-1",
		TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "192.0.2.50:41002",
		Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now,
	}
	if err := r1.DB().Create(&fwd).Error; err != nil {
		t.Fatal(err)
	}
	if err := r1.DB().Create(&model.ForwardPort{ForwardID: fwd.ID, NodeID: 1, Port: 21741}).Error; err != nil {
		t.Fatal(err)
	}
	target := businessHealthTarget{
		businessType: businessHealthTypeForward,
		businessID:   fwd.ID,
		forward:      &model.ForwardRecord{ID: fwd.ID, Name: fwd.Name, TunnelID: 0, Protocol: fwd.Protocol, RemoteAddr: fwd.RemoteAddr, Status: 1},
	}

	// Failure 1 (degraded) -> must NOT open incident yet
	snap1, _ := buildBusinessHealthSnapshot(nil, target, businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "i/o timeout"}, 1, now-120_000)
	h1.syncBusinessFaultIncident(nil, snap1, target, now-120_000)
	if inc, _ := r1.GetActiveBusinessFaultIncident(businessHealthTypeForward, fwd.ID); inc != nil {
		t.Fatalf("1st failure must not open incident, got %+v", inc)
	}

	// Failure 2 (confirmed timeout) -> opens 1 active incident
	snap2, _ := buildBusinessHealthSnapshot(snap1, target, businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "i/o timeout"}, 2, now-60_000)
	h1.syncBusinessFaultIncident(snap1, snap2, target, now-60_000)
	// Failure 3 & 4 -> MUST update the SAME single active incident (dedup!)
	snap3, _ := buildBusinessHealthSnapshot(snap2, target, businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "i/o timeout"}, 3, now-30_000)
	h1.syncBusinessFaultIncident(snap2, snap3, target, now-30_000)
	snap4, _ := buildBusinessHealthSnapshot(snap3, target, businessProbeObservation{result: "fail", failureStage: "landing", failureReason: "i/o timeout"}, 4, now-10_000)
	h1.syncBusinessFaultIncident(snap3, snap4, target, now-10_000)

	allInc, err := r1.ListBusinessFaultIncidents("all", "", "", 50)
	if err != nil || len(allInc) != 1 {
		t.Fatalf("expected exactly 1 deduplicated incident, got %d (err=%v)", len(allInc), err)
	}
	if allInc[0].Status != repo.BusinessFaultIncidentActive || allInc[0].FailureCount != 3 || allInc[0].FailureReason != "连接超时" {
		t.Fatalf("unexpected active incident: %+v", allInc[0])
	}
	_ = r1.Close()

	// Simulate Panel restart: reopen same SQLite file!
	r2, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("reopen db: %v", err)
	}
	defer r2.Close()
	h2 := New(r2, "jwt-secret-0174")

	// Confirm recovery after 2 consecutive successes -> resolves incident as recovered
	rec1, _ := buildBusinessHealthSnapshot(snap4, target, businessProbeObservation{result: "pass", latencyMS: 165.0}, 5, now-5_000)
	h2.syncBusinessFaultIncident(snap4, rec1, target, now-5_000)
	if inc, _ := r2.GetActiveBusinessFaultIncident(businessHealthTypeForward, fwd.ID); inc == nil {
		t.Fatal("1st recovery sample must keep incident active")
	}
	rec2, _ := buildBusinessHealthSnapshot(rec1, target, businessProbeObservation{result: "pass", latencyMS: 164.0}, 6, now)
	h2.syncBusinessFaultIncident(rec1, rec2, target, now)
	if inc, _ := r2.GetActiveBusinessFaultIncident(businessHealthTypeForward, fwd.ID); inc != nil {
		t.Fatalf("2nd recovery sample should have recovered incident, still active: %+v", inc)
	}
	hist, _ := r2.ListBusinessFaultIncidents("history", "", "", 50)
	if len(hist) != 1 || hist[0].Status != repo.BusinessFaultIncidentRecovered || hist[0].CloseReason != "recovered" {
		t.Fatalf("unexpected recovered incident: %+v", hist)
	}

	// Open a 2nd fault, then PAUSE business -> must close with status='closed', closeReason='paused' (NEVER 'recovered'!)
	h2.syncBusinessFaultIncident(rec2, snap2, target, now+1000)
	h2.onBusinessLifecycleChange(businessHealthTypeForward, fwd.ID, "paused")
	hist2, _ := r2.ListBusinessFaultIncidents("all", "", "", 50)
	if len(hist2) != 2 || hist2[0].Status != repo.BusinessFaultIncidentClosed || hist2[0].CloseReason != "paused" {
		t.Fatalf("paused business must close incident without faking recovery: %+v", hist2)
	}

	// Verify 7-day retention pruning: deletes >7d closed incident, KEEPS >7d active unresolved incident!
	eightDaysAgo := now - int64((8*24*time.Hour)/time.Millisecond)
	if err := r2.DB().Create(&model.BusinessFaultIncident{
		BusinessType: businessHealthTypeForward, SubType: "single", BusinessID: 9901, BusinessName: "old-closed",
		Status: repo.BusinessFaultIncidentRecovered, CloseReason: "recovered", StartedTime: eightDaysAgo - 60_000,
		LastSeenTime: eightDaysAgo, EndedTime: eightDaysAgo, DurationMS: 60_000, FailureCount: 2, CreatedTime: eightDaysAgo, UpdatedTime: eightDaysAgo,
	}).Error; err != nil {
		t.Fatal(err)
	}
	if err := r2.DB().Create(&model.BusinessFaultIncident{
		BusinessType: businessHealthTypeForward, SubType: "single", BusinessID: 9902, BusinessName: "old-still-active",
		Status: repo.BusinessFaultIncidentActive, StartedTime: eightDaysAgo, LastSeenTime: now, EndedTime: 0,
		FailureCount: 100, CreatedTime: eightDaysAgo, UpdatedTime: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	pruned, err := r2.PruneClosedBusinessFaultIncidents(now - businessFaultIncidentRetention.Milliseconds())
	if err != nil || pruned != 1 {
		t.Fatalf("expected 1 pruned old closed incident, got pruned=%d err=%v", pruned, err)
	}
	stillActive, _ := r2.GetActiveBusinessFaultIncident(businessHealthTypeForward, 9902)
	if stillActive == nil {
		t.Fatal("active unresolved fault incident >7d old must NEVER be pruned")
	}
}

func TestDX3FV0174_BusinessMonitorOverviewAuthoritativeCountsAndSorting(t *testing.T) {
	agent, profile := setupIXRouteControlPlane(t)
	now := time.Now().UnixMilli()

	// Seed 1 healthy single, 1 faulted single, 1 paused single, 1 waiting multiport
	for _, f := range []model.Forward{
		{ID: 1742, UserID: 1, UserName: "admin_user", Name: "healthy-single", TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "198.51.100.1:41002", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		{ID: 1743, UserID: 1, UserName: "admin_user", Name: "fault-single", TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "198.51.100.2:41002", Strategy: "fifo", Status: 1, CreatedTime: now, UpdatedTime: now},
		{ID: 1744, UserID: 1, UserName: "admin_user", Name: "paused-single", TunnelID: 0, Protocol: "tcp+udp", RemoteAddr: "198.51.100.3:41002", Strategy: "fifo", Status: 0, LimitPaused: 1, CreatedTime: now, UpdatedTime: now},
	} {
		if err := agent.h.repo.DB().Create(&f).Error; err != nil {
			t.Fatal(err)
		}
		if err := agent.h.repo.DB().Create(&model.ForwardPort{ForwardID: f.ID, NodeID: 1, Port: 20000 + int(f.ID)}).Error; err != nil {
			t.Fatal(err)
		}
	}
	if _, err := agent.h.repo.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType: businessHealthTypeForward, BusinessID: 1742, Status: businessHealthStatusHealthy, LatencyMS: 165.4,
		DetailsJSON: `{}`, Generation: 1, CheckedTime: now, LastSuccessTime: now, CreatedTime: now, UpdatedTime: now,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := agent.h.repo.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType: businessHealthTypeForward, BusinessID: 1743, Status: businessHealthStatusTimeout, FailureStage: "landing",
		FailureReason: "i/o timeout", FailureStreak: 3, DetailsJSON: `{}`, Generation: 2, CheckedTime: now, CreatedTime: now, UpdatedTime: now,
	}); err != nil {
		t.Fatal(err)
	}
	if err := agent.h.repo.DB().Create(&model.IXRoute{
		ID: 1745, PathProfileID: profile.ID, Name: "waiting-multiport", EntryPort: 24745, IXPublicPort: 38001, IXInternalPort: 38001,
		LandingHost: "198.51.100.4", LandingPort: 41002, ProtocolMode: "tcp_udp", DesiredState: "active", ObservedState: "active",
		CreatedTime: now, UpdatedTime: now,
	}).Error; err != nil {
		t.Fatal(err)
	}

	rec := httptest.NewRecorder()
	agent.h.businessMonitorOverview(rec, ixPortRequest(t, http.MethodGet, "/api/v1/business-monitor/overview", nil, 0))
	if rec.Code != http.StatusOK {
		t.Fatalf("status=%d body=%s", rec.Code, rec.Body.String())
	}
	var resp struct {
		Code int                             `json:"code"`
		Data businessMonitorOverviewResponse `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatal(err)
	}
	if resp.Code != 0 {
		t.Fatalf("code=%d", resp.Code)
	}
	s := resp.Data.Summary
	if s.Total != 4 || s.Enabled != 3 || s.Healthy != 1 || s.Fault != 1 || s.Waiting != 1 || s.Paused != 1 || s.LimitPaused != 1 {
		t.Fatalf("unexpected summary: %+v", s)
	}
	// Abnormal-first sorting: fault-single MUST be index 0, paused-single MUST be last!
	if resp.Data.Items[0].BusinessID != 1743 || resp.Data.Items[0].EffectiveStatus != businessHealthStatusTimeout {
		t.Fatalf("first item should be fault-single, got %+v", resp.Data.Items[0])
	}
	if resp.Data.Items[len(resp.Data.Items)-1].BusinessID != 1744 || resp.Data.Items[len(resp.Data.Items)-1].EffectiveStatus != businessHealthStatusPaused {
		t.Fatalf("last item should be paused-single, got %+v", resp.Data.Items[len(resp.Data.Items)-1])
	}
}
