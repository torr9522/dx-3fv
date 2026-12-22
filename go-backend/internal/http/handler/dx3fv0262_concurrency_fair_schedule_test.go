package handler

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestDX3FV0262DynamicBatchAndFairRotation500(t *testing.T) {
	if got := businessHealthDynamicBatchLimit(24); got != 24 {
		t.Fatalf("expected full batch for 24 targets, got %d", got)
	}
	if got := businessHealthDynamicBatchLimit(50); got != 48 {
		t.Fatalf("expected 48 batch for 50 targets, got %d", got)
	}
	if got := businessHealthDynamicBatchLimit(100); got != 50 {
		t.Fatalf("expected 50 batch for 100 targets, got %d", got)
	}
	if got := businessHealthDynamicBatchLimit(500); got != 120 {
		t.Fatalf("expected capped 120 batch for 500 targets, got %d", got)
	}

	targets := make([]businessHealthTarget, 500)
	for i := range targets {
		targets[i] = businessHealthTarget{businessType: businessHealthTypeForward, businessID: int64(i + 1)}
	}
	seen := make(map[int64]int, 500)
	cursor := 0
	// 5 rounds of 120 = 600 slots -> every single one of 500 targets MUST be visited at least once (zero starvation!)
	for round := 0; round < 5; round++ {
		batch := rotateBusinessHealthTargets(targets, &cursor, businessHealthDynamicBatchLimit(len(targets)))
		if len(batch) != 120 {
			t.Fatalf("round %d expected 120 targets, got %d", round, len(batch))
		}
		for _, item := range batch {
			seen[item.businessID]++
		}
	}
	if len(seen) != 500 {
		t.Fatalf("expected all 500 targets visited across 5 rotating rounds, visited %d", len(seen))
	}
}

func TestDX3FV0262SharedNodeSemaphoreAcrossScopes(t *testing.T) {
	h := &Handler{}
	orig := businessHealthPerNodeLimit
	businessHealthPerNodeLimit = 3
	defer func() { businessHealthPerNodeLimit = orig }()

	s1 := newBusinessHealthRoundScopeWithShared(businessHealthPerNodeLimit, h.sharedBusinessHealthNodeSemaphore)
	s2 := newBusinessHealthRoundScopeWithShared(businessHealthPerNodeLimit, h.sharedBusinessHealthNodeSemaphore)

	var active, peak atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 12; i++ {
		wg.Add(1)
		scope := s1
		if i%2 == 1 {
			scope = s2
		}
		go func(idx int, sc *businessHealthRoundScope) {
			defer wg.Done()
			_, _ = sc.doTCPPing(context.Background(), 1, "198.51.100.10", 40000+idx, func() (map[string]interface{}, error) {
				cur := active.Add(1)
				for {
					prev := peak.Load()
					if cur <= prev || peak.CompareAndSwap(prev, cur) {
						break
					}
				}
				time.Sleep(15 * time.Millisecond)
				active.Add(-1)
				return map[string]interface{}{"success": true}, nil
			})
		}(i, scope)
	}
	wg.Wait()
	if peak.Load() > 3 {
		t.Fatalf("shared per-node semaphore exceeded limit 3: peak=%d", peak.Load())
	}
}

func TestDX3FV0262ConfigActionYieldBoundedNoStarvation(t *testing.T) {
	h := &Handler{}
	origMax := businessHealthActionYieldMax
	origStep := businessHealthActionYieldStep
	businessHealthActionYieldMax = 120 * time.Millisecond
	businessHealthActionYieldStep = 20 * time.Millisecond
	defer func() {
		businessHealthActionYieldMax = origMax
		businessHealthActionYieldStep = origStep
	}()

	done := h.beginConfigAction()
	t0 := time.Now()
	go func() {
		time.Sleep(50 * time.Millisecond)
		done()
	}()
	h.waitForConfigActionYield(context.Background())
	el := time.Since(t0)
	if el < 40*time.Millisecond || el > 200*time.Millisecond {
		t.Fatalf("expected yield to wait ~50ms until action finished, got %v", el)
	}

	// Sustained action must hit bounded cap without starving forever
	done2 := h.beginConfigAction()
	defer done2()
	t1 := time.Now()
	h.waitForConfigActionYield(context.Background())
	if el2 := time.Since(t1); el2 < 100*time.Millisecond || el2 > 300*time.Millisecond {
		t.Fatalf("expected bounded yield ~120ms, got %v", el2)
	}
}
