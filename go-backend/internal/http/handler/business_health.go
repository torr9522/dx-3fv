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
	businessHealthStatusWaiting    = "waiting"
	businessHealthStatusStale      = "stale"
	businessHealthStatusOffline    = "offline"
	businessHealthStatusPaused     = "paused"
)

var (
	businessHealthInterval       = 60 * time.Second
	businessHealthStartupDelay   = 5 * time.Second
	businessHealthTimeout        = 10 * time.Second
	businessHealthStaleThreshold = 180 * time.Second
	businessHealthWorkerLimit        = 8
	businessHealthPerNodeLimit       = 6
	businessHealthActionYieldWorkers = 2
	businessHealthActionYieldMax     = 1500 * time.Millisecond
	businessHealthActionYieldStep    = 50 * time.Millisecond
	businessHealthBatchFloor         = 48
	businessHealthBatchCap           = 120
	businessHealthAsyncQueueCap      = 64
	businessHealthReconnectMaxWait   = 120 * time.Second
	businessHealthEpoch              atomic.Int64
)

type businessHealthRoundScopeKey struct{}

type sharedHopCall struct {
	done chan struct{}
	data map[string]interface{}
	err  error
}

type businessHealthAsyncReq struct {
	businessType string
	businessID   int64
}

type businessHealthRoundScope struct {
	mu          sync.Mutex
	calls       map[string]*sharedHopCall
	svcCache    map[string]error
	nodeSem     map[int64]chan struct{}
	sharedSemFn func(int64) chan struct{}
	perNode     int
}

func newBusinessHealthRoundScope(perNodeLimit int) *businessHealthRoundScope {
	return newBusinessHealthRoundScopeWithShared(perNodeLimit, nil)
}

func newBusinessHealthRoundScopeWithShared(perNodeLimit int, sharedSemFn func(int64) chan struct{}) *businessHealthRoundScope {
	if perNodeLimit < 1 {
		perNodeLimit = 4
	}
	return &businessHealthRoundScope{
		calls:       make(map[string]*sharedHopCall),
		svcCache:    make(map[string]error),
		nodeSem:     make(map[int64]chan struct{}),
		sharedSemFn: sharedSemFn,
		perNode:     perNodeLimit,
	}
}

func withBusinessHealthRoundScope(ctx context.Context, scope *businessHealthRoundScope) context.Context {
	if ctx == nil {
		ctx = context.Background()
	}
	return context.WithValue(ctx, businessHealthRoundScopeKey{}, scope)
}

func businessHealthRoundScopeFromContext(ctx context.Context) *businessHealthRoundScope {
	if ctx == nil {
		return nil
	}
	scope, _ := ctx.Value(businessHealthRoundScopeKey{}).(*businessHealthRoundScope)
	return scope
}

func (s *businessHealthRoundScope) nodeSemaphore(nodeID int64) chan struct{} {
	if s.sharedSemFn != nil {
		return s.sharedSemFn(nodeID)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	sem, ok := s.nodeSem[nodeID]
	if !ok {
		sem = make(chan struct{}, s.perNode)
		s.nodeSem[nodeID] = sem
	}
	return sem
}

func (h *Handler) sharedBusinessHealthNodeSemaphore(nodeID int64) chan struct{} {
	limit := businessHealthPerNodeLimit
	if limit < 1 {
		limit = 4
	}
	h.businessHealthNodeSemMu.Lock()
	defer h.businessHealthNodeSemMu.Unlock()
	if h.businessHealthNodeSems == nil {
		h.businessHealthNodeSems = make(map[int64]chan struct{})
	}
	sem, ok := h.businessHealthNodeSems[nodeID]
	if !ok || cap(sem) != limit {
		sem = make(chan struct{}, limit)
		h.businessHealthNodeSems[nodeID] = sem
	}
	return sem
}

// beginConfigAction marks an in-flight user configuration mutation so background
// auto-probes briefly yield priority without starving monitoring.
func (h *Handler) beginConfigAction() func() {
	if h == nil {
		return func() {}
	}
	h.activeConfigActions.Add(1)
	var doneOnce sync.Once
	return func() {
		doneOnce.Do(func() {
			h.activeConfigActions.Add(-1)
		})
	}
}

func (h *Handler) waitForConfigActionYield(ctx context.Context) {
	if h == nil || h.activeConfigActions.Load() <= 0 {
		return
	}
	maxWait := businessHealthActionYieldMax
	if maxWait <= 0 {
		return
	}
	step := businessHealthActionYieldStep
	if step <= 0 {
		step = 50 * time.Millisecond
	}
	deadline := time.Now().Add(maxWait)
	for h.activeConfigActions.Load() > 0 && time.Now().Before(deadline) {
		t := time.NewTimer(step)
		select {
		case <-ctx.Done():
			t.Stop()
			return
		case <-t.C:
		}
	}
}

func businessHealthDynamicBatchLimit(total int) int {
	if total <= 0 {
		return 0
	}
	floor := businessHealthBatchFloor
	if floor < 1 {
		floor = 48
	}
	if total <= floor {
		return total
	}
	capLimit := businessHealthBatchCap
	if capLimit < floor {
		capLimit = floor
	}
	// Sweep at least half of large fleets per 60s round up to capLimit so every
	// healthy line rotates fairly without overwhelming low-resource IX hosts.
	limit := (total + 1) / 2
	if limit < floor {
		limit = floor
	}
	if limit > capLimit {
		limit = capLimit
	}
	if limit > total {
		limit = total
	}
	return limit
}

func rotateBusinessHealthTargets(targets []businessHealthTarget, cursor *int, limit int) []businessHealthTarget {
	if len(targets) == 0 || limit <= 0 {
		return nil
	}
	if limit >= len(targets) {
		*cursor = 0
		return append([]businessHealthTarget(nil), targets...)
	}
	start := *cursor % len(targets)
	if start < 0 {
		start = 0
	}
	selected := make([]businessHealthTarget, 0, limit)
	for i := 0; i < limit; i++ {
		selected = append(selected, targets[(start+i)%len(targets)])
	}
	*cursor = (start + limit) % len(targets)
	return selected
}

func cloneStringMap(in map[string]interface{}) map[string]interface{} {
	if in == nil {
		return nil
	}
	out := make(map[string]interface{}, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func (s *businessHealthRoundScope) doTCPPing(ctx context.Context, nodeID int64, ipv4 string, port int, fn func() (map[string]interface{}, error)) (map[string]interface{}, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	key := fmt.Sprintf("%d|%s|%d", nodeID, ipv4, port)
	s.mu.Lock()
	if existing, ok := s.calls[key]; ok {
		s.mu.Unlock()
		select {
		case <-existing.done:
			return cloneStringMap(existing.data), existing.err
		case <-ctx.Done():
			return nil, ctx.Err()
		}
	}
	call := &sharedHopCall{done: make(chan struct{})}
	s.calls[key] = call
	s.mu.Unlock()

	sem := s.nodeSemaphore(nodeID)
	select {
	case sem <- struct{}{}:
	case <-ctx.Done():
		s.mu.Lock()
		if s.calls[key] == call {
			delete(s.calls, key)
		}
		s.mu.Unlock()
		call.err = ctx.Err()
		close(call.done)
		return nil, ctx.Err()
	}
	data, err := fn()
	<-sem

	call.data = cloneStringMap(data)
	call.err = err
	close(call.done)
	return cloneStringMap(data), err
}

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
	SubType         string      `json:"subType,omitempty"`
	EffectiveStatus string      `json:"effectiveStatus"`
	Stale           bool        `json:"stale"`
	NodeOffline     bool        `json:"nodeOffline"`
	Details         interface{} `json:"details"`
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

func isTransientProbeInfraError(reason string) bool {
	msg := strings.ToLower(strings.TrimSpace(reason))
	if msg == "" {
		return false
	}
	if strings.Contains(msg, "tcp探测任务过多") ||
		strings.Contains(msg, "探测任务过多") ||
		strings.Contains(msg, "只读命令并发过多") ||
		strings.Contains(msg, "并发过多") ||
		strings.Contains(msg, "只有已生效的多端口业务可以诊断") ||
		strings.Contains(msg, "context canceled") {
		return true
	}
	return false
}

func transientSkipObservation(reason string, details interface{}) businessProbeObservation {
	return businessProbeObservation{
		result:        "transient_skip",
		details:       details,
		failureStage:  "monitor_busy",
		failureReason: strings.TrimSpace(reason),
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
		if previous != nil && (previous.Status == businessHealthStatusDegraded || previous.Status == businessHealthStatusTimeout || previous.Status == businessHealthStatusRecovering) {
			prevFailures := previous.FailureStreak
			if prevFailures < 1 {
				prevFailures = 1
			}
			item.FailureStreak = prevFailures + 1
		} else {
			item.FailureStreak = 1
		}
		if item.FailureStreak >= 2 {
			item.Status = businessHealthStatusTimeout
			item.RecoveredTime = 0
		} else {
			item.Status = businessHealthStatusDegraded
		}
	}
	return item, nil
}

func (h *Handler) ensureBusinessHealthAsyncQueue() chan businessHealthAsyncReq {
	h.jobsMu.Lock()
	defer h.jobsMu.Unlock()
	if h.businessHealthAsyncCh == nil {
		h.businessHealthAsyncCh = make(chan businessHealthAsyncReq, businessHealthAsyncQueueCap)
	}
	return h.businessHealthAsyncCh
}

func (h *Handler) runBusinessHealthAsyncWorker(ctx context.Context, ch <-chan businessHealthAsyncReq) {
	defer h.jobsWG.Done()
	for {
		select {
		case <-ctx.Done():
			return
		case req := <-ch:
			h.waitForConfigActionYield(ctx)
			var target businessHealthTarget
			switch req.businessType {
			case businessHealthTypeForward:
				fwd, err := h.repo.GetForwardRecord(req.businessID)
				if err != nil || fwd == nil || fwd.Status != 1 {
					continue
				}
				target = businessHealthTarget{businessType: businessHealthTypeForward, businessID: req.businessID, forward: fwd}
			case businessHealthTypeIXRoute:
				route, err := h.repo.GetIXRoute(req.businessID)
				if err != nil || route == nil || route.DesiredState != "active" {
					continue
				}
				target = businessHealthTarget{businessType: businessHealthTypeIXRoute, businessID: req.businessID, ixRoute: route}
			default:
				continue
			}
			scope := newBusinessHealthRoundScopeWithShared(businessHealthPerNodeLimit, h.sharedBusinessHealthNodeSemaphore)
			h.checkBusinessHealthTarget(withBusinessHealthRoundScope(ctx, scope), target)
		}
	}
}

func (h *Handler) runBusinessHealthLoop(ctx context.Context) {
	defer h.jobsWG.Done()
	asyncCh := h.ensureBusinessHealthAsyncQueue()
	for w := 0; w < 2; w++ {
		h.jobsWG.Add(1)
		go h.runBusinessHealthAsyncWorker(ctx, asyncCh)
	}
	interval := businessHealthInterval
	if interval <= 0 {
		interval = 60 * time.Second
	}
	startupDelay := businessHealthStartupDelay
	if startupDelay > 0 {
		timer := time.NewTimer(startupDelay)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
			h.runBusinessHealthRound(ctx)
		}
	} else {
		h.runBusinessHealthRound(ctx)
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
	if !h.businessHealthRunning.CompareAndSwap(0, 1) {
		return
	}
	defer h.businessHealthRunning.Store(0)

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
	// Prioritize healthy/unprobed targets ahead of known degraded/timeout targets
	// so a simultaneous blackhole timeout storm cannot starve healthy lines into stale.
	statusByKey := make(map[string]string)
	if existing, listErr := h.repo.ListBusinessHealth(); listErr == nil {
		for _, item := range existing {
			statusByKey[item.BusinessType+":"+fmt.Sprint(item.BusinessID)] = strings.ToLower(strings.TrimSpace(item.Status))
		}
	}
	fastTargets := make([]businessHealthTarget, 0, len(targets))
	slowTargets := make([]businessHealthTarget, 0)
	for _, target := range targets {
		st := statusByKey[target.businessType+":"+fmt.Sprint(target.businessID)]
		if st == businessHealthStatusTimeout || st == businessHealthStatusDegraded {
			slowTargets = append(slowTargets, target)
		} else {
			fastTargets = append(fastTargets, target)
		}
	}
	targets = append(fastTargets, slowTargets...)
	batchLimit := businessHealthDynamicBatchLimit(len(targets))
	h.businessHealthCursorMu.Lock()
	targets = rotateBusinessHealthTargets(targets, &h.businessHealthCursor, batchLimit)
	h.businessHealthCursorMu.Unlock()
	workers := businessHealthWorkerLimit
	if h.activeConfigActions.Load() > 0 && businessHealthActionYieldWorkers > 0 && workers > businessHealthActionYieldWorkers {
		workers = businessHealthActionYieldWorkers
	}
	if workers < 1 {
		workers = 1
	}
	if workers > len(targets) {
		workers = len(targets)
	}
	roundCtx := withBusinessHealthRoundScope(ctx, newBusinessHealthRoundScopeWithShared(businessHealthPerNodeLimit, h.sharedBusinessHealthNodeSemaphore))
	jobs := make(chan businessHealthTarget)
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for target := range jobs {
				h.waitForConfigActionYield(roundCtx)
				h.checkBusinessHealthTarget(roundCtx, target)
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
	h.maybePruneClosedBusinessFaultIncidents(time.Now().UnixMilli())
}

func (h *Handler) bumpConfigVersionKey(key string) int64 {
	if h == nil || key == "" {
		return 0
	}
	v, _ := h.businessConfigVersions.LoadOrStore(key, &atomic.Int64{})
	return v.(*atomic.Int64).Add(1)
}

func (h *Handler) readConfigVersionKey(key string) int64 {
	if h == nil || key == "" {
		return 0
	}
	v, ok := h.businessConfigVersions.Load(key)
	if !ok {
		return 0
	}
	return v.(*atomic.Int64).Load()
}

func (h *Handler) bumpBusinessConfigVersion(businessType string, businessID int64) int64 {
	if businessID <= 0 {
		return 0
	}
	return h.bumpConfigVersionKey(fmt.Sprintf("%s:%d", businessType, businessID))
}

func (h *Handler) bumpTunnelConfigVersion(tunnelID int64) int64 {
	if tunnelID <= 0 {
		return 0
	}
	return h.bumpConfigVersionKey(fmt.Sprintf("tunnel:%d", tunnelID))
}

func (h *Handler) businessTargetSignature(target businessHealthTarget) (string, bool) {
	if h == nil || h.repo == nil {
		return "", false
	}
	switch target.businessType {
	case businessHealthTypeForward:
		fwd, err := h.repo.GetForwardRecord(target.businessID)
		if err != nil || fwd == nil || fwd.Status != 1 {
			return "", false
		}
		ports, _ := h.listForwardPorts(fwd.ID)
		portParts := make([]string, 0, len(ports))
		for _, p := range ports {
			portParts = append(portParts, fmt.Sprintf("%d:%d", p.NodeID, p.Port))
		}
		bizVer := h.readConfigVersionKey(fmt.Sprintf("%s:%d", businessHealthTypeForward, fwd.ID))
		tunVer := int64(0)
		if fwd.TunnelID > 0 {
			tunVer = h.readConfigVersionKey(fmt.Sprintf("tunnel:%d", fwd.TunnelID))
		}
		return fmt.Sprintf("f:%d:%d:%s:%s:%s:v%d:tv%d",
			fwd.ID, fwd.TunnelID, strings.TrimSpace(fwd.Protocol), strings.TrimSpace(fwd.RemoteAddr),
			strings.Join(portParts, ","), bizVer, tunVer), true
	case businessHealthTypeIXRoute:
		route, err := h.repo.GetIXRoute(target.businessID)
		if err != nil || route == nil || route.DesiredState != "active" {
			return "", false
		}
		bizVer := h.readConfigVersionKey(fmt.Sprintf("%s:%d", businessHealthTypeIXRoute, route.ID))
		return fmt.Sprintf("ix:%d:%d:%d:%d:%s:%d:%s:v%d:u%d",
			route.ID, route.PathProfileID, route.EntryPort, route.IXPublicPort,
			strings.TrimSpace(route.LandingHost), route.LandingPort, strings.TrimSpace(route.ProtocolMode),
			bizVer, route.UpdatedTime), true
	default:
		return "", false
	}
}

func (h *Handler) checkBusinessHealthTarget(parent context.Context, target businessHealthTarget) {
	inFlightKey := fmt.Sprintf("%s:%d", target.businessType, target.businessID)
	if _, loaded := h.businessHealthInFlight.LoadOrStore(inFlightKey, struct{}{}); loaded {
		return
	}
	defer h.businessHealthInFlight.Delete(inFlightKey)

	sigBefore, activeBefore := h.businessTargetSignature(target)
	if !activeBefore {
		return
	}
	if h.businessTargetHasActiveSpeedtest(target) {
		log.Printf("business health transient skip type=%s id=%d reason=speedtest_active", target.businessType, target.businessID)
		return
	}
	previous, err := h.repo.GetBusinessHealth(target.businessType, target.businessID)
	if err != nil {
		log.Printf("business health lookup failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
		return
	}
	timeout := businessHealthTimeout
	if timeout <= 0 {
		timeout = 10 * time.Second
	}
	probeGen := nextBusinessHealthGeneration()
	ctx, cancel := context.WithTimeout(parent, timeout)
	defer cancel()
	observation := h.probeBusinessHealth(ctx, target)

	// Path-version & lifecycle guard: if the business (or its shared tunnel) was edited,
	// A->B->A switched, paused, or deleted while the probe was in flight, discard cleanly.
	sigAfter, activeAfter := h.businessTargetSignature(target)
	if !activeAfter || sigAfter != sigBefore {
		return
	}

	if observation.result == "transient_skip" {
		log.Printf("business health transient skip type=%s id=%d reason=%s", target.businessType, target.businessID, observation.failureReason)
		return
	}
	now := time.Now().UnixMilli()
	snapshot, err := buildBusinessHealthSnapshot(previous, target, observation, probeGen, now)
	if err != nil {
		log.Printf("business health encode failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
		return
	}
	if updated, err := h.repo.SaveBusinessHealthIfNewer(snapshot); err != nil {
		log.Printf("business health save failed type=%s id=%d err=%v", target.businessType, target.businessID, err)
	} else if updated {
		h.syncBusinessFaultIncident(previous, snapshot, target, now)
	}
}

func (h *Handler) syncBusinessFaultIncident(previous, current *model.BusinessHealth, target businessHealthTarget, now int64) {
	if h == nil || h.repo == nil || current == nil {
		return
	}
	switch current.Status {
	case businessHealthStatusTimeout:
		subType, name, entryID, entryName, ixID, ixName, targetSummary := h.resolveBusinessIncidentMetadata(target)
		reason := localizeProbeError(current.FailureReason)
		offNodeName := extractOfflineNodeNameFromHealth(current.DetailsJSON, current.FailureReason)
		label := formatBusinessFailureLabelWithNode(current.FailureStage, entryName, ixName, targetSummary, offNodeName)
		_, _ = h.repo.UpsertActiveBusinessFaultIncident(&model.BusinessFaultIncident{
			BusinessType:  target.businessType,
			SubType:       subType,
			BusinessID:    target.businessID,
			BusinessName:  name,
			EntryNodeID:   entryID,
			EntryNodeName: entryName,
			IXNodeID:      ixID,
			IXNodeName:    ixName,
			TargetSummary: targetSummary,
			Status:        "active",
			FailureStage:  current.FailureStage,
			FailureLabel:  label,
			FailureReason: reason,
			StartedTime:   now,
			LastSeenTime:  now,
			FailureCount:  1,
			CreatedTime:   now,
			UpdatedTime:   now,
		})
	case businessHealthStatusHealthy:
		_, _ = h.repo.ResolveActiveBusinessFaultIncident(target.businessType, target.businessID, "recovered", "recovered", now)
	}
}

// onBusinessLifecycleChange synchronizes auto-probe state and closes active
// fault incidents cleanly on pause/limit_paused/delete/path_changed (never
// faking recovery).
func (h *Handler) onBusinessLifecycleChange(businessType string, businessID int64, event string) {
	if h == nil || h.repo == nil || businessID <= 0 {
		return
	}
	h.bumpBusinessConfigVersion(businessType, businessID)
	now := time.Now().UnixMilli()
	switch event {
	case "paused", "limit_paused", "deleted":
		_ = h.repo.DeleteBusinessHealth(businessType, businessID)
		_, _ = h.repo.ResolveActiveBusinessFaultIncident(businessType, businessID, "closed", event, now)
	case "path_changed":
		_ = h.repo.DeleteBusinessHealth(businessType, businessID)
		_, _ = h.repo.ResolveActiveBusinessFaultIncident(businessType, businessID, "closed", "path_changed", now)
		h.triggerBusinessHealthCheckAsync(businessType, businessID)
	case "created", "resumed":
		h.triggerBusinessHealthCheckAsync(businessType, businessID)
	}
}

func (h *Handler) triggerBusinessHealthCheckAsync(businessType string, businessID int64) {
	if h == nil || h.repo == nil || businessID <= 0 {
		return
	}
	h.jobsMu.Lock()
	started := h.jobsStarted
	parentCtx := h.jobsCtx
	ch := h.businessHealthAsyncCh
	h.jobsMu.Unlock()
	if !started || parentCtx == nil || parentCtx.Err() != nil || ch == nil {
		return
	}
	select {
	case ch <- businessHealthAsyncReq{businessType: businessType, businessID: businessID}:
	default:
		// Bounded queue full; next scheduled 60s rotation will pick up this business safely.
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
		if err := h.verifyForwardEntryListener(ctx, target.forward); err != nil {
			return failedBusinessObservation("runtime", err, map[string]interface{}{
				"forwardName": target.forward.Name,
				"error":       err.Error(),
			})
		}
		payload, err := h.diagnoseForwardRuntimeForAutomaticHealth(ctx, target.forward)
		if err != nil {
			return failedBusinessObservation("runtime", err, nil)
		}
		return observationFromForwardDiagnosis(payload)
	}
	if target.ixRoute != nil {
		if !ixRouteSupportsTCP(target.ixRoute.ProtocolMode) {
			return tcpNotApplicableObservation(map[string]interface{}{
				"routeId":      target.ixRoute.ID,
				"protocolMode": target.ixRoute.ProtocolMode,
			})
		}
		result, err := h.executeIXRouteDiagnosisWithContext(ctx, target.businessID, ixDiagnosisAuto)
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
	for _, item := range workItems {
		if isUDPBasedProtocol(item.protocol) {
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
	return map[string]interface{}{
		"forwardName": forwardName,
		"timestamp":   time.Now().UnixMilli(),
		"results":     results,
	}, nil
}

func (h *Handler) resolveDisplayNodeName(nodeID int64) string {
	if h != nil && h.repo != nil && nodeID > 0 {
		if node, err := h.getNodeRecord(nodeID); err == nil && node != nil && strings.TrimSpace(node.Name) != "" {
			return strings.TrimSpace(node.Name)
		}
	}
	return fmt.Sprintf("节点#%d", nodeID)
}

func (h *Handler) checkNodeServicesRegistered(ctx context.Context, nodeID int64, serviceNames []string) error {
	if h == nil || h.wsServer == nil || nodeID <= 0 || len(serviceNames) == 0 {
		return nil
	}
	if !h.wsServer.IsNodeOnline(nodeID) {
		return fmt.Errorf("节点 %s Agent 已离线", h.resolveDisplayNodeName(nodeID))
	}
	timeout := 3 * time.Second
	if ctx != nil {
		if deadline, ok := ctx.Deadline(); ok {
			if rem := time.Until(deadline); rem > 0 && rem < timeout {
				timeout = rem
			}
		}
	}
	if scope := businessHealthRoundScopeFromContext(ctx); scope != nil {
		sem := scope.nodeSemaphore(nodeID)
		select {
		case sem <- struct{}{}:
			defer func() { <-sem }()
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	res, err := h.sendNodeCommandWithTimeout(nodeID, "CheckService", map[string]interface{}{
		"names": serviceNames,
	}, timeout, false, false)
	if err != nil {
		// Backward compatibility: older agents or test mocks without CheckService
		// handler should not false-fail healthy real-hop TCP probes.
		msg := strings.ToLower(strings.TrimSpace(err.Error()))
		if strings.Contains(msg, "未知命令") || strings.Contains(msg, "unknown command") {
			return nil
		}
		if strings.Contains(msg, "不在线") || strings.Contains(msg, "offline") {
			return fmt.Errorf("节点 %s Agent 已离线", h.resolveDisplayNodeName(nodeID))
		}
		return nil
	}
	if res.Data == nil {
		return nil
	}
	rawStatuses, ok := res.Data["statuses"].(map[string]interface{})
	if !ok || len(rawStatuses) == 0 {
		return nil
	}
	for _, name := range serviceNames {
		if present, exists := rawStatuses[name]; exists {
			if okBool, isBool := present.(bool); isBool && !okBool {
				return fmt.Errorf("节点 %s 入口监听服务未运行", h.resolveDisplayNodeName(nodeID))
			}
		}
	}
	return nil
}

func (h *Handler) verifyForwardEntryListener(ctx context.Context, forward *model.ForwardRecord) error {
	if h == nil || forward == nil {
		return nil
	}
	if forward.TunnelID > 0 {
		if nftMode, _, err := h.tunnelUsesNftables(forward.TunnelID); err == nil && nftMode {
			return nil
		}
	}
	ports, err := h.listForwardPorts(forward.ID)
	if err != nil || len(ports) == 0 {
		return errors.New("转发入口端口不存在")
	}
	bases, err := h.forwardServiceBaseCandidates(forward)
	if err != nil || len(bases) == 0 {
		return nil
	}
	primaryBase := bases[0]
	var tcpServiceName string
	for _, proto := range forwardRuntimeProtocols(forward.Protocol) {
		if proto == "tcp" {
			tcpServiceName = primaryBase + "_tcp"
			break
		}
	}
	if tcpServiceName == "" {
		return nil
	}
	for _, port := range ports {
		if err := h.checkNodeServicesRegistered(ctx, port.NodeID, []string{tcpServiceName}); err != nil {
			return err
		}
	}
	return nil
}

func (h *Handler) verifyIXRouteEntryListener(ctx context.Context, routeID, entryNodeID int64, entryNodeName string) error {
	if h == nil || h.repo == nil || routeID <= 0 || entryNodeID <= 0 {
		return nil
	}
	runtimes, err := h.repo.ListIXRouteRuntimes(routeID)
	if err != nil {
		return nil
	}
	names := make([]string, 0, 1)
	for _, rt := range runtimes {
		if rt.NodeID == entryNodeID && strings.EqualFold(rt.Protocol, "tcp") && strings.TrimSpace(rt.ServiceName) != "" {
			names = append(names, strings.TrimSpace(rt.ServiceName))
		}
	}
	if len(names) == 0 {
		return nil
	}
	return h.checkNodeServicesRegistered(ctx, entryNodeID, names)
}

func failedBusinessObservation(stage string, err error, details interface{}) businessProbeObservation {
	reason := "检测失败"
	if err != nil && strings.TrimSpace(err.Error()) != "" {
		reason = err.Error()
	}
	if isTransientProbeInfraError(reason) {
		return transientSkipObservation(reason, details)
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
		msg := strings.TrimSpace(fmt.Sprint(item["message"]))
		if isTransientProbeInfraError(msg) {
			return transientSkipObservation(msg, payload)
		}
		observation.result = "fail"
		observation.failureStage = forwardFailureStage(item)
		observation.failureReason = msg
		if observation.failureReason == "" || observation.failureReason == "<nil>" {
			observation.failureReason = "链路探测失败"
		}
		return observation
	}
	// Sum real network hops (averaging multiple parallel targets on the same hop stage).
	// Never average across sequential hops and never include loopback latency.
	if verified > 0 {
		stageSum := map[string]float64{}
		stageCount := map[string]int{}
		for _, item := range results {
			protocol := strings.ToLower(strings.TrimSpace(fmt.Sprint(item["protocol"])))
			if protocol != "" && protocol != "<nil>" && protocol != "tcp" {
				continue
			}
			status := strings.ToUpper(strings.TrimSpace(fmt.Sprint(item["status"])))
			if !(asBool(item["success"], false) || status == "PASS") {
				continue
			}
			stageKey := fmt.Sprintf("%d:%d->%d:%d",
				asInt64(item["fromChainType"], 0), asInt64(item["fromInx"], 0),
				asInt64(item["toChainType"], 0), asInt64(item["toInx"], 0),
			)
			stageSum[stageKey] += numberFromCommand(item, "averageTime")
			stageCount[stageKey]++
		}
		estimated := 0.0
		for k, sum := range stageSum {
			if c := stageCount[k]; c > 0 {
				estimated += sum / float64(c)
			}
		}
		if estimated > 0 {
			observation.latencyMS = estimated
		} else {
			observation.latencyMS = latencyTotal
		}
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
			if isTransientProbeInfraError(leg.Error) {
				return transientSkipObservation(leg.Error, result)
			}
			observation.result = "fail"
			observation.failureStage = leg.Leg
			observation.failureReason = leg.Error
			return observation
		}
	}
	// Estimated chain latency is the SUM of real network hops (gz_to_ix + ix_to_landing).
	if verified > 0 {
		observation.latencyMS = latencyTotal
	}
	if verified == 0 || unverified > 0 {
		observation.result = "unverified"
		observation.failureReason = "TCP 全链路未返回可验证结果"
	}
	return observation
}

func effectiveBusinessHealthStaleThreshold(totalActive int) time.Duration {
	threshold := businessHealthStaleThreshold
	if threshold <= 0 {
		threshold = 180 * time.Second
	}
	if totalActive <= 0 {
		return threshold
	}
	batch := businessHealthDynamicBatchLimit(totalActive)
	if batch <= 0 || totalActive <= batch {
		return threshold
	}
	rounds := (totalActive + batch - 1) / batch
	interval := businessHealthInterval
	if interval <= 0 {
		interval = 60 * time.Second
	}
	// Allow full fair rotation plus two grace rounds before marking stale,
	// so 500-business rotation never false-stales while skipped/stuck targets still flip stale.
	rotThreshold := time.Duration(rounds+2) * interval
	if rotThreshold > threshold {
		return rotThreshold
	}
	return threshold
}

func isBusinessHealthStaleWithThreshold(status string, checkedTime, now int64, threshold time.Duration) bool {
	if checkedTime <= 0 {
		return false
	}
	switch strings.ToLower(strings.TrimSpace(status)) {
	case businessHealthStatusHealthy, businessHealthStatusDegraded, businessHealthStatusRecovering, businessHealthStatusPartial:
		if threshold <= 0 {
			threshold = effectiveBusinessHealthStaleThreshold(0)
		}
		return now-checkedTime > threshold.Milliseconds()
	default:
		return false
	}
}

func isBusinessHealthStale(status string, checkedTime, now int64) bool {
	return isBusinessHealthStaleWithThreshold(status, checkedTime, now, effectiveBusinessHealthStaleThreshold(0))
}

func computeEffectiveBusinessHealthStatusWithThreshold(item model.BusinessHealth, enabled bool, nodeOffline bool, now int64, threshold time.Duration) (string, bool) {
	if !enabled {
		return businessHealthStatusPaused, false
	}
	if nodeOffline {
		return businessHealthStatusOffline, false
	}
	status := strings.ToLower(strings.TrimSpace(item.Status))
	if status == "" || status == businessHealthStatusWaiting {
		return businessHealthStatusWaiting, false
	}
	if isBusinessHealthStaleWithThreshold(status, item.CheckedTime, now, threshold) {
		return businessHealthStatusStale, true
	}
	return status, false
}

func computeEffectiveBusinessHealthStatus(item model.BusinessHealth, enabled bool, nodeOffline bool, now int64) (string, bool) {
	return computeEffectiveBusinessHealthStatusWithThreshold(item, enabled, nodeOffline, now, effectiveBusinessHealthStaleThreshold(0))
}

func (h *Handler) isNodeCurrentlyOffline(nodeID int64, nodeStatusCache map[int64]int) bool {
	if nodeID <= 0 {
		return false
	}
	if h != nil && h.wsServer != nil && h.wsServer.IsNodeOnline(nodeID) {
		return false
	}
	if st, ok := nodeStatusCache[nodeID]; ok {
		return st != 1
	}
	if h != nil && h.repo != nil {
		if node, err := h.repo.GetNodeByID(nodeID); err == nil && node != nil {
			nodeStatusCache[nodeID] = node.Status
			return node.Status != 1
		}
	}
	return false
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
	storedByKey := make(map[string]model.BusinessHealth, len(items))
	for _, item := range items {
		storedByKey[fmt.Sprintf("%s:%d", item.BusinessType, item.BusinessID)] = item
	}
	forwards, err := h.repo.ListEnabledForwardsForHealth()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	routes, err := h.repo.ListEnabledIXRoutesForHealth()
	if err != nil {
		response.WriteJSON(w, response.Err(-2, err.Error()))
		return
	}
	nodeStatusCache := map[int64]int{}
	if allNodes, nErr := h.repo.ListNodes(); nErr == nil {
		for _, n := range allNodes {
			if nid := asInt64(n["id"], 0); nid > 0 {
				nodeStatusCache[nid] = int(asInt64(n["status"], 0))
			}
		}
	}
	profileMap := map[int64]model.IXPathProfile{}
	if profiles, pErr := h.repo.ListIXPathProfiles(); pErr == nil {
		for _, p := range profiles {
			profileMap[p.ID] = p
		}
	}
	now := time.Now().UnixMilli()
	result := make([]businessHealthResponse, 0, len(forwards)+len(routes))
	emitted := make(map[string]bool, len(forwards)+len(routes))

	staleThreshold := effectiveBusinessHealthStaleThreshold(len(forwards) + len(routes))
	for _, fwd := range forwards {
		if roleID != 0 && fwd.UserID != userID {
			continue
		}
		key := fmt.Sprintf("%s:%d", businessHealthTypeForward, fwd.ID)
		emitted[key] = true
		subType := "single"
		if fwd.TunnelID > 0 {
			subType = "tunnel"
		}
		nodeOffline := false
		if ports, pErr := h.listForwardPorts(fwd.ID); pErr == nil {
			for _, p := range ports {
				if h.isNodeCurrentlyOffline(p.NodeID, nodeStatusCache) {
					nodeOffline = true
					break
				}
			}
		}
		if !nodeOffline && fwd.TunnelID > 0 {
			if chains, cErr := h.listChainNodesForTunnel(fwd.TunnelID); cErr == nil {
				for _, ch := range chains {
					if h.isNodeCurrentlyOffline(ch.NodeID, nodeStatusCache) {
						nodeOffline = true
						break
					}
				}
			}
		}
		item, exists := storedByKey[key]
		if !exists {
			item = model.BusinessHealth{
				BusinessType: businessHealthTypeForward,
				BusinessID:   fwd.ID,
				Status:       businessHealthStatusWaiting,
			}
		}
		eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(item, true, nodeOffline, now, staleThreshold)
		if stale {
			item.Status = businessHealthStatusStale
			item.LatencyMS = 0
		} else if nodeOffline && item.FailureStage == "" {
			item.FailureStage = "agent"
			item.FailureReason = "关联节点管理通道离线，转发状态待确认"
		}
		var details interface{}
		if item.DetailsJSON != "" {
			_ = json.Unmarshal([]byte(item.DetailsJSON), &details)
		}
		result = append(result, businessHealthResponse{
			BusinessHealth:  item,
			SubType:         subType,
			EffectiveStatus: eff,
			Stale:           stale,
			NodeOffline:     nodeOffline,
			Details:         details,
		})
	}

	if roleID == 0 {
		for _, route := range routes {
			key := fmt.Sprintf("%s:%d", businessHealthTypeIXRoute, route.ID)
			emitted[key] = true
			nodeOffline := false
			if prof, ok := profileMap[route.PathProfileID]; ok {
				if h.isNodeCurrentlyOffline(prof.EntryNodeID, nodeStatusCache) || h.isNodeCurrentlyOffline(prof.IXNodeID, nodeStatusCache) {
					nodeOffline = true
				}
			}
			item, exists := storedByKey[key]
			if !exists {
				item = model.BusinessHealth{
					BusinessType: businessHealthTypeIXRoute,
					BusinessID:   route.ID,
					Status:       businessHealthStatusWaiting,
				}
			}
			eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(item, true, nodeOffline, now, staleThreshold)
			if stale {
				item.Status = businessHealthStatusStale
				item.LatencyMS = 0
			} else if nodeOffline && item.FailureStage == "" {
				item.FailureStage = "agent"
				item.FailureReason = "关联节点管理通道离线，转发状态待确认"
			}
			var details interface{}
			if item.DetailsJSON != "" {
				_ = json.Unmarshal([]byte(item.DetailsJSON), &details)
			}
			result = append(result, businessHealthResponse{
				BusinessHealth:  item,
				SubType:         "multiport",
				EffectiveStatus: eff,
				Stale:           stale,
				NodeOffline:     nodeOffline,
				Details:         details,
			})
		}
	}

	// DX3FV-0263: Never emit deleted rows as enabled=true, and classify paused rows honestly as paused.
	for _, item := range items {
		key := fmt.Sprintf("%s:%d", item.BusinessType, item.BusinessID)
		if emitted[key] {
			continue
		}
		if roleID != 0 {
			continue
		}
		enabled := true
		skipDeleted := false
		switch item.BusinessType {
		case businessHealthTypeForward:
			if fwd, fErr := h.repo.GetForwardRecord(item.BusinessID); fErr == nil && fwd != nil {
				enabled = fwd.Status == 1
			}
		case businessHealthTypeIXRoute:
			if rt, rErr := h.repo.GetIXRoute(item.BusinessID); rErr == nil && rt != nil {
				if rt.DesiredState == "deleted" {
					skipDeleted = true
				} else {
					enabled = rt.DesiredState == "active"
				}
			}
		}
		if skipDeleted {
			continue
		}
		eff, stale := computeEffectiveBusinessHealthStatusWithThreshold(item, enabled, false, now, staleThreshold)
		if !enabled {
			item.Status = businessHealthStatusPaused
			item.LatencyMS = 0
		}
		var details interface{}
		if item.DetailsJSON != "" {
			_ = json.Unmarshal([]byte(item.DetailsJSON), &details)
		}
		result = append(result, businessHealthResponse{
			BusinessHealth:  item,
			EffectiveStatus: eff,
			Stale:           stale,
			Details:         details,
		})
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
	if h.isLandingNode(nodeID) {
		return // Landing agent offline must never mark forwarding businesses faulty.
	}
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
		_, _, entryID, _, ixID, _, _ := h.resolveBusinessIncidentMetadata(target)
		offStage := resolveOfflineFailureStage(entryID, ixID, []int64{nodeID})
		offName := h.resolveDisplayNodeName(nodeID)
		observation := failedBusinessObservation(offStage, fmt.Errorf("节点 %s Agent 已离线（管理通道断开，转发状态待确认）", offName), map[string]interface{}{"nodeId": nodeID, "nodeName": offName, "state": "offline"})
		snapshot, buildErr := buildBusinessHealthSnapshot(previous, target, observation, nextBusinessHealthGeneration(), now)
		if buildErr == nil {
			if updated, saveErr := h.repo.SaveBusinessHealthIfNewer(snapshot); saveErr == nil && updated {
				h.syncBusinessFaultIncident(previous, snapshot, target, now)
			}
		}
	}
}

func (h *Handler) probeNodeDependentHealth(nodeID int64) {
	targets, err := h.businessHealthTargetsForNode(nodeID)
	if err != nil {
		log.Printf("node recovery health lookup failed node_id=%d err=%v", nodeID, err)
		return
	}
	waitLimit := businessHealthTimeout * time.Duration(max(1, len(targets)))
	if businessHealthReconnectMaxWait > 0 && waitLimit > businessHealthReconnectMaxWait {
		waitLimit = businessHealthReconnectMaxWait
	}
	ctx, cancel := context.WithTimeout(context.Background(), waitLimit)
	defer cancel()
	scope := newBusinessHealthRoundScopeWithShared(businessHealthPerNodeLimit, h.sharedBusinessHealthNodeSemaphore)
	ctx = withBusinessHealthRoundScope(ctx, scope)
	for _, target := range targets {
		h.checkBusinessHealthTarget(ctx, target)
	}
}

func (h *Handler) businessTargetHasActiveSpeedtest(target businessHealthTarget) bool {
	if h == nil || h.repo == nil {
		return false
	}
	busy := h.activeSpeedtestNodeIDs()
	if len(busy) == 0 {
		return false
	}
	busySet := make(map[int64]struct{}, len(busy))
	for _, id := range busy {
		busySet[id] = struct{}{}
	}
	switch target.businessType {
	case businessHealthTypeForward:
		fwd := target.forward
		if fwd == nil {
			var err error
			fwd, err = h.repo.GetForwardRecord(target.businessID)
			if err != nil || fwd == nil {
				return false
			}
		}
		if ports, err := h.listForwardPorts(fwd.ID); err == nil {
			for _, p := range ports {
				if _, ok := busySet[p.NodeID]; ok {
					return true
				}
			}
		}
		if fwd.TunnelID > 0 {
			if chains, err := h.listChainNodesForTunnel(fwd.TunnelID); err == nil {
				for _, ch := range chains {
					if _, ok := busySet[ch.NodeID]; ok {
						return true
					}
				}
			}
		}
	case businessHealthTypeIXRoute:
		route := target.ixRoute
		if route == nil {
			var err error
			route, err = h.repo.GetIXRoute(target.businessID)
			if err != nil || route == nil {
				return false
			}
		}
		if prof, err := h.repo.GetIXPathProfile(route.PathProfileID); err == nil && prof != nil {
			if _, ok := busySet[prof.EntryNodeID]; ok {
				return true
			}
			if _, ok := busySet[prof.IXNodeID]; ok {
				return true
			}
		}
	}
	return false
}
