package repo

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
)

// NodePortResolution captures the authoritative, unified view of allocatable ports
// for a single node (covering NAT IX pools, non-NAT public IX, entry, and landing nodes).
type NodePortResolution struct {
	Node             model.Node
	HasAnyNATPool    bool
	ActiveNATPools   []model.IXPortPool
	SSHReserved      map[int]bool
	AllowedPorts     []int
	AllowedSet       map[int]bool
	AvailablePorts   []int
	AvailableSet     map[int]bool
	OccupiedPorts    []int
	ExcludedPorts    []int
	ResourceByPub    map[int]model.IXPortResource
	ResourceByInt    map[int]model.IXPortResource
	AnyResByPub      map[int]model.IXPortResource
	DisplayRange     string
	AvailablePreview string
	OccupiedPreview  string
	NATStatusNotice  string
}

// NodePortResolveOptions controls protocol/purpose filtering when resolving ports.
type NodePortResolveOptions struct {
	ExcludeForwardID int64
	ExcludeTunnelID  int64
	ExcludeSelfSpeed bool // allow keeping the node's own current speedtest_port
	RequireTCP       bool
	RequireUDP       bool
	RequireSymmetric bool // reject asymmetric NAT (public_port != internal_port) for single-port protocols (tunnel/speedtest)
	MinPort          int  // optional lower bound (e.g. 1024 for speedtest, AutoEntryPortMin for non-NAT entry auto-pick)
	ForAutoPick      bool
}

// FormatPortListSummary compresses a sorted/unsorted list of ports into concise Chinese/range notation.
// Example: [34701..34798] -> "34701-34798"; [56661,56665,56667,56668] -> "56661、56665、56667、56668".
func FormatPortListSummary(ports []int, maxSegments int) string {
	if len(ports) == 0 {
		return ""
	}
	cp := make([]int, 0, len(ports))
	seen := make(map[int]bool, len(ports))
	for _, p := range ports {
		if p <= 0 || seen[p] {
			continue
		}
		seen[p] = true
		cp = append(cp, p)
	}
	if len(cp) == 0 {
		return ""
	}
	sort.Ints(cp)
	var segs []string
	start := cp[0]
	prev := cp[0]
	flush := func(s, e int) {
		if s == e {
			segs = append(segs, fmt.Sprintf("%d", s))
		} else if e == s+1 {
			segs = append(segs, fmt.Sprintf("%d", s), fmt.Sprintf("%d", e))
		} else {
			segs = append(segs, fmt.Sprintf("%d-%d", s, e))
		}
	}
	for i := 1; i < len(cp); i++ {
		if cp[i] == prev+1 {
			prev = cp[i]
			continue
		}
		flush(start, prev)
		start = cp[i]
		prev = cp[i]
	}
	flush(start, prev)
	if maxSegments > 0 && len(segs) > maxSegments {
		return strings.Join(segs[:maxSegments], "、") + fmt.Sprintf(" 等共 %d 个端口", len(cp))
	}
	return strings.Join(segs, "、")
}

// expandPortsAcrossNATResourcesTx ensures that if either side of an asymmetric NAT resource
// (public_port != internal_port) is occupied, BOTH ports are marked occupied to prevent double-allocation.
func (r *Repository) expandPortsAcrossNATResourcesTx(tx *gorm.DB, nodeID int64, used map[int]bool) error {
	if tx == nil || nodeID <= 0 || len(used) == 0 {
		return nil
	}
	var resources []model.IXPortResource
	if err := tx.Select("public_port, internal_port").
		Where("node_id = ? AND public_port > 0 AND internal_port > 0 AND public_port <> internal_port", nodeID).
		Find(&resources).Error; err != nil {
		return err
	}
	for _, res := range resources {
		if used[res.PublicPort] || used[res.InternalPort] {
			used[res.PublicPort] = true
			used[res.InternalPort] = true
		}
	}
	return nil
}

// nodeSSHReservedPortsTx returns all known SSH management ports for a node (22 + node_ssh_config.port).
func (r *Repository) nodeSSHReservedPortsTx(tx *gorm.DB, nodeID int64) (map[int]bool, error) {
	sshPorts := map[int]bool{22: true}
	var sshCfg model.NodeSSHConfig
	err := tx.Where("node_id = ?", nodeID).First(&sshCfg).Error
	if err == nil && sshCfg.Port > 0 && sshCfg.Port <= 65535 {
		sshPorts[sshCfg.Port] = true
	} else if err != nil && !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, err
	}
	return sshPorts, nil
}

// ResolveNodeAllocatablePortsTx computes the unified allocatable port set for a node inside tx.
// Key invariants:
// 1. Distinguishes NAT-constrained IX (HasAnyNATPool == true) from non-NAT public IX (HasAnyNATPool == false).
// 2. When HasAnyNATPool == true, NEVER falls back to node.Port if all NAT pools are disabled/unverified/exhausted.
// 3. Iterates ALL active NAT pools (deduplicated) instead of only the first pool.
// 4. Intersects NAT pool resources with node.Port when node.Port is non-empty and valid, so permissions never silently expand.
// 5. Does NOT impose AutoEntryPortMin (10000) on NAT IX resources (low NAT pools such as 5000-5099 work cleanly).
func (r *Repository) ResolveNodeAllocatablePortsTx(tx *gorm.DB, nodeID int64, opts NodePortResolveOptions) (*NodePortResolution, error) {
	if tx == nil {
		return nil, errors.New("database unavailable")
	}
	if nodeID <= 0 {
		return nil, errors.New("节点不存在")
	}
	var node model.Node
	if err := tx.Where("id = ?", nodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return nil, errors.New("节点不存在")
		}
		return nil, err
	}

	sshPorts, err := r.nodeSSHReservedPortsTx(tx, nodeID)
	if err != nil {
		return nil, err
	}

	used, err := r.usedPortSetTx(tx, nodeID, opts.ExcludeForwardID, opts.ExcludeTunnelID)
	if err != nil {
		return nil, err
	}
	if opts.ExcludeSelfSpeed && node.SpeedtestPort > 0 {
		// Recompute cleanly without speedtest_port if caller explicitly allows keeping current speedtest_port,
		// while still preserving any other occupant (tunnel/lease/forward/observation) on that port!
		delete(used, node.SpeedtestPort)
		// Check if any OTHER source besides speedtest_port uses node.SpeedtestPort
		usedNoSelf, uErr := r.usedPortSetWithoutSpeedtestTx(tx, nodeID, opts.ExcludeForwardID, opts.ExcludeTunnelID)
		if uErr == nil {
			used = usedNoSelf
		}
	}
	for sp := range sshPorts {
		used[sp] = true
	}
	if err := r.expandPortsAcrossNATResourcesTx(tx, nodeID, used); err != nil {
		return nil, err
	}

	var allNATPools []model.IXPortPool
	if err := tx.Where("node_id = ? AND kind = ?", nodeID, IXPoolKindNAT).Order("id ASC").Find(&allNATPools).Error; err != nil {
		return nil, err
	}
	var orphanNATResources int64
	if len(allNATPools) == 0 {
		// Only count resources as orphan NAT residue when they do NOT belong to a valid kind='full' pool on the same node.
		if err := tx.Model(&model.IXPortResource{}).
			Where("node_id = ? AND pool_id > 0 AND excluded = ? AND pool_id NOT IN (SELECT id FROM ix_port_pool WHERE node_id = ? AND LOWER(TRIM(kind)) = ?)", nodeID, false, nodeID, IXPoolKindFull).
			Count(&orphanNATResources).Error; err != nil {
			return nil, err
		}
	}

	natManaged, err := r.isNodeNATManagedTx(tx, nodeID)
	if err != nil {
		return nil, err
	}

	res := &NodePortResolution{
		Node:          node,
		HasAnyNATPool: len(allNATPools) > 0 || orphanNATResources > 0 || natManaged,
		SSHReserved:   sshPorts,
		AllowedSet:    make(map[int]bool),
		AvailableSet:  make(map[int]bool),
		ResourceByPub: make(map[int]model.IXPortResource),
		ResourceByInt: make(map[int]model.IXPortResource),
		AnyResByPub:   make(map[int]model.IXPortResource),
	}

	var activePoolIDs []int64
	for _, p := range allNATPools {
		if p.Status == 1 {
			res.ActiveNATPools = append(res.ActiveNATPools, p)
			activePoolIDs = append(activePoolIDs, p.ID)
		}
	}

	nodePortSpec := strings.TrimSpace(node.Port)
	hasNodePortSpec := node.IsRemote != 1 && nodePortSpec != "" && len(ParsePortRangeSegments(nodePortSpec)) > 0

	if res.HasAnyNATPool {
		if len(activePoolIDs) == 0 {
			if len(allNATPools) == 0 && orphanNATResources > 0 {
				res.NATStatusNotice = fmt.Sprintf("当前 IX 节点（%s）存在未归属有效端口池的 NAT 映射残留，已阻止回退至通用端口范围，请先核查 IX 端口池配置", node.Name)
			} else if len(allNATPools) == 0 && natManaged {
				res.NATStatusNotice = fmt.Sprintf("当前 IX 节点（%s）已启用 NAT 端口池模式，但当前暂无有效 NAT 端口池，已禁止回退至主机通用端口范围；请重新创建 NAT 端口池，或在无业务依赖时删除该主机或切换角色", node.Name)
			} else {
				res.NATStatusNotice = fmt.Sprintf("当前 IX 节点（%s）已配置 NAT 端口池但全部处于停用状态，没有符合条件的可用映射端口", node.Name)
			}
			return res, nil
		}
		var allResources []model.IXPortResource
		if err := tx.Where("pool_id IN ?", activePoolIDs).Order("public_port ASC, id ASC").Find(&allResources).Error; err != nil {
			return nil, err
		}
		seenExcluded := map[int]bool{}
		seenAllowed := map[int]bool{}
		for _, item := range allResources {
			if item.PublicPort <= 0 || item.PublicPort > 65535 {
				continue
			}
			// Keep best resource record in AnyResByPub (prefer non-excluded verified)
			if prev, exists := res.AnyResByPub[item.PublicPort]; !exists ||
				(prev.Excluded && !item.Excluded) ||
				(prev.VerificationStatus != "verified" && item.VerificationStatus == "verified") {
				res.AnyResByPub[item.PublicPort] = item
			}
			if item.Excluded {
				if !seenExcluded[item.PublicPort] {
					seenExcluded[item.PublicPort] = true
					res.ExcludedPorts = append(res.ExcludedPorts, item.PublicPort)
				}
				if strings.Contains(strings.ToUpper(item.ReservedReason), "SSH") {
					res.SSHReserved[item.PublicPort] = true
				}
				continue
			}
			if item.VerificationStatus != "verified" {
				continue
			}
			if opts.RequireTCP && !item.TCPMapped {
				continue
			}
			if opts.RequireUDP && !item.UDPMapped {
				continue
			}
			// Enforce non-expanding intersection with node.Port when node.Port is configured
			if hasNodePortSpec && !IsPortInRangeSpec(nodePortSpec, item.PublicPort) {
				continue
			}
			if opts.MinPort > 0 && item.PublicPort < opts.MinPort {
				continue
			}
			if seenAllowed[item.PublicPort] {
				continue
			}
			seenAllowed[item.PublicPort] = true
			res.ResourceByPub[item.PublicPort] = item
			if item.InternalPort > 0 {
				res.ResourceByInt[item.InternalPort] = item
			}
			res.AllowedPorts = append(res.AllowedPorts, item.PublicPort)
			res.AllowedSet[item.PublicPort] = true

			if opts.RequireSymmetric && item.PublicPort != item.InternalPort {
				continue
			}
			isUsed := used[item.PublicPort] || (item.InternalPort > 0 && used[item.InternalPort])
			if isUsed {
				res.OccupiedPorts = append(res.OccupiedPorts, item.PublicPort)
				continue
			}
			res.AvailablePorts = append(res.AvailablePorts, item.PublicPort)
			res.AvailableSet[item.PublicPort] = true
		}

		sort.Ints(res.AllowedPorts)
		sort.Ints(res.AvailablePorts)
		sort.Ints(res.OccupiedPorts)
		sort.Ints(res.ExcludedPorts)
		res.DisplayRange = FormatPortListSummary(res.AllowedPorts, 6)
		res.AvailablePreview = FormatPortListSummary(res.AvailablePorts, 6)
		res.OccupiedPreview = FormatPortListSummary(res.OccupiedPorts, 6)

		if len(res.AllowedPorts) == 0 {
			res.NATStatusNotice = fmt.Sprintf("当前 IX 节点（%s）没有符合条件的已核验 NAT 映射端口", node.Name)
		} else if len(res.AvailablePorts) == 0 {
			res.NATStatusNotice = fmt.Sprintf("当前 IX 节点（%s）NAT 映射端口已全部占用或保留（允许范围：%s）", node.Name, res.DisplayRange)
		}
		return res, nil
	}

	// Non-NAT node (public IX without NAT pool, entry node, or landing node)
	spec := nodePortSpec
	if spec == "" {
		if node.IsRemote == 1 {
			spec = "1000-65535"
		} else if IsLandingNodeRole(node.Role) {
			spec = "10001-65535"
		}
	}
	candidates := parsePortRangeSpec(spec)
	minBound := opts.MinPort
	if opts.ForAutoPick && minBound == 0 {
		// Entry / landing / non-IX nodes keep AutoEntryPortMin=10000;
		// non-NAT public IX with explicit low port range is allowed >= 1024.
		if strings.EqualFold(strings.TrimSpace(node.Role), NodeRoleIX) {
			minBound = 1024
		} else {
			minBound = AutoEntryPortMin
		}
	}
	for _, p := range candidates {
		if p < 1 || p > 65535 {
			continue
		}
		res.AllowedPorts = append(res.AllowedPorts, p)
		res.AllowedSet[p] = true
		if used[p] {
			res.OccupiedPorts = append(res.OccupiedPorts, p)
			continue
		}
		if minBound > 0 && p < minBound {
			continue
		}
		res.AvailablePorts = append(res.AvailablePorts, p)
		res.AvailableSet[p] = true
	}
	res.DisplayRange = spec
	if len(res.AvailablePorts) <= 12 {
		res.AvailablePreview = FormatPortListSummary(res.AvailablePorts, 6)
	}
	if len(res.OccupiedPorts) <= 12 {
		res.OccupiedPreview = FormatPortListSummary(res.OccupiedPorts, 6)
	}
	return res, nil
}

// usedPortSetWithoutSpeedtestTx mirrors usedPortSetTx except omitting node.speedtest_port,
// used when validating whether a node can retain its own existing speedtest_port.
func (r *Repository) usedPortSetWithoutSpeedtestTx(tx *gorm.DB, nodeID, excludeForwardID, excludeTunnelID int64, excludeRuntimeIDs ...int64) (map[int]bool, error) {
	used := map[int]bool{22: true}
	var ports []int
	if err := tx.Model(&model.ForwardPort{}).Where("node_id = ? AND forward_id <> ?", nodeID, excludeForwardID).Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	query := tx.Model(&model.ChainTunnel{}).Where("node_id = ? AND port > 0", nodeID)
	if excludeTunnelID > 0 {
		query = query.Where("tunnel_id <> ?", excludeTunnelID)
	}
	if err := query.Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	runtimeQuery := tx.Model(&model.PeerShareRuntime{}).Where("node_id = ? AND (status = 1 OR release_pending <> 0) AND port > 0", nodeID)
	if len(excludeRuntimeIDs) > 0 {
		runtimeQuery = runtimeQuery.Where("id <> ?", excludeRuntimeIDs[0])
	}
	if err := runtimeQuery.Pluck("port", &ports).Error; err != nil {
		return nil, err
	}
	for _, p := range ports {
		used[p] = true
	}
	pending, err := r.PendingTunnelCleanupPortsTx(tx, nodeID, excludeTunnelID)
	if err != nil {
		return nil, err
	}
	for _, p := range pending {
		used[p] = true
	}
	var ixLeasePorts []int
	if err := tx.Model(&model.IXPortLease{}).
		Where("node_id = ? AND state IN ? AND internal_port > 0", nodeID, []string{"active", "releasing", "pending_release"}).
		Pluck("internal_port", &ixLeasePorts).Error; err != nil {
		return nil, err
	}
	for _, p := range ixLeasePorts {
		used[p] = true
	}
	var excludedResources []model.IXPortResource
	if err := tx.Select("internal_port, public_port").
		Where("node_id = ? AND excluded = ?", nodeID, true).
		Find(&excludedResources).Error; err != nil {
		return nil, err
	}
	for _, res := range excludedResources {
		if res.InternalPort > 0 {
			used[res.InternalPort] = true
		}
		if res.PublicPort > 0 {
			used[res.PublicPort] = true
		}
	}
	var observedPorts []int
	if err := tx.Model(&model.IXPortObservation{}).
		Where("node_id = ? AND state IN ? AND internal_port > 0", nodeID, []string{"listening", "in_use", "conflict"}).
		Pluck("internal_port", &observedPorts).Error; err != nil {
		return nil, err
	}
	for _, p := range observedPorts {
		used[p] = true
	}
	if sshPorts, err := r.nodeSSHReservedPortsTx(tx, nodeID); err == nil {
		for sp := range sshPorts {
			used[sp] = true
		}
	}
	if err := r.expandPortsAcrossNATResourcesTx(tx, nodeID, used); err != nil {
		return nil, err
	}
	return used, nil
}
