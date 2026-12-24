package repo

import (
	"errors"
	"fmt"
	"sort"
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
	Kind             string `json:"kind"`
	HasNatPool       bool   `json:"hasNatPool"`
	RangeStart       int    `json:"rangeStart"`
	RangeEnd         int    `json:"rangeEnd"`
	Total            int    `json:"total"`
	Used             int    `json:"used"`
	Available        int    `json:"available"`
	Excluded         int    `json:"excluded"`
	SpeedtestPort    int    `json:"speedtestPort"`
	DisplayRange     string `json:"displayRange,omitempty"`
	AvailablePreview string `json:"availablePreview,omitempty"`
	OccupiedPreview  string `json:"occupiedPreview,omitempty"`
	SSHPorts         []int  `json:"sshPorts,omitempty"`
	NATStatusNotice  string `json:"natStatusNotice,omitempty"`
}

func (r *Repository) GetNodePortUsageSummary(nodeID int64) NodePortUsageSummary {
	out := NodePortUsageSummary{Kind: "full"}
	if r == nil || r.db == nil || nodeID <= 0 {
		return out
	}
	resolved, err := r.ResolveNodeAllocatablePortsTx(r.db, nodeID, NodePortResolveOptions{
		RequireTCP:       true,
		RequireSymmetric: true,
	})
	if err != nil || resolved == nil {
		return out
	}
	out.SpeedtestPort = resolved.Node.SpeedtestPort
	out.HasNatPool = resolved.HasAnyNATPool
	out.DisplayRange = resolved.DisplayRange
	out.AvailablePreview = resolved.AvailablePreview
	out.OccupiedPreview = resolved.OccupiedPreview
	out.NATStatusNotice = resolved.NATStatusNotice

	sshList := make([]int, 0, len(resolved.SSHReserved))
	for sp := range resolved.SSHReserved {
		if sp != 22 || !resolved.HasAnyNATPool {
			sshList = append(sshList, sp)
		}
	}
	sort.Ints(sshList)
	out.SSHPorts = sshList

	if resolved.HasAnyNATPool {
		out.Kind = IXPoolKindNAT
		out.Excluded = len(resolved.ExcludedPorts)
		out.Total = len(resolved.AllowedPorts)
		out.Used = len(resolved.OccupiedPorts)
		out.Available = len(resolved.AvailablePorts)
		if len(resolved.AllowedPorts) > 0 {
			out.RangeStart = resolved.AllowedPorts[0]
			out.RangeEnd = resolved.AllowedPorts[len(resolved.AllowedPorts)-1]
		} else if len(resolved.ActiveNATPools) > 0 {
			out.RangeStart = resolved.ActiveNATPools[0].RangeStart
			out.RangeEnd = resolved.ActiveNATPools[len(resolved.ActiveNATPools)-1].RangeEnd
		}
		return out
	}

	out.Kind = "full"
	out.Total = len(resolved.AllowedPorts)
	out.Used = len(resolved.OccupiedPorts)
	out.Available = len(resolved.AvailablePorts)
	if len(resolved.AllowedPorts) > 0 {
		out.RangeStart = resolved.AllowedPorts[0]
		out.RangeEnd = resolved.AllowedPorts[len(resolved.AllowedPorts)-1]
	}
	return out
}

func validateManualSpeedtestPort(tx *gorm.DB, resolved *NodePortResolution, requestedPort int) error {
	if requestedPort < 1024 || requestedPort > 65535 {
		return errors.New("测速专用端口必须在 1024-65535 之间（不允许占用系统保留端口）")
	}
	if resolved.HasAnyNATPool {
		if rawRes, exists := resolved.AnyResByPub[requestedPort]; exists && rawRes.Excluded {
			reason := strings.TrimSpace(rawRes.ReservedReason)
			if reason != "" {
				return fmt.Errorf("端口 %d 为排除/保留端口 (%s)，不可用于测速", requestedPort, reason)
			}
			return fmt.Errorf("端口 %d 为排除/保留端口，不可用于测速", requestedPort)
		}
	}
	if resolved.SSHReserved[requestedPort] {
		return fmt.Errorf("端口 %d 为 SSH 管理端口，不可用作测速专用端口", requestedPort)
	}
	if resolved.HasAnyNATPool {
		if len(resolved.ActiveNATPools) == 0 {
			return errors.New(resolved.NATStatusNotice)
		}
		// Reject internal port of an asymmetric NAT resource cleanly
		var asymInt model.IXPortResource
		if err := tx.Where("node_id = ? AND internal_port = ? AND public_port <> internal_port", resolved.Node.ID, requestedPort).First(&asymInt).Error; err == nil {
			return fmt.Errorf("端口 %d 为非对称 NAT 映射的内网端口（公网 %d -> 内网 %d），当前测速仅支持同口 NAT 映射", requestedPort, asymInt.PublicPort, asymInt.InternalPort)
		}
		rawRes, exists := resolved.AnyResByPub[requestedPort]
		if !exists {
			if resolved.DisplayRange != "" {
				return fmt.Errorf("端口 %d 不在已登记的 NAT 授权端口资源中（允许范围：%s）", requestedPort, resolved.DisplayRange)
			}
			return fmt.Errorf("端口 %d 不在已登记的 NAT 授权端口资源中", requestedPort)
		}
		if rawRes.Excluded {
			reason := strings.TrimSpace(rawRes.ReservedReason)
			if reason != "" {
				return fmt.Errorf("端口 %d 为排除/保留端口 (%s)，不可用于测速", requestedPort, reason)
			}
			return fmt.Errorf("端口 %d 为排除/保留端口，不可用于测速", requestedPort)
		}
		if rawRes.VerificationStatus != "verified" || !rawRes.TCPMapped {
			return fmt.Errorf("端口 %d 尚未通过 TCP NAT 映射校验，不可用于测速", requestedPort)
		}
		if rawRes.PublicPort != rawRes.InternalPort {
			return fmt.Errorf("端口 %d 为非对称 NAT 映射（公网 %d -> 内网 %d），当前原生 TCP 测速仅支持同口 NAT 映射，请选择公网与内网一致的端口", requestedPort, rawRes.PublicPort, rawRes.InternalPort)
		}
		spec := strings.TrimSpace(resolved.Node.Port)
		if spec != "" && len(ParsePortRangeSegments(spec)) > 0 && !IsPortInRangeSpec(spec, requestedPort) {
			return fmt.Errorf("端口 %d 不在该主机允许的端口范围内 (%s)", requestedPort, spec)
		}
		if !resolved.AvailableSet[requestedPort] {
			return fmt.Errorf("端口 %d 已被现有业务、租约或外部进程占用", requestedPort)
		}
		return nil
	}
	spec := strings.TrimSpace(resolved.Node.Port)
	if spec != "" && !IsPortInRangeSpec(spec, requestedPort) {
		return fmt.Errorf("端口 %d 不在该主机允许的端口范围内 (%s)", requestedPort, spec)
	}
	if !resolved.AvailableSet[requestedPort] {
		return fmt.Errorf("端口 %d 已被现有业务、租约或外部进程占用", requestedPort)
	}
	return nil
}

// ConfigureNodeSpeedtestPort validates and updates a node's dedicated speedtest port.
// mode: "auto", "manual", or "clear".
// liveBusyCheck runs strictly OUTSIDE any SQLite write transaction lock, followed by a short
// atomic write transaction that re-verifies fresh DB occupancy to prevent race conditions.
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
	if mode != "manual" && mode != "auto" {
		return 0, errors.New("无效的测速端口配置模式（仅支持 auto / manual / clear）")
	}

	resolveOpts := NodePortResolveOptions{
		ExcludeSelfSpeed: true,
		RequireTCP:       true,
		RequireSymmetric: true,
		MinPort:          1024,
		ForAutoPick:      mode == "auto",
	}

	// Step 1: Read-only candidate resolution (NO SQLite write lock acquired).
	readResolved, err := r.ResolveNodeAllocatablePortsTx(r.db, nodeID, resolveOpts)
	if err != nil {
		return 0, err
	}

	var candidates []int
	switch mode {
	case "manual":
		if err := validateManualSpeedtestPort(r.db, readResolved, requestedPort); err != nil {
			return 0, err
		}
		candidates = []int{requestedPort}
	case "auto":
		if readResolved.HasAnyNATPool && len(readResolved.ActiveNATPools) == 0 {
			return 0, errors.New(readResolved.NATStatusNotice)
		}
		if len(readResolved.AvailablePorts) == 0 {
			if readResolved.HasAnyNATPool && readResolved.NATStatusNotice != "" {
				return 0, errors.New(readResolved.NATStatusNotice)
			}
			return 0, errors.New("当前主机没有可用的空闲端口分配为测速专用端口（所有候选端口均已被占用或排除）")
		}
		if readResolved.HasAnyNATPool {
			// Traverse ALL active NAT pools descending (prefer top end of pool such as 34799/11988/56668)
			candidates = make([]int, len(readResolved.AvailablePorts))
			for i, p := range readResolved.AvailablePorts {
				candidates[len(readResolved.AvailablePorts)-1-i] = p
			}
		} else {
			avail := readResolved.AvailablePorts
			if len(avail) > 32 {
				order, oerr := randomPortOrder(0, len(avail)-1)
				if oerr == nil {
					candidates = make([]int, 0, 32)
					for i := 0; i < 32 && i < len(order); i++ {
						candidates = append(candidates, avail[order[i]])
					}
				} else {
					candidates = append([]int(nil), avail[:32]...)
				}
			} else {
				candidates = append([]int(nil), avail...)
			}
		}
	}

	// Step 2: Optional remote PortProbe executed strictly OUTSIDE any DB write lock!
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

	probedFree := make([]int, 0, len(candidates))
	for _, p := range candidates {
		if liveBusy != nil && liveBusy[p] {
			if mode == "manual" {
				return 0, fmt.Errorf("端口 %d 当前已被主机上的其他进程实时监听占用，请选择其他空闲端口", p)
			}
			continue
		}
		probedFree = append(probedFree, p)
	}
	if len(probedFree) == 0 {
		return 0, errors.New("候选端口均已被主机上其他进程实时占用，请手动指定空闲端口或释放端口")
	}

	// Step 3: Short atomic write transaction with fresh occupancy re-verification.
	var chosen int
	err = r.db.Transaction(func(tx *gorm.DB) error {
		if err := r.LockPortNodesTx(tx, []int64{nodeID}); err != nil {
			return err
		}
		fresh, rErr := r.ResolveNodeAllocatablePortsTx(tx, nodeID, resolveOpts)
		if rErr != nil {
			return rErr
		}
		if mode == "manual" {
			if err := validateManualSpeedtestPort(tx, fresh, requestedPort); err != nil {
				return err
			}
			chosen = requestedPort
		} else {
			for _, p := range probedFree {
				if fresh.AvailableSet[p] {
					chosen = p
					break
				}
			}
			if chosen == 0 {
				return errors.New("候选端口在并发操作中已被占用，请重试或手动指定空闲端口")
			}
		}
		now := time.Now().UnixMilli()
		return tx.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]interface{}{
			"speedtest_port": chosen,
			"updated_time":   now,
		}).Error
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
