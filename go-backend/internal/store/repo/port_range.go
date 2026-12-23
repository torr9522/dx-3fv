package repo

import (
	"errors"
	"fmt"
	"sort"
	"strconv"
	"strings"

	"go-backend/internal/store/model"
	"gorm.io/gorm"
)

// PortRangeSegment represents an inclusive port interval [Start, End] within 1..65535.
type PortRangeSegment struct {
	Start int
	End   int
}

// ValidatePortRangeSpec strictly validates a user-supplied node port range string
// such as "10001-65535" or "10001,12000-12005,20000-20002".
func ValidatePortRangeSpec(input string) error {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return errors.New("主机可用端口范围不能为空")
	}
	parts := strings.Split(trimmed, ",")
	if len(parts) > 256 {
		return errors.New("主机可用端口范围分段过多（最多 256 段）")
	}
	validCount := 0
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			return fmt.Errorf("主机可用端口范围格式无效（%s）：存在空分段", trimmed)
		}
		if strings.Contains(part, "-") {
			bounds := strings.Split(part, "-")
			if len(bounds) != 2 {
				return fmt.Errorf("主机可用端口范围格式无效（%s）", part)
			}
			start, err1 := strconv.Atoi(strings.TrimSpace(bounds[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(bounds[1]))
			if err1 != nil || err2 != nil || start < 1 || start > 65535 || end < 1 || end > 65535 {
				return fmt.Errorf("主机可用端口范围必须在 1-65535 之间（%s）", part)
			}
			if start > end {
				return fmt.Errorf("主机可用端口范围起点不能大于终点（%s）", part)
			}
			validCount++
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 || p > 65535 {
			return fmt.Errorf("主机可用端口必须在 1-65535 之间（%s）", part)
		}
		validCount++
	}
	if validCount == 0 {
		return errors.New("主机可用端口范围不能为空")
	}
	return nil
}

// ParsePortRangeSegments parses a node.Port specification into sorted, merged,
// disjoint inclusive intervals clamped to 1..65535.
func ParsePortRangeSegments(input string) []PortRangeSegment {
	trimmed := strings.TrimSpace(input)
	if trimmed == "" {
		return nil
	}
	parts := strings.Split(trimmed, ",")
	segments := make([]PortRangeSegment, 0, len(parts))
	for _, raw := range parts {
		part := strings.TrimSpace(raw)
		if part == "" {
			continue
		}
		if strings.Contains(part, "-") {
			r := strings.SplitN(part, "-", 2)
			if len(r) != 2 {
				continue
			}
			start, err1 := strconv.Atoi(strings.TrimSpace(r[0]))
			end, err2 := strconv.Atoi(strings.TrimSpace(r[1]))
			if err1 != nil || err2 != nil || start <= 0 || end <= 0 {
				continue
			}
			if end < start {
				start, end = end, start
			}
			if start < 1 {
				start = 1
			}
			if end > 65535 {
				end = 65535
			}
			if start <= end {
				segments = append(segments, PortRangeSegment{Start: start, End: end})
			}
			continue
		}
		p, err := strconv.Atoi(part)
		if err != nil || p < 1 || p > 65535 {
			continue
		}
		segments = append(segments, PortRangeSegment{Start: p, End: p})
	}
	if len(segments) <= 1 {
		return segments
	}
	sort.Slice(segments, func(i, j int) bool {
		if segments[i].Start != segments[j].Start {
			return segments[i].Start < segments[j].Start
		}
		return segments[i].End < segments[j].End
	})
	merged := segments[:1]
	for _, seg := range segments[1:] {
		last := &merged[len(merged)-1]
		if seg.Start <= last.End+1 {
			if seg.End > last.End {
				last.End = seg.End
			}
		} else {
			merged = append(merged, seg)
		}
	}
	return merged
}

// IsPortInRangeSpec checks exact membership of port in a node.Port specification,
// accurately rejecting holes in discontinuous ranges (e.g. 10001,12000-12005,20000-20002).
func IsPortInRangeSpec(spec string, port int) bool {
	if port < 1 || port > 65535 {
		return false
	}
	segments := ParsePortRangeSegments(spec)
	if len(segments) == 0 {
		return false
	}
	for _, seg := range segments {
		if port < seg.Start {
			return false
		}
		if port <= seg.End {
			return true
		}
	}
	return false
}

// IntersectPortRangeSegments returns the exact intersection of segments with [minPort, maxPort].
func IntersectPortRangeSegments(segments []PortRangeSegment, minPort, maxPort int) []PortRangeSegment {
	if minPort < 1 {
		minPort = 1
	}
	if maxPort > 65535 {
		maxPort = 65535
	}
	if minPort > maxPort || len(segments) == 0 {
		return nil
	}
	out := make([]PortRangeSegment, 0, len(segments))
	for _, seg := range segments {
		s := seg.Start
		e := seg.End
		if s < minPort {
			s = minPort
		}
		if e > maxPort {
			e = maxPort
		}
		if s <= e {
			out = append(out, PortRangeSegment{Start: s, End: e})
		}
	}
	return out
}

// ExpandPortRangeSegments expands sorted disjoint segments into a sorted port slice.
func ExpandPortRangeSegments(segments []PortRangeSegment) []int {
	total := 0
	for _, seg := range segments {
		if seg.End >= seg.Start {
			total += seg.End - seg.Start + 1
		}
	}
	if total <= 0 {
		return nil
	}
	out := make([]int, 0, total)
	for _, seg := range segments {
		for p := seg.Start; p <= seg.End; p++ {
			out = append(out, p)
		}
	}
	return out
}

// PortOutOfNodeRangeError builds a clear, consistent Chinese error message.
func PortOutOfNodeRangeError(nodeName string, port int, spec string) error {
	name := strings.TrimSpace(nodeName)
	trimmedSpec := strings.TrimSpace(spec)
	if name != "" {
		return fmt.Errorf("入口端口 %d 超出当前主机（%s）允许范围，请使用 %s 之间的可用端口", port, name, trimmedSpec)
	}
	return fmt.Errorf("入口端口 %d 超出当前主机允许范围，请使用 %s 之间的可用端口", port, trimmedSpec)
}

// ValidateNodeAllowedEntryPort checks whether port is permitted by node.Port (and != 22).
// Returns nil when port == 0 (auto-allocation semantics).
func (r *Repository) ValidateNodeAllowedEntryPort(nodeID int64, port int) error {
	if r == nil || r.db == nil || nodeID <= 0 || port == 0 {
		return nil
	}
	return r.ValidateNodeAllowedEntryPortTx(r.db, nodeID, port)
}

// ValidateNodeAllowedEntryPortTx checks node.Port membership inside an existing transaction.
func (r *Repository) ValidateNodeAllowedEntryPortTx(tx *gorm.DB, nodeID int64, port int) error {
	if tx == nil || nodeID <= 0 || port == 0 {
		return nil
	}
	if port < 1 || port > 65535 {
		return fmt.Errorf("入口端口 %d 无效，必须为 1-65535 的整数", port)
	}
	if port == 22 {
		return errors.New("端口 22 为 SSH 保留端口，不可分配")
	}
	var node model.Node
	if err := tx.Select("id, name, port, is_remote").Where("id = ?", nodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("节点不存在")
		}
		return err
	}
	if node.IsRemote == 1 {
		return nil
	}
	spec := strings.TrimSpace(node.Port)
	if spec == "" || len(ParsePortRangeSegments(spec)) == 0 {
		return fmt.Errorf("节点 %s 未配置合法可用端口范围，请先在主机管理中设置端口范围", node.Name)
	}
	if !IsPortInRangeSpec(spec, port) {
		return PortOutOfNodeRangeError(node.Name, port, spec)
	}
	return nil
}

// CheckNodePortRangeShrinkConflictsTx ensures shrinking a node's allowed port range
// never orphans active/paused forwards, multiport routes, leases, fixed tunnel ports,
// or non-IX speedtest ports. Must be called under lockPortAllocationTx when mutating node.Port.
func (r *Repository) CheckNodePortRangeShrinkConflictsTx(tx *gorm.DB, nodeID int64, newPortSpec string) error {
	if tx == nil || nodeID <= 0 {
		return nil
	}
	trimmed := strings.TrimSpace(newPortSpec)
	if err := ValidatePortRangeSpec(trimmed); err != nil {
		return err
	}
	var node model.Node
	if err := tx.Select("id, name, role, speedtest_port").Where("id = ?", nodeID).First(&node).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return errors.New("节点不存在")
		}
		return err
	}

	conflicts := make([]string, 0)
	seen := make(map[string]struct{})
	addConflict := func(label string) {
		if _, ok := seen[label]; ok {
			return
		}
		seen[label] = struct{}{}
		conflicts = append(conflicts, label)
	}

	// 1. Single-port and shared-tunnel forwards bound to this entry node (active & paused).
	type forwardPortRow struct {
		ForwardID int64
		Port      int
		Name      string
		Status    int
	}
	var fpRows []forwardPortRow
	if err := tx.Table("forward_port fp").
		Select("fp.forward_id, fp.port, COALESCE(f.name, '') AS name, COALESCE(f.status, 1) AS status").
		Joins("LEFT JOIN forward f ON f.id = fp.forward_id").
		Where("fp.node_id = ? AND fp.port > 0", nodeID).
		Order("fp.port ASC, fp.forward_id ASC").
		Scan(&fpRows).Error; err != nil {
		return err
	}
	for _, row := range fpRows {
		if !IsPortInRangeSpec(trimmed, row.Port) {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = fmt.Sprintf("转发#%d", row.ForwardID)
			}
			stateLabel := ""
			if row.Status == 0 {
				stateLabel = "，已暂停"
			}
			addConflict(fmt.Sprintf("转发「%s」（端口 %d%s）", name, row.Port, stateLabel))
		}
	}

	// 2. Multiport routes using this node as entry node (active, paused, degraded, pending).
	type ixRouteRow struct {
		ID           int64
		Name         string
		EntryPort    int
		DesiredState string
	}
	var routeRows []ixRouteRow
	if err := tx.Table("ix_route r").
		Select("r.id, r.name, r.entry_port, r.desired_state").
		Joins("JOIN ix_path_profile p ON p.id = r.path_profile_id").
		Where("p.entry_node_id = ? AND r.desired_state <> ? AND r.entry_port > 0", nodeID, "deleted").
		Order("r.entry_port ASC, r.id ASC").
		Scan(&routeRows).Error; err != nil {
		return err
	}
	for _, row := range routeRows {
		if !IsPortInRangeSpec(trimmed, row.EntryPort) {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = fmt.Sprintf("多端口#%d", row.ID)
			}
			stateLabel := ""
			if row.DesiredState == "paused" {
				stateLabel = "，已暂停"
			}
			addConflict(fmt.Sprintf("多端口「%s」（入口端口 %d%s）", name, row.EntryPort, stateLabel))
		}
	}

	// 3. Active / releasing / pending_release full-pool leases on this node (covers pending cleanup or in-flight migration).
	type leaseRow struct {
		InternalPort int
		OwnerType    string
		OwnerID      int64
	}
	var leaseRows []leaseRow
	if err := tx.Table("ix_port_lease l").
		Select("DISTINCT l.internal_port, l.owner_type, l.owner_id").
		Joins("JOIN ix_port_pool p ON p.id = l.pool_id").
		Where("l.node_id = ? AND p.kind = ? AND l.state IN ? AND l.internal_port > 0", nodeID, IXPoolKindFull, []string{"active", "releasing", "pending_release"}).
		Order("l.internal_port ASC").
		Scan(&leaseRows).Error; err != nil {
		return err
	}
	coveredRoutePort := make(map[int]bool, len(routeRows))
	for _, row := range routeRows {
		coveredRoutePort[row.EntryPort] = true
	}
	for _, row := range leaseRows {
		if coveredRoutePort[row.InternalPort] {
			continue
		}
		if !IsPortInRangeSpec(trimmed, row.InternalPort) {
			addConflict(fmt.Sprintf("保留租约 %s#%d（端口 %d）", row.OwnerType, row.OwnerID, row.InternalPort))
		}
	}

	// 4. Fixed tunnel ports on this node (ChainTunnel).
	type chainRow struct {
		TunnelID int64
		Port     int
		Name     string
	}
	var chainRows []chainRow
	if err := tx.Table("chain_tunnel ct").
		Select("ct.tunnel_id, ct.port, COALESCE(t.name, '') AS name").
		Joins("LEFT JOIN tunnel t ON t.id = ct.tunnel_id").
		Where("ct.node_id = ? AND ct.port > 0", nodeID).
		Order("ct.port ASC, ct.tunnel_id ASC").
		Scan(&chainRows).Error; err != nil {
		return err
	}
	for _, row := range chainRows {
		if !IsPortInRangeSpec(trimmed, row.Port) {
			name := strings.TrimSpace(row.Name)
			if name == "" {
				name = fmt.Sprintf("隧道#%d", row.TunnelID)
			}
			addConflict(fmt.Sprintf("隧道「%s」（固定端口 %d）", name, row.Port))
		}
	}

	// 5. Dedicated speedtest port on non-IX nodes (IX nodes use their NAT pool instead).
	if node.SpeedtestPort > 0 && !strings.EqualFold(strings.TrimSpace(node.Role), NodeRoleIX) {
		if !IsPortInRangeSpec(trimmed, node.SpeedtestPort) {
			addConflict(fmt.Sprintf("测速专用端口（端口 %d）", node.SpeedtestPort))
		}
	}

	if len(conflicts) == 0 {
		return nil
	}
	preview := conflicts
	suffix := ""
	if len(conflicts) > 5 {
		preview = conflicts[:5]
		suffix = fmt.Sprintf(" 等共 %d 项", len(conflicts))
	}
	return fmt.Errorf("无法收窄主机（%s）可用端口范围为 %s，以下现有业务或资源位于新范围外：%s%s。请先调整对应端口后再修改。", strings.TrimSpace(node.Name), trimmed, strings.Join(preview, "、"), suffix)
}

