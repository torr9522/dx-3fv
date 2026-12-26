package handler

import "sync"

type ixRouteLifecycleLock struct {
	mu    sync.Mutex
	users int
}

// lockIXRouteLifecycle serializes per-route persistence, live edit, pause/resume/delete,
// and reconnect reconciliation so stale snapshots cannot overwrite newer route mutations.
func (h *Handler) lockIXRouteLifecycle(id int64) func() {
	if h == nil || id <= 0 {
		return func() {}
	}
	h.ixRouteLifecycleMu.Lock()
	if h.ixRouteLifecycleLocks == nil {
		h.ixRouteLifecycleLocks = make(map[int64]*ixRouteLifecycleLock)
	}
	lock := h.ixRouteLifecycleLocks[id]
	if lock == nil {
		lock = &ixRouteLifecycleLock{}
		h.ixRouteLifecycleLocks[id] = lock
	}
	lock.users++
	h.ixRouteLifecycleMu.Unlock()

	lock.mu.Lock()
	return func() {
		h.ixRouteLifecycleMu.Lock()
		lock.mu.Unlock()
		lock.users--
		if lock.users == 0 {
			delete(h.ixRouteLifecycleLocks, id)
		}
		h.ixRouteLifecycleMu.Unlock()
	}
}
