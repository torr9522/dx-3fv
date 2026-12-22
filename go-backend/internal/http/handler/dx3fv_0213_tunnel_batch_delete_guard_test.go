package handler

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"go-backend/internal/store/model"
)

func TestDX3FV0213_TunnelBatchDeleteBlocksBoundPageGroup(t *testing.T) {
	agent := newCleanupAgent(t)
	now := time.Now().UnixMilli()

	tun := &model.Tunnel{
		Name:         "T-BatchGuard",
		Type:         2,
		Flow:         1,
		TrafficRatio: 1.0,
		Status:       1,
		CreatedTime:  now,
		UpdatedTime:  now,
	}
	if err := agent.h.repo.DB().Create(tun).Error; err != nil {
		t.Fatal(err)
	}
	grp, err := agent.h.repo.CreateForwardPageGroup("tunnel", "G-BoundToTun", 0, tun.ID, now, "tcp_udp")
	if err != nil {
		t.Fatal(err)
	}

	req := ixPortRequest(t, http.MethodPost, "/api/v1/tunnel/batch-delete", map[string]interface{}{"ids": []int64{tun.ID}}, 0)
	rec := httptest.NewRecorder()
	agent.h.tunnelBatchDelete(rec, req)

	var resp struct {
		Code int                  `json:"code"`
		Data batchOperationResult `json:"data"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode failed: %v body=%s", err, rec.Body.String())
	}
	if resp.Data.SuccessCount != 0 || resp.Data.FailCount != 1 {
		t.Fatalf("expected tunnelBatchDelete blocked (success=0 fail=1), got %+v", resp.Data)
	}
	if _, err := agent.h.getTunnelRecord(tun.ID); err != nil {
		t.Fatalf("tunnel was erroneously deleted despite bound group: %v", err)
	}

	if err := agent.h.repo.DeleteForwardPageGroup(grp.ID); err != nil {
		t.Fatal(err)
	}
	req2 := ixPortRequest(t, http.MethodPost, "/api/v1/tunnel/batch-delete", map[string]interface{}{"ids": []int64{tun.ID}}, 0)
	rec2 := httptest.NewRecorder()
	agent.h.tunnelBatchDelete(rec2, req2)
	var resp2 struct {
		Code int                  `json:"code"`
		Data batchOperationResult `json:"data"`
	}
	_ = json.Unmarshal(rec2.Body.Bytes(), &resp2)
	if resp2.Data.SuccessCount != 1 || resp2.Data.FailCount != 0 {
		t.Fatalf("expected tunnelBatchDelete to succeed after unbinding group, got %+v", resp2.Data)
	}
}
