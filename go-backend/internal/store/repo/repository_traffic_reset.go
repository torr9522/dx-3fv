package repo

import (
	"errors"
	"math"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

// TrafficSummary is the persisted traffic shown on the dashboard. Forward
// counters are split by business type; multi-port counters live on IX routes.
type TrafficSummary struct {
	SinglePortFlow int64 `json:"singlePortFlow"`
	TunnelFlow     int64 `json:"tunnelFlow"`
	MultiportFlow  int64 `json:"multiportFlow"`
	TotalFlow      int64 `json:"totalFlow"`
}

type RuleUsageSummary struct {
	SinglePortCount    int64 `json:"singlePortCount"`
	TunnelForwardCount int64 `json:"tunnelForwardCount"`
	MultiportCount     int64 `json:"multiportCount"`
	TotalCount         int64 `json:"totalCount"`
}

func (r *Repository) GetRuleUsageSummary(userID int64, includeAll bool) (RuleUsageSummary, error) {
	if r == nil || r.db == nil {
		return RuleUsageSummary{}, errors.New("repository not initialized")
	}

	type forwardCounts struct {
		SinglePortCount    int64 `gorm:"column:single_port_count"`
		TunnelForwardCount int64 `gorm:"column:tunnel_forward_count"`
	}
	var counts forwardCounts
	query := r.db.Model(&model.Forward{}).
		Select(`COALESCE(SUM(CASE WHEN tunnel_id = 0 THEN 1 ELSE 0 END), 0) AS single_port_count,
			COALESCE(SUM(CASE WHEN tunnel_id <> 0 THEN 1 ELSE 0 END), 0) AS tunnel_forward_count`)
	if !includeAll {
		query = query.Where("user_id = ?", userID)
	}
	if err := query.Scan(&counts).Error; err != nil {
		return RuleUsageSummary{}, err
	}

	summary := RuleUsageSummary{
		SinglePortCount:    counts.SinglePortCount,
		TunnelForwardCount: counts.TunnelForwardCount,
	}
	if includeAll {
		var mpCount int64
		if err := r.db.Model(&model.IXRoute{}).
			Where("desired_state <> ?", "deleted").
			Count(&mpCount).Error; err != nil {
			return RuleUsageSummary{}, err
		}
		summary.MultiportCount = mpCount
	}
	summary.TotalCount = summary.SinglePortCount + summary.TunnelForwardCount + summary.MultiportCount
	return summary, nil
}

func addTrafficClamped(values ...int64) int64 {
	var total int64
	for _, value := range values {
		if value <= 0 {
			continue
		}
		if total > math.MaxInt64-value {
			return math.MaxInt64
		}
		total += value
	}
	return total
}

// GetTrafficSummary returns all business traffic for administrators and only
// the caller's Forward traffic for regular users. Multi-port routes are an
// administrator-owned resource and are therefore excluded for regular users.
func (r *Repository) GetTrafficSummary(userID int64, includeAll bool) (TrafficSummary, error) {
	if r == nil || r.db == nil {
		return TrafficSummary{}, errors.New("repository not initialized")
	}

	type forwardTotals struct {
		SinglePortFlow int64 `gorm:"column:single_port_flow"`
		TunnelFlow     int64 `gorm:"column:tunnel_flow"`
	}
	var forwards forwardTotals
	query := r.db.Model(&model.Forward{}).
		Select(`COALESCE(SUM(CASE WHEN tunnel_id = 0 THEN in_flow + out_flow ELSE 0 END), 0) AS single_port_flow,
			COALESCE(SUM(CASE WHEN tunnel_id <> 0 THEN in_flow + out_flow ELSE 0 END), 0) AS tunnel_flow`)
	if !includeAll {
		query = query.Where("user_id = ?", userID)
	}
	if err := query.Scan(&forwards).Error; err != nil {
		return TrafficSummary{}, err
	}

	summary := TrafficSummary{
		SinglePortFlow: forwards.SinglePortFlow,
		TunnelFlow:     forwards.TunnelFlow,
	}
	if includeAll {
		if err := r.db.Model(&model.IXRoute{}).
			Where("desired_state <> ?", "deleted").
			Select("COALESCE(SUM(in_flow + out_flow), 0)").
			Scan(&summary.MultiportFlow).Error; err != nil {
			return TrafficSummary{}, err
		}
	}
	summary.TotalFlow = addTrafficClamped(summary.SinglePortFlow, summary.TunnelFlow, summary.MultiportFlow)
	return summary, nil
}

// ResetIXRouteFlow resets only the selected multi-port business counter. It
// deliberately does not mutate routes, runtimes, leases, listeners, or ports.
func (r *Repository) ResetIXRouteFlow(routeID, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if routeID <= 0 {
		return errors.New("invalid route")
	}
	result := r.db.Model(&model.IXRoute{}).
		Where("id = ? AND desired_state <> ?", routeID, "deleted").
		Updates(map[string]interface{}{
			"in_flow":          0,
			"out_flow":         0,
			"limit_paused":     0,
			"traffic_reset_at": now,
			"updated_time":     now,
		})
	if result.Error != nil {
		return result.Error
	}
	if result.RowsAffected == 0 {
		return gorm.ErrRecordNotFound
	}
	return nil
}

// ResetAllTraffic clears the counters displayed by the three business types in
// one transaction. User quota, tunnel quota, runtime, and historical tables
// are intentionally outside this operation.
func (r *Repository) ResetAllTraffic(now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.Forward{}).
			Where("1 = 1").
			Updates(map[string]interface{}{"in_flow": 0, "out_flow": 0, "limit_paused": 0, "traffic_reset_at": now, "updated_time": now}).Error; err != nil {
			return err
		}
		if err := tx.Model(&model.IXRoute{}).
			Where("desired_state <> ?", "deleted").
			Updates(map[string]interface{}{"in_flow": 0, "out_flow": 0, "limit_paused": 0, "traffic_reset_at": now, "updated_time": now}).Error; err != nil {
			return err
		}
		return nil
	})
}
