package repo

import (
	"errors"
	"strings"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

const (
	NodeEventLogDedupWindowMs = int64(5 * 60 * 1000) // 5 minutes error-storm dedup
	NodeEventLogMaxPerNode    = 500
	NodeEventLogRetentionMs   = int64(7 * 24 * 60 * 60 * 1000)
)

// RecordNodeEvent records a Panel-side node lifecycle/error event with 5-minute storm dedup and 500-row cap.
func (r *Repository) RecordNodeEvent(nodeID int64, eventType, level, title, message, technicalDetail string, now int64) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return nil
	}
	eventType = strings.TrimSpace(eventType)
	level = strings.TrimSpace(level)
	if level == "" {
		level = "info"
	}
	title = strings.TrimSpace(title)
	message = strings.TrimSpace(message)
	technicalDetail = SanitizeNodeTechnicalDetail(technicalDetail)
	if eventType == "" || title == "" {
		return nil
	}

	return r.db.Transaction(func(tx *gorm.DB) error {
		// Error-storm dedup: merge identical unrecovered event within 5 minutes.
		var latest model.NodeEventLog
		err := tx.Where("node_id = ? AND event_type = ? AND message = ? AND recovered = 0 AND last_time >= ?",
			nodeID, eventType, message, now-NodeEventLogDedupWindowMs).
			Order("last_time DESC, id DESC").
			First(&latest).Error
		if err == nil {
			updates := map[string]interface{}{
				"occurrences":  gorm.Expr("occurrences + 1"),
				"last_time":    now,
				"updated_time": now,
			}
			if technicalDetail != "" {
				updates["technical_detail"] = technicalDetail
			}
			return tx.Model(&model.NodeEventLog{}).Where("id = ?", latest.ID).Updates(updates).Error
		}
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}

		row := model.NodeEventLog{
			NodeID:          nodeID,
			EventType:       eventType,
			Level:           level,
			Title:           title,
			Message:         message,
			TechnicalDetail: technicalDetail,
			Recovered:       0,
			Occurrences:     1,
			FirstTime:       now,
			LastTime:        now,
			CreatedTime:     now,
			UpdatedTime:     now,
		}
		if err := tx.Create(&row).Error; err != nil {
			return err
		}

		// Capacity protection: keep at most NodeEventLogMaxPerNode rows per node.
		var count int64
		if err := tx.Model(&model.NodeEventLog{}).Where("node_id = ?", nodeID).Count(&count).Error; err == nil && count > NodeEventLogMaxPerNode {
			excess := int(count - NodeEventLogMaxPerNode)
			var oldIDs []int64
			if err := tx.Model(&model.NodeEventLog{}).
				Where("node_id = ?", nodeID).
				Order("last_time ASC, id ASC").
				Limit(excess).
				Pluck("id", &oldIDs).Error; err == nil && len(oldIDs) > 0 {
				_ = tx.Where("id IN ?", oldIDs).Delete(&model.NodeEventLog{}).Error
			}
		}
		return nil
	})
}

// MarkNodeEventsRecovered marks open anomaly events for a node as recovered.
func (r *Repository) MarkNodeEventsRecovered(nodeID int64, eventTypes []string, now int64) (int64, error) {
	if r == nil || r.db == nil || nodeID <= 0 || len(eventTypes) == 0 {
		return 0, nil
	}
	res := r.db.Model(&model.NodeEventLog{}).
		Where("node_id = ? AND recovered = 0 AND event_type IN ?", nodeID, eventTypes).
		Updates(map[string]interface{}{
			"recovered":    1,
			"updated_time": now,
		})
	return res.RowsAffected, res.Error
}

// ListNodeEventLogs returns newest-first paginated events strictly scoped to a single node.
func (r *Repository) ListNodeEventLogs(nodeID int64, page, pageSize int) ([]model.NodeEventLog, int64, error) {
	if r == nil || r.db == nil {
		return nil, 0, errors.New("repository not initialized")
	}
	if page <= 0 {
		page = 1
	}
	if pageSize <= 0 || pageSize > 100 {
		pageSize = 30
	}
	var total int64
	if err := r.db.Model(&model.NodeEventLog{}).Where("node_id = ?", nodeID).Count(&total).Error; err != nil {
		return nil, 0, err
	}
	var items []model.NodeEventLog
	err := r.db.Where("node_id = ?", nodeID).
		Order("last_time DESC, id DESC").
		Limit(pageSize).
		Offset((page - 1) * pageSize).
		Find(&items).Error
	if err != nil {
		return nil, 0, err
	}
	return items, total, nil
}

// PruneNodeEventLogs removes node event logs older than cutoffMs (7-day retention).
func (r *Repository) PruneNodeEventLogs(cutoffMs int64) (int64, error) {
	if r == nil || r.db == nil {
		return 0, nil
	}
	res := r.db.Where("last_time < ?", cutoffMs).Delete(&model.NodeEventLog{})
	return res.RowsAffected, res.Error
}
