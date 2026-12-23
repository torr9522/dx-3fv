package main

import (
	"encoding/json"
	"fmt"
	"os"
	"strings"
)

const (
	AgentModeNormal  = "normal"
	AgentModeLanding = "landing"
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

// LoadConfig 加载配置文件
func LoadConfig(configPath string) (*Config, error) {
	// 检查文件是否存在
	if _, err := os.Stat(configPath); os.IsNotExist(err) {
		return nil, fmt.Errorf("配置文件不存在: %s", configPath)
	}

	// 读取文件内容
	data, err := os.ReadFile(configPath)
	if err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %v", err)
	}

	// 解析JSON
	var config Config
	if err := json.Unmarshal(data, &config); err != nil {
		return nil, fmt.Errorf("解析配置文件失败: %v", err)
	}

	// 验证必要的配置项
	if config.Addr == "" {
		return nil, fmt.Errorf("服务器地址不能为空")
	}
	normMode, err := NormalizeAgentMode(config.Mode)
	if err != nil {
		return nil, err
	}
	config.Mode = normMode
	if config.MetricIntervalSec < 0 || config.MetricIntervalSec > 300 {
		return nil, fmt.Errorf("无效的指标采样间隔 metric_interval_sec=%d（需在 0-300 秒之间）", config.MetricIntervalSec)
	}

	return &config, nil
}
