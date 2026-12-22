package handler

import (
	"database/sql"
	"path/filepath"
	"strings"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0231TunnelDiagnoseExcludesDefaultBing(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "r14_0231.db")
	r, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()
	now := int64(1700000000000)
	_ = r.CreateNode("GZ2", "s1", "1.1.1.1", "1.1.1.1", nil, "10000-20000", nil, "dev", nil, nil, nil, 0, 0, 0, now, 1, "0.0.0.0", "0.0.0.0", 0, 0, nil, nil, nil, nil, "agent")
	_ = r.CreateNode("QHIX2", "s2", "2.2.2.2", "2.2.2.2", nil, "38001-38054", nil, "dev", nil, nil, nil, 0, 0, 0, now, 1, "0.0.0.0", "0.0.0.0", 1, 0, nil, nil, nil, nil, "agent")
	gz, _ := r.GetNodeBySecret("s1")
	ix, _ := r.GetNodeBySecret("s2")

	// Tunnel 1: default empty ProbeTargetHost -> must NOT contain www.bing.com
	tun1 := model.Tunnel{Name: "GZ2-IX2", Type: 2, Protocol: "tcp", Flow: 1, Status: 1, CreatedTime: now, UpdatedTime: now, Inx: 1}
	if err := r.DB().Create(&tun1).Error; err != nil {
		t.Fatalf("create tunnel: %v", err)
	}
	_ = r.DB().Create(&model.ChainTunnel{TunnelID: tun1.ID, ChainType: "1", NodeID: gz.ID, Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error
	_ = r.DB().Create(&model.ChainTunnel{TunnelID: tun1.ID, ChainType: "3", NodeID: ix.ID, Port: sql.NullInt64{Int64: 38051, Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error

	h := New(r, "test-jwt")
	_, _, items, err := h.prepareTunnelDiagnosis(tun1.ID)
	if err != nil {
		t.Fatalf("prepareTunnelDiagnosis: %v", err)
	}
	if len(items) != 1 {
		t.Fatalf("expected exactly 1 hop (GZ2->QHIX2) without default Bing, got %d: %+v", len(items), items)
	}
	for _, it := range items {
		if strings.Contains(strings.ToLower(it.targetIP), "bing.com") {
			t.Fatalf("legacy www.bing.com probe must not be injected: %+v", it)
		}
	}

	// Tunnel 2: explicit user-configured ProbeTargetHost -> respected
	tun2 := model.Tunnel{Name: "GZ2-IX2-Custom", Type: 2, Protocol: "tcp", Flow: 1, Status: 1, ProbeTargetHost: "1.1.1.1", ProbeTargetPort: 443, CreatedTime: now, UpdatedTime: now, Inx: 2}
	if err := r.DB().Create(&tun2).Error; err != nil {
		t.Fatalf("create tunnel2: %v", err)
	}
	_ = r.DB().Create(&model.ChainTunnel{TunnelID: tun2.ID, ChainType: "1", NodeID: gz.ID, Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error
	_ = r.DB().Create(&model.ChainTunnel{TunnelID: tun2.ID, ChainType: "3", NodeID: ix.ID, Port: sql.NullInt64{Int64: 38051, Valid: true}, Inx: sql.NullInt64{Int64: 1, Valid: true}, Protocol: sql.NullString{String: "tcp", Valid: true}}).Error
	_, _, items2, err := h.prepareTunnelDiagnosis(tun2.ID)
	if err != nil {
		t.Fatalf("prepareTunnelDiagnosis custom: %v", err)
	}
	if len(items2) != 2 || items2[1].targetIP != "1.1.1.1" || items2[1].targetPort != 443 {
		t.Fatalf("expected custom probe target preserved, got: %+v", items2)
	}
}
