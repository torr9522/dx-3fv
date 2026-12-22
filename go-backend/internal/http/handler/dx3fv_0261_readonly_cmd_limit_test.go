package handler

import (
	"errors"
	"testing"
)

func TestDX3FV0261_ReadOnlyCommandBusyClassifiedAsTransientSkip(t *testing.T) {
	if businessHealthWorkerLimit > 8 {
		t.Fatalf("businessHealthWorkerLimit=%d should be <= 8 to avoid bursting Agent readCommandSem=16", businessHealthWorkerLimit)
	}
	obs := failedBusinessObservation("landing", errors.New("只读命令并发过多，请稍后重试"), nil)
	if obs.result != "transient_skip" {
		t.Fatalf("expected transient_skip for 只读命令并发过多, got %+v", obs)
	}
	fwdObs := observationFromForwardDiagnosis(map[string]interface{}{
		"results": []map[string]interface{}{
			{"protocol": "tcp", "status": "FAIL", "success": false, "message": "只读命令并发过多，请稍后重试"},
		},
	})
	if fwdObs.result != "transient_skip" {
		t.Fatalf("expected forward diagnosis 只读命令并发过多 to become transient_skip, got %+v", fwdObs)
	}
}

func TestDX3FV0261_SummarizeJoinedErrorDeduplicatesRepeatedLines(t *testing.T) {
	joined := errors.Join(
		errors.New("entry: 节点不在线"),
		errors.New("entry: 节点不在线"),
		errors.New("entry: 节点不在线"),
		errors.New("ix: timeout"),
	)
	got := summarizeJoinedError(joined)
	want := "entry: 节点不在线（共 3 项）；ix: timeout"
	if got != want {
		t.Fatalf("summarizeJoinedError = %q, want %q", got, want)
	}
}
