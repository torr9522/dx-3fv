package repo

import (
	"errors"
	"fmt"
	"strings"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

const (
	ForwardPageGroupSingle = "single"
	ForwardPageGroupTunnel = "tunnel"
)

var ErrForwardPageGroupNotEmpty = errors.New("forward page group is not empty")
var ErrForwardPageGroupProtocolLocked = errors.New("当前分组下已有业务，不能直接修改协议。如需使用其他协议，请创建新的分组。")

func NormalizeGroupForwardProtocol(raw string, defaultIfEmpty bool) (string, error) {
	v := strings.ToLower(strings.TrimSpace(raw))
	switch v {
	case "":
		if defaultIfEmpty {
			return "tcp+udp", nil
		}
		return "", nil
	case "tcp":
		return "tcp", nil
	case "udp":
		return "udp", nil
	case "tcp+udp", "tcp_udp":
		return "tcp+udp", nil
	default:
		return "", errors.New("业务协议必须是 TCP、TCP+UDP 或 UDP")
	}
}

type ForwardPageGroupView struct {
	ID            int64  `json:"id"`
	Kind          string `json:"kind"`
	Name          string `json:"name"`
	EntryNodeID   int64  `json:"entryNodeId"`
	EntryNodeName string `json:"entryNodeName"`
	IXNodeID      int64  `json:"ixNodeId"`
	IXNodeName    string `json:"ixNodeName"`
	TunnelID      int64  `json:"tunnelId"`
	Protocol      string `json:"protocol"`
	Status        int    `json:"status"`
	BusinessCount int64  `json:"businessCount"`
	CreatedTime   int64  `json:"createdTime"`
	UpdatedTime   int64  `json:"updatedTime"`
}

func normalizeForwardPageGroupIdentity(kind string, entryNodeID, tunnelID int64) (string, int64, int64, error) {
	kind = strings.ToLower(strings.TrimSpace(kind))
	switch kind {
	case ForwardPageGroupSingle:
		if entryNodeID <= 0 {
			return "", 0, 0, errors.New("entry node is required")
		}
		return kind, entryNodeID, 0, nil
	case ForwardPageGroupTunnel:
		if tunnelID <= 0 {
			return "", 0, 0, errors.New("tunnel is required")
		}
		return kind, 0, tunnelID, nil
	default:
		return "", 0, 0, errors.New("unsupported forward page group kind")
	}
}

func (r *Repository) CreateForwardPageGroup(kind, name string, entryNodeID, tunnelID, now int64, protocol ...string) (*model.ForwardPageGroup, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	kind, entryNodeID, tunnelID, err := normalizeForwardPageGroupIdentity(kind, entryNodeID, tunnelID)
	if err != nil {
		return nil, err
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, errors.New("group name is required")
	}
	rawProto := ""
	if len(protocol) > 0 {
		rawProto = protocol[0]
	}
	normProto, err := NormalizeGroupForwardProtocol(rawProto, true)
	if err != nil {
		return nil, err
	}
	group := &model.ForwardPageGroup{
		Kind: kind, Name: name, EntryNodeID: entryNodeID, TunnelID: tunnelID,
		Protocol:    normProto,
		CreatedTime: now, UpdatedTime: now,
	}
	if err := r.db.Create(group).Error; err != nil {
		return nil, err
	}
	return group, nil
}

func (r *Repository) GetForwardPageGroup(id int64) (*model.ForwardPageGroup, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	var group model.ForwardPageGroup
	if err := r.db.Where("id = ?", id).First(&group).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, nil
		}
		return nil, err
	}
	return &group, nil
}

func (r *Repository) UpdateForwardPageGroupName(id int64, name string, now int64) error {
	return r.UpdateForwardPageGroup(id, name, "", false, now)
}

func (r *Repository) UpdateForwardPageGroup(id int64, name, protocol string, hasProtocol bool, now int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	name = strings.TrimSpace(name)
	if id <= 0 || name == "" {
		return errors.New("invalid forward page group")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var group model.ForwardPageGroup
		if err := tx.Where("id = ?", id).First(&group).Error; err != nil {
			return err
		}
		updates := map[string]interface{}{"name": name, "updated_time": now}
		if hasProtocol {
			normProto, err := NormalizeGroupForwardProtocol(protocol, false)
			if err != nil {
				return err
			}
			if normProto != "" && normProto != group.Protocol {
				count, err := countForwardPageGroupBusinesses(tx, &group)
				if err != nil {
					return err
				}
				if count > 0 {
					return ErrForwardPageGroupProtocolLocked
				}
				updates["protocol"] = normProto
			}
		}
		return tx.Model(&model.ForwardPageGroup{}).Where("id = ?", id).Updates(updates).Error
	})
}

func countForwardPageGroupBusinesses(tx *gorm.DB, group *model.ForwardPageGroup) (int64, error) {
	if tx == nil || group == nil {
		return 0, errors.New("invalid forward page group")
	}
	var count int64
	if group.Kind == ForwardPageGroupSingle {
		// Count forwards explicitly bound to this group, plus legacy (page_group_id=0) forwards if this is the legacy group (protocol=="") or sole group for the node.
		if group.Protocol != "" {
			var legacyGroupCount int64
			_ = tx.Model(&model.ForwardPageGroup{}).
				Where("kind = ? AND entry_node_id = ? AND id <> ?", ForwardPageGroupSingle, group.EntryNodeID, group.ID).
				Count(&legacyGroupCount).Error
			if legacyGroupCount > 0 {
				err := tx.Model(&model.Forward{}).Where("tunnel_id = 0 AND page_group_id = ?", group.ID).Count(&count).Error
				return count, err
			}
		}
		err := tx.Table("forward AS f").
			Joins("JOIN forward_port AS fp ON fp.forward_id = f.id").
			Where("f.tunnel_id = 0 AND (f.page_group_id = ? OR (f.page_group_id = 0 AND fp.node_id = ?))", group.ID, group.EntryNodeID).
			Distinct("f.id").Count(&count).Error
		return count, err
	}
	if group.Protocol != "" {
		var otherCount int64
		_ = tx.Model(&model.ForwardPageGroup{}).
			Where("kind = ? AND tunnel_id = ? AND id <> ?", ForwardPageGroupTunnel, group.TunnelID, group.ID).
			Count(&otherCount).Error
		if otherCount > 0 {
			err := tx.Model(&model.Forward{}).Where("tunnel_id = ? AND page_group_id = ?", group.TunnelID, group.ID).Count(&count).Error
			return count, err
		}
	}
	err := tx.Model(&model.Forward{}).
		Where("tunnel_id = ? AND (page_group_id = ? OR page_group_id = 0)", group.TunnelID, group.ID).
		Count(&count).Error
	return count, err
}

func (r *Repository) DeleteForwardPageGroup(id int64) error {
	if r == nil || r.db == nil {
		return errors.New("repository not initialized")
	}
	return r.db.Transaction(func(tx *gorm.DB) error {
		var group model.ForwardPageGroup
		if err := tx.Where("id = ?", id).First(&group).Error; err != nil {
			return err
		}
		count, err := countForwardPageGroupBusinesses(tx, &group)
		if err != nil {
			return err
		}
		if count > 0 {
			return ErrForwardPageGroupNotEmpty
		}
		return tx.Delete(&group).Error
	})
}

func (r *Repository) ValidateForwardPageGroup(id int64, kind string, identityID int64) error {
	group, err := r.GetForwardPageGroup(id)
	if err != nil {
		return err
	}
	if group == nil {
		return gorm.ErrRecordNotFound
	}
	kind = strings.TrimSpace(kind)
	if group.Kind != kind {
		return errors.New("forward page group kind mismatch")
	}
	if kind == ForwardPageGroupSingle && group.EntryNodeID != identityID {
		return errors.New("forward entry node does not belong to group")
	}
	if kind == ForwardPageGroupTunnel && group.TunnelID != identityID {
		return errors.New("forward tunnel does not belong to group")
	}
	return nil
}

func (r *Repository) ListForwardPageGroups(kind string) ([]ForwardPageGroupView, error) {
	if r == nil || r.db == nil {
		return nil, errors.New("repository not initialized")
	}
	kind = strings.ToLower(strings.TrimSpace(kind))
	if kind != ForwardPageGroupSingle && kind != ForwardPageGroupTunnel {
		return nil, errors.New("unsupported forward page group kind")
	}
	var groups []model.ForwardPageGroup
	if err := r.db.Where("kind = ?", kind).Order("id ASC").Find(&groups).Error; err != nil {
		return nil, err
	}
	views := make([]ForwardPageGroupView, 0, len(groups))
	for i := range groups {
		group := groups[i]
		view := ForwardPageGroupView{
			ID: group.ID, Kind: group.Kind, Name: group.Name,
			EntryNodeID: group.EntryNodeID, TunnelID: group.TunnelID,
			Protocol:    group.Protocol,
			CreatedTime: group.CreatedTime, UpdatedTime: group.UpdatedTime,
		}
		count, err := countForwardPageGroupBusinesses(r.db, &group)
		if err != nil {
			return nil, err
		}
		view.BusinessCount = count
		if group.Kind == ForwardPageGroupSingle {
			var node model.Node
			if err := r.db.Select("id", "name", "status").Where("id = ?", group.EntryNodeID).First(&node).Error; err == nil {
				view.EntryNodeName = node.Name
				view.Status = node.Status
			}
		} else {
			var tunnel model.Tunnel
			if err := r.db.Select("id", "status").Where("id = ?", group.TunnelID).First(&tunnel).Error; err == nil {
				view.Status = tunnel.Status
			}
			var chains []model.ChainTunnel
			if err := r.db.Where("tunnel_id = ?", group.TunnelID).Order("chain_type ASC, inx ASC, id ASC").Find(&chains).Error; err != nil {
				return nil, err
			}
			for _, chain := range chains {
				if chain.ChainType == "1" && view.EntryNodeID == 0 {
					view.EntryNodeID = chain.NodeID
				}
				if (chain.ChainType == "2" || chain.ChainType == "3") && view.IXNodeID == 0 {
					view.IXNodeID = chain.NodeID
				}
			}
			ids := []int64{view.EntryNodeID, view.IXNodeID}
			var nodes []model.Node
			if err := r.db.Select("id", "name").Where("id IN ?", ids).Find(&nodes).Error; err == nil {
				for _, node := range nodes {
					if node.ID == view.EntryNodeID {
						view.EntryNodeName = node.Name
					}
					if node.ID == view.IXNodeID {
						view.IXNodeName = node.Name
					}
				}
			}
		}
		views = append(views, view)
	}
	return views, nil
}

func backfillForwardPageGroups(db *gorm.DB, now int64) error {
	if db == nil || !db.Migrator().HasTable(&model.ForwardPageGroup{}) {
		return nil
	}
	type directIdentity struct {
		NodeID int64
		Name   string
	}
	var direct []directIdentity
	if err := db.Table("forward AS f").
		Select("DISTINCT fp.node_id AS node_id, n.name AS name").
		Joins("JOIN forward_port AS fp ON fp.forward_id = f.id").
		Joins("JOIN node AS n ON n.id = fp.node_id").
		Where("f.tunnel_id = 0").Scan(&direct).Error; err != nil {
		return fmt.Errorf("backfill direct forward groups: %w", err)
	}
	for _, item := range direct {
		group := model.ForwardPageGroup{Kind: ForwardPageGroupSingle, Name: item.Name, EntryNodeID: item.NodeID, CreatedTime: now, UpdatedTime: now}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&group).Error; err != nil {
			return err
		}
	}
	type tunnelIdentity struct {
		TunnelID int64
		Name     string
	}
	var tunnels []tunnelIdentity
	if err := db.Table("forward AS f").
		Select("DISTINCT f.tunnel_id AS tunnel_id, t.name AS name").
		Joins("JOIN tunnel AS t ON t.id = f.tunnel_id").
		Where("f.tunnel_id > 0").Scan(&tunnels).Error; err != nil {
		return fmt.Errorf("backfill tunnel forward groups: %w", err)
	}
	for _, item := range tunnels {
		group := model.ForwardPageGroup{Kind: ForwardPageGroupTunnel, Name: item.Name, TunnelID: item.TunnelID, CreatedTime: now, UpdatedTime: now}
		if err := db.Clauses(clause.OnConflict{DoNothing: true}).Create(&group).Error; err != nil {
			return err
		}
	}
	return nil
}

// CountTunnelDependencies returns the exact count of business groups and forwards referencing a tunnel.
func (r *Repository) CountTunnelDependencies(tunnelID int64) (groupCount int64, forwardCount int64, groupNames []string, err error) {
	if r == nil || r.db == nil {
		return 0, 0, nil, errors.New("repository not initialized")
	}
	if tunnelID <= 0 {
		return 0, 0, nil, nil
	}
	if err := r.db.Model(&model.Forward{}).Where("tunnel_id = ?", tunnelID).Count(&forwardCount).Error; err != nil {
		return 0, 0, nil, err
	}
	if r.db.Migrator().HasTable(&model.ForwardPageGroup{}) {
		var groups []model.ForwardPageGroup
		if err := r.db.Where("kind = ? AND tunnel_id = ?", ForwardPageGroupTunnel, tunnelID).Order("id ASC").Find(&groups).Error; err != nil {
			return 0, 0, nil, err
		}
		groupCount = int64(len(groups))
		for _, g := range groups {
			groupNames = append(groupNames, g.Name)
		}
	}
	return groupCount, forwardCount, groupNames, nil
}
