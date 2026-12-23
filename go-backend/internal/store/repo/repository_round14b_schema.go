package repo

import (
	"errors"
	"fmt"
	"strings"
	"time"

	"go-backend/internal/store/model"

	"gorm.io/gorm"
)

const round14BSchemaFlavorKey = "schema_21_flavor"
const round14BSchemaFlavorVal = "round14b-speedtest-only"

// migrateRound14BSchema applies minimal Round 14B Schema 21 changes (speedtest_port + egress_ip ONLY)
// and explicitly blocks incompatible archived schemas containing cancelled node_takeover_task tables.
func migrateRound14BSchema(db *gorm.DB) error {
	if db == nil {
		return nil
	}
	if db.Migrator().HasTable("node_takeover_task") {
		return errors.New("incompatible schema 21 detected: database contains archived node_takeover_task table; restore from Pre-Round14 Schema 20 baseline before running Round 14B")
	}
	if db.Migrator().HasTable(&model.Node{}) {
		cols := []struct {
			col   string
			field string
		}{
			{"speedtest_port", "SpeedtestPort"},
			{"egress_ip", "EgressIP"},
		}
		for _, c := range cols {
			if !db.Migrator().HasColumn(&model.Node{}, c.col) {
				if err := db.Migrator().AddColumn(&model.Node{}, c.field); err != nil {
					return fmt.Errorf("add node.%s: %w", c.col, err)
				}
			}
		}
	}
	if db.Migrator().HasTable(&model.ViteConfig{}) {
		now := time.Now().UnixMilli()
		var existing model.ViteConfig
		err := db.Where("name = ?", round14BSchemaFlavorKey).First(&existing).Error
		if err != nil {
			_ = db.Create(&model.ViteConfig{Name: round14BSchemaFlavorKey, Value: round14BSchemaFlavorVal, Time: now}).Error
		} else if existing.Value != round14BSchemaFlavorVal {
			_ = db.Model(&model.ViteConfig{}).Where("name = ?", round14BSchemaFlavorKey).Updates(map[string]interface{}{"value": round14BSchemaFlavorVal, "time": now}).Error
		}
	}
	return nil
}

// NodePortUsageSummary provides accurate per-host port pool & reservation visibility.
type NodePortUsageSummary struct {
	Kind          string `json:"kind"`
	RangeStart    int    `json:"rangeStart"`
	RangeEnd      int    `json:"rangeEnd"`
	Total         int    `json:"total"`
	Used          int    `json:"used"`
	Excluded      int    `json:"excluded"`
	SpeedtestPort int    `json:"speedtestPort"`
}

func (r *Repository) GetNodePortUsageSummary(nodeID int64) NodePortUsageSummary {
	out := NodePortUsageSummary{Kind: "full"}
	if r == nil || r.db == nil || nodeID <= 0 {
		return out
	}
	var node model.Node
	if err := r.db.Select("id, port, role, speedtest_port").Where("id = ?", nodeID).First(&node).Error; err != nil {
		return out
	}
	out.SpeedtestPort = node.SpeedtestPort

	var pool model.IXPortPool
	if err := r.db.Where("node_id = ? AND status = 1", nodeID).Order("id ASC").First(&pool).Error; err == nil {
		out.Kind = pool.Kind
		out.RangeStart = pool.RangeStart
		out.RangeEnd = pool.RangeEnd
		if pool.Kind == IXPoolKindNAT {
			var res []model.IXPortResource
			if err := r.db.Where("pool_id = ?", pool.ID).Find(&res).Error; err == nil {
				usedSet, _ := r.usedPortSetTx(r.db, nodeID, 0, 0)
				for _, item := range res {
					if item.Excluded {
						out.Excluded++
						continue
					}
					if item.VerificationStatus == "verified" && item.TCPMapped {
						out.Total++
						if usedSet[item.InternalPort] {
							out.Used++
						}
					}
				}
				return out
			}
		}
	}
	candidates := parsePortRangeSpec(node.Port)
	out.Total = len(candidates)
	if len(candidates) > 0 {
		out.RangeStart = candidates[0]
		out.RangeEnd = candidates[len(candidates)-1]
	}
	usedSet, _ := r.usedPortSetTx(r.db, nodeID, 0, 0)
	for _, p := range candidates {
		if usedSet[p] {
			out.Used++
		}
	}
	return out
}

// ConfigureNodeSpeedtestPort atomically validates and updates a node's dedicated speedtest port.
// mode: "auto", "manual", or "clear".
// liveBusyCheck is an optional callback to verify the chosen port is not currently bound on the remote host.
func (r *Repository) ConfigureNodeSpeedtestPort(nodeID int64, mode string, requestedPort int, liveBusyCheck func(ports []int) (map[int]bool, error)) (int, error) {
	if r == nil || r.db == nil || nodeID <= 0 {
		return 0, errors.New("节点不存在")
	}
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		if requestedPort > 0 {
			mode = "manual"
		} else {
			mode = "auto"
		}
	}
	if mode == "clear" {
		now := time.Now().UnixMilli()
		if err := r.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"speedtest_port": 0,
			"updated_time":   now,
		}).Error; err != nil {
			return 0, err
		}
		return 0, nil
	}

	// Gather candidates inside a read step so optional remote liveBusyCheck never holds a SQLite write lock.
	var node model.Node
	if err := r.db.Where("id = ?", nodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return 0, errors.New("节点不存在")
		}
		return 0, err
	}
	sshPorts := map[int]bool{22: true}
	var sshCfg model.NodeSSHConfig
	if err := r.db.Where("node_id = ?", nodeID).First(&sshCfg).Error; err == nil && sshCfg.Port > 0 {
		sshPorts[sshCfg.Port] = true
	}

	var natPool *model.IXPortPool
	var pool model.IXPortPool
	if err := r.db.Where("node_id = ? AND kind = ? AND status = 1", nodeID, IXPoolKindNAT).Order("id ASC").First(&pool).Error; err == nil {
		natPool = &pool
	}

	var chosen int
	err := r.db.Transaction(func(tx *gorm.DB) error {
		if err := r.LockPortNodesTx(tx, []int64{nodeID}); err != nil {
			return err
		}
		var current model.Node
		if err := tx.Where("id = ?", nodeID).First(&current).Error; err != nil {
			return err
		}
		used, err := r.usedPortSetTx(tx, nodeID, 0, 0)
		if err != nil {
			return err
		}
		// Allow keeping the node's own existing speedtest port if explicitly requested.
		if current.SpeedtestPort > 0 {
			delete(used, current.SpeedtestPort)
		}
		for sp := range sshPorts {
			used[sp] = true
		}

		isAllowedManual := func(p int) error {
			if p < 1024 || p > 65535 {
				return errors.New("测速专用端口必须在 1024-65535 之间（不允许占用系统保留端口）")
			}
			if sshPorts[p] {
				return fmt.Errorf("端口 %d 为 SSH 管理端口，不可用作测速专用端口", p)
			}
			if natPool != nil || strings.EqualFold(current.Role, "ix") {
				if natPool == nil {
					return errors.New("IX 节点尚未配置可用的 NAT 端口池，请先在 IX 端口管理中配置授权端口范围")
				}
				if p < natPool.RangeStart || p > natPool.RangeEnd {
					return fmt.Errorf("端口 %d 超出该 IX 节点授权 NAT 端口范围 (%d-%d)", p, natPool.RangeStart, natPool.RangeEnd)
				}
				var res model.IXPortResource
				err := tx.Where("pool_id = ? AND public_port = ?", natPool.ID, p).First(&res).Error
				if errors.Is(err, gorm.ErrRecordNotFound) {
					return fmt.Errorf("端口 %d 不在已登记的 NAT 授权端口资源中", p)
				}
				if err != nil {
					return err
				}
				if res.Excluded {
					reason := strings.TrimSpace(res.ReservedReason)
					if reason != "" {
						return fmt.Errorf("端口 %d 为排除/保留端口 (%s)，不可用于测速", p, reason)
					}
					return fmt.Errorf("端口 %d 为排除/保留端口，不可用于测速", p)
				}
				if res.VerificationStatus != "verified" || !res.TCPMapped {
					return fmt.Errorf("端口 %d 尚未通过 TCP NAT 映射校验，不可用于测速", p)
				}
				if used[res.InternalPort] {
					return fmt.Errorf("端口 %d 已被现有业务、租约或外部进程占用", p)
				}
				return nil
			}
			if strings.TrimSpace(current.Port) != "" && !IsPortInRangeSpec(current.Port, p) {
				return fmt.Errorf("端口 %d 不在该主机允许的端口范围内 (%s)", p, strings.TrimSpace(current.Port))
			}
			if used[p] {
				return fmt.Errorf("端口 %d 已被现有业务、租约或外部进程占用", p)
			}
			return nil
		}

		var candidates []int
		switch mode {
		case "manual":
			if err := isAllowedManual(requestedPort); err != nil {
				return err
			}
			candidates = []int{requestedPort}
		case "auto":
			if natPool != nil || strings.EqualFold(current.Role, "ix") {
				if natPool == nil {
					return errors.New("IX 节点尚未配置可用的 NAT 端口池，无法自动分配测速专用端口")
				}
				var res []model.IXPortResource
				if err := tx.Where("pool_id = ? AND excluded = ? AND verification_status = ? AND tcp_mapped = ?", natPool.ID, false, "verified", true).
					Order("public_port DESC, id DESC").Find(&res).Error; err != nil {
					return err
				}
				for _, item := range res {
					if item.PublicPort < 1024 || used[item.InternalPort] || sshPorts[item.PublicPort] {
						continue
					}
					candidates = append(candidates, item.PublicPort)
				}
			} else {
				spec := strings.TrimSpace(current.Port)
				if spec == "" && IsLandingNodeRole(current.Role) {
					spec = "10001-65535"
				}
				allowed := parsePortRangeSpec(spec)
				for _, p := range allowed {
					if p < AutoEntryPortMin || p > AutoEntryPortMax || used[p] || sshPorts[p] {
						continue
					}
					candidates = append(candidates, p)
				}
				if len(candidates) > 32 {
					// Pick from a randomized sample so auto speedtest ports distribute cleanly.
					order, oerr := randomPortOrder(0, len(candidates)-1)
					if oerr == nil {
						sampled := make([]int, 0, 32)
						for i := 0; i < 32 && i < len(order); i++ {
							sampled = append(sampled, candidates[order[i]])
						}
						candidates = sampled
					}
				}
			}
			if len(candidates) == 0 {
				return errors.New("当前主机没有可用的空闲端口分配为测速专用端口（所有候选端口均已被占用或排除）")
			}
		default:
			return errors.New("无效的测速端口配置模式（仅支持 auto / manual / clear）")
		}

		// Optional live listener probe on candidate slice (limit to first 16 candidates for speed).
		probeSlice := candidates
		if len(probeSlice) > 16 {
			probeSlice = probeSlice[:16]
		}
		var liveBusy map[int]bool
		if liveBusyCheck != nil && len(probeSlice) > 0 {
			if busyMap, berr := liveBusyCheck(probeSlice); berr == nil {
				liveBusy = busyMap
			}
		}

		selected := 0
		for _, p := range candidates {
			if liveBusy != nil && liveBusy[p] {
				if mode == "manual" {
					return fmt.Errorf("端口 %d 当前已被主机上的其他进程实时监听占用，请选择其他空闲端口", p)
				}
				continue
			}
			selected = p
			break
		}
		if selected == 0 {
			return errors.New("候选端口均已被主机上其他进程实时占用，请手动指定空闲端口或释放端口")
		}
		now := time.Now().UnixMilli()
		if err := tx.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"speedtest_port": selected,
			"updated_time":   now,
		}).Error; err != nil {
			return err
		}
		chosen = selected
		return nil
	})
	if err != nil {
		return 0, err
	}
	return chosen, nil
}

func (r *Repository) UpdateNodeEgressIP(nodeID int64, egressIP string) error {
	if r == nil || r.db == nil || nodeID <= 0 {
		return nil
	}
	egressIP = strings.TrimSpace(egressIP)
	if egressIP == "" || egressIP == "127.0.0.1" || egressIP == "::1" {
		return nil
	}
	return r.db.Model(&model.Node{}).Where("id = ?", nodeID).Update("egress_ip", egressIP).Error
}
