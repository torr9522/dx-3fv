package repo

import (
	"path/filepath"
	"testing"

	"go-backend/internal/store/model"
)

func TestDeleteBusinessHealthAndForwardCascade(t *testing.T) {
	r, err := Open(filepath.Join(t.TempDir(), "health-cleanup.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = r.Close() })

	fwd := &model.Forward{UserID: 1, UserName: "admin", Name: "f1", TunnelID: 0, RemoteAddr: "198.51.100.1:41001", Status: 1}
	if err := r.DB().Create(fwd).Error; err != nil {
		t.Fatal(err)
	}
	if _, err := r.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType: "forward", BusinessID: fwd.ID, Status: "healthy", Generation: 1,
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := r.SaveBusinessHealthIfNewer(&model.BusinessHealth{
		BusinessType: "ix_route", BusinessID: 99, Status: "timeout", Generation: 1,
	}); err != nil {
		t.Fatal(err)
	}

	if err := r.DeleteForwardCascade(fwd.ID); err != nil {
		t.Fatal(err)
	}
	got, err := r.GetBusinessHealth("forward", fwd.ID)
	if err != nil || got != nil {
		t.Fatalf("expected forward health row deleted with forward cascade, got=%#v err=%v", got, err)
	}
	if err := r.DeleteBusinessHealth("ix_route", 99); err != nil {
		t.Fatal(err)
	}
	gotIX, err := r.GetBusinessHealth("ix_route", 99)
	if err != nil || gotIX != nil {
		t.Fatalf("expected ix_route health row deleted, got=%#v err=%v", gotIX, err)
	}
}
