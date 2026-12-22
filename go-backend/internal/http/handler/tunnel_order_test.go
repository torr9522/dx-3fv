package handler

import (
	"database/sql"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestTunnelUpdateOrderPersistsWithoutSideEffects(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "tunnel_order.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	db := r.DB()

	db.Create(&model.Tunnel{ID: 10, Name: "Tunnel-A", Type: 2, Status: 1, Inx: 0})
	db.Create(&model.Tunnel{ID: 20, Name: "Tunnel-B", Type: 2, Status: 1, Inx: 1})
	db.Create(&model.ChainTunnel{TunnelID: 10, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38051, Valid: true}})
	db.Create(&model.ChainTunnel{TunnelID: 20, ChainType: "3", NodeID: 2, Port: sql.NullInt64{Int64: 38052, Valid: true}})
	if _, err := r.CreateForwardPageGroup(repo.ForwardPageGroupTunnel, "Group-A", 0, 10, 1000, "tcp"); err != nil {
		t.Fatalf("create group A: %v", err)
	}
	if _, err := r.CreateForwardPageGroup(repo.ForwardPageGroupTunnel, "Group-B", 0, 20, 1001, "tcp"); err != nil {
		t.Fatalf("create group B: %v", err)
	}

	h := New(r, "secret")
	body := `{"tunnels":[{"id":20,"inx":0},{"id":10,"inx":1}]}`
	rec := httptest.NewRecorder()
	h.tunnelUpdateOrder(rec, httptest.NewRequest(http.MethodPost, "/api/v1/tunnel/update-order", strings.NewReader(body)))
	var resp response.R
	if err := json.Unmarshal(rec.Body.Bytes(), &resp); err != nil || resp.Code != 0 {
		t.Fatalf("expected code=0, got %s", rec.Body.String())
	}

	items, err := r.ListTunnels()
	if err != nil {
		t.Fatalf("ListTunnels: %v", err)
	}
	if len(items) != 2 || items[0]["id"] != int64(20) || items[1]["id"] != int64(10) {
		t.Fatalf("expected persisted order [20, 10], got %#v", items)
	}
	if items[0]["ixPort"] != 38052 || items[1]["ixPort"] != 38051 {
		t.Fatalf("tunnel fixed ports mutated during reorder: %#v", items)
	}
	groups, err := r.ListForwardPageGroups(repo.ForwardPageGroupTunnel)
	if err != nil || len(groups) != 2 || groups[0].TunnelID != 10 || groups[1].TunnelID != 20 {
		t.Fatalf("business group order should remain independent, got %#v", groups)
	}
}
