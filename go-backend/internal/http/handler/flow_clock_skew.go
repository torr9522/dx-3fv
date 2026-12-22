package handler

import (
	"strconv"
	"strings"
	"time"
)

// resolveEffectiveFlowReportCreatedAt translates an agent-side flow report
// creation timestamp into the panel's own wall-clock domain using the
// agent-measured queue age (sentAt - createdAt). This prevents a slow agent
// clock from causing post-reset traffic to be dropped and prevents a fast agent
// clock from bypassing a panel-side traffic reset.
func resolveEffectiveFlowReportCreatedAt(createdAtHeader, sentAtHeader string, serverNow time.Time) int64 {
	nowMS := serverNow.UnixMilli()
	createdAt, _ := strconv.ParseInt(strings.TrimSpace(createdAtHeader), 10, 64)
	sentAt, _ := strconv.ParseInt(strings.TrimSpace(sentAtHeader), 10, 64)
	if createdAt <= 0 {
		return nowMS
	}
	if sentAt > 0 {
		ageMS := sentAt - createdAt
		if ageMS < 0 {
			ageMS = 0
		}
		effective := nowMS - ageMS
		if effective <= 0 {
			return 1
		}
		return effective
	}
	// Legacy agent without X-DX3FV-Flow-Sent-At: clamp future timestamps to
	// serverNow so a fast clock cannot resurrect pre-reset outbox traffic.
	if createdAt > nowMS {
		return nowMS
	}
	return createdAt
}
