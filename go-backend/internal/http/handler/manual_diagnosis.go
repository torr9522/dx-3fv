package handler

import (
	"fmt"
	"math"
	"strings"
	"time"
)

const (
	manualDiagnosisPingCount      = 5
	manualDiagnosisAttemptTimeout = 2000 // ms per TCP Connect sample (5 x 2s = ~10.4s max on dead hop)
	manualDiagnosisHopTimeout     = 14 * time.Second
	manualDiagnosisTotalTimeout   = 25 * time.Second
)

func roundLatencyMS(v float64) float64 {
	if math.IsNaN(v) || math.IsInf(v, 0) || v < 0 {
		return 0
	}
	return math.Round(v*10) / 10
}

func localizeProbeError(raw string) string {
	msg := strings.TrimSpace(raw)
	if msg == "" {
		return "TCP 连接失败"
	}
	lower := strings.ToLower(msg)
	switch {
	case strings.Contains(lower, "controlled_payload_required") || strings.Contains(lower, "udp_nonce_echo_required"):
		return "当前协议不适用 TCP 探测"
	case strings.Contains(lower, "节点不在线") || strings.Contains(lower, "offline"):
		if strings.Contains(msg, "节点") {
			return msg
		}
		return "节点 Agent 离线"
	case strings.Contains(lower, "connection refused"):
		return "目标端口拒绝连接"
	case strings.Contains(lower, "i/o timeout") || strings.Contains(lower, "deadline exceeded") || strings.Contains(lower, "timeout") || strings.Contains(msg, "超时"):
		return "连接超时"
	case strings.Contains(lower, "no route to host") || strings.Contains(lower, "network is unreachable"):
		return "网络不可达"
	case strings.Contains(lower, "no such host") || strings.Contains(lower, "dns"):
		return "域名解析失败"
	case strings.Contains(lower, "所有tcp连接尝试都失败") || strings.Contains(lower, "tcp连接全部失败") || strings.Contains(lower, "tcp connect failed"):
		return "TCP 建连全部失败"
	default:
		return msg
	}
}

func diagnosisQualityLabel(latencyMS, failureRate float64, success bool) string {
	if !success {
		return "失败"
	}
	if failureRate > 0 {
		if failureRate < 25 && latencyMS < 150 {
			return "一般"
		}
		return "较差"
	}
	if latencyMS < 50 {
		return "优秀"
	}
	if latencyMS < 100 {
		return "良好"
	}
	if latencyMS < 200 {
		return "一般"
	}
	return "较差"
}

func summarizeForwardManualDiagnosis(payload map[string]interface{}) {
	if payload == nil {
		return
	}
	if asBool(payload["tcpNotApplicable"], false) {
		payload["overallStatus"] = "TCP_NOT_APPLICABLE"
		payload["estimatedLatencyMs"] = 0.0
		payload["totalHops"] = 0
		payload["successHops"] = 0
		payload["failedHops"] = 0
		return
	}
	results, _ := payload["results"].([]map[string]interface{})
	totalHops := len(results)
	successHops := 0
	failedHops := 0
	stageSum := map[string]float64{}
	stageCount := map[string]int{}
	faultLocation := ""
	faultReason := ""

	for _, item := range results {
		ok := asBool(item["success"], false)
		avg := roundLatencyMS(numberFromCommand(item, "averageTime"))
		loss := roundLatencyMS(numberFromCommand(item, "packetLoss"))
		item["averageTime"] = avg
		item["packetLoss"] = loss
		item["failureRate"] = loss
		if _, hasTotal := item["totalCount"]; !hasTotal {
			item["totalCount"] = manualDiagnosisPingCount
		}
		if _, hasSuccess := item["successCount"]; !hasSuccess {
			if ok {
				tc := int(asInt64(item["totalCount"], manualDiagnosisPingCount))
				sc := int(math.Round(float64(tc) * (100.0 - loss) / 100.0))
				if sc < 1 {
					sc = 1
				}
				item["successCount"] = sc
			} else {
				item["successCount"] = 0
			}
		}
		item["quality"] = diagnosisQualityLabel(avg, loss, ok)

		// Build clean display section and path labels without raw node_%d tokens.
		fromLabel := strings.TrimSpace(fmt.Sprint(item["fromLabel"]))
		if fromLabel == "" || fromLabel == "<nil>" {
			fromLabel = strings.TrimSpace(fmt.Sprint(item["nodeName"]))
		}
		toLabel := strings.TrimSpace(fmt.Sprint(item["toLabel"]))
		targetIP := strings.TrimSpace(fmt.Sprint(item["targetIp"]))
		targetPort := int(asInt64(item["targetPort"], 0))
		targetStr := ""
		if targetIP != "" && targetIP != "<nil>" && targetPort > 0 {
			targetStr = fmt.Sprintf("%s:%d", targetIP, targetPort)
		} else if targetIP != "" && targetIP != "<nil>" {
			targetStr = targetIP
		}
		if targetStr != "" {
			item["target"] = targetStr
		}
		if toLabel == "" || toLabel == "<nil>" {
			toChain := int(asInt64(item["toChainType"], 0))
			if toChain == 2 || toChain == 3 {
				if desc := strings.TrimSpace(fmt.Sprint(item["description"])); strings.Contains(desc, "->") {
					parts := strings.SplitN(desc, "->", 2)
					toLabel = strings.TrimSpace(parts[1])
				}
			}
			if toLabel == "" {
				if targetStr != "" {
					toLabel = targetStr
				} else {
					toLabel = "目标落地"
				}
			}
		}
		item["fromLabel"] = fromLabel
		item["toLabel"] = toLabel
		if sec := strings.TrimSpace(fmt.Sprint(item["section"])); sec == "" || sec == "<nil>" {
			if int(asInt64(item["toChainType"], 0)) > 0 {
				item["section"] = "隧道链路"
			} else {
				item["section"] = "目标连接"
			}
		}

		if ok {
			successHops++
			item["status"] = "PASS"
			if existingMsg := strings.TrimSpace(fmt.Sprint(item["message"])); existingMsg == "" || existingMsg == "<nil>" {
				item["message"] = "连接成功"
			}
			stageKey := fmt.Sprintf("%d:%d->%d:%d",
				asInt64(item["fromChainType"], 0), asInt64(item["fromInx"], 0),
				asInt64(item["toChainType"], 0), asInt64(item["toInx"], 0),
			)
			stageSum[stageKey] += avg
			stageCount[stageKey]++
		} else {
			failedHops++
			item["status"] = "FAIL"
			localized := localizeProbeError(fmt.Sprint(item["message"]))
			item["message"] = localized
			if faultLocation == "" {
				faultLocation = fmt.Sprintf("%s → %s", fromLabel, toLabel)
				faultReason = localized
			}
		}
	}

	payload["totalHops"] = totalHops
	payload["successHops"] = successHops
	payload["failedHops"] = failedHops
	if failedHops > 0 || totalHops == 0 {
		payload["overallStatus"] = "FAIL"
		payload["estimatedLatencyMs"] = 0.0
		payload["faultLocation"] = faultLocation
		payload["faultReason"] = faultReason
	} else {
		estimated := 0.0
		for k, sum := range stageSum {
			if c := stageCount[k]; c > 0 {
				estimated += sum / float64(c)
			}
		}
		payload["overallStatus"] = "PASS"
		payload["estimatedLatencyMs"] = roundLatencyMS(estimated)
		payload["faultLocation"] = ""
		payload["faultReason"] = ""
	}
}
