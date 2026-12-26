package repo

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const ixNATManagedNodeIDsConfigKey = "ix_nat_managed_node_ids"

// lockNATManagedConfigRowTx upgrades a deferred SQLite transaction to a write transaction
// BEFORE reading vite_config so concurrent multi-host mark/clear operations cannot suffer
// read-modify-write lost updates, while staying 100% atomic with enclosing tx rollbacks.
func (r *Repository) lockNATManagedConfigRowTx(tx *gorm.DB, now int64) error {
	if tx == nil {
		return nil
	}
	seed := model.ViteConfig{Name: ixNATManagedNodeIDsConfigKey, Value: "[]", Time: now}
	if err := tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoNothing: true,
	}).Create(&seed).Error; err != nil {
		return err
	}
	return tx.Model(&model.ViteConfig{}).
		Where("name = ?", ixNATManagedNodeIDsConfigKey).
		Update("time", now).Error
}

func (r *Repository) loadNATManagedNodeIDSetTx(tx *gorm.DB) (map[int64]bool, error) {
	set := make(map[int64]bool)
	if tx == nil {
		return set, nil
	}
	var cfg model.ViteConfig
	err := tx.Where("name = ?", ixNATManagedNodeIDsConfigKey).First(&cfg).Error
	if err != nil {
		if err == gorm.ErrRecordNotFound {
			return set, nil
		}
		return nil, err
	}
	raw := strings.TrimSpace(cfg.Value)
	if raw == "" {
		return set, nil
	}
	var ids []int64
	if err := json.Unmarshal([]byte(raw), &ids); err != nil {
		// Fail-closed: never silently treat corrupted NAT identity config as empty (which would
		// fail-open to generic node.Port or wipe other hosts on the next write).
		return nil, fmt.Errorf("NAT 节点身份配置（%s）格式损坏，已阻止回退与覆盖，请核查数据库 vite_config: %w", ixNATManagedNodeIDsConfigKey, err)
	}
	for _, id := range ids {
		if id > 0 {
			set[id] = true
		}
	}
	return set, nil
}

func (r *Repository) saveNATManagedNodeIDSetTx(tx *gorm.DB, set map[int64]bool, now int64) error {
	if tx == nil {
		return nil
	}
	ids := make([]int64, 0, len(set))
	for id, ok := range set {
		if ok && id > 0 {
			ids = append(ids, id)
		}
	}
	sort.Slice(ids, func(i, j int) bool { return ids[i] < ids[j] })
	encoded, err := json.Marshal(ids)
	if err != nil {
		return err
	}
	cfg := model.ViteConfig{Name: ixNATManagedNodeIDsConfigKey, Value: string(encoded), Time: now}
	return tx.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "name"}},
		DoUpdates: clause.AssignmentColumns([]string{"value", "time"}),
	}).Create(&cfg).Error
}

func (r *Repository) isNodeNATManagedTx(tx *gorm.DB, nodeID int64) (bool, error) {
	if nodeID <= 0 || tx == nil {
		return false, nil
	}
	set, err := r.loadNATManagedNodeIDSetTx(tx)
	if err != nil {
		return false, err
	}
	return set[nodeID], nil
}

func (r *Repository) markNodeNATManagedTx(tx *gorm.DB, nodeID int64, now int64) error {
	if nodeID <= 0 || tx == nil {
		return nil
	}
	if err := r.lockNATManagedConfigRowTx(tx, now); err != nil {
		return err
	}
	set, err := r.loadNATManagedNodeIDSetTx(tx)
	if err != nil {
		return err
	}
	if set[nodeID] {
		return nil
	}
	set[nodeID] = true
	return r.saveNATManagedNodeIDSetTx(tx, set, now)
}

func (r *Repository) clearNodeNATManagedTx(tx *gorm.DB, nodeID int64, now int64) error {
	if nodeID <= 0 || tx == nil {
		return nil
	}
	if err := r.lockNATManagedConfigRowTx(tx, now); err != nil {
		return err
	}
	set, err := r.loadNATManagedNodeIDSetTx(tx)
	if err != nil {
		return err
	}
	if !set[nodeID] {
		return nil
	}
	delete(set, nodeID)
	return r.saveNATManagedNodeIDSetTx(tx, set, now)
}

func (r *Repository) ClearNodeNATManaged(nodeID int64, now int64) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return nil
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		return r.clearNodeNATManagedTx(tx, nodeID, now)
	})
}
