package ws

import (
	"fmt"
	"sync"
	"testing"
)

func TestWSRequestSeqProducesUniqueIDsUnderConcurrency(t *testing.T) {
	s := NewServer(nil, "secret")
	const n = 200
	ids := make([]string, n)
	var wg sync.WaitGroup
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func(idx int) {
			defer wg.Done()
			ids[idx] = fmt.Sprintf("%d_%d", 1, s.requestSeq.Add(1))
		}(i)
	}
	wg.Wait()
	seen := make(map[string]struct{}, n)
	for _, id := range ids {
		if _, dup := seen[id]; dup {
			t.Fatalf("duplicate request sequence id: %s", id)
		}
		seen[id] = struct{}{}
	}
}
