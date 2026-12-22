package repo

import (
	"regexp"
	"strings"

	"go-backend/internal/store/model"
)

var (
	secretQueryRe = regexp.MustCompile(`(?i)(secret|token|password|authorization|key)=[^&\s"']+`)
	bearerRe      = regexp.MustCompile(`(?i)Bearer\s+[A-Za-z0-9._-]+`)
)

// SanitizeNodeTechnicalDetail strips secrets/tokens/query credentials before storage or display.
func SanitizeNodeTechnicalDetail(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	s = secretQueryRe.ReplaceAllString(s, "$1=[REDACTED]")
	s = bearerRe.ReplaceAllString(s, "Bearer [REDACTED]")
	if len(s) > 360 {
		s = s[:360] + "..."
	}
	return s
}

// FormatNodeErrorChinese converts raw transport/WebSocket error strings into concise Chinese user copy.
func FormatNodeErrorChinese(raw string) string {
	s := strings.TrimSpace(raw)
	if s == "" {
		return ""
	}
	lower := strings.ToLower(s)
	switch {
	case strings.Contains(lower, "close 1006"), strings.Contains(lower, "unexpected eof"), lower == "eof":
		return "管理连接意外断开，正在等待重新连接"
	case strings.Contains(lower, "timeout"), strings.Contains(lower, "deadline exceeded"):
		return "管理连接心跳超时，正在等待重新连接"
	case strings.Contains(lower, "connection refused"):
		return "目标连接被拒绝"
	case strings.Contains(lower, "connection reset"), strings.Contains(lower, "broken pipe"):
		return "网络连接被对端重置，正在等待重新连接"
	case strings.Contains(lower, "已断开"), strings.Contains(lower, "断开"):
		return "节点管理连接已断开，正在等待重新连接"
	case strings.Contains(lower, "已重建"):
		return "节点管理连接已重新建立"
	case strings.Contains(lower, "port") && (strings.Contains(lower, "in use") || strings.Contains(lower, "conflict") || strings.Contains(lower, "占用")):
		return "节点监听端口冲突，请检查端口占用"
	default:
		// If already contains Chinese, return sanitized copy; otherwise return generic Chinese copy.
		for _, r := range s {
			if r >= 0x4e00 && r <= 0x9fff {
				return SanitizeNodeTechnicalDetail(s)
			}
		}
		return "节点管理连接异常，详情请查看节点日志"
	}
}

// ComputeNodeLivenessView enriches NodeLiveness with active-vs-recovered error separation.
func ComputeNodeLivenessView(item model.NodeLiveness) map[string]interface{} {
	rawErr := strings.TrimSpace(item.LastError)
	state := strings.ToLower(strings.TrimSpace(item.State))
	// An error is active ONLY if the node is not currently online OR the error happened after the current session began.
	isRecovered := state == "online" && item.ConnectedSince > 0 && item.LastErrorTime <= item.ConnectedSince
	activeErr := ""
	activeErrTime := int64(0)
	if rawErr != "" && !isRecovered {
		activeErr = FormatNodeErrorChinese(rawErr)
		activeErrTime = item.LastErrorTime
	}
	return map[string]interface{}{
		"nodeId":              item.NodeID,
		"state":               item.State,
		"generation":          item.Generation,
		"lastHeartbeat":       item.LastHeartbeat,
		"lastOnline":          item.LastOnline,
		"lastOffline":         item.LastOffline,
		"lastErrorTime":       item.LastErrorTime,
		"lastError":           SanitizeNodeTechnicalDetail(rawErr),
		"activeError":         activeErr,
		"activeErrorTime":     activeErrTime,
		"hasRecoveredHistory": rawErr != "" && isRecovered,
		"connectedSince":      item.ConnectedSince,
		"runtimeState":        item.RuntimeState,
	}
}
