package repo

import (
	"errors"

	"go-backend/internal/store/model"
)

func (r *Repository) UpdateForwardTrafficLimit(forwardID, limitBytes, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if forwardID <= 0 {
		return errors.New("invalid forward id")
	}
	if limitBytes < 0 {
		return errors.New("traffic limit cannot be negative")
	}
	var f model.Forward
	if err := r.db.First(&f, forwardID).Error; err != nil {
		return err
	}
	updates := map[string]interface{}{
		"traffic_limit_bytes": limitBytes,
		"updated_time":        now,
	}
	if limitBytes == 0 || (f.InFlow+f.OutFlow) < limitBytes {
		updates["limit_paused"] = 0
	}
	return r.db.Model(&model.Forward{}).Where("id = ?", forwardID).Updates(updates).Error
}

func (r *Repository) MarkForwardTrafficLimitPaused(forwardID, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Forward{}).Where("id = ?", forwardID).Updates(map[string]interface{}{
		"status":       0,
		"limit_paused": 1,
		"updated_time": now,
	}).Error
}

func (r *Repository) ClearForwardLimitPaused(forwardID, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.Forward{}).Where("id = ?", forwardID).Updates(map[string]interface{}{
		"limit_paused": 0,
		"updated_time": now,
	}).Error
}

func (r *Repository) UpdateIXRouteTrafficLimit(routeID, limitBytes, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	if routeID <= 0 {
		return errors.New("invalid route id")
	}
	if limitBytes < 0 {
		return errors.New("traffic limit cannot be negative")
	}
	var route model.IXRoute
	if err := r.db.First(&route, routeID).Error; err != nil {
		return err
	}
	updates := map[string]interface{}{
		"traffic_limit_bytes": limitBytes,
		"updated_time":        now,
	}
	if limitBytes == 0 || (route.InFlow+route.OutFlow) < limitBytes {
		updates["limit_paused"] = 0
	}
	return r.db.Model(&model.IXRoute{}).Where("id = ?", routeID).Updates(updates).Error
}

func (r *Repository) UpdatePausedIXRouteMetadata(routeID int64, name, landingHost string, landingPort int, limitBytes, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	var route model.IXRoute
	if err := r.db.First(&route, routeID).Error; err != nil {
		return err
	}
	updates := map[string]interface{}{
		"name":                name,
		"landing_host":        landingHost,
		"landing_port":        landingPort,
		"traffic_limit_bytes": limitBytes,
		"updated_time":        now,
	}
	if limitBytes == 0 || (route.InFlow+route.OutFlow) < limitBytes {
		updates["limit_paused"] = 0
	}
	return r.db.Model(&model.IXRoute{}).Where("id = ?", routeID).Updates(updates).Error
}

func (r *Repository) MarkIXRouteTrafficLimitPaused(routeID, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.IXRoute{}).Where("id = ?", routeID).Updates(map[string]interface{}{
		"limit_paused": 1,
		"updated_time": now,
	}).Error
}

func (r *Repository) ClearIXRouteLimitPaused(routeID, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Model(&model.IXRoute{}).Where("id = ?", routeID).Updates(map[string]interface{}{
		"limit_paused": 0,
		"updated_time": now,
	}).Error
}
