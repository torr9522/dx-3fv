package handler

import (
	"fmt"
	"strings"
)

func (h *Handler) isCommercialModeEnabled() bool {
	if h == nil || h.repo == nil {
		return false
	}
	v, err := h.repo.GetViteConfigValue("is_commercial")
	if err != nil {
		return false
	}
	return strings.EqualFold(strings.TrimSpace(v), "true")
}

func countConfiguredRemoteTargets(remoteAddr string) int {
	raw := strings.ReplaceAll(remoteAddr, "\r\n", "\n")
	raw = strings.ReplaceAll(raw, ",", "\n")
	count := 0
	for _, line := range strings.Split(raw, "\n") {
		if strings.TrimSpace(line) != "" {
			count++
		}
	}
	return count
}

// validatePersonalSingleLanding enforces 1 business = 1 landing target in personal mode.
// Existing legacy multi-landing rules remain readable/editable if their targets are not modified.
func (h *Handler) validatePersonalSingleLanding(remoteAddr, existingRemoteAddr string) error {
	if h.isCommercialModeEnabled() {
		return nil
	}
	targetCount := countConfiguredRemoteTargets(remoteAddr)
	if targetCount <= 1 {
		return nil
	}
	// Preserve legacy multi-landing record if caller left remoteAddr identical during an ordinary edit.
	if strings.TrimSpace(existingRemoteAddr) != "" &&
		strings.TrimSpace(remoteAddr) == strings.TrimSpace(existingRemoteAddr) &&
		countConfiguredRemoteTargets(existingRemoteAddr) > 1 {
		return nil
	}
	return fmt.Errorf("个人模式下每条业务仅支持配置一个落地目标（不支持多落地负载）")
}
