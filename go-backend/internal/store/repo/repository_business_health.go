package repo

import (
	"errors"

	"gorm.io/gorm"

	"go-backend/internal/store/model"
)

func (r *Repository) ListEnabledForwardsForHealth() ([]model.ForwardRecord, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.Forward
	if err := r.db.Where("status = ?", 1).Order("id ASC").Find(&rows).Error; err != nil {
		return nil, err
	}
	items := make([]model.ForwardRecord, 0, len(rows))
	for _, row := range rows {
		items = append(items, model.ForwardRecord{
			ID: row.ID, UserID: row.UserID, UserName: row.UserName, Name: row.Name,
			TunnelID: row.TunnelID, Protocol: row.Protocol, RemoteAddr: row.RemoteAddr,
			Strategy: row.Strategy, Status: row.Status,
		})
	}
	return items, nil
}

func (r *Repository) ListEnabledIXRoutesForHealth() ([]model.IXRoute, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var rows []model.IXRoute
	err := r.db.Where("desired_state = ?", "active").Order("id ASC").Find(&rows).Error
	return rows, err
}

func (r *Repository) GetBusinessHealth(businessType string, businessID int64) (*model.BusinessHealth, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var item model.BusinessHealth
	err := r.db.Where("business_type = ? AND business_id = ?", businessType, businessID).First(&item).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, nil
	}
	return &item, err
}

func (r *Repository) ListBusinessHealth() ([]model.BusinessHealth, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var items []model.BusinessHealth
	err := r.db.Order("business_type ASC, business_id ASC").Find(&items).Error
	return items, err
}

// SaveBusinessHealthIfNewer rejects stale completions. The scheduler is
// process-local, but this guard also protects restart/retry and direct tests.
func (r *Repository) SaveBusinessHealthIfNewer(item *model.BusinessHealth) (bool, error) {
	if r == nil || r.db == nil || item == nil || item.BusinessType == "" || item.BusinessID <= 0 || item.Generation <= 0 {
		return false, errors.New("invalid business health snapshot")
	}
	updated := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.BusinessHealth{}).
			Where("business_type = ? AND business_id = ? AND generation < ?", item.BusinessType, item.BusinessID, item.Generation).
			Updates(map[string]interface{}{
				"status": item.Status, "details_json": item.DetailsJSON,
				"latency_ms": item.LatencyMS, "failure_stage": item.FailureStage,
				"failure_reason": item.FailureReason, "failure_streak": item.FailureStreak,
				"success_streak": item.SuccessStreak, "generation": item.Generation,
				"checked_time": item.CheckedTime, "last_success_time": item.LastSuccessTime,
				"recovered_time": item.RecoveredTime, "updated_time": item.UpdatedTime,
			})
		if result.Error != nil {
			return result.Error
		}
		if result.RowsAffected > 0 {
			updated = true
			return nil
		}
		var count int64
		if err := tx.Model(&model.BusinessHealth{}).
			Where("business_type = ? AND business_id = ?", item.BusinessType, item.BusinessID).
			Count(&count).Error; err != nil {
			return err
		}
		if count > 0 {
			return nil
		}
		if err := tx.Create(item).Error; err != nil {
			return err
		}
		updated = true
		return nil
	})
	return updated, err
}

func (r *Repository) DeleteBusinessHealth(businessType string, businessID int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if businessType == "" || businessID <= 0 {
		return nil
	}
	return r.db.Where("business_type = ? AND business_id = ?", businessType, businessID).Delete(&model.BusinessHealth{}).Error
}
