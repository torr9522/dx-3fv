package handler

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

func TestDX3FV0270AutoProbeYieldsWhenNodeInActiveSpeedtest(t *testing.T) {
	r, err := repo.Open(filepath.Join(t.TempDir(), "r15_0270.db"))
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	h := New(r, "test-secret")
	for _, n := range []model.Node{
		{ID: 1, Name: "GZ2", Secret: "s1", ServerIP: "1.1.1.1", Port: "10000-20000", Status: 1, CreatedTime: 1},
		{ID: 2, Name: "IX2", Secret: "s2", ServerIP: "2.2.2.2", Port: "10000-20000", Status: 1, CreatedTime: 1},
		{ID: 3, Name: "OTHER", Secret: "s3", ServerIP: "3.3.3.3", Port: "10000-20000", Status: 1, CreatedTime: 1},
	} {
		nCopy := n
		if err := r.DB().Create(&nCopy).Error; err != nil {
			t.Fatal(err)
		}
	}
	for _, p := range []model.IXPathProfile{
		{ID: 10, Name: "p10", EntryNodeID: 1, IXNodeID: 2, CreatedTime: 1},
		{ID: 11, Name: "p11", EntryNodeID: 3, IXNodeID: 3, CreatedTime: 1},
	} {
		pCopy := p
		if err := r.DB().Create(&pCopy).Error; err != nil {
			t.Fatal(err)
		}
	}
	r10 := &model.IXRoute{ID: 100, PathProfileID: 10, DesiredState: "active"}
	r11 := &model.IXRoute{ID: 101, PathProfileID: 11, DesiredState: "active"}

	if h.businessTargetHasActiveSpeedtest(businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: 100, ixRoute: r10}) {
		t.Fatalf("expected false when no speedtest active")
	}

	mgr := h.getSpeedtestMgr()
	mgr.mu.Lock()
	mgr.busyNodes[2] = "st-test"
	mgr.mu.Unlock()

	if !h.businessTargetHasActiveSpeedtest(businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: 100, ixRoute: r10}) {
		t.Fatalf("expected route traversing speedtest node 2 to yield")
	}
	if h.businessTargetHasActiveSpeedtest(businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: 101, ixRoute: r11}) {
		t.Fatalf("expected unrelated route on node 3 NOT to yield")
	}
}
