package socket

import "testing"

func TestDX3FV0259_HandleSpeedtestRunDefersExecutionUntilPostAck(t *testing.T) {
	w := &WebSocketReporter{}
	taskID, startFn, err := w.handleSpeedtestRun(map[string]interface{}{
		"taskId":         "st-ack-order-1",
		"authToken":      "tok1234567890",
		"targetIp":       "127.0.0.1",
		"targetPort":     38054,
		"durationSec":    3,
		"hardTimeoutSec": 20,
	})
	if err != nil {
		t.Fatalf("handleSpeedtestRun failed: %v", err)
	}
	if taskID != "st-ack-order-1" || startFn == nil {
		t.Fatalf("expected non-empty taskID and deferred startFn")
	}
	if _, _, err2 := w.handleSpeedtestRun(map[string]interface{}{
		"taskId":      "st-ack-order-2",
		"authToken":   "tok1234567890",
		"targetIp":    "127.0.0.1",
		"targetPort":  38054,
		"durationSec": 3,
	}); err2 == nil {
		t.Fatalf("expected concurrent handleSpeedtestRun to be rejected while task is locked")
	}
	w.speedtest.clear(taskID)
	taskID3, startFn3, err3 := w.handleSpeedtestRun(map[string]interface{}{
		"taskId":      "st-ack-order-3",
		"authToken":   "tok1234567890",
		"targetIp":    "127.0.0.1",
		"targetPort":  38054,
		"durationSec": 3,
	})
	if err3 != nil || startFn3 == nil {
		t.Fatalf("expected lock to be released after clear, got err=%v", err3)
	}
	w.speedtest.clear(taskID3)
}
