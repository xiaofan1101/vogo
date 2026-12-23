package agentmanager

import (
	"time"

	"github.com/gogf/gf/v2/encoding/gjson"
)

const (
	// configurationResolveMinInterval 是同一节点两次完整下发配置（解密运行时密钥，可能调用 KMS）的最短间隔。
	// 任务 Agent 每 5 秒带当前版本号轮询一次，版本一致时只确认版本、不解密，不受此限制；
	// 只有启动和配置变更后才需要完整下发，10 秒即两个轮询周期，被拒绝的 Agent 在下一次轮询重试。
	configurationResolveMinInterval = 10 * time.Second

	// 诊断上报间隔的默认值和取值范围，与任务 Agent 的默认间隔、配置保存时的校验（jobcenter validateTaskAgentConfiguration）一致。
	defaultDiagnosticIntervalSeconds = 30
	minDiagnosticIntervalSeconds     = 5
	maxDiagnosticIntervalSeconds     = 3600
	// diagnosticIntervalToleranceDivisor：两次受理的诊断上报至少相隔配置间隔的 1/2。Agent 在上一次上报结束后才开始计时，
	// 正常间隔不短于配置值；留出一半给网络延迟抖动，以及管理员调大间隔后 Agent 尚未拉到新配置的那一两次上报。
	diagnosticIntervalToleranceDivisor = 2
)

// diagnosticMinimumGap 按配置的上报间隔算出两次受理之间的最短间隔。
func diagnosticMinimumGap(settings *gjson.Json) time.Duration {
	return diagnosticInterval(settings) / diagnosticIntervalToleranceDivisor
}

// diagnosticInterval 是配置的上报间隔；没有配置或超出范围时按默认间隔。
func diagnosticInterval(settings *gjson.Json) time.Duration {
	seconds := defaultDiagnosticIntervalSeconds
	if settings != nil {
		if value := settings.Get("diagnosticIntervalSeconds").Int(); value >= minDiagnosticIntervalSeconds && value <= maxDiagnosticIntervalSeconds {
			seconds = value
		}
	}
	return time.Duration(seconds) * time.Second
}
