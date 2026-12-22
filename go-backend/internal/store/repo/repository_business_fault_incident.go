package repo

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

const (
	BusinessFaultIncidentActive    = "active"
	BusinessFaultIncidentRecovered = "recovered"
	BusinessFaultIncidentClosed    = "closed"
)

func (r *Repository) GetActiveBusinessFaultIncident(businessType string, businessID int64) (*model.BusinessFaultIncident, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var item model.BusinessFaultIncident
	err := r.db.Where("business_type = ? AND business_id = ? AND status = ?", businessType, businessID, BusinessFaultIncidentActive).
		Order("id DESC").
		First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

// UpsertActiveBusinessFaultIncident records one deduplicated incident per
// continuous business fault. Repeated consecutive failures update the existing
// active incident instead of inserting duplicate rows.
func (r *Repository) UpsertActiveBusinessFaultIncident(inc *model.BusinessFaultIncident) (*model.BusinessFaultIncident, error) {
	if r == nil || r.db == nil || inc == nil || inc.BusinessType == "" || inc.BusinessID <= 0 {
		return nil, errors.New("invalid business fault incident")
	}
	var saved model.BusinessFaultIncident
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var existing model.BusinessFaultIncident
		err := tx.Where("business_type = ? AND business_id = ? AND status = ?", inc.BusinessType, inc.BusinessID, BusinessFaultIncidentActive).
			Order("id DESC").
			First(&existing).Error
		if err == nil {
			now := inc.LastSeenTime
			if now <= 0 {
				now = inc.UpdatedTime
			}
			dur := now - existing.StartedTime
			if dur < 0 {
				dur = 0
			}
			updates := map[string]interface{}{
				"business_name":   inc.BusinessName,
				"sub_type":        inc.SubType,
				"entry_node_id":   inc.EntryNodeID,
				"entry_node_name": inc.EntryNodeName,
				"ix_node_id":      inc.IXNodeID,
				"ix_node_name":    inc.IXNodeName,
				"target_summary":  inc.TargetSummary,
				"failure_stage":   inc.FailureStage,
				"failure_label":   inc.FailureLabel,
				"failure_reason":  inc.FailureReason,
				"last_seen_time":  now,
				"duration_ms":     dur,
				"failure_count":   existing.FailureCount + 1,
				"updated_time":    now,
			}
			if uErr := tx.Model(&model.BusinessFaultIncident{}).Where("id = ?", existing.ID).Updates(updates).Error; uErr != nil {
				return uErr
			}
			return tx.First(&saved, existing.ID).Error
		}
		if !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		inc.Status = BusinessFaultIncidentActive
		inc.CloseReason = ""
		inc.EndedTime = 0
		if inc.FailureCount < 1 {
			inc.FailureCount = 1
		}
		if cErr := tx.Create(inc).Error; cErr != nil {
			return cErr
		}
		saved = *inc
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &saved, nil
}

// ResolveActiveBusinessFaultIncident closes any active incident for the given
// business. Lifecycle closures (paused/limit_paused/deleted/path_changed) use
// status='closed' so they are never misreported as recovered.
func (r *Repository) ResolveActiveBusinessFaultIncident(businessType string, businessID int64, status, closeReason string, now int64) (int64, error) {
	if r == nil || r.db == nil || businessType == "" || businessID <= 0 {
		return 0, nil
	}
	if status != BusinessFaultIncidentRecovered && status != BusinessFaultIncidentClosed {
		status = BusinessFaultIncidentClosed
	}
	var affected int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var actives []model.BusinessFaultIncident
		if err := tx.Where("business_type = ? AND business_id = ? AND status = ?", businessType, businessID, BusinessFaultIncidentActive).
			Find(&actives).Error; err != nil {
			return err
		}
		for _, item := range actives {
			dur := now - item.StartedTime
			if dur < 0 {
				dur = 0
			}
			res := tx.Model(&model.BusinessFaultIncident{}).
				Where("id = ? AND status = ?", item.ID, BusinessFaultIncidentActive).
				Updates(map[string]interface{}{
					"status":       status,
					"close_reason": closeReason,
					"ended_time":   now,
					"duration_ms":  dur,
					"updated_time": now,
				})
			if res.Error != nil {
				return res.Error
			}
			affected += res.RowsAffected
		}
		return nil
	})
	return affected, err
}

func (r *Repository) ListActiveBusinessFaultIncidentsMap() (map[string]model.BusinessFaultIncident, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.BusinessFaultIncident
	if err := r.db.Where("status = ?", BusinessFaultIncidentActive).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make(map[string]model.BusinessFaultIncident, len(rows))
	for _, row := range rows {
		out[row.BusinessType+":"+itoa64(row.BusinessID)] = row
	}
	return out, nil
}

func itoa64(v int64) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [24]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func (r *Repository) ListBusinessFaultIncidents(statusFilter, subTypeFilter, search string, limit int) ([]model.BusinessFaultIncident, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	if limit <= 0 || limit > 500 {
		limit = 200
	}
	q := r.db.Model(&model.BusinessFaultIncident{})
	switch strings.ToLower(strings.TrimSpace(statusFilter)) {
	case "active":
		q = q.Where("status = ?", BusinessFaultIncidentActive)
	case "history", "closed", "recovered":
		q = q.Where("status != ?", BusinessFaultIncidentActive)
	}
	if st := strings.ToLower(strings.TrimSpace(subTypeFilter)); st == "single" || st == "tunnel" || st == "multiport" {
		q = q.Where("sub_type = ?", st)
	}
	if kw := strings.TrimSpace(search); kw != "" {
		like := "%" + kw + "%"
		q = q.Where("business_name LIKE ? OR entry_node_name LIKE ? OR ix_node_name LIKE ? OR target_summary LIKE ? OR failure_label LIKE ? OR failure_reason LIKE ?",
			like, like, like, like, like, like)
	}
	var rows []model.BusinessFaultIncident
	err := q.Order("CASE WHEN status = 'active' THEN 0 ELSE 1 END ASC, started_time DESC, id DESC").
		Limit(limit).
		Find(&rows).Error
	return rows, err
}

// PruneClosedBusinessFaultIncidents removes closed/recovered incidents whose
// ended_time is older than cutoffMS. Active unresolved faults are NEVER pruned.
func (r *Repository) PruneClosedBusinessFaultIncidents(cutoffMS int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, errors.New("repository not initialized")
	}
	res := r.db.Where("status != ? AND ended_time > 0 AND ended_time < ?", BusinessFaultIncidentActive, cutoffMS).
		Delete(&model.BusinessFaultIncident{})
	return res.RowsAffected, res.Error
}

func (r *Repository) ListAllForwardsForMonitor() ([]model.Forward, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.Forward
	err := r.db.Order("id ASC").Find(&rows).Error
	return rows, err
}

func (r *Repository) ListAllIXRoutesForMonitor() ([]model.IXRoute, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.IXRoute
	err := r.db.Where("desired_state != ?", "deleted").Order("id ASC").Find(&rows).Error
	return rows, err
}
