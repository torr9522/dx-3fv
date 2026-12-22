package handler

func (h *Handler) getSpeedtestMgr() *speedtestManager {
	if h == nil {
		return nil
	}
	h.jobsMu.Lock()
	defer h.jobsMu.Unlock()
	if h.speedtestMgr == nil {
		h.speedtestMgr = newSpeedtestManager()
	}
	return h.speedtestMgr
}

func (h *Handler) isNodeBusyInSpeedtest(nodeID int64) bool {
	if h == nil {
		return false
	}
	return h.getSpeedtestMgr().isNodeBusy(nodeID)
}
