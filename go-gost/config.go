package main

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const (
	AgentModeNormal       = "normal"
	AgentModeLanding      = "landing"
	AgentModeMarkerFile   = ".agent-mode"
	AgentModeEnvVar       = "DX3FV_AGENT_MODE"
)

// Config 配置结构体
type Config struct {
	Addr              string `json:"addr"`
	Secret            string `json:"secret"`
	Http              int    `json:"http"`
	Tls               int    `json:"tls"`
	Socks             int    `json:"socks"`
	Mode              string `json:"mode,omitempty"`
	MetricIntervalSec int    `json:"metric_interval_sec,omitempty"`
}

// NormalizeAgentMode strictly validates local agent run mode; invalid non-empty values fail closed.
func NormalizeAgentMode(raw string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "", AgentModeNormal:
		return AgentModeNormal, nil
	case AgentModeLanding:
		return AgentModeLanding, nil
	default:
		return "", fmt.Errorf("无效的本地运行模式 mode=%q（仅支持 normal 或 landing；拒绝静默回退到完整转发模式）", raw)
	}
}

// ResolveEffectiveAgentMode cross-checks config.json mode against local .agent-mode marker and
// DX3FV_AGENT_MODE environment variable so an installed landing Agent can NEVER silently fall back
// to normal forwarding mode if config.json loses its mode field or gets corrupted, while remaining
// 100% backward-compatible with legacy normal Agents that have neither marker nor mode field.
func ResolveEffectiveAgentMode(configDir, configRawMode, envRawMode string) (string, error) {
	cfgMode, err := NormalizeAgentMode(configRawMode)
	if err != nil {
		return "", err
	}
	envTrim := strings.TrimSpace(envRawMode)
	envMode := ""
	if envTrim != "" {
		envMode, err = NormalizeAgentMode(envTrim)
		if err != nil {
			return "", fmt.Errorf("环境变量 %s 无效: %w", AgentModeEnvVar, err)
		}
	}
	markerMode := ""
	if strings.TrimSpace(configDir) != "" {
		markerPath := filepath.Join(configDir, AgentModeMarkerFile)
		if b, readErr := os.ReadFile(markerPath); readErr == nil {
			rawMarker := strings.TrimSpace(string(b))
			if rawMarker == "" {
				return "", fmt.Errorf("本地模式标记文件 %s 为空或已损坏（拒绝静默回退到完整转发模式）", markerPath)
			}
			markerMode, err = NormalizeAgentMode(rawMarker)
			if err != nil {
				return "", fmt.Errorf("本地模式标记文件 %s 损坏: %w", markerPath, err)
			}
		} else if !os.IsNotExist(readErr) {
			return "", fmt.Errorf("读取本地模式标记文件失败: %v", readErr)
		}
	}

	pinnedLanding := markerMode == AgentModeLanding || envMode == AgentModeLanding
	if pinnedLanding {
		if strings.TrimSpace(configRawMode) == "" {
			return "", fmt.Errorf("本机已登记为落地轻量模式（landing），但 config.json 缺少 mode 字段（拒绝静默回退到完整转发模式）")
		}
		if cfgMode != AgentModeLanding {
			return "", fmt.Errorf("本机已登记为落地轻量模式（landing），与 config.json 中 mode=%q 冲突（拒绝切换至完整转发模式）", configRawMode)
		}
		return AgentModeLanding, nil
	}
	if envMode != "" && strings.TrimSpace(configRawMode) != "" && envMode != cfgMode {
		return "", fmt.Errorf("环境变量 %s=%q 与 config.json mode=%q 冲突", AgentModeEnvVar, envMode, cfgMode)
	}
	if markerMode != "" && strings.TrimSpace(configRawMode) != "" && markerMode != cfgMode {
		return "", fmt.Errorf("本地模式标记 %q 与 config.json mode=%q 冲突", markerMode, cfgMode)
	}
	if cfgMode == AgentModeLanding {
		return AgentModeLanding, nil
	}
	return AgentModeNormal, nil
}

// LoadConfig 加载配置文件
func LoadConfig(configPath string) (*Config, error) {
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("配置文件不存在: %s", configPath)
	}
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %v", err)
	}
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %v", err)
	}
	if config.Addr == "" {
		return nil, fmt.Errorf("服务器地址不能为空")
	}
	effMode, err := ResolveEffectiveAgentMode(filepath.Dir(configPath), config.Mode, os.Getenv(AgentModeEnvVar))
	if err != nil {
		return nil, err
	}
	config.Mode = effMode
	if config.MetricIntervalSec < 0 || config.MetricIntervalSec > 300 {
		return nil, fmt.Errorf("无效的指标采样间隔 metric_interval_sec=%d（需在 0-300 秒之间）", config.MetricIntervalSec)
	}
	return &config, nil
}
