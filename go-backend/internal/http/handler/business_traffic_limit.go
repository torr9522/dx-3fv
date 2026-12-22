package handler

import (
	"errors"
	"fmt"
	"log"
	"math"
	"sort"
	"strconv"
	"strings"
	"time"
)

const (
	BusinessTrafficLimitExceededMessage = "当前业务已达到流量限制，请先重置流量或提高流量限制。"
	businessTrafficBytesPerGB           = float64(1024 * 1024 * 1024)
	businessTrafficMaxLimitGB           = 1000000.0
)

func gbToTrafficLimitBytes(gb float64) (int64, error) {
	if math.IsNaN(gb) || math.IsInf(gb, 0) {
		return 0, errors.New("流量限制格式无效")
	}
	if gb < 0 {
		return 0, errors.New("流量限制不能为负数")
	}
	if gb == 0 {
		return 0, nil
	}
	if gb > businessTrafficMaxLimitGB {
		return 0, fmt.Errorf("流量限制超出允许上限 (%.0f GB)", businessTrafficMaxLimitGB)
	}
	bytes := int64(math.Round(gb * businessTrafficBytesPerGB))
	if bytes <= 0 {
		bytes = 1
	}
	return bytes, nil
}

func parseBusinessTrafficLimitFromMap(req map[string]interface{}) (int64, bool, error) {
	if req == nil {
		return 0, false, nil
	}
	if raw, ok := req["trafficLimitGb"]; ok {
		if raw == nil {
			return 0, true, nil
		}
		switch v := raw.(type) {
		case string:
			trimmed := strings.TrimSpace(v)
			if trimmed == "" {
				return 0, true, nil
			}
			parsed, err := strconv.ParseFloat(trimmed, 64)
			if err != nil {
				return 0, true, errors.New("流量限制(GB)必须为有效数字")
			}
			bytes, err := gbToTrafficLimitBytes(parsed)
			return bytes, true, err
		case float64:
			bytes, err := gbToTrafficLimitBytes(v)
			return bytes, true, err
		case int:
			bytes, err := gbToTrafficLimitBytes(float64(v))
			return bytes, true, err
		case int64:
			bytes, err := gbToTrafficLimitBytes(float64(v))
			return bytes, true, err
		default:
			return 0, true, errors.New("流量限制(GB)格式无效")
		}
	}
	if raw, ok := req["trafficLimitBytes"]; ok {
		if raw == nil {
			return 0, true, nil
		}
		bytes := asInt64(raw, -1)
		if bytes < 0 {
			return 0, true, errors.New("流量限制不能为负数")
		}
		return bytes, true, nil
	}
	return 0, false, nil
}

func parseBusinessTrafficLimitPtr(gb *float64, rawBytes *int64) (int64, bool, error) {
	if gb != nil {
		bytes, err := gbToTrafficLimitBytes(*gb)
		return bytes, true, err
	}
	if rawBytes != nil {
		if *rawBytes < 0 {
			return 0, true, errors.New("流量限制不能为负数")
		}
		return *rawBytes, true, nil
	}
	return 0, false, nil
}

func isBusinessTrafficExceeded(inFlow, outFlow, limitBytes int64) bool {
	if limitBytes <= 0 {
		return false
	}
	used := inFlow
	if outFlow > 0 {
		if used > math.MaxInt64-outFlow {
			used = math.MaxInt64
		} else {
			used += outFlow
		}
	}
	return used >= limitBytes
}

func (h *Handler) enforceBusinessTrafficLimits(batch flowUploadBatch) {
	if h == nil || h.repo == nil {
		return
	}
	if len(batch.forwardTraffic) > 0 {
		fwdIDs := make([]int64, 0, len(batch.forwardTraffic))
		for id := range batch.forwardTraffic {
			if id > 0 {
				fwdIDs = append(fwdIDs, id)
			}
		}
		sort.Slice(fwdIDs, func(i, j int) bool { return fwdIDs[i] < fwdIDs[j] })
		for _, id := range fwdIDs {
			h.enforceForwardTrafficLimitIfNeeded(id)
		}
	}
	if len(batch.ixRouteTraffic) > 0 {
		routeIDs := make([]int64, 0, len(batch.ixRouteTraffic))
		for id := range batch.ixRouteTraffic {
			if id > 0 {
				routeIDs = append(routeIDs, id)
			}
		}
		sort.Slice(routeIDs, func(i, j int) bool { return routeIDs[i] < routeIDs[j] })
		for _, id := range routeIDs {
			h.enforceIXRouteTrafficLimitIfNeeded(id)
		}
	}
}

func (h *Handler) enforceForwardTrafficLimitIfNeeded(forwardID int64) {
	if h == nil || h.repo == nil || forwardID <= 0 {
		return
	}
	fwd, err := h.getForwardRecord(forwardID)
	if err != nil || fwd == nil {
		return
	}
	if !isBusinessTrafficExceeded(fwd.InFlow, fwd.OutFlow, fwd.TrafficLimitBytes) {
		return
	}
	if fwd.Status == 0 && fwd.LimitPaused == 1 {
		return
	}
	unlock := h.lockForwardLifecycle(forwardID)
	defer unlock()
	fresh, err := h.getForwardRecord(forwardID)
	if err != nil || fresh == nil {
		return
	}
	if !isBusinessTrafficExceeded(fresh.InFlow, fresh.OutFlow, fresh.TrafficLimitBytes) {
		return
	}
	if fresh.Status == 0 && fresh.LimitPaused == 1 {
		return
	}
	if fresh.Status == 1 {
		if ctrlErr := h.controlForwardServices(fresh, "PauseService", false); ctrlErr != nil {
			log.Printf("traffic limit auto-pause forward=%d PauseService warning: %v", forwardID, ctrlErr)
		}
	}
	h.onBusinessLifecycleChange(businessHealthTypeForward, forwardID, "limit_paused")
	if err := h.repo.MarkForwardTrafficLimitPaused(forwardID, time.Now().UnixMilli()); err != nil {
		log.Printf("traffic limit auto-pause forward=%d persist failed: %v", forwardID, err)
	}
}

func (h *Handler) enforceIXRouteTrafficLimitIfNeeded(routeID int64) {
	if h == nil || h.repo == nil || routeID <= 0 {
		return
	}
	route, err := h.repo.GetIXRoute(routeID)
	if err != nil || route == nil || route.DesiredState == "deleted" {
		return
	}
	if !isBusinessTrafficExceeded(route.InFlow, route.OutFlow, route.TrafficLimitBytes) {
		return
	}
	if route.DesiredState == "paused" && route.LimitPaused == 1 {
		return
	}
	now := time.Now().UnixMilli()
	h.onBusinessLifecycleChange(businessHealthTypeIXRoute, routeID, "limit_paused")
	if err := h.repo.MarkIXRouteTrafficLimitPaused(routeID, now); err != nil {
		log.Printf("traffic limit auto-pause ix_route=%d mark failed: %v", routeID, err)
	}
	if route.DesiredState != "paused" {
		if err := h.setIXRouteDesired(routeID, "paused"); err != nil {
			log.Printf("traffic limit auto-pause ix_route=%d pause warning: %v", routeID, err)
		}
	}
}
