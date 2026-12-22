package handler

import (
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

func TestForwardLifecycleLockSerializesSameForwardID(t *testing.T) {
	h := New(nil, "secret")
	var active atomic.Int32
	var maxActive atomic.Int32
	var wg sync.WaitGroup
	for i := 0; i < 6; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			unlock := h.lockForwardLifecycle(42)
			defer unlock()
			cur := active.Add(1)
			for {
				prev := maxActive.Load()
				if cur <= prev || maxActive.CompareAndSwap(prev, cur) {
					break
				}
			}
			time.Sleep(5 * time.Millisecond)
			active.Add(-1)
		}()
	}
	wg.Wait()
	if maxActive.Load() != 1 {
		t.Fatalf("expected mutual exclusion for forward lifecycle lock, max concurrent=%d", maxActive.Load())
	}
}
