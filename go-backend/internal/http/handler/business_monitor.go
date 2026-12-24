package handler

import (
	"encoding/json"
	"fmt"
	"log"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"sync/atomic"
	"time"

	"go-backend/internal/http/response"
	"go-backend/internal/store/model"
	"go-backend/internal/store/repo"
)

const businessFaultIncidentRetention = 7 * 24 * time.Hour

var lastFaultIncidentPruneMS atomic.Int64

type businessMonitorSummary struct {
	Total            int `json:"total"`
	Enabled          int `json:"enabled"`
	Healthy          int `json:"healthy"`
	Fault            int `json:"fault"`
	Degraded         int `json:"degraded"`
	Recovering       int `json:"recovering"`
	Offline          int `json:"offline"`
	Stale            int `json:"stale"`
	Waiting          int `json:"waiting"`
	Paused           int `json:"paused"`
	LimitPaused      int `json:"limitPaused"`
	TCPNotApplicable int `json:"tcpNotApplicable"`
	AbnormalTotal    int `json:"abnormalTotal"`
	ByType                 struct {
		Single    int `json:"single"`
		Tunnel    int `json:"tunnel"`
		Multiport int `json:"multiport"`
	} `json:"byType"`
	ActiveSpeedtestNodeIDs []int64 `json:"activeSpeedtestNodeIds,omitempty"`
	SpeedtestNotice        string  `json:"speedtestNotice,omitempty"`
}

type businessMonitorOfflineNode struct {
	NodeID        int64  `json:"nodeId"`
	NodeName      string `json:"nodeName"`
	AffectedCount int    `json:"affectedCount"`
}

type businessMonitorFilterOption struct {
	ID   int64  `json:"id,omitempty"`
	Name string `json:"name"`
}

type businessMonitorItem struct {
	BusinessType               string  `json:"businessType"`
	SubType                    string  `json:"subType"`
	BusinessID                 int64   `json:"businessId"`
	Name                       string  `json:"name"`
	Protocol                   string  `json:"protocol"`
	Enabled                    bool    `json:"enabled"`
	Paused                     bool    `json:"paused"`
	LimitPaused                bool    `json:"limitPaused"`
	GroupName                  string  `json:"groupName,omitempty"`
	EntryNodeID                int64   `json:"entryNodeId,omitempty"`
	EntryNodeName              string  `json:"entryNodeName,omitempty"`
	EntryAddress               string  `json:"entryAddress,omitempty"`
	IXNodeID                   int64   `json:"ixNodeId,omitempty"`
	IXNodeName                 string  `json:"ixNodeName,omitempty"`
	IXPort                     int     `json:"ixPort,omitempty"`
	TargetAddress              string  `json:"targetAddress,omitempty"`
	Status                     string  `json:"status"`
	EffectiveStatus            string  `json:"effectiveStatus"`
	Stale                      bool    `json:"stale"`
	NodeOffline                bool    `json:"nodeOffline"`
	EstimatedLatencyMS         float64 `json:"estimatedLatencyMs"`
	FailureStage               string  `json:"failureStage,omitempty"`
	FailureLabel               string  `json:"failureLabel,omitempty"`
	FailureReason              string  `json:"failureReason,omitempty"`
	FailureStreak              int     `json:"failureStreak"`
	SuccessStreak              int     `json:"successStreak"`
	CheckedTime                int64   `json:"checkedTime"`
	LastSuccessTime            int64   `json:"lastSuccessTime"`
	RecoveredTime              int64   `json:"recoveredTime"`
	ActiveIncidentStartedTime  int64   `json:"activeIncidentStartedTime,omitempty"`
	ActiveIncidentFailureCount int     `json:"activeIncidentFailureCount,omitempty"`
}

type businessMonitorOverviewResponse struct {
	GeneratedAt  int64                        `json:"generatedAt"`
	Summary      businessMonitorSummary       `json:"summary"`
	OfflineNodes []businessMonitorOfflineNode `json:"offlineNodes"`
	Filters      struct {
		EntryNodes []businessMonitorFilterOption `json:"entryNodes"`
		IXNodes    []businessMonitorFilterOption `json:"ixNodes"`
		Groups     []string                      `json:"groups"`
	} `json:"filters"`
	Items []businessMonitorItem `json:"items"`
}

func resolveOfflineFailureStage(entryNodeID, ixNodeID int64, offlineNodeIDs []int64) string {
	if len(offlineNodeIDs) == 0 {
		return "node_offline"
	}
	entryOff := false
	ixOff := false
	for _, nid := range offlineNodeIDs {
		if entryNodeID > 0 && nid == entryNodeID {
			entryOff = true
		}
		if ixNodeID > 0 && nid == ixNodeID {
			ixOff = true
		}
	}
	switch {
	case entryOff && ixOff:
		return "both_offline"
	case entryOff:
		return "entry_offline"
	case ixOff:
		return "ix_offline"
	default:
		return "node_offline"
	}
}

func formatBusinessFailureLabelWithNode(stage, entryNodeName, ixNodeName, targetAddr, offlineNodeNames string) string {
	entry := strings.TrimSpace(entryNodeName)
	if entry == "" {
		entry = "前置入口"
	}
	ix := strings.TrimSpace(ixNodeName)
	if ix == "" {
		ix = "IX 节点"
	}
	target := strings.TrimSpace(targetAddr)
	if target == "" {
		target = "目标落地"
	}
	offNames := strings.TrimSpace(offlineNodeNames)
	switch strings.ToLower(strings.TrimSpace(stage)) {
	case "entry_offline":
		return fmt.Sprintf("前置节点离线（%s）", entry)
	case "ix_offline":
		return fmt.Sprintf("IX 节点离线（%s）", ix)
	case "both_offline":
		return fmt.Sprintf("前置与 IX 节点离线（%s、%s）", entry, ix)
	case "node_offline", "agent", "agent_offline", "offline":
		if offNames != "" {
			if strings.TrimSpace(ixNodeName) != "" && offNames == strings.TrimSpace(ixNodeName) && offNames != strings.TrimSpace(entryNodeName) {
				return fmt.Sprintf("IX 节点离线（%s）", offNames)
			}
			if strings.TrimSpace(entryNodeName) != "" && offNames == strings.TrimSpace(entryNodeName) {
				return fmt.Sprintf("前置节点离线（%s）", offNames)
			}
			return fmt.Sprintf("节点离线（%s）", offNames)
		}
		if strings.TrimSpace(ixNodeName) == "" && strings.TrimSpace(entryNodeName) != "" {
			return fmt.Sprintf("前置节点离线（%s）", entry)
		}
		return "主机管理连接异常，业务连通性待确认"
	case "runtime":
		if offNames != "" {
			return fmt.Sprintf("节点监听/运行时异常（%s）", offNames)
		}
		return fmt.Sprintf("节点监听/运行时异常（%s）", entry)
	case "gz_to_ix":
		return fmt.Sprintf("%s → %s", entry, ix)
	case "ix":
		return fmt.Sprintf("中转链路异常（%s）", ix)
	case "ix_to_landing":
		return fmt.Sprintf("%s → %s", ix, target)
	case "landing":
		if strings.TrimSpace(ixNodeName) != "" {
			return fmt.Sprintf("%s → %s", ix, target)
		}
		return fmt.Sprintf("%s → %s", entry, target)
	default:
		if strings.TrimSpace(stage) != "" {
			return stage
		}
		return ""
	}
}

func formatBusinessFailureLabel(stage, entryNodeName, ixNodeName, targetAddr string) string {
	return formatBusinessFailureLabelWithNode(stage, entryNodeName, ixNodeName, targetAddr, "")
}

func (h *Handler) resolveBusinessIncidentMetadata(target businessHealthTarget) (subType, name string, entryID int64, entryName string, ixID int64, ixName, targetSummary string) {
	if h == nil || h.repo == nil {
		return "single", "", 0, "", 0, "", ""
	}
	switch target.businessType {
	case businessHealthTypeForward:
		fwd := target.forward
		if fwd == nil {
			fwd, _ = h.repo.GetForwardRecord(target.businessID)
		}
		if fwd == nil {
			return "single", fmt.Sprintf("业务#%d", target.businessID), 0, "", 0, "", ""
		}
		name = fwd.Name
		targetSummary = strings.TrimSpace(fwd.RemoteAddr)
		if fwd.TunnelID <= 0 {
			subType = "single"
			if ports, err := h.listForwardPorts(fwd.ID); err == nil && len(ports) > 0 {
				entryID = ports[0].NodeID
				entryName = h.resolveDisplayNodeName(entryID)
			}
		} else {
			subType = "tunnel"
			if chains, err := h.listChainNodesForTunnel(fwd.TunnelID); err == nil {
				inNodes, _, outNodes := splitChainNodeGroups(chains)
				if len(inNodes) > 0 {
					entryID = inNodes[0].NodeID
					entryName = inNodes[0].NodeName
				}
				if len(outNodes) > 0 {
					ixID = outNodes[0].NodeID
					ixName = outNodes[0].NodeName
				}
			}
		}
	case businessHealthTypeIXRoute:
		subType = "multiport"
		route := target.ixRoute
		if route == nil {
			route, _ = h.repo.GetIXRoute(target.businessID)
		}
		if route == nil {
			return "multiport", fmt.Sprintf("多端口#%d", target.businessID), 0, "", 0, "", ""
		}
		name = route.Name
		targetSummary = fmt.Sprintf("%s:%d", strings.TrimSpace(route.LandingHost), route.LandingPort)
		if prof, err := h.repo.GetIXPathProfile(route.PathProfileID); err == nil && prof != nil {
			entryID = prof.EntryNodeID
			entryName = h.resolveDisplayNodeName(entryID)
			ixID = prof.IXNodeID
			ixName = h.resolveDisplayNodeName(ixID)
		}
	}
	return subType, name, entryID, entryName, ixID, ixName, targetSummary
}

func (h *Handler) maybePruneClosedBusinessFaultIncidents(now int64) {
	if h == nil || h.repo == nil {
		return
	}
	prev := lastFaultIncidentPruneMS.Load()
	if prev > 0 && now-prev < int64((10*time.Minute)/time.Millisecond) {
		return
	}
	if !lastFaultIncidentPruneMS.CompareAndSwap(prev, now) {
		return
	}
	cutoff := now - businessFaultIncidentRetention.Milliseconds()
	if _, err := h.repo.PruneClosedBusinessFaultIncidents(cutoff); err != nil {
		log.Printf("business fault incident prune failed: %v", err)
	}
}

func effectiveStatusSortRank(status string) int {
	switch status {
	case businessHealthStatusTimeout:
		return 0
	case businessHealthStatusOffline:
		return 1
	case businessHealthStatusDegraded:
		return 2
	case businessHealthStatusStale:
		return 3
	case businessHealthStatusRecovering:
		return 4
	case businessHealthStatusWaiting:
		return 5
	case businessHealthStatusHealthy:
		return 6
	case businessHealthStatusUnverified:
		return 7
	case businessHealthStatusPaused:
		return 8
	default:
		return 9
	}
}

func (h *Handler) buildBusinessMonitorOverview(now int64) (*businessMonitorOverviewResponse, error) {
	if h == nil || h.repo == nil {
		return nil, fmt.Errorf("handler not initialized")
	}
	resp := &businessMonitorOverviewResponse{
		GeneratedAt:  now,
		OfflineNodes: []businessMonitorOfflineNode{},
		Items:        []businessMonitorItem{},
	}
	resp.Filters.EntryNodes = []businessMonitorFilterOption{}
	resp.Filters.IXNodes = []businessMonitorFilterOption{}
	resp.Filters.Groups = []string{}

	healthRows, err := h.repo.ListBusinessHealth()
	if err != nil {
		return nil, err
	}
	healthByKey := make(map[string]model.BusinessHealth, len(healthRows))
	for _, hr := range healthRows {
		healthByKey[fmt.Sprintf("%s:%d", hr.BusinessType, hr.BusinessID)] = hr
	}
	activeIncidents, err := h.repo.ListActiveBusinessFaultIncidentsMap()
	if err != nil {
		activeIncidents = map[string]model.BusinessFaultIncident{}
	}

	nodeNameByID := map[int64]string{}
	nodeStatusCache := map[int64]int{}
	nodeIPByID := map[int64]string{}
	if allNodes, nErr := h.repo.ListNodes(); nErr == nil {
		for _, n := range allNodes {
			nid := asInt64(n["id"], 0)
			if nid <= 0 {
				continue
			}
			nodeNameByID[nid] = strings.TrimSpace(asString(n["name"]))
			nodeStatusCache[nid] = int(asInt64(n["status"], 0))
			ip := strings.TrimSpace(asString(n["ip"]))
			if ip == "" {
				ip = strings.TrimSpace(asString(n["serverIp"]))
			}
			nodeIPByID[nid] = ip
		}
	}

	pageGroupNames := map[int64]string{}
	var pageGroups []model.ForwardPageGroup
	if err := h.repo.DB().Find(&pageGroups).Error; err == nil {
		for _, pg := range pageGroups {
			pageGroupNames[pg.ID] = pg.Name
		}
	}

	tunnelsByID := map[int64]model.Tunnel{}
	var tunnels []model.Tunnel
	if err := h.repo.DB().Find(&tunnels).Error; err == nil {
		for _, tun := range tunnels {
			tunnelsByID[tun.ID] = tun
		}
	}

	chainCache := map[int64][]chainNodeRecord{}
	getChains := func(tunnelID int64) []chainNodeRecord {
		if rows, ok := chainCache[tunnelID]; ok {
			return rows
		}
		rows, _ := h.listChainNodesForTunnel(tunnelID)
		chainCache[tunnelID] = rows
		return rows
	}

	profileMap := map[int64]model.IXPathProfile{}
	if profiles, pErr := h.repo.ListIXPathProfiles(); pErr == nil {
		for _, p := range profiles {
			profileMap[p.ID] = p
		}
	}

	forwards, err := h.repo.ListAllForwardsForMonitor()
	if err != nil {
		return nil, err
	}
	routes, err := h.repo.ListAllIXRoutesForMonitor()
	if err != nil {
		return nil, err
	}

	// Preload forward_port in one query to avoid N+1 at 200+ businesses!
	forwardPortsByID := map[int64][]model.ForwardPort{}
	var allForwardPorts []model.ForwardPort
	if err := h.repo.DB().Order("id ASC").Find(&allForwardPorts).Error; err == nil {
		for _, fp := range allForwardPorts {
			forwardPortsByID[fp.ForwardID] = append(forwardPortsByID[fp.ForwardID], fp)
		}
	}

	offlineAffected := map[int64]int{}
	entryNodeOpts := map[int64]string{}
	ixNodeOpts := map[int64]string{}
	groupSet := map[string]bool{}

	recordSummary := func(item *businessMonitorItem) {
		resp.Summary.Total++
		switch item.SubType {
		case "single":
			resp.Summary.ByType.Single++
		case "tunnel":
			resp.Summary.ByType.Tunnel++
		case "multiport":
			resp.Summary.ByType.Multiport++
		}
		if !item.Enabled {
			resp.Summary.Paused++
			if item.LimitPaused {
				resp.Summary.LimitPaused++
			}
			return
		}
		resp.Summary.Enabled++
		switch item.EffectiveStatus {
		case businessHealthStatusHealthy:
			resp.Summary.Healthy++
		case businessHealthStatusTimeout:
			resp.Summary.Fault++
			resp.Summary.AbnormalTotal++
		case businessHealthStatusOffline:
			resp.Summary.Offline++
			resp.Summary.AbnormalTotal++
		case businessHealthStatusDegraded:
			resp.Summary.Degraded++
			resp.Summary.AbnormalTotal++
		case businessHealthStatusStale:
			resp.Summary.Stale++
			resp.Summary.AbnormalTotal++
		case businessHealthStatusRecovering:
			resp.Summary.Recovering++
		case businessHealthStatusUnverified:
			resp.Summary.TCPNotApplicable++
		default:
			resp.Summary.Waiting++
		}
	}

	activeBizCount := 0
	for _, f := range forwards {
		if f.Status == 1 {
			activeBizCount++
		}
	}
	for _, r := range routes {
		if strings.EqualFold(strings.TrimSpace(r.DesiredState), "active") {
			activeBizCount++
		}
	}
	staleThreshold := effectiveBusinessHealthStaleThreshold(activeBizCount)
	for _, fwd := range forwards {
		enabled := fwd.Status == 1
		subType := "single"
		groupName := ""
		var entryNodeID, ixNodeID int64
		var entryNodeName, ixNodeName, entryAddr string
		var offlineNodeIDs []int64

		ports := forwardPortsByID[fwd.ID]
		if len(ports) > 0 {
			entryNodeID = ports[0].NodeID
			entryNodeName = nodeNameByID[entryNodeID]
			if entryNodeName == "" {
				entryNodeName = h.resolveDisplayNodeName(entryNodeID)
			}
			if ip := nodeIPByID[entryNodeID]; ip != "" {
				entryAddr = fmt.Sprintf("%s:%d", ip, ports[0].Port)
			} else {
				entryAddr = fmt.Sprintf(":%d", ports[0].Port)
			}
		}

		if fwd.TunnelID > 0 {
			subType = "tunnel"
			if tun, ok := tunnelsByID[fwd.TunnelID]; ok {
				groupName = tun.Name
			}
			chains := getChains(fwd.TunnelID)
			inNodes, _, outNodes := splitChainNodeGroups(chains)
			if entryNodeID == 0 && len(inNodes) > 0 {
				entryNodeID = inNodes[0].NodeID
				entryNodeName = inNodes[0].NodeName
			}
			if len(outNodes) > 0 {
				ixNodeID = outNodes[0].NodeID
				ixNodeName = outNodes[0].NodeName
			}
			if enabled {
				seenOff := map[int64]bool{}
				for _, ch := range chains {
					if h.isNodeCurrentlyOffline(ch.NodeID, nodeStatusCache) && !seenOff[ch.NodeID] {
						seenOff[ch.NodeID] = true
						offlineNodeIDs = append(offlineNodeIDs, ch.NodeID)
					}
				}
			}
		} else {
			if fwd.PageGroupID > 0 {
				groupName = pageGroupNames[fwd.PageGroupID]
			}
			if enabled && entryNodeID > 0 && h.isNodeCurrentlyOffline(entryNodeID, nodeStatusCache) {
				offlineNodeIDs = append(offlineNodeIDs, entryNodeID)
			}
		}

		nodeOffline := len(offlineNodeIDs) > 0
		for _, nid := range offlineNodeIDs {
			offlineAffected[nid]++
		}

		key := fmt.Sprintf("%s:%d", businessHealthTypeForward, fwd.ID)
		stored, exists := healthByKey[key]
		if !exists {
			stored = model.BusinessHealth{
				BusinessType: businessHealthTypeForward,
				BusinessID:   fwd.ID,
				Status:       businessHealthStatusWaiting,
			}
		}
		if !enabled {
			stored.Status = businessHealthStatusPaused
			stored.LatencyMS = 0
			stored.FailureStage = ""
			stored.FailureReason = ""
		}
		eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(stored, enabled, nodeOffline, now, staleThreshold)
		latency := roundLatencyMS(stored.LatencyMS)
		if eff != businessHealthStatusHealthy && eff != businessHealthStatusRecovering {
			latency = 0
		}
		failureReason := localizeProbeError(stored.FailureReason)
		if stored.FailureReason == "" {
			failureReason = ""
		}
		failureStage := stored.FailureStage
		offlineNamesJoined := ""
		if nodeOffline && enabled {
			failureStage = resolveOfflineFailureStage(entryNodeID, ixNodeID, offlineNodeIDs)
			offNames := make([]string, 0, len(offlineNodeIDs))
			for _, nid := range offlineNodeIDs {
				offNames = append(offNames, defaultString(nodeNameByID[nid], h.resolveDisplayNodeName(nid)))
			}
			offlineNamesJoined = strings.Join(offNames, "、")
			if offlineNamesJoined != "" {
				failureReason = fmt.Sprintf("节点 %s 管理通道离线（转发状态待确认）", offlineNamesJoined)
			}
		}
		failureLabel := ""
		if eff == businessHealthStatusTimeout || eff == businessHealthStatusDegraded || eff == businessHealthStatusOffline {
			if offlineNamesJoined == "" {
				offlineNamesJoined = extractOfflineNodeNameFromHealth(stored.DetailsJSON, stored.FailureReason)
			}
			failureLabel = formatBusinessFailureLabelWithNode(failureStage, entryNodeName, ixNodeName, fwd.RemoteAddr, offlineNamesJoined)
		}

		item := businessMonitorItem{
			BusinessType:       businessHealthTypeForward,
			SubType:            subType,
			BusinessID:         fwd.ID,
			Name:               fwd.Name,
			Protocol:           fwd.Protocol,
			Enabled:            enabled,
			Paused:             !enabled,
			LimitPaused:        fwd.LimitPaused == 1,
			GroupName:          groupName,
			EntryNodeID:        entryNodeID,
			EntryNodeName:      entryNodeName,
			EntryAddress:       entryAddr,
			IXNodeID:           ixNodeID,
			IXNodeName:         ixNodeName,
			TargetAddress:      fwd.RemoteAddr,
			Status:             stored.Status,
			EffectiveStatus:    eff,
			Stale:              stale,
			NodeOffline:        nodeOffline,
			EstimatedLatencyMS: latency,
			FailureStage:       failureStage,
			FailureLabel:       failureLabel,
			FailureReason:      failureReason,
			FailureStreak:      stored.FailureStreak,
			SuccessStreak:      stored.SuccessStreak,
			CheckedTime:        stored.CheckedTime,
			LastSuccessTime:    stored.LastSuccessTime,
			RecoveredTime:      stored.RecoveredTime,
		}
		if inc, ok := activeIncidents[key]; ok {
			item.ActiveIncidentStartedTime = inc.StartedTime
			item.ActiveIncidentFailureCount = inc.FailureCount
		}
		if entryNodeID > 0 {
			entryNodeOpts[entryNodeID] = entryNodeName
		}
		if ixNodeID > 0 {
			ixNodeOpts[ixNodeID] = ixNodeName
		}
		if groupName != "" {
			groupSet[groupName] = true
		}
		recordSummary(&item)
		resp.Items = append(resp.Items, item)
	}

	for _, route := range routes {
		enabled := route.DesiredState == "active"
		prof := profileMap[route.PathProfileID]
		entryNodeID := prof.EntryNodeID
		ixNodeID := prof.IXNodeID
		entryNodeName := nodeNameByID[entryNodeID]
		if entryNodeName == "" && entryNodeID > 0 {
			entryNodeName = h.resolveDisplayNodeName(entryNodeID)
		}
		ixNodeName := nodeNameByID[ixNodeID]
		if ixNodeName == "" && ixNodeID > 0 {
			ixNodeName = h.resolveDisplayNodeName(ixNodeID)
		}
		entryAddr := fmt.Sprintf(":%d", route.EntryPort)
		if ip := nodeIPByID[entryNodeID]; ip != "" {
			entryAddr = fmt.Sprintf("%s:%d", ip, route.EntryPort)
		}
		targetAddr := fmt.Sprintf("%s:%d", strings.TrimSpace(route.LandingHost), route.LandingPort)
		groupName := prof.Name

		var offlineNodeIDs []int64
		if enabled {
			if entryNodeID > 0 && h.isNodeCurrentlyOffline(entryNodeID, nodeStatusCache) {
				offlineNodeIDs = append(offlineNodeIDs, entryNodeID)
			}
			if ixNodeID > 0 && ixNodeID != entryNodeID && h.isNodeCurrentlyOffline(ixNodeID, nodeStatusCache) {
				offlineNodeIDs = append(offlineNodeIDs, ixNodeID)
			}
		}
		nodeOffline := len(offlineNodeIDs) > 0
		for _, nid := range offlineNodeIDs {
			offlineAffected[nid]++
		}

		key := fmt.Sprintf("%s:%d", businessHealthTypeIXRoute, route.ID)
		stored, exists := healthByKey[key]
		if !exists {
			stored = model.BusinessHealth{
				BusinessType: businessHealthTypeIXRoute,
				BusinessID:   route.ID,
				Status:       businessHealthStatusWaiting,
			}
		}
		if !enabled {
			stored.Status = businessHealthStatusPaused
			stored.LatencyMS = 0
			stored.FailureStage = ""
			stored.FailureReason = ""
		}
		eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(stored, enabled, nodeOffline, now, staleThreshold)
		latency := roundLatencyMS(stored.LatencyMS)
		if eff != businessHealthStatusHealthy && eff != businessHealthStatusRecovering {
			latency = 0
		}
		failureReason := localizeProbeError(stored.FailureReason)
		if stored.FailureReason == "" {
			failureReason = ""
		}
		failureStage := stored.FailureStage
		offlineNamesJoined := ""
		if nodeOffline && enabled {
			failureStage = resolveOfflineFailureStage(entryNodeID, ixNodeID, offlineNodeIDs)
			offNames := make([]string, 0, len(offlineNodeIDs))
			for _, nid := range offlineNodeIDs {
				offNames = append(offNames, defaultString(nodeNameByID[nid], h.resolveDisplayNodeName(nid)))
			}
			offlineNamesJoined = strings.Join(offNames, "、")
			if offlineNamesJoined != "" {
				failureReason = fmt.Sprintf("节点 %s 管理通道离线（转发状态待确认）", offlineNamesJoined)
			}
		}
		failureLabel := ""
		if eff == businessHealthStatusTimeout || eff == businessHealthStatusDegraded || eff == businessHealthStatusOffline {
			if offlineNamesJoined == "" {
				offlineNamesJoined = extractOfflineNodeNameFromHealth(stored.DetailsJSON, stored.FailureReason)
			}
			failureLabel = formatBusinessFailureLabelWithNode(failureStage, entryNodeName, ixNodeName, targetAddr, offlineNamesJoined)
		}

		item := businessMonitorItem{
			BusinessType:       businessHealthTypeIXRoute,
			SubType:            "multiport",
			BusinessID:         route.ID,
			Name:               route.Name,
			Protocol:           route.ProtocolMode,
			Enabled:            enabled,
			Paused:             !enabled,
			LimitPaused:        route.LimitPaused == 1,
			GroupName:          groupName,
			EntryNodeID:        entryNodeID,
			EntryNodeName:      entryNodeName,
			EntryAddress:       entryAddr,
			IXNodeID:           ixNodeID,
			IXNodeName:         ixNodeName,
			IXPort:             route.IXPublicPort,
			TargetAddress:      targetAddr,
			Status:             stored.Status,
			EffectiveStatus:    eff,
			Stale:              stale,
			NodeOffline:        nodeOffline,
			EstimatedLatencyMS: latency,
			FailureStage:       failureStage,
			FailureLabel:       failureLabel,
			FailureReason:      failureReason,
			FailureStreak:      stored.FailureStreak,
			SuccessStreak:      stored.SuccessStreak,
			CheckedTime:        stored.CheckedTime,
			LastSuccessTime:    stored.LastSuccessTime,
			RecoveredTime:      stored.RecoveredTime,
		}
		if inc, ok := activeIncidents[key]; ok {
			item.ActiveIncidentStartedTime = inc.StartedTime
			item.ActiveIncidentFailureCount = inc.FailureCount
		}
		if entryNodeID > 0 {
			entryNodeOpts[entryNodeID] = entryNodeName
		}
		if ixNodeID > 0 {
			ixNodeOpts[ixNodeID] = ixNodeName
		}
		if groupName != "" {
			groupSet[groupName] = true
		}
		recordSummary(&item)
		resp.Items = append(resp.Items, item)
	}

	// Abnormal-first deterministic sort!
	sort.Slice(resp.Items, func(i, j int) bool {
		ri := effectiveStatusSortRank(resp.Items[i].EffectiveStatus)
		rj := effectiveStatusSortRank(resp.Items[j].EffectiveStatus)
		if ri != rj {
			return ri < rj
		}
		if resp.Items[i].SubType != resp.Items[j].SubType {
			return resp.Items[i].SubType < resp.Items[j].SubType
		}
		return resp.Items[i].BusinessID < resp.Items[j].BusinessID
	})

	for nid, cnt := range offlineAffected {
		resp.OfflineNodes = append(resp.OfflineNodes, businessMonitorOfflineNode{
			NodeID:        nid,
			NodeName:      defaultString(nodeNameByID[nid], h.resolveDisplayNodeName(nid)),
			AffectedCount: cnt,
		})
	}
	sort.Slice(resp.OfflineNodes, func(i, j int) bool {
		return resp.OfflineNodes[i].NodeID < resp.OfflineNodes[j].NodeID
	})

	for nid, name := range entryNodeOpts {
		resp.Filters.EntryNodes = append(resp.Filters.EntryNodes, businessMonitorFilterOption{ID: nid, Name: name})
	}
	sort.Slice(resp.Filters.EntryNodes, func(i, j int) bool { return resp.Filters.EntryNodes[i].ID < resp.Filters.EntryNodes[j].ID })
	for nid, name := range ixNodeOpts {
		resp.Filters.IXNodes = append(resp.Filters.IXNodes, businessMonitorFilterOption{ID: nid, Name: name})
	}
	sort.Slice(resp.Filters.IXNodes, func(i, j int) bool { return resp.Filters.IXNodes[i].ID < resp.Filters.IXNodes[j].ID })
	for g := range groupSet {
		resp.Filters.Groups = append(resp.Filters.Groups, g)
	}
	sort.Strings(resp.Filters.Groups)
	if activeST := h.activeSpeedtestNodeIDs(); len(activeST) > 0 {
		sort.Slice(activeST, func(i, j int) bool { return activeST[i] < activeST[j] })
		resp.Summary.ActiveSpeedtestNodeIDs = activeST
		resp.Summary.SpeedtestNotice = speedtestNoticeText
	}

	return resp, nil
}

func (h *Handler) businessMonitorOverview(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !requireIXPortAdmin(w, r) {
		return
	}
	overview, err := h.buildBusinessMonitorOverview(time.Now().UnixMilli())
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	response.WriteJSON(w, response.OK(overview))
}

func (h *Handler) businessMonitorIncidents(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodGet || !requireIXPortAdmin(w, r) {
		return
	}
	q := r.URL.Query()
	statusFilter := strings.TrimSpace(q.Get("status"))
	subTypeFilter := strings.TrimSpace(q.Get("subType"))
	search := strings.TrimSpace(q.Get("search"))
	limit := 200
	if rawLimit := strings.TrimSpace(q.Get("limit")); rawLimit != "" {
		if n, err := strconv.Atoi(rawLimit); err == nil && n > 0 {
			limit = n
		}
	}
	items, err := h.repo.ListBusinessFaultIncidents(statusFilter, subTypeFilter, search, limit)
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	now := time.Now().UnixMilli()
	for i := range items {
		if items[i].Status == repo.BusinessFaultIncidentActive && items[i].StartedTime > 0 {
			if dur := now - items[i].StartedTime; dur > 0 {
				items[i].DurationMS = dur
			}
		}
	}
	_ = json.Marshal // keep encoding/json ready if needed
	response.WriteJSON(w, response.OK(items))
}

func extractOfflineNodeNameFromHealth(detailsJSON, reason string) string {
	if strings.TrimSpace(detailsJSON) != "" {
		var details map[string]interface{}
		if err := json.Unmarshal([]byte(detailsJSON), &details); err == nil {
			if name := strings.TrimSpace(asString(details["nodeName"])); name != "" {
				return name
			}
		}
	}
	// Fallback: parse "节点 <name> Agent 已离线" or "节点 <name> 管理通道离线"
	r := strings.TrimSpace(reason)
	if strings.HasPrefix(r, "节点 ") {
		rest := strings.TrimPrefix(r, "节点 ")
		for _, sep := range []string{" Agent 已离线", " 管理通道离线", " 入口监听服务未运行"} {
			if idx := strings.Index(rest, sep); idx > 0 {
				return strings.TrimSpace(rest[:idx])
			}
		}
	}
	return ""
}
