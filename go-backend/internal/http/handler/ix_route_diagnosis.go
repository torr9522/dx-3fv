package handler

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
)

const (
	ixProbePass       = "PASS"
	ixProbeFail       = "FAIL"
	ixProbeUnverified = "UNVERIFIED"

	ixDiagnosisManual ixDiagnosisTaskType = "MANUAL_DIAGNOSTIC"
	ixDiagnosisAuto   ixDiagnosisTaskType = "AUTO_HEALTH_CHECK"
)

type ixDiagnosisTaskType string

type ixRouteDiagnosisRequest struct {
	ID          int64               `json:"id"`
	TaskType    ixDiagnosisTaskType `json:"taskType"`
	PayloadEcho bool                `json:"payloadEcho"`
}

type ixRouteProbeLeg struct {
	Protocol     string  `json:"protocol"`
	Leg          string  `json:"leg"`
	Section      string  `json:"section,omitempty"`
	From         string  `json:"from"`
	To           string  `json:"to"`
	Target       string  `json:"target,omitempty"`
	Method       string  `json:"method"`
	Status       string  `json:"status"`
	LatencyMS    float64 `json:"latencyMs"`
	Loss         float64 `json:"loss"`
	FailureRate  float64 `json:"failureRate"`
	SuccessCount int     `json:"successCount,omitempty"`
	TotalCount   int     `json:"totalCount,omitempty"`
	Quality      string  `json:"quality,omitempty"`
	Error        string  `json:"error,omitempty"`
}

type ixRouteDiagnosisResult struct {
	ID                 int64               `json:"id"`
	RouteID            int64               `json:"routeId"`
	RouteName          string              `json:"routeName,omitempty"`
	TaskType           ixDiagnosisTaskType `json:"taskType"`
	ProtocolMode       string              `json:"protocolMode"`
	PayloadEcho        bool                `json:"payloadEcho"`
	OverallStatus      string              `json:"overallStatus"`
	TCPNotApplicable   bool                `json:"tcpNotApplicable,omitempty"`
	Message            string              `json:"message,omitempty"`
	EstimatedLatencyMS float64             `json:"estimatedLatencyMs"`
	TotalHops          int                 `json:"totalHops"`
	SuccessHops        int                 `json:"successHops"`
	FailedHops         int                 `json:"failedHops"`
	FaultLocation      string              `json:"faultLocation,omitempty"`
	FaultReason        string              `json:"faultReason,omitempty"`
	StartedTime        int64               `json:"startedTime"`
	CompletedTime      int64               `json:"completedTime"`
	Legs               []ixRouteProbeLeg   `json:"legs"`
}

func numberFromCommand(data map[string]interface{}, key string) float64 {
	if data == nil {
		return 0
	}
	switch value := data[key].(type) {
	case float64:
		return value
	case float32:
		return float64(value)
	case int:
		return float64(value)
	case int64:
		return float64(value)
	default:
		return 0
	}
}

func boolFromCommand(data map[string]interface{}, key string) bool {
	value, _ := data[key].(bool)
	return value
}

func stringFromCommand(data map[string]interface{}, key string) string {
	value, _ := data[key].(string)
	return strings.TrimSpace(value)
}

func unverifiedIXLeg(protocol, leg, from, to, method, reason string) ixRouteProbeLeg {
	return ixRouteProbeLeg{Protocol: protocol, Leg: leg, From: from, To: to, Method: method, Status: ixProbeUnverified, Error: reason}
}

func (h *Handler) tcpConnectIXLeg(nodeID int64, leg, from, to, host string, port int) ixRouteProbeLeg {
	return h.tcpConnectIXLegWithMode(context.Background(), nodeID, leg, from, to, host, port, true)
}

func (h *Handler) tcpConnectIXLegWithContext(ctx context.Context, nodeID int64, leg, from, to, host string, port int) ixRouteProbeLeg {
	return h.tcpConnectIXLegWithMode(ctx, nodeID, leg, from, to, host, port, false)
}

func (h *Handler) tcpConnectIXLegWithMode(ctx context.Context, nodeID int64, leg, from, to, host string, port int, manual bool) ixRouteProbeLeg {
	section := "目标连接"
	if leg == "gz_to_ix" {
		section = "隧道链路"
	}
	pingCount := 1
	pingTimeoutMS := 5000
	commandTimeout := 8 * time.Second
	if manual {
		pingCount = manualDiagnosisPingCount
		pingTimeoutMS = manualDiagnosisAttemptTimeout
		commandTimeout = manualDiagnosisHopTimeout
	}
	item := ixRouteProbeLeg{
		Protocol:   "tcp",
		Leg:        leg,
		Section:    section,
		From:       from,
		To:         to,
		Target:     fmt.Sprintf("%s:%d", host, port),
		Method:     "tcp_connect",
		TotalCount: pingCount,
	}
	if ctx != nil && ctx.Err() != nil {
		item.Status = ixProbeFail
		item.Loss = 100
		item.FailureRate = 100
		item.Quality = "失败"
		item.Error = "连接超时"
		return item
	}
	if ctx != nil {
		if deadline, ok := ctx.Deadline(); ok {
			remaining := time.Until(deadline)
			if remaining <= 0 {
				item.Status = ixProbeFail
				item.Loss = 100
				item.FailureRate = 100
				item.Quality = "失败"
				item.Error = "连接超时"
				return item
			}
			if remaining < commandTimeout {
				commandTimeout = remaining
			}
			if remMS := int(remaining / time.Millisecond); remMS < pingTimeoutMS {
				if remMS < 200 {
					remMS = 200
				}
				pingTimeoutMS = remMS
			}
		}
	}
	var roundScope *businessHealthRoundScope
	if !manual {
		roundScope = businessHealthRoundScopeFromContext(ctx)
	}
	data, err := h.tcpPingViaNode(nodeID, host, port, diagnosisExecOptions{
		pingCount:      pingCount,
		pingTimeoutMS:  pingTimeoutMS,
		commandTimeout: commandTimeout,
		roundScope:     roundScope,
		ctx:            ctx,
	})
	if err != nil {
		item.Status = ixProbeFail
		item.Loss = 100
		item.FailureRate = 100
		item.Quality = "失败"
		item.Error = localizeProbeError(err.Error())
		return item
	}
	item.LatencyMS = roundLatencyMS(numberFromCommand(data, "averageTime"))
	item.Loss = roundLatencyMS(numberFromCommand(data, "packetLoss"))
	item.FailureRate = item.Loss
	if sc := int(asInt64(data["successCount"], 0)); sc > 0 {
		item.SuccessCount = sc
	}
	if tc := int(asInt64(data["totalCount"], 0)); tc > 0 {
		item.TotalCount = tc
	}
	if boolFromCommand(data, "success") {
		item.Status = ixProbePass
		if item.SuccessCount == 0 {
			item.SuccessCount = item.TotalCount
		}
		item.Quality = diagnosisQualityLabel(item.LatencyMS, item.FailureRate, true)
	} else {
		item.Status = ixProbeFail
		item.Loss = 100
		item.FailureRate = 100
		item.Quality = "失败"
		rawErr := stringFromCommand(data, "errorMessage")
		item.Error = localizeProbeError(rawErr)
	}
	return item
}

func (h *Handler) echoIXLeg(nodeID int64, protocol, leg, from, to, host string, port int, nonce string) ixRouteProbeLeg {
	method := protocol + "_nonce_echo"
	item := ixRouteProbeLeg{Protocol: protocol, Leg: leg, From: from, To: to, Method: method}
	res, err := h.sendNodeCommandWithTimeout(nodeID, "EchoProbe", map[string]interface{}{
		"protocol": protocol, "ip": host, "port": port, "payload": nonce, "timeout": 5000,
	}, 8*time.Second, false, false)
	if err != nil {
		item.Status, item.Error = ixProbeFail, err.Error()
		return item
	}
	item.LatencyMS = numberFromCommand(res.Data, "latencyMs")
	if boolFromCommand(res.Data, "success") {
		item.Status = ixProbePass
	} else {
		probeError := stringFromCommand(res.Data, "errorMessage")
		if strings.Contains(probeError, "nonce 不一致") || strings.Contains(strings.ToLower(probeError), "nonce mismatch") {
			item.Status = ixProbeFail
			item.Error = probeError
			return item
		}
		// A raw nonce timeout against an arbitrary business service only proves
		// that the target did not behave as an echo server. It does not prove
		// that the forwarding path is down.
		item.Status = ixProbeUnverified
		item.Error = probeError
		if item.Error == "" {
			item.Error = "nonce payload did not return"
		}
		item.Error = "受控 Echo 未返回 nonce，无法据此判定业务链路失败: " + item.Error
	}
	return item
}

func ixLocalProbeHost(node *model.Node, protocol string) string {
	if node == nil {
		return "127.0.0.1"
	}
	host := node.TCPListenAddr
	if protocol == "udp" {
		host = node.UDPListenAddr
	}
	host = strings.Trim(strings.TrimSpace(host), "[]")
	switch host {
	case "", "0.0.0.0", "*":
		return "127.0.0.1"
	case "::":
		return "127.0.0.1"
	default:
		return host
	}
}

func overallIXProbeStatus(legs []ixRouteProbeLeg) string {
	overall := ixProbePass
	for _, leg := range legs {
		if leg.Status == ixProbeFail {
			return ixProbeFail
		}
		if leg.Status == ixProbeUnverified {
			overall = ixProbeUnverified
		}
	}
	return overall
}

func (h *Handler) activeIXRouteResource(routeID int64) (*model.IXPortResource, error) {
	leases, err := h.repo.ListIXPortLeases(ixRouteOwnerIX, routeID)
	if err != nil {
		return nil, err
	}
	for i := len(leases) - 1; i >= 0; i-- {
		if leases[i].State != "active" {
			continue
		}
		resource, err := h.repo.GetIXPortResource(leases[i].ResourceID)
		if err != nil {
			return nil, err
		}
		if resource != nil {
			return resource, nil
		}
	}
	return nil, errors.New("IX active NAT resource is unavailable")
}

func (h *Handler) runIXRouteDiagnosis(routeID int64) (*ixRouteDiagnosisResult, error) {
	return h.executeIXRouteDiagnosis(routeID, ixDiagnosisManual)
}

// executeIXRouteDiagnosis shares only the low-level Agent probe transport.
// Manual and automatic tasks retain separate policies and persistence paths.
func (h *Handler) executeIXRouteDiagnosis(routeID int64, taskType ixDiagnosisTaskType) (*ixRouteDiagnosisResult, error) {
	return h.executeIXRouteDiagnosisWithContext(context.Background(), routeID, taskType)
}

func (h *Handler) executeIXRouteDiagnosisWithContext(ctx context.Context, routeID int64, taskType ixDiagnosisTaskType) (*ixRouteDiagnosisResult, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if taskType != ixDiagnosisManual && taskType != ixDiagnosisAuto {
		return nil, errors.New("unsupported diagnosis task type")
	}
	manual := taskType == ixDiagnosisManual
	route, err := h.repo.GetIXRoute(routeID)
	if err != nil || route == nil {
		return nil, errors.New("多端口业务不存在")
	}
	if route.DesiredState != "active" || route.ObservedState != "active" {
		return nil, errors.New("只有已生效的多端口业务可以诊断")
	}
	profile, err := h.repo.GetIXPathProfile(route.PathProfileID)
	if err != nil || profile == nil {
		return nil, errors.New("前置入口到 IX 路径不存在")
	}
	entryNode, err := h.repo.GetNodeByID(profile.EntryNodeID)
	if err != nil || entryNode == nil {
		return nil, errors.New("前置入口节点不存在")
	}
	ixNode, err := h.repo.GetNodeByID(profile.IXNodeID)
	if err != nil || ixNode == nil {
		return nil, errors.New("IX 节点不存在")
	}
	resource, err := h.activeIXRouteResource(route.ID)
	if err != nil {
		return nil, err
	}
	if resource.NodeID != profile.IXNodeID || resource.PoolID != profile.IXPoolID ||
		resource.PublicPort != route.IXPublicPort || resource.InternalPort != route.IXInternalPort {
		return nil, errors.New("IX active NAT resource does not match the current business route")
	}
	landingHost := strings.TrimSpace(route.LandingHost)
	if landingHost == "" || route.LandingPort < 1 || route.LandingPort > 65535 {
		return nil, errors.New("落地诊断目标无效")
	}
	ixPublicHost := strings.TrimSpace(resource.PublicIP)
	if ixPublicHost == "" {
		ixPublicHost = strings.TrimSpace(ixNode.ServerIP)
	}
	if ixPublicHost == "" || route.IXPublicPort < 1 || route.IXPublicPort > 65535 {
		return nil, errors.New("IX diagnosis target is invalid")
	}
	started := time.Now().UnixMilli()
	result := &ixRouteDiagnosisResult{
		RouteID: route.ID, RouteName: route.Name, TaskType: taskType, ProtocolMode: route.ProtocolMode,
		PayloadEcho: false, StartedTime: started,
	}
	if !ixRouteSupportsTCP(route.ProtocolMode) {
		result.TCPNotApplicable = true
		result.OverallStatus = "TCP_NOT_APPLICABLE"
		result.Message = "当前业务为纯 UDP 协议，TCP 链路探测不适用"
		result.CompletedTime = time.Now().UnixMilli()
		return result, nil
	}
	// Verify entry runtime listener without loopback 127.0.0.1 TCP dial.
	if err := h.verifyIXRouteEntryListener(ctx, route.ID, profile.EntryNodeID, entryNode.Name); err != nil {
		localized := localizeProbeError(err.Error())
		result.Legs = append(result.Legs, ixRouteProbeLeg{
			Protocol:    "tcp",
			Leg:         "runtime",
			Section:     "隧道链路",
			From:        entryNode.Name,
			To:          ixNode.Name,
			Method:      "service_check",
			Status:      ixProbeFail,
			Loss:        100,
			FailureRate: 100,
			Quality:     "失败",
			Error:       localized,
		})
	} else {
		result.Legs = append(result.Legs,
			h.tcpConnectIXLegWithMode(ctx, profile.EntryNodeID, "gz_to_ix", entryNode.Name, ixNode.Name, ixPublicHost, route.IXPublicPort, manual),
			h.tcpConnectIXLegWithMode(ctx, profile.IXNodeID, "ix_to_landing", ixNode.Name, "目标落地", landingHost, route.LandingPort, manual),
		)
	}
	result.OverallStatus = overallIXProbeStatus(result.Legs)
	result.TotalHops = len(result.Legs)
	sumLatency := 0.0
	for _, leg := range result.Legs {
		if leg.Status == ixProbePass {
			result.SuccessHops++
			sumLatency += leg.LatencyMS
		} else if leg.Status == ixProbeFail {
			result.FailedHops++
			if result.FaultLocation == "" {
				result.FaultLocation = fmt.Sprintf("%s → %s", leg.From, leg.To)
				result.FaultReason = localizeProbeError(leg.Error)
			}
		}
	}
	if result.OverallStatus == ixProbePass {
		result.EstimatedLatencyMS = roundLatencyMS(sumLatency)
	}
	result.CompletedTime = time.Now().UnixMilli()
	if manual {
		stored := &model.IXRouteDiagnosis{RouteID: route.ID, ProtocolMode: route.ProtocolMode, PayloadEcho: false, OverallStatus: result.OverallStatus, StartedTime: result.StartedTime, CompletedTime: result.CompletedTime}
		if err := h.repo.SaveIXRouteDiagnosis(stored, result.Legs); err != nil {
			return nil, err
		}
		result.ID = stored.ID
	}
	return result, nil
}

func (h *Handler) ixRouteDiagnose(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !requireIXPortAdmin(w, r) {
		return
	}
	var request ixRouteDiagnosisRequest
	if err := decodeJSON(r.Body, &request); err != nil || request.ID <= 0 {
		response.WriteJSON(w, response.Err(500, "业务不能为空"))
		return
	}
	if request.TaskType != "" && request.TaskType != ixDiagnosisManual {
		response.WriteJSON(w, response.Err(500, "手动诊断任务类型无效"))
		return
	}
	// payloadEcho is accepted for older clients but no longer changes the
	// manual policy. Manual diagnosis verifies the three configured TCP legs.
	ctx, cancel := context.WithTimeout(r.Context(), manualDiagnosisTotalTimeout)
	defer cancel()
	result, err := h.executeIXRouteDiagnosisWithContext(ctx, request.ID, ixDiagnosisManual)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(result))
}

func (h *Handler) ixRouteDiagnosisLatest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !requireIXPortAdmin(w, r) {
		return
	}
	id, err := strconv.ParseInt(strings.TrimSpace(r.URL.Query().Get("id")), 10, 64)
	if err != nil || id <= 0 {
		response.WriteJSON(w, response.Err(500, "业务不能为空"))
		return
	}
	item, err := h.repo.GetLatestIXRouteDiagnosis(id)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(item))
}
