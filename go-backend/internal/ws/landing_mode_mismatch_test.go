package ws

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/gorilla/websocket"
	"go-backend/internal/store/repo"
)

func TestLandingModeMismatchRejectedPreUpgradeWithoutDeadlock(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "mismatch.db")
	r, err := repo.Open(dbPath)
	if err != nil {
		t.Fatalf("open repo: %v", err)
	}
	defer r.Close()

	if err := r.DB().Exec(`INSERT INTO node(id, name, secret, server_ip, server_ip_v4, port, role, status, created_time, updated_time)
		VALUES(101, 'ENTRY-ONLY', 'sec-entry-101', '127.0.0.1', '127.0.0.1', '20000-20010', 'entry', 0, 1, 1)`).Error; err != nil {
		t.Fatalf("insert node: %v", err)
	}

	srv := NewServer(r, "")
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		srv.handleNode(w, req, 101, "sec-entry-101")
	}))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http") + "?secret=sec-entry-101&mode=landing"
	_, resp, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err == nil {
		t.Fatalf("expected mode=landing dial on entry node to fail, got nil error")
	}
	if resp == nil || resp.StatusCode != http.StatusForbidden {
		t.Fatalf("expected HTTP 403 Forbidden, got resp=%v err=%v", resp, err)
	}

	n, err := r.GetNodeByID(101)
	if err != nil || n == nil {
		t.Fatalf("get node: %v", err)
	}
	if n.Status != 0 {
		t.Fatalf("expected rejected node status to remain 0 (offline), got %d", n.Status)
	}

	// Verify server locks were NOT leaked by completing a normal-mode WS connection right after!
	wsOK := "ws" + strings.TrimPrefix(ts.URL, "http") + "?secret=sec-entry-101"
	conn, _, err := websocket.DefaultDialer.Dial(wsOK, nil)
	if err != nil {
		t.Fatalf("expected normal-mode dial after rejection to succeed without deadlock: %v", err)
	}
	_ = conn.Close()
}
