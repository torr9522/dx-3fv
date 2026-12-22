package handler

import (
	"bytes"
	"net/http"
	"net/http/httptest"
	"testing"

	"go-backend/internal/store/model"
)

func TestFlowUploadFailsClosedOnMetadataLookupError(t *testing.T) {
	a := newCleanupAgent(t)
	if err := a.h.repo.DB().Create(&model.Node{ID: 99, Name: "gz2", Secret: "sec-flow-err", Status: 1}).Error; err != nil {
		t.Fatal(err)
	}
	// Drop forward table to force GetFlowUploadForwardMetas to return a real DB error
	// while GetNodeBySecret still succeeds.
	if err := a.h.repo.DB().Exec("DROP TABLE forward").Error; err != nil {
		t.Fatal(err)
	}

	body := `[{"n":"70_1_0_tcp","u":100,"d":200}]`
	req := httptest.NewRequest(http.MethodPost, "/flow/upload?secret=sec-flow-err", bytes.NewBufferString(body))
	req.Header.Set("X-DX3FV-Flow-Report-ID", "0123456789abcdef0123456789abcdef")
	rr := httptest.NewRecorder()

	a.h.flowUpload(rr, req)

	if rr.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 on metadata DB error, got %d body=%q", rr.Code, rr.Body.String())
	}
	for _, cmd := range a.commands {
		if cmd.Type == "DeleteService" {
			t.Fatalf("unexpected DeleteService command on metadata DB error: %+v", cmd)
		}
	}
	var receiptCount int64
	if err := a.h.repo.DB().Model(&model.FlowUploadReceipt{}).Count(&receiptCount).Error; err != nil {
		t.Fatal(err)
	}
	if receiptCount != 0 {
		t.Fatalf("expected zero flow_upload_receipt rows on metadata DB error, got %d", receiptCount)
	}
}
