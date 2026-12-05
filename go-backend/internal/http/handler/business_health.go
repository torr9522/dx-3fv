package handler

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log"
	"net/http"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

const (
	businessHealthTypeForward = "forward"
	businessHealthTypeIXRoute = "ix_route"

	businessHealthStatusHealthy    = "healthy"
	businessHealthStatusDegraded   = "degraded"
	businessHealthStatusTimeout    = "timeout"
	businessHealthStatusRecovering = "recovering"
	businessHealthStatusPartial    = "partial"
	businessHealthStatusUnverified = "unverified"
)

var (
	businessHealthInterval    = 60 * time.Second
	businessHealthTimeout     = 10 * time.Second
	businessHealthWorkerLimit = 8
	businessHealthEpoch       atomic.Int64
)

type businessHealthTarget struct {
	businessType string
	businessID   int64
	forward      *model.ForwardRecord
	ixRoute      *model.IXRoute
}

type businessProbeObservation struct {
	result        string
	details       interface{}
	latencyMS     float64
	failureStage  string
	failureReason string
}

type businessHealthResponse struct {
	model.BusinessHealth
	Details interface{} `json:"details"`
}

func nextBusinessHealthGeneration() int64 {
	for {
		current := businessHealthEpoch.Load()
		candidate := time.Now().UnixNano()
		if candidate <= current {
			candidate = current + 1
		}
		if businessHealthEpoch.CompareAndSwap(current, candidate) {
			return candidate
		}
	}
}

func buildBusinessHealthSnapshot(previous *model.BusinessHealth, target businessHealthTarget, observation businessProbeObservation, generation, now int64) (*model.BusinessHealth, error) {
	details, err := json.Marshal(observation.details)
	if err != nil {
		return nil, err
	}
	item := &model.BusinessHealth{
		BusinessType: target.businessType, BusinessID: target.businessID,
		DetailsJSON: string(details), LatencyMS: observation.latencyMS,
		FailureStage: observation.failureStage, FailureReason: observation.failureReason,
		Generation: generation, CheckedTime: now, CreatedTime: now, UpdatedTime: now,
	}
	if previous != nil {
		item.CreatedTime = previous.CreatedTime
		item.LastSuccessTime = previous.LastSuccessTime
		item.RecoveredTime = previous.RecoveredTime
	}

	switch observation.result {
	case "pass":
		item.LastSuccessTime = now
		if previous != nil && (previous.Status == businessHealthStatusDegraded || previous.Status == businessHealthStatusTimeout || previous.Status == businessHealthStatusRecovering) {
			item.SuccessStreak = previous.SuccessStreak + 1
			if item.SuccessStreak < 2 {
				item.Status = businessHealthStatusRecovering
			} else {
				item.Status = businessHealthStatusHealthy
				item.RecoveredTime = now
			}
		} else {
			item.Status = businessHealthStatusHealthy
			item.SuccessStreak = 1
		}
		item.FailureStage = ""
		item.FailureReason = ""
	case "partial":
		item.Status = businessHealthStatusPartial
		item.SuccessStreak = 0
	case "unverified":
		item.Status = businessHealthStatusUnverified
		item.SuccessStreak = 0
	default:
		if previous != nil && (previous.Status == businessHealthStatusDegraded || previous.Status == businessHealthStatusTimeout) {
			item.FailureStreak = previous.FailureStreak + 1
		} else {
			item.FailureStreak = 1
		}
		if item.FailureStreak >= 2 {
			item.Status = businessHealthStatusTimeout
		} else {
			item.Status = businessHealthStatusDegraded
		}
	}
	return item, nil
}

func (h *Handler) runBusinessHealthLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	interval := businessHealthInterval
	if interval <= 0 {
		interval = 60 * time.Second
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			h.runBusinessHealthRound(ctx)
		}
	}
}

func (h *Handler) runBusinessHealthRound(ctx context.Context) {
	forwards, err := h.repo.ListEnabledForwardsForHealth()
	if err != nil {
		log.Printf("business health scheduler failed op=list_forwards err=%v", err)
		return
	}
	routes, err := h.repo.ListEnabledIXRoutesForHealth()
	if err != nil {
		log.Printf("business health scheduler failed op=list_ix_routes err=%v", err)
		return
	}
	targets := make([]businessHealthTarget, 0, len(forwards)+len(routes))
	for i := range forwards {
		forward := forwards[i]
		targets = append(targets, businessHealthTarget{businessType: businessHealthTypeForward, businessID: forward.ID, forward: &forward})
	}
	for i := range routes {
		route := routes[i]
		targets = append(targets, businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: route.ID, ixRoute: &route})
	}
	if len(targets) == 0 {
		return
	}
	workers := businessHealthWorkerLimit
	if workers < 1 {
		workers = 1
	}
	if workers > len(targets) {
		workers = len(targets)
	}
	jobs := make(chan businessHealthTarget)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				h.checkBusinessHealthTarget(ctx, target)
			}
		}()
	}
	for _, target := range targets {
		select {
		case <-ctx.Done():
			close(jobs)
			wg.Wait()
			return
		case jobs <- target:
		}
	}
	close(jobs)
	wg.Wait()
}

func (h *Handler) checkBusinessHealthTarget(parent context.Context, target businessHealthTarget) {
	previous, err := h.repo.GetBusinessHealth(target.businessType, target.businessID)
	if err != nil {
		log.Printf("business health lookup failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
		return
	}
	timeout := businessHealthTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	observation := h.probeBusinessHealth(ctx, target)
	now := time.Now().UnixMilli()
	snapshot, err := buildBusinessHealthSnapshot(previous, target, observation, nextBusinessHealthGeneration(), now)
	if err != nil {
		log.Printf("business health encode failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
		return
	}
	if _, err := h.repo.SaveBusinessHealthIfNewer(snapshot); err != nil {
		log.Printf("business health save failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
	}
}

func (h *Handler) probeBusinessHealth(ctx context.Context, target businessHealthTarget) businessProbeObservation {
	if target.forward != nil {
		if !forwardSupportsTCP(target.forward.Protocol) {
			return tcpNotApplicableObservation(map[string]interface{}{
				"forwardName": target.forward.Name,
				"protocol":    target.forward.Protocol,
			})
		}
		payload, err := h.diagnoseForwardRuntimeForAutomaticHealth(ctx, target.forward)
		if err != nil {
			return failedBusinessObservation("runtime", err, nil)
		}
		h.appendAutomaticForwardEndToEnd(ctx, target.forward, payload)
		return observationFromForwardDiagnosis(payload)
	}
	if target.ixRoute != nil {
		if !ixRouteSupportsTCP(target.ixRoute.ProtocolMode) {
			return tcpNotApplicableObservation(map[string]interface{}{
				"routeId":      target.ixRoute.ID,
				"protocolMode": target.ixRoute.ProtocolMode,
			})
		}
		result, err := h.executeIXRouteDiagnosis(target.businessID, ixDiagnosisAuto)
		if err != nil {
			return failedBusinessObservation("runtime", err, nil)
		}
		return observationFromIXDiagnosis(result)
	}
	return failedBusinessObservation("runtime", errors.New("业务类型不支持自动检测"), nil)
}

func forwardSupportsTCP(protocol string) bool {
	for _, item := range forwardRuntimeProtocols(protocol) {
		if item == "tcp" {
			return true
		}
	}
	return false
}

func ixRouteSupportsTCP(protocolMode string) bool {
	protocols, err := ixRouteProtocols(protocolMode)
	if err != nil {
		return false
	}
	for _, protocol := range protocols {
		if protocol == "tcp" {
			return true
		}
	}
	return false
}

func tcpNotApplicableObservation(details interface{}) businessProbeObservation {
	return businessProbeObservation{
		result:        "unverified",
		details:       details,
		failureReason: "TCP 不适用/未检测",
	}
}

// diagnoseForwardRuntimeForAutomaticHealth keeps manual diagnosis unchanged
// while ensuring the scheduler never dispatches UDP Ping/Echo commands. TCP
// business entry probes are appended separately and exercise the configured
// forwarding data path.
func (h *Handler) diagnoseForwardRuntimeForAutomaticHealth(ctx context.Context, forward *model.ForwardRecord) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if forward != nil && forward.TunnelID <= 0 {
		return h.diagnoseDirectForwardRuntime(ctx, forward)
	}
	if payload, handled, err := h.diagnoseNftablesForwardRuntime(forward); handled || err != nil {
		return payload, err
	}
	forwardName, workItems, err := h.prepareForwardDiagnosis(forward)
	if err != nil {
		return nil, err
	}

	tcpItems := make([]diagnosisWorkItem, 0, len(workItems))
	skipped := make([]map[string]interface{}, 0)
	for _, item := range workItems {
		if isUDPBasedProtocol(item.protocol) {
			skipped = append(skipped, map[string]interface{}{
				"success": false, "status": "UNVERIFIED", "protocol": "udp",
				"method": "not_probed", "description": item.description,
				"message": "自动健康检测仅使用 TCP，未执行 UDP 探测",
			})
			continue
		}
		metadata := make(map[string]interface{}, len(item.metadata)+2)
		for key, value := range item.metadata {
			metadata[key] = value
		}
		metadata["protocol"] = "tcp"
		metadata["method"] = "tcp_connect"
		item.metadata = metadata
		tcpItems = append(tcpItems, item)
	}
	results := h.runDiagnosisWorkItems(ctx, tcpItems, nil)
	for _, item := range results {
		if asBool(item["success"], false) {
			item["status"] = "PASS"
		} else {
			item["status"] = "FAIL"
		}
	}
	results = append(results, skipped...)
	return map[string]interface{}{
		"forwardName": forwardName,
		"timestamp":   time.Now().UnixMilli(),
		"results":     results,
	}, nil
}

func (h *Handler) appendAutomaticForwardEndToEnd(ctx context.Context, forward *model.ForwardRecord, payload map[string]interface{}) {
	if forward == nil || payload == nil {
		return
	}
	includesTCP := false
	for _, protocol := range forwardRuntimeProtocols(forward.Protocol) {
		if protocol == "tcp" {
			includesTCP = true
			break
		}
	}
	if !includesTCP {
		return
	}
	ports, err := h.listForwardPorts(forward.ID)
	if err != nil {
		return
	}
	results, _ := payload["results"].([]map[string]interface{})
	for _, port := range ports {
		host := strings.Trim(strings.TrimSpace(port.InIP), "[]")
		if host == "" || host == "0.0.0.0" || host == "*" {
			host = "127.0.0.1"
		} else if host == "::" {
			host = "127.0.0.1"
		}
		options := diagnosisExecOptionsFromContext(ctx)
		data, probeErr := h.tcpPingViaNode(port.NodeID, host, port.Port, options)
		item := map[string]interface{}{
			"success": false, "status": "FAIL", "protocol": "tcp",
			"method": "tcp_connect_business_entry", "nodeId": fmt.Sprint(port.NodeID),
			"targetIp": host, "targetPort": port.Port,
			"description":   "业务入口 Listener 到落地端到端连接",
			"fromChainType": 1, "healthStage": "end_to_end",
		}
		if probeErr != nil {
			item["message"] = probeErr.Error()
		} else {
			item["success"] = boolFromCommand(data, "success")
			item["averageTime"] = numberFromCommand(data, "averageTime")
			item["packetLoss"] = numberFromCommand(data, "packetLoss")
			if asBool(item["success"], false) {
				item["status"] = "PASS"
			} else {
				item["message"] = defaultString(stringFromCommand(data, "errorMessage"), "端到端 TCP 建连失败")
			}
		}
		results = append(results, item)
	}
	payload["results"] = results
}

func failedBusinessObservation(stage string, err error, details interface{}) businessProbeObservation {
	reason := "检测失败"
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		reason = err.Error()
	}
	return businessProbeObservation{result: "fail", details: details, failureStage: stage, failureReason: reason}
}

func observationFromForwardDiagnosis(payload map[string]interface{}) businessProbeObservation {
	results, _ := payload["results"].([]map[string]interface{})
	observation := businessProbeObservation{result: "pass", details: payload}
	verified, unverified := 0, 0
	latencyTotal := 0.0
	for _, item := range results {
		protocol := strings.ToLower(strings.TrimSpace(fmt.Sprint(item["protocol"])))
		if protocol != "" && protocol != "<nil>" && protocol != "tcp" {
			continue
		}
		status := strings.ToUpper(strings.TrimSpace(fmt.Sprint(item["status"])))
		if status == "UNVERIFIED" || status == "NOT_PROBED" {
			unverified++
			continue
		}
		if asBool(item["success"], false) || status == "PASS" {
			verified++
			latencyTotal += numberFromCommand(item, "averageTime")
			continue
		}
		observation.result = "fail"
		observation.failureStage = forwardFailureStage(item)
		observation.failureReason = strings.TrimSpace(fmt.Sprint(item["message"]))
		if observation.failureReason == "" || observation.failureReason == "<nil>" {
			observation.failureReason = "链路探测失败"
		}
		return observation
	}
	if verified > 0 {
		observation.latencyMS = latencyTotal / float64(verified)
	}
	if verified == 0 || unverified > 0 {
		observation.result = "unverified"
		observation.failureReason = "TCP 全链路未返回可验证结果"
	}
	return observation
}

func forwardFailureStage(item map[string]interface{}) string {
	if stage := strings.TrimSpace(fmt.Sprint(item["healthStage"])); stage != "" && stage != "<nil>" {
		return stage
	}
	from := int(asInt64(item["fromChainType"], 0))
	to := int(asInt64(item["toChainType"], 0))
	if from == 1 && to == 2 {
		return "gz_to_ix"
	}
	if from == 2 || to == 3 {
		return "ix"
	}
	if from == 3 || to == 0 {
		return "landing"
	}
	return "runtime"
}

func observationFromIXDiagnosis(result *ixRouteDiagnosisResult) businessProbeObservation {
	observation := businessProbeObservation{result: "pass", details: result}
	verified, unverified := 0, 0
	latencyTotal := 0.0
	for _, leg := range result.Legs {
		if !strings.EqualFold(strings.TrimSpace(leg.Protocol), "tcp") {
			continue
		}
		switch leg.Status {
		case ixProbePass:
			verified++
			latencyTotal += leg.LatencyMS
		case ixProbeUnverified:
			unverified++
		case ixProbeFail:
			observation.result = "fail"
			observation.failureStage = leg.Leg
			observation.failureReason = leg.Error
			return observation
		}
	}
	if verified > 0 {
		observation.latencyMS = latencyTotal / float64(verified)
	}
	if verified == 0 || unverified > 0 {
		observation.result = "unverified"
		observation.failureReason = "TCP 全链路未返回可验证结果"
	}
	return observation
}

func (h *Handler) businessHealthList(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet {
		response.WriteJSON(w, response.ErrDefault("请求失败"))
		return
	}
	userID, roleID, err := userRoleFromRequest(r)
	if err != nil {
		response.WriteJSON(w, response.Err(401, "无效的token或token已过期"))
		return
	}
	items, err := h.repo.ListBusinessHealth()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	allowedForwards := map[int64]bool{}
	if roleID != 0 {
		forwards, listErr := h.repo.ListEnabledForwardsForHealth()
		if listErr != nil {
			response.WriteJSON(w, response.Err(-2, listErr.Error()))
			return
		}
		for _, item := range forwards {
			if item.UserID == userID {
				allowedForwards[item.ID] = true
			}
		}
	}
	result := make([]businessHealthResponse, 0, len(items))
	for _, item := range items {
		if roleID != 0 && (item.BusinessType != businessHealthTypeForward || !allowedForwards[item.BusinessID]) {
			continue
		}
		var details interface{}
		if err := json.Unmarshal([]byte(item.DetailsJSON), &details); err != nil {
			details = nil
		}
		result = append(result, businessHealthResponse{BusinessHealth: item, Details: details})
	}
	response.WriteJSON(w, response.OK(result))
}

func (h *Handler) businessHealthTargetsForNode(nodeID int64) ([]businessHealthTarget, error) {
	if h == nil || h.repo == nil || nodeID <= 0 {
		return nil, errors.New("节点无效")
	}
	targets := make([]businessHealthTarget, 0)
	seenForward := map[int64]bool{}
	forwardIDs, err := h.repo.ListActiveForwardIDsByNode(nodeID)
	if err != nil {
		return nil, err
	}
	tunnelIDs, err := h.repo.ListActiveTunnelIDsByNode(nodeID)
	if err != nil {
		return nil, err
	}
	for _, tunnelID := range tunnelIDs {
		forwards, listErr := h.repo.ListForwardsByTunnel(tunnelID)
		if listErr != nil {
			return nil, listErr
		}
		for _, forward := range forwards {
			if forward.Status == 1 {
				forwardIDs = append(forwardIDs, forward.ID)
			}
		}
	}
	for _, forwardID := range forwardIDs {
		if forwardID <= 0 || seenForward[forwardID] {
			continue
		}
		forward, getErr := h.repo.GetForwardRecord(forwardID)
		if getErr != nil {
			return nil, getErr
		}
		if forward == nil || forward.Status != 1 {
			continue
		}
		seenForward[forwardID] = true
		targets = append(targets, businessHealthTarget{businessType: businessHealthTypeForward, businessID: forwardID, forward: forward})
	}
	routeIDs, err := h.repo.ListIXRouteIDsByNode(nodeID)
	if err != nil {
		return nil, err
	}
	for _, routeID := range routeIDs {
		route, getErr := h.repo.GetIXRoute(routeID)
		if getErr != nil {
			return nil, getErr
		}
		if route == nil || route.DesiredState != "active" {
			continue
		}
		targets = append(targets, businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: routeID, ixRoute: route})
	}
	return targets, nil
}

// onNodeOffline is invoked only after the generation-safe WebSocket session
// transition was accepted. It records one failed sample for dependent lines;
// the normal scheduler confirms timeout on the second failed sample.
func (h *Handler) onNodeOffline(nodeID int64) {
	targets, err := h.businessHealthTargetsForNode(nodeID)
	if err != nil {
		log.Printf("node offline health propagation failed node_id=%d err=%v", nodeID, err)
		return
	}
	for _, target := range targets {
		previous, getErr := h.repo.GetBusinessHealth(target.businessType, target.businessID)
		if getErr != nil {
			continue
		}
		now := time.Now().UnixMilli()
		observation := failedBusinessObservation("agent", fmt.Errorf("节点 %d Agent 已离线", nodeID), map[string]interface{}{"nodeId": nodeID, "state": "offline"})
		snapshot, buildErr := buildBusinessHealthSnapshot(previous, target, observation, nextBusinessHealthGeneration(), now)
		if buildErr == nil {
			_, _ = h.repo.SaveBusinessHealthIfNewer(snapshot)
		}
	}
}

func (h *Handler) probeNodeDependentHealth(nodeID int64) {
	targets, err := h.businessHealthTargetsForNode(nodeID)
	if err != nil {
		log.Printf("node recovery health lookup failed node_id=%d err=%v", nodeID, err)
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), businessHealthTimeout*time.Duration(max(1, len(targets))))
	defer cancel()
	for _, target := range targets {
		h.checkBusinessHealthTarget(ctx, target)
	}
}
