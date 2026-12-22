package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"go-backend/internal/auth"
	"go-backend/internal/http/middleware"
	"go-backend/internal/store/repo"
)

func TestDX3FV0232SpeedtestManagerMutexAndDismiss(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "r14_0232.db")
	r, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	h := New(r, "test-jwt-secret")
	mgr := h.getSpeedtestMgr()

	mgr.mu.Lock()
	mgr.busyNodes[1] = "st-demo"
	mgr.busyNodes[2] = "st-demo"
	mgr.tasks["st-demo"] = &speedtestTask{
		TaskID: "st-demo", State: "forward_running",
		SourceNodeID: 1, TargetNodeID: 2, DialNodeID: 1, ListenNodeID: 2,
	}
	mgr.mu.Unlock()

	if !h.isNodeBusyInSpeedtest(1) || !h.isNodeBusyInSpeedtest(2) || h.isNodeBusyInSpeedtest(3) {
		t.Fatal("unexpected busy state")
	}

	raw, _ := json.Marshal(map[string]interface{}{
		"taskId": "st-demo", "state": "completed", "connectMs": 7.5,
		"phase1": map[string]interface{}{"bytes": 125000000, "durationMs": 5000, "avgMbps": 200.0, "peakMbps": 240.0},
		"phase2": map[string]interface{}{"bytes": 100000000, "durationMs": 5000, "avgMbps": 160.0, "peakMbps": 190.0},
	})
	h.handleSpeedtestProgress(1, raw)
	if h.isNodeBusyInSpeedtest(1) || h.isNodeBusyInSpeedtest(2) {
		t.Fatal("expected locks released after completion")
	}
	snap := mgr.snapshotTask("st-demo")
	if snap == nil || snap.State != "completed" || snap.Forward.AvgMbps != 200.0 || snap.Reverse.AvgMbps != 160.0 {
		t.Fatalf("unexpected task snapshot: %+v", snap)
	}

	// Verify dismiss via real JWT middleware purges task from memory (zero history retained)
	mux := http.NewServeMux()
	h.Register(mux)
	wrapped := middleware.JWT(middleware.AuthOptions{JWTSecret: "test-jwt-secret"})(mux)

	tok, err := auth.GenerateToken(1, "admin", 0, "test-jwt-secret")
	if err != nil {
		t.Fatalf("gen token: %v", err)
	}
	req := httptest.NewRequest(http.MethodPost, "/api/v1/speedtest/dismiss", bytes.NewBufferString(`{"taskId":"st-demo"}`))
	req.Header.Set("Authorization", tok)
	rec := httptest.NewRecorder()
	wrapped.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("dismiss HTTP %d: %s", rec.Code, rec.Body.String())
	}
	if mgr.snapshotTask("st-demo") != nil {
		t.Fatalf("expected task purged from memory after dismiss, body=%s", rec.Body.String())
	}
}
