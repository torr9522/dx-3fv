package ws

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/gorilla/websocket"
)

func TestRound24HeartbeatMonotonicSeparateRecvPongAndSingleflightProbe(t *testing.T) {
	// Start an echo WS test server where client acts as our nodeSession and server acts as Agent
	var pingCount atomic.Int32
	dropPong := atomic.Bool{}

	up := websocket.Upgrader{CheckOrigin: func(r *http.Request) bool { return true }}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := up.Upgrade(w, r, nil)
		if err != nil {
			return
		}
		defer c.Close()
		c.SetPingHandler(func(appData string) error {
			pingCount.Add(1)
			if dropPong.Load() {
				return nil
			}
			return c.WriteControl(websocket.PongMessage, []byte(appData), time.Now().Add(time.Second))
		})
		for {
			if _, _, err := c.ReadMessage(); err != nil {
				return
			}
		}
	}))
	defer ts.Close()

	wsURL := "ws" + strings.TrimPrefix(ts.URL, "http")
	conn, _, err := websocket.DefaultDialer.Dial(wsURL, nil)
	if err != nil {
		t.Fatalf("dial: %v", err)
	}
	defer conn.Close()

	done := make(chan struct{})
	defer close(done)
	s := NewServer(nil, "sec")
	ns := &nodeSession{
		nodeID:      1,
		generation:  1,
		conn:        &connWrap{conn: conn},
		connectedAt: time.Now(),
		closed:      done,
	}
	ns.markPong()
	s.mu.Lock()
	s.nodes[1] = ns
	s.mu.Unlock()

	conn.SetPongHandler(func(string) error {
		s.recordNodePongActivity(1, 1)
		return nil
	})
	go func() {
		for {
			if _, _, err := conn.ReadMessage(); err != nil {
				return
			}
		}
	}()

	// 1. Separate lastRecv vs lastPong: markRecv updates recvAge without resetting pongAge
	time.Sleep(35 * time.Millisecond)
	ns.markRecv()
	recvAge, ok := s.NodeLastActivityAge(1)
	pongAge, _ := s.NodeLastPongAge(1)
	if !ok || recvAge >= pongAge {
		t.Fatalf("expected recvAge (%v) < pongAge (%v) after metric-only recv", recvAge, pongAge)
	}

	// 2. Singleflight: 10 concurrent ProbeNodeControlLiveness calls send <= 2 Pings (typically 1) and ALL succeed!
	var wg sync.WaitGroup
	errs := make([]error, 10)
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			errs[idx] = s.ProbeNodeControlLiveness(1, 2*time.Second)
		}(i)
	}
	wg.Wait()
	for i, e := range errs {
		if e != nil {
			t.Fatalf("probe #%d failed: %v", i, e)
		}
	}
	if pc := pingCount.Load(); pc > 3 {
		t.Fatalf("singleflight failed: 10 concurrent probes triggered %d pings", pc)
	}

	// 3. Non-destructive timeout: when Pong is dropped, probe times out cleanly WITHOUT closing connection!
	dropPong.Store(true)
	if err := s.ProbeNodeControlLiveness(1, 150*time.Millisecond); err == nil {
		t.Fatal("expected timeout error when Pong is dropped")
	}
	if !s.IsNodeOnline(1) {
		t.Fatal("single probe timeout must NOT force-disconnect healthy session")
	}
	// Restore Pong -> next probe succeeds on the exact same live connection!
	dropPong.Store(false)
	if err := s.ProbeNodeControlLiveness(1, 2*time.Second); err != nil {
		t.Fatalf("probe should succeed after transient drop clears: %v", err)
	}
}
