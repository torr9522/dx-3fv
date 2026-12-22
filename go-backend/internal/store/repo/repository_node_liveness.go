package repo

import (
	"errors"
	"strings"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"go-backend/internal/store/model"
)

func (r *Repository) InitializeLocalNodeLiveness(now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var nodes []model.Node
		if err := tx.Where("is_remote = ? AND (forward_mode = ? OR forward_mode = ?)", 0, "agent", "").Order("id ASC").Find(&nodes).Error; err != nil {
			return err
		}
		for _, node := range nodes {
			var previous model.NodeLiveness
			err := tx.Where("node_id = ?", node.ID).First(&previous).Error
			if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
				return err
			}
			generation := now*1_000_000 + node.ID
			created := now
			if err == nil {
				if generation <= previous.Generation {
					generation = previous.Generation + 1
				}
				created = previous.CreatedTime
			}
			item := model.NodeLiveness{
				NodeID: node.ID, State: "connecting", Generation: generation,
				LastHeartbeat: previous.LastHeartbeat, LastOnline: previous.LastOnline,
				LastOffline: previous.LastOffline, LastErrorTime: previous.LastErrorTime,
				LastError: previous.LastError, RuntimeState: "unverified",
				CreatedTime: created, UpdatedTime: now,
			}
			if err := tx.Clauses(clause.OnConflict{
				Columns: []clause.Column{{Name: "node_id"}}, UpdateAll: true,
			}).Create(&item).Error; err != nil {
				return err
			}
		}
		if err := tx.Exec(`DELETE FROM node_liveness WHERE node_id NOT IN (SELECT id FROM node)`).Error; err != nil {
			return err
		}
		return tx.Model(&model.Node{}).Where("is_remote = ? AND (forward_mode = ? OR forward_mode = ?)", 0, "agent", "").Updates(map[string]interface{}{
			"status": 0, "updated_time": now,
		}).Error
	})
}

func (r *Repository) BeginNodeSession(nodeID, now int64, version string, httpVal, tlsVal, socksVal int) (int64, error) {
	if r == nil || r.db == nil || nodeID <= 0 {
		return 0, errors.New("repository not initialized")
	}
	var generation int64
	err := r.db.Transaction(func(tx *gorm.DB) error {
		var previous model.NodeLiveness
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("node_id = ?", nodeID).First(&previous).Error
		if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
			return err
		}
		generation = now*1_000_000 + nodeID
		created := now
		if err == nil {
			if generation <= previous.Generation {
				generation = previous.Generation + 1
			}
			created = previous.CreatedTime
		}
		item := model.NodeLiveness{
			NodeID: nodeID, State: "online", Generation: generation,
			LastHeartbeat: now, LastOnline: now, LastOffline: previous.LastOffline,
			LastErrorTime: previous.LastErrorTime, LastError: previous.LastError,
			ConnectedSince: now, RuntimeState: "unverified",
			CreatedTime: created, UpdatedTime: now,
		}
		if err := tx.Clauses(clause.OnConflict{
			Columns: []clause.Column{{Name: "node_id"}}, UpdateAll: true,
		}).Create(&item).Error; err != nil {
			return err
		}
		return tx.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"status": 1, "version": version, "http": httpVal, "tls": tlsVal,
			"socks": socksVal, "updated_time": now,
		}).Error
	})
	return generation, err
}

func (r *Repository) TouchNodeSession(nodeID, generation, now int64) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	result := r.db.Model(&model.NodeLiveness{}).
		Where("node_id = ? AND generation = ? AND state = ?", nodeID, generation, "online").
		Updates(map[string]interface{}{
			"state": "online", "last_heartbeat": now, "last_online": now,
			"updated_time": now,
		})
	return result.RowsAffected > 0, result.Error
}

func (r *Repository) EndNodeSession(nodeID, generation, now int64, state, reason string) (bool, error) {
	if r == nil || r.db == nil {
		return false, errors.New("repository not initialized")
	}
	state = strings.TrimSpace(state)
	if state != "timeout" {
		state = "offline"
	}
	accepted := false
	err := r.db.Transaction(func(tx *gorm.DB) error {
		result := tx.Model(&model.NodeLiveness{}).
			Where("node_id = ? AND generation = ?", nodeID, generation).
			Updates(map[string]interface{}{
				"state": state, "last_offline": now, "last_error_time": now,
				"last_error": strings.TrimSpace(reason), "connected_since": 0,
				"runtime_state": "unverified", "updated_time": now,
			})
		if result.Error != nil || result.RowsAffected == 0 {
			return result.Error
		}
		accepted = true
		return tx.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"status": 0, "updated_time": now,
		}).Error
	})
	return accepted, err
}

func (r *Repository) ListNodeLiveness() ([]model.NodeLiveness, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var items []model.NodeLiveness
	err := r.db.Order("node_id ASC").Find(&items).Error
	return items, err
}

func (r *Repository) UpdateOnlineNodeRuntimeState(nodeID int64, state string, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	state = strings.TrimSpace(state)
	if state != "running" && state != "degraded" {
		state = "unverified"
	}
	return r.db.Model(&model.NodeLiveness{}).
		Where("node_id = ? AND state = ?", nodeID, "online").
		Updates(map[string]interface{}{"runtime_state": state, "updated_time": now}).Error
}
