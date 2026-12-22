package handler

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"go-backend/internal/auth"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0164_NodeInstallWorksOfflineWithoutGitHub(t *testing.T) {
	t.Setenv("FLUX_VERSION", "dev-20261220-local")
	r, err := repo.Open(filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	if err := r.UpsertConfig("ip", "https://panel.example.test", now); err != nil {
		t.Fatalf("upsert ip config: %v", err)
	}
	node := &model.Node{
		Name:        "reinstall-node",
		Secret:      "preserved-node-secret-abc",
		ServerIP:    "10.0.0.10",
		Port:        "10000-65535",
		CreatedTime: now,
		Status:      1,
	}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}

	h := New(r, "test-jwt-secret")
	token, err := auth.GenerateToken(1, "admin_user", 0, "test-jwt-secret")
	if err != nil {
		t.Fatalf("generate token: %v", err)
	}

	body, _ := json.Marshal(map[string]interface{}{"id": node.ID, "channel": "stable"})
	req := httptest.NewRequest(http.MethodPost, "/api/v1/node/install", bytes.NewReader(body))
	req.Header.Set("Authorization", token)
	rec := httptest.NewRecorder()
	h.nodeInstall(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("expected HTTP 200, got %d", rec.Code)
	}
	var resp struct {
		Code int    `json:"code"`
		Data string `json:"data"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode response: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected code=0 without GitHub dependency, got code=%d msg=%s", resp.Code, resp.Msg)
	}
	if !strings.Contains(resp.Data, "VERSION=dev-20261220-local") || !strings.Contains(resp.Data, "-s preserved-node-secret-abc") {
		t.Fatalf("unexpected install command: %s", resp.Data)
	}
}

func TestDX3FV0169_NodeInstallInfersPanelAddrWhenConfigIPMissing(t *testing.T) {
	t.Setenv("FLUX_VERSION", "dev-20261220-infer")
	t.Setenv("FLVX_WEBAUTHN_ORIGIN", "")
	r, err := repo.Open(filepath.Join(t.TempDir(), "infer.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	t.Cleanup(func() { _ = r.Close() })

	now := time.Now().UnixMilli()
	node := &model.Node{Name: "gz2", Secret: "sec-infer-123", ServerIP: "10.0.0.1", Port: "10000-65535", CreatedTime: now, Status: 1}
	if err := r.DB().Create(node).Error; err != nil {
		t.Fatalf("create node: %v", err)
	}

	h := New(r, "test-jwt-secret")
	body, _ := json.Marshal(map[string]interface{}{"id": node.ID})
	req := httptest.NewRequest(http.MethodPost, "http://ixcs.example.test/api/v1/node/install", bytes.NewReader(body))
	req.Host = "ixcs.example.test"
	req.Header.Set("X-Forwarded-Proto", "https")
	rec := httptest.NewRecorder()
	h.nodeInstall(rec, req)

	var resp struct {
		Code int    `json:"code"`
		Data string `json:"data"`
		Msg  string `json:"msg"`
	}
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil {
		t.Fatalf("decode: %v", err)
	}
	if resp.Code != 0 {
		t.Fatalf("expected code=0 with inferred host, got code=%d msg=%s", resp.Code, resp.Msg)
	}
	if !strings.Contains(resp.Data, "-a ixcs.example.test -s sec-infer-123") {
		t.Fatalf("unexpected inferred install command: %s", resp.Data)
	}
}
